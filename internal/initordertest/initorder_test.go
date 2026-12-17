package initordertest

import (
	"testing"

	"github.com/kubescape/k8s-interface/internal/initordertest/early"
	"github.com/kubescape/k8s-interface/k8sinterface"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// A lookup run before k8sinterface is initialized loads the fallback snapshot.
// k8sinterface's deprecated ResourceClusterScope must still reflect it.
func TestClusterScopeSyncedWhenSnapshotLoadedBeforeK8sinterfaceInit(t *testing.T) {
	require.NoError(t, early.GroupVersionResourceErr, "the early lookup should resolve through the fallback snapshot")
	assert.Contains(t, k8sinterface.ResourceClusterScope, "/v1/nodes")
}
