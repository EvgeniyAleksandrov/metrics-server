package planner

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func findPlanFile(t *testing.T, plan Plan, suffix string) FileChange {
	t.Helper()

	for _, file := range plan.Files {
		if strings.HasSuffix(file.Path, suffix) {
			return file
		}
	}
	t.Fatalf("plan does not contain %q", suffix)
	return FileChange{}
}

func writeTestPlan(t *testing.T, plan Plan) {
	t.Helper()

	for _, file := range plan.Files {
		if err := os.WriteFile(file.Path, file.Content, 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func runGoTest(t *testing.T, dir, pattern string) {
	t.Helper()

	cmd := exec.CommandContext(t.Context(), "go", "test", pattern)
	cmd.Dir = dir
	output, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("go test %s: %v\n%s", pattern, err, output)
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
