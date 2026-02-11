// Package collectors registers the built-in artifact collectors. Importing this package with
// a blank import triggers init() registration for all default collectors:
//
//   - pod-summary: captures pod specifications at a point in time
//   - pod-events: watches and records Kubernetes pod events per pod
//   - pod-log: streams container logs with automatic reconnection on breaks
package collectors
