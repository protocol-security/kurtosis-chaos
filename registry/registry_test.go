package registry

import (
	"encoding/json"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"
)

type mockConfig struct {
	Name  string `json:"name"`
	Value int    `json:"value"`
}

type mockPlugin struct {
	config mockConfig
}

func defaultMockConfig() mockConfig {
	return mockConfig{Name: "default-name", Value: 100}
}

func mockBuilder(cfg mockConfig) (*mockPlugin, error) {
	return &mockPlugin{config: cfg}, nil
}

func TestRegistry_Register(t *testing.T) {
	t.Parallel()

	t.Run("successful registration", func(t *testing.T) {
		reg := New[*mockPlugin]()
		info := Info{Name: "test", Description: "test plugin"}
		err := reg.Register(info, NewBuilder(defaultMockConfig, mockBuilder))
		require.NoError(t, err)
		require.True(t, reg.Exists("test"))
	})

	t.Run("duplicate registration fails", func(t *testing.T) {
		reg := New[*mockPlugin]()
		info := Info{Name: "dup", Description: "duplicate plugin"}
		require.NoError(t, reg.Register(info, NewBuilder(defaultMockConfig, mockBuilder)))

		err := reg.Register(info, NewBuilder(defaultMockConfig, mockBuilder))
		require.ErrorIs(t, err, ErrAlreadyRegistered)
	})

	t.Run("empty name rejected", func(t *testing.T) {
		reg := New[*mockPlugin]()
		err := reg.Register(
			Info{Description: "no name"}, NewBuilder(defaultMockConfig, mockBuilder),
		)
		require.ErrorIs(t, err, ErrInvalidInfo)
		require.ErrorIs(t, err, ErrInvalidName)
	})

	t.Run("whitespace-only name rejected", func(t *testing.T) {
		reg := New[*mockPlugin]()
		info := Info{Name: "   ", Description: "blank name"}
		err := reg.Register(info, NewBuilder(defaultMockConfig, mockBuilder))
		require.ErrorIs(t, err, ErrInvalidInfo)
		require.ErrorIs(t, err, ErrInvalidName)
	})

	t.Run("empty description rejected", func(t *testing.T) {
		reg := New[*mockPlugin]()
		err := reg.Register(
			Info{Name: "test"}, NewBuilder(defaultMockConfig, mockBuilder),
		)
		require.ErrorIs(t, err, ErrInvalidInfo)
		require.ErrorIs(t, err, ErrEmptyDescription)
	})

	t.Run("registration with info fields", func(t *testing.T) {
		reg := New[*mockPlugin]()
		err := reg.Register(
			Info{
				Name:        "test",
				Description: "test plugin",
				Tags:        []string{"tag1", "tag2"},
			},
			NewBuilder(defaultMockConfig, mockBuilder),
		)
		require.NoError(t, err)

		elem, err := reg.Get("test")
		require.NoError(t, err)
		require.Equal(t, "test plugin", elem.Info.Description)
		require.Equal(t, []string{"tag1", "tag2"}, elem.Info.Tags)
	})
}

func TestRegistry_Build(t *testing.T) {
	t.Parallel()

	t.Run("not found returns error", func(t *testing.T) {
		reg := New[*mockPlugin]()
		_, err := Build(reg, "missing", nil)
		require.ErrorIs(t, err, ErrNotFound)
	})

	t.Run("nil or empty JSON uses defaults", func(t *testing.T) {
		reg := New[*mockPlugin]()
		info := Info{Name: "test", Description: "test plugin"}
		require.NoError(t, reg.Register(info, NewBuilder(defaultMockConfig, mockBuilder)))

		for _, input := range []json.RawMessage{nil, {}, []byte("null")} {
			plugin, err := Build(reg, "test", input)
			require.NoError(t, err)
			require.Equal(t, "default-name", plugin.config.Name)
			require.Equal(t, 100, plugin.config.Value)
		}
	})

	t.Run("full JSON config", func(t *testing.T) {
		reg := New[*mockPlugin]()
		info := Info{Name: "test", Description: "test plugin"}
		require.NoError(t, reg.Register(info, NewBuilder(defaultMockConfig, mockBuilder)))

		plugin, err := Build(reg, "test", []byte(`{"name": "custom", "value": 42}`))
		require.NoError(t, err)
		require.Equal(t, "custom", plugin.config.Name)
		require.Equal(t, 42, plugin.config.Value)
	})

	t.Run("partial JSON merges with defaults", func(t *testing.T) {
		reg := New[*mockPlugin]()
		info := Info{Name: "test", Description: "test plugin"}
		require.NoError(t, reg.Register(info, NewBuilder(defaultMockConfig, mockBuilder)))

		plugin, err := Build(reg, "test", []byte(`{"value": 999}`))
		require.NoError(t, err)
		require.Equal(t, "default-name", plugin.config.Name) // from defaults
		require.Equal(t, 999, plugin.config.Value)           // from JSON
	})

	t.Run("invalid JSON returns error", func(t *testing.T) {
		reg := New[*mockPlugin]()
		info := Info{Name: "test", Description: "test plugin"}
		require.NoError(t, reg.Register(info, NewBuilder(defaultMockConfig, mockBuilder)))

		_, err := Build(reg, "test", []byte(`{invalid`))
		require.Error(t, err)
	})

	t.Run("builder error propagates", func(t *testing.T) {
		errBuild := errors.New("build failed")
		failBuilder := func(cfg mockConfig) (*mockPlugin, error) {
			return nil, errBuild
		}

		reg := New[*mockPlugin]()
		info := Info{Name: "fail", Description: "failing builder"}
		require.NoError(t, reg.Register(info, NewBuilder(defaultMockConfig, failBuilder)))

		_, err := Build(reg, "fail", nil)
		require.ErrorIs(t, err, errBuild)
	})
}

func TestRegistry_List(t *testing.T) {
	t.Parallel()

	reg := New[*mockPlugin]()
	require.NoError(t, reg.Register(
		Info{Name: "a", Description: "plugin a", Tags: []string{"tag1"}},
		NewBuilder(defaultMockConfig, mockBuilder),
	))
	require.NoError(t, reg.Register(
		Info{Name: "b", Description: "plugin b", Tags: []string{"tag1", "tag2"}},
		NewBuilder(defaultMockConfig, mockBuilder),
	))
	require.NoError(t, reg.Register(
		Info{Name: "c", Description: "plugin c", Tags: []string{"tag2"}},
		NewBuilder(defaultMockConfig, mockBuilder),
	))

	t.Run("list all", func(t *testing.T) {
		elems := reg.List()
		require.Len(t, elems, 3)
	})

	t.Run("filter by single tag", func(t *testing.T) {
		elems := reg.List("tag1")
		require.Len(t, elems, 2)

		elems = reg.List("tag2")
		require.Len(t, elems, 2)
	})

	t.Run("filter by multiple tags requires all", func(t *testing.T) {
		elems := reg.List("tag1", "tag2")
		require.Len(t, elems, 1)
		require.Equal(t, "b", elems[0].Info.Name)
	})

	t.Run("filter with no matches", func(t *testing.T) {
		elems := reg.List("nonexistent")
		require.Empty(t, elems)
	})
}

func TestRegistry_GetInfo(t *testing.T) {
	t.Parallel()

	reg := New[*mockPlugin]()
	require.NoError(t, reg.Register(
		Info{Name: "test", Description: "desc", Tags: []string{"t1"}},
		NewBuilder(defaultMockConfig, mockBuilder),
	))

	t.Run("existing plugin", func(t *testing.T) {
		info, err := reg.Get("test")
		require.NoError(t, err)
		require.Equal(t, "test", info.Info.Name)
		require.Equal(t, "desc", info.Info.Description)
		require.Equal(t, []string{"t1"}, info.Info.Tags)
	})

	t.Run("missing plugin", func(t *testing.T) {
		_, err := reg.Get("missing")
		require.ErrorIs(t, err, ErrNotFound)
	})
}

func TestRegistry_Exists(t *testing.T) {
	t.Parallel()

	reg := New[*mockPlugin]()
	info := Info{Name: "test", Description: "test plugin"}
	require.NoError(t, reg.Register(info, NewBuilder(defaultMockConfig, mockBuilder)))

	require.True(t, reg.Exists("test"))
	require.False(t, reg.Exists("missing"))
}

// -----------------------------------------------------------------------------
// Deep Merge Behavior Tests
//
// This test documents how JSON config merging works with the registry.
// The k8s json library performs DEEP merging: unspecified fields at any
// nesting level retain their default values.
//
// Reference this test to understand merge behavior for:
// - Value fields (string, int)
// - Pointer fields (*string)
// - Nested structs
// - Optional nested structs (pointer to struct)
// - Inline embedded structs
// -----------------------------------------------------------------------------

// NestedConfig is a nested struct with multiple fields to demonstrate deep merge.
type NestedConfig struct {
	Alpha    string  `json:"alpha"`
	Beta     int     `json:"beta"`
	Gamma    string  `json:"gamma"`
	Optional *string `json:"optional,omitempty"`
}

// EmbeddedConfig is embedded inline to test top-level field merging.
type EmbeddedConfig struct {
	EmbeddedValue    string  `json:"embedded-value"`
	EmbeddedOptional *string `json:"embedded-optional,omitempty"`
}

// DeepMergeConfig demonstrates all JSON merge behaviors.
// This struct is the reference for how config merging works.
type DeepMergeConfig struct {
	// Value fields - unset fields keep defaults
	Name  string `json:"name"`
	Count int    `json:"count"`

	// Pointer fields - nil vs omitted vs set
	Optional     *string `json:"optional"`
	OptionalOmit *string `json:"optional-omit,omitempty"`

	// Nested struct (required) - deep merges
	Nested NestedConfig `json:"nested"`

	// Nested struct pointer (optional) - nil by default, set creates it
	OptionalNested *NestedConfig `json:"optional-nested,omitempty"`

	// Inline embedded struct - fields merge at top level
	EmbeddedConfig `json:",inline"`
}

func defaultDeepMergeConfig() DeepMergeConfig {
	optional := "default-optional"
	optionalOmit := "default-optional-omit"
	nestedOptional := "nested-default-optional"
	embeddedOptional := "embedded-default-optional"

	return DeepMergeConfig{
		Name:         "default-name",
		Count:        100,
		Optional:     &optional,
		OptionalOmit: &optionalOmit,
		Nested: NestedConfig{
			Alpha:    "default-alpha",
			Beta:     200,
			Gamma:    "default-gamma",
			Optional: &nestedOptional,
		},
		OptionalNested: nil, // optional nested is nil by default
		EmbeddedConfig: EmbeddedConfig{
			EmbeddedValue:    "default-embedded",
			EmbeddedOptional: &embeddedOptional,
		},
	}
}

func deepMergeBuilder(cfg DeepMergeConfig) (DeepMergeConfig, error) {
	return cfg, nil
}

func TestBuild_DeepMerge(t *testing.T) {
	t.Parallel()

	// Helper to create a string pointer
	ptr := func(s string) *string { return &s }

	tests := []struct {
		name     string
		input    string // JSON input (empty string = nil)
		expected func() DeepMergeConfig
	}{
		{
			name:     "nil_input_uses_all_defaults",
			input:    "",
			expected: defaultDeepMergeConfig,
		},
		{
			name:     "empty_json_uses_all_defaults",
			input:    "{}",
			expected: defaultDeepMergeConfig,
		},
		{
			name:  "partial_json_top_level_value_override",
			input: `{"name": "custom"}`,
			expected: func() DeepMergeConfig {
				cfg := defaultDeepMergeConfig()
				cfg.Name = "custom"
				return cfg
			},
		},
		{
			name:  "pointer_field_omitted_keeps_default",
			input: `{"name": "x"}`,
			expected: func() DeepMergeConfig {
				cfg := defaultDeepMergeConfig()
				cfg.Name = "x"
				// All pointer fields unchanged - they keep defaults
				return cfg
			},
		},
		{
			name:  "pointer_field_explicit_null_clears",
			input: `{"optional": null}`,
			expected: func() DeepMergeConfig {
				cfg := defaultDeepMergeConfig()
				cfg.Optional = nil // explicit null clears the pointer
				return cfg
			},
		},
		{
			name:  "pointer_field_set_to_value",
			input: `{"optional": "new-value"}`,
			expected: func() DeepMergeConfig {
				cfg := defaultDeepMergeConfig()
				cfg.Optional = ptr("new-value")
				return cfg
			},
		},
		{
			name: "nested_struct_partial_deep_merges",
			// Default nested: {alpha: "default-alpha", beta: 200, gamma: "default-gamma"}
			// Input nested:   {beta: 99}
			// Result nested:  {alpha: "default-alpha", beta: 99, gamma: "default-gamma"}
			input: `{"nested": {"beta": 99}}`,
			expected: func() DeepMergeConfig {
				cfg := defaultDeepMergeConfig()
				cfg.Nested.Beta = 99 // only beta changes
				return cfg
			},
		},
		{
			name:  "optional_nested_nil_by_default",
			input: "",
			expected: func() DeepMergeConfig {
				cfg := defaultDeepMergeConfig()
				// OptionalNested is already nil in defaults
				return cfg
			},
		},
		{
			name:  "optional_nested_struct_created_when_set",
			input: `{"optional-nested": {"alpha": "new"}}`,
			expected: func() DeepMergeConfig {
				cfg := defaultDeepMergeConfig()
				// OptionalNested is created with zero values + specified fields
				// (no defaults since the pointer was nil)
				cfg.OptionalNested = &NestedConfig{
					Alpha:    "new",
					Beta:     0,  // zero value
					Gamma:    "", // zero value
					Optional: nil,
				}
				return cfg
			},
		},
		{
			name:  "inline_embedded_fields_merge_at_top_level",
			input: `{"embedded-value": "custom"}`,
			expected: func() DeepMergeConfig {
				cfg := defaultDeepMergeConfig()
				cfg.EmbeddedValue = "custom"
				return cfg
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			reg := New[DeepMergeConfig]()
			info := Info{Name: "test", Description: "deep merge test"}
			require.NoError(t, reg.Register(
				info, NewBuilder(defaultDeepMergeConfig, deepMergeBuilder),
			))

			var input json.RawMessage
			if tt.input != "" {
				input = []byte(tt.input)
			}

			cfg, err := Build(reg, "test", input)
			require.NoError(t, err)
			require.Equal(t, tt.expected(), cfg)
		})
	}
}

// -----------------------------------------------------------------------------
// BuildElementsFromConfig Tests
// -----------------------------------------------------------------------------

// newPopulatedRegistry creates a registry with known plugins for
// BuildElementsFromConfig tests. Plugins:
//
//	"alpha"   — tags: default, phase-a
//	"beta"    — tags: default, phase-b
//	"gamma"   — tags: phase-a          (not default)
//	"delta"   — no tags
func newPopulatedRegistry(t *testing.T) Registry[*mockPlugin] {
	t.Helper()
	reg := New[*mockPlugin]()
	require.NoError(t, reg.Register(
		Info{
			Name: "alpha", Description: "alpha plugin",
			Tags: []string{DefaultTag, "phase-a"},
		},
		NewBuilder(defaultMockConfig, mockBuilder),
	))
	require.NoError(t, reg.Register(
		Info{
			Name: "beta", Description: "beta plugin",
			Tags: []string{DefaultTag, "phase-b"},
		},
		NewBuilder(defaultMockConfig, mockBuilder),
	))
	require.NoError(t, reg.Register(
		Info{Name: "gamma", Description: "gamma plugin", Tags: []string{"phase-a"}},
		NewBuilder(defaultMockConfig, mockBuilder),
	))
	require.NoError(t, reg.Register(
		Info{Name: "delta", Description: "delta plugin"},
		NewBuilder(defaultMockConfig, mockBuilder),
	))
	return reg
}

func TestBuildElementsFromConfig(t *testing.T) {
	t.Parallel()

	t.Run("default preset builds default-tagged plugins", func(t *testing.T) {
		reg := newPopulatedRegistry(t)
		results, err := BuildElements(reg, BuildConfig{
			Preset: DefaultPreset,
		})
		require.NoError(t, err)
		require.Len(t, results, 2) // alpha + beta
	})

	t.Run("empty preset treated as default", func(t *testing.T) {
		reg := newPopulatedRegistry(t)
		results, err := BuildElements(reg, BuildConfig{})
		require.NoError(t, err)
		require.Len(t, results, 2)
	})

	t.Run("default preset with filter narrows results", func(t *testing.T) {
		reg := newPopulatedRegistry(t)
		// default + phase-a → only alpha has both tags
		results, err := BuildElements(reg, BuildConfig{Preset: DefaultPreset}, "phase-a")
		require.NoError(t, err)
		require.Len(t, results, 1)
	})

	t.Run("full preset builds all matching filters", func(t *testing.T) {
		reg := newPopulatedRegistry(t)
		// phase-a filter → alpha + gamma
		results, err := BuildElements(reg, BuildConfig{Preset: FullPreset}, "phase-a")
		require.NoError(t, err)
		require.Len(t, results, 2)
	})

	t.Run("full preset no filters builds everything", func(t *testing.T) {
		reg := newPopulatedRegistry(t)
		results, err := BuildElements(reg, BuildConfig{Preset: FullPreset})
		require.NoError(t, err)
		require.Len(t, results, 4)
	})

	t.Run("none preset builds nothing", func(t *testing.T) {
		reg := newPopulatedRegistry(t)
		results, err := BuildElements(reg, BuildConfig{Preset: NonePreset})
		require.NoError(t, err)
		require.Empty(t, results)
	})

	t.Run("unknown preset returns error", func(t *testing.T) {
		reg := newPopulatedRegistry(t)
		_, err := BuildElements(reg, BuildConfig{Preset: "bogus"})
		require.Error(t, err)
		require.Contains(t, err.Error(), "unknown preset")
	})

	t.Run("include adds plugins to preset selection", func(t *testing.T) {
		reg := newPopulatedRegistry(t)
		results, err := BuildElements(reg, BuildConfig{
			Preset:  NonePreset,
			Include: []string{"gamma", "delta"},
		})
		require.NoError(t, err)
		require.Len(t, results, 2)
	})

	t.Run("include does not duplicate preset entries", func(t *testing.T) {
		reg := newPopulatedRegistry(t)
		results, err := BuildElements(reg, BuildConfig{
			Preset:  DefaultPreset,
			Include: []string{"alpha"}, // already in default set
		})
		require.NoError(t, err)
		require.Len(t, results, 2) // still alpha + beta
	})

	t.Run("exclude removes from preset selection", func(t *testing.T) {
		reg := newPopulatedRegistry(t)
		results, err := BuildElements(reg, BuildConfig{
			Preset:  DefaultPreset,
			Exclude: []string{"alpha"},
		})
		require.NoError(t, err)
		require.Len(t, results, 1) // only beta
	})

	t.Run("exclude removes included plugins", func(t *testing.T) {
		reg := newPopulatedRegistry(t)
		results, err := BuildElements(reg, BuildConfig{
			Preset:  NonePreset,
			Include: []string{"alpha", "beta"},
			Exclude: []string{"alpha"},
		})
		require.NoError(t, err)
		require.Len(t, results, 1) // only beta
	})

	t.Run("configure adds unbuilt plugins", func(t *testing.T) {
		reg := newPopulatedRegistry(t)
		results, err := BuildElements(reg, BuildConfig{
			Preset: NonePreset,
			Configure: map[string]json.RawMessage{
				"delta": []byte(`{"name":"custom"}`),
			},
		})
		require.NoError(t, err)
		require.Len(t, results, 1)
		require.Equal(t, "custom", results["delta"].config.Name)
	})

	t.Run("configure provides config to preset plugins", func(t *testing.T) {
		reg := newPopulatedRegistry(t)
		results, err := BuildElements(reg, BuildConfig{
			Preset: DefaultPreset,
			Configure: map[string]json.RawMessage{
				"alpha": []byte(`{"name":"override"}`),
			},
		})
		require.NoError(t, err)
		require.Len(t, results, 2)

		var found bool
		for _, r := range results {
			if r.config.Name == "override" {
				found = true
			}
		}
		require.True(t, found, "alpha should have overridden config")
	})

	t.Run("include not found returns error", func(t *testing.T) {
		reg := newPopulatedRegistry(t)
		_, err := BuildElements(reg, BuildConfig{
			Preset:  NonePreset,
			Include: []string{"nonexistent"},
		})
		require.ErrorIs(t, err, ErrNotFound)
	})

	t.Run("configure not found returns error", func(t *testing.T) {
		reg := newPopulatedRegistry(t)
		_, err := BuildElements(reg, BuildConfig{
			Preset: NonePreset,
			Configure: map[string]json.RawMessage{
				"nonexistent": []byte(`{}`),
			},
		})
		require.ErrorIs(t, err, ErrNotFound)
	})
}
