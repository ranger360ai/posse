# ranger-base-lv014 — the conflict a replay's auto-merge does not raise: two sides, one derived numeral, the same new value

Landed 2026-12-27, git 2.56.0, this box (linux). The branch was
`posse/dinesh-posse-ranger-base-h3n11`, work tip
`6139b31e658b5ec2cb162f235d71027e60b357ec` (one commit), judged against `main`
at `5485fab8`, which had meanwhile gained `ranger-base-eomk4` (`29c9c5da`) and
`ranger-base-a42aa` (`5485fab8`). The replay is `e2d03fdd`.

The mechanical half was the ordinary shape and `ranger-base-uqyht`'s block
text is the whole recipe for it: `git merge --ff-only main` first, one
`merge-tree` per original, `cat-file blob` each path out of the merged tree,
resolve, one commit carrying the original's author identity, AUTHOR date and
subject. What is worth keeping is the half the recipe cannot warn about,
because it is not a conflict git reports.

## The reported conflict was one line, and it was trivial

`merge-tree --write-tree --merge-base=$C^ HEAD $C` reported exactly one:

```
CONFLICT (content): Merge conflict in Makefile
Auto-merging docs/notes.d/README.md
Auto-merging internal/treepins/treewidedoor_qa_test.go
```

Both sides had added one name to `QA_PKGCENSUS_PINS`, which is a sorted
`|`-joined list on one ~2.3kB line — `ranger-base-eomk4`'s
`TestQAWallMemberAbstentionRouterAsksTheCriterionAndNothingElse` and this
work's `TestNoUndeclaredReadOfACacheRootVariable`. One line, two insertions,
union resolution. `scripts`-free and uninteresting.

## The conflict git did not report: both sides wrote the same new numeral

`internal/treepins/treewidedoor_qa_test.go`'s head comment carries the ONE
live count of the tree-wide-pin class —

```
// and `make tree-check` is all of them — one hundred and sixty-nine pins
// and fourteen doors,
```

— and `TestQATheHeadCommentsPinAndDoorCountsAreTheMakefiles` (arm 4) derives
both numerals from the Makefile's door variables, so the sentence is held and
not typed twice (ADR 0098; AGENTS.md, "Landing the plane").

At the merge base that sentence read **one hundred and sixty-seven**. Each
side added one pin to a door variable, and so each side correctly rewrote the
numeral to **one hundred and sixty-eight**. Byte-identical new content on both
sides of a three-way merge is not a conflict: git took it as ONE change and
auto-merged the file clean. The derivation, which counts the UNION of the door
variables, now answers 169. MEASURED, on the merged tree before the fix:

```
--- FAIL: TestQATheHeadCommentsPinAndDoorCountsAreTheMakefiles (0.11s)
    treewidedoor_qa_test.go:6899: the head comment says "one hundred and
    sixty-eight" pins and "fourteen" doors; the Makefile has one hundred and
    sixty-nine (169) and fourteen (14).
```

The enumeration above the sentence merged correctly — each side's rows are
additions at different offsets, so both are present. Only the numeral was
wrong, and it was wrong in the one direction nothing in the merge output
pointed at: the file git said it had auto-merged.

`one hundred and sixty-nine` is therefore the only line of `e2d03fdd` that is
neither the original's bytes nor `main`'s. It is part of the resolution, not
new work.

## The class, and what finds it

**A line whose value is DERIVED from somewhere else, where both sides of a
replay moved it by the same increment.** Any monotonic hand-written summary of
a mechanically-derived set has this shape: a count, a total, a "N of M" claim,
a priced wall reading over a class whose membership changed. Two sides each
incrementing by one write the same `n+1`, and git has no way to know the
increments compose. The more careful the shop is about saying such a number in
exactly one place, the more reliably a replay lands it one short.

Nothing in the replay recipe catches it:

- `merge-tree` reports the file as auto-merged, by construction.
- `git diff --diff-filter=D` catches deletions, not stale numerals.
- the key read-back (`%ae%x1f%aI%x1f%s`) is an identity check on commits and
  says nothing about content.
- `git merge-base --is-ancestor main HEAD` is about position.

What catches it is **running the pin that derives the number**. Here that is
`make tree-check` (70.7s warm, MEASURED 2026-12-27 at a one-minute load
average of 2.29 over a five-minute 5.74, with BOTH suite slots free; `go test
./internal/treepins` under the complement door reported 37.9s inside it), and
specifically its `treepins-check` arm. A replay that resolves a conflict in a
Makefile door variable has moved the class by definition, so arm 4 is not an
optional read on such a replay — it is the second half of the resolution.

**The generalisation for the next replay seat:** after resolving a conflict,
ask what else in the tree is DERIVED from the thing you just resolved, and run
that derivation. A clean `merge-tree` over the file holding the derived claim
is not evidence; it is the failure mode.

## What this replay deliberately did not do

`internal/treepins/configdirfence_test.go`, which `ranger-base-a42aa` landed
on `main` while this branch sat blocked, says in two places that its
hand-rolled `XDG_CACHE_HOME` block and its local `cacheHomeVar` const become
one row of `posse.FenceCacheHome` "when ranger-base-h3n11 lands". It has
landed. The fold is not in `e2d03fdd`: a replay is the original's patch plus
the conflict's resolution and nothing else, and a seat that starts improving
the tree while replaying is a seat whose commit no longer pairs with anything.
Filed as `ranger-base-ihco9`.
