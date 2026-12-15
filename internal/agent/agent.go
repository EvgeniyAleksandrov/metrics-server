package agent

import (
	"context"
	"sync"
	"time"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/resource"
	"go.uber.org/zap"
)

type ResourceManager interface {
	Update() error
	Get(resourceType resource.Type) (resource.Resource, error)
}

type MetricGetter interface {
	Resource() resource.Type
	GetAll(resource.Resource) ([]*metric.Metric, error)
}

type MetricPublisher interface {
	PublishBatch(ctx context.Context, server string, metrics []*metric.Metric) error
}

type Logger interface {
	Fatal(msg string, fields ...zap.Field)
	Info(msg string, flags ...zap.Field)
	Warn(msg string, flags ...zap.Field)
}

type Hasher interface {
	MakeHash(msg string) string
}

// Agent периодически собирает метрики из ресурсов и распределяет их отправку между рабочими горутинами.
type Agent struct {
	resourceManager ResourceManager
	metricPublisher MetricPublisher
	logger          Logger
	serverURL       string
	metricGetters   []MetricGetter
	pullInterval    time.Duration
	reportInterval  time.Duration
	shutdownTimeout time.Duration
	numOfWorkers    int
}

// NewAgent проверяет наличие ресурсов у всех получателей и собирает агента с заданными интервалами, числом отправщиков и сроком graceful shutdown.
func NewAgent(
	resourceManager ResourceManager,
	metricGetters []MetricGetter,
	metricPublisher MetricPublisher,
	serverURL string,
	pullInterval time.Duration,
	reportInterval time.Duration,
	numOfWorkers int,
	logger Logger,
	shutdownTimeout time.Duration,
) *Agent {
	for _, mGetter := range metricGetters {
		resType := mGetter.Resource()
		if _, err := resourceManager.Get(resType); err != nil {
			logger.Fatal(
				"Resource types not found",
				zap.String("resourceType", string(resType)),
				zap.Error(err),
			)
		}

		logger.Info("Resource added", zap.String("resourceType", string(resType)))
	}

	return &Agent{
		resourceManager: resourceManager,
		metricGetters:   metricGetters,
		metricPublisher: metricPublisher,
		serverURL:       serverURL,
		pullInterval:    pullInterval,
		reportInterval:  reportInterval,
		shutdownTimeout: shutdownTimeout,
		numOfWorkers:    numOfWorkers,
		logger:          logger,
	}
}

// Run запускает сборщик и отправщики, а после отмены контекста ограниченное время ждёт отправки всех принятых метрик.
func (a *Agent) Run(ctx context.Context) {
	metricsQueue := make(chan []*metric.Metric)
	publishCtx, cancelPublish := context.WithCancel(context.WithoutCancel(ctx))
	defer cancelPublish()

	var wg sync.WaitGroup

	wg.Go(func() {
		defer close(metricsQueue)
		a.runCollectorJob(ctx, publishCtx, metricsQueue)
	})

	for i := 0; i < a.numOfWorkers; i++ {

		wg.Go(func() {
			a.runPublisherJob(publishCtx, metricsQueue, i+1)
		})
	}

	done := make(chan struct{})
	go func() {
		wg.Wait()
		close(done)
	}()

	<-ctx.Done()

	timer := time.NewTimer(a.shutdownTimeout)
	defer timer.Stop()

	select {
	case <-done:
		a.logger.Info("Agent finished")
	case <-timer.C:
		cancelPublish()
		a.logger.Warn(
			"Agent shutdown timed out",
			zap.Duration("timeout", a.shutdownTimeout),
		)
	}
}

func (a *Agent) runPublisherJob(ctx context.Context, metricsQueue <-chan []*metric.Metric, workerNum int) {
	for {
		select {
		case <-ctx.Done():
			return
		case metrics, ok := <-metricsQueue:
			if !ok {
				return
			}
			if ctx.Err() != nil {
				return
			}

			if err := a.metricPublisher.PublishBatch(ctx, a.serverURL, metrics); err != nil && ctx.Err() == nil {
				a.logger.Warn(
					"Publish metrics batch error",
					zap.Int("batchSize", len(metrics)),
					zap.Int("numOfWorker", workerNum),
					zap.Error(err),
				)
			}
		}
	}
}

func (a *Agent) runCollectorJob(ctx context.Context, publishCtx context.Context, metricsQueue chan<- []*metric.Metric) {
	pullTicker := time.NewTicker(a.pullInterval)
	defer pullTicker.Stop()

	publishDelayTicker := time.NewTicker(a.reportInterval)
	defer publishDelayTicker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-pullTicker.C:
			if ctx.Err() != nil {
				return
			}
			if err := a.resourceManager.Update(); err != nil {
				a.logger.Warn("Update metrics error", zap.Error(err))
			}
		case <-publishDelayTicker.C:
			if ctx.Err() != nil {
				return
			}
			allMetrics := make([]*metric.Metric, 0)

			for _, mGetter := range a.metricGetters {
				res, err := a.resourceManager.Get(mGetter.Resource())
				if err != nil {
					a.logger.Warn("Get resource error", zap.Error(err))
					continue
				}

				metrics, err := mGetter.GetAll(res)
				if err != nil {
					a.logger.Warn("Get metric error", zap.Error(err))
					continue
				}

				allMetrics = append(allMetrics, metrics...)
			}

			if len(allMetrics) == 0 {
				continue
			}

			select {
			case metricsQueue <- allMetrics:
			case <-publishCtx.Done():
				return
			}
		}
	}
}
