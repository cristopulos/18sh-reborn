package application_test

import (
	"testing"

	"18sh-backend/internal/testutil"
)

// TestOrganicGameFlow simulates a complete 18xx game session with ~60 commands
// covering all major features and edge cases in an organic flow
func TestOrganicGameFlow(t *testing.T) {
	tc := testutil.NewContext(t)

	// ============================================================================
	// PHASE 1: GAME SETUP (Commands 1-8)
	// ============================================================================

	// 1. Set up the bank with sufficient funds
	tc.Execute("banksize 12000")

	// 2. Set game variant for company colors (18Mex is a tracker-mode variant,
	// so this session exercises the classic non-market code path)
	tc.Execute("variant 18Mex")

	// 3-5. Create three players with generous starting cash
	tc.Execute("player Alice 1000")
	tc.Execute("player Bob 1000")
	tc.Execute("player Charlie 1000")

	// 6. Configure 1837-style rounding for dividends
	tc.Execute("rounding 1837")

	// 7. Enable company credits (company cash counts against bank)
	tc.Execute("companycredits")

	// 8. Shares go to company treasury by default
	tc.Execute("sharestobank off")

	// Verify setup state
	tc.Assert().
		BankSize(12000).
		PlayerCash("ALICE", 1000).
		PlayerCash("BOB", 1000).
		PlayerCash("CHARLIE", 1000).
		PlayerExists("ALICE").
		PlayerExists("BOB").
		PlayerExists("CHARLIE")

	// ============================================================================
	// PHASE 2: FIRST STOCK ROUND - Company Floatation and Initial Purchases (Commands 9-20)
	// ============================================================================

	// 9-10. Float Chesapeake & Ohio with $420 cash and $100 share price
	tc.Execute("CO float 420")
	tc.Execute("CO value 100")

	// 11-12. Float Great Northern Railway
	tc.Execute("GNR float 450")
	tc.Execute("GNR value 100")

	// 13-14. Float Southern Pacific Railroad
	tc.Execute("SPR float 500")
	tc.Execute("SPR value 100")

	// 15-16. Alice makes initial investments in CO and GNR
	tc.Execute("Alice buys 5 CO @100 from CO")   // $500
	tc.Execute("Alice buys 3 GNR @100 from GNR") // $300, Alice has $200 left

	// 17-18. Bob diversifies with CO and SPR
	tc.Execute("Bob buys 4 CO @100 from CO")   // $400
	tc.Execute("Bob buys 2 SPR @100 from SPR") // $200, Bob has $400 left

	// 19. Charlie goes all-in on Southern Pacific
	tc.Execute("Charlie buys 5 SPR @100 from SPR") // $500, Charlie has $500 left

	// 20. Alice receives some additional cash (private company sale)
	tc.Execute("Alice cash +200") // Alice now has $400

	// Verify initial stock round state
	// CO: 420 float + 500 (Alice) + 400 (Bob) = 1320
	// GNR: 450 float + 300 (Alice) = 750
	// SPR: 500 float + 200 (Bob) + 500 (Charlie) = 1200
	tc.Assert().
		CompanyCash("CO", 1320).
		CompanyCash("GNR", 750).
		CompanyCash("SPR", 1200).
		PlayerCash("ALICE", 400).
		PlayerShares("ALICE", "CO", 5).
		PlayerShares("ALICE", "GNR", 3).
		PlayerShares("BOB", "CO", 4).
		PlayerShares("BOB", "SPR", 2).
		PlayerShares("CHARLIE", "SPR", 5)

	// ============================================================================
	// PHASE 3: FIRST OPERATING ROUND - Revenue Generation (Commands 21-30)
	// ============================================================================

	// 21. Advance to Operating Round 1 (SR1 → OR1)
	tc.Execute("next OR")
	tc.Assert().
		Round("OR").
		RoundNumber(1).
		ORNumber(1)

	// 22-24. Set company operating incomes
	tc.Execute("CO income 20")
	tc.Execute("GNR income 15")
	tc.Execute("SPR income 25")

	// 25-27. Set player private company incomes
	tc.Execute("Alice income 50")
	tc.Execute("Bob income 50")
	tc.Execute("Charlie income 50")

	// 28. CO generates revenue and keeps it all (growth strategy)
	tc.Execute("CO revenue 200 keep")

	// 29. GNR pays full dividends to shareholders
	// GNR: 750 + 150 = 900. All paid out.
	// 10 shares total. $150/10 = $15 per share.
	// Alice has 3 shares = $45. GNR treasury has 7 = $105.
	// GNR final: 750 + 150 - 150 + 105 = 855
	tc.Execute("GNR revenue 150 dividend")

	// 30. SPR uses half-dividend strategy
	// SPR: 1200 + 180 = 1380. Half kept ($90), half distributed ($90).
	// $90/10 shares = $9 per share. Charlie has 5 = $45, Bob has 2 = $18, Treasury has 3 = $27
	// SPR keeps: 90 + 27 = 117. SPR final: 1200 + 180 - 90 + 27 = 1317
	tc.Execute("SPR revenue 180 half")

	// Verify OR1 results
	tc.Assert().
		CompanyCash("CO", 1520). // 1320 + 200
		CompanyLastRevenue("CO", 200).
		CompanyLastRevenue("GNR", 150).
		CompanyLastRevenue("SPR", 180)

	// ============================================================================
	// PHASE 4: SECOND STOCK ROUND - New Companies and Trading (Commands 31-38)
	// ============================================================================

	// 31. Advance to Stock Round 2 (OR2 → SR2, OR counter resets)
	tc.Execute("next SR")
	tc.Assert().
		Round("SR").
		RoundNumber(2).
		ORNumber(1)

	// 32-33. Float Missouri Pacific Railway
	tc.Execute("MPR float 380")
	tc.Execute("MPR value 100")

	// 34-35. Float Atchison, Topeka and Santa Fe Railway
	tc.Execute("ATSF float 520")
	tc.Execute("ATSF value 100")

	// 36. Alice buys into the new MPR (she has $400 + $50 income = $450, minus $200 = $250)
	// Wait, income hasn't been paid yet in SR. Alice has $400 from before.
	tc.Execute("Alice buys 2 MPR @100 from MPR") // $200, Alice has $200 left

	// 37. Bob sells some CO shares at a profit (market price now $120)
	// Bob gets 2 * $120 = $240. He had $400, now has $640.
	tc.Execute("Bob sells 2 CO @120")

	// 38. Charlie invests heavily in ATSF (has $500 + $50 income = $550 from OR1, minus $500 = $50)
	// Actually Charlie got $45 from SPR dividends, so $500 + $45 = $545. After buying 5 ATSF @ $100 = $500, has $45.
	tc.Execute("Charlie buys 5 ATSF @100 from ATSF")

	// Verify SR2 state
	// Bob sold 2 CO @ $120 = $240 revenue. Bob originally paid $200 (2 * $100), profit $40.
	tc.Assert().
		PlayerShares("BOB", "CO", 2). // Started with 4, sold 2
		PlayerShares("ALICE", "MPR", 2).
		PlayerShares("CHARLIE", "ATSF", 5)

	// ============================================================================
	// PHASE 5: SECOND OPERATING ROUND - Advanced Operations (Commands 39-48)
	// ============================================================================

	// 39. Advance to OR 2 (first OR of SR2; incomes set in OR1 pay out exactly once here)
	tc.Execute("next OR")
	tc.Assert().
		Round("OR").
		RoundNumber(2).
		ORNumber(1).
		// Income paid once per OR transition: Alice 245+50, Bob 658+50,
		// Charlie 45+50 (dividends and Bob's CO sale already included)
		PlayerCash("ALICE", 295).
		PlayerCash("BOB", 708).
		PlayerCash("CHARLIE", 95)

	// 40-42. Update share prices based on performance
	tc.Execute("CO value 120")
	tc.Execute("GNR value 130")
	tc.Execute("SPR value 110")

	// 43. CO pays dividends with higher revenue
	tc.Execute("CO revenue 220 dividend")

	// 44. GNR continues half-dividend
	tc.Execute("GNR revenue 170 half")

	// 45. SPR keeps revenue for expansion
	tc.Execute("SPR revenue 200 keep")

	// 46. Alice gets more cash (maybe from selling a private)
	tc.Execute("Alice cash +200")

	// 47. MPR pays its first dividend
	tc.Execute("MPR revenue 100 dividend")

	// 48. ATSF uses half-dividend
	tc.Execute("ATSF revenue 250 half")

	// Verify OR2 state
	tc.Assert().
		CompanyValue("CO", 120).
		CompanyValue("GNR", 130).
		CompanyValue("SPR", 110).
		CompanyLastRevenue("CO", 220).
		CompanyLastRevenue("ATSF", 250)

	// ============================================================================
	// PHASE 6: ADVANCED OPERATIONS - Splits, Shorts, and Corrections (Commands 49-56)
	// ============================================================================

	// 49. Bob shorts 2 MPR shares (bearish on MPR; MPR is operated and still 10-share)
	// Bob receives 2 * $100 = $200 from short sale
	tc.Execute("Bob short 2 MPR @100")

	// 50. MPR splits shares from 10 to 20 (stock dividend)
	tc.Execute("MPR split 20")

	// 51. ATSF share price rises
	tc.Execute("ATSF value 150")

	// 52. Alice buys more MPR at higher price ($120)
	// Alice currently has $200 - $200 (from buying 2 MPR) + income/dividends...
	// Let's give Alice more cash to make this work
	tc.Execute("Alice cash +400")
	tc.Execute("Alice buys 3 MPR from MPR @120")

	// 53. CO has excellent revenue in the next operating round
	tc.Execute("next OR")
	tc.Execute("CO revenue 300 dividend")

	// 54-55. Cash adjustments for various reasons
	tc.Execute("Bob cash -50")
	tc.Execute("Charlie cash +75")

	// 56. Undo Bob's cash adjustment (mistake correction)
	tc.Execute("undo")

	// Verify advanced operations
	tc.Assert().
		CompanyShareSize("MPR", 20).
		CompanyValue("ATSF", 150).
		PlayerShorts("BOB", "MPR", 2)

	// ============================================================================
	// PHASE 7: FINAL VERIFICATION - Cleanup and Variant Change (Commands 57-60)
	// ============================================================================

	// 57. CO closes (bankruptcy or merger)
	tc.Execute("close CO")

	// 58. Next SR
	tc.Execute("next SR")

	// 59. ATSF splits to 20 shares
	tc.Execute("ATSF split 20")

	// 60. The variant is locked once the game has started (F1): a mid-game
	// switch would change the ruleset under the players, so it is rejected.
	if tc.ExecuteSilent("variant 18USA") {
		t.Error("variant switching must be locked after the first game action")
	}

	// Final state verification
	tc.Assert().
		CompanyNotExists("CO").
		CompanyExists("GNR").
		CompanyExists("SPR").
		CompanyExists("MPR").
		CompanyExists("ATSF").
		CompanyShareSize("ATSF", 20).
		PlayerExists("ALICE").
		PlayerExists("BOB").
		PlayerExists("CHARLIE")
}
