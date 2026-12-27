// internal/application/typed_trades.go
//
// Typed purchases and sales of shares and privates, and the examples that
// refusals of typed lines show.
package application

import (
	"fmt"
	"slices"
	"sort"
	"strconv"
	"strings"

	"18sh-backend/internal/domain/game"
)

// typedTrade is what a trade line says, before it is known what is traded.
type typedTrade struct {
	who, verb string // the trader ("" when missing); buy, sell or short
	plural    bool   // typed `buys`, the documented verb for shares
	target    string
	count     string // "" when not typed, "all"
	price     string // digits, "" when not typed
	atPrice   bool   // the price was written as a price per share (@75, at 75)
	loosely   bool   // `for 75`: per share or in total?
	source    string // the word after `from`
	to        string // the word after `to`
	starter   string // the word after `by`
	flat      bool
	total     bool
}

// readTrade sorts the words after the verb into a trade.
func (gs *GameService) readTrade(who, verb string, words []string) (trade typedTrade, why string) {
	trade = typedTrade{who: who, verb: verb}
	extra := func(word string) string {
		return fmt.Sprintf("%q is not recognised here — example: %s", word, gs.tradeExample(trade.who, verb, trade.target))
	}
	for i := 0; i < len(words); i++ {
		word, lower := words[i], strings.ToLower(words[i])
		next := ""
		if i+1 < len(words) {
			next = words[i+1]
		}
		named := gs.Knows(word)
		times := timesCount.FindStringSubmatch(word)
		switch {
		case strings.HasPrefix(word, "@"):
			if word == "@" {
				return trade, fmt.Sprintf("%q needs a price after it — example: %s", word, gs.tradeExample(trade.who, verb, trade.target))
			}
			if trade.price != "" {
				if !trade.atPrice && trade.count == "" && trade.target != "" && isNumber(trade.price) {
					who := strings.ToUpper(trade.who)
					if who == "" {
						who = gs.playerExample()
					}
					return trade, fmt.Sprintf("A number after %s is the price — put the share count before it: %s %ss %s %s %s",
						strings.ToUpper(trade.target), who, verb, trade.price, strings.ToUpper(trade.target), word)
				}
				return trade, extra(word)
			}
			trade.price, trade.atPrice = word[1:], true
		case !named && (lower == "at" || lower == "for") && isNumber(strings.TrimPrefix(next, "@")):
			if trade.price != "" {
				return trade, extra(next)
			}
			trade.price, trade.atPrice = strings.TrimPrefix(next, "@"), lower == "at" || strings.HasPrefix(next, "@")
			trade.loosely = !trade.atPrice
			i++
		case !named && (lower == "from" || lower == "to") && next != "":
			i++
			for fillerWords[strings.ToLower(next)] && !gs.Knows(next) && i+1 < len(words) {
				i++
				next = words[i]
			}
			// "bank pool", "open market", "initial offering", "PRR treasury"
			if i+1 < len(words) && slices.Contains([]string{"pool", "market", "offering", "treasury", "ipo"}, strings.ToLower(words[i+1])) {
				i++
				next = words[i]
			}
			if lower == "from" {
				trade.source = next
			} else {
				trade.to = next
			}
		case !named && lower == "by" && next != "":
			trade.starter = next
			i++
		case !named && lower == "flat" && verb == "sell":
			trade.flat = true
		case !named && lower == "total" && verb == "sell":
			trade.total = true
		case !named && lower == "all" && verb == "sell" && trade.count == "":
			trade.count = "all"
		case !named && fillerWords[lower]:
			if lower == "each" || lower == "apiece" {
				trade.loosely, trade.atPrice = false, true
			}
		case times != nil && trade.count == "":
			trade.count = times[1] + times[2]
		case isNumber(word) && trade.target == "" && trade.count == "":
			trade.count = word
		case isNumber(word) && trade.target != "" && trade.count == "" && trade.price == "" &&
			i+1 < len(words) && slices.Contains([]string{"share", "shares"}, strings.ToLower(words[i+1])):
			trade.count = word
			i++
		case isNumber(word) && trade.target != "" && trade.price == "":
			trade.price = word
		case gs.isPlayer(word) && trade.who == "":
			trade.who = word
		case trade.target == "" && !isNumber(word):
			trade.target = word
		default:
			return trade, extra(word)
		}
	}
	return trade, ""
}

// interpretTrade rewrites a purchase or sale of shares or of a private.
func (gs *GameService) interpretTrade(who, verb string, words []string, plural, privateWord bool) ([]string, string) {
	trade, why := gs.readTrade(who, verb, words)
	if why != "" {
		return nil, why
	}
	trade.plural = plural
	if trade.target == "" {
		return nil, fmt.Sprintf("What does %s %s? Example: %s", orSomebody(trade.who), verb, gs.tradeExample(trade.who, verb, ""))
	}
	if privateWord {
		private, candidates, _ := gs.private(trade.target)
		switch {
		case private != nil:
			return gs.privateTrade(trade, private)
		case len(candidates) > 1:
			return nil, ambiguous(strings.ToUpper(trade.target), candidates).Message
		case len(gs.privateRoster()) == 0:
			return nil, fmt.Sprintf("Variant %q has no private companies", gs.state.GameVariant)
		default:
			return nil, unknownPrivate(trade.target, candidates, gs.privateRoster()).Message
		}
	}
	private, asks, why := gs.tradesPrivate(trade)
	switch {
	case why != "":
		return nil, why
	case asks:
		return gs.privateTrade(trade, private)
	}
	return gs.shareTrade(trade)
}

func orSomebody(who string) string {
	if who == "" {
		return "the player"
	}
	return strings.ToUpper(who)
}

// tradesPrivate decides whether a trade is about a private or about shares.
// A name that a railroad also has means shares when a count comes before it;
// without the keyword or a count the line is refused and shows both forms.
func (gs *GameService) tradesPrivate(trade typedTrade) (*game.PrivateCompany, bool, string) {
	private, candidates, exact := gs.private(trade.target)
	company, companies, _ := gs.state.ResolveCompanyToken(trade.target)
	exactCompany := gs.exactCompany(trade.target)
	printed := gs.printed(trade.target)
	started := company != "" || len(companies) > 0
	switch {
	case trade.verb == "short":
		return nil, false, ""
	case private == nil && len(candidates) == 0:
		return nil, false, ""
	case exactCompany && !exact:
		return nil, false, ""
	case private != nil && (printed != "" || started):
		if trade.count != "" {
			return nil, false, "" // `ALICE buys 1 B&O`: a count before the name means shares
		}
		return nil, false, gs.sharedPrivateRefusal(trade, private)
	case exact && !exactCompany && printed == "":
		return private, true, ""
	case !exact && !started && printed == "":
		if private == nil {
			return nil, false, ambiguous(trade.target, candidates).Message
		}
		return private, true, ""
	case !exact && printed != "":
		return nil, false, ""
	case !exact:
		if private != nil {
			candidates = append(candidates, private.Name)
		}
		if company != "" {
			companies = []string{company}
		}
		return nil, false, ambiguous(trade.target, append(candidates, companies...)).Message
	}
	// A shared name is handled above; a private that fits no railroad was
	// returned above. This is the old private/railroad fallback, kept for the
	// exact spelling of a company that is not also a private.
	return nil, false, ""
}

// sharedPrivateRefusal refuses a private/railroad name that was typed without
// `private` or a share count, and shows both working lines.
func (gs *GameService) sharedPrivateRefusal(trade typedTrade, private *game.PrivateCompany) string {
	name := private.Name
	keyword := gs.privateKeyword(private)
	price := private.FaceValue
	if trade.price != "" {
		if n, err := strconv.Atoi(trade.price); err == nil && n >= 0 {
			price = n
		}
	}
	who := gs.traderExample(trade.who)
	var privateLine, shareLine string
	if trade.verb == "sell" {
		to := trade.to
		if to == "" || !gs.isEntity(to) {
			to = another(gs.playerNames(), who, "BOB")
		}
		privateLine = fmt.Sprintf("%s sell %s%s to %s %d", who, keyword, name, strings.ToUpper(to), price)
		shareLine = gs.shareExample(trade.who, "sell", name)
	} else if trade.who == "" {
		privateLine = fmt.Sprintf("buy %s%s %d", keyword, name, price)
		shareLine = gs.shareExample("", "buy", name)
	} else {
		privateLine = fmt.Sprintf("%s buy %s%s %d", who, keyword, name, price)
		shareLine = gs.shareExample(trade.who, trade.verb, name)
	}
	return fmt.Sprintf("%s is both a private and a railroad — for the private: %s — for shares: %s",
		name, privateLine, shareLine)
}

// privateTrade rewrites a trade of a private to `BUYER buy PRIVATE PRICE`.
func (gs *GameService) privateTrade(trade typedTrade, private *game.PrivateCompany) ([]string, string) {
	name := gs.privateTicker(private)
	price := private.FaceValue
	if trade.price != "" {
		price, _ = strconv.Atoi(trade.price)
	}
	who := strings.ToUpper(trade.who)
	if n, err := strconv.Atoi(trade.count); err == nil && n != 1 || trade.count == "all" {
		return nil, fmt.Sprintf("%s is a private company, there is only one — example: %s buy %s%s %d", private.Name, gs.traderExample(trade.who), gs.privateKeyword(private), private.Name, price)
	}
	if trade.verb == "sell" && gs.is1860() {
		return gs.sellPrivateTrade1860(trade, private)
	}
	if trade.verb == "sell" {
		buyer := trade.to
		switch {
		case who != "" && private.Owner != who:
			return nil, gs.privateOwnership(private)
		case buyer == "" || !gs.isEntity(buyer):
			return nil, fmt.Sprintf("Who buys %s? The buyer comes first — example: %s buy %s%s %d", private.Name, gs.companyExample(), gs.privateKeyword(private), private.Name, price)
		case trade.price == "":
			return nil, fmt.Sprintf("%s needs the agreed price — example: %s buy %s%s %d", private.Name, strings.ToUpper(buyer), gs.privateKeyword(private), private.Name, price)
		}
		return []string{buyer, "buy", name, trade.price}, ""
	}
	if gs.isEntity(trade.source) && !strings.EqualFold(trade.source, private.Owner) || trade.source != "" && !gs.isEntity(trade.source) && private.Owner != "" {
		return nil, gs.privateOwnership(private)
	}
	var out []string
	if trade.who != "" {
		out = append(out, trade.who)
	}
	out = append(out, "buy", name)
	if trade.price != "" {
		out = append(out, trade.price)
	}
	if trade.starter != "" {
		out = append(out, "by", trade.starter)
	}
	return out, ""
}

// privateTicker is the unmistakable name of a private: its ID where a
// corporation may have the same ticker (1889 TR).
func (gs *GameService) privateTicker(private *game.PrivateCompany) string {
	if private.ID != "" && !gs.is1860() {
		return private.ID
	}
	return private.Name
}

func (gs *GameService) privateOwnership(private *game.PrivateCompany) string {
	if private.Owner == "" {
		return fmt.Sprintf("Nobody owns the private %s yet — example: %s buy %s%s %d", private.Name, gs.playerExample(), gs.privateKeyword(private), private.Name, private.FaceValue)
	}
	return fmt.Sprintf("The private %s is owned by %s", private.Name, private.Owner)
}

// shareTrade rewrites a trade of shares to the strict grammar.
func (gs *GameService) shareTrade(trade typedTrade) ([]string, string) {
	who := strings.ToUpper(trade.who)
	company, companies, ok := gs.state.ResolveCompanyToken(trade.target)
	switch {
	case ok:
	case len(companies) > 1:
		return nil, ambiguous(trade.target, companies).Message
	case gs.printed(trade.target) != "":
		return nil, gs.notStarted(gs.printed(trade.target))
	default:
		return nil, gs.unknownTarget(trade)
	}
	if trade.who == "" {
		return nil, fmt.Sprintf("Who %ss? The name comes first — example: %s", trade.verb, gs.shareExample("", trade.verb, company))
	}
	count := trade.count
	switch {
	case count == "all":
		held := gs.state.GetSharesHeld(who, company)
		if held == 0 {
			return nil, fmt.Sprintf("%s has no %s shares", who, company)
		}
		count = strconv.Itoa(held)
	case count == "":
		count = "1"
	}
	if trade.loosely && count != "1" && !trade.total {
		n, _ := strconv.Atoi(count)
		each, _ := strconv.Atoi(trade.price)
		if n > 1 && each%n == 0 {
			return nil, fmt.Sprintf("Is $%d per share or for all %d? Give the price per share: %s %ss %d %s @%d or @%d", each, n, who, trade.verb, n, company, each, each/n)
		}
		return nil, fmt.Sprintf("Give the price per share: %s %ss %s %s @%d", who, trade.verb, count, company, each)
	}
	if isBank := slices.Contains([]string{"bank", "pool", "market"}, strings.ToLower(trade.to)); trade.to != "" && !isBank {
		if gs.rules().MAEnabled && trade.verb == "sell" && gs.isPlayer(trade.to) {
			return nil, fmt.Sprintf("Shares go to another player only in the M&A round — %s transfer %s %s to %s", who, count, company, strings.ToUpper(trade.to))
		}
		return nil, fmt.Sprintf("Shares are sold to the bank pool, not to %s — example: %s", strings.ToUpper(trade.to), gs.shareExample(who, trade.verb, company))
	}
	if trade.starter != "" {
		return nil, fmt.Sprintf("%q is not recognised here — example: %s", "by", gs.shareExample(who, trade.verb, company))
	}

	out := []string{trade.who, trade.verb + "s", count, company}
	if trade.verb == "short" {
		out[1] = "short"
	}
	if trade.price != "" {
		out = append(out, "@"+trade.price)
	}
	if trade.flat {
		out = append(out, "flat")
	}
	if trade.total {
		out = append(out, "total")
	}
	if trade.source == "" || trade.verb != "buy" {
		if trade.source != "" && !strings.EqualFold(trade.source, trade.who) {
			return nil, fmt.Sprintf("%q is not recognised here — example: %s", "from", gs.shareExample(who, trade.verb, company))
		}
		return out, ""
	}
	source, why := gs.shareSource(trade, company)
	if why != "" {
		return nil, why
	}
	return append(out, "from", source), ""
}

// shareSource maps the words for the bank, the pool and the unsold stock to the
// source of the strict grammar.
func (gs *GameService) shareSource(trade typedTrade, company string) (source, why string) {
	switch word := strings.ToLower(trade.source); word {
	case "bank":
		return "BANK", ""
	case "pool", "market":
		return game.PoolOwner, ""
	case "ipo", "offering", "treasury", "company", "corporation", "corp", "itself":
		comp := gs.state.Companies[company]
		if gs.rules().Chartered.Enabled && comp.Chartered && trade.price == "" {
			unsold, redeemed := gs.state.GetSharesHeld(company, company), gs.state.GetSharesHeld(game.RedeemedOwner, company)
			fromIPO := word == "ipo" || word == "offering"
			if fromIPO && unsold == 0 || !fromIPO && unsold > 0 && redeemed > 0 {
				return "", fmt.Sprintf("%s has %d shares in the IPO at $%d and %d redeemed shares at $%d — name the price: %s buys 1 %s @%d from %s",
					company, unsold, comp.Par, redeemed, comp.Value, strings.ToUpper(trade.who), company, comp.Value, company)
			}
		}
		return company, ""
	}
	if name, _, ok := gs.state.ResolveCompanyToken(trade.source); ok && name == company {
		return company, ""
	}
	return "", fmt.Sprintf("%s shares come from the bank pool or from %s, not from %s — example: %s",
		company, gs.shareSourceLabel(company), strings.ToUpper(trade.source), gs.shareExample(trade.who, "buy", company))
}

// unknownTarget refuses a trade of something that does not exist.
func (gs *GameService) unknownTarget(trade typedTrade) string {
	word := strings.ToUpper(trade.target)
	if gs.isPlayer(word) {
		return fmt.Sprintf("%s is a player — example: %s", word, gs.tradeExample(trade.who, trade.verb, ""))
	}
	var names []string
	for _, name := range gs.companiesInPlay() {
		names = append(names, name)
	}
	list := "no company has started yet"
	if len(names) > 0 {
		list = "in play: " + strings.Join(names, ", ")
	}
	what := "company or private"
	if trade.verb == "buy" {
		var open []string
		for _, private := range gs.privateRoster() {
			if !private.Closed {
				open = append(open, private.Name)
			}
		}
		names = append(names, open...)
		if len(open) > 0 && trade.count == "" && !trade.plural {
			list += "; privates: " + strings.Join(open, ", ")
		}
	} else {
		what = "company"
	}
	text := fmt.Sprintf("There is no %s %s", what, word)
	if near := nearest(word, names); near != "" {
		return fmt.Sprintf("%s — did you mean %s? Example: %s", text, near, gs.tradeExample(trade.who, trade.verb, near))
	}
	return fmt.Sprintf("%s (%s) — example: %s", text, list, gs.tradeExample(trade.who, trade.verb, ""))
}

// unknownName refuses a name that is neither a player nor a company.
func (gs *GameService) unknownName(typed, verb string) string {
	typed = strings.ToUpper(typed)
	players, companies := gs.playerNames(), gs.companiesInPlay()
	names := slices.Concat(players, companies)
	if slices.Contains(companies, typed) && verb == "remove" {
		return fmt.Sprintf("%s is a company, not a player — use close %s", typed, typed)
	}
	if printed := gs.printed(typed); printed != "" {
		if slices.Contains(companies, printed) && verb == "remove" {
			return fmt.Sprintf("%s is a company, not a player — use close %s", printed, printed)
		}
		return gs.notStarted(printed)
	}
	if len(players) == 0 {
		return fmt.Sprintf("There is no player %s — add the players first, for example: player %s 600", typed, strings.ReplaceAll(typed, " ", ""))
	}
	kind := "player or company"
	switch verb {
	case "sell", "pass", "rescue", "remove", "par", "exchange":
		kind, names = "player", players
	case "done", "revenue", "withhold", "dividends", "halfdividends", "loan", "repay", "issue", "value", "split", "interest", "convert", "train", "discard":
		kind, names = "company", companies
	}
	text := fmt.Sprintf("There is no %s %s", kind, typed)
	if near := nearest(typed, names); near != "" {
		return fmt.Sprintf("%s — did you mean %s?", text, near)
	}
	if len(names) == 0 {
		return text + " — no company has started yet"
	}
	return fmt.Sprintf("%s — use one of: %s", text, strings.Join(names, ", "))
}

// notStarted refuses a line about a corporation that is not in play yet.
func (gs *GameService) notStarted(company string) string {
	if gone := gs.state.OutOfPlay(company); gone != "" {
		return gone
	}
	verb := "par"
	if gs.rules().TrackerMode() {
		verb = "float"
	}
	return fmt.Sprintf("%s has not started — start it with, for example: %s", company, gs.usage(verb, company, ""))
}

// nearest returns the one name that a typed word is a small slip away from.
func nearest(typed string, names []string) string {
	best, found, tied := 3, "", false
	for _, name := range names {
		limit := 1
		if min(len(typed), len(name)) >= 5 {
			limit = 2
		}
		distance := slips(typed, name)
		if len(typed) >= 2 && strings.HasPrefix(name, typed) {
			distance = 1
		}
		switch {
		case distance > limit:
		case distance < best:
			best, found, tied = distance, name, false
		case distance == best && name != found:
			tied = true
		}
	}
	if tied {
		return ""
	}
	return found
}

// slips counts the letters to add, drop, change or swap to get from a to b.
func slips(a, b string) int {
	x, y := []rune(a), []rune(b)
	rows := make([][]int, len(x)+1)
	for i := range rows {
		rows[i] = make([]int, len(y)+1)
		rows[i][0] = i
	}
	for j := range rows[0] {
		rows[0][j] = j
	}
	for i := 1; i <= len(x); i++ {
		for j := 1; j <= len(y); j++ {
			change := 1
			if x[i-1] == y[j-1] {
				change = 0
			}
			rows[i][j] = min(rows[i-1][j]+1, rows[i][j-1]+1, rows[i-1][j-1]+change)
			if i > 1 && j > 1 && x[i-1] == y[j-2] && x[i-2] == y[j-1] {
				rows[i][j] = min(rows[i][j], rows[i-2][j-2]+1)
			}
		}
	}
	return rows[len(x)][len(y)]
}

func (gs *GameService) playerNames() []string {
	names := make([]string, 0, len(gs.state.Players))
	for name := range gs.state.Players {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func (gs *GameService) companiesInPlay() []string {
	var names []string
	for name, company := range gs.state.Companies {
		if company.Status != game.CompanyStatusLiquidated {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	return names
}

// playerExample is the player an example is about: the one to move.
func (gs *GameService) playerExample() string {
	if name := gs.state.PlayerToMove(); name != "" {
		return name
	}
	if names := gs.playerNames(); len(names) > 0 {
		return names[0]
	}
	return "ALICE"
}

// traderExample is the trader who was typed, or the player to move.
func (gs *GameService) traderExample(who string) string {
	if who != "" && gs.isEntity(who) {
		return strings.ToUpper(who)
	}
	return gs.playerExample()
}

// companyExample is the company an example is about.
func (gs *GameService) companyExample() string {
	if gs.state.ActiveCompany != "" {
		return gs.state.ActiveCompany
	}
	if names := gs.companiesInPlay(); len(names) > 0 {
		return names[0]
	}
	for _, name := range []string{"PRR", "NYC"} {
		if gs.printed(name) != "" {
			return name
		}
	}
	if colored := game.UnfloatedColoredCompanies(gs.state.GameVariant, gs.state); len(colored) > 0 {
		return colored[0].Ticker
	}
	return "PRR"
}

// companyBuyer reports whether who names a company rather than a player.
func (gs *GameService) companyBuyer(who string) bool {
	if who == "" || gs.isPlayer(who) {
		return false
	}
	return gs.inPlay(who) || gs.printed(who) != ""
}

// companiesCannotBuyShares reports whether companies are barred from buying
// shares in this variant (1830, 1889, 1849, 1860 and 1862).
func (gs *GameService) companiesCannotBuyShares() bool {
	return gs.rules().Market.PlayersOnlyTrade || gs.rules().LastCertificate || gs.rules().Chartered.Enabled
}

// tradeExample shows a correct trade, of the typed company or private if it
// exists.
func (gs *GameService) tradeExample(who, verb, target string) string {
	if private, _, _ := gs.private(target); target != "" && private != nil && !gs.inPlay(target) && verb == "buy" {
		return fmt.Sprintf("%s buy %s%s %d", gs.traderExample(who), gs.privateKeyword(private), private.Name, private.FaceValue)
	}
	if target == "" && verb == "buy" && len(gs.companiesInPlay()) == 0 {
		for _, private := range gs.privateRoster() {
			if private.Owner == "" && !private.Closed {
				return fmt.Sprintf("%s buy %s%s %d", gs.traderExample(who), gs.privateKeyword(private), private.Name, private.FaceValue)
			}
		}
	}
	if verb == "buy" && gs.companyBuyer(who) && gs.companiesCannotBuyShares() {
		if gs.is1860() {
			return fmt.Sprintf("%s buys a %s", strings.ToUpper(who), gs.state.NextNewTrain1860().Name)
		}
		if player := gs.playerExample(); player != "" {
			return gs.shareExample(player, verb, target)
		}
	}
	return gs.shareExample(who, verb, target)
}

// shareExample shows a correct trade of shares that the company really has.
func (gs *GameService) shareExample(who, verb, target string) string {
	company, _, ok := gs.state.ResolveCompanyToken(target)
	if !ok {
		if company = gs.printed(target); company == "" {
			company = gs.companyExample()
		}
	}
	example := fmt.Sprintf("%s %ss 1 %s", gs.traderExample(who), verb, company)
	if verb == "short" {
		return fmt.Sprintf("%s short 1 %s", gs.traderExample(who), company)
	}
	if verb == "buy" && gs.rules().Market.Active() && gs.state.GetPoolShares(company) == 0 {
		return example + " from " + company
	}
	return example
}

// usage shows a correct command with the game's own names and prices.
func (gs *GameService) usage(verb, subject, player string) string {
	company := subject
	if company == "" {
		company = gs.companyExample()
	}
	company = strings.ToUpper(company)
	if player == "" {
		player = gs.playerExample()
	}
	player = strings.ToUpper(player)
	if gs.is1860() {
		if example := gs.usage1860(verb, company, player); example != "" {
			return example
		}
	}
	price := 100
	if menu := gs.rules().ParMenu(); len(menu) > 0 {
		price = menu[len(menu)/2]
	}
	switch verb {
	case "buy", "sell", "short":
		return gs.tradeExample(subject, verb, "")
	case "give", "pay":
		if subject == "" {
			company = player
		}
		return fmt.Sprintf("%s give 50 to %s", company, another(gs.playerNames(), company, "BOB"))
	case "par":
		return fmt.Sprintf("%s par %d %s", company, price, player)
	case "float":
		if !gs.rules().TrackerMode() {
			return fmt.Sprintf("%s float 0", company)
		}
		return fmt.Sprintf("%s float 1000", company)
	case "value":
		return fmt.Sprintf("%s value %d", company, price)
	case "revenue":
		return company + " revenue 120 dividend"
	case "dividends", "halfdividends":
		return company + " " + verb + " 120"
	case "cash", "income":
		if subject == "" {
			company = player
		}
		return company + " " + verb + map[string]string{"cash": " +50", "income": " 20"}[verb]
	case "take", "loan":
		return company + " loan 1"
	case "repay", "issue", "redeem":
		return company + " " + verb + " 1"
	case "split":
		return company + " split 10"
	case "hudson":
		return company + " hudson 120"
	case "tokens":
		return company + " tokens 3"
	case "liquidate":
		return company + " liquidate 100"
	case "acquire":
		return fmt.Sprintf("%s acquire %s 100", company, another(gs.companiesInPlay(), company, "NYC"))
	case "transfer":
		if gs.isPlayer(subject) {
			player = strings.ToUpper(subject)
		}
		return fmt.Sprintf("%s transfer 1 %s to %s", player, gs.companyExample(), another(gs.playerNames(), player, "BOB"))
	case "merges":
		return fmt.Sprintf("merge %s + %s", company, another(gs.companiesInPlay(), company, "NYC"))
	}
	return ""
}

// another returns a name other than the given one, or the fallback.
func another(names []string, not, fallback string) string {
	for _, name := range names {
		if name != not {
			return name
		}
	}
	return fallback
}

// nearestVerb returns the one verb that a typed word is a letter away from.
func (gs *GameService) nearestVerb(typed string) string {
	found := ""
	for word, verb := range typedVerbs {
		if len(word) <= 2 || slips(typed, word) > 1 || verb == found {
			continue
		}
		if found != "" {
			return ""
		}
		found = verb
	}
	return found
}

// explain adds an example to a line whose command is clear but whose rest is
// missing or malformed. It returns "" when there is nothing to add.
func (gs *GameService) explain(words []string, strict *game.Command) string {
	if len(words) < 2 {
		return ""
	}
	verb, subject := gs.typedVerb(words[1]), words[0]
	if verb == "" {
		if !gs.Knows(subject) {
			return ""
		}
		text := fmt.Sprintf("%q is not a command", words[1])
		if example := gs.usage(gs.nearestVerb(strings.ToLower(words[1])), subject, ""); example != "" {
			return fmt.Sprintf("%s — did you mean: %s", text, example)
		}
		return text + " — type help for the commands"
	}
	example := gs.usage(verb, subject, "")
	switch {
	case example == "":
		return ""
	case strict != nil:
		return fmt.Sprintf("Invalid command: %s — example: %s", getString(strict.Params, "error"), example)
	}
	return fmt.Sprintf("%s is not complete — example: %s", strings.Join(words, " "), example)
}
