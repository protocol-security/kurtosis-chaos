package registry

import "encoding/json"

// Preset controls which plugins are selected during batch building.
type Preset string

const (
	// DefaultPreset selects plugins tagged with DefaultTag.
	DefaultPreset Preset = "default"
	// NonePreset starts with an empty set.
	NonePreset Preset = "none"
	// FullPreset selects all registered plugins.
	FullPreset Preset = "full"
	// DefaultTag marks a plugin for inclusion in the default preset. Domain packages define their
	// own tag constants
	DefaultTag = "default"
)

// BuildConfig controls how BuildElements selects and configures plugin instances.
type BuildConfig struct {
	// Preset selects the starting set; defaults to DefaultPreset.
	Preset Preset `json:"preset"`
	// Include adds named elements not already in the set.
	Include []string `json:"include,omitempty"`
	// Exclude removes named elements from the set.
	Exclude []string `json:"exclude,omitempty"`
	// Configure maps element names to JSON config. Used for Preset/Include elements if present,
	// and any keys not in the final set are also built.
	Configure map[string]json.RawMessage `json:"configure,omitempty"`
}
