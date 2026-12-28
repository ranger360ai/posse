# codex's memories db: a non-regular name refuses the render (ranger-base-mwdaq)

*2026-12-28 · dinesh · follows ranger-base-sj78i; found under ranger-base-8l6qy*

## What changed

`codexMemoriesDB` (`internal/posse/wallexecconfig.go`) used to count anything
`os.Lstat` found at `<codex home>/memories_1.sqlite` as the db. A symlink
there counted, and `SeatbeltCarveOut`'s `add()` then absResolved it, so the
deny and the DenyFile entry named the link's TARGET. bwrap bound the target
read-only over itself, SBPL denied the target, and nothing covered the name.
The name stayed a writable link inside the writable codex home.

A seat that found the db absent at one launch (the accepted shape of
ranger-base-mg7ug option B) could plant that link. Every later launch would
then leave the name writable, so "carved read-only once present" never took
hold. A later uncaged codex would also follow the link to wherever the seat
pointed it.

The producer now accepts only a regular file. A symlink (dangling or not), a
directory or any other non-regular file is an error, and so is an lstat that
fails with anything but not-exist. The carve-out carves nothing on that
error, and both renders refuse through `codexMemoriesDBRefusal` before they
emit anything: `bwrapRender` in `bwrap.go` and `renderSeatbeltInto` in
`seatbelt.go`. The refusal says to remove the name on the host and relaunch.
It does not skip the name, because a skip leaves the name exactly as
writable as the bug did.

## Pins

- `TestQAWallRuntimeConfigCodexMemoriesDBNonRegularNameRefuses`: a link to
  a seat-writable file, a dangling link and a directory at the name each
  refuse the bwrap render and the seatbelt render with the mwdaq refusal, and
  the carve never names the link's target. A grok seat is not refused over
  codex's name.
- `TestQAWallRuntimeConfigCodexMemoriesDBCarvedOnlyWhenPresent` is
  unchanged and still green: a regular file is carved, and an absent name
  renders nothing.

## Not done here

The bead suggested a broader hardening as optional: lstat every DenyFile
leaf in bwrap's plain deny arm, the way the mask arm and `bwrapLeafStat`
already do. It is not done here. The other DenyFile producers resolve their
leaves too, and refusing a link at each of them is a decision to make per
producer. That decision is filed as its own bead.

The check runs at render time, so a link planted between the render and
mount(2) by another seat sharing the codex home is not covered. That is the
same race ADR 0100 D1 prices for every lstat-then-mount in the render.
