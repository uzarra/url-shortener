package audit

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"sync"
)

var _ Observer = (*FileObserver)(nil)

// FileObserver appends audit events to a file, one JSON object per line.
// It is safe for concurrent use.
type FileObserver struct {
	mu   sync.Mutex
	file *os.File
}

// NewFileObserver opens the file at path for appending, creating it if needed.
// The caller must call Close when done.
func NewFileObserver(path string) (*FileObserver, error) {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return nil, fmt.Errorf("open audit file: %w", err)
	}
	return &FileObserver{file: f}, nil
}

// Notify appends e to the file.
func (o *FileObserver) Notify(ctx context.Context, e Event) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	data, err := json.Marshal(e)
	if err != nil {
		return fmt.Errorf("marshal audit event: %w", err)
	}
	data = append(data, '\n')

	o.mu.Lock()
	defer o.mu.Unlock()
	if _, err := o.file.Write(data); err != nil {
		return fmt.Errorf("write audit event: %w", err)
	}
	return nil
}

// Close closes the underlying file.
func (o *FileObserver) Close() error {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.file.Close()
}
