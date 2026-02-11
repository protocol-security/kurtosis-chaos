package fake

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/protocol-security/kurtosis-chaos/health"
	"github.com/protocol-security/kurtosis-chaos/registry"
	"github.com/protocol-security/kurtosis-chaos/runtime"
)

const (
	MetricName        = "fake"
	metricDescription = "fake metric for testing"

	defaultDeadline      = 500 * time.Millisecond
	defaultRetryInterval = 100 * time.Millisecond
)

// CheckBehavior defines how the fake metric behaves during checks.
type CheckBehavior int

const (
	// AlwaysPass makes the metric always return (true, value, nil).
	AlwaysPass CheckBehavior = iota
	// AlwaysFail makes the metric always return (false, value, nil).
	AlwaysFail
	// AlwaysError makes the metric always return (false, nil, error).
	AlwaysError
	// PassAfterN makes the metric fail N-1 times, then pass on the Nth attempt.
	PassAfterN
)

// Config defines the configuration for the fake metric.
type Config struct {
	Deadline      *time.Duration `json:"deadline,omitempty"`
	RetryInterval *time.Duration `json:"retry-interval,omitempty"`
	Behavior      CheckBehavior  `json:"behavior"`
	PassAfter     int            `json:"pass-after"`
	ReturnValue   any            `json:"return-value,omitempty"`
	ReturnError   error          `json:"-"` // not serializable, for programmatic use
}

// ConfigOption configures a fake metric Config.
type ConfigOption func(*Config)

func defaultConfig() Config {
	return Config{
		Behavior:  AlwaysPass,
		PassAfter: 1,
	}
}

// WithDeadline sets the metric deadline.
func WithDeadline(d time.Duration) ConfigOption {
	return func(c *Config) { c.Deadline = &d }
}

// WithRetryInterval sets the retry interval.
func WithRetryInterval(d time.Duration) ConfigOption {
	return func(c *Config) { c.RetryInterval = &d }
}

// WithBehavior sets the check behavior.
func WithBehavior(behavior CheckBehavior) ConfigOption {
	return func(c *Config) { c.Behavior = behavior }
}

// WithPassAfter configures PassAfterN behavior to pass on the Nth attempt.
func WithPassAfter(n int) ConfigOption {
	return func(c *Config) { c.PassAfter = n }
}

// WithReturnValue sets the value returned from Check().
func WithReturnValue(v any) ConfigOption {
	return func(c *Config) { c.ReturnValue = v }
}

// WithError sets the error returned for AlwaysError behavior.
func WithError(err error) ConfigOption {
	return func(c *Config) { c.ReturnError = err }
}

type checker struct {
	config       Config
	attemptCount atomic.Int32
}

func (c *checker) Run(_ context.Context, _ runtime.Reader) (bool, any, error) {
	switch c.config.Behavior {
	case AlwaysPass:
		return true, c.config.ReturnValue, nil

	case AlwaysFail:
		return false, c.config.ReturnValue, nil

	case AlwaysError:
		return false, nil, c.config.ReturnError

	case PassAfterN:
		attempt := c.attemptCount.Add(1)
		if int(attempt) >= c.config.PassAfter {
			return true, c.config.ReturnValue, nil
		}
		return false, c.config.ReturnValue, nil

	default:
		return true, c.config.ReturnValue, nil
	}
}

// NewMetric creates a fake Metric with the given name and options.
func NewMetric(name string, opts ...ConfigOption) health.Metric {
	cfg := defaultConfig()
	for _, opt := range opts {
		opt(&cfg)
	}

	deadline := defaultDeadline
	if cfg.Deadline != nil {
		deadline = *cfg.Deadline
	}

	retryInterval := defaultRetryInterval
	if cfg.RetryInterval != nil {
		retryInterval = *cfg.RetryInterval
	}

	c := &checker{config: cfg, attemptCount: atomic.Int32{}}
	return health.NewMetric(c.Run,
		health.MetricSpec{
			Name:          name,
			Description:   metricDescription,
			Deadline:      deadline,
			RetryInterval: retryInterval,
		})
}

// NewPassingMetric creates a metric that always passes.
func NewPassingMetric(name string) health.Metric {
	return NewMetric(name, WithBehavior(AlwaysPass))
}

// NewFailingMetric creates a metric that always fails.
func NewFailingMetric(name string) health.Metric {
	return NewMetric(name, WithBehavior(AlwaysFail))
}

// NewErrorMetric creates a metric that always returns the given error.
func NewErrorMetric(name string, err error) health.Metric {
	return NewMetric(name, WithBehavior(AlwaysError), WithError(err))
}

// NewRetryMetric creates a metric that passes after the given number of attempts.
func NewRetryMetric(name string, passAfter int) health.Metric {
	return NewMetric(name, WithBehavior(PassAfterN), WithPassAfter(passAfter))
}

// newMetricFromConfig creates a fake metric from registry config.
func newMetricFromConfig(cfg Config) (health.Metric, error) {
	deadline := defaultDeadline
	if cfg.Deadline != nil {
		deadline = *cfg.Deadline
	}

	retryInterval := defaultRetryInterval
	if cfg.RetryInterval != nil {
		retryInterval = *cfg.RetryInterval
	}

	c := &checker{config: cfg}
	return health.NewMetric(c.Run,
		health.MetricSpec{
			Name:          MetricName,
			Description:   metricDescription,
			Deadline:      deadline,
			RetryInterval: retryInterval,
		}), nil
}

func init() {
	health.MustRegister(
		registry.Info{
			Name:        MetricName,
			Description: metricDescription,
			Tags:        []string{health.PreInjectionTag, health.PostInjectionTag},
		},
		defaultConfig,
		newMetricFromConfig,
	)
}
