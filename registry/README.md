# registry

Generic plugin registry with tag-based selection and JSON config merging.

## Usage

### Register a plugin

```go
reg := registry.New[MyPlugin]()

err := reg.Register(
    registry.Info{
        Name:        "my-plugin",
        Description: "does something useful",
        Tags:        []string{registry.DefaultTag, "network"},
    },
    registry.NewBuilder(DefaultConfig, NewMyPlugin),
)
```

`NewBuilder` wraps a typed constructor so JSON config fields are deep-merged into defaults.
Unset fields retain default values.

### Build a single plugin

```go
instance, err := registry.Build(reg, "my-plugin", jsonConfig) // nil config uses defaults
```

### Batch build with presets

```go
elements, err := registry.BuildElements(reg, registry.BuildConfig{
    Preset:    registry.DefaultPreset,
    Include:   []string{"extra-plugin"},
    Exclude:   []string{"unwanted-plugin"},
    Configure: map[string]json.RawMessage{
        "my-plugin": json.RawMessage(`{"timeout": "10s"}`),
    },
}, "network") // optional additional tag filter
```

## Presets

| Preset          | Behavior                          |
|-----------------|-----------------------------------|
| `DefaultPreset` | Builds plugins tagged `"default"` |
| `FullPreset`    | Builds all registered plugins     |
| `NonePreset`    | Starts with an empty set          |

An empty preset string is treated as `DefaultPreset`.

## Domain registries

Domain packages wrap `Registry[T]` with typed facades and register plugins via `MustRegister`
in `init()`:

| Package    | Type                | Example tags                            |
|------------|---------------------|-----------------------------------------|
| `health`   | `Metric`            | `pre-injection`, `post-injection`       |
| `chaos`    | `WorkflowGenerator` | `network`, `stress`, `time`, `pod`, `io`|
| `artifact` | `Collector`         | `default`, `snapshot`, `recorder`       |
