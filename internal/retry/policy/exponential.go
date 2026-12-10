package policy

import "time"

//type Policy interface {
//	ShouldRetry(err error) bool
//	Delay(attempt int) *time.Duration
//}

// ExponentialBackoff задаёт линейно растущую задержку и ограничивает число попыток.
type ExponentialBackoff struct {
	maxAttempt int
	step       int
}

// NewExponentialBackOff задаёт максимальное число попыток и шаг задержки в секундах.
func NewExponentialBackOff(maxAttempt, step int) *ExponentialBackoff {
	return &ExponentialBackoff{
		maxAttempt: maxAttempt,
		step:       step,
	}
}

func (b *ExponentialBackoff) ShouldRetry(err error) bool {
	return err != nil
}

// Delay возвращает задержку для попытки или nil, когда исчерпан maxAttempt.
func (b *ExponentialBackoff) Delay(attempt int) *time.Duration {
	if attempt > b.maxAttempt {
		return nil
	}

	delay := time.Duration(b.step)*time.Duration(attempt)*time.Second - time.Second

	return &delay
}
