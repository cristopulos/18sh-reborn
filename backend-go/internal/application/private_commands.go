// internal/application/private_commands.go
//
// Manual private-company acquisition and turn-order commands. Handlers live
// here to keep game_service.go navigable; dispatch stays in executeCommand.
package application

import (
	"fmt"
	"sort"
	"strings"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/domain/game/variants"
)

func (gs *GameService) setOrder(params map[string]interface{}) *game.Result {
	orderRaw := params["order"]
	if orderRaw == nil {
		return game.NewResult(false, "Order required", false)
	}

	var order []string
	switch v := orderRaw.(type) {
	case []string:
		order = v
	case []interface{}:
		for _, item := range v {
			if s, ok := item.(string); ok {
				order = append(order, s)
			}
		}
	default:
		return game.NewResult(false, "Invalid order format", false)
	}

	// Validate all players exist and normalize to uppercase
	var normalizedOrder []string
	for _, name := range order {
		upperName := strings.ToUpper(name)
		if _, exists := gs.state.Players[upperName]; !exists {
			return game.NewResult(false, fmt.Sprintf("Player %s not found", name), false)
		}
		normalizedOrder = append(normalizedOrder, upperName)
	}

	gs.state.TurnOrder = normalizedOrder
	if len(normalizedOrder) > 0 {
		gs.state.PriorityDeal = normalizedOrder[0]
	}

	return game.NewResult(true, fmt.Sprintf("Turn order set: %s", strings.Join(order, " → ")), true)
}

// buyPrivateDirect records a manual private acquisition for any variant with a
// private roster (1830, 1846, 18USA, 1889). The private draft/auction is played
// physically at the table, so the tracker only records who ended up with which
// private at its printed face value. Ownership, income and the shared roster
// are updated so certificate counting and scoring keep working; no bid/turn
// machinery is involved.
func (gs *GameService) buyPrivateDirect(params map[string]interface{}) *game.Result {
	if len(gs.state.Privates) == 0 {
		privates := variants.GetPrivateCompaniesForPlayers(gs.state.GameVariant, len(gs.state.Players))
		if len(privates) == 0 {
			return game.NewResult(false, fmt.Sprintf("Variant %q has no private companies", gs.state.GameVariant), false)
		}
		gs.state.Privates = privates
	}

	companyName := strings.ToUpper(getString(params, "company"))
	var company *game.PrivateCompany
	if companyName == "" {
		company = gs.state.CheapestUnsoldPrivate()
		if company == nil {
			return game.NewResult(false, "All private companies are already owned", false)
		}
	} else {
		company = gs.state.GetPrivate(companyName)
		if company == nil {
			return game.NewResult(false, fmt.Sprintf("Private company %s not found", companyName), false)
		}
		if company.Owner != "" {
			return game.NewResult(false, fmt.Sprintf("%s is already owned by %s", company.Name, company.Owner), false)
		}
	}

	buyer := strings.ToUpper(getString(params, "player"))
	if buyer == "" {
		buyer = gs.state.PriorityDeal
	}
	if buyer == "" && len(gs.state.TurnOrder) > 0 {
		buyer = gs.state.TurnOrder[0]
	}
	if buyer == "" {
		names := make([]string, 0, len(gs.state.Players))
		for name := range gs.state.Players {
			names = append(names, name)
		}
		sort.Strings(names)
		if len(names) > 0 {
			buyer = names[0]
		}
	}
	player := gs.state.Players[buyer]
	if player == nil {
		return game.NewResult(false, "No player available to buy the private (add a player or set_order)", false)
	}

	price := company.FaceValue
	if player.Cash < price {
		return game.NewResult(false, fmt.Sprintf("%s needs $%d for %s (has $%d)", buyer, price, company.Name, player.Cash), false)
	}
	player.Cash -= price
	company.Owner = buyer
	company.SoldFor = price
	player.Income += company.Revenue

	msg := fmt.Sprintf("%s buys %s for $%d", buyer, company.Name, price)
	if company.Revenue > 0 {
		msg += fmt.Sprintf(" | %s income +$%d", buyer, company.Revenue)
	}
	if company.Treasury > 0 {
		msg += fmt.Sprintf(" | %s treasury $%d + 2-train (trains not modelled)", company.Name, company.Treasury)
	}
	res := game.NewResult(true, msg, true)
	res.Actor = buyer
	return res
}
