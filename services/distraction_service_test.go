package services

import "testing"

func TestValidateDistractionDuration(t *testing.T) {
	if err := validateDistractionDuration(0); err == nil {
		t.Fatal("zero duration should be invalid")
	}
	if err := validateDistractionDuration(-1); err == nil {
		t.Fatal("negative duration should be invalid")
	}
	if err := validateDistractionDuration(1); err != nil {
		t.Fatalf("1ms should be valid: %v", err)
	}
	if err := validateDistractionDuration(maxDistractionDuration.Milliseconds()); err != nil {
		t.Fatalf("24h should be valid: %v", err)
	}
	if err := validateDistractionDuration(maxDistractionDuration.Milliseconds() + 1); err == nil {
		t.Fatal("duration over 24h should be invalid")
	}
}

func TestNormalizeDistractionDescription(t *testing.T) {
	got, err := normalizeDistractionDescription("  switched to instagram  ")
	if err != nil {
		t.Fatalf("trimmed description should be valid: %v", err)
	}
	if got != "switched to instagram" {
		t.Fatalf("description = %q", got)
	}
	got, err = normalizeDistractionDescription("   ")
	if err != nil {
		t.Fatalf("blank description should be valid: %v", err)
	}
	if got != "" {
		t.Fatalf("blank description = %q", got)
	}
}
