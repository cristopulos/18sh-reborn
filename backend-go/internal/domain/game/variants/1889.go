// internal/domain/game/variants/1889.go
package variants

import "18sh-backend/internal/domain/game"

// DefaultPrivates1889 returns the 1889 Shikkoku private companies.
//
// Source: 1889-constants.md. Abilities (ER green tile, DR↔IR exchange, SMR
// mountain discount, MF port tile, TR home blocking, UTF never-close) are
// recorded as printed notes only — the tracker does not implement abilities.
//
// The TR private and the TR corporation share the printed ticker, so the
// private carries the namespaced internal ID "TR-PRIV".
func DefaultPrivates1889() []*game.PrivateCompany {
	return []*game.PrivateCompany{
		{ID: "TR-PRIV", Name: "TR", FullName: "Takamatsu E-Railroad", FaceValue: 20, Revenue: 5},
		{ID: "MF", Name: "MF", FullName: "Mitsubishi Ferry", FaceValue: 30, Revenue: 5},
		{ID: "ER", Name: "ER", FullName: "Ehime Railway", FaceValue: 40, Revenue: 10},
		{ID: "SMR", Name: "SMR", FullName: "Sumitomo Mines Railway", FaceValue: 50, Revenue: 15},
		{ID: "DR", Name: "DR", FullName: "Dougo Railway", FaceValue: 60, Revenue: 15},
		{ID: "SIR", Name: "SIR", FullName: "South Iyo Railway", FaceValue: 80, Revenue: 20},
		{ID: "UTF", Name: "UTF", FullName: "Uno-Takamatsu Ferry", FaceValue: 150, Revenue: 30},
	}
}

// Privates1889ForPlayers applies the 1889 composition by player count:
// 2p = drop SIR (and UTF, whose min_players is 4) → 5 privates;
// 3p = drop UTF (min_players 4) → 6 privates; 4–6p = all 7.
func Privates1889ForPlayers(players int) []*game.PrivateCompany {
	all := DefaultPrivates1889()
	out := make([]*game.PrivateCompany, 0, len(all))
	for _, private := range all {
		if private.Name == "UTF" && players > 0 && players < 4 {
			continue
		}
		if private.Name == "SIR" && players == 2 {
			continue
		}
		out = append(out, private)
	}
	return out
}
