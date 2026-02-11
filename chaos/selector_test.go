package chaos

import (
	"os"
	"testing"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/util/json"
	"sigs.k8s.io/yaml"
)

var testPods = []string{"test-pod-1", "test-pod-2"}

func TestPodSelector_StaticTests(t *testing.T) {
	t.Parallel()

	type selectorTest struct {
		wantPath     string
		haveSelector SelectorConfig
	}

	tests := []selectorTest{
		{
			wantPath:     "testdata/selectors/pod-labels-podselector.yaml",
			haveSelector: SelectorConfig{PodLabels: testImpactLabels},
		},
		{
			wantPath:     "testdata/selectors/pod-names-podselector.yaml",
			haveSelector: SelectorConfig{PodNames: testPods},
		},
	}
	for _, test := range tests {
		wantSelector := v1alpha1.PodSelector{}

		fileBytes, testErr := os.ReadFile(test.wantPath)
		require.NoError(t, testErr)

		err := yaml.Unmarshal(fileBytes, &wantSelector)
		require.NoError(t, err)

		want, testErr := json.Marshal(wantSelector)
		require.NoError(t, testErr)
		t.Logf("want: %s", string(want))

		havePodSelector, err := test.haveSelector.toPodSelector(testNamespace)
		require.NoError(t, err)

		have, testErr := json.Marshal(havePodSelector)
		require.NoError(t, testErr)
		t.Logf("have: %s", string(have))

		require.Equal(t, string(want), string(have))
	}
}
