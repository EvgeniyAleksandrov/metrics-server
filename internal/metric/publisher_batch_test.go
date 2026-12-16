package metric_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/hex"
	"io"
	"net/http"
	"net/netip"
	"testing"

	metriccrypto "github.com/EvgeniyAleksandrov/metrics-server/internal/crypto"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/hash"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/http/headers"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/translator"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/translator/translation"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/types"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/retry"
	retrychecker "github.com/EvgeniyAleksandrov/metrics-server/internal/retry/checker/publisher"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/retry/fake"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/retry/policy"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

func TestPublisherPublishBatch(t *testing.T) {
	ctrl := gomock.NewController(t)
	client := NewMockHTTPClient(ctrl)
	client.EXPECT().Do(gomock.Any()).DoAndReturn(func(req *http.Request) (*http.Response, error) {
		require.Equal(t, "/updates/", req.URL.Path)
		require.Equal(t, []string{testRealIP}, req.Header.Values(headers.KeyRealIP))
		require.Equal(t, "application/gzip", req.Header.Get("Content-Encoding"))

		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		expectedHash := hex.EncodeToString(hash.NewSHA256("batch-key").MakeHash(body))
		require.Equal(t, expectedHash, req.Header.Get(headers.KeyHashSHA256))
		require.JSONEq(t, `[
			{"id":"Alloc","type":"gauge","value":0},
			{"id":"PollCount","type":"counter","delta":7}
		]`, string(decodeBatchGzip(t, body)))

		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	})
	publisher := metric.NewPublisher(
		client,
		translator.NewMetric(translation.NewGauge(), translation.NewCounter()),
		fake.NewNopeRetrier(),
		"batch-key",
		nil,
		resolveTestIP,
	)

	err := publisher.PublishBatch(context.Background(), "localhost", []*metric.Metric{
		metric.NewMetric(metric.Alloc, types.Gauge(0)),
		metric.NewMetric(metric.PollCount, types.Counter(7)),
	})

	require.NoError(t, err)
}

func TestPublisherPublishBatchEncrypted(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	ctrl := gomock.NewController(t)
	client := NewMockHTTPClient(ctrl)
	client.EXPECT().Do(gomock.Any()).DoAndReturn(func(req *http.Request) (*http.Response, error) {
		require.Equal(t, "/updates/", req.URL.Path)
		require.Empty(t, req.Header.Get("Content-Encoding"))
		require.Equal(t, "gzip", req.Header.Get(headers.KeyPayloadEncoding))

		body, readErr := io.ReadAll(req.Body)
		require.NoError(t, readErr)
		require.Equal(t, "GMK1", string(body[:4]))
		expectedHash := hex.EncodeToString(hash.NewSHA256("batch-key").MakeHash(body))
		require.Equal(t, expectedHash, req.Header.Get(headers.KeyHashSHA256))

		decrypted, decryptErr := metriccrypto.Decrypt(privateKey, body)
		require.NoError(t, decryptErr)
		require.JSONEq(t, `[{"id":"Alloc","type":"gauge","value":12.5}]`, string(decodeBatchGzip(t, decrypted)))

		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	})
	publisher := metric.NewPublisher(
		client,
		translator.NewMetric(translation.NewGauge(), translation.NewCounter()),
		fake.NewNopeRetrier(),
		"batch-key",
		&privateKey.PublicKey,
		resolveTestIP,
	)

	err = publisher.PublishBatch(context.Background(), "localhost", []*metric.Metric{
		metric.NewMetric(metric.Alloc, types.Gauge(12.5)),
	})

	require.NoError(t, err)
}

func TestPublisherPublishBatchRetriesWholeRequest(t *testing.T) {
	ctrl := gomock.NewController(t)
	client := NewMockHTTPClient(ctrl)
	resolveAttempts := 0
	resolver := func(context.Context, string) (netip.Addr, error) {
		resolveAttempts++
		return netip.AddrFrom4([4]byte{192, 0, 2, byte(resolveAttempts)}), nil
	}
	var requestIPs []string
	var bodies [][]byte
	client.EXPECT().Do(gomock.Any()).DoAndReturn(func(req *http.Request) (*http.Response, error) {
		requestIPs = append(requestIPs, req.Header.Get(headers.KeyRealIP))
		body, err := io.ReadAll(req.Body)
		require.NoError(t, err)
		bodies = append(bodies, body)
		if len(bodies) == 1 {
			return &http.Response{StatusCode: http.StatusInternalServerError, Body: http.NoBody}, nil
		}
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody}, nil
	}).Times(2)
	publisher := metric.NewPublisher(
		client,
		translator.NewMetric(translation.NewGauge(), translation.NewCounter()),
		retry.NewRetry(retrychecker.NewSendError(), policy.NewExponentialBackOff(1, 1)),
		"",
		nil,
		resolver,
	)

	err := publisher.PublishBatch(context.Background(), "localhost", []*metric.Metric{
		metric.NewMetric(metric.Alloc, types.Gauge(1)),
		metric.NewMetric(metric.PollCount, types.Counter(2)),
	})

	require.NoError(t, err)
	require.Equal(t, []string{"192.0.2.1", "192.0.2.2"}, requestIPs)
	require.Len(t, bodies, 2)
	require.Equal(t, bodies[0], bodies[1])
	require.JSONEq(t, `[
		{"id":"Alloc","type":"gauge","value":1},
		{"id":"PollCount","type":"counter","delta":2}
	]`, string(decodeBatchGzip(t, bodies[0])))
}

func decodeBatchGzip(t *testing.T, data []byte) []byte {
	t.Helper()
	reader, err := gzip.NewReader(bytes.NewReader(data))
	require.NoError(t, err)
	decompressed, err := io.ReadAll(reader)
	require.NoError(t, err)
	require.NoError(t, reader.Close())
	return decompressed
}
