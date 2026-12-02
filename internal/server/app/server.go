package app

import (
	"context"
	"errors"
	"net/http"
	"time"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/interfaces"
	"go.uber.org/zap"
)

// Server объединяет HTTP-сервер приложения и используемое им хранилище метрик.
type Server struct {
	httpServer *http.Server
	storage    interfaces.Storage
	logger     interfaces.Logger
}

// Run обслуживает запросы до ошибки или отмены контекста, выполняет graceful shutdown и закрывает хранилище.
func (s *Server) Run(ctx context.Context) error {
	defer s.storage.Close()

	errChan := make(chan error, 1)

	go func() {
		s.logger.Info("Server is started", zap.String("address", s.httpServer.Addr))
		errChan <- s.httpServer.ListenAndServe()
	}()

	select {
	case err := <-errChan:
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			return err
		}
		return nil
	case <-ctx.Done():
		s.logger.Info("Shutting down server gracefully...")

		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()

		return s.httpServer.Shutdown(shutdownCtx)
	}
}
