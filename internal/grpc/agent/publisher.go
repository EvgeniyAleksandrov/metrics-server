package agent

import (
	"context"
	"errors"
	"fmt"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/grpc/keys"
	grpctls "github.com/EvgeniyAleksandrov/metrics-server/internal/grpc/tls"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric"
	models "github.com/EvgeniyAleksandrov/metrics-server/internal/model"
	metricspb "github.com/EvgeniyAleksandrov/metrics-server/internal/proto"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/metadata"
	"google.golang.org/grpc/status"
)

// Publisher отправляет один снимок метрик одним gRPC-запросом.
type Publisher struct {
	conn       *grpc.ClientConn
	client     metricspb.MetricsClient
	translator metric.Translator
	retrier    metric.Retrier
	resolveIP  metric.OutboundIPFunc
}

func Dial(
	address, caFile string,
	translator metric.Translator,
	retrier metric.Retrier,
	resolveIP metric.OutboundIPFunc,
) (*Publisher, error) {
	if address == "" {
		return nil, errors.New("gRPC address is empty")
	}

	creds, err := grpctls.ClientCredentials(caFile)
	if err != nil {
		return nil, fmt.Errorf("configure gRPC TLS: %w", err)
	}
	conn, err := grpc.NewClient(address, grpc.WithTransportCredentials(creds))
	if err != nil {
		return nil, fmt.Errorf("create gRPC client: %w", err)
	}
	return NewPublisher(conn, translator, retrier, resolveIP), nil
}

func NewPublisher(
	conn *grpc.ClientConn,
	translator metric.Translator,
	retrier metric.Retrier,
	resolveIP metric.OutboundIPFunc,
) *Publisher {
	return &Publisher{
		conn:       conn,
		client:     metricspb.NewMetricsClient(conn),
		translator: translator,
		retrier:    retrier,
		resolveIP:  resolveIP,
	}
}

func (p *Publisher) PublishBatch(ctx context.Context, server string, metrics []*metric.Metric) error {
	request, err := p.buildRequest(metrics)
	if err != nil {
		return err
	}

	return p.retrier.Do(ctx, func() error {
		return p.publish(ctx, server, request)
	})
}

func (p *Publisher) publish(
	ctx context.Context,
	server string,
	request *metricspb.UpdateMetricsRequest,
) error {
	realIP, err := p.resolveIP(ctx, server)
	if err != nil {
		return fmt.Errorf("resolve outbound IP: %w", err)
	}

	callCtx := metadata.NewOutgoingContext(ctx, metadata.Pairs(keys.RealIP, realIP.String()))
	if _, err := p.client.UpdateMetrics(callCtx, request); err != nil {
		return classifyPublishError(err)
	}
	return nil
}

func (p *Publisher) buildRequest(metrics []*metric.Metric) (*metricspb.UpdateMetricsRequest, error) {
	items := make([]*metricspb.Metric, 0, len(metrics))
	for _, item := range metrics {
		translated, err := p.translator.Translate(item)
		if err != nil {
			return nil, fmt.Errorf("translate metric: %w", err)
		}

		switch translated.MType {
		case models.Gauge:
			if translated.Value == nil {
				return nil, fmt.Errorf("translate gauge %q: value is missing", translated.ID)
			}
			items = append(items, metricspb.Metric_builder{
				Id: translated.ID, Type: metricspb.Metric_GAUGE, Value: *translated.Value,
			}.Build())
		case models.Counter:
			if translated.Delta == nil {
				return nil, fmt.Errorf("translate counter %q: delta is missing", translated.ID)
			}
			items = append(items, metricspb.Metric_builder{
				Id: translated.ID, Type: metricspb.Metric_COUNTER, Delta: *translated.Delta,
			}.Build())
		default:
			return nil, fmt.Errorf("translate metric %q: unsupported type %q", translated.ID, translated.MType)
		}
	}
	return metricspb.UpdateMetricsRequest_builder{Metrics: items}.Build(), nil
}

func classifyPublishError(err error) error {
	switch status.Code(err) {
	case codes.Unavailable, codes.DeadlineExceeded, codes.ResourceExhausted:
		return fmt.Errorf("publish gRPC batch: %w: %v", metric.ErrNotPublished, err)
	case codes.PermissionDenied:
		return fmt.Errorf("publish gRPC batch: %w: %v", metric.ErrPublishForbidden, err)
	default:
		return fmt.Errorf("publish gRPC batch: %w", err)
	}
}

// Close закрывает принадлежащее паблишеру соединение; повторный вызов безопасен.
func (p *Publisher) Close() error {
	if p.conn == nil {
		return nil
	}
	conn := p.conn
	p.conn = nil
	return conn.Close()
}
