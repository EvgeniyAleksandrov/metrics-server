package validator

import (
	"fmt"

	"github.com/EvgeniyAleksandrov/metrics-server/pkg/generator/reset/planner"
	"golang.org/x/tools/go/packages"
)

// PackageLoader загружает пакеты с итоговым overlay.
type PackageLoader interface {
	Load(dir string, overlay map[string][]byte) ([]*packages.Package, error)
}

// Validator проверяет итоговое состояние плана до записи.
type Validator struct {
	loader PackageLoader
}

// NewValidator создаёт проверяющий компонент с заданным загрузчиком.
func NewValidator(loader PackageLoader) *Validator {
	return &Validator{loader: loader}
}

// Validate проверяет все запланированные файлы через overlay.
func (v *Validator) Validate(dir string, plan planner.Plan) error {
	overlay := make(map[string][]byte, len(plan.Files))
	for _, file := range plan.Files {
		overlay[file.Path] = file.Content
	}

	pkgs, err := v.loader.Load(dir, overlay)
	if err != nil {
		return fmt.Errorf("validate generated code: %w", err)
	}
	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			return fmt.Errorf("validate generated code: load package %s: %s", pkg.PkgPath, pkg.Errors[0].Msg)
		}
	}

	return nil
}
