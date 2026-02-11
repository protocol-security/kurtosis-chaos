package artifact

import (
	"github.com/protocol-security/kurtosis-chaos/registry"
)

type Preset registry.Preset

const (
	DefaultPreset Preset = Preset(registry.DefaultPreset)
	NonePreset    Preset = Preset(registry.NonePreset)
	FullPreset    Preset = Preset(registry.FullPreset)
)

const (
	// DefaultCollectorTag marks a collector for inclusion in the default preset.
	DefaultCollectorTag = "default"
)

// CollectorsConfig controls which collectors are built from the registry.
type CollectorsConfig struct {
	registry.BuildConfig `json:",inline"`
}
