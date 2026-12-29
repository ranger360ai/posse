## The suite's 8.5 GB was one process, and it was cmd/go (ranger-base-vqcsv)

Filed from the box, not from a test: two full suites at once left this 27.2 GiB
machine with 208 MB available and the runtime reaped a background process for
memory pressure three times on 2026-12-28. The ask was to bound suite
concurrency by memory — a slot count sized from `MemTotal`, or a `MemoryMax`
per run, or `go test -p` to make each suite peak lower.

None of those was the fix, because none of them could reach the cost. The
box-wide queue (ranger-base-uvzjk) was working the whole time: two slots, two
suites, a third waiting. What it was admitting was 8.5-9.1 GB **per suite held
in a single process** — the `go test` driver.

MEASURED 2026-12-28/29, this box (linux 7.2.15, 16 cores, 27.2 GiB,
go1.27.3-X:nodwarf5), subtree RSS sampled every 2s with each sample's top
processes attributed by pid:

    t+0s         4 MB   1 proc
    t+121s   2,068 MB  49 procs   the parallel phase: 5 test binaries, their children
    t+334s     365 MB  25 procs
    t+364s   5,610 MB   3 procs   every test binary has EXITED
    t+394s   8,811 MB   3 procs
    +394..+1029  8,811 -> 8,926 MB, flat, 3 procs, load1 falling to 2.94

The three processes are `bash`, `tee` and `go test`. `/proc/<pid>/status` on the
driver at the peak:

    VmHWM  8,742,200 kB   RssAnon  8,726,572 kB
    VmRSS  8,742,200 kB   RssFile     15,628 kB   VmSwap 0

Anonymous heap. Not page cache, not reclaimable, not swapped — and with no
child processes alive to attribute it to.

That timeline reads as though the balloon FOLLOWS the tests, and it does not:
a second sampled run reached 8,910 MB in the driver by **t+143s**, with test
binaries still running and seven `link` children of test fixtures alongside it,
then held ~8,914-8,923 MB flat to the end. So the cost is the cache LOOKUP —
cmd/go loading the previous run's testlog to decide whether this run can be
skipped — and not post-test bookkeeping. Which is why the next section's
`(cached)` reading is the expensive one rather than the cheap one.

### What feeds it

A testlog is one line per file operation, written so cmd/go can decide whether
a cached test result is still valid. `find /tmp/go-build*/ -name testlog.txt`:

    2,949,120,006 bytes   b260   internal/posse.test
        8,945,664 bytes   b233   cmd/posse.test

98.5% of it is `stat` lines (1,970,803 of the first 2,000,000) — on the order of
50 million stats from internal/posse's tests. cmd/go loads that file to hash it
and re-stats its entries, which is why **a cached `internal/posse` pays in
full**: the second baseline below had it cached, printed `(cached)`, and still
ballooned. The fast path was the expensive one.

The same testlog is billed three times. It is the 2.6-2.8 GB `/tmp` holder
ranger-base-jp25i measured in a leaked cmd/go work dir — two such dirs were on
`/tmp` at 2.8 GB each while this was being measured — and it is 317.6 GB of the
**703 GB** build cache on this box: 148 entries over 1 GB, every one of them
beginning `# test log`.

### The fix is one flag, and it is a memory flag here

MEASURED, same box, `scripts/test-times.sh go test -timeout 25m ./...` against
the same command with `-count=1`:

| run | wall | peak subtree | the driver | box MemAvailable low |
|---|---|---|---|---|
| no `-count=1` | 1031s | 8,926 MB | 8,900 MB | 1,601 MB |
| no `-count=1` | 786s | 11,373 MB | 8,923 MB | 208 MB |
| `-count=1` | **281s** | **2,095 MB** | **58 MB** | **16,519 MB** |

3.7x the wall and 4.3x the peak — and the 281s run tested *more* than the 786s
one, which had `internal/posse` cached. All five packages ran, with
`internal/posse` at 280.2s: under test-times' own 300s slow line for the first
time.

Why the flag reaches it, MEASURED rather than reasoned:

    $ go test -x -run '^TestNoSuchTestZZZ$' ./cmd/coldexec   | grep testlogfile
    -test.testlogfile=$WORK/b001/testlog.txt
    $ go test -x -count=1 -run '^TestNoSuchTestZZZ$' ./cmd/coldexec | grep testlogfile
    (nothing)

With `-count=1` cmd/go passes no testlogfile at all, so nothing is written,
nothing is stored, and there is no cached entry to validate. No testlog.txt
appeared anywhere during the 281s run.

The six lines it landed on were the only suite-shaped lines in the Makefile
without it: `make treepins`, the five coldexec arms, the three tmpdir-check
arms and the arm-tags door all carried `-count=1` already. The change makes the
house suite agree with the rest of its own Makefile.

### Why not the three bounds that were asked for

- **`go test -p`** cannot reach a peak whose process has no children. At
  t+394s the driver is alone, and `-p` bounds build commands and test binaries.
  On ci.yml's 3-4 core runners a literal cap would *raise* parallelism, since
  `-p` already defaults to GOMAXPROCS.
- **`MemoryMax` via a systemd scope** around a run that legitimately wants
  8.7 GB returns a kill — a red suite caused by the box, which is the class
  `scripts/test-times.sh` exists to explain rather than to introduce.
- **Slots sized from `MemTotal`** would have been a mechanism built against a
  number that stopped existing: one suite now peaks at 2,095 MB, so two slots
  fit this box with ~23 GB to spare. The queue needed no change at all.

### The guard, because this condition reports itself as nothing

A full filesystem is reported as ~80 unrelated test failures (ranger-base-krra);
a full *box* is reported as nothing. Something gets reaped, the suite that
caused it finishes green, and the only trace is a seat missing. `test-times.sh`
prints a MEM line beside its DISK lines now — available of total, before the
packages run, after the queue — and warns under a 4096 MB floor, which is one
suite's measured 2,095 MB peak times the two slots the queue hands out.

It warns and never fails, and it stops nothing: what to stop on a shared box is
the operator's call for the same reason it is for the bytes — the biggest
process on it belongs to a live sibling seat and nothing inside it says whose.

The reading is `/proc/meminfo`'s `MemAvailable`, and on darwin there is no
equivalent this file takes: `free + inactive + purgeable` out of `vm_stat` is a
derivation nobody here has measured against a real reaping, and a number that is
wrong reads exactly like a number that is right. So that platform gets a
sentence instead, and `MEM_MEMINFO` is the seam that lets the linux box test the
sentence it will never show — along with "a reading in units this file cannot
read yields nothing rather than a wrong number", which is otherwise an untested
claim about an awk guard.

Six mutants against the wrapper's new arms, all caught: the line deleted, the
floor read but never acted on, a zeroed total with a real available column, an
absent reading printed as zeroes, the units guard dropped so `pages` reads as
kB, and the numbers invented rather than converted. The third of those found a
real hole in an earlier draft of these arms — the available column was real, the
line matched, and nothing read the other half.

### Not closed here

- ranger-base-sspjk
