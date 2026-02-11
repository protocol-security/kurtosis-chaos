package value

import (
	"errors"
	"math/rand/v2"

	"golang.org/x/exp/constraints"
)

var ErrRangeMinGreaterMax = errors.New("range: min cannot be greater than max")

// Range represents a range [min, max] for random sampling of integer types.
type Range[T constraints.Integer] struct {
	min T
	max T
}

// NewRange creates a Range with the given bounds.
func NewRange[T constraints.Integer](min, max T) (Range[T], error) {
	r := Range[T]{min: min, max: max}
	if err := r.validate(); err != nil {
		return Range[T]{}, err
	}
	return r, nil
}

// Min returns the minimum bound.
func (r Range[T]) Min() T {
	return r.min
}

// Max returns the maximum bound.
func (r Range[T]) Max() T {
	return r.max
}

// validate checks that the range is valid (min <= max).
func (r Range[T]) validate() error {
	if r.min > r.max {
		return ErrRangeMinGreaterMax
	}
	return nil
}

// Sample returns a random value in [min, max] inclusive.
func (r Range[T]) Sample() T {
	if r.min == r.max {
		return r.min
	}
	diff := int64(r.max - r.min)
	return r.min + T(rand.Int64N(diff+1)) //nolint:gosec // G404: weak random ok for chaos
}
