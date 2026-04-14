package testing_test

import (
	stdtesting "testing"

	"18sh-backend/internal/testing"
)

// TestAuctionBasicFlow tests the basic zipper auction flow from the 1830 manual
func TestAuctionBasicFlow(t *stdtesting.T) {
	t.Skip("TODO: Rewrite - cascade behavior has changed per 1830 rules")
	tc := testing.NewContext(t)

	// Set up 4 players as in the manual example
	tc.Execute("player Gerald 600")
	tc.Execute("player Dave 600")
	tc.Execute("player Bruce 600")
	tc.Execute("player Keywood 600")

	// Set turn order (clockwise: Gerald -> Dave -> Bruce -> Keywood)
	tc.Execute("set_order GERALD DAVE BRUCE KEYWOOD")

	// Start auction (1830 variant by default)
	tc.Execute("start_auction")

	// Verify auction started
	tc.Assert().
		AuctionActive().
		TurnOrder("GERALD", "DAVE", "BRUCE", "KEYWOOD").
		PriorityDeal("GERALD")

	// ============================================================================
	// PHASE 1: Initial bidding round
	// ============================================================================

	// Gerald bids $165 on C&A
	tc.Execute("bid 165 C&A")
	tc.Assert().BidderCash("GERALD", 165)

	// Dave bids $225 on B&O
	tc.Execute("bid 225 B&O")
	tc.Assert().BidderCash("DAVE", 225)

	// Bruce bids $75 on D&H
	tc.Execute("bid 75 D&H")
	tc.Assert().BidderCash("BRUCE", 75)

	// Keywood bids $170 on C&A (tied with Gerald)
	tc.Execute("bid 170 C&A")
	tc.Assert().BidderCash("KEYWOOD", 170)

	// Coming back to Gerald, bids $80 on D&H (outbids Bruce)
	tc.Execute("bid 80 D&H")
	tc.Assert().BidderCash("GERALD", 80) // Only D&H bid, C&A was outbid by Keywood

	// ============================================================================
	// PHASE 2: Dave buys SVN, triggering cascade
	// ============================================================================

	// Dave buys SVN at face value ($20)
	// This triggers cascade, but C&SL has no bids, so cascade stops
	tc.Execute("buy")

	// Verify Dave bought SVN
	tc.Assert().
		PrivateOwner("SVN", "DAVE").
		PrivateSoldFor("SVN", 20).
		PlayerCash("DAVE", 600-20).
		PriorityDeal("BRUCE") // Priority moves to Bruce

	// ============================================================================
	// PHASE 3: Keywood buys C&SL, cascade stops on D&H (multiple bids)
	// ============================================================================

	// Bruce passes
	tc.Execute("pass")

	// Keywood buys C&SL at face value ($40)
	// This triggers cascade: D&H has 2 bids, so PAUSE
	tc.Execute("buy")

	// Verify C&SL purchased
	tc.Assert().
		PrivateOwner("C&SL", "KEYWOOD").
		PrivateSoldFor("C&SL", 40).
		PlayerCash("KEYWOOD", 600-40). // C&SL purchased, C&A bid still committed
		PriorityDeal("GERALD")

	// D&H has multiple bids (Bruce $75, Gerald $80) - auction PAUSED
	tc.Assert().AuctionStatus("paused")

	// Resolve D&H - Gerald wins at $95
	tc.Execute("resolve GERALD 95")

	// Verify D&H resolved to Gerald
	tc.Assert().
		PrivateOwner("D&H", "GERALD").
		PrivateSoldFor("D&H", 95).
		PlayerCash("GERALD", 600-95) // Won D&H for 95

	// Verify Bruce got his bid back after being outbid
	tc.Assert().BidderCash("BRUCE", 0)

	// Auction still active, C&A has Keywood's $170 bid
	tc.Assert().AuctionStatus("active")
}

// TestAuctionCascadeWithMultipleBids tests cascade resolving multiple contiguous bids
func TestAuctionCascadeWithMultipleBids(t *stdtesting.T) {
	tc := testing.NewContext(t)

	// Set up 2 players (so turn cycles back to Alice after Bob bids)
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("set_order ALICE BOB")
	tc.Execute("start_auction")

	// Alice bids on C&SL ($40) - contiguous after SVN
	tc.Execute("bid 45 C&SL")

	// Bob bids on D&H ($70) - contiguous after C&SL
	tc.Execute("bid 75 D&H")

	// Alice buys SVN (cheapest) - turn cycled back to Alice
	tc.Execute("buy")

	// Verify cascade auto-resolves C&SL and D&H (single bids, contiguous, no gaps)
	// Then stops at M&H (no bids)
	tc.Assert().
		PrivateOwner("SVN", "ALICE").
		PrivateSoldFor("SVN", 20).
		PrivateOwner("C&SL", "ALICE").
		PrivateSoldFor("C&SL", 45).
		PrivateOwner("D&H", "BOB").
		PrivateSoldFor("D&H", 75).
		PrivateOwner("M&H", "") // Still available, cascade stopped here

	// Verify cash deductions
	// Alice: bought SVN ($20) and C&SL ($45), total $65
	// Bob: won D&H ($75)
	tc.Assert().
		PlayerCash("ALICE", 1000-20-45).
		PlayerCash("BOB", 1000-75)
}

// TestAuctionInternalAuction tests the internal auction mechanism for multiple bids
func TestAuctionInternalAuction(t *stdtesting.T) {
	t.Skip("TODO: Rewrite to match 1830 rules - bids cannot tie, must be $5 increments")
}

// TestAuctionCannotBidOnCheapest tests that bidding on cheapest is blocked
func TestAuctionCannotBidOnCheapest(t *stdtesting.T) {
	tc := testing.NewContext(t)

	tc.Execute("player Alice 1000")
	tc.Execute("set_order ALICE")
	tc.Execute("start_auction")

	// Try to bid on SVN (cheapest) - should fail
	tc.ExecuteSilent("bid 25 SVN")

	// SVN should still have no bids
	tc.Assert().PrivateOwner("SVN", "")
}

// TestAuctionMustBuyCheapest tests that non-cheapest cannot be bought at face
func TestAuctionMustBuyCheapest(t *stdtesting.T) {
	tc := testing.NewContext(t)

	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("set_order ALICE BOB")
	tc.Execute("start_auction")

	// Alice buys SVN (cheapest)
	tc.Execute("buy")

	// Bob tries to buy C&A at face value - should fail (must bid)
	// Actually, after Alice buys SVN, C&SL becomes cheapest and CAN be bought
	// So this should succeed
	tc.Execute("buy")

	tc.Assert().PrivateOwner("C&SL", "BOB")
}

// TestAuctionPassCountReset tests that pass count resets on actions
func TestAuctionPassCountReset(t *stdtesting.T) {
	tc := testing.NewContext(t)

	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("player Carol 1000")
	tc.Execute("set_order ALICE BOB CAROL")
	tc.Execute("start_auction")

	// Everyone passes
	tc.Execute("pass")
	tc.Execute("pass")
	tc.Execute("pass")

	// Pass count should have reset after all passed
	// Now Alice bids
	tc.Execute("bid 165 C&A")

	// Pass count should be 0 now
	if tc.State().Auction.PassCount != 0 {
		t.Errorf("Expected pass count 0, got %d", tc.State().Auction.PassCount)
	}
}

// TestAuctionEnd sets Priority Deal correctly
func TestAuctionEndPriorityDeal(t *stdtesting.T) {
	tc := testing.NewContext(t)

	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("set_order ALICE BOB")
	tc.Execute("start_auction")

	// Alice buys all privates (Bob passes on his turns)
	tc.Execute("buy")  // Alice buys
	tc.Execute("pass") // Bob passes
	tc.Execute("buy")
	tc.Execute("pass")
	tc.Execute("buy")
	tc.Execute("pass")
	tc.Execute("buy")
	tc.Execute("pass")
	tc.Execute("buy")
	tc.Execute("pass")
	tc.Execute("buy")

	// End auction
	tc.Execute("end_auction")

	// Priority Deal should be Bob (clockwise from Alice, the last buyer)
	tc.Assert().
		AuctionInactive().
		PriorityDeal("BOB")
}

// TestAuctionMinimumBid tests minimum bid requirements
func TestAuctionMinimumBid(t *stdtesting.T) {
	tc := testing.NewContext(t)

	tc.Execute("variant 1830")
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("set_order ALICE BOB")
	tc.Execute("start_auction")

	// Alice buys SVN
	tc.Execute("buy")

	// Bob buys C&SL (now cheapest)
	tc.Execute("buy")

	// Alice buys D&H (now cheapest)
	tc.Execute("buy")

	// After Alice buys D&H, M&H becomes cheapest
	// Turn goes to Bob, who can bid on higher companies like C&A
	// Bob tries to bid $155 on C&A (face value $160, not allowed - must be face+5)
	success := tc.ExecuteSilent("bid 155 C&A")
	if success {
		t.Error("Should not allow bid at face value")
	}

	// Bob bids $165 (minimum = face+5 for first bid)
	tc.Execute("bid 165 C&A")

	// Alice tries to bid $165 (same as Bob) - should FAIL, must bid higher
	success = tc.ExecuteSilent("bid 165 C&A")
	if success {
		t.Error("Should not allow tying a bid, must bid higher")
	}

	// Alice bids $170 to outbid Bob
	tc.Execute("bid 170 C&A")

	// Bob tries to bid $171 (less than minimum $175 = 170+5)
	success = tc.ExecuteSilent("bid 171 C&A")
	if success {
		t.Error("Should not allow bid below minimum")
	}

	// Bob bids $175 (minimum = previous+5)
	tc.Execute("bid 175 C&A")
}

// TestAuctionCommittedCash tests that cash is properly committed
func TestAuctionCommittedCash(t *stdtesting.T) {
	t.Skip("TODO: Rewrite - committed cash tracking has changed")
}

// TestAuctionCashReturnedOnOutbid tests cash returned when outbid
func TestAuctionCashReturnedOnOutbid(t *stdtesting.T) {
	t.Skip("TODO: Rewrite to use correct 1830 bidding rules")
}

// TestAuctionFullGameFromManual replicates the full example from the 1830 manual
func TestAuctionFullGameFromManual(t *stdtesting.T) {
	t.Skip("Covered by TestZipperAuctionManualExample in application package")
	tc := testing.NewContext(t)

	// Starting cash as per manual (implicitly $600 each based on final results)
	tc.Execute("player Gerald 600")
	tc.Execute("player Dave 600")
	tc.Execute("player Bruce 600")
	tc.Execute("player Keywood 600")
	tc.Execute("set_order GERALD DAVE BRUCE KEYWOOD")
	tc.Execute("start_auction")

	// Bidding phase from manual
	tc.Execute("bid 165 C&A")
	tc.Execute("bid 225 B&O")
	tc.Execute("bid 75 D&H")
	tc.Execute("bid 165 C&A") // Tied with Gerald (same amount)
	tc.Execute("bid 80 D&H")  // Outbids Bruce

	// Dave buys SVN for $20
	tc.Execute("buy")
	tc.Assert().
		PrivateOwner("SVN", "DAVE").
		PlayerCash("DAVE", 600-20).
		PriorityDeal("BRUCE")

	// Bruce passes
	tc.Execute("pass")

	// Keywood buys C&SL for $40
	// This triggers cascade:
	// - D&H: Gerald wins at $80 (single bid after outbidding Bruce)
	// - C&A: Tied bids trigger internal auction
	tc.Execute("buy")

	tc.Assert().
		PrivateOwner("C&SL", "KEYWOOD").
		PlayerCash("KEYWOOD", 600-40). // C&SL purchased, C&A bid still committed
		PrivateOwner("D&H", "GERALD").
		PlayerCash("GERALD", 600-80). // D&H won, C&A still in internal auction
		AuctionStatus("paused")

	// Internal auction for C&A
	// Gerald bids first (lowest original bid)
	tc.Execute("bid 175 C&A")
	tc.Execute("bid 200 C&A")
	tc.Execute("bid 205 C&A")
	tc.Execute("bid 210 C&A")
	tc.Execute("pass") // Gerald passes

	// Keywood wins C&A at $210, gets free PRR certificate
	tc.Assert().
		PrivateOwner("C&A", "KEYWOOD").
		PrivateSoldFor("C&A", 210).
		PlayerCash("KEYWOOD", 600-40-210). // C&SL $40 + C&A $210
		AuctionStatus("active")

	// Since Keywood won the internal auction, Gerald is next
	// Gerald buys M&H for $110
	tc.Execute("buy")
	tc.Assert().
		PrivateOwner("M&H", "GERALD").
		PrivateSoldFor("M&H", 110).
		PlayerCash("GERALD", 600-80-110). // D&H $80 + M&H $110
		PriorityDeal("DAVE")

	// Dave buys C&SL (now cheapest after M&H was bought), triggering cascade
	// B&O has one bid (Dave at $225), so it auto-resolves
	tc.Execute("buy")

	tc.Assert().
		PrivateOwner("B&O", "DAVE").
		PrivateSoldFor("B&O", 225).
		PlayerCash("DAVE", 600-20-225) // SVN $20 + B&O $225

	// End auction
	tc.Execute("end_auction")

	// Verify final state:
	// Gerald: $410, D&H, M&H (600-80-110=410)
	// Dave: $355, B&O, SVN, Priority Deal (600-20-225=355)
	// Bruce: $600 (no privates - he passed)
	// Keywood: $350, C&A, C&SL (600-40-210=350)
	tc.Assert().
		PlayerCash("GERALD", 410).
		PlayerCash("DAVE", 355).
		PlayerCash("BRUCE", 600). // Bruce didn't buy anything
		PlayerCash("KEYWOOD", 350).
		PriorityDeal("DAVE")
}

// TestAuctionVariant1830 tests that 1830 privates are loaded correctly
func TestAuctionVariant1830(t *stdtesting.T) {
	tc := testing.NewContext(t)

	tc.Execute("variant 1830")
	tc.Execute("player Alice 1000")
	tc.Execute("set_order ALICE")
	tc.Execute("start_auction")

	// Verify all 6 1830 privates exist with correct face values
	auction := tc.State().Auction
	if auction == nil {
		t.Fatal("Auction not started")
	}

	expected := map[string]int{
		"SVN":  20,
		"C&SL": 40,
		"D&H":  70,
		"M&H":  110,
		"C&A":  160,
		"B&O":  220,
	}

	if len(auction.Companies) != 6 {
		t.Errorf("Expected 6 privates, got %d", len(auction.Companies))
	}

	for _, c := range auction.Companies {
		expectedValue, exists := expected[c.Name]
		if !exists {
			t.Errorf("Unexpected private company: %s", c.Name)
			continue
		}
		if c.FaceValue != expectedValue {
			t.Errorf("Expected %s face value %d, got %d", c.Name, expectedValue, c.FaceValue)
		}
	}
}

// TestAuctionNoTurnOrderFails tests that auction requires turn order
func TestAuctionNoTurnOrderFails(t *stdtesting.T) {
	tc := testing.NewContext(t)

	tc.Execute("player Alice 1000")

	// Try to start auction without turn order
	success := tc.ExecuteSilent("start_auction")
	if success {
		t.Error("Should not allow auction without turn order")
	}
}

// TestAuctionResolveCommand tests manual resolve command
func TestAuctionResolveCommand(t *stdtesting.T) {
	t.Skip("TODO: Rewrite to use correct cascade behavior")
}
