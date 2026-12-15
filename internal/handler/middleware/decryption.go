package middleware

import (
	"bytes"
	"crypto/rsa"
	"errors"
	"io"
	"net/http"

	metriccrypto "github.com/EvgeniyAleksandrov/metrics-server/internal/crypto"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/http/headers"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/interfaces"
	"go.uber.org/zap"
)

const maxDecryptionRequestSize = 8 * 1024 * 1024

// Decryption расшифровывает непустые тела запросов перед распаковкой gzip.
type Decryption struct {
	logger     interfaces.Logger
	privateKey *rsa.PrivateKey
}

func NewDecryption(logger interfaces.Logger, privateKey *rsa.PrivateKey) *Decryption {
	return &Decryption{logger: logger, privateKey: privateKey}
}

func (d *Decryption) Do(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		if d.privateKey == nil || req.Body == nil || req.Body == http.NoBody {
			handler.ServeHTTP(resp, req)
			return
		}

		originalBody := req.Body
		defer func() { _ = originalBody.Close() }()

		body, err := io.ReadAll(http.MaxBytesReader(resp, originalBody, maxDecryptionRequestSize))
		if err != nil {
			if _, ok := errors.AsType[*http.MaxBytesError](err); ok {
				http.Error(resp, "Request body too large", http.StatusRequestEntityTooLarge)
				return
			}

			d.logger.Warn("Read encrypted request body error", zap.Error(err))
			http.Error(resp, "Failed to read request body", http.StatusInternalServerError)
			return
		}

		if len(body) == 0 {
			req.Body = http.NoBody
			handler.ServeHTTP(resp, req)
			return
		}

		decrypted, err := metriccrypto.Decrypt(d.privateKey, body)
		if err != nil {
			d.logger.Warn("Decrypt request body error", zap.Error(err))
			http.Error(resp, "Failed to decrypt body", http.StatusBadRequest)
			return
		}

		req.Body = io.NopCloser(bytes.NewReader(decrypted))
		req.ContentLength = int64(len(decrypted))
		if encoding := req.Header.Get(headers.KeyPayloadEncoding); encoding != "" {
			req.Header.Set(headers.KeyContentEncoding, encoding)
			req.Header.Del(headers.KeyPayloadEncoding)
		}

		handler.ServeHTTP(resp, req)
	})
}
