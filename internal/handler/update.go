//go:generate mockgen -source=update.go -destination=update_mock_test.go -package=handler_test
package handler

import (
	"context"
	"errors"
	"net"
	"net/http"
	"time"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/audit"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler/request/params"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/interfaces"
	"go.uber.org/zap"
)

type UpdateMetricProcessor interface {
	Update(ctx context.Context, updateParams params.Update) error
}

type AuditEventPublisher interface {
	Notify(ctx context.Context, event audit.Event) error
}

type UpdateParamsParser interface {
	Parse(req *http.Request) (*params.Update, error)
}

type UpdateResponseWriter interface {
	WriteHeaders(resp http.ResponseWriter)
	WriteError(resp http.ResponseWriter, err string, code int)
	WriteBody(resp http.ResponseWriter) error
}

// Update обрабатывает обновление одной метрики и публикует событие аудита после успешной записи.
type Update struct {
	metricProcessor UpdateMetricProcessor
	requestParser   UpdateParamsParser
	responseWriter  UpdateResponseWriter
	auditPublisher  AuditEventPublisher
	logger          interfaces.Logger
}

// NewUpdate собирает хендлер обновления метрики с выбранными форматами запроса и ответа.
func NewUpdate(
	metricProcessor UpdateMetricProcessor,
	requestParser UpdateParamsParser,
	responseWriter UpdateResponseWriter,
	auditPublisher AuditEventPublisher,
	logger interfaces.Logger,
) *Update {
	return &Update{
		metricProcessor: metricProcessor,
		requestParser:   requestParser,
		responseWriter:  responseWriter,
		auditPublisher:  auditPublisher,
		logger:          logger,
	}
}

// ServeHTTP обновляет метрику и после успеха отправляет событие аудита, не меняя ответ при ошибке доставки события.
func (u *Update) ServeHTTP(resp http.ResponseWriter, req *http.Request) {
	u.responseWriter.WriteHeaders(resp)

	updateParams, err := u.requestParser.Parse(req)
	if err != nil {
		switch {
		case errors.Is(err, ErrUnsupportedMetricType):
			u.responseWriter.WriteError(resp, "Unsupported method", http.StatusBadRequest)
		case errors.Is(err, ErrInvalidValueFormat):
			u.responseWriter.WriteError(resp, "Invalid value format", http.StatusBadRequest)
		case errors.Is(err, ErrInvalidParams):
			u.responseWriter.WriteError(resp, "Not found", http.StatusNotFound)
		default:
			u.responseWriter.WriteError(resp, "Request parsing error", http.StatusInternalServerError)
		}

		return
	}

	if updateParams == nil {
		u.responseWriter.WriteError(resp, "Unexpected params", http.StatusInternalServerError)
		return
	}

	updateContext, cancel := context.WithTimeout(req.Context(), time.Duration(5)*time.Second)
	defer cancel()

	if err := u.metricProcessor.Update(updateContext, *updateParams); err != nil {
		u.responseWriter.WriteError(resp, "Processing request failed", http.StatusInternalServerError)
		return
	}

	event := newAuditEvent(req, []string{updateParams.ID})
	if err := u.auditPublisher.Notify(updateContext, event); err != nil {
		u.logger.Warn("Audit event publishing failed", zap.Error(err))
	}

	if err := u.responseWriter.WriteBody(resp); err != nil {
		u.responseWriter.WriteError(resp, "Write header error", http.StatusInternalServerError)
		return
	}
}

func newAuditEvent(req *http.Request, metrics []string) audit.Event {
	ipAddress := req.RemoteAddr
	if host, _, err := net.SplitHostPort(req.RemoteAddr); err == nil {
		ipAddress = host
	}

	return audit.Event{
		TS:        time.Now().Unix(),
		Metrics:   metrics,
		IPAddress: ipAddress,
	}
}
