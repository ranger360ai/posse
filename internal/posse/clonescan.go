package posse

import (
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// ─── the repos nobody declared (ranger-base-stb15) ───────────────────────────
//
// hookfresh.go's sweep is a verdict on a LIST — the `beads_visibility:` keys —
// and since ranger-base-9asz6 its clean line says so. This file is the other
// half of that sentence: a reading of the box that can disagree with the list.
//
// WHAT WAS MEASURED, and why a list comparison was not enough. 2026-12-14, on
// one box: eight clones, six carrying posse's two hooks and two carrying
// neither, and the rule fitted 8 of 8 — a clone carries the wall iff it has
// been a session's launch `dir` or is a `beads_visibility:` key. The two that
// were neither held 43 crew worktrees between them, every one of them created
// by a `git worktree add` TYPED inside a session whose launch `dir` was a
// worktree of another repo, and both hooks dirs were untouched since
// `git clone`. Nothing was broken: the launcher installed where it was
// launched and the sweep swept what it was told to sweep. What nothing did
// was COMPARE either list against the repos crew seats actually commit in.
//
// THE CHOICE, and its cost, because a coverage claim whose scope nobody can
// tell is the failure this whole chain is made of. ranger-base-stb15 listed
// four candidates. This is the first of them — a search root — built so that
// its zero-config behaviour is the second:
//
//   - A ROOT LIST decides what can be seen. It is the session worktree root,
//     always, plus whatever config `clone_roots:` names. An instance that sets
//     nothing gets the worktree root alone, which on the box above names ONE
//     of the two unwalled clones and misses the other, because that other
//     one's crew worktrees are at paths a seat chose by hand. That shortfall
//     is not hidden: every report names its roots and its depth.
//   - OBSERVING AT THE SEAT — the L1 git shim already reads every crew git
//     argv, so a worktree-add aimed outside the session's own repo is the one
//     event that is complete — was not taken. It is a change to the wall every
//     crew seat's git goes through, which is not a thing to do on a report's
//     account.
//   - THE RESIDUAL that no root list can buy off: a clone with no working tree
//     under any root is invisible here. Said out loud on every run.
//
// It reads. It installs nothing and it writes nothing, for the sweep's own
// reason: a hook write in a repo nobody declared is a write into a repository
// the operator never pointed posse at.

// cloneScanMaxDepth is how far below a root a working tree may sit and still
// be found. Three, because the two layouts this was measured against need
// exactly that: posse's own root is `<root>/<repo basename>/<session>`, and a
// hand-made one on the same box was `<root>/worktrees/<repo>/<tree>`. The
// number is in the report, so a tree deeper than this is a shortfall a reader
// can see rather than one they have to deduce.
const cloneScanMaxDepth = 3

// cloneScanMaxEntries bounds the walk, because a root is an operator's string
// and `~` is a legal value for it. Reaching it is reported (CloneScan.Capped),
// never swallowed: a partial walk that reads as a complete one is the bug this
// whole file exists about, one level down.
const cloneScanMaxEntries = 4096

// CloneScanRoot is one search root and what came of it.
type CloneScanRoot struct {
	// Dir is the root expanded and resolved; From names where it came from,
	// for a reader deciding where to add another.
	Dir  string
	From string
	// Skip says why nothing was walked here ("absent", "not a directory",
	// the config error from `worktrees:`, or containment in an earlier
	// root), and is empty when the root was walked.
	Skip string
}

// CloneScanRepo is one repo that a working tree under the roots resolved to.
type CloneScanRepo struct {
	// Dir is the repo's own root — the main checkout, whose COMMON hooks
	// dir is the one posse would install into, so a clone with thirty
	// linked worktrees under the roots is ONE row here and not thirty.
	Dir string
	// Trees are the working trees under the roots that resolved to Dir,
	// in walk order. The first is quoted in the report: how the seats got
	// there is the part of this finding a reader cannot guess.
	Trees []string
}

// CloneScan is one walk over the search roots.
type CloneScan struct {
	Roots   []CloneScanRoot
	Repos   []CloneScanRepo // distinct, sorted by Dir
	Entries int             // directory entries examined
	Capped  bool            // the walk stopped at cloneScanMaxEntries
	// Unreadable are directories BELOW a root whose ReadDir failed — a
	// permission the uid does not have, or a path outside a caged seat's
	// wall. Reported, because a directory this walk could not open is a
	// repo it cannot rule out, and a coverage claim that swallows one is
	// the bug this whole file is about, one level down. A ROOT that cannot
	// be read is named on its own row instead (CloneScanRoot.Skip), so it
	// is not in here twice.
	Unreadable []string
}

// Walked is the roots this scan actually read, which is what its coverage
// claim is about. A root recorded with a Skip is in Roots so the report can
// say why it bought nothing, and out of this.
func (s CloneScan) Walked() []CloneScanRoot {
	out := make([]CloneScanRoot, 0, len(s.Roots))
	for _, r := range s.Roots {
		if r.Skip == "" {
			out = append(out, r)
		}
	}
	return out
}

// cloneScanRoots resolves the root list: the session worktree root first,
// always, then config `clone_roots:` in its own order.
//
// The worktree root is in the list WITHOUT being configured for it, because
// it is where posse itself puts every dispatched session's tree — so on any
// instance at all it is the one directory guaranteed to hold working trees of
// whatever repos the crew was dispatched into. `clone_roots:` is the operator's
// to add, and posse never writes it: a directory posse may walk is a claim
// about the box that only the person who owns the box can make.
//
// A root that is absent, is not a directory, or sits inside an earlier root is
// RECORDED with its reason rather than dropped. A dropped root is a root the
// reader believes was walked.
func (a *App) cloneScanRoots() []CloneScanRoot {
	var roots []CloneScanRoot
	add := func(dir, from string) {
		dir = strings.TrimSpace(dir)
		if dir == "" {
			return
		}
		dir = absResolve(ExpandTilde(dir))
		for _, r := range roots {
			if samePath(r.Dir, dir) {
				return // one root, however many spellings name it
			}
			if r.Skip == "" && underSameDir(r.Dir, dir) {
				roots = append(roots, CloneScanRoot{Dir: dir, From: from, Skip: "inside " + AbbrevHome(r.Dir) + ", already walked"})
				return
			}
		}
		r := CloneScanRoot{Dir: dir, From: from}
		if st, err := os.Stat(dir); err != nil {
			r.Skip = "absent — no such directory"
		} else if !st.IsDir() {
			r.Skip = "not a directory"
		}
		roots = append(roots, r)
	}
	if wt, err := a.WorktreeRoot(); err != nil {
		// `worktrees:` is a config error loud enough to refuse a launch,
		// so this arm says what it lost and does not invent a default
		// that the launcher would not have used either.
		roots = append(roots, CloneScanRoot{From: "the session worktree root", Skip: strings.TrimSpace(err.Error())})
	} else {
		add(wt, "the session worktree root")
	}
	for _, v := range YamlList(a.ConfigPath, "clone_roots") {
		add(v, "config clone_roots:")
	}
	return roots
}

// ScanClones walks the roots and returns the repos whose working trees are
// under them. Exported for the one caller that needs it outside this file's
// report (the hook wall sweep) and for pins.
func (a *App) ScanClones() CloneScan {
	s := CloneScan{Roots: a.cloneScanRoots()}
	byRepo := map[string][]string{}
	var order []string
	// One row per working tree however many roots reach it. cloneScanRoots
	// drops a root that is INSIDE an earlier one, but not one that CONTAINS
	// an earlier one — `clone_roots: ~` beside the session worktree root is
	// the shape — and without this a tree under both is counted twice, which
	// turns the one number in this report a reader does arithmetic with into
	// a function of how the roots were spelled.
	seenTree := map[string]bool{}

	// walk reports whether this directory could be READ — not whether it
	// held anything. Its one false answer is a failed ReadDir, which the
	// root loop turns into a Skip on the root and the recursion into an
	// Unreadable entry. A walk that returned nothing and `nil` would have
	// a seat whose cage does not reach a root reading exactly like a box
	// with no clones on it.
	var walk func(dir string, depth int) bool
	walk = func(dir string, depth int) bool {
		if s.Capped {
			return true
		}
		// A working tree ENDS the descent. Below it is the repo's own
		// content, which holds no clone of anyone's and would be the whole
		// cost of this walk.
		if gitEntryPresent(filepath.Join(dir, ".git")) {
			if seenTree[dir] {
				return true
			}
			seenTree[dir] = true
			repo := repoRootOfTree(dir)
			if _, ok := byRepo[repo]; !ok {
				order = append(order, repo)
			}
			byRepo[repo] = append(byRepo[repo], dir)
			return true
		}
		if depth >= cloneScanMaxDepth {
			return true
		}
		ents, err := os.ReadDir(dir)
		if err != nil {
			return false
		}
		for _, e := range ents {
			// e.IsDir() is the DIRENT's type, so a symlink to a directory
			// is false here and is not followed. Deliberate: a root the
			// operator names may hold a link back into itself or into
			// another root, and a scan that is a verdict on coverage must
			// not be the one thing on the box that loops.
			if !e.IsDir() || strings.HasPrefix(e.Name(), ".") {
				continue
			}
			s.Entries++
			if s.Entries > cloneScanMaxEntries {
				s.Capped = true
				return true
			}
			child := filepath.Join(dir, e.Name())
			if !walk(child, depth+1) {
				s.Unreadable = append(s.Unreadable, child)
			}
		}
		return true
	}
	for i := range s.Roots {
		if s.Roots[i].Skip != "" {
			continue
		}
		if !walk(s.Roots[i].Dir, 0) {
			s.Roots[i].Skip = "unreadable — this process cannot open it"
		}
	}

	sort.Strings(order)
	for _, repo := range order {
		s.Repos = append(s.Repos, CloneScanRepo{Dir: repo, Trees: byRepo[repo]})
	}
	return s
}

// repoRootOfTree resolves a working tree to the repo posse would install a
// hook into: the MAIN checkout, because `hooksDir` resolves to the repo's
// COMMON hooks dir and one install there covers every linked worktree.
//
// It never shells out, for gitRootOf's reason — this runs over every
// directory entry under every root — and it is the pointer chain git itself
// writes:
//
//	<tree>/.git          a DIRECTORY: this is the main checkout already
//	<tree>/.git          a FILE, "gitdir: <gitdir>"
//	<gitdir>/commondir   the main repo's git dir, relative to <gitdir>
//
// and then the answer is the commondir's parent when the commondir is a
// `.git`, else the commondir itself (a bare main repo).
//
// NOT claudeMainRepoOf, which answers the same shape of question
// (trust.go). That function mirrors claude's own `tn` step for step,
// including two bails this does not want — the `gitdir` back-pointer
// round-trip and the bare-repo `.git` check — and its contract is parity
// with a vendor's bundle at a pinned version. Sharing it would make a
// future re-measurement of claude's function silently change which repos
// this arm reports, which is a coupling between a hook census and a trust
// key with nothing behind it. The two helpers underneath are shared, so the
// pointer DIALECT cannot drift even though the policy may.
//
// A submodule stops at the first ReadFile that fails: its `.git` file names
// `<super>/.git/modules/<name>`, which carries no `commondir`, so the answer
// is the submodule working tree itself — which is where `hooksDir` points
// too, so the two agree.
func repoRootOfTree(dir string) string {
	st, err := os.Stat(filepath.Join(dir, ".git"))
	if err != nil || st.IsDir() {
		return dir
	}
	b, err := os.ReadFile(filepath.Join(dir, ".git"))
	if err != nil {
		return dir
	}
	rest, ok := gitPointerPrefix(string(b), "gitdir:")
	if !ok {
		return dir
	}
	gitdir := gitPointerPath(dir, rest)
	if gitdir == "" {
		return dir
	}
	cb, err := os.ReadFile(filepath.Join(gitdir, "commondir"))
	if err != nil {
		return dir
	}
	common := gitPointerPath(gitdir, strings.TrimSpace(string(cb)))
	if common == "" {
		return dir
	}
	if filepath.Base(common) == ".git" {
		return filepath.Dir(common)
	}
	return common
}
