package game

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// The 18USA company colors exist in TWO places that must match:
//   - this package's variantPalettes["18USA"] (rules_profile.go), stamped onto
//     companies at float/load and broadcast as color/textColor;
//   - frontend/src/lib/companyColors.ts colors18USA (the display fallback).
//
// They drifted apart once already (table report 2026-11-29: mismatched and
// colliding colors). This test parses the TS table and pins both tables to
// each other, and pins the palette to the OFFICIAL liveries by asserting no
// two distinct official tickers share a background.
func TestCompanyColors18USAFrontendSync(t *testing.T) {
	path := "../../../../frontend/src/lib/companyColors.ts"
	raw, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			t.Skipf("frontend table not present (%s) — skipping sync check", path)
		}
		t.Fatal(err)
	}

	const blockStart = "const colors18USA"
	src := string(raw)
	start := strings.Index(src, blockStart)
	if start < 0 {
		t.Fatal("colors18USA block not found in companyColors.ts")
	}
	end := strings.Index(src[start:], "\n};")
	if end < 0 {
		t.Fatal("colors18USA block not terminated")
	}
	block := src[start : start+end]

	entryRe := regexp.MustCompile(
		`(?:'([^']+)'|"([^"]+)"|([A-Za-z_][A-Za-z0-9_]*)):\s*\{\s*background:\s*'(#[0-9a-fA-F]{6})',\s*text:\s*'(#[0-9a-fA-F]{6})'`)
	frontend := map[string][2]string{}
	for _, m := range entryRe.FindAllStringSubmatch(block, -1) {
		name := m[1]
		if name == "" {
			name = m[2]
		}
		if name == "" {
			name = m[3]
		}
		frontend[name] = [2]string{m[4], m[5]}
	}
	if len(frontend) == 0 {
		t.Fatal("no color entries parsed from the frontend table")
	}

	backend := variantPalettes["18USA"]
	for name, want := range backend {
		got, ok := frontend[name]
		if !ok {
			t.Errorf("frontend colors18USA is missing %q (backend has %s/%s)", name, want.Background, want.Text)
			continue
		}
		if got[0] != want.Background || got[1] != want.Text {
			t.Errorf("%q: frontend %s/%s != backend %s/%s", name, got[0], got[1], want.Background, want.Text)
		}
	}
	for name := range frontend {
		if _, ok := backend[name]; !ok {
			t.Errorf("frontend colors18USA has %q but the backend palette does not", name)
		}
	}

	// Official liveries are all distinct — a shared background is what made
	// the table report "mismatched" colors (UP/SP/MKT/SR were one green).
	backgrounds := map[string]string{}
	for _, ticker := range variantCompanyOrder["18USA"] {
		color, ok := backend[ticker]
		if !ok {
			t.Errorf("official ticker %q has no palette entry", ticker)
			continue
		}
		if prev, dup := backgrounds[color.Background]; dup {
			t.Errorf("official tickers %s and %s share background %s", prev, ticker, color.Background)
		}
		backgrounds[color.Background] = ticker
	}
}

// The live-save migration path re-stamps colors through the alias map; the
// aliases must therefore all resolve to a palette entry.
func TestCompanyColorAliasesResolve(t *testing.T) {
	for variant, aliases := range variantColorAliases {
		palette := variantPalettes[variant]
		if len(palette) == 0 {
			t.Fatalf("variant %q has aliases but no palette", variant)
		}
		for legacy, canonical := range aliases {
			color, ok := palette[canonical]
			if !ok {
				t.Errorf("%s: alias %q → %q, but the palette has no %q", variant, legacy, canonical, canonical)
				continue
			}
			if color.Background == "" {
				t.Errorf("%s: canonical %q has an empty background", variant, canonical)
			}
		}
	}
}
