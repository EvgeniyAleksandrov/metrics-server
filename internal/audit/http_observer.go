package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

const defaultHTTPTimeout = 5 * time.Second

type HTTPClient interface {
	Do(req *http.Request) (*http.Response, error)
}

// HTTPObserver отправляет события аудита JSON POST-запросами на заданный URL.
type HTTPObserver struct {
	client HTTPClient
	url    string
}

// NewHTTPObserver использует переданный клиент или создаёт HTTP-клиент с пятисекундным таймаутом.
func NewHTTPObserver(client HTTPClient, url string) *HTTPObserver {
	if client == nil {
		client = &http.Client{Timeout: defaultHTTPTimeout}
	}

	return &HTTPObserver{client: client, url: url}
}

// Notify отправляет событие и считает успешными только ответы со статусом 2xx.
func (o *HTTPObserver) Notify(ctx context.Context, event Event) error {
	data, err := json.Marshal(event)
	if err != nil {
		return fmt.Errorf("encode audit event: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, o.url, bytes.NewReader(data))
	if err != nil {
		return fmt.Errorf("build audit request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := o.client.Do(req)
	if err != nil {
		return fmt.Errorf("send audit event: %w", err)
	}
	if resp == nil || resp.Body == nil {
		return fmt.Errorf("empty audit response")
	}
	defer resp.Body.Close()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("audit endpoint returned status %s", resp.Status)
	}

	return nil
}
