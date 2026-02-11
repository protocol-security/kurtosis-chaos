// Package testutil builds Kurtosis package configurations for tests.
//
// [NewPackageConfig] creates a package config backed by the Starlark package in testing-package/.
// Call [PackageConfig.AsKurtosisConfig] to pair it with an enclave name for E2E setup helpers
// in the e2e subpackage.
package testutil
