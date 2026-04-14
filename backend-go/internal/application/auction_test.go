package application

import (
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"
	"os"
	"strings"
	"testing"
)

func setupTestService(t *testing.T) *GameService {
	t.Helper()

	// Create temp directory for test data
	tmpDir, err := os.MkdirTemp("", "auction-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	repo := persistence.NewRepository(tmpDir)
	service := NewGameService("test-auction", "1830", repo)

	// Add some test players
	service.Execute(&game.Command{
		Type: game.CmdAddPlayer,
		Params: map[string]interface{}{
			"name": "ALICE",
			"cash": 500,
		},
	})
	service.Execute(&game.Command{
		Type: game.CmdAddPlayer,
		Params: map[string]interface{}{
			"name": "BOB",
			"cash": 500,
		},
	})
	service.Execute(&game.Command{
		Type: game.CmdAddPlayer,
		Params: map[string]interface{}{
			"name": "CAROL",
			"cash": 500,
		},
	})

	return service
}

func TestSetOrder(t *testing.T) {
	service := setupTestService(t)

	tests := []struct {
		name    string
		order   []string
		wantErr bool
		wantMsg string
	}{
		{
			name:    "valid order",
			order:   []string{"ALICE", "BOB", "CAROL"},
			wantErr: false,
			wantMsg: "Turn order set: ALICE → BOB → CAROL",
		},
		{
			name:    "unknown player",
			order:   []string{"ALICE", "UNKNOWN", "CAROL"},
			wantErr: true,
			wantMsg: "Player UNKNOWN not found",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := service.Execute(&game.Command{
				Type: game.CmdSetOrder,
				Params: map[string]interface{}{
					"order": tt.order,
				},
			})

			if tt.wantErr && result.Success {
				t.Errorf("Expected error but got success")
			}
			if !tt.wantErr && !result.Success {
				t.Errorf("Expected success but got error: %s", result.Message)
			}
			if result.Message != tt.wantMsg && !tt.wantErr {
				t.Errorf("Expected message %q, got %q", tt.wantMsg, result.Message)
			}
		})
	}
}

func TestStartAuction(t *testing.T) {
	service := setupTestService(t)

	tests := []struct {
		name       string
		setup      func()
		wantErr    bool
		wantMsg    string
		wantActive bool
	}{
		{
			name:       "no turn order set",
			setup:      func() {},
			wantErr:    true,
			wantMsg:    "Turn order not set",
			wantActive: false,
		},
		{
			name: "valid start",
			setup: func() {
				service.Execute(&game.Command{
					Type: game.CmdSetOrder,
					Params: map[string]interface{}{
						"order": []string{"ALICE", "BOB", "CAROL"},
					},
				})
			},
			wantErr:    false,
			wantMsg:    "Auction started",
			wantActive: true,
		},
		{
			name: "auction already in progress",
			setup: func() {
				service.Execute(&game.Command{
					Type: game.CmdSetOrder,
					Params: map[string]interface{}{
						"order": []string{"ALICE", "BOB", "CAROL"},
					},
				})
				service.Execute(&game.Command{
					Type:   game.CmdStartAuction,
					Params: map[string]interface{}{},
				})
			},
			wantErr:    true,
			wantMsg:    "Auction already in progress",
			wantActive: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Reset service for each test
			service = setupTestService(t)
			tt.setup()

			result := service.Execute(&game.Command{
				Type:   game.CmdStartAuction,
				Params: map[string]interface{}{},
			})

			if tt.wantErr && result.Success {
				t.Errorf("Expected error but got success")
			}
			if !tt.wantErr && !result.Success {
				t.Errorf("Expected success but got error: %s", result.Message)
			}
			if !tt.wantErr && service.state.Auction == nil {
				t.Error("Expected auction to be created")
			}
		})
	}
}

func TestBuyPrivate(t *testing.T) {
	service := setupTestService(t)

	// Setup
	service.Execute(&game.Command{
		Type: game.CmdSetOrder,
		Params: map[string]interface{}{
			"order": []string{"ALICE", "BOB", "CAROL"},
		},
	})
	service.Execute(&game.Command{
		Type:   game.CmdStartAuction,
		Params: map[string]interface{}{},
	})

	// Get initial cash
	aliceInitialCash := service.state.Players["ALICE"].Cash

	result := service.Execute(&game.Command{
		Type:   game.CmdBuyPrivate,
		Params: map[string]interface{}{},
	})

	if !result.Success {
		t.Errorf("Expected success but got error: %s", result.Message)
	}

	// Check cash deducted
	alice := service.state.Players["ALICE"]
	expectedCash := aliceInitialCash - 20 // SVN face value is 20
	if alice.Cash != expectedCash {
		t.Errorf("Expected ALICE cash %d, got %d", expectedCash, alice.Cash)
	}

	// Check income added (SVN revenue is $5)
	if alice.Income != 5 {
		t.Errorf("Expected ALICE income $5, got $%d", alice.Income)
	}

	// Check company marked as sold
	svn := service.state.Auction.GetCompany("SVN")
	if svn.Owner != "ALICE" {
		t.Errorf("Expected SVN owner ALICE, got %s", svn.Owner)
	}
}

func TestBuyPrivateInsufficientCash(t *testing.T) {
	service := setupTestService(t)

	// Give Alice only $10
	service.state.Players["ALICE"].Cash = 10

	// Setup
	service.Execute(&game.Command{
		Type: game.CmdSetOrder,
		Params: map[string]interface{}{
			"order": []string{"ALICE", "BOB", "CAROL"},
		},
	})
	service.Execute(&game.Command{
		Type:   game.CmdStartAuction,
		Params: map[string]interface{}{},
	})

	result := service.Execute(&game.Command{
		Type:   game.CmdBuyPrivate,
		Params: map[string]interface{}{},
	})

	if result.Success {
		t.Error("Expected error for insufficient cash but got success")
	}
}

func TestBidPrivate(t *testing.T) {
	service := setupTestService(t)

	// Setup
	service.Execute(&game.Command{
		Type: game.CmdSetOrder,
		Params: map[string]interface{}{
			"order": []string{"ALICE", "BOB", "CAROL"},
		},
	})
	service.Execute(&game.Command{
		Type:   game.CmdStartAuction,
		Params: map[string]interface{}{},
	})

	tests := []struct {
		name    string
		player  string
		company string
		amount  int
		wantErr bool
		wantMsg string
	}{
		{
			name:    "valid bid on non-cheapest",
			player:  "ALICE",
			company: "C&SL", // C&SL face is $40
			amount:  45,     // min bid is $45
			wantErr: false,
			wantMsg: "ALICE bids $45",
		},
		{
			name:    "below minimum",
			player:  "ALICE",
			company: "C&SL",
			amount:  42,
			wantErr: true,
			wantMsg: "Minimum bid",
		},
		{
			name:    "wrong turn",
			player:  "BOB", // It's ALICE's turn
			company: "C&SL",
			amount:  45,
			wantErr: true,
			wantMsg: "Not",
		},
		{
			name:    "cannot bid on cheapest",
			player:  "ALICE",
			company: "SVN", // SVN is cheapest ($20)
			amount:  25,
			wantErr: true,
			wantMsg: "Cannot bid on cheapest",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := service.Execute(&game.Command{
				Type: game.CmdBidPrivate,
				Params: map[string]interface{}{
					"player":  tt.player,
					"amount":  tt.amount,
					"company": tt.company,
				},
			})

			if tt.wantErr && result.Success {
				t.Errorf("Expected error but got success")
			}
			if !tt.wantErr && !result.Success {
				t.Errorf("Expected success but got error: %s", result.Message)
			}
		})
	}
}

func TestPassAuctionAutoResolve(t *testing.T) {
	service := setupTestService(t)

	// Setup auction
	service.Execute(&game.Command{
		Type: game.CmdSetOrder,
		Params: map[string]interface{}{
			"order": []string{"ALICE", "BOB", "CAROL"},
		},
	})
	service.Execute(&game.Command{
		Type:   game.CmdStartAuction,
		Params: map[string]interface{}{},
	})

	// SVN is cheapest, can't bid on it. ALICE bids on C&SL (non-cheapest)
	service.Execute(&game.Command{
		Type: game.CmdBidPrivate,
		Params: map[string]interface{}{
			"player":  "ALICE",
			"amount":  45,
			"company": "C&SL", // C&SL is $40, not cheapest (SVN is $20)
		},
	})

	// BOB and CAROL pass
	service.Execute(&game.Command{
		Type:   game.CmdPassAuction,
		Params: map[string]interface{}{},
	})

	result := service.Execute(&game.Command{
		Type:   game.CmdPassAuction,
		Params: map[string]interface{}{},
	})

	// Should auto-resolve with ALICE winning C&SL
	if !result.Success {
		t.Errorf("Expected success but got error: %s", result.Message)
	}

	csl := service.state.Auction.GetCompany("C&SL")
	if csl.Owner != "ALICE" {
		t.Errorf("Expected ALICE to win C&SL, got %s", csl.Owner)
	}

	if csl.SoldFor != 45 {
		t.Errorf("Expected sold for 45, got %d", csl.SoldFor)
	}
}

func TestPassAuctionPauseOnMultiBid(t *testing.T) {
	service := setupTestService(t)

	// Setup auction
	service.Execute(&game.Command{
		Type: game.CmdSetOrder,
		Params: map[string]interface{}{
			"order": []string{"ALICE", "BOB", "CAROL"},
		},
	})
	service.Execute(&game.Command{
		Type:   game.CmdStartAuction,
		Params: map[string]interface{}{},
	})

	// Bid on non-cheapest company (C&SL $40)
	service.Execute(&game.Command{
		Type: game.CmdBidPrivate,
		Params: map[string]interface{}{
			"player":  "ALICE",
			"amount":  45,
			"company": "C&SL",
		},
	})

	// BOB bids on same company
	service.Execute(&game.Command{
		Type: game.CmdBidPrivate,
		Params: map[string]interface{}{
			"player":  "BOB",
			"amount":  50,
			"company": "C&SL",
		},
	})

	// CAROL passes
	result := service.Execute(&game.Command{
		Type:   game.CmdPassAuction,
		Params: map[string]interface{}{},
	})

	// Should pause auction due to multiple bids
	if !result.Success {
		t.Errorf("Expected success but got error: %s", result.Message)
	}

	if service.state.Auction.Status != game.AuctionPaused {
		t.Errorf("Expected auction to be paused, got %s", service.state.Auction.Status)
	}

	if service.state.Auction.StatusMessage == "" {
		t.Error("Expected status message for paused auction")
	}
}

func TestResolveAuction(t *testing.T) {
	service := setupTestService(t)

	// Setup paused auction with multiple bids on non-cheapest company
	service.Execute(&game.Command{
		Type: game.CmdSetOrder,
		Params: map[string]interface{}{
			"order": []string{"ALICE", "BOB", "CAROL"},
		},
	})
	service.Execute(&game.Command{
		Type:   game.CmdStartAuction,
		Params: map[string]interface{}{},
	})

	// Create multi-bid situation on C&SL (non-cheapest)
	service.Execute(&game.Command{
		Type: game.CmdBidPrivate,
		Params: map[string]interface{}{
			"player":  "ALICE",
			"amount":  45,
			"company": "C&SL",
		},
	})
	service.Execute(&game.Command{
		Type: game.CmdBidPrivate,
		Params: map[string]interface{}{
			"player":  "BOB",
			"amount":  50,
			"company": "C&SL",
		},
	})
	service.Execute(&game.Command{
		Type:   game.CmdPassAuction,
		Params: map[string]interface{}{},
	})

	// Get cash before resolution
	bobCashBefore := service.state.Players["BOB"].Cash
	aliceCashBefore := service.state.Players["ALICE"].Cash

	// Resolve auction - BOB wins
	result := service.Execute(&game.Command{
		Type: game.CmdResolveAuction,
		Params: map[string]interface{}{
			"company": "C&SL",
			"player":  "BOB",
			"amount":  55,
		},
	})

	if !result.Success {
		t.Errorf("Expected success but got error: %s", result.Message)
	}

	// Check BOB paid correct amount (50 committed + 5 additional = 55)
	bob := service.state.Players["BOB"]
	expectedBobCash := bobCashBefore - 55
	if bob.Cash != expectedBobCash {
		t.Errorf("Expected BOB cash %d, got %d", expectedBobCash, bob.Cash)
	}

	// Check ALICE's cash unchanged (cash was never deducted, only tracked in BidderCash)
	alice := service.state.Players["ALICE"]
	if alice.Cash != aliceCashBefore {
		t.Errorf("Expected ALICE cash %d, got %d", aliceCashBefore, alice.Cash)
	}

	// Check auction resumed
	if service.state.Auction.Status != game.AuctionActive {
		t.Errorf("Expected auction to be active, got %s", service.state.Auction.Status)
	}
}

func TestEndAuction(t *testing.T) {
	service := setupTestService(t)

	// Give ALICE enough cash to buy all privates (total $620)
	service.state.Players["ALICE"].Cash = 700

	// Setup with single player so they can buy all companies
	service.Execute(&game.Command{
		Type: game.CmdSetOrder,
		Params: map[string]interface{}{
			"order": []string{"ALICE"},
		},
	})
	service.Execute(&game.Command{
		Type:   game.CmdStartAuction,
		Params: map[string]interface{}{},
	})

	// Buy all companies at face value
	companies := []string{"SVN", "C&SL", "D&H", "M&H", "C&A", "B&O"}
	for range companies {
		service.Execute(&game.Command{
			Type:   game.CmdBuyPrivate,
			Params: map[string]interface{}{},
		})
	}

	result := service.Execute(&game.Command{
		Type:   game.CmdEndAuction,
		Params: map[string]interface{}{},
	})

	if !result.Success {
		t.Errorf("Expected success but got error: %s", result.Message)
	}

	if service.state.Auction.Status != game.AuctionComplete {
		t.Errorf("Expected auction status complete, got %s", service.state.Auction.Status)
	}
}

func TestEndAuctionWithUnprocessedCompanies(t *testing.T) {
	service := setupTestService(t)

	// Setup auction but don't process all companies
	service.Execute(&game.Command{
		Type: game.CmdSetOrder,
		Params: map[string]interface{}{
			"order": []string{"ALICE", "BOB", "CAROL"},
		},
	})
	service.Execute(&game.Command{
		Type:   game.CmdStartAuction,
		Params: map[string]interface{}{},
	})

	result := service.Execute(&game.Command{
		Type:   game.CmdEndAuction,
		Params: map[string]interface{}{},
	})

	if result.Success {
		t.Error("Expected error for unprocessed companies but got success")
	}
}

// TestZipperAuctionManualExample tests the complete auction sequence from the 1830 manual
// Based on the example: Gerald (priority), Dave, Bruce, Keywood in clockwise order
// Starting cash: Gerald $500, Dave $600, Bruce $600, Keywood $600
//
// Company name mapping:
//
//	SV  → SVN ($20)
//	CS  → C&SL ($40)
//	DH  → D&H ($70)
//	MH  → M&H ($110)
//	CA  → C&A ($160)
//	BO  → B&O ($220)
//
// Expected final state per manual:
//
//	Gerald:  M&H,  $390
//	Dave:    B&O, SVN, $355
//	Bruce:   D&H, $505
//	Keywood: C&A, C&SL, $350
//	Priority Deal: Dave
func TestZipperAuctionManualExample(t *testing.T) {
	// Create temp directory for test data
	tmpDir, err := os.MkdirTemp("", "manual-example-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	repo := persistence.NewRepository(tmpDir)
	service := NewGameService("manual-test", "1830", repo)

	// Setup: 4 players with manual's starting cash
	players := []struct {
		name string
		cash int
	}{
		{"GERALD", 500}, // Priority Deal
		{"DAVE", 600},
		{"BRUCE", 600},
		{"KEYWOOD", 600},
	}

	for _, p := range players {
		service.Execute(&game.Command{
			Type: game.CmdAddPlayer,
			Params: map[string]interface{}{
				"name": p.name,
				"cash": p.cash,
			},
		})
	}

	// Set clockwise turn order: Gerald → Dave → Bruce → Keywood
	service.Execute(&game.Command{
		Type: game.CmdSetOrder,
		Params: map[string]interface{}{
			"order": []string{"GERALD", "DAVE", "BRUCE", "KEYWOOD"},
		},
	})

	// Verify Priority Deal starts with Gerald
	if service.state.PriorityDeal != "GERALD" {
		t.Errorf("Expected Priority Deal GERALD, got %s", service.state.PriorityDeal)
	}

	// Start auction
	service.Execute(&game.Command{
		Type:   game.CmdStartAuction,
		Params: map[string]interface{}{},
	})

	// ============================================
	// Phase 1: External bidding round (all 4 players bid)
	// ============================================

	// Gerald bids $165 on C&A (C&A face $160, min bid $165)
	result := service.Execute(&game.Command{
		Type: game.CmdBidPrivate,
		Params: map[string]interface{}{
			"player":  "GERALD",
			"amount":  165,
			"company": "C&A",
		},
	})
	if !result.Success {
		t.Errorf("Step 1 failed: Gerald bid C&A $165: %s", result.Message)
	}
	cnaBids := service.state.Auction.Bids["C&A"]
	if len(cnaBids) != 1 || cnaBids[0].Player != "GERALD" || cnaBids[0].Amount != 165 {
		t.Errorf("Step 1: Expected C&A bid GERALD $165, got %+v", cnaBids)
	}

	// Dave bids $225 on B&O (B&O face $220, min bid $225)
	result = service.Execute(&game.Command{
		Type: game.CmdBidPrivate,
		Params: map[string]interface{}{
			"player":  "DAVE",
			"amount":  225,
			"company": "B&O",
		},
	})
	if !result.Success {
		t.Errorf("Step 2 failed: Dave bid B&O $225: %s", result.Message)
	}

	// Bruce bids $75 on D&H (D&H face $70, min bid $75)
	result = service.Execute(&game.Command{
		Type: game.CmdBidPrivate,
		Params: map[string]interface{}{
			"player":  "BRUCE",
			"amount":  75,
			"company": "D&H",
		},
	})
	if !result.Success {
		t.Errorf("Step 3 failed: Bruce bid D&H $75: %s", result.Message)
	}

	// Keywood bids $170 on C&A (C&A now has GERALD $165, so min $170)
	result = service.Execute(&game.Command{
		Type: game.CmdBidPrivate,
		Params: map[string]interface{}{
			"player":  "KEYWOOD",
			"amount":  170,
			"company": "C&A",
		},
	})
	if !result.Success {
		t.Errorf("Step 4 failed: Keywood bid C&A $170: %s", result.Message)
	}
	cnaBids = service.state.Auction.Bids["C&A"]
	if len(cnaBids) != 2 {
		t.Errorf("Step 4: Expected 2 bids on C&A, got %d", len(cnaBids))
	}

	// ============================================
	// Phase 2: Gerald bids on D&H (creating 2-bid situation)
	// ============================================

	// Gerald bids $80 on D&H (D&H has BRUCE $75, so min $80)
	result = service.Execute(&game.Command{
		Type: game.CmdBidPrivate,
		Params: map[string]interface{}{
			"player":  "GERALD",
			"amount":  80,
			"company": "D&H",
		},
	})
	if !result.Success {
		t.Errorf("Step 5 failed: Gerald bid D&H $80: %s", result.Message)
	}
	dhBids := service.state.Auction.Bids["D&H"]
	if len(dhBids) != 2 {
		t.Errorf("Step 5: Expected 2 bids on D&H, got %d", len(dhBids))
	}

	// ============================================
	// Phase 3: Dave buys SVN, cascade stops at C&SL (no bids)
	// ============================================

	// Current turn should be Dave
	if service.state.TurnOrder[service.state.Auction.TurnIndex] != "DAVE" {
		t.Errorf("Expected DAVE's turn, got %s", service.state.TurnOrder[service.state.Auction.TurnIndex])
	}

	// Dave buys SVN ($20) — cheapest with no bids
	result = service.Execute(&game.Command{
		Type:   game.CmdBuyPrivate,
		Params: map[string]interface{}{},
	})
	if !result.Success {
		t.Errorf("Step 6 failed: Dave buy SVN: %s", result.Message)
	}

	// SVN sold to Dave
	svn := service.state.Auction.GetCompany("SVN")
	if svn.Owner != "DAVE" || svn.SoldFor != 20 {
		t.Errorf("Step 6: SVN should be DAVE's for $20, got %s for $%d", svn.Owner, svn.SoldFor)
	}

	// CRITICAL: B&O should NOT be auto-resolved (cascade stops at C&SL with no bids)
	bo := service.state.Auction.GetCompany("B&O")
	if bo.Owner != "" {
		t.Errorf("Step 6: B&O should NOT be resolved yet (cascade stopped), got owner %s", bo.Owner)
	}
	if len(service.state.Auction.Bids["B&O"]) != 1 {
		t.Errorf("Step 6: B&O should still have Dave's $225 bid")
	}

	// Priority passes clockwise to Bruce (Dave's right)
	if service.state.PriorityDeal != "BRUCE" {
		t.Errorf("Step 6: Priority should be BRUCE, got %s", service.state.PriorityDeal)
	}

	// ============================================
	// Phase 4: Bruce passes, Keywood buys C&SL
	// ============================================

	// Bruce passes
	result = service.Execute(&game.Command{
		Type:   game.CmdPassAuction,
		Params: map[string]interface{}{},
	})
	if !result.Success {
		t.Errorf("Step 7 failed: Bruce pass: %s", result.Message)
	}

	// Current turn should be Keywood
	if service.state.TurnOrder[service.state.Auction.TurnIndex] != "KEYWOOD" {
		t.Errorf("Expected KEYWOOD's turn after Bruce passes")
	}

	// Keywood buys C&SL ($40) — now cheapest with no bids
	result = service.Execute(&game.Command{
		Type:   game.CmdBuyPrivate,
		Params: map[string]interface{}{},
	})
	if !result.Success {
		t.Errorf("Step 8 failed: Keywood buy C&SL: %s", result.Message)
	}

	// C&SL sold to Keywood
	csl := service.state.Auction.GetCompany("C&SL")
	if csl.Owner != "KEYWOOD" || csl.SoldFor != 40 {
		t.Errorf("Step 8: C&SL should be KEYWOOD's for $40, got %s for $%d", csl.Owner, csl.SoldFor)
	}

	// Cascade: D&H has 2 bids → PAUSE
	// Cascade: C&A has 2 bids → PAUSE
	// Cascade: M&H has no bids → STOP
	if service.state.Auction.Status != game.AuctionPaused {
		t.Errorf("Step 8: Auction should be PAUSED due to D&H/C&A multiple bids")
	}
	if !strings.Contains(service.state.Auction.StatusMessage, "D&H") {
		t.Errorf("Step 8: Status message should mention D&H, got: %s", service.state.Auction.StatusMessage)
	}

	// Priority passes to Gerald (Keywood's right)
	if service.state.PriorityDeal != "GERALD" {
		t.Errorf("Step 8: Priority should be GERALD, got %s", service.state.PriorityDeal)
	}

	// ============================================
	// Phase 5: Resolve D&H internal auction (BRUCE wins)
	// ============================================

	// Resolve D&H — Bruce wins for $95 (as per manual)
	result = service.Execute(&game.Command{
		Type: game.CmdResolveAuction,
		Params: map[string]interface{}{
			"company": "D&H",
			"player":  "BRUCE",
			"amount":  95,
		},
	})
	if !result.Success {
		t.Errorf("Step 9 failed: Resolve D&H: %s", result.Message)
	}

	// D&H sold to Bruce
	dh := service.state.Auction.GetCompany("D&H")
	if dh.Owner != "BRUCE" || dh.SoldFor != 95 {
		t.Errorf("Step 9: D&H should be BRUCE's for $95, got %s for $%d", dh.Owner, dh.SoldFor)
	}

	// Bruce's cash: 600 - 95 = 505
	if service.state.Players["BRUCE"].Cash != 505 {
		t.Errorf("Step 9: Bruce should have $505, got $%d", service.state.Players["BRUCE"].Cash)
	}

	// After resolving D&H, cascade checks M&H (no bids) and STOPS
	// C&A will be paused in step 10 when Gerald buys M&H
	if service.state.Auction.Status != game.AuctionActive {
		t.Errorf("Step 9: Auction should be ACTIVE (cascade stopped at M&H), got %s", service.state.Auction.Status)
	}

	// ============================================
	// Phase 6: Gerald buys M&H
	// ============================================

	// Gerald buys M&H ($110) — now cheapest with no bids
	result = service.Execute(&game.Command{
		Type:   game.CmdBuyPrivate,
		Params: map[string]interface{}{},
	})
	if !result.Success {
		t.Errorf("Step 10 failed: Gerald buy M&H: %s", result.Message)
	}

	// M&H sold to Gerald
	mh := service.state.Auction.GetCompany("M&H")
	if mh.Owner != "GERALD" || mh.SoldFor != 110 {
		t.Errorf("Step 10: M&H should be GERALD's for $110, got %s for $%d", mh.Owner, mh.SoldFor)
	}

	// Gerald's cash: 500 - 110 = 390
	if service.state.Players["GERALD"].Cash != 390 {
		t.Errorf("Step 10: Gerald should have $390, got $%d", service.state.Players["GERALD"].Cash)
	}

	// Cascade: C&A has 2 bids → PAUSE
	if service.state.Auction.Status != game.AuctionPaused {
		t.Errorf("Step 10: Auction should be PAUSED on C&A")
	}

	// Priority passes to Dave
	if service.state.PriorityDeal != "DAVE" {
		t.Errorf("Step 10: Priority should be DAVE, got %s", service.state.PriorityDeal)
	}

	// ============================================
	// Phase 7: Resolve C&A internal auction (KEYWOOD wins)
	// ============================================

	// Resolve C&A — Keywood wins for $210 (as per manual)
	result = service.Execute(&game.Command{
		Type: game.CmdResolveAuction,
		Params: map[string]interface{}{
			"company": "C&A",
			"player":  "KEYWOOD",
			"amount":  210,
		},
	})
	if !result.Success {
		t.Errorf("Step 11 failed: Resolve C&A: %s", result.Message)
	}

	// C&A sold to Keywood
	if cnaBids := service.state.Auction.GetCompany("C&A"); cnaBids.Owner != "KEYWOOD" || cnaBids.SoldFor != 210 {
		t.Errorf("Step 11: C&A should be KEYWOOD's for $210, got %s for $%d", cnaBids.Owner, cnaBids.SoldFor)
	}

	// Keywood's cash: 600 - 40 - 210 = 350
	if service.state.Players["KEYWOOD"].Cash != 350 {
		t.Errorf("Step 11: Keywood should have $350, got $%d", service.state.Players["KEYWOOD"].Cash)
	}

	// CRITICAL: B&O auto-resolves now (single bid, cascade from C&A resolution)
	// B&O has Dave's $225 bid, no higher companies with bids → auto-resolve
	if bo.Owner != "DAVE" || bo.SoldFor != 225 {
		t.Errorf("Step 11: B&O should auto-resolve to DAVE for $225, got %s for $%d", bo.Owner, bo.SoldFor)
	}

	// Dave's cash: 600 - 20 - 225 = 355
	if service.state.Players["DAVE"].Cash != 355 {
		t.Errorf("Step 11: Dave should have $355, got $%d", service.state.Players["DAVE"].Cash)
	}

	// Priority stays with Dave (right of last buyer)
	if service.state.PriorityDeal != "DAVE" {
		t.Errorf("Step 11: Priority should still be DAVE, got %s", service.state.PriorityDeal)
	}

	// ============================================
	// Phase 8: End auction
	// ============================================

	// End auction
	result = service.Execute(&game.Command{
		Type:   game.CmdEndAuction,
		Params: map[string]interface{}{},
	})
	if !result.Success {
		t.Errorf("Step 12 failed: End auction: %s", result.Message)
	}

	if service.state.Auction.Status != game.AuctionComplete {
		t.Errorf("Step 12: Auction should be COMPLETE")
	}

	// ============================================
	// Final verification — matches manual exactly
	// ============================================

	// Verify all companies sold
	companies := []string{"SVN", "C&SL", "D&H", "M&H", "C&A", "B&O"}
	for _, name := range companies {
		c := service.state.Auction.GetCompany(name)
		if c.Owner == "" {
			t.Errorf("Final: %s should be sold", name)
		}
	}

	// Verify final cash (matches manual)
	finalCash := map[string]int{
		"GERALD":  390,
		"DAVE":    355,
		"BRUCE":   505,
		"KEYWOOD": 350,
	}
	for player, expected := range finalCash {
		actual := service.state.Players[player].Cash
		if actual != expected {
			t.Errorf("Final: %s should have $%d, got $%d", player, expected, actual)
		}
	}

	// Verify company ownership
	ownership := map[string]string{
		"SVN":  "DAVE",
		"C&SL": "KEYWOOD",
		"D&H":  "BRUCE",
		"M&H":  "GERALD",
		"C&A":  "KEYWOOD",
		"B&O":  "DAVE",
	}
	for company, expectedOwner := range ownership {
		c := service.state.Auction.GetCompany(company)
		if c.Owner != expectedOwner {
			t.Errorf("Final: %s should belong to %s, got %s", company, expectedOwner, c.Owner)
		}
	}

	// Verify Priority Deal
	if service.state.PriorityDeal != "DAVE" {
		t.Errorf("Final: Priority Deal should be DAVE, got %s", service.state.PriorityDeal)
	}

	// Verify income added from privates
	// GERALD: M&H ($20 revenue)
	// DAVE: SVN ($5) + B&O ($30) = $35
	// BRUCE: D&H ($15)
	// KEYWOOD: C&A ($25) + C&SL ($10) = $35
	expectedIncome := map[string]int{
		"GERALD":  20,
		"DAVE":    35,
		"BRUCE":   15,
		"KEYWOOD": 35,
	}
	for player, expected := range expectedIncome {
		actual := service.state.Players[player].Income
		if actual != expected {
			t.Errorf("Final: %s should have income $%d, got $%d", player, expected, actual)
		}
	}
}
