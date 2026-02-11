package value

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestNewDuration(t *testing.T) {
	tests := []struct {
		name   string
		input  time.Duration
		expect time.Duration
	}{
		{"positive", 5 * time.Second, 5 * time.Second},
		{"zero", 0, 0},
		{"milliseconds", 500 * time.Millisecond, 500 * time.Millisecond},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d := NewDuration(tt.input)
			require.Equal(t, durationModeStatic, d.mode)
			require.Equal(t, tt.expect, d.Sample())
		})
	}
}

func TestNewDurationRange(t *testing.T) {
	tests := []struct {
		name      string
		min, max  time.Duration
		expectErr bool
	}{
		{"valid range", 1 * time.Second, 10 * time.Second, false},
		{"equal bounds", 5 * time.Second, 5 * time.Second, false},
		{"min > max", 10 * time.Second, 1 * time.Second, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			d, err := NewDurationRange(tt.min, tt.max)
			if tt.expectErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, durationModeRange, d.mode)

			for i := 0; i < 10; i++ {
				got := d.Sample()
				require.GreaterOrEqual(t, got, tt.min)
				require.LessOrEqual(t, got, tt.max)
			}
		})
	}
}

func TestDurationZeroValue(t *testing.T) {
	var d Duration
	require.Equal(t, time.Duration(0), d.Sample())
}

func TestDurationMarshal(t *testing.T) {
	t.Run("static", func(t *testing.T) {
		d := NewDuration(5 * time.Second)
		data, err := json.Marshal(d)
		require.NoError(t, err)
		require.JSONEq(t, `{"value":"5s"}`, string(data))
	})
	t.Run("range", func(t *testing.T) {
		d, err := NewDurationRange(1*time.Second, 10*time.Second)
		require.NoError(t, err)
		data, err := json.Marshal(d)
		require.NoError(t, err)
		require.JSONEq(t, `{"min":"1s","max":"10s"}`, string(data))
	})
}

func TestDurationUnmarshal(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		expectMode durationMode
		expectVal  time.Duration
		isRange    bool
		min, max   time.Duration
	}{
		{"bare", `"5s"`, durationModeStatic, 5 * time.Second, false, 0, 0},
		{"explicit value", `{"value": "5s"}`, durationModeStatic, 5 * time.Second, false, 0, 0},
		{"range", `{"min": "1s", "max": "10s"}`, durationModeRange, 0, true, 1 * time.Second, 10 * time.Second},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var d Duration
			require.NoError(t, json.Unmarshal([]byte(tt.input), &d))
			require.Equal(t, tt.expectMode, d.mode)

			if tt.isRange {
				for i := 0; i < 10; i++ {
					got := d.Sample()
					require.GreaterOrEqual(t, got, tt.min)
					require.LessOrEqual(t, got, tt.max)
				}
			} else {
				require.Equal(t, tt.expectVal, d.Sample())
			}
		})
	}
}

func TestDurationUnmarshalErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"empty object", `{}`},
		{"invalid duration", `{"value": "not-a-duration"}`},
		{"min > max", `{"min": "10s", "max": "1s"}`},
		{"only min", `{"min": "1s"}`},
		{"only max", `{"max": "10s"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var d Duration
			require.Error(t, json.Unmarshal([]byte(tt.input), &d))
		})
	}
}

func TestDurationRoundTrip(t *testing.T) {
	original := NewDuration(30 * time.Second)

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var restored Duration
	require.NoError(t, json.Unmarshal(data, &restored))

	require.Equal(t, original.Sample(), restored.Sample())
}
