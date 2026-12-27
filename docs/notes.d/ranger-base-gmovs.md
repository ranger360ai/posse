# ranger-base-gmovs — the archive verb's memory, and why auto-gc never fired

The daily backup's `git bundle create --all` over the queue repo reached
**7.8 GB RSS** and starved the box it was backing up. The bundle succeeded;
`GitArchiveTimeout` was never blown. What was missing was a bound on the one
resource nothing in this tree bounded, and the cause of the bill was not the
bundle at all — it was 12.5 GB of loose objects that `git gc` had, correctly,
never offered to pack.

## Two numbers, and which one is the fix

`pack-objects` deltifies inside a sliding window: `pack.window` objects at a
time (default 10), each held INFLATED, with `pack.threads` windows running at
once (default: one per core). `pack.windowMemory` is the only cap on a window
and its **default is 0, meaning none**. So the ceiling is set by the objects:
a store whose objects are one ~40 MB file's successive whole versions pays
`threads x 10 x ~17 MB`, which on a 16-core host is the 7.8 GB.

MEASURED 2026-12-27, linux 7.2.15, git 2.56.0, 16 cores, 27 GB, over a queue
repo of 2,979 loose objects / 12.5 GB / 2,240 commits:

| run | wall | peak tree RSS | result |
|---|---|---|---|
| `repack -a -d`, `windowMemory=256m threads=2` | 88s | **790 MB** | 141 MB pack |
| `bundle create --all`, same bounds, PACKED store | <1s | **121 MB** | 138 MB bundle |
| `bundle create --all`, git's defaults, PACKED store | 1s | **121 MB** | byte-identical (`cmp`) |

The third row is the honest reading and it reframes the bound. Against a store
that is already packed, pack-objects reuses the deltas it finds and never
opens a window, so neither value is reached and the two bundles are the same
bytes. **Keeping the store packed is the fix; the bound is the insurance** —
free on a healthy store, and a cap on the damage when a store has drifted,
which is every fresh instance before its first gc.

The store went 13 G -> **139 M**: `repack -a -d` took it to 1.3 GB, and the
348 objects that survived were all unreachable and all dated within one
four-day window seven weeks earlier — an abandoned replayed history, which
`prune --expire=2.weeks.ago` (gc's own default) then took. 2,240 commits,
three refs and HEAD all unchanged either side.

## Why auto-gc declined for seven weeks, MEASURED

Nothing was disabling it. No `gc.*` or `pack.*` key anywhere in any scope, no
`gc.log`, no `pre-auto-gc` hook. git was running `gc --auto` after every
commit and declining, because **the decision is a count and the problem was
bytes**.

MEASURED 2026-12-27 in scratch repos on this box, git 2.56.0 — one commit of N
files, then `gc --auto` with `gc.autoDetach=false`:

| objects/17 | `gc.auto` | threshold `ceil(auto/256)` | verdict |
|---|---|---|---|
| 4 | 0 | — | DECLINED (disabled) |
| 4 | 6700 (stock) | 27 | DECLINED |
| 4 | 256 | 1 | **RAN** |
| 10 | 6700 | 27 | DECLINED |
| 10 | 256 | 1 | **RAN** |
| 45 | 6700 | 27 | **RAN** (positive control) |

So the rule is `count(.git/objects/17) > ceil(gc.auto/256)`, estimating the
whole store from one 1/256 fanout sample, with no byte term in it anywhere.
The queue repo sat at **13 entries against a threshold of 27** while holding
12.5 GB, and git was right every single time. At ~17 MB an object that repo
would have had to reach roughly 6,900 loose objects — about 29 GB — before the
stock threshold fired.

Two things this measurement cost, both worth the next reader's time:

- the first harness wrote its objects with `hash-object -w` and every arm came
  back DECLINED. Unreachable objects survive a repack and prune's two-week
  grace, so gc HAD run and had nothing it could pack. The objects have to be
  committed.
- the second harness still read DECLINED at `objects/17` = 45 against 27,
  because **`gc --auto` detaches by default**: it forks a background gc and
  returns at once, so the check read the store before gc had touched it.
  `gc.autoDetach=false` is what makes the verdict this process's own.

## What landed

`gitArchivePackBounds()` (`internal/posse/githang.go`) is the pair, as `-c`
options on the one child, and `stageBackup` prefixes it to the bundle argv.
The pair and not either half: `windowMemory` is a PER-THREAD cap, so 256m
against the default thread count is 4 GB on a 16-core host and 32 GB on a
128-core one — the bound that looks sufficient is the one that scales with the
machine. Capping threads alone leaves each window sized by the blob.

They are `-c` on posse's child and **not** config written into the queue repo,
because posse does not own that repo: it is named by `queue_repo:`, an
operator configures it, and a tool that edits another repo's config to protect
itself has changed something nobody asked it to. As `-c` the bound travels
with posse and holds on a queue repo configured by nobody.

Which leaves the other half genuinely outside posse's reach. An operator's
queue repo wants `gc.auto` lowered — 256 is the lowest value that changes
anything, since every value from 1 to 256 gives a threshold of 1 — plus the
same two pack keys so the gc it now permits is bounded too. That brings the
firing point from ~6,900 loose objects down to ~512. It does not make the
store small at all times: at ~4 objects a snapshot commit it fires every ~128
commits, so the loose pile cycles rather than sitting at one figure. What it
does is put a ceiling where there was none, six times under where this
instance had got to, and well inside what the bound above can absorb.

`gc.autoDetach` is deliberately left at its default. Inline, the gc would run
inside posse's queue commit, which takes the launcher lock; detached, it
cannot be reached by the load guard's kill arm either, since that arm reads
the gate-shell preamble at the head of a `-c` string and anything that has
`exec`'d carries its own argv instead.

## Pins

`internal/treepins/archivepackbound_qa_test.go` (`make treepins-check`), three
arms. The census reads the innermost STATEMENT that spells both `"bundle"` and
`"create"` — `"create"` is what separates an argv from a reading of one, so
`githang.go`'s own `gitVerb(args) == "bundle"` passes without an exemption
being written for it. Arm 2 reads the helper's source for both keys, because
dropping the thread half is the plausible edit: it looks like a performance win
and leaves a bound-looking bound behind. Arm 3 runs the reader over planted
sources, positive and negative, since a census whose live answer is "one site,
bounded" is otherwise indistinguishable from one that found nothing.

Verified against the real tree and not only the plants: with
`gitArchivePackBounds()` removed from `backup.go`, arm 1 reds and names the
file and line.

`TestQAGitDeadlineIsSizedByTheCall` gains the bounded argv as a row. The
option walk is load-bearing now for the one verb whose deadline is measured in
minutes: were `pack.windowMemory=256m` ever read as the verb, the daily backup
would drop from the 30m tier to the 2m one and a bundle doing its job would be
reported as a hung git on a repo nobody had read.
