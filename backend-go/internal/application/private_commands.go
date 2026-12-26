// internal/application/private_commands.go
//
// Manual private-company acquisition. Handlers live here to keep
// game_service.go navigable; dispatch stays in executeCommand.
package application

import (
	"fmt"
	"sort"
	"strings"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/domain/game/variants"
)

// buyPrivateDirect records a manual private acquisition for any variant with a
// private roster (1830, 1846, 18USA, 1889). The private draft/auction is played
// physically at the table, so the tracker only records who ended up with which
// private at its printed face value. Ownership, income and the shared roster
// are updated so certificate counting and scoring keep working; no bid/turn
// machinery is involved.
func (gs *GameService) buyPrivateDirect(params map[string]interface{}) *game.Result {
	// A non-player buyer is a company buying a player's private
	// (`<CO> buy <private> <price>`); the parser keeps one shared shape so
	// player purchases work identically in every variant. Outside 1849 the
	// company handler refuses with its "only available in 1849" message, as
	// before the 1849 engine was added.
	entity := strings.ToUpper(getString(params, "player"))
	if entity != "" && getBool(params, "fromEntity") {
		if _, isPlayer := gs.state.Players[entity]; !isPlayer {
			companyParams := map[string]interface{}{
				"buyer":   entity,
				"private": getString(params, "company"),
			}
			if price, ok := params["price"]; ok {
				companyParams["price"] = price
			}
			return gs.buyPrivateCompany(companyParams)
		}
	}
	// 1849: all privates close at phase 12H — no private can be bought then.
	if rules := gs.rules(); rules.Phases.Enabled && rules.PrivateClosePhase != "" && gs.phaseAtLeast(rules.PrivateClosePhase) {
		return game.NewResult(false, fmt.Sprintf("All private companies closed in phase %s", rules.PrivateClosePhase), false)
	}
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
		buyer = gs.state.NextSRPlayer
	}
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
		if params["player"] != nil {
			names := make([]string, 0, len(gs.state.Players))
			for name := range gs.state.Players {
				names = append(names, name)
			}
			sort.Strings(names)
			return game.NewResult(false, fmt.Sprintf("Unknown player %q — registered players: %s", buyer, strings.Join(names, ", ")), false)
		}
		return game.NewResult(false, "No player available to buy the private (add a player first)", false)
	}

	price := company.FaceValue
	// 1849: a player purchase may record the auction result (`ALICE buy SCE 25`):
	// any price from 1. The other variants keep the printed face value.
	if gs.is1849() {
		if _, hasPrice := params["price"]; hasPrice {
			explicit := getInt(params, "price")
			if explicit < 1 {
				return game.NewResult(false, fmt.Sprintf("The price for %s must be at least $1", company.Name), false)
			}
			price = explicit
		}
	}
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
