package helpers

import (
	"os/exec"
	"strings"
	"testing"
)

// helpers is imported by API type packages; it must not pull in the Kubernetes
// clients.
func TestHelpersDoesNotDependOnClientGo(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skip("go tool not found")
	}
	out, err := exec.Command(goBin, "list", "-deps", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v\n%s", err, out)
	}
	var clientGo []string
	for _, pkg := range strings.Fields(string(out)) {
		if strings.HasPrefix(pkg, "k8s.io/client-go/") || pkg == "github.com/kubescape/k8s-interface/k8sinterface" {
			clientGo = append(clientGo, pkg)
		}
	}
	if len(clientGo) > 0 {
		t.Fatalf("instanceidhandler/v1/helpers depends on %d client packages, e.g. %s", len(clientGo), clientGo[0])
	}
}
