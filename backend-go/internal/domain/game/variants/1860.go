package variants

import "18sh-backend/internal/domain/game"

// Privates1860 returns the five 1860 ferry companies. Four are auctioned before
// the first stock round and may be exchanged for the reserved share of a
// company; Fishbourne is sold from the first 6+3 train on.
//
// The names follow the rulebook; the IDs are those of 18xx.games.
func Privates1860() []*game.PrivateCompany {
	return []*game.PrivateCompany{
		{ID: "BHC", Name: "BRADING", FullName: "Brading Harbour Company", FaceValue: 30, Revenue: 5, ExchangeFor: "BHI&R"},
		{ID: "YHC", Name: "YARMOUTH", FullName: "Yarmouth Port & Shipping Company", FaceValue: 50, Revenue: 10, ExchangeFor: "FYN"},
		{ID: "CMH", Name: "COWES", FullName: "Cowes Marina & Ferry Company", FaceValue: 90, Revenue: 20, ExchangeFor: "C&N"},
		{ID: "RPSC", Name: "RYDE", FullName: "Ryde Pier & Ferry Company", FaceValue: 130, Revenue: 30, ExchangeFor: "IOW"},
		{ID: "FFC", Name: "FISHBOURNE", FullName: "Fishbourne Ferry Company", FaceValue: 200, Revenue: 25},
	}
}
