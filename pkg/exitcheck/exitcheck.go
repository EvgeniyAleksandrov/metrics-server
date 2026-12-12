package exitcheck

import (
	"go/ast"

	"golang.org/x/tools/go/analysis"
)

// Analyzer reports direct calls to os.Exit in the main function of package main.
var Analyzer = &analysis.Analyzer{
	Name: "exitcheck",
	Doc:  "reports direct calls to os.Exit in the main function of package main",
	Run:  run,
}

func run(pass *analysis.Pass) (any, error) {
	if pass.Pkg.Name() != "main" {
		return nil, nil
	}

	for _, file := range pass.Files {
		if ast.IsGenerated(file) {
			continue
		}

		for _, declaration := range file.Decls {
			function, ok := declaration.(*ast.FuncDecl)
			if !ok || function.Recv != nil || function.Name.Name != "main" {
				continue
			}

			checkMain(pass, function)
		}
	}

	return nil, nil
}

func checkMain(pass *analysis.Pass, main *ast.FuncDecl) {
	ast.Inspect(main.Body, func(node ast.Node) bool {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			return true
		}

		selector, ok := call.Fun.(*ast.SelectorExpr)
		if !ok {
			return true
		}

		object := pass.TypesInfo.ObjectOf(selector.Sel)
		if object == nil || object.Pkg() == nil || object.Pkg().Path() != "os" || object.Name() != "Exit" {
			return true
		}

		pass.Reportf(call.Pos(), "direct call to os.Exit in main is forbidden")

		return true
	})
}
