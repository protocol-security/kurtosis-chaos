package workflow

import (
	"errors"
	"fmt"
	"time"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
)

var (
	// ErrIndefiniteDuration is returned by CalculateDeadline when a workflow contains a template
	// without a deadline and its ancestors also lack deadlines.
	ErrIndefiniteDuration = errors.New("workflow has indefinite duration")

	// ErrCyclicDependency is returned by CalculateDeadline when template children form a cycle.
	ErrCyclicDependency = errors.New("workflow contains cyclic template dependencies")
)

// CalculateDeadline computes the total deadline for a set of templates starting from the entry
// template. Returns ErrIndefiniteDuration if any non-control-flow template lacks a deadline
// without an ancestor deadline. Returns ErrCyclicDependency if template children form a cycle.
func CalculateDeadline(templates []v1alpha1.Template, entryTemplateName string) (time.Duration, error) {
	templateMap := make(map[string]*v1alpha1.Template)
	for i := range templates {
		templateMap[templates[i].Name] = &templates[i]
	}

	visiting := make(map[string]bool)

	var calculate func(string, bool) (time.Duration, error)
	calculate = func(name string, ancestorHasDeadline bool) (time.Duration, error) {
		if visiting[name] {
			return 0, fmt.Errorf("%w: template %q", ErrCyclicDependency, name)
		}

		template, exists := templateMap[name]
		if !exists {
			return 0, fmt.Errorf("template %q not found", name)
		}

		visiting[name] = true
		defer func() { visiting[name] = false }()

		if template.Deadline != nil {
			duration, err := time.ParseDuration(*template.Deadline)
			if err != nil {
				return 0, fmt.Errorf("failed to parse deadline %q: %w", *template.Deadline, err)
			}
			return duration, nil
		}

		isControlFlow := template.Type == v1alpha1.TypeSerial || template.Type == v1alpha1.TypeParallel

		if !isControlFlow {
			if !ancestorHasDeadline {
				return 0, ErrIndefiniteDuration
			}
			return 0, nil
		}

		var accumulated time.Duration

		for _, childName := range template.Children {
			childDuration, err := calculate(childName, ancestorHasDeadline)
			if err != nil {
				return 0, err
			}

			if template.Type == v1alpha1.TypeSerial {
				accumulated += childDuration
			} else if childDuration > accumulated {
				accumulated = childDuration
			}
		}

		return accumulated, nil
	}

	return calculate(entryTemplateName, false)
}

// hasTaskTemplate returns true if any template is a Task type.
func hasTaskTemplate(templates []v1alpha1.Template) bool {
	for i := range templates {
		if templates[i].Type == v1alpha1.TypeTask {
			return true
		}
	}
	return false
}

// hasIndefiniteDuration returns true if the workflow would run indefinitely. Cycles with Task
// templates return an error since ConditionalBranches could break the cycle.
func hasIndefiniteDuration(templates []v1alpha1.Template, entryTemplate string) (bool, error) {
	_, err := CalculateDeadline(templates, entryTemplate)
	if err != nil {
		if errors.Is(err, ErrIndefiniteDuration) {
			return true, nil
		}
		if errors.Is(err, ErrCyclicDependency) {
			if !hasTaskTemplate(templates) {
				// Cycle without Tasks = indefinite loop
				return true, nil
			}
			return false, err
		}
		return false, err
	}
	return false, nil
}
