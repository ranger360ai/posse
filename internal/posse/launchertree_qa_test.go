//go:build !posse_arm2 && !posse_arm3

package posse

// Pins for the launcher-tree substrate (ranger-base-rg6gy).
//
// Claim, in three parts:
//
//  1. no SEAT render — bwrap's or seatbelt's — grants write on a path that
//     overlaps a launcher-tree root, in either direction;
//  2. the renders that READ a launcher tree are not caught by that rule,
//     because their own write grant is a run dir inside one of those roots;
//  3. a launcher tree standing in a repo is not a session tree: the passes
//     that walk a repo's worktrees neither list it, nor retire it, nor
//     import an object store from it.
//
//	go test ./internal/posse -run 'LauncherTree' -v
//
// THE FIXTURE STATE DIR IS wallUngrantedDir's AND THAT IS LOAD-BEARING. The
// refusal stands down where the root lies inside a blanket temp grant
// (launcherTreeRootGranted), which every `t.TempDir()` on this box does — so
// a pin rooted there would be green over a rule that never ran. The last arm
// of the first pin is the stand-down's own positive case, so the two cannot
// be confused for each other.

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ltqaRoots is the fixture's two launcher-tree roots, with the state dir
// they hang off — taken from the shipped namers and never recomposed, so a
// slice that moves a root moves this pin with it.
func ltqaRoots(t *testing.T, a *App) (state string, roots []string) {
	t.Helper()
	roots = launcherTreeRoots(a)
	if len(roots) != 2 {
		t.Fatalf("launcherTreeRoots named %d roots for a state dir of %s, and this pin is written for the landed check's and the landing's: %v", len(roots), a.StateDir, roots)
	}
	return a.StateDir, roots
}

// Pin (1): a PID `writable:` extra that overlaps a launcher-tree root is
// refused by BOTH seat renders, in both directions and at both roots, with
// the root named in the refusal. The control is the identical render with no
// extra at all.
//
// BOTH DIRECTIONS ARE TWO RULES, as ADR 0100 D2(a)'s are. A grant at or
// above a root hands the seat a COMPONENT of the next landing's tree path; a
// grant inside one hands it the bytes a check is reading. The second is the
// arm that cannot be asked of every render (pin 2 below).
//
// MUTATION RUN 2026-12-27, eight mutants, no survivors. Dropping the
// at-or-above arm of refuseLauncherTreeGrant reds the state-dir row at both
// mechanisms and nothing else; dropping the inside arm reds the three inside
// rows at both mechanisms, and also the control of the judge pin below,
// which is that same arm measured from the other side. Dropping the call in
// bwrapRender reds every bwrap row and no seatbelt row; dropping the one in
// renderSeatbeltInto reds every seatbelt row and no bwrap row. Making
// launcherTreeRootGranted answer false reds the stand-down control at the
// foot of this pin and nothing above it.
func TestQALauncherTreeRootGrantIsRefusedByBothSeatRenders(t *testing.T) {
	// No t.Parallel: the fixture sets HOME and the CLI home variables.
	f := weFixtureIn(t, wallUngrantedDir(t))
	state, roots := ltqaRoots(t, f.a)
	if _, err := f.a.bwrapRender(f.ag, f.rt, f.dir, f.gates); err != nil {
		t.Fatalf("control: this seat's bwrap render is already refused with no extra (%v), so every arm below measures nothing", err)
	}
	if _, err := f.a.RenderSeatbelt(f.ag, f.dir); err != nil {
		t.Fatalf("control: this seat's seatbelt render is already refused with no extra (%v), so every arm below measures nothing", err)
	}
	for _, c := range []struct{ name, extra, want string }{
		{"the state dir, which contains both roots", state, roots[0]},
		{"the landed check's root itself", roots[0], roots[0]},
		{"the landing root itself", roots[1], roots[1]},
		{"a run dir inside the landing root", filepath.Join(roots[1], "run-7"), roots[1]},
		{"the tree inside a run dir inside the landed check's root", filepath.Join(roots[0], "run-7", launcherTreeName), roots[0]},
	} {
		f.ag.Writable = []string{c.extra}
		if _, err := f.a.bwrapRender(f.ag, f.rt, f.dir, f.gates); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("bwrap: a `writable:` extra of %s (%s) rendered (err %v) — the seat reaches the tree the launcher judges a landing in", c.extra, c.name, err)
		}
		if _, err := f.a.RenderSeatbelt(f.ag, f.dir); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("seatbelt: a `writable:` extra of %s (%s) rendered (err %v) — the two mechanisms must refuse the same grant", c.extra, c.name, err)
		}
	}
	// The stand-down's positive case, and the reason every arm above is cut
	// from wallUngrantedDir: with the state dir inside a blanket temp grant
	// there is nothing for this refusal to take away, so the same extra
	// renders. A box whose posse home is under /tmp is no production box and
	// is most of this package's fixtures.
	g := weFixtureIn(t, wallStandDownDir(t))
	gstate, groots := ltqaRoots(t, g.a)
	if !launcherTreeRootGranted(groots[0]) {
		t.Fatalf("CONTROL: %s is not inside a blanket temp grant, so the row below is not the stand-down's case at all", groots[0])
	}
	g.ag.Writable = []string{gstate}
	if _, err := g.a.bwrapRender(g.ag, g.rt, g.dir, g.gates); err != nil && strings.Contains(err.Error(), groots[0]) {
		t.Errorf("bwrap: the refusal spoke over a state dir inside a blanket temp grant (%v) — every fixture of this package is that shape and the rule would refuse them all", err)
	}
	if _, err := g.a.RenderSeatbelt(g.ag, g.dir); err != nil && strings.Contains(err.Error(), groots[0]) {
		t.Errorf("seatbelt: the refusal spoke over a state dir inside a blanket temp grant (%v)", err)
	}
}

// Pin: THE ROOT IS COMPARED AS COMPOSED AND THE GRANT AS RESOLVED, which is
// ADR 0100 D2(a)'s rule for the wall root over this second class of
// directory, and the two sides are not interchangeable. A root resolved
// would follow a link planted at its own name and judge the link's TARGET:
// a grant that contains the name — the one a process would unlink and
// replace, so that the launcher's own `worktree add` lands where it was
// pointed — would then read as containing nothing.
//
// MUTATION RUN 2026-12-27: resolving the composed root in launcherTreeRoots
// (absResolve around each Join) reds this and nothing else in the file; the
// other arms all render a real directory at that name, where the two
// spellings agree.
func TestQALauncherTreeRootIsComparedAsComposedNotResolved(t *testing.T) {
	// No t.Parallel: the fixture sets HOME and the CLI home variables.
	root := wallUngrantedDir(t)
	f := weFixtureIn(t, root)
	state, roots := ltqaRoots(t, f.a)
	elsewhere := filepath.Join(root, "elsewhere")
	if err := os.MkdirAll(elsewhere, 0o755); err != nil {
		t.Fatal(err)
	}
	// BOTH roots, because the refusal names the first root it meets: with
	// one real directory left under the state dir, a resolved root would
	// still be refused THROUGH that one, and this pin would red for the
	// message rather than for the hole.
	for i, r := range roots {
		// The target EXISTS, which is load-bearing: absResolve falls back to
		// the unresolved spelling for a dangling link, so over one that
		// dangles the mutant and the fix answer the same path and this pin
		// cannot grade either (MEASURED 2026-12-27 — it survived).
		tgt := filepath.Join(elsewhere, fmt.Sprintf("r%d", i))
		if err := os.MkdirAll(tgt, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(tgt, r); err != nil {
			t.Fatal(err)
		}
	}
	f.ag.Writable = []string{state}
	if _, err := f.a.bwrapRender(f.ag, f.rt, f.dir, f.gates); err == nil || !strings.Contains(err.Error(), roots[0]) {
		t.Errorf("bwrap: a grant of %s rendered (err %v) while %s is a link to %s — the grant holds the NAME the launcher composes its run dirs under, not where that name happens to point today", state, err, roots[0], elsewhere)
	}
	if _, err := f.a.RenderSeatbelt(f.ag, f.dir); err == nil || !strings.Contains(err.Error(), roots[0]) {
		t.Errorf("seatbelt: a grant of %s rendered (err %v) while %s is a link to %s", state, err, roots[0], elsewhere)
	}
}

// Pin (2): the landed-check judge and the wall venue are NOT refused by that
// rule, and this is the pin that holds the one place it differs from ADR
// 0100 D2(a)'s. Those two renders come through BwrapArgs like the seat's,
// and their write grant IS a run dir strictly inside the landed-check root
// (landedCheckWritable) — so a rule asked of every render would refuse the
// very render it exists to protect, with the judge then recording "not
// judged" on every landing. MEASURED 2026-12-27: of the judge's two grants
// the run dir answers inside-root TRUE and the tree's own git dir, outside
// the state dir entirely, answers both directions FALSE.
//
// MUTATION RUN 2026-12-27: asking refuseLauncherTreeGrant of the judge's own
// renderer as well — one line at the head of boxLandedCage, which is what
// "every render comes through one gate" would mean here — reds this pin,
// both kinds, and nothing else in the file.
func TestQALauncherTreeTheJudgesOwnRunDirIsStillGranted(t *testing.T) {
	// No t.Parallel: the fixture sets HOME.
	f := newLandedCageFixture(t)
	a := &App{StateDir: filepath.Join(f.root, "state")}
	_, roots := ltqaRoots(t, a)
	run := filepath.Join(roots[0], "run-pin")
	if err := os.MkdirAll(run, 0o755); err != nil {
		t.Fatal(err)
	}
	if !insideDir(roots[0], absResolve(run)) {
		t.Fatalf("CONTROL: %s is not inside %s, so this pin is not measuring the judge's own run dir", run, roots[0])
	}
	// The measurement, as a pin: the rule WOULD refuse this render's own
	// grant set, so an arm that asked it of every render is not a stricter
	// version of today — it is a judge that records "not judged" on every
	// landing (ADR 0088 D3).
	if err := refuseLauncherTreeGrant(a, f.tree, landedCheckWritable(run, f.tree)); err == nil {
		t.Errorf("CONTROL: the judge's own grant set does not overlap %s at all, so this pin is not measuring the exemption it is about", roots[0])
	}
	// And the render it is not asked of.
	//
	// THE VENUE ARM IS GRADED AGAINST THE HOST AND NOT SKIPPED ON IT
	// (ranger-base-5aqfk, from ranger-base-xvmxg's triage). ADR 0097 D1's
	// venue is a bwrap and ADR 0096 made no darwin change, so where the
	// wall is sandbox-exec boxLandedCage returns the refusal that says
	// exactly that — and this pin read it as "the launcher tree rule caught
	// the judge", red on every macos arm-1 leg from ranger-base-rg6gy's
	// landing (68d16904) and on nothing else. MEASURED 2026-12-29,
	// macos-latest. The claim this pin makes is still askable there: the
	// refusal must not be the launcher tree's, so the refusal is READ
	// rather than waved past. A skip would have left the one host where
	// that confusion is possible asserting nothing. Same answer, one layer
	// down, as the host gate wckFixture puts on the checker's own fixture
	// (`wallMechFn`) for jyqk4's arm-2 family — a gate on the fixture and
	// not on the test, so an arm written tomorrow cannot forget it. The
	// mechanism cannot be forced here the way wckFixture forces it:
	// boxLandedCage's bwrap arm asks `bwrapAvailableOn(runtime.GOOS)`, which
	// is the real GOOS and not `wallMechanismHost`, so no seam renders a
	// bwrap venue from darwin.
	for _, kind := range []landedCageKind{landedCageJudge, landedCageVenue} {
		_, err := boxLandedCage(a, kind, filepath.Join(run, "judge"), f.tree, landedCheckWritable(run, f.tree), nil)
		if err == nil {
			continue
		}
		if kind == landedCageVenue && WallMechanism() != WallBwrap {
			if strings.Contains(err.Error(), roots[0]) {
				t.Errorf("this host's wall is %s, so the %s does not exist here — but the refusal names %s, which is this rule and not ADR 0097 D2's absent step: %v", WallMechanism(), kind, roots[0], err)
			}
			continue
		}
		t.Errorf("the %s cage over a run dir under %s will not render: %v — the launcher tree's own readers must not be caught by the rule that keeps seats out of it", kind, roots[0], err)
	}
}

// And the venue's refusal on a host where the venue does not exist, READ FROM
// HERE (ranger-base-5aqfk). The arm above grades that refusal only where the
// host is one, so on this box it grades nothing — which is how the pin came
// to red on every macos arm-1 leg for a month with no seat able to see it
// (ranger-base-jyqk4's class; ranger-base-rg6gy / 68d16904 staled it and
// could not have known). `wallMechanismHost` is the one seam that makes the
// other host's switch readable, and boxLandedCage's sandbox-exec arm returns
// the venue's refusal BEFORE it asks SeatbeltAvailable() — so this arm needs
// no sandbox kernel and runs on both platforms. The judge kind is not asked:
// past that early return the same arm does need one.
//
// MUTATION, MEASURED 2026-12-29 on this box (linux, so sandbox-exec does not
// resolve here): replacing boxLandedCage's venue refusal with
// `refuseLauncherTreeGrant`'s error reds this arm and nothing else in the
// file — BOTH assertions, which is the pin working, the second only because
// that error says nothing about a venue. Deleting the refusal outright reds
// it too, and here it reds at the second assertion and not at `rendered a
// venue`: past the early return the arm falls to `SeatbeltAvailable()`, which
// is false on this box, so the mutant still answers an error — just the wrong
// one, which is what the second assertion is for. On a darwin host that same
// mutant renders and the first assertion is what catches it.
//
// SERIAL, no t.Parallel: wallMechanismForTest writes a package-level var, and
// newLandedCageFixture sets HOME.
func TestQALauncherTreeTheVenuesAbsenceIsNotThisRule(t *testing.T) {
	f := newLandedCageFixture(t)
	a := &App{StateDir: filepath.Join(f.root, "state")}
	_, roots := ltqaRoots(t, a)
	run := filepath.Join(roots[0], "run-pin")
	if err := os.MkdirAll(run, 0o755); err != nil {
		t.Fatal(err)
	}
	wallMechanismForTest(t, "darwin")
	if m := WallMechanism(); m != WallSandboxExec {
		t.Fatalf("WallMechanism() reads %q behind wallMechanismForTest(darwin), so this arm cannot put the venue on a host that is not a bwrap and measures nothing", m)
	}
	_, err := boxLandedCage(a, landedCageVenue, filepath.Join(run, "judge"), f.tree, landedCheckWritable(run, f.tree), nil)
	if err == nil {
		t.Fatalf("a host whose wall is %s rendered a venue — ADR 0097 D1's venue is a bwrap and ADR 0096 made no darwin change, so there is nothing here to refuse this rule's way or any other", WallSandboxExec)
	}
	// The whole claim: the refusal is the absent STEP and never this rule.
	// A refusal naming a launcher-tree root would be the judge's own venue
	// caught by the rule that keeps seats out of the launcher's trees —
	// which is what the arm above exists to say cannot happen, on the one
	// host where nothing else could have said it.
	if strings.Contains(err.Error(), roots[0]) {
		t.Errorf("the venue's refusal on a %s host names %s, so it is this rule and not ADR 0097 D2's absent step: %v", WallSandboxExec, roots[0], err)
	}
	if !strings.Contains(err.Error(), "ADR 0097 D1") {
		t.Errorf("the refusal does not say why there is no venue here, so a reader cannot tell it from a wall that failed to render: %v", err)
	}
}

// Pin: the one grant that is NOT refused is the session's own working
// directory, and what answers it instead is the carve-out's deny.
//
// THE SHAPE IS THIS TREE'S OWN and it is fixtured two files over
// (sbNewFixture): a posse home that lives inside the repo the session works
// in, reached through a link. ADR 0015 §2 answers that shape with a printed
// carve-out rather than a refused launch — the operator says where a seat
// works — so refusing it here would refuse the very render that prints the
// verdict for it. MEASURED 2026-12-27 over that fixture, before the deny:
// of `state/`, only `gates` and `hooks` were denied, and every other member
// — the launcher roots among them — was write-granted to that seat.
//
// MUTATION RUN 2026-12-27: dropping the launcher roots from
// SeatbeltCarveOut's state-dir block reds the deny arm here and nothing
// else; dropping the cwd skip in refuseLauncherTreeGrant reds the render
// arms here and nothing else.
func TestQALauncherTreeTheSessionsOwnCwdIsAnsweredByTheDenyNotARefusal(t *testing.T) {
	// No t.Parallel: the fixture sets HOME and the CLI home variables.
	f := weFixtureIn(t, wallUngrantedDir(t))
	// The session works in posse's own home, which is the shape in one
	// directory: the cwd grant contains the state dir and so contains both
	// roots. The OS home is a sibling of it and not inside it, so the wall
	// root's own refusal (ADR 0100 D2(a)) is not what this pin reads — that
	// is the fixture detail sbNewFixture spells as "HOME elsewhere".
	work := f.a.Home
	_, roots := ltqaRoots(t, f.a)
	if !insideDir(absResolve(work), roots[0]) {
		t.Fatalf("CONTROL: %s does not contain %s, so this is not the shape the pin is about", work, roots[0])
	}
	if _, err := f.a.bwrapRender(f.ag, f.rt, work, f.gates); err != nil {
		t.Errorf("bwrap: a session whose working directory contains posse's home is refused (%v) — that shape is ADR 0015 §2's and it is answered by the carve-out, not by a refused launch", err)
	}
	if _, err := f.a.RenderSeatbelt(f.ag, work); err != nil {
		t.Errorf("seatbelt: the same (%v)", err)
	}
	// And the deny that answers it, at the producer both mechanisms read.
	w := f.a.SeatbeltWritable(f.ag, work, f.gates)
	c := f.a.SeatbeltCarveOut(f.ag, work, f.gates, w)
	for _, r := range roots {
		if !writeGranted(w, r) {
			t.Fatalf("CONTROL: %s is in no write grant of this render, so the deny below takes nothing back: %v", r, w)
		}
		if !writeGranted(c.Deny, r) {
			t.Errorf("the carve-out does not deny %s, so a session working where posse's home lives writes the tree the launcher judges a landing in:\n  %s", r, strings.Join(c.Deny, "\n  "))
		}
	}
}

// ltqaRepo is a repo with one launcher tree standing in it, as a landing
// step leaves one: made through the substrate, detached at the tip, with the
// run dir under a landing root of its own.
func ltqaRepo(t *testing.T) (repo string, lt *launcherTree) {
	t.Helper()
	repo = wtRepo(t)
	a := &App{StateDir: filepath.Join(wallUngrantedDir(t), "state")}
	lt, done, err := newLauncherRun(repo, landingWorkDir(a))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(done)
	if err := lt.add(mustGit(t, repo, "rev-parse", "HEAD")); err != nil {
		t.Fatal(err)
	}
	return repo, lt
}

// Pin (3a): a launcher tree is no session tree, and the pass that walks a
// repo's worktrees says so.
//
// THE BRANCH IS THE WHOLE REASON THIS NEEDS A PIN. A launcher tree is
// DETACHED, and the detached arm of SessionTreesIn recovers a session name
// from the tree's own directory (ranger-base-t4f1) — which for a launcher
// tree is `tree`, so a repo carrying a branch `posse/tree` had its live
// landed-check tree claimed as a session and reported "nothing unlanded":
// MEASURED 2026-12-27, before the skip. That is a tree the retire sweep
// offers to remove while the check is reading it.
//
// The last arm is the mutant kept as a pin: with the marker gone the claim
// comes back, which is what says the marker is doing the work and not the
// fixture's shape.
func TestQALauncherTreeIsNotListedAsASessionTree(t *testing.T) {
	t.Parallel()
	repo, lt := ltqaRepo(t)
	mustGit(t, repo, "branch", SessionBranch(filepath.Base(lt.Path)), "HEAD")
	// The control: a real session tree in the same repo, so the arms below
	// are read over a listing that does find something.
	session := filepath.Join(filepath.Dir(filepath.Dir(lt.Run)), "posse-session")
	mustGit(t, repo, "worktree", "add", "-b", SessionBranch("a-session"), session, "HEAD")
	t.Cleanup(func() { _, _ = git(repo, "worktree", "remove", "--force", session) })

	trees, err := SessionTreesIn([]string{repo})
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tr := range trees {
		names = append(names, tr.Path)
		if tr.Path == lt.Path {
			t.Errorf("the launcher tree %s is claimed as session %s — the retire sweep and `posse worktrees` act on this list, and the landing is still using that tree", tr.Path, tr.Branch)
		}
	}
	if len(trees) != 1 || trees[0].Path != session {
		t.Fatalf("CONTROL: the session tree %s is not the one thing listed (%v), so the arm above read a listing that finds nothing", session, names)
	}
	var out strings.Builder
	if err := ListSessionTrees(&out, []string{repo}, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), lt.Path) {
		t.Errorf("`posse worktrees` names the launcher tree:\n%s", out.String())
	}
	// The mutant, kept: remove the marker and the claim comes back. MUTATION
	// RUN 2026-12-27, both halves: making isLauncherTree answer false, and
	// dropping newLauncherRun's marker write, each red this pin and the
	// substrate pin at the foot of the file, and nothing else.
	if err := os.Remove(launcherTreeMarker(lt.Run)); err != nil {
		t.Fatal(err)
	}
	trees, err = SessionTreesIn([]string{repo})
	if err != nil {
		t.Fatal(err)
	}
	claimed := false
	for _, tr := range trees {
		claimed = claimed || tr.Path == lt.Path
	}
	if !claimed {
		t.Errorf("CONTROL: with the marker removed the launcher tree is STILL not claimed, so the arms above pass for some other reason than the marker — and this fixture cannot grade the skip")
	}
}

// Pin (3b): the object-store import pass meets a launcher tree's admin dir
// and imports nothing from it. It skips by positive evidence rather than by
// a rule of its own — a store has to BE there (seatStoreAt) — so the pin's
// job is to hold that, and to prove the pass really met the directory.
func TestQALauncherTreeIsNotImportedAsASeatStore(t *testing.T) {
	t.Parallel()
	repo, lt := ltqaRepo(t)
	var met bool
	for _, ad := range seatAdmins(repo) {
		if absResolve(ad.tree) != absResolve(lt.Path) {
			continue
		}
		met = true
		if store, ok := seatStoreAt(ad.admin); ok {
			t.Errorf("the import pass reads %s as a seat object store for the launcher tree %s", store, lt.Path)
		}
	}
	if !met {
		t.Fatalf("CONTROL: the import pass never met the launcher tree's admin dir, so the arm above measured nothing: %v", seatAdmins(repo))
	}
	if got := orphanedSeatStores(repo); len(got) != 0 {
		t.Errorf("a live launcher tree put %v in the orphaned-store sweep", got)
	}
	if err := importAllSeatStores(repo); err != nil {
		t.Errorf("the import pass failed over a repo holding a launcher tree: %v", err)
	}
}

// Pin: the substrate removes BOTH resources by every path, and the marker
// goes with them. `done` is callable whether or not the worktree was ever
// added, which is what makes it a `defer` the caller can take out one line
// after the run dir exists.
func TestQALauncherTreeDoneRemovesTheTreeAndTheRunDir(t *testing.T) {
	t.Parallel()
	repo := wtRepo(t)
	root := filepath.Join(wallUngrantedDir(t), "state", "landing")
	// Added, then removed.
	lt, done, err := newLauncherRun(repo, root)
	if err != nil {
		t.Fatal(err)
	}
	if !isLauncherTree(lt.Path) {
		t.Fatalf("a tree the substrate made does not say it is one: no marker at %s", launcherTreeMarker(lt.Run))
	}
	if err := lt.add(mustGit(t, repo, "rev-parse", "HEAD")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(lt.Path, "README.md")); err != nil {
		t.Fatalf("the launcher tree has no checkout, and its subject is the tree's bytes: %v", err)
	}
	done()
	if _, err := os.Stat(lt.Run); !os.IsNotExist(err) {
		t.Errorf("the run dir survives the removal (%v)", err)
	}
	for _, ad := range seatAdmins(repo) {
		if absResolve(ad.tree) == absResolve(lt.Path) {
			t.Errorf("the repo's administrative record still points at the removed tree: %s", ad.admin)
		}
	}
	// Never added: `done` must still clear the run dir rather than fail on a
	// `worktree remove` of a path git has never heard of.
	lt2, done2, err := newLauncherRun(repo, root)
	if err != nil {
		t.Fatal(err)
	}
	done2()
	if _, err := os.Stat(lt2.Run); !os.IsNotExist(err) {
		t.Errorf("a run dir whose worktree was never added survives the removal (%v)", err)
	}
}

// Pin: THE FAIL-CLOSED ROOT. The path from "an App with no state dir" to "no
// launcher tree cut" was asserted by nothing — ranger-base-mznb1 declared it
// as a stated divergence (SLICE 1 HARDENING) and claimed no pin for it, and
// ranger-base-vxe2t graded the gap: delete EITHER half and every test in the
// tree stays green over a full three-arm `make test`.
//
// The two halves and why they are one pin: landingWorkDir answers "" for a
// nil App or an empty StateDir, and newLauncherRun refuses a root that is not
// absolute. Either alone is a hole, because "" is a value the second half has
// to refuse — `os.MkdirTemp("", …)` falls back to `$TMPDIR`, so without the
// refusal the launcher cuts the tree a landing is REPLAYED and JUDGED in
// somewhere launcherTreeRoots(&App{}) does not name, which answers [], so
// refuseLauncherTreeGrant knows about no root at all and no seat render
// refuses a write grant over the directory. That is exactly the hole ADR 0104
// D1 and ranger-base-rg6gy's D5 exist to shut, reached with a zero exit.
//
// MEASURED 2026-12-27 (ranger-base-vxe2t, this box: linux 7.2.15-1-omarchy,
// go 1.27.3, git 2.56.0) with the `filepath.IsAbs` refusal removed:
// newLauncherRun cut a tree at /tmp/run-4045588352/tree.
//
// MUTANTS KILLED, both re-killed at HEAD under ranger-base-trkog rather than
// at the closing base: the `return ""` guard in landingWorkDir, and the
// `filepath.IsAbs(root)` refusal in newLauncherRun (the honest deletion drops
// the `fmt` import it was the only user of — the naive one does not compile).
func TestQALauncherTreeARootThatIsNotAbsoluteIsRefusedRatherThanCut(t *testing.T) {
	t.Parallel()
	repo := wtRepo(t)

	// HALF ONE: the composed root for an App with no state dir is "" and not
	// a relative name, which is launcherTreeRoots' own guard and newApp's
	// refusal (ranger-base-a3t1) read one directory over.
	if got := landingWorkDir(&App{}); got != "" {
		t.Errorf("landingWorkDir(&App{StateDir: \"\"}) = %q, want \"\" — a root composed from no state dir is a relative path, read against whatever cwd the process happens to have", got)
	}
	if got := landingWorkDir(nil); got != "" {
		t.Errorf("landingWorkDir(nil) = %q, want \"\"", got)
	}
	// And nothing of the class names a root the refusal does not know about.
	if roots := launcherTreeRoots(&App{}); len(roots) != 0 {
		t.Errorf("launcherTreeRoots(&App{}) = %v, want none — refuseLauncherTreeGrant reads this list, so a root it names for an App with no state dir is a grant refusal over a directory nobody resolved", roots)
	}

	// HALF TWO: and that root is REFUSED rather than cut. Without this the
	// tree lands under $TMPDIR (MEASURED, see this pin's header) — outside
	// every root the seat renders refuse, silently and with a zero exit.
	// The relative spellings are NAMED FOR THIS PIN and not "landing",
	// because a refused root is still a relative path: the second half of
	// this arm reads whether it was created, and `go test` runs with the
	// PACKAGE directory as cwd, so a plausible name would collide with a
	// leftover from any other run. (MEASURED while grading the mutant below:
	// with the refusal gone the loop cut trees at `landing/run-*/tree` and
	// `state/landing/run-*/tree` inside internal/posse, which is both the
	// hole and the reason for the spelling.)
	const own = "zzz-launcherroot-pin"
	rel := []string{own, filepath.Join(own, "landing"), "./" + own}
	for _, root := range append([]string{landingWorkDir(&App{}), ""}, rel...) {
		lt, done, err := newLauncherRun(repo, root)
		if err == nil {
			done()
			t.Errorf("newLauncherRun cut a tree at %q under the non-absolute root %q — a landing's replay runs and is judged in a directory no wall refusal covers (ADR 0104 D1, ranger-base-rg6gy D5)", lt.Path, root)
			continue
		}
		if !strings.Contains(err.Error(), "absolute path") {
			t.Errorf("the refusal of root %q does not say why: %v", root, err)
		}
		if root != "" && !strings.Contains(err.Error(), root) {
			t.Errorf("the refusal of root %q does not name the root it refused: %v", root, err)
		}
	}

	// And the refusal is the FIRST thing newLauncherRun does: nothing is made
	// under a root it will not use. It `MkdirAll`s its root, so a refusal
	// that arrived after that line would leave the directory behind — in the
	// package's own source tree, for every later run to find.
	if _, err := os.Stat(own); !os.IsNotExist(err) {
		t.Errorf("a refused root was created anyway at ./%s (%v) — the refusal has to precede the MkdirAll", own, err)
		_ = os.RemoveAll(own)
	}
}
