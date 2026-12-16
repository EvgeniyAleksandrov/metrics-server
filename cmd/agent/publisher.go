package main

import (
	"crypto/rsa"
	"io"
	"net/http"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/agent"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/config"
	grpcagent "github.com/EvgeniyAleksandrov/metrics-server/internal/grpc/agent"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/translator"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/translator/translation"
	"go.uber.org/zap"
)

func buildMetricPublisher(
	agentConfig *config.Agent,
	publicKey *rsa.PublicKey,
	retrier metric.Retrier,
	logger *zap.Logger,
) (agent.MetricPublisher, io.Closer, error) {
	metricTranslator := translator.NewMetric(translation.NewGauge(), translation.NewCounter())
	if agentConfig.GRPCAddress == "" {
		return metric.NewPublisher(
			&http.Client{},
			metricTranslator,
			retrier,
			agentConfig.Key,
			publicKey,
			outboundIP,
		), nil, nil
	}

	if agentConfig.GRPCTLSCA == "" {
		logger.Warn("gRPC TLS server verification is disabled without CA; traffic is vulnerable to MITM")
	}
	publisher, err := grpcagent.Dial(
		agentConfig.GRPCAddress,
		agentConfig.GRPCTLSCA,
		metricTranslator,
		retrier,
		outboundIP,
	)
	if err != nil {
		return nil, nil, err
	}
	logger.Info(
		"gRPC transport selected; HTTP address is ignored",
		zap.String("grpcAddress", agentConfig.GRPCAddress),
		zap.String("ignoredHTTPAddress", agentConfig.Address),
	)
	return publisher, publisher, nil
}
