package value

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewRate(t *testing.T) {
	tests := []struct {
		name      string
		val       uint
		unit      RateUnit
		expectErr bool
	}{
		{"valid mbps", 100, Mbps, false},
		{"valid kbps", 50, Kbps, false},
		{"zero value", 0, Gbps, false},
		{"invalid unit", 100, "invalid", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := NewRate(tt.val, tt.unit)
			if tt.expectErr {
				require.Error(t, err)
				require.ErrorIs(t, err, ErrRateInvalidUnit)
				return
			}
			require.NoError(t, err)
			require.Equal(t, rateModeStatic, r.mode)
			require.Equal(t, tt.unit, r.Unit())
			require.Equal(t, tt.val, r.Sample())
		})
	}
}

func TestNewRateRange(t *testing.T) {
	tests := []struct {
		name      string
		min, max  uint
		unit      RateUnit
		expectErr bool
	}{
		{"valid range", 50, 200, Kbps, false},
		{"equal bounds", 100, 100, Mbps, false},
		{"min > max", 200, 50, Mbps, true},
		{"invalid unit", 50, 100, "invalid", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := NewRateRange(tt.min, tt.max, tt.unit)
			if tt.expectErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, rateModeRange, r.mode)
			require.Equal(t, tt.unit, r.Unit())

			for i := 0; i < 10; i++ {
				got := r.Sample()
				require.GreaterOrEqual(t, got, tt.min)
				require.LessOrEqual(t, got, tt.max)
			}
		})
	}
}

func TestRateAllUnits(t *testing.T) {
	units := []RateUnit{Bit, Kbit, Mbit, Gbit, Tbit, Kbps, Mbps, Gbps, Tbps}
	for _, unit := range units {
		t.Run(string(unit), func(t *testing.T) {
			r, err := NewRate(100, unit)
			require.NoError(t, err)
			require.Equal(t, unit, r.Unit())
		})
	}
}

func TestParseRate(t *testing.T) {
	tests := []struct {
		input     string
		val       uint
		unit      RateUnit
		expectErr bool
	}{
		{"100kbps", 100, Kbps, false},
		{"50mbps", 50, Mbps, false},
		{"1gbps", 1, Gbps, false},
		{"0kbit", 0, Kbit, false},
		{"999tbps", 999, Tbps, false},
		{"100 kbps", 100, Kbps, false},
		{"", 0, "", true},
		{"kbps", 0, "", true},
		{"100", 0, "", true},
		{"100xyz", 0, "", true},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			val, unit, err := ParseRate(tt.input)
			if tt.expectErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.val, val)
			require.Equal(t, tt.unit, unit)
		})
	}
}

func TestRateMarshal(t *testing.T) {
	t.Run("static", func(t *testing.T) {
		r, err := NewRate(100, Mbps)
		require.NoError(t, err)
		data, err := json.Marshal(r)
		require.NoError(t, err)
		require.JSONEq(t, `"100mbps"`, string(data))
	})
	t.Run("range", func(t *testing.T) {
		r, err := NewRateRange(50, 200, Kbps)
		require.NoError(t, err)
		data, err := json.Marshal(r)
		require.NoError(t, err)
		require.JSONEq(t, `{"min":"50kbps","max":"200kbps"}`, string(data))
	})
}

func TestRateUnmarshal(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		expectMode rateMode
		expectUnit RateUnit
		expectVal  uint
		isRange    bool
		min, max   uint
	}{
		{"bare string", `"100mbps"`, rateModeStatic, Mbps, 100, false, 0, 0},
		{"explicit value", `{"value": "100mbps"}`, rateModeStatic, Mbps, 100, false, 0, 0},
		{"range", `{"min": "50kbps", "max": "200kbps"}`, rateModeRange, Kbps, 0, true, 50, 200},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var r Rate
			require.NoError(t, json.Unmarshal([]byte(tt.input), &r))
			require.Equal(t, tt.expectMode, r.mode)
			require.Equal(t, tt.expectUnit, r.Unit())

			if tt.isRange {
				for i := 0; i < 10; i++ {
					got := r.Sample()
					require.GreaterOrEqual(t, got, tt.min)
					require.LessOrEqual(t, got, tt.max)
				}
			} else {
				require.Equal(t, tt.expectVal, r.Sample())
			}
		})
	}
}

func TestRateUnmarshalErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"empty object", `{}`},
		{"invalid unit", `{"value": "100invalid"}`},
		{"min > max", `{"min": "200mbps", "max": "50mbps"}`},
		{"only min", `{"min": "50mbps"}`},
		{"only max", `{"max": "200mbps"}`},
		{"mismatched units", `{"min": "50kbps", "max": "200mbps"}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var r Rate
			require.Error(t, json.Unmarshal([]byte(tt.input), &r))
		})
	}
}

func TestRateUnmarshalMismatchedUnits(t *testing.T) {
	var r Rate
	err := json.Unmarshal([]byte(`{"min": "50kbps", "max": "200mbps"}`), &r)
	require.ErrorIs(t, err, ErrRateMismatchedUnits)
}

func TestRateRoundTrip(t *testing.T) {
	original, err := NewRate(150, Gbps)
	require.NoError(t, err)

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var restored Rate
	require.NoError(t, json.Unmarshal(data, &restored))

	require.Equal(t, original.Sample(), restored.Sample())
	require.Equal(t, original.Unit(), restored.Unit())
}

func FuzzRateUnmarshalJSON(f *testing.F) {
	f.Add([]byte(`"100kbps"`))
	f.Add([]byte(`"50gbps"`))
	f.Add([]byte(`{"value": "100mbps"}`))
	f.Add([]byte(`{"min": "10kbps", "max": "100kbps"}`))
	f.Add([]byte(`{}`))
	f.Add([]byte(`"invalid"`))
	f.Add([]byte(`{"min": "50kbps", "max": "200mbps"}`))

	f.Fuzz(func(t *testing.T, data []byte) {
		var r Rate
		_ = json.Unmarshal(data, &r) //nolint:errcheck // fuzz test intentionally ignores errors
	})
}
