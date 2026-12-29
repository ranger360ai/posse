//go:build !posse_arm2 && !posse_arm3

package posse

// ADR 0105 D1, pinned: the reopen census walks the FIRST-PARENT CHAIN of the
// ref, and `closed-no-reopen` therefore counts reopens in the history the
// repository kept, read along its main line.
//
// What this protects is a persona's own metric line. `posse scorecard`
// renders closed-no-reopen as "N closed, M reopened → N-M" (scorecard.go,
// Score.Metric), so a reopen the census invents is a persona penalised for
// something nobody did, with every column on the page still plausible. Delete
// this file and a reverted argv does exactly that twice over: it scores
// reopens that happened only on branches a merge DISCARDED, and — the row
// that decided the ADR — a reopen of a bead that was never closed on the kept
// history at all.
//
// The argv is two flags and they are not interchangeable.
// `--diff-merges=first-parent` is why a merge's net change is in the walk at
// all (rangerhq-boco). `--first-parent` is why the walk is a LINE: one
// running id→status map is a model of one chain of trees, and fed two
// branches interleaved by commit date it stops being any tree the repo ever
// had — each side commit's diff lands on top of the other branch's state, and
// the merge's first-parent diff does not undo it. ADR 0105 has the argument;
// these are its three fixtures, and the reason the pin needs three is that no
// single one of them separates "the walk is right" from "the walk is
// narrower": discard and phantom red when the chain is widened, kept says
// the chain still carries what a merge kept, and the phantom row's empty
// answer means nothing unless the other two prove the census works at all.
//
// MEASURED 2026-12-28, git 2.56.0, on this box, over the three fixtures
// below — the same shapes the ADR's table was measured on:
//
//	fixture   revisions           count, wider set    count, --first-parent
//	          wider / first-parent
//	discard         4 / 2          {x-1:1, x-2:1}      {x-2:1}
//	phantom         5 / 3          {y:1}               {}
//	kept            4 / 3          {w:1}               {w:1}
//
// MUTATION-CHECKED, same box and day, four mutants run:
//
//	--first-parent dropped            discard and phantom RED at the counts
//	                                  above; kept green
//	--no-merges added                 kept RED at {}; discard and phantom green
//	--diff-merges=first-parent        all three GREEN
//	  dropped, --first-parent kept
//	both flags dropped                all three GREEN
//
// The first is the revert this pin exists for. The second is the over-narrow
// repair of it — a walk restricted to main's OWN commits — and that the two
// rows red on disjoint cases is the whole reason the pin carries three
// fixtures: neither direction can be satisfied by weakening the other.
//
// THE LAST TWO ROWS ARE WHAT THIS PIN DOES NOT HOLD, and they are worth the
// space because the first explains the second. `--first-parent` implies
// first-parent diffs for merges (git-log(1)), so once it is in the argv the
// explicit `--diff-merges=first-parent` cannot change any count — ADR 0105
// keeps it for the reader, and NO fixture can discriminate it. With both
// gone, git's default simplification is back and a merge gets no diff at
// all, and on these three shapes that happens to answer correctly: the two
// `-s ours` merges are TREESAME to their first parent, so simplification
// follows that parent alone and the side branch never enters the walk, and in
// the kept fixture the side commit itself supplies w's reopen in place of the
// merge's net diff. ADR 0105 rejects that argv on principle rather than on a
// count — its "line" is whichever parent is TREESAME and not the ref's — and
// the shape that would red it is a merge whose RESOLUTION differs from both
// sides, where the transition exists only in the merge commit. That shape is
// pinned for the OTHER walk over this census, which carries the same flag for
// rangerhq-boco's reason: TestCensusSeesABeadDroppedByAMergeCommit
// (beadloss_qa_test.go). It is not pinned for this one. A wholesale revert of
// both flags therefore passes here — deliberately out of this bead's scope
// (ranger-base-3pove), and noted so the next reader of the argv does not
// mistake green for cover.
//
// Three properties of the fixtures are load-bearing and will not survive
// being tidied.
//
// The two beads whose lines change on opposite sides of a merge are separated
// by rfpPadLines untouched census lines, so a porcelain `git merge` resolves
// the kept fixture without a conflict. A merge commit cannot be
// path-limited, and `commit-tree` is refused at seats, so the fixture has to
// be built by a merge git can finish on its own — padding is cheaper than a
// conflict-resolution step that would make this a test about conflicts.
//
// Every commit carries an explicit GIT_COMMITTER_DATE. The CORRECT walk does
// not need them — `--first-parent` selects its revisions from the graph — but
// the mutant's does: `git log` orders by commit date, so a fixture whose four
// commits share one second leaves the widened walk's count to the
// traversal's tie-break, and the mutation above would red on some runs and
// not others. qblCommitAt (beadlossmerge_qa_test.go) carries the same stamps
// for the same reason, measured on the same class of fixture.
//
// The discard fixture's first-parent revision set is exactly TWO commits,
// which sits on ReopensFromGit's `commits < 2` floor: `merge -s ours` leaves
// the merge TREESAME to its first parent, and git's simplification along that
// chain drops it. That is why each case asserts non-nil separately from its
// count — on this fixture "unknown" and "no reopens" are one bad comparison
// apart, and the floor's own pin is
// TestQAReopenCensusOfASingleRevisionIsUnknownNotZero
// (scorecardreopenguards_qa_test.go), which takes no position on revision
// selection at all.

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// rfpPadLines is how many untouched census lines sit between the two beads a
// merge fixture changes on opposite sides. ADR 0105's bead names three as the
// floor — the diff context either side of a one-line change — and five is
// three with room. MEASURED at five: the kept fixture's `git merge` prints
// "Auto-merging" and resolves, which rfpKeptFixture then asserts rather than
// assumes, because a fixture that starts conflicting would otherwise fail as
// a wrong COUNT and send its reader to the argv.
const rfpPadLines = 5

// TestQAReopenCensusReadsTheFirstParentChain is ADR 0105 D1 over the three
// shapes a merge can have on the census path: a side branch the merge
// discarded, a side branch the merge discarded whose only effect was a close,
// and a side branch the merge kept.
func TestQAReopenCensusReadsTheFirstParentChain(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		fixture func(*testing.T) string
		want    map[string]int
		why     string
	}{{
		name:    "discard",
		fixture: rfpDiscardFixture,
		want:    map[string]int{"x-2": 1},
		why: "x-2 was reopened on main and x-1 only on a side branch that " +
			"`merge -s ours` discarded — the record that survived says x-1 stayed " +
			"closed, so the kept history holds one reopen. A walk over both " +
			"branches scores x-1 as well, because the side commit's diff lands on " +
			"top of main's state and the merge's first-parent diff does not undo it",
	}, {
		name:    "phantom",
		fixture: rfpPhantomFixture,
		want:    map[string]int{},
		why: "y is never closed anywhere the history kept: a side branch closed " +
			"it, `merge -s ours` discarded that, and main then RETITLED y while it " +
			"was still open. There is no closed→open transition on the first-parent " +
			"line, so the honest count is none. A walk over both branches has y " +
			"closed in its running map when the retitle's `+` line arrives, and " +
			"scores a reopen of a bead nobody ever closed on the kept history — " +
			"this is the row ADR 0105 was decided on",
	}, {
		name:    "kept",
		fixture: rfpKeptFixture,
		want:    map[string]int{"w": 1},
		why: "w was reopened on a side branch and the merge KEPT it, so the " +
			"first-parent line does record the reopen: it arrives once, in the " +
			"merge's net diff against main. This is the counterweight: it says the " +
			"flag narrows the walk to a LINE and not to main's own commits, so a " +
			"'fix' for the discard row that dropped merged-in history would red here",
	}} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			dir := c.fixture(t)
			got := ReopensFromGit(dir)
			// Non-nil first and on its own: nil is this census's UNKNOWN and
			// renders as a ceiling rather than a count, and over the discard
			// fixture — two revisions on the first-parent chain, exactly the
			// `commits < 2` floor — it is one comparison away from looking
			// like the empty answer the phantom case wants.
			if got == nil {
				t.Fatalf("%s: the census called this history unknown (nil) — it is a "+
					"real multi-revision history and this pin is measuring a census "+
					"that is not working, not a revision set (ADR 0105 D1)", c.name)
			}
			if !maps.Equal(got, c.want) {
				t.Errorf("%s: reopen census over the first-parent chain = %v, want %v\n%s\n"+
					"ReopensFromGit's argv must carry --first-parent beside "+
					"--diff-merges=first-parent (ADR 0105 D1): one running id→status map "+
					"models ONE line of trees, and a wider revision set feeds it commits "+
					"from branches whose state it is not holding",
					c.name, got, c.want, c.why)
			}
		})
	}
}

// rfpDiscardFixture: x-2 reopened on main, x-1 reopened on a side branch that
// the merge discards.
//
//	A  main   x-1 closed, x-2 closed
//	B  main   x-2 open                  (a reopen the history kept)
//	C  side   x-1 open                  (cut from A; a reopen the merge discards)
//	M  main   merge -s ours side        (main's tree wins; TREESAME to B)
func rfpDiscardFixture(t *testing.T) string {
	t.Helper()
	dir := rfpRepo(t)
	rfpCommit(t, dir, "2026-12-28T10:00:00", "A: both closed",
		rfpLine("x-1", "closed"), rfpLine("x-2", "closed"))
	rfpCommit(t, dir, "2026-12-28T10:01:00", "B: main reopens x-2",
		rfpLine("x-1", "closed"), rfpLine("x-2", "open"))
	rfpBranchFrom(t, dir, "side", "HEAD~1")
	rfpCommit(t, dir, "2026-12-28T10:02:00", "C: side reopens x-1",
		rfpLine("x-1", "open"), rfpLine("x-2", "closed"))
	mustGit(t, dir, "checkout", "-q", "main")
	rfpMerge(t, dir, "2026-12-28T10:03:00", "-s", "ours", "side")
	return dir
}

// rfpPhantomFixture: the deciding row. y is closed only on a branch nobody
// kept, and main's last revision retitles it while it is still open.
//
//	A  main   y open, z open
//	B  main   z closed                  (not a reopen: z was open)
//	D  side   y closed                  (cut from A; discarded below)
//	M  main   merge -s ours side        (main's tree wins; TREESAME to B)
//	E  main   y retitled, still open    (a changed line, not a transition)
func rfpPhantomFixture(t *testing.T) string {
	t.Helper()
	dir := rfpRepo(t)
	rfpCommit(t, dir, "2026-12-28T10:00:00", "A: both open",
		rfpLine("y", "open"), rfpLine("z", "open"))
	rfpCommit(t, dir, "2026-12-28T10:01:00", "B: main closes z",
		rfpLine("y", "open"), rfpLine("z", "closed"))
	rfpBranchFrom(t, dir, "side", "HEAD~1")
	rfpCommit(t, dir, "2026-12-28T10:02:00", "D: side closes y",
		rfpLine("y", "closed"), rfpLine("z", "open"))
	mustGit(t, dir, "checkout", "-q", "main")
	rfpMerge(t, dir, "2026-12-28T10:03:00", "-s", "ours", "side")
	rfpCommit(t, dir, "2026-12-28T10:04:00", "E: main retitles y, still open",
		rfpTitled("y", "bead y, retitled", "open"), rfpLine("z", "closed"))
	return dir
}

// rfpKeptFixture: the merge keeps the side branch's reopen, so the walk must
// still count it — once, in the merge's net diff. w and v change on opposite
// sides, which is what makes this a real `git merge` and what the padding
// between their lines is for.
//
//	A  main   w closed, v open
//	B  main   v closed                  (not a reopen: v was open)
//	C  side   w open                    (cut from A; the merge keeps it)
//	M  main   merge side                (w open from side, v closed from main)
func rfpKeptFixture(t *testing.T) string {
	t.Helper()
	dir := rfpRepo(t)
	rfpCommit(t, dir, "2026-12-28T10:00:00", "A: w closed, v open",
		rfpLine("w", "closed"), rfpLine("v", "open"))
	rfpCommit(t, dir, "2026-12-28T10:01:00", "B: main closes v",
		rfpLine("w", "closed"), rfpLine("v", "closed"))
	rfpBranchFrom(t, dir, "side", "HEAD~1")
	rfpCommit(t, dir, "2026-12-28T10:02:00", "C: side reopens w",
		rfpLine("w", "open"), rfpLine("v", "open"))
	mustGit(t, dir, "checkout", "-q", "main")
	rfpMerge(t, dir, "2026-12-28T10:03:00", "side")
	// The merge has to have produced BOTH sides' changes, or "kept" is not
	// the shape this case is named for and its expected count is an
	// accident.
	body := rfpRead(t, dir)
	if !strings.Contains(body, rfpLine("w", "open")) ||
		!strings.Contains(body, rfpLine("v", "closed")) {
		t.Fatalf("the kept fixture's merge did not keep both sides — census is:\n%s\n"+
			"want w open (from the side branch) and v closed (from main); if git "+
			"conflicted or took one side whole, grow rfpPadLines", body)
	}
	return dir
}

// rfpLine is one census line with this file's default title: a bead id and a
// status, which with the id is all the walk reads.
func rfpLine(id, status string) string { return rfpTitled(id, "bead "+id, status) }

// rfpTitled is rfpLine with the title spelled out, for the phantom fixture's
// retitle — a line the commit CHANGED without changing its status, which is
// the shape a widened walk mistakes for a reopen.
func rfpTitled(id, title, status string) string {
	return `{"id":"` + id + `","title":"` + title + `","status":"` + status + `"}`
}

// rfpRepo is an empty .beads repo on `main`.
func rfpRepo(t *testing.T) string {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir := gitTempDir(t)
	mustGit(t, dir, "init", "-q", "-b", "main", ".")
	mustGit(t, dir, "config", "user.email", "t@example.com")
	mustGit(t, dir, "config", "user.name", "t")
	return dir
}

// rfpCommit writes one revision of the census and commits it at an explicit
// date. The two named beads go either side of rfpPadLines filler lines; see
// this file's head comment for why both of those are load-bearing.
func rfpCommit(t *testing.T, dir, when, msg string, first, second string) {
	t.Helper()
	lines := []string{first}
	for i := 1; i <= rfpPadLines; i++ {
		lines = append(lines, rfpLine(fmt.Sprintf("pad-%d", i), "open"))
	}
	lines = append(lines, second)
	rel := filepath.Join(beadsDirName, beadsJSONL)
	write(t, filepath.Join(dir, rel), strings.Join(lines, "\n")+"\n")
	mustGit(t, dir, "add", rel)
	rfpGitAt(t, dir, when, "commit", "-q", "-m", msg, "--", rel)
}

// rfpBranchFrom cuts a branch at rev and checks it out, so the commit after
// it is a side branch's and not main's.
func rfpBranchFrom(t *testing.T, dir, name, rev string) {
	t.Helper()
	mustGit(t, dir, "checkout", "-q", "-b", name, rev)
}

// rfpMerge is a porcelain merge at an explicit date. Porcelain on purpose:
// the net diff these fixtures are about is the one a real merge produces, and
// building the merge commit by plumbing is both refused at seats
// (`commit-tree`) and a different thing from what the census reads.
func rfpMerge(t *testing.T, dir, when string, args ...string) {
	t.Helper()
	rfpGitAt(t, dir, when, append([]string{"merge", "-q", "--no-edit"}, args...)...)
}

// rfpGitAt runs one git command with both date variables set. mustGit cannot:
// it goes through the package's `git` helper, which supplies no environment.
func rfpGitAt(t *testing.T, dir, when string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	cmd.Env = append(os.Environ(),
		"GIT_AUTHOR_DATE="+when, "GIT_COMMITTER_DATE="+when)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %s in %s: %v\n%s", strings.Join(args, " "), dir, err, out)
	}
}

// rfpRead is the census as it stands in the working tree.
func rfpRead(t *testing.T, dir string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, beadsDirName, beadsJSONL))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}
