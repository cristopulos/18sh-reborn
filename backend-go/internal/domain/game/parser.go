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
	cmd := args.parse(parts)
	if cmd != nil && args.bad != "" {
		return &Command{
			Type:   CmdInvalid,
			Params: map[string]interface{}{"error": args.bad},
		}
	}
	return cmd
}

// argParser remembers the first malformed argument seen while parsing.
type argParser struct{ bad string }

// num reads a required whole number, recording anything else as malformed.
func (p *argParser) num(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		p.reject(s, "is not a whole number")
		return 0
	}
	return n
}

func (p *argParser) reject(token, why string) {
	if p.bad == "" {
		p.bad = strconv.Quote(token) + " " + why
	}
}

func (p *argParser) parse(parts []string) *Command {
	if len(parts) == 0 {
		return nil
	}
	parts = normalizeVerbAliases(parts)

	// Check for global commands first
	switch strings.ToLower(parts[0]) {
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
		// merge <A> + <B> or merge <A> <B>
		if len(parts) == 4 && parts[2] == "+" {
			return &Command{
				Type: CmdMerge,
				Params: map[string]interface{}{
					"absorbed": parts[1],
					"survivor": parts[3],
				},
			}
		}
		if len(parts) == 3 {
			return &Command{
				Type: CmdMerge,
				Params: map[string]interface{}{
					"absorbed": parts[1],
					"survivor": parts[2],
				},
			}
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
	case "set_order", "set-order":
		// Retired with the private draft; kept parsing so users get a clear
		// retirement message instead of "unknown command".
		return &Command{
			Type:   CmdRetiredSetOrder,
			Params: map[string]interface{}{},
		}
	case "buy":
		// buy [private] [player] - Buy a named private (or the cheapest unsold
		// one at face value), optionally naming the buying player.
		params := map[string]interface{}{}
		if len(parts) >= 2 {
			params["company"] = parts[1]
		}
		if len(parts) >= 3 {
			params["player"] = parts[2]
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
		case "buy":
			// <player> buy [private] — a named player acquires a private
			// (companies cannot own privates in this tracker).
			c := &Command{
				Type: CmdBuyPrivate,
				Params: map[string]interface{}{
					"player": entity,
				},
			}
			if len(parts) >= 3 {
				c.Params["company"] = parts[2]
			}
			return c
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
				if len(parts) >= 4 {
					if size, err := strconv.Atoi(parts[3]); err == nil {
						cmd.Params["size"] = size
						if len(parts) >= 5 {
							cmd.Params["president"] = parts[4]
						}
					} else {
						cmd.Params["president"] = parts[3]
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
				return &Command{
					Type: CmdPayRevenue,
					Params: map[string]interface{}{
						"company":  entity,
						"amount":   p.num(parts[2]),
						"decision": decision,
					},
				}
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
				price := 0
				// Check for @price
				for i := 4; i < len(parts); i++ {
					if strings.HasPrefix(parts[i], "@") {
						price = p.num(strings.TrimPrefix(parts[i], "@"))
						continue
					}
					p.reject(parts[i], "is not a price (use @<price>)")
				}
				return &Command{
					Type: CmdShortShares,
					Params: map[string]interface{}{
						"player":  entity,
						"company": company,
						"count":   count,
						"price":   price,
					},
				}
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
			// lives on the first token only).
			return &Command{
				Type: CmdCompanyDone,
				Params: map[string]interface{}{
					"company": entity,
				},
			}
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
			// <company> acquire <acquirer> <bid> [friendly] — record the sale
			// of a company in the gray acquisition area, or with `friendly`
			// (§14.2.3) of one in the white area: market-value minimum bid
			// and bank-paid treasury-share compensation.
			if len(parts) >= 4 {
				cmd := &Command{
					Type: CmdAcquire,
					Params: map[string]interface{}{
						"company":  entity,
						"acquirer": parts[2],
						"bid":      p.num(parts[3]),
					},
				}
				if len(parts) >= 5 {
					if strings.EqualFold(parts[4], "friendly") {
						cmd.Params["friendly"] = true
					} else {
						p.reject(parts[4], "is not recognised here (only `friendly` can follow the bid)")
					}
				}
				return cmd
			}
		case "convert":
			// <company> convert — 2→5 or 5→10 share conversion (M&A round)
			return &Command{
				Type: CmdConvert,
				Params: map[string]interface{}{
					"company": entity,
				},
			}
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

	if n := atoi(parts[2]); n > 0 && !strings.HasPrefix(parts[2], "@") {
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
	var price int
	var source string

	idx := targetIdx + 1
	for idx < len(parts) {
		part := parts[idx]
		lower := strings.ToLower(part)

		if lower == "from" && idx+1 < len(parts) && isBuy {
			source = parts[idx+1]
			idx += 2
			continue
		}

		if strings.HasPrefix(part, "@") {
			price = p.num(strings.TrimPrefix(part, "@"))
			idx++
			continue
		}

		// A bare numeric token after the target is also a price (the user's
		// `BOB b 2 NYC 120 from NYC` form). At most one price is read.
		if price == 0 {
			if n := atoi(part); n > 0 {
				price = n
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
				"price":   price,
			},
		}
		if source != "" {
			cmd.Params["source"] = strings.ToUpper(source)
		}
		return cmd
	}
	return &Command{
		Type: CmdSellShares,
		Params: map[string]interface{}{
			"seller":  entity,
			"company": target,
			"count":   count,
			"price":   price,
		},
	}
}

// atoi converts a fully numeric string to int, returning 0 for anything else.
// It only probes whether an optional token is a number; required numbers go
// through argParser.num, which reports malformed input.
func atoi(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}
