//go:build !posse_arm2 && !posse_arm3

package posse

// `posse scorecard`'s reopen census walks the git history of
// `.beads/issues.jsonl`, and it used to walk it one whole REVISION at a
// time: `git log --format=%H --reverse` for every sha, then `git show
// <sha>:./issues.jsonl` through `.Output()` for each, then strings.Split
// over the result. On this instance that is 2,285 revisions of a 41 MB
// census — ~190 GB read and allocated per command, with the blob, a whole
// string copy of it and a ~100k-element slice live at every step
// (ranger-base-pk9pd).
//
// It is ranger-base-3ywg2's defect — the bead-loss census slurping a
// 767 MB `log -p` into one []byte — in the one place that bead's own pin
// could not reach, because this walk is not on the dispatch path and the
// per-pass pin is about a pass. So the pin is the same shape as
// TestQABeadLossCensusDoesNotReadTheHistoryIntoMemory, deliberately:
// child process, a heap budget, and the read this replaced kept here
// verbatim as a counterfactual over the same fixture.
//
// WHAT IS DIFFERENT IS THE DISCRIMINATOR, and it is the whole reason this
// needs its own fixture rather than blsFixture. The bead-loss slurp held
// the HISTORY, so a fixture proves itself by having a large `log -p`
// output over a tiny store. This slurp held one REVISION at a time — the
// blob went out of scope each iteration — so what it cost was never the
// history's size but the STORE's, 2,285 times over. A fixture of 300 tiny
// commits would show no difference at all; a fixture whose store is larger
// than the budget shows it in one revision.
//
// The third assertion is the one neither pin above has: both walks must
// report the SAME count over a history with real reopens in it. The fix
// swapped a walk that rebuilt every revision's content for one that reads
// each revision's delta, and the equivalence argument for that is in
// ReopensFromGit's own comment. This is that argument held to a running
// git, over a history where a bead is closed and then reopened, and
// another is closed, DROPPED and re-filed — so a delta walk that drifted
// from the content walk cannot pass the memory half and call it done.
//
// MEASURED 2026-12-28 on the crew box, over this fixture (70 MB store,
// 26,000 beads, 5 revisions): 11 MB of heap streamed against 443 MB read a
// revision at a time, for the same 300 reopens; the pin's own wall is 5.0s
// warm. Both arms were also run against this instance's own census, 41.2 MB
// over 4,835 lines and 2,286 revisions — 80.6s and 11.4 MB of heap against
// 570.1s and 290.8 MB, for the same 7 reopens either way, which is this
// fixture's equivalence claim checked on a real history with real merges in
// it. docs/notes.d/ranger-base-pk9pd.md has every reading.
//
// MUTATION-CHECKED. Removing the delete arm from ReopensFromGit's flush —
// the `-` with no matching `+`, which is a bead's line LEAVING the census —
// reds the equivalence assertion at 400 reopens against 300, with the
// memory half still green; the per-revision counterfactual below is the
// mutation for the memory half and runs on every pass.

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// rcsBudget is what one reopen census may take from the OS for its heap. It
// is the same figure as blsBudget and for the same derivation, because it
// is the same reader: the walk holds one line at a time, so the floor is
// beadsLineCap (8 MB) plus its running id→status map — which is bounded by
// the number of BEADS and not by the history — plus the Go runtime's own
// heap for a child that does nothing else.
//
// It is NOT a tuned number and must never become one: if a change makes
// this census need more than this, the census is holding a revision it
// should be streaming, and raising the budget is the wrong repair.
const rcsBudget = 64 << 20

// rcsEnvFixture names the fixture the child walks; rcsEnvMode picks which
// walk it runs. Both unset is an ordinary test run of this file.
const (
	rcsEnvFixture = "RHQ_QA_SCORECARD_REOPENS_FIXTURE"
	rcsEnvMode    = "RHQ_QA_SCORECARD_REOPENS_MODE"
)

// The fixture's shape. The store has to be bigger than the budget, because
// a walk that reads one revision whole holds at least that revision — see
// the guard in the test — and a census line carries its whole description,
// so the bytes come from long lines rather than from a line count.
//
// It is deliberately HARDER on the streaming walk than the real census is:
// 26,000 beads at ~2.7 KB a line against this instance's 4,835 at ~8.5 KB,
// so the running id→status map the walk does hold is five times the real
// one for the same store size. A fixture tuned the other way would flatter
// the thing under test.
const (
	rcsBeads = 26000
	rcsPad   = 2700
	// Commit 2 closes a run of rcsClosed + rcsDropped beads; commit 3
	// reopens the first rcsReopened of them and puts the rcsHeld after
	// those back in progress. Both are reopens — closed→not-closed — and
	// the rest of the run stays closed, so the count is a count and not
	// "every bead the history touched".
	rcsClosed   = 500
	rcsReopened = 200
	rcsHeld     = 100
	// And the rcsDropped beads after that run are the delta walk's OTHER
	// arm, the one a history of status changes alone would never reach:
	// closed in commit 2, their lines DROPPED from the census in commit 4,
	// and re-filed open in commit 5. The content walk scored no reopen for
	// them — an id absent from a revision dropped out of its map — so a
	// delta walk that did not delete on a `-` with no matching `+` would
	// still be holding "closed" when the line came back open, and would
	// score rcsDropped reopens the walk it replaced never scored. They are
	// deliberately a different run from the reopened ones, so the expected
	// count stays rcsReopened + rcsHeld either way and the drift shows up
	// as the two walks disagreeing.
	rcsDropped = 100
)

// TestQAReopenCensusDoesNotReadARevisionIntoMemory is ranger-base-pk9pd's
// pin: the reopen census's cost is bounded by its longest LINE, not by the
// size of the revision it is reading.
func TestQAReopenCensusDoesNotReadARevisionIntoMemory(t *testing.T) {
	t.Parallel()
	fixture := rcsFixture(t)
	wantReopens := rcsReopened + rcsHeld

	// A revision read whole costs at least its own bytes, and `string(blob)`
	// copies it while the blob is still live, so a store at or over the
	// budget is one a per-revision walk cannot fit under. Stated as a guard
	// so that shrinking the fixture cannot quietly turn the counterfactual
	// below into decoration.
	store := blsStoreSize(t, fixture)
	if store < rcsBudget {
		t.Fatalf("the fixture proves nothing: its store is %s, "+
			"which a walk could read whole, one revision at a time, and still "+
			"come in under the %s budget (grow rcsBeads/rcsPad)",
			blsBytes(store), blsBytes(rcsBudget))
	}

	stream := rcsWalk(t, fixture, "stream")
	slurp := rcsWalk(t, fixture, "slurp")

	// Both walks must FIND the reopens, and find the SAME ones. A census
	// that reads nothing is cheap, and without this the pin passes for a
	// scorecard whose reopen column has gone back to "?" forever.
	for _, w := range []rcsReading{stream, slurp} {
		if !w.Known {
			t.Fatalf("%s walk called this 5-commit history unknown (nil) — this pin "+
				"is measuring a census that is not working\n%s", w.Mode, w.Log)
		}
		if w.Reopens != wantReopens || w.IDs != wantReopens {
			t.Errorf("%s walk censused %d reopens over %d ids, want %d of each — the "+
				"fixture closes %d beads, reopens %d of them and holds %d, and drops "+
				"and re-files %d more, which is NOT a reopen (%d would be this walk "+
				"keeping a dropped bead's last status; see ReopensFromGit)\n%s",
				w.Mode, w.Reopens, w.IDs, wantReopens,
				rcsClosed+rcsDropped, rcsReopened, rcsHeld, rcsDropped,
				wantReopens+rcsDropped, w.Log)
		}
	}

	if stream.HeapSys > rcsBudget {
		t.Errorf("the reopen census took %s of heap from the OS over a %s store — "+
			"over the %s budget, so it is reading revisions whole rather than "+
			"streaming their diffs (gitBeadLines is the streaming read; "+
			"`git show <sha>:./issues.jsonl` through `.Output()` is not)\n%s",
			blsBytes(stream.HeapSys), blsBytes(store), blsBytes(rcsBudget), stream.Log)
	}

	// The counterfactual, in the same test and over the same fixture: the
	// read this replaced must still be over budget here, or this fixture is
	// too small to tell the two apart and the assertion above is decorative.
	if slurp.HeapSys <= rcsBudget {
		t.Errorf("the per-revision counterfactual came in UNDER the %s budget "+
			"(%s of heap over a %s store) — this fixture can no longer tell a "+
			"streaming census from one that reads each revision whole, so grow it "+
			"(rcsBeads/rcsPad) rather than trusting the pass above\n%s",
			blsBytes(rcsBudget), blsBytes(slurp.HeapSys), blsBytes(store), slurp.Log)
	}

	t.Logf("over a %s store in %d beads and 5 revisions: streamed %s of heap, "+
		"read-whole %s — budget %s, %d reopens either way",
		blsBytes(store), rcsBeads, blsBytes(stream.HeapSys), blsBytes(slurp.HeapSys),
		blsBytes(rcsBudget), wantReopens)
}

// TestQAScorecardReopenStreamChild is the child half: one census, then its
// own heap reading on stdout. It is a helper and not a test — it does
// nothing when the environment does not name a fixture, so an ordinary
// `go test` run and every `-run` door pass over it.
func TestQAScorecardReopenStreamChild(t *testing.T) {
	fixture := os.Getenv(rcsEnvFixture)
	if fixture == "" {
		t.Skip("child half: no fixture named")
	}
	// The reading must be of the WALK, so take it after the runtime and
	// this binary's own init have settled.
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	var got map[string]int
	switch os.Getenv(rcsEnvMode) {
	case "stream":
		got = ReopensFromGit(fixture)
	case "slurp":
		got = rcsReopensFromGitPerRevision(fixture)
	default:
		t.Fatalf("child half: unknown mode %q", os.Getenv(rcsEnvMode))
	}

	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	// nil is the census's own "unknown" and is not an empty map — the
	// parent has to be able to tell a census that found nothing from one
	// that declined to answer, because only the first is a measurement.
	known := 0
	if got != nil {
		known = 1
	}
	reopens := 0
	for _, n := range got {
		reopens += n
	}
	// HeapSys is heap taken FROM THE OS and is the high-water mark this
	// test is about: a walk that held a 73 MB revision had to ask the OS
	// for it, and Go does not hand it back inside one short-lived child.
	// TotalAlloc is the wrong reading here and is recorded so nobody
	// reaches for it: both walks json.Unmarshal every census line they
	// meet, so both CHURN on the order of what they read — what separates
	// them is retention, which is what HeapSys measures and TotalAlloc
	// deliberately does not.
	fmt.Printf("%s known=%d reopens=%d ids=%d heapsys=%d totalalloc=%d peakrss=%d\n",
		rcsChildPrefix, known, reopens, len(got), after.HeapSys,
		after.TotalAlloc-before.TotalAlloc, blsPeakRSS())
}

const rcsChildPrefix = "SCORECARD-REOPENS"

type rcsReading struct {
	Mode    string
	Known   bool
	Reopens int
	IDs     int
	HeapSys uint64
	PeakRSS uint64
	Log     string
}

// rcsWalk runs one census in its own process and returns what it reported.
func rcsWalk(t *testing.T, fixture, mode string) rcsReading {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestQAScorecardReopenStreamChild$", "-test.v")
	// The child must run as a plain test binary: TestMain turns it into a
	// fake substrate whenever RHQ_FAKE_HERDR is set, which would put another
	// program's allocations in the reading.
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "RHQ_FAKE_HERDR=") {
			env = append(env, kv)
		}
	}
	cmd.Env = append(env, rcsEnvFixture+"="+fixture, rcsEnvMode+"="+mode)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s child: %v\n%s", mode, err, out)
	}
	line := ""
	for _, ln := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(strings.TrimSpace(ln), rcsChildPrefix) {
			line = strings.TrimSpace(ln)
		}
	}
	if line == "" {
		t.Fatalf("%s child printed no reading:\n%s", mode, out)
	}
	r := rcsReading{Mode: mode, Log: line}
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
		case "known":
			r.Known = n == 1
		case "reopens":
			r.Reopens = int(n)
		case "ids":
			r.IDs = int(n)
		case "heapsys":
			r.HeapSys = n
		case "peakrss":
			r.PeakRSS = n
		}
	}
	return r
}

// rcsReopensFromGitPerRevision is ReopensFromGit as it stood before
// ranger-base-pk9pd — one `git show <sha>:./issues.jsonl` per revision, each
// read whole through `.Output()` and split whole again. It is the
// counterfactual and nothing else calls it: keeping it here is what lets
// the pin prove its fixture is big enough to tell the two reads apart, and
// what lets the equivalence assertion compare the new walk against the
// reading it replaced rather than against a number typed into this file.
func rcsReopensFromGitPerRevision(dir string) map[string]int {
	home := beadsHome(dir)
	revs, err := gitBead(home, "log", "--format=%H", "--reverse", "--", beadsJSONL)
	if err != nil {
		return nil
	}
	shas := strings.Fields(string(revs))
	if len(shas) < 2 {
		return nil
	}
	out := map[string]int{}
	prev := map[string]string{}
	for _, sha := range shas {
		blob, err := gitBead(home, "show", sha+":./"+beadsJSONL)
		if err != nil {
			continue
		}
		cur := map[string]string{}
		for _, ln := range strings.Split(string(blob), "\n") {
			var rec struct {
				ID     string `json:"id"`
				Status string `json:"status"`
			}
			if json.Unmarshal([]byte(ln), &rec) == nil && rec.ID != "" {
				cur[rec.ID] = rec.Status
			}
		}
		for id, st := range cur {
			if prev[id] == "closed" && st != "closed" {
				out[id]++
			}
		}
		prev = cur
	}
	return out
}

// rcsFixture builds a .beads repo whose store is larger than the budget and
// whose five revisions close a run of beads, reopen part of it, and then
// drop and re-file a second run — the two things a reopen census has to tell
// apart. Written a line at a time through a bufio.Writer, because a fixture
// that held the whole store in the PARENT's heap to build it would be its
// own version of the defect under test.
//
// A status func returning "" is a bead whose line is not in that revision
// at all, which is how the drop is spelled.
func rcsFixture(t *testing.T) string {
	t.Helper()
	dir := gitTempDir(t)
	mustGit(t, dir, "init", "-q", "-b", "main", ".")
	mustGit(t, dir, "config", "user.email", "t@example.com")
	mustGit(t, dir, "config", "user.name", "t")
	path := filepath.Join(dir, beadsDirName, beadsJSONL)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	pad := strings.Repeat("x", rcsPad)
	commit := func(msg string, status func(i int) string) {
		t.Helper()
		f, err := os.Create(path)
		if err != nil {
			t.Fatal(err)
		}
		w := bufio.NewWriterSize(f, 1<<20)
		for i := 0; i < rcsBeads; i++ {
			st := status(i)
			if st == "" {
				continue // this revision does not carry the bead at all
			}
			fmt.Fprintf(w, `{"id":"rcs-%05d","title":"bead %05d","description":"%s",`+
				`"status":"%s","assignee":"t","updated_at":"2026-12-28T00:00:00Z"}`+"\n",
				i, i, pad, st)
		}
		if err := w.Flush(); err != nil {
			t.Fatal(err)
		}
		if err := f.Close(); err != nil {
			t.Fatal(err)
		}
		rel := filepath.Join(beadsDirName, beadsJSONL)
		mustGit(t, dir, "add", rel)
		mustGit(t, dir, "commit", "-q", "-m", msg, "--", rel)
	}
	// reopened is the state commits 3, 4 and 5 all share: the first run
	// partly reopened, the rcsDropped run after it still closed.
	closedRun := rcsClosed + rcsDropped
	reopened := func(i int) string {
		switch {
		case i < rcsReopened:
			return "open"
		case i < rcsReopened+rcsHeld:
			return "in_progress"
		case i < closedRun:
			return "closed"
		}
		return "open"
	}
	dropped := func(i int) bool { return i >= rcsClosed && i < closedRun }

	commit("sync: all open", func(int) string { return "open" })
	commit("sync: a run closed", func(i int) string {
		if i < closedRun {
			return "closed"
		}
		return "open"
	})
	commit("sync: part of that run reopened", reopened)
	commit("sync: the tail of the closed run drops out of the census",
		func(i int) string {
			if dropped(i) {
				return ""
			}
			return reopened(i)
		})
	commit("sync: those beads re-filed open", func(i int) string {
		if dropped(i) {
			return "open"
		}
		return reopened(i)
	})
	return dir
}
