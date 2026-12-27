package board

import "maps"

// What a home city holds when that does not follow from its company's float.
const (
	HomeStation = "station" // an independent railroad's station
	HomeRemoved = "removed" // face-down token of a corporation out of the game
	HomeFree    = "free"    // open to all: the railroad was bought or closed
)

// homeStation reports whether a company's home city holds a station.
func (b *Board) homeStation(floated map[string]bool, company string) bool {
	switch b.Homes[company] {
	case HomeStation, HomeRemoved:
		return true
	case HomeFree:
		return false
	}
	return floated[company]
}

// SyncHomes takes over what the home cities hold. It reports whether anything
// changed.
func (b *Board) SyncHomes(homes map[string]string) bool {
	if maps.Equal(b.Homes, homes) {
		return false
	}
	b.Homes = homes
	return true
}
