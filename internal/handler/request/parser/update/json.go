package update

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler"
	"github.com/EvgeniyAleksandrov/metrics-server/internal/handler/request/params"
	models "github.com/EvgeniyAleksandrov/metrics-server/internal/model"
)

var ErrInvalidRequest = errors.New("invalid request")

// JSON разбирает одно обновление метрики и проверяет соответствующее типу поле Value или Delta.
type JSON struct {
	maxBytes int64
}

// NewJSON ограничивает размер тела значением maxBytes и паникует при неположительном лимите.
func NewJSON(maxBytes int64) *JSON {
	if maxBytes <= 0 {
		panic("MaxBytes must be more than 0")
	}

	return &JSON{
		maxBytes: maxBytes,
	}
}

// Parse декодирует обновление и отклоняет неизвестный тип или отсутствующее значение.
func (p *JSON) Parse(r *http.Request) (*params.Update, error) {
	if r == nil || r.Body == nil {
		return nil, ErrInvalidRequest
	}

	defer func() { _ = r.Body.Close() }()

	decoder := json.NewDecoder(
		http.MaxBytesReader(nil, r.Body, p.maxBytes),
	)

	updateParams := &params.Update{}

	if err := decoder.Decode(updateParams); err != nil {
		return nil, fmt.Errorf("decode json: %w", err)
	}

	if updateParams.ID == "" {
		return nil, handler.ErrInvalidParams
	}

	switch updateParams.MType {
	case models.Gauge:
		if updateParams.Value == nil {
			return nil, handler.ErrInvalidParams

		}
	case models.Counter:
		if updateParams.Delta == nil {
			return nil, handler.ErrInvalidParams
		}
	default:
		return nil, handler.ErrUnsupportedMetricType
	}

	return updateParams, nil
}
