package persistence

import (
	"18sh-backend/internal/domain/board"
	"18sh-backend/internal/domain/game"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// gameNamePattern constrains saved-game names: alphanumerics, space,
// underscore and dash only, 1..64 chars. This keeps game names safe to use
// as file names on every platform (no path separators, no traversal).
var gameNamePattern = regexp.MustCompile(`^[A-Za-z0-9 _-]{1,64}$`)

// ErrInvalidGameName is returned when a game name does not match the
// allowed pattern and therefore cannot be used as a save file name.
var ErrInvalidGameName = errors.New("invalid game name (allowed: letters, digits, space, underscore, dash; max 64 chars)")

// sanitizeGameName returns the name if it is safe to use as a file name,
// or "" if it is not. Callers must turn "" into a user-facing error.
func sanitizeGameName(name string) string {
	if !gameNamePattern.MatchString(name) {
		return ""
	}
	return name
}

// fileNameFor resolves the save file path for a game name, returning an
// error for names that fail sanitization.
func (r *Repository) fileNameFor(gameName string) (string, error) {
	if sanitizeGameName(gameName) == "" {
		return "", fmt.Errorf("%w: %q", ErrInvalidGameName, gameName)
	}
	return filepath.Join(r.dataDir, gameName+".json"), nil
}

// Repository handles game persistence
type Repository struct {
	dataDir string
	// mu guards against concurrent use: the WebSocket hub loads and caches
	// game states from its own goroutine while the TUI saves after every
	// command. Save/Delete take the write lock, Load/ListGames the read lock.
	mu sync.RWMutex
}

// NewRepository creates a new repository
func NewRepository(dataDir string) *Repository {
	return &Repository{dataDir: dataDir}
}

// Save persists a game state atomically: the JSON is written to a unique
// temp file, fsynced, then renamed onto the final name so a crash can never
// leave a truncated save behind. The temp name is unique per call so
// concurrent saves (or a second process on the same data dir) never race on
// a shared .tmp path.
func (r *Repository) Save(state *game.State) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if err := os.MkdirAll(r.dataDir, 0755); err != nil {
		return err
	}

	filename, err := r.fileNameFor(state.GameName)
	if err != nil {
		return err
	}

	return writeJSON(filename, state)
}

// writeJSON replaces a file atomically.
func writeJSON(filename string, value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}

	tmpFile, err := os.CreateTemp(filepath.Dir(filename), filepath.Base(filename)+".*.tmp")
	if err != nil {
		return err
	}
	tmp := tmpFile.Name()

	if err := tmpFile.Chmod(0644); err != nil {
		tmpFile.Close()
		os.Remove(tmp)
		return err
	}
	if _, err := tmpFile.Write(data); err != nil {
		tmpFile.Close()
		os.Remove(tmp)
		return err
	}
	if err := tmpFile.Sync(); err != nil {
		tmpFile.Close()
		os.Remove(tmp)
		return err
	}
	if err := tmpFile.Close(); err != nil {
		os.Remove(tmp)
		return err
	}

	if err := os.Rename(tmp, filename); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// Load retrieves a game state
func (r *Repository) Load(gameName string) (*game.State, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	filename, err := r.fileNameFor(gameName)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(filename)
	if err != nil {
		return nil, err
	}

	var state game.State
	if err := json.Unmarshal(data, &state); err != nil {
		return nil, err
	}

	// Apply migrations for saves created before newer fields existed.
	state.Migrate()

	return &state, nil
}

// ListGames returns all saved game names. Only files whose base name is a
// sanitized game name are listed, so stray temp or junk files never leak
// into the game list.
func (r *Repository) ListGames() ([]string, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	// Ensure data directory exists
	if err := os.MkdirAll(r.dataDir, 0755); err != nil {
		return nil, fmt.Errorf("failed to create data directory: %w", err)
	}

	entries, err := os.ReadDir(r.dataDir)
	if err != nil {
		return nil, err
	}

	var games []string
	for _, entry := range entries {
		if entry.IsDir() || filepath.Ext(entry.Name()) != ".json" {
			continue
		}
		name := entry.Name()[:len(entry.Name())-5]
		if sanitizeGameName(name) == "" {
			continue
		}
		games = append(games, name)
	}
	return games, nil
}

// ModTime returns the modification time of the save file for gameName.
// ok is false when the file does not exist (or the name is invalid).
func (r *Repository) ModTime(gameName string) (time.Time, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	filename, err := r.fileNameFor(gameName)
	if err != nil {
		return time.Time{}, false
	}
	info, err := os.Stat(filename)
	if err != nil {
		return time.Time{}, false
	}
	return info.ModTime(), true
}

// Delete removes a saved game and its map
func (r *Repository) Delete(gameName string) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	filename, err := r.fileNameFor(gameName)
	if err != nil {
		return err
	}
	if err := os.Remove(filename); err != nil {
		return err
	}
	if err := os.Remove(boardFile(filename)); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// boardFile names the map kept beside a save. The extra dot keeps it out of
// the games list.
func boardFile(gameFile string) string {
	return strings.TrimSuffix(gameFile, ".json") + ".map.json"
}

// ErrBadBoard marks a map file whose contents are damaged.
var ErrBadBoard = errors.New("damaged map file")

// LoadBoard returns a game's map, or nil when it has none yet. Damaged
// contents give ErrBadBoard; other errors mean the file could not be reached.
func (r *Repository) LoadBoard(gameName string) (*board.Board, error) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	filename, err := r.fileNameFor(gameName)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(boardFile(filename))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	b := board.New()
	if err := json.Unmarshal(data, b); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrBadBoard, err)
	}
	return b, nil
}

// SetAsideBoard renames a game's map file so a new map can be started, and
// returns the new file name. Earlier copies are kept.
func (r *Repository) SetAsideBoard(gameName string) (string, error) {
	r.mu.Lock()
	defer r.mu.Unlock()

	filename, err := r.fileNameFor(gameName)
	if err != nil {
		return "", err
	}
	from := boardFile(filename)
	for n := 1; ; n++ {
		to := fmt.Sprintf("%s.damaged-%d", from, n)
		if _, err := os.Lstat(to); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return "", err
		}
		return filepath.Base(to), os.Rename(from, to)
	}
}

// SaveBoard stores a game's map.
func (r *Repository) SaveBoard(gameName string, b *board.Board) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	filename, err := r.fileNameFor(gameName)
	if err != nil {
		return err
	}
	return writeJSON(boardFile(filename), b)
}
