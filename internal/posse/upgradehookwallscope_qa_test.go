//go:build !posse_arm2 && !posse_arm3

package posse

// Pins for ranger-base-a1n52 — the scope sentence on `posse upgrade`'s
// hook-wall note (ADR 0092 D9, from ranger-base-2hjnr).
//
// THE PROCESS THIS PROTECTS (ADR 0006 §7) is an operator who closes an
// install believing the push gate is live in homes this line never read. The
// note's subject is box-wide — `InstallPrePushHook` takes no `*App`, so the
// pre-push copy is the binary's alone and is the same render in every repo on
// the box — and both halves of the note are read in ONE home: the G12 gain
// from that home's `posse status`, the repos from that home's
// `beads_visibility:`. MEASURED 2026-12-26 on ranger-base-6a5to,
// the d7cbe23e..894982b6 install: the line named the delegate's four repos, a
// sibling instance's declared repo kept the old render, and only that
// instance's own `posse status` showed the G12 row (ranger-base-pk2fu). The
// operator ask filed off that report read the note as covering every slot on
// this box (ranger-base-c5zru). Nothing in the note said otherwise.
//
// The claim, in one sentence: every branch of upgradeHookWallLine that prints
// anything closes with D9's four points, rendered for the home the PLAN
// carries and for no value this verb lifted out of another process.
//
// WHAT IS PINNED WHERE. The four points and the two branches are here, over
// the renderer, because that is where a branch can be read as a branch. The
// WIRING — `plan.Home = a.Home` in cmdUpgrade — is pinned beside the other two
// derivations of its kind, in upgradeverbplan_qa_test.go (ranger-base-6e5jm),
// for that file's reason: a renderer pin and a fixture that assigns the field
// outright between them say nothing about whether the verb ever sets it.
//
// MUTATION-CHECKED 2026-12-27, this box (linux 7.2.15-1-omarchy, go1.27.3),
// under the filter `^TestUpgrade|^TestQA(The)?Upgrade|^TestQATheHookWall`,
// with every edited file restored to its sha256 after each arm
// (scripts are in docs/notes.d/ranger-base-a1n52.md):
//
//	M1  drop the sentence from the NO-REPOS branch  → rc=1, 15.6s
//	      TestQATheHookWallNoteNamesTheHomeItsReposCameFromWithoutRepos
//	      TestQATheUpgradeVerbSaysWhoseReposTheReRenderCovers
//	M2  drop the sentence from the REPOS branch     → rc=1, 15.1s
//	      TestQATheHookWallNoteNamesTheHomeItsReposCameFromWithRepos
//	      TestQATheHookWallNotesHomeIsNeverLiftedFromTheBoxCensus
//	M3  source the home from plan.Box (/proc)       → rc=1, 13.4s
//	      TestQATheHookWallNotesHomeIsNeverLiftedFromTheBoxCensus
//
// Three batteries that day, over the three states this landing passed through
// — before `t.Parallel()`, after it, and after the sentence's opening clause
// was reworded so it reads straight on the branch that names no repos. Every
// arm red in every one, with the witnesses above unchanged; the walls spread
// 12.3-15.9s and track nothing but the box. The numbers quoted are the last
// battery's, over the code that landed.
//
// M1 reds the wiring pin as well because that pin reads the no-repos branch
// (it is the branch a home with no `beads_visibility:` prints), and M2 reds
// the box pin for the same kind of reason: the box pin's own subject is the
// repos branch. Neither is a pin reaching past its claim — the two beside
// them are what name the branch.

import (
	"strings"
	"testing"
)

// a1n52Gain is the before/after pair that makes the note print at all: two
// G12 rows this install raised. Every pin below needs it, and the no-repos
// branch is reachable through nothing else.
func a1n52Gain() (upgradeReading, upgradeReading) {
	before := upgradeReading{Status: map[string]int{}}
	after := upgradeReading{Status: map[string]int{"LANE G12": 2}}
	return before, after
}

// a1n52Points are D9's four, each by a fragment only that point's sentence
// carries. They are asserted as a set over both branches rather than as one
// string, because a mutant that keeps the sentence and drops a clause of it
// is the likelier edit and a whole-string compare would be a pin on
// punctuation.
var a1n52Points = []struct{ what, frag string }{
	{"(a) the repos named are the ones THIS HOME declares", "the repos it names are the ones that home declares in its own `beads_visibility:`"},
	{"(b) the render is the binary's, so every other home's copies went stale too", "the binary is box-wide, so every OTHER home's copies went stale with these"},
	{"(c1) each other home reads its own G12 rows in its own `posse status`", "its own G12 rows in its own `posse status`"},
	{"(c2) and re-renders from itself, by the one command that is that home's to type", "`RHQ_HOME=<that home> posse gates install-hooks`"},
	{"(c3) the homes on this report's box line are where to start", "`dispatch (box):` line are where to start"},
	{"(c4) a home that runs no loop is named nowhere in this report", "runs no loop is named nowhere in this report"},
	// (d) WAS THE ONE POINT WITH AN EXPIRY DATE, and the date came
	// (ranger-base-aabw9, landing ADR 0092 D10.2-D10.4 over
	// ranger-base-59sn2's writer). D9's "a checkout no home declares is read
	// by nobody" is no longer true: G12 has a third source now, the sighting
	// a checkout's own hook leaves when it execs this binary, so the point
	// narrows to what none of the THREE sources reaches.
	//
	// TWO FRAGMENTS where the others have one, because the narrowing has two
	// halves and a mutant can take either. The first is that the sentence
	// names the new route at all — without it the note still reads as D9's
	// flat "nobody", which is the misreading ranger-base-c5zru was filed as,
	// one source later. The second is the residual itself, and it is
	// deliberately a fragment of hookWallResidual(): that function is the one
	// place the residual is worded, shared with the report's own two
	// printings, so a pin here on a paraphrase would go green the day the
	// note and the report started saying different things.
	{"(d1) a checkout no home declares is read through its own hook's sighting", "A checkout no home declares is read through its own hook's sighting (ADR 0092 D10)"},
	{"(d2) and the residual is what none of the three sources reaches", "read by NONE of the three sources only when all of these hold at once"},
}

// a1n52AssertPoints is the four-point assertion both branch pins make.
func a1n52AssertPoints(t *testing.T, branch, out string) {
	t.Helper()
	for _, p := range a1n52Points {
		if !strings.Contains(out, p.frag) {
			t.Errorf("the %s branch of the hook-wall note does not say %s — an operator finishing this note reads it as covering every slot on this box (ADR 0092 D9, ranger-base-c5zru):\n%s", branch, p.what, out)
		}
	}
}

// TestQATheHookWallNoteNamesTheHomeItsReposCameFromWithRepos is the branch
// that prints a command: the note names repos, and must say whose.
//
// THE HOME IS ASSERTED BY PATH and the fallback is asserted absent, because
// `hookWallScopeSentence("")` renders "this home" — a perfectly readable
// sentence that is also what the branch prints when nothing put the plan's
// home into it, so a pin that only looked for the sentence would pass over
// the deletion it exists to catch.
func TestQATheHookWallNoteNamesTheHomeItsReposCameFromWithRepos(t *testing.T) {
	t.Parallel()
	before, after := a1n52Gain()
	plan := upgradePlan{Home: "/srv/homes/delegate", Repos: []string{"/srv/src/x", "/srv/src/y"}}
	out := upgradeHookWallLine(plan, before, after)
	if out == "" {
		t.Fatalf("the note did not print over a two-row G12 gain, so no branch of it is under test here")
	}
	// The precondition: this IS the repos branch and not the other one.
	if !strings.Contains(out, "posse gates install-hooks /srv/src/x /srv/src/y") {
		t.Fatalf("the repos branch did not print the operator's command, so this pin is reading the no-repos branch:\n%s", out)
	}
	if !strings.Contains(out, "this note's reach is /srv/homes/delegate") {
		t.Errorf("the note does not name the home its repo list came from — the repos are one instance's declaration and the render they copy is box-wide (ADR 0092 D9):\n%s", out)
	}
	if strings.Contains(out, "this note's reach is this home") {
		t.Errorf("the note fell back to \"this home\" over a plan that carries one — the fallback is for a plan with no home at all, never for a report that has one to print:\n%s", out)
	}
	a1n52AssertPoints(t, "with-repos", out)
}

// TestQATheHookWallNoteNamesTheHomeItsReposCameFromWithoutRepos is the other
// printing branch — the one whose reader has LEAST to go on, which is why D9
// puts the sentence on it too.
//
// The branch is reached by a plan with no repos and a G12 gain: every
// declared checkout skipped (absent, or a managed hooks path ADR 0052 D1 says
// posse must not be told to write), or no `beads_visibility:` at all. The
// operator is handed a placeholder there, and without the scope sentence a
// placeholder plus a box-wide subject is the widest reading in the report.
func TestQATheHookWallNoteNamesTheHomeItsReposCameFromWithoutRepos(t *testing.T) {
	t.Parallel()
	before, after := a1n52Gain()
	plan := upgradePlan{Home: "/srv/homes/delegate"}
	out := upgradeHookWallLine(plan, before, after)
	if out == "" {
		t.Fatalf("the note did not print over a two-row G12 gain, so no branch of it is under test here")
	}
	// The precondition: this IS the no-repos branch.
	if !strings.Contains(out, "install-hooks <repo>…") {
		t.Fatalf("the no-repos branch did not print the placeholder, so this pin is reading the repos branch:\n%s", out)
	}
	if !strings.Contains(out, "this note's reach is /srv/homes/delegate") {
		t.Errorf("the no-repos branch does not name the home whose declaration it read — it hands the operator `install-hooks <repo>…` over a box-wide subject, and the scope sentence is the whole of what bounds it (ADR 0092 D9):\n%s", out)
	}
	if strings.Contains(out, "this note's reach is this home") {
		t.Errorf("the no-repos branch fell back to \"this home\" over a plan that carries one:\n%s", out)
	}
	a1n52AssertPoints(t, "no-repos", out)
}

// TestQATheHookWallNotesHomeIsNeverLiftedFromTheBoxCensus is D9's one
// negative: the sentence renders no value this verb read out of another
// process.
//
// WHY IT IS A PIN AND NOT A COMMENT. The plan already carries a box reading —
// `plan.Box`, ADR 0092 D8's census — and every home in it is a string lifted
// from another process's environment, which D8 fenced as untrusted TEXT. A
// home sourced from there would read identically in every report on this box
// and would be the shortest way to make the sentence "cover the box". It would
// also put a same-uid plant's chosen string into a note the operator acts on,
// which is exactly the escalation D9 refused when it priced the union-over-
// loops derivation: untrusted text is one thing, an untrusted ARGUMENT to a
// write the operator performs is another.
//
// The fixture sets Box so that the mutant RENDERS rather than panicking: with
// Box nil a mutant reading it would crash, and a crash is a red for the wrong
// reason — this pin's claim is that the home is the plan's own even when a
// box reading is sitting right there with a different answer in it.
func TestQATheHookWallNotesHomeIsNeverLiftedFromTheBoxCensus(t *testing.T) {
	t.Parallel()
	before, after := a1n52Gain()
	const sibling = "/srv/homes/sibling-from-proc"
	plan := upgradePlan{
		Home:  "/srv/homes/delegate",
		Repos: []string{"/srv/src/x"},
		Box: func() BoxReading {
			return BoxReading{
				Path:   "/srv/bin/posse",
				OnDisk: "1:2",
				Procs:  []BoxProc{{Pid: 4242, Image: "1:3", Home: sibling, Loop: true}},
			}
		},
	}
	// The fixture states its own claim: that reading really does carry a home
	// a mutant could reach, and it is not the plan's.
	if got := plan.Box().Loops(); len(got) != 1 || got[0].Home != sibling {
		t.Fatalf("the box reading carries %v, want one loop whose home is %q — this pin cannot tell a lifted home from the plan's otherwise", got, sibling)
	}
	out := upgradeHookWallLine(plan, before, after)
	if !strings.Contains(out, "this note's reach is /srv/homes/delegate") {
		t.Fatalf("the note does not name the plan's own home:\n%s", out)
	}
	if strings.Contains(out, sibling) {
		t.Errorf("the hook-wall note rendered %q, a home read out of another process's /proc entry — D9 says no value lifted from another process reaches this line, because an operator types what it prints (ADR 0092 D9, D8's same-uid residual):\n%s", sibling, out)
	}
}

// TestQATheHookWallNoteSaysNothingWithoutAGain holds the trigger D9 left
// alone. The scope sentence is a widening of what the note SAYS and must not
// become a reason for it to print: a standing G12 row is a wall this install
// did not change, and a note over it would train the operator to skip the one
// that matters.
func TestQATheHookWallNoteSaysNothingWithoutAGain(t *testing.T) {
	t.Parallel()
	standing := map[string]int{"LANE G12": 1}
	plan := upgradePlan{Home: "/srv/homes/delegate", Repos: []string{"/srv/src/x"}}
	out := upgradeHookWallLine(plan,
		upgradeReading{Status: standing},
		upgradeReading{Status: standing})
	if out != "" {
		t.Errorf("the hook-wall note printed over a G12 row this install did not raise — the trigger is a GAIN in this home and D9 does not touch it:\n%s", out)
	}
}

// TestQATheHookWallScopeSentenceFallsBackToThisHome is the empty-home case,
// stated so the fallback is a decision and not an accident. A plan with no
// home still gets a sentence — the four points are true of whichever home ran
// the verb — and it says "this home" rather than naming nothing or printing a
// bare `~`.
func TestQATheHookWallScopeSentenceFallsBackToThisHome(t *testing.T) {
	t.Parallel()
	s := hookWallScopeSentence("")
	if !strings.Contains(s, "this note's reach is this home") {
		t.Errorf("an empty home renders %q, want the `this home` fallback — a scope sentence with no subject in it is the one rendering that reads as no scope at all", s)
	}
	for _, p := range a1n52Points {
		if !strings.Contains(s, p.frag) {
			t.Errorf("the fallback rendering does not say %s: %q", p.what, s)
		}
	}
}
