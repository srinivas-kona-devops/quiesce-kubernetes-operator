package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// MaintenanceRunSpec defines one bounded maintenance operation over a set of
// nodes. Runs are normally created by a MaintenanceWindow, but can also be
// created directly for a one-off operation.
//
// +kubebuilder:validation:XValidation:rule="!has(self.holdFor) || duration(self.holdFor) >= duration('0s')",message="holdFor must not be negative"
// +kubebuilder:validation:XValidation:rule="!has(self.timeout) || duration(self.timeout) > duration('0s')",message="timeout must be greater than zero"
// +kubebuilder:validation:XValidation:rule="!has(self.drain) || !has(self.drain.timeout) || duration(self.drain.timeout) > duration('0s')",message="drain.timeout must be greater than zero"
type MaintenanceRunSpec struct {
	// WindowName is the MaintenanceWindow that created this run. It is empty
	// for standalone runs.
	//
	// +optional
	WindowName string `json:"windowName,omitempty"`

	// Nodes is the ordered list of node names to maintain. Nodes are processed
	// one at a time, in this order.
	//
	// +kubebuilder:validation:MinItems=1
	Nodes []string `json:"nodes"`

	// Drain configures how pods are evicted from each node.
	//
	// +optional
	Drain DrainSpec `json:"drain,omitempty"`

	// HoldFor is how long each node stays drained before it is released.
	//
	// +optional
	// +kubebuilder:default="10m"
	HoldFor *metav1.Duration `json:"holdFor,omitempty"`

	// Timeout bounds the entire run, including all nodes and holds. When it
	// expires, nodes still waiting are skipped. A node interrupted mid-cordon
	// or mid-drain fails the run with reason DeadlineExceeded and is released
	// according to onFailure. If every processed node had already drained, the
	// run succeeds with reason WindowExpired and releases them at the deadline.
	//
	// +optional
	// +kubebuilder:default="1h"
	Timeout *metav1.Duration `json:"timeout,omitempty"`

	// DryRun resolves nodes and reports the plan without modifying anything.
	//
	// +optional
	// +kubebuilder:default=false
	DryRun bool `json:"dryRun,omitempty"`

	// OnFailure controls whether a node cordoned by this run is uncordoned
	// when the run fails.
	//
	// +optional
	// +kubebuilder:default="Uncordon"
	OnFailure OnFailurePolicy `json:"onFailure,omitempty"`
}

// MaintenanceRunStatus reports execution progress and per-node state.
type MaintenanceRunStatus struct {
	// ObservedGeneration is the last generation reconciled by the controller.
	//
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Phase is the run's current lifecycle stage.
	//
	// +optional
	Phase RunPhase `json:"phase,omitempty"`

	// StartTime is when the controller began executing the run.
	//
	// +optional
	StartTime *metav1.Time `json:"startTime,omitempty"`

	// CompletionTime is when the run reached a terminal phase.
	//
	// +optional
	CompletionTime *metav1.Time `json:"completionTime,omitempty"`

	// Nodes is the per-node execution record, in the order supplied in spec.
	//
	// +optional
	// +listType=map
	// +listMapKey=name
	Nodes []MaintenanceNodeStatus `json:"nodes,omitempty"`

	// Conditions represent the latest observations of the run.
	//
	// +optional
	// +listType=map
	// +listMapKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// MaintenanceRun is a single, bounded maintenance operation. It cordons each
// node, drains it through the Eviction API (honoring PodDisruptionBudgets),
// holds it drained for the configured period, and releases it.
//
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName=mr,categories={quiesce,maintenance}
// +kubebuilder:printcolumn:name="Window",type=string,JSONPath=`.spec.windowName`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Nodes",type=integer,JSONPath=`.spec.nodes`,priority=1
// +kubebuilder:printcolumn:name="Started",type=date,JSONPath=`.status.startTime`
// +kubebuilder:printcolumn:name="Completed",type=date,JSONPath=`.status.completionTime`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type MaintenanceRun struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   MaintenanceRunSpec   `json:"spec,omitempty"`
	Status MaintenanceRunStatus `json:"status,omitempty"`
}

// MaintenanceRunList contains a list of MaintenanceRun objects.
//
// +kubebuilder:object:root=true
type MaintenanceRunList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []MaintenanceRun `json:"items"`
}
