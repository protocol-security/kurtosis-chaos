package fake_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sirupsen/logrus"
	"github.com/stretchr/testify/require"

	"github.com/protocol-security/kurtosis-chaos/health/fake"
	"github.com/protocol-security/kurtosis-chaos/logging"
)

func testContext(t *testing.T) context.Context {
	t.Helper()
	logger, err := logging.CreateNewLogger(logging.WithLogLevel(logrus.ErrorLevel))
	require.NoError(t, err)
	return logging.WithLogger(context.Background(), logger.WithFields(logrus.Fields{}))
}

func TestMetric_AlwaysPass(t *testing.T) {
	t.Parallel()

	metric := fake.NewMetric("test-pass",
		fake.WithDeadline(100*time.Millisecond),
		fake.WithRetryInterval(10*time.Millisecond),
	)

	before := time.Now()
	result := metric.Check(testContext(t), nil)

	require.True(t, result.Passed)
	require.Equal(t, 1, result.Attempts)
	require.Empty(t, result.Errors)
	require.Equal(t, "test-pass", result.Name)
	require.False(t, result.StartTime.Before(before), "StartTime should be after test start")
	require.False(t, result.EndTime.Before(result.StartTime), "EndTime should be after StartTime")
}

func TestMetric_AlwaysFail(t *testing.T) {
	t.Parallel()

	metric := fake.NewMetric("test-fail",
		fake.WithDeadline(50*time.Millisecond),
		fake.WithRetryInterval(10*time.Millisecond),
		fake.WithBehavior(fake.AlwaysFail),
	)

	result := metric.Check(testContext(t), nil)
	require.False(t, result.Passed)
	require.GreaterOrEqual(t, result.Attempts, 2)
	require.Empty(t, result.Errors)
}

func TestMetric_AlwaysError(t *testing.T) {
	t.Parallel()

	testErr := errors.New("test error")
	metric := fake.NewMetric("test-error",
		fake.WithDeadline(100*time.Millisecond),
		fake.WithRetryInterval(10*time.Millisecond),
		fake.WithBehavior(fake.AlwaysError),
		fake.WithError(testErr),
	)

	result := metric.Check(testContext(t), nil)
	require.False(t, result.Passed)
	require.Equal(t, 1, result.Attempts)
	require.Len(t, result.Errors, 1)
	require.EqualError(t, result.Errors[0], "test error")
}

func TestMetric_PassAfterN(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		passAfter int
	}{
		{name: "pass on first attempt", passAfter: 1},
		{name: "pass on third attempt", passAfter: 3},
		{name: "pass on fifth attempt", passAfter: 5},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			metric := fake.NewMetric("test-retry",
				fake.WithDeadline(500*time.Millisecond),
				fake.WithRetryInterval(10*time.Millisecond),
				fake.WithBehavior(fake.PassAfterN),
				fake.WithPassAfter(tt.passAfter),
			)

			result := metric.Check(testContext(t), nil)
			require.True(t, result.Passed)
			require.Equal(t, tt.passAfter, result.Attempts)
		})
	}
}

func TestNewMetric_Defaults(t *testing.T) {
	t.Parallel()

	metric := fake.NewMetric("test-metric")

	result := metric.Check(testContext(t), nil)
	require.Equal(t, "test-metric", result.Name)
	require.Equal(t, "fake metric for testing", result.Description)
	require.True(t, result.Passed)
	require.Equal(t, 1, result.Attempts)
}

func TestNewMetric_WithOptions(t *testing.T) {
	t.Parallel()

	testValue := map[string]string{"key": "value"}

	metric := fake.NewMetric("test-metric",
		fake.WithDeadline(10*time.Second),
		fake.WithRetryInterval(500*time.Millisecond),
		fake.WithReturnValue(testValue),
		fake.WithBehavior(fake.AlwaysPass),
	)

	result := metric.Check(testContext(t), nil)
	require.True(t, result.Passed)
	require.Equal(t, testValue, result.Value)
	require.Equal(t, "test-metric", result.Name)
	require.Equal(t, "fake metric for testing", result.Description)
}
