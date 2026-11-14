package testing_test

import (
	stdtesting "testing"

	"18sh-backend/internal/domain/game"
)

// mustParse parses a command string or fails the test.
func mustParse(t *stdtesting.T, s string) *game.Command {
	t.Helper()
	cmd, err := game.ParseCommand(s)
	if err != nil || cmd == nil {
		t.Fatalf("failed to parse %q: %v", s, err)
	}
	return cmd
}
