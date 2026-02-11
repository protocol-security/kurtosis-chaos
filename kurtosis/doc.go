// Package kurtosis manages the lifecycle of Kurtosis enclaves.
//
// [Reader] provides read-only access to an enclave and its services. [Client] extends Reader
// with enclave creation, Starlark package deployment, and destruction. [Engine] holds the
// shared connection to the Kurtosis engine, initialized lazily on first use.
//
// Test doubles are in the fake subpackage.
package kurtosis
