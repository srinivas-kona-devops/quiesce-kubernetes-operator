package controller

import (
	"reflect"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	clocktesting "k8s.io/utils/clock/testing"
	"sigs.k8s.io/controller-runtime/pkg/client"

	v1alpha1 "github.com/srinivas-kona-devops/quiesce-kubernetes-operator/api/v1alpha1"
)

func testWindow(name string) *v1alpha1.MaintenanceWindow {
	return &v1alpha1.MaintenanceWindow{
		ObjectMeta: metav1.ObjectMeta{
			Name:       name,
			UID:        types.UID("window-uid"),
			Generation: 1,
		},
		Spec: v1alpha1.MaintenanceWindowSpec{
			Schedule: v1alpha1.ScheduleSpec{
				Cron:     "0 2 * * 0",
				TimeZone: "UTC",
				Duration: metav1.Duration{Duration: time.Hour},
			},
			NodeSelector: &metav1.LabelSelector{
				MatchLabels: map[string]string{"pool": "workers"},
			},
			HoldFor: durationPtr(10 * time.Minute),
			Drain: v1alpha1.DrainSpec{
				Timeout:             durationPtr(10 * time.Minute),
				IgnoreAllDaemonSets: boolPtr(true),
			},
			HistoryLimit: 10,
			OnFailure:    v1alpha1.OnFailureUncordon,
		},
	}
}

func TestWindowCreatesRunWhenDue(t *testing.T) {
	now := time.Date(2026, time.January, 4, 2, 0, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	window := testWindow("weekly")
	scheduled := now.Add(-time.Minute)
	window.Status.NextRunTime = &metav1.Time{Time: scheduled}
	window.Status.Phase = v1alpha1.WindowPhaseIdle

	c := fakeClient(t, window,
		node("node-b", map[string]string{"pool": "workers"}),
		node("node-a", map[string]string{"pool": "workers"}),
		node("other", map[string]string{"pool": "system"}),
	)
	r := newWindowReconciler(t, c, fakeClock)

	result := reconcileWindow(t, r, window.Name)
	if result.RequeueAfter <= 0 {
		t.Fatalf("expected a requeue for the next occurrence, got %+v", result)
	}

	var runs v1alpha1.MaintenanceRunList
	if err := c.List(t.Context(), &runs); err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(runs.Items) != 1 {
		t.Fatalf("expected 1 run, got %d", len(runs.Items))
	}
	run := runs.Items[0]
	if want := runName(window, scheduled); run.Name != want {
		t.Fatalf("run name = %q, want deterministic name %q", run.Name, want)
	}
	if len(run.Spec.Nodes) != 2 || run.Spec.Nodes[0] != "node-a" || run.Spec.Nodes[1] != "node-b" {
		t.Fatalf("unexpected nodes: %#v", run.Spec.Nodes)
	}
	if run.Spec.Timeout == nil || run.Spec.Timeout.Duration <= 0 || run.Spec.Timeout.Duration > time.Hour {
		t.Fatalf("run timeout %v is outside the window", run.Spec.Timeout)
	}
	if run.Spec.WindowName != window.Name {
		t.Fatalf("windowName = %q, want %q", run.Spec.WindowName, window.Name)
	}
	if run.Labels[v1alpha1.LabelWindowUID] != string(window.UID) {
		t.Fatalf("window uid label = %q", run.Labels[v1alpha1.LabelWindowUID])
	}
	owner := metav1.GetControllerOf(&run)
	if owner == nil || owner.Name != window.Name || owner.UID != window.UID {
		t.Fatalf("unexpected owner reference: %#v", owner)
	}

	var updated v1alpha1.MaintenanceWindow
	if err := c.Get(t.Context(), client.ObjectKey{Name: window.Name}, &updated); err != nil {
		t.Fatalf("get window: %v", err)
	}
	if updated.Status.LastRunTime == nil || !updated.Status.LastRunTime.Time.Equal(scheduled) {
		t.Fatalf("lastRunTime = %v, want %s", updated.Status.LastRunTime, scheduled)
	}
	wantNext := time.Date(2026, time.January, 11, 2, 0, 0, 0, time.UTC)
	if updated.Status.NextRunTime == nil || !updated.Status.NextRunTime.Time.Equal(wantNext) {
		t.Fatalf("nextRunTime = %v, want %s", updated.Status.NextRunTime, wantNext)
	}
	condition := findCondition(updated.Status.Conditions, "Ready")
	if condition == nil || condition.Status != metav1.ConditionTrue {
		t.Fatalf("Ready condition = %#v", condition)
	}

	// A second reconcile must not create a duplicate run for the same
	// occurrence.
	reconcileWindow(t, r, window.Name)
	if err := c.List(t.Context(), &runs); err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(runs.Items) != 1 {
		t.Fatalf("duplicate run created: %d runs", len(runs.Items))
	}
}

func TestWindowComputesInitialNextRun(t *testing.T) {
	now := time.Date(2026, time.January, 4, 1, 0, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	window := testWindow("weekly")
	c := fakeClient(t, window)
	r := newWindowReconciler(t, c, fakeClock)

	result := reconcileWindow(t, r, window.Name)
	if result.RequeueAfter <= 0 {
		t.Fatalf("expected requeue, got %+v", result)
	}
	var updated v1alpha1.MaintenanceWindow
	if err := c.Get(t.Context(), client.ObjectKey{Name: window.Name}, &updated); err != nil {
		t.Fatalf("get window: %v", err)
	}
	want := time.Date(2026, time.January, 4, 2, 0, 0, 0, time.UTC)
	if updated.Status.NextRunTime == nil || !updated.Status.NextRunTime.Time.Equal(want) {
		t.Fatalf("nextRunTime = %v, want %s", updated.Status.NextRunTime, want)
	}
}

func TestWindowRecomputesNextRunAfterSpecChange(t *testing.T) {
	now := time.Date(2026, time.January, 4, 4, 0, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	window := testWindow("rescheduled")
	window.Generation = 2
	window.Status.ObservedGeneration = 1
	window.Spec.Schedule.Cron = "0 3 * * *"
	window.Status.NextRunTime = &metav1.Time{Time: time.Date(2026, time.January, 11, 2, 0, 0, 0, time.UTC)}

	c := fakeClient(t, window, node("node-a", map[string]string{"pool": "workers"}))
	r := newWindowReconciler(t, c, fakeClock)

	result := reconcileWindow(t, r, window.Name)
	if result.RequeueAfter <= 0 {
		t.Fatalf("expected a requeue for the new schedule, got %+v", result)
	}

	var updated v1alpha1.MaintenanceWindow
	if err := c.Get(t.Context(), client.ObjectKey{Name: window.Name}, &updated); err != nil {
		t.Fatalf("get window: %v", err)
	}
	want := time.Date(2026, time.January, 5, 3, 0, 0, 0, time.UTC)
	if updated.Status.NextRunTime == nil || !updated.Status.NextRunTime.Time.Equal(want) {
		t.Fatalf("nextRunTime = %v, want %s (old schedule must not be retained)", updated.Status.NextRunTime, want)
	}
	if updated.Status.ObservedGeneration != window.Generation {
		t.Fatalf("observedGeneration = %d, want %d", updated.Status.ObservedGeneration, window.Generation)
	}

	var runs v1alpha1.MaintenanceRunList
	if err := c.List(t.Context(), &runs); err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(runs.Items) != 0 {
		t.Fatalf("spec change must not start the previously computed occurrence; got %d run(s)", len(runs.Items))
	}
}

func TestSuspendedWindowDoesNotCreateRuns(t *testing.T) {
	now := time.Date(2026, time.January, 4, 2, 30, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	window := testWindow("suspended")
	window.Spec.Suspend = true
	window.Status.NextRunTime = &metav1.Time{Time: now.Add(-30 * time.Minute)}
	c := fakeClient(t, window, node("node-a", map[string]string{"pool": "workers"}))
	r := newWindowReconciler(t, c, fakeClock)

	reconcileWindow(t, r, window.Name)

	var runs v1alpha1.MaintenanceRunList
	if err := c.List(t.Context(), &runs); err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(runs.Items) != 0 {
		t.Fatalf("expected no runs while suspended, got %d", len(runs.Items))
	}
	var updated v1alpha1.MaintenanceWindow
	if err := c.Get(t.Context(), client.ObjectKey{Name: window.Name}, &updated); err != nil {
		t.Fatalf("get window: %v", err)
	}
	if updated.Status.Phase != v1alpha1.WindowPhaseSuspended {
		t.Fatalf("phase = %q, want Suspended", updated.Status.Phase)
	}
	if updated.Status.NextRunTime != nil {
		t.Fatalf("nextRunTime = %v, want nil", updated.Status.NextRunTime)
	}
}

func TestWindowSkipsOccurrenceWhenRunIsActive(t *testing.T) {
	now := time.Date(2026, time.January, 4, 2, 10, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	window := testWindow("active")
	window.Status.NextRunTime = &metav1.Time{Time: now.Add(-10 * time.Minute)}

	activeRun := &v1alpha1.MaintenanceRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:   "active-run",
			Labels: map[string]string{v1alpha1.LabelWindowUID: string(window.UID)},
		},
		Spec:   v1alpha1.MaintenanceRunSpec{Nodes: []string{"node-a"}},
		Status: v1alpha1.MaintenanceRunStatus{Phase: v1alpha1.RunPhaseDraining},
	}
	c := fakeClient(t, window, activeRun, node("node-a", map[string]string{"pool": "workers"}))
	r := newWindowReconciler(t, c, fakeClock)

	reconcileWindow(t, r, window.Name)

	var runs v1alpha1.MaintenanceRunList
	if err := c.List(t.Context(), &runs); err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(runs.Items) != 1 {
		t.Fatalf("expected only the active run, got %d", len(runs.Items))
	}
	var updated v1alpha1.MaintenanceWindow
	if err := c.Get(t.Context(), client.ObjectKey{Name: window.Name}, &updated); err != nil {
		t.Fatalf("get window: %v", err)
	}
	if updated.Status.Phase != v1alpha1.WindowPhaseActive || updated.Status.ActiveRun != activeRun.Name {
		t.Fatalf("unexpected window status: %#v", updated.Status)
	}
	wantNext := time.Date(2026, time.January, 11, 2, 0, 0, 0, time.UTC)
	if updated.Status.NextRunTime == nil || !updated.Status.NextRunTime.Time.Equal(wantNext) {
		t.Fatalf("nextRunTime = %v, want %s", updated.Status.NextRunTime, wantNext)
	}
}

func TestWindowReportsInvalidSchedule(t *testing.T) {
	now := time.Date(2026, time.January, 4, 2, 0, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	window := testWindow("invalid")
	window.Spec.Schedule.Cron = "every sunday please"
	c := fakeClient(t, window)
	r := newWindowReconciler(t, c, fakeClock)

	reconcileWindow(t, r, window.Name)

	var updated v1alpha1.MaintenanceWindow
	if err := c.Get(t.Context(), client.ObjectKey{Name: window.Name}, &updated); err != nil {
		t.Fatalf("get window: %v", err)
	}
	condition := findCondition(updated.Status.Conditions, "Ready")
	if condition == nil || condition.Status != metav1.ConditionFalse || condition.Reason != "InvalidSchedule" {
		t.Fatalf("Ready condition = %#v", condition)
	}
}

func TestWindowWithNoMatchingNodesAdvancesSchedule(t *testing.T) {
	now := time.Date(2026, time.January, 4, 2, 0, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	window := testWindow("empty")
	window.Status.NextRunTime = &metav1.Time{Time: now}
	c := fakeClient(t, window, node("node-a", map[string]string{"pool": "system"}))
	r := newWindowReconciler(t, c, fakeClock)

	reconcileWindow(t, r, window.Name)

	var runs v1alpha1.MaintenanceRunList
	if err := c.List(t.Context(), &runs); err != nil {
		t.Fatalf("list runs: %v", err)
	}
	if len(runs.Items) != 0 {
		t.Fatalf("expected no runs, got %d", len(runs.Items))
	}
	var updated v1alpha1.MaintenanceWindow
	if err := c.Get(t.Context(), client.ObjectKey{Name: window.Name}, &updated); err != nil {
		t.Fatalf("get window: %v", err)
	}
	wantNext := time.Date(2026, time.January, 11, 2, 0, 0, 0, time.UTC)
	if updated.Status.NextRunTime == nil || !updated.Status.NextRunTime.Time.Equal(wantNext) {
		t.Fatalf("nextRunTime = %v, want %s", updated.Status.NextRunTime, wantNext)
	}
}

func TestWindowPrunesHistory(t *testing.T) {
	now := time.Date(2026, time.January, 4, 2, 0, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	window := testWindow("history")
	window.Spec.HistoryLimit = 2
	window.Status.NextRunTime = &metav1.Time{Time: now}

	makeOld := func(name string, created time.Time) *v1alpha1.MaintenanceRun {
		return &v1alpha1.MaintenanceRun{
			ObjectMeta: metav1.ObjectMeta{
				Name:              name,
				Labels:            map[string]string{v1alpha1.LabelWindowUID: string(window.UID)},
				CreationTimestamp: metav1.NewTime(created),
			},
			Spec:   v1alpha1.MaintenanceRunSpec{Nodes: []string{"node-a"}},
			Status: v1alpha1.MaintenanceRunStatus{Phase: v1alpha1.RunPhaseSucceeded},
		}
	}
	c := fakeClient(t, window,
		makeOld("old-1", now.Add(-3*time.Hour)),
		makeOld("old-2", now.Add(-2*time.Hour)),
		makeOld("old-3", now.Add(-time.Hour)),
		node("node-a", map[string]string{"pool": "workers"}),
	)
	r := newWindowReconciler(t, c, fakeClock)

	reconcileWindow(t, r, window.Name)

	var runs v1alpha1.MaintenanceRunList
	if err := c.List(t.Context(), &runs); err != nil {
		t.Fatalf("list runs: %v", err)
	}
	names := map[string]bool{}
	for i := range runs.Items {
		names[runs.Items[i].Name] = true
	}
	if names["old-1"] {
		t.Fatal("oldest terminal run was not pruned")
	}
	if !names["old-2"] || !names["old-3"] {
		t.Fatalf("recent history was pruned: %v", names)
	}
	if len(runs.Items) != 3 {
		t.Fatalf("expected 2 history runs plus the new run, got %d", len(runs.Items))
	}
}

func TestWindowKeepsRunsThatStillHoldCordonedNodes(t *testing.T) {
	now := time.Date(2026, time.January, 4, 2, 0, 0, 0, time.UTC)
	fakeClock := clocktesting.NewFakeClock(now)
	window := testWindow("keep-held")
	window.Spec.HistoryLimit = 1
	window.Status.NextRunTime = &metav1.Time{Time: now}

	labels := map[string]string{v1alpha1.LabelWindowUID: string(window.UID)}
	held := &v1alpha1.MaintenanceRun{
		ObjectMeta: metav1.ObjectMeta{
			Name:              "leave-cordoned",
			Labels:            labels,
			CreationTimestamp: metav1.NewTime(now.Add(-3 * time.Hour)),
		},
		Spec: v1alpha1.MaintenanceRunSpec{
			Nodes:     []string{"node-a"},
			OnFailure: v1alpha1.OnFailureLeaveCordoned,
		},
		Status: v1alpha1.MaintenanceRunStatus{
			Phase: v1alpha1.RunPhaseFailed,
			Nodes: []v1alpha1.MaintenanceNodeStatus{{
				Name:       "node-a",
				Phase:      v1alpha1.NodePhaseFailed,
				CordonedAt: &metav1.Time{Time: now.Add(-3 * time.Hour)},
			}},
		},
	}
	released := func(name string, created time.Time) *v1alpha1.MaintenanceRun {
		return &v1alpha1.MaintenanceRun{
			ObjectMeta: metav1.ObjectMeta{
				Name:              name,
				Labels:            labels,
				CreationTimestamp: metav1.NewTime(created),
			},
			Spec:   v1alpha1.MaintenanceRunSpec{Nodes: []string{"node-a"}},
			Status: v1alpha1.MaintenanceRunStatus{Phase: v1alpha1.RunPhaseSucceeded},
		}
	}
	c := fakeClient(t, window, held,
		released("released-1", now.Add(-2*time.Hour)),
		released("released-2", now.Add(-time.Hour)),
		node("node-a", map[string]string{"pool": "workers"}),
	)
	r := newWindowReconciler(t, c, fakeClock)

	reconcileWindow(t, r, window.Name)

	var runs v1alpha1.MaintenanceRunList
	if err := c.List(t.Context(), &runs); err != nil {
		t.Fatalf("list runs: %v", err)
	}
	names := map[string]bool{}
	for i := range runs.Items {
		names[runs.Items[i].Name] = true
	}
	if !names["leave-cordoned"] {
		t.Fatal("history pruning deleted a run that still holds a cordoned node")
	}
	if names["released-1"] {
		t.Fatal("oldest fully released terminal run was not pruned")
	}
	if !names["released-2"] {
		t.Fatal("recent terminal history was pruned")
	}
	if len(runs.Items) != 3 {
		t.Fatalf("expected held run, one history run, and the new run; got %d", len(runs.Items))
	}
}

func findCondition(conditions []metav1.Condition, conditionType string) *metav1.Condition {
	for i := range conditions {
		if conditions[i].Type == conditionType {
			return &conditions[i]
		}
	}
	return nil
}

func TestScheduledRunPreservesPolicyOnRetry(t *testing.T) {
	at := time.Date(2026, time.January, 4, 2, 0, 0, 0, time.UTC)
	w := testWindow("weekly")
	grace := int64(12)
	w.Spec.Drain = v1alpha1.DrainSpec{
		GracePeriodSeconds: &grace, Timeout: durationPtr(time.Minute), IgnoreAllDaemonSets: boolPtr(false),
		Force: true, DeleteEmptyDirData: true, DisableEviction: true,
	}
	w.Spec.OnFailure = v1alpha1.OnFailureLeaveCordoned
	w.Spec.DryRun = true
	c := fakeClient(t, w)
	r := newWindowReconciler(t, c, clocktesting.NewFakeClock(at))
	first, err := r.ensureRun(t.Context(), w, at, []string{"worker"}, 30*time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	want := v1alpha1.MaintenanceRunSpec{WindowName: w.Name, Nodes: []string{"worker"}, Drain: w.Spec.Drain, HoldFor: w.Spec.HoldFor, Timeout: durationPtr(30 * time.Minute), DryRun: true, OnFailure: v1alpha1.OnFailureLeaveCordoned}
	// A retry after a policy edit must not turn an existing preview into a real drain.
	w.Spec.DryRun = false
	w.Spec.Drain = v1alpha1.DrainSpec{}
	again, err := r.ensureRun(t.Context(), w, at, []string{"other"}, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	if first.Name != again.Name || !reflect.DeepEqual(again.Spec, want) {
		t.Fatalf("retry changed scheduled run: %+v", again)
	}
	var runs v1alpha1.MaintenanceRunList
	if err := c.List(t.Context(), &runs); err != nil {
		t.Fatal(err)
	}
	if len(runs.Items) != 1 {
		t.Fatalf("got %d runs for one occurrence", len(runs.Items))
	}
}
