package main

import (
	"context"
	"crypto/rsa"
	"fmt"
	"net/http"
	"os/signal"
	"syscall"
	"time"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/agent"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/config"
	metriccrypto "github.com/EvgeniyAleksandrov/metrics-server/internal/crypto"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/getter"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/translator"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/translator/translation"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/resource"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/retry"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/retry/checker/publisher"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/retry/policy"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/version"
	"go.uber.org/zap"
)

func main() {
	version.PrintVersionInfo()

	logger, err := zap.NewProduction()
	if err != nil {
		panic(fmt.Sprintf("Can't create interfaces: %s", err.Error()))
	}

	defer func() { _ = logger.Sync() }()

	agentConfig, err := config.ParseAgentConfig()
	if err != nil {
		logger.Fatal("Parse agent config error", zap.Error(err))
	}

	publishRetrier := retry.NewRetry(publisher.NewSendError(), policy.NewExponentialBackOff(3, 2))

	var publicKey *rsa.PublicKey
	if agentConfig.CryptoKey != "" {
		publicKey, err = metriccrypto.LoadPublicKey(agentConfig.CryptoKey)
		if err != nil {
			logger.Fatal("Load public crypto key error", zap.Error(err))
		}
	}

	a := agent.NewAgent(
		resource.NewManager(
			resource.NewMemory(),
			resource.NewPollCounter(),
			resource.NewRandom(),
			resource.NewSystem(),
		),
		[]agent.MetricGetter{
			getter.NewRandom(),
			getter.NewPullCounter(),
			getter.NewMemory(),
			getter.NewSystem(),
		},
		metric.NewPublisher(
			&http.Client{},
			translator.NewMetric(translation.NewGauge(), translation.NewCounter()),
			publishRetrier,
			agentConfig.Key,
			publicKey,
			outboundIP,
		),
		agentConfig.Address,
		time.Duration(agentConfig.PoolInterval)*time.Second,
		time.Duration(agentConfig.ReportInterval)*time.Second,
		agentConfig.RateLimit,
		logger,
		10*time.Second,
	)

	stopContext, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT, syscall.SIGQUIT)
	defer stop()

	logger.Info(
		"Agent started",
		zap.String("addr", agentConfig.Address),
		zap.Int("pollInterval", agentConfig.PoolInterval),
		zap.Int("reportInterval", agentConfig.ReportInterval),
	)

	a.Run(stopContext)
}
