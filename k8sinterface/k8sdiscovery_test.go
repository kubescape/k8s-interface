package k8sinterface

import (
	"fmt"
	"testing"

	"github.com/stretchr/testify/assert"

	wlidpkg "github.com/armosec/utils-k8s-go/wlid"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

func TestResourceGroupToString(t *testing.T) {
	InitializeMapResourcesMock()

	allResources := ResourceGroupToString("*", "*", "*")
	expectedTotal := 0
	for _, gvs := range GetAllResourceGroupMappings() {
		expectedTotal += len(gvs)
	}
	if len(allResources) != expectedTotal {
		t.Errorf("Expected len: %d, received: %d", expectedTotal, len(allResources))
	}
	pod := ResourceGroupToString("*", "*", "Pod")
	if len(pod) == 0 || pod[0] != "/v1/pods" {
		t.Errorf("pod: %v", pod)
	}
	deployments := ResourceGroupToString("*", "*", "Deployment")
	if len(deployments) == 0 || deployments[0] != "apps/v1/deployments" {
		t.Errorf("deployments: %v", deployments)
	}
	cronjobs := ResourceGroupToString("*", "*", "cronjobs")
	if len(cronjobs) == 0 || cronjobs[0] != "batch/v1/cronjobs" {
		t.Errorf("cronjobs: %v", cronjobs)
	}
}

func TestGetGroupVersionResource(t *testing.T) {
	InitializeMapResourcesMock()
	wlid := "wlid://cluster-david-v1/namespace-default/deployment-nginx-deployment"
	r, err := GetGroupVersionResource(wlidpkg.GetKindFromWlid(wlid))
	if err != nil {
		t.Error(err)
		return
	}
	if r.Group != "apps" {
		t.Errorf("wrong group")
	}
	if r.Version != "v1" {
		t.Errorf("wrong Version")
	}
	if r.Resource != "deployments" {
		t.Errorf("wrong Resource")
	}

	r2, err := GetGroupVersionResource("NetworkPolicy")
	if err != nil {
		t.Error(err)
		return
	}
	if r2.Resource != "networkpolicies" {
		t.Errorf("wrong Resource")
	}
}

// Kinds whose singular name already ends in "s", such as the *Class kinds, are
// served under the plural "<kind>es". Discovery lists them that way, so a lookup
// by kind has to find them.
func TestGetGroupVersionResourceKindEndingInS(t *testing.T) {
	InitializeMapResourcesMock()

	tests := []struct {
		kind     string
		expected schema.GroupVersionResource
	}{
		{"IngressClass", schema.GroupVersionResource{Group: "networking.k8s.io", Version: "v1", Resource: "ingressclasses"}},
		{"PriorityClass", schema.GroupVersionResource{Group: "scheduling.k8s.io", Version: "v1", Resource: "priorityclasses"}},
		{"RuntimeClass", schema.GroupVersionResource{Group: "node.k8s.io", Version: "v1", Resource: "runtimeclasses"}},
		{"StorageClass", schema.GroupVersionResource{Group: "storage.k8s.io", Version: "v1", Resource: "storageclasses"}},
		{"Ingress", schema.GroupVersionResource{Group: "networking.k8s.io", Version: "v1", Resource: "ingresses"}},
		{"VolumeSnapshotClass", schema.GroupVersionResource{Group: "snapshot.storage.k8s.io", Version: "v1", Resource: "volumesnapshotclasses"}},
		{"ComponentStatus", schema.GroupVersionResource{Group: "", Version: "v1", Resource: "componentstatuses"}},
	}

	for _, tt := range tests {
		t.Run(tt.kind, func(t *testing.T) {
			gvr, err := GetGroupVersionResource(tt.kind)
			assert.NoError(t, err)
			assert.Equal(t, tt.expected, gvr)
			assert.True(t, IsKindKubernetes(tt.kind))
		})
	}
}

func TestIsNamespaceScope(t *testing.T) {
	InitializeMapResourcesMock()
	assert.True(t, IsResourceInNamespaceScope("pods"))
	assert.False(t, IsResourceInNamespaceScope("nodes"))
	assert.True(t, IsNamespaceScope(&schema.GroupVersionResource{Group: "apps", Version: "v1", Resource: "deployments"}))
	assert.False(t, IsNamespaceScope(&schema.GroupVersionResource{Group: "", Version: "", Resource: "pods"}))
	assert.True(t, IsNamespaceScope(&schema.GroupVersionResource{Version: "v1", Resource: "serviceaccounts"}))
	assert.False(t, IsNamespaceScope(&schema.GroupVersionResource{Version: "v1", Resource: "nodes"}))
}

func TestInitializeMapResourcesMock(t *testing.T) {

	InitializeMapResourcesMock()
	sampleMap := map[string]string{
		"services":                        "/v1",
		"pods":                            "/v1",
		"replicationcontrollers":          "/v1",
		"podtemplates":                    "/v1",
		"namespaces":                      "/v1",
		"nodes":                           "/v1",
		"configmaps":                      "/v1",
		"secrets":                         "/v1",
		"serviceaccounts":                 "/v1",
		"persistentvolumeclaims":          "/v1",
		"limitranges":                     "/v1",
		"resourcequotas":                  "/v1",
		"daemonsets":                      "apps/v1",
		"deployments":                     "apps/v1",
		"replicasets":                     "apps/v1",
		"statefulsets":                    "apps/v1",
		"controllerrevisions":             "apps/v1",
		"jobs":                            "batch/v1",
		"cronjobs":                        "batch/v1",
		"horizontalpodautoscalers":        "autoscaling/v1",
		"podsecuritypolicies":             "policy/v1beta1",
		"poddisruptionbudgets":            "policy/v1beta1",
		"ingresses":                       "networking.k8s.io/v1",
		"networkpolicies":                 "networking.k8s.io/v1",
		"clusterroles":                    "rbac.authorization.k8s.io/v1",
		"clusterrolebindings":             "rbac.authorization.k8s.io/v1",
		"roles":                           "rbac.authorization.k8s.io/v1",
		"rolebindings":                    "rbac.authorization.k8s.io/v1",
		"mutatingwebhookconfigurations":   "admissionregistration.k8s.io/v1",
		"validatingwebhookconfigurations": "admissionregistration.k8s.io/v1",
	}

	for k, v := range sampleMap {
		v2, ok := GetSingleResourceFromGroupMapping(k)
		assert.True(t, ok)
		assert.Equal(t, v, v2, fmt.Sprintf("resource: %s", k))
	}
}

// TestMultiGroupResource covers resources that are served under more than one
// API group. The mock data exposes "ingresses" under both networking.k8s.io/v1
// and extensions/v1beta1; both must be discoverable.
func TestMultiGroupResource(t *testing.T) {
	InitializeMapResourcesMock()

	gvs, ok := GetResourceFromGroupMapping("ingresses")
	assert.True(t, ok)
	assert.Contains(t, gvs, "networking.k8s.io/v1")
	assert.Contains(t, gvs, "extensions/v1beta1")

	// wildcarded group lookup should return one triplet per group serving the resource
	triplets := ResourceGroupToString("*", "*", "Ingress")
	assert.Contains(t, triplets, "networking.k8s.io/v1/ingresses")
	assert.Contains(t, triplets, "extensions/v1beta1/ingresses")

	// pinning the group should narrow the result to that group only
	pinned := ResourceGroupToString("extensions", "", "Ingress")
	assert.Equal(t, []string{"extensions/v1beta1/ingresses"}, pinned)

	// pinning the version with a wildcarded group must only emit groups whose
	// discovered version matches. extensions only serves v1beta1 in the mock,
	// so a v1 lookup must skip it and only return networking.k8s.io/v1.
	versionPinned := ResourceGroupToString("*", "v1", "Ingress")
	assert.Equal(t, []string{"networking.k8s.io/v1/ingresses"}, versionPinned)

	// asking for a version no group serves should return nothing.
	missingVersion := ResourceGroupToString("*", "v2", "Ingress")
	assert.Empty(t, missingVersion)

	// the v1beta1 lookup must hit extensions and skip networking.k8s.io's v1 entry.
	betaPinned := ResourceGroupToString("*", "v1beta1", "Ingress")
	assert.Equal(t, []string{"extensions/v1beta1/ingresses"}, betaPinned)
}

func TestIsTypeWorkload(t *testing.T) {
	InitializeMapResourcesMock()

	tests := []struct {
		name     string
		object   map[string]any
		expected bool
	}{
		// Canonical workloads
		{
			name:     "CronJob mock object",
			object:   cronJobObjectMock(),
			expected: true,
		},
		{
			name: "Pod core v1",
			object: map[string]any{
				"apiVersion": "v1",
				"kind":       "Pod",
			},
			expected: true,
		},
		{
			name: "Deployment apps/v1",
			object: map[string]any{
				"apiVersion": "apps/v1",
				"kind":       "Deployment",
			},
			expected: true,
		},
		{
			name: "DaemonSet apps/v1",
			object: map[string]any{
				"apiVersion": "apps/v1",
				"kind":       "DaemonSet",
			},
			expected: true,
		},
		{
			name: "StatefulSet apps/v1",
			object: map[string]any{
				"apiVersion": "apps/v1",
				"kind":       "StatefulSet",
			},
			expected: true,
		},
		{
			name: "ReplicaSet apps/v1",
			object: map[string]any{
				"apiVersion": "apps/v1",
				"kind":       "ReplicaSet",
			},
			expected: true,
		},
		{
			name: "Job batch/v1",
			object: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "Job",
			},
			expected: true,
		},
		{
			name: "CronJob batch/v1",
			object: map[string]any{
				"apiVersion": "batch/v1",
				"kind":       "CronJob",
			},
			expected: true,
		},
		{
			name: "ReplicationController v1",
			object: map[string]any{
				"apiVersion": "v1",
				"kind":       "ReplicationController",
			},
			expected: true,
		},
		{
			name: "Deployment extensions/v1beta1 legacy",
			object: map[string]any{
				"apiVersion": "extensions/v1beta1",
				"kind":       "Deployment",
			},
			expected: true,
		},
		{
			name: "Plural kind deployments",
			object: map[string]any{
				"apiVersion": "apps/v1",
				"kind":       "deployments",
			},
			expected: true,
		},
		// Custom resource workloads with container specs
		{
			name: "CRD with spec.template.spec.containers (e.g. Argo Rollout)",
			object: map[string]any{
				"apiVersion": "argoproj.io/v1alpha1",
				"kind":       "Rollout",
				"spec": map[string]any{
					"template": map[string]any{
						"spec": map[string]any{
							"containers": []any{
								map[string]any{"name": "web", "image": "nginx"},
							},
						},
					},
				},
			},
			expected: true,
		},
		{
			name: "CRD with direct spec.containers",
			object: map[string]any{
				"apiVersion": "example.com/v1",
				"kind":       "CustomPod",
				"spec": map[string]any{
					"containers": []any{
						map[string]any{"name": "worker", "image": "alpine"},
					},
				},
			},
			expected: true,
		},
		{
			name: "CRD with spec.jobTemplate.spec.template.spec.containers",
			object: map[string]any{
				"apiVersion": "custom.io/v1",
				"kind":       "CustomScheduledJob",
				"spec": map[string]any{
					"jobTemplate": map[string]any{
						"spec": map[string]any{
							"template": map[string]any{
								"spec": map[string]any{
									"containers": []any{
										map[string]any{"name": "task", "image": "busybox"},
									},
								},
							},
						},
					},
				},
			},
			expected: true,
		},
		// Non-pod Kubernetes resources (must return true for downstream consumers)
		{
			name: "ConfigMap v1",
			object: map[string]any{
				"apiVersion": "v1",
				"kind":       "ConfigMap",
			},
			expected: true,
		},
		{
			name: "Secret v1",
			object: map[string]any{
				"apiVersion": "v1",
				"kind":       "Secret",
			},
			expected: true,
		},
		{
			name: "Service v1",
			object: map[string]any{
				"apiVersion": "v1",
				"kind":       "Service",
			},
			expected: true,
		},
		{
			name: "ServiceAccount v1",
			object: map[string]any{
				"apiVersion": "v1",
				"kind":       "ServiceAccount",
			},
			expected: true,
		},
		{
			name: "Namespace v1",
			object: map[string]any{
				"apiVersion": "v1",
				"kind":       "Namespace",
			},
			expected: true,
		},
		{
			name: "PersistentVolume v1",
			object: map[string]any{
				"apiVersion": "v1",
				"kind":       "PersistentVolume",
			},
			expected: true,
		},
		{
			name: "PersistentVolumeClaim v1",
			object: map[string]any{
				"apiVersion": "v1",
				"kind":       "PersistentVolumeClaim",
			},
			expected: true,
		},
		{
			name: "Role rbac.authorization.k8s.io/v1",
			object: map[string]any{
				"apiVersion": "rbac.authorization.k8s.io/v1",
				"kind":       "Role",
			},
			expected: true,
		},
		{
			name: "ClusterRole rbac.authorization.k8s.io/v1",
			object: map[string]any{
				"apiVersion": "rbac.authorization.k8s.io/v1",
				"kind":       "ClusterRole",
			},
			expected: true,
		},
		{
			name: "RoleBinding rbac.authorization.k8s.io/v1",
			object: map[string]any{
				"apiVersion": "rbac.authorization.k8s.io/v1",
				"kind":       "RoleBinding",
			},
			expected: true,
		},
		{
			name: "ClusterRoleBinding rbac.authorization.k8s.io/v1",
			object: map[string]any{
				"apiVersion": "rbac.authorization.k8s.io/v1",
				"kind":       "ClusterRoleBinding",
			},
			expected: true,
		},
		{
			name: "NetworkPolicy networking.k8s.io/v1",
			object: map[string]any{
				"apiVersion": "networking.k8s.io/v1",
				"kind":       "NetworkPolicy",
			},
			expected: true,
		},
		{
			name: "Ingress networking.k8s.io/v1",
			object: map[string]any{
				"apiVersion": "networking.k8s.io/v1",
				"kind":       "Ingress",
			},
			expected: true,
		},
		{
			name: "CustomResourceDefinition apiextensions.k8s.io/v1",
			object: map[string]any{
				"apiVersion": "apiextensions.k8s.io/v1",
				"kind":       "CustomResourceDefinition",
			},
			expected: true,
		},
		{
			name: "Kustomization kustomize.config.k8s.io/v1beta1",
			object: map[string]any{
				"apiVersion": "kustomize.config.k8s.io/v1beta1",
				"kind":       "Kustomization",
			},
			expected: true,
		},
		{
			name: "CRD without containers (e.g. Certificate)",
			object: map[string]any{
				"apiVersion": "cert-manager.io/v1",
				"kind":       "Certificate",
				"spec": map[string]any{
					"secretName": "cert-secret",
					"dnsNames":   []any{"example.com"},
				},
			},
			expected: true,
		},
		{
			name: "CRD without containers (e.g. Sandbox)",
			object: map[string]any{
				"apiVersion": "agents.x-k8s.io/v1alpha1",
				"kind":       "Sandbox",
			},
			expected: true,
		},
		// Invalid / Malformed inputs
		{
			name:     "nil object",
			object:   nil,
			expected: false,
		},
		{
			name:     "empty object",
			object:   map[string]any{},
			expected: false,
		},
		{
			name: "missing kind",
			object: map[string]any{
				"apiVersion": "apps/v1",
			},
			expected: false,
		},
		{
			name: "missing apiVersion",
			object: map[string]any{
				"kind": "Deployment",
			},
			expected: false,
		},
		{
			name: "non-string apiVersion",
			object: map[string]any{
				"apiVersion": 123,
				"kind":       "Deployment",
			},
			expected: false,
		},
		{
			name: "non-string kind",
			object: map[string]any{
				"apiVersion": "apps/v1",
				"kind":       []any{"Deployment"},
			},
			expected: false,
		},
		{
			name: "empty apiVersion with non-empty kind",
			object: map[string]any{
				"apiVersion": "",
				"kind":       "Pod",
			},
			expected: false,
		},
		{
			name: "non-empty apiVersion with empty kind",
			object: map[string]any{
				"apiVersion": "v1",
				"kind":       "",
			},
			expected: false,
		},
		{
			name: "empty strings",
			object: map[string]any{
				"apiVersion": "",
				"kind":       "",
			},
			expected: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			actual := IsTypeWorkload(tt.object)
			assert.Equal(t, tt.expected, actual, "failed for %s", tt.name)
		})
	}
}

func TestUpdateResourceKind(t *testing.T) {
	tests := []struct {
		input    string
		expected string
	}{
		{"Pod", "pods"},
		{"Service", "services"},
		{"Node", "nodes"},
		{"Deployment", "deployments"},
		{"NetworkPolicy", "networkpolicies"},
		{"Ingress", "ingresses"},

		{"pod", "pods"},
		{"service", "services"},
		{"node", "nodes"},
		{"deployment", "deployments"},
		{"networkPolicy", "networkpolicies"},
		{"ingress", "ingresses"},
		{"", ""},

		{"IngressClass", "ingressclasses"},
		{"PriorityClass", "priorityclasses"},
		{"RuntimeClass", "runtimeclasses"},
		{"StorageClass", "storageclasses"},
		{"IPAddress", "ipaddresses"},
		{"ComponentStatus", "componentstatuses"},
		{"pods", "pods"},
		{"endpoints", "endpoints"},
		{"componentstatuses", "componentstatuses"},
		{"ingresses", "ingresses"},
		{"ingressclasses", "ingressclasses"},
	}

	for _, test := range tests {
		t.Run(fmt.Sprintf("Input: %s", test.input), func(t *testing.T) {
			result := updateResourceKind(test.input)
			if result != test.expected {
				t.Errorf("Expected: %s, Got: %s", test.expected, result)
			}
		})
	}
}

// SplitResourceTriplets is the inverse of JoinResourceTriplets. With a full
// "group/version/resource" string it read index 3 and panicked.
func TestSplitResourceTriplets(t *testing.T) {
	tests := []struct {
		in                       string
		group, version, resource string
	}{
		{"apps/v1/deployments", "apps", "v1", "deployments"},
		{"/v1/pods", "", "v1", "pods"},
		{JoinResourceTriplets("rbac.authorization.k8s.io", "v1", "clusterroles"), "rbac.authorization.k8s.io", "v1", "clusterroles"},
		{"apps/v1", "apps", "v1", ""},
		{"apps", "apps", "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			group, version, resource := SplitResourceTriplets(tt.in)
			assert.Equal(t, tt.group, group)
			assert.Equal(t, tt.version, version)
			assert.Equal(t, tt.resource, resource)
		})
	}
}
