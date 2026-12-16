package value

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/http/headers"
	models "github.com/EvgeniyAleksandrov/metrics-server/internal/model"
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

func (w *JSONWriter) WriteBody(resp http.ResponseWriter, metrics models.Metrics) error {
	metricData, err := json.Marshal(metrics)
	if err != nil {
		return fmt.Errorf("marshling metric to json data: %w", err)
	}

	if _, err = resp.Write(metricData); err != nil {
		return fmt.Errorf("write response data: %w", err)
	}

	resp.WriteHeader(http.StatusOK)

	return nil
}
