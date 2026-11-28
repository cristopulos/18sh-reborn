// internal/domain/game/variants/18usa.go
package variants

import "18sh-backend/internal/domain/game"

// Privates18USA returns the 30 official 18USA private companies (P1–P30).
//
// Source: tobymao/18xx g_18_usa/entities.rb (extracted 2026-11-14, see
// Agents/2026-11-14-18xx-18usa-compliance-scan/18usa-constants.md).
// All 18USA privates are ability privates with revenue 0 — for the tracker we
// persist ID, name and face value; abilities are not modeled.
func Privates18USA() []*game.PrivateCompany {
	type def struct {
		id   string
		name string
		face int
	}
	defs := []def{
		{"P1", "Lehigh Coal Mine Co.", 30},
		{"P2", "Fox Bridge Works", 40},
		{"P3", "Reece Oil and Gas", 30},
		{"P4", "Hendrickson Iron", 40},
		{"P5", "Nobel's Blasting Powder", 30},
		{"P6", "Import/Export Hub", 30},
		{"P7", "Track Engineers", 40},
		{"P8", "Express Freight Service", 40},
		{"P9", "Boomtown", 40},
		{"P10", "Carnegie Steel Company", 40},
		{"P11", "Pettibone & Mulliken", 40},
		{"P12", "Standard Oil Co.", 60},
		{"P13", "Pennsy Boneyard", 60},
		{"P14", "Pyramid Scheme", 60},
		{"P15", "Western Land Grant", 60},
		{"P16", "Regional Headquarters", 60},
		{"P17", "Great Northern Railway", 60},
		{"P18", "Peabody Coal Company", 60},
		{"P19", "Union Switch & Signal", 80},
		{"P20", "Suem & Wynn Law Firm", 80},
		{"P21", "Keystone Bridge Co.", 80},
		{"P22", "American Bridge Company", 80},
		{"P23", "Bailey Yard", 80},
		{"P24", "Anaconda Copper", 90},
		{"P25", "American Locomotive Co.", 90},
		{"P26", "Rural Junction", 90},
		{"P27", "Company Town", 90},
		{"P28", "Consolidation Coal Co.", 90},
		{"P29", "Bankrupt Railroad", 120},
		{"P30", "Double Heading", 120},
	}

	privates := make([]*game.PrivateCompany, 0, len(defs))
	for _, d := range defs {
		privates = append(privates, &game.PrivateCompany{
			Name:      d.id, // commands reference privates by short ID (P1…P30)
			FullName:  d.name,
			FaceValue: d.face,
			Revenue:   0, // ability privates — no revenue
		})
	}
	return privates
}
