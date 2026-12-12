//go:generate mockgen -source=publisher.go -destination=publisher_mock_test.go -package=metric_test
package metric

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/hash"
	models "github.com/EvgeniyAleksandrov/metrics-server/internal/model"
)

var ErrNotPublished = fmt.Errorf("metrics not published")

type HTTPClient interface {
	Do(req *http.Request) (resp *http.Response, err error)
}

type Translator interface {
	Translate(m *Metric) (*models.Metrics, error)
}

type Retrier interface {
	Do(ctx context.Context, fn func() error) error
}

// Publisher отправляет метрики в сжатом JSON-запросе с поддержкой повторов и необязательной HMAC-подписи.
type Publisher struct {
	httpClient HTTPClient
	translator Translator
	retrier    Retrier
	key        string
}

// NewPublisher собирает отправщика; непустой key включает HMAC-подпись сжатого тела запроса.
func NewPublisher(httpClient HTTPClient, translator Translator, retrier Retrier, key string) *Publisher {
	return &Publisher{
		httpClient: httpClient,
		translator: translator,
		retrier:    retrier,
		key:        key,
	}
}

// Publish отправляет метрику через retrier и возвращает ошибку после исчерпания попыток.
func (p *Publisher) Publish(ctx context.Context, server string, m *Metric) error {
	return p.retrier.Do(ctx, func() error {
		return p.publish(ctx, server, m)
	})
}

func (p *Publisher) publish(ctx context.Context, server string, m *Metric) error {
	req, err := p.buildUpdateRequest(ctx, server, m)
	if err != nil {
		return fmt.Errorf("build request: %w", err)
	}

	_ = req.Body.Close()

	res, err := p.httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("make request: %w", err)
	}

	if res == nil || res.Body == nil {
		return fmt.Errorf("empty response")
	}

	defer func() { _ = res.Body.Close() }()

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("publishing err with status %s: %w", res.Status, ErrNotPublished)
	}

	return nil
}

func (p *Publisher) buildUpdateRequest(ctx context.Context, server string, m *Metric) (*http.Request, error) {
	jsonData, err := p.buildJSON(m)
	if err != nil {
		return nil, fmt.Errorf("build json data: %w", err)
	}

	var byteBuffer bytes.Buffer

	gzWriter := gzip.NewWriter(&byteBuffer)

	if _, writeErr := gzWriter.Write(jsonData); writeErr != nil {
		return nil, fmt.Errorf("gzip write data: %w", writeErr)
	}

	if closeErr := gzWriter.Close(); closeErr != nil {
		return nil, fmt.Errorf("close gzip writer: %w", closeErr)
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		fmt.Sprintf("http://%s/update/", server),
		bytes.NewReader(byteBuffer.Bytes()),
	)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Content-Encoding", "application/gzip")
	req.Header.Set("Accept-Encoding", "gzip")

	if p.key != "" {
		hasher := hash.NewSHA256(p.key)
		req.Header.Set("HashSHA256", hex.EncodeToString(hasher.MakeHash(byteBuffer.Bytes())))
	}

	return req, nil
}

func (p *Publisher) buildJSON(m *Metric) ([]byte, error) {
	metrics, err := p.translator.Translate(m)
	if err != nil {
		return nil, fmt.Errorf("translate metric: %w", err)
	}

	jsonData, err := json.Marshal(metrics)
	if err != nil {
		return nil, fmt.Errorf("marshaling metrics: %w", err)
	}

	return jsonData, nil
}
