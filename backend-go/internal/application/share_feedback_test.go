package application_test

import (
	"strings"
	"testing"

	"18sh-backend/internal/testutil"
)

// buyMessage executes a buy and returns the result message.
func buyMessage(t *testing.T, cmd string, tc *testutil.Context) string {
	t.Helper()
	res := tc.Service().Execute(mustParse(t, cmd))
	if !res.Success {
		t.Fatalf("%q failed: %s", cmd, res.Message)
	}
	return res.Message
}

// TestBuyFeedbackChannelWording pins the source/capitalization wording for the
// three share channels.
func TestBuyFeedbackChannelWording(t *testing.T) {
	t.Run("pool/18USA", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 18USA")
		tc.Execute("banksize 50000")
		tc.Execute("player Bob 5000")
		tc.Execute("KCS par 100")

		msg := buyMessage(t, "Bob b 2 KCS 100 from KCS", tc)
		want := "BOB buys 2 KCS from the bank pool @ $100 (KCS capitalized $200)"
		if !strings.Contains(msg, want) {
			t.Errorf("pool feedback: want prefix %q, got %q", want, msg)
		}
		if strings.Contains(msg, "from IPO") || strings.Contains(msg, "from the IPO") {
			t.Errorf("pool feedback must not mention IPO, got %q", msg)
		}
	})

	t.Run("treasury/1846", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1846")
		tc.Execute("player Alice 1000")
		tc.Execute("PRR par 60")

		msg := buyMessage(t, "Alice buys 1 PRR @75 from PRR", tc)
		want := "ALICE buys 1 PRR from the PRR treasury @ $75 (PRR capitalized $75)"
		if msg != want {
			t.Errorf("treasury feedback:\n want %q\n  got %q", want, msg)
		}
	})

	t.Run("escrow/1830", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1830")
		tc.Execute("player Alice 3000")
		tc.Execute("PRR par 90")

		msg := buyMessage(t, "Alice buys 1 PRR @90 from PRR", tc)
		want := "ALICE buys 1 PRR from the IPO @ $90 (PRR escrow +$90, released at float)"
		if msg != want {
			t.Errorf("escrow feedback:\n want %q\n  got %q", want, msg)
		}
	})
}

// TestBuyFeedbackAvailabilityAndHints verifies the channel-aware source errors
// and the not-floated buy hint.
func TestBuyFeedbackAvailabilityAndHints(t *testing.T) {
	t.Run("pool", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 18USA")
		tc.Execute("player Bob 5000")
		tc.Execute("KCS par 100")

		res := tc.Service().Execute(mustParse(t, "Bob b 99 KCS from KCS"))
		if res.Success || !strings.Contains(res.Message, "Only 10 KCS share(s) available in the bank pool") {
			t.Errorf("pool availability: got %q", res.Message)
		}

		res = tc.Service().Execute(mustParse(t, "Bob b 1 KCS from WRONG"))
		if res.Success || !strings.Contains(res.Message, "Can only buy KCS shares from the bank or the bank pool") {
			t.Errorf("pool source guard: got %q", res.Message)
		}

		res = tc.Service().Execute(mustParse(t, "Bob b 1 KCS"))
		if res.Success || !strings.Contains(res.Message, "bank-pool buys use: BOB buys <n> KCS @<price> from KCS") {
			t.Errorf("pool not-floated hint: got %q", res.Message)
		}
	})

	t.Run("treasury", func(t *testing.T) {
		tc := testutil.NewContext(t)
		tc.Execute("variant 1846")
		tc.Execute("player Alice 1000")
		tc.Execute("PRR par 60")

		res := tc.Service().Execute(mustParse(t, "Alice buys 99 PRR from PRR"))
		if res.Success || !strings.Contains(res.Message, "Only 10 PRR share(s) available in the PRR treasury") {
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
		if res.Success || !strings.Contains(res.Message, "Only 10 IPO PRR share(s) available") {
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
