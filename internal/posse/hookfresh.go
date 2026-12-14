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
// and the hole was that nothing said which repos that covers. What still
// measures nothing is whether the declared list covers the repos crew seats
// actually commit in; that needs a list posse does not have and is
// ranger-base-stb15.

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
func (r HookWallRepo) Findings() []HookWallFinding {
	out := make([]HookWallFinding, 0, len(r.Degraded))
	for i, line := range r.Degraded {
		f := HookWallFinding{Line: line}
		if i < len(r.Slots) {
			f.Slot = r.Slots[i]
		}
		out = append(out, f)
	}
	return out
}

// HookWallSweep is what one pass over the configured repos found.
type HookWallSweep struct {
	Repos    []HookWallRepo
	Declared int // entries in beads_visibility:
	Measured int // of those, present and git
	Findings int // of those measured, carrying at least one degraded slot
	Managed  int // of those present and git, dispatching from a managed path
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
	return s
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
		return false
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
	return s.Findings > 0
}
