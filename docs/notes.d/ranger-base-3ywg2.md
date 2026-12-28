# The bead-loss census streams `git log -p` instead of slurping it (ranger-base-3ywg2)

*2026-12-28 · dinesh*

## What the pass was spending

`posse dispatch --watch` peaked near 3 GB of RSS on every pass and freed it
again. Monica found it by sampling `/proc`: the loop read 2.87 GB mid-pass
and 0.10 GB between passes, `VmHWM` 3.0 GB. Not a leak — a transient, once a
pass, on a 27 GB box also carrying up to six seats, some of them running a
suite at 7.6 GB. That is what tipped the box into memory pressure and got a
background process reaped.

It is `removedBeads` (`internal/posse/beadloss.go`), reached once per
configured repo per pass from `WarnLostBeads` (`dispatch.go`). It ran

```
git log --format=%x00%H %at -p --diff-merges=first-parent --no-renames -- issues.jsonl
```

through `gitBead`, which is `exec.Cmd.Output()` — the whole output in one
`[]byte`.

The trap is that the output's size is the HISTORY's, not the store's. Each
commit's diff is the lines that sync restamped, so the output grows with
every commit forever while the file stays roughly flat. MEASURED 2026-12-28
on the crew box, over this instance's own census — 41 MB `issues.jsonl`,
2,285 commits touching it:

| | peak RSS | wall | removed lines found | bytes read |
|---|---|---|---|---|
| slurped (`.Output()`) | **2,386,620 kB** | 61.4s | 10,352 | 766,787,141 |
| streamed (`StdoutPipe` + `Scanner`) | **6,476 kB** | 68.7s | 10,352 | 766,787,141 |

767 MB of output, and `bytes.Buffer` grows by doubling and copying, so the
peak is roughly twice the final size. 368x, same findings, same bytes. The
~7s is the scanner's work moving from after git's exit to alongside it, not
new work.

## What changed

`gitBeadLines` (beadloss.go) is `gitBead` for a command whose output is
unbounded: it pipes stdout and hands each line to a callback, holding one
line. Two call sites moved onto it, both `log -p` over the census:

- `removedBeads` — the per-pass walk, the whole of this bead.
- `readdsID`, via `exemptRange` — bounded by a `from..to` range rather than
  by all of history, but the same class, and it now also STOPS at the first
  re-addition it finds instead of reading the range out.

The error shape is the one the callers already branched on, made explicit:
`gitBeadLines` returns `(run, scan)`. `run` is git's own failure — not a
checkout, no history, a bad range — which every caller swallows as "no
census here". `scan` is a line this process could not read, which is a
PARTIAL census and must be shouted about. They are never both set: a scan
error closes the pipe, git then dies of EPIPE, and that exit is the reader's
doing rather than a verdict on the history, so `scan` wins. An early stop
from the callback is discarded the same way.

`beadsLineCap` (8 MB) is named once now rather than written out twice. It is
the only thing a walk holds per line, so it is also the file's whole answer
to what the census costs.

## Pin

`TestQABeadLossCensusDoesNotReadTheHistoryIntoMemory`
(`internal/posse/beadlossstream_qa_test.go`, arm 1).

Nothing caught this and the reason is worth keeping: every other pin on this
mechanism asks what the census FINDS, and a slurp finds exactly what a
stream finds. The cost is invisible to a correctness test, and it grows with
the repo's history rather than announcing itself, so the first thing to say
it was `/proc`.

The pin builds a history of the real shape — 900 bead lines, 300 commits,
every commit restamping every line — runs the census in a CHILD PROCESS so
the heap reading is that walk's and nobody else's, and asserts the child's
`HeapSys` stays inside a 64 MB budget. MEASURED 2026-12-28 on the crew box:
216 MB of `log -p` output over a 374 KB store, **11 MB** of heap streamed,
4.69s for the test.

Three things keep it from going quiet:

- The counterfactual runs in the same test over the same fixture:
  `blsRemovedBeadsSlurped` is the read this replaced, kept verbatim, and it
  must come in OVER the budget. It reads **775 MB** — 3.6x the output, which
  is the doubling. A memory bound with no counterfactual proves only that
  today's fixture is small.
- Both walks must find removals, and the same number of them. A walk that
  reads nothing is cheap, and without this the pin passes for a census that
  has been disarmed.
- The fixture is refused outright if its output is under twice the budget,
  since below that a slurp could fit and the arm could not fail.

MUTATION, MEASURED: pointing the stream arm at the slurping counterfactual
reds at 771 MB over the 64 MB budget, with a message naming `gitBeadLines`
as the streaming read.

`blsBudget` is a ceiling, not a tuning knob: if a change makes the census
need more than 64 MB, the census is holding something it should be
streaming, and raising the budget is the wrong repair.

## The same walk, on the live store

The fixture is a fixture, so the shipped path was also read once against the
census that produced the bead. MEASURED 2026-12-28 on the crew box, the
child half of the pin pointed at this instance's live store:

```
BEADLOSS-STREAM removed=4216 heapsys=53805056 totalalloc=92742032 peakrss=69558272
```

**66 MB of peak RSS**, 66.4s, against the **2.33 GB** the slurp took over
the same history — and the census still finds its removals (4,216 distinct
ids; the 10,352 in the table above is `-{` LINES, which the map dedupes by
id). That 66 MB is mostly internal/posse's test binary, which is what the
child is; the dispatch binary does not carry it, and the heap the walk
actually took is the 51 MB of `heapsys` — a cold Go heap plus the 8 MB line
cap.

`totalalloc` is the churn, 88 MB of it: every removed line in the history
gets a `json.Unmarshal`, which is why TotalAlloc is the wrong reading for
this pin and HeapSys is the right one. Streaming does not reduce the churn
and was never meant to — the defect was retention.

## Not closed here

`ReopensFromGit` (`internal/posse/scorecard.go`) is the same class and worse
— `git show <sha>:./issues.jsonl` for EVERY revision, each slurped whole and
then `strings.Split` over the whole blob, 2,285 times on this instance. It
is NOT on the dispatch path (only `posse scorecard` reaches it), which is
why it is out of this bead's scope rather than fixed in it.

- ranger-base-pk9pd
