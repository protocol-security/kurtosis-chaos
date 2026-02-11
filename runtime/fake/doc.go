// Package fake provides a fake runtime for testing without Kubernetes.
//
// # Usage
//
//	rt := fake.NewRuntime("test-ns",
//	    fake.WithPods(pod),
//	    fake.WithPodLogs(map[string]string{"pod-1": "logs"}),
//	)
//
//	pods, err := rt.ListPods(ctx, metav1.ListOptions{})
//
// # Error Injection
//
//	rt := fake.NewRuntime("test-ns",
//	    fake.WithListPodsError(errors.New("k8s unavailable")),
//	)
package fake
