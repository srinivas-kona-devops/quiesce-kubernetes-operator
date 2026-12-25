package controller

import (
	"errors"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clocktesting "k8s.io/utils/clock/testing"
	"sigs.k8s.io/controller-runtime/pkg/client"

	v1alpha1 "github.com/srinivas-kona-devops/quiesce-kubernetes-operator/api/v1alpha1"
)

func testRun(name string, nodes ...string) *v1alpha1.MaintenanceRun {
	return &v1alpha1.MaintenanceRun{
		ObjectMeta: metav1.ObjectMeta{Name: name, UID: "run-uid", Generation: 1},
		Spec: v1alpha1.MaintenanceRunSpec{
			Nodes:     nodes,
			HoldFor:   durationPtr(5 * time.Minute),
			Timeout:   durationPtr(time.Hour),
			OnFailure: v1alpha1.OnFailureUncordon,
			Drain: v1alpha1.DrainSpec{
				Timeout:             durationPtr(10 * time.Minute),
				IgnoreAllDaemonSets: boolPtr(true),
			},
		},
	}
}

func getRun(t *testing.T, c client.Client, name string) *v1alpha1.MaintenanceRun {
	t.Helper()
	var run v1alpha1.MaintenanceRun
	if err := c.Get(t.Context(), client.ObjectKey{Name: name}, &run); err != nil {
		t.Fatalf("get run: %v", err)
	}
	return &run
}

// driveRun reconciles until the run reaches a terminal phase, advancing the
// fake clock past the hold period whenever a node starts holding.
func driveRun(t *testing.T, r *MaintenanceRunReconciler, c client.Client, name string, fakeClock *clocktesting.FakeClock) *v1alpha1.MaintenanceRun {
	t.Helper()
	for i := 0; i < 20; i++ {
		reconcileRun(t, r, name)
		run := getRun(t, c, name)
		if run.Status.Phase.IsTerminal() {
			return run
		}
		for _, node := range run.Status.Nodes {
			if node.Phase == v1alpha1.NodePhaseDrained {
				fakeClock.Step(6 * time.Minute)
				break
			}
		}
	}
	t.Fatalf("run %q did not converge", name)
	return nil
}

func TestRunDrainsHoldsAndReleasesNode(t *testing.T) {
	now := time.Date(2026, time.January, 4, 2, 0, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	run := testRun("drain", "node-a")
	d := &fakeDrainer{}
	c := fakeClient(t, run, node("node-a", nil))
	r := newRunReconciler(t, c, d, fakeClock)

	final := driveRun(t, r, c, run.Name, fakeClock)
	if final.Status.Phase != v1alpha1.RunPhaseSucceeded {
		t.Fatalf("phase = %q, want Succeeded (conditions: %#v)", final.Status.Phase, final.Status.Conditions)
	}
	if len(final.Status.Nodes) != 1 {
		t.Fatalf("expected one node status, got %d", len(final.Status.Nodes))
	}
	n := final.Status.Nodes[0]
	if n.Phase != v1alpha1.NodePhaseComplete {
		t.Fatalf("node phase = %q, want Complete", n.Phase)
	}
	if n.CordonedAt == nil || n.DrainedAt == nil || n.ReleasedAt == nil {
		t.Fatalf("missing node timestamps: %#v", n)
	}
	if len(d.cordons) != 1 || len(d.drains) != 1 || len(d.uncordons) != 1 {
		t.Fatalf("unexpected drainer calls: cordon=%v drain=%v uncordon=%v", d.cordons, d.drains, d.uncordons)
	}
	condition := findCondition(final.Status.Conditions, "Completed")
	if condition == nil || condition.Status != metav1.ConditionTrue || condition.Reason != "Succeeded" {
		t.Fatalf("Completed condition = %#v", condition)
	}
	if final.Status.CompletionTime == nil {
		t.Fatal("completionTime is nil")
	}
	var updatedNode corev1.Node
	if err := c.Get(t.Context(), client.ObjectKey{Name: "node-a"}, &updatedNode); err != nil {
		t.Fatalf("get node: %v", err)
	}
	if _, ok := updatedNode.Annotations[v1alpha1.NodeHeldByAnnotation]; ok {
		t.Fatal("maintenance lease was not removed from the node")
	}
}

func TestRunSkipsNodeHeldByAnotherRun(t *testing.T) {
	now := time.Date(2026, time.January, 4, 2, 0, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	run := testRun("contended", "node-a")
	heldNode := node("node-a", nil)
	heldNode.Annotations = map[string]string{v1alpha1.NodeHeldByAnnotation: "another-run-uid"}
	d := &fakeDrainer{}
	c := fakeClient(t, run, heldNode)
	r := newRunReconciler(t, c, d, fakeClock)

	final := driveRun(t, r, c, run.Name, fakeClock)
	if final.Status.Phase != v1alpha1.RunPhaseSucceeded {
		t.Fatalf("phase = %q, want Succeeded", final.Status.Phase)
	}
	if final.Status.Nodes[0].Phase != v1alpha1.NodePhaseSkipped {
		t.Fatalf("node phase = %q, want Skipped", final.Status.Nodes[0].Phase)
	}
	if len(d.cordons) != 0 || len(d.drains) != 0 {
		t.Fatalf("controller touched a node held by another run: cordon=%v drain=%v", d.cordons, d.drains)
	}
}

func TestRunLeavesPreexistingCordonInPlace(t *testing.T) {
	now := time.Date(2026, time.January, 4, 2, 0, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	run := testRun("already-cordoned", "node-a")
	d := &fakeDrainer{already: map[string]bool{"node-a": true}}
	c := fakeClient(t, run, node("node-a", nil))
	r := newRunReconciler(t, c, d, fakeClock)

	final := driveRun(t, r, c, run.Name, fakeClock)
	if final.Status.Phase != v1alpha1.RunPhaseSucceeded {
		t.Fatalf("phase = %q, want Succeeded", final.Status.Phase)
	}
	if !final.Status.Nodes[0].AlreadyCordoned {
		t.Fatal("node should be marked AlreadyCordoned")
	}
	if len(d.uncordons) != 0 {
		t.Fatalf("the controller uncordoned a pre-existing cordon: %v", d.uncordons)
	}
	if final.Status.Nodes[0].ReleasedAt == nil {
		t.Fatal("node release was not recorded")
	}
}

func TestRunFailuresUncordonAndSkipRemainingNodes(t *testing.T) {
	now := time.Date(2026, time.January, 4, 2, 0, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	run := testRun("failure", "node-a", "node-b")
	d := &fakeDrainer{drainErr: errors.New("pod disruption budget blocked eviction")}
	c := fakeClient(t, run, node("node-a", nil), node("node-b", nil))
	r := newRunReconciler(t, c, d, fakeClock)

	driveRun(t, r, c, run.Name, fakeClock)
	// A terminal failed run retries releases on the following reconcile.
	reconcileRun(t, r, run.Name)
	final := getRun(t, c, run.Name)
	if final.Status.Phase != v1alpha1.RunPhaseFailed {
		t.Fatalf("phase = %q, want Failed", final.Status.Phase)
	}
	if final.Status.Nodes[0].Phase != v1alpha1.NodePhaseFailed {
		t.Fatalf("first node phase = %q, want Failed", final.Status.Nodes[0].Phase)
	}
	if final.Status.Nodes[1].Phase != v1alpha1.NodePhaseSkipped {
		t.Fatalf("second node phase = %q, want Skipped", final.Status.Nodes[1].Phase)
	}
	if len(d.drains) != 1 {
		t.Fatalf("expected one drain attempt, got %v", d.drains)
	}
	if len(d.uncordons) != 1 || d.uncordons[0] != "node-a" {
		t.Fatalf("expected node-a to be uncordoned, got %v", d.uncordons)
	}
	condition := findCondition(final.Status.Conditions, "Completed")
	if condition == nil || condition.Status != metav1.ConditionFalse || condition.Reason != "DrainFailed" {
		t.Fatalf("Completed condition = %#v", condition)
	}
}

func TestRunLeaveCordonedPolicyAndDeletionCleanup(t *testing.T) {
	now := time.Date(2026, time.January, 4, 2, 0, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	run := testRun("leave-cordoned", "node-a")
	run.Spec.OnFailure = v1alpha1.OnFailureLeaveCordoned
	d := &fakeDrainer{drainErr: errors.New("maintenance failed")}
	c := fakeClient(t, run, node("node-a", nil))
	r := newRunReconciler(t, c, d, fakeClock)

	final := driveRun(t, r, c, run.Name, fakeClock)
	if final.Status.Phase != v1alpha1.RunPhaseFailed {
		t.Fatalf("phase = %q, want Failed", final.Status.Phase)
	}
	if len(d.uncordons) != 0 {
		t.Fatalf("LeaveCordoned policy must not uncordon, got %v", d.uncordons)
	}

	if err := c.Delete(t.Context(), final); err != nil {
		t.Fatalf("delete run: %v", err)
	}
	// The first reconcile performs cleanup and removes the finalizer.
	reconcileRun(t, r, run.Name)
	if len(d.uncordons) != 1 || d.uncordons[0] != "node-a" {
		t.Fatalf("deletion must release the node, got %v", d.uncordons)
	}
}

func TestRunDryRunMakesNoChanges(t *testing.T) {
	now := time.Date(2026, time.January, 4, 2, 0, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	run := testRun("dry-run", "node-a", "node-b")
	run.Spec.DryRun = true
	d := &fakeDrainer{}
	c := fakeClient(t, run, node("node-a", nil), node("node-b", nil))
	r := newRunReconciler(t, c, d, fakeClock)

	final := driveRun(t, r, c, run.Name, fakeClock)
	if final.Status.Phase != v1alpha1.RunPhaseSucceeded {
		t.Fatalf("phase = %q, want Succeeded", final.Status.Phase)
	}
	for _, node := range final.Status.Nodes {
		if node.Phase != v1alpha1.NodePhaseSkipped {
			t.Fatalf("node %s phase = %q, want Skipped", node.Name, node.Phase)
		}
	}
	if len(d.cordons)+len(d.drains)+len(d.uncordons) != 0 {
		t.Fatalf("dry run modified nodes: cordon=%v drain=%v uncordon=%v", d.cordons, d.drains, d.uncordons)
	}
	condition := findCondition(final.Status.Conditions, "Completed")
	if condition == nil || condition.Reason != "DryRun" {
		t.Fatalf("Completed condition = %#v", condition)
	}
}

func TestRunDeadlineExpiresCleanly(t *testing.T) {
	now := time.Date(2026, time.January, 4, 2, 0, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	run := testRun("deadline", "node-a", "node-b")
	d := &fakeDrainer{}
	c := fakeClient(t, run, node("node-a", nil), node("node-b", nil))
	r := newRunReconciler(t, c, d, fakeClock)

	// Drive to the point where the first node is drained and holding.
	var reached bool
	for i := 0; i < 10; i++ {
		reconcileRun(t, r, run.Name)
		current := getRun(t, c, run.Name)
		if len(current.Status.Nodes) > 0 && current.Status.Nodes[0].Phase == v1alpha1.NodePhaseDrained {
			reached = true
			break
		}
	}
	if !reached {
		t.Fatal("run did not reach the hold phase")
	}

	fakeClock.Step(2 * time.Hour)
	reconcileRun(t, r, run.Name)
	final := getRun(t, c, run.Name)
	if final.Status.Phase != v1alpha1.RunPhaseFailed {
		t.Fatalf("phase = %q, want Failed", final.Status.Phase)
	}
	if final.Status.Nodes[0].Phase != v1alpha1.NodePhaseComplete {
		t.Fatalf("drained node phase = %q, want Complete", final.Status.Nodes[0].Phase)
	}
	if final.Status.Nodes[1].Phase != v1alpha1.NodePhaseSkipped {
		t.Fatalf("pending node phase = %q, want Skipped", final.Status.Nodes[1].Phase)
	}
	condition := findCondition(final.Status.Conditions, "Completed")
	if condition == nil || condition.Reason != "DeadlineExceeded" {
		t.Fatalf("Completed condition = %#v", condition)
	}
}

func TestRunDeletionReleasesNodes(t *testing.T) {
	now := time.Date(2026, time.January, 4, 2, 0, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	run := testRun("deletion", "node-a")
	run.Finalizers = []string{v1alpha1.RunFinalizer}
	run.Status = v1alpha1.MaintenanceRunStatus{
		Phase:     v1alpha1.RunPhaseDraining,
		StartTime: &metav1.Time{Time: now},
		Nodes: []v1alpha1.MaintenanceNodeStatus{{
			Name:       "node-a",
			Phase:      v1alpha1.NodePhaseCordoned,
			CordonedAt: &metav1.Time{Time: now},
		}},
	}
	d := &fakeDrainer{}
	c := fakeClient(t, run, node("node-a", nil))
	r := newRunReconciler(t, c, d, fakeClock)

	if err := c.Delete(t.Context(), run); err != nil {
		t.Fatalf("delete run: %v", err)
	}
	reconcileRun(t, r, run.Name)
	if len(d.uncordons) != 1 || d.uncordons[0] != "node-a" {
		t.Fatalf("deletion did not uncordon node: %v", d.uncordons)
	}
	var after v1alpha1.MaintenanceRun
	if err := c.Get(t.Context(), client.ObjectKey{Name: run.Name}, &after); err == nil {
		if len(after.Finalizers) != 0 {
			t.Fatalf("finalizer was not removed: %v", after.Finalizers)
		}
	}
}
