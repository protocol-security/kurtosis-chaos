package fake

import (
	"context"
	"fmt"
	"regexp"

	"github.com/kurtosis-tech/kurtosis/api/golang/core/lib/services"

	kurtosis "github.com/protocol-security/kurtosis-chaos/kurtosis"
)

var (
	_ kurtosis.Reader = (*Inspector)(nil)
	_ kurtosis.Client = (*Client)(nil)
)

// Client is a fake implementation of kurtosis.Client for testing.
type Client struct {
	*Inspector

	created        bool
	packageStarted bool

	// Error injection
	CreateEnclaveError  error
	DestroyEnclaveError error
	StartPackageError   error
}

// ClientOption configures the fake Client.
type ClientOption func(*Client)

// NewClient creates a fake Client with the given enclave name and options.
func NewClient(enclaveName string, opts ...ClientOption) *Client {
	c := &Client{
		Inspector:      NewReader(enclaveName),
		created:        true,
		packageStarted: false,
	}

	for _, opt := range opts {
		opt(c)
	}

	return c
}

// WithCreated sets whether the enclave has been created.
func WithCreated(created bool) ClientOption {
	return func(c *Client) { c.created = created }
}

// WithPackageStarted sets whether a package has been started.
func WithPackageStarted(started bool) ClientOption {
	return func(c *Client) { c.packageStarted = started }
}

// WithCreateEnclaveError configures CreateEnclave to return the given error.
func WithCreateEnclaveError(err error) ClientOption {
	return func(c *Client) { c.CreateEnclaveError = err }
}

// WithDestroyEnclaveError configures DestroyEnclave to return the given error.
func WithDestroyEnclaveError(err error) ClientOption {
	return func(c *Client) { c.DestroyEnclaveError = err }
}

// WithStartPackageError configures StartPackage to return the given error.
func WithStartPackageError(err error) ClientOption {
	return func(c *Client) { c.StartPackageError = err }
}

// EnclaveExists overrides Inspector to use Client's created state.
func (c *Client) EnclaveExists(_ context.Context) (bool, error) {
	return c.created, nil
}

// IsPackageRunning overrides Inspector to use Client's packageStarted state.
func (c *Client) IsPackageRunning(_ context.Context) (bool, error) {
	return c.packageStarted, nil
}

// CreateEnclave simulates enclave creation. Not part of kurtosis.Client but useful for
// testing lifecycle scenarios.
func (c *Client) CreateEnclave(_ context.Context) error {
	if c.CreateEnclaveError != nil {
		return c.CreateEnclaveError
	}
	if c.created {
		return kurtosis.ErrEnclaveAlreadyExists
	}
	c.created = true
	return nil
}

// DestroyEnclave simulates enclave destruction.
func (c *Client) DestroyEnclave(_ context.Context) error {
	if c.DestroyEnclaveError != nil {
		return c.DestroyEnclaveError
	}
	if !c.created {
		return kurtosis.ErrEnclaveDoesNotExist
	}
	c.created = false
	c.packageStarted = false
	return nil
}

// StartPackage simulates package execution with validation.
func (c *Client) StartPackage(ctx context.Context) error {
	if c.StartPackageError != nil {
		return c.StartPackageError
	}

	exists, err := c.EnclaveExists(ctx)
	if err != nil {
		return fmt.Errorf("checking enclave exists: %w", err)
	}
	if !exists {
		return fmt.Errorf("failed to start package: %w", kurtosis.ErrEnclaveDoesNotExist)
	}

	running, err := c.IsPackageRunning(ctx)
	if err != nil {
		return fmt.Errorf("checking package running: %w", err)
	}
	if running {
		return fmt.Errorf("failed to start package: %w", kurtosis.ErrPackageAlreadyRunning)
	}

	c.packageStarted = true
	return nil
}

// Inspector is a fake implementation of kurtosis.Reader for testing.
type Inspector struct {
	services       []string
	enclaveName    string
	namespace      string
	exists         bool
	packageRunning bool
}

// NewReader creates a fake Inspector with the given enclave name and options.
func NewReader(enclaveName string, opts ...Option) *Inspector {
	i := &Inspector{
		services:       []string{},
		enclaveName:    enclaveName,
		namespace:      enclaveNamespace(enclaveName),
		exists:         true,
		packageRunning: true,
	}

	for _, opt := range opts {
		opt(i)
	}

	return i
}

// Option configures the fake Inspector.
type Option func(*Inspector)

// WithServices sets the services returned by GetServiceNames.
func WithServices(serviceNames ...string) Option {
	return func(i *Inspector) { i.services = serviceNames }
}

// WithEnclaveExists sets whether the enclave exists.
func WithEnclaveExists(exists bool) Option {
	return func(i *Inspector) { i.exists = exists }
}

// WithPackageRunning sets whether a package is running.
func WithPackageRunning(running bool) Option {
	return func(i *Inspector) { i.packageRunning = running }
}

func (i *Inspector) EnclaveName() string { return i.enclaveName }

func (i *Inspector) Namespace() string { return i.namespace }

func (i *Inspector) GetServiceNames(_ context.Context) ([]services.ServiceName, error) {
	results := make([]services.ServiceName, len(i.services))
	for j, name := range i.services {
		results[j] = services.ServiceName(name)
	}
	return results, nil
}

func (i *Inspector) GetService(_ context.Context, _ string) (*kurtosis.Service, error) {
	return nil, nil
}

func (i *Inspector) IsPackageRunning(_ context.Context) (bool, error) {
	return i.packageRunning, nil
}

func (i *Inspector) EnclaveExists(_ context.Context) (bool, error) {
	return i.exists, nil
}

// GetMatchingServiceNames returns service names matching the given regex.
func (i *Inspector) GetMatchingServiceNames(
	ctx context.Context,
	regex *regexp.Regexp,
) ([]services.ServiceName, error) {
	all, err := i.GetServiceNames(ctx)
	if err != nil {
		return nil, err
	}

	var matched []services.ServiceName
	for _, name := range all {
		if regex.MatchString(string(name)) {
			matched = append(matched, name)
		}
	}
	return matched, nil
}

func enclaveNamespace(enclaveName string) string {
	return "kt-" + enclaveName
}
