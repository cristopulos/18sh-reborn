package game_test

import (
	"testing"

	"18sh-backend/internal/domain/game"
)

// TestHalfDividendUSA pins the 1817/18USA half-pay formula:
// withheld = (revenue/2/shares)*shares, except the exact-half override for
// 2-share corporations.
func TestHalfDividendUSA(t *testing.T) {
	tests := []struct {
		name        string
		revenue     int
		totalShares int
		retained    int
		distributed int
	}{
		{"10 shares/119", 119, 10, 50, 69},
		{"10 shares/150", 150, 10, 70, 80},
		{"5 shares/119", 119, 5, 55, 64},
		{"5 shares/150", 150, 5, 75, 75},
		{"2 shares/101 (odd, exact half)", 101, 2, 50, 51},
		{"2 shares/103 (odd, exact half)", 103, 2, 51, 52},
		{"zero revenue", 0, 10, 0, 0},
		{"invalid share count", 100, 0, 0, 0},
	}
	for _, tt := range tests {
		retained, distributed := game.HalfDividendUSA(tt.revenue, tt.totalShares)
		if retained != tt.retained || distributed != tt.distributed {
			t.Errorf("%s: want retained/distributed %d/%d, got %d/%d",
				tt.name, tt.retained, tt.distributed, retained, distributed)
		}
	}
}
