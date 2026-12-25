package controller

import (
	"context"
	"testing"
	"time"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"k8s.io/client-go/tools/events"
	clocktesting "k8s.io/utils/clock/testing"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	v1alpha1 "github.com/srinivas-kona-devops/quiesce-kubernetes-operator/api/v1alpha1"
	"github.com/srinivas-kona-devops/quiesce-kubernetes-operator/internal/drainer"
)

func testScheme(t *testing.T) *runtime.Scheme {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := clientgoscheme.AddToScheme(scheme); err != nil {
		t.Fatalf("add client-go scheme: %v", err)
	}
	if err := v1alpha1.AddToScheme(scheme); err != nil {
		t.Fatalf("add quiesce scheme: %v", err)
	}
	return scheme
}

func fakeClient(t *testing.T, objs ...client.Object) client.Client {
	t.Helper()
	return fake.NewClientBuilder().
		WithScheme(testScheme(t)).
		WithStatusSubresource(&v1alpha1.MaintenanceWindow{}, &v1alpha1.MaintenanceRun{}).
		WithObjects(objs...).
		Build()
}

func reconcileWindow(t *testing.T, r *MaintenanceWindowReconciler, name string) ctrl.Result {
	t.Helper()
	result, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: name},
	})
	if err != nil {
		t.Fatalf("reconcile window: %v", err)
	}
	return result
}

func reconcileRun(t *testing.T, r *MaintenanceRunReconciler, name string) ctrl.Result {
	t.Helper()
	result, err := r.Reconcile(context.Background(), ctrl.Request{
		NamespacedName: types.NamespacedName{Name: name},
	})
	if err != nil {
		t.Fatalf("reconcile run: %v", err)
	}
	return result
}

type fakeDrainer struct {
	already     map[string]bool
	cordons     []string
	drains      []string
	uncordons   []string
	cordonErr   error
	drainErr    error
	uncordonErr error
}

func (f *fakeDrainer) Cordon(_ context.Context, nodeName string) (bool, error) {
	f.cordons = append(f.cordons, nodeName)
	if f.cordonErr != nil {
		return false, f.cordonErr
	}
	return f.already[nodeName], nil
}

func (f *fakeDrainer) Drain(_ context.Context, nodeName string, _ drainer.Options) error {
	f.drains = append(f.drains, nodeName)
	return f.drainErr
}

func (f *fakeDrainer) Uncordon(_ context.Context, nodeName string) error {
	f.uncordons = append(f.uncordons, nodeName)
	return f.uncordonErr
}

var _ drainer.Drainer = &fakeDrainer{}

func newRunReconciler(t *testing.T, c client.Client, d drainer.Drainer, fakeClock *clocktesting.FakeClock) *MaintenanceRunReconciler {
	t.Helper()
	return &MaintenanceRunReconciler{
		Client:   c,
		Scheme:   testScheme(t),
		Recorder: events.NewFakeRecorder(100),
		Drainer:  d,
		Clock:    fakeClock,
	}
}

func newWindowReconciler(t *testing.T, c client.Client, fakeClock *clocktesting.FakeClock) *MaintenanceWindowReconciler {
	t.Helper()
	return &MaintenanceWindowReconciler{
		Client:   c,
		Scheme:   testScheme(t),
		Recorder: events.NewFakeRecorder(100),
		Clock:    fakeClock,
	}
}

func boolPtr(value bool) *bool { return &value }

func durationPtr(value time.Duration) *metav1.Duration {
	return &metav1.Duration{Duration: value}
}

func node(name string, labels map[string]string) *corev1.Node {
	return &corev1.Node{
		ObjectMeta: metav1.ObjectMeta{Name: name, Labels: labels},
	}
}
