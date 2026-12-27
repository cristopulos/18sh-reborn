# 18sh-reborn

A companion tracker for physical 18xx board games. The board game is played at
the table; one person enters what happens in a terminal app. The same program
serves a read-only web dashboard for a shared screen or a phone, and for
several variants a board map that can be edited from a phone.

| Screen | How to open it | What it is for |
|--------|----------------|----------------|
| Terminal app (TUI) | `./start.sh` | The only place the game is entered. It also runs the WebSocket server and serves the web pages. |
| Web dashboard | `http://localhost:8080/?game=<name>` | Read-only view of players, companies, stock market and history. |
| Map page | `http://localhost:8080/map?game=<name>` | Board tracking for 1889 Shikkoku, 18USA, 1830, 1846, 1849, 1860 and 1862. Editable, and kept apart from the game. |

## Quick start

Requirements:

- Go 1.24 or newer (see [backend-go/go.mod](backend-go/go.mod)).
- Node.js and npm to build the web pages. The repository pins no Node version.

```bash
./start.sh           # pick a saved game or create a new one
./start.sh MyGame    # open MyGame directly
```

`start.sh` builds both Go binaries, installs and builds the web pages when they
are missing or out of date, stops anything already listening on port 8080, and
runs the TUI from `backend-go/`. It needs an interactive terminal.

To build by hand instead:

```bash
cd backend-go && make build
cd ../frontend && npm install && npm run build
cd ../backend-go && ./bin/tui
```

Then open http://localhost:8080 on the computer. Phones on the same Wi-Fi can
open the dashboard and the map; see [Joining by phone](#joining-by-phone).

## Playing a game

A short 1830 game in the TUI. Type one line at a time; comments after `#` are
not typed.

```
variant 1830
player Alice 600
player Bob 600
player Carol 600
PRR par 100 10 ALICE           # Alice buys the two-share president certificate
Bob buys 2 PRR @100 from PRR
Carol buys 2 PRR @100 from PRR # PRR floats (60% held); 4 unsold shares stay in the initial offering
next OR
PRR revenue 200 dividend       # $20 per share; the price moves $100 → $112
PRR done
next SR
Alice buys 2 PRR from PRR      # from the initial offering, still at the $100 par
PRR value 90                   # correct the price to the $90 market cell
next OR
PRR revenue 200 keep           # withheld; the price moves $90 → $82
PRR done
```

A short 18USA game. Companies have 2, 5 or 10 shares, and an M&A round can merge
them:

```
variant 18USA
player Alice 600
player Bob 600
player Carol 600
PRR par 100 5 ALICE
B&O par 100 5 BOB
Alice buys 2 PRR @100 from PRR # PRR floats (20% held), pays $50 for its station tokens
Bob buys 2 B&O @100 from B&O   # B&O floats, pays $50 for its station tokens
next OR
PRR revenue 150 dividend       # price $100 → $115
B&O revenue 100 keep           # price $100 → $95
PRR loan 1                     # +$100; the price moves two columns left
PRR done                       # settles the $5 interest on the loan
B&O done
next SR
next MA                        # M&A round
merge PRR + B&O                # PRR is absorbed into B&O as a 10-share company, price $100
next OR
```

Each accepted command prints a short result in the terminal, and the result is
added to the history on the dashboard.

## The terminal screen

The line above the input shows the round, whose turn it is (a player, or in an
operating round the company and its president) and what the bank has left. The
18USA bank is unlimited; `not set` means that the variant has no bank until you
type `banksize`.

The company list is in operating order during an operating round and in
alphabetical order otherwise, so it does not jump when a price changes. In 18Mex,
which has no operating order, it is always alphabetical. The lists grow with the
terminal. When rows do not fit, the lower border says how many are hidden; PgUp
and PgDn scroll.

## Commands

Commands are typed in the TUI. The grammar is `<entity> <action> <params>` for
anything a player or a company does; the rest are global commands.

- Amounts are whole numbers between -1000000000 and 1000000000; larger
  numbers are refused before the command runs.
- `@price` is optional; without it the company's current share price is used, or
  par for an 1830 or 1889 company's unsold shares. `@0` is a price of zero: the
  shares change hands and no money moves. Use it for shares that come with a
  private company (see Privates). 1860 and 1862 have fixed prices and refuse it.
- A share count with no number means 1.
- Player names are upper-cased.
- Common variants of a command work too, as long as they can mean only one
  thing: `ALICE buy 2 PRR`, `ALICE buys 2 PRR from the IPO`, `ALICE sell 2 PRR`,
  `ALICE buys 2 PRR for $67 each`, `BOB pays ALICE 50`, `PRR withholds 200`,
  `next stock round`, and `pass` or `done` for whoever's turn it is.
- A number before the company is the share count and a number after it is the
  price: `ALICE buys PRR 2` buys one share at price 2, `ALICE sells PRR 67`
  sells one at 67, and `ALICE buys PRR 2 shares` says two shares. Two numbers
  after the name (`ALICE sells PRR 2 @67`) are refused with
  `ALICE sells 2 PRR @67`. A line that could still mean two things, such as
  `ALICE sells 2 PRR for 134` (each, or for both?), is refused with the ways to
  say each. Other refusals name the mistake and show a correct command with
  your own players and companies.
- Company tokens match an existing company by exact name or a unique prefix,
  ignoring punctuation: `bo` and `b&o` both mean B&O.
- The variant and the player list lock once the game has started.
- Press F1 (or type `help`) for the same list inside the terminal.

### Players, companies and cash

| Command | What it does | Example |
|---------|--------------|---------|
| `player NAME CASH` (`p`) | Add a player with starting cash | `player Alice 600` |
| `remove NAME` | Remove a player | `remove Alice` |
| `NAME par PRICE [SIZE] [PRES] [by STARTER]` | Open a company at par and issue its shares (market variants) | `PRR par 100 10 ALICE` |
| `NAME float CASH [SIZE]` (`f`) | Create an 18Mex tracker company; in 1830, 1846, 1889 and 18USA only `float 0 [SIZE]`, before any share is sold | `PRR float 500` |
| `NAME value PRICE` (`val`, `v`) | Set or correct the share price; on a market variant it snaps down to a printed cell and the token moves there (1830, 1849, 1889: a token already showing that price stays, otherwise it goes to the nearest cell with it, counted in rows plus columns; the higher one if equal) | `PRR value 90` |
| `NAME split NEWSIZE` | Raise the share size (not in 18USA) | `PRR split 20` |
| `NAME done` (`end`) | Finish the company's actions in this operating round; a company's turn ends with `done`, and skipping it leaves that company as the operating one for the rules on sales and private purchases. In 1830, 1846, 1849, 1860, 1862 and 1889 a company that recorded no revenue this turn withholds $0, and its price moves left | `PRR done` |
| `close NAME` | Close a company (1846: returns its treasury to the bank and removes its privates), or a private by its token (`close BO` is the private, `close B&O` the railroad). Before a 1846 game it also records a corporation that takes no part, see [1846 rules](#1846-rules) | `close B&O` |
| `NAME cash ±AMOUNT` (`c`) | Adjust a player's or company's cash | `Alice cash +100` |
| `FROM give AMOUNT to TO` | Move cash between players and companies | `PRR give 100 to Alice` |

`par` is for the seven market variants (all but 18Mex). `SIZE` is the company's
share size: 10 in 1830, 1846, 1889, 1849, 1860 and 1862; 2, 5 or 10 in 18USA. `PRES`
names the president. In 1830 and 1889 that player buys the two-share president
certificate as part of par (1889 requires 2 × par in cash); in 18USA the player
is seated and the company floats once the president holds two shares; in 1846
the seat stays open until the first purchase, the two-share president
certificate; in 1849 the president buys
the 20% certificate for 2 × par, and in 1860 too; in 1862 the director certificate is 30% (3 ×
par), plus any bid. Par must be a printed par value: 1830 $67–$100, 1846
$40–$150, 1889 $65–$100. 18USA accepts $50–$200 and snaps down to the printed
cell. 1849 accepts L.68 and L.100 (L.144 from 6H, L.216 from 10H). 1862
chartered par is one of the `p` cells £54–£100 and unchartered par one of the
`r` or `p` cells £54–£200. `by STARTER` records who opened the auction.

`split` raises the share size and issues the difference; it does not
re-denominate existing certificates, and 18USA, 1860 and 1862 do not allow it. To
resize the unsold stock of a company in 1830, 1846, 1889 or 18USA, use
`NAME float 0 SIZE` before any share has been sold. 1849 and 1862 companies
start with `par` at 10 shares.

### Shares

| Command | What it does | Example |
|---------|--------------|---------|
| `BUYER buys [n] CO [@price] [from CORP\|BANK]` (`b`) | Buy shares; the buyer may be a player or a company | `Alice buys 2 PRR @100 from PRR` |
| `SELLER sells [n] CO [@price]` (`s`) | Sell shares to the bank pool (`total` is 1862-only, with `flat`) | `Bob sells 1 PRR @120` |
| `PLAYER short n CO [@price]` | Short shares (18USA and 18Mex) | `Charlie short 1 PRR @100` |
| `PLAYER transfer n CO to PLAYER2` | Friendly sale at market value (18USA M&A round) | `Alice transfer 2 PRR to Bob` |

- `from <CO>` takes the company's own unsold stock; `from IPO`, `from treasury`
  and `from the company` say the same. `from POOL` and `from the market` are the
  bank pool. Before the company floats
  that is the only way to buy its unsold shares; shares already in the bank pool
  can still be bought at the market price, and the money goes to the bank. In 1862 chartered IPO shares cost par
  and the money goes to the bank; an unchartered company's treasury shares cost
  the market price and pay the company. In 1862 a company's redeemed shares
  (on its charter) cost the market price and pay the company too; `@price`
  picks between chartered IPO (par) and redeemed (market), the IPO is taken
  first when no price is given, and one command never mixes the two channels.
  For an unchartered company treasury and redeemed shares are the same thing to
  a buyer (treasury first). In 1849 treasury shares cost the market
  price and pay the company.
- `from BANK` (or no `from`) takes shares from the bank pool at the market
  price. In 1862 an unprefixed `buys` takes the company's IPO/treasury or
  redeemed shares first, then the pool.
- `total` is only accepted in 1862 with `flat`; a sale with `total` in any
  other variant is refused.
- Sold shares always go to the bank pool. Unsold shares stay with the company
  after it floats, so buy them with `from <CO>`. In 1830 and 1889 they are the
  initial offering: they cost par, and after the float the bank gets the money.
- In 1830, 1846 and 1889 the first purchase of a company is its two-share
  president certificate; `CO par PRICE PLAYER` buys it in 1830 and 1889. In
  those two games only a free share (`@0`) may come earlier; it cannot be sold
  until the company has a president.
- In 1830 and 1889 only players buy and sell shares; a company as buyer or
  seller is refused.
- In an operating round a president may not sell so many shares that somebody
  else becomes president: in 1889 of any company, in 1830 of the company that is
  operating.
- In 1830, 1846 and 1889 a president may sell below the two-share president
  certificate only if another player holds two shares and can take over.
- In 1846 a corporation may issue its own shares for the value one column left
  of its price, or redeem shares from the pool for one column right (at $550,
  $600); neither moves the price. The pool holds at most 50% of a company and a
  player may not rebuy a company sold in the same stock round.
- In the tracker variant (18Mex) an unprefixed `buys` takes the company's own
  stock first, then the pool.
- `short` needs a 5- or 10-share company. In 18USA it cannot be one formed in
  the same stock round; in 18Mex it must have operated. Total open shorts cannot
  exceed the share size. 1830, 1846, 1889, 1849, 1860 and 1862 have no short selling.
- `transfer` and `convert` need the 18USA M&A round (`next MA`); 1862 has its
  own `merge` in operating rounds.

### Revenue and income

| Command | What it does | Example |
|---------|--------------|---------|
| `CO revenue AMT DECISION` (`rev`) | Run revenue: `keep`, `dividend` (`div`) or `half` | `PRR revenue 200 dividend` |
| `CO dividends TOTAL` (`div`, `d`) | Pay TOTAL as full dividends | `PRR dividends 200` |
| `CO halfdividends TOTAL` (`half`) | Pay TOTAL as half dividends | `PRR halfdividends 200` |
| `ENTITY income AMOUNT` (`i`) | Set income paid at the start of every operating round | `PRR income 20` |

- Revenue decisions move the share price by the variant's rules. The tracker
  variant (18Mex) has no market and never moves. 1849, 1860 and 1862 have no half
  dividend.
- `dividends` and `halfdividends` pay out of the company's treasury, so TOTAL
  cannot be more than the company's cash (in 1860 `dividends N` is the same as
  `revenue N dividend`, and the bank pays). Like `revenue`, they count as the
  company's revenue decision for this turn.
- A company takes one revenue decision in each operating round. A second one is
  refused; type `undo` to correct the first. `done` without a decision withholds
  in 1830, 1846, 1889, 1849, 1860 and 1862, and counts as one.
- `rounding` (see Settings) decides who gets the odd dollar of a half dividend
  in 1830, 1889 and 18Mex. 1846 and 18USA use their own half-dividend rules.
  In 18USA a 2-share company's half dividend pays the president the exact
  distributed half (1817 6.6: $190 half = $95 treasury + $95 owner).
- In 1830 and 1889, bank pool shares pay their dividend to the company's
  treasury. Shares in the initial offering earn nothing; the bank keeps that
  part. In 1846 treasury shares also receive the per-share dividend (including
  on a half payout, on top of the retained amount).

### Privates

| Command | What it does | Example |
|---------|--------------|---------|
| `buy [private] [NAME] [PLAYER] [PRICE] [by STARTER]` or `PLAYER buy[s] [private] [NAME] [PRICE] [by STARTER]` | Record a player's private purchase (price defaults to face value) | `ALICE buy P14 5 by BOB` |
| `CO buy[s] [private] PRIVATE PRICE` | A company buys a player's private (1830/1889: half to twice face; 1846: $1 to list price; 1849: 1–2× value) | `PRR buy SVN 40` |
| `PLAYER buy[s] [private] PRIVATE PRICE` | In 1830, buy a private from another player at the agreed price | `BOB buy M&H 150` |
| `closeprivates` (`closeprivs`) | Close every closable private; its income leaves the owner once | `closeprivates` |

A private can be typed by its token in any case, with or without `&` (`D&H`,
`dh`), by its printed name (`Delaware & Hudson`, `Delaware and Hudson`) or by the
start of either (`moh`, `Delaware`). When several fit, the refusal lists them.

`PLAYER buys PRIVATE [PRICE]` and `PLAYER sells PRIVATE to CO for PRICE` work as
well, and in every form the optional word `private` right after `buy`/`buys`/
`sell`/`sells` always means the private (`ALICE buys private B&O 220`), while
`buy` and `buys` mean the same everywhere. A name shared with a railroad (1830
B&O, 1889 TR, or a railroad started under a private's name) means shares when a
count comes before it (`ALICE buys 1 B&O`), the private with `private`, and is
otherwise refused with both lines.

Private companies exist in 1830, 1846, 1889 Shikkoku, 18USA (P1–P30) and 1849
(SCE, SIGI, CNM, SMS, RSA); 1860 has five with their own rules, see
[1860 rules](#1860-rules); 1862 has none. The private auction (1830) and the
private draft (1846) are played at the table: record the result with `buy`.
With no player named, the buyer is the player whose turn it is. A typed price
records the auction result in every variant with privates (minimum $1 in 1849,
$0 in 1830, 1846, 1889 and 18USA, where 1846 also lowers prices); without a
price the printed face value is taken from the buyer. The private's revenue is
added to the buyer's income, paid at the start of each operating round. With
`by STARTER` the turn and the priority deal pass to the left of the player who
started the auction; without it the buyer counts as the starter. In 1846 the
draft leaves the turn and the priority deal with the first player whatever you
type, so name the player in every `buy`.

- `CO buy[s] [private] PRIVATE PRICE` transfers a player's private to a floated company with
  enough cash: the price moves to the seller, the private's revenue moves from
  the seller's income to the company's (never below 0), and the seller loses
  the certificate and its face value from the score. 1830 and 1889 allow half
  to twice the face value (odd face rounded up); 1830's BO private cannot be
  sold; 1846 allows $1 to the list price (MS 60, Big 4 40, Mail Contract 80,
  otherwise face value); 1849 is covered below. The tracker does not know phases: the
  table plays 1846 purchases in phases I–II, and 1830 and 1889 purchases in
  phases 3–4.
- Only 1830 lets players sell privates to each other, for any price: in a stock
  round other than the first, and in an operating round when the president of the
  operating company sells one (to pay for a train). The buyer types it, the money
  goes to the seller, and it does not use up a turn. In the other games only
  companies buy privates from players.
- In 1846 a Mail Contract owned by a corporation stays open on `closeprivates`.
- Closing a private immediately takes its revenue off its owner's income once;
  income entered later is paid exactly as typed. `close BO` and `close MH`
  close that private alone, while `close B&O` still closes the railroad;
  `closeprivates` closes every closable private.
- 1889's UTF stays open when privates close (phase 5) only if a player owns it:
  its revenue becomes ¥50, the owner's income rises by 20 once, and it may no
  longer be sold to a corporation. A corporate-owned or unowned UTF closes.

- Two 1830 privates bring shares. Type them with `@0`; no money moves and it does
  not use up a turn:
  - Camden & Amboy, a 10% share of the PRR: `PRR par 67 Bob` if Bob starts the
    PRR, then `Alice buys 1 PRR @0 from PRR`. If the PRR has no president yet,
    type `PRR par 67` without a name first; whoever starts the PRR later sets the
    real par price with `PRR par 82 Bob`.
  - Baltimore & Ohio, the president certificate of the B&O: `B&O par 100`
    without a name, then `Alice buys 2 B&O @0 from B&O`.

  The shares that the Mohawk & Hudson (NYC) and 1889's Dougo Railway (IR) are
  exchanged for work like the first example.

1849 privates, company purchases and token sales are covered below.

### 18USA loans and liquidation

| Command | What it does | Example |
|---------|--------------|---------|
| `CO loan n` (`ln`) | Take n loans of $100 from the loan pool | `PRR loan 2` |
| `CO repay n` (`rep`) | Repay n loans | `PRR repay 1` |
| `CO interest` (`int`) | Pay the interest due this operating round | `PRR interest` |
| `CO red` / `CO unred` | Mark or clear a pending liquidation | `PRR red` |
| `CO liquidate BID [BUYER]` (`liq`) | Record a liquidation; the company must be RED or on the 0l cell | `B&O liquidate 40 GN` |
| `CO acquire BUYER BID [friendly] [repay N]` (`acq`) | Record an acquisition, optionally repaying N acquired loans at once | `PRR acquire GN 120 repay 2` |

- Loans are $100 from a shared pool of 70. A company can hold one loan per
  share. The interest rate is frozen at the
  start of each operating round. Taking a loan moves the price two columns
  left; repaying moves it two columns right.
- `interest` pays the amount due at the frozen rate and takes loans
  automatically while the treasury is short. If the company still cannot pay,
  it is forced into liquidation. `done` also settles interest still due.
- A loan can be repaid only after the interest is paid, and not in an operating
  round in which the company borrowed.
- The price token's area decides the sale: gray cells are acquired with
  `acquire`, white cells need `friendly`, red cells are liquidated with
  `liquidate`. `red` puts the token straight in the liquidation space (price
  $0) and marks the company pending liquidation; record the settlement with
  `liquidate`. `unred` only clears a stray marker while the token is off 0l.
- On an acquisition the target's loans move to the buyer. `repay N` pays off
  N of the acquired loans after the bid (the buyer needs the cash; at most the
  acquired loans, and automatic repayment of excess loans counts once). Only
  the loans still unpaid move the buyer's token two columns left each, up to
  the leftmost acquisition space; with none unpaid the token does not move or
  lose its place among equal prices. The plain command and a later `repay`
  work as before.
- Cash Crisis (§15): the tracker sells the player's most expensive sellable
  share first to cover the payment. A player who wants to sell a different
  share records that sale (`PLAYER sells ...`) before the command that causes
  the payment.
- A sale in one M&A round blocks a purchase in that same M&A round only, not
  in the next M&A round of the same set.
- A new company pays for its station tokens when it floats: $50 with 5 shares,
  $150 with 10. A 10-share company that cannot pay owes the money, pays as soon
  as its treasury allows, and goes into liquidation if it still owes when the
  stock round ends.

### 18USA M&A round

| Command | What it does | Example |
|---------|--------------|---------|
| `CO convert [loans N]` | Convert a 2-share company to 5 shares, or a 5-share company to 10 | `PRR convert loans 1` |
| `merge A + B [by PLAYER]` | Merge A into B; both must be the same size (2+2 or 5+5); `by` names the initiating president | `merge PRR + B&O by Alice` |
| `PLAYER transfer n CO to PLAYER2` | Friendly sale at market value | `Alice transfer 2 PRR to Bob` |

`convert`, `merge` and `transfer` require the M&A round (`next MA`), and a
company can convert or merge only once per M&A round. A conversion changes the
share size first, then may take `loans N` under the new size limit (same
effects as `loan`), then buys station tokens: $50 (one token) for 2→5 and $100
(two tokens) for 5→10. Without `loans`, a company short of the token price
that could still borrow enough is refused unchanged with the number of loans
needed and a hint to use `convert loans 0`; an explicit N that still leaves it
short, or a company that cannot borrow enough, goes into liquidation. In a
merge `by PLAYER` names the president of the initiating company (the survivor's
president by default) and must be president of one of the two companies. In a
cross-owner 2+2 merger the initiating president buys the extra share; in a 5+5
tie the initiating president becomes president, otherwise the most shares
wins. A 5+5 merge produces a 10-share company at the average price; a 2+2
merge produces a 5-share company. Loans, shorts and privates move to the
surviving company.

Acquisitions and liquidations are recorded directly with `acquire`,
`liquidate` and `red`, without an M&A round.

### Game flow

| Command | What it does | Example |
|---------|--------------|---------|
| `next SR\|OR\|MA` | Move to the next stock, operating or M&A round | `next OR` |
| `PLAYER pass` | Pass in the stock round | `Alice pass` |
| `order P1 P2 ...` (`turnorder`) | Set the stock-round rotation; list every player once | `order Alice Bob Carol` |
| `undo` (`u`) | Undo the last command | `undo` |
| `end_game` (`endgame`) | Finish the game and show the scores | `end_game` |

- `next` accepts only `SR`, `OR` and `MA`; `next MA` is 18USA only. `next OR`
  pays income, sets the operating order and (18USA) charges loan interest.
  In 1830, 1846, 1849, 1860, 1862 and 1889 a round that ends before every company has
  typed `done` changes no price for the others; the result names them.
  When a price changes during an operating round, 1830, 1846, 1849 and 1889
  put the companies still to go in the new price order; 18USA, 1860 and 1862 keep the
  order the round started with.
  In 1862 `next OR` leaving a stock round prints obligation hints; in 1849 an
  empty bank ends the game on the next `next SR`.
- The status bar shows the round as `SR2` or `OR2.1`: stock round 2, operating
  round 1.
- Every stock-round action, including a company acting through its president,
  moves the turn and the priority deal to the next player. A pass moves only
  the turn. The next stock round starts with the priority deal holder. In 1862
  a chartered `par ... bid` (a Parliament action) does not move the priority
  deal; ordinary share purchases still do.
- `order` must name every player exactly once.
- `end_game` scores cash plus share value, minus short liability, plus the face
  value of open privates (in 1846, Michigan Southern and Big 4 score at their
  $60 and $40 list prices; 1849 open privates do not count). 1849 also lowers
  each share of a company with an outstanding bond by L.100 to a minimum of
  L.0 per share, and subtracts L.750 for a rescue down to a minimum total of
  L.0. 1860 and 1862 value trainless shares at half price. After the game only `undo`
  works.
- `undo` also removes the command from the history. It covers the last 200
  commands of the session and is not saved with the game.

### Settings

| Command | What it does | Example |
|---------|--------------|---------|
| `banksize AMOUNT` | Set the bank size (0 = unlimited). In 1846 the bank otherwise follows the number of players until play starts | `banksize 12000` |
| `rounding METHOD` | Half-dividend rounding: `default`, `up` or `1837` (1830, 1889 and 18Mex) | `rounding 1837` |
| `companycredits` | Toggle whether company cash counts against the bank | `companycredits` |
| `sharestobank on\|off` | Where new stock goes: the bank pool or the company treasury | `sharestobank off` |
| `variant NAME` (`var`) | Set the variant before the game starts | `variant 18USA` |

### TUI keys

| Key or command | Action |
|----------------|--------|
| `F1`, `?` or `help` | Show or hide the command reference |
| `ESC` | Close the help overlay or a dialog |
| `↑` / `↓` | Recall an earlier command (last 50) |
| `variant` or `v` | Open the variant picker |
| `colors` or `c` | Show the company colour palette |
| `qr` | Show a QR code to open the game on a phone |
| `exit` | Go back to the game selector |
| `quit` or `q` | Quit the TUI |
| `Ctrl+C` | Stop the program |

In the game selector, pick a saved game, or **New Game** to type a name and
pick a variant. `d` deletes the selected save (and its map), and `ESC` quits.

## Variants and rules support

Eight variants are registered. Each has a company palette, shown with `colors`;
companies named in the palette get their official colour.

| Variant | Rules support | Sample companies |
|---------|---------------|------------------|
| **1830** | Market grid. Par $67–$100 from printed values. Shares issued to the company and released at 60%. Certificate limits. No share sales in the first stock round; no rebuy of a company sold in the same stock round; the bank pool holds at most 50% of a company. Privates count toward the certificate limit; companies buy players' privates for half to twice face (not the BO private), and players sell them to each other for any price after the first stock round. | PRR, NYC, CPR, B&O, C&O, ERIE, NYNH (`NNH` also works), B&M |
| **1846** | Single-row market. Par $40–$150. Incremental capitalization; the two-share president certificate launches a company, and IC also gets its par price from the bank. 1846 dividend tiers and price movement. Only the president may sell before a company has operated; no rebuy of a company sold in the same stock round; the bank pool holds at most 50% of a company. A company closes at $0. The first operating round runs in reverse price order. Corporations not in this game are recorded at setup. Certificate limits by the number of companies still in the game, launched or not. Open privates count toward the limit; companies buy players' privates for $1 to the list price (MS 60, Big 4 40; phases I–II by the table), and a corporate-owned Mail Contract stays open when privates close. | GT, PRR, B&O, ERIE, IC, C&O, NYC |
| **1889 Shikkoku** | Market grid, prices in ¥. Par $65–$100; the president must hold 2 × par in cash. Shares issued to the company and released at 50%. No share sales in the first stock round; no rebuy of a company sold in the same stock round; the bank pool holds at most 50% of a company. Certificate limits. The private roster shrinks with fewer players; companies buy players' privates for half to twice face (phases 3–4 by the table). A player-owned UTF stays open at ¥50 after privates close and cannot then be sold. | AR, IR, SR, KO, TR, KU, UR |
| **18USA** | Single-row market. 2-, 5- and 10-share companies. Par $50–$200, snapped down to the market. Incremental capitalization: floats at 20%, or once the president holds both shares of the president certificate. Loans and interest, shorts, M&A round, liquidations and acquisitions, station tokens. Privates P1–P30 do not count toward the certificate limit. Unlimited bank. | ATSF, B&O, C&O, DRG, GN, IC, KCS, MILW, MKT, MP, NYC, N&W, NP, PRR, SP, SR, SLSF, TP, UP, WP |
| **18Mex** | The only tracker: palette, players, companies, cash, shares and prices entered by hand. No market, float rules or certificate limits; no privates. | NRM, CPR, PR, MCR, MR, SPRM, TMR, URY, IR, SB, SER |
| **1849** | Market grid in L. Par L.68/L.100, L.144 from 6H and L.216 from 10H. 10 shares, incremental capitalization, float at 20%, 20% president certificate and a 20% last certificate. No rebuy of a company sold in the same stock round. Privates, phase tracker (4H–16H), company start order, share issues and redemptions, bonds, station-token sales, E-tokens, bankruptcy and rescue. No half dividend, loans or shorts. | AFG, ATA, CTL, IFT, RCS, SFA |
| **1860** | Isle of Wight, third edition. Zigzag single-row market in £ up to £340. Opening auction of six lots, four layers of companies with par £54–£100, 20% director's certificate, float at 50% in players' hands, company credits outside the bank. Trains, phases, rust and train limits; insolvency with leased trains, receivership and bankruptcy; private companies that are exchanged or sold back; the Southern Railway, nationalisation and closures. No half dividend, loans or shorts. | C&N, IOW, IWNJ, FYN, NGStL, BHI&R, S&C, VY&SC |
| **1862** | Zigzag single-row market in £. Chartered (`p` cells, Parliament bid) and unchartered (`r`/`p` cells) 10-share corporations with a 30% director certificate, float at 50%, token choice, treasury and chartered IPO channels, Hudson manoeuvre, trainless toggle, refinancing, mergers and acquisitions, LNER and bankruptcy. No half dividend, loans or shorts; no privates. | LH, NB, WVR, YN, LE, ESR, LD, ECR, EUR, ENR, FDR, NGC, EH, WSTI, NS, IB, NE, WF, WNR, SVR |

Seven variants run a rules engine with a stock market model: prices, par, floats,
dividends and sales move the token, and the variant's rules and limits are
checked. 1849, 1860 and 1862 are full engines with their own sections below. 18Mex
is the only tracker variant: create companies with `float`, set prices with
`value` and record trades by hand.

### How shares are held

Only players, corporations and the bank hold shares.

- In 1830 and 1889, money paid for a company's unsold stock is kept in the
  company's escrow and released when the company floats; the buyer holds the
  shares immediately. In 1846, 18USA and 1849 the treasury is credited on each
  sale. In 1862 chartered IPO shares cost par and the money goes to the bank;
  unchartered treasury shares cost market and pay the company. In 1860 unsold
  shares cost par, the money goes to the bank, and the company gets 10 × par when
  it floats.
  Shares sold back to the bank pool still count toward the float (not in 1860). In 1830 and
  1889, buying pool shares before the float pays the bank, not the escrow.
- Unsold shares stay with the company after the float: as the initial offering
  in 1830 and 1889, as treasury stock in 1846, 18USA and 1849, and as chartered
  IPO stock bought at par in 1862 (unchartered 1862 shares are treasury stock).
  Shares sold by players go to the bank pool in every variant, and `from BANK`
  buys from it.
- The 1830 and 1889 bank pool limit counts only shares in the pool, and a
  company is sold out when neither the initial offering nor the pool has any.
- 1830 and 1889 games saved before this change are not converted: shares moved
  to the bank pool at the float stay there.
- The 1830, 1846 and 1889 president certificate is two shares and counts as one
  certificate. 1849 has a two-share president certificate and a two-share last
  certificate; 1860 has a two-share and 1862 a three-share director certificate.
- In every market variant except 1860 and 1862 a player may hold at most 60% of a
  company (70% in a two-player 1846 game), except in orange and brown boxes. 1860 and 1862 allow up to 100%; 18USA
  companies with 2 shares have no limit.
- In 1830, 1846, 1849, 1889, 1860 (until the first 8+4) and 1862 (until the LNER
  forms) a player who is over
  the certificate limit at the start of their stock-round turn must sell first;
  so must one who holds more than the ownership limit of the game. The
  tracker does not refuse a `pass` or `buys` then, but says so in the result, and
  the player list shows both cases in red.
- A company shows "Secured" when no other player could get more shares than its
  president, even by buying every share for sale. Shares other players might
  sell later are not counted. In 18USA short sales put more shares up for sale,
  so there the president needs 60% or has to be out of everybody's reach.
- Open privates count toward the certificate limit in 1830, 1846, 1849, 1860 and 1889; in
  18USA and 1862 they do not (1862 has none).
  In 1830 and 1889, certificates of a company in a yellow, orange or brown box
  do not count toward the limit.
- Older 1830 games may hold an IC or LV, which are not in the rulebook. They
  still load and keep their colours.
- Old 1889 company tickers (SAN, IYO, TAKA, TER, TKR, AWA, UWA) still map to
  the right colours, so older saves keep theirs.

### 1846 rules

- **Setup**: add the players, then type `close NAME` for each corporation the
  rules remove (two with three players, one with four). It cannot be started,
  its home city is blocked on the map, and the dashboard lists it under Rules.
  The certificate limit already assumes it is gone and stays the same. `undo`
  puts it back.
- Record the private draft with `buy [private] NAME PLAYER PRICE`. The first player still
  starts the stock round.
- `close NAME` for a corporation that has a par closes it for good: the
  certificate limit falls and it cannot start again. Closing a company that is
  not one of the seven leaves the limit alone.
- **Independent Railroads**: the money of Michigan Southern ($60) and Big 4 ($40)
  is not part of the bank figure on the dashboard. When a corporation buys one,
  add what is left with `CO cash +AMOUNT`.
- **Forced share issue** (6.86, to buy a train the corporation must have): move
  the price one column left for each share with `CO value PRICE`, then type
  `CO sells N CO`. All shares are paid at one column below the new price. The
  tracker does not check that the price stays at $20 or more.
- In an operating round the president may not sell shares of the corporation that
  is operating when that would hand its presidency over or close it (6.88).
- **Bankruptcy** (7.11), once the player has sold all they may:
  1. `PLAYER give CASH to CO` with all their cash.
  2. Add up their remaining shares at the current prices.
  3. `remove PLAYER`. The shares go to the bank pool with no price change, even
     beyond 50%, and presidencies pass on. The certificate limit stays the same.
     The player no longer appears in the final scores.
  4. `CO cash +TOTAL` with the sum from step 2.
- After a bankruptcy a corporation may have no president. The next player to
  reach two shares by buying takes it over. Until then nobody may sell its
  shares, it keeps its revenue, and with no train its price moves two columns
  left: the table applies these rules (`done` moves one, `value` the other).

### 1849 rules

- **Setup**: bank L.7760; starting cash L.500 (3 players), L.375 (4), L.300
  (5). Certificate limit 12 (3), 11 (4), 9 (5), and 9 at 4 players with
  `fivecorps`; privates count. Privates (value/income): SCE 20/5, SIGI 45/10,
  CNM 75/15, SMS 110/20, RSA 150/25. Companies have 10 shares, incremental
  capitalization and float at 20%. A starting company pays its token fee to
  the bank: AFG 40, ATA 30, CTL 40, IFT 90, RCS 130, SFA 40.
- **Options** (`option <name> on|off`, before the first par, saved and
  undoable): `bonds` (from 8H), `tokens` (from 6H), `electric` (needs `bonds`
  and `tokens`; from 12H), `fivecorps` (4 players use five companies and a
  certificate limit of 9), `lateift` (a random order never puts IFT among the
  first three). With 3 players, or 4 with `fivecorps`, the company order keeps
  five companies, whichever of the order, the option and the players comes
  first.

| Command | What it does | Example |
|---------|--------------|---------|
| `phase 4H\|6H\|8H\|10H\|12H\|16H` | Set the hand-tracked phase; forward only, and skipped phases apply too | `phase 6H` |
| `corporder CO ...` / `corporder random` | Set or draw the company starting order before the first par | `corporder random` |
| `CO par PRICE PRES` | Start a company at L.68 or L.100 (L.144 from 6H, L.216 from 10H) | `AFG par 100 Alice` |
| `PLAYER buys [n] CO [@price] [from CO\|POOL]` | Buy shares (players only) from the company treasury or the pool | `Bob buys 2 AFG from AFG` |
| `PLAYER sells n CO [@price]` | Sell shares after the company has finished its first operating turn (`done`, or the round has ended). In an operating round a sale may not change the president of the company that is operating | `Alice sells 2 AFG` |
| `CO revenue AMT keep\|dividend` / `CO dividends AMT` | Withhold or pay dividends; no half dividend | `ATA revenue 100 dividend` |
| `PLAYER buy[s] [private] PRIVATE [PRICE]` / `buy [private] PRIVATE [PLAYER]` | Record a player's private purchase; a price records the auction result. If nobody wants the SCE, `buy SCE 0` records the smallest price, L.1 | `ALICE buy SCE 25` |
| `CO buy[s] [private] PRIVATE PRICE` | Company buys a player's private for 1 to 2× its value (6H–12H; not RSA) | `ATA buy SCE 30` |
| `CO buys token CO PRICE` | Record a station-token payment (tokens option, from 6H, once per turn) | `ATA buys token SFA 100` |
| `CO issue n` / `CO redeem n` | From the second operating turn, once per turn: sell treasury shares to the pool or redeem one certificate | `ATA issue 2` |
| `CO loan 1` / `CO repay 1` | Issue or repay the L.500 bond (bonds option, from 8H), only in the company's own operating turn; not both per turn; L.50 interest is due each turn before the bond, so repaying needs L.550 and `done` then charges the L.50 interest; closing a bonded company repays it from the treasury then the president's cash | `ATA loan 1` |
| `CO etoken` | Buy an E-token (electric, bonds and tokens options, from 12H): L.1100/L.800 first, L.800/L.550 later; six in all, and closing the owner does not reset the first price | `ATA etoken` |
| `lastcert CO HOLDER` | Move the last certificate to a player, POOL or the company | `lastcert ATA ALICE` |
| `bankrupt CO` / `PLAYER rescue` | Transfer the president's cash and close the company; a shareless president may rescue | `bankrupt ATA` |
| `close NAME` | Close the RSA private or a company (void certificates, its privates leave the game, the company moves to the end of the start order) | `close RSA` |

**Automatic:** `par` checks the cash (2 × par), certificate limit and starting
order, buys the 20% president certificate, floats the company at 20% and
deducts its token fee. With the open RSA and no company ever started, only the
RSA owner may start the first company and the bank pays 2 × par; if that
company closes, the RSA does not pay for another one. Buying enforces the
certificate limit (a player at the limit may not buy, and the last certificate
counts as one), the 60% holding limit, the last-certificate purchase rules and the no-rebuy
rule (a player who sold a company may not buy it until the next stock round);
selling enforces
the 50% pool limit, the operated rule and the 20% certificate rules; a
presidency change swaps two shares for the president's certificate, and the
exchange comes before the sale, so a president may sell the 10% certificates
received for the president's certificate (the last certificate may never be
split). Dividends
move one cell right when the total is at least the share price, stay put for a
lower positive dividend and move one left for nothing paid; each share sold
moves the price one cell down, and several companies sold by one player in one
turn keep their pre-turn stack order when they land on the same cell; at the
end of a stock round a fully held company
moves one up and any pool shares move it one down once. Closing a company with
an outstanding bond repays it from the treasury then the president's cash (a
shortfall is reported with the `cash -` command to record the rest). `done` without revenue
withholds $0 and moves one left; bond interest is settled on `done` (the
president covers a shortfall; `done` is refused if neither can pay). A price on
0 closes the company, a company that has reached 377 at any time ends the game
when it next finishes operating (manual `value` sets or clears this: correcting
a mistyped 377 down does not doom the game; closing and restarting clears it),
a closed company can start again from the next stock round (whether it closed
in a stock round or an operating round), phase 12H closes all privates, and an
empty bank ends the game on the next `next SR`. If a typed `cash` amount emptied
the bank, a `cash` correction in the same round takes that back; a larger
`banksize` revives the bank even when payments emptied it, as the way to correct
a wrong bank size. Otherwise a bank emptied by payments stays broken. The game also ends
on the next `next OR` or `next SR` when bankruptcies leave only one player (type
`rescue` before that).

**Entered by hand:** the phase (`phase 6H` etc.; the tracker does not track
trains or enforce the operating rounds in a set), the company order if wanted,
the private auction results, `close RSA` after the first train (12H closes
privates automatically), the Messina earthquake (announced at 12H; use the map
page button), station-token purchases (only the payment is checked and
recorded, not tokens), `close` and `bankrupt`/rescue when they apply, and
`lastcert` when the players choose the holder. `next OR`, `next SR`, `done`
and `end_game` are typed as the table plays.

### 1860 rules

Third edition of the rulebook. Every rule with its section, and the differences
from the second edition and from 18xx.games, are in
[docs/1860-rules-plan.md](docs/1860-rules-plan.md).

- **Setup**: 2–4 players with £1,000, £670 or £500 (`player NAME CASH`). Bank
  £10,000; company credits are not part of it. Certificate limit 32/21/16.
- **Options** (before the auction): `option fullvalue on`, `anyorder`, `two7`,
  `notrainlimit`, `originallease`, `simplelease`.

| Command | What it does | Example |
|---------|--------------|---------|
| `buy PRIVATE PLAYER [PRICE]` | Auction: `PRICE` is the value plus the bid. Later: buy one the bank has, at its value; FISHBOURNE from the first 6+3 | `buy RYDE Alice 140` |
| `CO par PRICE PLAYER [bid N]` | Director's certificate for 2 × par; `bid` only for C&N and IOW in the auction | `C&N par 100 Bob bid 5` |
| `PLAYER buys 1 CO [from IPO\|POOL]` | One certificate in a turn, at par or at the market price | `Carol buys 1 C&N` |
| `PLAYER sells N CO` | Sell shares; all shares of a company in one command | `Bob sells 2 C&N` |
| `PLAYER sells PRIVATE` | Back to the bank for its value less £30, from the second stock round | `Alice sells RYDE` |
| `PLAYER exchange PRIVATE` | Take the reserved share for it; this is no action | `Alice exchange RYDE` |
| `CO revenue N keep\|dividend [subsidy N]` | Revenue without the halts; `subsidy` is £10 for each halt | `C&N revenue 120 dividend subsidy 10` |
| `CO train TYPE` | Buy a train from the bank | `C&N train 2+1` |
| `CO train TYPE PRICE from CO` | Buy a train from another company | `IOW train 3+2 200 from FYN` |
| `CO discard TYPE` | Return an excess train at the start of the company's next operating turn; a company may finish its turn over the limit | `C&N discard 4+2` |
| `CO done [noroute]` | End the turn. A company without a train is insolvent, unless it has no route | `FYN done` |
| `CO cash -N` | Pay for a base (£40, later £100) or terrain (£60) | `C&N cash -60` |

**Opening auction and first stock round** (three players)

```
player Alice 670
player Bob 670
player Carol 670
buy RYDE Alice 140          130 and a bid of 10
C&N par 100 Bob bid 5       director's certificate: 200 and a bid of 5
buy COWES Carol             nobody bid: at its value, 90
IOW par 82 Alice
buy YARMOUTH Bob 55
buy BRADING Carol           Carol has the most money: the priority deal
Carol buys 1 C&N
Alice exchange RYDE         one IOW share; Alice may still act
Alice buys 1 IOW
Bob buys 1 C&N
Carol exchange COWES        players hold 5 C&N shares: it floats with £1,000
Carol buys 1 IOW            the IOW floats with £820
Alice pass
Bob pass
Carol pass
```

**First operating round**

```
next OR                     Bob gets 10 for Yarmouth, Carol 5 for Brading
C&N cash -60                terrain
C&N train 2+1               no train at the start, so no run: £100 → £90
C&N done
IOW train 2+1               £82 → £74
IOW done
next SR
```

In the next operating round `C&N revenue 90 dividend subsidy 10` pays 9 for each
share the players hold, puts £10 in the treasury and moves the price back from
£90 to £100.

**Automatic:** all prices and money, the order of play, the director, floating,
the layers, phases, rust, train and certificate limits, insolvency, receivership,
bankruptcy, the closing of private companies, the Southern Railway,
nationalisation, the closures and the end of the game.

**At the table**, with the [map page](#1860) as a help: the bidding, track, bases,
terrain, which routes exist and what they earn, and whether a company without a train has a route (`done noroute`).
The number of operating rounds is shown, but `next OR` and `next SR` are typed.

### 1862 rules

- **Setup**: 2–8 players. Bank £15,000 is set by the variant. Starting cash
  presets are £1,200 (2 players), £800 (3), £600 (4), £480 (5), £400 (6),
  £345 (7), £300 (8); enter it with `player NAME CASH`, and `banksize`
  overrides the bank. Certificate limit 25/18/13/11/10/9/8. Twenty corporations,
  each 10 shares (30% director certificate and seven 10% shares), float at 50%
  bought from the IPO or company (pool shares count), no ownership cap. There
  are no privates.
- **Options**: there is no `option` command in 1862; the optional rules
  (`eight_tokens`, `short_length`, `long_length`) are not modeled. Parliament
  bidding, permits, removed corporations, corporation availability by phase
  and the round sequence (Parliament → Parliament → Stock → OR set, then
  Parliament → Stock → OR set, …) stay at the table.

| Command | What it does | Example |
|---------|--------------|---------|
| `CO par PRICE PRES [bid N]` | Chartered start on a `p` cell £54–£100; director certificate is 3 × par to the bank plus the bid (multiple of £5) | `ECR par 90 Alice bid 105` |
| `CO par PRICE PRES unchartered` | Unchartered start on an `r` or `p` cell £54–£200; director certificate goes to the treasury | `ESR par 56 Bob unchartered` |
| `CO tokens N` | After an unchartered company floats, choose 2–7 tokens at £40 each | `ESR tokens 5` |
| `PLAYER buys [n] CO [@price] [from CO\|POOL]` | Buy shares; default takes IPO/treasury or redeemed shares first, then the pool. `@price` picks chartered IPO (par) or redeemed (market); IPO first when no price is given; one command never mixes them | `Bob buys 2 ECR @90` |
| `CO buys 1 CO from pool` | Redeem one own share from the bank pool per OR at the current market price (7.13); the price does not move | `ESR buys 1 ESR from pool` |
| `PLAYER sells n CO [@price] [flat] [total]` | Sell one bundle per seller and company per stock round; `flat` leaves the price unchanged; `flat total` makes `@price` the total for an option certificate | `Alice sells 1 ESR @55 flat` |
| `CO sells n CO [@price] [flat]` | Company sells its own charter shares (unchartered treasury or redeemed) to the pool at full price; `flat` leaves the price unchanged, which it also does before the float and after the LNER | `ESR sells 2 ESR @65` |
| `CO revenue AMT keep\|dividend` / `CO dividends AMT` | Withhold or pay dividends; no half dividend | `WNR revenue 150 keep` |
| `CO hudson REVENUE` | G Hudson manoeuvre: the treasury adds the delta to the dividend | `ESR hudson 40` |
| `CO trainless` | Say that the company has a train, or has none again. A new company has none; a company that records revenue above 0 clears the mark (revenue 0 changes nothing), and a later `CO trainless` can set it again. A company without a train has half-price shares for sale proceeds, scores, bankruptcy, merger price and obligation hints | `WNR trainless` |
| `CO refinance [sell HOLDER...] [redeem HOLDER...]` | Half-return exchange; the bank pays 10 × original par. Optional `sell`/`redeem` lists name option holders (each keyword takes one or more holders; a redeem must be affordable from player cash or the company treasury) | `ESR refinance redeem ALICE` |
| `merge NON + SURV [norun] [by PLAYER] [sell HOLDER...] [redeem HOLDER...]` | Merge at the start of the survivor's OR turn (`norun` records an acquisition at the end); `by PLAYER` names the director who initiated it; `sell`/`redeem` lists choose option outcomes in any position after the companies (each keyword takes one or more holders; name the surviving company for its own option, as `NE` or `N&E`). A named holder with no option or an unaffordable redeem is refused before anything changes. Without `by`, the active OR company's director, or else the companies' one common director is used; otherwise the command is refused with the syntax hint. When the active company merges into a survivor that has not operated, the survivor continues the turn; a merger in which either company already operated this OR, and every acquisition, ends the survivor's turn without a withhold price move | `merge WSTI + NE sell LINDA redeem RICHARD EMMA NE` |
| `lner` | Record LNER formation at the end of the OR set where the first H train is bought; entered during an OR set, the next SR and a full three-OR set follow | `lner` |
| `CO bankrupt` / `close CO` | Pay holders and restart the company, or delete it for a fresh par | `WNR bankrupt` |

**Automatic:** `par` validates the par cell, cash and certificate limit, and
the charter bid (a multiple of £5, at most cash − 3 × par); it takes the
director certificate and sets the original par for refinancing (an unchartered
original par snaps down to the nearest `p` cell). A company floats at 50%
bought from the IPO or company (shares now in the pool count): a chartered
company receives 10 × par and pays £180 for three station tokens; an
unchartered company then expects `tokens n`. A chartered company's market
marker is placed when it floats (not at par). Buying enforces the certificate
limit (a player at the limit may not buy, even if the director exchange would
lower the number), 100% ownership, no re-buy of a company sold this stock round, the 100%
pool cap and the rule against buying the director certificate from the pool;
the presidency goes to the largest holder of at least 30% (ties closest to the
previous director's left), a sale that leaves another player strictly larger
changes the director even if the old one keeps 30%, and otherwise the company
enters receivership. Selling by a player moves one cell down per share (never
before the float or after the LNER; non-president sales ignore the first share
on `i` cells and the first two on `j` cells; `flat` does not move it), pays
half market price rounded down when the company is trainless, and a dropped
president is replaced or the company enters receivership. Company share sales
are at full price, never move the price before the float or after the LNER, and
honour `flat`. A company may redeem one own pool share per OR at market price
from its treasury (the price does not move; the share pays dividends to the
company); players may buy redeemed shares from the company charter at the
market price, paid to the company. Dividends pay floor(total/10) per share to players and other
companies (not the pool or unsold chartered IPO stock; redeemed shares and
unchartered treasury shares pay the company); `revenue AMT dividend` pays the
same dividend without debiting the company (the company is still credited for
its own shares), while `dividends AMT` debits what leaves it.
Paying moves the price 1–4 steps right by total against price, withholding one
step left; a receivership company must withhold. `hudson` pays the treasury
delta, pays holders revenue + delta and moves the price on that total.
`refinance` and `merge` perform the exchange, price, par, presidency and asset
moves; a merged company has the trains of both, so it is trainless only when
both were; shareholders are listed in sorted order; the director who initiated a
merger starts the option order and wins
director ties ahead of the clockwise seats (5.2.4/5.2.5). Option choices in the
command resolve holders in seat order before the state changes; unnamed holders
keep their option lines, and an effects hint reminds you to `undo` and name the
choices if a later holder needed an earlier declined share in the pool.
Option-share lines name the exact `sells ... flat total` or `cash -` command;
the certificate's shares and total value are printed, so the copied command
runs as shown.
Redeemed or merged company treasury shares count as the company's own stock in
share walks, mergers/refinancing, LNER and closing, never as a player.
The 0c cell bankrupts a company automatically, `1000e` ends the game on the next
`next` command (unless `value` corrects a mistyped price first), and three ORs after `lner` end the game on the next transition
(the OR set in which `lner` is entered never counts as final: a stock round and
a full three-OR set follow; entered after `next SR`, that set ends the game
after OR 2.3). A bank below £0 before the LNER is only hinted.

**Entered by hand:** starting cash, the removed corporations, permits,
corporation availability and Parliament priority; the Parliament bidding
itself (record only the winning `par ... bid`); obligation fines (the hint on
`next OR` leaving a stock round names the holder and amount, then settle with
`cash -`, flat sales and `close`); option-share sales and redemptions;
`trainless` toggles; train and warranty spending (plain `cash` or `give`); the
LNER trigger (`lner`); `bankrupt` for non-0c bankruptcies; and `end_game` for a
bank-broken ending. Merger eligibility (both floated, neither in receivership,
before the LNER, connected on the map), refinance timing, map placement, the
London link, permits and rust timing are judged at the table. `merge` is
refused outside an operating round (5.1, 7.5, 7.14). A new company has no train,
so its shares count half until it records revenue above 0 (which clears the
mark) or you type `CO trainless`; revenue 0 changes nothing, and a later
`CO trainless` can mark it trainless again. `done` reminds you while the
company is marked as having none.

## Web dashboard

The TUI serves the built web pages on the same port as the WebSocket server
(8080 by default). Open `http://localhost:8080/?game=<name>` for a game;
`/` without a game name lists the saved games.

The dashboard is read-only: it cannot change the game. It shows the players
with their cash, income, holdings and net worth (what they would score if the
game ended now, by the variant's own final scoring), the companies, the stock
market, and the history of everything entered in the TUI. For 18USA it also
shows the loan pool and the interest rate. When the game is over it shows the
final scores.

The page reconnects by itself when the connection drops, and it is laid out for
phones as well as desktop screens. For 1889 Shikkoku, 18USA, 1830, 1846,
1849, 1860 and 1862 the dashboard has a **Map** link that opens the map page.

## Map page (1889, 18USA, 1830, 1846, 1849, 1860 and 1862)

The **Map** link on the dashboard of any of these games opens
`/map?game=<name>`, a copy of the board to keep up to date while you play on the
physical one. Nothing in
the game waits for the map, and the map never affects cash or shares.

- Tap a hex, then a tile. Only legal tiles are offered, already turned to join
  existing track. Tap the tile again, or **Rotate**, for the next legal rotation.
- Tap a city to add or remove stations. Home stations are shown automatically.
  Upgrading a tile moves each station and home station to the city with the
  same connections as before. On a home hex with two or more cities, tap the
  company on another city to move its home there (1830 ERIE in E11).
- The page follows the operating company and lists the turns with no tile
  entered. Pick one to fill it in, or press **No tile laid**.
- **Best routes** shows the most a company can earn with its trains and draws
  each route. Tap **+** to add a train, or a train to remove it. The routes
  follow every change, so you can try out a tile or a train and take it back.
- A train uses each hex only once, even on separate track.
- A new train rusts older ones and raises the red areas' values. In 1889 only
  a Diesel itself uses the gray (last) value; other trains keep the previous
  value while a Diesel is out. Set **Newest train bought** if you do not enter
  every company's trains. In 1860 the trains come from the game and are not
  entered here.
- **Show all tiles** allows any fitting tile in any rotation, for corrections.

The map is saved as `<name>.map.json` beside the game. The TUI's `undo` takes
back no tiles or stations; in 1860 it does take back the trains, because they
are the game's.

### 18USA

- **Setup**: pick the three metropolises and each red area's value token.
- **Home stations** are not fixed. Tap the city where a company starts, then
  the company. New York has two cities until its brown tile.
- **Bonus** in a hex's panel adds +10, +20 or +10/20 (20 from phase 5) for
  every train through that hex. Use it for coal, oil, ore, bridges and city
  subsidies. For Express Freight (P8), choose the company under **for** and put
  +10 on the red area; the bonus belongs to the whole area and shows on all its
  hexes.
- **Show all tiles** also offers Rural Junction (P26), Company Town (P27) and
  Regional Headquarters (P16). The free brown home-city tile in a company's
  first operating round and Denver's metropolis orientation choice are under
  **Show all tiles**.
- A station beside a full city (P20, Free Station) is not supported.
- **Best routes** has the Pullman car and switches for P17, P19 and P30. Turn
  them on for the company that has the private: the tracker records privates for
  players only. "+" trains stay after rusting,
  marked "last run": remove them after that run.
- Mergers, acquisitions and liquidations entered in the TUI move or remove the
  company's stations and trains. Undoing one also takes back later station,
  train and bonus changes on the map.
- The search stops after five seconds and says so if a better total may exist.
  That happens mostly with Union Switch (P19) on crowded late maps.

### 1830

- New York and the OO tiles have two cities; the double-town tiles carry two
  separate towns. Blue borders are closed: track never crosses them. Upgrading
  a tile keeps stations and home stations on the city with the same
  connections; ERIE chooses either city of E11 by tapping it.
- I1 and J2 are one red area, the Gulf: a route cannot run from one to the other.
- **Best routes** covers trains 2 to D as the train rows fill. A 4 rusts the 2s,
  a 6 the 3s and a D the 4s. There are no route bonuses.
- Player-set tile colours follow the phase: yellow with the 2, green with the 3
  and 4, brown from the 5.

### 1846

- Chicago starts as four separate cities on its yellow tile; the green, brown
  and gray Chicago tiles keep four cities each. The Chicago Connections port
  only reaches Chicago once the printed Chicago tile is upgraded.
- **Best routes** handles 3/5, 4/6 and 7/8 trains: they visit up to the larger
  number and are paid for the best smaller number, with the company's station
  among the paid stops. East-west routes add the numbers printed at their E and
  W ends. The 2, 4 and 3/5 become obsolete and get one last run; the page marks
  them "last run".
- **Mail Contract** is a switch in **Best routes**; it adds +10 for each visited
  stop. Meat Packing, Steamboat and Boomtown use company bonuses on their hexes:
  +30 at I1 or D6, +20 per port symbol at a port (+40 at Holland and Wheeling,
  which have two port symbols), and +20 at H12. These bonuses stop counting
  once a 6 or 7/8 is newest.
- Red borders are closed and river or mountain borders show their cost.
- **Michigan Southern and Big 4** have a station in Detroit and Indianapolis.
  It blocks other companies' trains, and both railroads are listed in **Best
  routes** for their own run: add their 2-train there. When a corporation buys one,
  its station and train go to the buyer (in the round of the purchase the rules
  do not let the buyer run that train). Unbought ones leave the map on
  `closeprivates`.
- The home city of a corporation removed at setup stays blocked. The home city
  of a closed corporation is open to every company.
- Undoing a purchase or a closure also takes back later station, train and
  bonus changes on the map.

### 1849

- Numbers run across the x axis and letters up the y axis. A train's number is
  the number of hex edges it may travel: narrow gauge edges count double, and
  gauge may change only at a city or town. The E-train has no limit, cannot use
  narrow gauge, and doubles B14, C5, H12 and M13. R6H doubles normal gauge
  instead of narrow.
- All cities and towns passed are paid. A route needs at least two cities, or
  one city and one town (ports do not count for this rule), and a port ends a
  route. Ports are the blue offboard hexes.
- Gray places at C1, E1, M9 and C15 follow the phase listed on the map.
  Mediterranean shipping (CNM) is a company bonus of +20 on one port.
- Once a 12H is newest the **Messina earthquake** button resets Messina to its
  printed tile and clears its stations. It is not automatic.

### 1860

- **Trains, leases and the stage of the game come from the game.** Type
  `C&N train 2+1` in the terminal and the map shows it at once; the map has no
  train buttons. An insolvent company, or one in receivership without a train,
  leases the smallest train of the bank by itself. **Best routes** gives the
  numbers to type: Revenue 60 and Subsidy 20 are `C&N revenue 60 dividend
  subsidy 20`.
- The map is the larger, newer one. For the original smaller map leave A5, A7
  and E11 empty and do not use one #770 and one #776; the closed border between
  Norton Green and Yarmouth does not matter then.
- Large circles are large stations, dark dots are small stations and gray dots
  with a £ are halts. Track never crosses a red border. The page offers a tile when it
  fits the hex and the newest train allows its colour. It does not check that a
  train of the company reaches an upgrade, the limits per turn (two yellow tiles
  without a large station, or one tile, or one upgrade), the 60 for difficult
  terrain, or the price and number of new bases (0, 40, then 100; one per
  operating round).
- **Best routes** looks for the most revenue and subsidy together, and on a tie
  for more revenue. A 3+2 calls at three large or small stations and at two more
  small stations or halts; what the first number leaves over also serves small
  stations and halts. A route starts and ends at a station, never at a halt, and
  calls at every large station it passes. Small stations and halts may be left
  out: the panel lists them as "passes". One train may pass one city full of
  other companies' stations.
- Routes of one company use no track twice and hang together: one of them
  includes the home base and each other one meets the rest at a station or halt.
- **Revenue** and **Subsidy** are shown apart. Every halt visited pays a subsidy
  of 10, which goes to the company's treasury whatever is paid out.
- Ryde Pier is worth 20 from the first green tiles and 40 from the first russet
  ones (3+2 and 5+3).
- A leased train earns 40 plus 20 for each station or halt, up to its first
  number.
- From the stock round after the first 9+5 the map offers no more tiles, asks for
  no more turns and halts stop counting. Under British Rail a train calls at its
  first number of stations only. If British Rail comes before that stock round,
  track may still be laid.
- A company in receivership lays no track, so the page asks for none. The
  stations of a bankrupt company are pale and trains may run past them until it
  floats again. Companies closed by British Rail keep their stations but are no
  longer listed under **Best routes**.
- Not covered: the variants with re-used hexes, destinations and small stations
  that may not be passed. With `originallease` or `simplelease` the map works out
  no leased trains.

### 1862

- Yellow town tiles and the hidden green and brown town versions (`16_1a`,
  `16_1b`, `16_2`, …) are offered under the parent tile number with a short
  town hint; the versions share the parent's count. Green or brown tiles that
  add a town to the same shape pass the source rotation check. Ipswich may
  relabel `N` → `I` and Harwich `Y` → `H` on brown. Tiles labelled `N` are
  upgrades only.
- Offboard values follow three steps: white in phases A–B, gray in C–D and
  purple in E–H. The impassable borders at Tiptree, Ipswich, Harwich and
  Felixstowe are closed.
- **Best routes** handles the 24 A–H Freight/Local/Express trains. Routes of
  one company may share track and stops, every stop or offboard group pays once
  per company, all routes join through shared large stations (cities, even
  when tokened out; shared offboards, ports and towns do not join them) and at
  least one includes the home station. A route may not end in a town, use two
  red offboards or two ports; local routes use no offboard. Freight trains count
  hexes, join into end-to-end sets and earn their two terminal stops plus a
  crow-flies bonus (×20, or ×30 with a port end). Two or more permanent freight
  trains (F6–F9) may run separately, and the search takes the better of joined
  and separate; non-permanent freight trains still join. Local routes earn 10
  for each different hex visited by the company's local trains, counting a
  shared hex once. The **LONDON** switch is the London rail link needed for
  London offboards. Permits are not entered: any train added may run. The panel
  shows revenue and the treasury subsidy separately. A home station of a
  company that has not floated does not reserve its slot; once floated it
  occupies one. Warranty tokens are not counted, so every train that would rust
  stays as "last run" until removed by hand, and trains without a warranty are
  removed the same way.
- The joint search stops after five seconds and says so when a better
  combination may exist.

### Joining by phone

Press **Join** on the dashboard or type `qr` in the TUI, then scan the code. It
opens the dashboard, where a phone asks who you are and has a button for the
map. The plain `/map` address always shows the game open in the TUI, so it can
be bookmarked and reused.

Phones must be on the same Wi-Fi, port 8080 must be allowed by the firewall, and
the web pages must be built (`start.sh` does that). Anyone on that network can
view the game and edit the map.

## Saves

- A game is saved as `<name>.json` in the `data` directory of the program's
  working directory. `start.sh` runs the TUI from `backend-go/`, so saves are in
  `backend-go/data/`.
- The TUI always uses `./data`. The WebSocket-only server takes `-data-dir`
  (default `./data`), `-p` (default 8080) and `-web` (default
  `../frontend/build`).
- Game names are 1–64 characters: letters, digits, spaces, `_` and `-`.
- The map page is saved separately, in `<name>.map.json` next to the game.
  If that file is damaged, a new map is started and the old file is kept as
  `<name>.map.json.damaged-1`.
- The game selector lists the saved games; `d` deletes the selected game and
  its map.
- Undo history is kept in memory for the session and is not saved; loading a
  game starts a fresh history.
- Logs go to `logs/app.log` in the working directory (`backend-go/logs/app.log`
  with `start.sh`).

## Development

### Layout

```
.
├── backend-go/              Go TUI, WebSocket and HTTP server
│   ├── cmd/
│   │   ├── tui/             TUI entry (TUI + WebSocket + web pages)
│   │   └── server/          WebSocket-only server (bin/wsserver)
│   ├── internal/
│   │   ├── application/     Game service, command handlers, rules engine
│   │   ├── domain/
│   │   │   ├── entity/      Player, Company, Share
│   │   │   ├── game/        State, parser, commands, rules profiles, colours
│   │   │   └── board/       Map data, tiles and best routes (seven games)
│   │   ├── infrastructure/  Persistence, WebSocket hub, HTTP server, logger
│   │   ├── testutil/        Test helpers
│   │   └── ui/tui/          Terminal UI (tview)
│   ├── tools/scenario/      Scenario driver used by sample-scenario.sh
│   ├── Makefile
│   └── go.mod
├── frontend/                SvelteKit web pages
│   ├── src/routes/          +page.svelte (selector and dashboard), map/
│   ├── src/lib/             Components, stores, WebSocket, colours, types
│   ├── e2e/                 Playwright tests
│   └── package.json
├── docs/                    Design notes
├── start.sh                 Builds and starts the TUI with the web pages
├── dev-setup.sh             Headless server + Vite dev server
├── sample-scenario.sh       Writes a demo game
├── test.sh                  Go tests with a summary
├── test_integration.sh      Smoke test of the server and web pages
├── README_AUCTION.md        Retired auction and draft reference
└── README.md                This file
```

### Tests and checks

```bash
cd backend-go
make build        # bin/tui and bin/wsserver
make test         # go test ./...
go vet ./...
```

`TestRandomGames` plays random commands in 1830, 1846, 1849, 1860, 1862, 1889 Shikkoku
and 18USA and checks shares, money, refusals, undo and saved games after every
command. The normal run plays a few fixed games in about five seconds. For a
long run set the number of games per variant and the first seed:

```bash
RANDOM_GAMES=2000 RANDOM_SEED=5000 RANDOM_KEEP_GOING=1 \
  go test ./internal/application -run TestRandomGames -v -timeout 0
```

`RANDOM_LENGTH` sets the commands per game and `RANDOM_VARIANTS=1846,18USA`
limits the variants; `RANDOM_KEEP_GOING` reports every kind of failure instead
of the first one. A failure prints the variant, the seed and the shortest
command list that shows it. A bug the random games must still step over can be
listed in `knownIssues` in `random_regressions_test.go` with a skipped
`knownBug` test of its own (`KNOWN_ISSUES=1 go test ./internal/application
-run KnownIssue` runs those tests); the list is currently empty.

`TestRandomMapRoutesAndEdits` builds seeded random map states for 1830, 1846,
1849, 1860, 1862, 1889 Shikkoku and 18USA by offering random tile and station
edits to `Board.Apply` (keeping only accepted ones, including upgrades, plain
hexes, double villages and 1860 halts). After every accepted edit it checks
that undo restores the exact prior board snapshot, that encoding/decoding and
saving/loading the map round trips, and that a refused edit changes nothing.
On each state it compares the production best-route revenue with a slow,
independent exhaustive oracle written from the variant rules. The normal run
uses 50 states per variant and fixed seeds in about five seconds. For a longer
run:

```bash
MAP_RANDOM_STATES=200 MAP_RANDOM_SEED=1 \
  go test ./internal/domain/board -run TestRandomMapRoutesAndEdits -v -timeout 0
```

`MAP_RANDOM_STATES` sets the states per variant, `MAP_RANDOM_SEED` the first
seed, and `MAP_RANDOM_VARIANTS=1846,18USA` limits the variants.

From the repository root, `./test.sh` builds everything and runs the Go tests
with a summary. `./test_integration.sh` starts the server on a spare port and
checks that the web pages and the WebSocket respond.

```bash
cd frontend
npm run dev        # Vite dev server on :5173
npm run check      # svelte-check
npm run build      # production build in build/
npm run test:e2e   # Playwright end-to-end tests
```

`npm run test:e2e` builds the frontend, starts a server on port 9998 with
`-data-dir data-e2e`, and starts a dev server on port 5173. Playwright needs
its Chromium build once: `npx playwright install chromium`.

Other scripts:

- `./dev-setup.sh` runs the server headless on port 8080 and the Vite dev server
  on port 5173 (`http://localhost:5173/?game=<name>&port=8080`); `--stop` and
  `--status` control it, logs go to `logs/`.
- `./sample-scenario.sh` writes a demo game into `backend-go/data` through the
  real engine; `-force` overwrites an existing one, `-game NAME` sets the name,
  `-file FILE` and `-variant NAME` are also accepted.

### WebSocket and HTTP

The server listens on one port. `/` serves the built pages from `-web`, and
`/ws?game=<name>` is the WebSocket endpoint. With no `game` parameter the
connection follows the game that is open in the TUI.

- Server to browser: `state` (the full `game.State` from
  `backend-go/internal/domain/game/state.go`), `games_list`, `join`, `map`,
  `map_error`, `routes`.
- Browser to server: `list_games`, `join`, `map_open`, `map_edit`, `routes`.

### Notes for contributors

- [AGENTS.md](AGENTS.md) is the short architecture and conventions summary:
  where commands are parsed, how a new command is added, and what must stay in
  sync.
- Company colours live in `backend-go/internal/domain/game/rules_profile.go` and
  `frontend/src/lib/companyColors.ts`; a Go test checks that they match.
- Frontend types in `frontend/src/lib/types.ts` mirror
  `backend-go/internal/domain/game/state.go`.
- [docs/18usa-map-plan.md](docs/18usa-map-plan.md) records the design decisions
  for the 18USA map and best routes.

## Known limits

- The tracker variant (18Mex) has no market model: prices and trades are
  whatever you enter. It has no private companies.
- 1849 phases, the company starting order, station-token counts and the
  Messina earthquake are entered by hand; the tracker does not know trains.
- 1860 track, bases, routes and halts are at the table or on the map page; the
  revenue typed in is not compared with the map, and only checked for a leased
  train. Terrain and bases are paid by hand.
- 1862 permits, Parliament rounds, obligation fines, train spending and the
  LNER trigger are at the table; obligation fines are only hinted, and
  `trainless` clears automatically when a company records revenue above 0
  (and can still be toggled by hand).
- Private company abilities are not tracked; `buy` records the purchase and its
  revenue. The exceptions are the 1849 RSA starting rule, P17, P19 and P30 on
  the 18USA map page, the 1846 Mail Contract on its map page and the 1862
  London rail link switch. Private purchase phase windows (1846 I–II, 1830 and 1889
  3–4) are not tracked: only prices and ownership rules are checked.
- The 1830 private auction and the 1846 private draft are played at the table.
- 1889 Shikkoku, 18USA, 1830, 1846, 1849, 1860 and 1862 have a map page.
- The 18USA station-token exceptions (the 8-token skip and 7-token half-price
  cases) are not modelled; correct them by hand.
- The best-routes search stops after five seconds and says so when a better
  total may exist.
- Undo covers the last 200 commands and is not saved with the game. After
  `end_game` only `undo` works.
- There is no login. Anyone who can reach the server can view the game and edit
  the map.

## License

MIT, see [LICENSE](LICENSE).

## Credits

Inspired by [18SH](https://github.com/msaari/18sh) by Mikko Saari. The 1889 and
18USA map data and the maps for 1830, 1846, 1849, 1860 and 1862 are transcribed
from the MIT-licensed [18xx.games](https://github.com/tobymao/18xx) engine; its
licence is in [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md).
