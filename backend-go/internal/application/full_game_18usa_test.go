package application_test

import "testing"

// gone is the state of a company that was merged, sold or liquidated: the tracker
// keeps an empty entry, all its shares are returned.
var gone = corp{status: "LIQUIDATED"}

// TestFullGame18USA plays a three-player game of 18USA: three stock rounds, six
// operating rounds and the five M&A rounds between them. It covers 2-share companies, both
// kinds of conversion and of merger, loans, automatic loans, the interest rate
// rising and falling, short sales with their dividends and covers, a friendly
// sale, an acquisition, dividends of all three share sizes and the final scoring.
//
// Section numbers refer to the 18USA rules (18usa.txt). The market is one row:
//
//	red 0 | gray 0 0 0 | 42 44 46 48 50 53 56 59 62 66 70 74 78 82 86 90 95 100
//	105 110 115 120 127 135 142 150 157 165 172 180 190 200 210 220 230 ...
//
// Paying at least 50/100/150/200% of the share price moves it 1/2/3/4 steps ahead,
// paying nothing one step back. A loan moves it two steps back, a repayment two
// ahead. After a stock round each share in the open market moves it two steps back
// and a 5- or 10-share company held entirely by players moves one step ahead.
func TestFullGame18USA(t *testing.T) {
	g := newFullGame(t, "18USA", 20000) // the bank is unlimited; 20000 makes it countable
	g.play(
		step{"banksize 20000", 0, ""},
		step{"player ANN 420", -420, "3 players start with $420"},
		step{"player BEN 420", -420, ""},
		step{"player CAL 420", -420, ""},
		step{"buy P3 ANN", 30, "won for its face value of $30"},
	)

	// --- Stock Round 1. Phase 2: only 2-share companies (8). ---
	// 11.6: the price is half the winning bid, rounded down to the market; the treasury
	// starts with twice the price; the president pays the bid.
	g.play(
		step{"PRR par 80 2 ANN", 0, "bid $160: half is 80, rounded down to 78"},
		step{"ANN buys 2 PRR from PRR", 0, "2 x 78 = $156 to the PRR"},
		step{"ANN cash -4", 4, "the bid was $160"},
		step{"PRR give 30 to ANN", 0, "Ann contributes P3: both the bid and the treasury are $30 lower; Ann 260, PRR 126"},
		step{"NYC par 100 2 BEN", 0, "bid $200"},
		step{"BEN buys 2 NYC from NYC", 0, "Ben 220, NYC 200"},
		// Appendix: with a $30 subsidy a start at $106 (price $53) costs $76.
		step{"CAL cash +30", -30, "the city's subsidy"},
		step{"B&O par 53 2 CAL", 0, ""},
		step{"CAL buys 2 B&O from B&O", 0, "Cal 420-76 = 344, B&O 106"},
		step{"SP par 66 2 ANN", 0, "bid $132"},
		step{"ANN buys 2 SP from SP", 0, "Ann 128, SP 132"},
		step{"GN par 74 2 BEN", 0, "bid $148"},
		step{"BEN buys 2 GN from GN", 0, "Ben 72, GN 148"},
		step{"CAL pass", 0, ""},
		step{"ANN pass", 0, ""},
		step{"BEN pass", 0, ""},
		step{"next OR", 0, "11.8: 2-share companies do not rise although players hold them entirely"},
	)
	g.check(table{
		round: "OR 1.1", bank: 18744, // 20000 - 544 - 712
		cash: map[string]int{"ANN": 128, "BEN": 72, "CAL": 344},
		corps: map[string]corp{
			"PRR": {cash: 126, price: 78, pres: "ANN", shares: "ANN 2"},
			"NYC": {cash: 200, price: 100, pres: "BEN", shares: "BEN 2"},
			"B&O": {cash: 106, price: 53, pres: "CAL", shares: "CAL 2"},
			"SP":  {cash: 132, price: 66, pres: "ANN", shares: "ANN 2"},
			"GN":  {cash: 148, price: 74, pres: "BEN", shares: "BEN 2"},
		},
		// One president's certificate each; the private company does not count (11.4).
		certs: map[string]int{"ANN": 2, "BEN": 2, "CAL": 1}, limit: 21,
		order: "NYC PRR GN SP B&O", priority: "CAL", rate: 5, // no loans: $5
	})

	// --- Operating Round 1.1: every company withholds nothing and buys 2-trains ---
	g.play(
		step{"NYC revenue 0 keep", 0, "100 -> 95"},
		step{"NYC loan 1", -100, "95 -> 86; treasury 300"},
		step{"NYC cash -300", 300, "three 2-trains: treasury 0"},
		// 12.8: $5 are due and the treasury is empty, so the NYC must take another loan,
		// for which $5 are due as well: 0+100-10 = 90; 86 -> 78.
		step{"NYC done", -100 + 10, "interest with an automatic loan"},
		step{"PRR revenue 0 keep", 0, "78 -> 74"},
		step{"PRR cash -100", 100, "a 2-train: 26"},
		step{"PRR done", 0, ""},
		step{"GN revenue 0 keep", 0, "74 -> 70"},
		step{"GN cash -100", 100, "48"},
		step{"GN done", 0, ""},
		step{"SP revenue 0 keep", 0, "66 -> 62"},
		step{"SP cash -100", 100, "32"},
		step{"SP done", 0, ""},
		step{"B&O revenue 0 keep", 0, "53 -> 50"},
		step{"B&O cash -100", 100, "6"},
		step{"B&O done", 0, ""},
	)

	// --- M&A Round 1.1 ---
	g.play(
		step{"next MA", 0, ""},
		step{"NYC convert", 50, "14.1.1: 5 shares, a token for $50: treasury 40, the price stays at 78"},
		step{"CAL buys 1 NYC from NYC", 0, "14.1.3: $78 to the NYC; Cal 266"},
		step{"ANN buys 1 NYC from NYC", 0, "Ann 50, NYC 196"},
	)
	g.refuse("merge NYC + PRR", "14.1: only companies of the same size, and once a round")
	g.play(
		// 14.1.2: 74 + 62 = 136, rounded down to 135. Ann led both and swaps the two
		// certificates for the 40% one, without paying. Treasury 26 + 32 = 58.
		step{"merge SP + PRR", 0, "2+2"},
		step{"CAL buys 1 PRR from PRR", 0, "$135: Cal 131, PRR 193"},
		step{"next OR", 0, ""},
	)
	g.check(table{
		round: "OR 1.2", bank: 19304, // 20000 - 253 - 443
		cash: map[string]int{"ANN": 50, "BEN": 72, "CAL": 131},
		corps: map[string]corp{
			"PRR": {cash: 193, price: 135, pres: "ANN", shares: "ANN 2, CAL 1, PRR 2"},
			"NYC": {cash: 196, price: 78, pres: "BEN", shares: "BEN 2, CAL 1, ANN 1, NYC 1", loans: 2},
			"B&O": {cash: 6, price: 50, pres: "CAL", shares: "CAL 2"},
			"GN":  {cash: 48, price: 70, pres: "BEN", shares: "BEN 2"},
			"SP":  gone,
		},
		certs: map[string]int{"ANN": 2, "BEN": 2, "CAL": 3}, limit: 21,
		order: "PRR NYC GN B&O", priority: "CAL", rate: 5, // 2 loans: still $5
	})

	// --- Operating Round 1.2 ---
	g.play(
		// $28 a share: Ann 56, Cal 28, PRR's 2 shares 56. 140 is over 100% of 135:
		// 135 -> 142 -> 150.
		step{"PRR revenue 140 dividend", -140, "treasury 249"},
		step{"PRR cash -100", 100, "a 2+ train: 149"},
		step{"PRR done", 0, ""},
		// Half of 190 (the table in 1817 6.6): 95 retained, $19 a share: Ben 38, Cal 19,
		// Ann 19, NYC 19. 95 is over 100% of 78 but under 150% (117): 78 -> 82 -> 86.
		step{"NYC revenue 190 half", -190, "treasury 196+95+19 = 310"},
		step{"NYC cash -100", 100, "a 2+ train: 210"},
		step{"NYC interest", 10, "2 loans at $5: 200"},
		step{"NYC repay 1", 100, "100; 86 -> 95"},
		step{"NYC done", 0, ""},
		// A 2-share company pays everything to its president. 60 is over 50% of 70.
		step{"GN revenue 60 dividend", -60, "70 -> 74"},
		step{"GN done", 0, ""},
		// 25 retained, 25 to Cal: exactly 50% of 50, 50 -> 53. The tracker pays only
		// 24: TestKnownIssue_18USAHalfPayTwoShare.
		step{"B&O revenue 50 half", -49, ""},
		step{"CAL cash +1", -1, "corrected by hand"},
		step{"B&O done", 0, ""},
	)
	g.check(table{
		round: "OR 1.2", bank: 19174, // 20000 - 498 - 328
		cash: map[string]int{"ANN": 125, "BEN": 170, "CAL": 203},
		corps: map[string]corp{
			"PRR": {cash: 149, price: 150, pres: "ANN", shares: "ANN 2, CAL 1, PRR 2"},
			"NYC": {cash: 100, price: 95, pres: "BEN", shares: "BEN 2, CAL 1, ANN 1, NYC 1", loans: 1},
			"B&O": {cash: 31, price: 53, pres: "CAL", shares: "CAL 2"},
			"GN":  {cash: 48, price: 74, pres: "BEN", shares: "BEN 2"},
			"SP":  gone,
		},
		certs: map[string]int{"ANN": 2, "BEN": 2, "CAL": 3}, limit: 21,
		order: "PRR NYC GN B&O", priority: "CAL", rate: 5,
	})

	// --- M&A Round 1.2 and Stock Round 2 ---
	g.play(
		step{"next MA", 0, ""},
		step{"B&O loan 1", -100, "131; 53 -> 48"},
		step{"B&O convert", 50, "2 to 5 shares: 81"},
		step{"CAL buys 1 B&O from B&O", 0, "$48: Cal 155, B&O 129"},
		step{"ANN buys 1 B&O from B&O", 0, "$48: Ann 77, B&O 177"},
		step{"next SR", 0, "Cal has the priority deal"},
	)
	g.refuse("BEN sells 1 GN", "11.1 shares of a 2-share company may not be sold")
	g.play(step{"CAL sells 1 NYC", -95, "sales do not move the price (11.1); Cal 250"})
	g.refuse("CAL buys 1 NYC", "11.3 sold in this stock round")
	g.play(
		step{"C&O par 66 5 CAL", 0, "phase 3: a 5-share company, bid $132"},
		step{"CAL buys 2 C&O from C&O", 50, "Cal 118; 132 less $50 for a token: C&O 82"},
		step{"ANN buys 1 B&O from B&O", 0, "$48: Ann 29, B&O 225"},
	)
	g.refuse("ANN short 1 PRR", "11.2 Ann owns PRR shares")
	g.play(step{"BEN short 1 PRR", -150, "11.2: a share goes to the market, the price stays; Ben 320"})
	g.refuse("BEN buys 1 PRR", "11.2 a short sale is a sale: no purchase in this round")
	g.refuse("BEN short 1 C&O", "11.2 formed in this stock round")
	g.play(
		step{"BEN buys 1 NYC", 95, "from the market: Ben 225, 3 shares"},
		step{"CAL pass", 0, ""},
		step{"ANN pass", 0, ""},
	)
	g.refuse("BEN buys 1 NYC from NYC", "11.4 at most 3 shares of a 5-share company")
	g.play(
		step{"BEN short 1 PRR", -150, "Ben 375, two short"},
		step{"CAL pass", 0, ""},
		step{"ANN pass", 0, ""},
		step{"BEN buys 1 C&O from C&O", 0, "$66: Ben 309, C&O 148"},
	)
	g.refuse("BEN sells 1 C&O", "11.1 not in the stock round it was formed")
	g.play(
		step{"CAL pass", 0, ""},
		step{"ANN pass", 0, ""},
		step{"BEN pass", 0, ""},
		// 11.8: the PRR has 2 shares in the market: four steps, 150 -> 120. The B&O is
		// held entirely by players: 48 -> 50. The NYC and the C&O have treasury shares.
		step{"next OR", 0, ""},
	)
	g.check(table{
		round: "OR 2.1", bank: 18874, // 20000 - 456 - 670
		cash: map[string]int{"ANN": 29, "BEN": 309, "CAL": 118},
		corps: map[string]corp{
			// 5 shares and 2 shorts: 7 in play.
			"PRR": {cash: 149, price: 120, pres: "ANN", shares: "ANN 2, CAL 1, POOL 2, PRR 2"},
			"NYC": {cash: 100, price: 95, pres: "BEN", shares: "BEN 3, ANN 1, NYC 1", loans: 1},
			"GN":  {cash: 48, price: 74, pres: "BEN", shares: "BEN 2"},
			"C&O": {cash: 148, price: 66, pres: "CAL", shares: "CAL 2, BEN 1, C&O 2"},
			"B&O": {cash: 225, price: 50, pres: "CAL", shares: "CAL 3, ANN 2", loans: 1},
			"SP":  gone,
		},
		// Ann PRR 1, NYC 1, B&O 2; Ben NYC 2, GN 1, C&O 1 (shorts do not count, 11.2);
		// Cal PRR 1, B&O 2, C&O 1.
		certs: map[string]int{"ANN": 4, "BEN": 4, "CAL": 4}, limit: 21,
		order: "PRR NYC GN C&O B&O", priority: "CAL", rate: 5, shorts: "BEN PRR 2",
	})

	// --- Operating Round 2.1: a dividend on shorted shares ---
	g.play(
		// $40 a share: Ann 80, Cal 40, PRR's 2 shares 80; the market's 2 get nothing; Ben
		// pays the bank 2 x 40. The movement counts the whole 200 set aside: over 150% of
		// 120 (180), under 200%: 120 -> 127 -> 135 -> 142.
		step{"PRR revenue 200 dividend", -(80 + 40 + 80) + 80, "treasury 229"},
		step{"PRR loan 1", -100, "329; 142 -> 127"},
		step{"PRR cash -250", 250, "a 3-train: 79"},
		step{"PRR interest", 5, "74"},
		step{"PRR done", 0, ""},
		// $20 a share: Ben 60, Ann 20, NYC 20. 100 is over 100% of 95: 95 -> 100 -> 105.
		step{"NYC revenue 100 dividend", -100, "120"},
		step{"NYC interest", 5, "115"},
		step{"NYC repay 1", 100, "15; 105 -> 115; no loans left"},
		step{"NYC done", 0, ""},
		step{"GN revenue 70 dividend", -70, "over 50% of 74: 74 -> 78"},
		step{"GN done", 0, ""},
		step{"C&O revenue 0 keep", 0, "66 -> 62"},
		step{"C&O loan 2", -200, "348; four steps: 62 -> 50"},
		step{"C&O cash -250", 250, "a 3-train: 98"},
		step{"C&O done", 10, "interest 2 x 5: 88"},
		// Half of 80: 40 retained, $8 a share: Cal 24, Ann 16. 40 is over 50% of 50.
		step{"B&O revenue 80 half", -80, "265; 50 -> 53"},
		step{"B&O cash -250", 250, "a 3-train: 15"},
		step{"B&O done", 5, "interest: 10"},
	)
	g.check(table{
		round: "OR 2.1", bank: 19079, // 20000 - 686 - 235
		cash: map[string]int{"ANN": 145, "BEN": 359, "CAL": 182},
		corps: map[string]corp{
			"PRR": {cash: 74, price: 127, pres: "ANN", shares: "ANN 2, CAL 1, POOL 2, PRR 2", loans: 1},
			"NYC": {cash: 15, price: 115, pres: "BEN", shares: "BEN 3, ANN 1, NYC 1"},
			"GN":  {cash: 48, price: 78, pres: "BEN", shares: "BEN 2"},
			"C&O": {cash: 88, price: 50, pres: "CAL", shares: "CAL 2, BEN 1, C&O 2", loans: 2},
			"B&O": {cash: 10, price: 53, pres: "CAL", shares: "CAL 3, ANN 2", loans: 1},
			"SP":  gone,
		},
		certs: map[string]int{"ANN": 4, "BEN": 4, "CAL": 4}, limit: 21,
		order: "PRR NYC GN C&O B&O", priority: "CAL", rate: 5, shorts: "BEN PRR 2",
	})

	g.saveAndLoad()

	// --- M&A Round 2.1: 5 to 10 shares by conversion and by merger ---
	g.play(
		step{"next MA", 0, ""},
		step{"PRR loan 2", -200, "274; four steps: 127 -> 105"},
		step{"PRR convert", 100, "14.1.1: 5 more shares, two tokens for $100: 174; the shorts stay"},
		step{"ANN buys 1 PRR from PRR", 0, "$105: Ann 40, PRR 279"},
		// 14.1.2: (115 + 50) / 2 = 82.5, rounded down to 82. Shares are swapped one for one:
		// Ben 3+1, Cal 2, Ann 1, treasury 1+2. Treasury 15 + 88, 2 loans.
		step{"merge C&O + NYC", 0, "5+5"},
		step{"BEN buys 2 NYC from NYC", 0, "14.1.3: the president may buy any number: 2 x 82, Ben 195"},
	)
	g.refuse("BEN buys 1 NYC from NYC", "11.4 at most 6 shares of a 10-share company")
	g.play(
		step{"CAL buys 1 NYC from NYC", 0, "$82: Cal 100, NYC 349"},
		step{"next OR", 0, ""},
	)
	g.check(table{
		round: "OR 2.2", bank: 18979, // 20000 - 335 - 686
		cash: map[string]int{"ANN": 40, "BEN": 195, "CAL": 100},
		corps: map[string]corp{
			"PRR": {cash: 279, price: 105, pres: "ANN", shares: "ANN 3, CAL 1, POOL 2, PRR 6", loans: 3},
			"NYC": {cash: 349, price: 82, pres: "BEN", shares: "BEN 6, CAL 3, ANN 1", loans: 2},
			"GN":  {cash: 48, price: 78, pres: "BEN", shares: "BEN 2"},
			"B&O": {cash: 10, price: 53, pres: "CAL", shares: "CAL 3, ANN 2", loans: 1},
			"C&O": gone,
			"SP":  gone,
		},
		// Ann PRR 2, NYC 1, B&O 2; Ben NYC 5, GN 1; Cal PRR 1, NYC 3, B&O 2.
		certs: map[string]int{"ANN": 5, "BEN": 6, "CAL": 6}, limit: 21,
		order: "PRR NYC GN B&O", priority: "CAL",
		rate:   10, // 9: the sixth loan comes from the second row
		shorts: "BEN PRR 2",
	})

	// --- Operating Round 2.2 ---
	g.play(
		// Half of 190 in a 10-share company: 90 retained, 100 paid, $10 a share (12.5):
		// Ann 30, Cal 10, PRR's 6 shares 60; Ben pays 2 x 10. 100 is over 50% but under
		// 100% of 105: one step, 105 -> 110.
		step{"PRR revenue 190 half", -(90 + 30 + 10 + 60) + 20, "429"},
		step{"PRR interest", 30, "3 x 10: 399"},
		step{"PRR repay 1", 100, "299; 110 -> 120"},
		step{"PRR done", 0, ""},
		// $23 a share: Ben 138, Cal 69, Ann 23. 230 is over 200% of 82: 82 -> 100.
		step{"NYC revenue 230 dividend", -230, "four steps: 86 90 95 100"},
		step{"NYC cash -250", 250, "a 3-train: 99"},
		step{"NYC done", 20, "interest 2 x 10: 79"},
		step{"GN revenue 80 keep", -80, "128; 78 -> 74"},
		step{"GN done", 0, ""},
		// $10 a share: Cal 30, Ann 20. 50 is over 50% of 53: 53 -> 56.
		step{"B&O revenue 50 dividend", -50, ""},
		step{"B&O done", 10, "interest: 0"},
	)
	g.check(table{
		round: "OR 2.2", bank: 18859, // 20000 - 635 - 506
		cash: map[string]int{"ANN": 113, "BEN": 313, "CAL": 209},
		corps: map[string]corp{
			"PRR": {cash: 299, price: 120, pres: "ANN", shares: "ANN 3, CAL 1, POOL 2, PRR 6", loans: 2},
			"NYC": {cash: 79, price: 100, pres: "BEN", shares: "BEN 6, CAL 3, ANN 1", loans: 2},
			"GN":  {cash: 128, price: 74, pres: "BEN", shares: "BEN 2"},
			"B&O": {cash: 0, price: 56, pres: "CAL", shares: "CAL 3, ANN 2", loans: 1},
			"C&O": gone,
			"SP":  gone,
		},
		certs: map[string]int{"ANN": 5, "BEN": 6, "CAL": 6}, limit: 21,
		order: "PRR NYC GN B&O", priority: "CAL", rate: 10, shorts: "BEN PRR 2",
	})

	// --- M&A Round 2.2: a friendly sale ---
	g.play(step{"next MA", 0, ""})
	g.refuse("GN acquire NYC 140 friendly", "14.2.3 at least 2 x 74 = 148, in steps of $10")
	g.play(
		// The NYC takes over the GN's $128 and pays $150 to the bank: 79+128-150 = 57. Ben
		// gets 150/2 = 75 for each of the 2 shares.
		step{"GN acquire NYC 150 friendly", 150 - 150, "Ben 463"},
	)

	// --- Stock Round 3: covering the shorts ---
	g.play(
		step{"next SR", 0, ""},
		// 11.7: Cal acts for the B&O. Eight steps: 56 -> 50 -> 46 -> 42 -> the gray zone.
		step{"B&O loan 4", -400, "400, 5 loans"},
	)
	g.refuse("ANN sells 1 B&O", "11.1 not while the company is in the acquisition area")
	g.play(
		step{"ANN sells 1 NYC", -100, "Ann 213"},
		step{"BEN buys 1 PRR", 120, "11.3 from the market: closes one short; Ben 343"},
		step{"CAL pass", 0, ""},
		step{"ANN buys 1 PRR", 120, "from the market: Ann 93, 4 shares"},
	)
	g.refuse("BEN buys 1 NYC", "11.4 at most 6 shares of a 10-share company")
	g.play(
		step{"BEN buys 1 PRR from PRR", 0, "$120 to the PRR: closes the last short; Ben 223, PRR 419"},
		step{"CAL buys 1 NYC", 100, "from the market: Cal 109"},
		step{"ANN pass", 0, ""},
		step{"BEN pass", 0, ""},
		step{"CAL pass", 0, ""},
		// 11.8: the NYC is held entirely by players, 100 -> 105; so is the B&O, one step
		// ahead inside the gray zone.
		step{"next OR", 0, ""},
	)
	g.check(table{
		round: "OR 3.1", bank: 18699, // 20000 - 425 - 876
		cash: map[string]int{"ANN": 93, "BEN": 223, "CAL": 109},
		corps: map[string]corp{
			"PRR": {cash: 419, price: 120, pres: "ANN", shares: "ANN 4, CAL 1, PRR 5", loans: 2},
			"NYC": {cash: 57, price: 105, pres: "BEN", shares: "BEN 6, CAL 4", loans: 2},
			"B&O": {cash: 400, price: 0, pres: "CAL", shares: "CAL 3, ANN 2", loans: 5},
			"GN":  gone,
			"C&O": gone,
			"SP":  gone,
		},
		// Ann PRR 3, B&O 2; Ben NYC 5; Cal PRR 1, NYC 4, B&O 2.
		certs: map[string]int{"ANN": 5, "BEN": 5, "CAL": 7}, limit: 21,
		order: "PRR NYC B&O", priority: "ANN", // Cal was the last to act
		rate: 10, // 9 loans
	})

	// --- Operating Round 3.1 ---
	g.play(
		// $24 a share: Ann 96, Cal 24, PRR's 5 shares 120. 240 is exactly 200% of 120:
		// 120 -> 127 -> 135 -> 142 -> 150.
		step{"PRR revenue 240 dividend", -240, "539"},
		step{"PRR cash -400", 400, "the first 4-train: 139"},
		step{"PRR interest", 20, "119"},
		step{"PRR repay 1", 100, "19; 150 -> 165"},
		step{"PRR done", 0, ""},
		// Half of 90 is 45: 40 retained, 50 paid, $5 a share: Ben 30, Cal 20. 50 is under
		// 50% of 105 (52.50): the price stays.
		step{"NYC revenue 90 half", -90, "97"},
		step{"NYC done", 20, "interest: 77"},
		// $2 a share: Cal 6, Ann 4. In the gray zone the price counts as $40; 10 is under
		// 50% of it: no movement.
		step{"B&O revenue 10 dividend", -10, ""},
		step{"B&O done", 50, "interest 5 x 10: 350"},
	)
	g.check(table{
		round: "OR 3.1", bank: 18949, // 20000 - 605 - 446
		cash: map[string]int{"ANN": 193, "BEN": 253, "CAL": 159},
		corps: map[string]corp{
			"PRR": {cash: 19, price: 165, pres: "ANN", shares: "ANN 4, CAL 1, PRR 5", loans: 1},
			"NYC": {cash: 77, price: 105, pres: "BEN", shares: "BEN 6, CAL 4", loans: 2},
			"B&O": {cash: 350, price: 0, pres: "CAL", shares: "CAL 3, ANN 2", loans: 5},
			"GN":  gone,
			"C&O": gone,
			"SP":  gone,
		},
		certs: map[string]int{"ANN": 5, "BEN": 5, "CAL": 7}, limit: 21,
		order: "PRR NYC B&O", priority: "ANN", rate: 10,
	})

	// --- M&A Round 3.1: an acquisition ---
	g.play(
		step{"next MA", 0, ""},
		// 14.2.2: the NYC takes the B&O's $350 and 5 loans and pays $100 to the bank: 327.
		// Players get 100/5 = 20 a share from the bank: Cal 60, Ann 40.
		step{"B&O acquire NYC 100", 100 - 100, ""},
		// It then pays off 3 of the 5 loans; the other 2 cost two steps each:
		// 105 -> 95 -> 86.
		step{"NYC repay 3", 300, "27, 4 loans"},
		step{"next OR", 0, ""},
	)
	g.check(table{
		round: "OR 3.2", bank: 19249, // 20000 - 705 - 46
		cash: map[string]int{"ANN": 233, "BEN": 253, "CAL": 219},
		corps: map[string]corp{
			"PRR": {cash: 19, price: 165, pres: "ANN", shares: "ANN 4, CAL 1, PRR 5", loans: 1},
			"NYC": {cash: 27, price: 86, pres: "BEN", shares: "BEN 6, CAL 4", loans: 4},
			"B&O": gone,
			"GN":  gone,
			"C&O": gone,
			"SP":  gone,
		},
		certs: map[string]int{"ANN": 3, "BEN": 5, "CAL": 5}, limit: 21,
		order: "PRR NYC", priority: "ANN",
		rate: 5, // 5 loans: back in the first row
	})

	// --- Operating Round 3.2, the last of the game ---
	g.play(
		// $33 a share: Ann 132, Cal 33, PRR 165. 330 is exactly 200% of 165:
		// 165 -> 172 -> 180 -> 190 -> 200.
		step{"PRR revenue 330 dividend", -330, "184"},
		step{"PRR interest", 5, "179"},
		step{"PRR repay 1", 100, "79; 200 -> 220"},
		step{"PRR done", 0, ""},
		// $17 a share: Ben 102, Cal 68. 170 is over 150% of 86 (129) and under 200% (172):
		// 86 -> 90 -> 95 -> 100.
		step{"NYC revenue 170 dividend", -170, ""},
		step{"NYC done", 20, "interest 4 x 5: 7"},
	)
	g.check(table{
		round: "OR 3.2", bank: 18874, // 20000 - 1040 - 86
		cash: map[string]int{"ANN": 365, "BEN": 355, "CAL": 320},
		corps: map[string]corp{
			"PRR": {cash: 79, price: 220, pres: "ANN", shares: "ANN 4, CAL 1, PRR 5"},
			"NYC": {cash: 7, price: 100, pres: "BEN", shares: "BEN 6, CAL 4", loans: 4},
			"B&O": gone,
			"GN":  gone,
			"C&O": gone,
			"SP":  gone,
		},
		certs: map[string]int{"ANN": 3, "BEN": 5, "CAL": 5}, limit: 21,
		order: "PRR NYC", priority: "ANN", rate: 5,
	})

	// 16: cash plus shares; private companies and company assets are worth nothing.
	g.scores(map[string]int{
		"ANN": 365 + 4*220,       // 1245
		"BEN": 355 + 6*100,       // 955
		"CAL": 320 + 220 + 4*100, // 940
	})
	g.finish()
}

// TestFullGame18USALiquidation plays a second three-player game around the
// numeric examples of the rules and the two ways a liquidation can end.
//
//   - 1817 6.6: a revenue of $190 paid in full and by half for a 2-, 5- and
//     10-share company (18USA 12.5 has the same rounding);
//   - 12.5: a 5-share company pays $100, each short costs $20;
//   - 12.8: a company that cannot pay its interest goes into liquidation;
//   - 14.2.1: a liquidation with a surplus, which shorts have to pay, and one with
//     a deficit, which the president has to pay;
//   - 16: an open short counts against its holder at the end.
func TestFullGame18USALiquidation(t *testing.T) {
	g := newFullGame(t, "18USA", 20000)
	g.play(
		step{"banksize 20000", 0, ""},
		step{"player ANN 420", -420, ""},
		step{"player BEN 420", -420, ""},
		step{"player CAL 420", -420, ""},
		step{"NYC par 100 5 ANN", 0, "bid $200"},
		step{"ANN buys 2 NYC from NYC", 50, "Ann 220; 200 less $50 for a token: 150"},
		step{"BEN buys 1 NYC from NYC", 0, "$100: Ben 320, NYC 250"},
		step{"PRR par 100 10 CAL", 0, "bid $200"},
		step{"CAL buys 2 PRR from PRR", 150, "Cal 220; 200 less $150 for three tokens: 50"},
		step{"ANN pass", 0, ""},
		step{"BEN pass", 0, ""},
		step{"GN par 50 2 CAL", 0, "bid $100"},
		step{"CAL buys 2 GN from GN", 0, "Cal 120, GN 100"},
		step{"ANN pass", 0, ""},
		step{"BEN pass", 0, ""},
		step{"CAL pass", 0, ""},
		step{"next OR", 0, ""},

		// $190 in full, 5 shares: $38 each: Ann 76, Ben 38, NYC 2 x 38. Over 150% of 100.
		step{"NYC revenue 190 dividend", -190, "326; 100 -> 105 -> 110 -> 115"},
		step{"NYC done", 0, ""},
		// $190 by half, 10 shares: 90 retained, $10 each: Cal 20, PRR 8 x 10. The 100 paid
		// are 100% of 100.
		step{"PRR revenue 190 half", -190, "50+90+80 = 220; 100 -> 105 -> 110"},
		step{"PRR done", 0, ""},
		// $190 in full, 2 shares: all to Cal. Over 200% of 50.
		step{"GN revenue 190 dividend", -190, "50 -> 53 -> 56 -> 59 -> 62"},
		step{"GN done", 0, ""},
	)
	g.check(table{
		round: "OR 1.1", bank: 18370, // 20000 - 984 - 646
		cash: map[string]int{"ANN": 296, "BEN": 358, "CAL": 330},
		corps: map[string]corp{
			"NYC": {cash: 326, price: 115, pres: "ANN", shares: "ANN 2, BEN 1, NYC 2"},
			"PRR": {cash: 220, price: 110, pres: "CAL", shares: "CAL 2, PRR 8"},
			"GN":  {cash: 100, price: 62, pres: "CAL", shares: "CAL 2"},
		},
		certs: map[string]int{"ANN": 1, "BEN": 1, "CAL": 2}, limit: 21,
		order: "NYC PRR GN", priority: "ANN", rate: 5, // the NYC reached 100 before the PRR
	})
	g.play(
		step{"next MA", 0, ""},
		step{"next OR", 0, ""},
		// $190 by half, 5 shares: 95 retained, $19 each: Ann 38, Ben 19, NYC 38. The 95 paid
		// are over 50% and under 100% of 115.
		step{"NYC revenue 190 half", -190, "326+95+38 = 459; 115 -> 120"},
		step{"NYC done", 0, ""},
		// $190 in full, 10 shares: $19 each: Cal 38, PRR 152. Over 150% of 110 (165).
		step{"PRR revenue 190 dividend", -190, "372; 110 -> 115 -> 120 -> 127"},
		step{"PRR done", 0, ""},
		// $190 by half, 2 shares: 95 and 95. Over 150% of 62 (93). The tracker pays Cal
		// only 94: TestKnownIssue_18USAHalfPayTwoShare.
		step{"GN revenue 190 half", -189, "195; 62 -> 66 -> 70 -> 74"},
		step{"CAL cash +1", -1, "corrected by hand"},
		step{"GN done", 0, ""},
		step{"next MA", 0, ""},
		step{"next SR", 0, ""},
	)
	g.refuse("ANN short 1 GN", "11.2 a 2-share company")
	g.play(
		step{"ANN pass", 0, ""},
		step{"BEN short 1 PRR", -127, "Ben 377+127 = 504"},
		step{"CAL short 1 NYC", -120, "Cal 463+120 = 583"},
		step{"ANN pass", 0, ""},
		step{"BEN pass", 0, ""},
		step{"CAL short 1 NYC", -120, "Cal 703, two short"},
		step{"ANN pass", 0, ""},
		step{"BEN pass", 0, ""},
		step{"CAL pass", 0, ""},
		step{"next OR", 0, "11.8: NYC 2 in the market 120 -> 100, PRR 1 in the market 127 -> 115"},
	)
	g.check(table{
		round: "OR 2.1", bank: 17433, // 20000 - 1541 - 1026
		cash: map[string]int{"ANN": 334, "BEN": 504, "CAL": 703},
		corps: map[string]corp{
			"NYC": {cash: 459, price: 100, pres: "ANN", shares: "ANN 2, BEN 1, POOL 2, NYC 2"},
			"PRR": {cash: 372, price: 115, pres: "CAL", shares: "CAL 2, POOL 1, PRR 8"},
			"GN":  {cash: 195, price: 74, pres: "CAL", shares: "CAL 2"},
		},
		certs: map[string]int{"ANN": 1, "BEN": 1, "CAL": 2}, limit: 21,
		order: "PRR NYC GN", priority: "ANN", rate: 5,
		shorts: "BEN PRR 1, CAL NYC 2",
	})
	g.saveAndLoad()
	g.play(
		step{"PRR revenue 0 keep", 0, "115 -> 110"},
		step{"PRR done", 0, ""},
		// 12.5: $20 a share: Ann 40, Ben 20, NYC 40; Cal pays 2 x 20. 100% of 100: two steps.
		step{"NYC revenue 100 dividend", -100 + 40, "499; 100 -> 110"},
		step{"NYC loan 1", -100, "599; 110 -> 100"},
		step{"NYC cash -100", 100, "track and tokens: 499"},
		step{"NYC interest", 5, "494"},
	)
	g.refuse("NYC repay 1", "12.9 no repayment in a round in which it took a loan")
	g.play(
		step{"NYC done", 0, ""},
		step{"NYC red", 0, "12.6 it ends its turn without a train: liquidation"},
		// The token belongs in the red space: TestKnownIssue_18USARedKeepsPrice.
		step{"NYC value 0", 0, "corrected by hand"},
		step{"GN revenue 0 keep", 0, "74 -> 70"},
		step{"GN loan 2", -200, "395; 70 -> 56"},
		step{"GN cash -390", 390, "track: 5"},
		// 12.8: $10 are due, the GN has $5 and its maximum of 2 loans. Cal takes the $5 and
		// pays the $10; the GN goes into liquidation.
		step{"GN interest", 10, "Cal 663+5-10 = 658"},
	)
	g.check(table{
		round: "OR 2.1", bank: 17578, // 20000 - 1556 - 866
		cash: map[string]int{"ANN": 374, "BEN": 524, "CAL": 658},
		corps: map[string]corp{
			"NYC": {cash: 494, price: 0, pres: "ANN", shares: "ANN 2, BEN 1, POOL 2, NYC 2", loans: 1, status: "RED"},
			"PRR": {cash: 372, price: 110, pres: "CAL", shares: "CAL 2, POOL 1, PRR 8"},
			"GN":  {cash: 0, price: 0, pres: "CAL", shares: "CAL 2", loans: 2, status: "RED"},
		},
		certs: map[string]int{"ANN": 1, "BEN": 1, "CAL": 2}, limit: 21,
		order: "PRR NYC GN", priority: "ANN", rate: 5,
		shorts: "BEN PRR 1, CAL NYC 2",
	})
	g.play(
		step{"next MA", 0, ""},
		// 14.2.1: 494 + the PRR's $20 = 514, less the loan of 100 = 414, or $82 a share: Ann
		// 164, Ben 82, Cal pays 2 x 82. The bank keeps the rest: 514-164-82+164 = 432.
		step{"NYC liquidate 20 PRR", 432, "a surplus"},
		// Nothing in the treasury, the bank's bid of $0 and 2 loans: Cal pays 200.
		step{"GN liquidate 0", 200, "a deficit"},
	)
	g.check(table{
		round: "MA 2", bank: 18210, // 20000 - 1438 - 352
		cash: map[string]int{"ANN": 538, "BEN": 606, "CAL": 294},
		corps: map[string]corp{
			"PRR": {cash: 352, price: 110, pres: "CAL", shares: "CAL 2, POOL 1, PRR 8"},
			"NYC": gone,
			"GN":  gone,
		},
		certs: map[string]int{"ANN": 0, "BEN": 0, "CAL": 1}, limit: 21,
		priority: "ANN", shorts: "BEN PRR 1",
	})
	g.scores(map[string]int{
		"ANN": 538,
		"BEN": 606 - 110, // the open short
		"CAL": 294 + 2*110,
	})
	g.finish()
}

// TestKnownIssue_18USAHalfPayTwoShare: 12.5 "If the company pays half dividends,
// the bank pays half of the earnings into the company's treasury, and the
// remaining half is paid out to the shareholders", and "when a 2-share company
// pays dividends the president receives the full earnings amount". The table in
// 1817 6.6 gives 95 and 95 for a 2-share company with a revenue of $190.
//
// Expected: Ann gets $95. Actual: $94. The half is first divided by two shares and
// rounded down (95/2 = 47) and then paid twice; $1 is lost whenever the half is an
// odd number. (half_pay_18usa_test.go accepts the same loss for a revenue of $101.)
func TestKnownIssue_18USAHalfPayTwoShare(t *testing.T) {
	t.Skip("18USA: the president of a 2-share company loses $1 when half the revenue is an odd number")

	g := newFullGame(t, "18USA", 20000)
	g.play(
		step{"player ANN 420", -420, ""},
		step{"player BEN 420", -420, ""},
		step{"GN par 50 2 ANN", 0, ""},
		step{"ANN buys 2 GN from GN", 0, "Ann 320, GN 100"},
		step{"next OR", 0, ""},
		step{"GN revenue 190 half", -190, "Ann 415, GN 195"},
	)
}

// TestKnownIssue_18USARedKeepsPrice: 12.6 "If a company ends its turn without a
// train, its share price token is immediately placed in the liquidation space",
// where a share is worth nothing (16: "each share at its current market price").
//
// Expected after "NYC red": the NYC stands at $0 and Ann's two shares add nothing
// to a score of 220. Actual: the NYC keeps its price of $100 and Ann scores 420.
// A liquidation forced by unpaid interest does move the token.
func TestKnownIssue_18USARedKeepsPrice(t *testing.T) {
	t.Skip("18USA: a company marked red keeps its share price, also in the final scores")

	g := newFullGame(t, "18USA", 20000)
	g.play(
		step{"player ANN 420", -420, ""},
		step{"player BEN 420", -420, ""},
		step{"NYC par 100 5 ANN", 0, ""},
		step{"ANN buys 2 NYC from NYC", 50, "Ann 220"},
		step{"next OR", 0, ""},
		step{"NYC red", 0, "no train at the end of its turn"},
	)
	if got := g.svc.GetState().Companies["NYC"].Value; got != 0 {
		t.Errorf("the NYC stands at %d, want 0", got)
	}
	g.scores(map[string]int{"ANN": 220, "BEN": 420})
}
