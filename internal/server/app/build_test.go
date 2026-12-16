package app

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/hex"
	"encoding/pem"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/config"
	metriccrypto "github.com/EvgeniyAleksandrov/metrics-server/internal/crypto"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/hash"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/http/headers"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/interfaces"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/repository/values"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/repository"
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

func TestServerRunReturnsStorageCloseError(t *testing.T) {
	closeErr := errors.New("close storage")
	storage := &closeTrackingStorage{closeErr: closeErr}
	server := &Server{
		httpServer: &http.Server{Addr: "127.0.0.1:0"},
		storage:    storage,
		logger:     zap.NewNop(),
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	require.ErrorIs(t, server.Run(ctx), closeErr)
	require.Equal(t, 1, storage.closeCount)
}

func TestServerRunFinishesActiveRequestBeforeStorageClose(t *testing.T) {
	filePath := filepath.Join(t.TempDir(), "metrics.json")
	fileStorage := repository.NewStorageSaver(
		context.Background(),
		repository.NewMemStorage(),
		filePath,
		zap.NewNop(),
		3600,
	)
	storage := &closeTrackingStorage{Storage: fileStorage}

	requestStarted := make(chan struct{})
	releaseRequest := make(chan struct{})
	router := http.NewServeMux()
	router.HandleFunc("/ping", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	router.HandleFunc("/update/", func(w http.ResponseWriter, r *http.Request) {
		close(requestStarted)
		<-releaseRequest
		if err := storage.SetGauge(r.Context(), values.Gauge{Name: "Alloc", Value: 12.5}); err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	})

	server := &Server{
		httpServer: &http.Server{Addr: availableAddress(t), Handler: router},
		storage:    storage,
		logger:     zap.NewNop(),
	}
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() {
		runErr <- server.Run(ctx)
	}()

	requireHTTPStatus(t, server.httpServer.Addr, "/ping", http.StatusOK)

	type requestResult struct {
		statusCode int
		err        error
	}
	requestDone := make(chan requestResult, 1)
	go func() {
		request, err := http.NewRequestWithContext(
			t.Context(),
			http.MethodPost,
			"http://"+server.httpServer.Addr+"/update/",
			strings.NewReader(`{"id":"Alloc","type":"gauge","value":12.5}`),
		)
		if err != nil {
			requestDone <- requestResult{err: err}
			return
		}
		response, err := http.DefaultClient.Do(request)
		if err != nil {
			requestDone <- requestResult{err: err}
			return
		}
		_ = response.Body.Close()
		requestDone <- requestResult{statusCode: response.StatusCode}
	}()

	select {
	case <-requestStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("request did not start")
	}
	cancel()

	select {
	case err := <-runErr:
		t.Fatalf("server stopped before active request finished: %v", err)
	case <-time.After(100 * time.Millisecond):
	}

	close(releaseRequest)
	select {
	case result := <-requestDone:
		require.NoError(t, result.err)
		require.Equal(t, http.StatusOK, result.statusCode)
	case <-time.After(5 * time.Second):
		t.Fatal("active request did not finish")
	}

	select {
	case err := <-runErr:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("server did not shut down")
	}
	require.Equal(t, 1, storage.closeCount)

	data, err := os.ReadFile(filePath)
	require.NoError(t, err)
	require.JSONEq(t, `[{"id":"Alloc","type":"gauge","value":12.5}]`, string(data))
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

	server := newTestServer(t, true, 3600)
	server.httpServer.Addr = availableAddress(t)
	server.pprofServer.Addr = occupiedListener.Addr().String()
	storage := &closeTrackingStorage{Storage: server.storage}
	server.storage = storage

	errChan := make(chan error, 1)
	go func() {
		errChan <- server.Run(context.Background())
	}()

	select {
	case err = <-errChan:
		require.ErrorContains(t, err, "pprof server")
	case <-time.After(5 * time.Second):
		t.Fatal("server did not stop storage after listener error")
	}
	require.Equal(t, 1, storage.closeCount)
	requireHTTPUnavailable(t, server.httpServer.Addr)
}

func buildTestServer(t *testing.T, pprofEnabled bool) *Server {
	t.Helper()

	server := newTestServer(t, pprofEnabled)
	t.Cleanup(func() { require.NoError(t, server.storage.Close()) })
	return server
}

func newTestServer(t *testing.T, pprofEnabled bool, storeIntervals ...int) *Server {
	t.Helper()

	storeInterval := -1
	if len(storeIntervals) > 0 {
		storeInterval = storeIntervals[0]
	}

	server, err := BuildServer(context.Background(), &config.Server{
		Address:       "127.0.0.1:0",
		StoreInterval: storeInterval,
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
	closeErr   error
}

func (s *closeTrackingStorage) Close() error {
	s.closeCount++
	if s.Storage != nil {
		return s.Storage.Close()
	}

	return s.closeErr
}

func TestBuildServerRejectsInvalidCryptoKey(t *testing.T) {
	server, err := BuildServer(context.Background(), &config.Server{
		Address:       "127.0.0.1:0",
		StoreInterval: -1,
		FilePath:      filepath.Join(t.TempDir(), "metrics.json"),
		CryptoKey:     filepath.Join(t.TempDir(), "missing.pem"),
	}, zap.NewNop())

	require.Nil(t, server)
	require.ErrorContains(t, err, "load private crypto key")
}

func TestBuildServerEncryptedRequestFullChain(t *testing.T) {
	server, privateKey := buildCryptoTestServer(t, "signing-key")
	jsonBody := []byte(`{"id":"CryptoGauge","type":"gauge","value":10.25}`)
	response := performEncryptedRequest(t, server, privateKey, "/update/", gzipTestData(t, jsonBody), "signing-key")
	require.Equal(t, http.StatusOK, response.Code)

	response = request(t, server, http.MethodGet, "/value/gauge/CryptoGauge", "", http.StatusOK)
	require.Equal(t, "10.25", response.Body.String())

	response = request(t, server, http.MethodGet, "/", "", http.StatusOK)
	require.Contains(t, response.Header().Get("Content-Type"), "text/html")
	require.Contains(t, response.Body.String(), "CryptoGauge")

	request(t, server, http.MethodPost, "/update/gauge/PathGauge/7.5", "", http.StatusOK)
	response = request(t, server, http.MethodGet, "/value/gauge/PathGauge", "", http.StatusOK)
	require.Equal(t, "7.5", response.Body.String())
}

func TestBuildServerEncryptedRequestKeepsDecompressedJSONLimit(t *testing.T) {
	server, privateKey := buildCryptoTestServer(t, "")
	largeJSON := append(
		bytes.Repeat([]byte(" "), maxRequestSize+1),
		[]byte(`{"id":"TooLarge","type":"gauge","value":1}`)...,
	)

	response := performEncryptedRequest(t, server, privateKey, "/update/", gzipTestData(t, largeJSON), "")
	require.Equal(t, http.StatusInternalServerError, response.Code)
	request(t, server, http.MethodGet, "/value/gauge/TooLarge", "", http.StatusNotFound)
}

func buildCryptoTestServer(t *testing.T, hmacKey string) (*Server, *rsa.PrivateKey) {
	t.Helper()
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	keyPath := filepath.Join(t.TempDir(), "private.pem")
	keyPEM := pem.EncodeToMemory(&pem.Block{
		Type:  "RSA PRIVATE KEY",
		Bytes: x509.MarshalPKCS1PrivateKey(privateKey),
	})
	require.NoError(t, os.WriteFile(keyPath, keyPEM, 0o600))

	server, err := BuildServer(context.Background(), &config.Server{
		Address:       "127.0.0.1:0",
		StoreInterval: -1,
		FilePath:      filepath.Join(t.TempDir(), "metrics.json"),
		Key:           hmacKey,
		CryptoKey:     keyPath,
	}, zap.NewNop())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, server.storage.Close()) })
	return server, privateKey
}

func performEncryptedRequest(
	t *testing.T,
	server *Server,
	privateKey *rsa.PrivateKey,
	target string,
	payload []byte,
	hmacKey string,
) *httptest.ResponseRecorder {
	t.Helper()
	envelope, err := metriccrypto.Encrypt(&privateKey.PublicKey, payload)
	require.NoError(t, err)

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, target, bytes.NewReader(envelope))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set(headers.KeyPayloadEncoding, "gzip")
	if hmacKey != "" {
		req.Header.Set(headers.KeyHashSHA256, hex.EncodeToString(hash.NewSHA256(hmacKey).MakeHash(envelope)))
	}

	response := httptest.NewRecorder()
	server.httpServer.Handler.ServeHTTP(response, req)
	return response
}

func gzipTestData(t *testing.T, data []byte) []byte {
	t.Helper()
	var buffer bytes.Buffer
	writer := gzip.NewWriter(&buffer)
	_, err := writer.Write(data)
	require.NoError(t, err)
	require.NoError(t, writer.Close())
	return buffer.Bytes()
}

func TestBuildServerRejectsInvalidTrustedSubnet(t *testing.T) {
	server, err := BuildServer(context.Background(), &config.Server{TrustedSubnet: "invalid"}, zap.NewNop())

	require.Nil(t, server)
	require.ErrorContains(t, err, "parse trusted subnets")
}

func TestBuildServerTrustedSubnetDisabled(t *testing.T) {
	for _, trustedSubnet := range []string{"", "  \t "} {
		t.Run(trustedSubnet, func(t *testing.T) {
			server := newTrustedSubnetTestServer(t, trustedSubnet)

			requestWithRealIP(
				t,
				server,
				http.MethodPost,
				"/update/",
				`{"id":"Alloc","type":"gauge","value":12.5}`,
				"",
				http.StatusOK,
			)
		})
	}
}

func TestBuildServerTrustedSubnetRoutes(t *testing.T) {
	server := newTrustedSubnetTestServer(t, "127.0.0.0/8,10.0.0.0/8")

	for _, target := range []string{"/update/", "/update", "/updates/", "/updates", "/update/gauge/PathGauge/7.5"} {
		t.Run(target, func(t *testing.T) {
			requestWithRealIP(t, server, http.MethodPost, target, "", "", http.StatusForbidden)
			requestWithRealIP(t, server, http.MethodPost, target, "", "198.51.100.1", http.StatusForbidden)
		})
	}

	requestWithRealIP(
		t,
		server,
		http.MethodPost,
		"/update/",
		`{"id":"Alloc","type":"gauge","value":12.5}`,
		"127.0.0.1",
		http.StatusOK,
	)
	request(t, server, http.MethodPost, "/value/", `{"id":"Alloc","type":"gauge"}`, http.StatusOK)
	request(t, server, http.MethodGet, "/ping", "", http.StatusOK)
	request(t, server, http.MethodGet, "/", "", http.StatusOK)
}

func newTrustedSubnetTestServer(t *testing.T, trustedSubnet string) *Server {
	t.Helper()

	server, err := BuildServer(context.Background(), &config.Server{
		Address:       "127.0.0.1:0",
		StoreInterval: -1,
		FilePath:      filepath.Join(t.TempDir(), "metrics.json"),
		TrustedSubnet: trustedSubnet,
	}, zap.NewNop())
	require.NoError(t, err)
	t.Cleanup(func() { require.NoError(t, server.storage.Close()) })
	return server
}

func requestWithRealIP(
	t *testing.T,
	server *Server,
	method, target, body, realIP string,
	status int,
) *httptest.ResponseRecorder {
	t.Helper()

	req := httptest.NewRequestWithContext(t.Context(), method, target, strings.NewReader(body))
	if realIP != "" {
		req.Header.Set(headers.KeyRealIP, realIP)
	}
	resp := httptest.NewRecorder()
	server.httpServer.Handler.ServeHTTP(resp, req)
	require.Equal(t, status, resp.Code)
	return resp
}
