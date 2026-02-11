package value

import (
	"encoding/json"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewPercent(t *testing.T) {
	tests := []struct {
		name      string
		input     uint
		expect    uint
		expectErr bool
	}{
		{"zero", 0, 0, false},
		{"mid", 50, 50, false},
		{"max", 100, 100, false},
		{"out of range", 101, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := NewPercent(tt.input)
			if tt.expectErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, percentModeStatic, p.mode)
			require.Equal(t, tt.expect, p.Sample())
		})
	}
}

func TestNewPercentRange(t *testing.T) {
	tests := []struct {
		name      string
		min, max  uint
		expectErr bool
	}{
		{"valid range", 10, 90, false},
		{"equal bounds", 50, 50, false},
		{"full range", 0, 100, false},
		{"min > max", 90, 10, true},
		{"min > 100", 101, 101, true},
		{"max > 100", 50, 101, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p, err := NewPercentRange(tt.min, tt.max)
			if tt.expectErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, percentModeRange, p.mode)

			for i := 0; i < 10; i++ {
				got := p.Sample()
				require.GreaterOrEqual(t, got, tt.min)
				require.LessOrEqual(t, got, tt.max)
			}
		})
	}
}

func TestPercentZeroValue(t *testing.T) {
	var p Percent
	require.Equal(t, uint(0), p.Sample())
}

func TestPercentHelpers(t *testing.T) {
	p, err := NewPercent(50)
	require.NoError(t, err)

	require.Equal(t, "50%", p.String())
	require.Equal(t, "0.500000", p.Probability())
	require.Equal(t, "50", p.Base())
	require.Equal(t, 50, p.Int())
}

func TestPercentHelpersOnRange(t *testing.T) {
	p, err := NewPercentRange(50, 60)
	require.NoError(t, err)

	for i := 0; i < 10; i++ {
		// String()
		s := p.String()
		require.True(t, strings.HasSuffix(s, "%"))
		numStr := strings.TrimSuffix(s, "%")
		val, err := strconv.Atoi(numStr)
		require.NoError(t, err)
		require.GreaterOrEqual(t, val, 50)
		require.LessOrEqual(t, val, 60)

		// Probability()
		prob := p.Probability()
		probVal, err := strconv.ParseFloat(prob, 64)
		require.NoError(t, err)
		require.GreaterOrEqual(t, probVal, 0.50)
		require.LessOrEqual(t, probVal, 0.60)
	}
}

func TestPercentMarshal(t *testing.T) {
	t.Run("static", func(t *testing.T) {
		p, err := NewPercent(50)
		require.NoError(t, err)
		data, err := json.Marshal(p)
		require.NoError(t, err)
		require.JSONEq(t, `{"value":50}`, string(data))
	})
	t.Run("range", func(t *testing.T) {
		p, err := NewPercentRange(10, 90)
		require.NoError(t, err)
		data, err := json.Marshal(p)
		require.NoError(t, err)
		require.JSONEq(t, `{"min":10,"max":90}`, string(data))
	})
}

func TestPercentUnmarshal(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		expectMode percentMode
		expectVal  uint
		isRange    bool
		min, max   uint
	}{
		{"bare", `50`, percentModeStatic, 50, false, 0, 0},
		{"explicit value", `{"value": 50}`, percentModeStatic, 50, false, 0, 0},
		{"range", `{"min": 10, "max": 90}`, percentModeRange, 0, true, 10, 90},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p Percent
			require.NoError(t, json.Unmarshal([]byte(tt.input), &p))
			require.Equal(t, tt.expectMode, p.mode)

			if tt.isRange {
				for i := 0; i < 10; i++ {
					got := p.Sample()
					require.GreaterOrEqual(t, got, tt.min)
					require.LessOrEqual(t, got, tt.max)
				}
			} else {
				require.Equal(t, tt.expectVal, p.Sample())
			}
		})
	}
}

func TestPercentUnmarshalErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"empty object", `{}`},
		{"bare > 100", `101`},
		{"value > 100", `{"value": 101}`},
		{"min > max", `{"min": 90, "max": 10}`},
		{"min > 100", `{"min": 101, "max": 101}`},
		{"only min", `{"min": 10}`},
		{"only max", `{"max": 90}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var p Percent
			require.Error(t, json.Unmarshal([]byte(tt.input), &p))
		})
	}
}

func TestPercentRoundTrip(t *testing.T) {
	original, err := NewPercent(75)
	require.NoError(t, err)

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var restored Percent
	require.NoError(t, json.Unmarshal(data, &restored))

	require.Equal(t, original.Sample(), restored.Sample())
}
