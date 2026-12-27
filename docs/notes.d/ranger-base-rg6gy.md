## One launcher-worktree substrate, and its roots refused as a seat grant (ranger-base-rg6gy)

2026-12-27. A *launcher tree* is a linked worktree of a repo that the
launcher makes, reads and removes, and that no seat writes: a run directory
under one of posse's own state roots, a detached worktree inside it, and the
removal of both by every path. ADR 0088's landed check has had exactly that
shape since it landed — `MkdirTemp` under `<state>/landed-check`, `worktree
add --detach` at the tip it judges, `worktree remove --force` in a defer —
and it is the shape a second caller needs, for the reason the design bead
(ranger-base-cfg3o) gives: a step whose input and output must be values posse
holds cannot read either of them out of a directory the seat it is judging
can write.

So this slice makes the lifecycle one substrate (`internal/posse/
launchertree.go`), with the root a parameter and the landed check as its
first caller, and closes the two things that are true of such a tree whoever
cuts it: a seat must not be granted write anywhere near one, and a pass that
walks a repo's worktrees must not mistake one for a session's.

### The substrate

`launcherTree` is `{Repo, Run, Path}`. `newLauncherRun(repo, root)` makes
`<root>/run-*` and hands back the tree it will hold plus a `done` that
removes the worktree and then the directory; `(*launcherTree).add(sha)` is
the detached `worktree add`; `launcherTreeIn(repo, run)` is the one place
`<run>/tree` is spelled, so fixtures and `wallcheck.go` take the path from
the layout instead of joining the name again.

**It is two calls and not one, deliberately.** The landed check cannot make
both at one point: its two failures are *reported* differently — a run dir it
cannot make is a warning and no verdict, a worktree it cannot add is the
"not judged" verdict, which is counted and recorded — and ADR 0088 D6.2's
wall is timed from between them. A caller with nothing to do in between can
make the two calls back to back.

### A launcher tree says what it is

`newLauncherRun` writes a marker file in the RUN dir — never in the tree,
because a file inside the tree is a file the landed check's own subject (the
tree's bytes) does not have. `isLauncherTree(path)` answers off that marker.

Positive evidence and not a path rule, and the reason is where the readers
are: the passes that walk `git worktree list` have no `*App`, so they cannot
compose a state root, and a rule keyed on a path's shape ("a `tree` inside a
`run-*`") would answer for any directory somebody spelled that way. What it
cannot do, stated: an uncaged process at this uid can plant the marker beside
a session tree of its own and have that tree skipped by the landing sweep —
which costs it its own work, reaches nothing of anyone else's, and is the
population that can write `refs/heads/main` directly anyway. No rendered wall
grants the parent of a session tree, so a walled seat cannot plant one at
all.

### The refusal, and the one place it differs from ADR 0100 D2(a)'s

`refuseLauncherTreeGrant` refuses a render outright when any write grant
overlaps a launcher-tree root in either direction — at or above one, or
inside one. Two rules and not one, as ADR 0100 D2(a)'s two directions are: a
grant at or above a root hands the seat a COMPONENT of the next landing's
tree path, so it renames `run-7` and the launcher's own `worktree add` lands
where the seat prepared, with no race to win; a grant inside one hands it the
bytes a check is reading, or the index a replay is committing, while the step
runs.

**It is asked at the SEAT renders and not inside `BwrapArgs`**, which is
where ADR 0100 D2(a)'s own refusal sits. MEASURED 2026-12-27, over the
production shape (an `*App` with a state dir, a run dir under the
landed-check root): of the landed-check judge's two write grants, the run dir
answers *inside the root* TRUE and the tree's own git dir —
`<repo>/.git/worktrees/<name>`, outside the state dir entirely — answers both
directions FALSE. The judge and the wall venue come through `BwrapArgs` like
the seat's render, so a rule asked of every render refuses the render it
exists to protect: the judge would record "not judged" on every landing (ADR
0088 D3). `bwrapRender` and `renderSeatbeltInto` call one function instead,
so the two mechanisms cannot answer differently about one directory, and
`TestQALauncherTreeTheJudgesOwnRunDirIsStillGranted` keeps the asymmetry
measured rather than remembered — it asserts both that the rule *would*
refuse the judge's own grant set and that the judge's cage still renders.

**On the DECLARED write set, not the final one**, which is the gate beside it
(`claudePrivateStateGate`) and its reason in the same words. MEASURED
2026-12-27: with the call below D23's `bwrapBindExisting`, a `writable:`
extra naming the landing root itself rendered clean — a grant for a path that
is not there yet is either dropped by D23 or created by the prep and bound
read-write, and the extra that names a root no run dir has been cut under yet
is exactly the one a PID would carry.

**Except for the one grant that cannot be refused: the session's own working
directory, and anything inside it.** The operator says where a seat works,
and a posse home that lives INSIDE that directory is a shape this tree
supports and fixtures — `sbNewFixture`, whose home is a link into the
session's own repo — so refusing it would refuse the very render that prints
ADR 0015 §2's carve-out verdict for that case. It is answered where that
record answers every other posse-owned path under such a cwd: an
unconditional deny in `SeatbeltCarveOut`, beside `state/gates` and
`state/hooks`, which the rename seal over the state dir already covers, and
which `posse gates` prints. MEASURED 2026-12-27 over that fixture, before the
deny: of `state/`, only `gates` and `hooks` were denied, and every other
member — the launcher roots among them — was write-granted to that seat. The
rest of what that reading found under such a cwd is not this bead's and is
filed; its id is at the foot of this page.

The venue found this, not a reading: `make tmpdir-check` unfiltered red
`TestQAGatesPrintsTheCarveOutUnderTheSet`, because on a box whose fixtures
live under `/tmp` the stand-down below hides the whole rule and only the
off-`/tmp` venue runs it (ADR 0098 D5.2's "anything new of that shape").

**It stands down where the root is itself inside a blanket temp grant**,
which is `landedCheckTmp`'s and `bwrapSeatTmp`'s stand-down read one class
over: `/tmp`, `/private/tmp` and `$TMPDIR` are granted write by every
rendered profile whatever the PID says (`seatbeltTempGrants`, the production
list and not a second copy of it), so on a box whose posse home is inside one
there is nothing this refusal could usefully take away. No production launch
is that shape and most of this package's fixtures are — which is why the pins
put their state dir under `wallUngrantedDir`, and why the stand-down has a
positive arm of its own over `wallStandDownDir`.

### The enumerator census

Every reader of a repo's worktrees, and what it does with a launcher tree:

| reader | verdict |
|---|---|
| `seatAdmins` / `orphanedSeatStores` / `importAllSeatStores` (`seatimport.go`) | skips it already, by positive evidence: a store has to BE there (`seatStoreAt`), and nothing writes one in a launcher tree's admin dir. Pinned by fixture, with a control that the pass really met the directory. |
| `SessionTreesIn` (`worktree.go`) | **claimed it** — fixed here. |
| `pruneWorktrees` → `git worktree prune` | correct as it stands: it takes the admin record of a tree that is GONE, which is what `done` has already removed the tree for. |
| `claudeMainRepoOf` (`trust.go`) | not an enumerator: it walks the pointer chain of ONE root, the launch cwd, and a launcher tree is never that. |
| `vulnPrivateOwnBead` (`vulnprivate.go`) | not an enumerator: it reads the committing dir. A commit made in a launcher tree derives `posse/tree` and gets no exemption, which is the right answer. |
| `worktree_of` (`scripts/park-carriers.sh`) | matches `branch refs/heads/<want>`; a launcher tree is detached, so it never matches. |

`SessionTreesIn` is the one that had to change, and the reason is ADR
0088's trees have transited `<common>/worktrees/` since it landed. A launcher
tree is detached, and the detached arm of that function recovers a session
name from the tree's own DIRECTORY (ranger-base-t4f1) — which for a launcher
tree is `tree`. MEASURED 2026-12-27, before the skip: in a repo carrying a
branch `posse/tree`, a live landed-check tree was claimed as a session tree
and reported "nothing unlanded" — a tree `posse worktrees` lists and the
retire sweep offers to remove while the check is reading it. It is skipped by
the marker now, and the pin keeps the mutant: with the marker removed the
claim comes back, which is what says the marker is doing the work and not the
fixture's shape.

### Not closed here

- ranger-base-mznb1
- ranger-base-lfkuk
- the venue change itself is the first of those, and the rest of what the
  carve-out reading above found under such a cwd is the second. This slice is
  the substrate, the refusal beside it and the deny under it, and it moves no
  step into a launcher tree.
