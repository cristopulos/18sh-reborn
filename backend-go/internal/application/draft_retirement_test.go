package application_test

import (
	"os"
	"path/filepath"
	"testing"

	"18sh-backend/internal/infrastructure/persistence"
)

// TestLegacyDraftSaveLoads verifies saves written while the private draft
// existed still load: the retired `draft` field is an unknown JSON field and
// the decoder simply ignores it (no migration required).
func TestLegacyDraftSaveLoads(t *testing.T) {
	dir := t.TempDir()
	repo := persistence.NewRepository(dir)

	legacyJSON := `{
		"gameName": "legacy-draft",
		"gameVariant": "1846",
		"round": "SR",
		"draft": {"active": true, "order": ["CAROL", "BOB", "ALICE"], "turnIndex": 1}
	}`
	if err := os.WriteFile(filepath.Join(dir, "legacy-draft.json"), []byte(legacyJSON), 0644); err != nil {
		t.Fatalf("failed to write legacy save: %v", err)
	}

	state, err := repo.Load("legacy-draft")
	if err != nil {
		t.Fatalf("legacy save with a draft field must still load: %v", err)
	}
	if state.GameName != "legacy-draft" || state.GameVariant != "1846" {
		t.Errorf("legacy save fields lost: %+v", state)
	}
}
