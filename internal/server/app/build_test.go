package app

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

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

	request(t, server, http.MethodGet, "/debug/pprof/", "", http.StatusNotFound)
	request(t, server, http.MethodGet, "/debug/pprof/heap", "", http.StatusNotFound)
	request(t, server, http.MethodGet, "/ping", "", http.StatusOK)
}

func TestBuildServerProfilerEnabled(t *testing.T) {
	server := buildTestServer(t, true)

	response := request(t, server, http.MethodGet, "/debug/pprof/", "", http.StatusOK)
	require.Contains(t, response.Body.String(), "Types of profiles available")

	response = request(t, server, http.MethodGet, "/debug/pprof/heap", "", http.StatusOK)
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
	require.True(t, storage.closed)
}

func buildTestServer(t *testing.T, pprofEnabled bool) *Server {
	t.Helper()

	server, err := BuildServer(context.Background(), &config.Server{
		Address:       "127.0.0.1:0",
		StoreInterval: -1,
		FilePath:      filepath.Join(t.TempDir(), "metrics.json"),
		PprofEnabled:  pprofEnabled,
	}, zap.NewNop())
	require.NoError(t, err)
	t.Cleanup(server.storage.Close)

	return server
}

func request(t *testing.T, server *Server, method, target, body string, status int) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequest(method, target, strings.NewReader(body))
	response := httptest.NewRecorder()
	server.httpServer.Handler.ServeHTTP(response, req)
	require.Equal(t, status, response.Code)

	return response
}

type closeTrackingStorage struct {
	interfaces.Storage
	closed bool
}

func (s *closeTrackingStorage) Close() {
	s.closed = true
}
