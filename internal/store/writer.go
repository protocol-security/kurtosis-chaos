package store

import (
	"errors"
	"os"
	"sync"
)

// trackedWriter wraps an os.File with store deregistration on close.
type trackedWriter struct {
	store  *diskStore
	file   *os.File
	name   string
	closed bool
	mu     sync.Mutex
}

func (w *trackedWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return 0, os.ErrClosed
	}
	return w.file.Write(p)
}

func (w *trackedWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.closed {
		return nil
	}

	syncErr := w.file.Sync()
	closeErr := w.file.Close()
	w.closed = true
	return errors.Join(syncErr, closeErr)
}
