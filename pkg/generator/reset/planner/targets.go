package planner

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

const resetMarker = "// generate:reset"

type target struct {
	pkg   *packages.Package
	file  *ast.File
	spec  *ast.TypeSpec
	named *types.Named
}

type packageTargets struct {
	pkg     *packages.Package
	targets []target
}

func collectTargets(pkgs []*packages.Package) ([]packageTargets, error) {
	var result []packageTargets

	for _, pkg := range pkgs {
		var targets []target

		for _, file := range pkg.Syntax {
			for _, decl := range file.Decls {
				genDecl, ok := decl.(*ast.GenDecl)
				if !ok || genDecl.Tok != token.TYPE {
					continue
				}

				for _, spec := range genDecl.Specs {
					typeSpec, ok := spec.(*ast.TypeSpec)
					if !ok || !isMarked(genDecl, typeSpec) {
						continue
					}

					obj, ok := pkg.TypesInfo.Defs[typeSpec.Name].(*types.TypeName)
					if !ok {
						continue
					}

					if _, isStruct := obj.Type().Underlying().(*types.Struct); !isStruct {
						continue
					}

					if typeSpec.Assign.IsValid() || obj.IsAlias() {
						return nil, fmt.Errorf("cannot generate Reset for alias %s.%s", pkg.PkgPath, typeSpec.Name.Name)
					}

					named, ok := obj.Type().(*types.Named)
					if !ok {
						return nil, fmt.Errorf("cannot generate Reset for %s.%s", pkg.PkgPath, typeSpec.Name.Name)
					}

					targets = append(targets, target{
						pkg:   pkg,
						file:  file,
						spec:  typeSpec,
						named: named,
					})
				}
			}
		}

		if len(targets) > 0 {
			sort.Slice(targets, func(i, j int) bool {
				return targets[i].spec.Name.Name < targets[j].spec.Name.Name
			})
			result = append(result, packageTargets{pkg: pkg, targets: targets})
		}
	}

	return result, nil
}

func isMarked(decl *ast.GenDecl, spec *ast.TypeSpec) bool {
	if hasResetMarker(spec.Doc) {
		return true
	}

	return len(decl.Specs) == 1 && hasResetMarker(decl.Doc)
}

func hasResetMarker(group *ast.CommentGroup) bool {
	if group == nil {
		return false
	}

	for _, comment := range group.List {
		if strings.TrimSpace(comment.Text) == resetMarker {
			return true
		}
	}

	return false
}
