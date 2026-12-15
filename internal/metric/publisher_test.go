package metric_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"testing"

	metriccrypto "github.com/EvgeniyAleksandrov/metrics-server/internal/crypto"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/hash"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/translator"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/translator/translation"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/types"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/retry/fake"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"
)

var ErrTestPublishing = errors.New("test publication error")

func TestPublisherUpdate_PublicateGaugeMetric_ReturnNoError(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockHTTPClient := NewMockHTTPClient(ctrl)

	testMetric := metric.NewMetric(metric.Alloc, types.Gauge(123.2))

	mockHTTPClient.EXPECT().Do(gomock.Any()).Return(
		&http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       http.NoBody,
		},
		nil,
	).Times(1)

	fakeRetrier := fake.NewNopeRetrier()

	metricTranslator := translator.NewMetric(
		translation.NewGauge(),
		translation.NewCounter(),
	)

	sut := metric.NewPublisher(mockHTTPClient, metricTranslator, fakeRetrier, "", nil)

	err := sut.Publish(context.Background(), "localhost", testMetric)
	require.NoError(t, err)
}

func TestPublisherUpdate_PublicateCounterMetric_ReturnNoError(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockHTTPClient := NewMockHTTPClient(ctrl)

	testMetric := metric.NewMetric(metric.PollCount, types.Counter(22))

	mockHTTPClient.EXPECT().Do(gomock.Any()).Return(
		&http.Response{
			StatusCode: http.StatusOK,
			Header:     make(http.Header),
			Body:       http.NoBody,
		},
		nil,
	).Times(1)

	fakeRetrier := fake.NewNopeRetrier()

	metricTranslator := translator.NewMetric(
		translation.NewGauge(),
		translation.NewCounter(),
	)

	sut := metric.NewPublisher(mockHTTPClient, metricTranslator, fakeRetrier, "", nil)

	err := sut.Publish(context.Background(), "localhost", testMetric)
	require.NoError(t, err)
}

func TestPublisherUpdate_PublicateOnUnavailableServer_ReturnError(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockHTTPClient := NewMockHTTPClient(ctrl)

	testMetric := metric.NewMetric(metric.PollCount, types.Counter(22))

	mockHTTPClient.EXPECT().Do(gomock.Any()).Return(nil, ErrTestPublishing).Times(1)

	fakeRetrier := fake.NewNopeRetrier()

	metricTranslator := translator.NewMetric(
		translation.NewGauge(),
		translation.NewCounter(),
	)

	sut := metric.NewPublisher(mockHTTPClient, metricTranslator, fakeRetrier, "", nil)

	err := sut.Publish(context.Background(), "localhost", testMetric)
	require.ErrorIs(t, err, ErrTestPublishing)
}

func TestPublisherUpdate_PublicateWithNotOKStatus_ReturnError(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockHTTPClient := NewMockHTTPClient(ctrl)

	testMetric := metric.NewMetric(metric.PollCount, types.Counter(22))

	mockHTTPClient.EXPECT().Do(gomock.Any()).Return(
		&http.Response{
			StatusCode: http.StatusMethodNotAllowed,
			Header:     make(http.Header),
			Body:       http.NoBody,
		},
		nil,
	).Times(1)

	fakeRetrier := fake.NewNopeRetrier()

	metricTranslator := translator.NewMetric(
		translation.NewGauge(),
		translation.NewCounter(),
	)

	sut := metric.NewPublisher(mockHTTPClient, metricTranslator, fakeRetrier, "", nil)

	err := sut.Publish(context.Background(), "localhost", testMetric)
	require.ErrorIs(t, err, metric.ErrNotPublished)
	require.ErrorContains(t, err, "publishing err with status")
}

func TestPublisherEncryptedRequest(t *testing.T) {
	privateKey, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)

	ctrl := gomock.NewController(t)
	mockHTTPClient := NewMockHTTPClient(ctrl)
	var requestBody []byte
	var requestHeaders http.Header

	mockHTTPClient.EXPECT().Do(gomock.Any()).DoAndReturn(func(req *http.Request) (*http.Response, error) {
		requestBody, err = io.ReadAll(req.Body)
		require.NoError(t, err)
		requestHeaders = req.Header.Clone()
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: http.NoBody}, nil
	})

	metricTranslator := translator.NewMetric(translation.NewGauge(), translation.NewCounter())
	sut := metric.NewPublisher(
		mockHTTPClient,
		metricTranslator,
		fake.NewNopeRetrier(),
		"signing-key",
		&privateKey.PublicKey,
	)

	err = sut.Publish(context.Background(), "localhost", metric.NewMetric(metric.Alloc, types.Gauge(123.2)))
	require.NoError(t, err)
	require.Equal(t, "GMK1", string(requestBody[:4]))
	require.Empty(t, requestHeaders.Get("Content-Encoding"))
	require.Equal(t, "gzip", requestHeaders.Get(metriccrypto.HeaderPayloadEncoding))

	expectedHash := hex.EncodeToString(hash.NewSHA256("signing-key").MakeHash(requestBody))
	require.Equal(t, expectedHash, requestHeaders.Get("HashSHA256"))

	decrypted, err := metriccrypto.Decrypt(privateKey, requestBody)
	require.NoError(t, err)
	gzipReader, err := gzip.NewReader(bytes.NewReader(decrypted))
	require.NoError(t, err)
	jsonData, err := io.ReadAll(gzipReader)
	require.NoError(t, err)
	require.NoError(t, gzipReader.Close())
	require.JSONEq(t, `{"id":"Alloc","type":"gauge","value":123.2}`, string(jsonData))
}

func TestPublisherPlainRequestWithoutCryptoKey(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockHTTPClient := NewMockHTTPClient(ctrl)
	var requestBody []byte
	var requestHeaders http.Header

	mockHTTPClient.EXPECT().Do(gomock.Any()).DoAndReturn(func(req *http.Request) (*http.Response, error) {
		var err error
		requestBody, err = io.ReadAll(req.Body)
		require.NoError(t, err)
		requestHeaders = req.Header.Clone()
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: http.NoBody}, nil
	})

	metricTranslator := translator.NewMetric(translation.NewGauge(), translation.NewCounter())
	sut := metric.NewPublisher(mockHTTPClient, metricTranslator, fake.NewNopeRetrier(), "signing-key", nil)

	err := sut.Publish(context.Background(), "localhost", metric.NewMetric(metric.Alloc, types.Gauge(123.2)))
	require.NoError(t, err)
	require.Equal(t, "application/gzip", requestHeaders.Get("Content-Encoding"))
	require.Empty(t, requestHeaders.Get(metriccrypto.HeaderPayloadEncoding))

	expectedHash := hex.EncodeToString(hash.NewSHA256("signing-key").MakeHash(requestBody))
	require.Equal(t, expectedHash, requestHeaders.Get("HashSHA256"))

	gzipReader, err := gzip.NewReader(bytes.NewReader(requestBody))
	require.NoError(t, err)
	jsonData, err := io.ReadAll(gzipReader)
	require.NoError(t, err)
	require.NoError(t, gzipReader.Close())
	require.JSONEq(t, `{"id":"Alloc","type":"gauge","value":123.2}`, string(jsonData))
}
