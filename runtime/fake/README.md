# Fake Runtime

In-memory runtime implementation for unit testing without Kubernetes or Kurtosis.

## Usage

```go
// Basic
rt := fake.NewRuntime("test-namespace")

// With test data
rt := fake.NewRuntime("test-ns",
    fake.WithPods(pod1, pod2),
    fake.WithWorkflow(wf),
    fake.WithPodLogs(map[string]string{"pod-1": "log content"}),
)

// With error injection
rt := fake.NewRuntime("test-ns",
    fake.WithListPodsError(errors.New("k8s unavailable")),
)
```

## Options

- `WithPods(...*corev1.Pod)` - Add pods
- `WithEvents(...*corev1.Event)` - Add events
- `WithWorkflow(*v1alpha1.Workflow)` - Set workflow
- `WithPodLogs(map[string]string)` - Set log content
- `WithPreviousPodLogs(map[string]string)` - Set previous log content
- `WithGetPodError(error)` - Inject GetPod error
- `WithListPodsError(error)` - Inject ListPods error
- `WithGetLogsError(error)` - Inject GetLogs error
- `WithListEventsError(error)` - Inject ListEvents error
- `WithGetError(error)` - Inject Get error
