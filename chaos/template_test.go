package chaos

import (
	"os"
	"testing"
	"time"

	"github.com/protocol-security/kurtosis-chaos/value"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/util/json"
	"sigs.k8s.io/yaml"
)

var (
	testNamespace    = "test-namespace"
	testImpactLabels = map[string]string{"test-label-1": "test-value-1"}
	testTargetLabels = map[string]string{"test-label-2": "test-value-2"}

	testIOVolumePath = "/var/test"
	testIOPath       = "/var/test/*"

	testNetworkDirection = v1alpha1.Both

	// Pre-generated templates using the chaos-mesh dashboard (tweaked values)
	testStressCPUTemplatePath        = "testdata/templates/stress-cpu-template.yaml"
	testStressMemoryTemplatePath     = "testdata/templates/stress-memory-template.yaml"
	testPodKillTemplatePath          = "testdata/templates/pod-kill-template.yaml"
	testPodFailureTemplatePath       = "testdata/templates/pod-failure-template.yaml"
	testIOFaultTemplatePath          = "testdata/templates/io-fault-template.yaml"
	testIOLatencyTemplatePath        = "testdata/templates/io-latency-template.yaml"
	testTimeSkewTemplatePath         = "testdata/templates/time-skew-template.yaml"
	testNetworkDelayTemplatePath     = "testdata/templates/network-delay-template.yaml"
	testNetworkLossTemplatePath      = "testdata/templates/network-loss-template.yaml"
	testNetworkCorruptTemplatePath   = "testdata/templates/network-corrupt-template.yaml"
	testNetworkDuplicateTemplatePath = "testdata/templates/network-duplicate-template.yaml"
	testNetworkBandwidthTemplatePath = "testdata/templates/network-bandwidth-template.yaml"
	testNetworkPartitionTemplatePath = "testdata/templates/network-partition-template.yaml"

	// Pre-generated template specs that match the pre-generated templates
	testStressCPUTemplateSpecPath        = "testdata/template-specs/stress-cpu-template.yaml"
	testStressMemoryTemplateSpecPath     = "testdata/template-specs/stress-memory-template.yaml"
	testPodKillTemplateSpecPath          = "testdata/template-specs/pod-kill-template.yaml"
	testPodFailureTemplateSpecPath       = "testdata/template-specs/pod-failure-template.yaml"
	testIOFaultTemplateSpecPath          = "testdata/template-specs/io-fault-template.yaml"
	testIOLatencyTemplateSpecPath        = "testdata/template-specs/io-latency-template.yaml"
	testTimeSkewTemplateSpecPath         = "testdata/template-specs/time-skew-template.yaml"
	testNetworkDelayTemplateSpecPath     = "testdata/template-specs/network-delay-template.yaml"
	testNetworkLossTemplateSpecPath      = "testdata/template-specs/network-loss-template.yaml"
	testNetworkCorruptTemplateSpecPath   = "testdata/template-specs/network-corrupt-template.yaml"
	testNetworkDuplicateTemplateSpecPath = "testdata/template-specs/network-duplicate-template.yaml"
	testNetworkBandwidthTemplateSpecPath = "testdata/template-specs/network-bandwidth-template.yaml"
	testNetworkPartitionTemplateSpecPath = "testdata/template-specs/network-partition-template.yaml"
)

func getTemplateFromPath(t *testing.T, path string) v1alpha1.Template {
	template := v1alpha1.Template{}
	oracleBytes, err := os.ReadFile(path) //nolint:gosec // Test fixture paths are safe
	require.NoError(t, err)
	require.NoError(t, yaml.Unmarshal(oracleBytes, &template))
	return template
}

// templateTestCase defines a test case for the template API.
// It tests unmarshalling, programmatic config construction, and NewChaosTemplate paths.
type templateTestCase struct {
	name string
	// oraclePath is the v1alpha1.Template we expect to produce
	oraclePath string
	// templateSpecPath is a TemplateConfig YAML to unmarshal
	templateSpecPath string
	// templateConfig creates a TemplateConfig via the Go API
	templateConfig func() TemplateConfig
	// embedder creates an Embedder for the NewChaosTemplate path
	embedder func() Embedder
}

var (
	testTemplateDurationAPI   = value.NewDuration(1 * time.Second)
	testStressWorkersAPI      = value.NewValue(uint(1))
	testStressAmountAPI       = mustNewPercent(25)
	testPodKillGracePeriodAPI = value.NewDuration(60 * time.Second)

	testIOLatencyAPI  = value.NewDuration(100 * time.Millisecond)
	testIOErrnoAPI    = mustNewOptions([]uint32{5})
	testIOPercentAPI  = mustNewPercent(50)
	testTimeOffsetAPI = value.NewDuration(-5 * time.Minute)
	testClockIDs      = []string{"CLOCK_REALTIME"}

	testNetworkBandwidthLimitAPI    = value.NewValue(uint32(1))
	testNetworkBandwidthBufferAPI   = value.NewValue(uint32(1))
	testNetworkLatencyAPI           = value.NewDuration(2 * time.Millisecond)
	testNetworkJitterAPI            = value.NewDuration(1 * time.Millisecond)
	testNetworkCorrelationAPI       = mustNewPercent(50)
	testNetworkCorruptionPercentAPI = mustNewPercent(50)
	testNetworkDuplicatePercentAPI  = mustNewPercent(50)
	testNetworkLossAPI              = mustNewPercent(50)
	testNetworkBandwidthRateAPI     = mustNewRate(1, value.Mbps)

	testImpactSelector = SelectorConfig{PodLabels: testImpactLabels}
	testTargetSelector = SelectorConfig{PodLabels: testTargetLabels}
)

func mustNewPercent(p uint) value.Percent {
	percent, err := value.NewPercent(p)
	if err != nil {
		panic(err)
	}
	return percent
}

func mustNewRate(base uint, unit value.RateUnit) value.Rate {
	rate, err := value.NewRate(base, unit)
	if err != nil {
		panic(err)
	}
	return rate
}

func mustNewOptions[T any](opts []T) value.Options[T] {
	options, err := value.NewOptions(opts)
	if err != nil {
		panic(err)
	}
	return options
}

func newStressCPUTemplate() TemplateConfig {
	return NewTemplateConfig("stress-cpu-template", testTemplateDurationAPI,
		NewStressCPU(testImpactSelector, CPUStress{
			Workers: testStressWorkersAPI, LoadPercent: testStressAmountAPI,
		}),
	)
}

func newStressMemoryTemplate() TemplateConfig {
	return NewTemplateConfig("stress-memory-template", testTemplateDurationAPI,
		NewStressMemory(testImpactSelector, MemoryStress{
			Workers: testStressWorkersAPI, LoadPercent: testStressAmountAPI,
		}),
	)
}

func newPodKillTemplate() TemplateConfig {
	return NewTemplateConfig("pod-kill-template", testTemplateDurationAPI,
		NewPodKill(testImpactSelector, testPodKillGracePeriodAPI),
	)
}

func newPodFailureTemplate() TemplateConfig {
	return NewTemplateConfig("pod-failure-template", testTemplateDurationAPI,
		NewPodFailure(testImpactSelector),
	)
}

func newIOFaultTemplate() TemplateConfig {
	return NewTemplateConfig("io-fault-template", testTemplateDurationAPI,
		NewIOFault(testImpactSelector, testIOVolumePath, IOErrno{ErrNo: testIOErrnoAPI}).
			WithPath(testIOPath).WithPercent(testIOPercentAPI),
	)
}

func newIOLatencyTemplate() TemplateConfig {
	return NewTemplateConfig("io-latency-template", testTemplateDurationAPI,
		NewIOLatency(testImpactSelector, testIOVolumePath, IOLatency{Delay: testIOLatencyAPI}).
			WithPath(testIOPath).WithPercent(testIOPercentAPI),
	)
}

func newTimeSkewTemplate() TemplateConfig {
	return NewTemplateConfig("time-skew-template", testTemplateDurationAPI,
		NewTimeSkew(testImpactSelector, testTimeOffsetAPI).WithClockIDs(testClockIDs...),
	)
}

func newNetworkDelayTemplate() TemplateConfig {
	return NewTemplateConfig("network-delay-template", testTemplateDurationAPI,
		NewNetworkDelay(testImpactSelector, testNetworkDirection,
			NewDelay(testNetworkLatencyAPI).
				WithJitter(testNetworkJitterAPI).
				WithCorrelation(testNetworkCorrelationAPI),
		).WithTarget(testTargetSelector),
	)
}

func newNetworkLossTemplate() TemplateConfig {
	return NewTemplateConfig("network-loss-template", testTemplateDurationAPI,
		NewNetworkLoss(testImpactSelector, testNetworkDirection,
			NewLoss(testNetworkLossAPI).WithCorrelation(testNetworkCorrelationAPI),
		).WithTarget(testTargetSelector),
	)
}

func newNetworkCorruptTemplate() TemplateConfig {
	return NewTemplateConfig("network-corrupt-template", testTemplateDurationAPI,
		NewNetworkCorrupt(testImpactSelector, testNetworkDirection,
			NewCorrupt(testNetworkCorruptionPercentAPI).
				WithCorrelation(testNetworkCorrelationAPI),
		).WithTarget(testTargetSelector),
	)
}

func newNetworkDuplicateTemplate() TemplateConfig {
	return NewTemplateConfig("network-duplicate-template", testTemplateDurationAPI,
		NewNetworkDuplicate(testImpactSelector, testNetworkDirection,
			NewDuplicate(testNetworkDuplicatePercentAPI).
				WithCorrelation(testNetworkCorrelationAPI),
		).WithTarget(testTargetSelector),
	)
}

func newNetworkBandwidthTemplate() TemplateConfig {
	return NewTemplateConfig("network-bandwidth-template", testTemplateDurationAPI,
		NewNetworkBandwidth(testImpactSelector, testNetworkDirection,
			NewBandwidth(testNetworkBandwidthRateAPI,
				testNetworkBandwidthLimitAPI, testNetworkBandwidthBufferAPI),
		).WithTarget(testTargetSelector),
	)
}

func newNetworkPartitionTemplate() TemplateConfig {
	return NewTemplateConfig("network-partition-template", testTemplateDurationAPI,
		NewNetworkPartition(testImpactSelector, testNetworkDirection).
			WithTarget(testTargetSelector),
	)
}

// TestTemplate_ChaosSpecEquivalence tests that templates created via
// direct struct construction and file-based specs are equivalent to the
// expected oracle v1alpha1.Template.
func TestTemplate_ChaosSpecEquivalence(t *testing.T) {
	tests := []templateTestCase{
		{
			name:             "stress-cpu",
			oraclePath:       testStressCPUTemplatePath,
			templateSpecPath: testStressCPUTemplateSpecPath,
			templateConfig:   newStressCPUTemplate,
			embedder: func() Embedder {
				return NewStressCPU(testImpactSelector, CPUStress{
					Workers: testStressWorkersAPI, LoadPercent: testStressAmountAPI,
				})
			},
		},
		{
			name:             "stress-memory",
			oraclePath:       testStressMemoryTemplatePath,
			templateSpecPath: testStressMemoryTemplateSpecPath,
			templateConfig:   newStressMemoryTemplate,
			embedder: func() Embedder {
				return NewStressMemory(testImpactSelector, MemoryStress{
					Workers: testStressWorkersAPI, LoadPercent: testStressAmountAPI,
				})
			},
		},
		{
			name:             "pod-kill",
			oraclePath:       testPodKillTemplatePath,
			templateSpecPath: testPodKillTemplateSpecPath,
			templateConfig:   newPodKillTemplate,
			embedder: func() Embedder {
				return NewPodKill(testImpactSelector, testPodKillGracePeriodAPI)
			},
		},
		{
			name:             "pod-failure",
			oraclePath:       testPodFailureTemplatePath,
			templateSpecPath: testPodFailureTemplateSpecPath,
			templateConfig:   newPodFailureTemplate,
			embedder: func() Embedder {
				return NewPodFailure(testImpactSelector)
			},
		},
		{
			name:             "io-fault",
			oraclePath:       testIOFaultTemplatePath,
			templateSpecPath: testIOFaultTemplateSpecPath,
			templateConfig:   newIOFaultTemplate,
			embedder: func() Embedder {
				return NewIOFault(testImpactSelector, testIOVolumePath, IOErrno{ErrNo: testIOErrnoAPI}).
					WithPath(testIOPath).WithPercent(testIOPercentAPI)
			},
		},
		{
			name:             "io-latency",
			oraclePath:       testIOLatencyTemplatePath,
			templateSpecPath: testIOLatencyTemplateSpecPath,
			templateConfig:   newIOLatencyTemplate,
			embedder: func() Embedder {
				return NewIOLatency(testImpactSelector, testIOVolumePath, IOLatency{Delay: testIOLatencyAPI}).
					WithPath(testIOPath).WithPercent(testIOPercentAPI)
			},
		},
		{
			name:             "time-skew",
			oraclePath:       testTimeSkewTemplatePath,
			templateSpecPath: testTimeSkewTemplateSpecPath,
			templateConfig:   newTimeSkewTemplate,
			embedder: func() Embedder {
				return NewTimeSkew(testImpactSelector, testTimeOffsetAPI).WithClockIDs(testClockIDs...)
			},
		},
		{
			name:             "network-delay",
			oraclePath:       testNetworkDelayTemplatePath,
			templateSpecPath: testNetworkDelayTemplateSpecPath,
			templateConfig:   newNetworkDelayTemplate,
			embedder: func() Embedder {
				return NewNetworkDelay(testImpactSelector, testNetworkDirection,
					NewDelay(testNetworkLatencyAPI).
						WithJitter(testNetworkJitterAPI).
						WithCorrelation(testNetworkCorrelationAPI),
				).WithTarget(testTargetSelector)
			},
		},
		{
			name:             "network-loss",
			oraclePath:       testNetworkLossTemplatePath,
			templateSpecPath: testNetworkLossTemplateSpecPath,
			templateConfig:   newNetworkLossTemplate,
			embedder: func() Embedder {
				return NewNetworkLoss(testImpactSelector, testNetworkDirection,
					NewLoss(testNetworkLossAPI).WithCorrelation(testNetworkCorrelationAPI),
				).WithTarget(testTargetSelector)
			},
		},
		{
			name:             "network-corrupt",
			oraclePath:       testNetworkCorruptTemplatePath,
			templateSpecPath: testNetworkCorruptTemplateSpecPath,
			templateConfig:   newNetworkCorruptTemplate,
			embedder: func() Embedder {
				return NewNetworkCorrupt(testImpactSelector, testNetworkDirection,
					NewCorrupt(testNetworkCorruptionPercentAPI).
						WithCorrelation(testNetworkCorrelationAPI),
				).WithTarget(testTargetSelector)
			},
		},
		{
			name:             "network-duplicate",
			oraclePath:       testNetworkDuplicateTemplatePath,
			templateSpecPath: testNetworkDuplicateTemplateSpecPath,
			templateConfig:   newNetworkDuplicateTemplate,
			embedder: func() Embedder {
				return NewNetworkDuplicate(testImpactSelector, testNetworkDirection,
					NewDuplicate(testNetworkDuplicatePercentAPI).
						WithCorrelation(testNetworkCorrelationAPI),
				).WithTarget(testTargetSelector)
			},
		},
		{
			name:             "network-bandwidth",
			oraclePath:       testNetworkBandwidthTemplatePath,
			templateSpecPath: testNetworkBandwidthTemplateSpecPath,
			templateConfig:   newNetworkBandwidthTemplate,
			embedder: func() Embedder {
				return NewNetworkBandwidth(testImpactSelector, testNetworkDirection,
					NewBandwidth(testNetworkBandwidthRateAPI,
						testNetworkBandwidthLimitAPI, testNetworkBandwidthBufferAPI),
				).WithTarget(testTargetSelector)
			},
		},
		{
			name:             "network-partition",
			oraclePath:       testNetworkPartitionTemplatePath,
			templateSpecPath: testNetworkPartitionTemplateSpecPath,
			templateConfig:   newNetworkPartitionTemplate,
			embedder: func() Embedder {
				return NewNetworkPartition(testImpactSelector, testNetworkDirection).
					WithTarget(testTargetSelector)
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			oracle := getTemplateFromPath(t, tt.oraclePath)
			oracleJSON, err := json.Marshal(oracle)
			require.NoError(t, err)

			t.Run("unmarshal", func(t *testing.T) {
				var cfg TemplateConfig
				specBytes, err := os.ReadFile(tt.templateSpecPath)
				require.NoError(t, err)
				require.NoError(t, yaml.Unmarshal(specBytes, &cfg))

				tmpl, err := cfg.convert(testNamespace)
				require.NoError(t, err)

				tmpl.Name = oracle.Name
				tmpl.Deadline = oracle.Deadline

				got, err := json.Marshal(tmpl)
				require.NoError(t, err)
				require.JSONEq(t, string(oracleJSON), string(got))
			})

			if tt.templateConfig != nil {
				t.Run("programmatic", func(t *testing.T) {
					cfg := tt.templateConfig()
					require.NoError(t, cfg.Validate())

					tmpl, err := cfg.convert(testNamespace)
					require.NoError(t, err)

					tmpl.Name = oracle.Name
					tmpl.Deadline = oracle.Deadline

					got, err := json.Marshal(tmpl)
					require.NoError(t, err)
					require.JSONEq(t, string(oracleJSON), string(got))
				})
			}

			if tt.embedder != nil {
				t.Run("NewChaosTemplate", func(t *testing.T) {
					tmpl, err := NewChaosTemplate(
						tt.embedder(), testNamespace, oracle.Name, testTemplateDurationAPI,
					)
					require.NoError(t, err)

					tmpl.Deadline = oracle.Deadline

					got, err := json.Marshal(tmpl)
					require.NoError(t, err)
					require.JSONEq(t, string(oracleJSON), string(got))
				})
			}
		})
	}
}

func TestTemplate_Suspend(t *testing.T) {
	t.Parallel()

	t.Run("creates suspend template with duration", func(t *testing.T) {
		duration := value.NewDuration(30 * time.Second)

		template := TemplateConfig{
			Name:    ptr("test-suspend"),
			Suspend: &SuspendConfig{Duration: duration},
		}
		require.NoError(t, template.Validate())
		require.NotNil(t, template.Suspend)
		require.Equal(t, "test-suspend", *template.Name)
		require.Equal(t, duration, template.Suspend.Duration)
		require.Nil(t, template.Fault,
			"suspend template should not have fault")
	})

	t.Run("creates suspend template without name", func(t *testing.T) {
		duration := value.NewDuration(15 * time.Second)

		template := TemplateConfig{
			Suspend: &SuspendConfig{Duration: duration},
		}
		require.NoError(t, template.Validate())
		require.NotNil(t, template.Suspend)
		require.Nil(t, template.Name)
	})

	t.Run("validates suspend template", func(t *testing.T) {
		duration := value.NewDuration(45 * time.Second)

		template := TemplateConfig{
			Name:    ptr("validated-suspend"),
			Suspend: &SuspendConfig{Duration: duration},
		}
		require.NoError(t, template.Validate())
	})
}

func TestNetworkChaos_TargetSelectorValidation(t *testing.T) {
	t.Parallel()

	validSelector := SelectorConfig{
		PodLabels: map[string]string{"app": "test"},
	}

	validDelay := &Delay{
		Latency: value.NewDuration(100 * time.Millisecond),
	}

	tests := []struct {
		name    string
		spec    NetworkConfig
		wantErr error
	}{
		{
			name: "delay with direction=to without target is valid",
			spec: NetworkConfig{
				Direction:      v1alpha1.To,
				ImpactSelector: validSelector,
				Delay:          validDelay,
			},
			wantErr: nil,
		},
		{
			name: "delay with direction=from without target is invalid",
			spec: NetworkConfig{
				Direction:      v1alpha1.From,
				ImpactSelector: validSelector,
				Delay:          validDelay,
			},
			wantErr: ErrTargetRequiredForDirection,
		},
		{
			name: "delay with direction=both without target is invalid",
			spec: NetworkConfig{
				Direction:      v1alpha1.Both,
				ImpactSelector: validSelector,
				Delay:          validDelay,
			},
			wantErr: ErrTargetRequiredForDirection,
		},
		{
			name: "delay with direction=from with target is valid",
			spec: NetworkConfig{
				Direction:      v1alpha1.From,
				ImpactSelector: validSelector,
				TargetSelector: &validSelector,
				Delay:          validDelay,
			},
			wantErr: nil,
		},
		{
			name: "delay with direction=both with target is valid",
			spec: NetworkConfig{
				Direction:      v1alpha1.Both,
				ImpactSelector: validSelector,
				TargetSelector: &validSelector,
				Delay:          validDelay,
			},
			wantErr: nil,
		},
		{
			name: "partition with direction=from without target is valid",
			spec: NetworkConfig{
				Direction:      v1alpha1.From,
				ImpactSelector: validSelector,
				Partition:      &Partition{},
			},
			wantErr: nil,
		},
		{
			name: "partition with direction=both without target is valid",
			spec: NetworkConfig{
				Direction:      v1alpha1.Both,
				ImpactSelector: validSelector,
				Partition:      &Partition{},
			},
			wantErr: nil,
		},
		{
			name: "delay with direction=from with external targets is invalid",
			spec: NetworkConfig{
				Direction:       v1alpha1.From,
				ImpactSelector:  validSelector,
				TargetSelector:  &validSelector,
				ExternalTargets: []string{"10.0.0.1"},
				Delay:           validDelay,
			},
			wantErr: ErrExternalTargetsInvalidDirection,
		},
		{
			name: "delay with direction=both with external targets is invalid",
			spec: NetworkConfig{
				Direction:       v1alpha1.Both,
				ImpactSelector:  validSelector,
				TargetSelector:  &validSelector,
				ExternalTargets: []string{"10.0.0.1"},
				Delay:           validDelay,
			},
			wantErr: ErrExternalTargetsInvalidDirection,
		},
		{
			name: "delay with direction=to with external targets is valid",
			spec: NetworkConfig{
				Direction:       v1alpha1.To,
				ImpactSelector:  validSelector,
				ExternalTargets: []string{"10.0.0.1"},
				Delay:           validDelay,
			},
			wantErr: nil,
		},
		{
			name: "partition with direction=from with external targets is valid",
			spec: NetworkConfig{
				Direction:       v1alpha1.From,
				ImpactSelector:  validSelector,
				ExternalTargets: []string{"10.0.0.1"},
				Partition:       &Partition{},
			},
			wantErr: nil,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.spec.Validate()
			if tt.wantErr != nil {
				require.ErrorIs(t, err, tt.wantErr)
			} else {
				require.NoError(t, err)
			}
		})
	}
}

func ptr[T any](v T) *T {
	return &v
}
