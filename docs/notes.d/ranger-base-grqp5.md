# Dispatch's label reads go through the type too (ranger-base-grqp5)

Slice 2 of 3 of ADR 0103. Slice 1 (ranger-base-c9a6b) made a bead's labels
one named type and a routed label a `Route` built only by a registered arm,
and migrated every reader outside dispatch. This is dispatch's own half.
Slice 3 is D3's pin (ranger-base-jwue1), which is what turns the convention
into a boundary; it lands last on purpose, because the compiler forces none
of this — a named slice is still assignable to a `[]string` parameter, which
is exactly what let the migration be cut in two.

## What landed

Four sites, and nothing else changed behaviour:

- **the §4 roster match** (`labelMatches`, dispatch.go). `hasLabel(is.Labels,
  pl)` → `is.Labels.Has(rosterRoute(name, lanesOf, pl))`.
- **`BeadTier`'s two label steps** (dispatch.go). The `tier:<x>` prefix rule
  → `is.Labels.TierOverride()`, which slice 1 declared for this bead and
  left callerless. The `tier_by_label:` step → the registry's own
  `tierByLabelArm`, filtered to the keys whose value is a valid tier, then
  `is.Labels.First(...)`.
- **the prompt head's `labels:` line**. `PromptContext.Labels` is
  `BeadLabels`, and the head renders `ctx.Labels.Display()`.
- **`LaunchShare.In`** (launchshare.go), through
  `launchShareLabelArm.route(s.Label)`.

The two `question` refusals the bead names came over in slice 1 already — the
compiler forced them, because `SettleQuestionLabel` became a `Route`.

Three things added to labelroute.go to hold them:

- **`BeadLabels.First(...Route) (Route, bool)`** — `HasAny` when the caller
  needs to know WHICH, answering in the BEAD's order. See below; this is the
  one addition that is not bookkeeping.
- **`configArm.route(label)`**, factored out of `routes(a)`, for a caller
  holding a value the arm's own `read` would re-read. `LaunchShare` is that
  caller: its whole job is to resolve the two §5 keys once per pass so every
  surface prints one reading of them, and asking the arm to re-read the key
  inside `In` would be a second reading of a value held on purpose.
- **`rosterRoute(pid, lanes, label)`** and **`rosterRouteFor(a, label)`** —
  the third arm, typed. It has no registry slice and needs none: the roster
  IS the table, read live off disk by whoever walks it, the same way the
  config arms read config.yaml live.

## Why the roster arm became a constructor rather than staying a walk

The arm's whole output is one sentence — "the <pid> PID carries it (labels:
…)" — and before this it was written in `freezeRoutes` and written NOWHERE in
the site that gives the label its meaning, because `hasLabel` took a bare
string. §4's matcher and the freeze refusal ask the same question about the
same label off the same file; one of them spelled the reason and the other
had none to spell. `rosterRoute` is the one place it is written now, and
`freezeRoutes` reads `r.why` off it. The walk itself is still
`freezeRoutingPID`, where its divergence from `pidCarryingLabel` (the
coordinator is included) is already argued at length.

## `First`, and why bead order is not a detail

ADR 0003 §2's third step is "`tier_by_label`, first matching label **in bead
order**". The registry's config arms answer SORTED — deliberately, because a
map's range order is random and the arm is part of the refusal's table — so a
reader who reached for `HasAny` and then ranged the Routes would have
silently reordered a decision ADR 0003 fixes, and would have passed every
test in the package.

Of the Dial B defaults, `doc` sorts before `security` and tiers the other
way (`fast` against `strong`), so a bead labelled `[security, doc]` is the
case that can tell the two orders apart. Both orders are pinned in
`TestBeadTierResolution` now, and `TestBeadLabelsFirstAnswersInBeadOrder`
pins the method directly.

**Only the keys whose value is a valid tier are offered to `First`**, which
is this step's rule and not a convenience. `tier_by_label:` registers every
KEY as a Route, invalid value included — D4 counts every label posse reads at
all, and a typo'd tier is a thing somebody fixes, which would arm a freeze on
a label that then started routing. But `BeadTier` must go on SKIPPING such a
key and letting the next bead label decide: a bead `[nonrouting, ops]` under
`tier_by_label: {nonrouting: nonsense, ops: fast}` resolves to fast via ops,
exactly as it did before. Handing `First` the unfiltered set would have let
the typo'd key win and then resolve to nothing. Pinned, both halves — the
tier and the still-standing freeze refusal — at the end of
`TestBeadTierResolution`.

## Mutation checks

MEASURED 2026-12-27 on linux (7.2.15-1-omarchy), each plant restored by
reverting the edit and re-run green afterwards.

| plant | result |
|---|---|
| `BeadTier`'s `First(keyed...)` → `for _, r := range keyed { if is.Labels.Has(r) }`, i.e. the registry's order | RED: `TestBeadTierResolution` — `BeadTier("", [security doc], pid=true) = fast via tier_by_label doc, want strong via tier_by_label security` |

That is the arm worth planting, because it is the one a reasonable reader
would write and the one no other test in the package catches.

## The leak check, and why grep was not enough

The acceptance grep (`range .*\.Labels\|hasLabel(.*\.Labels` over non-test
code) finds only `AgentFile` slices now — the roster's own, in freeze.go,
launchshare.go and `labelMatches`. But grep cannot see a `BeadLabels` handed
to a `[]string` parameter, which is the hole D3's arm (a) is actually about,
and slice 1's fragment already recorded that the compiler says nothing about
it.

So the check was run with the compiler instead: `BeadLabels` was temporarily
redeclared over a distinct element type (`type beadLabelProbe string; type
BeadLabels []beadLabelProbe`), which is NOT assignable to `[]string`, and
`go build -gcflags=-e ./...` was read for every error outside
labelroute.go. MEASURED 2026-12-27: there are none — every leak the probe
reports is inside the declaring file, where D3 allows it. Restored, and the
restored tree builds and vets green under all three arm tags and under
`GOOS=darwin` (`make tree-check`'s land-check step).

That probe is a one-off and not a pin; the pin is ranger-base-jwue1, which
does it properly with `go/types` and does not have to break the build to ask
the question.

## Not closed here

- ranger-base-jwue1 — slice 3, D3's pin. Until it lands, a reader inside
  internal/posse can still range a `BeadLabels` or mint a `Route` literal,
  and `hasLabel`'s doc comment is all that says no.
- ranger-base-1kklf — D6a's copy set, `Scope`'s only consumer, which waits
  on that pin.
