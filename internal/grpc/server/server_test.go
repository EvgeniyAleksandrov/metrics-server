package server

import (
	"context"
	"errors"
	"net"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/audit"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler/request/params"
	metricspb "github.com/EvgeniyAleksandrov/metrics-server/internal/proto"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/repository"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/service"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/service/method"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

type batchProcessorFunc func(context.Context, []params.Update) error

func (f batchProcessorFunc) UpdateBatch(ctx context.Context, updates []params.Update) error {
	return f(ctx, updates)
}

type recordingAudit struct {
	events []audit.Event
	err    error
}

func (p *recordingAudit) Notify(_ context.Context, event audit.Event) error {
	p.events = append(p.events, event)
	return p.err
}

func TestMetricsServerUpdateMetrics(t *testing.T) {
	var updates []params.Update
	processor := batchProcessorFunc(func(_ context.Context, value []params.Update) error {
		updates = value
		return nil
	})
	auditPublisher := &recordingAudit{}
	server := NewMetricsServer(processor, auditPublisher, zap.NewNop())
	ctx := peer.NewContext(context.Background(), &peer.Peer{Addr: &net.TCPAddr{
		IP: net.ParseIP("192.0.2.10"), Port: 12345,
	}})

	response, err := server.UpdateMetrics(ctx, metricspb.UpdateMetricsRequest_builder{Metrics: []*metricspb.Metric{
		metricspb.Metric_builder{Id: "Alloc", Type: metricspb.Metric_GAUGE, Value: 0}.Build(),
		metricspb.Metric_builder{Id: "PollCount", Type: metricspb.Metric_COUNTER, Delta: 0}.Build(),
	}}.Build())

	require.NoError(t, err)
	require.NotNil(t, response)
	require.Len(t, updates, 2)
	require.Equal(t, "Alloc", updates[0].ID)
	require.NotNil(t, updates[0].Value)
	require.Zero(t, *updates[0].Value)
	require.Equal(t, "PollCount", updates[1].ID)
	require.NotNil(t, updates[1].Delta)
	require.Zero(t, *updates[1].Delta)
	require.Len(t, auditPublisher.events, 1)
	require.Equal(t, []string{"Alloc", "PollCount"}, auditPublisher.events[0].Metrics)
	require.Equal(t, "192.0.2.10", auditPublisher.events[0].IPAddress)
	require.Positive(t, auditPublisher.events[0].TS)
}

func TestMetricsServerEmptyBatch(t *testing.T) {
	calls := 0
	processor := batchProcessorFunc(func(context.Context, []params.Update) error {
		calls++
		return nil
	})
	auditPublisher := &recordingAudit{}
	server := NewMetricsServer(processor, auditPublisher, zap.NewNop())

	response, err := server.UpdateMetrics(t.Context(), &metricspb.UpdateMetricsRequest{})

	require.NoError(t, err)
	require.NotNil(t, response)
	require.Zero(t, calls)
	require.Empty(t, auditPublisher.events)
}

func TestMetricsServerRejectsInvalidRequest(t *testing.T) {
	for _, test := range []struct {
		name string
		req  *metricspb.UpdateMetricsRequest
	}{
		{name: "nil request"},
		{name: "nil metric", req: metricspb.UpdateMetricsRequest_builder{Metrics: []*metricspb.Metric{nil}}.Build()},
		{name: "empty id", req: metricspb.UpdateMetricsRequest_builder{Metrics: []*metricspb.Metric{
			metricspb.Metric_builder{Type: metricspb.Metric_GAUGE}.Build(),
		}}.Build()},
		{name: "unknown type", req: metricspb.UpdateMetricsRequest_builder{Metrics: []*metricspb.Metric{
			metricspb.Metric_builder{Id: "Alloc", Type: metricspb.Metric_MType(99)}.Build(),
		}}.Build()},
	} {
		t.Run(test.name, func(t *testing.T) {
			calls := 0
			processor := batchProcessorFunc(func(context.Context, []params.Update) error {
				calls++
				return nil
			})
			auditPublisher := &recordingAudit{}
			server := NewMetricsServer(processor, auditPublisher, zap.NewNop())

			response, err := server.UpdateMetrics(t.Context(), test.req)

			require.Nil(t, response)
			require.Equal(t, codes.InvalidArgument, status.Code(err))
			require.Zero(t, calls)
			require.Empty(t, auditPublisher.events)
		})
	}
}

func TestMetricsServerStorageError(t *testing.T) {
	processorErr := errors.New("storage unavailable")
	processor := batchProcessorFunc(func(context.Context, []params.Update) error {
		return processorErr
	})
	auditPublisher := &recordingAudit{}
	server := NewMetricsServer(processor, auditPublisher, zap.NewNop())

	response, err := server.UpdateMetrics(t.Context(), updateRequest())

	require.Nil(t, response)
	require.Equal(t, codes.Internal, status.Code(err))
	require.Empty(t, auditPublisher.events)
}

func TestMetricsServerAuditErrorDoesNotFailRPC(t *testing.T) {
	processor := batchProcessorFunc(func(context.Context, []params.Update) error {
		return nil
	})
	auditPublisher := &recordingAudit{err: errors.New("audit unavailable")}
	core, logs := observer.New(zap.WarnLevel)
	server := NewMetricsServer(processor, auditPublisher, zap.New(core))

	response, err := server.UpdateMetrics(t.Context(), updateRequest())

	require.NoError(t, err)
	require.NotNil(t, response)
	require.Len(t, auditPublisher.events, 1)
	require.Equal(t, 1, logs.FilterMessage("gRPC audit event publishing failed").Len())
}

func TestMetricsServerUsesRealStorage(t *testing.T) {
	storage := repository.NewMemStorage()
	processor := service.NewBatchProcessor(method.NewGauge(storage, zap.NewNop()), method.NewCounter(storage, zap.NewNop()))
	server := NewMetricsServer(processor, audit.NewPublisher(), zap.NewNop())

	_, err := server.UpdateMetrics(t.Context(), metricspb.UpdateMetricsRequest_builder{Metrics: []*metricspb.Metric{
		metricspb.Metric_builder{Id: "Alloc", Type: metricspb.Metric_GAUGE, Value: 12.5}.Build(),
		metricspb.Metric_builder{Id: "PollCount", Type: metricspb.Metric_COUNTER, Delta: 4}.Build(),
	}}.Build())

	require.NoError(t, err)
	gauge, err := storage.GetGauge(t.Context(), "Alloc")
	require.NoError(t, err)
	require.Equal(t, 12.5, gauge)
	counter, err := storage.GetCounter(t.Context(), "PollCount")
	require.NoError(t, err)
	require.Equal(t, int64(4), counter)
}

func updateRequest() *metricspb.UpdateMetricsRequest {
	return metricspb.UpdateMetricsRequest_builder{Metrics: []*metricspb.Metric{
		metricspb.Metric_builder{Id: "Alloc", Type: metricspb.Metric_GAUGE, Value: 1}.Build(),
	}}.Build()
}
