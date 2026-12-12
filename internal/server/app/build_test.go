package app

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/config"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/interfaces"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestBuildServerServesMetrics(t *testing.T) {
	server := buildTestServer(t, false)

	request(t, server, http.MethodGet, "/ping", "", http.StatusOK)
	request(t, server, http.MethodPost, "/update/", `{"id":"Alloc","type":"gauge","value":12.5}`, http.StatusOK)

	response := request(t, server, http.MethodPost, "/value/", `{"id":"Alloc","type":"gauge"}`, http.StatusOK)
	require.JSONEq(t, `{"id":"Alloc","type":"gauge","value":12.5}`, response.Body.String())
}

func TestBuildServerProfilerDisabled(t *testing.T) {
	server := buildTestServer(t, false)

	require.Nil(t, server.pprofServer)
	request(t, server, http.MethodGet, "/debug/pprof/", "", http.StatusNotFound)
	request(t, server, http.MethodGet, "/debug/pprof/heap", "", http.StatusNotFound)
	request(t, server, http.MethodGet, "/ping", "", http.StatusOK)
}

func TestBuildServerProfilerEnabled(t *testing.T) {
	server := buildTestServer(t, true)

	require.NotNil(t, server.pprofServer)
	request(t, server, http.MethodGet, "/debug/pprof/", "", http.StatusNotFound)
	request(t, server, http.MethodGet, "/debug/pprof/heap", "", http.StatusNotFound)

	response := pprofRequest(t, server, http.MethodGet, "/debug/pprof/", "", http.StatusOK)
	require.Contains(t, response.Body.String(), "Types of profiles available")

	response = pprofRequest(t, server, http.MethodGet, "/debug/pprof/heap", "", http.StatusOK)
	require.NotEmpty(t, response.Body.Bytes())
}

func TestServerRunGracefulShutdown(t *testing.T) {
	storage := &closeTrackingStorage{}
	server := &Server{
		httpServer: &http.Server{Addr: "127.0.0.1:0"},
		storage:    storage,
		logger:     zap.NewNop(),
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.NoError(t, server.Run(ctx))
	require.Equal(t, 1, storage.closeCount)
}

func TestServerRunServesMetricsAndProfiler(t *testing.T) {
	server := newTestServer(t, true)
	server.httpServer.Addr = availableAddress(t)
	server.pprofServer.Addr = availableAddress(t)
	storage := &closeTrackingStorage{Storage: server.storage}
	server.storage = storage

	ctx, cancel := context.WithCancel(context.Background())
	errChan := make(chan error, 1)
	go func() {
		errChan <- server.Run(ctx)
	}()

	requireHTTPStatus(t, server.httpServer.Addr, "/ping", http.StatusOK)
	requireHTTPStatus(t, server.pprofServer.Addr, "/debug/pprof/", http.StatusOK)

	cancel()
	require.NoError(t, <-errChan)
	require.Equal(t, 1, storage.closeCount)
	requireHTTPUnavailable(t, server.httpServer.Addr)
	requireHTTPUnavailable(t, server.pprofServer.Addr)
}

func TestServerRunStopsMetricsWhenProfilerFails(t *testing.T) {
	occupiedListener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, occupiedListener.Close()) })

	server := newTestServer(t, true)
	server.httpServer.Addr = availableAddress(t)
	server.pprofServer.Addr = occupiedListener.Addr().String()
	storage := &closeTrackingStorage{Storage: server.storage}
	server.storage = storage

	err = server.Run(context.Background())
	require.ErrorContains(t, err, "pprof server")
	require.Equal(t, 1, storage.closeCount)
	requireHTTPUnavailable(t, server.httpServer.Addr)
}

func buildTestServer(t *testing.T, pprofEnabled bool) *Server {
	t.Helper()

	server := newTestServer(t, pprofEnabled)
	t.Cleanup(server.storage.Close)
	return server
}

func newTestServer(t *testing.T, pprofEnabled bool) *Server {
	t.Helper()

	server, err := BuildServer(context.Background(), &config.Server{
		Address:       "127.0.0.1:0",
		StoreInterval: -1,
		FilePath:      filepath.Join(t.TempDir(), "metrics.json"),
		PprofEnabled:  pprofEnabled,
		PprofAddress:  "127.0.0.1:0",
	}, zap.NewNop())
	require.NoError(t, err)
	return server
}

func request(t *testing.T, server *Server, method, target, body string, status int) *httptest.ResponseRecorder {
	t.Helper()

	return handlerRequest(t, server.httpServer.Handler, method, target, body, status)
}

func pprofRequest(t *testing.T, server *Server, method, target, body string, status int) *httptest.ResponseRecorder {
	t.Helper()

	require.NotNil(t, server.pprofServer)
	return handlerRequest(t, server.pprofServer.Handler, method, target, body, status)
}

func handlerRequest(t *testing.T, handler http.Handler, method, target, body string, status int) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)
	require.Equal(t, status, response.Code)

	return response
}

func availableAddress(t *testing.T) string {
	t.Helper()

	listener, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	address := listener.Addr().String()
	require.NoError(t, listener.Close())
	return address
}

func requireHTTPStatus(t *testing.T, address, path string, status int) {
	t.Helper()

	client := &http.Client{Timeout: 100 * time.Millisecond}
	require.Eventually(t, func() bool {
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+address+path, nil)
		if err != nil {
			return false
		}
		response, err := client.Do(req)
		if err != nil {
			return false
		}
		defer func() { _ = response.Body.Close() }()
		return response.StatusCode == status
	}, 5*time.Second, 20*time.Millisecond)
}

func requireHTTPUnavailable(t *testing.T, address string) {
	t.Helper()

	client := &http.Client{Timeout: 100 * time.Millisecond}
	req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "http://"+address, nil)
	require.NoError(t, err)
	response, err := client.Do(req)
	if response != nil {
		_ = response.Body.Close()
	}
	require.Error(t, err)
}

type closeTrackingStorage struct {
	interfaces.Storage
	closeCount int
}

func (s *closeTrackingStorage) Close() {
	s.closeCount++
	if s.Storage != nil {
		s.Storage.Close()
	}
}
