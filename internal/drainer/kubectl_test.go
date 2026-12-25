package drainer

import (
	"context"
	"strings"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
)

func TestKubectlDrainerCordonAndUncordon(t *testing.T) {
	clientset := fake.NewSimpleClientset(&corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: "node-a"},
	})
	d := NewKubectlDrainer(clientset)
	ctx := context.Background()

	already, err := d.Cordon(ctx, "node-a")
	if err != nil {
		t.Fatalf("cordon: %v", err)
	}
	if already {
		t.Fatal("node should not have been cordoned before the call")
	}
	node, err := clientset.CoreV1().Nodes().Get(ctx, "node-a", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get node: %v", err)
	}
	if !node.Spec.Unschedulable {
		t.Fatal("node was not cordoned")
	}

	already, err = d.Cordon(ctx, "node-a")
	if err != nil {
		t.Fatalf("second cordon: %v", err)
	}
	if !already {
		t.Fatal("already-cordoned node was not detected")
	}

	if err := d.Uncordon(ctx, "node-a"); err != nil {
		t.Fatalf("uncordon: %v", err)
	}
	node, err = clientset.CoreV1().Nodes().Get(ctx, "node-a", metav1.GetOptions{})
	if err != nil {
		t.Fatalf("get node: %v", err)
	}
	if node.Spec.Unschedulable {
		t.Fatal("node was not uncordoned")
	}
}

func TestKubectlDrainerCordonMissingNode(t *testing.T) {
	d := NewKubectlDrainer(fake.NewSimpleClientset())
	if _, err := d.Cordon(context.Background(), "missing"); err == nil {
		t.Fatal("expected an error for a missing node")
	}
}

func TestDrainProtectsUnmanagedPod(t *testing.T) {
	ctx := context.Background()
	pod := &corev1.Pod{ObjectMeta: metav1.ObjectMeta{Name: "standalone", Namespace: "default"}, Spec: corev1.PodSpec{NodeName: "worker"}}
	client := fake.NewSimpleClientset(pod)
	d := NewKubectlDrainer(client)
	if err := d.Drain(ctx, "worker", Options{}); err == nil || !strings.Contains(err.Error(), "no controller") {
		t.Fatalf("expected unmanaged pod refusal, got %v", err)
	}
	for _, a := range client.Actions() {
		if a.GetVerb() != "list" && a.GetVerb() != "get" {
			t.Fatalf("unexpected mutation: %s", a.GetVerb())
		}
	}
	if err := NewKubectlDrainer(fake.NewSimpleClientset()).Drain(ctx, "worker", Options{}); err != nil {
		t.Fatalf("empty worker: %v", err)
	}
}

func TestDrainOptions(t *testing.T) {
	d := NewKubectlDrainer(fake.NewSimpleClientset())
	ctx := context.Background()
	h := d.helper(ctx, Options{})
	if h.GracePeriodSeconds != -1 || h.DisableEviction || h.Force || h.DeleteEmptyDirData {
		t.Fatal("unsafe default drain settings")
	}
	var zero int64
	h = d.helper(ctx, Options{GracePeriodSeconds: &zero, Timeout: time.Minute, Force: true, IgnoreAllDaemonSets: true, DeleteEmptyDirData: true, DisableEviction: true})
	if h.GracePeriodSeconds != 0 || h.Timeout != time.Minute || !h.IgnoreAllDaemonSets || !h.Force || !h.DeleteEmptyDirData || !h.DisableEviction {
		t.Fatal("explicit drain settings lost")
	}
}

func TestUncordonAlreadySchedulable(t *testing.T) {
	client := fake.NewSimpleClientset(&corev1.Node{ObjectMeta: metav1.ObjectMeta{Name: "worker"}})
	d := NewKubectlDrainer(client)
	if err := d.Uncordon(context.Background(), "worker"); err != nil {
		t.Fatal(err)
	}
	if len(client.Actions()) != 1 || client.Actions()[0].GetVerb() != "get" {
		t.Fatal("expected a single read")
	}
	if err := d.Uncordon(context.Background(), "missing"); err == nil {
		t.Fatal("missing node should return an error")
	}
}
