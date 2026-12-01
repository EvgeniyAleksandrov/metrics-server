package audit_test

import (
	"context"
	"errors"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/audit"
	"github.com/stretchr/testify/require"
)

type observerFunc func(ctx context.Context, event audit.Event) error

func (f observerFunc) Notify(ctx context.Context, event audit.Event) error {
	return f(ctx, event)
}

func TestPublisherNotifyWithoutObservers(t *testing.T) {
	t.Parallel()

	publisher := audit.NewPublisher()

	require.NoError(t, publisher.Notify(context.Background(), audit.Event{}))
}

func TestPublisherNotifyCallsAllObserversAndJoinsErrors(t *testing.T) {
	t.Parallel()

	firstErr := errors.New("first observer failed")
	secondErr := errors.New("second observer failed")
	event := audit.Event{TS: 123, Metrics: []string{"Alloc"}, IPAddress: "192.168.0.42"}
	var calls []string

	publisher := audit.NewPublisher(
		observerFunc(func(_ context.Context, got audit.Event) error {
			calls = append(calls, "first")
			require.Equal(t, event, got)
			return firstErr
		}),
		observerFunc(func(_ context.Context, got audit.Event) error {
			calls = append(calls, "second")
			require.Equal(t, event, got)
			return nil
		}),
		observerFunc(func(_ context.Context, got audit.Event) error {
			calls = append(calls, "third")
			require.Equal(t, event, got)
			return secondErr
		}),
	)

	err := publisher.Notify(context.Background(), event)

	require.ErrorIs(t, err, firstErr)
	require.ErrorIs(t, err, secondErr)
	require.Equal(t, []string{"first", "second", "third"}, calls)
}
