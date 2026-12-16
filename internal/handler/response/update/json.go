package update

import (
	"fmt"
	"net/http"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/http/headers"
)

type JSONWriter struct{}

func NewJSONWriter() *JSONWriter {
	return &JSONWriter{}
}

func (w *JSONWriter) WriteHeaders(resp http.ResponseWriter) {
	resp.Header().Set(headers.KeyContentType, headers.ValueApplicationJSONCharsetUTF8)
}

func (w *JSONWriter) WriteError(resp http.ResponseWriter, error string, code int) {
	resp.Header().Del(headers.KeyContentLength)

	w.WriteHeaders(resp)
	resp.WriteHeader(code)

	jsonError := fmt.Sprintf(`{"error": "%s"}`, error)

	_, _ = fmt.Fprintln(resp, jsonError)
}

func (w *JSONWriter) WriteBody(resp http.ResponseWriter) error {
	resp.WriteHeader(http.StatusOK)

	if _, err := fmt.Fprintln(resp, "{}"); err != nil {
		return fmt.Errorf("write response data: %w", err)
	}

	return nil
}
