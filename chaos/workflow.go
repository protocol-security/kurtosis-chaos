package chaos

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"

	"github.com/protocol-security/kurtosis-chaos/chaos/internal/workflow"
	"github.com/protocol-security/kurtosis-chaos/registry"
	"github.com/protocol-security/kurtosis-chaos/runtime"
	"github.com/protocol-security/kurtosis-chaos/value"
)

var (
	// WorkflowConfig spec validation errors
	ErrElementEmpty               = errors.New("element must have template or workflow")
	ErrElementMultiple            = errors.New("element can only have one type")
	ErrInvalidSampleCount         = errors.New("num-elements must be greater than 0")
	ErrInvalidWorkflowType        = errors.New("invalid workflow type")
	ErrSampleCountExceedsElements = errors.New("num-elements exceeds available elements")
	ErrWorkflowNameRequired       = errors.New("workflow name is required")
)

// WorkflowGenerator produces a Chaos Mesh Workflow from runtime state.
type WorkflowGenerator interface {
	Generate(ctx context.Context, runtime runtime.Reader) (*v1alpha1.Workflow, error)
}

// WorkflowConfig is a serializable workflow specification that composes templates, nested
// workflows, and generator references. It implements [WorkflowGenerator].
type WorkflowConfig struct {
	Name                    string                `json:"name"`
	Type                    v1alpha1.TemplateType `json:"type"`
	TotalSampledElements    *value.Value[uint]    `json:"total-sampled-elements,omitempty"`
	Elements                []Element             `json:"elements"`
	DisableRandomSuffix     bool                  `json:"disable-random-suffix,omitempty"`
	AllowIndefiniteDuration bool                  `json:"allow-indefinite,omitempty"`
}

func (w WorkflowConfig) Validate() error {
	if w.Name == "" {
		return ErrWorkflowNameRequired
	}
	if w.Type != v1alpha1.TypeSerial && w.Type != v1alpha1.TypeParallel {
		return ErrInvalidWorkflowType
	}
	if w.TotalSampledElements != nil {
		if uint(len(w.Elements)) < w.TotalSampledElements.Max() {
			return ErrSampleCountExceedsElements
		}
	}

	if len(w.Elements) == 0 {
		return ErrElementEmpty
	}

	for _, element := range w.Elements {
		if err := element.Validate(); err != nil {
			return err
		}
	}
	return nil
}

func (w WorkflowConfig) Generate(ctx context.Context, rt runtime.Reader) (*v1alpha1.Workflow, error) {
	var opts []workflow.BuilderOption
	if w.AllowIndefiniteDuration {
		opts = append(opts, workflow.AllowIndefiniteDurations())
	}
	if w.DisableRandomSuffix {
		opts = append(opts, workflow.DisableRandomSuffix())
	}
	builder, err := workflow.NewBuilder(w.Name, rt.Namespace(), w.Type, opts...)
	if err != nil {
		return nil, fmt.Errorf("failed to create workflow builder: %w", err)
	}

	for _, elem := range w.Elements {
		switch {
		case elem.Template != nil:
			tmpl, err := elem.Template.convert(rt.Namespace())
			if err != nil {
				return nil, fmt.Errorf("failed to resolve template: %w", err)
			}
			if err := builder.AddTemplate(tmpl); err != nil {
				return nil, fmt.Errorf("failed to add template: %w", err)
			}
		case elem.Workflow != nil:
			wf, err := elem.Workflow.Generate(ctx, rt)
			if err != nil {
				return nil, fmt.Errorf("failed to resolve workflow: %w", err)
			}
			if err := builder.AddWorkflow(wf); err != nil {
				return nil, fmt.Errorf("failed to add workflow: %w", err)
			}
		case elem.GeneratorRef != nil:
			gen, err := registry.Build(WorkflowGeneratorRegistry, elem.GeneratorRef.Name, elem.GeneratorRef.Config)
			if err != nil {
				return nil, fmt.Errorf("failed to build generator: %w", err)
			}
			wf, err := gen.Generate(ctx, rt)
			if err != nil {
				return nil, fmt.Errorf("failed to resolve generator %s: %w", elem.GeneratorRef.Name, err)
			}
			if err := builder.AddWorkflow(wf); err != nil {
				return nil, fmt.Errorf("failed to add generator workflow: %w", err)
			}
		}
	}

	return builder.Build()
}

// Element is a single entry in a workflow: exactly one of Template, GeneratorRef, or Workflow.
type Element struct {
	Template     *TemplateConfig `json:"template,omitempty"`
	GeneratorRef *GeneratorRef   `json:"generator-ref,omitempty"`
	Workflow     *WorkflowConfig `json:"workflow,omitempty"`
}

func (e Element) Validate() error {
	count := 0
	if e.Template != nil {
		count++
		if err := e.Template.Validate(); err != nil {
			return err
		}
	}
	if e.GeneratorRef != nil {
		count++
		if err := e.GeneratorRef.Validate(); err != nil {
			return err
		}
	}
	if e.Workflow != nil {
		count++
		if err := e.Workflow.Validate(); err != nil {
			return err
		}
	}
	switch count {
	case 0:
		return ErrElementEmpty
	case 1:
		return nil
	default:
		return ErrElementMultiple
	}
}

// GeneratorRef references a registered [WorkflowGenerator] by name with optional config.
type GeneratorRef struct {
	Name   string          `json:"name"`
	Config json.RawMessage `json:"config,omitempty"`
}

func (g GeneratorRef) Validate() error {
	if g.Name == "" {
		return errors.New("generator name is required")
	}
	if !WorkflowGeneratorRegistry.Exists(g.Name) {
		return fmt.Errorf("generator %s does not exist", g.Name)
	}
	return nil
}

// WorkflowConfigBuilder accumulates elements and builds a WorkflowConfig.
type WorkflowConfigBuilder struct {
	workflowConfig *WorkflowConfig
	err            error
}

// NewWorkflowConfigBuilder returns a builder that accumulates elements for a [WorkflowConfig].
func NewWorkflowConfigBuilder() *WorkflowConfigBuilder {
	return &WorkflowConfigBuilder{
		workflowConfig: &WorkflowConfig{
			Elements: []Element{},
		},
	}
}

// Err returns the first error encountered during accumulation.
func (b *WorkflowConfigBuilder) Err() error {
	return b.err
}

// AddTemplate adds a chaos TemplateConfig to the workflow.
func (b *WorkflowConfigBuilder) AddTemplate(t TemplateConfig) *WorkflowConfigBuilder {
	if b.err != nil {
		return b
	}
	if err := t.Validate(); err != nil {
		b.err = fmt.Errorf("failed to validate template: %w", err)
		return b
	}
	b.workflowConfig.Elements = append(b.workflowConfig.Elements, Element{Template: &t})
	return b
}

// AddGeneratorRef adds a generator reference to the workflow.
func (b *WorkflowConfigBuilder) AddGeneratorRef(name string, config json.RawMessage) *WorkflowConfigBuilder {
	if b.err != nil {
		return b
	}
	if !GetWorkflowGeneratorRegistry().Exists(name) {
		b.err = fmt.Errorf("generator %s does not exist in registry", name)
		return b
	}
	b.workflowConfig.Elements = append(b.workflowConfig.Elements, Element{
		GeneratorRef: &GeneratorRef{
			Name:   name,
			Config: config,
		},
	})
	return b
}

// AddWorkflow adds a nested workflow configuration.
func (b *WorkflowConfigBuilder) AddWorkflow(w WorkflowConfig) *WorkflowConfigBuilder {
	if b.err != nil {
		return b
	}
	if err := w.Validate(); err != nil {
		b.err = fmt.Errorf("failed to validate workflow: %s: %w", w.Name, err)
		return b
	}
	b.workflowConfig.Elements = append(b.workflowConfig.Elements, Element{Workflow: &w})
	return b
}

func (b *WorkflowConfigBuilder) Build(name string, wfType v1alpha1.TemplateType) (*WorkflowConfig, error) {
	if b.err != nil {
		return nil, b.err
	}
	if wfType != v1alpha1.TypeSerial && wfType != v1alpha1.TypeParallel {
		return nil, ErrInvalidWorkflowType
	}

	b.workflowConfig.Type = wfType
	b.workflowConfig.Name = name
	return b.workflowConfig, nil
}

// CalculateDeadline computes the total duration of a workflow from its templates and entry point.
func CalculateDeadline(templates []v1alpha1.Template, entryName string) (time.Duration, error) {
	return workflow.CalculateDeadline(templates, entryName)
}
