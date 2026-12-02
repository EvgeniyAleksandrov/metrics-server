package audit

import (
	"context"
	"errors"
)

// Observer представляет приёмник событий аудита.
// Notify должен доставить event в этот приёмник. Ошибка означает,
// что событие доставить не удалось; nil означает успешную доставку.
type Observer interface {
	Notify(ctx context.Context, event Event) error
}

// Publisher доставляет событие аудита всем зарегистрированным наблюдателям.
type Publisher struct {
	observers []Observer
}

// NewPublisher создаёт рассылку событий для переданных наблюдателей.
func NewPublisher(observers ...Observer) *Publisher {
	return &Publisher{observers: observers}
}

// Notify вызывает всех наблюдателей и объединяет их ошибки через errors.Join.
func (p *Publisher) Notify(ctx context.Context, event Event) error {
	var errs []error

	for _, observer := range p.observers {
		if err := observer.Notify(ctx, event); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}
