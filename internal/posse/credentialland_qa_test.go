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

import (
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

	what, _, _, err := credentialOnBranch(&broken, refSHA(broken.Repo, broken.Branch))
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
