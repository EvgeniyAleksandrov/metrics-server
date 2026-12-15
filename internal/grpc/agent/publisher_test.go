package agent

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/grpc/keys"
	grpctls "github.com/EvgeniyAleksandrov/metrics-server/internal/grpc/tls"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/translator"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/translator/translation"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/types"
	metricspb "github.com/EvgeniyAleksandrov/metrics-server/internal/proto"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/retry"
	retrychecker "github.com/EvgeniyAleksandrov/metrics-server/internal/retry/checker/publisher"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/retry/fake"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/retry/policy"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
	"google.golang.org/grpc/test/bufconn"
	"google.golang.org/protobuf/proto"
)

type recordingMetricsServer struct {
	metricspb.UnimplementedMetricsServer
	mu       sync.Mutex
	requests []*metricspb.UpdateMetricsRequest
	metadata []metadata.MD
	errors   []error
}

func (s *recordingMetricsServer) UpdateMetrics(
	ctx context.Context,
	req *metricspb.UpdateMetricsRequest,
) (*metricspb.UpdateMetricsResponse, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	call := len(s.requests)
	s.requests = append(s.requests, req)
	md, _ := metadata.FromIncomingContext(ctx)
	s.metadata = append(s.metadata, md.Copy())
	if call < len(s.errors) && s.errors[call] != nil {
		return nil, s.errors[call]
	}
	return &metricspb.UpdateMetricsResponse{}, nil
}

func (s *recordingMetricsServer) snapshot() ([]*metricspb.UpdateMetricsRequest, []metadata.MD) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*metricspb.UpdateMetricsRequest(nil), s.requests...), append([]metadata.MD(nil), s.metadata...)
}

func TestPublisherPublishBatch(t *testing.T) {
	publisher, server := newBufconnPublisher(t, fake.NewNopeRetrier())

	err := publisher.PublishBatch(t.Context(), "bufnet", []*metric.Metric{
		metric.NewMetric(metric.Alloc, types.Gauge(0)),
		metric.NewMetric(metric.PollCount, types.Counter(7)),
	})

	require.NoError(t, err)
	requests, metadataValues := server.snapshot()
	require.Len(t, requests, 1)
	require.Len(t, requests[0].GetMetrics(), 2)
	require.Equal(t, "Alloc", requests[0].GetMetrics()[0].GetId())
	require.Equal(t, metricspb.Metric_GAUGE, requests[0].GetMetrics()[0].GetType())
	require.Zero(t, requests[0].GetMetrics()[0].GetValue())
	require.Equal(t, "PollCount", requests[0].GetMetrics()[1].GetId())
	require.Equal(t, metricspb.Metric_COUNTER, requests[0].GetMetrics()[1].GetType())
	require.Equal(t, int64(7), requests[0].GetMetrics()[1].GetDelta())
	require.Equal(t, []string{"192.0.2.10"}, metadataValues[0].Get("x-real-ip"))

	conn := publisher.conn
	require.NoError(t, publisher.Close())
	require.NoError(t, publisher.Close())
	require.Equal(t, connectivity.Shutdown, conn.GetState())
}

func TestPublisherRetriesTemporaryErrors(t *testing.T) {
	for _, code := range []codes.Code{codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted} {
		t.Run(code.String(), func(t *testing.T) {
			retrier := retry.NewRetry(retrychecker.NewSendError(), policy.NewExponentialBackOff(3, 0))
			resolveAttempts := 0
			resolver := func(context.Context, string) (netip.Addr, error) {
				resolveAttempts++
				return netip.AddrFrom4([4]byte{192, 0, 2, byte(resolveAttempts)}), nil
			}
			publisher, server := newBufconnPublisherWithResolver(t, retrier, resolver, statusError(code))

			err := publisher.PublishBatch(t.Context(), "bufnet", testBatch())

			require.NoError(t, err)
			requests, metadataValues := server.snapshot()
			require.Len(t, requests, 2)
			require.Equal(t, 2, resolveAttempts)
			require.Equal(t, "192.0.2.1", metadataValues[0].Get(keys.RealIP)[0])
			require.Equal(t, "192.0.2.2", metadataValues[1].Get(keys.RealIP)[0])
			require.True(t, proto.Equal(requests[0], requests[1]))
		})
	}
}

func TestPublisherDoesNotRetryFinalErrors(t *testing.T) {
	for _, test := range []struct {
		name     string
		code     codes.Code
		sentinel error
	}{
		{name: "permission denied", code: codes.PermissionDenied, sentinel: metric.ErrPublishForbidden},
		{name: "invalid argument", code: codes.InvalidArgument},
	} {
		t.Run(test.name, func(t *testing.T) {
			retrier := retry.NewRetry(retrychecker.NewSendError(), policy.NewExponentialBackOff(3, 0))
			publisher, server := newBufconnPublisher(t, retrier, statusError(test.code))

			err := publisher.PublishBatch(t.Context(), "bufnet", testBatch())

			require.Error(t, err)
			if test.sentinel != nil {
				require.ErrorIs(t, err, test.sentinel)
			}
			requests, _ := server.snapshot()
			require.Len(t, requests, 1)
		})
	}
}

func TestPublisherResolverErrorSkipsRPCAndRetry(t *testing.T) {
	resolveErr := errors.New("resolver failed")
	attempts := 0
	resolver := func(context.Context, string) (netip.Addr, error) {
		attempts++
		if attempts == 1 {
			return netip.Addr{}, resolveErr
		}
		return netip.MustParseAddr("192.0.2.10"), nil
	}
	retrier := retry.NewRetry(retrychecker.NewSendError(), policy.NewExponentialBackOff(3, 0))
	publisher, server := newBufconnPublisherWithResolver(t, retrier, resolver)

	err := publisher.PublishBatch(t.Context(), "bufnet", testBatch())
	require.ErrorIs(t, err, resolveErr)
	requests, _ := server.snapshot()
	require.Empty(t, requests)

	err = publisher.PublishBatch(t.Context(), "bufnet", testBatch())
	require.NoError(t, err)
	requests, _ = server.snapshot()
	require.Len(t, requests, 1)
	require.Equal(t, 2, attempts)
}

func TestDialValidatesAddressAndCA(t *testing.T) {
	publisher, err := Dial("", "", newTranslator(), fake.NewNopeRetrier(), staticResolver("192.0.2.10"))
	require.Error(t, err)
	require.Nil(t, publisher)

	publisher, err = Dial("localhost:9090", t.TempDir()+"/missing-ca.pem", newTranslator(), fake.NewNopeRetrier(), staticResolver("192.0.2.10"))
	require.Error(t, err)
	require.Nil(t, publisher)
}

func newBufconnPublisher(
	t *testing.T,
	retrier metric.Retrier,
	serverErrors ...error,
) (*Publisher, *recordingMetricsServer) {
	t.Helper()
	return newBufconnPublisherWithResolver(t, retrier, staticResolver("192.0.2.10"), serverErrors...)
}

func newBufconnPublisherWithResolver(
	t *testing.T,
	retrier metric.Retrier,
	resolver metric.OutboundIPFunc,
	serverErrors ...error,
) (*Publisher, *recordingMetricsServer) {
	t.Helper()
	listener := bufconn.Listen(1024 * 1024)
	serverCreds, _, err := grpctls.ServerCredentials("", "")
	require.NoError(t, err)
	clientCreds, err := grpctls.ClientCredentials("")
	require.NoError(t, err)

	metricsServer := &recordingMetricsServer{errors: serverErrors}
	server := grpc.NewServer(grpc.Creds(serverCreds))
	metricspb.RegisterMetricsServer(server, metricsServer)
	go func() { _ = server.Serve(listener) }()

	conn, err := grpc.NewClient(
		"passthrough:///bufnet",
		grpc.WithTransportCredentials(clientCreds),
		grpc.WithContextDialer(func(context.Context, string) (net.Conn, error) {
			return listener.Dial()
		}),
	)
	require.NoError(t, err)
	publisher := NewPublisher(conn, newTranslator(), retrier, resolver)
	t.Cleanup(func() {
		_ = publisher.Close()
		server.Stop()
		_ = listener.Close()
	})
	return publisher, metricsServer
}

func newTranslator() metric.Translator {
	return translator.NewMetric(translation.NewGauge(), translation.NewCounter())
}

func staticResolver(value string) metric.OutboundIPFunc {
	return func(context.Context, string) (netip.Addr, error) {
		return netip.MustParseAddr(value), nil
	}
}

func testBatch() []*metric.Metric {
	return []*metric.Metric{metric.NewMetric(metric.Alloc, types.Gauge(1))}
}

func statusError(code codes.Code) error {
	return status.Error(code, code.String())
}
