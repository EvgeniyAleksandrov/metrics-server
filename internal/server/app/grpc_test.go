package app

import (
	"context"
	"net"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/audit"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/config"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/grpc/keys"
	grpcserver "github.com/EvgeniyAleksandrov/metrics-server/internal/grpc/server"
	grpctls "github.com/EvgeniyAleksandrov/metrics-server/internal/grpc/tls"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler/request/params"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/repository/values"
	metricspb "github.com/EvgeniyAleksandrov/metrics-server/internal/proto"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/repository"
	"github.com/stretchr/testify/require"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/connectivity"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

func TestBuildServerGRPCDisabled(t *testing.T) {
	server := newTestServer(t, false)
	require.Nil(t, server.grpcServer)
	require.Empty(t, server.grpcAddress)
}

func TestBuildServerRejectsIncompleteGRPCTLSPair(t *testing.T) {
	for _, test := range []struct {
		name     string
		certFile string
		keyFile  string
	}{
		{name: "certificate only", certFile: "server.crt"},
		{name: "key only", keyFile: "server.key"},
	} {
		t.Run(test.name, func(t *testing.T) {
			server, err := BuildServer(t.Context(), &config.Server{
				Address:       availableAddress(t),
				GRPCAddress:   availableAddress(t),
				FilePath:      filepath.Join(t.TempDir(), "metrics.json"),
				StoreInterval: -1,
				GRPCTLSCert:   test.certFile,
				GRPCTLSKey:    test.keyFile,
			}, zap.NewNop())

			require.Nil(t, server)
			require.ErrorContains(t, err, "configure gRPC TLS")
		})
	}
}

func TestServerRunGRPCSharesStorageWithHTTP(t *testing.T) {
	server := buildGRPCTestServer(t, "")
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- server.Run(ctx) }()
	client := newGRPCTestClient(t, server.grpcAddress)

	var err error
	require.Eventually(t, func() bool {
		_, err = client.UpdateMetrics(metadata.NewOutgoingContext(
			t.Context(), metadata.Pairs(keys.RealIP, "192.0.2.10"),
		), grpcUpdateRequest(12.5))
		return err == nil
	}, 5*time.Second, 20*time.Millisecond)
	require.NoError(t, err)
	requireHTTPStatus(t, server.httpServer.Addr, "/value/gauge/Alloc", http.StatusOK)

	cancel()
	require.NoError(t, <-runErr)
}

func TestServerRunGRPCTrustedSubnet(t *testing.T) {
	server := buildGRPCTestServer(t, "192.0.2.0/24")
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- server.Run(ctx) }()
	client := newGRPCTestClient(t, server.grpcAddress)

	require.Eventually(t, func() bool {
		_, err := client.UpdateMetrics(t.Context(), grpcUpdateRequest(1))
		return status.Code(err) == codes.PermissionDenied
	}, 5*time.Second, 20*time.Millisecond)
	response := request(t, server, http.MethodGet, "/value/gauge/Alloc", "", http.StatusNotFound)
	require.Equal(t, "Not Found\n", response.Body.String())

	_, err := client.UpdateMetrics(metadata.NewOutgoingContext(
		t.Context(), metadata.Pairs(keys.RealIP, "192.0.2.10"),
	), grpcUpdateRequest(7.5))
	require.NoError(t, err)
	response = request(t, server, http.MethodGet, "/value/gauge/Alloc", "", http.StatusOK)
	require.Equal(t, "7.5", response.Body.String())

	cancel()
	require.NoError(t, <-runErr)
}

func TestServerRunReturnsGRPCListenError(t *testing.T) {
	occupied, err := (&net.ListenConfig{}).Listen(t.Context(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = occupied.Close() })

	server := newTestServer(t, false)
	server.grpcAddress = occupied.Addr().String()
	serverCreds, _, err := grpctls.ServerCredentials("", "")
	require.NoError(t, err)
	server.grpcServer = grpcserver.New(
		grpcserver.NewMetricsServer(nil, audit.NewPublisher(), zap.NewNop()),
		serverCreds,
		nil,
	)
	storage := &closeTrackingStorage{Storage: server.storage}
	server.storage = storage

	err = server.Run(context.Background())

	require.ErrorContains(t, err, "gRPC server listen")
	require.Equal(t, 1, storage.closeCount)
	requireHTTPUnavailable(t, server.httpServer.Addr)
}

func TestServerRunFinishesActiveGRPCBeforeStorageClose(t *testing.T) {
	storage := &closeTrackingStorage{Storage: repository.NewMemStorage()}
	requestStarted := make(chan struct{})
	releaseRequest := make(chan struct{})
	processor := &blockingBatchProcessor{
		storage: storage,
		started: requestStarted,
		release: releaseRequest,
	}
	server := newGRPCLifecycleTestServer(t, storage, processor, time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- server.Run(ctx) }()
	client := newGRPCTestClient(t, server.grpcAddress)
	rpcErr := make(chan error, 1)
	go func() {
		_, err := client.UpdateMetrics(t.Context(), grpcUpdateRequest(12.5))
		rpcErr <- err
	}()

	select {
	case <-requestStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("gRPC request did not start")
	}
	cancel()
	select {
	case err := <-runErr:
		t.Fatalf("server stopped before active RPC finished: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(releaseRequest)
	require.NoError(t, <-rpcErr)
	require.NoError(t, <-runErr)
	require.Equal(t, 1, storage.closeCount)
	gauge, err := storage.GetGauge(t.Context(), "Alloc")
	require.NoError(t, err)
	require.Equal(t, 12.5, gauge)
}

func TestServerRunForcesStuckGRPCAfterTimeout(t *testing.T) {
	storage := &closeTrackingStorage{Storage: repository.NewMemStorage()}
	requestStarted := make(chan struct{})
	releaseRequest := make(chan struct{})
	processor := &blockingBatchProcessor{
		storage: storage,
		started: requestStarted,
		release: releaseRequest,
	}
	server := newGRPCLifecycleTestServer(t, storage, processor, 50*time.Millisecond)
	ctx, cancel := context.WithCancel(context.Background())
	runErr := make(chan error, 1)
	go func() { runErr <- server.Run(ctx) }()
	client := newGRPCTestClient(t, server.grpcAddress)
	rpcErr := make(chan error, 1)
	go func() {
		_, err := client.UpdateMetrics(t.Context(), grpcUpdateRequest(1))
		rpcErr <- err
	}()
	t.Cleanup(func() { close(releaseRequest) })

	select {
	case <-requestStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("gRPC request did not start")
	}
	cancel()

	select {
	case err := <-runErr:
		require.ErrorIs(t, err, context.DeadlineExceeded)
	case <-time.After(2 * time.Second):
		t.Fatal("server did not force gRPC shutdown after timeout")
	}
	require.Error(t, <-rpcErr)
	require.Equal(t, 1, storage.closeCount)
}

type blockingBatchProcessor struct {
	storage *closeTrackingStorage
	started chan struct{}
	release chan struct{}
}

func (p *blockingBatchProcessor) UpdateBatch(ctx context.Context, updates []params.Update) error {
	close(p.started)
	<-p.release
	for _, update := range updates {
		if err := p.storage.SetGauge(ctx, values.Gauge{Name: update.ID, Value: *update.Value}); err != nil {
			return err
		}
	}
	return nil
}

func newGRPCLifecycleTestServer(
	t *testing.T,
	storage *closeTrackingStorage,
	processor grpcserver.BatchProcessor,
	shutdownTimeout time.Duration,
) *Server {
	t.Helper()
	serverCreds, _, err := grpctls.ServerCredentials("", "")
	require.NoError(t, err)
	return &Server{
		httpServer: &http.Server{Addr: availableAddress(t), Handler: http.NewServeMux()},
		grpcServer: grpcserver.New(
			grpcserver.NewMetricsServer(processor, audit.NewPublisher(), zap.NewNop()),
			serverCreds,
			nil,
		),
		grpcAddress:     availableAddress(t),
		shutdownTimeout: shutdownTimeout,
		storage:         storage,
		logger:          zap.NewNop(),
	}
}

func buildGRPCTestServer(t *testing.T, trustedSubnet string) *Server {
	t.Helper()
	server, err := BuildServer(t.Context(), &config.Server{
		Address:       availableAddress(t),
		GRPCAddress:   availableAddress(t),
		TrustedSubnet: trustedSubnet,
		FilePath:      filepath.Join(t.TempDir(), "metrics.json"),
		StoreInterval: -1,
	}, zap.NewNop())
	require.NoError(t, err)
	return server
}

func newGRPCTestClient(t *testing.T, address string) metricspb.MetricsClient {
	t.Helper()
	creds, err := grpctls.ClientCredentials("")
	require.NoError(t, err)
	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(creds))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	conn.Connect()
	require.Eventually(t, func() bool {
		return conn.GetState() == connectivity.Ready
	}, 5*time.Second, 20*time.Millisecond)
	return metricspb.NewMetricsClient(conn)
}

func grpcUpdateRequest(value float64) *metricspb.UpdateMetricsRequest {
	return metricspb.UpdateMetricsRequest_builder{Metrics: []*metricspb.Metric{
		metricspb.Metric_builder{Id: "Alloc", Type: metricspb.Metric_GAUGE, Value: value}.Build(),
	}}.Build()
}

func TestShutdownGRPCServerWithoutCalls(t *testing.T) {
	serverCreds, _, err := grpctls.ServerCredentials("", "")
	require.NoError(t, err)
	server := grpcserver.New(grpcserver.NewMetricsServer(nil, nil, zap.NewNop()), serverCreds, nil)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, shutdownGRPCServer(ctx, server))
}
