package e2e

import (
	"context"
	"testing"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/protocol-security/kurtosis-chaos/logging"
)

const defaultTimeout = 10 * time.Minute

// Option configures [NewTestContext] and [NewTestEnvironment].
type Option func(*options)

type options struct {
	// Context options (used by both NewTestContext and NewTestEnvironment).
	timeout  time.Duration
	logLevel logrus.Level

	// Environment-only options (ignored by NewTestContext).
	startPackage bool
	pollInterval time.Duration
}

// WithTimeout overrides the default 10-minute test timeout.
func WithTimeout(d time.Duration) Option {
	return func(o *options) { o.timeout = d }
}

// WithLogLevel overrides the default debug log level.
func WithLogLevel(lvl logrus.Level) Option {
	return func(o *options) { o.logLevel = lvl }
}

// NewTestContext creates a context with a deadline and structured logger
// attached. The deadline cancel is registered via t.Cleanup.
func NewTestContext(t *testing.T, opts ...Option) context.Context {
	t.Helper()

	o := options{timeout: defaultTimeout, logLevel: logrus.DebugLevel}
	for _, opt := range opts {
		opt(&o)
	}

	ctx, cancel := context.WithTimeout(context.Background(), o.timeout)
	t.Cleanup(cancel)

	logger, err := logging.CreateNewLogger(logging.WithLogLevel(o.logLevel))
	if err != nil {
		t.Fatalf("e2e: creating logger: %v", err)
	}
	return logging.WithLogger(ctx, logger.WithField("test", t.Name()))
}
