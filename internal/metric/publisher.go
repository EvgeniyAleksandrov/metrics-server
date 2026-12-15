//go:generate mockgen -source=publisher.go -destination=publisher_mock_test.go -package=metric_test
package metric

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rsa"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/netip"

	metriccrypto "github.com/EvgeniyAleksandrov/metrics-server/internal/crypto"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/hash"
	models "github.com/EvgeniyAleksandrov/metrics-server/internal/model"
)

var (
	ErrNotPublished     = fmt.Errorf("metrics not published")
	ErrPublishForbidden = fmt.Errorf("%w: publishing forbidden", ErrNotPublished)
)

type HTTPClient interface {
	Do(req *http.Request) (resp *http.Response, err error)
}

type Translator interface {
	Translate(m *Metric) (*models.Metrics, error)
}

type Retrier interface {
	Do(ctx context.Context, fn func() error) error
}

type OutboundIPFunc func(ctx context.Context, server string) (netip.Addr, error)

// Publisher отправляет метрики в сжатом JSON-запросе с повторами, необязательными HMAC и GMK1-шифрованием.
type Publisher struct {
	httpClient HTTPClient
	translator Translator
	retrier    Retrier
	publicKey  *rsa.PublicKey
	resolveIP  OutboundIPFunc
	key        string
}

// NewPublisher собирает отправщика; key включает HMAC, publicKey — шифрование тела, а resolveIP определяет X-Real-IP.
func NewPublisher(
	httpClient HTTPClient,
	translator Translator,
	retrier Retrier,
	key string,
	publicKey *rsa.PublicKey,
	resolveIP OutboundIPFunc,
) *Publisher {
	return &Publisher{
		httpClient: httpClient,
		translator: translator,
		retrier:    retrier,
		key:        key,
		publicKey:  publicKey,
		resolveIP:  resolveIP,
	}
}

// Publish отправляет метрику через retrier и возвращает ошибку после исчерпания попыток.
func (p *Publisher) Publish(ctx context.Context, server string, m *Metric) error {
	return p.retrier.Do(ctx, func() error {
		return p.publish(ctx, server, m)
	})
}

func (p *Publisher) publish(ctx context.Context, server string, m *Metric) error {
	realIP, err := p.resolveIP(ctx, server)
	if err != nil {
		return fmt.Errorf("resolve outbound IP: %w", err)
	}

	req, err := p.buildUpdateRequest(ctx, server, m, realIP.String())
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

	if res.StatusCode == http.StatusForbidden {
		return fmt.Errorf("publishing err with status %s: %w", res.Status, ErrPublishForbidden)
	}

	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("publishing err with status %s: %w", res.Status, ErrNotPublished)
	}

	return nil
}

func (p *Publisher) buildUpdateRequest(ctx context.Context, server string, m *Metric, realIP string) (*http.Request, error) {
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

	payload := byteBuffer.Bytes()
	if p.publicKey != nil {
		payload, err = metriccrypto.Encrypt(p.publicKey, payload)
		if err != nil {
			return nil, fmt.Errorf("encrypt request body: %w", err)
		}
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		fmt.Sprintf("http://%s/update/", server),
		bytes.NewReader(payload),
	)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept-Encoding", "gzip")
	req.Header.Set("X-Real-IP", realIP)
	if p.publicKey != nil {
		req.Header.Set(metriccrypto.HeaderPayloadEncoding, "gzip")
	} else {
		req.Header.Set("Content-Encoding", "application/gzip")
	}

	if p.key != "" {
		hasher := hash.NewSHA256(p.key)
		req.Header.Set("HashSHA256", hex.EncodeToString(hasher.MakeHash(payload)))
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
