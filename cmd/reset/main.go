package main

import (
	"fmt"
	"os"

	"github.com/EvgeniyAleksandrov/metrics-server/cmd/reset/build"
)

func main() {
	generator := build.BuildReset()
	if err := generator.Run("."); err != nil {
		exitWithError(err)
	}
}

func exitWithError(err error) {
	fmt.Fprintln(os.Stderr, err)
	os.Exit(1)
}
