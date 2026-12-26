package board

import (
	"slices"
	"testing"
)

// withPortAt copies the 1849 map and turns one ordinary hex into a port
// connected to its neighbour on edge 2 of the new port hex (the neighbour's
// opposite edge 5). It lets a test build port-city-port routes that the printed
// map does not offer with one city between two ports.
func withPortAt(t *testing.T, coord string) *Def {
	t.Helper()
	base := For("1849")
	def := *base
	def.Hexes = slices.Clone(base.Hexes)
	found := false
	for i := range def.Hexes {
		if def.Hexes[i].Coord == coord {
			def.Hexes[i].Port = true
			def.Hexes[i].Closed = nil
			def.Hexes[i].Tile = Tile{Color: "blue", Kind: "offboard", Revenue: "20", Edges: []int{2}}
			found = true
		}
	}
	if !found {
		t.Fatalf("1849 map has no hex %s", coord)
	}
	return &def
}

// Test1849Rule1051RouteNeedsTwoNonPortStops checks rules v6 10.5.1: a route
// must include at least two cities, or one city and one town; ports do not
// count. The same rule applies to every train type.
func Test1849Rule1051RouteNeedsTwoNonPortStops(t *testing.T) {
	def := For("1849")

	t.Run("port and city alone is illegal", func(t *testing.T) {
		b := New()
		mustApply(t, b, def, train("RCS", "4H"))
		if got := total(t, b, def, "RCS", map[string]bool{"RCS": true}); got != 0 {
			t.Errorf("Palermo to its port alone: got %d, want 0", got)
		}
	})

	t.Run("port city town is legal", func(t *testing.T) {
		b := New()
		mustApply(t, b, def, lay("B4", "7", 5), lay("D4", "58", 1), train("RCS", "4H"))
		if got := total(t, b, def, "RCS", map[string]bool{"RCS": true}); got != 70 {
			t.Errorf("Palermo, port and Partinico: got %d, want 70", got)
		}
	})

	t.Run("port city port is illegal", func(t *testing.T) {
		// Palermo (C5) sits between port A5 (edge 3) and a port at D6
		// (edge 5): three stops, two of them ports.
		portDef := withPortAt(t, "D6")
		b := New()
		mustApply(t, b, portDef, train("RCS", "4H"))
		if got := total(t, b, portDef, "RCS", map[string]bool{"RCS": true}); got != 0 {
			t.Errorf("port, Palermo and port: got %d, want 0", got)
		}
	})

	t.Run("E train follows the same rule", func(t *testing.T) {
		b := New()
		mustApply(t, b, def, lay("B4", "7", 5), lay("D4", "58", 1), train("RCS", "E"))
		if got := total(t, b, def, "RCS", map[string]bool{"RCS": true}); got != 120 {
			t.Errorf("E with port, Palermo and Partinico: got %d, want 120", got)
		}
		portDef := withPortAt(t, "D6")
		illegal := New()
		mustApply(t, illegal, portDef, train("RCS", "E"))
		if got := total(t, illegal, portDef, "RCS", map[string]bool{"RCS": true}); got != 0 {
			t.Errorf("E with port, Palermo and port: got %d, want 0", got)
		}
	})

	t.Run("R6H follows the same rule", func(t *testing.T) {
		b := New()
		mustApply(t, b, def, lay("B4", "7", 5), lay("D4", "58", 1), train("RCS", "R6H"))
		if got := total(t, b, def, "RCS", map[string]bool{"RCS": true}); got != 70 {
			t.Errorf("R6H with port, Palermo and Partinico: got %d, want 70", got)
		}
		portDef := withPortAt(t, "D6")
		illegal := New()
		mustApply(t, illegal, portDef, train("RCS", "R6H"))
		if got := total(t, illegal, portDef, "RCS", map[string]bool{"RCS": true}); got != 0 {
			t.Errorf("R6H with port, Palermo and port: got %d, want 0", got)
		}
	})
}
