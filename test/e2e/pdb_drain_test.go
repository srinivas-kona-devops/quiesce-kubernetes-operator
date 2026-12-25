//go:build e2e

// Package e2e exercises Quiesce against a real Kubernetes API server and real
// PodDisruptionBudget enforcement on a local kind cluster. Run with:
//
//	make test-e2e
//
// The Makefile creates the kind cluster, builds and loads the controller
// image, installs the Helm chart, and cleans up afterwards. No paid or
// proprietary services are required.
package e2e

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const (
	namespace   = "quiesce-e2e"
	appName     = "quiesce-e2e-web"
	targetLabel = "quiesce.dev/e2e-target"
)

func kubectlContext() string {
	if v := os.Getenv("KUBECONTEXT"); v != "" {
		return v
	}
	return "kind-quiesce"
}

func kubectl(t *testing.T, args ...string) string {
	t.Helper()
	full := append([]string{"--context", kubectlContext()}, args...)
	cmd := exec.CommandContext(context.Background(), "kubectl", full...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("kubectl %s: %v\n%s", strings.Join(full, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func kubectlInput(t *testing.T, stdin string, args ...string) {
	t.Helper()
	full := append([]string{"--context", kubectlContext()}, args...)
	cmd := exec.CommandContext(context.Background(), "kubectl", full...)
	cmd.Stdin = strings.NewReader(stdin)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("kubectl %s: %v\n%s", strings.Join(full, " "), err, out)
	}
}

func waitFor(t *testing.T, timeout time.Duration, desc string, check func() (bool, error)) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	var lastErr error
	for time.Now().Before(deadline) {
		ok, err := check()
		if err != nil {
			lastErr = err
		} else if ok {
			return
		}
		time.Sleep(2 * time.Second)
	}
	t.Fatalf("timed out waiting for %s (last error: %v)", desc, lastErr)
}

type nodeInfo struct {
	Metadata struct {
		Name        string            `json:"name"`
		Annotations map[string]string `json:"annotations"`
	} `json:"metadata"`
	Spec struct {
		Unschedulable bool `json:"unschedulable"`
	} `json:"spec"`
}

type runInfo struct {
	Status struct {
		Phase      string `json:"phase"`
		Conditions []struct {
			Type   string `json:"type"`
			Status string `json:"status"`
			Reason string `json:"reason"`
		} `json:"conditions"`
	} `json:"status"`
}

func getNode(t *testing.T, name string) nodeInfo {
	t.Helper()
	var n nodeInfo
	if err := json.Unmarshal([]byte(kubectl(t, "get", "node", name, "-o", "json")), &n); err != nil {
		t.Fatalf("decode node: %v", err)
	}
	return n
}

func getRun(t *testing.T, name string) runInfo {
	t.Helper()
	var r runInfo
	if err := json.Unmarshal([]byte(kubectl(t, "get", "maintenancerun", name, "-o", "json")), &r); err != nil {
		t.Fatalf("decode run: %v", err)
	}
	return r
}

func runReason(r runInfo) string {
	for _, c := range r.Status.Conditions {
		if c.Type == "Completed" && c.Status == "False" {
			return c.Reason
		}
	}
	return ""
}

func TestPDBBlocksDrainAndCapacityIsRestored(t *testing.T) {
	kubectlInput(t, fmt.Sprintf(`apiVersion: v1
kind: Namespace
metadata:
  name: %s
`, namespace), "apply", "-f", "-")

	waitFor(t, 3*time.Minute, "controller deployment", func() (bool, error) {
		out := kubectl(t, "-n", "quiesce-system", "get", "deployment", "quiesce", "-o", "jsonpath={.status.readyReplicas}")
		return out == "1", nil
	})

	node := strings.TrimSpace(kubectl(t, "get", "nodes", "-l", "quiesce-test-role=target", "-o", "jsonpath={.items[0].metadata.name}"))
	if node == "" {
		t.Fatal("no worker node found in kind cluster")
	}
	kubectl(t, "label", "node", node, targetLabel+"=true", "--overwrite")
	t.Cleanup(func() {
		_ = exec.Command("kubectl", "--context", kubectlContext(), "label", "node", node, targetLabel+"-").Run()
	})

	// Three pods pinned to the target node with minAvailable=3: any eviction
	// would violate the PDB, so the Eviction API must reject it.
	kubectlInput(t, fmt.Sprintf(`apiVersion: apps/v1
kind: Deployment
metadata:
  name: %s
  namespace: %s
spec:
  replicas: 3
  selector:
    matchLabels:
      app: %s
  template:
    metadata:
      labels:
        app: %s
    spec:
      nodeSelector:
        %s: "true"
      containers:
      - name: web
        image: nginx:1.27
        ports:
        - containerPort: 80
---
apiVersion: policy/v1
kind: PodDisruptionBudget
metadata:
  name: %s
  namespace: %s
spec:
  minAvailable: 3
  selector:
    matchLabels:
      app: %s
`, appName, namespace, appName, appName, targetLabel, appName, namespace, appName), "apply", "-f", "-")
	t.Cleanup(func() {
		_ = exec.Command("kubectl", "--context", kubectlContext(), "delete", "namespace", namespace, "--ignore-not-found", "--wait=false").Run()
	})

	waitFor(t, 3*time.Minute, "3 ready e2e pods", func() (bool, error) {
		out := kubectl(t, "-n", namespace, "get", "deployment", appName, "-o", "jsonpath={.status.readyReplicas}")
		return out == "3", nil
	})

	// First run: PDB must block the drain, the run must fail, and onFailure:
	// Uncordon must restore the node's schedulability and clear the lease.
	kubectlInput(t, fmt.Sprintf(`apiVersion: quiesce.dev/v1alpha1
kind: MaintenanceRun
metadata:
  name: e2e-pdb-blocked
spec:
  nodes: [%s]
  holdFor: 0s
  timeout: 2m
  drain:
    timeout: 30s
    ignoreAllDaemonSets: true
  onFailure: Uncordon
`, node), "apply", "-f", "-")

	waitFor(t, 3*time.Minute, "PDB-blocked run to fail", func() (bool, error) {
		r := getRun(t, "e2e-pdb-blocked")
		return r.Status.Phase == "Failed" && runReason(r) == "DrainFailed", nil
	})

	n := getNode(t, node)
	if n.Spec.Unschedulable {
		t.Fatal("node remained cordoned after failed run with onFailure=Uncordon")
	}
	if _, held := n.Metadata.Annotations["quiesce.dev/held-by"]; held {
		t.Fatal("node lease was not released after failed run")
	}

	// Replacements need another eligible node while the target is cordoned.
	// Otherwise the first eviction consumes the entire disruption budget.
	spare := kubectl(t, "get", "nodes", "-l", "quiesce-test-role=replacement", "-o", "jsonpath={.items[0].metadata.name}")
	kubectl(t, "label", "node", spare, targetLabel+"=true", "--overwrite")
	t.Cleanup(func() {
		_ = exec.Command("kubectl", "--context", kubectlContext(), "label", "node", spare, targetLabel+"-").Run()
	})

	// Relax the PDB to allow one eviction, then confirm a run succeeds.
	kubectlInput(t, fmt.Sprintf(`apiVersion: policy/v1
kind: PodDisruptionBudget
metadata:
  name: %s
  namespace: %s
spec:
  minAvailable: 2
  selector:
    matchLabels:
      app: %s
`, appName, namespace, appName), "apply", "-f", "-")

	kubectlInput(t, fmt.Sprintf(`apiVersion: quiesce.dev/v1alpha1
kind: MaintenanceRun
metadata:
  name: e2e-pdb-allowed
spec:
  nodes: [%s]
  holdFor: 0s
  timeout: 2m
  drain:
    timeout: 60s
    ignoreAllDaemonSets: true
  onFailure: Uncordon
`, node), "apply", "-f", "-")

	waitFor(t, 3*time.Minute, "allowed run to succeed", func() (bool, error) {
		return getRun(t, "e2e-pdb-allowed").Status.Phase == "Succeeded", nil
	})

	n = getNode(t, node)
	if n.Spec.Unschedulable {
		t.Fatal("node remained cordoned after successful run")
	}
	if _, held := n.Metadata.Annotations["quiesce.dev/held-by"]; held {
		t.Fatal("node lease was not released after successful run")
	}
}
