# ADR 0104 — A replay runs in a tree no seat writes, and the session branch moves only after main has the commits

*Status: accepted 2026-12-27 (ranger-base-cfg3o) · owner: architect · builds on
ranger-base-ty6di (named input operand) · amends ADR 0087 D4/D5 (where the
check and the undo run) · implemented by ranger-base-rg6gy (substrate) and
ranger-base-mznb1 (this arm)*

## Context

`MergeSessionWork`'s replay arm (internal/posse/worktree.go) ran every step in
the SESSION tree, `t.Path`, which the seat writes: the rebase, the
generated-index reproduction (`refreshGeneratedIndex` commits there), the land
check (`runLandCheck` runs the base's script with `cmd.Dir = t.Path`), the base
check (`baseLandCheck` checks `wasAt` out in `t.Path`), and the block's undo
(`resetReplay`, `reset --hard pre` there). ranger-base-ty6di named the
rebase's INPUT to git. Its OUTPUT was still learned by asking `t.Path`
(`replaySwap`: `refSHA(t.Path, "HEAD")`), and that read is reachable by WALLED
seats, which write their own detached HEAD by design (ranger-base-pe5g5).

Read as a class rather than as one read: in a tree the seat writes, the seat
chooses

1. the replay's output sha,
2. the generated-index commit's sha,
3. the bytes the land check judges — a window of seconds and not one git call,
4. the bytes the base check judges, which can turn a red-over-green block into
   "the base was already red, landed unjudged", and
5. the tree id the verdict is recorded under (`revTreeID(t.Repo, t.Branch)`, a
   ref read).

Every operand this family closed so far (ranger-base-jkbol, -hpinu, -x6t0h,
-stxck, -ty6di) was closed by naming a value posse already held. These five
have no such value, because the tree IS the only place they exist.

ADR 0058 fact 4 (ranger-base-9u5zy) is not a cost against moving the replay.
Its cost was writes to the SESSION tree's git dir on every pass, which reset
the retire grace. A replay in another tree removes those writes. A blocked or
conflicted replay then touches the session tree not at all.

## Decision

**D1. The replay arm runs in a LAUNCHER-OWNED linked worktree of the repo**,
created detached at `from` for this landing under `<StateDir>/landing/run-*/tree`
— the same shape and the same helper as ADR 0088's landed-check tree (one
substrate, not two: `launcherTree`, internal/posse/launchertree.go) — and
removed with `git worktree remove --force` when the arm returns, by every
path. StateDir is in no seat's grant (ranger-base-6akzw). The rebase
(`<base> <from>`), `continuePastGeneratedIndex`, `refreshGeneratedIndex`,
`landCheckGate`, `baseLandCheck` and the conflict handling all run there.

**D2. Every value the arm acts on is a sha posse holds or a read of the landing
tree.** `replayed` is the landing tree's HEAD after the regen step. The verdict
is keyed on `revTreeID(repo, replayed)`. No read of `t.Path` and no read of
`refs/heads/<branch>` decides what lands.

**D3. The session is written only after main has the commits**, in this order:
`merge --ff-only replayed` in `t.Repo` (unchanged, still the base's CAS). Then,
if `t.Path`'s HEAD is attached to the branch, detach it where it stands (no
file change). Then `update-ref refs/heads/<branch> <replayed> <from>`, git's
CAS on posse's own expected value. Then put the tree on the landed tip:
`checkout <branch>` for an attached session, or `checkout --detach <replayed>`
for one recorded detached on purpose (`PrepareSessionHead`). A CAS that fails
(the seat moved its branch) leaves the branch where the seat put it and says
so. Main already holds exactly what the gates read, and the next pass replays
whatever is new. A checkout that refuses (dirt) leaves the tree detached and
says so, and the retire keeps it.

**D4. A block is "the branch was never moved".** ADR 0087 D5's guarantee
becomes structural, so `resetReplay` and its "could not be undone, landed
unjudged" arm are deleted. A retry (base moved under the ff) replays
`from = replayed` again in the same landing tree, and the session is untouched
until one attempt lands.

**D5. The landing root is refused as a grant** the way the wall root is
(ADR 0100 D1/D2(a)), in both directions, and the seatbelt render likewise, so
no PID `writable:` extra can hand a walled seat the tree. ADR 0088's
landed-check root takes the same refusal, because its verdict has the same
shape. (Implemented in slice 1 as `refuseLauncherTreeGrant`, which answers for
both roots at both seat renders; that slice's close records four measured
divergences from this wording.)

## Consequences

- **Population**: a walled seat can no longer reach any operand of the replay
  arm. An unwalled seat (same uid, no wall) still can, by finding a `MkdirTemp`
  path inside a seconds window. That is the family's accepted population — it
  can write `refs/heads/main` itself — so the result is narrowed, not closed,
  and this record says so.
- **Cost**: MEASURED 2026-12-27 (linux 7.2.15-1-omarchy, git 2.56.0, go 1.27.3,
  loadavg 8.5–17, this repo at 2398 files / 41M): `worktree add --detach`
  0.12s, remove ~0.1s. The land check's go cache is partly keyed on the source
  DIRECTORY: `go build ./...` was 7.36s cold, 0.53s warm in the same dir, and
  2.92s with the same bytes in a new dir; `go vet ./cmd/...` was 1.53/0.08/0.55s.
  Today's land check already runs in a new directory per session, and ADR
  0087's 7.1–9.0s was measured on fresh `git archive` exports, so a per-landing
  tree is cost PARITY with the priced design, plus about 0.2s of git inside the
  lock.
- The session tree stops being written by blocked, conflicted or hung replays.
  A hung rebase strands a launcher tree that this landing discards on its way
  out, not a seat's tree that needs `rebase --abort` by hand —
  `rebaseHangReason`'s wording changed with it, and so did the two conflict
  sentences and `landCheckRefusal` ("reset" became "the branch was never
  moved"). MEASURED 2026-12-27 (same box and git): `git worktree remove
  --force` over a tree part-way through a conflicted rebase exits 0 and takes
  the tree, its `rebase-merge` state and its administrative directory with it,
  leaving the session branch and the session tree byte-for-byte untouched. That
  is why no arm calls `rebase --abort` any more.
- **`<common>/worktrees/` gains transient entries.** ADR 0088's trees already
  transit there, and every enumerator of that dir (seatimport.go, trust.go,
  retire) skips launcher trees by the marker file slice 1 added
  (`isLauncherTree`).
- One residual, named rather than fixed: `attachForReplay` still checks the
  session branch out when the tree's HEAD is detached, so a walled seat's
  blocked landing writes that tree's HEAD file once, above the attempt loop.
  Its two named consumers — `resetReplay`'s undo and the reproduction's commit
  — are exactly what D1 moved, so the attach now has none; the GUARD is the
  load-bearing half and stays either way. Filed as ranger-base-jrv7p.

## Alternatives rejected

- **(b) Rebase a launcher-owned REF, then swap.** It closes read (1) only and
  leaves (2)–(5) in the seat's tree, at the cost of a new ref namespace, three
  git calls and a cleanup arm on every failure path. It narrows the one read
  ranger-base-cfg3o named and none of its siblings.
- **`git replay --onto`** (no worktree; prints the new tip). It is the clever
  one: the output is stdout, a value posse holds, with no tree at all. But the
  land check judges BYTES and `continuePastGeneratedIndex` resolves a conflict
  in a tree, so a tree is needed anyway. Adding a second replay engine beside
  it buys nothing over D1.
- **A STABLE per-repo landing tree** (warm go cache). MEASURED above at roughly
  2.4s of build per landing saved. It carries state across landings
  (`index.lock` from a killed git, ignored files, sequencer dirs), and each of
  those needs a self-heal arm. A fresh tree has none of them. This is the exit
  hatch if lock time is ever measured as the bottleneck (ADR 0087's own
  trigger).
- **Keep the session tree, add read-back sanity checks** (`replaySwap`'s
  reach-the-base guard, a patch-id read-back). A seat with object write can
  `commit-tree` onto the base, and ranger-base-cfg3o MEASURED patch-id changing
  under a clean adjacent-context rebase (`af0bdd08…` → `13d9afb6…` in a
  20-line fixture, the base moving inside the replayed commit's 3-line diff
  context). These are checks, not binds, and they still read the tree.
- **Run the replay in the session tree with the seat frozen** (SIGSTOP or a
  lock). It needs liveness knowledge posse does not have for every runtime, and
  an unwalled seat ignores a lock.

## Lineage

| date | bead | change |
|---|---|---|
| 2026-12-27 | ranger-base-cfg3o | designed; held off the tree while the hole was open (operator ruling 2026-11-11) and committed by the slice that closes it. Slices cut as ranger-base-rg6gy and ranger-base-mznb1 |
| 2026-12-27 | ranger-base-rg6gy | D1's substrate and D5: one `launcherTree` lifecycle with the root a parameter, landedcheck.go on it with no behaviour change, `refuseLauncherTreeGrant` over both roots in both wall mechanisms, and the `<common>/worktrees` enumerator census. Four measured divergences, each pinned, in that bead's close |
| 2026-12-27 | ranger-base-mznb1 | D1–D4 at the replay arm: the landing tree cut per landing, `replaySwap`/`replayTipRefusal`/`resetReplay` deleted, `replayedTip` and `moveSessionOntoLanded` in their place, the land check and base check handed the landing tree and `replayed`. One divergence, named in D3's consequence: the session-move sentence takes `o.Reason` or `MergeOutcome.SessionWarning` by what `landed()` measures, because a branch the CAS refused is genuinely unlanded and a tree that would not check out is not |
