// Command scenario drives the real game engine (game parser + GameService)
// with a list of commands and saves the resulting game so the headless
// WebSocket server and the frontend can serve it.
//
// This is the "semi-native" test path: the real engine, parser and JSON
// persistence run end to end — only the TUI is replaced by a command list.
//
// Usage (from backend-go/):
//
//	go run ./tools/scenario                       # built-in sample scenario
//	go run ./tools/scenario -game mydemo          # custom game name
//	go run ./tools/scenario -file cmds.txt        # commands from a text file
//	go run ./tools/scenario -variant 1846         # different rules variant
//
// The save file lands in <data-dir>/<game>.json; point the frontend at
// http://localhost:5173/?game=<game>&port=8080 to view it.
package main

import (
	"bufio"
	"flag"
	"fmt"
	"os"
	"strings"

	"18sh-backend/internal/application"
	"18sh-backend/internal/domain/game"
	"18sh-backend/internal/infrastructure/persistence"
)

// defaultScenario is the built-in sample game, played under the 18USA
// ruleset: corporations are par'd and floated into the bank pool, shares are
// bought from the IPO, revenue pays US dividend tiers, players short an
// operated company, and corporations draw loans, pay interest and repay.
// All steps mirror sequences proven in internal/application tests.
var defaultScenario = []string{
	// Setup
	"variant 18USA",
	"banksize 500000",
	"player Alice 10000",
	"player Bob 10000",
	"player Carol 10000",
	// Par and float three corporations (10-share, 10-share, 5-share)
	"PRR par 100",
	"PRR float 0 10",
	"B&O par 100",
	"B&O float 0 10",
	"C&O par 50",
	"C&O float 0 5",
	// IPO buys
	"Alice buys 4 PRR @100 from PRR",
	"Bob buys 3 PRR @100 from PRR",
	"Carol buys 4 B&O @100 from B&O",
	"Bob buys 3 B&O @100 from B&O",
	"Carol buys 3 C&O @50 from C&O",
	// Operating revenues: full dividend, keep, half
	"PRR revenue 200 dividend",
	"B&O revenue 120 keep",
	"C&O revenue 150 half",
	// Shorts (companies have operated; shorts require it; a player cannot
	// short a company whose shares they hold)
	"Carol short 2 PRR @100",
	"Alice short 1 B&O @100",
	// Loans: draw, advance an OR (interest is charged at OR start), pay it
	"PRR loan 5",
	"next OR",
	"PRR interest",
	"PRR repay 1",
	// B&O borrows too; it can only repay in a later OR, after its interest
	"B&O loan 4",
	"B&O interest",
	// Second OR: both borrowers pay the interest their loans accrue
	"next OR",
	"B&O interest",
	"B&O repay 2",
	"PRR interest",
	// Housekeeping commands
	"Alice cash +50",
	"Carol give 100 to Bob",
}

func main() {
	var (
		gameName = flag.String("game", "sample-usa", "game (save file) name")
		variant  = flag.String("variant", "18USA", "game rules variant")
		dataDir  = flag.String("data-dir", "./data", "persistence directory (must match the wsserver's)")
		file     = flag.String("file", "", "optional text file with one command per line (# starts a comment)")
		force    = flag.Bool("force", false, "overwrite an existing game save (default: refuse, to protect games you played by hand)")
	)
	flag.Parse()

	// Guard: the scenario creates the game from scratch and saves at the end,
	// silently replacing any existing save with the same name. A game the user
	// played by hand must never be wiped by a scenario rerun, so refuse unless
	// -force is passed explicitly.
	target := persistence.NewRepository(*dataDir)
	if _, err := target.Load(*gameName); err == nil && !*force {
		fatal("game '%s' already exists in %s — a scenario run would replace it.\n"+
			"  Pass -game <newname> to run the scenario as a different game, or\n"+
			"  -force to explicitly overwrite the existing save.", *gameName, *dataDir)
	}

	cmds := defaultScenario
	if *file != "" {
		list, err := readCommandFile(*file)
		if err != nil {
			fatal("reading %s: %v", *file, err)
		}
		cmds = list
	}

	repo := target
	svc := application.NewGameService(*gameName, *variant, repo)

	fmt.Printf("Scenario '%s' (variant %s, data-dir %s)\n", *gameName, *variant, *dataDir)
	fmt.Println(strings.Repeat("-", 60))

	failed := 0
	for _, line := range cmds {
		cmd := game.ParseCommandParts(strings.Fields(line))
		if cmd == nil {
			fmt.Printf("  ✗ PARSE   %s\n", line)
			failed++
			continue
		}
		result := svc.Execute(cmd)
		if result.Success {
			fmt.Printf("  ✓ %s\n    -> %s\n", line, result.Message)
		} else {
			fmt.Printf("  ✗ FAILED  %s\n    -> %s\n", line, result.Message)
			failed++
		}
	}

	state := svc.GetState()
	fmt.Println(strings.Repeat("-", 60))

	// Sanity checks on the final state. Every value was verified by running
	// the scenario against the engine — 18USA mechanics in play: IPO buys
	// capitalize the company, bank-pool share dividends go to the bank, the
	// loan rate is a pool-wide bracket, and each loan moves price 2 columns.
	checks := []check{
		// Players: buys/dividends/shorts/transfer
		{"player Alice cash", playerCash(state, "Alice"), 9830}, // -400 IPO +80 div -100 B&O IPO +100 short +50 top-up
		{"player Bob cash", playerCash(state, "Bob"), 9560},     // -300 IPO +60 div -300 IPO +100 transfer
		{"player Carol cash", playerCash(state, "Carol"), 9595}, // -400 IPO -150 IPO +45 div +200 short -100 transfer
		// Companies: cash, revenue record, loans, market value
		{"company PRR cash", companyCash(state, "PRR"), 945}, // 700 cap -150 tokens +500 loans -25 -40 interest -100 repay +60 treasury cut (incremental cap: the corporation collects its own shares' dividends)
		{"company B&O cash", companyCash(state, "B&O"), 810}, // 700 cap -150 tokens +120 keep +400 -20 -40 interest -200
		{"company C&O cash", companyCash(state, "C&O"), 205}, // 150 cap -50 token +75 half kept +30 treasury shares
		{"company PRR lastRevenue", companyLastRevenue(state, "PRR"), 200},
		{"company B&O lastRevenue", companyLastRevenue(state, "B&O"), 120},
		{"company C&O lastRevenue", companyLastRevenue(state, "C&O"), 150},
		{"company PRR loans", companyLoans(state, "PRR"), 4},
		{"company B&O loans", companyLoans(state, "B&O"), 2},
		{"company C&O loans", companyLoans(state, "C&O"), 0},
		{"company PRR value", companyValue(state, "PRR"), 66}, // sold-out etc., then SR-end drop: 2 borrowed short shares × −2
		{"company B&O value", companyValue(state, "B&O"), 70}, // same: 2 borrowed short shares × −2
		{"company C&O value", companyValue(state, "C&O"), 59},
		// Share holdings (IPO)
		{"Alice holds PRR shares", int(state.GetSharesHeld("ALICE", "PRR")), 4},
		{"Bob holds PRR shares", int(state.GetSharesHeld("BOB", "PRR")), 3},
		{"Carol holds B&O shares", int(state.GetSharesHeld("CAROL", "B&O")), 4},
		{"Carol holds C&O shares", int(state.GetSharesHeld("CAROL", "C&O")), 3},
		// Shorts
		{"Carol shorts PRR", int(state.GetShortCountFor("CAROL", "PRR")), 2},
		{"Alice shorts B&O", int(state.GetShortCountFor("ALICE", "B&O")), 1},
		// Interest settled in both ORs
		{"company PRR interestDue", companyInterestDue(state, "PRR"), 0},
		{"company B&O interestDue", companyInterestDue(state, "B&O"), 0},
	}
	bad := 0
	for _, c := range checks {
		if c.got == c.want {
			fmt.Printf("  ✓ %-28s = %d\n", c.name, c.got)
		} else {
			fmt.Printf("  ✗ %-28s = %d (want %d)\n", c.name, c.got, c.want)
			bad++
		}
	}

	if err := svc.Save(); err != nil {
		fatal("saving game: %v", err)
	}

	fmt.Println(strings.Repeat("-", 60))
	fmt.Printf("Saved: %s/%s.json\n", *dataDir, *gameName)
	fmt.Printf("View it: http://localhost:5173/?game=%s&port=8080 (refresh the tab if already open)\n", *gameName)

	if failed > 0 || bad > 0 {
		fmt.Printf("\nRESULT: FAILED — %d command failure(s), %d assertion failure(s)\n", failed, bad)
		os.Exit(1)
	}
	fmt.Println("\nRESULT: PASSED — all commands and assertions succeeded")
}

type check struct {
	name string
	got  int
	want int
}

func playerCash(s *game.State, name string) int {
	if p, ok := s.Players[strings.ToUpper(name)]; ok {
		return p.Cash
	}
	return -1
}

func companyCash(s *game.State, name string) int {
	if c, ok := s.Companies[strings.ToUpper(name)]; ok {
		return c.Cash
	}
	return -1
}

func companyValue(s *game.State, name string) int {
	if c, ok := s.Companies[strings.ToUpper(name)]; ok {
		return c.Value
	}
	return -1
}

func companyLoans(s *game.State, name string) int {
	if c, ok := s.Companies[strings.ToUpper(name)]; ok {
		return c.Loans
	}
	return -1
}

func companyInterestDue(s *game.State, name string) int {
	if c, ok := s.Companies[strings.ToUpper(name)]; ok {
		return c.InterestDue
	}
	return -1
}

func companyLastRevenue(s *game.State, name string) int {
	if c, ok := s.Companies[strings.ToUpper(name)]; ok {
		return c.LastRevenue
	}
	return -1
}

func readCommandFile(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var cmds []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		cmds = append(cmds, line)
	}
	return cmds, sc.Err()
}

func fatal(format string, args ...interface{}) {
	fmt.Fprintf(os.Stderr, "scenario: "+format+"\n", args...)
	os.Exit(1)
}
