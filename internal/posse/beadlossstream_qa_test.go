//go:build !posse_arm2 && !posse_arm3

package posse

// The bead-loss census walks `git log -p` over `.beads/issues.jsonl`, and
// that output's size is the HISTORY's, not the store's. On this instance in
// December 2026 it was 767 MB over a 41 MB store and 2,285 commits, and
// `removedBeads` read all of it into one []byte: 2.39 GB of peak RSS, once
// per configured repo per dispatch pass, on a 27 GB box shared with up to
// six seats (ranger-base-3ywg2).
//
// Nothing caught it, and the reason is worth saying: every other pin on this
// mechanism asks what the census FINDS, and a slurp finds exactly what a
// stream finds. The cost is invisible to a correctness test and it grows
// with the repo's history, so it was never going to announce itself either
// — it tipped a box into memory pressure instead, and was first read off
// /proc by hand.
//
// So this pin asks the other question, and asks it the only way that cannot
// go quiet: it builds a history whose `log -p` output is far larger than
// its store, runs the census in a CHILD PROCESS so the reading is that
// walk's and nobody else's, and asserts the child's peak heap stays near
// the one line the walk is allowed to hold. The counterfactual — the slurp
// this replaced, kept here verbatim — runs in the same test over the same
// fixture and must come in OVER the budget. A pin on a memory bound with no
// counterfactual proves only that today's fixture is small.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
)

// blsBudget is what one census walk may take from the OS for its heap. The
// walk holds one line at a time, so the floor is beadsLineCap (8 MB) plus
// the Go runtime's own heap for a child that does nothing else; 64 MB is
// that with room, and it is far below any fixture this test will build.
//
// It is NOT a tuned number and must never become one: if a change makes the
// census need more than this, the census is holding something it should be
// streaming, and raising the budget is the wrong repair.
const blsBudget = 64 << 20

// blsEnvFixture names the fixture the child walks; blsEnvMode picks which
// walk it runs. Both unset is an ordinary test run of this file.
const (
	blsEnvFixture = "RHQ_QA_BEADLOSS_STREAM_FIXTURE"
	blsEnvMode    = "RHQ_QA_BEADLOSS_STREAM_MODE"
)

// TestQABeadLossCensusDoesNotReadTheHistoryIntoMemory is ranger-base-3ywg2's
// pin: the walk's cost is bounded by its longest LINE, not by the size of
// the history it walks.
func TestQABeadLossCensusDoesNotReadTheHistoryIntoMemory(t *testing.T) {
	t.Parallel()
	fixture, dropped := blsFixture(t)

	// How big the thing being walked actually is, counted without holding
	// any of it — so the test's own reading cannot be the reason the
	// numbers look safe, and so a failure can say what the budget was
	// measured against.
	// Twice the budget is the floor at which a slurp CANNOT fit under it:
	// reading N bytes into one []byte takes at least N from the heap, and
	// bytes.Buffer's doubling makes it closer to 2N. The counterfactual arm
	// below checks that empirically; this only refuses a fixture so small
	// that the arm could not fail.
	diffBytes := blsDiffSize(t, fixture)
	if diffBytes < 2*blsBudget {
		t.Fatalf("the fixture proves nothing: its `log -p` output is %s, "+
			"which a walk could slurp whole and still come in under the %s budget",
			blsBytes(diffBytes), blsBytes(blsBudget))
	}

	stream := blsWalk(t, fixture, "stream")
	slurp := blsWalk(t, fixture, "slurp")

	// Both walks must FIND the removal. A walk that reads nothing is cheap,
	// and without this the pin passes for a census that has been disarmed.
	for _, w := range []blsReading{stream, slurp} {
		if w.Removed == 0 {
			t.Fatalf("%s walk censused 0 removals over a fixture that drops %s — "+
				"this pin is measuring a walk that is not working\n%s", w.Mode, dropped, w.Log)
		}
	}
	if stream.Removed != slurp.Removed {
		t.Errorf("the two walks disagree about the history: streamed %d removals, slurped %d — "+
			"the counterfactual is not the same reading, so the comparison below means nothing",
			stream.Removed, slurp.Removed)
	}

	if stream.HeapSys > blsBudget {
		t.Errorf("the census walk took %s of heap from the OS over a %s history — "+
			"over the %s budget, so it is holding the history rather than streaming it "+
			"(gitBeadLines is the streaming read; `.Output()` is not)\n%s",
			blsBytes(stream.HeapSys), blsBytes(diffBytes), blsBytes(blsBudget), stream.Log)
	}

	// The counterfactual, in the same test and over the same fixture: the
	// read this replaced must still be over budget here, or this fixture is
	// too small to tell the two apart and the assertion above is decorative.
	if slurp.HeapSys <= blsBudget {
		t.Errorf("the slurping counterfactual came in UNDER the %s budget (%s of heap over a %s history) — "+
			"this fixture can no longer tell a streaming walk from a slurping one, so grow it "+
			"(blsCommits/blsBeads) rather than trusting the pass above\n%s",
			blsBytes(blsBudget), blsBytes(slurp.HeapSys), blsBytes(diffBytes), slurp.Log)
	}

	t.Logf("over a %s `log -p` history (%s store, %d commits): streamed %s of heap, slurped %s — budget %s",
		blsBytes(diffBytes), blsBytes(blsStoreSize(t, fixture)), blsCommits,
		blsBytes(stream.HeapSys), blsBytes(slurp.HeapSys), blsBytes(blsBudget))
}

// TestQABeadLossStreamChild is the child half: one walk, then its own heap
// reading on stdout. It is a helper and not a test — it does nothing when
// the environment does not name a fixture, so an ordinary `go test` run and
// every `-run` door pass over it.
func TestQABeadLossStreamChild(t *testing.T) {
	fixture := os.Getenv(blsEnvFixture)
	if fixture == "" {
		t.Skip("child half: no fixture named")
	}
	// The reading must be of the WALK, so take it after the runtime and
	// this binary's own init have settled.
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	var removed int
	switch os.Getenv(blsEnvMode) {
	case "stream":
		got, err := removedBeads(fixture)
		if err != nil {
			fmt.Printf("%s err %v\n", blsChildPrefix, err)
			return
		}
		removed = len(got)
	case "slurp":
		got, err := blsRemovedBeadsSlurped(fixture)
		if err != nil {
			fmt.Printf("%s err %v\n", blsChildPrefix, err)
			return
		}
		removed = len(got)
	default:
		t.Fatalf("child half: unknown mode %q", os.Getenv(blsEnvMode))
	}

	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	// HeapSys is heap taken FROM THE OS and is the high-water mark this
	// test is about: a walk that held 767 MB had to ask the OS for it, and
	// Go does not hand it back inside one short-lived child. TotalAlloc is
	// the wrong reading here and is recorded so nobody reaches for it: the
	// streaming walk json.Unmarshals every removed line in the history, so
	// it CHURNS on the order of the output either way — what distinguishes
	// the two reads is retention, which is what HeapSys measures and
	// TotalAlloc deliberately does not.
	fmt.Printf("%s removed=%d heapsys=%d totalalloc=%d peakrss=%d\n",
		blsChildPrefix, removed, after.HeapSys, after.TotalAlloc-before.TotalAlloc, blsPeakRSS())
}

const blsChildPrefix = "BEADLOSS-STREAM"

type blsReading struct {
	Mode    string
	Removed int
	HeapSys uint64
	PeakRSS uint64
	Log     string
}

// blsWalk runs one walk in its own process and returns what it reported.
func blsWalk(t *testing.T, fixture, mode string) blsReading {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestQABeadLossStreamChild$", "-test.v")
	// The child must run as a plain test binary: TestMain turns it into a
	// fake substrate whenever RHQ_FAKE_HERDR is set, which would put another
	// program's allocations in the reading.
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "RHQ_FAKE_HERDR=") {
			env = append(env, kv)
		}
	}
	cmd.Env = append(env, blsEnvFixture+"="+fixture, blsEnvMode+"="+mode)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s child: %v\n%s", mode, err, out)
	}
	line := ""
	for _, ln := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(strings.TrimSpace(ln), blsChildPrefix) {
			line = strings.TrimSpace(ln)
		}
	}
	if line == "" {
		t.Fatalf("%s child printed no reading:\n%s", mode, out)
	}
	r := blsReading{Mode: mode, Log: line}
	for _, f := range strings.Fields(line)[1:] {
		k, v, ok := strings.Cut(f, "=")
		if !ok {
			t.Fatalf("%s child printed %q, which is not a reading:\n%s", mode, line, out)
		}
		n, perr := strconv.ParseUint(v, 10, 64)
		if perr != nil {
			t.Fatalf("%s child: %s=%q is not a number (%v)", mode, k, v, perr)
		}
		switch k {
		case "removed":
			r.Removed = int(n)
		case "heapsys":
			r.HeapSys = n
		case "peakrss":
			r.PeakRSS = n
		}
	}
	return r
}

// blsRemovedBeadsSlurped is removedBeads as it stood before
// ranger-base-3ywg2 — the whole `log -p` read into one []byte. It is the
// counterfactual and nothing else calls it: keeping it here is what lets the
// pin prove its fixture is big enough to tell the two reads apart.
func blsRemovedBeadsSlurped(dir string) (map[string]LostBead, error) {
	out, err := gitBead(beadsHome(dir), "log", "--format=%x00%H %at", "-p",
		"--diff-merges=first-parent", "--no-renames", "--", beadsJSONL)
	if err != nil {
		return nil, nil
	}
	removed := map[string]LostBead{}
	sha, when := "", time.Time{}
	sc := bufio.NewScanner(bytes.NewReader(out))
	sc.Buffer(make([]byte, 0, 64*1024), beadsLineCap)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, "\x00") {
			sha, when = parseCommitStamp(line[1:])
			continue
		}
		if !strings.HasPrefix(line, "-{") {
			continue
		}
		var is BdIssue
		if json.Unmarshal([]byte(line[1:]), &is) != nil || is.ID == "" {
			continue
		}
		if _, seen := removed[is.ID]; seen {
			continue
		}
		removed[is.ID] = LostBead{
			ID: is.ID, Title: is.Title, Status: is.Status, Assignee: is.Assignee,
			Commit: sha, When: when, Record: line[1:],
		}
	}
	if err := sc.Err(); err != nil {
		return nil, fmt.Errorf("scanning %s history: %w", beadsJSONL, err)
	}
	return removed, nil
}

// The fixture's shape. Every commit rewrites every line, which is what the
// real store's history does — bd's export restamps `updated_at` on whatever
// the sync touched — and it is why the output is so much larger than the
// file: a commit's diff is the whole projection twice over, once minus and
// once plus.
const (
	blsBeads   = 900
	blsCommits = 300
	// blsPad makes a bead line the length a real one is: a description is
	// on the line, so the store's lines are hundreds of bytes, not tens.
	blsPad = 300
)

// blsFixture builds a .beads repo with a history of the shape above and
// returns it with the id its last commits drop.
func blsFixture(t *testing.T) (dir, dropped string) {
	t.Helper()
	dir = gitTempDir(t)
	mustGit(t, dir, "init", "-q", "-b", "main", ".")
	mustGit(t, dir, "config", "user.email", "t@example.com")
	mustGit(t, dir, "config", "user.name", "t")
	path := filepath.Join(dir, beadsDirName, beadsJSONL)
	pad := strings.Repeat("x", blsPad)
	live := blsBeads
	for c := 0; c < blsCommits; c++ {
		// Drop one bead every few commits, so the census has real removals
		// to find and they are spread through the history rather than all
		// in one diff.
		if c > 0 && c%20 == 0 {
			live--
		}
		var b strings.Builder
		for i := 0; i < live; i++ {
			fmt.Fprintf(&b, `{"id":"bls-%04d","title":"bead %04d","description":"%s",`+
				`"status":"open","assignee":"t","updated_at":"2026-12-%02dT%02d:00:00Z"}`+"\n",
				i, i, pad, 1+c%28, c%24)
		}
		write(t, path, b.String())
		mustGit(t, dir, "add", filepath.Join(beadsDirName, beadsJSONL))
		mustGit(t, dir, "commit", "-q", "-m", fmt.Sprintf("sync %d", c),
			"--", filepath.Join(beadsDirName, beadsJSONL))
	}
	return dir, fmt.Sprintf("bls-%04d", live)
}

// blsDiffSize counts the `log -p` output the census walks, holding none of
// it — the test may not be the reason the reading looks safe.
func blsDiffSize(t *testing.T, dir string) uint64 {
	t.Helper()
	cmd := exec.Command("git", "-C", beadsHome(dir), "log", "--format=%x00%H %at", "-p",
		"--diff-merges=first-parent", "--no-renames", "--", beadsJSONL)
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	n, err := io.Copy(io.Discard, pipe)
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err != nil {
		t.Fatalf("git log -p over the fixture: %v", err)
	}
	return uint64(n)
}

func blsStoreSize(t *testing.T, dir string) uint64 {
	t.Helper()
	fi, err := os.Stat(filepath.Join(beadsHome(dir), beadsJSONL))
	if err != nil {
		t.Fatal(err)
	}
	return uint64(fi.Size())
}

// blsPeakRSS is the process's peak resident size where the OS will say, and
// 0 where it will not. A diagnostic for the failure message only: the
// assertion is on HeapSys, which every platform reports the same way.
func blsPeakRSS() uint64 {
	b, err := os.ReadFile("/proc/self/status")
	if err != nil {
		return 0
	}
	for _, ln := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(ln, "VmHWM:") {
			continue
		}
		f := strings.Fields(ln)
		if len(f) < 2 {
			return 0
		}
		kb, err := strconv.ParseUint(f[1], 10, 64)
		if err != nil {
			return 0
		}
		return kb * 1024
	}
	return 0
}

func blsBytes(n uint64) string {
	switch {
	case n >= 1<<30:
		return fmt.Sprintf("%.2f GB", float64(n)/(1<<30))
	case n >= 1<<20:
		return fmt.Sprintf("%.0f MB", float64(n)/(1<<20))
	default:
		return fmt.Sprintf("%d B", n)
	}
}
