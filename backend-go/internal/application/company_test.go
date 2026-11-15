package application_test

import (
	"testing"

	"18sh-backend/internal/testutil"
)

func TestCompanyFloat(t *testing.T) {
	tc := testutil.NewContext(t)

	tc.Execute("PRR float 0 10")

	tc.Assert().
		CompanyCash("PRR", 0).
		CompanyShareSize("PRR", 10).
		CompanyValue("PRR", 0)
}

func TestCompanyValue(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("PRR float 0 10")

	tc.Execute("PRR value 100")

	tc.Assert().CompanyValue("PRR", 100)
}

func TestCompanySplit(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("PRR float 0 10")

	tc.Execute("PRR split 20")

	tc.Assert().CompanyShareSize("PRR", 20)
}

func TestCompanyClose(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("PRR float 0 10")
	tc.Execute("B&O float 0 10")

	tc.Assert().CompanyExists("PRR").CompanyExists("B&O")

	tc.Execute("close PRR")

	tc.Assert().CompanyNotExists("PRR").CompanyExists("B&O")
}
