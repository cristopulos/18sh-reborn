package application_test

import (
	"slices"
	"strings"
	"testing"
)

// Full game of 1860: Railways on the Isle of Wight.
//
// The names in brackets are headings of the rulebook, third edition. The market
// is one row here; the printed chart puts neighbouring cells on different tiers.
// A sale moves the token one cell left per share, no dividend two cells left, a
// dividend two cells right for each time it covers the price, at most four times:
//
//	0 7 14 20 26 31 36 40 44 47 50 52 54 56 58 60 62 65 68 71 74 78 82 86 90 95
//	100 105 110 116 122 128 134 142 150 158 166 174 182 191 200 210 220 ... 340
//
// The bank column holds the money of the players only: company credits are not
// part of the bank (The End of the Game). Track, bases and routes are not in the
// tracker, so the revenues are chosen, in steps a train of that size can earn.

// trainsOf checks the trains of every company, "C&N 2+1 2+1, IOW -".
func (g *fullGame) trainsOf(want string) {
	g.t.Helper()
	for _, item := range strings.Split(want, ", ") {
		words := strings.Fields(item)
		trains := slices.DeleteFunc(words[1:], func(w string) bool { return w == "-" })
		if c := g.svc.GetState().Companies[words[0]]; !slices.Equal(c.Trains, trains) {
			g.t.Errorf("%s: %s has %v, want %v", roundName(g.svc.GetState()), words[0], c.Trains, trains)
		}
	}
}

// TestFullGame1860 plays a three-player game from the opening auction through
// all eight phases to the last railway. It covers four exchanges, Fishbourne,
// changes of director, insolvent companies that lease trains, a receivership
// that ends with a new director, the Southern Railway, nationalisation in the
// middle of a set and three rounds of closures.
func TestFullGame1860(t *testing.T) {
	g := newFullGame(t, "1860", 10000)

	g.play(
		step{"player ADA 670", -670, "[Starting Money] 3 players, 670; seating Ada, Ben, Cleo"},
		step{"player BEN 670", -670, ""},
		step{"player CLEO 670", -670, ""},
		// --- [Private Companies and the Initial Auction] ---
		step{"buy RYDE ADA 140", 140, "130 and a bid of 10: Ada 530"},
		step{"C&N par 100 BEN bid 5", 205, "2 x 100 and 5: Ben 465"},
		step{"buy COWES CLEO", 90, "nobody bids: Cleo 580"},
		step{"IOW par 82 ADA", 164, "Ada 366"},
		step{"buy YARMOUTH BEN 55", 55, "Ben 410"},
		step{"buy BRADING CLEO", 30, "Cleo 550, the most money: the priority deal"},
	)
	g.check(table{round: "SR 1", bank: 8674, limit: 21, priority: "CLEO",
		cash:  map[string]int{"ADA": 366, "BEN": 410, "CLEO": 550},
		certs: map[string]int{"ADA": 2, "BEN": 2, "CLEO": 2},
		corps: map[string]corp{
			"C&N": {price: 100, pres: "BEN", shares: "BEN 2, C&N 8"},
			"IOW": {price: 82, pres: "ADA", shares: "ADA 2, IOW 8"},
		}})

	g.play(
		step{"CLEO buys 1 C&N", 100, "450"},
		step{"ADA exchange RYDE", 0, "[Exchanging] no action: Ada has 3 IOW"},
		step{"ADA buys 1 IOW", 82, "284"},
		step{"BEN buys 1 C&N", 100, "310"},
		step{"CLEO exchange COWES", 0, "the C&N has 5 shares with players and floats: 1000"},
		step{"CLEO buys 1 IOW", 82, "368; the IOW floats: 820"},
		step{"ADA buys 1 IOW", 82, "202"},
		step{"BEN buys 1 C&N", 100, "210"},
	)
	g.refuse("CLEO buys 1 IWNJ", "layer 2 is closed")
	g.play(
		step{"CLEO pass", 0, ""}, step{"ADA pass", 0, ""}, step{"BEN pass", 0, "the deal is left of Ben"},
		step{"next OR", -15, "Yarmouth 10 to Ben (220), Brading 5 to Cleo (373)"},
	)
	g.check(table{round: "OR 1.1", bank: 9205, limit: 21, priority: "CLEO", order: "C&N IOW",
		cash:  map[string]int{"ADA": 202, "BEN": 220, "CLEO": 373},
		certs: map[string]int{"ADA": 4, "BEN": 4, "CLEO": 4},
		corps: map[string]corp{
			"C&N": {cash: 1000, price: 100, pres: "BEN", shares: "BEN 4, CLEO 2, C&N 4"},
			"IOW": {cash: 820, price: 82, pres: "ADA", shares: "ADA 5, CLEO 1, IOW 4"},
		}})
	g.play(
		step{"C&N train 2+1", 0, "no run: 100 -> 90; 750"},
		step{"C&N train 2+1", 0, "500"},
		step{"C&N done", 0, ""},
		step{"IOW train 2+1", 0, "82 -> 74; 570"},
		step{"IOW train 2+1", 0, "320"},
		step{"IOW done", 0, ""},

		// --- Stock round 2: a company of layer 1 has operated ---
		step{"next SR", 0, ""},
		step{"FYN par 62 CLEO", 124, "249"},
		step{"ADA buys 1 FYN", 62, "140"},
		step{"BEN exchange YARMOUTH", 0, "4 shares are sold"},
		step{"BEN buys 1 FYN", 62, "158; floats: 620"},
		step{"CLEO pass", 0, ""}, step{"ADA pass", 0, ""}, step{"BEN pass", 0, ""},

		step{"next OR", -5, "Cleo 254"},
		step{"C&N revenue 120 dividend", -72, "12 each: Ben 48 (206), Cleo 24 (278); 120 >= 90: 100"},
		step{"C&N train 2+1", 0, "the last one: 250"},
		step{"C&N done", 0, ""},
		step{"IOW revenue 80 dividend", -48, "Ada 40 (180), Cleo 8 (286); 74 -> 82"},
		step{"IOW train 3+2", 0, "phase 3; 20 left"},
		step{"IOW done", 0, ""},
		step{"FYN train 3+2", 0, "62 -> 58"},
		step{"FYN train 3+2", 0, "20 left"},
		step{"FYN done", 0, ""},
	)
	g.trainsOf("C&N 2+1 2+1 2+1, IOW 2+1 2+1 3+2, FYN 3+2 3+2")

	g.play(
		// --- Stock round 3: layer 3 ---
		step{"next SR", 0, "one operating round: the set was fixed in phase 2"},
		step{"BHI&R par 58 CLEO", 116, "170"},
		step{"ADA buys 1 BHI&R", 58, "122"},
		step{"BEN buys 1 BHI&R", 58, "148"},
		step{"CLEO exchange BRADING", 0, "5 shares: floats, 580"},
		step{"CLEO buys 1 C&N", 100, "70; Cleo 3, Ben 4"},
		step{"ADA pass", 0, ""}, step{"BEN pass", 0, ""}, step{"CLEO pass", 0, ""},
		step{"next OR", 0, "no private company is left"},
	)
	g.check(table{round: "OR 3.1", bank: 9660, limit: 21, priority: "ADA", order: "C&N IOW FYN BHI&R",
		cash:  map[string]int{"ADA": 122, "BEN": 148, "CLEO": 70},
		certs: map[string]int{"ADA": 6, "BEN": 6, "CLEO": 7},
		corps: map[string]corp{
			"C&N":   {cash: 250, price: 100, pres: "BEN", shares: "BEN 4, CLEO 3, C&N 3"},
			"IOW":   {cash: 20, price: 82, pres: "ADA", shares: "ADA 5, CLEO 1, IOW 4"},
			"FYN":   {cash: 20, price: 58, pres: "CLEO", shares: "CLEO 2, BEN 2, ADA 1, FYN 5"},
			"BHI&R": {cash: 580, price: 58, pres: "CLEO", shares: "CLEO 3, ADA 1, BEN 1, BHI&R 5"},
		}})

	g.play(
		step{"C&N revenue 200 dividend", -140, "Ben 80 (228), Cleo 60 (130); 200 = 2 x 100: 122"},
		step{"C&N done", 0, ""},
		step{"IOW revenue 200 keep subsidy 10", 0, "230; 82 -> 74"},
		step{"IOW done", 0, ""},
		step{"FYN revenue 160 dividend subsidy 20", -80, "Cleo 32 (162), Ada 16 (138), Ben 32 (260); 2 x 58: 68; 40"},
		step{"FYN done", 0, ""},
		step{"BHI&R train 3+2", 0, "58 -> 54; 280"},
		step{"BHI&R done", 0, ""},

		step{"next OR", 0, "the second round of the set"},
		step{"C&N revenue 240 keep", 0, "490; 122 -> 110"},
		step{"C&N train 4+2", 0, "phase 4: the 2+1 trains rust; 140"},
		step{"C&N done", 0, ""},
		step{"IOW revenue 120 dividend", -72, "Ada 60 (198), Cleo 12 (174); 82"},
		step{"IOW done", 0, ""},
		step{"FYN revenue 160 dividend", -80, "Cleo 206, Ada 214, Ben 292; 2 x 68: 82"},
		step{"FYN done", 0, ""},
		step{"BHI&R revenue 100 dividend", -50, "Cleo 30 (236), Ada 10 (224), Ben 10 (302); 58"},
		step{"BHI&R done", 0, ""},
	)
	g.trainsOf("C&N 4+2, IOW 3+2, FYN 3+2 3+2, BHI&R 3+2")
	g.saveAndLoad()

	g.play(
		// --- Stock round 4: layer 4 ---
		step{"next SR", 0, ""},
		step{"NGSTL par 62 ADA", 124, "100"},
		step{"BEN sells 2 C&N", -220, "2 x 110: 522; 110 -> 100; Cleo has 3 and is the director"},
	)
	g.refuse("BEN buys 1 C&N", "[Buying and Selling] sold in this round")
	g.play(
		step{"S&C par 54 BEN", 108, "414"},
		step{"CLEO buys 1 NGSTL", 62, "174"},
		step{"ADA buys 1 NGSTL", 62, "38"},
		step{"BEN buys 1 S&C", 54, "360"},
		step{"CLEO buys 1 S&C", 54, "120"},
		step{"ADA pass", 0, ""},
		step{"BEN buys 1 S&C", 54, "306; floats: 540"},
		step{"CLEO buys 1 NGSTL", 62, "58; floats: 620"},
		step{"ADA pass", 0, ""},
		step{"BEN buys 1 FYN", 62, "244; 3 against 2: Ben is the director"},
		step{"CLEO pass", 0, ""}, step{"ADA pass", 0, ""},
		step{"BEN buys 1 FYN", 62, "182"},
		step{"CLEO pass", 0, ""}, step{"ADA pass", 0, ""}, step{"BEN pass", 0, ""},
		step{"next OR", 0, ""},
	)
	g.check(table{round: "OR 4.1", bank: 9722, limit: 21, priority: "CLEO", order: "C&N IOW FYN NGSTL BHI&R S&C",
		cash:  map[string]int{"ADA": 38, "BEN": 182, "CLEO": 58},
		certs: map[string]int{"ADA": 4 + 1 + 1 + 2, "BEN": 2 + 3 + 1 + 3, "CLEO": 2 + 1 + 2 + 2 + 2 + 1},
		corps: map[string]corp{
			"C&N":   {cash: 140, price: 100, pres: "CLEO", shares: "BEN 2, CLEO 3, C&N 3, POOL 2"},
			"IOW":   {cash: 230, price: 82, pres: "ADA", shares: "ADA 5, CLEO 1, IOW 4"},
			"FYN":   {cash: 40, price: 82, pres: "BEN", shares: "CLEO 2, BEN 4, ADA 1, FYN 3"},
			"BHI&R": {cash: 280, price: 58, pres: "CLEO", shares: "CLEO 3, ADA 1, BEN 1, BHI&R 5"},
			"NGSTL": {cash: 620, price: 62, pres: "ADA", shares: "ADA 3, CLEO 2, NGSTL 5"},
			"S&C":   {cash: 540, price: 54, pres: "BEN", shares: "BEN 4, CLEO 1, S&C 5"},
		}})

	g.play(
		step{"C&N revenue 220 dividend subsidy 10", -110, "Ben 44 (226), Cleo 66 (124), nothing for the pool; 2 x 100: 122; 150"},
		step{"C&N done", 0, ""},
		step{"IOW revenue 130 keep", 0, "360; 82 -> 74"},
		step{"IOW train 4+2", 0, "10"},
		step{"IOW done", 0, ""},
		step{"FYN revenue 180 dividend", -126, "Cleo 36 (160), Ada 18 (56), Ben 72 (298); 2 x 82: 100"},
		step{"FYN done", 0, ""},
		step{"NGSTL train 4+2", 0, "62 -> 58; 270"},
		step{"NGSTL done", 0, ""},
		step{"BHI&R revenue 100 keep", 0, "380; 58 -> 54"},
		step{"BHI&R done", 0, ""},
		step{"S&C train 5+3", 0, "phase 5; 54 -> 50; 140"},
		step{"S&C done", 0, ""},

		step{"next OR", 0, ""},
		step{"C&N revenue 250 keep", 0, "400; 122 -> 110"},
		step{"C&N train 5+3", 0, "0"},
		step{"C&N done", 0, ""},
		step{"FYN revenue 200 dividend", -140, "Cleo 200, Ada 76, Ben 378; 2 x 100: 122"},
		step{"FYN done", 0, ""},
		step{"IOW revenue 240 dividend", -144, "Ada 120 (196), Cleo 24 (224); 3 x 74 = 222: 100"},
		step{"IOW done", 0, ""},
		step{"NGSTL revenue 150 keep", 0, "420; 58 -> 54"},
		step{"NGSTL done", 0, ""},
		step{"BHI&R revenue 120 keep", 0, "500; 54 -> 50"},
		step{"BHI&R train 6+3", 0, "phase 6: the 3+2 trains rust; 0"},
		step{"BHI&R done", 0, ""},
		step{"S&C revenue 200 dividend", -100, "Ben 80 (458), Cleo 20 (244); 4 x 50: 68"},
		step{"S&C done", 0, ""},
	)
	g.trainsOf("C&N 4+2 5+3, IOW 4+2, FYN -, BHI&R 6+3, NGSTL 4+2, S&C 5+3")

	g.play(
		// --- Stock round 5 ---
		step{"next SR", 0, ""},
		step{"CLEO buys 1 IOW", 82, "162"},
		step{"ADA buys 1 IOW", 82, "114"},
		step{"buy FISHBOURNE BEN", 200, "[The Fishbourne Ferry Company] 258"},
		step{"VY&SC par 54 CLEO", 108, "54"},
		step{"ADA buys 1 VY&SC", 54, "60"},
		step{"BEN buys 1 VY&SC", 54, "204"},
		step{"CLEO pass", 0, ""},
		step{"ADA buys 1 VY&SC", 54, "6; floats: 540"},
		step{"BEN sells 1 FYN", -61, "no train: half of 122; 265; 122 -> 116"},
		step{"BEN buys 1 BHI&R", 58, "207"},
		step{"CLEO pass", 0, ""}, step{"ADA pass", 0, ""}, step{"BEN pass", 0, ""},
		step{"next OR", -25, "Fishbourne: Ben 232"},
	)
	g.check(table{round: "OR 5.1", bank: 9708, limit: 21, priority: "CLEO", order: "FYN C&N IOW S&C NGSTL VY&SC BHI&R",
		cash:  map[string]int{"ADA": 6, "BEN": 232, "CLEO": 54},
		certs: map[string]int{"ADA": 5 + 1 + 1 + 2 + 2, "BEN": 2 + 2 + 2 + 3 + 1 + 1, "CLEO": 2 + 2 + 2 + 2 + 2 + 1 + 1},
		corps: map[string]corp{
			"C&N":   {cash: 0, price: 110, pres: "CLEO", shares: "BEN 2, CLEO 3, C&N 3, POOL 2"},
			"IOW":   {cash: 10, price: 100, pres: "ADA", shares: "ADA 6, CLEO 2, IOW 2"},
			"FYN":   {cash: 40, price: 116, pres: "BEN", shares: "CLEO 2, BEN 3, ADA 1, POOL 1, FYN 3"},
			"BHI&R": {cash: 0, price: 50, pres: "CLEO", shares: "CLEO 3, ADA 1, BEN 2, BHI&R 4"},
			"NGSTL": {cash: 420, price: 54, pres: "ADA", shares: "ADA 3, CLEO 2, NGSTL 5"},
			"S&C":   {cash: 140, price: 68, pres: "BEN", shares: "BEN 4, CLEO 1, S&C 5"},
			"VY&SC": {cash: 540, price: 54, pres: "CLEO", shares: "CLEO 2, ADA 2, BEN 1, VY&SC 5"},
		}})

	g.play(
		step{"FYN done", 0, "no train and 40: insolvent; 116 -> 105"},
		step{"C&N revenue 300 dividend", -150, "Ben 60 (292), Cleo 90 (144); 2 x 110: 134"},
		step{"C&N done", 0, ""},
		step{"IOW revenue 160 dividend", -128, "Ada 96 (102), Cleo 32 (176); 110"},
		step{"IOW done", 0, ""},
		step{"S&C revenue 220 keep", 0, "360; 68 -> 62"},
		step{"S&C done", 0, ""},
		step{"NGSTL revenue 160 keep", 0, "580; 54 -> 50"},
		step{"NGSTL train 6+3", 0, "80"},
		step{"NGSTL done", 0, ""},
		step{"VY&SC done", 0, "540 and the next train costs 600: insolvent; 54 -> 50"},
		step{"BHI&R revenue 200 dividend", -120, "Cleo 60 (236), Ada 20 (122), Ben 40 (332); 4 x 50: 68"},
		step{"BHI&R done", 0, ""},

		step{"next OR", -25, "Ben 357"},
		step{"C&N revenue 320 keep", 0, "320; 134 -> 122"},
		step{"C&N done", 0, ""},
		step{"IOW revenue 170 dividend", -136, "Ada 102 (224), Cleo 34 (270); 122, under the C&N"},
		step{"IOW done", 0, ""},
	)
	g.refuse("FYN revenue 200 keep", "[Insolvency] a leased 7+4 earns 40 + 7 x 20 = 180 at the most")
	g.refuse("FYN revenue 120 dividend", "[Insolvency] revenue is retained")
	g.play(
		step{"FYN revenue 120 keep", 0, "40 + 4 x 20; 160; 105 -> 95"},
		step{"FYN done", 0, ""},
		step{"BHI&R revenue 210 dividend", -126, "Cleo 63 (333), Ada 21 (245), Ben 42 (399); 3 x 68 = 204: 90"},
		step{"BHI&R done", 0, ""},
		step{"S&C revenue 240 keep", 0, "600; 62 -> 58"},
		step{"S&C train 7+4", 0, "phase 7: the 4+2 trains rust; 0"},
		step{"S&C done", 0, ""},
		step{"NGSTL revenue 200 dividend", -100, "Ada 60 (305), Cleo 40 (373); 4 x 50: 68"},
		step{"NGSTL done", 0, ""},
		step{"VY&SC revenue 100 keep", 0, "40 + 3 x 20; 640; 50 -> 44"},
		step{"VY&SC done", 0, ""},
	)
	g.trainsOf("C&N 5+3, IOW -, FYN -, BHI&R 6+3, NGSTL 6+3, S&C 5+3 7+4, VY&SC -")

	g.play(
		step{"next OR", -25, "Ben 424"},
		step{"C&N revenue 280 keep", 0, "600; 122 -> 110"},
		step{"C&N done", 0, ""},
		step{"IOW done", 0, "insolvent; 122 -> 110"},
		step{"FYN revenue 120 keep", 0, "280; 95 -> 86"},
		step{"FYN done", 0, ""},
		step{"BHI&R revenue 200 dividend", -120, "Cleo 433, Ada 325, Ben 464; 2 x 90: 110"},
		step{"BHI&R done", 0, ""},
		step{"NGSTL revenue 200 dividend", -100, "Ada 385, Cleo 473; 2 x 68: 82"},
		step{"NGSTL done", 0, ""},
		step{"S&C revenue 360 dividend", -180, "Ben 144 (608), Cleo 36 (509); more than 4 x 58: 82"},
		step{"S&C done", 0, ""},
		step{"VY&SC revenue 100 keep", 0, "740; 44 -> 36"},
	)
	g.refuse("VY&SC done", "[Insolvency] it can pay for a train and must buy it")
	g.play(
		step{"VY&SC train 8+4", 0, "phase 8: the 5+3 trains rust; 40; solvent"},
		step{"VY&SC done", 0, ""},

		// --- Stock round 6: no certificate limit, sales do not lower prices ---
		step{"next SR", 0, ""},
		step{"CLEO buys 1 NGSTL", 62, "447"},
		step{"ADA buys 1 NGSTL", 62, "323"},
		step{"BEN sells 4 S&C", -328, "936; Cleo has only 1: receivership"},
		step{"BEN buys 1 VY&SC", 54, "882"},
		step{"CLEO pass", 0, ""}, step{"ADA pass", 0, ""},
		step{"BEN buys 1 VY&SC", 54, "828; Ben 3 is the director"},
		step{"CLEO pass", 0, ""}, step{"ADA pass", 0, ""}, step{"BEN pass", 0, ""},
		step{"next OR", -25, "853"},
	)
	g.check(table{round: "OR 6.1", bank: 8377, limit: 0, priority: "CLEO", order: "C&N IOW BHI&R FYN NGSTL S&C VY&SC",
		cash:  map[string]int{"ADA": 323, "BEN": 853, "CLEO": 447},
		certs: map[string]int{"ADA": 5 + 1 + 1 + 3 + 2, "BEN": 2 + 2 + 2 + 2 + 1, "CLEO": 2 + 2 + 2 + 2 + 3 + 1 + 2},
		corps: map[string]corp{
			"C&N":   {cash: 600, price: 110, pres: "CLEO", shares: "BEN 2, CLEO 3, C&N 3, POOL 2"},
			"IOW":   {cash: 10, price: 110, pres: "ADA", shares: "ADA 6, CLEO 2, IOW 2"},
			"FYN":   {cash: 280, price: 86, pres: "BEN", shares: "CLEO 2, BEN 3, ADA 1, POOL 1, FYN 3"},
			"BHI&R": {cash: 0, price: 110, pres: "CLEO", shares: "CLEO 3, ADA 1, BEN 2, BHI&R 4"},
			"NGSTL": {cash: 80, price: 82, pres: "ADA", shares: "ADA 4, CLEO 3, NGSTL 3"},
			"S&C":   {cash: 0, price: 82, pres: "", shares: "POOL 4, CLEO 1, S&C 5"},
			"VY&SC": {cash: 40, price: 36, pres: "BEN", shares: "CLEO 2, ADA 2, BEN 3, VY&SC 3"},
		}})
	g.trainsOf("C&N -, IOW -, FYN -, BHI&R 6+3, NGSTL 6+3, S&C 7+4, VY&SC 8+4")

	g.play(
		step{"C&N done", 0, "600 and the 9+5 costs 800: insolvent; 110 -> 100"},
		step{"IOW revenue 140 keep", 0, "150; 110 -> 100"},
		step{"IOW done", 0, ""},
		step{"BHI&R revenue 240 dividend", -144, "Cleo 72 (519), Ada 24 (347), Ben 48 (901); 2 x 110: 134"},
		step{"BHI&R done", 0, ""},
		step{"FYN revenue 140 keep", 0, "420; 86 -> 78"},
		step{"FYN done", 0, ""},
		step{"NGSTL revenue 240 keep", 0, "320; 82 -> 74"},
		step{"NGSTL done", 0, ""},
	)
	g.refuse("S&C revenue 260 dividend", "[Companies in Receivership] revenue is retained")
	g.play(
		step{"S&C revenue 260 keep", 0, "260; 82 -> 74"},
		step{"S&C done", 0, ""},
		step{"VY&SC revenue 300 dividend", -210, "Cleo 60 (579), Ada 60 (407), Ben 90 (991); 4 x 36: 58"},
		step{"VY&SC done", 0, ""},

		step{"next OR", -25, "1016"},
		step{"BHI&R revenue 240 dividend", -144, "Cleo 651, Ada 431, Ben 1064; 150"},
		step{"BHI&R done", 0, ""},
	)
	g.refuse("C&N revenue 240 keep", "[Insolvency] a leased 9+5 earns 40 + 9 x 20 = 220 at the most")
	g.play(
		step{"C&N revenue 220 keep", 0, "820; 100 -> 90"},
		step{"C&N train 9+5", 0, "phase 9, the Southern Railway; 20"},
		step{"C&N done", 0, ""},
		step{"IOW revenue 140 keep", 0, "290; 100 -> 90"},
		step{"IOW done", 0, ""},
		step{"FYN revenue 140 keep", 0, "560; 78 -> 71"},
		step{"FYN done", 0, ""},
		step{"NGSTL revenue 240 keep", 0, "560; 74 -> 68"},
		step{"NGSTL done", 0, ""},
		step{"S&C revenue 260 keep", 0, "520; 74 -> 68"},
		step{"S&C done", 0, ""},
		step{"VY&SC revenue 300 dividend", -210, "Cleo 711, Ada 491, Ben 1154; 4 x 58 = 232: 82"},
		step{"VY&SC done", 0, ""},

		step{"next OR", -25, "1179; the IOW and the FYN have no train: no nationalisation"},
		step{"BHI&R revenue 240 dividend", -144, "Cleo 783, Ada 515, Ben 1227; 166"},
		step{"BHI&R done", 0, ""},
		step{"C&N revenue 300 dividend", -150, "Ben 1287, Cleo 873; 3 x 90: 122"},
		step{"C&N done", 0, ""},
		step{"IOW revenue 220 keep", 0, "510; 90 -> 82"},
		step{"IOW done", 0, ""},
		step{"VY&SC revenue 300 dividend", -210, "Cleo 933, Ada 575, Ben 1377; 3 x 82 = 246: 110"},
		step{"VY&SC done", 0, ""},
		step{"FYN revenue 220 keep", 0, "780; 71 -> 65"},
		step{"FYN done", 0, ""},
		step{"NGSTL revenue 240 keep subsidy 0", 0, "800; 68 -> 62"},
		step{"NGSTL train 9+5", 0, "0"},
		step{"NGSTL done", 0, ""},
		step{"S&C revenue 260 keep", 0, "780; 68 -> 62"},
	)
	g.refuse("S&C train 9+5", "[Companies in Receivership] it has a train and 780")
	g.play(
		step{"S&C done", 0, ""},

		// --- Stock round 7: no more track, no more halts ---
		step{"next SR", 0, ""},
		step{"CLEO buys 1 S&C from IPO", 54, "879; the second share: Cleo takes the director's certificate"},
		step{"ADA buys 1 BHI&R", 58, "517"},
		step{"BEN buys 1 BHI&R", 58, "1319"},
		step{"CLEO buys 1 BHI&R", 58, "821"},
		step{"ADA pass", 0, ""},
		step{"BEN buys 1 C&N from IPO", 100, "1219; in the pool it costs 122"},
		step{"CLEO pass", 0, ""}, step{"ADA pass", 0, ""}, step{"BEN pass", 0, ""},
		step{"next OR", -25, "1244"},
	)
	g.check(table{round: "OR 7.1", bank: 7418, limit: 0, priority: "CLEO", order: "BHI&R C&N VY&SC IOW FYN NGSTL S&C",
		cash:  map[string]int{"ADA": 517, "BEN": 1244, "CLEO": 821},
		certs: map[string]int{"ADA": 5 + 1 + 2 + 3 + 2, "BEN": 3 + 2 + 3 + 2 + 1, "CLEO": 2 + 2 + 2 + 3 + 3 + 1 + 2},
		corps: map[string]corp{
			"C&N":   {cash: 20, price: 122, pres: "CLEO", shares: "BEN 3, CLEO 3, C&N 2, POOL 2"},
			"IOW":   {cash: 510, price: 82, pres: "ADA", shares: "ADA 6, CLEO 2, IOW 2"},
			"FYN":   {cash: 780, price: 65, pres: "BEN", shares: "CLEO 2, BEN 3, ADA 1, POOL 1, FYN 3"},
			"BHI&R": {cash: 0, price: 166, pres: "CLEO", shares: "CLEO 4, ADA 2, BEN 3, BHI&R 1"},
			"NGSTL": {cash: 0, price: 62, pres: "ADA", shares: "ADA 4, CLEO 3, NGSTL 3"},
			"S&C":   {cash: 780, price: 62, pres: "CLEO", shares: "POOL 4, CLEO 2, S&C 4"},
			"VY&SC": {cash: 40, price: 110, pres: "BEN", shares: "CLEO 2, ADA 2, BEN 3, VY&SC 3"},
		}})
	g.refuse("BHI&R revenue 240 dividend subsidy 10", "[Formation of the Southern Railway] halts no longer count")

	g.play(
		step{"BHI&R revenue 240 dividend", -216, "Cleo 96 (917), Ada 48 (565), Ben 72 (1316); 182"},
		step{"BHI&R done", 0, ""},
		step{"C&N revenue 300 dividend", -180, "Ben 1406, Cleo 1007; 2 x 122: 150"},
		step{"C&N done", 0, ""},
		step{"VY&SC revenue 300 dividend", -210, "Cleo 1067, Ada 625, Ben 1496; 2 x 110: 134"},
		step{"VY&SC done", 0, ""},
		step{"IOW revenue 220 keep", 0, "730; 82 -> 74"},
		step{"IOW done", 0, ""},
		step{"FYN revenue 220 keep", 0, "1000; 65 -> 60"},
		step{"FYN train 9+5", 0, "200; solvent"},
		step{"FYN done", 0, ""},
		step{"NGSTL revenue 400 dividend", -280, "Ada 160 (785), Cleo 120 (1187); 90"},
		step{"NGSTL done", 0, ""},
		step{"S&C revenue 260 dividend", -52, "Cleo 1239; 4 x 62 = 248: 90"},
		step{"S&C done", 0, ""},

		step{"next OR", -25, "1521; the IOW has no train"},
		step{"BHI&R revenue 240 dividend", -216, "Cleo 1335, Ada 833, Ben 1593; 200"},
		step{"BHI&R done", 0, ""},
		step{"C&N revenue 300 dividend", -180, "Ben 1683, Cleo 1425; 2 x 150: 182"},
		step{"C&N done", 0, ""},
		step{"VY&SC revenue 300 dividend", -210, "Cleo 1485, Ada 893, Ben 1773; 2 x 134 = 268: 166"},
		step{"VY&SC done", 0, ""},
		step{"NGSTL revenue 400 dividend", -280, "Ada 1053, Cleo 1605; 4 x 90: 134"},
		step{"NGSTL done", 0, ""},
		step{"S&C revenue 260 dividend", -52, "Cleo 1657; 2 x 90: 110"},
		step{"S&C done", 0, ""},
		step{"IOW revenue 220 keep", 0, "950; 74 -> 68"},
		step{"IOW train 9+5", 0, "150; solvent"},
		step{"IOW done", 0, ""},
		step{"FYN revenue 320 dividend", -192, "Ben 96 (1869), Cleo 64 (1721), Ada 32 (1085); 4 x 60: 86"},
		step{"FYN done", 0, ""},

		// --- [Nationalisation] every company has a director and a train ---
		step{"next OR", -25, "British Rail; Fishbourne still pays: Ben 1894"},
	)
	if !g.svc.GetState().Nationalised {
		t.Fatal("the railways should be nationalised")
	}
	g.refuse("next SR", "no more stock rounds")
	g.refuse("BHI&R revenue 200 keep", "companies may not retain revenue")
	g.play(
		step{"BHI&R revenue 200 dividend", -180, "Cleo 1801, Ada 1125, Ben 1954; 220"},
		step{"BHI&R done", 0, ""},
		step{"C&N revenue 280 dividend", -168, "Ben 2038, Cleo 1885; 200"},
		step{"C&N done", 0, ""},
		step{"VY&SC revenue 260 dividend", -182, "Cleo 1937, Ada 1177, Ben 2116; 182"},
		step{"VY&SC done", 0, ""},
		step{"NGSTL revenue 360 dividend", -252, "Ada 1321, Cleo 2045; 2 x 134 = 268: 166"},
		step{"NGSTL done", 0, ""},
		step{"S&C revenue 240 dividend", -48, "Cleo 2093; 2 x 110: 134"},
		step{"S&C done", 0, ""},
		step{"FYN revenue 300 dividend", -180, "Ben 2206, Cleo 2153, Ada 1351; 3 x 86 = 258: 116"},
		step{"FYN done", 0, ""},
		step{"IOW revenue 320 dividend", -256, "Ada 192 (1543), Cleo 64 (2217); 4 x 68 = 272: 100"},
		step{"IOW done", 0, ""},

		step{"next OR", -25, "the BHI&R (200) and the S&C (240) close; Ben 2231"},
	)
	g.check(table{round: "OR 7.4", bank: 4009, limit: 0, priority: "CLEO", order: "C&N VY&SC NGSTL FYN IOW",
		cash:  map[string]int{"ADA": 1543, "BEN": 2231, "CLEO": 2217},
		certs: map[string]int{"ADA": 13, "BEN": 11, "CLEO": 15},
		corps: map[string]corp{
			"C&N":   {cash: 20, price: 200, pres: "CLEO", shares: "BEN 3, CLEO 3, C&N 2, POOL 2"},
			"IOW":   {cash: 150, price: 100, pres: "ADA", shares: "ADA 6, CLEO 2, IOW 2"},
			"FYN":   {cash: 200, price: 116, pres: "BEN", shares: "CLEO 2, BEN 3, ADA 1, POOL 1, FYN 3"},
			"BHI&R": {cash: 0, price: 220, pres: "CLEO", shares: "CLEO 4, ADA 2, BEN 3, BHI&R 1", status: "NATIONALISED"},
			"NGSTL": {cash: 0, price: 166, pres: "ADA", shares: "ADA 4, CLEO 3, NGSTL 3"},
			"S&C":   {cash: 780, price: 134, pres: "CLEO", shares: "POOL 4, CLEO 2, S&C 4", status: "NATIONALISED"},
			"VY&SC": {cash: 40, price: 182, pres: "BEN", shares: "CLEO 2, ADA 2, BEN 3, VY&SC 3"},
		}})
	g.refuse("S&C revenue 240 dividend", "it has ceased to operate")

	g.play(
		step{"C&N revenue 280 dividend", -168, "Ben 2315, Cleo 2301; 220"},
		step{"C&N done", 0, ""},
		step{"VY&SC revenue 260 dividend", -182, "Cleo 2353, Ada 1595, Ben 2393; 200"},
		step{"VY&SC done", 0, ""},
		step{"NGSTL revenue 360 dividend", -252, "Ada 1739, Cleo 2461; 2 x 166 = 332: 200"},
		step{"NGSTL done", 0, ""},
		step{"FYN revenue 300 dividend", -180, "Ben 2483, Cleo 2521, Ada 1769; 2 x 116: 142"},
		step{"FYN done", 0, ""},
		step{"IOW revenue 320 dividend", -256, "Ada 1961, Cleo 2585; 3 x 100: 134"},
		step{"IOW done", 0, ""},
		step{"next OR", -25, "the VY&SC (260) and the C&N (280) close; Ben 2508"},

		step{"NGSTL revenue 360 dividend", -252, "Ada 2105, Cleo 2693; 220"},
		step{"NGSTL done", 0, ""},
		step{"FYN revenue 300 dividend", -180, "Ben 2598, Cleo 2753, Ada 2135; 2 x 142 = 284: 174"},
		step{"FYN done", 0, ""},
		step{"IOW revenue 320 dividend", -256, "Ada 2327, Cleo 2817; 2 x 134 = 268: 166"},
		step{"IOW done", 0, ""},
		step{"next OR", -25, "the FYN (300) and the IOW (320) close; Ben 2623"},

		step{"NGSTL revenue 360 dividend", -252, "the last run: Ada 2471, Cleo 2925; 240"},
		step{"NGSTL done", 0, ""},
		step{"next OR", 0, "one railway was left: the game is over"},
	)

	// Prices: C&N 220, IOW 166, FYN 174, BHI&R 220, NGStL 240, S&C 134, VY&SC 200.
	// Ada:  2471 + 6 x 166 + 174 + 2 x 220 + 4 x 240 + 2 x 200           = 5441
	// Ben:  2623 + 3 x 220 + 3 x 174 + 3 x 220 + 3 x 200 + Fishbourne 200 = 5265
	// Cleo: 2925 + 3 x 220 + 2 x 166 + 2 x 174 + 4 x 220 + 3 x 240
	//       + 2 x 134 + 2 x 200                                           = 6533
	st := g.svc.GetState()
	if !st.GameOver {
		t.Fatal("the game should be over")
	}
	for name, want := range map[string]int{"ADA": 5441, "BEN": 5265, "CLEO": 6533} {
		if got := st.FinalScores[name]; got != want {
			t.Errorf("%s scores %d, want %d", name, got, want)
		}
	}
	g.finish()
}
