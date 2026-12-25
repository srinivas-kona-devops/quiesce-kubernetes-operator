package drainer

import (
	"context"
	"fmt"
	"io"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes"
	"k8s.io/kubectl/pkg/drain"
)

// KubectlDrainer implements Drainer using the same eviction logic as
// `kubectl drain`, including PodDisruptionBudget handling and DaemonSet
// filtering.
type KubectlDrainer struct {
	client kubernetes.Interface
}

// NewKubectlDrainer returns a Drainer backed by the supplied clientset.
func NewKubectlDrainer(client kubernetes.Interface) *KubectlDrainer {
	return &KubectlDrainer{client: client}
}

// Cordon implements Drainer.
func (k *KubectlDrainer) Cordon(ctx context.Context, nodeName string) (bool, error) {
	node, err := k.client.CoreV1().Nodes().Get(ctx, nodeName, metav1.GetOptions{})
	if err != nil {
		return false, fmt.Errorf("get node %q: %w", nodeName, err)
	}
	if node.Spec.Unschedulable {
		return true, nil
	}
	if err := drain.RunCordonOrUncordon(k.helper(ctx, Options{}), node, true); err != nil {
		return false, fmt.Errorf("cordon node %q: %w", nodeName, err)
	}
	return false, nil
}

// Drain implements Drainer.
func (k *KubectlDrainer) Drain(ctx context.Context, nodeName string, opts Options) error {
	helper := k.helper(ctx, opts)
	if err := drain.RunNodeDrain(helper, nodeName); err != nil {
		return fmt.Errorf("drain node %q: %w", nodeName, err)
	}
	return nil
}

// Uncordon implements Drainer.
func (k *KubectlDrainer) Uncordon(ctx context.Context, nodeName string) error {
	node, err := k.client.CoreV1().Nodes().Get(ctx, nodeName, metav1.GetOptions{})
	if err != nil {
		return fmt.Errorf("get node %q: %w", nodeName, err)
	}
	if !node.Spec.Unschedulable {
		return nil
	}
	if err := drain.RunCordonOrUncordon(k.helper(ctx, Options{}), node, false); err != nil {
		return fmt.Errorf("uncordon node %q: %w", nodeName, err)
	}
	return nil
}

func (k *KubectlDrainer) helper(ctx context.Context, opts Options) *drain.Helper {
	gracePeriod := -1
	if opts.GracePeriodSeconds != nil {
		gracePeriod = int(*opts.GracePeriodSeconds)
	}
	return &drain.Helper{
		Ctx:                 ctx,
		Client:              k.client,
		Force:               opts.Force,
		GracePeriodSeconds:  gracePeriod,
		IgnoreAllDaemonSets: opts.IgnoreAllDaemonSets,
		Timeout:             opts.Timeout,
		DeleteEmptyDirData:  opts.DeleteEmptyDirData,
		DisableEviction:     opts.DisableEviction,
		Out:                 io.Discard,
		ErrOut:              io.Discard,
	}
}

var _ Drainer = &KubectlDrainer{}
