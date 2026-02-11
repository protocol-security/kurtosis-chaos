// Package generators provides built-in workflow generators for chaos experiments.
//
// This package uses init() for side effects - importing automatically registers
// generator factories with the chaos registry. Use a blank import to register
// all default generators:
//
//	import _ "github.com/protocol-security/kurtosis-chaos/chaos/generators"
//
// Available Generators:
//   - partition: Creates network partition workflows between pod groups
package generators

import (
	// Import generator packages to trigger init() registration
	_ "github.com/protocol-security/kurtosis-chaos/chaos/generators/partition"
)
