//go:build posse_arm3

package posse

// verify-after GROUPED BY SCOPE — ADR 0102 D6b, bead ranger-base-ela93. Arm 3
// beside verifyafterfreeze_test.go, whose helpers these arms borrow and whose
// subject this generalises: D4 partitions the batch by the FROZEN labels a
// close carries, D6b by its SCOPE labels, of which the frozen ones are a
// subset. So D4's arms are the special case and stay exactly as they were,
// and these are the ones that hold with no freeze in force at all.
//
// THE BEAD'S "done when" IS THREE SENTENCES and they are the three headings:
// a batch of closes from two repositories splits into two verify beads each
// carrying its own repo label, a batch with no scope labels files exactly
// what it files today, and D4's frozen split still passes (that last is the
// freeze file's own arms, run unchanged).
//
// WHY THIS IS NOT MERELY TIDY. A verify bead filed BEFORE a freeze is armed
// carries no repo label, so when the freeze goes on, D3's one hop reaches
// that bead through its closes but the finding filed FROM it is two hops from
// the only labelled bead in the lineage — and D3 is one hop, which is a
// measurement. That is ADR 0102's Context exactly: frozen close → verify bead
// → finding → a seat hired onto frozen work. MEASURED 2026-12-26 (ADR 0102
// D6): 6 of the 12 open beads carrying no repo label were verify beads.
//
// THE DISCRIMINATOR IS THE CREATE ARGV, as it is in the freeze file: at
// `verify_batch: N` over 2N closes the FILED COUNT is 2 whether the batches
// are grouped or interleaved, so what grouping decides is which closes share
// a bead and which label list goes on it, and both of those are in
// bd-calls.log.
//
// THE FIXTURE LABELS are `posse`, this repository's own, and
// `some-other-repo`, a made-up name: this tree is public and the crew's other
// repositories are not (AGENTS.md, "a finding in ANOTHER repository"), which
// is the same choice repolabelfilers_test.go made for D6a.

import (
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// vaScopeRepos is the fixture every end-to-end arm here shares: four closes
// from two repositories, INTERLEAVED in close order, at `verify_batch: 2`.
//
// Interleaved is the whole of it. Grouped, that is two full batches each
// holding one repository's closes; ungrouped it is also two batches — which
// is why the count is nobody's assertion — but they are `p-1, o-1` and
// `p-2, o-2`, and neither could carry a repo label honestly, which is D4's
// own argument at the wider key.
func vaScopeRepos(t *testing.T, a *App, cfg ...string) string {
	t.Helper()
	t0 := time.Now().Add(-3 * time.Hour)
	repo := vaRepo(t, a, vaList(
		vaClosedLabelled("p-1", t0, "posse"),
		vaClosedLabelled("o-1", t0.Add(time.Minute), "some-other-repo"),
		vaClosedLabelled("p-2", t0.Add(2*time.Minute), "posse"),
		vaClosedLabelled("o-2", t0.Add(3*time.Minute), "some-other-repo"),
	), append([]string{"verify_batch: 2"}, cfg...)...)
	writeVerifyWatermark(a.verifyWatermarkPath(repo), t0.Add(-time.Hour))
	return repo
}

// ─── two repositories split, each bead carrying its own repo label ──────────

// The bead's first sentence, WITH NO FREEZE IN FORCE — which is the shape D4
// cannot reach at all, and the shape nearly every pass of this rule runs in.
//
// MUTATION: drop `Scope` from verifyRoundGroup.Key and the batches become the
// interleaved pair, which reds both id assertions; drop `g.Carry()`'s Scope
// (or the labelsWith call in fileVerifyBead) and the two label assertions red
// alone.
func TestVerifyAfterSplitsABatchByRepoLabelWithNoFreezeInForce(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	a := b.App
	vaScopeRepos(t, a)

	n, out, errs := vaRun(t, a, testBd(t))
	if n != 2 {
		t.Fatalf("filed %d verify beads for 2+2 closes from two repos at verify_batch: 2, want 2 (stderr: %s)", n, errs)
	}
	calls := bdCalls(t, fake)
	for _, want := range []string{
		"create verify 2 closes: p-1, p-2",
		"create verify 2 closes: o-1, o-2",
		vaLabelArg("qa", "posse"),
		vaLabelArg("qa", "some-other-repo"),
	} {
		if !strings.Contains(calls, want) {
			t.Errorf("want %q — each repository earns its own bead carrying its own label (ADR 0102 D6b):\n%s", want, calls)
		}
	}
	for _, never := range []string{"p-1, o-1", "p-2, o-2", "o-1, p-2"} {
		if strings.Contains(calls, never) {
			t.Errorf("the batch %q mixes two repositories' closes:\n%s", never, calls)
		}
	}
	// NO BEAD CARRIES BOTH, which is the honesty half: a bead labelled for
	// two repositories is frozen by a freeze on either, and a finding from it
	// inherits a stop that does not name its work.
	if strings.Contains(calls, "posse,some-other-repo") || strings.Contains(calls, "some-other-repo,posse") {
		t.Errorf("one verify bead carries both repositories' labels:\n%s", calls)
	}
	// AND THE FREEZE VOCABULARY IS ABSENT. D6b is not a freeze: nothing is
	// held, nothing is under a stop, and a pass that says "frozen" over a
	// shop with no freeze file is a pass that has learnt the wrong lesson
	// from D4.
	for _, probe := range []string{"frozen", "scoped to"} {
		if strings.Contains(out, probe) {
			t.Errorf("a pass that filed every group must say nothing about a stop or a scope (%q):\n%s", probe, out)
		}
	}
}

// The same split under a FREEZE armed on one of those repo labels: D4 and D6b
// have to agree about the groups, not each produce one.
//
// `posse freeze posse` is a freeze on a label this very shop files beads
// with, which is the live case the ADR's Consequences call a one-time job —
// so the alpha group is frozen AND scoped, and the other repository's group
// is neither. The two keys render the same partition, so the filed count is
// still 2: if Scope and Frozen disagreed about a close, this would be 3 or 4.
func TestVerifyAfterUnderAFreezeOnARepoLabelSplitsOnceNotTwice(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	a := b.App
	vaFrozen(t, a, "posse", "the operator froze this repository's work")
	vaScopeRepos(t, a)

	n, out, errs := vaRun(t, a, testBd(t))
	if n != 2 {
		t.Fatalf("filed %d, want 2 — the scope key and the frozen key are the same partition here (stderr: %s)", n, errs)
	}
	calls := bdCalls(t, fake)
	for _, want := range []string{
		"create verify 2 closes: p-1, p-2",
		"create verify 2 closes: o-1, o-2",
		vaLabelArg("qa", "posse"),
		vaLabelArg("qa", "some-other-repo"),
	} {
		if !strings.Contains(calls, want) {
			t.Errorf("want %q:\n%s", want, calls)
		}
	}
	// The frozen group's lines say so, and the unfrozen repository's do not:
	// the stop is what a reader has to see, and seeing it on the wrong
	// repository's close is the leak read backwards.
	if !vaLineWith(out, "p-1", "verify filed:", "frozen: posse (ADR 0102 D4") {
		t.Errorf("p-1's filed line must name the freeze its verify bead carries:\n%s", out)
	}
	if got := strings.Count(out, "frozen: posse"); got != 2 {
		t.Errorf("the frozen clause belongs on each frozen close's filed line (2), got %d:\n%s", got, out)
	}
	for _, line := range strings.Split(out, "\n") {
		if (strings.Contains(line, "o-1") || strings.Contains(line, "o-2")) && strings.Contains(line, "frozen") {
			t.Errorf("an unfrozen repository's close must say nothing about the freeze: %q", line)
		}
	}
}

// ─── a routing label is never copied, and a close with none files as before ─

// The complement is the predicate (ADR 0103 D2 read the other way round), so
// the arm that matters is a close carrying one label from EVERY registered
// arm: copying `code` onto the verify bead would move it to the developer
// lane, and copying a `tier_by_label:` key would change the model the
// verifier is hired at.
//
// The second row is the bead's own second sentence: a close with nothing but
// routing labels files the bare `-l qa` this rule has always filed, and the
// batch is one group.
func TestTheVerifyBeadCopiesNoRoutingLabelFromTheClosesItAnswers(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name  string
		extra []string
		want  string
	}{
		{"a repo label travels and nothing else does", []string{"posse"}, vaLabelArg("qa", "posse")},
		{"a close with no scope label files what it always did", nil, vaLabelArg("qa")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			b, fake := newTestBackend(t)
			a := b.App
			// One label per registered arm, planted on the close:
			//   code          static (MergeBlockedLabel, and a verify label)
			//   doc           config (this instance's tier_by_label key)
			//   orchestration roster (the fixture PID's own lane)
			labels := append([]string{"doc", "orchestration"}, tc.extra...)
			t0 := time.Now().Add(-3 * time.Hour)
			repo := vaRepo(t, a, vaList(vaClosedLabelled("a-1", t0, labels...)),
				"tier_by_label:", "  doc: strong")
			writePersona(t, a, "ranger", "[orchestration]")
			writeVerifyWatermark(a.verifyWatermarkPath(repo), t0.Add(-time.Hour))

			if n, _, errs := vaRun(t, a, testBd(t)); n != 1 {
				t.Fatalf("filed %d, want 1 (stderr: %s)", n, errs)
			}
			calls := bdCalls(t, fake)
			if !strings.Contains(calls, tc.want) {
				t.Errorf("create argv labels are not %q:\n%s", tc.want, calls)
			}
			for _, routed := range []string{"doc", "orchestration"} {
				if strings.Contains(calls, vaLabelArg("qa", routed)) || strings.Contains(calls, ","+routed+",") {
					t.Errorf("the routed label %q was copied onto the verify bead — it would move the bead to another lane or change its tier:\n%s", routed, calls)
				}
			}
			// `code` is the close's own lane and the configured verify
			// label, so a copy of it is the misroute with the shortest fuse.
			if strings.Contains(calls, vaLabelArg("qa", "code")) {
				t.Errorf("the verify bead was filed into the developer lane:\n%s", calls)
			}
		})
	}
}

// Two closes carrying the SAME labels in opposite orders are one group and
// one bead, and that bead's label list is the sorted set — because the set is
// what a group is, and bd's listing order is not a decision anyone made.
//
// MUTATION: drop the sort from BeadLabels.ScopeSet and this is two beads of
// one close each, with two label lists that are the same set.
func TestVerifyAfterGroupsByTheScopeSetWhateverOrderTheCloseCarriesIt(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	a := b.App
	t0 := time.Now().Add(-3 * time.Hour)
	repo := vaRepo(t, a, vaList(
		vaClosedLabelled("s-1", t0, "some-other-repo", "posse"),
		vaClosedLabelled("s-2", t0.Add(time.Minute), "posse", "some-other-repo"),
	), "verify_batch: 2")
	writeVerifyWatermark(a.verifyWatermarkPath(repo), t0.Add(-time.Hour))

	n, _, errs := vaRun(t, a, testBd(t))
	if n != 1 {
		t.Fatalf("filed %d verify beads for two closes carrying one set in two orders, want 1 (stderr: %s)", n, errs)
	}
	calls := bdCalls(t, fake)
	if !strings.Contains(calls, "create verify 2 closes: s-1, s-2") {
		t.Errorf("the two closes must share one bead:\n%s", calls)
	}
	if !strings.Contains(calls, vaLabelArg("qa", "posse", "some-other-repo")) {
		t.Errorf("the label set must render sorted, whatever order the close carried it:\n%s", calls)
	}
}

// ─── a held partial batch says which scope it is ────────────────────────────

// Each group holds its own tail (DefaultVerifyBatchAge), so with D6b a store
// serving two repositories prints two hold lines — and without the scope note
// they are the same line twice, which is a reader being told nothing by being
// told it twice. verifyFrozenNote exists for exactly this reason at the
// narrower key, and one beads store serving several repositories is the live
// shape: ADR 0102's incident had 173 in-scope beads in one store and one Dir.
func TestVerifyAfterNamesTheScopeOnAHeldPartialBatch(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	a := b.App
	t0 := time.Now().Add(-10 * time.Minute)
	repo := vaRepo(t, a, vaList(
		vaClosedLabelled("p-1", t0, "posse"),
		vaClosedLabelled("o-1", t0.Add(time.Minute), "some-other-repo"),
	), "verify_batch: 3", "verify_batch_age: 24h")
	writeVerifyWatermark(a.verifyWatermarkPath(repo), t0.Add(-time.Hour))

	n, out, errs := vaRun(t, a, testBd(t))
	if n != 0 {
		t.Fatalf("filed %d, want 0 — both groups are partial and inside verify_batch_age (stderr: %s)", n, errs)
	}
	if got := strings.Count(out, "close(s) held for a verify batch of 3"); got != 2 {
		t.Errorf("want one hold line per group (2), got %d:\n%s", got, out)
	}
	for _, want := range []string{", each scoped to posse", ", each scoped to some-other-repo"} {
		if !strings.Contains(out, want) {
			t.Errorf("a held group must name its scope (%q):\n%s", want, out)
		}
	}
	// Nothing is frozen, so the frozen clause is absent from both lines —
	// the scope note is not a second spelling of the stop.
	if strings.Contains(out, "frozen") {
		t.Errorf("a hold line under no freeze must not say a stop is in force:\n%s", out)
	}
}

// A group whose scope set is EXACTLY its frozen set reads as it read before
// D6b: the frozen clause already names those labels, so the scope note names
// the residue and the residue is empty. This is what keeps D4's own hold-line
// arm (TestVerifyAfterNamesTheFreezeOnAHeldPartialBatch) byte for byte true,
// and it is the one reading that would otherwise say one label twice.
func TestAHeldFrozenGroupDoesNotNameItsScopeTwice(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	a := b.App
	vaFrozen(t, a, "posse", "the operator froze this repository's work")
	t0 := time.Now().Add(-10 * time.Minute)
	repo := vaRepo(t, a, vaList(vaClosedLabelled("p-1", t0, "posse")),
		"verify_batch: 3", "verify_batch_age: 24h")
	writeVerifyWatermark(a.verifyWatermarkPath(repo), t0.Add(-time.Hour))

	n, out, errs := vaRun(t, a, testBd(t))
	if n != 0 {
		t.Fatalf("filed %d, want 0 (stderr: %s)", n, errs)
	}
	if !strings.Contains(out, "each frozen under posse") {
		t.Errorf("the hold line must still name the freeze:\n%s", out)
	}
	if strings.Contains(out, "scoped to") {
		t.Errorf("the scope note must name only what the frozen clause does not:\n%s", out)
	}
	// A SECOND label the stop does not cover IS named, so the residue is a
	// residue and not a switch that turns the note off whenever a freeze is
	// in force.
	b2, _ := newTestBackend(t)
	a2 := b2.App
	vaFrozen(t, a2, "posse", "the operator froze this repository's work")
	repo2 := vaRepo(t, a2, vaList(vaClosedLabelled("p-2", t0, "posse", "some-other-repo")),
		"verify_batch: 3", "verify_batch_age: 24h")
	writeVerifyWatermark(a2.verifyWatermarkPath(repo2), t0.Add(-time.Hour))
	if _, out2, _ := vaRun(t, a2, testBd(t)); !strings.Contains(out2, ", each scoped to some-other-repo, each frozen under posse") {
		t.Errorf("a group under one stop and two scopes must name both, the stop last:\n%s", out2)
	}
}

// ─── the partition itself ───────────────────────────────────────────────────

// verifyRoundGroups over the scope key with no sweep around it — the
// companion of TestVerifyRoundGroupsPartitionsByRoundAndFrozenSet, and the
// one place the "a routed label is not part of the key" claim can be read as
// an identity rather than inferred from a filed count.
//
// THE LAST TWO ROWS ARE WHY Frozen IS STILL HALF THE KEY. `debt` is a static
// Route, so Scope drops it — and a freeze written PAST `posse freeze`'s
// refusal (vaFrozenByHand, which is how that file reaches the same case) is
// then a frozen label that is not a scope label. Keying on the scope set
// ALONE would put `p-debt` in the same group as `p-plain`, and the bead filed
// for that group could not carry `debt` honestly: D6b would have narrowed
// D4. MUTATION: drop Frozen from Key() and those two rows become one group.
func TestVerifyRoundGroupsPartitionsByScopeSetAndKeepsTheFrozenSet(t *testing.T) {
	t.Parallel()
	a := NewAppAt(t.TempDir())
	if err := os.WriteFile(a.ConfigPath, []byte("tier_by_label:\n  doc: strong\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writePersona(t, a, "ranger", "[orchestration]")
	vaFrozenByHand(t, a, ClassDebt)
	scope := NewFreezeScope(a, Bd{})

	cands := []BdIssue{
		// Nothing but routed labels: one arm each, and the group is the
		// unscoped one the function gave before D6b existed.
		{ID: "p-0", Labels: []string{"code"}},
		{ID: "p-0b", Labels: []string{"code", "doc", "orchestration"}},
		// One repo label, in two orders and with a stray blank — one group.
		{ID: "p-x", Labels: []string{"code", "posse"}},
		{ID: "p-xb", Labels: []string{"posse", "", "code"}},
		// Two, in opposite orders — one group, and not the same one.
		{ID: "p-xy", Labels: []string{"code", "posse", "some-other-repo"}},
		{ID: "p-yx", Labels: []string{"some-other-repo", "code", "posse"}},
		// The same repo label one round deep: the rounds half still splits.
		{ID: "p-r1x", Labels: []string{"code", "posse"}},
		// And the frozen-but-routed case, beside a close that carries
		// neither: both have an empty scope set and only Frozen tells them
		// apart.
		{ID: "p-plain", Labels: []string{"code"}},
		{ID: "p-debt", Labels: []string{"code", ClassDebt}},
	}
	pending := []int{0, 1, 2, 3, 4, 5, 6, 7, 8}
	chain := map[string][]verifyChainHop{"p-r1x": {{Verify: "q-1", Source: "s-1", Sources: 1}}}

	want := []struct {
		round         int
		scope, frozen string
		ids           string
	}{
		{0, "", "", "p-0 p-0b p-plain"},
		{0, "", ClassDebt, "p-debt"},
		{0, "posse", "", "p-x p-xb"},
		{0, "posse,some-other-repo", "", "p-xy p-yx"},
		{1, "posse", "", "p-r1x"},
	}
	got := verifyRoundGroups(a, cands, pending, chain, scope)
	if len(got) != len(want) {
		t.Fatalf("got %d groups, want %d: %s", len(got), len(want), vaScopeDump(cands, got))
	}
	for i, w := range want {
		var ids []string
		for _, p := range got[i].Pending {
			ids = append(ids, cands[p].ID)
		}
		if got[i].Round != w.round ||
			strings.Join(got[i].Scope, ",") != w.scope ||
			strings.Join(got[i].Frozen, ",") != w.frozen ||
			strings.Join(ids, " ") != w.ids {
			t.Errorf("group %d = {round %d, scope %q, frozen %q, %v}, want {round %d, scope %q, frozen %q, %s}",
				i, got[i].Round, strings.Join(got[i].Scope, ","), strings.Join(got[i].Frozen, ","), ids,
				w.round, w.scope, w.frozen, w.ids)
		}
	}

	// Carry is what the bead gets: the scope set, then a frozen label the
	// scope set does not already hold — so the ordinary group's list is
	// ScopeSet's and the routed-and-frozen one still carries its stop.
	for i, wantCarry := range []string{"", ClassDebt, "posse", "posse,some-other-repo", "posse"} {
		if got := strings.Join(got[i].Carry(), ","); got != wantCarry {
			t.Errorf("group %d Carry() = %q, want %q", i, got, wantCarry)
		}
	}
}

// vaScopeDump is vaGroupDump with the scope set in it, for the fatal that
// fires when the group COUNT is wrong and the per-group loop cannot run.
func vaScopeDump(cands []BdIssue, gs []verifyRoundGroup) string {
	var b strings.Builder
	for _, g := range gs {
		var ids []string
		for _, p := range g.Pending {
			ids = append(ids, cands[p].ID)
		}
		fmt.Fprintf(&b, "{round %d scope %q frozen %q: %s} ",
			g.Round, strings.Join(g.Scope, ","), strings.Join(g.Frozen, ","), strings.Join(ids, " "))
	}
	return b.String()
}
