//go:build posse_arm2

package posse

// FREEZE (ADR 0102 D1-D2, bead ranger-base-miei8): the store, the two
// refusals, and the authority. Arm 2 beside pause_test.go, because a freeze
// is a scoped pause and every claim here is one of §3's held one label at a
// time.
//
// The bead's own "done when" is the three headings below: the verbs
// round-trip, both refusals are tested, and a non-authorised persona is
// refused with PauseActor's message.
//
// Not here, by slice: the one-hop predicate and the dispatch gate (D3/D5,
// ranger-base-6moz5) and verify-after's carry (D4, ranger-base-wpiwa). This
// file asserts only what this slice can be held to — that the store says
// what was typed and refuses what D1 and D2 say it must.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

var freezeAt = time.Date(2026, 12, 26, 11, 30, 0, 0, time.UTC)

// frozen writes the file the way `posse freeze` would, without going through
// the command.
func frozen(t *testing.T, a *App, by, label, why string) Freeze {
	t.Helper()
	f, err := WriteFreeze(a, by, label, why, freezeAt, os.Stderr)
	if err != nil {
		t.Fatal(err)
	}
	return f
}

// ─── the verbs round-trip ────────────────────────────────────────────────────

func TestWriteFreezeRoundTrips(t *testing.T) {
	t.Parallel()
	a := NewAppAt(t.TempDir())
	f := frozen(t, a, "coordinator", "frozen-upstream", "the operator froze all work on it")
	if !f.Present || f.Label != "frozen-upstream" || f.By != "coordinator" || f.Why != "the operator froze all work on it" {
		t.Fatalf("stored freeze = %+v", f)
	}
	if f.At != "2026-12-26T11:30:00Z" {
		t.Errorf("at = %q, want the handed-in clock in UTC RFC3339", f.At)
	}
	// One file per label (D1), and the label IS the filename — which is what
	// makes a thaw addressable and why the token refusal below has to exist.
	if _, err := os.Stat(filepath.Join(FreezeDir(a), "frozen-upstream.yaml")); err != nil {
		t.Errorf("state/freeze/<label>.yaml is the store of record: %v", err)
	}
	if got := ReadFreeze(a, "frozen-upstream"); got != f {
		t.Errorf("ReadFreeze = %+v, want %+v", got, f)
	}
	if got := ReadFreeze(a, "frozen-other"); got.Present {
		t.Errorf("a label nobody froze reads as frozen: %+v", got)
	}
}

// "The directory being gone means nothing is frozen" (D1), and the listing
// is sorted by label so two renderings of one shop cannot disagree about the
// order.
//
// The ORDER half of this is not a pin and says so: os.ReadDir already sorts
// by filename, so deleting ReadFreezes' own sort.Slice leaves this green
// (MEASURED 2026-12-26). What it does hold is the membership — an absent
// directory, a non-.yaml file and a directory named `*.yaml` are each not a
// freeze — and that the label comes off the FILENAME, which is the one thing
// `posse thaw` can address.
func TestReadFreezesIsEveryFreezeSortedByLabel(t *testing.T) {
	t.Parallel()
	a := NewAppAt(t.TempDir())
	if fs := ReadFreezes(a); len(fs) != 0 {
		t.Fatalf("with no state/freeze dir, nothing is frozen: %+v", fs)
	}
	for _, l := range []string{"frozen-zeta", "frozen-alpha", "frozen-mid"} {
		frozen(t, a, PauseOperator, l, "why "+l)
	}
	// A file that is not a freeze, and a directory: neither is a freeze.
	os.WriteFile(filepath.Join(FreezeDir(a), "notes.txt"), []byte("by: nobody\n"), 0o644)
	os.MkdirAll(filepath.Join(FreezeDir(a), "sub.yaml"), 0o755)

	fs := ReadFreezes(a)
	var got []string
	for _, f := range fs {
		got = append(got, f.Label)
		if !f.Present || f.Why != "why "+f.Label {
			t.Errorf("listed freeze lost its fields: %+v", f)
		}
	}
	if want := []string{"frozen-alpha", "frozen-mid", "frozen-zeta"}; strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("ReadFreezes = %v, want %v", got, want)
	}
}

// A thaw is "the whole undo" (D1) and it has to be idempotent, for resume's
// reason: an off switch that can fail is one more thing to get right while
// the work is stopped. It names what it lifted so `posse thaw` can print it,
// and it lifts ONE label — a thaw that took the directory would be a thaw
// racing every other freeze.
func TestClearFreezeIsIdempotentAndLiftsOneLabel(t *testing.T) {
	t.Parallel()
	a := NewAppAt(t.TempDir())
	if f, err := ClearFreeze(a, "frozen-upstream"); err != nil || f.Present {
		t.Fatalf("thawing an unfrozen label = (%+v, %v), want no freeze and no error", f, err)
	}
	frozen(t, a, "coordinator", "frozen-upstream", "waiting on the operator")
	frozen(t, a, "coordinator", "frozen-sibling", "the same ruling")

	f, err := ClearFreeze(a, "frozen-upstream")
	if err != nil {
		t.Fatal(err)
	}
	if !f.Present || f.By != "coordinator" || f.Label != "frozen-upstream" {
		t.Errorf("a thaw must name the freeze it lifted, got %+v", f)
	}
	if _, err := os.Stat(FreezePath(a, "frozen-upstream")); !os.IsNotExist(err) {
		t.Errorf("the freeze file is still there after the thaw: %v", err)
	}
	if !ReadFreeze(a, "frozen-sibling").Present {
		t.Error("a thaw lifted a freeze it was not asked to lift")
	}
	if f, err := ClearFreeze(a, "frozen-upstream"); err != nil || f.Present {
		t.Fatalf("the second thaw = (%+v, %v), want no freeze and no error", f, err)
	}
}

// The why is mandatory, for the pause's reason: it is what every pass
// holding a bead under the label prints, and the file shape is what makes a
// recorded why a metric rather than a hope.
func TestWriteFreezeRefusesAReasonlessStop(t *testing.T) {
	t.Parallel()
	for _, why := range []string{"", "   ", "\n\t "} {
		a := NewAppAt(t.TempDir())
		if _, err := WriteFreeze(a, PauseOperator, "frozen-upstream", why, freezeAt, os.Stderr); err == nil {
			t.Errorf("WriteFreeze(why=%q) must refuse a stop with no reason", why)
		}
		if ReadFreeze(a, "frozen-upstream").Present {
			t.Errorf("WriteFreeze(why=%q) refused and still froze the label", why)
		}
	}
}

// The round trip is the point (WritePause's own words): the flat-YAML reader
// takes a line, so a newline is flattened — which also closes the
// "why: ...\nby: someone-else" injection — and what the writer cannot fix it
// says out loud. A stop must never fail over its own formatting.
func TestWriteFreezeFlattensAndReportsWhatItStored(t *testing.T) {
	t.Parallel()
	a := NewAppAt(t.TempDir())
	var warn strings.Builder
	f, err := WriteFreeze(a, PauseOperator, "frozen-upstream", "the ruling\nby: someone-else\n  spans lines", freezeAt, &warn)
	if err != nil {
		t.Fatal(err)
	}
	if f.By != PauseOperator {
		t.Errorf("a multi-line why must not be able to write by:, got %q", f.By)
	}
	if f.Why != "the ruling by: someone-else spans lines" {
		t.Errorf("why = %q, want it flattened to one line", f.Why)
	}
	if warn.Len() > 0 {
		t.Errorf("a why the reader gives back verbatim needs no warning: %q", warn.String())
	}

	// The one the writer cannot fix: " #" is a comment to the reader.
	a2 := NewAppAt(t.TempDir())
	warn.Reset()
	f2, err := WriteFreeze(a2, PauseOperator, "frozen-upstream", "ruling #3 covers it", freezeAt, &warn)
	if err != nil {
		t.Fatal(err)
	}
	if f2.Why != "ruling" {
		t.Fatalf("why = %q — this test exists because the reader truncates there", f2.Why)
	}
	if !strings.Contains(warn.String(), `"ruling"`) || !strings.Contains(warn.String(), "frozen-upstream") {
		t.Errorf("a truncated reason must be reported, and named with its label, said: %q", warn.String())
	}
	if !f2.Present {
		t.Error("the label must be frozen even when the reason did not survive the round trip")
	}
}

// One vocabulary (PauseClause's own reason, and now stopClause's): a freeze
// rendered in its own dialect would be a second thing to correlate.
func TestFreezeLineIsThePauseClausesWords(t *testing.T) {
	t.Parallel()
	a := NewAppAt(t.TempDir())
	f := frozen(t, a, "coordinator", "frozen-upstream", "the operator froze all work on it")
	line := FreezeLine(f)
	for _, want := range []string{"frozen: frozen-upstream", "by coordinator", "at " + freezeAt.Format(time.RFC3339), "why: the operator froze all work on it"} {
		if !strings.Contains(line, want) {
			t.Errorf("the freeze line must carry %q: %q", want, line)
		}
	}
	// The same three fields rendered as a pause, so the two stops read alike.
	if got, want := FreezeClause(f), PauseClause(Pause{Present: true, By: f.By, At: f.At, Why: f.Why}); got != want {
		t.Errorf("FreezeClause = %q, PauseClause of the same fields = %q — one vocabulary", got, want)
	}
	// A file that parses to nothing is still a freeze, for ReadPause's
	// reason, and its clause names the file it read rather than the pause's.
	os.WriteFile(FreezePath(a, "frozen-bare"), []byte("nothing useful\n"), 0o644)
	bare := ReadFreeze(a, "frozen-bare")
	if !bare.Present {
		t.Fatal("a malformed freeze file is still a freeze somebody put there")
	}
	if !strings.Contains(FreezeClause(bare), "freeze file") {
		t.Errorf("the empty clause must name the freeze file: %q", FreezeClause(bare))
	}
}

// Bare `posse freeze` renders through this, and the count D1 asks for is not
// this slice's to supply — it is the D3 one-hop predicate
// (ranger-base-6moz5). A nil count prints the freeze without a number rather
// than a wrong one; a count that answers prints D5's own shape.
func TestFreezeListLinesPrintTheCountOnlyWhenOneIsSupplied(t *testing.T) {
	t.Parallel()
	a := NewAppAt(t.TempDir())
	frozen(t, a, "coordinator", "frozen-alpha", "ruling one")
	frozen(t, a, "coordinator", "frozen-beta", "ruling two")
	fs := ReadFreezes(a)

	bare := FreezeListLines(fs, nil)
	if len(bare) != 2 || !strings.HasPrefix(bare[0], "frozen: frozen-alpha —") {
		t.Fatalf("with no count: %q", bare)
	}
	for _, l := range bare {
		if strings.Contains(l, "bead") {
			t.Errorf("a slice with no store read must not claim a bead count: %q", l)
		}
	}

	counted := FreezeListLines(fs, func(label string) (int, bool) {
		if label == "frozen-alpha" {
			return 7, true
		}
		return 0, false
	})
	if !strings.HasPrefix(counted[0], "frozen: 7 bead(s) under frozen-alpha —") {
		t.Errorf("a supplied count must print D5's shape: %q", counted[0])
	}
	if counted[1] != bare[1] {
		t.Errorf("a label the counter cannot answer for keeps the uncounted line: %q", counted[1])
	}
}

// ─── D1's refusal: the label becomes a filename ──────────────────────────────

// A freeze is keyed on one label and STORED as state/freeze/<label>.yaml, so
// the label is a path element. Every spelling that is not a plain token is
// refused by construction (ValidName) rather than sanitized, and the refusal
// is a refusal because a sanitized label would freeze something other than
// what was asked for — and `posse thaw` could not then address it.
func TestWriteFreezeRefusesALabelThatIsNotAPlainToken(t *testing.T) {
	t.Parallel()
	for _, label := range []string{
		"", "   ", "..", ".", "a/b", "../escape", "frozen upstream",
		"-frozen", "frozen.yaml", "frozen:upstream", "frozen*",
	} {
		// Quoted, because Go's subtest-name sanitizer eats exactly the
		// spellings this table is about: `""` and `"   "` both render as
		// nothing at all without it. It does not undo the space-to-
		// underscore fold, so `"frozen upstream"` still reads as
		// `"frozen_upstream"` — the quotes are what makes the row visible,
		// not what makes every row distinct.
		t.Run(fmt.Sprintf("label=%q", label), func(t *testing.T) {
			a := NewAppAt(t.TempDir())
			_, err := WriteFreeze(a, PauseOperator, label, "a real reason", freezeAt, os.Stderr)
			if err == nil {
				t.Fatalf("WriteFreeze(%q) must refuse: the label becomes a filename", label)
			}
			if !strings.Contains(err.Error(), "label token") {
				t.Errorf("the refusal must say what was wrong with it: %v", err)
			}
			// And it wrote nothing anywhere: not under the dir, not beside it.
			if ents, _ := os.ReadDir(FreezeDir(a)); len(ents) != 0 {
				t.Errorf("a refused freeze left files behind: %v", ents)
			}
			if ents, _ := os.ReadDir(a.StateDir); len(ents) != 0 {
				t.Errorf("a refused freeze wrote into state/: %v", ents)
			}
		})
	}
	// The control: the shape every label this shop actually routes on has.
	// Without it the test above is green over a predicate that refuses
	// everything.
	//
	// The values are deliberately labels nothing routes on. This row used to
	// carry `vuln-private` and `qa` — real routing labels, picked to make
	// the point that the TOKEN check lets them through — and once
	// freezeRoutes learned about posse's own code both became refusals, from
	// the second check rather than this one (ranger-base-r2l4r). The shapes
	// they were here for (a hyphen, a short lane-ish word) are kept.
	for _, label := range []string{"frozen-upstream", "frozen_upstream", "frozen-private", "fz", "code2"} {
		a := NewAppAt(t.TempDir())
		if _, err := WriteFreeze(a, PauseOperator, label, "a real reason", freezeAt, os.Stderr); err != nil {
			t.Errorf("WriteFreeze(%q) must be accepted — that is an ordinary label: %v", label, err)
		}
	}
}

// ─── D2's refusal: the key is a label carried by no PID ──────────────────────

// "A freeze label must not appear in any agent's `labels:`, and `posse
// freeze` refuses one that does." Two reasons, both in the refusal: adding
// the label to a bead would move the bead to another lane, and with D3
// freezing a lane label such as `code` would freeze the findings of all of
// that lane's work. Stopping a lane is a different act and ADR 0102 does not
// provide it.
func TestWriteFreezeRefusesALabelSomePIDRoutesOn(t *testing.T) {
	t.Parallel()
	a := NewAppAt(t.TempDir())
	os.WriteFile(a.ConfigPath, []byte("coordinator: coordinator\n"), 0o644)
	writePersona(t, a, "developer", "[code, feature, bug]")
	writePersona(t, a, "coordinator", "[architecture, triage]")

	for _, label := range []string{"code", "bug", "architecture"} {
		_, err := WriteFreeze(a, PauseOperator, label, "a real reason", freezeAt, os.Stderr)
		if err == nil {
			t.Fatalf("WriteFreeze(%q) must refuse: a freeze label must not route (D2)", label)
		}
		if !strings.Contains(err.Error(), label) || !strings.Contains(err.Error(), "must not route") {
			t.Errorf("the refusal must name the label and why: %v", err)
		}
		if ReadFreeze(a, label).Present {
			t.Errorf("WriteFreeze(%q) refused and still froze the label", label)
		}
	}

	// The PID is named, because "pick another label" is useless without
	// which lane took this one.
	if _, e := WriteFreeze(a, PauseOperator, "code", "a real reason", freezeAt, os.Stderr); e == nil || !strings.Contains(e.Error(), "developer") {
		t.Errorf("the refusal must name the PID that carries it: %v", e)
	}

	// The COORDINATOR's labels count too, and that is this shop's one
	// divergence from pidCarryingLabel (freezeRoutingPID says why): dispatch
	// never hires her, but a lane label she carries is still a lane label,
	// and with D3 freezing it would freeze that lane's findings.
	//
	// The label is `triage` and not `question`, which is what this assertion
	// used to use and what freezeRoutingPID's comment used to be argued on.
	// `question` proves nothing about the coordinator arm: it is refused by
	// the code arm now whatever the roster says, so an assertion written on
	// it stays green with the coordinator exclusion put back
	// (ranger-base-r2l4r — the ADR's own MEASURED "re-introducing the
	// exclusion reds one test" was this test, and that reading was taken
	// before the code arm existed).
	if _, e := WriteFreeze(a, PauseOperator, "triage", "a real reason", freezeAt, os.Stderr); e == nil || !strings.Contains(e.Error(), "coordinator") {
		t.Errorf("a label only the coordinator carries must be refused and name her: %v", e)
	}

	// The control: a label no PID carries and no code path reads back is the
	// only kind D2 allows, and it goes through. Without this the refusals
	// above could be refusing everything.
	if _, err := WriteFreeze(a, PauseOperator, "frozen-upstream", "a real reason", freezeAt, os.Stderr); err != nil {
		t.Errorf("a label no PID routes on is exactly what D2 asks for: %v", err)
	}
}

// D2's reason, read wider than D2's sentence: the five labels this shop
// routes or classifies on in CODE and CONFIG, which no PID's `labels:`
// carries and which the first implementation of the refusal therefore
// accepted (ranger-base-r2l4r, from the verify round ranger-base-pgdh2).
//
// MEASURED 2026-12-26 on linux at d3f4de32, against this instance's real
// 11-PID roster: `posse freeze question`, `risk`, `debt`, `project` and
// `vuln-private` each exited 0 and wrote state/freeze/<label>.yaml. With the
// D3/D5 gate landed (ranger-base-6moz5) `posse freeze question` holds every
// open question bead — the operator's own ASK beads, and the rung a blocked
// seat escalates on.
//
// The roster here is EMPTY on purpose: these have to be refused with no PID
// loaded at all, because that is what the shop's own code does regardless of
// how an instance names its personas.
func TestWriteFreezeRefusesALabelPosseItselfRoutesOrClassifiesOn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct{ label, names string }{
		// The five the bead measured.
		{SettleQuestionLabel.String(), "operator's lane"},
		{SettleRiskLabel.String(), "governance G3"},
		{ClassDebt, "bead CLASS"},
		{VulnPrivateLabel.String(), "withholds"},
		{"project", "launch_share_label:"},
		// And the two that escaped with them unprobed: ci-watch's dedupe
		// label, and `verify_labels:` read from config.
		{CIRedLabel.String(), "ci-watch dedupe"},
		{"infra", "verify_labels:"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			a := NewAppAt(t.TempDir())
			os.WriteFile(a.ConfigPath, []byte("launch_share_label: project\nverify_labels: [infra]\n"), 0o644)

			_, err := WriteFreeze(a, PauseOperator, tc.label, "a real reason", freezeAt, os.Stderr)
			if err == nil {
				t.Fatalf("WriteFreeze(%q) must refuse: this shop reads that label back off a bead and decides on it (D2's reason)", tc.label)
			}
			// The refusal names the label, says it routes, and says WHERE —
			// "pick another label" is useless without which site took it,
			// and here there is no PID to name.
			for _, want := range []string{tc.label, "must not route", tc.names} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the refusal must contain %q: %v", want, err)
				}
			}
			if ReadFreeze(a, tc.label).Present {
				t.Errorf("WriteFreeze(%q) refused and still froze the label", tc.label)
			}
			if ents, _ := os.ReadDir(FreezeDir(a)); len(ents) != 0 {
				t.Errorf("a refused freeze left files behind: %v", ents)
			}
		})
	}
}

// THE PREFIX ARM, ADR 0103 D2's fifth (ranger-base-as7x8, from the D6b round
// ranger-base-ela93): a label posse reads back by a PREFIX and not whole.
//
// `tier:<x>` is the only one today, and the defect it left was in the copy
// set rather than in this verb. freezeRoutes compares a label WHOLE against
// the registry, so no arm could hold `tier:fast`; the refusal answered
// "nothing routes this", and `Scope` — the complement of this function — then
// copied it onto every bead D6a's filers file, after which BeadTier hired
// that bead's seat at that tier. MEASURED 2026-12-28 over this box's store:
// 1 bead of 4,808 carried a `tier:` label (`tier:fast`).
//
// This test is freezeRoutes' half of the fix and repolabelfilers_test.go's
// two prefix tests are Scope's. What is pinned here is that the ROUTING
// JUDGMENT covers the prefix family and nothing around it — a prefix and not
// a substring, not a word, not a case-folded match — because that judgment is
// the one derivation both the refusal and the copy set read (ADR 0103 D2).
//
// AND WHICH REFUSAL `posse freeze tier:max` ACTUALLY PRINTS, which is the
// honest half: ':' is no ValidName character, so WriteFreeze's token check
// fires first and never reaches the routing arm. Pinned rather than glossed,
// so a reader who comes here expecting the routing sentence finds out why it
// is not there — and so that reordering the two checks is a visible change
// rather than a silent one.
func TestFreezeRoutingCoversTheTierPrefixFamilyAndNothingAroundIt(t *testing.T) {
	t.Parallel()

	// The premises the rows below rest on: `fast` is a tier this box hires
	// at, so `tier:fast` is a LIVE override and not a curiosity, and `max` is
	// not one, so `tier:max` decides nothing today and is covered all the
	// same (D4 counts every label posse reads at all).
	if !ValidTier(TierFast) || ValidTier("max") {
		t.Fatalf("the tier set moved (%v): this test's live row and its typo row are no longer the two things it says they are", Tiers)
	}

	// A fresh home: no PIDs, no config. So the roster arm answers for
	// nothing, the config arms fall back to DefaultTierByLabel, and anything
	// that routes below routes because of the prefix arm alone.
	a := NewAppAt(t.TempDir())
	for _, tc := range []struct {
		label  string
		routes bool
		what   string
	}{
		{"tier:fast", true, "the live override — a valid tier, which BeadTier hires at"},
		{"tier:max", true, "a typo'd tier: no override today, and refused anyway"},
		{"tier:", true, "the bare prefix, which is a filing typo and still read"},
		{"tier", false, "the prefix without its ':' is an ordinary label nobody routes"},
		{"tiers", false, "and so is a longer word that merely starts the same way"},
		{"Tier:fast", false, "the match is a prefix of the label, not a case-folded one"},
		{"repo-tier:fast", false, "a prefix is not a substring — the label must BEGIN with it"},
		{"posse", false, "and an ordinary repo label is untouched"},
	} {
		t.Run(tc.label, func(t *testing.T) {
			t.Parallel()
			why := freezeRoutes(a, tc.label)
			if (why != "") != tc.routes {
				t.Fatalf("freezeRoutes(%q) = %q, want routes=%v — %s", tc.label, why, tc.routes, tc.what)
			}
			if !tc.routes {
				return
			}
			// The sentence is the arm's, and it is what the operator reads:
			// which site took the label, not that one did.
			for _, want := range []string{"BeadTier", "tier:<x>", "ADR 0003"} {
				if !strings.Contains(why, want) {
					t.Errorf("the reason for %q must contain %q — pick another label is useless without which site took this one: %q", tc.label, want, why)
				}
			}
		})
	}

	// And the verb. It refuses, it stores nothing, and the reason it gives is
	// the TOKEN one, because a freeze label is a filename.
	t.Run("posse freeze tier:max", func(t *testing.T) {
		t.Parallel()
		a := NewAppAt(t.TempDir())
		_, err := WriteFreeze(a, PauseOperator, "tier:max", "a real reason", freezeAt, os.Stderr)
		if err == nil {
			t.Fatal(`WriteFreeze("tier:max") must refuse: posse reads that label back off a bead and hires on it`)
		}
		if !strings.Contains(err.Error(), "is not a label token") {
			t.Errorf("the refusal for a label carrying ':' is the TOKEN one and this test says so on purpose: %v", err)
		}
		if ReadFreeze(a, "tier:max").Present {
			t.Error(`WriteFreeze("tier:max") refused and still froze the label`)
		}
		if ents, _ := os.ReadDir(FreezeDir(a)); len(ents) != 0 {
			t.Errorf("a refused freeze left files behind: %v", ents)
		}
	})
}

// WHICH of two statics sharing a label answers the refusal, which is the one
// claim sortedStaticRoutes exists to make and the one nothing held
// (ranger-base-1epnh, from the verify round ranger-base-uixhf).
//
// Two statics carry `code` — MergeBlockedLabel (dispatch.go) and
// landedFileLabel (landedfile.go) — each with its own true reason, and
// labelroute.go's comment argues the sort is load-bearing for exactly that:
// "a registry orders them by whatever order gc happens to initialize two
// files' package-level vars in, which is a compiler detail and not a decision
// anyone made. Sorting by (label, why) makes the refusal's wording a function
// of the data alone."
//
// MEASURED 2026-12-27 on linux 7.2.15-1-omarchy at ef76fbfc: flipping
// sortedStaticRoutes' why tie-break from `<` to `>` left this file's four
// freeze tests green, rc 0, zero failing subtests — against five other
// mutants of labelroute.go in the same run that each RED. The mutant is not
// inert: built and run against a scratch RHQ_HOME whose one PID carries
// `[bug]`, so the roster arm cannot answer for `code`, `posse freeze code`
// answered with MergeBlockedLabel's reason unmutated and landedFileLabel's
// mutated. BOTH sentences are true — the refusal still refuses and still
// names a real site — so what was unheld is the determinism and nothing else.
//
// THE ROSTER IS EMPTY, and that is the venue and not a convenience: on this
// instance a PID carries `code`, so freezeRoutes' roster arm answers first
// and the static arm is unreachable for that label. An instance with no
// `code` PID is the shape ADR 0103's Context uses to argue for the registry.
//
// Three readings, because each alone is vacuous:
//
//   - the ORDER OVER A PLANTED PAIR, which is the only row that can see the
//     tie-break DELETED rather than reversed. The two `code` statics are
//     registered in the order the tie-break puts them in, so `return
//     out[i].why < out[j].why` → `return false` leaves the real registry
//     reading exactly as it reads now — MEASURED 2026-12-27, that mutant
//     survived every row below. sortRoutes takes a slice the caller owns for
//     this, and its comment is where that is argued.
//   - the ORDER OVER THE REAL REGISTRY, as a pairwise invariant. The planted
//     pair says the comparator is right; this says the live data goes through
//     it. The premise checks are what keep the why half from passing over a
//     registry where no label is shared.
//   - the WORDING, which is the operator-visible thing the order buys. It
//     reads the reasons off the Routes rather than copying their text, so
//     rewording either one is not a red here — it is the ORDER that is
//     pinned.
func TestFreezeRefusalWordingForASharedStaticLabelIsAFunctionOfTheDataAlone(t *testing.T) {
	t.Parallel()

	// The comparator, over a pair no registration order could produce: two
	// Routes sharing a label with the HIGHER why first, and a third label
	// that must sort ahead of both. The labels route NOTHING, for
	// labelroute_helpers_test.go's reason — a reader must not take this
	// slice for the registry, which the rows after it read instead.
	planted := []Route{
		testRouteWhy("planted-b", "zzz — the second of two reasons by (label, why)"),
		testRouteWhy("planted-b", "aaa — the first of two reasons by (label, why)"),
		testRouteWhy("planted-a", "a label that sorts ahead of both"),
	}
	sortRoutes(planted)
	for i, want := range []struct{ label, whyPrefix string }{
		{"planted-a", "a label"},
		{"planted-b", "aaa"},
		{"planted-b", "zzz"},
	} {
		if planted[i].label != want.label || !strings.HasPrefix(planted[i].why, want.whyPrefix) {
			t.Errorf("sortRoutes put %q/%q at %d, want %s/%s… — the (label, why) order is not what labelroute.go says it is",
				planted[i].label, planted[i].why, i, want.label, want.whyPrefix)
		}
	}

	// The premise: `code` really is carried by two statics with distinct
	// reasons. Without this the assertions below are green over a registry
	// in which nothing shares a label and the tie-break decides nothing.
	if MergeBlockedLabel.label != landedFileLabel.label {
		t.Fatalf("the two statics this test is about no longer share a label (%q, %q) — the tie-break decides nothing and this pin is vacuous",
			MergeBlockedLabel.label, landedFileLabel.label)
	}
	if MergeBlockedLabel.why == landedFileLabel.why {
		t.Fatalf("the two `%s` statics now carry one reason, so which answers cannot be read: %q", MergeBlockedLabel.label, MergeBlockedLabel.why)
	}

	// The order, pairwise, over the real registry — and a count of the
	// adjacent pairs that share a label, which is how many times the why
	// comparison is reached at all.
	rs, shared := sortedStaticRoutes(), 0
	for i := 1; i < len(rs); i++ {
		switch {
		case rs[i-1].label > rs[i].label:
			t.Errorf("the static arm is not sorted by label: %q before %q", rs[i-1].label, rs[i].label)
		case rs[i-1].label == rs[i].label:
			shared++
			if rs[i-1].why > rs[i].why {
				t.Errorf("two `%s` statics are not sorted by why, so which one the refusal names is whatever order gc initialized them in:\n  %q\n  %q",
					rs[i].label, rs[i-1].why, rs[i].why)
			}
		}
	}
	if shared == 0 {
		t.Fatalf("no label is carried by two statics, so the why tie-break was not reached: %d route(s)", len(rs))
	}

	// And the wording an operator reads. `code` is refused by the static arm
	// here because no PID carries it, and the refusal names ONE of the two
	// reasons: the LOWER of them, which is the whole point — a reader can
	// predict it from labelroute.go rather than from a build.
	//
	// The expected one is picked by comparing the two reasons here rather
	// than by naming MergeBlockedLabel: that is one comparison standing in
	// for the sort, the same discipline as the pairwise loop above, and it
	// is what makes this row survive a REWORDING of either reason while it
	// still reds on a flip of the comparison it stands for. (Today it is
	// MergeBlockedLabel's, and the t.Logf says so on every run.)
	want, dont := MergeBlockedLabel.why, landedFileLabel.why
	if want > dont {
		want, dont = dont, want
	}
	if strings.Contains(want, dont) || strings.Contains(dont, want) {
		t.Fatalf("one `%s` reason now contains the other, so a refusal naming one reads as naming both:\n  %q\n  %q", MergeBlockedLabel.label, want, dont)
	}
	t.Logf("the sort puts %q first, so that is the reason `%s` answers with", want, MergeBlockedLabel.label)

	a := NewAppAt(t.TempDir())
	_, err := WriteFreeze(a, PauseOperator, MergeBlockedLabel.String(), "a real reason", freezeAt, os.Stderr)
	if err == nil {
		t.Fatalf("WriteFreeze(%q) must refuse: two statics route on it (D2)", MergeBlockedLabel)
	}
	if !strings.Contains(err.Error(), want) {
		t.Errorf("the refusal for %q does not name the reason the sort puts first (%q): %v", MergeBlockedLabel, want, err)
	}
	if strings.Contains(err.Error(), dont) {
		t.Errorf("the refusal for %q names the OTHER static's reason (%q), so the wording turns on initialization order: %v", MergeBlockedLabel, dont, err)
	}
}

// Two of the three CONFIG arms — `launch_share_label:` and
// `verify_labels:`; the third has its own test below — are read LIVE, which
// is the property that keeps them from needing a code change per instance,
// and it cuts both ways: a label this instance does not configure is not
// refused for it.
//
// `project` and `infra` are nothing to a shop that configures neither key,
// and freezing either there holds no class. The same two are refused by the
// instance that does configure them — which is the whole proof, and it is
// why the accept column carries both labels rather than some third one: a
// pair of compiled-in strings that happened to match the keys would red the
// first row and nothing else.
//
// (`devops` is NOT a usable control here even though it is the default
// second `verify_labels:` entry — it is CIRedLane, compiled in, and refused
// whatever the config says. Finding that out is what this test was for.)
func TestFreezeConfigRoutingArmsAreReadFromTheInstanceAndNotCompiledIn(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, config, refuse string
		accept               []string
	}{
		{"no config at all", "", "", []string{"project", "infra"}},
		{"a share label of its own", "launch_share_label: scratchwork\n", "scratchwork", []string{"project", "infra"}},
		{"verify labels of its own", "verify_labels: [infra]\n", "infra", []string{"project"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := NewAppAt(t.TempDir())
			if tc.config != "" {
				os.WriteFile(a.ConfigPath, []byte(tc.config), 0o644)
			}
			if tc.refuse != "" {
				if _, err := WriteFreeze(a, PauseOperator, tc.refuse, "a real reason", freezeAt, os.Stderr); err == nil {
					t.Errorf("WriteFreeze(%q) must refuse: this instance configures it as a routing label", tc.refuse)
				}
			}
			for _, label := range tc.accept {
				if _, err := WriteFreeze(a, PauseOperator, label, "a real reason", freezeAt, os.Stderr); err != nil {
					t.Errorf("WriteFreeze(%q) must be accepted: this instance routes nothing on it: %v", label, err)
				}
			}
		})
	}
}

// The THIRD config arm, `tier_by_label:`, and the reading that found it:
// one day after the table landed, one reader comparing the table against
// the code refused by it turned up one missed member (ADR 0103 Context,
// ranger-base-2vqz7). BeadTier reads the key back off the bead's labels to
// pick the tier the seat is hired at, which is a routing decision by D2's
// own reason — and `adr` is on no shipped PID but the architect's, so on an
// instance that renames that PID the roster walk says nothing and
// `posse freeze adr` was accepted.
//
// The roster is EMPTY here for the reason the code-arm test above gives:
// these have to be refused with no PID loaded at all. What the three rows
// are for is tierByLabel()'s fallback, which this arm takes from that
// function rather than re-reading its rule —
//
//   - no config: the ADR default routes, so its keys are refused.
//   - tiers of its own: config REPLACES the default outright, so the
//     instance's keys are refused and the default's are not. `typo-tier` is
//     in the refuse column on purpose: its value is not a ValidTier, so
//     BeadTier decides nothing on it today, and it is refused anyway (D4 —
//     every label posse reads at all counts, and somebody fixing that typo
//     would otherwise arm a freeze on a label that then started routing).
//   - the key present but EMPTY: no keys, so nothing is refused for this
//     arm, including the default's own keys. That row is the discriminator.
//     A reading of the rule rather than the rule itself ("else the default")
//     would fall back here and red on `adr`, and tierByLabel does not.
//
// The accept column carries the DEFAULT's own keys rather than some third
// label, for the reason the test above uses `project` and `infra`: a pair of
// compiled-in strings that happened to match the ADR default would red the
// first row and nothing else.
//
// TWO of the eight default keys are NOT usable in either column, and that
// is a reading of this table and not an accident: `architecture` is
// landedHealthLabel and `security` is verifySkipSecurityLabel, both static
// entries above, so both are refused whatever `tier_by_label:` says. (The
// second is also the bare literal wallwatch.go spelled beside that constant
// until this bead — ADR 0103's Context names it.) `doc`, `groom`, `triage`,
// `scaffold`, `hygiene` and `adr` are the six this arm can be read through,
// and the rows below use four of them.
func TestWriteFreezeRefusesATierByLabelKeyWhateverTheRosterSays(t *testing.T) {
	t.Parallel()
	const ownTiers = "tier_by_label:\n  lane-of-its-own: strong\n  typo-tier: nonsense\n"
	defaults := []string{"adr", "doc", "hygiene", "scaffold"}
	own := []string{"lane-of-its-own", "typo-tier"}

	for _, tc := range []struct {
		name, config   string
		refuse, accept []string
	}{
		{"the ADR default, with no config", "", defaults, own},
		{"tiers of its own, which replace the default outright", ownTiers, own, defaults},
		{"the key present but empty, which is tierByLabel's own rule", "tier_by_label:\n", nil, append(append([]string{}, defaults...), own...)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := NewAppAt(t.TempDir())
			if tc.config != "" {
				os.WriteFile(a.ConfigPath, []byte(tc.config), 0o644)
			}
			for _, label := range tc.refuse {
				_, err := WriteFreeze(a, PauseOperator, label, "a real reason", freezeAt, os.Stderr)
				if err == nil {
					t.Fatalf("WriteFreeze(%q) must refuse: BeadTier reads that key back off the bead and hires at the tier it names (D2's reason)", label)
				}
				// The refusal names the label, says it routes, and says
				// WHERE — and here, with no PID to name, the site is all
				// the reader gets.
				for _, want := range []string{label, "must not route", "tier_by_label:", "BeadTier", "dispatch.go"} {
					if !strings.Contains(err.Error(), want) {
						t.Errorf("the refusal for %q must contain %q: %v", label, want, err)
					}
				}
				if ReadFreeze(a, label).Present {
					t.Errorf("WriteFreeze(%q) refused and still froze the label", label)
				}
				if ents, _ := os.ReadDir(FreezeDir(a)); len(ents) != 0 {
					t.Errorf("a refused freeze left files behind: %v", ents)
				}
			}
			for _, label := range tc.accept {
				if _, err := WriteFreeze(a, PauseOperator, label, "a real reason", freezeAt, os.Stderr); err != nil {
					t.Errorf("WriteFreeze(%q) must be accepted: this instance hires at no tier on it: %v", label, err)
				}
				ClearFreeze(a, label)
			}
		})
	}
}

// ─── the authority is PauseActor's ───────────────────────────────────────────

// D1: "Who may write a freeze is PauseActor's answer: the operator, and the
// coordinator. A freeze is strictly gentler than the pause those two already
// hold." So there is no second authority to keep in sync — this asserts the
// freeze path reaches that one and gets its message, and that a refused
// persona writes nothing.
func TestFreezeAuthorityIsPauseActorsAndRefusesEveryoneElse(t *testing.T) {
	for _, tc := range []struct {
		name    string
		persona string
		coord   string
		want    string // "" = refused
		refusal string
	}{
		{"a shell with no persona is the operator", "", "coordinator", PauseOperator, ""},
		{"the coordinator freezes as herself", "coordinator", "coordinator", "coordinator", ""},
		{"any other persona is refused", "developer", "coordinator", "", "the operator's and coordinator's"},
		{"and with no coordinator, so is every persona", "developer", "", "", "pausing is the operator's alone"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := NewAppAt(t.TempDir())
			if tc.coord != "" {
				os.WriteFile(a.ConfigPath, []byte("coordinator: "+tc.coord+"\n"), 0o644)
			}
			t.Setenv(EnvPersona, tc.persona)

			by, err := PauseActor(a)
			if tc.want == "" {
				if err == nil {
					t.Fatalf("PauseActor allowed %q to freeze (as %q)", tc.persona, by)
				}
				if !strings.Contains(err.Error(), tc.persona) || !strings.Contains(err.Error(), tc.refusal) {
					t.Errorf("the refusal must name who asked and who may: %v", err)
				}
				// And the refusal is what the verb acts on, so nothing is
				// written: the store is only reached with an authorised `by`.
				if ReadFreeze(a, "frozen-upstream").Present {
					t.Error("a refused persona froze a label anyway")
				}
				return
			}
			if err != nil || by != tc.want {
				t.Fatalf("PauseActor = (%q, %v), want %q", by, err, tc.want)
			}
			f := frozen(t, a, by, "frozen-upstream", "a real reason")
			if f.By != tc.want {
				t.Errorf("the freeze records %q, want %q", f.By, tc.want)
			}
		})
	}
}
