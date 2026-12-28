package posse

// LAUNCHER-OWNED WORKTREES — one substrate (ranger-base-rg6gy).
//
// A launcher tree is a linked worktree of a repo that the LAUNCHER makes,
// reads and removes, and that no seat writes: a run directory under one of
// posse's own state roots, a detached worktree inside it, and the removal of
// both by every path. ADR 0088's landed check has had exactly this shape
// since it landed — `MkdirTemp` under `<StateDir>/landed-check`, `worktree
// add --detach` at the tip it judges, `worktree remove --force` in a defer —
// and it is the shape a second caller needs for the same reason: a step
// whose INPUT and OUTPUT must be values posse holds cannot read them out of
// a directory the seat it is judging can write.
//
// So the lifecycle is here, with the root a PARAMETER, and landedcheck.go is
// its first caller. What the two callers share is not a convenience: it is
// the three properties below, each of which is one line in one place rather
// than a habit kept twice.
//
//  1. THE RUN DIR AND THE TREE ARE TWO RESOURCES, created in that order and
//     removed in the reverse one. The run dir holds what the caller needs
//     BESIDE the tree — the landed check puts the extracted judge, the
//     judge's TMPDIR and its build cache there — so it exists before the
//     worktree does and outlives a `worktree add` that fails.
//  2. THE REMOVAL IS `git worktree remove --force` FIRST, then the
//     directory, so the repo's administrative record goes with the tree
//     rather than being left pointing at a path that is gone. Best effort,
//     both halves: a removal that fails is a directory to sweep and never a
//     reason to lose the caller's answer.
//  3. A LAUNCHER TREE SAYS WHAT IT IS, in a marker file beside the tree, so
//     that the passes which walk a repo's worktrees can tell one from a
//     session's (launcherTreeMarker below).
//
// IT IS TWO CALLS AND NOT ONE, deliberately. A caller that can do nothing
// between them is welcome to make them back to back; the landed check cannot,
// because its two failures are REPORTED differently — a run dir it cannot
// make is a warning and no verdict, a worktree it cannot add is the "not
// judged" verdict, which is counted and recorded — and because its wall
// clock is timed from between them (ADR 0088 D6.2).

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
)

// launcherTreeName is the worktree's directory inside a run dir, and
// `<it>.git` is the private git dir beside it. Named rather than spelled
// twice because the write grant and the `worktree add` have to agree.
const launcherTreeName = "tree"

// launcherTreeMarkerName is the file a run dir carries to say that the tree
// beside it is the launcher's. It sits in the RUN dir and never in the tree:
// a file inside the tree would be a file the landed check's own subject —
// the tree's bytes — does not have, which is the one thing a judge of bytes
// may not be handed.
const launcherTreeMarkerName = "launcher-tree"

// launcherTreeMarkerBody is what that file says, for whoever finds one
// standing after a crash. It names no bead and no run: the file's job is to
// be recognised, and everything else about the run is in the directory
// beside it.
const launcherTreeMarkerBody = "a posse launcher tree: a detached worktree the launcher made to judge or replay a commit, removed when that step returns (ADR 0088)\n"

// launcherTreeRootLandedCheck and launcherTreeRootLanding are the two roots'
// names under the state dir: ADR 0088's judged tree, and the landing's. One
// name each, read by the namer below and by the refusal, because the two
// have to agree about a directory for the refusal to be about the directory
// the launcher uses.
const (
	launcherTreeRootLandedCheck = "landed-check"
	launcherTreeRootLanding     = "landing"
)

// landingWorkDir is where the landing arm's launcher trees go. Named here
// beside the landed check's own root because the two are one class and both
// are refused as a seat's write grant (refuseLauncherTreeGrant): the root
// has to be namable before the pass that cuts trees under it exists, or the
// refusal arrives one slice after the directory does.
func landingWorkDir(a *App) string {
	if a == nil || a.StateDir == "" {
		return "" // launcherTreeRoots' guard, and newLauncherRun refuses it
	}
	return filepath.Join(a.StateDir, launcherTreeRootLanding)
}

// launcherTreeRoots is every root a launcher tree is cut under. nil for an
// App with no state dir — a relative root would be read against whatever cwd
// the process happens to have, which is the one answer worse than none
// (newApp's own refusal, ranger-base-a3t1).
//
// COMPOSED FROM THE RESOLVED STATE DIR AND NOT RESOLVED ITSELF, which is
// exactly ADR 0100 D2(a)'s rule for the wall root and its reason in the same
// words: a resolution of the ROOT follows whatever is planted at the end of
// it, so it would judge the plant's target instead of the plant, and a grant
// that contains the NAME — the one a process would unlink and replace —
// would then read as containing nothing. The grant side IS resolved (in the
// refusal), because only the resolved spelling says where a bind would land,
// and that is what catches an extra spelled as a link INTO a root.
func launcherTreeRoots(a *App) []string {
	if a == nil || a.StateDir == "" {
		return nil
	}
	state := absResolve(a.StateDir)
	return []string{
		filepath.Join(state, launcherTreeRootLandedCheck),
		filepath.Join(state, launcherTreeRootLanding),
	}
}

// launcherTree is one launcher-owned worktree: the run dir it lives in, the
// detached worktree inside it, and the repo it belongs to.
type launcherTree struct {
	// Repo is the main checkout the worktree is linked to — the directory
	// every git call about this tree is made FROM, so a removal names the
	// repo that holds the administrative record.
	Repo string
	// Run is the run directory, `<root>/run-*`: the caller's scratch for
	// this one run, and the parent of everything it makes.
	Run string
	// Path is the worktree itself, `<Run>/tree`.
	Path string
}

// newLauncherRun makes a run directory under root and names the tree it will
// hold. `done` removes the worktree and the run dir, and is safe to call
// whether or not add() ever ran or succeeded.
//
// THE ROOT IS MADE IF IT IS NOT THERE and a failure to make it is not
// reported: MkdirTemp inside it fails next with a sentence naming the path,
// and two sentences for one missing directory is the same finding twice —
// which is the rule ADR 0088's own work dir kept, moved here with it.
//
// THE MARKER IS WRITTEN BEFORE THE WORKTREE EXISTS and a failure to write it
// is the run's failure, not a warning: every pass that walks a repo's
// worktrees tells a launcher tree from a session's by that file, so a tree
// made beside a marker that is not there is a tree the retire sweep may
// claim while the landing is still using it. Fail closed — make no tree —
// rather than make one nothing can recognise.
func newLauncherRun(repo, root string) (*launcherTree, func(), error) {
	// A ROOT THAT IS NOT ABSOLUTE IS REFUSED, and it is refused here rather
	// than at either caller because what it costs is the same for both and it
	// is not an error either of them can see: `os.MkdirTemp("", …)` falls back
	// to `$TMPDIR`, so a root composed from an App with no state dir ("" —
	// launcherTreeRoots' own guard, and newApp's refusal, ranger-base-a3t1)
	// would put the launcher's tree in a directory outside every root
	// refuseLauncherTreeGrant knows about, silently and with a zero exit. The
	// same reasoning as WorktreeRoot's absolute-path rule, one directory over.
	if !filepath.IsAbs(root) {
		return nil, func() {}, fmt.Errorf("the launcher's work root is %q, which is not an absolute path — posse will not cut a worktree somewhere a relative path resolves to", root)
	}
	_ = os.MkdirAll(root, 0o755)
	run, err := os.MkdirTemp(root, "run-")
	if err != nil {
		return nil, func() {}, err
	}
	t := launcherTreeIn(repo, run)
	done := func() {
		_, _ = git(t.Repo, "worktree", "remove", "--force", t.Path)
		_ = os.RemoveAll(t.Run)
	}
	if err := os.WriteFile(launcherTreeMarker(run), []byte(launcherTreeMarkerBody), 0o644); err != nil {
		done()
		return nil, func() {}, err
	}
	return t, done, nil
}

// launcherTreeIn is the tree one run dir holds, composed. The ONE place
// `<run>/tree` is spelled: a caller that has a run dir already — this
// package's own fixtures, and judge() one call after the run dir was made —
// asks for the tree rather than joining the name again, so a change to the
// layout moves every reader with it.
func launcherTreeIn(repo, run string) *launcherTree {
	return &launcherTree{Repo: repo, Run: run, Path: filepath.Join(run, launcherTreeName)}
}

// add creates the detached worktree at sha. The error is git's own, so a
// caller composing its own sentence about it keeps the wording it had.
//
// `--no-checkout` is deliberately NOT passed: a launcher tree's subject is
// the tree's bytes. Detached, so this creates no branch and the repo's own
// refs are untouched.
func (t *launcherTree) add(sha string) error {
	_, err := git(t.Repo, "worktree", "add", "--detach", t.Path, sha)
	return err
}

// launcherTreeMarker is the marker file's path for a run dir.
func launcherTreeMarker(run string) string { return filepath.Join(run, launcherTreeMarkerName) }

// isLauncherTree reports whether a worktree path is a launcher tree, by the
// marker in the directory that holds it.
//
// POSITIVE EVIDENCE AND NOT A PATH RULE, which is the whole point of the
// marker: the passes that walk `git worktree list` have no App and so cannot
// compose a state root, and a rule keyed on a path's SHAPE ("a `tree` inside
// a `run-*`") would answer for any directory somebody spelled that way. A
// file posse wrote is a fact about the tree and not about its name.
//
// WHAT IT CANNOT DO, said plainly: an uncaged process at this uid can plant
// the marker beside a session tree of its own and have that tree skipped by
// the landing sweep — which costs it its own work and reaches nothing of
// anyone else's, and which is the population that can write refs/heads/main
// directly anyway. No RENDERED wall grants the parent of a session tree, so
// a walled seat cannot plant one at all.
func isLauncherTree(tree string) bool {
	if tree == "" {
		return false
	}
	st, err := os.Lstat(launcherTreeMarker(filepath.Dir(tree)))
	return err == nil && st.Mode().IsRegular()
}

// refuseLauncherTreeGrant refuses a SEAT render outright when any write
// grant overlaps a launcher-tree root in either direction — at or above one,
// or inside one. It is ADR 0100 D2(a)'s rule over a second class of
// directory, and for the same reason in the same words: the thing a launcher
// tree holds is only worth anything while nothing but the launcher can write
// it. A grant at or above a root hands a seat a COMPONENT of the next
// landing's tree — it can rename `run-7` and have git's own `worktree add`
// land in a directory it prepared — and a grant inside one hands it the
// bytes a judge is about to read, or the index a replay is about to commit,
// while the step is running.
//
// THE SEAT RENDERS AND NOT EVERY RENDER, and this is the one line where this
// rule differs from the wall root's, so it is the one worth measuring before
// believing. bwrapRefuseWallRootGrant sits inside BwrapArgs, which every
// render in this package comes through — the seat's, the landed-check judge's
// and the wall venue's. The judge and the venue are the launcher tree's OWN
// readers: their write grant IS the run dir (landedCheckWritable), which lies
// strictly inside `<StateDir>/landed-check`, so the inside arm of this rule
// refuses the very render it exists to protect. MEASURED 2026-12-27, over
// the production shape (an App with a state dir, a run dir under the
// landed-check root): of the judge's two grants, the run dir answers
// inside-root TRUE and the tree's git dir — `<repo>/.git/worktrees/<name>`,
// outside the state dir entirely — answers both directions FALSE.
//
// So the refusal is asked where the grants come from a PID: the bwrap seat
// render and the seatbelt seat render, which are the two places a `writable:`
// extra becomes a wall. One function and two call sites rather than one call
// site inside each mechanism's argv builder, so the two mechanisms cannot
// answer differently about one directory.
//
// A REFUSAL AND NOT A NARROWING, for the reason ADR 0100 D2(a) gives: a seat
// launched behind a wall that silently dropped a grant it was promised fails
// later and somewhere else. The remedy is the PID's own list, and the
// refusal names it.
//
// EXCEPT FOR THE ONE GRANT THAT CANNOT BE REFUSED: the session's own working
// directory, and anything inside it. The operator says where a seat works,
// and a posse home that lives INSIDE that directory is a shape this tree
// supports and fixtures (ADR 0015 §2, and sbNewFixture, whose home is a link
// into the session's own repo) — so refusing it would refuse the render that
// prints the carve-out for exactly that case. That grant is answered where
// ADR 0015 §2 answers every other posse-owned path under it: a printed deny
// in SeatbeltCarveOut, beside `state/gates` and `state/hooks`, which the
// rename seal over the state dir already covers. MEASURED 2026-12-27 over
// that fixture: of `state/`, only `gates` and `hooks` were denied and every
// other member — the launcher roots among them — was write-granted to that
// seat, which is the hole the deny closes and the reason the deny is
// unconditional.
//
// IT STANDS DOWN WHERE THE ROOT IS ITSELF INSIDE A BLANKET TEMP GRANT, which
// is landedCheckTmp's and bwrapSeatTmp's stand-down read one class over.
// `/tmp`, `/private/tmp` and `$TMPDIR` are granted write by every rendered
// profile whatever the PID says (seatbeltTempGrants), so on a box whose
// posse home is inside one there is no grant this refusal could usefully
// take away — the launcher's own trees are in a directory every seat already
// writes. No production launch is that shape, and most of this package's
// fixtures are, which is why the pins for this rule put their state dir
// under wallUngrantedDir.
func refuseLauncherTreeGrant(a *App, cwd string, writable []string) error {
	work := absResolve(cwd)
	for _, root := range launcherTreeRoots(a) {
		if launcherTreeRootGranted(root) {
			continue
		}
		for _, g := range writable {
			gr := absResolve(g)
			if cwd != "" && insideDir(work, gr) {
				continue // the session's own area; see the deny above
			}
			switch {
			case insideDir(gr, root):
				return Die("posse cannot grant this seat write on %s: it contains %s, where the launcher cuts the detached worktree it judges a landing in — a seat with that grant renames a component of that tree's path and the launcher's own `git worktree add` lands where the seat prepared, with no race to win (ADR 0088, ADR 0100 D2(a)). Narrow the grant: name the directory the seat needs, not a parent of posse's state dir", g, root)
			case insideDir(root, gr):
				return Die("posse cannot grant this seat write on %s: it lies inside %s, the launcher's own landing trees — a seat with that grant writes the bytes a landed check is reading or the index a replay is committing, while the step runs (ADR 0088, ADR 0100 D2(a)). Narrow the grant: posse's state dir is in no seat's write set, which is what makes a verdict about a tree a verdict about that tree", g, root)
			}
		}
	}
	return nil
}

// launcherTreeRootGranted is that stand-down: the root lies under a grant
// every rendered profile carries whatever its PID says.
//
// THE PRODUCTION SPELLING OF THE LIST (seatbeltTempGrants) and not a literal
// of its own, which is the rule for a grant-keyed gate — a stand-down that
// read a second list would stand down where the grant is not there and speak
// where it is. The `var` is stubbed empty by some of this package's own
// fixtures, and that is the safe direction for a refusal: no blanket grant
// is no stand-down.
func launcherTreeRootGranted(root string) bool {
	for _, g := range seatbeltTempGrants(runtime.GOOS, os.Getenv("TMPDIR")) {
		if g != "" && underDir(g, root) {
			return true
		}
	}
	return false
}
