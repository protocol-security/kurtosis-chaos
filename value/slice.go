package value

import (
	"errors"
	"math/rand/v2"
)

var (
	ErrSliceEmpty                = errors.New("slice: empty slice")
	ErrSliceInsufficientElements = errors.New("slice: insufficient elements")
)

// RandomElement returns a randomly selected element from the slice.
func RandomElement[T any](slice []T) (T, error) {
	var zero T
	if len(slice) == 0 {
		return zero, ErrSliceEmpty
	}
	idx := rand.IntN(len(slice)) //nolint:gosec // G404: weak random ok for chaos
	return slice[idx], nil
}

// RandomElements returns n random elements from the slice without replacement.
func RandomElements[T any](slice []T, n int) ([]T, error) {
	if n < 0 || n > len(slice) {
		return nil, ErrSliceInsufficientElements
	}
	if n == 0 {
		return nil, nil
	}

	shuffled := make([]T, len(slice))
	copy(shuffled, slice)

	rand.Shuffle(len(shuffled), func(i, j int) { //nolint:gosec // G404: weak random ok for chaos
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	})

	return shuffled[:n], nil
}

// DistributeShuffle distributes shuffled elements from input into n sub-slices.
// Elements are distributed round-robin after shuffling.
func DistributeShuffle[T any](input []T, n uint) ([][]T, error) {
	if n == 0 || len(input) < int(n) { //nolint:gosec // n is bounded by len(input)
		return nil, ErrSliceInsufficientElements
	}
	if len(input) == 0 {
		return nil, ErrSliceEmpty
	}

	shuffled := make([]T, len(input))
	copy(shuffled, input)

	rand.Shuffle(len(shuffled), func(i, j int) { //nolint:gosec // G404: weak random ok for chaos
		shuffled[i], shuffled[j] = shuffled[j], shuffled[i]
	})

	result := make([][]T, n)
	for idx, elem := range shuffled {
		bucket := idx % int(n) //nolint:gosec // n is bounded by len(input)
		result[bucket] = append(result[bucket], elem)
	}

	return result, nil
}
