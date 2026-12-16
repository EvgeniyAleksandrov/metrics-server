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

// ShouldRetry возвращает true для ошибок публикации, кроме окончательного отказа 403.
func (c *SendError) ShouldRetry(err error) bool {
	if errors.Is(err, metric.ErrPublishForbidden) {
		return false
	}

	return errors.Is(err, metric.ErrNotPublished)
}
