package treepins

// QA pins for ranger-base-uvzjk — the box-wide suite queue.
//
// Claim: at most POSSE_SUITE_SLOTS (2) full `go test ./...` runs happen on
// this machine at once, and the rest wait with a line naming the worktree
// they are waiting on.
//
// MEASURED 2026-09-04 02:35Z, from the post-WindowServer-crash sitting. This
// box carried FIVE concurrent `go test ./...` runs from five crew worktrees —
// three bare `go test -timeout 25m ./...`, two under scripts/test-times.sh —
// on eight cores, at 14% free memory with 1.47M pageouts. `go run
// ./cmd/checkorphans` was clean, so none of it was a leak. Each suite ran at
// 2-3x its solo time (one pane reported the root package at 551s), and the
// 1-minute loadavg was 899 against the fleet load guard's ceiling of 60 — so
// the shop stopped hiring at exactly the moment five seats were about to
// free. No load run was made to reproduce it: the standing operator ruling
// (2026-08-31) is no load testing on this box, and the ambient numbers above
// are the measurement.
//
// THE ARMS BELOW, one per way the queue can be lost. Four ways were the
// original enumeration, two wrappers can lose it the fourth way, and two more
// arrived with the defects they are named for: arm 6, a slot dir only one of
// the two resolvers names (ranger-base-r3czg), and arm 7, a rule nothing in
// the tree can reach (ranger-base-1a0hi).
//
//  1. the Makefile stops running the self-test, at which point the crew's
//     only re-measuring artifact is gone. Arm 1 pins the recipe.
//  2. the script survives and nothing runs its self-test. `make
//     verify-suite-lock` runs it; a plain `go test ./...` does not, so a
//     gutted lock would ship green. Arm 2 runs it from inside the suite.
//  3. the self-test stops being able to fail. Arm 3 breaks a COPY of the
//     script — flock always succeeds, which is what "no lock at all" looks
//     like from the inside — and requires the self-test to notice.
//  4. the LIBRARY keeps working and a wrapper stops calling it. That is the
//     failure a source-reading pin would sleep through, so arms 4 and 5 hold
//     the only slot from this process and require a real
//     scripts/test-times.sh and a real scripts/gotest.sh to queue behind it
//     and then run — by execution, not by grep.
//  5. the library and both wrappers keep working and NOTHING IN THE TREE
//     hands them the argv the rule names. That is what happened to the
//     named-package rule (arm 7, ranger-base-1a0hi): the rule was right, its
//     self-test arm was honest, and no target, door or recipe reached it, so
//     it queued nothing while every pin here stayed green.
//
// What this does NOT claim, and no close should: that two slots is a measured
// optimum. Two is the number ranger-base-uvzjk asked for. What is measured is
// that five was too many.

import (
	"bufio"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/ranger360ai/posse/internal/posse"
)

// The queue, by path. Named rather than pattern-matched: one specific script
// carrying one specific measurement.
const suiteLockScript = "scripts/suite-lock.sh"

// The arm labels the self-test prints, by name. Required here rather than
// counted, because a self-test that quietly stopped exercising an arm would
// otherwise go green by deletion.
var suiteLockArms = []string{
	"slots: two concurrent full suites both run",
	"queue: a third full suite waits",
	"queue: the waiting line names the holding worktree",
	"unlocked: a -run filtered suite takes no slot",
	"unlocked: a single-package run takes no slot",
	"queue: a freed slot is taken by the waiter",
	"crash: the slot of a kill -9 run is reclaimed",
	"nested: a run inside a held slot takes no second slot",
	"opt-out: POSSE_SUITE_LOCK=0 runs unserialized and says so",
	"release: a slot handed back is free before the process exits",
	"set -e: a queued acquire does not kill the wrapper",
	// ranger-base-jhyiv: the two arms that hold the header's "it never makes
	// the suite unrunnable" promise against the variable that decides the
	// width. A non-numeric value queued forever against a line naming
	// nobody; 0 and -1 handed out MORE slots than the default, because seq
	// counts down.
	"slots: a bad POSSE_SUITE_SLOTS runs on the default and says so",
	"slots: a negative POSSE_SUITE_SLOTS does not widen the queue",
	// ranger-base-2fgu4: fd 9 is inherited, so a wrapper that dies leaving a
	// child behind leaves the slot held on that child's copy of the open file
	// description. The arm holds BOTH halves at once — the slot stays held
	// (which is the design: a test tree outliving its wrapper is still
	// spending the box) and `--status` says the acquiring pid is gone (which
	// it did not, so a leaked slot and a live suite printed the same line for
	// fifteen minutes on a two-slot box).
	"orphan: a dead wrapper leaves the slot held by its child, and says so",
	// ranger-base-r3czg: the third input to the header's "it never makes
	// the suite unrunnable" promise, and the one that had never been tried.
	// A slot file the kernel refuses to OPEN is not a slot somebody holds —
	// it fell through the sweep into the same answer as a busy one, and a
	// codex seat whose sandbox did not grant the slot dir queued against it
	// forever instead of running unserialized.
	"sandbox: an unopenable slot file runs unserialized, not queued",
	// ranger-base-3poyb: r3czg taught the sweep and --status that EXISTS is
	// not HELD and left _suite_lock_holders — the reader the queued line and
	// the 300s heartbeat both go through — answering from `[ -f ]`. On a
	// mixed dir (one held slot, one this seat may not open) that rendered
	// the unopenable slot's empty stamp as `another worktree (pid , since )`
	// and counted the queue's WIDTH beneath it, so the line said two suites
	// were running when one was.
	"sandbox: an unopenable slot is not counted as a holder",
	// ranger-base-xgseo: the sweep let the kernel's open failure out
	// unguarded because the caller "bails on 3 rather than polling" — true
	// of the all-unopenable dir, and not of the MIXED one, where one slot
	// opens, the sweep returns 1 and the acquire polls. 14 copies of
	// `suite-slot.1.lock: Permission denied` in 3 queued seconds at a 0.2s
	// poll (MEASURED 2026-09-20, darwin/arm64); ~240 in a real 20-minute
	// queue at the 5s default, which one `sudo make test` makes permanent
	// for that seat. The arm counts: 0 is a fix that blinded the degrade
	// path, more than 1 is the repeat, and its control is arm 15's log,
	// where every slot must still be named exactly once.
	"sandbox: an unopenable slot is named once per acquire, not once per poll",
	// ranger-base-7zng1: the named-package exemption, measured. `go test
	// ./internal/treepins` is one package and no filter — arm 5's rule
	// exactly — and it costs what a queued arm costs: 363.2s with a warm
	// build cache, 679.1s cold, a median of 393.5s over 327 wall readings at
	// or above 60s. Unqueued it was invisible to the runs that queue and made
	// nobody else queue, and one of them beside a `make test` put arm 3 at
	// 1459.6s against 424.1s unloaded. Arm 5 above is this arm's control: the
	// rule must still let a named `./internal/posse` through.
	"queue: the named package that costs a full suite takes a slot",
	// ranger-base-og2zi: the slot dir is granted to every seat, so any seat
	// can flock both slots and stay alive, and every queued suite then waited
	// forever behind a holder named by a stamp it wrote itself. The arm forges
	// that stamp and requires the bound to give up the QUEUE (not the slot)
	// and the waiting line to name the squatter's real pid from /proc fdinfo.
	"squat: a queue held past POSSE_SUITE_LOCK_WAIT runs unserialized, naming the holder by the kernel",
	// ranger-base-x5zmk, from ranger-base-gm54k: three load-bearing branches
	// of og2zi's close that nothing witnessed. Each had a mutant that left
	// the self-test printing "all arms ok", and the first re-admitted the
	// symptom og2zi was filed on. Four arms, not three, because the give-up
	// line's NAMING and its ORDERING turned out to be different claims and
	// the assertion that holds the first leaves the second green.
	//
	// The kernel reader CONFIRMS by dev+ino that the fd it found is this slot
	// file. Without that it names every process on the box holding any flock
	// — ten of them, a desktop audio daemon included, over one real squatter.
	// The arm above cannot see it: it greps for the squatter's pid, the
	// reader keeps the 8 lowest, and a fresh squatter sorts last, so what
	// reds there is the 8-entry cap and only on a box already holding more
	// than 8 flocks. This arm forks a decoy holding an unrelated flock, which
	// is the one fixture a rig whose only lock is the slot's own cannot make.
	"squat: the kernel names the holders of THIS slot and not every flock on the box",
	// The bound got _suite_lock_slots' validator and neither of its two arms,
	// so no run had ever printed its "not a positive integer" line. 0 is the
	// value that costs: taken, `waited >= 0` holds on the first pass and the
	// acquire gives up before announcing, so nothing on the box ever queues
	// again while every other arm stays green.
	"bound: a bad POSSE_SUITE_LOCK_WAIT runs on the default and says so",
	"bound: a POSSE_SUITE_LOCK_WAIT of 0 does not turn the queue off",
	// `held` is set twice in one acquire — at the announce and in the give-up
	// branch — so deleting the second read leaves the first one's value in
	// scope and every naming assertion over the line still passes. What the
	// line then names is the holder one full bound ago, under a sentence
	// telling the reader to go check whether that pid is a suite. The arm
	// rewrites the squatter's stamp inside the poll the announce sleeps
	// through, so the ordering is structural and not timed.
	"bound: the give-up line names who holds the slot now, not who held it at the announce",
	// ranger-base-y587i: being a full suite has a SECOND consequence now —
	// `-count=1`, which ranger-base-vqcsv measured as the difference between
	// 8,900 MB of cmd/go driver heap and 58 MB — and suite_lock_argv supplies
	// it from the same predicate that hands out the slot, so that the two
	// cannot drift. The arms are the library's; suitecount_qa_test.go holds
	// that a wrapper applies it, and arm 1 there that the Makefile's own lines
	// still carry it.
	"argv: a queued suite with no -count gets -count=1, and nothing else moves",
	"argv: the addition is said out loud, with the measurement",
	"argv: a -count the caller spelled is left alone, in every spelling",
	"argv: a run the queue would not take a slot for is not touched, and nothing is said",
	"argv: the flag goes before the first -args, never after it",
}

// Arm 1: `make test` still runs the queue's self-test, and `make
// verify-suite-lock` is still what runs it. Without this the queue has no
// re-measuring command a reader can find.
func TestQAMakeTestRunsTheSuiteLockSelfTest(t *testing.T) {
	t.Parallel()
	makefile, err := os.ReadFile("Makefile")
	if err != nil {
		t.Fatal(err)
	}
	src := string(makefile)

	recipe := makeRecipe(src, "verify-suite-lock")
	if len(recipe) == 0 {
		t.Fatal("the Makefile has no `verify-suite-lock` target — the queue has no re-measuring command")
	}
	var runs bool
	for _, l := range recipe {
		if isComment(l) {
			continue
		}
		if strings.Contains(l, suiteLockScript) && strings.Contains(l, "--self-test") {
			runs = true
			break
		}
	}
	if !runs {
		t.Errorf("`make verify-suite-lock` no longer runs %s --self-test:\n%s",
			suiteLockScript, strings.Join(recipe, "\n"))
	}

	// And `make test` still depends on it, or arm 2 is the only thing
	// keeping the queue alive on this box. Membership in the prerequisite
	// TOKENS, not the line's bytes: see mkPrereqs (ranger-base-hna69).
	deps, prereqs := mkPrereqs(t, src, "test")
	if !mkRuns(prereqs, "verify-suite-lock") {
		t.Errorf("`make test` no longer depends on verify-suite-lock: %q", deps)
	}
}

// Arm 2: the self-test still proves what it says, arm by arm.
func TestQATheSuiteQueueStillProvesItQueues(t *testing.T) {
	if _, err := os.Stat(suiteLockScript); err != nil {
		t.Fatalf("%s is gone: %v", suiteLockScript, err)
	}
	out, err := exec.Command("bash", suiteLockScript, "--self-test").CombinedOutput()
	if err != nil {
		t.Fatalf("%s --self-test failed: %v\n%s", suiteLockScript, err, out)
	}
	got := string(out)
	for _, want := range suiteLockArms {
		if !strings.Contains(got, "ok    "+want) {
			t.Errorf("%s --self-test no longer proves %q — the arm is gone, failing, or renamed\n%s",
				suiteLockScript, want, got)
		}
	}
}

// Arm 3: the self-test can actually fail. A `--self-test` that prints its arm
// labels and exits 0 whatever the script does satisfies arms 1 and 2 exactly
// as well as a working one — that mutant survived the first pass over
// scripts/gotest.sh's self-test, and this file is not going to repeat it.
//
// The mutation is the one that matters: make the flock always succeed, which
// is what having no lock at all looks like from the inside. It is written
// against the FUNCTION rather than against python3 or flock(1) so it lands
// the same way on a box that has only one of them.
func TestQATheSuiteQueueSelfTestCanFail(t *testing.T) {
	src, err := os.ReadFile(suiteLockScript)
	if err != nil {
		t.Fatal(err)
	}
	const flockFn = "_suite_lock_flock() {\n\tcase ${_SUITE_LOCK_TOOL:-} in"
	if !strings.Contains(string(src), flockFn) {
		t.Fatalf("%s no longer contains the function this arm mutates (%q) — "+
			"the arm cannot fail and is therefore not evidence", suiteLockScript, flockFn)
	}
	broken := strings.Replace(string(src), flockFn,
		"_suite_lock_flock() {\n\treturn 0\n\tcase ${_SUITE_LOCK_TOOL:-} in", 1)

	path := filepath.Join(t.TempDir(), "suite-lock-broken.sh")
	if err := WriteExecutable(path, []byte(broken), 0o755); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("bash", path, "--self-test").CombinedOutput()
	if err == nil {
		t.Fatalf("%s --self-test passed with the lock disabled: the self-test cannot fail, "+
			"so the other arms in this file prove nothing\n%s", suiteLockScript, out)
	}
	if !strings.Contains(string(out), "FAIL  queue: a third full suite waits") {
		t.Errorf("the self-test failed, but not on the arm that was broken — "+
			"it is refusing for some other reason and is not measuring the queue\n%s", out)
	}
}

// Arms 4 and 5: the WRAPPERS are wired to the queue, proved by holding the
// only slot from this process and watching a real wrapper wait for it.
//
// This is what a grep for `suite_lock_acquire` cannot replace. The library
// can be perfect and fully self-tested while the wrapper that is supposed to
// call it does not, and that failure looks exactly like the incident: five
// suites, no queue, nothing in any log saying so.

// holdTheOnlySlot takes slot 1 of a scratch lock dir the way another suite
// would — an flock, from a process that is not the wrapper — and stamps it.
// The stamp is a courtesy for the waiting line and nothing reads it to decide
// anything (the kernel holds the lock), but an unstamped slot gets the honest
// generic phrasing instead of a worktree, and these arms are about what the
// waiting reader is told. The returned func frees it.
func holdTheOnlySlot(t *testing.T, dir string) func() {
	t.Helper()
	f, err := os.OpenFile(filepath.Join(dir, "suite-slot.1.lock"), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		t.Fatalf("could not hold the scratch slot: %v", err)
	}
	if _, err := f.WriteString("pid: 4242\nsince: 2026-09-04T00:00:00Z\nworktree: /a/held/worktree\n"); err != nil {
		f.Close()
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return func() {
		if err := syscall.Flock(int(f.Fd()), syscall.LOCK_UN); err != nil {
			t.Fatal(err)
		}
	}
}

// queueEnv is the scratch queue: one slot, a fast poll, and no inherited
// holder. POSSE_SUITE_LOCK_HELD is set empty on purpose — it is inherited
// when this test runs inside a queued suite, and a wrapper that reads it
// skips the queue, which is correct behaviour and would leave these arms
// measuring nothing.
func queueEnv(dir string) []string {
	return append(os.Environ(),
		"POSSE_SUITE_LOCK_DIR="+dir,
		"POSSE_SUITE_SLOTS=1",
		"POSSE_SUITE_LOCK_POLL=0.2",
		"POSSE_SUITE_LOCK_HELD=",
		"POSSE_TEST_SIGNAL_LOG="+filepath.Join(dir, "signal.log"),
	)
}

// awaitWaitingLine reads stderr until the wrapper says it is queued, and
// fails the test if it never does.
func awaitWaitingLine(t *testing.T, what string, stderr io.Reader) {
	t.Helper()
	said := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stderr)
		for sc.Scan() {
			if strings.Contains(sc.Text(), "waiting for suite lock held by") {
				said <- sc.Text()
				return
			}
		}
		close(said)
	}()
	select {
	case line, open := <-said:
		if !open {
			t.Fatalf("%s never said it was waiting for a slot — the wrapper is not calling the queue", what)
		}
		if !strings.Contains(line, "/a/held/worktree") {
			t.Errorf("%s: the waiting line does not name the holding worktree: %q", what, line)
		}
	case <-time.After(20 * time.Second):
		t.Fatalf("%s printed no waiting line in 20s — the wrapper is not calling the queue", what)
	}
}

// Arm 4: scripts/test-times.sh, the wrapper `make test` runs.
func TestQATestTimesQueuesBehindAHeldSlot(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	dir := t.TempDir()
	free := holdTheOnlySlot(t, dir)

	// A stub for `go`, so the arm measures the queue and never runs a
	// suite. It records that it ran, which is the thing that must NOT
	// happen while the slot is held.
	ran := filepath.Join(dir, "it-ran")
	stub := filepath.Join(dir, "faketest")
	if err := WriteExecutable(stub, []byte("#!/usr/bin/env bash\ntouch "+ran+"\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command("bash", "scripts/test-times.sh", stub, "test", "-timeout", "25m", "./...")
	cmd.Env = queueEnv(dir)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	awaitWaitingLine(t, "scripts/test-times.sh", stderr)

	// ...and it must not have RUN. The line without the wait would be
	// theatre.
	if _, err := os.Stat(ran); err == nil {
		t.Fatal("scripts/test-times.sh ran the command while the only slot was held")
	}

	// Free the slot: the wrapper must then run, and exit clean. This is
	// the control — without it, "it did not run" is equally green over a
	// wrapper that never runs anything.
	free()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("scripts/test-times.sh failed after the slot was freed: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("scripts/test-times.sh never started after the slot was freed — the queue does not drain")
	}
	if _, err := os.Stat(ran); err != nil {
		t.Errorf("the slot was freed and the command still never ran: %v", err)
	}
}

// Arm 5: scripts/gotest.sh, which `make test-reuse` runs over `./...` and
// which is the OTHER wrapper that can put a full suite on this box. Driven
// over a one-package tree (./cmd/buildstamp/... — it has no test files, so
// this costs a link and nothing else) because the argv is what the queue
// reads, not the size of the run behind it.
func TestQAGotestQueuesBehindAHeldSlot(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go toolchain")
	}
	dir := t.TempDir()
	free := holdTheOnlySlot(t, dir)

	cmd := exec.Command("bash", "scripts/gotest.sh", "./cmd/buildstamp/...")
	cmd.Env = append(queueEnv(dir), "POSSE_TESTBIN_CACHE="+filepath.Join(dir, "testbin"))
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	cmd.Stdout = &out
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	awaitWaitingLine(t, "scripts/gotest.sh", stderr)
	if out.Len() != 0 {
		t.Fatalf("scripts/gotest.sh ran packages while the only slot was held:\n%s", out.String())
	}

	free()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("scripts/gotest.sh failed after the slot was freed: %v\n%s", err, out.String())
		}
	case <-time.After(60 * time.Second):
		t.Fatal("scripts/gotest.sh never started after the slot was freed — the queue does not drain")
	}
	if !strings.Contains(out.String(), "cmd/buildstamp") {
		t.Errorf("the slot was freed and the wrapper still ran nothing:\n%s", out.String())
	}
}

// Arm 6 (ranger-base-r3czg): the two resolvers of "where the slots live"
// agree, over every environment shape either of them reads.
//
// There are two now. The script's suite_lock_dir() is where the slot files
// are opened; posse.SuiteLockDir() is what the launch line GRANTS a
// self-sandboxing runtime, because a codex seat's sandbox confines it out of
// the dir otherwise and its `make test-arm*` dies on
// `suite-slot.*.lock: Operation not permitted` (measured 2026-09-10). A
// grant that names a directory the script does not use renders exactly like
// a working one and behaves exactly like the gap — the seat queues against
// slots it cannot open — so the drift has to be caught here, by asking both,
// and not by reading either.
//
// The script is SOURCED rather than re-implemented: a copy of its two
// fallbacks in this file would be a third spelling to drift.
func TestQATheSuiteQueueSlotDirHasOneSpelling(t *testing.T) {
	if _, err := os.Stat(suiteLockScript); err != nil {
		t.Fatalf("%s is gone: %v", suiteLockScript, err)
	}
	home := filepath.Join(t.TempDir(), "home")
	cache := filepath.Join(t.TempDir(), "xdg")
	named := filepath.Join(t.TempDir(), "named")
	for _, c := range []struct {
		what                  string
		lockDir, xdg, homeDir string
	}{
		// The default, which is what every seat on this box actually runs.
		{"neither override", "", "", home},
		// XDG_CACHE_HOME moves the whole cache; POSSE_SUITE_LOCK_DIR names
		// the dir outright and beats it. Both are documented in the
		// script's own header, so both are a spelling the grant has to
		// follow.
		{"XDG_CACHE_HOME", "", cache, home},
		{"POSSE_SUITE_LOCK_DIR", named, cache, home},
	} {
		t.Setenv("POSSE_SUITE_LOCK_DIR", c.lockDir)
		t.Setenv("XDG_CACHE_HOME", c.xdg)
		t.Setenv("HOME", c.homeDir)
		cmd := exec.Command("bash", "-c", ". "+suiteLockScript+" && suite_lock_dir")
		cmd.Env = append(os.Environ(),
			"POSSE_SUITE_LOCK_DIR="+c.lockDir, "XDG_CACHE_HOME="+c.xdg, "HOME="+c.homeDir)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: sourcing %s failed: %v\n%s", c.what, suiteLockScript, err, out)
		}
		want := strings.TrimSpace(string(out))
		if want == "" {
			t.Fatalf("%s: the script named no slot dir, so this arm measures nothing", c.what)
		}
		if got := posse.SuiteLockDir(); got != want {
			t.Errorf("%s: posse grants %q and the script opens slot files in %q — a seat caged out of the second gets a grant on the first and queues against slots it cannot open (ranger-base-r3czg)",
				c.what, got, want)
		}
	}
}

// Arm 7 (ranger-base-1a0hi): the ROUTE. A rule nothing can reach queues
// nothing, and for one release that was the state of the named-package rule
// arm 5c pins.
//
// `suite_lock_wanted` is a shell function inside scripts/suite-lock.sh,
// sourced by scripts/gotest.sh and scripts/test-times.sh and by nothing else;
// there is no `go` shim on this box; and the Makefile's only treepins lines
// were the arm-tags door in `test`, `test-arm2` and `test-arm3`, all three
// FILTERED — and a filtered argv returns from suite_lock_wanted's first loop
// before the rule. So no target, door or recipe in the tree ever handed the
// rule an unfiltered `./internal/treepins`, while AGENTS.md and NOTES.md both
// said a bare `go test` over that package took a slot. MEASURED 2026-10-04
// over 1,125 session transcripts: 122 unfiltered `go test ./internal/treepins`
// segments from 48 sessions and 65 `go vet` over the same package, every one
// of them a bare `go`, and NONE through a wrapper
// (docs/notes.d/ranger-base-7zng1.md, "Reach").
//
// Every pin above stayed green through all of it, because none of them asks
// who can reach the rule: arm 5c asks the FUNCTION, arms 4 and 5 ask the two
// WRAPPERS over `./...`, and the gap was the `make` line between them. This
// arm is that question. The recipe is taken FROM the Makefile rather than
// written here, so a target that is deleted, renamed or rewritten to a bare
// `go test` reds instead of going quiet, and the run is driven with the only
// slot held, so the verdict is the queue's behaviour and not a grep over the
// recipe's text.
//
// `$(GOBIN)` is substituted with a stub for arm 4's reason: the arm measures
// the queue, and the run behind this argv costs ~400s (a median of 393.5s
// over 327 wall readings, ranger-base-7zng1).
func TestQAMakeTreepinsQueuesBehindAHeldSlot(t *testing.T) {
	if _, err := exec.LookPath("bash"); err != nil {
		t.Skip("no bash")
	}
	makefile, err := os.ReadFile("Makefile")
	if err != nil {
		t.Fatal(err)
	}
	recipe := makeRecipe(string(makefile), "treepins")
	if len(recipe) != 1 {
		t.Fatalf("`make treepins` must be the one unfiltered tree-pin run, got %d recipe line(s): %q\nwithout it nothing in the tree hands suite_lock_wanted an unfiltered ./internal/treepins (ranger-base-1a0hi)", len(recipe), recipe)
	}
	argv := strings.Fields(strings.TrimPrefix(strings.TrimSpace(recipe[0]), "@"))
	if len(argv) == 0 {
		t.Fatal("`treepins:` has an empty recipe line")
	}
	// The wrapper by NAME, because the queue is a shell function and these
	// two files are the only callers that source it. A recipe that invokes
	// `go` directly cannot reach the rule however it is spelled, and the
	// held-slot drive below would read the same as this check — but it would
	// read it as "printed no waiting line", which names the symptom and not
	// the cause.
	switch filepath.Base(argv[0]) {
	case "test-times.sh", "gotest.sh":
	default:
		t.Fatalf("`make treepins` runs %q, which does not source %s — the suite queue is a shell function, and only scripts/test-times.sh and scripts/gotest.sh call it (ranger-base-1a0hi)", argv[0], suiteLockScript)
	}

	dir := t.TempDir()
	free := holdTheOnlySlot(t, dir)

	ran := filepath.Join(dir, "it-ran")
	stub := filepath.Join(dir, "faketest")
	if err := WriteExecutable(stub, []byte("#!/usr/bin/env bash\ntouch "+ran+"\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	args := make([]string, 0, len(argv))
	swapped := false
	for _, a := range argv {
		if a == "$(GOBIN)" {
			a = stub
			swapped = true
		}
		args = append(args, a)
	}
	if !swapped {
		t.Fatalf("`make treepins` names no $(GOBIN) to stub: %q — this arm would run the real ~400s suite", recipe[0])
	}

	cmd := exec.Command("bash", args...)
	cmd.Env = queueEnv(dir)
	stderr, err := cmd.StderrPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = cmd.Process.Kill() }()

	awaitWaitingLine(t, "`make treepins`", stderr)

	if _, err := os.Stat(ran); err == nil {
		t.Fatal("`make treepins` ran the command while the only slot was held")
	}

	// The control, as in arms 4 and 5: "it did not run" is equally green
	// over a recipe that never runs anything.
	free()
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("`make treepins` failed after the slot was freed: %v", err)
		}
	case <-time.After(30 * time.Second):
		t.Fatal("`make treepins` never started after the slot was freed — the queue does not drain")
	}
	if _, err := os.Stat(ran); err != nil {
		t.Errorf("the slot was freed and the command still never ran: %v", err)
	}
}
