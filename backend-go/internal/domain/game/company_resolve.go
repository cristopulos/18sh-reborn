// internal/domain/game/company_resolve.go
//
// Company-token resolution for typed commands. Corporations may contain
// non-alphanumeric characters (B&O, C&O, N&W). Players may omit or mistype
// those punctuation characters, so matching strips every non-alphanumeric
// character from both the typed token and each candidate, then applies
// case-insensitive exact/unique-prefix matching.
package game

import (
	"sort"
	"strings"
	"unicode"
)

// normalizeCompanyToken uppercases the token and drops everything that is not
// a letter or digit: "B&O" → "BO", "b-o" → "BO", "c&o" → "CO".
func normalizeCompanyToken(token string) string {
	var b strings.Builder
	for _, r := range token {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(unicode.ToUpper(r))
		}
	}
	return b.String()
}

// SameToken reports whether two tokens are the same name apart from case and
// punctuation ("bo" and "B&O").
func SameToken(a, b string) bool {
	return normalizeCompanyToken(a) != "" && normalizeCompanyToken(a) == normalizeCompanyToken(b)
}

// ResolveCompanyToken maps a typed company token to the canonical company key.
//
// Rules, in order:
//  1. exact case-insensitive match (canonical spelling, e.g. "B&O");
//  2. another printed ticker of a company in play (1830: NNH → NYNH);
//  3. exact normalized match ("bo" / "b&o" / "BO" → B&O);
//  4. unique normalized prefix ("ny" → NYC when unique).
//
// Ambiguous normalized matches return ok=false with the sorted candidate list
// so handlers can show the options. Player names are never involved here.
func (s *State) ResolveCompanyToken(token string) (name string, candidates []string, ok bool) {
	raw := strings.ToUpper(strings.TrimSpace(token))
	if raw == "" {
		return "", nil, false
	}
	if _, exists := s.Companies[raw]; exists {
		return raw, nil, true
	}
	if alias, ok := s.CompanyAlias(raw); ok && s.Companies[alias] != nil {
		return alias, nil, true
	}

	needle := normalizeCompanyToken(raw)
	if needle == "" {
		return "", nil, false
	}

	var exact []string
	var prefix []string
	for candidate := range s.Companies {
		normalized := normalizeCompanyToken(candidate)
		if normalized == "" {
			continue
		}
		switch {
		case normalized == needle:
			exact = append(exact, candidate)
		case strings.HasPrefix(normalized, needle):
			prefix = append(prefix, candidate)
		}
	}

	matches := exact
	if len(matches) == 0 {
		matches = prefix
	}
	switch len(matches) {
	case 0:
		return "", nil, false
	case 1:
		return matches[0], nil, true
	default:
		sort.Strings(matches)
		return "", matches, false
	}
}
