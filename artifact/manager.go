package artifact

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/protocol-security/kurtosis-chaos/internal/store"
	"github.com/protocol-security/kurtosis-chaos/runtime"
)

// WriterFactory creates an io.WriteCloser for the given artifact path.
type WriterFactory func(path string) (io.WriteCloser, error)

// Manager coordinates artifact collectors. Each collector receives a scoped substore named
// after its registry key.
type Manager struct {
	root       store.Store
	collectors map[string]Collector
	stores     map[string]store.Store

	initialized bool
}

// NewManager creates a Manager. The store must not be nil.
func NewManager(s store.Store, collectors map[string]Collector) *Manager {
	if collectors == nil {
		collectors = make(map[string]Collector)
	}
	return &Manager{
		root:       s,
		collectors: collectors,
	}
}

// Store returns the underlying artifact store for direct writes.
func (m *Manager) Store() store.Store {
	return m.root
}

func (m *Manager) initOnce() error {
	if m.initialized {
		return nil
	}

	m.stores = make(map[string]store.Store, len(m.collectors))
	for name := range m.collectors {
		sub, err := m.root.Store(name)
		if err != nil {
			return fmt.Errorf("create substore for collector %q: %w", name, err)
		}
		m.stores[name] = sub
	}

	m.initialized = true
	return nil
}

// StartCollectors launches all collectors. Returns immediately. Snapshots complete quickly;
// recorders block until Stop is called.
func (m *Manager) StartCollectors(ctx context.Context, rt runtime.Reader) error {
	if len(m.collectors) == 0 {
		return nil
	}
	if err := m.initOnce(); err != nil {
		return err
	}

	for name, c := range m.collectors {
		if err := c.Start(ctx, rt, m.stores[name].Writer); err != nil {
			return fmt.Errorf("start collector %q: %w", name, err)
		}
	}
	return nil
}

// StopCollectors stops all collectors concurrently. The ctx deadline acts as a hard stop
// for collectors that are slow to shut down.
func (m *Manager) StopCollectors(ctx context.Context) error {
	if len(m.collectors) == 0 {
		return nil
	}

	collected := make(chan error, len(m.collectors))
	for _, c := range m.collectors {
		go func(c Collector) {
			collected <- c.Stop(ctx)
		}(c)
	}

	var errs []error
	for range m.collectors {
		if err := <-collected; err != nil {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Close closes the underlying artifact store.
func (m *Manager) Close() error {
	return m.root.Close()
}
