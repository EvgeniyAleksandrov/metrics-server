package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

// FileObserver последовательно добавляет события аудита в файл в формате JSON Lines.
type FileObserver struct {
	path string
	mu   sync.Mutex
}

func NewFileObserver(path string) *FileObserver {
	return &FileObserver{path: path}
}

// Notify сериализует и добавляет событие в файл; мьютекс защищает запись от конкурентных вызовов.
func (o *FileObserver) Notify(_ context.Context, event Event) error {
	o.mu.Lock()
	defer o.mu.Unlock()

	file, err := os.OpenFile(o.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0644)
	if err != nil {
		return fmt.Errorf("open audit file: %w", err)
	}

	if err := json.NewEncoder(file).Encode(event); err != nil {
		_ = file.Close()
		return fmt.Errorf("encode audit event: %w", err)
	}

	if err := file.Close(); err != nil {
		return fmt.Errorf("close audit file: %w", err)
	}

	return nil
}
