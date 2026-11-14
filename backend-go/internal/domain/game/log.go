// internal/domain/game/log.go
package game

// LogCap is the maximum number of log entries kept per game (ring behavior:
// oldest entries are trimmed once the cap is exceeded).
const LogCap = 500

// LogEntry is one entry in the game's event log.
// The log records every successful command (and round transitions, income
// payouts, auction events) as a history of what was commanded — it is NOT a
// state snapshot: undo appends an entry but never rewinds the log.
type LogEntry struct {
	Seq         int      `json:"seq"`
	Time        string   `json:"time"`
	Round       string   `json:"round"`
	RoundNumber int      `json:"roundNumber"`
	ORNumber    int      `json:"orNumber"`
	Actor       string   `json:"actor"`
	Command     string   `json:"command"`
	Summary     string   `json:"summary"`
	Effects     []string `json:"effects"`
}

// AppendLog appends an entry to the state's log, assigning a monotonically
// increasing sequence number and trimming the oldest entries beyond LogCap.
func (s *State) AppendLog(entry LogEntry) {
	if len(s.Log) > 0 {
		entry.Seq = s.Log[len(s.Log)-1].Seq + 1
	} else {
		entry.Seq = 1
	}
	if entry.Effects == nil {
		entry.Effects = []string{}
	}
	s.Log = append(s.Log, entry)
	if len(s.Log) > LogCap {
		s.Log = s.Log[len(s.Log)-LogCap:]
	}
}
