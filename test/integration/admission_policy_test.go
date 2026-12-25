//go:build integration

package integration

import (
	"context"
	"fmt"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	v1alpha1 "github.com/srinivas-kona-devops/quiesce-kubernetes-operator/api/v1alpha1"
)

func TestAdmissionPolicyGuardsWindows(t *testing.T) {
	ctx := context.Background()
	valid := func() *v1alpha1.MaintenanceWindow {
		return &v1alpha1.MaintenanceWindow{
			ObjectMeta: metav1.ObjectMeta{Name: "policy-window"},
			Spec: v1alpha1.MaintenanceWindowSpec{
				Schedule: v1alpha1.ScheduleSpec{
					Cron:     "0 2 * * 0",
					Duration: metav1.Duration{Duration: time.Hour},
				},
				NodeSelector: &metav1.LabelSelector{MatchLabels: map[string]string{"pool": "workers"}},
			},
		}
	}

	cases := []struct {
		name      string
		mutate    func(*v1alpha1.MaintenanceWindow)
		wantAllow bool
	}{
		{name: "safe defaults", mutate: func(*v1alpha1.MaintenanceWindow) {}, wantAllow: true},
		{
			name: "overlong window",
			mutate: func(w *v1alpha1.MaintenanceWindow) {
				w.Spec.Schedule.Duration = metav1.Duration{Duration: 48 * time.Hour}
			},
		},
		{
			name: "overlong hold",
			mutate: func(w *v1alpha1.MaintenanceWindow) {
				w.Spec.HoldFor = &metav1.Duration{Duration: 3 * time.Hour}
			},
		},
		{
			name: "eviction bypass forbidden",
			mutate: func(w *v1alpha1.MaintenanceWindow) {
				w.Spec.Drain.DisableEviction = true
			},
		},
		{
			name: "force deletion requires break-glass label",
			mutate: func(w *v1alpha1.MaintenanceWindow) {
				w.Spec.Drain.Force = true
			},
		},
		{
			name: "emptyDir deletion requires break-glass label",
			mutate: func(w *v1alpha1.MaintenanceWindow) {
				w.Spec.Drain.DeleteEmptyDirData = true
			},
		},
		{
			name: "break-glass label permits force and emptyDir",
			mutate: func(w *v1alpha1.MaintenanceWindow) {
				w.Labels = map[string]string{"quiesce.dev/allow-unsafe-drain": "true"}
				w.Spec.Drain.Force = true
				w.Spec.Drain.DeleteEmptyDirData = true
			},
			wantAllow: true,
		},
		{
			name: "too many explicit nodes",
			mutate: func(w *v1alpha1.MaintenanceWindow) {
				w.Spec.NodeSelector = nil
				w.Spec.Nodes = make([]string, 101)
				for i := range w.Spec.Nodes {
					w.Spec.Nodes[i] = fmt.Sprintf("worker-%d", i)
				}
			},
		},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			w := valid()
			w.Name = fmt.Sprintf("policy-window-%d", i)
			tc.mutate(w)
			err := k8sClient.Create(ctx, w)
			if tc.wantAllow {
				if err != nil {
					t.Fatalf("expected create to be allowed, got: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("expected ValidatingAdmissionPolicy to deny the object")
			}
			t.Logf("denied as expected: %v", err)
		})
	}
}

func TestAdmissionPolicyGuardsRuns(t *testing.T) {
	ctx := context.Background()
	valid := func() *v1alpha1.MaintenanceRun {
		return &v1alpha1.MaintenanceRun{
			ObjectMeta: metav1.ObjectMeta{Name: "policy-run"},
			Spec:       v1alpha1.MaintenanceRunSpec{Nodes: []string{"worker-1"}},
		}
	}

	cases := []struct {
		name      string
		mutate    func(*v1alpha1.MaintenanceRun)
		wantAllow bool
	}{
		{name: "safe defaults", mutate: func(*v1alpha1.MaintenanceRun) {}, wantAllow: true},
		{
			name: "overlong run timeout",
			mutate: func(r *v1alpha1.MaintenanceRun) {
				r.Spec.Timeout = &metav1.Duration{Duration: 48 * time.Hour}
			},
		},
		{
			name: "eviction bypass forbidden",
			mutate: func(r *v1alpha1.MaintenanceRun) {
				r.Spec.Drain.DisableEviction = true
			},
		},
		{
			name: "force deletion requires break-glass label",
			mutate: func(r *v1alpha1.MaintenanceRun) {
				r.Spec.Drain.Force = true
			},
		},
		{
			name: "break-glass label permits force",
			mutate: func(r *v1alpha1.MaintenanceRun) {
				r.Labels = map[string]string{"quiesce.dev/allow-unsafe-drain": "true"}
				r.Spec.Drain.Force = true
			},
			wantAllow: true,
		},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := valid()
			r.Name = fmt.Sprintf("policy-run-%d", i)
			tc.mutate(r)
			err := k8sClient.Create(ctx, r)
			if tc.wantAllow {
				if err != nil {
					t.Fatalf("expected create to be allowed, got: %v", err)
				}
				return
			}
			if err == nil {
				t.Fatal("expected ValidatingAdmissionPolicy to deny the object")
			}
		})
	}
}
