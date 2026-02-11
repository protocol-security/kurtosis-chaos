package e2e

import (
	"context"
	"testing"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/protocol-security/kurtosis-chaos/logging"
)

const defaultTimeout = 10 * time.Minute

// E2EContext wraps a test context with timeout, cancellation, and structured logging.
type E2EContext struct {
	ctx context.Context
}

// Ctx returns the context with timeout and logger attached.
func (ec *E2EContext) Ctx() context.Context { return ec.ctx }

// ContextOption configures an [E2EContext].
type ContextOption func(*contextOptions)

type contextOptions struct {
	timeout  time.Duration
	logLevel logrus.Level
}

// WithTimeout overrides the default 10-minute test timeout.
func WithTimeout(d time.Duration) ContextOption {
	return func(o *contextOptions) { o.timeout = d }
}

// WithLogLevel overrides the default debug log level.
func WithLogLevel(lvl logrus.Level) ContextOption {
	return func(o *contextOptions) { o.logLevel = lvl }
}

// NewE2EContext creates an [E2EContext] with a deadline, cancellation registered via
// t.Cleanup, and a debug-level structured logger.
func NewE2EContext(t *testing.T, opts ...ContextOption) *E2EContext {
	t.Helper()
	o := contextOptions{timeout: defaultTimeout, logLevel: logrus.DebugLevel}
	for _, opt := range opts {
		opt(&o)
	}

	ctx, cancel := context.WithTimeout(context.Background(), o.timeout)
	t.Cleanup(cancel)

	logger, err := logging.CreateNewLogger(logging.WithLogLevel(o.logLevel))
	if err != nil {
		t.Fatalf("e2e: creating logger: %v", err)
	}
	ctx = logging.WithLogger(ctx, logger.WithField("test", t.Name()))

	return &E2EContext{ctx: ctx}
}
