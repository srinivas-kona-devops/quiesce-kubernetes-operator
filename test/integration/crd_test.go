//go:build integration

// Package integration contains API-server tests that exercise the real CRD
// schemas, admission defaults, and CEL validation rules. Run with:
//
//	KUBEBUILDER_ASSETS="$(go tool setup-envtest use 1.34.x -p path)" \
//	  go test -tags=integration ./test/integration/...
package integration

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	admissionregistrationv1 "k8s.io/api/admissionregistration/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	utilyaml "k8s.io/apimachinery/pkg/util/yaml"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"

	v1alpha1 "github.com/srinivas-kona-devops/quiesce-kubernetes-operator/api/v1alpha1"
)

var k8sClient client.Client

func TestMain(m *testing.M) {
	testEnv := &envtest.Environment{
		CRDDirectoryPaths:     []string{filepath.Join("..", "..", "config", "crd", "bases")},
		ErrorIfCRDPathMissing: true,
	}
	cfg, err := testEnv.Start()
	if err != nil {
		fmt.Fprintf(os.Stderr, "start envtest: %v\n", err)
		os.Exit(1)
	}

	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		fmt.Fprintf(os.Stderr, "add client-go scheme: %v\n", err)
		_ = testEnv.Stop()
		os.Exit(1)
	}
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		fmt.Fprintf(os.Stderr, "add quiesce scheme: %v\n", err)
		_ = testEnv.Stop()
		os.Exit(1)
	}
	k8sClient, err = client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		fmt.Fprintf(os.Stderr, "create client: %v\n", err)
		_ = testEnv.Stop()
		os.Exit(1)
	}
	if err := installAdmissionPolicies(); err != nil {
		fmt.Fprintf(os.Stderr, "install admission policies: %v\n", err)
		_ = testEnv.Stop()
		os.Exit(1)
	}

	code := m.Run()
	if err := testEnv.Stop(); err != nil {
		fmt.Fprintf(os.Stderr, "stop envtest: %v\n", err)
	}
	os.Exit(code)
}

func TestMaintenanceWindowDefaults(t *testing.T) {
	ctx := context.Background()
	window := &v1alpha1.MaintenanceWindow{
		ObjectMeta: metav1.ObjectMeta{Name: "defaults"},
		Spec: v1alpha1.MaintenanceWindowSpec{
			Schedule: v1alpha1.ScheduleSpec{
				Cron:     "0 2 * * 0",
				Duration: metav1.Duration{Duration: time.Hour},
			},
			NodeSelector: &metav1.LabelSelector{
				MatchLabels: map[string]string{"pool": "workers"},
			},
			Drain: v1alpha1.DrainSpec{},
		},
	}
	if err := k8sClient.Create(ctx, window); err != nil {
		t.Fatalf("create window: %v", err)
	}
	if window.Spec.Schedule.TimeZone != "UTC" {
		t.Errorf("timeZone = %q, want UTC", window.Spec.Schedule.TimeZone)
	}
	if window.Spec.HoldFor == nil || window.Spec.HoldFor.Duration != 10*time.Minute {
		t.Errorf("holdFor = %v, want 10m", window.Spec.HoldFor)
	}
	if window.Spec.Drain.Timeout == nil || window.Spec.Drain.Timeout.Duration != 10*time.Minute {
		t.Errorf("drain.timeout = %v, want 10m", window.Spec.Drain.Timeout)
	}
	if window.Spec.Drain.IgnoreAllDaemonSets == nil || !*window.Spec.Drain.IgnoreAllDaemonSets {
		t.Error("ignoreAllDaemonSets should default to true")
	}
	if window.Spec.HistoryLimit != 10 {
		t.Errorf("historyLimit = %d, want 10", window.Spec.HistoryLimit)
	}
	if window.Spec.OnFailure != v1alpha1.OnFailureUncordon {
		t.Errorf("onFailure = %q, want Uncordon", window.Spec.OnFailure)
	}
}

func TestMaintenanceWindowValidation(t *testing.T) {
	ctx := context.Background()
	validSchedule := v1alpha1.ScheduleSpec{
		Cron:     "0 2 * * 0",
		Duration: metav1.Duration{Duration: time.Hour},
	}
	cases := []struct {
		name string
		spec v1alpha1.MaintenanceWindowSpec
	}{
		{
			name: "selector and nodes are mutually exclusive",
			spec: v1alpha1.MaintenanceWindowSpec{
				Schedule:     validSchedule,
				NodeSelector: &metav1.LabelSelector{MatchLabels: map[string]string{"pool": "workers"}},
				Nodes:        []string{"worker-1"},
			},
		},
		{
			name: "empty selector rejected",
			spec: v1alpha1.MaintenanceWindowSpec{
				Schedule:     validSchedule,
				NodeSelector: &metav1.LabelSelector{},
			},
		},
		{
			name: "zero duration rejected",
			spec: v1alpha1.MaintenanceWindowSpec{
				Schedule: v1alpha1.ScheduleSpec{
					Cron:     "0 2 * * 0",
					Duration: metav1.Duration{},
				},
				NodeSelector: &metav1.LabelSelector{MatchLabels: map[string]string{"pool": "workers"}},
			},
		},
		{
			name: "negative hold rejected",
			spec: v1alpha1.MaintenanceWindowSpec{
				Schedule:     validSchedule,
				NodeSelector: &metav1.LabelSelector{MatchLabels: map[string]string{"pool": "workers"}},
				HoldFor:      &metav1.Duration{Duration: -time.Minute},
			},
		},
		{
			name: "zero drain timeout rejected",
			spec: v1alpha1.MaintenanceWindowSpec{
				Schedule:     validSchedule,
				NodeSelector: &metav1.LabelSelector{MatchLabels: map[string]string{"pool": "workers"}},
				Drain:        v1alpha1.DrainSpec{Timeout: &metav1.Duration{Duration: 0}},
			},
		},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			window := &v1alpha1.MaintenanceWindow{
				ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("invalid-%d", i)},
				Spec:       tc.spec,
			}
			if err := k8sClient.Create(ctx, window); err == nil {
				t.Fatal("expected admission to reject the object")
			}
		})
	}
}

func TestMaintenanceRunDefaults(t *testing.T) {
	ctx := context.Background()
	run := &v1alpha1.MaintenanceRun{
		ObjectMeta: metav1.ObjectMeta{Name: "defaults"},
		Spec: v1alpha1.MaintenanceRunSpec{
			Nodes: []string{"worker-1"},
			Drain: v1alpha1.DrainSpec{},
		},
	}
	if err := k8sClient.Create(ctx, run); err != nil {
		t.Fatalf("create run: %v", err)
	}
	if run.Spec.HoldFor == nil || run.Spec.HoldFor.Duration != 10*time.Minute {
		t.Errorf("holdFor = %v, want 10m", run.Spec.HoldFor)
	}
	if run.Spec.Timeout == nil || run.Spec.Timeout.Duration != time.Hour {
		t.Errorf("timeout = %v, want 1h", run.Spec.Timeout)
	}
	if run.Spec.Drain.Timeout == nil || run.Spec.Drain.Timeout.Duration != 10*time.Minute {
		t.Errorf("drain.timeout = %v, want 10m", run.Spec.Drain.Timeout)
	}
	if run.Spec.OnFailure != v1alpha1.OnFailureUncordon {
		t.Errorf("onFailure = %q, want Uncordon", run.Spec.OnFailure)
	}
}

func TestMaintenanceRunRequiresNodes(t *testing.T) {
	run := &v1alpha1.MaintenanceRun{
		ObjectMeta: metav1.ObjectMeta{Name: "no-nodes"},
	}
	if err := k8sClient.Create(context.Background(), run); err == nil {
		t.Fatal("expected admission to reject a run without nodes")
	}
}

func TestMaintenanceRunValidation(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name string
		spec v1alpha1.MaintenanceRunSpec
	}{
		{
			name: "zero timeout rejected",
			spec: v1alpha1.MaintenanceRunSpec{
				Nodes:   []string{"worker-1"},
				Timeout: &metav1.Duration{Duration: 0},
			},
		},
		{
			name: "negative hold rejected",
			spec: v1alpha1.MaintenanceRunSpec{
				Nodes:   []string{"worker-1"},
				HoldFor: &metav1.Duration{Duration: -time.Minute},
			},
		},
		{
			name: "zero drain timeout rejected",
			spec: v1alpha1.MaintenanceRunSpec{
				Nodes: []string{"worker-1"},
				Drain: v1alpha1.DrainSpec{Timeout: &metav1.Duration{Duration: 0}},
			},
		},
		{
			name: "unknown failure policy rejected",
			spec: v1alpha1.MaintenanceRunSpec{
				Nodes:     []string{"worker-1"},
				OnFailure: v1alpha1.OnFailurePolicy("Reboot"),
			},
		},
	}
	for i, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run := &v1alpha1.MaintenanceRun{
				ObjectMeta: metav1.ObjectMeta{Name: fmt.Sprintf("invalid-run-%d", i)},
				Spec:       tc.spec,
			}
			if err := k8sClient.Create(ctx, run); err == nil {
				t.Fatal("expected admission to reject the object")
			}
		})
	}
}

// installAdmissionPolicies loads the shipped ValidatingAdmissionPolicy bundle
// into envtest so integration tests exercise the real admission chain.
func installAdmissionPolicies() error {
	data, err := os.ReadFile(filepath.Join("..", "..", "config", "policy", "validatingadmissionpolicy.yaml"))
	if err != nil {
		return err
	}
	dec := utilyaml.NewYAMLOrJSONDecoder(bytes.NewReader(data), 4096)
	var policies []*admissionregistrationv1.ValidatingAdmissionPolicy
	var bindings []*admissionregistrationv1.ValidatingAdmissionPolicyBinding
	for {
		var obj unstructured.Unstructured
		if err := dec.Decode(&obj); err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return err
		}
		if len(obj.Object) == 0 {
			continue
		}
		switch obj.GetKind() {
		case "ValidatingAdmissionPolicy":
			var p admissionregistrationv1.ValidatingAdmissionPolicy
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &p); err != nil {
				return err
			}
			policies = append(policies, &p)
		case "ValidatingAdmissionPolicyBinding":
			var b admissionregistrationv1.ValidatingAdmissionPolicyBinding
			if err := runtime.DefaultUnstructuredConverter.FromUnstructured(obj.Object, &b); err != nil {
				return err
			}
			bindings = append(bindings, &b)
		}
	}
	ctx := context.Background()
	for _, p := range policies {
		if err := k8sClient.Create(ctx, p); err != nil {
			return fmt.Errorf("create policy %q: %w", p.Name, err)
		}
	}
	for _, b := range bindings {
		if err := k8sClient.Create(ctx, b); err != nil {
			return fmt.Errorf("create binding %q: %w", b.Name, err)
		}
	}
	return nil
}
