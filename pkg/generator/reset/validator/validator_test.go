package validator

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/EvgeniyAleksandrov/metrics-server/pkg/generator/reset/loader"
	"github.com/EvgeniyAleksandrov/metrics-server/pkg/generator/reset/planner"
)

func TestValidatePlanFailureLeavesAllSourcesUnchanged(t *testing.T) {
	const alphaSource = `package alpha

// generate:reset
type Sample struct{ Value int }

func (s *Sample) Reset() { s.Value = 42 }
`
	dir := makeFixture(t, map[string]string{
		"alpha/alpha.go": alphaSource,
		"beta/beta.go": `package beta

// generate:reset
type Sample struct{ Value int }
`,
	})

	packageLoader := loader.NewLoader()
	plan, err := planner.NewPlanner(packageLoader).Plan(dir)
	if err != nil {
		t.Fatal(err)
	}
	var betaPath string
	for i := range plan.Files {
		if filepath.Base(plan.Files[i].Path) == "reset.gen.go" && filepath.Base(filepath.Dir(plan.Files[i].Path)) == "beta" {
			betaPath = plan.Files[i].Path
			plan.Files[i].Content = []byte("package beta\n\nfunc Broken(")
		}
	}
	if betaPath == "" {
		t.Fatal("beta generated file is missing from plan")
	}

	validator := NewValidator(packageLoader)
	if validationErr := validator.Validate(dir, plan); validationErr == nil {
		t.Fatal("validation succeeded for invalid second package")
	}
	content, err := os.ReadFile(filepath.Join(dir, "alpha", "alpha.go"))
	if err != nil {
		t.Fatal(err)
	}
	if string(content) != alphaSource {
		t.Fatalf("first package changed:\n%s", content)
	}
	for _, path := range []string{
		filepath.Join(dir, "alpha", "reset.gen.go"),
		betaPath,
	} {
		if _, err := os.Stat(path); !os.IsNotExist(err) {
			t.Fatalf("generated file exists after failed validation: %s", path)
		}
	}
}

func TestValidateRejectsInvalidSourceWithEmptyPlan(t *testing.T) {
	dir := makeFixture(t, map[string]string{
		"alpha/alpha.go": `package alpha

type Sample struct{}

func UseSample(sample *Sample) {
	sample.Reset()
}
`,
	})

	err := NewValidator(loader.NewLoader()).Validate(dir, planner.Plan{})
	if err == nil {
		t.Fatal("validation succeeded for invalid source")
	}
}

func makeFixture(t *testing.T, files map[string]string) string {
	t.Helper()

	dir := t.TempDir()
	writeFixtureFile(t, dir, "go.mod", "module fixture\n\ngo 1.23\n")
	for name, content := range files {
		writeFixtureFile(t, dir, name, content)
	}

	return dir
}

func writeFixtureFile(t *testing.T, dir, name, content string) {
	t.Helper()

	path := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
