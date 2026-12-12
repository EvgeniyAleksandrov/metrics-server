package writer

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"

	"github.com/EvgeniyAleksandrov/metrics-server/pkg/generator/reset/planner"
)

// Writer применяет проверенный план изменений.
type Writer struct{}

// NewWriter создаёт компонент записи файлов.
func NewWriter() *Writer {
	return &Writer{}
}

// Write записывает изменённые файлы через временные файлы и rename.
func (w *Writer) Write(plan planner.Plan) error {
	for _, file := range plan.Files {
		current, err := os.ReadFile(file.Path)
		if err == nil && bytes.Equal(current, file.Content) {
			continue
		}
		if err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("read %s: %w", file.Path, err)
		}

		if err := writeFileAtomic(file.Path, file.Content); err != nil {
			return err
		}
	}

	return nil
}

func writeFileAtomic(path string, content []byte) error {
	mode := os.FileMode(0o644)
	info, err := os.Stat(path)
	if err == nil {
		mode = info.Mode().Perm()
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("stat %s: %w", path, err)
	}

	temporary, err := os.CreateTemp(filepath.Dir(path), ".reset-*")
	if err != nil {
		return fmt.Errorf("create temporary file for %s: %w", path, err)
	}
	temporaryPath := temporary.Name()
	defer func() {
		_ = os.Remove(temporaryPath)
	}()

	if err := temporary.Chmod(mode); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("set permissions for %s: %w", path, err)
	}
	if _, err := temporary.Write(content); err != nil {
		_ = temporary.Close()
		return fmt.Errorf("write %s: %w", path, err)
	}
	if err := temporary.Close(); err != nil {
		return fmt.Errorf("close %s: %w", path, err)
	}
	if err := os.Rename(temporaryPath, path); err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}

	return nil
}
