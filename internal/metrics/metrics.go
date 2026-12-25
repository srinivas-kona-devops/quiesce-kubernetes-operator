// Package metrics defines the Prometheus metrics exported by Quiesce.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

const namespace = "quiesce"

var (
	// RunsTotal counts completed runs by result.
	RunsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: namespace,
		Name:      "runs_total",
		Help:      "Number of maintenance runs completed, partitioned by result.",
	}, []string{"result"})

	// RunDurationSeconds observes total run duration by result.
	RunDurationSeconds = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: namespace,
		Name:      "run_duration_seconds",
		Help:      "Total duration of maintenance runs in seconds, partitioned by result.",
		Buckets:   []float64{60, 300, 600, 1800, 3600, 7200, 14400},
	}, []string{"result"})

	// NodesDrainedTotal counts successfully drained nodes.
	NodesDrainedTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: namespace,
		Name:      "nodes_drained_total",
		Help:      "Number of nodes successfully drained.",
	})

	// NodeDrainDurationSeconds observes per-node drain duration.
	NodeDrainDurationSeconds = prometheus.NewHistogram(prometheus.HistogramOpts{
		Namespace: namespace,
		Name:      "node_drain_duration_seconds",
		Help:      "Time spent draining a single node in seconds.",
		Buckets:   []float64{5, 15, 30, 60, 120, 300, 600, 1800},
	})

	// WindowNextRunTimestampSeconds is the Unix timestamp of the next scheduled
	// run for each window.
	WindowNextRunTimestampSeconds = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: namespace,
		Name:      "window_next_run_timestamp_seconds",
		Help:      "Unix timestamp of the next scheduled run for a maintenance window.",
	}, []string{"window"})
)

func init() {
	ctrlmetrics.Registry.MustRegister(
		RunsTotal,
		RunDurationSeconds,
		NodesDrainedTotal,
		NodeDrainDurationSeconds,
		WindowNextRunTimestampSeconds,
	)
}
