# ranger-base-x6t0h — the replay arm's re-read names the commits this pass made

`MergeSessionWork`'s REPLAY arm re-reads the branch at the last moment before
its fast-forward, for the reason ranger-base-jkbol gives on the other arm: the
gate under it judges the session TREE, so the branch ref and what is judged are
one commit there and need not be one by the time git is asked to merge. Reading
the ref and landing the SHA is what makes "what is judged and what lands are
the same bytes" a property of the code rather than of the window.

The read was `replayed := refSHA(t.Repo, t.Branch)`, compared to nothing. A
read says what the ref IS; it never says who moved it. ranger-base-hpinu gave
the unreplayed arm's re-read the commit `commitGeneratedIndex` made and
required byte-equality with it; this arm discarded that sha on purpose
(`regen, _, why := refreshGeneratedIndex(t)`) and said so in a source comment,
because one operand is not enough here — see "Two operands" below.

Found by reading ranger-base-hpinu's neighbouring call site, like hpinu itself
was found by reading. The race was not demonstrated.

MEASURED 2026-12-27, this box (Linux 7.2.15, go 1.27.3, git 2.56.0), from this
bead's worktree over main at 70a04b68.

## The reading

The population is ranger-base-jkbol's: a seat that can write its own
`refs/heads/<branch>` — a shim or degraded seat — and is alive at landing. It
points the branch at its own commit in the window between the rebase (or the
reproduction on the far side of it) and that `refSHA`. Then:

- the re-read returns the seat's commit, because it returns whatever is there;
- `landCheckGate` runs AFTER the read and judges the session tree, which still
  holds the replayed FILES, so it reads one commit while the merge takes
  another — the gate cannot stand in for the compare;
- `merge --ff-only <that sha>` puts the seat's commit on the base.

The commit no gate in this pass read is then on main, carrying whatever the
seat put in it: a credential literal, a constitution edit, a beadless commit —
the shapes ranger-base-jkbol closed on every other reader of the landing path.

A walled detached seat cannot reach it: its branch moves only by
`spliceDetachedWork`, which takes the tree's HEAD. The window is the
milliseconds between two consecutive git calls in one goroutine, and only on
the replay arm. P3 hardening, fixed because the fix is a string compare and not
because the millisecond was argued about.

## Two operands, one of them empty at a time

The reason this was a bead and not a line in hpinu's fix: the unreplayed arm
has exactly one commit it may be at, and the replay arm has two.

- When the second `refreshGeneratedIndex` committed a reproduced index, the
  commit this pass made is the sha it returns (`made`) — already threaded, and
  this arm now keeps it.
- When it committed nothing — every landing in a repo that ships no generator,
  and most of the rest — the commit this pass made is the tip the REBASE left,
  and nothing recorded it. `git rebase` prints no sha, and
  `continuePastGeneratedIndex`'s resolution commits as well, so the only place
  that tip can honestly be taken is straight after the rebase returns.

So `rebased := refSHA(t.Repo, t.Branch)` is read immediately after the rebase
(before the second `notOnBase`, which is the first line that could let anything
else move the ref), and `replayTipRefusal` checks the re-read against `made`
when there is one and against `rebased` otherwise. The expected tip is
therefore exactly one sha here too, and `made` takes precedence precisely
because a branch sitting at `rebased` AFTER that commit was made is a branch
the commit has been taken off — the stale index `regenTip` refuses to land on
the other arm, with `o.Regenerated` claiming otherwise.

## What the fix does not carry, and why

- **No distance cross-check.** `regenTip` keeps `reaches` and
  `rev-list --count` beside its sha compare because there the launcher's own
  commit sits `n` past a tip the gates read and both numbers are known. Here
  the rebase REWROTE the range: nothing on this path knows how many commits the
  replay produced, and a count computed from the thing being checked is not a
  check.
- **No reset.** `resetReplay` puts the branch back at `pre` when the land check
  blocks. Doing that here would discard whatever commit the branch is now at —
  a commit this pass cannot attribute, which is the one thing the launcher must
  never throw away. Nothing lands, the branch is left for a human to read, and
  the next pass resolves a fresh tip and runs every gate over it.
- **One sentence for both refusing arms** (the wrong sha, and a tip that could
  not be read at all), by `regenTip`'s rule: they differ in what the parenthetical
  says and not in what was decided, and every merge refusal needs a case in
  `mergeBlockedCases` a fixture can actually drive.

It is asked BEFORE `landCheckGate`, which is the expensive call on this path
and has nothing to say about a branch standing at a commit this pass did not
write.

## The positive control

`TestQALandingTipRefusesACommitTheReplayDidNotMake` (landingtip_qa_test.go arm
9) is the finding, driven: the seat's own child of the replayed tip, written
onto the branch with `commit-tree` and `update-ref`, which is the whole of what
a seat with ref write needs. Its tree is the replay's own, so nothing but the
sha distinguishes it from a landing that would be fine. Its second half drives
the other direction — the reproduction's commit taken off the branch — which is
why `made` wins over `rebased`.

There is no distance operand to assert still holding, which is arm 7's
mechanism and is the difference between the two arms: the old re-read here
required nothing at all, so any sha that resolved was taken.

Arm 8 is the accept arm and the reason this is a fix and not a fence: both
expected tips are taken, or every replay landing in the shop refuses.

MUTANT, MEASURED 2026-12-27: `replayTipRefusal` returning `""` outright, which
is the pre-fix re-read exactly, everything else as it is now. Arm 9 reds with
`the re-read took e57720bd…, which is a seat's commit and not the 0aac15bb…
this pass replayed`, and the `mergeBlockedCases` row reds with
`the re-read accepted e182f535…, so this arm was not reached` — the re-read
RETURNED the seat's commit, which is the finding. Arm 8 stays green under it,
as an accept arm must. Restored and re-run green.

`replayTipRefusal` has one caller, so the mutant is the pre-fix landing path
byte for byte: anything outside these two arms sees the behaviour it saw
before this bead.

## Not closed here

- ranger-base-stxck
