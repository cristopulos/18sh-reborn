# README_AUCTION.md

> **Retired — historical reference only.** The private auction and the 1846
> private draft were removed from the tracker on 2026-11-28. Privates are now
> recorded directly with `buy <NAME>` (see the Privates section of
> [README.md](README.md#privates)); the `buy` described below was the old
> auction move, not today's direct purchase. The auction commands no longer
> parse. Old saves that still carry an `auction` JSON block are migrated into
> the private roster on load.

## 1830-Style Zipper Auction (removed)

This feature used to implement the *zipper* private company auction that is a
staple of the classic 1830 game: deterministic turn order, bidding rules,
cascade mechanics, priority deals and an emergency exit. It was played inside
the tracker and has since been moved back to the table.

### How it worked

1. **Set the Turn Order** – Before the auction, players chose a clockwise order
   with `set_order <p1> <p2> …`. The first player in that list bought the
   cheapest private, and subsequent turns followed the order.
2. **Start the Auction** – `start_auction` loaded all private companies for the
   chosen variant, set the first offer to the cheapest private and printed the
   command help text.
3. **Private Company Transactions**
   - **buy** – Only the player next in turn could buy the *cheapest unsold
     private* for face value.
   - **bid** – Any other unsold private could be bid on. The first bid had to be
     `FaceValue + 5`; subsequent bids increased by `5`. Any player could bid.
4. **Cascade** – After a purchase or a single-bid resolution, the auction
   continued up the face-value chain while each private had at most one bid. It
   stopped on the first private with no bids (unlocking it for the next player)
   or with multiple bids (pausing for the resolver).
5. **Priority Deal** – After every transaction the priority deal passed to the
   player on the right of the last buyer.
6. **Resolve** – A paused multi-bid auction was settled with
   `resolve <player> <amount>`, which charged the player, marked the private
   sold and continued the cascade.
7. **Force End** – `force_end_auction` aborted the auction at any point.

### Removed commands

| Command | Old syntax |
|---------|------------|
| `set_order` | `set_order <p1> <p2> …` |
| `start_auction` | `start_auction` |
| `buy` | `buy` (cheapest private only) |
| `bid` | `bid <amount> <company>` |
| `pass` | `pass` |
| `resolve` | `resolve <player> <amount>` |
| `end_auction` | `end_auction` |
| `force_end_auction` | `force_end_auction` |

The replacement is a single recorded purchase: `buy [<private>]`. The 18xx
convention is that the table runs the auction or draft physically and the
tracker only records who ended up with which private at face value.
