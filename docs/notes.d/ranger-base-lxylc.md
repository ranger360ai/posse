# One floor over a sum: the forked-matcher scan's output guard (ranger-base-lxylc)

`TestQANoAssertionArmDecidesThroughAForkedMatcher`
(`internal/treepins/selftestforkarm_qa_test.go`) carried two floors. The first
is over the scan's CORPUS and ranger-base-3stpf derived it by containment
against `git ls-files`. This bead is the second, over the scan's OUTPUT:

```go
if len(hits) < 30 { … "it was 41 after ranger-base-s8b4g's sweep" }
```

Its comment claimed it caught two failures — "a regexp that stopped matching,
or a region finder that stopped finding self-test bodies". One number, two
failures, and the two populations under that sum go blind **independently**.
That is the defect, and it is not the fraction the bead title leads with.

MEASURED 2026-12-26, this box (D1 host, Linux 7.2.15-1-omarchy, go1.27.3, 16
cores), worktree `posse/jian-yang-posse-ranger-base-lxylc`, base 9f7bf897.

## The census

| population | apparatus it needs | hits | files |
|---|---|---|---|
| whole-file (`verify-*.sh`, `cleanroom.sh`) | the matcher only | 38 | 12 |
| region-scoped (everything else) | the matcher **and** `sfRegionStart` | 47 | 4 |
| total | | 85 | 16 |

By role: 47 fixture, 38 message, 0 verdict (the sweep is clean, `sfUnswept` is
empty). And the concentration that decides the shape of the fix:
**`suite-lock.sh` alone is 34 of the 47 region hits.**

## The reading that names the defect

With `sfRegionStart` replaced by a regexp matching nothing, over the arm **as
it was** at 9f7bf897:

```
720:	if len(hits) < 30 {
ok  	github.com/ranger360ai/posse/internal/treepins	0.124s
```

85 occurrences go to 38, the floor is 30, and the pin is **green** — with one
of the two failures its own comment named having happened completely, in every
script that is scanned by region rather than whole-file. The 41 the floor was
set below is a reading from 2026-09-05, two sweeps and 44 occurrences ago; the
35%-of-live figure the bead title leads with is the symptom, and the sum is the
cause.

## The guard, and why neither of the two candidates the bead priced

A **per-ROLE floor** was the first candidate. Role is the one piece of this
apparatus already covered twice: break the classifier and the role arm in the
same test reds, and so do the six controls in
`TestQATheForkedMatcherScanSeparatesTheThreeRoles`. Role is not a thing this
scan can go quietly blind *in*. Scan mode is, and nothing else in the file
read it.

A **coverage reading** (files contributing at least one hit) was the second,
and it is half right: it is the correct unit for one arm per population, and
no replacement for the count.

So: a count floor and a coverage floor, **per population**, four arms. Each
population needs both, and the table above says why — a matcher narrowed to
one spelling leaves a hit in every file while taking the count to a tenth
(coverage blind), and a region finder that keeps `suite-lock.sh` and loses the
other three files clears any count floor worth setting (count blind). The hit
carries its scan mode (`sfHit.whole`) so both readings come off one scan.

**The numbers are half the measured live count, rounded down**, and that is
the whole derivation. There is no second independent reading of "how many
matcher occurrences are there" to derive them by containment from the way
`sfAssertWalkCoversCensus` derives the corpus — the count IS the scanner's
output, and a second regexp over the same bytes is one implementation twice,
not two readings. A typed floor is therefore either loose enough to go blind or
tight enough to go stale; half is where this file draws that line. A population
losing two thirds reds (a third is below a half) and ordinary work does not:
these counts move by ones. The record is 123 (ranger-base-u2etb, old matcher)
→ 129 → 41 → 85, and the one fall in it is ranger-base-s8b4g's sweep of 88
verdicts — not ordinary work, and not repeatable: `sfUnswept` is empty, so
there are no verdicts left to sweep and what remains is fixture and message,
the two roles the invariant allows and nothing is trying to remove. Since the
sweep the counts have only grown (41 → 85 in under three months).

| | floor | live |
|---|---|---|
| whole-file hits | 19 | 38 |
| whole-file files | 6 | 12 |
| region hits | 23 | 47 |
| region files | 2 | 4 |

Re-measure them, do not nudge them. A floor raised to just under a failing
reading is a floor that has been deleted.

## The control the region finder did not have

Every control in that file drove `sfScanLines` with `wholeFile=true`, so
`sfRegionStart` — the apparatus the region half of the new floors is a witness
for — was witnessed by nothing, and those floors would have been its only
reader. `TestQATheForkedMatcherScanOnlyReadsInsideASelfTestRegion` is three
arms over one five-line body: the hit inside the `self_test()` body is found
and flagged `whole=false`, the two outside it are not, an opener the finder
cannot match yields zero hits rather than spilling into the other population,
and the same body read whole yields three hits all flagged the other way.

## Mutants

All four over the arm as it now stands, each restoring from HEAD
(`git checkout --` as a mutant restore ate this work once when it was still
uncommitted — commit first).

| mutant | hits | which arm catches it |
|---|---|---|
| `sfRegionStart` matches nothing | region 0 of 47 | region count (0 < 23) |
| `sfRegionStart` narrowed to `_`-prefixed names | region 34, in 1 file | region **coverage** (1 < 2); the count clears 23 |
| `sfMatcher` narrowed off `cat` | whole-file 5 of 38 | whole-file count (5 < 19) |
| `sfRegionStart` matches nothing, old single floor | total 38 of 85 | **nothing — `ok`** |

The second row is the whole argument for the coverage arms, and the fourth is
the defect. One more reading says it is the FLOORS doing the catching and not
some side effect of the refactor: with the region finder blind and all four
floors set to 0, `TestQANoAssertionArmDecidesThroughAForkedMatcher` passes and
only the new control reds.

## Not closed here

Nothing. The corpus half is ranger-base-3stpf's and closed; `sfUnswept` is
empty and the sweep is ranger-base-s8b4g's.
