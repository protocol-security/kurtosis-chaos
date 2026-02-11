// Package health runs concurrent health checks against a Kurtosis enclave.
//
// [Metric] is the core abstraction: a named health check with a deadline and retry interval.
// A [Monitor] executes metrics concurrently — each in its own goroutine with an independent
// deadline — and aggregates results into a [MonitorReport].
//
// [CheckFunc] provides a convenient way to implement [Metric] from a plain function via
// [NewMetric], which adds automatic deadline enforcement and retry logic.
//
// CheckFunc return semantics:
//   - passed=true: check succeeded, stop retrying
//   - passed=false, err=nil: non-fatal failure, retry after interval
//   - err != nil: fatal failure, stop immediately
//
// Metric implementations register via [MustRegister] in init() with phase tags
// (pre-injection, post-injection, default). Import the metrics package for registration:
//
//	import _ "github.com/protocol-security/kurtosis-chaos/health/metrics"
package health
