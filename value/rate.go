package value

// TODO: Consider making zero Rate valid (value=0, unit="") to represent "0 bits" / disabled.

import (
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"k8s.io/apimachinery/pkg/util/json"
)

var (
	ErrRateNeitherValueNorRange = errors.New("rate: must specify either value or range")
	ErrRateIncompleteRange      = errors.New("rate: range must specify both min and max")
	ErrRateInvalidUnit          = errors.New("rate: invalid unit")
	ErrRateInvalidFormat        = errors.New("rate: invalid format")
	ErrRateMismatchedUnits      = errors.New("rate: min and max must have same unit")
)

// RateUnit represents a bandwidth rate unit.
type RateUnit string

// Valid rate units.
const (
	Bit  RateUnit = "bit"
	Kbit RateUnit = "kbit"
	Mbit RateUnit = "mbit"
	Gbit RateUnit = "gbit"
	Tbit RateUnit = "tbit"
	Kbps RateUnit = "kbps"
	Mbps RateUnit = "mbps"
	Gbps RateUnit = "gbps"
	Tbps RateUnit = "tbps"
)

var validRateUnits = []RateUnit{
	Bit, Kbit, Mbit, Gbit, Tbit,
	Kbps, Mbps, Gbps, Tbps,
}

// ParseRate parses a rate string like "50kbps" or "100mbps" into value and unit.
func ParseRate(rateString string) (amount uint, unit RateUnit, err error) {
	// length of amount
	i := 0
	for i < len(rateString) && rateString[i] >= '0' && rateString[i] <= '9' {
		i++
	}

	if i == 0 {
		return 0, "", ErrRateInvalidFormat
	}
	unit = RateUnit(strings.TrimSpace(rateString[i:]))
	if !slices.Contains(validRateUnits, unit) {
		return 0, "", fmt.Errorf("%w: %s", ErrRateInvalidUnit, unit)
	}

	intAmount, err := strconv.ParseUint(rateString[:i], 10, 64)
	if err != nil {
		return 0, "", fmt.Errorf("%w: %w", ErrRateInvalidFormat, err)
	}

	return uint(intAmount), unit, nil
}

type rateMode int

const (
	rateModeStatic rateMode = iota
	rateModeRange
)

// Rate represents a bandwidth rate that can be either a static value or a range.
// The zero value is NOT valid - use NewRate or NewRateRange to construct.
type Rate struct {
	mode  rateMode
	value uint
	rng   Range[uint]
	unit  RateUnit
}

// NewRate creates a Rate with a static value.
func NewRate(v uint, unit RateUnit) (Rate, error) {
	r := Rate{mode: rateModeStatic, value: v, unit: unit}
	if err := r.validate(); err != nil {
		return Rate{}, err
	}
	return r, nil
}

// NewRateRange creates a Rate that samples from [min, max].
func NewRateRange(min, max uint, unit RateUnit) (Rate, error) {
	r := Rate{mode: rateModeRange, rng: Range[uint]{min: min, max: max}, unit: unit}
	if err := r.validate(); err != nil {
		return Rate{}, err
	}
	return r, nil
}

// validate checks that the Rate is properly configured.
func (r Rate) validate() error {
	if !slices.Contains(validRateUnits, r.unit) {
		return fmt.Errorf("%w: %s", ErrRateInvalidUnit, r.unit)
	}
	if r.mode == rateModeRange {
		return r.rng.validate()
	}
	return nil
}

// Sample returns a concrete rate value.
func (r Rate) Sample() uint {
	if r.mode == rateModeRange {
		return r.rng.Sample()
	}
	return r.value
}

// Unit returns the rate unit.
func (r Rate) Unit() RateUnit {
	return r.unit
}

// String samples the rate and returns it as "Nunit" (e.g., "100mbps").
func (r Rate) String() string {
	return fmt.Sprintf("%d%s", r.Sample(), r.unit)
}

// MarshalJSON implements json.Marshaler.
// Static: "100mbps", Range: {"min": "50kbps", "max": "200kbps"}
func (r Rate) MarshalJSON() ([]byte, error) {
	if r.mode == rateModeRange {
		return json.Marshal(map[string]string{
			"min": fmt.Sprintf("%d%s", r.rng.min, r.unit),
			"max": fmt.Sprintf("%d%s", r.rng.max, r.unit),
		})
	}
	return json.Marshal(fmt.Sprintf("%d%s", r.value, r.unit))
}

// UnmarshalJSON implements json.Unmarshaler.
// Accepts: "50kbps", {"value": "100mbps"}, or {"min": "50kbps", "max": "200kbps"}
func (r *Rate) UnmarshalJSON(b []byte) error {
	var str string
	if err := json.Unmarshal(b, &str); err == nil {
		val, unit, err := ParseRate(str)
		if err != nil {
			return err
		}
		r.mode = rateModeStatic
		r.value = val
		r.unit = unit
		return r.validate()
	}

	var obj struct {
		Value *string `json:"value,omitempty"`
		Min   *string `json:"min,omitempty"`
		Max   *string `json:"max,omitempty"`
	}
	if err := json.Unmarshal(b, &obj); err != nil {
		return err
	}

	if obj.Value != nil {
		val, unit, err := ParseRate(*obj.Value)
		if err != nil {
			return err
		}
		r.mode = rateModeStatic
		r.value = val
		r.unit = unit
		return r.validate()
	}

	if obj.Min != nil && obj.Max != nil {
		minVal, minUnit, err := ParseRate(*obj.Min)
		if err != nil {
			return err
		}
		maxVal, maxUnit, err := ParseRate(*obj.Max)
		if err != nil {
			return err
		}
		if minUnit != maxUnit {
			return ErrRateMismatchedUnits
		}
		r.mode = rateModeRange
		r.rng = Range[uint]{min: minVal, max: maxVal}
		r.unit = minUnit
		return r.validate()
	}

	if obj.Min != nil || obj.Max != nil {
		return ErrRateIncompleteRange
	}

	return ErrRateNeitherValueNorRange
}
