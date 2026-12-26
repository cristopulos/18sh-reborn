package application_test

import (
	"strings"
	"testing"

	"18sh-backend/internal/domain/game"
)

// Full games of 1849: The Game of Sicilian Railways.
//
// Section numbers refer to the current rules (version 6, 1849-web.txt). Market
// boxes are written R<row>c<column>, both counted from 0 at the top left. A sale
// moves the token one row down per share, a dividend of at least the share price
// one column right, a smaller one nowhere, no dividend one column left. After a
// stock round a company held entirely by players moves one row up and one with
// any share in the market one row down.
//
//	      c0  c1  c2  c3  c4  c5  c6  c7  c8  c9 c10 c11 c12 c13 c14 c15
//	R0    72  83  95 107 120 133 147 164 182 202 224 248 276|306 340 377e
//	R1    63  72  82  93 104 116 128 142 158 175 195 216p240|266 295 328
//	R2    57  66  75  84  95 105 117 129 144p159 177 196 218|242 269 298
//	R3    54  62  71  80  90 100p111 123 137 152 169 187 208 230
//	R4    52  59  68p 77  86  95 106 117 130 145 160 178 198
//	R5    47  54  62  70  78  87  96 107 118 131 146 162
//	R6    41  47  54  61  68  75  84  93 103 114 127
//	R7    34  39  45  50  57  63  70  77  86  95
//	R8    27  31  36  40  45  50  56
//	R9     0  24  27  31
//
// p = par box, | = the blue zone to its right opens in phase 16, e = end.
//
// Trains, track and the phase are entered by hand, as the README describes.

// lastCert checks who holds a company's 20% "last certificate" (9.6).
func (g *fullGame) lastCert(company, want string) {
	g.t.Helper()
	if got := g.svc.GetState().Companies[company].LastCert; got != want {
		g.t.Errorf("the last certificate of %s is with %q, want %q", company, got, want)
	}
}

// price checks one share price.
func (g *fullGame) price(company string, want int) {
	g.t.Helper()
	if got := g.svc.GetState().Companies[company].Value; got != want {
		g.t.Errorf("%s stands at %d, want %d", company, got, want)
	}
}

// TestFullGame1849 plays a four-player game without options: the auction example
// of section 8, a start through the Reale Società d'Affari, five stock rounds and
// eight operating rounds in phases 4H to 10H. It covers private companies sold to
// corporations, issued and redeemed shares, "last certificates", a president
// ousted by a purchase and one by a sale, and a train bought with the
// president's money.
func TestFullGame1849(t *testing.T) {
	g := newFullGame(t, "1849", 7760)

	// --- Initial stock round: the example of section 8 ---
	// Bruno outbids Anna for the SMS (120), Carla has the only bid on the CNM (80).
	// Bruno then buys the RSA for its face value of 150.
	g.play(
		step{"player ANNA 375", -375, "4 players start with 375; seating Anna, Bruno, Carla, Dario"},
		step{"player BRUNO 375", -375, ""},
		step{"player CARLA 375", -375, ""},
		step{"player DARIO 375", -375, ""},
		step{"corporder ATA AFG CTL SFA IFT RCS", 0, "2.2 the order in which corporations start"},
		step{"DARIO buy SCE 20", 20, "355, pays 5"},
		step{"ANNA buy SIGI 45", 45, "330, pays 10"},
		step{"CARLA buy CNM 80", 80, "295, pays 15"},
		step{"BRUNO buy SMS 120", 120, "255, pays 20"},
		step{"BRUNO buy RSA 150", 150, "105, pays 25"},
	)
	g.refuse("AFG par 100 BRUNO", "8.1 the RSA brings the first corporation in the order, the ATA")
	g.refuse("ATA par 100 CARLA", "8.1 the ATA belongs to the owner of the RSA")
	g.refuse("ATA par 144 BRUNO", "9.4 144 is available from phase 6")
	g.play(
		step{"ATA par 100 BRUNO", -200 + 30, "8.1 the bank pays 2 x 100; token fee 30: treasury 170"},

		// --- Stock Round 1: the priority deal is with Carla, left of Bruno ---
		// 9.4: with the president's certificate one or two more certificates.
		step{"AFG par 68 CARLA", 40, "2 x 68, fee 40; R4c2"},
		step{"CARLA buys 1 AFG from AFG", 0, ""},
		step{"CARLA buys 1 AFG from AFG", 0, "295 - 4 x 68 = 23; AFG 4 x 68 - 40 = 232"},
	)
	g.refuse("SFA par 100 DARIO", "9.4 the CTL is next in the order")
	g.play(
		step{"CTL par 68 DARIO", 40, "R4c2, under the AFG"},
		step{"DARIO buys 1 CTL from CTL", 0, ""},
		step{"DARIO buys 1 CTL from CTL", 0, "355 - 272 = 83; CTL 232"},
		step{"SFA par 100 ANNA", 40, "R3c5, under the ATA"},
		step{"ANNA buys 1 SFA from SFA", 0, "330 - 300 = 30; SFA 260"},
		step{"BRUNO buys 1 ATA from ATA", 0, "105 - 100 = 5; ATA 270"},
		step{"CARLA pass", 0, ""},
		step{"DARIO buys 1 AFG from AFG", 0, "83 - 68 = 15; AFG 300"},
	)
	g.refuse("DARIO sells 1 AFG", "9.2 the AFG has not operated")
	g.play(
		step{"ANNA pass", 0, ""},
		step{"BRUNO pass", 0, ""},
		step{"CARLA pass", 0, ""},
		step{"DARIO pass", 0, ""},
		step{"next OR", -75, "income Anna 10, Bruno 20+25, Carla 15, Dario 5"},
	)
	g.check(table{
		round: "OR 1.1", bank: 6550, // 7760 - 148 - 1062
		cash: map[string]int{"ANNA": 40, "BRUNO": 50, "CARLA": 38, "DARIO": 20},
		corps: map[string]corp{
			"ATA": {cash: 270, price: 100, pres: "BRUNO", shares: "BRUNO 3, ATA 7"},
			"AFG": {cash: 300, price: 68, pres: "CARLA", shares: "CARLA 4, DARIO 1, AFG 5"},
			"CTL": {cash: 232, price: 68, pres: "DARIO", shares: "DARIO 4, CTL 6"},
			"SFA": {cash: 260, price: 100, pres: "ANNA", shares: "ANNA 3, SFA 7"},
		},
		// Private companies count (9.1): Anna SIGI + 2, Bruno SMS, RSA + 2,
		// Carla CNM + 3, Dario SCE + 3 CTL + 1 AFG.
		certs: map[string]int{"ANNA": 3, "BRUNO": 4, "CARLA": 4, "DARIO": 5}, limit: 11,
		order: "ATA SFA AFG CTL", priority: "ANNA", // Dario was the last to buy
	})

	// --- Operating Round 1.1 ---
	g.play(
		step{"ATA cash -40", 40, "track on a rough hex"},
		step{"ATA revenue 0 keep", 0, "R3c5 100 -> R3c4 90"},
		step{"ATA cash -200", 200, "two 4H trains: 270-40-200 = 30"},
		step{"close RSA", 0, "8.1 closes when the ATA buys its first train"},
	)
	g.refuse("ATA issue 1", "10.8 not during its first operating round")
	g.play(
		step{"ATA done", 0, ""},
		step{"SFA cash -100", 100, "the third 4H: 160"},
		step{"SFA done", 0, "10.5 no revenue: R3c4 90, under the ATA"},
		step{"AFG cash -100", 100, "the last 4H: 200"},
		step{"AFG done", 0, "R4c2 68 -> R4c1 59"},
	)
	g.refuse("CTL buy SCE 30", "7.1 corporations buy private companies from phase 6")
	g.play(
		step{"CTL revenue 0 keep", 0, "59, under the AFG"},
		step{"CTL cash -200", 200, "the first 6H: 32"},
		step{"phase 6H", 0, ""},
	)
	g.refuse("CTL buy SCE 41", "7.1 at most twice the face value of 20")
	g.play(
		step{"CTL buy SCE 30", 0, "CTL 2, Dario 50"},
		step{"CTL done", 0, ""},
	)
	g.undoRedo()
	g.check(table{
		round: "OR 1.1", bank: 7190, // 7760 - 178 - 392
		cash: map[string]int{"ANNA": 40, "BRUNO": 50, "CARLA": 38, "DARIO": 50},
		corps: map[string]corp{
			"ATA": {cash: 30, price: 90, pres: "BRUNO", shares: "BRUNO 3, ATA 7"},
			"AFG": {cash: 200, price: 59, pres: "CARLA", shares: "CARLA 4, DARIO 1, AFG 5"},
			"CTL": {cash: 2, price: 59, pres: "DARIO", shares: "DARIO 4, CTL 6"},
			"SFA": {cash: 160, price: 90, pres: "ANNA", shares: "ANNA 3, SFA 7"},
		},
		// The RSA is closed and the SCE belongs to the CTL.
		certs: map[string]int{"ANNA": 3, "BRUNO": 3, "CARLA": 4, "DARIO": 4}, limit: 11,
		order: "ATA SFA AFG CTL", priority: "ANNA",
	})

	// --- Stock Round 2: a president ousted by a purchase ---
	g.play(
		step{"next SR", 0, ""},
		step{"ANNA sells 1 SFA", -90, "R3c4 90 -> R4c4 86; Anna 130"},
	)
	g.refuse("ANNA buys 1 SFA", "9.3 sold in this stock round")
	g.play(
		step{"ANNA buys 1 CTL from CTL", 0, "59: Anna 71, CTL 61"},
		step{"BRUNO pass", 0, ""},
		step{"CARLA sells 2 AFG", -118, "2 x 59, R4c1 -> R6c1 47; Carla 156"},
		step{"CARLA buys 1 SFA from SFA", 0, "86: Carla 70, SFA 246"},
		step{"DARIO buys 1 AFG from POOL", 47, "Dario 3; 2 shares like Carla: no change of president (9.5)"},
		step{"ANNA buys 1 CTL from CTL", 0, "59: Anna 12, CTL 120"},
		step{"BRUNO pass", 0, ""},
		step{"CARLA pass", 0, ""},
		step{"DARIO sells 1 CTL", -59, "R4c1 59 -> R5c1 54; Dario 62"},
		step{"DARIO buys 1 AFG from POOL", 47, "3 against 2: Dario becomes president; Dario 15"},
		step{"ANNA pass", 0, ""},
		step{"BRUNO pass", 0, ""},
		step{"CARLA pass", 0, ""},
		step{"DARIO pass", 0, ""},
		// 9.7: SFA and CTL have a share in the market: R4c4 86 -> R5c4 78 and
		// R5c1 54 -> R6c1 47, under the AFG.
		step{"next OR", -50, "Anna 10, Bruno 20, Carla 15, CTL 5"},
	)
	g.check(table{
		round: "OR 2.1", bank: 6967, // 7760 - 192 - 601
		cash: map[string]int{"ANNA": 22, "BRUNO": 70, "CARLA": 85, "DARIO": 15},
		corps: map[string]corp{
			"ATA": {cash: 30, price: 90, pres: "BRUNO", shares: "BRUNO 3, ATA 7"},
			"AFG": {cash: 200, price: 47, pres: "DARIO", shares: "DARIO 3, CARLA 2, AFG 5"},
			"CTL": {cash: 125, price: 47, pres: "DARIO", shares: "DARIO 3, ANNA 2, POOL 1, CTL 4"},
			"SFA": {cash: 246, price: 78, pres: "ANNA", shares: "ANNA 2, CARLA 1, POOL 1, SFA 6"},
		},
		certs: map[string]int{"ANNA": 4, "BRUNO": 3, "CARLA": 4, "DARIO": 4}, limit: 11,
		order: "ATA SFA AFG CTL", priority: "ANNA",
	})

	// --- Operating Round 2.1: issuing and redeeming (10.8) ---
	g.play(
		// 10 a share: Bruno 30, the ATA's own 7 shares 70. 100 is over 90.
		step{"ATA revenue 100 dividend", -100, "R3c4 90 -> R3c5 100; treasury 100"},
		step{"ATA buy CNM 100", 0, "ATA 0, Carla 185"},
		step{"ATA issue 2", -200, "2 x 100, then R3c5 -> R5c5 87"},
	)
	g.refuse("ATA redeem 1", "10.8 not if the corporation sold stock in this turn")
	g.play(
		step{"ATA done", 0, ""},
		// 6 a share: Anna 12, Carla 6, SFA 36, the market's 6 stay in the bank.
		step{"SFA revenue 60 dividend", -54, "10.5.3 less than 78: no move; treasury 282"},
		step{"SFA cash -200", 200, "a 6H: 82"},
		step{"SFA redeem 1", 78, "at 78, the price does not move: 4"},
		step{"SFA done", 0, ""},
		step{"AFG revenue 40 keep", -40, "R6c1 47 -> R6c0 41; 240"},
		step{"AFG cash -200", 200, "a 6H: 40"},
		step{"AFG issue 1", -41, "at 41, then R7c0 34: 81"},
		step{"AFG done", 0, ""},
		// 5 a share: Dario 15, Anna 10, CTL 20, the market's 5 stay in the bank.
		step{"CTL revenue 50 dividend", -45, "at least 47: R6c1 -> R6c2 54; 145"},
		step{"CTL done", 0, ""},
	)
	g.check(table{
		round: "OR 2.1", bank: 6965, // 7760 - 365 - 430
		cash: map[string]int{"ANNA": 44, "BRUNO": 100, "CARLA": 191, "DARIO": 30},
		corps: map[string]corp{
			"ATA": {cash: 200, price: 87, pres: "BRUNO", shares: "BRUNO 3, POOL 2, ATA 5"},
			"AFG": {cash: 81, price: 34, pres: "DARIO", shares: "DARIO 3, CARLA 2, POOL 1, AFG 4"},
			"CTL": {cash: 145, price: 54, pres: "DARIO", shares: "DARIO 3, ANNA 2, POOL 1, CTL 4"},
			"SFA": {cash: 4, price: 78, pres: "ANNA", shares: "ANNA 2, CARLA 1, SFA 7"},
		},
		certs: map[string]int{"ANNA": 4, "BRUNO": 3, "CARLA": 3, "DARIO": 4}, limit: 11,
		order: "ATA SFA AFG CTL", priority: "ANNA",
	})

	// --- Operating Round 2.2 (two per set since phase 6) ---
	g.play(
		step{"next OR", -50, "Anna 10, Bruno 20, ATA 15 (CNM), CTL 5 (SCE)"},
		// 9 a share: Bruno 27, ATA 45, the market's 18 stay in the bank.
		step{"ATA revenue 90 dividend", -72, "R5c5 87 -> R5c6 96; 215+45 = 260"},
		step{"ATA cash -200", 200, "the last 6H: 60"},
		step{"ATA done", 0, ""},
		// 8 a share: Anna 16, Carla 8, SFA 56.
		step{"SFA revenue 80 dividend", -80, "R5c4 78 -> R5c5 87; 60"},
		step{"SFA done", 0, ""},
		step{"CTL revenue 50 keep", -50, "R6c2 54 -> R6c1 47; 200"},
		step{"CTL done", 0, ""},
		// 6 a share: Dario 18, Carla 12, AFG 24.
		step{"AFG revenue 60 dividend", -54, "R7c0 34 -> R7c1 39; 105"},
		step{"AFG done", 0, ""},
	)
	g.check(table{
		round: "OR 2.2", bank: 6859, // 7760 - 476 - 425
		cash: map[string]int{"ANNA": 70, "BRUNO": 147, "CARLA": 211, "DARIO": 48},
		corps: map[string]corp{
			"ATA": {cash: 60, price: 96, pres: "BRUNO", shares: "BRUNO 3, POOL 2, ATA 5"},
			"AFG": {cash: 105, price: 39, pres: "DARIO", shares: "DARIO 3, CARLA 2, POOL 1, AFG 4"},
			"CTL": {cash: 200, price: 47, pres: "DARIO", shares: "DARIO 3, ANNA 2, POOL 1, CTL 4"},
			"SFA": {cash: 60, price: 87, pres: "ANNA", shares: "ANNA 2, CARLA 1, SFA 7"},
		},
		certs: map[string]int{"ANNA": 4, "BRUNO": 3, "CARLA": 3, "DARIO": 4}, limit: 11,
		order: "ATA SFA CTL AFG", priority: "ANNA",
	})

	// --- Stock Round 3: the last certificate, a president ousted by a sale ---
	g.play(
		step{"next SR", 0, ""},
		step{"ANNA buys 1 CTL from POOL", 47, "Anna 23, 3 shares like Dario"},
		step{"BRUNO buys 1 AFG from AFG", 0, "39: Bruno 108, AFG 144"},
		step{"CARLA buys 1 AFG from AFG", 0, "39: Carla 172, AFG 183; only the last certificate is left there"},
		step{"DARIO buys 1 AFG from POOL", 39, "Dario 9, 4 shares"},
		step{"ANNA pass", 0, ""},
	)
	g.lastCert("AFG", "AFG")
	g.refuse("BRUNO buys 1 AFG from AFG", "9.6 the last certificate cannot be split")
	g.play(
		step{"BRUNO buys 2 AFG from AFG", 0, "9.3 the last certificate, 2 x 39: Bruno 30, AFG 261"},
		step{"CARLA sells 1 SFA", -87, "R5c5 87 -> R6c5 75; Carla 259"},
		step{"CARLA buys 1 ATA from ATA", 0, "96: Carla 163, ATA 156"},
	)
	g.lastCert("AFG", "BRUNO")
	g.play(
		// 9.5: Dario (4) sells 2. Bruno (last certificate + 1) and Carla (3 singles)
		// both hold more now; Bruno is first to Dario's left. Bruno has only one
		// single share, so Dario gets the last certificate for the president's.
		step{"DARIO sells 2 AFG", -78, "R7c1 39 -> R9c1 24; Dario 87"},
	)
	g.lastCert("AFG", "DARIO")
	g.refuse("DARIO sells 1 AFG", "9.6 the last certificate may not be split by selling 10%")
	g.play(
		step{"DARIO buys 1 CTL from CTL", 0, "47: Dario 40, CTL 247"},
		step{"ANNA pass", 0, ""},
		step{"BRUNO pass", 0, ""},
		step{"CARLA buys 1 ATA from ATA", 0, "96: Carla 67, ATA 252"},
		step{"DARIO pass", 0, ""},
		step{"ANNA pass", 0, ""},
		step{"BRUNO pass", 0, ""},
		step{"CARLA pass", 0, ""},
		// 9.7: ATA R5c6 96 -> R6c6 84, SFA R6c5 75 -> R7c5 63; the AFG is at the bottom
		// of its column and stays; the CTL has treasury shares and none in the market.
		step{"next OR", -50, "Anna 10, Bruno 20, ATA 15, CTL 5"},
	)
	g.check(table{
		round: "OR 3.1", bank: 6730, // 7760 - 190 - 840
		cash: map[string]int{"ANNA": 33, "BRUNO": 50, "CARLA": 67, "DARIO": 40},
		corps: map[string]corp{
			"ATA": {cash: 267, price: 84, pres: "BRUNO", shares: "BRUNO 3, CARLA 2, POOL 2, ATA 3"},
			"AFG": {cash: 261, price: 24, pres: "BRUNO", shares: "BRUNO 3, CARLA 3, DARIO 2, POOL 2"},
			"CTL": {cash: 252, price: 47, pres: "DARIO", shares: "DARIO 4, ANNA 3, CTL 3"},
			"SFA": {cash: 60, price: 63, pres: "ANNA", shares: "ANNA 2, POOL 1, SFA 7"},
		},
		// Anna SIGI, SFA 1, CTL 3; Bruno SMS, ATA 2, AFG 2; Carla ATA 2, AFG 3; Dario
		// CTL 3 and the AFG's last certificate, one certificate for 20%.
		certs: map[string]int{"ANNA": 5, "BRUNO": 5, "CARLA": 5, "DARIO": 4}, limit: 11,
		order: "ATA SFA CTL AFG", priority: "DARIO",
	})

	g.saveAndLoad()

	// --- Operating Round 3.1 ---
	g.play(
		// 12 a share: Bruno 36, Carla 24, ATA 36, the market's 24 stay in the bank.
		step{"ATA revenue 120 dividend", -96, "R6c6 84 -> R6c7 93; 303"},
		step{"ATA redeem 1", 93, "210"},
	)
	g.refuse("ATA redeem 1", "10.8 one certificate a turn")
	g.play(
		step{"ATA done", 0, ""},
		step{"SFA revenue 100 keep", -100, "R7c5 63 -> R7c4 57; 160"},
		// Column 4 ends at R8: three shares move the token only one row (5).
		step{"SFA issue 3", -171, "3 x 57: 331; R7c4 57 -> R8c4 45"},
		step{"SFA done", 0, ""},
		// 6 a share: Dario 24, Anna 18, CTL 18.
		step{"CTL revenue 60 dividend", -60, "R6c1 47 -> R6c2 54; 270"},
		step{"CTL done", 0, ""},
		// 7 a share: Bruno 21, Carla 21, Dario 14, the market's 14 stay in the bank.
		step{"AFG revenue 70 dividend", -56, "R9c1 24 -> R9c2 27"},
		step{"AFG done", 0, ""},
	)
	g.check(table{
		round: "OR 3.1", bank: 6340, // 7760 - 348 - 1072
		cash: map[string]int{"ANNA": 51, "BRUNO": 107, "CARLA": 112, "DARIO": 78},
		corps: map[string]corp{
			"ATA": {cash: 210, price: 93, pres: "BRUNO", shares: "BRUNO 3, CARLA 2, POOL 1, ATA 4"},
			"AFG": {cash: 261, price: 27, pres: "BRUNO", shares: "BRUNO 3, CARLA 3, DARIO 2, POOL 2"},
			"CTL": {cash: 270, price: 54, pres: "DARIO", shares: "DARIO 4, ANNA 3, CTL 3"},
			"SFA": {cash: 331, price: 45, pres: "ANNA", shares: "ANNA 2, POOL 4, SFA 4"},
		},
		certs: map[string]int{"ANNA": 5, "BRUNO": 5, "CARLA": 5, "DARIO": 4}, limit: 11,
		order: "ATA SFA CTL AFG", priority: "DARIO",
	})

	// --- Operating Round 3.2: phase 8 ---
	g.play(
		step{"next OR", -50, "Anna 10, Bruno 20, ATA 15, CTL 5"},
		step{"ATA revenue 130 keep", -130, "R6c7 93 -> R6c6 84; 355"},
		step{"ATA cash -350", 350, "the first 8H: 5"},
		step{"phase 8H", 0, "the 4H trains are gone"},
	)
	g.refuse("ATA loan 1", "14.2 bonds belong to a variant that is not in use")
	g.play(
		step{"ATA done", 0, ""},
		// 8 a share: Dario 32, Anna 24, CTL 24.
		step{"CTL revenue 80 dividend", -80, "R6c2 54 -> R6c3 61; 299"},
		step{"CTL done", 0, ""},
		// 9 a share: Anna 18, SFA 36, the market's 36 stay in the bank.
		step{"SFA revenue 90 dividend", -54, "R8c4 45 -> R8c5 50; 367"},
		step{"SFA cash -350", 350, "an 8H: 17"},
		step{"SFA done", 0, ""},
		// 6 a share: Bruno 18, Carla 18, Dario 12, the market's 12 stay in the bank.
		step{"AFG revenue 60 dividend", -48, "R9c2 27 -> R9c3 31"},
		step{"AFG done", 0, ""},
	)
	g.check(table{
		round: "OR 3.2", bank: 6678, // 7760 - 500 - 582
		cash: map[string]int{"ANNA": 103, "BRUNO": 145, "CARLA": 130, "DARIO": 122},
		corps: map[string]corp{
			"ATA": {cash: 5, price: 84, pres: "BRUNO", shares: "BRUNO 3, CARLA 2, POOL 1, ATA 4"},
			"AFG": {cash: 261, price: 31, pres: "BRUNO", shares: "BRUNO 3, CARLA 3, DARIO 2, POOL 2"},
			"CTL": {cash: 299, price: 61, pres: "DARIO", shares: "DARIO 4, ANNA 3, CTL 3"},
			"SFA": {cash: 17, price: 50, pres: "ANNA", shares: "ANNA 2, POOL 4, SFA 4"},
		},
		certs: map[string]int{"ANNA": 5, "BRUNO": 5, "CARLA": 5, "DARIO": 4}, limit: 11,
		order: "ATA CTL SFA AFG", priority: "DARIO",
	})

	// --- Stock Round 4 ---
	g.play(
		step{"next SR", 0, ""},
		step{"DARIO buys 1 AFG from POOL", 31, "Dario 91"},
		step{"ANNA buys 1 AFG from POOL", 31, "Anna 72; players hold the whole AFG"},
	)
	g.refuse("RCS par 68 BRUNO", "9.4 the IFT is next in the order")
	g.play(
		step{"IFT par 68 BRUNO", 90, "Bruno 9; 136 - 90 = 46"},
		step{"CARLA buys 1 IFT from IFT", 0, "68: Carla 62, IFT 114"},
		step{"DARIO buys 1 IFT from IFT", 0, "Dario 23, IFT 182"},
		step{"ANNA buys 1 IFT from IFT", 0, "Anna 4, IFT 250"},
		step{"BRUNO pass", 0, ""},
		step{"CARLA pass", 0, ""},
		step{"DARIO pass", 0, ""},
		step{"ANNA pass", 0, ""},
		// 9.7: ATA R6c6 84 -> R7c6 70; SFA at the bottom of column 5 stays at 50; the AFG
		// is held entirely by players: R9c3 31 -> R8c3 40.
		step{"next OR", -50, "Anna 10, Bruno 20, ATA 15, CTL 5"},
	)
	g.check(table{
		round: "OR 4.1", bank: 6780, // 7760 - 128 - 852
		cash: map[string]int{"ANNA": 14, "BRUNO": 29, "CARLA": 62, "DARIO": 23},
		corps: map[string]corp{
			"ATA": {cash: 20, price: 70, pres: "BRUNO", shares: "BRUNO 3, CARLA 2, POOL 1, ATA 4"},
			"AFG": {cash: 261, price: 40, pres: "BRUNO", shares: "BRUNO 3, CARLA 3, DARIO 3, ANNA 1"},
			"CTL": {cash: 304, price: 61, pres: "DARIO", shares: "DARIO 4, ANNA 3, CTL 3"},
			"SFA": {cash: 17, price: 50, pres: "ANNA", shares: "ANNA 2, POOL 4, SFA 4"},
			"IFT": {cash: 250, price: 68, pres: "BRUNO", shares: "BRUNO 2, CARLA 1, DARIO 1, ANNA 1, IFT 5"},
		},
		// Anna SIGI, SFA 1, CTL 3, AFG 1, IFT 1; Bruno SMS, ATA 2, AFG 2, IFT 1; Carla
		// ATA 2, AFG 3, IFT 1; Dario CTL 3, AFG 2, IFT 1.
		certs: map[string]int{"ANNA": 7, "BRUNO": 6, "CARLA": 6, "DARIO": 6}, limit: 11,
		order: "ATA IFT CTL SFA AFG", priority: "BRUNO",
	})

	// --- Operating Rounds 4.1 and 4.2 ---
	g.play(
		// 20 a share: Bruno 60, Carla 40, ATA 80, the market's 20 stay in the bank.
		step{"ATA revenue 200 dividend", -180, "one column only, 10.5.3: R7c6 70 -> R7c7 77; 100"},
		step{"ATA done", 0, ""},
		step{"IFT revenue 0 keep", 0, "R4c2 68 -> R4c1 59"},
		step{"IFT give 250 to ATA", 0, "10.6 buys the ATA's 6H: IFT 0, ATA 350"},
		step{"IFT done", 0, ""},
		// 15 a share: Dario 60, Anna 45, CTL 45.
		step{"CTL revenue 150 dividend", -150, "R6c3 61 -> R6c4 68; 349"},
		step{"CTL buy SIGI 90", 0, "twice 45: CTL 259, Anna 149"},
		step{"CTL done", 0, ""},
		// 16 a share: Anna 32, SFA 64, the market's 64 stay in the bank.
		step{"SFA revenue 160 dividend", -96, "R8c5 50 -> R8c6 56; 81"},
		step{"SFA done", 0, ""},
		step{"AFG revenue 60 keep", -60, "R8c3 40 -> R8c2 36; 321"},
		step{"AFG done", 0, ""},
	)
	g.check(table{
		round: "OR 4.1", bank: 6294, // 7760 - 455 - 1011
		cash: map[string]int{"ANNA": 181, "BRUNO": 89, "CARLA": 102, "DARIO": 83},
		corps: map[string]corp{
			"ATA": {cash: 350, price: 77, pres: "BRUNO", shares: "BRUNO 3, CARLA 2, POOL 1, ATA 4"},
			"AFG": {cash: 321, price: 36, pres: "BRUNO", shares: "BRUNO 3, CARLA 3, DARIO 3, ANNA 1"},
			"CTL": {cash: 259, price: 68, pres: "DARIO", shares: "DARIO 4, ANNA 3, CTL 3"},
			"SFA": {cash: 81, price: 56, pres: "ANNA", shares: "ANNA 2, POOL 4, SFA 4"},
			"IFT": {cash: 0, price: 59, pres: "BRUNO", shares: "BRUNO 2, CARLA 1, DARIO 1, ANNA 1, IFT 5"},
		},
		certs: map[string]int{"ANNA": 6, "BRUNO": 6, "CARLA": 6, "DARIO": 6}, limit: 11,
		order: "ATA IFT CTL SFA AFG", priority: "BRUNO",
	})
	g.play(
		step{"next OR", -50, "Bruno 20, ATA 15, CTL 5+10"},
		// 15 a share: Bruno 45, Carla 30, ATA 60.
		step{"ATA revenue 150 dividend", -135, "R7c7 77 -> R7c8 86; 425"},
		step{"ATA cash -350", 350, "the last 8H: 75"},
		step{"ATA done", 0, ""},
		step{"CTL revenue 150 dividend", -150, "R6c4 68 -> R6c5 75; 274+45 = 319"},
		step{"CTL done", 0, ""},
		// 8 a share: Bruno 16, Carla, Dario and Anna 8 each, IFT 40.
		step{"IFT revenue 80 dividend", -80, "R4c1 59 -> R4c2 68; 40"},
		step{"IFT done", 0, ""},
		step{"SFA revenue 160 dividend", -96, "5 right end of the row: up, R8c6 56 -> R7c6 70; 145"},
		step{"SFA done", 0, ""},
		step{"AFG revenue 60 keep", -60, "R8c2 36 -> R8c1 31; 381"},
		step{"AFG done", 0, ""},
	)
	g.check(table{
		round: "OR 4.2", bank: 6073, // 7760 - 727 - 960
		cash: map[string]int{"ANNA": 266, "BRUNO": 170, "CARLA": 140, "DARIO": 151},
		corps: map[string]corp{
			"ATA": {cash: 75, price: 86, pres: "BRUNO", shares: "BRUNO 3, CARLA 2, POOL 1, ATA 4"},
			"AFG": {cash: 381, price: 31, pres: "BRUNO", shares: "BRUNO 3, CARLA 3, DARIO 3, ANNA 1"},
			"CTL": {cash: 319, price: 75, pres: "DARIO", shares: "DARIO 4, ANNA 3, CTL 3"},
			"SFA": {cash: 145, price: 70, pres: "ANNA", shares: "ANNA 2, POOL 4, SFA 4"},
			"IFT": {cash: 40, price: 68, pres: "BRUNO", shares: "BRUNO 2, CARLA 1, DARIO 1, ANNA 1, IFT 5"},
		},
		certs: map[string]int{"ANNA": 6, "BRUNO": 6, "CARLA": 6, "DARIO": 6}, limit: 11,
		order: "ATA CTL IFT SFA AFG", priority: "BRUNO",
	})

	// --- Stock Round 5 ---
	g.play(
		step{"next SR", 0, ""},
		step{"BRUNO buys 1 IFT from IFT", 0, "68: Bruno 102, IFT 108"},
		step{"CARLA buys 1 CTL from CTL", 0, "75: Carla 65, CTL 394; the last single share"},
		step{"DARIO buys 2 CTL from CTL", 0, "the last certificate, 150: Dario 1, CTL 544; 60%"},
		step{"ANNA buys 1 SFA from SFA", 0, "70: Anna 196, SFA 215"},
		step{"BRUNO pass", 0, ""},
		step{"CARLA pass", 0, ""},
		step{"DARIO pass", 0, ""},
		step{"ANNA buys 1 SFA from SFA", 0, "70: Anna 126, SFA 285"},
		step{"BRUNO pass", 0, ""},
		step{"CARLA pass", 0, ""},
		step{"DARIO pass", 0, ""},
		step{"ANNA pass", 0, ""},
		// 9.7: the ATA is at the bottom of column 8 and stays; the CTL and the AFG are
		// held entirely by players: R6c5 75 -> R5c5 87, R8c1 31 -> R7c1 39; the SFA goes
		// down, R7c6 70 -> R8c6 56.
		step{"next OR", -50, "Bruno 20, ATA 15, CTL 15"},
	)
	g.lastCert("CTL", "DARIO")
	g.check(table{
		round: "OR 5.1", bank: 6023, // 7760 - 314 - 1423
		cash: map[string]int{"ANNA": 126, "BRUNO": 122, "CARLA": 65, "DARIO": 1},
		corps: map[string]corp{
			"ATA": {cash: 90, price: 86, pres: "BRUNO", shares: "BRUNO 3, CARLA 2, POOL 1, ATA 4"},
			"AFG": {cash: 381, price: 39, pres: "BRUNO", shares: "BRUNO 3, CARLA 3, DARIO 3, ANNA 1"},
			"CTL": {cash: 559, price: 87, pres: "DARIO", shares: "DARIO 6, ANNA 3, CARLA 1"},
			"SFA": {cash: 285, price: 56, pres: "ANNA", shares: "ANNA 4, POOL 4, SFA 2"},
			"IFT": {cash: 108, price: 68, pres: "BRUNO", shares: "BRUNO 3, CARLA 1, DARIO 1, ANNA 1, IFT 4"},
		},
		// Anna SFA 3, CTL 3, AFG 1, IFT 1; Bruno SMS, ATA 2, AFG 2, IFT 2; Carla ATA 2,
		// AFG 3, CTL 1, IFT 1; Dario CTL 4 (president's, 2 singles, last), AFG 2, IFT 1.
		certs: map[string]int{"ANNA": 8, "BRUNO": 7, "CARLA": 7, "DARIO": 7}, limit: 11,
		order: "CTL ATA IFT SFA AFG", priority: "BRUNO",
	})

	// --- Operating Round 5.1: phase 10, and the president pays for a train ---
	g.play(
		// 9 a share: Dario 54, Anna 27, Carla 9.
		step{"CTL revenue 90 dividend", -90, "R5c5 87 -> R5c6 96"},
		step{"CTL cash -550", 550, "the first 10H: 9"},
		step{"phase 10H", 0, "the 6H trains are gone"},
		step{"CTL done", 0, ""},
		// 24 a share: Bruno 72, Carla 48, ATA 96, the market's 24 stay in the bank.
		step{"ATA revenue 240 dividend", -216, "R7c8 86 -> R7c9 95; 186"},
		step{"ATA done", 0, ""},
		step{"IFT revenue 0 keep", 0, "its 6H is gone: R4c2 68 -> R4c1 59"},
		step{"IFT give 108 to ATA", 0, "buys an 8H from the ATA: IFT 0, ATA 294"},
		step{"IFT done", 0, ""},
		// 14 a share: Anna 56, SFA 28, the market's 56 stay in the bank.
		step{"SFA revenue 140 dividend", -84, "right end: R8c6 56 -> R7c6 70; 313"},
		step{"SFA done", 0, ""},
		step{"AFG revenue 0 keep", 0, "its 6H is gone: R7c1 39 -> R7c0 34"},
		// 10.7: the only train for sale costs 550, the AFG has 381. Bruno adds exactly 169.
		step{"BRUNO give 169 to AFG", 0, "122+72-169 = 25"},
		step{"AFG cash -550", 550, "the last 10H: 0"},
		step{"AFG done", 0, ""},
	)
	g.check(table{
		round: "OR 5.1", bank: 6733, // 7760 - 411 - 616
		cash: map[string]int{"ANNA": 209, "BRUNO": 25, "CARLA": 122, "DARIO": 55},
		corps: map[string]corp{
			"ATA": {cash: 294, price: 95, pres: "BRUNO", shares: "BRUNO 3, CARLA 2, POOL 1, ATA 4"},
			"AFG": {cash: 0, price: 34, pres: "BRUNO", shares: "BRUNO 3, CARLA 3, DARIO 3, ANNA 1"},
			"CTL": {cash: 9, price: 96, pres: "DARIO", shares: "DARIO 6, ANNA 3, CARLA 1"},
			"SFA": {cash: 313, price: 70, pres: "ANNA", shares: "ANNA 4, POOL 4, SFA 2"},
			"IFT": {cash: 0, price: 59, pres: "BRUNO", shares: "BRUNO 3, CARLA 1, DARIO 1, ANNA 1, IFT 4"},
		},
		certs: map[string]int{"ANNA": 8, "BRUNO": 7, "CARLA": 7, "DARIO": 7}, limit: 11,
		order: "CTL ATA IFT SFA AFG", priority: "BRUNO",
	})

	// --- Operating Round 5.2, the last of the game ---
	g.play(
		step{"next OR", -50, "Bruno 20, ATA 15, CTL 15"},
		// 16 a share: Dario 96, Anna 48, Carla 16.
		step{"CTL revenue 160 dividend", -160, "R5c6 96 -> R5c7 107"},
		step{"CTL done", 0, ""},
		// 13 a share: Bruno 39, Carla 26, ATA 52, the market's 13 stay in the bank.
		step{"ATA revenue 130 dividend", -117, "right end: R7c9 95 -> R6c9 114; 361"},
		step{"ATA done", 0, ""},
		step{"SFA revenue 140 dividend", -84, "R7c6 70 -> R7c7 77; 341"},
		step{"SFA done", 0, ""},
		// 12 a share: Bruno 36, Carla, Dario and Anna 12 each, IFT 48.
		step{"IFT revenue 120 dividend", -120, "R4c1 59 -> R4c2 68"},
		step{"IFT done", 0, ""},
		// 15 a share: Bruno, Carla and Dario 45 each, Anna 15.
		step{"AFG revenue 150 dividend", -150, "R7c0 34 -> R7c1 39"},
		step{"AFG done", 0, ""},
	)
	g.undoRedo()
	g.check(table{
		round: "OR 5.2", bank: 6052, // 7760 - 934 - 774
		cash: map[string]int{"ANNA": 340, "BRUNO": 165, "CARLA": 221, "DARIO": 208},
		corps: map[string]corp{
			"ATA": {cash: 361, price: 114, pres: "BRUNO", shares: "BRUNO 3, CARLA 2, POOL 1, ATA 4"},
			"AFG": {cash: 0, price: 39, pres: "BRUNO", shares: "BRUNO 3, CARLA 3, DARIO 3, ANNA 1"},
			"CTL": {cash: 24, price: 107, pres: "DARIO", shares: "DARIO 6, ANNA 3, CARLA 1"},
			"SFA": {cash: 341, price: 77, pres: "ANNA", shares: "ANNA 4, POOL 4, SFA 2"},
			"IFT": {cash: 48, price: 68, pres: "BRUNO", shares: "BRUNO 3, CARLA 1, DARIO 1, ANNA 1, IFT 4"},
		},
		certs: map[string]int{"ANNA": 8, "BRUNO": 7, "CARLA": 7, "DARIO": 7}, limit: 11,
		order: "CTL ATA SFA IFT AFG", priority: "BRUNO",
	})

	// 13: money and corporation stock. Bruno's open SMS counts for nothing.
	g.scores(map[string]int{
		"ANNA":  340 + 4*77 + 3*107 + 39 + 68,  // 1076
		"BRUNO": 165 + 3*114 + 3*39 + 3*68,     // 828
		"CARLA": 221 + 2*114 + 3*39 + 107 + 68, // 741
		"DARIO": 208 + 6*107 + 3*39 + 68,       // 1035
	})
	g.finish()
}

// TestFullGame1849AllOptions plays a three-player game with bonds, station token
// sales and electrification: six stock rounds and fourteen operating rounds
// through all phases from 4H to 16H. It covers bonds issued, paid for, repaid,
// issued again and settled when a company closes, a bankrupt president, a closed
// company started again, the private companies closing in phase 12 and E tokens.
func TestFullGame1849AllOptions(t *testing.T) {
	g := newFullGame(t, "1849", 7760)
	g.play(
		step{"option bonds on", 0, "14.2"},
		step{"option tokens on", 0, "14.1"},
		step{"option electric on", 0, "14.3, only together with the other two"},
		step{"player PIA 500", -500, "3 players start with 500"},
		step{"player RICO 500", -500, ""},
		step{"player SARA 500", -500, ""},
		step{"corporder RCS SFA ATA AFG CTL", 0, "2.2 five corporations with 3 players; the IFT is out"},
		step{"PIA buy SCE", 20, "pays 5"},
		step{"PIA buy SIGI", 45, "pays 10; Pia 435"},
		step{"RICO buy CNM", 75, "pays 15"},
		step{"RICO buy SMS", 110, "pays 20; Rico 315"},
		step{"SARA buy RSA", 150, "pays 25; Sara 350"},
		step{"RCS par 100 SARA", -200 + 130, "8.1 the bank pays 2 x 100; fee 130: 70"},

		// --- Stock Round 1 ---
		step{"SFA par 100 PIA", 40, ""},
		step{"PIA buys 1 SFA from SFA", 0, ""},
		step{"PIA buys 1 SFA from SFA", 0, "435 - 400 = 35; SFA 360"},
		step{"ATA par 68 RICO", 30, ""},
		step{"RICO buys 1 ATA from ATA", 0, ""},
		step{"RICO buys 1 ATA from ATA", 0, "315 - 272 = 43; ATA 242"},
		step{"SARA buys 1 RCS from RCS", 0, "Sara 250, RCS 170"},
		step{"PIA pass", 0, ""},
		step{"RICO pass", 0, ""},
		step{"SARA buys 1 RCS from RCS", 0, "Sara 150, RCS 270"},
		step{"PIA pass", 0, ""},
		step{"RICO pass", 0, ""},
		step{"SARA buys 1 SFA from SFA", 0, "Sara 50, SFA 460"},
		step{"PIA pass", 0, ""},
		step{"RICO pass", 0, ""},
		step{"SARA pass", 0, ""},
		step{"next OR", -75, "Pia 15, Rico 35, Sara 25"},
	)

	// --- Operating Round 1.1 ---
	g.play(
		step{"RCS cash -200", 200, "two 4H trains: 70"},
		step{"close RSA", 0, "8.1"},
		step{"RCS done", 0, "R3c5 100 -> R3c4 90"},
		step{"SFA revenue 0 keep", 0, "90, under the RCS"},
		step{"SFA cash -400", 400, "two 4H and the first 6H: 60"},
		step{"phase 6H", 0, ""},
		step{"SFA done", 0, ""},
		step{"ATA cash -200", 200, "a 6H: 42"},
		step{"ATA buy SCE 40", 0, "twice 20: ATA 2, Pia 90"},
		step{"ATA done", 0, "R4c2 68 -> R4c1 59"},
	)
	g.check(table{
		round: "OR 1.1", bank: 7385, // 7760 - 243 - 132
		cash: map[string]int{"PIA": 90, "RICO": 78, "SARA": 75},
		corps: map[string]corp{
			"RCS": {cash: 70, price: 90, pres: "SARA", shares: "SARA 4, RCS 6"},
			"SFA": {cash: 60, price: 90, pres: "PIA", shares: "PIA 4, SARA 1, SFA 5"},
			"ATA": {cash: 2, price: 59, pres: "RICO", shares: "RICO 4, ATA 6"},
		},
		// Pia SIGI + 3; Rico CNM, SMS + 3; Sara RCS 3 + SFA 1.
		certs: map[string]int{"PIA": 4, "RICO": 5, "SARA": 4}, limit: 12,
		order: "RCS SFA ATA", priority: "PIA",
	})

	// --- Stock Round 2 ---
	g.play(
		step{"next SR", 0, ""},
		step{"PIA buys 1 ATA from ATA", 0, "59: Pia 31, ATA 61"},
		step{"RICO buys 1 ATA from ATA", 0, "59: Rico 19, ATA 120"},
		step{"SARA buys 1 ATA from ATA", 0, "59: Sara 16, ATA 179"},
		step{"PIA pass", 0, ""},
		step{"RICO pass", 0, ""},
		step{"SARA pass", 0, ""},
		step{"next OR", -50, "Pia 10, Rico 35, ATA 5"},

		// --- Operating Round 2.1: a station token changes hands ---
		// 10 a share: Sara 40, RCS 60.
		step{"RCS revenue 100 dividend", -100, "R3c4 90 -> R3c5 100; 130"},
		step{"RCS buys token SFA 50", 0, "14.1 from phase 6: RCS 80, SFA 110"},
	)
	g.refuse("RCS buys token SFA 10", "14.1 one token in an operating turn")
	g.refuse("RCS loan 1", "14.2 bonds are issued from phase 8")
	g.play(
		step{"RCS done", 0, ""},
		// 15 a share: Pia 60, Sara 15, SFA 75.
		step{"SFA revenue 150 dividend", -150, "R3c4 90 -> R3c5 100, under the RCS; 185"},
		step{"SFA done", 0, ""},
		step{"ATA revenue 80 keep", -80, "R4c1 59 -> R4c0 52; 184+80 = 264"},
		step{"ATA cash -200", 200, "a 6H: 64"},
		step{"ATA done", 0, ""},
	)
	g.check(table{
		round: "OR 2.1", bank: 7205, // 7760 - 226 - 329
		cash: map[string]int{"PIA": 101, "RICO": 54, "SARA": 71},
		corps: map[string]corp{
			"RCS": {cash: 80, price: 100, pres: "SARA", shares: "SARA 4, RCS 6"},
			"SFA": {cash: 185, price: 100, pres: "PIA", shares: "PIA 4, SARA 1, SFA 5"},
			"ATA": {cash: 64, price: 52, pres: "RICO", shares: "RICO 5, PIA 1, SARA 1, ATA 3"},
		},
		certs: map[string]int{"PIA": 5, "RICO": 6, "SARA": 5}, limit: 12,
		order: "RCS SFA ATA", priority: "PIA",
	})

	// --- Operating Round 2.2: phase 8, the first bond ---
	g.play(
		step{"next OR", -50, "Pia 10, Rico 35, ATA 5"},
		step{"RCS revenue 100 dividend", -100, "exactly 100: R3c5 -> R3c6 111; 80+60 = 140"},
		step{"RCS issue 2", -222, "2 x 111: 362; R3c6 -> R5c6 96"},
		step{"RCS done", 0, ""},
		step{"SFA revenue 170 keep", -170, "R3c5 100 -> R3c4 90; 355"},
		step{"SFA cash -350", 350, "the first 8H: 5"},
		step{"phase 8H", 0, "the 4H trains are gone"},
		step{"SFA loan 1", -500, "14.2 bond: 505, R3c4 90 -> R3c3 80"},
	)
	g.refuse("SFA repay 1", "14.2 a bond issued in this turn")
	g.play(
		step{"SFA done", 0, "14.2 no interest in the turn of the issue"},
		// 10 a share: Rico 50, Pia 10, Sara 10, ATA 30.
		step{"ATA revenue 100 dividend", -100, "one column: R4c0 52 -> R4c1 59; 69+30 = 99"},
		step{"ATA done", 0, ""},
	)
	g.check(table{
		round: "OR 2.2", bank: 6413, // 7760 - 381 - 966
		cash: map[string]int{"PIA": 121, "RICO": 139, "SARA": 121},
		corps: map[string]corp{
			"RCS": {cash: 362, price: 96, pres: "SARA", shares: "SARA 4, POOL 2, RCS 4"},
			"SFA": {cash: 505, price: 80, pres: "PIA", shares: "PIA 4, SARA 1, SFA 5", loans: 1},
			"ATA": {cash: 99, price: 59, pres: "RICO", shares: "RICO 5, PIA 1, SARA 1, ATA 3"},
		},
		certs: map[string]int{"PIA": 5, "RICO": 6, "SARA": 5}, limit: 12,
		order: "RCS SFA ATA", priority: "PIA",
	})

	// --- Stock Round 3 ---
	g.play(
		step{"next SR", 0, ""},
		step{"PIA buys 1 RCS from POOL", 96, "Pia 25"},
		step{"AFG par 68 RICO", 40, "Rico 3, AFG 96"},
		step{"SARA buys 1 AFG from AFG", 0, "Sara 53, AFG 164"},
		step{"PIA pass", 0, ""},
		step{"RICO pass", 0, ""},
		step{"SARA pass", 0, ""},
		step{"next OR", -50, "Pia 10, Rico 35, ATA 5; 9.7 the RCS has a share in the market: R5c6 96 -> R6c6 84"},
	)
	g.check(table{
		round: "OR 3.1", bank: 6499, // 7760 - 126 - 1135
		cash: map[string]int{"PIA": 35, "RICO": 38, "SARA": 53},
		corps: map[string]corp{
			"RCS": {cash: 362, price: 84, pres: "SARA", shares: "SARA 4, PIA 1, POOL 1, RCS 4"},
			"SFA": {cash: 505, price: 80, pres: "PIA", shares: "PIA 4, SARA 1, SFA 5", loans: 1},
			"ATA": {cash: 104, price: 59, pres: "RICO", shares: "RICO 5, PIA 1, SARA 1, ATA 3"},
			"AFG": {cash: 164, price: 68, pres: "RICO", shares: "RICO 2, SARA 1, AFG 7"},
		},
		certs: map[string]int{"PIA": 6, "RICO": 7, "SARA": 6}, limit: 12,
		order: "RCS SFA AFG ATA", priority: "PIA",
	})

	// --- Operating Round 3.1: phase 10, and the ATA goes bankrupt ---
	g.play(
		step{"RCS revenue 0 keep", 0, "its 4H trains are gone: R6c6 84 -> R6c5 75"},
		step{"RCS cash -350", 350, "an 8H: 12"},
		step{"RCS loan 1", -500, "512; R6c5 75 -> R6c4 68"},
		step{"RCS done", 0, ""},
		// 20 a share: Pia 80, Sara 20, SFA 100.
		step{"SFA revenue 200 dividend", -200, "R3c3 80 -> R3c4 90; 605"},
		step{"SFA cash -550", 550, "the first 10H: 55"},
		step{"phase 10H", 0, "the 6H trains are gone"},
		step{"SFA done", 50, "14.2 interest: 5"},
		step{"AFG revenue 0 keep", 0, "R4c2 68 -> R4c1 59, under the ATA"},
		step{"AFG give 164 to SFA", 0, "buys the SFA's 8H: AFG 0, SFA 169"},
		step{"AFG loan 1", -500, "500; R4c1 59 -> R4c0 52"},
		step{"AFG done", 0, ""},
		step{"ATA revenue 0 keep", 0, "its 6H trains are gone: R4c1 59 -> R4c0 52, under the AFG"},
		// 10.7: a 10H costs 550, the ATA has 104 and Rico 38. Rico may sell 3 ATA shares
		// (the presidency of the operating company may not change) and no AFG shares
		// (nobody else holds 2): 38 + 156 = 194 is not enough. All of it goes into the
		// treasury and the ATA closes; its 104 + 194 = 298 return to the bank.
		step{"RICO sells 3 ATA", -156, "3 x 52"},
		step{"bankrupt ATA", 298, "11 no compensation for the shareholders"},
	)
	g.refuse("RICO rescue", "10.7 Rico still has stock and continues with 0")
	g.check(table{
		round: "OR 3.1", bank: 6391, // 7760 - 188 - 1181
		cash: map[string]int{"PIA": 115, "RICO": 0, "SARA": 73},
		corps: map[string]corp{
			"RCS": {cash: 512, price: 68, pres: "SARA", shares: "SARA 4, PIA 1, POOL 1, RCS 4", loans: 1},
			"SFA": {cash: 169, price: 90, pres: "PIA", shares: "PIA 4, SARA 1, SFA 5", loans: 1},
			"AFG": {cash: 500, price: 52, pres: "RICO", shares: "RICO 2, SARA 1, AFG 7", loans: 1},
			"ATA": {status: "LIQUIDATED"}, // closed
		},
		// The ATA's shares are gone.
		certs: map[string]int{"PIA": 5, "RICO": 3, "SARA": 5}, limit: 12,
		order: "RCS SFA AFG", priority: "PIA",
	})

	// --- Operating Round 3.2: interest paid by the president, a bond repaid ---
	g.play(
		step{"next OR", -45, "Pia 10, Rico 35; the ATA's SCE left the game with it (11)"},
		// 24 a share: Pia 96, Sara 24, SFA 120.
		step{"SFA revenue 240 dividend", -240, "R3c4 90 -> R3c5 100; 289"},
	)
	g.refuse("SFA repay 1", "14.2 needs 500 after the interest of 50")
	g.play(
		step{"SFA done", 50, "239"},
		// 12 a share: Sara 48, Pia 12, RCS 48, the market's 12 stay in the bank.
		step{"RCS revenue 120 dividend", -108, "R6c4 68 -> R6c5 75; 560"},
		step{"RCS cash -550", 550, "the last 10H: 10"},
		step{"RCS done", 50, "14.2 the RCS has only 10, Sara pays 40: 73+24+48-40 = 105"},
		// 10 a share: Rico 20, Sara 10, AFG 70.
		step{"AFG revenue 100 dividend", -100, "R4c0 52 -> R4c1 59; 570"},
		step{"AFG repay 1", 500, "R4c1 59 -> R4c2 68"},
		step{"AFG done", 50, "14.2 the interest is due in the turn of the repayment too: 20"},
	)
	g.undoRedo()
	g.check(table{
		round: "OR 3.2", bank: 7098, // 7760 - 403 - 259
		cash: map[string]int{"PIA": 233, "RICO": 55, "SARA": 115},
		corps: map[string]corp{
			"RCS": {cash: 0, price: 75, pres: "SARA", shares: "SARA 4, PIA 1, POOL 1, RCS 4", loans: 1},
			"SFA": {cash: 239, price: 100, pres: "PIA", shares: "PIA 4, SARA 1, SFA 5", loans: 1},
			"AFG": {cash: 20, price: 68, pres: "RICO", shares: "RICO 2, SARA 1, AFG 7"},
			"ATA": {status: "LIQUIDATED"}, // closed
		},
		certs: map[string]int{"PIA": 5, "RICO": 3, "SARA": 5}, limit: 12,
		order: "SFA RCS AFG", priority: "PIA",
	})

	g.saveAndLoad()

	// --- Stock Round 4: the closed ATA starts again ---
	g.play(step{"next SR", 0, ""})
	g.refuse("ATA par 68 PIA", "11 the closed ATA is now the last in the order, after the CTL")
	g.play(
		step{"CTL par 100 PIA", 40, "Pia 33, CTL 160; R3c5, under the SFA"},
		step{"RICO pass", 0, ""},
		step{"SARA sells 1 SFA", -100, "R3c5 100 -> R4c5 95; Sara 215"},
		step{"ATA par 68 SARA", 30, "Sara 79, ATA 106; R4c2, under the AFG"},
		step{"PIA pass", 0, ""},
		step{"RICO pass", 0, ""},
		step{"SARA buys 1 AFG from AFG", 0, "68: Sara 11, AFG 88; 2 shares like Rico"},
		step{"PIA pass", 0, ""},
		step{"RICO pass", 0, ""},
		step{"SARA pass", 0, ""},
		// 9.7: a share in the market: SFA R4c5 95 -> R5c5 87, RCS R6c5 75 -> R7c5 63.
		step{"next OR", -45, "Pia 10, Rico 35"},
	)
	g.check(table{
		round: "OR 4.1", bank: 7023, // 7760 - 144 - 593
		cash: map[string]int{"PIA": 43, "RICO": 90, "SARA": 11},
		corps: map[string]corp{
			"RCS": {cash: 0, price: 63, pres: "SARA", shares: "SARA 4, PIA 1, POOL 1, RCS 4", loans: 1},
			"SFA": {cash: 239, price: 87, pres: "PIA", shares: "PIA 4, POOL 1, SFA 5", loans: 1},
			"AFG": {cash: 88, price: 68, pres: "RICO", shares: "RICO 2, SARA 2, AFG 6"},
			"CTL": {cash: 160, price: 100, pres: "PIA", shares: "PIA 2, CTL 8"},
			"ATA": {cash: 106, price: 68, pres: "SARA", shares: "SARA 2, ATA 8"},
		},
		certs: map[string]int{"PIA": 6, "RICO": 3, "SARA": 6}, limit: 12,
		order: "CTL SFA AFG ATA RCS", priority: "PIA",
	})

	// --- Operating Rounds 4.1 to 4.3 (three per set since phase 10) ---
	// The CTL and the ATA have no route and need no train (10.6).
	g.play(
		step{"CTL loan 1", -500, "660; R3c5 100 -> R3c4 90 ..."},
		step{"CTL done", 0, "... and R3c3 80 for no revenue"},
		// 30 a share: Pia 120, SFA 150, the market's 30 stay in the bank.
		step{"SFA revenue 300 dividend", -270, "R5c5 87 -> R5c6 96"},
		step{"SFA done", 50, "239+150-50 = 339"},
		// 14 a share: Rico 28, Sara 28, AFG 84.
		step{"AFG revenue 140 dividend", -140, "R4c2 68 -> R4c3 77; 172"},
		step{"AFG done", 0, ""},
		step{"ATA revenue 0 keep", 0, "R4c2 68 -> R4c1 59"},
		step{"ATA loan 1", -500, "14.2 a reopened company may issue its bond: 606; R4c0 52"},
		step{"ATA done", 0, ""},
		// 35 a share: Sara 140, Pia 35, RCS 140, the market's 35 stay in the bank.
		step{"RCS revenue 350 dividend", -315, "R7c5 63 -> R7c6 70"},
		step{"RCS done", 50, "90"},
	)
	g.check(table{
		round: "OR 4.1", bank: 5398, // 7760 - 495 - 1867
		cash: map[string]int{"PIA": 198, "RICO": 118, "SARA": 179},
		corps: map[string]corp{
			"RCS": {cash: 90, price: 70, pres: "SARA", shares: "SARA 4, PIA 1, POOL 1, RCS 4", loans: 1},
			"SFA": {cash: 339, price: 96, pres: "PIA", shares: "PIA 4, POOL 1, SFA 5", loans: 1},
			"AFG": {cash: 172, price: 77, pres: "RICO", shares: "RICO 2, SARA 2, AFG 6"},
			"CTL": {cash: 660, price: 80, pres: "PIA", shares: "PIA 2, CTL 8", loans: 1},
			"ATA": {cash: 606, price: 52, pres: "SARA", shares: "SARA 2, ATA 8", loans: 1},
		},
		certs: map[string]int{"PIA": 6, "RICO": 3, "SARA": 6}, limit: 12,
		order: "CTL SFA AFG ATA RCS", priority: "PIA",
	})
	g.play(
		step{"next OR", -45, "Pia 10, Rico 35"},
		step{"SFA revenue 320 keep", -320, "R5c6 96 -> R5c5 87"},
		step{"SFA done", 50, "609"},
		step{"CTL done", 50, "R3c3 80 -> R3c2 71; 610"},
		step{"AFG revenue 140 dividend", -140, "R4c3 77 -> R4c4 86; 256"},
		step{"AFG done", 0, ""},
		// 36 a share: Sara 144, Pia 36, RCS 144, the market's 36 stay in the bank.
		step{"RCS revenue 360 dividend", -324, "R7c6 70 -> R7c7 77"},
		step{"RCS done", 50, "184"},
		step{"ATA done", 50, "left end of the row: down, R4c0 52 -> R5c0 47; 556"},
	)
	g.check(table{
		round: "OR 4.2", bank: 4769, // 7760 - 776 - 2215
		cash: map[string]int{"PIA": 244, "RICO": 181, "SARA": 351},
		corps: map[string]corp{
			"RCS": {cash: 184, price: 77, pres: "SARA", shares: "SARA 4, PIA 1, POOL 1, RCS 4", loans: 1},
			"SFA": {cash: 609, price: 87, pres: "PIA", shares: "PIA 4, POOL 1, SFA 5", loans: 1},
			"AFG": {cash: 256, price: 86, pres: "RICO", shares: "RICO 2, SARA 2, AFG 6"},
			"CTL": {cash: 610, price: 71, pres: "PIA", shares: "PIA 2, CTL 8", loans: 1},
			"ATA": {cash: 556, price: 47, pres: "SARA", shares: "SARA 2, ATA 8", loans: 1},
		},
		certs: map[string]int{"PIA": 6, "RICO": 3, "SARA": 6}, limit: 12,
		order: "SFA CTL AFG RCS ATA", priority: "PIA",
	})
	g.play(
		step{"next OR", -45, "Pia 10, Rico 35, for the last time"},
		step{"SFA revenue 330 keep", -330, "R5c5 87 -> R5c4 78; 939"},
	)
	g.refuse("SFA etoken", "14.3 E tokens become available with the 12H train")
	g.play(
		step{"SFA cash -800", 800, "the 12H: 139"},
		step{"phase 12H", 0, "the SIGI, CNM and SMS close"},
		step{"SFA done", 50, "89"},
		// 15 a share: Rico 30, Sara 30, AFG 90.
		step{"AFG revenue 150 dividend", -150, "R4c4 86 -> R4c5 95; 346"},
		step{"AFG done", 0, ""},
		step{"RCS revenue 380 keep", -380, "R7c7 77 -> R7c6 70"},
		step{"RCS done", 50, "184+380-50 = 514"},
		step{"CTL done", 50, "R3c2 71 -> R3c1 62; 560"},
		step{"ATA done", 50, "left end: R5c0 47 -> R6c0 41; 506"},
	)
	g.check(table{
		round: "OR 4.3", bank: 4864, // 7760 - 881 - 2015
		cash: map[string]int{"PIA": 254, "RICO": 246, "SARA": 381},
		corps: map[string]corp{
			"RCS": {cash: 514, price: 70, pres: "SARA", shares: "SARA 4, PIA 1, POOL 1, RCS 4", loans: 1},
			"SFA": {cash: 89, price: 78, pres: "PIA", shares: "PIA 4, POOL 1, SFA 5", loans: 1},
			"AFG": {cash: 346, price: 95, pres: "RICO", shares: "RICO 2, SARA 2, AFG 6"},
			"CTL": {cash: 560, price: 62, pres: "PIA", shares: "PIA 2, CTL 8", loans: 1},
			"ATA": {cash: 506, price: 41, pres: "SARA", shares: "SARA 2, ATA 8", loans: 1},
		},
		// Pia is without the SIGI, Rico without the CNM and SMS.
		certs: map[string]int{"PIA": 5, "RICO": 1, "SARA": 6}, limit: 12,
		order: "SFA AFG RCS CTL ATA", priority: "PIA",
	})

	// --- Stock Round 5 ---
	g.play(
		step{"next SR", 0, ""},
		step{"PIA sells 1 RCS", -70, "R7c6 70 -> R8c6 56; Pia 324"},
		step{"PIA buys 1 SFA from POOL", 78, "Pia 246"},
		step{"RICO buys 1 AFG from AFG", 0, "95: Rico 151, AFG 441"},
		step{"SARA buys 1 CTL from CTL", 0, "62: Sara 319, CTL 622"},
		step{"PIA buys 1 SFA from SFA", 0, "78: Pia 168, SFA 167; 60%"},
		step{"RICO buys 1 AFG from AFG", 0, "95: Rico 56, AFG 536"},
		step{"SARA buys 1 CTL from CTL", 0, "62: Sara 257, CTL 684"},
	)
	g.refuse("PIA buys 1 SFA from SFA", "9.3 more than 60%")
	g.play(
		step{"PIA buys 1 CTL from CTL", 0, "62: Pia 106, CTL 746"},
		step{"RICO pass", 0, ""},
		step{"SARA pass", 0, ""},
		step{"PIA pass", 0, ""},
		step{"next OR", 0, "no private companies; the RCS is at the bottom of column 6 and stays at 56"},
	)
	g.check(table{
		round: "OR 5.1", bank: 4872, // 7760 - 419 - 2469
		cash: map[string]int{"PIA": 106, "RICO": 56, "SARA": 257},
		corps: map[string]corp{
			"RCS": {cash: 514, price: 56, pres: "SARA", shares: "SARA 4, POOL 2, RCS 4", loans: 1},
			"SFA": {cash: 167, price: 78, pres: "PIA", shares: "PIA 6, SFA 4", loans: 1},
			"AFG": {cash: 536, price: 95, pres: "RICO", shares: "RICO 4, SARA 2, AFG 4"},
			"CTL": {cash: 746, price: 62, pres: "PIA", shares: "PIA 3, SARA 2, CTL 5", loans: 1},
			"ATA": {cash: 506, price: 41, pres: "SARA", shares: "SARA 2, ATA 8", loans: 1},
		},
		certs: map[string]int{"PIA": 7, "RICO": 3, "SARA": 8}, limit: 12,
		order: "AFG SFA CTL RCS ATA", priority: "RICO",
	})

	// --- Operating Rounds 5.1 to 5.3: E tokens; the ATA closes with a bond ---
	g.play(
		// 16 a share: Rico 64, Sara 32, AFG 64.
		step{"AFG revenue 160 dividend", -160, "R4c5 95 -> R4c6 106; 600"},
		step{"AFG done", 0, ""},
		// 60 a share: Pia 360, SFA 240.
		step{"SFA revenue 600 dividend", -600, "R5c4 78 -> R5c5 87"},
	)
	g.refuse("SFA etoken", "14.3 the first E token costs 1100 in phase 12, the SFA has 407")
	g.play(
		step{"SFA done", 50, "357"},
		step{"CTL done", 50, "R3c1 62 -> R3c0 54; 696"},
		// 40 a share: Sara 160, RCS 160, the market's 80 stay in the bank.
		step{"RCS revenue 400 dividend", -320, "right end: R8c6 56 -> R7c6 70"},
		step{"RCS done", 50, "514+160-50 = 624"},
		step{"ATA buys token CTL 300", 0, "ATA 206, CTL 996"},
		step{"ATA done", 50, "R6c0 41 -> R7c0 34; 156"},
	)
	g.check(table{
		round: "OR 5.1", bank: 3992, // 7760 - 1035 - 2733
		cash: map[string]int{"PIA": 466, "RICO": 120, "SARA": 449},
		corps: map[string]corp{
			"RCS": {cash: 624, price: 70, pres: "SARA", shares: "SARA 4, POOL 2, RCS 4", loans: 1},
			"SFA": {cash: 357, price: 87, pres: "PIA", shares: "PIA 6, SFA 4", loans: 1},
			"AFG": {cash: 600, price: 106, pres: "RICO", shares: "RICO 4, SARA 2, AFG 4"},
			"CTL": {cash: 996, price: 54, pres: "PIA", shares: "PIA 3, SARA 2, CTL 5", loans: 1},
			"ATA": {cash: 156, price: 34, pres: "SARA", shares: "SARA 2, ATA 8", loans: 1},
		},
		certs: map[string]int{"PIA": 7, "RICO": 3, "SARA": 8}, limit: 12,
		order: "AFG SFA CTL RCS ATA", priority: "RICO",
	})
	g.play(
		step{"next OR", 0, ""},
		step{"AFG revenue 160 dividend", -160, "R4c6 106 -> R4c7 117; 664"},
		step{"AFG done", 0, ""},
		step{"SFA revenue 800 keep", -800, "R5c5 87 -> R5c4 78; 1157"},
		step{"SFA etoken", 1100, "the first one: 57"},
	)
	g.refuse("SFA etoken", "14.3 only one for each corporation")
	g.play(
		step{"SFA done", 50, "7"},
		step{"RCS revenue 420 keep", -420, "R7c6 70 -> R7c5 63; 1044"},
		step{"RCS etoken", 800, "14.3 every later one costs 800 in phase 12: 244"},
		step{"RCS done", 50, "194"},
		step{"CTL revenue 0 keep", 0, "left end: R3c0 54 -> R4c0 52"},
		step{"CTL repay 1", 500, "R4c0 52 -> R4c1 59"},
		step{"CTL done", 50, "996-550 = 446"},
		step{"ATA done", 50, "R7c0 34 -> R8c0 27; 106"},
	)
	g.check(table{
		round: "OR 5.2", bank: 5212, // 7760 - 1131 - 1417
		cash: map[string]int{"PIA": 466, "RICO": 184, "SARA": 481},
		corps: map[string]corp{
			"RCS": {cash: 194, price: 63, pres: "SARA", shares: "SARA 4, POOL 2, RCS 4", loans: 1},
			"SFA": {cash: 7, price: 78, pres: "PIA", shares: "PIA 6, SFA 4", loans: 1},
			"AFG": {cash: 664, price: 117, pres: "RICO", shares: "RICO 4, SARA 2, AFG 4"},
			"CTL": {cash: 446, price: 59, pres: "PIA", shares: "PIA 3, SARA 2, CTL 5"},
			"ATA": {cash: 106, price: 27, pres: "SARA", shares: "SARA 2, ATA 8", loans: 1},
		},
		certs: map[string]int{"PIA": 7, "RICO": 3, "SARA": 8}, limit: 12,
		order: "AFG SFA RCS CTL ATA", priority: "RICO",
	})
	g.play(
		step{"next OR", 0, ""},
		// 17 a share: Rico 68, Sara 34, AFG 68.
		step{"AFG revenue 170 dividend", -170, "R4c7 117 -> R4c8 130; 732"},
		step{"AFG done", 0, ""},
		// 90 a share: Pia 540, SFA 360.
		step{"SFA revenue 900 dividend", -900, "R5c4 78 -> R5c5 87"},
		step{"SFA done", 50, "317"},
		// 45 a share: Sara 180, RCS 180, the market's 90 stay in the bank.
		step{"RCS revenue 450 dividend", -360, "R7c5 63 -> R7c6 70"},
		step{"RCS done", 50, "324"},
		step{"CTL revenue 0 keep", 0, "R4c1 59 -> R4c0 52"},
		step{"CTL loan 1", -500, "14.2 a repaid bond can be issued again: 946; down to R5c0 47"},
		step{"CTL done", 0, ""},
		// 11, 14.2: left end, R8c0 27 -> R9c0: the ATA closes. Its bond is repaid first from
		// the treasury (106), the rest by Sara (394): 481+34+180-394 = 301.
		step{"ATA revenue 0 keep", 500, "the ATA closes"},
	)
	g.undoRedo()
	g.check(table{
		round: "OR 5.3", bank: 3882, // 7760 - 1559 - 2319
		cash: map[string]int{"PIA": 1006, "RICO": 252, "SARA": 301},
		corps: map[string]corp{
			"RCS": {cash: 324, price: 70, pres: "SARA", shares: "SARA 4, POOL 2, RCS 4", loans: 1},
			"SFA": {cash: 317, price: 87, pres: "PIA", shares: "PIA 6, SFA 4", loans: 1},
			"AFG": {cash: 732, price: 130, pres: "RICO", shares: "RICO 4, SARA 2, AFG 4"},
			"CTL": {cash: 946, price: 47, pres: "PIA", shares: "PIA 3, SARA 2, CTL 5", loans: 1},
			"ATA": {status: "LIQUIDATED"}, // closed
		},
		certs: map[string]int{"PIA": 7, "RICO": 3, "SARA": 7}, limit: 12,
		order: "AFG SFA RCS CTL", priority: "RICO",
	})

	// --- Stock Round 6: the ATA starts a third time, at 216 ---
	g.play(
		step{"next SR", 0, ""},
		step{"RICO buys 1 AFG from AFG", 0, "130: Rico 122, AFG 862"},
		step{"SARA buys 1 CTL from CTL", 0, "47: Sara 254, CTL 993; 3 shares like Pia"},
		step{"ATA par 216 PIA", 30, "9.4 216 from phase 10: Pia 574, ATA 402; R1c11"},
		step{"RICO pass", 0, ""},
		step{"SARA buys 1 CTL from CTL", 0, "4 against 3: Sara becomes president; Sara 207, CTL 1040"},
		step{"PIA buys 1 ATA from ATA", 0, "216: Pia 358, ATA 618"},
		step{"RICO pass", 0, ""},
		step{"SARA pass", 0, ""},
		step{"PIA buys 1 ATA from ATA", 0, "Pia 142, ATA 834"},
		step{"RICO pass", 0, ""},
		step{"SARA pass", 0, ""},
		step{"PIA pass", 0, ""},
		step{"next OR", 0, "9.7 the RCS has shares in the market: R7c6 70 -> R8c6 56"},
	)
	g.check(table{
		round: "OR 6.1", bank: 3912, // 7760 - 471 - 3377
		cash: map[string]int{"PIA": 142, "RICO": 122, "SARA": 207},
		corps: map[string]corp{
			"RCS": {cash: 324, price: 56, pres: "SARA", shares: "SARA 4, POOL 2, RCS 4", loans: 1},
			"SFA": {cash: 317, price: 87, pres: "PIA", shares: "PIA 6, SFA 4", loans: 1},
			"AFG": {cash: 862, price: 130, pres: "RICO", shares: "RICO 5, SARA 2, AFG 3"},
			"CTL": {cash: 1040, price: 47, pres: "SARA", shares: "SARA 4, PIA 3, CTL 3", loans: 1},
			"ATA": {cash: 834, price: 216, pres: "PIA", shares: "PIA 4, ATA 6"},
		},
		// Pia SFA 5, CTL 3 singles, ATA 3; Rico AFG 4; Sara RCS 3, AFG 2, CTL 3.
		certs: map[string]int{"PIA": 11, "RICO": 4, "SARA": 8}, limit: 12,
		order: "ATA AFG SFA RCS CTL", priority: "RICO",
	})

	// --- Operating Round 6.1: phase 16 ---
	g.play(
		step{"ATA revenue 0 keep", 0, "R1c11 216 -> R1c10 195"},
		step{"ATA loan 1", -500, "1334; R1c9 175"},
		step{"ATA done", 0, ""},
		// 18 a share: Rico 90, Sara 36, AFG 54.
		step{"AFG revenue 180 dividend", -180, "R4c8 130 -> R4c9 145; 916"},
		step{"AFG done", 0, ""},
		step{"SFA revenue 900 dividend", -900, "R5c5 87 -> R5c6 96; Pia 540, SFA 360"},
		step{"SFA done", 50, "627"},
		step{"RCS revenue 450 keep", -450, "R8c6 56 -> R8c5 50"},
		step{"RCS done", 50, "724"},
		step{"CTL revenue 0 keep", 0, "left end: R5c0 47 -> R6c0 41"},
		// 10.7: the CTL now has a route and needs a train. The 16H costs 1100, it has 1040.
		step{"SARA give 60 to CTL", 0, "207+36-60 = 183"},
		step{"CTL cash -1100", 1100, "the first 16H: 0"},
		step{"phase 16H", 0, "the 8H trains are gone"},
		step{"CTL done", 50, "14.2 the treasury is empty, Sara pays the interest: 133"},
	)
	g.check(table{
		round: "OR 6.1", bank: 3132, // 7760 - 1027 - 3601
		cash: map[string]int{"PIA": 682, "RICO": 212, "SARA": 133},
		corps: map[string]corp{
			"RCS": {cash: 724, price: 50, pres: "SARA", shares: "SARA 4, POOL 2, RCS 4", loans: 1},
			"SFA": {cash: 627, price: 96, pres: "PIA", shares: "PIA 6, SFA 4", loans: 1},
			"AFG": {cash: 916, price: 145, pres: "RICO", shares: "RICO 5, SARA 2, AFG 3"},
			"CTL": {cash: 0, price: 41, pres: "SARA", shares: "SARA 4, PIA 3, CTL 3", loans: 1},
			"ATA": {cash: 1334, price: 175, pres: "PIA", shares: "PIA 4, ATA 6", loans: 1},
		},
		certs: map[string]int{"PIA": 11, "RICO": 4, "SARA": 8}, limit: 12,
		order: "ATA AFG SFA RCS CTL", priority: "RICO",
	})

	// --- Operating Rounds 6.2 and 6.3 ---
	g.play(
		step{"next OR", 0, ""},
		step{"ATA revenue 0 keep", 0, "R1c9 175 -> R1c8 158"},
		step{"ATA etoken", 550, "14.3 later E tokens cost 550 in phase 16: 784"},
		step{"ATA cash -550", 550, "an E train: 234"},
		step{"ATA done", 50, "184"},
		step{"AFG revenue 0 keep", 0, "its 8H is gone: R4c9 145 -> R4c8 130"},
		step{"AFG cash -350", 350, "an R6H: 566"},
		step{"AFG done", 0, ""},
		// 95 a share: Pia 570, SFA 380.
		step{"SFA revenue 950 dividend", -950, "R5c6 96 -> R5c7 107"},
		step{"SFA done", 50, "957"},
		// 30 a share: Sara 120, RCS 120, the market's 60 stay in the bank.
		step{"RCS revenue 300 dividend", -240, "R8c5 50 -> R8c6 56; 844"},
		step{"RCS cash -550", 550, "an E train: 294"},
		step{"RCS done", 50, "244"},
		// 40 a share: Sara 160, Pia 120, CTL 120.
		step{"CTL revenue 400 dividend", -400, "R6c0 41 -> R6c1 47"},
		step{"CTL done", 50, "70"},
	)
	g.check(table{
		round: "OR 6.2", bank: 3742, // 7760 - 1997 - 2021
		cash: map[string]int{"PIA": 1372, "RICO": 212, "SARA": 413},
		corps: map[string]corp{
			"RCS": {cash: 244, price: 56, pres: "SARA", shares: "SARA 4, POOL 2, RCS 4", loans: 1},
			"SFA": {cash: 957, price: 107, pres: "PIA", shares: "PIA 6, SFA 4", loans: 1},
			"AFG": {cash: 566, price: 130, pres: "RICO", shares: "RICO 5, SARA 2, AFG 3"},
			"CTL": {cash: 70, price: 47, pres: "SARA", shares: "SARA 4, PIA 3, CTL 3", loans: 1},
			"ATA": {cash: 184, price: 158, pres: "PIA", shares: "PIA 4, ATA 6", loans: 1},
		},
		certs: map[string]int{"PIA": 11, "RICO": 4, "SARA": 8}, limit: 12,
		order: "ATA AFG SFA RCS CTL", priority: "RICO",
	})
	g.play(
		step{"next OR", 0, ""},
		// 50 a share: Pia 200, ATA 300.
		step{"ATA revenue 500 dividend", -500, "R1c8 158 -> R1c9 175"},
		step{"ATA done", 50, "434"},
		// 20 a share: Rico 100, Sara 40, AFG 60.
		step{"AFG revenue 200 dividend", -200, "R4c8 130 -> R4c9 145; 626"},
		step{"AFG done", 0, ""},
		step{"SFA revenue 950 dividend", -950, "R5c7 107 -> R5c8 118; 1337"},
		step{"SFA repay 1", 500, "R5c8 118 -> R5c9 131"},
		step{"SFA done", 50, "787"},
		// 70 a share: Sara 280, RCS 280, the market's 140 stay in the bank.
		step{"RCS revenue 700 dividend", -560, "right end: R8c6 56 -> R7c6 70"},
		step{"RCS done", 50, "474"},
		step{"CTL revenue 400 dividend", -400, "R6c1 47 -> R6c2 54"},
		step{"CTL done", 50, "140"},
	)
	g.check(table{
		round: "OR 6.3", bank: 1832, // 7760 - 3467 - 2461
		cash: map[string]int{"PIA": 2262, "RICO": 312, "SARA": 893},
		corps: map[string]corp{
			"RCS": {cash: 474, price: 70, pres: "SARA", shares: "SARA 4, POOL 2, RCS 4", loans: 1},
			"SFA": {cash: 787, price: 131, pres: "PIA", shares: "PIA 6, SFA 4"},
			"AFG": {cash: 626, price: 145, pres: "RICO", shares: "RICO 5, SARA 2, AFG 3"},
			"CTL": {cash: 140, price: 54, pres: "SARA", shares: "SARA 4, PIA 3, CTL 3", loans: 1},
			"ATA": {cash: 434, price: 175, pres: "PIA", shares: "PIA 4, ATA 6", loans: 1},
		},
		certs: map[string]int{"PIA": 11, "RICO": 4, "SARA": 8}, limit: 12,
		order: "ATA AFG SFA RCS CTL", priority: "RICO",
	})

	// 14.2: a share of a company with a bond is worth 100 less, but not less than 0:
	// ATA 75, RCS and CTL 0.
	g.scores(map[string]int{
		"PIA":  2262 + 4*75 + 6*131, // 3348
		"RICO": 312 + 5*145,         // 1037
		"SARA": 893 + 2*145,         // 1183
	})
	g.finish()
}

// TestFullGame1849RulebookExamples plays the worked examples of 9.4 (a start with
// 40%), 9.5 (three changes of president and what is exchanged for the president's
// certificate) and 10.5.3 (two dividends).
func TestFullGame1849RulebookExamples(t *testing.T) {
	t.Run("9.4 start and 10.5.3 dividends", func(t *testing.T) {
		g := newFullGame(t, "1849", 7760)
		g.play(
			step{"player ANNA 552", -552, "the example's 552"},
			step{"player BRUNO 375", -375, ""},
			step{"player CARLA 375", -375, ""},
			step{"player DARIO 375", -375, ""},
			step{"CTL par 100 ANNA", 40, ""},
			step{"ANNA buys 1 CTL from CTL", 0, ""},
			step{"ANNA buys 1 CTL from CTL", 0, "40% for 400, less 40 for the tokens: 360"},
			step{"BRUNO pass", 0, ""},
			step{"CARLA pass", 0, ""},
			step{"DARIO pass", 0, ""},
			step{"ANNA buys 1 CTL from CTL", 0, "\"so it now has L. 460 in its treasury\""},
			step{"next OR", 0, ""},
		)
		g.check(table{
			round: "OR 1.1", bank: 6123, // 7760 - 1177 - 460
			cash:  map[string]int{"ANNA": 52, "BRUNO": 375, "CARLA": 375, "DARIO": 375},
			corps: map[string]corp{"CTL": {cash: 460, price: 100, pres: "ANNA", shares: "ANNA 5, CTL 5"}},
			certs: map[string]int{"ANNA": 4}, limit: 11, order: "CTL", priority: "BRUNO",
		})
		g.play(
			step{"CTL done", 0, "R3c5 100 -> R3c4 90"},
			step{"next SR", 0, ""},
			step{"next OR", 0, ""},
			step{"CTL issue 3", -270, "3 x 90; R3c4 -> R6c4 68: 30% in the market, 20% in the treasury"},
			// Example 2: president 50%, treasury 20%, market 30%, revenue 50: 25, 10, 15.
			step{"CTL revenue 50 dividend", -(25 + 10), "less than 68: no move"},
			step{"CTL done", 0, ""},
			// Example 1: at 144 the token moves only for a dividend of at least 144.
			step{"CTL value 144", 0, ""},
			step{"next OR", 0, ""},
			step{"CTL revenue 143 dividend", -(5*14 + 2*14), "14 a share"},
		)
		g.price("CTL", 144)
		g.saveAndLoad()
		g.play(
			step{"next OR", 0, ""},
			step{"CTL revenue 144 dividend", -(5*14 + 2*14), "14 a share; R2c8 -> R2c9"},
		)
		g.price("CTL", 159)
		g.scores(map[string]int{
			"ANNA": 52 + 25 + 70 + 70 + 5*159, "BRUNO": 375, "CARLA": 375, "DARIO": 375,
		})
		g.finish()
	})

	// The three examples of 9.5 use the RCS at 68: A = Anna, B = Bruno.
	start := func(t *testing.T) *fullGame {
		g := newFullGame(t, "1849", 7760)
		g.play(
			step{"player ANNA 1000", -1000, ""},
			step{"player BRUNO 1000", -1000, ""},
			step{"player CARLA 1000", -1000, ""},
			step{"player DARIO 1000", -1000, ""},
			step{"RCS par 68 ANNA", 130, ""},
		)
		return g
	}
	buy := func(g *fullGame, player string, n int) {
		g.t.Helper()
		for i := 0; i < n; i++ {
			g.play(step{player + " buys 1 RCS from RCS", 0, ""})
		}
	}
	// operate lets the RCS complete a round, so that its stock can be sold.
	operate := []step{
		{"next OR", 0, "9.7 held entirely by players: R4c2 68 -> R3c2 71"},
		{"RCS done", 0, "R3c1 62"},
		{"next SR", 0, ""},
	}
	president := func(g *fullGame, want, shares, lastCert string, certs map[string]int) {
		g.t.Helper()
		g.lastCert("RCS", lastCert)
		if got := g.svc.GetState().Companies["RCS"].President; got != want {
			g.t.Errorf("the president is %s, want %s", got, want)
		}
		if got, want := g.holders("RCS"), parseHolders(g.t, shares); len(got) != len(want) {
			g.t.Errorf("the shareholders are %v, want %v", got, want)
		} else {
			for owner, n := range want {
				if got[owner] != n {
					g.t.Errorf("%s holds %d shares, want %d", owner, got[owner], n)
				}
			}
		}
		g.certs(certs)
	}
	t.Run("9.5 example 1", func(t *testing.T) {
		g := start(t)
		buy(g, "ANNA", 1)
		buy(g, "BRUNO", 3)
		president(g, "ANNA", "ANNA 3, BRUNO 3, RCS 4", "RCS", map[string]int{"ANNA": 2, "BRUNO": 3})
		buy(g, "BRUNO", 1)
		// Anna gets two 10% certificates for the president's.
		president(g, "BRUNO", "BRUNO 4, ANNA 3, RCS 3", "RCS", map[string]int{"ANNA": 3, "BRUNO": 3})
		g.undoRedo()
		g.finish()
	})
	t.Run("9.5 example 2", func(t *testing.T) {
		g := start(t)
		buy(g, "ANNA", 1)
		buy(g, "BRUNO", 1)
		buy(g, "CARLA", 3)
		buy(g, "DARIO", 1)
		g.play(step{"BRUNO buys 2 RCS from RCS", 0, "the last certificate"})
		president(g, "ANNA", "ANNA 3, BRUNO 3, CARLA 3, DARIO 1", "BRUNO", map[string]int{"ANNA": 2, "BRUNO": 2, "CARLA": 3})
		g.play(operate...)
		g.play(step{"ANNA sells 1 RCS", -62, "2 against 3 and 3; Bruno is the first to Anna's left"})
		// Bruno has only one 10% certificate: Anna must take the last certificate.
		president(g, "BRUNO", "BRUNO 3, CARLA 3, ANNA 2, DARIO 1, POOL 1", "ANNA", map[string]int{"ANNA": 1, "BRUNO": 2, "CARLA": 3})
		g.undoRedo()
		g.finish()
	})
	t.Run("9.5 example 3", func(t *testing.T) {
		g := start(t)
		buy(g, "ANNA", 2)
		buy(g, "BRUNO", 2)
		buy(g, "CARLA", 2)
		g.play(step{"BRUNO buys 2 RCS from RCS", 0, "the last certificate"})
		president(g, "ANNA", "ANNA 4, BRUNO 4, CARLA 2", "BRUNO", map[string]int{"ANNA": 3, "BRUNO": 3, "CARLA": 2})
		g.play(operate...)
		g.play(step{"ANNA sells 1 RCS", -62, "3 against 4"})
		// Anna may choose. Taking the last certificate leaves her with 2 certificates and
		// Bruno with 3; taking two 10% certificates gives 3 and 2.
		g.play(step{"lastcert RCS BRUNO", 0, "Anna chooses the two 10% certificates"})
		president(g, "BRUNO", "BRUNO 4, ANNA 3, CARLA 2, POOL 1", "BRUNO", map[string]int{"ANNA": 3, "BRUNO": 2})
		g.play(step{"lastcert RCS ANNA", 0, "Anna chooses the last certificate"})
		president(g, "BRUNO", "BRUNO 4, ANNA 3, CARLA 2, POOL 1", "ANNA", map[string]int{"ANNA": 2, "BRUNO": 3})
		g.finish()
	})
}

// TestFullGame1849SaleOrder plays the example of 9.2: shares of three
// corporations on the same space, sold in one turn, leave the stack in its old
// order. Sold in three turns, the first one sold ends on top.
func TestFullGame1849SaleOrder(t *testing.T) {
	start := func(t *testing.T) *fullGame {
		g := newFullGame(t, "1849", 7760)
		g.play(
			step{"player ANNA 500", -500, ""},
			step{"player BRUNO 500", -500, ""},
			step{"player CARLA 500", -500, ""},
			step{"player DARIO 1000", -1000, "the seller"},
			step{"AFG par 100 ANNA", 40, "top of the stack"},
			step{"ATA par 100 BRUNO", 30, ""},
			step{"CTL par 100 CARLA", 40, "bottom of the stack"},
		)
		for _, company := range []string{"AFG", "ATA", "CTL"} {
			g.play(step{"DARIO buys 1 " + company + " from " + company, 0, ""})
		}
		g.play(
			step{"next OR", 0, ""},
			step{"AFG done", 0, "90"},
			step{"ATA done", 0, "90"},
			step{"CTL done", 0, "90"},
			step{"next SR", 0, ""},
		)
		return g
	}
	order := func(g *fullGame, want string) {
		g.t.Helper()
		if got := strings.Join(g.svc.GetState().ORQueue, " "); got != want {
			g.t.Errorf("the operating order is %s, want %s", got, want)
		}
	}
	t.Run("one turn", func(t *testing.T) {
		g := start(t)
		g.play(
			step{"DARIO sells 1 CTL", -90, "R3c4 90 -> R4c4 86"},
			step{"DARIO sells 1 ATA", -90, ""},
			step{"DARIO sells 1 AFG", -90, ""},
			step{"next OR", 0, "9.7 in market order, each with a share in the market: R5c4 78"},
		)
		g.undoRedo()
		order(g, "AFG ATA CTL")
		g.price("CTL", 78)
		g.saveAndLoad()
		g.finish()
	})
	t.Run("three turns", func(t *testing.T) {
		g := start(t)
		for _, company := range []string{"CTL", "ATA", "AFG"} {
			g.play(
				step{"DARIO sells 1 " + company, -90, "86, under those already there"},
				step{"ANNA pass", 0, ""},
				step{"BRUNO pass", 0, ""},
				step{"CARLA pass", 0, ""},
			)
		}
		g.play(step{"next OR", 0, ""})
		order(g, "CTL ATA AFG")
		g.finish()
	})
}

// TestFullGame1849Rescue plays 10.7 to the end for a president who is left
// without stock: the company closes with an outstanding bond, the bank lends 500
// and 750 come off the final total, which cannot fall below 0.
func TestFullGame1849Rescue(t *testing.T) {
	g := newFullGame(t, "1849", 7760)
	g.play(
		step{"option bonds on", 0, ""},
		step{"player PIA 500", -500, ""},
		step{"player RICO 500", -500, ""},
		step{"player SARA 500", -500, ""},
		step{"AFG par 100 PIA", 40, "Pia 300, AFG 160"},
		step{"ATA par 68 RICO", 30, "Rico 364, ATA 106"},
		step{"PIA buys 1 AFG from AFG", 0, "Pia 200, AFG 260"},
		step{"next OR", 0, ""},
		step{"AFG cash -200", 200, "two trains: 60"},
		step{"AFG done", 0, "90"},
		step{"ATA cash -100", 100, "a 4H: 6"},
		step{"ATA done", 0, "R4c1 59"},
		step{"phase 8H", 0, "the AFG and the ATA lose their 4H trains"},
		step{"next OR", 0, ""},
		step{"AFG revenue 0 keep", 0, "R3c4 90 -> R3c3 80"},
		step{"AFG loan 1", -500, "560; R3c3 80 -> R3c2 71"},
		step{"AFG done", 0, ""},
		step{"ATA revenue 0 keep", 0, "R4c1 59 -> R4c0 52"},
		step{"ATA done", 0, ""},
		step{"AFG cash -500", 500, "track and tokens: 60"},
		step{"next OR", 0, ""},
		// The AFG needs an 8H (350). It has 60, Pia 200; Pia may sell one AFG share for 62
		// (after the move left) and keeps the president's certificate: 322 is not enough.
		step{"AFG revenue 0 keep", 0, "R3c2 71 -> R3c1 62"},
		step{"PIA sells 1 AFG", -62, "262; R4c1 59"},
		// 10.7 B: Pia puts everything into the treasury: 60 + 262 = 322. 14.2: the bond is
		// repaid from it first, and Pia has nothing left for the missing 178.
		step{"bankrupt AFG", 322, "the AFG closes"},
	)
	st := g.svc.GetState()
	if st.Companies["AFG"].Status != game.CompanyStatusLiquidated {
		t.Errorf("the AFG should be closed")
	}
	if got := st.Players["PIA"].Cash; got != 0 {
		t.Errorf("Pia has %d, want 0", got)
	}
	g.play(step{"PIA rescue", -500, "10.7 a loan of 500"})
	g.undoRedo()
	g.saveAndLoad()
	g.play(
		step{"ATA done", 0, "R4c0 52 -> R5c0 47"},
		step{"next SR", 0, ""},
		step{"AFG par 68 PIA", 40, "11 the AFG starts again without its bond: Pia 364, AFG 96"},
	)
	g.check(table{
		round: "SR 2", bank: 6430, // 7760 - 1228 - 102
		cash: map[string]int{"PIA": 364, "RICO": 364, "SARA": 500},
		corps: map[string]corp{
			"AFG": {cash: 96, price: 68, pres: "PIA", shares: "PIA 2, AFG 8"},
			"ATA": {cash: 6, price: 47, pres: "RICO", shares: "RICO 2, ATA 8"},
		},
		certs: map[string]int{"PIA": 1, "RICO": 1, "SARA": 0}, limit: 12, priority: "RICO",
	})
	g.scores(map[string]int{
		"PIA":  0, // 364 + 2 x 68 = 500, less 750: not below 0
		"RICO": 364 + 2*47,
		"SARA": 500,
	})
	g.finish()
}

// TestFullGame1849End377 plays the two ways to reach 377 (13): by a dividend, and
// at the end of a stock round. Either way the game ends as soon as that
// corporation has operated; the ATA loses its turn.
func TestFullGame1849End377(t *testing.T) {
	start := func(t *testing.T) *fullGame {
		g := newFullGame(t, "1849", 7760)
		g.play(
			step{"player PIA 1500", -1500, ""},
			step{"player RICO 1500", -1500, ""},
			step{"player SARA 500", -500, ""},
			step{"phase 10H", 0, "par 216 (9.4)"},
			step{"AFG par 216 PIA", 40, "R1c11; Pia 1068, AFG 392"},
			step{"ATA par 100 RICO", 30, "Rico 1300, ATA 170"},
			step{"RICO buys 1 AFG from AFG", 0, "Rico 1084, AFG 608"},
			step{"next OR", 0, ""},
			step{"AFG done", 0, "195"},
			step{"ATA done", 0, "90"},
			step{"next OR", 0, ""},
			// 22 a share: Pia 44, Rico 22, AFG 154.
			step{"AFG revenue 220 dividend", -220, "R1c10 195 -> R1c11 216"},
			step{"AFG done", 0, ""},
			step{"ATA done", 0, "80"},
			step{"next OR", 0, ""},
			step{"AFG revenue 220 dividend", -220, "R1c12 240"},
			step{"AFG done", 0, ""},
			step{"ATA done", 0, "71"},
			step{"next SR", 0, ""},
			step{"next OR", 0, ""},
			// 25 a share: Pia 50, Rico 25, AFG 175.
			step{"AFG revenue 250 dividend", -250, "5 the blue zone is closed: up instead, R0c12 276"},
			step{"AFG done", 0, ""},
			step{"ATA done", 0, "62"},
			step{"next OR", 0, ""},
			step{"AFG revenue 280 dividend", -280, "5 at the top and at the blue zone: stays; 28 a share"},
		)
		g.price("AFG", 276)
		g.play(
			step{"phase 16H", 0, "a 16H train: the blue zone opens"},
			step{"AFG done", 0, ""},
			step{"ATA done", 0, "54"},
			step{"next OR", 0, ""},
			step{"AFG revenue 280 dividend", -280, "R0c13 306"},
			step{"AFG done", 0, ""},
			step{"ATA done", 0, "left end: R4c0 52"},
		)
		// Pia 1068 + 2 x (22+22+25+28+28) = 1318, Rico 1084 + 125 = 1209, AFG 608 + 7 x 125
		// = 1483.
		g.check(table{
			round: "OR 2.3", bank: 3080, // 7760 - 3027 - 1653
			cash: map[string]int{"PIA": 1318, "RICO": 1209, "SARA": 500},
			corps: map[string]corp{
				"AFG": {cash: 1483, price: 306, pres: "PIA", shares: "PIA 2, RICO 1, AFG 7"},
				"ATA": {cash: 170, price: 52, pres: "RICO", shares: "RICO 2, ATA 8"},
			},
			certs: map[string]int{"PIA": 1, "RICO": 2, "SARA": 0}, limit: 12,
			order: "AFG ATA", priority: "SARA",
		})
		return g
	}
	over := func(g *fullGame, want map[string]int) {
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
	t.Run("by a dividend", func(t *testing.T) {
		g := start(t)
		g.play(
			step{"next SR", 0, ""},
			step{"next OR", 0, ""},
			step{"AFG revenue 310 dividend", -310, "R0c14 340; 31 a share"},
			step{"AFG done", 0, ""},
			step{"ATA done", 0, "R5c0 47"},
			step{"next OR", 0, ""},
			step{"AFG revenue 340 dividend", -340, "R0c15 377; 34 a share"},
		)
		g.saveAndLoad()
		if g.svc.GetState().GameOver {
			t.Fatalf("the AFG has not finished its turn yet")
		}
		g.play(step{"AFG done", 0, "13 the game ends immediately; the ATA loses its turn"})
		over(g, map[string]int{
			"PIA":  1318 + 2*31 + 2*34 + 2*377,
			"RICO": 1209 + 31 + 34 + 377 + 2*47,
			"SARA": 500,
		})
		g.refuse("ATA revenue 100 keep", "the game is over")
		g.finish()
	})
	t.Run("after a stock round", func(t *testing.T) {
		g := start(t)
		g.play(
			step{"AFG value 328", 0, "R1c15, one row below 377"},
			step{"next SR", 0, ""},
		)
		// Players take all 7 treasury shares: Pia 3, Sara 1 and Rico 1 single shares, then
		// Rico the last certificate.
		for _, player := range []string{"PIA", "RICO", "SARA", "PIA", "PIA"} {
			g.play(step{player + " buys 1 AFG from AFG", 0, "328"})
		}
		g.play(
			step{"RICO cash +0", 0, ""},
			step{"RICO buys 2 AFG from AFG", 0, "656"},
			step{"next OR", 0, "9.7 held entirely by players: up to R0c15 377"},
		)
		g.price("AFG", 377)
		if g.svc.GetState().GameOver {
			t.Fatalf("the AFG has not operated yet")
		}
		g.play(
			step{"AFG revenue 0 keep", 0, "R0c14 340"},
			step{"AFG done", 0, ""},
		)
		// 13: the AFG has reached 377, so the game ends after its turn even though it
		// moved back. The tracker plays on (TestKnownIssue_1849GameEndAfterStockRound).
		g.scores(map[string]int{
			"PIA":  1318 - 3*328 + 5*340,
			"RICO": 1209 - 3*328 + 4*340 + 2*52,
			"SARA": 500 - 328 + 340,
		})
		g.finish()
	})
}

// TestFullGame1849BankBroken: 13 "If the bank runs out of money during an
// operating round, the game ends on the completion of the set of operating
// rounds." What the bank cannot pay is recorded and counts.
func TestFullGame1849BankBroken(t *testing.T) {
	g := newFullGame(t, "1849", 7760)
	g.play(
		step{"player PIA 500", -500, ""},
		step{"player RICO 500", -500, ""},
		step{"player SARA 500", -500, ""},
		step{"AFG par 100 PIA", 40, "Pia 300, AFG 160"},
		step{"PIA buys 1 AFG from AFG", 0, ""},
		step{"PIA buys 1 AFG from AFG", 0, "Pia 100, AFG 360"},
		step{"RICO buys 1 AFG from AFG", 0, "Rico 400, AFG 460"},
		step{"phase 16H", 0, "the late game, three operating rounds a set"},
		step{"next OR", 0, "the bank holds 7760 - 1000 - 460 = 6300"},
		// 220 a share: Pia 880, Rico 220, AFG 1100.
		step{"AFG revenue 2200 dividend", -2200, "4100; R3c6 111"},
		step{"AFG done", 0, ""},
		step{"next OR", 0, ""},
		step{"AFG revenue 2200 dividend", -2200, "1900; R3c7 123"},
		step{"AFG done", 0, ""},
		step{"next OR", 0, ""},
		step{"AFG revenue 2200 dividend", -2200, "300 short; R3c8 137"},
		step{"AFG done", 0, ""},
	)
	g.saveAndLoad()
	if g.svc.GetState().GameOver {
		t.Fatalf("the set of operating rounds is not complete yet")
	}
	g.check(table{
		round: "OR 1.3", bank: -300,
		cash:  map[string]int{"PIA": 100 + 3*880, "RICO": 400 + 3*220, "SARA": 500},
		corps: map[string]corp{"AFG": {cash: 460 + 3*1100, price: 137, pres: "PIA", shares: "PIA 4, RICO 1, AFG 5"}},
		certs: map[string]int{"PIA": 3, "RICO": 1}, limit: 12, order: "AFG", priority: "SARA",
	})
	g.play(step{"next SR", 0, "the game ends instead"})
	st := g.svc.GetState()
	want := map[string]int{"PIA": 2740 + 4*137, "RICO": 1060 + 137, "SARA": 500}
	if !st.GameOver {
		t.Fatalf("the game should be over")
	}
	for name, n := range want {
		if st.FinalScores[name] != n {
			t.Errorf("%s scores %d, want %d", name, st.FinalScores[name], n)
		}
	}
	g.finish()
}

// TestKnownIssue_1849GameEndAfterStockRound: 13 (1849-web.txt:428) "If one or
// more corporations' market values reach L. 377 at the end of a stock round, the
// game ends after any corporation that has reached a value of L. 377 during the
// game completes its operating turn."
//
// The tracker looks at the price at the end of the turn (operating_round.go,
// markCompanyDone). A corporation that reached 377 and then pays no dividend, or
// issues a share or a bond, plays on.
func TestKnownIssue_1849GameEndAfterStockRound(t *testing.T) {
	t.Skip("known issue: 1849 does not end when a corporation that reached 377 moves back in its turn")
	g := newFullGame(t, "1849", 7760)
	g.play(
		step{"player PIA 5000", -5000, ""},
		step{"player RICO 500", -500, ""},
		step{"player SARA 500", -500, ""},
		step{"AFG par 100 PIA", 40, ""},
		step{"phase 16H", 0, ""},
		step{"AFG value 377", 0, "the token reaches 377"},
		step{"next OR", 0, ""},
		step{"AFG revenue 0 keep", 0, "R0c14 340"},
		step{"AFG done", 0, "the game ends"},
	)
	if !g.svc.GetState().GameOver {
		t.Errorf("the game goes on, want it over: the AFG reached 377 and has operated")
	}
}

// TestKnownIssue_1849PresidentSale: 9.5 (1849-web.txt:275) "To relinquish the
// presidency, the president announces the sale of their stock, exchanges the
// president's certificate with the new president, and then places the ordinary
// certificates in the bank pool."
//
// The exchange comes before the sale, so the outgoing president sells the 10%
// certificates received for the president's. The tracker looks at the
// certificates before the exchange and refuses such a sale (rules_1849.go,
// saleRestrictions1849).
func TestKnownIssue_1849PresidentSale(t *testing.T) {
	t.Skip("known issue: 1849 refuses a president's sale that needs the certificates received for the president's certificate")
	setup := func(t *testing.T, buys ...string) *fullGame {
		g := newFullGame(t, "1849", 7760)
		for _, player := range []string{"ANNA", "BRUNO", "CARLA"} {
			g.play(step{"player " + player + " 1000", -1000, ""})
		}
		g.play(step{"RCS par 68 ANNA", 130, ""})
		for _, player := range buys {
			g.play(step{player + " buys 1 RCS from RCS", 0, ""})
		}
		return g
	}
	expect := func(g *fullGame, president, shares string) {
		g.t.Helper()
		if got := g.svc.GetState().Companies["RCS"].President; got != president {
			g.t.Errorf("the president is %s, want %s", got, president)
		}
		got := g.holders("RCS")
		for owner, n := range parseHolders(g.t, shares) {
			if got[owner] != n {
				g.t.Errorf("%s holds %d shares, want %d", owner, got[owner], n)
			}
		}
	}
	t.Run("three of four shares in one sale", func(t *testing.T) {
		g := setup(t, "ANNA", "ANNA", "BRUNO", "BRUNO", "BRUNO")
		g.play(
			step{"next OR", 0, "the treasury has shares: 68"},
			step{"RCS done", 0, "59"},
			step{"next SR", 0, ""},
			// Anna (president's + 2) gets two of Bruno's three 10% certificates and sells
			// three of her four, all at 59. Selling 2 and then 1 brings less.
			step{"ANNA sells 3 RCS", -3 * 59, "R4c1 -> R7c1"},
		)
		expect(g, "BRUNO", "BRUNO 3, ANNA 1, POOL 3, RCS 3")
	})
	t.Run("president with the last certificate", func(t *testing.T) {
		g := setup(t, "ANNA", "ANNA", "BRUNO", "BRUNO", "CARLA", "CARLA")
		g.play(
			step{"ANNA buys 2 RCS from RCS", 0, "the last certificate: 60%"},
			step{"next OR", 0, "71"},
			step{"RCS done", 0, "62"},
			step{"next SR", 0, ""},
			step{"ANNA sells 2 RCS", -2 * 62, "both 10% certificates; R3c1 -> R5c1 54"},
			step{"BRUNO buys 1 RCS from POOL", 54, ""},
			step{"BRUNO buys 1 RCS from POOL", 54, "4 shares like Anna"},
			step{"next OR", 0, "9.7 held entirely by players: one row up"},
			step{"RCS done", 0, ""},
			step{"next SR", 0, ""},
		)
		price := g.svc.GetState().Companies["RCS"].Value
		// Anna gets two 10% certificates from Bruno and sells one of them.
		g.play(step{"ANNA sells 1 RCS", -price, "3 against 4"})
		expect(g, "BRUNO", "BRUNO 4, ANNA 3, CARLA 2, POOL 1")
		g.lastCert("RCS", "ANNA")
	})
}
