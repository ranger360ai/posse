# The replay runs in a tree no seat writes (ADR 0104 D1–D4)

ranger-base-mznb1, 2026-12-27. Slice 2 of ranger-base-cfg3o, on slice 1's
substrate (ranger-base-rg6gy). ADR 0104 is the decision; this is what landing
it cost and what was measured on the way.

## What moved

`MergeSessionWork`'s replay arm (internal/posse/worktree.go) cuts a
launcher-owned linked worktree for the landing — `newLauncherRun` +
`(*launcherTree).add(from)`, root `landingWorkDir(a)`, removed by the
deferred `done()` on every return — and runs the rebase, the
generated-index reproduction, the land check, the base check and the conflict
handling in it. The session tree is read for its tip and nothing else until the
base has the commits.

Three functions went away and two arrived:

| gone | why | what replaced it |
|---|---|---|
| `replaySwap` | nothing moves the session's branch before the base has the commits | `moveSessionOntoLanded` (D3), after the ff |
| `replayTipRefusal` | the branch is not what the replay wrote to, so a re-read of it decides nothing | `replayedTip` (D2), one read of the landing tree's HEAD |
| `resetReplay` | a block never moved the branch, so there is no undo to run or to fail | a comment block at its old site in landcheck.go |

`continuePastGeneratedIndex`, `commitGeneratedIndex`, `refreshGeneratedIndex`,
`baseLandCheck` and `landCheckGate` each take the tree as a parameter now.

## Two shape decisions the bead asked to be stated

**D1: explicit `tree string` parameters, not a copied `SessionTree`.** The copy
is the smaller diff at the CALL sites and the wrong one at the callees: three of
them keyed logic on the tree being ON the branch — `refreshGeneratedIndex`
guarded `symbolic-ref --short HEAD == t.Branch`, `baseLandCheck` refused a tree
whose HEAD was not the branch, `continuePastGeneratedIndex` committed through
it — and in a detached landing tree every one of those would have returned
"nothing to do" silently, which is the worst available failure. A copy would
have made the bodies lie while compiling. So their bodies had to change
whatever the plumbing was, and once they had, a parameter is what they wanted:
`refreshGeneratedIndex` takes `onto`, the branch its tree's HEAD must name or
`""` for a tree that must be DETACHED, so the guard still exists and now
asserts the landing's own invariant.

**D2: both reads deleted, not reduced.** `replayedTip` keeps one check — the
tip reaches `wasAt`, the commit this attempt handed the rebase — because that
is a statement about THIS pass and not a re-read of anything. Everything else
`replayTipRefusal` did was comparing a ref the seat can write with a sha, and
`replaySwap`'s whole body was that swap.

## One divergence from the ADR's wording

D3 says a failure to put the session on the landed tip is reported and kept.
It does not say through which field, and the first cut put it in a new
`MergeOutcome.SessionWarning` on the premise that the landing had happened.
That is right for one of the two arms and wrong for the other, and only a
measurement tells them apart:

- the tree would not check the landed tip out — the base holds every commit the
  session had, `landed()` measures `Merged`, and a merge-back bead over work
  that landed is ranger-base-g2xf's false strand report. ⚠.
- the compare-and-swap refused — something else put a commit on that branch,
  the base does not hold it, and `landed()` measures exactly that. The same
  sentence stays in `Reason`, the outcome is `Blocked`, and a human is asked to
  read a commit this pass could not attribute.

So the arm produces one sentence and asks `landed()` which channel it belongs
in. Without that, the first green run of the headline pin reported the landing
as blocked with `landed()`'s "the work is unreferenced and a retire would lose
it" — a sentence that is false on its face there, since the branch does reach
the commit.

## MEASURED

All 2026-12-27, linux 7.2.15-1-omarchy, git 2.56.0, go 1.27.3, on this box.
Probe scripts are in this session's scratchpad (not tracked); each reading
below is reproducible from the sentence that describes it.

**D3's order is the decision, and the negative case is what proves it.**
`git update-ref refs/heads/<b> <new> <old>` **succeeds, exit 0**, while `<b>`
is checked out ATTACHED in a linked worktree — git does not refuse it. What it
leaves is a worktree reading `M  f` for a path the new commit changed, with the
OLD bytes on disk, and a following `git checkout <branch>` is a **no-op**
(exit 0, status still `M  f`) because HEAD already names the branch. That is a
session tree permanently reporting a modification nobody made, which the next
landing's own dirt check then blocks on. Detached first, the same fixture came
out clean: HEAD at the landed tip, `f` holding the new bytes, `git status`
empty. Detaching an already-detached HEAD is exit 0 and a no-op.

**The CAS refusal, in git's own words**: `cannot lock ref 'refs/heads/sess': is
at <theirs> but expected <ours>`, exit 128, with main already holding
`replayed` and the seat's commit left exactly where it was.

**A dirty checkout refuses and keeps the dirt**: `checkout` exits 1 naming the
file, HEAD stays detached, the modification is still there to read.

**`git worktree remove --force` over a conflicted rebase: exit 0.** It takes
the tree, its `rebase-merge` state and its administrative directory, and leaves
the session branch and the session tree byte-for-byte untouched. This is why no
arm calls `rebase --abort` any more — the conflict arm, the hang arm and
`rebaseHangReason`'s wording all changed with it.

## The pins, and the mutant each one kills

Four decisions, four mutants, each run against the landed code and each red.
(`landcheck_test.go` and `landingtip_qa_test.go` are arm 2; the mutants were
applied to a copy, run under `-run`, and reverted — the script is in the
scratchpad.)

| mutant | pin that reds |
|---|---|
| `landCheckGate(t, t.Path, …)` — the check back in the seat's tree | `TestTheReplayIsJudgedInATreeTheSeatCannotWrite` ("the base never took the replay", the planted bytes failing the check) and `TestABlockedReplayNeverWritesTheSessionTree` ("a replay that fails the repo's own check over a green base LANDED") |
| `tip := revTreeID(t.Repo, t.Branch)` — the verdict keyed on the ref | `TestTheReplayIsJudgedInATreeTheSeatCannotWrite` ("the verdict was filed under the tree the SEAT planted") |
| the detach dropped from `moveSessionOntoLanded` | `TestALandedReplayPutsTheSessionOnTheLandedTip` (`D  seed.txt` in the session tree after a clean landing) |
| `update-ref` without its old-value operand | `TestTheReplayIsJudgedInATreeTheSeatCannotWrite` ("the swap moved the branch off the commit the seat planted") |
| every step back in `t.Path` | all three of the above, plus both AST arms of landingtip_qa_test.go |

The headline pin's seam is the repo's own land check: the fixture's
`scripts/posse-land-check` logs its `$PWD` and the bytes it was handed, plants
a commit on the session tree's branch, and writes a working file — which is
exactly the window a real check opens, a whole program's worth of it, between
the rebase and the fast-forward. `TestABlockedReplayNeverWritesTheSessionTree`
asserts the no-write claim the way ADR 0058 fact 4 reads it: shas, the branch
reflog, the worktree's HEAD reflog, a clean status, and `landingWorkDir(a)`
empty afterwards.

## What is not closed here

- ranger-base-jrv7p
