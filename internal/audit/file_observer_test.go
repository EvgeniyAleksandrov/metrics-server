package audit_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/audit"
	"github.com/stretchr/testify/require"
)

func TestFileObserverCreatesFileAndAppendsEvents(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "audit.log")
	observer := audit.NewFileObserver(path)
	events := []audit.Event{
		{TS: 123, Metrics: []string{"Alloc"}, IPAddress: "192.168.0.42"},
		{TS: 456, Metrics: []string{"Frees", "Alloc"}, IPAddress: "192.168.0.43"},
	}

	for _, event := range events {
		require.NoError(t, observer.Notify(context.Background(), event))
	}

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	require.Len(t, lines, len(events))

	for i, line := range lines {
		var got audit.Event
		require.NoError(t, json.Unmarshal([]byte(line), &got))
		require.Equal(t, events[i], got)
	}
}

func TestFileObserverConcurrentNotify(t *testing.T) {
	t.Parallel()

	const eventCount = 20

	path := filepath.Join(t.TempDir(), "audit.log")
	observer := audit.NewFileObserver(path)
	var wg sync.WaitGroup
	errs := make(chan error, eventCount)

	for i := 0; i < eventCount; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			event := audit.Event{TS: int64(i), Metrics: []string{fmt.Sprintf("Metric%d", i)}}
			if err := observer.Notify(context.Background(), event); err != nil {
				errs <- err
			}
		}()
	}

	wg.Wait()
	close(errs)

	for err := range errs {
		require.NoError(t, err)
	}

	data, err := os.ReadFile(path)
	require.NoError(t, err)
	lines := strings.Split(strings.TrimSuffix(string(data), "\n"), "\n")
	require.Len(t, lines, eventCount)

	for _, line := range lines {
		var event audit.Event
		require.NoError(t, json.Unmarshal([]byte(line), &event))
	}
}
