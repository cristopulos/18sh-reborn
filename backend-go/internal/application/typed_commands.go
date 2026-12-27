// internal/application/typed_commands.go
//
// What a person types at the table. The strict grammar lives in the domain
// parser and always wins: a line it understands, with names the game knows, is
// never reinterpreted. Any other line is rewritten to the strict grammar where
// it can mean only one thing, or refused with what is wrong and an example that
// uses the game's own names. Nothing here changes the game.
package application

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"18sh-backend/internal/domain/game"
)

// typedVerbs maps what people type after a name to the strict verb.
var typedVerbs = map[string]string{
	"buy": "buy", "buys": "buy", "b": "buy", "bought": "buy", "purchase": "buy", "purchases": "buy",
	"sell": "sell", "sells": "sell", "s": "sell", "sold": "sell",
	"short": "short", "shorts": "short", "shorted": "short",
	"give": "give", "gives": "give", "gave": "give", "pay": "pay", "pays": "pay", "paid": "pay",
	"pass": "pass", "passes": "pass", "passed": "pass",
	"done": "done", "finished": "done", "finishes": "done", "finish": "done", "end": "done", "ends": "done",
	"par": "par", "pars": "par", "parred": "par",
	"float": "float", "floats": "float", "floated": "float", "f": "float",
	"value": "value", "val": "value", "v": "value", "price": "value",
	"cash": "cash", "c": "cash", "income": "income", "i": "income",
	"revenue": "revenue", "rev": "revenue", "runs": "revenue", "run": "revenue", "earns": "revenue",
	"withhold": "withhold", "withholds": "withhold", "withheld": "withhold", "keeps": "withhold", "retains": "withhold",
	"dividends": "dividends", "dividend": "dividends", "div": "dividends", "d": "dividends",
	"halfdividends": "halfdividends", "halfdividend": "halfdividends", "half": "halfdividends",
	"take": "take", "takes": "take", "loan": "loan", "loans": "loan", "ln": "loan",
	"repay": "repay", "repays": "repay", "rep": "repay", "interest": "interest", "int": "interest",
	"issue": "issue", "issues": "issue", "redeem": "redeem", "redeems": "redeem",
	"split": "split", "splits": "split", "convert": "convert", "converts": "convert",
	"transfer": "transfer", "transfers": "transfer",
	"liquidate": "liquidate", "liquidates": "liquidate", "liq": "liquidate",
	"acquire": "acquire", "acq": "acquire", "acquires": "acquires", "merge": "merges", "merges": "merges",
	"close": "close", "closes": "close", "tokens": "tokens", "hudson": "hudson",
	"refinance": "refinance", "refinances": "refinance", "trainless": "trainless",
	"etoken": "etoken", "rescue": "rescue", "red": "red", "unred": "unred", "bankrupt": "bankrupt",
}

// fillerWords carry no meaning between the parts of a trade.
var fillerWords = map[string]bool{
	"a": true, "an": true, "the": true, "of": true, "in": true, "share": true, "shares": true, "stock": true,
	"cert": true, "certs": true, "certificate": true, "certificates": true, "each": true, "apiece": true,
}

// roundWords maps the ways to name a round to its short form.
var roundWords = map[string]string{
	"sr": "SR", "stock": "SR", "or": "OR", "operating": "OR", "operation": "OR",
	"ma": "MA", "m&a": "MA", "merger": "MA", "mergers": "MA",
}

// revenueWords maps the ways to say what happens to revenue to the decision.
var revenueWords = map[string]string{
	"keep": "keep", "keeps": "keep", "kept": "keep", "k": "keep", "withhold": "keep", "withholds": "keep", "withheld": "keep",
	"retain": "keep", "retains": "keep", "retained": "keep",
	"dividend": "dividend", "dividends": "dividend", "div": "dividend", "d": "dividend", "pay": "dividend", "pays": "dividend",
	"paid": "dividend", "payout": "dividend", "full": "dividend", "distribute": "dividend",
	"half": "half", "halfdividend": "half", "halfdividends": "half", "halfdiv": "half", "halfpay": "half",
}

var (
	typedAmount    = regexp.MustCompile(`^(@?)([+-]?)(?:\$|£|¥|L\.)?([+-]?)(\d{1,3}(?:,\d{3})+|\d+)$`)
	gluedCount     = regexp.MustCompile(`(?i)^(buys?|sells?|b|s)(\d+)$`)
	timesCount     = regexp.MustCompile(`(?i)^(?:(\d+)x|x(\d+))$`)
	signedCashOnly = regexp.MustCompile(`^[+-]\d+$`)
)

// Parse reads one typed line. It returns the command, or a refusal that
// explains the line, or neither when the line looks like no command at all.
func (gs *GameService) Parse(line string) (*game.Command, *game.Result) {
	words := strings.Fields(line)
	if len(words) == 0 {
		return nil, nil
	}
	// `buys` is the same verb as `buy` at the start of a private purchase too.
	if strings.EqualFold(words[0], "buys") && !gs.Knows(words[0]) {
		words[0] = "buy"
	}
	words, privateWord := gs.takePrivateWord(words)
	if len(words) == 0 {
		return nil, nil
	}
	strict := gs.parseWords(words)
	if gs.acceptStrict(strict, words, privateWord) {
		return strict, nil
	}
	refused := func(why string) (*game.Command, *game.Result) {
		res := game.NewResult(false, why, false)
		gs.useCurrency(res)
		return nil, res
	}

	words = gs.tidy(words)
	if cmd := gs.parseWords(words); gs.acceptStrict(cmd, words, privateWord) {
		return cmd, nil
	}
	rewritten, why := gs.interpret(words, privateWord)
	if why != "" {
		return refused(why)
	}
	if rewritten != nil {
		if cmd := gs.parseWords(rewritten); cmd != nil && cmd.Type != game.CmdInvalid {
			return cmd, nil
		}
		words = rewritten
	}
	if strict == nil || strict.Type == game.CmdInvalid {
		if why := gs.explain(words, strict); why != "" {
			return refused(why)
		}
	}
	return strict, nil
}

// acceptStrict reports whether a strictly parsed command can be returned as
// it is. A shared private/railroad name typed as shares without a count before
// it goes to interpretTrade, which refuses it and shows both lines.
func (gs *GameService) acceptStrict(cmd *game.Command, words []string, privateWord bool) bool {
	if !gs.understoodAs(cmd, privateWord) || (privateWord && cmd.Type != game.CmdBuyPrivate) {
		return false
	}
	if !privateWord && (cmd.Type == game.CmdBuyShares || cmd.Type == game.CmdSellShares || cmd.Type == game.CmdShortShares) {
		name := getString(cmd.Params, "company")
		private, _, _ := gs.private(name)
		if private != nil && gs.nameFitsRailroad(name) && !gs.countBeforeTarget(words) {
			return false
		}
	}
	if privateWord {
		gs.canonicalPrivate(cmd)
	}
	return true
}

// countBeforeTarget reports whether the words after the entity verb start with
// a share count (as in `ALICE buys 1 B&O`).
func (gs *GameService) countBeforeTarget(words []string) bool {
	if len(words) < 3 {
		return false
	}
	verb := typedVerbs[strings.ToLower(words[1])]
	if verb != "buy" && verb != "sell" && verb != "short" {
		return false
	}
	for _, word := range words[2:] {
		lower := strings.ToLower(word)
		if fillerWords[lower] {
			continue
		}
		if timesCount.MatchString(word) {
			return true
		}
		n, err := strconv.Atoi(word)
		return err == nil && n > 0
	}
	return false
}

// canonicalPrivate replaces a keyword-typed private name or alias with the
// private's own token, so `buy private BO` and `buys private BO` agree.
func (gs *GameService) canonicalPrivate(cmd *game.Command) {
	if cmd == nil || cmd.Type != game.CmdBuyPrivate {
		return
	}
	name := getString(cmd.Params, "company")
	if name == "" {
		return
	}
	// Only an exact name or ID is canonicalised. A loose match (the unique
	// start of another name) must keep the typed word, so the dispatcher
	// resolves it exactly as the same line without the keyword would.
	private, _, exact := gs.private(name)
	if private == nil || !exact {
		return
	}
	token := private.Name
	if private.ID != "" {
		token = private.ID
	}
	cmd.Params["company"] = token
}

// takePrivateWord removes the optional word `private` right after buy, buys,
// sell or sells (or after the global buy): `ALICE buys private B&O 220`.
// Elsewhere it is an ordinary name, so a player or company called PRIVATE
// keeps working.
func (gs *GameService) takePrivateWord(words []string) ([]string, bool) {
	if len(words) >= 2 && strings.EqualFold(words[0], "buy") && strings.EqualFold(words[1], "private") {
		return slices.Delete(slices.Clone(words), 1, 2), true
	}
	if len(words) >= 3 {
		verb := strings.ToLower(words[1])
		if (verb == "buy" || verb == "buys" || verb == "sell" || verb == "sells") && strings.EqualFold(words[2], "private") {
			return slices.Delete(slices.Clone(words), 2, 3), true
		}
	}
	return words, false
}

// parseWords runs the strict grammar. A line that starts with the exact name of
// a player or company and a verb is about them, even when the name is also a
// command word (a player P: `P buys 2 PRR`).
func (gs *GameService) parseWords(words []string) *game.Command {
	if len(words) >= 2 && gs.typedVerb(words[1]) != "" && gs.Knows(words[0]) {
		return gs.strict(words, game.ParseEntityCommandParts(words))
	}
	return gs.strict(words, game.ParseCommandParts(words))
}

// strict drops a strict reading that lost words of an 1860 line.
func (gs *GameService) strict(words []string, cmd *game.Command) *game.Command {
	if gs.lostWords1860(words, cmd) {
		return nil
	}
	return cmd
}

// Knows reports whether a word is the exact name of a player or company.
func (gs *GameService) Knows(word string) bool {
	name := strings.ToUpper(word)
	return gs.state.Players[name] != nil || gs.state.Companies[name] != nil
}

func (gs *GameService) isPlayer(word string) bool {
	return gs.state.Players[strings.ToUpper(word)] != nil
}

// inPlay reports whether a word names one company of the game, or the start of
// several (the handlers then list them).
func (gs *GameService) inPlay(word string) bool {
	_, candidates, ok := gs.state.ResolveCompanyToken(word)
	return ok || len(candidates) > 1
}

// printed returns the variant's own company of that name, in play or not.
func (gs *GameService) printed(word string) string {
	if alias, ok := gs.state.CompanyAlias(word); ok {
		return alias
	}
	name, _ := game.PrintedCorporation(gs.state.GameVariant, word)
	return name
}

func (gs *GameService) isEntity(word string) bool {
	return gs.isPlayer(word) || gs.inPlay(word)
}

func (gs *GameService) private(word string) (found *game.PrivateCompany, candidates []string, exact bool) {
	return game.FindPrivate(gs.privateRoster(), gs.state.GameVariant, word)
}

// understood reports whether a strictly parsed command names only players,
// companies, privates, rounds and decisions that exist.
func (gs *GameService) understood(cmd *game.Command) bool {
	return gs.understoodAs(cmd, false)
}

func (gs *GameService) understoodAs(cmd *game.Command, privateWord bool) bool {
	if cmd == nil || cmd.Type == game.CmdInvalid {
		return false
	}
	str := func(key string) string { return getString(cmd.Params, key) }
	player := func(key string) bool { return str(key) == "" || gs.isPlayer(str(key)) }
	if gs.is1860() {
		if ok, known := gs.understood1860(cmd); known {
			return ok
		}
	}
	switch cmd.Type {
	case game.CmdAddPlayer, game.CmdAddCompany, game.CmdBuyToken:
		return true
	case game.CmdRemovePlayer, game.CmdPass, game.CmdRescue:
		return gs.isPlayer(str("name") + str("player"))
	case game.CmdAdjustCash, game.CmdSetIncome:
		return gs.isEntity(str("entity"))
	case game.CmdTransferCash:
		return gs.isEntity(str("from")) && gs.isEntity(str("to"))
	case game.CmdBuyShares:
		source := str("source")
		return gs.isEntity(str("buyer")) && gs.inPlay(str("company")) && !gs.privateNotShares(str("company")) &&
			(source == "" || source == "BANK" || source == game.PoolOwner || !gs.isPlayer(source) && gs.inPlay(source))
	case game.CmdSellShares:
		return gs.isEntity(str("seller")) && gs.inPlay(str("company"))
	case game.CmdShortShares:
		return gs.isPlayer(str("player")) && gs.inPlay(str("company"))
	case game.CmdTransferShares:
		return gs.isPlayer(str("from")) && gs.isPlayer(str("to")) && gs.inPlay(str("company"))
	case game.CmdBuyPrivate:
		return gs.understoodPrivatePurchase(cmd, privateWord)
	case game.CmdSetPar:
		return player("president") && player("starter") && !gs.isPlayer(str("company"))
	case game.CmdPayRevenue:
		return gs.inPlay(str("company")) && slices.Contains([]string{"keep", "dividend", "div", "d", "half", "halfdividend", "halfdiv"}, str("decision"))
	case game.CmdNextRound:
		return slices.Contains([]string{"SR", "OR", "MA", "AR", "DRAFT"}, strings.ToUpper(str("round")))
	case game.CmdMerge:
		return gs.inPlay(str("absorbed")) && gs.inPlay(str("survivor")) && player("initiator")
	case game.CmdRemoveCompany:
		private, candidates, _ := gs.private(str("name"))
		return private != nil || len(candidates) > 1 || gs.inPlay(str("name")) || gs.printed(str("name")) != ""
	case game.CmdSetTurnOrder:
		names, _ := cmd.Params["players"].([]string)
		return !slices.ContainsFunc(names, func(name string) bool { return !gs.isPlayer(name) })
	}
	for _, key := range companyTokenParams[cmd.Type] {
		if name := str(key); name != "" && !gs.inPlay(name) {
			return false
		}
	}
	return true
}

// privateNotShares reports whether a word that starts a company's name is the
// exact name of a private (18USA P1 …).
func (gs *GameService) privateNotShares(word string) bool {
	_, _, exact := gs.private(word)
	return exact && !gs.exactCompany(word)
}

// nameFitsRailroad reports whether a word names a printed corporation or one in
// play (including a railroad started under a private company's own name).
func (gs *GameService) nameFitsRailroad(word string) bool {
	if word == "" {
		return false
	}
	if gs.printed(word) != "" {
		return true
	}
	company, companies, _ := gs.state.ResolveCompanyToken(word)
	return company != "" || len(companies) > 0
}

// privateKeyword returns "private " when the private's own name is also a
// railroad's, so an example line must name it with the keyword.
func (gs *GameService) privateKeyword(private *game.PrivateCompany) string {
	if private != nil && gs.nameFitsRailroad(private.Name) {
		return "private "
	}
	return ""
}

// exactCompany reports whether a word names a company in full, apart from case
// and punctuation.
func (gs *GameService) exactCompany(word string) bool {
	name, _, ok := gs.state.ResolveCompanyToken(word)
	if alias, known := gs.state.CompanyAlias(word); ok && known && alias == name {
		return true
	}
	return ok && game.SameToken(name, word)
}

// understoodPrivatePurchase checks `buy PRIVATE PLAYER PRICE` in its strict
// forms. Those are always about a private, but a name that a railroad also has
// means the private only with the keyword (or a count before it, for shares);
// without it the typed reader refuses and shows both lines.
func (gs *GameService) understoodPrivatePurchase(cmd *game.Command, privateWord bool) bool {
	name, buyer, starter := getString(cmd.Params, "company"), getString(cmd.Params, "player"), getString(cmd.Params, "starter")
	if starter != "" && !gs.isPlayer(starter) || buyer != "" && !gs.isEntity(buyer) {
		return false
	}
	if name == "" {
		return true
	}
	private, _, exact := gs.private(name)
	if !exact {
		if _, hasPrice := cmd.Params["price"]; hasPrice {
			price := strconv.Itoa(getInt(cmd.Params, "price"))
			if full, _, _ := gs.private(name + " " + price); full != nil && private != nil && full.Name == private.Name {
				return false // `Big 4`: the number is part of the private's name
			}
		}
	}
	if privateWord {
		return private != nil // the keyword always means the private
	}
	if private != nil && gs.nameFitsRailroad(name) {
		return false // shared name without `private` is refused by interpretTrade
	}
	switch {
	case private == nil:
		return false
	case buyer != "" && !gs.isPlayer(buyer):
		return true // companies buy privates, not shares, with this verb
	case !exact:
		return !gs.inPlay(name) && !gs.isPlayer(name)
	case !gs.exactCompany(name):
		return true
	}
	_, priced := cmd.Params["price"]
	resale := priced && gs.rules().PrivatePurchase.BetweenPlayers
	return !private.Closed && (private.Owner == "" || resale)
}

// tidy cleans amounts ($1,000), punctuation (ALICE,) and split names (B & O,
// Delaware & Hudson) without changing what the line says.
func (gs *GameService) tidy(words []string) []string {
	var out []string
	for _, word := range words {
		if !gs.Knows(word) {
			word = strings.TrimRight(word, ",;!")
			if len(word) > 2 {
				word = strings.TrimRight(word, ".")
			}
			if m := typedAmount.FindStringSubmatch(word); m != nil && (m[2] == "" || m[3] == "") {
				word = m[1] + m[2] + m[3] + strings.ReplaceAll(m[4], ",", "")
			}
			if at := strings.Index(word, "@"); at > 0 {
				out = append(out, word[:at])
				word = word[at:]
			}
		}
		if word != "" {
			out = append(out, word)
		}
	}
	for i := 1; i+1 < len(out); i++ {
		if out[i] == "&" {
			out = slices.Replace(out, i-1, i+2, out[i-1]+"&"+out[i+1])
			i--
		}
	}
	for i := 0; i+1 < len(out); i++ {
		if out[i] == "@" || (out[i] == "+" || out[i] == "-") && i > 0 && gs.typedVerb(out[i-1]) == "cash" {
			out = slices.Replace(out, i, i+2, out[i]+strings.TrimPrefix(out[i+1], "@"))
		}
	}
	if len(out) >= 2 {
		if m := gluedCount.FindStringSubmatch(out[1]); m != nil && gs.isEntity(out[0]) {
			out = slices.Replace(out, 1, 2, m[1], m[2])
		}
	}
	return gs.joinPrivateNames(out)
}

// joinPrivateNames replaces a private's printed name of several words by its
// ticker, in purchases, sales and `close`.
func (gs *GameService) joinPrivateNames(words []string) []string {
	start := -1
	for i := 0; i < min(2, len(words)); i++ {
		if verb := gs.typedVerb(words[i]); verb == "buy" || verb == "sell" || verb == "close" {
			start = i + 1
		}
	}
	if start < 0 {
		return words
	}
	stops := func(word string) bool {
		lower := strings.ToLower(word)
		return strings.HasPrefix(word, "@") || gs.isPlayer(word) || slices.Contains([]string{"from", "to", "by", "for", "at"}, lower)
	}
	for i := start; i < len(words); i++ {
		if fillerWords[strings.ToLower(words[i])] {
			continue
		}
		end := i
		for end < len(words) && end < i+6 && !stops(words[end]) {
			end++
		}
		for ; end >= i+2; end-- {
			private, _, exact := gs.private(strings.Join(words[i:end], " "))
			if private == nil || gs.numberNotName(words[i:end], exact) {
				continue
			}
			return slices.Replace(slices.Clone(words), i, end, gs.privateTicker(private))
		}
	}
	return words
}

// numberNotName reports whether a run of words holds a price rather than a
// number that belongs to the private's name: `P1 4` is P1 for 4, `Big 4` a name.
func (gs *GameService) numberNotName(run []string, exact bool) bool {
	rest := slices.DeleteFunc(slices.Clone(run), func(word string) bool { _, err := strconv.Atoi(word); return err == nil })
	if len(rest) == len(run) {
		return false
	}
	_, _, named := gs.private(strings.Join(rest, " "))
	return !exact || named || len(rest) == 0
}

// interpret rewrites a line to the strict grammar, or says why it cannot.
// Neither means that nothing better than the strict reading was found.
func (gs *GameService) interpret(words []string, privateWord bool) (rewritten []string, why string) {
	if out, why := gs.interpretGameCommand(words); out != nil || why != "" {
		return out, why
	}
	if gs.is1860() {
		if out, why := gs.interpret1860(words); out != nil || why != "" {
			return out, why
		}
	}
	if len(words) < 2 {
		return nil, ""
	}
	subject, rest := words[0], words[2:]
	verb := gs.typedVerb(words[1])
	if first := gs.typedVerb(words[0]); first != "" && !gs.Knows(words[0]) && (verb == "" || gs.Knows(words[1])) {
		verb, subject, rest = first, "", words[1:]
		switch company := gs.printed(words[1]); {
		case verb == "buy" && !gs.isPlayer(words[1]):
			// `buy 2 PRR ALICE`: the buyer is read from the rest.
		case gs.isEntity(words[1]), company != "":
			subject, rest = words[1], words[2:]
		}
	}
	switch {
	case verb == "" && len(words) == 2 && gs.isEntity(subject) && signedCashOnly.MatchString(words[1]):
		return []string{subject, "cash", words[1]}, ""
	case verb == "" && len(words) >= 3 && !gs.isEntity(subject) && !gs.Knows(words[1]) && slices.ContainsFunc(words[2:min(4, len(words))], func(w string) bool {
		v := gs.typedVerb(w)
		return v == "buy" || v == "sell" || v == "pass"
	}):
		return nil, gs.unknownName(words[0]+" "+words[1], "")
	case verb == "":
		return nil, ""
	}
	if subject != "" && !gs.isEntity(subject) {
		starts := verb == "par" || verb == "float"
		if company := gs.printed(subject); company == "" && !starts {
			return nil, gs.unknownName(subject, verb)
		} else if !starts {
			return nil, gs.notStarted(company)
		}
	}
	switch verb {
	case "buy", "sell", "short":
		if at := slices.IndexFunc(rest, isTokenWord); at > 0 && len(rest) == 3 && verb == "buy" && gs.inPlay(subject) {
			// `AFG buys RCS token 40`
			return append([]string{subject, "buys", "token"}, slices.Delete(slices.Clone(rest), at, at+1)...), ""
		}
		return gs.interpretTrade(subject, verb, rest, strings.ToLower(words[1]) == "buys" || strings.ToLower(words[0]) == "buys", privateWord)
	case "give", "pay":
		return gs.interpretGift(subject, verb, rest)
	case "par":
		return gs.interpretPar(subject, rest)
	case "revenue", "withhold":
		return gs.interpretRevenue(subject, verb, rest)
	case "take", "loan":
		return interpretLoan(subject, verb, rest)
	case "merges":
		if len(rest) == 2 && slices.Contains([]string{"into", "to", "+"}, strings.ToLower(rest[0])) {
			return []string{"merge", subject, "+", rest[1]}, ""
		}
	case "acquires":
		if len(rest) >= 2 {
			price := rest[1]
			if (strings.EqualFold(price, "for") || strings.EqualFold(price, "at")) && len(rest) >= 3 {
				price = rest[2]
			}
			price = strings.TrimPrefix(price, "@")
			return nil, fmt.Sprintf("The company that is bought comes first — to record that %[1]s buys %[2]s: %[2]s acquire %[1]s %[3]s",
				strings.ToUpper(subject), strings.ToUpper(rest[0]), price)
		}
	case "transfer":
		if len(rest) == 3 && gs.isPlayer(rest[2]) {
			return []string{subject, "transfer", rest[0], rest[1], "to", rest[2]}, ""
		}
	case "close":
		if len(rest) == 0 && subject != "" {
			return []string{"close", subject}, ""
		}
	case "pass", "done":
		if subject == "" {
			return nil, ""
		}
		if len(rest) > 0 {
			return nil, fmt.Sprintf("%q is extra here — example: %s %s", rest[0], strings.ToUpper(subject), verb)
		}
		return []string{subject, verb}, ""
	default:
		if subject != "" {
			if len(rest) > 0 && (verb == "pass" || verb == "done") {
				return nil, fmt.Sprintf("%q is extra here — example: %s %s", rest[0], strings.ToUpper(subject), verb)
			}
			return append([]string{subject, verb}, rest...), ""
		}
	}
	return nil, ""
}

// interpretGameCommand handles lines that are about the game: rounds, players,
// the bank, passing for whoever is to move.
func (gs *GameService) interpretGameCommand(words []string) ([]string, string) {
	lower := make([]string, len(words))
	for i, word := range words {
		lower[i] = strings.ToLower(word)
	}
	phrase := strings.Join(lower, " ")
	switch phrase {
	case "end game", "end the game", "finish game", "finish the game", "game over":
		return []string{"end_game"}, ""
	case "close privates", "close all privates", "close the privates":
		return []string{"closeprivates"}, ""
	case "pass":
		if gs.state.Round == game.RoundSR && gs.state.NextSRPlayer != "" {
			return []string{gs.state.NextSRPlayer, "pass"}, ""
		}
		return nil, "Who passes? Example: " + gs.playerExample() + " pass"
	case "done":
		if gs.state.ActiveCompany != "" {
			return []string{gs.state.ActiveCompany, "done"}, ""
		}
		return nil, "Which company is done? Example: " + gs.companyExample() + " done"
	}

	round := slices.DeleteFunc(slices.Clone(lower), func(w string) bool {
		return slices.Contains([]string{"next", "start", "begin", "the", "a", "round"}, w)
	})
	about := lower[0] == "next" || lower[0] == "start" || lower[0] == "begin" || len(lower) <= 2 && lower[len(lower)-1] == "round" || len(lower) == 1
	if about && len(round) == 1 && roundWords[round[0]] != "" {
		return []string{"next", roundWords[round[0]]}, ""
	}
	if lower[0] == "next" {
		choices := "next SR (stock round) or next OR (operating round)"
		if gs.rules().MAEnabled {
			choices = "next SR (stock round), next OR (operating round) or next MA (mergers and acquisitions)"
		}
		return nil, "Name the round that starts: " + choices
	}

	if len(words) >= 2 && slices.Contains([]string{"add", "new", "create"}, lower[0]) && lower[1] == "player" {
		words, lower = words[1:], lower[1:]
	}
	switch {
	case lower[0] == "player" && !gs.Knows(words[0]) || lower[0] == "p" && len(words) == 3 && !gs.Knows(words[0]):
		return gs.interpretNewPlayer(words[1:])
	case lower[0] == "remove" && len(words) == 3 && lower[1] == "player":
		return []string{"remove", words[2]}, ""
	case lower[0] == "remove" && len(words) == 2:
		return nil, gs.unknownName(words[1], "remove")
	case len(words) >= 2 && lower[0] == "bank" && !gs.isEntity(words[0]):
		if n := words[len(words)-1]; isNumber(n) && (len(words) == 2 || len(words) == 3 && lower[1] == "size") {
			if strings.HasPrefix(n, "+") || strings.HasPrefix(n, "-") {
				return nil, fmt.Sprintf("Bank size must be an unsigned number — example: bank %s", strings.TrimLeft(n, "+-"))
			}
			return []string{"banksize", n}, ""
		}
	case lower[0] == "merge" && !gs.Knows(words[0]) && len(words) >= 4:
		if lower[2] == "into" || lower[2] == "to" {
			return slices.Replace(slices.Clone(words), 2, 3, "+"), ""
		}
		if lower[2] == "with" || lower[2] == "and" {
			a, b := strings.ToUpper(words[1]), strings.ToUpper(words[3])
			return nil, fmt.Sprintf("Which company stays? `merge %[1]s + %[2]s` merges %[1]s into %[2]s, `merge %[2]s + %[1]s` merges %[2]s into %[1]s", a, b)
		}
	}
	return nil, ""
}

func isTokenWord(word string) bool {
	return strings.EqualFold(word, "token")
}

func isNumber(word string) bool {
	_, err := strconv.Atoi(word)
	return err == nil
}

// interpretNewPlayer reads the words after `player`, in any order.
func (gs *GameService) interpretNewPlayer(words []string) ([]string, string) {
	var names, amounts []string
	for _, word := range words {
		if isNumber(word) {
			amounts = append(amounts, word)
		} else if !slices.Contains([]string{"with", "cash", "has", "for"}, strings.ToLower(word)) {
			names = append(names, word)
		}
	}
	cash := gs.rules().Presets.StartingCashFor(max(len(gs.state.Players)+1, 3))
	if len(amounts) > 0 {
		cash, _ = strconv.Atoi(amounts[0])
	} else if cash == 0 {
		cash = 600
	}
	name := "ALICE"
	if len(names) > 0 {
		name = strings.ToUpper(strings.Join(names, ""))
	}
	example := fmt.Sprintf("player %s %d", name, cash)
	switch {
	case len(names) == 1 && len(amounts) == 1:
		return []string{"player", names[0], amounts[0]}, ""
	case len(names) > 1:
		return nil, "Add players one at a time, each with a name of one word — example: " + example
	case len(names) == 1 && len(amounts) == 0:
		return nil, fmt.Sprintf("%s needs starting cash — example: %s", name, example)
	}
	return nil, "A new player needs a name and starting cash — example: " + example
}

// interpretPar reads `par` with the price, president and company in any order.
func (gs *GameService) interpretPar(subject string, rest []string) ([]string, string) {
	var numbers, others, starter []string
	for i := 0; i < len(rest); i++ {
		lower := strings.ToLower(rest[i])
		switch {
		case lower == "at" || lower == "for" || lower == "president":
		case lower == "by" && i+1 < len(rest):
			starter = rest[i : i+2] // the strict grammar wants this last
			i++
		case (lower == "bid" || lower == "size") && i+1 < len(rest):
			others = append(others, rest[i], strings.TrimPrefix(rest[i+1], "@"))
			i++
		case isNumber(strings.TrimPrefix(rest[i], "@")):
			numbers = append(numbers, strings.TrimPrefix(rest[i], "@"))
		default:
			others = append(others, rest[i])
		}
	}
	if gs.isPlayer(subject) {
		at := slices.IndexFunc(others, func(word string) bool { return !gs.isPlayer(word) })
		if at != 0 {
			return nil, "Name the company that starts — example: " + gs.usage("par", "", subject)
		}
		subject, others[0] = others[0], subject
	}
	if subject == "" && len(others) == 2 && gs.isPlayer(others[1]) && !gs.isPlayer(others[0]) {
		subject, others = others[0], others[1:] // `par FOO 100 ALICE`, a name of the players' own
	}
	president := ""
	for _, word := range slices.Concat(others, starter) {
		if gs.isPlayer(word) {
			if slices.Contains(starter, word) {
				continue
			}
			if president != "" {
				return nil, fmt.Sprintf("%q is extra here — %s par takes one president and one starter after `by` — example: %s",
					word, strings.ToUpper(subject), gs.usage("par", subject, ""))
			}
			president = word
			continue
		}
		if !slices.Contains([]string{"by", "bid", "size", "unchartered"}, strings.ToLower(word)) && !isNumber(word) {
			return nil, gs.unknownName(word, "par")
		}
	}
	if subject == "" {
		return nil, "" // bare `par` opens the company picker
	}
	if len(numbers) == 0 {
		return nil, fmt.Sprintf("%s needs a par price — example: %s", strings.ToUpper(subject), gs.usage("par", subject, ""))
	}
	return slices.Concat([]string{subject, "par"}, numbers, others, starter), ""
}

// noHalfDividend reports whether the variant has no half-dividend decision
// (1849, 1860 and 1862).
func (gs *GameService) noHalfDividend() bool {
	return gs.rules().Market.NoHalfDividend || gs.rules().Chartered.Enabled
}

// interpretRevenue reads the amount and the decision in any order.
func (gs *GameService) interpretRevenue(subject, verb string, rest []string) ([]string, string) {
	if subject == "" {
		return nil, "Which company ran? Example: " + gs.usage("revenue", "", "")
	}
	choices, either, decisionHelp := "keep, dividend or half", "keep the revenue, pay it or pay half", "(keep, dividend or half)"
	if gs.noHalfDividend() {
		choices, either, decisionHelp = "keep or dividend", "keep the revenue or pay it", "(keep or dividend)"
	}
	amount, decision := "", ""
	if verb == "withhold" {
		decision = "keep"
	}
	for _, word := range rest {
		lower := strings.ToLower(word)
		said := revenueWords[lower]
		switch {
		case isNumber(word) && amount == "":
			amount = word
		case said == "" && slices.Contains([]string{"and", "for", "of", "it", "as", "revenue", "out", "all"}, lower):
		case said == "" && amount == "" && strings.ContainsAny(word, "0123456789"):
			return nil, fmt.Sprintf("%q is not a whole number — example: %s", word, gs.usage("revenue", subject, ""))
		case said == "":
			return nil, fmt.Sprintf("%q is not a decision — use %s, for example: %s", word, choices, gs.usage("revenue", subject, ""))
		case decision == "" || said == "half" && decision == "dividend":
			decision = said
		case said != decision && !(decision == "half" && said == "dividend"):
			return nil, fmt.Sprintf("%s can %s, not both — example: %s", strings.ToUpper(subject), either, gs.usage("revenue", subject, ""))
		}
	}
	if amount == "" || decision == "" {
		return nil, fmt.Sprintf("%s needs an amount and a decision %s — example: %s", strings.ToUpper(subject), decisionHelp, gs.usage("revenue", subject, ""))
	}
	return []string{subject, "revenue", amount, decision}, ""
}

// interpretGift reads `ALICE gives BOB 50` and `ALICE pays 50 BOB`.
func (gs *GameService) interpretGift(subject, verb string, rest []string) ([]string, string) {
	if subject == "" {
		return nil, "Who pays? Example: " + gs.usage("give", "", "")
	}
	amount, to := "", ""
	for _, word := range rest {
		switch {
		case isNumber(word) && amount == "":
			amount = word
		case strings.EqualFold(word, "to") && to == "":
		case to == "":
			to = word
		default:
			return nil, fmt.Sprintf("%q is not recognised here — example: %s", word, gs.usage("give", subject, ""))
		}
	}
	switch {
	case to != "" && !gs.isEntity(to):
		if verb == "pay" && revenueWords[strings.ToLower(to)] == "dividend" && amount != "" && !gs.isPlayer(subject) {
			return []string{subject, "revenue", amount, "dividend"}, ""
		}
		return nil, gs.unknownName(to, "give")
	case amount != "" && to != "":
		return []string{subject, "give", amount, "to", to}, ""
	case verb == "pay" && amount != "" && !gs.isPlayer(subject):
		company := strings.ToUpper(subject)
		return nil, fmt.Sprintf("Pays whom? For a dividend: %s revenue %s dividend — to one player or company: %s give %s to %s",
			company, amount, company, amount, gs.playerExample())
	}
	return nil, fmt.Sprintf("%s needs an amount and who gets it — example: %s", strings.ToUpper(subject), gs.usage("give", subject, ""))
}

func interpretLoan(subject, verb string, rest []string) ([]string, string) {
	count, loans := "", verb == "loan"
	for _, word := range rest {
		switch lower := strings.ToLower(word); {
		case isNumber(word) && count == "":
			count = word
		case lower == "loan" || lower == "loans" || lower == "bond" || lower == "bonds":
			loans = true
		case lower == "a" || lower == "one":
			count = "1"
		default:
			return nil, ""
		}
	}
	if subject == "" || !loans || count == "" {
		return nil, ""
	}
	return []string{subject, "loan", count}, ""
}
