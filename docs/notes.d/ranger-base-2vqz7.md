# The third config arm: `tier_by_label:` (ranger-base-2vqz7)

`freezeRoutedLabels` (internal/posse/freeze.go) is the table ADR 0102 D2's
refusal reads: every label this shop routes or classifies on, PID
frontmatter aside. It landed on 2026-12-26 under ranger-base-r2l4r carrying
two live config arms, `launch_share_label:` and `verify_labels:`. It has
three now.

The missed member is `tier_by_label:`, which `BeadTier` (dispatch.go) reads
back off a bead's labels to pick the tier a seat is hired at, falling back to
`DefaultTierByLabel`. That is a routing decision by D2's own reason — the
shop reads the label off the bead and decides something — so a freeze armed
on one of its keys is exactly what the refusal exists to stop. Found by
reading the table against the code one day after it landed
(ADR 0103 Context).

## What was accepted, and what is now refused

MEASURED 2026-12-27 on linux (7.2.15-1-omarchy, one-minute load average
7.5-8.5), `go build ./cmd/posse` in this worktree, against a scratch
`RHQ_HOME` holding ONE persona file whose `labels:` is `[code, bug]` — the
instance ADR 0103 describes, where no PID carries `adr` and the roster walk
therefore says nothing about it. The config sets no `tier_by_label:`, so the
ADR default routes.

The "without" build is mutant M1 below, which is the code as it stood before
this bead:

    without the arm                     with the arm
    posse freeze adr      -> exit 0     -> exit 1, refused
    posse freeze doc      -> exit 0     -> exit 1, refused
    posse freeze hygiene  -> exit 0     -> exit 1, refused

Each of the three exit-0 runs wrote `state/freeze/<label>.yaml`. The refusal
names the label, that it routes, and the site:

    refused: adr routes work — it is a `tier_by_label:` key — BeadTier reads
    it back off the bead's labels to pick the model tier the seat is hired at
    (dispatch.go). A freeze label must not route (ADR 0102 D2): …

## Two of the eight default keys were already refused

A reading of the table, not an accident, and it is why the test's columns are
spelled the way they are. `DefaultTierByLabel`'s keys are `doc`, `groom`,
`triage`, `scaffold`, `hygiene`, `architecture`, `security` and `adr`. Two of
them are static entries in the same table already — `architecture` is
`landedHealthLabel` and `security` is `verifySkipSecurityLabel` — so both are
refused whatever `tier_by_label:` says, and neither can be used to read this
arm through. The other six can, and the test uses four.

That `security` is also this bead's second half (below) is the same fact from
the other end: a label with two routing sites and one constant, read by name
at one of them.

## The membership is the function, not a reading of it

The arm calls `tierByLabel()` and takes its keys, rather than re-reading its
rule ("the configured keys when the key exists, even empty, else the
default"). Mutant M2 is what that choice buys. Every KEY is refused,
including one whose value is not a `ValidTier` and which therefore decides
nothing today: D4's rule is that every label posse reads at all counts and
the safe error is to refuse, and a typo'd tier is a thing somebody fixes —
which would otherwise arm a freeze on a label that then started routing.

The slice is sorted. Nothing reads it in order today; a map's range order is
random, and nothing should have to discover that it could not.

## Mutations

MEASURED 2026-12-27, same box. Each planted into internal/posse/freeze.go,
`go test -tags posse_arm2 -run
TestWriteFreezeRefusesATierByLabelKeyWhateverTheRosterSays
./internal/posse`, then restored from a byte copy and checked by sha256
(`03d6af4c…` after each of the three). The control run is green.

| # | mutation | result |
|---|---|---|
| M0 | none (control) | exit 0 |
| M1 | the arm dropped entirely | FAIL — the default row and the own-tiers row |
| M2 | `byTier := DefaultTierByLabel`, i.e. the fallback rule instead of `tierByLabel()` | FAIL — the own-tiers row and the empty-key row |
| M3 | the reason no longer names `BeadTier` | FAIL — the default row and the own-tiers row |

M1 leaves the empty-key row green, which is right: that row asserts
ACCEPTANCE, and an absent arm accepts everything. M2 leaves the default row
green for the same reason read the other way — the default is what M2 pins
to. Neither mutant reds every row, and the pair of them covers all three.

## The second half: wallwatch's bare `"security"`

wallwatch.go spelled `"security"` as a bare literal at four non-test sites —
the `OpenLabeledAny` listing that dedupes a detach, and the `Labels:` of the
three beads it files (detach, orphan-kill, orphan) — beside the constant
`verifySkipSecurityLabel` that means the same label. All four now use the
constant. ADR 0103 names this in its Context and rejects "a runtime registry
with string-typed readers" because of it: a string read never has to go
through a registry.

No test can red this change, and that is worth saying plainly rather than
claiming a proof it does not have: the constant's value IS `"security"`, so
the mutation is a no-op on the wire. wallwatch_test.go keeps the literal at
its three assertion sites deliberately — a test asserting the wire value
should spell the string, because a test that reads the same constant as the
code would survive a rename of the label and assert nothing. The done-when
is the grep, and the grep is clean.

The two bare spellings left in non-test code are not bead-label reads of this
kind, and are left alone: dispatch.go's is a map KEY in `DefaultTierByLabel`
(and is now a routed-label arm of its own, which is the first half of this
bead), and gates.go's `whereHints` is a hint set.

## What this does not fix

The table's membership is still hand-kept, and this bead is the evidence for
that rather than a fix for it: one reading, one day after it landed, one
missed member. ADR 0103 D1-D2 inverts the dependency so that getting a
`Route` registers the label and the list goes away; the slice is
ranger-base-c9a6b, which this bead blocks.
