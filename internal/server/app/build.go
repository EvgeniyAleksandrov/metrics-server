package app

import (
	"context"
	"crypto/rsa"
	"fmt"
	"net/http"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/audit"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/config"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/config/db"
	metriccrypto "github.com/EvgeniyAleksandrov/metrics-server/internal/crypto"
	grpcserver "github.com/EvgeniyAleksandrov/metrics-server/internal/grpc/server"
	grpctls "github.com/EvgeniyAleksandrov/metrics-server/internal/grpc/tls"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler/middleware"
	parserbatchupdate "github.com/EvgeniyAleksandrov/metrics-server/internal/handler/request/parser/batch/update"
	parserupdate "github.com/EvgeniyAleksandrov/metrics-server/internal/handler/request/parser/update"
	parservalue "github.com/EvgeniyAleksandrov/metrics-server/internal/handler/request/parser/value"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler/response/update"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler/response/value"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/interfaces"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/repository"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/retry"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/retry/checker/postgres"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/retry/policy"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/service"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/service/method"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/subnet"
	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"go.uber.org/zap"
	"google.golang.org/grpc/credentials"
)

const maxRequestSize = 8 * 1024 * 1024

// BuildServer собирает хранилище, обработчики, middleware и HTTP/gRPC-серверы приложения.
func BuildServer(ctx context.Context, serverConfig *config.Server, logger interfaces.Logger) (*Server, error) {
	trustedSubnets, err := subnet.Parse(serverConfig.TrustedSubnet)
	if err != nil {
		return nil, fmt.Errorf("parse trusted subnets: %w", err)
	}

	var privateKey *rsa.PrivateKey
	if serverConfig.CryptoKey != "" {
		privateKey, err = metriccrypto.LoadPrivateKey(serverConfig.CryptoKey)
		if err != nil {
			return nil, fmt.Errorf("load private crypto key: %w", err)
		}
	}

	var grpcCredentials credentials.TransportCredentials
	if serverConfig.GRPCAddress != "" {
		generated := false
		grpcCredentials, generated, err = grpctls.ServerCredentials(serverConfig.GRPCTLSCert, serverConfig.GRPCTLSKey)
		if err != nil {
			return nil, fmt.Errorf("configure gRPC TLS: %w", err)
		}
		if generated {
			logger.Warn("gRPC TLS certificate was not provided; using a generated self-signed certificate")
		}
	}

	storage, err := BuildStorage(ctx, serverConfig, logger)
	if err != nil {
		return nil, fmt.Errorf("build storage: %w", err)
	}

	counterMethod := method.NewCounter(storage, logger)
	gaugeMethod := method.NewGauge(storage, logger)

	processor := service.NewProcessor(gaugeMethod, counterMethod)
	batchProcessor := service.NewBatchProcessor(gaugeMethod, counterMethod)
	auditPublisher := buildAuditPublisher(serverConfig)

	jsonValueHandler := handler.NewValue(processor, parservalue.NewJSON(maxRequestSize), value.NewJSONWriter())
	pathValueHandler := handler.NewValue(processor, parservalue.NewPath(), value.NewValueWriter())
	jsonUpdateHandler := handler.NewUpdate(
		processor,
		parserupdate.NewJSON(maxRequestSize),
		update.NewJSONWriter(),
		auditPublisher,
		logger,
	)
	pathUpdateHandler := handler.NewUpdate(
		processor,
		parserupdate.NewPath(logger),
		update.NewValueWriter(),
		auditPublisher,
		logger,
	)
	jsonUpdateBatchHandler := handler.NewUpdateBatch(
		batchProcessor,
		parserbatchupdate.NewJSON(maxRequestSize),
		update.NewJSONWriter(),
		auditPublisher,
		logger,
	)

	router := chi.NewRouter()

	if serverConfig.Key != "" {
		router.Use(middleware.NewHashing(logger, serverConfig.Key).Do)
	}
	if privateKey != nil {
		router.Use(middleware.NewDecryption(logger, privateKey).Do)
	}
	router.Use(middleware.NewCompression(logger).Do)
	router.Use(middleware.NewLogging(logger).Do)

	router.Get("/", handler.NewRoot(processor).ServeHTTP)
	router.Get("/ping", handler.NewPing(storage, logger).ServeHTTP)
	router.Get("/ping/", handler.NewPing(storage, logger).ServeHTTP)

	router.Post("/value/", jsonValueHandler.ServeHTTP)
	router.Post("/value", jsonValueHandler.ServeHTTP)
	router.Get("/value/{method}/{name}", pathValueHandler.ServeHTTP)

	router.Group(func(updateRouter chi.Router) {
		if len(trustedSubnets) > 0 {
			updateRouter.Use(middleware.NewTrustedSubnet(trustedSubnets).Do)
		}

		updateRouter.Post("/update/", jsonUpdateHandler.ServeHTTP)
		updateRouter.Post("/update", jsonUpdateHandler.ServeHTTP)
		updateRouter.Post("/updates/", jsonUpdateBatchHandler.ServeHTTP)
		updateRouter.Post("/updates", jsonUpdateBatchHandler.ServeHTTP)
		updateRouter.Post("/update/{method}/{name}/{value}", pathUpdateHandler.ServeHTTP)
	})

	server := &Server{
		httpServer: &http.Server{
			Addr:    serverConfig.Address,
			Handler: router,
		},
		storage: storage,
		logger:  logger,
	}
	if grpcCredentials != nil {
		metricsServer := grpcserver.NewMetricsServer(batchProcessor, auditPublisher, logger)
		server.grpcServer = grpcserver.New(metricsServer, grpcCredentials, trustedSubnets)
		server.grpcAddress = serverConfig.GRPCAddress
	}

	if serverConfig.PprofEnabled {
		pprofRouter := chi.NewRouter()
		pprofRouter.Mount("/debug", chimiddleware.Profiler())
		server.pprofServer = &http.Server{
			Addr:    serverConfig.PprofAddress,
			Handler: pprofRouter,
		}
	}

	return server, nil
}

// BuildStorage выбирает PostgreSQL при заданном DSN, иначе создаёт файловую обёртку над хранилищем в памяти.
func BuildStorage(
	ctx context.Context,
	serverConfig *config.Server,
	logger interfaces.Logger,
) (
	interfaces.Storage, error) {
	if serverConfig.DatabaseDSN != "" {
		dbConnection, err := db.BuildDBConnection(ctx, serverConfig.DatabaseDSN)
		if err != nil {
			return nil, fmt.Errorf("build db connection: %w", err)
		}

		postgresStorageRetrier := retry.NewRetry(
			postgres.NewPGErrorChecker(),
			policy.NewExponentialBackOff(3, 2),
		)

		return repository.NewDBStorage(dbConnection, logger, postgresStorageRetrier), nil
	}

	fileStorage := repository.NewStorageSaver(
		ctx,
		repository.NewMemStorage(),
		serverConfig.FilePath, logger,
		serverConfig.StoreInterval,
	)

	if serverConfig.Restore {
		logger.Info("Start data loading")
		if err := fileStorage.Load(); err != nil {
			logger.Warn("Load data from file failed", zap.Error(err))
		} else {
			logger.Info("Data was loaded from file", zap.String("filepath", serverConfig.FilePath))
		}
	}

	return fileStorage, nil
}

func buildAuditPublisher(serverConfig *config.Server) *audit.Publisher {
	observers := make([]audit.Observer, 0, 2)
	if serverConfig.AuditFile != "" {
		observers = append(observers, audit.NewFileObserver(serverConfig.AuditFile))
	}
	if serverConfig.AuditURL != "" {
		observers = append(observers, audit.NewHTTPObserver(serverConfig.AuditURL))
	}

	return audit.NewPublisher(observers...)
}
