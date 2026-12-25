// Package drainer contains the node operations Quiesce performs. The
// interface is deliberately small so the run controller can be tested without
// a real API server or kubelet.
package drainer

import (
	"context"
	"time"
)

// Options mirrors the safe subset of `kubectl drain` flags.
type Options struct {
	Force               bool
	GracePeriodSeconds  *int64
	IgnoreAllDaemonSets bool
	DeleteEmptyDirData  bool
	DisableEviction     bool
	Timeout             time.Duration
}

// Drainer performs cordon, drain, and uncordon operations.
type Drainer interface {
	// Cordon makes a node unschedulable. It reports whether the node was
	// already unschedulable so callers can avoid undoing an operator's or
	// administrator's decision to keep the node cordoned.
	Cordon(ctx context.Context, nodeName string) (alreadyCordoned bool, err error)

	// Drain evicts pods from an already cordoned node. Implementations must
	// honor PodDisruptionBudgets unless DisableEviction is set.
	Drain(ctx context.Context, nodeName string, opts Options) error

	// Uncordon makes a node schedulable again. It is a no-op when the node is
	// already schedulable.
	Uncordon(ctx context.Context, nodeName string) error
}
