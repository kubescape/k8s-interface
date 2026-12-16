// Package scopehook lets k8sinterface keep its deprecated exported
// ResourceClusterScope variable in step with the snapshots held by
// k8sinterface/resourcemapping, without adding public API to that package.
package scopehook

// OnSnapshot, when set, is called with the cluster-scoped resource triplets
// every time resourcemapping swaps in a new snapshot. It runs while the
// snapshot write lock is held.
var OnSnapshot func(clusterScope []string)
