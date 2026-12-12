package writer

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/EvgeniyAleksandrov/metrics-server/pkg/generator/reset/planner"
)

func TestWriterSkipsUnchangedFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reset.gen.go")
	content := []byte("package alpha\n")
	if err := os.WriteFile(path, content, 0o600); err != nil {
		t.Fatal(err)
	}
	oldTime := time.Unix(123, 0)
	if err := os.Chtimes(path, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	if err := NewWriter().Write(planner.Plan{Files: []planner.FileChange{{Path: path, Content: content}}}); err != nil {
		t.Fatal(err)
	}

	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if !info.ModTime().Equal(oldTime) {
		t.Fatalf("modification time = %v, want %v", info.ModTime(), oldTime)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 600", info.Mode().Perm())
	}
}

func TestWriterReplacesFileAndPreservesMode(t *testing.T) {
	path := filepath.Join(t.TempDir(), "reset.gen.go")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	content := []byte("new content")

	if err := NewWriter().Write(planner.Plan{Files: []planner.FileChange{{Path: path, Content: content}}}); err != nil {
		t.Fatal(err)
	}

	actual, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(actual) != string(content) {
		t.Fatalf("content = %q, want %q", actual, content)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %o, want 600", info.Mode().Perm())
	}
}

func TestWriterCreatesFileWithoutTemporaryArtifacts(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "reset.gen.go")
	content := []byte("package alpha\n")

	if err := NewWriter().Write(planner.Plan{Files: []planner.FileChange{{Path: path, Content: content}}}); err != nil {
		t.Fatal(err)
	}

	actual, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(actual) != string(content) {
		t.Fatalf("content = %q, want %q", actual, content)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o644 {
		t.Fatalf("mode = %o, want 644", info.Mode().Perm())
	}
	temporary, err := filepath.Glob(filepath.Join(dir, ".reset-*"))
	if err != nil {
		t.Fatal(err)
	}
	if len(temporary) != 0 {
		t.Fatalf("temporary files remain: %v", temporary)
	}
}
