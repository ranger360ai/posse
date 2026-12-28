//go:build posse_arm2

package posse

// QA pins for ranger-base-stb15 — the arm that can disagree with the declared
// list.
//
// THE DEFECT, and it is the residual of ranger-base-9asz6 rather than a bug.
// posse reaches a repo's hooks dir by two routes, a session LAUNCHED into it
// and the sweep over `beads_visibility:`, and both are scoped to a repo posse
// was TOLD about. Since 9asz6 the sweep's clean line says so. What nothing did
// was COMPARE either list against the repos crew seats actually commit in:
// MEASURED 2026-12-14 on one box, two clones carried neither hook, held 43
// crew worktrees between them, and had hooks dirs untouched since `git clone`
// — every seat having arrived by a `git worktree add` typed inside a session
// launched in another repo.
//
// WHAT EACH ARM IS FOR:
//   - THE WHOLE BEAD is the first pin: a clone no list names, reached only by
//     a linked worktree under a walked root, with no wall in it, reported by
//     name with the worktree quoted. Everything else holds its edges.
//   - ONE REPO, NOT THIRTY: the measured shape is a clone with dozens of crew
//     worktrees. A row per worktree is a report nobody reads.
//   - THE DECLARED SUBTRACTION and the WALLED-BUT-UNDECLARED row are the two
//     halves of "do not say it twice": the sweep above already judged one, and
//     the other is posse's other route working. Both are quiet here.
//   - THE SCOPE PINS are the second clause of the bead's DONE WHEN, and they
//     are the reason this arm may be incomplete at all: the roots and the
//     depth are named on the CLEAN path too, and an unwalkable root is named
//     rather than dropped. A coverage check whose own coverage is unstated is
//     exactly what ranger-base-9asz6 was, one level up.
//   - THE KEY pin is the choice itself (candidate (a) over (b)): with no
//     `clone_roots:` the walk is the session worktree root alone, which on the
//     measured box named one unwalled clone and missed the other.
//   - THE TICKER pin is the cost gate: the identity sweep runs every 30s and
//     must not walk the box, and its empty result must not read as "nothing
//     found".

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// csFixture: a home declaring one repo, walled from this build's renderer,
// whose session worktree root is an empty directory of its own. Returns the
// app, the declared repo and the worktree root.
func csFixture(t *testing.T) (*App, string, string) {
	t.Helper()
	a, dirs := hwsFixture(t, map[string]string{"declared": VisibilityPrivate}, "declared")
	root, err := a.WorktreeRoot()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	return a, dirs["declared"], root
}

// csClone is a git repo with one commit — enough for `git worktree add`.
func csClone(t *testing.T, parent, name string) string {
	t.Helper()
	dir := hwsRepo(t, parent, name)
	if err := os.WriteFile(filepath.Join(dir, "README"), []byte(name+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	csGit(t, dir, "add", "README")
	csGit(t, dir, "commit", "-qm", "first")
	return dir
}

func csGit(t *testing.T, dir string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
}

// csTree cuts a linked worktree of clone at path — the one move every seat in
// the measured incident made, and the only way those clones were ever reached.
func csTree(t *testing.T, clone, path, branch string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	csGit(t, clone, "worktree", "add", "-q", "-b", branch, path)
}

// THE BEAD. A clone that is on no list, reached only by a worktree somebody
// cut under a walked root, holding none of posse's hooks. Before this arm the
// sweep's answer was a clean line about four other repos.
func TestCloneScanReportsAnUndeclaredCloneReachedOnlyByAWorktreeAdd(t *testing.T) {
	a, _, root := csFixture(t)
	outside := csClone(t, t.TempDir(), "outside")
	tree := filepath.Join(root, "outside", "seat-1")
	csTree(t, outside, tree, "seat-1")

	out, found := hwsReport(t, a, "pin")
	if !found {
		t.Fatalf("a clone with 1 crew worktree and no wall of ours was not reported as a finding:\n%s", out)
	}
	if !strings.Contains(out, AbbrevHome(outside)) {
		t.Fatalf("the report does not name the undeclared clone:\n%s", out)
	}
	if !strings.Contains(out, "no hook installed at all") {
		t.Fatalf("the clone's empty hooks dir was described as something else:\n%s", out)
	}
	// The worktree, quoted: HOW the seats got there is the half of this
	// finding a reader cannot guess from a repo path, and it is the half
	// that says why no launch ever installed anything.
	if !strings.Contains(out, AbbrevHome(tree)) {
		t.Fatalf("the report names the clone but not a working tree under the roots, so nothing says how a seat reaches it:\n%s", out)
	}
	if !strings.Contains(out, "outside config beads_visibility:") {
		t.Fatalf("the heading does not say these repos are outside the declared list:\n%s", out)
	}
}

// The measured shape is one clone with dozens of crew worktrees. They are one
// repo and one hooks dir, so they are one row.
func TestCloneScanCountsManyWorktreesOfOneCloneAsOneRepo(t *testing.T) {
	a, _, root := csFixture(t)
	outside := csClone(t, t.TempDir(), "outside")
	for _, n := range []string{"seat-1", "seat-2", "seat-3"} {
		csTree(t, outside, filepath.Join(root, "outside", n), n)
	}
	s := a.SweepHookWall()
	if len(s.Undeclared) != 1 {
		t.Fatalf("three worktrees of one clone made %d row(s), want 1: %+v", len(s.Undeclared), s.Undeclared)
	}
	if s.Undeclared[0].Trees != 3 {
		t.Fatalf("row counts %d working tree(s), want 3", s.Undeclared[0].Trees)
	}
	if out, _ := hwsReport(t, a, "pin"); !strings.Contains(out, "3 working tree(s)") {
		t.Fatalf("the row does not say how many trees are under the roots:\n%s", out)
	}
}

// A declared repo's worktrees are the ordinary case — every dispatched session
// cuts one — and the sweep above has already judged that repo. Saying it twice,
// once as a finding, would make this arm noise on every promote.
func TestCloneScanDoesNotReportADeclaredRepo(t *testing.T) {
	a, declared, root := csFixture(t)
	// The declared fixture repo has no commit, so give it one and cut a
	// session tree of it exactly where posse puts them.
	if err := os.WriteFile(filepath.Join(declared, "README"), []byte("x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	csGit(t, declared, "add", "README")
	// Path-limited, because this repo carries the fixture's own commit
	// guard and that hook refuses an unqualified commit.
	csGit(t, declared, "commit", "-qm", "first", "--", "README")
	csTree(t, declared, filepath.Join(root, filepath.Base(declared), "posse-seat"), "posse-seat")

	s := a.SweepHookWall()
	if len(s.Undeclared) != 0 {
		t.Fatalf("a declared repo's own session worktree was reported as undeclared: %+v", s.Undeclared)
	}
	out, found := hwsReport(t, a, "pin")
	if found {
		t.Fatalf("a fresh declared wall reported a finding:\n%s", out)
	}
	if !strings.Contains(out, "no repo outside config beads_visibility:") {
		t.Fatalf("the clean line of this arm is missing:\n%s", out)
	}
}

// An undeclared repo that DOES carry the wall is posse's other route working:
// a session was launched into it. Counted — the denominator is what says the
// arm looked — and not given a row, because the row that earns a reader's time
// is the one with no wall in it.
func TestCloneScanCountsButDoesNotListAnUndeclaredRepoThatCarriesTheWall(t *testing.T) {
	a, _, root := csFixture(t)
	walled := csClone(t, t.TempDir(), "walled")
	bare := csClone(t, t.TempDir(), "bare")
	csTree(t, walled, filepath.Join(root, "walled", "seat-1"), "seat-1")
	csTree(t, bare, filepath.Join(root, "bare", "seat-1"), "seat-1")
	if _, _, _, err := a.InstallCommitGuardHook(walled); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallPrePushHook(walled); err != nil {
		t.Fatal(err)
	}

	s := a.SweepHookWall()
	if len(s.Undeclared) != 2 || s.Unwalled != 1 {
		t.Fatalf("undeclared=%d unwalled=%d, want 2/1 — one of the two carries this build's render", len(s.Undeclared), s.Unwalled)
	}
	out, _ := hwsReport(t, a, "pin")
	if !strings.Contains(out, "2 repo(s) outside config beads_visibility:") || !strings.Contains(out, "1 carrying no wall of ours") {
		t.Fatalf("the heading does not separate the found from the unwalled:\n%s", out)
	}
	if !strings.Contains(out, AbbrevHome(bare)) {
		t.Fatalf("the unwalled clone has no row:\n%s", out)
	}
	if strings.Contains(out, AbbrevHome(walled)+" —") {
		t.Fatalf("a repo carrying this build's render was given a row anyway:\n%s", out)
	}
}

// THE SCOPE, on the CLEAN path. This arm is a coverage check, and a coverage
// check whose own coverage is unstated is the thing it was built to catch —
// one level up, that is exactly what ranger-base-9asz6 was. So the roots, the
// depth and the residual are printed when it finds nothing at all.
func TestCloneScanCleanLineNamesItsRootsItsDepthAndItsBlindSpot(t *testing.T) {
	a, _, root := csFixture(t)
	out, found := hwsReport(t, a, "pin")
	if found {
		t.Fatalf("an empty worktree root produced a finding:\n%s", out)
	}
	if !strings.Contains(out, AbbrevHome(root)) || !strings.Contains(out, "the session worktree root") {
		t.Fatalf("the arm does not name the root it walked, so a reader cannot tell what it could see:\n%s", out)
	}
	if !strings.Contains(out, "depth 3") {
		t.Fatalf("the arm does not name its depth, and a tree deeper than that is a shortfall nobody can deduce:\n%s", out)
	}
	// NARROWED BY ADR 0092 D10.4 (ranger-base-aabw9), and the fragment moved
	// with it. "A clone with no working tree under a walked root is seen by
	// nothing here" was this arm's own blind spot and stopped being the
	// report's: such a clone IS read when one of its own hooks has called
	// this binary (hookfresh.go sweepSighted). What the clean line must still
	// carry is the residual of all THREE sources, which is the sentence
	// hookWallResidual renders — so the claim is unchanged in kind and the
	// pin is on the narrower sentence.
	if !strings.Contains(out, "read by NONE of the three sources only when all of these hold at once") {
		t.Fatalf("the arm states a coverage claim without its residual — the whole of ranger-base-stb15's DONE WHEN, narrowed by ADR 0092 D10.4:\n%s", out)
	}
	if !strings.Contains(out, "no working tree under a walked root") {
		t.Fatalf("the residual no longer names this arm's own half of it — a reader cannot tell what adding a root would buy:\n%s", out)
	}
	if !strings.Contains(out, "clone_roots:") {
		t.Fatalf("the residual names no way to narrow it:\n%s", out)
	}
	// THE TWO EXCLUSIONS, beside the depth (ranger-base-vtkv6). The depth
	// was not the only thing the walk refuses to go past: a dot-prefixed
	// directory entry is not entered and a symlink to a directory is not
	// followed, both deliberate and both stated only in clonescan.go's
	// descent comment, which a reader of this report never sees. The
	// behaviour half — that a working tree behind either really is missed
	// while a plain one beside it is found — is the arm below this one.
	if !strings.Contains(out, "not entering a dot-prefixed directory entry") {
		t.Fatalf("the scope does not name the dot-prefixed entries it skips, so the residual reads as \"a working tree under a walked root is what it takes to be seen\":\n%s", out)
	}
	if !strings.Contains(out, "not following a symlink to a directory") {
		t.Fatalf("the scope does not say it declines to follow a symlinked directory, which is the other half of the same silence:\n%s", out)
	}
	// THE THIRD, and the residual of that fix (ranger-base-5a9m3). The
	// descent STOPS at a working tree, so a clone whose own tree is inside
	// another clone's tree has exactly what the residual says it takes to be
	// seen and is seen by nothing — the same sentence, the same misreading,
	// a third class. The behaviour half is the two arms below this one.
	if !strings.Contains(out, "stopping the descent at a working tree") {
		t.Fatalf("the scope does not say the descent stops at a working tree, so a clone nested under one reads as covered by the residual:\n%s", out)
	}
	// And what that stop COSTS, which is the half a reader cannot deduce
	// from the stop alone: a root the operator spells as a checkout is
	// reported as walked and its whole subtree is unseen.
	if !strings.Contains(out, "under a root that is itself a checkout, is not reached") {
		t.Fatalf("the scope names the stop but not what it costs when a walked root IS a working tree:\n%s", out)
	}
}

// THE EXCLUSIONS, measured rather than asserted, and on the FINDING path —
// which is where a reader of a real box arrives. THREE working trees that a
// plain reading of the residual says should be seen are not seen: one under a
// dot-prefixed directory, one behind a symlinked directory, and one inside
// another clone's working tree (ranger-base-5a9m3), all at a depth the walk
// reaches. The CONTROL is the plainly-placed clone in the same walk, and it
// is what says the misses are these three exclusions and not the depth, the
// cap, or a broken fixture. For the third miss the control is also the tree
// that ENDS the descent, which is as tight as this class gets: the one row
// the report prints is the reason the row below it is absent.
//
// The test's NAME carries none of the three words on purpose: every t.TempDir
// path in the report is built from it, and the first run of this fixture was
// named …DotAndSymlink…, which made four spurious matches for assertions that
// read the rendered scope (MEASURED 2026-12-26). Every phrase asserted here
// carries a space for the same reason — a path cannot hold one.
func TestCloneScanMissesATreeBehindAnExcludedEntryAndItsScopeSaysWhichOnes(t *testing.T) {
	a, _, root := csFixture(t)

	// (1) behind a dot-prefixed directory, at depth 3 — which the walk
	// reaches, so the descent's own `strings.HasPrefix(e.Name(), ".")` arm
	// is the only reason this is missed.
	behindDot := csClone(t, t.TempDir(), "under-a-prefixed-dir")
	csTree(t, behindDot, filepath.Join(root, ".scratch", "under-a-prefixed-dir", "seat-1"), "seat-1")

	// (2) behind a symlink to a directory. The dirent's type is what
	// `e.IsDir()` reads, so this is false for the link and never followed.
	behindLink := csClone(t, t.TempDir(), "under-a-linked-dir")
	elsewhere := filepath.Join(t.TempDir(), "elsewhere")
	csTree(t, behindLink, filepath.Join(elsewhere, "under-a-linked-dir", "seat-1"), "seat-1")
	if err := os.Symlink(elsewhere, filepath.Join(root, "linked")); err != nil {
		t.Fatal(err)
	}

	// (3) THE CONTROL, same walk, same command.
	plain := csClone(t, t.TempDir(), "plain")
	plainTree := filepath.Join(root, "plain", "seat-1")
	csTree(t, plain, plainTree, "seat-1")

	// (4) INSIDE the control's own working tree (ranger-base-5a9m3). The
	// descent stops at the first directory holding a `.git` entry, so the
	// control is both the thing that proves the walk reached here and the
	// thing that ends it — the tightest control this class can have. A
	// plain reading of the residual puts this clone squarely in scope: its
	// working tree IS under a walked root.
	nested := csClone(t, t.TempDir(), "under-another-tree")
	csTree(t, nested, filepath.Join(plainTree, "vendor", "under-another-tree"), "seat-1")

	s := a.SweepHookWall()
	if s.Scan.Capped || len(s.Scan.Unreadable) != 0 {
		t.Fatalf("the fixture hit the cap or an unreadable directory, so a miss below would not be attributable: capped=%v unreadable=%v", s.Scan.Capped, s.Scan.Unreadable)
	}
	if len(s.Undeclared) != 1 {
		t.Fatalf("%d undeclared repo(s), want 1 — only the control is reachable: %+v", len(s.Undeclared), s.Undeclared)
	}
	if !samePath(s.Undeclared[0].Dir, plain) {
		t.Fatalf("the one repo found is %s, want the control %s — the fixture is not measuring what it says", s.Undeclared[0].Dir, plain)
	}

	out, found := hwsReport(t, a, "pin")
	if !found {
		t.Fatalf("the control produced no finding, so this pin is reading the clean path:\n%s", out)
	}
	for _, miss := range []string{behindDot, behindLink, nested} {
		if strings.Contains(out, AbbrevHome(miss)) {
			t.Fatalf("%s was reported after all — this fixture no longer measures the exclusion it is about:\n%s", miss, out)
		}
	}
	// And the scope says which classes those were, on this path too.
	if !strings.Contains(out, "not entering a dot-prefixed directory entry") {
		t.Fatalf("the finding footer does not name the dot-prefixed entries it skipped, and one of the two trees it skipped is behind one:\n%s", out)
	}
	if !strings.Contains(out, "not following a symlink to a directory") {
		t.Fatalf("the finding footer does not say it declined to follow a symlinked directory, and one of the two trees it skipped is behind one:\n%s", out)
	}
	if !strings.Contains(out, "stopping the descent at a working tree") {
		t.Fatalf("the finding footer does not say the descent stops at a working tree, and one of the three trees it skipped is inside the very tree this row reports:\n%s", out)
	}
}

// THE SHARPER HALF of that same stop (ranger-base-5a9m3), and the reason it
// gets an arm of its own rather than a fourth clone in the fixture above: the
// descent stops at a working tree, so when a `clone_roots:` entry IS one it
// stops before it starts. That is not one entry's worth of blindness but a
// whole subtree's, bought by how the operator spelled a root — and the roots
// line reports that root as walked either way, which is the part a reader
// cannot deduce from "depth 3". The CONTROL is the checkout itself, found in
// the same walk by the same command; the MISS is the clone buried under it,
// at a depth the walk reaches.
func TestCloneScanARootThatIsAWorkingTreeCostsItsSubtreeAndTheScopeSaysSo(t *testing.T) {
	a, _, _ := csFixture(t)

	// THE CONTROL: a clone one of whose worktrees is the configured root.
	// It is found, and the roots line names it as walked.
	owner := csClone(t, t.TempDir(), "owner")
	asARoot := filepath.Join(t.TempDir(), "asaroot")
	csTree(t, owner, asARoot, "seat-1")

	// THE MISS: a clone whose only worktree is under that root, two levels
	// down, so neither the depth nor the cap can explain its absence.
	buried := csClone(t, t.TempDir(), "buried")
	csTree(t, buried, filepath.Join(asARoot, "below", "buried"), "seat-1")

	cfg, err := os.ReadFile(a.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.ConfigPath, append(cfg, []byte("clone_roots:\n  - "+asARoot+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}

	s := a.SweepHookWall()
	if s.Scan.Capped || len(s.Scan.Unreadable) != 0 {
		t.Fatalf("the fixture hit the cap or an unreadable directory, so the miss below would not be attributable: capped=%v unreadable=%v", s.Scan.Capped, s.Scan.Unreadable)
	}
	if len(s.Undeclared) != 1 {
		t.Fatalf("%d undeclared repo(s), want 1 — only the root's own clone is reachable: %+v", len(s.Undeclared), s.Undeclared)
	}
	if !samePath(s.Undeclared[0].Dir, owner) {
		t.Fatalf("the one repo found is %s, want the control %s — the fixture is not measuring what it says", s.Undeclared[0].Dir, owner)
	}

	out, found := hwsReport(t, a, "pin")
	if !found {
		t.Fatalf("the control produced no finding, so this pin is reading the clean path:\n%s", out)
	}
	if strings.Contains(out, AbbrevHome(buried)) {
		t.Fatalf("%s WAS reported — the descent does not stop at a working tree after all, and this fixture no longer measures the exclusion it is about:\n%s", buried, out)
	}
	// The root IS named as walked. That is the claim the scope has to
	// qualify: without the clause below, a reader takes this line as
	// "everything under here was looked at".
	if !strings.Contains(out, AbbrevHome(asARoot)+" (config clone_roots:)") {
		t.Fatalf("the roots line does not report the configured root, so there is no claim here to qualify and this pin is measuring nothing:\n%s", out)
	}
	if !strings.Contains(out, "under a root that is itself a checkout, is not reached") {
		t.Fatalf("the scope reports that root as walked and never says its whole subtree went unseen:\n%s", out)
	}
}

// THE FOURTH CLASS (ranger-base-ds3m9), and the one the three pins above could
// not have caught: a `clone_roots:` entry NESTED inside an earlier root used to
// be recorded as "inside ~/X, already walked", and that claim was false by
// exactly this root's own depth. The descent's budget is counted from the OUTER
// root, so the named root's subtree is reached only as far as the outer root's
// REMAINING budget — and "already walked" is the one sentence on that line an
// operator acts on, so it says the edit bought nothing because the ground was
// covered. It bought nothing; the ground was not covered.
//
// THREE READINGS IN ONE WALK, which is what makes a miss attributable here:
// the CONTROL at depth 2 under the outer root is found, the MISS at depth 2
// below the NAMED root (depth 4 from the outer one) is not — and the
// COUNTERFACTUAL at the end plants the identical tree at the identical depth
// below a root that is NOT nested and watches it be found, which is what says
// the depth is the cause and not the fixture.
func TestCloneScanANestedRootsRowPricesTheDepthItCostAndNotZero(t *testing.T) {
	a, _, root := csFixture(t)

	// THE CONTROL: a clone the outer walk plainly does find.
	plain := csClone(t, t.TempDir(), "plain")
	csTree(t, plain, filepath.Join(root, "plain", "seat-1"), "seat-1")

	// THE NAMED ROOT, two levels inside the session worktree root — the
	// ordinary shape, `clone_roots:` with both a directory and something
	// under it, the second added precisely because depth was wanted there.
	named := filepath.Join(root, "a", "b")
	if err := os.MkdirAll(named, 0o755); err != nil {
		t.Fatal(err)
	}

	// THE MISS: a working tree two levels below the named root. Walked AS a
	// root, `named` reaches it with a level to spare; reached from the outer
	// root it is at depth 4 and the budget is 3.
	buried := csClone(t, t.TempDir(), "buried")
	csTree(t, buried, filepath.Join(named, "c", "d"), "seat-1")

	cfg, err := os.ReadFile(a.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.ConfigPath, append(cfg, []byte("clone_roots:\n  - "+named+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}

	s := a.SweepHookWall()
	if s.Scan.Capped || len(s.Scan.Unreadable) != 0 {
		t.Fatalf("the fixture hit the cap or an unreadable directory, so the miss below would not be attributable: capped=%v unreadable=%v", s.Scan.Capped, s.Scan.Unreadable)
	}
	if len(s.Undeclared) != 1 || !samePath(s.Undeclared[0].Dir, plain) {
		t.Fatalf("%d undeclared repo(s), want only the control %s — the fixture is not measuring what it says: %+v", len(s.Undeclared), plain, s.Undeclared)
	}

	out, found := hwsReport(t, a, "pin")
	if !found {
		t.Fatalf("the control produced no finding, so this pin is reading the clean path:\n%s", out)
	}
	if strings.Contains(out, AbbrevHome(buried)) {
		t.Fatalf("%s WAS reported — the outer root's budget reaches it after all, and this fixture no longer measures the shortfall it is about:\n%s", buried, out)
	}
	// THE RETIRED CLAIM, named exactly. A row that says this and nothing
	// about the cost is the bug, whatever else the line goes on to say.
	if strings.Contains(out, "already walked") {
		t.Fatalf("the nested root's row still claims the ground was covered, and the tree at %s says it was not:\n%s", AbbrevHome(buried), out)
	}
	// AND THE PRICE, both numbers, derived from the constant so that a change
	// to the depth budget reds this pin rather than silently re-prices it.
	for _, want := range []string{
		AbbrevHome(named) + " (config clone_roots:; NOT walked — inside ",
		fmt.Sprintf("this root sits %d level(s) below it", 2),
		fmt.Sprintf("leaving at most %d of the descent's %d levels for its own subtree", cloneScanMaxDepth-2, cloneScanMaxDepth),
		fmt.Sprintf("%d shallower than naming this root buys", 2),
	} {
		if !strings.Contains(out, want) {
			t.Fatalf("the nested root's row does not say %q, so a reader cannot tell what the skip cost:\n%s", want, out)
		}
	}

	// THE COUNTERFACTUAL: the same tree at the same depth below a root that
	// is not nested under anything. Found — so the depth from the OUTER root
	// is what decided above.
	b, _, _ := csFixture(t)
	standalone := filepath.Join(t.TempDir(), "standalone")
	free := csClone(t, t.TempDir(), "free")
	csTree(t, free, filepath.Join(standalone, "c", "d"), "seat-1")
	cfg2, err := os.ReadFile(b.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b.ConfigPath, append(cfg2, []byte("clone_roots:\n  - "+standalone+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	s2 := b.SweepHookWall()
	if len(s2.Undeclared) != 1 || !samePath(s2.Undeclared[0].Dir, free) {
		t.Fatalf("the counterfactual tree under a root NAMED at its own depth was not found, so this pin's two halves are not comparable: %+v", s2.Undeclared)
	}
}

// The two arithmetic branches the fixture above cannot reach, read straight off
// the reason builder: a root AT the depth budget, and one past it. Both are
// ordinary `clone_roots:` spellings — `~/src` beside `~/src/a/b/c` — and both
// used to read "already walked", which in the second case is a claim about a
// directory the descent never arrived at.
func TestCloneScanANestedRootPastTheDepthBudgetSaysNothingOfItWasWalked(t *testing.T) {
	t.Parallel()
	outer := t.TempDir()
	at := filepath.Join(append([]string{outer}, csDepthNames(cloneScanMaxDepth)...)...)
	past := filepath.Join(at, "one-more", "and-another")

	atRow := cloneScanNestedSkip(outer, at)
	if !strings.Contains(atRow, fmt.Sprintf("%d level(s) below it, which is the whole of the descent's depth %d", cloneScanMaxDepth, cloneScanMaxDepth)) ||
		!strings.Contains(atRow, "reaches this root and NOTHING under it") {
		t.Fatalf("a root exactly at the depth budget reads %q — the descent arrives there and enumerates nothing, and the row has to say so", atRow)
	}
	pastRow := cloneScanNestedSkip(outer, past)
	if !strings.Contains(pastRow, fmt.Sprintf("the descent from there stops at depth %d — %d level(s) above this root", cloneScanMaxDepth, 2)) ||
		!strings.Contains(pastRow, "nothing of it was walked at all") {
		t.Fatalf("a root BELOW the depth budget reads %q — the descent never reached it, so a row claiming it was walked is false outright", pastRow)
	}
	if strings.Contains(atRow, "already walked") || strings.Contains(pastRow, "already walked") {
		t.Fatalf("the retired claim is back in one of the arithmetic branches:\n  at:   %s\n  past: %s", atRow, pastRow)
	}
}

// csDepthNames is n directory components, so a fixture path's depth is the
// constant it is about rather than a hand-counted literal that a change to
// cloneScanMaxDepth would leave standing.
func csDepthNames(n int) []string {
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, fmt.Sprintf("d%d", i))
	}
	return out
}

// THE CHOICE ITSELF, candidate (a) over (b). With no key the walk is the
// session worktree root alone, which on the measured box named one unwalled
// clone and missed the other; the key is what closes that, and it is the
// operator's to set. A pin on both sides, because a key that changes nothing
// is the half-measure the bead refused.
func TestCloneScanConfigRootsExtendTheDefaultRoot(t *testing.T) {
	a, _, _ := csFixture(t)
	elsewhere := t.TempDir()
	hidden := csClone(t, elsewhere, "hidden")

	if s := a.SweepHookWall(); len(s.Undeclared) != 0 {
		t.Fatalf("a clone under no root was found anyway: %+v", s.Undeclared)
	}
	out, _ := hwsReport(t, a, "pin")
	if strings.Contains(out, AbbrevHome(hidden)) {
		t.Fatalf("a clone under no root was named:\n%s", out)
	}

	cfg, err := os.ReadFile(a.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.ConfigPath, append(cfg, []byte("clone_roots:\n  - "+elsewhere+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	s := a.SweepHookWall()
	if len(s.Undeclared) != 1 || s.Unwalled != 1 {
		t.Fatalf("with clone_roots: naming its parent, undeclared=%d unwalled=%d, want 1/1 — the key buys nothing", len(s.Undeclared), s.Unwalled)
	}
	out, found := hwsReport(t, a, "pin")
	if !found || !strings.Contains(out, AbbrevHome(hidden)) {
		t.Fatalf("the clone under the configured root is not reported:\n%s", out)
	}
	if !strings.Contains(out, "config clone_roots:") {
		t.Fatalf("the roots line does not say which root came from config:\n%s", out)
	}
}

// A root that cannot be walked is NAMED and not dropped. A dropped root is a
// root the reader believes was walked, which is this bead's own failure mode
// wearing a config error's clothes.
func TestCloneScanNamesARootItCouldNotWalk(t *testing.T) {
	a, _, _ := csFixture(t)
	gone := filepath.Join(t.TempDir(), "never-made")
	cfg, err := os.ReadFile(a.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.ConfigPath, append(cfg, []byte("clone_roots:\n  - "+gone+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	s := a.SweepHookWall()
	if n := len(s.Scan.Walked()); n != 1 {
		t.Fatalf("%d root(s) walked, want 1 — the absent one must not count as walked", n)
	}
	out, _ := hwsReport(t, a, "pin")
	if !strings.Contains(out, AbbrevHome(gone)) || !strings.Contains(out, "NOT walked") {
		t.Fatalf("an unwalkable root was dropped from the scope line instead of named:\n%s", out)
	}
}

// THE COST GATE. SweepHookWallIdentity is the governance row's reading and it
// ticks every 30s (ADR 0029 G12); a filesystem walk of an operator-named root
// on a 30s ticker is a price a reading may not charge. The flag is what keeps
// the skip from reading as "nothing found" — without it an empty Undeclared is
// two different facts.
func TestCloneScanIdentitySweepDoesNotWalkAndSaysSo(t *testing.T) {
	a, _, root := csFixture(t)
	outside := csClone(t, t.TempDir(), "outside")
	csTree(t, outside, filepath.Join(root, "outside", "seat-1"), "seat-1")

	id := a.SweepHookWallIdentity()
	if id.Scanned {
		t.Fatal("the identity sweep walked the box — that reading runs on a 30s ticker")
	}
	if id.Scan.Entries != 0 || len(id.Undeclared) != 0 {
		t.Fatalf("the identity sweep produced scan state anyway: entries=%d undeclared=%d", id.Scan.Entries, len(id.Undeclared))
	}
	// And the control: the same box, asked by the sweep that does look.
	if full := a.SweepHookWall(); !full.Scanned || len(full.Undeclared) != 1 {
		t.Fatalf("scanned=%v undeclared=%d — the gate above would pass over an arm that never works", full.Scanned, len(full.Undeclared))
	}
}

// Two roots that reach the same working tree count it once. A configured root
// that CONTAINS the session worktree root is the shape — `clone_roots:` naming
// a parent of it — and a tree counted twice turns the one number in this report
// a reader does arithmetic with into a function of how the roots were spelled.
func TestCloneScanCountsATreeOnceHoweverManyRootsReachIt(t *testing.T) {
	a, _, root := csFixture(t)
	outside := csClone(t, t.TempDir(), "outside")
	csTree(t, outside, filepath.Join(root, "outside", "seat-1"), "seat-1")

	cfg, err := os.ReadFile(a.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	// The parent of the session worktree root: every tree under that root
	// is under this one too.
	if err := os.WriteFile(a.ConfigPath, append(cfg, []byte("clone_roots:\n  - "+filepath.Dir(root)+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	s := a.SweepHookWall()
	if len(s.Undeclared) != 1 {
		t.Fatalf("overlapping roots made %d row(s), want 1: %+v", len(s.Undeclared), s.Undeclared)
	}
	if s.Undeclared[0].Trees != 1 {
		t.Fatalf("one working tree reached by two roots was counted %d time(s)", s.Undeclared[0].Trees)
	}
}

// A directory the walk could NOT open is a repo it cannot rule out, and the
// report says so. Without this, a seat whose cage does not reach a root — or
// any permission the uid does not have — reads exactly like a box with no
// clones on it, which is this bead's own failure one level down.
//
// Two halves, because they are reported in two places: a root that cannot be
// opened is named on its own row as NOT walked, and a directory below one is
// counted in the scope line.
func TestCloneScanNamesWhatItCouldNotRead(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root reads a 0000 directory, so this fixture cannot be built")
	}
	a, _, root := csFixture(t)
	shut := filepath.Join(root, "shut")
	if err := os.MkdirAll(shut, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(shut, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(shut, 0o755) })

	s := a.SweepHookWall()
	if len(s.Scan.Unreadable) != 1 {
		t.Fatalf("the walk recorded %d unreadable director(ies), want 1: %v", len(s.Scan.Unreadable), s.Scan.Unreadable)
	}
	out, _ := hwsReport(t, a, "pin")
	if !strings.Contains(out, "could NOT be read") || !strings.Contains(out, AbbrevHome(shut)) {
		t.Fatalf("a directory the walk could not open was swallowed — the report reads like a clean box:\n%s", out)
	}

	// And the ROOT itself, which is named rather than counted: a root that
	// cannot be opened bought nothing, and a reader must not believe it was
	// walked.
	closedRoot := filepath.Join(t.TempDir(), "closed")
	if err := os.MkdirAll(closedRoot, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(closedRoot, 0o755) })
	cfg, err := os.ReadFile(a.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(a.ConfigPath, append(cfg, []byte("clone_roots:\n  - "+closedRoot+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	s = a.SweepHookWall()
	if n := len(s.Scan.Walked()); n != 1 {
		t.Fatalf("%d root(s) walked, want 1 — a root that cannot be opened must not count as walked", n)
	}
	out, _ = hwsReport(t, a, "pin")
	if !strings.Contains(out, AbbrevHome(closedRoot)) || !strings.Contains(out, "NOT walked") {
		t.Fatalf("an unreadable root is not named as unwalked:\n%s", out)
	}
}

// The walk stops AT a working tree. Below one is the repo's own content, which
// holds no clone of anyone's and is the whole cost of walking a root at all.
func TestCloneScanDoesNotDescendIntoAWorkingTree(t *testing.T) {
	a, _, root := csFixture(t)
	outside := csClone(t, t.TempDir(), "outside")
	tree := filepath.Join(root, "outside", "seat-1")
	csTree(t, outside, tree, "seat-1")
	// A decoy repo INSIDE the working tree: a vendored checkout, a fixture,
	// anything. A walk that descends finds it and reports a second repo.
	csClone(t, tree, "vendored")

	s := a.SweepHookWall()
	if len(s.Undeclared) != 1 {
		t.Fatalf("the walk descended into a working tree and found %d repo(s), want 1: %+v", len(s.Undeclared), s.Undeclared)
	}
}

// ─── ranger-base-vupud: six arms the close shipped and nothing witnessed ────
//
// The close's eight mutants all reproduce RED un-combined (ranger-base-vupud,
// 2026-12-26). These are the arms its battery did not reach: each one below
// was MEASURED surviving the whole clone-scan selection AND a reader census of
// every test file naming ReportHookWall, SweepHookWall, .Undeclared, Unwalled,
// ScanClones or this arm's own strings — across arm 1, arm 2, arm 3 and
// internal/treepins, over a rig shown able to fail in both of the arms that
// hold hook-wall pins. Shipped behaviour is right in every one of them; what
// was missing is the witness.

// THE CAP. clonescan.go says of it: "Reaching it is reported
// (CloneScan.Capped), never swallowed: a partial walk that reads as a complete
// one is the bug this whole file exists about, one level down." Deleting the
// clause that prints it left every pin green, so the sentence was one no run
// tested. A root is an operator's string and `~` is a legal value for it, so
// this is the arm that fires on the box most likely to need it.
func TestCloneScanSaysSoWhenTheWalkStoppedAtItsEntryCap(t *testing.T) {
	a, _, root := csFixture(t)
	// Flat directories under the root: the walk counts a DIRENT before it
	// descends, so this is the cheapest shape that reaches the cap at all.
	// One OVER it, because the comparison is `>`.
	for i := 0; i <= cloneScanMaxEntries; i++ {
		if err := os.Mkdir(filepath.Join(root, fmt.Sprintf("d%05d", i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s := a.SweepHookWall()
	if !s.Scan.Capped {
		t.Fatalf("the walk examined %d entries over a cap of %d and did not record that it stopped", s.Scan.Entries, cloneScanMaxEntries)
	}
	out, _ := hwsReport(t, a, "pin")
	if !strings.Contains(out, "STOPPED at") || !strings.Contains(out, "partial") {
		t.Fatalf("a walk that hit its cap reads as a complete reading of the box:\n%s", out)
	}

	// THE CONTROL, and it is the half that makes the assertion above mean
	// anything: one entry UNDER the cap must say none of that. A clause
	// printed unconditionally would pass the arm above on every box.
	b, _, broot := csFixture(t)
	for i := 0; i < cloneScanMaxEntries-1; i++ {
		if err := os.Mkdir(filepath.Join(broot, fmt.Sprintf("d%05d", i)), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	bs := b.SweepHookWall()
	if bs.Scan.Capped {
		t.Fatalf("a walk of %d entries under a cap of %d reported itself capped", bs.Scan.Entries, cloneScanMaxEntries)
	}
	if bout, _ := hwsReport(t, b, "pin"); strings.Contains(bout, "STOPPED at") {
		t.Fatalf("an uncapped walk claims it stopped early:\n%s", bout)
	}
}

// THE SCOPE ON THE FINDING PATH. TestCloneScanCleanLineNamesItsRootsItsDepth…
// holds the clean path, and the roots line is held on both by the
// `clone_roots:` pin — but the RESIDUAL and the verdict vocabulary were held on
// the clean path alone. Both could be deleted from the finding footer with
// every pin green, and the finding path is the one a reader actually reaches:
// the clean line is what a box with nothing to say prints.
func TestCloneScanFindingPathCarriesTheResidualAndTheVerdictVocabulary(t *testing.T) {
	a, _, root := csFixture(t)
	outside := csClone(t, t.TempDir(), "outside")
	csTree(t, outside, filepath.Join(root, "outside", "seat-1"), "seat-1")

	out, found := hwsReport(t, a, "pin")
	if !found {
		t.Fatalf("fixture produced no finding, so this pin is reading the clean path:\n%s", out)
	}
	if strings.Contains(out, "no repo outside config beads_visibility:") {
		t.Fatalf("the clean line is present, so the assertions below would pass on it rather than on the footer:\n%s", out)
	}
	// The same narrowing the clean-path pin above carries (ADR 0092 D10.4).
	if !strings.Contains(out, "read by NONE of the three sources only when all of these hold at once") {
		t.Fatalf("the finding path states a coverage claim without its residual — ranger-base-stb15's DONE WHEN holds on both paths:\n%s", out)
	}
	if !strings.Contains(out, "no working tree under a walked root") {
		t.Fatalf("the finding path's residual no longer names this arm's own half of it:\n%s", out)
	}
	if !strings.Contains(out, "clone_roots:") {
		t.Fatalf("the finding path's residual names no way to narrow it:\n%s", out)
	}
	// The second, weaker verdict vocabulary the close named as shipped: a
	// reader who takes these rows for the sweep's own verdicts is reading
	// an identity probe as a behaviour one.
	if !strings.Contains(out, "IDENTITY ONLY") {
		t.Fatalf("the rows do not say their verdicts are identity-only, so they read like the sweep's own:\n%s", out)
	}
}

// THE EXAMPLE. hookfresh.go says Trees[0] "picked that row every time
// (MEASURED 2026-12-14 against a live box)" — so the selection that skips the
// checkout is a measured correction, and nothing held it: reverting it to
// Trees[0] left every pin green, because no fixture put a clone's own checkout
// under a walked root beside one of its worktrees. That is the live shape the
// measurement came from, and it is this one.
func TestCloneScanQuotesAWorktreeAndNotTheCheckoutItself(t *testing.T) {
	a, _, root := csFixture(t)
	// The checkout UNDER the root, so it is a tree of its own and sorts
	// first; its linked worktree beside it.
	outside := csClone(t, root, "outside")
	tree := filepath.Join(root, "outside-trees", "seat-1")
	csTree(t, outside, tree, "seat-1")

	s := a.SweepHookWall()
	if len(s.Undeclared) != 1 {
		t.Fatalf("a checkout and its worktree made %d row(s), want 1: %+v", len(s.Undeclared), s.Undeclared)
	}
	u := s.Undeclared[0]
	if u.Trees != 2 {
		t.Fatalf("row counts %d tree(s), want 2 — the fixture must hold the checkout AND its worktree or this pin reads nothing", u.Trees)
	}
	if samePath(u.Example, u.Dir) {
		t.Fatalf("the quoted example is the repo itself (%s), which shows a reader nothing about how a seat reaches it", u.Example)
	}
	if !samePath(u.Example, tree) {
		t.Fatalf("the quoted example is %s, want the linked worktree %s", u.Example, tree)
	}
	if out, _ := hwsReport(t, a, "pin"); !strings.Contains(out, "e.g. "+AbbrevHome(tree)) {
		t.Fatalf("the report does not quote the worktree:\n%s", out)
	}
}

// A MANAGED REPO NOBODY DECLARED. ADR 0052 D1 is asked before the probe in the
// declared sweep and pinned there (TestQAHookWallSweepSkipsAManagedRepo…, arm
// 1). This arm asks it again for a repo under a search root, and deleting the
// question outright left every pin green — the discovered repo would then be
// counted unwalled and handed `posse gates install-hooks`, which is a standing
// instruction to do the one write that ADR says posse must not attempt.
func TestCloneScanSkipsAnUndeclaredManagedRepoRatherThanJudgingIt(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root: a mode bit is not a wall for uid 0, so this fixture cannot be built")
	}
	a, _, root := csFixture(t)
	outside := csClone(t, t.TempDir(), "outside")
	managed := filepath.Join(t.TempDir(), "managed-hooks")
	if err := os.MkdirAll(managed, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteExecutable(filepath.Join(managed, "pre-commit"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	csGit(t, outside, "config", "core.hooksPath", managed)
	if err := os.Chmod(managed, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(managed, 0o755) })
	// MEASURED, not assumed: a mode bit is not a wall on every filesystem,
	// and if this uid can write here there is no managed path to classify.
	if probe := filepath.Join(managed, ".cs-fixture-probe"); func() bool {
		if err := os.WriteFile(probe, []byte("x"), 0o600); err == nil {
			os.Remove(probe)
			return true
		}
		return false
	}() {
		t.Skipf("%s is writable at mode 0555 — no managed path to classify here", managed)
	}
	csTree(t, outside, filepath.Join(root, "outside", "seat-1"), "seat-1")

	s := a.SweepHookWall()
	if len(s.Undeclared) != 1 {
		t.Fatalf("want 1 undeclared row, got %d: %+v", len(s.Undeclared), s.Undeclared)
	}
	u := s.Undeclared[0]
	if !u.Managed || len(u.Degraded) != 0 || s.Unwalled != 0 {
		t.Fatalf("a managed repo was judged: managed=%v degraded=%v unwalled=%d", u.Managed, u.Degraded, s.Unwalled)
	}
	if !strings.Contains(u.Skip, "managed hooks path") {
		t.Fatalf("skip reason is %q, want the managed line every other caller prints", u.Skip)
	}
	out, found := hwsReport(t, a, "pin")
	if found {
		t.Fatalf("a managed repo was reported as a finding:\n%s", out)
	}
	if !strings.Contains(out, u.Skip) {
		t.Fatalf("the report does not carry the managed line:\n%s", out)
	}
	if strings.Contains(out, "install-hooks") {
		t.Fatalf("the report tells a reader to install into a managed hooks path:\n%s", out)
	}
}

// A DIRECTORY THE WALK CALLS A REPO AND GIT DOES NOT. hookfresh.go records it
// rather than dropping it — "the kind of thing this arm exists to put in front
// of someone" — and dropping the row left every pin green. The two readers
// genuinely disagree here: the walk's predicate is claude's `.git` entry test
// (a regular file or a directory), and an empty `.git` directory passes it and
// fails `git rev-parse`.
func TestCloneScanRecordsADirectoryGitDoesNotCallARepository(t *testing.T) {
	a, _, root := csFixture(t)
	fake := filepath.Join(root, "looks-like-a-repo")
	if err := os.MkdirAll(filepath.Join(fake, ".git"), 0o755); err != nil {
		t.Fatal(err)
	}

	s := a.SweepHookWall()
	if len(s.Undeclared) != 1 {
		t.Fatalf("a directory with an empty .git made %d row(s), want 1: %+v", len(s.Undeclared), s.Undeclared)
	}
	if got := s.Undeclared[0].Skip; got != "not a git repository" {
		t.Fatalf("skip reason is %q, want the disagreement said out loud", got)
	}
	if s.Unwalled != 0 {
		t.Fatalf("unwalled=%d — a directory git will not call a repo is not a repo missing a wall", s.Unwalled)
	}
	out, _ := hwsReport(t, a, "pin")
	if !strings.Contains(out, AbbrevHome(fake)) || !strings.Contains(out, "not a git repository") {
		t.Fatalf("the row was dropped from the report:\n%s", out)
	}
}

// THE "NOTHING MEASURED" BRANCH. ReportHookWall has an early return for a
// config list of which nothing is present and git, and the close extended it
// on purpose: "a box whose declared repos have all gone is exactly where the
// repos nobody declared are the whole of what is left to say." Cutting that
// extension back out left every pin green — the arm then prints nothing at all
// and the function returns false, on the one box shape where this whole bead's
// finding is the only finding there is.
func TestCloneScanRunsWhenNoDeclaredRepoCouldBeMeasured(t *testing.T) {
	a, declared, root := csFixture(t)
	outside := csClone(t, t.TempDir(), "outside")
	csTree(t, outside, filepath.Join(root, "outside", "seat-1"), "seat-1")
	// The declared repo, gone: config still names it, so the sweep above
	// takes its "0 of N present and git" branch.
	if err := os.RemoveAll(declared); err != nil {
		t.Fatal(err)
	}

	s := a.SweepHookWall()
	if s.Measured != 0 || s.Managed != 0 || s.Declared != 1 {
		t.Fatalf("fixture is not the nothing-measured shape: %+v", s)
	}
	out, found := hwsReport(t, a, "pin")
	if !strings.Contains(out, "nothing measured") {
		t.Fatalf("the declared sweep did not take its nothing-measured branch, so this pin reads the wrong path:\n%s", out)
	}
	if !strings.Contains(out, "outside config beads_visibility:") || !strings.Contains(out, AbbrevHome(outside)) {
		t.Fatalf("with every declared repo gone the undeclared arm said nothing:\n%s", out)
	}
	if !found {
		t.Fatalf("an unwalled clone on a box with no measurable declared repo is not reported as a finding:\n%s", out)
	}
}
