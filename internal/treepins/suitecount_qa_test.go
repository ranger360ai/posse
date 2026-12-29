package treepins

// QA pins for ranger-base-vqcsv — the suite's THIRD environmental red, the one
// that reports itself as nothing — and for ranger-base-y587i, its follow-up.
//
// Claim: every `go test` this Makefile QUEUES carries `-count=1`, a queued
// suite line that does NOT spell it is given it by the queue, and the wrapper
// says what the box has left before the packages run.
//
// MEASURED 2026-12-28/29 on the machine that runs every session's suite (linux
// 7.2.15, 16 cores, 27.2 GiB, go1.27.3-X:nodwarf5). Two full suites at once
// left the box with 208 MB and 1,601 MB available in two readings, and the
// runtime reaped a background process for memory pressure three times in one
// day. The box-wide queue (ranger-base-uvzjk) was working throughout — two
// slots, two suites — which is what moved this bead off the slot count: the
// cost was ONE PROCESS per suite, the `go test` driver, holding a parse of
// internal/posse's testlog.
//
// A testlog is one line per file operation, written so cmd/go can decide
// whether a cached test result is still valid. internal/posse's measured
// 2,949,120,006 bytes, 98.5% `stat` lines — on the order of 50 million stats,
// against cmd/posse's 8.9 MB. cmd/go loads it to hash it and re-stats its
// entries, so a CACHED internal/posse pays it in full and the fast path was
// the expensive one. Subtree RSS sampled every 2s and attributed per pid, one
// `scripts/test-times.sh go test -timeout 25m ./...` against the same command
// with `-count=1`:
//
//	                wall    peak subtree   the driver   box MemAvailable low
//	no -count=1    1031s        8,926 MB     8,900 MB             1,601 MB
//	no -count=1     786s       11,373 MB     8,923 MB               208 MB
//	-count=1        281s        2,095 MB         58 MB            16,519 MB
//
// /proc/<pid>/status on the driver at the peak: RssAnon 8,726,572 of VmRSS
// 8,742,200 kB, VmSwap 0 — anonymous heap, not page cache, not reclaimable.
// The 281s run tested MORE than the 786s one (that run had internal/posse
// cached; this one ran all five packages, internal/posse at 280.2s, under
// test-times' 300s line for the first time).
//
// WHY A PIN AND NOT A COMMENT. `-count=1` reads like a cache preference and
// deletes like one. Nothing else in the tree would notice its removal: the
// suite would still be green, still queue, still report its package times, and
// the box would go back to being reaped with no line anywhere saying why. The
// six lines this landed on were also the ONLY suite-shaped lines in the
// Makefile without it — `make treepins`, the five coldexec arms, the three
// tmpdir-check arms and the arm-tags door all carried it already — so the rule
// below is the tree's own practice written down, not a new convention.
//
// THREE ARMS, one per way the guard is lost:
//
//  1. a queued line loses the flag, or a new arm arrives without it. Arm 1
//     derives the set from the SAME rule the queue uses (suite_lock_wanted in
//     scripts/suite-lock.sh), so an arm added tomorrow is judged the day it is
//     written and no hand-kept list can go stale.
//  2. the wrapper stops saying what the box has left. The MEM line is the only
//     thing on this box that reports a full box at the moment a reader is
//     present; `make verify-test-times` runs the self-test that proves it, and
//     a plain `go test ./...` never does. Arm 2 runs it from inside the suite.
//  3. a suite line that is not in the Makefile at all. Arm 3 is
//     ranger-base-y587i's, and it is the half arm 1 cannot see.
//
// suitedisk_qa_test.go's arm 1 already holds that `make test` routes through
// the wrapper at all, so neither arm here repeats it.
//
// ─── WHAT ARM 1 CANNOT SEE (ranger-base-y587i) ───────────────────────────────
//
// The Makefile's six lines were never the population. The class is an ARGV, so
// it is reached by `scripts/test-times.sh go test ./...` typed by hand, by
// `make test-reuse`'s `scripts/gotest.sh ./...`, and by any target written
// after this one — and arm 1, which reads the Makefile, goes green over every
// one of them. So the queue supplies the flag itself: suite_lock_argv in
// scripts/suite-lock.sh adds `-count=1` to an argv the queue would take a slot
// for and that spelled no -count, and both wrappers apply it to their own argv
// before anything reads it. One predicate, two consequences, as scQueued below
// is one reading of that same predicate.
//
// WHICH IS DEFENCE IN DEPTH AND NOT A REPLACEMENT FOR ARM 1. The recipe is
// what a reader reads, and `-count=1` spelled there is a claim somebody can
// check against this file's table without running anything; a flag that only
// ever appears at runtime is one nobody can audit. Both, therefore.
//
// AND NEITHER REACHES THE TWO CASES THE BEAD WAS FILED ON, which this file
// says plainly rather than leaving to be rediscovered. A bare `go test ./...`
// reaches no wrapper at all — AGENTS.md's suite bullet is the only thing that
// reaches that reader, and it names the flag now. A worktree cut before vqcsv
// landed runs its OWN copy of the Makefile and of these scripts, so nothing in
// this tree reaches it either; what reached the seat that filed this was
// somebody telling it.

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// scQueued reports whether the box-wide suite queue would take a slot for this
// argv — scripts/suite-lock.sh's suite_lock_wanted(), in Go.
//
// Kept as a derivation of THAT rule and not as a list of targets, because the
// two consequences of being a full suite — a slot and this flag — have to
// answer to one predicate or they drift apart. A `-run` filter returns early
// there and returns early here; `-tags posse_arm*` and internal/posse are a
// full suite by measurement (ranger-base-qp1hm), and so is internal/treepins
// (ranger-base-7zng1).
func scQueued(args []string) bool {
	for _, a := range args {
		switch {
		case a == "-run", a == "--run", a == "-test.run",
			strings.HasPrefix(a, "-run="), strings.HasPrefix(a, "--run="),
			strings.HasPrefix(a, "-test.run="):
			return false
		}
	}
	for _, a := range args {
		switch {
		case a == "all", a == "...", strings.HasSuffix(a, "/..."):
			return true
		case strings.HasPrefix(a, "posse_arm"),
			strings.HasPrefix(a, "-tags=posse_arm"),
			strings.HasPrefix(a, "--tags=posse_arm"):
			return true
		case strings.HasSuffix(a, "internal/treepins"),
			strings.HasSuffix(a, "internal/treepins/"):
			return true
		}
	}
	return false
}

// scHasCountOne reports whether the argv pins the run to one execution, in
// either spelling go accepts. `-count 1` puts the value in its own word and
// `-count=1` in the same one — the trap scripts/suite-lock.sh documents for
// `-run` and scripts/gotest.sh for every flag.
func scHasCountOne(args []string) bool {
	for i, a := range args {
		switch {
		case a == "-count=1", a == "--count=1", a == "-test.count=1":
			return true
		case a == "-count", a == "--count", a == "-test.count":
			if i+1 < len(args) && args[i+1] == "1" {
				return true
			}
		}
	}
	return false
}

// Arm 1: every queued `go test` in the Makefile pins its count.
func TestQAEveryQueuedSuiteLineCountsOnce(t *testing.T) {
	t.Parallel()
	makefile, err := os.ReadFile("Makefile")
	if err != nil {
		t.Fatal(err)
	}

	hits := scanEntryPoints(string(makefile))
	if len(hits) == 0 {
		t.Fatal("no `go test` invocation found in the Makefile — the reader is what is broken, not the tree")
	}

	queued, bare := 0, 0
	for _, h := range hits {
		if !scQueued(h.Args) {
			continue
		}
		queued++
		if scHasCountOne(h.Args) {
			continue
		}
		bare++
		t.Errorf("Makefile:%d is a QUEUED suite line without -count=1:\n\t%s\n"+
			"A queued line is a full suite, and a full suite without this flag hands cmd/go a\n"+
			"testlog to store and re-read: MEASURED 2026-12-28/29, internal/posse's is 2.95 GB\n"+
			"and the `go test` DRIVER held 8,900 MB of anonymous heap for the whole run against\n"+
			"58 MB with the flag, at 1031s against 281s. Two such suites left this 27.2 GiB box\n"+
			"with 208 MB available and the runtime reaped a background process three times in\n"+
			"one day — a condition nothing else on this box reports (ranger-base-vqcsv).",
			h.Line, h.Code)
	}

	if queued == 0 {
		t.Error("no QUEUED suite line found in the Makefile — either the suite stopped running " +
			"a full package tree or scQueued no longer agrees with suite_lock_wanted in " +
			"scripts/suite-lock.sh; both are the pin failing, not passing")
	}
	// The witness. A reader that silently matched nothing passes every
	// assertion above, which is the shape this file exists to refuse.
	t.Logf("%d queued suite line(s) in the Makefile, %d of them without -count=1", queued, bare)
}

// Arm 2: the wrapper still says what the box has left. Runs the script's own
// --self-test, which drives the real guard over a real reading, over an absent
// one and over one in units it will not read, and requires the arms by name so
// that deleting the guard and its arms together still reds this.
func TestQATheWrapperStillSaysWhatTheBoxHasLeft(t *testing.T) {
	t.Parallel()
	if _, err := os.Stat(suiteWrapper); err != nil {
		t.Fatalf("%s is gone: %v", suiteWrapper, err)
	}

	out, err := exec.Command("bash", suiteWrapper, "--self-test").CombinedOutput()
	if err != nil {
		t.Fatalf("%s --self-test failed: %v\n%s", suiteWrapper, err, out)
	}
	got := string(out)

	// The arm LABELS, not the guard's own strings, for suitedisk's reason: a
	// self-test that stopped exercising these would go green by deletion.
	for _, want := range []string{
		"mem: the preflight line names available MB, the total, and whose box it is",
		// The three paths no single box can show. A box with /proc/meminfo
		// cannot demonstrate the darwin sentence and a box without one cannot
		// demonstrate the reading, so both are driven through MEM_MEMINFO —
		// and a zero printed where a sentence belongs would clear every floor
		// under it, which is the one outcome the guard may not have.
		"mem: a missing reading is a sentence, not a zero",
		"mem: a reading in units this file cannot read is a sentence, not a wrong number",
		"mem: the two numbers are the reading, converted and not invented",
		// Both directions of the floor, for arm J's reason: a floor nobody
		// consults and a floor that always fires look identical from one run.
		"mem floor: silent above the floor",
		"mem floor: warns below the floor, and quotes the floor it used",
		"mem floor: a fixture under the floor warns, on any platform",
		"mem floor: says it is running anyway",
		// What the warning has to SAY, which is the half that earns it. The
		// symptom is the point: a reaped process leaves no red and names no
		// test, so a warning that does not describe it sends its reader
		// looking for a broken change.
		"mem floor: names the symptom that reports itself as nothing",
		"mem floor: sends the reader to the holders as well as to ps",
		"mem floor: names the stopping as the operator call, not the script's",
	} {
		if !strings.Contains(got, "ok    "+want) {
			t.Errorf("%s --self-test no longer proves %q — the arm is gone, failing, or renamed\n%s", suiteWrapper, want, got)
		}
	}
}

// Arm 3: the wrapper supplies the flag its caller omitted (ranger-base-y587i).
// This is the half arm 1 cannot see — a suite line that is not in the Makefile
// — and it is held by execution rather than by reading, because the library
// can be perfect while the wrapper that was supposed to call it is not: the
// rewrite is two lines at the top of a 2,000-line script and deleting them
// leaves every other arm in this file, and every arm of the queue's own
// self-test, green.
//
// THREE LABELS, because "adds the flag" on its own is satisfied by a wrapper
// that bolts `-count=1` onto everything it is handed. The second row is a
// `-run` filter, which is the argv the queue deliberately leaves alone — every
// door in `make tree-check` is one of those, and a flag added there would put
// the rule on runs it was never measured for. The third is a caller who
// spelled the flag: a second `-count` appended behind theirs is the one go
// reads, so a duplicating wrapper silently overrides what was asked for.
//
// scripts/suite-lock.sh's own --self-test holds the rule itself (its five
// `argv:` arms, required by name in suitelock_qa_test.go) and
// gotestreuse_qa_test.go holds the other wrapper's call site. This arm holds
// THIS wrapper's, which is the one every `make test` line goes through.
func TestQATheWrapperSuppliesTheCountItsCallerOmitted(t *testing.T) {
	t.Parallel()
	if _, err := os.Stat(suiteWrapper); err != nil {
		t.Fatalf("%s is gone: %v", suiteWrapper, err)
	}

	out, err := exec.Command("bash", suiteWrapper, "--self-test").CombinedOutput()
	if err != nil {
		t.Fatalf("%s --self-test failed: %v\n%s", suiteWrapper, err, out)
	}
	got := string(out)

	for _, want := range []string{
		"the suite runs with the argv it was given plus -count=1, and nothing else",
		"a filtered run is passed through unchanged",
		"a -count the caller spelled is not duplicated",
	} {
		if !strings.Contains(got, "ok    "+want) {
			t.Errorf("%s --self-test no longer proves %q — the arm is gone, failing, or renamed\n%s", suiteWrapper, want, got)
		}
	}
}
