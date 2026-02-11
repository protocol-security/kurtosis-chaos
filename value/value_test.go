package value

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewValue(t *testing.T) {
	tests := []struct {
		name   string
		input  int
		expect int
	}{
		{"positive", 42, 42},
		{"negative", -10, -10},
		{"zero", 0, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v := NewValue(tt.input)
			require.Equal(t, valueModeStatic, v.mode)
			require.Equal(t, tt.expect, v.Sample())
		})
	}
}

func TestNewValueRange(t *testing.T) {
	tests := []struct {
		name      string
		min, max  int
		expectErr bool
	}{
		{"valid range", 10, 100, false},
		{"equal bounds", 50, 50, false},
		{"min > max", 100, 10, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			v, err := NewValueRange(tt.min, tt.max)
			if tt.expectErr {
				require.Error(t, err)
				return
			}
			require.NoError(t, err)
			require.Equal(t, valueModeRange, v.mode)

			for i := 0; i < 10; i++ {
				got := v.Sample()
				require.GreaterOrEqual(t, got, tt.min)
				require.LessOrEqual(t, got, tt.max)
			}
		})
	}
}

func TestValueZeroValue(t *testing.T) {
	var v Value[int]
	require.Equal(t, 0, v.Sample())
}

func TestValueDifferentTypes(t *testing.T) {
	t.Run("int32", func(t *testing.T) {
		v := NewValue[int32](100)
		require.Equal(t, valueModeStatic, v.mode)
		require.Equal(t, int32(100), v.Sample())
	})
	t.Run("uint64", func(t *testing.T) {
		v := NewValue[uint64](1000)
		require.Equal(t, valueModeStatic, v.mode)
		require.Equal(t, uint64(1000), v.Sample())
	})
	t.Run("int8", func(t *testing.T) {
		v := NewValue[int8](-50)
		require.Equal(t, valueModeStatic, v.mode)
		require.Equal(t, int8(-50), v.Sample())
	})
}

func TestValueMarshal(t *testing.T) {
	t.Run("static", func(t *testing.T) {
		v := NewValue(42)
		data, err := json.Marshal(v)
		require.NoError(t, err)
		require.JSONEq(t, `{"value":42}`, string(data))
	})
	t.Run("range", func(t *testing.T) {
		v, err := NewValueRange(10, 100)
		require.NoError(t, err)
		data, err := json.Marshal(v)
		require.NoError(t, err)
		require.JSONEq(t, `{"min":10,"max":100}`, string(data))
	})
}

func TestValueUnmarshal(t *testing.T) {
	tests := []struct {
		name       string
		input      string
		expectMode valueMode
		expectVal  int
		isRange    bool
		min, max   int
	}{
		{"bare", `42`, valueModeStatic, 42, false, 0, 0},
		{"explicit value", `{"value": 42}`, valueModeStatic, 42, false, 0, 0},
		{"range", `{"min": 10, "max": 100}`, valueModeRange, 0, true, 10, 100},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var v Value[int]
			require.NoError(t, json.Unmarshal([]byte(tt.input), &v))
			require.Equal(t, tt.expectMode, v.mode)

			if tt.isRange {
				for i := 0; i < 10; i++ {
					got := v.Sample()
					require.GreaterOrEqual(t, got, tt.min)
					require.LessOrEqual(t, got, tt.max)
				}
			} else {
				require.Equal(t, tt.expectVal, v.Sample())
			}
		})
	}
}

func TestValueUnmarshalErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"empty object", `{}`},
		{"min > max", `{"min": 100, "max": 10}`},
		{"only min", `{"min": 10}`},
		{"only max", `{"max": 100}`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var v Value[int]
			require.Error(t, json.Unmarshal([]byte(tt.input), &v))
		})
	}
}

func TestNewRange(t *testing.T) {
	tests := []struct {
		name      string
		min, max  int
		expectErr error
	}{
		{"valid", 1, 10, nil},
		{"equal", 5, 5, nil},
		{"invalid", 10, 1, ErrRangeMinGreaterMax},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, err := NewRange(tt.min, tt.max)
			if tt.expectErr != nil {
				require.ErrorIs(t, err, tt.expectErr)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.min, r.Min())
			require.Equal(t, tt.max, r.Max())
		})
	}
}

func TestValueRoundTrip(t *testing.T) {
	original := NewValue(999)

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var restored Value[int]
	require.NoError(t, json.Unmarshal(data, &restored))

	require.Equal(t, original.Sample(), restored.Sample())
}
