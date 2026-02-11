package workflow

import (
	"testing"
	"time"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	"github.com/stretchr/testify/require"
)

func ptr[T any](v T) *T {
	return &v
}

func mustDuration(s string) time.Duration {
	d, err := time.ParseDuration(s)
	if err != nil {
		panic(err)
	}
	return time.Duration(d)
}

func makeTemplate(
	name string,
	templateType v1alpha1.TemplateType,
	deadline *string,
	children []string,
) v1alpha1.Template {
	return v1alpha1.Template{
		Name:     name,
		Type:     templateType,
		Deadline: deadline,
		Children: children,
	}
}

func makeSerialTemplate(
	name string, deadline *string, children []string,
) v1alpha1.Template {
	return makeTemplate(
		name, v1alpha1.TypeSerial, deadline, children,
	)
}

func makeParallelTemplate(
	name string, deadline *string, children []string,
) v1alpha1.Template {
	return makeTemplate(
		name, v1alpha1.TypeParallel, deadline, children,
	)
}

func makeChaosTemplate(
	name string,
	chaosType v1alpha1.TemplateType,
	deadline *string,
) v1alpha1.Template {
	t := v1alpha1.Template{
		Name:     name,
		Type:     chaosType,
		Deadline: deadline,
	}
	if v1alpha1.IsChaosTemplateType(chaosType) {
		t.EmbedChaos = &v1alpha1.EmbedChaos{}
		switch chaosType {
		case v1alpha1.TypeNetworkChaos:
			t.NetworkChaos = &v1alpha1.NetworkChaosSpec{}
		case v1alpha1.TypeStressChaos:
			t.StressChaos = &v1alpha1.StressChaosSpec{}
		case v1alpha1.TypePodChaos:
			t.PodChaos = &v1alpha1.PodChaosSpec{}
		}
	}
	return t
}

func TestCalculateDeadline_Serial(t *testing.T) {
	tests := []struct {
		name      string
		templates []v1alpha1.Template
		entry     string
		want      time.Duration
		wantErr   bool
	}{
		{
			name: "simple serial with deadline",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", ptr("30s"),
					[]string{"chaos1", "chaos2"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("20s")),
			},
			entry: "entry",
			want:  mustDuration("30s"),
		},
		{
			name: "serial without deadline calculates sum",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"chaos1", "chaos2"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("15s")),
			},
			entry: "entry",
			want:  mustDuration("25s"),
		},
		{
			name: "serial sums all children durations",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"chaos1", "chaos2", "chaos3"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("5s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("10s")),
				makeChaosTemplate("chaos3",
					v1alpha1.TypePodChaos, ptr("15s")),
			},
			entry: "entry",
			want:  mustDuration("30s"),
		},
		{
			name: "nested serial sums correctly",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"serial1", "chaos3"}),
				makeSerialTemplate("serial1", ptr("20s"),
					[]string{"chaos1", "chaos2"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("15s")),
				makeChaosTemplate("chaos3",
					v1alpha1.TypePodChaos, ptr("5s")),
			},
			entry: "entry",
			want:  mustDuration("25s"),
		},
		{
			name: "serial with empty children returns zero",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil, []string{}),
			},
			entry: "entry",
			want:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CalculateDeadline(
				tt.templates, tt.entry,
			)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, tt.want, got)
			}
		})
	}
}

func TestCalculateDeadline_Parallel(t *testing.T) {
	tests := []struct {
		name      string
		templates []v1alpha1.Template
		entry     string
		want      time.Duration
		wantErr   bool
	}{
		{
			name: "simple parallel with deadline",
			templates: []v1alpha1.Template{
				makeParallelTemplate("entry", ptr("30s"),
					[]string{"chaos1", "chaos2"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("20s")),
			},
			entry: "entry",
			want:  mustDuration("30s"),
		},
		{
			name: "parallel without deadline calculates max",
			templates: []v1alpha1.Template{
				makeParallelTemplate("entry", nil,
					[]string{"chaos1", "chaos2"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("25s")),
			},
			entry: "entry",
			want:  mustDuration("25s"),
		},
		{
			name: "parallel takes max of all children",
			templates: []v1alpha1.Template{
				makeParallelTemplate("entry", nil,
					[]string{"chaos1", "chaos2", "chaos3"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("25s")),
				makeChaosTemplate("chaos3",
					v1alpha1.TypePodChaos, ptr("15s")),
			},
			entry: "entry",
			want:  mustDuration("25s"),
		},
		{
			name: "nested parallel takes max correctly",
			templates: []v1alpha1.Template{
				makeParallelTemplate("entry", nil,
					[]string{"parallel1", "chaos3"}),
				makeParallelTemplate("parallel1", ptr("20s"),
					[]string{"chaos1", "chaos2"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("15s")),
				makeChaosTemplate("chaos3",
					v1alpha1.TypePodChaos, ptr("25s")),
			},
			entry: "entry",
			want:  mustDuration("25s"),
		},
		{
			name: "parallel with empty children returns zero",
			templates: []v1alpha1.Template{
				makeParallelTemplate("entry", nil, []string{}),
			},
			entry: "entry",
			want:  0,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CalculateDeadline(
				tt.templates, tt.entry,
			)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, tt.want, got)
			}
		})
	}
}

func TestCalculateDeadline_Mixed(t *testing.T) {
	tests := []struct {
		name      string
		templates []v1alpha1.Template
		entry     string
		want      time.Duration
		wantErr   bool
	}{
		{
			name: "serial containing parallel",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"parallel1", "chaos3"}),
				makeParallelTemplate("parallel1", nil,
					[]string{"chaos1", "chaos2"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("20s")),
				makeChaosTemplate("chaos3",
					v1alpha1.TypePodChaos, ptr("5s")),
			},
			entry: "entry",
			want:  mustDuration("25s"),
		},
		{
			name: "parallel containing serial",
			templates: []v1alpha1.Template{
				makeParallelTemplate("entry", nil,
					[]string{"serial1", "chaos3"}),
				makeSerialTemplate("serial1", nil,
					[]string{"chaos1", "chaos2"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("15s")),
				makeChaosTemplate("chaos3",
					v1alpha1.TypePodChaos, ptr("20s")),
			},
			entry: "entry",
			want:  mustDuration("25s"),
		},
		{
			name: "deep nesting three levels",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"parallel1"}),
				makeParallelTemplate("parallel1", nil,
					[]string{"serial1", "serial2"}),
				makeSerialTemplate("serial1", nil,
					[]string{"chaos1", "chaos2"}),
				makeSerialTemplate("serial2", nil,
					[]string{"chaos3", "chaos4"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("5s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("10s")),
				makeChaosTemplate("chaos3",
					v1alpha1.TypePodChaos, ptr("8s")),
				makeChaosTemplate("chaos4",
					v1alpha1.TypeTimeChaos, ptr("12s")),
			},
			entry: "entry",
			want:  mustDuration("20s"),
		},
		{
			name: "complex mixed tree",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"parallel1", "chaos5"}),
				makeParallelTemplate("parallel1", nil,
					[]string{"serial1", "serial2"}),
				makeSerialTemplate("serial1", nil,
					[]string{"chaos1", "chaos2"}),
				makeSerialTemplate("serial2", nil,
					[]string{"chaos3", "chaos4"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("15s")),
				makeChaosTemplate("chaos3",
					v1alpha1.TypePodChaos, ptr("20s")),
				makeChaosTemplate("chaos4",
					v1alpha1.TypeTimeChaos, ptr("10s")),
				makeChaosTemplate("chaos5",
					v1alpha1.TypeNetworkChaos, ptr("5s")),
			},
			entry: "entry",
			want:  mustDuration("35s"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CalculateDeadline(
				tt.templates, tt.entry,
			)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
				require.Equal(t, tt.want, got)
			}
		})
	}
}

func TestCalculateDeadline_ChaosTypes(t *testing.T) {
	chaosTypes := []v1alpha1.TemplateType{
		v1alpha1.TypeNetworkChaos,
		v1alpha1.TypeStressChaos,
		v1alpha1.TypePodChaos,
		v1alpha1.TypeTimeChaos,
		v1alpha1.TypeIOChaos,
		v1alpha1.TypeKernelChaos,
		v1alpha1.TypeDNSChaos,
		v1alpha1.TypeHTTPChaos,
		v1alpha1.TypeJVMChaos,
		v1alpha1.TypeBlockChaos,
		v1alpha1.TypeAWSChaos,
		v1alpha1.TypeAzureChaos,
		v1alpha1.TypeGCPChaos,
		v1alpha1.TypePhysicalMachineChaos,
	}

	for _, chaosType := range chaosTypes {
		t.Run(string(chaosType)+" with deadline",
			func(t *testing.T) {
				templates := []v1alpha1.Template{
					makeChaosTemplate(
						"chaos", chaosType, ptr("15s"),
					),
				}
				got, err := CalculateDeadline(
					templates, "chaos",
				)
				require.NoError(t, err)
				require.Equal(t, mustDuration("15s"), got)
			})
	}
}

func TestCalculateDeadline_NonControlFlow(t *testing.T) {
	tests := []struct {
		name      string
		templates []v1alpha1.Template
		entry     string
		want      time.Duration
	}{
		{
			name: "suspend with deadline",
			templates: []v1alpha1.Template{
				makeTemplate("entry",
					v1alpha1.TypeSuspend, ptr("30s"), nil),
			},
			entry: "entry",
			want:  mustDuration("30s"),
		},
		{
			name: "task with deadline",
			templates: []v1alpha1.Template{
				makeTemplate("entry",
					v1alpha1.TypeTask, ptr("45s"), nil),
			},
			entry: "entry",
			want:  mustDuration("45s"),
		},
		{
			name: "status check with deadline",
			templates: []v1alpha1.Template{
				makeTemplate("entry",
					v1alpha1.TypeStatusCheck, ptr("10s"), nil),
			},
			entry: "entry",
			want:  mustDuration("10s"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CalculateDeadline(
				tt.templates, tt.entry,
			)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestCalculateDeadline_IndefiniteDuration(t *testing.T) {
	tests := []struct {
		name      string
		templates []v1alpha1.Template
		entry     string
	}{
		{
			name: "chaos without deadline no ancestor",
			templates: []v1alpha1.Template{
				makeChaosTemplate("entry",
					v1alpha1.TypeNetworkChaos, nil),
			},
			entry: "entry",
		},
		{
			name: "suspend without deadline no ancestor",
			templates: []v1alpha1.Template{
				makeTemplate("entry",
					v1alpha1.TypeSuspend, nil, nil),
			},
			entry: "entry",
		},
		{
			name: "task without deadline no ancestor",
			templates: []v1alpha1.Template{
				makeTemplate("entry",
					v1alpha1.TypeTask, nil, nil),
			},
			entry: "entry",
		},
		{
			name: "serial child chaos without deadline",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"chaos1"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, nil),
			},
			entry: "entry",
		},
		{
			name: "parallel child chaos without deadline",
			templates: []v1alpha1.Template{
				makeParallelTemplate("entry", nil,
					[]string{"chaos1"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeStressChaos, nil),
			},
			entry: "entry",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := CalculateDeadline(
				tt.templates, tt.entry,
			)
			require.ErrorIs(t, err, ErrIndefiniteDuration)
		})
	}
}

func TestCalculateDeadline_SafetyNet(t *testing.T) {
	tests := []struct {
		name      string
		templates []v1alpha1.Template
		entry     string
		want      time.Duration
	}{
		{
			name: "parent has deadline child chaos has none",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", ptr("60s"),
					[]string{"chaos1", "chaos2"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, nil),
			},
			entry: "entry",
			want:  mustDuration("60s"),
		},
		{
			name: "ancestor has deadline descendant chaos has none",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", ptr("100s"),
					[]string{"parallel1"}),
				makeParallelTemplate("parallel1", nil,
					[]string{"chaos1", "chaos2"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, nil),
			},
			entry: "entry",
			want:  mustDuration("100s"),
		},
		{
			name: "serial with deadline all children indefinite",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", ptr("100s"),
					[]string{"chaos1", "chaos2"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, nil),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, nil),
			},
			entry: "entry",
			want:  mustDuration("100s"),
		},
		{
			name: "parallel with deadline all children indefinite",
			templates: []v1alpha1.Template{
				makeParallelTemplate("entry", ptr("100s"),
					[]string{"chaos1", "chaos2"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, nil),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, nil),
			},
			entry: "entry",
			want:  mustDuration("100s"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CalculateDeadline(
				tt.templates, tt.entry,
			)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestCalculateDeadline_EdgeCases(t *testing.T) {
	tests := []struct {
		name      string
		templates []v1alpha1.Template
		entry     string
		wantErr   string
	}{
		{
			name: "template not found",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"missing"}),
			},
			entry:   "entry",
			wantErr: "template \"missing\" not found",
		},
		{
			name: "invalid deadline format",
			templates: []v1alpha1.Template{
				makeChaosTemplate("entry",
					v1alpha1.TypeNetworkChaos, ptr("invalid")),
			},
			entry:   "entry",
			wantErr: "failed to parse deadline",
		},
		{
			name:      "empty template list",
			templates: []v1alpha1.Template{},
			entry:     "entry",
			wantErr:   "template \"entry\" not found",
		},
		{
			name: "entry template not in list",
			templates: []v1alpha1.Template{
				makeSerialTemplate("other", nil, []string{}),
			},
			entry:   "entry",
			wantErr: "template \"entry\" not found",
		},
		{
			name: "child references non-existent template",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"chaos1", "missing"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
			},
			entry:   "entry",
			wantErr: "template \"missing\" not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := CalculateDeadline(
				tt.templates, tt.entry,
			)
			require.Error(t, err)
			require.Contains(t, err.Error(), tt.wantErr)
		})
	}
}

func TestCalculateDeadline_RealWorld(t *testing.T) {
	tests := []struct {
		name      string
		templates []v1alpha1.Template
		entry     string
		want      time.Duration
	}{
		{
			name: "entry anchor pattern",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", ptr("50s"),
					[]string{"my-workflow"}),
				makeSerialTemplate("my-workflow", ptr("50s"),
					[]string{"chaos1", "chaos2"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("20s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("30s")),
			},
			entry: "entry",
			want:  mustDuration("50s"),
		},
		{
			name: "mixed duration formats",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{
						"chaos1", "chaos2", "chaos3", "chaos4",
					}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("5m")),
				makeChaosTemplate("chaos3",
					v1alpha1.TypePodChaos, ptr("90s")),
				makeChaosTemplate("chaos4",
					v1alpha1.TypeTimeChaos, ptr("1m30s")),
			},
			entry: "entry",
			want: mustDuration("10s") +
				mustDuration("5m") +
				mustDuration("90s") +
				mustDuration("1m30s"),
		},
		{
			name: "parallel with serial branches",
			templates: []v1alpha1.Template{
				makeParallelTemplate("entry", nil,
					[]string{
						"branch1", "branch2", "branch3",
					}),
				makeSerialTemplate("branch1", nil,
					[]string{"chaos1", "chaos2"}),
				makeSerialTemplate("branch2", nil,
					[]string{"chaos3", "chaos4", "chaos5"}),
				makeSerialTemplate("branch3", nil,
					[]string{"chaos6"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("20s")),
				makeChaosTemplate("chaos3",
					v1alpha1.TypePodChaos, ptr("15s")),
				makeChaosTemplate("chaos4",
					v1alpha1.TypeTimeChaos, ptr("15s")),
				makeChaosTemplate("chaos5",
					v1alpha1.TypeNetworkChaos, ptr("15s")),
				makeChaosTemplate("chaos6",
					v1alpha1.TypeStressChaos, ptr("25s")),
			},
			entry: "entry",
			want:  mustDuration("45s"),
		},
		{
			name: "workflow with suspend templates",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{
						"chaos1", "suspend1", "chaos2",
					}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
				makeTemplate("suspend1",
					v1alpha1.TypeSuspend, ptr("5s"), nil),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("15s")),
			},
			entry: "entry",
			want:  mustDuration("30s"),
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := CalculateDeadline(
				tt.templates, tt.entry,
			)
			require.NoError(t, err)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestCalculateDeadline_CyclicDependencies(t *testing.T) {
	tests := []struct {
		name      string
		templates []v1alpha1.Template
		entry     string
	}{
		{
			name: "direct self reference",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"entry"}),
			},
			entry: "entry",
		},
		{
			name: "two node cycle",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"node1"}),
				makeSerialTemplate("node1", nil,
					[]string{"entry"}),
			},
			entry: "entry",
		},
		{
			name: "three node cycle",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"node1"}),
				makeSerialTemplate("node1", nil,
					[]string{"node2"}),
				makeSerialTemplate("node2", nil,
					[]string{"entry"}),
			},
			entry: "entry",
		},
		{
			name: "parallel cycle",
			templates: []v1alpha1.Template{
				makeParallelTemplate("entry", nil,
					[]string{"node1"}),
				makeParallelTemplate("node1", nil,
					[]string{"entry"}),
			},
			entry: "entry",
		},
		{
			name: "mixed serial parallel cycle",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"parallel1"}),
				makeParallelTemplate("parallel1", nil,
					[]string{"serial1"}),
				makeSerialTemplate("serial1", nil,
					[]string{"entry"}),
			},
			entry: "entry",
		},
		{
			name: "cycle with side branch",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"node1", "chaos1"}),
				makeSerialTemplate("node1", nil,
					[]string{"entry"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
			},
			entry: "entry",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := CalculateDeadline(
				tt.templates, tt.entry,
			)
			require.Error(t, err)
			require.ErrorIs(t, err, ErrCyclicDependency)
		})
	}
}

func TestHasTaskTemplate(t *testing.T) {
	tests := []struct {
		name      string
		templates []v1alpha1.Template
		want      bool
	}{
		{
			name: "no task templates",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"chaos1"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
			},
			want: false,
		},
		{
			name: "has task template",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"task1"}),
				makeTemplate("task1",
					v1alpha1.TypeTask, ptr("10s"), nil),
			},
			want: true,
		},
		{
			name: "multiple templates with one task",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"chaos1", "task1", "chaos2"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
				makeTemplate("task1",
					v1alpha1.TypeTask, ptr("5s"), nil),
				makeChaosTemplate("chaos2",
					v1alpha1.TypeStressChaos, ptr("15s")),
			},
			want: true,
		},
		{
			name:      "empty template list",
			templates: []v1alpha1.Template{},
			want:      false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := hasTaskTemplate(tt.templates)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestHasIndefiniteDuration(t *testing.T) {
	tests := []struct {
		name      string
		templates []v1alpha1.Template
		entry     string
		want      bool
		wantErr   bool
	}{
		{
			name: "finite workflow",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"chaos1"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, ptr("10s")),
			},
			entry: "entry",
			want:  false,
		},
		{
			name: "indefinite chaos without deadline",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"chaos1"}),
				makeChaosTemplate("chaos1",
					v1alpha1.TypeNetworkChaos, nil),
			},
			entry: "entry",
			want:  true,
		},
		{
			name: "cycle without tasks is indefinite",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"node1"}),
				makeSerialTemplate("node1", nil,
					[]string{"entry"}),
			},
			entry: "entry",
			want:  true,
		},
		{
			name: "cycle with tasks returns error",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"node1"}),
				makeSerialTemplate("node1", nil,
					[]string{"entry"}),
				makeTemplate("task1",
					v1alpha1.TypeTask, ptr("10s"), nil),
			},
			entry:   "entry",
			want:    false,
			wantErr: true,
		},
		{
			name: "template not found error",
			templates: []v1alpha1.Template{
				makeSerialTemplate("entry", nil,
					[]string{"missing"}),
			},
			entry:   "entry",
			want:    false,
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := hasIndefiniteDuration(
				tt.templates, tt.entry,
			)
			if tt.wantErr {
				require.Error(t, err)
			} else {
				require.NoError(t, err)
			}
			require.Equal(t, tt.want, got)
		})
	}
}
