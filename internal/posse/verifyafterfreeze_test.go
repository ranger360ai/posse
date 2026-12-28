//go:build posse_arm3

package posse

// verify-after UNDER A FREEZE — ADR 0102 D4, bead ranger-base-wpiwa. Arm 3,
// beside verifyafter_test.go, because every claim here is a claim about what
// one sweep files; the gate's own arms are arm 2 (freezegate_test.go) and the
// store slice's are freeze_test.go.
//
// The bead's "done when" is three sentences and they are the three headings
// below: a mixed batch splits into a frozen and an unfrozen bead, the frozen
// one carries the label, and an unfrozen pass files exactly what it files
// today.
//
// WHY THE SET AND NOT THE PREDICATE. D4 groups on the labels a close CARRIES,
// not on FrozenBy's one-hop answer, so FrozenLabels — the set form of the
// scope's single answer — is what these arms exercise and it is tested here
// rather than in arm 2: D4 is its only caller, and the arm-2 file's subject is
// the gate's three-valued predicate.
//
// THE DISCRIMINATOR IS THE CREATE ARGV, not the filed count. At
// `verify_batch: N` over 2N closes the count is 2 whether the batches are
// grouped or interleaved; what grouping decides is WHICH closes share a bead
// and which label list goes on it, and both of those are in bd-calls.log.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// vaFrozen writes a freeze the way `posse freeze` would.
//
// Not the arm-2 helper of the same job (freeze_test.go's `frozen`): a file
// with a build tag is absent from the arms it does not name, and arm 3 cannot
// see arm 2's.
func vaFrozen(t *testing.T, a *App, label, why string) {
	t.Helper()
	if _, err := WriteFreeze(a, "coordinator", label, why, time.Date(2026, 12, 26, 11, 30, 0, 0, time.UTC), os.Stderr); err != nil {
		t.Fatal(err)
	}
}

// vaFrozenByHand writes the same file WITHOUT WriteFreeze's two refusals, for
// the one arm whose subject is a freeze label that collides with a label
// verify-after puts on the bead itself. `posse freeze` refuses such a label
// when a PID routes it (D2), and that refusal is arm 2's; what this reaches is
// the dedupe in fileVerifyBead, which exists because "no PID carries it" is
// not the same promise as "it is not `qa` or `debt`".
func vaFrozenByHand(t *testing.T, a *App, label string) {
	t.Helper()
	if err := os.MkdirAll(FreezeDir(a), 0o755); err != nil {
		t.Fatal(err)
	}
	body := "by: coordinator\nat: 2026-12-26T11:30:00Z\nwhy: written past the token and routing refusals on purpose\n"
	if err := os.WriteFile(filepath.Join(FreezeDir(a), label+".yaml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// vaLabelArg is the create's label argument AS BD IS ASKED IT — one `-l`
// holding a comma-joined list (Bd.Create), followed by the next flag.
//
// The `--deps` suffix is what makes the list EXACT rather than a prefix: `-l
// qa` is a substring of `-l qa,frozen-upstream`, so an assertion that the
// unfrozen group's bead carries only `qa` cannot be written without naming
// where the list ends. Every verify bead carries `--deps` (one per close it
// covers), so it is always the next argument.
func vaLabelArg(labels ...string) string {
	return "-l " + strings.Join(labels, ",") + " --deps"
}

// vaLineWith reports whether some ONE line of out holds every want. The pass
// prints a line per close, so "this close's line says X" is a claim about one
// line and not about the output — and the ids are padded to a column width,
// which an assertion that spelled the whole line would have to count.
func vaLineWith(out string, want ...string) bool {
	for _, line := range strings.Split(out, "\n") {
		all := true
		for _, w := range want {
			if !strings.Contains(line, w) {
				all = false
				break
			}
		}
		if all {
			return true
		}
	}
	return false
}

// vaClosedLabelled is one closed bead carrying `code` plus whatever else —
// vaClosedClassed with no issue_type, which is the ordinary close every other
// arm in this file files for.
func vaClosedLabelled(id string, closedAt time.Time, labels ...string) string {
	return vaClosedClassed(id, closedAt, 1, "", append([]string{"code"}, labels...)...)
}

// ─── a mixed batch splits, and the frozen half carries the label ────────────

// The bead's first two sentences, as one sweep. Four closes INTERLEAVED in
// close order — unfrozen, frozen, unfrozen, frozen — at `verify_batch: 2`.
//
// Grouped, that is two full batches that each hold one group: `u-1, u-2` with
// the ordinary label list and `f-1, f-2` with the freeze label added. Not
// grouped, it is also two batches — which is why the count is not the
// assertion — but they are `u-1, f-1` and `u-2, f-2`, and neither could carry
// the label honestly: labelling it would freeze the unfrozen close's
// verification and not labelling it would break D3's one hop to the finding.
//
// MUTATION: drop `Frozen` from verifyRoundGroup.Key and the batches become
// the interleaved pair, which reds both id assertions; drop the append in
// fileVerifyBead and the label assertion reds alone.
func TestVerifyAfterSplitsAMixedBatchAndLabelsOnlyTheFrozenOne(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	a := b.App
	vaFrozen(t, a, "frozen-upstream", "the operator froze all work on it")
	t0 := time.Now().Add(-3 * time.Hour)
	repo := vaRepo(t, a, vaList(
		vaClosedLabelled("u-1", t0),
		vaClosedLabelled("f-1", t0.Add(time.Minute), "frozen-upstream"),
		vaClosedLabelled("u-2", t0.Add(2*time.Minute)),
		vaClosedLabelled("f-2", t0.Add(3*time.Minute), "frozen-upstream"),
	), "verify_batch: 2")
	writeVerifyWatermark(a.verifyWatermarkPath(repo), t0.Add(-time.Hour))

	n, out, errs := vaRun(t, a, testBd(t))
	if n != 2 {
		t.Fatalf("filed %d verify beads for 2 frozen + 2 unfrozen closes at verify_batch: 2, want 2 (stderr: %s)", n, errs)
	}
	calls := bdCalls(t, fake)
	for _, want := range []string{
		"create verify 2 closes: u-1, u-2",
		"create verify 2 closes: f-1, f-2",
	} {
		if !strings.Contains(calls, want) {
			t.Errorf("a batch must not mix a frozen close with an unfrozen one — want %q:\n%s", want, calls)
		}
	}
	for _, never := range []string{"u-1, f-1", "u-2, f-2", "f-1, u-2"} {
		if strings.Contains(calls, never) {
			t.Errorf("the batch %q mixes frozen with unfrozen (ADR 0102 D4):\n%s", never, calls)
		}
	}
	// The label, which is the whole point of the grouping: a finding filed
	// `discovered-from` this bead is then ONE hop from a frozen bead.
	if !strings.Contains(calls, vaLabelArg("qa", "frozen-upstream")) {
		t.Errorf("the verify bead for the frozen group must carry the freeze label (D4):\n%s", calls)
	}
	// And the unfrozen group's bead carries exactly what it always did. The
	// count is the assertion: one `-l qa` on its own, for u-1/u-2.
	if got := strings.Count(calls, vaLabelArg("qa")); got != 1 {
		t.Errorf("want exactly one bare `-l qa` create (the unfrozen group's), got %d:\n%s", got, calls)
	}
	// ROUTING IS UNCHANGED (D2): the freeze label is carried by no PID, so
	// the qa label and the verify assignee are untouched on both beads.
	if got := strings.Count(calls, "-l qa"); got != 2 {
		t.Errorf("both verify beads must carry the qa label, got %d creates with it:\n%s", got, calls)
	}
	// The pass SAYS which filing was frozen, on the lines it already wrote.
	if !vaLineWith(out, "f-1", "verify filed:", "frozen: frozen-upstream (ADR 0102 D4") {
		t.Errorf("f-1's filed line must name the freeze its verify bead carries:\n%s", out)
	}
	if got := strings.Count(out, "frozen: frozen-upstream"); got != 2 {
		t.Errorf("the frozen clause belongs on each frozen close's filed line (2), got %d:\n%s", got, out)
	}
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "u-1") || strings.Contains(line, "u-2") {
			if strings.Contains(line, "frozen") {
				t.Errorf("an unfrozen close's line must say nothing about a freeze: %q", line)
			}
		}
	}
}

// Two freezes, and the SET is what groups: a close under A, a close under B,
// and a close under both are three groups, not one and not two.
//
// Over-age closes at `verify_batch: 3`, so each group files short rather than
// waiting — without the grouping this is ONE create naming all three closes
// and carrying both labels, which is the stop applied to work it does not
// name.
//
// The label order is ReadFreezes' (sorted), not the bead's: `c-ab` carries
// them as `frz-b, frz-a` on purpose, and the create argv must still read
// `frz-a,frz-b` — two renderings of one shop cannot disagree about a group.
func TestVerifyAfterGroupsByTheSetOfFrozenLabelsNotByAnyOfThem(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	a := b.App
	vaFrozen(t, a, "frz-b", "the second stop")
	vaFrozen(t, a, "frz-a", "the first stop")
	t0 := time.Now().Add(-9 * time.Hour)
	repo := vaRepo(t, a, vaList(
		vaClosedLabelled("c-a", t0, "frz-a"),
		vaClosedLabelled("c-b", t0.Add(time.Minute), "frz-b"),
		vaClosedLabelled("c-ab", t0.Add(2*time.Minute), "frz-b", "frz-a"),
	), "verify_batch: 3", "verify_batch_age: 1h")
	writeVerifyWatermark(a.verifyWatermarkPath(repo), t0.Add(-time.Hour))

	n, _, errs := vaRun(t, a, testBd(t))
	if n != 3 {
		t.Fatalf("filed %d verify beads for three distinct freeze scopes, want 3 (stderr: %s)", n, errs)
	}
	calls := bdCalls(t, fake)
	for _, want := range []string{
		"create verify: gate shell c-a",
		"create verify: gate shell c-b",
		"create verify: gate shell c-ab",
		vaLabelArg("qa", "frz-a"),
		vaLabelArg("qa", "frz-b"),
		vaLabelArg("qa", "frz-a", "frz-b"),
	} {
		if !strings.Contains(calls, want) {
			t.Errorf("want %q — each freeze scope earns its own bead carrying its own set:\n%s", want, calls)
		}
	}
	if strings.Contains(calls, "create verify 3 closes") {
		t.Errorf("three freeze scopes were batched into one bead (ADR 0102 D4):\n%s", calls)
	}
	if strings.Contains(calls, vaLabelArg("qa", "frz-b", "frz-a")) {
		t.Errorf("the label set must render in ReadFreezes' order, not the bead's:\n%s", calls)
	}
}

// A close carrying the freeze label TWICE over — the freeze label is also a
// label verify-after puts on the bead itself — files one label, not two.
//
// `debt` is the case: a debt-classed close earns `-l qa,debt` from
// verifyClassFields, and a freeze on `debt` would otherwise append it again.
// `posse freeze debt` is refused when a PID routes `debt` (D2, arm 2), which
// is exactly why this is belt and braces and why the file is written by hand:
// "no PID carries it" is not the promise "it is not a label this rule adds".
func TestVerifyAfterDoesNotRepeatAFreezeLabelTheClassAlreadyAdded(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	a := b.App
	vaFrozenByHand(t, a, ClassDebt)
	t0 := time.Now().Add(-3 * time.Hour)
	repo := vaRepo(t, a, vaList(vaClosedClassed("d-1", t0, 1, "", "code", ClassDebt)))
	writeVerifyWatermark(a.verifyWatermarkPath(repo), t0.Add(-time.Hour))

	if n, _, errs := vaRun(t, a, testBd(t)); n != 1 {
		t.Fatalf("filed %d, want 1 (stderr: %s)", n, errs)
	}
	calls := bdCalls(t, fake)
	if !strings.Contains(calls, vaLabelArg("qa", ClassDebt)) || strings.Contains(calls, "debt,debt") {
		t.Errorf("want `-l qa,debt` once and never twice:\n%s", calls)
	}
}

// ─── a held partial batch says which group it is ────────────────────────────

// Each group holds its own tail (DefaultVerifyBatchAge), so a mixed pass
// prints two hold lines for one repo — and without the freeze note they are
// the same line twice, which is a reader being told nothing by being told it
// twice. verifyRoundNote exists for exactly this reason at the other key.
func TestVerifyAfterNamesTheFreezeOnAHeldPartialBatch(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	a := b.App
	vaFrozen(t, a, "frozen-upstream", "the operator froze all work on it")
	t0 := time.Now().Add(-10 * time.Minute)
	repo := vaRepo(t, a, vaList(
		vaClosedLabelled("u-1", t0),
		vaClosedLabelled("f-1", t0.Add(time.Minute), "frozen-upstream"),
	), "verify_batch: 3", "verify_batch_age: 24h")
	writeVerifyWatermark(a.verifyWatermarkPath(repo), t0.Add(-time.Hour))

	n, out, errs := vaRun(t, a, testBd(t))
	if n != 0 {
		t.Fatalf("filed %d, want 0 — both groups are partial and inside verify_batch_age (stderr: %s)", n, errs)
	}
	if got := strings.Count(out, "close(s) held for a verify batch of 3"); got != 2 {
		t.Errorf("want one hold line per group (2), got %d:\n%s", got, out)
	}
	if !strings.Contains(out, "1 close(s) held for a verify batch of 3 (oldest 1m0s), each frozen under frozen-upstream") &&
		!strings.Contains(out, "each frozen under frozen-upstream") {
		t.Errorf("the frozen group's hold line must name the freeze:\n%s", out)
	}
	if got := strings.Count(out, "each frozen under"); got != 1 {
		t.Errorf("exactly one of the two hold lines is the frozen group's, got %d:\n%s", got, out)
	}
}

// ─── an unfrozen pass files exactly what it files today ─────────────────────

// A FREEZE IN FORCE THAT NO CLOSE CARRIES changes nothing. This is the bead's
// third sentence at the shape that can actually regress — a shop with a
// freeze set for some other scope — because a shop with no freeze at all
// never reaches the code this bead added.
//
// The claim is checked two ways: the batching is the control's, and the word
// "frozen" appears nowhere in a pass that froze nothing.
func TestVerifyAfterUnderAFreezeNoCloseCarriesFilesWhatItAlwaysDid(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		freeze bool
	}{{"no freeze in force", false}, {"a freeze in force for another scope", true}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b, fake := newTestBackend(t)
			a := b.App
			if c.freeze {
				vaFrozen(t, a, "frozen-elsewhere", "another repository entirely")
			}
			t0 := time.Now().Add(-3 * time.Hour)
			repo := vaRepo(t, a, vaList(
				vaClosed("a-1", t0, 1),
				vaClosed("a-2", t0.Add(time.Minute), 2),
				vaClosed("a-3", t0.Add(2*time.Minute), 0),
				vaClosed("a-4", t0.Add(3*time.Minute), 1),
			), "verify_batch: 2")
			writeVerifyWatermark(a.verifyWatermarkPath(repo), t0.Add(-time.Hour))

			n, out, errs := vaRun(t, a, testBd(t))
			if n != 2 {
				t.Fatalf("filed %d for 4 closes at verify_batch: 2, want 2 (stderr: %s)", n, errs)
			}
			calls := bdCalls(t, fake)
			for _, want := range []string{
				"create verify 2 closes: a-1, a-2",
				"create verify 2 closes: a-3, a-4",
				vaLabelArg("qa"),
			} {
				if !strings.Contains(calls, want) {
					t.Errorf("want %q:\n%s", want, calls)
				}
			}
			for _, probe := range []string{"frozen", "frozen-elsewhere"} {
				if strings.Contains(out, probe) || strings.Contains(calls, probe) {
					t.Errorf("a pass that froze nothing must say nothing about a freeze (%q):\n%s\n%s", probe, out, calls)
				}
			}
		})
	}
}

// ─── the partition itself ───────────────────────────────────────────────────

// verifyRoundGroups over both keys at once, with no sweep around it: the one
// place the empty-set claim ("today's behaviour") can be read as an identity
// rather than inferred from a filed count.
//
// A nil scope and a scope over a freeze no close carries must both give the
// single group the function gave before D4 existed.
//
// The `*App` it takes is D6b's (ranger-base-ela93): the THIRD key is the
// close's scope labels, read off the roster and config live. Every close here
// carries `code`, which is a static Route, so each has an empty scope set and
// this arm reads what it read before D6b — which is the claim, not an
// accident. The scope key's own arms are verifyafterscope_test.go.
func TestVerifyRoundGroupsPartitionsByRoundAndFrozenSet(t *testing.T) {
	t.Parallel()
	a := NewAppAt(t.TempDir())
	vaFrozen(t, a, "frz-b", "second")
	vaFrozen(t, a, "frz-a", "first")
	scope := NewFreezeScope(a, Bd{})

	cands := []BdIssue{
		{ID: "p-0", Labels: []string{"code"}},
		{ID: "p-a", Labels: []string{"code", "frz-a"}},
		{ID: "p-ba", Labels: []string{"code", "frz-b", "frz-a"}},
		{ID: "p-ab", Labels: []string{"frz-a", "code", "frz-b"}},
		{ID: "p-0b", Labels: []string{"code"}},
		{ID: "p-r1", Labels: []string{"code"}}, // one round deep, unfrozen
		{ID: "p-r1a", Labels: []string{"code", "frz-a"}},
		// PAST ROUND 9, where the key and the round DISAGREE: Key() renders
		// the round as its leading characters, so "10 " sorts before "9 "
		// and the lexical order alone would file the deeper round first.
		// Rounds run 0..ChainMax-1 and verifyChainMaxBound is 50, so
		// `verify_chain_max: 11` and up reaches this. Without these two rows
		// the explicit round tiebreak in verifyRoundGroups is unreachable by
		// evidence — deleting it left every arm of this file green
		// (ranger-base-wp96x, from ranger-base-yc1p9).
		{ID: "p-r9", Labels: []string{"code"}},
		{ID: "p-r10", Labels: []string{"code"}},
	}
	pending := []int{0, 1, 2, 3, 4, 5, 6, 7, 8}
	chain := map[string][]verifyChainHop{
		"p-r1":  {{Verify: "q-1", Source: "s-1", Sources: 1}},
		"p-r1a": {{Verify: "q-2", Source: "s-2", Sources: 1}},
		"p-r9":  vaHops(9),
		"p-r10": vaHops(10),
	}

	// Round ascending first, then the key — so the unfrozen group of a round
	// goes out before that round's frozen ones (an empty join sorts first),
	// and a deeper round never jumps ahead of a shallower one.
	want := []struct {
		round  int
		frozen string
		ids    string
	}{
		{0, "", "p-0 p-0b"},
		{0, "frz-a", "p-a"},
		{0, "frz-a,frz-b", "p-ba p-ab"},
		{1, "", "p-r1"},
		{1, "frz-a", "p-r1a"},
		{9, "", "p-r9"},
		{10, "", "p-r10"}, // and not before round 9, which the key alone would do
	}
	got := verifyRoundGroups(a, cands, pending, chain, scope)
	if len(got) != len(want) {
		t.Fatalf("got %d groups, want %d: %s", len(got), len(want), vaGroupDump(cands, got))
	}
	for i, w := range want {
		var ids []string
		for _, p := range got[i].Pending {
			ids = append(ids, cands[p].ID)
		}
		if got[i].Round != w.round || strings.Join(got[i].Frozen, ",") != w.frozen || strings.Join(ids, " ") != w.ids {
			t.Errorf("group %d = {round %d, frozen %q, %v}, want {round %d, frozen %q, %s}",
				i, got[i].Round, strings.Join(got[i].Frozen, ","), ids, w.round, w.frozen, w.ids)
		}
	}

	// THE EMPTY SET IS TODAY'S BEHAVIOUR, both ways of having one: no scope
	// at all, and a scope whose freezes no close carries. Each must give the
	// one group per round the function gave before any of this.
	plain := []BdIssue{{ID: "x-1", Labels: []string{"code"}}, {ID: "x-2", Labels: []string{"code"}}}
	none := NewFreezeScope(NewAppAt(t.TempDir()), Bd{})
	elsewhere := NewAppAt(t.TempDir())
	vaFrozen(t, elsewhere, "frozen-elsewhere", "another repository entirely")
	for name, fs := range map[string]*FreezeScope{
		"a nil scope":          nil,
		"a scope over nothing": none,
		"a freeze no close carries": func() *FreezeScope {
			return NewFreezeScope(elsewhere, Bd{})
		}(),
	} {
		gs := verifyRoundGroups(a, plain, []int{0, 1}, map[string][]verifyChainHop{}, fs)
		if len(gs) != 1 || len(gs[0].Pending) != 2 || len(gs[0].Frozen) != 0 {
			t.Errorf("%s must give one unfrozen group of both closes, got %s", name, vaGroupDump(plain, gs))
		}
	}
}

// vaHops is a lineage n rounds deep. verifyRoundGroups reads the chain's
// LENGTH and nothing else, so the hops only have to be distinct and n of
// them.
func vaHops(n int) []verifyChainHop {
	hops := make([]verifyChainHop, 0, n)
	for i := 0; i < n; i++ {
		hops = append(hops, verifyChainHop{
			Verify:  fmt.Sprintf("q-h%d", i),
			Source:  fmt.Sprintf("s-h%d", i),
			Sources: 1,
		})
	}
	return hops
}

func vaGroupDump(cands []BdIssue, gs []verifyRoundGroup) string {
	var b strings.Builder
	for _, g := range gs {
		var ids []string
		for _, p := range g.Pending {
			ids = append(ids, cands[p].ID)
		}
		fmt.Fprintf(&b, "{round %d frozen %q: %s} ", g.Round, strings.Join(g.Frozen, ","), strings.Join(ids, " "))
	}
	return b.String()
}

// FrozenLabels, the set form D4 groups on: ReadFreezes' order whatever the
// bead's, nil for a bead carrying none so "is this group frozen" is a len(),
// and nil-safe because verifyPolicy says nil is a legal scope.
func TestFrozenLabelsIsTheSetInReadFreezesOrder(t *testing.T) {
	t.Parallel()
	a := NewAppAt(t.TempDir())
	vaFrozen(t, a, "frz-b", "second")
	vaFrozen(t, a, "frz-a", "first")
	s := NewFreezeScope(a, Bd{})
	for _, c := range []struct {
		labels []string
		want   string
	}{
		{nil, ""},
		{[]string{"code"}, ""},
		{[]string{"code", "frz-a"}, "frz-a"},
		{[]string{"frz-b", "code"}, "frz-b"},
		{[]string{"frz-b", "frz-a"}, "frz-a,frz-b"},
		{[]string{"frz-a", "frz-b"}, "frz-a,frz-b"},
	} {
		got := s.FrozenLabels(c.labels)
		if strings.Join(got, ",") != c.want {
			t.Errorf("FrozenLabels(%v) = %v, want %q", c.labels, got, c.want)
		}
		if c.want == "" && got != nil {
			t.Errorf("FrozenLabels(%v) = %#v, want nil and not an empty slice", c.labels, got)
		}
		// The single answer is the set's first element, which is the whole
		// reason frozenLabel delegates: two walks of the same freezes are two
		// things to keep in one order.
		first := ""
		if len(got) > 0 {
			first = got[0]
		}
		if s.frozenLabel(c.labels) != first {
			t.Errorf("frozenLabel(%v) = %q, want the first of %v", c.labels, s.frozenLabel(c.labels), got)
		}
	}
	var nilScope *FreezeScope
	if got := nilScope.FrozenLabels([]string{"frz-a"}); got != nil {
		t.Errorf("a nil scope freezes nothing, got %v", got)
	}
}
