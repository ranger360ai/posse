# The reopen census reads each revision's delta, not its content (ranger-base-pk9pd)

*2026-12-28 · dinesh*

## What `posse scorecard` was spending

`ReopensFromGit` (`internal/posse/scorecard.go`) is how the scorecard's
`closed-no-reopen` column is computed: bd's own snapshot has no status
history, so the census walks the git history of `.beads/issues.jsonl` and
counts closed→not-closed transitions per id.

It walked that history one whole REVISION at a time. `git log --format=%H
--reverse` for the sha list, and then, for every sha:

```
git show <sha>:./issues.jsonl
```

through `gitBead` — which is `exec.Cmd.Output()`, the whole blob in one
`[]byte` — followed by `strings.Split(string(blob), "\n")`, which copies the
whole thing again as a string.

MEASURED 2026-12-28 on the crew box, over this instance's own census:
41,152,948 bytes of `issues.jsonl`, 4,835 lines, **2,286 revisions** touching
it. That is **94.2 GB read and re-parsed** per `posse scorecard`, with the
blob and a full string copy of it live at every step. The table at the foot
of this page is what it actually cost.

This is ranger-base-3ywg2's defect — the bead-loss census slurping a 767 MB
`git log -p` into one `[]byte` — in the one place that bead's scope did not
reach. `ReopensFromGit` is not on the dispatch path: `cmd/posse/main.go`'s
`posse scorecard` is its only caller, so it costs an operator command's wall
and peak rather than every `dispatch --watch` pass, and the per-pass pin
could not see it.

**The arithmetic sits the other way round from the bead-loss walk, and that
decides what a fixture has to look like.** The bead-loss slurp held the
HISTORY, whose size grows with every commit while the file stays flat — so a
fixture proves itself there with a large `log -p` output over a tiny store.
This slurp held one REVISION at a time (the blob went out of scope each
iteration), so what it cost was never the history's size but the STORE's,
2,286 times over. A fixture of three hundred tiny commits shows no
difference at all.

## What changed

One `git log -p` walk through `gitBeadLines` (beadloss.go), with a running
per-id status map — the reader `removedBeads` moved onto under
ranger-base-3ywg2, and for the same reason:

```
git log --format=%x00%H --reverse -p --diff-merges=first-parent --no-renames -- issues.jsonl
```

`--diff-merges=first-parent` is what keeps a merge's net change in the walk
at all (rangerhq-boco); the running map having already applied the side
branch's own commits is what keeps it from counting that change twice.

Each `\x00`-prefixed line is a commit boundary. Between two of them the walk
collects the commit's changed census lines — `plus` is id→status for the
lines it wrote, `minus` the ids whose lines it dropped — and resolves them at
the boundary: a `+` compared against the running map and then written into
it, and a `-` with no matching `+` deleted from it. Both maps are `clear`ed
rather than reallocated, because on this census every sync restamps nearly
every line.

The function's shape is unchanged: a `map[string]int` of transitions, `nil`
for unknown. Three things to know about the edges:

- **Fewer than two revisions is still `nil`.** That was `len(shas) < 2` over
  the sha list; it is now a count of commit headers in the walk, which drops
  the separate `git log` invocation. `ScoreIssues` keys `ReposWithHistory`
  on exactly this `nil`, and the redirect pins depend on it: the `beads:`
  entry under ADR 0012 D3-C tracks no jsonl of its own.
- **A scan error now returns `nil` too.** A line over `beadsLineCap` ends the
  walk mid-history, so what is in the map is a fragment of the census. There
  is no error channel on this function and a partial count would render as a
  whole one, so it goes back as the "?" it really is. The old code's
  equivalent — a `git show` that failed — was a silent `continue`.
- **A commit that deletes the census outright empties the map**, where the
  old walk's `git show` failed and it silently kept the previous revision's
  content.

## Why the delta walk counts the same thing

Only a line that CHANGED can carry a transition: an id whose line is
untouched between two revisions has the same status in both, and
closed→closed is not a transition. A changed line is exactly a `-`/`+` pair
in the diff. So comparing a commit's `+` lines against the running map
counts what comparing two whole revisions counted.

The arm that is easy to miss is the other one. A `-` with no `+` for that id
is the line LEAVING the census, which the content walk saw as the id
dropping out of its map (it rebuilt the map from each revision's content, so
an absent id was simply absent). Without the delete, a delta walk is still
holding `closed` when that bead is re-filed `open` later, and scores a reopen
the walk it replaced never scored. That arm is the mutation the pin is aimed
at.

What is NOT equivalent, in two shapes this census does not have and which are
bd export bugs rather than reopen counts: an id on two lines of one revision
(the content walk took the file's last such line, this takes the commit's
last such `+`), and the whole-census deletion above. Ordering is `--reverse`
over git's own output, as it was — parent before child for a linear history;
a branchy one was already approximate here, because the content walk chained
whatever two shas git printed next to each other as though they were parent
and child.

## The pin

`internal/posse/scorecardstream_qa_test.go`, arm 1, the same shape as
`TestQABeadLossCensusDoesNotReadTheHistoryIntoMemory`: child process, a
`HeapSys` budget, and the read this replaced kept verbatim as a
counterfactual over the same fixture. `rcsBudget` is 64 MB for the same
derivation as `blsBudget` — one line at a time, so the floor is
`beadsLineCap` (8 MB) plus the running map plus a Go runtime — and it is a
ceiling, not a tuning knob.

Its own fixture, because of the arithmetic above: 26,000 beads with
descriptions long enough to make a **70 MB store**, which is larger than the
budget, over five revisions. A revision read whole costs at least its own
bytes and `string(blob)` copies it while the blob is live, so a store at or
over the budget is one a per-revision walk cannot fit under — stated as a
guard, so shrinking the fixture cannot quietly turn the counterfactual into
decoration.

The third assertion is the one neither memory pin had before: both walks must
report the SAME count. The fixture closes a run of 600 beads, reopens 200 and
holds 100 (both closed→not-closed), and then closes, **drops** and re-files
100 more — a different run, so the expected count is 300 either way and a
drift shows up as the two walks disagreeing rather than as a number nobody
can check.

MEASURED 2026-12-28 on the crew box, over that fixture: **11 MB of heap
streamed against 443 MB read a revision at a time**, for the same 300
reopens. The pin's own wall is 5.0s warm (14.6s cold), and a `-run` filter
takes no suite slot.

MUTATION, MEASURED: removing the delete arm from the flush reds the
equivalence assertion at **400 reopens against 300**, with the memory half
still green and the failure message naming the 400 as "this walk keeping a
dropped bead's last status". The per-revision counterfactual is the mutation
for the memory half, and it runs on every pass.

## Both walks, on the live store

A fixture is a fixture, so BOTH arms were also run against the census that
produced the bead — the child half of the pin, pointed at this instance's
live store, in each mode. MEASURED 2026-12-28 on the crew box, 41.2 MB over
4,835 lines and 2,286 revisions:

| | wall | heap from OS | peak RSS | allocated | reopens |
|---|---|---|---|---|---|
| per-revision (`git show` × 2,286) | **570.1s** | 290.8 MB | 262.1 MB | **219.2 GB** | 7 over 7 ids |
| streamed (`log -p`) | **80.6s** | 11.4 MB | 24.9 MB | **1.76 MB** | 7 over 7 ids |

```
SCORECARD-REOPENS known=1 reopens=7 ids=7 heapsys=304939008 totalalloc=235402987880 peakrss=274882560
SCORECARD-REOPENS known=1 reopens=7 ids=7 heapsys=11960320  totalalloc=1845992      peakrss=26107904
```

**7.1x the wall, 25.5x the heap, 10.5x the peak RSS and 124,000x the
churn** — and the same seven reopens over the same seven ids. That last
column is worth more than the rest of the table: it is the equivalence claim
checked against a real 2,286-revision history, with real merges and real
branchy ordering in it, rather than against the fixture that was built to
agree.

Peak RSS is the whole child, which is internal/posse's test binary; `posse
scorecard` does not carry that baseline. `heapsys` is the walk's own share.

Two things the table says that the arithmetic above did not. The old walk's
churn is 219.2 GB against the 94.2 GB it READ, which is the blob, the string
copy and the unmarshal targets — the bead estimated "about 190 GB" and it was
219. And the new walk's churn is 1.76 MB, not 94 MB, because a real sync
commit restamps a handful of lines and not the whole projection: the delta
walk only ever unmarshals a line some commit actually changed, where the
content walk re-parsed all 4,835 of them 2,286 times over.

Note too which way round this census's bulk sits, because it is the opposite
of what the bead-loss fixture assumes: 41.2 MB over 4,835 lines is ~8.5 KB a
line, so the store is long records and not many of them. That is why the
running map is cheap here and why the thing worth not holding is the line.
The bead's own description put the split slice at ~100k elements; it is
4,835.
