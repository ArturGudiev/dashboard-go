package repositories

import (
	"testing"
	"time"

	"arturgudiev/dashboard/ent"
)

func TestSessionTotalsExcludesPausedTime(t *testing.T) {
	started := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	paused := started.Add(2 * time.Minute)
	record := &ent.StateRecord{
		StartedAt:          started,
		PausedAt:           &paused,
		AccumulatedPauseMs: 30_000,
	}
	now := paused.Add(90 * time.Second)

	accumulated, duration := sessionTotals(record, now)
	if accumulated != 120_000 {
		t.Fatalf("accumulated = %d, want 120000", accumulated)
	}
	if duration != 90_000 {
		t.Fatalf("duration = %d, want 90000", duration)
	}
}
