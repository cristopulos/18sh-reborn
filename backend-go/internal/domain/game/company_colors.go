// internal/domain/game/company_colors.go
// Color mappings for 18xx game variants - mirrors frontend/src/lib/companyColors.ts
// Softer, more muted palette for better display comfort

package game

// CompanyColor represents a color scheme for a company
type CompanyColor struct {
	Background string
	Text       string
}

// CompanyColorMaps contains all color mappings for each game variant
// Uses a softer, more muted palette to reduce eye strain
var CompanyColorMaps = map[string]map[string]CompanyColor{
	"1846": {
		"GT":   {"#D9A066", "#3D3D3D"},
		"PRR":  {"#C45C5C", "#FFFFFF"},
		"B&O":  {"#4A6FA5", "#FFFFFF"},
		"B_O":  {"#4A6FA5", "#FFFFFF"},
		"BO":   {"#4A6FA5", "#FFFFFF"},
		"ERIE": {"#E6D96B", "#3D3D3D"},
		"IC":   {"#4A7C59", "#FFFFFF"},
		"C&O":  {"#A8C5D9", "#3D3D3D"},
		"C_O":  {"#A8C5D9", "#3D3D3D"},
		"CO":   {"#A8C5D9", "#3D3D3D"},
		"NYC":  {"#3D4852", "#FFFFFF"},
	},
	"18USA": {
		// Official 18USA tickers (scan U14): ATSF, B&O, C&O, DRG, GN, IC, KCS,
		// MILW, MKT, MP, NYC, N&W, NP, PRR, SP, SR, SLSF, TP, UP, WP.
		// Legacy invented-ticker aliases kept below so old saves still colorize.
		"ATSF": {"#4A5A75", "#FFFFFF"},
		"B&O":  {"#5A7A8A", "#FFFFFF"},
		"C&O":  {"#4A5D7A", "#E6D96B"},
		"DRG":  {"#B06A5A", "#FFFFFF"},
		"GN":   {"#4A5D7A", "#3D3D3D"},
		"IC":   {"#6A7A5A", "#FFFFFF"},
		"KCS":  {"#C06A6A", "#FFFFFF"},
		"MILW": {"#C08A5A", "#3D3D3D"},
		"MKT":  {"#5A8A5C", "#FFFFFF"},
		"MP":   {"#6A5A7A", "#FFFFFF"},
		"NYC":  {"#3D4852", "#FFFFFF"},
		"N&W":  {"#5A4A4A", "#FFFFFF"},
		"NP":   {"#3D4852", "#FFFFFF"},
		"PRR":  {"#A8B88A", "#3D3D3D"},
		"SP":   {"#5A8A5C", "#3D3D3D"},
		"SR":   {"#5A8A5C", "#FFFFFF"},
		"SLSF": {"#B55A5A", "#FFFFFF"},
		"TP":   {"#8A5A6A", "#FFFFFF"},
		"UP":   {"#5A8A5C", "#3D3D3D"},
		"WP":   {"#6A4A4A", "#FFFFFF"},
		// Legacy aliases (pre-official palette names) → their company's colors.
		"CO":    {"#4A5D7A", "#E6D96B"},
		"C_O":   {"#4A5D7A", "#E6D96B"},
		"BO":    {"#5A7A8A", "#FFFFFF"},
		"B_O":   {"#5A7A8A", "#FFFFFF"},
		"PR":    {"#A8B88A", "#3D3D3D"},
		"GNR":   {"#4A5D7A", "#3D3D3D"},
		"MKTR":  {"#5A8A5C", "#FFFFFF"},
		"SPR":   {"#5A8A5C", "#3D3D3D"},
		"MPR":   {"#6A5A7A", "#FFFFFF"},
		"SLSFR": {"#B55A5A", "#FFFFFF"},
		"WPR":   {"#6A4A4A", "#FFFFFF"},
		"KCSR":  {"#C06A6A", "#FFFFFF"},
		"TPR":   {"#8A5A6A", "#FFFFFF"},
		"UPR":   {"#5A8A5C", "#3D3D3D"},
		"NPR":   {"#3D4852", "#FFFFFF"},
		"NWR":   {"#5A4A4A", "#FFFFFF"},
		"ICR":   {"#6A7A5A", "#FFFFFF"},
	},
	"18Mex": {
		"NRM":  {"#7A9A5A", "#FFFFFF"},
		"CPR":  {"#B55A5A", "#FFFFFF"},
		"PR":   {"#E6D96B", "#3D3D3D"},
		"MCR":  {"#3D4852", "#FFFFFF"},
		"MR":   {"#8A8A8A", "#FFFFFF"},
		"SPRM": {"#5A9AC0", "#FFFFFF"},
		"TMR":  {"#C08A5A", "#FFFFFF"},
		"URY":  {"#8A4A5A", "#FFFFFF"},
		"IR":   {"#3D4852", "#FFFFFF"},
		"SB":   {"#3D4852", "#FFFFFF"},
		"SER":  {"#3D4852", "#FFFFFF"},
	},
	"1849": {
		"AFG": {"#B86A5A", "#FFFFFF"},
		"ATA": {"#5A8A5C", "#3D3D3D"},
		"CTL": {"#E6D96B", "#3D3D3D"},
		"IFT": {"#4A5A7A", "#FFFFFF"},
		"RCS": {"#C08A6A", "#3D3D3D"},
		"SFA": {"#A86A8A", "#3D3D3D"},
	},
	"1862": {
		"LH":   {"#A8C5D9", "#9A4A5A"},
		"NB":   {"#B8B5A8", "#B06A4A"},
		"WVR":  {"#8A6A8A", "#C09AAA"},
		"YN":   {"#3D4842", "#B06A5A"},
		"LE":   {"#B05A6A", "#E6D96B"},
		"ESR":  {"#5A6A5C", "#9AB09A"},
		"LD":   {"#B86A5A", "#5A5A7A"},
		"ECR":  {"#4A5A7A", "#8A6A8A"},
		"EUR":  {"#B05A6A", "#8A4A6A"},
		"ENR":  {"#E6D9A8", "#4A8A9A"},
		"FDR":  {"#C09A7A", "#A84A5A"},
		"NGC":  {"#E6D9A8", "#4A4A3D"},
		"EH":   {"#E6E6A8", "#B86A5A"},
		"WSTI": {"#8A5A7A", "#E6D98A"},
		"NS":   {"#A8C5D9", "#6A5A8A"},
		"IB":   {"#3D4842", "#B8B5A8"},
		"NE":   {"#B8B5A8", "#5A6A5C"},
		"WF":   {"#4A8A5C", "#B8C59A"},
		"WNR":  {"#B8A88A", "#A84A5A"},
		"SVR":  {"#B0A08A", "#5A6A5C"},
	},
	"1830": {
		"PRR":  {"#4A8A5C", "#3D3D3D"},
		"NYC":  {"#3D4852", "#FFFFFF"},
		"C&O":  {"#4A6FA5", "#E6D96B"},
		"CO":   {"#4A6FA5", "#E6D96B"},
		"C_O":  {"#4A6FA5", "#E6D96B"},
		"B&O":  {"#4A6FA5", "#FFFFFF"},
		"BO":   {"#4A6FA5", "#FFFFFF"},
		"B_O":  {"#4A6FA5", "#FFFFFF"},
		"IC":   {"#4A5A5A", "#FFFFFF"},
		"CPR":  {"#A05060", "#E6D96B"},
		"NYNH": {"#8A4A4A", "#FFFFFF"},
		"LV":   {"#D98A4A", "#3D3D3D"},
		"ERIE": {"#E6D96B", "#3D3D3D"},
	},
	"1889 Shikkoku": {
		"SAN":  {"#8A9A6A", "#FFFFFF"},
		"IYO":  {"#D9A06A", "#FFFFFF"},
		"TAKA": {"#C47888", "#FFFFFF"},
		"TER":  {"#5AA8A8", "#FFFFFF"},
		"TKR":  {"#5A9AC0", "#FFFFFF"},
		"AWA":  {"#4A5A6A", "#FFFFFF"},
		"UWA":  {"#8A7A5A", "#FFFFFF"},
	},
}

// GetVariantColors returns all company colors for a game variant
func GetVariantColors(variant string) map[string]CompanyColor {
	return CompanyColorMaps[variant]
}

// GetCompanyColor returns colors for a specific company in a variant
func GetCompanyColor(variant, companyName string) (CompanyColor, bool) {
	variantMap, ok := CompanyColorMaps[variant]
	if !ok {
		return CompanyColor{}, false
	}
	color, ok := variantMap[companyName]
	if !ok {
		return CompanyColor{}, false
	}
	return color, true
}

// HasVariantColors checks if a variant has color mappings defined
func HasVariantColors(variant string) bool {
	_, ok := CompanyColorMaps[variant]
	return ok
}
