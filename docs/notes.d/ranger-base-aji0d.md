## The gates-free PATH is resolved once per element now, not once per exec (ranger-base-aji0d)

`gatesSplitPath` decides which `$PATH` elements reach a posse gates bin dir
(ADR 0077 D2). It has to RESOLVE each element to do it, because a symlink
alias to another persona's shim dir spells nothing a literal match can catch
(ranger-base-z51g, and ranger-base-c33j6 for what that cost: posse's own `bd`
resolving into the launcher's shim dir and deadlocking on ADR 0073's store
lock). It resolved each element exactly once per call, which is the minimum a
single call can do.

The cost was never one slow call. It was that the call happens once per child
process posse spawns — `protocolEnv` puts the gates-free PATH on every bounded
child — and once per shim resolved (`resolveOutside`). Seventeen
`filepath.EvalSymlinks` walks, nine of those elements symlinked and one eleven
components deep, per exec, in production as much as under test.

### What landed

`gatesPathResolve` in `internal/posse/gates.go`: `resolveLinks` over one PATH
element, with the answer kept across calls in a package-level map and
**re-validated on every call by a single `os.Lstat` of the element**.

The validation is the whole of the design. A cache keyed on the element path
alone would go stale the moment a link under that element is re-pointed while
the PATH string stays the same, and nothing keyed that way can tell. One Lstat
answers it. `ModTime`, `Size` and `Mode` are read beside the identity so that
an inode RE-USED by a re-created symlink is a miss too.

> **Corrected by [ranger-base-9txiu](ranger-base-9txiu.md).** This section
> claimed that one Lstat answered the question "for the whole chain rather
> than the last component". That is true of the element's ancestor
> DIRECTORIES, which the kernel resolves during the path walk, and false of
> the element's own target chain, which an Lstat is defined not to follow: for
> p -> q -> r, re-pointing q leaves `Lstat(p)` byte-identical. The validator
> records and re-stats a stamp per hop now, and the entry struct is
> `[]gatesPathHop` rather than one `os.FileInfo`. The rest of this section
> stands as written.

One residual, named rather than guarded: a chain re-pointed to a different
path that reaches the SAME inode with the same mtime, size and mode — a second
name for one directory, swapped inside one mtime tick. `EvalSymlinks` would
return a different string for it; this returns the cached one. The decision it
feeds is `isGatesPath`, which asks whether the resolution carries a `gates`
element, and that is a property two names for one directory share unless the
names themselves differ in it — which the literal half of `gatesSplitPath`
catches on the spelling anyway.

### Why validated and not trusted

In production nothing re-points a PATH element: posse's only two symlink
writes are the cage launcher (`cagelauncher.go`) and a skills link
(`skills.go`), neither on this process's PATH. Under test, the twelve files in
`internal/posse` and `cmd/posse` that both create a symlink and set PATH were
read (2026-12-28) and every one of them plants the link BEFORE putting it on
PATH and never re-points it.

Both of those are statements about today's call graph. The hazard a
trust-the-key cache would leave behind is a test written next month getting a
stale answer with no way to see why — so the invalidation question is answered
by the code on every call instead of by that census, and
`TestGatesPathResolveSeesAnElementRepointedUnderAnUnchangedPath` is written to
BE the member of that class rather than to find one.

### Measurements

All on the crew box (linux 7.2.15, 16 cores, 27.2 GiB, go1.27.3-X:nodwarf5),
2026-12-28. One reading each side, taken back to back inside a suite slot with
one sibling seat's suite on the box — so the wall figures carry that box and
the sample figures are the ones to read.

CPU profile of internal/posse arm 1, `go test -c` then
`-test.cpuprofile -test.count=1`, 70 identical fixture failures either side
(the binary was run from the repo root, so tests that read their own sources
relative to the package directory fail the same way in both):

    PathOutsideGates     before  26.40s of 184.28s samples   14.33% of the arm
                          after   4.98s of 159.12s samples    3.13%
    filepath.EvalSymlinks before  87.23s                      47.34%
                          after   59.50s                      37.39%
    arm 1 wall           before  263.71s      after  249.33s

Before, `PathOutsideGates` split 55.80% under `protocolEnv` and 42.05% under
`resolveOutside` — which is the "once per exec, once per shim" shape stated
above, read off the profile rather than reasoned about.

After, 4.03s of the remaining 4.98s is `os.Lstat` — the validator — and
`resolveLinks` is down to 0.02s. The walk is gone; what is left is the price of
knowing the cached answer is still true.

The per-element prices, 2000 iterations each over this box's 17-element PATH
with the dentry cache warm:

    EvalSymlinks + Abs, all 17   157.971µs
    Lstat, all 17                 21.594µs
    map lookup, all 17             0.126µs

So the validator leaves 13.7% of the walk's cost in place and buys soundness
with it. A plain memo would have left 0.08% and bought a census that goes stale
the next time somebody writes a test.

Inode re-use, which is what makes the stamp worth its four fields: 500
remove-and-recreate cycles of one symlink, on this box's tmpfs `/tmp` and btrfs
`/var/tmp` — zero inodes re-used, and the five-field stamp (dev, ino, size,
mtime, mode) collided zero times.

### The pins, and that they bite

`internal/posse/gatespathresolve_qa_test.go`, three tests, each mutation-
checked against the implementation (2026-12-28):

- `...StopsWalkingAnUnchangedPath` — the two counters. 200 calls over an
  unchanged PATH of two elements: asks must be at least 400 (so a cache
  consulted ABOVE the ask cannot make the ratio look perfect while measuring
  nothing) and walks must be 0, slack 4 for a concurrent product caller.
  Mutant: never consult the cache → **400 walks**, read back by the pin.
- `...SeesAnElementRepointedUnderAnUnchangedPath` — the invalidation.
  Mutant: trust the key alone → the re-pointed alias is still handed to a
  child, named by the pin.
- `...CacheStaysBounded` — the map's cap, lowered to 8 by the test.
  Mutant: drop the `clear` → 22 entries against a cap of 8.

Counted and not timed on purpose: the property is a ratio — walks must stop
growing with calls — and a wall-clock pin would read the box.

### Not closed here

- ranger-base-sspjk
