package board

import (
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestShikokuIsConsistent(t *testing.T) {
	d := For("1889 Shikkoku")
	check := func(name string, tile Tile) {
		for _, e := range tile.Edges {
			if e < 0 || e > 5 || tile.Kind == "" {
				t.Errorf("%s: bad edge %d", name, e)
			}
		}
		if (tile.Kind == "city") != (tile.Slots > 0) {
			t.Errorf("%s: only cities have slots", name)
		}
	}
	for _, tile := range d.Tiles {
		check(tile.ID, tile)
		if tile.Count < 1 || len(tile.Edges)+len(tile.Paths) == 0 {
			t.Errorf("tile %s is incomplete", tile.ID)
		}
	}
	for _, hex := range d.Hexes {
		check(hex.Coord, hex.Tile)
	}
	if len(d.Homes) != 7 {
		t.Errorf("got %d homes, want 7", len(d.Homes))
	}
	for company, coord := range d.Homes {
		if hex := d.Hex(coord); hex == nil || hex.Tile.Kind != "city" {
			t.Errorf("%s home %s is not a city", company, coord)
		}
	}
	for _, variant := range []string{"1830", "1846", "1849"} {
		if For(variant) == nil {
			t.Errorf("%s has no map", variant)
		}
	}
}

func TestApply(t *testing.T) {
	d, b := For("1889 Shikkoku"), New()
	ok := func(e Edit) {
		t.Helper()
		if err := b.Apply(d, e); err != nil {
			t.Errorf("%+v: %v", e, err)
		}
	}
	bad := func(e Edit) {
		t.Helper()
		if b.Apply(d, e) == nil {
			t.Errorf("%+v must be rejected", e)
		}
	}

	bad(Edit{Op: "tile", Hex: "Z9", Tile: "7"})
	bad(Edit{Op: "tile", Hex: "D3", Tile: "7", Rot: 6})
	bad(Edit{Op: "tile", Hex: "D3", Tile: "57"}) // city tile on plain ground
	bad(Edit{Op: "tile", Hex: "J7", Tile: "7"})  // gray
	ok(Edit{Op: "tile", Hex: "D3", Tile: "40"})  // corrections may skip colours

	bad(Edit{Op: "token", Hex: "K8", Company: "IR", On: true}) // AR's home
	bad(Edit{Op: "token", Hex: "D3", Company: "IR", On: true})
	bad(Edit{Op: "token", Hex: "B7", Company: "XX", On: true})
	ok(Edit{Op: "token", Hex: "B7", Company: "IR", On: true})
	bad(Edit{Op: "token", Hex: "B7", Company: "SR", On: true}) // UR home + IR
	ok(Edit{Op: "token", Hex: "B7", Company: "IR"})
	ok(Edit{Op: "token", Hex: "B7", Company: "SR", On: true})

	b.SyncTurns(1, 1, []string{"IR"})
	ok(Edit{Op: "tile", Hex: "D3", Turn: &Turn{Round: 1, OR: 1, Company: "IR", Entered: true}})
	if _, laid := b.Tiles["D3"]; laid || !b.Turns[0].Entered {
		t.Errorf("want no tile and an entered turn, got %+v", b)
	}
}

func TestSyncTurns(t *testing.T) {
	b := New()
	if !b.SyncTurns(1, 1, []string{"IR", "AR"}) || b.SyncTurns(1, 1, []string{"IR", "AR"}) {
		t.Fatal("only the first sync changes anything")
	}
	b.Turns[0].Entered = true
	b.SyncTurns(1, 2, []string{"IR", "AR"})
	if len(b.Turns) != 4 {
		t.Fatalf("got %+v, want both rounds", b.Turns)
	}
	b.SyncTurns(1, 1, []string{"IR", "AR"}) // undo
	if len(b.Turns) != 2 || !b.Turns[0].Entered {
		t.Fatalf("got %+v, want the first round as entered", b.Turns)
	}
}

// TestMapsAreConsistent checks 1830, 1846 and 1849 against the counts and
// layout taken from their sources, and that the hexes, homes and track fit
// together.
func TestMapsAreConsistent(t *testing.T) {
	expected := map[string]struct {
		hexes int
		tiles string
	}{
		"1830": {93, "1:1 2:1 3:2 4:2 7:4 8:8 9:7 14:3 15:2 16:1 18:1 19:1 20:1 23:3 24:3 25:1 26:1 27:1 28:1 29:1 39:1 40:1 41:2 42:2 43:2 44:1 45:2 46:2 47:1 53:2 54:1 55:1 56:1 57:4 58:2 59:2 61:2 62:1 63:3 64:1 65:1 66:1 67:1 68:1 69:1 70:1"},
		"1846": {76, "5:3 6:4 7:0 8:0 9:0 14:4 15:5 16:2 17:1 18:1 19:2 20:2 21:1 22:1 23:4 24:4 25:2 26:1 27:1 28:1 29:1 30:1 31:1 39:1 40:1 41:2 42:2 43:2 44:1 45:2 46:2 47:2 51:2 57:4 70:1 611:4 619:3 290:1 291:1 292:1 293:1 294:2 295:2 296:1 297:2 298:1 299:1 300:1"},
		"1849": {73, "3:4 4:4 7:4 8:10 9:6 58:4 73:4 74:3 77:4 78:10 79:7 644:2 645:2 657:2 658:2 659:2 679:2 23:3 24:3 25:2 26:1 27:1 28:1 29:1 30:1 31:1 624:1 650:1 651:1 653:1 655:2 660:1 661:1 662:1 663:1 664:1 665:1 666:1 667:1 668:1 669:1 670:1 671:1 675:1 677:3 678:3 680:1 681:1 682:1 683:1 684:1 685:1 686:1 687:1 688:1 689:1 690:1 691:1 692:1 693:1 694:1 695:1 699:2 700:1 701:1 702:1 703:1 704:1 705:1 706:1 707:1 708:1 709:1 710:1 711:1 712:1 713:1 714:1 715:1 39:1 40:1 41:1 42:1 646:1 647:1 648:1 649:1 652:1 654:1 656:2 672:1 673:2 674:2 676:1 696:3 697:2 698:2"},
	}
	for name, want := range expected {
		def := For(name)
		if def == nil {
			t.Fatalf("%s has no map", name)
		}
		if len(def.Hexes) != want.hexes {
			t.Errorf("%s: got %d hexes, want %d", name, len(def.Hexes), want.hexes)
		}
		tileCounts := map[string]int{}
		for _, tile := range def.Tiles {
			if _, dup := tileCounts[tile.ID]; dup {
				t.Errorf("%s: duplicate tile %s", name, tile.ID)
			}
			tileCounts[tile.ID] = tile.Count
			if len(tile.Edges)+len(tile.Paths)+len(tile.More) == 0 {
				t.Errorf("%s: tile %s has no track", name, tile.ID)
			}
			checkTile := func(label string, st TileStop) {
				if st.Kind == "" || len(st.Edges) == 0 {
					return
				}
				for _, e := range st.Edges {
					if e < 0 || e > 5 {
						t.Errorf("%s %s: bad edge %d", name, label, e)
					}
				}
				for _, e := range st.Narrow {
					if !slices.Contains(st.Edges, e) {
						t.Errorf("%s %s: narrow edge %d is not in the stop", name, label, e)
					}
				}
				for _, e := range st.Dual {
					if !slices.Contains(st.Edges, e) {
						t.Errorf("%s %s: dual edge %d is not in the stop", name, label, e)
					}
				}
				if st.Kind == "city" && st.Slots < 1 || st.Kind != "city" && st.Slots != 0 {
					t.Errorf("%s %s: bad slots for %s", name, label, st.Kind)
				}
			}
			for _, st := range tile.Stops() {
				checkTile("tile "+tile.ID, st)
			}
			for _, p := range tile.NarrowPaths {
				if !slices.Contains(tile.Paths, p) {
					t.Errorf("%s: narrow path %v is not in tile %s", name, p, tile.ID)
				}
			}
			for _, p := range tile.DualPaths {
				if !slices.Contains(tile.Paths, p) {
					t.Errorf("%s: dual path %v is not in tile %s", name, p, tile.ID)
				}
			}
		}
		wantCounts := map[string]int{}
		for _, item := range strings.Fields(want.tiles) {
			id, count, _ := strings.Cut(item, ":")
			n, _ := strconv.Atoi(count)
			wantCounts[id] = n
		}
		if !maps.Equal(tileCounts, wantCounts) {
			t.Errorf("%s: tile counts %v, want %v", name, tileCounts, wantCounts)
		}
		seen := map[string]bool{}
		for _, hex := range def.Hexes {
			if seen[hex.Coord] {
				t.Errorf("%s: hex %s twice", name, hex.Coord)
			}
			seen[hex.Coord] = true
			for _, st := range hex.Tile.Stops() {
				if st.Kind != "" && len(st.Edges) > 0 && st.Kind != "city" && st.Kind != "town" && st.Kind != "offboard" {
					t.Errorf("%s %s: bad stop kind %q", name, hex.Coord, st.Kind)
				}
			}
			for edge := range 6 {
				next := def.Hex(def.neighbor(hex.Coord, edge))
				if next == nil {
					if hasExit(hex.Tile, edge) {
						t.Errorf("%s %s: track leaves the map at edge %d", name, hex.Coord, edge)
					}
					continue
				}
				if back := def.neighbor(next.Coord, (edge+3)%6); back != hex.Coord {
					t.Errorf("%s %s edge %d leads to %s, back to %s", name, hex.Coord, edge, next.Coord, back)
				}
			}
		}
		for company, coord := range def.Homes {
			if coord == "" {
				continue // AFG chooses its home later
			}
			hex := def.Hex(coord)
			if hex == nil || hex.Tile.Kind != "city" {
				t.Errorf("%s: home %s of %s is not a city", name, coord, company)
				continue
			}
			stop := def.homeStop(company)
			stops := hex.Tile.Stops()
			if stop < 0 || stop >= len(stops) || stops[stop].Kind != "city" {
				t.Errorf("%s: home stop %d of %s is not a city", name, stop, company)
			}
		}
	}
}
