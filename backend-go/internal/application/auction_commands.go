// internal/application/auction_commands.go
//
// Private-company auction and draft-pass commands. Handlers live here to keep
// game_service.go navigable; dispatch stays in executeCommand.
package application

import (
	"fmt"
	"strings"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/domain/game/variants"
)

// resolveSingleBid awards a private with a sole bid to that bidder: the bid
// amount leaves the player (cash, ownership, income and the committed-cash
// tracker are all updated). setLastBuyer records the buyer for the Priority
// Deal; only the resolve-cascade leaves LastBuyer untouched.
func (gs *GameService) resolveSingleBid(c *game.PrivateCompany, setLastBuyer bool) (winner string, amount int) {
	bids := gs.state.Auction.Bids[c.Name]
	if len(bids) == 0 {
		return "", 0
	}
	winner, amount = bids[0].Player, bids[0].Amount
	player := gs.state.Players[winner]
	if player == nil {
		return "", 0
	}
	player.Cash -= amount
	c.Owner = winner
	c.SoldFor = amount
	gs.state.Auction.AnyCompanyBought = true
	player.Income += c.Revenue
	gs.state.Auction.BidderCash[winner] -= amount
	delete(gs.state.Auction.Bids, c.Name)
	if setLastBuyer {
		gs.state.Auction.LastBuyer = winner
	}
	return winner, amount
}

// cascadeBids walks the unsold privates in ascending face-value order: a sole
// bid is awarded automatically and the cascade continues, a contested private
// pauses the auction and the first private without bids stops the cascade.
// minFaceValue skips privates at or below a threshold (0 = every unsold
// private). It returns the event lines the commands append to their message.
func (gs *GameService) cascadeBids(minFaceValue int, setLastBuyer bool) []string {
	var events []string
	for _, c := range gs.state.Auction.GetAllUnsoldCompaniesSorted() {
		if c.FaceValue < minFaceValue {
			continue
		}
		bids := gs.state.Auction.Bids[c.Name]
		if len(bids) == 0 {
			events = append(events, fmt.Sprintf("%s has no bids → cascade stops", c.Name))
			break
		}
		if len(bids) == 1 {
			winner, amount := gs.resolveSingleBid(c, setLastBuyer)
			events = append(events, fmt.Sprintf("%s auto-resolved (%s $%d)", c.Name, winner, amount))
			continue
		}
		gs.state.Auction.Status = game.AuctionPaused
		gs.state.Auction.StatusMessage = fmt.Sprintf("AWAITING RESOLUTION for %s", c.Name)
		gs.state.Auction.CurrentOffer = c.Name
		events = append(events, fmt.Sprintf("%s has %d bids → PAUSED", c.Name, len(bids)))
		break
	}
	return events
}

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

func (gs *GameService) startAuction(params map[string]interface{}) *game.Result {
	// Check turn order is set
	if len(gs.state.TurnOrder) == 0 {
		return game.NewResult(false, "Turn order not set. Use: set_order <p1> <p2> ...", false)
	}

	// Check no auction in progress
	if gs.state.Auction != nil && gs.state.Auction.Active {
		return game.NewResult(false, "Auction already in progress", false)
	}

	// F3: 1846 uses the private draft, not the 1830 zipper auction.
	if gs.rules().DraftEnabled {
		return game.NewResult(false, "1846 uses the private-company draft (use: next draft)", false)
	}

	// Load private companies based on variant (1889 composition depends on
	// the roster size: 2p drops SIR/UTF, 3p drops UTF).
	privates := variants.GetPrivateCompaniesForPlayers(gs.state.GameVariant, len(gs.state.Players))

	// Variants without privates cannot run the private auction (no silent
	// 1830 fallback).
	if len(privates) == 0 {
		return game.NewResult(false, fmt.Sprintf("Variant %q has no private companies — the private auction is not available for this variant", gs.state.GameVariant), false)
	}

	// Start auction
	gs.state.Auction = game.NewAuctionState(privates)

	// Set current offer to cheapest private (first in sorted list)
	gs.state.Auction.CurrentOffer = privates[0].Name

	// Build company list for message
	var companyList []string
	for _, c := range privates {
		if c.FullName != "" {
			companyList = append(companyList, fmt.Sprintf("%s %s $%d", c.Name, c.FullName, c.FaceValue))
		} else {
			companyList = append(companyList, fmt.Sprintf("%s $%d", c.Name, c.FaceValue))
		}
	}

	return game.NewResult(true, fmt.Sprintf("Auction started. Privates: %s", strings.Join(companyList, ", ")), true)
}

func (gs *GameService) buyPrivate(params map[string]interface{}) *game.Result {
	// BUYPRIVATE – Handles purchasing a private with cascade logic.
	// The function validates that the player is at the correct turn, ensures that the company is the cheapest unsold with no bids, and then processes payment and ownership.
	// After a successful purchase a cascade proceeds up the chain of higher‑value companies, auto‑resolving single bids and pausing on multiple bids (internal auction).
	if gs.state.Auction == nil {
		return game.NewResult(false, "No auction in progress", false)
	}

	if gs.state.Auction.Status != game.AuctionActive {
		return game.NewResult(false, "Auction is paused", false)
	}

	// Get company from params, or default to cheapest unsold with no bids
	companyName := strings.ToUpper(getString(params, "company"))
	if companyName == "" {
		cheapest := gs.state.Auction.GetCheapestUnsoldNoBid()
		if cheapest == nil {
			return game.NewResult(false, "No company available to buy", false)
		}
		companyName = cheapest.Name
	}

	currentPlayer := gs.state.CurrentAuctionPlayer()
	if currentPlayer == "" {
		return game.NewResult(false, "Auction turn is out of sync — no current player", false)
	}
	company := gs.state.Auction.GetCompany(companyName)
	if company == nil {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", companyName), false)
	}
	faceValue := company.FaceValue

	// Validate: can only buy cheapest unsold company with no bids
	cheapest := gs.state.Auction.GetCheapestUnsoldNoBid()
	if cheapest == nil {
		return game.NewResult(false, "No company available to buy", false)
	}
	if companyName != cheapest.Name {
		return game.NewResult(false,
			fmt.Sprintf("Can only buy cheapest company with no bids. Current: %s ($%d)",
				cheapest.Name, cheapest.FaceValue), false)
	}

	// Check player has sufficient available cash
	player := gs.state.Players[currentPlayer]
	available := gs.state.Auction.GetAvailableCash(player.Cash, currentPlayer)
	if available < faceValue {
		return game.NewResult(false, fmt.Sprintf("Insufficient available cash (have $%d, need $%d)", available, faceValue), false)
	}

	// Process purchase
	player.Cash -= faceValue
	company.Owner = currentPlayer
	company.SoldFor = faceValue
	gs.state.Auction.LastBuyer = currentPlayer
	gs.state.Auction.AnyCompanyBought = true
	player.Income += company.Revenue

	// Check for pending bids on this company and return committed cash
	if bids, exists := gs.state.Auction.Bids[company.Name]; exists {
		for _, bid := range bids {
			gs.state.Auction.BidderCash[bid.Player] -= bid.Amount
		}
		delete(gs.state.Auction.Bids, company.Name)
	}

	// Cascade: move UP the face value chain. The bought company is already sold
	// (and therefore absent from the unsold list), so the cascade walks every
	// remaining private in ascending face-value order: it stops at the first
	// private without bids and pauses on a contested one.
	cascadeEvents := gs.cascadeBids(0, true)

	// Priority Deal goes to player on RIGHT (clockwise)
	// TurnIndex+1 gives the player to the right in circular seating
	n := len(gs.state.TurnOrder)
	gs.state.PriorityDeal = gs.state.TurnOrder[(gs.state.Auction.TurnIndex+1)%n]

	// Advance turn to next player (Priority Deal holder gets next turn)
	gs.state.Auction.TurnIndex = (gs.state.Auction.TurnIndex + 1) % n

	// Advance to next cheapest unsold company with no bids
	// BUT only if auction is still active (not paused by cascade)
	if gs.state.Auction.Status == game.AuctionActive {
		nextCheapest := gs.state.Auction.GetCheapestUnsoldNoBid()
		if nextCheapest != nil {
			gs.state.Auction.CurrentOffer = nextCheapest.Name
		} else {
			gs.state.Auction.CurrentOffer = ""
		}
	}

	// Build result message with cascade details
	var msg strings.Builder
	msg.WriteString(fmt.Sprintf("%s buys %s for $%d", currentPlayer, company.Name, faceValue))
	if len(cascadeEvents) > 0 {
		msg.WriteString(". Cascade: ")
		msg.WriteString(strings.Join(cascadeEvents, ", "))
	}
	msg.WriteString(fmt.Sprintf(". Priority Deal → %s", gs.state.PriorityDeal))

	res := game.NewResult(true, msg.String(), true)
	res.Actor = currentPlayer
	return res
}

func (gs *GameService) bidPrivate(params map[string]interface{}) *game.Result {
	// BIDPRIVATE – Records a bid on a specified private company.
	// Validation includes: correct turn player, valid company, not yet sold, and bid amount >= FaceValue+5 (increments of 5). The function updates the auction bids map, resets pass count, and advances to the next player.
	if gs.state.Auction == nil {
		return game.NewResult(false, "No auction in progress", false)
	}

	if gs.state.Auction.Status != game.AuctionActive {
		return game.NewResult(false, "Auction is paused", false)
	}

	// Get company from params
	companyName := strings.ToUpper(getString(params, "company"))
	if companyName == "" {
		return game.NewResult(false, "No company specified (use: bid <amount> <company>)", false)
	}

	// Player is always the current turn's player
	player := gs.state.CurrentAuctionPlayer()
	if player == "" {
		return game.NewResult(false, "Auction turn is out of sync — no current player", false)
	}
	amount := getInt(params, "amount")

	company := gs.state.Auction.GetCompany(companyName)
	if company == nil {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", companyName), false)
	}

	if company.Owner != "" {
		return game.NewResult(false, fmt.Sprintf("Company %s already sold", companyName), false)
	}

	// Cannot bid on cheapest private - must buy at face value or wait for auction
	cheapest := gs.state.Auction.GetCheapestUnsold()
	if cheapest != nil && companyName == cheapest.Name {
		return game.NewResult(false,
			"Cannot bid on cheapest private. Use 'buy' to purchase at face value.", false)
	}

	// Validate bid amount
	p := gs.state.Players[player]
	canBid, errMsg := gs.state.Auction.CanPlaceBid(companyName, player, amount, p.Cash)
	if !canBid {
		return game.NewResult(false, errMsg, false)
	}

	// Record bid
	gs.state.Auction.RecordBid(companyName, player, amount)

	// Reset pass count since someone took action
	gs.state.Auction.PassCount = 0

	// Advance turn to next player
	gs.state.Auction.TurnIndex = (gs.state.Auction.TurnIndex + 1) % len(gs.state.TurnOrder)

	committed := gs.state.Auction.BidderCash[player]
	nextPlayer := gs.state.TurnOrder[gs.state.Auction.TurnIndex]
	res := game.NewResult(true, fmt.Sprintf("%s bids $%d for %s. Committed: $%d. %s's turn",
		player, amount, companyName, committed, nextPlayer), true)
	res.Actor = player
	return res
}

func (gs *GameService) passAuction(params map[string]interface{}) *game.Result {
	// F3: during an 1846 draft `pass` lowers the last private's price.
	if gs.state.Draft != nil && gs.state.Draft.Active {
		return gs.draftPass(getString(params, "player"))
	}
	if gs.state.Auction == nil {
		return game.NewResult(false, "No auction in progress", false)
	}

	if gs.state.Auction.Status != game.AuctionActive {
		return game.NewResult(false, "Auction is paused", false)
	}

	currentPlayer := gs.state.CurrentAuctionPlayer()
	if currentPlayer == "" {
		return game.NewResult(false, "Auction turn is out of sync — no current player", false)
	}

	// Increment pass count and advance turn
	gs.state.Auction.PassCount++
	gs.state.Auction.TurnIndex = (gs.state.Auction.TurnIndex + 1) % len(gs.state.TurnOrder)

	// Check if all non-bidders have passed for any company with bids
	// This handles multiple simultaneous bidding situations
	for _, c := range gs.state.Auction.Companies {
		if c.Owner != "" {
			continue // Already sold
		}

		bids := gs.state.Auction.Bids[c.Name]
		if len(bids) == 0 {
			continue // No bids on this company
		}

		// Count unique bidders
		bidderSet := make(map[string]bool)
		for _, bid := range bids {
			bidderSet[bid.Player] = true
		}
		bidderCount := len(bidderSet)

		// Check if all non-bidders have passed
		if gs.state.Auction.PassCount >= (len(gs.state.TurnOrder) - bidderCount) {
			// Reset pass count for next resolution
			gs.state.Auction.PassCount = 0

			if len(bids) == 1 {
				// Single bid - auto-resolve
				winner, amount := gs.resolveSingleBid(c, true)

				// Priority Deal goes to player on RIGHT (clockwise)
				n := len(gs.state.TurnOrder)
				gs.state.PriorityDeal = gs.state.TurnOrder[(gs.state.Auction.TurnIndex+1)%n]

				res := game.NewResult(true, fmt.Sprintf("%s passes. %s wins %s for $%d. Priority Deal → %s",
					currentPlayer, winner, c.Name, amount, gs.state.PriorityDeal), true)
				res.Actor = currentPlayer
				return res
			} else {
				// Multiple bids - pause auction
				gs.state.Auction.Status = game.AuctionPaused
				gs.state.Auction.StatusMessage = fmt.Sprintf("AWAITING RESOLUTION for %s", c.Name)
				gs.state.Auction.CurrentOffer = c.Name

				// Build bidders list
				var bidderList []string
				for _, bid := range bids {
					bidderList = append(bidderList, fmt.Sprintf("%s $%d", bid.Player, bid.Amount))
				}

				nextPlayer := gs.state.TurnOrder[gs.state.Auction.TurnIndex]
				res := game.NewResult(true, fmt.Sprintf("%s passes. AWAITING RESOLUTION for %s: %s. Turn: %s",
					currentPlayer, c.Name, strings.Join(bidderList, ", "), nextPlayer), true)
				res.Actor = currentPlayer
				return res
			}
		}
	}

	// All players passed consecutively - end of round
	if gs.state.Auction.PassCount >= len(gs.state.TurnOrder) {
		action, roundMsg := gs.state.Auction.EndRound()

		if action == "income" {
			// All private owners receive cash equal to their Income
			for _, c := range gs.state.Auction.Companies {
				if c.Owner == "" {
					continue
				}
				owner := gs.state.Players[c.Owner]
				owner.Cash += owner.Income
			}
		}

		gs.state.Auction.PassCount = 0
		nextPlayer := gs.state.TurnOrder[gs.state.Auction.TurnIndex]
		res := game.NewResult(true, fmt.Sprintf("%s passes. %s %s's turn.",
			currentPlayer, roundMsg, nextPlayer), true)
		res.Actor = currentPlayer
		return res
	}

	nextPlayer := gs.state.TurnOrder[gs.state.Auction.TurnIndex]
	res := game.NewResult(true, fmt.Sprintf("%s passes. %s's turn.", currentPlayer, nextPlayer), true)
	res.Actor = currentPlayer
	return res
}

func (gs *GameService) resolveAuction(params map[string]interface{}) *game.Result {
	// RESOLVEAUCTION – Finalizes a paused auction.
	// The resolver must provide the winner and the amount. The function checks that the company has been skipped by a pause, validates the winner and amount against existing bids, transfers cash, updates ownership and income, and then resumes the auction with cascade logic for any higher‑value companies.
	if gs.state.Auction == nil {
		return game.NewResult(false, "No auction in progress", false)
	}

	if gs.state.Auction.Status != game.AuctionPaused {
		return game.NewResult(false, "No auction to resolve", false)
	}

	// Company is always the current offer (the paused company)
	companyName := gs.state.Auction.CurrentOffer
	if companyName == "" {
		return game.NewResult(false, "No company to resolve", false)
	}

	winner := strings.ToUpper(getString(params, "player"))
	amount := getInt(params, "amount")

	company := gs.state.Auction.GetCompany(companyName)
	if company == nil {
		return game.NewResult(false, fmt.Sprintf("Company %s not found", companyName), false)
	}

	// Validate winner is the HIGHEST bidder (pinned semantics: the resolve
	// command may only award the company to the leading bid).
	bids := gs.state.Auction.Bids[companyName]
	if len(bids) == 0 {
		return game.NewResult(false, fmt.Sprintf("No bids on %s to resolve", companyName), false)
	}
	highestBid := bids[0]
	for _, bid := range bids[1:] {
		if bid.Amount > highestBid.Amount {
			highestBid = bid
		}
	}
	if winner != highestBid.Player {
		return game.NewResult(false, fmt.Sprintf("%s is not the highest bidder on %s (highest: %s $%d)",
			winner, companyName, highestBid.Player, highestBid.Amount), false)
	}

	// Validate amount >= the highest bid
	if amount < highestBid.Amount {
		return game.NewResult(false, fmt.Sprintf("Amount must be at least $%d", highestBid.Amount), false)
	}

	// Resolve auction
	player := gs.state.Players[winner]

	// Deduct the full winning amount from player's cash
	// (Committed cash was tracked but not deducted when bid was placed)
	if player.Cash < amount {
		return game.NewResult(false, fmt.Sprintf("%s doesn't have enough cash", winner), false)
	}
	player.Cash -= amount

	// Remove committed amount from tracking
	gs.state.Auction.BidderCash[winner] -= highestBid.Amount

	// Return cash to losers
	for _, bid := range bids {
		if bid.Player != winner {
			gs.state.Auction.BidderCash[bid.Player] -= bid.Amount
		}
	}

	// Mark company as sold and grant income
	// Note: winning a resolved auction does NOT set LastBuyer (only buy does)
	company.Owner = winner
	company.SoldFor = amount
	gs.state.Auction.AnyCompanyBought = true
	player.Income += company.Revenue
	delete(gs.state.Auction.Bids, companyName)

	// Resume auction
	gs.state.Auction.Status = game.AuctionActive
	gs.state.Auction.StatusMessage = ""
	gs.state.Auction.CurrentOffer = ""

	// Resume cascade: check higher companies (higher face value) from the
	// resolved one. The resolved company is already sold, so it is absent from
	// the unsold list.
	resolvedCompany := gs.state.Auction.GetCompany(companyName)
	if resolvedCompany == nil {
		return game.NewResult(true, fmt.Sprintf("%s wins %s for $%d",
			winner, companyName, amount), true)
	}

	// Cascade UP from resolved face value (check companies with higher face values)
	cascadeEvents := gs.cascadeBids(resolvedCompany.FaceValue+1, false)

	// Build result message with cascade details
	var msg strings.Builder
	msg.WriteString(fmt.Sprintf("%s wins %s for $%d", winner, companyName, amount))
	if len(cascadeEvents) > 0 {
		msg.WriteString(". Cascade: ")
		msg.WriteString(strings.Join(cascadeEvents, ", "))
	}

	res := game.NewResult(true, msg.String(), true)
	res.Actor = winner
	return res
}

func (gs *GameService) endAuction(params map[string]interface{}) *game.Result {
	if gs.state.Auction == nil {
		return game.NewResult(false, "No auction in progress", false)
	}

	// Check all companies processed
	unsold := gs.state.Auction.GetAllUnsoldCompanies()
	if len(unsold) > 0 {
		var names []string
		for _, c := range unsold {
			names = append(names, c.Name)
		}
		return game.NewResult(false, fmt.Sprintf("Companies still available: %s", strings.Join(names, ", ")), false)
	}

	// Finalize auction
	gs.state.Auction.Status = game.AuctionComplete
	gs.state.Auction.Active = false

	// Set Priority Deal to player right of last buyer (clockwise)
	if gs.state.Auction.LastBuyer != "" {
		for i, player := range gs.state.TurnOrder {
			if player == gs.state.Auction.LastBuyer {
				n := len(gs.state.TurnOrder)
				gs.state.PriorityDeal = gs.state.TurnOrder[(i+1)%n]
				break
			}
		}
	}

	return game.NewResult(true, fmt.Sprintf("Auction complete. Priority Deal: %s", gs.state.PriorityDeal), true)
}

func (gs *GameService) forceEndAuction(params map[string]interface{}) *game.Result {
	// FORCE_END_AUCTION – Aborts the current auction immediately, regardless of state.
	// This function clears the active flag, sets status to complete and updates Priority Deal.
	// It is used in emergencies or when the auction cannot reasonably proceed.
	if gs.state.Auction == nil {
		return game.NewResult(false, "No auction in progress", false)
	}

	// Force end regardless of state
	gs.state.Auction.Status = game.AuctionComplete
	gs.state.Auction.Active = false

	// Set Priority Deal to player right of last buyer (clockwise)
	if gs.state.Auction.LastBuyer != "" {
		for i, player := range gs.state.TurnOrder {
			if player == gs.state.Auction.LastBuyer {
				n := len(gs.state.TurnOrder)
				gs.state.PriorityDeal = gs.state.TurnOrder[(i+1)%n]
				break
			}
		}
	}

	return game.NewResult(true, fmt.Sprintf("Auction FORCE ENDED. Priority Deal: %s", gs.state.PriorityDeal), true)
}
