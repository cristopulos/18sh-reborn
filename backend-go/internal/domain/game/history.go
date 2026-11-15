package game

// MaxUndoHistory caps the snapshots kept per game session, bounding undo
// memory for very long sessions (every snapshot is a full State clone).
//
// Tradeoff: a session longer than 200 state-changing commands can no longer
// undo back past that window — the oldest snapshots are dropped first. The
// History type itself keeps 0 = unlimited semantics; the cap is applied by
// the callers in the application layer.
const MaxUndoHistory = 200

// History manages undo snapshots
type History struct {
	states []*State
	limit  int
}

// NewHistory creates a new history with optional limit (0 = unlimited)
func NewHistory(limit int) *History {
	return &History{
		states: make([]*State, 0),
		limit:  limit,
	}
}

// Push adds a state snapshot
func (h *History) Push(state *State) {
	h.states = append(h.states, state.Clone())
	if h.limit > 0 && len(h.states) > h.limit {
		h.states = h.states[1:]
	}
}

// Pop removes and returns the last state
func (h *History) Pop() (*State, bool) {
	if len(h.states) == 0 {
		return nil, false
	}
	state := h.states[len(h.states)-1]
	h.states = h.states[:len(h.states)-1]
	return state, true
}

// Peek returns the top state without removing it.
func (h *History) Peek() (*State, bool) {
	if len(h.states) == 0 {
		return nil, false
	}
	return h.states[len(h.states)-1], true
}

// CanUndo returns true if there's a state to undo to.
// The stack always holds the current state at the top, so more than one
// entry means there is a previous state to revert to.
func (h *History) CanUndo() bool {
	return len(h.states) > 1
}

// Len returns the number of states in history
func (h *History) Len() int {
	return len(h.states)
}
