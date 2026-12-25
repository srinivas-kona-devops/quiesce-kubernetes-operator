package v1alpha1

import (
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

// ScheduleSpec describes when a maintenance window opens and how long it may
// run.
type ScheduleSpec struct {
	// Cron is a standard five-field cron expression evaluated in TimeZone,
	// for example "0 2 * * 0" for 02:00 every Sunday. Descriptors such as
	// "@weekly" and "@every 24h" are also accepted.
	//
	// +kubebuilder:validation:MinLength=1
	// +kubebuilder:validation:MaxLength=128
	Cron string `json:"cron"`

	// TimeZone is an IANA time zone name, for example "Europe/Berlin".
	//
	// +optional
	// +kubebuilder:default="UTC"
	// +kubebuilder:validation:MinLength=1
	TimeZone string `json:"timeZone,omitempty"`

	// Duration is the length of the window. The run that a window creates is
	// bounded by the time remaining in the window, so a late start gets a
	// shorter run rather than overrunning the maintenance period.
	//
	// +kubebuilder:validation:XValidation:rule="duration(self) > duration('0s')",message="duration must be greater than zero"
	Duration metav1.Duration `json:"duration"`
}

// MaintenanceWindowSpec defines a recurring, auditable node maintenance
// schedule.
//
// +kubebuilder:validation:XValidation:rule="has(self.nodeSelector) != has(self.nodes)",message="exactly one of nodeSelector or nodes must be set"
// +kubebuilder:validation:XValidation:rule="!has(self.nodeSelector) || self.nodeSelector.matchLabels.size() > 0 || self.nodeSelector.matchExpressions.size() > 0",message="nodeSelector must contain at least one matchLabel or matchExpression; an empty selector would select every node"
// +kubebuilder:validation:XValidation:rule="!has(self.holdFor) || duration(self.holdFor) >= duration('0s')",message="holdFor must not be negative"
// +kubebuilder:validation:XValidation:rule="!has(self.drain) || !has(self.drain.timeout) || duration(self.drain.timeout) > duration('0s')",message="drain.timeout must be greater than zero"
type MaintenanceWindowSpec struct {
	// Suspend pauses new runs without deleting the window. A run that is
	// already executing is allowed to finish.
	//
	// +optional
	// +kubebuilder:default=false
	Suspend bool `json:"suspend,omitempty"`

	// Schedule determines when runs start and how long a run may take.
	Schedule ScheduleSpec `json:"schedule"`

	// NodeSelector selects the nodes to maintain. It is mutually exclusive
	// with Nodes. An empty selector is rejected: selecting every node by
	// accident is never the intended behavior.
	//
	// +optional
	NodeSelector *metav1.LabelSelector `json:"nodeSelector,omitempty"`

	// Nodes explicitly lists the nodes to maintain, in the order they should
	// be drained. It is mutually exclusive with NodeSelector.
	//
	// +optional
	// +kubebuilder:validation:MinItems=1
	Nodes []string `json:"nodes,omitempty"`

	// HoldFor is how long each node stays drained after a successful drain
	// before it is uncordoned. This gives an external maintenance system (for
	// example a node rebooter or image upgrader) time to do its work while the
	// node is safely empty. If the window closes first, the node is released at
	// the window deadline.
	//
	// +optional
	// +kubebuilder:default="10m"
	HoldFor *metav1.Duration `json:"holdFor,omitempty"`

	// Drain configures pod eviction for every node in the window.
	//
	// +optional
	Drain DrainSpec `json:"drain,omitempty"`

	// HistoryLimit is the number of completed runs to retain per window.
	// Older runs are deleted after a new run is created.
	//
	// +optional
	// +kubebuilder:default=10
	// +kubebuilder:validation:Minimum=1
	// +kubebuilder:validation:Maximum=100
	HistoryLimit int32 `json:"historyLimit,omitempty"`

	// DryRun creates runs that resolve and report nodes without cordoning,
	// draining, or uncordoning anything. Use it to validate a schedule before
	// its first real window.
	//
	// +optional
	// +kubebuilder:default=false
	DryRun bool `json:"dryRun,omitempty"`

	// OnFailure controls whether Quiesce uncordons a node that it cordoned
	// when the run fails.
	//
	// +optional
	// +kubebuilder:default="Uncordon"
	OnFailure OnFailurePolicy `json:"onFailure,omitempty"`
}

// MaintenanceWindowStatus reports the observed scheduling state of a window.
type MaintenanceWindowStatus struct {
	// ObservedGeneration is the last generation reconciled by the controller.
	//
	// +optional
	ObservedGeneration int64 `json:"observedGeneration,omitempty"`

	// Phase is a high-level summary of the window.
	//
	// +optional
	Phase MaintenanceWindowPhase `json:"phase,omitempty"`

	// NextRunTime is when the next run is scheduled to start.
	//
	// +optional
	NextRunTime *metav1.Time `json:"nextRunTime,omitempty"`

	// LastRunTime is the scheduled start time of the most recent run.
	//
	// +optional
	LastRunTime *metav1.Time `json:"lastRunTime,omitempty"`

	// ActiveRun is the name of the run currently executing for this window.
	//
	// +optional
	ActiveRun string `json:"activeRun,omitempty"`

	// Conditions represent the latest observations of the window's state.
	//
	// +optional
	// +listType=map
	// +listMapKey=type
	Conditions []metav1.Condition `json:"conditions,omitempty"`
}

// MaintenanceWindow is a recurring, declarative node maintenance schedule.
// It creates MaintenanceRun objects; the runs perform the actual drain and
// hold workflow.
//
// +kubebuilder:object:root=true
// +kubebuilder:subresource:status
// +kubebuilder:resource:scope=Cluster,shortName=mw,categories={quiesce,maintenance}
// +kubebuilder:printcolumn:name="Schedule",type=string,JSONPath=`.spec.schedule.cron`
// +kubebuilder:printcolumn:name="Timezone",type=string,JSONPath=`.spec.schedule.timeZone`
// +kubebuilder:printcolumn:name="Phase",type=string,JSONPath=`.status.phase`
// +kubebuilder:printcolumn:name="Next Run",type=date,JSONPath=`.status.nextRunTime`
// +kubebuilder:printcolumn:name="Active Run",type=string,JSONPath=`.status.activeRun`
// +kubebuilder:printcolumn:name="Age",type=date,JSONPath=`.metadata.creationTimestamp`
type MaintenanceWindow struct {
	metav1.TypeMeta   `json:",inline"`
	metav1.ObjectMeta `json:"metadata,omitempty"`

	Spec   MaintenanceWindowSpec   `json:"spec,omitempty"`
	Status MaintenanceWindowStatus `json:"status,omitempty"`
}

// MaintenanceWindowList contains a list of MaintenanceWindow objects.
//
// +kubebuilder:object:root=true
type MaintenanceWindowList struct {
	metav1.TypeMeta `json:",inline"`
	metav1.ListMeta `json:"metadata,omitempty"`
	Items           []MaintenanceWindow `json:"items"`
}
