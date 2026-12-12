package reset

import "github.com/EvgeniyAleksandrov/metrics-server/pkg/generator/reset/planner"

// Planner строит план изменений для указанной директории.
type Planner interface {
	Plan(dir string) (planner.Plan, error)
}

// Validator проверяет план до применения изменений.
type Validator interface {
	Validate(dir string, plan planner.Plan) error
}

// Writer применяет проверенный план изменений.
type Writer interface {
	Write(plan planner.Plan) error
}

// Reset координирует построение, проверку и применение плана генерации.
type Reset struct {
	planner   Planner
	validator Validator
	writer    Writer
}

// NewReset создаёт генератор из переданных зависимостей.
func NewReset(planner Planner, validator Validator, writer Writer) *Reset {
	return &Reset{planner: planner, validator: validator, writer: writer}
}

// Run генерирует методы Reset для пакетов ./... относительно dir.
func (r *Reset) Run(dir string) error {
	plan, err := r.planner.Plan(dir)
	if err != nil {
		return err
	}

	if err := r.validator.Validate(dir, plan); err != nil {
		return err
	}

	return r.writer.Write(plan)
}
