# G12 reads hook sightings: the third source (ranger-base-aabw9)

ADR 0092 D10 items 2-4, built 2026-12-27 on ranger-base-59sn2's writer, from
ranger-base-cwpn6's design.

The writer landed first and nobody looked at what it wrote. This is the
reading half: `sweepHookWall` gains a third source, `Sighted`, beside `Repos`
(the `beads_visibility:` sweep) and `Undeclared` (the walk over
`clone_roots:`). The two existing sources are lists somebody was told; this
one is the repos that told posse themselves, by a hook of theirs exec'ing the
binary from inside the repo it guards.

The hole it closes was MEASURED 2026-12-26 by hoover (ranger-base-pk2fu): a
checkout that no home declares, with no working tree under any walked root,
carried an old-render posse pre-push, and no instance's `posse status` named
it.

## What landed

- `internal/posse/hooksighting.go` — `readHookSightings(store)`, the store's
  own reader: the `*.sighting` entries in record-name order (`os.ReadDir`
  sorts, so the cap takes a stable set), capped at `hookSightingsMax` = 256,
  first line of each record only, every error dropped. The suffix filter is
  also what skips a write caught mid-rename, because the writer's temp file
  carries a leading dot and no trailing suffix.
- `internal/posse/hookfresh.go` — `HookWallSighted`, the `Sighted`,
  `SightedRead` and `SightedCapped` fields on `HookWallSweep`, and
  `sweepSighted`, which re-derives everything from a record: the repo root
  via `repoRootOfTree` (clonescan.go's own resolution, so a record written by
  a linked worktree names the clone whose hooks dir the verdict is about), the
  managed-hooks question (ADR 0052 D1), and an identity probe. It drops every
  path the declared list names and every path the walk found, and raises a row
  only for a slot that is ours and is not this render.
- `internal/posse/gates.go` — `l3Verdict.oursNotThisRender()`, D10.2's fence
  written down once: `l3Stale`, `l3MemberGone`, `l3OtherHome` and nothing
  else.
- `internal/posse/govern.go` — G12 adds `hook-wall:<slot>:<path>` rows from
  `Sighted`, in every instance, on the identity ask the ticker runs. The queue
  clause moved into a closure both arms ask, because it is a property of the
  repo and not of the source.
- `internal/posse/hookfresh.go` — `reportSighted` and `hookWallResidual`, and
  `internal/posse/upgradeverify.go` — `hookWallScopeSentence` narrowed to call
  the same residual (D10.4).
- `internal/posse/app.go`, `herdr_test.go` — `App.HookSightingsDir`, a
  reader-side seam set per test by `hermetic`. See "The seam" below.

`upgradeHookWallRepos` is unchanged and reads `Repos` alone, which is D10.3's
one clause about the install note; mutant M4 below is what holds it.

## Three decisions worth the words

**Read on both asks, and that is the bead.** `sweepUndeclared` is gated off
the identity sweep because a filesystem walk of an operator-named root on a
30s ticker is a price a reading may not charge. This source has no walk in it
— a bounded listing of one directory, then one identity probe per record,
which is what one declared repo already pays per tick — and the governance row
is the reader it exists for. A cost gate copied from the walk arm would leave
the whole fix out of the one surface that reads on a schedule, with every
other pin green. That is mutant M5.

**A sighting is a hint, so the fence is on what a row may say and not on who
may write a record.** `~/.cache/posse` is write-granted to every caged seat
(`homeCacheGrants`), so a record is a path a same-uid process can choose. What
a plant buys is a read-only identity probe of a directory, and a ROW only when
that directory already holds a posse-marked hook whose bytes are not ours —
which the same uid can make for itself anyway. Uninstalled, foreign and absent
raise nothing, and the uninstalled case is the sharp one: it is exactly what
the WALK arm reports, over repos it can see, and the difference between the
two arms is not the probe but what each source is allowed to conclude from it.

**The absent-directory stat is a COST guard, not the fence**, and the code now
says so. MEASURED by mutant M10: deleting it leaves every pin green, because
`managedHooksDir` and the probe both answer "not a repo" for a path that is
not there and the row is dropped two steps later. What it buys is the two git
subprocesses those steps would spend, per dead record, per tick — and dead
records are the store's steady state, not an edge: a scratch clone's record
outlives the clone and nothing prunes.

## The seam, and the hazard it was found through

`App.HookSightingsDir` is a reader-side seam with PlanUsageDir's exact
justification. The store defaults to `~/.cache/posse/hook-sightings`, ONE
directory per box by design — a sighting is a box-wide fact — and
internal/posse's TestMain gives the whole binary one temp `$HOME`. So without
the seam every sweep pin in the package would read whatever a sibling test
left: four test files drive `gates push-scan` or `gates vuln-private-scan`
with no cache isolation of their own, and `TestGovG12UndeclaredWallIsNotA-
Condition` is green or red depending on who ran before it.

A `t.Setenv` in `newTestBackend` would have done the same job and taken ~728
tests out of `t.Parallel` (herdr_test.go's TestMain comment prices that at 75%
of the package's wall), so the seam is the cheap answer and the precedent was
already there. The WRITER is not seamed and does not need to be: it runs
inside the process a hook execs and takes no `*App`, so the pins that mean to
measure a real write still isolate `XDG_CACHE_HOME` themselves — and
`hsdSightable` points the seam at the directory the real writer will write, so
these pins drive both halves of D10 over one scratch store and assert the two
spellings equal.

## The battery

MUTATION-CHECKED 2026-12-27, this box (linux 7.2.15-1-omarchy, go1.27.3), one
mutant at a time, every edited file restored to its sha256 after each arm. The
two filters are `-tags posse_arm2 -run 'TestQAHookSighting|TestCloneScan'` and
`-run 'TestQATheHookWall|TestQATheUpgradeVerb'`. Walls are 6-45s and track the
box, not the mutant.

| # | mutant | arm2 | arm1 | witnesses |
|---|---|---|---|---|
| M0 | control | 0 | 0 | — |
| M1 | the `sweepSighted` call dropped | 1 | 0 | 12 arms |
| M2 | `oursNotThisRender` admits `l3Foreign` | 1 | 0 | ForeignHook, RowsAreOursAndStaleOnly |
| M3 | `oursNotThisRender` is `v != l3Held` | 1 | 0 | ForeignHook, UninstalledSlot, RowsAreOursAndStaleOnly |
| M4 | `upgradeHookWallRepos` appends `Sighted` | 1 | 0 | NeverReachesTheInstallNotesRepoList |
| M5 | `sweepSighted` gated off the identity ask | 1 | 0 | IsReadOnTheIdentitySweepToo, ReachesG12AsASlotKeyedRow |
| M6 | the declared/walk subtraction dropped | 1 | 0 | DropsARepoTheDeclaredListNames, DropsARepoTheWalkAlreadyFound |
| M7 | the record's tree probed instead of the clone | 1 | 0 | ResolvesARecordedWorktreeToItsClone |
| M8 | the cap never binds | 1 | 0 | CapsTheReadAndSaysSo |
| M9 | the residual un-narrowed to D9's claim | 1 | 1 | 2 CloneScan arms, 3 upgrade-scope arms, NarrowsTheReportsResidual |
| M10 | the sighted absent-directory guard dropped | 0 | 0 | **none — see above, it is a cost guard** |
| M11 | the sighted managed-hooks skip dropped | 1 | 0 | SkipsAManagedHooksPath |
| M12 | the report's sighted block never prints | 1 | 0 | CapsTheReadAndSaysSo, RaisesARowForAnUndeclaredStaleWall |
| M13 | govern.go's sighted G12 loop deleted | 1 | 0 | ReachesG12AsASlotKeyedRow |
| M14 | the sighted G12 key drops its slot | 1 | 0 | ReachesG12AsASlotKeyedRow |

M13 and M14 are why the G12 arm runs through `ShopCheck` and not through the
sweep value: the first draft of that pin re-derived `hook-wall:<slot>:<path>`
from `SweepHookWallIdentity().Sighted` itself, which is green over a govern.go
with the whole sighted loop deleted — the one piece of wiring D10.3 adds.

Two readings worth keeping. **M11 was green twice before it was a mutant at
all**: the first two spellings edited the first `managedHooksDir` call in the
file, which is the DECLARED sweep's, so the battery was measuring an arm that
was not under test. Both the managed skip and the absent guard appear three
times in `hookfresh.go` now, and a first-occurrence replace is a mutant
pointed at the wrong source. M10's green is the same shape until you check it,
which is why the entry above names the reason rather than the result.

**M11 also needed its fixture rebuilt.** The obvious one — point a repo at an
unwritable hooks dir and age the hook in its own `.git/hooks` — is green with
or without the skip, because git then dispatches from the managed path, which
holds nothing of ours, and the probe says `l3Uninstalled`. The only shape in
which the skip is observable is a stale wall of OURS sitting at the managed
path: the repo whose employer copied one in, or whose path was locked after an
install. The arm plants that, MEASURES the row while the directory is still
writable, and only then takes the write bit off — so a green verdict cannot be
a fixture that planted nothing.

## What this does not close

- The report is still silent when config declares no `beads_visibility:` at
  all, sighted rows included — the `Declared == 0` early return, which the
  walk arm already inherits. G12 is not silent there, and D10.3 puts the
  reading in G12, so the loss is the promote epilogue and the watch preamble
  in an instance that configured neither list. Stated in `ReportHookWall`'s
  header rather than fenced.
- D10.4's residual itself: a checkout declared by no home, with no working
  tree under a walked root, whose copies predate the two verbs' calls or whose
  record's write was refused. The report prints it on every run, in one
  wording, from `hookWallResidual`.
- `Not closed here:` nothing.
