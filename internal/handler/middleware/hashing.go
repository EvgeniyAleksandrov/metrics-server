package middleware

import (
	"bytes"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/hash"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/http/headers"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/interfaces"
	"go.uber.org/zap"
)

type Hasher interface {
	MakeHash(data []byte) []byte
}

// HashWriter оборачивает http.ResponseWriter и добавляет HMAC-SHA256 тела ответа в заголовок HashSHA256.
type HashWriter struct {
	http.ResponseWriter
	key string
}

// NewHashWriter оборачивает response writer для подписи ответов указанным ключом.
func NewHashWriter(resp http.ResponseWriter, key string) *HashWriter {
	return &HashWriter{
		ResponseWriter: resp,
		key:            key,
	}
}

// Write вычисляет подпись body, добавляет её в заголовок и передаёт тело исходному writer.
func (w *HashWriter) Write(body []byte) (int, error) {
	w.ResponseWriter.Header().Set(headers.KeyHashSHA256, hex.EncodeToString(hash.NewSHA256(w.key).MakeHash(body)))
	return w.ResponseWriter.Write(body)
}

// Hashing проверяет HMAC-подпись входящего тела и подписывает ответ при настроенном ключе.
type Hashing struct {
	logger interfaces.Logger

	key string
}

// NewHashing создаёт middleware проверки и формирования HMAC-подписей с указанным ключом.
func NewHashing(logger interfaces.Logger, key string) *Hashing {
	return &Hashing{
		logger: logger,
		key:    key,
	}
}

// Do отклоняет запрос с неверной подписью и передаёт корректный запрос следующему хендлеру.
func (h *Hashing) Do(handler http.Handler) http.Handler {
	return http.HandlerFunc(func(resp http.ResponseWriter, req *http.Request) {
		hashString := req.Header.Get(headers.KeyHashSHA256)

		hashResp := NewHashWriter(resp, h.key)

		if hashString == "" || h.key == "" {
			handler.ServeHTTP(hashResp, req)
			return
		}

		bodyData, err := io.ReadAll(req.Body)
		if err != nil {
			h.logger.Warn("Read request body error", zap.Error(err))

			http.Error(resp, "Failsed to read body", http.StatusBadRequest)
			return
		}

		req.Body = io.NopCloser(bytes.NewReader(bodyData))

		reqHashString := hex.EncodeToString(hash.NewSHA256(h.key).MakeHash(bodyData))

		fmt.Println("HASHING EQUAL: ", reqHashString, hashString)

		if reqHashString != hashString {
			h.logger.Warn("Not equal hash")

			http.Error(resp, "Wrong hash", http.StatusBadRequest)
			return
		}

		handler.ServeHTTP(hashResp, req)
	})
}
