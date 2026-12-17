// Package scopehook lets k8sinterface keep its deprecated exported
// ResourceClusterScope variable in step with the snapshots held by
// k8sinterface/resourcemapping, without adding public API to that package.
package scopehook

import "sync"

var (
	mu       sync.Mutex
	current  []string // cluster scope of the latest snapshot; nil until one is published
	observer func(clusterScope []string)
)

// Publish records the cluster-scoped resource triplets of a new snapshot and
// passes them to the registered observer, if any. resourcemapping calls it
// each time it swaps in a snapshot.
func Publish(clusterScope []string) {
	mu.Lock()
	defer mu.Unlock()
	current = clusterScope
	if observer != nil {
		observer(clusterScope)
	}
}

// Register installs f as the observer and, when a snapshot was already
// published (for example by a lookup run from another package's initializer
// before k8sinterface was initialized), calls f with its cluster scope at once.
// f must not call Publish or Register.
func Register(f func(clusterScope []string)) {
	mu.Lock()
	defer mu.Unlock()
	observer = f
	if current != nil {
		f(current)
	}
}
