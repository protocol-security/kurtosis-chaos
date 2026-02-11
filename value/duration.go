package value

import (
	"errors"
	"time"

	"k8s.io/apimachinery/pkg/util/json"
)

var (
	ErrDurationNeitherValueNorRange = errors.New("duration: must specify either value or range")
	ErrDurationIncompleteRange      = errors.New("duration: range must specify both min and max")
)

type durationMode int

const (
	durationModeStatic durationMode = iota
	durationModeRange
)

// Duration represents a duration that can be either a static value or a range.
// The zero value is valid and represents a zero-length static duration.
type Duration struct {
	mode  durationMode
	value time.Duration
	rng   Range[time.Duration]
}

// NewDuration creates a Duration with a static value.
func NewDuration(d time.Duration) Duration {
	return Duration{mode: durationModeStatic, value: d}
}

// NewDurationRange creates a Duration that samples from [min, max].
func NewDurationRange(min, max time.Duration) (Duration, error) {
	rng := Range[time.Duration]{min: min, max: max}
	if err := rng.validate(); err != nil {
		return Duration{}, err
	}
	return Duration{mode: durationModeRange, rng: rng}, nil
}

// Sample returns a concrete duration.
func (d Duration) Sample() time.Duration {
	if d.mode == durationModeRange {
		return d.rng.Sample()
	}
	return d.value
}

// Min returns the minimum bound (the value itself if static).
func (d Duration) Min() time.Duration {
	if d.mode == durationModeRange {
		return d.rng.Min()
	}
	return d.value
}

// Max returns the maximum bound (the value itself if static).
func (d Duration) Max() time.Duration {
	if d.mode == durationModeRange {
		return d.rng.Max()
	}
	return d.value
}

// MarshalJSON implements json.Marshaler.
// Static: {"value": "5s"}, Range: {"min": "1s", "max": "10s"}
func (d Duration) MarshalJSON() ([]byte, error) {
	if d.mode == durationModeRange {
		return json.Marshal(map[string]string{
			"min": d.rng.min.String(),
			"max": d.rng.max.String(),
		})
	}
	return json.Marshal(map[string]string{
		"value": d.value.String(),
	})
}

// UnmarshalJSON implements json.Unmarshaler.
// Accepts: "5s", {"value": "5s"}, or {"min": "1s", "max": "10s"}
func (d *Duration) UnmarshalJSON(b []byte) error {
	var str string
	if err := json.Unmarshal(b, &str); err == nil {
		parsed, err := time.ParseDuration(str)
		if err != nil {
			return err
		}
		d.mode = durationModeStatic
		d.value = parsed
		return nil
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
		parsed, err := time.ParseDuration(*obj.Value)
		if err != nil {
			return err
		}
		d.mode = durationModeStatic
		d.value = parsed
		return nil
	}

	if obj.Min != nil && obj.Max != nil {
		minParsed, err := time.ParseDuration(*obj.Min)
		if err != nil {
			return err
		}
		maxParsed, err := time.ParseDuration(*obj.Max)
		if err != nil {
			return err
		}
		rng := Range[time.Duration]{min: minParsed, max: maxParsed}
		if err := rng.validate(); err != nil {
			return err
		}
		d.mode = durationModeRange
		d.rng = rng
		return nil
	}

	if obj.Min != nil || obj.Max != nil {
		return ErrDurationIncompleteRange
	}

	return ErrDurationNeitherValueNorRange
}
