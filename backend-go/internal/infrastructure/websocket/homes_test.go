package websocket

import (
	"testing"

	"18sh-backend/internal/domain/board"
	"18sh-backend/internal/domain/game"
)

// The map finds a company's home by its name in the game, so both must agree.
func TestHomesUseTheNamesOfTheGame(t *testing.T) {
	independents := map[string]bool{"MS": true, "BIG4": true} // 1846 privates with a station
	for _, variant := range []string{"1830", "1846", "1849", "1860", "1862", "1889 Shikkoku", "18USA"} {
		def := board.For(variant)
		if def == nil {
			t.Errorf("%s has no map", variant)
			continue
		}
		for home := range def.Homes {
			if name, ok := game.PrintedCorporation(variant, home); !independents[home] && (!ok || name != home) {
				t.Errorf("%s: the map calls a company %q, the game %q", variant, home, name)
			}
		}
	}
}
