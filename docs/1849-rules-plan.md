# 1849 rules: plan

Status: built

1849 changes from a tracker variant to one with full rules. Rules source: the
18xx.games engine (`lib/engine/game/g_1849`). No map in this step.

## Setup

- Bank L.7760. Cash: 3 players 500, 4: 375, 5: 300. Currency `L.`.
- Certificate limit: 3 players 12, 4: 11, 5: 9. Privates count. With the option
  `fivecorps`, 4 players: 9.
- Privates (value/income): SCE 20/5, SIGI 45/10, CNM 75/15, SMS 110/20,
  RSA 150/25.
- Companies: 10 shares of 10%, incremental capitalization, float at 20%.
  Unissued shares are in the treasury, are bought at the current market price
  and pay the company. Token fee, paid to the bank when the company starts:
  AFG 40, ATA 30, CTL 40, IFT 90, RCS 130, SFA 40.
- Presets that depend on the player count follow the other variants.

## Market (ragged grid)

```text
72 83 95 107 120 133 147 164 182 202 224 248 276 306u 340u 377e
63 72 82 93 104 116 128 142 158 175 195 216z 240 266u 295u 328u
57 66 75 84 95 105 117 129 144x 159 177 196 218 242u 269u 298u
54 62 71 80 90 100p 111 123 137 152 169 187 208 230
52 59 68p 77 86 95 106 117 130 145 160 178 198
47 54 62 70 78 87 96 107 118 131 146 162
41 47 54 61 68 75 84 93 103 114 127
34 39 45 50 57 63 70 77 86 95
27 31 36 40 45 50 56
0c 24 27 31
```

- `p` par from the start (68 is printed 67 in the rules text; the cell is 68),
  `x` par from phase 6H, `z` par from phase 10H, `u` blue zone, only from phase
  16H, `e` end of game, `c` close.
- Before 16H a price on 218, 240 or 276 that moves right moves up instead, and
  230 cannot move up. No price enters a `u` cell before 16H.
- Right at the end of a row moves up; left at the start of a row moves down, as
  on the other grids.
- Dividend total at least the share price: 1 right. A lower dividend above
  zero: no move. Nothing paid: 1 left. There is no half dividend.
- Each 10% sold: 1 down. When one player sells several companies in one turn
  and they land on the same cell, they keep their pre-turn operating order and
  follow the unmoved companies there.
- End of a stock round, companies in operating order: 1 up if players hold all
  ten shares; 1 down (once, not per share) if the pool holds any.
- A company whose price reaches 0 closes.

## Phase

`phase 6H` (4H, 6H, 8H, 10H, 12H, 16H; starts at 4H; forward only, may skip;
effects of skipped phases also apply). The tracker does not know the trains.

- 6H: par 144; companies may buy privates; station token buying (option).
- 8H: bonds (option).
- 10H: par 216. Companies can no longer buy privates from 12H.
- 12H: all privates close; E-tokens (option); reminder in the result about the
  Messina earthquake (B14 back to yellow, its stations leave the game).
- 16H: blue zone.

## Starting companies

- `corporder AFG RCS ...` sets the order in which companies may start, and
  `corporder random` draws it. With 3 players, or 4 with `fivecorps`, five
  companies take part, so the last one drawn is out. With the option `lateift`
  a random draw never puts IFT among the first three. Only before the first par.
- With an order set, only the first company in it that has not started may
  start. The order is optional: without one the players watch it themselves.
- Par needs the president to have twice the par in cash; the president buys the
  20% certificate, the company receives that and pays its token fee.
- RSA: while no company has ever started and a player owns the open RSA, only that
  player may start the first company (the first in the order, if one is set).
  They pay nothing; the bank pays the
  company twice the par. A company that closes does not bring this back. RSA closes when that company buys its first train:
  `close RSA`.
- A closed company goes to the end of the order and may start again beginning
  with the next stock round, whether it closed in a stock round or an operating
  round.

## Certificates

- Ten shares are: president 20%, six of 10%, and a last certificate of 20%.
- `Company.LastCert` holds the owner of the last certificate: the company,
  `POOL` or a player. It counts as one certificate.
- In the treasury and in the pool the last certificate can only be bought when
  it is the only one left there, and then only as two shares.
- A sale uses 10% certificates first. The last certificate cannot be split.
- When the presidency changes, the new president gives two shares for the
  president's certificate: the last certificate if they have it, otherwise two
  of 10%. They go to the old president, or to the pool if that is where the
  president's certificate was sold. The exchange comes before the sale (9.5),
  so the outgoing president may sell the 10% certificates received for the
  president's certificate (or the last certificate whole); a sale that still
  cannot be made with whole certificates is refused. If the incoming president
  holds the last certificate and two 10% certificates, the last certificate is
  the default exchange and two 10% certificates are used when that is the only
  way to make the sale. A president with only the president's certificate may
  sell half of it if another player then takes over and the exchange gives two
  10% certificates.
- `lastcert ATA ALICE` moves the last certificate to another holder with enough
  shares, for the cases where players may choose.
- Holding limit 60%, pool limit 50%. No sale before the company
  has finished its first operating turn, and no sale in an operating round that
  changes the president of the operating company.
- A player who sold a certificate of a company may not buy stock of that
  company until the next stock round (9.3).
- No short selling.

## Company turns

- `done` without a revenue command counts as a run of zero: 1 left.
- Operating rounds per set: 4H 1, 6H and 8H 2, from 10H 3. A phase change
  takes effect after the next stock round.
- From its second operating turn a company may once per turn either
  `ATA issue 2` (sell own shares to the pool at the current price, then 1 down
  per share; the pool may hold five) or `ATA redeem 1` (buy one certificate back
  from the pool at the current price, no move). The last certificate rule holds.
- `ATA buy SCE 30`: from 6H until 12H a company buys a player's private for 1 to
  twice its value. RSA cannot be sold. The company then gets the income.

## End

- 377 reached: a company that has reached 377 at any time (dividend, end of a
  stock round, manual `value`) ends the game when it next finishes operating,
  even if its price has fallen back. Manual `value` is a correction: it sets
  the reached flag to whether the corrected price is 377 (so a mistyped 377
  corrected down does not doom the game). Closing and restarting clears it;
  old saves with a company standing at 377 count.
- Bank empty: the game ends after the current set of operating rounds (when the
  next stock round would start).
- `bankrupt ATA`: all cash of its president goes to the company and it closes.
  The players sell what they can before this, with the usual commands. A
  president left without shares may use `ALICE rescue`: 500 from the bank and
  750 off the final score, down to a minimum final total of 0. Otherwise they
  are out.
- Scoring counts money and corporation stock only, so open privates do not
  count (13).

## Options, per game

`option <name> on|off`, before the first par; saved with the game; undoable.

- `bonds`: from 8H each company may, in its own operating turn, issue one bond
  of 500 (`ATA loan 1`): 1
  left. `ATA repay 1`: 1 right, needs 500 plus the 50 interest due this turn
  (interest is paid before the bond is repaid). Not both in one turn. Interest
  of 50 per operating round is due when the company's turn ends, also in the
  turn the bond is repaid, but not in the turn it is issued. If the company is
  short, the president pays the rest. A bond takes 100 per share off each
  holder's worth, to a minimum of 0 per share. If a company with an outstanding
  bond closes (`close`, `bankrupt` or price 0), the bond is repaid immediately
  from the treasury first and then from the president's cash; a shortfall is
  reported with the amount to raise and the `PLAYER cash -N` command to record
  the payment.
- `tokens`: from 6H `ATA buys token SFA 100` pays SFA 100 (once per turn). SFA
  must have started and have a president.
- `electric`: needs `bonds` and `tokens`. From 12H `ATA etoken` buys an E-token,
  one per company: 1100 in phase 12H or 800 in 16H for the first one sold, then
  800 or 550. The first sale is permanent, six E-tokens are sold in all, and a
  closed company's token does not return to the supply.
- `fivecorps`: 4 players use five companies. `lateift`: see above.
