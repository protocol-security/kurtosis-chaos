//go:build e2e

// Package e2e provides lifecycle helpers for end-to-end tests that need a running Kubernetes
// cluster with Chaos Mesh and Kurtosis.
//
// Typical usage:
//
//	ec := e2e.NewE2EContext(t, e2e.WithTimeout(5*time.Minute))
//	ctx := ec.Ctx()
//	_, err := e2e.SetupKurtosisClient(t, ec, cfg, e2e.WithStartPackage())
//	rt, _, err := e2e.SetupRuntime(t, enclaveName)
package e2e
