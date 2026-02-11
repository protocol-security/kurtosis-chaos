package registry

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
)

// Sentinel errors returned by registry operations.
var (
	ErrAlreadyRegistered = errors.New("element with same name already registered")
	ErrNotFound          = errors.New("element not found")
	ErrInvalidName       = errors.New("invalid element name")
	ErrInvalidInfo       = errors.New("invalid info")
	ErrEmptyDescription  = errors.New("description must not be empty")
	ErrInvalidTags       = errors.New("invalid tags")
)

// Element wraps a registered plugin's metadata, options, and builder function.
type Element[T any] struct {
	Info    Info
	Options Options
	Builder Builder[T]
}

// Build creates an instance of T using the element's builder and the provided config.
func (e Element[T]) Build(config json.RawMessage) (T, error) {
	return e.Builder(config)
}

// Info describes a registered plugin.
type Info struct {
	// Name uniquely identifies the plugin within a registry.
	Name string
	// Description briefly explains what the plugin does.
	Description string
	// Tags categorize the plugin for filtering during batch builds.
	Tags []string
}

// Options configures registration behavior.
type Options struct {
	// AllowOverwrite permits a subsequent registration to replace this element.
	AllowOverwrite bool
}

// Option is a functional option for configuring Options.
type Option func(*Options)

// AllowOverwrite returns an option that permits re-registration of an element.
func AllowOverwrite() Option {
	return func(o *Options) {
		o.AllowOverwrite = true
	}
}

// Registry is a thread-safe store for named elements of type T.
type Registry[T any] interface {
	// Register adds an element to the registry. Returns ErrAlreadyRegistered if the name exists
	// and AllowOverwrite was not set on the existing element.
	Register(info Info, builder Builder[T], opts ...Option) error

	// Get retrieves an element by name. Returns ErrNotFound if the name is not registered.
	Get(name string) (Element[T], error)

	// List returns all elements, optionally filtered to those having all specified tags.
	List(tags ...string) []Element[T]

	// Exists returns true if an element with the given name is registered.
	Exists(name string) bool
}

type registry[T any] struct {
	mu       sync.RWMutex
	elements map[string]Element[T]
}

// New creates an empty Registry for type T.
func New[T any]() Registry[T] {
	return &registry[T]{
		elements: make(map[string]Element[T]),
	}
}

func (r *registry[T]) Register(info Info, builder Builder[T], opts ...Option) error {
	if strings.TrimSpace(info.Name) == "" {
		return fmt.Errorf("%w: %w", ErrInvalidInfo, ErrInvalidName)
	}
	if strings.TrimSpace(info.Description) == "" {
		return fmt.Errorf("%w: %w", ErrInvalidInfo, ErrEmptyDescription)
	}

	seenTags := make(map[string]struct{})
	for _, tag := range info.Tags {
		if _, exists := seenTags[tag]; exists {
			return fmt.Errorf("%w: %w: duplicate tag %q", ErrInvalidInfo, ErrInvalidTags, tag)
		}
		seenTags[tag] = struct{}{}
	}

	options := Options{}
	for _, opt := range opts {
		opt(&options)
	}

	r.mu.Lock()
	defer r.mu.Unlock()

	if existing, exists := r.elements[info.Name]; exists {
		if !existing.Options.AllowOverwrite {
			return fmt.Errorf("%w: %s", ErrAlreadyRegistered, info.Name)
		}
	}

	r.elements[info.Name] = Element[T]{
		Info:    info,
		Options: options,
		Builder: builder,
	}
	return nil
}

func (r *registry[T]) Get(name string) (Element[T], error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	elem, exists := r.elements[name]
	if !exists {
		return Element[T]{}, fmt.Errorf("%w: %s", ErrNotFound, name)
	}
	return elem, nil
}

func (r *registry[T]) List(tags ...string) []Element[T] {
	r.mu.RLock()
	defer r.mu.RUnlock()

	elems := make([]Element[T], 0, len(r.elements))
	for _, e := range r.elements {
		if len(tags) == 0 || hasAllTags(e.Info.Tags, tags) {
			elems = append(elems, e)
		}
	}
	return elems
}

func (r *registry[T]) Exists(name string) bool {
	r.mu.RLock()
	defer r.mu.RUnlock()
	_, exists := r.elements[name]
	return exists
}

func hasAllTags(have, want []string) bool {
	for _, w := range want {
		found := false
		for _, h := range have {
			if h == w {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}
