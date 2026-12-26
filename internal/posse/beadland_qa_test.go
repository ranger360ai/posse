//go:build posse_arm2

package posse

// THE DETERMINISTIC HALF OF THE BELT OVER WHAT A SESSION BRANCH LANDS
// (ranger-base-xvwfh, from the incident on ranger-base-w8f5j): the launcher
// refuses to land a branch carrying a commit whose message cites no bead from
// the store the seat's own bead came from.
//
// Arm 2 beside its siblings, deliberately: credentialland_qa_test.go,
// constitutionland_qa_test.go, mergeblocked_test.go,
// mergereasonfloor_qa_test.go and landcheckplan_qa_test.go are the merge-gate
// family and they all live here, so a reader looking for what guards a
// landing finds one arm and not five.
//
// WHAT EACH ARM IS FOR, because the fixtures look alike and the claims do
// not:
//
//   - the FAST-FORWARD arm (1) is the incident's own arm: 869413b5's author
//     and committer times are identical, so it landed through the unreplayed
//     fast-forward, which ADR 0087's land check does not run on at all.
//   - the REPLAY arm (2) is the other one, and what it pins is that the gate
//     sits ABOVE the split (ADR 0101 D3) — the refusal arrives with
//     o.Rebased false.
//   - the SEAT'S OWN BEAD and a SIBLING BEAD (3) both land. Without the
//     second, "names a bead" could mean "names THIS bead" and every
//     merge-back commit citing the bead it was discovered from would be
//     refused.
//   - THE BODY (4): the id need not be in the subject. Four of main's last
//     600 commits carry it only in the body and a subject rule would have
//     refused every one.
//   - NO RECORD, NO JUDGEMENT (5): a crew tree and every tree cut before the
//     stamp landed have no bead, and this gate is not what refuses them.
//   - THE SUBJECT NEVER TRAVELS (6) into o.Reason, which noteMergeBlocked
//     embeds verbatim in a bead.
//   - THE UNREAD RANGE (7): nothing lands on one.
//   - THE LAUNCHER'S OWN COMMITS (8) need no exemption clause, because a
//     session branch name carries its bead id and both of posse's own
//     landing-time subjects quote the branch.
//   - THE COUNT (9) distinguishes one stray commit from a branch of them,
//     which is the difference between dropping a commit and rebuilding a
//     branch.
//   - THE PREFIX (10) is derived from the record and hardcoded nowhere, so a
//     renamed store moves the gate with it.
//
// The `alreadyOnBase` escape has no arm here on purpose: it is ONE copy
// shared with the two content gates (worktree.go), pinned where it lives, and
// a third spelling of its fixture would be a third place for it to drift.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// beadLandID is the fixture's bead, spelled the way bd spells one: a prefix
// carrying its own '-', then a suffix. Both halves earn their keep —
// beadPrefix takes the LAST separator, so a prefix with no '-' in it would
// pin the easy case only, and a suffix of plain letters is what namesBead's
// right-hand bound reads.
const (
	beadLandID      = "qbead-store-s1x4"
	beadLandSibling = "qbead-store-r7m2"
)

// beadLandTree is a repo, a session tree with the bead stamped on its branch,
// and nothing committed yet. credLandTree's shape plus the one record this
// gate reads.
//
// The session is "s-1" and NOT SessionForBead's spelling, which is the
// fixture's load-bearing choice: a branch named for the bead carries the id
// in every merge subject git writes, so a fixture built that way would pass
// arms 1 and 2 on the branch name alone and pin nothing about the message.
// Arm 8 is where the real spelling is read.
func beadLandTree(t *testing.T) (*App, string, *SessionTree) {
	t.Helper()
	a := wtApp(t)
	repo := wtRepo(t)
	tr, err := a.EnsureSessionTree(repo, "s-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := recordBead(tr.Repo, tr.Branch, beadLandID); err != nil {
		t.Fatal(err)
	}
	// The fixture premise, asserted rather than assumed: the gate reads the
	// RECORD and not t.Bead, and EnsureSessionTree does not fill that field
	// (only SessionTreesIn does). A fixture that quietly relied on the field
	// would pin a gate that stands down on the judged close — the path the
	// incident took.
	if got := beadOf(tr.Repo, tr.Branch); got != beadLandID {
		t.Fatalf("fixture: the branch record reads %q, so no prefix is derivable and every arm below passes over a gate that is switched off", got)
	}
	return a, repo, tr
}

// 1. THE FAST-FORWARD ARM — the arm ADR 0087's check does not run on, and the
// one the incident landed through. The base has not moved, so this is the
// plain `merge --ff-only` landing and the gate is the only thing between a
// stray commit and main.
func TestQABeadLandRefusesACommitNamingNoBeadOnTheFastForwardArm(t *testing.T) {
	t.Parallel()
	a, repo, tr := beadLandTree(t)
	commitIn(t, tr.Path, "note.md", "a note\n", "add note")
	sha := mustGit(t, tr.Path, "rev-parse", "HEAD")

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if o.Merged {
		t.Fatalf("a branch carrying a commit that names no bead must not land: %+v", o)
	}
	for _, want := range []string{
		abbrevSHA(sha),      // which commit
		"names no bead",     // what is wrong with it
		"ranger-base-xvwfh", // why this gate exists
		"Nothing was landed and nothing here was changed", // what it DID
		"log -p",    // read it
		"--ff-only", // or land it by hand once read
	} {
		if !strings.Contains(o.Reason, want) {
			t.Errorf("the reason must carry %q, got:\n%s", want, o.Reason)
		}
	}
	// Nothing landed and nothing was destroyed.
	if _, err := os.Stat(filepath.Join(repo, "note.md")); err == nil {
		t.Errorf("note.md reached the main checkout — the refusal landed the work it refused")
	}
	if o.Commits != 1 {
		t.Errorf("the branch must still hold its commit, got Commits=%d", o.Commits)
	}
}

// 2. THE REPLAY ARM, and the claim is the ORDER: the gate sits above the
// split, so the branch is read before it is replayed. ADR 0101 D3 is the
// rule — a gate that reads commits runs above the split — and a gate below it
// would miss the fast-forward arm entirely, which is the hole this whole
// family is about.
func TestQABeadLandRefusesBeforeTheReplayAndOnThatArmToo(t *testing.T) {
	t.Parallel()
	a, repo, tr := beadLandTree(t)
	commitIn(t, tr.Path, "note.md", "a note\n", "add note")
	// The base moves under the session, which is what sends a landing down
	// the replay arm (ADR 0087 D2).
	commitIn(t, repo, "elsewhere.md", "main moved\n", beadLandSibling+": move on")
	was := mustGit(t, repo, "rev-parse", "HEAD")

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if o.Merged {
		t.Fatalf("a replayed branch carrying a beadless commit must not land either: %+v", o)
	}
	if o.Rebased {
		t.Errorf("the branch was replayed before it was read — this gate must sit above the arm split, or the unreplayed fast-forward is unguarded: %+v", o)
	}
	if now := mustGit(t, repo, "rev-parse", "HEAD"); now != was {
		t.Errorf("the base moved from %s to %s over a refused landing", was, now)
	}
}

// 3. THE NEGATIVE CONTROL, without which every arm above passes over a gate
// that refuses everything: a commit naming the seat's own bead lands, and so
// does one naming a SIBLING bead from the same store. The second half is what
// keeps "names a bead" from collapsing into "names this bead" — a merge-back
// commit citing the bead it was discovered from, or a fix landing under two
// ids, is ordinary here and must not be a refused landing.
func TestQABeadLandPassesWorkThatNamesABead(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ name, subject string }{
		{"its own bead", beadLandID + ": the fix"},
		{"a sibling bead", beadLandSibling + ": the fix"},
		{"the id late in the subject", "the fix (" + beadLandID + ")"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			a, repo, tr := beadLandTree(t)
			commitIn(t, tr.Path, "work.md", "ordinary\n", c.subject)
			o, err := MergeSessionWork(a, tr)
			if err != nil || !o.Merged {
				t.Fatalf("work that names a bead must land: %+v %v", o, err)
			}
			if _, err := os.Stat(filepath.Join(repo, "work.md")); err != nil {
				t.Errorf("work.md did not reach the main checkout: %v", err)
			}
		})
	}
}

// 4. THE WHOLE MESSAGE AND NOT THE SUBJECT. AGENTS.md's provenance promise is
// `git log --grep <id>`, and `--grep` reads the message. MEASURED 2026-12-26
// over main at e72fa82f: 600 of the last 600 commits name a bead somewhere in
// the message and 596 name one in the subject — so a subject rule would have
// refused four landings any reader would call correct (bbf05394, 6305ae02,
// 8fea4c59, 9dc0284f, each carrying two or three ids in its body).
func TestQABeadLandReadsTheWholeMessageAndNotOnlyTheSubject(t *testing.T) {
	t.Parallel()
	a, _, tr := beadLandTree(t)
	// The shape those four have: a descriptive subject with no id, and the
	// provenance in the body. One `-m` carrying both, because that is what
	// commitIn's path-limited form takes and git keeps the whole string.
	commitIn(t, tr.Path, "work.md", "ordinary\n",
		"the land gate's cross-GOOS vet gets a Makefile door\n\n"+
			"The door is the gate's own, and the reading is on "+beadLandID+".\n")

	o, err := MergeSessionWork(a, tr)
	if err != nil || !o.Merged {
		t.Fatalf("a commit whose body names the bead must land — `git log --grep` finds it and that is the promise: %+v %v", o, err)
	}
}

// 5. NO RECORD, NO JUDGEMENT, said out loud rather than guessed past. A crew
// session's tree has no bead by design, so does every tree cut before the
// stamp landed, and so does one somebody made by hand — from any of them no
// prefix is derivable, and a gate that answered anyway would be guessing. The
// population that refuses THOSE is `unaccountedFor` on the `--land` path, for
// a better reason than a message parse could give.
func TestQABeadLandStandsDownWhenNoRecordNamesTheBead(t *testing.T) {
	t.Parallel()
	a := wtApp(t)
	repo := wtRepo(t)
	tr, err := a.EnsureSessionTree(repo, "s-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	// Deliberately no recordBead: this IS the fixture.
	commitIn(t, tr.Path, "note.md", "a note\n", "add note")
	if got := beadOf(tr.Repo, tr.Branch); got != "" {
		t.Fatalf("fixture: something stamped the branch (%q), so this arm measures the judged case", got)
	}

	o, err := MergeSessionWork(a, tr)
	if err != nil || !o.Merged {
		t.Fatalf("a tree no record accounts for is not this gate's to refuse: %+v %v", o, err)
	}
}

// 6. THE SUBJECT NEVER TRAVELS. o.Reason is embedded verbatim in a
// merge-back bead by noteMergeBlocked and printed by every pass until the
// branch moves — and a commit that cited no bead is a commit nothing has
// vetted, so its subject may be the very line the credential gate above
// refuses to echo (869413b5's was `add note` over a password-shaped literal).
// The sha is what `git log -p` opens and it cannot carry a value.
func TestQABeadLandRefusalNeverEchoesTheSubject(t *testing.T) {
	t.Parallel()
	const subject = "wire the frobnicator through the splice"
	a, _, tr := beadLandTree(t)
	commitIn(t, tr.Path, "note.md", "a note\n", subject)

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if o.Merged {
		t.Fatalf("fixture: this must refuse, or nothing below is measured: %+v", o)
	}
	for _, forbidden := range []string{subject, "frobnicator"} {
		if strings.Contains(o.Reason, forbidden) {
			t.Errorf("the reason echoes the commit's subject — a refusal read out of a bead must not carry text nothing vetted:\n%s", o.Reason)
		}
	}
}

// 7. NOTHING LANDS ON AN UNREAD RANGE — constitutionOnBranch's rule three
// gates up, and this gate is the one that catches the commit no content check
// can describe. Driven by calling the gate rather than through
// MergeSessionWork, for the reason its two siblings give for their own twins:
// every way to break that one read also breaks a gate above it, and the
// sentence is the same sentence.
func TestQABeadLandRefusesWhenGitWillNotListTheRange(t *testing.T) {
	t.Parallel()
	_, _, tr := beadLandTree(t)
	commitIn(t, tr.Path, "work.md", "the work\n", beadLandID+": the fix")
	// A base that names no commit: git has nothing to list, which is an
	// answer about git and never about the branch. On a COPY, so nothing
	// here edits the tree record the fixture's other readers hold.
	broken := *tr
	broken.Base = "refs/heads/no-such-base"

	sha, n, err := beadlessOnBranch(&broken, refSHA(broken.Repo, broken.Branch))
	if err == nil {
		t.Fatalf("an unreadable range read as an answer (sha=%q n=%d) — a gate that reads its own silence as green is the one failure this class cannot have", sha, n)
	}
	said := beadlessLogRefusal(&broken, err)
	for _, want := range []string{"was never read", "nothing lands on an unread range", broken.Branch} {
		if !strings.Contains(said, want) {
			t.Errorf("the refusal must carry %q, got:\n%s", want, said)
		}
	}
}

// 8. THE LAUNCHER'S OWN COMMITS NEED NO EXEMPTION CLAUSE, which is what lets
// this gate ship with no allow list at all (ADR 0101 D2). A session branch
// name carries persona, repo and bead id by construction (SessionForBead),
// and both subjects written at landing time quote the branch:
// commitGeneratedIndex's `landing: regenerate … (<branch>)` and the
// `Merge branch 'main' into <branch>` a seat's own merge of main leaves.
// MEASURED 2026-12-26: all 23 merge commits on this repo's main name a bead,
// five of them through the branch name alone.
//
// Asserted over the REAL branch spelling and the real format strings, not a
// hand-written lookalike — the claim is about those two producers.
func TestQABeadLandNeedsNoClauseForTheLauncherSOwnCommits(t *testing.T) {
	t.Parallel()
	branch := SessionBranch(SessionForBead("ranger", "/src/posse", beadLandID))
	if !strings.Contains(branch, beadLandID) {
		t.Fatalf("fixture: the branch %q does not carry the bead id, so the exemption this arm asserts does not exist and the gate needs a clause", branch)
	}
	prefix := beadPrefix(beadLandID)
	for _, c := range []struct{ name, subject string }{
		// commitGeneratedIndex, generatedindex.go.
		{"the generated-index landing commit", "landing: regenerate " + notesIndexPath + " (" + branch + ")"},
		// What `git merge` writes with no -m, which is how a seat takes a
		// moved base before the launcher ever sees the branch.
		{"a seat's own merge of main", "Merge branch 'main' into " + branch},
		{"a seat's merge of a sha", "Merge commit '216f6f9e' into " + branch},
	} {
		if !namesBead(c.subject, prefix) {
			t.Errorf("%s names no bead, so the gate would refuse the launcher's own landing: %q", c.name, c.subject)
		}
	}
}

// 9. THE COUNT, because one stray commit on a branch of twenty and a branch
// of twenty strays are different readings and the operator acts on them
// differently — drop a commit, or rebuild a branch. A plural sentence
// rendered over one commit is how a reader learns to stop trusting the
// numbers in a refusal.
func TestQABeadLandCountsHowManyCommitsNameNoBead(t *testing.T) {
	t.Parallel()
	a, _, tr := beadLandTree(t)
	commitIn(t, tr.Path, "a.md", "a\n", "add a")
	first := mustGit(t, tr.Path, "rev-parse", "HEAD")
	commitIn(t, tr.Path, "b.md", "b\n", beadLandID+": the fix")
	commitIn(t, tr.Path, "c.md", "c\n", "add c")

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if o.Merged {
		t.Fatalf("fixture: this must refuse: %+v", o)
	}
	for _, want := range []string{
		"2 of this landing's commits name no bead",
		"the first of them " + abbrevSHA(first),
	} {
		if !strings.Contains(o.Reason, want) {
			t.Errorf("the reason must carry %q, got:\n%s", want, o.Reason)
		}
	}
	// And the singular renders as a singular.
	if got := beadlessWhat(first, 1); strings.Contains(got, "commits") {
		t.Errorf("one commit reads as plural: %q", got)
	}
}

// 10. THE PREFIX IS DERIVED AND HARDCODED NOWHERE, so a renamed store moves
// the gate with it on the next launch. This instance's own prefix carries a
// '-' and the one it retired did not, so both shapes are live here and the
// LAST separator is the one that counts — `unaccountedFor` names the same
// hazard for the session name.
func TestQABeadLandDerivesThePrefixFromTheRecord(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ id, want string }{
		{"ranger-base-xvwfh", "ranger-base-"},
		// A prefix with no '-' of its own, which is the retired shape.
		{"qhq-4pbt", "qhq-"},
		{"qbead-store-s1x4", "qbead-store-"},
		// No separator at all: no store is derivable, and the honest answer
		// is "" — which stands the gate down rather than matching every
		// token in every message.
		{"beadless", ""},
		{"", ""},
	} {
		if got := beadPrefix(c.id); got != c.want {
			t.Errorf("beadPrefix(%q) = %q, want %q", c.id, got, c.want)
		}
	}
	// And the right-hand bound: a bare prefix with nothing after it is not
	// an id, while the branch-name case (a '-' immediately before it) is.
	for _, c := range []struct {
		msg  string
		want bool
	}{
		{"ranger-base-xvwfh: the fix", true},
		{"posse/ranger-posse-ranger-base-xvwfh", true},
		{"the ranger-base- prefix was renamed", false},
		{"nothing here", false},
	} {
		if got := namesBead(c.msg, "ranger-base-"); got != c.want {
			t.Errorf("namesBead(%q) = %v, want %v", c.msg, got, c.want)
		}
	}
}
