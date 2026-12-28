# ranger-base-as7x8 — a label posse reads by PREFIX is ADR 0103 D2's fifth arm

Discovered from ranger-base-ela93 (ADR 0102 D6b) while D6a's filers landed
under ranger-base-1kklf.

## What was wrong

`BeadLabels.Scope(a)` is the complement of `freezeRoutes`, and `freezeRoutes`
compares a label WHOLE against the Route registry. `tier:<x>` is not read
whole: `BeadLabels.TierOverride` read it by a bare `strings.HasPrefix(l,
"tier:")`, a prefix no arm of ADR 0103 D2 as accepted could express. So
`freezeRoutes(a, "tier:fast")` answered `""`, `Scope` kept the label, and
every D6a filer copied it onto the bead it filed — after which `BeadTier`
read it back and hired that bead's seat at that tier.

The copying filers at the time: closeddirty.go:210, dispatch.go:7308,
settleopen.go:255 and verifyafter.go's chain stop (:1545). The verify bead
itself (D6b, ranger-base-ela93) is the fifth and the highest-volume, and it
joins the same composition.

MEASURED 2026-12-28 over this box's store: 1 bead of 4,808 carries a `tier:`
label (`tier:fast`). The class is live and rare.

RE-MEASURED the same day, from the bead's own reading rather than on its
word: **1 of 4,810** — rangerhq-ks6, closed, `tier:fast`. Two beads had been
filed in between, and the single carrier is the same one. It is worth saying
how it was counted, because the obvious count is wrong: a `grep` for `tier:`
over `bd list --all --json` answers 64 here, almost all of them prose — this
bead's own description names `tier:fast` and `tier:max` — so the denominator
has to come from the `labels` array and nothing else. The code comments keep
the bead's 4,808, which was true when it was taken.

## What was done

ADR 0103 D2 grew a fifth arm — `prefixArm{prefix, why}`, internal/posse/
labelroute.go — rather than `Scope` growing a second rule, which is the
option the bead named and the one the inversion was written to avoid: a rule
`Scope` could see and the refusal could not is a second derivation, and the
two would then disagree.

Three properties worth naming.

- **It answers a query, not a list.** A prefix covers an infinite family, so
  there is no slice for `routedRoutes` to hold; `covers` is asked about the
  label in hand, exactly as `freezeRoutingPID` is. That makes it the roster
  arm's twin, and it is why `routedRoutes` is the *enumerable* part of the
  union and not the whole of it.
- **The prefix is spelled once.** `TierOverride` now answers `(tier string,
  label Route)` built by the arm and reads the prefix through
  `covers`/`suffix`; `tierPinned` (dispatch.go) takes it from
  `tierLabelArm.prefix` too. That third site is a search over `BeadTier`'s
  rendered reason — ADR 0103's accepted residual, since no pin can follow a
  string — so taking the prefix from the arm is all that can be done there,
  and it is enough that a rename cannot split the three.
- **`posse freeze tier:max` is refused by the TOKEN check, not the routing
  one**, because ':' is no `ValidName` character and `WriteFreeze` checks the
  token first (ADR 0102 D2's own argued order). Said rather than glossed, and
  pinned, so the reordering of those two checks would be a visible change.
  The routing arm is not therefore decoration: `Scope` reaches it for every
  label on every bead a filer copies from, which is where the live defect
  was, and a prefix spelled in freeze-able characters would be caught by the
  arm and by nothing in `Scope` alone.

## The mutations

Four, one per site, planted and restored by a trap with the files' md5 read
before and after (`/tmp` script, not committed). MEASURED 2026-12-28, linux
7.2.15-1-omarchy, `go test -tags posse_arm2 -count=1`. Control green before
and after; both files restored byte-identical.

| # | site | plant | killed by |
|---|---|---|---|
| M1 | freeze.go, the call site | the `prefixRouteFor` block deleted from `freezeRoutes` | all three new pins; the three covered rows of the freeze table, `Scope`, and the end-to-end close |
| M2 | labelroute.go, `covers` | `HasPrefix` → `Contains` | the `repo-tier:fast` row alone — a prefix is not a substring |
| M3 | labelroute.go, the table | `prefixArms` emptied | the same three as M1 |
| M4 | labelroute.go, the arm | `prefix: "tier:"` → `"tier-"` | the three new pins **and** `TestBeadTierResolution` and `TestBudgetStepDownYields/label_pin` — which is the reading that proves the reader and the step-down gate really go through the arm rather than a surviving literal |

Nothing survived.

## The pins

- `TestFreezeRoutingCoversTheTierPrefixFamilyAndNothingAroundIt`
  (internal/posse/freeze_test.go, arm 2) — the routing judgment over the
  family and its edges (`tier`, `tiers`, `Tier:fast`, `repo-tier:fast`,
  `posse`), the arm's own sentence, and which refusal the verb prints.
- `TestScopeNeverCopiesALabelReadBackByAPrefix` and
  `TestACloseCarryingATierLabelFilesHandoffsThatDoNot`
  (internal/posse/repolabelfilers_test.go, arm 2) — the copy set, and a
  close carrying `tier:fast` and `tier:max` whose two merge-blocked handoffs
  go out `-l code,posse` and carry neither.

Both spellings are on the end-to-end's bead on purpose: `fast` is a tier this
box hires at, so that row is the live misroute, and `max` is not one, so it
overrides nothing and is refused all the same — D4 counts every label posse
reads at all, which is the half a reader would otherwise assume rests on
`ValidTier`.

## Not closed here

- ranger-base-d86f7
