package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/audit"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler/request/params"
	parserbatchupdate "github.com/EvgeniyAleksandrov/metrics-server/internal/handler/request/parser/batch/update"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler/response/update"
	models "github.com/EvgeniyAleksandrov/metrics-server/internal/model"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/repository"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/service"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/service/method"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	zapobserver "go.uber.org/zap/zaptest/observer"
)

type auditObserverFunc func(ctx context.Context, event audit.Event) error

func (f auditObserverFunc) Notify(ctx context.Context, event audit.Event) error {
	return f(ctx, event)
}

type updateBatchProcessorFunc func(ctx context.Context, updates []params.Update) error

func (f updateBatchProcessorFunc) UpdateBatch(ctx context.Context, updates []params.Update) error {
	return f(ctx, updates)
}

func TestUpdateBatchSuccessfulRequestPublishesEventToAllObservers(t *testing.T) {
	t.Parallel()

	logger := zap.NewNop()
	storage := repository.NewMemStorage()
	processor := service.NewBatchProcessor(method.NewGauge(storage, logger), method.NewCounter(storage, logger))
	var firstEvents []audit.Event
	var secondEvents []audit.Event
	publisher := audit.NewPublisher(
		auditObserverFunc(func(_ context.Context, event audit.Event) error {
			firstEvents = append(firstEvents, event)
			return nil
		}),
		auditObserverFunc(func(_ context.Context, event audit.Event) error {
			secondEvents = append(secondEvents, event)
			return nil
		}),
	)

	gaugeValue := 12.5
	delta := int64(3)
	req := buildBatchRequest(t, []models.Metrics{
		{ID: "Alloc", MType: models.Gauge, Value: &gaugeValue},
		{ID: "PollCount", MType: models.Counter, Delta: &delta},
		{ID: "Alloc", MType: models.Gauge, Value: &gaugeValue},
	})
	req.RemoteAddr = "192.168.0.42:12345"
	rec := httptest.NewRecorder()
	sut := handler.NewUpdateBatch(
		processor,
		parserbatchupdate.NewJSON(testMaxBytes),
		update.NewJSONWriter(),
		publisher,
		logger,
	)

	sut.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Len(t, firstEvents, 1)
	require.Equal(t, firstEvents, secondEvents)
	event := firstEvents[0]
	require.Equal(t, []string{"Alloc", "PollCount", "Alloc"}, event.Metrics)
	require.Equal(t, "192.168.0.42", event.IPAddress)
	require.Positive(t, event.TS)
}

func TestUpdateBatchInvalidRequestDoesNotPublishEvent(t *testing.T) {
	t.Parallel()

	logger := zap.NewNop()
	storage := repository.NewMemStorage()
	processor := service.NewBatchProcessor(method.NewGauge(storage, logger), method.NewCounter(storage, logger))
	calls := 0
	publisher := auditPublisherFunc(func(_ context.Context, _ audit.Event) error {
		calls++
		return nil
	})
	req := buildBatchRequest(t, []models.Metrics{{ID: "PollCount", MType: models.Counter}})
	rec := httptest.NewRecorder()
	sut := handler.NewUpdateBatch(
		processor,
		parserbatchupdate.NewJSON(testMaxBytes),
		update.NewJSONWriter(),
		publisher,
		logger,
	)

	sut.ServeHTTP(rec, req)

	require.Equal(t, http.StatusNotFound, rec.Code)
	require.Zero(t, calls)
}

func TestUpdateBatchProcessingErrorDoesNotPublishEvent(t *testing.T) {
	t.Parallel()

	logger := zap.NewNop()
	processor := updateBatchProcessorFunc(func(_ context.Context, _ []params.Update) error {
		return errors.New("update failed")
	})
	calls := 0
	publisher := auditPublisherFunc(func(_ context.Context, _ audit.Event) error {
		calls++
		return nil
	})
	delta := int64(3)
	req := buildBatchRequest(t, []models.Metrics{{ID: "PollCount", MType: models.Counter, Delta: &delta}})
	rec := httptest.NewRecorder()
	sut := handler.NewUpdateBatch(
		processor,
		parserbatchupdate.NewJSON(testMaxBytes),
		update.NewJSONWriter(),
		publisher,
		logger,
	)

	sut.ServeHTTP(rec, req)

	require.Equal(t, http.StatusInternalServerError, rec.Code)
	require.Zero(t, calls)
}

func TestUpdateBatchAuditErrorReturnsSuccessAndLogsWarning(t *testing.T) {
	t.Parallel()

	core, logs := zapobserver.New(zap.WarnLevel)
	logger := zap.New(core)
	storage := repository.NewMemStorage()
	processor := service.NewBatchProcessor(method.NewGauge(storage, logger), method.NewCounter(storage, logger))
	publisher := auditPublisherFunc(func(_ context.Context, _ audit.Event) error {
		return errors.New("audit failed")
	})
	gaugeValue := 12.5
	req := buildBatchRequest(t, []models.Metrics{{ID: "Alloc", MType: models.Gauge, Value: &gaugeValue}})
	rec := httptest.NewRecorder()
	sut := handler.NewUpdateBatch(
		processor,
		parserbatchupdate.NewJSON(testMaxBytes),
		update.NewJSONWriter(),
		publisher,
		logger,
	)

	sut.ServeHTTP(rec, req)

	require.Equal(t, http.StatusOK, rec.Code)
	require.Equal(t, 1, logs.Len())
	require.Equal(t, "Audit event publishing failed", logs.All()[0].Message)
}

func buildBatchRequest(t *testing.T, metrics []models.Metrics) *http.Request {
	t.Helper()

	data, err := json.Marshal(metrics)
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, "/updates", bytes.NewReader(data))
	require.NoError(t, err)

	return req
}
