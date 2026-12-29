## 50 million stats were four loops re-resolving their own lists (ranger-base-sspjk)

Filed from ranger-base-vqcsv, which bounded the suite's memory by stopping
cmd/go RECORDING these. This is the stats themselves: real work the tests do,
paid in wall whether or not anything writes them down.

### The census, and why it needed a fifo

ranger-base-vqcsv found a 2,949,120,006-byte testlog for `internal/posse.test`
against 8,945,664 for `cmd/posse.test`, 98.5% of it `stat` lines, and
abandoned the path histogram mid-run: a sort over a 2.95 GB file is a 2.2 GB
sort, on the box whose memory pressure was the parent bead.

So this one never wrote the file. `go test -c` builds the arm's binary, and
the binary takes `-test.testlogfile` directly — cmd/go is not in the loop at
all, which also means `-count=1` cannot suppress it. Point that flag at a
**named pipe** with a bounded `gawk` counter on the other end and the whole
2.95 GB streams through 54k map keys. The testing package's testlog writer is
a 4 KB `bufio.Writer` with no dedup (`testing/internal/testdeps`), so a reader
sees it as it is written, and `os.Create` on a fifo opens `O_RDWR`, which
blocks on neither side. The driver holds its own write end on fd 9 so the
counter cannot see EOF early, and so a binary that never opens the pipe leaves
nothing blocked.

MEASURED 2026-12-28, crew box (linux 7.2.15, 16 cores, 27.2 GiB,
go1.27.3-X:nodwarf5), `internal/posse` arm 1 run whole:

| | before | after |
|---|---|---|
| logged os calls | 70,579,600 | 19,754,056 |
| `stat` | 69,682,242 | 18,875,326 |
| `getenv` | 547,977 | 537,571 |
| `open` | 349,368 | 341,146 |
| wall, testlog streaming | 506s | 322s |

And the wall with no instrumentation at all, the two binaries run back to back
inside one suite slot: **310s before, 198s after** — −112s, −36.1%, green both
times. The second run started at a one-minute load average of 12.82 against
the first's 5.67 and was still the faster, which is the direction that matters
on a box where every reading moves with the siblings.

Green in every run above. The `getenv` and `open` columns barely move, which is the
first thing the census said: this was not a resolver reading its environment
too often — the head of the file looked like `newApp` re-statting
`~/.config/posse` and `~/.config/rhq`, and that function makes two stats a
call, so at 1.5% `getenv` it could never have been the bulk.

### Where they came from

A CPU profile of the same arm (`-test.cpuprofile`, no testlog) put **45.8% of
197.94s of samples inside `filepath.EvalSymlinks`** — 90.70s — and
`go tool pprof -peek` walked it to four loops:

| loop | share of arm 1 | what it re-resolved |
|---|---|---|
| `bwrapCarvePins` | 17.7% | the mount list and the grant set, per component of every mount source and destination |
| `renameSeal` | 8.0% | the writable set, per ancestor of every denied path, both sides |
| `bwrapPinned` | 3.8% | the grant set and the mount list, per component of every bind source |
| `bwrapGrantMounts` | 1.3% | the grant set, per component of every grant |

Every one of them resolves a list that cannot change while it runs. The worst
single test, `TestQAWallDenyFileLeafRefusesAPlantedLinkAtEveryPlantableProducer`,
logged 6,838,184 calls in 497.9 MB and spent 5.48s of its 9.52s in `sys` —
`stat /tmp` alone 1,489,819 times in one test.

The arithmetic is a quadruple nest. `bwrapIsMountDst(c, dsts)` was
`d == c || absResolve(d) == absResolve(c)`, so a 30-entry mount list asked
`c`'s own resolution thirty times; `writeGranted` reached `underDir`, which
resolved BOTH sides per entry, so a 20-entry writable set asked `p`'s
resolution twenty times for one question. Multiply by the components of every
path and by every bind source in the render.

### The fix

`pathMemo` (seatbelt.go, beside `absResolve`): absResolve once per distinct
path **for one unit of work**, where the unit is one call to the loop that
made it. Scoped to the call and not to the process on purpose — a
package-level cache would claim no path this process resolves ever moves, and
this package's own tests plant a symlink at a name, render, remove it and
render again, which is the defect those tests exist to catch. A memo made at
the top of one loop claims only that the filesystem does not move DURING that
loop, which each of these loops already assumed: it resolved the same string
repeatedly and compared the answers as if they were one answer.

A nil `*pathMemo` resolves every time, which is the behaviour before this
existed, so the twenty-odd callers outside a loop keep a wrapper and declare
no scope. `writeGranted` gets half the saving with no memo at all: `p`'s own
resolution is hoisted out of the entry loop, which is the same answer from one
filesystem read instead of one per entry.

### The pins

`internal/posse/sealresolve_qa_test.go`, arm 1, 0.03s for the counter arms and
2.7s for the backstop.

`pathMemo` counts **two** halves, `asks` and `resolves`, because one is not
discriminating: an upper bound on `resolves` alone passes for a loop that
stopped asking the memo at all — nil, or put back to `absResolve` — since such
a loop reports zero, which reads as the cheapest answer there is. The property
is the ratio. On their own fixtures: `renameSeal` asks 804 times and resolves
14, of 28 distinct paths the fixture can name; `bwrapCarvePins` asks 3,000
times and resolves 17, which is every path that render names and not one more.
Each arm pins the ANSWER beside the count, because a memo that resolved once
and answered wrongly satisfies both bounds.

Beside them, one arm whose subject is the PACKAGE and not any named loop: it
re-execs the test binary — `os.Executable()` in a test IS the arm's binary, so
there is no `go test -c` and no 39 MB link — over the one worst test with
`-test.testlogfile`, and counts the lines against a measured ceiling of
2,000,000 (916,002 today, 6,838,184 before).

**One test and not the whole arm, which is a narrowing of what the bead
asked for and is said out loud here.** A testlog over the whole arm is a
322-506s measurement — the run this bead's census took — so a pin of it is a
second full suite inside the first. The one test chosen is the one that
dominated the file: 6,838,184 of 70,579,600 calls, 9.7% of the arm from one
test, and the same four loops are what it spends them on. A regression in a
fifth loop that this test never reaches is a regression this pin cannot see,
and the counter arms cannot see it either; what would see it is the census in
this fragment, re-run by hand.

That is the arm that would catch a
quadratic resolver written tomorrow in a function nobody has seamed; the four
above were found by reading a profile, which is not a thing a suite does. Its
floor is as load-bearing as its ceiling: a child that selected no test writes a
one-line log and would otherwise read as the best result the pin can print.

**The file carries arm 1's build tag, and the first draft did not.** An
untagged `_test.go` in this package is built into all THREE arms
(internal/treepins/armtags_qa_test.go), and the subject carries
`//go:build !posse_arm2 && !posse_arm3` — so in arms 2 and 3 the re-exec
selected no test at all. The floor fired, in both, exactly as written:
`logged 1 os calls`, `testing: warning: no tests to run`, a red `make test` at
70.19s with nothing else in the run red. The pin found its own venue bug on
its first full suite, which is the argument for writing the floor at all.

**The re-exec sheds `RHQ_FAKE_HERDR`, `RHQ_FAKE_GATED_BD_STORE` and
`RHQ_FAKE_POSSE` from the child's environment**, and the first draft did not.
This binary is also a fake `bd`: `TestMain` sets that marker process-wide, and
every arm there is keyed on a variable a child inherits, so the unfiltered
re-exec answered `fake bd: unhandled -test.run …` and exited 1 without running
a test. Shed for the child rather than with `t.Setenv`, which is process-wide
and would cost the arm its `t.Parallel`. Same trap landedchecklive_test.go
documents.

Five mutants, all killed, and the testlog arm red on two of them at 5,318,137
and 5,598,897 lines — the pre-fix order of magnitude, which is what says the
ceiling discriminates:

- `renameSealWith` hands `writeGrantedMemo` no memo → 0 asks.
- the memo keeps no map → 22 asks, 22 resolves on the unit arm.
- the memo answers a path it never resolved → the answer arm.
- `bwrapCarvePinsWith` hands the helpers no memo → 0 asks.
- `bwrapPinnedWith` stops memoising → 0 asks. **This one survived every other
  arm in the file** until `TestQAWallPinnedAndGrantMountsResolveEachPathOnce`
  was written for it, which is why the two small loops are pinned at all.

### Not closed here

- ranger-base-aji0d — `PathOutsideGates` resolves every element of the
  environment PATH on every call, and it is called once per child process
  spawned and once per shim resolution. 11.9% of arm 1 and the largest single
  key left in the post-fix histogram. A different shape, deliberately left: a
  per-call memo cannot reach it, because the loop already resolves each
  element once per call, so cutting it needs a value that survives ACROSS
  calls and therefore an answer to invalidation this memo does not have.
