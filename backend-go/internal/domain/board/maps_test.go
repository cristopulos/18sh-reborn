package board

import (
	"context"
	"slices"
	"testing"
)

func mustApply(t *testing.T, b *Board, def *Def, edits ...Edit) {
	t.Helper()
	for _, e := range edits {
		if err := b.Apply(def, e); err != nil {
			t.Fatalf("%+v: %v", e, err)
		}
	}
}

func lay(coord, tile string, rot int) Edit {
	return Edit{Op: "tile", Hex: coord, Tile: tile, Rot: rot}
}

func token(coord, company string, stop int) Edit {
	return Edit{Op: "token", Hex: coord, Company: company, On: true, Stop: stop}
}

func train(company, name string) Edit {
	return Edit{Op: "train", Company: company, Train: name, On: true}
}

// total runs one company's trains and returns its best income.
func total(t *testing.T, b *Board, def *Def, company string, floated map[string]bool, powers ...string) int {
	t.Helper()
	got := b.BestRoutes(context.Background(), def, company, floated, powers...)
	if !got.Proven {
		t.Fatalf("%s: solver did not prove its answer: %+v", company, got)
	}
	return got.Total
}

func Test1830Routes(t *testing.T) {
	def := For("1830")

	// 6.4: the same red area cannot be both the beginning and end of a route.
	// I1 and J2 are both the Gulf.
	t.Run("the Gulf is one red area", func(t *testing.T) {
		b := New()
		mustApply(t, b, def,
			lay("I3", "8", 1),
			lay("H4", "15", 5),
			lay("I5", "8", 0),
			lay("J4", "8", 1),
			token("H4", "PRR", 0),
			train("PRR", "3"),
		)
		if got := total(t, b, def, "PRR", nil); got != 60 {
			t.Errorf("before the first 5-train: got %d, want 60", got)
		}
		b.Newest = "5"
		if got := total(t, b, def, "PRR", nil); got != 90 {
			t.Errorf("after the first 5-train: got %d, want 90", got)
		}
	})

	t.Run("New York has two cities", func(t *testing.T) {
		b := New()
		mustApply(t, b, def,
			lay("H18", "59", 3),
			token("G19", "PRR", 1),
			train("PRR", "2"),
		)
		if got := total(t, b, def, "PRR", nil); got != 80 {
			t.Errorf("New York's second city to Philadelphia: got %d, want 80", got)
		}
	})

	t.Run("New York home runs through the double town", func(t *testing.T) {
		b := New()
		mustApply(t, b, def, lay("F20", "55", 0), train("NYNH", "2"))
		if got := total(t, b, def, "NYNH", map[string]bool{"NYNH": true}); got != 50 {
			t.Errorf("New York to New Haven: got %d, want 50", got)
		}
	})

	t.Run("double town has two separate tracks", func(t *testing.T) {
		b := New()
		mustApply(t, b, def,
			lay("F20", "55", 0),
			lay("F22", "15", 0),
			token("F22", "C&O", 0),
			train("C&O", "2"),
		)
		if got := total(t, b, def, "C&O", nil); got != 40 {
			t.Errorf("second town: got %d, want 40", got)
		}
	})

	t.Run("OO tiles have two cities", func(t *testing.T) {
		// E11's first city ends the run; D10's second city starts another.
		b := New()
		mustApply(t, b, def,
			lay("D10", "59", 5),
			lay("E11", "59", 2),
			token("D10", "C&O", 0),
			train("C&O", "2"),
		)
		if got := total(t, b, def, "C&O", nil); got != 80 {
			t.Errorf("OO first cities: got %d, want 80", got)
		}

		b = New()
		mustApply(t, b, def,
			lay("D10", "59", 5),
			lay("D8", "8", 4),
			lay("E7", "58", 1),
			lay("E5", "59", 4),
			token("D10", "B&O", 1),
			train("B&O", "3"),
		)
		if got := total(t, b, def, "B&O", nil); got != 90 {
			t.Errorf("OO second city to Hamilton: got %d, want 90", got)
		}
	})

	t.Run("closed border stops track", func(t *testing.T) {
		b := New()
		mustApply(t, b, def,
			lay("H4", "57", 1),
			lay("H6", "8", 1),
			lay("G7", "55", 0),
			lay("F8", "8", 0),
			lay("E7", "58", 5),
			token("H4", "B&O", 0),
			train("B&O", "4"),
		)
		if got := total(t, b, def, "B&O", nil); got != 30 {
			t.Errorf("turn at G7: got %d, want 30", got)
		}
	})
}

func Test1846Routes(t *testing.T) {
	def := For("1846")

	// C5 (W) - D6 Chicago - D8 - C9 (PRR station) - C11 - C13 - C15 - C17 (E)
	line := func(t *testing.T, company, trainName string) *Board {
		t.Helper()
		b := New()
		mustApply(t, b, def,
			lay("D6", "298", 0),
			lay("D8", "8", 1),
			lay("C9", "6", 4),
			lay("C11", "9", 1),
			lay("C13", "9", 1),
			lay("C15", "294", 0),
			token("C9", company, 0),
			train(company, trainName),
		)
		return b
	}

	t.Run("3/5 visits five but pays for three", func(t *testing.T) {
		b := line(t, "PRR", "3/5")
		// Paid: C5 20 + C17 40 + C9 20 + east-west 50 + 30 = 160.
		if got := total(t, b, def, "PRR", nil); got != 160 {
			t.Errorf("3/5 east-west: got %d, want 160", got)
		}
	})

	t.Run("4/6 pays for four of five", func(t *testing.T) {
		b := line(t, "PRR", "4/6")
		// Paid: C5 40 + C17 60 + C15 50 + C9 20 + east-west 80 = 250.
		if got := total(t, b, def, "PRR", nil); got != 250 {
			t.Errorf("4/6 east-west: got %d, want 250", got)
		}
	})

	t.Run("5 pays every stop and east-west", func(t *testing.T) {
		b := line(t, "PRR", "5")
		if got := total(t, b, def, "PRR", nil); got != 290 {
			t.Errorf("5 east-west: got %d, want 290", got)
		}
	})

	t.Run("mail contract lengthens the longest run", func(t *testing.T) {
		b := line(t, "PRR", "5")
		// Mail adds 10 for each of the five visited stops.
		if got := total(t, b, def, "PRR", nil, MailContract); got != 340 {
			t.Errorf("5 with Mail Contract: got %d, want 340", got)
		}
	})

	t.Run("Chicago starts as four separate cities", func(t *testing.T) {
		b := New()
		mustApply(t, b, def, lay("D6", "298", 0))
		for i, company := range []string{"PRR", "NYC", "B&O", "C&O"} {
			mustApply(t, b, def, token("D6", company, i))
		}
		if err := b.Apply(def, token("ERIE", "D6", 0)); err == nil {
			t.Error("Chicago city 0 should have one slot")
		}
		mustApply(t, b, def, train("PRR", "2"))
		if got := total(t, b, def, "PRR", nil); got != 60 {
			t.Errorf("Chicago city 0 from Chicago Connections: got %d, want 60", got)
		}
		// Brown Chicago keeps four separate cities with higher revenue.
		mustApply(t, b, def, lay("D6", "299", 0))
		if got := total(t, b, def, "PRR", nil); got != 90 {
			t.Errorf("brown Chicago city 0: got %d, want 90", got)
		}
	})

	t.Run("obsolete trains still make their last run", func(t *testing.T) {
		names := func(b *Board) []string {
			var out []string
			for _, tr := range b.Running(def, "PRR") {
				out = append(out, tr.Name)
			}
			return out
		}
		b := New()
		mustApply(t, b, def, train("PRR", "2"), train("PRR", "5"))
		if got := names(b); !slices.Equal(got, []string{"2", "5"}) {
			t.Errorf("running: %v, want the 2 and the 5", got)
		}
		mustApply(t, b, def, train("PRR", "6"))
		if got := names(b); !slices.Equal(got, []string{"5", "6"}) {
			t.Errorf("running after 6: %v, want the 5 and 6", got)
		}
	})
}

func Test1849Routes(t *testing.T) {
	def := For("1849")

	t.Run("a port needs two other stops", func(t *testing.T) {
		b := New()
		mustApply(t, b, def, train("RCS", "4H"))
		if got := total(t, b, def, "RCS", map[string]bool{"RCS": true}); got != 0 {
			t.Errorf("Palermo to its port alone: got %d, want 0", got)
		}
		mustApply(t, b, def, lay("B4", "7", 5), lay("D4", "58", 1))
		if got := total(t, b, def, "RCS", map[string]bool{"RCS": true}); got != 70 {
			t.Errorf("Palermo, port and Partinico: got %d, want 70", got)
		}
	})

	t.Run("E train doubles its cities and still needs three stops", func(t *testing.T) {
		b := New()
		mustApply(t, b, def, lay("B4", "7", 5), lay("D4", "58", 1), train("RCS", "E"))
		if got := total(t, b, def, "RCS", map[string]bool{"RCS": true}); got != 120 {
			t.Errorf("E at Palermo and Partinico: got %d, want 120", got)
		}
	})

	t.Run("narrow gauge costs double", func(t *testing.T) {
		b := New()
		mustApply(t, b, def, lay("L12", "78", 5), lay("N10", "3", 3), train("ATA", "4H"))
		// M13-L12-M11 is four edge costs of narrow track; adding N10 would be five.
		if got := total(t, b, def, "ATA", map[string]bool{"ATA": true}); got != 30 {
			t.Errorf("4H up to Ragusa: got %d, want 30", got)
		}
	})

	t.Run("gauge changes at a city", func(t *testing.T) {
		b := New()
		mustApply(t, b, def, lay("L12", "78", 5), lay("N10", "3", 3), train("ATA", "6H"))
		// Narrow into Ragusa and normal gauge out of it.
		if got := total(t, b, def, "ATA", map[string]bool{"ATA": true}); got != 40 {
			t.Errorf("6H through Ragusa: got %d, want 40", got)
		}
	})

	t.Run("mixed gauge track is not a link", func(t *testing.T) {
		b := New()
		mustApply(t, b, def, lay("L12", "8", 5), train("ATA", "6H"))
		if got := total(t, b, def, "ATA", map[string]bool{"ATA": true}); got != 0 {
			t.Errorf("narrow to normal track directly: got %d, want 0", got)
		}
	})

	t.Run("E train cannot use narrow gauge", func(t *testing.T) {
		b := New()
		mustApply(t, b, def, lay("L12", "78", 5), lay("N10", "3", 3), train("ATA", "E"))
		if got := total(t, b, def, "ATA", map[string]bool{"ATA": true}); got != 0 {
			t.Errorf("E on narrow track: got %d, want 0", got)
		}
	})

	t.Run("R6H doubles normal gauge", func(t *testing.T) {
		b := New()
		mustApply(t, b, def,
			lay("H8", "645", 0),
			lay("G7", "8", 5),
			lay("H6", "9", 1),
			lay("I5", "7", 4),
			lay("J6", "645", 0),
			train("SFA", "R6H"),
		)
		if got := total(t, b, def, "SFA", map[string]bool{"SFA": true}); got != 0 {
			t.Errorf("R6H four normal edges: got %d, want 0", got)
		}
		b = New()
		mustApply(t, b, def,
			lay("H8", "645", 0),
			lay("G7", "8", 5),
			lay("H6", "9", 1),
			lay("I5", "7", 4),
			lay("J6", "645", 0),
			train("SFA", "4H"),
		)
		if got := total(t, b, def, "SFA", map[string]bool{"SFA": true}); got != 40 {
			t.Errorf("4H on the same four normal edges: got %d, want 40", got)
		}
	})

	t.Run("gray places follow the phase", func(t *testing.T) {
		for _, test := range []struct {
			train string
			want  int
		}{{"4H", 50}, {"8H", 70}, {"12H", 90}} {
			b := New()
			mustApply(t, b, def, lay("G1", "58", 1), train("CTL", test.train))
			if got := total(t, b, def, "CTL", map[string]bool{"CTL": true}); got != test.want {
				t.Errorf("%s: got %d, want %d", test.train, got, test.want)
			}
		}
	})
}
