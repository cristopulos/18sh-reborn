package application_test

import "testing"

// TestFullGame1889 plays a complete three-player game of Shikoku 1889: the
// rulebook's private company auction, five stock rounds and seven operating
// rounds. It covers repeated sales of one company in a stock round, the 50%
// market limit, presidents dumped by a purchase and by a sale, the yellow and
// orange zones, all edges of the market and the final scoring.
//
// Section numbers refer to the Grand Trunk Games rules (1889-new-draft.txt).
// Market boxes are written R<row>c<column>, both counted from 0 at the top left.
//
//	      c0  c1  c2  c3  c4  c5  c6  c7
//	R0    75  80  90 100p 110 125 140 155
//	R1    70  75  80  90p 100 110 125 140
//	R2    65  70  75  80p  90 100 110 125
//	R3    60  65  70  75p  80  90 100 110
//	R4    55  60  65  70p  75  80  90 100
//	R5    50y 55  60  65p  70  75  80
//	R6    45y 50y 55  60   65  70
//	R7    40y 45y 50y 55   60
//	R8    30o 40y 45y 50y
//	R9    20o 30o 40y 45y
//	R10   10o 20o 30o 40y
//
// p = par box, y = yellow, o = orange.
func TestFullGame1889(t *testing.T) {
	g := newFullGame(t, "1889 Shikkoku", 7000)

	// --- Private company auction: the example in the rules (5) ---
	// Sumitomo Besshi is entered last: Yellow made the last ordinary purchase, so Red
	// gets the priority deal. What an auction adds to the face value is paid by hand.
	g.play(
		step{"player BLUE 420", -420, "3 players start with 420"},
		step{"player YELLOW 420", -420, ""},
		step{"player RED 420", -420, ""},
		step{"buy TR RED", 20, "A, pays 5"},
		step{"buy MF BLUE", 30, "B, pays 5 ..."},
		step{"BLUE cash -5", 5, "... for a bid of 35: 385"},
		step{"buy ER YELLOW", 40, "C, pays 10 ..."},
		step{"YELLOW cash -5", 5, "... for a bid of 45"},
		step{"buy DR YELLOW", 60, "E, pays 15 ..."},
		step{"YELLOW cash -15", 15, "... won at 75"},
		step{"buy SIR RED", 80, "F, pays 20 ..."},
		step{"RED cash -10", 10, "... won at 90: 420-20-90 = 310"},
		step{"buy SMR YELLOW", 50, "D, pays 15: 420-45-75-50 = 250"},
	)

	// --- Stock Round 1 (Red has the priority deal). No sales in this round. ---
	g.play(
		step{"IR par 65 10 RED", 130, "Red 180; R5c3"},
		step{"KO par 75 10 BLUE", 150, "Blue 235; R3c3"},
		step{"YELLOW buys 1 IR from IR", 65, "Yellow 185"},
		step{"RED buys 1 IR from IR", 65, "Red 115"},
		step{"BLUE buys 1 KO from KO", 75, "Blue 160"},
		step{"YELLOW buys 1 IR from IR", 65 - 650, "7.4: 5 shares sold, the IR floats with 10 x 65; Yellow 120"},
		step{"RED buys 1 IR from IR", 65, "Red 50, 4 shares"},
		step{"BLUE buys 1 KO from KO", 75, "Blue 85"},
	)
	g.refuse("YELLOW sells 1 IR", "7.3.1 no shares may be sold in the first stock round")
	g.play(
		step{"YELLOW buys 1 IR from IR", 65, "Yellow 55, 3 shares"},
		step{"RED pass", 0, ""},
		step{"BLUE buys 1 KO from KO", 75 - 750, "Blue 10; 5 shares sold: the KO floats with 10 x 75"},
		step{"YELLOW pass", 0, ""},
		step{"RED pass", 0, ""},
		step{"BLUE pass", 0, ""},
		step{"next OR", -70, "income Blue 5, Yellow 10+15+15, Red 5+20"},
	)
	g.check(table{
		round: "OR 1.1", bank: 5415, // 7000 - 185 - 1400
		cash: map[string]int{"BLUE": 15, "YELLOW": 95, "RED": 75},
		corps: map[string]corp{
			"KO": {cash: 750, price: 75, pres: "BLUE", shares: "BLUE 5, KO 5"},
			"IR": {cash: 650, price: 65, pres: "RED", shares: "RED 4, YELLOW 3, IR 3"},
		},
		// Blue 1 private company, KO president + 3; Yellow 3 and IR 3; Red 2 and IR
		// president + 2.
		certs: map[string]int{"BLUE": 5, "YELLOW": 6, "RED": 5}, limit: 19,
		order: "KO IR", priority: "YELLOW", // Blue was the last to buy
	})

	// --- Operating Round 1.1 ---
	g.play(
		step{"KO cash -80", 80, "a mountain tile"},
		step{"KO revenue 0 keep", 0, "R3c3 75 -> R3c2 70"},
		step{"KO cash -160", 160, "two 2-trains: 510"},
		step{"KO done", 0, ""},
		step{"IR revenue 0 keep", 0, "R5c3 65 -> R5c2 60"},
		step{"IR cash -160", 160, "two 2-trains: 490"},
		step{"IR done", 0, ""},
	)
	g.check(table{
		round: "OR 1.1", bank: 5815, // 7000 - 185 - 1000
		cash: map[string]int{"BLUE": 15, "YELLOW": 95, "RED": 75},
		corps: map[string]corp{
			"KO": {cash: 510, price: 70, pres: "BLUE", shares: "BLUE 5, KO 5"},
			"IR": {cash: 490, price: 60, pres: "RED", shares: "RED 4, YELLOW 3, IR 3"},
		},
		certs: map[string]int{"BLUE": 5, "YELLOW": 6, "RED": 5}, limit: 19,
		order: "KO IR", priority: "YELLOW",
	})

	// --- Stock Round 2: selling the same company twice, never buying it back ---
	g.play(
		step{"next SR", 0, ""},
		step{"YELLOW sells 1 IR", -60, "R5c2 60 -> R6c2 55; Yellow 155"},
		step{"YELLOW buys 1 KO from KO", 75, "Yellow 80"},
		step{"RED buys 1 KO from KO", 75, "Red 0"},
		step{"BLUE sells 2 KO", -140, "2 x 70, R3c2 -> R5c2 60; Blue 155, 3 shares"},
		step{"BLUE buys 1 IR", 55, "from the market: Blue 100"},
		step{"YELLOW sells 1 IR", -55, "sells the IR again in the same round: R6c2 55 -> R7c2 50 (yellow); Yellow 135"},
	)
	g.refuse("YELLOW buys 1 IR", "7.2.4 sold in this stock round")
	g.play(
		step{"YELLOW buys 1 KO", 60, "from the market: Yellow 75"},
		step{"RED pass", 0, ""},
	)
	g.refuse("BLUE buys 1 KO", "7.2.4 sold in this stock round")
	g.play(
		step{"BLUE buys 1 IR", 50, "from the market: Blue 50"},
		step{"YELLOW buys 1 KO", 60, "Yellow 15; 3 shares like Blue: a tie changes nothing (7.5)"},
		step{"RED pass", 0, ""},
		step{"BLUE pass", 0, ""},
		step{"YELLOW pass", 0, ""},
		step{"next OR", -70, "income Blue 5, Yellow 40, Red 25"},
	)
	g.check(table{
		round: "OR 2.1", bank: 5865, // 7000 - 135 - 1000
		cash: map[string]int{"BLUE": 55, "YELLOW": 55, "RED": 25},
		corps: map[string]corp{
			"KO": {cash: 510, price: 60, pres: "BLUE", shares: "BLUE 3, YELLOW 3, RED 1, KO 3"},
			"IR": {cash: 490, price: 50, pres: "RED", shares: "RED 4, BLUE 2, YELLOW 1, IR 3"},
		},
		// The IR is in yellow and does not count (3.1): Blue 1 + KO 2, Yellow 3 + KO 3,
		// Red 2 + KO 1.
		certs: map[string]int{"BLUE": 3, "YELLOW": 6, "RED": 3}, limit: 19,
		order: "KO IR", priority: "RED",
	})

	// --- Operating Round 2.1 ---
	g.play(
		// 6 a share: Blue 18, Yellow 18, Red 6; the offering's 3 shares pay nothing.
		step{"KO revenue 60 dividend", -42, "R5c2 60 -> R5c3 65"},
		step{"KO cash -160", 160, "the last two 2-trains: 350"},
		step{"KO done", 0, ""},
		// 7 a share: Red 28, Blue 14, Yellow 7.
		step{"IR revenue 70 dividend", -49, "R7c2 50 -> R7c3 55"},
		step{"IR cash -180", 180, "the first 3-train: 310"},
		step{"IR give 160 to RED", 0, "8.8 the IR buys the Pilgrimage Railway for twice its 80: 150"},
		step{"RED income 5", 0, ""},
		step{"IR income 20", 0, ""},
		step{"IR done", 0, ""},
	)
	g.check(table{
		round: "OR 2.1", bank: 6114, // 7000 - 386 - 500
		cash: map[string]int{"BLUE": 87, "YELLOW": 80, "RED": 219},
		corps: map[string]corp{
			"KO": {cash: 350, price: 65, pres: "BLUE", shares: "BLUE 3, YELLOW 3, RED 1, KO 3"},
			"IR": {cash: 150, price: 55, pres: "RED", shares: "RED 4, BLUE 2, YELLOW 1, IR 3"},
		},
		// Red's count is left out while the IR owns the Pilgrimage Railway:
		// TestKnownIssue_PrivateSoldToCorporation.
		certs: map[string]int{"BLUE": 5, "YELLOW": 7}, limit: 19,
		order: "KO IR", priority: "RED",
	})

	// --- Stock Round 3: a president dumps by sale, the market limit, the bottom row ---
	g.play(
		step{"next SR", 0, ""},
		step{"RED buys 1 KO from KO", 75, "Red 144"},
		step{"BLUE sells 2 KO", -130, "2 x 65, R5c3 -> R7c3 55; Yellow (3) is president, Blue keeps 1; Blue 217"},
		step{"SR par 65 10 BLUE", 130, "Blue 87"},
		step{"YELLOW buys 1 KO", 55, "from the market: Yellow 25, 4 shares"},
		step{"RED sells 2 KO", -110, "2 x 55, R7c3 -> R9c3 45 (yellow); Red 254"},
		step{"RED buys 1 SR from SR", 65, "Red 189"},
		step{"BLUE sells 1 KO", -45, "again in the same round: R9c3 45 -> R10c3 40; Blue 132"},
		step{"BLUE buys 1 SR from SR", 65, "Blue 67"},
	)
	g.refuse("YELLOW sells 2 KO", "7.3.1 the market holds 4 and may hold at most 5 (50%)")
	g.play(
		step{"YELLOW sells 1 KO", -40, "R10c3 is the bottom of the column: stays at 40; Yellow 65"},
		step{"YELLOW buys 1 SR from SR", 65 - 650, "5 shares sold: the SR floats; Yellow 0"},
		step{"RED buys 1 SR from SR", 65, "Red 124"},
		step{"BLUE buys 1 SR from SR", 65, "Blue 2, 4 shares"},
		step{"YELLOW pass", 0, ""},
		step{"RED buys 1 SR from SR", 65, "Red 59, 3 shares"},
		step{"BLUE pass", 0, ""},
		step{"YELLOW pass", 0, ""},
		step{"RED pass", 0, ""},
		step{"next OR", -70, "Blue 5, Yellow 40, Red 5 (Takamatsu), IR 20 (Pilgrimage Railway)"},
	)
	g.check(table{
		round: "OR 3.1", bank: 5719, // 7000 - 111 - 1170
		cash: map[string]int{"BLUE": 7, "YELLOW": 40, "RED": 64},
		corps: map[string]corp{
			"SR": {cash: 650, price: 65, pres: "BLUE", shares: "BLUE 4, RED 3, YELLOW 1, SR 2"},
			"IR": {cash: 170, price: 55, pres: "RED", shares: "RED 4, BLUE 2, YELLOW 1, IR 3"},
			"KO": {cash: 350, price: 40, pres: "YELLOW", shares: "YELLOW 3, POOL 5, KO 2"},
		},
		// Blue 1 + IR 2 + SR 3; Yellow 3 + IR 1 + SR 1 (the KO is in yellow).
		certs: map[string]int{"BLUE": 6, "YELLOW": 5}, limit: 19,
		order: "SR IR KO", priority: "BLUE", // Red was the last to buy
	})

	// --- Operating Round 3.1 ---
	g.play(
		step{"SR revenue 0 keep", 0, "R5c3 65 -> R5c2 60"},
		step{"SR cash -360", 360, "two 3-trains: 290"},
		step{"SR done", 0, ""},
		// 13 a share: Red 52, Blue 26, Yellow 13.
		step{"IR revenue 130 dividend", -91, "R7c3 55 -> R7c4 60"},
		step{"IR done", 0, ""},
		step{"KO revenue 90 keep", -90, "retained: 440; R10c3 40 -> R10c2 30 (orange)"},
		step{"KO done", 0, ""},
	)
	g.check(table{
		round: "OR 3.1", bank: 5898, // 7000 - 202 - 900
		cash: map[string]int{"BLUE": 33, "YELLOW": 53, "RED": 116},
		corps: map[string]corp{
			"SR": {cash: 290, price: 60, pres: "BLUE", shares: "BLUE 4, RED 3, YELLOW 1, SR 2"},
			"IR": {cash: 170, price: 60, pres: "RED", shares: "RED 4, BLUE 2, YELLOW 1, IR 3"},
			"KO": {cash: 440, price: 30, pres: "YELLOW", shares: "YELLOW 3, POOL 5, KO 2"},
		},
		certs: map[string]int{"BLUE": 6, "YELLOW": 5}, limit: 19,
		order: "SR IR KO", priority: "BLUE",
	})

	g.saveAndLoad()

	// --- Operating Round 3.2 ---
	g.play(step{"next OR", -70, ""})
	g.check(table{
		round: "OR 3.2", bank: 5828,
		cash: map[string]int{"BLUE": 38, "YELLOW": 93, "RED": 121},
		corps: map[string]corp{
			"SR": {cash: 290, price: 60, pres: "BLUE", shares: "BLUE 4, RED 3, YELLOW 1, SR 2"},
			"IR": {cash: 190, price: 60, pres: "RED", shares: "RED 4, BLUE 2, YELLOW 1, IR 3"},
			"KO": {cash: 440, price: 30, pres: "YELLOW", shares: "YELLOW 3, POOL 5, KO 2"},
		},
		certs: map[string]int{"BLUE": 6, "YELLOW": 5}, limit: 19,
		order:    "IR SR KO", // 3.2: both at 60, the IR (R7c4) is further right than the SR (R5c2)
		priority: "BLUE",
	})
	g.play(
		step{"IR revenue 130 dividend", -91, "R7c4 is the right end of its row: up to R6c4 65"},
		step{"IR done", 0, ""},
		// 10 a share: Blue 40, Red 30, Yellow 10.
		step{"SR revenue 100 dividend", -80, "R5c2 60 -> R5c3 65"},
		step{"SR done", 0, ""},
		step{"KO revenue 80 keep", -80, "R10c2 30 -> R10c1 20"},
		step{"KO cash -300", 300, "the first 4-train: 440+80-300 = 220; the 2-trains rust"},
		step{"KO done", 0, ""},
	)
	g.check(table{
		round: "OR 3.2", bank: 5877, // 7000 - 423 - 700
		cash: map[string]int{"BLUE": 104, "YELLOW": 116, "RED": 203},
		corps: map[string]corp{
			"SR": {cash: 290, price: 65, pres: "BLUE", shares: "BLUE 4, RED 3, YELLOW 1, SR 2"},
			"IR": {cash: 190, price: 65, pres: "RED", shares: "RED 4, BLUE 2, YELLOW 1, IR 3"},
			"KO": {cash: 220, price: 20, pres: "YELLOW", shares: "YELLOW 3, POOL 5, KO 2"},
		},
		certs: map[string]int{"BLUE": 6, "YELLOW": 5}, limit: 19,
		order: "IR SR KO", priority: "BLUE",
	})

	// --- Stock Round 4: more than 60% in the orange zone ---
	g.play(
		step{"next SR", 0, ""},
		step{"BLUE buys 1 SR from SR", 65, "Blue 39, 5 shares"},
		step{"YELLOW buys 1 KO", 20, "4 shares: Yellow 96"},
		step{"RED buys 1 SR from SR", 65, "the last one: Red 138, 4 shares"},
		step{"BLUE pass", 0, ""},
		step{"YELLOW buys 1 KO", 20, "5 shares: Yellow 76"},
		step{"RED buys 1 IR from IR", 65, "5 shares: Red 73"},
		step{"BLUE pass", 0, ""},
		step{"YELLOW buys 1 KO", 20, "6 shares: Yellow 56"},
		step{"RED buys 1 IR from IR", 65, "6 shares: Red 8"},
		step{"BLUE pass", 0, ""},
		step{"YELLOW buys 1 KO", 20, "3.1 orange: 7 shares are allowed; Yellow 36"},
		step{"RED pass", 0, ""},
		step{"BLUE pass", 0, ""},
		step{"YELLOW buys 1 KO", 20, "8 shares: Yellow 16"},
		step{"RED pass", 0, ""},
		step{"BLUE pass", 0, ""},
		step{"YELLOW pass", 0, ""},
		// 7.7.2: only the SR is owned entirely by players: R5c3 65 -> R4c3 70.
		step{"next OR", -70, ""},
	)
	g.check(table{
		round: "OR 4.1", bank: 6167, // 7000 - 113 - 720
		cash: map[string]int{"BLUE": 44, "YELLOW": 56, "RED": 13},
		corps: map[string]corp{
			"SR": {cash: 290, price: 70, pres: "BLUE", shares: "BLUE 5, RED 4, YELLOW 1"},
			"IR": {cash: 210, price: 65, pres: "RED", shares: "RED 6, BLUE 2, YELLOW 1, IR 1"},
			"KO": {cash: 220, price: 20, pres: "YELLOW", shares: "YELLOW 8, KO 2"},
		},
		// Yellow's 8 KO shares are in orange and do not count.
		certs: map[string]int{"BLUE": 7, "YELLOW": 5}, limit: 19,
		order: "SR IR KO", priority: "RED",
	})

	// --- Operating Round 4.1: the first 5-train closes the private companies ---
	g.play(
		// 12 a share: Blue 60, Red 48, Yellow 12.
		step{"SR revenue 120 dividend", -120, "R4c3 70 -> R4c4 75"},
		step{"SR done", 0, ""},
		// 8 a share: Red 48, Blue 16, Yellow 8.
		step{"IR revenue 80 dividend", -72, "R6c4 65 -> R6c5 70"},
		step{"IR done", 0, ""},
		step{"KO revenue 230 keep", -230, "R10c1 20 -> R10c0 10"},
		step{"KO cash -450", 450, "the first 5-train: 220+230-450 = 0"},
		step{"closeprivates", 0, "phase 5"},
		step{"IR income 0", 0, ""},
		step{"KO done", 0, ""},
	)
	g.check(table{
		round: "OR 4.1", bank: 6195, // 7000 - 305 - 500
		cash: map[string]int{"BLUE": 120, "YELLOW": 76, "RED": 109},
		corps: map[string]corp{
			"SR": {cash: 290, price: 75, pres: "BLUE", shares: "BLUE 5, RED 4, YELLOW 1"},
			"IR": {cash: 210, price: 70, pres: "RED", shares: "RED 6, BLUE 2, YELLOW 1, IR 1"},
			"KO": {cash: 0, price: 10, pres: "YELLOW", shares: "YELLOW 8, KO 2"},
		},
		// Blue SR president + 3, IR 2; Yellow SR 1, IR 1; Red IR president + 4, SR 4.
		certs: map[string]int{"BLUE": 6, "YELLOW": 2, "RED": 9}, limit: 19,
		order: "SR IR KO", priority: "RED",
	})

	// --- Operating Round 4.2 ---
	g.play(
		step{"next OR", 0, "no private companies, no income"},
		step{"SR revenue 120 dividend", -120, "R4c4 75 -> R4c5 80"},
		step{"SR done", 0, ""},
		step{"IR revenue 80 dividend", -72, "R6c5 is the right end of its row: up to R5c5 75"},
		step{"IR done", 0, ""},
		step{"KO revenue 0 keep", 0, "3.3 a token at 10 does not move"},
		step{"KO done", 0, ""},
	)
	g.check(table{
		round: "OR 4.2", bank: 6003, // 7000 - 497 - 500
		cash: map[string]int{"BLUE": 196, "YELLOW": 96, "RED": 205},
		corps: map[string]corp{
			"SR": {cash: 290, price: 80, pres: "BLUE", shares: "BLUE 5, RED 4, YELLOW 1"},
			"IR": {cash: 210, price: 75, pres: "RED", shares: "RED 6, BLUE 2, YELLOW 1, IR 1"},
			"KO": {cash: 0, price: 10, pres: "YELLOW", shares: "YELLOW 8, KO 2"},
		},
		certs: map[string]int{"BLUE": 6, "YELLOW": 2, "RED": 9}, limit: 19,
		order: "SR IR KO", priority: "RED",
	})

	// --- Stock Round 5: the president sells 5 of 6 shares, as in the example of 7.5 ---
	g.play(
		step{"next SR", 0, ""},
		// Red's left neighbour Blue holds 2 shares and must take the presidency; Red
		// keeps 1. All 5 sell at 75; column 5 ends at R6c5, so 75 -> 70 only.
		step{"RED sells 5 IR", -375, "Red 580"},
		step{"BLUE buys 1 IR", 70, "from the market: Blue 126, 3 shares"},
		step{"YELLOW pass", 0, ""},
	)
	g.refuse("RED buys 1 IR", "7.2.4 sold in this stock round")
	g.play(
		step{"RED sells 1 IR", -70, "Red's last one, again in the same round; Red 650"},
		step{"BLUE buys 1 IR", 70, "Blue 56, 4 shares"},
		step{"YELLOW buys 1 IR", 70, "Yellow 26, 2 shares"},
		step{"RED pass", 0, ""},
		step{"BLUE pass", 0, ""},
		step{"YELLOW pass", 0, ""},
		step{"next OR", 0, "the SR is owned entirely by players: R4c5 80 -> R3c5 90"},
	)
	g.check(table{
		round: "OR 5.1", bank: 5768, // 7000 - 732 - 500
		cash: map[string]int{"BLUE": 56, "YELLOW": 26, "RED": 650},
		corps: map[string]corp{
			"SR": {cash: 290, price: 90, pres: "BLUE", shares: "BLUE 5, RED 4, YELLOW 1"},
			"IR": {cash: 210, price: 70, pres: "BLUE", shares: "BLUE 4, YELLOW 2, POOL 3, IR 1"},
			"KO": {cash: 0, price: 10, pres: "YELLOW", shares: "YELLOW 8, KO 2"},
		},
		certs: map[string]int{"BLUE": 7, "YELLOW": 3, "RED": 4}, limit: 19,
		order: "SR IR KO", priority: "RED",
	})

	// --- Operating Round 5.1, the last of the game ---
	g.play(
		step{"SR revenue 120 dividend", -120, "R3c5 90 -> R3c6 100"},
		step{"SR done", 0, ""},
		// 10 a share: Blue 40, Yellow 20, the market's 30 go to the treasury (8.6.1), the
		// offering's share pays nothing.
		step{"IR revenue 100 dividend", -90, "right end again: R6c5 70 -> R5c5 75; treasury 240"},
		step{"IR done", 0, ""},
		// 15 a share: Yellow 120, nothing for the 2 shares of the offering.
		step{"KO revenue 150 dividend", -120, "R10c0 10 -> R10c1 20"},
		step{"KO done", 0, ""},
	)
	g.check(table{
		round: "OR 5.1", bank: 5438, // 7000 - 1032 - 530
		cash: map[string]int{"BLUE": 156, "YELLOW": 178, "RED": 698},
		corps: map[string]corp{
			"SR": {cash: 290, price: 100, pres: "BLUE", shares: "BLUE 5, RED 4, YELLOW 1"},
			"IR": {cash: 240, price: 75, pres: "BLUE", shares: "BLUE 4, YELLOW 2, POOL 3, IR 1"},
			"KO": {cash: 0, price: 20, pres: "YELLOW", shares: "YELLOW 8, KO 2"},
		},
		certs: map[string]int{"BLUE": 7, "YELLOW": 3, "RED": 4}, limit: 19,
		order: "SR IR KO", priority: "RED",
	})

	// 10.3: cash plus shares; the private companies are gone.
	g.scores(map[string]int{
		"BLUE":   156 + 5*100 + 4*75,      // 956
		"YELLOW": 178 + 100 + 2*75 + 8*20, // 588
		"RED":    698 + 4*100,             // 1098
	})
	g.finish()
}

// TestFullGame1889RulebookExamples plays a short four-player game around the
// examples of 8.6.1 (the Iyo Railway pays or withholds 200) and 10.3 (a net worth
// of 1920 including the Uno-Takamatsu Ferry, which stays open in phase 5 and then
// pays 50). Starting cash and the last two prices are made to fit the examples.
func TestFullGame1889RulebookExamples(t *testing.T) {
	g := newFullGame(t, "1889 Shikkoku", 7000)
	g.play(
		step{"player ONE 1000", -1000, ""},
		step{"player TWO 600", -600, ""},
		step{"player THREE 600", -600, ""},
		step{"player FOUR 600", -600, ""},
		step{"buy UTF ONE", 150, "pays 30; One 850"},
		step{"IR par 100 10 ONE", 200, "R0c3; One 650"},
	)
	g.buyIPO("ONE", "IR", 2, 100)
	g.play(step{"ONE buys 1 IR from IR", 100 - 1000, "5 shares: floats; One 350"})
	g.buyIPO("TWO", "IR", 1, 100)   // Two 500
	g.buyIPO("THREE", "IR", 3, 100) // Three 300
	g.play(
		step{"next OR", -30, "One 380"},
		step{"IR revenue 200 keep", -200, "8.6.1 withhold: 200 to the treasury; R0c3 100 -> R0c2 90"},
		step{"IR done", 0, ""},
		step{"next SR", 0, ""},
		step{"UR par 70 10 FOUR", 140, "Four 460"},
	)
	g.buyIPO("FOUR", "UR", 2, 70) // Four 320
	g.play(
		step{"ONE buys 1 UR from UR", 70 - 700, "5 shares: floats; One 310"},
		step{"THREE sells 2 IR", -180, "2 x 90, R0c2 -> R2c2 75; Three 480"},
	)
	g.buyIPO("ONE", "UR", 2, 70) // One 170
	g.play(
		step{"next OR", -30, "One 200"},
		// 20 a share. One 5 shares 100, Two 20, Three 20, the market's 2 shares 40 to the
		// treasury, the offering's share nothing.
		step{"IR revenue 200 dividend", -(100 + 20 + 20 + 40), "8.6.1 pay: R2c2 75 -> R2c3 80"},
	)
	g.check(table{
		round: "OR 2.1", bank: 3420, // 7000 - 1640 - 1940
		cash: map[string]int{"ONE": 300, "TWO": 520, "THREE": 500, "FOUR": 320},
		corps: map[string]corp{
			"IR": {cash: 1000 + 200 + 40, price: 80, pres: "ONE", shares: "ONE 5, TWO 1, THREE 1, POOL 2, IR 1"},
			"UR": {cash: 700, price: 70, pres: "FOUR", shares: "FOUR 4, ONE 3, UR 3"},
		},
		certs: map[string]int{"ONE": 8, "TWO": 1, "THREE": 1, "FOUR": 3}, limit: 14,
		order: "IR UR", priority: "TWO",
	})
	g.saveAndLoad()
	g.play(
		step{"IR cash -450", 450, "the first 5-train"},
		step{"closeprivates", 0, "the ferry is owned by a player and stays"},
		step{"IR done", 0, ""},
		step{"UR revenue 0 keep", 0, "R4c3 70 -> R4c2 65"},
		step{"UR done", 0, ""},
		// The tracker keeps paying 30: TestKnownIssue_1889FerryIncome.
		step{"ONE income 50", 0, "15: from phase 5 the ferry pays 50"},
		step{"next OR", -50, "One 350"},
	)
	if got := g.svc.GetState().Players["ONE"].Cash; got != 350 {
		t.Errorf("One has %d after the ferry's income, want 350", got)
	}
	g.certs(map[string]int{"ONE": 8}) // the ferry still counts
	g.play(
		step{"next SR", 0, ""},
		step{"ONE buys 1 IR", 80, "from the market, the sixth share: One 270"},
		step{"IR value 110", 0, "the prices and cash of the example"},
		step{"UR value 90", 0, ""},
		step{"ONE cash +570", -570, "840"},
	)
	g.scores(map[string]int{
		"ONE":   6*110 + 3*90 + 840 + 150, // 1920
		"TWO":   520 + 110,
		"THREE": 500 + 110,
		"FOUR":  320 + 4*90,
	})
	g.finish()
}

// TestKnownIssue_1889FerryIncome: 15 (G) "If owned by a player when the first
// 5-train is purchased, instead of closing, this Private Company may no longer be
// sold to a Corporation and its revenue is increased to 50."
//
// Expected: after closeprivates (phase 5) the owner gets 50 in the next operating
// round. Actual: 30, unless the income is changed by hand.
func TestKnownIssue_1889FerryIncome(t *testing.T) {
	t.Skip("1889: the Uno-Takamatsu Ferry keeps paying 30 after phase 5 begins")

	g := newFullGame(t, "1889 Shikkoku", 7000)
	g.play(
		step{"player ONE 420", -420, ""},
		step{"player TWO 420", -420, ""},
		step{"player THREE 420", -420, ""},
		step{"player FOUR 420", -420, ""},
		step{"buy UTF ONE", 150, "One 270"},
		step{"next OR", -30, "One 300"},
		step{"closeprivates", 0, "the first 5-train; the ferry stays open"},
		step{"next OR", -50, "One 350"},
	)
}

// TestKnownIssue_ClosedPrivateTakenFromIncome: One owns the ferry (30) and the
// Ehime Railway (10) and sells the Ehime Railway to a corporation, which has to be
// entered by hand as "ONE income 30". When the private companies close, the ferry
// stays open (1889 15 G).
//
// Expected: One still gets the 30 that was entered (the ferry's revenue). Actual:
// 20. Every closed private company the tracker still books under One is taken off
// the income again, although the entered amount no longer contains it; "ONE income
// 50" then pays 40. The same happens to any income entered after closeprivates in
// 1830 and 1846.
func TestKnownIssue_ClosedPrivateTakenFromIncome(t *testing.T) {
	t.Skip("the revenue of closed private companies is taken off an income that was entered by hand")

	g := newFullGame(t, "1889 Shikkoku", 7000)
	g.play(
		step{"player ONE 1000", -1000, ""},
		step{"player TWO 420", -420, ""},
		step{"player THREE 420", -420, ""},
		step{"player FOUR 420", -420, ""},
		step{"buy UTF ONE", 150, ""},
		step{"buy ER ONE", 40, "One 810"},
		step{"IR par 65 10 ONE", 130, ""},
	)
	g.buyIPO("ONE", "IR", 2, 65)
	g.play(
		step{"ONE buys 1 IR from IR", 65 - 650, "5 shares: floats"},
		step{"next OR", -40, ""},
		step{"IR give 80 to ONE", 0, "8.8 the IR buys the Ehime Railway"},
		step{"ONE income 30", 0, "only the ferry is left"},
		step{"closeprivates", 0, ""},
		step{"next OR", -30, "the ferry's 30"},
	)
}

// TestKnownIssue_PrivateSoldToCorporation: a corporation may buy a private
// company from a player (1846 6.91, 1830 3.2, 1889 8.8). It then no longer counts
// towards the seller's certificate limit (1846 5.42 says so outright) and is worth
// nothing at the end (1830 7.0 "Private companies that are owned by corporations
// ... have no value").
//
// Expected: the seller has one certificate less and does not score the private
// company. Actual: no command records the sale ("NYC buy LSL 40" is answered "A
// company buying a private is only available in 1849"). Cash and income can be
// moved by hand, but the seller keeps the certificate and its face value until
// closeprivates.
func TestKnownIssue_PrivateSoldToCorporation(t *testing.T) {
	t.Skip("1846, 1830, 1889: a private company sold to a corporation still counts for the player who sold it")

	t.Run("1846", func(t *testing.T) {
		g := newFullGame(t, "1846", 6500)
		g.play(
			step{"player AMY 400", -400, ""},
			step{"player BOB 400", -400, ""},
			step{"player CARLOS 400", -400, ""},
			step{"buy LSL BOB", 40, ""},
			step{"NYC par 80", 0, ""},
			step{"BOB buys 2 NYC from NYC", 0, "Bob 200"},
			step{"next OR", -15, "Bob 215"},
			step{"NYC buy LSL 40", 0, "6.91: Bob 255, the president's certificate is Bob's only one"},
		)
		g.certs(map[string]int{"BOB": 1})
		g.scores(map[string]int{"AMY": 400, "BOB": 255 + 160, "CARLOS": 400})
	})
	t.Run("1830", func(t *testing.T) {
		g := newFullGame(t, "1830", 12000)
		g.play(
			step{"player ANN 1200", -1200, ""},
			step{"player BEN 1200", -1200, ""},
			step{"buy D&H ANN", 70, "Ann 1130"},
			step{"PRR par 100 10 ANN", 200, ""},
		)
		g.buyIPO("ANN", "PRR", 3, 100)
		g.play(
			step{"BEN buys 1 PRR from PRR", 100 - 1000, "60%: floats"},
			step{"next OR", -15, "Ann 645"},
			step{"PRR buy D&H 140", 0, "3.2 up to twice face value: Ann 785"},
		)
		g.certs(map[string]int{"ANN": 4})
		g.scores(map[string]int{"ANN": 785 + 500, "BEN": 1100 + 100})
	})
	t.Run("1889", func(t *testing.T) {
		g := newFullGame(t, "1889 Shikkoku", 7000)
		g.play(
			step{"player ANN 420", -420, ""},
			step{"player BEN 420", -420, ""},
			step{"buy ER ANN", 40, "Ann 380"},
			step{"UR par 65 10 ANN", 130, ""},
		)
		g.buyIPO("ANN", "UR", 2, 65)
		g.play(
			step{"BEN buys 1 UR from UR", 65 - 650, "5 shares: floats"},
			step{"next OR", -10, "Ann 130"},
			step{"UR buy ER 80", 0, "8.8, the example: Ehime Railway for 80; Ann 210"},
		)
		g.certs(map[string]int{"ANN": 3})
		g.scores(map[string]int{"ANN": 210 + 4*65, "BEN": 355 + 65})
	})
}
