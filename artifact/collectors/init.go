package collectors

// Registers the default collector factories.
// Import this package with a blank import to auto-register collectors:
//
//	import _ "github.com/protocol-security/kurtosis-chaos/artifact/collectors"

import (
	// init all built-in collectors
	_ "github.com/protocol-security/kurtosis-chaos/artifact/collectors/podevents"
	_ "github.com/protocol-security/kurtosis-chaos/artifact/collectors/podinfo"
	_ "github.com/protocol-security/kurtosis-chaos/artifact/collectors/podlog"
)
