package websocket

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"time"

	"18sh-backend/internal/domain/board"
)

const routesTimeout = 5 * time.Second

// handleRoutes works out a company's best routes on the saved map. It answers
// in the background; a newer request from the same page replaces it.
func (c *Client) handleRoutes(raw json.RawMessage) {
	if c.stopRoutes != nil {
		c.stopRoutes()
	}
	var request struct {
		Company string `json:"company"`
	}
	if json.Unmarshal(raw, &request) != nil {
		return
	}
	h := c.hub
	state, err := h.repo.Load(c.gameName)
	if err != nil {
		return
	}
	def := board.For(state.GameVariant)
	if def == nil {
		return
	}
	h.boardMu.Lock()
	b, err := h.repo.LoadBoard(c.gameName)
	h.boardMu.Unlock()
	if err != nil || b == nil {
		return
	}
	b.SyncHomes(homes(def, state))
	syncTable(def, b, state)
	floated := map[string]bool{}
	for name, company := range state.Companies {
		floated[name] = company.Floated
	}

	powers := slices.Clone(b.Powers[request.Company])
	for _, name := range def.Powers {
		if p := state.GetPrivate(name); p != nil && !p.Closed && p.Owner == request.Company {
			powers = append(powers, name)
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), routesTimeout)
	c.stopRoutes = cancel
	go func() {
		defer cancel()
		routes := b.BestRoutes(ctx, def, request.Company, floated, powers...)
		if !errors.Is(ctx.Err(), context.Canceled) {
			h.enqueue(broadcastMsg{client: c, data: encode("routes", routes)})
		}
	}()
}
