package board

import "testing"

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
	if For("1846") != nil {
		t.Error("1846 has no map yet")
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
