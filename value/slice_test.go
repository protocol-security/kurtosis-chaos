package value

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestRandomElement(t *testing.T) {
	t.Run("multiple elements", func(t *testing.T) {
		slice := []int{1, 2, 3, 4, 5}
		seen := make(map[int]bool)
		for i := 0; i < 50; i++ {
			v, err := RandomElement(slice)
			require.NoError(t, err)
			require.Contains(t, slice, v)
			seen[v] = true
		}
		require.Len(t, seen, 5, "expected to see all values after many samples")
	})
	t.Run("single element", func(t *testing.T) {
		v, err := RandomElement([]string{"only"})
		require.NoError(t, err)
		require.Equal(t, "only", v)
	})
	t.Run("empty slice", func(t *testing.T) {
		_, err := RandomElement([]int{})
		require.ErrorIs(t, err, ErrSliceEmpty)
	})
}

func TestRandomElements(t *testing.T) {
	t.Run("subset", func(t *testing.T) {
		slice := []int{1, 2, 3, 4, 5}
		result, err := RandomElements(slice, 3)
		require.NoError(t, err)
		require.Len(t, result, 3)

		// All elements from original slice, no duplicates
		seen := make(map[int]bool)
		for _, v := range result {
			require.Contains(t, slice, v)
			require.False(t, seen[v], "duplicate element found")
			seen[v] = true
		}
	})
	t.Run("zero count", func(t *testing.T) {
		result, err := RandomElements([]int{1, 2, 3}, 0)
		require.NoError(t, err)
		require.Nil(t, result)
	})
	t.Run("all elements", func(t *testing.T) {
		result, err := RandomElements([]int{1, 2, 3}, 3)
		require.NoError(t, err)
		require.Len(t, result, 3)
	})
}

func TestRandomElementsErrors(t *testing.T) {
	tests := []struct {
		name  string
		slice []int
		n     int
	}{
		{"negative n", []int{1, 2, 3}, -1},
		{"n > len", []int{1, 2, 3}, 5},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := RandomElements(tt.slice, tt.n)
			require.ErrorIs(t, err, ErrSliceInsufficientElements)
		})
	}
}

func TestDistributeShuffle(t *testing.T) {
	t.Run("basic distribution", func(t *testing.T) {
		input := []int{1, 2, 3, 4, 5, 6}
		result, err := DistributeShuffle(input, 2)
		require.NoError(t, err)
		require.Len(t, result, 2)

		// Total elements preserved, no duplicates
		seen := make(map[int]bool)
		for _, bucket := range result {
			for _, v := range bucket {
				require.Contains(t, input, v)
				require.False(t, seen[v], "duplicate element")
				seen[v] = true
			}
		}
		require.Len(t, seen, len(input))
	})
	t.Run("even distribution", func(t *testing.T) {
		result, err := DistributeShuffle([]int{1, 2, 3, 4, 5, 6}, 3)
		require.NoError(t, err)
		for _, bucket := range result {
			require.Len(t, bucket, 2)
		}
	})
	t.Run("uneven distribution", func(t *testing.T) {
		result, err := DistributeShuffle([]int{1, 2, 3, 4, 5}, 2)
		require.NoError(t, err)
		lengths := []int{len(result[0]), len(result[1])}
		require.Contains(t, lengths, 3)
		require.Contains(t, lengths, 2)
	})
}

func TestDistributeShuffleErrors(t *testing.T) {
	tests := []struct {
		name  string
		input []int
		n     uint
	}{
		{"n is zero", []int{1, 2, 3}, 0},
		{"n > len", []int{1, 2}, 5},
		{"empty input", []int{}, 2},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := DistributeShuffle(tt.input, tt.n)
			require.Error(t, err)
		})
	}
}
