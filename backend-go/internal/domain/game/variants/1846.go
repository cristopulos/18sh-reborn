// internal/domain/game/variants/1846.go
package variants

import "18sh-backend/internal/domain/game"

// DefaultPrivates1846 returns the 1846 private companies in draft-price order.
//
// Source: 1830-1846-constants.md. The draft price is the FaceValue (what the
// winner pays); the minors (MS, BIG4) carry a treasury equal to their printed
// face value plus a 2-train, which the tracker cannot model — the treasury is
// recorded and the train is noted in the effect log.
func DefaultPrivates1846() []*game.PrivateCompany {
	return []*game.PrivateCompany{
		{Name: "MS", FullName: "Michigan Southern", FaceValue: 140, Revenue: 0, Treasury: 60},
		{Name: "BIG4", FullName: "Big 4", FaceValue: 100, Revenue: 0, Treasury: 40},
		{Name: "C&WI", FullName: "Chicago & Western Indiana", FaceValue: 60, Revenue: 10},
		{Name: "MAIL", FullName: "Mail Contract", FaceValue: 80, Revenue: 0},
		{Name: "TBC", FullName: "Tunnel Blasting Company", FaceValue: 60, Revenue: 20},
		{Name: "MPC", FullName: "Meat Packing Company", FaceValue: 60, Revenue: 15},
		{Name: "SC", FullName: "Steamboat Company", FaceValue: 40, Revenue: 10},
		{Name: "LSL", FaceValue: 40, Revenue: 15},
		{Name: "MC", FaceValue: 40, Revenue: 15},
		{Name: "O&I", FaceValue: 40, Revenue: 15},
		{Name: "BT", FaceValue: 40, Revenue: 10},
		{Name: "LM", FaceValue: 40, Revenue: 15},
	}
}
