// Package registry provides a generic, thread-safe plugin registry with tag-based selection and
// JSON config merging.
//
// Plugins register with a name, description, tags, and a builder function. The builder accepts
// JSON configuration that is deep-merged into defaults—unset fields retain default values.
//
// Domain packages (health, chaos, artifact) wrap Registry[T] with typed facades and register
// plugins via MustRegister in init().
//
// Use [Build] to construct a single plugin by name, or [BuildElements] to batch-construct plugins
// using presets (default, full, none) with Include, Exclude, and Configure overrides.
package registry
