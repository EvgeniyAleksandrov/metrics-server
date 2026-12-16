package metric_test

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"testing"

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

const testRealIP = "192.0.2.10"

var ErrTestPublishing = errors.New("test publication error")

func resolveTestIP(context.Context, string) (netip.Addr, error) {
	return netip.MustParseAddr(testRealIP), nil
}

func staticOutboundIP(realIP string) metric.OutboundIPFunc {
	return func(context.Context, string) (netip.Addr, error) {
		return netip.MustParseAddr(realIP), nil
	}
}

func TestPublisherPublishBatchTransportError(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockHTTPClient := NewMockHTTPClient(ctrl)

	testMetric := metric.NewMetric(metric.PollCount, types.Counter(22))

	mockHTTPClient.EXPECT().Do(gomock.Any()).Return(nil, ErrTestPublishing).Times(1)

	fakeRetrier := fake.NewNopeRetrier()

	metricTranslator := translator.NewMetric(
		translation.NewGauge(),
		translation.NewCounter(),
	)

	sut := metric.NewPublisher(mockHTTPClient, metricTranslator, fakeRetrier, "", nil, resolveTestIP)

	err := sut.PublishBatch(context.Background(), "localhost", []*metric.Metric{testMetric})
	require.ErrorIs(t, err, ErrTestPublishing)
}

func TestPublisherPublishBatchNotOKStatus(t *testing.T) {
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

	sut := metric.NewPublisher(mockHTTPClient, metricTranslator, fakeRetrier, "", nil, resolveTestIP)

	err := sut.PublishBatch(context.Background(), "localhost", []*metric.Metric{testMetric})
	require.ErrorIs(t, err, metric.ErrNotPublished)
	require.NotErrorIs(t, err, metric.ErrPublishForbidden)
	require.ErrorContains(t, err, "publishing err with status")
}

func TestPublisherRealIPHeader(t *testing.T) {
	for _, realIP := range []string{testRealIP, "2001:db8::1"} {
		t.Run(realIP, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mockHTTPClient := NewMockHTTPClient(ctrl)
			var requestHeaders http.Header

			mockHTTPClient.EXPECT().Do(gomock.Any()).DoAndReturn(func(req *http.Request) (*http.Response, error) {
				requestHeaders = req.Header.Clone()
				return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: http.NoBody}, nil
			})

			metricTranslator := translator.NewMetric(translation.NewGauge(), translation.NewCounter())
			sut := metric.NewPublisher(
				mockHTTPClient,
				metricTranslator,
				fake.NewNopeRetrier(),
				"",
				nil,
				staticOutboundIP(realIP),
			)

			err := sut.PublishBatch(context.Background(), "localhost", []*metric.Metric{
				metric.NewMetric(metric.Alloc, types.Gauge(123.2)),
			})

			require.NoError(t, err)
			require.Equal(t, []string{realIP}, requestHeaders.Values("X-Real-IP"))
		})
	}
}

func TestPublisherForbidden(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockHTTPClient := NewMockHTTPClient(ctrl)
	mockHTTPClient.EXPECT().Do(gomock.Any()).Return(
		&http.Response{StatusCode: http.StatusForbidden, Header: make(http.Header), Body: http.NoBody},
		nil,
	)
	metricTranslator := translator.NewMetric(translation.NewGauge(), translation.NewCounter())
	sut := metric.NewPublisher(
		mockHTTPClient,
		metricTranslator,
		fake.NewNopeRetrier(),
		"",
		nil,
		resolveTestIP,
	)

	err := sut.PublishBatch(context.Background(), "localhost", []*metric.Metric{
		metric.NewMetric(metric.Alloc, types.Gauge(123.2)),
	})

	require.ErrorIs(t, err, metric.ErrPublishForbidden)
	require.ErrorIs(t, err, metric.ErrNotPublished)
}

func TestPublisherRetryPolicy(t *testing.T) {
	tests := []struct {
		name         string
		status       int
		wantAttempts int
	}{
		{name: "forbidden is final", status: http.StatusForbidden, wantAttempts: 1},
		{name: "too many requests is retried", status: http.StatusTooManyRequests, wantAttempts: 2},
		{name: "server error is retried", status: http.StatusInternalServerError, wantAttempts: 2},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			mockHTTPClient := NewMockHTTPClient(ctrl)
			resolveAttempts := 0
			var requestIPs []string
			resolver := func(context.Context, string) (netip.Addr, error) {
				resolveAttempts++
				return netip.AddrFrom4([4]byte{192, 0, 2, byte(resolveAttempts)}), nil
			}
			mockHTTPClient.EXPECT().Do(gomock.Any()).DoAndReturn(func(req *http.Request) (*http.Response, error) {
				requestIPs = append(requestIPs, req.Header.Get(headers.KeyRealIP))
				return &http.Response{StatusCode: test.status, Header: make(http.Header), Body: http.NoBody}, nil
			}).Times(test.wantAttempts)
			publishRetrier := retry.NewRetry(
				retrychecker.NewSendError(),
				policy.NewExponentialBackOff(1, 1),
			)
			metricTranslator := translator.NewMetric(translation.NewGauge(), translation.NewCounter())
			sut := metric.NewPublisher(
				mockHTTPClient,
				metricTranslator,
				publishRetrier,
				"",
				nil,
				resolver,
			)

			err := sut.PublishBatch(context.Background(), "localhost", []*metric.Metric{
				metric.NewMetric(metric.Alloc, types.Gauge(123.2)),
			})

			require.ErrorIs(t, err, metric.ErrNotPublished)
			require.Equal(t, test.wantAttempts, resolveAttempts)
			require.Len(t, requestIPs, test.wantAttempts)
			for i, requestIP := range requestIPs {
				expectedIP := netip.AddrFrom4([4]byte{192, 0, 2, byte(i + 1)})
				require.Equal(t, expectedIP.String(), requestIP)
			}
		})
	}
}

func TestPublisherResolvesIPBeforeEachPublication(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockHTTPClient := NewMockHTTPClient(ctrl)
	addresses := []netip.Addr{
		netip.MustParseAddr("192.0.2.10"),
		netip.MustParseAddr("2001:db8::1"),
	}
	resolveAttempts := 0
	resolver := func(context.Context, string) (netip.Addr, error) {
		address := addresses[resolveAttempts]
		resolveAttempts++
		return address, nil
	}
	var requestIPs []string
	mockHTTPClient.EXPECT().Do(gomock.Any()).DoAndReturn(func(req *http.Request) (*http.Response, error) {
		requestIPs = append(requestIPs, req.Header.Get(headers.KeyRealIP))
		return &http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: http.NoBody}, nil
	}).Times(len(addresses))
	metricTranslator := translator.NewMetric(translation.NewGauge(), translation.NewCounter())
	sut := metric.NewPublisher(
		mockHTTPClient,
		metricTranslator,
		fake.NewNopeRetrier(),
		"",
		nil,
		resolver,
	)

	for range addresses {
		err := sut.PublishBatch(context.Background(), "localhost", []*metric.Metric{
			metric.NewMetric(metric.Alloc, types.Gauge(123.2)),
		})
		require.NoError(t, err)
	}

	require.Equal(t, len(addresses), resolveAttempts)
	require.Equal(t, []string{"192.0.2.10", "2001:db8::1"}, requestIPs)
}

func TestPublisherResolverError(t *testing.T) {
	ctrl := gomock.NewController(t)
	mockHTTPClient := NewMockHTTPClient(ctrl)
	resolveErr := errors.New("resolve outbound IP failed")
	resolveAttempts := 0
	resolver := func(context.Context, string) (netip.Addr, error) {
		resolveAttempts++
		if resolveAttempts == 1 {
			return netip.Addr{}, resolveErr
		}
		return netip.MustParseAddr(testRealIP), nil
	}
	mockHTTPClient.EXPECT().Do(gomock.Any()).Return(
		&http.Response{StatusCode: http.StatusOK, Header: make(http.Header), Body: http.NoBody},
		nil,
	).Times(1)
	publishRetrier := retry.NewRetry(
		retrychecker.NewSendError(),
		policy.NewExponentialBackOff(1, 1),
	)
	metricTranslator := translator.NewMetric(translation.NewGauge(), translation.NewCounter())
	sut := metric.NewPublisher(
		mockHTTPClient,
		metricTranslator,
		publishRetrier,
		"",
		nil,
		resolver,
	)

	err := sut.PublishBatch(context.Background(), "localhost", []*metric.Metric{
		metric.NewMetric(metric.Alloc, types.Gauge(123.2)),
	})

	require.ErrorIs(t, err, resolveErr)
	require.ErrorContains(t, err, "resolve outbound IP")
	require.Equal(t, 1, resolveAttempts)

	err = sut.PublishBatch(context.Background(), "localhost", []*metric.Metric{
		metric.NewMetric(metric.Alloc, types.Gauge(123.2)),
	})

	require.NoError(t, err)
	require.Equal(t, 2, resolveAttempts)
}
