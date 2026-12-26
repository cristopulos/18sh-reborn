package websocket

import (
	"encoding/json"

	"18sh-backend/internal/domain/board"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/logger"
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
	turns := state.Round == game.RoundOR && b.SyncTurns(state.RoundNumber, state.ORNumber, state.ORQueue)
	return b.SyncTakeovers(def, takeovers(state)) || turns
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
			err = b.Apply(def, edit)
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
