// internal/domain/game/variants/registry.go
package variants

import "18sh-backend/internal/domain/game"

// PrivateCompanyRegistry maps game variants to their private company configurations.
// Variants without an entry have no private companies — the auction must
// return a clear error instead of silently reusing 1830's privates.
var PrivateCompanyRegistry = map[string]func() []*game.PrivateCompany{
	"1830":  DefaultPrivates1830,
	"18USA": Privates18USA,
}

// GetPrivateCompanies returns the private companies for a given variant.
// Returns nil (no privates) for unknown variants or variants without privates.
func GetPrivateCompanies(variant string) []*game.PrivateCompany {
	if factory, exists := PrivateCompanyRegistry[variant]; exists {
		return factory()
	}
	return nil
}

// RegisterVariant allows adding new variants at runtime (for extensibility)
func RegisterVariant(name string, factory func() []*game.PrivateCompany) {
	PrivateCompanyRegistry[name] = factory
}
