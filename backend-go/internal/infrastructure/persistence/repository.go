package persistence

import (
	"18sh-backend/internal/domain/game"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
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
}

// NewRepository creates a new repository
func NewRepository(dataDir string) *Repository {
	return &Repository{dataDir: dataDir}
}

// Save persists a game state atomically: the JSON is written to a temp
// file, fsynced, then renamed onto the final name so a crash can never
// leave a truncated save behind.
func (r *Repository) Save(state *game.State) error {
	if err := os.MkdirAll(r.dataDir, 0755); err != nil {
		return err
	}

	filename, err := r.fileNameFor(state.GameName)
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}

	tmp := filename + ".tmp"
	tmpFile, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0644)
	if err != nil {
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

// Delete removes a saved game
func (r *Repository) Delete(gameName string) error {
	filename, err := r.fileNameFor(gameName)
	if err != nil {
		return err
	}
	return os.Remove(filename)
}
