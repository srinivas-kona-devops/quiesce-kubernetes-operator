package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// OnFailurePolicy controls what happens to a node that was cordoned by Quiesce
// when a run fails.
//
// +kubebuilder:validation:Enum=Uncordon;LeaveCordoned
type OnFailurePolicy string

const (
	// OnFailureUncordon restores the node to its pre-run schedulability when a
	// run fails. This is the safe default: a failed drain should not silently
	// remove capacity from the cluster.
	OnFailureUncordon OnFailurePolicy = "Uncordon"

	// OnFailureLeaveCordoned keeps the node cordoned when a run fails. Use this
	// when a failed maintenance procedure must not receive new workloads.
	OnFailureLeaveCordoned OnFailurePolicy = "LeaveCordoned"
)

// DrainSpec configures how pods are evicted from a node. It mirrors the safe
// subset of `kubectl drain` semantics and is intentionally conservative by
// default.
type DrainSpec struct {
	// GracePeriodSeconds overrides the pod's termination grace period during
	// eviction. When unset, each pod's own terminationGracePeriodSeconds is
	// honored.
	//
	// +optional
	// +kubebuilder:validation:Minimum=0
	GracePeriodSeconds *int64 `json:"gracePeriodSeconds,omitempty"`

	// Timeout bounds a single node drain. A timeout fails the run; the node is
	// released according to onFailure.
	//
	// +optional
	// +kubebuilder:default="10m"
	Timeout *metav1.Duration `json:"timeout,omitempty"`

	// IgnoreAllDaemonSets ignores DaemonSet-managed pods. DaemonSet pods cannot
	// be evicted, so this should normally remain enabled.
	//
	// +optional
	// +kubebuilder:default=true
	IgnoreAllDaemonSets *bool `json:"ignoreAllDaemonSets,omitempty"`

	// Force allows eviction of pods that are not managed by a controller.
	// Disabled by default because deleting a bare pod destroys it permanently.
	//
	// +optional
	// +kubebuilder:default=false
	Force bool `json:"force,omitempty"`

	// DeleteEmptyDirData allows eviction of pods that use emptyDir volumes.
	// Disabled by default because their data is lost.
	//
	// +optional
	// +kubebuilder:default=false
	DeleteEmptyDirData bool `json:"deleteEmptyDirData,omitempty"`

	// DisableEviction deletes pods directly instead of using the Eviction API,
	// bypassing PodDisruptionBudgets. This is strongly discouraged and exists
	// only for clusters whose control plane does not serve the eviction API.
	//
	// +optional
	// +kubebuilder:default=false
	DisableEviction bool `json:"disableEviction,omitempty"`
}

// IgnoreDaemonSets reports whether DaemonSet pods should be ignored.
func (d DrainSpec) IgnoreDaemonSets() bool {
	return d.IgnoreAllDaemonSets == nil || *d.IgnoreAllDaemonSets
}

// MaintenanceWindowPhase is a high-level summary of a window's state.
//
// +kubebuilder:validation:Enum=Idle;Active;Suspended
type MaintenanceWindowPhase string

const (
	WindowPhaseIdle      MaintenanceWindowPhase = "Idle"
	WindowPhaseActive    MaintenanceWindowPhase = "Active"
	WindowPhaseSuspended MaintenanceWindowPhase = "Suspended"
)

// RunPhase describes the lifecycle stage of a MaintenanceRun.
//
// +kubebuilder:validation:Enum=Pending;Draining;Holding;Succeeded;Failed
type RunPhase string

const (
	// RunPhasePending means the run has been accepted but has not begun.
	RunPhasePending RunPhase = "Pending"
	// RunPhaseDraining means the controller is cordoning and draining nodes.
	RunPhaseDraining RunPhase = "Draining"
	// RunPhaseHolding means all processed nodes are drained and at least one
	// node is inside its post-drain hold period.
	RunPhaseHolding RunPhase = "Holding"
	// RunPhaseSucceeded means every node reached a terminal, successful state.
	RunPhaseSucceeded RunPhase = "Succeeded"
	// RunPhaseFailed means the run stopped before completing. See conditions
	// for the cause.
	RunPhaseFailed RunPhase = "Failed"
)

// IsTerminal reports whether the phase is final.
func (p RunPhase) IsTerminal() bool {
	return p == RunPhaseSucceeded || p == RunPhaseFailed
}

// NodePhase describes the lifecycle stage of a single node within a run.
//
// +kubebuilder:validation:Enum=Pending;Cordoning;Cordoned;Drained;Complete;Skipped;Failed
type NodePhase string

const (
	// NodePhasePending means the node has not been cordoned yet.
	NodePhasePending NodePhase = "Pending"
	// NodePhaseCordoning means the controller has recorded its intent to cordon
	// the node and is about to apply it. Persisting this stage before the
	// cordon makes the operation crash-safe: a retry knows the node is not
	// necessarily in its pre-run state.
	NodePhaseCordoning NodePhase = "Cordoning"
	// NodePhaseCordoned means the node is cordoned and awaiting drain.
	NodePhaseCordoned NodePhase = "Cordoned"
	// NodePhaseDrained means all evictable pods are gone and the node is in its
	// post-drain hold period.
	NodePhaseDrained NodePhase = "Drained"
	// NodePhaseComplete means the node was released or deliberately left
	// cordoned, and Quiesce is finished with it.
	NodePhaseComplete NodePhase = "Complete"
	// NodePhaseSkipped means no action was taken (dry run, missing node, or an
	// expired window).
	NodePhaseSkipped NodePhase = "Skipped"
	// NodePhaseFailed means the node could not be drained or released.
	NodePhaseFailed NodePhase = "Failed"
)

// IsTerminal reports whether the node phase is final.
func (p NodePhase) IsTerminal() bool {
	return p == NodePhaseComplete || p == NodePhaseSkipped || p == NodePhaseFailed
}

// MaintenanceNodeStatus is the observed state of one node in a run.
type MaintenanceNodeStatus struct {
	// Name is the node name.
	Name string `json:"name"`

	// Phase is the node's current lifecycle stage.
	Phase NodePhase `json:"phase"`

	// Message provides human-readable detail about the current phase.
	//
	// +optional
	Message string `json:"message,omitempty"`

	// AlreadyCordoned records that the node was already unschedulable before
	// Quiesce touched it. Such nodes are never uncordoned automatically.
	//
	// +optional
	AlreadyCordoned bool `json:"alreadyCordoned,omitempty"`

	// CordonedAt is when Quiesce observed or applied the cordon.
	//
	// +optional
	CordonedAt *metav1.Time `json:"cordonedAt,omitempty"`

	// DrainedAt is when the drain completed.
	//
	// +optional
	DrainedAt *metav1.Time `json:"drainedAt,omitempty"`

	// HoldUntil is when the post-drain hold expires and the node may be
	// released.
	//
	// +optional
	HoldUntil *metav1.Time `json:"holdUntil,omitempty"`

	// ReleasedAt is when the node was uncordoned or deliberately left cordoned.
	//
	// +optional
	ReleasedAt *metav1.Time `json:"releasedAt,omitempty"`
}
