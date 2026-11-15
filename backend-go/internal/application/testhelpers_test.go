package application_test

// Shared helpers for the application-layer test suite (T25).
//
// These live in ONE file so the scenario tests moved out of the old
// internal/testing package and the pre-existing service-level tests share a
// single definition (no duplicate helper names across files in this package).

import (
	"os"
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"
)

// mustParse parses a command string or fails the test.
func mustParse(t *testing.T, s string) *game.Command {
	t.Helper()
	cmd, err := game.ParseCommand(s)
	if err != nil || cmd == nil {
		t.Fatalf("failed to parse %q: %v", s, err)
	}
	return cmd
}

// setupTestService builds a 1830 service with the ALICE/BOB/CAROL roster.
func setupTestService(t *testing.T) *application.GameService {
	t.Helper()

	// Create temp directory for test data
	tmpDir, err := os.MkdirTemp("", "auction-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	t.Cleanup(func() { os.RemoveAll(tmpDir) })

	repo := persistence.NewRepository(tmpDir)
	service := application.NewGameService("test-auction", "1830", repo)

	// Add some test players
	service.Execute(&game.Command{
		Type: game.CmdAddPlayer,
		Params: map[string]interface{}{
			"name": "ALICE",
			"cash": 500,
		},
	})
	service.Execute(&game.Command{
		Type: game.CmdAddPlayer,
		Params: map[string]interface{}{
			"name": "BOB",
			"cash": 500,
		},
	})
	service.Execute(&game.Command{
		Type: game.CmdAddPlayer,
		Params: map[string]interface{}{
			"name": "CAROL",
			"cash": 500,
		},
	})

	return service
}
