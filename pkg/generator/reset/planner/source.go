package planner

import (
	"fmt"
	"go/ast"
	"os"
	"path/filepath"
	"sort"
)

type sourceEdit struct {
	start int
	end   int
}

func planSourceChanges(groups []packageTargets) ([]FileChange, error) {
	var changes []FileChange

	for _, group := range groups {
		marked := make(map[string]struct{}, len(group.targets))
		for _, target := range group.targets {
			marked[target.spec.Name.Name] = struct{}{}
		}

		for _, file := range group.pkg.Syntax {
			path := group.pkg.Fset.Position(file.Pos()).Filename
			if filepath.Base(path) == "reset.gen.go" {
				continue
			}

			var edits []sourceEdit
			for _, decl := range file.Decls {
				method, ok := decl.(*ast.FuncDecl)
				if !ok || method.Name.Name != "Reset" || method.Recv == nil || len(method.Recv.List) != 1 {
					continue
				}
				if _, ok := marked[receiverBaseName(method.Recv.List[0].Type)]; !ok {
					continue
				}

				start := method.Pos()
				if method.Doc != nil {
					start = method.Doc.Pos()
				}
				edits = append(edits, sourceEdit{
					start: group.pkg.Fset.Position(start).Offset,
					end:   group.pkg.Fset.Position(method.End()).Offset,
				})
			}

			if len(edits) == 0 {
				continue
			}

			content, err := os.ReadFile(path)
			if err != nil {
				return nil, fmt.Errorf("read source %s: %w", path, err)
			}
			sort.Slice(edits, func(i, j int) bool {
				return edits[i].start > edits[j].start
			})
			for _, edit := range edits {
				end := edit.end
				if end < len(content) && content[end] == '\r' {
					end++
				}
				if end < len(content) && content[end] == '\n' {
					end++
				}
				content = append(content[:edit.start], content[end:]...)
			}

			changes = append(changes, FileChange{Path: path, Content: content})
		}
	}

	return changes, nil
}

func receiverBaseName(expression ast.Expr) string {
	switch expression := expression.(type) {
	case *ast.Ident:
		return expression.Name
	case *ast.StarExpr:
		return receiverBaseName(expression.X)
	case *ast.IndexExpr:
		return receiverBaseName(expression.X)
	case *ast.IndexListExpr:
		return receiverBaseName(expression.X)
	case *ast.ParenExpr:
		return receiverBaseName(expression.X)
	default:
		return ""
	}
}
