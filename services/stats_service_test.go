package services

import (
	"testing"
	"time"

	"arturgudiev/dashboard/ent"
)

func TestTaskDayCountsUsesFromLocation(t *testing.T) {
	loc := time.FixedZone("UTC+3", 3*60*60)
	from := time.Date(2026, 12, 17, 0, 0, 0, 0, loc)
	to := from.AddDate(0, 0, 2)
	evening := time.Date(2026, 12, 17, 23, 30, 0, 0, loc)
	nextMorning := time.Date(2026, 12, 18, 1, 0, 0, 0, loc)
	tasks := []*ent.Task{
		{DoneDateTime: &evening},
		{DoneDateTime: &nextMorning},
	}

	total, days := taskDayCounts(tasks, from, to)
	if total != 2 {
		t.Fatalf("total = %d, want 2", total)
	}
	if len(days) != 2 || days[0].Date != "2026-12-17" || days[0].Value != 1 {
		t.Fatalf("first day = %+v", days[0])
	}
	if days[1].Date != "2026-12-18" || days[1].Value != 1 {
		t.Fatalf("second day = %+v", days[1])
	}
}

func TestSetOverlapsDaySkipsFutureOpenSet(t *testing.T) {
	loc := time.FixedZone("UTC+3", 3*60*60)
	now := time.Date(2026, 12, 17, 15, 0, 0, 0, loc)
	started := time.Date(2026, 12, 16, 9, 0, 0, 0, loc)
	open := &ent.TaskSet{StartedAt: started}
	today := time.Date(2026, 12, 17, 0, 0, 0, 0, loc)
	tomorrow := today.AddDate(0, 0, 1)
	yesterday := today.AddDate(0, 0, -1)

	if !setOverlapsDay(open, yesterday, now) {
		t.Fatal("open set should count on a past day after it started")
	}
	if !setOverlapsDay(open, today, now) {
		t.Fatal("open set should count today")
	}
	if setOverlapsDay(open, tomorrow, now) {
		t.Fatal("open set should not count on a future day")
	}

	ended := time.Date(2026, 12, 16, 18, 0, 0, 0, loc)
	closed := &ent.TaskSet{StartedAt: started, EndedAt: &ended}
	if setOverlapsDay(closed, today, now) {
		t.Fatal("closed set should not count after it ended")
	}
	if !setOverlapsDay(closed, yesterday, now) {
		t.Fatal("closed set should count on the day it ended")
	}
}
