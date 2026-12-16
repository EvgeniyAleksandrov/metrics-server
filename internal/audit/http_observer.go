package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/http/headers"
)

const defaultHTTPTimeout = 5 * time.Second

// HTTPObserver отправляет события аудита JSON POST-запросами на заданный URL.
type HTTPObserver struct {
	client *http.Client
	url    string
}

// NewHTTPObserver создаёт HTTP-клиент с пятисекундным таймаутом и запретом редиректов.
func NewHTTPObserver(url string) *HTTPObserver {
	client := &http.Client{
		Timeout: defaultHTTPTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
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
	req.Header.Set(headers.KeyContentType, headers.ValueApplicationJSON)

	resp, err := o.client.Do(req)
	if err != nil {
		return fmt.Errorf("send audit event: %w", err)
	}
	if resp == nil || resp.Body == nil {
		return fmt.Errorf("empty audit response")
	}
	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode < http.StatusOK || resp.StatusCode >= http.StatusMultipleChoices {
		return fmt.Errorf("audit endpoint returned status %s", resp.Status)
	}

	return nil
}
