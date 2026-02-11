package workflow

import (
	"errors"
	"fmt"
	"regexp"
	"strings"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	"github.com/google/uuid"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

const (
	suffixLength = 8
	suffixFormat = "%s-%s"
)

var (
	// ErrInvalidEntryType is returned when the entry type is not Serial or Parallel.
	ErrInvalidEntryType = errors.New("invalid entry type")

	// ErrMissingDeadline is returned when a chaos template has no deadline and indefinite durations are not allowed.
	ErrMissingDeadline = errors.New("template has no deadline")

	// ErrEmptyBuilder is returned when Build is called with no templates or workflows added.
	ErrEmptyBuilder = errors.New("builder has no templates or workflows")

	ErrDuplicateTemplateName = errors.New("duplicate template name")

	errDuplicateTemplateName = errors.New("duplicate template name")
	errChildNotFound         = errors.New("referenced child template not found")
	errBranchTargetNotFound  = errors.New("branch target template not found")
	errEmptyEntryName        = errors.New("entry template name is empty")
	errEntryTemplateNotFound = errors.New("entry template not found in templates")

	suffixPattern = regexp.MustCompile(`-[a-f0-9]{8}$`)
)

type BuilderOptions struct {
	DisableRandomSuffix      bool
	AllowIndefiniteDurations bool
}

// BuilderOption configures WorkflowBuilder.Build behavior.
type BuilderOption func(options *BuilderOptions)

// DisableRandomSuffix prevents the builder from appending random suffixes to template and workflow names.
func DisableRandomSuffix() BuilderOption {
	return func(o *BuilderOptions) {
		o.DisableRandomSuffix = true
	}
}

// AllowIndefiniteDurations permits templates without deadlines.
func AllowIndefiniteDurations() BuilderOption {
	return func(o *BuilderOptions) {
		o.AllowIndefiniteDurations = true
	}
}

type Builder struct {
	options           BuilderOptions
	seenTemplateNames map[string]struct{}
	workflowSuffix    string
	wf                *v1alpha1.Workflow
}

func NewBuilder(name, namespace string, wt v1alpha1.TemplateType, opts ...BuilderOption) (*Builder, error) {
	if wt != v1alpha1.TypeSerial && wt != v1alpha1.TypeParallel {
		return nil, ErrInvalidEntryType
	}

	b := &Builder{
		options:           BuilderOptions{},
		seenTemplateNames: make(map[string]struct{}),
	}

	for _, opt := range opts {
		opt(&b.options)
	}

	finalWorkflowName := name
	entryTemplateName := fmt.Sprintf("%s-%s-entry", name, strings.ToLower(string(wt)))
	if !b.options.DisableRandomSuffix {
		b.workflowSuffix = generateSuffix()
		finalWorkflowName = fmt.Sprintf("%s-%s", name, b.workflowSuffix)
		entryTemplateName = fmt.Sprintf("%s-entry-%s", name, b.workflowSuffix)
	}

	b.wf = &v1alpha1.Workflow{
		TypeMeta: metav1.TypeMeta{
			Kind:       "Workflow",
			APIVersion: "chaos-mesh.org/v1alpha1",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      finalWorkflowName,
			Namespace: namespace,
		},
		Spec: v1alpha1.WorkflowSpec{
			Entry: entryTemplateName,
			Templates: []v1alpha1.Template{
				{
					Name:     entryTemplateName,
					Type:     wt,
					Children: make([]string, 0),
				},
			},
		},
	}

	return b, nil
}

func (b *Builder) appendTemplate(template v1alpha1.Template, isDescendant bool) error {
	if _, exists := b.seenTemplateNames[template.Name]; exists {
		return fmt.Errorf("%w: %s", ErrDuplicateTemplateName, template.Name)
	}

	if err := ValidateChaosMeshTemplate(template); err != nil {
		return fmt.Errorf("failed to validate template: %w", err)
	}

	if v1alpha1.IsChaosTemplateType(template.Type) {
		if template.Deadline == nil && !b.options.AllowIndefiniteDurations {
			return fmt.Errorf("%w: %s", ErrMissingDeadline, template.Name)
		}
	}

	b.seenTemplateNames[template.Name] = struct{}{}
	b.wf.Spec.Templates = append(b.wf.Spec.Templates, template)
	if isDescendant {
		b.wf.Spec.Templates[0].Children = append(b.wf.Spec.Templates[0].Children, template.Name)
	}
	return nil
}

func (b *Builder) AddTemplate(template v1alpha1.Template) error {
	cpy := template.DeepCopy()
	if !b.options.DisableRandomSuffix {
		templateSuffix := generateSuffix()
		modifyTemplateWithSuffix(cpy, templateSuffix)
	}

	return b.appendTemplate(*cpy, true)
}

func (b *Builder) AddWorkflow(wf *v1alpha1.Workflow) error {
	wfCopy := wf.DeepCopy()

	if !b.options.DisableRandomSuffix {
		subWorkflowSuffix := generateSuffix()
		for i := range wfCopy.Spec.Templates {
			if wfCopy.Spec.Templates[i].Name == wfCopy.Spec.Entry {
				wfCopy.Spec.Entry = addOrReplaceSuffix(wfCopy.Spec.Entry, subWorkflowSuffix)
			}
			modifyTemplateWithSuffix(&wfCopy.Spec.Templates[i], subWorkflowSuffix)
		}
	}

	if err := validateChaosMeshWorkflowSpec(wfCopy.Spec); err != nil {
		return fmt.Errorf("failed to validate workflow: %w", err)
	}

	for i := range wfCopy.Spec.Templates {
		isEntry := wfCopy.Spec.Templates[i].Name == wfCopy.Spec.Entry
		if err := b.appendTemplate(wfCopy.Spec.Templates[i], isEntry); err != nil {
			return fmt.Errorf("failed to add template: %w", err)
		}
	}

	return nil
}

func (b *Builder) Build() (*v1alpha1.Workflow, error) {
	if len(b.wf.Spec.Templates[0].Children) == 0 {
		return nil, ErrEmptyBuilder
	}

	deadline, err := CalculateDeadline(b.wf.Spec.Templates, b.wf.Spec.Entry)
	if err != nil {
		if errors.Is(err, ErrIndefiniteDuration) {
			if !b.options.AllowIndefiniteDurations {
				return nil, fmt.Errorf("workflow has indefinite duration: %w", err)
			}
		} else {
			return nil, fmt.Errorf("failed to calculate deadline: %w", err)
		}
	} else {
		deadlineStr := deadline.String()
		b.wf.Spec.Templates[0].Deadline = &deadlineStr
	}

	if err = validateChaosMeshWorkflowSpec(b.wf.Spec); err != nil {
		return nil, fmt.Errorf("failed to validate workflow: %w", err)
	}

	return b.wf.DeepCopy(), nil
}

func modifyTemplateWithSuffix(cpy *v1alpha1.Template, suffix string) {
	cpy.Name = addOrReplaceSuffix(cpy.Name, suffix)

	if len(cpy.Children) > 0 {
		newChildren := make([]string, len(cpy.Children))
		for i, t := range cpy.Children {
			newChildren[i] = addOrReplaceSuffix(t, suffix)
		}
		cpy.Children = newChildren
	}

	if len(cpy.ConditionalBranches) > 0 {
		newBranches := make([]v1alpha1.ConditionalBranch, len(cpy.ConditionalBranches))
		for i, condition := range cpy.ConditionalBranches {
			newBranches[i] = v1alpha1.ConditionalBranch{
				Target:     addOrReplaceSuffix(condition.Target, suffix),
				Expression: condition.Expression,
			}
		}
		cpy.ConditionalBranches = newBranches
	}
}

func generateSuffix() string {
	id := uuid.New().String()
	return id[len(id)-suffixLength:]
}

func addOrReplaceSuffix(target, suffix string) string {
	if suffixPattern.MatchString(target) {
		return suffixPattern.ReplaceAllString(target, fmt.Sprintf("-%s", suffix))
	}
	return fmt.Sprintf(suffixFormat, target, suffix)
}

// ValidateChaosMeshTemplate validates that a v1alpha1.Template is structurally correct.
func ValidateChaosMeshTemplate(template v1alpha1.Template) error {
	if template.Name == "" {
		return fmt.Errorf("template name required")
	}

	if template.Type == "" {
		return fmt.Errorf("template type required")
	}

	if template.Type == v1alpha1.TypeSerial || template.Type == v1alpha1.TypeParallel {
		if len(template.Children) == 0 {
			return fmt.Errorf("serial and parallel templates must have children")
		}
	}

	if len(template.ConditionalBranches) > 0 && template.Type != v1alpha1.TypeTask {
		return fmt.Errorf("only task templates can have conditional branches")
	}

	if v1alpha1.IsChaosTemplateType(template.Type) && template.EmbedChaos == nil {
		return fmt.Errorf("chaos templates must have an embed chaos")
	}

	if template.Type == v1alpha1.TypeSuspend && template.Deadline == nil {
		return fmt.Errorf("suspend templates must have a deadline")
	}

	if template.Type == v1alpha1.TypeTask && template.Task == nil {
		return fmt.Errorf("task templates must have a task")
	}

	return nil
}

// ValidateChaosMeshWorkflow validates a v1alpha1.Workflow for structural correctness.
func ValidateChaosMeshWorkflow(workflow *v1alpha1.Workflow) error {
	if workflow == nil {
		return errors.New("workflow is nil")
	}
	return validateChaosMeshWorkflowSpec(workflow.Spec)
}

// validateChaosMeshWorkflowSpec validates a v1alpha1.WorkflowSpec for structural correctness.
func validateChaosMeshWorkflowSpec(spec v1alpha1.WorkflowSpec) error {
	if spec.Entry == "" {
		return errEmptyEntryName
	}

	if err := validateChaosMeshTemplates(spec.Templates); err != nil {
		return err
	}

	for i := range spec.Templates {
		if spec.Templates[i].Name == spec.Entry {
			return nil
		}
	}

	return errEntryTemplateNotFound
}

// validateChaosMeshTemplates validates template connections.
func validateChaosMeshTemplates(templates []v1alpha1.Template) error {
	templateNames := make(map[string]struct{}, len(templates))
	for i := range templates {
		if _, exists := templateNames[templates[i].Name]; exists {
			return fmt.Errorf("%w: %s", errDuplicateTemplateName, templates[i].Name)
		}
		templateNames[templates[i].Name] = struct{}{}

		if err := ValidateChaosMeshTemplate(templates[i]); err != nil {
			return fmt.Errorf("failed to validate template %s: %w", templates[i].Name, err)
		}
	}

	for i := range templates {
		for _, child := range templates[i].Children {
			if _, exists := templateNames[child]; !exists {
				return fmt.Errorf("%w: %s references %s", errChildNotFound, templates[i].Name, child)
			}
		}
		for _, branch := range templates[i].ConditionalBranches {
			if _, exists := templateNames[branch.Target]; !exists {
				return fmt.Errorf("%w: %s references %s", errBranchTargetNotFound, templates[i].Name, branch.Target)
			}
		}
	}

	return nil
}
