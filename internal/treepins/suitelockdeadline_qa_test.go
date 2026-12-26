package treepins

// QA pins for ranger-base-4psg2 — the suite-lock self-test's arms must not
// decide on how fast a fork got scheduled.
//
// THE DEFECT. Arms 4 and 5 of `scripts/suite-lock.sh --self-test` asserted
// that a `-run` filtered suite and a single-package run take NO slot, and
// asked it like this:
//
//	if wait_file "$tmp/m4" 5 && [ "$(slot_of "$tmp/m4")" = none ]; then
//
// The claim is about the marker's VALUE. The measurement was about a forked
// holder being scheduled inside five wall-clock seconds, and on a loaded box
// those are different questions.
//
// MEASURED 2026-09-11, darwin/arm64, with both suite slots held by two real
// crew suites (`scripts/suite-lock.sh --status` named the two seats), `make
// test` in a third worktree:
//
//	FAIL  unlocked: a -run filtered suite takes no slot:
//	      marker 'none' after 5s with both slots held
//	suite-lock --self-test: FAILED
//	make: *** [verify-suite-lock] Error 1
//
// The marker already said `none` — the arm's own claim, TRUE. Only the
// deadline had expired, so the `&&` short-circuited and the arm reported its
// true reading as a failure. `make test` runs verify-suite-lock as a prereq,
// so that reds the WHOLE suite before a single Go test runs, with a message
// about lock slots — the least likely thing a reader connects to their diff.
// `make verify-suite-lock` alone, minutes later, same tree, slots still held:
// all arms ok.
//
// THE FIX, and therefore what these two arms hold:
//
//  1. no arm carries its own wall-clock number any more. One `fork_s`
//     backstop, generous on purpose, because nothing in that self-test TIMES
//     a lock operation — the deadline is there for a holder that never ran at
//     all, and it is spent only by an arm that is already failing. Arm 1 here
//     reads the source, because the regression is a literal digit and no
//     execution can distinguish a 5 from a 60 on an idle box.
//  2. the arms that can read BOTH answers do. A holder answers by writing its
//     marker or by announcing that it is queued; waiting for either is what
//     takes the scheduler out of the verdict. Arm 2 here proves it by
//     execution: it breaks the library so a filtered run IS queued, and
//     requires arm 4 to fail SAYING it queued — the evidence, not a timeout.
//
// Arm 2 is what keeps arm 1 from being satisfiable by a self-test that waits
// generously and then decides nothing at all.
//
// THE SECOND SPELLING (ranger-base-1p4ig). Arm 1 reads wait_file/wait_answer
// ARGUMENTS, so it could only ever see a deadline that was written as one.
// Four arms held the identical defect where the deadline was a statement:
//
//	"$tmp/holder.sh" ... "$tmp/m3" ... &
//	sleep 2
//	...
//	if [[ $m3_log =~ $waiting_re ]]; then   # reads m3.log ONCE, no backstop
//
// m3.log does not exist until the forked holder has started, sourced the lib
// and reached its first sweep. A fork that had not been scheduled inside those
// two seconds printed
//
//	FAIL  queue: the waiting line names the holding worktree: got:
//
// with the arm's claim TRUE and only the wall clock disagreeing — 4psg2's
// finding exactly, at 2s where 4psg2 measured a fork missing 5. The other
// three (the queue control, the negative-POSSE_SUITE_SLOTS arm, the orphan
// arm's waiter) failed only in the SAFE direction: each slept and then read an
// ABSENCE, so a fork too slow to have queued yet counted as proof it had been
// refused — a false pass by an arm that had stopped measuring its own claim.
// Arm 3 below is what makes the next `sleep 2` visible, since it was arm 1's
// scan being blind to this spelling that let it sit through the 4psg2 fix.
//
// THE THIRD SPELLING (ranger-base-ijt4u), and the last one this file intends
// to have. Arm 1 read `wait_(?:file|answer)` — a list of the two helpers that
// existed the day it was written. ranger-base-stbh0 then added a third,
// `wait_log <file> <literal> <seconds>`, to stop arm 16 racing the second
// line of the queued announcement; it is a good helper and the arm needed it.
// Its deadline is its THIRD argument, and arm 1 read no argument of it at all.
//
// MEASURED 2026-09-11, darwin/arm64, at d3ef4a88, tree clean before and after:
// cutting that deadline to a literal 3 at scripts/suite-lock.sh:1410 — a
// three-second scheduler budget gating arm 16's read, 4psg2's defect exactly —
// left the whole package green, `ok ... 30.059s`. The controls in the same
// tree still bit: the same cut on a wait_file call reds arm 1, and `sleep 2`
// or `local b=2; sleep "$b"` before a slot_of read reds arm 3. Only the new
// spelling walked through.
//
// So the answer is not `wait_(?:file|answer|log)`, which would also be wrong —
// adding `log` to that alternation captures the literal `'1` rather than the
// seconds, because the three helpers do not share an arity. And it would be
// the same shape of answer for the fourth time on one invariant
// (4psg2 -> 1p4ig -> c85id -> here), three of those rounds spent because a
// scan enumerated the spellings it knew.
//
// slDeadlineHelpers below derives the set instead, from the line each helper
// has to write to be a deadline helper at all: `lim=$(( $N * 10 ))`, which
// names its own deadline argument. A fifth waiter is read the day it is
// written, with its own arity. A waiter that cannot be read that way fails the
// arm outright rather than being skipped, which is the part that makes this a
// closed set rather than a longer list.

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// slShellWord is one argument as the self-test writes them: a double-quoted
// path, a single-quoted literal with spaces in it, or a bare word. It stops at
// the shell separators so `wait_file "$tmp/m1" "$fork_s" || bad ...` yields
// `"$fork_s"` and not `"$fork_s"` plus the rest of the line.
const slShellWord = `(?:"[^"]*"|'[^']*'|[^\s;&|()]+)`

var (
	// A helper DEFINITION inside the self-test body: one tab in, opened and
	// closed at that column. `slot_of() { ...; }` is a one-liner and is not
	// one of these, which is correct — it takes no deadline.
	slHelperOpen = regexp.MustCompile(`^\t(\w+)\(\) \{$`)
	// A positional argument becoming a poll budget. This is the STRUCTURE
	// that makes a helper a deadline helper, and it is what arm 1 derives its
	// scan from instead of naming the helpers it knows about
	// (ranger-base-ijt4u): `lim=$(( $3 * 10 ))` says "my third argument is
	// wall-clock seconds" in a way a fourth helper cannot be added without.
	slHelperLim = regexp.MustCompile(`\blim=\$\(\(\s*\$(\d+)\s*\*\s*\d+\s*\)\)`)
	slForkS     = regexp.MustCompile(`^\s*local fork_s=(\d+)\s*$`)
	// EVERY argument, not only a numeric literal, and the classification is
	// arm 3's job (ranger-base-c85id). A scan that matched digits only was
	// satisfied by `local b=2; sleep "$b"` — the same deadline, one name over
	// — and that spelling was MEASURED 2026-09-11 (darwin/arm64, main
	// 9539276a) passing every suite-lock pin at once when it gated arm 6's
	// `slot_of` read. The capture stops at the shell separators so
	// `sleep 0.05; done` yields `0.05` and not `0.05;`.
	//
	// `sleep "${POSSE_SUITE_LOCK_POLL:-5}"` is the library's queue poll and is
	// lock behaviour, not an arm's deadline — it is outside the self-test body
	// this scan reads, which is why scoping the body is what makes matching
	// every argument affordable here.
	slSleep = regexp.MustCompile(`\bsleep\s+([^\s;&|)]+)`)
)

// slSelfTestBody returns the lines of _suite_lock_selftest, which is where
// every arm lives. Scoped rather than whole-file so the library's own poll
// and heartbeat numbers — which ARE lock behaviour and are documented as such
// — do not read as arm deadlines.
func slSelfTestBody(t *testing.T) ([]string, int) {
	t.Helper()
	b, err := os.ReadFile(suiteLockScript)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(string(b), "\n")
	start := -1
	for i, l := range lines {
		if strings.HasPrefix(l, "_suite_lock_selftest() {") {
			start = i + 1
			break
		}
	}
	if start < 0 {
		t.Fatalf("%s has no _suite_lock_selftest() to scan — this pin is reading nothing", suiteLockScript)
	}
	for i := start; i < len(lines); i++ {
		if strings.HasPrefix(lines[i], "}") {
			// The offset travels with the lines: a hit reported at its
			// index in the SLICE sends the next reader 500 lines up the
			// file, which is how a good failure message stops being read.
			return lines[start:i], start
		}
	}
	t.Fatalf("%s: _suite_lock_selftest() never closes at column 0", suiteLockScript)
	return nil, 0
}

// slDeadlineHelper is one of the self-test's waiters: its name, which of its
// arguments is the wall-clock deadline, and the pattern that reads that
// argument at a call site.
type slDeadlineHelper struct {
	name string
	arg  int // 1-based position of the deadline argument
	call *regexp.Regexp
}

// slDeadlineHelpers DERIVES the set of helpers whose argument arm 1 has to
// read, instead of naming them (ranger-base-ijt4u).
//
// Arm 1 used to carry an alternation — `wait_(?:file|answer)` — and that made
// it an ENUMERATION OF NAMES that only held while the list was complete.
// ranger-base-stbh0 added `wait_log <file> <literal> <seconds>` and arm 1 went
// on passing: MEASURED 2026-09-11, darwin/arm64, at d3ef4a88, that helper's
// deadline cut from `"$fork_s"` to 3 at scripts/suite-lock.sh:1410 left every
// suite-lock pin in the package green (`ok ... 30.059s`). That is the THIRD
// time a new spelling walked past a scan written for the old ones
// (4psg2 -> 1p4ig -> c85id -> here), so the answer here is not a fourth name
// in a list.
//
// What it reads instead is the structure that MAKES a helper a deadline
// helper. Each of them turns a positional argument into a poll budget in one
// shape and cannot do its job without:
//
//	wait_log() {
//		local n=0 lim=$(( $3 * 10 ))
//
// `$3` there is the helper's own statement of which argument is wall-clock
// seconds, written by the person who added it, in the line that makes it
// true. A fifth waiter is picked up the day it is written, with its own
// arity, and nobody has to remember this pin exists.
//
// Two guards, because a derivation can go blind in ways an enumeration
// cannot. The caller asserts a floor on how many helpers were found and how
// many calls they matched; and a helper named `wait_*` that this scan cannot
// read a deadline out of is a FAIL in its own right, on the same honest
// ground as arm 3's unreadable sleeps — a waiter whose budget nothing can
// find is exactly the hole ranger-base-stbh0 opened.
func slDeadlineHelpers(t *testing.T, lines []string) []slDeadlineHelper {
	t.Helper()

	var found []slDeadlineHelper
	var waiters, unreadable []string
	seen := map[string]bool{}
	cur := ""
	for _, raw := range lines {
		if m := slHelperOpen.FindStringSubmatch(raw); m != nil {
			cur = m[1]
			if strings.HasPrefix(cur, "wait_") {
				waiters = append(waiters, cur)
			}
			continue
		}
		if raw == "\t}" {
			cur = ""
			continue
		}
		if cur == "" || seen[cur] {
			continue
		}
		m := slHelperLim.FindStringSubmatch(raw)
		if m == nil {
			continue
		}
		n, err := strconv.Atoi(m[1])
		if err != nil || n < 1 {
			t.Fatalf("%s: %s() computes its budget from $%s, which is not an argument position — this scan cannot say which of its arguments is the deadline",
				suiteLockScript, cur, m[1])
		}
		seen[cur] = true
		pat := `\b` + regexp.QuoteMeta(cur) + `\b`
		for i := 1; i < n; i++ {
			pat += `\s+` + slShellWord
		}
		pat += `\s+(` + slShellWord + `)`
		found = append(found, slDeadlineHelper{name: cur, arg: n, call: regexp.MustCompile(pat)})
	}

	for _, w := range waiters {
		if !seen[w] {
			unreadable = append(unreadable, w)
		}
	}
	if len(unreadable) > 0 {
		t.Fatalf("%s's self-test defines %d waiter(s) this scan cannot read a deadline out of: %s\n\n"+
			"A helper named `wait_*` bounds something, and arm 1 has to know WHICH of\n"+
			"its arguments is the wall-clock budget or it cannot check that the budget\n"+
			"is `\"$fork_s\"`. It learns that from the line that makes it true —\n"+
			"`local n=0 lim=$(( $N * 10 ))` — so write the wait as a poll loop bounded\n"+
			"that way, like wait_file/wait_answer/wait_log. A waiter whose deadline\n"+
			"nothing can find is the hole ranger-base-stbh0 opened and\n"+
			"ranger-base-ijt4u closed: arm 1 stayed green over a 3-second budget\n"+
			"gating arm 16's read for a whole round.",
			suiteLockScript, len(unreadable), strings.Join(unreadable, ", "))
	}
	// The positive witness for the derivation itself. There were 3 —
	// wait_file, wait_answer, wait_log — when this was written. A helper-def
	// regexp that stopped matching would leave arm 1 scanning for nothing and
	// passing, which is the failure this whole round is about.
	if len(found) < 3 {
		t.Fatalf("the scan derived only %d deadline helper(s) from %s's self-test — it was 3 (wait_file, wait_answer, wait_log), so the derivation has gone blind and a clean result from arm 1 means nothing",
			len(found), suiteLockScript)
	}
	return found
}

// Arm 1: every arm's deadline comes from the one backstop, and the backstop is
// generous.
func TestQANoSuiteLockArmCarriesItsOwnWallClockBudget(t *testing.T) {
	t.Parallel()
	lines, off := slSelfTestBody(t)
	helpers := slDeadlineHelpers(t, lines)

	var budget int
	var calls int
	var literal []string
	for i, raw := range lines {
		l := strings.TrimLeft(raw, " \t")
		if strings.HasPrefix(l, "#") {
			continue
		}
		if m := slForkS.FindStringSubmatch(raw); m != nil {
			budget, _ = strconv.Atoi(m[1])
		}
		for _, h := range helpers {
			for _, m := range h.call.FindAllStringSubmatch(l, -1) {
				calls++
				if m[1] != `"$fork_s"` {
					literal = append(literal, suiteLockScript+":"+strconv.Itoa(off+i+1)+
						": ("+h.name+" argument "+strconv.Itoa(h.arg)+" is its deadline) "+l)
				}
			}
		}
	}

	// The positive witness. A regexp that stopped matching, or a body finder
	// that stopped finding the body, would leave this arm green over a scan
	// that read nothing. There were 28 such calls when this round rewrote it —
	// 26 to wait_file/wait_answer and 2 to wait_log.
	if calls < 12 {
		t.Fatalf("the scan found only %d calls to %s's self-test deadline helpers — it was 28, so the scan has gone blind and a clean result here means nothing",
			calls, suiteLockScript)
	}
	if len(literal) > 0 {
		t.Errorf("%d arm(s) of %s --self-test carry their own wall-clock deadline:\n  %s\n\n"+
			"An arm's deadline must be `\"$fork_s\"`, the one backstop. A hand-written\n"+
			"number there is a budget for the SCHEDULER, not for the lock: on a box\n"+
			"already running two suites a fork does not get five seconds, and the arm\n"+
			"then reports its own true reading as a failure (ranger-base-4psg2 MEASURED\n"+
			"arm 4 printing FAIL over a marker that already said 'none'). `make test`\n"+
			"gates on verify-suite-lock, so that reds a whole suite before a package\n"+
			"builds.",
			len(literal), suiteLockScript, strings.Join(literal, "\n  "))
	}
	if budget == 0 {
		t.Fatalf("%s's self-test has no `local fork_s=<n>` — the arms have no backstop to share", suiteLockScript)
	}
	// Not a measured optimum and nothing here claims otherwise: 60 is what
	// the fix chose, and this floor only refuses a return to the budgets that
	// were measured losing.
	if budget < 30 {
		t.Errorf("%s's self-test backstop is fork_s=%d. It was 60, and 5 is what ranger-base-4psg2 measured a loaded box blowing; a backstop is spent only by an arm that is already failing, so there is nothing to buy by cutting it",
			suiteLockScript, budget)
	}
}

// Arm 2: the filtered-run arm fails on the EVIDENCE that the run queued, and
// says so — not on a deadline that expired.
//
// The mutation is the one that makes the property false while leaving the rig
// intact: suite_lock_wanted answers yes for everything, so a `-run` filtered
// suite queues behind the two held slots exactly like a full one. Arm 4 must
// then fail, and its message must be the queued announcement it read. An arm
// that had gone back to waiting out a timeout would fail too — with a
// different sentence, and one backstop later.
func TestQATheFilteredRunArmFailsOnEvidenceAndNotOnATimeout(t *testing.T) {
	src, err := os.ReadFile(suiteLockScript)
	if err != nil {
		t.Fatal(err)
	}
	const wantedFn = "suite_lock_wanted() {\n\tlocal a tree=0"
	if !strings.Contains(string(src), wantedFn) {
		t.Fatalf("%s no longer contains the function this arm mutates (%q) — the arm cannot fail and is therefore not evidence",
			suiteLockScript, wantedFn)
	}
	broken := strings.Replace(string(src), wantedFn,
		"suite_lock_wanted() {\n\treturn 0\n\tlocal a tree=0", 1)

	path := filepath.Join(t.TempDir(), "suite-lock-everything-queues.sh")
	if err := WriteExecutable(path, []byte(broken), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("bash", path, "--self-test").CombinedOutput()
	got := string(out)
	if err == nil {
		t.Fatalf("%s --self-test passed with every run queued: the arm that says a filtered run takes no slot cannot fail\n%s",
			suiteLockScript, got)
	}
	const armFail = "FAIL  unlocked: a -run filtered suite takes no slot"
	if !strings.Contains(got, armFail) {
		t.Fatalf("the self-test failed, but not on the arm that was broken — it is refusing for some other reason and is not measuring this\n%s", got)
	}
	for _, l := range strings.Split(got, "\n") {
		if !strings.HasPrefix(l, armFail) {
			continue
		}
		if !strings.Contains(l, "it queued behind the held slots") {
			t.Errorf("arm 4 failed without saying WHY it decided:\n  %s\n\n"+
				"It must fail on the holder's own queued announcement, which is the\n"+
				"answer a loaded box cannot fake either way. A failure phrased as a\n"+
				"marker that did not arrive is a deadline deciding the arm again\n"+
				"(ranger-base-4psg2).", l)
		}
	}
}

// Arm 3: and no arm reaches its deadline by standing still, either.
//
// The rule is duration, because that is the line the rig itself draws. Every
// wait in the self-test that is allowed is a POLL — a tenth of a second or a
// twentieth, inside a loop that re-checks evidence and is bounded by fork_s.
// A fixed wait of a whole second or more is not waiting for evidence; there is
// nothing it can be but a budget for the scheduler, which is the thing
// ranger-base-4psg2 measured a loaded box blowing. A regexp cannot tell a
// statement from a loop body reliably enough to assert on, and it does not
// need to: sub-second is poll granularity and one second is a guess about a
// fork.
//
// So the rule has two halves, and the second one is ranger-base-c85id. Reading
// the duration requires that it BE on the line: a scan that matched only a
// numeric literal was answered by `local b=2; sleep "$b"`, which is the same
// budget with a name in front of it. That spelling was MEASURED 2026-09-11
// (darwin/arm64, main 9539276a) gating arm 6's slot_of read and passing every
// suite-lock pin in the package — the fhjvs marker-absence arm decides on
// positive structure but only over `-e "$tmp/m*"` reads, and the lhaae arm is
// scoped to arm 11, so a named deadline in front of a `slot_of` or a `log_has`
// was seen by nobody. A sleep whose argument this scan cannot evaluate is
// therefore a FAIL in its own right, on the honest ground that neither the
// scan nor the next reader of the arm can tell what it waits.
//
// The fix for every hit is one helper over. wait_answer (scripts/suite-lock.sh)
// returns as soon as the forked holder has answered EITHER way — marker
// written, or 'waiting for suite lock' in its log — and answer_of names which
// of the three states it found, in the words the reader of a FAIL line needs.
func TestQANoSuiteLockArmWaitsOutAFixedNumberOfSeconds(t *testing.T) {
	t.Parallel()
	lines, off := slSelfTestBody(t)

	var seen int
	var stood, unreadable []string
	for i, raw := range lines {
		l := strings.TrimLeft(raw, " \t")
		if strings.HasPrefix(l, "#") {
			continue
		}
		for _, m := range slSleep.FindAllStringSubmatch(l, -1) {
			seen++
			at := suiteLockScript + ":" + strconv.Itoa(off+i+1) + ": " + l
			d, err := strconv.ParseFloat(m[1], 64)
			if err != nil {
				// A name, a substitution, an arithmetic expansion: the
				// duration is somewhere else and neither this scan nor the
				// next reader of the arm can see it from here.
				unreadable = append(unreadable, at)
				continue
			}
			if d < 1 {
				continue
			}
			stood = append(stood, at)
		}
	}

	// The positive witness, the same one arm 1 carries: the polls are still
	// there and always will be, so a scan that stopped finding them has gone
	// blind and a clean result would mean nothing. There were 7 when this pin
	// was written — four in the holder rigs, two in wait_file/wait_answer, one
	// in the orphan arm's kill -0 loop.
	if seen < 4 {
		t.Fatalf("the scan found only %d `sleep` in %s's self-test — it was 7, so the scan has gone blind and a clean result here means nothing",
			seen, suiteLockScript)
	}
	if len(unreadable) > 0 {
		t.Errorf("%d `sleep` in %s --self-test name their duration instead of spelling it:\n  %s\n\n"+
			"Every wait the self-test is allowed is a POLL, and a poll's granularity\n"+
			"is readable on its own line. A duration behind a name is a budget the\n"+
			"next reader cannot check and this scan cannot evaluate — and that is\n"+
			"not hypothetical: `local b=2; sleep \"$b\"` gating arm 6's slot_of read\n"+
			"was MEASURED passing every suite-lock pin at once (ranger-base-c85id,\n"+
			"2026-09-11), because the marker-absence arm reads `-e \"$tmp/m*\"` only\n"+
			"and the strict-queue arm is scoped to arm 11. It is ranger-base-4psg2's\n"+
			"defect one spelling over. Write the poll as a sub-second literal, or\n"+
			"wait for the holder's own answer: `wait_answer \"$marker\" \"$fork_s\"`.",
			len(unreadable), suiteLockScript, strings.Join(unreadable, "\n  "))
	}
	if len(stood) > 0 {
		t.Errorf("%d arm(s) of %s --self-test wait out a fixed number of seconds:\n  %s\n\n"+
			"That is ranger-base-4psg2's defect in the spelling arm 1 above cannot\n"+
			"see, because the deadline is not a wait_file argument. Waiting a whole\n"+
			"second for a fork is a budget for the SCHEDULER: on a loaded box the\n"+
			"fork does not get it, and the arm then reads a log that has not been\n"+
			"written yet. Reading a value afterwards makes that a FAIL over a true\n"+
			"claim (arm 3, ranger-base-1p4ig); reading an ABSENCE afterwards makes\n"+
			"it a PASS by an arm that measured nothing. Wait for the holder's own\n"+
			"answer instead: `wait_answer \"$marker\" \"$fork_s\"`, then decide with\n"+
			"slot_of/log_has, and say which of the three states you got with\n"+
			"`answer_of`. Sub-second polls inside a bounded loop are not this.",
			len(stood), suiteLockScript, strings.Join(stood, "\n  "))
	}
}
