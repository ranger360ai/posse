# ranger-base-hpinu — the landing's re-read names the commit it is waiting for

`regenTip` (worktree.go) is the one re-read on `MergeSessionWork`'s unreplayed
arm: `refreshGeneratedIndex` commits the reproduced notes index ON the branch,
after every gate has read the tip, so the ref has to be read again or the
fast-forward would drop the commit it just made (ranger-base-7h8k4's defect,
with `o.Regenerated` claiming otherwise — ranger-base-jkbol fix 4).

It took the new tip when `reaches(moved, tip)` held and
`rev-list --count tip..moved` was the number of commits the reproduction
reported. Both of those say how FAR the ref moved. Neither says WHICH commit it
moved to — and `commitGeneratedIndex` knew the answer the whole time and threw
it away.

Found during the ADR 0092 D5 re-verify of the dcac80c4..d7cbe23e install
(ranger-base-x5fyb), which shipped ranger-base-jkbol's fix 4.

MEASURED 2026-12-26, this box (Linux 7.2.15, go 1.27.3, git 2.56.0), from this
bead's worktree over main at 4ef08fab.

## The reading

A seat that can write its own `refs/heads/<branch>` — a shim or degraded seat,
the same population ranger-base-jkbol names — points the branch at its own
one-commit child of the tip the gates read, in the window between
`commitGeneratedIndex`'s `git commit` and `regenTip`'s `refSHA`. Then:

- `reaches(moved, tip)` holds: the seat's commit is a child of that tip.
- `rev-list --count tip..moved` is 1, and the reproduction made 1 commit.
- So the re-read returns the seat's commit, and `merge --ff-only <that sha>`
  puts it on the base.

The commit no gate in this pass read is then on main, and what it carries is
whatever the seat put in it: a credential literal, a constitution edit, a
beadless commit — the shapes ranger-base-jkbol closed on every other reader of
the landing path.

What it needs is a live, unwalled seat racing the landing of its own branch,
and only on a landing where the notes index needs reproducing at all. A walled
detached seat cannot write its branch ref: its branch moves only by
`spliceDetachedWork`, which takes the tree's HEAD. The window is milliseconds
between two consecutive git calls in one goroutine, and the race was neither
demonstrated by the finding nor by this fix — P3 hardening, fixed because the
fix is two string compares and not because the millisecond was argued about.

## The fix

1. `commitGeneratedIndex` returns the sha it made: `git rev-parse HEAD` in the
   session tree, read straight after its own `git commit` and before
   `clearHookLeftovers`, which stages and unstages but never moves HEAD. HEAD
   is the branch tip there because `refreshGeneratedIndex` asked
   `symbolic-ref HEAD` before calling at all. An unreadable HEAD is an error
   and not an empty sha passed on — the caller restores and refuses, by the
   rule every gate on this path keeps.
2. `refreshGeneratedIndex` returns it: `([]string, string, string)` — the
   generated paths, the sha of the commit it made (`""` exactly when it
   committed nothing), and the refusal.
3. `regenTip` takes it as `want` and refuses unless `moved == want`. The two
   distance halves stay as a cross-check and not as decoration: `want` says
   the ref is at the commit this pass made, and the ancestry and the count say
   that commit sits exactly `n` past the tip the gates read — which answers a
   move the sha compare alone would miss, a ref moved BEFORE
   `commitGeneratedIndex` ran, making the launcher's own commit a child of a
   stranger's with `want` byte-equal and the commit underneath it unread.
   Three reads, one question each.

The refusal keeps the one sentence `regenTip` has always had, for the reason
ranger-base-jkbol gives: its arms differ in what the parenthetical says and
never in what was decided, and every merge refusal needs a case in
`mergeBlockedCases` a fixture can actually drive. The new parenthetical names
both commits — where the branch is, and what this pass committed — so a reader
of the bead can tell the two apart without the launcher's log.

## The positive control

`TestQALandingTipRefusesAnotherCommitTheSameDistancePastTheReadTip`
(landingtip_qa_test.go arm 7) is the finding, driven: the seat's own child of
the read tip, written onto the branch with `commit-tree` and `update-ref`,
which is the whole of what a seat with ref write needs. Its tree is the read
tip's own, so nothing but the sha distinguishes it from a landing that would be
fine. The arm asserts both distance operands still hold before it asks, which
is what makes it a test of the sha compare and not of something downstream.

Mutant: `case moved != want:` disabled, everything else as it is now. The arm
reds with `the re-read took 7afefefe, which is a seat's commit and not the
7daea353 this pass committed` — the re-read returned the seat's commit, which
is the hole, and nothing else in internal/posse reds with it. Restored and
re-run green.

Arm 6, the accept arm, passes unchanged once it is handed the commit it is
asserting about, which is the branch tip it already read.

## Not closed here

- ranger-base-x6t0h
