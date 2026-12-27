package application_test

// Typed lines in the random-command test: reading a line must never change the
// game or the meaning of a strict command, and the ways people vary an accepted
// command must read as that very command.

import (
	"encoding/json"
	"fmt"
	"maps"
	"reflect"
	"strconv"
	"strings"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/domain/game/variants"
)

// meaning writes a command without the differences that carry no meaning.
func meaning(cmd *game.Command) string {
	if cmd == nil {
		return "nothing"
	}
	params := map[string]interface{}{}
	for key, value := range cmd.Params {
		if text, ok := value.(string); ok {
			value = strings.ToUpper(text)
		}
		params[key] = value
	}
	if params["source"] == "IPO" { // 1860 takes both words for the unsold shares
		params["source"] = params["company"]
	}
	if decision, ok := params["decision"].(string); ok {
		params["decision"] = map[string]string{"DIV": "DIVIDEND", "D": "DIVIDEND", "HALFDIVIDEND": "HALF", "HALFDIV": "HALF"}[decision]
		if params["decision"] == "" {
			params["decision"] = decision
		}
	}
	return fmt.Sprintf("%s %v", cmd.Type, params) // fmt sorts the keys
}

// checkStrictReading compares the typed reading of a strict line with the
// strict one. A different reading is allowed only where the strict command
// would be refused, for `next NONSENSE`, which the strict handler takes when
// the next round ends the game.
func (r *randomRun) checkStrictReading(text string) []problem {
	strict, _ := game.ParseCommand(text)
	before := tableJSON(r.svc.GetState())
	read, refusal := r.svc.Parse(text)
	if after := tableJSON(r.svc.GetState()); after != before {
		return []problem{{key: "reading changed the game", text: fmt.Sprintf("%q: %s", text, firstDifference(before, after))}}
	}
	if strict == nil || strict.Type == game.CmdInvalid || reflect.DeepEqual(strict, read) {
		return nil
	}
	if refusal != nil && (strings.HasPrefix(refusal.Message, "Name the round") ||
		strings.Contains(refusal.Message, "is both a private and a railroad")) {
		return nil
	}
	if refusal != nil && r.svc.GetState().GameVariant == "1860" && (strict.Type == game.CmdCompanyDone || strict.Type == game.CmdPayRevenue || strict.Type == game.CmdPayDividends) {
		// The strict grammar drops a word too many; 1860 asks what it means,
		// because `noroute` and `subsidy` stand there.
		if usual := map[game.CommandType]int{game.CmdCompanyDone: 2, game.CmdPayRevenue: 4, game.CmdPayDividends: 3}; len(strings.Fields(text)) > usual[strict.Type] {
			return nil
		}
	}
	data, err := json.Marshal(r.svc.GetState())
	if err != nil {
		panic(err)
	}
	copied, err := application.LoadGame("random", &memoryStore{data: data})
	if err != nil {
		panic(err)
	}
	if strict.Type != game.CmdUndo && copied.Execute(strict).Success {
		return []problem{{key: "typed line read differently: " + string(strict.Type), text: fmt.Sprintf("%q reads as %s", text, meaning(read))}}
	}
	return nil
}

// canonPrivate replaces a private's typed name or alias with the token the
// keyword reader canonicalises to, so a slip with `private` can be compared
// with the strict line that typed the alias directly.
func (r *randomRun) canonPrivate(cmd *game.Command) *game.Command {
	if cmd == nil || cmd.Type != game.CmdBuyPrivate {
		return cmd
	}
	name, _ := cmd.Params["company"].(string)
	private, _, exact := game.FindPrivate(r.privateRoster(), r.variant, name)
	if private == nil || !exact {
		return cmd
	}
	token := private.Name
	if private.ID != "" {
		token = private.ID
	}
	if token == name {
		return cmd
	}
	copied := *cmd
	copied.Params = maps.Clone(cmd.Params)
	copied.Params["company"] = token
	return &copied
}

// privateRoster is the private list of the run's variant.
func (r *randomRun) privateRoster() []*game.PrivateCompany {
	state := r.svc.GetState()
	if len(state.Privates) > 0 {
		return state.Privates
	}
	return variants.GetPrivateCompaniesForPlayers(r.variant, len(state.Players))
}

// checkSlips types variants of a command that the game is about to accept.
func (r *randomRun) checkSlips(text string) []problem {
	strict, _ := game.ParseCommand(text)
	if read, _ := r.svc.Parse(text); strict == nil || !reflect.DeepEqual(read, strict) {
		return nil // already typed loosely
	}
	for _, slip := range slipsOf(r.svc.GetState(), strings.Fields(text), strict) {
		read, refusal := r.svc.Parse(slip)
		if refusal != nil {
			return []problem{{key: "slip refused: " + string(strict.Type), text: fmt.Sprintf("%q for %q: %s", slip, text, refusal.Message)}}
		}
		if meaning(r.canonPrivate(read)) != meaning(r.canonPrivate(strict)) {
			return []problem{{key: "slip misread: " + string(strict.Type), text: fmt.Sprintf("%q for %q: %s instead of %s", slip, text, meaning(read), meaning(strict))}}
		}
	}
	return nil
}

// slipsOf returns other ways to type a command. words is its strict form.
func slipsOf(st *game.State, words []string, cmd *game.Command) []string {
	params := args(cmd.Params)
	line := func(parts ...string) string { return strings.Join(parts, " ") }
	roster := st.Privates
	if len(roster) == 0 {
		roster = variants.GetPrivateCompaniesForPlayers(st.GameVariant, len(st.Players))
	}
	sharesName := func(name string) bool { // a railroad and a private in one
		if private, _, _ := game.FindPrivate(roster, st.GameVariant, name); private != nil {
			if _, printed := game.PrintedCorporation(st.GameVariant, name); printed {
				return true
			}
			if company, _, ok := st.ResolveCompanyToken(name); ok && company != "" {
				return true
			}
			for company := range st.Companies {
				if game.SameToken(name, company) {
					return true
				}
			}
		}
		return false
	}
	if st.GameVariant == "1860" {
		if slips := slips1860(st, words, cmd); slips != nil {
			return slips
		}
	}
	switch cmd.Type {
	case game.CmdBuyShares, game.CmdSellShares:
		who, verb := words[0], "buy"
		if cmd.Type == game.CmdSellShares {
			verb = "sell"
		}
		company, count, price := params.str("company"), strconv.Itoa(params.num("count")), params.num("price")
		if params.str("flat") != "" || cmd.Params["flat"] == true || cmd.Params["total"] == true {
			return nil
		}
		amount, glued, tail := "", company, ""
		if price > 0 {
			amount, glued = fmt.Sprintf(" at $%d", price), fmt.Sprintf("%s@%d", company, price)
		} else if strings.Contains(strings.Join(words, " "), "@") {
			return nil // @0 is for the strict form alone
		}
		if source := params.str("source"); source != "" {
			tail = " from " + source
			if strings.EqualFold(source, "POOL") {
				tail = " from the bank pool"
			} else if strings.EqualFold(source, company) && !st.Rules().Chartered.Enabled {
				tail = " from the IPO"
			}
		}
		slips := []string{
			line(who, verb, count, company) + amount + tail,
			line(who, verb+"s", count, "shares of", glued) + tail,
			line(who, verb+"s"+count, company) + amount + tail,
			line(strings.ToLower(who), verb, count+"x", strings.ToLower(company)) + amount + tail,
		}
		if count == "1" && price > 0 && !sharesName(company) {
			// A number after the company is the price: `ALICE buys PRR 2`.
			// A shared private/railroad name needs a count before it instead.
			slips = append(slips, line(who, verb, company, strconv.Itoa(price))+tail)
		}
		return slips
	case game.CmdBuyPrivate:
		company := params.str("company")
		if company == "" || len(words) < 2 {
			return nil
		}
		var who string
		var rest []string
		entity := len(words) >= 3 && (strings.EqualFold(words[1], "buy") || strings.EqualFold(words[1], "buys"))
		global := strings.EqualFold(words[0], "buy")
		switch {
		case entity && st.Players[strings.ToUpper(words[0])] != nil:
			who, rest = words[0], append([]string{}, words[2:]...)
		case global:
			rest = append([]string{}, words[1:]...)
		default:
			return nil
		}
		if len(rest) > 0 && strings.EqualFold(rest[0], "private") {
			rest = rest[1:]
		}
		if len(rest) == 0 {
			return nil
		}
		keywords := []string{"", "private"}
		if sharesName(company) {
			keywords = []string{"private"} // without it the shared name is refused
		}
		var slips []string
		for _, verb := range []string{"buy", "buys"} {
			for _, keyword := range keywords {
				parts := make([]string, 0, len(rest)+3)
				if who != "" {
					parts = append(parts, who)
				}
				parts = append(parts, verb)
				if keyword != "" {
					parts = append(parts, keyword)
				}
				parts = append(parts, rest...)
				slips = append(slips, line(parts...))
			}
		}
		slips = append(slips, strings.ToLower(slips[len(slips)-1]))
		return slips
	case game.CmdPass:
		return []string{"pass " + words[0], words[0] + " passes"}
	case game.CmdCompanyDone:
		return []string{words[0] + " finished", "done " + words[0]}
	case game.CmdNextRound:
		if strings.EqualFold(words[1], "SR") {
			return []string{"next stock round", "stock round"}
		} else if strings.EqualFold(words[1], "OR") {
			return []string{"next operating round"}
		}
	case game.CmdTransferCash:
		amount := strconv.Itoa(params.num("amount"))
		return []string{line(words[0], "gives", params.str("to"), amount), line(words[0], "pays $"+amount, "to", params.str("to"))}
	case game.CmdPayRevenue:
		amount, decision := strconv.Itoa(params.num("amount")), params.str("decision")
		return []string{line(words[0], "revenue", decision, amount), line(words[0], "runs for", amount, decision)}
	case game.CmdLoan:
		return []string{line(words[0], "takes", strconv.Itoa(params.num("count")), "loans")}
	case game.CmdSetPar:
		if president := params.str("president"); president != "" && len(words) == 4 {
			return []string{line(president, "par", words[0], words[2]), line("par", words[0], words[2], president)}
		}
	}
	return nil
}
