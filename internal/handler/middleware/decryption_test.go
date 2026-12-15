package middleware_test

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"

	metriccrypto "github.com/EvgeniyAleksandrov/metrics-server/internal/crypto"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler/middleware"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/http/headers"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
)

var (
	decryptionKeyOnce sync.Once
	decryptionKey     *rsa.PrivateKey
	decryptionKeyErr  error
)

func TestDecryptionDecryptsBodyAndRestoresEncoding(t *testing.T) {
	privateKey := testDecryptionKey(t)
	envelope, err := metriccrypto.Encrypt(&privateKey.PublicKey, []byte("payload"))
	require.NoError(t, err)

	var called bool
	handler := middleware.NewDecryption(zap.NewNop(), privateKey).Do(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		called = true
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		require.Equal(t, []byte("payload"), body)
		require.Equal(t, int64(len("payload")), req.ContentLength)
		require.Equal(t, "gzip", req.Header.Get("Content-Encoding"))
		require.Empty(t, req.Header.Get(headers.KeyPayloadEncoding))
		resp.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/update/", bytes.NewReader(envelope))
	req.Header.Set(headers.KeyPayloadEncoding, "gzip")
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)

	require.True(t, called)
	require.Equal(t, http.StatusOK, resp.Code)
}

func TestDecryptionRejectsPlaintextOnAnyRoute(t *testing.T) {
	privateKey := testDecryptionKey(t)

	for _, path := range []string{"/update/", "/updates/", "/value/"} {
		t.Run(path, func(t *testing.T) {
			called := false
			handler := middleware.NewDecryption(zap.NewNop(), privateKey).Do(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
				called = true
			}))

			req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, path, bytes.NewBufferString(`{"id":"metric"}`))
			resp := httptest.NewRecorder()
			handler.ServeHTTP(resp, req)

			require.False(t, called)
			require.Equal(t, http.StatusBadRequest, resp.Code)
		})
	}
}

func TestDecryptionRejectsTamperedEnvelope(t *testing.T) {
	privateKey := testDecryptionKey(t)
	envelope, err := metriccrypto.Encrypt(&privateKey.PublicKey, []byte("payload"))
	require.NoError(t, err)
	envelope[len(envelope)-1] ^= 0xff

	called := false
	handler := middleware.NewDecryption(zap.NewNop(), privateKey).Do(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		called = true
	}))
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/update/", bytes.NewReader(envelope))
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)

	require.False(t, called)
	require.Equal(t, http.StatusBadRequest, resp.Code)
}

func TestDecryptionPassesEmptyBody(t *testing.T) {
	privateKey := testDecryptionKey(t)
	called := false
	handler := middleware.NewDecryption(zap.NewNop(), privateKey).Do(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		called = true
		resp.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/", nil)
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)

	require.True(t, called)
	require.Equal(t, http.StatusOK, resp.Code)
}

func TestDecryptionRejectsOversizedBody(t *testing.T) {
	privateKey := testDecryptionKey(t)
	called := false
	handler := middleware.NewDecryption(zap.NewNop(), privateKey).Do(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		called = true
	}))

	body := bytes.Repeat([]byte("a"), 8*1024*1024+1)
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/update/", bytes.NewReader(body))
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)

	require.False(t, called)
	require.Equal(t, http.StatusRequestEntityTooLarge, resp.Code)
}

func TestDecryptionWithoutKeyPassesPlaintext(t *testing.T) {
	called := false
	handler := middleware.NewDecryption(zap.NewNop(), nil).Do(http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		called = true
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		require.Equal(t, []byte("plain"), body)
	}))

	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/update/", bytes.NewBufferString("plain"))
	resp := httptest.NewRecorder()
	handler.ServeHTTP(resp, req)

	require.True(t, called)
	require.Equal(t, http.StatusOK, resp.Code)
}

func testDecryptionKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	decryptionKeyOnce.Do(func() {
		decryptionKey, decryptionKeyErr = rsa.GenerateKey(rand.Reader, 2048)
	})
	require.NoError(t, decryptionKeyErr)
	return decryptionKey
}
