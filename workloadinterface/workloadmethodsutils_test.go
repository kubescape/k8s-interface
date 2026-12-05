package workloadinterface

import (
	"fmt"
	"strings"
	"testing"
)

func TestGetReplicasetNameFromPod(t *testing.T) {
	tt := []struct {
		podName         string
		podTemplateHash string
		want            string
		wantErr         error
	}{
		{
			podName:         "pod-name-123-456",
			podTemplateHash: "123",
			want:            "pod-name-123",
			wantErr:         nil,
		},
		{
			podName:         "pod-name-789-012",
			podTemplateHash: "789",
			want:            "pod-name-789",
			wantErr:         nil,
		},
		{
			podName:         "bla-pod-name-abc2236-def",
			podTemplateHash: "abc2236",
			want:            "bla-pod-name-abc2236",
			wantErr:         nil,
		},
		{
			podName:         "pod-name",
			podTemplateHash: "123",
			want:            "",
			wantErr:         fmt.Errorf("failed to get replicaset name from pod name: pod-name"),
		},
		{
			// the name starts with the hash, so no deployment name precedes it
			podName:         "web-0",
			podTemplateHash: "web",
			want:            "",
			wantErr:         fmt.Errorf("failed to get replicaset name from pod name: web-0"),
		},
		{
			// the deployment is named like the hash
			podName:         "7d4f8c9b6-7d4f8c9b6-x2k4l",
			podTemplateHash: "7d4f8c9b6",
			want:            "7d4f8c9b6-7d4f8c9b6",
			wantErr:         nil,
		},
		{
			// the deployment name contains the hash too
			podName:         "cache-7d4f8c9b6-api-7d4f8c9b6-x2k4l",
			podTemplateHash: "7d4f8c9b6",
			want:            "cache-7d4f8c9b6-api-7d4f8c9b6",
			wantErr:         nil,
		},
		{
			// the generated suffix starts with the hash
			podName:         "web-678-6789b",
			podTemplateHash: "678",
			want:            "web-678",
			wantErr:         nil,
		},
		{
			// a 57-character replicaset name gives a 63-character pod name, here
			// with a generated suffix that starts with the hash
			podName:         strings.Repeat("a", 53) + "-678" + "-678bc",
			podTemplateHash: "678",
			want:            strings.Repeat("a", 53) + "-678",
			wantErr:         nil,
		},
		{
			// the hash does not follow a "-"
			podName:         "web7d4f8c9b6-x2k4l",
			podTemplateHash: "7d4f8c9b6",
			want:            "",
			wantErr:         fmt.Errorf("failed to get replicaset name from pod name: web7d4f8c9b6-x2k4l"),
		},
		{
			// the pod has the replicaset name, without a suffix
			podName:         "web-7d4f8c9b6",
			podTemplateHash: "7d4f8c9b6",
			want:            "",
			wantErr:         fmt.Errorf("failed to get replicaset name from pod name: web-7d4f8c9b6"),
		},
		{
			// generateName truncates the base name to 58 characters, so the "-"
			// after a 58-character replicaset name is cut
			podName:         strings.Repeat("a", 48) + "-7d4f8c9b6" + "x2k4l",
			podTemplateHash: "7d4f8c9b6",
			want:            strings.Repeat("a", 48) + "-7d4f8c9b6",
			wantErr:         nil,
		},
		{
			// the same truncation, with a deployment name that contains the hash
			podName:         "cache-7d4f8c9b6-" + strings.Repeat("a", 32) + "-7d4f8c9b6" + "x2k4l",
			podTemplateHash: "7d4f8c9b6",
			want:            "cache-7d4f8c9b6-" + strings.Repeat("a", 32) + "-7d4f8c9b6",
			wantErr:         nil,
		},
		{
			// no hash to look for
			podName:         "web-7d4f8c9b6-x2k4l",
			podTemplateHash: "",
			want:            "",
			wantErr:         fmt.Errorf("failed to get replicaset name from pod name: web-7d4f8c9b6-x2k4l"),
		},
	}

	for _, tc := range tt {
		t.Run(fmt.Sprintf("podName=%s, podTemplateHash=%s", tc.podName, tc.podTemplateHash), func(t *testing.T) {
			got, err := getReplicasetNameFromPod(tc.podName, tc.podTemplateHash)

			if got != tc.want {
				t.Errorf("got %s, want %s", got, tc.want)
			}

			if (err != nil && tc.wantErr == nil) || (err == nil && tc.wantErr != nil) || (err != nil && tc.wantErr != nil && err.Error() != tc.wantErr.Error()) {
				t.Errorf("got error %v, want error %v", err, tc.wantErr)
			}
		})
	}
}
