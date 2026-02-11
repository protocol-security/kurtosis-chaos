package kurtosis

import (
	kcoreapi "github.com/kurtosis-tech/kurtosis/api/golang/core/kurtosis_core_rpc_api_bindings"
)

// Config holds the package configuration for a Kurtosis enclave.
type Config struct {
	PackageID         string                     `json:"package-id"`
	PackageConfig     string                     `json:"package-config"`
	Parallel          bool                       `json:"parallel"`
	Parallelism       int32                      `json:"parallelism"`
	ImageDownloadMode kcoreapi.ImageDownloadMode `json:"image-download-mode"`
}
