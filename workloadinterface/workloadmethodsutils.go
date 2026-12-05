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

// The API server cuts a generateName prefix to maxGeneratedNameLength
// characters, then appends a random suffix of generatedSuffixLength characters
// (see k8s.io/apiserver/pkg/storage/names).
const (
	maxGeneratedNameLength = 58
	generatedSuffixLength  = 5
)

func getReplicasetNameFromPod(podName, podTemplateHash string) (string, error) {
	// Example pod name: pod-name-123-456
	// Example podTemplateHash: 123
	// Return value: pod-name-123

	// The replicaset is named <deployment>-<podTemplateHash>, and its pods get
	// the generateName "<replicaset>-". So the hash follows a "-" with a
	// non-empty name before it, and ends where the generated suffix starts.
	if podTemplateHash != "" {
		hashSuffix := "-" + podTemplateHash

		// A 58-character replicaset name loses the "-" before the generated
		// suffix to the truncation, so the hash ends where the name was cut.
		if len(podName) == maxGeneratedNameLength+generatedSuffixLength {
			replicasetName := podName[:maxGeneratedNameLength]
			if len(replicasetName) > len(hashSuffix) && strings.HasSuffix(replicasetName, hashSuffix) {
				return replicasetName, nil
			}
		}

		// Otherwise the "-" before the generated suffix follows the hash. That
		// suffix has no "-", but the deployment name can contain the hash too,
		// so take the last match.
		if i := strings.LastIndex(podName, hashSuffix+"-"); i > 0 {
			return podName[:i+len(hashSuffix)], nil
		}
	}
	return "", fmt.Errorf("failed to get replicaset name from pod name: %s", podName)
}
