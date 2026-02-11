package fake

import (
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// PodOption configures a test pod.
type PodOption func(*corev1.Pod)

// CreateTestPod creates a pod for testing purposes with the given name and namespace.
// Additional options can be provided to customize the pod.
func CreateTestPod(name, namespace string, opts ...PodOption) *corev1.Pod {
	pod := &corev1.Pod{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
			Labels:    make(map[string]string),
		},
		Spec: corev1.PodSpec{
			Containers: []corev1.Container{
				{Name: "main", Image: "nginx:latest"},
			},
		},
		Status: corev1.PodStatus{
			Phase: corev1.PodRunning,
		},
	}

	for _, opt := range opts {
		opt(pod)
	}

	return pod
}

// WithLabels adds labels to a test pod.
func WithLabels(labels map[string]string) PodOption {
	return func(pod *corev1.Pod) {
		for k, v := range labels {
			pod.Labels[k] = v
		}
	}
}

// WithAnnotations adds annotations to a test pod.
func WithAnnotations(annotations map[string]string) PodOption {
	return func(pod *corev1.Pod) {
		if pod.Annotations == nil {
			pod.Annotations = make(map[string]string)
		}
		for k, v := range annotations {
			pod.Annotations[k] = v
		}
	}
}

// WithPhase sets the pod phase.
func WithPhase(phase corev1.PodPhase) PodOption {
	return func(pod *corev1.Pod) {
		pod.Status.Phase = phase
	}
}

// WithPodIP sets the pod IP address.
func WithPodIP(ip string) PodOption {
	return func(pod *corev1.Pod) {
		pod.Status.PodIP = ip
	}
}

// WithContainer adds a container to the pod spec.
func WithContainer(name, image string) PodOption {
	return func(pod *corev1.Pod) {
		pod.Spec.Containers = append(pod.Spec.Containers, corev1.Container{
			Name:  name,
			Image: image,
		})
	}
}

// WithContainerStatus adds a complete container status to a pod including ready state and
// running/termination information.
func WithContainerStatus(containerName string, restartCount int32, ready bool) PodOption {
	return func(pod *corev1.Pod) {
		status := corev1.ContainerStatus{
			Name:         containerName,
			RestartCount: restartCount,
			Ready:        ready,
			State: corev1.ContainerState{
				Running: &corev1.ContainerStateRunning{
					StartedAt: metav1.Now(),
				},
			},
		}

		if restartCount > 0 {
			status.LastTerminationState = corev1.ContainerState{
				Terminated: &corev1.ContainerStateTerminated{
					ExitCode:   137,
					Reason:     "OOMKilled",
					FinishedAt: metav1.NewTime(time.Now().Add(-5 * time.Minute)),
				},
			}
		}

		pod.Status.ContainerStatuses = append(pod.Status.ContainerStatuses, status)
	}
}

// CreateTestEvent creates an event for testing purposes.
func CreateTestEvent(name, namespace, podName, eventType, reason, message string, timestamp time.Time) *corev1.Event {
	return &corev1.Event{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
		InvolvedObject: corev1.ObjectReference{
			Kind:      "Pod",
			Name:      podName,
			Namespace: namespace,
		},
		Type:           eventType,
		Reason:         reason,
		Message:        message,
		FirstTimestamp: metav1.Time{Time: timestamp},
		LastTimestamp:  metav1.Time{Time: timestamp},
		Count:          1,
		Source: corev1.EventSource{
			Component: "kubelet",
			Host:      "test-node",
		},
	}
}

// CreateTestEventWithComponent creates an event with a custom component and host.
func CreateTestEventWithComponent(
	name, namespace, podName, eventType, reason, message, component, host string,
	timestamp time.Time, count int32,
) *corev1.Event {
	return &corev1.Event{
		ObjectMeta: metav1.ObjectMeta{
			Name:      name,
			Namespace: namespace,
		},
		InvolvedObject: corev1.ObjectReference{
			Kind:      "Pod",
			Name:      podName,
			Namespace: namespace,
		},
		Type:           eventType,
		Reason:         reason,
		Message:        message,
		FirstTimestamp: metav1.Time{Time: timestamp},
		LastTimestamp:  metav1.Time{Time: timestamp},
		Count:          count,
		Source: corev1.EventSource{
			Component: component,
			Host:      host,
		},
	}
}
