package audit_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/audit"
	"github.com/stretchr/testify/require"
)

type httpClientFunc func(req *http.Request) (*http.Response, error)

func (f httpClientFunc) Do(req *http.Request) (*http.Response, error) {
	return f(req)
}

type trackingReadCloser struct {
	io.Reader
	closed bool
}

func (b *trackingReadCloser) Close() error {
	b.closed = true
	return nil
}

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
	observer := audit.NewHTTPObserver(server.Client(), server.URL+"/audit")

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

	observer := audit.NewHTTPObserver(server.Client(), server.URL)

	err := observer.Notify(context.Background(), audit.Event{})
	require.Error(t, err)
	require.Contains(t, err.Error(), "500")
}

func TestHTTPObserverNotifyReturnsTransportError(t *testing.T) {
	t.Parallel()

	transportErr := errors.New("transport failed")
	client := httpClientFunc(func(_ *http.Request) (*http.Response, error) {
		return nil, transportErr
	})
	observer := audit.NewHTTPObserver(client, "http://audit.example")

	err := observer.Notify(context.Background(), audit.Event{})
	require.ErrorIs(t, err, transportErr)
}

func TestHTTPObserverNotifyClosesResponseBody(t *testing.T) {
	t.Parallel()

	body := &trackingReadCloser{}
	client := httpClientFunc(func(_ *http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: http.StatusOK, Body: body}, nil
	})
	observer := audit.NewHTTPObserver(client, "http://audit.example")

	require.NoError(t, observer.Notify(context.Background(), audit.Event{}))
	require.True(t, body.closed)
}
