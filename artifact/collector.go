package artifact

import (
	"context"

	"github.com/protocol-security/kurtosis-chaos/runtime"
)

// Collector is the unified interface for artifact collection. Implementations follow a
// Start/Stop lifecycle: Start launches background work and returns immediately, Stop signals
// shutdown and blocks until the collector drains or the context expires.
type Collector interface {
	Start(ctx context.Context, rt runtime.Reader, wf WriterFactory) error
	Stop(ctx context.Context) error
}

// CollectFunc is a function that performs artifact collection. It is the functional equivalent
// of the Collector interface, intended for simple snapshot-style collectors.
type CollectFunc func(ctx context.Context, rt runtime.Reader, wf WriterFactory) error

// NewFuncCollector wraps a CollectFunc as a Collector. The function runs in a background
// goroutine when Start is called. Stop blocks until the function returns or the context
// expires.
func NewFuncCollector(fn CollectFunc) Collector {
	return &funcCollector{collectFn: fn}
}

type funcCollector struct {
	collectFn CollectFunc
	err       error
	done      chan struct{}
}

func (f *funcCollector) Start(ctx context.Context, rt runtime.Reader, wf WriterFactory) error {
	f.done = make(chan struct{})
	go func() {
		defer close(f.done)
		f.err = f.collectFn(ctx, rt, wf)
	}()
	return nil
}

func (f *funcCollector) Stop(ctx context.Context) error {
	select {
	case <-f.done:
		return f.err
	case <-ctx.Done():
		return ctx.Err()
	}
}
