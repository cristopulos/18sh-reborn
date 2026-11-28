package game

import "testing"

// TestEntityVerbAliasesParseCanonical verifies the short entity verbs normalize
// before parsing.
func TestEntityVerbAliasesParseCanonical(t *testing.T) {
	tests := []struct {
		input string
		want  CommandType
	}{
		{"PRR int", CmdInterest},
		{"PRR ln 1", CmdLoan},
		{"PRR rep 1", CmdRepay},
		{"PRR liq 0", CmdLiquidate},
		{"PRR acq B&O 10", CmdAcquire},
		{"PRR rev 200 keep", CmdPayRevenue},
		{"PRR div 100", CmdPayDividends},
		{"PRR dividends 100", CmdPayDividends},
	}
	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			cmd, err := ParseCommand(tt.input)
			if err != nil {
				t.Fatalf("parse %q: %v", tt.input, err)
			}
			if cmd == nil || cmd.Type != tt.want {
				t.Fatalf("%q: want %s, got %+v", tt.input, tt.want, cmd)
			}
		})
	}

	// Canonical spellings are unchanged.
	for _, input := range []string{"PRR interest", "PRR loan 1", "PRR repay 1"} {
		if cmd, _ := ParseCommand(input); cmd == nil {
			t.Errorf("%q must still parse canonically", input)
		}
	}
}
