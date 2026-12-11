package build

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestRunGeneratesCompilesAndIsIdempotent(t *testing.T) {
	dir := makeFixture(t, map[string]string{
		"alpha/alpha.go": `package alpha

// generate:reset
type Sample struct{ Value int }

// Reset uses custom behavior.
func (s *Sample) Reset() { s.Value = 42 }
`,
		"beta/beta.go": `package beta

// generate:reset
type Sample struct {
	Values []string
	Lookup map[string]int
}
`,
	})

	generator := BuildReset()
	if err := generator.Run(dir); err != nil {
		t.Fatal(err)
	}
	runGoTest(t, dir, "./...")

	paths := []string{
		filepath.Join(dir, "alpha", "alpha.go"),
		filepath.Join(dir, "alpha", "reset.gen.go"),
		filepath.Join(dir, "beta", "beta.go"),
		filepath.Join(dir, "beta", "reset.gen.go"),
	}
	first := snapshotFiles(t, paths)
	if err := generator.Run(dir); err != nil {
		t.Fatal(err)
	}
	second := snapshotFiles(t, paths)
	if !reflect.DeepEqual(first, second) {
		t.Fatalf("second run changed files:\nfirst: %#v\nsecond: %#v", first, second)
	}
}

func TestRunGeneratesResetCalledFromSourceOnFirstRun(t *testing.T) {
	dir := makeFixture(t, map[string]string{
		"alpha/alpha.go": `package alpha

// generate:reset
type Sample struct {
	Value int
}

func ClearSample(sample *Sample) {
	sample.Reset()
}
`,
	})

	generator := BuildReset()
	if err := generator.Run(dir); err != nil {
		t.Fatal(err)
	}

	generatedPath := filepath.Join(dir, "alpha", "reset.gen.go")
	content, err := os.ReadFile(generatedPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(content), "func (rs *Sample) Reset()") {
		t.Fatalf("generated Reset method is missing:\n%s", content)
	}

	runGoTest(t, dir, "./...")
}

type fileState struct {
	modTime time.Time
	content []byte
	mode    os.FileMode
}

func snapshotFiles(t *testing.T, paths []string) map[string]fileState {
	t.Helper()

	result := make(map[string]fileState, len(paths))
	for _, path := range paths {
		content, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		result[path] = fileState{content: content, mode: info.Mode(), modTime: info.ModTime()}
	}

	return result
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
