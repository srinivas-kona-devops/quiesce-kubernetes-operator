package controller

import (
	"context"
	"errors"
	"fmt"
	"time"

	corev1 "k8s.io/api/core/v1"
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
	"github.com/srinivas-kona-devops/quiesce-kubernetes-operator/internal/drainer"
	"github.com/srinivas-kona-devops/quiesce-kubernetes-operator/internal/metrics"
)

const (
	defaultHoldFor      = 10 * time.Minute
	defaultDrainTimeout = 10 * time.Minute
	defaultRunTimeout   = time.Hour
)

// MaintenanceRunReconciler executes the cordon, drain, hold, and release state
// machine for a MaintenanceRun. Nodes are processed sequentially; only one
// node per run is out of service at a time.
type MaintenanceRunReconciler struct {
	client.Client
	Scheme    *runtime.Scheme
	Recorder  recorder.EventRecorder
	Drainer   drainer.Drainer
	Clock     clock.Clock
	APIReader client.Reader
}

// +kubebuilder:rbac:groups=quiesce.dev,resources=maintenanceruns,verbs=get;list;watch;create;update;patch;delete
// +kubebuilder:rbac:groups=quiesce.dev,resources=maintenanceruns/status,verbs=get;update;patch
// +kubebuilder:rbac:groups=quiesce.dev,resources=maintenanceruns/finalizers,verbs=update
// +kubebuilder:rbac:groups="",resources=nodes,verbs=get;list;watch;update;patch
// +kubebuilder:rbac:groups="",resources=pods,verbs=get;list;watch;delete
// +kubebuilder:rbac:groups="",resources=pods/eviction,verbs=create
// +kubebuilder:rbac:groups=apps,resources=daemonsets,verbs=get
// +kubebuilder:rbac:groups="",resources=events,verbs=create;patch
// +kubebuilder:rbac:groups=events.k8s.io,resources=events,verbs=create;patch

// Reconcile implements the maintenance run state machine.
func (r *MaintenanceRunReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := log.FromContext(ctx)

	var run v1alpha1.MaintenanceRun
	if err := r.Get(ctx, req.NamespacedName, &run); err != nil {
		return ctrl.Result{}, client.IgnoreNotFound(err)
	}

	if !run.DeletionTimestamp.IsZero() {
		return r.finalize(ctx, &run)
	}

	if run.Status.Phase.IsTerminal() {
		return r.reconcileTerminal(ctx, &run)
	}

	if !controllerutil.ContainsFinalizer(&run, v1alpha1.RunFinalizer) {
		controllerutil.AddFinalizer(&run, v1alpha1.RunFinalizer)
		if err := r.Update(ctx, &run); err != nil {
			return ctrl.Result{}, fmt.Errorf("add finalizer: %w", err)
		}
		return ctrl.Result{RequeueAfter: time.Second}, nil
	}

	now := r.now()
	if run.Status.StartTime == nil {
		r.initializeRun(&run, now)
		if run.Spec.DryRun {
			r.markSucceeded(&run, "DryRun", "Dry run completed; no nodes were modified")
			r.eventf(&run, corev1.EventTypeNormal, "DryRunCompleted", "DryRun",
				"Resolved %d node(s); no actions taken", len(run.Spec.Nodes))
			return r.updateRunStatus(ctx, &run, ctrl.Result{})
		}
		r.eventf(&run, corev1.EventTypeNormal, "Started", "Start",
			"Maintenance run started for %d node(s)", len(run.Spec.Nodes))
		return r.updateRunStatus(ctx, &run, ctrl.Result{RequeueAfter: time.Second})
	}

	deadline := r.runDeadline(&run)
	if !now.Before(deadline) {
		r.eventf(&run, corev1.EventTypeWarning, "DeadlineExceeded", "Expire",
			"Run deadline %s exceeded", deadline.UTC().Format(time.RFC3339))
		return r.expire(ctx, &run)
	}

	current := nextNode(&run)
	if current == nil {
		if failed := failedNode(&run); failed != nil {
			r.markFailed(&run, "NodeFailed", fmt.Sprintf("node %q failed", failed.Name))
			return r.updateRunStatus(ctx, &run, ctrl.Result{})
		}
		r.markSucceeded(&run, "Succeeded", "All selected nodes were drained and released")
		r.eventf(&run, corev1.EventTypeNormal, "Completed", "Complete",
			"Maintenance run completed successfully")
		return r.updateRunStatus(ctx, &run, ctrl.Result{})
	}

	logger.V(1).Info("processing node", "run", run.Name, "node", current.Name, "phase", current.Phase)

	switch current.Phase {
	case v1alpha1.NodePhasePending:
		return r.cordonIntent(ctx, &run, current, now)
	case v1alpha1.NodePhaseCordoning:
		return r.applyCordon(ctx, &run, current, now)
	case v1alpha1.NodePhaseCordoned:
		return r.drainNode(ctx, &run, current, deadline)
	case v1alpha1.NodePhaseDrained:
		return r.holdNode(ctx, &run, current, now, deadline)
	default:
		// A non-terminal phase outside the known set would otherwise wedge the
		// run forever. Fail loudly instead.
		r.markFailed(&run, "UnknownNodePhase", fmt.Sprintf("node %q has unknown phase %q", current.Name, current.Phase))
		return r.updateRunStatus(ctx, &run, ctrl.Result{})
	}
}

// cordonIntent persists the intent to cordon a node before changing cluster
// state. If the controller crashes between the two steps, the retry still knows
// that the node may have been cordoned by this run.
func (r *MaintenanceRunReconciler) cordonIntent(ctx context.Context, run *v1alpha1.MaintenanceRun, node *v1alpha1.MaintenanceNodeStatus, now time.Time) (ctrl.Result, error) {
	var apiNode corev1.Node
	if err := r.nodeReader().Get(ctx, client.ObjectKey{Name: node.Name}, &apiNode); err != nil {
		if apierrors.IsNotFound(err) {
			node.Phase = v1alpha1.NodePhaseSkipped
			node.Message = "node no longer exists"
			return r.updateRunStatus(ctx, run, ctrl.Result{RequeueAfter: time.Second})
		}
		return ctrl.Result{}, fmt.Errorf("get node %q: %w", node.Name, err)
	}

	holder := apiNode.Annotations[v1alpha1.NodeHeldByAnnotation]
	if holder != "" && holder != string(run.UID) {
		node.Phase = v1alpha1.NodePhaseSkipped
		node.Message = fmt.Sprintf("node is held by another maintenance run (%s)", holder)
		r.eventf(run, corev1.EventTypeWarning, "NodeHeld", "Cordon",
			"Skipping node %s because it is held by another maintenance run", node.Name)
		return r.updateRunStatus(ctx, run, ctrl.Result{RequeueAfter: time.Second})
	}

	node.AlreadyCordoned = apiNode.Spec.Unschedulable
	if holder != string(run.UID) {
		if apiNode.Annotations == nil {
			apiNode.Annotations = map[string]string{}
		}
		apiNode.Annotations[v1alpha1.NodeHeldByAnnotation] = string(run.UID)
		if err := r.Update(ctx, &apiNode); err != nil {
			return ctrl.Result{}, fmt.Errorf("acquire maintenance lease on node %q: %w", node.Name, err)
		}
	}

	node.Phase = v1alpha1.NodePhaseCordoning
	node.CordonedAt = timePtr(now)
	if node.AlreadyCordoned {
		node.Message = "node was already cordoned; it will be drained but not uncordoned"
	} else {
		node.Message = "cordon intent recorded"
	}
	return r.updateRunStatus(ctx, run, ctrl.Result{RequeueAfter: time.Second})
}

func (r *MaintenanceRunReconciler) applyCordon(ctx context.Context, run *v1alpha1.MaintenanceRun, node *v1alpha1.MaintenanceNodeStatus, now time.Time) (ctrl.Result, error) {
	alreadyCordoned, err := r.Drainer.Cordon(ctx, node.Name)
	if err != nil {
		if ctx.Err() != nil {
			return ctrl.Result{}, err
		}
		if apierrors.IsNotFound(err) {
			node.Phase = v1alpha1.NodePhaseSkipped
			node.Message = "node no longer exists"
			return r.updateRunStatus(ctx, run, ctrl.Result{RequeueAfter: time.Second})
		}
		node.AlreadyCordoned = alreadyCordoned
		node.Phase = v1alpha1.NodePhaseFailed
		node.Message = "cordon failed: " + err.Error()
		r.markFailed(run, "CordonFailed", fmt.Sprintf("failed to cordon node %q: %v", node.Name, err))
		r.eventf(run, corev1.EventTypeWarning, "CordonFailed", "Cordon", "Failed to cordon node %s: %v", node.Name, err)
		return r.updateRunStatus(ctx, run, ctrl.Result{})
	}

	// Re-read the observed state in case an administrator cordoned the node
	// between the intent and the operation.
	node.AlreadyCordoned = node.AlreadyCordoned || alreadyCordoned
	node.Phase = v1alpha1.NodePhaseCordoned
	node.CordonedAt = timePtr(now)
	if node.AlreadyCordoned {
		node.Message = "node already cordoned; drain will proceed without automatic uncordon"
		r.eventf(run, corev1.EventTypeNormal, "NodeAlreadyCordoned", "Cordon",
			"Node %s was already cordoned; Quiesce will not uncordon it", node.Name)
	} else {
		node.Message = "node cordoned"
		r.eventf(run, corev1.EventTypeNormal, "NodeCordoned", "Cordon", "Cordoned node %s", node.Name)
	}
	return r.updateRunStatus(ctx, run, ctrl.Result{RequeueAfter: time.Second})
}

func (r *MaintenanceRunReconciler) drainNode(ctx context.Context, run *v1alpha1.MaintenanceRun, node *v1alpha1.MaintenanceNodeStatus, deadline time.Time) (ctrl.Result, error) {
	timeout := r.drainTimeout(run)
	if remaining := deadline.Sub(r.now()); remaining < timeout {
		timeout = remaining
	}
	if timeout <= 0 {
		return r.expire(ctx, run)
	}

	node.Message = "draining"
	started := r.now()
	err := r.Drainer.Drain(ctx, node.Name, drainer.Options{
		Force:               run.Spec.Drain.Force,
		GracePeriodSeconds:  run.Spec.Drain.GracePeriodSeconds,
		IgnoreAllDaemonSets: run.Spec.Drain.IgnoreDaemonSets(),
		DeleteEmptyDirData:  run.Spec.Drain.DeleteEmptyDirData,
		DisableEviction:     run.Spec.Drain.DisableEviction,
		Timeout:             timeout,
	})
	metrics.NodeDrainDurationSeconds.Observe(r.now().Sub(started).Seconds())

	if err != nil {
		if ctx.Err() != nil {
			return ctrl.Result{}, err
		}
		if !r.now().Before(deadline) {
			return r.expire(ctx, run)
		}
		if apierrors.IsNotFound(err) {
			node.Phase = v1alpha1.NodePhaseSkipped
			node.Message = "node no longer exists"
			return r.updateRunStatus(ctx, run, ctrl.Result{RequeueAfter: time.Second})
		}
		node.Phase = v1alpha1.NodePhaseFailed
		node.Message = "drain failed: " + err.Error()
		r.markFailed(run, "DrainFailed", fmt.Sprintf("failed to drain node %q: %v", node.Name, err))
		r.eventf(run, corev1.EventTypeWarning, "DrainFailed", "Drain", "Failed to drain node %s: %v", node.Name, err)
		return r.updateRunStatus(ctx, run, ctrl.Result{})
	}

	drainedAt := r.now()
	holdFor := r.holdFor(run)
	node.Phase = v1alpha1.NodePhaseDrained
	node.DrainedAt = timePtr(drainedAt)
	node.HoldUntil = timePtr(drainedAt.Add(holdFor))
	node.Message = fmt.Sprintf("drained; holding until %s", node.HoldUntil.UTC().Format(time.RFC3339))
	metrics.NodesDrainedTotal.Inc()
	r.eventf(run, corev1.EventTypeNormal, "NodeDrained", "Drain", "Drained node %s", node.Name)

	if holdFor > 0 {
		run.Status.Phase = v1alpha1.RunPhaseHolding
	}
	next := node.HoldUntil.Time
	if next.After(deadline) {
		next = deadline
	}
	return r.updateRunStatus(ctx, run, requeueAt(next, r.now()))
}

func (r *MaintenanceRunReconciler) holdNode(ctx context.Context, run *v1alpha1.MaintenanceRun, node *v1alpha1.MaintenanceNodeStatus, now, deadline time.Time) (ctrl.Result, error) {
	holdUntil := now
	if node.HoldUntil != nil {
		holdUntil = node.HoldUntil.Time
	}
	if holdUntil.After(deadline) {
		holdUntil = deadline
	}
	if now.Before(holdUntil) {
		run.Status.Phase = v1alpha1.RunPhaseHolding
		node.Message = fmt.Sprintf("holding until %s", holdUntil.UTC().Format(time.RFC3339))
		return r.updateRunStatus(ctx, run, requeueAt(holdUntil, now))
	}

	if !node.AlreadyCordoned {
		if err := r.Drainer.Uncordon(ctx, node.Name); err != nil {
			if ctx.Err() != nil {
				return ctrl.Result{}, err
			}
			node.Message = "release failed: " + err.Error()
			r.eventf(run, corev1.EventTypeWarning, "UncordonFailed", "Uncordon",
				"Failed to uncordon node %s: %v", node.Name, err)
			if _, updateErr := r.updateRunStatus(ctx, run, ctrl.Result{}); updateErr != nil {
				return ctrl.Result{}, errors.Join(err, updateErr)
			}
			return ctrl.Result{}, err
		}
		node.Message = "node drained and released"
		r.eventf(run, corev1.EventTypeNormal, "NodeReleased", "Uncordon", "Uncordoned node %s", node.Name)
	} else {
		node.Message = "node drained; left cordoned because it was cordoned before the run"
	}

	if err := r.releaseNodeLease(ctx, run, node.Name); err != nil {
		node.Message = "released node but failed to remove maintenance lease: " + err.Error()
		if _, updateErr := r.updateRunStatus(ctx, run, ctrl.Result{}); updateErr != nil {
			return ctrl.Result{}, errors.Join(err, updateErr)
		}
		return ctrl.Result{}, err
	}

	node.Phase = v1alpha1.NodePhaseComplete
	node.ReleasedAt = timePtr(now)
	run.Status.Phase = v1alpha1.RunPhaseDraining
	return r.updateRunStatus(ctx, run, ctrl.Result{RequeueAfter: time.Second})
}

func (r *MaintenanceRunReconciler) expire(ctx context.Context, run *v1alpha1.MaintenanceRun) (ctrl.Result, error) {
	deadline := r.runDeadline(run)
	partial := false
	for i := range run.Status.Nodes {
		node := &run.Status.Nodes[i]
		switch node.Phase {
		case v1alpha1.NodePhasePending:
			node.Phase = v1alpha1.NodePhaseSkipped
			node.Message = "maintenance window expired before this node was processed"
			partial = true
		case v1alpha1.NodePhaseCordoning, v1alpha1.NodePhaseCordoned:
			node.Phase = v1alpha1.NodePhaseFailed
			node.Message = "maintenance window expired before the drain completed"
			partial = true
		case v1alpha1.NodePhaseDrained:
			node.Phase = v1alpha1.NodePhaseComplete
			node.Message = "window expired; node released at the run deadline"
		}
	}
	if partial {
		r.markFailed(run, "DeadlineExceeded", fmt.Sprintf("run deadline %s exceeded", deadline.UTC().Format(time.RFC3339)))
	} else {
		r.markSucceeded(run, "WindowExpired", "No node was left mid-drain; the window closed before the final hold completed")
		r.eventf(run, corev1.EventTypeNormal, "Completed", "Complete", "Maintenance run completed at the window deadline")
	}
	return r.updateRunStatus(ctx, run, ctrl.Result{})
}

// reconcileTerminal retries releases that could not be completed when the run
// finished, for example because the API server was briefly unavailable.
func (r *MaintenanceRunReconciler) reconcileTerminal(ctx context.Context, run *v1alpha1.MaintenanceRun) (ctrl.Result, error) {
	now := r.now()
	changed, err := r.releaseCordonedNodes(ctx, run, now, false)
	if err != nil {
		return ctrl.Result{}, err
	}
	if changed {
		return r.updateRunStatus(ctx, run, ctrl.Result{RequeueAfter: time.Second})
	}
	return ctrl.Result{}, nil
}

// finalize releases any node this run cordoned before allowing the run to be
// deleted. Deletion is an explicit cleanup request, so the onFailure policy is
// not honored here.
func (r *MaintenanceRunReconciler) finalize(ctx context.Context, run *v1alpha1.MaintenanceRun) (ctrl.Result, error) {
	now := r.now()
	changed, err := r.releaseCordonedNodes(ctx, run, now, true)
	if err != nil {
		return ctrl.Result{}, err
	}
	if changed {
		if _, err := r.updateRunStatus(ctx, run, ctrl.Result{}); err != nil {
			return ctrl.Result{}, err
		}
	}
	if controllerutil.ContainsFinalizer(run, v1alpha1.RunFinalizer) {
		controllerutil.RemoveFinalizer(run, v1alpha1.RunFinalizer)
		if err := r.Update(ctx, run); err != nil {
			return ctrl.Result{}, fmt.Errorf("remove finalizer: %w", err)
		}
	}
	return ctrl.Result{}, nil
}

// releaseCordonedNodes uncordons nodes that are still held. When ignorePolicy
// is false and a failed run uses LeaveCordoned, the nodes are intentionally
// left as they are.
func (r *MaintenanceRunReconciler) releaseCordonedNodes(ctx context.Context, run *v1alpha1.MaintenanceRun, now time.Time, ignorePolicy bool) (bool, error) {
	if !ignorePolicy && run.Status.Phase == v1alpha1.RunPhaseFailed && r.failurePolicy(run) == v1alpha1.OnFailureLeaveCordoned {
		return false, nil
	}

	changed := false
	for i := range run.Status.Nodes {
		node := &run.Status.Nodes[i]
		if node.ReleasedAt != nil || node.CordonedAt == nil {
			continue
		}
		if !node.AlreadyCordoned {
			if err := r.Drainer.Uncordon(ctx, node.Name); err != nil && !apierrors.IsNotFound(err) {
				node.Message = "release failed: " + err.Error()
				if _, updateErr := r.updateRunStatus(ctx, run, ctrl.Result{}); updateErr != nil {
					return changed, errors.Join(err, updateErr)
				}
				return changed, fmt.Errorf("uncordon node %q: %w", node.Name, err)
			}
		}
		if err := r.releaseNodeLease(ctx, run, node.Name); err != nil {
			node.Message = "failed to remove maintenance lease: " + err.Error()
			if _, updateErr := r.updateRunStatus(ctx, run, ctrl.Result{}); updateErr != nil {
				return changed, errors.Join(err, updateErr)
			}
			return changed, err
		}
		node.ReleasedAt = timePtr(now)
		changed = true
		if node.Phase == v1alpha1.NodePhaseFailed {
			node.Message = "node released after failure"
		}
	}
	return changed, nil
}

// nodeReader prefers the uncached API reader for node lease operations so a
// stale cache cannot hide another run's annotation.
func (r *MaintenanceRunReconciler) nodeReader() client.Reader {
	if r.APIReader != nil {
		return r.APIReader
	}
	return r.Client
}

func (r *MaintenanceRunReconciler) releaseNodeLease(ctx context.Context, run *v1alpha1.MaintenanceRun, nodeName string) error {
	var node corev1.Node
	if err := r.nodeReader().Get(ctx, client.ObjectKey{Name: nodeName}, &node); err != nil {
		if apierrors.IsNotFound(err) {
			return nil
		}
		return fmt.Errorf("get node %q for lease release: %w", nodeName, err)
	}
	if node.Annotations[v1alpha1.NodeHeldByAnnotation] != string(run.UID) {
		return nil
	}
	delete(node.Annotations, v1alpha1.NodeHeldByAnnotation)
	if err := r.Update(ctx, &node); err != nil {
		return fmt.Errorf("remove maintenance lease from node %q: %w", nodeName, err)
	}
	return nil
}

func (r *MaintenanceRunReconciler) initializeRun(run *v1alpha1.MaintenanceRun, now time.Time) {
	run.Status.StartTime = timePtr(now)
	run.Status.Phase = v1alpha1.RunPhaseDraining
	run.Status.ObservedGeneration = run.Generation
	nodes := uniqueStrings(run.Spec.Nodes)
	run.Status.Nodes = make([]v1alpha1.MaintenanceNodeStatus, len(nodes))
	for i, name := range nodes {
		run.Status.Nodes[i] = v1alpha1.MaintenanceNodeStatus{
			Name:    name,
			Phase:   v1alpha1.NodePhasePending,
			Message: "waiting to be processed",
		}
	}
	if run.Spec.DryRun {
		for i := range run.Status.Nodes {
			run.Status.Nodes[i].Phase = v1alpha1.NodePhaseSkipped
			run.Status.Nodes[i].Message = "dry run: no actions taken"
		}
	}
	setRunCompletedCondition(run, metav1.ConditionFalse, "InProgress", "Maintenance run is in progress")
}

func (r *MaintenanceRunReconciler) markSucceeded(run *v1alpha1.MaintenanceRun, reason, message string) {
	if run.Status.Phase.IsTerminal() {
		return
	}
	now := r.now()
	run.Status.Phase = v1alpha1.RunPhaseSucceeded
	run.Status.CompletionTime = timePtr(now)
	run.Status.ObservedGeneration = run.Generation
	setRunCompletedCondition(run, metav1.ConditionTrue, reason, message)
	r.recordCompletion(run, "succeeded")
}

func (r *MaintenanceRunReconciler) markFailed(run *v1alpha1.MaintenanceRun, reason, message string) {
	if run.Status.Phase.IsTerminal() {
		return
	}
	now := r.now()
	for i := range run.Status.Nodes {
		if run.Status.Nodes[i].Phase == v1alpha1.NodePhasePending {
			run.Status.Nodes[i].Phase = v1alpha1.NodePhaseSkipped
			run.Status.Nodes[i].Message = "run failed before this node was processed"
		}
	}
	run.Status.Phase = v1alpha1.RunPhaseFailed
	run.Status.CompletionTime = timePtr(now)
	run.Status.ObservedGeneration = run.Generation
	setRunCompletedCondition(run, metav1.ConditionFalse, reason, message)
	r.recordCompletion(run, "failed")
	r.eventf(run, corev1.EventTypeWarning, "Failed", "Fail", "%s", message)
}

func (r *MaintenanceRunReconciler) recordCompletion(run *v1alpha1.MaintenanceRun, result string) {
	if run.Status.StartTime == nil || run.Status.CompletionTime == nil {
		return
	}
	metrics.RunsTotal.WithLabelValues(result).Inc()
	metrics.RunDurationSeconds.WithLabelValues(result).Observe(run.Status.CompletionTime.Sub(run.Status.StartTime.Time).Seconds())
}

func (r *MaintenanceRunReconciler) updateRunStatus(ctx context.Context, run *v1alpha1.MaintenanceRun, result ctrl.Result) (ctrl.Result, error) {
	run.Status.ObservedGeneration = run.Generation
	if err := r.Status().Update(ctx, run); err != nil {
		return ctrl.Result{}, fmt.Errorf("update run status: %w", err)
	}
	return result, nil
}

func (r *MaintenanceRunReconciler) now() time.Time {
	if r.Clock != nil {
		return r.Clock.Now().UTC()
	}
	return time.Now().UTC()
}

func (r *MaintenanceRunReconciler) runDeadline(run *v1alpha1.MaintenanceRun) time.Time {
	timeout := defaultRunTimeout
	if run.Spec.Timeout != nil && run.Spec.Timeout.Duration > 0 {
		timeout = run.Spec.Timeout.Duration
	}
	start := r.now()
	if run.Status.StartTime != nil {
		start = run.Status.StartTime.Time
	}
	return start.Add(timeout)
}

func (r *MaintenanceRunReconciler) drainTimeout(run *v1alpha1.MaintenanceRun) time.Duration {
	if run.Spec.Drain.Timeout == nil || run.Spec.Drain.Timeout.Duration <= 0 {
		return defaultDrainTimeout
	}
	return run.Spec.Drain.Timeout.Duration
}

func (r *MaintenanceRunReconciler) holdFor(run *v1alpha1.MaintenanceRun) time.Duration {
	if run.Spec.HoldFor == nil {
		return defaultHoldFor
	}
	if run.Spec.HoldFor.Duration < 0 {
		return 0
	}
	return run.Spec.HoldFor.Duration
}

func (r *MaintenanceRunReconciler) failurePolicy(run *v1alpha1.MaintenanceRun) v1alpha1.OnFailurePolicy {
	if run.Spec.OnFailure == "" {
		return v1alpha1.OnFailureUncordon
	}
	return run.Spec.OnFailure
}

func (r *MaintenanceRunReconciler) eventf(run *v1alpha1.MaintenanceRun, eventType, reason, action, message string, args ...any) {
	if r.Recorder != nil {
		r.Recorder.Eventf(run, nil, eventType, reason, action, message, args...)
	}
}

// SetupWithManager sets up the controller with the Manager.
func (r *MaintenanceRunReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&v1alpha1.MaintenanceRun{}).
		Named("maintenancerun").
		Complete(r)
}

func nextNode(run *v1alpha1.MaintenanceRun) *v1alpha1.MaintenanceNodeStatus {
	for i := range run.Status.Nodes {
		if !run.Status.Nodes[i].Phase.IsTerminal() {
			return &run.Status.Nodes[i]
		}
	}
	return nil
}

func failedNode(run *v1alpha1.MaintenanceRun) *v1alpha1.MaintenanceNodeStatus {
	for i := range run.Status.Nodes {
		if run.Status.Nodes[i].Phase == v1alpha1.NodePhaseFailed {
			return &run.Status.Nodes[i]
		}
	}
	return nil
}

func setRunCompletedCondition(run *v1alpha1.MaintenanceRun, status metav1.ConditionStatus, reason, message string) {
	meta.SetStatusCondition(&run.Status.Conditions, metav1.Condition{
		Type:               "Completed",
		Status:             status,
		Reason:             reason,
		Message:            message,
		ObservedGeneration: run.Generation,
	})
}
