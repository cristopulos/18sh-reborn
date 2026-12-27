# 1860 — Railways on the Isle of Wight (tracker rules plan)

Status: built

Source: the rulebook, third edition (Mike Hutton, Prune Enterprises, 2021/2022).
It was compared line by line with the second edition and with the 18xx.games
implementation (`lib/engine/game/g_1860`). The third edition says of itself:
"This third edition of the game should functionally be no different from the
second edition. These rules do now include some additional rule clarifications".
Where the two editions differ the third one counts; where 18xx.games differs
from the rulebook the rulebook counts. Every difference found is listed below.

The tracker keeps the money, shares, prices, private companies and trains. Track,
bases, terrain and routes stay on the board: the table types the revenue. The map
page keeps a copy of the board and works out the best routes; see "Map page".

**A** = automatic, **C** = by command, **T** = left to the table.

## Setup and the opening auction

| Rule | Section | How |
|---|---|---|
| 2–4 players with £1000 / £670 / £500 | Starting Money | C `player Alice 500` |
| Bank £10,000 without the company credits | The End of the Game | A |
| Certificate limit 32 / 21 / 16 | Certificate Limit | A |
| Six lots: Ryde, Cowes, Yarmouth, Brading and the director's certificates of C&N and IOW | Private Companies and the Initial Auction | C `buy RYDE Alice 155`, `C&N par 74 Bob bid 15` |
| The winner pays the bid (at least £5) and the value | same | A: `155` is £130 + £25 |
| Nobody bids: the first to pass takes a lot at its value, or gives all the money they have for the cheapest one (a director's certificate at par 74) | same | C, checked |
| The bidding itself and who bids first | same | T; the player left of the last winner is shown |
| Most money gets the priority deal; tie: lowest total face value among players with a private company | same | A |

## Companies

| Layer | Company | Par | Bases | Home |
|---|---|---|---|---|
| 1 | C&N Cowes & Newport | 74–100 | 4 | Cowes |
| 1 | IOW Isle of Wight (Eastern Section) | 74–100 | 4 | Ryde Esplanade |
| 2 | IWNJ Isle of Wight, Newport Junction | 62–82 | 3 | Merstone |
| 2 | FYN Freshwater, Yarmouth & Newport | 62–82 | 3 | Yarmouth |
| 3 | NGStL Newport, Godshill & St. Lawrence | 58–68 | 2 | Godshill |
| 3 | BHI&R Brading Harbour Improvement & Railway | 58–68 | 2 | Bembridge |
| 4 | S&C Shanklin & Chale | 54–62 | 2 | Chale |
| 4 | VY&SC Ventnor, Yarmouth & South Coast | 54–62 | 2 | Shorwell |

Ten shares each, the director's certificate is two. The par prices are the
printed ones 54 58 62 68 74 82 90 100. The colours are those of 18xx.games.

## Market

One row of 55 cells. The chart is printed in two tiers, and neighbouring cells
are on different tiers: a share sold is one cell left, a dividend space two.

`0c 7i 14i 20i 26i 31i 36i 40r 44r 47r 50r 52r 54p 56r 58p 60r 62p 65r 68p 71r
74p 78r 82p 86r 90p 95r 100p 105 110 116 122 128 134 142 150 158i 166i 174i 182i
191i 200i 210i … 330i 340e`

`p` par, `r` par after a bankruptcy only, `i` the first share sold does not count,
`c` bankrupt, `e` end of the game.

## Stock rounds

| Rule | Section | How |
|---|---|---|
| Sell any number, then buy one certificate or a private company | Buying and Selling Shares | C, one certificate per command |
| Offering at par, pool at the market price | same | A; `from IPO` / `from POOL` when both have shares and the prices do not tell |
| No buying of a company sold in the same round | same | A |
| Up to 100% of a company | same | A |
| A company without a train: half price for each share, rounded down | same | A |
| All shares of a company in a turn are one sale | Share Price Movement | A: a second sale of it in the turn is refused |
| One cell down for each share, after the first operating turn, until the first 8+4 | same | A |
| Below 40 and above 150 the first share does not count | same | A |
| Most shares = director; tie after a sale: next clockwise | Buying and Selling Shares | A |
| Half the director's certificate only for a single share in the pool | same | A |
| At the certificate limit no purchase, not even for a directorship | Certificate Limit | A |
| Over the limit: sell first | same | reminder |
| Layers of companies | Buying and Selling Shares | A |
| Float at 50% in players' hands: 10 × par in credits | Flotation and Capitalisation | A |
| Home base and first track of a new company | same | T, reminder |
| Priority deal left of the last player who bought or sold | Stock Rounds | A |

### Private companies

| Private | Value | Revenue | Share |
|---|---|---|---|
| Brading Harbour | £30 | £5 | BHI&R |
| Yarmouth | £50 | £10 | FYN |
| Cowes Marina | £90 | £20 | C&N |
| Ryde Pier | £130 | £30 | IOW |
| Fishbourne Ferry | £200 | £25 | — |

Revenue at the start of each operating round (A). `Alice exchange RYDE` takes the
reserved share; it is no action (C). `Alice sells RYDE` gives the value less £30
from the second stock round on, and anyone can buy it back at its value (C).
Fishbourne is for sale from the first 6+3 and closes the others (A).

## Operating rounds

| Rule | Section | How |
|---|---|---|
| Highest price first, then the longest on the cell | Operating Public Companies | A |
| Track, bases (40, then 100), terrain (60) | Track Tiles, Building Bases | T; pay with `C&N cash -60` |
| Pay out or keep all of it; only players are paid | Dividends and the Share Price | C `C&N revenue 120 dividend` / `keep` |
| 10 credits for each halt, always to the company | Running Trains | C `… subsidy 20` |
| No dividend: one space left. A dividend of 1, 2, 3, 4 × the price: 1–4 spaces right | Dividends and the Share Price | A |
| A dividend that does not move the price puts the token under the others | same | A |
| Trains last in the turn; from the bank in order | Buying Trains | C `C&N train 2+1` |
| From another company for a multiple of 10; not its only train if the buyer has one | same | C `C&N train 3+2 250 from IOW` |
| Phases, rust, train limit | Phases | A |
| A company may finish its turn over the limit; excess trains go back to the bank at the start of that company's next operating turn and are sold at face value | Buying Trains | C `C&N discard 2+1` at the start of that next turn |

| Train | No | Price | Phase | ORs | Limit | Rusts | |
|---|---|---|---|---|---|---|---|
| 2+1 | 5 | 250 | 2 | 1 | 4 | | |
| 3+2 | 4 | 300 | 3 | 2 | 4 | | green |
| 4+2 | 3 | 350 | 4 | 2 | 3 | 2+1 | |
| 5+3 | 2 | 400 | 5 | 3 | 3 | | russet |
| 6+3 | 2 | 500 | 6 | 3 | 2 | 3+2 | Fishbourne |
| 7+4 | 1 | 600 | 7 | 3 | 2 | 4+2 | |
| 8+4 | 1 | 700 | 8 | 3 | 2 | 5+3 | no certificate limit, sales do not lower prices |
| 9+5 | ∞ | 800 | 9 | 3 | 2 | | Southern Railway |

The number of operating rounds changes after the next stock round. The tracker
shows it (`operating round 1 of 2`); the table types `next OR` and `next SR`.

### Insolvency, receivership, bankruptcy

- A company without a train at the end of its turn must buy one if it can pay for
  it (A: `done` is refused). Otherwise it is insolvent (A), unless it has no route
  (C `NGSTL done noroute`; the tracker cannot see the map).
- An insolvent company that has the money for a train at the start of its turn
  buys one and does not run (A). Otherwise it leases the smallest train of the bank: 40 + 20 for each
  station, at most 140 with a 5+3 and 220 with a 9+5. It keeps the money (A).
  No bases and no paid track (T).
- Receivership: the director's certificate is in the pool and not for sale. The
  first player with a second share takes it for those two (A). It keeps its
  revenue, buys no second train and leases at once without one (A).
- Bankruptcy at £0: all shares go back to the offering without compensation, money
  and trains wait, the priority deal goes to the player with the fewest shares, and
  a stock round ends at once (A). The company starts again at 40 up to its highest
  par, gets 10 × the new par, and counts as having operated (A).

## The end

| Rule | Section | How |
|---|---|---|
| First 9+5: the Southern Railway. From the next stock round no track, no bases, no halts | Formation of the Southern Railway | A (subsidy refused), track T |
| At the end of every round: if every operating company with a director has a train, the railways are nationalised | Nationalisation | A |
| Then operating rounds only, no end of the bank, everything is paid out, trains only from the bank | same | A |
| After each round the two companies with the lowest dividends close, with all others that paid as little | same | A |
| The last one or two run once more | same | A |
| £340 or an empty bank: the game ends after this operating round; the bank empty in a stock round: after the next operating round | The End of the Game | A |
| Money + shares (half without a train) + private companies | same | A |

## Options

`option <name> on` before the first lot is sold: `fullvalue` (companies that have
not operated sell at the full price), `anyorder` (no layers), `two7` (two 7+4),
`notrainlimit`, `originallease` (half of the normal revenue, rounded up to 10),
`simplelease` (always the most a leased train can earn). Destinations are entered
with `C&N cash +50`. The first map, the small stations of the original game and
the re-use of hexes concern the board only.

## Map page

The game is the only source of trains, leases, the newest train and the stage of
the game; the map copies them after every command (`syncTable` in
`internal/infrastructure/websocket/board.go`), also after an undo. The map never
changes the game.

| Map | From the game |
|---|---|
| Trains of a company | `Company.Trains`, also those over the limit |
| Newest train: tile colours, Ryde Pier 0/20/40 | the last type sold by the bank |
| Leased train | the bank's smallest, for a floated company without a train that is insolvent or in receivership and cannot pay for it; not with `originallease` and `simplelease` |
| `southern`: halts do not count | the stock round after the first 9+5 has begun |
| `british`: only the first number counts | the railways are nationalised |
| No more track | as `southern`, and it stays so under `british`. When nationalisation comes first, track stays open: "these actions may be taken up until the end of the game" |
| Turns that wait for a tile | the operating companies, without those in receivership ("The company lays no track") |
| Stations of a bankrupt company | on the board but turned over: they "do not prevent other companies from running trains through the cities" |
| Stations of a closed company | unchanged; no rule removes them |

## Second and third edition

| Subject | Second edition | Third edition |
|---|---|---|
| Exchange | "takes the top certificate from the appropriate pile" | "takes the reserved certificate from the appropriate pile" — so the reserved share is never left over |
| Exchange and passing | — | "if a player performs an exchange on his/her turn but does not sell or buy shares, he/she has passed" |
| Fishbourne | "until the purchase of the first '6+2' train" (there is no 6+2; the train table says 6+3) | "6+3"; "it may be bought on a player's turn in a Stock Round in lieu of buying a company share" |
| Selling before the float | — | "Shares may be sold even if the company has not floated yet." |
| Several shares | — | "the seller receives money for all the shares sold before the share price is adjusted" |
| Ownership | — | "a player may buy up to 100% of a company's shares" |
| Half price | "shares in that company are sold at HALF" | "each share in that company is sold at HALF" — rounded down for each share |
| Float | "50% or more of their shares have been bought from the IPO" | "… and are currently held by players" |
| Layers | "in the first SR after one the companies in the previous layer has operated, or if all the shares … have been sold" | "Alternatively, this happens immediately if all the shares … have been bought from the IPO, or exchanged" |
| End of the certificate limit | "From the sale of the '8' train" | "From the sale of the '8+4' train" |
| Bank | "The bank runs out of money." | "The bank (£10,000) runs out of money. Note that this does not include company credits."; IOUs "count towards a player's final score" |
| First track | placed at the float | the same, and "If no legal tile is available, the director just places the company's home base token" |
| Joint runs | "at a station, be it a large station, small station, or halt" | "at a large station or small station" (board) |
| Leased train | — | "is not bought by the company, does not affect the current phase of the game" |
| Receivership | — | "The company does not buy any trains if it already owns one." |
| Southern Railway | — | "it is quite possible for Nationalisation to occur before the next stock round arrives. If this happens then the above restrictions … do not apply." |
| Nationalisation | — | "The highest revenue found in each case must be used."; bankrupt companies "are removed from the game"; "the two companies **still in the game**, which paid the lowest dividends" |
| Bankruptcy | — | "If the bankrupt company is insolvent, then it remains so"; after the float "treat the company as though it has already operated"; the tie for the priority deal goes to "the closest **tying** player" |

## 18xx.games and the rulebook

| Subject | 18xx.games | Rulebook, and the tracker |
|---|---|---|
| Edition | its page says that it "implements the 2nd edition rule set" | third edition |
| Nationalisation | counts every company that has a director, also one that has not floated | "Once all the **operating companies** under players' direction have at least one train" — a company that has not floated does not operate and cannot buy a train |
| Bank | broken below £0 | "runs out of money": at £0 |
| Buying a train | an insolvent company must buy only if it has more than the price | "must buy a train from the bank as soon as it is able to": at exactly the price too |
| A sale at £340 | the first share counts | "Shares worth less than 40, or more than 150": the first share does not count |
| Only companies in receivership after the first 9+5 | nationalised at the end of the round | nothing happens until a company with a director has a train |
| Names | "Yarmouth Harbour Company", "Ryde Pier & Shipping Company", "Cowes Marina and Harbour", "VYSC" | "Yarmouth Port & Shipping Company", "Ryde Pier & Ferry Company", "Cowes Marina & Ferry Company", "VY&SC" |
| Value and revenue of the private companies | 30/5, 50/10, 90/20, 130/30, 200/25 | only on the certificates; taken from 18xx.games |

The rulebook contradicts itself once: under Nationalisation it speaks of "all
companies which have a company director". A company that has not floated has
bought its director's certificate too, so 18xx.games waits for it.

## Decisions

- Any company still to go may act, as in the other games; the order is shown.
- A train bought before the revenue was entered records "does not run" first,
  because trains are the last action of a turn.
- A leased train earns nothing or at least £80: "Each train must run a route
  between at least two stations".
- In receivership a company buys the smallest train the bank has.
- If bankruptcy ends a stock round, the next one gets a new number.
- If the bank empties and the railways are nationalised in the same stock round,
  the game goes on: "The bank is now considered to be infinite in size".
- `split`, `float`, `give`, `close` and `closeprivates` are refused: nothing in
  the rulebook does that. `cash`, `value` and `income` stay for corrections.
