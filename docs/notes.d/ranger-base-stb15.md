# A coverage check that states its own coverage

ranger-base-stb15, 2026-12-14. The residual of ranger-base-9asz6: posse's hook
wall is checked against the declared list and against nothing else, so a clone
crew seats commit in but nobody declared is invisible to it. 9asz6 established
why — posse reaches a repo's hooks dir by exactly two routes, a session
LAUNCHED into it and the sweep over `beads_visibility:`, and both are scoped to
a repo posse was told about — and made the sweep's clean line say so. What
still measured nothing was whether either list covers the repos crew seats
actually commit in.

## The decision, and what it costs

The bead listed four candidates. **(a), a search root, chosen — built so that
its zero-config behaviour is (b).** The two are the same mechanism with a
different root list: (b) is (a) with the root hard-coded to posse's own session
worktree root. So one arm ships both, and the only thing the operator's config
line changes is how much of the box it can see.

| | what it costs |
|---|---|
| **(a) a search root** — CHOSEN | one new OPTIONAL config key, `clone_roots:`, which posse never writes; a bounded walk at the two places `ReportHookWall` already fires; and a residual no root list can buy off — a clone with no working tree under any root stays invisible |
| **(b) walk posse's own worktree root** | this one with the extension point deleted. Its incompleteness is measured below, and it is not answered by walking wider — it is answered by the report naming its roots |
| **(c) observe at the seat (the L1 git shim)** | complete, and a change to the wall every crew seat's git goes through, on a report's account. Not taken, and not filed as a question either: with the key set to the one root holding this box's clones the coverage was 8 of 8, so (c) buys nothing here that a config line does not |
| **(d) a rule nothing enforces** | free, and already written down in 9asz6's fragment. Shipping only this would be shipping nothing |

The verdicts the new arm prints are **identity only** (`l3AskIdentity`), which
is the second cost and is said on every run. Identity is what catches the facts
this arm is about — nothing installed at all, a foreign hook holding the slot,
ours gone stale. The behavior half asks whether THIS BINARY's renderer still
refuses, which is identical in every repo and already asked once per sweep by
the declared arm; here it would be an exec of our own render per discovered
repo, over a set whose size is a directory rather than a config list.

## What was measured

MEASURED 2026-12-14, one box, against its live config, the declared sweep
unchanged beside it.

| roots | entries walked | repos found | undeclared | carrying no wall of ours |
|---|---|---|---|---|
| the session worktree root (no config key) | 24 | 2 | 1 | **1 of the 2** |
| plus one configured root | 85 | 8 | 4 | **2 of the 2**, plus a third |

The first row is (b), and it is exactly the shortfall the bead predicted: of
the two unwalled clones on this box it names one and misses the other, because
that other one's crew worktrees are at paths a seat chose by hand. The second
row closes it with one config line. The third repo the wider walk turned up was
not one of the two: it is another posse home's checkout, whose commit wall is
rendered by that home (ADR 0081 D2) — a true row, not a false one.

Price, same box and day, three runs each: the walk is **0.47–0.68 ms** over 24
entries and **1.75–2.00 ms** over 85, against **274–317 ms** for the whole
sweep it rides on — under 1% of it even at the wider root, because the walk
stats a directory entry and forks nothing, and stops AT a working tree instead
of descending into it. Probing the four discovered repos identity-only added
about 36 ms.

## What landed

- `internal/posse/clonescan.go`: the root list (`clone_roots:` added to the
  session worktree root, which is always walked), the walk, and
  `repoRootOfTree` — the pointer chain git itself writes, so thirty linked
  worktrees of one clone are one row and not thirty. Deliberately NOT
  `claudeMainRepoOf`: that function's contract is parity with a vendor's bundle
  at a pinned version, and sharing it would make a re-measurement of that
  bundle silently change which repos this arm reports. The two pointer helpers
  underneath are shared, so the dialect cannot drift even though the policy may.
- `internal/posse/hookfresh.go`: `sweepUndeclared` and `reportUndeclared`. The
  arm runs only on the `l3AskBoth` sweep — the identity sweep is the governance
  row's reading and ticks every 30s, and a filesystem walk on a 30s ticker is a
  price a reading may not charge — and a `Scanned` flag keeps that skip from
  reading as "nothing found". Its heading is `hook wall · undeclared (<where>)`
  rather than the sweep's own, because the watch preamble is pinned to sweep
  once per loop by counting that heading.
- `internal/posse/clonescan_qa_test.go` (arm 2), eleven pins. Eight mutations
  run against a copy of the tree, all eight RED: the clean line stripped of its
  scope; `clone_roots:` ignored; the walk descending into a working tree; the
  30s ticker walking the box; an unwalkable root dropped instead of named;
  linked worktrees not resolved to their clone; a failed `ReadDir` swallowed;
  and a tree reached by two overlapping roots counted twice.
- `examples/config.yaml`: `clone_roots:`, documented and shipped unset.

## The scope, which is the point

Every run of this arm names its roots, its depth, the directories it could not
open, and the one thing no root list can reach — printed on the CLEAN path too,
not only when it finds something. The unreadable half is not decoration either:
a root a caged seat's wall does not reach, or a mode the uid cannot open, would
otherwise read exactly like a box with no clones on it. That is
the second clause of the bead's DONE WHEN and it is not decoration: a coverage
check whose own coverage is unstated is precisely what ranger-base-9asz6 was,
one level up, and the way that bug stayed invisible was a clean line a reader
trusted and stopped reading.

Nothing here installs anything. A hook write in a repo nobody declared is a
write into a repository the operator never pointed posse at.

## Not closed here

- ranger-base-zbyk3
