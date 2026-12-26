package board

import (
	"context"
	"testing"
)

func auditRoutes(t *testing.T, b *Board, company string, floated map[string]bool, powers ...string) Routes {
	t.Helper()
	got := b.BestRoutes(context.Background(), m1862, company, floated, powers...)
	if !got.Proven {
		t.Fatalf("%s: answer was not proven: %+v", company, got)
	}
	return got
}

func Test1862AuditHomeSlotNotReserved(t *testing.T) {
	// C4 is L&H's home; while L&H has not floated, WNR may place a station there.
	b := New()
	mustApply(t, b, m1862,
		lay("E2", "15", 4), lay("D3", "8852", 1), lay("C4", "621", 1), lay("B5", "6", 2),
		token("C4", "WNR", 0), train("WNR", "2F"), train("WNR", "3F"),
	)
	// 7.8.1 example: the run scores 300.
	got := auditRoutes(t, b, "WNR", only("WNR"))
	if got.Total != 300 || got.Revenue != 300 || got.Subsidy != 0 {
		t.Errorf("7.8.1 WNR with King's Lynn token: got total %d (rev %d, sub %d), want 300 (300 + 0)",
			got.Total, got.Revenue, got.Subsidy)
	}

	// 7.8.2 example: the Local train scores 110 plus 40 subsidy.
	b = New()
	mustApply(t, b, m1862,
		lay("E2", "15", 4), lay("D3", "8852", 1), lay("C4", "621", 1),
		lay("B5", "6", 2), lay("E4", "619", 0),
		token("C4", "WNR", 0), train("WNR", "3L"),
	)
	got = auditRoutes(t, b, "WNR", map[string]bool{"WNR": true, "W&F": true})
	if got.Total != 150 || got.Revenue != 110 || got.Subsidy != 40 {
		t.Errorf("7.8.2 WNR with King's Lynn token: got total %d (rev %d, sub %d), want 150 (110 + 40)",
			got.Total, got.Revenue, got.Subsidy)
	}

	// Once the home company has floated, its home station occupies a slot.
	b = New()
	mustApply(t, b, m1862, lay("C6", "57", 0))
	if err := b.Apply(m1862, token("C6", "WNR", 0), map[string]bool{"L&E": true}); err == nil {
		t.Error("a floated home station must reserve its slot")
	}
	if err := b.Apply(m1862, token("C6", "WNR", 0), map[string]bool{"L&E": false}); err != nil {
		t.Errorf("an unfloated home station must not reserve its slot: %v", err)
	}
}

func Test1862AuditLocalSubsidyCountsSharedHexOnce(t *testing.T) {
	b := New()
	mustApply(t, b, m1862,
		lay("B5", "57", 0), lay("B7", "57", 0), lay("B9", "790", 0),
		token("B7", "WStI", 0), train("WStI", "2L*"), train("WStI", "2L*"),
	)
	// B5 20 + B7 20 + B9 40 = 80; three different hexes visited = 30 subsidy.
	got := auditRoutes(t, b, "WStI", allFloated(m1862))
	if got.Total != 110 || got.Revenue != 80 || got.Subsidy != 30 {
		t.Errorf("two local trains sharing B7: got total %d (rev %d, sub %d), want 110 (80 + 30)",
			got.Total, got.Revenue, got.Subsidy)
	}
}

func Test1862AuditRunsConnectAtLargeStation(t *testing.T) {
	b := New()
	mustApply(t, b, m1862,
		lay("B5", "5", 0), lay("B7", "5", 1),
		token("B7", "WStI", 0), train("WStI", "2E*"), train("WStI", "2E*"),
	)
	// A6 (40) to B5 (20) or B7 (20) is 60; the two runs meet only at the
	// Midlands offboard A6, which does not connect them.
	got := auditRoutes(t, b, "WStI", only("WStI"))
	if got.Total != 60 || got.Revenue != 60 || got.Subsidy != 0 {
		t.Errorf("two express runs meeting only at an offboard: got total %d (rev %d, sub %d), want 60 (60 + 0)",
			got.Total, got.Revenue, got.Subsidy)
	}
}

func Test1862AuditPermanentFreightMayRunSeparately(t *testing.T) {
	b := New()
	mustApply(t, b, m1862,
		lay("F3", "5", 0), lay("F5", "791", 2), lay("E4", "57", 2),
		token("F5", "ENR", 0), train("ENR", "6F"), train("ENR", "6F"),
	)
	// Cromer 20 + Norwich 60 + Fakenham 20 = 100 when the two permanent
	// trains run separately.
	got := auditRoutes(t, b, "ENR", only("ENR"))
	if got.Total != 100 || got.Revenue != 100 || got.Subsidy != 0 {
		t.Errorf("two permanent freight trains: got total %d (rev %d, sub %d), want 100 (100 + 0)",
			got.Total, got.Revenue, got.Subsidy)
	}
}

func Test1862AuditEveryRustingTrainLingers(t *testing.T) {
	for _, tr := range m1862.Trains {
		if tr.Rusts == "" {
			continue
		}
		b := New()
		mustApply(t, b, m1862, train("WStI", tr.Name), Edit{Op: "newest", Train: tr.Rusts})
		running := b.Running(m1862, "WStI")
		found := false
		for _, r := range running {
			if r.Name == tr.Name {
				found = true
			}
		}
		if !found {
			t.Errorf("%s must linger after %s is newest, running: %v", tr.Name, tr.Rusts, running)
		}
		if err := b.Apply(m1862, editTrain("WStI", tr.Name, false)); err != nil {
			t.Errorf("removing lingering %s: %v", tr.Name, err)
		}
		for _, r := range b.Running(m1862, "WStI") {
			if r.Name == tr.Name {
				t.Errorf("%s must be gone after removing it", tr.Name)
			}
		}
	}
}
