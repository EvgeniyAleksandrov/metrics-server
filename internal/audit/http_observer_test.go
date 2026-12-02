package audit_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/audit"
	"github.com/stretchr/testify/require"
)

func TestHTTPObserverNotifySendsEvent(t *testing.T) {
	t.Parallel()

	type receivedRequest struct {
		method      string
		path        string
		contentType string
		event       audit.Event
	}

	received := make(chan receivedRequest, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var event audit.Event
		if err := json.NewDecoder(r.Body).Decode(&event); err != nil {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		received <- receivedRequest{
			method:      r.Method,
			path:        r.URL.Path,
			contentType: r.Header.Get("Content-Type"),
			event:       event,
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer server.Close()

	event := audit.Event{TS: 123, Metrics: []string{"Alloc", "Frees"}, IPAddress: "192.168.0.42"}
	observer := audit.NewHTTPObserver(server.URL + "/audit")

	require.NoError(t, observer.Notify(context.Background(), event))
	got := <-received
	require.Equal(t, http.MethodPost, got.method)
	require.Equal(t, "/audit", got.path)
	require.Equal(t, "application/json", got.contentType)
	require.Equal(t, event, got.event)
}

func TestHTTPObserverNotifyRejectsNon2xxStatus(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	observer := audit.NewHTTPObserver(server.URL)

	err := observer.Notify(context.Background(), audit.Event{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "500")
}

func TestHTTPObserverNotifyRejectsRedirect(t *testing.T) {
	t.Parallel()

	redirected := make(chan struct{}, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/receiver" {
			redirected <- struct{}{}
			w.WriteHeader(http.StatusNoContent)
			return
		}
		http.Redirect(w, r, "/receiver", http.StatusFound)
	}))
	defer server.Close()

	observer := audit.NewHTTPObserver(server.URL + "/audit")

	err := observer.Notify(context.Background(), audit.Event{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "302")
	select {
	case <-redirected:
		require.Fail(t, "audit observer followed redirect")
	default:
	}
}

func TestHTTPObserverNotifyReturnsTransportError(t *testing.T) {
	t.Parallel()

	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {}))
	server.Close()
	observer := audit.NewHTTPObserver(server.URL)

	err := observer.Notify(context.Background(), audit.Event{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "send audit event")
}
