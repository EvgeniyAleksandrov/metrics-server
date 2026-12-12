package main

import (
	"github.com/EvgeniyAleksandrov/metrics-server/cmd/staticlint/build"
	"golang.org/x/tools/go/analysis/multichecker"
)

func main() {
	multichecker.Main(build.Analyzers()...)
}
