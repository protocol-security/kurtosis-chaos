package chaos

import (
	"errors"
	"fmt"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"

	"github.com/protocol-security/kurtosis-chaos/value"
)

var (
	// Network chaos validation errors
	ErrBandwidthWithOtherActions = errors.New("bandwidth cannot be combined with other actions")
	ErrBandwidthLimitMin         = errors.New("bandwidth limit must be at least 1")
	ErrBandwidthBufferMin        = errors.New("bandwidth buffer must be at least 1")
	ErrNoNetworkAction           = errors.New("no network action specified")
	ErrTcParameterRequired       = errors.New("TcParameter is required for this action")
	// Target selector validation errors
	ErrTargetRequiredForDirection      = errors.New("target-selector required for 'from' or 'both' direction")
	ErrExternalTargetsInvalidDirection = errors.New("external-targets cannot be used with 'from' or 'both' direction")
)

// Bandwidth configures bandwidth limitation using token bucket algorithm.
type Bandwidth struct {
	// Rate is the bandwidth speed limit (supports bit, kbit, mbit, gbit, bps, kbps, mbps, gbps).
	Rate value.Rate `json:"rate"`
	// Limit is the number of bytes that can queue waiting for tokens.
	Limit value.Value[uint32] `json:"limit"`
	// Buffer is the maximum bytes available for instantaneous burst.
	Buffer value.Value[uint32] `json:"buffer"`
	// Peakrate is the maximum bucket depletion rate (optional, for precise millisecond shaping).
	Peakrate *value.Value[uint64] `json:"peakrate,omitempty"`
	// Minburst is the peakrate bucket size (optional, typically set to interface MTU).
	Minburst *value.Value[uint32] `json:"minburst,omitempty"`
}

func (b Bandwidth) Validate() error {
	if b.Limit.Min() < 1 {
		return ErrBandwidthLimitMin
	}
	if b.Buffer.Min() < 1 {
		return ErrBandwidthBufferMin
	}
	return nil
}

// Corrupt configures packet corruption injection.
type Corrupt struct {
	// Corrupt is the percentage of packets to corrupt.
	Corrupt value.Percent `json:"corrupt"`
	// Correlation controls corruption correlation between consecutive packets (optional, default: 0).
	Correlation *value.Percent `json:"correlation,omitempty"`
}

// Delay configures network latency injection.
type Delay struct {
	// Latency is the base delay duration added to packets.
	Latency value.Duration `json:"latency"`
	// Jitter is the random variation range for latency (optional, default: 0ms).
	Jitter *value.Duration `json:"jitter,omitempty"`
	// Correlation controls delay correlation between consecutive packets (optional, default: 0).
	Correlation *value.Percent `json:"correlation,omitempty"`
}

// Duplicate configures packet duplication injection.
type Duplicate struct {
	// Duplicate is the percentage of packets to duplicate.
	Duplicate value.Percent `json:"duplicate"`
	// Correlation controls duplication correlation between consecutive packets (optional, default: 0).
	Correlation *value.Percent `json:"correlation,omitempty"`
}

// Loss configures packet loss injection.
type Loss struct {
	// Loss is the percentage of packets to drop.
	Loss value.Percent `json:"loss"`
	// Correlation controls loss correlation between consecutive packets (optional, default: 0).
	Correlation *value.Percent `json:"correlation,omitempty"`
}

// Partition is a marker type indicating network partition action.
// Partition requires a TargetSelector to specify which pods to isolate.
type Partition struct{}

// NetworkConfig configures network chaos for YAML-based workflows with fuzzing support.
//
// Supports Value types in action fields (Bandwidth, Delay, Loss, Corrupt, Duplicate, Partition)
// enabling runtime parameter randomization. Exactly one action must be specified.
//
// # Target Selector Requirements
//
// The TargetSelector requirement depends on the action and direction:
//
// For Partition: TargetSelector is always optional. When nil, the partition affects
// traffic to/from all other pods.
//
// For non-partition actions (Delay, Loss, Corrupt, Duplicate, Bandwidth):
//   - direction=to: TargetSelector is optional
//   - direction=from or direction=both: TargetSelector is REQUIRED
//
// ExternalTargets cannot be used with direction=from or direction=both for non-partition actions.
type NetworkConfig struct {
	// Direction of traffic to affect (To, From, Both).
	Direction v1alpha1.Direction `json:"direction"`
	// ImpactSelector specifies which pods to apply the Embedder to.
	ImpactSelector SelectorConfig `json:"impact-selector"`
	// TargetSelector specifies which pods are targeted by the Embedder. (optional based on action).
	TargetSelector *SelectorConfig `json:"target-selector,omitempty"`
	// ImpactDevice is the network interface on the source pods to apply the Embedder to (optional).
	ImpactDevice *string `json:"impact-device,omitempty"`
	// TargetDevice is the network interface on the target pods (optional).
	TargetDevice *string `json:"target-device,omitempty"`
	// ExternalTargets is a list of external IP addresses or CIDRs to target (optional).
	ExternalTargets []string `json:"external-targets,omitempty"`
	// RemoteCluster targets a remote cluster for cross-cluster chaos (optional).
	RemoteCluster *string `json:"remote-cluster,omitempty"`

	// Action configurations - exactly one must be set.
	Bandwidth *Bandwidth `json:"bandwidth,omitempty"`
	Corrupt   *Corrupt   `json:"corrupt,omitempty"`
	Delay     *Delay     `json:"delay,omitempty"`
	Duplicate *Duplicate `json:"duplicate,omitempty"`
	Loss      *Loss      `json:"loss,omitempty"`
	Partition *Partition `json:"partition,omitempty"`
}

func (n NetworkConfig) Validate() error {
	if err := n.ImpactSelector.Validate(); err != nil {
		return fmt.Errorf("invalid impact selector: %w", err)
	}

	if n.TargetSelector != nil {
		if err := n.TargetSelector.Validate(); err != nil {
			return fmt.Errorf("invalid target selector: %w", err)
		}
	}

	numActions := 0

	if n.Bandwidth != nil {
		numActions++
		if err := n.Bandwidth.Validate(); err != nil {
			return fmt.Errorf("invalid bandwidth: %w", err)
		}
	}
	if n.Corrupt != nil {
		numActions++
	}
	if n.Delay != nil {
		numActions++
	}
	if n.Duplicate != nil {
		numActions++
	}
	if n.Loss != nil {
		numActions++
	}
	if n.Partition != nil {
		numActions++
	}

	if numActions == 0 {
		return ErrNoNetworkAction
	}

	if numActions > 1 && n.Bandwidth != nil {
		return ErrBandwidthWithOtherActions
	}

	isPartition := n.Partition != nil
	needsTarget := n.Direction == v1alpha1.From || n.Direction == v1alpha1.Both

	if !isPartition && needsTarget && n.TargetSelector == nil {
		return ErrTargetRequiredForDirection
	}

	if !isPartition && needsTarget && len(n.ExternalTargets) > 0 {
		return ErrExternalTargetsInvalidDirection
	}

	return nil
}

func (NetworkConfig) ChaosType() v1alpha1.TemplateType {
	return v1alpha1.TypeNetworkChaos
}

func (n NetworkConfig) EmbedChaos(namespace string) (*v1alpha1.EmbedChaos, error) {
	if err := n.Validate(); err != nil {
		return nil, fmt.Errorf("invalid network chaos: %w", err)
	}

	podSelector, err := n.ImpactSelector.toPodSelector(namespace)
	if err != nil {
		return nil, fmt.Errorf("failed to create pod selector: %w", err)
	}

	spec := &v1alpha1.NetworkChaosSpec{
		PodSelector: podSelector,
		Direction:   n.Direction,
	}

	if err := applyNetworkAction(spec, &n); err != nil {
		return nil, err
	}

	if err := applyNetworkOptions(spec, &n, namespace); err != nil {
		return nil, err
	}

	if n.RemoteCluster != nil {
		spec.RemoteCluster = *n.RemoteCluster
	}

	return &v1alpha1.EmbedChaos{NetworkChaos: spec}, nil
}

func applyNetworkAction(spec *v1alpha1.NetworkChaosSpec, n *NetworkConfig) error {
	actionCount := 0

	if n.Bandwidth != nil {
		applyBandwidth(spec, n.Bandwidth)
		actionCount++
	}

	if n.Corrupt != nil {
		applyCorrupt(spec, n.Corrupt)
		actionCount++
	}

	if n.Delay != nil {
		applyDelay(spec, n.Delay)
		actionCount++
	}

	if n.Duplicate != nil {
		applyDuplicate(spec, n.Duplicate)
		actionCount++
	}

	if n.Loss != nil {
		applyLoss(spec, n.Loss)
		actionCount++
	}

	if n.Partition != nil {
		spec.Action = v1alpha1.PartitionAction
		actionCount++
	}

	if actionCount == 0 {
		return fmt.Errorf("invalid network chaos: no TC action specified")
	}

	if actionCount > 1 {
		if n.Bandwidth != nil {
			return fmt.Errorf("cannot specify both Bandwidth and other TC actions")
		}
		spec.Action = v1alpha1.NetemAction
	}

	return nil
}

func applyBandwidth(spec *v1alpha1.NetworkChaosSpec, b *Bandwidth) {
	spec.Action = v1alpha1.BandwidthAction
	spec.Bandwidth = &v1alpha1.BandwidthSpec{
		Rate:   b.Rate.String(),
		Limit:  b.Limit.Sample(),
		Buffer: b.Buffer.Sample(),
	}

	if b.Peakrate != nil {
		pr := b.Peakrate.Sample()
		spec.Bandwidth.Peakrate = &pr
	}

	if b.Minburst != nil {
		mb := b.Minburst.Sample()
		spec.Bandwidth.Minburst = &mb
	}
}

func applyCorrupt(spec *v1alpha1.NetworkChaosSpec, c *Corrupt) {
	spec.Action = v1alpha1.CorruptAction
	spec.Corrupt = &v1alpha1.CorruptSpec{
		Corrupt: c.Corrupt.Base(),
	}

	if c.Correlation != nil {
		spec.Corrupt.Correlation = c.Correlation.Base()
	}
}

func applyDelay(spec *v1alpha1.NetworkChaosSpec, d *Delay) {
	latency := d.Latency.Sample()

	spec.Action = v1alpha1.DelayAction
	spec.Delay = &v1alpha1.DelaySpec{
		Latency: latency.String(),
	}

	if d.Jitter != nil {
		jitter := d.Jitter.Sample()
		spec.Delay.Jitter = jitter.String()
	}

	if d.Correlation != nil {
		spec.Delay.Correlation = d.Correlation.Base()
	}
}

func applyDuplicate(spec *v1alpha1.NetworkChaosSpec, d *Duplicate) {
	spec.Action = v1alpha1.DuplicateAction
	spec.Duplicate = &v1alpha1.DuplicateSpec{
		Duplicate: d.Duplicate.Base(),
	}

	if d.Correlation != nil {
		spec.Duplicate.Correlation = d.Correlation.Base()
	}
}

func applyLoss(spec *v1alpha1.NetworkChaosSpec, l *Loss) {
	spec.Action = v1alpha1.LossAction
	spec.Loss = &v1alpha1.LossSpec{
		Loss: l.Loss.Base(),
	}

	if l.Correlation != nil {
		spec.Loss.Correlation = l.Correlation.Base()
	}
}

func (n *NetworkConfig) asFault(dur value.Duration) FaultConfig {
	return FaultConfig{Duration: &dur, Network: n}
}

// NewNetworkDelay creates a NetworkConfig configured for latency injection.
func NewNetworkDelay(sel SelectorConfig, dir v1alpha1.Direction, d Delay) *NetworkConfig {
	return &NetworkConfig{ImpactSelector: sel, Direction: dir, Delay: &d}
}

// NewNetworkLoss creates a NetworkConfig configured for packet loss.
func NewNetworkLoss(sel SelectorConfig, dir v1alpha1.Direction, l Loss) *NetworkConfig {
	return &NetworkConfig{ImpactSelector: sel, Direction: dir, Loss: &l}
}

// NewNetworkCorrupt creates a NetworkConfig configured for packet corruption.
func NewNetworkCorrupt(sel SelectorConfig, dir v1alpha1.Direction, c Corrupt) *NetworkConfig {
	return &NetworkConfig{ImpactSelector: sel, Direction: dir, Corrupt: &c}
}

// NewNetworkDuplicate creates a NetworkConfig configured for packet duplication.
func NewNetworkDuplicate(sel SelectorConfig, dir v1alpha1.Direction, d Duplicate) *NetworkConfig {
	return &NetworkConfig{ImpactSelector: sel, Direction: dir, Duplicate: &d}
}

// NewNetworkBandwidth creates a NetworkConfig configured for bandwidth throttling.
func NewNetworkBandwidth(sel SelectorConfig, dir v1alpha1.Direction, b Bandwidth) *NetworkConfig {
	return &NetworkConfig{ImpactSelector: sel, Direction: dir, Bandwidth: &b}
}

// NewNetworkPartition creates a NetworkConfig configured for network isolation.
func NewNetworkPartition(sel SelectorConfig, dir v1alpha1.Direction) *NetworkConfig {
	return &NetworkConfig{
		ImpactSelector: sel, Direction: dir, Partition: &Partition{},
	}
}

func (n *NetworkConfig) WithTarget(sel SelectorConfig) *NetworkConfig {
	n.TargetSelector = &sel
	return n
}

func (n *NetworkConfig) WithExternalTargets(targets ...string) *NetworkConfig {
	n.ExternalTargets = targets
	return n
}

func (n *NetworkConfig) WithImpactDevice(dev string) *NetworkConfig {
	n.ImpactDevice = &dev
	return n
}

func (n *NetworkConfig) WithTargetDevice(dev string) *NetworkConfig {
	n.TargetDevice = &dev
	return n
}

func (n *NetworkConfig) WithRemoteCluster(name string) *NetworkConfig {
	n.RemoteCluster = &name
	return n
}

// NewDelay creates a Delay with the given base latency.
func NewDelay(latency value.Duration) Delay {
	return Delay{Latency: latency}
}

// WithJitter sets the random variation range for latency.
func (d Delay) WithJitter(j value.Duration) Delay {
	d.Jitter = &j
	return d
}

// WithCorrelation sets delay correlation between consecutive packets.
func (d Delay) WithCorrelation(c value.Percent) Delay {
	d.Correlation = &c
	return d
}

// NewLoss creates a Loss with the given drop percentage.
func NewLoss(loss value.Percent) Loss {
	return Loss{Loss: loss}
}

// WithCorrelation sets loss correlation between consecutive packets.
func (l Loss) WithCorrelation(c value.Percent) Loss {
	l.Correlation = &c
	return l
}

// NewCorrupt creates a Corrupt with the given corruption percentage.
func NewCorrupt(corrupt value.Percent) Corrupt {
	return Corrupt{Corrupt: corrupt}
}

// WithCorrelation sets corruption correlation between consecutive packets.
func (c Corrupt) WithCorrelation(corr value.Percent) Corrupt {
	c.Correlation = &corr
	return c
}

// NewDuplicate creates a Duplicate with the given duplication percentage.
func NewDuplicate(dup value.Percent) Duplicate {
	return Duplicate{Duplicate: dup}
}

// WithCorrelation sets duplication correlation between consecutive packets.
func (d Duplicate) WithCorrelation(c value.Percent) Duplicate {
	d.Correlation = &c
	return d
}

// NewBandwidth creates a Bandwidth with the required rate, limit, and buffer.
func NewBandwidth(rate value.Rate, limit, buffer value.Value[uint32]) Bandwidth {
	return Bandwidth{Rate: rate, Limit: limit, Buffer: buffer}
}

// WithPeakrate sets the maximum bucket depletion rate.
func (b Bandwidth) WithPeakrate(pr value.Value[uint64]) Bandwidth {
	b.Peakrate = &pr
	return b
}

// WithMinburst sets the peakrate bucket size.
func (b Bandwidth) WithMinburst(mb value.Value[uint32]) Bandwidth {
	b.Minburst = &mb
	return b
}

func applyNetworkOptions(cmSpec *v1alpha1.NetworkChaosSpec, spec *NetworkConfig, ns string) error {
	if spec.TargetSelector != nil {
		podSelector, err := spec.TargetSelector.toPodSelector(ns)
		if err != nil {
			return fmt.Errorf("failed to create target pod selector: %w", err)
		}
		cmSpec.Target = &podSelector
	}

	if spec.ImpactDevice != nil {
		cmSpec.Device = *spec.ImpactDevice
	}

	if spec.TargetDevice != nil {
		cmSpec.TargetDevice = *spec.TargetDevice
	}

	if len(spec.ExternalTargets) > 0 {
		cmSpec.ExternalTargets = spec.ExternalTargets
	}

	return nil
}
