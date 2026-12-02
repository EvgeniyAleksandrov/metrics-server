package publisher

import (
	"errors"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric"
)

// SendError определяет ошибки отправки метрик, для которых разрешён повтор.
type SendError struct{}

func NewSendError() *SendError {
	return &SendError{}
}

// ShouldRetry возвращает true, если ошибка содержит metric.ErrNotPublished.
func (c *SendError) ShouldRetry(err error) bool {
	return errors.Is(err, metric.ErrNotPublished)
}
