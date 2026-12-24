package services

import "testing"

func TestParseWorkLineContainerType(t *testing.T) {
	got, err := ParseWorkLineContainerType("task")
	if err != nil || got != "task" {
		t.Fatalf("task = %q, %v", got, err)
	}
	if _, err := ParseWorkLineContainerType("epic"); err == nil {
		t.Fatal("epic should be rejected")
	}
	if _, err := ParseWorkLineContainerType(""); err == nil {
		t.Fatal("empty type should be rejected")
	}
}

func TestParseWorkLineStateKind(t *testing.T) {
	got, err := ParseWorkLineStateKind("thinking")
	if err != nil || got == nil || string(*got) != "thinking" {
		t.Fatalf("thinking = %v, %v", got, err)
	}
	cleared, err := ParseWorkLineStateKind("  ")
	if err != nil || cleared != nil {
		t.Fatalf("blank kind should clear, got %v, %v", cleared, err)
	}
	if _, err := ParseWorkLineStateKind("tired"); err == nil {
		t.Fatal("tired is a work-state kind, not a line kind")
	}
}

func TestStorageKey(t *testing.T) {
	if storageKey("problem", 4) != "problem:4" {
		t.Fatalf("storage key = %q", storageKey("problem", 4))
	}
}
