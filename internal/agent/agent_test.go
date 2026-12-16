package agent_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/agent"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/types"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/resource"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"go.uber.org/zap/zaptest/observer"
)

func TestAgentRunFinishesActivePublishAfterCancel(t *testing.T) {
	publisher := &recordingPublisher{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	a := newTestAgent(publisher, newTestGetter(testMetric(metric.Alloc)))
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() {
		a.Run(ctx)
		close(runDone)
	}()

	waitForSignal(t, publisher.started, "publish did not start")
	cancel()

	select {
	case <-runDone:
		t.Fatal("agent finished before active publish was released")
	case <-time.After(100 * time.Millisecond):
	}

	close(publisher.release)
	waitForSignal(t, runDone, "agent did not finish after active publish was released")
	publisher.requireMetrics(t, []metric.Name{metric.Alloc})
}

func TestAgentRunDrainsPendingMetricsAfterCancel(t *testing.T) {
	publisher := &recordingPublisher{
		started: make(chan struct{}),
		release: make(chan struct{}),
	}
	a := newTestAgent(publisher, newTestGetter(
		testMetric(metric.Alloc),
		testMetric(metric.HeapAlloc),
		testMetric(metric.Sys),
	))
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() {
		a.Run(ctx)
		close(runDone)
	}()

	waitForSignal(t, publisher.started, "publish did not start")
	cancel()
	close(publisher.release)

	waitForSignal(t, runDone, "agent did not drain pending metrics")
	publisher.requireMetrics(t, []metric.Name{metric.Alloc, metric.HeapAlloc, metric.Sys})
}

func TestAgentRunFinishesCurrentBatchAfterCancel(t *testing.T) {
	getter := newTestGetter(
		testMetric(metric.Alloc),
		testMetric(metric.HeapAlloc),
	)
	getter.started = make(chan struct{})
	getter.release = make(chan struct{})
	publisher := &recordingPublisher{}
	a := newTestAgent(publisher, getter)
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() {
		a.Run(ctx)
		close(runDone)
	}()

	waitForSignal(t, getter.started, "metric collection did not start")
	cancel()
	close(getter.release)

	waitForSignal(t, runDone, "agent did not finish the current batch")
	publisher.requireMetrics(t, []metric.Name{metric.Alloc, metric.HeapAlloc})
	require.Equal(t, 1, publisher.calls)
}

func TestAgentRunCancelsPublishAfterShutdownTimeout(t *testing.T) {
	publisher := newContextBlockingPublisher()
	core, logs := observer.New(zap.DebugLevel)
	const shutdownTimeout = 50 * time.Millisecond
	a := newTestAgentWithConfig(
		publisher,
		newTestGetter(testMetric(metric.Alloc)),
		zap.New(core),
		shutdownTimeout,
	)
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() {
		a.Run(ctx)
		close(runDone)
	}()

	waitForSignal(t, publisher.started, "publish did not start")
	cancel()

	waitForSignal(t, runDone, "agent did not finish after shutdown timeout")
	publisher.requireCanceled(t)
	requireShutdownTimeoutLog(t, logs, shutdownTimeout)
}

func TestAgentRunBlockedCollectorAfterShutdownTimeout(t *testing.T) {
	publisher := newContextBlockingPublisher()
	core, logs := observer.New(zap.DebugLevel)
	const shutdownTimeout = 50 * time.Millisecond
	a := newTestAgentWithConfig(
		publisher,
		newTestGetter(
			testMetric(metric.Alloc),
			testMetric(metric.HeapAlloc),
			testMetric(metric.Sys),
		),
		zap.New(core),
		shutdownTimeout,
	)
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() {
		a.Run(ctx)
		close(runDone)
	}()

	waitForSignal(t, publisher.started, "publish did not start")
	cancel()

	waitForSignal(t, runDone, "agent did not finish with a blocked collector")
	publisher.requireCanceled(t)
	requireShutdownTimeoutLog(t, logs, shutdownTimeout)
}

func TestAgentRunReturnsAfterShutdownTimeoutWithNonCooperativePublisher(t *testing.T) {
	publisher := &nonCooperativePublisher{
		started:  make(chan struct{}),
		release:  make(chan struct{}),
		finished: make(chan struct{}),
	}
	core, logs := observer.New(zap.DebugLevel)
	const shutdownTimeout = 50 * time.Millisecond
	a := newTestAgentWithConfig(
		publisher,
		newTestGetter(testMetric(metric.Alloc)),
		zap.New(core),
		shutdownTimeout,
	)
	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan struct{})
	go func() {
		a.Run(ctx)
		close(runDone)
	}()

	var releaseOnce sync.Once
	releasePublisher := func() {
		releaseOnce.Do(func() {
			close(publisher.release)
		})
		waitForSignal(t, publisher.finished, "publisher did not finish after release")
	}
	t.Cleanup(releasePublisher)

	waitForSignal(t, publisher.started, "publish did not start")
	cancel()

	waitForSignal(t, runDone, "agent waited for a non-cooperative publisher")
	requireShutdownTimeoutLog(t, logs, shutdownTimeout)
	releasePublisher()
}

type nonCooperativePublisher struct {
	started  chan struct{}
	release  chan struct{}
	finished chan struct{}
}

func (p *nonCooperativePublisher) PublishBatch(_ context.Context, _ string, _ []*metric.Metric) error {
	close(p.started)
	<-p.release
	close(p.finished)

	return nil
}

type contextBlockingPublisher struct {
	started chan struct{}
	once    sync.Once
	ctxErr  chan error
}

func newContextBlockingPublisher() *contextBlockingPublisher {
	return &contextBlockingPublisher{
		started: make(chan struct{}),
		ctxErr:  make(chan error, 1),
	}
}

func (p *contextBlockingPublisher) PublishBatch(ctx context.Context, _ string, _ []*metric.Metric) error {
	p.once.Do(func() {
		close(p.started)
	})
	<-ctx.Done()
	p.ctxErr <- ctx.Err()

	return ctx.Err()
}

func (p *contextBlockingPublisher) requireCanceled(t *testing.T) {
	t.Helper()

	select {
	case err := <-p.ctxErr:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(5 * time.Second):
		t.Fatal("publish context was not canceled")
	}
}

func requireShutdownTimeoutLog(t *testing.T, logs *observer.ObservedLogs, shutdownTimeout time.Duration) {
	t.Helper()

	entries := logs.FilterMessage("Agent shutdown timed out").All()
	require.Len(t, entries, 1)
	require.Equal(t, shutdownTimeout, entries[0].ContextMap()["timeout"])
	require.Zero(t, logs.FilterMessage("Agent finished").Len())
	require.Zero(t, logs.FilterMessage("Publish metrics batch error").Len())
}

type testResource struct {
	resourceType resource.Type
}

func (r *testResource) Update() error {
	return nil
}

func (r *testResource) Type() resource.Type {
	return r.resourceType
}

func (r *testResource) Get() any {
	return nil
}

type testGetter struct {
	resourceType resource.Type
	metrics      []*metric.Metric
	started      chan struct{}
	release      chan struct{}
}

func newTestGetter(metrics ...*metric.Metric) *testGetter {
	return &testGetter{
		resourceType: resource.Type("test"),
		metrics:      metrics,
	}
}

func (g *testGetter) Resource() resource.Type {
	return g.resourceType
}

func (g *testGetter) GetAll(resource.Resource) ([]*metric.Metric, error) {
	if g.started != nil {
		close(g.started)
	}
	if g.release != nil {
		<-g.release
	}

	return g.metrics, nil
}

type recordingPublisher struct {
	started chan struct{}
	release chan struct{}
	once    sync.Once
	mu      sync.Mutex
	names   []metric.Name
	ctxErrs []error
	calls   int
}

func (p *recordingPublisher) PublishBatch(ctx context.Context, _ string, metrics []*metric.Metric) error {
	p.once.Do(func() {
		if p.started != nil {
			close(p.started)
		}
	})
	if p.release != nil {
		<-p.release
	}

	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls++
	for _, m := range metrics {
		p.names = append(p.names, m.Name())
	}
	p.ctxErrs = append(p.ctxErrs, ctx.Err())

	return nil
}

func (p *recordingPublisher) requireMetrics(t *testing.T, names []metric.Name) {
	t.Helper()

	p.mu.Lock()
	defer p.mu.Unlock()
	require.Equal(t, names, p.names)
	for _, err := range p.ctxErrs {
		require.NoError(t, err)
	}
}

func newTestAgent(publisher agent.MetricPublisher, getter agent.MetricGetter) *agent.Agent {
	return newTestAgentWithConfig(publisher, getter, zap.NewNop(), time.Second)
}

func newTestAgentWithConfig(
	publisher agent.MetricPublisher,
	getter agent.MetricGetter,
	logger *zap.Logger,
	shutdownTimeout time.Duration,
) *agent.Agent {
	return agent.NewAgent(
		resource.NewManager(&testResource{resourceType: getter.Resource()}),
		[]agent.MetricGetter{getter},
		publisher,
		"localhost:8080",
		time.Hour,
		10*time.Millisecond,
		1,
		logger,
		shutdownTimeout,
	)
}

func testMetric(name metric.Name) *metric.Metric {
	return metric.NewMetric(name, types.Gauge(1))
}

func waitForSignal(t *testing.T, signal <-chan struct{}, message string) {
	t.Helper()

	select {
	case <-signal:
	case <-time.After(5 * time.Second):
		t.Fatal(message)
	}
}
