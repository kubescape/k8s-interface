// Package early resolves a resource from a package variable initializer, the
// way a consumer of instanceidhandler/v1/helpers can. Its import path sorts
// before k8sinterface and it does not import k8sinterface, so in a binary that
// links both, Go initializes it first (Go 1.21+ initialization order).
package early

import "github.com/kubescape/k8s-interface/k8sinterface/resourcemapping"

// GroupVersionResourceErr is the result of a lookup made while this package is
// initialized, before k8sinterface's init has run.
var GroupVersionResourceErr = func() error {
	_, err := resourcemapping.GetGroupVersionResource("Node")
	return err
}()
