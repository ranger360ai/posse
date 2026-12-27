# The one-hop freeze predicate and the dispatch gate (ranger-base-6moz5)

ADR 0102 D3 and the dispatch half of D5: `internal/posse/freezegate.go`,
`Bd.Lineage`, the gate in `Dispatcher.Run`'s fire loop and in `LaunchBead`.
Landed 2026-12-26, on ranger-base-miei8's store (D1-D2). A freeze is a stop
now; before this it was a file nothing read, and the verb said so.

The store slice is `state/freeze/<label>.yaml` and two verbs. This slice is
one predicate with two callers and one report:

    FrozenBy(dir, id, labels) -> (label, viaParent string, held bool)

frozen if the bead carries a frozen label, or if its DIRECT `discovered-from`
parent does. One hop. `blocks` is never followed — a block is an ordering, not
where the work came from.

## The edge filter is a whitelist, and the live store is why

ADR 0102's table names three edge types: discovered-from, blocks,
parent-child. MEASURED 2026-12-26, this box, `bd list --all --json` over 4,658
beads, there are **five**: discovered-from 5,289 · blocks 676 · related 3 ·
blocked-by 1 · caused-by 1 · parent-child 0. An exclusion written against that
table — "anything but `blocks`" — would have followed three edge types nobody
had decided about. D3's question is "where did the work come from" and exactly
one edge answers it, so the filter names that one and drops the rest.

## The gate on today's live store

MEASURED 2026-12-26, same read, the predicate run offline over the snapshot.
The coordinator's hand sweep has already put two freeze labels on beads — 34
beads under one and 7 under the other — and no PID routes either, so `posse
freeze <label> "<why>"` would take them as typed: the hand-built freeze is one
command per label away from being the real thing.

**Neither label is named here, or in the ADR.** A freeze label spells the scope
it was armed for, and the scope is a repository whose name this public tree does
not carry — the same rule under which the design bead named neither sibling
repo (AGENTS.md, "a finding in ANOTHER repository"). `bd list --all --json`
answers them to anyone who needs them.

| reading | value |
|---|---|
| open beads in the store | 120 |
| open beads the ONE-HOP rule holds | 41 |
| …of those, carrying a freeze label themselves | 40 |
| …inherited one hop, which the hand sweep's labelling missed | 1 |
| open beads a TRANSITIVE walk would hold beyond the labelled set | 3 |
| open beads with a `discovered-from` parent absent from the read | 0 |

The inherited one is the whole case for the mechanism: the hand sweep labelled
40 and the gate holds 41, with no seat copying anything. The transitive 3
reproduces the ADR's own rejection figure ("3, reached through 16-23 hops") on
a snapshot taken three weeks later. And the fail-closed arm holds nothing
today, which is what it should cost on a healthy store.

**The read's price has moved and the ADR's number is stale.** D5 prices the
gate at one `bd list --all --json` of 0.32s over 4,590 beads. MEASURED
2026-12-26 on this box over 4,658 beads, 17 MB of JSON: 1.02s, 1.10s then
1.46s, at a one-minute load average of 26-27 with two sibling seats running
full suites beside mine, after a first reading of 0.86s at a lower load. So
price the gate at about a second per fire pass while a freeze is in force,
not a third of one — still one fork per pass, still nothing when no freeze is
set, and the figure tracks the store's growth rather than this change.

## Why one hop is the whole design and not a simplification

ADR 0102 D3's measurement, which this slice only implements: lineage here runs
median depth 3, p99 60, max 73. A transitive walk froze 3 open beads that were
out of scope through 16-23 hops with only the labelled roots, and 24 with every
in-scope bead labelled — almost all of them batched verify beads that mix
repositories. One hop froze 0 out-of-scope open beads on the same snapshot.

One hop reaches the whole chain the ADR was written for because the middle link
is posse's own: a seat files its finding `--deps discovered-from:<verify bead>`
and verify-after puts the freeze label on the verify bead it files (D4,
ranger-base-wpiwa, landed later the same day). So the finding is one hop from a
labelled bead, never two. Between this landing and that one the chain needed
its middle link labelled by whoever armed the freeze; it does not now.

## "If a parent cannot be read" is three readings, and all three hold

D3 writes one case and the realization reads three, which is stated in the ADR
as a Realized note rather than left in the code:

- a named parent the read did not hold — the written case;
- the bead's OWN row absent from a read that otherwise worked. posse then
  cannot know whether it has a parent at all, which is the same question one
  step earlier;
- the store's read failing outright. Every bead from that store is held, and
  reported as ONE line for the store, because on the 173-bead queue this ADR
  was written for the per-bead form is the wall the report exists to avoid.

All three are a SKIP in ADR 0029 §3's sense: nothing is written, nothing
latches, the next pass reads the store again. The held line says so.

**The widening is what makes an empty lineage read fail closed**, and that is
why `Bd.Lineage` deliberately does not take ADR 0071 D2's empty-read
discriminator (`emptyIsReadable`) the way `listIssues` does. A read that comes
back `[]` holds every bead in the queue, because no bead's own row is in it —
which is stronger than any discriminator the call could take, and costs no
second fork on the ordinary pass.

Holding a whole store's queue is the expensive half. It is bounded twice: it
costs nothing unless a freeze is in force at all, and a freeze in force is a
human having said "dispatch nothing for X". When posse cannot tell whether a
bead is in that scope, honouring the stop is the only reading that cannot
reproduce ADR 0102's Context — a seat-hour spent building and committing a fix
for frozen work.

## Where the gate went, and the three readings of "per pass"

In `fireLoop`, not in `Run`. That is the one choke point both the fire pass and
every refill run — ADR 0011 §5's launch share is realized there for the same
reason — and it settles all three readings of D5's "per pass" at once:

- a freeze set while a rolling `--watch` Run is gathering holds the NEXT
  refill, rather than waiting for the next pass. Every other brake in that path
  re-reads rather than remembers (refire's own comment);
- the lineage read is once per store per fire pass, not once per bead, which at
  0.32s a read is the difference between a gate and an outage;
- inside a refill the per-label lines go into that refill's tally instead of
  onto the log (`skipNf`, refillreport.go), or a settle-triggered refill would
  repeat them at every settle for the life of a watch.

And ABOVE §5's class deferral, which the bead names and D5's paragraph does
not: a bead the shop may not hire for must charge no budget class, or a frozen
bead defers against the allotment of the class it would have been hired under
and the pass reports a share it never spent.

`LaunchBead` REFUSES and names the freeze rather than going quiet, because `d`
is a key somebody pressed on purpose. The refusal names the parent when the
freeze was inherited: "this is frozen" about a bead carrying no freeze label is
otherwise unanswerable.

## The report says a standing freeze is standing

One line per frozen label per pass, never one per bead — a freeze over 173
beads would otherwise write 173 identical lines into every pass of a watch log.
`FreezeListLines` (freeze.go) is the one renderer: the store slice wrote it
taking the count as a FUNCTION precisely so this slice could supply it, rather
than the two growing separate wordings for one fact.

It prints a freeze that held nothing too — `frozen: 0 bead(s) under X`. A
standing stop an operator may have forgotten, with the pass silent about it,
reads as "the freeze is off", which is this ADR's Context one more time.

## Two things the ADR implies and does not say

- A bead with two parents, one carrying a frozen label and one the read did not
  hold, is FROZEN under that label and not held as unknown. The answer is
  already settled, and the unresolved parent could only have settled it the same
  way.
- A bead carrying two frozen labels is named by the first in `ReadFreezes`'
  order, so two renderings of one shop cannot disagree about which freeze is
  holding it.

## D1's deferred count lands here

The store slice left bare `posse freeze` claiming no bead count, because the
count D1 asks for IS this predicate and deriving it there would have been this
predicate written twice, to disagree with the gate the week after. It is
`FreezeOpenCounts` now — the same `FrozenBy`, over each configured store's open
list — so the number the listing prints and the number dispatch holds to cannot
drift. A store that could not be read makes the count UNKNOWN rather than
short, and the listing prints the freeze without a number, which is
`FreezeListLines`' own contract.

Two assertions in `cmd/posse/freezeverb_qa_test.go` were written to be replaced
and were: the verb's "dispatch does not read a freeze yet" sentence and the
listing's claim to print no count. Each moved to the positive at its own site
with a note saying what it used to say — an assertion deleted instead of moved
would have hidden the deferral ending, which was the whole point of pinning the
sentences.

## Mutation check

MEASURED 2026-12-26, this box, `go test -tags posse_arm2 ./internal/posse -run
<the gate's arms>`. Eleven mutants, all killed, control green:

| # | mutant | killed by |
|---|---|---|
| M1 | follow every edge type, not just `discovered-from` | 3 tests (a `blocks` edge freezes) |
| M2 | one more hop (transitive) | 4 tests (two hops freeze) |
| M3 | an unresolved parent falls through to not-frozen | the unresolved-lineage arm |
| M4 | the bead's own row missing falls through | the same arm, other reading |
| M5 | a failed store read falls through | the unreadable-store arm |
| M6 | the gate moved BELOW §5's class deferral | the budget-class arm |
| M7 | the fire loop gate deleted | 5 tests |
| M8 | `LaunchBead`'s refusal deleted | the cockpit arm |
| M9 | the per-pass report deleted | 4 tests |
| M10 | the report skips a freeze that held nothing | the unresolved-lineage arm |
| M11 | the report prints one line per frozen bead | the one-hop table arm |

M3-M5 are the three that matter most, because each is a fail-OPEN: the gate
still looks like a gate and dispatches frozen work on exactly the pass where
the store was least trustworthy.

## Not closed here

- ranger-base-wpiwa
- ranger-base-u7cmj
