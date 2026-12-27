package game

import (
	"os"
	"strings"
	"testing"
)

// The 1830 colors of the backend and of companyColors.ts must match, and every
// corporation of the rulebook has its own background.
func TestCompanyColors1830FrontendSync(t *testing.T) {
	raw, err := os.ReadFile("../../../../frontend/src/lib/companyColors.ts")
	if err != nil {
		t.Skipf("frontend table not present: %v", err)
	}
	_, block, found := strings.Cut(string(raw), "const colors1830")
	if !found {
		t.Fatal("colors1830 not found in companyColors.ts")
	}
	block, _, _ = strings.Cut(block, "\n};")
	if got, want := strings.Count(block, "background:"), len(variantPalettes["1830"]); got != want {
		t.Errorf("companyColors.ts has %d companies, the backend %d", got, want)
	}
	for name, color := range variantPalettes["1830"] {
		entry := "{ background: '" + color.Background + "', text: '" + color.Text + "' }"
		if !strings.Contains(block, "'"+name+"': "+entry) && !strings.Contains(block, " "+name+": "+entry) {
			t.Errorf("companyColors.ts does not give %s the colors %s", name, entry)
		}
	}
	if got := strings.Join(variantCompanyOrder["1830"], " "); got != "PRR NYC CPR B&O C&O ERIE NYNH B&M" {
		t.Errorf("1830 corporations: %s", got)
	}
	// B&O and C&O share their blue and differ in the text color.
	seen := map[CompanyColor]string{}
	for _, name := range variantCompanyOrder["1830"] {
		color := variantPalettes["1830"][name]
		if other := seen[color]; other != "" {
			t.Errorf("%s and %s look the same", name, other)
		}
		seen[color] = name
	}
}

// 1830, 1849 and 1889: a token that shows the price already stays, wherever it
// stands; otherwise no cell with that price is nearer.
func TestSnapDownFrom(t *testing.T) {
	for _, layout := range []string{"1830-grid", "1849-grid", "1889-grid"} {
		grid := GridMarketFor(layout)
		if grid == nil {
			t.Fatalf("no market %s", layout)
		}
		for row, cells := range grid.Rows {
			for col, cell := range cells {
				if cell.Value == 0 {
					continue
				}
				from := GridPos(row, col)
				if pos, price := grid.SnapDownFrom(cell.Value, from); pos != from || price != cell.Value {
					t.Errorf("%s: %d at %d moves to %d (%d)", layout, cell.Value, from, pos, price)
				}
				// Two more than the printed price, unless that is printed too.
				_, want := grid.SnapDown(cell.Value + 2)
				if pos, price := grid.SnapDownFrom(cell.Value+2, from); price != want || grid.Price(pos) != want {
					t.Errorf("%s: %d from %d gives %d at %d, want %d", layout, cell.Value+2, from, price, pos, want)
				}
			}
		}
	}
}
