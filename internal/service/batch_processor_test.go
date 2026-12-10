package service_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler/request/params"
	models "github.com/EvgeniyAleksandrov/metrics-server/internal/model"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/service"
	"github.com/stretchr/testify/require"
)

func TestBatchProcessorGroupsUpdates(t *testing.T) {
	gauge := &batchMethodStub{metricType: models.Gauge}
	counter := &batchMethodStub{metricType: models.Counter}
	sut := service.NewBatchProcessor(gauge, counter)

	updates := []params.Update{
		{ID: "gauge_1", MType: models.Gauge},
		{ID: "counter_1", MType: models.Counter},
		{ID: "gauge_2", MType: models.Gauge},
		{ID: "counter_2", MType: models.Counter},
	}

	err := sut.UpdateBatch(context.Background(), updates)

	require.NoError(t, err)

	require.Equal(t, 1, gauge.calls)
	require.Equal(t, []params.Update{updates[0], updates[2]}, gauge.updates)

	require.Equal(t, 1, counter.calls)
	require.Equal(t, []params.Update{updates[1], updates[3]}, counter.updates)
}

func TestBatchProcessorEmptyBatchDoesNotCallMethods(t *testing.T) {
	gauge := &batchMethodStub{metricType: models.Gauge}
	counter := &batchMethodStub{metricType: models.Counter}
	sut := service.NewBatchProcessor(gauge, counter)

	err := sut.UpdateBatch(context.Background(), nil)

	require.NoError(t, err)

	require.Zero(t, gauge.calls)
	require.Zero(t, counter.calls)
}

func TestBatchProcessorUnsupportedTypeDoesNotCallMethods(t *testing.T) {
	gauge := &batchMethodStub{metricType: models.Gauge}
	counter := &batchMethodStub{metricType: models.Counter}
	sut := service.NewBatchProcessor(gauge, counter)

	updates := []params.Update{
		{ID: "gauge_1", MType: models.Gauge},
		{ID: "unknown", MType: "unknown"},
		{ID: "counter_1", MType: models.Counter},
	}

	err := sut.UpdateBatch(context.Background(), updates)

	require.ErrorIs(t, err, service.ErrUnsupportedProcessMethod)

	require.Zero(t, gauge.calls)
	require.Zero(t, counter.calls)
}

func BenchmarkBatchProcessorUpdateBatch(b *testing.B) {
	gauge := &batchMethodStub{metricType: models.Gauge}
	counter := &batchMethodStub{metricType: models.Counter}
	sut := service.NewBatchProcessor(gauge, counter)

	updates := make([]params.Update, 0, 100)
	for i := 0; i < 50; i++ {
		updates = append(updates,
			params.Update{ID: fmt.Sprintf("gauge_%d", i), MType: models.Gauge},
			params.Update{ID: fmt.Sprintf("counter_%d", i), MType: models.Counter},
		)
	}

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		_ = sut.UpdateBatch(context.Background(), updates)
	}
}

type batchMethodStub struct {
	metricType string
	updates    []params.Update
	calls      int
}

func (m *batchMethodStub) GetType() string {
	return m.metricType
}

func (m *batchMethodStub) UpdateBatch(_ context.Context, updates []params.Update) error {
	m.calls++
	m.updates = updates

	return nil
}
