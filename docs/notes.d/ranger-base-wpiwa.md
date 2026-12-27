# ranger-base-wpiwa — verify-after under a freeze (ADR 0102 D4)

*2026-12-26 · from ranger-base-3ye0z, on ranger-base-miei8's store and
ranger-base-6moz5's gate*

## What landed

`verifyRoundGroups` (internal/posse/verifyafter.go) partitions the pending
closes on two keys now, not one: the verify rounds their lineages have spent
(ranger-base-rffxq) and the set of frozen labels they carry (ADR 0102 D4).
`fileVerifyBead` appends that set to the bead it files.
`FreezeScope.FrozenLabels` (freezegate.go) is the one reading of the set, and
`frozenLabel` — the gate's single answer — is now its first element rather
than a second walk of the same freezes.

## Why the label and not just the grouping

A verify bead filed from a frozen close is **already frozen** by D3's one hop:
verify-after files it `--deps discovered-from:<the close>`, and the close
carries the label. So "the verify bead is frozen" was never what D4 buys.

What it buys is the hop after that. The verifier files its findings
`discovered-from:<verify bead>` (ADR 0006 §6 requires it), and D3 is one hop,
never transitive — which is a measurement, not a simplification (a transitive
walk froze 3 open beads out of scope through 16-23 hops on the design
snapshot). Without the label on the verify bead the finding sits **two** hops
from the labelled close and is not frozen at all. That is the exact chain ADR
0102's Context describes: a frozen close, a verify bead the sweep never saw, a
finding filed from it, and a seat hired onto frozen work.

The grouping is not separable from the label. A batch mixing a frozen close
with an unfrozen one can carry the label no way round — labelling it freezes
the unfrozen close's verification, not labelling it breaks the chain — so the
partition is what makes the label honest.

## Why the close's own labels and not FrozenBy

D4's wording is "a close that carries a frozen label", and two things make
that the right read rather than a shortcut:

- The chain closes with own-labels alone for the generation the incident ran
  through, because posse itself puts the label on every verify bead.
- `FrozenBy` costs a `bd list --all --json` per store, and verify-after runs
  **inside the launcher lock** (ADR 0011 §1). D5 prices that read for the fire
  loop, which holds nothing. Paying it here would lengthen the lock every
  pass a freeze is in force.

**The residual it accepts, stated:** a finding is frozen by inheritance and
carries no label of its own, so when a seat that was already running closes
it, verify-after sees a close with no frozen label, and the verify bead for
THAT close is neither labelled nor frozen. One generation past the chain the
incident ran through. Nothing latches, and a label added by hand anywhere in
the chain restores every bead below it. It is in ADR 0102's Consequences
residual list and in D4's Realized note.

## What the surfaces say

Two lines gained a clause, and neither says anything on a pass that froze
nothing — which is the "an unfrozen pass files exactly what it files today"
half of the bead's done-when:

- the held-partial-batch line gains `, each frozen under <labels>`. Each
  group holds its own tail (`verify_batch_age`), so a mixed pass prints two
  hold lines for one repo; without this they are the same line twice.
- the filed line gains `— frozen: <labels> (ADR 0102 D4; filing is not spend,
  a thaw releases it)`.

## Verified

`make fmt-check`, `go build ./...`, `go vet` over all three arms, and the D4
arms (`internal/posse/verifyafterfreeze_test.go`, arm 3) green; then the full
`make test`.

### Mutation check

Seven mutants, each planted into the committed tree and restored from it
(scratch script, not tracked). Every one is caught, and no two are caught by
the same single arm:

| mutant | reds |
|---|---|
| `verifyRoundGroup.Key` drops the frozen set | 4 arms — the partition unit test, both integration splits, and the hold line |
| `fileVerifyBead` appends no freeze label | the two label arms |
| `fileVerifyBead` stops deduping the label it adds | the `qa,debt` collision arm |
| `FrozenLabels` answers in the BEAD's label order | the order arm, the partition unit test, the two-freeze split |
| the held partial batch stops naming the freeze | the hold-line arm |
| the filed line stops naming the freeze | the mixed-batch arm |
| `FrozenLabels` returns `[]string{}` instead of nil | the order arm |

The first mutant is the one worth reading: at `verify_batch: 2` over two
frozen and two unfrozen closes the **count** of filed beads is 2 either way —
what grouping decides is *which* closes share a bead. So the arms assert the
create argv (`create verify 2 closes: u-1, u-2` and `… f-1, f-2`, never `u-1,
f-1`), not the count.

## Scar: a mutation script that restored from the wrong HEAD

The first run of that script restored with `git restore --source=HEAD` while
the work was still **uncommitted**, which reverted both source files to the
pre-D4 tree and lost every edit. The test file survived only because it was
untracked. Commit first, then mutate, then restore from the commit that holds
the work — and have the script say so when a mutant planted nothing, which is
the symptom a wrong restore shows on the *next* mutant.
