# ranger-base-ldpxm — the state-dir pin's retirement marker let a re-assertion through

2026-12-28

One live finding from `ranger-base-u9fqs`, which verified four closes
(`ranger-base-vf2kc`, `-h3n11`, `-otytw`, `-trkog`); the other three verified
clean. This is a coverage hole INSIDE `ranger-base-otytw`'s finding-1 pin,
`TestQANoCodeCommentCallsPosseStateDirSessionWritable`
(`internal/posse/verify_otytw_qa_test.go`, in `$(QA_DOC_PINS)`). otytw stays
closed — a pin that is wrong about what it measures is live work, filed, not a
reopen.

## What failed

otytw's pin held the CLAIM rather than the word, in two predicates: the hit's
contiguous `//` block names `state/`, and the clause leading up to the phrase
carries no retirement marker (`not`, `used to be`, `no longer`). The clause was
cut back to the last sentence end before the hit, so a bare `not` ANYWHERE in
that sentence retired the claim — including a `not` about something else, in a
sentence asserting the dead thing.

The pin's own header had already made the argument against itself. It excluded
`never` from the marker list by name — "the commonest word in these files and a
re-assertion would carry it by accident" — with the worked example
"machine-local, derived and never committed, and session-writable by design".
The surviving mutant is that example with one word changed.

MEASURED 2026-12-28 (this box, linux 7.2.15-1-omarchy, go 1.27.3): a bare `not`
occurs in 10,050 of 99,437 comment sentence-fragments in this tree's shipped
`.go` — one sentence in ten. That is a base rate, not a hypothetical.

## Why the obvious repair does not work

The bead offered two remedies and judged both workable. The first — require the
marker within the last few words before the phrase, rather than anywhere in the
sentence — **cannot be tuned**. MEASURED 2026-12-28 by applying otytw's own
clause walk to the three live hits and to the mutant:

| clause | marker | words between marker and phrase |
|---|---|---|
| `Not` (`backup.go:96`) | `not` | 0 |
| `It is not` (`promote.go:24`) | `not` | 0 |
| `The reason that used to be given here — state/ "stays` (`promote.go:438`) | `used to be` | 5 |
| `state/ is not committed, and is ` (the mutant) | `not` | 3 |

No window admits 5 and refuses 3. And the window is defeated by construction at
any size: drop one word and `state/ is not committed, session-writable by
design` puts the marker one word out. A rule whose evasion is a shorter
sentence is not a rule — so remedy 1 is a narrower spelling of the same hole,
and this fragment records that because the bead did not.

## What landed

Remedy 2, which the bead already judged the smaller and safer of the pair: a
ban on the phrase over shipped `.go`, with `otytwAllowed`, a priced register
holding the three sites that DENY the claim (`backup.go`, `promote.go` twice —
all `ranger-base-dckz1`'s corrections).

- **Smaller.** The clause walk it retires was ~140 lines (`otytwHits`,
  `otytwComment`, `otytwIsRetired`, `otytwHit`, the marker list and the
  `state/` predicate), against three register rows and a whitespace
  normalizer.
- **Safer.** otytw's three declared blind spots all close: a claim in a comment
  block that never spells `state/` reds now (it was green by design before), and
  so do a `/* */` comment and the phrase in a string or an identifier — they are
  occurrences of the phrase like any other.
- **The register key is the file plus the whole source line, whitespace-
  collapsed.** A reflow or re-indent does not red the pin; a REWORDING does.
  That is the sensitivity a register wants: the row prices the words, so
  changing the words re-prices the row.
- **The positive arm is now the register's own staleness.** otytw counted
  occurrences of the bare subject and failed on zero, because "no shipped
  source makes the claim" is equally true of a walk that read nothing. An
  unmatched row is a FAILURE here, so the pin asserts that three named sites
  were opened and read. A walk that read nothing reds three times, by name.
- **What the register costs** is one row for the next TRUE use of the adjective
  in shipped `.go`, priced by a human when it is written. There is none today;
  the true uses the pin's header cites (ADR 0023's L3 probe inputs, ADR 0038's
  redirected `commondir`) are markdown, which this walk does not read. Markdown
  stays the one declared blind spot.

The test name, its `$(QA_DOC_PINS)` membership and `make doc-check` are
unchanged, so `internal/treepins/treewidedoor_qa_test.go`'s derivation needed
nothing; its head comment described the retired mechanism and was corrected.

## Mutation grade

MEASURED 2026-12-28, this box, at HEAD `e76c09cc`. Each mutant planted into the
tracked source, `md5` recorded, `go build ./...` run, the pin run, the tree
restored with `git restore --source=HEAD --staged --worktree` before the next —
`git status --porcelain` and `git diff --no-ext-diff HEAD` over both plant
targets empty at the end. Battery: a script run by path, not an inline loop.

| mutant | `go build` | `md5` | pin | wanted |
|---|---|---|---|---|
| A  dckz1's correction dropped, pre-fix sentence back | 0 | `b85b9ca4` → `05b3b882` | RED, `backup.go:96` | RED |
| **B  re-assertion with an unrelated `not` — THE SURVIVOR** | 0 | `b85b9ca4` → `25f45f10` | **RED**, `backup.go:96` | RED |
| C  the phrase in a comment trailing code | 0 | `b85b9ca4` → `3472b764` | RED, "outside a comment" | RED |
| C2 the phrase in a string literal | 0 | `b85b9ca4` → `1e330df5` | RED, "outside a comment" | RED |
| D  the claim in a block that never spells `state/` | 0 | `b85b9ca4` → `9708f21c` | RED (was GREEN by design) | RED |
| E  a register row's comment reworded, claim still denied | 0 | `7daf7144` → `d7d819f5` | RED, row 1 unmatched | RED |
| F  a register row's comment re-indented only | 0 | `7daf7144` → `a3715ea3` | GREEN | GREEN |

Mutant B's `md5` is the figure `ranger-base-ldpxm` and `ranger-base-otytw` both
record (`b85b9ca4` → `25f45f10`), so the survivor graded here is the bead's
repro byte-for-byte. Mutant A's differs from otytw's recorded `47b5268f`
because the plant here is a one-line pre-fix sentence rather than otytw's exact
original block; it exercises the same arm and the figure is this battery's, not
a contradiction of that one.

Mutants D, E and F are new. D is otytw's first declared blind spot, graded
because closing it is the argument for the ban. E and F are the register's own
two directions: a reworded row must red, a re-indented row must not.
