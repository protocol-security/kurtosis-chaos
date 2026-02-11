package kurtosis

import (
	kcoreapi "github.com/kurtosis-tech/kurtosis/api/golang/core/kurtosis_core_rpc_api_bindings"
)

// ClientOption configures a Client.
type ClientOption func(*enclaveClient)

// WithEngine overrides the default global Engine.
func WithEngine(engine *Engine) ClientOption {
	return func(c *enclaveClient) {
		c.engine = engine
	}
}

// WithPackageID sets the Starlark package identifier.
func WithPackageID(packageID string) ClientOption {
	return func(c *enclaveClient) {
		c.packageID = packageID
	}
}

// WithPackageConfig sets the serialized JSON package configuration.
func WithPackageConfig(packageConfig string) ClientOption {
	return func(c *enclaveClient) {
		c.packageConfig = packageConfig
	}
}

// WithParallel enables parallel Starlark execution.
func WithParallel(parallel bool) ClientOption {
	return func(c *enclaveClient) {
		c.parallel = parallel
	}
}

// WithParallelism sets the concurrency level for parallel Starlark execution.
func WithParallelism(parallelism int32) ClientOption {
	return func(c *enclaveClient) {
		c.parallelism = parallelism
	}
}

// WithImageDownloadMode sets how container images are pulled during package start.
func WithImageDownloadMode(mode kcoreapi.ImageDownloadMode) ClientOption {
	return func(c *enclaveClient) {
		c.imageDownloadMode = mode
	}
}
