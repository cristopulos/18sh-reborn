// internal/domain/game/variants/1849.go
package variants

import "18sh-backend/internal/domain/game"

// Privates1849 returns the five 1849 private companies (value/income):
// SCE 20/5, SIGI 45/10, CNM 75/15, SMS 110/20, RSA 150/25.
//
// Source: docs/1849-rules-plan.md + tobymao/18xx g_1849/entities.rb. Abilities
// (hex blocking, tile discounts, the RSA president share) are not modelled.
func Privates1849() []*game.PrivateCompany {
	return []*game.PrivateCompany{
		{Name: "SCE", FullName: "Società Corriere Etnee", FaceValue: 20, Revenue: 5},
		{Name: "SIGI", FullName: "Studio di Ingegneria Giuseppe Incorpora", FaceValue: 45, Revenue: 10},
		{Name: "CNM", FullName: "Compagnia Navale Mediterranea", FaceValue: 75, Revenue: 15},
		{Name: "SMS", FullName: "Società Marittima Siciliana", FaceValue: 110, Revenue: 20},
		{Name: "RSA", FullName: "Reale Società d'Affari", FaceValue: 150, Revenue: 25},
	}
}
