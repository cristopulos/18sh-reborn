// internal/domain/game/variants/registry.go
package variants

import "18sh-backend/internal/domain/game"

// PrivateCompanyRegistry maps game variants to their private company configurations.
// Variants without an entry have no private companies — the auction must
// return a clear error instead of silently reusing 1830's privates.
var PrivateCompanyRegistry = map[string]func() []*game.PrivateCompany{
	"1830":          DefaultPrivates1830,
	"1846":          DefaultPrivates1846,
	"18USA":         Privates18USA,
	"1889 Shikkoku": DefaultPrivates1889,
}

// GetPrivateCompanies returns the private companies for a given variant.
// Returns nil (no privates) for unknown variants or variants without privates.
func GetPrivateCompanies(variant string) []*game.PrivateCompany {
	if factory, exists := PrivateCompanyRegistry[variant]; exists {
		return factory()
	}
	return nil
}

// GetPrivateCompaniesForPlayers returns the variant's privates for a given
// roster size. Only variants with a composition rule differ from the full set
// (1889: 2p drops SIR and the 4+-player UTF, 3p drops UTF).
func GetPrivateCompaniesForPlayers(variant string, players int) []*game.PrivateCompany {
	if variant == "1889 Shikkoku" {
		return Privates1889ForPlayers(players)
	}
	return GetPrivateCompanies(variant)
}

// RegisterVariant allows adding new variants at runtime (for extensibility)
func RegisterVariant(name string, factory func() []*game.PrivateCompany) {
	PrivateCompanyRegistry[name] = factory
}
