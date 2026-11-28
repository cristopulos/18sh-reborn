package application_test

import (
	"strings"
	"testing"

	"18sh-backend/internal/testutil"
)

// TestAliasFlowsWithCompanyResolution verifies the short verbs run the same
// handlers, use canonical company names, and resolve punctuation-free tokens.
func TestAliasFlowsWithCompanyResolution(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("banksize 500000")
	tc.Execute("player Alice 5000")
	tc.Execute("PRR par 100")
	tc.Execute("B&O par 100")

	// prr rev -> canonical company in the result message.
	res := tc.Service().Execute(mustParse(t, "prr rev 200 keep"))
	if !res.Success || !strings.Contains(res.Message, "PRR generates") {
		t.Fatalf("prr rev: %s", res.Message)
	}
	tc.Assert().CompanyLastRevenue("PRR", 200)

	// bo ln -> B&O loan.
	res = tc.Service().Execute(mustParse(t, "bo ln 1"))
	if !res.Success || !strings.Contains(res.Message, "B&O takes") {
		t.Fatalf("bo ln: %s", res.Message)
	}
	tc.Assert().CompanyLoans("B&O", 1)

	// bo int -> interest due after the OR start.
	tc.Execute("next OR")
	tc.Assert().CompanyInterestDue("B&O", 5)
	res = tc.Service().Execute(mustParse(t, "bo int"))
	if !res.Success || !strings.Contains(res.Message, "B&O pays") {
		t.Fatalf("bo int: %s", res.Message)
	}
	tc.Assert().CompanyInterestDue("B&O", 0)

	// b&o rep -> canonical repayment, then BO exact spelling still works.
	tc.Execute("B&O cash +100") // keep the treasury liquid for the test
	res = tc.Service().Execute(mustParse(t, "b&o rep 1"))
	if !res.Success || !strings.Contains(res.Message, "B&O repays") {
		t.Fatalf("b&o rep: %s", res.Message)
	}
	tc.Assert().CompanyLoans("B&O", 0)
	if res = tc.Service().Execute(mustParse(t, "BO ln 1")); !res.Success || !strings.Contains(res.Message, "B&O takes") {
		t.Fatalf("BO ln: %s", res.Message)
	}
}

// TestCompanyResolutionPunctuation covers &-free and prefix tokens, canonical
// feedback, and the C&O case.
func TestCompanyResolutionPunctuation(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18USA")
	tc.Execute("player Alice 5000")
	tc.Execute("C&O par 100")

	for _, token := range []string{"co", "c&o", "CO"} {
		res := tc.Service().Execute(mustParse(t, token+" rev 100 keep"))
		if !res.Success {
			t.Fatalf("%s rev failed: %s", token, res.Message)
		}
		if !strings.Contains(res.Message, "C&O generates") {
			t.Errorf("%s rev feedback should use the canonical C&O, got %q", token, res.Message)
		}
	}
	tc.Assert().CompanyLastRevenue("C&O", 100)
}

// TestCompanyResolutionAmbiguous verifies ambiguous normalized prefixes error
// with the candidate list.
func TestCompanyResolutionAmbiguous(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18Mex")
	tc.Execute("player Alice 1000")
	tc.Execute("AB float 100 10")
	tc.Execute("ABC float 100 10")

	res := tc.Service().Execute(mustParse(t, "A value 100"))
	if res.Success {
		t.Fatal("ambiguous company prefix must fail")
	}
	if !strings.Contains(res.Message, "ambiguous") ||
		!strings.Contains(res.Message, "AB") || !strings.Contains(res.Message, "ABC") {
		t.Errorf("ambiguity should list candidates AB, ABC, got %q", res.Message)
	}

	// A longer unambiguous prefix still works.
	res = tc.Service().Execute(mustParse(t, "ABC value 120"))
	if !res.Success {
		t.Errorf("ABC value should resolve: %s", res.Message)
	}
	tc.Assert().CompanyValue("ABC", 120)
}

// TestPlayerNamesUnaffectedByCompanyResolution verifies a player token is never
// captured by company normalization/resolution.
func TestPlayerNamesUnaffectedByCompanyResolution(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("variant 18Mex")
	tc.Execute("player BO 1000")
	tc.Execute("B&O float 100 10")

	tc.Execute("BO cash +50")
	tc.Assert().
		PlayerCash("BO", 1050).
		CompanyCash("B&O", 100) // untouched
}
