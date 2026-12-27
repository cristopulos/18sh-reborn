package game

import (
	"slices"
	"strings"
)

// privateAliases lists further names a player may type for a private: common
// short forms and, where the roster has no FullName, the printed name. Saves
// keep their own roster, so names live here and work in old games too.
var privateAliases = map[string]map[string][]string{
	"1830": {
		"SVN":  {"Schuylkill Valley Navigation & Railroad Company", "Schuylkill Valley Railroad", "SVR", "SVNRR"},
		"C&SL": {"Champlain & St. Lawrence Railroad", "Champlain & Saint Lawrence Railroad", "C&StL", "CSTLRR"},
		"D&H":  {"Delaware & Hudson Railroad"},
		"M&H":  {"Mohawk & Hudson Railroad"},
		"C&A":  {"Camden & Amboy Railroad"},
		"B&O":  {"Baltimore & Ohio Railroad"},
	},
	"1846": {
		"BIG4": {"Big Four", "B4"},
		"SC":   {"Steam Boat Company"},
		"LSL":  {"Lake Shore Line"},
		"MC":   {"Michigan Central Railroad"},
		"O&I":  {"Ohio & Indiana Railroad"},
		"BT":   {"Boomtown", "Boom Town"},
		"LM":   {"Little Miami Railroad"},
	},
	"1849": {
		"SCE":  {"Corriere Etnee"},
		"SIGI": {"Ingegneria Giuseppe Incorpora", "Giuseppe Incorpora"},
		"CNM":  {"Navale Mediterranea"},
		"SMS":  {"Marittima Siciliana"},
	},
	"1860": { // the names 18xx.games uses
		"YARMOUTH": {"Yarmouth Harbour Company"},
		"COWES":    {"Cowes Marina and Harbour"},
		"RYDE":     {"Ryde Pier & Shipping Company"},
	},
	"1889 Shikkoku": {
		"DR": {"Dogo Railway"},
	},
	"18USA": {
		"P9": {"Boom Town"},
	},
}

// accents folds the accented letters of the printed Italian names.
var accents = strings.NewReplacer("À", "A", "È", "E", "É", "E", "Ì", "I", "Ò", "O", "Ù", "U")

// normalizePrivateName is normalizeCompanyToken for names of several words:
// "and" is dropped like "&", and accents do not matter.
func normalizePrivateName(name string) string {
	words := strings.Fields(strings.ReplaceAll(strings.ToUpper(name), "&", " & "))
	words = slices.DeleteFunc(words, func(w string) bool { return w == "AND" })
	return normalizeCompanyToken(accents.Replace(strings.Join(words, " ")))
}

// longNamePrefix is the fewest letters that may stand for a printed name.
const longNamePrefix = 3

// FindPrivate maps what a player typed to a private of the roster, in order:
// its ticker or ID; a common short form or the full name; the unique start of a
// ticker; the unique start of a full name. Case and punctuation do not matter.
// exact is false for the starts, which could also be meant for something else.
// Several matches return no private and the candidates' names.
func FindPrivate(roster []*PrivateCompany, variant, typed string) (found *PrivateCompany, candidates []string, exact bool) {
	raw := strings.ToUpper(strings.TrimSpace(typed))
	// The bank and the pool are entities of their own. A private called
	// "Bankrupt Railroad" must not swallow the typed name of the bank.
	if raw == "BANK" || raw == PoolOwner {
		return nil, nil, false
	}
	for _, private := range roster {
		if private.Name == raw || private.ID != "" && private.ID == raw {
			return private, nil, true
		}
	}
	needle := normalizePrivateName(raw)
	if needle == "" {
		return nil, nil, false
	}
	starts := func(name string, least int) bool {
		return len(needle) >= least && strings.HasPrefix(normalizePrivateName(name), needle)
	}
	long := func(p *PrivateCompany) []string {
		return append([]string{p.FullName}, privateAliases[variant][p.Name]...)
	}
	for tier, matches := range []func(p *PrivateCompany) bool{
		func(p *PrivateCompany) bool {
			return normalizePrivateName(p.Name) == needle || normalizePrivateName(p.ID) == needle
		},
		func(p *PrivateCompany) bool {
			return slices.ContainsFunc(long(p), func(name string) bool { return normalizePrivateName(name) == needle })
		},
		func(p *PrivateCompany) bool { return starts(p.Name, 1) || starts(p.ID, 1) },
		func(p *PrivateCompany) bool {
			return slices.ContainsFunc(long(p), func(name string) bool { return starts(name, longNamePrefix) })
		},
	} {
		var hits []*PrivateCompany
		for _, private := range roster {
			if matches(private) {
				hits = append(hits, private)
			}
		}
		switch len(hits) {
		case 0:
			continue
		case 1:
			return hits[0], nil, tier < 2
		}
		for _, private := range hits {
			candidates = append(candidates, private.Name)
		}
		return nil, candidates, false
	}
	return nil, nil, false
}
