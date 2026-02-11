package health_test

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"

	"github.com/protocol-security/kurtosis-chaos/health"
	"github.com/protocol-security/kurtosis-chaos/health/fake"
	"github.com/protocol-security/kurtosis-chaos/logging"
	"github.com/protocol-security/kurtosis-chaos/runtime"
)

func testContext(t *testing.T) context.Context {
	t.Helper()
	logger, err := logging.CreateNewLogger(logging.WithLogLevel(logrus.ErrorLevel))
	require.NoError(t, err)
	return logging.WithLogger(context.Background(), logger.WithFields(logrus.Fields{}))
}

func TestMonitor_SingleMetricPassesImmediately(t *testing.T) {
	metric := fake.NewMetric("test-pass",
		fake.WithDeadline(100*time.Millisecond),
		fake.WithRetryInterval(10*time.Millisecond),
		fake.WithReturnValue("success"),
	)

	monitor := health.NewMonitor([]health.Metric{metric})
	report := monitor.Run(testContext(t), nil)

	require.True(t, report.Passed)
	require.Len(t, report.MetricResults, 1)

	r := report.MetricResults[0]
	require.Equal(t, 1, r.Attempts)
	require.True(t, r.Passed)
	require.Equal(t, "success", r.Value)
}

func TestMonitor_SingleMetricPassesAfterRetries(t *testing.T) {
	metric := fake.NewMetric("test-retry",
		fake.WithDeadline(500*time.Millisecond),
		fake.WithRetryInterval(10*time.Millisecond),
		fake.WithBehavior(fake.PassAfterN),
		fake.WithPassAfter(3),
	)

	monitor := health.NewMonitor([]health.Metric{metric})
	report := monitor.Run(testContext(t), nil)

	require.True(t, report.Passed)

	r := report.MetricResults[0]
	require.Equal(t, 3, r.Attempts)
	require.True(t, r.Passed)
}

func TestMonitor_SingleMetricTimesOut(t *testing.T) {
	metric := fake.NewMetric("test-timeout",
		fake.WithDeadline(50*time.Millisecond),
		fake.WithRetryInterval(10*time.Millisecond),
		fake.WithBehavior(fake.AlwaysFail),
	)

	monitor := health.NewMonitor([]health.Metric{metric})
	report := monitor.Run(testContext(t), nil)

	require.False(t, report.Passed)

	r := report.MetricResults[0]
	require.False(t, r.Passed)
	require.GreaterOrEqual(t, r.Attempts, 2)
}

func TestMonitor_SingleMetricCriticalError(t *testing.T) {
	expectedErr := errors.New("critical failure")

	metric := fake.NewMetric("test-error",
		fake.WithDeadline(100*time.Millisecond),
		fake.WithRetryInterval(10*time.Millisecond),
		fake.WithBehavior(fake.AlwaysError),
		fake.WithError(expectedErr),
	)

	monitor := health.NewMonitor([]health.Metric{metric})
	report := monitor.Run(testContext(t), nil)

	require.False(t, report.Passed)

	r := report.MetricResults[0]
	require.Equal(t, 1, r.Attempts)
	require.False(t, r.Passed)
	require.Len(t, r.Errors, 1)
	require.Equal(t, expectedErr, r.Errors[0])
}

func TestMonitor_MultipleMetricsAllPass(t *testing.T) {
	metrics := []health.Metric{
		fake.NewPassingMetric("metric-1"),
		fake.NewPassingMetric("metric-2"),
	}

	monitor := health.NewMonitor(metrics)
	report := monitor.Run(testContext(t), nil)

	require.True(t, report.Passed)
	require.Len(t, report.MetricResults, 2)
}

func TestMonitor_MultipleMetricsOneFails(t *testing.T) {
	metrics := []health.Metric{
		fake.NewPassingMetric("metric-pass"),
		fake.NewMetric("metric-fail",
			fake.WithDeadline(50*time.Millisecond),
			fake.WithRetryInterval(10*time.Millisecond),
			fake.WithBehavior(fake.AlwaysFail),
		),
	}

	monitor := health.NewMonitor(metrics)
	report := monitor.Run(testContext(t), nil)

	require.False(t, report.Passed)
}

func TestMonitor_ContextCancelled(t *testing.T) {
	ctx, cancel := context.WithCancel(testContext(t))

	metric := health.NewMetric(
		health.CheckFunc(func(_ context.Context, _ runtime.Reader) (bool, any, error) {
			cancel()
			time.Sleep(50 * time.Millisecond)
			return false, nil, nil
		}),
		health.MetricSpec{
			Name:          "test-cancel",
			Deadline:      5 * time.Second,
			RetryInterval: 100 * time.Millisecond,
		},
	)

	monitor := health.NewMonitor([]health.Metric{metric})
	report := monitor.Run(ctx, nil)

	r := report.MetricResults[0]
	require.False(t, r.Passed)
}

func TestMonitor_EmptyMetrics(t *testing.T) {
	monitor := health.NewMonitor([]health.Metric{})
	report := monitor.Run(testContext(t), nil)

	require.True(t, report.Passed)
	require.Empty(t, report.MetricResults)
	require.False(t, report.EndTime.Before(report.StartTime))
}

// statefulChecker demonstrates a CheckFunc that maintains state across calls.
type statefulChecker struct {
	callCount  int
	passAfter  int
	lastCalled time.Time
}

func (c *statefulChecker) Run(_ context.Context, _ runtime.Reader) (bool, any, error) {
	c.callCount++
	c.lastCalled = time.Now()
	return c.callCount >= c.passAfter, c.callCount, nil
}

func TestMonitor_StatefulChecker(t *testing.T) {
	checker := &statefulChecker{passAfter: 3}

	metric := health.NewMetric(
		checker.Run,
		health.MetricSpec{
			Name:          "stateful-check",
			Description:   "uses stateful checker",
			Deadline:      500 * time.Millisecond,
			RetryInterval: 10 * time.Millisecond,
		},
	)

	monitor := health.NewMonitor([]health.Metric{metric})
	report := monitor.Run(testContext(t), nil)

	require.True(t, report.Passed)

	r := report.MetricResults[0]
	require.Equal(t, 3, r.Attempts)
	require.Equal(t, 3, checker.callCount)
	require.False(t, checker.lastCalled.IsZero())
}

// --- Concurrency Tests ---

func TestMonitor_ConcurrentExecution(t *testing.T) {
	const numMetrics = 20

	metrics := make([]health.Metric, numMetrics)
	for i := 0; i < numMetrics; i++ {
		passAfter := (i % 3) + 1 // 1, 2, or 3 attempts
		metrics[i] = fake.NewMetric(
			fmt.Sprintf("metric-%d", i),
			fake.WithDeadline(500*time.Millisecond),
			fake.WithRetryInterval(10*time.Millisecond),
			fake.WithBehavior(fake.PassAfterN),
			fake.WithPassAfter(passAfter),
		)
	}

	monitor := health.NewMonitor(metrics)
	report := monitor.Run(testContext(t), nil)

	require.True(t, report.Passed)
	require.Len(t, report.MetricResults, numMetrics)

	for i, r := range report.MetricResults {
		require.True(t, r.Passed, "metric %d should pass", i)
	}
}

// --- Context Cancellation Tests ---

func TestMonitor_ContextCancelledBeforeStart(t *testing.T) {
	ctx, cancel := context.WithCancel(testContext(t))
	cancel()

	metric := fake.NewMetric("test",
		fake.WithDeadline(5*time.Second),
		fake.WithRetryInterval(100*time.Millisecond),
		fake.WithBehavior(fake.AlwaysFail),
	)

	monitor := health.NewMonitor([]health.Metric{metric})
	report := monitor.Run(ctx, nil)

	require.False(t, report.Passed)
	require.Len(t, report.MetricResults, 1)

	r := report.MetricResults[0]
	require.False(t, r.Passed)
}

func TestMonitor_ContextCancelledDuringRetry(t *testing.T) {
	ctx, cancel := context.WithCancel(testContext(t))
	callCount := 0

	metric := health.NewMetric(
		health.CheckFunc(func(_ context.Context, _ runtime.Reader) (bool, any, error) {
			callCount++
			if callCount >= 3 {
				cancel()
			}
			return false, callCount, nil
		}),
		health.MetricSpec{
			Name:          "cancel-during-retry",
			Deadline:      5 * time.Second,
			RetryInterval: 50 * time.Millisecond,
		},
	)

	monitor := health.NewMonitor([]health.Metric{metric})
	report := monitor.Run(ctx, nil)

	require.False(t, report.Passed)

	r := report.MetricResults[0]
	require.False(t, r.Passed)
	require.GreaterOrEqual(t, r.Attempts, 3)
}

func TestMonitor_ContextWithTimeout(t *testing.T) {
	ctx, cancel := context.WithTimeout(testContext(t), 50*time.Millisecond)
	defer cancel()

	metric := fake.NewMetric("long-deadline",
		fake.WithDeadline(5*time.Second),
		fake.WithRetryInterval(10*time.Millisecond),
		fake.WithBehavior(fake.AlwaysFail),
	)

	monitor := health.NewMonitor([]health.Metric{metric})
	report := monitor.Run(ctx, nil)

	require.False(t, report.Passed)

	r := report.MetricResults[0]
	require.False(t, r.Passed)
}

// --- Deadline Tests ---

func TestMonitor_DeadlineExceeded_VerifyAttempts(t *testing.T) {
	deadline := 100 * time.Millisecond
	retryInterval := 20 * time.Millisecond

	metric := fake.NewMetric("deadline-test",
		fake.WithDeadline(deadline),
		fake.WithRetryInterval(retryInterval),
		fake.WithBehavior(fake.AlwaysFail),
	)

	start := time.Now()
	monitor := health.NewMonitor([]health.Metric{metric})
	report := monitor.Run(testContext(t), nil)
	elapsed := time.Since(start)

	require.False(t, report.Passed)

	r := report.MetricResults[0]
	require.False(t, r.Passed)
	require.GreaterOrEqual(t, r.Attempts, 2, "should have multiple attempts")
	require.LessOrEqual(t, elapsed, deadline+50*time.Millisecond, "should not exceed deadline by much")
}

func TestMonitor_DeadlineExceeded_MultipleMetrics(t *testing.T) {
	metrics := []health.Metric{
		fake.NewMetric("fast-deadline",
			fake.WithDeadline(30*time.Millisecond),
			fake.WithRetryInterval(10*time.Millisecond),
			fake.WithBehavior(fake.AlwaysFail),
		),
		fake.NewMetric("slow-deadline",
			fake.WithDeadline(100*time.Millisecond),
			fake.WithRetryInterval(20*time.Millisecond),
			fake.WithBehavior(fake.AlwaysFail),
		),
		fake.NewPassingMetric("passing"),
	}

	monitor := health.NewMonitor(metrics)
	report := monitor.Run(testContext(t), nil)

	require.False(t, report.Passed)
	require.Len(t, report.MetricResults, 3)

	var fastResult, slowResult, passResult *health.MetricResult
	for i := range report.MetricResults {
		switch report.MetricResults[i].Name {
		case "fast-deadline":
			fastResult = &report.MetricResults[i]
		case "slow-deadline":
			slowResult = &report.MetricResults[i]
		case "passing":
			passResult = &report.MetricResults[i]
		}
	}

	require.NotNil(t, fastResult)
	require.NotNil(t, slowResult)
	require.NotNil(t, passResult)

	require.False(t, fastResult.Passed)
	require.False(t, slowResult.Passed)
	require.True(t, passResult.Passed)
}
