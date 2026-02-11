// Package value provides typed value objects that represent static values or randomizable ranges.
//
// Every type supports static or range mode. Call Sample to resolve a concrete value. Types are
// constructed with New* functions that validate inputs at creation time. Sampling an uninitialized
// (zero) value returns the type's zero value but may be invalid for types like Rate that require
// a unit.
//
// # Types
//
// Value[T] is a generic integer value (zero valid). Duration wraps time.Duration (zero valid).
// Percent represents 0-100 (zero valid). Rate is a bandwidth rate with unit (zero NOT valid).
// Options[T] is a list of discrete choices (zero NOT valid). Range[T] provides min/max bounds
// for sampling (zero valid).
//
// # Input Formats
//
// All types support multiple JSON/YAML input formats: bare values, explicit value objects, or
// min/max range objects.
//
//	duration: 5s              # bare
//	duration:
//	  value: 5s               # explicit
//	duration:
//	  min: 1s
//	  max: 10s                # range
//	errno:
//	  options: [1, 2, 5]      # options list
//
// # Usage
//
//	// Construction
//	dur := value.NewDuration(5 * time.Second)
//	delay, _ := value.NewDurationRange(50*time.Millisecond, 200*time.Millisecond)
//	load, _ := value.NewPercentRange(20, 80)
//	rate, _ := value.NewRate(100, value.Mbps)
//	opts, _ := value.NewOptions([]int{1, 2, 5})
//
//	// Sampling
//	timeout := dur.Sample()     // time.Duration
//	pct := load.String()        // "50%"
//	prob := load.Probability()  // "0.500000"
//	bw := rate.String()         // "100mbps"
//	errno := opts.Sample()      // int
package value
