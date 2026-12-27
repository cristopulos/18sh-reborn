package board

import (
	"strings"
	"testing"
)

// Test1846BoughtIndependentFreesItsHome (6.92): the buyer's token replaces the
// Independent's station, so its spot is free for a token.
func Test1846BoughtIndependentFreesItsHome(t *testing.T) {
	def := For("1846")
	bought := map[string]string{"MS": HomeFree, "BIG4": HomeFree}
	kept := map[string]string{"MS": HomeStation, "BIG4": HomeStation}

	t.Run("Indianapolis yellow 57", func(t *testing.T) {
		b := New()
		b.SyncHomes(kept)
		mustApply(t, b, def, lay("G9", "57", 0))
		if err := b.Apply(def, token("G9", "IC", 0)); err == nil {
			t.Fatal("the Big 4's own station fills the city")
		}
		b.SyncHomes(bought)
		mustApply(t, b, def, token("G9", "IC", 0))
	})
	t.Run("Detroit green 294", func(t *testing.T) {
		b := New()
		b.SyncHomes(kept)
		mustApply(t, b, def, lay("C15", "294", 0), token("C15", "NYC", 0))
		if err := b.Apply(def, token("C15", "GT", 0)); err == nil {
			t.Fatal("NYC and the Michigan Southern fill the city")
		}
		b.SyncHomes(bought)
		mustApply(t, b, def, token("C15", "GT", 0))
	})
	t.Run("Detroit brown 297", func(t *testing.T) {
		b := New()
		b.SyncHomes(bought)
		mustApply(t, b, def, lay("C15", "294", 0), lay("C15", "297", 0),
			token("C15", "NYC", 0), token("C15", "GT", 0), token("C15", "IC", 0))
	})
	t.Run("the takeover itself moves station and train", func(t *testing.T) {
		b := New()
		b.SyncHomes(kept)
		mustApply(t, b, def, lay("C15", "294", 0), token("C15", "NYC", 0), train("MS", "2"))
		b.SyncTakeovers(def, []Takeover{{"MS", "GT"}})
		b.SyncHomes(bought)
		if got := strings.Join(b.Tokens["C15"], " "); got != "NYC GT" {
			t.Errorf("Detroit holds %q, want NYC GT", got)
		}
		if got := strings.Join(b.Trains["GT"], " "); got != "2" {
			t.Errorf("GT trains %q, want 2", got)
		}
		b.SyncTakeovers(def, nil)
		b.SyncHomes(kept)
		if got := strings.Join(b.Tokens["C15"], " "); got != "NYC" {
			t.Errorf("after undo Detroit holds %q, want NYC", got)
		}
	})
}

// Test1846RemovedHomeBlocks (6.62): the home city of a corporation removed at
// setup cannot be run through; one that merely has not started can.
func Test1846RemovedHomeBlocks(t *testing.T) {
	def := For("1846")
	b := New()
	mustApply(t, b, def, lay("E17", "291", 5), lay("F18", "8", 2), token("E17", "NYC", 0), train("NYC", "4"))
	if got := total(t, b, def, "NYC", nil); got != 80 {
		t.Errorf("PRR not launched yet: got %d, want 80", got)
	}
	b.SyncHomes(map[string]string{"PRR": HomeRemoved})
	if got := total(t, b, def, "NYC", nil); got != 50 {
		t.Errorf("PRR removed at setup: got %d, want 50", got)
	}
	if err := b.Apply(def, token("F20", "NYC", 0)); err == nil {
		t.Error("the removed corporation's token still lies on Homewood")
	}
}

// Test1846IndependentStationBlocksAndRuns: until it is bought or closed, an
// Independent Railroad's station blocks others and starts its own route.
func Test1846IndependentStationBlocksAndRuns(t *testing.T) {
	def := For("1846")
	b := New()
	mustApply(t, b, def, lay("G7", "57", 1), lay("G9", "57", 1), lay("G11", "9", 1), lay("G13", "57", 1),
		token("G7", "IC", 0), train("IC", "4"), train("BIG4", "2"))
	b.SyncHomes(map[string]string{"MS": HomeStation, "BIG4": HomeStation})
	if got := total(t, b, def, "IC", nil); got != 40 {
		t.Errorf("IC stops at the Big 4's station: got %d, want 40", got)
	}
	if got := total(t, b, def, "BIG4", nil); got != 40 {
		t.Errorf("the Big 4 runs its own 2-train: got %d, want 40", got)
	}
	b.SyncHomes(map[string]string{"MS": HomeStation, "BIG4": HomeFree})
	if got := total(t, b, def, "IC", nil); got != 60 {
		t.Errorf("the Big 4 has closed: got %d, want 60", got)
	}
}

// Test1846ClosedHomeIsOpen (8.1): others may place a token in the home city of
// a closed corporation.
func Test1846ClosedHomeIsOpen(t *testing.T) {
	def := For("1846")
	b := New()
	if err := b.Apply(def, token("F20", "NYC", 0)); err == nil {
		t.Fatal("PRR's home spot is reserved")
	}
	b.SyncHomes(map[string]string{"PRR": HomeFree})
	mustApply(t, b, def, token("F20", "NYC", 0))
}
