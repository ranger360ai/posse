## A walk that stopped was cached as if it had finished (ranger-base-1tpq9)

`gatesPathResolve` (`internal/posse/gates.go`) keeps each `$PATH` element's
resolution across calls and re-validates it by re-`Lstat`ting every link the
element's chain goes through. The chain walk landed under
[ranger-base-9txiu](ranger-base-9txiu.md) and named two residuals rather than
guarding them. This is the second of those, closed.

`gatesPathHops` stops on the first error, which was deliberate: it produces
only the STAMPS, never the answer, so a disagreement with `EvalSymlinks` can
make validation weaker but never wrong. True of a chain whose stamps cover a
prefix of the links — and false of the one case where the prefix covers
nothing that moves.

For p -> q with q absent, the walk reads p, reads its target, cannot `Lstat`
it, and records `[p]` and nothing more. The entry then holds exactly one stamp,
and the one event that changes the answer is q coming into existence — which
moves nothing that stamp reads. `Lstat(p)` stays byte-identical: p's own link
inode, mtime, size and mode never move when its target is created. So the
entry validated TRUE forever and kept answering `p`, while `resolveLinks`
answered q's resolution. Create q as a link to a directory with a `gates`
element and the element is foreign from that moment; the cache said outside.

The rule that settles it was already in the function, one screen up, for an
element that is not there at all: *"the next call has to ask the filesystem
again because the thing that would make the answer change is the element
coming into existence."* A hop the walk could not read is that same sentence
with "element" replaced by "hop".

Found by monica reading dfe41f9a before push.

### What it was worth

Low, for the reasons 9txiu's own section gives — the elements on a seat's PATH
live under the operator home, posse re-points none of them, and the answer
feeds `isGatesPath`, where a stale result mostly fails safe. The reason to fix
rather than file is again the stated invariant: the comment says the cache is
re-validated against the filesystem, and a reader who leans on that gets no
signal when it is not. A dangling PATH element is also the ordinary state of a
tool directory between an uninstall and the next install, so the window is a
real shape even if nothing here walks into it.

### What landed

`gatesPathHops` returns `(hops, unread bool)`. `unread` is the stop reported
to the caller, which is a different thing from reporting the error: it says the
walk ended on a hop it could not read, so the hops are a prefix and the stamps
over them cannot see the rest. `gatesPathResolve` returns the resolution
without writing the map when it is set — the same `return` the absent-element
branch above it already took, for the same reason.

**Reaching `gatesPathHopMax` is not `unread` and is still cached.** Every hop
of a 40-deep chain WAS read; there are merely more of them than the bound
allows, and such a chain resolves to nothing on this box whatever its tail
does. That is the bead's instruction and it is also where the two cases differ:
one walk ran out of bound, the other ran out of filesystem.

An entry left in the map by an EARLIER complete walk is not deleted when a
later walk of the same element comes back `unread`. It does not need to be: it
names the hop that is now unreadable, so its own validation `Lstat` errors and
it can never be reused. The map stays bounded by `gatesPathCacheMax` as before.

### The pins, and that they bite

`internal/posse/gatespathresolve_qa_test.go`, mutation-checked 2026-12-28.

- `...DoesNotCacheAChainThatStoppedOnADanglingHop` — the bead's pin. p -> q
  with q absent on PATH, resolve, create q as a link to a dir with a `gates`
  element, and `PathOutsideGates` must stop handing p on while
  `ForeignGatesElements` picks it up. It asserts in the middle that `Lstat(p)`
  really is unchanged across the creation, so a later reader cannot mistake it
  for a case the element's own stamp already caught. Mutant: cache the stopped
  walk anyway (the behaviour before this) → red.
- `...TerminatesOnASymlinkCycle` gains one assertion: that the cycle's entry
  was cached AT ALL. Mutant: report `gatesPathHopMax` as `unread` too → red.
  Without it that mutant escaped, because an entry that stopped being written
  reads back as the zero value, whose hop count is 0 and passes the existing
  `> 64` bound. A pin that measures a recorded bound has to say first that
  something was recorded.

**One mutant escaped and is left escaped**: the arm that stops because
`os.Readlink` failed, as against the arm that stops because the target could
not be `Lstat`ted, which is what the pin plants. Reaching it needs a path that
`Lstat` reported as a symlink and `Readlink` then refused — a TOCTOU window
between two syscalls and nothing else. A denied parent directory does not get
there: `gatesPathResolve`'s own `Lstat` of the element fails first, which is
the branch that was already uncached. There is no deterministic plant without
a seam in product code, and the whole cost of that arm being wrong is one cache
entry taken inside that window. The pin's comment says this rather than
implying both arms were measured.

### Not closed here

9txiu's residual (1), unchanged and still named in the function's comment
rather than guarded: a chain re-pointed to a DIFFERENT path that reaches the
SAME inode with the same mtime, size and mode — a second name for one
directory, swapped inside one mtime tick. Nothing on this box can produce it,
and it feeds `isGatesPath`, which asks whether the resolution has a `gates`
element — a property two names for one directory share unless the names
themselves differ in it, which the literal half of `gatesSplitPath` catches on
the spelling anyway.
