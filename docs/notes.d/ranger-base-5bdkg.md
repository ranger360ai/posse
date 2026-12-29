# Two landed-check fixtures held their order with a clock

`internal/posse/landedcheckplan_qa_test.go` grades `scripts/posse-landed-check`
over planted Makefiles, and every arm in it forks a real `make -j4`. Two of
those fixtures need one door to be RUNNING when another dies, and both encoded
that as a `sleep` against an immediate `exit 1`:

- `ldcBatchMakefile` (ranger-base-25kki) — door-b is the slow GREEN sibling
  whose chatter must land after make's error line, which is the hazard D6.7
  exists for. `TestQALandedCheckTailIsTheFailedDoorsAndNotASlowGreenSiblings`
  guards that it printed at all.
- `ldcTwoDeadMakefile` (ranger-base-5jpdo) — door-b is a SECOND dead door, and
  its error line must come after door-a's or "the FIRST failed door" names
  nothing. `TestQALandedCheckReRunsTheFirstFailedDoorAloneWhenTwoDied` guards
  the pair and their order.

With no `-k` make starts no door after the first red, so if door-a's recipe is
reaped before make has FORKED door-b, door-b never runs and the arm's whole
subject is absent. The arm then reds on its own fixture guard — and the house
output filter (`^(--- FAIL|ok|FAIL)`) shows the arm name without that guard's
line, so what the next reader sees is a landed-check pin failing and not "the
box was busy". ranger-base-0wd40 measured the base rate on HEAD at 3 reds in
roughly 60 runs at one-minute load averages of 14 to 41, and 1 in 40 on the
pre-close tree, which is what makes this debt and not noise.

## The adversary is contention, not load

MEASURED 2026-12-29, linux 7.2.15, 16 cores, GNU Make 4.4.1, 40 runs per cell
unless said otherwise, each run in a fresh `mktemp -d` under
`make -j4 --output-sync=target`:

| fixture / shape | fixture control absent |
|---|---|
| `ldcBatchMakefile`, `sleep 1` (HEAD) | 0/40 |
| `ldcBatchMakefile`, sleeps removed | 0/40 |
| `ldcBatchMakefile`, witness | 0/40 |
| `ldcTwoDeadMakefile`, `sleep 1`/`sleep 2` (HEAD) | 0/40 |
| `ldcTwoDeadMakefile`, sleeps removed | **6/40** |
| `ldcTwoDeadMakefile`, witness | 0/40 |

So the two are not equally tight. `ldcTwoDeadMakefile`'s ORDER control breaks
with no load at all once its margin goes to zero, which is what load does to
it. `ldcBatchMakefile`'s window is narrower than a zero margin: stripping
door-a's death of its shell as well — `@false`, a recipe with no metacharacter,
which make execs with no `/bin/sh` in between, the fastest a door can die — is
still 0/60, and so is the same thing under `taskset` alone.

What opens it is make being DESCHEDULED between forking door-a and forking
door-b, which a quiet box never does. Reproduced by pinning make and its four
doors to ONE core beside three spinners on the same core — one core of sixteen,
for the length of the run, every spinner killed by the pid the script forked:

| `ldcBatchMakefile`, pinned, two runs of 40 | no chatter | door-b never forked |
|---|---|---|
| `sleep 1` (HEAD) | **2/40**, then 0/40 | **2/40**, then 0/40 |
| witness | 0/40, 0/40 | 0/40, 0/40 |

Door-b was never forked in both of the reds, which is the mechanism named
rather than guessed at. Note the second pinned run reproduced nothing: even
this adversary narrows the window rather than closing it, and 2 in 80 pinned is
the same order as ranger-base-0wd40's 3 in roughly 60 at a live load of 14-41.
That is what the class looks like — too rare to catch on demand, too common to
leave in a file whose reds land on whoever runs `make test` next.

## Two orders, and only one of them was a bet on the box

The fix is one witness file per fixture, `ldc-door-b-started`: door-b touches
it the moment it starts, and door-a waits for it before it dies (`ldcWaitFor`,
bounded at 30 one-second ticks, printing `fixture-wait-gave-up:` if it runs
out). That is the order the readings above are about — "door-b was forked at
all" — and it is now a fact about a file.

The OTHER order these fixtures need is that the green door's output lands after
make's error line. That one stays a sleep, deliberately, because it is bounded
where the fork was not: door-b touches its witness and sleeps two seconds,
door-a's wait notices at most one tick later and then dies, so door-a exits a
clear second before door-b — and make is single-threaded past that point, so it
reaps door-a, dumps its block and prints the error line before it can dump
door-b's. A sleep against a bounded poll is a different animal from a sleep
against a fork. The doors whose order nothing asserts (door-c, door-d) keep
plain sleeps for the same reason: a clock is fine where no guard reads it.

That second order was measured too, over the same 80 pinned runs and as its own
control: the chatter landed after make's `*** [...door-a] Error` line in every
one of them, under the old shape and the new.

`ldcWaitTicks` is 30 and not 10 on purpose. A wait that gives up is a red, so
the bound is the load at which this fix stops working; 30s against a fork is
enormous, and the only thing it costs is a mutant's wall (below).

Both guards now name the witness and say what each state means, so a fixture
that genuinely did not form says which door did not reach its point
(`ldcWitnesses`).

## What it costs, and the pins it had to keep

`go test -tags posse_arm2 -count=1 -run TestQALandedCheck ./internal/posse`:
**2.151s before, 4.075s and 4.081s after** (same box, load average 2.7-11.9,
neither suite slot held). The arms run in parallel, so the whole filter pays
about one extra second of door-b's sleep and not one per fixture.

A fixture change can weaken a pin while every arm stays green, so the mutations
these two arms' headers claim were re-run against the witness shape
(scripts/posse-landed-check planted, run, restored from the index):

| mutant | reds the arm its header names |
|---|---|
| the serial re-run never happens | yes, `TailIsTheFailedDoors…` at 2.05s |
| `first_door=${doors##*$'\n'}` — the LAST dead door | yes, `ReRunsTheFirstFailedDoorAloneWhenTwoDied` at 5.03s |
| serial body, no `-j4` | yes, `TailIsTheFailedDoors…` at its fixture guard |

The last one now takes 60.10s rather than seconds, and that is this change: with
no `-j` door-b never runs, so door-a's wait gives up twice — once in the body
and once in the re-run — at 30s each. It is a mutant's cost and no normal run
pays it.

## Not closed here

- The "and nothing else" in these arms' mutation records is stale, and not by
  this change: the arms ranger-base-ont3e and ranger-base-0w5bl added since
  2026-11-22 all read the tail the re-run makes, and their doors recurse, so
  make reports each failure twice and those transcripts hold two dead-door
  lines as well. The LAST-dead-door claim was re-measured here at its exact
  spelling and corrected in place — it reds its own arm plus those two. The
  dropped-re-run claim was NOT: the mutant run was a near one, because
  "dropping the `serial_rerun` call" leaves `rerun_rc` unset under `set -u` and
  that sentence has to be given one spelling before it can be re-measured.
  ranger-base-oxym3.
- `TestQALandedCheckDoesNotReadAnIgnoredErrorAsTheCause` carries the file's
  third `sleep 1`, and it is NOT in this class: `door-ignored` is declared
  first so make forks it first, and nothing about the arm turns on which of the
  two doors dies first — the `(ignored)` line has no `***`, so it is excluded
  from the door list whatever its position. The sleep buys nothing and costs a
  second; left alone rather than touched under a bead about something else.

Finding 1 of ranger-base-5bdkg — the aliased-make arm's `: 12] Error` guard
being GNU Make 4.3+ only — needed no change: commit 9d5b9163
(ranger-base-1jj1g) had already replaced that literal with `ldcNumericTarget`,
which accepts both spellings make has for the line. Verified on this tree, not
assumed from the commit message.
