package controller

import (
	"fmt"
	"time"

	"github.com/robfig/cron/v3"

	v1alpha1 "github.com/srinivas-kona-devops/quiesce-kubernetes-operator/api/v1alpha1"
)

// parseSchedule validates a schedule and returns its cron schedule together
// with the location it is evaluated in.
func parseSchedule(spec v1alpha1.ScheduleSpec) (cron.Schedule, *time.Location, error) {
	timeZone := spec.TimeZone
	if timeZone == "" {
		timeZone = "UTC"
	}
	loc, err := time.LoadLocation(timeZone)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid timeZone %q: %w", timeZone, err)
	}
	schedule, err := cron.ParseStandard(spec.Cron)
	if err != nil {
		return nil, nil, fmt.Errorf("invalid cron expression %q: %w", spec.Cron, err)
	}
	if spec.Duration.Duration <= 0 {
		return nil, nil, fmt.Errorf("schedule duration must be greater than zero")
	}
	return schedule, loc, nil
}

// nextRunAfter returns the first schedule occurrence strictly after t.
func nextRunAfter(spec v1alpha1.ScheduleSpec, t time.Time) (time.Time, error) {
	schedule, loc, err := parseSchedule(spec)
	if err != nil {
		return time.Time{}, err
	}
	return schedule.Next(t.In(loc)).UTC(), nil
}
