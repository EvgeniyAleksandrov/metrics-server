package server

import (
	"context"
	"net"
	"net/netip"
	"time"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/audit"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler/request/params"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/interfaces"
	models "github.com/EvgeniyAleksandrov/metrics-server/internal/model"
	metricspb "github.com/EvgeniyAleksandrov/metrics-server/internal/proto"
	"go.uber.org/zap"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials"
	"google.golang.org/grpc/peer"
	"google.golang.org/grpc/status"
)

const updateTimeout = 5 * time.Second

type BatchProcessor interface {
	UpdateBatch(ctx context.Context, updates []params.Update) error
}

type AuditEventPublisher interface {
	Notify(ctx context.Context, event audit.Event) error
}

// MetricsServer преобразует gRPC-запросы в пакетные обновления существующего сервиса.
type MetricsServer struct {
	metricspb.UnimplementedMetricsServer
	processor      BatchProcessor
	auditPublisher AuditEventPublisher
	logger         interfaces.Logger
}

func NewMetricsServer(
	processor BatchProcessor,
	auditPublisher AuditEventPublisher,
	logger interfaces.Logger,
) *MetricsServer {
	return &MetricsServer{
		processor:      processor,
		auditPublisher: auditPublisher,
		logger:         logger,
	}
}

// New собирает TLS gRPC-сервер и условно подключает проверку доверенных подсетей.
func New(
	metricsServer *MetricsServer,
	creds credentials.TransportCredentials,
	trustedSubnets []netip.Prefix,
) *grpc.Server {
	options := []grpc.ServerOption{grpc.Creds(creds)}
	if len(trustedSubnets) > 0 {
		options = append(options, grpc.ChainUnaryInterceptor(TrustedSubnetInterceptor(trustedSubnets)))
	}

	server := grpc.NewServer(options...)
	metricspb.RegisterMetricsServer(server, metricsServer)
	return server
}

func (s *MetricsServer) UpdateMetrics(
	ctx context.Context,
	req *metricspb.UpdateMetricsRequest,
) (*metricspb.UpdateMetricsResponse, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "update metrics request is required")
	}

	updates := make([]params.Update, 0, len(req.GetMetrics()))
	for _, item := range req.GetMetrics() {
		update, err := fromProto(item)
		if err != nil {
			return nil, err
		}
		updates = append(updates, update)
	}
	if len(updates) == 0 {
		return &metricspb.UpdateMetricsResponse{}, nil
	}

	updateCtx, cancel := context.WithTimeout(ctx, updateTimeout)
	defer cancel()
	if err := s.processor.UpdateBatch(updateCtx, updates); err != nil {
		s.logger.Warn("gRPC metrics processing error", zap.Error(err))
		return nil, status.Error(codes.Internal, "failed to save metrics")
	}

	if s.auditPublisher != nil {
		if err := s.auditPublisher.Notify(updateCtx, newAuditEvent(ctx, updates)); err != nil {
			s.logger.Warn("gRPC audit event publishing failed", zap.Error(err))
		}
	}

	return &metricspb.UpdateMetricsResponse{}, nil
}

func fromProto(item *metricspb.Metric) (params.Update, error) {
	if item == nil || item.GetId() == "" {
		return params.Update{}, status.Error(codes.InvalidArgument, "metric id is required")
	}

	switch item.GetType() {
	case metricspb.Metric_GAUGE:
		value := item.GetValue()
		return params.Update{ID: item.GetId(), MType: models.Gauge, Value: &value}, nil
	case metricspb.Metric_COUNTER:
		delta := item.GetDelta()
		return params.Update{ID: item.GetId(), MType: models.Counter, Delta: &delta}, nil
	default:
		return params.Update{}, status.Errorf(codes.InvalidArgument, "unknown metric type: %d", item.GetType())
	}
}

func newAuditEvent(ctx context.Context, updates []params.Update) audit.Event {
	metricNames := make([]string, len(updates))
	for i, update := range updates {
		metricNames[i] = update.ID
	}

	ipAddress := ""
	if p, ok := peer.FromContext(ctx); ok && p.Addr != nil {
		ipAddress = p.Addr.String()
		if host, _, err := net.SplitHostPort(ipAddress); err == nil {
			ipAddress = host
		}
	}

	return audit.Event{
		TS:        time.Now().Unix(),
		Metrics:   metricNames,
		IPAddress: ipAddress,
	}
}
