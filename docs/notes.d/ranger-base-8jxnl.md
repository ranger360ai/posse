# The 61s arm: a wait for a line that was never coming (ranger-base-8jxnl)

ranger-base-ir5rx measured internal/treepins' +80% wall and found one arm of
one shell self-test at the bottom of it. This is that arm.

MEASURED 2026-12-26, this box (D1 host, Linux 7.2.15-1-omarchy, go1.27.3,
16 cores), worktree `posse/jian-yang-posse-ranger-base-8jxnl` at f8482bc0.

## What it was

Arm 22 of `scripts/suite-lock.sh --self-test` proves the give-up line names who
holds the slot NOW and not who held it at the announce (ranger-base-x5zmk). Its
first step was

```
wait_log "$tmp/m33.log" 'waiting for suite lock' "$fork_s"
```

— wait for the waiter to announce that it queued. That can end two ways: the
announce, or the whole `fork_s=60` backstop. On a lock that hands out the slot
nothing ever queues, so the announce is never coming, and the arm spent sixty
seconds before printing the failure it could print at second one. Two tests in
internal/treepins run MUTATED copies of this script for a living, so every seat
paid it through `make test`.

## What it is

`wait_answer "$tmp/m33" "$fork_s"`, then `log_has` for the announce. The marker
is positive evidence of the same fact: holder.sh writes it only after
`suite_lock_acquire` has RETURNED, so once it exists there is no announce left
to be stale from and the arm is already decided. The two are strictly ordered
inside the one process — the acquire's stderr goes to `$marker.log`, the marker
is written by the next command — and on a real queue the announce reaches the
log a whole poll interval before the acquire returns, so the clean path still
returns on the announce and never on the marker.

**Not a smaller backstop.** `fork_s` is 60 for ranger-base-4psg2's reasons: a
5s budget was "a scheduler budget wearing an assertion's name" and reddened
whole suites on a loaded box. This arm still gets all 60 when the fork is
merely slow. What changed is that a fork which has already ANSWERED no longer
waits out a deadline meant for a fork that never started.

## The readings

The mutation is the one `TestQATheSuiteQueueSelfTestCanFail` plants —
`_suite_lock_flock` stubbed to `return 0`, which is what having no lock at all
looks like from the inside. Every verdict line stamped with seconds since the
start:

| | before | after |
|---|---|---|
| mutated self-test, whole run | **65s** | **4s** |
| arm 22's own verdict line, stamped | 65s | 4s |
| every other arm's verdict | by 4s | by 4s |

It fails on the same arm with the same sentence — `the waiter never queued, so
there is no announce to be stale from` — and the log it dumps still says
`suite-lock: slot 1 of 1`, which is the reader's answer to why.

Clean, `make verify-suite-lock`: 25 arms, all ok, 13.7s.

**The arm is still evidence**, which is the half worth proving: ranger-base-
x5zmk's two surviving mutants for it, re-run through that bead's own grading
script, still kill it.

| mutant | what it removes | arm 22 |
|---|---|---|
| M9 | the give-up branch's holder read, blanked | FAIL, `held by: nobody this seat can name` |
| M7 | the same read, moved AFTER the say | FAIL, naming `/first/stamp` |

M7 is the one that matters: the stamp discriminator is untouched, so the arm
still catches the mutant whose line is populated and stale. Both now report in
~10s because the queue in them is real and the early exit never fires.

Sixteen suite-lock pins in internal/treepins, green under `-run`: 82.1s.

## What it bought the package

One unfiltered, warm-cache, queued run — `scripts/test-times.sh go test
./internal/treepins -timeout 25m -count=1 -v`, which is `make treepins` plus
`-v`. It took **slot 2** of 2, ran 14:08:09-14:15:36 EST and reported 266.62s
over 541 tests, green.

```
TestQATheQueuedArmsFailOnEvidenceAndNotOnASlowFork   92.94s → 34.01s
TestQATheSuiteQueueSelfTestCanFail                   44.77s →  4.66s
                                                    137.71s → 38.67s
```

Those two rows of `twdTreepinsExcluded` are re-priced from that run and are the
only two this bead moves.

**The wall moved 16s, not 99s, and the difference is the box.** This run sat at
a one-minute load average of 7.6-21.5 with both slots held by sibling suites
for part of it, against ir5rx's 5.7-7.2; summed test time was 419.9s against
336.6s for the same package. The two CPU-bound members carry nearly all of
that: the race-arm census pair read 35.80s and 36.00s against 3.61s and 3.47s,
10x, in the same run shape. So the other nine rows of the table are NOT re-read
from this run — moving a row on that reading would write the load into the
table, which is ranger-base-lznlx's mistake one layer up, and it is the mistake
ir5rx spent a paragraph on.

The two rows above are safe to move on a contended run because they are
sleep-bound, and the run says so itself: each read within 2% of its `-run`
reading taken an hour earlier at a different load (33.41s and 4.82s), while the
race-arm pair moves 4x between those same two shapes. A quantity that does not
track the box is one a busy box can still price.

## And under the 300s line

The last reading taken here is the one ir5rx's title was about. Full `make
test`, all three arms, green, 14:21-14:48 EST; arm 1's own `test-times` block:

```
   273.3s  18% of budget  internal/posse
   200.3s  13% of budget  internal/treepins
   137.0s   9% of budget  cmd/posse
test-times: 5 package(s) timed, 0 over the 300s line
```

**200.3s**, against jgq56's 300.1s and ir5rx's 282.80s. It is a different run
shape — the package inside arm 1's `go test ./...`, not the priced route — so
it moves no row, and it was not taken beside a stated load. What it is good for
is the headline: the package is back under the line that filed this chain.

## Not closed here

- internal/treepins' 396 `t.Parallel`-eligible unmarked tests, worth ~50-60s
  and still nobody's gate: `see ranger-base-a3ntx`.
