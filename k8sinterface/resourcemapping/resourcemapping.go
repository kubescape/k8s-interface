// Package resourcemapping holds the process-wide map of Kubernetes resource
// names to the API group/versions that serve them, and the lookups built on it.
//
// It does not import client-go, so packages that only need to resolve a
// resource name (for example to a schema.GroupVersionResource) can depend on it
// without pulling in the Kubernetes clients. The map is filled by
// k8sinterface.InitializeMapResources from cluster discovery; when nothing has
// been loaded, lookups fall back to a built-in resource list.
package resourcemapping

import (
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/kubescape/k8s-interface/k8sinterface/internal/scopehook"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

// ResourceNotFoundErr is the prefix of the error GetGroupVersionResource returns
// for an unknown resource.
const ResourceNotFoundErr = "resource not found"

// resourceGroupMapping maps every supported Kubernetes cluster resource to a list of apiVersions.
// A single resource name (e.g. "ingresses") may be served by more than one API group
// (e.g. "networking.k8s.io/v1" and "extensions/v1beta1"), so the value is a slice.
var resourceGroupMapping = map[string][]string{}
var resourceNamespacedScope = []string{} // use this to determine if the resource is namespaced

// RW locker to ensure we won't read/write concurrently the map/slice of resources
var resourcesInfoLock = sync.RWMutex{}

// GetSingleResourceFromGroupMapping returns the first known group/version for the resource.
// Callers that need every group serving a resource should use GetResourceFromGroupMapping.
func GetSingleResourceFromGroupMapping(resource string) (string, bool) {
	gvs, ok := GetResourceFromGroupMapping(resource)
	if !ok || len(gvs) == 0 {
		return "", false
	}
	return gvs[0], true
}

// GetResourceFromGroupMapping returns every known group/version for the given resource name.
// Returns (nil, false) when the resource is unknown.
func GetResourceFromGroupMapping(resource string) ([]string, bool) {
	resourcesInfoLock.RLock()
	rsrcGroupMappingLength := len(resourceGroupMapping)
	resourcesInfoLock.RUnlock()

	if rsrcGroupMappingLength == 0 {
		InitializeMockIfEmpty()
	}
	resourcesInfoLock.RLock()
	defer resourcesInfoLock.RUnlock()
	gvs, ok := resourceGroupMapping[UpdateResourceKind(resource)]
	if !ok {
		return nil, false
	}
	out := make([]string, len(gvs))
	copy(out, gvs)
	return out, true
}

// GetResourceGroupMapping returns a copy of the resource→group/version map, with one
// group per resource (the first one discovered). Use GetAllResourceGroupMappings
// if you need every group serving each resource.
func GetResourceGroupMapping() map[string]string {
	all := GetAllResourceGroupMappings()
	copyOfresourceMapping := make(map[string]string, len(all))
	for k, v := range all {
		if len(v) > 0 {
			copyOfresourceMapping[k] = v[0]
		}
	}
	return copyOfresourceMapping
}

// GetAllResourceGroupMappings returns a copy of the full resource→[]group/version map.
func GetAllResourceGroupMappings() map[string][]string {
	resourcesInfoLock.RLock()
	rsrcGroupMappingLength := len(resourceGroupMapping)
	resourcesInfoLock.RUnlock()

	if rsrcGroupMappingLength == 0 {
		InitializeMockIfEmpty()
	}
	resourcesInfoLock.RLock()
	defer resourcesInfoLock.RUnlock()
	out := make(map[string][]string, len(resourceGroupMapping))
	for k, v := range resourceGroupMapping {
		cp := make([]string, len(v))
		copy(cp, v)
		out[k] = cp
	}
	return out
}

// GetResourceNamespacedScope returns a copy of the "group/version/resource"
// triplets of every namespaced resource.
func GetResourceNamespacedScope() []string {
	resourcesInfoLock.RLock()
	resNsScopeLen := len(resourceNamespacedScope)
	resourcesInfoLock.RUnlock()

	if resNsScopeLen == 0 {
		InitializeMockIfEmpty()
	}

	resourcesInfoLock.RLock()
	defer resourcesInfoLock.RUnlock()

	copyOfresourceSlice := make([]string, len(resourceNamespacedScope))
	copy(copyOfresourceSlice, resourceNamespacedScope)
	return copyOfresourceSlice
}

// SetResources builds a fresh snapshot from resourceList (as returned by
// discovery's ServerPreferredResources) and swaps it in, so the mapping
// describes exactly one cluster. Accumulating across calls would produce a
// resource set that exists in neither cluster.
func SetResources(resourceList []*metav1.APIResourceList) {
	snap := buildSnapshot(resourceList)

	// Swap the whole snapshot in one critical section so readers never observe a
	// partially rebuilt state.
	resourcesInfoLock.Lock()
	defer resourcesInfoLock.Unlock()
	snap.publishLocked()
}

// snapshot is one cluster's resource mapping, built outside the lock.
type snapshot struct {
	groupMapping    map[string][]string
	namespacedScope []string
	clusterScope    []string
}

// publishLocked makes s the current mapping. The caller holds resourcesInfoLock
// for writing.
func (s snapshot) publishLocked() {
	resourceGroupMapping = s.groupMapping
	resourceNamespacedScope = s.namespacedScope
	scopehook.Publish(s.clusterScope)
}

func buildSnapshot(resourceList []*metav1.APIResourceList) snapshot {
	newGroupMapping := map[string][]string{}
	newNamespacedScope := []string{}
	newClusterScope := []string{}

	for i := range resourceList {
		if resourceList[i] == nil {
			continue
		}
		if len(resourceList[i].APIResources) == 0 {
			continue
		}

		// get group and version, we first split and then join for keeping our convention
		gv, err := schema.ParseGroupVersion(resourceList[i].GroupVersion)
		if err != nil {
			continue
		}

		// pre-defined resources to ignore
		if slices.Contains(ignoreGroups(), gv.Group) {
			continue
		}
		for _, apiResource := range resourceList[i].APIResources {
			if len(apiResource.Verbs) == 0 {
				continue
			}

			gvStr := fmt.Sprintf("%s/%s", gv.Group, gv.Version)

			// Append the group/version, deduping in case discovery returns the same
			// (resource, group, version) tuple twice. Multiple groups serving the same
			// resource name (e.g. "ingresses" in networking.k8s.io and extensions) are
			// all preserved in insertion order.
			existing := newGroupMapping[apiResource.Name]
			if !slices.Contains(existing, gvStr) {
				newGroupMapping[apiResource.Name] = append(existing, gvStr)
			}
			triplet := fmt.Sprintf("%s/%s/%s", gv.Group, gv.Version, apiResource.Name)
			if apiResource.Namespaced {
				newNamespacedScope = append(newNamespacedScope, triplet)
			} else { // DEPRECATED
				newClusterScope = append(newClusterScope, triplet)
			}
		}
	}

	return snapshot{
		groupMapping:    newGroupMapping,
		namespacedScope: newNamespacedScope,
		clusterScope:    newClusterScope,
	}
}

// GetGroupVersionResource get the group and version from the resource name. Returns error if not found
func GetGroupVersionResource(resource string) (schema.GroupVersionResource, error) {
	resource = UpdateResourceKind(resource)
	if r, ok := GetSingleResourceFromGroupMapping(resource); ok {
		gv := strings.Split(r, "/")
		if len(gv) >= 2 {
			return schema.GroupVersionResource{Group: gv[0], Version: gv[1], Resource: resource}, nil
		}
	}
	if resource == "" || resource == "*" {
		return schema.GroupVersionResource{}, nil
	}
	return schema.GroupVersionResource{}, fmt.Errorf("%s. resource '%s' unknown. Make sure the resource is found at `kubectl api-resources`", ResourceNotFoundErr, resource)
}

// UpdateResourceKind lowercases a kind and turns it from singular to plural
// (e.g. "NetworkPolicy" -> "networkpolicies"). Plural input is returned lowercased.
func UpdateResourceKind(resource string) string {
	resource = strings.ToLower(resource)

	// A kind ending in "ss" or "us" (Ingress, StorageClass, IngressClass, PriorityClass,
	// IPAddress, ComponentStatus, ...) is singular, and its plural adds "es". No plural
	// resource name ends in "ss" or "us", so an input that is already plural is not touched.
	if strings.HasSuffix(resource, "ss") || strings.HasSuffix(resource, "us") {
		return resource + "es"
	}

	if resource != "" && !strings.HasSuffix(resource, "s") {
		if strings.HasSuffix(resource, "y") {
			return fmt.Sprintf("%sies", strings.TrimSuffix(resource, "y")) // e.g. NetworkPolicy -> networkpolicies
		} else {
			return fmt.Sprintf("%ss", resource) // add 's' at the end of a resource
		}
	}
	return resource
}

func ignoreGroups() []string {
	return []string{"metrics.k8s.io"}
}
