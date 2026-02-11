package value

import (
	"bytes"
	"errors"
	"math/rand/v2"

	"k8s.io/apimachinery/pkg/util/json"
)

var ErrOptionsEmpty = errors.New("options: must have at least one option")

// Options represents a list of values to randomly sample from.
// The zero value is NOT valid - use NewOptions to construct.
type Options[T any] struct {
	options []T
}

// NewOptions creates an Options from a slice.
func NewOptions[T any](opts []T) (Options[T], error) {
	o := Options[T]{options: opts}
	if err := o.validate(); err != nil {
		return Options[T]{}, err
	}
	return o, nil
}

// validate checks that Options has at least one element.
func (o Options[T]) validate() error {
	if len(o.options) == 0 {
		return ErrOptionsEmpty
	}
	return nil
}

// Sample returns a random element from the options.
func (o Options[T]) Sample() T {
	if len(o.options) == 0 {
		var zero T
		return zero
	}
	idx := rand.IntN(len(o.options)) //nolint:gosec // G404: weak random ok for chaos
	return o.options[idx]
}

// Len returns the number of options.
func (o Options[T]) Len() int {
	return len(o.options)
}

// MarshalJSON implements json.Marshaler.
// Always marshals as {"options": [...]}
func (o Options[T]) MarshalJSON() ([]byte, error) {
	return json.Marshal(map[string][]T{
		"options": o.options,
	})
}

// UnmarshalJSON implements json.Unmarshaler.
// Accepts: x, {"value": x}, or {"options": [...]}
func (o *Options[T]) UnmarshalJSON(b []byte) error {
	trimmed := bytes.TrimSpace(b)
	if len(trimmed) == 0 {
		return ErrOptionsEmpty
	}

	// Non-object input is a bare value.
	if trimmed[0] != '{' {
		var bare T
		if err := json.Unmarshal(b, &bare); err != nil {
			return err
		}
		o.options = []T{bare}
		return nil
	}

	var obj struct {
		Value   *T  `json:"value,omitempty"`
		Options []T `json:"options,omitempty"`
	}
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}

	// {"options": [...]}
	if len(obj.Options) > 0 {
		o.options = obj.Options
		return o.validate()
	}

	// {"value": x}
	if obj.Value != nil {
		o.options = []T{*obj.Value}
		return nil
	}

	return ErrOptionsEmpty
}
