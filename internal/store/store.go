package store

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
)

const (
	dirPermissions  = 0o755
	filePermissions = 0o644
)

var (
	// ErrEmptyName is returned when an empty or "." name is passed to a store operation.
	ErrEmptyName = errors.New("name is empty")
	// ErrWriterExists is returned when a writer is already open for the given name.
	ErrWriterExists = errors.New("writer already exists")
	// ErrStoreClosed is returned when an operation is attempted on a closed store.
	ErrStoreClosed = errors.New("store is closed")
	// ErrRootExists is returned by [NewDiskStore] when the root already exists and
	// [AllowExistingRoot] was not provided.
	ErrRootExists = errors.New("root directory already exists")
)

// Option configures a Store.
type Option func(*options)

type options struct {
	allowExisting bool
}

// AllowExistingRoot permits opening a store in a directory that already exists.
func AllowExistingRoot() Option {
	return func(o *options) { o.allowExisting = true }
}

// Store manages artifact writers within a sandboxed directory.
type Store interface {
	// Writer creates or reopens a writer at path. Calling [Store.Close] closes all active
	// writers.
	Writer(path string) (io.WriteCloser, error)

	// Store creates a child store scoped to a subdirectory. The path must be a single path
	// component. Closing a parent store closes all of its children.
	Store(path string) (Store, error)

	// Open returns a read-only handle for a completed artifact.
	Open(path string) (io.ReadCloser, error)

	// Close closes all active writers and child stores, then releases the root handle.
	Close() error
}

// diskStore is a filesystem-backed [Store]. File operations are scoped to root via [os.Root].
type diskStore struct {
	root     *os.Root
	mu       sync.Mutex
	writers  map[string]*trackedWriter
	children map[string]*diskStore
	closed   bool
}

func (s *diskStore) Store(path string) (Store, error) {
	clean := filepath.Clean(path)
	if clean == "" || clean == "." {
		return nil, ErrEmptyName
	}
	if filepath.Dir(clean) != "." {
		return nil, fmt.Errorf("nested subdirectories not supported: %s", path)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil, ErrStoreClosed
	}

	// Return existing child if already created.
	if child, exists := s.children[clean]; exists {
		if child.closed {
			// we never re-open stores, we don't want to have the case where multiple plugins
			// fight for the same directory.
			return nil, fmt.Errorf("%w: %s", ErrStoreClosed, clean)
		}
		return child, nil
	}

	if err := s.root.Mkdir(clean, dirPermissions); err != nil && !errors.Is(err, fs.ErrExist) {
		return nil, fmt.Errorf("create substore directory: %w", err)
	}

	// Open scoped root for child.
	childRoot, err := s.root.OpenRoot(clean)
	if err != nil {
		return nil, fmt.Errorf("open substore root: %w", err)
	}

	child := &diskStore{
		root:     childRoot,
		writers:  make(map[string]*trackedWriter),
		children: make(map[string]*diskStore),
	}
	s.children[clean] = child
	return child, nil
}

// NewDiskStore creates a Store that writes artifacts under root. By default, it fails if the
// root directory already exists. Use AllowExistingRoot() to permit opening an existing directory.
func NewDiskStore(root string, opts ...Option) (Store, error) {
	if root == "" || root == "." {
		return nil, ErrEmptyName
	}

	var cfg options
	for _, opt := range opts {
		opt(&cfg)
	}

	if _, err := os.Stat(root); err == nil {
		if !cfg.allowExisting {
			return nil, fmt.Errorf("%w: %s", ErrRootExists, root)
		}
	} else if !os.IsNotExist(err) {
		return nil, fmt.Errorf("stat root: %w", err)
	} else {
		if err := os.MkdirAll(root, dirPermissions); err != nil {
			return nil, fmt.Errorf("create store root: %w", err)
		}
	}

	r, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("open store root: %w", err)
	}
	return &diskStore{
		root:     r,
		writers:  make(map[string]*trackedWriter),
		children: make(map[string]*diskStore),
	}, nil
}

func (s *diskStore) Writer(path string) (io.WriteCloser, error) {
	p := filepath.Clean(path)
	if p == "" || p == "." {
		return nil, ErrEmptyName
	}
	if filepath.Dir(p) != "." {
		return nil, fmt.Errorf("subdirectories not supported: %s", path)
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil, ErrStoreClosed
	}

	if tw, exists := s.writers[p]; exists {
		if !tw.closed {
			return nil, fmt.Errorf("%w: %s", ErrWriterExists, p)
		}
		// Reopen a previously closed writer.
		file, err := s.root.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, filePermissions)
		if err != nil {
			return nil, fmt.Errorf("open file: %w", err)
		}
		tw.file = file
		tw.closed = false
		return tw, nil
	}

	file, err := s.root.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, filePermissions)
	if err != nil {
		return nil, fmt.Errorf("open file: %w", err)
	}

	w := &trackedWriter{store: s, file: file, name: p}
	s.writers[p] = w
	return w, nil
}

func (s *diskStore) Open(path string) (io.ReadCloser, error) {
	clean := filepath.Clean(path)
	if clean == "" || clean == "." {
		return nil, ErrEmptyName
	}
	return s.root.Open(clean)
}

func (s *diskStore) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closed = true

	var errs error
	for _, w := range s.writers {
		if err := w.Close(); err != nil {
			errs = errors.Join(errs, err)
		}
	}
	for _, child := range s.children {
		if err := child.Close(); err != nil {
			errs = errors.Join(errs, err)
		}
	}
	if err := s.root.Close(); err != nil {
		errs = errors.Join(errs, err)
	}
	return errs
}
