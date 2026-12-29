//go:build !posse_arm2 && !posse_arm3

package posse

// ReopensFromGit's two UNKNOWN guards, pinned (ranger-base-i2vhy F2/F3, from
// ranger-base-wb1hn's verify of ranger-base-pk9pd).
//
// The census answers one of three things, and the difference between them is
// the whole contract: a count, or nil for "unknown". ScoreIssues keys
// ReposWithHistory on exactly that nil, and Score.Metric renders the unknown
// as a CEILING — "N closed, reopens unknown → ≤N" — rather than as a clean
// "N closed, 0 reopened → N" (scorecard.go). So a guard that stops returning
// nil does not break a count: it turns an unknown into a number nobody
// measured, on a persona's own metric line, with every column still
// plausible.
//
// Both guards arrived with ranger-base-pk9pd's rewrite — a per-revision
// content walk replaced by a streamed delta walk — and MEASURED 2026-12-28,
// before this file, both survived their mutants green:
//
//	scorecard.go:390  `if scan != nil { return nil }`  →  `return out`
//	scorecard.go:394  `if commits < 2`                 →  `if commits < 1`
//
// under `-run '(Reopen|Scorecard)'` in arm 1 and in arm 2. No fixture put a
// line over beadsLineCap in front of this walk, and none gave it a
// single-revision history — TestReopensFromGit (scorecard_test.go, arm 2)
// pins the ZERO-commit case and stops there, which is the case the floor is
// NOT for.
//
// Both are red under those mutants now, and each kills only its own: with
// `return out` the truncation pin reds holding `map[q-1:1]` — a count that is
// not merely short but WRONG, missing the reopen in the revision it never
// reached — and renders "2 closed, 1 reopened → 1"; with `commits < 1` the
// floor pin reds rendering "1 closed, 0 reopened → 1". Each stayed green
// under the other's mutant (MEASURED 2026-12-28, same box).
//
// The truncation guard's twin is pinned one file away: the same mutant in
// removedBeads (beadloss.go) reds
// TestCensusDoesNotTruncateSilentlyOnAnOversizedLine. These are that shape,
// applied to the census that did not have it.
//
// NEITHER PIN TAKES A POSITION ON WHICH REVISIONS THE WALK SELECTS, and that
// is deliberate. `--diff-merges=first-parent` turned git's history
// simplification off, so the streamed walk selects a revision set the walk it
// replaced never saw (ranger-base-i2vhy F1, handed to the architecture lane
// and answered the same day by ADR 0105: the census reads the first-parent
// chain, because one running map models one line of trees — implementation
// ranger-base-3pove). Every fixture here is LINEAR — no merges, no side
// branches — so both pins held through that decision and hold through its
// implementation, which selects the same revisions on a history with no
// merge in it. A change to the walk's argv cannot be mistaken for a change
// to these guards, which is the point.

import (
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestQAReopenCensusTruncatedMidHistoryIsUnknownNotAPartialCount is F2:
// scorecard.go's `if scan != nil { return nil }`.
func TestQAReopenCensusTruncatedMidHistoryIsUnknownNotAPartialCount(t *testing.T) {
	t.Parallel()

	// The control, over the same five revisions with no oversized line: the
	// census must FIND both reopens here. Without it a census that answers
	// nil for every history on earth would pass the assertion below, and the
	// fixture would be proving nothing about what truncation costs.
	if got := ReopensFromGit(rcgFiveRevisions(t)); got == nil ||
		got["q-1"] != 1 || got["q-2"] != 1 {
		t.Fatalf("the control history is not being censused: got %v, want one reopen "+
			"each for q-1 and q-2 — this pin is measuring a census that is not working", got)
	}

	got := ReopensFromGit(rcgFiveRevisions(t, rcgMonsterLine()))
	if got != nil {
		// The partial count is not merely short, it is WRONG: the walk runs
		// --reverse, so it had already scored q-1's reopen when it met the
		// oversized line, and q-2's reopen is in the revision it never
		// reached. A reader cannot tell this map from a complete one.
		t.Errorf("a census truncated mid-history came back as a COUNT, %v — it must come "+
			"back as the unknown it is (nil), because nothing downstream can tell a "+
			"fragment of a census from a census (scorecard.go, the `scan != nil` guard; "+
			"removedBeads has the same guard and TestCensusDoesNotTruncateSilently"+
			"OnAnOversizedLine pins it)", got)
	}

	// And what that costs, in the units the scorecard actually prints. Two
	// beads closed and a history this process could not finish reading is a
	// ceiling, not a number.
	issues := []BdIssue{
		{ID: "q-1", Status: "closed", Assignee: "qa"},
		{ID: "q-2", Status: "closed", Assignee: "qa"},
	}
	line := ScoreIssues("qa", issues, got).Metric("closed-no-reopen")
	if !strings.Contains(line, "reopens unknown") {
		t.Errorf("closed-no-reopen renders %q over a history the census could not finish "+
			"reading — that is a reopen count presented as measured, and the persona it "+
			"scores is either credited or penalised for the part of the history nobody read",
			line)
	}
}

// TestQAReopenCensusOfASingleRevisionIsUnknownNotZero is F3:
// scorecard.go's `if commits < 2`, the floor the per-revision walk carried as
// `len(shas) < 2`. One revision is not "no reopens" — there is no earlier
// state to have been reopened FROM, so there is nothing to compare and the
// honest answer is unknown.
func TestQAReopenCensusOfASingleRevisionIsUnknownNotZero(t *testing.T) {
	t.Parallel()
	dir, commit := rcgRepo(t)

	commit(rcgLine("q-1", "closed"), rcgLine("q-2", "open"))
	got := ReopensFromGit(dir)
	if got != nil {
		t.Errorf("a one-revision history censused as %v — one revision is nothing to "+
			"compare, so this is an exact 'no reopens' over a history that cannot "+
			"support one (scorecard.go, the `commits < 2` floor)", got)
	}
	issues := []BdIssue{{ID: "q-1", Status: "closed", Assignee: "qa"}}
	if line := ScoreIssues("qa", issues, got).Metric("closed-no-reopen"); !strings.Contains(line, "reopens unknown") {
		t.Errorf("closed-no-reopen renders %q over a single-revision history — the "+
			"scorecard is reporting a clean number where it has no transitions to "+
			"read at all", line)
	}

	// The control: one more revision and the same census answers, so the
	// assertion above is the floor and not a census that never works.
	commit(rcgLine("q-1", "open"), rcgLine("q-2", "open"))
	if got := ReopensFromGit(dir); got == nil || got["q-1"] != 1 {
		t.Fatalf("two revisions with a reopen in them censused as %v — this fixture can "+
			"no longer tell the floor from a census that is simply not working", got)
	}
}

// rcgLine is one census line: a bead id and a status, which is all this
// walk reads.
func rcgLine(id, status string) string {
	return `{"id":"` + id + `","title":"bead ` + id + `","status":"` + status + `"}`
}

// rcgMonsterLine is a census line over the scanner's cap (beadsLineCap,
// 8 MB), which is what ends a walk mid-history. Latent in the real store —
// the longest line this instance has committed is ~27 KB — and the same
// spelling the twin pin in beadloss_qa_test.go uses.
func rcgMonsterLine() string {
	return `{"id":"q-big","title":"` + strings.Repeat("x", 9*1024*1024) + `","status":"open"}`
}

// rcgRepo is a .beads repo and the function that commits one revision of its
// census. Linear by construction: see this file's head comment on why no
// fixture here may carry a merge.
func rcgRepo(t *testing.T) (dir string, commit func(lines ...string)) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	dir = gitTempDir(t)
	mustGit(t, dir, "init", "-q", "-b", "main", ".")
	mustGit(t, dir, "config", "user.email", "t@example.com")
	mustGit(t, dir, "config", "user.name", "t")
	rel := filepath.Join(beadsDirName, beadsJSONL)
	n := 0
	return dir, func(lines ...string) {
		t.Helper()
		write(t, filepath.Join(dir, rel), strings.Join(lines, "\n")+"\n")
		mustGit(t, dir, "add", rel)
		n++
		mustGit(t, dir, "commit", "-q", "-m", fmt.Sprintf("sync %d", n), "--", rel)
	}
}

// rcgFiveRevisions commits a history that reopens q-1 in its THIRD revision
// and q-2 in its FIFTH, carrying `extra` in the fourth and fifth. One reopen
// before the fourth revision and one after it is what lets a walk that stops
// in the fourth be caught holding a count: the map it would return is
// non-empty, so it cannot be mistaken for "no history", and it is missing a
// reopen, so it is not the census either.
// q-sync is in every revision with a status that alternates and is never
// closed: it keeps consecutive revisions from being byte-identical — git
// refuses an empty commit, and without it the fourth revision of the control
// fixture is the third one again — while adding no reopen of its own. It
// stands in for the restamping an ordinary `bd sync` does to the real
// census, which is why no revision there is ever a no-op either.
func rcgFiveRevisions(t *testing.T, extra ...string) string {
	t.Helper()
	dir, commit := rcgRepo(t)
	n := 0
	rev := func(lines ...string) {
		t.Helper()
		mark := rcgLine("q-sync", "open")
		if n%2 == 1 {
			mark = rcgLine("q-sync", "in_progress")
		}
		lines = append(lines, mark)
		// `extra` enters in the FOURTH revision and stays, which is what
		// puts one reopen behind it and one ahead of it. Carried from the
		// first revision instead it would end the walk before anything was
		// scored, and the partial count would be an empty map — still not
		// nil, so the pin would still red, but it would no longer show that
		// a truncated census is WRONG as well as short.
		if n >= 3 {
			lines = append(lines, extra...)
		}
		n++
		commit(lines...)
	}
	rev(rcgLine("q-1", "open"), rcgLine("q-2", "open"))
	rev(rcgLine("q-1", "closed"), rcgLine("q-2", "closed"))
	rev(rcgLine("q-1", "open"), rcgLine("q-2", "closed"))
	rev(rcgLine("q-1", "open"), rcgLine("q-2", "closed"))
	rev(rcgLine("q-1", "open"), rcgLine("q-2", "open"))
	return dir
}
