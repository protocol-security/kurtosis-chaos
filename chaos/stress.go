package chaos

import (
	"errors"
	"fmt"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"

	"github.com/protocol-security/kurtosis-chaos/value"
)

var (
	ErrNoStressorsDefined = errors.New("at least one stressor must be defined")
	ErrOOMScoreAdjRange   = errors.New("OOM score adj must be between -1000 and 1000")
	ErrWorkersRange       = errors.New("workers must be between 1 and 8192")
)

// CPUStress configures CPU stress using stress-ng.
type CPUStress struct {
	// Workers is the number of CPU workers (1-8192).
	Workers value.Value[uint] `json:"workers"`
	// LoadPercent is CPU load per worker, 0=sleep, 100=full load.
	LoadPercent value.Percent `json:"load-percent"`
	// Options are additional stress-ng command flags (optional).
	Options []string `json:"options,omitempty"`
}

func (c CPUStress) Validate() error {
	if c.Workers.Min() < 1 || c.Workers.Max() > 8192 {
		return ErrWorkersRange
	}
	return nil
}

// MemoryStress configures memory stress using stress-ng.
type MemoryStress struct {
	// Workers is the number of memory workers (1-8192).
	Workers value.Value[uint] `json:"workers"`
	// LoadPercent is the percentage of total available memory to consume.
	LoadPercent value.Percent `json:"load-percent"`
	// OOMScoreAdj adjusts OOM killer priority, range: -1000 to 1000 (optional, default: 0).
	OOMScoreAdj *value.Value[int] `json:"oom-score-adj,omitempty"`
	// Options are additional stress-ng command flags (optional).
	Options []string `json:"options,omitempty"`
}

func (m MemoryStress) Validate() error {
	if m.Workers.Min() < 1 || m.Workers.Max() > 8192 {
		return ErrWorkersRange
	}
	if m.OOMScoreAdj != nil {
		if m.OOMScoreAdj.Min() < -1000 || m.OOMScoreAdj.Max() > 1000 {
			return ErrOOMScoreAdjRange
		}
	}
	return nil
}

// StressConfig configures stress chaos for YAML-based workflows with fuzzing support.
//
// Supports Value types in CPU and Memory stressor fields enabling runtime parameter
// randomization. At least one stressor (CPU, Memory, or StressNGStressors) must be specified.
type StressConfig struct {
	// ImpactSelector specifies which pods to stress.
	ImpactSelector SelectorConfig `json:"impact-selector"`

	// Action configurations - exactly one must be set.
	// CPU applies CPU stress to the selected pods.
	CPU *CPUStress `json:"cpu,omitempty"`
	// Memory applies memory stress to the selected pods.
	Memory *MemoryStress `json:"memory,omitempty"`
	// StressNGStressors is the raw stress-ng stressor configuration string (optional).
	StressNGStressors *string `json:"stressng-stressors,omitempty"`

	// RemoteCluster targets a remote cluster for cross-cluster chaos (optional).
	RemoteCluster *string `json:"remote-cluster,omitempty"`
}

func (s *StressConfig) asFault(dur value.Duration) FaultConfig {
	return FaultConfig{Duration: &dur, Stress: s}
}

// NewStressCPU creates a StressConfig configured for CPU stress.
func NewStressCPU(sel SelectorConfig, cpu CPUStress) *StressConfig {
	return &StressConfig{ImpactSelector: sel, CPU: &cpu}
}

// NewStressMemory creates a StressConfig configured for memory stress.
func NewStressMemory(sel SelectorConfig, mem MemoryStress) *StressConfig {
	return &StressConfig{ImpactSelector: sel, Memory: &mem}
}

// NewStressCPUMemory creates a StressConfig configured for both CPU and memory stress.
func NewStressCPUMemory(sel SelectorConfig, cpu CPUStress, mem MemoryStress) *StressConfig {
	return &StressConfig{ImpactSelector: sel, CPU: &cpu, Memory: &mem}
}

func (s *StressConfig) WithStressNG(stressors string) *StressConfig {
	s.StressNGStressors = &stressors
	return s
}

func (s *StressConfig) WithRemoteCluster(name string) *StressConfig {
	s.RemoteCluster = &name
	return s
}

func (s StressConfig) Validate() error {
	if err := s.ImpactSelector.Validate(); err != nil {
		return fmt.Errorf("invalid impact selector: %w", err)
	}

	if s.Memory == nil && s.CPU == nil {
		return fmt.Errorf("invalid stressor specs: %w", ErrNoStressorsDefined)
	}

	if s.Memory != nil {
		if err := s.Memory.Validate(); err != nil {
			return fmt.Errorf("invalid memory stress spec: %w", err)
		}
	}

	if s.CPU != nil {
		if err := s.CPU.Validate(); err != nil {
			return fmt.Errorf("invalid CPU stress spec: %w", err)
		}
	}

	return nil
}

func (s StressConfig) ChaosType() v1alpha1.TemplateType {
	return v1alpha1.TypeStressChaos
}

func (s StressConfig) EmbedChaos(namespace string) (*v1alpha1.EmbedChaos, error) {
	if err := s.Validate(); err != nil {
		return nil, fmt.Errorf("invalid stress chaos: %w", err)
	}

	containerSelector, err := s.ImpactSelector.toContainerSelector(namespace)
	if err != nil {
		return nil, fmt.Errorf("failed to create container selector: %w", err)
	}

	stressors := &v1alpha1.Stressors{}

	if s.CPU != nil {
		applyCPUStressor(stressors, *s.CPU)
	}

	if s.Memory != nil {
		applyMemoryStressor(stressors, *s.Memory)
	}

	if s.CPU == nil && s.Memory == nil {
		return nil, ErrNoStressorsDefined
	}

	embedChaos := &v1alpha1.EmbedChaos{
		StressChaos: &v1alpha1.StressChaosSpec{
			ContainerSelector: containerSelector,
			Stressors:         stressors,
		},
	}

	if s.StressNGStressors != nil {
		embedChaos.StressChaos.StressngStressors = *s.StressNGStressors
	}

	if s.RemoteCluster != nil {
		embedChaos.StressChaos.RemoteCluster = *s.RemoteCluster
	}

	return embedChaos, nil
}

//nolint:gosec // validated 1-8192 in CPUStress.Validate()
func applyCPUStressor(stressors *v1alpha1.Stressors, cpu CPUStress) {
	loadInt := int(cpu.LoadPercent.Sample()) //nolint:gosec // validated 0-100
	stressors.CPUStressor = &v1alpha1.CPUStressor{
		Stressor: v1alpha1.Stressor{Workers: int(cpu.Workers.Sample())},
		Load:     &loadInt,
		Options:  cpu.Options,
	}
}

//nolint:gosec // validated 1-8192 in MemoryStress.Validate()
func applyMemoryStressor(stressors *v1alpha1.Stressors, mem MemoryStress) {
	stressors.MemoryStressor = &v1alpha1.MemoryStressor{
		Stressor: v1alpha1.Stressor{Workers: int(mem.Workers.Sample())},
		Size:     mem.LoadPercent.String(),
		Options:  mem.Options,
	}

	if mem.OOMScoreAdj != nil {
		stressors.MemoryStressor.OOMScoreAdj = mem.OOMScoreAdj.Sample()
	}
}
