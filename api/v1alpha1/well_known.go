package v1alpha1

const (
	// RunFinalizer ensures a run can release nodes that are still cordoned when
	// the run is deleted.
	RunFinalizer = "quiesce.dev/maintenance-run"

	// LabelWindowUID identifies runs created by a specific MaintenanceWindow.
	// The UID is used instead of the name because label values are limited to
	// 63 characters while object names may be longer.
	LabelWindowUID = "quiesce.dev/window-uid"

	// LabelScheduledAt records the Unix timestamp of the window occurrence
	// that produced a run. Together with LabelWindowUID it makes run creation
	// idempotent.
	LabelScheduledAt = "quiesce.dev/scheduled-at"

	// NodeHeldByAnnotation marks a node as held by a specific MaintenanceRun.
	// It is a best-effort advisory lease: writers must use resourceVersion
	// conflicts to serialize acquisition, and the annotation prevents two
	// Quiesce runs from draining the same node concurrently.
	NodeHeldByAnnotation = "quiesce.dev/held-by"
)
