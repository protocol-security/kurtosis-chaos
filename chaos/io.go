package chaos

import (
	"errors"
	"fmt"
	"slices"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"

	"github.com/protocol-security/kurtosis-chaos/value"
)

const defaultIOChaosPercent = 100

var (
	ErrEmptyVolumePath             = errors.New("volume path is required for IO chaos")
	ErrInvalidIODelay              = errors.New("invalid io delay, must be positive")
	ErrInvalidFillingType          = errors.New("filling type must be 'zero' or 'random'")
	ErrInvalidMistakeMaxLength     = errors.New("invalid max length")
	ErrInvalidMistakeMaxOccurrence = errors.New("invalid max occurrence")
	ErrMultipleIOActions           = errors.New("multiple IO chaos actions, expected exactly one")
	ErrNilIOAction                 = errors.New("IO action is required")

	// ValidFillingTypes lists valid corruption patterns for IOMistake.
	ValidFillingTypes = []v1alpha1.FillingType{v1alpha1.Zero, v1alpha1.Random}
)

// IOAttrOverride represents an attribute override action for IOConfig.
// It allows modification of file attributes like permissions, timestamps, etc.
type IOAttrOverride struct {
	// Attr is the override spec for attr override Embedder
	Attr v1alpha1.AttrOverrideSpec `json:"attr"`
}

// IOErrno configures I/O error injection via POSIX errno codes.
type IOErrno struct {
	// ErrNo is the POSIX error code returned by I/O operations.
	// Reference: POSIX error codes documentation
	// https://www-numi.fnal.gov/offline_software/srt_public_context/
	// WebDocs/Errors/unix_system_errors.html
	ErrNo value.Options[uint32] `json:"errno"`
}

// IOLatency configures I/O operation latency injection.
type IOLatency struct {
	// Delay is the latency added to I/O operations (e.g., "300ms", "1.5s").
	Delay value.Duration `json:"delay"`
}

// IOMistake configures data corruption for I/O operations.
type IOMistake struct {
	// FillingType specifies corruption pattern: Zero or Random (optional).
	FillingType *value.Options[v1alpha1.FillingType] `json:"filling-type,omitempty"`
	// MaxLengthBytes is the maximum size of each corrupted segment (optional).
	MaxLengthBytes *value.Value[int64] `json:"max-length-bytes,omitempty"`
	// MaxOccurrences is the maximum number of corrupted segments (optional).
	MaxOccurrences *value.Value[int64] `json:"max-occurrences,omitempty"`
}

func (m IOMistake) Validate() error {
	if m.FillingType != nil {
		ft := m.FillingType.Sample()
		if !slices.Contains(ValidFillingTypes, ft) {
			return fmt.Errorf("%w: got %s", ErrInvalidFillingType, ft)
		}
	}
	return nil
}

// IOConfig configures I/O chaos for YAML-based workflows with fuzzing support.
//
// Supports Value types in action fields (Latency, FaultConfig, AttrOverride, Mistake) and the
// Percent field enabling runtime parameter randomization. Exactly one action must be specified.
type IOConfig struct {
	// ImpactSelector specifies which pods to affect
	ImpactSelector SelectorConfig `json:"impact-selector"`
	// VolumePath is the mount path where I/O Embedder will be injected (required).
	VolumePath string `json:"volume-path"`

	// Action configurations - exactly one must be set.
	Latency      *IOLatency      `json:"latency,omitempty"`
	Fault        *IOErrno        `json:"fault,omitempty"`
	AttrOverride *IOAttrOverride `json:"attr-override,omitempty"`
	Mistake      *IOMistake      `json:"mistake,omitempty"`

	// optional parameters
	Methods []v1alpha1.IoMethod `json:"methods,omitempty"`
	Path    *string             `json:"path,omitempty"`
	Percent *value.Percent      `json:"percent,omitempty"`

	// RemoteCluster targets a remote cluster for cross-cluster chaos (optional).
	RemoteCluster *string `json:"remote-cluster,omitempty"`
}

func (io *IOConfig) asFault(dur value.Duration) FaultConfig {
	return FaultConfig{Duration: &dur, IO: io}
}

// NewIOLatency creates an IOConfig configured for I/O latency injection.
func NewIOLatency(sel SelectorConfig, vol string, lat IOLatency) *IOConfig {
	return &IOConfig{ImpactSelector: sel, VolumePath: vol, Latency: &lat}
}

// NewIOFault creates an IOConfig configured for I/O error injection.
func NewIOFault(sel SelectorConfig, vol string, errno IOErrno) *IOConfig {
	return &IOConfig{ImpactSelector: sel, VolumePath: vol, Fault: &errno}
}

// NewIOAttrOverride creates an IOConfig configured for file attribute overrides.
func NewIOAttrOverride(sel SelectorConfig, vol string, attr IOAttrOverride) *IOConfig {
	return &IOConfig{ImpactSelector: sel, VolumePath: vol, AttrOverride: &attr}
}

// NewIOMistake creates an IOConfig configured for data corruption.
func NewIOMistake(sel SelectorConfig, vol string, mistake IOMistake) *IOConfig {
	return &IOConfig{ImpactSelector: sel, VolumePath: vol, Mistake: &mistake}
}

func (io *IOConfig) WithPercent(p value.Percent) *IOConfig {
	io.Percent = &p
	return io
}

func (io *IOConfig) WithPath(path string) *IOConfig {
	io.Path = &path
	return io
}

func (io *IOConfig) WithMethods(methods ...v1alpha1.IoMethod) *IOConfig {
	io.Methods = methods
	return io
}

func (io *IOConfig) WithRemoteCluster(name string) *IOConfig {
	io.RemoteCluster = &name
	return io
}

func (io IOConfig) Validate() error {
	if err := io.ImpactSelector.Validate(); err != nil {
		return fmt.Errorf("invalid impact selector: %w", err)
	}
	if io.VolumePath == "" {
		return ErrEmptyVolumePath
	}

	numActions := 0
	if io.Latency != nil {
		numActions++
	}
	if io.Fault != nil {
		numActions++
	}
	if io.AttrOverride != nil {
		numActions++
	}
	if io.Mistake != nil {
		numActions++
		if err := io.Mistake.Validate(); err != nil {
			return fmt.Errorf("invalid mistake: %w", err)
		}
	}

	if numActions == 0 {
		return ErrNilIOAction
	}
	if numActions > 1 {
		return ErrMultipleIOActions
	}

	return nil
}

func (IOConfig) ChaosType() v1alpha1.TemplateType {
	return v1alpha1.TypeIOChaos
}

func (io IOConfig) EmbedChaos(namespace string) (*v1alpha1.EmbedChaos, error) {
	if err := io.Validate(); err != nil {
		return nil, fmt.Errorf("invalid IO chaos: %w", err)
	}

	containerSelector, err := io.ImpactSelector.toContainerSelector(namespace)
	if err != nil {
		return nil, fmt.Errorf("failed to create container selector: %w", err)
	}

	spec := &v1alpha1.IOChaosSpec{
		ContainerSelector: containerSelector,
		VolumePath:        io.VolumePath,
		Percent:           defaultIOChaosPercent,
	}

	if err := applyIOAction(spec, &io); err != nil {
		return nil, err
	}

	applyIOOptions(spec, &io)

	if io.RemoteCluster != nil {
		spec.RemoteCluster = *io.RemoteCluster
	}

	return &v1alpha1.EmbedChaos{IOChaos: spec}, nil
}

func applyIOAction(spec *v1alpha1.IOChaosSpec, io *IOConfig) error {
	switch {
	case io.Latency != nil:
		delay := io.Latency.Delay.Sample()
		if delay < 0 {
			return ErrInvalidIODelay
		}
		spec.Action = v1alpha1.IoLatency
		spec.Delay = delay.String()

	case io.Fault != nil:
		spec.Action = v1alpha1.IoFaults
		spec.Errno = io.Fault.ErrNo.Sample()

	case io.AttrOverride != nil:
		spec.Action = v1alpha1.IoAttrOverride
		spec.Attr = &io.AttrOverride.Attr

	case io.Mistake != nil:
		spec.Action = v1alpha1.IoMistake
		spec.Mistake = &v1alpha1.MistakeSpec{}

		if io.Mistake.FillingType != nil {
			spec.Mistake.Filling = io.Mistake.FillingType.Sample()
		}

		if io.Mistake.MaxLengthBytes != nil {
			ml := io.Mistake.MaxLengthBytes.Sample()
			if ml < 1 {
				return ErrInvalidMistakeMaxLength
			}
			spec.Mistake.MaxLength = ml
		}

		if io.Mistake.MaxOccurrences != nil {
			mo := io.Mistake.MaxOccurrences.Sample()
			if mo < 1 {
				return ErrInvalidMistakeMaxOccurrence
			}
			spec.Mistake.MaxOccurrences = mo
		}

	default:
		return fmt.Errorf("invalid IO chaos: no action specified")
	}

	return nil
}

func applyIOOptions(spec *v1alpha1.IOChaosSpec, io *IOConfig) {
	if len(io.Methods) > 0 {
		spec.Methods = io.Methods
	}

	if io.Path != nil {
		spec.Path = *io.Path
	}

	if io.Percent != nil {
		spec.Percent = io.Percent.Int()
	}
}
