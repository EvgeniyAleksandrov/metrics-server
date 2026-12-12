package build

import (
	"github.com/EvgeniyAleksandrov/metrics-server/pkg/generator/reset"
	"github.com/EvgeniyAleksandrov/metrics-server/pkg/generator/reset/loader"
	"github.com/EvgeniyAleksandrov/metrics-server/pkg/generator/reset/planner"
	"github.com/EvgeniyAleksandrov/metrics-server/pkg/generator/reset/validator"
	"github.com/EvgeniyAleksandrov/metrics-server/pkg/generator/reset/writer"
)

// BuildReset собирает генератор со стандартными компонентами.
func BuildReset() *reset.Reset {
	packageLoader := loader.NewLoader()
	return reset.NewReset(
		planner.NewPlanner(packageLoader),
		validator.NewValidator(packageLoader),
		writer.NewWriter(),
	)
}
