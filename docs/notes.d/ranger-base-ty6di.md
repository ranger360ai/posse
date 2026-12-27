# ranger-base-ty6di — the replay is handed the commit it replays

`MergeSessionWork`'s REPLAY arm ran this, once per attempt:

```go
gitAsLauncher(t.Path, "rebase", t.Base)
```

`git rebase <base>` names no commit. It replays `<base>..HEAD`, resolved inside
git at its own invocation, and `attachForReplay` has just put the session tree
ON its branch — so the commits it rewrites, and the commits the fast-forward
then lands, are whatever `refs/heads/<branch>` holds at that moment.
ranger-base-stxck had added a compare just above the attempt loop
(`replayStartRefusal`, `pre` against the tip every content gate read). That
compare reads a sha. The rebase reads the ref again.

Found by reading, while verifying ranger-base-stxck's close under
ranger-base-p269b. The race was not demonstrated; a fixture of the two forms
side by side was.

MEASURED 2026-12-27, this box (linux 7.2.15-1-omarchy, go 1.27.3, git 2.56.0),
from this bead's worktree.

## The reading

The population is ranger-base-jkbol's, for the fourth time: a seat that can
write its own `refs/heads/<branch>` and is alive at landing. What makes this
operand different from its three siblings is that it is not a window to win.
The siblings are a read, then an act, with the act on a sha; this one is a
read, then an act **on the ref the read came from**. A seat looping
`git update-ref refs/heads/<branch> <its commit>` does not have to land inside
any interval: whichever pass comes next resolves its commit, replays it, and
fast-forwards it onto the base, with every content gate having read something
else. That is check-then-act (CWE-367) in its plain form, and the field's
answer to it is not a narrower window — it is to stop resolving the name at use
time.

Nothing downstream catches it, which is ranger-base-stxck's own argument one
operand further on: the rebase handed a seat's commit replays THAT and leaves a
tip this pass genuinely made, so `rebased` is correct, `replayTipRefusal`
returns "", and `landCheckGate` compiles the result but blocks only where the
replay is red and the base green — which a credential literal, a constitution
edit or a beadless commit is not.

MEASURED, one fixture both ways, with the branch pointed at a seat's own child
of the read tip after the gates read:

- `git rebase <base>` replays the seat's commit — and `git merge --ff-only`
  puts it on the base, carrying the file the seat added.
- `git rebase <base> <tip>` replays the tip the gates read, leaves the branch
  where it was, and leaves HEAD detached at the result. The seat's commit is
  still on the branch, replayed by nothing.

## The fix

`git rebase <base> <from>`, where `from` is a sha this pass holds: the tip the
gates read on the first attempt, and the previous attempt's own validated
output on every attempt after it. git switches to it itself, detached.

That costs the ref. ranger-base-wg4z1 measured what a detached replay does
downstream — the output on no ref at all while the fast-forward takes a branch
the rebase never moved, one unreferenced commit per pass and no landing ever —
so `replaySwap` moves the branch afterwards, with
`git update-ref <ref> <new> <old>` and `<old>` the sha this pass handed over.
`symbolic-ref` then puts the tree back on its branch, which
`refreshGeneratedIndex` and `resetReplay` both require.

**It is the same compare-and-swap git makes for itself.** MEASURED: an
*attached* `git rebase <base>` whose branch moves mid-replay fails with
`cannot lock ref 'refs/heads/work': is at <theirs> but expected <ours>` — git
resolves the operand once and will not update a ref that moved under it. The
defect was never that half. It was that git's expected value came from a ref
the seat can write, and posse's own compare could not reach the resolution.
Now the expected value is posse's.

MEASURED in a linked worktree, which is what a session tree is:

| the branch when the swap runs | `update-ref` | what lands |
|---|---|---|
| the sha the replay started from | exit 0 | the replay, by `merge --ff-only` |
| a seat's own commit | exit 128, naming both shas | nothing |

The re-attach is free: HEAD and the branch are the same commit by then, so the
HEAD file is rewritten and `git status` is clean afterwards.

## What the fix does not carry, and why

- **The compare above the loop stays.** It is the cheap answer — it refuses
  before a rebase runs at all — and it is where ADR 0087 D5's `pre` is checked.
  What it is not, and what this bead renames it, is the bind.
- **No patch-id read-back**, which this bead's own description offered as its
  second fix direction: assert that `<base>..<rebased>` is what the gates read,
  by patch-id. MEASURED and rejected: a clean, conflict-free rebase whose base
  moved within the replayed commit's three-line diff CONTEXT changes that
  commit's patch-id (`af0bdd08…` → `13d9afb6…` over a 20-line fixture), so the
  compare refuses landings nothing is wrong with. In this repo adjacent edits
  are the common case — `continuePastGeneratedIndex` exists because one
  generated file collides on nearly every pair of branches — and a blocking
  gate that reds on them would have to be landed by hand, every time, forever.
  A zero-context patch-id would survive that reading at the price of
  reimplementing `git patch-id` or piping two children through posse's `git()`,
  and it is not needed: naming the operand answers the question outright.
- **No reset**, which is this family's standing rule said once more: a branch
  the swap refuses is left where it is, because the commit on it cannot be
  attributed by this pass and a launcher that discards work it cannot attribute
  is worse than one that lands nothing. The replay's own output stays on the
  tree's detached HEAD, where the next pass's `attachForReplay` reads it and
  says the two hold different work.
- **One sentence for all three refusing arms**, by `regenTip`'s rule: they
  differ in what the parenthetical says and not in what was decided, and every
  merge refusal needs a case in `mergeBlockedCases` a fixture can drive.

## The positive controls

- `TestQALandingTipSwapsTheBranchOntoWhatTheReplayLeft` (landingtip_qa_test.go
  arm 15): a real rebase run the way the code runs it, then the swap — the
  branch moves to the replay, the tree comes back onto the branch, the tree is
  clean.
- `TestQALandingTipRefusesToSwapOntoABranchSomethingElseMoved` (arm 16): the
  finding, driven. The seat's commit is written onto the branch with
  `commit-tree` and `update-ref`, which is the whole of what such a seat needs;
  the swap refuses, the seat's commit is still on the branch and the replay is
  still on the tree's HEAD. Its two further arms drive the operands that were
  never read, which is arm 11's standing lesson.
- `TestQATheLandingReplayIsHandedTheCommitItReplays` (arm 17) is the argv,
  pinned over the source, and it is the only reading that can tell the fixed
  code from the broken code: the defect was that NO posse-side value named the
  operand, so there is nothing for a behavioural fixture to compare. The
  obvious fixture does not exist either — MEASURED, a `pre-rebase` hook that
  moves `refs/heads/<branch>` runs AFTER git has resolved it, and git then
  refuses its own ref update — so the window is not reachable from a hook at
  all. Arms 10 and 12 are the standing precedent for pinning a chain over the
  source where the alternative is pinning a race's timing.

## Mutants

MEASURED 2026-12-27, each restored and re-run green afterwards:

| mutant | what reds |
|---|---|
| the start dropped from the rebase's argv (the pre-fix operand) | arm 17, naming the argument count — and three `mergeBlockedCases` rows, because the attached rebase then moves the branch itself and every swap refuses |
| `update-ref` without its `<old>` operand | arm 16, and the new `mergeBlockedCases` row |
| `rebased` rebuilt as `refSHA(t.Repo, t.Branch)` after the swap | arm 12, naming the operand, plus the refusal census and two rows |
| `from = replayed` dropped, so later attempts resolve the ref again | arm 17 (one assignment, want two) and the three-attempt row, which sees two |
| the `symbolic-ref` re-attach dropped | arm 15, and the land-check row, which lands UNJUDGED over a detached tree |

The last is the one worth keeping in mind: the re-attach is not tidying. Over a
detached tree `resetReplay` refuses, and `landCheckGate` lands the replay
unjudged rather than reporting a block it could not realize.

## The class, on this call path

ranger-base-stxck's table, with the row this bead adds — and the column that
matters is not which read is checked but whether the thing ACTED ON is a sha:

| the operand | how it is named | bead |
|---|---|---|
| the gates' tip | read once from the ref the merge moves, and threaded | ranger-base-jkbol |
| the unreplayed arm's re-read | `regenTip`, against the commit the reproduction made | ranger-base-hpinu |
| the replay's starting tip | compared by `replayStartRefusal`, and **handed to git** | this bead |
| the replay's output onto the branch | `update-ref <new> <old>`, git's own compare-and-swap | this bead |
| the re-read before the fast-forward | `replayTipRefusal`, against the sha the swap wrote | ranger-base-x6t0h |
| the sha the fast-forward takes | `merge --ff-only <sha>`, never the name | ranger-base-jkbol |

Every one of them is now a value this pass can name at the moment it acts,
except where the next section says otherwise.

## Not closed here

- ranger-base-cfg3o
