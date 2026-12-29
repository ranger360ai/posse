# A pin that globbed the shared /tmp measured the other suite slot (ranger-base-y1ole)

2026-12-28, Linux 7.2.15 x86_64, go1.27.3-X:nodwarf5, 16 cores, 27.2 GiB,
from this bead's worktree. Found while verifying ranger-base-aji0d, which is
about PATH resolution and has nothing to do with temp homes — that is the
point.

`internal/posse/testhome_qa_test.go`'s `TestTheTempHomeIsOnePerTestTree` pins
the 417: a re-exec child must adopt the parent's temp HOME rather than cut its
own, because the fifteen sites that start one kill it long before TestMain's
removal is reached (ranger-base-32bdv). Its last arm was

    siblings, _ := filepath.Glob(filepath.Join(filepath.Dir(home), "posse-testhome-*"))
    for _, s := range siblings {
        if s == home { continue }
        if fi, serr := os.Stat(s); serr == nil && fi.ModTime().After(started) {
            t.Errorf("%s appeared during this test — something still cuts a second temp HOME", s)
        }
    }

`home` is this binary's temp HOME under `os.TempDir()`, so
`filepath.Dir(home)` is `/tmp` — shared by every seat on this box — and EVERY
posse test binary anywhere on it cuts a `posse-testhome-*` there in TestMain.
So the arm did not measure its subject, "the child this test started cut a
second home". It measured "some posse test binary somewhere started inside my
~10ms window", and two suites at once is what `POSSE_SUITE_SLOTS=2` designs
for.

## What it cost

MEASURED 2026-12-28, a `make test` on ranger-base-aji0d's worktree:

    arm 1  ok    272.436s
    arm 2  FAIL   92.656s
      testhome_qa_test.go:102: this binary's temp HOME: /tmp/posse-testhome-3243064223
      testhome_qa_test.go:156: /tmp/posse-testhome-2631753134 appeared during this test

The named dir was the other seat's: `suite-slot.1.lock` was taken at
2026-12-29T03:27:43Z by the `gwart-posse-ranger-base-w23y4` worktree while
this seat held slot 2. `make test` stops on a red arm, so arm 3 never ran, and
the seat reading it next has to decide whether a PATH-resolution change cut
somebody's temp home. Two corroborations that it was a whole binary and not
the leak the pin exists for: the dir was GONE afterwards (TestMain removes it
when `m.Run` returns, which is exactly what a killed child never reaches), and
the test passed 3/3 in isolation on the same tree.

## The fix

The child's `TMPDIR` is a root this test owns — `t.TempDir()` — and the arm
globs THAT. `os.MkdirTemp("", …)` resolves `$TMPDIR` at the call, so a child
that cuts its own home cuts it inside that root, where nothing else on the box
writes. No mtime window to pick, and no sibling of anyone else's to mistake
for a defect. The `started` timestamp is gone with the window it fenced.

The alternative shape the bead offered — a per-binary subdirectory under the
temp root — was not taken, and `posse-testhome-*` keeps its spelling for a
reason: it is an enforcement input in four places (`scripts/reap-test-tmp.sh`'s
class table, ADR 0089 D2's reaper round trip, `cmd/coldexec/room_linux.go`'s
quota advice, `internal/treepins/suitedisk_qa_test.go`). Moving the dir a level
down would also have narrowed the arm to nothing on its own: a child's
`MkdirTemp("", …)` lands in `$TMPDIR`, not in the parent's subdirectory, so the
glob would have to redirect `TMPDIR` regardless — which is the whole fix, with
no rename attached.

## Both directions, measured

**It still reds on a real second home.** Two mutants, each planted and
restored by a script, pin run under `-count=1`:

| mutant | verdict |
|---|---|
| `home, ownHome := "", false` (ranger-base-v0nhh's: the child stops adopting) | FAIL — the CHILDHOME arm names `…/001/posse-testhome-2713112950`; the stray arm is silent, because a child that runs to completion removes its own dir |
| the same, plus `removeTestHome`'s `RemoveAll` neutered (the LEAK shape: what a killed child does) | FAIL — **both** arms, the stray arm naming `…/001/posse-testhome-4205550686` |

The first mutant is worth keeping in view: the stray arm's subject is a second
home that SURVIVES its maker, which is the 417 and not merely "a child that
cut one". The pre-change arm was the same in this respect — its `os.Stat` had
to succeed — so nothing was narrowed away there.

**It no longer reds on a sibling seat.** A posse test binary that runs no test
at all still cuts `/tmp/posse-testhome-*` in TestMain, which is what another
seat's suite does; spawning those back to back for the length of the run
starts one inside the arm's window on purpose. 10 pin runs against each arm,
same box, same loop:

| arm | pin runs red |
|---|---|
| HEAD's glob of `/tmp` | **5 of 10** |
| the narrowed arm | **0 of 10** |

Launching the two binaries *together* instead reds neither (0 of 10 both
ways): the sibling's home is then cut in its own TestMain, before `started` is
taken. That is why the live failure was intermittent and why it took a seat
holding the other slot to produce one.

Scripts are the bead's; they plant, run and restore under a trap, and the
tree was read back clean after each (`git status --porcelain`).

## Verified

`gofmt -l` clean, `go vet ./internal/posse/` clean, the three temp-home pins
green under no tag and under `posse_arm2` and `posse_arm3` (the file is
untagged, so it builds in all three arms), `go run ./cmd/checkorphans` clean
after the backgrounded loops, `make tree-check` green.

Nothing is left open here: the arm's whole subject is a process this test
starts, and a grandchild inherits the `TMPDIR` the child was handed.
