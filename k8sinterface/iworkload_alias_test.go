package k8sinterface

import (
	"reflect"
	"testing"

	"github.com/kubescape/k8s-interface/workloadinterface"
)

// IWorkload is an alias, so both names denote one type, including inside
// composite types.
func TestIWorkloadIsAlias(t *testing.T) {
	a := reflect.TypeOf((*[]IWorkload)(nil)).Elem()
	b := reflect.TypeOf((*[]workloadinterface.IWorkload)(nil)).Elem()
	if a != b {
		t.Fatalf("[]k8sinterface.IWorkload (%v) and []workloadinterface.IWorkload (%v) are different types", a, b)
	}
}
