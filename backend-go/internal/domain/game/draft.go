// internal/domain/game/draft.go
//
// 1846 private-company draft (F3).
//
// Source: 1830-1846-constants.md — deck = in-play privates + pass cards (0 in
// 2-player games); visible batch = players + 2 cards; players act in REVERSE
// seating order in the same order every cycle (no snake); on each pick the
// remaining visible cards rotate to the deck bottom (the real rule shuffles);
// when only one non-pass card is left it goes buy-or-pass at −$10 per pass and
// is forced at $0.
//
// Approximations (documented in phase-f-deviations.md):
//   - the "shuffle to the deck bottom" is a deterministic rotation so games
//     stay reproducible in the tracker,
//   - the 2-player variant reveals every card and alternates buy/pass; a new
//     draft round is started manually (`next draft`) after each OR set,
//   - pass cards have no printed face and never move cash.
package game

import (
	"fmt"
	"strings"
)

// PassCardName is the reserved pass-card identifier in the draft deck.
const PassCardName = "PASS"

// DraftState is the live private-company draft.
type DraftState struct {
	Active bool `json:"active"`
	// Order is the acting order: the reverse of the seating order, fixed.
	Order []string `json:"order"`
	// TurnIndex walks Order and wraps for the next cycle.
	TurnIndex int `json:"turnIndex"`
	// Deck holds the cards still hidden (bottom of the deck is the last item).
	Deck []*PrivateCompany `json:"deck"`
	// Visible is the face-up batch.
	Visible []*PrivateCompany `json:"visible"`
	// Passes counts consecutive passes in the last-card phase.
	Passes int `json:"passes"`
	// LastCardPrice is the current price of the final non-pass card
	// (starts at its draft price, −$10 per pass, forced at $0).
	LastCardPrice int `json:"lastCardPrice,omitempty"`
	// LastCard is the name of the final non-pass card when in the end phase.
	LastCard string `json:"lastCard,omitempty"`
	// Cycle counts completed acting cycles (diagnostics only).
	Cycle int `json:"cycle"`
}

// Clone deep-copies the draft state.
func (d *DraftState) Clone() *DraftState {
	if d == nil {
		return nil
	}
	clone := &DraftState{
		Active:        d.Active,
		TurnIndex:     d.TurnIndex,
		Passes:        d.Passes,
		LastCardPrice: d.LastCardPrice,
		LastCard:      d.LastCard,
		Cycle:         d.Cycle,
	}
	clone.Order = append([]string(nil), d.Order...)
	clone.Deck = clonePrivates(d.Deck)
	clone.Visible = clonePrivates(d.Visible)
	return clone
}

func clonePrivates(in []*PrivateCompany) []*PrivateCompany {
	out := make([]*PrivateCompany, 0, len(in))
	for _, p := range in {
		clone := *p
		out = append(out, &clone)
	}
	return out
}

// PendingCount returns how many cards (incl. the last card) remain.
func (d *DraftState) PendingCount() int {
	if d == nil {
		return 0
	}
	return len(d.Visible) + len(d.Deck)
}

// CurrentPlayer returns whose pick it is ("" for an empty draft).
func (d *DraftState) CurrentPlayer() string {
	if d == nil || len(d.Order) == 0 {
		return ""
	}
	return d.Order[d.TurnIndex%len(d.Order)]
}

// AdvanceTurn moves to the next player (fixed reverse seating order).
func (d *DraftState) AdvanceTurn() {
	if d == nil || len(d.Order) == 0 {
		return
	}
	d.TurnIndex = (d.TurnIndex + 1) % len(d.Order)
	if d.TurnIndex == 0 {
		d.Cycle++
	}
}

// BatchSize is the visible batch size: players + 2 cards (the 2-player
// variant reveals every remaining card).
func (d *DraftState) BatchSize() int {
	if d == nil {
		return 0
	}
	total := len(d.Deck) + len(d.Visible)
	if len(d.Order) <= 2 {
		return total
	}
	return len(d.Order) + 2
}

// VisibleNames renders the visible batch ("none" for an empty batch).
func (d *DraftState) VisibleNames() string {
	if d == nil || len(d.Visible) == 0 {
		return "none"
	}
	names := make([]string, 0, len(d.Visible))
	for _, card := range d.Visible {
		names = append(names, card.Name)
	}
	return strings.Join(names, ", ")
}

// Refill re-fills the visible batch after a pick: the remaining visible cards
// rotate to the bottom of the deck, then the batch is topped up from the top of
// the deck.
func (d *DraftState) Refill() {
	if d == nil || !d.Active {
		return
	}
	batch := d.BatchSize()
	if batch <= 0 {
		return
	}
	d.Deck = append(d.Deck, d.Visible...)
	d.Visible = nil
	for len(d.Visible) < batch && len(d.Deck) > 0 {
		d.Visible = append(d.Visible, d.Deck[0])
		d.Deck = d.Deck[1:]
	}
}

// ActivateLastCard opens the final-card buy-or-pass phase when only one
// non-pass card is left, moving the card face-up if it is still hidden. It
// returns the effect line for the command log (nil when the phase is unchanged).
func (d *DraftState) ActivateLastCard() []string {
	if d == nil || !d.Active || d.LastCard != "" {
		return nil
	}

	nonPass := 0
	var last *PrivateCompany
	for _, card := range d.Visible {
		if card.Name != PassCardName {
			nonPass++
			last = card
		}
	}
	for _, card := range d.Deck {
		if card.Name != PassCardName {
			nonPass++
		}
	}
	if nonPass != 1 || last == nil {
		return nil
	}

	d.LastCard = last.Name
	d.LastCardPrice = last.FaceValue
	d.Passes = 0
	return []string{fmt.Sprintf("%s is the last private: buy at $%d or pass (−$10 per pass, forced at $0)",
		last.Name, d.LastCardPrice)}
}

// SeatingReversed returns the seating order reversed (last player first).
func SeatingReversed(turnOrder []string) []string {
	out := make([]string, 0, len(turnOrder))
	for i := len(turnOrder) - 1; i >= 0; i-- {
		out = append(out, turnOrder[i])
	}
	return out
}
