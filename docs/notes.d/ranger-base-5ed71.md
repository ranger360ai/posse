# ranger-base-5ed71 — the hook-wall report pin read the store its siblings write

A sweep pin's `App` carried no `HookSightingsDir` seam, so `ReportHookWall`'s
third G12 source read the box-wide hook-sightings store rather than a per-test
one. `TestQAHookWallReportCountsAManagedRepoUnderNeitherSkipHeadingTwice`
(`internal/posse/managedhookspath_qa_test.go`) is the only pin in that file
asserting `ReportHookWall` returns FALSE — the other two assert true, so a stray
row cannot flip them — and one live sighting record is enough to turn it red.

It is not a low-rate flake. `ranger-base-wenc2` measured 2 of 2 full `make test`
runs red on this box at two different shas, each with exactly one `--- FAIL` and
every other package `ok`, both inside `posse upgrade`'s own gate — so it refused
a delegated security install outright (ADR 0092) rather than occasionally.

## Why no focused run had ever caught it

`hookfresh.go`'s verdict is `s.Findings > 0 || s.Unwalled > 0 ||
len(s.Sighted) > 0`, and the fixture's own `SweepHookWall` assertion — 2
declared, 1 managed, 0 measured, 0 findings — passes: `ReportHookWall` runs a
SECOND sweep, and it is that one's `Sighted` term that is non-empty. Nothing in
the fixture's config puts it there. The term comes from a store the fixture
never names, which no `-run` filter populates, because the four test files that
write scratch repos into it are siblings that a filter does not run. Green 5 for
5 filtered, and green across the whole push-scan/hook-sighting family filtered
together.

So the discriminator is not a repeat count — it is the store. MEASURED
2026-12-27, this box, linux, a pre-built arm-1 binary with `XDG_CACHE_HOME`
redirected per cell so the real box-wide store was never written:

| store | verdict |
|---|---|
| empty | PASS |
| one record naming the posse checkout | RED at `:422` |
| one record naming the other live checkout | RED at `:422` |
| all three records the real store held | RED at `:422` |
| real store, `XDG_CACHE_HOME` unset, 5 consecutive runs | PASS |

That reds in about 0.05s, against the ~250s an arm-1 run costs to say the same
thing.

## The fix

`hermetic(t, NewAppAt(home))` at both call sites — `mhpSweepApp` and the pin's
own inline `App` — which is what `hwsFixture` already does for the rest of this
family. Not a bare `a.HookSightingsDir = …`, though the bead offered it: the two
sites were missing `WorktreeRootDefault` for the same reason and by the same
mechanism (`ranger-base-stb15` — the undeclared arm walks the session worktree
root, and the binary's default root is ONE directory shared by every test in
it), so the seam that fixes one store is the wrong shape for a site missing two.
`hermetic`'s own header says why it is a named function rather than four inline
lines: adopt an `App` with it, and the next default covers both sites.

Verified after the change with the same contaminated store over the whole
hook-wall / managed-hooks / clone-scan family at `-count=3`, green with the
store populated and with `XDG_CACHE_HOME` unset, plus a full `make test`.

## Not closed here

- ranger-base-h3n11

The second finding is a venue dependency one layer up, and the line documenting
it landed in `TestMain` under this bead. `posseCacheDir()`
(`internal/posse/suitelock.go`) reads `XDG_CACHE_HOME` ahead of `$HOME`;
`TestMain` pins `$HOME` to one temp home and `FenceCLIHomes` fences the CLI
config homes only, so on any seat or CI leg whose environment exports
`XDG_CACHE_HOME`, every cache that resolver serves is the real box-wide one —
the hook-sightings store, `bdWriteLockDir`, `SuiteLockDir` — for the whole
package and not just this pin. It is unset on this box today, which is the only
reason the shipped resolution lands under the temp HOME at all, and it is left
set two blocks earlier on purpose because `MISE_CACHE_DIR` is derived from it.

That is the `ranger-base-m33n5` tmpdir class in a different variable: the
verdict turns on the environment the box hands the binary, so it is green where
it is written and red where nobody is watching. Fencing it is a change to
`TestMain` across ~2000 tests with its own discriminator — a full three-arm run
WITH `XDG_CACHE_HOME` exported at a populated store — so it is that bead's, not
this one's.
