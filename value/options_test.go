package value

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestNewOptions(t *testing.T) {
	tests := []struct {
		name      string
		input     []string
		expectLen int
		expectErr bool
	}{
		{"multiple", []string{"a", "b", "c"}, 3, false},
		{"single", []string{"only"}, 1, false},
		{"empty", []string{}, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			o, err := NewOptions(tt.input)
			if tt.expectErr {
				require.Error(t, err)
				require.ErrorIs(t, err, ErrOptionsEmpty)
				return
			}
			require.NoError(t, err)
			require.Equal(t, tt.expectLen, o.Len())
		})
	}
}

func TestOptionsSample(t *testing.T) {
	o, err := NewOptions([]int{1, 2, 3, 4, 5})
	require.NoError(t, err)

	seen := make(map[int]bool)
	for i := 0; i < 50; i++ {
		v := o.Sample()
		require.GreaterOrEqual(t, v, 1)
		require.LessOrEqual(t, v, 5)
		seen[v] = true
	}
	require.Len(t, seen, 5, "expected to see all values after many samples")
}

func TestOptionsZeroValue(t *testing.T) {
	var o Options[int]
	require.Zero(t, o.Sample())
}

func TestOptionsMarshal(t *testing.T) {
	o, err := NewOptions([]string{"a", "b", "c"})
	require.NoError(t, err)

	data, err := json.Marshal(o)
	require.NoError(t, err)
	require.JSONEq(t, `{"options":["a","b","c"]}`, string(data))
}

func TestOptionsUnmarshal(t *testing.T) {
	tests := []struct {
		name      string
		input     string
		expectLen int
	}{
		{"options array", `{"options": ["x", "y", "z"]}`, 3},
		{"explicit value", `{"value": "only-one"}`, 1},
		{"bare string", `"solo"`, 1},
		{"bare int", `99`, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var o Options[any]
			// Use any type since inputs vary
			if tt.name == "bare int" {
				var oi Options[int]
				require.NoError(t, json.Unmarshal([]byte(tt.input), &oi))
				require.Equal(t, tt.expectLen, oi.Len())
				return
			}
			var os Options[string]
			require.NoError(t, json.Unmarshal([]byte(tt.input), &os))
			require.Equal(t, tt.expectLen, os.Len())
			_ = o // silence unused
		})
	}
}

func TestOptionsUnmarshalErrors(t *testing.T) {
	tests := []struct {
		name  string
		input string
	}{
		{"empty object", `{}`},
		{"empty options array", `{"options": []}`},
		{"bare array", `["a", "b", "c"]`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var o Options[string]
			require.Error(t, json.Unmarshal([]byte(tt.input), &o))
		})
	}
}

func TestOptionsRoundTrip(t *testing.T) {
	original, err := NewOptions([]int{10, 20, 30})
	require.NoError(t, err)

	data, err := json.Marshal(original)
	require.NoError(t, err)

	var restored Options[int]
	require.NoError(t, json.Unmarshal(data, &restored))

	require.Equal(t, original.Len(), restored.Len())
}

func TestOptionsWithStructs(t *testing.T) {
	type item struct {
		Name  string `json:"name"`
		Count int    `json:"count"`
	}

	o, err := NewOptions([]item{
		{Name: "a", Count: 1},
		{Name: "b", Count: 2},
	})
	require.NoError(t, err)

	for i := 0; i < 10; i++ {
		require.Contains(t, []string{"a", "b"}, o.Sample().Name)
	}
}
