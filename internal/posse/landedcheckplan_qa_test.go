//go:build posse_arm2

package posse

// QA pins for scripts/posse-landed-check's PREREQUISITE DERIVATION (ADR 0088
// D1/D6, ranger-base-r3pqf).
//
// WHAT IS UNDER TEST, and it is one sentence: does the script run exactly the
// prerequisites of the Makefile's `test:` line, derived rather than listed,
// and nothing else? Every other property of the landed check belongs to its
// runner (ADR 0088 D1-D5, ranger-base-5fond) and is pinned there.
//
// THE LAND CHECK'S PIN SAYS WHY THIS EXISTS AT ALL
// (landcheckplan_qa_test.go, ranger-base-n2yaw): nothing in the suite runs
// these scripts — `make test` does not invoke them, shell-syntax.sh only
// parses them, and `make scripts-check`'s censuses read scripts/ as text — so
// the one part of each designed to outlive its author, the derivation, was
// witnessed by by-hand `--plan` readings on its own close and never again. A
// derivation that silently returned the WRONG list (as against none, which
// the script's own guard catches) would be found by a landing that went red
// unnoticed, which is the incident this whole ADR answers, one level in.
//
// OVER A PLANTED MAKEFILE AND NEVER OVER THIS TREE, deliberately. A pin that
// read this repo's own `test:` line would assert a door list every unrelated
// landing can move, and it would be a tree-wide pin living in a package
// nobody runs whole (ranger-base-rulbl's class) — reachable only behind a
// door. The subject here is the DERIVATION, so each fixture spells its own
// Makefile and the script is the only thing under test. The script's copy is
// the recorded-green tree's and the cwd is the tree being judged (D1), which
// is exactly the shape these runs have: an absolute path to this checkout's
// script, `cmd.Dir` the fixture.
//
// AND SINCE D6.7, THE TAIL (ranger-base-hzh0w/25kki). The body runs under
// `make -j4 --output-sync=target`, so D1's "the last lines of combined output
// are the cause" is no longer something make gives for free: make announces
// the dead door, then waits for the jobs already running, so the last lines
// are a GREEN door's output. The script makes the tail instead — it reads the
// failed doors out of make's own `*** [Makefile:N: <door>] Error` lines and
// re-runs the first one ALONE, last. Three arms here are that shape and
// nothing else: the tail is the dead door's and not a slow green sibling's,
// a door green when re-run alone is still RED and says so by name, and the
// doors behind the first batch never start (which is what "no -k" means once
// the body is parallel).
//
// AND SINCE D6.8, THE OPTION IS NOT ASSUMED TO EXIST (ranger-base-0w5bl).
// `--output-sync` arrived in GNU Make 4.0 and macOS ships 3.81, which answers
// `unrecognized option` and exits 2 before a single door runs — so the flag
// that buys legibility was deciding, on that venue, whether the check ran at
// all, and all ten of this file's real-run arms red there on their own fixture
// guards. The script asks make and drops the flag where it is absent;
// ldcParallelStep asks make the same question, and one arm here moves the
// discriminator onto this box with a planted make that refuses the option,
// because the only other venue for that path is a macos leg.
//
// `--plan` FOR THE DERIVATION ARMS AND A REAL RUN FOR THE REST, which is what
// keeps this in an arm rather than behind a door: plan mode runs no make goal
// at all, and the fixtures whose doors DO run spell them `@:`. Nothing here
// compiles anything. Two arms are the witnesses that make it mean something —
// ldcPlanRunsNothing proves plan mode ran no recipe, and
// ldcSuiteArmsAreNotRun proves a REAL run leaves the `test:` recipe, which is
// about fifteen minutes and three suite slots on this repo, untouched.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// ldcScript resolves this checkout's landed check, skipping when the checkout
// does not carry it (a tarball, a worktree pruned for a build) — the same
// shape landcheckplan_qa_test.go uses, and a climb to ONE NAMED FILE rather
// than an enumeration, which is what keeps this pin out of the tree-wide
// class.
func ldcScript(t *testing.T) string {
	t.Helper()
	p, err := filepath.Abs("../../scripts/posse-landed-check")
	if err != nil {
		t.Fatalf("abs: %v", err)
	}
	if _, err := os.Stat(p); err != nil {
		t.Skipf("landed check not present: %v", err)
	}
	return p
}

// ldcArmWitness is the file the fixtures' `test:` RECIPE writes. It must never
// exist after a run: the recipe is the suite arms, which this check does not
// run (D6).
const ldcArmWitness = "suite-arm-ran"

// TWO FIXTURES BELOW HOLD AN ORDER WITH A FILE AND NOT WITH A CLOCK
// (ranger-base-5bdkg). Each needs one door to be RUNNING when another dies —
// the slow green sibling in ldcBatchMakefile, and in ldcTwoDeadMakefile the
// second dead door — and until this landed both encoded that as a `sleep`
// against an immediate `exit 1`. A sleep is a bet on the box and the box takes
// it: with no `-k` make starts no door after the first red, so if door-a's
// recipe is reaped before make has FORKED door-b, door-b never runs and the
// arm's whole subject is absent. The arm then reds on its own fixture guard,
// in a file whose every arm forks a real `make -j4`, and the house output
// filter (`^(--- FAIL|ok|FAIL)`) shows the arm name without the guard's line —
// so what a reader sees is a landed-check pin failing and not "the box was
// busy".
//
// MEASURED 2026-12-29, linux 7.2.15, 16 cores, GNU Make 4.4.1. The adversary
// is CONTENTION and not load — make and its four doors pinned to ONE core
// beside three spinners on the same core, which is what deschedules make
// between two forks:
//
//   - ldcBatchMakefile's `sleep 1` shape: 2 of 40 runs printed no chatter, and
//     in both the tree held no witness of door-b having been forked at all —
//     the mechanism above, and not a guess at it. A SECOND pinned run of 40
//     reproduced none, so even this adversary only narrows the window rather
//     than closing it; 2 in 80 pinned is the same order as the 3 in 60 at a
//     live load of 14-41 that ranger-base-0wd40 measured.
//   - The shape below: 0 of 80 over the same two runs, door-b forked in all 80.
//
// Unpinned, neither shape reds (0 of 40 each), and nor does one with door-a's
// death stripped of its shell — `@false`, which make execs with no /bin/sh in
// between — at 0 of 60. So this window is NARROWER than a zero margin and
// contention is the only adversary that opens it. ldcTwoDeadMakefile's order
// control is the looser of the two and reds with no pinning at all once its
// sleeps are removed: 6 of 40, against 0 of 40 for the shape below.
// docs/notes.d/ranger-base-5bdkg.md has every reading.
//
// A LONGER SLEEP ONLY MOVES THE LOAD AT WHICH IT BREAKS, which is why the
// answer is a witness: door-a does not die until door-b has said it is
// running, so the order the headers claim is the fixture's really is.
//
// WHAT IS STILL A SLEEP, deliberately, and it is the OTHER order: the green
// door's output must land after make's error line, or the body's tail is not
// the hazard D6.7 exists for and dropping the re-run would stop reddening
// these arms. That one is bounded where the fork was not. door-b touches its
// witness and then sleeps TWO seconds; door-a's wait notices at most one tick
// — one second — later and then dies, so door-a exits a clear second before
// door-b, and make is single-threaded past that point: it reaps door-a, dumps
// its block and prints the error line before it can dump door-b's. A sleep
// against a bounded poll is a different animal from a sleep against a fork,
// and the doors whose order nothing asserts (door-c, door-d) keep plain
// sleeps for the same reason — a clock is fine where no guard reads it.
// MEASURED over the same 80 pinned runs: the chatter landed after make's error
// line in every one of them, under both shapes.

// ldcDoorBStarted is the witness door-b writes the moment it starts, and the
// one door-a waits for before it dies. Spelled with an `ldc-` prefix so that
// no arm's assertion over the doors' own `<door>-ran` files can see it.
const ldcDoorBStarted = "ldc-door-b-started"

// ldcWaitTicks bounds that wait, in seconds. A wait that is never satisfied
// must end in the arm's own fixture guard — which names the missing witness —
// and never in the package timeout.
const ldcWaitTicks = 30

// ldcWaitGaveUp is what a wait that ran out prints, so a fixture that could
// not form says so in the transcript its guard dumps.
const ldcWaitGaveUp = "fixture-wait-gave-up:"

// ldcWaitFor is the shell a fixture recipe runs to wait for another door to
// reach a point.
//
// `sleep 1` and not a fraction: whether `sleep` takes a fraction is a property
// of the venue's sleep, and taking the venue out of these fixtures is the
// whole of what this block is for. `$$` because this is a make recipe — make
// hands the shell a single `$`.
func ldcWaitFor(witness string) string {
	return "i=0; while [ ! -f " + witness + " ] && [ $$i -lt " + strconv.Itoa(ldcWaitTicks) + " ]; do sleep 1; i=$$((i+1)); done; " +
		"[ -f " + witness + " ] || echo " + ldcWaitGaveUp + witness + "; "
}

// ldcWitnesses reports which of a fixture's witnesses the tree holds, for a
// guard's message. A fixture that did not form then names the door that did
// not reach its point, which is something a reader can act on — as against a
// guard that reds on the scheduler and says only that the shape is absent.
func ldcWitnesses(tree string, names ...string) string {
	said := make([]string, 0, len(names))
	for _, n := range names {
		if _, err := os.Stat(filepath.Join(tree, n)); err == nil {
			said = append(said, n+"=present")
		} else {
			said = append(said, n+"=ABSENT")
		}
	}
	return strings.Join(said, " ")
}

// ldcMakefile is the baseline fixture: three doors in declared order, a
// `test:` line naming them, and a `test:` RECIPE that leaves a witness behind
// if it is ever run. Doors are `@:` so a real run costs one make.
//
// Tabs matter — a Makefile recipe line is TAB-indented — so every recipe here
// is spelled with an explicit \t and never with Go source indentation.
const ldcMakefile = "test: door-a door-b door-c\n" +
	"\t@touch " + ldcArmWitness + "\n" +
	"door-a:\n\t@:\n" +
	"door-b:\n\t@:\n" +
	"door-c:\n\t@:\n"

// ldcLateDoors are the doors BEHIND the first `-j4` batch in
// ldcBatchMakefile: five of them, each leaving a witness, so that "the run
// starts no door after the first red" is a fact about files on disk.
var ldcLateDoors = []string{"door-e", "door-f", "door-g", "door-h", "door-i"}

// ldcBatchMakefile is the fail-fast fixture in the shape D6.7 made relevant:
// door-a dies; door-b, door-c and door-d are SLOW and chatty, so they are
// still running when it dies and their output lands after make's error line;
// and ldcLateDoors sit behind the first batch of four. Under `-j4` with no
// `-k`, the first four start together and the five behind them never start at
// all.
//
// DOOR-A DIES WHEN DOOR-B SAYS IT IS RUNNING, not at once — see the block at
// ldcWaitFor for what that replaced and what it was measured to cost. It also
// strengthens the late-door assertion for free: all four of the first batch
// are alive until door-a dies, so no slot frees before make has the failure,
// where before door-a freed one at t=0 while its three siblings slept.
func ldcBatchMakefile() string {
	mk := "test: door-a door-b door-c door-d " + strings.Join(ldcLateDoors, " ") + "\n" +
		"\t@touch " + ldcArmWitness + "\n" +
		"door-a:\n\t@" + ldcWaitFor(ldcDoorBStarted) + "echo door-a is unhappy; exit 1\n" +
		"door-b:\n\t@touch " + ldcDoorBStarted + "; sleep 2; echo " + ldcChatter + "; echo more from door-b\n" +
		"door-c:\n\t@sleep 2; echo door-c is fine\n" +
		"door-d:\n\t@sleep 2; echo door-d is fine\n"
	for _, d := range ldcLateDoors {
		mk += d + ":\n\t@touch " + d + "-ran\n"
	}
	return mk
}

// ldcChatter is what the slow GREEN door prints. It is the text that must not
// be in the tail: under `-j4 --output-sync=target` it is what make prints
// last, MEASURED 2026-11-22 over a planted Makefile and recorded in ADR
// 0088's "the body runs four doors at a time".
const ldcChatter = "door-b is fine and chatty"

// ldcTree plants a tree holding one Makefile and returns its root.
func ldcTree(t *testing.T, makefile string) string {
	t.Helper()
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Makefile"), []byte(makefile), 0o644); err != nil {
		t.Fatalf("write Makefile: %v", err)
	}
	return root
}

// ldcRun runs the check over a planted tree and returns its combined output
// and exit code.
func ldcRun(t *testing.T, tree string, args ...string) (string, int) {
	t.Helper()
	return ldcRunEnv(t, tree, nil, args...)
}

// ldcRunEnv is ldcRun with extra environment, which is its own arm's subject:
// make reads options out of the environment, so the caller's environment is an
// input to this check whether or not anyone meant it to be.
func ldcRunEnv(t *testing.T, tree string, extra []string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(ldcScript(t), args...)
	cmd.Dir = tree
	if len(extra) > 0 {
		cmd.Env = append(os.Environ(), extra...)
	}
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("run the landed check over %s: %v\n%s", tree, err, out)
	}
	return string(out), code
}

var ldcStepLine = regexp.MustCompile(`^posse-landed-check: step ([0-9]+): (.*)$`)

// ldcParallelStep is step 1: the derived goals in ONE make, four doors at a
// time, output-synced, with no `-k` (ADR 0088 D6.7). The job count is spelled
// out here rather than read off the script, because a constant the pin takes
// from its subject is a constant the pin cannot hold.
//
// `--output-sync` IS NOT A CONSTANT, AND THAT IS THE DIFFERENCE (D6.8,
// ranger-base-0w5bl). The option arrived in GNU Make 4.0 and macOS ships
// 3.81, which answers `unrecognized option` and exits 2 before any door runs —
// so since D6.8 the script asks make whether it takes the flag and drops it
// where it does not. The expectation here follows, and it is asked of MAKE
// rather than read off the script: the pin and its subject put the same
// question to the same oracle, so a script that stopped probing, or probed
// wrongly, reds these arms instead of agreeing with them. That is the one
// thing a pin may re-derive — the venue — and the job count above is still
// the thing it may not.
func ldcParallelStep(goals ...string) string {
	step := "make --no-print-directory -j4"
	if ldcMakeTakesOutputSync() {
		step += " --output-sync=target"
	}
	return step + " " + strings.Join(goals, " ")
}

// ldcMakeTakesOutputSync is that question, in the spelling the script's own
// probe uses: one child, no makefile, no TMPDIR. MEASURED 2026-12-29 on linux
// with GNU Make 4.4.1 — exit 0 for `--output-sync=target` and exit 2 for a
// `--bogus-option` in the same position, so the probe discriminates on the
// option and not merely on make's willingness to print its version.
func ldcMakeTakesOutputSync() bool {
	return exec.Command("make", "--output-sync=target", "--version").Run() == nil
}

// ldcRerunStep is step 2: the serial re-run that MAKES the tail. `--plan`
// prints it with the door as a placeholder, because which door it is depends
// on which one dies.
const ldcRerunStep = "make --no-print-directory <the first failed door>"

// ldcTail is the last non-empty lines of combined output, in order — the
// whole of what the runner flattens into a bead (landCheckSaid keeps three of
// them, ADR 0088 D1/D5). Fatal on nothing at all: an arm reading the tail must
// not read "it names the door" out of an empty run.
func ldcTail(t *testing.T, out string) []string {
	t.Helper()
	var tail []string
	for _, line := range strings.Split(out, "\n") {
		if strings.TrimSpace(line) != "" {
			tail = append(tail, line)
		}
	}
	if len(tail) == 0 {
		t.Fatalf("the run printed nothing at all")
	}
	return tail
}

// ldcPlan is the planned step list: the payload of each `step N:` line, with
// the numbering checked. A plan that failed is a fatal here rather than an
// empty list — an arm comparing step lists must not read "no steps" out of a
// red.
func ldcPlan(t *testing.T, tree string) []string {
	t.Helper()
	out, code := ldcRun(t, tree, "--plan")
	if code != 0 {
		t.Fatalf("--plan over %s exited %d, want 0\n%s", tree, code, out)
	}
	var steps []string
	for _, line := range strings.Split(out, "\n") {
		m := ldcStepLine.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil {
			t.Fatalf("step number %q does not parse: %v", m[1], err)
		}
		if n != len(steps)+1 {
			t.Errorf("step lines are numbered %d after %d steps — the numbering is not the order\n%s", n, len(steps), out)
		}
		steps = append(steps, m[2])
	}
	if len(steps) == 0 {
		t.Fatalf("--plan over %s printed no step line at all\n%s", tree, out)
	}
	return steps
}

// TestQALandedCheckPlansMakeOverTheDerivedPrerequisites is the baseline: TWO
// steps since D6.7 — the derived `test:` prerequisites in the order the
// Makefile declares them, four at a time in one make, and the serial re-run
// that makes the tail on a red — and the suite arms absent from both.
func TestQALandedCheckPlansMakeOverTheDerivedPrerequisites(t *testing.T) {
	t.Parallel()
	steps := ldcPlan(t, ldcTree(t, ldcMakefile))
	want := []string{ldcParallelStep("door-a", "door-b", "door-c"), ldcRerunStep}
	if len(steps) != len(want) || steps[0] != want[0] || steps[1] != want[1] {
		t.Errorf("planned %q, want exactly %q — the derived prerequisites four at a time, then the first failed door alone (ADR 0088 D6.7)", steps, want)
	}
	if strings.Contains(steps[0], "test") {
		t.Errorf("the plan names the `test` goal itself (%q) — the suite arms are the recipe of that goal and cost three suite slots (ADR 0088 D6)", steps[0])
	}
}

// TestQALandedCheckDerivationExpandsVariables is the first thing a scan of the
// Makefile's text would get wrong. make is asked, so a prerequisite named
// through a variable arrives expanded.
func TestQALandedCheckDerivationExpandsVariables(t *testing.T) {
	t.Parallel()
	mk := "DOORS := door-a door-b\n" +
		"test: $(DOORS) door-c\n" +
		"\t@touch " + ldcArmWitness + "\n" +
		"door-a:\n\t@:\n" +
		"door-b:\n\t@:\n" +
		"door-c:\n\t@:\n"
	steps := ldcPlan(t, ldcTree(t, mk))
	want := ldcParallelStep("door-a", "door-b", "door-c")
	if len(steps) != 2 || steps[0] != want {
		t.Errorf("planned %q over a Makefile naming two doors through $(DOORS), want step 1 %q — a derivation reading the line's TEXT would plan `$(DOORS)`, which is not a goal", steps, want)
	}
}

// TestQALandedCheckDerivationUnionsASecondTestLine is the second: make unions
// the prerequisites of every rule line for a target, so a door added by a
// later `test:` line is a door, and a scan of the first such line alone would
// never run it.
func TestQALandedCheckDerivationUnionsASecondTestLine(t *testing.T) {
	t.Parallel()
	mk := "test: door-a\n" +
		"\t@touch " + ldcArmWitness + "\n" +
		"test: door-b\n" +
		"door-a:\n\t@:\n" +
		"door-b:\n\t@:\n"
	steps := ldcPlan(t, ldcTree(t, mk))
	if len(steps) != 2 {
		t.Fatalf("planned %d steps, want 2 (the parallel body, then the re-run): %q", len(steps), steps)
	}
	for _, door := range []string{"door-a", "door-b"} {
		if !strings.Contains(steps[0], door) {
			t.Errorf("the plan %q does not name %s — make unions the prerequisites of both `test:` lines, and this one is a door that would never run", steps[0], door)
		}
	}
}

// TestQALandedCheckFindsNoPrerequisitesIsARed is the guard the script's header
// argues for: a derivation that silently returns nothing restores the exact
// hole the check exists to close.
func TestQALandedCheckFindsNoPrerequisitesIsARed(t *testing.T) {
	t.Parallel()
	mk := "test:\n\t@touch " + ldcArmWitness + "\n"
	out, code := ldcRun(t, ldcTree(t, mk), "--plan")
	if code == 0 {
		t.Errorf("a `test:` line with no prerequisites planned green (exit 0) — a derivation that finds nothing must red, not skip\n%s", out)
	}
	if !strings.Contains(out, "no prerequisites") {
		t.Errorf("the red does not say what was not found — its tail is what reaches the bead:\n%s", out)
	}
}

// TestQALandedCheckWithNoMakefileIsARed: the contract's cwd IS the tree to
// judge, so a cwd that holds no Makefile is this script pointed at the wrong
// place, and it says so rather than deriving nothing.
func TestQALandedCheckWithNoMakefileIsARed(t *testing.T) {
	t.Parallel()
	out, code := ldcRun(t, t.TempDir(), "--plan")
	if code == 0 {
		t.Errorf("a tree with no Makefile planned green (exit 0)\n%s", out)
	}
	if !strings.Contains(out, "no Makefile here") {
		t.Errorf("the red does not name the missing Makefile:\n%s", out)
	}
}

// TestQALandedCheckTakesNoArguments: the contract is no arguments (D1), and an
// argument this script does not know is a caller that thinks it is talking to
// something else. Exit 2, and name the argument.
func TestQALandedCheckTakesNoArguments(t *testing.T) {
	t.Parallel()
	out, code := ldcRun(t, ldcTree(t, ldcMakefile), "--tree-check")
	if code != 2 {
		t.Errorf("an unknown argument exited %d, want 2\n%s", code, out)
	}
	if !strings.Contains(out, "--tree-check") {
		t.Errorf("the refusal does not name the argument it refused:\n%s", out)
	}
}

// TestQALandedCheckPlanRunsNothing is the witness for every arm above: plan
// mode prints the make line and does not run it. The fixture's doors each
// leave a file and the first one FAILS, so a plan that ran its step would be
// both red and visible.
func TestQALandedCheckPlanRunsNothing(t *testing.T) {
	t.Parallel()
	mk := "test: door-a\n" +
		"\t@touch " + ldcArmWitness + "\n" +
		"door-a:\n\t@touch door-a-ran; exit 1\n"
	tree := ldcTree(t, mk)
	out, code := ldcRun(t, tree, "--plan")
	if code != 0 {
		t.Fatalf("--plan over a fixture whose only door fails exited %d, want 0 — plan mode runs nothing\n%s", code, out)
	}
	if _, err := os.Stat(filepath.Join(tree, "door-a-ran")); err == nil {
		t.Errorf("--plan ran the door: %s exists", "door-a-ran")
	}
	// And the same fixture WITHOUT --plan is red, which is what makes the
	// green above a fact about plan mode rather than about the fixture.
	out, code = ldcRun(t, tree)
	if code == 0 {
		t.Fatalf("a real run over a fixture whose only door fails exited 0\n%s", out)
	}
	if _, err := os.Stat(filepath.Join(tree, "door-a-ran")); err != nil {
		t.Errorf("a real run did not run the door (%v) — then the red above is not the door's", err)
	}
}

// TestQALandedCheckRunsThePrerequisitesAndNotTheSuiteArms is D6 itself: the
// prerequisites run, the `test:` RECIPE does not. On this repo that recipe is
// about fifteen minutes and three suite slots per landing, and the check holds
// no slot and no lock.
func TestQALandedCheckRunsThePrerequisitesAndNotTheSuiteArms(t *testing.T) {
	t.Parallel()
	mk := "test: door-a door-b\n" +
		"\t@touch " + ldcArmWitness + "\n" +
		"door-a:\n\t@touch door-a-ran\n" +
		"door-b:\n\t@touch door-b-ran\n"
	tree := ldcTree(t, mk)
	out, code := ldcRun(t, tree)
	if code != 0 {
		t.Fatalf("a real run over a green fixture exited %d, want 0\n%s", code, out)
	}
	for _, ran := range []string{"door-a-ran", "door-b-ran"} {
		if _, err := os.Stat(filepath.Join(tree, ran)); err != nil {
			t.Errorf("the run did not run a prerequisite: %s missing (%v)", ran, err)
		}
	}
	if _, err := os.Stat(filepath.Join(tree, ldcArmWitness)); err == nil {
		t.Errorf("the run executed the `test:` recipe (%s exists) — those are the suite arms, which ADR 0088 D6 does not run", ldcArmWitness)
	}
}

// TestQALandedCheckStopsAtTheFirstRedAndTheTailNamesIt: no `-k`, so the run
// stops at the first red — which under `-j4` means it STARTS no door it had
// not already started, rather than "nothing runs after the failing one"
// (D6.7). The five doors behind the first batch of four must leave no witness,
// and the tail must still name the door that died.
func TestQALandedCheckStopsAtTheFirstRedAndTheTailNamesIt(t *testing.T) {
	t.Parallel()
	tree := ldcTree(t, ldcBatchMakefile())
	out, code := ldcRun(t, tree)
	if code == 0 {
		t.Fatalf("a run over a fixture whose first door fails exited 0\n%s", out)
	}
	for _, door := range ldcLateDoors {
		if _, err := os.Stat(filepath.Join(tree, door+"-ran")); err == nil {
			t.Errorf("%s ran — it is behind the first batch of four, so the run carried on past the red and this is `-k` by accident (ADR 0088 D6.7)\nfull output:\n%s", door, out)
		}
	}
	tail := ldcTail(t, out)
	last := tail[len(tail)-1]
	if !strings.Contains(last, "door-a") {
		t.Errorf("the last non-empty line is %q — it does not name the door that died, and the last lines are the whole of what reaches the bead (ADR 0088 D1/D5)\nfull output:\n%s", last, out)
	}
}

// TestQALandedCheckTailIsTheFailedDoorsAndNotASlowGreenSiblings is the arm
// D6.7 exists for, and the one a serial runner could not have had. Under `-j4
// --output-sync=target` make prints the dead door's error line, then `Waiting
// for unfinished jobs....`, then the output of every green door that was
// already running — so the last lines of a `-j` run are a GREEN door's
// chatter, and the bead would quote that as the cause. The check answers by
// re-running the first failed door ALONE, last.
//
// IT ASSERTS MAKE'S OWN COMPLAINT AND NOT MERELY THE DOOR'S NAME, which is
// not pedantry: this script PRINTS a line naming the door before it re-runs
// it, so a check for the name alone is satisfied by that line and the arm
// survives the removal of the whole re-run (MEASURED 2026-11-22 with the
// dropped-re-run mutant recorded below, before this was tightened; it reds
// under that mutant today, which is the tightening holding). What D6.7
// promises is the door's own
// complaint plus make's line naming it — the sentence a seat would read — so
// that is what is pinned.
//
// THE DROPPED-RE-RUN MUTANT HAS ONE SPELLING, and this is the place that says
// which (ranger-base-oxym3). It is the whole re-run BLOCK in the red path:
// `rerun_rc=0`, the `serial_rerun "$first_door"` call, the `if [ "$rerun_rc"
// -ne 0 ]` exit and the green-alone `die`, replaced by `exit "$rc"` — so the
// parallel body's own status is the verdict and no second make runs. That
// spelling is fixed here because the one-line reading is a DIFFERENT mutant
// and nobody could tell which the record meant: deleting the `serial_rerun`
// call alone leaves `rerun_rc=0` on the line above it, so the script still
// runs under `set -u` and every red falls through to the green-alone `die` —
// a script that re-runs nothing AND reports every dead door as a flake, which
// is not "the re-run dropped" but a wrong-finding mutant wearing its name.
// (The bead's note that the bare deletion leaves `rerun_rc` unset is wrong,
// and MEASURED so: that assignment has preceded the call since
// ranger-base-25kki wrote both.)
//
// MUTATIONS (re-MEASURED 2026-12-29, this file's arms, `-run LandedCheck`,
// linux, GNU Make 4.4.1, baseline 26 arms green in 4.07s; each of the two
// mutants below run three times with an identical set every time, which is
// worth the runs because these are ranger-base-5bdkg's load-dependent
// fixtures and a one-run set can be a fixture guard rather than a mutant.
// docs/notes.d/ranger-base-oxym3.md has the readings and the method):
//   - the dropped-re-run block above reds EIGHT arms: this one, `…ADoorGreen
//     WhenReRunAloneIsStillRed`, `…ReRunsTheFirstFailedDoorAloneWhenTwoDied`,
//     `…StopsAtTheFirstRedAndTheTailNamesIt`, `…IgnoresAnInheritedKeepGoing`,
//     `…TailNamesTheDoorUnderARecursiveDoor`, `…StripsALevelUnderAnAliasedMake`
//     and `…RunsWhereMakeHasNoOutputSync`. Every one of the other seven reads
//     the tail the re-run MAKES, which is why they red.
//   - the one-line mutant — the `serial_rerun` CALL alone — reds SIX, a set
//     that is neither a subset nor a superset of that one: five of the above
//     (this arm, `…ReRuns…`, `…TailNamesTheDoorUnderARecursiveDoor`,
//     `…StripsALevelUnderAnAliasedMake`, `…RunsWhereMakeHasNoOutputSync`) plus
//     `…DoesNotReadAnIgnoredErrorAsTheCause`, which reds because every red door
//     is now reported as a flake. `…ADoorGreen…`, `…StopsAtTheFirstRed…` and
//     `…IgnoresAnInheritedKeepGoing` all SURVIVE it: each reads the last line,
//     and the green-alone `die` this mutant keeps names the door on it. That
//     divergence is the whole argument for fixing the spelling.
//   - THE 2026-11-22 RECORD HERE IS REPRODUCED BY NEITHER, and "arms added
//     since" does not explain it. That record read "this arm and
//     `…ADoorGreen…`, and nothing else". Four of the block mutant's eight
//     arms do postdate the commit that wrote it (221d4621): `…ReRuns…`,
//     `…RunsWhereMakeHasNoOutputSync`, `…StripsALevelUnderAnAliasedMake` and
//     `…TailNamesTheDoorUnderARecursiveDoor`. But `…StopsAtTheFirstRed…` and
//     `…IgnoresAnInheritedKeepGoing` were both there, asserting the same "last
//     non-empty line names door-a" they assert today, over a red path that is
//     byte-identical to today's — so the block mutant reddened them then too,
//     and the one-line mutant left `…ADoorGreen…` green then as now. The
//     record was incomplete when it was written as well as aged. It was
//     re-measured rather than audited: the script and these fixtures have
//     both moved since (ranger-base-ont3e, -0w5bl, -1jj1g, -5bdkg), so the
//     2026-11-22 reading is not reproducible on this tree at all.
//   - putting the body back to a serial `make` with the re-run kept reds this
//     arm too, at its fixture guard: with no `-j` the slow green sibling never
//     runs at all, so the shape this arm is about does not exist.
//
// NO ARM-TO-MUTANT SET HERE CLAIMS EXCLUSIVITY ANY MORE, deliberately. Both
// records in this file that did have failed inside five weeks — this one and
// the LAST-dead-door mutant's below, re-measured on ranger-base-5bdkg — and
// both the same way: an arm written for an unrelated clause of D6 reads the
// tail, so it reds on anything that stops the tail being made. That is how an
// exclusivity claim ages, and, as the bullet above shows, also how one is
// wrong on the day it is written — the arms it has to account for are every
// arm in the file, and nothing makes the author of one mutant think about
// them. An "and nothing else" is a claim about the whole file that reads like
// a claim about one arm, which is why it keeps being made and keeps being
// false. A
// count of reddened arms is therefore a fact about how many arms exist, which
// every landing may move, while the claim worth keeping is that the mutant
// reds THIS arm. The sets are recorded with their date because they are
// evidence the arm bites, not because the next reader should expect the same
// numbers.
//
// `--output-sync=target` is NOT pinned by behaviour, and the comment says so
// rather than implying it: removing it reds only the four plan arms, which
// hold the flag as text. What it buys is each door's output in one block
// instead of four interleaved, which is legibility rather than verdict.
func TestQALandedCheckTailIsTheFailedDoorsAndNotASlowGreenSiblings(t *testing.T) {
	t.Parallel()
	tree := ldcTree(t, ldcBatchMakefile())
	out, code := ldcRun(t, tree)
	if code == 0 {
		t.Fatalf("a run over a fixture whose first door fails exited 0\n%s", out)
	}
	if !strings.Contains(out, ldcChatter) {
		t.Fatalf("the slow green door never printed %q — then this fixture does not have the shape the arm is about. Its order is held by a FILE (%s): door-a waits for that witness before it dies, so an ABSENT one means door-b was never forked and a present one means it was forked and still said nothing — which is the fixture, and not the box (ranger-base-5bdkg, and the block at ldcWaitFor)\n%s", ldcChatter, ldcWitnesses(tree, ldcDoorBStarted), out)
	}
	tail := ldcTail(t, out)
	if n := len(tail); n > landCheckTailLines {
		tail = tail[n-landCheckTailLines:]
	}
	said := strings.Join(tail, "; ")
	last := tail[len(tail)-1]
	if !strings.Contains(last, "door-a") || !strings.Contains(last, "*** [") {
		t.Errorf("the last non-empty line is %q — the tail the runner flattens into a bead is %q, and it must END on make's own complaint about the door that died (`*** [Makefile:N: door-a] Error`), not on this script's narration about it (ADR 0088 D1/D6.7)\nfull output:\n%s", last, said, out)
	}
	if !strings.Contains(said, "door-a is unhappy") {
		t.Errorf("the tail the runner flattens into a bead is %q — it does not carry the dead door's OWN output, which is the cause somebody reads (ADR 0088 D1/D6.7)\nfull output:\n%s", said, out)
	}
	if strings.Contains(said, ldcChatter) {
		t.Errorf("the tail the runner flattens into a bead is %q — it carries a GREEN door's output, which is what `-j` puts last and what the serial re-run exists to displace (ADR 0088 D6.7)\nfull output:\n%s", said, out)
	}
}

// ldcSecondDead is what the SECOND dead door prints, and ldcLateChatter what
// the slow GREEN door in the same fixture prints. Both are text that must not
// be in the tail: the first is a cause but not the one D6.7 names, and the
// second is no cause at all.
const (
	ldcSecondDead  = "door-b is unhappy too"
	ldcLateChatter = "door-c is fine and chatty"
)

// ldcTwoDeadMakefile is the shape every other fixture in this file misses: TWO
// doors die in one `-j4` batch. With no `-k` make starts no door after the
// first red, but it does WAIT for the ones already running, so a second door
// that dies while it waits gets its own `*** [Makefile:N: door] Error` line.
// MEASURED 2026-11-22 over this fixture, this box, GNU Make 4.4.1: both lines
// printed, in completion order, and the script narrates `2 door(s) died
// (door-a door-b)`.
//
// door-a dies once door-b has said it is running and door-b a clear second
// after that, so the ORDER of those two lines is the fixture's rather than the
// scheduler's — and since ranger-base-5bdkg that sentence is true: the order
// used to be a `sleep 1` against an immediate `exit 1`, which is a bet on the
// box, and the block at ldcWaitFor has the readings. door-c and door-d are
// slower still and green, which keeps the tail hazard the arm above is about
// present in this one too; nothing asserts THEIR order, so they keep plain
// sleeps.
func ldcTwoDeadMakefile() string {
	return "test: door-a door-b door-c door-d\n" +
		"\t@touch " + ldcArmWitness + "\n" +
		"door-a:\n\t@" + ldcWaitFor(ldcDoorBStarted) + "echo door-a is unhappy; exit 1\n" +
		"door-b:\n\t@touch " + ldcDoorBStarted + "; sleep 2; echo " + ldcSecondDead + "; exit 1\n" +
		"door-c:\n\t@sleep 3; echo " + ldcLateChatter + "; echo more from door-c\n" +
		"door-d:\n\t@sleep 3; echo door-d is fine\n"
}

// ldcStepsIn is ldcPlan's reader over a run that actually RAN: the payload of
// each `step N:` line, in order. Separate from ldcPlan because that one runs
// `--plan` and fatals on a nonzero exit, and every step line worth reading
// here comes out of a run that is red on purpose.
func ldcStepsIn(t *testing.T, out string) []string {
	t.Helper()
	var steps []string
	for _, line := range strings.Split(out, "\n") {
		m := ldcStepLine.FindStringSubmatch(strings.TrimRight(line, "\r"))
		if m == nil {
			continue
		}
		if n, err := strconv.Atoi(m[1]); err != nil || n != len(steps)+1 {
			t.Errorf("step lines are numbered %q after %d steps — the numbering is not the order\n%s", m[1], len(steps), out)
		}
		steps = append(steps, m[2])
	}
	if len(steps) == 0 {
		t.Fatalf("the run printed no step line at all\n%s", out)
	}
	return steps
}

// TestQALandedCheckReRunsTheFirstFailedDoorAloneWhenTwoDied grades the two
// words of D6.7 step 2 that no other fixture in this file can reach: the
// re-run takes the FIRST failed door, and it takes it ALONE.
//
// Both survived mutation until this arm existed (MEASURED 2026-11-22,
// ranger-base-5jpdo, verifying ranger-base-25kki's close): every other
// fixture here kills exactly ONE door, and over a one-door transcript
// `${doors%%$'\n'*}` and `${doors##*$'\n'}` are the same string — so a check
// that re-ran the LAST dead door read `ok` through the whole 18-arm filter.
//
// Why the two words are worth an arm rather than a comment. The re-run is
// what MAKES the tail (D6.7, D1), so which door it names is which cause
// reaches the bead; and re-running more than one door puts the second door's
// output after the first's, which is exactly the interleaving the re-run
// exists to remove, reintroduced from the other end.
//
// MUTATIONS (MEASURED 2026-11-22, `-run LandedCheck`):
//   - `first_door=${doors##*$'\n'}` — the LAST dead door — reds this arm.
//     Before this arm it reddened nothing at all. It reddened NOTHING ELSE on
//     2026-11-22 and it reds two more arms now (re-MEASURED 2026-12-29 over
//     the witness fixtures, same spelling, planted at its own line): the two
//     arms ranger-base-ont3e and ranger-base-0w5bl added since, whose doors
//     recurse — `StripsALevelUnderAnAliasedMake` and
//     `TailNamesTheDoorUnderARecursiveDoor`. make reports a recursive failure
//     twice, so those transcripts hold two dead-door lines as well and the
//     last of them is the inner target. That is the arm-to-mutant claim
//     holding and its exclusivity having aged, not the pin weakening. The
//     dropped-re-run record above drifted the same way and has now been
//     re-measured too (ranger-base-oxym3, which also fixed WHICH mutant that
//     sentence names); neither record claims exclusivity any more, and the
//     reason is at the end of that block. This arm is in that mutant's set as
//     well, for the reason this bullet gives: with no re-run there is no step
//     2 to assert.
//   - ALONE needs a TWO-line mutant, and that is worth saying because the
//     one-line one is EQUIVALENT: `serial_rerun $doors` changes nothing,
//     since `serial_rerun`'s body is `step make … "$1"` and drops every word
//     after the first whatever the caller passes. Widening that to `"$@"` as
//     well — the pair — reds this arm and nothing else. So "alone" is held
//     here by one arm and by that helper's own `"$1"`, which is the cheaper
//     of the two and the reason the one-line mutant reads green.
func TestQALandedCheckReRunsTheFirstFailedDoorAloneWhenTwoDied(t *testing.T) {
	t.Parallel()
	tree := ldcTree(t, ldcTwoDeadMakefile())
	out, code := ldcRun(t, tree)
	if code == 0 {
		t.Fatalf("a run over a fixture whose first two doors fail exited 0\n%s", out)
	}
	// THE FIXTURE CONTROLS. Two doors have to have died, and in this order,
	// or "the FIRST failed door" names nothing and everything below is an
	// assertion about a one-door run.
	a := strings.Index(out, "door-a] Error")
	b := strings.Index(out, "door-b] Error")
	if a < 0 || b < 0 || a > b {
		t.Fatalf("fixture: make's complaints about door-a (at %d) and door-b (at %d) are not both present in that order, so this run has no FIRST failed door to pick. That order is held by a FILE (%s): door-a waits for that witness before it dies and door-b sleeps past it, so an ABSENT witness means door-b was never forked — which is the fixture, and not the box (ranger-base-5bdkg, and the block at ldcWaitFor)\n%s", a, b, ldcWitnesses(tree, ldcDoorBStarted), out)
	}
	// And the SCRIPT saw both of them. Without this, a parser that read one
	// door out of a transcript holding two would satisfy the step assertion
	// below by accident — it would name door-a because door-a is all it found.
	if !strings.Contains(out, "2 door(s) died (door-a door-b)") {
		t.Errorf("the run does not narrate two dead doors in the order make reported them — the parser read fewer doors than the transcript holds, and `the first` is then whichever one it happened to see (ADR 0088 D6.7)\nfull output:\n%s", out)
	}

	steps := ldcStepsIn(t, out)
	if len(steps) != 2 {
		t.Fatalf("the run took %d step(s) (%q), want 2 — the parallel body, then the re-run that makes the tail\n%s", len(steps), steps, out)
	}
	if want := "make --no-print-directory door-a"; steps[1] != want {
		t.Errorf("step 2 is %q, want exactly %q — D6.7 re-runs the FIRST failed door and re-runs it ALONE: the last one would make the tail the wrong cause, and all of them would put one door's output after another's, which is the interleaving the re-run exists to remove\nfull output:\n%s", steps[1], want, out)
	}

	tail := ldcTail(t, out)
	if n := len(tail); n > landCheckTailLines {
		tail = tail[n-landCheckTailLines:]
	}
	said := strings.Join(tail, "; ")
	if last := tail[len(tail)-1]; !strings.Contains(last, "door-a") || !strings.Contains(last, "*** [") {
		t.Errorf("the last non-empty line is %q — the tail the runner flattens into a bead is %q, and with two doors dead it must still END on make's own complaint about the FIRST of them (ADR 0088 D1/D6.7)\nfull output:\n%s", last, said, out)
	}
	if !strings.Contains(said, "door-a is unhappy") {
		t.Errorf("the tail the runner flattens into a bead is %q — it does not carry the first dead door's OWN output, which is the cause somebody reads (ADR 0088 D1/D6.7)\nfull output:\n%s", said, out)
	}
	for _, displaced := range []string{ldcSecondDead, ldcLateChatter} {
		if strings.Contains(said, displaced) {
			t.Errorf("the tail the runner flattens into a bead is %q — it carries %q, which belongs to another door: the re-run is what displaces everything the `-j4` body printed after the first red, and a tail holding two doors' output is the shape D6.7 named (ADR 0088 D6.7)\nfull output:\n%s", said, displaced, out)
		}
	}
}

// TestQALandedCheckADoorGreenWhenReRunAloneIsStillRed: the one new failure
// mode the parallel body creates. A door that dies beside its siblings and
// passes alone is either not safe beside them or a flake, and both are
// findings — so the run is RED and its last line says which door (D6.7).
// Reading that serial green as the verdict would hide it.
//
// The fixture is the FLAKE half, because it is the half that can be made
// deterministic: door-a fails the first time it is ever run in a tree and
// passes afterwards, so the `-j4` body reds and the re-run alone is green,
// with no timing anywhere in it.
//
// MUTATIONS. Exiting with the re-run's own status — the one-line change that
// reads serial green as green — reds this arm alone (MEASURED 2026-11-22).
//
// Dropping the re-run reds it as well, and that is the right coupling: with
// no second make there is no serial verdict to misread. But only under ONE of
// the two readings that sentence used to have, which is why the spelling is
// now fixed in one place — `…TailIsTheFailedDoorsAndNotASlowGreenSiblings`,
// which has the set this file's arms red under each, re-MEASURED 2026-12-29
// (ranger-base-oxym3). Dropping the whole re-run BLOCK, so the parallel
// body's status is the verdict, reds this arm. Deleting the `serial_rerun`
// CALL and nothing else does not: `rerun_rc=0` above it survives, every red
// then falls through to the green-alone `die`, and this arm reads that die —
// it asserts the exit is nonzero and the last line names the door and says
// "green alone", all three of which that mutant still delivers while re-running
// nothing at all. So this arm is coupled to the serial VERDICT and not to the
// second make, and the arm that catches the call-only mutant is
// `…DoesNotReadAnIgnoredErrorAsTheCause`, which reds because a door that
// passed is now reported as a flake. No count here claims exclusivity; the
// reason is at the end of that other arm's block.
func TestQALandedCheckADoorGreenWhenReRunAloneIsStillRed(t *testing.T) {
	t.Parallel()
	mk := "test: door-a door-b\n" +
		"\t@touch " + ldcArmWitness + "\n" +
		"door-a:\n\t@if [ -e door-a-ran-once ]; then echo door-a is fine now; else touch door-a-ran-once; echo door-a is unhappy; exit 1; fi\n" +
		"door-b:\n\t@echo door-b is fine\n"
	out, code := ldcRun(t, ldcTree(t, mk))
	if code == 0 {
		t.Fatalf("a door that died under -j4 and passed when re-run alone was read as GREEN — that is the one failure mode this shape creates, and it is a finding (ADR 0088 D6.7)\n%s", out)
	}
	last := ldcTail(t, out)
	if l := last[len(last)-1]; !strings.Contains(l, "door-a") || !strings.Contains(l, "green alone") {
		t.Errorf("the last non-empty line is %q — it must name the door and say it was red under -j4 and green alone, because that sentence is the whole of what reaches the bead (ADR 0088 D1/D6.7)\nfull output:\n%s", l, out)
	}
}

// TestQALandedCheckDoesNotReadAnIgnoredErrorAsTheCause: a recipe line
// prefixed `-` whose command fails is reported by make as `[Makefile:N: door]
// Error 1 (ignored)` — no `***`, and the door did not fail. Picking that line
// as the cause would re-run a door that PASSED, which then reports as "red
// under -j4 and green alone": a wrong finding on a bead rather than a missed
// one, which is why the script guards it twice (the `***` in the pattern and
// an `(ignored)` exclusion) and why this arm pins the pair rather than either.
//
// MUTATION (MEASURED 2026-11-22): dropping EITHER guard alone survives this
// arm, because the other still excludes the line; dropping both reds it, and
// reds nothing else. That is the arm doing what its last sentence claims.
func TestQALandedCheckDoesNotReadAnIgnoredErrorAsTheCause(t *testing.T) {
	t.Parallel()
	mk := "test: door-ignored door-real\n" +
		"\t@touch " + ldcArmWitness + "\n" +
		"door-ignored:\n\t-@echo door-ignored shrugs; exit 1\n" +
		"door-real:\n\t@sleep 1; echo door-real is unhappy; exit 1\n"
	out, code := ldcRun(t, ldcTree(t, mk))
	if code == 0 {
		t.Fatalf("a run whose second door really failed exited 0\n%s", out)
	}
	if !strings.Contains(out, "(ignored)") {
		t.Fatalf("make printed no `(ignored)` line — then this fixture is not the shape the arm is about\n%s", out)
	}
	if strings.Contains(out, "green alone") {
		t.Errorf("the check re-ran the IGNORED door, found it green, and reported a door red under -j4 and green alone — that is a wrong finding, not a missed one\n%s", out)
	}
	tail := ldcTail(t, out)
	if l := tail[len(tail)-1]; !strings.Contains(l, "door-real") {
		t.Errorf("the last non-empty line is %q — the cause is `door-real`, the only door that actually failed\nfull output:\n%s", l, out)
	}
}

// ldcRecursiveMakefile is the fixture for the class below: ONE door, whose
// recipe runs make again. `$(MAKE)` and not a spelled `make`, because that is
// how a recursive door is written — NOT because the spelling is what produces
// the level prefix. MEASURED 2026-12-29: a bare `make` in a recipe prints
// `make[1]: *** [...]` exactly as `$(MAKE)` does, because make exports
// `MAKELEVEL=1` into every recipe environment and the child reads it there. So
// the class this arm is about is wider than `$(MAKE)` — any recipe that runs a
// make at all is in it — and the fixture takes the narrower, conventional
// spelling only because it is the one a door would be written in.
//
// `--no-print-directory` is spelled on the inner make as well, so that the
// fixture is not merely the directory-announcing shape
// TestQALandedCheckTailNamesTheDoorUnderAParentMake already holds: what is
// under test here is the level prefix on an ERROR line, which that option does
// not suppress and never did.
const ldcRecursiveMakefile = "test: door-a\n" +
	"\t@touch " + ldcArmWitness + "\n" +
	"door-a:\n\t@$(MAKE) --no-print-directory inner\n" +
	"inner:\n\t@echo " + ldcRecursiveCause + "; exit 1\n"

// ldcRecursiveCause is what the innermost recipe prints: the cause a reader of
// the bead is owed, and the text that was absent from the tail before
// ranger-base-ont3e.
const ldcRecursiveCause = "inner is unhappy"

// TestQALandedCheckTailNamesTheDoorUnderARecursiveDoor is the `(ignored)`
// arm's class one step over (ranger-base-ont3e): a transcript line the parser
// reads as a door name that is not one. A door whose recipe runs `$(MAKE)`
// makes make report the failure TWICE, and the inner report carries its
// recursion level —
//
//	make[1]: *** [Makefile:6: inner] Error 1
//	make: *** [Makefile:4: door-a] Error 2
//
// — so the parser's strip, which starts at the FIRST open bracket, started at
// the bracket in `make[1]`. MEASURED 2026-12-29 (GNU Make 4.4.1 on linux, this
// fixture): the first line became `1]: *** [Makefile:6: inner] Error 1`, the
// next sub left `1`, and `1` was then the first dead door — so step 2 was
// `make --no-print-directory 1` and the tail that reached the bead was `make:
// *** No rule to make target '1'.  Stop.`
//
// The verdict was RED throughout, and correctly, which is why this is a pin
// about the TAIL and not about the exit code. What was lost is the CAUSE, and
// the cause is the whole of what D1/D6.7 promise the last lines carry — the
// bead a human reads five hours later would have named a goal nobody wrote.
//
// NOT REACHABLE OVER THIS REPO'S OWN MAKEFILE, which names `$(MAKE)` in no
// recipe at all, and that is the argument for a planted fixture rather than a
// reading of the tree: the first recursive door anyone writes reaches it, and
// nothing else in the suite would say so. It is the same "a wrong finding
// rather than a missed one" shape the `(ignored)` pair guards — there the
// invented door is one that PASSED, here it is one that does not exist.
//
// WHAT IS ASSERTED IS THE INNERMOST TARGET, not `door-a`. The script's own
// header argues for that one level up ("the door that dies is usually a
// prerequisite of one of them and not one of them … re-running the named door
// is both more precise and shorter than re-running its parent") and the
// argument does not change under recursion: a door that is `$(MAKE) test-arm1`
// is best re-run as `test-arm1`. Where the inner target is NOT a goal of this
// Makefile — `$(MAKE) -C subdir` — the re-run dies at make's own `No rule to
// make target`, which is loud and is the residual the script's header already
// names for every other name it derives.
//
// MUTATION (MEASURED 2026-12-29, `-run LandedCheck` over every arm in this
// file): dropping the level strip — the parser exactly as it shipped — reds
// this arm and the aliased one below, and nothing else. Baseline green three
// times over.
func TestQALandedCheckTailNamesTheDoorUnderARecursiveDoor(t *testing.T) {
	t.Parallel()
	out, code := ldcRun(t, ldcTree(t, ldcRecursiveMakefile))
	if code == 0 {
		t.Fatalf("a run over a fixture whose one door recurses into a failing target exited 0\n%s", out)
	}
	// THE FIXTURE CONTROL, and it is the whole of what makes this arm about
	// the level prefix: make must really have printed one. Without this the
	// assertions below would pass over any ordinary one-door red, and the arm
	// would be a duplicate of the baseline that reds for no reason of its own.
	if !strings.Contains(out, "[1]: *** [") {
		t.Fatalf("fixture: make printed no level-prefixed `*** [` line, so this run is not the recursive shape the arm is about — the sub-make did not recurse, or this make spells its level differently\n%s", out)
	}

	steps := ldcStepsIn(t, out)
	if len(steps) != 2 {
		t.Fatalf("the run took %d step(s) (%q), want 2 — the parallel body, then the re-run that makes the tail\n%s", len(steps), steps, out)
	}
	if want := "make --no-print-directory inner"; steps[1] != want {
		t.Errorf("step 2 is %q, want exactly %q — the door name is read out of a sub-make's error line, whose first bracket is the one in `make[1]`, so a strip that starts there re-runs a goal nobody wrote (ranger-base-ont3e)\nfull output:\n%s", steps[1], want, out)
	}

	tail := ldcTail(t, out)
	if n := len(tail); n > landCheckTailLines {
		tail = tail[n-landCheckTailLines:]
	}
	said := strings.Join(tail, "; ")
	if strings.Contains(said, "No rule to make target") {
		t.Errorf("the tail the runner flattens into a bead is %q — it is make refusing a goal the parser invented, and a human reads that five hours later as the cause of a red landing (ADR 0088 D1/D6.7, ranger-base-ont3e)\nfull output:\n%s", said, out)
	}
	if !strings.Contains(said, ldcRecursiveCause) {
		t.Errorf("the tail the runner flattens into a bead is %q — it does not carry %q, the innermost recipe's own output, which is the cause somebody reads (ADR 0088 D1/D6.7)\nfull output:\n%s", said, ldcRecursiveCause, out)
	}
	if last := tail[len(tail)-1]; !strings.Contains(last, "inner") || !strings.Contains(last, "*** [") {
		t.Errorf("the last non-empty line is %q — it must be make's own complaint naming the target that died under the recursion\nfull output:\n%s", last, out)
	}
}

// ldcGmake links a real make into a fresh directory under the basename
// `gmake` and returns that absolute path — the aliased make the arm below
// recurses through.
//
// IT PROBES THE LINK INSTEAD OF TRUSTING LookPath, and that is the whole of
// this helper. On macOS `exec.LookPath("make")` answers `/usr/bin/make`, which
// is not make: it is Xcode's xcrun shim, and the shim dispatches on argv[0].
// Invoked through a link called `gmake` it asks xcode-select for a tool of
// THAT name, prints `xcode-select: Failed to locate 'gmake'` and exits 72 —
// so make never runs, no `gmake[1]` line is ever printed, and this arm reds on
// its own fixture guard having measured nothing. MEASURED 2026-12-29 on
// ci.yml's macos arm-2 leg (GitHub run 52459647013, job 162285173631, Xcode
// 26.6): `gmake: error: … -find gmake … failed`, then `make: *** [door-a]
// Error 72`; it was the last red on that matrix (ranger-base-1jj1g).
//
// `xcrun -f make` names the make BEHIND the shim, which is an ordinary GNU
// make and prints the basename it was invoked as like any other. The probe is
// what CHOOSES it, rather than a `runtime.GOOS == "darwin"` branch: what this
// arm needs is a binary that RUNS under another basename, which is a property
// of the binary and not of the GOOS — a vendor make shimmed the same way on
// some other platform is the same bug and the same answer. `gmake --version`
// is the discriminator because the shim fails it the same way it fails
// everything (nonzero, no make output) and every real make passes it.
//
// Candidates are tried in that order, so on linux the first one is taken and
// nothing else is ever exec'd. Where none passes, the arm SKIPS naming each
// candidate and why it was refused — a skip and not a red, which is the one
// property worth stating: a venue whose make cannot be aliased at all costs
// this arm's reading on THAT venue and never a red landing, and the arm still
// grades the strip in full on every linux leg. The skip names the reason
// because a skip nobody reads is indistinguishable from a green.
//
// MEASURED 2026-12-29 on this box (GNU Make 4.4.1, linux), the macos
// discriminator moved here as a shim that dispatches on argv[0] the way
// Xcode's does: HEAD's LookPath-only copy reds on the fixture guard with
// `make: *** [Makefile:4: door-a] Error 72` — the leg's red, reproduced — and
// this copy skips where the shim is the only make and PASSES where a real one
// is reachable as a later candidate, which is the shape `xcrun -f make` puts
// macOS in. The shim stands in for the dispatch and for nothing else; whether
// the runner's `xcrun -f make` resolves is the macos leg's to answer, and the
// two answers are "the arm runs" and "the arm skips".
//
// THE RESIDUAL: a seat that reads only a green macos leg cannot tell a run
// from a skip. `-v` on that leg is what distinguishes them.
func ldcGmake(t *testing.T) string {
	t.Helper()
	var tried []string
	for _, cand := range ldcMakeCandidates() {
		gmake := filepath.Join(t.TempDir(), "gmake")
		if err := os.Symlink(cand, gmake); err != nil {
			tried = append(tried, fmt.Sprintf("%s: link: %v", cand, err))
			continue
		}
		out, err := exec.Command(gmake, "--version").CombinedOutput()
		if err != nil {
			tried = append(tried, fmt.Sprintf("%s: `gmake --version`: %v: %s", cand, err, strings.TrimSpace(string(out))))
			continue
		}
		return gmake
	}
	t.Skipf("no make on this box runs under the basename `gmake` (an xcrun-style shim dispatches on argv[0] and refuses): %s", strings.Join(tried, "; "))
	return ""
}

// ldcMakeCandidates names the makes ldcGmake probes, in the order it probes
// them: the one on PATH, then — where an xcrun exists to ask — the one behind
// the shim that PATH's usually is on darwin, then a `gmake` somebody has
// already installed under that name. Each is absolute and deduplicated, since
// on a box with GNU make installed as `gmake` and symlinked to `make` the
// first and last are one file.
func ldcMakeCandidates() []string {
	var cands []string
	add := func(p string) {
		if p == "" {
			return
		}
		for _, c := range cands {
			if c == p {
				return
			}
		}
		cands = append(cands, p)
	}
	if p, err := exec.LookPath("make"); err == nil {
		add(p)
	}
	if out, err := exec.Command("xcrun", "-f", "make").Output(); err == nil {
		add(strings.TrimSpace(string(out)))
	}
	if p, err := exec.LookPath("gmake"); err == nil {
		add(p)
	}
	return cands
}

// ldcAliasedMakeTree plants the fixture for the arm below: a tree holding a
// Makefile whose one door recurses through a make called `gmake`, into a
// target whose name is the digits `12`. It returns the tree.
//
// A SYMLINK TO THE REAL MAKE, not a shim: the subject is make's own reporting
// under another basename, so anything that is not make would be answering the
// question for it. It also costs nothing — a symlink is not a freshly written
// executable, so ADR 0085's first-exec assessment is not in this arm at all.
// The link is named by ABSOLUTE path in the recipe rather than put on PATH,
// which is the stronger spelling of the same fact: MEASURED 2026-12-29, make
// prints the BASENAME of how it was invoked, so an absolute path to a link
// called `gmake` still prints `gmake[1]`.
//
// Skipped where no make on the box runs under that basename at all, the same
// way ldcNoOutputSyncPath skips — see ldcGmake, which is where the resolution
// and its one measured trap live.
func ldcAliasedMakeTree(t *testing.T) string {
	t.Helper()
	gmake := ldcGmake(t)
	root := t.TempDir()
	mk := "test: door-a\n" +
		"\t@touch " + ldcArmWitness + "\n" +
		"door-a:\n\t@" + gmake + " --no-print-directory 12\n" +
		"12:\n\t@echo " + ldcAliasedCause + "; exit 1\n"
	if err := os.WriteFile(filepath.Join(root, "Makefile"), []byte(mk), 0o644); err != nil {
		t.Fatalf("write Makefile: %v", err)
	}
	return root
}

// ldcAliasedCause is what that fixture's innermost recipe prints.
const ldcAliasedCause = "twelve is unhappy"

// ldcNumericTarget matches make's error line for that fixture's numeric target
// under BOTH spellings make has for one. GNU Make 4.x prefixes the file and
// line it is reporting from — `*** [Makefile:6: 12] Error 1` — and 3.81, which
// is what macOS ships, does not: `*** [12] Error 1` (MEASURED 2026-12-29,
// ci.yml's macos arm-2 leg, `make: *** [door-a] Error 72`, no prefix).
//
// THE CONTROL IS FOR THE TARGET, so it must not also be a control on the make
// version: a fixture guard that reds on a venue's make spelling has measured
// nothing about the strip, which is the one thing this arm exists to grade.
// The script reads both spellings for the same reason and says so in
// failed_doors' header — it takes the text after the LAST `: ` inside the
// brackets only where there IS one.
var ldcNumericTarget = regexp.MustCompile(`\*\*\* \[(Makefile:[0-9]+: )?12\] Error`)

// TestQALandedCheckStripsALevelUnderAnAliasedMake grades the ONE word of that
// strip the arm above cannot reach: the program name is MATCHED and not
// spelled. What make prints before the level is the basename of `$(MAKE)`,
// which need not be `make` — `gmake` is the usual other one, and on a box with
// GNU make installed beside a vendor make it is the only one. The arm above
// recurses through `$(MAKE)`, which here IS `make`, so a strip anchored to a
// literal `make` satisfies that arm and hands this one back the old parser's
// `1`.
//
// MUTATION (MEASURED 2026-12-29, three runs each, `-run LandedCheck` over
// every arm in this file): `^make\[[0-9]+\]: ` reds this arm alone. Baseline
// green three times.
//
// THE NUMERIC TARGET IS A CONTROL AND NOT A SECOND PIN, and that is worth
// saying because the fixture reads like two arms in one. The inner target is
// named `12`, so make prints `gmake[1]: *** [Makefile:6: 12] Error 1`, or on
// a 3.81 like the one macOS ships `gmake[1]: *** [12] Error 1` — which is what
// ldcNumericTarget is for. Either way it is a
// level and a numerically-named target on one line, which is the shape that
// would catch a strip widened past the digits. It does not: widening `[0-9]+`
// to `.*`, or `[^][]*` to `.*`, reds NOTHING here or anywhere else in this
// file (MEASURED 2026-12-29, both mutants, every arm). They are equivalent
// because a make error line carries exactly one `]: `, so a greedy `.*`
// bounded by `\]: ` lands where a narrow one does, and a target name holding
// `]: ` is not a thing make can be given. The control is kept anyway — it
// costs one fixture and no extra run, and that equivalence is a property of
// MAKE'S output format rather than of the script, so it is the kind of thing
// that holds until it does not. What it must never be read as is a
// mutation-tested invariant; the script's header says so in the same words.
func TestQALandedCheckStripsALevelUnderAnAliasedMake(t *testing.T) {
	t.Parallel()
	tree := ldcAliasedMakeTree(t)
	out, code := ldcRun(t, tree)
	if code == 0 {
		t.Fatalf("a run over a fixture recursing through `gmake` into a failing target `12` exited 0\n%s", out)
	}
	// THE FIXTURE CONTROLS, both of them, because either one failing silently
	// turns this arm back into the one above. make must have printed the level
	// under the ALIASED name, and the target it names must be the digits.
	if !strings.Contains(out, "gmake[1]: *** [") {
		t.Fatalf("fixture: no `gmake[1]: *** [` line — the recursion did not go through the aliased make, or this make does not print the basename it was invoked as\n%s", out)
	}
	if !ldcNumericTarget.MatchString(out) {
		t.Fatalf("fixture: no `*** [12] Error` line under either spelling make has for it (%s) — the inner target make is reporting on is not the numeric one this arm is about\n%s", ldcNumericTarget, out)
	}

	steps := ldcStepsIn(t, out)
	if len(steps) != 2 {
		t.Fatalf("the run took %d step(s) (%q), want 2\n%s", len(steps), steps, out)
	}
	if want := "make --no-print-directory 12"; steps[1] != want {
		t.Errorf("step 2 is %q, want exactly %q — the level strip must take `gmake[1]: ` and leave the target `12`, so the program name before the level is MATCHED and not spelled: what make prints there is the basename of $(MAKE), and anchored to a literal `make` this strip takes nothing and the parser is back to re-running a goal called `1` (ranger-base-ont3e)\nfull output:\n%s", steps[1], want, out)
	}

	tail := ldcTail(t, out)
	if n := len(tail); n > landCheckTailLines {
		tail = tail[n-landCheckTailLines:]
	}
	if said := strings.Join(tail, "; "); !strings.Contains(said, ldcAliasedCause) || strings.Contains(said, "No rule to make target") {
		t.Errorf("the tail the runner flattens into a bead is %q — it must carry %q, the numeric target's own output, and never make refusing a goal the parser invented\nfull output:\n%s", said, ldcAliasedCause, out)
	}
}

// TestQALandedCheckARedThatNamesNoDoorIsStillRed: the parser is now between
// the body's red and the verdict, so it is a place a green could come back
// from. A goal with no rule is the live shape of it — make refuses it and
// prints no `*** [Makefile:N: <door>] Error` line at all — and the run must
// still be red, and say that nothing could be named.
func TestQALandedCheckARedThatNamesNoDoorIsStillRed(t *testing.T) {
	t.Parallel()
	mk := "test: door-missing\n\t@touch " + ldcArmWitness + "\n"
	out, code := ldcRun(t, ldcTree(t, mk))
	if code == 0 {
		t.Fatalf("a red body from which no door could be parsed exited 0 — never green (ADR 0088 D6.7)\n%s", out)
	}
	if !strings.Contains(out, "no door can be named") {
		t.Errorf("the red does not say that no door could be named, so the bead would carry make's refusal with no sentence about why nothing was re-run:\n%s", out)
	}
}

// TestQALandedCheckIgnoresAnInheritedMakeEnvironment: make takes options out
// of MAKEFLAGS and GNUMAKEFLAGS, so a caller that is itself a make — or any
// shell that exported one — would otherwise decide what this check does. An
// inherited `-n` is the bad one: every door prints and none runs, and the
// check exits 0, which is a green over an empty room.
func TestQALandedCheckIgnoresAnInheritedMakeEnvironment(t *testing.T) {
	t.Parallel()
	mk := "test: door-a\n" +
		"\t@touch " + ldcArmWitness + "\n" +
		"door-a:\n\t@touch door-a-ran\n"
	for _, env := range []string{"MAKEFLAGS=-n", "GNUMAKEFLAGS=-n", "MAKEFLAGS=--dry-run"} {
		tree := ldcTree(t, mk)
		out, code := ldcRunEnv(t, tree, []string{env})
		if code != 0 {
			t.Errorf("a run under %s exited %d, want 0\n%s", env, code, out)
			continue
		}
		if _, err := os.Stat(filepath.Join(tree, "door-a-ran")); err != nil {
			t.Errorf("a run under %s ran no door (%v) and still exited 0 — the environment turned the check into a green over an empty room", env, err)
		}
	}
}

// TestQALandedCheckIgnoresAnInheritedKeepGoing is the other half: `-k` runs
// every remaining door after the first red. The tail no longer turns on it —
// since D6.7 the tail is made by the serial re-run — so what an inherited
// `-k` costs is the body's own fail-fast: the doors behind the first batch
// would all run, for no verdict, on a box the judge shares with the seats
// this exists to protect. Scrubbed, they do not.
func TestQALandedCheckIgnoresAnInheritedKeepGoing(t *testing.T) {
	t.Parallel()
	tree := ldcTree(t, ldcBatchMakefile())
	out, code := ldcRunEnv(t, tree, []string{"MAKEFLAGS=-k"})
	if code == 0 {
		t.Fatalf("a run under MAKEFLAGS=-k over a fixture whose first door fails exited 0\n%s", out)
	}
	for _, door := range ldcLateDoors {
		if _, err := os.Stat(filepath.Join(tree, door+"-ran")); err == nil {
			t.Errorf("MAKEFLAGS=-k carried the run past the failing door — %s ran, and it is behind the first batch of four (ADR 0088 D6.7)\nfull output:\n%s", door, out)
		}
	}
	tail := ldcTail(t, out)
	if l := tail[len(tail)-1]; !strings.Contains(l, "door-a") {
		t.Errorf("the last non-empty line under MAKEFLAGS=-k is %q — the re-run's own tail must survive an inherited -k (ADR 0088 D1/D6.7)\nfull output:\n%s", l, out)
	}
}

// TestQALandedCheckTailNamesTheDoorUnderAParentMake: MAKELEVEL set makes make
// announce the directory it enters and, last of all, the one it leaves — so
// the last line of output is a PATH where the door's name belongs. This pin
// red exactly that way when the suite first ran it under `make test-arm2`,
// which is the only reason the scrub and `--no-print-directory` are in the
// script.
func TestQALandedCheckTailNamesTheDoorUnderAParentMake(t *testing.T) {
	t.Parallel()
	mk := "test: door-a\n" +
		"\t@touch " + ldcArmWitness + "\n" +
		"door-a:\n\t@echo door-a is unhappy; exit 1\n"
	out, code := ldcRunEnv(t, ldcTree(t, mk), []string{"MAKELEVEL=1"})
	if code == 0 {
		t.Fatalf("a run under MAKELEVEL=1 over a failing fixture exited 0\n%s", out)
	}
	tail := ldcTail(t, out)
	last := tail[len(tail)-1]
	if strings.Contains(last, "irectory") || !strings.Contains(last, "door-a") {
		t.Errorf("under MAKELEVEL=1 the last non-empty line is %q — it must name the door that died, not the directory make left\nfull output:\n%s", last, out)
	}
}

// ldcNoOutputSyncPath plants a `make` that refuses `--output-sync` the way
// GNU Make 3.81 does and returns the environment that puts it in front: the
// macos venue's one axis, on a box whose own make is 4.x.
//
// A SHIM AND NOT A SKIP, because the alternative is the weakness that made
// this class expensive. D6.8's whole content is what the script does where
// make lacks that option, and the only honest venue for it is a macos CI leg
// — which on this repo had been red for 50 days with nobody reading it
// (ranger-base-xvmxg), and which is the same "its only venue is a leg nobody
// reads" shape as `make tmpdir-check`'s class. So the discriminator is moved
// instead: the shim answers the PROBE as 3.81 answers it and execs the real
// make for everything else, which is exactly the one divergence under test.
// It does not emulate 3.81 in any other respect and does not claim to — its
// error-line spelling is this box's make's, and what that costs is said in
// docs/notes.d/ranger-base-0w5bl.md.
//
// `#!/bin/sh` and a POSIX body (ranger-base-5syu4's pin), the real make found
// by absolute path so the shim does not exec itself, and through
// WriteExecutable like every other planted shim here. No deadline is asserted
// anywhere in the arm below, so the first-exec cost ADR 0085 prices is a cost
// and not a flake.
func ldcNoOutputSyncPath(t *testing.T) []string {
	t.Helper()
	realMake, err := exec.LookPath("make")
	if err != nil {
		t.Skipf("no make on PATH: %v", err)
	}
	dir := t.TempDir()
	shim := "#!/bin/sh\n" +
		"# Stands in for a GNU Make older than 4.0, where --output-sync does not\n" +
		"# exist (it arrived in 4.0, and macOS ships 3.81). Everything else is the\n" +
		"# real make: the one divergence is the one under test.\n" +
		"for a in \"$@\"; do\n" +
		"  case $a in\n" +
		"    --output-sync*)\n" +
		"      printf '%s: unrecognized option %s\\n' \"$0\" \"$a\" >&2\n" +
		"      printf 'Usage: make [options] [target] ...\\n' >&2\n" +
		"      exit 2 ;;\n" +
		"  esac\n" +
		"done\n" +
		"exec " + realMake + " \"$@\"\n"
	if err := WriteExecutable(filepath.Join(dir, "make"), []byte(shim), 0o755); err != nil {
		t.Fatalf("plant the make shim: %v", err)
	}
	return []string{"PATH=" + dir + string(os.PathListSeparator) + os.Getenv("PATH")}
}

// TestQALandedCheckRunsWhereMakeHasNoOutputSync is D6.8: on a make without
// `--output-sync` the flag is DROPPED and the run goes ahead, rather than
// dying at `unrecognized option` before a single door has run.
//
// WHAT IT COST BEFORE (MEASURED on run 52445364640's macos arm 2, GNU Make
// 3.81 from Xcode 26.6, ranger-base-0w5bl): make printed `unrecognized option
// '--output-sync=target'`, its usage, and exited 2 — so NO DOOR RAN, and all
// ten of this file's real-run arms reddened on their own fixture guards,
// which was those guards working. The shipped judge would not have judged a
// darwin box at all, and ADR 0088 D3 is "bwrap on Linux and sandbox-exec on
// darwin".
//
// The fixture is the batch shape, so this arm grades the whole red path and
// not merely the step line: the doors behind the first batch of four must
// still not start, and the tail must still be the dead door's own complaint
// plus make's line naming it. Interleaving is what the dropped flag costs,
// and it costs it to a transcript — the tail is MADE by the serial re-run
// (D6.7), which is why the verdict and the bead's three lines are untouched.
func TestQALandedCheckRunsWhereMakeHasNoOutputSync(t *testing.T) {
	t.Parallel()
	tree := ldcTree(t, ldcBatchMakefile())
	out, code := ldcRunEnv(t, tree, ldcNoOutputSyncPath(t))
	if code == 0 {
		t.Fatalf("a run behind a make that refuses --output-sync, over a fixture whose first door fails, exited 0\n%s", out)
	}
	// THE FIXTURE CONTROL, and it is the whole of what makes this arm about
	// D6.8: the script has to have SEEN a make without the option. Without
	// this line a shim that never got in front of the real make would leave
	// every assertion below passing for the ordinary reason.
	if !strings.Contains(out, "no `--output-sync`") {
		t.Fatalf("the run does not say it found a make without `--output-sync` — then the shim is not in front and this arm is a second copy of the arms above\n%s", out)
	}
	steps := ldcStepsIn(t, out)
	if len(steps) != 2 {
		t.Fatalf("the run took %d step(s) (%q), want 2 — the parallel body, then the re-run that makes the tail\n%s", len(steps), steps, out)
	}
	if strings.Contains(steps[0], "--output-sync") {
		t.Errorf("step 1 is %q — it still carries the option this make refuses, so the run dies at `unrecognized option` before a door runs (ADR 0088 D6.8)\n%s", steps[0], out)
	}
	if !strings.Contains(steps[0], "-j4") {
		t.Errorf("step 1 is %q — dropping the option must not drop the job count with it: D6.7's growth law is the `-j`, and `--output-sync` is legibility (ADR 0088 D6.8)\n%s", steps[0], out)
	}
	if strings.Contains(steps[0], "  ") {
		t.Errorf("step 1 is %q — the dropped option left an empty word in the argv, and an empty word is a make GOAL (ADR 0088 D6.8)\n%s", steps[0], out)
	}
	for _, door := range ldcLateDoors {
		if _, err := os.Stat(filepath.Join(tree, door+"-ran")); err == nil {
			t.Errorf("%s ran — it is behind the first batch of four, so the run carried on past the red (ADR 0088 D6.7)\nfull output:\n%s", door, out)
		}
	}
	if _, err := os.Stat(filepath.Join(tree, ldcArmWitness)); err == nil {
		t.Errorf("the run executed the `test:` recipe (%s exists) — those are the suite arms (ADR 0088 D6)", ldcArmWitness)
	}
	tail := ldcTail(t, out)
	if n := len(tail); n > landCheckTailLines {
		tail = tail[n-landCheckTailLines:]
	}
	said := strings.Join(tail, "; ")
	if last := tail[len(tail)-1]; !strings.Contains(last, "door-a") || !strings.Contains(last, "*** [") {
		t.Errorf("the last non-empty line is %q — the tail the runner flattens into a bead is %q, and dropping `--output-sync` may not cost the tail: it is MADE by the serial re-run, not by the body's output discipline (ADR 0088 D1/D6.7/D6.8)\nfull output:\n%s", last, said, out)
	}
	if strings.Contains(said, ldcChatter) {
		t.Errorf("the tail the runner flattens into a bead is %q — it carries a GREEN door's output, which is what the serial re-run exists to displace and what interleaving must not put back (ADR 0088 D6.7/D6.8)\nfull output:\n%s", said, out)
	}
	// AND THE CONTROL, where this box can give one: with the shim out of the
	// way the same fixture must spell the option. On a venue whose own make
	// is pre-4.0 there is nothing to control against — the box IS the venue —
	// and ldcParallelStep's probe says which of the two this is.
	if !ldcMakeTakesOutputSync() {
		t.Log("this box's own make takes no --output-sync either, so the control below is the same reading as the arm; the venue is the box")
		return
	}
	plain, _ := ldcRun(t, ldcTree(t, ldcBatchMakefile()))
	if !strings.Contains(plain, "--output-sync=target") {
		t.Errorf("the same fixture run WITHOUT the shim spells no `--output-sync=target` on a box whose make takes it — then the arm above is not about the shim\n%s", plain)
	}
}

// TestQALandedCheckReadsADoubleColonTestRule: make prints a double-colon rule
// as `test:: <prerequisites>`, and a scan that stripped one colon would plan
// the goal `:`. That reds loudly rather than quietly, which is why this arm
// asserts the planned goals and not merely the exit code.
func TestQALandedCheckReadsADoubleColonTestRule(t *testing.T) {
	t.Parallel()
	mk := "test:: door-a door-b\n" +
		"\t@touch " + ldcArmWitness + "\n" +
		"door-a:\n\t@:\n" +
		"door-b:\n\t@:\n"
	steps := ldcPlan(t, ldcTree(t, mk))
	want := ldcParallelStep("door-a", "door-b")
	if len(steps) != 2 || steps[0] != want {
		t.Errorf("planned %q over a `test::` rule, want step 1 %q — a derivation stripping one colon plans the goal `:`", steps, want)
	}
}

// TestQALandedCheckDropsTheOrderOnlySeparator: `test: door-a | door-b` makes
// door-b an ORDER-ONLY prerequisite — still a prerequisite, still a goal this
// check must run — but `|` is punctuation and not one. make's own data base
// prints the separator verbatim (`test: door-a | door-b`), so a derivation
// that scanned the line as plain words would plan `make … door-a | door-b`,
// and that is not three words to a real make invocation: it is `make
// door-a`, a shell pipe, and a bare `|` make reads as a goal of its own,
// which dies at "No rule to make target '|'. Stop." — a landing read red
// over a Makefile spelling, the one failure mode this script's header says
// the derivation exists to avoid (ranger-base-nr3qf finding 1, escaped from
// ranger-base-r3pqf).
func TestQALandedCheckDropsTheOrderOnlySeparator(t *testing.T) {
	t.Parallel()
	mk := "test: door-a | door-b\n" +
		"\t@touch " + ldcArmWitness + "\n" +
		"door-a:\n\t@:\n" +
		"door-b:\n\t@:\n"
	steps := ldcPlan(t, ldcTree(t, mk))
	want := ldcParallelStep("door-a", "door-b")
	if len(steps) != 2 || steps[0] != want {
		t.Errorf("planned %q over a `test: door-a | door-b` rule, want step 1 %q — the order-only separator is not a goal and a derivation that plans it fails `make` outright", steps, want)
	}
}
