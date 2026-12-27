package application_test

import (
	"strings"
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// buyMessage executes a buy and returns the result message.
func buyMessage(t *testing.T, cmd string, tc *testutil.Context) string {
	t.Helper()
	res := buyResult(t, cmd, tc)
	return res.Message
}

// buyResult executes a buy and returns the full result.
func buyResult(t *testing.T, cmd string, tc *testutil.Context) *game.Result {
	t.Helper()
	res := tc.Service().Execute(mustParse(t, cmd))
	if !res.Success {
		t.Fatalf("%q failed: %s", cmd, res.Message)
	}
	return res
}

// hasEffect reports whether any footnote line contains sub.
func hasEffect(result *game.Result, sub string) bool {
	for _, effect := range result.Effects {
		if strings.Contains(effect, sub) {
			return true
		}
	}
	return false
}

// TestBuyFeedbackChannelWording pins the source wording in the main message and
// the capitalization/escrow detail in the footnote effects for the three share
// channels.
func TestBuyFeedbackChannelWording(t *testing.T) {
	t.Run("treasury/18USA", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 18USA")
		tc.Execute("banksize 50000")
		tc.Execute("player Bob 5000")
		tc.Execute("KCS par 100")

		res := buyResult(t, "Bob b 2 KCS 100 from KCS", tc)
		want := "BOB buys 2 KCS from the KCS treasury @ $100"
		if res.Message != want {
			t.Errorf("18USA treasury feedback:\n want %q\n  got %q", want, res.Message)
		}
		if !hasEffect(res, "KCS capitalized $200") {
			t.Errorf("treasury feedback must footnote the capitalization, got %v", res.Effects)
		}
		if strings.Contains(res.Message, "IPO") || strings.Contains(res.Message, "bank pool") {
			t.Errorf("18USA issued stock is company-owned, got %q", res.Message)
		}
	})

	t.Run("treasury/1846", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1846")
		tc.Execute("player Alice 1000")
		tc.Execute("PRR par 60")

		// 1846 launches only on the two-share president certificate.
		res := buyResult(t, "Alice buys 2 PRR @75 from PRR", tc)
		want := "ALICE buys 2 PRR from the PRR treasury @ $75"
		if res.Message != want {
			t.Errorf("treasury feedback:\n want %q\n  got %q", want, res.Message)
		}
		if !hasEffect(res, "PRR capitalized $150") {
			t.Errorf("treasury feedback must footnote the capitalization, got %v", res.Effects)
		}
	})

	t.Run("escrow/1830", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1830")
		tc.Execute("player Alice 3000")
		tc.Execute("PRR par 90")

		res := buyResult(t, "Alice buys 2 PRR @90 from PRR", tc)
		want := "ALICE buys 2 PRR from the IPO @ $90"
		if res.Message != want {
			t.Errorf("escrow feedback:\n want %q\n  got %q", want, res.Message)
		}
		if !hasEffect(res, "PRR escrow +$180 (released at float)") {
			t.Errorf("escrow feedback must footnote the escrow credit, got %v", res.Effects)
		}
	})
}

// TestBuyFeedbackAvailabilityAndHints verifies the channel-aware source errors
// and the not-floated buy hint.
func TestBuyFeedbackAvailabilityAndHints(t *testing.T) {
	t.Run("treasury/18USA", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 18USA")
		tc.Execute("player Bob 5000")
		tc.Execute("KCS par 100")

		res := tc.Service().Execute(mustParse(t, "Bob b 99 KCS from KCS"))
		if res.Success || !strings.Contains(res.Message, "Only 10 KCS shares available in the KCS treasury") {
			t.Errorf("treasury availability: got %q", res.Message)
		}

		res = tc.Service().Execute(mustParse(t, "Bob b 1 KCS from WRONG"))
		if res.Success || !strings.Contains(res.Message, "Can only buy KCS shares from the bank or the KCS treasury") {
			t.Errorf("treasury source guard: got %q", res.Message)
		}

		res = tc.Service().Execute(mustParse(t, "Bob b 1 KCS"))
		if res.Success || !strings.Contains(res.Message, "treasury buys use: BOB buys <n> KCS @<price> from KCS") {
			t.Errorf("treasury not-floated hint: got %q", res.Message)
		}
	})

	t.Run("treasury/1846", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1846")
		tc.Execute("player Alice 1000")
		tc.Execute("PRR par 60")

		res := tc.Service().Execute(mustParse(t, "Alice buys 99 PRR from PRR"))
		if res.Success || !strings.Contains(res.Message, "Only 10 PRR shares available in the PRR treasury") {
			t.Errorf("treasury availability: got %q", res.Message)
		}

		res = tc.Service().Execute(mustParse(t, "Alice buys 1 PRR from NOPE"))
		if res.Success || !strings.Contains(res.Message, "Can only buy PRR shares from the bank or the PRR treasury") {
			t.Errorf("treasury source guard: got %q", res.Message)
		}

		res = tc.Service().Execute(mustParse(t, "Alice buys 1 PRR"))
		if res.Success || !strings.Contains(res.Message, "treasury buys use: ALICE buys <n> PRR @<price> from PRR") {
			t.Errorf("treasury not-floated hint: got %q", res.Message)
		}
	})

	t.Run("escrow", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1830")
		tc.Execute("player Alice 3000")
		tc.Execute("PRR par 90")

		res := tc.Service().Execute(mustParse(t, "Alice buys 99 PRR from PRR"))
		if res.Success || !strings.Contains(res.Message, "Only 10 IPO PRR shares available") {
			t.Errorf("escrow availability: got %q", res.Message)
		}

		res = tc.Service().Execute(mustParse(t, "Alice buys 1 PRR from NOPE"))
		if res.Success || !strings.Contains(res.Message, "Can only buy PRR shares from the bank or the IPO") {
			t.Errorf("escrow source guard: got %q", res.Message)
		}

		res = tc.Service().Execute(mustParse(t, "Alice buys 1 PRR"))
		if res.Success || !strings.Contains(res.Message, "IPO buys use: ALICE buys <n> PRR @<price> from PRR") {
			t.Errorf("escrow not-floated hint: got %q", res.Message)
		}
	})
}

// Test18USAFloatFootnoteReportsPostCreditTreasury pins the causal ordering of
// the float footnote: the purchase that reaches the president certificate is
// credited to the treasury before the float effect is composed, so the float
// reports the real treasury instead of $0 and the capitalization footnote
// carries the same amount.
func Test18USAFloatFootnoteReportsPostCreditTreasury(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 50000")
	tc.Execute("player Carol 5000")
	tc.Execute("NYC par 90")

	res := buyResult(t, "Carol b 2 NYC 90 from NYC", tc)
	if !tc.State().Companies["NYC"].Floated {
		t.Fatal("the 2-share president certificate must float NYC")
	}
	var floatLine string
	for _, effect := range res.Effects {
		if strings.Contains(effect, "NYC floats") {
			floatLine = effect
		}
	}
	if floatLine == "" {
		t.Fatalf("float footnote missing, got %v", res.Effects)
	}
	if !strings.Contains(floatLine, "treasury $180") {
		t.Errorf("float footnote must report the post-credit treasury: %q", floatLine)
	}
	if !hasEffect(res, "NYC capitalized $180") {
		t.Errorf("capitalization footnote missing, got %v", res.Effects)
	}
}
