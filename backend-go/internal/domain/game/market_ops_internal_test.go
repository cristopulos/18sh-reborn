package game

import "testing"

// TestOpsSnappingMatchesLegacyHelpers pins the MarketOps snapping helpers used
// by the M&A/merger handlers to the legacy 18USA row functions they replaced,
// and checks the cell-zone adapter exposes the acquisition marker.
func TestOpsSnappingMatchesLegacyHelpers(t *testing.T) {
	ops := Profile18USA().Ops()
	if !ops.Valid() {
		t.Fatal("18USA must resolve to a market")
	}

	for _, value := range []int{-10, 0, 41, 42, 100, 101, 305, 799, 800, 999} {
		wantIdx, wantPrice := SnapDownIndex(value)
		gotIdx, gotPrice := ops.SnapDown(value)
		if gotIdx != wantIdx || gotPrice != wantPrice {
			t.Errorf("SnapDown(%d) = (%d, %d), want (%d, %d)", value, gotIdx, gotPrice, wantIdx, wantPrice)
		}
		wantNearest := NearestMarketIndex(value)
		if got := ops.Nearest(value); got != wantNearest {
			t.Errorf("Nearest(%d) = %d, want %d", value, got, wantNearest)
		}
		if got := ops.Price(wantIdx); got != wantPrice {
			t.Errorf("Price(%d) = %d, want %d", wantIdx, got, wantPrice)
		}
	}

	// The acquisition marker rides on the zone adapter (18USA cols 1-3 are 0a).
	if !ops.Zones(1).Acquisition {
		t.Error("cell 1 must resolve as an acquisition cell")
	}
	if ops.Zones(21).Acquisition {
		t.Error("cell 21 must not resolve as an acquisition cell")
	}
}

// TestGridOpsSnapping documents the grid-side snap helpers: nearest resolves to
// the closest printed value, snap-down to the highest value at or below.
func TestGridOpsSnapping(t *testing.T) {
	ops := Profile1830().Ops()
	if !ops.Valid() {
		t.Fatal("1830 must resolve to a market")
	}

	// 1830 par (100) lives at row 0 col 6; the grid prints 112 in col 7.
	if got := ops.Nearest(105); got != GridPos(0, 6) && got != GridPos(0, 7) {
		t.Errorf("Nearest(105) = %d, want the 100 or 112 cell", got)
	}
	pos, price := ops.SnapDown(105)
	if price != ops.Price(pos) || price > 105 {
		t.Errorf("SnapDown(105) = (%d, %d) — must land on a printed cell <= 105", pos, price)
	}
	// Below every cell clamps to the cheapest printed value.
	if _, cheapest := ops.SnapDown(0); cheapest != 10 {
		t.Errorf("SnapDown(0) should clamp to the cheapest cell, got %d", cheapest)
	}
}
