# ranger-base-1epnh — two claims held at one of their sites, and the one mutant a pin over real data cannot see

Two pin-coverage gaps from the verify round ranger-base-uixhf (holden, over
the closes ranger-base-2vqz7, ranger-base-vd9w9, ranger-base-93jnt and
ranger-base-c9a6b). Both were LIVE findings with a surviving mutant as the
repro; neither was a defect — in each case the code did what its close said,
and what was unheld was the claim that it keeps doing it.

The second gap turned out to be the more interesting one, for a reason that
is not about wall-watch at all: **a pin driven over the registry a shop
actually has cannot see a tie-break deleted, only reversed.**

## 1 · `sortedStaticRoutes`' tie-break decides an operator-visible refusal

Escaped from ranger-base-c9a6b (ADR 0103 D2 — the Route registry that
replaced `freezeRoutedLabels`).

Two statics carry `code` — `MergeBlockedLabel` (dispatch.go) and
`landedFileLabel` (landedfile.go) — each with its own true reason, and
`freezeRoutes` returns the FIRST match, so which of the two an operator reads
in `posse freeze code`'s refusal is decided by the sort. labelroute.go argues
that is load-bearing: *"Sorting by (label, why) makes the refusal's wording a
function of the data alone — so which of the two reasons `code` answers with
is the same on every toolchain, and a reader can predict it from this file."*
No test held it.

The reading needs an instance with **no `code` PID**, because the roster arm
answers first and makes the static arm unreachable for that label on this
one — the same shape ADR 0103's Context uses to argue for the registry.
`TestWriteFreezeRefusesALabelPosseItselfRoutesOrClassifiesOn` already
establishes that venue (an empty roster under `t.TempDir()`), so the new pin
sits beside it in `freeze_test.go`.

## 2 · the degraded-namespace caveat was pinned at 1 of its 3 killing arms

Escaped from ranger-base-vd9w9, whose close claims *"any arm that KILLS over
such a record carries one sentence saying so (`wallWatchNSUnnamed`), on the
tick's output and in the seat's verdict file."* `wallWatchNSCaveat` has three
call sites, all on a killing arm, and the pin
(`TestWallWatchBackstopSaysWhenASeatWasFoundByAReusableNumber`) drove one:

| site | arm | before |
|---|---|---|
| wallwatch.go:923 | detach (a wall came off) | pinned |
| wallwatch.go:978 | orphan-kill (ranger-base-5k7vf) | **not pinned** |
| wallwatch.go:1114 | retry-kill (ranger-base-kzk3u) | **not pinned** |

A census of the tree found no other reader of `wallWatchNSUnnamed` or
`wallWatchNSCaveat`, and no test spelling any fragment of the sentence, so
there was no second reader that could catch a removal. What it costs if it
rots: on a kernel below 6.8, or over a record written by a posse before
vd9w9, `MntNSID` is 0 and every reader falls back to the reusable inode
number — the exact defect vd9w9 is about — and whether the operator is TOLD
that rested on two lines nothing held. This box and ci.yml's ubuntu legs are
past 6.8, so no live seat reads the degraded path today.

The three arms are now rows of one table rather than three tests, because the
row that makes each a claim is the same pair over the same record: the caveat
present when the record carries no id, absent when it does. The retry arm's
`KillPending` mark is **planted** rather than earned over two ticks — a first
tick would itself be a killing arm and would say the caveat, and then the row
could not say which arm said it.

## MEASURED 2026-12-27, linux 7.2.15-1-omarchy, go1.27.3

Every mutant planted alone with `sed -i`, the file restored and md5-checked
byte-identical after each
(`scripts` not shipped — the two grading scripts were scratchpad files).

**Gap 2, the two arms the bead named.** `sed -i '978s/c != ""/false/'` and
the same at 1114, graded over
`-run '^(TestWallWatch|TestLiveWallWatch|TestDispatchGuardTickRunsTheWallWatchBackstop)'`:

| mutant | before this bead | after |
|---|---|---|
| orphan-kill caveat suppressed | 70 PASS / 0 FAIL | **FAIL** — the orphan arm's caveat-present row, tick output and verdict file |
| retry-kill caveat suppressed | 70 PASS / 0 FAIL | **FAIL** — the retry arm's caveat-present row, both venues |

The before column is holden's reading and is byte-for-byte the control's
counts, which is what made it a finding. The detach row is untouched under
either mutant, so each red names its own arm.

**Gap 1, three mutants of the comparator**, graded over the five freeze tests
(`-tags posse_arm2`):

| mutant | pin over the real registry alone | pin as landed |
|---|---|---|
| A · `why` tie-break `<` → `>` | **FAIL** | **FAIL** |
| B · `label` compare `<` → `>` | **FAIL** | **FAIL** |
| C · `why` tie-break → `return false` (label-only sort) | **ok, rc 0** | **FAIL** |

A is the bead's own mutant. **C is the finding inside the finding.** The
tie-break's only live case is the two `code` statics, and they happen to be
REGISTERED in the order the tie-break puts them in — so deleting the
comparison outright leaves `sortedStaticRoutes()` returning exactly what it
returns now, and no assertion over the real registry, pairwise invariant
included, can tell a sort from a coincidence. (`sort.Slice` is unstable, so
what survives today is not even a promise: it is pdqsort's permutation over
this particular ten-element slice, and it changes when anything registers an
eleventh.)

Killing C is why `sortRoutes` is now a function taking a slice the caller
owns rather than a closure inside `sortedStaticRoutes`. That is the whole of
the production change — behaviour-identical, no new caller — and it lets the
pin plant a shared-label pair the WRONG way round, which registration order
cannot do. The test keeps all three readings, because each alone is vacuous:
the planted pair says the comparator is right, the pairwise invariant over
the real registry says the live data goes through it, and the refusal's
wording is the operator-visible thing the order buys.

The wording row picks its expected reason by comparing the two `why` strings
rather than by naming `MergeBlockedLabel` — one comparison standing in for
the sort, the same discipline as the pairwise loop — so rewording either
reason is not a red, and a flip of the comparison it stands for is. Today it
answers with MergeBlockedLabel's, and a `t.Logf` says so on every run.

## Not closed here

Nothing. Both findings are closed by the pins above; the bead filed neither
as a bug, since in both cases the code was already right (ADR 0006 §6).
