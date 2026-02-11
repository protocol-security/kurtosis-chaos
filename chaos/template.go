package chaos

import (
	"errors"
	"fmt"
	"strings"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"

	"github.com/protocol-security/kurtosis-chaos/value"
)

var (
	// ErrTemplateNameRequired is returned when validating a template with an empty name.
	ErrTemplateNameRequired = errors.New("template name is required")

	// ErrExactlyOneTemplateType is returned when a TemplateConfig specifies neither or both fault
	// and suspend.
	ErrExactlyOneTemplateType = errors.New("must specify exactly one of fault or suspend")
)

// Embedder converts a chaos configuration into a Chaos Mesh v1alpha1.EmbedChaos spec.
type Embedder interface {
	ChaosType() v1alpha1.TemplateType
	EmbedChaos(namespace string) (*v1alpha1.EmbedChaos, error)
}

type faultConfig interface {
	asFault(value.Duration) FaultConfig
}

// FaultConfig is a union type containing exactly one chaos specification.
// Exactly one chaos field must be set.
type FaultConfig struct {
	Duration *value.Duration `json:"duration,omitempty"`
	Stress   *StressConfig   `json:"stress,omitempty"`
	Time     *TimeConfig     `json:"time,omitempty"`
	Pod      *PodConfig      `json:"pod,omitempty"`
	Network  *NetworkConfig  `json:"network,omitempty"`
	IO       *IOConfig       `json:"io,omitempty"`
}

func (f FaultConfig) Validate() error {
	count := 0
	if f.Stress != nil {
		count++
		if err := f.Stress.Validate(); err != nil {
			return fmt.Errorf("invalid stress spec: %w", err)
		}
	}
	if f.Time != nil {
		count++
		if err := f.Time.Validate(); err != nil {
			return fmt.Errorf("invalid time spec: %w", err)
		}
	}
	if f.Pod != nil {
		count++
		if err := f.Pod.Validate(); err != nil {
			return fmt.Errorf("invalid pod spec: %w", err)
		}
	}
	if f.Network != nil {
		count++
		if err := f.Network.Validate(); err != nil {
			return fmt.Errorf("invalid network spec: %w", err)
		}
	}
	if f.IO != nil {
		count++
		if err := f.IO.Validate(); err != nil {
			return fmt.Errorf("invalid io spec: %w", err)
		}
	}

	if count != 1 {
		return fmt.Errorf("must specify exactly one chaos type")
	}

	return nil
}

func (f FaultConfig) ChaosType() v1alpha1.TemplateType {
	switch {
	case f.Network != nil:
		return f.Network.ChaosType()
	case f.Pod != nil:
		return f.Pod.ChaosType()
	case f.IO != nil:
		return f.IO.ChaosType()
	case f.Stress != nil:
		return f.Stress.ChaosType()
	case f.Time != nil:
		return f.Time.ChaosType()
	default:
		return ""
	}
}

func (f FaultConfig) EmbedChaos(namespace string) (*v1alpha1.EmbedChaos, error) {
	switch {
	case f.Network != nil:
		return f.Network.EmbedChaos(namespace)
	case f.Pod != nil:
		return f.Pod.EmbedChaos(namespace)
	case f.IO != nil:
		return f.IO.EmbedChaos(namespace)
	case f.Stress != nil:
		return f.Stress.EmbedChaos(namespace)
	case f.Time != nil:
		return f.Time.EmbedChaos(namespace)
	default:
		return nil, fmt.Errorf("no chaos spec defined")
	}
}

// SuspendConfig represents a pause/wait in workflow execution.
type SuspendConfig struct {
	Duration value.Duration `json:"duration"`
}

func (s SuspendConfig) Validate() error {
	// todo sentinel error
	if s.Duration.Min() < 0 {
		return errors.New("duration must be non-negative")
	}
	return nil
}

// TemplateConfig defines a serializable template for chaos workflows.
// Exactly one of FaultConfig or SuspendConfig must be set.
type TemplateConfig struct {
	Name    *string        `json:"name,omitempty"`
	Fault   *FaultConfig   `json:"chaos,omitempty"`
	Suspend *SuspendConfig `json:"suspend,omitempty"`
}

func (t TemplateConfig) Validate() error {
	if t.Name != nil && *t.Name == "" {
		return ErrTemplateNameRequired
	}

	count := 0
	if t.Fault != nil {
		count++
		if err := t.Fault.Validate(); err != nil {
			return fmt.Errorf("invalid fault: %w", err)
		}
	}
	if t.Suspend != nil {
		count++
		if err := t.Suspend.Validate(); err != nil {
			return fmt.Errorf("invalid suspend: %w", err)
		}
	}
	if count != 1 {
		return ErrExactlyOneTemplateType
	}

	return nil
}

func (t TemplateConfig) convert(namespace string) (v1alpha1.Template, error) {
	if err := t.Validate(); err != nil {
		return v1alpha1.Template{}, fmt.Errorf("invalid template: %w", err)
	}

	switch {

	case t.Fault != nil:
		return createChaosTemplate(t.Fault, namespace, t.Name, t.Fault.Duration)

	case t.Suspend != nil:
		v := t.Suspend.Duration.Sample()
		deadline := v.String()
		result := v1alpha1.Template{
			Deadline: &deadline,
			Type:     v1alpha1.TypeSuspend,
		}
		if t.Name == nil {
			result.Name = "suspend-template"
		} else {
			result.Name = *t.Name
		}
		return result, nil

	default:
		return v1alpha1.Template{}, fmt.Errorf("no fault or suspend defined in template")
	}
}

func createChaosTemplate(
	e Embedder, namespace string, name *string, duration *value.Duration,
) (v1alpha1.Template, error) {
	var templateName string
	if name == nil {
		templateName = fmt.Sprintf("%s-template", strings.ToLower(string(e.ChaosType())))
	} else {
		templateName = *name
	}

	embedChaos, err := e.EmbedChaos(namespace)
	if err != nil {
		return v1alpha1.Template{}, fmt.Errorf("failed to embed fault: %w", err)
	}

	template := v1alpha1.Template{
		Name:       templateName,
		Type:       e.ChaosType(),
		EmbedChaos: embedChaos,
	}

	if duration != nil {
		deadlineStr := duration.Sample().String()
		template.Deadline = &deadlineStr
	}

	return template, nil
}

// NewTemplateConfig creates a fault template from a name, duration, and chaos specification.
func NewTemplateConfig(name string, d value.Duration, f faultConfig) TemplateConfig {
	fault := f.asFault(d)
	return TemplateConfig{Name: &name, Fault: &fault}
}

// NewChaosTemplate creates a named v1alpha1.Template from an Embedder and duration.
func NewChaosTemplate(e Embedder, namespace, name string, d value.Duration) (v1alpha1.Template, error) {
	return createChaosTemplate(e, namespace, &name, &d)
}

// NewSuspend creates a suspend template that pauses workflow execution.
func NewSuspend(name string, dur value.Duration) TemplateConfig {
	return TemplateConfig{Name: &name, Suspend: &SuspendConfig{Duration: dur}}
}
