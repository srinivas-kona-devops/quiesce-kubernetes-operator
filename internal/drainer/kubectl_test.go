package drainer

import (
	"context"
	"testing"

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
