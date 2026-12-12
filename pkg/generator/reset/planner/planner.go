package planner

import (
	"path/filepath"
	"sort"

	"golang.org/x/tools/go/packages"
)

// PackageLoader загружает пакеты для построения плана.
type PackageLoader interface {
	Load(dir string, overlay map[string][]byte) ([]*packages.Package, error)
}

// FileChange описывает итоговое содержимое изменяемого файла.
type FileChange struct {
	Path    string
	Content []byte
}

// Plan содержит все изменения, которые должны быть проверены и применены.
type Plan struct {
	Files []FileChange
}

// Planner строит план генерации для модуля.
type Planner struct {
	loader PackageLoader
}

// NewPlanner создаёт планировщик с заданным загрузчиком пакетов.
func NewPlanner(loader PackageLoader) *Planner {
	return &Planner{loader: loader}
}

// Plan строит детерминированный план изменений для ./... в dir.
func (p *Planner) Plan(dir string) (Plan, error) {
	pkgs, err := p.loader.Load(dir, nil)
	if err != nil {
		return Plan{}, err
	}

	groups, err := collectTargets(pkgs)
	if err != nil {
		return Plan{}, err
	}

	resettable := make(map[string]struct{})
	for _, group := range groups {
		for _, target := range group.targets {
			resettable[namedTypeKey(target.named)] = struct{}{}
		}
	}

	sources, err := planSourceChanges(groups)
	if err != nil {
		return Plan{}, err
	}

	plan := Plan{Files: sources}
	for _, group := range groups {
		content, err := renderPackage(group, resettable)
		if err != nil {
			return Plan{}, err
		}

		plan.Files = append(plan.Files, FileChange{
			Path:    filepath.Join(filepath.Dir(group.pkg.Fset.Position(group.targets[0].file.Pos()).Filename), "reset.gen.go"),
			Content: content,
		})
	}

	sort.Slice(plan.Files, func(i, j int) bool {
		return plan.Files[i].Path < plan.Files[j].Path
	})

	return plan, nil
}
