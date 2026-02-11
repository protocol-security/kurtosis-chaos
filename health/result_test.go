//nolint:errcheck // type assertions in JSON test are safe - panic = test failure
package health_test

import (
	"encoding/json"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/protocol-security/kurtosis-chaos/health"
)

func TestMetricResult_MarshalJSON(t *testing.T) {
	tests := []struct {
		name     string
		result   health.MetricResult
		validate func(t *testing.T, data map[string]any)
	}{
		{
			name: "errors serialize to string array",
			result: health.MetricResult{
				Name:      "test-metric",
				Attempts:  3,
				Passed:    false,
				StartTime: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				EndTime:   time.Date(2024, 1, 1, 0, 0, 1, 0, time.UTC),
				Errors: []error{
					errors.New("first error"),
					errors.New("second error"),
				},
			},
			validate: func(t *testing.T, data map[string]any) {
				errs, ok := data["errors"].([]any)
				require.True(t, ok, "errors should be an array")
				require.Len(t, errs, 2)
				require.Equal(t, "first error", errs[0])
				require.Equal(t, "second error", errs[1])
			},
		},
		{
			name: "all fields are present",
			result: health.MetricResult{
				Name:        "complete-metric",
				Description: "test description",
				StartTime:   time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				EndTime:     time.Date(2024, 1, 1, 0, 0, 5, 0, time.UTC),
				Attempts:    5,
				Passed:      true,
				Value:       "success",
			},
			validate: func(t *testing.T, data map[string]any) {
				require.Equal(t, "complete-metric", data["name"])
				require.Equal(t, "test description", data["description"])
				require.Equal(t, float64(5), data["attempts"]) //nolint:testifylint // int comparison
				require.Equal(t, true, data["passed"])
				require.Equal(t, "success", data["value"])
				require.Contains(t, data, "start-time")
				require.Contains(t, data, "end-time")
			},
		},
		{
			name: "omitempty works for value",
			result: health.MetricResult{
				Name:      "no-value",
				Attempts:  1,
				Passed:    true,
				StartTime: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				EndTime:   time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
			},
			validate: func(t *testing.T, data map[string]any) {
				_, hasValue := data["value"]
				require.False(t, hasValue, "value should be omitted when empty")
			},
		},
		{
			name: "omitempty works for errors",
			result: health.MetricResult{
				Name:      "no-errors",
				Attempts:  1,
				Passed:    true,
				StartTime: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				EndTime:   time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				Errors:    nil,
			},
			validate: func(t *testing.T, data map[string]any) {
				_, hasErrors := data["errors"]
				require.False(t, hasErrors, "errors should be omitted when nil")
			},
		},
		{
			name: "nil errors in slice are filtered",
			result: health.MetricResult{
				Name:      "mixed-errors",
				Attempts:  1,
				Passed:    false,
				StartTime: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				EndTime:   time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				Errors: []error{
					errors.New("real error"),
					nil,
					errors.New("another error"),
				},
			},
			validate: func(t *testing.T, data map[string]any) {
				errs, ok := data["errors"].([]any)
				require.True(t, ok, "errors should be an array")
				require.Len(t, errs, 2, "nil errors should be filtered out")
				require.Equal(t, "real error", errs[0])
				require.Equal(t, "another error", errs[1])
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := json.Marshal(tt.result)
			require.NoError(t, err)

			var decoded map[string]any
			err = json.Unmarshal(data, &decoded)
			require.NoError(t, err)

			tt.validate(t, decoded)
		})
	}
}

func TestMetricResult_UnmarshalJSON(t *testing.T) {
	tests := []struct {
		name     string
		result   health.MetricResult
		validate func(t *testing.T, got health.MetricResult)
	}{
		{
			name: "errors round-trip through JSON",
			result: health.MetricResult{
				Name:      "test-metric",
				Attempts:  3,
				Passed:    false,
				StartTime: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				EndTime:   time.Date(2024, 1, 1, 0, 0, 1, 0, time.UTC),
				Errors: []error{
					errors.New("first error"),
					errors.New("second error"),
				},
			},
			validate: func(t *testing.T, got health.MetricResult) {
				require.Len(t, got.Errors, 2)
				require.EqualError(t, got.Errors[0], "first error")
				require.EqualError(t, got.Errors[1], "second error")
			},
		},
		{
			name: "all fields round-trip",
			result: health.MetricResult{
				Name:        "complete-metric",
				Description: "test description",
				StartTime:   time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				EndTime:     time.Date(2024, 1, 1, 0, 0, 5, 0, time.UTC),
				Attempts:    5,
				Passed:      true,
				Value:       "success",
			},
			validate: func(t *testing.T, got health.MetricResult) {
				require.Equal(t, "complete-metric", got.Name)
				require.Equal(t, "test description", got.Description)
				require.Equal(t, 5, got.Attempts)
				require.True(t, got.Passed)
				require.Equal(t, "success", got.Value)
				require.Empty(t, got.Errors)
			},
		},
		{
			name: "no errors field produces nil slice",
			result: health.MetricResult{
				Name:      "no-errors",
				Attempts:  1,
				Passed:    true,
				StartTime: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				EndTime:   time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
			},
			validate: func(t *testing.T, got health.MetricResult) {
				require.Nil(t, got.Errors)
			},
		},
		{
			name: "nil errors filtered during marshal round-trip",
			result: health.MetricResult{
				Name:      "mixed-errors",
				Attempts:  1,
				Passed:    false,
				StartTime: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				EndTime:   time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				Errors: []error{
					errors.New("real error"),
					nil,
					errors.New("another error"),
				},
			},
			validate: func(t *testing.T, got health.MetricResult) {
				require.Len(t, got.Errors, 2)
				require.EqualError(t, got.Errors[0], "real error")
				require.EqualError(t, got.Errors[1], "another error")
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			data, err := json.Marshal(tt.result)
			require.NoError(t, err)

			var got health.MetricResult
			err = json.Unmarshal(data, &got)
			require.NoError(t, err)

			tt.validate(t, got)
		})
	}
}

func TestMonitorReport_MarshalJSON(t *testing.T) {
	report := health.MonitorReport{
		StartTime: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		EndTime:   time.Date(2024, 1, 1, 0, 0, 10, 0, time.UTC),
		Passed:    false,
		MetricResults: []health.MetricResult{
			{
				Name:      "metric-1",
				Attempts:  1,
				Passed:    true,
				Value:     "ok",
				StartTime: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				EndTime:   time.Date(2024, 1, 1, 0, 0, 1, 0, time.UTC),
			},
			{
				Name:      "metric-2",
				Attempts:  3,
				Passed:    false,
				StartTime: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				EndTime:   time.Date(2024, 1, 1, 0, 0, 5, 0, time.UTC),
			},
			{
				Name:      "metric-3",
				Attempts:  1,
				Passed:    false,
				Errors:    []error{errors.New("critical failure")},
				StartTime: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
				EndTime:   time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
			},
		},
	}

	data, err := json.Marshal(report)
	require.NoError(t, err)

	var decoded map[string]any
	err = json.Unmarshal(data, &decoded)
	require.NoError(t, err)

	require.Equal(t, false, decoded["passed"])
	require.Contains(t, decoded, "start-time")
	require.Contains(t, decoded, "end-time")

	results, ok := decoded["metric-results"].([]any)
	require.True(t, ok, "metric-results should be an array")
	require.Len(t, results, 3)

	// Verify nested MetricResults serialize correctly
	result1 := results[0].(map[string]any)
	require.Equal(t, "metric-1", result1["name"])
	require.Equal(t, true, result1["passed"])
	require.Equal(t, "ok", result1["value"])

	result2 := results[1].(map[string]any)
	require.Equal(t, "metric-2", result2["name"])
	require.Equal(t, false, result2["passed"])

	result3 := results[2].(map[string]any)
	require.Equal(t, "metric-3", result3["name"])
	errs, ok := result3["errors"].([]any)
	require.True(t, ok)
	require.Len(t, errs, 1)
	require.Equal(t, "critical failure", errs[0])
}

func TestMonitorReport_EmptyResults(t *testing.T) {
	report := health.MonitorReport{
		StartTime:     time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		EndTime:       time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		Passed:        true,
		MetricResults: nil,
	}

	data, err := json.Marshal(report)
	require.NoError(t, err)

	var decoded map[string]any
	err = json.Unmarshal(data, &decoded)
	require.NoError(t, err)

	_, hasResults := decoded["metric-results"]
	require.False(t, hasResults, "metric-results should be omitted when nil")
}
