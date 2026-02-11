package kurtosis

import (
	"context"

	"github.com/kurtosis-tech/kurtosis/api/golang/core/lib/services"
)

var (
	_ Reader = (*enclaveClient)(nil)
	_ Client = (*enclaveClient)(nil)
)

// Reader provides read-only access to a Kurtosis enclave and its services.
type Reader interface {
	EnclaveName() string
	Namespace() string
	GetServiceNames(ctx context.Context) ([]services.ServiceName, error)
	GetService(ctx context.Context, name string) (*Service, error)
	IsPackageRunning(ctx context.Context) (bool, error)
	EnclaveExists(ctx context.Context) (bool, error)
}

// Client provides full lifecycle management for a Kurtosis enclave.
type Client interface {
	Reader
	DestroyEnclave(ctx context.Context) error
	StartPackage(ctx context.Context) error
}
