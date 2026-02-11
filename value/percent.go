package value

import (
	"errors"
	"fmt"

	"k8s.io/apimachinery/pkg/util/json"
)

var (
	ErrPercentNeitherValueNorRange = errors.New("percent: must specify either value or range")
	ErrPercentIncompleteRange      = errors.New("percent: range must specify both min and max")
	ErrPercentOutOfRange           = errors.New("percent: value must be between 0 and 100")
)

type percentMode int

const (
	percentModeStatic percentMode = iota
	percentModeRange
)

// Percent represents a percentage (0-100) that can be either a static value or a range.
// The zero value is valid and represents 0%.
type Percent struct {
	mode  percentMode
	value uint
	rng   Range[uint]
}

// NewPercent creates a Percent with a static value.
func NewPercent(v uint) (Percent, error) {
	p := Percent{mode: percentModeStatic, value: v}
	if err := p.validate(); err != nil {
		return Percent{}, err
	}
	return p, nil
}

// NewPercentRange creates a Percent that samples from [min, max].
func NewPercentRange(min, max uint) (Percent, error) {
	p := Percent{mode: percentModeRange, rng: Range[uint]{min: min, max: max}}
	if err := p.validate(); err != nil {
		return Percent{}, err
	}
	return p, nil
}

// validate checks that the Percent is properly configured.
func (p Percent) validate() error {
	switch p.mode {
	case percentModeStatic:
		if p.value > 100 {
			return ErrPercentOutOfRange
		}
		return nil
	case percentModeRange:
		if p.rng.min > 100 || p.rng.max > 100 {
			return ErrPercentOutOfRange
		}
		return p.rng.validate()
	default:
		return ErrPercentNeitherValueNorRange
	}
}

// Sample returns a concrete percent value.
func (p Percent) Sample() uint {
	if p.mode == percentModeRange {
		return p.rng.Sample()
	}
	return p.value
}

// String samples the percent and returns it as "N%" (e.g., "50%").
func (p Percent) String() string {
	return fmt.Sprintf("%d%%", p.Sample())
}

// Probability returns the percent as a decimal string (e.g., "0.500000" for 50%). Samples if range.
func (p Percent) Probability() string {
	return fmt.Sprintf("%f", float64(p.Sample())*0.01)
}

// Base returns the percent as a numeric string (e.g., "50"). Samples if range.
func (p Percent) Base() string {
	return fmt.Sprintf("%d", p.Sample())
}

// Int returns the percent as an int. Samples if range.
func (p Percent) Int() int {
	return int(p.Sample()) //nolint:gosec // percent is bounded 0-100, no overflow risk
}

// MarshalJSON implements json.Marshaler.
// Static: {"value": 50}, Range: {"min": 10, "max": 90}
func (p Percent) MarshalJSON() ([]byte, error) {
	if p.mode == percentModeRange {
		return json.Marshal(map[string]uint{
			"min": p.rng.min,
			"max": p.rng.max,
		})
	}
	return json.Marshal(map[string]uint{
		"value": p.value,
	})
}

// UnmarshalJSON implements json.Unmarshaler.
// Accepts: 50, {"value": 50}, or {"min": 10, "max": 90}
func (p *Percent) UnmarshalJSON(b []byte) error {
	var bare uint
	if err := json.Unmarshal(b, &bare); err == nil {
		p.mode = percentModeStatic
		p.value = bare
		return p.validate()
	}

	var obj struct {
		Value *uint `json:"value,omitempty"`
		Min   *uint `json:"min,omitempty"`
		Max   *uint `json:"max,omitempty"`
	}
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}

	if obj.Value != nil {
		p.mode = percentModeStatic
		p.value = *obj.Value
		return p.validate()
	}

	if obj.Min != nil && obj.Max != nil {
		p.mode = percentModeRange
		p.rng = Range[uint]{min: *obj.Min, max: *obj.Max}
		return p.validate()
	}

	if obj.Min != nil || obj.Max != nil {
		return ErrPercentIncompleteRange
	}

	return ErrPercentNeitherValueNorRange
}
