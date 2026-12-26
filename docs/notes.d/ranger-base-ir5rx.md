# internal/treepins' +80%: two tests, neither of them new (ranger-base-ir5rx)

ranger-base-jgq56 measured `internal/treepins` at 300.1s against 154.5-172.9s
three installs earlier, placed the step between the 65d90a5 tree and the
6a68c965 tree, and said what it could not say: **+10.7% of tests bought +80% of
wall, so the growth is not the mechanism.** It named the two reads to take —
`go run ./cmd/testparallel ./internal/treepins` and `make verify-parallel` —
and this bead took them. Neither was the answer, and saying so is half of what
is below.

MEASURED 2026-12-26, this box (D1 host, Linux 7.2.15-1-omarchy, go1.27.3,
16 cores), worktree `posse/jian-yang-posse-ranger-base-ir5rx` at dcac80c4.

## The answer in one line

Six tests in this package run `scripts/suite-lock.sh --self-test`. That script
gained **538 lines and five arms (18-22)** inside jgq56's window, under
ranger-base-og2zi and ranger-base-x5zmk. Two of the six run MUTATED copies of
it, and a mutant that disables the lock makes the newest arm wait out its full
60s fork backstop instead of returning in a second. No test function was added
to make that happen, which is exactly why a test count could not find it.

| reading | 65d90a5 | HEAD | |
|---|---|---|---|
| `suite-lock.sh --self-test`, clean | 3.96s | 9.55s | 2.4x |
| the same with `_suite_lock_flock` stubbed to `return 0` | **3.10s** | **64.88s** | **20.9x** |

The mutation is the exact one `TestQATheSuiteQueueSelfTestCanFail` plants
(suitelock_qa_test.go:247). The clean reading is the one `make
verify-suite-lock` pays.

## Where the mutant's 65 seconds go: one arm

Every verdict line of the mutated self-test, stamped with seconds since the
start, is in the scratch log that `mutant-arms.sh` wrote; the shape of it is:

```
   1s  FAIL  slots: two concurrent full suites both run
   ...   (nineteen more arms, ok or FAIL, all by 4s)
   4s  FAIL  bound: a POSSE_SUITE_LOCK_WAIT of 0 does not turn the queue off
  65s  FAIL  bound: the give-up line names who holds the slot now, not who
             held it at the announce: the waiter never queued, so there is no
             announce to be stale from
```

**61 of the 65 seconds are ARM 22 alone.** Its first step is
`wait_log "$tmp/m33.log" 'waiting for suite lock' "$fork_s"` — wait for the
waiter to announce that it queued. With the flock stubbed out nothing ever
queues, so that announce can never arrive, and the arm pays `fork_s=60` in full
before reporting the failure it already knew about at second one.

`fork_s` is 60 on purpose and must stay that way: ranger-base-4psg2 raised it
from 5s because a 5s budget was "a scheduler budget wearing an assertion's
name" and produced false reds on a loaded box. So the fix is not a smaller
backstop — it is an early exit, waiting for the announce OR for the acquire's
own completion marker (`$tmp/m33`), whichever lands first, because once the
acquire has returned there is no announce left to wait for. Filed, not taken:
this is x5zmk's rig and shortening a proof is how a proof goes vacuous.

## The package, decomposed

One unfiltered, warm-cache, queued run — `scripts/test-times.sh go test
./internal/treepins -timeout 25m -count=1 -v`, which is `make treepins` plus
`-v`. It queued 915s, took **slot 2** (so a sibling suite held slot 1 at its
start; both read free 58s after it ended) and ran 13:45:36-13:50:19 EST at a
one-minute load average of 5.7-7.2.

```
wall                           282.80s
sum of per-test elapsed        336.6s over 543 tests
  the six suite-lock self-test drivers  177.3s   (62.7% of the wall)
    of which the two mutant runners     137.7s   (48.7% of the wall)
  every other test               159.3s over 537 tests
```

282.80s here against jgq56's 300.1s in a fresh upgrade worktree — 5.8% apart on
a different box state, so the step is the package and travels with it, exactly
as jgq56 said.

The two tests are `TestQATheQueuedArmsFailOnEvidenceAndNotOnASlowFork`
(92.94s; it runs the rig twice, control and mutant, with the holders it watches
slowed 3s) and `TestQATheSuiteQueueSelfTestCanFail` (44.77s; one mutant run).
Both are serial, and both predate the window.

## What the two prescribed reads actually said

**`make verify-parallel` is green** — `./internal/posse` clean, every one of
its 3642 eligible tests carries `t.Parallel`. It has never read this package:
the recipe names `./internal/posse` and nothing else.

**The serial fraction did not move in the window, and the env census is nearly
empty.** `cmd/testparallel ./internal/treepins`:

| | 65d90a5 | HEAD |
|---|---|---|
| top-level tests | 509 | 543 |
| env-tainted (must stay serial) | 12 | 12 |
| eligible for `t.Parallel` | 490 | 524 |
| of those, carrying it | 96 | 128 |
| **eligible and unmarked** | **394** | **396** |

Two. The window added 34 eligible tests and 32 of them arrived already marked,
so decay is not what happened here — the 396 are a standing condition that
predates jgq56's first reading by months. `envroots` holds 12 of 543 tests out
of any concurrency across 8 roots, none over 3, against internal/posse's 198
roots holding 609: there is no helper to unpick in this package.

That standing condition is still worth ~50-60s and is still nobody's gate, so
it is filed with its numbers. It is not this step and marking it would not have
prevented this one.

## The growth bought 1.8s

The window added 43 top-level test names (none were removed). Run alone:

```
go test ./internal/treepins -count=1 -run '^(<the 43>)$'   →  ok 1.803s
```

1.8s for +10.7% of the package's tests. Every reading above is consistent with
jgq56's headline and none of them is explained by it.

## What is now stale, and what this bead corrected

`twdTreepinsExcluded` in `internal/treepins/treewidedoor_qa_test.go` is the
complement door's priced exclusion table — the one piece of hand-kept state ADR
0098 leaves. Its eleven rows were all measured 2026-11-14, a week BEFORE the
window, and nothing re-derives them. They summed to 72.32s; the same eleven
tests in the run above sum to **207.13s**, 2.9x. Re-priced here from that run,
which is the shape ADR 0098 D2 as amended prescribes (the test's elapsed in an
unfiltered warm-cache run of the whole package).

That staleness is why the step hid in plain sight: `make treepins-check` is
advertised at 67.7-85.3s and the table said the skipped tests cost 72s, so the
package "should" have been ~160s and the 300s reading looked like contention —
which is the attribution ranger-base-lznlx made and jgq56 corrected.

Two rows moved the other way and are worth noting, because they are the
amendment's own point: the race-arm census pair reads 15.35s and 15.25s under
`-run` and **3.61s and 3.47s** in the unfiltered run. A reading taken alone is
a different quantity and cannot move a row.

**The door's own advertised band still holds, and the first reading taken here
said otherwise.** `make treepins-check`'s `-skip` set read 96.0s beside two
sibling suites, which looked like the band (67.7-85.3s, MEASURED 2026-11-14)
having drifted with the package; it read **77.7s** inside `make tree-check`
twenty minutes later on a quieter box, in band. So the Makefile's figures are
right and nothing there needed changing — the 96.0s was load, and it is written
down here because a single reading that contradicts a band is a reading of the
box, which is the same mistake lznlx made one layer up and the reason this
bead's own numbers all carry their slot state.

## Not closed here

- The 61s arm, which is the step: `see ranger-base-8jxnl`.
- internal/treepins' 396 unmarked eligible tests and the gate that would hold
  them: `see ranger-base-a3ntx`.
