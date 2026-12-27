package posse

// G20 · the home does not match its promoted manifest (ranger-base-pnclw).
//
// The row's own argument is at the reading (promote.go
// ConstitutionGovRows). These five pins grade it through ShopCheck, which is
// the only way the pulse and `posse status` ever see it, and they are here
// rather than in promote_test.go for that reason: the defect this row exists
// for was not a wrong verdict — the verdict was right and in the dispatch
// log for 90 minutes — it was a governance set that did not carry it.
//
// `shopSet` fatals on any `failed` entry, so every pin below also asserts
// that this arm reports no partial view. That is load-bearing for the
// unreadable-manifest case and free for the rest.

import (
	"strings"
	"testing"
)

// The observed incident, reduced: a byte of the promoted config.yaml changed
// without a promote. Every dispatched launch refuses from that moment, and
// until this row the set said nothing.
func TestGovG20HomeThatDoesNotMatchItsManifest(t *testing.T) {
	b, _ := newTestBackend(t)
	govRepo(t, b)
	// A manifest naming config.yaml with a hash that is not config.yaml's:
	// the `changed` class, which is what a hand edit produces.
	write(t, b.App.PromoteManifestPath(),
		`{"version":1,"promoted_at":"2026-12-26T00:00:00Z","files":{"config.yaml":`+
			`"0000000000000000000000000000000000000000000000000000000000000000"}}`+"\n")

	set := shopSet(t, govIn(t, b))
	g := find(set, "G20")
	if g == nil {
		t.Fatalf("no G20 for a home that does not match its manifest: %v", set.Keys())
	}
	if g.Key != "constitution-unratified" || g.Class != GovUrgent {
		t.Errorf("G20 = %+v, want key constitution-unratified class URGENT", *g)
	}
	// The detail is the refusal's own sentence plus the one command that
	// clears it — a row that named the fact without the remedy would send
	// the next reader back to the dispatch log this row replaces.
	for _, want := range []string{"changed config.yaml", "every dispatched launch is refused", "posse promote"} {
		if !strings.Contains(g.Detail, want) {
			t.Errorf("G20 detail %q does not name %q", g.Detail, want)
		}
	}
}

// A home with no manifest verifies OK and raises nothing. This is the
// (nil, nil) branch every pre-ADR-0015 home and every RHQ_HOME test rig
// lives on, and a row here would call the ordinary state an emergency.
func TestGovG20AHomeWithNoManifestIsNotACondition(t *testing.T) {
	b, _ := newTestBackend(t)
	govRepo(t, b)

	if g := find(shopSet(t, govIn(t, b)), "G20"); g != nil {
		t.Errorf("no manifest is not a mismatch: %+v", *g)
	}
}

// And the green that matters: a manifest that does match. Seeded from the
// home's own bytes, which is what `posse promote` leaves behind.
func TestGovG20AMatchingHomeIsNotACondition(t *testing.T) {
	b, _ := newTestBackend(t)
	govRepo(t, b)
	if err := b.App.SeedPromoteManifest(); err != nil {
		t.Fatal(err)
	}

	if g := find(shopSet(t, govIn(t, b)), "G20"); g != nil {
		t.Errorf("a home that matches its manifest is not a condition: %+v", *g)
	}
}

// A manifest this binary cannot parse is THE ROW and not a partial view: it
// is the state the launch verify itself refuses on, so dispatch is stopped
// exactly as hard as it is for a changed file. `shopSet` fataling on a
// `failed` entry is half this pin.
func TestGovG20AnUnreadableManifestIsTheRow(t *testing.T) {
	b, _ := newTestBackend(t)
	govRepo(t, b)
	write(t, b.App.PromoteManifestPath(), "{not json\n")

	set := shopSet(t, govIn(t, b))
	g := find(set, "G20")
	if g == nil {
		t.Fatalf("no G20 for an unreadable manifest: %v", set.Keys())
	}
	if g.Key != "constitution-unratified" || g.Class != GovUrgent {
		t.Errorf("G20 = %+v, want key constitution-unratified class URGENT", *g)
	}
	if !strings.Contains(g.Detail, "unreadable") {
		t.Errorf("G20 detail %q does not say the manifest could not be read", g.Detail)
	}
}

// On a single-tree home the detail carries the hint as well, because there
// `posse promote` refuses before it writes anything — so the sentence every
// other home reads prescribes the one command that cannot help
// (ranger-base-qnn6j). Seeded, and no `constitution:` in the config, are
// both of SingleTreeRefresh's gates.
func TestGovG20SingleTreeHomeGetsTheHintThatFitsIt(t *testing.T) {
	b, _ := newTestBackend(t)
	govRepo(t, b)
	write(t, b.App.PromoteManifestPath(),
		`{"version":1,"seeded":true,"promoted_at":"2026-12-26T00:00:00Z","files":{"config.yaml":`+
			`"0000000000000000000000000000000000000000000000000000000000000000"}}`+"\n")

	g := find(shopSet(t, govIn(t, b)), "G20")
	if g == nil {
		t.Fatal("no G20 for a seeded single-tree home that drifted")
	}
	if !strings.Contains(g.Detail, PromoteManifestFile) {
		t.Errorf("G20 detail %q names no %s — the single-tree home's only refresh is removing it", g.Detail, PromoteManifestFile)
	}
}
