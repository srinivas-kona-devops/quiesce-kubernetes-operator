package controller

import (
	"fmt"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	v1alpha1 "github.com/srinivas-kona-devops/quiesce-kubernetes-operator/api/v1alpha1"
)

func TestNextRunAfterHonorsTimeZone(t *testing.T) {
	spec := v1alpha1.ScheduleSpec{
		Cron:     "0 9 * * *",
		TimeZone: "America/New_York",
		Duration: metav1.Duration{Duration: time.Hour},
	}
	after := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	next, err := nextRunAfter(spec, after)
	if err != nil {
		t.Fatalf("nextRunAfter: %v", err)
	}
	// 09:00 EST is 14:00 UTC.
	want := time.Date(2026, time.January, 1, 14, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("next = %s, want %s", next, want)
	}
}

func TestNextRunAfterHandlesDST(t *testing.T) {
	spec := v1alpha1.ScheduleSpec{
		Cron:     "0 9 * * *",
		TimeZone: "Europe/Berlin",
		Duration: metav1.Duration{Duration: time.Hour},
	}
	// The day the EU switches to summer time. 09:00 CEST is 07:00 UTC.
	after := time.Date(2026, time.March, 28, 12, 0, 0, 0, time.UTC)
	next, err := nextRunAfter(spec, after)
	if err != nil {
		t.Fatalf("nextRunAfter: %v", err)
	}
	want := time.Date(2026, time.March, 29, 7, 0, 0, 0, time.UTC)
	if !next.Equal(want) {
		t.Fatalf("next = %s, want %s (DST transition)", next, want)
	}
}

func TestNextRunAfterRejectsInvalidSpec(t *testing.T) {
	valid := v1alpha1.ScheduleSpec{
		Cron:     "0 2 * * 0",
		TimeZone: "UTC",
		Duration: metav1.Duration{Duration: time.Hour},
	}
	after := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)

	cases := []struct {
		name string
		spec v1alpha1.ScheduleSpec
	}{
		{
			name: "invalid cron",
			spec: func() v1alpha1.ScheduleSpec {
				s := valid
				s.Cron = "not a cron"
				return s
			}(),
		},
		{
			name: "invalid time zone",
			spec: func() v1alpha1.ScheduleSpec {
				s := valid
				s.TimeZone = "Mars/Olympus_Mons"
				return s
			}(),
		},
		{
			name: "zero duration",
			spec: func() v1alpha1.ScheduleSpec {
				s := valid
				s.Duration = metav1.Duration{}
				return s
			}(),
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, _, err := parseSchedule(tc.spec); err == nil {
				t.Fatal("expected an error")
			}
		})
	}

	if _, err := nextRunAfter(valid, after); err != nil {
		t.Fatalf("valid schedule rejected: %v", err)
	}
}

func TestNextRunAfterSupportsDescriptors(t *testing.T) {
	spec := v1alpha1.ScheduleSpec{
		Cron:     "@weekly",
		TimeZone: "UTC",
		Duration: metav1.Duration{Duration: time.Hour},
	}
	after := time.Date(2026, time.January, 1, 0, 0, 0, 0, time.UTC)
	next, err := nextRunAfter(spec, after)
	if err != nil {
		t.Fatalf("nextRunAfter: %v", err)
	}
	if !next.After(after) {
		t.Fatalf("next %s is not after %s", next, after)
	}
}

// FuzzDailySchedule checks daily UTC schedules against calendar arithmetic.
func FuzzDailySchedule(f *testing.F) {
	f.Add(uint8(0), uint8(0), uint32(0))
	f.Add(uint8(23), uint8(59), uint32(86340))
	f.Fuzz(func(t *testing.T, hour, minute uint8, seconds uint32) {
		h, m := int(hour%24), int(minute%60)
		after := time.Unix(int64(seconds), 0).UTC()
		want := time.Date(after.Year(), after.Month(), after.Day(), h, m, 0, 0, time.UTC)
		if !want.After(after) {
			want = want.AddDate(0, 0, 1)
		}
		got, err := nextRunAfter(v1alpha1.ScheduleSpec{
			Cron:     fmt.Sprintf("%d %d * * *", m, h),
			TimeZone: "UTC",
			Duration: metav1.Duration{Duration: time.Hour},
		}, after)
		if err != nil || !got.Equal(want) {
			t.Fatalf("next occurrence after %v = %v, %v; want %v", after, got, err, want)
		}
	})
}
