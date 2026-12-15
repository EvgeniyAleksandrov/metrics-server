package app

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/interfaces"
	"go.uber.org/zap"
	"google.golang.org/grpc"
)

const defaultShutdownTimeout = 10 * time.Second

// Server объединяет HTTP/gRPC-серверы приложения и используемое ими хранилище метрик.
type Server struct {
	httpServer      *http.Server
	pprofServer     *http.Server
	grpcServer      *grpc.Server
	grpcAddress     string
	shutdownTimeout time.Duration
	storage         interfaces.Storage
	logger          interfaces.Logger
}

type namedHTTPServer struct {
	server *http.Server
	name   string
}

// Run обслуживает запросы до ошибки или отмены контекста, выполняет graceful shutdown и закрывает хранилище.
func (s *Server) Run(ctx context.Context) (runErr error) {
	defer func() {
		runErr = errors.Join(runErr, s.storage.Close())
	}()

	servers := []namedHTTPServer{{name: "metrics", server: s.httpServer}}
	if s.pprofServer != nil {
		servers = append(servers, namedHTTPServer{name: "pprof", server: s.pprofServer})
	}

	serverCount := len(servers)
	if s.grpcServer != nil {
		serverCount++
	}

	var grpcListener net.Listener
	if s.grpcServer != nil {
		listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", s.grpcAddress)
		if err != nil {
			return fmt.Errorf("gRPC server listen: %w", err)
		}
		grpcListener = listener
		defer func() { _ = grpcListener.Close() }()
	}

	errChan := make(chan error, serverCount)
	for _, item := range servers {
		go func() {
			s.logger.Info(
				"Server is started",
				zap.String("server", item.name),
				zap.String("address", item.server.Addr),
			)
			err := item.server.ListenAndServe()
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				errChan <- fmt.Errorf("%s server: %w", item.name, err)
				return
			}
			errChan <- nil
		}()
	}

	if grpcListener != nil {
		go func() {
			s.logger.Info(
				"Server is started",
				zap.String("server", "grpc"),
				zap.String("address", grpcListener.Addr().String()),
			)
			err := s.grpcServer.Serve(grpcListener)
			if err != nil && !errors.Is(err, grpc.ErrServerStopped) && !errors.Is(err, net.ErrClosed) {
				errChan <- fmt.Errorf("gRPC server: %w", err)
				return
			}
			errChan <- nil
		}()
	}

	remaining := serverCount
	select {
	case err := <-errChan:
		remaining--
		runErr = err
	case <-ctx.Done():
	}

	s.logger.Info("Shutting down servers gracefully...")
	shutdownTimeout := s.shutdownTimeout
	if shutdownTimeout <= 0 {
		shutdownTimeout = defaultShutdownTimeout
	}
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()

	shutdownErr := shutdownServers(shutdownCtx, servers)
	if s.grpcServer != nil {
		shutdownErr = errors.Join(shutdownErr, shutdownGRPCServer(shutdownCtx, s.grpcServer))
	}

	for range remaining {
		runErr = errors.Join(runErr, <-errChan)
	}

	return errors.Join(runErr, shutdownErr)
}

func shutdownServers(ctx context.Context, servers []namedHTTPServer) error {
	errChan := make(chan error, len(servers))
	for _, item := range servers {
		go func() {
			if err := item.server.Shutdown(ctx); err != nil {
				shutdownErr := fmt.Errorf("shutdown %s server: %w", item.name, err)
				if closeErr := item.server.Close(); closeErr != nil {
					shutdownErr = errors.Join(shutdownErr, fmt.Errorf("close %s server: %w", item.name, closeErr))
				}
				errChan <- shutdownErr
				return
			}
			errChan <- nil
		}()
	}

	var shutdownErr error
	for range servers {
		shutdownErr = errors.Join(shutdownErr, <-errChan)
	}
	return shutdownErr
}

func shutdownGRPCServer(ctx context.Context, server *grpc.Server) error {
	stopped := make(chan struct{})
	go func() {
		server.GracefulStop()
		close(stopped)
	}()

	select {
	case <-stopped:
		return nil
	case <-ctx.Done():
		server.Stop()
		return fmt.Errorf("shutdown gRPC server: %w", ctx.Err())
	}
}
