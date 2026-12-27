//go:build posse_arm2

package posse

// The BELT OVER WHAT A SESSION BRANCH SAYS (ranger-base-ydtaz, from the
// incident on ranger-base-w8f5j): the launcher refuses to land a branch whose
// merge-base..HEAD diff ADDS a credential shape.
//
// Arm 2 beside its siblings, deliberately: constitutionland_qa_test.go,
// mergeblocked_test.go, mergereasonfloor_qa_test.go and
// landcheckplan_qa_test.go are the merge-gate family and they all live here,
// so a reader looking for what guards a landing finds one arm and not four.
//
// WHAT EACH ARM IS FOR, because the fixtures look alike and the claims do
// not:
//
//   - the FAST-FORWARD arm (1) is the incident's own arm and the reason this
//     gate is not in ADR 0087's land check. 869413b5's author and committer
//     times are identical, so nothing rewrote it: it landed through the
//     unreplayed fast-forward, which that check does not run on at all.
//   - the REPLAY arm (2) is the other one, and what it pins is that the gate
//     sits ABOVE the split — the refusal arrives with o.Rebased false, so a
//     branch is not replayed before it is read.
//   - the VALUE (3) never appears in o.Reason, which noteMergeBlocked embeds
//     verbatim in a bead.
//   - ADDED LINES (4): a shape already on the base lands, or the first one
//     to reach main would refuse every landing after it forever.
//   - THE DIFF-HEADER LOOKALIKE (5) is firstCredShapeInDiff's own
//     ranger-base-txd57 property, asserted HERE end to end because this gate
//     is the one that must not miss it.
//   - ORDINARY WORK (6) is the negative control, and without it every arm
//     above passes over a gate that refuses everything.
//   - THE UNREAD DIFF (7): nothing lands on one.
//   - and (8) is this change's own sources, which carry no line this gate
//     would refuse — so the commit that edits them is not refused by the
//     thing they implement.
//   - EVERY COMMIT (9-12, ranger-base-b2hcd): a fast-forward lands commits,
//     not a net tree, so a line a later commit takes back out is still
//     refused (9); the refusal's own remedy is a rewrite and following it
//     lands clean, while the old "take it out" route is refused (10); a
//     merge is read as what the merge itself adds and nothing its parents
//     carried (11); and an octopus, which no diff git writes can read, is
//     an unread diff (12).
//   - THE RANGE AND ITS TRAVERSAL (13-15, ranger-base-lj4o3): three lines of
//     credentialOnBranch's that 1-12 all stayed green without. The
//     traversal walks second parents, so a commit reachable from the tip
//     only through a merge's second parent is read (13); the range is
//     two-dot and not symmetric, so a base that moved on carrying somebody
//     else's fixture does not refuse every landing (14); and `--reverse` is
//     what makes the commit the refusal names the one that put the line
//     there (15). 13 and 14 are opposite failures of the same `log`
//     invocation, which is why neither alone would have been enough. Two of
//     the three are credentialLog's argv, which the push-time gate shares
//     (pushcredential.go, ranger-base-i4c9y), so pinning them here pins the
//     reader for both gates; the range in 14 is credentialOnBranch's own.
//   - THE LINE NUMBER (16, ranger-base-r20gf): `--unified=0` at the call
//     site, the fourth load-bearing line of the same reader, which 1-15 all
//     stayed green without. Every plant above is line 1 of a brand-new file
//     and a new file's diff carries no context, so the NEW-line counter was
//     never driven past 1 and a diff that carries context reports the hit
//     short by the context count. Attribution only — the commit is still
//     held and the shape is still named — and attribution is the whole
//     product of a refusal that tells an operator to go and read a line.
//   - A CONFIGURED MERGE DRIVER (17, ranger-base-ckfau): the remerge re-runs
//     the merge, so read in the repo it ran the repo's driver — executing
//     its command in the launcher, and re-merging the driver's own line to
//     itself so nothing read it. Both sources a driver is reached from.
//   - WHAT IS OUTSIDE THE REPO (18-20): the dir 17 reads in drops what the
//     REPO configures, and the launcher's own environment reached the
//     remerge anyway — through global and system config and the attribute
//     files they name (18, ranger-base-kwzh4), and through an ambient
//     GIT_COMMON_DIR, which hands git the repo's config and info/attributes
//     back and so undoes the dir itself (19, ranger-base-stb4m). 18 and 19
//     pin the doors their beads were filed about; 20 pins the SUPPLY, one
//     subtest per variable in credentialReadEnv a test can drive, because
//     every subtest of 18 turned out to be held by the call site's
//     attributes pin rather than by the environment it sets
//     (ranger-base-jgu5r). None of the three can run in parallel: all drive
//     the gate's environment with t.Setenv.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// EVERY PLANT BELOW IS COMPOSED AND NEVER WRITTEN, which is this file's one
// structural rule and arm 8 is its witness. A test for a credential scanner
// whose fixtures are spelled out in its source is a file nobody can edit
// again: the gate reads ADDED lines, so the next commit that touches such a
// file adds its planted positives and is refused by the scanner it is
// testing. The pieces here match nothing where they are written and match at
// run time, and arm 8 asserts both halves.
//
// The same rule is why no name here holds `token`, `secret`, `key` or
// `password` in front of an `=`: that spelling IS the assigned-secret shape,
// so a well-named variable would plant a positive in this file's source by
// accident.
const (
	credLandName  = "ADMIN_PASSWORD"
	credLandValue = "Zq7Lm4Kt9Rb2Xc6Vn1Yw8Pe5"
)

// credLandPlants is one line per shape class this gate has to reach, each
// assembled from pieces. The names are the memoryCredShapes descriptions the
// refusal will quote, so an arm can say which shape it drove.
func credLandPlants() map[string]string {
	twenty := strings.Repeat("A", 20)
	return map[string]string{
		"an assigned secret":        credLandName + "=" + `"` + credLandValue + `"`,
		"a private key":             "-----BEGIN" + " RSA PRIVATE KEY" + "-----",
		"an AWS access key id":      "env: " + "AKIA" + "IOSFODNN7EXAMPLE",
		"a GitHub token":            "remote " + "ghp" + "_" + twenty,
		"a URL userinfo credential": "https://u" + ":" + strings.Repeat("s", 20) + "@h.example/r.git",
		"a vendor API key":          "pasted " + "sk-" + twenty,
	}
}

// credLandLine is the one plant the end-to-end arms use — the incident's own
// shape, an assigned secret.
func credLandLine() string { return credLandPlants()["an assigned secret"] }

// credLandTree is a repo, a session tree and nothing committed yet. The same
// shape constitutionLandTree has, without the constitution marker: this gate
// is a property of the LINES and of no repo.
func credLandTree(t *testing.T) (*App, string, *SessionTree) {
	t.Helper()
	a := wtApp(t)
	repo := wtRepo(t)
	tr, err := a.EnsureSessionTree(repo, "s-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	return a, repo, tr
}

// 1. THE FAST-FORWARD ARM — the arm ADR 0087's check does not run on, and the
// one the incident landed through. The base has not moved, so this is the
// plain `merge --ff-only` landing and the gate is the only thing between the
// branch and main.
func TestQACredentialLandRefusesOnTheFastForwardArm(t *testing.T) {
	t.Parallel()
	a, repo, tr := credLandTree(t)
	commitIn(t, tr.Path, "note.md", credLandLine()+"\n", "s-1: a note")

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if o.Merged {
		t.Fatalf("a branch adding a credential shape must not land: %+v", o)
	}
	for _, want := range []string{
		"an assigned secret", // which shape
		"at note.md:1",       // where to open it
		"ranger-base-ydtaz",  // why this gate exists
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
// split, so the branch is read before it is replayed. A gate below the split
// would rebase first and would miss the fast-forward arm entirely, which is
// the hole this whole change is about.
func TestQACredentialLandRefusesBeforeTheReplayAndOnThatArmToo(t *testing.T) {
	t.Parallel()
	a, repo, tr := credLandTree(t)
	commitIn(t, tr.Path, "note.md", credLandLine()+"\n", "s-1: a note")
	// The base moves under the session, which is what sends a landing down
	// the replay arm (ADR 0087 D2).
	commitIn(t, repo, "elsewhere.md", "main moved\n", "main: move on")
	was := mustGit(t, repo, "rev-parse", "HEAD")

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if o.Merged {
		t.Fatalf("a replayed branch adding a credential shape must not land either: %+v", o)
	}
	if o.Rebased {
		t.Errorf("the branch was replayed before it was read — this gate must sit above the arm split, or the unreplayed fast-forward is unguarded: %+v", o)
	}
	if now := mustGit(t, repo, "rev-parse", "HEAD"); now != was {
		t.Errorf("the base moved from %s to %s over a refused landing", was, now)
	}
}

// 3. THE VALUE NEVER TRAVELS. o.Reason is embedded verbatim in a merge-back
// bead by noteMergeBlocked and printed by every pass until the branch moves,
// and the bytes it is about are suspected of being a credential — so a
// refusal that quoted them would have published the thing it refused.
func TestQACredentialLandRefusalNeverEchoesTheValue(t *testing.T) {
	t.Parallel()
	for what, plant := range credLandPlants() {
		t.Run(what, func(t *testing.T) {
			a, _, tr := credLandTree(t)
			commitIn(t, tr.Path, "note.md", plant+"\n", "s-1: a note")
			o, err := MergeSessionWork(a, tr)
			if err != nil {
				t.Fatal(err)
			}
			if o.Merged {
				t.Fatalf("%s must not land: %+v", what, o)
			}
			if !strings.Contains(o.Reason, what) {
				t.Errorf("the reason does not name the shape %q, so a reader cannot tell what was found:\n%s", what, o.Reason)
			}
			// The whole planted line, and the value alone: neither may be in
			// the sentence. `credLandValue` is checked by name because it is
			// the one piece that stands for a real secret's bytes.
			for _, forbidden := range []string{plant, credLandValue} {
				if strings.Contains(o.Reason, forbidden) {
					t.Errorf("the reason echoes the matched bytes — a refusal that prints them has published the thing it refused into a terminal, a log and a bead:\n%s", o.Reason)
				}
			}
		})
	}
}

// 4. ADDED LINES AND NOT THE TREE. MEASURED 2026-12-26 over this tree: the
// shape table matches 107 lines in 30 tracked files, nearly all of them test
// fixtures whose subject IS a credential shape. A gate that read the tree
// would refuse every landing forever; a gate that reads the three-dot diff
// refuses the branch that ADDS one and nothing else.
func TestQACredentialLandReadsWhatTheBranchAddsAndNotTheTree(t *testing.T) {
	t.Parallel()
	a := wtApp(t)
	repo := wtRepo(t)
	// The shape is on the base before the session exists — a fixture that
	// has already been read and landed.
	commitIn(t, repo, "fixture.md", credLandLine()+"\n", "main: a planted fixture")
	tr, err := a.EnsureSessionTree(repo, "s-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	commitIn(t, tr.Path, "work.md", "ordinary\n", "s-1: ordinary work")

	o, err := MergeSessionWork(a, tr)
	if err != nil || !o.Merged {
		t.Fatalf("a branch that adds no shape must land over a base that already holds one: %+v %v", o, err)
	}
}

// 5. AN ADDED LINE THAT RENDERS AS A DIFF HEADER IS CONTENT. A unified diff
// renders an added line by prepending `+`, so a line beginning `++ ` arrives
// at the reader as `+++ …` — and taking that for the header half meant the
// one line carrying the credential was the one line never scanned
// (ranger-base-txd57, fixed at firstCredShapeInDiff). Asserted here end to
// end because this gate is the one that must not miss it, and because the
// incident's own diff carried exactly that shape: `+++ b/note.md`.
func TestQACredentialLandJudgesAnAddedLineThatRendersAsADiffHeader(t *testing.T) {
	t.Parallel()
	a, _, tr := credLandTree(t)
	commitIn(t, tr.Path, "note.md", "++ "+credLandLine()+"\n", "s-1: a note")

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if o.Merged {
		t.Fatalf("an added line that renders as `+++ ` is content and must be read: %+v", o)
	}
	if !strings.Contains(o.Reason, "at note.md:1") {
		t.Errorf("the refusal does not attribute the line to note.md:1:\n%s", o.Reason)
	}
}

// 6. THE NEGATIVE CONTROL, without which every arm above passes over a gate
// that refuses everything. Ordinary work lands, including prose that says the
// WORDS — memoryCredShapes needs a credential-shaped VALUE and not just the
// word, which is the property that keeps this off the prose this repo is
// mostly made of.
func TestQACredentialLandPassesOrdinaryWork(t *testing.T) {
	t.Parallel()
	for _, body := range []string{
		"the fix\n",
		"PASSWORD is the word and no value follows it\n",
		"export GH_TOKEN=\"$GH_TOKEN\"\n",
		"see secrets/<name>.env for the harness credential\n",
	} {
		t.Run(strings.SplitN(body, " ", 2)[0], func(t *testing.T) {
			a, repo, tr := credLandTree(t)
			commitIn(t, tr.Path, "work.md", body, "s-1: ordinary work")
			o, err := MergeSessionWork(a, tr)
			if err != nil || !o.Merged {
				t.Fatalf("ordinary work must land: %+v %v", o, err)
			}
			if _, err := os.Stat(filepath.Join(repo, "work.md")); err != nil {
				t.Errorf("work.md did not reach the main checkout: %v", err)
			}
		})
	}
}

// 7. NOTHING LANDS ON AN UNREAD DIFF — constitutionOnBranch's rule one gate
// up, and the credential class is the last one to make an exception for.
// Driven by calling the gate rather than through MergeSessionWork, for the
// reason the constitution case gives for its own twin: every way to break
// that one diff also breaks a gate above it, and the sentence is the same
// sentence.
func TestQACredentialLandRefusesWhenGitWillNotProduceTheDiff(t *testing.T) {
	t.Parallel()
	_, _, tr := credLandTree(t)
	commitIn(t, tr.Path, "note.md", "the work\n", "s-1: the work")
	// A base that names no commit: git has nothing to diff against, which is
	// an answer about git and never about the branch. On a COPY, so nothing
	// here edits the tree record the fixture's other readers hold.
	broken := *tr
	broken.Base = "refs/heads/no-such-base"

	what, _, _, _, err := credentialOnBranch(&broken, refSHA(broken.Repo, broken.Branch))
	if err == nil {
		t.Fatalf("an unreadable diff read as an answer (what=%q) — a gate that reads its own silence as green is the one failure this class cannot have", what)
	}
	said := credentialDiffRefusal(&broken, err)
	for _, want := range []string{"adds was never read", "nothing lands on an unread diff", broken.Branch} {
		if !strings.Contains(said, want) {
			t.Errorf("the refusal must carry %q, got:\n%s", want, said)
		}
	}
}

// 8. THIS CHANGE'S OWN SOURCES CARRY NO LINE THIS GATE WOULD REFUSE, so the
// commit that edits them is not refused by the thing they implement. The
// files are NAMED and read through a climb — one named file at a time, which
// is the tree-wide class's own negative case (landcheckplan_qa_test.go's
// lcpScript, and TestQAOneRepoRootHelperInTheTestPackage's fixture table) —
// so this is not an enumeration of the tree wearing a pin's clothes.
//
// And the other half, in the same arm because it is the same claim: every
// plant in this file DOES match at run time. Without it, a composition that
// quietly stopped matching would read as a scanner this file cannot trip,
// which is exactly what the first half asserts.
func TestQACredentialLandDoesNotTripOnItsOwnSources(t *testing.T) {
	t.Parallel()
	for what, plant := range credLandPlants() {
		if got, _ := firstCredShape([]string{plant}); got != what {
			t.Errorf("the %q plant matches %q at run time, want %q — a plant that stopped matching makes every arm above assert nothing", what, got, what)
		}
	}
	for _, rel := range []string{
		"credentialland.go",
		"credentialland_qa_test.go",
		"worktree.go",
		"pushcredential.go",
		"pushcredential_qa_test.go",
	} {
		b, err := os.ReadFile(rel)
		if err != nil {
			t.Skipf("%s is not in this checkout: %v", rel, err)
		}
		if what, n := firstCredShape(strings.Split(string(b), "\n")); what != "" {
			t.Errorf("%s:%d reads as %s, so the landing that edits this file is refused by the gate the file implements — compose the fixture out of pieces instead of writing it", rel, n, what)
		}
	}
}

// credLandBaseHolds reports whether the value is anywhere in the history the
// base's tip reaches — the place a fast-forward puts a branch's commits, and
// the thing the next push publishes.
func credLandBaseHolds(t *testing.T, repo, base string) bool {
	t.Helper()
	return strings.Contains(mustGit(t, repo, "log", "-p", base), credLandValue)
}

// 9. A LINE A LATER COMMIT TAKES BACK OUT IS STILL REFUSED
// (ranger-base-b2hcd). The net diff of base...tip holds no such line, but the
// fast-forward lands the commit that does, and `log -p` on the base reads it.
// MEASURED 2026-12-26 before this fix, both arms: Merged=true, Reason="", the
// value on the base. Overwriting the file and deleting it are the two ways a
// seat takes a line back out; the refusal must name the commit that ADDED
// it, because the file and line it names are that commit's and not the tip's.
func TestQACredentialLandReadsEveryCommitAndNotTheNetDiff(t *testing.T) {
	t.Parallel()
	for name, takeOut := range map[string]func(t *testing.T, dir string){
		"overwritten": func(t *testing.T, dir string) {
			commitIn(t, dir, "note.md", "nothing to see\n", "s-1: take it back out")
		},
		"deleted": func(t *testing.T, dir string) {
			mustGit(t, dir, "rm", "-q", "note.md")
			mustGit(t, dir, "commit", "-q", "-m", "s-1: delete it", "--", "note.md")
		},
	} {
		t.Run(name, func(t *testing.T) {
			a, repo, tr := credLandTree(t)
			commitIn(t, tr.Path, "note.md", credLandLine()+"\n", "s-1: a note")
			carrying := strings.TrimSpace(mustGit(t, tr.Path, "rev-parse", "HEAD"))
			takeOut(t, tr.Path)

			o, err := MergeSessionWork(a, tr)
			if err != nil {
				t.Fatal(err)
			}
			if o.Merged {
				t.Fatalf("a commit carrying a credential shape landed because a later commit removed the line: %+v", o)
			}
			if credLandBaseHolds(t, repo, "main") {
				t.Errorf("the value is reachable from main after a refused landing")
			}
			for _, want := range []string{short(carrying), "at note.md:1", "an assigned secret"} {
				if !strings.Contains(o.Reason, want) {
					t.Errorf("the reason must carry %q (the carrying commit, where, which shape), got:\n%s", want, o.Reason)
				}
			}
		})
	}
}

// 10. THE REFUSAL'S OWN REMEDY IS NOT THE BYPASS (ranger-base-b2hcd). The
// first branch of the sentence said "take it out of <branch> and let the
// next pass land it", and a seat that did that with a new commit landed the
// carrying commit on the next pass. Now: the sentence says rotate and
// REWRITE, the new-commit route is refused again, and the rewrite the
// sentence prescribes lands with nothing of the value on the base.
func TestQACredentialLandRefusalsRemedyIsARewriteAndItLands(t *testing.T) {
	t.Parallel()
	a, repo, tr := credLandTree(t)
	base := strings.TrimSpace(mustGit(t, tr.Path, "rev-parse", "HEAD"))
	commitIn(t, tr.Path, "note.md", credLandLine()+"\n", "s-1: a note")

	o1, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if o1.Merged {
		t.Fatalf("pass 1 must refuse: %+v", o1)
	}
	for _, want := range []string{"rotate", "rewrite " + tr.Branch, "every commit is read"} {
		if !strings.Contains(o1.Reason, want) {
			t.Errorf("the remedy must carry %q, got:\n%s", want, o1.Reason)
		}
	}
	if strings.Contains(o1.Reason, "take it out of") {
		t.Errorf("the remedy still prescribes taking the line out, which a new commit does without taking it off the branch:\n%s", o1.Reason)
	}

	// The old remedy, followed literally: a new commit removing the line.
	commitIn(t, tr.Path, "note.md", "nothing to see\n", "s-1: take out the line the gate named")
	o2, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if o2.Merged || credLandBaseHolds(t, repo, "main") {
		t.Fatalf("a new commit removing the line landed the commit carrying it: %+v", o2)
	}

	// The remedy as it reads now: rewrite the branch so no commit carries it.
	mustGit(t, tr.Path, "reset", "-q", "--hard", base)
	commitIn(t, tr.Path, "note.md", "the note, with the secret read from the environment\n", "s-1: a note")
	o3, err := MergeSessionWork(a, tr)
	if err != nil || !o3.Merged {
		t.Fatalf("the rewritten branch must land: %+v %v", o3, err)
	}
	if credLandBaseHolds(t, repo, "main") {
		t.Errorf("the value is reachable from main after the rewrite landed")
	}
}

// credLandMerge makes a merge commit of `parents` on the session branch
// whose tree is the first parent's plus each named path checked out of the
// later parents, plus `extra` written on top — commit-tree, for the reason
// ciMergeChain gives (no unqualified commit), and the only way to spell a
// merge that adds lines of its own without a conflict to resolve.
func credLandMerge(t *testing.T, dir string, take map[string]string, extra map[string]string, parents ...string) string {
	t.Helper()
	for path, from := range take {
		mustGit(t, dir, "checkout", from, "--", path)
	}
	for path, body := range extra {
		write(t, filepath.Join(dir, path), body)
		mustGit(t, dir, "add", "--", path)
	}
	tree := strings.TrimSpace(mustGit(t, dir, "write-tree"))
	args := []string{"commit-tree", tree, "-m", "s-1: merge"}
	for _, p := range parents {
		args = append(args, "-p", p)
	}
	m := strings.TrimSpace(mustGit(t, dir, args...))
	mustGit(t, dir, "reset", "-q", "--hard", m)
	return m
}

// credLandSide is a commit on its own branch off `from`, adding one file,
// with the session tree's HEAD put back where it was.
func credLandSide(t *testing.T, dir, from, path, body string) string {
	t.Helper()
	was := strings.TrimSpace(mustGit(t, dir, "rev-parse", "HEAD"))
	mustGit(t, dir, "checkout", "-q", "--detach", from)
	commitIn(t, dir, path, body, "s-1: side "+path)
	side := strings.TrimSpace(mustGit(t, dir, "rev-parse", "HEAD"))
	mustGit(t, dir, "checkout", "-q", "--detach", was)
	return side
}

// 11. A MERGE IS READ AS WHAT THE MERGE ITSELF ADDS. A plain `log -p` shows
// a merge no diff at all, so a line a merge introduces — a conflict
// resolution, or an "evil" merge — would be read by nothing; and reading a
// merge against its first parent would re-read every line of main a seat
// merged in, refusing every branch that ever merged a planted fixture. Both
// halves, in one arm, because each alone passes over the other mistake.
func TestQACredentialLandReadsWhatAMergeItselfAdds(t *testing.T) {
	t.Parallel()
	t.Run("a line the merge adds is refused", func(t *testing.T) {
		a, _, tr := credLandTree(t)
		base := strings.TrimSpace(mustGit(t, tr.Path, "rev-parse", "HEAD"))
		commitIn(t, tr.Path, "a.md", "a\n", "s-1: a")
		first := strings.TrimSpace(mustGit(t, tr.Path, "rev-parse", "HEAD"))
		side := credLandSide(t, tr.Path, base, "b.md", "b\n")
		m := credLandMerge(t, tr.Path, map[string]string{"b.md": side},
			map[string]string{"note.md": credLandLine() + "\n"}, first, side)
		mustGit(t, tr.Path, "update-ref", "refs/heads/"+tr.Branch, m)

		o, err := MergeSessionWork(a, tr)
		if err != nil {
			t.Fatal(err)
		}
		if o.Merged {
			t.Fatalf("a merge adding a credential shape of its own landed: %+v", o)
		}
		if !strings.Contains(o.Reason, short(m)) {
			t.Errorf("the refusal must name the merge that adds the line, %s:\n%s", short(m), o.Reason)
		}
	})
	t.Run("a fixture the base already holds, merged in, lands", func(t *testing.T) {
		a, repo, tr := credLandTree(t)
		commitIn(t, tr.Path, "a.md", "a\n", "s-1: a")
		first := strings.TrimSpace(mustGit(t, tr.Path, "rev-parse", "HEAD"))
		// main moves on carrying a planted fixture, already read and landed.
		commitIn(t, repo, "fixture.md", credLandLine()+"\n", "main: a planted fixture")
		main := strings.TrimSpace(mustGit(t, repo, "rev-parse", "main"))
		m := credLandMerge(t, tr.Path, map[string]string{"fixture.md": main}, nil, first, main)
		mustGit(t, tr.Path, "update-ref", "refs/heads/"+tr.Branch, m)

		o, err := MergeSessionWork(a, tr)
		if err != nil || !o.Merged {
			t.Fatalf("a branch that merged in main's own fixture must land — the fixture is the base's, not the branch's: %+v %v", o, err)
		}
	})
}

// 12. AN OCTOPUS MERGE IS AN UNREAD DIFF. remerge is documented for
// two-parent merges, and git writes no diff of an octopus's own: whatever it
// adds would be read by nothing, so nothing lands — the credential gate's
// unread-diff sentence, not a green.
func TestQACredentialLandRefusesAnOctopusAsUnread(t *testing.T) {
	t.Parallel()
	a, _, tr := credLandTree(t)
	base := strings.TrimSpace(mustGit(t, tr.Path, "rev-parse", "HEAD"))
	commitIn(t, tr.Path, "a.md", "a\n", "s-1: a")
	first := strings.TrimSpace(mustGit(t, tr.Path, "rev-parse", "HEAD"))
	s1 := credLandSide(t, tr.Path, base, "b.md", "b\n")
	s2 := credLandSide(t, tr.Path, base, "c.md", "c\n")
	m := credLandMerge(t, tr.Path, map[string]string{"b.md": s1, "c.md": s2}, nil, first, s1, s2)
	mustGit(t, tr.Path, "update-ref", "refs/heads/"+tr.Branch, m)

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if o.Merged {
		t.Fatalf("an octopus merge landed through a gate that cannot read what it adds: %+v", o)
	}
	if !strings.Contains(o.Reason, "adds was never read") {
		t.Errorf("the refusal must be the unread-diff sentence, got:\n%s", o.Reason)
	}
}

// 13. A COMMIT REACHABLE ONLY THROUGH A MERGE'S SECOND PARENT IS READ
// (ranger-base-lj4o3). The range-traversal is what says second parents are
// walked at all, and nothing above said so: with `--first-parent` on
// credentialLog's argv every arm 1-12 stays green — `--diff-merges=remerge`
// still governs the merge's OWN diff, which is why :138-145's first-parent
// sentence does not cover this — while a side commit carrying a credential
// shape lands, because the only path from the tip to it runs through the
// merge's second parent and the merge itself adds nothing. That is
// ranger-base-ydtaz's own defect class back, silently. The fast-forward
// lands that commit, so the gate reads it.
//
// Arm 11 does not reach it: its first subtest puts the line in the MERGE and
// its second puts it on a commit the base already holds.
func TestQACredentialLandReadsACommitReachableOnlyThroughASecondParent(t *testing.T) {
	t.Parallel()
	a, repo, tr := credLandTree(t)
	base := strings.TrimSpace(mustGit(t, tr.Path, "rev-parse", "HEAD"))
	commitIn(t, tr.Path, "a.md", "a\n", "s-1: a")
	first := strings.TrimSpace(mustGit(t, tr.Path, "rev-parse", "HEAD"))
	// The side commit carries the line, and it is on no branch of the base.
	side := credLandSide(t, tr.Path, base, "note.md", credLandLine()+"\n")
	// A clean merge that adds nothing of its own: the remerge diff is empty,
	// so the merge commit itself is not what the gate can refuse.
	m := credLandMerge(t, tr.Path, map[string]string{"note.md": side}, nil, first, side)
	mustGit(t, tr.Path, "update-ref", "refs/heads/"+tr.Branch, m)

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if o.Merged {
		t.Fatalf("a commit carrying a credential shape landed because it is reachable only through a merge's second parent: %+v", o)
	}
	if credLandBaseHolds(t, repo, "main") {
		t.Errorf("the value is reachable from main after a refused landing")
	}
	for _, want := range []string{short(side), "at note.md:1", "an assigned secret"} {
		if !strings.Contains(o.Reason, want) {
			t.Errorf("the reason must carry %q (the side commit that carries it, where, which shape), got:\n%s", want, o.Reason)
		}
	}
}

// 14. A BASE THAT MOVED ON CARRYING SOMEBODY ELSE'S FIXTURE STILL LANDS
// (ranger-base-lj4o3). :131-137 says the two-dot RANGE is what keeps this
// gate off every landing once a credential-shaped fixture is on main, and no
// arm reached the case: with `base...tip` — a symmetric difference — every
// arm 1-12 stays green while a branch that adds nothing at all is refused
// over a base that moved on, so every landing in the instance is blocked by
// one fixture commit that is not any branch's to answer for. The opposite
// failure to arm 13 and just as unreadable from the outside.
//
// Arm 4 does not reach it: it plants the fixture BEFORE the session tree
// exists, so the fixture commit is reachable from the branch too and falls
// out of a symmetric difference either way. Arm 11's second subtest merges
// main in, which is the same thing.
func TestQACredentialLandLandsOverABaseThatMovedOnCarryingAFixture(t *testing.T) {
	t.Parallel()
	a, repo, tr := credLandTree(t)
	commitIn(t, tr.Path, "work.md", "ordinary\n", "s-1: ordinary work")
	// main moves on AFTER the branch was cut, and the branch never merges it.
	commitIn(t, repo, "fixture.md", credLandLine()+"\n", "main: a planted fixture")

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if !o.Merged {
		t.Errorf("a branch that adds no shape must land over a base that MOVED ON carrying one — this gate is refusing every landing over somebody else's fixture:\n%s", o.Reason)
	}
}

// 15. THE REFUSAL NAMES THE COMMIT THAT PUT THE LINE THERE
// (ranger-base-lj4o3). :183 claims `--reverse` buys exactly that, and no arm
// had TWO carrying commits, so nothing could tell oldest-first from
// newest-first: with `--reverse` dropped every arm 1-12 stays green while the
// refusal names the NEWEST carrier and that commit's file:line — sending a
// reader who has just been told to rotate and rewrite to the wrong commit.
func TestQACredentialLandNamesTheOldestCarrier(t *testing.T) {
	t.Parallel()
	a, _, tr := credLandTree(t)
	commitIn(t, tr.Path, "one.md", credLandLine()+"\n", "s-1: first carrier")
	first := strings.TrimSpace(mustGit(t, tr.Path, "rev-parse", "HEAD"))
	commitIn(t, tr.Path, "two.md", credLandLine()+"\n", "s-1: second carrier")
	second := strings.TrimSpace(mustGit(t, tr.Path, "rev-parse", "HEAD"))

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if o.Merged {
		t.Fatalf("two carrying commits landed: %+v", o)
	}
	if !strings.Contains(o.Reason, short(first)) {
		t.Errorf("the refusal must name the OLDEST carrier %s (one.md), got:\n%s", short(first), o.Reason)
	}
	if strings.Contains(o.Reason, short(second)) {
		t.Errorf("the refusal names the NEWEST carrier %s, so the commit it names is not the one that put the line there:\n%s", short(second), o.Reason)
	}
	if !strings.Contains(o.Reason, "at one.md:1") {
		t.Errorf("the refusal must point at one.md:1, the oldest carrier's own file and line, got:\n%s", o.Reason)
	}
}

// 16. THE REFUSAL'S LINE NUMBER IS THE NEW LINE NUMBER, IN A FILE THAT
// ALREADY HAD SOME (ranger-base-r20gf). `--unified=0` at the call site is the
// fourth load-bearing line of this reader and 1-15 all stayed green without
// it: every plant above is line 1 of a brand-new file, and a new file's diff
// carries no context at all, so nothing here ever drove the NEW-line counter
// past 1. Drop `--unified=0` and git emits three context lines before the
// hit; credShapesInDiff advances `n` on `+` lines only, so the refusal names
// a line three short of the one that carries the shape — and the operator it
// just told to rotate and rewrite opens prose, finds no credential, and has
// been handed a reason to disbelieve the hold.
//
// Same class as ranger-base-p70ug, which is why memoryDiff carries
// `--inter-hunk-context=0`: that flag only does anything UNDER `--unified=0`,
// so this arm is also what keeps it from becoming decorative here.
// MEASURED 2026-12-27, this box (Linux 7.2.15-1-omarchy, go1.27.3, git
// 2.56.0): `at notes.md:8` on HEAD, `at notes.md:5` with `--unified=0`
// dropped from credentialHitsInCommits' gitRaw call, and 142 tests over
// Cred|PushScan|PrePush|Memory in arm 2 green under that mutant.
func TestQACredentialLandNamesTheNewLineNumberInAFileThatAlreadyHadSome(t *testing.T) {
	t.Parallel()
	a, _, tr := credLandTree(t)
	// Seven committed lines FIRST, so the carrying commit's diff has
	// something to draw context from. One commit, so arm 9's subject — a
	// line a later commit takes back out — is not what this is measuring.
	const seven = "l1\nl2\nl3\nl4\nl5\nl6\nl7\n"
	commitIn(t, tr.Path, "notes.md", seven, "s-1: seven ordinary lines")
	commitIn(t, tr.Path, "notes.md", seven+credLandLine()+"\n", "s-1: and the line")

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if o.Merged {
		t.Fatalf("a branch carrying a credential shape landed: %+v", o)
	}
	if !strings.Contains(o.Reason, "at notes.md:8") {
		t.Errorf("the refusal must name notes.md:8, the NEW line number of the line that carries the shape, got:\n%s", o.Reason)
	}
	// The wrong answer this arm exists for, named so a future reader of a
	// red run knows which mutant they are looking at rather than guessing.
	if strings.Contains(o.Reason, "at notes.md:5") {
		t.Errorf("the refusal is short by the context line count, so the diff it read carried context: `--unified=0` is no longer reaching the log:\n%s", o.Reason)
	}
}

// 17. A MERGE DRIVER THE REPO CONFIGURES IS NOT RUN BY THE READ, AND WHAT IT
// ADDED IS READ (ranger-base-ckfau). The remerge that reads a merge re-runs
// the merge, so it ran in the repo it read and took that repo's drivers: a
// line a configured driver added re-merged to itself, read as nothing, and
// the driver's command ran inside the launcher on every landing. Both ways a
// driver is reached are driven, because they are separate sources and the
// first fix shape proposed (an empty attribute source) reaches neither:
// a `merge=<name>` in .git/info/attributes, and `merge.default` in config
// with no attribute anywhere. Each subtest asserts the fixture first — the
// driver ran when the seat merged and its line is in the merge's tree — so a
// green is never a fixture that planted nothing.
//
// MEASURED 2026-12-27, this box (Linux 7.2.15-1-omarchy, git 2.56.0): with
// credentialHitsInCommits' log run in the repo again (the pre-fix call
// `gitRaw(repo, credentialLog(...))`), both subtests red on both halves —
// the branch landed, the refusal named nothing, and the driver ran during
// the gate. The sources OUTSIDE the repo — the launcher's global and system
// config and its ambient GIT_* environment — are arm 18's, which cannot run
// in parallel.
func TestQACredentialLandReadsWhatAConfiguredMergeDriverAdded(t *testing.T) {
	t.Parallel()
	for _, how := range []string{"info/attributes", "merge.default"} {
		t.Run(how, func(t *testing.T) {
			t.Parallel()
			credLandDriverMergeIsRead(t, func(repo, driver string) {
				mustGit(t, repo, "config", "merge.planted.driver", driver+" %A %O %B")
				switch how {
				case "info/attributes":
					common := strings.TrimSpace(mustGit(t, repo, "rev-parse", "--path-format=absolute", "--git-common-dir"))
					write(t, filepath.Join(common, "info", "attributes"), "shared.md merge=planted\n")
				case "merge.default":
					mustGit(t, repo, "config", "merge.default", "planted")
				}
			})
		})
	}
}

// credLandDriverMergeIsRead is arms 17 and 18's one body: plant names a merge
// driver for shared.md however the arm reaches it, a seat merge runs it and
// carries its credential-shaped line, and the gate must refuse that merge
// naming shared.md without running the driver itself. The fixture is asserted
// first — the driver ran when the seat merged and its line is in the merge's
// tree — so a green is never a fixture that planted nothing.
func credLandDriverMergeIsRead(t *testing.T, plant func(repo, driver string)) {
	t.Helper()
	a, repo, tr := credLandTree(t)
	scratch := t.TempDir()
	ran := filepath.Join(scratch, "ran.log")
	driver := filepath.Join(scratch, "driver.sh")
	// A text merge, then one line of its own: the line no parent
	// carries, composed at run time (this file's structural rule).
	body := "#!/bin/sh\necho ran >>'" + ran + "'\n" +
		"git merge-file \"$1\" \"$2\" \"$3\" || true\n" +
		"printf '%s\\n' '" + credLandLine() + "' >>\"$1\"\nexit 0\n"
	if err := WriteExecutable(driver, []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	plant(repo, driver)

	commitIn(t, tr.Path, "shared.md", "a\nb\nc\nd\ne\n", "s-1: shared")
	from := strings.TrimSpace(mustGit(t, tr.Path, "rev-parse", "HEAD"))
	commitIn(t, tr.Path, "shared.md", "A\nb\nc\nd\ne\n", "s-1: top")
	top := strings.TrimSpace(mustGit(t, tr.Path, "rev-parse", "HEAD"))
	side := credLandSide(t, tr.Path, from, "other.md", "o\n")
	mustGit(t, tr.Path, "checkout", "-q", "--detach", side)
	commitIn(t, tr.Path, "shared.md", "a\nb\nc\nd\nE\n", "s-1: bottom")
	side = strings.TrimSpace(mustGit(t, tr.Path, "rev-parse", "HEAD"))
	mustGit(t, tr.Path, "checkout", "-q", "--detach", top)
	mustGit(t, tr.Path, "merge", "-q", "--no-edit", side)
	m := strings.TrimSpace(mustGit(t, tr.Path, "rev-parse", "HEAD"))
	mustGit(t, tr.Path, "update-ref", "refs/heads/"+tr.Branch, m)

	if got, _ := os.ReadFile(ran); strings.Count(string(got), "ran") != 1 {
		t.Fatalf("fixture: the driver must have run once when the seat merged, ran %q", got)
	}
	if tree := mustGit(t, tr.Path, "show", m+":shared.md"); !strings.Contains(tree, credLandLine()) {
		t.Fatalf("fixture: the merge's tree must carry the driver's line, got:\n%s", tree)
	}
	if err := os.Remove(ran); err != nil {
		t.Fatal(err)
	}

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if o.Merged {
		t.Errorf("a merge whose credential-shaped line came from a configured driver landed: %+v", o)
	}
	if !strings.Contains(o.Reason, short(m)) || !strings.Contains(o.Reason, "shared.md") {
		t.Errorf("the refusal must name the merge %s and shared.md:\n%s", short(m), o.Reason)
	}
	if _, err := os.Stat(ran); err == nil {
		t.Errorf("the launcher ran the merge driver while it read the branch")
	}
}

// 18. NOTHING OUTSIDE THE REPO REACHES THE READ EITHER (ranger-base-kwzh4).
// Arm 17's isolated git dir drops what the REPO configures; the launcher's
// own global config, and whatever GIT_* it or the pre-push hook inherited,
// still reached the remerge until the read set its own environment. Driven
// through the gate's environment (GIT_CONFIG_GLOBAL and XDG_CONFIG_HOME
// naming files this test writes) rather than by writing the shared $HOME.
// Three doors:
//
//   - driver: a global merge.<name>.driver plus a global core.attributesFile
//     naming it for shared.md — arm 17's assertions, driver not run.
//   - -diff/core.attributesFile: a global core.attributesFile saying
//     `note.md -diff`, so the log read a credential-shaped line as
//     `Binary files … differ`.
//   - -diff/XDG default: the same line in $XDG_CONFIG_HOME/git/attributes,
//     which git reads with NO config naming it — the door the call site's
//     `-c core.attributesFile=/dev/null` shuts, and the environment does not.
//
// NOT PARALLEL, and that is the price of the venue: t.Setenv panics under
// t.Parallel, and an environment variable is process-wide, so this test runs
// in the sequential phase while no parallel test is running. It is a
// top-level test of its own rather than arm 17's third subtest for that
// reason (arm 17's parent is parallel).
//
// MEASURED 2026-12-27, this box (Linux 7.2.15-1-omarchy, git 2.56.0): with
// credentialReadEnv's supply and the call site's core.attributesFile pin
// removed (afeae305's call), driver reds on all three assertions and both
// -diff subtests land the branch; with the supply kept and only the pin
// removed, -diff/XDG default alone lands it.
//
// WHICH IS TO SAY: WHAT HOLDS ALL THREE IS THE `-c` FLAG, NOT THE
// ENVIRONMENT (ranger-base-jgu5r). Both routes under test here arrive at
// git's GLOBAL attributes file, and the call site pins that file to
// /dev/null on the command line, so with GIT_CONFIG_GLOBAL dropped from
// credentialReadEnv and everything else kept, nothing in this arm reds. This
// arm is a pin on the attributes door and names the environment only as how
// it reaches it; arm 20 is the pin on the environment.
func TestQACredentialLandShutsOutTheLaunchersGlobalGitConfig(t *testing.T) {
	t.Run("driver", func(t *testing.T) {
		credLandDriverMergeIsRead(t, func(_, driver string) {
			dir := t.TempDir()
			attrs := filepath.Join(dir, "attributes")
			write(t, attrs, "shared.md merge=planted\n")
			cfg := filepath.Join(dir, "config")
			write(t, cfg, "[merge \"planted\"]\n\tdriver = "+driver+" %A %O %B\n[core]\n\tattributesFile = "+attrs+"\n")
			t.Setenv("GIT_CONFIG_GLOBAL", cfg)
		})
	})
	for _, how := range []string{"core.attributesFile", "XDG default"} {
		t.Run("-diff/"+how, func(t *testing.T) {
			a, _, tr := credLandTree(t)
			dir := t.TempDir()
			cfg := filepath.Join(dir, "config")
			switch how {
			case "core.attributesFile":
				attrs := filepath.Join(dir, "attributes")
				write(t, attrs, "note.md -diff\n")
				write(t, cfg, "[core]\n\tattributesFile = "+attrs+"\n")
			case "XDG default":
				write(t, filepath.Join(dir, "git", "attributes"), "note.md -diff\n")
				write(t, cfg, "")
				t.Setenv("XDG_CONFIG_HOME", dir)
			}
			// Set in both cases, so no global config of the box's names an
			// attributes file of its own over the one under test.
			t.Setenv("GIT_CONFIG_GLOBAL", cfg)
			commitIn(t, tr.Path, "note.md", credLandLine()+"\n", "s-1: a note")
			if d := mustGit(t, tr.Path, "show", "--format=", "HEAD"); !strings.Contains(d, "Binary files") {
				t.Fatalf("fixture: the attributes file must make note.md read as binary, got:\n%s", d)
			}

			o, err := MergeSessionWork(a, tr)
			if err != nil {
				t.Fatal(err)
			}
			if o.Merged {
				t.Errorf("a credential-shaped line a global `-diff` attribute hid landed: %+v", o)
			}
			if !strings.Contains(o.Reason, "at note.md:1") {
				t.Errorf("the refusal must name note.md:1:\n%s", o.Reason)
			}
		})
	}
}

// 19. AN AMBIENT GIT_COMMON_DIR DOES NOT HAND THE READ THE REPO BACK
// (ranger-base-stb4m). Arm 17's isolated dir drops the repo's config and
// info/attributes; `--git-dir <iso>` overrides an ambient GIT_DIR, and
// nothing overrides an ambient GIT_COMMON_DIR — git takes config and
// info/attributes from the common dir, so one pointing at the repo returns
// exactly the two sources the dir was built to drop, and the gate reads the
// repo again under a different name. Two subtests, one per thing the
// variable costs, so a red says which came back:
//
//   - driver: `merge.planted.driver` in the repo's CONFIG, named for
//     shared.md from the repo's INFO/ATTRIBUTES — arm 17's assertions,
//     driver not run.
//   - -diff: `note.md -diff` in the repo's INFO/ATTRIBUTES alone, so the log
//     reads a credential-shaped line as `Binary files … differ`.
//
// The driver subtest needs BOTH halves and the attribute is why. A driver
// named by `merge.default` in the repo's config alone is shut whatever this
// variable says — the call site's `-c merge.default=text` is a command-line
// value and outranks any config file git reads, MEASURED under the mutant
// below, where that shape stayed green. No `-c` shuts info/attributes:
// `-c core.attributesFile=/dev/null` is the GLOBAL attributes file and a
// different source, and GIT_ATTR_SOURCE's empty tree is the work tree's. So
// the common dir's info/attributes is the one attribute source only this
// supply reaches, and `merge.<name>.driver` from the common dir's config is
// what it then selects.
//
// GIT_COMMON_DIR is set to the fixture repo's own common dir, which is also
// the session tree's (a linked worktree shares it), so the ambient value the
// arm plants is the one every other git in the fixture would have resolved
// for itself — the variable under test is the only thing it changes.
//
// NOT PARALLEL, for arm 18's reason: t.Setenv panics under t.Parallel and
// the environment is process-wide, so this runs in the sequential phase.
//
// MEASURED 2026-12-27, this box (Linux 7.2.15-1-omarchy, git 2.56.0): with
// credentialReadEnv's GIT_COMMON_DIR supply removed, both subtests red —
// driver on all three assertions (the branch landed, the refusal named
// nothing, and the driver ran inside the launcher) and -diff on both of its
// own. An earlier draft of driver named the driver by `merge.default` alone
// and stayed GREEN under that mutant, which is the paragraph above. The same
// variable over a bare iso dir: `foo.bar` absent and `+x` without it,
// REPOVALUE and `Binary files … differ` with it, absent and `+x` again with
// the supply put over it.
func TestQACredentialLandShutsOutAnAmbientGitCommonDir(t *testing.T) {
	t.Run("driver", func(t *testing.T) {
		credLandDriverMergeIsRead(t, func(repo, driver string) {
			mustGit(t, repo, "config", "merge.planted.driver", driver+" %A %O %B")
			common := credLandCommonDir(t, repo)
			write(t, filepath.Join(common, "info", "attributes"), "shared.md merge=planted\n")
			t.Setenv("GIT_COMMON_DIR", common)
		})
	})
	t.Run("-diff", func(t *testing.T) {
		a, repo, tr := credLandTree(t)
		common := credLandCommonDir(t, repo)
		write(t, filepath.Join(common, "info", "attributes"), "note.md -diff\n")
		t.Setenv("GIT_COMMON_DIR", common)
		commitIn(t, tr.Path, "note.md", credLandLine()+"\n", "s-1: a note")
		if d := mustGit(t, tr.Path, "show", "--format=", "HEAD"); !strings.Contains(d, "Binary files") {
			t.Fatalf("fixture: the attributes file must make note.md read as binary, got:\n%s", d)
		}

		o, err := MergeSessionWork(a, tr)
		if err != nil {
			t.Fatal(err)
		}
		if o.Merged {
			t.Errorf("a credential-shaped line a repo `-diff` attribute hid landed: %+v", o)
		}
		if !strings.Contains(o.Reason, "at note.md:1") {
			t.Errorf("the refusal must name note.md:1:\n%s", o.Reason)
		}
	})
}

// credLandCommonDir is repo's common git dir, absolute — what an ambient
// GIT_COMMON_DIR would name.
func credLandCommonDir(t *testing.T, repo string) string {
	t.Helper()
	return strings.TrimSpace(mustGit(t, repo, "rev-parse", "--path-format=absolute", "--git-common-dir"))
}

// 20. EVERY GUARD IN credentialReadEnv HAS ITS OWN SUBTEST, AND EACH ONE
// REDS ALONE (ranger-base-jgu5r, from verifying ranger-base-kwzh4's close).
// Arms 18 and 19 pin the two doors their beads were filed about; they do not
// pin the SUPPLY. Every subtest of 18 is held by the call site's `-c
// core.attributesFile=/dev/null` and not by the environment it sets, so
// `{"GIT_CONFIG_GLOBAL", os.DevNull}` could be deleted from credentialReadEnv
// and nothing in this file reddened. MEASURED 2026-12-27, this box, that one
// line removed and everything else kept: arms 17 and 18 run `ok` with all
// five of their subtests green, while this arm's GIT_CONFIG_GLOBAL subtest
// reds — a `[core] bigFileThreshold = 1` in the launcher user's global config
// lands a credential-shaped line unread. A pin narrower than the fix is what
// lets a later edit drop a guard under a green suite, which is the shape
// ranger-base-kwzh4 was itself filed about one layer down.
//
// ONE PAYLOAD FOR ALL FIVE, and it is why they can be a table:
// `core.bigFileThreshold = 1` makes git read note.md as `Binary files …
// differ`, so the log spells out no added line and the gate sees nothing. It
// needs no merge driver, no attributes file and no second config scope, so
// each subtest drives exactly ONE ambient source and the guard under test is
// the only thing between it and a landing. GIT_ATTR_SOURCE is the one
// exception — an attribute source is a tree, so its payload is a tree holding
// `note.md -diff`, which is the same `Binary files … differ` by the other
// route.
//
// WHAT IS NOT HERE, and why each is not a gap:
//
//   - GIT_ATTR_NOSYSTEM is PROBE-ONLY. It shuts /etc/gitattributes, which a
//     test cannot write, and git offers no environment override naming that
//     file the way GIT_CONFIG_SYSTEM names the system config. Nothing can red
//     when it is dropped, here or anywhere, and credentialReadEnv's comment
//     says so where it lists what is pinned.
//   - GIT_WORK_TREE is not load-bearing: the log does not consult the work
//     tree's .gitattributes (MEASURED under ranger-base-kwzh4, 1 added line
//     read with and without it). It is in the supply so the dir's own empty
//     work tree is the only one git can name, and a pin would assert nothing.
//   - GIT_OBJECT_DIRECTORY fails CLOSED. An ambient one replaces iso/objects,
//     so credentialReadDir's alternates file is never read and the ids
//     resolve to nothing: `fatal: bad object`, an error the gate returns.
//     There is no green for a subtest to catch.
//   - GIT_COMMON_DIR is arm 19's, with two subtests of its own.
//
// NOT PARALLEL, for arm 18's reason: t.Setenv panics under t.Parallel and an
// environment variable is process-wide, so this runs in the sequential phase.
// Its table is credLandSupplyGuards, at package level since ranger-base-eomk4
// so that arm 21 can census it against the supply — and that move took the
// t.Setenv calls out of this function's own body, where cmd/testparallel's
// call graph could see them, so the tool is told by hand in its serial map
// (a func value out of a var is a taint nothing static can follow).
//
// MEASURED 2026-12-27, this box (Linux 7.2.15-1-omarchy, git 2.56.0), each
// guard deleted from credentialReadEnv alone with the rest of the supply and
// both `-c` flags kept: its own subtest reds — the branch landed and the
// refusal named nothing — and the other four stay green. So a red here names
// the line that went missing.
func TestQACredentialLandShutsOutEveryAmbientSourceItsSupplyNames(t *testing.T) {
	for _, g := range credLandSupplyGuards {
		t.Run(g.guard, func(t *testing.T) {
			a, _, tr := credLandTree(t)
			g.plant(t, tr)
			commitIn(t, tr.Path, "note.md", credLandLine()+"\n", "s-1: a note")
			// The fixture first: the ambient source must really reach a
			// git that has not been given the supply, or a green here is a
			// payload that never applied.
			if d := mustGit(t, tr.Path, "show", "--format=", "HEAD"); !strings.Contains(d, "Binary files") {
				t.Fatalf("fixture: the source %s shuts must make note.md read as binary, got:\n%s", g.guard, d)
			}

			o, err := MergeSessionWork(a, tr)
			if err != nil {
				t.Fatal(err)
			}
			if o.Merged {
				t.Errorf("a credential-shaped line hidden through the source %s shuts landed: %+v", g.guard, o)
			}
			if !strings.Contains(o.Reason, "at note.md:1") {
				t.Errorf("the refusal must name note.md:1:\n%s", o.Reason)
			}
		})
	}
}

// credLandSupplyGuards is arm 20's table, hoisted out of the test so that arm
// 21 one function down can census it against the supply itself
// (ranger-base-eomk4). Each row is one variable of credentialReadEnv and the
// ambient source it shuts, planted alone.
var credLandSupplyGuards = []struct {
	guard string
	plant func(t *testing.T, tr *SessionTree)
}{
	{"GIT_CONFIG_NOSYSTEM", func(t *testing.T, _ *SessionTree) {
		t.Setenv("GIT_CONFIG_SYSTEM", credLandBinaryConfig(t))
	}},
	{"GIT_CONFIG_GLOBAL", func(t *testing.T, _ *SessionTree) {
		t.Setenv("GIT_CONFIG_GLOBAL", credLandBinaryConfig(t))
	}},
	{"GIT_CONFIG_COUNT", func(t *testing.T, _ *SessionTree) {
		t.Setenv("GIT_CONFIG_COUNT", "1")
		t.Setenv("GIT_CONFIG_KEY_0", credLandBinaryKey)
		t.Setenv("GIT_CONFIG_VALUE_0", "1")
	}},
	{"GIT_CONFIG_PARAMETERS", func(t *testing.T, _ *SessionTree) {
		t.Setenv("GIT_CONFIG_PARAMETERS", "'"+credLandBinaryKey+"'='1'")
	}},
	{"GIT_ATTR_SOURCE", func(t *testing.T, tr *SessionTree) {
		t.Setenv("GIT_ATTR_SOURCE", credLandAttrTree(t, tr.Path, "note.md -diff\n"))
	}},
}

// Arm 20's payload as a config key, in the two halves a config FILE needs
// spelled apart: over a threshold of one byte every file in the fixture is a
// big file, so git writes `Binary files … differ` for it and spells out no
// added line. Chosen because it is reachable from a config scope ALONE — no
// driver, no attributes file, no second scope — so a subtest that drives one
// source drives nothing else.
const (
	credLandBinarySection = "core"
	credLandBinaryName    = "bigFileThreshold"
	credLandBinaryKey     = credLandBinarySection + "." + credLandBinaryName
)

// credLandBinaryConfig is a git config file carrying that key and nothing
// else, and its path — what an ambient GIT_CONFIG_GLOBAL or GIT_CONFIG_SYSTEM
// names.
func credLandBinaryConfig(t *testing.T) string {
	t.Helper()
	cfg := filepath.Join(t.TempDir(), "config")
	write(t, cfg, "["+credLandBinarySection+"]\n\t"+credLandBinaryName+" = 1\n")
	return cfg
}

// credLandAttrTree is a tree object holding one `.gitattributes` with body —
// what an ambient GIT_ATTR_SOURCE names — written into dir's own object
// store, which credentialReadDir's alternates file hands the gate, so the
// ambient value is one the gate's git can really resolve.
//
// Built with `write-tree` over the session tree's index and taken straight
// back out of it, so the fixture commits nothing, adds no line of its own to
// what the gate reads, and leaves the tree clean for the merge. The tree is
// left unreferenced and that is fine: nothing runs `gc` in a fixture repo
// that lives for one test, and the gate only has to be able to READ it.
func credLandAttrTree(t *testing.T, dir, body string) string {
	t.Helper()
	write(t, filepath.Join(dir, ".gitattributes"), body)
	mustGit(t, dir, "add", "--", ".gitattributes")
	tree := strings.TrimSpace(mustGit(t, dir, "write-tree"))
	mustGit(t, dir, "rm", "-q", "--cached", "--", ".gitattributes")
	if err := os.Remove(filepath.Join(dir, ".gitattributes")); err != nil {
		t.Fatal(err)
	}
	return tree
}

// 21. AND THE TABLE IS TOTAL (ranger-base-eomk4, from the verify of
// ranger-base-jgu5r). Arm 20 delivered what its finding asked for and every
// behavioural half of it re-measured: each of the five drivable guards deleted
// alone reds its OWN subtest and only its own, GIT_COMMON_DIR reds arm 19's
// two, and the three that survive are the probe-only and not-load-bearing
// claims measured rather than asserted. What is unheld is the TOTALITY. Arm 20
// is a hand-written list of five guard names and credentialReadEnv's comment a
// hand-written list of nine variables with their coverage status; nothing
// compared either to the function.
//
// MEASURED 2026-12-27 (linux 7.2.15-1-omarchy, git 2.56.0), a tenth variable
// inserted into the supply — `{"GIT_CEILING_DIRECTORIES", "/"}` at
// credentialland.go:431 and nothing else — `go test -tags posse_arm2
// ./internal/posse -run '^TestQACredentialLand'` read ok, 1.3s, and no pin in
// internal/treepins reads credentialReadEnv at all.
//
// WHY IT IS THE RECURRENCE AND NOT A WISH: this family has had a guard arrive
// unpinned three times. ranger-base-kwzh4 landed five of them in a batch with
// none of them its subject; ranger-base-stb4m's GIT_COMMON_DIR got arm 19
// BECAUSE it was the subject; ranger-base-jgu5r pinned the five. The next
// variable lands in exactly the condition the first five landed in.
//
// WHAT IT READS, and the supply is read by CALLING the function so that the
// subject is what ships and not a reading of its source:
//
//   - every variable credentialReadEnv returns is named by exactly one of the
//     two tables — a subtest of arm 20, or a priced row below saying why
//     nothing can red when that line goes;
//   - every row of either table is named by the supply, so a row whose
//     variable has gone reds too. A stale row is a hole nobody is reading any
//     more, which is wsaVariableCommandRegister's and twdTreepinsExcluded's
//     own shape;
//   - and every variable is named in credentialReadEnv's own doc comment,
//     which is the second copy this arm exists to keep honest: the comment is
//     where a reader goes to learn which lines are load-bearing, and a tenth
//     variable with nothing said about it is that list gone stale.
func TestQACredentialLandSupplyIsTotallyAccountedFor(t *testing.T) {
	t.Parallel()
	supply := credentialReadEnv(filepath.Join(t.TempDir(), "iso"))
	// THE CONTROL IS A FLOOR WELL UNDER TODAY'S READING, by the house rule
	// every derived census here follows: it is there to catch a reading that
	// stopped matching, not a bead that takes a variable out. A removal is the
	// stale-row arm's to name, and it names which one.
	if len(supply) < 6 {
		t.Fatalf("credentialReadEnv supplies %d variable(s), want at least 6 (9 on 2026-12-27) — this arm reads the tree through that list, and a supply it finds all but empty accounts for nothing", len(supply))
	}

	driven := map[string]bool{}
	for _, g := range credLandSupplyGuards {
		if driven[g.guard] {
			t.Errorf("credLandSupplyGuards names %s twice — arm 20's subtests are keyed by the guard, so the second row's plant is the only one that runs", g.guard)
		}
		driven[g.guard] = true
	}
	unpinned := map[string]string{}
	for _, r := range credLandUnpinnedSupply {
		if _, dup := unpinned[r.guard]; dup {
			t.Errorf("credLandUnpinnedSupply names %s twice", r.guard)
		}
		unpinned[r.guard] = r.why
	}

	// The doc comment, read from the source the supply is declared in.
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "credentialland.go", nil, parser.ParseComments)
	if err != nil {
		t.Fatalf("parse credentialland.go: %v", err)
	}
	doc := ""
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == "credentialReadEnv" && fd.Doc != nil {
			doc = fd.Doc.Text()
		}
	}
	if doc == "" {
		t.Fatal("credentialReadEnv carries no doc comment in credentialland.go — the per-variable account of what is pinned is what this arm holds to the function")
	}

	named := map[string]bool{}
	for _, v := range supply {
		named[v.Key] = true
		_, exempt := unpinned[v.Key]
		switch {
		case driven[v.Key] && exempt:
			t.Errorf("%s is both a subtest of arm 20 and a row of credLandUnpinnedSupply. One or the other: the register is for a line nothing can red when it goes, and a guard with a subtest reds its own", v.Key)
		case driven[v.Key] || exempt:
		default:
			t.Errorf("credentialReadEnv supplies %s and nothing accounts for it. Every variable in that list is either a subtest of arm 20 — one ambient source planted alone, which lands a credential-shaped line unread when the guard is deleted — or a row of credLandUnpinnedSupply saying why no test can red when it goes (probe-only, not load-bearing, fails closed, or another arm's). This family has had a guard arrive unpinned three times (ranger-base-kwzh4's batch of five, ranger-base-stb4m's GIT_COMMON_DIR, ranger-base-jgu5r's five), and a tenth line added to the supply is the fourth unless one of the two tables names it.", v.Key)
		}
		if !strings.Contains(doc, v.Key) {
			t.Errorf("credentialReadEnv supplies %s and its own doc comment does not name it. That comment is where a reader learns which lines of the supply are load-bearing and which are probe-only — a second copy of this arm's two tables, kept by hand — and a variable missing from it is that list gone stale with nothing to say so (ranger-base-eomk4).", v.Key)
		}
	}

	for _, g := range credLandSupplyGuards {
		if !named[g.guard] {
			t.Errorf("arm 20 drives a subtest for %s and credentialReadEnv no longer supplies it. A subtest whose guard has gone plants an ambient source nothing is shutting: delete the row, or follow the variable to wherever the supply spells it now", g.guard)
		}
	}
	for _, r := range credLandUnpinnedSupply {
		if !named[r.guard] {
			t.Errorf("credLandUnpinnedSupply row %s names a variable the supply no longer carries. A stale row is a hole nobody is reading any more: delete it, or follow the variable. Its reason was: %s", r.guard, r.why)
		}
	}
	t.Logf("%d variable(s) supplied, %d driven by arm 20, %d priced as unpinnable", len(supply), len(driven), len(unpinned))
}

// credLandUnpinnedSupply is the priced half of arm 21's account: the variables
// in credentialReadEnv that arm 20 does NOT drive, each with what was measured
// and why nothing can red when the line goes. It exists so the hole is named
// rather than silently covered — a variable in neither table reds arm 21, and a
// row naming nothing reds it too.
//
// Every reason here is credentialReadEnv's own, re-measured while grading arm
// 20 (ranger-base-eomk4): each of the three unpinnable lines deleted alone left
// the whole credential family green, which is the claim and not an oversight.
var credLandUnpinnedSupply = []struct{ guard, why string }{
	{
		guard: "GIT_ATTR_NOSYSTEM",
		why: "PROBE-ONLY. It shuts /etc/gitattributes, which a test cannot write, and git offers no " +
			"environment override naming that file the way GIT_CONFIG_SYSTEM names the system config. " +
			"Nothing can red when it is dropped, here or anywhere, and a reader should not take its " +
			"presence in a green suite as coverage.",
	},
	{
		guard: "GIT_WORK_TREE",
		why: "NOT LOAD-BEARING: the log does not consult the work tree's .gitattributes (MEASURED under " +
			"ranger-base-kwzh4, 1 added line read with and without it). It is in the supply so the dir's " +
			"own empty work tree is the only one git can name, and a pin would assert nothing.",
	},
	{
		guard: "GIT_OBJECT_DIRECTORY",
		why: "FAILS CLOSED. An ambient one replaces iso/objects, so credentialReadDir's alternates file is " +
			"never read and the ids resolve to nothing: `fatal: bad object`, an error the gate returns and " +
			"never a green. There is no green for a subtest to catch.",
	},
	{
		guard: "GIT_COMMON_DIR",
		why: "ARM 19's, with two subtests of its own (ranger-base-stb4m): `--git-dir <iso>` overrides an " +
			"ambient GIT_DIR and nothing overrides an ambient GIT_COMMON_DIR, so one pointing at the repo " +
			"hands the read back the two sources credentialReadDir built the dir to drop. Deleting the line " +
			"reds those two subtests, which is why it is not arm 20's.",
	},
}
