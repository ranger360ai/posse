## The quota explainer named the wrong holder (ranger-base-jp25i)

Filed from ranger-base-p2amm, an install that refused twice on the box's /tmp
quota. ranger-base-akk9f taught `scripts/test-times.sh` to say WHICH errno
fired; this is the other half of the same advice — where the bytes went. The
quota arm offered one command:

    du -sh "${TMPDIR:-/tmp}"/posse-testhome-* 2>/dev/null | sort -h | tail

MEASURED 2026-12-28, gilfoyle seat, linux 7.2.15 x86_64, go1.27.3, at the
refusal: /tmp is a 14G tmpfs mounted `usrquota`, 9.1G used, 4.6G free ON THE
DEVICE, `posse upgrade` red at step 2 with ~57 reds in internal/posse, every
one a `disk quota exceeded` on a `t.TempDir()` write or a `git init` into one,
at 0.00-0.17s. The block fired correctly, named the errno correctly, and then
sent the reader to a glob that accounted for **~2.3M of the 9.1G**. Where the
bytes actually were:

    4.1G  /tmp/claude-1001          every seat's live session state, nobody's to clear
    2.6G  /tmp/go-build3349552483   b001..b270, a `go test` killed at 16:38 local
    ~2.4G the failing run's own three arms, released when it exited
    2.0M  /tmp/posse-testhome-*     the one thing the block printed

A cmd/go work dir is removed on a clean exit, so a surviving one is a killed
run's residue or a live build. On a box where suites get killed — a pattern
kill, a seat ending, a 25m timeout — that is a recurring 2-3G holder, and the
epilogue did not name it at all.

### What the epilogue says now

Three additions, in the shape the block already used: census the whole
directory (`du -sh "${TMPDIR:-/tmp}"/* | sort -h | tail -15`, 0.283s on this
tmpfs); name `go-build*` as the other holder with the readings that tell a dead
one from a live one; and say that a failing run's own work dirs come back when
it exits, so a census taken before that blames bytes that are about to be
released. The testhome sentence is unchanged — a tree minutes old there is a
live sibling suite — and so is everything else akk9f measured.

### The readings, and why all five

    d=/tmp/go-build<NNN>
    pgrep -af "$d"                                       # argv
    ls -l /proc/[0-9]*/{cwd,exe} /proc/[0-9]*/fd/* 2>/dev/null | grep -F "$d"
    grep -lF "$d" /proc/[0-9]*/maps 2>/dev/null          # mapped binary
    find "$d" -type f -mmin -20 2>/dev/null              # written recently
    go run ./cmd/checkorphans

MEASURED 2026-12-28 against real `go test` work dirs on this box, sampled every
4s while a `-run`-filtered treepins run was live:

| live dir | pgrep | links | maps | mtime window |
|---|---|---|---|---|
| another seat's, 331M, 18:46-18:47 | 0 | 0 | 0 | 20 files |
| the same dir, 18:50 (a `*.test` binary present) | 2 | 0 | 0 | 18 files |
| mine, 55M, test binary running | 1 | 1 (`exe -> $WORK/b001/treepins.test`) | 1 | 35 files |
| another seat's, 168-199M | 3 | 6 | 3 | 51 files |

So no single reading covers a live run. Where only the window answered, the
compile children that carry `$WORK` in their argv had come and gone between
samples — they live milliseconds, so a sampled `pgrep` misses them. A running
test binary is what `exe` and `maps` see. The window was non-empty in every
sample of a live dir. And a **cwd** check — the one a reader reaches for first
— was empty in every sample, live and dead: cmd/go never chdirs into `$WORK`.

Controlled negative, synthetic fixtures under a fresh `mktemp -d`: a dead dir
(64K of content, mtimes pushed back 90 minutes, no process) read empty on all
four readings; a live one read non-empty on each class planted —
inherited fd, argv argument, binary exec'd from inside the dir.

### Two spellings the obvious version gets wrong

1. **`-mmin -20`, not `-newermt '-20 minutes'`.** `find` on a seat's PATH here
   is a shell function the harness installs that execs **bfs 4.1.1**, which
   refuses a relative `-newermt` — `bfs: error: Invalid timestamp. Supported
   timestamp formats are ISO 8601-like` — exits nonzero and prints NOTHING on
   stdout. Piped through the `2>/dev/null` the block's other commands use, that
   is byte-identical to the answer a dead dir gives. `/usr/bin/find` is GNU
   findutils 4.11.0 and accepts both; `-mmin -20` is accepted by both and was
   measured against both.
2. **`pgrep` for the argv reading, not `grep -lF "$d" /proc/*/cmdline`.** The
   reader's own shell, `/proc/self`, `/proc/thread-self` and the grep itself
   all carry `$d` in their argv, so that grep reads "live" for every directory
   you ask about — MEASURED: the dead fixture matched three of them and nothing
   else. `pgrep` leaves its own pid out.

A reading that could not be TAKEN is unknown and not empty: no /proc, a cage
that hides it, or `checkorphans` exit 2. AGENTS.md says the same of that exit
and the epilogue now says it here.

### Pins

`scripts/test-times.sh --self-test` gains five arms over which holder the block
names — the whole-directory census, `go-build*` named, the liveness test being
all five readings, the freshness reading being `-mmin`, and the clean-exit
sentence — and `internal/treepins/suitedisk_qa_test.go` requires all five by
label, so deleting the advice and its arms together still reds the suite.

### What was NOT done

Nothing was deleted and no floor was added. Which holder to clear is still the
operator's call the script refuses to make, with the one note that a work dir
whose five readings are empty is usually nobody's. The 2.6G dir measured above
was cleared under ranger-base-p2amm by this same test, before the test was
written down.
