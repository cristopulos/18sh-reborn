package application_test

import (
	"strings"
	"testing"
)

// Full games of 1862: Railway Mania in the Eastern Counties.
//
// Section numbers refer to the rulebook (1862-web.txt). The market is one row.
// A sale moves the token one box left per share, no dividend moves it two boxes
// left, a dividend two boxes right for each time it covers the share price, at
// most four times (7.8.5):
//
//	 0:0    1:7    2:14   3:20   4:26   5:31   6:36   7:40   8:44   9:47
//	10:50  11:52  12:54  13:56  14:58  15:60  16:62  17:65  18:68  19:71
//	20:74  21:78  22:82  23:86  24:90  25:95  26:100 27:105 28:110 29:116
//	30:122 31:128 32:134 33:142 34:150 35:158 36:166 37:174 38:182 39:191
//	40:200 41:210 42:220 43:232 44:245 45:260 46:275 47:292 48:310 49:330
//	50:350 51:375 52:400 53:430 54:460 55:495 56:530 57:570 58:610 59:655
//	60:700 61:750 62:800 63:850 64:900 65:950 66:1000
//
// Below, "#26 100" is box 26. Parliament rounds have no round of their own in
// the tracker: their results are typed at the start of the stock round. Trains,
// track and phases are entered by hand. REDEEMED holds the shares a corporation
// bought back; they are on its charter like its other shares.

// TestFullGame1862 plays a four-player game from the first Parliament round to
// the LNER: eight stock rounds and sixteen operating rounds in all phases. It
// covers charters and an obligation fine, unchartered starts, the Hudson
// manoeuvre, redeemed shares, a merger, a merger with a corporation that has
// operated, an acquisition, two refinancings, receivership that ends with a new
// director and receivership that ends in bankruptcy.
func TestFullGame1862(t *testing.T) {
	g := newFullGame(t, "1862", 15000)

	g.play(
		step{"player ADA 600", -600, "4 players start with 600; seating Ada, Ben, Cleo, Dan"},
		step{"player BEN 600", -600, ""},
		step{"player CLEO 600", -600, ""},
		step{"player DAN 600", -600, ""},
	)

	// --- Parliament rounds 1 and 2 (4.1, 4.2) ---
	g.refuse("ECR par 86 ADA bid 105", "4.2 86 is not on the IPO chart for chartered companies")
	g.refuse("ECR par 100 ADA bid 305", "4.2 3 x 100 and the bid are more than 600")
	g.refuse("ECR par 90 ADA bid 103", "4.1 bids are multiples of 5")
	g.play(
		step{"ECR par 90 ADA bid 105", 105 + 270, "Ada 225; both sums go to the bank"},
		step{"ADA buys 1 ECR from ECR", 90, "4.2 up to two more shares at once: Ada 135"},
		step{"WNR par 62 BEN bid 40", 40 + 186, "Ben 374"},
		step{"FDR par 54 CLEO bid 0", 162, "Cleo 438"},

		// --- Stock Round 1: the priority deal is still with Ada ---
		step{"ADA buys 1 ECR from ECR", 90 - 900 + 180, "Ada 45; 6.5.4 five shares: 10 x 90 less 3 x 60 = 720"},
		step{"BEN buys 1 WNR from WNR", 62, "312"},
		step{"ESR par 56 CLEO unchartered", 0, "6.5.3 3 x 56 to the company: Cleo 270, ESR 168"},
		step{"EUR par 100 DAN unchartered", 0, "Dan 300, EUR 300"},
		step{"ADA pass", 0, ""},
		step{"BEN buys 1 WNR from WNR", 62 - 620 + 180, "250; the WNR floats: 440"},
		step{"CLEO buys 1 ESR from ESR", 0, "214, ESR 224"},
		step{"DAN buys 1 EUR from EUR", 0, "200, EUR 400"},
		step{"ADA pass", 0, ""},
		step{"BEN buys 1 ESR from ESR", 0, "194; the ESR floats: 280"},
	)
	g.refuse("ESR tokens 8", "6.5.4.2 two to seven station markers")
	g.play(
		step{"ESR tokens 2", 80, "200"},
		step{"CLEO pass", 0, ""},
		step{"DAN buys 1 EUR from EUR", 0, "100; the EUR floats: 500"},
		step{"EUR tokens 3", 120, "380"},
		step{"ADA pass", 0, ""},
		step{"BEN buys 1 WNR from WNR", 62, "132; the money goes to the bank, not to the WNR"},
		step{"CLEO pass", 0, ""},
		step{"DAN pass", 0, ""},
		step{"ADA pass", 0, ""},
		step{"BEN pass", 0, ""},
		step{"next OR", 0, ""},
		// 4.3: the FDR has not floated. Cleo owes 5 x 54 = 270 and has 214. The FDR has
		// no train, so its shares bring half of 54 (6.4.1): 3 x 27 = 81.
		step{"CLEO sells 3 FDR @27 flat", -81, "295"},
		step{"CLEO cash -270", 270, "25"},
		step{"close FDR", 0, "4.3 back to the IPO"},
	)
	g.check(table{
		round: "OR 1.1", bank: 12958, // 15000 - 302 - 1740
		cash: map[string]int{"ADA": 45, "BEN": 132, "CLEO": 25, "DAN": 100},
		corps: map[string]corp{
			"ECR": {cash: 720, price: 90, pres: "ADA", shares: "ADA 5, ECR 5"},
			"WNR": {cash: 440, price: 62, pres: "BEN", shares: "BEN 6, WNR 4"},
			"ESR": {cash: 200, price: 56, pres: "CLEO", shares: "CLEO 4, BEN 1, ESR 5"},
			"EUR": {cash: 380, price: 100, pres: "DAN", shares: "DAN 5, EUR 5"},
		},
		// A director's certificate is three shares and one certificate (6.5.2).
		certs: map[string]int{"ADA": 3, "BEN": 5, "CLEO": 2, "DAN": 3}, limit: 13,
		order: "EUR ECR WNR ESR", priority: "CLEO", // Ben was the last to act
	})

	// --- Operating Round 1.1: nobody has a train to run ---
	g.play(
		step{"EUR revenue 0 keep", 0, "#26 100 -> #24 90, under the ECR"},
		step{"EUR cash -200", 200, "two A trains: 180"},
		step{"EUR trainless", 0, "it has a train now"},
		step{"EUR done", 0, ""},
		step{"ECR cash -350", 350, "three A trains and a warranty (7.10): 370"},
		step{"ECR trainless", 0, "it has a train now"},
		step{"ECR done", 0, "#24 90 -> #22 82"},
		step{"WNR cash -100", 100, "340"},
		step{"WNR trainless", 0, "it has a train now"},
		step{"WNR done", 0, "#16 62 -> #14 58"},
		step{"ESR cash -100", 100, "the last A train: 100"},
		step{"ESR trainless", 0, "it has a train now"},
		step{"ESR done", 0, "#13 56 -> #11 52"},
	)
	g.undoRedo()
	g.check(table{
		round: "OR 1.1", bank: 13708, // 15000 - 302 - 990
		cash: map[string]int{"ADA": 45, "BEN": 132, "CLEO": 25, "DAN": 100},
		corps: map[string]corp{
			"ECR": {cash: 370, price: 82, pres: "ADA", shares: "ADA 5, ECR 5"},
			"WNR": {cash: 340, price: 58, pres: "BEN", shares: "BEN 6, WNR 4"},
			"ESR": {cash: 100, price: 52, pres: "CLEO", shares: "CLEO 4, BEN 1, ESR 5"},
			"EUR": {cash: 180, price: 90, pres: "DAN", shares: "DAN 5, EUR 5"},
		},
		certs: map[string]int{"ADA": 3, "BEN": 5, "CLEO": 2, "DAN": 3}, limit: 13,
		order: "EUR ECR WNR ESR", priority: "CLEO",
	})

	// --- Stock Round 2 (nobody has the 162 for a charter) ---
	g.play(
		step{"next SR", 0, ""},
		step{"CLEO pass", 0, ""},
		step{"DAN sells 1 EUR", -90, "#24 90 -> #23 86; Dan 190"},
		step{"DAN buys 1 ESR from ESR", 0, "52: Dan 138, ESR 152"},
		step{"ADA sells 2 ECR", -164, "2 x 82; #22 82 -> #20 74; Ada 209"},
	)
	g.refuse("ADA buys 1 ECR", "6.5.1 sold in this stock round")
	g.play(
		step{"ADA buys 1 EUR from POOL", 86, "123"},
		step{"BEN sells 1 ESR", -52, "#11 52 -> #10 50; Ben 184"},
		step{"BEN buys 1 ECR from POOL", 74, "110"},
		step{"CLEO pass", 0, ""},
		step{"DAN buys 1 ESR from POOL", 50, "88"},
		step{"ADA buys 1 WNR from WNR", 62, "6.5.1 the par price of 62, not the market price of 58: 61"},
		step{"BEN buys 1 ECR from POOL", 74, "36"},
		step{"CLEO pass", 0, ""},
		step{"DAN pass", 0, ""},
		step{"ADA pass", 0, ""},
		step{"BEN pass", 0, ""},
		step{"next OR", 0, "no end-of-round price changes in 1862"},
	)

	// --- Operating Round 2.1: phase B ---
	g.play(
		// 9 a share: Dan 36, Ada 9, the EUR's own 5 shares 45.
		step{"EUR revenue 90 dividend", -90, "at least 86: #23 86 -> #25 95; 225"},
		step{"EUR cash -200", 200, "the first B train: 25"},
		step{"EUR done", 0, ""},
		// 7.8.6: 50 is below 74; the least multiple of 10 that reaches it is 30. 8 a
		// share on 80: Ada 24, Ben 16; the shares in the IPO get nothing.
		step{"ECR hudson 50", -40 + 30, "#20 74 -> #22 82; 340"},
		step{"ECR cash -200", 200, "140"},
		step{"ECR done", 0, ""},
		step{"WNR revenue 60 keep", -60, "#14 58 -> #12 54; 400"},
		step{"WNR cash -200", 200, "200"},
		step{"WNR done", 0, ""},
		// 4 a share: Cleo 16, Dan 8, ESR 16.
		step{"ESR revenue 40 dividend", -40, "less than 50: no move; 168"},
		step{"ESR done", 0, ""},
	)
	g.check(table{
		round: "OR 2.1", bank: 14148, // 15000 - 319 - 533
		cash: map[string]int{"ADA": 94, "BEN": 52, "CLEO": 41, "DAN": 132},
		corps: map[string]corp{
			"ECR": {cash: 140, price: 82, pres: "ADA", shares: "ADA 3, BEN 2, ECR 5"},
			"WNR": {cash: 200, price: 54, pres: "BEN", shares: "BEN 6, ADA 1, WNR 3"},
			"ESR": {cash: 168, price: 50, pres: "CLEO", shares: "CLEO 4, DAN 2, ESR 4"},
			"EUR": {cash: 25, price: 95, pres: "DAN", shares: "DAN 4, ADA 1, EUR 5"},
		},
		certs: map[string]int{"ADA": 3, "BEN": 6, "CLEO": 2, "DAN": 4}, limit: 13,
		order: "EUR ECR WNR ESR", priority: "CLEO",
	})

	// --- Stock Round 3: the NGC starts ---
	g.play(
		step{"next SR", 0, ""},
		step{"CLEO pass", 0, ""},
		step{"DAN sells 2 ESR", -100, "#10 50 -> #8 44; Dan 232"},
		step{"NGC par 54 DAN unchartered", 0, "Dan 70, NGC 162; under the WNR"},
		step{"ADA buys 1 NGC from NGC", 0, "Ada 40, NGC 216"},
		step{"BEN sells 1 ECR", -82, "#22 82 -> #21 78; Ben 134"},
		step{"BEN buys 1 NGC from NGC", 0, "Ben 80; the NGC floats: 270"},
		step{"NGC tokens 2", 80, "190"},
		step{"CLEO pass", 0, ""},
		step{"DAN buys 1 NGC from NGC", 0, "Dan 16, NGC 244"},
		step{"ADA pass", 0, ""},
		step{"BEN buys 1 WNR from WNR", 62, "Ben 18"},
		step{"CLEO pass", 0, ""},
		step{"DAN pass", 0, ""},
		step{"ADA pass", 0, ""},
		step{"BEN pass", 0, ""},
		step{"next OR", 0, ""},
	)

	// --- Operating Round 3.1: redeemed shares (7.13) ---
	g.play(
		// 20 a share: Dan 80, Ada 20, EUR 100.
		step{"EUR revenue 200 dividend", -200, "twice 95: #25 95 -> #29 116; 125"},
		step{"EUR done", 0, ""},
		// 16 a share: Ada 48, Ben 16; the pool and the IPO get nothing.
		step{"ECR revenue 160 dividend", -64, "twice 78: #21 78 -> #25 95; 140"},
		step{"ECR buys 1 ECR from pool", 95, "45, the price does not move"},
	)
	g.refuse("ECR buys 1 ECR from pool", "7.13 one share in an operating round")
	g.play(
		step{"ECR done", 0, ""},
		// 10 a share: Ben 70, Ada 10.
		step{"WNR revenue 100 dividend", -80, "#12 54 -> #14 58; 200"},
		step{"WNR done", 0, ""},
		step{"NGC cash -200", 200, "a B train: 44"},
		step{"NGC trainless", 0, "it has a train now"},
		step{"NGC done", 0, "#12 54 -> #10 50"},
		// 4 a share: Cleo 16, ESR 16, the 2 shares in the pool nothing.
		step{"ESR revenue 40 dividend", -32, "no move; 184"},
		step{"ESR buys 1 ESR from pool", 44, "140"},
		step{"ESR done", 0, ""},
	)
	g.check(table{
		round: "OR 3.1", bank: 14071, // 15000 - 375 - 554
		cash: map[string]int{"ADA": 118, "BEN": 104, "CLEO": 57, "DAN": 96},
		corps: map[string]corp{
			"ECR": {cash: 45, price: 95, pres: "ADA", shares: "ADA 3, BEN 1, REDEEMED 1, ECR 5"},
			"WNR": {cash: 200, price: 58, pres: "BEN", shares: "BEN 7, ADA 1, WNR 2"},
			"ESR": {cash: 140, price: 44, pres: "CLEO", shares: "CLEO 4, POOL 1, REDEEMED 1, ESR 4"},
			"EUR": {cash: 125, price: 116, pres: "DAN", shares: "DAN 4, ADA 1, EUR 5"},
			"NGC": {cash: 44, price: 50, pres: "DAN", shares: "DAN 4, ADA 1, BEN 1, NGC 4"},
		},
		certs: map[string]int{"ADA": 4, "BEN": 7, "CLEO": 2, "DAN": 4}, limit: 13,
		order: "EUR ECR WNR NGC ESR", priority: "CLEO",
	})

	// --- Operating Round 3.2: the NGC merges into the EUR ---
	g.play(
		step{"next OR", 0, ""},
		// 7.5.3: 50 + 116/2 = 108, down to 105; par 100.
		// Dan has 8 shares and returns 4, the NGC's first: he keeps 4 EUR. Ada returns
		// her NGC share and keeps 1 EUR. Ben has 1 NGC share, an option: he swaps it
		// with the EUR's treasury (nobody else has EUR shares left to give) and pays 52
		// to keep it. The treasury then has 4 EUR and 5 NGC and returns 4 NGC. The last
		// NGC share is an option; no EUR share is in the pool, so it is sold for half of
		// 105 rounded up, 53.
		step{"merge NGC + EUR redeem BEN", 52 - 53, "EUR 125 + 44 + 53 = 222; Ben 52"},
	)
	g.undoRedo()
	g.price("EUR", 105)
	g.play(
		// 32 a share: Dan 128, Ada 32, Ben 32, EUR 128. Three times 105 is 315.
		step{"EUR revenue 320 dividend", -320, "7.5 neither had operated, so the EUR does: #27 105 -> #33 142; 350"},
		step{"EUR cash -200", 200, "150"},
		step{"EUR done", 0, ""},
		step{"ECR revenue 170 keep", -170, "#25 95 -> #23 86; 215"},
		step{"ECR cash -200", 200, "the last B train: 15"},
		step{"ECR done", 0, ""},
		// 12 a share: Ben 84, Ada 12.
		step{"WNR revenue 120 dividend", -96, "twice 58 is 116: #14 58 -> #18 68"},
		step{"WNR done", 0, ""},
		// 5 a share: Cleo 20; the ESR's 4 shares and the redeemed one 25.
		step{"ESR revenue 50 dividend", -45, "#8 44 -> #10 50; 165"},
		step{"ESR buys 1 ESR from pool", 50, "115"},
		step{"ESR done", 0, ""},
	)
	g.check(table{
		round: "OR 3.2", bank: 13889, // 15000 - 631 - 480
		cash: map[string]int{"ADA": 162, "BEN": 168, "CLEO": 77, "DAN": 224},
		corps: map[string]corp{
			"ECR": {cash: 15, price: 86, pres: "ADA", shares: "ADA 3, BEN 1, REDEEMED 1, ECR 5"},
			"WNR": {cash: 200, price: 68, pres: "BEN", shares: "BEN 7, ADA 1, WNR 2"},
			"ESR": {cash: 115, price: 50, pres: "CLEO", shares: "CLEO 4, REDEEMED 2, ESR 4"},
			"EUR": {cash: 150, price: 142, pres: "DAN", shares: "DAN 4, ADA 1, BEN 1, EUR 4"},
		},
		certs: map[string]int{"ADA": 3, "BEN": 7, "CLEO": 2, "DAN": 2}, limit: 13,
		order: "EUR ECR WNR ESR", priority: "CLEO",
	})

	// --- Parliament round and Stock Round 4 ---
	g.play(
		step{"next SR", 0, ""},
		step{"SVR par 62 DAN bid 10", 196, "Dan 28; the priority deal stays with Cleo"},
		step{"CLEO buys 1 ESR from ESR", 0, "50: Cleo 27, ESR 165"},
		step{"DAN pass", 0, ""},
		step{"ADA buys 1 SVR from SVR", 62, "100"},
		step{"BEN buys 1 SVR from SVR", 62 - 440, "106; the SVR floats: 440. Dan has met his obligation"},
		step{"CLEO pass", 0, ""},
		step{"DAN sells 1 EUR", -142, "#33 142 -> #32 134; Dan 170"},
		step{"DAN buys 1 SVR from SVR", 62, "108"},
		step{"ADA buys 1 WNR from WNR", 62, "38"},
		step{"BEN buys 1 WNR from WNR", 62, "44"},
		step{"CLEO pass", 0, ""},
		step{"DAN buys 1 SVR from SVR", 62, "46"},
		step{"ADA pass", 0, ""},
		step{"BEN pass", 0, ""},
		step{"CLEO pass", 0, ""},
		step{"DAN pass", 0, ""},
		step{"next OR", 0, ""},
	)
	g.check(table{
		round: "OR 4.1", bank: 13875, // 15000 - 155 - 970
		cash: map[string]int{"ADA": 38, "BEN": 44, "CLEO": 27, "DAN": 46},
		corps: map[string]corp{
			"ECR": {cash: 15, price: 86, pres: "ADA", shares: "ADA 3, BEN 1, REDEEMED 1, ECR 5"},
			"WNR": {cash: 200, price: 68, pres: "BEN", shares: "BEN 8, ADA 2"},
			"ESR": {cash: 165, price: 50, pres: "CLEO", shares: "CLEO 5, REDEEMED 2, ESR 3"},
			"EUR": {cash: 150, price: 134, pres: "DAN", shares: "DAN 3, ADA 1, BEN 1, POOL 1, EUR 4"},
			"SVR": {cash: 440, price: 62, pres: "DAN", shares: "DAN 5, ADA 1, BEN 1, SVR 3"},
		},
		certs: map[string]int{"ADA": 5, "BEN": 9, "CLEO": 3, "DAN": 4}, limit: 13,
		order: "EUR ECR WNR SVR ESR", priority: "ADA",
	})

	// --- Operating Round 4.1: phase C, the ESR refinances ---
	g.play(
		// 28 a share: Dan 84, Ada 28, Ben 28, EUR 112.
		step{"EUR revenue 280 dividend", -252, "twice 134 is 268: #32 134 -> #36 166; 262"},
		step{"EUR buys 1 EUR from pool", 166, "96"},
		step{"EUR done", 0, ""},
		// 18 a share: Ada 54, Ben 18, the redeemed share 18.
		step{"ECR revenue 180 dividend", -90, "twice 86 is 172: #23 86 -> #27 105; 33"},
		step{"ECR done", 0, ""},
		step{"WNR revenue 90 keep", -90, "#18 68 -> #16 62; 290"},
		step{"WNR cash -280", 280, "the first C train: 10; the A trains rust"},
		step{"WNR done", 0, ""},
		step{"SVR cash -280", 280, "160"},
		step{"SVR trainless", 0, "it has a train now"},
		step{"SVR done", 0, "#16 62 -> #14 58"},
		step{"ESR trainless", 0, "it had only an A train"},
		step{"ESR revenue 0 keep", 0, "#10 50 -> #8 44"},
	)
	g.refuse("ESR refinance redeem CLEO DAN", "Dan has no ESR share")
	g.play(
		// 7.11.2, 5.2.4: Cleo has 50% and no ordinary share is in the pool. Her two
		// ordinary shares go there and the director's certificate becomes an option:
		// she keeps it for half of 44, 22. The ESR returns 2 of its 5 shares and sells
		// the option share for 22. The bank pays 10 x 54, the par space below 56.
		step{"ESR refinance redeem CLEO sell ESR", 22 - 22 - 540, "Cleo 5, ESR 165 + 22 + 540 = 727"},
	)
	g.undoRedo()
	g.play(
		step{"ESR cash -560", 560, "the last two C trains: 167"},
		step{"ESR trainless", 0, "it has trains again"},
		step{"ESR buys 1 ESR from pool", 44, "123"},
		step{"ESR done", 0, ""},
	)
	g.check(table{
		round: "OR 4.1", bank: 14233, // 15000 - 345 - 422
		cash: map[string]int{"ADA": 120, "BEN": 90, "CLEO": 5, "DAN": 130},
		corps: map[string]corp{
			"ECR": {cash: 33, price: 105, pres: "ADA", shares: "ADA 3, BEN 1, REDEEMED 1, ECR 5"},
			"WNR": {cash: 10, price: 62, pres: "BEN", shares: "BEN 8, ADA 2"},
			"ESR": {cash: 123, price: 44, pres: "CLEO", shares: "CLEO 3, POOL 4, REDEEMED 1, ESR 2"},
			"EUR": {cash: 96, price: 166, pres: "DAN", shares: "DAN 3, ADA 1, BEN 1, REDEEMED 1, EUR 4"},
			"SVR": {cash: 160, price: 58, pres: "DAN", shares: "DAN 5, ADA 1, BEN 1, SVR 3"},
		},
		certs: map[string]int{"ADA": 5, "BEN": 9, "CLEO": 1, "DAN": 4}, limit: 13,
		order: "EUR ECR WNR SVR ESR", priority: "ADA",
	})

	// --- Operating Round 4.2: the SVR acquires the ESR ---
	g.play(
		step{"next OR", 0, ""},
		// 35 a share: Dan 105, Ada 35, Ben 35, EUR 175.
		step{"EUR revenue 350 dividend", -350, "twice 166 is 332: #36 166 -> #40 200; 271"},
		step{"EUR done", 0, ""},
		// 100 + 10 = 110, 11 a share: Ada 33, Ben 11, the redeemed share 11.
		step{"ECR hudson 100", -55 + 10, "#27 105 -> #29 116; 34"},
		step{"ECR done", 0, ""},
		// 19 a share: Ben 152, Ada 38.
		step{"WNR revenue 190 dividend", -190, "three times 62 is 186: #16 62 -> #22 82"},
		step{"WNR done", 0, ""},
		// 15 a share: Dan 75, Ada 15, Ben 15.
		step{"SVR revenue 150 dividend", -105, "twice 58 is 116: #14 58 -> #18 68"},
		// 7.14: 44 + 68/2 = 78; par 74. The 3 SVR shares in the IPO go to the pool.
		// Dan has 50%: he gets these 3 for the director's certificate, returns 2 and
		// pays 39 for the option share: 3. Ada sells her option share for 39. Ben keeps
		// his for 39. Cleo has 30%: she gets 3 ordinary shares for the director's
		// certificate, returns 1 and can only sell the option share: 1. The treasury has
		// 3 ESR shares, returns 1, swaps 2 and pays 39 for the option share: 2.
		step{"merge ESR + SVR norun redeem DAN BEN SVR sell ADA CLEO", 3*39 - 2*39,
			"SVR 160 + 123 - 39 = 244; Dan 271, Ada 280, Ben 264, Cleo 44"},
	)
	g.undoRedo()
	g.check(table{
		round: "OR 4.2", bank: 13582, // 15000 - 859 - 559
		cash: map[string]int{"ADA": 280, "BEN": 264, "CLEO": 44, "DAN": 271},
		corps: map[string]corp{
			"ECR": {cash: 34, price: 116, pres: "ADA", shares: "ADA 3, BEN 1, REDEEMED 1, ECR 5"},
			"WNR": {cash: 10, price: 82, pres: "BEN", shares: "BEN 8, ADA 2"},
			"EUR": {cash: 271, price: 200, pres: "DAN", shares: "DAN 3, ADA 1, BEN 1, REDEEMED 1, EUR 4"},
			"SVR": {cash: 244, price: 78, pres: "DAN", shares: "DAN 3, BEN 1, CLEO 1, POOL 3, SVR 2"},
		},
		certs: map[string]int{"ADA": 4, "BEN": 9, "CLEO": 1, "DAN": 2}, limit: 13,
		order: "EUR ECR WNR SVR", priority: "ADA",
	})

	g.saveAndLoad()

	// --- Stock Round 5: the ECR loses its director ---
	g.play(
		step{"next SR", 0, ""},
		step{"ADA sells 3 ECR", -348, "#29 116 -> #26 100; Ada 628. Nobody else has 3 shares: receivership (8.0)"},
		step{"LH par 100 ADA unchartered", 0, "Ada 328, LH 300; under the ECR"},
	)
	g.refuse("BEN buys 1 ECR from POOL", "6.3 the director's certificate cannot be bought from the pool")
	g.play(
		step{"BEN buys 1 LH from LH", 0, "Ben 164, LH 400"},
		step{"CLEO pass", 0, ""},
		step{"DAN buys 1 SVR from POOL", 78, "193"},
		step{"ADA buys 1 LH from LH", 0, "Ada 228; the LH floats: 500"},
		step{"LH tokens 2", 80, "420"},
		step{"BEN buys 1 SVR from POOL", 78, "86"},
		step{"CLEO pass", 0, ""},
		step{"DAN buys 1 SVR from POOL", 78, "115"},
		step{"ADA buys 1 EUR from EUR", 0, "200: Ada 28, EUR 471"},
		step{"BEN pass", 0, ""},
		step{"CLEO pass", 0, ""},
		step{"DAN pass", 0, ""},
		step{"ADA pass", 0, ""},
		step{"next OR", 0, ""},
	)

	// --- Operating Round 5.1: phase D ---
	g.play(
		// 42 a share: Dan 126, Ada 84, Ben 42, EUR 168.
		step{"EUR revenue 420 dividend", -420, "#40 200 -> #44 245; 639"},
		step{"EUR cash -360", 360, "the first D train: 279"},
		step{"EUR done", 0, ""},
	)
	g.refuse("ECR revenue 120 dividend", "7.3 a company in receivership retains its revenue")
	g.play(
		step{"ECR revenue 120 keep", -120, "#26 100 -> #24 90; 154"},
		step{"ECR done", 0, ""},
		step{"LH cash -360", 360, "60"},
		step{"LH trainless", 0, "it has a train now"},
		step{"LH done", 0, "90, under the ECR"},
		// 20 a share: Ben 160, Ada 40.
		step{"WNR revenue 200 dividend", -200, "#22 82 -> #26 100"},
		step{"WNR done", 0, ""},
		// 24 a share: Dan 120, Ben 48, Cleo 24, SVR 48.
		step{"SVR revenue 240 dividend", -240, "three times 78 is 234: #21 78 -> #27 105; 292"},
		step{"SVR done", 0, ""},
	)
	g.check(table{
		round: "OR 5.1", bank: 13288, // 15000 - 917 - 795
		cash: map[string]int{"ADA": 152, "BEN": 336, "CLEO": 68, "DAN": 361},
		corps: map[string]corp{
			"ECR": {cash: 154, price: 90, pres: "", shares: "BEN 1, POOL 3, REDEEMED 1, ECR 5"},
			"WNR": {cash: 10, price: 100, pres: "BEN", shares: "BEN 8, ADA 2"},
			"EUR": {cash: 279, price: 245, pres: "DAN", shares: "DAN 3, ADA 2, BEN 1, REDEEMED 1, EUR 3"},
			"SVR": {cash: 292, price: 105, pres: "DAN", shares: "DAN 5, BEN 2, CLEO 1, SVR 2"},
			"LH":  {cash: 60, price: 90, pres: "ADA", shares: "ADA 4, BEN 1, LH 5"},
		},
		certs: map[string]int{"ADA": 6, "BEN": 11, "CLEO": 1, "DAN": 4}, limit: 13,
		order: "EUR ECR LH WNR SVR", priority: "BEN",
	})

	// --- Operating Round 5.2: the LH merges with the WNR, which has operated ---
	g.play(
		step{"next OR", 0, ""},
		// 50 a share: Dan 150, Ada 100, Ben 50, EUR 200.
		step{"EUR revenue 500 dividend", -500, "twice 245 is 490: #44 245 -> #48 310; 479"},
		step{"EUR cash -360", 360, "the last D train: 119"},
		step{"EUR done", 0, ""},
		// 26 a share: Dan 130, Ben 52, Cleo 26, SVR 52.
		step{"SVR revenue 260 dividend", -260, "twice 105 is 210: #27 105 -> #31 128; 344"},
		step{"SVR done", 0, ""},
		// 21 a share: Ben 168, Ada 42.
		step{"WNR revenue 210 dividend", -210, "#26 100 -> #30 122"},
		step{"WNR done", 0, ""},
		step{"ECR revenue 130 keep", -130, "#24 90 -> #22 82; 284"},
		step{"ECR done", 0, ""},
	)
	g.refuse("merge ECR + LH", "8.0 a company in receivership cannot merge")
	g.play(
		// 7.5.3: 90 + 122/2 = 151, down to 150; par 100.
		// Ada, who starts, has 6 shares and returns 2 WNR and 1 ordinary LH: 3. Ben has
		// 9 and returns 4 WNR, the director's certificate among them. For the other 4 he
		// gets Ada's LH share from the pool and 3 from the LH's treasury, one of them an
		// option he pays 75 for: 5. The treasury has 2 LH and 3 WNR, returns 2 WNR and,
		// with no LH share in the pool, sells the option share for 75.
		step{"merge WNR + LH redeem BEN", 75 - 75, "LH 60 + 10 + 75 = 145; Ben has the most shares and becomes director"},
	)
	g.undoRedo()
	g.check(table{
		round: "OR 5.2", bank: 12548, // 15000 - 1560 - 892
		cash: map[string]int{"ADA": 294, "BEN": 531, "CLEO": 94, "DAN": 641},
		corps: map[string]corp{
			"ECR": {cash: 284, price: 82, pres: "", shares: "BEN 1, POOL 3, REDEEMED 1, ECR 5"},
			"EUR": {cash: 119, price: 310, pres: "DAN", shares: "DAN 3, ADA 2, BEN 1, REDEEMED 1, EUR 3"},
			"SVR": {cash: 344, price: 128, pres: "DAN", shares: "DAN 5, BEN 2, CLEO 1, SVR 2"},
			// 5.1.1: the LH's turn is over, and there is no move for a missing dividend.
			"LH": {cash: 145, price: 150, pres: "BEN", shares: "BEN 5, ADA 3, LH 2"},
		},
		certs: map[string]int{"ADA": 5, "BEN": 7, "CLEO": 1, "DAN": 4}, limit: 13,
		order: "EUR SVR ECR LH", priority: "BEN",
	})
	if got := g.svc.GetState().ActiveCompany; got != "" {
		t.Errorf("%s is to operate, but every company has had its turn", got)
	}

	// --- Stock Round 6: the EUR goes into receivership and out of it ---
	g.play(
		step{"next SR", 0, ""},
		step{"BEN buys 1 LH from LH", 0, "150: Ben 381, LH 295"},
		step{"CLEO buys 1 ECR from ECR", 90, "from the IPO at par: 4"},
		step{"DAN sells 3 EUR", -930, "#48 310 -> #45 260; Dan 1571; Ada has 2 shares, Ben 1"},
		step{"DAN buys 1 SVR from SVR", 0, "128: Dan 1443, SVR 472"},
	)
	if c := g.svc.GetState().Companies["EUR"]; !c.Receivership || c.President != "" {
		t.Errorf("the EUR should be in receivership")
	}
	g.play(
		step{"ADA buys 1 EUR from EUR", 0, "8.0 260 for her third share: Ada 34, EUR 379; Ada is director"},
		step{"BEN buys 1 EUR from POOL", 260, "the pool now holds ordinary shares: 121"},
		step{"CLEO pass", 0, ""},
		step{"YN par 142 DAN unchartered", 0, "Dan 1017, YN 426"},
		step{"ADA pass", 0, ""},
		step{"BEN pass", 0, ""},
		step{"CLEO pass", 0, ""},
		step{"DAN buys 1 YN from YN", 0, "Dan 875, YN 568"},
		step{"ADA pass", 0, ""},
		step{"BEN pass", 0, ""},
		step{"CLEO pass", 0, ""},
		step{"DAN buys 1 YN from YN", 0, "Dan 733; the YN floats: 710"},
		step{"YN tokens 4", 160, "550"},
	)
	g.refuse("DAN buys 1 EUR from POOL", "6.5.1 sold in this stock round")
	g.play(
		step{"ADA pass", 0, ""},
		step{"BEN pass", 0, ""},
		step{"CLEO pass", 0, ""},
		step{"DAN pass", 0, ""},
		step{"next OR", 0, ""},
	)

	// --- Operating Round 6.1: phase E, the ECR goes bankrupt ---
	g.play(
		// 56 a share: Ada 168, Ben 112, EUR 168, the pool's 2 shares nothing.
		step{"EUR revenue 560 dividend", -448, "twice 260 is 520: #45 260 -> #49 330; 547"},
		step{"EUR cash -500", 500, "the first E train: 47; the B trains rust"},
		step{"EUR done", 0, ""},
		// 31 a share: Ben 186, Ada 93, LH 31.
		step{"LH revenue 310 dividend", -310, "#34 150 -> #38 182; 326"},
		step{"LH done", 0, ""},
		step{"YN cash -500", 500, "50"},
		step{"YN trainless", 0, "it has a train now"},
		step{"YN done", 0, "#33 142 -> #31 128, under the SVR"},
		// 30 a share: Dan 180, Ben 60, Cleo 30, SVR 30.
		step{"SVR revenue 300 dividend", -300, "twice 128 is 256: #31 128 -> #35 158; 502"},
		step{"SVR cash -500", 500, "the last E train: 2"},
		step{"SVR done", 0, ""},
		step{"ECR trainless", 0, "its B trains are gone"},
		step{"ECR revenue 0 keep", 0, "#22 82 -> #20 74"},
		// 7.3: an F train costs 600, the ECR has 284. 7.12: half of 74 a share for Ben
		// and Cleo, nothing for the pool; the treasury goes to the bank.
		step{"ECR bankrupt", 284 - 2*37, ""},
	)
	g.undoRedo()
	g.check(table{
		round: "OR 6.1", bank: 12780, // 15000 - 1795 - 425
		cash: map[string]int{"ADA": 295, "BEN": 516, "CLEO": 71, "DAN": 913},
		corps: map[string]corp{
			"EUR": {cash: 47, price: 330, pres: "ADA", shares: "ADA 3, BEN 2, POOL 2, REDEEMED 1, EUR 2"},
			"SVR": {cash: 2, price: 158, pres: "DAN", shares: "DAN 6, BEN 2, CLEO 1, SVR 1"},
			"LH":  {cash: 326, price: 182, pres: "BEN", shares: "BEN 6, ADA 3, LH 1"},
			"YN":  {cash: 50, price: 128, pres: "DAN", shares: "DAN 5, YN 5"},
		},
		certs: map[string]int{"ADA": 4, "BEN": 8, "CLEO": 1, "DAN": 7}, limit: 13,
		order: "EUR LH YN SVR", priority: "ADA",
	})

	// --- Operating Rounds 6.2 and 6.3 (three in a set since phase D) ---
	g.play(
		step{"next OR", 0, ""},
		// 70 a share: Ada 210, Ben 140, EUR 210.
		step{"EUR revenue 700 dividend", -560, "twice 330 is 660: #49 330 -> #53 430; 257"},
		step{"EUR done", 0, ""},
		// 39 a share: Ben 234, Ada 117, LH 39.
		step{"LH revenue 390 dividend", -390, "twice 182 is 364: #38 182 -> #42 220; 365"},
		step{"LH done", 0, ""},
		// 33 a share: Dan 198, Ben 66, Cleo 33, SVR 33.
		step{"SVR revenue 330 dividend", -330, "twice 158 is 316: #35 158 -> #39 191; 35"},
		step{"SVR done", 0, ""},
		// 17 a share: Dan 85, YN 85.
		step{"YN revenue 170 dividend", -170, "#31 128 -> #33 142; 135"},
		step{"YN done", 0, ""},
	)
	g.check(table{
		round: "OR 6.2", bank: 11330, // 15000 - 2878 - 792
		cash: map[string]int{"ADA": 622, "BEN": 956, "CLEO": 104, "DAN": 1196},
		corps: map[string]corp{
			"EUR": {cash: 257, price: 430, pres: "ADA", shares: "ADA 3, BEN 2, POOL 2, REDEEMED 1, EUR 2"},
			"SVR": {cash: 35, price: 191, pres: "DAN", shares: "DAN 6, BEN 2, CLEO 1, SVR 1"},
			"LH":  {cash: 365, price: 220, pres: "BEN", shares: "BEN 6, ADA 3, LH 1"},
			"YN":  {cash: 135, price: 142, pres: "DAN", shares: "DAN 5, YN 5"},
		},
		certs: map[string]int{"ADA": 4, "BEN": 8, "CLEO": 1, "DAN": 7}, limit: 13,
		order: "EUR LH SVR YN", priority: "ADA",
	})
	g.play(
		step{"next OR", 0, ""},
		step{"EUR revenue 730 keep", -730, "#53 430 -> #51 375; 987"},
		step{"EUR cash -600", 600, "the first F train: 387; the C trains rust"},
		step{"EUR done", 0, ""},
		// 24 a share: Ben 144, Ada 72, LH 24.
		step{"LH revenue 240 dividend", -240, "#42 220 -> #44 245; 389"},
		step{"LH done", 0, ""},
		// 20 a share: Dan 120, Ben 40, Cleo 20, SVR 20.
		step{"SVR revenue 200 dividend", -200, "#39 191 -> #41 210; 55"},
		step{"SVR done", 0, ""},
		step{"YN revenue 180 keep", -180, "#33 142 -> #31 128; 315"},
		step{"YN done", 0, ""},
	)
	g.check(table{
		round: "OR 6.3", bank: 10580, // 15000 - 3274 - 1146
		cash: map[string]int{"ADA": 694, "BEN": 1140, "CLEO": 124, "DAN": 1316},
		corps: map[string]corp{
			"EUR": {cash: 387, price: 375, pres: "ADA", shares: "ADA 3, BEN 2, POOL 2, REDEEMED 1, EUR 2"},
			"SVR": {cash: 55, price: 210, pres: "DAN", shares: "DAN 6, BEN 2, CLEO 1, SVR 1"},
			"LH":  {cash: 389, price: 245, pres: "BEN", shares: "BEN 6, ADA 3, LH 1"},
			"YN":  {cash: 315, price: 128, pres: "DAN", shares: "DAN 5, YN 5"},
		},
		certs: map[string]int{"ADA": 4, "BEN": 8, "CLEO": 1, "DAN": 7}, limit: 13,
		order: "EUR LH SVR YN", priority: "ADA",
	})

	// --- Parliament round and Stock Round 7: the merged NGC starts again (7.5.7) ---
	g.play(
		step{"next SR", 0, ""},
		step{"NGC par 100 DAN bid 20", 320, "996"},
		step{"DAN buys 2 NGC from NGC", 200 - 820, "796; 4.2 it floats at once: 1000 - 180"},
		step{"ADA buys 1 EUR from POOL", 375, "319"},
		step{"BEN buys 1 EUR from POOL", 375, "765"},
		step{"CLEO buys 1 NGC from NGC", 100, "24"},
		step{"DAN buys 1 YN from YN", 0, "128: Dan 668, YN 443"},
		step{"ADA sells 1 LH", -245, "6.4.2 above 200 the first share of a player who is not director is ignored; Ada 564"},
	)
	g.price("LH", 245)
	g.play(
		step{"ADA buys 1 YN from YN", 0, "Ada 436, YN 571"},
		step{"BEN buys 1 LH from POOL", 245, "520"},
		step{"CLEO pass", 0, ""},
		step{"DAN buys 1 NGC from NGC", 100, "568"},
		step{"ADA buys 1 YN from YN", 0, "Ada 308, YN 699"},
		step{"BEN buys 1 YN from YN", 0, "Ben 392, YN 827"},
		step{"CLEO pass", 0, ""},
		step{"DAN pass", 0, ""},
		step{"ADA pass", 0, ""},
		step{"BEN pass", 0, ""},
		step{"next OR", 0, ""},
	)
	g.check(table{
		round: "OR 7.1", bank: 11230, // 15000 - 1292 - 2478
		cash: map[string]int{"ADA": 308, "BEN": 392, "CLEO": 24, "DAN": 568},
		corps: map[string]corp{
			"EUR": {cash: 387, price: 375, pres: "ADA", shares: "ADA 4, BEN 3, REDEEMED 1, EUR 2"},
			"SVR": {cash: 55, price: 210, pres: "DAN", shares: "DAN 6, BEN 2, CLEO 1, SVR 1"},
			"LH":  {cash: 389, price: 245, pres: "BEN", shares: "BEN 7, ADA 2, LH 1"},
			"YN":  {cash: 827, price: 128, pres: "DAN", shares: "DAN 6, ADA 2, BEN 1, YN 1"},
			"NGC": {cash: 820, price: 100, pres: "DAN", shares: "DAN 6, CLEO 1, NGC 3"},
		},
		certs: map[string]int{"ADA": 6, "BEN": 11, "CLEO": 2, "DAN": 12}, limit: 13,
		order: "EUR LH SVR YN NGC", priority: "CLEO",
	})

	// --- Operating Round 7.1: phases G and H ---
	g.play(
		// 80 a share: Ada 320, Ben 240, EUR 240.
		step{"EUR revenue 800 dividend", -800, "twice 375 is 750: #51 375 -> #55 495; 627"},
		step{"EUR cash -600", 600, "the last F train: 27"},
		step{"EUR done", 0, ""},
		// 25 a share: Ben 175, Ada 50, LH 25.
		step{"LH revenue 250 dividend", -250, "#44 245 -> #46 275; 414"},
		step{"LH done", 0, ""},
		// 22 a share: Dan 132, Ben 44, Cleo 22, SVR 22.
		step{"SVR revenue 220 dividend", -220, "#41 210 -> #43 232; 77"},
		step{"SVR done", 0, ""},
		// 19 a share: Dan 114, Ada 38, Ben 19, YN 19.
		step{"YN revenue 190 dividend", -190, "#31 128 -> #33 142; 846"},
		step{"YN cash -700", 700, "the G train: 146; the D trains rust"},
		step{"YN done", 0, ""},
		step{"LH trainless", 0, "it had only a D train"},
		step{"NGC cash -800", 800, "the first H train: 20; the LNER will form after this set (10.3)"},
		step{"NGC trainless", 0, "it has a train now"},
		step{"NGC done", 0, "#26 100 -> #24 90"},
	)
	g.check(table{
		round: "OR 7.1", bank: 11870, // 15000 - 2446 - 684
		cash: map[string]int{"ADA": 716, "BEN": 870, "CLEO": 46, "DAN": 814},
		corps: map[string]corp{
			"EUR": {cash: 27, price: 495, pres: "ADA", shares: "ADA 4, BEN 3, REDEEMED 1, EUR 2"},
			"SVR": {cash: 77, price: 232, pres: "DAN", shares: "DAN 6, BEN 2, CLEO 1, SVR 1"},
			"LH":  {cash: 414, price: 275, pres: "BEN", shares: "BEN 7, ADA 2, LH 1"},
			"YN":  {cash: 146, price: 142, pres: "DAN", shares: "DAN 6, ADA 2, BEN 1, YN 1"},
			"NGC": {cash: 20, price: 90, pres: "DAN", shares: "DAN 6, CLEO 1, NGC 3"},
		},
		certs: map[string]int{"ADA": 6, "BEN": 11, "CLEO": 2, "DAN": 12}, limit: 13,
		order: "EUR LH SVR YN NGC", priority: "CLEO",
	})

	// --- Operating Round 7.2: the LH refinances ---
	g.play(
		step{"next OR", 0, ""},
		// 100 a share: Ada 400, Ben 300, EUR 300.
		step{"EUR revenue 1000 dividend", -1000, "twice 495 is 990: #55 495 -> #59 655; 327"},
		step{"EUR done", 0, ""},
		step{"LH revenue 0 keep", 0, "#46 275 -> #44 245"},
		// Selling its only share for 245 would not pay for an H train (800), so the LH
		// must refinance. Ben has 70%: he returns 3 of 7 and pays 122 for the option
		// share: 4. Ada returns 1 of 2. The LH's own share is an option; it pays 122. The
		// bank pays 10 x 100, the par of the merger with the WNR.
		step{"LH refinance redeem BEN LH", 122 + 122 - 1000, "Ben 1048, LH 1292"},
		step{"LH cash -800", 800, "492"},
		step{"LH trainless", 0, "it has a train again"},
		step{"LH done", 0, ""},
		// 25 a share: Dan 150, Ben 50, Cleo 25, SVR 25.
		step{"SVR revenue 250 dividend", -250, "#43 232 -> #45 260; 102"},
		step{"SVR done", 0, ""},
		// 30 a share: Dan 180, Ada 60, Ben 30, YN 30.
		step{"YN revenue 300 dividend", -300, "twice 142 is 284: #33 142 -> #37 174; 176"},
		step{"YN done", 0, ""},
		// 26 a share: Dan 156, Cleo 26; the 3 shares in the IPO nothing.
		step{"NGC revenue 260 dividend", -182, "twice 90 is 180: #24 90 -> #28 110"},
		step{"NGC done", 0, ""},
	)
	g.check(table{
		round: "OR 7.2", bank: 10182, // 15000 - 3701 - 1117
		cash: map[string]int{"ADA": 1176, "BEN": 1128, "CLEO": 97, "DAN": 1300},
		corps: map[string]corp{
			"EUR": {cash: 327, price: 655, pres: "ADA", shares: "ADA 4, BEN 3, REDEEMED 1, EUR 2"},
			"SVR": {cash: 102, price: 260, pres: "DAN", shares: "DAN 6, BEN 2, CLEO 1, SVR 1"},
			"LH":  {cash: 492, price: 245, pres: "BEN", shares: "BEN 4, ADA 1, POOL 4, LH 1"},
			"YN":  {cash: 176, price: 174, pres: "DAN", shares: "DAN 6, ADA 2, BEN 1, YN 1"},
			"NGC": {cash: 20, price: 110, pres: "DAN", shares: "DAN 6, CLEO 1, NGC 3"},
		},
		certs: map[string]int{"ADA": 5, "BEN": 8, "CLEO": 2, "DAN": 12}, limit: 13,
		order: "EUR LH SVR YN NGC", priority: "CLEO",
	})

	// --- Operating Round 7.3 and the LNER ---
	g.play(
		step{"next OR", 0, ""},
		// 70 a share: Ada 280, Ben 210, EUR 210.
		step{"EUR revenue 700 dividend", -700, "#59 655 -> #61 750; 537"},
		step{"EUR done", 0, ""},
		// 24 a share: Dan 144, Ben 48, Cleo 24, SVR 24.
		step{"SVR revenue 240 dividend", -240, "less than 260: no move; 126"},
		step{"SVR done", 0, ""},
		// 38 a share: Ben 152, Ada 38, LH 38; the pool's 4 shares nothing.
		step{"LH revenue 380 dividend", -228, "#44 245 -> #46 275; 530"},
		step{"LH buys 1 LH from pool", 275, "255"},
		step{"LH done", 0, ""},
		// 32 a share: Dan 192, Ada 64, Ben 32, YN 32.
		step{"YN revenue 320 dividend", -320, "#37 174 -> #39 191; 208"},
		step{"YN done", 0, ""},
		step{"NGC revenue 280 keep", -280, "#28 110 -> #26 100; 300"},
		step{"NGC done", 0, ""},
		step{"lner", 0, "10.3 the 3 NGC shares go from the IPO to the pool"},
	)
	g.undoRedo()
	g.refuse("merge NGC + YN", "10.3 no more mergers")
	g.check(table{
		round: "OR 7.3", bank: 8689, // 15000 - 4885 - 1426
		cash: map[string]int{"ADA": 1558, "BEN": 1570, "CLEO": 121, "DAN": 1636},
		corps: map[string]corp{
			"EUR": {cash: 537, price: 750, pres: "ADA", shares: "ADA 4, BEN 3, REDEEMED 1, EUR 2"},
			"SVR": {cash: 126, price: 260, pres: "DAN", shares: "DAN 6, BEN 2, CLEO 1, SVR 1"},
			"LH":  {cash: 255, price: 275, pres: "BEN", shares: "BEN 4, ADA 1, POOL 3, REDEEMED 1, LH 1"},
			"YN":  {cash: 208, price: 191, pres: "DAN", shares: "DAN 6, ADA 2, BEN 1, YN 1"},
			"NGC": {cash: 300, price: 100, pres: "DAN", shares: "DAN 6, CLEO 1, POOL 3"},
		},
		// 6.5.2: Dan has the most shares: SVR 6, YN 6 and NGC 6.
		certs: map[string]int{"ADA": 5, "BEN": 8, "CLEO": 2, "DAN": 12}, limit: 18,
		order: "EUR SVR LH YN NGC", priority: "CLEO",
	})

	// --- Stock Round 8, the last one ---
	g.play(step{"next SR", 0, ""})
	g.refuse("ECR par 100 DAN unchartered", "10.3 no more companies may be started")
	g.play(
		step{"CLEO buys 1 NGC from POOL", 100, "10.3 now at the market price: 21"},
		step{"DAN buys 1 LH from POOL", 275, "1361"},
		step{"ADA sells 1 YN", -191, "10.3 sales no longer move the price; Ada 1749"},
		step{"ADA buys 1 EUR from EUR", 0, "750: Ada 999, EUR 1287"},
		step{"BEN buys 1 LH from POOL", 275, "1295"},
		step{"CLEO pass", 0, ""},
		step{"DAN buys 1 YN from POOL", 191, "1170"},
		step{"ADA buys 1 LH from POOL", 275, "724"},
		step{"BEN buys 1 EUR from EUR", 0, "750: Ben 545, EUR 2037"},
		step{"CLEO pass", 0, ""},
		step{"DAN buys 1 NGC from POOL", 100, "1070; 15 certificates, more than the old limit"},
		step{"ADA pass", 0, ""},
		step{"BEN pass", 0, ""},
		step{"CLEO pass", 0, ""},
		step{"DAN pass", 0, ""},
		step{"next OR", 0, ""},
	)

	// --- Operating Rounds 8.1 to 8.3: the final revenues, three times ---
	// A round pays: EUR 90 a share: Ada 450, Ben 360, EUR 90. LH 40: Ben 200, Ada 80,
	// Dan 40, LH 80. SVR 27: Dan 162, Ben 54, Cleo 27, SVR 27. YN 33: Dan 231, Ada 33,
	// Ben 33, YN 33. NGC 29: Dan 203, Cleo 58, the share in the pool nothing.
	final := func() {
		g.t.Helper()
		g.play(
			step{"EUR revenue 900 dividend", -900, ""},
			step{"EUR done", 0, ""},
			step{"LH revenue 400 dividend", -400, ""},
			step{"LH done", 0, ""},
			step{"SVR revenue 270 dividend", -270, ""},
			step{"SVR done", 0, ""},
			step{"YN revenue 330 dividend", -330, ""},
			step{"YN done", 0, ""},
			step{"NGC revenue 290 dividend", -261, ""},
			step{"NGC done", 0, ""},
		)
	}
	last := func(round string, bank int, cash, treasury, price map[string]int) {
		g.t.Helper()
		corps := map[string]corp{
			"EUR": {pres: "ADA", shares: "ADA 5, BEN 4, REDEEMED 1"},
			"LH":  {pres: "BEN", shares: "BEN 5, ADA 2, DAN 1, REDEEMED 1, LH 1"},
			"SVR": {pres: "DAN", shares: "DAN 6, BEN 2, CLEO 1, SVR 1"},
			"YN":  {pres: "DAN", shares: "DAN 7, ADA 1, BEN 1, YN 1"},
			"NGC": {pres: "DAN", shares: "DAN 7, CLEO 2, POOL 1"},
		}
		for name, c := range corps {
			c.cash, c.price = treasury[name], price[name]
			corps[name] = c
		}
		g.check(table{round: round, bank: bank, cash: cash, corps: corps,
			certs: map[string]int{"ADA": 6, "BEN": 10, "CLEO": 3, "DAN": 15}, limit: 18,
			order: "EUR LH SVR YN NGC", priority: "ADA"})
	}
	final()              // EUR #61 -> #63, LH #46 -> #48, SVR #45 -> #47, YN #39 -> #41, NGC (twice) #26 -> #30
	last("OR 8.1", 7553, // 15000 - 4291 - 3156
		map[string]int{"ADA": 1287, "BEN": 1192, "CLEO": 106, "DAN": 1706},
		map[string]int{"EUR": 2127, "LH": 335, "SVR": 153, "YN": 241, "NGC": 300},
		map[string]int{"EUR": 850, "LH": 310, "SVR": 292, "YN": 210, "NGC": 122})
	g.play(step{"next OR", 0, ""})
	final()              // EUR #65, LH #50, SVR stays, YN #43, NGC (twice) #34
	last("OR 8.2", 5392, // 15000 - 6222 - 3386
		map[string]int{"ADA": 1850, "BEN": 1839, "CLEO": 191, "DAN": 2342},
		map[string]int{"EUR": 2217, "LH": 415, "SVR": 180, "YN": 274, "NGC": 300},
		map[string]int{"EUR": 950, "LH": 350, "SVR": 292, "YN": 232, "NGC": 150})
	g.play(step{"next OR", 0, ""})
	final()              // EUR stays, LH #52, SVR stays, YN #45, NGC (once) #36
	last("OR 8.3", 3231, // 15000 - 8153 - 3616
		map[string]int{"ADA": 2413, "BEN": 2486, "CLEO": 276, "DAN": 2978},
		map[string]int{"EUR": 2307, "LH": 495, "SVR": 207, "YN": 307, "NGC": 300},
		map[string]int{"EUR": 950, "LH": 400, "SVR": 292, "YN": 260, "NGC": 166})

	// 10.3: after these operations the game is over. 10.4: cash and shares.
	g.play(step{"next SR", 0, "the game ends instead"})
	g.over(map[string]int{
		"ADA":  2413 + 5*950 + 2*400 + 260,         // 8223
		"BEN":  2486 + 4*950 + 5*400 + 2*292 + 260, // 9130
		"CLEO": 276 + 292 + 2*166,                  // 900
		"DAN":  2978 + 400 + 6*292 + 7*260 + 7*166, // 8112
	})
	g.finish()
}

// over checks that the game has ended by itself, with these scores.
func (g *fullGame) over(want map[string]int) {
	g.t.Helper()
	st := g.svc.GetState()
	if !st.GameOver {
		g.t.Fatalf("the game should be over")
	}
	for name, n := range want {
		if st.FinalScores[name] != n {
			g.t.Errorf("%s scores %d, want %d", name, st.FinalScores[name], n)
		}
	}
}

// TestFullGame1862RulebookExamples plays the short worked examples: share prices
// after a merger (7.5.3), the Hudson manoeuvre (7.8.6), a dividend (7.8.5), and
// share sales by a director (6.3, 6.4.2). The two merger examples of 5.2 are in
// rules_1862_audit_test.go.
func TestFullGame1862RulebookExamples(t *testing.T) {
	players := func(t *testing.T) *fullGame {
		g := newFullGame(t, "1862", 15000)
		g.play(
			step{"player ANNA 2000", -2000, ""},
			step{"player BEN 2000", -2000, ""},
			step{"player CARL 2000", -2000, ""},
		)
		return g
	}
	for _, tt := range []struct {
		name                      string
		a, b                      string // price of the FDR and the ESR
		aTrainless, bTrainless    bool
		price, par, option, optUp int
	}{
		{name: "68 and 100", a: "68", b: "100", price: 116, par: 100},
		{name: "54 and 62", a: "54", b: "62", price: 82, par: 82},
		{name: "78 and 116 without a train", a: "78", b: "116", bTrainless: true, price: 95, par: 90},
		{name: "78 and 116", a: "78", b: "116", price: 134, par: 100},
		{name: "116 and 68 without a train", a: "116", b: "68", bTrainless: true, price: 90, par: 90},
		{name: "116 and 68", a: "116", b: "68", price: 122, par: 100},
		{name: "110 and 90 both without a train", a: "110", b: "90", aTrainless: true, bTrainless: true, price: 71, par: 68},
	} {
		t.Run("7.5.3 "+tt.name, func(t *testing.T) {
			g := players(t)
			g.play(
				step{"FDR par 62 ANNA unchartered", 0, "186"},
				step{"ANNA buys 3 FDR from FDR", 0, "186"},
				step{"ESR par 62 ANNA unchartered", 0, "186"},
				step{"ANNA buys 3 ESR from ESR", 0, "186"},
				step{"FDR value " + tt.a, 0, ""},
				step{"ESR value " + tt.b, 0, ""},
			)
			// A company starts without a train.
			if !tt.aTrainless {
				g.play(step{"FDR trainless", 0, ""})
			}
			if !tt.bTrainless {
				g.play(step{"ESR trainless", 0, ""})
			}
			g.play(
				step{"next OR", 0, ""},
				// Anna returns 6 of 12 shares, the FDR's, and keeps 6 ESR. The treasury has 4 of
				// each and returns the FDR's.
				step{"merge FDR + ESR", 0, ""},
			)
			g.price("ESR", tt.price)
			c := g.svc.GetState().Companies["ESR"]
			if c.Par != tt.par {
				t.Errorf("the par price is %d, want %d (7.5.4)", c.Par, tt.par)
			}
			if c.Cash != 744 {
				t.Errorf("the ESR has %d, want both treasuries, 744 (7.5.6)", c.Cash)
			}
			if got := g.holders("ESR"); got["ANNA"] != 6 || got["ESR"] != 4 {
				t.Errorf("the shareholders are %v, want Anna 6 and the ESR 4", got)
			}
			g.finish()
		})
	}
	t.Run("7.8.6 Hudson and 7.8.5 dividend", func(t *testing.T) {
		g := players(t)
		g.play(
			step{"LE par 82 ANNA unchartered", 0, "246"},
			step{"ANNA buys 2 LE from LE", 0, "164: Anna 1590"},
			step{"BEN buys 2 LE from LE", 0, "164: Ben 1836"},
			step{"CARL buys 1 LE from LE", 0, "82: Carl 1918, LE 656"},
			step{"next OR", 0, ""},
			step{"LE trainless", 0, "it has a train now"},
			// 60 earned, 30 from the treasury, 9 a share: Anna 45, Ben 18, Carl 9, LE 18.
			step{"LE hudson 60", -90 + 30, "#22 82 -> #24 90; 644"},
			step{"next SR", 0, ""},
			step{"CARL sells 1 LE", -90, "#24 90 -> #23 86; Carl 2017"},
			step{"next OR", 0, ""},
			// The L&E's 19 a share: 95, 38, 38 to the LE, nothing for the pool.
			step{"LE revenue 190 dividend", -(95 + 38 + 38), "twice 86 is 172: #23 86 -> #27 105"},
		)
		g.check(table{
			round: "OR 2.1", bank: 8679, // 15000 - 5639 - 682
			cash:  map[string]int{"ANNA": 1590 + 45 + 95, "BEN": 1836 + 18 + 38, "CARL": 1918 + 9 + 90 + 0},
			corps: map[string]corp{"LE": {cash: 682, price: 105, pres: "ANNA", shares: "ANNA 5, BEN 2, POOL 1, LE 2"}},
			certs: map[string]int{"ANNA": 3, "BEN": 2, "CARL": 0}, limit: 18, order: "LE", priority: "ANNA",
		})
		g.finish()
	})
	t.Run("6.3 and 6.4.2 share sales", func(t *testing.T) {
		g := players(t)
		g.play(
			step{"NB par 74 ANNA unchartered", 0, ""},
			step{"ANNA buys 1 NB from NB", 0, "4 shares"},
			step{"BEN buys 1 NB from NB", 0, "the NB floats"},
			step{"next OR", 0, ""},
			step{"NB trainless", 0, "it has a train now"},
			step{"next SR", 0, ""},
		)
		g.refuse("ANNA sells 2 NB", "6.3 one ordinary certificate is not enough to keep two shares")
		g.play(
			step{"BEN buys 2 NB from NB", 0, "148"},
			step{"ANNA buys 1 NB from NB", 0, "50%"},
			step{"next OR", 0, ""},
			step{"next SR", 0, ""},
			step{"ANNA sells 3 NB", -3 * 74, "74 -> 71 -> 68 -> 65"},
		)
		g.price("NB", 65)
		if got := g.svc.GetState().Companies["NB"].President; got != "BEN" {
			t.Errorf("the director is %q, want BEN", got)
		}
		g.undoRedo()
		g.finish()
	})
}

// TestFullGame1862TrainEmergency plays a company that sells its own shares to
// buy a train (7.11.1), loses its director and falls to the bottom of the
// market (7.12), after which it starts again.
func TestFullGame1862TrainEmergency(t *testing.T) {
	g := newFullGame(t, "1862", 15000)
	g.play(
		step{"player ANNA 800", -800, "3 players start with 800"},
		step{"player BEN 800", -800, ""},
		step{"player CARL 800", -800, ""},
		step{"ESR par 100 ANNA unchartered", 0, "Anna 500, ESR 300"},
		step{"BEN buys 1 ESR from ESR", 0, "Ben 700, ESR 400"},
		step{"CARL pass", 0, ""},
		step{"ANNA buys 1 ESR from ESR", 0, "Anna 400; it floats: 500"},
		step{"ESR tokens 7", 280, "220"},
		step{"BEN pass", 0, ""},
		step{"CARL pass", 0, ""},
		step{"ANNA buys 1 ESR from ESR", 0, "Anna 300, ESR 320"},
		step{"next OR", 0, ""},
		step{"ESR cash -200", 200, "two A trains: 120"},
		step{"ESR trainless", 0, "it has a train now"},
		step{"ESR done", 0, "#26 100 -> #24 90"},
		step{"next SR", 0, ""},
		step{"next OR", 0, ""},
		step{"ESR trainless", 0, "phase C: the A trains rust"},
		step{"ESR revenue 0 keep", 0, "#24 90 -> #22 82"},
		// A C train costs 280, the ESR has 120. Two shares at the full price of 82, not
		// half, are the least that is enough.
		step{"ESR sells 2 ESR", -164, "284; #22 82 -> #20 74"},
		step{"ESR cash -280", 280, "4"},
		step{"ESR trainless", 0, "it has a train"},
		step{"ESR done", 0, ""},
	)
	g.undoRedo()
	g.check(table{
		round: "OR 2.1", bank: 13196, // 15000 - 1800 - 4
		cash:  map[string]int{"ANNA": 300, "BEN": 700, "CARL": 800},
		corps: map[string]corp{"ESR": {cash: 4, price: 74, pres: "ANNA", shares: "ANNA 5, BEN 1, POOL 2, ESR 2"}},
		certs: map[string]int{"ANNA": 3, "BEN": 1, "CARL": 0}, limit: 18, order: "ESR", priority: "BEN",
	})
	g.saveAndLoad()
	g.play(
		step{"next SR", 0, ""},
		step{"BEN sells 1 ESR", -74, "774; 71"},
		step{"CARL pass", 0, ""},
		step{"ANNA sells 5 ESR", -5 * 71, "655; #19 71 -> #14 58; receivership"},
		step{"next OR", 0, ""},
		step{"ESR revenue 40 keep", -40, "44; #14 58 -> #12 54"},
		step{"ESR done", 0, ""},
		step{"ESR value 14", 0, "a few lean years later: #2"},
		step{"next OR", 0, ""},
		// 7.12: the bottom of the market. Compensation would be 0; the 84 go to the bank.
		step{"ESR revenue 40 keep", -40 + 84, "#2 14 -> #0: bankrupt"},
	)
	g.undoRedo()
	if c := g.svc.GetState().Companies["ESR"]; !returned1862(g.svc.GetState(), c) || len(g.holders("ESR")) != 0 {
		t.Errorf("the ESR should be back in the IPO, empty")
	}
	g.play(
		step{"next SR", 0, ""},
		step{"ESR par 62 CARL unchartered", 0, "7.12 available again: Carl 614"},
	)
	g.scores(map[string]int{"ANNA": 655, "BEN": 774, "CARL": 614 + 3*31}) // no train: half of 62 (6.4.1)
	g.finish()
}

// TestFullGame1862EndOfMarket: 10.1 a company at the top of the market ends the
// game after the current operating round; companies still to operate do so.
func TestFullGame1862EndOfMarket(t *testing.T) {
	g := newFullGame(t, "1862", 15000)
	g.play(
		step{"player ANNA 800", -800, ""},
		step{"player BEN 800", -800, ""},
		step{"player CARL 800", -800, ""},
		step{"ESR par 200 ANNA unchartered", 0, "Anna 200, ESR 600"},
		step{"BEN buys 1 ESR from ESR", 0, "Ben 600, ESR 800"},
		step{"WNR par 54 CARL unchartered", 0, "Carl 638, WNR 162"},
		step{"ANNA buys 1 ESR from ESR", 0, "Anna 0, ESR 1000"},
		step{"ESR tokens 2", 80, "920"},
		step{"BEN pass", 0, ""},
		step{"CARL buys 1 WNR from WNR", 0, "Carl 584, WNR 216"},
		step{"ANNA pass", 0, ""},
		step{"BEN pass", 0, ""},
		step{"CARL buys 1 WNR from WNR", 0, "Carl 530, WNR 270"},
		step{"WNR tokens 2", 80, "190"},
		step{"ESR value 900", 0, "#64, late in the game"},
		step{"next OR", 0, ""},
		step{"ESR trainless", 0, "it has a train now"},
		step{"WNR trainless", 0, "it has a train now"},
		// 90 a share: Anna 360, Ben 90, ESR 450.
		step{"ESR revenue 900 dividend", -900, "#64 900 -> #66 1000"},
		step{"ESR done", 0, ""},
	)
	g.saveAndLoad()
	if g.svc.GetState().GameOver {
		t.Fatalf("the operating round is not finished")
	}
	g.play(
		// 6 a share: Carl 30, WNR 30.
		step{"WNR revenue 60 dividend", -60, "#12 54 -> #14 58"},
		step{"WNR done", 0, ""},
		step{"next OR", 0, "the game ends instead"},
	)
	g.over(map[string]int{"ANNA": 360 + 4*1000, "BEN": 690 + 1000, "CARL": 560 + 5*58})
	g.refuse("ESR revenue 100 keep", "the game is over")
	g.finish()
}

// TestFullGame1862BankBroken: 10.2 the current set of operating rounds is
// finished, with IOUs for what the bank cannot pay. The table ends the game.
func TestFullGame1862BankBroken(t *testing.T) {
	g := newFullGame(t, "1862", 15000)
	g.play(
		step{"player ANNA 800", -800, ""},
		step{"player BEN 800", -800, ""},
		step{"player CARL 800", -800, ""},
		step{"ESR par 100 ANNA unchartered", 0, "Anna 500"},
		step{"ANNA buys 2 ESR from ESR", 0, "Anna 300, ESR 500"},
		step{"ESR tokens 2", 80, "420"},
		step{"next OR", 0, "the bank holds 15000 - 1900 - 420 = 12680"},
		step{"ESR trainless", 0, "it has a train now"},
		step{"ESR revenue 12000 dividend", -12000, "four times, the most: #26 100 -> #34 150; 1200 a share"},
		step{"ESR done", 0, ""},
		step{"next OR", 0, ""},
		step{"ESR revenue 1000 dividend", -1000, "320 short; #34 150 -> #42 220"},
		step{"ESR done", 0, ""},
	)
	g.saveAndLoad()
	g.check(table{
		round: "OR 1.2", bank: -320,
		cash:  map[string]int{"ANNA": 6800, "BEN": 800, "CARL": 800},
		corps: map[string]corp{"ESR": {cash: 6920, price: 220, pres: "ANNA", shares: "ANNA 5, ESR 5"}},
		certs: map[string]int{"ANNA": 3}, limit: 18, order: "ESR", priority: "BEN",
	})
	g.scores(map[string]int{"ANNA": 6800 + 5*220, "BEN": 800, "CARL": 800})
	g.finish()
}

// TestRule_1862SurvivorOperatesNext: 7.5 (1862-web.txt:384) "If the other
// company has not operated, then the company which results from the merger will
// continue the operating turn directly after the merger is complete, in lieu of
// the remaining portion of the operating turn of the original company."
//
// When the operating company is the one that disappears, the survivor continues
// the turn; after its turn the queue goes on with the companies that have not
// operated, and the survivor does not operate twice.
func TestRule_1862SurvivorOperatesNext(t *testing.T) {
	g := newFullGame(t, "1862", 15000)
	g.play(
		step{"player ANNA 2000", -2000, ""},
		step{"player BEN 2000", -2000, ""},
		step{"ECR par 100 ANNA unchartered", 0, ""},
		step{"ANNA buys 3 ECR from ECR", 0, ""},
		step{"WNR par 90 BEN unchartered", 0, ""},
		step{"BEN buys 2 WNR from WNR", 0, ""},
		step{"ESR par 82 ANNA unchartered", 0, ""},
		step{"ANNA buys 3 ESR from ESR", 0, ""},
		step{"next OR", 0, "order: ECR 100, WNR 90, ESR 82"},
		step{"merge ECR + ESR", 0, "in the ECR's turn; 82 + 50 = 132, down to 128"},
	)
	if got := g.svc.GetState().ActiveCompany; got != "ESR" {
		t.Errorf("%s is to operate, want the ESR, which continues the ECR's turn", got)
	}
	g.play(step{"ESR done", 0, "the survivor's turn ends"})
	if got := g.svc.GetState().ActiveCompany; got != "WNR" {
		t.Errorf("%s is to operate, want the WNR, the next company that has not operated", got)
	}
	g.finish()
}

// TestRule_1862BuyRedeemedShare: 6.5.1 (1862-web.txt:331) "Shares may be
// bought from the IPO, the Bank Pool, or a company." and (332) "Otherwise the
// price paid is the current market price ..., and the money is paid to the bank
// (for shares in the Bank Pool), or to the company (for shares on a company
// charter)." 7.13 (538): "Share certificates redeemed by the company are placed
// on the company charter".
//
// Redeemed shares (REDEEMED), including those a chartered company keeps after
// a merger or refinancing, can be bought from the company charter at the market
// price; the money goes to the company.
func TestRule_1862BuyRedeemedShare(t *testing.T) {
	for _, kind := range []string{"", " unchartered"} {
		t.Run("ECR"+kind, func(t *testing.T) {
			g := newFullGame(t, "1862", 15000)
			g.play(
				step{"player ANNA 2000", -2000, ""},
				step{"player BEN 2000", -2000, ""},
				step{"player CARL 2000", -2000, ""},
			)
			for _, cmd := range []string{"ECR par 90 ANNA" + kind, "ANNA buys 3 ECR from ECR",
				"BEN buys 4 ECR from ECR", "next OR", "next SR", "BEN sells 1 ECR", "next OR",
				"ECR buys 1 ECR from pool", "next SR"} {
				if res := g.run(g.svc, cmd); !res.Success {
					t.Fatalf("%q was refused: %s", cmd, res.Message)
				}
			}
			before := g.svc.GetState().Companies["ECR"].Cash
			// 90 -> 86 after Ben's sale; the ECR holds no other share.
			if res := g.run(g.svc, "CARL buys 1 ECR from ECR"); !res.Success {
				t.Fatalf("Carl cannot buy the share on the ECR's charter: %s", res.Message)
			}
			if got := g.svc.GetState().Companies["ECR"].Cash - before; got != 86 {
				t.Errorf("the ECR gets %d, want the market price of 86", got)
			}
		})
	}
}

// TestRule_1862RefinanceShareOrder: refinance1862 hands out the new shares in
// sorted owner order, like merge1862, so the same command always lists the
// shareholders in the same order.
func TestRule_1862RefinanceShareOrder(t *testing.T) {
	g := newFullGame(t, "1862", 15000)
	g.play(
		step{"player ANNA 2000", -2000, ""},
		step{"player BEN 2000", -2000, ""},
		step{"ESR par 100 ANNA unchartered", 0, ""},
		step{"ANNA buys 3 ESR from ESR", 0, ""},
		step{"BEN buys 2 ESR from ESR", 0, ""},
	)
	list := func() string {
		var out []string
		for _, s := range g.svc.GetState().Shares {
			out = append(out, s.Owner)
		}
		return strings.Join(out, " ")
	}
	first := ""
	for i := 0; i < 50; i++ {
		if res := g.run(g.svc, "ESR refinance"); !res.Success {
			t.Fatalf("refinance was refused: %s", res.Message)
		}
		if i == 0 {
			first = list()
		} else if got := list(); got != first {
			t.Fatalf("the same command lists %q and then %q", first, got)
		}
		if res := g.run(g.svc, "undo"); !res.Success {
			t.Fatalf("undo was refused: %s", res.Message)
		}
	}
}
