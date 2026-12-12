package planner

import (
	"strings"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/pkg/generator/reset/loader"
)

func TestPlanGenerationReplacesManualReset(t *testing.T) {
	dir := makeFixture(t, map[string]string{
		"alpha/alpha.go": `package alpha

type Other struct{ Value int }

// Other Reset documentation.
func (o *Other) Reset() { o.Value = 7 }

// generate:reset
type Sample struct{ Value int }

// Sample Reset documentation.
func (s *Sample) Reset() { s.Value = 42 }

func (s *Sample) String() string { return "sample" }

// generate:reset
type ValueSample struct{ Value int }

// ValueSample Reset documentation.
func (v ValueSample) Reset() { v.Value = 42 }

// generate:reset
type Generic[T any] struct{ Value T }

// Generic Reset documentation.
func (g Generic[T]) Reset() error { return nil }
`,
		"alpha/alpha_test.go": `package alpha

import "testing"

func TestReset(t *testing.T) {
	sample := Sample{Value: 1}
	sample.Reset()
	if sample.Value != 0 || sample.String() != "sample" {
		t.Fatalf("sample = %#v, want zero Value and preserved String", sample)
	}

	value := ValueSample{Value: 1}
	value.Reset()
	if value.Value != 0 {
		t.Fatalf("value = %#v, want zero Value", value)
	}

	generic := Generic[int]{Value: 1}
	generic.Reset()
	if generic.Value != 0 {
		t.Fatalf("generic = %#v, want zero Value", generic)
	}

	other := Other{Value: 1}
	other.Reset()
	if other.Value != 7 {
		t.Fatalf("other method changed: %#v", other)
	}
}
`,
	})

	plan, err := NewPlanner(loader.NewLoader()).Plan(dir)
	if err != nil {
		t.Fatal(err)
	}
	source := string(findPlanFile(t, plan, "alpha.go").Content)
	for _, unwanted := range []string{"Sample Reset documentation", "ValueSample Reset documentation", "Generic Reset documentation", "s.Value = 42", "v.Value = 42", "Reset() error"} {
		if strings.Contains(source, unwanted) {
			t.Errorf("source still contains %q:\n%s", unwanted, source)
		}
	}
	for _, wanted := range []string{"func (o *Other) Reset", "Other Reset documentation", "func (s *Sample) String"} {
		if !strings.Contains(source, wanted) {
			t.Errorf("source does not contain %q:\n%s", wanted, source)
		}
	}

	writeTestPlan(t, plan)
	runGoTest(t, dir, "./alpha")
}
