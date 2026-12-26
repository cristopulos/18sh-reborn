# 1862 — Railway Mania in the Eastern Counties (tracker rules plan)

Status: built

Rules source: `lib/engine/game/g_1862` of the 18xx.games engine. The tracker
records money, shares, prices and certificates. Tokens, permits, trains, track
and every check on the map stay with the players. The map and its best routes
are in `docs/more-maps-plan.md`. The solo and USA/Canada versions are left out.

## Setup

- 2–8 players (meta.rb `PLAYER_RANGE`).
- Bank: £15,000 (`BANK_CASH`), every player count.
- Starting cash: 2£1200, 3£800, 4£600, 5£480, 6£400, 7£345, 8£300.
- Certificate limit: 2:25, 3:18, 4:13, 5:11, 6:10, 7:9, 8:8 (locked at the first share action).
- 20 corporations, all identical in share structure (10 shares: 30% director certificate + 7×10%, float at 50%, max ownership 100%). Random removal before play: 4 corporations removed at 2–6 players (16 remain), 3 at 7 players (17), 2 at 8 (18) — game.rb `setup_preround`.
- Round cycle: Parliament → Parliament → Stock → OR set → Parliament → Stock → OR set → … (the game opens with two consecutive Parliament rounds). ORs per set by phase: A:1, B:2, C:2, D:3, E:3, F:3, G:3, H:3.

``
variant 1862
player Alice 600
player Bob 600
order Alice Bob Carol Dave
``
The bank preset applies automatically (`banksize` overrides it). Starting cash is typed: `player <name> <cash>`.

**Stays at the table** (random or physical, no bookkeeping value): which corporations are removed; the permit deal (6 freight + 6 express + 6 local, shuffled, 1 per corporation, 2 withheld with fewer than 7 players); corporation availability (of the offer order, the last 8 may only start in phase B, the last 4 in phase C, the rest from phase A); priority inside Parliament rounds; tiles, track, tokens.

## Market (verbatim)

Single row, 67 cells (game.rb 66–134), zigzag movement with a ledge:

``
0c 7i 14i 20i 26i 31i 36i 40 44 47 50 52 54p 56r 58p 60r 62p 65r 68p 71r 74p 78r
82p 86r 90p 95r 100p 105r 110r 116r 122r 128r 134r 142r 150r 158r 166r 174r 182r
191r 200r 210i 220i 232i 245i 260i 275i 292i 310i 330i 350i 375i 400j 430j 460j
495j 530j 570j 610j 655j 700j 750j 800j 850j 900j 950j 1000e
``

- `p` chartered par: 54, 58, 62, 68, 74, 82, 90, 100.
- `r` unchartered par: unchartered corporations par on any `r` **or** `p` cell (56–200).
- `c` bankruptcy (0), `e` endgame (1000).
- `i` ignore the first share a **non-president** sells for price movement; `j` ignore the first two. President sales are never ignored.

Movement (stock_movement.rb 162–207): **right +2 cells** (clamped at 1000e), **left −2** (clamped at 0c), **down −1**, **up +1**. Dividends move right, withheld dividends left, sales down.

## Phases

| Phase | ORs/set | Tiles | Train limit | Offboard revenue |
|---|---|---|---|---|
| A | 1 | yellow | 3 per type | white |
| B | 2 | yellow, green | 3 per type | white |
| C | 2 | yellow, green | 3 per type | gray |
| D | 3 | + brown | 3 per type | gray |
| E | 3 | y/g/brown | 2 per type | purple |
| F | 3 | y/g/brown | 2 per type | purple |
| G | 3 | y/g/brown | 3 total | purple |
| H | 3 | y/g/brown | 3 total | purple |

A phase advances the moment the first train of that letter is bought. The tracker does not track trains, so phase, OR count and tile colors stay at the table: the operator types `next OR` once per real OR and `next SR` after the set. The only phase-sensitive tracker behavior is the LNER countdown (below).

## Parliament (charter auction) and obligations

Mechanics (step/charter_auction.rb): players bid for an available charter; opening bid £0, increments £5. A bidder must retain £162 (3 × minimum par 54), so max bid = cash − 162. The winner pays the bank, receives the "<SYM> Obligation", and must immediately par on a `p` cell with 3×par ≤ remaining cash, buying the 30% director certificate at par (full capitalization: the money goes to the **bank**, the company gets nothing per share). They may keep buying 10% certificates at par up to 50% (float) or until cash runs out, then pass.

The tracker records the outcome, not the bidding:

``
ECR par 90 Alice bid 105
``
- 90 must be a `p` cell; Alice needs 105 + 3×90 = £375 cash. Reuses the existing par flow (game_service.go `setPar`: FloatFull buys the president certificate through `buyShares`).
- Auction dynamics, eligibility and Parliament priority stay at the table (the tracker has no Parliament round and cannot verify bids).

**Obligations** (game.rb `enforce_obligations` 689–757, end of every stock round): a chartered corporation parred in Parliament that is still unfloated costs its obligation holder a fine of **5 × par**. Payment order: all their cash to the bank; then their shares *of that corporation* at the effective price (half if it is trainless), 10% certificates before the director certificate (which counts as 3 shares of value); if still unpaid with no other sellable assets, the debt is forgiven; otherwise they sell other shares until covered. In every case the corporation is restarted: shares back to the bank, price token removed, charter rescinded — it can be auctioned again later.

Tracker: on `next OR` (leaving the SR) print a hint naming holder, fine (5×par) and effective share value. Nothing is auto-charged. The table settles with `Alice cash -450` and share sales (`Alice sells 2 ECR @45 flat` — half price if trainless, no price move), then `close ECR` wipes the corporation for its restart. The fine cascade stays at the table because it can cascade into forced sales of arbitrary certificates — too much machinery for a bookkeeper, and rare.

## Chartered and unchartered corporations

Both: 10 shares (30% director + 7×10%), float at 50% bought from the IPO or company (shares now in the pool count), president = director-certificate holder, ownership up to 100%, pool up to 100%.

| | Chartered (Parliament) | Unchartered (stock round) |
|---|---|---|
| Par cells | `p` only: 54–100 | `r` or `p`: 56–200 (54 also, via `p`) |
| Director cert 3×par pays | the bank | the company treasury |
| Later IPO/treasury buys | at **par**, money to bank | at **market price**, money to treasury |
| Own shares | none sold from IPO (unsold IPO sits with the bank); redeemed shares can be held | treasury shares exist |
| At 50% float | bank pays 10×par; company buys 3 tokens for £180 | no payment; choose 2–7 tokens at £40 each from treasury |
| Dividends on own shares | unsold IPO pays nothing; redeemed shares pay the company | treasury and redeemed shares are paid (stays in the company) |
| After LNER or any merger | unsold IPO moves to the market pool | already treasury |

``
ECR par 90 Alice bid 105        # chartered start
ESR par 56 Bob unchartered      # unchartered start
Bob buys 2 ESR                  # treasury at market price (£56 while the token is on 56r)
Bob buys 2 ECR @90 from ECR     # chartered IPO at par (price fixed at par until LNER)
``
Float is automatic at 50% bought from the IPO or company (shares now in the pool count): chartered treasury := 10×par − 180; unchartered treasury unchanged, then `ESR tokens 5` charges £200. A chartered company's market marker is placed when it floats (not at par). (The tracker books chartered IPO money as escrow released at float — money-conservation identical to the bank-paid rules flow: both leave the company with 10×par and the bank net −(10−presold)×par.)

Company share sales (unchartered treasury, or redeemed shares for any company — incl. emergency raises): `ESR sells 2 ESR @65` — bank pays the company at full Stock Market Price (never half, 7.11.1), shares → pool, price 1 down per share only after the float and before the LNER; an explicit `flat` leaves the price unchanged. Chartered corporations' unsold IPO shares are not treasury stock and cannot be sold this way.

**Redeeming stock (7.13).** `ESR buys 1 ESR from pool` — one own share per OR, paid from the company treasury at the current market price; the price does not move. The share sits on the company charter (tracked separately from unsold chartered IPO stock) and pays dividends to the company; it can be sold again under the company share-sale rule above, and players may buy it from the company charter at the market price (6.5.1). A second redemption in the same OR is refused.

## Token fees and permits

- Chartered: 3 tokens at float, £60 each = £180 (automatic).
- Unchartered: 2–7 tokens at float, £40 each, affordability from treasury checked. `<CO> tokens <n>`.
- Later map placement is **free**; max 7 tokens (8 with the optional rule). The London rail-link token is a free once-per-game placement in B15/D15 needing London connectivity — at the table.
- Permits: 1 of freight/express/local per corporation, dealt at setup; only that type may run. A merger's survivor gets the union of permits; a restarted corporation gets its original back. The tracker never needs permits (revenue arrives as one number) — they matter only to the table and the map solver.

Token counts on the map, placement legality, London link, permits: **table** (map-dependent).

## Buying, selling and price movement

**Buying.** Chartered IPO at par → bank; redeemed shares on the company charter at market → company; unchartered treasury and redeemed shares at market → company (the same thing to a buyer; treasury first); pool at market → bank (seller already paid). For a chartered company with both IPO and redeemed shares, `@price` picks the channel (par for IPO, market for redeemed), the IPO is taken first when no price is given, and one command never mixes the two channels. Enforced: certificate limit (over-limit buys rejected), pool cap 100%, no re-buying a corporation sold this SR. No per-corporation player cap (100% legal). Pre-float the starter buys up to 50%; post-float anyone.

**Selling.** One bundle per corporation per stock-round turn (may mix 10%s and part of the director certificate). Bank pays at market price, or **half market price rounded down when the company has no train** (6.4.1, player sales only — company sales stay full price per 7.11.1); shares → pool. Price: **1 down per 10% sold** (a 30% director bundle = 3 down) — only if floated, only before the LNER. `i` cells ignore the first share a non-president sells, `j` the first two; president sales never ignored. The president may sell the director certificate in 10/20/30% slices (recorded as selling 1/2/3 shares); a sale that leaves another player with strictly more shares hands that player the presidency even if the director keeps 30% (equal holdings do not change it), ties go to the tied player closest to the previous director's left (the 3×10% swap is numerically neutral in the tracker); otherwise dropping below 30% hands it to the largest holder ≥30%; if nobody holds ≥30% the corporation is in **receivership** (president vacant, director certificate in the pool). Selling a partial director certificate below 30% requires another holder ≥30% or enough ordinary certificates in the pool plus those held to keep 1–2 shares (a 4-share director with 1 pool share can sell 2; with an empty pool it cannot). Shares bought this SR cannot be sold this SR — **table** (the tracker does not track purchase ages). Sold-out-at-SR-end moves nothing (SOLD_OUT_INCREASE false).

``
Bob buys 2 ESR
Alice sells 3 ECR                 # price 3 down
Alice sells 1 ESR @55 flat        # off-market sale: explicit price, bank pays, price does NOT move
``
The `flat` keyword records non-market sales (obligation confiscations, option shares) without polluting the price.

## Certificates and holding limits

- Count: every 10% = 1 cert; the 30% director certificate = 1 cert.
- Limits 25/18/13/11/10/9/8 by player count; enforced on buys; over-limit positions only hinted.
- After the LNER forms, the limit is recomputed **once**: the largest total percentage held by any one player ÷ 10 (game.rb 1068).

## Operating order and OR commands

All floated corporations by share price, highest first; ties: the price-stack order — a company's marker goes to the bottom of the stack whenever its price moves for any reason or when it operates (even with no price move; a chartered company's marker is placed when it floats, not at par), then name — exactly the tracker's frozen OR queue (value desc, seniority, name). Receivership corporations operate too (the table's largest shareholder acts; dividends auto-withhold → `revenue <n> keep`, price 1 left).

- `next OR` starts each OR and re-freezes the queue; `<CO> done` marks a corporation finished.
- Train/warranty spending is plain cash: `WNR cash -280` (depot), `WNR give 140 to ECR` (second-hand — face price only for the current phase's letter, else half). No loans exist in 1862; `loan`/`interest` are rejected.

## Dividends (freight / local / express), warranties, Hudson

Revenue is whatever the table computed from the map (three train types — see Routes). The tracker takes one number.

- **Withhold:** `WNR revenue 150 keep` → treasury +150 (subsidy included), price 1 left (−2 cells).
- **Pay:** `WNR dividends 150` → each 10% share held by players **and corporate treasuries** gets floor(150/10) = £15; the pool and unsold chartered IPO get nothing; redeemed shares (and unchartered treasury shares) pay the company; the company debits only what it actually pays. Price by tier (below).
- **Subsidy** (local trains): £10 per route hex not shared with another of the company's *local* routes; always stays in the treasury — record as `WNR cash +30`.
- **Hudson (G Hudson Manoeuvre)** — legal when revenue ≥ £10, revenue < share price, and treasury (+subsidy) covers **delta = (price − revenue) rounded up to the next £10**: `WNR hudson 40` → treasury pays delta, shareholders receive revenue + delta in total, price moves as if the dividend were revenue + delta. Manual fallback: `WNR cash -<delta>` then `WNR dividends <revenue+delta>`.

Price movement per dividend — compares the **total paid out** against the share price (step/dividend.rb 42–74):

| Total vs price | Move |
|---|---|
| £0 / withheld | 1 left (−2 cells) |
| 0 < total < price | none |
| ≥ 1× | 1 right (+2) |
| ≥ 2× | 2 right (+4) |
| ≥ 3× | 3 right (+6) |
| ≥ 4× | 4 right (+8) |

**Warranties:** £50 each at purchase; A and D trains include 1 free; up to 2 more for A/D, 3 for B–H. Each absorbs one OR of rust protection and is consumed at every dividend. Recorded as cash moves (`WNR cash -50`); rust timing matters only to the table and the solver.

**Trainless corporations:** shares count at **half price** for share-sale proceeds (6.4.1), obligation fines, bankruptcy payouts and final scores. Toggle: `WNR trainless`.

## Refinancing

Voluntary any time (as the OR train-buy "convert" action), or forced in an emergency buy when treasury shares cannot cover (legal iff 10×original par ≥ shortfall). Mechanics (game.rb `start_merge` :refinance):

1. Every holder (players and the treasury) returns half their shares, rounded **down** to a multiple of 10% (5 shares → 2, 3 → 1, 4 → 2), to the pool uncompensated.
2. An odd remaining 10% becomes an option share (below).
3. A director holding <60% first swaps the director certificate for 3 plain shares from the market if available; if not, the certificate becomes an option certificate: sell for price×percent/20, or redeem — pay price×(60−percent)/20 — to complete the full 60% certificate (all option trading is at half price per share).
4. The president must end with ≥30% or the corporation goes into receivership.
5. The bank pays the company **10 × original par** — for unchartered corporations the original par snaps **down to the nearest `p` cell** (parred at 71 → £68 × 10 = £680).

Command: `ESR refinance` — performs the whole exchange automatically (pure share math), listing the new shareholders in sorted order.

## Mergers and acquisitions

One exchange algorithm, two timings (step/merge.rb, acquire.rb): a **merge** at the START of the active corporation's OR turn (the survivor still operates this OR only if neither constituent has operated; if the active company merges into a survivor that has not operated, the survivor continues the turn directly; if either has operated the turn ends at once and the survivor waits for the next OR); an **acquisition** at the END (the survivor never runs again this OR). Neither an acquisition nor a turn-ending merger applies a zero-withhold price drop. Eligibility — both floated, neither in receivership, before the LNER, connected on the map — is judged **at the table**.

New share price = **min(effA, effB) + max(effA, effB)/2**, snapped **down** to the nearest cell (effective = half if trainless); new par = highest `p` cell ≤ new price. Example: 182 and 100 → 100 + 91 = 191 → **191r**, par 100p.

Exchange, per holder of either corporation's shares (treasuries, including redeemed shares, combined into the company holder), in seating order from the director who initiated the merge (5.2.4):
1. Return half (floor to 10%s) to the pool, taking **nonsurvivor certificates first, largest first (director certificate first), then survivor certificates smallest first**.
2. Remaining nonsurvivor shares swap 1:1 into survivor shares (from the pool, then from holders with a surplus).
3. Unswappable shares are sold to the bank at the survivor price (option shares at half, **rounded up**).
4. Odd shares and the <60% director option are resolved **player by player in that order**, each holder finishing before the next, so an earlier decline puts a share in the pool for a later swap. The director certificate option represents 3 shares and sells for price×percent/20 total; odd 10% shares sell/redeem at half the price rounded **down**. The command may name these choices (`sell <holder...>` / `redeem <holder...>`, any position after the companies; a company's own option is named by the surviving company). A named holder must have an option and an affordable redeem (player cash, or both treasuries combined); otherwise the command is refused before any change. Unnamed holders keep the old follow-up option lines and the effects add a seat-order/`undo` hint.
5. Director ties go to the highest holding, first in favour of the initiating director, then clockwise from that player (5.2.5).
6. Sanity: 100% of the nonsurvivor ends in the market; the survivor totals 100%.

Assets: nonsurvivor cash → survivor treasury; the survivor becomes unchartered (unsold chartered IPO → pool); tokens, trains and the permit union move physically; over-limit tokens (7/8) are removed at the table; the nonsurvivor restarts (can be started again later).

``
merge ECR + ESR             # active company's director initiates; ESR survives
merge ECR + ESR by ALICE    # name the initiating director explicitly
merge ECR + ESR norun       # OR-end acquisition: survivor marked done, no withhold drop
merge WSTI + NE sell LINDA redeem RICHARD EMMA NE   # choose option outcomes in seat order
ESR refinance redeem ALICE                          # same choices on refinance
``

Without `by <player>`, the initiator is derived only when certain: the active OR company's director, the companies' one common director, or the current SR/Parliament player when that player directs one of the companies. Otherwise the command is refused and shows the syntax. Option keywords take one or more holder names and may be placed anywhere after the companies, alongside `norun` and `by`; a holder named like a keyword still works as the first name after it. Choosing a holder with no option, naming one twice, naming an unknown holder, or redeeming without enough cash is refused before mutation.

## Option shares

Refinancing and mergers leave odd 10% shares as options: sell to the bank at **half the current price**, or redeem — pay half the current price — to keep it as a normal share. The table resolves them; the tracker keeps the share in the holder's name:

- Sell: `Alice sells 1 ESR @55 flat` (price 110 → half; no price movement); the suggested lines add `total` when the option certificate represents 3 shares so the copied command pays the printed total.
- Redeem: `Alice cash -55`.
- Or name choices up front: `merge ... sell LINDA redeem RICHARD EMMA NE`, `ESR refinance redeem ALICE`. Options are settled in seat order; if a later holder needs a declined share from the pool, undo and name the choice in the command.

Director-certificate options (director originally held 30/40/50%): the option is a 3-share certificate worth 1.5× / 2× / 2.5× the new price in total; at price 74 that is £111 / £148 / £185 (redeem £111 / £74 / £37).

## Bankruptcy and closing

Triggers: share price lands on **0c** (after sales, dividends or emergency raises), or a receivership corporation with no trains cannot buy one. Effects (game.rb `enter_bankruptcy!` 1098): the bank pays every player holder **effective price × shares/10** (half if trainless; the director certificate = 3 shares); corporation cash → bank; tokens removed; the corporation restarts (available again) and skips the rest of the OR set. Players never go bankrupt in 1862 — obligation debt is forgiven when assets run out.

- `WNR bankrupt` — auto payout, wipe, mark done; the corporation can be parred again later.
- `close WNR` — unconditional delete (obligation rescinds after the fine is settled; re-par recreates it fresh).

## LNER and end of game

The first **H** train purchase sets the trigger; the LNER forms at the end of that OR set (game.rb `form_lner` 1065): certificate limit := largest player total percent ÷ 10; all chartered IPO shares move to the market pool; unstarted corporations leave the game; no more mergers or second-hand train buys; **selling no longer moves prices**. Then one last stock round and OR set (3 ORs).

- `lner` records formation: applies the share migration, cert limit and flags, announces "game ends after OR 3 of this set", and auto-finishes on the transition after the third OR (`end_game` always works). The OR set in which `lner` is entered never counts as the final one: a stock round and a full three-OR set follow; entered after `next SR`, that set ends the game after OR 2.3.

Game end (GAME_END_CHECK):
- Price reaches **1000e** → ends at the end of the **current OR** (existing e-cell flow: landing sets the flag; the next `next` command finishes).
- **Bank below £0** before the LNER → ends at the end of the current OR **set**. Tracker prints a bank-broken hint; `end_game` records it (bank check is disabled after the LNER — game.rb 1090).
- **LNER** → after the final OR set.

Final value: cash + shares at market price, **trainless corporations' shares at half**. `end_game` computes it.

## Optional rules (meta.rb)

- `eight_tokens`: 8 station markers instead of 7 — display note only.
- `short_length` / `long_length`: fewer/more trains per row (A: 7→6, B: 6→5 short; C: 4→5, D: 3→4 long) — scarcity and rust timing, table/map only.
- Solo variant (`GAME_VARIANTS`): out of scope.

## Command set summary

**New:** `<CO> par <price> [president] [bid <n>]` (chartered), `<CO> par <price> [president] unchartered`, `<CO> tokens <n>`, `<CO> trainless`, `<CO> hudson <revenue>`, `<CO> refinance [sell <holder...>] [redeem <holder...>]`, `merge <non> + <surv> [norun] [by <player>] [sell <holder...>] [redeem <holder...>]`, `<CO> bankrupt`, `lner`, `<player> sells <n> <CO> @<price> flat [total]`, `<CO> buys 1 <CO> from pool`.

**Reused:** `variant`, `player`, `remove`, `order`, `next SR/OR`, `pass`, `<CO> done`, `buys` (+`from`/`@price`; a company may redeem its own share from the pool), `sells`, `dividends`, `revenue <n> keep`, `value`, `cash ±n`, `give`, `end_game`, `undo`, `close`. A chartered `par ... bid` in Parliament does not move the priority deal; ordinary share purchases still do.

**Rejected for 1862:** `loan`, `repay`, `interest`, `short`, `next MA`, `acquire`, `convert`, `liquidate`, `halfdividends`, `split`, `closeprivates`.

## Decisions (defaults, may be changed)

1. `par` defaults to **chartered**; `unchartered` keyword selects the treasury model. Default: yes (Parliament starts carry the winner's name and a p-cell anyway).
2. Obligation fines: **hint only**, settled manually. Default: hint (auto-cascades are too much machinery for a bookkeeper).
3. One sell bundle per corporation **per SR** (engine today) instead of per stock-round turn. Default: keep the stricter per-SR rule.
4. Option shares modeled as normal shares + `flat` (or `flat total`) sales; redemption via `cash ±`. Default: yes.
5. Hudson gets its own command. Default: yes (the most-used special dividend; manual fallback documented).
6. `bankrupt` auto-pays holders. Default: yes.
7. LNER auto-finishes after the third OR of the final set. Default: yes (`end_game` always available).
8. Merge/acquire distinction via the `norun` keyword (18USA `acquire` syntax untouched). Default: keyword.
9. `trainless` is a manual toggle. Default: yes.
10. Parliament rounds are not tracker rounds. Default: yes.
11. `&`-tickers (E&H, I&B, …) accepted as aliases of palette tickers. Default: yes.
12. Subsidy recorded as `cash +n`. Default: yes.
13. Bank-broken end: hint + manual `end_game`. Default: yes.
14. Optional rules not modeled (8-tokens display note only). Default: yes.
15. Bought-this-SR sell restriction not enforced. Default: yes (table enforces).
16. Per-share dividends floor at revenue/10. Default: yes (matches the Go engine's integer division).
