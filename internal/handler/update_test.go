package handler_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/audit"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler"
	parserupdate "github.com/EvgeniyAleksandrov/metrics-server/internal/handler/request/parser/update"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler/response/update"
	models "github.com/EvgeniyAleksandrov/metrics-server/internal/model"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/repository"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/service"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/service/method"
	"github.com/stretchr/testify/require"
	"github.com/stretchr/testify/suite"
	"go.uber.org/mock/gomock"
	"go.uber.org/zap"
	zapobserver "go.uber.org/zap/zaptest/observer"
)

const testMaxBytes = 8 * 1024

type auditPublisherFunc func(ctx context.Context, event audit.Event) error

func (f auditPublisherFunc) Notify(ctx context.Context, event audit.Event) error {
	return f(ctx, event)
}

type UpdateSuite struct {
	suite.Suite

	ctx context.Context
}

func TestSuitUpdate(t *testing.T) {
	t.Parallel()

	suite.Run(t, &UpdateSuite{ctx: context.Background()})
}

func (s *UpdateSuite) TestUpdatePathValue_CorrectGaugeRequest_WriteOKStatus() {
	logger := zap.NewNop()
	memStorage := repository.NewMemStorage()

	processor := service.NewProcessor(method.NewGauge(memStorage, logger), method.NewCounter(memStorage, logger))

	req := s.buildRequestWithPathParams("Param1", "gauge", "12.22")
	rec := httptest.NewRecorder()

	sut := handler.NewUpdate(processor, parserupdate.NewPath(logger), update.NewValueWriter(), audit.NewPublisher(), logger)

	sut.ServeHTTP(rec, req)

	s.Require().Equal(rec.Code, http.StatusOK)
	s.Require().Equal(rec.Header().Get("Content-Type"), "text/plain; charset=utf-8")

	value, err := memStorage.GetGauge(s.ctx, "Param1")
	require.NoError(s.T(), err)
	require.Equal(s.T(), value, 12.22)
}

func (s *UpdateSuite) TestUpdatePathValue_CorrectCounterRequest_WriteOKStatus() {
	logger := zap.NewNop()
	memStorage := repository.NewMemStorage()

	processor := service.NewProcessor(method.NewGauge(memStorage, logger), method.NewCounter(memStorage, logger))

	req := s.buildRequestWithPathParams("Param1", "counter", "25")
	rec := httptest.NewRecorder()

	sut := handler.NewUpdate(processor, parserupdate.NewPath(logger), update.NewValueWriter(), audit.NewPublisher(), logger)

	sut.ServeHTTP(rec, req)

	s.Require().Equal(rec.Code, http.StatusOK)
	s.Require().Equal(rec.Header().Get("Content-Type"), "text/plain; charset=utf-8")

	value, err := memStorage.GetCounter(s.ctx, "Param1")
	require.NoError(s.T(), err)
	require.Equal(s.T(), value, int64(25))
}

func (s *UpdateSuite) TestUpdatePathValue_RequestWithUnsupportedMethod_WriteErrorStatus() {
	logger := zap.NewNop()
	memStorage := repository.NewMemStorage()

	processor := service.NewProcessor(method.NewGauge(memStorage, logger), method.NewCounter(memStorage, logger))

	req := s.buildRequestWithPathParams("Param1", "testMethod", "25")
	rec := httptest.NewRecorder()

	sut := handler.NewUpdate(processor, parserupdate.NewPath(logger), update.NewValueWriter(), audit.NewPublisher(), logger)

	sut.ServeHTTP(rec, req)

	s.Require().Equal(rec.Code, http.StatusBadRequest)
	s.Require().Equal(rec.Header().Get("Content-Type"), "text/plain; charset=utf-8")

	gaugeValues, err := memStorage.GetAllGaugeValues(s.ctx)
	s.Require().NoError(err)
	s.Require().Empty(gaugeValues)

	counterValues, err := memStorage.GetAllGaugeValues(s.ctx)
	s.Require().NoError(err)
	s.Require().Empty(counterValues)
}

func (s *UpdateSuite) TestUpdatePathValue_InvalidValueFormat_WriteErrorStatus() {
	logger := zap.NewNop()
	memStorage := repository.NewMemStorage()

	processor := service.NewProcessor(method.NewGauge(memStorage, logger), method.NewCounter(memStorage, logger))

	req := s.buildRequestWithPathParams("Param1", "counter", "g")
	rec := httptest.NewRecorder()

	sut := handler.NewUpdate(processor, parserupdate.NewPath(logger), update.NewValueWriter(), audit.NewPublisher(), logger)

	sut.ServeHTTP(rec, req)

	s.Require().Equal(rec.Code, http.StatusBadRequest)
	s.Require().Equal(rec.Header().Get("Content-Type"), "text/plain; charset=utf-8")

	gaugeValues, err := memStorage.GetAllGaugeValues(s.ctx)
	s.Require().NoError(err)
	s.Require().Empty(gaugeValues)

	counterValues, err := memStorage.GetAllGaugeValues(s.ctx)
	s.Require().NoError(err)
	s.Require().Empty(counterValues)
}

func (s *UpdateSuite) TestUpdatePathValue_RequestWithoutValue_WriteNotFoundErrorStatus() {
	logger := zap.NewNop()
	memStorage := repository.NewMemStorage()

	processor := service.NewProcessor(method.NewGauge(memStorage, logger), method.NewCounter(memStorage, logger))

	req := s.buildRequestWithOutValue("Param1", "counter")
	rec := httptest.NewRecorder()

	sut := handler.NewUpdate(processor, parserupdate.NewPath(logger), update.NewValueWriter(), audit.NewPublisher(), logger)

	sut.ServeHTTP(rec, req)

	s.Require().Equal(rec.Code, http.StatusNotFound)
	s.Require().Equal(rec.Header().Get("Content-Type"), "text/plain; charset=utf-8")

	gaugeValues, err := memStorage.GetAllGaugeValues(s.ctx)
	s.Require().NoError(err)
	s.Require().Empty(gaugeValues)

	counterValues, err := memStorage.GetAllGaugeValues(s.ctx)
	s.Require().NoError(err)
	s.Require().Empty(counterValues)
}

func (s *UpdateSuite) TestUpdateJSONValue_CorrectGaugeRequest_WriteOKStatus() {
	logger := zap.NewNop()
	memStorage := repository.NewMemStorage()

	processor := service.NewProcessor(method.NewGauge(memStorage, logger), method.NewCounter(memStorage, logger))

	gaugeValue := float64(14.44)
	req := s.buildRequestWithJSON(models.Metrics{
		ID:    "ParamJSON1",
		MType: "gauge",
		Value: &gaugeValue,
	})
	rec := httptest.NewRecorder()

	sut := handler.NewUpdate(processor, parserupdate.NewJSON(testMaxBytes), update.NewJSONWriter(), audit.NewPublisher(), logger)

	sut.ServeHTTP(rec, req)

	s.Require().Equal(rec.Code, http.StatusOK)
	s.Require().Equal(rec.Header().Get("Content-Type"), "application/json; charset=utf-8")

	value, err := memStorage.GetGauge(s.ctx, "ParamJSON1")
	require.NoError(s.T(), err)
	require.Equal(s.T(), value, 14.44)
}

func (s *UpdateSuite) TestUpdateJSONValue_CorrectCounterRequest_WriteOKStatus() {
	logger := zap.NewNop()
	memStorage := repository.NewMemStorage()

	processor := service.NewProcessor(method.NewGauge(memStorage, logger), method.NewCounter(memStorage, logger))

	delta := int64(44)
	req := s.buildRequestWithJSON(models.Metrics{
		ID:    "ParamJSON1",
		MType: "counter",
		Delta: &delta,
	})
	rec := httptest.NewRecorder()

	sut := handler.NewUpdate(processor, parserupdate.NewJSON(testMaxBytes), update.NewJSONWriter(), audit.NewPublisher(), logger)

	sut.ServeHTTP(rec, req)

	s.Require().Equal(rec.Code, http.StatusOK)
	s.Require().Equal(rec.Header().Get("Content-Type"), "application/json; charset=utf-8")

	value, err := memStorage.GetCounter(s.ctx, "ParamJSON1")
	require.NoError(s.T(), err)
	require.Equal(s.T(), value, int64(44))
}

func (s *UpdateSuite) TestUpdateJSONValue_InvalidRequest_WriteOKStatus() {
	logger := zap.NewNop()
	memStorage := repository.NewMemStorage()

	processor := service.NewProcessor(method.NewGauge(memStorage, logger), method.NewCounter(memStorage, logger))

	gaugeValue := 44.1
	req := s.buildRequestWithJSON(models.Metrics{
		ID:    "ParamJSON1",
		MType: "counter",
		Value: &gaugeValue,
	})
	rec := httptest.NewRecorder()

	sut := handler.NewUpdate(processor, parserupdate.NewJSON(testMaxBytes), update.NewJSONWriter(), audit.NewPublisher(), logger)

	sut.ServeHTTP(rec, req)

	s.Require().Equal(rec.Code, http.StatusNotFound)
	s.Require().Equal(rec.Header().Get("Content-Type"), "application/json; charset=utf-8")

	gaugeValues, err := memStorage.GetAllGaugeValues(s.ctx)
	s.Require().NoError(err)
	s.Require().Empty(gaugeValues)

	counterValues, err := memStorage.GetAllGaugeValues(s.ctx)
	s.Require().NoError(err)
	s.Require().Empty(counterValues)
}

func (s *UpdateSuite) TestUpdateJSONValue_SuccessfulRequest_PublishesAuditEvent() {
	logger := zap.NewNop()
	memStorage := repository.NewMemStorage()
	processor := service.NewProcessor(method.NewGauge(memStorage, logger), method.NewCounter(memStorage, logger))
	var got audit.Event
	publisher := auditPublisherFunc(func(_ context.Context, event audit.Event) error {
		got = event
		return nil
	})

	gaugeValue := 14.44
	req := s.buildRequestWithJSON(models.Metrics{ID: "Alloc", MType: models.Gauge, Value: &gaugeValue})
	req.RemoteAddr = "192.168.0.42"
	rec := httptest.NewRecorder()
	before := time.Now().Unix()
	sut := handler.NewUpdate(processor, parserupdate.NewJSON(testMaxBytes), update.NewJSONWriter(), publisher, logger)

	sut.ServeHTTP(rec, req)

	s.Require().Equal(http.StatusOK, rec.Code)
	s.Require().Equal([]string{"Alloc"}, got.Metrics)
	s.Require().Equal("192.168.0.42", got.IPAddress)
	s.Require().GreaterOrEqual(got.TS, before)
	s.Require().LessOrEqual(got.TS, time.Now().Unix())
}

func (s *UpdateSuite) TestUpdatePathValue_SuccessfulRequest_PublishesAuditEvent() {
	logger := zap.NewNop()
	memStorage := repository.NewMemStorage()
	processor := service.NewProcessor(method.NewGauge(memStorage, logger), method.NewCounter(memStorage, logger))
	var got audit.Event
	publisher := auditPublisherFunc(func(_ context.Context, event audit.Event) error {
		got = event
		return nil
	})

	req := s.buildRequestWithPathParams("Frees", "gauge", "12.22")
	req.RemoteAddr = "192.168.0.42:12345"
	rec := httptest.NewRecorder()
	sut := handler.NewUpdate(processor, parserupdate.NewPath(logger), update.NewValueWriter(), publisher, logger)

	sut.ServeHTTP(rec, req)

	s.Require().Equal(http.StatusOK, rec.Code)
	s.Require().Equal([]string{"Frees"}, got.Metrics)
	s.Require().Equal("192.168.0.42", got.IPAddress)
}

func (s *UpdateSuite) TestUpdateJSONValue_InvalidRequest_DoesNotPublishAuditEvent() {
	logger := zap.NewNop()
	memStorage := repository.NewMemStorage()
	processor := service.NewProcessor(method.NewGauge(memStorage, logger), method.NewCounter(memStorage, logger))
	calls := 0
	publisher := auditPublisherFunc(func(_ context.Context, _ audit.Event) error {
		calls++
		return nil
	})

	gaugeValue := 14.44
	req := s.buildRequestWithJSON(models.Metrics{ID: "Alloc", MType: models.Counter, Value: &gaugeValue})
	rec := httptest.NewRecorder()
	sut := handler.NewUpdate(processor, parserupdate.NewJSON(testMaxBytes), update.NewJSONWriter(), publisher, logger)

	sut.ServeHTTP(rec, req)

	s.Require().Equal(http.StatusNotFound, rec.Code)
	s.Require().Zero(calls)
}

func (s *UpdateSuite) TestUpdateJSONValue_ProcessingError_DoesNotPublishAuditEvent() {
	ctrl := gomock.NewController(s.T())
	processor := NewMockUpdateMetricProcessor(ctrl)
	processor.EXPECT().Update(gomock.Any(), gomock.Any()).Return(errors.New("update failed"))
	logger := zap.NewNop()
	calls := 0
	publisher := auditPublisherFunc(func(_ context.Context, _ audit.Event) error {
		calls++
		return nil
	})

	gaugeValue := 14.44
	req := s.buildRequestWithJSON(models.Metrics{ID: "Alloc", MType: models.Gauge, Value: &gaugeValue})
	rec := httptest.NewRecorder()
	sut := handler.NewUpdate(processor, parserupdate.NewJSON(testMaxBytes), update.NewJSONWriter(), publisher, logger)

	sut.ServeHTTP(rec, req)

	s.Require().Equal(http.StatusInternalServerError, rec.Code)
	s.Require().Zero(calls)
}

func (s *UpdateSuite) TestUpdateJSONValue_AuditError_ReturnsSuccessAndLogsWarning() {
	core, logs := zapobserver.New(zap.WarnLevel)
	logger := zap.New(core)
	memStorage := repository.NewMemStorage()
	processor := service.NewProcessor(method.NewGauge(memStorage, logger), method.NewCounter(memStorage, logger))
	auditErr := errors.New("audit failed")
	publisher := auditPublisherFunc(func(_ context.Context, _ audit.Event) error {
		return auditErr
	})

	gaugeValue := 14.44
	req := s.buildRequestWithJSON(models.Metrics{ID: "Alloc", MType: models.Gauge, Value: &gaugeValue})
	rec := httptest.NewRecorder()
	sut := handler.NewUpdate(processor, parserupdate.NewJSON(testMaxBytes), update.NewJSONWriter(), publisher, logger)

	sut.ServeHTTP(rec, req)

	s.Require().Equal(http.StatusOK, rec.Code)
	s.Require().Equal(1, logs.Len())
	s.Require().Equal("Audit event publishing failed", logs.All()[0].Message)
}

// HELPERS

func (s *UpdateSuite) buildRequestWithPathParams(name, method, value string) *http.Request {
	req, err := http.NewRequestWithContext(s.ctx, http.MethodPost, "", nil)
	s.Require().NoError(err)

	req.SetPathValue("name", name)
	req.SetPathValue("method", method)
	req.SetPathValue("value", value)

	return req
}

func (s *UpdateSuite) buildRequestWithOutValue(name, method string) *http.Request {
	req, err := http.NewRequestWithContext(s.ctx, http.MethodPost, "", nil)
	s.Require().NoError(err)

	req.SetPathValue("name", name)
	req.SetPathValue("method", method)

	return req
}

func (s *UpdateSuite) buildRequestWithJSON(metric models.Metrics) *http.Request {
	data, err := json.Marshal(metric)
	s.Require().NoError(err)

	req, err := http.NewRequestWithContext(s.ctx, http.MethodPost, "", bytes.NewBuffer(data))
	s.Require().NoError(err)

	return req
}
