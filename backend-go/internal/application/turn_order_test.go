package application_test

import (
	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"
	"os"
	"testing"
)

func TestTurnOrderAfterPassWithExistingBid(t *testing.T) {
	// Create temp directory for test data
	tmpDir, err := os.MkdirTemp("", "auction-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	repo := persistence.NewRepository(tmpDir)
	service := application.NewGameService("test-turn-order", "1830", repo)

	// Add 3 players
	service.Execute(&game.Command{
		Type:   game.CmdAddPlayer,
		Params: map[string]interface{}{"name": "P1", "cash": 600},
	})
	service.Execute(&game.Command{
		Type:   game.CmdAddPlayer,
		Params: map[string]interface{}{"name": "P2", "cash": 600},
	})
	service.Execute(&game.Command{
		Type:   game.CmdAddPlayer,
		Params: map[string]interface{}{"name": "P3", "cash": 600},
	})

	// Set turn order
	service.Execute(&game.Command{
		Type:   game.CmdSetOrder,
		Params: map[string]interface{}{"order": []string{"P1", "P2", "P3"}},
	})

	// Start auction
	result := service.Execute(&game.Command{
		Type: game.CmdStartAuction,
	})
	if !result.Success {
		t.Fatalf("Failed to start auction: %s", result.Message)
	}

	// The cheapest private (SVN, face value $20) cannot be bid on — it must
	// be bought at face value first (1830 zipper-auction rule).
	result = service.Execute(&game.Command{
		Type:   game.CmdBuyPrivate,
		Params: map[string]interface{}{},
	})
	if !result.Success {
		t.Fatalf("P1 buy SVN: %s", result.Message)
	}

	// Now it's P2's turn, P2 bids on the next private
	result = service.Execute(&game.Command{
		Type: game.CmdBidPrivate,
		Params: map[string]interface{}{
			"player":  "P2",
			"amount":  75,
			"company": "D&H",
		},
	})
	t.Logf("P2 bid: %s", result.Message)
	if !result.Success {
		t.Fatalf("P2 bid: %s", result.Message)
	}

	// P3 passes; turn must advance past the bid back to... verify it stays
	// consistent with an outstanding bid (this is the regression this test
	// pins: the turn pointer after a pass with an existing bid on the table).
	result = service.Execute(&game.Command{
		Type: game.CmdPassAuction,
	})
	t.Logf("P3 pass: %s", result.Message)

	// Check state after pass
	state := service.GetState()
	if state.Auction.TurnIndex >= len(state.TurnOrder) {
		t.Fatalf("TurnIndex %d out of range after pass (len %d)", state.Auction.TurnIndex, len(state.TurnOrder))
	}
	t.Logf("After P3 pass - Turn: %s (index %d)", state.TurnOrder[state.Auction.TurnIndex], state.Auction.TurnIndex)
	t.Logf("PassCount: %d", state.Auction.PassCount)
	t.Logf("Status: %s", state.Auction.Status)

	// P1 (next in rotation) can bid again on the contested private
	result = service.Execute(&game.Command{
		Type: game.CmdBidPrivate,
		Params: map[string]interface{}{
			"player":  "P1",
			"amount":  80,
			"company": "D&H",
		},
	})
	t.Logf("P1 bid result: %s (success=%v)", result.Message, result.Success)
	if !result.Success {
		t.Errorf("P1 should be able to bid but got error: %s", result.Message)
	}
}
