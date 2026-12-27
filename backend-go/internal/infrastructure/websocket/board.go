package websocket

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"

	"18sh-backend/internal/domain/board"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/logger"
	"18sh-backend/internal/infrastructure/persistence"
)

// mapPayload carries the board; Def is only sent to a page that just opened.
// Without a Board the variant has no map.
type mapPayload struct {
	Def   *board.Def   `json:"def,omitempty"`
	Board *board.Board `json:"board,omitempty"`
}

func encode(kind string, payload any) []byte {
	data, err := json.Marshal(Message{Type: kind, Payload: payload})
	if err != nil {
		logger.Printf("[MAP] Error marshaling %s: %v", kind, err)
	}
	return data
}

// syncBoard brings the map's turns, stations and trains up to date with the
// game. It reports whether anything changed.
func syncBoard(def *board.Def, b *board.Board, state *game.State) bool {
	queue := state.ORQueue
	table := syncTable(def, b, state)
	if def.FromGame {
		queue = tileLayers(state)
	}
	turns := state.Round == game.RoundOR && b.SyncTurns(state.RoundNumber, state.ORNumber, queue)
	moved := b.SyncTakeovers(def, takeovers(state))
	floated := b.SyncFloated(floatedCompanies(state))
	return b.SyncHomes(homes(def, state)) || moved || turns || table || floated
}

// floatedCompanies is the set of companies whose route search may change: the
// ones that have floated.
func floatedCompanies(state *game.State) []string {
	names := make([]string, 0, len(state.Companies))
	for name, comp := range state.Companies {
		if comp.Floated {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names
}

// syncTable copies the trains, leases and stage of an 1860 game to its map.
func syncTable(def *board.Def, b *board.Board, state *game.State) bool {
	if !def.FromGame {
		return false
	}
	table := board.Table{Trains: map[string][]string{}, Leases: map[string]string{}, TracksClosed: state.TracksClosed1860()}
	for _, train := range game.Trains1860 {
		if state.TrainsSold[train.Name] > 0 {
			table.Newest = train.Name
		}
	}
	switch {
	case state.Nationalised:
		table.Era = board.EraBritish
	case table.TracksClosed:
		table.Era = board.EraSouthern
	}
	// Under the two lease options a leased train does not earn 40 and 20 for
	// each station, so the map leaves it to the table.
	leases := !state.Options[game.Option1860OriginalLease] && !state.Options[game.Option1860SimpleLease]
	bank := state.SmallestBankTrain1860()
	for name, comp := range state.Companies {
		if len(comp.Trains) > 0 {
			table.Trains[name] = slices.Clone(comp.Trains)
		} else if leases && comp.Floated && state.Leasing1860(comp) && comp.Cash < bank.Cost {
			table.Leases[name] = bank.Name
		}
	}
	return b.SyncTable(table)
}

// tileLayers lists the companies of an 1860 operating round that may lay track:
// none once the Southern Railway has closed it, and none in receivership.
func tileLayers(state *game.State) []string {
	if state.TracksClosed1860() {
		return nil
	}
	return slices.DeleteFunc(slices.Clone(state.ORQueue), func(name string) bool {
		comp := state.Companies[name]
		return comp != nil && comp.Receivership
	})
}

// homes says what the 1846 home cities hold where that does not follow from
// the company's float: the stations of the two Independent Railroads until they
// are bought or close, the blocked homes of corporations removed at setup, and
// the open homes of closed ones.
func homes(def *board.Def, state *game.State) map[string]string {
	if state.GameVariant != "1846" {
		return nil
	}
	held := map[string]string{"MS": board.HomeStation, "BIG4": board.HomeStation}
	for name := range held {
		private := state.GetPrivate(name)
		if private == nil {
			if len(state.Privates) > 0 { // it left with the corporation that owned it
				held[name] = board.HomeFree
			}
		} else if private.Closed || state.Companies[private.Owner] != nil {
			held[name] = board.HomeFree
		}
	}
	for _, name := range state.RemovedCorps {
		held[name] = board.HomeRemoved
	}
	for _, gone := range state.Takeovers {
		if def.Homes[gone.Company] != "" {
			held[gone.Company] = board.HomeFree
		}
	}
	return held
}

func takeovers(state *game.State) []board.Takeover {
	var all []board.Takeover
	for _, t := range state.Takeovers {
		all = append(all, board.Takeover{Company: t.Company, By: t.By})
	}
	return all
}

// handleMap opens the client's map or, with an edit, changes it for everyone.
func (c *Client) handleMap(raw json.RawMessage, editing bool) {
	h := c.hub
	reply := func(kind string, payload any) {
		h.enqueue(broadcastMsg{client: c, data: encode(kind, payload)})
	}

	h.boardMu.Lock()
	defer h.boardMu.Unlock()

	state, err := h.repo.Load(c.gameName)
	if err != nil {
		reply("map_error", "Waiting for the first command of a game in the TUI")
		return
	}
	def := board.For(state.GameVariant)
	if def == nil {
		reply("map", mapPayload{})
		return
	}
	b, err := h.repo.LoadBoard(c.gameName)
	if errors.Is(err, persistence.ErrBadBoard) {
		h.restartBoard(c, def, state)
		return
	}
	if err != nil {
		reply("map_error", "The map file cannot be read: "+err.Error())
		return
	}
	if b == nil {
		b = board.New()
	}
	syncBoard(def, b, state)
	if editing {
		var edit board.Edit
		if err = json.Unmarshal(raw, &edit); err == nil {
			err = checkEdit(def, state, edit)
		}
		if err == nil {
			floated := map[string]bool{}
			for name, company := range state.Companies {
				floated[name] = company.Floated
			}
			err = b.Apply(def, edit, floated)
		}
		if err != nil {
			reply("map_error", err.Error())
			return
		}
	}
	if err := h.repo.SaveBoard(c.gameName, b); err != nil {
		reply("map_error", "The map was not saved: "+err.Error())
		return
	}
	if editing {
		h.enqueue(broadcastMsg{gameName: c.gameName, data: encode("map", mapPayload{Board: b})})
	} else {
		reply("map", mapPayload{Def: def, Board: b})
	}
}

// checkEdit refuses trains on a map that takes them from the game (1860), and
// to add anything for a company that is not in the game, on maps that do not
// list their companies themselves (18USA). Removing stays possible, so
// leftovers can be cleaned up.
func checkEdit(def *board.Def, state *game.State, e board.Edit) error {
	if def.FromGame && (e.Op == "train" || e.Op == "newest") {
		return fmt.Errorf("the map takes the trains of %s from the game: enter them in the terminal", state.GameVariant)
	}
	if !e.On || e.Company == "" || len(def.Homes) > 0 || state.Companies[e.Company] != nil {
		return nil
	}
	return fmt.Errorf("no company %q in this game", e.Company)
}

// restartBoard sets a damaged map file aside and starts a new map for everyone.
// The edit that ran into it is dropped: it was made on another map.
func (h *Hub) restartBoard(c *Client, def *board.Def, state *game.State) {
	reply := func(kind string, payload any) {
		h.enqueue(broadcastMsg{client: c, data: encode(kind, payload)})
	}
	kept, err := h.repo.SetAsideBoard(c.gameName)
	if err != nil {
		reply("map_error", "The damaged map file could not be set aside: "+err.Error())
		return
	}
	b := board.New()
	syncBoard(def, b, state)
	if err := h.repo.SaveBoard(c.gameName, b); err != nil {
		reply("map_error", "The map was not saved: "+err.Error())
		return
	}
	logger.Printf("[MAP] Damaged map of %s kept as %s", c.gameName, kept)
	h.enqueue(broadcastMsg{gameName: c.gameName, data: encode("map", mapPayload{Board: b})})
	reply("map", mapPayload{Def: def, Board: b})
	reply("map_error", "The map file was damaged, so a new map was started. The old file is kept as "+kept)
}

// refreshBoard brings a map in use up to date with the game.
func (h *Hub) refreshBoard(gameName string, state *game.State) {
	def := board.For(state.GameVariant)
	if def == nil {
		return
	}
	h.boardMu.Lock()
	defer h.boardMu.Unlock()
	b, err := h.repo.LoadBoard(gameName)
	if err != nil || b == nil || !syncBoard(def, b, state) {
		return
	}
	if err := h.repo.SaveBoard(gameName, b); err != nil {
		logger.Printf("[MAP] Error saving map for %s: %v", gameName, err)
		return
	}
	h.enqueue(broadcastMsg{gameName: gameName, data: encode("map", mapPayload{Board: b})})
}
