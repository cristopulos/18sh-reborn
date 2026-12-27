package game

import (
	"os"
	"strings"
	"testing"
)

// The 1860 colors of the backend and of companyColors.ts must match.
func TestCompanyColors1860FrontendSync(t *testing.T) {
	raw, err := os.ReadFile("../../../../frontend/src/lib/companyColors.ts")
	if err != nil {
		t.Skipf("frontend table not present: %v", err)
	}
	_, block, found := strings.Cut(string(raw), "const colors1860")
	if !found {
		t.Fatal("colors1860 not found in companyColors.ts")
	}
	block, _, _ = strings.Cut(block, "\n};")
	if got, want := strings.Count(block, "background:"), len(variantPalettes["1860"]); got != want {
		t.Errorf("companyColors.ts has %d companies, the backend %d", got, want)
	}
	for name, color := range variantPalettes["1860"] {
		entry := "{ background: '" + color.Background + "', text: '" + color.Text + "' }"
		if !strings.Contains(block, "'"+name+"': "+entry) && !strings.Contains(block, " "+name+": "+entry) {
			t.Errorf("companyColors.ts does not give %s the colors %s", name, entry)
		}
	}
	for _, company := range Companies1860 {
		if _, ok := variantPalettes["1860"][company.Ticker]; !ok {
			t.Errorf("%s has no color", company.Ticker)
		}
	}
}
