# internal/treepins joins the parallel gate (ranger-base-a3ntx)

`make verify-parallel` is the gate ranger-base-pj87l built for one decay: a
test lands, could take `t.Parallel`, does not, and nothing says so until the
package outruns its ceiling. For four months its recipe named
`./internal/posse` and nothing else, so the gate had never read the other
package in this tree that is a single long test binary — and that package was
repeating the decay. ranger-base-ir5rx measured it on the way past: **396 of
internal/treepins' 524 eligible tests carried no `t.Parallel`**, against 394 of
490 four days earlier.

This bead marked 386 of them, held 10 serial with reasons, cleared the 7 that
carried `t.Parallel` the tool would not have given, and put the package on the
gate's line.

MEASURED 2026-12-26, this box (D1 host, Linux 7.2.15-1-omarchy, go1.27.3, 16
cores), worktree `posse/gwart-posse-ranger-base-a3ntx` at f7a27fb8.

## The wall

Two unfiltered, warm-cache, queued runs of `make treepins` — slot 2 both
times, with a sibling seat's suite holding slot 1 for most of both (jian-yang
on ranger-base-8jxnl), at a one-minute load average of 5.1-11.6:

```
                       before (ir5rx)   after, run 1   after, run 2
wall                        282.80s        247.71s        239.59s
                                          -35.1s         -43.2s
                                          -12.4%         -15.3%
```

ir5rx's reading was `make treepins` plus `-v`, in the same slot and the same
load band, which is as close as two readings of this command get on this box.

Both runs green, no test red in either, and `test-times` reports **0 packages
over the 300s line** — which is the line ir5rx's title was about. Two runs and
not one because the risk a parallel sweep carries is a red that only sometimes
appears; the second reading is the whole of what says this one does not.

ir5rx predicted "roughly 50-60s of summed elapsed, which on a
128-already-parallel package is the same order at the wall", and that is where
this landed, at the low end of it: the sweep cannot overlap the ten tests held
serial below, and 177.3s of this package's wall is the six suite-lock
self-test drivers, which are ranger-base-8jxnl's and are six of those ten. The
sweep's whole subject is the 159.3s the other 537 tests cost. Its real value is
not these forty seconds but the gate behind them, which is why a package that
grows 1-8 pins a landing does not have to be re-measured by hand next time.

## The door got most of the win, and that was not the point of the bead

The bigger number is the one nobody was looking for. `make treepins-check` —
ADR 0098's complement door, the package minus its priced table, a prerequisite
of `make tree-check` and so of `make test` — runs that package too, and it
pays what the package costs.

Three warm `make tree-check` runs, both suite slots free throughout, at a
one-minute load average of 7.32, 9.24 and 8.94 over a five-minute 8.00, 8.53
and 8.65:

```
                        before          after (52s, 52s, 49s)
make tree-check         83-92s          49-52s      -40%
  make treepins-check   67.7-85.3s      32.7-35.3s  -54%
```

The "before" is the 2026-11-14 entry (ranger-base-3cpcg) at a one-minute
7.01-12.53 with neither slot held — which is this load band and this slot
state, so the pairing is like-for-like on both variables that chain says
track, and such a pairing is rare in it. The class did not move either: no pin
was added, removed or re-doored here, and a sweep over `t.Parallel` is
invisible to every count on that page. Thirty-five of the command's
thirty-six lost seconds are the door.

So the cheap gate every seat types before committing got 40% cheaper, which is
worth more than the 40s off a package most seats never run whole. Both readings
are in AGENTS.md's chain and in treewidedoor_qa_test.go's head comment, which
is where that chain lives.

## The 7 that carried t.Parallel the filters would not give

`check` reds on these before it will look at the unmarked set, so they came
first. Both families are read, not assumed, and both are cleared in
`parallelOK` in the form that file's own message prescribes — a clearance
covers exactly the written vars its reason names (`clearanceCovers`,
ranger-base-acvq3).

**`acReCache` (3 tests, ambientcensus_qa_test.go).** A regexp memo the file's
arms share. This is a FIFTH kind of clearance and the same strength as the
`bwrapNestOnce` one a synchronisation primitive over: the write really does
happen during a parallel test, and what makes it safe is `sync.Mutex` and not
timing. Every read and every write of the map is inside `acRe`, between
`acReMu.Lock()` and its deferred unlock, and `acRe` is the only function in the
package that names the map — so no caller can observe a torn map and none can
race the compile. The values are `*regexp.Regexp`, safe for concurrent use by
construction and mutated by nothing after `MustCompile`. The declaration
carries the same argument and says what an unlocked map would cost: `fatal
error: concurrent map read and map write`, which is not a FAIL anyone can read.

**`twdDoors` (4 tests, treewidedoor_qa_test.go).** The tree-wide door
register: a package-level slice literal assigned once at initialisation. There
is no `twdDoors =`, no `append(twdDoors`, and no write through an element
anywhere in the tree — the only thing the filter sees is `found =
&twdDoors[i]` in the complement-door arm, an address taken so the rows after it
can read `found.variable` and `found.target`. Nothing writes through `found`.
That is the "reads OpsPatterns" argument with a slice in place of a map, and
the `&` is the whole of why three filters cannot see it.

## The 10 held serial

`cmd/testparallel`'s `serial` map, so `eligible` stays the whole answer and a
later pass cannot re-add `t.Parallel` by running the tool.

**The six drivers of `scripts/suite-lock.sh --self-test`** — two over the clean
script, four over a mutated copy. Each starts a rig of real concurrent
processes that take flocks and then asserts the queue's order and the markers
each arm leaves. The filesystem is already partitioned per run
(`_suite_lock_selftest` makes its own `mktemp -d` and exports
`POSSE_SUITE_LOCK_DIR` into it), so what a parallel phase would change is not a
shared path and not the wall clock but the rig itself: the arms share one
`local fork_s` backstop, so a run whose forks queue behind fifteen siblings'
forks can blow a backstop and print a failure about the queue.
ranger-base-8jxnl measured arm 22 paying all 60 of those seconds on a quiet
box. This is the ranger-base-9l77f rule — "anything asserting who holds a lock
is serial" — one process out. The arms decide on evidence rather than on a
clock by design, and suitelockdeadline_qa_test.go and
suitelockqueuedevidence_qa_test.go are the pins that keep them that way; the
backstop is what is left when that evidence never arrives.

**Arms 4-6 of suitelock_qa_test.go** (`…QueuesBehindAHeldSlot`, three tests).
Each holds slot 1 of a scratch lock dir with a real `syscall.Flock` from this
process, starts the wrapper, and fails unless its stderr says it is waiting
within 20s (`awaitWaitingLine`'s `time.After`). An acquisition assertion with a
wall-clock deadline on top.

**`TestTheGroupReaperEndsWhatThePatternKillCouldNot`.** Forks two real process
GROUPS — a backgrounded subshell around `env PKPROBE=1 sleep 30` — and grades
them by liveness. Pid-scoped throughout (`pgrep -P`, `pgrep -g`, `kill -0
"$KID"`), so it cannot reach another test's processes and nothing can reach
its own; what holds it serial is the 0.4s settle its CONTROL arm rests on.
That arm reads `KID=$(pgrep -P "$LOOP_PID" | head -1)` after 0.4s and
`t.Fatalf`s if the grandchild is not alive — under a parallel phase a subshell
that has not forked yet leaves `KID` empty, and the test then says the FIXTURE
is the wrong shape, which is the most expensive sentence a false red can print.

If ranger-base-8jxnl lands its early exit on the acquire's own completion
marker, the first six are worth re-reading: what holds them here is the rig, so
a rig that no longer waits is a different question.

## The question the tool could not ask

ir5rx's handoff carried a caveat worth more than the seconds: **in this package
the tool's third filter is vacuous.** Filter 3's roots are the `$HOME` readers
outside internal/posse's test files, and internal/treepins is all test files —
`$HOME readers outside a test file: 0`. So "eligible" here rests on filters 1
and 2 alone, and the shared-filesystem question has to be asked by hand. It
was, over all 396, and the answers are these.

**The working directory is fixed before any parallel test can run.** TestMain
(configdirfence_test.go) chdirs to the repo root once, before `m.Run`, so every
tree-relative read, stat, walk and inherited child cwd in the package resolves
through one root. No test chdirs after it — a `t.Chdir` or `os.Chdir` is an env
root and filter 1 takes those out, so the package cannot grow one that is also
eligible.

**No test writes into the repository tree.** A census of all 245
`os.WriteFile`/`MkdirAll`/`Create`/`Remove`/`Rename`/`Symlink`/`OpenFile`/`Chmod`
call sites in the package: every one resolves to a `t.TempDir()`, to a
`t.TempDir()`-derived fixture root (`bpRoot`, `gpRoot`, `bdsRoot`,
`bpFixture`, the `scratch`/`planted`/`shimDir` locals), or to TestMain's own
`os.MkdirTemp`. The two that read as repo-relative literals are text inside Go
source fixtures the pins PARSE rather than run — `os.WriteFile("x", out,
0o644)` in wallmemberaccount_qa_test.go:2113 and `os.MkdirTemp("/tmp", "x")` in
gittempdirroot_qa_test.go:373 — which is also what temproot_qa_test.go:160
already says about the second of them.

**No fixed path under the box's temp root.** Every `os.MkdirTemp` in the
package takes a prefix and lets the kernel pick, so two copies of one test, or
two tests in one file, never name the same directory.

**One env writer, and it is serial.** `TestTestMainFencesEveryCLIHomeOverride`
(credentialfence_test.go) is the only test in the package that mutates the
process environment. It is env-tainted by filter 1, so it runs in the
sequential phase — and Go releases a package's parallel tests only once every
sequential test has finished, which is the same argument the `calls
sandboxApplyRefusal` clearances make in internal/posse. Every other `t.Setenv`
and `os.Setenv` the package contains is text inside a fixture source string.

**Thirty-seven of the 396 were read individually**, being everything a scan for
the wall clock (`time.Since`, `time.Sleep`, `WithTimeout`, `time.After`), a
real flock, the process table, a `$HOME`/cache read, a chdir or a fixed temp
path turned up anywhere in the test's own body or a same-file helper it names.
Ten of them became the serial entries above. The other 27 were static reads of
tracked files whose risky-looking token was prose, a script being read rather
than run, or a stub: release_qa_test.go's four `TestTestLinux*` pins stub
`docker` and read `filepath.Abs(".")` against TestMain's root;
configdirfence_test.go's own pin builds `posse` into a `t.TempDir` and fences
the child; the suite-lock DEADLINE and QUEUED-EVIDENCE pins mostly `os.ReadFile`
the script and scan it. The remaining 359 reach none of those tokens at all.

Two sibling drivers of other scripts' `--self-test` — `posse-wall-check` and
`scratch-rex.sh` — already carried `t.Parallel` before this bead and are green,
which is the datum that keeps "drives a self-test" from being the serial
reason. The reason is the rig, not the verb.

## What the gate reads now

```
verify-parallel:
	@$(GOBIN) run ./cmd/testparallel ./internal/posse check
	@$(GOBIN) run ./cmd/testparallel ./internal/treepins check
```

0.9s for both, no suite and no `go test`, and it is a prerequisite of `make
test`, `make test-arm1` and `make tree-check`'s neighbours exactly as before.
Clean reads 3652 eligible in internal/posse and 515 in internal/treepins.

Two lines and not a `./...`: a package the tool has not been READ against gets
its verdict from filters 1 and 2 alone, which is the caveat this whole section
above exists to discharge, and a third package added to this list without that
reading would be a gate asserting something nobody checked.

One cosmetic consequence. `serial` and `parallelOK` are keyed on the test name
and the tool runs one package at a time, so each package's rows are inert while
the other is the subject — and `extra`'s own staleness census then reports
every row of the other package as `stale`. It is a listing and not a gate, that
word means "no longer flagged HERE", and the two packages' test names do not
collide. Worth knowing before reading an `extra` run and concluding a hundred
clearances went dead.
