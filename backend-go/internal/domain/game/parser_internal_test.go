package game

import "testing"

// TestParseCommandPlayerCash pins the numeric parsing of the `player` command.
// The strict atoi must accept the plain form and refuse trailing garbage
// instead of silently truncating it (the old fmt.Sscanf("%d") turned
// "600xyz" into 600).
func TestParseCommandPlayerCash(t *testing.T) {
	cases := []struct {
		input string
		cash  int
	}{
		{"player Alice 600", 600},
		{"player Alice -5", -5},
	}

	for _, tc := range cases {
		cmd, err := ParseCommand(tc.input)
		if err != nil {
			t.Fatalf("ParseCommand(%q): unexpected error: %v", tc.input, err)
		}
		if cmd == nil || cmd.Type != CmdAddPlayer {
			t.Fatalf("ParseCommand(%q): expected CmdAddPlayer, got %+v", tc.input, cmd)
		}
		if got := cmd.Params["cash"]; got != tc.cash {
			t.Errorf("ParseCommand(%q): cash = %v, want %d", tc.input, got, tc.cash)
		}
	}
}

// TestMalformedNumbersAreInvalid: a typo is reported, never run as a zero.
func TestMalformedNumbersAreInvalid(t *testing.T) {
	for _, input := range []string{
		"player Alice 600xyz", "player Alice $600", "player Alice 1,000",
		"UP revenue 1OO dividend", "UP loan x", "A buys 1 UP @5O",
		"A buys 1 UP 1OO from UP", "C short 1 UP 100",
	} {
		cmd, _ := ParseCommand(input)
		if cmd == nil || cmd.Type != CmdInvalid {
			t.Errorf("ParseCommand(%q) = %+v, want CmdInvalid", input, cmd)
		}
	}
}

// TestAtoiStrict documents the helper's contract: fully numeric only, 0 on
// any error, signs allowed (they are valid command input, e.g. relative cash
// adjustments), and "@"-prefixed prices are trimmed by the caller rather than
// parsed here.
func TestAtoiStrict(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"600", 600},
		{"+600", 600},
		{"-250", -250},
		{"0", 0},
		{"600xyz", 0},
		{"12.5", 0},
		{"", 0},
		{"@100", 0}, // callers TrimPrefix the "@"
	}

	for _, tc := range cases {
		if got := atoi(tc.in); got != tc.want {
			t.Errorf("atoi(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

// TestParseBuySellStrictNumbers covers the lenient-parsing call sites the
// strict atoi could plausibly break: the count/price detection must still be
// unambiguous for normal input and "@price" suffixes must keep working
// because the parser trims the prefix before calling atoi.
func TestParseBuySellStrictNumbers(t *testing.T) {
	cmd, err := ParseCommand("Alice buys 2 B&O @100")
	if err != nil || cmd == nil || cmd.Type != CmdBuyShares {
		t.Fatalf("expected CmdBuyShares, got %+v (err %v)", cmd, err)
	}
	if cmd.Params["count"] != 2 || cmd.Params["price"] != 100 {
		t.Errorf("count/price = %v/%v, want 2/100", cmd.Params["count"], cmd.Params["price"])
	}

	// Count omitted → default 1, target still resolved.
	cmd, err = ParseCommand("Alice buys B&O")
	if err != nil || cmd == nil || cmd.Type != CmdBuyShares {
		t.Fatalf("expected CmdBuyShares, got %+v (err %v)", cmd, err)
	}
	if cmd.Params["count"] != 1 || cmd.Params["company"] != "B&O" {
		t.Errorf("count/company = %v/%v, want 1/B&O", cmd.Params["count"], cmd.Params["company"])
	}

	// @price on the short form is trimmed before atoi.
	cmd, err = ParseCommand("Alice short 2 B&O @100")
	if err != nil || cmd == nil || cmd.Type != CmdShortShares {
		t.Fatalf("expected CmdShortShares, got %+v (err %v)", cmd, err)
	}
	if cmd.Params["price"] != 100 {
		t.Errorf("short price = %v, want 100", cmd.Params["price"])
	}
}
