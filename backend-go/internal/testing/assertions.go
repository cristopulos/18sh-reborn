package testing

import (
	"fmt"

	"18sh-backend/internal/domain/game"
)

// Assertions provides methods for asserting game state.
type Assertions struct {
	context *Context
	errors  []error
}

// PlayerCash asserts a player's cash amount.
func (a *Assertions) PlayerCash(name string, expected int) *Assertions {
	player, exists := a.context.state.Players[name]
	if !exists {
		a.fail(fmt.Sprintf("player.%s.cash", name), expected, "player not found")
		return a
	}
	if player.Cash != expected {
		a.fail(fmt.Sprintf("player.%s.cash", name), expected, player.Cash)
	}
	return a
}

// PlayerIncome asserts a player's income amount.
func (a *Assertions) PlayerIncome(name string, expected int) *Assertions {
	player, exists := a.context.state.Players[name]
	if !exists {
		a.fail(fmt.Sprintf("player.%s.income", name), expected, "player not found")
		return a
	}
	if player.Income != expected {
		a.fail(fmt.Sprintf("player.%s.income", name), expected, player.Income)
	}
	return a
}

// PlayerShares asserts the number of shares a player owns in a company.
func (a *Assertions) PlayerShares(playerName, companyName string, expected int) *Assertions {
	actual := a.context.state.GetSharesHeld(playerName, companyName)
	if actual != expected {
		a.fail(fmt.Sprintf("player.%s.shares.%s", playerName, companyName), expected, actual)
	}
	return a
}

// CompanyCash asserts a company's cash amount.
func (a *Assertions) CompanyCash(name string, expected int) *Assertions {
	company, exists := a.context.state.Companies[name]
	if !exists {
		a.fail(fmt.Sprintf("company.%s.cash", name), expected, "company not found")
		return a
	}
	if company.Cash != expected {
		a.fail(fmt.Sprintf("company.%s.cash", name), expected, company.Cash)
	}
	return a
}

// CompanyValue asserts a company's share value.
func (a *Assertions) CompanyValue(name string, expected int) *Assertions {
	company, exists := a.context.state.Companies[name]
	if !exists {
		a.fail(fmt.Sprintf("company.%s.value", name), expected, "company not found")
		return a
	}
	if company.Value != expected {
		a.fail(fmt.Sprintf("company.%s.value", name), expected, company.Value)
	}
	return a
}

// CompanyShareSize asserts a company's share size.
func (a *Assertions) CompanyShareSize(name string, expected int) *Assertions {
	company, exists := a.context.state.Companies[name]
	if !exists {
		a.fail(fmt.Sprintf("company.%s.sharesize", name), expected, "company not found")
		return a
	}
	if company.ShareSize != expected {
		a.fail(fmt.Sprintf("company.%s.sharesize", name), expected, company.ShareSize)
	}
	return a
}

// CompanyIncome asserts a company's income amount.
func (a *Assertions) CompanyIncome(name string, expected int) *Assertions {
	company, exists := a.context.state.Companies[name]
	if !exists {
		a.fail(fmt.Sprintf("company.%s.income", name), expected, "company not found")
		return a
	}
	if company.Income != expected {
		a.fail(fmt.Sprintf("company.%s.income", name), expected, company.Income)
	}
	return a
}

// CompanyLastRevenue asserts a company's last revenue amount.
func (a *Assertions) CompanyLastRevenue(name string, expected int) *Assertions {
	company, exists := a.context.state.Companies[name]
	if !exists {
		a.fail(fmt.Sprintf("company.%s.lastRevenue", name), expected, "company not found")
		return a
	}
	if company.LastRevenue != expected {
		a.fail(fmt.Sprintf("company.%s.lastRevenue", name), expected, company.LastRevenue)
	}
	return a
}

// CompanyTreasury asserts the number of treasury shares a company holds.
func (a *Assertions) CompanyTreasury(companyName string, expected int) *Assertions {
	actual := a.context.state.GetSharesHeld(companyName, companyName)
	if actual != expected {
		a.fail(fmt.Sprintf("company.%s.treasury", companyName), expected, actual)
	}
	return a
}

// TotalShares asserts the total number of outstanding shares for a company.
func (a *Assertions) TotalShares(companyName string, expected int) *Assertions {
	actual := a.context.state.GetTotalSharesHeld(companyName)
	if actual != expected {
		a.fail(fmt.Sprintf("company.%s.total_shares", companyName), expected, actual)
	}
	return a
}

// AvailableShares asserts the number of available shares for a company.
func (a *Assertions) AvailableShares(companyName string, expected int) *Assertions {
	actual := a.context.state.GetAvailableShares(companyName)
	if actual != expected {
		a.fail(fmt.Sprintf("company.%s.available_shares", companyName), expected, actual)
	}
	return a
}

// BankRemaining asserts the remaining bank amount.
func (a *Assertions) BankRemaining(expected int) *Assertions {
	actual := a.context.state.GetBankRemaining()
	if actual != expected {
		a.fail("bank.remaining", expected, actual)
	}
	return a
}

// BankSize asserts the bank size.
func (a *Assertions) BankSize(expected int) *Assertions {
	if a.context.state.BankSize != expected {
		a.fail("bank.size", expected, a.context.state.BankSize)
	}
	return a
}

// Round asserts the current round type.
func (a *Assertions) Round(expected game.RoundType) *Assertions {
	if a.context.state.Round != expected {
		a.fail("round", expected, a.context.state.Round)
	}
	return a
}

// RoundNumber asserts the current round number.
func (a *Assertions) RoundNumber(expected int) *Assertions {
	if a.context.state.RoundNumber != expected {
		a.fail("round.number", expected, a.context.state.RoundNumber)
	}
	return a
}

// PlayerExists asserts that a player exists.
func (a *Assertions) PlayerExists(name string) *Assertions {
	_, exists := a.context.state.Players[name]
	if !exists {
		a.context.t.Errorf("player.%s: expected to exist, but not found", name)
	}
	return a
}

// PlayerNotExists asserts that a player does not exist.
func (a *Assertions) PlayerNotExists(name string) *Assertions {
	_, exists := a.context.state.Players[name]
	if exists {
		a.context.t.Errorf("player.%s: expected to not exist, but found", name)
	}
	return a
}

// CompanyExists asserts that a company exists.
func (a *Assertions) CompanyExists(name string) *Assertions {
	_, exists := a.context.state.Companies[name]
	if !exists {
		a.context.t.Errorf("company.%s: expected to exist, but not found", name)
	}
	return a
}

// CompanyNotExists asserts that a company does not exist.
func (a *Assertions) CompanyNotExists(name string) *Assertions {
	_, exists := a.context.state.Companies[name]
	if exists {
		a.context.t.Errorf("company.%s: expected to not exist, but found", name)
	}
	return a
}

// fail records a test failure with the expected and actual values.
func (a *Assertions) fail(path string, expected, actual interface{}) {
	a.context.t.Errorf("%s: expected %v, got %v", path, expected, actual)
}

// NoError reports if any assertions have failed.
func (a *Assertions) NoError() bool {
	return len(a.errors) == 0
}
