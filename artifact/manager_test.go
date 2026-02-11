package artifact_test

import (
	"context"
	"errors"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/protocol-security/kurtosis-chaos/artifact"
	"github.com/protocol-security/kurtosis-chaos/internal/store"
	"github.com/protocol-security/kurtosis-chaos/runtime"
)

// fakeCollector is a configurable test double for artifact.Collector.
type fakeCollector struct {
	// startErr is returned immediately from the run function without blocking.
	startErr error
	// blockErr is returned when the run function unblocks (context cancel or delay expiry).
	blockErr error
	// delay controls how long the run function blocks before returning. If zero and
	// blockUntilCtx is false, it returns immediately.
	delay time.Duration
	// blockUntilCtx makes the run function block until the context is cancelled.
	blockUntilCtx bool
	// ignoreCancellation makes the run function use time.Sleep, ignoring context cancellation.
	ignoreCancellation bool

	mu      sync.Mutex
	started bool
	cancel  context.CancelFunc
	done    chan struct{}
	err     error
}

func (f *fakeCollector) Start(ctx context.Context, _ runtime.Reader, _ artifact.WriterFactory) error {
	f.mu.Lock()
	f.started = true
	f.mu.Unlock()

	ctx, f.cancel = context.WithCancel(ctx)
	f.done = make(chan struct{})
	go func() {
		defer close(f.done)
		f.err = f.run(ctx)
	}()
	return nil
}

func (f *fakeCollector) run(ctx context.Context) error {
	if f.startErr != nil {
		return f.startErr
	}
	if f.blockUntilCtx {
		<-ctx.Done()
		return f.blockErr
	}
	if f.ignoreCancellation && f.delay > 0 {
		time.Sleep(f.delay)
		return f.blockErr
	}
	if f.delay > 0 {
		select {
		case <-time.After(f.delay):
		case <-ctx.Done():
			return f.blockErr
		}
	}
	return f.blockErr
}

func (f *fakeCollector) Stop(ctx context.Context) error {
	f.cancel()
	select {
	case <-f.done:
		return f.err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (f *fakeCollector) wasStarted() bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.started
}

func newTestManager(t *testing.T, collectors map[string]artifact.Collector) *artifact.Manager {
	t.Helper()
	s, err := store.NewDiskStore(filepath.Join(t.TempDir(), "store"))
	require.NoError(t, err)
	t.Cleanup(func() { s.Close() }) //nolint:errcheck // test cleanup
	return artifact.NewManager(s, collectors)
}

// --- StartCollectors tests ---

func TestStartCollectors_Empty(t *testing.T) {
	mgr := newTestManager(t, nil)
	require.NoError(t, mgr.StartCollectors(context.Background(), nil))
}

func TestStartCollectors_AllStarted(t *testing.T) {
	a := &fakeCollector{}
	b := &fakeCollector{}
	mgr := newTestManager(t, map[string]artifact.Collector{"a": a, "b": b})

	require.NoError(t, mgr.StartCollectors(context.Background(), nil))

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	require.NoError(t, mgr.StopCollectors(ctx))

	assert.True(t, a.wasStarted())
	assert.True(t, b.wasStarted())
}

func TestStartCollectors_StartError(t *testing.T) {
	fc := &fakeCollector{startErr: errors.New("start boom")}
	mgr := newTestManager(t, map[string]artifact.Collector{"s": fc})

	require.NoError(t, mgr.StartCollectors(context.Background(), nil))

	err := mgr.StopCollectors(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "start boom")
}

// --- StopCollectors tests ---

func TestStopCollectors_Empty(t *testing.T) {
	mgr := newTestManager(t, nil)
	require.NoError(t, mgr.StopCollectors(context.Background()))
}

func TestStopCollectors_CancelDrainsQuickly(t *testing.T) {
	fc := &fakeCollector{blockUntilCtx: true}
	mgr := newTestManager(t, map[string]artifact.Collector{"fc": fc})

	require.NoError(t, mgr.StartCollectors(context.Background(), nil))

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	start := time.Now()
	require.NoError(t, mgr.StopCollectors(ctx))
	elapsed := time.Since(start)

	assert.Less(t, elapsed, 200*time.Millisecond,
		"should drain quickly after cancel, took %v", elapsed)
}

func TestStopCollectors_ErrorsPropagated(t *testing.T) {
	fc := &fakeCollector{blockErr: errors.New("drain failed")}
	mgr := newTestManager(t, map[string]artifact.Collector{"r": fc})

	require.NoError(t, mgr.StartCollectors(context.Background(), nil))

	err := mgr.StopCollectors(context.Background())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "drain failed")
}

func TestStopCollectors_Concurrent(t *testing.T) {
	delay := 50 * time.Millisecond
	collectors := map[string]artifact.Collector{
		"a": &fakeCollector{delay: delay, blockUntilCtx: true},
		"b": &fakeCollector{delay: delay, blockUntilCtx: true},
		"c": &fakeCollector{delay: delay, blockUntilCtx: true},
	}
	mgr := newTestManager(t, collectors)

	require.NoError(t, mgr.StartCollectors(context.Background(), nil))

	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()

	start := time.Now()
	require.NoError(t, mgr.StopCollectors(ctx))
	elapsed := time.Since(start)

	assert.Less(t, elapsed, 120*time.Millisecond,
		"expected concurrent stop, took %v", elapsed)
}

func TestStopCollectors_DeadlineExceeded(t *testing.T) {
	// Collector ignores cancellation and blocks forever — only the deadline stops it.
	stuck := &fakeCollector{delay: 10 * time.Second, ignoreCancellation: true}
	mgr := newTestManager(t, map[string]artifact.Collector{"stuck": stuck})

	require.NoError(t, mgr.StartCollectors(context.Background(), nil))

	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()

	start := time.Now()
	err := mgr.StopCollectors(ctx)
	elapsed := time.Since(start)

	require.ErrorIs(t, err, context.DeadlineExceeded)
	assert.Less(t, elapsed, 200*time.Millisecond,
		"should return on deadline, took %v", elapsed)
}
