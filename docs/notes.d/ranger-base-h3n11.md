# ranger-base-h3n11 — the cache root is fenced now, not only the home

`internal/posse`'s `TestMain` replaced `$HOME` with a temp home and called
`FenceCLIHomes`, which fences the CLI *config* homes. `posseCacheDir`
(`internal/posse/suitelock.go`) answers `$XDG_CACHE_HOME` **ahead of** `$HOME`,
and nothing fenced that — so on a seat or a CI leg whose environment exports it,
five stores were the real box-wide ones for the whole binary: the suite slots,
the box's upgrade lock, the bd-write locks, the hook-sightings records G12's
third source reads, and the plan-usage snapshot.

`ranger-base-5ed71` is what that costs: a sweep pin whose `App` carried no
`HookSightingsDir` seam read a live sighting record and went red inside
`posse upgrade`'s own gate, which refused a delegated security install
outright. That bead fixed its two call sites with the per-test seam and left
the fence to this one.

Unset on this box and on every CI leg today, which is the only reason the
shipped resolution landed under the temp HOME at all. That is the
`ranger-base-m33n5` tmpdir class in a different variable — the verdict turns on
the environment the box hands the binary, so it is green where it is written and
red where nobody is watching.

## The fence

`FenceCacheHome` (`internal/posse/cachefence.go`), `FenceCLIHomes`' shape and
its two halves:

1. **The list**, `CacheOverrideVars()`, taken from the consts the resolvers
   themselves read — `CacheHomeVar` and `SuiteLockDirVar`, both now spelled once
   in `suitelock.go` and used at all five read sites. Unset, never `""`:
   `suite_lock_dir()` in `scripts/suite-lock.sh` reads `${VAR:-…}`, which takes
   `""` as an answer.
2. **The ask**, `CacheFenceEscapes(root)`, which asks the real resolvers —
   `posseCacheDir`, `SuiteLockDir`, `UpgradeLockPath`, `bdWriteLockDir`,
   `hookSightingsDir`, `(*App).PlanUsagePaths` — and reports resolver NAMES
   only, never the answers. A non-nil error stops the binary.

`internal/posse`'s `TestMain` passes **no rows**: it has already replaced
`$HOME`, so unsetting is the whole of its fence. It is called **after** the mise
block, and that order is load-bearing — `MISE_CACHE_DIR` is derived from
`$XDG_CACHE_HOME` up there so mise finds the operator's real installs
(`ranger-base-32bdv`). `cmd/posse`'s `TestMain` keeps the operator's `$HOME` on
purpose, so its fence NAMES a directory and passes it as a row; its hand-rolled
`os.Setenv("XDG_CACHE_HOME", …)` is that row now, so the ask covers it.

## The census, which is the other end of the same rule

A fence can only fence the stores it ASKS about, and the ask is a LIST — the one
shape `ranger-base-vxir7` already retired here, when a hand-kept list of CLI home
variables went a name short twice and nothing redded, because a fence gap only
shows on a seat whose launcher exports the variable and CI exports none.

`TestNoUndeclaredReadOfACacheRootVariable`
(`internal/posse/cacheseamfence_qa_test.go`) holds the list total from the other
side: every read of either variable in this package's non-test sources sits in a
function the ask names, or in `csfExcluded` with its reason priced at the row.
There is one exclusion — `goBuildCache` (`landedcheck.go`), which resolves **go's**
build cache and must not be moved into a temp home at all. Its door is
`make pkgcensus-check`, under `$(QA_PKGCENSUS_PINS)`, for its sibling
`TestNoSecondReadOfARuntimeHomeVariable`'s reason: the reading ENUMERATES, so a
`.go` file added to the package reds it.

## Measured

MEASURED 2026-12-27, this box, linux, a pre-built arm-1 test binary, with
`XDG_CACHE_HOME` pointed at a scratch store holding two planted hook-sighting
records and a suite-slot file. The real `~/.cache/posse` was never written, and
under the filtered probe the planted store's file set was identical before and
after every run. The full three-arm run below did change it, and
"What the full run wrote into the planted store" says what and who.

Five mutations, each planted into the tracked source, rebuilt, and run with the
variable exported and with it unset:

| mutation | caught by | exported | unset |
|---|---|---|---|
| the `FenceCacheHome` call deleted from `TestMain` | arm 1 | RED | pass |
| the ASK deleted from `FenceCacheHome` | the refusal pin | RED | RED |
| the unset turned into a no-op (`Setenv` to its own value) | arm 2, then arm 1 | RED | RED |
| `hookSightingsDir` dropped from the ask | arm 1's name list | RED | RED |
| a new undeclared reader planted in a non-test file | the census | RED | RED |

The "unset" column is the honest reading and not a gap: with the variable
absent nothing escapes, so a fence whose UNSET half is intact has nothing to
refuse — which is exactly why arm 2 and the refusal pin put the escape into
force themselves rather than waiting for a box to do it.

**Two mutations found real holes in the first draft of these pins**, both the
same kind — a sequential test leaving the cache root unset, so arm 1, which is
parallel and therefore runs after every sequential test in the binary, read a
fence nobody had put up. Arm A of the probe PASSED with the fence deleted from
`TestMain`. One route was a cleanup that re-fenced by calling `FenceCacheHome`;
the other was arm 2's `POSSE_SUITE_LOCK_DIR` subtest, whose `t.Setenv` restores
the one name it was handed while `FenceCacheHome` had unset both.
`csfKeepCacheVars` is what replaced them: an exact restore of every name on the
list, which `t.Setenv` cannot give because the fence under test moves the whole
list. The third hole was the ASK having no pin at all, which the `no-ask`
mutation found — `TestQATheCacheFenceRefusesAStoreOutsideTheFence` is that pin,
and it arranges its escape with a ROW, because a row is applied after the unset
and is the one input that can still point a store outside the fence at the
moment the ask runs.

Also run: `go test ./cmd/posse` (129.7s, ok) for the fence this bead rerouted
there, `make tree-check` (green, 76s) for the census's door, and the two full
three-arm runs this bead's own scope asked for — `make test` with
`XDG_CACHE_HOME` exported at the populated store, and with it unset. The
exported arm pins `GOCACHE` to the real one (else `go` resolves
`$XDG_CACHE_HOME/go-build` and the whole run compiles cold) and
`POSSE_SUITE_LOCK_DIR` to the real slot dir (else `scripts/suite-lock.sh` gives
that run private slots and it queues against nobody), neither of which is the
subject — both are unset inside the test binary by the fence under test, which
the pins check.

Both arms exited 0. MEASURED 2026-12-27, this box, back to back on a box with
other seats working: the exported arm 17:22:14 to 17:48:03 (1,549s) and the
unset arm 17:48:03 to 18:23:22 (2,119s), per-package
`internal/posse` arm1/arm2/arm3 284.9/128.5/112.4s exported against
260.6/116.5/113.5s unset, `cmd/posse` 180.0s against 144.2s,
`internal/treepins` 156.0s against 127.8s. The exported arm is the one with the
LOWER wall and the HIGHER package times, which is what says the spread is the
box and not the variable: the difference lands in the prerequisites and in
waiting for a suite slot, three times per run, and nothing here is a reading of
what the fence costs.

Three comment-only edits landed after the exported arm had started — a bead id
in `cachefence.go`, the `clihomefence.go` header paragraph, and the census's
refactor to a single parse pass — so the two arms are not over one frozen tree.
What re-ran green on the final tree: `make tree-check`, the census pins, and
`make tmpdir-check RUN=<the seven new pins>` (0.087s, the off-`/tmp` venue).

## What the full run wrote into the planted store

Arm A's diff of the planted store is not empty, and none of it is the fenced
binary:

- `mise/**` — version and lockfile caches written by `mise` children of
  processes the run leaves unfenced on purpose. mise reads
  `$XDG_CACHE_HOME` itself; honouring an exported one is the behaviour, and
  `internal/posse`'s own mise block is why the fence is called after it.
- `posse/suite-slot.0.lock` — planted before the run, not written by it.
- `posse/bd-write/<16 hex>.lock` — a bd write lock whose name is the sha256 of
  the **real store of record**, taken under the exported cache root instead of
  `~/.cache/posse`. Bisected to one test:
  `TestShippedPIDsLetBeadsOwnHooksRun` (`internal/treepins`, reached by
  `make pid-check` and by `make tree-check` through it), which runs beads' own
  git hooks, whose bd shim execs `posse gates bd-write`; that resolves the
  store from the inherited `$BEADS_DIR` and takes D1's per-store flock in the
  cache root it resolves. Reproduced on demand in 1 door: `XDG_CACHE_HOME=<a
  fresh dir> make pid-check` plants the same lock name, and the sibling pin
  plants nothing. No bead is written and the lock file holds nothing
  (ADR 0073, Consequences) — what moves is the LOCK, so two writers of one
  store under different cache roots take different files and D1 stops
  serializing them.

`internal/treepins` was the package with no cache fence, so this is
`ranger-base-a42aa`'s symptom with a name on it rather than a finding of its
own; it is recorded there too. That bead landed while this one was in the
discriminator run (`5485fab8`), and its fence moves that binary's cache root to
a temp dir of its own — so the reproducer above is a PRE-FIX reading, by
construction and not by re-measurement: read against `5485fab8` the row is in
force before any test runs, and the lock lands in the fenced root.

Nothing new appeared under `hook-sightings`, `plan-usage` or the upgrade lock,
which are the stores only the fenced binary resolves — that absence is the
reading the bead asked for.

## Not closed here

`internal/treepins` was the third binary that calls `FenceCLIHomes` and the only
one with no cache fence at all. That was filed as `ranger-base-a42aa` and it is
closed: `5485fab8` landed the fence there, with the `GOCACHE` pin the cost
needed, while this bead was in its discriminator run.

What is left is one fence in three spellings. `cmd/posse`'s hand-rolled block is
a row of `FenceCacheHome` as of this bead; `internal/treepins`' is not, because
it did not exist when this work was written, and its ask is one resolver deep
(`UpgradeLockPath`) where the shared ask is six. `ranger-base-a42aa`'s own close
says the same from the other side — it diverged from its step 2 precisely
because `FenceCacheHome` and `CacheHomeVar` were uncommitted everywhere at the
time. Routing it is the follow-up, filed as `ranger-base-bgmsy`, and it belongs
after this lands rather than inside it: the API it needs is this bead's
deliverable, and the reading it changes is a 590s package's wall.
