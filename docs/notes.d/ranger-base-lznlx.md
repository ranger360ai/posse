# The fifth delegated `posse upgrade`: the queue was zero, and this fragment's four-minute overlap figure is wrong — see ranger-base-jgq56 (ranger-base-lznlx)

MEASURED 2026-12-26, 11:04:25 to 11:26:22 EST (America/New_York), this box
(16 cores), backgrounded and waited on by pid per ADR 0092 D3. Target
`refs/remotes/origin/main`, so the verb with no argument.

```
posse upgrade                      # no args: the default origin/main target
  6a68c96 -> 22c1d03 (3 commit(s)) · source ~/src/posse · target ~/.local/bin/posse
exit 0 · wall 1317.0s (21m57s) · installed and standing
upgraded 6a68c96..22c1d03 (3 commits) · gate unchanged ·
  rollback: install -m 0755 ~/.local/bin/posse.prev ~/.local/bin/posse
```

| phase | this run | i9fq8 | 76esp | jnf2z |
|---|---|---|---|---|
| suite-slot queue, arm 1 | **0s** | 0s | 10s | 146s |
| arm 1 · internal/posse | 266.1s | 232.7s | 244.9s | 214.0s |
| arm 1 · internal/treepins | **304.8s** | 172.9s | 156.9s | 154.5s |
| arm 1 · cmd/posse | 121.9s | 139.1s | 122.3s | 119.1s |
| arm 1 · cmd/coldexec | 1.8s | 1.8s | 1.8s | 2.0s |
| arm 1 · cmd/testparallel | 0.2s | 0.3s | 0.2s | 0.2s |
| arm 2 (`-tags posse_arm2`) | 67.6s | 66.3s | 62.6s | 81.5s |
| arm 3 (`-tags posse_arm3`) | 119.4s | 172.6s | 103.7s | 119.1s |
| silent-revert audit | 3043 commits, 0 untriaged | 2817, 0 | 2800, 0 | 2798, 0 |
| wall | 1317.0s | 1111s | 1017s | 1148s |

## What the reading says, and the one thing it adds

**The queue is not the only variable, and this is the reading that shows it.**
ranger-base-76esp derived the verb's own work at ~1000s and named the suite-slot
queue as the thing anyone can do anything about; ranger-base-i9fq8 took the first
reading with no queue in it at all and came in 104s above that. This run has no
queue either — no arm printed a waiting line, so each took a slot on arrival —
and is 206s above i9fq8 and 300s above 76esp's wall-minus-queue. All of it is
inside the arms.

Where it went is one package: **internal/treepins at 304.8s against 155-173s in
all three earlier runs**, +132 to +150s on its own. Through arm 1, the other slot
was held by a sibling seat running its own suite; arms 2 and 3 ran after that slot
freed and are both inside their earlier bands (67.6s against 62.6-81.5s, 119.4s
against 103.7-172.6s). So the cost is paid by whichever arm overlaps someone
else's run, and the two-slot discipline is working exactly as designed — it
bounds the box to two suites, it does not make the second one free.

**So: two concurrent suites inside the two slots cost this verb about four
minutes.** That is the number this run adds, and it is one data point, from one
overlap, against one sibling suite. It does not revise the ~17-19 minute price
for a box where the verb is the only suite; it prices the other case, which until
now was only the reason to check `scripts/suite-lock.sh --status` before promising
a time. The load average is still not the thing to read: it was 0.54 at the one
minute mark when the run ended.

A quiet-box reading of this verb remains unmeasured after five launches. Both
slots free AT LAUNCH has never been both slots free THROUGHOUT.

> **CORRECTED by [ranger-base-jgq56](ranger-base-jgq56.md)** (the sixth
> delegated upgrade, launched 59 minutes after this one, four commits against
> this run's three), which took the quiet reading this section calls
> unmeasured and answers all three of the claims above. Read that fragment for
> the evidence; what is wrong here is wrong, not merely narrowed.
>
> - **A sibling suite inside the two slots costs this verb about half a
>   minute, not four.** 1280.1s with nothing holding the other slot against
>   this run's 1317.0s, every arm within 2-5% of its twin. The four-minute
>   figure is the treepins step below, misread as contention.
> - **The treepins step is the package and not the overlap.** jgq56 read
>   `internal/treepins` at 300.1s with slot 2 provably untaken for its whole
>   run — 1.6% BELOW the 304.8s this fragment charges to a sibling suite, and
>   still +127 to +145s above every earlier run — and placed the step between
>   the 65d90a5 and 6a68c965 trees.
>   [ranger-base-ir5rx](ranger-base-ir5rx.md) then named the mechanism: six
>   tests in that package run `scripts/suite-lock.sh --self-test`, which
>   gained 538 lines and five arms inside that window. The test-function count
>   (551 → 610) was the window's marker and never the cause.
> - **The quiet-box reading is taken.** jgq56 proves it from a slot-2 stamp
>   that did not move for 1280s — and the honest form of the claim is
>   "nothing else HELD A SLOT", not "nothing else ran", since a run that
>   cannot open the slot files stamps nothing.
>
> What stands: the queue really was zero, and arm 1 really did take slot 2, so
> this run really did overlap a sibling suite — jgq56 reads that back off the
> slot number as its one confirmation of this fragment. Two-slot discipline
> still does not make the second suite free; on this evidence it is close.
> The price to quote for a range of this size is ~21 minutes either way.

## The install itself

Nothing refused it and nothing was owed the operator. `posse status` gained
exactly one condition, **G18** — the dispatch loops are on the inode D3.5's
rename replaced, which this verb creates by construction and which D4's partition
classes install-subject, so it is never a trigger. The gate word read
**`unchanged`**: no commit in the range touches `scripts/bd-argv-gate.{sh,py}` and
both files at the gate dir were already byte-identical to the target's, which is
predictable in two `sha256sum`s before the run and read that way here. That is the
fourth `unchanged` in a row; D5's `installed`, `refused` and `unknown` paths have
still never run in anger.

**Two pre-flight reads, both cheap, both worth doing before spending twenty
minutes**, and this run is the case where they both came back clean:

- *The crossing* (ranger-base-i9fq8, ranger-base-78k0w). `git show
  <sha>:internal/posse/upgradeverify.go | grep -o '"G[0-9]*"'` at the installed
  stamp and at the target. Both named G1..G19 here, the same set, so the
  unknown-code rule had nothing to fire on. A target that adds a row rolls back
  deterministically, and no narrower target escapes it, because every target
  containing the new row is judged by a table that predates it.
- *The hook wall* (ADR 0092 D4 amendment 1). The range touches
  `internal/posse/hookfresh.go`, so the pre-flight expected a G12 gain and the
  `posse gates install-hooks` line for the operator. **It did not appear**, and
  the reason is worth keeping: the range adds an ARM and a denominator to the
  report, not a change to the render the repos' hook copies hold. So
  `verify-hook-freshness` read `fresh — 4 repo(s) match this binary's render`.
  "The range touches hookfresh.go" predicts a re-render only when it touches the
  render; the two are not the same file-level fact.

## What a delegate's seat cannot verify about this range, and what stands instead

The arm this range adds prints in one place, `ReportHookWall`, and its scan runs
on `l3AskBoth` alone — whose only non-test callers are `promote` and the `watch`
preamble. The governance row takes the IDENTITY sweep, which skips the scan
deliberately: a filesystem walk of an operator-named root on a 30s ticker is a
price that reading may not charge. `posse promote` is denied to the delegate's PID
and restarting a live dispatcher is the operator's or the coordinator's under
guardrail 3, so **the seat that installs this arm is structurally unable to make it
print.** What stands behind it is `make test` green at the target inside the verb
(D3.2, all three arms), and the first live print is the watch preamble after the
loop restart. Say which of the two it is on the install bead; "verified by
execution" and "its suite passed at the target" are not the same claim, and for an
arm whose only surfaces are two verbs the delegate may not run, the second is the
honest one.

## The wake

`posse gates` through the new binary read the launcher as 2 commits behind main
before this seat had finished reading its own log: main moved while `make test`
ran, which is the normal outcome and the reason ADR 0092 excludes G11 from the D4
triggers. Filed as its own install bead rather than chased inside this one — the
tip will move again, and an install that chases it never finishes.
