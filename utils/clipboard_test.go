package utils

import (
	"os/exec"
	"runtime"
	"strings"
	"testing"
)

func TestCopyToClipboard(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("clipboard round-trip is checked with pbpaste on macOS")
	}

	previous, err := exec.Command("pbpaste").Output()
	if err != nil {
		t.Fatalf("pbpaste before copy: %v", err)
	}
	t.Cleanup(func() {
		cmd := exec.Command("pbcopy")
		cmd.Stdin = strings.NewReader(string(previous))
		_ = cmd.Run()
	})

	want := "dashboard-xdir-clipboard-test"
	if err := CopyToClipboard(want); err != nil {
		t.Fatalf("CopyToClipboard: %v", err)
	}

	out, err := exec.Command("pbpaste").Output()
	if err != nil {
		t.Fatalf("pbpaste: %v", err)
	}
	got := strings.TrimRight(string(out), "\n")
	if got != want {
		t.Fatalf("clipboard = %q, want %q", got, want)
	}
}
