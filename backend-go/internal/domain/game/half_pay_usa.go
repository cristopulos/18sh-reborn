// internal/domain/game/half_pay_usa.go
//
// 18USA (G1817 family) half-dividend retention.
//
// Sources (saved locally by the audit):
//
//	step/half_pay.rb#half_pay_withhold_amount:
//	  withheld = (revenue / 2 / entity.total_shares).to_i * entity.total_shares
//	g_1817/step/dividend.rb#half_pay_withhold_amount:
//	  withheld = revenue / 2.0   when entity.total_shares == 2
//
// The withheld amount is the corporation's whole retention on a half pay; the
// per-share payout is (revenue − withheld) / total_shares (engine
// `payout_per_share`). Ruby's integer division truncates toward zero and
// revenue is non-negative, so Go's integer division gives the same floor.
package game

// HalfDividendUSA splits a half dividend the 1817/18USA way: the corporation
// retains the largest whole multiple of its share count that is at most
// revenue/2, and the rest is the distribution pool. Two-share corporations use
// the engine's exact-half override, which favours the shareholders when the
// revenue is odd.
//
// The engine withholds a fractional half for the 2-share case (revenue/2.0).
// This tracker keeps whole dollars: the corporation's half is floored and the
// odd dollar goes to the holders, which is the same shareholder-favouring
// rounding the engine applies when it divides the distributed amount into a
// per-share payout.
func HalfDividendUSA(revenue, totalShares int) (retained, distributed int) {
	if revenue <= 0 || totalShares <= 0 {
		return 0, 0
	}
	if totalShares == 2 {
		retained = revenue / 2
	} else {
		retained = (revenue / 2 / totalShares) * totalShares
	}
	if retained < 0 {
		retained = 0
	}
	return retained, revenue - retained
}
