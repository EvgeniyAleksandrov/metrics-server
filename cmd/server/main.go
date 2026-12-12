package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/config"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/server/app"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/version"
	"go.uber.org/zap"
)

func main() {
	version.PrintVersionInfo()

	logger, err := zap.NewProduction()
	if err != nil {
		panic(err)
	}
	defer func() { _ = logger.Sync() }()

	serverConfig, err := config.ParseServerConfig()
	if err != nil {
		logger.Fatal("Parse config error.", zap.Error(err))
	}

	stopContext, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGINT, syscall.SIGKILL)
	defer stop()

	server, err := app.BuildServer(stopContext, serverConfig, logger)
	if err != nil {
		logger.Fatal("Build server error.", zap.Error(err))
	}

	if err := server.Run(stopContext); err != nil {
		logger.Sugar().Fatalf("server run: %s", err.Error())
	}
}
