package loader

import (
	"fmt"
	"go/token"
	"sort"

	"golang.org/x/tools/go/packages"
)

// Loader загружает Go-пакеты и их сведения о типах.
type Loader struct{}

// NewLoader создаёт загрузчик пакетов.
func NewLoader() *Loader {
	return &Loader{}
}

// Load загружает ./... относительно dir с необязательным overlay.
func (l *Loader) Load(dir string, overlay map[string][]byte) ([]*packages.Package, error) {
	cfg := &packages.Config{
		Dir: dir,
		Mode: packages.NeedName |
			packages.NeedFiles |
			packages.NeedCompiledGoFiles |
			packages.NeedSyntax |
			packages.NeedTypes |
			packages.NeedTypesInfo |
			packages.NeedImports |
			packages.NeedDeps,
		Fset:    token.NewFileSet(),
		Overlay: overlay,
	}

	pkgs, err := packages.Load(cfg, "./...")
	if err != nil {
		return nil, fmt.Errorf("load packages: %w", err)
	}

	sort.Slice(pkgs, func(i, j int) bool {
		return pkgs[i].PkgPath < pkgs[j].PkgPath
	})

	for _, pkg := range pkgs {
		if len(pkg.Errors) > 0 {
			return nil, fmt.Errorf("load package %s: %s", pkg.PkgPath, pkg.Errors[0].Msg)
		}
	}

	return pkgs, nil
}
