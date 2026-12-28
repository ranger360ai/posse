package posse

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ─── the hook wall, swept across every repo config declares ──────────────────
//
// ranger-base-ixv4. The L3 hook bodies are compiled into this binary, so every
// hook on the box is a COPY that was correct when it was written, and only two
// things re-render one: `posse gates install-hooks`, typed by hand, and a
// session create — which refreshes the COMMON hooks dir of the repo the
// session was cut from and no other. A repo that never holds a session is
// re-rendered by nothing at all.
//
// probeL3Hooks already asks the identity∧behavior question of ADR 0023, but it
// asks it only of the repo a session is launching into. That is the wall
// existing exactly where sessions launch, which is the hole this sweep closes:
// the constitution repo holds the promoted set and holds no session, and its
// prepare-commit-msg waved a promoted-class commit through hours after the
// constitution arm shipped because that copy predated it.
//
// The sweep asks the same question of every repo `beads_visibility:` names —
// the operator's own declaration of which repos posse guards, and the same
// list `scripts/verify-hook-freshness.sh` walks. It reads; it repairs nothing.
// A hook rewrite in a shared checkout is a change someone should type, and the
// finding prints the command that types it.
//
// It runs from the two places that fire without anyone deciding to check:
// `posse promote`'s epilogue (the operator's constitution touch point) and the
// `dispatch --watch` preamble (once per loop — the loop IS a binary, so loop
// start is the first moment a newly installed render could disagree with what
// is on disk).
//
// WHAT THIS SWEEP IS NOT ABOUT, and the clean line says so because a reader
// took it the other way (ranger-base-9asz6). posse reaches a repo's hooks dir
// by exactly two routes — a session LAUNCHED into it (the launcher's install,
// herdrback.go, keyed on the session's own `dir` and on no other path), and
// this sweep over the `beads_visibility:` keys. Both are scoped to a repo
// posse was TOLD about, so the clean line is a claim about a DECLARED list and
// never about the box: a clone on that list is swept, and a clone that is not
// on it is swept by nothing and installed into by nothing unless a session was
// launched there.
//
// MEASURED 2026-12-14, this box, 8 of 8 clones: a clone carries the two hooks
// iff it has been a launch `dir` or is a `beads_visibility:` key. Two clones
// were neither, and each had a hooks dir untouched since `git clone` — dir
// mtime equal to its 14 `*.sample` files, to the microsecond — in which 43
// crew worktrees had meanwhile been created, every one of them by a
// `git worktree add` TYPED inside a session whose launch `dir` was a worktree
// of this repo. So the launcher installed where it was launched, correctly,
// and the hole was that nothing said which repos that covers.
//
// SINCE ranger-base-stb15 the report carries a SECOND arm, which is the only
// thing here that can disagree with the declared list: a walk of the search
// roots (clonescan.go) for repos holding a working tree that
// `beads_visibility:` does not name, each probed for a wall of ours. It is the
// arm, and not this sweep, that says what the declared list misses — and it
// has a stated scope of its own, named on every run, because a root list is
// one more thing posse was told about.
//
// AND SINCE ranger-base-aabw9 A THIRD (ADR 0092 D10.2-D10.4, sweepSighted),
// which is the first one that is not a list at all. Both arms above are
// scoped to something posse was TOLD — a config key, a search root — so a
// checkout on neither is read by neither, and MEASURED 2026-12-26
// (ranger-base-pk2fu) one such checkout on this box carried an old-render
// pre-push that no instance's `posse status` named. The third arm needs no
// list because a posse hook is not inert text: it execs this binary from
// inside the repo it guards, and the two verbs it execs write down the tree
// they ran in (hooksighting.go). The copies this file is looking for report
// themselves. It is also the only arm whose input is UNTRUSTED — the record
// store is write-granted to every caged seat — so it re-derives everything
// and raises a row only for a slot that is ours and is not this render.

// HookWallRepo is one configured repo's verdict.
type HookWallRepo struct {
	// Config is the key exactly as config spelled it; Dir is that path
	// expanded. Findings quote Config, so the operator can find the line.
	Config string
	Dir    string
	// Skip names why nothing was measured here ("absent", "not a git
	// repository", or the managed-hooks line), and is empty when the repo
	// was measured.
	Skip string
	// Managed is the one Skip the operator is meant to read rather than
	// ignore: git dispatches this repo's hooks from a path posse may not
	// write (ADR 0052 D1), so there is no copy here to be stale.
	Managed bool
	// Degraded holds ready-to-display lines, one per slot that does not
	// count. Empty for a repo whose wall is this binary's render.
	Degraded []string
	// Slots names the slot each Degraded line is about, index for index.
	// The governance row keys on (slot, repo) — Key is the whole identity a
	// machine reader sees (ADR 0029) — and a slot name cannot be parsed back
	// out of a sentence written for a human. Read it through Findings, not
	// by index: the zip belongs at the data's own site.
	Slots []string
}

// HookWallFinding is one degraded slot: the slot's name and the line to show.
type HookWallFinding struct {
	Slot string
	Line string
}

// Findings joins Degraded with Slots. They are appended in lockstep by the
// sweep, so this is a zip and not a lookup — it lives here because a caller
// doing the index arithmetic itself is a caller that can key a row on the
// wrong slot the day one of the two grows an entry the other does not.
// A line with no slot beside it keeps the line and names no slot, which is
// the honest rendering of that bug rather than a guess at which slot it was.
func (r HookWallRepo) Findings() []HookWallFinding { return hookWallFindings(r.Slots, r.Degraded) }

// hookWallFindings is that zip, written once because two of the three
// sources now expose it and a second copy of the index arithmetic is a
// second place to get it wrong.
func hookWallFindings(slots, degraded []string) []HookWallFinding {
	out := make([]HookWallFinding, 0, len(degraded))
	for i, line := range degraded {
		f := HookWallFinding{Line: line}
		if i < len(slots) {
			f.Slot = slots[i]
		}
		out = append(out, f)
	}
	return out
}

// HookWallUndeclared is one repo found under a search root that
// `beads_visibility:` does not name (ranger-base-stb15). Its verdict is
// identity-only, which is the whole of what this arm asks — see the scan's
// call site for why.
type HookWallUndeclared struct {
	// Dir is the repo root; Trees is how many working trees under the
	// walked roots resolved to it and Example is the first of them. The
	// example is printed because HOW the seats got there — a `git worktree
	// add` from a session launched in another repo — is the part of this
	// finding a reader cannot guess from a repo path.
	Dir     string
	Trees   int
	Example string
	// Skip names why nothing was measured ("not a git repository" or the
	// managed-hooks line), and is empty when it was.
	Skip    string
	Managed bool
	// Slots and Degraded are hookWallLine's output, index for index, with
	// the same meaning they have on HookWallRepo.
	Slots    []string
	Degraded []string
}

// HookWallSighted is one repo that reported ITSELF (ADR 0092 D10.2): a hook
// of it called this binary, the verb wrote a record, and re-probing that
// repo found a slot that is ours and is not this binary's render.
//
// It is the only one of the three sources that reaches a checkout no list
// names — no `beads_visibility:` key, no working tree under a walked root —
// which is the hole MEASURED on this box at ranger-base-pk2fu. And it is the
// only one whose INPUT is untrusted, so everything in this struct is
// re-derived: the record contributes a path to look at and nothing else.
type HookWallSighted struct {
	// Dir is the repo root, resolved from the record's tree the way
	// clonescan.go resolves one (repoRootOfTree), so a record written by a
	// linked worktree names the clone whose hooks dir the verdict is about.
	Dir string
	// Tree is the working tree the record named — the record's whole
	// content, kept because HOW this repo is reached is the half of the
	// finding a reader cannot guess, exactly as it is for the walk arm.
	Tree string
	// Slots and Degraded are index for index, with the meaning they have on
	// HookWallRepo. Both are empty for every repo that raised nothing, and
	// such a repo is not in the sweep at all: an uninstalled slot, a foreign
	// hook and an absent directory are D10.2's named exclusions.
	Slots    []string
	Degraded []string
}

// Findings joins Degraded with Slots, as HookWallRepo.Findings does and for
// its reason: the governance row keys on the slot, and an index arithmetic
// at the call site is a row keyed on the wrong one.
func (u HookWallSighted) Findings() []HookWallFinding {
	return hookWallFindings(u.Slots, u.Degraded)
}

// HookWallSweep is what one pass over the configured repos found.
type HookWallSweep struct {
	Repos    []HookWallRepo
	Declared int // entries in beads_visibility:
	Measured int // of those, present and git
	Findings int // of those measured, carrying at least one degraded slot
	Managed  int // of those present and git, dispatching from a managed path

	// Scanned says the undeclared arm RAN. Without it an empty Undeclared
	// is two different facts — nothing found, and nobody looked — and this
	// struct's one other reader runs on a ticker that deliberately does not
	// look (SweepHookWallIdentity).
	Scanned bool
	Scan    CloneScan
	// Undeclared is one row per repo under the walked roots that
	// `beads_visibility:` does not name; Unwalled counts those of them that
	// were measured and carry at least one degraded slot.
	Undeclared []HookWallUndeclared
	Unwalled   int

	// Sighted is the THIRD source (ADR 0092 D10.2-D10.4), kept apart from
	// Repos and Undeclared because what may be done with it is different:
	// a sighting is a hint, so it raises a row only for a slot that is ours
	// and stale, and it reaches no command line — D9's install note still
	// reads Repos alone (upgradeHookWallRepos).
	//
	// Read on BOTH asks, where the walk arm runs only on l3AskBoth. The
	// source is a bounded directory listing rather than a filesystem walk,
	// so the price on the governance ticker is one identity probe per
	// record — what a declared repo already pays per tick — and the ticker
	// is the reader D10.3 is for.
	Sighted []HookWallSighted
	// SightedRead is how many records the read saw; SightedCapped says it
	// stopped at hookSightingsMax, so this reading is partial.
	SightedRead   int
	SightedCapped bool
}

// SweepHookWall asks the ADR 0023 question — identity at the dispatch path,
// behavior of our own render — of every repo `beads_visibility:` names.
//
// Repos are deduplicated by path identity (two spellings of one checkout are
// one wall) and reported in config order. A repo that is absent or is not a
// git repository is recorded as skipped, never as a finding: config outliving
// a checkout is an ordinary thing and not evidence about any wall.
func (a *App) SweepHookWall() HookWallSweep { return a.sweepHookWall(l3AskBoth) }

// SweepHookWallIdentity is the same sweep with ADR 0023's behavior half left
// unasked — the reading a TICKER can afford. l3AskIdentity carries the
// measurement and names what the drop gives up; the governance row (ADR 0029
// G12) is its one caller.
func (a *App) SweepHookWallIdentity() HookWallSweep { return a.sweepHookWall(l3AskIdentity) }

func (a *App) sweepHookWall(ask l3Ask) HookWallSweep {
	var s HookWallSweep
	var seen []string
	for _, kv := range YamlMapPairs(a.ConfigPath, "beads_visibility") {
		key := strings.TrimSpace(kv[0])
		if key == "" {
			continue
		}
		// Two spellings of one checkout are one wall, and one entry in
		// the counts: a duplicate key that inflated Declared would make
		// "0 of N present" name a repo that was never a separate repo.
		// Compared by identity, not by string — on a case-insensitive
		// volume `~/src/proj` and `~/src/PROJ` are one checkout and would
		// otherwise be two rows probing one wall (ranger-base-99gww).
		dir := absResolve(ExpandTilde(key))
		if anySamePath(seen, dir) {
			continue
		}
		seen = append(seen, dir)
		s.Declared++
		r := HookWallRepo{Config: key, Dir: dir}
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			r.Skip = "absent — no such directory"
			s.Repos = append(s.Repos, r)
			continue
		}
		// ADR 0052 D1, asked before the probe rather than after it: on a
		// managed hooks path the two slots hold the employer's hooks, which
		// the probe reads — correctly — as foreign, and would report as two
		// degraded slots with `posse gates install-hooks` as the remedy. That
		// remedy is a write posse refuses to attempt there, so the finding
		// would be a standing instruction to do the one thing this ADR says
		// not to do. A managed repo is a SKIP with the same line every other
		// caller prints, and is not a stale wall: nothing of posse's is there
		// to go stale.
		if m, err := managedHooksDir(dir); err == nil && m.Managed {
			r.Skip, r.Managed = m.line(), true
			s.Managed++
			s.Repos = append(s.Repos, r)
			continue
		}
		p := a.probeL3HooksAsk(dir, true, nil, ask)
		if !p.Repo {
			r.Skip = "not a git repository"
			s.Repos = append(s.Repos, r)
			continue
		}
		s.Measured++
		if !p.CommitGuard {
			r.Slots = append(r.Slots, "prepare-commit-msg")
			r.Degraded = append(r.Degraded, hookWallLine(p.HooksDir, "prepare-commit-msg", key, p.CommitGuardDegraded, p.CommitGuardVerdict))
		}
		if !p.PrePush {
			r.Slots = append(r.Slots, "pre-push")
			r.Degraded = append(r.Degraded, hookWallLine(p.HooksDir, "pre-push", key, p.PrePushDegraded, p.PrePushVerdict))
		}
		if len(r.Degraded) > 0 {
			s.Findings++
		}
		s.Repos = append(s.Repos, r)
	}
	a.sweepUndeclared(&s, seen, ask)
	a.sweepSighted(&s, seen)
	return s
}

// sweepSighted is the third source (ADR 0092 D10.2-D10.4): the repos whose
// own hooks have called this binary and left a record saying so.
//
// WHY IT NEEDS NO LIST. The two arms above are lists somebody was told —
// `beads_visibility:` keys and the roots clonescan.go walks — and a checkout
// on neither is read by neither, which is not hypothetical: MEASURED
// 2026-12-26 (ranger-base-pk2fu), one such checkout on this box carried an
// old-render posse pre-push and no instance's `posse status` named it. A
// posse hook is not inert text, though. It execs this binary from inside the
// repo it guards, and since ranger-base-i4c9y and ranger-base-ihp7y the two
// verbs it execs write down the tree they ran in (hooksighting.go). So the
// copies G12 is looking for have already told it where they are.
//
// AND THE RECORD IS A HINT, NEVER A VERDICT. `~/.cache/posse` is
// write-granted to every caged seat, so a record is a path a same-uid
// process can choose. Everything below re-derives: the repo root from the
// tree (repoRootOfTree, the walk arm's own resolution), the managed-hooks
// question (ADR 0052 D1), and the identity probe. What a plant can buy is a
// read-only probe of a directory, and a ROW only when that directory already
// holds a posse-marked hook whose bytes are not ours
// (l3Verdict.oursNotThisRender, which carries the exclusions). That is the
// bar the walk arm already accepts for anything under the worktree root.
//
// `declared` is the sweep's own dedup list, and the walk's repos are added
// to it here: a repo either of the arms above has judged is not judged again
// from a hint, because the same finding under two headings reads as two.
//
// ON BOTH ASKS, unlike sweepUndeclared. The gate there is cost — a
// filesystem walk of an operator-named root on a 30s ticker — and this
// source has no walk in it: a bounded listing of one directory, then one
// identity probe per record, which is the price one declared repo already
// pays per tick. The identity probe and not the pair, on both asks, for
// sweepUndeclared's reason: the behavior half asks whether THIS BINARY's
// renderer still refuses, which is identical in every repo and is asked
// once per sweep above.
func (a *App) sweepSighted(s *HookWallSweep, declared []string) {
	trees, capped := readHookSightings(a.hookSightingsStore())
	s.SightedRead, s.SightedCapped = len(trees), capped
	seen := append([]string(nil), declared...)
	for _, c := range s.Scan.Repos {
		seen = append(seen, c.Dir)
	}
	for _, tree := range trees {
		// absResolve and not ExpandTilde: the writer records an absolute
		// resolved path, so a `~` here is a directory literally named
		// that, and expanding it would be this reader inventing a home
		// for a value it does not trust.
		t := absResolve(tree)
		dir := absResolve(repoRootOfTree(t))
		if anySamePath(seen, dir) {
			continue
		}
		// Recorded as seen BEFORE the probe, and whatever the probe says:
		// two records can resolve to one root (a tree that moved, a repo
		// re-cloned over the same path), and the second must not buy a
		// second probe or a second row.
		seen = append(seen, dir)
		if st, err := os.Stat(dir); err != nil || !st.IsDir() {
			// D10.2: an absent directory raises nothing. A hook that ran
			// and whose repo is now gone is a removal, and a removal is
			// not a degraded wall.
			//
			// THIS STAT IS A COST GUARD AND NOT THE FENCE, and saying so
			// is the honest reading: MEASURED 2026-12-27 (mutant M10,
			// docs/notes.d/ranger-base-aabw9.md), deleting it leaves every
			// pin in this bead green, because managedHooksDir and the
			// probe both answer "not a repo" for a path that is not there
			// and the row is dropped two steps later. What it buys is the
			// two git subprocesses those steps would spend, per record,
			// per tick — and dead records are the store's STEADY STATE,
			// not an edge: a scratch clone's record outlives the clone,
			// and nothing prunes.
			continue
		}
		if m, err := managedHooksDir(dir); err == nil && m.Managed {
			// ADR 0052 D1, for the declared sweep's reason exactly: posse
			// writes nothing at a managed hooks path, so there is no copy
			// of ours there to be stale and a row would prescribe the one
			// write that ADR forbids. Not even a skip row — a hint is not
			// owed an accounting, and the arithmetic readers do here is
			// the declared list's.
			continue
		}
		p := a.probeL3HooksAsk(dir, true, nil, l3AskIdentity)
		if !p.Repo {
			continue
		}
		u := HookWallSighted{Dir: dir, Tree: t}
		// The probe's own degraded line, byte for byte, and NOT through
		// hookWallLine: that wrapper exists to re-word an UNINSTALLED slot
		// into "run install-hooks <repo>", and an uninstalled slot cannot
		// reach here at all — it is one of D10.2's exclusions. A wrapper
		// whose only branch is unreachable would read as a case this arm
		// handles.
		if p.CommitGuardVerdict.oursNotThisRender() {
			u.Slots = append(u.Slots, "prepare-commit-msg")
			u.Degraded = append(u.Degraded, p.CommitGuardDegraded)
		}
		if p.PrePushVerdict.oursNotThisRender() {
			u.Slots = append(u.Slots, "pre-push")
			u.Degraded = append(u.Degraded, p.PrePushDegraded)
		}
		if len(u.Degraded) == 0 {
			continue
		}
		s.Sighted = append(s.Sighted, u)
	}
}

// sweepUndeclared is the arm that can disagree with the declared list
// (ranger-base-stb15): a walk of the search roots for repos holding a working
// tree, minus the ones `beads_visibility:` already names, each asked whether
// it carries a wall of ours.
//
// `declared` is the sweep's own dedup list — the resolved dir of every key it
// read, ABSENT ones included. A repo the operator declared and never checked
// out is still declared: this arm is about repos nobody declared, not about
// repos nobody has.
//
// ONLY ON l3AskBoth, and that is the gate on cost. The identity sweep's one
// caller is the governance row, which ticks every 30s (ADR 0029 G12), and a
// filesystem walk of an operator-named root on a 30s ticker is a price a
// reading may not charge. The `Scanned` flag is what keeps that skip from
// reading as "nothing found".
//
// The probe itself is l3AskIdentity whichever ask came in, and the report
// says so. Identity alone is what catches the facts this arm is about —
// nothing installed at all, a foreign hook holding the slot, ours gone stale
// — and the behavior half asks whether THIS BINARY's renderer still refuses,
// which is identical in every repo and already asked once per sweep above.
// The alternative is an exec of our own render per discovered repo, over a
// set whose size is an operator's directory rather than a config list.
func (a *App) sweepUndeclared(s *HookWallSweep, declared []string, ask l3Ask) {
	if ask != l3AskBoth {
		return
	}
	s.Scanned = true
	s.Scan = a.ScanClones()
	for _, c := range s.Scan.Repos {
		if anySamePath(declared, c.Dir) {
			continue
		}
		u := HookWallUndeclared{Dir: c.Dir, Trees: len(c.Trees)}
		// The first tree that is not the checkout itself, because the
		// example is there to show HOW seats reach this repo and
		// "the repo, at the repo" shows nothing. A root that holds the
		// main checkout beside its own linked worktrees sorts the
		// checkout first, so taking Trees[0] picked that row every time
		// (MEASURED 2026-12-14 against a live box).
		for _, tr := range c.Trees {
			if u.Example == "" || samePath(u.Example, c.Dir) {
				u.Example = tr
			}
		}
		if m, err := managedHooksDir(c.Dir); err == nil && m.Managed {
			u.Skip, u.Managed = m.line(), true
			s.Undeclared = append(s.Undeclared, u)
			continue
		}
		p := a.probeL3HooksAsk(c.Dir, true, nil, l3AskIdentity)
		if !p.Repo {
			// The walk found a `.git` here and git does not. Recorded
			// rather than dropped: a directory that looks like a repo to
			// one reader and not to the other is the kind of thing this
			// arm exists to put in front of someone.
			u.Skip = "not a git repository"
			s.Undeclared = append(s.Undeclared, u)
			continue
		}
		if !p.CommitGuard {
			u.Slots = append(u.Slots, "prepare-commit-msg")
			u.Degraded = append(u.Degraded, hookWallLine(p.HooksDir, "prepare-commit-msg", AbbrevHome(c.Dir), p.CommitGuardDegraded, p.CommitGuardVerdict))
		}
		if !p.PrePush {
			u.Slots = append(u.Slots, "pre-push")
			u.Degraded = append(u.Degraded, hookWallLine(p.HooksDir, "pre-push", AbbrevHome(c.Dir), p.PrePushDegraded, p.PrePushVerdict))
		}
		if len(u.Degraded) > 0 {
			s.Unwalled++
		}
		s.Undeclared = append(s.Undeclared, u)
	}
}

// hookWallLine keeps the probe's own line for every case, and re-words the
// one the sweep can say better: an uninstalled slot here is almost always a
// repo the operator DECLARED and never installed into, and this caller —
// unlike a launch, which is already in the repo it is talking about — knows
// which repo to name in the remedy.
//
// The absence itself is the probe's verdict now, not a second stat of the
// same two paths (ranger-base-gw9o5). It was re-derived here because the
// probe called every absent slot foreign, which only this caller had been
// taught to correct; the launch said "foreign hook" about a file that was
// never there.
func hookWallLine(hooks, slot, repo, degraded string, v l3Verdict) string {
	if v == l3Uninstalled && hooks != "" {
		return fmt.Sprintf("L3 %s hook — %s — no hook installed at all; run `posse gates install-hooks %s`",
			slot, AbbrevHome(filepath.Join(hooks, slot)), repo)
	}
	return degraded
}

// ReportHookWall prints the sweep for the operator and reports whether it
// printed a finding. Silent when config declares no repo at all: an instance
// with no `beads_visibility:` block has made no claim for this to check, and a
// line about it in every promote and every watch loop is noise about nothing.
//
// THAT SILENCE NOW COVERS THE SIGHTED ARM TOO, and it is stated rather than
// fenced (ADR 0092 D10.3). A sighting is a box-wide fact and does not depend
// on this instance declaring anything, so an instance with no
// `beads_visibility:` at all prints nothing here about a sighted stale wall
// — while its `posse status` G12 row names it, which is where D10.3 puts the
// reading and the surface whose whole question is "does anything need a
// human". The alternative is a promote epilogue and a watch preamble in an
// instance that configured neither list, which is the noise this early
// return was written against.
//
// where names the caller in the clean line, because the whole point of this
// bead is that the check now fires somewhere; a reader who cannot tell it ran
// is back to trusting that it did.
func (a *App) ReportHookWall(w io.Writer, where string) bool {
	s := a.SweepHookWall()
	if s.Declared == 0 {
		return false
	}
	if s.Measured == 0 && s.Managed == 0 {
		fmt.Fprintf(w, "hook wall (%s): 0 of %d repo(s) in config beads_visibility: are present and git — nothing measured\n", where, s.Declared)
		// Which ones, and why. The count alone says the whole list went
		// unmeasured without saying what is now wrong with any entry of it,
		// and this is the branch whose reader is most likely to be holding a
		// config they are about to edit.
		hookWallSkipRows(w, s)
		// And the undeclared arm anyway: "nothing measured" is a verdict
		// about the config list, and a box whose declared repos have all
		// gone is exactly where the repos nobody declared are the whole of
		// what is left to say.
		reportUndeclared(w, where, s)
		return s.Unwalled > 0 || len(s.Sighted) > 0
	}
	if s.Measured > 0 {
		if s.Findings == 0 {
			// The DENOMINATOR and the list's name, because the line without
			// them reads as a verdict on the box and is a verdict on a config
			// list (ranger-base-9asz6): a clone nobody declared is swept here
			// by nothing, and carries the wall only if a session was launched
			// into it. Said on the clean line and not only on the degraded one
			// — the clean line is the one a reader trusts and stops reading.
			fmt.Fprintf(w, "hook wall (%s): %d repo(s) carry this binary's render — of %d declared in config beads_visibility:, which is every repo this sweeps; a clone that list does not name is swept by nothing\n", where, s.Measured, s.Declared)
		} else {
			fmt.Fprintf(w, "hook wall (%s): %d of %d repo(s) do NOT carry this binary's render\n", where, s.Findings, s.Measured)
			for _, r := range s.Repos {
				if len(r.Degraded) == 0 {
					continue
				}
				fmt.Fprintf(w, "  %s\n", r.Config)
				for _, d := range r.Degraded {
					fmt.Fprintf(w, "    %s\n", d)
				}
			}
			fmt.Fprint(w, "  nothing re-renders a repo that holds no session, so a stale wall there stays stale:\n"+
				"  re-render each from this binary and re-run `make verify-hook-freshness` in the posse checkout.\n")
		}
	}
	// THE REST OF THE DENOMINATOR (ranger-base-m97o0). The clean line above
	// carries a ratio — `1 repo(s) carry this binary's render — of 2 declared`
	// — and until this arm existed nothing printed the gap between the two.
	// The natural reading of that ratio is "one declared repo does NOT carry
	// the wall", which is a finding, and a finding is the one thing the clean
	// branch has just established there isn't. So every declared repo the
	// sweep did not measure is named here with its reason, in the shape the
	// Managed arm below already uses, and the arithmetic closes:
	// Measured + Managed + these == Declared.
	//
	// Not folded into the clean branch: the degraded branch prints a
	// denominator of Measured and so hides the same repos, and a reader there
	// is no better served by silence. The one branch that does not reach here
	// is `Measured == 0 && Managed == 0`, which prints these rows itself.
	if n := s.Declared - s.Measured - s.Managed; n > 0 {
		fmt.Fprintf(w, "hook wall (%s): %d of %d declared in config beads_visibility: were not measured at all — no verdict either way, and config outliving a checkout is not a stale wall\n", where, n, s.Declared)
		hookWallSkipRows(w, s)
	}
	// Printed rather than counted silently: a repo the operator declared and
	// posse deliberately does not install into is exactly the thing a reader
	// would otherwise go looking for a missing finding about.
	if s.Managed > 0 {
		fmt.Fprintf(w, "hook wall (%s): %d repo(s) dispatch from a managed hooks path — posse writes nothing there (ADR 0052)\n", where, s.Managed)
		for _, r := range s.Repos {
			if r.Managed {
				fmt.Fprintf(w, "  %s\n    %s\n", r.Config, r.Skip)
			}
		}
	}
	reportUndeclared(w, where, s)
	return s.Findings > 0 || s.Unwalled > 0 || len(s.Sighted) > 0
}

// hookWallSkipRows prints one row per declared repo the sweep did not measure
// and that is not Managed — the config key as the operator typed it, and the
// reason (`absent — no such directory`, `not a git repository`).
//
// The config key and not Dir: Dir is absResolve'd, so on a box whose home or
// temp root is behind a symlink it is not the string in the file the reader
// would go and edit.
//
// Managed rows are excluded because the Managed arm prints them with their own
// heading, which says the thing a reader needs about them and this heading
// does not: posse declines to write there, and nothing of ours is going stale.
func hookWallSkipRows(w io.Writer, s HookWallSweep) {
	for _, r := range s.Repos {
		if r.Managed || r.Skip == "" {
			continue
		}
		fmt.Fprintf(w, "  %s\n    %s\n", r.Config, r.Skip)
	}
}

// reportUndeclared prints the arm that can disagree with the declared list,
// and prints its own SCOPE whether or not it found anything
// (ranger-base-stb15). Both halves are deliberate:
//
//   - The roots, the depth and the directories it could not open are named on
//     the clean path too. This arm is a coverage check, and a coverage check
//     whose own coverage is unstated is the thing it was built to catch — one
//     level up, that is exactly what ranger-base-9asz6 was.
//   - A repo it found that DOES carry the wall is counted and not listed. It
//     is almost always a repo some session was launched into, which is the
//     other of posse's two routes working; the row that earns a reader's time
//     is the one with no wall in it.
//
// Its heading is `hook wall · undeclared (<where>)` and not `hook wall
// (<where>)`, which is a reader's distinction and a pin's: the watch preamble
// is pinned to sweep ONCE per loop by counting its heading in the loop's
// output, and a second arm wearing the first's heading reads as a second
// sweep.
func reportUndeclared(w io.Writer, where string, s HookWallSweep) {
	if !s.Scanned {
		// The identity sweep does not walk (sweepUndeclared's cost gate),
		// but it DOES read sightings, so the third arm still has something
		// to say and is not the walk's to suppress.
		reportSighted(w, where, s)
		return
	}
	var roots []string
	for _, r := range s.Scan.Roots {
		note := r.From
		if r.Skip != "" {
			note += "; NOT walked — " + r.Skip
		}
		if r.Dir == "" {
			roots = append(roots, "("+note+")")
			continue
		}
		roots = append(roots, AbbrevHome(r.Dir)+" ("+note+")")
	}
	// THE DEPTH IS NOT THE ONLY THING THE WALK WILL NOT GO PAST
	// (ranger-base-vtkv6). THREE classes are skipped in the descent, all
	// deliberate and all explained only in clonescan.go's own comment, which
	// nobody reading this report sees: a dot-prefixed directory entry is not
	// entered, a symlink to a directory is not followed — because a root the
	// operator names may link back into itself or into another root, and a
	// scan that is a verdict on coverage must not be the one thing on the box
	// that loops — and the descent STOPS at a working tree, because below one
	// is the repo's own content and walking it would be the whole cost of this
	// scan. Unstated, they made the residual below read as its own opposite:
	// that a working tree under a walked root is what it takes to be seen.
	// MEASURED 2026-12-26, this box: of three clones in one walk, the one
	// under `<root>/.scratch/…` and the one behind a symlinked directory were
	// both missed at a depth the walk reaches, while the plain one beside them
	// was found.
	//
	// THE THIRD was the residual of that fix and is ranger-base-5a9m3
	// (MEASURED 2026-12-27, this box, four clones in one walk of two roots):
	// a clone whose own working tree sits inside another clone's working tree
	// was missed while the outer one beside it was found, and a
	// `clone_roots:` entry that is ITSELF a checkout was reported as walked
	// while the clone buried under it was missed. That half is the sharper
	// one — it is not one entry's worth of blindness but a whole subtree's,
	// bought by how the operator spelled a root. Behaviour is unchanged and
	// was never wrong; what was wrong is only that the report claimed a scope
	// it does not have.
	//
	// THE FOURTH is ranger-base-ds3m9, and it is not in this sentence on
	// purpose: it is a claim the ROOTS LINE made rather than one this clause
	// omitted. A `clone_roots:` entry nested inside an earlier root was
	// recorded as "inside ~/X, already walked", which is false by exactly that
	// root's own depth — the descent's budget is counted from the OUTER root,
	// so the named root's subtree is reached only as far as what is left of it
	// (MEASURED 2026-12-28, this box: `clone_roots:` naming `<root>/a/b`, a
	// working tree at `<root>/a/b/c/d` missed, the identical tree under a root
	// that is NOT nested found). cloneScanNestedSkip prices that row in levels
	// now.
	//
	// AND THE FIFTH IS NOT TYPED HERE. Four readers found four omissions in
	// this one sentence, each by reading ScanClones and writing down what they
	// saw, which is a list whose completeness is a property of the last
	// reader's care. ranger-base-ds3m9 replaced that with a census:
	// clonescandrops_qa_test.go holds every branch of the root list and the
	// descent against either a clause printed here or a priced row, and reds
	// on a branch nobody priced, a row that outlived its branch, and a clause
	// this report stopped printing. Add a clause below when a new branch needs
	// one — but the thing that will tell you it needs one is that pin.
	scope := fmt.Sprintf("roots %s, depth %d, not entering a dot-prefixed directory entry, not following a symlink to a directory, and stopping the descent at a working tree — so a clone whose own working tree is inside another clone's working tree, or under a root that is itself a checkout, is not reached",
		strings.Join(roots, "; "), cloneScanMaxDepth)
	if len(roots) == 0 {
		scope = "no roots at all"
	}
	if s.Scan.Capped {
		scope += fmt.Sprintf("; the walk STOPPED at %d entries, so this reading is partial", cloneScanMaxEntries)
	}
	// A directory the walk could not open is a repo it cannot rule out, and
	// swallowing one would make a seat whose cage does not reach a root read
	// exactly like a box with no clones on it.
	if n := len(s.Scan.Unreadable); n > 0 {
		scope += fmt.Sprintf("; %d directory path(s) under them could NOT be read, starting at %s", n, AbbrevHome(s.Scan.Unreadable[0]))
	}
	// The sentence that carries the residual, on every run and in both
	// branches. It used to be this arm's own blind spot — "a clone with no
	// working tree under a walked root is seen by nothing here" — and
	// ADR 0092 D10.4 narrows it, because such a clone IS read now when one
	// of its own hooks has called this binary. What is left is the
	// intersection of all three sources' silences, and it is said in one
	// place (hookWallResidual) so the report and the install note cannot
	// drift into two claims.
	blind := hookWallResidual()

	if len(s.Undeclared) == 0 {
		fmt.Fprintf(w, "hook wall · undeclared (%s): no repo outside config beads_visibility: holds a working tree under the walked roots — %s. %s\n", where, scope, blind)
		reportSighted(w, where, s)
		return
	}
	fmt.Fprintf(w, "hook wall · undeclared (%s): %d repo(s) outside config beads_visibility: hold working trees under the walked roots — %d carrying no wall of ours\n", where, len(s.Undeclared), s.Unwalled)
	for _, u := range s.Undeclared {
		if len(u.Degraded) == 0 && u.Skip == "" {
			continue
		}
		trees := fmt.Sprintf("%d working tree(s) under those roots", u.Trees)
		if u.Example != "" {
			trees += ", e.g. " + AbbrevHome(u.Example)
		}
		fmt.Fprintf(w, "  %s — %s\n", AbbrevHome(u.Dir), trees)
		if u.Skip != "" {
			fmt.Fprintf(w, "    %s\n", u.Skip)
			continue
		}
		for _, d := range u.Degraded {
			fmt.Fprintf(w, "    %s\n", d)
		}
	}
	fmt.Fprintf(w, "  nothing declared these repos, so neither route installs in them: the launcher installs into the repo of a session's own launch dir, and the sweep above reads config beads_visibility:.\n"+
		"  the verdicts here are IDENTITY ONLY — whether a wall of ours is installed, not whether this binary's render still refuses, which the sweep above asks once for the binary.\n"+
		"  %s. %s\n", scope, blind)
	reportSighted(w, where, s)
}

// hookWallResidual is what NONE of G12's three sources reaches (ADR 0092
// D10.4), in one sentence and in one place.
//
// ONE PLACE because it is said in three: the undeclared arm's clean line,
// that arm's finding footer, and `posse upgrade`'s hook-wall note
// (hookWallScopeSentence). Three wordings of one residual are three
// different claims the day one of them is edited, and this residual's whole
// job is to be the sentence a reader trusts about what was NOT read.
//
// It is an intersection, which is why it reads as a list of conditions all
// holding at once. A checkout declared by any home is read by that home's
// sweep; one with a working tree under a walked root is read by the walk;
// and one whose own hook has called this binary since the writer shipped is
// read by its sighting. What is left over is a checkout that is none of the
// three — and the four ways the third can fail are named, because each has
// a different answer and only the operator can tell which one they are
// looking at.
func hookWallResidual() string {
	return "a checkout is read by NONE of the three sources only when all of these hold at once: no home declares it, it has no working tree under a walked root, and no hook of it has called this binary since the writer shipped — " +
		"because its copies predate the calls that writer rides in (the pre-push's since ranger-base-i4c9y; the commit guard's since ranger-base-ihp7y, and then only where the repo is stamped public), " +
		"or no hook of it has run at all since, or the record's write was refused (no posse on PATH, a cage granting no cache dir, a container seat with its own $HOME); " +
		"config `clone_roots:` adds roots and still covers the predating copies"
}

// reportSighted prints the third source (ADR 0092 D10.2-D10.4): repos that
// reported THEMSELVES, by a hook of theirs calling this binary.
//
// SILENT WHEN IT FOUND NOTHING, and that is the one place this arm does not
// copy the walk arm's "state your own coverage" rule. The walk's scope is a
// root list, a depth and a set of exclusions that a reader can act on by
// editing config; this arm's scope is the sentence above, which the walk arm
// already prints on every run in both of its branches — so a second copy
// under its own heading would be the same residual said twice, in a report
// whose whole failure mode is a reader who stops at the clean line.
//
// Its heading is its own (`hook wall · sighted`) for the reason the walk
// arm's is: the watch preamble is pinned to sweep ONCE per loop by counting
// the `hook wall (` heading, and an arm wearing that spelling reads as a
// second sweep.
func reportSighted(w io.Writer, where string, s HookWallSweep) {
	if len(s.Sighted) == 0 {
		return
	}
	fmt.Fprintf(w, "hook wall · sighted (%s): %d repo(s) on no list called this binary from their own hooks and carry a wall of OURS that is not this render — read from %d record(s)\n", where, len(s.Sighted), s.SightedRead)
	for _, u := range s.Sighted {
		fmt.Fprintf(w, "  %s — last seen running a hook in %s\n", AbbrevHome(u.Dir), AbbrevHome(u.Tree))
		for _, d := range u.Degraded {
			fmt.Fprintf(w, "    %s\n", d)
		}
	}
	// The cap, where the walk arm says the same thing about its own
	// (`Capped`): a bound that bound is a partial reading, and a partial
	// reading that looks complete is what this whole file is about.
	if s.SightedCapped {
		fmt.Fprintf(w, "  the read STOPPED at %d record(s), so this reading is partial\n", hookSightingsMax)
	}
	fmt.Fprint(w, "  these repos are on neither list — no home declares them and no working tree of them is under a walked root — so they are reported here only because a hook of theirs ran (ADR 0092 D10).\n"+
		"  a sighting is a HINT: the verdicts are this process's own identity probe of the repo, and a row is raised only for a slot that is OURS and is not this render — an uninstalled slot, a foreign hook and an absent repo raise nothing.\n"+
		"  re-render each from this binary: `posse gates install-hooks <repo>` in the home that owns its commit wall (ADR 0081 D1/D4).\n")
}
