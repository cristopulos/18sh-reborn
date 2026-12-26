package application_test

import "testing"

// TestFullGame1830 plays a complete four-player game of 1830: the rulebook's
// private company auction (1.2), four stock rounds and six operating rounds. The
// second stock round contains the "Al and Kurt" example (5.3) and the third a
// president dump by sale; the game also visits the yellow, orange and brown
// zones and the edges of the market.
//
// Section numbers refer to the 1830 rules (1830.txt). Market boxes are written
// R<row>c<column>, both counted from 0 at the top left. A sale moves the token
// one row down per share, a dividend one column right, no dividend one column
// left, and a company held entirely by players one row up after a stock round.
//
//	      c0  c1  c2  c3  c4  c5  c6  c7  c8  c9 c10
//	R0    60y 67  71  76  82  90 100 112 126 142 160
//	R1    53y 60y 66  70  76  82  90 100 112 126 142
//	R2    46y 55y 60y 65  70  76  82  90 100 111 125
//	R3    39o 48y 54y 60y 66  71  76  82  90 100 110
//	R4    32o 41o 48y 55y 62  67  71  76  82  90 100
//	R5    25b 34o 42o 50y 58y 65  67  71  75  80
//	R6    18b 27b 36o 45o 54y 63  67  69  70
//	R7    10b 20b 30b 40o 50y 60y 67  68
//	R8        10b 20b 30b 40o 50y 60y
//	R9            10b 20b 30b 40o 50y
//	R10               10b 20b 30b 40o
//
// y = yellow, o = orange, b = brown. Par boxes are column 6 of R0 to R5.
func TestFullGame1830(t *testing.T) {
	g := newFullGame(t, "1830", 12000)

	// --- Private company auction: the example of 1.2 ---
	// The tracker charges face value; what an auction adds is paid by hand. Gerald's
	// Mohawk & Hudson is entered last because it was the last ordinary purchase,
	// which gives Dave the priority deal.
	g.play(
		step{"player GERALD 600", -600, "4 players start with $600; seating Gerald, Dave, Bruce, Alex"},
		step{"player DAVE 600", -600, ""},
		step{"player BRUCE 600", -600, ""},
		step{"player ALEX 600", -600, ""},
		step{"buy SVN DAVE", 20, "pays $5"},
		step{"buy C&SL ALEX", 40, "pays $10"},
		step{"buy D&H BRUCE", 70, "pays $15"},
		step{"BRUCE cash -25", 25, "won at $95: 600-95 = 505"},
		step{"buy C&A ALEX", 160, "pays $25"},
		step{"ALEX cash -52", 52, "won at $212: 600-40-212 = 348"},
		step{"buy B&O DAVE", 220, "pays $30"},
		step{"DAVE cash -5", 5, "won at $225: 600-20-225 = 355"},
		step{"buy M&H GERALD", 110, "pays $20: 600-110 = 490"},
		// The BO private company brings the B&O president's certificate for free. Dave
		// sets the par value at $100; the tracker charges 2 x 100, so Dave gets it first.
		step{"DAVE cash +200", -200, "the certificate is free ..."},
		step{"B&O par 100 10 DAVE", 200, "... Dave still has $355"},
	)

	// --- Stock Round 1 (Dave has the priority deal). No sales in this round. ---
	// Shares of the initial offering cost par, paid to the bank. When 60% are sold
	// the company floats and gets ten times par from the bank.
	g.play(
		step{"DAVE buys 1 B&O from B&O", 100, "B&O 30%: Dave 255"},
		step{"NYC par 71 10 BRUCE", 142, "Bruce 505-142 = 363"},
		step{"ALEX buys 1 NYC from NYC", 71, "Alex 277"},
		step{"GERALD buys 1 B&O from B&O", 100, "B&O 40%: Gerald 390"},
		step{"DAVE buys 1 B&O from B&O", 100, "50%: Dave 155"},
		step{"BRUCE buys 1 NYC from NYC", 71, "NYC 40%: Bruce 292"},
		step{"ALEX buys 1 NYC from NYC", 71, "50%: Alex 206"},
		step{"GERALD buys 1 NYC from NYC", 71 - 710, "60%: the NYC floats with $710; Gerald 319"},
		step{"DAVE buys 1 B&O from B&O", 100 - 1000, "60%: the B&O floats with $1000; Dave 55"},
	)
	g.refuse("GERALD sells 1 B&O", "5.1 certificates may not be sold in the first stock round")
	g.play(
		step{"BRUCE buys 1 NYC from NYC", 71, "70%: Bruce 221"},
		step{"ALEX buys 1 NYC from NYC", 71, "80%: Alex 135"},
		step{"GERALD buys 1 NYC from NYC", 71, "90%: Gerald 248"},
		step{"DAVE pass", 0, ""},
		step{"BRUCE buys 1 NYC from NYC", 71, "100%: Bruce 150"},
		step{"ALEX pass", 0, ""},
		step{"GERALD buys 1 B&O from B&O", 100, "B&O 70%: Gerald 148"},
		step{"DAVE pass", 0, ""},
		step{"BRUCE pass", 0, ""},
		step{"ALEX pass", 0, ""},
		step{"GERALD pass", 0, ""},
		// 4.5: the NYC is owned entirely by players and goes up, R4c6 71 -> R3c6 76.
		// Income: Gerald 20, Dave 5+30, Bruce 15, Alex 10+25.
		step{"next OR", -105, ""},
	)
	g.check(table{
		round: "OR 1.1", bank: 9697, // 12000 - 593 - 1710
		cash: map[string]int{"GERALD": 168, "DAVE": 90, "BRUCE": 165, "ALEX": 170},
		corps: map[string]corp{
			"B&O": {cash: 1000, price: 100, pres: "DAVE", shares: "DAVE 5, GERALD 2, B&O 3"},
			"NYC": {cash: 710, price: 76, pres: "BRUCE", shares: "BRUCE 5, ALEX 3, GERALD 2"},
		},
		// Private companies count, the president's certificate counts once. (Alex also
		// has the free PRR share, which the tracker can only enter once the PRR has a
		// par value, so that count is left out here.)
		certs: map[string]int{"GERALD": 5, "DAVE": 6, "BRUCE": 5},
		limit: 16, // 4 players
		order: "B&O NYC", priority: "DAVE",
	})

	// --- Operating Round 1.1 ---
	g.play(
		step{"B&O revenue 0 keep", 0, "no train, no dividend: R0c6 100 -> R0c5 90"},
		step{"B&O cash -160", 160, "two 2-trains: 840. Its first train closes the BO private company (3.2)"},
		// The tracker cannot close one private company: TestKnownIssue_1830BOPrivateCloses.
		// Dave's income is corrected by hand; the certificate count is not checked until
		// all private companies have closed.
		step{"DAVE income 5", 0, "only the Schuylkill Valley is left"},
		step{"B&O done", 0, ""},
		step{"NYC cash -80", 80, "a tile across water"},
		step{"NYC revenue 0 keep", 0, "R3c6 76 -> R3c5 71"},
		step{"NYC cash -240", 240, "three 2-trains: 710-80-240 = 390"},
		step{"NYC done", 0, ""},
	)
	g.check(table{
		round: "OR 1.1", bank: 10177, // 12000 - 593 - 1230
		cash: map[string]int{"GERALD": 168, "DAVE": 90, "BRUCE": 165, "ALEX": 170},
		corps: map[string]corp{
			"B&O": {cash: 840, price: 90, pres: "DAVE", shares: "DAVE 5, GERALD 2, B&O 3"},
			"NYC": {cash: 390, price: 71, pres: "BRUCE", shares: "BRUCE 5, ALEX 3, GERALD 2"},
		},
		certs: map[string]int{"GERALD": 5, "BRUCE": 5}, limit: 16,
		order: "B&O NYC", priority: "DAVE",
	})

	// --- Stock Round 2: the example of 5.3, Dave plays Al and Alex plays Kurt ---
	g.play(
		step{"next SR", 0, ""},
		step{"DAVE sells 2 B&O", -180, "2 x 90, then two rows down: R0c5 90 -> R2c5 76; Dave 270"},
		step{"PRR par 82 10 DAVE", 164, "Al buys the president's certificate at a par of $82; Dave 106"},
		step{"ALEX cash +82", -82, "Kurt already has the PRR share that came with the C&A for free ..."},
		step{"ALEX buys 1 PRR from PRR", 82, "... entered now: Alex still 170"},
		step{"C&O par 71 10 BRUCE", 142, "the C&O token goes to R4c6 71; Bruce 23"},
		step{"ALEX buys 1 PRR from PRR", 82, "Kurt buys one, both have 2 shares; Alex 88"},
		step{"GERALD buys 1 B&O", 76, "from the pool; Gerald 92, 3 shares, as many as Dave"},
		step{"DAVE buys 1 PRR from PRR", 82, "Al buys a third; Dave 24"},
		step{"BRUCE pass", 0, ""},
		step{"ALEX sells 2 PRR", -164, "Kurt sells both for $164: R2c6 82 -> R4c6 71, under the C&O; Alex 252"},
	)
	g.refuse("ALEX buys 1 PRR", "5.1 sold in this stock round")
	g.play(
		step{"ALEX buys 1 C&O from C&O", 71, "C&O 30%: Alex 181"},
		step{"GERALD buys 1 B&O", 76, "4 shares against Dave's 3: Gerald becomes president (5.4); Gerald 16"},
		step{"DAVE sells 1 B&O", -76, "R2c5 76 -> R3c5 71; Dave 100"},
		// Al's 4 shares and the 2 in the pool are 60%: floated with 10 x 82 = $820, not
		// 10 x 71.
		step{"DAVE buys 1 PRR from PRR", 82 - 820, "a share of the offering costs $82, not $71; Dave 18"},
		step{"BRUCE sells 1 NYC", -71, "R3c5 71 -> R4c5 67; Bruce 94"},
		step{"BRUCE buys 1 C&O from C&O", 71, "40%: Bruce 23"},
		step{"ALEX buys 1 C&O from C&O", 71, "50%: Alex 110"},
		step{"GERALD sells 1 NYC", -67, "R4c5 67 -> R5c5 65; Gerald 83"},
		step{"GERALD buys 1 C&O from C&O", 71 - 710, "60%: the C&O floats with $710; Gerald 12"},
		step{"DAVE pass", 0, ""},
		step{"BRUCE pass", 0, ""},
		step{"ALEX buys 1 C&O from C&O", 71, "3 shares, as many as Bruce, who stays president; Alex 39"},
		step{"GERALD pass", 0, ""},
		step{"DAVE pass", 0, ""},
		step{"BRUCE pass", 0, ""},
		step{"ALEX pass", 0, ""},
		step{"next OR", -75, "income Gerald 20, Dave 5, Bruce 15, Alex 35"},
	)
	g.check(table{
		round: "OR 2.1", bank: 9073, // 12000 - 167 - 2760
		cash: map[string]int{"GERALD": 32, "DAVE": 23, "BRUCE": 38, "ALEX": 74},
		corps: map[string]corp{
			"B&O": {cash: 840, price: 71, pres: "GERALD", shares: "GERALD 4, DAVE 2, POOL 1, B&O 3"},
			"NYC": {cash: 390, price: 65, pres: "BRUCE", shares: "BRUCE 4, ALEX 3, GERALD 1, POOL 2"},
			"PRR": {cash: 820, price: 71, pres: "DAVE", shares: "DAVE 4, POOL 2, PRR 4"},
			"C&O": {cash: 710, price: 71, pres: "BRUCE", shares: "BRUCE 3, ALEX 3, GERALD 1, C&O 3"},
		},
		// Gerald M&H, B&O 3, NYC 1, C&O 1; Bruce D&H, NYC 3, C&O 2; Alex 2 private
		// companies, NYC 3, C&O 3.
		certs: map[string]int{"GERALD": 6, "BRUCE": 6, "ALEX": 8}, limit: 16,
		// 6.0, three at $71: C&O and PRR are further right (R4c6) than the B&O (R3c5),
		// and the C&O was there before the PRR.
		order: "C&O PRR B&O NYC", priority: "GERALD", // Alex was the last to act
	})

	// --- Operating Round 2.1 ---
	g.play(
		step{"C&O revenue 0 keep", 0, "R4c6 71 -> R4c5 67"},
		step{"C&O cash -80", 80, "the last 2-train"},
		step{"C&O cash -180", 180, "the first 3-train: 710-80-180 = 450"},
		step{"C&O done", 0, ""},
		step{"PRR revenue 0 keep", 0, "R4c6 71 -> R4c5 67, under the C&O"},
		step{"PRR cash -360", 360, "two 3-trains: 460"},
		step{"PRR give 40 to DAVE", 0, "phase 3: the PRR buys the SVN at twice its face value: 420"},
		step{"DAVE income 0", 0, ""},
		step{"PRR income 5", 0, "the revenue now goes to the PRR"},
		step{"PRR done", 0, ""},
		// $5 a share: Gerald 20, Dave 10, the pool share pays the treasury 5 (6.5), the
		// 3 shares of the initial offering pay nothing.
		step{"B&O revenue 50 dividend", -(20 + 10 + 5), "R3c5 71 -> R3c6 76"},
		step{"B&O cash -180", 180, "a 3-train: 840+5-180 = 665"},
		step{"B&O give 220 to GERALD", 0, "the B&O buys the M&H for twice $110: 445"},
		step{"GERALD income 0", 0, ""},
		step{"B&O income 20", 0, ""},
		step{"B&O done", 0, ""},
		// $12 a share: Bruce 48, Alex 36, Gerald 12, the pool's 24 go to the treasury.
		step{"NYC revenue 120 dividend", -120, "R5c5 65 -> R5c6 67; treasury 414"},
		step{"NYC done", 0, ""},
	)
	g.check(table{
		round: "OR 2.1", bank: 9718, // 12000 - 553 - 1729
		cash: map[string]int{"GERALD": 284, "DAVE": 73, "BRUCE": 86, "ALEX": 110},
		corps: map[string]corp{
			"B&O": {cash: 445, price: 76, pres: "GERALD", shares: "GERALD 4, DAVE 2, POOL 1, B&O 3"},
			"NYC": {cash: 414, price: 67, pres: "BRUCE", shares: "BRUCE 4, ALEX 3, GERALD 1, POOL 2"},
			"PRR": {cash: 420, price: 67, pres: "DAVE", shares: "DAVE 4, POOL 2, PRR 4"},
			"C&O": {cash: 450, price: 67, pres: "BRUCE", shares: "BRUCE 3, ALEX 3, GERALD 1, C&O 3"},
		},
		// Gerald's and Dave's private companies belong to railroads now and count for
		// nobody (4.3); see TestKnownIssue_PrivateSoldToCorporation.
		certs: map[string]int{"BRUCE": 6, "ALEX": 8}, limit: 16,
		order: "C&O PRR B&O NYC", priority: "GERALD",
	})

	g.saveAndLoad()

	// --- Stock Round 3: a presidency dumped by sale, the pool limit, a sold-out rise ---
	g.play(
		step{"next SR", 0, "Gerald has the priority deal"},
		step{"GERALD buys 1 PRR", 67, "from the pool: Gerald 217"},
		step{"DAVE pass", 0, ""},
		step{"BRUCE pass", 0, ""},
		step{"ALEX buys 1 B&O", 76, "from the pool: Alex 34"},
		step{"GERALD buys 1 PRR", 67, "Gerald 150, 2 PRR shares"},
		// 5.4: Dave sells 3 of 4 and keeps 1; Gerald has 2 and must take the presidency.
		// All three sell at $67, then R4c5 -> R7c5 60 (yellow).
		step{"DAVE sells 3 PRR", -201, "Dave 274"},
		step{"DAVE buys 1 C&O from C&O", 71, "Dave 203"},
		step{"BRUCE pass", 0, ""},
		step{"ALEX sells 3 NYC", -201, "3 x 67, R5c6 -> R8c6 60 (yellow); the pool now holds 5; Alex 235"},
	)
	g.refuse("BRUCE sells 1 NYC", "5.1 never more than 5 certificates of a corporation in the pool")
	g.play(
		step{"ALEX buys 1 C&O from C&O", 71, "4 shares against Bruce's 3: Alex becomes president; Alex 164"},
		step{"GERALD buys 1 PRR", 60, "Gerald 90, 3 PRR shares"},
		step{"DAVE buys 1 C&O from C&O", 71, "the last one: Dave 132"},
		step{"BRUCE buys 1 NYC", 60, "Bruce 26, 5 NYC shares"},
		step{"ALEX buys 1 B&O from B&O", 100, "the offering still costs par, $100: Alex 64"},
		step{"GERALD pass", 0, ""},
		step{"DAVE buys 1 B&O from B&O", 100, "Dave 32"},
		step{"BRUCE pass", 0, ""},
		step{"ALEX pass", 0, ""},
		step{"GERALD pass", 0, ""},
		step{"DAVE pass", 0, ""},
		// 4.5: the C&O (Alex 4, Bruce 3, Dave 2, Gerald 1) goes up, R4c5 67 -> R3c5 71.
		// Income: Bruce 15, Alex 35, B&O 20 (M&H), PRR 5 (SVN).
		step{"next OR", -75, ""},
	)
	g.check(table{
		round: "OR 3.1", bank: 9984, // 12000 - 262 - 1754
		cash: map[string]int{"GERALD": 90, "DAVE": 32, "BRUCE": 41, "ALEX": 99},
		corps: map[string]corp{
			"B&O": {cash: 465, price: 76, pres: "GERALD", shares: "GERALD 4, DAVE 3, ALEX 2, B&O 1"},
			"NYC": {cash: 414, price: 60, pres: "BRUCE", shares: "BRUCE 5, GERALD 1, POOL 4"},
			"PRR": {cash: 425, price: 60, pres: "GERALD", shares: "GERALD 3, DAVE 1, POOL 2, PRR 4"},
			"C&O": {cash: 450, price: 71, pres: "ALEX", shares: "ALEX 4, BRUCE 3, DAVE 2, GERALD 1"},
		},
		// 4.4: NYC and PRR are in yellow and do not count. Bruce D&H, C&O 3; Alex 2
		// private companies, C&O president + 2, B&O 2.
		certs: map[string]int{"BRUCE": 4, "ALEX": 7}, limit: 16,
		order: "B&O C&O NYC PRR", priority: "BRUCE", // both at $60: R8c6 is further right than R7c5
	})

	// --- Operating Round 3.1 ---
	g.play(
		// $10 a share: Gerald 40, Dave 30, Alex 20, nothing for the offering's share.
		step{"B&O revenue 100 dividend", -90, "R3c6 76 -> R3c7 82"},
		step{"B&O done", 0, ""},
		// $9 a share: Alex 36, Bruce 27, Dave 18, Gerald 9.
		step{"C&O revenue 90 dividend", -90, "R3c5 71 -> R3c6 76"},
		step{"C&O cash -180", 180, "the last 3-train: 270"},
		step{"C&O done", 0, ""},
		// $12 a share: Bruce 60, Gerald 12, the pool's 48 go to the treasury: 462. R8c6 is
		// the right end of its row, so the token goes up instead (4.5).
		step{"NYC revenue 120 dividend", -120, "R8c6 60 -> R7c6 67"},
		step{"NYC done", 0, ""},
		step{"PRR revenue 100 keep", -100, "retained: 525; R7c5 60 -> R7c4 50"},
		step{"PRR done", 0, ""},
	)
	g.check(table{
		round: "OR 3.1", bank: 9764, // 12000 - 514 - 1722
		cash: map[string]int{"GERALD": 151, "DAVE": 80, "BRUCE": 128, "ALEX": 155},
		corps: map[string]corp{
			"B&O": {cash: 465, price: 82, pres: "GERALD", shares: "GERALD 4, DAVE 3, ALEX 2, B&O 1"},
			"NYC": {cash: 462, price: 67, pres: "BRUCE", shares: "BRUCE 5, GERALD 1, POOL 4"},
			"PRR": {cash: 525, price: 50, pres: "GERALD", shares: "GERALD 3, DAVE 1, POOL 2, PRR 4"},
			"C&O": {cash: 270, price: 76, pres: "ALEX", shares: "ALEX 4, BRUCE 3, DAVE 2, GERALD 1"},
		},
		// The NYC has left the yellow zone: Bruce's president's certificate + 3 count again.
		certs: map[string]int{"BRUCE": 8, "ALEX": 7}, limit: 16,
		order: "B&O C&O NYC PRR", priority: "BRUCE",
	})

	// --- Operating Round 3.2 ---
	g.play(
		step{"next OR", -75, "Bruce 15, Alex 35, B&O 20, PRR 5"},
		step{"B&O revenue 100 dividend", -90, "R3c7 82 -> R3c8 90"},
		step{"B&O cash -300", 300, "the first 4-train, the 2-trains are gone: 485-300 = 185"},
		step{"B&O done", 0, ""},
		// $16 a share: Alex 64, Bruce 48, Dave 32, Gerald 16.
		step{"C&O revenue 160 dividend", -160, "R3c6 76 -> R3c7 82"},
		step{"C&O done", 0, ""},
		step{"NYC revenue 0 keep", 0, "no train left: R7c6 67 -> R7c5 60"},
		step{"NYC cash -300", 300, "a 4-train: 162"},
		step{"NYC done", 0, ""},
		step{"PRR revenue 150 keep", -150, "R7c4 50 -> R7c3 40 (orange)"},
		step{"PRR cash -300", 300, "a 4-train: 530+150-300 = 380"},
		step{"PRR done", 0, ""},
	)
	g.check(table{
		round: "OR 3.2", bank: 10189, // 12000 - 814 - 997
		cash: map[string]int{"GERALD": 207, "DAVE": 142, "BRUCE": 191, "ALEX": 274},
		corps: map[string]corp{
			"B&O": {cash: 185, price: 90, pres: "GERALD", shares: "GERALD 4, DAVE 3, ALEX 2, B&O 1"},
			"NYC": {cash: 162, price: 60, pres: "BRUCE", shares: "BRUCE 5, GERALD 1, POOL 4"},
			"PRR": {cash: 380, price: 40, pres: "GERALD", shares: "GERALD 3, DAVE 1, POOL 2, PRR 4"},
			"C&O": {cash: 270, price: 82, pres: "ALEX", shares: "ALEX 4, BRUCE 3, DAVE 2, GERALD 1"},
		},
		certs: map[string]int{"BRUCE": 4, "ALEX": 7}, limit: 16,
		order: "B&O C&O NYC PRR", priority: "BRUCE",
	})

	// --- Stock Round 4: the brown zone ---
	g.play(
		step{"next SR", 0, "Bruce has the priority deal"},
		step{"BRUCE buys 1 B&O from B&O", 100, "the last one: Bruce 91"},
		step{"ALEX buys 1 NYC", 60, "Alex 214"},
		step{"GERALD buys 1 NYC", 60, "Gerald 147"},
		step{"DAVE sells 1 PRR", -40, "R7c3 40 -> R8c3 30 (brown); Dave 182"},
		step{"DAVE buys 1 NYC", 60, "Dave 122"},
		step{"BRUCE buys 1 NYC", 60, "the last one: Bruce 31, 6 NYC shares (5 certificates)"},
		// 4.4 allows several certificates in one turn only in this case; the tracker
		// allows it everywhere: TestKnownIssue_1830OneCertificatePerTurn.
		step{"ALEX pass", 0, ""},
		step{"GERALD buys 3 PRR", 90, "4.4 brown: any number from the pool in one turn, 3 x 30; Gerald 57, 6 shares"},
		step{"DAVE pass", 0, ""},
		step{"BRUCE pass", 0, ""},
		step{"ALEX buys 1 PRR from PRR", 82, "Alex 132"},
		step{"GERALD sells 1 C&O", -82, "R3c7 82 -> R4c7 76; Gerald 139"},
		step{"GERALD buys 1 PRR from PRR", 82, "4.4 brown: may hold more than 60%, now 7 shares; Gerald 57"},
		step{"DAVE buys 1 C&O", 76, "Dave 46"},
		step{"BRUCE pass", 0, ""},
		step{"ALEX pass", 0, ""},
		step{"GERALD pass", 0, ""},
		step{"DAVE pass", 0, ""},
		// 4.5: B&O, C&O and NYC are owned entirely by players: B&O R3c8 90 -> R2c8 100,
		// C&O R4c7 76 -> R3c7 82, NYC R7c5 60 -> R6c5 63. The PRR stays.
		step{"next OR", -75, "Bruce 15, Alex 35, B&O 20, PRR 5"},
	)
	g.check(table{
		round: "OR 4.1", bank: 10662, // 12000 - 316 - 1022
		cash: map[string]int{"GERALD": 57, "DAVE": 46, "BRUCE": 46, "ALEX": 167},
		corps: map[string]corp{
			"B&O": {cash: 205, price: 100, pres: "GERALD", shares: "GERALD 4, DAVE 3, ALEX 2, BRUCE 1"},
			"NYC": {cash: 162, price: 63, pres: "BRUCE", shares: "BRUCE 6, GERALD 2, ALEX 1, DAVE 1"},
			"PRR": {cash: 385, price: 30, pres: "GERALD", shares: "GERALD 7, ALEX 1, PRR 2"},
			"C&O": {cash: 270, price: 82, pres: "ALEX", shares: "ALEX 4, BRUCE 3, DAVE 3"},
		},
		// Bruce D&H, NYC 5, C&O 3, B&O 1; Alex 2 private companies, C&O 3, NYC 1, B&O 2
		// (the PRR share is in brown).
		certs: map[string]int{"BRUCE": 10, "ALEX": 8}, limit: 16,
		order: "B&O C&O NYC PRR", priority: "BRUCE", // Dave was the last to act
	})

	// --- Operating Round 4.1: the first 5-train closes the private companies ---
	g.play(
		// $20 a share: Gerald 80, Dave 60, Alex 40, Bruce 20.
		step{"B&O revenue 200 dividend", -200, "R2c8 100 -> R2c9 111"},
		step{"B&O done", 0, ""},
		// $16 a share: Alex 64, Bruce 48, Dave 48.
		step{"C&O revenue 160 dividend", -160, "R3c7 82 -> R3c8 90"},
		step{"C&O done", 0, ""},
		// $13 a share: Bruce 78, Gerald 26, Alex 13, Dave 13.
		step{"NYC revenue 130 dividend", -130, "R6c5 63 -> R6c6 67"},
		step{"NYC done", 0, ""},
		step{"PRR revenue 200 keep", -200, "R8c3 30 -> R8c2 20"},
		step{"PRR cash -450", 450, "the first 5-train: 385+200-450 = 135"},
		step{"closeprivates", 0, "3.2 all private companies close"},
		step{"PRR income 0", 0, ""},
		step{"B&O income 0", 0, ""},
		step{"PRR done", 0, ""},
	)
	g.check(table{
		round: "OR 4.1", bank: 10422, // 12000 - 806 - 772
		cash: map[string]int{"GERALD": 163, "DAVE": 167, "BRUCE": 192, "ALEX": 284},
		corps: map[string]corp{
			"B&O": {cash: 205, price: 111, pres: "GERALD", shares: "GERALD 4, DAVE 3, ALEX 2, BRUCE 1"},
			"NYC": {cash: 162, price: 67, pres: "BRUCE", shares: "BRUCE 6, GERALD 2, ALEX 1, DAVE 1"},
			"PRR": {cash: 135, price: 20, pres: "GERALD", shares: "GERALD 7, ALEX 1, PRR 2"},
			"C&O": {cash: 270, price: 90, pres: "ALEX", shares: "ALEX 4, BRUCE 3, DAVE 3"},
		},
		// Gerald B&O 3, NYC 2 (7 PRR shares in brown); Dave B&O 3, C&O 3, NYC 1.
		certs: map[string]int{"GERALD": 5, "DAVE": 7, "BRUCE": 9, "ALEX": 6}, limit: 16,
		order: "B&O C&O NYC PRR", priority: "BRUCE",
	})

	// --- Operating Round 4.2, the last of the game ---
	g.play(
		step{"next OR", 0, "no private companies, no income"},
		step{"B&O revenue 200 dividend", -200, "R2c9 111 -> R2c10 125"},
		step{"B&O done", 0, ""},
		step{"C&O revenue 160 dividend", -160, "R3c8 90 -> R3c9 100"},
		step{"C&O done", 0, ""},
		step{"NYC revenue 130 dividend", -130, "R6c6 67 -> R6c7 69"},
		step{"NYC done", 0, ""},
		// $10 a share: Gerald 70, Alex 10, nothing for the 2 shares of the offering.
		step{"PRR revenue 100 dividend", -80, "R8c2 20 -> R8c3 30"},
		step{"PRR done", 0, ""},
	)
	g.check(table{
		round: "OR 4.2", bank: 9852, // 12000 - 1376 - 772
		cash: map[string]int{"GERALD": 339, "DAVE": 288, "BRUCE": 338, "ALEX": 411},
		corps: map[string]corp{
			"B&O": {cash: 205, price: 125, pres: "GERALD", shares: "GERALD 4, DAVE 3, ALEX 2, BRUCE 1"},
			"NYC": {cash: 162, price: 69, pres: "BRUCE", shares: "BRUCE 6, GERALD 2, ALEX 1, DAVE 1"},
			"PRR": {cash: 135, price: 30, pres: "GERALD", shares: "GERALD 7, ALEX 1, PRR 2"},
			"C&O": {cash: 270, price: 100, pres: "ALEX", shares: "ALEX 4, BRUCE 3, DAVE 3"},
		},
		certs: map[string]int{"GERALD": 5, "DAVE": 7, "BRUCE": 9, "ALEX": 6}, limit: 16,
		order: "B&O C&O NYC PRR", priority: "BRUCE",
	})

	// 7.0: cash plus shares; the private companies are gone.
	g.scores(map[string]int{
		"GERALD": 339 + 4*125 + 2*69 + 7*30,       // 1187
		"DAVE":   288 + 3*125 + 3*100 + 69,        // 1032
		"BRUCE":  338 + 125 + 3*100 + 6*69,        // 1177
		"ALEX":   411 + 2*125 + 4*100 + 69 + 1*30, // 1160
	})
	g.finish()
}

// buyIPO buys n shares of a company's initial offering, one certificate at a
// time, at the given price; the money goes to the bank.
func (g *fullGame) buyIPO(player, company string, n, price int) {
	g.t.Helper()
	for i := 0; i < n; i++ {
		g.play(step{player + " buys 1 " + company + " from " + company, price, "initial offering"})
	}
}

// TestFullGame1830CertificateZones plays the six-player example of 4.4: Pete
// holds 20 certificates under a limit of 11 because the PRR is in yellow and the
// C&O in orange, goes over both limits when the prices rise, and is back within
// them after two sales. The table is set up with "value" and starting cash made
// to fit; the prices and counts are the rulebook's.
func TestFullGame1830CertificateZones(t *testing.T) {
	g := newFullGame(t, "1830", 12000)
	g.play(
		step{"player KURT 500", -500, ""},
		step{"player PETE 1700", -1700, ""},
		step{"player RITA 300", -300, ""},
		step{"player SAM 300", -300, ""},
		step{"player TOM 100", -100, ""},
		step{"player UMA 300", -300, ""},
		step{"B&O par 90 10 PETE", 180, "R1c6"},
	)
	g.buyIPO("PETE", "B&O", 2, 90) // the president's certificate and 2 others
	g.buyIPO("RITA", "B&O", 1, 90)
	g.play(step{"RITA buys 1 B&O from B&O", 90 - 900, "60%: floats"})
	g.buyIPO("RITA", "B&O", 1, 90)
	g.buyIPO("SAM", "B&O", 3, 90)

	g.play(step{"PRR par 67 10 KURT", 134, ""})
	g.buyIPO("KURT", "PRR", 3, 67)
	g.play(
		step{"KURT buys 1 PRR from PRR", 67 - 670, "60%: floats"},
		step{"PRR value 48", 0, "R3c1, yellow"},
	)
	g.buyIPO("PETE", "PRR", 4, 67) // 4 certificates in yellow

	g.play(step{"C&O par 67 10 PETE", 134, ""})
	g.buyIPO("PETE", "C&O", 3, 67)
	g.play(step{"PETE buys 1 C&O from C&O", 67 - 670, "60%: floats"})
	g.refuse("PETE buys 1 C&O from C&O", "4.3 at most 60% while the token is in a plain box")
	g.play(step{"C&O value 34", 0, "R5c1, orange"})
	g.buyIPO("PETE", "C&O", 3, 67) // the president's certificate and 7 others = 9 shares
	g.buyIPO("TOM", "C&O", 1, 67)

	g.play(step{"ERIE par 67 10 PETE", 134, "R5c6"})
	g.buyIPO("PETE", "ERIE", 3, 67)
	g.play(step{"PETE buys 1 ERIE from ERIE", 67 - 670, "60%: floats"}) // the president's certificate and 4 others
	g.buyIPO("UMA", "ERIE", 4, 67)

	// Pete has 3 + 4 + 8 + 5 = 20 certificates; only 3 B&O and 5 Erie count.
	g.certs(map[string]int{"PETE": 8, "KURT": 0, "RITA": 3, "SAM": 3, "TOM": 0, "UMA": 4})

	// Players own all shares of all four: each goes up one.
	g.play(step{"next OR", 0, ""})
	shares := map[string]string{
		"B&O":  "PETE 4, RITA 3, SAM 3",
		"PRR":  "KURT 6, PETE 4",
		"C&O":  "PETE 9, TOM 1",
		"ERIE": "PETE 6, UMA 4",
	}
	g.check(table{
		round: "OR 1.1", bank: 8800, // 12000 - 3200; the ten shares of each paid for its capital
		// Pete paid 4x90 + 4x67 + 9x67 + 6x67 = 1633, Kurt 402, Rita and Sam 270, Tom 67, Uma 268.
		cash: map[string]int{"PETE": 67, "KURT": 98, "RITA": 30, "SAM": 30, "TOM": 33, "UMA": 32},
		corps: map[string]corp{
			"B&O":  {cash: 900, price: 100, pres: "PETE", shares: shares["B&O"]}, // R0c6
			"PRR":  {cash: 670, price: 55, pres: "KURT", shares: shares["PRR"]},  // R2c1, yellow
			"C&O":  {cash: 670, price: 41, pres: "PETE", shares: shares["C&O"]},  // R4c1, orange
			"ERIE": {cash: 670, price: 71, pres: "PETE", shares: shares["ERIE"]}, // R4c6
		},
		certs: map[string]int{"PETE": 8}, limit: 11,
		order: "B&O ERIE PRR C&O", priority: "KURT", // Uma was the last to buy
	})

	// "Then there are 2 operating rounds in which each of the 4 railroads issues
	// dividends": $10 a share each time, all to players.
	for round := 1; round <= 2; round++ {
		if round == 2 {
			g.play(step{"next OR", 0, ""})
		}
		for _, company := range []string{"B&O", "ERIE", "PRR", "C&O"} {
			g.play(
				step{company + " revenue 100 dividend", -100, "one column right"},
				step{company + " done", 0, ""},
			)
		}
	}
	g.play(step{"next SR", 0, ""})
	g.check(table{
		round: "SR 2", bank: 8000,
		// 20 a share over the two rounds: Pete 23 shares, Kurt 6, Rita 3, Sam 3, Tom 1, Uma 4.
		cash: map[string]int{"PETE": 527, "KURT": 218, "RITA": 90, "SAM": 90, "TOM": 53, "UMA": 112},
		corps: map[string]corp{
			"B&O":  {cash: 900, price: 126, pres: "PETE", shares: shares["B&O"]},
			"PRR":  {cash: 670, price: 65, pres: "KURT", shares: shares["PRR"]}, // R2c3: a plain box
			"C&O":  {cash: 670, price: 55, pres: "PETE", shares: shares["C&O"]}, // R4c3: yellow
			"ERIE": {cash: 670, price: 82, pres: "PETE", shares: shares["ERIE"]},
		},
		// "Pete is over both the overall and the individual limit": 3 + 4 + 5 = 12 > 11,
		// and 90% of a company outside the orange zone.
		certs: map[string]int{"PETE": 12, "KURT": 5}, limit: 11, priority: "KURT",
	})

	g.saveAndLoad()

	g.play(
		step{"KURT sells 2 PRR", -130, "2 x 65, R2c3 -> R4c3 55: back in yellow"},
		step{"PETE sells 2 C&O", -110, "2 x 55, R4c3 -> R6c3 45: back in orange"},
	)
	g.check(table{
		round: "SR 2", bank: 7760,
		cash: map[string]int{"PETE": 637, "KURT": 348, "RITA": 90, "SAM": 90, "TOM": 53, "UMA": 112},
		corps: map[string]corp{
			"B&O":  {cash: 900, price: 126, pres: "PETE", shares: shares["B&O"]},
			"PRR":  {cash: 670, price: 55, pres: "KURT", shares: "KURT 4, PETE 4, POOL 2"}, // equal: no change
			"C&O":  {cash: 670, price: 45, pres: "PETE", shares: "PETE 7, TOM 1, POOL 2"},
			"ERIE": {cash: 670, price: 82, pres: "PETE", shares: shares["ERIE"]},
		},
		certs: map[string]int{"PETE": 8, "KURT": 0}, limit: 11, priority: "RITA",
	})
	g.finish()
}

// TestFullGame1830PresidencyExample combines two rulebook examples in a
// five-player game: 5.1 (Gerald sells two B&O shares valued at $100 for $200, the
// price falls to $82) and 5.4 (Ron buys one of them, passes Pete's 4 shares and
// becomes president).
func TestFullGame1830PresidencyExample(t *testing.T) {
	g := newFullGame(t, "1830", 12000)
	g.play(
		step{"player PETE 480", -480, "5 players start with $480"},
		step{"player GERALD 480", -480, ""},
		step{"player RON 480", -480, ""},
		step{"player EVE 480", -480, ""},
		step{"player MAX 480", -480, ""},
		step{"B&O par 100 10 PETE", 200, "R0c6"},
	)
	g.buyIPO("GERALD", "B&O", 1, 100)
	g.buyIPO("RON", "B&O", 1, 100)
	g.buyIPO("PETE", "B&O", 1, 100)
	g.play(step{"GERALD buys 1 B&O from B&O", 100 - 1000, "60%: floats"})
	g.buyIPO("RON", "B&O", 3, 100)
	g.buyIPO("PETE", "B&O", 1, 100)
	g.play(
		step{"next OR", 0, "all shares held by players, but $100 is the top of the column: no move"},
		// $20 a share: Pete 80, Ron 80, Gerald 40.
		step{"B&O revenue 200 dividend", -200, "R0c6 100 -> R0c7 112"},
		step{"B&O done", 0, ""},
		step{"next OR", 0, ""},
		step{"B&O revenue 0 keep", 0, "R0c7 112 -> R0c6 100"},
		step{"B&O done", 0, ""},
	)
	g.saveAndLoad()
	g.play(
		step{"next SR", 0, "Gerald is left of Pete, the last to buy"},
		step{"GERALD sells 2 B&O", -200, "5.1: $200 and down two: R2c6 82"},
		step{"RON buys 1 B&O", 82, "5 shares against Pete's 4"},
	)
	g.check(table{
		round: "SR 2", bank: 9282, // 12000 - 1718 - 1000
		cash: map[string]int{
			"PETE":   480 - 400 + 80,
			"GERALD": 480 - 200 + 40 + 200,
			"RON":    480 - 400 + 80 - 82,
			"EVE":    480, "MAX": 480,
		},
		corps: map[string]corp{
			"B&O": {cash: 1000, price: 82, pres: "RON", shares: "RON 5, PETE 4, POOL 1"},
		},
		// The president's certificate went from Pete to Ron for two single ones.
		certs: map[string]int{"RON": 4, "PETE": 4, "GERALD": 0}, limit: 13, priority: "EVE",
	})
	g.finish()
}

// TestFullGame1830OperatingOrder plays two rulebook examples in a three-player
// game: 6.0 (four railroads at $82: the Erie is furthest right, the C&O lies on
// top of the PRR, the B&O is furthest left) and 6.5 (president 50%, 30% unsold,
// 20% in the pool, revenue $50: $25, $15 and $10).
func TestFullGame1830OperatingOrder(t *testing.T) {
	g := newFullGame(t, "1830", 12000)
	g.play(
		step{"player ANN 800", -800, "3 players start with $800"},
		step{"player BEN 800", -800, ""},
		step{"player CAL 800", -800, ""},
		step{"ERIE par 76 10 ANN", 152, "R3c6"},
	)
	g.buyIPO("ANN", "ERIE", 3, 76)
	g.play(step{"BEN buys 1 ERIE from ERIE", 76 - 760, "60%: floats"})
	g.buyIPO("BEN", "ERIE", 1, 76)
	g.play(step{"B&O par 90 10 CAL", 180, "R1c6"})
	g.buyIPO("CAL", "B&O", 3, 90)
	g.play(
		step{"CAL buys 1 B&O from B&O", 90 - 900, "60%: floats"},
		step{"next OR", 0, ""},
		step{"B&O revenue 0 keep", 0, "R1c6 90 -> R1c5 82"},
		step{"B&O done", 0, ""},
		step{"ERIE revenue 100 dividend", -(50 + 20), "R3c6 76 -> R3c7 82; 3 shares are unsold"},
		step{"ERIE done", 0, ""},
		step{"next SR", 0, ""},
		step{"C&O par 82 10 BEN", 164, "R2c6"},
	)
	g.buyIPO("BEN", "C&O", 3, 82)
	g.play(
		step{"BEN buys 1 C&O from C&O", 82 - 820, "60%: floats"},
		step{"PRR par 82 10 ANN", 164, "R2c6, under the C&O"},
	)
	g.buyIPO("ANN", "PRR", 3, 82)
	g.play(
		step{"CAL buys 1 PRR from PRR", 82 - 820, "60%: floats"},
		step{"next OR", 0, "no company is sold out"},
	)
	want := table{
		round: "OR 2.1", bank: 8286, // 12000 - 414 - 3300
		cash: map[string]int{
			"ANN": 800 - 5*76 + 50 - 5*82, // 60
			"BEN": 800 - 2*76 + 20 - 6*82, // 176
			"CAL": 800 - 6*90 - 82,        // 178
		},
		corps: map[string]corp{
			"ERIE": {cash: 760, price: 82, pres: "ANN", shares: "ANN 5, BEN 2, ERIE 3"},
			"B&O":  {cash: 900, price: 82, pres: "CAL", shares: "CAL 6, B&O 4"},
			"C&O":  {cash: 820, price: 82, pres: "BEN", shares: "BEN 6, C&O 4"},
			"PRR":  {cash: 820, price: 82, pres: "ANN", shares: "ANN 5, CAL 1, PRR 4"},
		},
		certs: map[string]int{"ANN": 8, "BEN": 7, "CAL": 6}, limit: 20,
		order:    "ERIE C&O PRR B&O", // 6.0
		priority: "ANN",
	}
	g.check(want)
	g.saveAndLoad()
	for _, company := range []string{"ERIE", "C&O", "PRR", "B&O"} {
		g.play(
			step{company + " revenue 0 keep", 0, "one column left: $76 for all four"},
			step{company + " done", 0, ""},
		)
	}
	g.play(
		step{"next SR", 0, ""},
		step{"BEN sells 2 ERIE", -152, "R3c6 76 -> R5c6 67"},
		step{"next OR", 0, ""},
	)
	if got := g.svc.GetState().ORQueue; len(got) != 4 || got[0] != "C&O" || got[1] != "PRR" || got[2] != "B&O" || got[3] != "ERIE" {
		t.Errorf("operating order is %v, want C&O PRR B&O (all $76) and then ERIE ($67)", got)
	}
	for _, company := range []string{"C&O", "PRR", "B&O"} {
		g.play(
			step{company + " revenue 0 keep", 0, "one column left: $70 for all three"},
			step{company + " done", 0, ""},
		)
	}
	g.play(
		step{"ERIE revenue 50 dividend", -(25 + 10), "6.5: $25 president, $10 treasury, $15 stay in the bank"},
		step{"ERIE done", 0, ""},
	)
	g.check(table{
		round: "OR 3.1", bank: 8099, // 12000 - 591 - 3310
		cash: map[string]int{"ANN": 60 + 25, "BEN": 176 + 152, "CAL": 178},
		corps: map[string]corp{
			"ERIE": {cash: 770, price: 71, pres: "ANN", shares: "ANN 5, POOL 2, ERIE 3"}, // R5c7
			"B&O":  {cash: 900, price: 70, pres: "CAL", shares: "CAL 6, B&O 4"},
			"C&O":  {cash: 820, price: 70, pres: "BEN", shares: "BEN 6, C&O 4"},
			"PRR":  {cash: 820, price: 70, pres: "ANN", shares: "ANN 5, CAL 1, PRR 4"},
		},
		certs: map[string]int{"ANN": 8, "BEN": 5, "CAL": 6}, limit: 20,
		order: "C&O PRR B&O ERIE", priority: "CAL",
	})
	g.finish()
}

// TestFullGame1830MarketEdges walks a company along each edge of the market
// (4.5): right end of a row -> up; $350 -> stays; left end -> down; bottom left
// corner -> stays; a sale at the bottom of a column -> stays.
func TestFullGame1830MarketEdges(t *testing.T) {
	g := newFullGame(t, "1830", 12000)
	g.play(
		step{"player ANN 1200", -1200, "2 players start with $1200"},
		step{"player BEN 1200", -1200, ""},
		step{"NYC par 100 10 ANN", 200, ""},
	)
	g.buyIPO("ANN", "NYC", 3, 100)
	g.play(step{"ANN buys 1 NYC from NYC", 100 - 1000, "60%: floats"})
	g.buyIPO("BEN", "NYC", 4, 100)
	g.play(step{"IC par 67 10 BEN", 134, ""})
	g.buyIPO("BEN", "IC", 3, 67)
	g.play(
		step{"BEN buys 1 IC from IC", 67 - 670, "60%: floats"},
		step{"next OR", 0, "the NYC is sold out, but $100 is the top of its column"},
	)
	price := func(company string, want int) {
		t.Helper()
		if got := g.svc.GetState().Companies[company].Value; got != want {
			t.Errorf("%s stands at %d, want %d", company, got, want)
		}
	}
	price("NYC", 100)

	g.play(
		step{"NYC value 280", 0, "R1c17, the only $280"},
		step{"IC value 53", 0, "R1c0, the only $53"},
		// $20 a share each time: Ann 120, Ben 80.
		step{"NYC revenue 200 dividend", -200, "R1c17 280 -> R1c18 300, the right end"},
		step{"IC revenue 0 keep", 0, "left end: R1c0 53 -> R2c0 46"},
	)
	price("NYC", 300)
	price("IC", 46)
	g.play(
		step{"next OR", 0, ""},
		step{"NYC revenue 200 dividend", -200, "right end: up to R0c18 350"},
		step{"IC revenue 0 keep", 0, "R2c0 46 -> R3c0 39"},
	)
	price("NYC", 350)
	price("IC", 39)
	g.saveAndLoad()
	g.play(
		step{"next OR", 0, ""},
		step{"NYC revenue 200 dividend", -200, "a token at $350 does not move"},
		step{"IC value 10", 0, "R7c0, the bottom of the first column"},
		step{"IC revenue 0 keep", 0, "left end and bottom: does not move"},
	)
	price("NYC", 350)
	price("IC", 10)
	g.play(
		step{"next SR", 0, ""},
		step{"BEN sells 1 IC", -10, "4.5 already at the bottom of the column"},
	)
	price("IC", 10)
	g.play(step{"next OR", 0, "the NYC is sold out at $350: does not move"})
	g.check(table{
		round: "OR 2.1", bank: 8722, // 12000 - 1608 - 1670
		cash: map[string]int{
			"ANN": 1200 - 600 + 3*120,
			"BEN": 1200 - 400 - 402 + 3*80 + 10,
		},
		corps: map[string]corp{
			"NYC": {cash: 1000, price: 350, pres: "ANN", shares: "ANN 6, BEN 4"},
			"IC":  {cash: 670, price: 10, pres: "BEN", shares: "BEN 5, POOL 1, IC 4"},
		},
		certs: map[string]int{"ANN": 5, "BEN": 4}, limit: 28, // the IC is in brown
		order: "NYC IC", priority: "ANN",
	})
	g.finish()
}

// TestKnownIssue_1830BOPrivateCloses: 3.1/3.2 "When the B&O railroad purchases
// its first train this private company is closed." The tracker has no command to
// close one private company: "closeprivates" closes all of them, "close B&O"
// closes the railroad.
//
// Expected after the B&O's first train: Dave holds the Schuylkill Valley and 5
// B&O shares (president's certificate + 3) = 5 certificates, and is worth
// 380 + 5 x 100 + 20 = $900. Actual: 6 certificates and $1120, because the
// closed private company still counts as a certificate and for its $220.
func TestKnownIssue_1830BOPrivateCloses(t *testing.T) {
	t.Skip("1830: the BO private company cannot be closed on its own when the B&O buys its first train")

	g := newFullGame(t, "1830", 12000)
	g.play(
		step{"player GERALD 1120", -1120, ""},
		step{"player DAVE 1120", -1120, ""},
		step{"buy SVN DAVE", 20, ""},
		step{"buy B&O DAVE", 220, "Dave 880"},
		step{"DAVE cash +200", -200, "the president's certificate is free"},
		step{"B&O par 100 10 DAVE", 200, "Dave 880"},
	)
	g.buyIPO("DAVE", "B&O", 3, 100) // Dave 580
	g.play(step{"GERALD buys 1 B&O from B&O", 100 - 1000, "60%: floats"})
	g.play(
		step{"next OR", -35, "Dave 615"},
		step{"DAVE cash -235", 235, "Dave 380"},
		step{"B&O cash -80", 80, "the B&O's first train: the BO private company closes"},
		step{"DAVE income 5", 0, ""},
	)
	g.certs(map[string]int{"DAVE": 5})
	g.scores(map[string]int{"DAVE": 380 + 500 + 20, "GERALD": 1020 + 100})
}

// TestKnownIssue_1830OneCertificatePerTurn: 5.0 "you may only buy one
// certificate" on a turn; 4.4 makes one exception, "any number of certificates
// from the bank pool of one corporation whose share value token is in a brown
// grid box".
//
// Expected: buying two PRR certificates at once, from the offering or from the
// pool at $71 (a plain box), is refused. Actual: both are accepted. The tracker
// knows the brown boxes (MultipleBuy) but never looks at them when buying. It may
// be meant as shorthand for several turns; then the exception has no meaning.
func TestKnownIssue_1830OneCertificatePerTurn(t *testing.T) {
	t.Skip("1830: several certificates can be bought in one turn outside the brown zone")

	g := newFullGame(t, "1830", 12000)
	g.play(
		step{"player ANN 1200", -1200, ""},
		step{"player BEN 1200", -1200, ""},
		step{"PRR par 82 10 ANN", 164, ""},
	)
	g.refuse("BEN buys 2 PRR from PRR", "5.0 one certificate a turn")
	g.buyIPO("ANN", "PRR", 3, 82)
	g.play(
		step{"BEN buys 1 PRR from PRR", 82 - 820, "60%: floats"},
		step{"next OR", 0, ""},
		step{"next SR", 0, ""},
		step{"ANN sells 2 PRR", -164, "$82 -> $71"},
	)
	g.refuse("BEN buys 2 PRR", "5.0 one certificate a turn; $71 is not in brown")
}
