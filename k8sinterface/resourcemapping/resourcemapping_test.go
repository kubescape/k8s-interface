package resourcemapping

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// With nothing loaded, lookups fall back to the built-in resource list, as they
// did when this state lived in k8sinterface.
func TestLookupFallsBackToMockWhenEmpty(t *testing.T) {
	SetResources(nil)
	t.Cleanup(func() { SetResources(nil) })

	gvr, err := GetGroupVersionResource("Deployment")
	require.NoError(t, err)
	assert.Equal(t, "apps", gvr.Group)
	assert.Equal(t, "v1", gvr.Version)
	assert.Equal(t, "deployments", gvr.Resource)
	assert.Contains(t, GetResourceNamespacedScope(), "apps/v1/deployments")
}

func TestGetGroupVersionResource(t *testing.T) {
	SetResources([]*metav1.APIResourceList{
		{GroupVersion: "v1", APIResources: []metav1.APIResource{{Name: "pods", Namespaced: true, Verbs: metav1.Verbs{"list"}}}},
		{GroupVersion: "metrics.k8s.io/v1beta1", APIResources: []metav1.APIResource{{Name: "nodes", Verbs: metav1.Verbs{"list"}}}},
	})
	t.Cleanup(func() { SetResources(nil) })

	gvr, err := GetGroupVersionResource("Pod")
	require.NoError(t, err)
	assert.Equal(t, "", gvr.Group)
	assert.Equal(t, "v1", gvr.Version)
	assert.Equal(t, "pods", gvr.Resource)

	// metrics.k8s.io is ignored, so its resources stay unknown.
	_, err = GetGroupVersionResource("Node")
	require.Error(t, err)
	assert.Contains(t, err.Error(), ResourceNotFoundErr)

	gvr, err = GetGroupVersionResource("")
	require.NoError(t, err)
	assert.Empty(t, gvr)
}

// A snapshot with only cluster-scoped resources has an empty namespaced scope.
// Reading that scope must not replace the snapshot with the fallback list.
func TestClusterOnlySnapshotSurvivesNamespacedScopeRead(t *testing.T) {
	SetResources([]*metav1.APIResourceList{
		{GroupVersion: "example.io/v1", APIResources: []metav1.APIResource{{Name: "widgets", Namespaced: false, Verbs: metav1.Verbs{"list"}}}},
	})
	t.Cleanup(func() { SetResources(nil) })

	_, err := GetGroupVersionResource("widgets")
	require.NoError(t, err)

	assert.Empty(t, GetResourceNamespacedScope())

	gvr, err := GetGroupVersionResource("widgets")
	require.NoError(t, err, "widgets must stay discoverable after reading the namespaced scope")
	assert.Equal(t, "example.io", gvr.Group)
	_, err = GetGroupVersionResource("pods")
	assert.Error(t, err, "the fallback list must not have been loaded")
}
