package handler

import (
	"context"
	"embed"
	"html/template"
	"log"
	"net/http"
	"time"

	"github.com/EvgeniyAleksandrov/metrics-server/internal/http/headers"
)

//go:embed templates/*.html
var templateFS embed.FS

type AllMetricsProcessor interface {
	GetAll(ctx context.Context) (map[string]map[string]string, error)
}

// Root отображает все сохранённые метрики на HTML-странице.
type Root struct {
	processor AllMetricsProcessor
	tmpl      *template.Template
}

// NewRoot создаёт хендлер главной страницы с HTML-шаблоном из встроенных файлов.
func NewRoot(processor AllMetricsProcessor) *Root {
	return &Root{
		processor: processor,
		tmpl:      template.Must(template.ParseFS(templateFS, "templates/root.html")),
	}
}

// ServeHTTP отдаёт HTML со всеми метриками или ответ 500 при ошибке загрузки данных.
func (v *Root) ServeHTTP(res http.ResponseWriter, req *http.Request) {
	res.Header().Set(headers.KeyContentType, headers.ValueTextHTML)

	getContext, cancel := context.WithTimeout(req.Context(), time.Duration(5)*time.Second)
	defer cancel()

	data, err := v.processor.GetAll(getContext)
	if err != nil {
		log.Println("ERROR:", err)
		http.Error(res, "Load metrics data", http.StatusInternalServerError)
		return
	}

	res.WriteHeader(http.StatusOK)

	if err := v.tmpl.Execute(res, data); err != nil {
		log.Println("ERROR:", err)
		http.Error(res, "Load data to template Error", http.StatusInternalServerError)
		return
	}
}
