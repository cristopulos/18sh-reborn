// internal/application/typed_1860.go
//
// Typed lines that only 1860 knows: trains, exchanges, subsidies and a turn
// without a route. See typed_commands.go for how lines are read.
package application

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"18sh-backend/internal/domain/game"
)

// typedVerbs1860 are further verbs of an 1860 game.
var typedVerbs1860 = map[string]string{
	"train": "train", "trains": "train",
	"discard": "discard", "discards": "discard", "discarded": "discard", "return": "discard", "returns": "discard", "returned": "discard",
	"exchange": "exchange", "exchanges": "exchange", "exchanged": "exchange", "swap": "exchange", "swaps": "exchange",
	"lease": "lease", "leases": "lease", "leased": "lease",
	"bid": "bid", "bids": "bid",
}

var noRoute1860 = regexp.MustCompile(`^(?:(?:done|end|ends|finish|finished|finishes|has|is|with)\s+)*(?:noroute|no routes?|without (?:a |any )?route)$`)

// typedVerb returns the strict verb for a typed word, "" for any other word.
func (gs *GameService) typedVerb(word string) string {
	word = strings.ToLower(word)
	if verb := typedVerbs[word]; verb != "" || !gs.is1860() {
		return verb
	}
	return typedVerbs1860[word]
}

// lostWords1860 reports whether the strict grammar drops words of an 1860 line
// that carry a meaning: `C&N revenue 120 dividend 20`, `C&N done no route`.
func (gs *GameService) lostWords1860(words []string, cmd *game.Command) bool {
	if cmd == nil || !gs.is1860() {
		return false
	}
	_, subsidy := cmd.Params["subsidy"]
	switch cmd.Type {
	case game.CmdPayRevenue:
		return len(words) > 4 && !subsidy || len(words) > 6
	case game.CmdPayDividends:
		return len(words) > 3
	case game.CmdCompanyDone:
		return len(words) > 2 && !getBool(cmd.Params, "noroute") || len(words) > 3
	}
	return false
}

// understood1860 checks the names in the commands of 1860. known is false for
// every other command.
func (gs *GameService) understood1860(cmd *game.Command) (ok, known bool) {
	str := func(key string) string { return getString(cmd.Params, key) }
	switch cmd.Type {
	case game.CmdExchange:
		private, _, _ := gs.private(str("private"))
		return gs.isPlayer(str("player")) && private != nil, true
	case game.CmdBuyTrain, game.CmdDiscardTrain:
		_, train := game.TrainInfo1860(str("train"))
		return train && gs.inPlay(str("company")) && (str("from") == "" || gs.inPlay(str("from"))), true
	case game.CmdBuyShares:
		// `from IPO` is strict 1860 grammar.
		if source := strings.ToUpper(str("source")); source == "IPO" || source == "MARKET" {
			return gs.isPlayer(str("buyer")) && gs.inPlay(str("company")), true
		}
	case game.CmdSellShares:
		// A private is sold to the bank like a share.
		if gs.isPlayer(str("seller")) && gs.privateNotShares(str("company")) {
			return true, true
		}
	}
	return false, false
}

// interpret1860 rewrites the lines that only 1860 knows. Neither result means
// that the line is none of them.
func (gs *GameService) interpret1860(words []string) ([]string, string) {
	words = joinTrains1860(words)
	subject, verb, rest := "", "", words
	if len(words) >= 2 {
		verb = gs.typedVerb(words[1])
	}
	if first := gs.typedVerb(words[0]); first != "" && !gs.Knows(words[0]) && (verb == "" || len(words) < 2 || gs.Knows(words[1])) {
		verb, rest = first, words[1:]
		if len(rest) > 0 && gs.isEntity(rest[0]) {
			subject, rest = rest[0], rest[1:]
		}
	} else if len(words) >= 2 {
		subject, rest = words[0], words[2:]
	}

	if noRoute1860.MatchString(strings.ToLower(strings.Join(words, " "))) && gs.state.ActiveCompany != "" {
		return []string{gs.state.ActiveCompany, "done", "noroute"}, ""
	}
	if len(words) >= 2 && gs.inPlay(words[0]) && !gs.isPlayer(words[0]) && noRoute1860.MatchString(strings.ToLower(strings.Join(words[1:], " "))) {
		return []string{words[0], "done", "noroute"}, ""
	}

	aboutTrains := slices.ContainsFunc(rest, func(word string) bool {
		_, train := game.TrainInfo1860(word)
		return train && strings.Contains(word, "+") || strings.EqualFold(word, "train") || strings.EqualFold(word, "trains")
	})
	switch verb {
	case "train":
		return gs.interpretTrain1860(subject, verb, rest)
	case "buy", "sell":
		if aboutTrains {
			return gs.interpretTrain1860(subject, verb, rest)
		}
	case "discard":
		return gs.interpretDiscard1860(subject, rest)
	case "exchange":
		return gs.interpretExchange1860(subject, rest)
	case "bid":
		return nil, gs.explainBid1860(subject, rest)
	case "lease":
		return gs.interpretLease1860(subject, rest)
	case "revenue", "withhold", "dividends":
		return gs.interpretRevenue1860(subject, verb, rest)
	case "done":
		if subject != "" && len(rest) > 0 && gs.inPlay(subject) {
			return nil, fmt.Sprintf("%q is not recognised here — example: %s done, or %s done noroute for a company without a route",
				strings.Join(rest, " "), strings.ToUpper(subject), strings.ToUpper(subject))
		}
	}
	return nil, ""
}

// joinTrains1860 writes `3 + 2` as `3+2`.
func joinTrains1860(words []string) []string {
	for i := 0; i+2 < len(words); i++ {
		if words[i+1] == "+" && len(words[i]) == 1 && len(words[i+2]) == 1 && isNumber(words[i]) && isNumber(words[i+2]) {
			words = slices.Replace(slices.Clone(words), i, i+3, words[i]+"+"+words[i+2])
		}
	}
	return words
}

func trainNames1860() string {
	var names []string
	for _, train := range game.Trains1860 {
		names = append(names, train.Name)
	}
	return strings.Join(names, " ")
}

// trainCompany1860 finds the company a line about trains is for.
func (gs *GameService) trainCompany1860(subject, verb string) (company, why string) {
	switch {
	case subject == "" && gs.state.ActiveCompany != "":
		return gs.state.ActiveCompany, ""
	case subject == "":
		return "", fmt.Sprintf("Which company? Example: %s", gs.usage(verb, "", ""))
	case gs.isPlayer(subject):
		return "", fmt.Sprintf("Companies buy trains, players do not — example: %s", gs.usage(verb, "", ""))
	case !gs.inPlay(subject):
		return "", gs.unknownName(subject, verb)
	}
	return subject, ""
}

// interpretTrain1860 reads the purchase of a train: from the bank, or for a
// price from another company.
func (gs *GameService) interpretTrain1860(subject, verb string, rest []string) ([]string, string) {
	seller, bank := "", false
	if verb == "sell" {
		if gs.isPlayer(subject) || !gs.inPlay(subject) {
			return nil, ""
		}
		seller, subject = subject, ""
	}
	name, price := "", ""
	for i := 0; i < len(rest); i++ {
		word, lower := rest[i], strings.ToLower(rest[i])
		train, isTrain := game.TrainInfo1860(word)
		switch {
		case slices.Contains([]string{"a", "an", "the", "new", "train", "trains", "for", "at", "of", "from", "to", "buy", "buys"}, lower) && !gs.Knows(word):
		case lower == "bank":
			bank = true
		case isTrain && name == "":
			name = train.Name
		case isTrain, isNumber(word) && len(word) == 1:
			return nil, "Trains are bought one at a time — example: " + gs.usage("train", subject, "")
		case isNumber(strings.TrimPrefix(word, "@")) && price == "":
			price = strings.TrimPrefix(word, "@")
		case gs.inPlay(word) && !gs.isPlayer(word) && verb == "sell" && subject == "":
			subject = word
		case gs.inPlay(word) && !gs.isPlayer(word) && verb != "sell" && seller == "":
			seller = word
		default:
			return nil, fmt.Sprintf("%q is not recognised here — trains: %s; example: %s", word, trainNames1860(), gs.usage("train", subject, ""))
		}
	}
	switch {
	case verb == "sell" && bank:
		return nil, "The bank buys no trains — a company over the train limit returns one: " + gs.usage("discard", seller, "")
	case verb == "sell" && subject == "":
		return nil, "Which company buys the train? The buyer comes first — example: " + gs.usage("train", "", "") + " 100 from " + strings.ToUpper(seller)
	}
	subject, why := gs.trainCompany1860(subject, "train")
	if why != "" {
		return nil, why
	}
	if name == "" {
		return nil, fmt.Sprintf("Which train? %s — example: %s", trainNames1860(), gs.usage("train", subject, ""))
	}
	if seller == "" {
		train, _ := game.TrainInfo1860(name)
		if price != "" && price != strconv.Itoa(train.Cost) {
			return nil, fmt.Sprintf("The bank sells a %s for $%d — to buy it from another company, name that company: %s train %s %s from <CO>",
				name, train.Cost, strings.ToUpper(subject), name, price)
		}
		return []string{subject, "train", name}, ""
	}
	if price == "" {
		return nil, fmt.Sprintf("The two directors agree on a price — example: %s train %s 100 from %s", strings.ToUpper(subject), name, strings.ToUpper(seller))
	}
	return []string{subject, "train", name, price, "from", seller}, ""
}

func (gs *GameService) interpretDiscard1860(subject string, rest []string) ([]string, string) {
	subject, why := gs.trainCompany1860(subject, "discard")
	if why != "" {
		return nil, why
	}
	name := ""
	for _, word := range rest {
		train, isTrain := game.TrainInfo1860(word)
		switch {
		case isTrain && name == "":
			name = train.Name
		case slices.Contains([]string{"a", "an", "the", "one", "its", "train", "to", "bank"}, strings.ToLower(word)):
		default:
			return nil, fmt.Sprintf("%q is not recognised here — example: %s", word, gs.usage("discard", subject, ""))
		}
	}
	if name == "" {
		return nil, "Which train goes back? Example: " + gs.usage("discard", subject, "")
	}
	return []string{subject, "discard", name}, ""
}

// interpretExchange1860 reads `ALICE exchanges Ryde Pier for an IOW share`. The
// owner may be left out: a private has only one.
func (gs *GameService) interpretExchange1860(subject string, rest []string) ([]string, string) {
	if at := slices.IndexFunc(rest, func(word string) bool { return strings.EqualFold(word, "for") }); at >= 0 {
		rest = rest[:at] // each private has only one share it is good for
	}
	rest = slices.DeleteFunc(slices.Clone(rest), func(word string) bool { return fillerWords[strings.ToLower(word)] })
	if len(rest) == 0 {
		return nil, "Which private company? Example: " + gs.usage("exchange", subject, "")
	}
	typed := strings.Join(rest, " ")
	private, candidates, _ := gs.private(typed)
	if private == nil {
		return nil, unknownPrivate(typed, candidates, gs.privateRoster()).Message
	}
	switch {
	case subject != "" && !gs.isPlayer(subject):
		if gs.printed(subject) != "" {
			return nil, "Only players exchange private companies — example: " + gs.usage("exchange", "", "")
		}
		return nil, gs.unknownName(subject, "exchange")
	case subject == "" && private.Owner == "":
		return nil, gs.privateOwnership(private)
	case subject == "":
		subject = private.Owner
	}
	return []string{subject, "exchange", private.Name}, ""
}

// explainBid1860 says how a bid is recorded: the price of a private includes
// its value, the bid for a director's certificate is typed on its own.
func (gs *GameService) explainBid1860(subject string, rest []string) string {
	player := gs.traderExample(subject)
	for _, word := range rest {
		if info, ok := game.CompanyInfo1860(word); ok {
			return fmt.Sprintf("Record the winning bid with the par price: %s par %d %s bid 25", info.Ticker, info.MinPar, player)
		}
		if private, _, _ := gs.private(word); private != nil && !isNumber(word) {
			return fmt.Sprintf("Record the winner: buy %s %s %d — the price is the value of $%d and the bid, here $25",
				private.Name, player, private.FaceValue+25, private.FaceValue)
		}
	}
	return fmt.Sprintf("Record the winner of a lot: buy RYDE %s 155 (its value of $130 and a bid of $25), or C&N par 74 %s bid 25", player, player)
}

// interpretLease1860 reads `C&N leases for 80` as the revenue it is.
func (gs *GameService) interpretLease1860(subject string, rest []string) ([]string, string) {
	subject, why := gs.trainCompany1860(subject, "revenue")
	if why != "" {
		return nil, why
	}
	for _, word := range rest {
		if isNumber(word) && len(word) > 1 {
			return []string{subject, "revenue", word, "keep"}, ""
		}
	}
	return nil, fmt.Sprintf("A leased train costs nothing: record what it earned — example: %s revenue %d keep", strings.ToUpper(subject), gs.leaseMost1860())
}

// interpretRevenue1860 takes the subsidy out of a revenue line and leaves the
// rest to interpretRevenue.
func (gs *GameService) interpretRevenue1860(subject, verb string, rest []string) ([]string, string) {
	subsidy := ""
	rest = slices.Clone(rest)
	at := slices.IndexFunc(rest, func(word string) bool { return strings.EqualFold(word, "subsidy") })
	halts := slices.IndexFunc(rest, func(word string) bool {
		return slices.Contains([]string{"halt", "halts"}, strings.ToLower(word))
	})
	example := fmt.Sprintf("%s revenue 120 dividend subsidy 20", strings.ToUpper(orElse(subject, gs.companyExample())))
	switch {
	case at < 0 && halts >= 0:
		return nil, "Type the credits for the halts, 10 for each — example: " + example
	case at >= 0:
		from, to := at, at+1
		for to < len(rest) && slices.Contains([]string{"of", "is"}, strings.ToLower(rest[to])) {
			to++
		}
		// `subsidy 20`; or `20 subsidy` with the revenue somewhere before it.
		switch {
		case to < len(rest) && isNumber(rest[to]):
			subsidy = rest[to]
			to++
		case at > 0 && isNumber(rest[at-1]) && slices.ContainsFunc(rest[:at-1], isNumber):
			subsidy = rest[at-1]
			from--
		default:
			return nil, "How many credits is the subsidy? Example: " + example
		}
		for from > 0 && slices.Contains([]string{"a", "and", "plus", "with", "+"}, strings.ToLower(rest[from-1])) {
			from--
		}
		rest = slices.Delete(rest, from, to)
	case verb == "dividends":
		return nil, ""
	}
	if verb == "dividends" {
		rest = append(rest, "dividend")
	}
	out, why := gs.interpretRevenue(subject, verb, rest)
	if out != nil && subsidy != "" {
		out = append(out, "subsidy", subsidy)
	}
	return out, why
}

// sellPrivateTrade1860 reads the sale of a private: only the bank buys them.
func (gs *GameService) sellPrivateTrade1860(trade typedTrade, private *game.PrivateCompany) ([]string, string) {
	who := strings.ToUpper(trade.who)
	switch {
	case private.Owner == "" || who != "" && private.Owner != who:
		return nil, gs.privateOwnership(private)
	case trade.to != "" && !slices.Contains([]string{"bank", "pool", "market"}, strings.ToLower(trade.to)):
		return nil, fmt.Sprintf("Private companies are only sold to the bank, for $%d less than their value — example: %s sells %s",
			gs.rules().Island.PrivateSaleFee, private.Owner, private.Name)
	}
	out := []string{private.Owner, "sells", "1", private.Name}
	if trade.price != "" {
		out = append(out, "@"+trade.price)
	}
	return out, ""
}

func orElse(text, fallback string) string {
	if text == "" {
		return fallback
	}
	return text
}

// usage1860 shows a correct 1860 command, "" for the commands of every game.
func (gs *GameService) usage1860(verb, company, player string) string {
	switch verb {
	case "train":
		if !gs.inPlay(company) {
			company = gs.companyExample()
		}
		return company + " train " + gs.state.NextNewTrain1860().Name
	case "discard":
		train := "2+1"
		if comp := gs.state.Companies[company]; comp != nil && len(comp.Trains) > 0 {
			train = comp.Trains[0]
		}
		return company + " discard " + train
	case "exchange":
		if gs.isPlayer(company) {
			player = company
		}
		example := player + " exchange RYDE"
		for _, private := range gs.privateRoster() {
			if private.ExchangeFor == "" || private.Owner == "" || private.Closed {
				continue
			}
			example = private.Owner + " exchange " + private.Name
			if private.Owner == player {
				break
			}
		}
		return example
	case "par":
		if info, ok := game.CompanyInfo1860(company); ok {
			comp := gs.state.Companies[info.Ticker]
			menu := game.ParPrices1860(info, comp != nil && comp.Status == game.CompanyStatusBankrupt)
			return fmt.Sprintf("%s par %d %s", info.Ticker, menu[0], player)
		}
	}
	return ""
}
