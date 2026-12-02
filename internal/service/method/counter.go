package method

import (
	"context"
	"fmt"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler/request/params"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/interfaces"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/repository/values"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/types"
	models "github.com/EvgeniyAleksandrov/metrics-server/internal/model"
)

// Counter реализует операции сервиса для метрик с накапливаемым значением.
type Counter struct {
	storage interfaces.Storage
	logger  interfaces.Logger
}

func NewCounter(storage interfaces.Storage, logger interfaces.Logger) *Counter {
	return &Counter{
		storage: storage,
		logger:  logger,
	}
}

// Update добавляет переданное приращение к текущему значению counter.
func (c *Counter) Update(ctx context.Context, updateParams params.Update) error {
	if err := c.storage.AddCounter(ctx, values.Counter{Name: updateParams.ID, Delta: *updateParams.Delta}); err != nil {
		return fmt.Errorf("add counter value: %w", err)
	}

	return nil
}

// UpdateBatch добавляет приращения ко всем переданным counter-метрикам.
func (c *Counter) UpdateBatch(ctx context.Context, updates []params.Update) error {
	counters := make([]values.Counter, 0, len(updates))
	for _, update := range updates {
		counters = append(counters, values.Counter{Name: update.ID, Delta: *update.Delta})
	}

	if err := c.storage.AddCounters(ctx, counters); err != nil {
		return fmt.Errorf("add counters: %w", err)
	}

	return nil
}

// Get возвращает накопленное значение counter с указанным именем.
func (c *Counter) Get(ctx context.Context, name string) (*models.Metrics, error) {
	counterValue, err := c.storage.GetCounter(ctx, name)
	if err != nil {
		return nil, fmt.Errorf("get counter value: %w", err)
	}

	return &models.Metrics{
		ID:    name,
		MType: models.Counter,
		Delta: &counterValue,
	}, nil
}

func (c *Counter) GetAll(ctx context.Context) (map[string]string, error) {
	counterValues, err := c.storage.GetAllCounterValues(ctx)
	if err != nil {
		return nil, fmt.Errorf("get all counter values: %w", err)
	}

	getValues := make(map[string]string, len(counterValues))

	for name, counterValue := range counterValues {
		getValues[name] = types.Counter(counterValue).String()
	}

	return getValues, nil
}

func (c *Counter) GetType() string {
	return models.Counter
}
