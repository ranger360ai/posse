//go:build posse_arm3

package posse

// §3a condition 4 reads EVERY branch record, not the five the landing block
// renders (ranger-base-rdxov, verifying ranger-base-3yitq).
//
// gitBranchRecordsFor takes a `limit` that caps how many records are READ
// and not merely how many are printed: the renderer passes verifyBranchLimit
// and reports the rest as a count, and the skip predicate passes 0 for no
// limit, on its own stated argument — "a record it did not read is a strand
// it could not clear". That distinction is the whole of the `0`, and nothing
// in the shipped suite witnessed it: MEASURED 2026-12-27, rewriting the skip
// predicate's `0` to verifyBranchLimit left a FULL `-tags posse_arm3` run of
// internal/posse green at 114.9s, exit 0, while a close with a strand past
// the cap skipped. This pin is that mutant's kill — it passes on the shipped
// code and fails under it with the reason reading `prose-only`.
//
// The fixture is built so the cap is the only thing that can decide it:
// verifyBranchLimit records that LANDED sort ahead of one that did not, so
// the capped read sees five tidy sessions and a count, and only the uncapped
// read ever reaches the strand. The two readings are asserted side by side,
// because a fixture that failed to produce a sixth record at all would pass
// this pin for the wrong reason.

import (
	"fmt"
	"testing"
	"time"
)

func TestQAVerifySkipReadsEveryBranchRecordNotJustTheRenderedFive(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	vaPathRepo(t, dir, vaProseCommit{"a-1: the notes fragment", []string{"docs/notes.d/a-1.md"}})
	for i := 0; i < verifyBranchLimit; i++ {
		b := fmt.Sprintf("posse/a-%02d", i)
		qblGit(t, dir, "checkout", "-q", "-b", b)
		qblGit(t, dir, "config", "branch."+b+".posseBead", "a-1")
		qblGit(t, dir, "config", "branch."+b+".posseBase", "main")
		qblGit(t, dir, "checkout", "-q", "main")
		qblGit(t, dir, "merge", "-q", "--ff-only", b)
	}
	// Sorts last, so it is the record the cap drops.
	const strand = "posse/zz-stranded"
	qblGit(t, dir, "checkout", "-q", "-b", strand)
	vaCommitPaths(t, dir, 99, vaProseCommit{"a-1: more notes, never landed", []string{"docs/notes.d/a-1-more.md"}})
	qblGit(t, dir, "config", "branch."+strand+".posseBead", "a-1")
	qblGit(t, dir, "config", "branch."+strand+".posseBase", "main")
	qblGit(t, dir, "checkout", "-q", "main")

	// The fixture's own premise, asserted rather than assumed: the capped
	// read stops at the limit and says how many it did not reach, and the
	// uncapped read reaches one more.
	capped, more := gitBranchRecordsFor(dir, "a-1", verifyBranchLimit)
	if len(capped) != verifyBranchLimit || more != 1 {
		t.Fatalf("capped read = %d record(s) + %d more, want %d + 1 — the fixture did not"+
			" put a record past the cap, so nothing below is evidence", len(capped), more, verifyBranchLimit)
	}
	uncapped, _ := gitBranchRecordsFor(dir, "a-1", 0)
	if len(uncapped) != verifyBranchLimit+1 {
		t.Fatalf("uncapped read = %d record(s), want %d", len(uncapped), verifyBranchLimit+1)
	}
	if got := uncapped[len(uncapped)-1]; got.Branch != strand || got.State != vbStranded {
		t.Fatalf("the record past the cap is %+v, want %s stranded", got, strand)
	}

	closed := time.Date(2026, 12, 26, 9, 20, 6, 0, time.UTC)
	is := BdIssue{ID: "a-1", Title: "t", CloseReason: "DONE", Labels: []string{"code"}, ClosedAt: &closed}
	reason, skip := verifySkipReason(dir, is)
	if skip {
		t.Errorf("a prose-only close with a strand past verifyBranchLimit SKIPPED (reason %q)"+
			" — condition 4 cleared a record it never read", reason)
	}
	if want := "strand " + strand; reason != want {
		t.Errorf("reason = %q, want %q", reason, want)
	}
}
