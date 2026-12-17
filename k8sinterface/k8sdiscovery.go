package k8sinterface

import (
	"fmt"
	"strings"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/discovery"

	"github.com/kubescape/k8s-interface/k8sinterface/internal/scopehook"
	"github.com/kubescape/k8s-interface/k8sinterface/resourcemapping"
	"k8s.io/apimachinery/pkg/runtime/schema"
)

const (
	ValueNotFound        = -1
	ResourceNotFoundErr  = resourcemapping.ResourceNotFoundErr
	ResourceForbiddenErr = "is forbidden"
)

// The resource→group/version mapping lives in the resourcemapping package, which
// does not import client-go. The functions below delegate to it and are kept for
// backward compatibility.

// DEPRECATED - use the 'ResourceNamesapcedScope' instead
var ResourceClusterScope = []string{}

func init() {
	// Keep the deprecated ResourceClusterScope in step with every snapshot the
	// resourcemapping package swaps in, including its lazy fallback. Register
	// also copies a snapshot loaded before this package was initialized (by a
	// lookup run from another package's variable initializer).
	scopehook.Register(func(clusterScope []string) {
		ResourceClusterScope = clusterScope
	})
}

// GetSingleResourceFromGroupMapping returns the first known group/version for the resource.
// Kept for backward compatibility. Callers that need every group serving a resource should
// use GetResourceFromGroupMapping.
func GetSingleResourceFromGroupMapping(resource string) (string, bool) {
	return resourcemapping.GetSingleResourceFromGroupMapping(resource)
}

// GetResourceFromGroupMapping returns every known group/version for the given resource name.
// Returns (nil, false) when the resource is unknown.
func GetResourceFromGroupMapping(resource string) ([]string, bool) {
	return resourcemapping.GetResourceFromGroupMapping(resource)
}

// GetResourceGroupMapping returns a copy of the resource→group/version map, with one
// group per resource (the first one discovered). Kept for backward compatibility. Use
// GetAllResourceGroupMappings if you need every group serving each resource.
func GetResourceGroupMapping() map[string]string {
	return resourcemapping.GetResourceGroupMapping()
}

// GetAllResourceGroupMappings returns a copy of the full resource→[]group/version map.
func GetAllResourceGroupMappings() map[string][]string {
	return resourcemapping.GetAllResourceGroupMappings()
}

func GetResourceNamesapcedScope() []string {
	return resourcemapping.GetResourceNamespacedScope()
}

// InitializeMapResources get supported api-resource (similar to 'kubectl api-resources') and map to 'ResourceGroupMapping' and 'ResourceNamesapcedScope'. If this function is not called, many functions may not work
func InitializeMapResources(discoveryClient discovery.DiscoveryInterface) {

	// An explicitly supplied discovery client is authoritative: it belongs to a
	// live cluster the caller has just initialized, so its discovery replaces
	// whatever is cached. Otherwise a client built for a second cluster keeps
	// resolving resources through the first cluster's snapshot.
	if discoveryClient != nil {
		resourceList, _ := discoveryClient.ServerPreferredResources()
		if len(resourceList) != 0 {
			setMapResources(resourceList)
			return
		}
	}

	// No usable client: keep the existing lazy behaviour and only populate when
	// nothing has been loaded yet. Fallback - load from mock.
	resourcemapping.InitializeMockIfEmpty()
}

// setMapResources builds a fresh snapshot from resourceList and swaps it in.
func setMapResources(resourceList []*metav1.APIResourceList) {
	resourcemapping.SetResources(resourceList)
}

// IsKindKubernetes check if the kind is known to be a kubernetes kind. In this check we do not test the apiVersion
func IsKindKubernetes(kind string) bool {
	if _, err := GetGroupVersionResource(kind); err == nil {
		return true
	}
	return false
}

// GetGroupVersionResource get the group and version from the resource name. Returns error if not found
func GetGroupVersionResource(resource string) (schema.GroupVersionResource, error) {
	return resourcemapping.GetGroupVersionResource(resource)
}

// IsNamespaceScope returns true if the schema.GroupVersionResource is a kubernetes namespaced resource
func IsNamespaceScope(resource *schema.GroupVersionResource) bool {

	GetGroupVersionResource(resource.Resource)

	return StringInSlice(GetResourceNamesapcedScope(), GroupVersionResourceToString(resource)) != ValueNotFound
}

// IsResourceInNamespaceScope returns true if the resource is a kubernetes namespaced resource
func IsResourceInNamespaceScope(resource string) bool {
	gvr, err := GetGroupVersionResource(resource)
	if err != nil {
		return false
	}
	return IsNamespaceScope(&gvr)
}

// StringInSlice utility for finding a string in a slice. Returns ValueNotFound (-1) if the string is not found in the slice
func StringInSlice(strSlice []string, str string) int {
	for i := range strSlice {
		if strSlice[i] == str {
			return i
		}
	}
	return ValueNotFound
}

// JoinGroupVersion returns the group and version with the '/' separator
func JoinGroupVersion(group, version string) string {
	return fmt.Sprintf("%s/%s", group, version)
}

// SplitApiVersion receives apiVersion ("group/version") returns the group and version splitted
func SplitApiVersion(apiVersion string) (string, string) {
	group, version := "", ""
	p := strings.Split(apiVersion, "/")
	if len(p) >= 2 {
		group = p[0]
		version = p[1]
	} else if len(p) >= 1 {
		version = p[0]
	}
	return group, version
}

// SplitResourceTriplets receives group, version and kind with the '/' separator and returns them separated
func SplitResourceTriplets(resourceTriplets string) (string, string, string) {
	group, version, resource := "", "", ""
	splitted := strings.Split(resourceTriplets, "/")
	if len(splitted) >= 1 {
		group = splitted[0]
	}
	if len(splitted) >= 2 {
		version = splitted[1]
	}
	if len(splitted) >= 3 {
		resource = splitted[2]
	}
	return group, version, resource
}

// JoinResourceTriplets returns the group, version and kind with the '/' separator
func JoinResourceTriplets(group, version, resource string) string {
	return fmt.Sprintf("%s/%s/%s", group, version, resource)
}

// JoinResourceTriplets converts the schema.GroupVersionResource object to string by returning the group, version and kind with the '/' separator
func GroupVersionResourceToString(resource *schema.GroupVersionResource) string {
	return JoinResourceTriplets(resource.Group, resource.Version, resource.Resource)
}

// getResourceTriplets receives a partly defined schema.GroupVersionResource and returns a list of all resources (kinds) in the representation of group/version/resource that support what was missing
/*
Examples:

GetResourceTriplets("","","pods") -> []string{"/v1/pods"}
GetResourceTriplets("apps","v1","") -> []string{"apps/v1/deployments", "apps/v1/replicasets", ... }

*/
func getResourceTriplets(group, version, resource string) []string {

	resourceTriplets := []string{}
	if resource == "" {
		// load full map - one triplet per (resource, group/version) pair so that
		// resources served by multiple groups are not collapsed.
		for k, vs := range GetAllResourceGroupMappings() {
			for _, v := range vs {
				if g := strings.Split(v, "/"); len(g) >= 2 {
					resourceTriplets = append(resourceTriplets, JoinResourceTriplets(g[0], g[1], k))
				}
			}
		}
	} else if version == "" {
		// load by resource - emit one triplet per known group/version for the resource.
		if vs, ok := GetResourceFromGroupMapping(resource); ok {
			for _, v := range vs {
				g := strings.Split(v, "/")
				if len(g) >= 2 {
					triplGroup := group
					if triplGroup == "" {
						triplGroup = g[0]
					} else if triplGroup != g[0] {
						// caller pinned a specific group, skip groups that don't match
						continue
					}
					resourceTriplets = append(resourceTriplets, JoinResourceTriplets(triplGroup, g[1], resource))
				}
			}
		}
	} else if group == "" {
		// load by resource and version - emit one triplet per known group serving the
		// resource, but only for entries whose discovered version actually matches
		// the requested version. Otherwise we'd synthesize group/version pairs the
		// cluster never advertised (e.g. extensions/v1/ingresses when discovery
		// only recorded extensions/v1beta1).
		if vs, ok := GetResourceFromGroupMapping(resource); ok {
			for _, v := range vs {
				g := strings.Split(v, "/")
				if len(g) >= 2 && g[1] == version {
					resourceTriplets = append(resourceTriplets, JoinResourceTriplets(g[0], version, resource))
				}
			}
		}
	} else {
		resourceTriplets = append(resourceTriplets, JoinResourceTriplets(group, version, resource))
	}
	return resourceTriplets
}

// DEPRECATED
func ResourceGroupToString(group, version, resource string) []string {
	return ResourceGroupToSlice(group, version, resource)
}

// ResourceGroupToSlice receives a partly defined schema.GroupVersionResource and returns a list of all resources (kinds) in the representation of group/version/resource that support what was missing. Will ignore if kind is not Kubernetes
/*
Examples:

GetResourceTriplets("*","*","pods") -> []string{"/v1/pods"}
GetResourceTriplets("apps","v1","*") -> []string{"apps/v1/deployments", "apps/v1/replicasets", ... }

*/
func ResourceGroupToSlice(group, version, resource string) []string {

	if group == "*" {
		group = ""
	}
	if version == "*" {
		version = ""
	}
	if resource == "*" {
		resource = ""
	}

	// if the resource is not kubernetes, do not edit or look for the group/version/kind in map
	if !IsKindKubernetes(resource) {
		return []string{JoinResourceTriplets(group, version, resource)}
	}
	resource = updateResourceKind(resource)
	return getResourceTriplets(group, version, resource)
}

// StringToResourceGroup convert a representation to the original triplet
/*
Examples:

StringToResourceGroup("apps/v1/deployments") -> "apps", "v1", "deployments"
StringToResourceGroup("/v1/pods") -> "", "v1", "pods"
*/
func StringToResourceGroup(str string) (string, string, string) {
	splitted := strings.Split(str, "/")
	for i := range splitted {
		if splitted[i] == "*" {
			splitted[i] = ""
		}
	}
	if len(splitted) == 3 {
		return splitted[0], splitted[1], splitted[2]
	}
	return "", "", ""
}

// updateResourceKind update kind from singular to plural
func updateResourceKind(resource string) string {
	return resourcemapping.UpdateResourceKind(resource)
}

// IsTypeWorkload returns whether the given map represents a valid Kubernetes
// resource object (any object with a non-empty apiVersion and kind that resolves
// to a single group/version/resource triplet, including Secrets, ConfigMaps,
// RBAC objects, Kustomizations, and CRDs).
//
// NOTE: Despite its historical name, downstream callers (kubescape,
// opa-utils/objectsenvelopes, opa-utils/score) rely on IsTypeWorkload to
// identify any Kubernetes resource object rather than only pod-running
// workload controllers. Do not narrow this check to workload controllers.
func IsTypeWorkload(object map[string]interface{}) bool {
	if object == nil {
		return false
	}
	apiVersion, ok := object["apiVersion"]
	if !ok {
		return false
	}
	kind, ok := object["kind"]
	if !ok {
		return false
	}
	s, k := apiVersion.(string)
	s2, k2 := kind.(string)
	if !k || !k2 || s == "" || s2 == "" {
		return false
	}
	group, version := SplitApiVersion(s)

	return len(getResourceTriplets(group, version, s2)) == 1
}

func GetK8SServerGitVersion() (string, error) {
	if version := getK8SGitServerVersion(); version != "" {
		return version, nil
	}
	if !IsConnectedToCluster() {
		return "", fmt.Errorf("not connected to any cluster")
	}
	serverVersion, err := NewKubernetesApi().DiscoveryClient.ServerVersion()
	if err != nil {
		return "", err
	}
	setK8SGitServerVersion(serverVersion.GitVersion)
	return serverVersion.GitVersion, nil
}
