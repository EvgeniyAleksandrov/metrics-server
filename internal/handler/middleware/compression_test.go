package middleware_test

import (
	"compress/gzip"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler/middleware"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

func TestCompressionGzipResponses(t *testing.T) {
	handler := newCompressionTestHandler()
	bodies := []string{`{"id":1}`, `{"id":2,"name":"second"}`}

	for _, body := range bodies {
		response := performCompressionRequest(handler, body)

		require.Equal(t, http.StatusOK, response.Code)
		requireGzipBody(t, response, body)
	}
}

func TestCompressionGzipResponsesParallel(t *testing.T) {
	handler := newCompressionTestHandler()

	for i := range 20 {
		name := fmt.Sprintf("request_%d", i)
		body := fmt.Sprintf(`{"id":%d,"payload":"body_%d"}`, i, i)
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			response := performCompressionRequest(handler, body)

			requireGzipBody(t, response, body)
		})
	}
}

func BenchmarkCompressionDo(b *testing.B) {
	handler := newCompressionTestHandler()
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("X-Test-Body", `{"id":1}`)

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		response := httptest.NewRecorder()
		handler.ServeHTTP(response, req)
	}
}

func newCompressionTestHandler() http.Handler {
	return middleware.NewCompression(zap.NewNop()).Do(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		resp.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(resp, req.Header.Get("X-Test-Body"))
	}))
}

func performCompressionRequest(handler http.Handler, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("X-Test-Body", body)
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, req)

	return response
}

func requireGzipBody(t *testing.T, response *httptest.ResponseRecorder, expected string) {
	t.Helper()

	require.Equal(t, "gzip", response.Header().Get("Content-Encoding"))
	reader, err := gzip.NewReader(response.Body)
	require.NoError(t, err)
	defer func() { _ = reader.Close() }()

	body, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.Equal(t, expected, string(body))
}
