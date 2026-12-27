// internal/domain/game/variants/registry.go
package variants

import "18sh-backend/internal/domain/game"

// PrivateCompanyRegistry maps game variants to their private company configurations.
// Variants without an entry have no private companies — the `buy` command
// returns a clear error instead of silently reusing 1830's privates.
var PrivateCompanyRegistry = map[string]func() []*game.PrivateCompany{
	"1830":          DefaultPrivates1830,
	"1846":          DefaultPrivates1846,
	"18USA":         Privates18USA,
	"1889 Shikkoku": DefaultPrivates1889,
	"1849":          Privates1849,
	"1860":          Privates1860,
}

// GetPrivateCompanies returns the private companies for a given variant.
// Returns nil (no privates) for unknown variants or variants without privates.
func GetPrivateCompanies(variant string) []*game.PrivateCompany {
	if factory, exists := PrivateCompanyRegistry[variant]; exists {
		return factory()
	}
	return nil
}

// privateSets maps a profile's PrivateSet id to its roster-aware composition
// rule. Only variants whose private deck varies with the roster need an entry
// (1889: 2p drops SIR and the 4+-player UTF, 3p drops UTF); everything else
// uses the variant's full list.
var privateSets = map[string]func(players int) []*game.PrivateCompany{
	"1889": Privates1889ForPlayers,
}

// GetPrivateCompaniesForPlayers returns the variant's privates for a given
// roster size. The composition rule is selected by the variant profile's
// PrivateSet id, so no variant-name switch is needed here.
func GetPrivateCompaniesForPlayers(variant string, players int) []*game.PrivateCompany {
	if rule, exists := privateSets[game.ProfileFor(variant).PrivateSet]; exists {
		return rule(players)
	}
	return GetPrivateCompanies(variant)
}

// RegisterVariant allows adding new variants at runtime (for extensibility)
func RegisterVariant(name string, factory func() []*game.PrivateCompany) {
	PrivateCompanyRegistry[name] = factory
}
