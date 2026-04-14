# README_AUCTION.md

## 1830‑Style Zipper Auction in **18sh‑reborn**

This feature implements the *zipper* private company auction that is a staple of the classic 1830 game. It introduces a deterministic turn order, bidding rules, cascade mechanics, priority deals and an emergency exit.

---

### How it works

1. **Set the Turn Order** – Before the auction starts the players choose a clockwise order using `set_order <p1> <p2> …`. The first player in that list will buy the cheapest private, and subsequent turns follow the order.
2. **Start the Auction** – `start_auction` loads all private companies for the chosen variant, sets the first offer to the cheapest private and reads the command help text.
3. **Private Company Transactions**
   * **buy** – Only the player who is next in turn may buy the *cheapest unsold private* for face value.
   * **bid** – Any other private that has not yet been bought may be bid on. The first bid must be `FaceValue + 5` and subsequent bids increase by `5`. Bidding can be performed by any player, even the one who will buy the next private, but cannot be on the cheapest unsold private.
4. **Cascade** – When a private is bought or when an auction resolves to a single bidder, the purchase automatically continues up the face‑value chain (higher face values) as long as there are no bids or only a single bid on each company. The cascade stops on the first company that:
   * has **no bids** (unlocking it for the next player),
   * has **multiple bids** (pauses the auction – the resolver must decide a winner).
5. **Priority Deal** – After every transaction the priority deal (next dealer) is set to the player on the right (clockwise) of the last buyer.
5. **Resolve** – When an auction pauses due to multiple bids, a resolver calls `resolve <player> <amount>` to decide the winner and the amount. The paid amount is transferred from the player’s cash, the offer company is marked as sold and the cascade continues.
6. **Force End** – At any point you can abort the auction with `force_end_auction`, which immediately marks the auction as finished and sets the priority deal to the right of the last buyer.

---

### Command Reference
| Command | Syntax | What it does |
|---------|--------|--------------|
| `set_order` | `set_order <p1> <p2> …` | Sets the clockwise turn order and first priority dealer. |
| `start_auction` | `start_auction` | Loads the private companies for the current variant and begins the auction. |
| `buy` | `buy` or `buy <company>` | Buys the cheapest unsold private at face value. If no company name, defaults to the current offer (cheapest). |
| `bid` | `bid <amount> <company>` | Places a bid on a specified private (must be >= `FaceValue +5`, increments of 5). |
| `pass` | `pass` | Passes the current player’s turn. When all non‑bidders have passed and no new bids are placed, the next private is processed automatically. |
| `resolve` | `resolve <player> <amount>` | Finalises a paused auction, awarding the company to the supplied player if the amount ≥ highest bid. Buys trigger cascade logic after resolution. |
| `end_auction` | `end_auction` | Ends the auction when all companies have been sold or resolved. |
| `force_end_auction` | `force_end_auction` | Aborts the auction immediately, regardless of current state. |

**Examples**
```
set_order ALICE BOB CHARLIE
start_auction
buy                       # ALICE buys the cheapest private
bid 55 BYN                # BOB bids 55 on BYN
pass                      # next turn, etc.
resolve BOB 55            # On a paused company
force_end_auction        # abort
```
---

### Rules Recap (1830)
* **Initial Offer** – Always the cheapest private that has not been bought or bid.
* **Bidding Limit** – Minimum: `FaceValue + 5`. Subsequent bids raise the amount by increments of 5.
* **Cascade** – Triggered after a buy or upon auto‑resolve. The cascade checks‐up higher face values and stops at a company that either has no bids or multiple bids (pause). |
| When the auction pauses, only `resolve` can continue it; no passes are allowed until it resumes. |
| **Priority Deal** – The player to the right of the last buyer goes first after each transaction.
---

### Common Scenarios
* **Single‑Bid Resolution** – If only one bid exists on a private, the buyer wins automatically and the cascade continues. No need to call `resolve`.
* **Multiple Bids** – The auction pauses and the next player must decide winner via `resolve`. All other players may pass but the auction will not proceed until cascade resumes.
* **Forced End** – Used in situations where an auction stalls indefinitely or a player wants to abort. The game continues with the last buyer’s priority deal.
---

### Performance and State
The auction state is stored in `game.AuctionState` and is part of the overall `game.State`. All results are bubbled up via `game.Result`, guaranteeing immediate UI feedback.
---

### Further Reading
* 1830 BETA – Wikipedia page for the *bid-and‑cascade* mechanism.
* Code paths:
  * `application/game_service.go` – handlers
  * `domain/game/private_company.go` – struct definitions
  * `domain/game/parser.go` – command parser for auction commands
  * `ui/tui/app.go` – help text shown on startup
---

**Enjoy the sophisticated slice‑and‑dice style of the classic 1830 auction mechanism!**