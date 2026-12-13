package app

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/interfaces"
	"go.uber.org/zap"
)

// Server объединяет HTTP-серверы приложения и используемое ими хранилище метрик.
type Server struct {
	httpServer  *http.Server
	pprofServer *http.Server
	storage     interfaces.Storage
	logger      interfaces.Logger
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

	errChan := make(chan error, len(servers))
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

	remaining := len(servers)
	select {
	case err := <-errChan:
		remaining--
		runErr = err
	case <-ctx.Done():
	}

	s.logger.Info("Shutting down servers gracefully...")
	shutdownErr := shutdownServers(servers)

	for range remaining {
		runErr = errors.Join(runErr, <-errChan)
	}

	return errors.Join(runErr, shutdownErr)
}

func shutdownServers(servers []namedHTTPServer) error {
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	errChan := make(chan error, len(servers))
	for _, item := range servers {
		go func() {
			if err := item.server.Shutdown(shutdownCtx); err != nil {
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
