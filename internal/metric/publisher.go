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
	"github.com/EvgeniyAleksandrov/metrics-server/internal/http/headers"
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

// PublishBatch отправляет снимок метрик одним запросом на /updates/.
func (p *Publisher) PublishBatch(ctx context.Context, server string, metrics []*Metric) error {
	return p.retrier.Do(ctx, func() error {
		return p.publishBatch(ctx, server, metrics)
	})
}

func (p *Publisher) publishBatch(ctx context.Context, server string, metrics []*Metric) error {
	realIP, err := p.resolveIP(ctx, server)
	if err != nil {
		return fmt.Errorf("resolve outbound IP: %w", err)
	}

	req, err := p.buildBatchUpdateRequest(ctx, server, metrics, realIP.String())
	if err != nil {
		return fmt.Errorf("build batch request: %w", err)
	}

	return p.do(req)
}

func (p *Publisher) do(req *http.Request) error {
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

func (p *Publisher) buildBatchUpdateRequest(
	ctx context.Context,
	server string,
	metrics []*Metric,
	realIP string,
) (*http.Request, error) {
	jsonData, err := p.buildBatchJSON(metrics)
	if err != nil {
		return nil, fmt.Errorf("build batch json data: %w", err)
	}

	return p.buildRequest(ctx, fmt.Sprintf("http://%s/updates/", server), jsonData, realIP)
}

func (p *Publisher) buildRequest(ctx context.Context, target string, jsonData []byte, realIP string) (*http.Request, error) {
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
		encrypted, err := metriccrypto.Encrypt(p.publicKey, payload)
		if err != nil {
			return nil, fmt.Errorf("encrypt request body: %w", err)
		}
		payload = encrypted
	}

	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodPost,
		target,
		bytes.NewReader(payload),
	)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}

	req.Header.Set(headers.KeyContentType, headers.ValueApplicationJSON)
	req.Header.Set(headers.KeyAcceptEncoding, headers.ValueGzip)
	req.Header.Set(headers.KeyRealIP, realIP)
	if p.publicKey != nil {
		req.Header.Set(headers.KeyPayloadEncoding, headers.ValueGzip)
	} else {
		req.Header.Set(headers.KeyContentEncoding, headers.ValueApplicationGzip)
	}

	if p.key != "" {
		hasher := hash.NewSHA256(p.key)
		req.Header.Set(headers.KeyHashSHA256, hex.EncodeToString(hasher.MakeHash(payload)))
	}

	return req, nil
}

func (p *Publisher) buildBatchJSON(metrics []*Metric) ([]byte, error) {
	translated := make([]models.Metrics, 0, len(metrics))
	for _, m := range metrics {
		item, err := p.translator.Translate(m)
		if err != nil {
			return nil, fmt.Errorf("translate metric: %w", err)
		}
		translated = append(translated, *item)
	}

	jsonData, err := json.Marshal(translated)
	if err != nil {
		return nil, fmt.Errorf("marshaling metrics batch: %w", err)
	}

	return jsonData, nil
}
