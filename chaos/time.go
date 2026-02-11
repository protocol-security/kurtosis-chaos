package chaos

import (
	"errors"
	"fmt"
	"slices"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"

	"github.com/protocol-security/kurtosis-chaos/value"
)

var (
	ErrInvalidClockID = errors.New("invalid clock id")

	// ValidClockIDs lists the valid clock IDs that can be affected by TimeConfig.
	// These correspond to the clocks available in the Linux kernel.
	ValidClockIDs = []string{
		"CLOCK_REALTIME",
		"CLOCK_MONOTONIC",
		"CLOCK_PROCESS_CPUTIME_ID",
		"CLOCK_THREAD_CPUTIME_ID",
		"CLOCK_MONOTONIC_RAW",
		"CLOCK_REALTIME_COARSE",
		"CLOCK_MONOTONIC_COARSE",
		"CLOCK_BOOTTIME",
		"CLOCK_REALTIME_ALARM",
		"CLOCK_BOOTTIME_ALARM",
	}

	// DefaultClockIDs is the default set of clock IDs used by TimeConfig if not specified.
	// Chaos Mesh defaults to affecting CLOCK_REALTIME.
	DefaultClockIDs = []string{"CLOCK_REALTIME"}
)

// TimeConfig configures time chaos for YAML-based workflows with fuzzing support.
//
// Supports Duration for the TimeOffset field enabling runtime parameter randomization.
type TimeConfig struct {
	// ImpactSelector specifies which pods to affect.
	ImpactSelector SelectorConfig `json:"impact-selector"`
	// TimeOffset is the time shift (e.g., "300ms", "-1.5h", "2h45m").
	// Positive shifts time forward.
	TimeOffset value.Duration `json:"time-offset"`
	// ClockIDs specifies which clocks to affect (optional, default: ["CLOCK_REALTIME"]).
	ClockIDs []string `json:"clock-ids,omitempty"`

	// RemoteCluster targets a remote cluster for cross-cluster chaos (optional).
	RemoteCluster *string `json:"remote-cluster,omitempty"`
}

func (t *TimeConfig) asFault(dur value.Duration) FaultConfig {
	return FaultConfig{Duration: &dur, Time: t}
}

// NewTimeSkew creates a TimeConfig configured for clock skew injection.
func NewTimeSkew(sel SelectorConfig, offset value.Duration) *TimeConfig {
	return &TimeConfig{ImpactSelector: sel, TimeOffset: offset}
}

func (t *TimeConfig) WithClockIDs(ids ...string) *TimeConfig {
	t.ClockIDs = ids
	return t
}

func (t *TimeConfig) WithRemoteCluster(name string) *TimeConfig {
	t.RemoteCluster = &name
	return t
}

func (t TimeConfig) Validate() error {
	if err := t.ImpactSelector.Validate(); err != nil {
		return fmt.Errorf("invalid impact selector: %w", err)
	}

	for _, id := range t.ClockIDs {
		if !slices.Contains(ValidClockIDs, id) {
			return fmt.Errorf("invalid clock ID: %s", id)
		}
	}

	return nil
}

func (TimeConfig) ChaosType() v1alpha1.TemplateType {
	return v1alpha1.TypeTimeChaos
}

func (t TimeConfig) EmbedChaos(namespace string) (*v1alpha1.EmbedChaos, error) {
	if err := t.Validate(); err != nil {
		return nil, fmt.Errorf("invalid time chaos: %w", err)
	}

	containerSelector, err := t.ImpactSelector.toContainerSelector(namespace)
	if err != nil {
		return nil, fmt.Errorf("failed to create container selector: %w", err)
	}

	timeOffset := t.TimeOffset.Sample()

	clockIDs := DefaultClockIDs
	if len(t.ClockIDs) > 0 {
		for _, id := range t.ClockIDs {
			if !slices.Contains(ValidClockIDs, id) {
				return nil, ErrInvalidClockID
			}
		}
		clockIDs = t.ClockIDs
	}

	spec := &v1alpha1.TimeChaosSpec{
		ContainerSelector: containerSelector,
		TimeOffset:        timeOffset.String(),
		ClockIds:          clockIDs,
	}

	if t.RemoteCluster != nil {
		spec.RemoteCluster = *t.RemoteCluster
	}

	return &v1alpha1.EmbedChaos{TimeChaos: spec}, nil
}
