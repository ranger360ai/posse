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
	if !strings.Contains(out, "a clone with no working tree under a walked root is seen by nothing here") {
		t.Fatalf("the arm states a coverage claim without its residual — the whole of ranger-base-stb15's DONE WHEN:\n%s", out)
	}
	if !strings.Contains(out, "clone_roots:") {
		t.Fatalf("the residual names no way to narrow it:\n%s", out)
	}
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
