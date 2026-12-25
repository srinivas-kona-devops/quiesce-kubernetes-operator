package controller

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"time"

	v1alpha1 "github.com/srinivas-kona-devops/quiesce-kubernetes-operator/api/v1alpha1"
)

// uniqueStrings removes duplicates while preserving first-seen order.
func uniqueStrings(in []string) []string {
	if len(in) < 2 {
		return append([]string(nil), in...)
	}
	seen := make(map[string]struct{}, len(in))
	out := make([]string, 0, len(in))
	for _, value := range in {
		if _, ok := seen[value]; ok {
			continue
		}
		seen[value] = struct{}{}
		out = append(out, value)
	}
	return out
}

// runName returns a deterministic, DNS-label-safe name for the run owned by a
// window at a specific scheduled occurrence. Deterministic names let the API
// server reject duplicate creations during leader-election transitions, without
// relying on label uniqueness.
func runName(window *v1alpha1.MaintenanceWindow, scheduledAt time.Time) string {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%s/%d", window.UID, scheduledAt.Unix())))

	const maxBase = 50 // 50 base + 1 separator + 12 hex = 63 (DNS label limit)
	base := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' {
			return r
		}
		return '-'
	}, strings.ToLower(window.Name))
	base = strings.Trim(base, "-")
	if len(base) > maxBase {
		base = strings.TrimRight(base[:maxBase], "-")
	}
	if base == "" {
		base = "run"
	}
	return fmt.Sprintf("%s-%x", base, sum[:6])
}
