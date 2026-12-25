package tui

import (
	"strings"
	"testing"
)

func TestQRText(t *testing.T) {
	lines := strings.Split(strings.TrimSpace(qrText([]string{"110", "101", "000"})), "\n")
	if len(lines) != 4 {
		t.Fatalf("got %d lines, want 4", len(lines))
	}
	// Two border rows, then rows 1 and 2 folded together.
	if want := "[#000000:#ffffff]  █▀▄  [-:-]"; lines[1] != want {
		t.Errorf("got %q, want %q", lines[1], want)
	}
}
