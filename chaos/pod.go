package chaos

import (
	"errors"
	"fmt"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"

	"github.com/protocol-security/kurtosis-chaos/value"
)

var (
	ErrMultiplePodActions  = errors.New("multiple pod chaos actions, expected exactly one")
	ErrNegativeGracePeriod = errors.New("pod kill grace period must not be negative")
	ErrNilPodAction        = errors.New("pod action is required")
)

// ContainerKill configures container termination without killing the pod.
type ContainerKill struct{}

// PodFailure injects pod failure state, preventing pod creation temporarily.
type PodFailure struct{}

// PodKill configures pod termination.
type PodKill struct {
	// GracePeriod is the duration before pod deletion (0 means immediate).
	GracePeriod value.Duration `json:"grace-period"`
}

// PodConfig configures pod chaos for workflows with fuzzing support.
//
// Supports Value types in action fields (PodKill, ContainerKill, Failure) enabling runtime
// parameter randomization. Exactly one action must be specified.
type PodConfig struct {
	ImpactSelector SelectorConfig `json:"impact-selector"`

	PodKill       *PodKill       `json:"pod-kill,omitempty"`
	ContainerKill *ContainerKill `json:"container-kill,omitempty"`
	Failure       *PodFailure    `json:"failure,omitempty"`

	// RemoteCluster targets a remote cluster for cross-cluster chaos (optional).
	RemoteCluster *string `json:"remote-cluster,omitempty"`
}

func (p *PodConfig) asFault(dur value.Duration) FaultConfig {
	return FaultConfig{Duration: &dur, Pod: p}
}

// NewPodKill creates a PodConfig configured for pod termination.
func NewPodKill(sel SelectorConfig, grace value.Duration) *PodConfig {
	return &PodConfig{
		ImpactSelector: sel,
		PodKill:        &PodKill{GracePeriod: grace},
	}
}

// NewPodFailure creates a PodConfig configured for pod failure injection.
func NewPodFailure(sel SelectorConfig) *PodConfig {
	return &PodConfig{ImpactSelector: sel, Failure: &PodFailure{}}
}

// NewContainerKill creates a PodConfig configured for container termination.
func NewContainerKill(sel SelectorConfig) *PodConfig {
	return &PodConfig{ImpactSelector: sel, ContainerKill: &ContainerKill{}}
}

func (p *PodConfig) WithRemoteCluster(name string) *PodConfig {
	p.RemoteCluster = &name
	return p
}

func (p PodConfig) Validate() error {
	if err := p.ImpactSelector.Validate(); err != nil {
		return fmt.Errorf("invalid impact selector: %w", err)
	}

	setActions := 0

	if p.PodKill != nil {
		setActions++
	}
	if p.ContainerKill != nil {
		setActions++
	}
	if p.Failure != nil {
		setActions++
	}
	if setActions == 0 {
		return ErrNilPodAction
	}
	if setActions > 1 {
		return ErrMultiplePodActions
	}

	return nil
}

func (PodConfig) ChaosType() v1alpha1.TemplateType {
	return v1alpha1.TypePodChaos
}

func (p PodConfig) EmbedChaos(namespace string) (*v1alpha1.EmbedChaos, error) {
	if err := p.Validate(); err != nil {
		return nil, fmt.Errorf("invalid pod chaos: %w", err)
	}

	containerSelector, err := p.ImpactSelector.toContainerSelector(namespace)
	if err != nil {
		return nil, fmt.Errorf("failed to create container selector: %w", err)
	}

	embedChaos := &v1alpha1.EmbedChaos{
		PodChaos: &v1alpha1.PodChaosSpec{
			ContainerSelector: containerSelector,
		},
	}

	switch {
	case p.PodKill != nil:
		gracePeriod := p.PodKill.GracePeriod.Sample()
		embedChaos.PodChaos.Action = v1alpha1.PodKillAction
		if gracePeriod > 0 {
			embedChaos.PodChaos.GracePeriod = int64(gracePeriod.Seconds())
		}

	case p.ContainerKill != nil:
		embedChaos.PodChaos.Action = v1alpha1.ContainerKillAction

	case p.Failure != nil:
		embedChaos.PodChaos.Action = v1alpha1.PodFailureAction

	default:
		return nil, fmt.Errorf("invalid pod chaos: no action specified")
	}

	if embedChaos.PodChaos.GracePeriod < 0 {
		return nil, ErrNegativeGracePeriod
	}

	if p.RemoteCluster != nil {
		embedChaos.PodChaos.RemoteCluster = *p.RemoteCluster
	}

	return embedChaos, nil
}
