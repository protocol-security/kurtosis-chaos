// Package metrics provides built-in health metrics for chaos experiments.
//
// This package uses init() for side effects - importing automatically registers
// metric factories with the health registry. Use a blank import to register
// all default metrics:
//
//	import _ "github.com/protocol-security/kurtosis-chaos/health/metrics"
//
// Available Metrics:
//   - pod-status: Verifies all pods referenced by the kurtosis enclave are running
//
// Default Metrics:
//   - Pre-injection: pod-status
//   - Post-injection: pod-status
package metrics

import (
	// Import metric packages to trigger init() registration
	_ "github.com/protocol-security/kurtosis-chaos/health/metrics/podstatus"
)
