package application_test

import (
	"maps"
	"strings"
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/infrastructure/persistence"
)

// TestNetWorthIsTheFinalScore: the worth shown during the game is what the
// player scores if the game ends at that moment, in every variant by its own
// scoring.
func TestNetWorthIsTheFinalScore(t *testing.T) {
	for _, tc := range []struct {
		variant, commands string
		want              map[string]int
	}{
		// Bob's 200 in shares do not lead: Alice's private counts.
		{"1830", "ALICE buy D&H|PRR par 100 BOB", map[string]int{"ALICE": 600, "BOB": 600}},
		{"1830", "ALICE buy D&H|closeprivates", map[string]int{"ALICE": 530, "BOB": 600}},
		// The 1846 minors score their list price.
		{"1846", "ALICE buy MS 100|BOB buy O&I 10", map[string]int{"ALICE": 560, "BOB": 630}},
		{"1889 Shikkoku", "ALICE buy ER 25", map[string]int{"ALICE": 615, "BOB": 600}},
		// 1849 and 18USA do not score privates.
		{"1849", "ALICE buy SCE", map[string]int{"ALICE": 580, "BOB": 600}},
		{"18USA", "ALICE buy P1", map[string]int{"ALICE": 570, "BOB": 600}},
		{"1862", "LH par 58 BOB unchartered|LH trainless", map[string]int{"ALICE": 600, "BOB": 600 - 174 + 3*29}},
	} {
		svc := application.NewGameService("worth", tc.variant, persistence.NewRepository(t.TempDir()))
		commands := "player ALICE 600|player BOB 600|player CY 600|" + tc.commands
		for _, line := range strings.Split(commands, "|") {
			if res := svc.Execute(mustParse(t, line)); !res.Success {
				t.Fatalf("%s: %q: %s", tc.variant, line, res.Message)
			}
		}
		shown := maps.Clone(svc.GetState().NetWorth)
		for name, want := range tc.want {
			if shown[name] != want {
				t.Errorf("%s: %s is worth %d, want %d", tc.variant, name, shown[name], want)
			}
		}
		loaded, err := application.LoadGame("worth", persistenceOf(t, svc))
		if err != nil || !maps.Equal(loaded.GetState().NetWorth, shown) {
			t.Errorf("%s: worth after loading %v (%v), want %v", tc.variant, loaded.GetState().NetWorth, err, shown)
		}
		svc.Execute(mustParse(t, "end_game"))
		if final := svc.GetState().FinalScores; !maps.Equal(final, shown) || !maps.Equal(svc.GetState().NetWorth, final) {
			t.Errorf("%s: shown %v before the end, final score %v", tc.variant, shown, final)
		}
	}
}

// persistenceOf saves a game as a file written before the worth was stored.
func persistenceOf(t *testing.T, svc *application.GameService) *persistence.Repository {
	t.Helper()
	repo := persistence.NewRepository(t.TempDir())
	old := svc.GetState().Clone()
	old.NetWorth = nil
	if err := repo.Save(old); err != nil {
		t.Fatal(err)
	}
	return repo
}
