# ranger-base-jrv7p — the replay's detach guard stopped attaching

`MergeSessionWork`'s replay arm asked one question of the session tree before
it replayed, and `attachForReplay` was two things wearing one name:

```go
if tip := refSHA(t.Repo, "refs/heads/"+t.Branch); tip != head {
        cause = "...the two hold different work..."          // the GUARD
} else if _, err := git(t.Path, "checkout", t.Branch); err != nil {
        cause = "..."                                         // the ATTACH
}
```

The guard refuses a replay over a tree whose own HEAD holds work the branch
does not. The attach checked the branch out when the tree's HEAD was merely
detached AT the branch tip — safe by construction (no ref moves, nothing
reachable stops being reachable), and named in the function's own header as
what `resetReplay`'s undo and `refreshGeneratedIndex`'s commit both need to
find.

It has no consumer left, and the function is a guard now with the checkout and
its two error arms deleted. It is `replayDetachRefusal`, which is what it does.

MEASURED 2026-12-27, this box (linux 7.2.15-1-omarchy, go 1.27.3, git 2.56.0),
from this bead's worktree.

## Who serves the two consumers now

**Both answers are true in order, and the second is the one in the tree.** This
section is the reading taken on 2026-12-27 before ADR 0104's replay arm landed
(ranger-base-mznb1, `ad853eef`); that landing then went in first and this
change reached `main` through the merge-back replay the last section records.
So: ranger-base-ty6di had already made the attach dead, by the mechanism below,
and ADR 0104 D1/D4 then moved or deleted both consumers outright —
`refreshGeneratedIndex`'s commit runs in the launcher's own landing tree, and
`resetReplay`'s undo is gone, a block never moving the branch at all. The
attach was dead twice over by the time it was dropped, and the committed
header names the second reason because it is the one a reader of today's code
can follow.

The reading as it was taken follows. It was not the landing-tree work the bead
was filed expecting: that had not landed yet, and both consumers still ran in
the session tree, exactly as the header described them. What had already made
the attach dead is ranger-base-ty6di, one bead earlier on the same function:

- the rebase is handed its start — `git rebase <base> <from>` — so git
  switches to `from` **detached** and the branch is left where it was, whether
  or not anything attached beforehand;
- `replaySwap` then moves the ref onto what the replay left and puts HEAD back
  on the branch, in one step (`update-ref` with a compare-and-swap, then
  `symbolic-ref HEAD`).

Both consumers run on the far side of that swap: `refreshGeneratedIndex`'s
second call and, inside the land check, `resetReplay`. Neither is reachable
when the swap refuses — `replaySwap` returns a refusal and the arm returns with
it — so there is no path on which one of them meets a detached tree that the
attach would have prevented. That property is already asserted, and those two
are already named as the reason for it, by arm 15 of `landingtip_qa_test.go`
(`TestQALandingTipSwapsTheBranchOntoWhatTheReplayLeft`).

So the attach's whole remaining effect was the state of the tree between the
guard and the rebase, which nothing reads.

## What it cost

One `HEAD` file write per BLOCKED landing of a walled seat.

A seat behind an OS wall commits on a detached HEAD by design
(`PrepareSessionHead`, ranger-base-pe5g5), and `spliceDetachedWork` puts the
branch onto that work before any gate runs — so such a seat reaches the guard
with its two tips AGREEING, which is exactly the arm the attach ran on. Every
landing of one that then went on to refuse had already rewritten the session
tree's `HEAD`, while moving not one sha. A blocked or conflicted replay is
meant to touch the session tree not at all.

And it is not an arbitrary file. ADR 0058 fact 4 denominates the retire grace
in writes to the tree's own git dir — "index, HEAD, logs under
`.git/worktrees/<session>/`" — so a landing that REFUSED also pushed the retire
of the tree it refused out by another `retire_tree_after:` (default 1h). The
dead weight was not only dead; it was holding a retired seat's tree open on
every pass that could not land it.

MEASURED, over the fixture below on the pre-change code: `HEAD` read
`ref: refs/heads/posse/s-1` after a refusal where the session left
`4382f1ae68e63933b4640f229c8ec7f258c8eab3`.

## The pin, and why it is a file and not a sha

A sixth arm on `TestTheReplayCarriesTheBranchOverADetachedSessionTree`
(`worktree_test.go`, arm 2) — the test that already holds this function's five
other claims. The attach moved no commit, so every assertion that test already
makes is green over it in both directions; what changed is one file, so the arm
reads the file:

- a designed detach (`checkout --detach`, the record stamped, the commit made
  off the branch, the splice carrying the branch onto it);
- the base moves, so the landing goes down the replay arm;
- a `pre-rebase` hook that exits 1 — the cheapest honest stand-in for every
  obstacle that stops a replay before it has touched anything (a full disk, a
  lock, a bad object). git leaves no rebase state and makes no `HEAD` write of
  its own, which is what makes the claim readable: whatever `HEAD` says
  afterwards is what the landing wrote and nothing else;
- the refusal is the one that names no merge, and `HEAD` is byte-identical.

The assertion is made on every refusing arm, so the two that never reached the
attach are its controls. Red before the change on the new arm alone, green
after; the five existing arms are green over both.

The `ref move alone` arm is the other half of the evidence: it lands a detached
tree whose cure was `branch -f` and nothing else, and it is green before and
after — so the landing did not depend on the attach having run.

## Wording that moved with it

- the refusal no longer says `git rebase` moves HEAD instead of the branch,
  which has been false since ranger-base-ty6di named the operand. It says what
  is true now: the replay carries the BRANCH, so the tree's own commits are
  replayed by nothing and the swap carries the branch off them.
- `mergeBlockedCases`' row for it keeps its name and takes the new arm
  substring (`has a DETACHED HEAD at`). The two-way census over that table
  reads 30 sentences and 30 cases, unchanged either side.
- `replayStartRefusal` and `replaySwap` each said the attach had put the tree
  on its branch. The first now names the `from` operand; the second was deleted
  by ADR 0104 D3 before this landed, and what re-attaches in its place —
  `moveSessionOntoLanded` — already says so for itself.

## The rename

The function's name was the last thing this bead's prescription left open, and
it is renamed rather than kept: `replayStartRefusal` is its neighbour (so were
`replayTipRefusal` and `replaySwap` when this was written; ADR 0104 D3 deleted
both), and a guard called `attachForReplay` reads as the load-bearing thing the
bead title says it is not. The sixteen references are comments; the
`discovered-from` chain's fragments keep the old name, which is what a dated
record is for.

## How it landed

Through the merge-back replay, under ranger-base-otpyl: ranger-base-mznb1
(ADR 0104 D1–D4) landed on `main` first and rewrote the same function's header
and four of the five other sites this change touches, so `main` and this commit
conflicted in `internal/posse/worktree.go` and nowhere else. The replay kept
every behavioural change — the checkout and its two error arms gone, the
rename, the new refusal sentence and arm substring, the sixth test arm — and
re-pointed the prose: three of the seven conflicting hunks were ones ADR 0104
had already written without the attach, so `main`'s wording was taken whole,
and the rest name the landing tree and `moveSessionOntoLanded` where this
commit, written a day earlier, named `replaySwap` and `resetReplay`. One
commit in, one commit out.
