package chaos

import (
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	"github.com/protocol-security/kurtosis-chaos/value"
)

var (
	ErrEmptyNamespace          = errors.New("empty namespace")
	ErrEmptyPodLabelKey        = errors.New("pod label keys cannot be empty")
	ErrEmptyPodLabelValue      = errors.New("pod label values cannot be empty")
	ErrEmptyPodName            = errors.New("all pod names must not be empty")
	ErrEmptySelector           = errors.New("pod names, labels, or expressions can not be empty")
	ErrValueRequiredForPodMode = errors.New("value required for pod mode")

	// ValueRequiredSelectorModes are selection modes that require a numeric value.
	ValueRequiredSelectorModes = []v1alpha1.SelectorMode{
		v1alpha1.FixedPercentMode,
		v1alpha1.FixedMode,
		v1alpha1.RandomMaxPercentMode,
	}

	DefaultSelectorMode = v1alpha1.AllMode
)

// SelectorConfig allows specifying pod selection via labels, names, or expressions.
// Multiple criteria can be combined (e.g., labels AND names).
type SelectorConfig struct {
	PodLabels      map[string]string                 `json:"pod-labels,omitempty"`
	PodNames       []string                          `json:"pod-names,omitempty"`
	Expressions    []metav1.LabelSelectorRequirement `json:"expressions,omitempty"`
	ContainerNames []string                          `json:"container-names,omitempty"`
	// Mode defines the strategy for selecting pods (e.g., All, Fixed, Percentage).
	// If not specified, defaults to AllMode.
	Mode *v1alpha1.SelectorMode `json:"mode,omitempty"`
	// Value is a numeric value used by certain modes
	// (e.g., count for FixedMode, percentage for FixedPercentMode).
	// Can be either a concrete value or a range for fuzzing.
	Value *value.Value[uint] `json:"value,omitempty"`
}

func (s SelectorConfig) Validate() error {
	if s.Mode != nil {
		if slices.Contains(ValueRequiredSelectorModes, *s.Mode) {
			if s.Value == nil {
				return fmt.Errorf("pod-mode: %s: %w", *s.Mode, ErrValueRequiredForPodMode)
			}
		}
	}

	if len(s.PodLabels) == 0 && len(s.PodNames) == 0 && len(s.Expressions) == 0 {
		return ErrEmptySelector
	}

	for _, podName := range s.PodNames {
		if podName == "" {
			return ErrEmptyPodName
		}
	}

	for labelKey, labelValue := range s.PodLabels {
		if labelValue == "" {
			return ErrEmptyPodLabelValue
		}
		if labelKey == "" {
			return ErrEmptyPodLabelKey
		}
	}

	return nil
}

func (s SelectorConfig) toPodSelector(namespace string) (v1alpha1.PodSelector, error) {
	if err := s.Validate(); err != nil {
		return v1alpha1.PodSelector{}, fmt.Errorf("invalid selector: %w", err)
	}

	modeValue := ""
	if s.Value != nil {
		v := s.Value.Sample()
		modeValue = strconv.FormatUint(uint64(v), 10)
	}

	mode := v1alpha1.AllMode
	if s.Mode != nil {
		mode = *s.Mode
	}

	podSelector := v1alpha1.PodSelector{
		Selector: v1alpha1.PodSelectorSpec{
			GenericSelectorSpec: v1alpha1.GenericSelectorSpec{
				Namespaces: []string{namespace},
			},
		},
		Mode:  mode,
		Value: modeValue,
	}

	if s.PodLabels != nil {
		podSelector.Selector.LabelSelectors = s.PodLabels
	}

	if s.PodNames != nil {
		pods := make(map[string][]string)
		pods[namespace] = s.PodNames
		podSelector.Selector.Pods = pods
	}

	if s.Expressions != nil {
		podSelector.Selector.ExpressionSelectors = s.Expressions
	}

	return podSelector, nil
}

func (s SelectorConfig) toContainerSelector(namespace string) (v1alpha1.ContainerSelector, error) {
	ps, err := s.toPodSelector(namespace)
	if err != nil {
		return v1alpha1.ContainerSelector{}, err
	}

	return v1alpha1.ContainerSelector{
		PodSelector:    ps,
		ContainerNames: s.ContainerNames,
	}, nil
}

// SelectByLabels creates a SelectorConfig targeting pods matching the given labels.
func SelectByLabels(labels map[string]string) SelectorConfig {
	return SelectorConfig{PodLabels: labels}
}

// SelectByNames creates a SelectorConfig targeting pods by name.
func SelectByNames(names ...string) SelectorConfig {
	return SelectorConfig{PodNames: names}
}
