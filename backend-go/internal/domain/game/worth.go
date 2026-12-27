package game

import "maps"

// Worths returns what every player would score if the game ended now: cash,
// plus shares at their scoring value, minus shares sold short, plus open
// privates where the variant's final scoring counts them. It is the only place
// that works this out: the final score and the net worth shown during the game
// both come from here.
func (s *State) Worths() map[string]int {
	rules := s.Rules()
	worths := make(map[string]int, len(s.Players))
	for name, player := range s.Players {
		worth := player.Cash - player.Penalty
		for _, share := range s.Shares {
			if comp := s.Companies[share.Company]; share.Owner == name && share.Count > 0 && comp != nil {
				value := comp.Value
				// 1862: trainless corporations' shares count at half price.
				if rules.Chartered.Enabled && comp.Trainless {
					value = EffectivePrice1862(comp.Value, true)
				}
				// 1860: half, rounded down for each share, without a train.
				if rules.Island.Enabled {
					value = s.SalePrice1860(comp.Name)
				}
				// 1849 rules v6 14.2: each share of a corporation with an
				// outstanding bond is worth L.100 less than the market value,
				// to a minimum of L.0 per share.
				if rules.Bonds.Enabled && comp.Loans > 0 && rules.Bonds.LiabilityPerShare > 0 {
					value = max(0, value-comp.Loans*rules.Bonds.LiabilityPerShare)
				}
				worth += share.Count * value
			}
		}
		for _, short := range s.Shorts {
			if comp := s.Companies[short.Company]; short.Owner == name && short.Count > 0 && comp != nil {
				worth -= short.Count * comp.Value
			}
		}
		for _, private := range s.Privates {
			// 18USA §16 and 1849 rules v6 section 13 do not score privates.
			if private.Owner != name || private.Closed || rules.MAEnabled || rules.LastCertificate {
				continue
			}
			// The 1846 minors (Michigan Southern, Big 4) score at their list
			// price, recorded as Treasury (60 and 40), not the draft face
			// value (140 and 100).
			if private.Treasury > 0 {
				worth += private.Treasury
			} else {
				worth += private.FaceValue
			}
		}
		// 1849 rules v6 section 13: the L.750 rescue penalty lowers the total
		// to a minimum of L.0.
		if rules.LastCertificate {
			worth = max(0, worth)
		}
		worths[name] = worth
	}
	return worths
}

// RefreshNetWorth recomputes the broadcast net worth. Once the game is over it
// is the final score.
func (s *State) RefreshNetWorth() {
	if s.GameOver && s.FinalScores != nil {
		s.NetWorth = maps.Clone(s.FinalScores)
		return
	}
	s.NetWorth = s.Worths()
}
