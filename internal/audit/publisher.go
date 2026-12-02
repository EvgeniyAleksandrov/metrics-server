package audit

import (
	"context"
	"errors"
)

type Observer interface {
	Notify(ctx context.Context, event Event) error
}

type Publisher struct {
	observers []Observer
}

func NewPublisher(observers ...Observer) *Publisher {
	return &Publisher{observers: observers}
}

func (p *Publisher) Notify(ctx context.Context, event Event) error {
	var errs []error

	for _, observer := range p.observers {
		if err := observer.Notify(ctx, event); err != nil {
			errs = append(errs, err)
		}
	}

	return errors.Join(errs...)
}
