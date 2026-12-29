## One Lstat covered the ancestors, not the chain (ranger-base-9txiu)

`gatesPathResolve` (`internal/posse/gates.go`) keeps each `$PATH` element's
resolution across calls and re-validates it before reuse. Landed under
[ranger-base-aji0d](ranger-base-aji0d.md), that validation was one
`os.Lstat` of the element, and the comment claimed it covered "the whole chain
and not just the last component".

Half of that is true and the half that is not is the one the comment leaned
on. `Lstat(p)` does cover every ancestor DIRECTORY of `p`: the kernel resolves
those during the path walk, so an ancestor re-pointed anywhere above `p` makes
`p` name a different inode — or nothing, and errors — and `os.SameFile` reads
it. It does not cover `p`'s own target chain, because not following the final
component's link is the whole definition of an `l`stat. For p -> q -> r,
re-pointing q to s leaves `Lstat(p)` byte-identical: p's own link inode,
mtime, size and mode never moved. The cache then returned r's resolution while
`EvalSymlinks` returned s's. Same for any hop past the first.

Found by monica reading a0dfefd0 before push.

### What it was worth

Low, and the bead said so when it was filed. The elements on a seat's PATH
live under the operator home, which a caged seat cannot write; posse re-points
none of them (its only two symlink writes are the cage launcher and a skills
link, neither on this process's PATH); and the answer feeds `isGatesPath`,
where a stale result mostly fails safe. The reason to fix rather than file was
the stated invariant: a false "this covers the whole chain" is a thing the
next caller leans on, and the next caller is a test written next month getting
a stale answer with no way to see why — which is the hazard aji0d's own design
section was written to avoid.

### What landed

`gatesPathHops` walks the element's chain once at fill time and records one
`gatesPathHop{path, info}` per link — the element first, stamped with the
`Lstat` the caller already took, then each link followed, named by the path
that NAMES it. A relative target is joined against its own link's directory,
which is what the kernel and `EvalSymlinks` do. (It was joined against that
directory as SPELLED, which is NOT what they do when the target contains a
`..` and the directory path traverses a link — corrected under
[ranger-base-9m7e2](ranger-base-9m7e2.md), which also carries what the wrong
order cost.) `gatesPathHopsUnchanged`
re-`Lstat`s every recorded hop; each hop's own ancestors come with its own
`Lstat`, by the same kernel walk that covered the element's.

It is a second link-walk standing beside `filepath.EvalSymlinks`, and only one
of the two decides anything: `EvalSymlinks` still produces the cached ANSWER
and this produces the stamps that say the answer is still true. A disagreement
between them can only make validation weaker, never wrong, and it bottoms out
at the element's own stamp — which is what validation was before this. That is
why the walk stops on the first error instead of reporting one.

`gatesPathHopMax` is 40, Linux's own ELOOP limit, so a chain longer than it
resolves to nothing on this box anyway. It is there because the walk follows
links in product code on the path that forks every bounded child, and a
symlink cycle is three syscalls to plant.

**The hops are recorded before the resolve, and the order is the whole of
their soundness.** Nothing locks the filesystem, so a re-point can land
between the two reads, and whichever read happens second describes the newer
world. Hops first means stamps that may be older than the answer — and an
answer newer than its stamps validates FALSE next call and is re-resolved, so
the cache is lost, which is the conservative direction. Resolve first means
the reverse: stamps newer than the answer, validating TRUE and handing back a
resolution taken before the re-point. That is the hole this fix was written to
close, reintroduced two statements lower down; it was written that way first
and caught on a read-back of the diff, not by a pin, because a pin for it
would have to drive a re-point into a window of a few microseconds. Hop 0's
stamp comes from the element's own `Lstat` either way.

### Measurements

Crew box (linux 7.2.15, 16 cores, 27.2 GiB, go1.27.3-X:nodwarf5), 2026-12-28,
over a seat's live PATH of 18 elements — five symlinked, none deeper than two
hops, 23 stamps per validation against 18 — three runs of 2000 iterations each
with the dentry cache warm, at a one-minute load average of 4.94 to 15.77:

    element's stamp only (pre-9txiu)    22.261µs  20.117µs  44.013µs
    every recorded hop (the validator)  28.294µs  25.11µs   65.102µs
    EvalSymlinks + Abs (the walk)      143.826µs 192.547µs 332.261µs

The absolutes read the box — the third run is the same code under a load spike
— so the ratio is what to carry: per-hop validation costs 1.25x to 1.48x the
element-only stamp it replaces, and 13% to 20% of the walk it saves. Five more
syscalls, on this PATH, for the invariant the comment had been claiming for
free.

### The pins, and that they bite

`internal/posse/gatespathresolve_qa_test.go` gains three, each mutation-checked
against the implementation (2026-12-28). aji0d's three are unchanged and stayed
green under every mutant below.

- `...SeesAHopPastTheElementRepointed` — the bead's own pin. p -> q -> r on
  PATH, resolve, re-point q at a dir with a `gates` element, and
  `PathOutsideGates` must stop handing it on. It asserts in the middle that
  `Lstat(p)` really is unchanged across the re-point, so a later reader cannot
  mistake it for the ancestor case the element's own stamp already caught.
  Mutants: validate `hops[1:1]` (the pre-fix behaviour) → the re-pointed alias
  is still handed to a child; record only the element and never walk → same.
- `...SeesARepointedRelativeHop` — the same, with both links relative. Mutant:
  record the raw target instead of joining it against its link's directory →
  named by the pin. Invisible to the pin above, where every link is absolute.
- `...TerminatesOnASymlinkCycle` — the bound, asserted twice, because a bound
  can be lost two ways: that the call returns at all (the bound removed
  outright, which reads as this test's own timeout) and that the recorded
  chain is no longer than 64 hops (the bound LOOSENED — a walk that still
  terminates while recording a million hops and re-`Lstat`ting every one of
  them on each later call). Mutant: `gatesPathHopMax` 40 → 1<<20 → 1,048,577
  hops recorded, and 3.6s spent doing it.

**64 is a literal and not `gatesPathHopMax+1`,** which is how that assertion
was first written and why the loosened-bound mutant escaped it: comparing a
bound to the constant that sets it moves the yardstick with the mutant, so
1<<20 recorded exactly 1<<20+1 hops and passed green. The removed-outright arm
is the one mutant not run — it cannot be, on a shared box, without spending
the box's memory to watch it — and the pin's comment says so rather than
implying both were measured.

### Not closed here

Nothing that was known then. One was found later: this bead's own defect
survived for a relative target containing `..`, whose pin here plants neither
a `..` nor a symlinked parent and so was green either way — see
[ranger-base-9m7e2](ranger-base-9m7e2.md).

The two residuals that remain are named in `gatesPathResolve`'s
comment rather than guarded: a chain re-pointed to a different path reaching
the same inode with an identical stamp (aji0d's residual, unchanged), and a
hop the fill-time walk could not read — past `gatesPathHopMax`, or an
`Lstat`/`Readlink` that errored partway — where validation is as strong as it
was before this and no stronger. Such a chain does not resolve at all, so the
cached answer is the element's own name.
