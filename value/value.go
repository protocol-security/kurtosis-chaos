package value

import (
	"errors"

	"golang.org/x/exp/constraints"
	"k8s.io/apimachinery/pkg/util/json"
)

var (
	ErrValueNeitherValueNorRange = errors.New("value: must specify either value or range")
	ErrValueIncompleteRange      = errors.New("value: range must specify both min and max")
)

type valueMode int

const (
	valueModeStatic valueMode = iota
	valueModeRange
)

// Value represents an integer that can be either a static value or a range.
// The zero value is valid and represents 0.
type Value[T constraints.Integer] struct {
	mode  valueMode
	value T
	rng   Range[T]
}

// NewValue creates a Value with a static value.
func NewValue[T constraints.Integer](v T) Value[T] {
	return Value[T]{mode: valueModeStatic, value: v}
}

// NewValueRange creates a Value that samples from [min, max].
func NewValueRange[T constraints.Integer](min, max T) (Value[T], error) {
	v := Value[T]{mode: valueModeRange, rng: Range[T]{min: min, max: max}}
	if err := v.validate(); err != nil {
		return Value[T]{}, err
	}
	return v, nil
}

// validate checks that the Value is properly configured.
func (v Value[T]) validate() error {
	if v.mode == valueModeRange {
		return v.rng.validate()
	}
	return nil
}

// Sample returns a concrete value.
func (v Value[T]) Sample() T {
	if v.mode == valueModeRange {
		return v.rng.Sample()
	}
	return v.value
}

// Min returns the minimum possible value (the value itself if static, or range min).
func (v Value[T]) Min() T {
	if v.mode == valueModeRange {
		return v.rng.min
	}
	return v.value
}

// Max returns the maximum possible value (the value itself if static, or range max).
func (v Value[T]) Max() T {
	if v.mode == valueModeRange {
		return v.rng.max
	}
	return v.value
}

// MarshalJSON implements json.Marshaler.
// Static: {"value": 42}, Range: {"min": 10, "max": 100}
func (v Value[T]) MarshalJSON() ([]byte, error) {
	if v.mode == valueModeRange {
		return json.Marshal(map[string]T{
			"min": v.rng.min,
			"max": v.rng.max,
		})
	}
	return json.Marshal(map[string]T{
		"value": v.value,
	})
}

// UnmarshalJSON implements json.Unmarshaler.
// Accepts: 42, {"value": 42}, or {"min": 10, "max": 100}
func (v *Value[T]) UnmarshalJSON(b []byte) error {
	var bare T
	if err := json.Unmarshal(b, &bare); err == nil {
		v.mode = valueModeStatic
		v.value = bare
		return nil
	}

	var obj struct {
		Value *T `json:"value,omitempty"`
		Min   *T `json:"min,omitempty"`
		Max   *T `json:"max,omitempty"`
	}
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}

	if obj.Value != nil {
		v.mode = valueModeStatic
		v.value = *obj.Value
		return nil
	}

	if obj.Min != nil && obj.Max != nil {
		v.mode = valueModeRange
		v.rng = Range[T]{min: *obj.Min, max: *obj.Max}
		return v.validate()
	}

	if obj.Min != nil || obj.Max != nil {
		return ErrValueIncompleteRange
	}

	return ErrValueNeitherValueNorRange
}
