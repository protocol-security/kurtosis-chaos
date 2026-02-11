package kurtosis

import (
	"errors"
	"fmt"

	"github.com/kurtosis-tech/kurtosis/api/golang/core/lib/services"
)

var ErrPortNotFound = errors.New("port not found")

// Service is a read-only wrapper around a Kurtosis ServiceContext, removing the Execute method
// from scope.
type Service struct {
	inner *services.ServiceContext
}

func (s *Service) GetName() services.ServiceName                  { return s.inner.GetServiceName() }
func (s *Service) GetUUID() services.ServiceUUID                  { return s.inner.GetServiceUUID() }
func (s *Service) GetPrivateIPAddress() string                    { return s.inner.GetPrivateIPAddress() }
func (s *Service) GetPrivatePorts() map[string]*services.PortSpec { return s.inner.GetPrivatePorts() }
func (s *Service) GetPublicIPAddress() string                     { return s.inner.GetMaybePublicIPAddress() }
func (s *Service) GetPublicPorts() map[string]*services.PortSpec  { return s.inner.GetPublicPorts() }
func (s *Service) GetLabels() map[string]string                   { return s.inner.GetLabels() }

// EndpointURL returns the public HTTP URL for the named port.
func (s *Service) EndpointURL(portName string) (string, error) {
	port, ok := s.inner.GetPublicPorts()[portName]
	if !ok {
		return "", fmt.Errorf("service %s has no port %s: %w",
			s.inner.GetServiceName(),
			portName,
			ErrPortNotFound,
		)
	}
	return fmt.Sprintf("http://%s:%d", s.inner.GetMaybePublicIPAddress(), port.GetNumber()), nil
}
