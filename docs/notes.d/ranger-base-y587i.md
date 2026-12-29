## The queue supplies `-count=1` itself now, and what that still cannot reach (ranger-base-y587i)

ranger-base-vqcsv put `-count=1` on the six Makefile lines that queue, because
a suite without it hands cmd/go a 2.95 GB testlog to store and re-read:
MEASURED 2026-12-28/29, 8,900 MB of `go test` driver heap against 58 MB, 1031s
against 281s, and two such suites left this 27.2 GiB box with 208 MB available.
Within a day of that landing a seat on a worktree cut before it ran `go test
./...` with no flag and reached 15.8 GB, leaving 3.8 GB — no kernel OOM kill,
no red, nothing to read.

This bead is the follow-up the incident asked for: **the box-wide queue adds
the flag itself**, so a suite line that is not in the Makefile is covered too.

### What landed

`suite_lock_argv` in `scripts/suite-lock.sh`. It takes the caller's argv and
sets `SUITE_LOCK_ARGV` to the argv the wrapper should actually run — the same
one, plus `-count=1`, when `suite_lock_wanted` says the queue would take a slot
for it and the caller spelled no `-count` at all. Both wrappers apply it to
their own argv before anything else reads it:

    suite_lock_argv "$@"
    set -- ${SUITE_LOCK_ARGV[@]+"${SUITE_LOCK_ARGV[@]}"}

One predicate, two consequences. Being a full suite now means a slot AND this
flag, and they answer to the same reading of the argv so they cannot drift
apart — which is the same argument `suitecount_qa_test.go`'s `scQueued` already
makes for holding arm 1's population to `suite_lock_wanted` rather than to a
list of targets.

It announces itself on one line, with the measurement, because a seat whose
suite takes 281s where it took 1031s has to be able to see that a flag it did
not type is on the line. On `make test` that line never appears: those recipes
already spell the flag.

### Measurements this rests on

Three readings decide the rule's shape, all 2026-12-28 on this box (linux
7.2.15, 16 cores, 27.2 GiB, go1.27.3-X:nodwarf5), each row a **fresh GOCACHE**
— which matters, because a package whose result is already cached is not exec'd
at all, so `go test -x` prints no exec line for it and a warm reading says "no
testlogfile" for every row including the bare one:

    go test ./cmd/testparallel                         -test.testlogfile passed
    go test ./cmd/testparallel -count=1                not passed
    go test ./cmd/testparallel -count 1                not passed
    go test ./cmd/testparallel -count=2                not passed
    go test -timeout 5m ./cmd/testparallel -count=1    not passed
    go test ./cmd/testparallel -args ignored           not passed

1. **The testlog turns on the PRESENCE of `-count`, not on its value** (rows
   2-4). So an argv that spells `-count=3` is a flake hunt and not a forgotten
   flag, and it is left exactly as typed. The Makefile's own rule is stricter —
   arm 1 wants the `1` — and that one is about wall time, not memory.
2. **A flag after the package list is still a `go test` flag** (row 5), which
   is what makes "append" a legal placement at all. `go help test` documents
   flags on both sides of the packages; this is the reading of it.
3. **Everything after `-args` belongs to the test binary**, which does not know
   `-count`: `go test ./cmd/testparallel -count=1 -args -count=7` answers `flag
   provided but not defined: -count` and exits 2. So the insertion goes before
   the first `-args`. Such a run writes no testlog anyway (row 6, an `-args`
   run is not cacheable), so that branch exists to avoid BREAKING a line rather
   than to fix one.

And one more, for `scripts/gotest.sh`, which queues on the same slots and so
applies the same rule: `go test -c -x` passes no `-test.testlogfile` at all,
and a compiled test binary's own `-test.count` defaults to 1. **Nothing on that
wrapper's path was ever in vqcsv's memory class** — it builds with `-c` and
execs the binary itself — so the call site there changes no run that exists
today. What it buys is that the day `run()` invokes the driver over a package
tree, the flag is already on the line; what it costs is one `-test.count=1`
that was the default anyway.

### Pinned

- `scripts/suite-lock.sh --self-test` gained five `argv:` arms — the flag is
  added, it is said out loud, a spelled `-count` is left alone in every
  spelling, a run the queue would not take a slot for is not touched and
  nothing is said about it, and the flag goes before the first `-args`.
  Required by name in `suitelock_qa_test.go`'s `suiteLockArms`.
- `scripts/test-times.sh --self-test`: arm H, which for months held that this
  wrapper adds nothing at all, now holds that it adds this one flag and
  nothing else — three rows, because the first on its own is satisfied by a
  wrapper that bolts `-count=1` onto everything. Required by
  `suitecount_qa_test.go`'s new arm 3.
- `scripts/gotest.sh --self-test`: arm 1c runs a tree-shaped argv and holds
  both that the dispatch still calls the library and that the flag SURVIVES
  `run()`'s rewriter — a bare `-count` reaching the compiled binary is exit 2,
  which no reading of either script predicts. Required by
  `gotestreuse_qa_test.go`.

Every one of those is an EXECUTION arm on a call site, for the reason
`suitelock_qa_test.go`'s arm 4 gives: the library can be perfect while the
wrapper that was supposed to call it is not, and that is the failure a
source-reading pin sleeps through. Eight mutants were run against them — adds
nothing; ignores `suite_lock_wanted`; duplicates a spelled `-count`; appends
past `-args`; says nothing; prepends instead of appends; the wrapper does not
apply it; the wrapper applies it unconditionally — and all eight were caught,
each by the arm it was aimed at.

### What this does not reach, which is most of the bead's title

The bead was filed on two cases and the queue reaches neither of them.

**A bare `go test ./...` reaches no wrapper**, so it reaches no rule here. The
only thing that reaches that reader is prose, and AGENTS.md's suite bullet
names the flag now, beside the slot it already said a bare run does not take.

**A worktree cut before vqcsv landed runs its own copy of the Makefile and of
these scripts.** Nothing in this tree can reach a tree that old — not the
recipe, not the wrappers, not this page. What reached the seat that filed this
bead was somebody telling it, and that remains the answer for an in-flight seat
based before the fix: rebase, or type the flag.

So the honest summary of this landing is defence in depth for the suite lines
this repository can see, and not a fix for the two shapes that were actually
measured burning the box. Those were vqcsv's to fix for every tree from its
landing forward, and they are.
