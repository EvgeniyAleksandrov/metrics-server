package planner

import (
	"reflect"
	"strings"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/pkg/generator/reset/loader"
)

func TestCollectTargets(t *testing.T) {
	dir := makeFixture(t, map[string]string{
		"alpha/alpha.go": `package alpha

// generate:reset
type Alpha struct{ Value int }

type (
	// generate:reset
	Beta struct{ Value string }
	Gamma struct{ Value bool }
)

// generate:reset extra
type Ignored struct{}

// generate:reset
type Number int
`,
		"beta/beta.go": `package beta

// generate:reset
type Delta struct{ Values []string }
`,
	})

	pkgs, err := loader.NewLoader().Load(dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	groups, err := collectTargets(pkgs)
	if err != nil {
		t.Fatal(err)
	}

	got := make(map[string][]string)
	for _, group := range groups {
		for _, target := range group.targets {
			got[group.pkg.PkgPath] = append(got[group.pkg.PkgPath], target.spec.Name.Name)
		}
	}

	want := map[string][]string{
		"fixture/alpha": {"Alpha", "Beta"},
		"fixture/beta":  {"Delta"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("targets = %#v, want %#v", got, want)
	}
}

func TestCollectTargetsRejectsAlias(t *testing.T) {
	dir := makeFixture(t, map[string]string{
		"alpha/alpha.go": `package alpha

// generate:reset
type Alias = struct{ Value int }
`,
	})

	pkgs, err := loader.NewLoader().Load(dir, nil)
	if err != nil {
		t.Fatal(err)
	}

	_, err = collectTargets(pkgs)
	if err == nil || !strings.Contains(err.Error(), "Alias") {
		t.Fatalf("error = %v, want alias name", err)
	}
}
