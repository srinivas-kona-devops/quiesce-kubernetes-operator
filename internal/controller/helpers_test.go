package controller

import (
	"regexp"
	"strings"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	v1alpha1 "github.com/srinivas-kona-devops/quiesce-kubernetes-operator/api/v1alpha1"
)

var dnsLabel = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?$`)

func TestRunNameIsDeterministicAndBounded(t *testing.T) {
	scheduled := time.Date(2026, time.January, 4, 2, 0, 0, 0, time.UTC)
	window := &v1alpha1.MaintenanceWindow{
		ObjectMeta: metav1.ObjectMeta{
			Name: strings.Repeat("Weekly-Workers!", 10),
			UID:  types.UID("11111111-2222-3333-4444-555555555555"),
		},
	}

	name := runName(window, scheduled)
	if name != runName(window, scheduled) {
		t.Fatalf("runName is not deterministic: %q vs %q", name, runName(window, scheduled))
	}
	if len(name) > 63 || !dnsLabel.MatchString(name) {
		t.Fatalf("run name %q is not a valid 63-char DNS label", name)
	}

	otherTime := runName(window, scheduled.Add(time.Minute))
	otherUID := runName(&v1alpha1.MaintenanceWindow{
		ObjectMeta: metav1.ObjectMeta{Name: window.Name, UID: "different-uid"},
	}, scheduled)
	if name == otherTime || name == otherUID {
		t.Fatalf("run names collide across occurrences or windows: %q %q %q", name, otherTime, otherUID)
	}
}
