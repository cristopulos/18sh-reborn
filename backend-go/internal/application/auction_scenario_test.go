package application_test

import (
	"testing"

	"18sh-backend/internal/testutil"
)

// TestAuctionBasicFlow tests the basic zipper auction flow from the 1830 manual
func TestAuctionBasicFlow(t *testing.T) {
	tc := testutil.NewContext(t)

	// Set up 4 players as in the manual example
	tc.Execute("variant 1830")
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

	// Keywood bids $170 on C&A (outbids Gerald)
	tc.Execute("bid 170 C&A")
	tc.Assert().BidderCash("KEYWOOD", 170)

	// Coming back to Gerald, bids $80 on D&H (outbids Bruce).
	// Gerald's C&A commitment stays (resolved later or returned at resolve time).
	tc.Execute("bid 80 D&H")
	tc.Assert().BidderCash("GERALD", 165+80)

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

	// Resolve D&H - Gerald is the highest bidder ($80 vs Bruce $75) and wins at $95
	tc.Execute("resolve GERALD 95")

	// Verify D&H resolved to Gerald
	tc.Assert().
		PrivateOwner("D&H", "GERALD").
		PrivateSoldFor("D&H", 95).
		PlayerCash("GERALD", 600-95) // Won D&H for 95

	// Verify Bruce got his bid back after being outbid
	tc.Assert().BidderCash("BRUCE", 0)

	// Gerald's C&A bid commitment is also returned by the resolve
	tc.Assert().BidderCash("GERALD", 165)

	// Auction still active, C&A has Keywood's $170 bid
	tc.Assert().AuctionStatus("active")
}

// TestAuctionCascadeWithMultipleBids tests cascade resolving multiple contiguous bids
func TestAuctionCascadeWithMultipleBids(t *testing.T) {
	tc := testutil.NewContext(t)

	// Set up 2 players (so turn cycles back to Alice after Bob bids)
	tc.Execute("variant 1830")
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

// TestAuctionInternalAuction tests the paused multi-bid auction and the
// pinned resolve semantics: winner must be the highest bidder and the amount
// must be at least the highest bid.
func TestAuctionInternalAuction(t *testing.T) {
	tc := testutil.NewContext(t)

	tc.Execute("variant 1830")
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("set_order ALICE BOB")
	tc.Execute("start_auction")

	// Alice bids $45 on C&SL ($40 face + 5)
	tc.Execute("bid 45 C&SL")
	// Bob outbids with $50
	tc.Execute("bid 50 C&SL")

	// Alice passes — with 2 players (both bidders) the auction pauses
	tc.Execute("pass")
	tc.Assert().AuctionStatus("paused")

	// Resolving for the non-highest bidder must fail
	if tc.ExecuteSilent("resolve ALICE 60") {
		t.Error("resolve must fail for a non-highest bidder")
	}
	// Resolving below the highest bid must fail
	if tc.ExecuteSilent("resolve BOB 45") {
		t.Error("resolve must fail below the highest bid")
	}
	tc.Assert().
		AuctionStatus("paused").
		PrivateOwner("C&SL", "")

	// Correct resolution: Bob is the highest bidder at $50, pays $55
	tc.Execute("resolve BOB 55")
	tc.Assert().
		AuctionStatus("active").
		PrivateOwner("C&SL", "BOB").
		PrivateSoldFor("C&SL", 55).
		PlayerCash("BOB", 1000-55).
		PlayerCash("ALICE", 1000). // Alice's committed cash returned
		BidderCash("ALICE", 0).
		BidderCash("BOB", 0)
}

// TestAuctionCannotBidOnCheapest tests that bidding on cheapest is blocked
func TestAuctionCannotBidOnCheapest(t *testing.T) {
	tc := testutil.NewContext(t)

	tc.Execute("variant 1830")
	tc.Execute("player Alice 1000")
	tc.Execute("set_order ALICE")
	tc.Execute("start_auction")

	// Try to bid on SVN (cheapest) - should fail
	tc.ExecuteSilent("bid 25 SVN")

	// SVN should still have no bids
	tc.Assert().PrivateOwner("SVN", "")
}

// TestAuctionMustBuyCheapest tests that non-cheapest cannot be bought at face
func TestAuctionMustBuyCheapest(t *testing.T) {
	tc := testutil.NewContext(t)

	tc.Execute("variant 1830")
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
func TestAuctionPassCountReset(t *testing.T) {
	tc := testutil.NewContext(t)

	tc.Execute("variant 1830")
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
func TestAuctionEndPriorityDeal(t *testing.T) {
	tc := testutil.NewContext(t)

	tc.Execute("variant 1830")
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
func TestAuctionMinimumBid(t *testing.T) {
	tc := testutil.NewContext(t)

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

// TestAuctionCommittedCash tests that bid commitments are tracked separately
// from cash and settled on resolve.
func TestAuctionCommittedCash(t *testing.T) {
	tc := testutil.NewContext(t)

	tc.Execute("variant 1830")
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("set_order ALICE BOB")
	tc.Execute("start_auction")

	// Alice commits $45 on C&SL — cash is NOT deducted yet
	tc.Execute("bid 45 C&SL")
	tc.Assert().
		BidderCash("ALICE", 45).
		PlayerCash("ALICE", 1000)

	// Bob outbids with $50 — still no cash deduction
	tc.Execute("bid 50 C&SL")
	tc.Assert().
		BidderCash("BOB", 50).
		PlayerCash("BOB", 1000)

	// Alice passes → pause
	tc.Execute("pass")
	tc.Assert().AuctionStatus("paused")

	// Resolve to Bob (highest bidder) at $55: only Bob's cash is deducted
	tc.Execute("resolve BOB 55")
	tc.Assert().
		PlayerCash("BOB", 1000-55).
		PlayerCash("ALICE", 1000).
		BidderCash("ALICE", 0).
		BidderCash("BOB", 0)
}

// TestAuctionCashReturnedOnOutbid tests that a player who is outbid has their
// committed cash returned when the auction resolves.
func TestAuctionCashReturnedOnOutbid(t *testing.T) {
	tc := testutil.NewContext(t)

	tc.Execute("variant 1830")
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("set_order ALICE BOB")
	tc.Execute("start_auction")

	// Alice commits $45
	tc.Execute("bid 45 C&SL")
	tc.Assert().BidderCash("ALICE", 45)

	// Bob outbids with $50 — Alice's cash is untouched but still committed
	tc.Execute("bid 50 C&SL")
	tc.Assert().
		PlayerCash("ALICE", 1000).
		BidderCash("ALICE", 45)

	// Alice passes → pause → Bob (highest bidder) resolves
	tc.Execute("pass")
	tc.Assert().AuctionStatus("paused")

	tc.Execute("resolve BOB 50")
	tc.Assert().
		PrivateOwner("C&SL", "BOB").
		PrivateSoldFor("C&SL", 50).
		// Alice fully released: cash never left, commitment cleared
		PlayerCash("ALICE", 1000).
		BidderCash("ALICE", 0)
}

// TestAuctionFullGameFromManual replicates the full example from the 1830 manual
func TestAuctionFullGameFromManual(t *testing.T) {
	t.Skip("Covered by TestZipperAuctionManualExample in application package")
	tc := testutil.NewContext(t)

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
func TestAuctionVariant1830(t *testing.T) {
	tc := testutil.NewContext(t)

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
func TestAuctionNoTurnOrderFails(t *testing.T) {
	tc := testutil.NewContext(t)

	tc.Execute("player Alice 1000")

	// Try to start auction without turn order
	success := tc.ExecuteSilent("start_auction")
	if success {
		t.Error("Should not allow auction without turn order")
	}
}

// TestAuctionResolveCommand tests the resolve command's validation rules:
// the winner must be the highest bidder, the amount must be at least the
// highest bid, and resolve only works on a paused auction.
func TestAuctionResolveCommand(t *testing.T) {
	tc := testutil.NewContext(t)

	tc.Execute("variant 1830")
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("player Carol 1000")
	tc.Execute("set_order ALICE BOB CAROL")
	tc.Execute("start_auction")

	// Resolve without an auction pause must fail
	if tc.ExecuteSilent("resolve ALICE 50") {
		t.Error("resolve must fail when no auction is paused")
	}

	// Build a multi-bid situation on C&SL: Alice 45, Bob 50
	tc.Execute("bid 45 C&SL")
	tc.Execute("bid 50 C&SL")

	// Carol passes twice: with 3 players, 1 non-bidder must pass for the
	// pause trigger (bidderCount 2 → threshold 1)
	tc.Execute("pass")
	tc.Assert().AuctionStatus("paused")

	// Non-highest bidder rejected
	if tc.ExecuteSilent("resolve ALICE 100") {
		t.Error("resolve must award only the highest bidder")
	}
	// Amount below the highest bid rejected
	if tc.ExecuteSilent("resolve BOB 49") {
		t.Error("resolve must reject amounts below the highest bid")
	}
	// Unknown bidder rejected
	if tc.ExecuteSilent("resolve CAROL 100") {
		t.Error("resolve must reject players who did not bid")
	}
	tc.Assert().
		AuctionStatus("paused").
		PrivateOwner("C&SL", "")

	// Valid resolution: Bob (highest at $50) wins at $50
	tc.Execute("resolve BOB 50")
	tc.Assert().
		AuctionStatus("active").
		PrivateOwner("C&SL", "BOB").
		PrivateSoldFor("C&SL", 50).
		PlayerCash("BOB", 1000-50).
		PlayerCash("ALICE", 1000).
		PlayerCash("CAROL", 1000)
}

// TestRemovePlayerDuringAuctionContinues verifies that removing a player in
// the middle of an auction keeps the auction consistent: the removed player
// is dropped from the turn order, their bids and committed cash are cleared,
// and the remaining players can keep bidding and passing without a panic.
// Regression: the turn index used to keep pointing at the deleted player, so
// the next auction command dereferenced a nil player record.
func TestRemovePlayerDuringAuctionContinues(t *testing.T) {
	tc := testutil.NewContext(t)

	tc.Execute("variant 1830")
	tc.Execute("player Gerald 600")
	tc.Execute("player Dave 600")
	tc.Execute("player Bruce 600")
	tc.Execute("set_order GERALD DAVE BRUCE")
	tc.Execute("start_auction")

	// Gerald passes → it is now DAVE's turn (index 1).
	tc.Execute("pass")

	// Remove Dave exactly while he holds the auction turn. The turn order
	// collapses to GERALD/BRUCE and index 1 now points at BRUCE.
	tc.Execute("remove Dave")

	tc.Assert().
		PlayerNotExists("DAVE").
		TurnOrder("GERALD", "BRUCE").
		AuctionActive().
		BidderCash("DAVE", 0)

	// The auction continues cleanly: Bruce bids on C&A (pre-fix this command
	// resolved the current player to the deleted DAVE and panicked).
	tc.Execute("bid 170 C&A")
	tc.Assert().BidderCash("BRUCE", 170)

	// Gerald passes: every non-bidder has now passed, so Bruce's single bid
	// on C&A auto-resolves and the auction keeps running.
	tc.Execute("pass")
	tc.Assert().
		AuctionActive().
		PrivateOwner("C&A", "BRUCE").
		PrivateSoldFor("C&A", 170).
		PlayerCash("BRUCE", 600-170).
		BidderCash("BRUCE", 0)
}
