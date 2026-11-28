package application_test

import (
	"testing"

	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/testutil"
)

// TestSetOrder pins the variant-generic turn-order command that manual play
// still relies on (it is no longer tied to an auction round).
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

// TestSetOrderSurvivesPlayerRemoval verifies the turn order and priority deal
// stay consistent when a player leaves (the bookkeeping that used to protect
// auction turn indexing).
func TestSetOrderSurvivesPlayerRemoval(t *testing.T) {
	tc := testutil.NewContext(t)
	tc.Execute("player Alice 600")
	tc.Execute("player Bob 600")
	tc.Execute("player Carol 600")
	tc.Execute("set_order ALICE BOB CAROL")
	tc.Assert().TurnOrder("ALICE", "BOB", "CAROL").PriorityDeal("ALICE")

	tc.Execute("remove BOB")
	tc.Assert().
		PlayerNotExists("BOB").
		TurnOrder("ALICE", "CAROL").
		PriorityDeal("ALICE")
}

// TestSetOrderParsed ensures the command string wiring stays intact.
func TestSetOrderParsed(t *testing.T) {
	cmd, err := game.ParseCommand("set_order ALICE BOB")
	if err != nil {
		t.Fatalf("parse set_order: %v", err)
	}
	if cmd == nil || cmd.Type != game.CmdSetOrder {
		t.Fatalf("set_order should parse to CmdSetOrder, got %+v", cmd)
	}

	// Removed auction verbs must no longer parse to commands.
	for _, retired := range []string{"auction", "start_auction", "pass", "resolve ALICE 50", "end_auction", "force_end_auction", "bid 50 C&SL"} {
		if got, _ := game.ParseCommand(retired); got != nil {
			t.Errorf("%q should no longer parse, got %+v", retired, got)
		}
	}
}
