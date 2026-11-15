package application

import (
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"
	"os"
	"testing"
)

// T12: sellShares must reject zero/negative counts before any state change.
// Zero would pollute per-SR SaleBundles tracking (blocking later block-sale
// rules); a negative count would pay the seller and hand them extra shares.
// Neither is expressible through the command parser ("Alice sells 0 PRR"
// parses 0 as the company token and defaults the count to 1), so this
// guard is tested at the service-method level directly.
func TestSellSharesRejectsZeroAndNegativeCounts(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "sell-test-*")
	if err != nil {
		t.Fatalf("Failed to create temp dir: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	repo := persistence.NewRepository(tmpDir)
	service := NewGameService("test-sell", "1830", repo)

	steps := []struct {
		step string
		cmd  game.Command
	}{
		{"addplayer", game.Command{Type: game.CmdAddPlayer, Params: map[string]interface{}{"name": "ALICE", "cash": 1000}}},
		{"setpar", game.Command{Type: game.CmdSetPar, Params: map[string]interface{}{"company": "PRR", "amount": 100}}},
		// 1830: buying 60% from the IPO auto-floats the company.
		{"buy", game.Command{Type: game.CmdBuyShares, Params: map[string]interface{}{"buyer": "ALICE", "company": "PRR", "count": 6, "price": 100, "source": "PRR"}}},
	}
	for _, s := range steps {
		cmd := s.cmd
		res := service.Execute(&cmd)
		if !res.Success {
			t.Fatalf("%s failed: %s", s.step, res.Message)
		}
	}

	for _, count := range []int{0, -1} {
		result := service.sellShares(map[string]interface{}{
			"seller":  "ALICE",
			"company": "PRR",
			"count":   count,
			"price":   100,
		})
		if result.Success {
			t.Fatalf("sellShares with count=%d should fail, got success: %s", count, result.Message)
		}
	}

	// No state change: Alice still has her 6 shares and her cash is only
	// reduced by the 6-share purchase (1000 - 600 = 400).
	if shares := service.GetState().GetSharesHeld("ALICE", "PRR"); shares != 6 {
		t.Errorf("ALICE should still hold 6 PRR shares, has %d", shares)
	}
	if cash := service.GetState().Players["ALICE"].Cash; cash != 400 {
		t.Errorf("ALICE cash should be 400, is %d", cash)
	}
}
