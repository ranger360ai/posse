// Command testparallel answers one question about a package's tests: which
// of them can take t.Parallel, and which must not. It is the tool ADR 0047
// D3 says to run before adding t.Parallel to a newly env-clean set, and the
// re-derivation of the two filters docs/notes.d/ranger-base-i7fa.md §2 and
// §4 describe but never committed.
//
//	go run ./cmd/testparallel ./internal/posse            # the counts
//	go run ./cmd/testparallel ./internal/posse eligible   # the set to mark
//	go run ./cmd/testparallel ./internal/posse d3         # the list to READ
//	go run ./cmd/testparallel ./internal/posse extra      # parallel-but-ineligible
//
// Three filters, each catching what the last one does not:
//
//  1. env taint. t.Parallel panics in a test that has called t.Setenv, so a
//     call-graph taint over the TEST files (t.Setenv/os.Setenv/Chdir at the
//     root, closure bodies included) says which tests never reach the
//     process environment. Test files only: no non-test file in the subject
//     package writes the environment, and propagating through product code
//     would taint everything.
//  2. package-level state. Env-clean is not parallel-safe: a test asserting
//     a once-per-process notice is a complete answer while tests are serial
//     and no answer at all when they are not (i7fa §4). Every package-level
//     var, narrowed to those written anywhere, then every test naming one.
//  3. the shared filesystem. Neither of the first two catches two tests in
//     one directory. The roots are the $HOME readers outside the App, and
//     the output is a list to READ rather than a verdict: a test asserting
//     a per-test key is safe, one asserting a file whole or absent is not.
//
// Over-approximating by design: the call graph is keyed on the callee's
// identifier alone, receivers ignored. Over-taint costs a test its
// t.Parallel; under-taint costs a panic.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

type fn struct {
	name    string
	file    string
	isTest  bool // declared in a _test.go file
	topTest bool // func TestXxx(t *testing.T)
	calls   map[string]bool
	idents  map[string]bool
	envRoot bool
	// bareFakeDir: calls fakeDir() with no argument — the binary-wide fake
	// dir, not the per-test fakeDirOf(t).
	bareFakeDir bool
	// hasParallel: the body's first statement is t.Parallel().
	hasParallel bool
	// envVars: the variables this function sets by literal name, for the
	// `envroots` census. A setter whose name is computed shows as "?".
	envVars map[string]bool
	homeRd  bool
	// claudeCfgLit: the function names the shared claude config file by
	// literal rather than through the product helper.
	claudeCfgLit bool
}

func main() {
	dir := os.Args[1]
	fset := token.NewFileSet()
	ents, _ := os.ReadDir(dir)
	funcs := map[string][]*fn{}
	pkgVars := map[string]bool{}
	writtenVars := map[string]bool{}
	files := map[string]*ast.File{}
	for _, e := range ents {
		if !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		f, err := parser.ParseFile(fset, filepath.Join(dir, e.Name()), nil, 0)
		if err != nil {
			panic(err)
		}
		files[e.Name()] = f
	}
	// package-level vars
	for _, f := range files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, sp := range gd.Specs {
				vs := sp.(*ast.ValueSpec)
				for _, n := range vs.Names {
					if n.Name != "_" {
						pkgVars[n.Name] = true
					}
				}
			}
		}
	}
	// which package-level vars are written anywhere
	// i7fa's set, kept as it was rather than narrowed. It over-reads: a
	// package-level time.Time fixture given .Add counts as written, which
	// is why backupAt and blindT are on the list and 56 tests that could
	// take t.Parallel do not. Narrowing it to Store/Delete/Do alone frees
	// those 56 — measured — but this bead is not the place to relax a
	// filter whose whole job is to be conservative, and 56 of 1975 is
	// noise against the 700 it is here to free. Filed, not taken.
	writeMeth := map[string]bool{"Store": true, "Delete": true, "Do": true, "LoadOrStore": true,
		"Add": true, "Set": true, "Put": true, "Reset": true, "Push": true, "Clear": true}
	for name, f := range files {
		_ = name
		ast.Inspect(f, func(n ast.Node) bool {
			mark := func(e ast.Expr) {
				for {
					switch x := e.(type) {
					case *ast.Ident:
						if pkgVars[x.Name] {
							writtenVars[x.Name] = true
						}
						return
					case *ast.IndexExpr:
						e = x.X
					case *ast.SelectorExpr:
						e = x.X
					case *ast.StarExpr:
						e = x.X
					default:
						return
					}
				}
			}
			switch x := n.(type) {
			case *ast.AssignStmt:
				for _, l := range x.Lhs {
					mark(l)
				}
			case *ast.IncDecStmt:
				mark(x.X)
			case *ast.UnaryExpr:
				if x.Op == token.AND {
					mark(x.X)
				}
			case *ast.CallExpr:
				if se, ok := x.Fun.(*ast.SelectorExpr); ok && writeMeth[se.Sel.Name] {
					mark(se.X)
				}
				if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "append" && len(x.Args) > 0 {
					mark(x.Args[0])
				}
			}
			return true
		})
	}

	envSetter := map[string]bool{"Setenv": true, "Unsetenv": true, "Chdir": true, "Clearenv": true}
	for name, f := range files {
		isTest := strings.HasSuffix(name, "_test.go")
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			g := &fn{name: fd.Name.Name, file: name, isTest: isTest,
				calls: map[string]bool{}, idents: map[string]bool{}, envVars: map[string]bool{}}
			if len(fd.Body.List) > 0 {
				if es, ok := fd.Body.List[0].(*ast.ExprStmt); ok {
					if ce, ok := es.X.(*ast.CallExpr); ok {
						if se, ok := ce.Fun.(*ast.SelectorExpr); ok && se.Sel.Name == "Parallel" {
							g.hasParallel = true
						}
					}
				}
			}
			if isTest && strings.HasPrefix(fd.Name.Name, "Test") && fd.Recv == nil &&
				len(fd.Type.Params.List) == 1 && isT(fd.Type.Params.List[0].Type) {
				g.topTest = true
			}
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.CallExpr:
					switch c := x.Fun.(type) {
					case *ast.Ident:
						g.calls[c.Name] = true
						if c.Name == "fakeDir" && len(x.Args) == 0 {
							g.bareFakeDir = true
						}
					case *ast.SelectorExpr:
						g.calls[c.Sel.Name] = true
						// Receiver-blind on purpose: t, tb, a *testing.TB
						// parameter under any name, or os itself — over-taint
						// costs a test its t.Parallel, under-taint costs a panic.
						if envSetter[c.Sel.Name] {
							g.envRoot = true
							name := "?" + c.Sel.Name
							if len(x.Args) > 0 {
								if bl, ok := x.Args[0].(*ast.BasicLit); ok {
									name = strings.Trim(bl.Value, `"`)
								}
							}
							g.envVars[name] = true
						}
						if c.Sel.Name == "UserHomeDir" {
							g.homeRd = true
						}
						if c.Sel.Name == "Getenv" && len(x.Args) == 1 {
							if bl, ok := x.Args[0].(*ast.BasicLit); ok && bl.Value == `"HOME"` {
								g.homeRd = true
							}
						}
					}
				case *ast.Ident:
					g.idents[x.Name] = true
				case *ast.BasicLit:
					if strings.Contains(x.Value, ".claude.json") || strings.Contains(x.Value, ".config.json") {
						g.claudeCfgLit = true
					}
				}
				return true
			})
			funcs[fd.Name.Name] = append(funcs[fd.Name.Name], g)
		}
	}

	// ── filter 1: env taint over the test-file call graph ────────────────
	inTests := func(g *fn) bool { return g.isTest }
	envTainted := propagateIn(funcs, func(g *fn) bool { return g.envRoot }, inTests)
	// The one exemption, and it is the harness's own: fakeDirs is written
	// only by setFakeDir, only ever as Store(t, …)/Delete(t), and read only
	// as Load(t) — a key space partitioned by the *testing.T POINTER over a
	// sync.Map, so no two tests touch one entry. That is the same argument
	// ADR 0047 D3 makes for SeedClaudeTrust's per-repo key.
	// The key is the T and NOT t.Name(): `go test -count=N` gives N live
	// copies of a test one name, and t.Parallel resumes them together — one
	// key, N tests, each Cleanup deleting the others' entry. Measured as
	// five FAILs at -count=3 that were green at -count=1 (ranger-base-pj87l,
	// the same lesson that moved the key); a T pointer is unique per run by
	// construction. internal/posse/herdr_test.go:1461 carries that argument
	// at the declaration.
	// Left in, it taints 663 of the tests this bead exists to free, so it is
	// named here rather than waived silently.
	// operatorHome is the second: written once in TestMain, before m.Run,
	// and read-only for the whole of the run.
	// hermeticRun is the third: an atomic.Int64 that only ever takes Add(1),
	// read once per call as the caller's own number. Concurrency is the
	// type's whole job, and every test calls hermetic — left in, it taints
	// 722 of the 1606 this bead just freed, which is the exact shape the
	// fakeDirs note above warns about (ranger-base-pj87l).
	// wallUngranted is the fourth (ranger-base-ydw7p): the wall fixtures'
	// abstention counter, a struct whose every field is written and read
	// under its own embedded sync.Mutex — by wallUngrantedAbstain, which is
	// the one site that increments, and by two readers that take the same
	// lock. No test's decision reads it: the total is answered after m.Run,
	// in TestMain, where the run's exit status is decided, and the two pins
	// that read a delta are serial. So the write really does happen during a
	// parallel test and what makes it safe is the lock, which is the
	// "bwrapNestOnce" clearance's argument one synchronisation primitive
	// over — and it is exempted rather than cleared per test because the
	// reaching tests are the 77 wallUngrantedDir callers, a set that grows,
	// and a per-test line would make every future parallel caller a red
	// about a counter rather than about its own state.
	// MEASURED 2026-11-21: it taints 5 tests, 2 of them carrying t.Parallel
	// today (TestLaunchSiteWiringPlanLaunchRefusesAnMCPConfigInsideTheWriteSet
	// and TestLiveSeatbeltUnixConnectDenyHoldsAtConnectTime, which `extra`
	// reported as pkgvar(wallUngrantedAbstain:wallUngranted) UNCLEARED), and
	// exempting it leaves `check` clean while demanding t.Parallel of NOBODY
	// new — 3495 eligible against 3493 before that bead, the two being its
	// own new parallel pins. That is the number the fakeDirs note asks for,
	// in the direction it warns about.
	exempt := map[string]bool{"fakeDirs": true, "operatorHome": true, "hermeticRun": true, "wallUngranted": true}
	// Named serial, for reasons no static filter can see. Kept here rather
	// than as a comment on each test so that `eligible` is the whole answer
	// and a later pass cannot re-add t.Parallel by running this tool.
	serial := map[string]string{
		// The child halves of the cross-process tests: re-exec'd with
		// -test.run=<name> and read for one line on stdout against a
		// deadline. Pausing them into the parallel phase moves that line.
		"TestQASeedTrustChildSeeder":    "child of a cross-process test",
		"TestQASeedTrustChildHoldLock":  "child of a cross-process test",
		"TestQASeedCageHomeChildSeeder": "child of a cross-process test",
		"TestLaunchLockChildHolder":     "child of a cross-process test",
		"TestWatchLockHolderChild":      "child of a cross-process test",
		"TestPulseWaitHolderChild":      "child of a cross-process test",
		"TestTempHomeChild":             "child of a cross-process test",
		"TestWallUnixSeatChild":         "child of a cross-process test",
		"TestWallUnixSignalSeatChild":   "child of a cross-process test",
		"TestWallUnixReferSeatChild":    "child of a cross-process test",
		// Same shape, and one reason further: the line it prints IS a
		// runtime.MemStats reading of its own process, and the parallel
		// phase's own bookkeeping would be inside it
		// (ranger-base-3ywg2).
		"TestQABeadLossStreamChild": "child of a cross-process test; its line is a heap reading",
		// And the same for the reopen census's child, for the same two
		// reasons (ranger-base-pk9pd).
		"TestQAScorecardReopenStreamChild": "child of a cross-process test; its line is a heap reading",
		// And the same for the dispatch pass's child, for the same two
		// reasons and one more: this one RUNS A PASS, so anything the
		// parallel phase did to the launcher state would be inside both the
		// reading and the pass (ranger-base-i2vhy).
		"TestQADispatchPassHeapChild": "child of a cross-process test; its line is a heap reading over a whole pass",
		// Tests that assert on flock ACQUISITION. Two of them side by side
		// read a released lock as still held, on lock files that are per
		// test — 3-6 failures in 60 at -parallel 8 over launchlock_test.go
		// alone (ranger-base-9l77f, filed off ranger-base-aupee). Until
		// that is understood, anything asserting who holds a lock is
		// serial; the hundreds of tests that merely TAKE the launcher lock
		// on their way through a pass are not affected and stay parallel.
		"TestLaunchLockSecondLauncherWaits":                    "asserts flock acquisition",
		"TestLaunchLockFreeAfterRelease":                       "asserts flock acquisition",
		"TestLaunchLockHolderNamesOurOwnProcess":               "asserts flock acquisition",
		"TestLaunchLockHoldsAcrossProcesses":                   "asserts flock acquisition",
		"TestDispatchFireLoopWaitsForTheLock":                  "asserts flock acquisition",
		"TestDispatchGatherRunsUnlocked":                       "asserts flock acquisition",
		"TestDispatchDryRunDoesNotTakeTheLock":                 "asserts flock acquisition",
		"TestLaunchBeadWaitsForTheLock":                        "asserts flock acquisition",
		"TestLaunchBeadReportsTheLockWaitToProgress":           "asserts flock acquisition",
		"TestTwoPassesDoNotInterleaveLaunches":                 "asserts flock acquisition",
		"TestWatchLoopRunningTracksTheLock":                    "asserts flock acquisition",
		"TestLockWatchRefusesASecondHolder":                    "asserts flock acquisition",
		"TestLockWatchOutlastsAMomentaryProbe":                 "asserts flock acquisition",
		"TestWatchLockDiesWithItsProcess":                      "asserts flock acquisition",
		"TestWatchStatusReadsLockThenPidfile":                  "asserts flock acquisition",
		"TestWatchHoldsTheLockForItsWholeLife":                 "asserts flock acquisition",
		"TestWatchRefusesWhenAnotherLoopHoldsTheLock":          "asserts flock acquisition",
		"TestWatchStatusNeverTurnsAnUnaskableQuestionIntoNone": "asserts flock acquisition",
		"TestWatchStatusNamesTheLogAndItsAge":                  "asserts flock acquisition",
		"TestWatchReleasesLockBetweenPasses":                   "asserts flock acquisition",
		// The pulse waiter's lock (ADR 0093 D3, ranger-base-cgr1h): the same
		// family, on state/pulse.wait.lock instead of the watch's. Every one
		// of these either arms the waiter or asks whether a waiter is armed,
		// which is the 9l77f shape exactly. The two tests in
		// pulsewait_test.go that take NEITHER — the reading's own table and
		// the renag-life fallback — carry t.Parallel and are deliberately
		// not here.
		"TestPulseWaitPrintsTheEntriesPastTheCursor":          "asserts flock acquisition",
		"TestPulseWaitBlocksUntilAnEntryArrives":              "asserts flock acquisition",
		"TestPulseWaitStaleCursorPrintsGapThenWhatIsKept":     "asserts flock acquisition",
		"TestPulseWaitTreatsARestartedFeedAsAGap":             "asserts flock acquisition",
		"TestPulseWaitSelfExitsAfterTheRenagWithNothingToSay": "asserts flock acquisition",
		"TestPulseWaitRefusesASecondWaiter":                   "asserts flock acquisition",
		"TestPulseWaitRefusalSurvivesAnUnrecordedHolder":      "asserts flock acquisition",
		"TestPulseWaiterArmedTracksTheLock":                   "asserts flock acquisition",
		"TestPulseWaitHoldsTheLockWhileItBlocks":              "asserts flock acquisition",
		"TestPulseWaitLockDiesWithItsProcess":                 "asserts flock acquisition",
		"TestPulseWaitEveryExitNamesTheCursorLast":            "asserts flock acquisition",
		// D3's switch and the feed arms that now run behind a listening
		// waiter (ADR 0093, ranger-base-r3qz6): each one either arms the
		// waiter lock or probes it, which is the same 9l77f shape. The arms
		// in those two files that take NEITHER — the config spellings, the
		// wedge bound at the unit, the cap over pulseFeedWrite, and the
		// free-lock fallback — carry t.Parallel and are deliberately not
		// here.
		"TestPulseFeedIsTheDeliveryWhileAWaiterHoldsTheLock":        "asserts flock acquisition",
		"TestPulseFeedDeliversToAWorkingCoordinator":                "asserts flock acquisition",
		"TestPulseTypesWhenTheWaiterIsWedged":                       "asserts flock acquisition",
		"TestPulseReminderCursorIsTheFeedsNewestEntryNotZero":       "asserts flock acquisition",
		"TestPulseReminderCursorIsTheFeedsMaxSeqNotItsEntryCount":   "asserts flock acquisition",
		"TestPulseWaiterAtExactlyTheRenagIsStillListening":          "asserts flock acquisition",
		"TestPulseConcedesToAHolderItCannotAge":                     "asserts flock acquisition",
		"TestPulseConcedesAnUnaskableProbeToTheFeed":                "asserts flock acquisition",
		"TestPulseFeedArmDoesNotAdvanceTheRecordWhenTheAppendFails": "asserts flock acquisition",
		"TestPulseFeedOffKeepsTheTypedPathUnchanged":                "asserts flock acquisition",
		"TestPulseFeedAppendsADeltaNotTheSet":                       "asserts flock acquisition",
		"TestPulseFeedCountMoveIsOneTildeToken":                     "asserts flock acquisition",
		"TestPulseFeedRenagSaysStillAndNamesTheKeys":                "asserts flock acquisition",
		"TestPulseFeedPartialReadHoldsRatherThanClears":             "asserts flock acquisition",
		"TestQAPulseUnarmedIsTheRowWhileNobodyIsListening":          "asserts flock acquisition",
		// The two that ranger-base-zppcv moved into launchlock_test.go. The
		// first carried t.Parallel in worktree_test.go and is the only
		// acquisition test the rule above had missed: it releases a lock and
		// asserts the release read as free, which is the 9l77f shape exactly,
		// and its free-lock arm is the line that failed a pass unreproducibly.
		// Both are LOAD-BEARING today, not inert (ranger-base-g7ly8, escaped
		// from ranger-base-zppcv: measured the other way — delete these two
		// lines under -overlay and `check` reds on exactly these two names).
		// The reasoning that used to live here was inverted at the root:
		// wtApp's only $HOME read is hermetic, and filter 3 exempts hermetic
		// BY NAME (homeInTest, main.go:543), so going through wtApp is
		// precisely what does NOT taint. Neither test is var-, env- or
		// fakeDir-tainted either, and neither calls t.Parallel, so nothing
		// but this manual entry holds them serial — the day something else
		// taints them, the filter's own report will say so; until then this
		// is the only thing standing between `check` and a red gate.
		"TestTryLockLaunchesDoesNotWait":       "asserts flock acquisition",
		"TestTryLockLaunchesNamesWhichFailure": "asserts flock acquisition",
		// The opt-in live probe: it creates a real herdr workspace, types a
		// launch line into its pane and spends a model turn in it. One pane
		// and one CLI at a time is the whole shape of the measurement, and
		// it was only ever "eligible" here because ranger-base-385x took
		// away the t.Setenv that used to hold it out (the shim it installs
		// now reaches the pane by absolute path, not through PATH).
		"TestLiveRuntimeProbe": "drives a real herdr pane and one model turn",
		// The rig ranger-base-9l77f's folded-in ranger-base-fwuck asked
		// for: opt-in (RHQ_FORKRACE_PROBE), skipped by default. It spends
		// its whole budget forking real processes to manufacture the
		// fork()-duplicates-a-flocked-fd race this bead measured, on
		// EVERY fd this process has open — running it alongside any other
		// test would just add confounding forks and confounding locks to
		// the outcome it is trying to isolate, forever, not until some
		// future cleanup.
		"TestForkFlockRaceReadsAReleasedLockAsHeld": "manufactures the ranger-base-9l77f race process-wide, on purpose",
		// Drives a REAL backupLoop goroutine and times it: its treatment arm
		// asserts the second archive lands in under the 60s interval, and its
		// absence arm waits 3x that measured time. Both readings are wall
		// clock on a loop with its own ticker, so a parallel phase that
		// stretches the run stretches what it measures (ranger-base-wj7e9;
		// it takes ~11s serial). The pure-arithmetic half of the same fix,
		// TestQABackupLevelIsSampledFasterThanItFires, is parallel.
		"TestQABackupLoopSamplesTheLevelBetweenIntervals": "times a real loop against its own interval",
		// Statistical, not deterministic: it forks 8 children continuously
		// for its whole run to make a fork's fork() land inside a 3ms
		// hold-to-release window near-certain per round, and asserts ZERO
		// rounds where that overlap left a stale lock (ranger-base-d6zyu
		// finding 1). Its 100-round shape was tuned against a same-box
		// standalone probe's 70/300 rate; unrelated tests' own forking and
		// scheduling running alongside it in the parallel phase would move
		// that rate in either direction, changing what the assertion has
		// actually been measured against rather than just the wall clock.
		"TestBackupLockReleasesEvenWhenAForkOverlapsTheHold": "statistical fork/flock race tuned against a measured rate",
		// Env-tainted through a FUNC VALUE, which the call graph cannot
		// see: both reach unreadableKeychain (and its t.Setenv) as
		// `tc.err(t)` / `mk(t)` out of a table, and an identifier that is
		// never the callee of a CallExpr taints nothing. The taint is real —
		// since the darwin adapter became a composite (ADR 0019 D2 as
		// amended, ranger-base-5jdzh) a `security` exiting 44 consults the
		// credentials file, so that helper has to name a config directory
		// with no file in it or the row reads whatever the box has. Adding
		// t.Parallel here panics; this map is where the tool is told.
		"TestPlanReadHasFourCredentialFailureClasses": "env-tainted through a table's func value (unreadableKeychain)",
		"TestTheFourCredentialClassesAreDistinct":     "env-tainted through a table's func value (unreadableKeychain)",
		// The same shape one table over, and it arrived the day that table
		// left the test body (ranger-base-eomk4). Every row of
		// credLandSupplyGuards plants ONE ambient git source with t.Setenv,
		// and the arm calls them as `g.plant(t, tr)` out of a package-level
		// var — so the closures are no longer inside the test the call graph
		// reads, and nothing static can see the taint. The table is at
		// package level because arm 21
		// (TestQACredentialLandSupplyIsTotallyAccountedFor) censuses it
		// against credentialReadEnv's own supply: every variable supplied is
		// either a row here or a priced row saying why nothing can red when
		// it goes. Adding t.Parallel panics; the arm's own docstring says so
		// as well.
		"TestQACredentialLandShutsOutEveryAmbientSourceItsSupplyNames": "env-tainted through a table's func value (credLandSupplyGuards' t.Setenv plants)",
		// The ForkLock pins (execwrite.go, ranger-base-d26ak). Same shape as
		// the flock rows above, one level down: they READ whether
		// syscall.ForkLock is held for writing, and that lock is the one
		// every fork in this binary takes. A parallel sibling's subprocess
		// answers that question for them — the rig's own "free before the
		// window" control would read somebody else's fork as our lock — and
		// three of them HOLD it: for 250ms, for as long as a FIFO stays
		// unopened in open(2), and across a 4 MiB write into a FIFO of its
		// own — past the open and for the whole drain. The two FIFO holds
		// are bounded only by the pin's own cooperation, and only on the
		// path where the read end DOES open: the open releases the parked
		// writer, and each pin's poll is capped at 5s. When that open
		// FAILS, t.Fatalf fires before the draining defer is registered,
		// nothing else can release a write parked in open(2), and the hold
		// runs to the package's own timeout — what both pins call the one
		// failure a defer cannot rescue (execwrite_test.go). That unbounded
		// case, not the 5s, is what these rows would cost a parallel phase:
		// every other test's fork queues behind each of the three.
		// Serial, they have the process to themselves and cost ~1.5s.
		"TestUnderForkLockHoldsTheLockForTheWriteAndNoLonger":      "reads and holds the process-wide syscall.ForkLock",
		"TestUnderForkLockKeepsAConcurrentForkOutOfTheWriteWindow": "reads and holds the process-wide syscall.ForkLock",
		"TestWriteExecutableWritesAFileThatRuns":                   "reads and holds the process-wide syscall.ForkLock",
		"TestWriteExecutableWritesUnderTheForkLock":                "reads and holds the process-wide syscall.ForkLock",
		"TestWriteExecutableHoldsTheLockPastTheOpen":               "reads and holds the process-wide syscall.ForkLock",
		"TestCopySkillFileRoutesExecModeThroughTheForkLock":        "reads and holds the process-wide syscall.ForkLock (copySkillFile's dispatch into WriteExecutable, ranger-base-to7b5)",
		// Its own work is microseconds; the 5s ceiling it asserts against
		// is wall clock, not a timeout being tested, and a parallel phase
		// racing internal/posse's ~1200s of concurrent tests for CPU can
		// burn that 5s on a slow scheduler tick alone -- MEASURED green on
		// two full-package runs and red on a third with the same bytes
		// (ranger-base-d4u28, see the comment above the test itself in
		// verify_nx85_qa_test.go).
		"TestQAL3ProbeMustNotBlockOnANonRegularFileAtTheDispatchPath": "shares internal/posse's clock, dropped t.Parallel() on purpose",
		// Its subject is what TestMain left on the temp HOME's disk, and the
		// SERIAL PHASE is the whole of what makes it readable: Go releases a
		// package's parallel tests only once every serial test has run, so
		// here the only thing that can have prepared this HOME's git-global
		// snapshot is TestMain. Two PARALLEL tests prepare the same snapshot
		// (TestQATheInletPinCoversTheGitConfigFamilyOrSaysWhyNot,
		// TestQAInletPinCarriesEveryMeasuredNameAtItsMeasuredValue), which is
		// the flip this pin exists to prove harmless — pause it into their
		// phase and it is racing them for the answer, which is the flake
		// ranger-base-nycra fixed rather than a pin of it.
		"TestTheTempHomesGitGlobalRowDoesNotMoveUnderAParallelLaunch": "reads what TestMain left on disk, before the parallel prepares it grades",

		// ── internal/treepins (ranger-base-a3ntx) ────────────────────────
		// Keyed on the test name like every row above, so these are inert
		// while the subject is internal/posse; the two packages' test names
		// do not collide.
		//
		// The six drivers of `scripts/suite-lock.sh --self-test`, four of
		// them over a mutated copy. Each one starts a rig of real concurrent
		// processes that take flocks against a scratch lock dir of their own
		// (`_suite_lock_selftest` makes its own `mktemp -d` and exports
		// POSSE_SUITE_LOCK_DIR into it, so the FILESYSTEM is already
		// partitioned per run) and then asserts the queue's order and the
		// markers each arm leaves. That is the ranger-base-9l77f family —
		// "anything asserting who holds a lock is serial" — one process out,
		// and the thing a parallel phase would change is not the wall clock
		// but the rig: the arms share one `local fork_s` backstop, so a run
		// whose forks are queueing behind fifteen sibling tests' forks can
		// blow a backstop and print a failure about the queue
		// (ranger-base-8jxnl measured arm 22 paying all 60s of it on a quiet
		// box). The arms deliberately decide on evidence rather than on a
		// clock — suitelockdeadline_qa_test.go and
		// suitelockqueuedevidence_qa_test.go are the pins that keep them
		// that way — and the backstop is what is left over when that
		// evidence never arrives.
		//
		// Their wall is ranger-base-8jxnl's, not this map's: 177.3s of
		// internal/treepins' 282.80s, which is why the sweep that wrote
		// these lines is priced net of them. If that bead lands an early
		// exit on the acquire's own completion marker, re-read these six —
		// what holds them here is the rig, so a rig that no longer waits is
		// a different question.
		"TestQATheSuiteQueueStillProvesItQueues":                        "drives the suite-lock self-test's concurrent rig",
		"TestQATheSuiteQueueSelfTestCanFail":                            "drives the suite-lock self-test's concurrent rig",
		"TestQATheFilteredRunArmFailsOnEvidenceAndNotOnATimeout":        "drives the suite-lock self-test's concurrent rig",
		"TestQATheQueuedArmsFailOnEvidenceAndNotOnASlowFork":            "drives the suite-lock self-test's concurrent rig",
		"TestQASuiteLockStrictArmFailsWhenTheQueuedPathKillsTheWrapper": "drives the suite-lock self-test's concurrent rig",
		"TestQASuiteLockSelfTestIgnoresAnAmbientPosseEnvironment":       "drives the suite-lock self-test's concurrent rig",
		// Arms 4-6 of suitelock_qa_test.go: each holds slot 1 of a scratch
		// lock dir with a real syscall.Flock from THIS process, starts the
		// wrapper, and fails unless the wrapper's stderr says it is waiting
		// within 20s (awaitWaitingLine's time.After). An acquisition
		// assertion with a wall-clock deadline on top — the 9l77f rule
		// exactly, and the deadline is the part a parallel phase moves.
		"TestQATestTimesQueuesBehindAHeldSlot":    "asserts flock acquisition",
		"TestQAGotestQueuesBehindAHeldSlot":       "asserts flock acquisition",
		"TestQAMakeTreepinsQueuesBehindAHeldSlot": "asserts flock acquisition",
		// Forks two real process GROUPS — a backgrounded subshell around an
		// `env … sleep 30` — and grades them by liveness. Pid-scoped
		// throughout (`pgrep -P`, `pgrep -g`, `kill -0 "$KID"`), so it
		// cannot reach another test's processes and no other test can reach
		// its own; what holds it serial is the 0.4s settle its control arm
		// rests on. That arm reads `KID=$(pgrep -P "$LOOP_PID" | head -1)`
		// after 0.4s and Fatalfs if the grandchild is not alive — under a
		// parallel phase a subshell that has not forked yet leaves KID
		// empty, and the test then says the FIXTURE is the wrong shape,
		// which is the most expensive sentence a false red can print.
		"TestTheGroupReaperEndsWhatThePatternKillCouldNot": "forks real process groups and grades them after a 0.4s settle",
	}
	// Named parallel, and the counterpart of serial above: a test the three
	// filters call ineligible, that a human has READ and cleared. These are
	// the 45 ranger-base-btdvw went through one at a time; six of that 45 were
	// real and lost their t.Parallel in the same pass (costProviders,
	// AvailableCages x2, planAdapters, RHQ_PLAN_USAGE_URL x2). The rest are
	// here, per test and never per file, because a clearance is an argument
	// about ONE test's body and does not survive being generalised:
	//
	//   - "reads <clock>": blindT, lpouiT, pulseNow, catalogAt, ddivoT and
	//     govNow are package-level time.Time fixtures declared once and never
	//     assigned. The only "write" the filter sees is `.Add`, which on a
	//     time.Time returns a new value and mutates nothing — the over-read
	//     the writeMeth comment above describes. NOT fixed by exempting the
	//     vars: MEASURED, exempting the first three frees 64 further tests, so
	//     `check` would then demand t.Parallel on 64 tests nobody has read.
	//     That is a sweep, and this is not it.
	//   - "reads OpsPatterns": the shipped table is written once, by init(),
	//     compiling each ERE — before any test runs. Every test here ranges
	//     it read-only.
	//   - "calls sandboxApplyRefusal": the seam is a func var, and its one
	//     writer (rchFakeApplyRefusal in reachability_qa_test.go) is serial.
	//     Go resumes paused parallel tests only after the whole sequential
	//     pass is done, so a serial writer never overlaps a parallel reader.
	//   - "reads bwrapNestOnce and bwrapNestWhy": a sync.Once memo and the
	//     string it fills, written exactly once by the first caller of
	//     liveBwrapNestRefusal and never again (ADR 0096 D3's gate,
	//     internal/posse/wallvenue_test.go). This is a FOURTH kind of
	//     clearance and the strongest of the four, so it is worth saying how
	//     it differs: the write really does happen during a parallel test,
	//     which the three reasons above all avoid. What makes it safe is not
	//     timing but sync.Once's own guarantee — every Do returns after the
	//     one f has returned, so no reader can observe a half-written value
	//     and the var is a constant from the first read onward. Nothing else
	//     in the tree assigns either, which is what makes "once" true rather
	//     than hoped for. A test that assigned them to drive the gate would
	//     break this line, and that is why the clearance names the vars and
	//     not the helper.
	//
	// A clearance is not permanent: it says what the test's body did when it
	// was read. Add a write to one of these and the reason above stops being
	// true — which is why each line names the fact it rests on, and why the
	// gate READS that fact rather than the test's name: a clearance covers
	// exactly the written vars its reason names (clearanceCovers). A test
	// that reaches a var nobody cleared is flagged again, with the same
	// message as an uncleared one, however old its line here is. Before
	// ranger-base-acvq3 the key was the name alone, so one clearance waived
	// every future reason — measured: a costProviders write in a "reads
	// blindT" test passed `check` clean.
	parallelOK := map[string]string{
		// blindT (23)
		"TestEpochStartIsWallClockAligned":                           "reads blindT",
		"TestHarnessRatios":                                          "reads blindT",
		"TestPlanCache429WithoutRetryAfter":                          "reads blindT",
		"TestPlanCacheCapsALongRetryAfter":                           "reads blindT",
		"TestPlanCacheCoalescesConcurrentFetches":                    "reads blindT",
		"TestPlanCacheCorruptSnapshotRefetches":                      "reads blindT",
		"TestPlanCacheHonoursRetryAfterAcrossCallers":                "reads blindT",
		"TestPlanCacheLineRendersNothingOnAFailedRead":               "reads blindT",
		"TestPlanCacheLineSaysHowOldTheReadingIs":                    "reads blindT",
		"TestPlanCacheLogsAFailedRead":                               "reads blindT",
		"TestPlanCacheRefetchesPastTheAgeAsked":                      "reads blindT",
		"TestPlanCacheSuccessClearsTheCooldown":                      "reads blindT",
		"TestPlanCacheWithoutAStateDirStillReads":                    "reads blindT",
		"TestPlanCacheZeroAgeAlwaysAsks":                             "reads blindT",
		"TestPlanSnapshotFromBeforeTheSeamIsAMiss":                   "reads blindT",
		"TestProbeStateDriftAndCurrency":                             "reads blindT",
		"TestQAPlan429BackoffAsksTheBoundaryOnce":                    "reads blindT",
		"TestQAPlan429BackoffCredentialRefreshClearsTheCooldown":     "reads blindT",
		"TestQAPlan429BackoffCredentialRefreshRestartsTheEscalation": "reads blindT",
		"TestQAPlan429BackoffEscalatesAcrossAStorm":                  "reads blindT",
		"TestQAPlan429BackoffLogStaysReadable":                       "reads blindT",
		"TestQAPlan429BackoffLogsTheRawRetryAfter":                   "reads blindT",
		"TestQAPlan429BackoffReadsAPreUpgradeSnapshot":               "reads blindT",
		"TestQAPlan429BackoffResetsOnSuccess":                        "reads blindT",
		"TestQAPlan429BackoffUnchangedCredentialStillCoolsDown":      "reads blindT",
		"TestQAQuiet429EscalationSpansCallers":                       "reads blindT",
		"TestScoreIssues":                                            "reads blindT",
		// lpouiT (7)
		"TestQAPlan429BackoffIsOnTheLoudLine":           "reads lpouiT",
		"TestQAPlanStaleClassIgnoresABracketedSentence": "reads lpouiT",
		"TestQAPlanStaleLineIsTheMeasuredHour":          "reads lpouiT",
		"TestQAPlanStaleQuietWhereTheLineWouldLie":      "reads lpouiT",
		"TestQAPlanStaleStreakAndClass":                 "reads lpouiT",
		"TestQAPlanStaleStreakStopsAtATornLine":         "reads lpouiT",
		"TestQAPlanStaleThresholdIsAnEdge":              "reads lpouiT",
		// pulseNow (5)
		"TestQAScorecardCarriesTheShopPulseSection":            "reads pulseNow",
		"TestQAShopPulseArithmetic":                            "reads pulseNow",
		"TestQAShopPulseCountsTheUnclassifiedBucketSeparately": "reads pulseNow",
		"TestQAShopPulseLineReplacesTheRawOpenCount":           "reads pulseNow",
		"TestQAShopPulseNamesARepoItCouldNotRead":              "reads pulseNow",
		// catalogAt (4): the frozen instant the catalog-age pins date their
		// reading at, so a whole-minute render is exact (ranger-base-5hjyh).
		"TestAReadingInsideItsLeaseCarriesNoAgeClause":               "reads catalogAt",
		"TestProbeHonoursALiveCooldown":                              "reads catalogAt",
		"TestQA7vpAStaleCatalogLaunchesTheAskedForIdAndMarksNothing": "reads catalogAt",
		"TestVerdictNamesTheAgeOfTheReadingAndTheProbeOutcome":       "reads catalogAt",
		// ddivoT (3): the frozen instant ranger-base-ddivo's pins date the
		// incident's reading at — read only, and the reading itself is
		// seeded per test under a t.TempDir.
		"TestQAStaleLineNamesTheUnarmedGuardInsteadOfTheHeadroomRule": "reads ddivoT",
		"TestQAUnarmedGuardStillAsksWhileTheShopSpends":               "reads ddivoT",
		"TestQAWatchLoopRunningUnmutesTheMeter":                       "reads ddivoT",
		// govNow (9): the frozen instant the governance fixtures date their
		// set at, so an age assertion is not a stopwatch race
		// (govern_test.go). Read only — every use is `govNow.Add(…)`, which
		// returns a new time.Time and mutates nothing — and each test's own
		// state is a t.TempDir and a scratch herdr it alone holds.
		"TestG11AbstainsOnAStampThatNamesNoCommit": "reads govNow",
		"TestG11FiresAtTheThresholdAndNotBelowIt":  "reads govNow",
		"TestG11IsSilentForACurrentLauncher":       "reads govNow",
		"TestG11KeyCarriesTheDoublingStep":         "reads govNow",
		// The last two arrived with ranger-base-7ebv6 and reach govNow the
		// same way, through govIn: one declares a linked worktree as
		// `queue_repo:` and one a stray directory under its own personas
		// dir, both inside their own t.TempDir.
		"TestGovG13QueueRepoInALinkedWorktreeReadsTheReposMark":  "reads govNow",
		"TestGovG14ADirectoryThatIsNotAPersonaIsNotACondition":   "reads govNow",
		"TestLauncherBehindMaxIsConfigurable":                    "reads govNow",
		"TestShopCheckDefaultsToThisInstancesOwnLauncherReading": "reads govNow",
		"TestTheAllClearCannotPrintBeneathALaggingLauncher":      "reads govNow",
		// OpsPatterns (2)
		"TestQAEveryOpsHitInTrackedMarkdownIsRuled": "reads OpsPatterns",
		"TestQAOpsShapeTableCanStillSayNo":          "reads OpsPatterns",
		// sandboxApplyRefusal (5). The fourth reaches the seam through
		// sbSkipUnlessSandboxable, added at its head under ranger-base-26y03
		// because a caged seat cannot nest the sandbox the arm launches. So
		// does the fifth (ranger-base-q9bqu), which reaches it through its
		// own runner as well; its own state is a listening socket under a
		// per-test fixture root and it writes no package var.
		"TestQASandboxApplyProbeAgreesWithARenderedProfile": "calls sandboxApplyRefusal",
		"TestQASandboxApplyProbeGrid":                       "calls sandboxApplyRefusal",
		"TestQASandboxExecStaysOnPathInsideTheCage":         "calls sandboxApplyRefusal",
		"TestQASelfCheckAnswersInsideASeatbelt":             "calls sandboxApplyRefusal",
		"TestLiveSeatbeltUnixConnectDenyHoldsAtConnectTime": "calls sandboxApplyRefusal",
		// coldExecRewrite (1): the cold-first-exec injector's one seam into
		// internal/posse/execwrite.go (ADR 0085 D2/D3). It is assigned in
		// TestMain, before m.Run, and by nothing else in the tree — so once
		// any test can run it is a constant, and reading it races nothing.
		// This test reads it to assert TestMain installed it at all; the
		// rest of its state is a t.TempDir and a child process it alone
		// starts.
		"TestColdExecHookWiringChild": "reads coldExecRewrite",
		// testHomeLock and testHomeOwned (1): ADR 0089 D1's lock on the temp
		// HOME, and TestMain's own ownHome. Both are assigned in TestMain
		// before m.Run and by nothing else in the tree, so once any test can
		// run they are constants for the life of the binary and reading them
		// races nothing — the same argument as coldExecRewrite above, and
		// the same shape. This test reads the pair to ask whether THIS
		// process is the creator and whether it is holding the lock; the
		// measurement itself is an out-of-process `flock -n` on $HOME, which
		// is read-only and answers the same for every reader.
		"TestTheCreatorHoldsAFlockOnItsTempHome": "reads testHomeLock and testHomeOwned",
		// bwrapNestOnce and bwrapNestWhy (27): ADR 0096 D3's gate, reached
		// through bgLiveSkip (bsLiveFixture too), bhLiveFixture, btLive and wwLiveFixture. Every
		// one of these arms execs a real bwrap, so each asks the gate whether
		// THIS process can nest one; the answer is memoized because the only
		// thing that could change it is this box gaining or losing a wall,
		// which does not happen inside one test binary. The rest of each
		// test's state is its own temp root.
		"TestLiveBwrapGitRefsCanMoveAPeerSessionsRef":                      "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapGitRefsCommitsAfterAnOutsidePackRefs":                "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapGitRefsCommitsOnTheSessionBranch":                    "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapGitRefsRefusesTheSharedGitState":                     "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapGitRefsReadsAnOutsideKillAsNothingMeasured":          "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapGitRefsWithoutTheKeepFileNeverCommitsIntoAPrunedDir": "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapWholeTreeDenyGetsNoGitWriteInItsSession":             "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapWalledSeatCommitsDetachedAndCannotWriteARef":         "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapSeatStoreRefusesRewritingASharedObject":              "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapSeatStoreLandsHonestWorkAndNeverATamperedObject":     "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapSeatStoreOperatorGcAfterTheWatchPassImport":          "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapSeatStoreHostPathIsUnreachableInTheWall":             "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapHideIsNotWalkedAroundThroughProcRoot":                "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapHidesTheRuntimeDirsControlEndpoints":                 "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapWithoutHideReachesTheRuntimeDir":                     "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapFollowsATmpSourceLinkAndTheRenderRefusesIt":          "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapSeatTmpKeepsTheSeatOutOfTheHostsTmp":                 "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveBwrapWithoutSeatTmpReachesTheHostsTmp":                    "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveWallWatchBackstopFilesAWatcherThatDiedUnderARunningSeat":  "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveWallWatchBackstopKillsASeatOrphanedWithItsWatcherGone":    "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveWallWatchBackstopKillsASeatWhoseWatcherIsGone":            "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveWallWatchDiscardsAPromptLargerThanTheTerminalQueue":       "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveWallWatchDiscardsWhatWasTypedIntoTheKilledSeat":           "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveWallWatchKillsASeatItsBwrapLeftRunning":                   "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveWallWatchKillsASeatWhoseBackstopRecordCannotBeWritten":    "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveWallWatchKillsASeatWhoseWallComesOffAndFilesOneBead":      "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveWallWatchPassesTheSeatsOwnExitCode":                       "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveWallWatchReadsAnOutsideKillAsNothingMeasured":             "reads bwrapNestOnce and bwrapNestWhy",
		"TestLiveWallWatchRefusesToReleaseASeatMissingAWallAtLaunch":       "reads bwrapNestOnce and bwrapNestWhy",
		// upgradeConditionSource (5): ADR 0092 D4's row partition, the table
		// `posse upgrade`'s rollback is computed over. It is a shipped map
		// written at compile time, and these five tests all RANGE it —
		// the census that asks whether every row has a class, the two over
		// rule 4's printed answer, the value pin, and rule 5's reader.
		//
		// Its one writer is TestUpgradeEveryRowCrossingIsClassedByTheTargets-
		// Answer (upgradeverify_test.go, ranger-base-nt5xd), which deletes
		// ONE row at a time and restores it in t.Cleanup, because "a judge
		// whose table predates the row" is this binary's table minus that
		// entry and there is no other way to be that binary. That test is
		// SERIAL, deliberately and with this line as the reason: Go resumes
		// paused parallel tests only once the whole sequential pass is done,
		// so a serial writer never overlaps a parallel reader — the same
		// argument as `calls sandboxApplyRefusal` above, and the same shape.
		//
		// WHAT WOULD BREAK IT: a test that writes this table and carries
		// t.Parallel. That is not caught by these lines — a clearance says
		// what the state was when it was read — so a bead adding one must
		// take the write serial or take these five clearances away with it.
		"TestQAEveryStatusConditionCodeHasAnUpgradeClass": "reads upgradeConditionSource",
		"TestUpgradeClassWordIsTotal":                     "reads upgradeConditionSource",
		"TestUpgradeClassesIsTheWholeTableAndNothingElse": "reads upgradeConditionSource",
		"TestUpgradeEveryConditionClassIsPinnedByValue":   "reads upgradeConditionSource",
		"TestUpgradeParseClassesReadsTheMarkedLinesAlone": "reads upgradeConditionSource",

		// ── internal/treepins (ranger-base-a3ntx) ────────────────────────
		// This map is keyed on the test name alone and the tool runs one
		// package at a time, so the rows below are inert while the subject
		// is internal/posse and vice versa — `extra` reports the other
		// package's rows as `stale`, which is what that word means here and
		// not a finding. The two packages' test names do not collide.
		//
		// acReCache (3): the regexp memo ambientcensus_qa_test.go's arms
		// share. This is the FIFTH kind of clearance and the same strength
		// as "reads bwrapNestOnce and bwrapNestWhy" one primitive over: the
		// write really does happen during a parallel test, and what makes it
		// safe is sync.Mutex rather than timing. Every read and every write
		// of the map is inside acRe, between acReMu.Lock() and its deferred
		// Unlock, and acRe is the only function in the package that names
		// the map — so no caller can observe a torn map and none can race
		// the compile. The VALUES are *regexp.Regexp, which is safe for
		// concurrent use by construction and which nothing here mutates
		// after MustCompile. The declaration carries the same argument, and
		// says what an unlocked map would cost: `fatal error: concurrent
		// map read and map write`, which is not a FAIL anyone can read.
		"TestQAEachFindingFourFixtureArmGradesMembershipOfItsOwnPlantedPid": "reads and writes acReCache under acReMu",
		"TestQANoFindingFourVerdictReadsACensusValueAcrossALaterCensus":     "reads and writes acReCache under acReMu",
		"TestQATheCrossCensusReadRuleRedsTheDeltaSpellingItWasWrittenFor":   "reads and writes acReCache under acReMu",
		// twdDoors (4): the tree-wide door register. A package-level slice
		// literal, assigned once at initialisation and by nothing else in
		// the tree — no `twdDoors =`, no `append(twdDoors`, no write through
		// an element. The only thing the filter sees is `found =
		// &twdDoors[i]` in the complement-door arm, an address taken so the
		// rows after it can read `found.variable` and `found.target`; the
		// file writes nothing through `found`, and the var is a constant for
		// the life of the binary. That is the "reads OpsPatterns" argument
		// with a slice in place of a map, and the `&` is why the three
		// filters cannot see it.
		"TestQAEveryTreeWidePinHasADoor":                                 "reads twdDoors",
		"TestQAEveryTreepinsDoorFilterNamesItsPins":                      "reads twdDoors",
		"TestQAMakeTestOpensTheTreeWideDoors":                            "reads twdDoors",
		"TestQATheTreepinsComplementDoorIsThePackageMinusItsPricedTable": "reads twdDoors",
	}
	// ── filter 2: written package-level vars named anywhere reachable ────
	varTainted := propagateIn(funcs, func(g *fn) bool {
		for id := range g.idents {
			if writtenVars[id] && !exempt[id] {
				return true
			}
		}
		return false
	}, inTests)
	// ── filter 2b: the PARENT-side fake dir ──────────────────────────────
	// fakeDir() with no argument answers $RHQ_FAKE_DIR, and after ADR 0047
	// D1 that variable is not set in the parent — so in a test it resolves
	// to the binary's own directory, which every test in the binary shares.
	// fakeDirOf(t) is the per-test one. This is not the fakeDirs exemption
	// above: that map IS partitioned per test (by the *testing.T — see the
	// exemption note above), and this call is the one way to read past the
	// partition. MEASURED (ranger-base-pj87l): three sites in
	// closeddirty_test.go read a bd call log this way, and two of them
	// failed in two different full runs once the tests around them went
	// parallel — "no closed-dirty create in the bd log" is a read of the
	// wrong log, not a sweep that did not run.
	fakeDirTainted := propagateIn(funcs, func(g *fn) bool { return g.bareFakeDir }, inTests)

	// ── filter 3: $HOME readers outside the App, reached from a test ─────
	homeRoots := map[string]bool{}
	for n, gs := range funcs {
		for _, g := range gs {
			if !g.isTest && g.homeRd {
				homeRoots[n] = true
			}
		}
	}
	homeTainted := propagate(funcs, func(g *fn) bool { return !g.isTest && g.homeRd })
	// D3 (ADR 0047): the shared $HOME is a shared FILE only where something
	// writes under it, and the one writer is SeedClaudeTrust ->
	// ClaudeConfigFile() under a flock, keyed on the per-test repo path. So
	// the tests to read are the ones whose own test-file code reaches that
	// file — a per-key assertion is safe, the file whole or absent is not.
	trustNames := map[string]bool{
		"ClaudeConfigFile": true, "SeedClaudeTrust": true, "lockClaudeConfig": true,
		"claudeTrustProbe": true, "claudeOutsideReadProbe": true,
		"ClaudeTrusted": true, "claudeOutsideReadSeen": true, "SeedClaudeOutsideRead": true,
	}
	d3 := propagateIn(funcs, func(g *fn) bool {
		for id := range g.idents {
			if trustNames[id] {
				return true
			}
		}
		for c := range g.calls {
			if trustNames[c] {
				return true
			}
		}
		return g.claudeCfgLit
	}, inTests)
	// D3, second half and the one the claude-config pass missed: a TEST
	// that reaches $HOME from its own code. The shared home is only shared
	// where something writes into it, and the writers the product owns are
	// keyed (SeedClaudeTrust per repo path) — but a fixture that plants
	// files under $HOME/.grok, $HOME/.codex or $HOME/.claude is writing to
	// one directory every other test also reads. grokPoolPassFull is the
	// measured instance: os.UserHomeDir(), then a session transcript under
	// it, then a guard that sums EVERY session there.
	// hermetic is not a root: it reads $HOME only to Join the per-test
	// worktrees root under it (ADR 0047 D2), and every backend test calls it.
	homeInTest := propagateIn(funcs, func(g *fn) bool { return g.homeRd && g.name != "hermetic" }, inTests)
	// the one WRITER under $HOME plus its lock
	writeRoots := map[string]bool{"SeedClaudeTrust": true, "lockClaudeConfig": true}
	writeTainted := propagate(funcs, func(g *fn) bool { return writeRoots[g.name] && !g.isTest })

	// reached: per test, the written package vars it names anywhere in the
	// test-file functions it calls — filter 2's verdict with the var kept,
	// which is what a clearance has to be compared against.
	reached := map[string][]string{}
	// reachedPairs: the same walk, kept as fn:var pairs so the extra row can
	// name which function reaches each var (ranger-base-dwn2v) — a clearance
	// still matches on the bare var, so reached above is untouched.
	reachedPairs := map[string][]string{}
	// otherFlag: held back by something a parallelOK line cannot argue away
	// — the environment, the binary-wide fakeDir(), or a serial entry.
	otherFlag := func(name string) bool {
		return envTainted[name] || fakeDirTainted[name] || serial[name] != ""
	}
	var tests []*fn
	for _, gs := range funcs {
		for _, g := range gs {
			if g.topTest {
				tests = append(tests, g)
				reached[g.name], reachedPairs[g.name] = reachedVars(funcs, g.name, writtenVars, exempt)
			}
		}
	}
	sort.Slice(tests, func(i, j int) bool { return tests[i].name < tests[j].name })

	mode := "summary"
	if len(os.Args) > 2 {
		mode = os.Args[2]
	}
	switch mode {
	case "summary":
		fmt.Printf("package vars: %d, written: %d\n", len(pkgVars), len(writtenVars))
		fmt.Printf("$HOME readers outside a test file: %d\n", len(homeRoots))
		nEnv, nVar, nClean, nHome, nWrite, nD3, nHT, nNamed := 0, 0, 0, 0, 0, 0, 0, 0
		for _, g := range tests {
			if envTainted[g.name] {
				nEnv++
				continue
			}
			nClean++
			if serial[g.name] != "" {
				nNamed++
			}
			if varTainted[g.name] {
				nVar++
			}
			if homeTainted[g.name] {
				nHome++
			}
			if writeTainted[g.name] {
				nWrite++
			}
			if !varTainted[g.name] && d3[g.name] {
				nD3++
			}
			if !varTainted[g.name] && homeInTest[g.name] {
				nHT++
			}
		}
		fmt.Printf("top-level tests: %d\n", len(tests))
		fmt.Printf("  env-tainted (must stay serial):        %d\n", nEnv)
		fmt.Printf("  env-clean:                             %d\n", nClean)
		fmt.Printf("    of those, name a written pkg var:    %d\n", nVar)
		fmt.Printf("    of those, reach a $HOME reader:      %d\n", nHome)
		fmt.Printf("    of those, reach SeedClaudeTrust/lock:%d\n", nWrite)
		fmt.Printf("  D3 to read by hand (eligible AND touch the claude config in test code): %d\n", nD3)
		fmt.Printf("  D3b eligible AND read $HOME from test code: %d\n", nHT)
		nFake := 0
		for _, g := range tests {
			if !envTainted[g.name] && fakeDirTainted[g.name] {
				nFake++
			}
		}
		fmt.Printf("  reach the binary-wide fakeDir() rather than fakeDirOf(t): %d\n", nFake)
		fmt.Printf("    named serial by hand (see the map): %d\n", nNamed)
	case "eligible": // env-clean AND no written pkg var AND not named serial
		for _, g := range tests {
			if !envTainted[g.name] && !varTainted[g.name] && !fakeDirTainted[g.name] && serial[g.name] == "" {
				fmt.Printf("%s\t%s\n", g.file, g.name)
			}
		}
	case "check":
		// The gate `make test` runs (ranger-base-pj87l). It is deterministic
		// — a static read of the same files, no clock and no box — which is
		// the only kind of red this package's timing story can afford: see
		// the charter in scripts/test-times.sh, which refuses to fail on a
		// wall clock for exactly that reason. What it catches is the DECAY
		// that produced the wall twice: a test lands, is eligible, carries
		// no t.Parallel, and nothing says so until the package outruns its
		// ceiling four days later.
		var unmarked, extra, shared []string
		for _, g := range tests {
			eligible := !envTainted[g.name] && !varTainted[g.name] && !fakeDirTainted[g.name] && serial[g.name] == ""
			switch {
			case eligible && !g.hasParallel:
				unmarked = append(unmarked, g.file+"\t"+g.name)
			case fakeDirTainted[g.name] && g.hasParallel:
				// This one IS a failure, unlike the note below: a parallel
				// test reading the binary-wide fakeDir() reads a log every
				// other test writes, and it fails as "the thing under test
				// did not happen" (ranger-base-pj87l).
				shared = append(shared, g.file+"\t"+g.name)
			case !eligible && g.hasParallel && !clearanceCovers(parallelOK[g.name], reached[g.name], otherFlag(g.name)):
				extra = append(extra, g.file+"\t"+g.name)
			}
		}
		if len(extra) > 0 {
			// This WAS a note, for as long as the set was a backlog nobody
			// had read: taking t.Parallel off a green test is a decision, not
			// a sweep, and the 45 that predated the filter (i7fa) were not
			// this tool's to decide. ranger-base-btdvw read all 45 — six lost
			// their t.Parallel, 39 are cleared in parallelOK above — so the
			// backlog is gone and what is left is decay: a test arriving with
			// t.Parallel over shared state and no argument for it. That is
			// the same failure the unmarked list below catches, in the other
			// direction, and it gets the same treatment.
			fmt.Fprintf(os.Stderr, "testparallel: %d test(s) carry t.Parallel that this tool would not give:\n", len(extra))
			for _, u := range extra {
				fmt.Fprintf(os.Stderr, "  %s\n", u)
			}
			fmt.Fprintf(os.Stderr, "\nRun `go run ./cmd/testparallel %s extra` for the var or env root behind\n"+
				"each. Then either drop t.Parallel and say why at the test, or — if the\n"+
				"state is read-only, per-test-keyed, or written only by serial tests — add\n"+
				"a line to parallelOK in cmd/testparallel/main.go naming that argument. The\n"+
				"line covers the vars its reason names and no other, so name every one.\n", dir)
			os.Exit(1)
		}
		if len(shared) > 0 {
			fmt.Fprintf(os.Stderr, "testparallel: %d parallel test(s) read the binary-wide fakeDir() instead of fakeDirOf(t):\n", len(shared))
			for _, u := range shared {
				fmt.Fprintf(os.Stderr, "  %s\n", u)
			}
			fmt.Fprintf(os.Stderr, "\nfakeDirOf(t) is the per-test one. fakeDir() answers the binary's own\n"+
				"directory in the parent since ADR 0047 D1, so a parallel test reading a bd\n"+
				"or herdr call log through it reads every other test's calls too.\n")
			os.Exit(1)
		}
		if len(unmarked) == 0 {
			fmt.Printf("testparallel: %s clean — every one of the %d eligible tests carries t.Parallel\n", dir, countEligible(tests, envTainted, varTainted, fakeDirTainted, serial))
			return
		}
		fmt.Fprintf(os.Stderr, "testparallel: %d tests in %s can take t.Parallel and do not:\n", len(unmarked), dir)
		for _, u := range unmarked {
			fmt.Fprintf(os.Stderr, "  %s\n", u)
		}
		fmt.Fprintf(os.Stderr, "\nAdd `t.Parallel()` as the first line of each, or give it a reason in the\n"+
			"serial map in cmd/testparallel/main.go. This package is one test binary on\n"+
			"one clock and has outrun that clock twice (ranger-base-2ggb, ranger-base-pj87l).\n")
		os.Exit(1)
	case "extra":
		// Every test carrying t.Parallel the three filters would not give it,
		// with what holds it back and whether a human has cleared it. The
		// list `check` fails on is this one, minus the CLEARED rows.
		for _, g := range tests {
			if !g.hasParallel {
				continue
			}
			var why []string
			if envTainted[g.name] {
				why = append(why, "env")
			}
			if varTainted[g.name] {
				// fn:var pairs, not the bare var: "extra" has to name which
				// function reaches each one, or its own error message
				// ("run ... extra for the var ... behind each") cannot be
				// followed (ranger-base-dwn2v).
				why = append(why, "pkgvar("+strings.Join(reachedPairs[g.name], " ")+")")
			}
			if fakeDirTainted[g.name] {
				why = append(why, "fakeDir")
			}
			if serial[g.name] != "" {
				why = append(why, "named-serial")
			}
			if len(why) == 0 {
				continue
			}
			state := "UNCLEARED"
			switch ok := parallelOK[g.name]; {
			case ok == "":
			case clearanceCovers(ok, reached[g.name], otherFlag(g.name)):
				state = "cleared: " + ok
			default:
				// A clearance that no longer describes the test: the gate
				// fails this row exactly as it fails an uncleared one.
				state = "UNCLEARED (recorded \"" + ok + "\" does not cover it)"
			}
			fmt.Printf("%-14s %s\t%s\t%s\n", strings.Join(why, ","), g.file, g.name, state)
		}
		// A clearance for a test that is no longer flagged is dead weight: it
		// reads as an argument someone is relying on. Named, not fatal —
		// removing a t.Parallel should not have to touch this file in the
		// same commit.
		flagged := map[string]bool{}
		for _, g := range tests {
			if g.hasParallel && (envTainted[g.name] || varTainted[g.name] || fakeDirTainted[g.name] || serial[g.name] != "") {
				flagged[g.name] = true
			}
		}
		var stale []string
		for n := range parallelOK {
			if !flagged[n] {
				stale = append(stale, n)
			}
		}
		sort.Strings(stale)
		for _, n := range stale {
			fmt.Printf("%-14s %s\t%s\n", "stale", "parallelOK", n)
		}
	case "envroots":
		// The census the next round of this work needs: every function that
		// writes the process environment, with the number of top-level tests
		// it holds serial that NO OTHER root also holds. That second number
		// is the one to sort by — a root sharing all its tests with another
		// root buys nothing on its own.
		var roots []string
		rootVars := map[string]string{}
		for n, gs := range funcs {
			for _, g := range gs {
				if !g.isTest || !g.envRoot {
					continue
				}
				var vs []string
				for v := range g.envVars {
					vs = append(vs, v)
				}
				sort.Strings(vs)
				if _, seen := rootVars[n]; !seen {
					roots = append(roots, n)
				}
				rootVars[n] = strings.Join(vs, ",")
			}
		}
		sort.Strings(roots)
		countTests := func(t map[string]bool) int {
			n := 0
			for _, g := range tests {
				if t[g.name] {
					n++
				}
			}
			return n
		}
		total := countTests(envTainted)
		type row struct {
			name, vars  string
			alone, only int
		}
		var rows []row
		for _, r := range roots {
			one := propagateIn(funcs, func(g *fn) bool { return g.name == r && g.envRoot }, inTests)
			rest := propagateIn(funcs, func(g *fn) bool { return g.envRoot && g.name != r }, inTests)
			rows = append(rows, row{r, rootVars[r], countTests(one), total - countTests(rest)})
		}
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].only != rows[j].only {
				return rows[i].only > rows[j].only
			}
			return rows[i].alone > rows[j].alone
		})
		fmt.Printf("%d env roots hold %d of %d top-level tests serial\n", len(rows), total, len(tests))
		fmt.Printf("%-6s %-6s %s\n", "ONLY", "REACH", "root / variables")
		for _, r := range rows {
			if r.alone == 0 {
				continue
			}
			fmt.Printf("%-6d %-6d %s\t%s\n", r.only, r.alone, r.name, r.vars)
		}
	case "named-serial":
		var ks []string
		for k, why := range serial {
			ks = append(ks, k+"\t"+why)
		}
		sort.Strings(ks)
		for _, k := range ks {
			fmt.Println(k)
		}
	case "varserial":
		for _, g := range tests {
			if !envTainted[g.name] && varTainted[g.name] {
				fmt.Printf("%s\t%s\n", g.file, g.name)
			}
		}
	case "d3":
		for _, g := range tests {
			if !envTainted[g.name] && !varTainted[g.name] && d3[g.name] {
				fmt.Printf("%s\t%s\n", g.file, g.name)
			}
		}
	case "hometestroots":
		var ks []string
		for n, gs := range funcs {
			for _, g := range gs {
				if g.isTest && g.homeRd {
					ks = append(ks, g.file+"\t"+n)
				}
			}
		}
		sort.Strings(ks)
		for _, k := range ks {
			fmt.Println(k)
		}
	case "hometest":
		for _, g := range tests {
			if !envTainted[g.name] && !varTainted[g.name] && homeInTest[g.name] {
				fmt.Printf("%s\t%s\n", g.file, g.name)
			}
		}
	case "homereach":
		for _, g := range tests {
			if !envTainted[g.name] && !varTainted[g.name] && writeTainted[g.name] {
				fmt.Printf("%s\t%s\n", g.file, g.name)
			}
		}
	case "homeroots":
		var ks []string
		for k := range homeRoots {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		for _, k := range ks {
			for _, g := range funcs[k] {
				if !g.isTest && g.homeRd {
					fmt.Printf("%s\t%s\n", g.file, k)
				}
			}
		}
	case "varimpact":
		for v := range writtenVars {
			one := map[string]bool{v: true}
			tt := propagateIn(funcs, func(g *fn) bool {
				for id := range g.idents {
					if one[id] {
						return true
					}
				}
				return false
			}, inTests)
			n := 0
			for _, g := range tests {
				if !envTainted[g.name] && tt[g.name] {
					n++
				}
			}
			if n > 0 {
				fmt.Printf("%5d  %s\n", n, v)
			}
		}
	case "writtenvars":
		var ks []string
		for k := range writtenVars {
			ks = append(ks, k)
		}
		sort.Strings(ks)
		fmt.Println(strings.Join(ks, "\n"))
	}
}

func isT(e ast.Expr) bool {
	se, ok := e.(*ast.StarExpr)
	if !ok {
		return false
	}
	sel, ok := se.X.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == "T"
}

// reachedVars answers the written, non-exempt package vars a test names in
// its own body or in any test-file function it transitively calls. It is
// filter 2 (varTainted) with the var kept: the same walk over the same
// functions, so a test is in reached iff it is varTainted.
//
// It also answers, from the same walk, which function reaches each var: the
// deduped "fn:var" pairs (ranger-base-dwn2v) — needed because reachedVars'
// vars alone name the state but not where the test picks it up, which is
// what a patch-run-revert cycle on this file used to have to answer by hand.
func reachedVars(funcs map[string][]*fn, test string, writtenVars, exempt map[string]bool) (vars, pairs []string) {
	seen := map[string]bool{test: true}
	queue := []string{test}
	varSet := map[string]bool{}
	pairSet := map[string]bool{}
	for len(queue) > 0 {
		n := queue[0]
		queue = queue[1:]
		for _, g := range funcs[n] {
			if !g.isTest {
				continue
			}
			for id := range g.idents {
				if writtenVars[id] && !exempt[id] {
					varSet[id] = true
					pairSet[g.name+":"+id] = true
				}
			}
			for c := range g.calls {
				if !seen[c] {
					seen[c] = true
					queue = append(queue, c)
				}
			}
		}
	}
	for v := range varSet {
		vars = append(vars, v)
	}
	sort.Strings(vars)
	for p := range pairSet {
		pairs = append(pairs, p)
	}
	sort.Strings(pairs)
	return vars, pairs
}

// clearanceCovers answers whether a parallelOK reason waives a test AS IT IS
// TODAY. A clearance is an argument about named state, so it covers a test
// only when (a) written package vars are the whole of what holds the test
// back — no reason string argues away the environment, the binary-wide
// fakeDir() or a serial entry — and (b) every var the test reaches is named
// in the reason, as a whole identifier. A cleared test that grows a write to
// a var its line does not name is therefore a NEW finding, not a waived one
// (ranger-base-acvq3). Matching is by identifier so "reads blindT" covers
// blindT and nothing that merely contains it.
func clearanceCovers(reason string, vars []string, otherFlag bool) bool {
	if reason == "" || otherFlag || len(vars) == 0 {
		return false
	}
	named := map[string]bool{}
	for _, w := range strings.FieldsFunc(reason, func(r rune) bool {
		return !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_')
	}) {
		named[w] = true
	}
	for _, v := range vars {
		if !named[v] {
			return false
		}
	}
	return true
}

func countEligible(tests []*fn, envTainted, varTainted, fakeDirTainted map[string]bool, serial map[string]string) int {
	n := 0
	for _, g := range tests {
		if !envTainted[g.name] && !varTainted[g.name] && !fakeDirTainted[g.name] && serial[g.name] == "" {
			n++
		}
	}
	return n
}

func propagate(funcs map[string][]*fn, root func(*fn) bool) map[string]bool {
	return propagateIn(funcs, root, func(*fn) bool { return true })
}

// propagateIn is propagate restricted to the functions consider admits: the
// env and package-var filters run over the TEST files alone, because no
// non-test file in this package writes the environment (verified) and every
// product function names its own package vars, which would taint the world.
func propagateIn(funcs map[string][]*fn, root func(*fn) bool, consider func(*fn) bool) map[string]bool {
	tainted := map[string]bool{}
	for n, gs := range funcs {
		for _, g := range gs {
			if consider(g) && root(g) {
				tainted[n] = true
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for n, gs := range funcs {
			if tainted[n] {
				continue
			}
			for _, g := range gs {
				if !consider(g) {
					continue
				}
				for c := range g.calls {
					if tainted[c] {
						tainted[n] = true
						changed = true
						break
					}
				}
				if tainted[n] {
					break
				}
			}
		}
	}
	return tainted
}
