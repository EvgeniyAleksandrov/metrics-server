package main

import (
	"context"
	"crypto/rsa"
	"fmt"
	"os/signal"
	"syscall"
	"time"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/agent"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/config"
	metriccrypto "github.com/EvgeniyAleksandrov/metrics-server/internal/crypto"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/metric/getter"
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
	if agentConfig.GRPCAddress == "" && agentConfig.CryptoKey != "" {
		publicKey, err = metriccrypto.LoadPublicKey(agentConfig.CryptoKey)
		if err != nil {
			logger.Fatal("Load public crypto key error", zap.Error(err))
		}
	}

	metricPublisher, publisherCloser, err := buildMetricPublisher(agentConfig, publicKey, publishRetrier, logger)
	if err != nil {
		logger.Fatal("Build metric publisher error", zap.Error(err))
	}
	if publisherCloser != nil {
		defer func() {
			if err := publisherCloser.Close(); err != nil {
				logger.Warn("Close metric publisher error", zap.Error(err))
			}
		}()
	}

	serverAddress := agentConfig.Address
	transport := "http"
	if agentConfig.GRPCAddress != "" {
		serverAddress = agentConfig.GRPCAddress
		transport = "grpc"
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
		metricPublisher,
		serverAddress,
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
		zap.String("addr", serverAddress),
		zap.String("transport", transport),
		zap.Int("pollInterval", agentConfig.PoolInterval),
		zap.Int("reportInterval", agentConfig.ReportInterval),
	)

	a.Run(stopContext)
}
