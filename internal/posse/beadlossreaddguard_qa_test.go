//go:build !posse_arm2 && !posse_arm3

package posse

// readdsID's fail-loud direction, pinned (ranger-base-i2vhy F4, from
// ranger-base-wb1hn's verify of ranger-base-3ywg2).
//
// readdsID answers one question — "does anything in this range put the bead's
// line back?" — and exemptRange negates it: a yes means the ledger's record
// covers some OTHER removal and this one is still a loss. So "I could not
// read the range" has to answer YES. A no would mean the census quietly
// exempts a removal on the strength of a read that never happened, which is
// the one thing a mechanism whose whole contract is "a loss cannot stay
// quiet" may not do. readdsID's own comment states it: an unreadable range is
// no proof the bead stayed gone.
//
// MEASURED 2026-12-28, before this file, the mutant survived green:
//
//	beadloss.go:363  `return found || run != nil || scan != nil`  →  `return found`
//
// under `-run 'Census|LostBead|Ledger|BeadLoss|Exempt|Readd|Removal|Rewrite'`.
// It is red under it now, and so is each arm on its own: `return found ||
// scan != nil` reds the git-error arm alone, `return found || run != nil`
// reds the scan arm and the exemptRange assertion with it (MEASURED
// 2026-12-28, same box). A bare `return found` does not compile — `run` and
// `scan` go unused — so the mutant that tests the whole line has to keep
// them, which is worth saying: a build failure is a VOID run, not a kill.
// Every ledger fixture in this package makes a range that READS; none made
// one that cannot be read. The invariant predates ranger-base-3ywg2 — the old
// code carried it as `return sc.Err() != nil` plus exemptRange's own
// git-error arm — so this is a gap that close inherited when it moved the
// invariant into readdsID, not one it opened.
//
// WHY THE SCAN ARM STOPS AT exemptRange AND NOT AT A DISPATCH PASS: a line
// over beadsLineCap breaks removedBeads' walk first — same cap, same census,
// a wider range — so LostBeads returns that error and never reaches the
// ledger at all. That path is its twin pin's subject
// (TestCensusDoesNotTruncateSilentlyOnAnOversizedLine), and it is also why a
// range git cannot read is reachable here and nowhere above it.

import (
	"strings"
	"testing"
)

func TestQAAnUnreadableRangeIsNoProofTheBeadStayedGone(t *testing.T) {
	t.Parallel()
	repo := qblRepo(t)
	home := beadsHome(repo)
	monster := `{"id":"q-big","title":"` + strings.Repeat("x", 9*1024*1024) + `","status":"open"}`

	qblCommit(t, repo, "base", qblLine("q-1", "open"))
	from := strings.TrimSpace(qblGit(t, repo, "rev-parse", "HEAD"))
	// The oversized line enters here and stays, so it is in the range's diff
	// exactly once and q-1's line is never put back anywhere in it. A walk
	// that reads the range to the end finds no re-addition; a walk that
	// cannot read it finds no re-addition either, and the two must not
	// answer the same way.
	qblCommit(t, repo, "a line no scanner can read", qblLine("q-1", "open"), monster)
	qblCommit(t, repo, "q-1 gone", monster)
	to := strings.TrimSpace(qblGit(t, repo, "rev-parse", "HEAD"))

	if !readdsID(home, "q-1", from+".."+to) {
		t.Errorf("a range whose diff the scanner could not finish answered 'the bead " +
			"stayed gone' — that is a read that never happened reported as evidence " +
			"(beadloss.go, readdsID's `scan != nil` arm)")
	}
	// Through the real caller, which is where the cost lands: exemptRange
	// negates readdsID, so a false there is the census EXEMPTING a removal
	// because it could not read the range it was asked about.
	if exemptRange(home, "q-1", from, to) {
		t.Errorf("exemptRange exempted a removal over a range it could not read — the " +
			"ledger's record is being credited with covering a removal on the strength " +
			"of an unfinished read, and a lost bead goes unnamed")
	}

	// git refusing to run at all is the same case, and readdsID's comment
	// says so: the caller took the range from the ledger, so a range git will
	// not walk is not an exemption it may grant. Unreachable through
	// exemptRange — its `merge-base --is-ancestor` guard fails first on a sha
	// git does not have — so it is asked of readdsID directly, which is the
	// function whose contract it is.
	if !readdsID(home, "q-1", strings.Repeat("0", 40)+".."+to) {
		t.Errorf("a range git would not walk answered 'the bead stayed gone' " +
			"(beadloss.go, readdsID's `run != nil` arm)")
	}

	// The control, and it is what makes the two assertions above mean
	// something: over a readable range with no re-addition in it, the answer
	// really is no. Without this, a readdsID hardwired to true would pass
	// every line above and exempt nothing, ever.
	clean := qblRepo(t)
	qblCommit(t, clean, "base", qblLine("q-1", "open"))
	cleanFrom := strings.TrimSpace(qblGit(t, clean, "rev-parse", "HEAD"))
	qblCommit(t, clean, "q-1 gone")
	cleanTo := strings.TrimSpace(qblGit(t, clean, "rev-parse", "HEAD"))
	if readdsID(beadsHome(clean), "q-1", cleanFrom+".."+cleanTo) {
		t.Fatalf("a readable range with no re-addition in it answered yes — this fixture " +
			"can no longer tell an unreadable range from an ordinary one")
	}
	if !exemptRange(beadsHome(clean), "q-1", cleanFrom, cleanTo) {
		t.Fatalf("a readable range with no re-addition in it was not exempt — same")
	}
}
