package controller

import (
	"context"
	"fmt"
	"sort"
	"strconv"
	"time"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/utils/clock"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
	"sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/recorder"

	v1alpha1 "github.com/srinivas-kona-devops/quiesce-kubernetes-operator/api/v1alpha1"
	"github.com/srinivas-kona-devops/quiesce-kubernetes-operator/internal/metrics"
)

// MaintenanceWindowReconciler turns MaintenanceWindow schedules into
// MaintenanceRun objects.
type MaintenanceWindowReconciler struct {
	client.Client
	Scheme   *runtime.Scheme
	Recorder recorder.EventRecorder
	Clock    clock.Clock
}

// +kubebuilder:rbac:groups=quiesce.dev,resources=maintenancewindows,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=quiesce.dev,resources=maintenancewindows/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=quiesce.dev,resources=maintenancewindows/finalizers,verbs=update
// +kubebuilder:rbac:groups=quiesce.dev,resources=maintenanceruns,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups="",resources=nodes,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch
// +kubebuilder:rbac:groups=events.k8s.io,resources=events,verbs=create;patch

// Reconcile implements the scheduling loop for a MaintenanceWindow.
func (r *MaintenanceWindowReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var window v1alpha1.MaintenanceWindow
	if err := r.Get(ctx, req.NamespacedName, &window); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}
	if !window.DeletionTimestamp.IsZero() {
		metrics.WindowNextRunTimestampSeconds.DeleteLabelValues(window.Name)
		return ctrl.Result{}, nil
	}

	now := r.now()
	oldStatus := window.Status.DeepCopy()
	specChanged := window.Status.ObservedGeneration != 0 &&
		window.Status.ObservedGeneration != window.Generation
	window.Status.ObservedGeneration = window.Generation

	if _, _, err := parseSchedule(window.Spec.Schedule); err != nil {
		window.Status.Phase = v1alpha1.WindowPhaseIdle
		window.Status.NextRunTime = nil
		window.Status.ActiveRun = ""
		setWindowReadyCondition(&window, metav1.ConditionFalse, "InvalidSchedule", err.Error())
		metrics.WindowNextRunTimestampSeconds.DeleteLabelValues(window.Name)
		return r.updateWindowStatus(ctx, &window, oldStatus, ctrl.Result{})
	}

	runs, err := r.runsForWindow(ctx, &window)
	if err != nil {
		return ctrl.Result{}, fmt.Errorf("list runs for window %q: %w", window.Name, err)
	}
	active := activeRun(runs)

	if window.Spec.Suspend {
		window.Status.Phase = v1alpha1.WindowPhaseSuspended
		window.Status.NextRunTime = nil
		if active != nil {
			window.Status.ActiveRun = active.Name
		} else {
			window.Status.ActiveRun = ""
		}
		setWindowReadyCondition(&window, metav1.ConditionTrue, "Suspended", "Scheduling is suspended; an in-flight run may finish")
		metrics.WindowNextRunTimestampSeconds.DeleteLabelValues(window.Name)
		return r.updateWindowStatus(ctx, &window, oldStatus, ctrl.Result{})
	}

	if active != nil {
		window.Status.Phase = v1alpha1.WindowPhaseActive
		window.Status.ActiveRun = active.Name
	} else {
		window.Status.ActiveRun = ""
		window.Status.Phase = v1alpha1.WindowPhaseIdle
	}

	// A policy or schedule edit invalidates the previously computed
	// occurrence. Recompute from now instead of waiting for a date that may
	// belong to the old schedule. An occurrence that is already open is
	// skipped rather than started under a policy the user just replaced.
	if specChanged {
		computed, err := nextRunAfter(window.Spec.Schedule, now)
		if err != nil {
			setWindowReadyCondition(&window, metav1.ConditionFalse, "InvalidSchedule", err.Error())
			return r.updateWindowStatus(ctx, &window, oldStatus, ctrl.Result{})
		}
		window.Status.NextRunTime = timePtr(computed)
		setWindowReadyCondition(&window, metav1.ConditionTrue, "Scheduled", "Next run at "+computed.UTC().Format(time.RFC3339))
		return r.updateWindowStatus(ctx, &window, oldStatus, requeueAt(computed, now))
	}

	next := window.Status.NextRunTime
	if next == nil {
		if active != nil {
			// The active run's completion event will trigger another reconcile.
			return r.updateWindowStatus(ctx, &window, oldStatus, ctrl.Result{})
		}
		computed, err := nextRunAfter(window.Spec.Schedule, now)
		if err != nil {
			// parseSchedule already succeeded, so this is unreachable unless the
			// schedule is mutated concurrently. Surface it as a condition.
			setWindowReadyCondition(&window, metav1.ConditionFalse, "InvalidSchedule", err.Error())
			return r.updateWindowStatus(ctx, &window, oldStatus, ctrl.Result{})
		}
		window.Status.NextRunTime = timePtr(computed)
		setWindowReadyCondition(&window, metav1.ConditionTrue, "Scheduled", "Next run at "+computed.UTC().Format(time.RFC3339))
		return r.updateWindowStatus(ctx, &window, oldStatus, requeueAt(computed, now))
	}

	windowEnd := next.Add(window.Spec.Schedule.Duration.Duration)

	// The controller was down or a previous run overran: skip this occurrence
	// rather than opening a window in the past.
	if !now.Before(windowEnd) {
		computed, err := nextRunAfter(window.Spec.Schedule, now)
		if err != nil {
			return ctrl.Result{}, err
		}
		window.Status.NextRunTime = timePtr(computed)
		setWindowReadyCondition(&window, metav1.ConditionTrue, "Scheduled", "Next run at "+computed.UTC().Format(time.RFC3339))
		r.eventf(&window, corev1.EventTypeWarning, "MissedSchedule", "Schedule",
			"Window occurrence at %s expired before it could run; next occurrence is %s",
			next.UTC().Format(time.RFC3339), computed.UTC().Format(time.RFC3339))
		return r.updateWindowStatus(ctx, &window, oldStatus, requeueAt(computed, now))
	}

	if now.Before(next.Time) {
		setWindowReadyCondition(&window, metav1.ConditionTrue, "Scheduled", "Next run at "+next.UTC().Format(time.RFC3339))
		return r.updateWindowStatus(ctx, &window, oldStatus, requeueAt(next.Time, now))
	}

	// The window is open. Forbid overlapping runs: advance to the next
	// occurrence and record why this one was skipped.
	if active != nil {
		computed, err := nextRunAfter(window.Spec.Schedule, now)
		if err != nil {
			return ctrl.Result{}, err
		}
		window.Status.NextRunTime = timePtr(computed)
		r.eventf(&window, corev1.EventTypeNormal, "SkippedActiveRun", "Schedule",
			"Skipping window occurrence at %s because run %q is still active",
			next.UTC().Format(time.RFC3339), active.Name)
		return r.updateWindowStatus(ctx, &window, oldStatus, requeueAt(computed, now))
	}

	nodes, err := r.resolveNodes(ctx, &window)
	if err != nil {
		return ctrl.Result{}, err
	}

	computed, err := nextRunAfter(window.Spec.Schedule, now)
	if err != nil {
		return ctrl.Result{}, err
	}

	if len(nodes) == 0 {
		window.Status.NextRunTime = timePtr(computed)
		setWindowReadyCondition(&window, metav1.ConditionTrue, "Scheduled", "Next run at "+computed.UTC().Format(time.RFC3339))
		r.eventf(&window, corev1.EventTypeWarning, "NoMatchingNodes", "SelectNodes",
			"Window occurrence at %s selected no nodes; no run was created", next.UTC().Format(time.RFC3339))
		return r.updateWindowStatus(ctx, &window, oldStatus, requeueAt(computed, now))
	}

	scheduledAt := next.Time
	remaining := windowEnd.Sub(now)
	if remaining <= 0 {
		remaining = time.Second
	}

	run, err := r.ensureRun(ctx, &window, scheduledAt, nodes, remaining)
	if err != nil {
		return ctrl.Result{}, err
	}
	logger.Info("maintenance run scheduled", "run", run.Name, "window", window.Name,
		"scheduledAt", scheduledAt, "nodes", len(nodes))

	window.Status.NextRunTime = timePtr(computed)
	window.Status.LastRunTime = &metav1.Time{Time: scheduledAt}
	setWindowReadyCondition(&window, metav1.ConditionTrue, "Scheduled", "Next run at "+computed.UTC().Format(time.RFC3339))

	if err := r.pruneHistory(ctx, &window, runs); err != nil {
		// Pruning is best effort; the run was created successfully.
		logger.Error(err, "failed to prune run history", "window", window.Name)
	}

	return r.updateWindowStatus(ctx, &window, oldStatus, requeueAt(computed, now))
}

func (r *MaintenanceWindowReconciler) ensureRun(
	ctx context.Context,
	window *v1alpha1.MaintenanceWindow,
	scheduledAt time.Time,
	nodes []string,
	remaining time.Duration,
) (*v1alpha1.MaintenanceRun, error) {
	existing, err := r.findScheduledRun(ctx, window, scheduledAt)
	if err != nil {
		return nil, err
	}
	if existing != nil {
		return existing, nil
	}

	name := runName(window, scheduledAt)
	run := &v1alpha1.MaintenanceRun{
		ObjectMeta: metav1.ObjectMeta{
			Name: name,
			Labels: map[string]string{
				v1alpha1.LabelWindowUID:   string(window.UID),
				v1alpha1.LabelScheduledAt: strconv.FormatInt(scheduledAt.Unix(), 10),
			},
		},
		Spec: v1alpha1.MaintenanceRunSpec{
			WindowName: window.Name,
			Nodes:      nodes,
			Drain:      window.Spec.Drain,
			HoldFor:    window.Spec.HoldFor,
			Timeout:    &metav1.Duration{Duration: remaining},
			DryRun:     window.Spec.DryRun,
			OnFailure:  window.Spec.OnFailure,
		},
	}
	if err := controllerutil.SetControllerReference(window, run, r.Scheme); err != nil {
		return nil, fmt.Errorf("set owner reference on run: %w", err)
	}
	if err := r.Create(ctx, run); err != nil {
		// Another controller instance may have created the same deterministic
		// name concurrently; return the winner instead of failing the reconcile.
		if apierrors.IsAlreadyExists(err) {
			existing := &v1alpha1.MaintenanceRun{}
			if getErr := r.Get(ctx, client.ObjectKey{Name: name}, existing); getErr == nil {
				return existing, nil
			}
		}
		return nil, fmt.Errorf("create maintenance run for window %q: %w", window.Name, err)
	}
	r.eventf(window, corev1.EventTypeNormal, "RunCreated", "Schedule",
		"Created maintenance run %q for %d node(s)", run.Name, len(nodes))
	return run, nil
}

func (r *MaintenanceWindowReconciler) findScheduledRun(
	ctx context.Context,
	window *v1alpha1.MaintenanceWindow,
	scheduledAt time.Time,
) (*v1alpha1.MaintenanceRun, error) {
	var runs v1alpha1.MaintenanceRunList
	if err := r.List(ctx, &runs, client.MatchingLabels{
		v1alpha1.LabelWindowUID:   string(window.UID),
		v1alpha1.LabelScheduledAt: strconv.FormatInt(scheduledAt.Unix(), 10),
	}); err != nil {
		return nil, fmt.Errorf("list runs for window %q: %w", window.Name, err)
	}
	if len(runs.Items) == 0 {
		return nil, nil
	}
	sort.Slice(runs.Items, func(i, j int) bool {
		return runs.Items[i].Name < runs.Items[j].Name
	})
	return &runs.Items[0], nil
}

func (r *MaintenanceWindowReconciler) runsForWindow(ctx context.Context, window *v1alpha1.MaintenanceWindow) ([]v1alpha1.MaintenanceRun, error) {
	var runs v1alpha1.MaintenanceRunList
	if err := r.List(ctx, &runs, client.MatchingLabels{
		v1alpha1.LabelWindowUID: string(window.UID),
	}); err != nil {
		return nil, err
	}
	return runs.Items, nil
}

func (r *MaintenanceWindowReconciler) resolveNodes(ctx context.Context, window *v1alpha1.MaintenanceWindow) ([]string, error) {
	if len(window.Spec.Nodes) > 0 {
		return uniqueStrings(window.Spec.Nodes), nil
	}
	if window.Spec.NodeSelector == nil {
		return nil, fmt.Errorf("window %q has neither nodes nor nodeSelector", window.Name)
	}
	selector, err := metav1.LabelSelectorAsSelector(window.Spec.NodeSelector)
	if err != nil {
		return nil, fmt.Errorf("invalid nodeSelector: %w", err)
	}
	var nodes corev1.NodeList
	if err := r.List(ctx, &nodes, client.MatchingLabelsSelector{Selector: selector}); err != nil {
		return nil, fmt.Errorf("list nodes: %w", err)
	}
	names := make([]string, 0, len(nodes.Items))
	for i := range nodes.Items {
		names = append(names, nodes.Items[i].Name)
	}
	sort.Strings(names)
	return names, nil
}

func (r *MaintenanceWindowReconciler) pruneHistory(ctx context.Context, window *v1alpha1.MaintenanceWindow, runs []v1alpha1.MaintenanceRun) error {
	limit := int(window.Spec.HistoryLimit)
	if limit <= 0 {
		limit = 10
	}
	terminal := make([]v1alpha1.MaintenanceRun, 0, len(runs))
	for i := range runs {
		if !runs[i].Status.Phase.IsTerminal() {
			continue
		}
		if !runs[i].DeletionTimestamp.IsZero() {
			continue
		}
		// Never prune a run that still holds a cordoned node. Deleting it
		// would run the finalizer, which releases nodes regardless of the
		// failure policy, silently overriding LeaveCordoned. Such runs are
		// retained until an operator deletes them deliberately.
		if hasUnreleasedNode(&runs[i]) {
			continue
		}
		terminal = append(terminal, runs[i])
	}
	sort.Slice(terminal, func(i, j int) bool {
		if terminal[i].CreationTimestamp.Equal(&terminal[j].CreationTimestamp) {
			return terminal[i].Name < terminal[j].Name
		}
		return terminal[i].CreationTimestamp.Before(&terminal[j].CreationTimestamp)
	})
	for i := 0; i < len(terminal)-limit; i++ {
		if err := r.Delete(ctx, &terminal[i]); client.IgnoreNotFound(err) != nil {
			return err
		}
	}
	return nil
}

func (r *MaintenanceWindowReconciler) updateWindowStatus(
	ctx context.Context,
	window *v1alpha1.MaintenanceWindow,
	oldStatus *v1alpha1.MaintenanceWindowStatus,
	result ctrl.Result,
) (ctrl.Result, error) {
	if window.Status.NextRunTime != nil {
		metrics.WindowNextRunTimestampSeconds.WithLabelValues(window.Name).Set(float64(window.Status.NextRunTime.Unix()))
	} else {
		metrics.WindowNextRunTimestampSeconds.DeleteLabelValues(window.Name)
	}
	if equality.Semantic.DeepEqual(oldStatus, &window.Status) {
		return result, nil
	}
	if err := r.Status().Update(ctx, window); err != nil {
		return ctrl.Result{}, fmt.Errorf("update window status: %w", err)
	}
	return result, nil
}

func (r *MaintenanceWindowReconciler) now() time.Time {
	if r.Clock != nil {
		return r.Clock.Now().UTC()
	}
	return time.Now().UTC()
}

func (r *MaintenanceWindowReconciler) eventf(window *v1alpha1.MaintenanceWindow, eventType, reason, action, message string, args ...any) {
	if r.Recorder != nil {
		r.Recorder.Eventf(window, nil, eventType, reason, action, message, args...)
	}
}

// SetupWithManager sets up the controller with the Manager.
func (r *MaintenanceWindowReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.MaintenanceWindow{}).
		Owns(&v1alpha1.MaintenanceRun{}).
		Named("maintenancewindow").
		Complete(r)
}

func setWindowReadyCondition(window *v1alpha1.MaintenanceWindow, status metav1.ConditionStatus, reason, message string) {
	meta.SetStatusCondition(&window.Status.Conditions, metav1.Condition{
		Type:               "Ready",
		Status:             status,
		Reason:             reason,
		Message:            message,
		ObservedGeneration: window.Generation,
	})
}

func activeRun(runs []v1alpha1.MaintenanceRun) *v1alpha1.MaintenanceRun {
	for i := range runs {
		if !runs[i].Status.Phase.IsTerminal() {
			return &runs[i]
		}
	}
	return nil
}

func hasUnreleasedNode(run *v1alpha1.MaintenanceRun) bool {
	for i := range run.Status.Nodes {
		if run.Status.Nodes[i].CordonedAt != nil && run.Status.Nodes[i].ReleasedAt == nil {
			return true
		}
	}
	return false
}

func requeueAt(t, now time.Time) ctrl.Result {
	delay := t.Sub(now)
	if delay < time.Second {
		delay = time.Second
	}
	return ctrl.Result{RequeueAfter: delay}
}

func timePtr(t time.Time) *metav1.Time {
	return &metav1.Time{Time: t.UTC()}
}
