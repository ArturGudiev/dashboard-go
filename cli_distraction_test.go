package main

import (
	"testing"
	"time"
)

func TestParseDistractionDuration(t *testing.T) {
	cases := []struct {
		raw  string
		want time.Duration
	}{
		{"5", 5 * time.Minute},
		{"5m", 5 * time.Minute},
		{"90s", 90 * time.Second},
		{"1h", time.Hour},
		{"1h30m", 90 * time.Minute},
		{"1h2m3s", time.Hour + 2*time.Minute + 3*time.Second},
	}
	for _, tc := range cases {
		got, err := parseDistractionDuration(tc.raw)
		if err != nil {
			t.Fatalf("%s: %v", tc.raw, err)
		}
		if got != tc.want {
			t.Fatalf("%s = %s, want %s", tc.raw, got, tc.want)
		}
	}
	if _, err := parseDistractionDuration("0"); err == nil {
		t.Fatal("0 should be invalid")
	}
	if _, err := parseDistractionDuration("later"); err == nil {
		t.Fatal("later should be invalid")
	}
}
