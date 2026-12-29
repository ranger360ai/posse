# ADR 0105 — The reopen census reads the first-parent chain, because a delta walk is only sound over a line

*Status: accepted 2026-12-28 (ranger-base-iqzqb) · owner: architect · from
ranger-base-i2vhy F1, which came from ranger-base-wb1hn verifying
ranger-base-pk9pd · amends nothing · implemented by the bead cut below*

## Context

`ReopensFromGit` (internal/posse/scorecard.go) is the census behind
`closed-no-reopen`. ranger-base-pk9pd replaced its per-revision content walk
with a streamed delta walk: one running id→status map, updated from each
commit's `+`/`-` lines, a reopen counted when a `+` line is not closed and the
map said closed. To keep a merge's net change visible it added
`--diff-merges=first-parent`, and that flag turns git's history
simplification off. The walk now selects `--full-history`'s revision set:
15 more commits than the old walk on the live store (holden, 2026-12-28).

The bead asked a question about meaning: should a reopen that exists only on
a side branch, discarded by a merge, count? Measuring showed the question
behind that one. **A single running map is a model of one line of trees.**
Feed it two branches interleaved by date and the map stops being any tree the
repo ever had. Each side commit's diff is applied on top of the other branch's
state, and the merge's first-parent diff does not undo it.

MEASURED 2026-12-28, git 2.56.0. Three four-to-five-commit fixtures, every
merge a porcelain `git merge`. Both Go walks were driven through the pin's own
child half (`TestQAScorecardReopenStreamChild`). A Python replica of the delta
walk was checked against the Go one on all three fixtures, and it was the
only way to run a third revision set without editing the code:

| fixture | what happened | per-revision (old) | streamed, shipped | streamed, `--first-parent` | truth on the kept history |
|---|---|---|---|---|---|
| discard | x-2 reopened on main; x-1 reopened on a side branch that `-s ours` discards | 1 | **2** | 1 | 1 |
| phantom | y is never closed on main; a side branch closes it, `-s ours` discards that; main then retitles y, still open | 0 | **1** | 0 | 0 |
| kept | w reopened on a side branch and the merge keeps it; v closed on main and the merge keeps it | **2** | 1 | 1 | 1 |

"phantom" is the deciding row. The shipped walk scores a reopen of a bead
that was never closed on main at the moment it was counted. Its only close was
on a branch nobody kept, and the "reopen" is a retitle. That is not the
defensible answer that "a reopen happened and the history records it". No
reopen happened anywhere. "kept" shows the old walk was no baseline either:
it chained two sibling shas as though they were parent and child, and scored
a reopen of v that never happened. pk9pd's own comment admits as much
("a branchy one was already approximate here").

Live store of record, MEASURED 2026-12-28 at ref 69cf3b70, with the replica:
shipped is 2307 revisions, 7 reopens over 7 ids. `--first-parent` is
2292 revisions, the **same 7 reopens over the same 7 ids**. 2292 is also the
old walk's count. Wall time was 74s against 80s at a one-minute load of
10.8-17.7, so cost is not a factor. The store has one merge touching the
census: a join of a second host's pre-cutover history, first parent the
host's own chain. No other store on the box has any (two have zero merges,
two redirect to the store of record). So today's agreement is luck of shape,
as the bead said, and the decision costs no live count.

## Decision

**D1. `ReopensFromGit` selects the first-parent chain of the ref:
`--first-parent` in the log argv, with `--diff-merges=first-parent` kept
explicit.** Every listed revision's diff is then taken against the revision
listed before it, or against a commit that is TREESAME to it on the census
path, so the running map equals the census at every step. Every counted
transition is between two trees the ref's own line recorded. A merge
contributes its net change against the line, once. That keeps rangerhq-boco's
reason for the flag (a merge's change must be in the walk) without the
interleaving.

The meaning that follows, stated so nobody re-derives it: **`closed-no-reopen`
counts reopens in the history the repository kept, read along its main line.**
A reopen on a branch whose merge kept it counts once, at the merge. A reopen
on a branch whose merge discarded it does not count, because the record that
survived says the bead stayed closed. The answer to the bead's question is
**no**.

**D2. `removedBeads`, `readdsID` and `sameRemoval` (internal/posse/beadloss.go)
keep their argv unchanged.** They hold no running state. Each `-` line is a
real removal against that commit's own first parent, whatever order git lists
it in, so the revision set cannot make them incoherent. Their extra reach is
in the direction that mechanism wants. A removal seen only on a discarded
branch is an id bd still resolves, which the caller already drops. A re-add
seen only on a discarded branch makes `sameRemoval` say "two removals", the
noisy alarm its comment already chooses over a quiet one. Narrowing them to
first-parent would trade a filtered false alarm for a ledger sha
(`deleted.jsonl` records the side commit) that the walk can no longer see.
The two walks share a flag for different reasons, and the reasons now answer
differently.

## Consequences

- The shipped count does not change on any store on this box today (MEASURED
  above). It changes only on a history with a merge on the census path.
- **Residual, accepted:** a transition that nets out inside a merged-in
  segment is invisible. If a bead is reopened and reclosed on a side branch,
  or on main while a merge-back's first parent was the seat's branch (a
  "foxtrot" merge), the merge's net diff shows no change. That undercounts,
  and only on a shape where the line itself never shows the bead open. No
  store here has that shape: zero foxtrot merges on the census path. ASSUMED
  it stays rare, because stores are written by `bd sync` straight to their
  own line and not through seat branches.
- pk9pd's "Ordering is `--reverse` over git's own output" paragraph in
  scorecard.go becomes true unconditionally. The implementation replaces its
  "branchy … approximate" sentence with this ADR's path.
- ranger-base-i2vhy's linear-fixture guards (its F2 and F3, in flight on
  that bead when this was written) are unaffected, as that bead intended:
  on a history with no merge, `--first-parent` selects the same revisions.

## Alternatives rejected

- **Keep the shipped full-history walk ("count it, the history records
  it").** That was a defensible answer to the question as asked. But the
  shipped walk does not implement it: "phantom" scores a reopen nobody made.
  Implementing it honestly needs the next option.
- **Full history done right: one state map per branch, each commit diffed
  against its parent's map, topological order.** This is the clever one, and
  it is the one I wanted. It answers "yes" coherently. But it holds a map per
  live tip, needs `--parents` and fork and merge bookkeeping, and a kept
  side-branch reopen appears twice (at the side commit and in the merge's net
  diff). That forces a dedup rule, which is a second invented mechanism stacked
  on the first, to buy a count that differs from D1's on zero stores here.
  Revisit only if a store grows real branch traffic on its census path.
- **Return to git's default simplification (the old revision set).** That set
  still contains both sides of any merge that is TREESAME to neither parent,
  so a delta walk over it is incoherent the same way, only less often. And it
  follows whichever parent is TREESAME, which can be the SIDE parent, so even
  its "line" is not the ref's main line.
- **Return to the per-revision content walk.** It is wrong on "kept" and
  costs the memory pk9pd removed (its pin, `TestQAReopenCensusDoesNotRead…`,
  holds the budget).
- **`--first-parent` for the beadloss walks too, for symmetry.** Rejected in
  D2: symmetry is not a reason when one walk has state and the other does not.
