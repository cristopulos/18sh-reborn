# Maps and best routes for 1830, 1846, 1849 and 1862: plan

Status: built

The maps work like those of 1889 and 18USA (`docs/18usa-map-plan.md`): a
companion to the physical board, with every mistake correctable. A train uses
each hex only once in every game. Data is generated from the MIT-licensed
18xx.games engine.

## Model

- **Several stops on a tile.** `Tile.Second` becomes `Tile.More`, a list of
  further stops with their own kind, revenue, slots and edges. Stations in stop
  n are kept under `coord/n` (`coord/2` stays valid, so saved maps still load).
  Used for: OO and New York (two cities, up to two slots each), double towns,
  Chicago in 1846 (four cities until green, as printed). When a tile is
  replaced, stations, per-stop bonuses and home-station choices move to the
  stop of the new tile sharing their old edges after rotation; a one-city tile
  keeps the old merge and no matching edge keeps the index. Home stations
  derive their stop from the printed hex's edges unless moved by hand to another
  city of a multi-city home hex; only that override is saved.
- **Closed borders.** `Hex.Closed` lists edges where track does not connect.
  The other hex counts as closed there too. Drawn as a thick line. Tiles with
  track towards a closed border may still be placed only if the source engine
  allows it; routes never cross it.
- **Border costs** (rivers, mountains) are shown as small numbers on the edge.
- **Gauge.** `Tile.Narrow` and `Tile.Dual` list the edges (for a stop) and paths
  with that gauge; everything else is normal gauge. Drawn dashed and striped.
- **Upgrades** keep all old track with its gauge (dual contains both).
- **Phase.** Values with two entries change at the first brown phase, values
  with three at each named phase; `Train.Step` covers that. Tile colours follow
  the phase as in the source.
- Blue hexes are offboards that cannot be built on.

## 1830

- Trains 2, 3, 4, 5, 6, D (rust: 2 by 4, 3 by 6, 4 by D).
- No route bonuses.
- New York (G19) and the OO hexes keep their two cities on upgrades; stations
  follow their connections. ERIE's home may be placed on either city of E11.

## 1846

- Trains 2, 4, 3/5, 5, 4/6, 6, 7/8. `a/b` visits up to b cities and is paid for
  the best a of them; one paid stop must hold the company's station. The 2 is
  obsolete from 5 and rusts at 6; the 4 and 3/5 are obsolete from 6. An obsolete
  train runs once more ("last run").
- East-west: a route paid for an E area and a W stop adds the sum of the numbers
  printed at both ends.
- Per company, switched on by hand like the 18USA privates: Mail Contract (+10
  per visited stop of the train with the most stops), Meat Packing (+30 at I1
  or D6), Steamboat (+20 per port symbol at one port hex), Boomtown (+20 at
  H12). The three with a place use a company bonus on the hex. Meat Packing,
  Steamboat and Boomtown bonuses end with phase IV (first 6 or 7/8).
- Chicago's four cities are separate until brown as printed on the tiles.

## 1849

- A train's number is the hex edges it may travel, not its stops. Narrow gauge
  counts double. Gauge can change only at a city or town. 4H, 6H, 8H, 10H, 12H,
  16H; R6H counts normal gauge double instead; E has no limit, runs only on
  normal and dual gauge and doubles B14, C5, H12 and M13.
- All towns and cities passed are paid.
- A route needs at least two cities, or one city and one town (ports do not
  count for this rule). A port ends a route.
- Gray places C1, E1, M9 and C15 follow the phase table (4H and 6H, 8H and 10H,
  12H and later).
- Mediterranean shipping (CNM): +20 at one port for one company: a company bonus.
- The first 12H: a button resets Messina (B14) to its printed tile and removes
  its stations. It is not automatic.
- The map takes the phase from the newest train as in the other games.

## 1862

- **Tiles.** Yellow town tiles (`8850`, `8851`, `8852`) are laid on the printed
  town hexes; green and brown town tiles are hidden versions under the parent
  numbers `16`–`22`, `778`–`780` and `798` (`16_1a`, `16_1b`, `16_2`, …). Each
  hidden version is selectable, shares its parent's count, and is shown under
  the parent number with a short town hint. The plain parent tiles are
  placeholders and are not offered on town hexes.
- **Upgrades.** Normal upgrades keep the source colour order
  (white → yellow → green → brown), the current phase's colours, label, track
  subset and city/town counts. A hidden town tile of the same parent with one
  more town is an "adding town" upgrade: it keeps the same colour (green or
  brown) and must pass the source rotation rule (one new town replacing one
  simple path, old town paths kept). Towns can also be added to unconnected
  green/brown plain tiles. Ipswich (`F11`) may change label `N` → `I` and
  Harwich (`F13`) `Y` → `H` on the brown upgrade. Tiles labelled `N` are
  upgrades only, not new yellow lays.
- **Closed borders.** The impassable borders at Tiptree (`E14` edge 4),
  Ipswich (`F11` edge 0), Harwich (`F13` edges 1, 3, 4) and Felixstowe (`G12`
  edge 1) are closed, in both directions.
- **Offboards.** Red offboards are the Midlands (`A2`, `A4`, `A6`, `A8`),
  The West (`A8`, `A10`, `A12`) and London (`A12`, `A14`, `C14`, `B15`, `D15`);
  blue offboards are ports: North (`E0`, `D1`, `F1`, `C2`, `G2`), North East
  (`I4`, `I6`), East (`I6`, `I8`, `H9`), Denmark (`H11`, `H13`, `G14`) and
  Holland (`G14`, `F15`). A hex can hold two stops (partitioned offboards such
  as `A8`, `A12`, `F1`, `G14`, `I6`; `B15` and `D15` hold a London offboard and
  its city). Hexes in one group are a single place. Offboard revenue has three
  steps: white in phases A–B, gray in C–D and purple in E–H.
- **Trains.** Each letter A–H has a Freight, Local and Express variant at one
  price (source `game.rb` 202–411):

  | Letter | Price | Rusts on | Copies | Variants (F/L/E) |
  |---|---|---|---|---|
  | A | 100 | C | 7 (6 short) | 1F, 2L, 2E — includes 1 free warranty |
  | B | 200 | E | 6 (5 short) | 2F, 2/3L, 2/3E |
  | C | 280 | F | 4 (5 long) | 3F, 3L, 3E |
  | D | 360 | G | 3 (4 long) | 5F, 4L, 4E — includes 1 free warranty |
  | E | 500 | never | 3 | 6F, 4/5L, 4/5E |
  | F | 600 | — | 2 | 7F, 5L, 5E |
  | G | 700 | — | 1 | 8F, 5/6L, 5/6E |
  | H | 800 | — | unlimited | 9F, 6L, 6E — first purchase triggers the LNER |

  A company may have 3 trains of each kind in phases A–D, 2 of each kind in
  E–F, and 3 trains in total from G. Warranties never change revenue, only
  rust timing. Warranty tokens are not counted: every train that would rust
  stays after its rust phase as "last run" and is removed by hand, and trains
  without a warranty are removed the same way.
- **Route rules** (source `game.rb` 1213–1718). Routes of one company may
  share track and stops; each stop or offboard group pays once per company
  across all routes. Every route contains one of the company's stations, at
  least one route contains the home station, and all routes join through
  shared large stations (cities, even if tokened out); shared offboards, ports
  and towns do not join them. A route uses each hex once, may not start or end
  in a town, may not use two red offboards or two ports, and a local route may
  not use an offboard. London offboards need the company's London rail-link
  switch. A route may not pass through a full city that does not hold one of
  the company's stations; it may end there. A home station of a company that
  has not floated does not reserve its slot; once floated it occupies one.
- **Freight.** The number is the maximum route distance in hexes. Freight routes
  join end to end into sets; only the two terminal stops of a set earn revenue,
  plus a crow-flies hex-distance bonus: ×20, or ×30 when either end is a port.
  An offboard end counts as one hex beyond the last map hex; the hex a set
  starts and ends in is not between its ends. The bonus credits
  the set's first train. Non-permanent freights (distance under 6: 1F, 2F, 3F,
  5F) must all be in one set, and that set must contain a permanent freight
  unless it is the company's only set. Two or more permanent freights (F6–F9)
  may also operate separately; the search takes the better of joined and
  separate groupings.
- **Local subsidy.** 10 for each different hex visited by the company's local
  trains, counting a shared hex once, paid to the treasury, never distributed.
- **Express and local payment.** Express pays cities and offboards; local pays
  cities and towns. Trains with two numbers (`2/3`, `4/5`, `5/6`) visit up to
  the larger number of stops and are paid for the best smaller number, with
  the whole set of routes optimized together so a shared stop is paid only
  once.
- **Home hexes.** E&H C8, ECR D13, ENR F3, ESR F11, EUR E12, FDR G12, I&B D9,
  L&D D5, L&E C6, L&H C4, N&B E8, N&E B13, N&S H7, Y&N H5, NGC C10, SVR D11,
  WNR E2, W&F E4, WVR G8, WStI B5.
- **Permits.** Train permits are not entered: any train the user adds may run.
- **Solver.** Because routes of different trains interact, 1862 has its own
  solver (`backend-go/internal/domain/board/routes_joint.go`, chosen by
  `Def.JointRoutes`) reusing the network builder. It enumerates each train's
  candidate runs with dominated runs pruned, then branches and bounds over the
  trains. The search stops at the same five-second limit and reports
  `proven: false` with the best legal set found so far. The panel shows revenue
  (for the dividend) and subsidy (treasury) separately.
- **Tests.** `m1862_test.go` compares against an independent brute force on 150
  random small boards with up to three mixed-kind trains, checks hand-worked
  cases (freight alone, freight set of two, port bonus, local subsidy and shared
  hexes, express pay/visit, London with and without link, stop shared by two
  trains, train limits and warranty), checks the legality of every reported
  route, and runs timing and short-deadline tests on dense late boards.
