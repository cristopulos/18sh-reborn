package board

import (
	"context"
	"math/rand"
	"slices"
	"sort"
	"testing"
	"time"
)

func allFloated(def *Def) map[string]bool {
	f := map[string]bool{}
	for name := range def.Homes {
		f[name] = true
	}
	return f
}

func moreGaugeAt(tile Tile, edge int) uint8 {
	for slot, st := range stopsOf(tile) {
		if slices.Contains(st.Edges, edge) {
			return testEdgeGauge(tile, slot, edge)
		}
	}
	for _, p := range tile.Paths {
		if p[0] == edge || p[1] == edge {
			return testPathGauge(tile, p[0], p[1])
		}
	}
	return 0
}

func moreHasAny(def *Def, left map[string]int, colors []string, hex *Hex) bool {
	for _, t := range def.Tiles {
		if left[t.ID] > 0 && t.Kind == hex.Tile.Kind && t.Label == hex.Tile.Label &&
			(!t.Port || hex.Port) && slices.Contains(colors, t.Color) {
			return true
		}
	}
	return false
}

func moreBoard(r *rand.Rand, def *Def, company string, colors []string, n int, bonuses bool) *Board {
	b := New()
	left := map[string]int{}
	for _, t := range def.Tiles {
		if t.Count > 0 {
			left[t.ID] = t.Count
		} else {
			left[t.ID] = 99
		}
	}
	tracked := func(coord string) Tile {
		h := def.Hex(coord)
		if h == nil {
			return Tile{}
		}
		if _, ok := b.Tiles[coord]; !ok && h.Tile.Color == "white" {
			return Tile{}
		}
		t := b.tileOn(def, h)
		for e := range 6 {
			if hasExit(t, e) {
				return t
			}
		}
		return Tile{}
	}
	bestFit := func(hex *Hex, mustJoin bool) (Tile, int, int, bool) {
		bestID, bestRot, bestScore := "", 0, -1<<30
		for _, ti := range r.Perm(len(def.Tiles)) {
			tile := def.Tiles[ti]
			if left[tile.ID] <= 0 || tile.Kind != hex.Tile.Kind || tile.Label != hex.Tile.Label ||
				(!tile.Port || hex.Port) == false && tile.Port || !slices.Contains(colors, tile.Color) {
				continue
			}
			if tile.Port && !hex.Port {
				continue
			}
			for _, rot := range r.Perm(6) {
				probe := &Board{Tiles: map[string]Placed{hex.Coord: {tile.ID, rot}}}
				tl := probe.tileOn(def, hex)
				joins, gauge, exits, bad := 0, 0, 0, 0
				for e := range 6 {
					if !hasExit(tl, e) {
						continue
					}
					exits++
					next := def.Hex(def.neighbor(hex.Coord, e))
					if next == nil || def.closed(hex.Coord, e) {
						bad++
						continue
					}
					nt := tracked(next.Coord)
					if nt.Color != "" && hasExit(nt, (e+3)%6) {
						joins++
						if moreGaugeAt(tl, e) == moreGaugeAt(nt, (e+3)%6) {
							gauge++
						}
					}
				}
				if mustJoin && joins == 0 {
					continue
				}
				if !mustJoin && exits == 0 {
					continue
				}
				score := joins*10 + gauge*6 + exits*2 - bad*8
				if score > bestScore {
					bestID, bestRot, bestScore = tile.ID, rot, score
				}
			}
		}
		if bestID == "" {
			return Tile{}, 0, 0, false
		}
		return *def.Tile(bestID), bestRot, bestScore, true
	}
	place := func(hex *Hex, mustJoin bool) bool {
		tile, rot, _, ok := bestFit(hex, mustJoin)
		if !ok {
			return false
		}
		left[tile.ID]--
		b.Tiles[hex.Coord] = Placed{tile.ID, rot}
		return true
	}
	home := def.Hex(def.Homes[company])
	if home != nil && (home.Tile.Color == "white" || home.Tile.Color == "yellow") &&
		tracked(home.Coord).Color == "" && moreHasAny(def, left, colors, home) {
		place(home, false)
	}
	for placed := len(b.Tiles); placed < n; placed++ {
		var near []*Hex
		for i := range def.Hexes {
			h := &def.Hexes[i]
			if _, ok := b.Tiles[h.Coord]; ok || h.Tile.Color != "white" && h.Tile.Color != "yellow" {
				continue
			}
			if !moreHasAny(def, left, colors, h) {
				continue
			}
			ok := false
			for e := range 6 {
				next := def.Hex(def.neighbor(h.Coord, e))
				if next == nil || def.closed(h.Coord, e) {
					continue
				}
				nt := tracked(next.Coord)
				if nt.Color != "" && hasExit(nt, (e+3)%6) {
					ok = true
					break
				}
			}
			if ok {
				near = append(near, h)
			}
		}
		if len(near) == 0 {
			break
		}
		placedOk := false
		for _, k := range r.Perm(len(near)) {
			if place(near[k], true) {
				placedOk = true
				break
			}
		}
		if !placedOk {
			break
		}
	}
	var companies []string
	for name, home := range def.Homes {
		if home != "" {
			companies = append(companies, name)
		}
	}
	sort.Strings(companies)
	for range r.Intn(4) {
		hex := &def.Hexes[r.Intn(len(def.Hexes))]
		tile := b.tileOn(def, hex)
		stops := stopsOf(tile)
		slot := r.Intn(len(stops))
		if stops[slot].Kind != "city" || len(companies) == 0 {
			continue
		}
		_ = b.setToken(def, hex, companies[r.Intn(len(companies))], true, slot, nil)
	}
	if bonuses {
		for i := range def.Hexes {
			if len(def.BonusValues) > 0 && r.Intn(5) == 0 {
				comp := ""
				if r.Intn(2) == 0 && len(companies) > 0 {
					comp = companies[r.Intn(len(companies))]
				}
				_ = b.setBonus(def, &def.Hexes[i], Bonus{Value: def.BonusValues[r.Intn(len(def.BonusValues))], Company: comp}, true)
			}
		}
	}
	return b
}

// TestMoreRoutesMatchBruteForce checks 1830, 1846 and 1849 against the
// independent brute force on 150 random boards each, with all train types and
// bonuses.
func TestMoreRoutesMatchBruteForce(t *testing.T) {
	for _, game := range []string{"1830", "1846", "1849"} {
		def := For(game)
		var fleets [][]string
		var companies []string
		switch game {
		case "1830":
			fleets = [][]string{{"2", "2"}, {"3", "3"}, {"4", "4"}, {"5", "5"}, {"6", "6"}, {"D", "D"}, {"2", "4", "6"}}
			companies = []string{"PRR", "NYC", "CPR", "B&O", "C&O", "ERIE", "NYNH", "B&M"}
		case "1846":
			fleets = [][]string{{"2", "2", "3/5"}, {"4", "3/5"}, {"5", "4/6"}, {"6", "7/8"}, {"4/6", "5"}}
			companies = []string{"PRR", "NYC", "B&O", "C&O", "ERIE", "GT", "IC", "MS", "BIG4"}
		case "1849":
			fleets = [][]string{{"4H", "4H"}, {"6H", "8H"}, {"10H", "12H"}, {"E", "16H"}, {"R6H", "R6H"}, {"16H", "E"}, {"12H", "R6H"}}
			companies = []string{"ATA", "CTL", "IFT", "RCS", "SFA"}
		}
		earned := 0
		positive := map[string]int{}
		helped := 0
		bonusBoards := 0
		for seed := range 150 {
			r := rand.New(rand.NewSource(int64(seed)))
			company := companies[seed%len(companies)]
			fleet := fleets[seed%len(fleets)]
			colors := [][]string{{"yellow", "green"}, {"green", "brown"}, {"yellow", "green", "brown"}}[seed%3]
			b := moreBoard(r, def, company, colors, 10+seed%8, true)
			if len(b.Bonuses) > 0 {
				bonusBoards++
			}
			for _, tr := range fleet {
				if err := b.setTrain(def, company, tr, true); err != nil {
					t.Fatalf("%s seed %d: %v", game, seed, err)
				}
			}
			var powers []string
			if game == "1846" && seed%2 == 0 {
				powers = []string{MailContract}
			}
			if powers != nil {
				helped++
			}
			got := b.BestRoutes(context.Background(), def, company, allFloated(def), powers...)
			if want := bruteForce(b, def, company, powers...); got.Total != want || !got.Proven {
				t.Errorf("%s seed %d %s %v tiles %d: got %d, want %d, proven %v",
					game, seed, company, fleet, len(b.Tiles), got.Total, want, got.Proven)
			}
			checkRoutes(t, b, def, got)
			if got.Total > 0 {
				earned++
			}
			for _, route := range got.Routes {
				if route.Value > 0 {
					positive[route.Train]++
					if route.Mail {
						helped++
					}
				}
			}
		}
		t.Logf("%s: %d/150 boards earned; by train %v; bonuses on %d boards; helped %d", game, earned, positive, bonusBoards, helped)
		if earned < 60 {
			t.Errorf("%s: only %d of 150 boards had a route", game, earned)
		}
		if game != "1830" && bonusBoards < 50 {
			t.Errorf("%s: bonuses appeared on only %d boards", game, bonusBoards)
		}
	}
}

// TestMoreRoutesInTime runs the largest fleets on late-game boards.
func TestMoreRoutesInTime(t *testing.T) {
	tests := map[string]struct {
		colors  []string
		fleets  [][]string
		powers  []string
		company string
	}{
		"1830": {[]string{"yellow", "green", "brown"}, [][]string{{"D", "D"}, {"6", "6"}, {"2", "4", "6"}}, nil, "PRR"},
		"1846": {[]string{"yellow", "green", "brown", "gray"}, [][]string{{"7/8", "7/8"}, {"6", "4/6"}, {"3/5", "3/5", "2"}}, []string{MailContract}, "PRR"},
		"1849": {[]string{"yellow", "green", "brown"}, [][]string{{"E", "16H"}, {"12H", "12H"}, {"R6H", "R6H"}}, nil, "SFA"},
	}
	for game, test := range tests {
		def := For(game)
		for seed := range 3 {
			r := rand.New(rand.NewSource(int64(seed)))
			b := randomBoard(r, def, test.colors, 8)
			for i := range def.Hexes {
				if len(def.BonusValues) > 0 && r.Intn(4) == 0 {
					_ = b.setBonus(def, &def.Hexes[i], Bonus{Value: def.BonusValues[r.Intn(len(def.BonusValues))]}, true)
				}
			}
			for _, fleet := range test.fleets {
				b.Trains[test.company], b.Newest = fleet, fleet[0]
				// set the newest to the highest train in the fleet
				for _, name := range fleet {
					if def.train(name) > def.train(b.Newest) {
						b.Newest = name
					}
				}
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				start := time.Now()
				got := b.BestRoutes(ctx, def, test.company, allFloated(def), test.powers...)
				cancel()
				t.Logf("%s seed %d %v: %d in %v, proven %v", game, seed, fleet, got.Total, time.Since(start), got.Proven)
				if !got.Proven {
					t.Errorf("%s seed %d %v: not proven after %v", game, seed, fleet, time.Since(start))
				}
				if took := time.Since(start); took > 6*time.Second {
					t.Errorf("%s seed %d %v took %v", game, seed, fleet, took)
				}
				checkRoutes(t, b, def, got)
			}
		}
	}
}
