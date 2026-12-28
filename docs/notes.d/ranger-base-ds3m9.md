# ranger-base-ds3m9 — the clone scan's nested-root row said "already walked", and the fourth hand-written clause is the last one

2026-12-28

One live finding from `ranger-base-3d315`, which verified three closes
(`ranger-base-5a9m3`, `ranger-base-eomk4`, `ranger-base-ldpxm`) — all three
verified, every deliverable at HEAD, every claimed mutant re-planted and killed.
This is what escaped: the FOURTH class of omission found in one printed
sentence, each of the four by a separate reader typing what they saw in
`internal/posse/clonescan.go`.

Nothing here is a reopen and nothing here is a behaviour bug. Whether the walk
*should* descend past a working tree, or *should* drop a nested root, are
behaviour questions and this is not one: what was wrong is only that the report
claimed a coverage it does not have.

## What failed

`cloneScanRoots`' dedup arm recorded a `clone_roots:` entry nested inside an
earlier root as

    Skip: "inside " + AbbrevHome(r.Dir) + ", already walked"

and `reportUndeclared` rendered that on the roots line as
`(config clone_roots:; NOT walked — inside ~/…, already walked)`.

The descent's depth budget is counted from the OUTER root — `walk(s.Roots[i].Dir, 0)`
against `cloneScanMaxDepth` — so the named root's subtree is reached only as far
as the outer root's *remaining* budget, which is shallower than naming it would
have bought by exactly the nested root's own depth. "Already walked" is the one
sentence on that line an operator acts on: it says the edit bought nothing
because the ground was covered. It bought nothing; the ground was not covered.

The population is the ordinary one and not a contrived nesting: `clone_roots:`
holding both `~/src` and `~/src/<something>`, the second added precisely because
depth was wanted under it, drops the second as covered — and the clones it was
added for are a level or two past where the first root's budget runs out.

MEASURED 2026-12-28, this box (linux 7.2.15-1-omarchy, go1.27.3, git 2.56.0), at
HEAD `0e97a172`, from an arm-2 probe reusing `clonescan_qa_test.go`'s own
fixtures, with `capped=false` and `unreadable=[]` asserted so a miss stays
attributable:

| tree | at | result |
|---|---|---|
| `plain` | `<wt root>/plain/seat-1` | found (CONTROL) |
| `buried` | `<wt root>/a/b/c/d`, with `clone_roots:` naming `<wt root>/a/b` | MISSED |
| `free` | `<standalone>/c/d`, with `clone_roots:` naming `<standalone>` | found (COUNTERFACTUAL) |

The counterfactual is what says the depth is the cause and not the fixture: the
identical tree at the identical depth below a root that is NOT nested under an
earlier one was found in the same run.

Nothing read the string. `grep -rn "already walked"` over every `_test.go` in
`internal/posse` and `internal/treepins`: zero hits. The one arm about
overlapping roots, `TestCloneScanCountsATreeOnceHoweverManyRootsReachIt`,
exercises the opposite direction — a config root that CONTAINS the session
worktree root, the case the code deliberately does not drop — so neither the
sentence nor its truth had ever been read by a pin.

## The fix, two halves

### The row says what the skip cost

`cloneScanNestedSkip` prices the drop in levels, in three arithmetic branches —
nested above the budget, exactly at it, and past it:

    inside ~/X, and reached only by the descent from THERE — this root sits 2
    level(s) below it, leaving at most 1 of the descent's 3 levels for its own
    subtree, 2 shallower than naming this root buys

    inside ~/X, 3 level(s) below it, which is the whole of the descent's depth 3
    — so that descent reaches this root and NOTHING under it

    inside ~/X, 5 level(s) below it, and the descent from there stops at depth 3
    — 2 level(s) above this root, so nothing of it was walked at all

AT MOST, and not "exactly": the descent also stops at a working tree and skips a
dot-prefixed or symlinked entry, so an ancestor between the two roots can cost
the whole subtree while the depth arithmetic still reads 2. Those three are
named in the report's own scope clause; this number is the depth and claims to
be nothing else. The depth is counted by `cloneScanNestedDepth`, which makes the
SAME climb `underSameDir` makes — `samePath` at each step, `filepath.Dir` to
ascend — so the number in the row cannot disagree with the containment test that
produced the row.

The reason also never contains the word "walked": `reportUndeclared` prefixes
every reason with `NOT walked — `, so a reason opening "which was walked" reads
as its own contradiction on the one line the operator is looking at. (It did, in
the first draft.)

### And the reason the fourth clause is the last one typed by hand

Round 4 of one sentence, each round one person reading `ScanClones`:

| bead | found |
|---|---|
| `ranger-base-vtkv6` | 2 of the descent's silent skips (dot-prefixed entry, symlink to a directory) |
| `ranger-base-5a9m3` | the 3rd (the descent stops at a working tree), from the `ranger-base-r20gf` verify |
| `ranger-base-ds3m9` | the 4th, from the `ranger-base-3d315` verify |

The three pins 5a9m3 landed are good pins: they assert literal substrings of the
scope string, which is what a pin over a printed claim is for. That is also the
whole of the problem. The printed scope is a hand-written list of the walk's
blind spots, derived from nothing; its completeness is a property of how
carefully the last reader read `ScanClones`, and no assertion over its text can
notice a fifth omission.

So: a census, not a clause — the turn `ranger-base-ldpxm` took one bead earlier
for the same reason, retiring ~140 lines of clause rule for a ban plus a
three-row priced register because no tuning of the clause could hold. The
worked examples this tree already had are `wsaVariableCommandRegister`,
`twdTreepinsExcluded`, `credLandUnpinnedSupply` and `otytwAllowed`.

`internal/posse/clonescandrops_qa_test.go` (arm 2) holds **17 branches** —
every `if` in `cloneScanRoots` and in `ScanClones`, which covers the `walk`
closure and the root loop that drives it — against either a clause the report
prints or a price: one sentence from a human saying why the reader does not need
to know. The key is the function plus the whole `if` head, init statement and
condition, whitespace-collapsed, so a reflow does not red the pin and a
rewording of the decision does.

Four arms, and each one is a way the register could go stale:

1. a branch no row prices;
2. a row whose branch is not in the file any more;
3. a clause a row names that is no longer a string *literal* in the file the row
   names — prose about a clause does not count, which is the one distinction
   that made the fourth class findable at all;
4. the renderer no longer carrying reasons to the reader at all, which arms 1-3
   would pass intact.

And a fifth pin, `TestQAEveryCloneScanDropHelperIsPriced`, closes the one move
that gets past a branch census: put the decision in a helper and the branch
disappears from both functions. Every function those two call is priced too —
one line each, saying what it can DROP — so writing the helper costs the same
sentence as writing the branch.

## Measured: the mutants

Five planted in the live source, each run against the pin and restored
(2026-12-28, this box):

| mutant | died at |
|---|---|
| a new `strings.HasSuffix(e.Name(), "-ignored")` skip in the descent | arm 1, naming `clonescan.go:304` and the condition |
| `stopping the descent at a working tree` reworded in the report | arm 3, naming the branch and the clause |
| `depth >= cloneScanMaxDepth` moved into a new `cloneScanTooDeep` helper | the helper pin AND arms 1 and 2, three sites |
| `seenTree[dir]` → `seenTree[dir] == true` | arms 1 and 2 |
| the roots line's `"; NOT walked — " + r.Skip` cut to `""` | arm 4 |

And two for the finding's own half: the pre-fix call site (`Skip: "inside " +
AbbrevHome(r.Dir) + ", already walked"`) killed
`TestCloneScanANestedRootsRowPricesTheDepthItCostAndNotZero`, which named the
roots line and the tree it had missed; the pre-fix reason builder killed
`TestCloneScanANestedRootPastTheDepthBudgetSaysNothingOfItWasWalked`, which
named the arithmetic branch.

## What the census cannot see

Said out loud, because this file's whole subject is a coverage claim that
overstated itself.

- **A drop one level further out.** `cloneScanRoots` is handed its config by
  `YamlList` and the report is rendered by `reportUndeclared`. A `clone_roots:`
  entry lost in the YAML reader, or a Skip the renderer declines to print, is
  outside the census. The renderer half has one arm (the `NOT walked` line); the
  parser half has none.
- **Whether a clause is TRUE.** The census asks that each branch be accounted
  for, never that the account is accurate — "already walked" would have passed
  every arm of it. That question is the behaviour pins' in
  `clonescan_qa_test.go`, one per class, and it is why those stay.
- **Prose.** The comments explaining these branches are not read. A row's clause
  has to be a string the report prints.

## Not closed here

Behaviour is unchanged and was never wrong. Whether the walk should descend past
a working tree, budget depth per root, or walk a nested root anyway are
behaviour questions this bead deliberately does not answer; the report now
prices what the current behaviour costs, which is what the operator reads before
deciding any of them.
