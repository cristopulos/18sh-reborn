// internal/domain/game/variants/registry.go
package variants

import "18sh-backend/internal/domain/game"

// PrivateCompanyRegistry maps game variants to their private company configurations
var PrivateCompanyRegistry = map[string]func() []*game.PrivateCompany{
	"1830":    DefaultPrivates1830,
	"default": DefaultPrivates1830,
}

// GetPrivateCompanies returns the private companies for a given variant
// Falls back to default if variant not found
func GetPrivateCompanies(variant string) []*game.PrivateCompany {
	if factory, exists := PrivateCompanyRegistry[variant]; exists {
		return factory()
	}
	// Fallback to default (1830)
	return DefaultPrivates1830()
}

// RegisterVariant allows adding new variants at runtime (for extensibility)
func RegisterVariant(name string, factory func() []*game.PrivateCompany) {
	PrivateCompanyRegistry[name] = factory
}
