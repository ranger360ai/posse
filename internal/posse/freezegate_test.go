//go:build posse_arm2

package posse

// FREEZE, THE GATE (ADR 0102 D3 and the dispatch half of D5, bead
// ranger-base-6moz5). Arm 2, beside freeze_test.go — the store slice — and
// beside the dispatch tests, because every claim here is a claim about a fire
// pass.
//
// The bead's own "done when" is the list these arms answer, one heading each:
//
//   - a bead labelled, a bead whose discovered-from parent is labelled, and a
//     bead two hops from a labelled ancestor (frozen, frozen, NOT frozen)
//   - a `blocks` edge to a labelled bead does not freeze
//   - no freeze in force means no extra store read
//
// and three the ADR's own text adds: the report is per label per pass and
// never per bead, a lineage this pass could not resolve HOLDS the bead for
// that pass, and the cockpit's `d` refuses rather than skipping.
//
// WHY THE QUEUE IS HANDED TO fireLoop DIRECTLY in most of these, rather than
// run through Run. The predicate's whole subject is the EDGES between beads,
// and the fixture that expresses an edge is the lineage listing (`bd list
// --all --json`, fake-list.json) — not the ready listing, which carries no
// edges at all on real bd either (MEASURED 2026-12-26, ADR 0102's table). A
// fire pass over a hand-built queue is what Run does at its head and what
// every refire does, and it is the shape workprompt_test.go's own question-skip
// arm uses for the same reason.
//
// ONE FIXTURE RULE WORTH STATING: every bead in the queue must also have a row
// in fake-list.json. That is not test hygiene, it IS the predicate — a bead
// whose own row is not in the lineage read is held, because posse then cannot
// know whether it has a parent (frozenBy). The arm below named
// ...HoldsABeadWhoseLineageThisPassCannotResolve is that rule as an assertion.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// freezeLineage writes the lineage listing a fire pass reads: `bd list --all
// --json`, which the fake serves from fake-list.json.
func freezeLineage(t *testing.T, dir, body string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, "fake-list.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// freezeQueue is the queue the arms below hand to the fire loop, and the
// lineage behind it. Four beads, every shape the predicate has to tell apart:
//
//	f-label   carries the frozen label itself            → frozen
//	f-child   discovered-from f-label                    → frozen, one hop
//	f-grand   discovered-from f-child                    → NOT frozen (two hops)
//	f-block   blocks f-label                             → NOT frozen (ordering)
//
// The two that are not frozen carry a label no PID in the fixture routes, so
// they reach routing and are reported unroutable — which is the discriminator
// the whole file turns on. A frozen bead prints NOTHING of its own (D5), so
// "frozen" cannot be read off a line; it is read off the summary's count, and
// "not frozen" is read off a bead reaching the surface past the gate.
func freezeQueue(t *testing.T, a *App) (string, []RepoIssue) {
	t.Helper()
	dir := t.TempDir()
	freezeLineage(t, dir, `[
	  {"id":"f-label","labels":["frozen-upstream","nolane"],"dependencies":[]},
	  {"id":"f-child","labels":["nolane"],"dependencies":[{"issue_id":"f-child","depends_on_id":"f-label","type":"discovered-from"}]},
	  {"id":"f-grand","labels":["nolane"],"dependencies":[{"issue_id":"f-grand","depends_on_id":"f-child","type":"discovered-from"}]},
	  {"id":"f-block","labels":["nolane"],"dependencies":[{"issue_id":"f-block","depends_on_id":"f-label","type":"blocks"}]}
	]`)
	return dir, []RepoIssue{
		{BdIssue: BdIssue{ID: "f-label", Title: "in scope, labelled", Labels: []string{"frozen-upstream", "nolane"}}, Dir: dir},
		{BdIssue: BdIssue{ID: "f-child", Title: "a finding, one hop out", Labels: []string{"nolane"}}, Dir: dir},
		{BdIssue: BdIssue{ID: "f-grand", Title: "two hops out", Labels: []string{"nolane"}}, Dir: dir},
		{BdIssue: BdIssue{ID: "f-block", Title: "blocked by a frozen bead", Labels: []string{"nolane"}}, Dir: dir},
	}
}

// ─── one hop, and only one ───────────────────────────────────────────────────

// The ADR's own table, as a fire pass: labelled frozen, one hop frozen, two
// hops NOT, and a `blocks` edge never.
//
// The measurement behind the bound is in ADR 0102 D3 and is the reason this
// arm asserts the NEGATIVE as hard as the positive: lineage here runs to
// depth 73, and a transitive walk froze 3 open beads out of scope through
// 16-23 hops with only the labelled roots, 24 with every in-scope bead
// labelled. Two hops is where that starts.
//
// MUTATION: make frozenBy follow the graph transitively (wrap the parent walk
// in a loop over its own parents) and f-grand stops reaching routing, which
// reds the second assertion and moves the count from 2 to 3 in the first.
// Drop the `e.Type != "discovered-from"` guard in freezeGraph and f-block goes
// the same way.
func TestFreezeHoldsALabelledBeadAndOneHopOutAndNothingFurther(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	d := newTestDispatcher(t, b)
	frozen(t, b.App, "coordinator", "frozen-upstream", "the operator froze all work on it")
	_, beads := freezeQueue(t, b.App)

	if _, _, _, err := d.fireLoop(beads, "", 0, LaunchShare{}, map[string]string{}, map[string]int{}); err != nil {
		t.Fatal(err)
	}
	out := dispatcherOut(d)

	// D5's summary, and the count is the whole assertion that f-label and
	// f-child were held: a frozen bead prints no line of its own.
	if !strings.Contains(out, "frozen: 2 bead(s) under frozen-upstream") {
		t.Errorf("want the per-label summary naming 2 held beads:\n%s", out)
	}
	for _, want := range []string{"by coordinator", "why: the operator froze all work on it"} {
		if !strings.Contains(out, want) {
			t.Errorf("the summary must carry the freeze's own clause (%q):\n%s", want, out)
		}
	}
	// NOT frozen, and the proof is that they got past the gate to routing.
	for _, id := range []string{"f-grand", "f-block"} {
		if !strings.Contains(out, id) {
			t.Errorf("%s is not frozen (two hops / a blocks edge) and must reach routing:\n%s", id, out)
		}
	}
	// And the frozen two reached nothing: D5 is one line per label per pass,
	// "not one per bead", so a pass over 173 frozen beads writes one line.
	for _, id := range []string{"f-label", "f-child"} {
		if strings.Contains(out, id) {
			t.Errorf("%s is frozen and must cost no line of its own (D5):\n%s", id, out)
		}
	}
}

// The predicate under the API the other callers use, with no fire pass around
// it — the same table read as the three-valued answer FrozenBy actually
// returns, because the arm above can only see held-or-not and the label and
// the parent are what every refusal and every count is built out of.
func TestFrozenByNamesTheLabelAndTheParentItCameFrom(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	d := newTestDispatcher(t, b)
	frozen(t, b.App, "coordinator", "frozen-upstream", "why not")
	dir, _ := freezeQueue(t, b.App)
	s := NewFreezeScope(b.App, d.Bd)
	if !s.InForce() {
		t.Fatal("a freeze was written and the scope does not see it")
	}
	for _, c := range []struct {
		id, labels, wantLabel, wantVia string
		wantHeld                       bool
	}{
		{id: "f-label", labels: "frozen-upstream", wantLabel: "frozen-upstream", wantVia: "", wantHeld: true},
		{id: "f-child", wantLabel: "frozen-upstream", wantVia: "f-label", wantHeld: true},
		{id: "f-grand", wantHeld: false},
		{id: "f-block", wantHeld: false},
	} {
		var labels []string
		if c.labels != "" {
			labels = []string{c.labels}
		}
		label, via, held := s.FrozenBy(dir, c.id, labels)
		if label != c.wantLabel || via != c.wantVia || held != c.wantHeld {
			t.Errorf("FrozenBy(%s) = (%q, %q, %v), want (%q, %q, %v)",
				c.id, label, via, held, c.wantLabel, c.wantVia, c.wantHeld)
		}
	}
}

// ─── no freeze in force costs nothing ────────────────────────────────────────

// D5's last sentence: "with no freeze in force it costs nothing". The lineage
// read is the only cost the gate has, and this arm reads bd's own call log to
// say it was never made — not the output, which would be green over a read
// that happened and found nothing.
//
// MUTATION: build the graph eagerly in freezeView (drop the InForce guard at
// the head of FrozenBy) and `list --all` appears in the log, reddening this.
func TestNoFreezeInForceMakesNoLineageRead(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	// No freeze written: state/freeze does not exist, which D1 says means
	// nothing is frozen.
	_, beads := freezeQueue(t, b.App)

	if _, _, _, err := d.fireLoop(beads, "", 0, LaunchShare{}, map[string]string{}, map[string]int{}); err != nil {
		t.Fatal(err)
	}
	if calls := bdCalls(t, fake); strings.Contains(calls, "list --all") {
		t.Errorf("no freeze is in force, so the pass must make no lineage read:\n%s", calls)
	}
	out := dispatcherOut(d)
	for _, id := range []string{"f-label", "f-child", "f-grand", "f-block"} {
		if !strings.Contains(out, id) {
			t.Errorf("with nothing frozen every bead must reach routing; %s did not:\n%s", id, out)
		}
	}
	if strings.Contains(out, "frozen:") {
		t.Errorf("nothing is frozen and the pass must say nothing about a freeze:\n%s", out)
	}
}

// The other half of "once per pass": a freeze IS in force, four beads are
// walked, and the lineage read happens exactly once for the store — not once
// per bead, which at 0.32s a read is the difference between a gate and an
// outage.
func TestTheLineageReadIsMadeOncePerStorePerPass(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	frozen(t, b.App, "coordinator", "frozen-upstream", "why not")
	_, beads := freezeQueue(t, b.App)

	if _, _, _, err := d.fireLoop(beads, "", 0, LaunchShare{}, map[string]string{}, map[string]int{}); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(bdCalls(t, fake), "list --all"); n != 1 {
		t.Errorf("lineage reads = %d, want exactly 1 for one store in one pass:\n%s", n, bdCalls(t, fake))
	}
}

// ─── a frozen bead charges no budget class ───────────────────────────────────

// ADR 0011 §5 meets ADR 0102 D5: the gate sits ABOVE the class deferral, so a
// bead the shop is not allowed to hire for does not spend — or even defer
// against — the allotment of the class it would have been hired under.
//
// The share is armed with a zero allotment for the frozen bead's class, which
// is the reading that makes the ordering visible: below the gate, classRoom
// returns 0, the bead is DEFERRED, `held.share` counts it, and the pass prints
// the "launch share: the code class spent its 0 attempt(s)" line about a bead
// nobody may touch.
//
// MUTATION: move the freeze block below the `inShare := sh.In(is.Labels)`
// deferral and that line appears, reddening this.
func TestAFrozenBeadChargesNoBudgetClass(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	d := newTestDispatcher(t, b)
	frozen(t, b.App, "coordinator", "frozen-upstream", "why not")
	dir := t.TempDir()
	freezeLineage(t, dir, `[{"id":"f-label","labels":["frozen-upstream","code"],"dependencies":[]}]`)
	beads := []RepoIssue{{BdIssue: BdIssue{ID: "f-label", Title: "frozen, and in the share's class", Labels: []string{"frozen-upstream", "code"}}, Dir: dir}}
	sh := LaunchShare{Label: "code", Share: 0, Remainder: 2, Configured: true}

	_, _, spend, err := d.fireLoop(beads, "", 0, sh, map[string]string{}, map[string]int{})
	if err != nil {
		t.Fatal(err)
	}
	if spend.total() != 0 {
		t.Errorf("a frozen bead made %d attempt(s); it must make none", spend.total())
	}
	out := dispatcherOut(d)
	if strings.Contains(out, "launch share:") {
		t.Errorf("a frozen bead must not be deferred against its class's allotment:\n%s", out)
	}
	if !strings.Contains(out, "frozen: 1 bead(s) under frozen-upstream") {
		t.Errorf("want the summary for the one held bead:\n%s", out)
	}
}

// ─── a lineage this pass cannot resolve HOLDS the bead ───────────────────────

// D3's SKIP: "if a parent cannot be read for one pass, the bead is held for
// that pass with a skip line". Self-healing in ADR 0029 §3's sense — nothing
// is written, nothing latches, the next pass reads the store again.
//
// Two of the three unresolved readings are here, because they are the two a
// fixture can tell apart: a named parent the read did not hold, and the bead's
// OWN row missing from a read that otherwise worked. The third — the store's
// read failing outright — is the arm below.
//
// MUTATION: make either unresolved case fall through to "not frozen" and the
// held bead reaches routing, which reds the absence assertions.
func TestFreezeHoldsABeadWhoseLineageThisPassCannotResolve(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	d := newTestDispatcher(t, b)
	frozen(t, b.App, "coordinator", "frozen-upstream", "why not")
	dir := t.TempDir()
	// f-orphan names a parent the listing does not hold; f-missing is not in
	// the listing at all. f-clean is the control: present, parentless, and
	// therefore launchable.
	freezeLineage(t, dir, `[
	  {"id":"f-orphan","labels":["nolane"],"dependencies":[{"issue_id":"f-orphan","depends_on_id":"f-gone","type":"discovered-from"}]},
	  {"id":"f-clean","labels":["nolane"],"dependencies":[]}
	]`)
	beads := []RepoIssue{
		{BdIssue: BdIssue{ID: "f-orphan", Title: "parent not in the read", Labels: []string{"nolane"}}, Dir: dir},
		{BdIssue: BdIssue{ID: "f-missing", Title: "own row not in the read", Labels: []string{"nolane"}}, Dir: dir},
		{BdIssue: BdIssue{ID: "f-clean", Title: "resolved, no parent", Labels: []string{"nolane"}}, Dir: dir},
	}
	if _, _, _, err := d.fireLoop(beads, "", 0, LaunchShare{}, map[string]string{}, map[string]int{}); err != nil {
		t.Fatal(err)
	}
	out := dispatcherOut(d)

	// An unresolved lineage is a FAULT and not a decision, so unlike a frozen
	// bead it names itself — a reader has to be able to go look the id up.
	if !strings.Contains(out, "f-orphan") || !strings.Contains(out, "f-gone is not in this pass's lineage read") {
		t.Errorf("f-orphan's held line must name the parent that did not resolve:\n%s", out)
	}
	if !strings.Contains(out, "f-missing is not in this pass's lineage read") {
		t.Errorf("f-missing's own row is absent and it must be held, naming itself:\n%s", out)
	}
	// Held, not latched, and said so — the sentence is the whole difference
	// between this and a stop.
	if !strings.Contains(out, "held for this pass only") {
		t.Errorf("the held line must say it is this pass only (ADR 0029 §3 SKIP):\n%s", out)
	}
	// Neither was CLAIMED or routed: held is held.
	for _, id := range []string{"f-orphan", "f-missing"} {
		if strings.Contains(out, id+" unroutable") {
			t.Errorf("%s was held and must not have reached routing:\n%s", id, out)
		}
	}
	if !strings.Contains(out, "f-clean") {
		t.Errorf("f-clean resolves and carries nothing frozen — it must reach routing:\n%s", out)
	}
	// Nothing was frozen BY A LABEL, so the per-label summary reads zero and
	// still prints: a freeze in force is a standing stop and a pass that said
	// nothing about it reads as "the freeze is off".
	if !strings.Contains(out, "frozen: 0 bead(s) under frozen-upstream") {
		t.Errorf("a freeze that held nothing by label must still report itself:\n%s", out)
	}
}

// The store's whole read failing, which is the expensive half and the one
// worth being explicit about: every bead from that store is held, and it is
// ONE line for the store rather than one per bead, because on a 173-bead
// queue the per-bead form is the wall this report exists to avoid.
//
// Holding rather than dispatching is the deliberate choice: while a freeze is
// in force posse cannot tell which beads are in its scope without this read,
// and dispatching is how ADR 0102's Context happened — a seat-hour on frozen
// work. The cost is one pass and it is bounded by a freeze being set at all.
func TestAStoreWhoseLineageWillNotReadHoldsItsWholeQueueForOnePass(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	d := newTestDispatcher(t, b)
	frozen(t, b.App, "coordinator", "frozen-upstream", "why not")
	dir := t.TempDir()
	// The fake's `list` failure, as a locked database reads in the wild.
	if err := os.WriteFile(filepath.Join(dir, "fake-list-fail"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	beads := []RepoIssue{
		{BdIssue: BdIssue{ID: "f-one", Title: "one", Labels: []string{"nolane"}}, Dir: dir},
		{BdIssue: BdIssue{ID: "f-two", Title: "two", Labels: []string{"nolane"}}, Dir: dir},
	}
	if _, _, _, err := d.fireLoop(beads, "", 0, LaunchShare{}, map[string]string{}, map[string]int{}); err != nil {
		t.Fatal(err)
	}
	out := dispatcherOut(d)
	if !strings.Contains(out, "lineage could not be read") || !strings.Contains(out, "2 bead(s) held for this pass only") {
		t.Errorf("an unreadable store must hold its queue in one line naming the count:\n%s", out)
	}
	if strings.Contains(out, "f-one") || strings.Contains(out, "f-two") {
		t.Errorf("the unreadable-store report is one line for the store, not one per bead:\n%s", out)
	}
	if !strings.Contains(out, "the next pass reads it again") {
		t.Errorf("the hold must say it is not latched:\n%s", out)
	}
}

// ─── the cockpit's `d` refuses ───────────────────────────────────────────────

// D5's second call site. `d` is a key somebody pressed on purpose, so it
// REFUSES and names the freeze rather than going quiet — PAUSE's own reason
// at the same door: a stop the operator can walk around by pressing a key is
// not a stop.
func TestLaunchBeadRefusesAFrozenBeadAndNamesTheFreeze(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	d := newTestDispatcher(t, b)
	os.MkdirAll(b.App.AgentsDir, 0o755)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "ranger.md"),
		[]byte("---\nname: ranger\nlabels: [nolane]\n---\nYou are ranger.\n"), 0o644)
	frozen(t, b.App, "coordinator", "frozen-upstream", "the operator froze all work on it")
	dir, beads := freezeQueue(t, b.App)
	os.WriteFile(b.App.ConfigPath, []byte("beads:\n  - "+dir+"\n"), 0o644)

	// Labelled itself.
	_, err := d.LaunchBead(beads[0])
	if err == nil || !strings.Contains(err.Error(), "carries the frozen label frozen-upstream") {
		t.Errorf("`d` on a labelled bead: %v", err)
	}
	if err != nil && !strings.Contains(err.Error(), "the operator froze all work on it") {
		t.Errorf("the refusal must carry the why somebody typed: %v", err)
	}
	if err != nil && !strings.Contains(err.Error(), "posse thaw frozen-upstream") {
		t.Errorf("the refusal must name the undo: %v", err)
	}
	// Inherited one hop — and the refusal says which parent, because "this is
	// frozen" about a bead carrying no freeze label is unanswerable otherwise.
	_, err = d.LaunchBead(beads[1])
	if err == nil || !strings.Contains(err.Error(), "discovered-from f-label") {
		t.Errorf("`d` on a bead one hop out: %v", err)
	}
	// Two hops is not frozen, so `d` gets past the gate and fails (or
	// succeeds) on its own merits — what it must NOT do is mention a freeze.
	if _, err := d.LaunchBead(beads[2]); err != nil && strings.Contains(err.Error(), "frozen") {
		t.Errorf("two hops out is not frozen and `d` must not refuse for a freeze: %v", err)
	}
}

// And with nothing frozen the cockpit path makes no lineage read either — the
// same claim as the fire loop's, at the door that has no pass around it to
// amortise anything.
func TestLaunchBeadMakesNoLineageReadWithNoFreezeInForce(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	_, beads := freezeQueue(t, b.App)
	_, _ = d.LaunchBead(beads[1])
	if calls := bdCalls(t, fake); strings.Contains(calls, "list --all") {
		t.Errorf("nothing is frozen, so `d` must make no lineage read:\n%s", calls)
	}
}

// ─── D1's deferred count ─────────────────────────────────────────────────────

// The count bare `posse freeze` prints, which D1 asked for and the store slice
// (ranger-base-miei8) deferred to this bead because it IS this predicate.
// Asked of the predicate rather than re-derived, so the number the listing
// shows and the number dispatch holds to cannot disagree.
func TestFreezeOpenCountsIsTheOneHopPredicateOverTheOpenBeads(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	d := newTestDispatcher(t, b)
	frozen(t, b.App, "coordinator", "frozen-upstream", "why not")
	dir, _ := freezeQueue(t, b.App)
	// freezeQueue's four rows ARE the open list here: the fake serves the
	// open listing from the same file, which is what a real store does too —
	// one `bd list` with and without `--all`.
	counts, ok := FreezeOpenCounts(b.App, d.Bd, []string{dir})
	if !ok {
		t.Fatalf("the store read fine and the count must be usable: %+v", counts)
	}
	if counts["frozen-upstream"] != 2 {
		t.Errorf("open beads held under frozen-upstream = %d, want 2 (the labelled one and the one hop out)", counts["frozen-upstream"])
	}

	// A store that will not read makes the count UNKNOWN, not zero: a count
	// over a store that did not answer is an undercount dressed as a number,
	// and FreezeListLines' contract is to print the freeze without one.
	bad := t.TempDir()
	if err := os.WriteFile(filepath.Join(bad, "fake-list-fail"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, ok := FreezeOpenCounts(b.App, d.Bd, []string{dir, bad}); ok {
		t.Error("a store that could not be read must make the count unusable, not short")
	}

	// And with nothing frozen there is nothing to count and no read to make.
	a2 := hermetic(t, NewAppAt(t.TempDir()))
	if _, ok := FreezeOpenCounts(a2, d.Bd, []string{dir}); ok {
		t.Error("no freeze in force: there is no count to report")
	}
}
