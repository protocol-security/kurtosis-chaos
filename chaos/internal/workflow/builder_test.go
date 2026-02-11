package workflow

import (
	"strings"
	"testing"

	"github.com/chaos-mesh/chaos-mesh/api/v1alpha1"
	"github.com/stretchr/testify/require"
)

func TestWorkflowBuilder_NameGeneration(t *testing.T) {
	t.Parallel()

	tmpl := makeChaosTemplate("test-template", v1alpha1.TypePodChaos, ptr("10s"))

	t.Run("adds random suffix by default", func(t *testing.T) {
		b, err := NewBuilder("test-workflow", "test-ns", v1alpha1.TypeSerial)
		require.NoError(t, err)
		require.NoError(t, b.AddTemplate(tmpl))

		wf, err := b.Build()
		require.NoError(t, err)

		require.True(t, strings.HasPrefix(wf.Name, "test-workflow-"),
			"workflow name should have random suffix, got: %s", wf.Name)
		require.Greater(t, len(wf.Name), len("test-workflow-"))

		require.Len(t, wf.Spec.Templates, 2) // entry + template
		for _, t2 := range wf.Spec.Templates {
			if strings.HasPrefix(t2.Name, "test-template") {
				require.True(t, strings.HasPrefix(t2.Name, "test-template-"),
					"template name should have suffix, got: %s", t2.Name)
			}
		}
	})

	t.Run("DisableRandomSuffix preserves exact names", func(t *testing.T) {
		b, err := NewBuilder("exact-workflow", "test-ns", v1alpha1.TypeSerial, DisableRandomSuffix())
		require.NoError(t, err)
		require.NoError(t, b.AddTemplate(tmpl))

		wf, err := b.Build()
		require.NoError(t, err)

		require.Equal(t, "exact-workflow", wf.Name)

		foundExact := false
		for _, t2 := range wf.Spec.Templates {
			if t2.Name == "test-template" {
				foundExact = true
			}
		}
		require.True(t, foundExact, "should find template with exact name")
	})
}

func TestWorkflowBuilder_DuplicateTemplates(t *testing.T) {
	t.Parallel()

	tmpl := makeChaosTemplate("duplicate-template", v1alpha1.TypePodChaos, ptr("5s"))

	t.Run("same template added twice gets unique suffixes", func(t *testing.T) {
		b, err := NewBuilder("dup-workflow", "test-ns", v1alpha1.TypeSerial)
		require.NoError(t, err)
		require.NoError(t, b.AddTemplate(tmpl))
		require.NoError(t, b.AddTemplate(tmpl))

		wf, err := b.Build()
		require.NoError(t, err)

		require.Len(t, wf.Spec.Templates, 3) // entry + 2 chaos

		var names []string
		for _, t2 := range wf.Spec.Templates {
			if strings.HasPrefix(t2.Name, "duplicate-template") {
				names = append(names, t2.Name)
			}
		}
		require.Len(t, names, 2)
		require.NotEqual(t, names[0], names[1],
			"duplicate templates should have different suffixes: %v", names)
	})

	t.Run("duplicate names without suffix cause error", func(t *testing.T) {
		b, err := NewBuilder("dup-workflow", "test-ns", v1alpha1.TypeSerial, DisableRandomSuffix())
		require.NoError(t, err)
		require.NoError(t, b.AddTemplate(tmpl))

		err = b.AddTemplate(tmpl)
		require.ErrorIs(t, err, ErrDuplicateTemplateName)
	})
}

func TestWorkflowBuilder_IndefiniteDuration(t *testing.T) {
	t.Parallel()

	tmpl := makeChaosTemplate("indefinite-template", v1alpha1.TypePodChaos, nil)

	t.Run("rejects indefinite duration by default", func(t *testing.T) {
		b, err := NewBuilder("indef-workflow", "test-ns", v1alpha1.TypeSerial, DisableRandomSuffix())
		require.NoError(t, err)

		err = b.AddTemplate(tmpl)
		require.ErrorIs(t, err, ErrMissingDeadline)
	})

	t.Run("AllowIndefiniteDurations permits nil deadline", func(t *testing.T) {
		b, err := NewBuilder("indef-workflow", "test-ns", v1alpha1.TypeSerial,
			DisableRandomSuffix(), AllowIndefiniteDurations())
		require.NoError(t, err)
		require.NoError(t, b.AddTemplate(tmpl))

		wf, err := b.Build()
		require.NoError(t, err)
		require.NotNil(t, wf)

		for _, t2 := range wf.Spec.Templates {
			if t2.Name == "indefinite-template" {
				require.Nil(t, t2.Deadline)
			}
		}
	})
}

func TestWorkflowBuilder_WorkflowTypes(t *testing.T) {
	t.Parallel()

	tmpl := makeChaosTemplate("type-test", v1alpha1.TypePodChaos, ptr("5s"))

	for _, wfType := range []v1alpha1.TemplateType{v1alpha1.TypeSerial, v1alpha1.TypeParallel} {
		t.Run(string(wfType), func(t *testing.T) {
			b, err := NewBuilder("type-workflow", "test-ns", wfType)
			require.NoError(t, err)
			require.NoError(t, b.AddTemplate(tmpl))

			wf, err := b.Build()
			require.NoError(t, err)

			foundEntry := false
			for _, t2 := range wf.Spec.Templates {
				if len(t2.Children) > 0 {
					require.Equal(t, wfType, t2.Type)
					foundEntry = true
				}
			}
			require.True(t, foundEntry, "should find entry template with children")
		})
	}

	t.Run("rejects invalid type", func(t *testing.T) {
		_, err := NewBuilder("bad-workflow", "test-ns", v1alpha1.TypePodChaos)
		require.ErrorIs(t, err, ErrInvalidEntryType)
	})
}

func TestWorkflowBuilder_EmptyBuilder(t *testing.T) {
	t.Parallel()

	b, err := NewBuilder("empty-workflow", "test-ns", v1alpha1.TypeSerial)
	require.NoError(t, err)

	_, err = b.Build()
	require.ErrorIs(t, err, ErrEmptyBuilder)
}

func TestWorkflowBuilder_DeadlineCalculation(t *testing.T) {
	t.Parallel()

	t.Run("serial workflow sums deadlines", func(t *testing.T) {
		b, err := NewBuilder("serial-deadline", "test-ns", v1alpha1.TypeSerial, DisableRandomSuffix())
		require.NoError(t, err)
		require.NoError(t, b.AddTemplate(makeChaosTemplate("chaos-1", v1alpha1.TypePodChaos, ptr("10s"))))
		require.NoError(t, b.AddTemplate(makeChaosTemplate("chaos-2", v1alpha1.TypePodChaos, ptr("5s"))))

		wf, err := b.Build()
		require.NoError(t, err)

		entry := wf.Spec.Templates[0]
		require.NotNil(t, entry.Deadline)
		require.Equal(t, "15s", *entry.Deadline)
	})

	t.Run("parallel workflow takes max deadline", func(t *testing.T) {
		b, err := NewBuilder("parallel-deadline", "test-ns", v1alpha1.TypeParallel, DisableRandomSuffix())
		require.NoError(t, err)
		require.NoError(t, b.AddTemplate(makeChaosTemplate("chaos-1", v1alpha1.TypePodChaos, ptr("10s"))))
		require.NoError(t, b.AddTemplate(makeChaosTemplate("chaos-2", v1alpha1.TypePodChaos, ptr("25s"))))
		require.NoError(t, b.AddTemplate(makeChaosTemplate("chaos-3", v1alpha1.TypePodChaos, ptr("15s"))))

		wf, err := b.Build()
		require.NoError(t, err)

		entry := wf.Spec.Templates[0]
		require.NotNil(t, entry.Deadline)
		require.Equal(t, "25s", *entry.Deadline)
	})
}

func TestWorkflowBuilder_AddWorkflow(t *testing.T) {
	t.Parallel()

	t.Run("successfully adds valid sub-workflow", func(t *testing.T) {
		nested, err := NewBuilder("nested-wf", "test-ns", v1alpha1.TypeSerial, DisableRandomSuffix())
		require.NoError(t, err)
		require.NoError(t, nested.AddTemplate(makeChaosTemplate("nested-chaos", v1alpha1.TypePodChaos, ptr("10s"))))

		nestedWf, err := nested.Build()
		require.NoError(t, err)

		parent, err := NewBuilder("parent-wf", "test-ns", v1alpha1.TypeSerial, DisableRandomSuffix())
		require.NoError(t, err)
		require.NoError(t, parent.AddWorkflow(nestedWf))

		wf, err := parent.Build()
		require.NoError(t, err)
		require.NotNil(t, wf)
		// parent entry + nested entry + nested chaos
		require.Len(t, wf.Spec.Templates, 3)
	})

	t.Run("rejects workflow with missing entry template", func(t *testing.T) {
		invalid := &v1alpha1.Workflow{
			Spec: v1alpha1.WorkflowSpec{
				Entry: "missing-entry",
				Templates: []v1alpha1.Template{
					{
						Name:     "some-template",
						Type:     v1alpha1.TypePodChaos,
						Deadline: ptr("10s"),
						EmbedChaos: &v1alpha1.EmbedChaos{
							PodChaos: &v1alpha1.PodChaosSpec{},
						},
					},
				},
			},
		}

		b, err := NewBuilder("parent-wf", "test-ns", v1alpha1.TypeSerial)
		require.NoError(t, err)

		err = b.AddWorkflow(invalid)
		require.Error(t, err)
		require.Contains(t, err.Error(), "entry")
	})
}

func TestWorkflowBuilder_AddTemplateValidation(t *testing.T) {
	t.Parallel()

	b, err := NewBuilder("validation-wf", "test-ns", v1alpha1.TypeSerial)
	require.NoError(t, err)

	err = b.AddTemplate(v1alpha1.Template{})
	require.Error(t, err, "should reject empty template")
}
