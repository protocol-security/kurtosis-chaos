package registry

import (
	"encoding/json"
	"fmt"

	k8sjson "k8s.io/apimachinery/pkg/util/json"
)

// Builder constructs an instance of T from JSON config.
type Builder[T any] func(config json.RawMessage) (T, error)

// NewBuilder wraps a typed constructor to accept JSON config. JSON fields are deep-merged into
// defaults—missing fields retain default values. Uses the k8s json library for consistency.
func NewBuilder[C any, T any](defaults func() C, build func(C) (T, error)) Builder[T] {
	return func(raw json.RawMessage) (T, error) {
		var zero T
		cfg := defaults()
		if len(raw) > 0 && string(raw) != "null" {
			if err := k8sjson.Unmarshal(raw, &cfg); err != nil {
				return zero, err
			}
		}
		return build(cfg)
	}
}

// Build retrieves an element by name and constructs it with the provided config. Pass nil to use
// the element's default configuration.
func Build[T any](r Registry[T], name string, config json.RawMessage) (T, error) {
	var zero T
	elem, err := r.Get(name)
	if err != nil {
		return zero, err
	}
	return elem.Build(config)
}

// BuildElements constructs a set of elements based on the build config. Optional tags further
// constrain which elements are selected from the preset. The pipeline is:
//  1. Select elements matching preset and tags, using Configure for config if present
//  2. Include adds named elements not already selected, using Configure for config if present
//  3. Exclude removes named elements
//  4. Any Configure keys not yet built are also built
func BuildElements[T any](r Registry[T], c BuildConfig, tags ...string) (map[string]T, error) {
	results := make(map[string]T)

	switch c.Preset {
	case DefaultPreset, "":
		t := []string{DefaultTag}
		t = append(t, tags...)
		for _, elem := range r.List(t...) {
			built, err := elem.Build(c.Configure[elem.Info.Name])
			if err != nil {
				return nil, err
			}
			results[elem.Info.Name] = built
		}
	case FullPreset:
		for _, elem := range r.List(tags...) {
			built, err := elem.Build(c.Configure[elem.Info.Name])
			if err != nil {
				return nil, err
			}
			results[elem.Info.Name] = built
		}
	case NonePreset:
	default:
		return nil, fmt.Errorf("unknown preset %q", c.Preset)
	}

	for _, name := range c.Include {
		if _, ok := results[name]; !ok {
			built, err := Build(r, name, c.Configure[name])
			if err != nil {
				return nil, err
			}
			results[name] = built
		}
	}

	for _, name := range c.Exclude {
		delete(results, name)
	}

	for name, config := range c.Configure {
		if _, ok := results[name]; !ok {
			instance, err := Build(r, name, config)
			if err != nil {
				return nil, err
			}
			results[name] = instance
		}
	}

	return results, nil
}
