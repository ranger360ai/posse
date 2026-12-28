# codex's memories db, carved read-only only when present (ranger-base-sj78i)

*2026-12-28 · jian-yang · follows ranger-base-6ob20; operator ruling on ranger-base-mg7ug*

## What changed

When a codex seat's state grant reaches the codex home, and
`memories_1.sqlite` exists there at launch, that file is now a read-only,
file-shaped deny. It is never seeded: when it is absent, the render names
nothing and creates nothing. Its `-wal` and `-shm` are never carved. The
carve follows `CODEX_HOME` the way the ephemeral dirs do. Code:
`codexMemoriesDB` in `internal/posse/wallexecconfig.go`, wired in
`SeatbeltCarveOut`.

## Why only the db

MEASURED 2026-12-28 on the D1 host (linux 7.2.15, bwrap, python3 sqlite3):

- sqlite unlinks `-wal` and `-shm` when its last connection closes. So the
  side files present at a launch belong to a live codex, and they disappear
  when that codex exits.
- A host unlink of a file that is `--ro-bind`'d into a seat takes the bind
  off. The seat's mountinfo lost the entry, and the seat could then write a
  new file at that name, which the host saw.

A bind over either side file would therefore come off whenever an uncaged
codex exited, and wall-watch would kill the seat. Binding them when absent
would mean seeding them. The db itself is never unlinked by sqlite.

Seeding an empty db is also wrong. MEASURED 2026-11-13 (codex 0.167.2): an
empty read-only db changed what codex creates beside it, silently.

## Pins

- `TestQAWallRuntimeConfigCodexMemoriesDBCarvedOnlyWhenPresent`, the render.
  When the db is present: one file-shaped deny, neither seeded nor masked, a
  `--ro-bind` after the home grant, no carve or mount over `-wal`/`-shm`, and
  no prep step. When it is absent: no deny, no bind, no prep, and the file
  is still absent after the prep runs. A grok seat gets no deny.
- `TestLiveWallRuntimeConfigCodexRunsWithMemoriesDBReadOnly`, shape B, live.
  The db is made by an uncaged codex turn against the local fake endpoint.
  Under the rendered wall an append to it is refused, and the real codex
  still completes a turn and leaves it byte-identical. MEASURED 2026-12-28
  with codex-cli 0.180.0.

Mutation: dropping the wiring reds both pins (the deny assertion, and the
append ALLOWED).

## Not closed here

- ranger-base-mg7ug
