# ranger-base-stxck — the replay rebases the tip the gates read

`MergeSessionWork`'s REPLAY arm reads the branch once more just above its
attempt loop:

```go
pre := refSHA(t.Repo, t.Branch)
```

The source comment there calls it the record ADR 0087 D5 needs — the sha
`resetReplay` puts the branch back at when the land check blocks, read once
rather than per attempt so a block on the third attempt still restores the
seat's tip. That is true, and it is not all `pre` is. `attachForReplay` has
just put the session tree ON this branch, and `git rebase` replays whatever
HEAD names: so the commits the rebase rewrites, and therefore the commits the
fast-forward lands, are the ones at `pre`. Nothing compared it to `tip` — the
sha every content gate in the pass read (`parkedLanding`, `landingGateReason`,
`constitutionOnBranch`, `credentialOnBranch`, `beadlessOnBranch`).

Found by reading, while fixing ranger-base-x6t0h one operand over. The race was
not demonstrated.

MEASURED 2026-12-27, this box (Linux 7.2.15, go 1.27.3, git 2.56.0), from this
bead's worktree.

## The reading

The population is ranger-base-jkbol's, for the third time: a seat that can
write its own `refs/heads/<branch>` — a shim or degraded seat — and is alive at
landing. It points the branch at its own commit anywhere between the gates'
read and the `pre` read. Then:

- `pre` is the seat's commit, because a read says what the ref IS and never who
  moved it;
- the rebase replays that commit onto the base, and `o.Rebased` is set;
- every operand ranger-base-x6t0h added downstream is SATISFIED. The rebase
  left a tip this pass genuinely made, `rebased` is a correct reading of it,
  the re-read matches it, and `replayTipRefusal` returns "". The replay was
  honest about its own output; the input was never read;
- `landCheckGate` compiles the session tree, which now holds the replayed
  files, and says nothing about whose commits they were;
- `merge --ff-only <replayed>` puts them on the base.

The commit no gate in this pass read is then on main, carrying whatever the
seat put in it: a credential literal, a constitution edit, a beadless commit —
the shapes the rest of this file exists to refuse.

**THE WINDOW IS THE WIDEST OF THE THREE.** ranger-base-hpinu's and
ranger-base-x6t0h's are milliseconds between two consecutive git calls in one
goroutine. Between the gates' tip read and this one sit the park read, the
landing gate, `notOnBase`, three content gates, the first
`refreshGeneratedIndex`, a failed `merge --ff-only`, `equivalentOnBase`, the
dirt read and `attachForReplay` — every one of them a git call, several of them
a diff over a range.

A walled detached seat cannot reach it: its branch moves only by
`spliceDetachedWork`, which takes the tree's HEAD. Only the replay arm is
affected. P3 hardening, fixed because the fix is one string compare and not
because the window was argued about.

## The invariant was already true

Which is what makes this a compare and not a mechanism. Nothing in
`MergeSessionWork` legitimately moves the branch between the two reads:

- `spliceDetachedWork` runs ABOVE the tip read (worktree.go ~1873, the tip at
  ~1921), so a detached tree's work is already on the ref the gates read.
- `refreshGeneratedIndex` is the one thing on this path that moves the ref on
  purpose, and `regenTip` has already reassigned `tip` to the commit it made.
  On the replay arm that call is almost always a no-op — `reaches` is false,
  the base moved, which is why we are here — and in the one case where it is
  not, the pass's own tip moved with the branch.
- `attachForReplay` only checks the tree's HEAD out, and only when the branch
  ALREADY names the exact commit that HEAD names. It never writes a ref.

So `pre != tip` is a foreign move, and `replayStartRefusal` says so.

## What the fix does not carry, and why

- **No reset**, which is ranger-base-x6t0h's reasoning said once more:
  `resetReplay` would discard whatever commit the branch is now at — a commit
  this pass cannot attribute, which is the one thing the launcher must never
  throw away. Nothing lands, the branch is left as it is for a human to read,
  and the next pass resolves a fresh tip and runs every gate over it.
- **No distance cross-check.** `regenTip` keeps `reaches` and
  `rev-list --count` beside its sha compare because there the launcher's own
  commit sits `n` past the gates' tip and both numbers are known. Here the
  expected distance is ZERO — the branch has not legitimately moved at all —
  so the sha compare is not merely the cheapest reading, it is the whole
  question.
- **Asked before the loop, not per attempt.** Where the replay begins is a fact
  about this pass and the same for every attempt; a later attempt's branch is
  the previous attempt's own rebase output.
- **One sentence for all three refusing arms** (the wrong sha, a branch that
  does not resolve, a `tip` that could not be read), by `regenTip`'s rule:
  they differ in what the parenthetical says and not in what was decided, and
  every merge refusal needs a case in `mergeBlockedCases` a fixture can
  actually drive.

The two unreadable arms are asked ABOVE the compare rather than left to it.
The caller guarantees a non-empty `tip` today, so this fails closed against a
caller that stops: two empty strings are equal, and a compare left to decide
that would take any branch at all. An empty operand reached through the default
also renders a refusal naming a sha that is not there, which a reader cannot
act on.

## The positive control

`TestQALandingTipRefusesAReplayOfCommitsNoGateRead` (landingtip_qa_test.go arm
14) is the finding, driven: the seat's own child of the tip the gates read,
written onto the branch with `commit-tree` and `update-ref`, which is the whole
of what a seat with ref write needs. Its tree is the read tip's, so nothing
about the content tells it from a landing that would be fine, and the arm
asserts the two operands a weaker reading would have used are both satisfied —
it REACHES the read tip and sits exactly one commit past it, so neither an
ancestry check nor a distance check would refuse it. The same arm drives both
unreadable operands, which is arm 11's standing lesson: on the sibling call the
operand that was never read went unwitnessed and nothing in the suite said so.

Arm 13 is the accept arm and the reason this is a fix and not a fence: the
ordinary landing starts where the gates read, and so does the one landing on
this arm where the pass's tip is the reproduction's commit rather than the
gates' first reading.

MUTANT 1, MEASURED 2026-12-27: `replayStartRefusal` returning `""` outright,
which is the pre-fix reading byte for byte at its one caller, nothing else
changed. Arm 14 reds with `the replay would start at 81ad75bd…, which is a
seat's commit and not the a6260799… every gate in this pass read`; the
`mergeBlockedCases` row reds with `the replay accepted 612338f5… as the tip the
gates read, so this arm was not reached`; and
`TestQAEveryMergeRefusalSentenceHasACase` reds on both halves of its two-way
match (28 sentences, 29 cases). Arm 13 stays green under it, as an accept arm
must.

MUTANT 2, MEASURED 2026-12-27: the two unreadable cases dropped, so an empty
operand falls to the default. Arm 14's last block reds twice, printing the
refusals the default renders — `(it is at 2ff1d62cb418 and every gate in this
pass read )` and `(it is at  and every gate in this pass read 2ff1d62cb418)`.

Both restored, re-run green.

`replayStartRefusal` has one caller, so mutant 1 is the pre-fix landing path
exactly: anything outside these arms sees the behaviour it saw before this bead.

## The class, on this call path

Every read of `refs/heads/<branch>` that a landing acts on is now checked
against a commit this pass can name:

| read | checked by | bead |
|---|---|---|
| the gates' tip, read once and threaded | read once from the ref the merge moves | ranger-base-jkbol |
| the unreplayed arm's re-read after the reproduction | `regenTip` | ranger-base-hpinu |
| the replay arm's tip the rebase starts from | `replayStartRefusal` | this bead |
| the replay arm's re-read before the fast-forward | `replayTipRefusal` | ranger-base-x6t0h |

The other two reads of that ref in the file are not landings and are checked
where they stand: `spliceDetachedWork`'s runs above the gates, and
`attachForReplay`'s is compared with the tree's HEAD and refuses the replay
when they differ (ranger-base-wg4z1).
