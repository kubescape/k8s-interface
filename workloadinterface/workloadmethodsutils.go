package workloadinterface

import (
	"fmt"
	"strings"
)

func PodSpec(kind string) []string {
	switch kind {
	case "Pod", "Namespace":
		return []string{"spec"}
	case "CronJob":
		return []string{"spec", "jobTemplate", "spec", "template", "spec"}
	default:
		return []string{"spec", "template", "spec"}
	}
}

func PodMetadata(kind string) []string {
	switch kind {
	case "Pod", "Namespace", "Secret":
		return []string{"metadata"}
	case "CronJob":
		return []string{"spec", "jobTemplate", "spec", "template", "metadata"}
	default:
		return []string{"spec", "template", "metadata"}
	}
}

// InspectWorkload - // DEPRECATED
func InspectWorkload(workload interface{}, scopes ...string) (val interface{}, k bool) {
	return InspectMap(workload, scopes...)
}

func getReplicasetNameFromPod(podName, podTemplateHash string) (string, error) {
	// Example pod name: pod-name-123-456
	// Example podTemplateHash: 123
	// Return value: pod-name-123

	// The replicaset is named <deployment>-<podTemplateHash>, so the hash must
	// follow a "-" with a non-empty name before it. Take the last match, since
	// the deployment name can contain the hash too.
	i := strings.LastIndex(podName, "-"+podTemplateHash)
	if podTemplateHash == "" || i < 1 {
		return "", fmt.Errorf("failed to get replicaset name from pod name: %s", podName)
	}

	// Keep the pod name up to the end of the template hash.
	replicasetName := podName[:i+1+len(podTemplateHash)]

	if replicasetName == podName {
		return "", fmt.Errorf("failed to get replicaset name from pod name: %s", podName)
	}
	return replicasetName, nil
}
