# A ratio whose denominator nothing accounted for

ranger-base-m97o0, 2026-12-26. ranger-base-9asz6 gave the hook wall's clean
line a denominator, because the line without one read as a verdict on the box
while being a verdict on a config list. The denominator was the right fix. It
also opened a second unstated thing, and this is it.

## What the line said

```
hook wall (promote): 1 repo(s) carry this binary's render — of 2 declared in
config beads_visibility:, which is every repo this sweeps; a clone that list
does not name is swept by nothing
hook wall · undeclared (promote): no repo outside config beads_visibility:
holds a working tree under the walked roots — …
```

MEASURED 2026-12-26, this box, against
`TestHookWallSweepCleanLineNamesTheListItSwept`'s own fixture (two declared
repos, one of them removed). That is the whole report. `Measured` is 1 and
`Declared` is 2, and the repo making up the difference appears nowhere: not
named, not counted, no reason given. The natural reading of `1 … of 2
declared` is "one declared repo does NOT carry the wall" — a finding, and a
finding is the one thing that branch has just established there isn't.

The two reasons a declared repo goes unmeasured are `absent — no such
directory` and `not a git repository` (`hookfresh.go`), and the sweep records
both on the repo's row. Nothing printed them. The Managed skip, which is the
third way a declared repo goes unmeasured, has printed its repo and its reason
since ADR 0052 — so the arm that was missing is the one covering the two
reasons an operator can actually fix.

The invariant is one the house already states somewhere else and pins by
derivation: `TestQAEveryCountedSkipReasonHasAReportingSite` reads every `skip*`
constant out of `refillreport.go` and requires each to appear as the first
argument of a `skipf`/`skipNf` call — "a counted skip reason has a reporting
site", for the dispatch refill. The hook wall's skips are counted too, as the
gap `Declared - Measured - Managed`, and had no equivalent. Nothing derives
that rule across the tree, so nothing said so; generalizing it would be
inventing a mechanism, which is not this bead's.

## Why it escaped the close that introduced it

Because the pin for the denominator constructs the divergent state as its
**fixture**. `TestHookWallSweepCleanLineNamesTheListItSwept` declares two repos
and removes one precisely so `Declared` and `Measured` differ — a report that
printed the same number twice cannot pass it — and then asserts the ratio, the
list's name and the scope clause. It never read what else the branch said about
the repo it had just removed. The output in that state had not been read.

## What landed

`ReportHookWall` gained one arm, printed on every branch that reaches it:

```
hook wall (promote): 1 of 2 declared in config beads_visibility: were not
measured at all — no verdict either way, and config outliving a checkout is
not a stale wall
  <the config key, as the operator typed it>
    absent — no such directory
```

So the arithmetic closes: `Measured + Managed + unmeasured == Declared`. The
rows print the config key and not the resolved `Dir`, because `Dir` is
`absResolve`'d and on a box whose home or temp root is behind a symlink it is
not the string in the file a reader would go and edit. Managed rows are
excluded, because the Managed arm prints them under a heading that says the
thing a reader needs about them and this one does not — posse declines to write
there, and nothing of ours is going stale.

The `Measured == 0 && Managed == 0` branch prints the same rows under its own
line. `0 of 2 repo(s) … are present and git — nothing measured` was a count
over a list whose entries it did not name, and that branch's reader is the one
most likely to be holding the config they are about to edit.

## The mutation arm

The defect reached main through a pin whose fixture IS the divergent state, so
the fix is pinned by mutation and not by reading. Eight mutants over
`hookfresh.go`, each applied to a pristine copy, with both suite arms' pins run
and every pin's own verdict recorded — battery at
`~/homes/ranger/personas/gilfoyle/m97o0-denominator-battery.sh`, run by path
from the worktree root.

The three pins are **A** = `TestHookWallSweepCleanLineAccountsForTheGapInItsDenominator`
(new, arm 2), **B** = `TestQAHookWallReportCountsAManagedRepoUnderNeitherSkipHeadingTwice`
(new, arm 1), **C** = `TestHookWallSweepSeparatesAbsentReposFromFindings`
(pre-existing, arm 2, extended here).

| # | mutant | verdict | killed by |
|---|---|---|---|
| M0 | comment whitespace only (control) | GREEN | — |
| M1 | the unmeasured arm removed (the pre-change line) | RED | A and B |
| M2 | header printed, `hookWallSkipRows` not called | RED | A and B |
| M3 | rows printed, header dropped | RED | A and B |
| M4 | count is `Declared - Measured`, folding Managed in | RED | B only |
| M5 | row filter no longer excludes Managed | RED | B only |
| M6 | the nothing-measured branch prints no rows | RED | C only |
| M7 | rows print `r.Dir` instead of `r.Config` | ~~GREEN~~ **RED** (corrected 2026-12-27, laurie) | A — see the correction below |

`TestHookWallSweepCleanLineNamesTheListItSwept` — the pin ranger-base-9asz6
landed, and the pin this defect escaped through — killed **none** of the seven
live mutants, which is the measurement that says this fix needed its own pins
rather than an assertion bolted onto that one.

M4 and M5 are why B exists and why it is in arm 1: the arm-2 fixture declares
no managed repo, so both mutants pass A and are defects only against a fixture
that has one. One managed repo beside one absent repo is that fixture, and it
holds both halves at once — the count that must exclude Managed, and the
managed line that must appear under exactly one heading. M6 is the branch
neither new pin reaches, and C is the pin that was already standing in it.

**M7 is a venue gap and not coverage.** On linux `/tmp` is a real directory, so
`absResolve` of a fixture path returns the path itself and `r.Dir` equals
`r.Config` — no assertion in either arm can tell them apart here. On darwin,
where the temp root is behind `/var → /private/var`, the same mutant is
killed; `TestHookWallSweepSeparatesAbsentReposFromFindings` carries the same
note about the same two fields, from the same measurement. ci.yml's macos legs
are the venue that reads it.

**CORRECTION, 2026-12-27, laurie (ranger-base-r20gf), verifying this close.**
M7 is not a venue gap. It was a property of this fixture's KEY SPELLING, not
of the box. `sweepHookWall` resolves a declared repo with
`absResolve(ExpandTilde(key))`, and `absResolve` is `filepath.Abs` — which
CLEANS — followed by `resolveExisting`; the symlink half is only one of the
two ways the key and the directory can differ. Any key whose spelling is not
already clean makes them differ on **every** box with no symlink anywhere. A
trailing slash is the cheapest such spelling, and `~/…`, which `ExpandTilde`
rewrites, is the one an operator actually types — and the operator's own
`beads_visibility:` keys are exactly the audience the `r.Config` choice exists
for.

The repair is one line in A's fixture: `plain` is declared as `plain + "/"`,
A asserts the row carries the key AS TYPED and asserts it does NOT carry the
resolved directory. MEASURED 2026-12-27, this box (Linux 7.2.15-1-omarchy,
go1.27.3, git 2.56.0), the whole eight-mutant battery re-run UN-COMBINED
against a pristine `hookfresh.go` each time (A/B/C as above, filter
`HookWall|Hookfresh|HookFresh|ManagedHooks` over both arms):

| # | arm 2 | arm 1 |
|---|---|---|
| M0 control | SURVIVED | SURVIVED |
| M1 | A | B |
| M2 | A | B |
| M3 | A | B |
| M4 | — | B |
| M5 | — | B |
| M6 | C | — |
| M7 | **A** | — |

So M1-M6 reproduce exactly as recorded, and M7 is now held by the arm it was
always a defect against. The darwin reading above was not wrong, only
narrower than the claim it was offered for: the mutant was killable here all
along, and "no assertion in either arm can tell them apart here" was a
statement about the assertions, read as a statement about the venue. The
`TestHookWallSweepSeparatesAbsentReposFromFindings` note this section points
at carries the same over-reading about the same two fields, and is left
standing: that arm's rows are not respelled, so for THAT arm the reading
still holds.

## A reading, not a change

The watch preamble is pinned to sweep once per loop by
`strings.Count(s, "hook wall (watch)") != 1`
(`hookwallsweep_qa_test.go`), and this arm wears that same heading — as the
Managed arm has since ADR 0052, which is the precedent followed here: both are
verdicts about the same config list in the same pass, where
`hook wall · undeclared` is a different question and earns its own
sub-heading. That count is therefore exact only for a fixture with neither a
managed nor an unmeasured repo, which is the fixture it has: one declared repo,
present and stale. It cannot go false-green — the check is an equality — so
nothing was changed here, and the pin's proxy is recorded as one step weaker
than its claim rather than quietly relied on.

## On this box, today

All four `beads_visibility:` keys resolve to present git repositories
(MEASURED 2026-12-26), so `Declared == Measured`, the new arm's count is zero
and it prints nothing. The report is byte-identical to what it printed before
this landed. The line diverges the first time a declared repo is moved,
renamed or retired — which is the moment an operator reads it to find out what
still carries the wall.
