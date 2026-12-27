package game

import (
	"strconv"
	"strings"
)

// ParseCommand takes a command string and parses it into a Command.
// It handles the full command syntax including shortcuts and optional parameters.
func ParseCommand(input string) (*Command, error) {
	parts := strings.Fields(input)
	if len(parts) == 0 {
		return nil, nil
	}
	return ParseCommandParts(parts), nil
}

// entityVerbAliases maps short, unambiguous entity verbs to their canonical
// spelling. Normalization happens before the entity switch so handlers and
// feedback always see the canonical verb.
var entityVerbAliases = map[string]string{
	"int": "interest",
	"ln":  "loan",
	"rep": "repay",
	"liq": "liquidate",
	"acq": "acquire",
	"rev": "revenue",
	"div": "dividends",
}

// namingVerbs are the global commands whose second token is a name, so that
// `player div 600` adds a player called DIV.
var namingVerbs = map[string]bool{
	"player": true, "p": true, "remove": true, "close": true, "order": true, "turnorder": true, "merge": true,
	"corporder": true, "corp-order": true, "bankrupt": true, "lastcert": true, "buy": true, "variant": true, "var": true,
}

// normalizeVerbAliases rewrites the entity verb (the second token) to its
// canonical form. Global verbs and single-token commands are untouched.
func normalizeVerbAliases(parts []string) []string {
	if len(parts) < 2 {
		return parts
	}
	canonical, ok := entityVerbAliases[strings.ToLower(parts[1])]
	if !ok {
		return parts
	}
	normalized := make([]string, len(parts))
	copy(normalized, parts)
	normalized[1] = canonical
	return normalized
}

// ParseCommandParts parses command parts (string slice) into a Command.
// Returns nil if the command is not recognized or malformed.
//
// A recognised command with a malformed argument (`UP revenue 1OO dividend`)
// comes back as CmdInvalid instead of silently running with a zero.
func ParseCommandParts(parts []string) *Command {
	var args argParser
	return args.command(parts)
}

func (p *argParser) command(parts []string) *Command {
	cmd := p.parse(parts)
	if cmd != nil && p.bad != "" {
		return &Command{
			Type:   CmdInvalid,
			Params: map[string]interface{}{"error": p.bad},
		}
	}
	return cmd
}

// ParseEntityCommandParts parses a line that starts with a player or company,
// even when its name is also a command word (a player P).
func ParseEntityCommandParts(parts []string) *Command {
	args := argParser{entityFirst: true}
	return args.command(parts)
}

// argParser remembers the first malformed argument seen while parsing.
type argParser struct {
	bad         string
	entityFirst bool // the first token names a player or company
}

// maxTypedNumber is the single bound on whole numbers written by the user.
// It keeps every command's arithmetic far from integer overflow.
const maxTypedNumber = 1_000_000_000

// parseTypedNumber is the one place typed whole numbers are parsed. parsed is
// false for non-numbers; why names an out-of-range number.
func parseTypedNumber(s string) (n int, parsed bool, why string) {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false, ""
	}
	if n > maxTypedNumber || n < -maxTypedNumber {
		return 0, false, "is too large (numbers are limited to " + strconv.Itoa(maxTypedNumber) + ")"
	}
	return n, true, ""
}

// num reads a required whole number, recording anything else as malformed.
func (p *argParser) num(s string) int {
	n, parsed, why := parseTypedNumber(s)
	if why != "" {
		p.reject(s, why)
		return 0
	}
	if !parsed {
		p.reject(s, "is not a whole number")
		return 0
	}
	return n
}

// probeNumber reads an optional whole number. Out-of-range numbers are
// rejected; non-numeric tokens are simply not numbers.
func (p *argParser) probeNumber(s string) (int, bool) {
	n, parsed, why := parseTypedNumber(s)
	if why != "" {
		p.reject(s, why)
		return 0, false
	}
	return n, parsed
}

func (p *argParser) reject(token, why string) {
	if p.bad == "" {
		p.bad = strconv.Quote(token) + " " + why
	}
}

// addOptionChoice records one holder's option decision for a 1862 merger or
// refinance. Holder names are compared case-insensitively, so naming one twice
// (in the same list or under both keywords) is refused.
func addOptionChoice(choices map[string]string, holder, choice string) string {
	name := strings.ToUpper(holder)
	if _, exists := choices[name]; exists {
		return strconv.Quote(holder) + " is named twice in the option choices"
	}
	choices[name] = choice
	return ""
}

// parseRefinanceChoices parses the optional sell/redeem lists after
// `<company> refinance`. Each keyword takes one or more holder names.
func (p *argParser) parseRefinanceChoices(tokens []string) (map[string]string, string) {
	choices := make(map[string]string)
	mode := ""
	hasName := false
	for _, token := range tokens {
		lower := strings.ToLower(token)
		if mode == "" {
			if lower != "sell" && lower != "redeem" {
				return nil, strconv.Quote(token) + " is not an option choice — use sell <holder...> or redeem <holder...>"
			}
			mode = lower
			hasName = false
			continue
		}
		if hasName && (lower == "sell" || lower == "redeem") {
			mode = lower
			hasName = false
			continue
		}
		if err := addOptionChoice(choices, token, mode); err != "" {
			return nil, err
		}
		hasName = true
	}
	if mode != "" && !hasName {
		return nil, mode + " needs at least one holder name"
	}
	return choices, ""
}

func (p *argParser) parse(parts []string) *Command {
	if len(parts) == 0 {
		return nil
	}
	global := strings.ToLower(parts[0])
	if p.entityFirst {
		global = ""
	}
	if !namingVerbs[global] {
		parts = normalizeVerbAliases(parts)
	}

	// Check for global commands first
	switch global {
	case "player", "p":
		if len(parts) >= 3 {
			return &Command{
				Type: CmdAddPlayer,
				Params: map[string]interface{}{
					"name": parts[1],
					"cash": p.num(parts[2]),
				},
			}
		}
	case "remove":
		if len(parts) >= 2 {
			return &Command{
				Type: CmdRemovePlayer,
				Params: map[string]interface{}{
					"name": parts[1],
				},
			}
		}
	case "next":
		if len(parts) >= 2 {
			return &Command{
				Type: CmdNextRound,
				Params: map[string]interface{}{
					"round": parts[1],
				},
			}
		}
	case "merge":
		// merge <A> + <B> [norun] [by <player>] [sell|redeem <holder>...] or merge <A> <B> [...]
		// 1862 adds `norun` (an acquisition at the END of the survivor's turn),
		// `by <player>` (the director who initiated the merger) and option
		// choices (`sell`/`redeem` followed by one or more holder names, any
		// position after the companies). A holder/keyword name works as the
		// first name after a keyword, just as `by <player>` takes its next token.
		args := parts[1:]
		norun := false
		initiator := ""
		rest := make([]string, 0, len(args))
		choices := make(map[string]string)
		mode := ""
		hasName := false
		for i := 0; i < len(args); i++ {
			token := args[i]
			lower := strings.ToLower(token)
			if mode != "" && !hasName {
				if err := addOptionChoice(choices, token, mode); err != "" {
					return &Command{Type: CmdInvalid, Params: map[string]interface{}{"error": err}}
				}
				hasName = true
				continue
			}
			if mode != "" && hasName {
				switch lower {
				case "sell", "redeem":
					mode = lower
					hasName = false
					continue
				case "norun":
					norun = true
					mode = ""
					continue
				case "by":
					if i+1 >= len(args) {
						return nil
					}
					initiator = args[i+1]
					i++
					mode = ""
					continue
				default:
					if err := addOptionChoice(choices, token, mode); err != "" {
						return &Command{Type: CmdInvalid, Params: map[string]interface{}{"error": err}}
					}
					continue
				}
			}
			switch lower {
			case "norun":
				norun = true
			case "by":
				if i+1 >= len(args) {
					return nil
				}
				initiator = args[i+1]
				i++
			case "sell", "redeem":
				mode = lower
				hasName = false
			default:
				rest = append(rest, token)
			}
		}
		if mode != "" && !hasName {
			return &Command{Type: CmdInvalid, Params: map[string]interface{}{"error": mode + " needs at least one holder name"}}
		}
		var absorbed, survivor string
		switch len(rest) {
		case 3:
			if rest[1] != "+" {
				return nil
			}
			absorbed, survivor = rest[0], rest[2]
		case 2:
			absorbed, survivor = rest[0], rest[1]
		default:
			return nil
		}
		cmd := &Command{
			Type: CmdMerge,
			Params: map[string]interface{}{
				"absorbed": absorbed,
				"survivor": survivor,
			},
		}
		if norun {
			cmd.Params["norun"] = true
		}
		if initiator != "" {
			cmd.Params["initiator"] = initiator
		}
		if len(choices) > 0 {
			cmd.Params["optionChoices"] = choices
		}
		return cmd
	case "lner":
		// lner — 1862: record the LNER formation and start the final set.
		return &Command{
			Type:   CmdLNER,
			Params: map[string]interface{}{},
		}
	case "end_game", "endgame":
		return &Command{
			Type:   CmdEndGame,
			Params: map[string]interface{}{},
		}
	case "banksize":
		if len(parts) >= 2 {
			return &Command{
				Type: CmdSetBankSize,
				Params: map[string]interface{}{
					"size": p.num(parts[1]),
				},
			}
		}
	case "sharestobank":
		if len(parts) >= 2 {
			on := strings.ToLower(parts[1])
			value := false
			if on == "on" || on == "true" {
				value = true
			}
			return &Command{
				Type: CmdSetSharesToBank,
				Params: map[string]interface{}{
					"on": value,
				},
			}
		}
	case "close":
		if len(parts) >= 2 {
			return &Command{
				Type: CmdRemoveCompany,
				Params: map[string]interface{}{
					"name": parts[1],
				},
			}
		}
	case "rounding":
		if len(parts) >= 2 {
			return &Command{
				Type: CmdSetRounding,
				Params: map[string]interface{}{
					"method": parts[1],
				},
			}
		}
	case "companycredits":
		return &Command{
			Type:   CmdToggleCredits,
			Params: map[string]interface{}{},
		}
	case "variant", "var":
		if len(parts) >= 2 {
			// Multi-word names ("1889 Shikkoku") are joined back together.
			return &Command{
				Type: CmdSetVariant,
				Params: map[string]interface{}{
					"variant": strings.Join(parts[1:], " "),
				},
			}
		}
		// Return nil to signal interactive mode needed
		return nil
	case "closeprivates", "closeprivs":
		return &Command{
			Type:   CmdClosePrivates,
			Params: map[string]interface{}{},
		}
	case "order", "turnorder":
		// order <p1> <p2> ... — set the stock-round player rotation. Must list
		// every registered player exactly once (validated by the handler).
		if len(parts) >= 2 {
			return &Command{
				Type: CmdSetTurnOrder,
				Params: map[string]interface{}{
					"players": parts[1:],
				},
			}
		}
	case "undo", "u":
		return &Command{
			Type:   CmdUndo,
			Params: map[string]interface{}{},
		}
	case "phase":
		// phase <6H> — 1849 phase tracker (forward only).
		if len(parts) >= 2 {
			return &Command{
				Type:   CmdSetPhase,
				Params: map[string]interface{}{"phase": parts[1]},
			}
		}
	case "corporder", "corp-order":
		// corporder AFG RCS ... | corporder random — 1849 starting order.
		if len(parts) >= 2 {
			if len(parts) == 2 && strings.EqualFold(parts[1], "random") {
				return &Command{
					Type:   CmdCorpOrder,
					Params: map[string]interface{}{"random": true},
				}
			}
			return &Command{
				Type:   CmdCorpOrder,
				Params: map[string]interface{}{"companies": append([]string(nil), parts[1:]...)},
			}
		}
	case "option":
		// option <name> on|off — 1849 per-game options (before the first par).
		if len(parts) >= 3 {
			var on bool
			switch strings.ToLower(parts[2]) {
			case "on", "true", "1":
				on = true
			case "off", "false", "0":
				on = false
			default:
				return &Command{
					Type:   CmdInvalid,
					Params: map[string]interface{}{"error": strconv.Quote(parts[2]) + " is not on or off"},
				}
			}
			return &Command{
				Type: CmdSetOption,
				Params: map[string]interface{}{
					"name": strings.ToLower(parts[1]),
					"on":   on,
				},
			}
		}
	case "bankrupt":
		// bankrupt <company> — 1849 bankruptcy of a corporation.
		if len(parts) >= 2 {
			return &Command{
				Type:   CmdBankrupt,
				Params: map[string]interface{}{"company": parts[1]},
			}
		}
	case "lastcert":
		// lastcert <company> <holder> — 1849 last certificate designation.
		if len(parts) >= 3 {
			return &Command{
				Type: CmdLastCert,
				Params: map[string]interface{}{
					"company": parts[1],
					"holder":  parts[2],
				},
			}
		}
	case "set_order", "set-order":
		// Retired with the private draft; kept parsing so users get a clear
		// retirement message instead of "unknown command".
		return &Command{
			Type:   CmdRetiredSetOrder,
			Params: map[string]interface{}{},
		}
	case "buy":
		// buy [private] [player] [price] [by starter] - Buy a named private (or
		// the cheapest unsold one at face value), optionally naming the buying
		// player, the price paid and the player who started the auction.
		params := map[string]interface{}{}
		rest := make([]string, 0, len(parts)-1)
		start := 1
		if len(parts) >= 2 && strings.EqualFold(parts[1], "private") {
			start = 2 // the optional keyword, not a private company's name
		}
		for i := start; i < len(parts); i++ {
			if strings.EqualFold(parts[i], "by") && i+1 < len(parts) {
				params["starter"] = parts[i+1]
				i++
				continue
			}
			rest = append(rest, parts[i])
		}
		if len(rest) >= 1 {
			params["company"] = rest[0]
		}
		var afterCompany []string
		if len(rest) > 1 {
			afterCompany = rest[1:]
		}
		for _, token := range afterCompany {
			if n, ok := p.probeNumber(token); ok {
				if _, hasPrice := params["price"]; hasPrice {
					p.reject(token, "is not recognised here (only one price can follow the private)")
					break
				}
				params["price"] = n
				continue
			}
			if _, hasPlayer := params["player"]; hasPlayer {
				p.reject(token, "is not recognised here (only one player can follow the private)")
				break
			}
			params["player"] = token
		}
		return &Command{
			Type:   CmdBuyPrivate,
			Params: params,
		}
	}

	// Check for entity commands (format: <entity> <command> ...)
	if len(parts) >= 2 {
		entity := parts[0]
		cmd := strings.ToLower(parts[1])

		switch cmd {
		case "buy", "buys":
			// <player> buy [private] — a named player acquires a private.
			// 1849 adds two company forms:
			//   <company> buy <private> <price>      (a company buys a private)
			//   <company> buy[s] token <company> <price> (station token sale)
			if len(parts) >= 3 && strings.EqualFold(parts[2], "token") {
				if len(parts) >= 5 {
					return &Command{
						Type: CmdBuyToken,
						Params: map[string]interface{}{
							"company": entity,
							"target":  parts[3],
							"price":   p.num(parts[4]),
						},
					}
				}
				return &Command{
					Type:   CmdInvalid,
					Params: map[string]interface{}{"error": "token purchase needs a seller and a price: <CO> buys token <CO> <price>"},
				}
			}
			privateWord := len(parts) >= 3 && strings.EqualFold(parts[2], "private")
			if cmd == "buys" && !privateWord {
				// Not a token purchase: the share parser handles `buys`.
				return p.parseBuySell(parts, entity, true)
			}
			// <entity> buy[s] [private] <private> [<price>] — the keyword makes
			// `buys` mean the same as `buy` here. The dispatcher decides whether
			// the buyer is a player (a private purchase; the trailing price is
			// the 1849 auction result, ignored by the other variants) or a
			// company (1849 company purchase). Keeping one shape restores the
			// pre-1849 behavior of `ALICE buy SC 60` in every other variant.
			c := &Command{
				Type: CmdBuyPrivate,
				Params: map[string]interface{}{
					"player":     entity,
					"fromEntity": true,
				},
			}
			start := 2
			if privateWord {
				start = 3
			}
			rest := make([]string, 0, len(parts)-start)
			for i := start; i < len(parts); i++ {
				if strings.EqualFold(parts[i], "by") && i+1 < len(parts) {
					c.Params["starter"] = parts[i+1]
					i++
					continue
				}
				rest = append(rest, parts[i])
			}
			if len(rest) >= 1 && rest[0] != "" {
				if n, ok := p.probeNumber(rest[0]); ok {
					c.Params["price"] = n
					rest = rest[1:]
				} else {
					c.Params["company"] = rest[0]
					rest = rest[1:]
				}
			}
			for _, token := range rest {
				if n, ok := p.probeNumber(token); ok {
					if _, hasPrice := c.Params["price"]; hasPrice {
						p.reject(token, "is not recognised here (only one price can follow the private)")
						break
					}
					c.Params["price"] = n
					continue
				}
				p.reject(token, "is not recognised here (try `by <player>`)")
				break
			}
			return c
		case "issue":
			// <company> issue <n> — 1849: sell own shares to the bank pool.
			if len(parts) >= 3 {
				return &Command{
					Type: CmdIssueShares,
					Params: map[string]interface{}{
						"company": entity,
						"count":   p.num(parts[2]),
					},
				}
			}
		case "redeem":
			// <company> redeem <n> — 1849: buy certificates back from the pool.
			if len(parts) >= 3 {
				return &Command{
					Type: CmdRedeemShares,
					Params: map[string]interface{}{
						"company": entity,
						"count":   p.num(parts[2]),
					},
				}
			}
		case "etoken":
			// <company> etoken — 1849 electric option: buy an E-token.
			return &Command{
				Type: CmdEToken,
				Params: map[string]interface{}{
					"company": entity,
				},
			}
		case "rescue":
			// <player> rescue — 1849: 500 from the bank, 750 off final score.
			return &Command{
				Type: CmdRescue,
				Params: map[string]interface{}{
					"player": entity,
				},
			}
		case "float", "f":
			if len(parts) >= 3 {
				shareSize := 10
				if len(parts) >= 4 {
					shareSize = p.num(parts[3])
					if shareSize <= 0 {
						shareSize = 10
					}
				}
				return &Command{
					Type: CmdAddCompany,
					Params: map[string]interface{}{
						"name":      entity,
						"cash":      p.num(parts[2]),
						"shareSize": shareSize,
					},
				}
			}
		case "value", "val", "v":
			if len(parts) >= 3 {
				return &Command{
					Type: CmdSetValue,
					Params: map[string]interface{}{
						"company": entity,
						"value":   p.num(parts[2]),
					},
				}
			}
		case "par":
			// <company> par <amount> [size] [president] [by <starter>]
			// 1862 adds: [bid <n>] (chartered Parliament start) and the
			// `unchartered` keyword (stock-round start).
			// The fourth token is a share size when it is numeric, otherwise the
			// legacy optional president name.
			// `by` names the player who started the auction when somebody else
			// won it.
			starter := ""
			if n := len(parts); n >= 5 && strings.EqualFold(parts[n-2], "by") {
				starter = parts[n-1]
				parts = parts[:n-2]
			}
			if len(parts) >= 3 {
				cmd := &Command{
					Type: CmdSetPar,
					Params: map[string]interface{}{
						"company": entity,
						"amount":  p.num(parts[2]),
					},
				}
				for i := 3; i < len(parts); i++ {
					lower := strings.ToLower(parts[i])
					switch {
					case lower == "bid" && i+1 < len(parts):
						cmd.Params["bid"] = p.num(parts[i+1])
						i++
					case lower == "unchartered":
						cmd.Params["unchartered"] = true
					case lower == "size" && i+1 < len(parts):
						cmd.Params["size"] = p.num(parts[i+1])
						i++
					default:
						if _, hasSize := cmd.Params["size"]; !hasSize {
							if size, ok := p.probeNumber(parts[i]); ok {
								cmd.Params["size"] = size
								continue
							}
						}
						if _, hasPresident := cmd.Params["president"]; !hasPresident {
							cmd.Params["president"] = parts[i]
						}
					}
				}
				if starter != "" {
					cmd.Params["starter"] = starter
				}
				return cmd
			}
		case "cash", "c":
			if len(parts) >= 3 {
				return &Command{
					Type: CmdAdjustCash,
					Params: map[string]interface{}{
						"entity": entity,
						"amount": p.num(parts[2]),
					},
				}
			}
		case "income", "i":
			if len(parts) >= 3 {
				return &Command{
					Type: CmdSetIncome,
					Params: map[string]interface{}{
						"entity": entity,
						"income": p.num(parts[2]),
					},
				}
			}
		case "dividends", "div", "d":
			if len(parts) >= 3 {
				return &Command{
					Type: CmdPayDividends,
					Params: map[string]interface{}{
						"company": entity,
						"amount":  p.num(parts[2]),
						"isHalf":  false,
					},
				}
			}
		case "halfdividends", "half":
			if len(parts) >= 3 {
				return &Command{
					Type: CmdPayDividends,
					Params: map[string]interface{}{
						"company": entity,
						"amount":  p.num(parts[2]),
						"isHalf":  true,
					},
				}
			}
		case "revenue", "rev":
			// <company> revenue <amount> <decision>
			// decision: keep, dividend (div, d), halfdividend (half)
			if len(parts) >= 4 {
				decision := strings.ToLower(parts[3])
				cmd := &Command{
					Type: CmdPayRevenue,
					Params: map[string]interface{}{
						"company":  entity,
						"amount":   p.num(parts[2]),
						"decision": decision,
					},
				}
				// 1860: ... subsidy <n>, the credits for the halts visited.
				if len(parts) >= 6 && strings.EqualFold(parts[4], "subsidy") {
					cmd.Params["subsidy"] = p.num(parts[5])
				}
				return cmd
			}
		case "split":
			if len(parts) >= 3 {
				return &Command{
					Type: CmdSplitShares,
					Params: map[string]interface{}{
						"company": entity,
						"newSize": p.num(parts[2]),
					},
				}
			}
		case "short":
			// <player> short <count> <company> [@price]
			if len(parts) >= 4 {
				count := p.num(parts[2])
				company := parts[3]
				short := &Command{
					Type: CmdShortShares,
					Params: map[string]interface{}{
						"player":  entity,
						"company": company,
						"count":   count,
					},
				}
				// Check for @price
				for i := 4; i < len(parts); i++ {
					if strings.HasPrefix(parts[i], "@") {
						short.Params["price"] = p.num(strings.TrimPrefix(parts[i], "@"))
						continue
					}
					p.reject(parts[i], "is not a price (use @<price>)")
				}
				return short
			}
		case "loan":
			// <company> loan <n>
			if len(parts) >= 3 {
				return &Command{
					Type: CmdLoan,
					Params: map[string]interface{}{
						"company": entity,
						"count":   p.num(parts[2]),
					},
				}
			}
		case "repay":
			// <company> repay <n>
			if len(parts) >= 3 {
				return &Command{
					Type: CmdRepay,
					Params: map[string]interface{}{
						"company": entity,
						"count":   p.num(parts[2]),
					},
				}
			}
		case "interest":
			// <company> interest — pay the interest due this OR
			return &Command{
				Type: CmdInterest,
				Params: map[string]interface{}{
					"company": entity,
				},
			}
		case "red":
			// <company> red — mark RED for a pending liquidation. This is a
			// tracker override for mechanics the engine cannot infer; forced 0l
			// landings (interest failure, bankruptcy) also set RED automatically.
			return &Command{
				Type: CmdMarkRed,
				Params: map[string]interface{}{
					"company": entity,
				},
			}
		case "unred":
			// <company> unred — clear a mistakenly-set RED marker before the
			// recorded liquidation.
			return &Command{
				Type: CmdClearRed,
				Params: map[string]interface{}{
					"company": entity,
				},
			}
		case "pass":
			// <player> pass — nothing done this stock-round turn
			return &Command{
				Type: CmdPass,
				Params: map[string]interface{}{
					"player": entity,
				},
			}
		case "done", "end":
			// <company> done — the corporation finished its actions this OR.
			// `end` is an unambiguous alias (the global `end_game`/`endgame`
			// lives on the first token only). 1860 adds `noroute`: a company
			// without a route does not become insolvent.
			cmd := &Command{
				Type: CmdCompanyDone,
				Params: map[string]interface{}{
					"company": entity,
				},
			}
			if len(parts) >= 3 && strings.EqualFold(parts[2], "noroute") {
				cmd.Params["noroute"] = true
			}
			return cmd
		case "exchange":
			// <player> exchange <private> — 1860: take the reserved share.
			if len(parts) == 3 {
				return &Command{
					Type:   CmdExchange,
					Params: map[string]interface{}{"player": entity, "private": parts[2]},
				}
			}
		case "train":
			// <company> train <type> [<price> from <company>] — 1860.
			if len(parts) == 3 {
				return &Command{
					Type:   CmdBuyTrain,
					Params: map[string]interface{}{"company": entity, "train": parts[2]},
				}
			}
			if len(parts) == 6 && strings.EqualFold(parts[4], "from") {
				return &Command{
					Type: CmdBuyTrain,
					Params: map[string]interface{}{
						"company": entity, "train": parts[2], "price": p.num(parts[3]), "from": parts[5],
					},
				}
			}
			return &Command{
				Type:   CmdInvalid,
				Params: map[string]interface{}{"error": "use <CO> train <type> for a train of the bank, <CO> train <type> <price> from <CO> for another company's"},
			}
		case "discard":
			// <company> discard <type> — 1860: return a train over the limit.
			if len(parts) == 3 {
				return &Command{
					Type:   CmdDiscardTrain,
					Params: map[string]interface{}{"company": entity, "train": parts[2]},
				}
			}
		case "bankrupt":
			// <company> bankrupt — 1862: auto-pay holders, wipe and restart.
			return &Command{
				Type: CmdBankrupt,
				Params: map[string]interface{}{
					"company": entity,
				},
			}
		case "tokens":
			// <company> tokens <n> — 1862 unchartered token purchase at float.
			if len(parts) >= 3 {
				return &Command{
					Type: CmdTokens,
					Params: map[string]interface{}{
						"company": entity,
						"count":   p.num(parts[2]),
					},
				}
			}
		case "trainless":
			// <company> trainless — 1862: toggle half-value shares.
			return &Command{
				Type: CmdTrainless,
				Params: map[string]interface{}{
					"company": entity,
				},
			}
		case "hudson":
			// <company> hudson <revenue> — 1862: G Hudson Manoeuvre dividend.
			if len(parts) >= 3 {
				return &Command{
					Type: CmdHudson,
					Params: map[string]interface{}{
						"company": entity,
						"amount":  p.num(parts[2]),
					},
				}
			}
		case "refinance":
			// <company> refinance [sell|redeem <holder>...] — 1862: the
			// half-return exchange, with optional holder option choices.
			params := map[string]interface{}{"company": entity}
			choices, err := p.parseRefinanceChoices(parts[2:])
			if err != "" {
				return &Command{Type: CmdInvalid, Params: map[string]interface{}{"error": err}}
			}
			if len(choices) > 0 {
				params["optionChoices"] = choices
			}
			return &Command{Type: CmdRefinance, Params: params}
		case "liquidate":
			// <company> liquidate <bid> [<acquirer>] — record a 0l sale directly
			if len(parts) >= 3 {
				cmd := &Command{
					Type: CmdLiquidate,
					Params: map[string]interface{}{
						"company": entity,
						"bid":     p.num(parts[2]),
					},
				}
				if len(parts) >= 4 {
					cmd.Params["acquirer"] = parts[3]
				}
				return cmd
			}
		case "acquire":
			// <company> acquire <acquirer> <bid> [friendly] [repay N] — record
			// the sale of a company in the gray acquisition area, or with
			// `friendly` (§14.2.3) of one in the white area: market-value
			// minimum bid and bank-paid treasury-share compensation. `repay N`
			// pays off acquired loans at once (§14.2.2).
			if len(parts) >= 4 {
				cmd := &Command{
					Type: CmdAcquire,
					Params: map[string]interface{}{
						"company":  entity,
						"acquirer": parts[2],
						"bid":      p.num(parts[3]),
					},
				}
				for i := 4; i < len(parts); i++ {
					switch lower := strings.ToLower(parts[i]); lower {
					case "friendly":
						cmd.Params["friendly"] = true
					case "repay":
						if i+1 >= len(parts) {
							p.reject(parts[i], "needs a loan count")
							break
						}
						cmd.Params["repay"] = p.num(parts[i+1])
						i++
					default:
						p.reject(parts[i], "is not recognised here (only `friendly` and `repay N` can follow the bid)")
					}
				}
				return cmd
			}
		case "convert":
			// <company> convert [loans N] — 2→5 or 5→10 share conversion (M&A
			// round); N loans may be taken after the size change.
			cmd := &Command{
				Type: CmdConvert,
				Params: map[string]interface{}{
					"company": entity,
				},
			}
			if len(parts) >= 3 {
				if strings.EqualFold(parts[2], "loans") {
					if len(parts) < 4 {
						p.reject(parts[2], "needs a loan count")
					} else {
						cmd.Params["loans"] = p.num(parts[3])
					}
					if len(parts) > 4 {
						p.reject(parts[4], "is not recognised here (only `loans N` can follow convert)")
					}
				} else {
					p.reject(parts[2], "is not recognised here (only `loans N` can follow convert)")
				}
			}
			return cmd
		case "transfer":
			// <player> transfer <n> <company> to <player2> — friendly sale (M&A)
			if len(parts) >= 6 && strings.ToLower(parts[4]) == "to" {
				return &Command{
					Type: CmdTransferShares,
					Params: map[string]interface{}{
						"from":    entity,
						"count":   p.num(parts[2]),
						"company": parts[3],
						"to":      parts[5],
					},
				}
			}
		}
	}

	// Check for share transactions (format: <entity> <action> [n] <target> [@price])
	if len(parts) >= 3 {
		entity := parts[0]
		action := strings.ToLower(parts[1])

		switch action {
		case "buys", "b":
			return p.parseBuySell(parts, entity, true)
		case "sells", "s":
			return p.parseBuySell(parts, entity, false)
		}
	}

	// Check for transfer (format: <from> give <n> to <to>)
	if len(parts) >= 5 && strings.ToLower(parts[1]) == "give" && strings.ToLower(parts[3]) == "to" {
		return &Command{
			Type: CmdTransferCash,
			Params: map[string]interface{}{
				"from":   parts[0],
				"to":     parts[4],
				"amount": p.num(parts[2]),
			},
		}
	}

	return nil
}

// parseBuySell parses buy and sell commands
func (p *argParser) parseBuySell(parts []string, entity string, isBuy bool) *Command {
	if len(parts) < 3 {
		return nil
	}

	var count int
	var targetIdx int

	if n, ok := p.probeNumber(parts[2]); ok && n > 0 && !strings.HasPrefix(parts[2], "@") {
		count = n
		targetIdx = 3
	} else {
		count = 1
		targetIdx = 2
	}

	if targetIdx >= len(parts) {
		return nil
	}

	target := parts[targetIdx]
	price, priced := 0, false
	var source string
	flat := false
	total := false

	idx := targetIdx + 1
	for idx < len(parts) {
		part := parts[idx]
		lower := strings.ToLower(part)

		if lower == "from" && idx+1 < len(parts) && isBuy {
			source = parts[idx+1]
			idx += 2
			continue
		}
		if lower == "flat" && !isBuy {
			flat = true
			idx++
			continue
		}
		if lower == "total" && !isBuy {
			total = true
			idx++
			continue
		}

		if strings.HasPrefix(part, "@") {
			if priced {
				p.reject(part, "is not a price or source")
				idx++
				continue
			}
			price, priced = p.num(strings.TrimPrefix(part, "@")), true
			idx++
			continue
		}

		// A bare numeric token after the target is also a price (the user's
		// `BOB b 2 NYC 120 from NYC` form). At most one price is read.
		if !priced {
			if n, ok := p.probeNumber(part); ok && n > 0 {
				price, priced = n, true
				idx++
				continue
			}
		}

		p.reject(part, "is not a price or source")
		idx++
	}

	if isBuy {
		cmd := &Command{
			Type: CmdBuyShares,
			Params: map[string]interface{}{
				"buyer":   entity,
				"company": target,
				"count":   count,
			},
		}
		if priced {
			cmd.Params["price"] = price
		}
		if source != "" {
			cmd.Params["source"] = strings.ToUpper(source)
		}
		return cmd
	}
	cmd := &Command{
		Type: CmdSellShares,
		Params: map[string]interface{}{
			"seller":  entity,
			"company": target,
			"count":   count,
		},
	}
	if priced {
		cmd.Params["price"] = price
	}
	if flat {
		cmd.Params["flat"] = true
	}
	if total {
		cmd.Params["total"] = true
	}
	return cmd
}

// atoi converts a fully numeric string to int, returning 0 for anything else.
// It only probes whether an optional token is a number; required numbers go
// through argParser.num, which reports malformed input.
func atoi(s string) int {
	n, parsed, why := parseTypedNumber(s)
	if !parsed || why != "" {
		return 0
	}
	return n
}
