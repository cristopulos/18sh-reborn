package application_test

import "testing"

// TestFullGame1846 plays a complete three-player game of 1846.
//
// The first two stock rounds and the operating rounds between them are the
// rulebook's "Detailed Example of Play"; every number the example states is
// checked. The game then goes on with a president dump, the 50% market limit, a
// corporation closing at $0, the lower certificate limit and the final scoring.
//
// Section numbers refer to the 1846 rules (1846.txt). Trains, track and tokens
// are entered as treasury changes, as the README describes. The independent
// railroads' own treasuries (Michigan Southern, Big 4) are kept on paper: the
// tracker does not hold them, so their half of the income stays in the bank
// here until a corporation buys the railroad.
//
// The share prices are one row: 0 10 20 30 40 50 60 70 80 90 100 112 124 137 150
// 165 180 195 212 230 ...
func TestFullGame1846(t *testing.T) {
	g := newFullGame(t, "1846", 6500) // 3 players: $6500 bank

	// --- Private Company distribution ---
	g.play(
		step{"player AMY 400", -400, "3 players start with $400; seating Amy, Bob, Carlos"},
		step{"player BOB 400", -400, ""},
		step{"player CARLOS 400", -400, ""},
		step{"buy MS AMY", 140, "Michigan Southern $60 + $80 debt = $140, Amy keeps $260"},
		step{"buy C&WI BOB", 60, "$60, pays $10"},
		step{"buy LSL BOB", 40, "$40, pays $15"},
		step{"buy MAIL BOB", 80, "listed at $80 ..."},
		step{"BOB cash +20", -20, "... but passed round to Bob for $60: 400-60-40-60 = $240"},
		step{"buy BIG4 CARLOS", 100, "Big 4 $40 + $60 debt = $100"},
		step{"buy MPC CARLOS", 60, "$60, pays $15: 400-100-60 = $240"},
	)

	// --- Stock Round 1 (Amy has the Priority Deal) ---
	g.play(
		step{"GT par 60", 0, "5.34 Amy launches the Grand Trunk at $60"},
		step{"AMY buys 2 GT from GT", 0, "president's certificate 2 x 60 = $120 to the GT"},
		step{"NYC par 80", 0, "Bob launches the New York Central at $80"},
		step{"BOB buys 2 NYC from NYC", 0, "2 x 80 = $160"},
		step{"IC par 80", 0, "Carlos launches the Illinois Central at $80, below the NYC"},
		step{"CARLOS buys 2 IC from IC", -80, "2 x 80 = $160, 5.35 plus one share price from the bank = $240"},
		step{"AMY buys 1 GT from GT", 0, "$60: Amy 260-120-60 = 80"},
		step{"BOB buys 1 NYC from NYC", 0, "$80: Bob 240-160-80 = 0"},
		step{"CARLOS buys 1 NYC from NYC", 0, "$80: Carlos 240-160-80 = 0"},
	)
	g.refuse("CARLOS sells 1 NYC", "5.23 the NYC has not operated and Carlos is not its president")
	g.play(
		step{"AMY buys 1 NYC from NYC", 0, "$80: Amy 0"},
		step{"BOB pass", 0, ""},
		step{"CARLOS pass", 0, ""},
		step{"AMY pass", 0, ""},
		step{"next OR", -40, "nothing in the market, nothing 100% owned: no price moves; income Bob 10+15 = $25, Carlos $15"},
	)
	g.check(table{
		round: "OR 1.1", bank: 5640, // 6500 - 40 (players) - 820 (treasuries)
		cash: map[string]int{"AMY": 0, "BOB": 25, "CARLOS": 15},
		corps: map[string]corp{
			"GT":  {cash: 180, price: 60, pres: "AMY", shares: "AMY 3, GT 7"},                   // 120+60
			"NYC": {cash: 400, price: 80, pres: "BOB", shares: "BOB 3, CARLOS 1, AMY 1, NYC 5"}, // 5 x 80
			"IC":  {cash: 240, price: 80, pres: "CARLOS", shares: "CARLOS 2, IC 8"},             // 2 x 80 + 80
		},
		// 5.41: privates count. Amy MS, GT president + 1, NYC 1; Bob 3 privates,
		// NYC president + 1; Carlos 2 privates, IC president, NYC 1.
		certs:    map[string]int{"AMY": 4, "BOB": 5, "CARLOS": 4},
		limit:    14,          // 3 players, 5 corporations in play
		order:    "GT NYC IC", // 6.1 first operating round: reverse price order, NYC still before IC
		priority: "BOB",       // Amy was the last to buy
	})

	// --- Operating Round 1.1 ---
	g.play(
		step{"AMY cash +30", -30, "Michigan Southern runs $60, half to Amy"},
		step{"CARLOS cash +20", -20, "Big 4 runs $40, half to Carlos"},
	)
	g.refuse("GT sells 4 GT", "6.31 at most as many as players hold (3) less the market's (0)")
	g.play(
		step{"GT sells 2 GT", -100, "6.31 issues 2 at one value less: 2 x 50, treasury 280"},
		step{"GT cash -40", 40, "track to Toledo"},
		step{"GT cash -80", 80, "token in Toledo"},
		step{"GT revenue 0 keep", 0, "6.75 no payout: 60 -> 50"},
		step{"GT cash -160", 160, "two 2-trains: 280-40-80-160 = 0"},
		step{"GT done", 0, ""},
		step{"NYC sells 4 NYC", -280, "issues 4 x 70, treasury 680"},
		step{"NYC cash -40", 40, "track to Cleveland"},
		step{"NYC revenue 0 keep", 0, "80 -> 70"},
		step{"NYC cash -240", 240, "three 2-trains"},
		step{"NYC cash -160", 160, "a 3/5 train: 680-40-240-160 = 240"},
		step{"NYC done", 0, ""},
	)
	g.refuse("IC sells 3 IC", "6.31 players hold only 2 IC shares")
	g.play(
		step{"IC sells 2 IC", -140, "issues 2 x 70, treasury 380"},
		step{"IC revenue 0 keep", 0, "80 -> 70, again below the NYC"},
		step{"IC cash -160", 160, "a 3/5 train: 220"},
		step{"IC done", 0, ""},
	)
	g.check(table{
		round: "OR 1.1", bank: 5950, // 6500 - 90 - 460
		cash: map[string]int{"AMY": 30, "BOB": 25, "CARLOS": 35},
		corps: map[string]corp{
			"GT":  {cash: 0, price: 50, pres: "AMY", shares: "AMY 3, POOL 2, GT 5"},
			"NYC": {cash: 240, price: 70, pres: "BOB", shares: "BOB 3, CARLOS 1, AMY 1, POOL 4, NYC 1"},
			"IC":  {cash: 220, price: 70, pres: "CARLOS", shares: "CARLOS 2, POOL 2, IC 6"},
		},
		certs: map[string]int{"AMY": 4, "BOB": 5, "CARLOS": 4}, limit: 14,
		order: "GT NYC IC", priority: "BOB",
	})

	// --- Operating Round 1.2 ---
	g.play(step{"next OR", -40, "income Bob $25, Carlos $15"})
	g.check(table{
		round: "OR 1.2", bank: 5910,
		cash: map[string]int{"AMY": 30, "BOB": 50, "CARLOS": 50},
		corps: map[string]corp{
			"GT":  {cash: 0, price: 50, pres: "AMY", shares: "AMY 3, POOL 2, GT 5"},
			"NYC": {cash: 240, price: 70, pres: "BOB", shares: "BOB 3, CARLOS 1, AMY 1, POOL 4, NYC 1"},
			"IC":  {cash: 220, price: 70, pres: "CARLOS", shares: "CARLOS 2, POOL 2, IC 6"},
		},
		certs: map[string]int{"AMY": 4, "BOB": 5, "CARLOS": 4}, limit: 14,
		order: "NYC IC GT", priority: "BOB", // now in normal, descending price order
	})
	g.play(
		step{"AMY cash +35", -35, "Michigan Southern runs $70 (its paper treasury 70-60+35 = 45)"},
		step{"CARLOS cash +25", -25, "Big 4 runs $50"},
		step{"NYC buy LSL 40", 0, "6.91 NYC buys the Lake Shore Line from Bob; Bob income 25 -> 10"},
		step{"NYC cash -20", 20, "track to Toledo"},
		step{"NYC cash -100", 100, "upgrades Detroit, 40 + 60"},
		step{"NYC cash -80", 80, "token in Detroit: 240-40-20-100-80 = 0"},
		// 6.71 half of 370 = 185: retains 180, pays 190 = $19 a share. Bob 57,
		// Carlos 19, Amy 19, NYC's own share 19; the market's 4 x 19 stay in the bank.
		// 6.75 the payout of 190 is at least twice the price of 70: 70 -> 80 -> 90.
		step{"NYC revenue 370 half", -(180 + 19 + 57 + 19 + 19), "370 half"},
		step{"NYC buy MAIL 80", 0, "6.91 NYC buys the Mail Contract"},
		step{"NYC buy C&WI 60", 0, "6.91 NYC buys the C&WI: 199-80-60 = 59; Bob income 10 -> 0"},
		step{"NYC done", 0, ""},
		step{"IC cash -80", 80, "token in Terre Haute"},
		step{"IC cash -40", 40, "track"},
		step{"IC buy MPC 60", 0, "6.91 IC buys the Meat Packing Co.: 220-80-40-60 = 40"},
		// $14 a share: Carlos 28, IC's 6 treasury shares 84, the market's 28 stay in
		// the bank. 140 is exactly twice the price: 70 -> 80 -> 90.
		step{"IC revenue 140 dividend", -(28 + 84), "140 full"},
		step{"IC done", 0, ""},
		// $16 a share: Amy 48, GT's 5 treasury shares 80, the market's 32 stay in the
		// bank. 160 is more than twice 50: 50 -> 60 -> 70.
		step{"GT revenue 160 dividend", -(48 + 80), "160 full"},
		step{"GT buy MS 60", 0, "6.91 GT buys the Michigan Southern at its $60 list price ..."},
		step{"GT cash +45", -45, "... and takes over its paper treasury: 80-60+45 = 65"},
		step{"GT done", 0, ""},
	)
	afterOR2 := table{
		round: "OR 1.2", bank: 5591, // 6500 - 661 - 248
		cash: map[string]int{
			"AMY":    192, // 65 MS + 19 NYC + 48 GT + 60 for the MS
			"BOB":    287, // 50 privates + 40 LSL + 57 NYC + 140 C&WI and Mail
			"CARLOS": 182, // 30 privates + 45 Big 4 + 19 NYC + 60 MPC + 28 IC
		},
		corps: map[string]corp{
			"GT":  {cash: 65, price: 70, pres: "AMY", shares: "AMY 3, POOL 2, GT 5"},
			"NYC": {cash: 59, price: 90, pres: "BOB", shares: "BOB 3, CARLOS 1, AMY 1, POOL 4, NYC 1"},
			"IC":  {cash: 124, price: 90, pres: "CARLOS", shares: "CARLOS 2, POOL 2, IC 6"},
		},
		// The private companies now belong to corporations and no longer count (5.42);
		// see TestRule_PrivateSoldToCorporation. Amy GT president + 1, NYC 1; Bob NYC
		// president + 1; Carlos IC president, NYC 1, Big 4.
		certs: map[string]int{"AMY": 3, "BOB": 2, "CARLOS": 3},
		limit: 14, order: "NYC IC GT", priority: "BOB",
	}
	g.check(afterOR2)

	// --- Stock Round 2 ---
	g.play(
		step{"next SR", 0, "Bob has the Priority Deal"},
		step{"BOB buys 1 NYC", 90, "from the market, paid to the bank"},
		step{"CARLOS buys 1 NYC", 90, ""},
		step{"AMY buys 1 NYC", 90, ""},
		step{"BOB buys 1 NYC", 90, "287-180 = 107"},
		step{"CARLOS buys 1 NYC from NYC", 0, "the last share, $90 to the NYC: Carlos 2, NYC 149"},
		step{"AMY buys 1 GT from GT", 0, "$70 to the GT: Amy 32, GT 135"},
		step{"BOB buys 1 GT", 70, "from the market: Bob 37"},
		step{"CARLOS pass", 0, ""},
		step{"AMY pass", 0, ""},
		step{"BOB pass", 0, ""},
		// 5.52: NYC is 100% owned by players, 90 -> 100. GT (1 share) and IC (2) have
		// shares in the market: one column each, 70 -> 60 and 90 -> 80.
		step{"next OR", -40, "company income: NYC 15+10 = 25 (LSL, C&WI), IC 15 (MPC); only the Big 4's own run stays on paper"},
	)
	g.check(table{
		round: "OR 2.1", bank: 5981, // 6500 - 71 - 408 - 40 income
		cash: map[string]int{"AMY": 32, "BOB": 37, "CARLOS": 2},
		corps: map[string]corp{
			"GT":  {cash: 135, price: 60, pres: "AMY", shares: "AMY 4, BOB 1, POOL 1, GT 4"},
			"NYC": {cash: 174, price: 100, pres: "BOB", shares: "BOB 5, CARLOS 3, AMY 2"},
			"IC":  {cash: 139, price: 80, pres: "CARLOS", shares: "CARLOS 2, POOL 2, IC 6"},
		},
		limit: 14, order: "NYC IC GT", priority: "CARLOS",
	})
	// "Looking Ahead": Amy $472, Bob $597, Carlos ~$562 of which ~$100 is the Big 4.
	g.worth(map[string]int{"AMY": 32 + 200 + 240, "BOB": 37 + 500 + 60, "CARLOS": 2 + 300 + 160})

	// The example ends here; from now on the game is our own.

	// --- Operating Round 2.1 ---
	g.play(
		step{"CARLOS cash +25", -25, "Big 4 runs $50"},
		// Half of 500: 250 retained, $25 a share: Bob 125, Carlos 75, Amy 50.
		// 250 is at least twice 100 (three columns need a price of 165): 100 -> 112 -> 124.
		step{"NYC revenue 500 half", -500, "treasury 149+250 = 399"},
		step{"NYC done", 0, ""},
		// Half of 110 = 55: 50 retained, $6 a share: Carlos 12, IC's 6 shares 36, the
		// market's 12 stay in the bank. 60 is between 40 and 80: the price stays.
		step{"IC revenue 110 half", -(50 + 36 + 12), "treasury 124+86 = 210"},
		step{"IC done", 0, ""},
		step{"GT cash -80", 80, "a token: 135-80 = 55"},
		step{"GT revenue 0 keep", 0, "60 -> 50"},
		step{"GT done", 0, ""},
	)
	g.check(table{
		round: "OR 2.1", bank: 5438, // 6500 - 398 - 664
		cash: map[string]int{"AMY": 82, "BOB": 162, "CARLOS": 114},
		corps: map[string]corp{
			"GT":  {cash: 55, price: 50, pres: "AMY", shares: "AMY 4, BOB 1, POOL 1, GT 4"},
			"NYC": {cash: 424, price: 124, pres: "BOB", shares: "BOB 5, CARLOS 3, AMY 2"},
			"IC":  {cash: 225, price: 80, pres: "CARLOS", shares: "CARLOS 2, POOL 2, IC 6"},
		},
		limit: 14, order: "NYC IC GT", priority: "CARLOS",
	})

	// --- Operating Round 2.2: phase III begins, the private companies close ---
	g.play(
		step{"next OR", -40, "company income again: NYC 25 (LSL, C&WI), IC 15 (MPC)"},
		step{"CARLOS cash +25", -25, "Big 4 runs $50 for the last time"},
		// 250 paid is just over twice 124 (248): 124 -> 137 -> 150.
		step{"NYC revenue 500 half", -500, "Bob 125, Carlos 75, Amy 50, treasury 649"},
		step{"NYC cash -500", 500, "a phase III train: 149"},
		step{"closeprivates", 0, "phase III: all private companies close"},
		step{"NYC done", 0, ""},
		step{"IC buys 2 IC", 180, "6.32 redeems 2 at one value more than 80: 2 x 90, treasury 30"},
		// $16 a share: Carlos 32, IC's 8 shares 128. 160 is twice 80: 80 -> 90 -> 100.
		step{"IC revenue 160 dividend", -160, "treasury 158"},
		step{"IC done", 0, ""},
		step{"GT sells 2 GT", -80, "6.31 issues 2 at one value less than 50: 2 x 40"},
		step{"GT cash -40", 40, "track: 55+80-40 = 95"},
		step{"GT revenue 0 keep", 0, "50 -> 40"},
		step{"GT done", 0, ""},
	)
	g.check(table{
		round: "OR 2.2", bank: 5353, // 6500 - 745 - 402
		cash: map[string]int{"AMY": 132, "BOB": 287, "CARLOS": 246},
		corps: map[string]corp{
			"GT":  {cash: 95, price: 40, pres: "AMY", shares: "AMY 4, BOB 1, POOL 3, GT 2"},
			"NYC": {cash: 199, price: 150, pres: "BOB", shares: "BOB 5, CARLOS 3, AMY 2"},
			"IC":  {cash: 188, price: 100, pres: "CARLOS", shares: "CARLOS 2, IC 8"},
		},
		// Amy GT president + 2, NYC 2; Bob NYC president + 3, GT 1; Carlos IC president, NYC 3.
		certs: map[string]int{"AMY": 5, "BOB": 5, "CARLOS": 4}, limit: 14,
		order: "NYC IC GT", priority: "CARLOS",
	})

	g.saveAndLoad()

	// --- Stock Round 3: the 50% market limit, a presidency lost by a purchase ---
	g.play(
		step{"next SR", 0, "Carlos has the Priority Deal"},
		step{"CARLOS buys 1 IC from IC", 0, "$100: Carlos 146, IC 258"},
		step{"AMY buys 1 IC from IC", 0, "$100: Amy 32, IC 358"},
		step{"BOB buys 1 GT from GT", 0, "$40: Bob 247, GT 135"},
		step{"CARLOS sells 1 NYC", -150, "5.22 not the president: the price stays at 150; Carlos 296"},
	)
	g.refuse("CARLOS buys 1 NYC", "5.38 sold in this stock round")
	g.play(step{"CARLOS buys 1 IC from IC", 0, "$100: Carlos 196, IC 458"})
	g.refuse("AMY sells 3 GT", "5.25 the market holds 3 and may hold at most 5 (50%)")
	g.play(
		step{"AMY sells 2 GT", -80, "2 x 40; the president sold: one column, 40 -> 30; Amy 112"},
		step{"BOB buys 1 GT from GT", 0, "$30: Bob 217, GT 165; 5.37 Bob has 3, Amy 2: Bob is president"},
		step{"CARLOS pass", 0, ""},
	)
	g.refuse("AMY sells 1 GT", "5.25 the market already holds 50%")
	g.play(
		step{"AMY pass", 0, ""},
		step{"BOB pass", 0, ""},
		// 5.52: NYC has 1 share in the market 150 -> 137; GT has 5, still one column
		// only: 30 -> 20; IC has treasury shares and none in the market: stays.
		step{"next OR", 0, ""},
	)
	g.check(table{
		round: "OR 3.1", bank: 5123, // 6500 - 605 - 772
		cash: map[string]int{"AMY": 112, "BOB": 217, "CARLOS": 196},
		corps: map[string]corp{
			"GT":  {cash: 165, price: 20, pres: "BOB", shares: "BOB 3, AMY 2, POOL 5"},
			"NYC": {cash: 199, price: 137, pres: "BOB", shares: "BOB 5, CARLOS 2, AMY 2, POOL 1"},
			"IC":  {cash: 488, price: 100, pres: "CARLOS", shares: "CARLOS 4, AMY 1, IC 5"},
		},
		// Amy NYC 2, IC 1, GT 2; Bob NYC 4 (president + 3), GT 2; Carlos NYC 2, IC 3.
		certs: map[string]int{"AMY": 5, "BOB": 6, "CARLOS": 5}, limit: 14,
		order: "NYC IC GT", priority: "CARLOS", // Bob was the last to buy
	})

	// --- Operating Round 3.1 ---
	g.play(
		// $27 a share: Bob 135, Carlos 54, Amy 54, the market's 27 stay in the bank.
		// 270 is under twice 137 (274): one column, 137 -> 150.
		step{"NYC revenue 270 dividend", -(135 + 54 + 54), ""},
		step{"NYC done", 0, ""},
		// $4 a share: Carlos 16, Amy 4, IC 20. 40 is under half of 100: 100 -> 90.
		step{"IC revenue 40 dividend", -40, "6.75 a payout below half the price drops it"},
		step{"IC done", 0, ""},
		step{"GT revenue 0 keep", 0, "20 -> 10"},
		step{"GT done", 0, ""},
	)
	g.check(table{
		round: "OR 3.1", bank: 4840, // 6500 - 868 - 792
		cash: map[string]int{"AMY": 170, "BOB": 352, "CARLOS": 266},
		corps: map[string]corp{
			"GT":  {cash: 165, price: 10, pres: "BOB", shares: "BOB 3, AMY 2, POOL 5"},
			"NYC": {cash: 199, price: 150, pres: "BOB", shares: "BOB 5, CARLOS 2, AMY 2, POOL 1"},
			"IC":  {cash: 508, price: 90, pres: "CARLOS", shares: "CARLOS 4, AMY 1, IC 5"},
		},
		certs: map[string]int{"AMY": 5, "BOB": 6, "CARLOS": 5}, limit: 14,
		order: "NYC IC GT", priority: "CARLOS",
	})

	// --- Operating Round 3.2: the Grand Trunk closes ---
	g.play(
		step{"next OR", 0, ""},
		// Retains 150, $15 a share: Bob 75, Carlos 30, Amy 30, market 15 stays in the
		// bank. 150 equals the price: one column, 150 -> 165.
		step{"NYC revenue 300 half", -(150 + 75 + 30 + 30), "treasury 299"},
		step{"NYC done", 0, ""},
		// $27 a share: Carlos 108, Amy 27, IC 135. 270 is three times 90, but three
		// columns need a price of 165 or more: 90 -> 100 -> 112.
		step{"IC revenue 270 dividend", -270, "treasury 613"},
		step{"IC done", 0, ""},
		step{"GT revenue 0 keep", 165, "10 -> 0: 5.26 the GT closes, its $165 go to the bank, its shares are lost"},
	)
	g.check(table{
		round: "OR 3.2", bank: 4450, // 6500 - 1138 - 912
		cash: map[string]int{"AMY": 227, "BOB": 427, "CARLOS": 404},
		corps: map[string]corp{
			"NYC": {cash: 349, price: 165, pres: "BOB", shares: "BOB 5, CARLOS 2, AMY 2, POOL 1"},
			"IC":  {cash: 643, price: 112, pres: "CARLOS", shares: "CARLOS 4, AMY 1, IC 5"},
		},
		certs: map[string]int{"AMY": 3, "BOB": 4, "CARLOS": 5},
		limit: 11, // 8.2: four corporations left with 3 players
		order: "NYC IC", priority: "CARLOS",
	})

	// --- Stock Round 4: a president dump, the 60% limit, the lower certificate limit ---
	g.play(
		step{"next SR", 0, ""},
		step{"C&O par 40", 0, "Carlos launches the Chesapeake & Ohio at $40"},
		step{"CARLOS buys 2 C&O from C&O", 0, "2 x 40: Carlos 324, C&O 80"},
		step{"AMY buys 1 IC from IC", 0, "$112: Amy 115, IC 725; Amy has 2 IC"},
		step{"BOB buys 1 NYC", 165, "from the market: Bob 262, 6 NYC shares"},
		// 5.24: Carlos sells 3 of 4 IC shares; Amy has 2 and takes the president's
		// certificate. One president's sale is one column, however many shares.
		step{"CARLOS sells 3 IC", -336, "3 x 112: Carlos 660, 112 -> 100, Amy is president"},
	)
	g.refuse("CARLOS buys 1 IC", "5.38 sold in this stock round")
	g.play(
		step{"CARLOS buys 1 C&O from C&O", 0, "$40: Carlos 620, C&O 120"},
		step{"AMY sells 1 NYC", -165, "not the president: stays at 165; Amy 280"},
		step{"AMY buys 1 IC", 100, "from the market: Amy 180, 3 IC shares"},
	)
	g.refuse("BOB buys 1 NYC", "5.36 Bob already holds 60%")
	g.play(
		step{"BOB buys 1 C&O from C&O", 0, "$40: Bob 222, C&O 160"},
		step{"B&O par 40", 0, "Carlos launches the Baltimore & Ohio at $40, below the C&O"},
		step{"CARLOS buys 2 B&O from B&O", 0, "Carlos 540, B&O 80"},
		step{"AMY pass", 0, ""},
		step{"BOB pass", 0, ""},
		step{"CARLOS buys 1 C&O from C&O", 0, "4 shares: Carlos 500, C&O 200"},
		step{"CARLOS buys 1 C&O from C&O", 0, "5 shares: Carlos 460, C&O 240 (the others pass)"},
		step{"CARLOS buys 1 C&O from C&O", 0, "6 shares: Carlos 420, C&O 280"},
	)
	g.refuse("CARLOS buys 1 C&O from C&O", "5.36 Carlos already holds 60%")
	g.play(
		step{"CARLOS buys 1 B&O from B&O", 0, "3 shares: Carlos 380, B&O 120"},
		step{"CARLOS buys 1 B&O from B&O", 0, "4 shares: Carlos 340, B&O 160; the 11th certificate"},
	)
	g.refuse("CARLOS buys 1 B&O from B&O", "8.2 the limit is now 11; before the GT closed it was 14")
	g.play(
		step{"AMY pass", 0, ""},
		step{"BOB pass", 0, ""},
		step{"CARLOS pass", 0, ""},
		step{"next OR", 0, "5.52 NYC 1 in the market 165 -> 150, IC 2 in the market 100 -> 90"},
	)
	g.check(table{
		round: "OR 4.1", bank: 4214, // 6500 - 822 - 1464
		cash: map[string]int{"AMY": 180, "BOB": 222, "CARLOS": 340},
		corps: map[string]corp{
			"NYC": {cash: 349, price: 150, pres: "BOB", shares: "BOB 6, CARLOS 2, AMY 1, POOL 1"},
			"IC":  {cash: 755, price: 90, pres: "AMY", shares: "AMY 3, CARLOS 1, POOL 2, IC 4"},
			"C&O": {cash: 280, price: 40, pres: "CARLOS", shares: "CARLOS 6, BOB 1, C&O 3"},
			"B&O": {cash: 160, price: 40, pres: "CARLOS", shares: "CARLOS 4, B&O 6"},
		},
		// Amy NYC 1, IC president + 1. Bob NYC president + 4, C&O 1.
		// Carlos NYC 2, IC 1, C&O president + 4, B&O president + 2 = 11.
		certs: map[string]int{"AMY": 3, "BOB": 6, "CARLOS": 11}, limit: 11,
		order: "NYC IC C&O B&O", priority: "AMY", // Carlos was the last to buy
	})

	// --- Operating Round 4.1 ---
	g.play(
		// $46 a share: Bob 276, Carlos 92, Amy 46, market 46 stays in the bank. 460 is
		// over three times 150, but the price is below 165: 150 -> 165 -> 180.
		step{"NYC revenue 460 dividend", -(276 + 92 + 46), ""},
		step{"NYC done", 0, ""},
		// Half of 90 = 45: 40 retained, $5 a share: Amy 15, Carlos 5, IC 20, market 10
		// stays in the bank. 50 is over half of 90: the price stays.
		step{"IC revenue 90 half", -(40 + 15 + 5 + 20), "treasury 725+60 = 785"},
		step{"IC done", 0, ""},
		step{"C&O revenue 0 keep", 0, "40 -> 30"},
		step{"C&O done", 0, ""},
		step{"B&O cash -80", 80, "a token: 80"},
		step{"B&O revenue 0 keep", 0, "40 -> 30, below the C&O"},
		step{"B&O done", 0, ""},
	)
	g.check(table{
		round: "OR 4.1", bank: 3800, // 6500 - 1256 - 1444
		cash: map[string]int{"AMY": 241, "BOB": 498, "CARLOS": 437},
		corps: map[string]corp{
			"NYC": {cash: 349, price: 180, pres: "BOB", shares: "BOB 6, CARLOS 2, AMY 1, POOL 1"},
			"IC":  {cash: 815, price: 90, pres: "AMY", shares: "AMY 3, CARLOS 1, POOL 2, IC 4"},
			"C&O": {cash: 280, price: 30, pres: "CARLOS", shares: "CARLOS 6, BOB 1, C&O 3"},
			"B&O": {cash: 80, price: 30, pres: "CARLOS", shares: "CARLOS 4, B&O 6"},
		},
		certs: map[string]int{"AMY": 3, "BOB": 6, "CARLOS": 11}, limit: 11,
		order: "NYC IC C&O B&O", priority: "AMY",
	})

	// --- Operating Round 4.2, the last of the game ---
	g.play(
		step{"next OR", 0, ""},
		// $54 a share: Bob 324, Carlos 108, Amy 54, market 54 stays in the bank. 540 is
		// three times 180 and the price is at least 165: 180 -> 195 -> 212 -> 230.
		step{"NYC revenue 540 dividend", -(324 + 108 + 54), ""},
		step{"NYC done", 0, ""},
		// $18 a share: Amy 54, Carlos 18, IC 72, market 36 stays in the bank. 180 is
		// twice 90: 90 -> 100 -> 112.
		step{"IC revenue 180 dividend", -(54 + 18 + 72), "treasury 857"},
		step{"IC done", 0, ""},
		// $6 a share: Carlos 36, Bob 6, C&O 18. 60 is twice 30: 30 -> 40 -> 50.
		step{"C&O revenue 60 dividend", -60, "treasury 298"},
		step{"C&O done", 0, ""},
		step{"B&O revenue 0 keep", 0, "30 -> 20"},
		step{"B&O done", 0, ""},
	)
	g.check(table{
		round: "OR 4.2", bank: 3110, // 6500 - 1856 - 1534
		cash: map[string]int{"AMY": 349, "BOB": 828, "CARLOS": 599},
		corps: map[string]corp{
			"NYC": {cash: 349, price: 230, pres: "BOB", shares: "BOB 6, CARLOS 2, AMY 1, POOL 1"},
			"IC":  {cash: 887, price: 112, pres: "AMY", shares: "AMY 3, CARLOS 1, POOL 2, IC 4"},
			"C&O": {cash: 298, price: 50, pres: "CARLOS", shares: "CARLOS 6, BOB 1, C&O 3"},
			"B&O": {cash: 80, price: 20, pres: "CARLOS", shares: "CARLOS 4, B&O 6"},
		},
		certs: map[string]int{"AMY": 3, "BOB": 6, "CARLOS": 11}, limit: 11,
		order: "NYC IC C&O B&O", priority: "AMY",
	})

	// 10.3: cash plus shares. The private companies are gone.
	g.scores(map[string]int{
		"AMY":    349 + 230 + 3*112,               // 915
		"BOB":    828 + 6*230 + 50,                // 2258
		"CARLOS": 599 + 2*230 + 112 + 6*50 + 4*20, // 1551
	})
	g.finish()
}
