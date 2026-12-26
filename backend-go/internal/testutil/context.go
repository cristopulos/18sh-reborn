// Package testutil provides the fluent test context and assertion helpers
// used by the 18sh test suite. Scenario tests live next to the code they
// exercise (internal/application); only reusable helpers remain here.
package testutil

import (
	"strings"
	"testing"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"
)

// Context provides a test context for executing game commands and making assertions.
type Context struct {
	t       *testing.T
	service *application.GameService
	state   *game.State
}

// NewContext creates a new test context with a fresh game service.
//
// The default variant is a tracker-mode variant (18Mex): 1846 and 1830 are
// full engine variants since Phase F, so bookkeeping tests that use the
// classic `float <cash>` / manual `value` flow must start in tracker mode and
// opt into an engine variant explicitly.
func NewContext(t *testing.T) *Context {
	repo := persistence.NewRepository(t.TempDir())
	svc := application.NewGameService("test", "18Mex", repo)
	return &Context{
		t:       t,
		service: svc,
		state:   svc.GetState(),
	}
}

// Execute parses and executes a command string.
// Reports an error if the command fails.
func (c *Context) Execute(cmdStr string) {
	parts := splitCommand(cmdStr)
	cmd := game.ParseCommandParts(parts)
	if cmd == nil {
		c.t.Errorf("Failed to parse command: %s", cmdStr)
		return
	}

	result := c.service.Execute(cmd)
	if !result.Success {
		c.t.Errorf("Command failed: %s - %s", cmdStr, result.Message)
	}
	// Refresh state reference after execution
	c.state = c.service.GetState()
}

// ExecuteSilent parses and executes a command string without reporting errors.
// Useful for setup commands where failure is expected.
func (c *Context) ExecuteSilent(cmdStr string) bool {
	parts := splitCommand(cmdStr)
	cmd := game.ParseCommandParts(parts)
	if cmd == nil {
		return false
	}

	result := c.service.Execute(cmd)
	c.state = c.service.GetState()
	return result.Success
}

// SeasonCompany lifts the 18USA ban on selling a company in the stock round it
// was formed, so a test can trade it without playing a full round first.
func (c *Context) SeasonCompany(name string) {
	delete(c.state.SaleBundles, "formed|"+name)
}

// Assert returns an Assertions object for making assertions about game state.
func (c *Context) Assert() *Assertions {
	return &Assertions{context: c}
}

// Service returns the underlying GameService for advanced testing.
func (c *Context) Service() *application.GameService {
	return c.service
}

// State returns the current game state.
func (c *Context) State() *game.State {
	return c.state
}

// Sync refreshes the cached state pointer after a direct Service().Execute
// call (which may replace the state, e.g. on undo or a refused 1849 command).
func (c *Context) Sync() *game.State {
	c.state = c.service.GetState()
	return c.state
}

// splitCommand splits a command string into parts, respecting spaces.
func splitCommand(cmd string) []string {
	return strings.Fields(cmd)
}
