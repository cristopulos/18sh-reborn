# 18USA map and best routes: plan

Status: built

The page stays a companion to the physical board: little to enter, and any
mistake can be corrected directly.

## Decisions

- **One tile bonus** covers coal, oil, ore, bridges and the +10 city subsidies.
  They are not modelled separately.
- **A train may use each hex only once**, even where separate track would let it
  come back. This includes plain track. Two trains of one company may still
  share a hex, but not track. 1889 follows the same rule.
- **All seven privates that change route income** are in the first version.
- **Nothing is pre-filled** in the TUI's `revenue` command.

## Tile bonuses

A bonus sits on a hex and is added to every train whose route uses that hex. It
does not count as a stop, and a Pullman car does not increase it.

| Kind | Worth | Use it for |
|---|---|---|
| +10 | 10 | coal, new ore, bridge, +10 subsidy |
| +20 | 20 | upgraded ore |
| +10/+20 | 10, then 20 from phase 5 | oil, +10/+20 subsidy |

- A hex can hold several: B10 and B12 have two resources, and a city can have
  both a bridge and a subsidy.
- A bonus stays when the tile is upgraded.
- A bonus can belong to one company, so only its trains earn it. Express Freight
  (P8) is a +10 of this kind on a red area.
- Bonuses are added with buttons in the hex panel. The page does not check who
  owns the token or whether the hex has the matching icon.

## Steps

### 1. Solver speed test

The main risk, so it comes first. The map is more than twice the size of 1889's,
plain track is unlimited, and 7- and 8-trains can run on dense gray track.

- Allow for more hex sides: the solver stores at most 128 today.
- Time it on random dense late-game maps with the largest fleets.
- Target: a proven answer within the 5-second limit on realistic maps. If it
  misses, change the search method before going on.

Result: met, after changing the search to skip routes that cannot be part of a
better total. Random mixed-colour boards with up to 65 tiles laid are always
proven. With 75 to 85 tiles, 4 of 120 runs were not. Maps covered in only brown
and gray track often run out of time; the page then says so.

### 2. Map and tiles

- Hexes with pointed tops (1889's have flat tops), with the names, costs and
  printed track.
- All tiles, including the metropolis ones. Plain track and ordinary cities are
  unlimited.
- More than one station area in a hex: New York starts with two.
- Red and gray area values for four stages: phases 2, 3–4, 5–6 and 7–8.
- Red small cities can be passed through. Montreal, Mexico and the Port of New
  Orleans can only be the end of a route. Mexico covers several hexes but is one
  place.
- Home stations are placed on the map when a company starts, not fixed.

### 3. Setup

One person enters it once; it can be corrected later:

- the 3 metropolises
- the value token of each of the 7 red areas

City subsidies need no setup. A +10 or +10/+20 subsidy is added as a tile bonus
when a company starts there.

### 4. Playing on the map

- Tile bonuses in the hex panel, drawn on the hex.
- From phase 5, offer green city tiles on empty cities. Let plain track skip
  colours.
- When the tracker records a merger, acquisition or liquidation, move or remove
  the company's stations and trains.

### 5. Routes

- Trains 2, 2+, 3, 3+, 4, 4+, 5, 6, 7 and 8. A 4 rusts the 2s, a 6 the 3s and an
  8 the 4s. The "+" trains become obsolete instead: they run once more, then go.
- The Pullman car adds 20 for each city, small city and red area on one train's
  route. The solver picks the train.
- Add tile bonuses, once per train for each hex used.
- At most two of a company's routes may end in Mexico.

### 6. Privates

The page shows a switch for each private and uses the owner recorded in the
tracker where there is one.

| Private | Effect on routes |
|---|---|
| P8 Express Freight | +10 for each of the owner's trains that runs to one chosen red area (a company's own tile bonus) |
| P16 Regional Headquarters | gray city tile |
| P17 Great Northern | +30 if one train visits Fargo and Helena; +30 more if it also visits Seattle and Chicago; once per turn |
| P19 Union Switch & Signal | one train may treat one city as if it were not there, even a full one |
| P26 Rural Junction | +10, does not count as a stop, cannot be an end of a route |
| P27 Company Town | city tile worth 10 less to every company but the one with its station there |
| P30 Double Heading | one train from 2 to 4+ may visit one more stop |

### 7. Tests

- Compare with a slow brute-force search on random boards, as for 1889.
- A hand-worked example for each bonus, private and end-of-route rule.
- Browser tests for setup, tile bonuses and routes, also at phone size.

Commit after steps 1–2, 3–4 and 5–6, so each part can be tried.

## Left out

Terrain costs, checking whether a company can reach a hex, and privates that only
affect building or buying. Players handle these at the table.

## Sources

- 18USA rulebook: sections 2.4–2.6, 11.6.1, 12.1–12.7 and 13, and the private
  company list.
- 18xx.games (MIT): `lib/engine/game/g_18_usa/{map,game}.rb` and `step/route.rb`
  at <https://github.com/tobymao/18xx>. Where it differs from the decisions
  above, the decisions win.
