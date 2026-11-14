package persistence

import (
	"18sh-backend/internal/domain/game"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

// Repository handles game persistence
type Repository struct {
	dataDir string
}

// NewRepository creates a new repository
func NewRepository(dataDir string) *Repository {
	return &Repository{dataDir: dataDir}
}

// Save persists a game state
func (r *Repository) Save(state *game.State) error {
	if err := os.MkdirAll(r.dataDir, 0755); err != nil {
		return err
	}

	filename := filepath.Join(r.dataDir, state.GameName+".json")
	data, err := json.MarshalIndent(state, "", "  ")
	if err != nil {
		return err
	}

	return os.WriteFile(filename, data, 0644)
}

// Load retrieves a game state
func (r *Repository) Load(gameName string) (*game.State, error) {
	filename := filepath.Join(r.dataDir, gameName+".json")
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

// ListGames returns all saved game names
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
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".json" {
			games = append(games, entry.Name()[:len(entry.Name())-5])
		}
	}
	return games, nil
}

// Delete removes a saved game
func (r *Repository) Delete(gameName string) error {
	filename := filepath.Join(r.dataDir, gameName+".json")
	return os.Remove(filename)
}
