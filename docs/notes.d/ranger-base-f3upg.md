# The thirteenth delegated `posse upgrade`: a replay fix driven through the binary, with the kept binary as its control (ranger-base-f3upg)

2026-12-28, every timestamp below UTC. Range `e3b9ff5b..1c7eb81a`, 16 commits,
exit 0, gate `unchanged`, installed and standing at `0.5.3+1c7eb81a`. Launched
04:43:12Z, last line 05:04:39Z. Nothing rolled back; `~/.local/bin/posse.prev`
holds `e3b9ff5b`.

One attempt. The install was pushed for two fixes the coordinator had landed
without filing the request at the time, and carried the rest of the 12-27/28
crew stack behind it.

## Pre-flight: six arms, under two minutes, and the one that was new

Five of the six are this chain's standing set and every one read clean:

| arm | reading |
|---|---|
| D4 crossing (`git log <installed>..<target> -- internal/posse/upgradeverify.go`) | empty — no key set moved, so x15fs's third step (build the target, ask its own `status`) is not owed |
| the judge's own partition | `G1..G20` plus the unnumbered row, and the crossing says the target's is the same |
| D5 gate word, predicted | `unchanged` — sha256 of both installed `~/.config/posse/gate/bd-argv-gate.{sh,py}` is byte-identical to the target's `scripts/` copies |
| suite slots at launch | slot 1 HELD since 04:29:45Z by a sibling seat, slot 2 free with a stamp from 02:30:01Z |
| fl9we's venue arm at the target, filtered, in a throwaway detached worktree | `ok 9.253s` |

The sixth is the one worth keeping. ranger-base-wenc2 refused two installs on
12-27 at a test that is **green under `-run` and red in a full arm**, so the
filtered venue arm fl9we taught cannot predict it and re-running it predicts
nothing either. What answers it is a read of the GRAPH, not of the suite:
`ranger-base-5ed71`, the fix for that red, is `e3b9ff5b` — the installed tip
itself — so the seam was already on the box and the target is a descendant of
it. **A blocker whose fix is the installed binary is a pre-flight arm that
costs one `bd show` and one `git log --grep`**, and it is the cheapest arm in
the set.

The G12 prediction, negative for the third install running: the range touches
`githookparity.go`, `wallrenderer.go`, `internal/rhq` and `hookfresh.go` in no
commit at all. `verify-hook-freshness` read `fresh — 4 repo(s)` before the run
and again in the epilogue, and no `install-hooks` ask is owed.

## Verified by behaviour: a landing-replay fix driven through a binary

The request asked that the replay fix's pin discriminate old from new. The pin
is a Go test, so what a BINARY can be asked is the same question one layer out,
and ADR 0104 D1's claim has a one-bit instrument sitting in the pin's own
fixture: the repo's `scripts/posse-land-check` is handed the tree to judge as
its cwd, so a check that logs its `$PWD` says which tree the landing was judged
in.

Harness (`f3upg-mznb1-repro.sh`, this session's scratchpad — the file is not
worth keeping, the shape is): scratch `RHQ_HOME`, `POSSE_HOME` and `BEADS_DIR`
so the launcher lock is not the live instance's, no `RHQ_PERSONA`; a scratch
repo on `main`; a session worktree on a `posse/s-1` branch with
`branch.posse/s-1.posseBead` set and a commit whose message names a bead, which
is what gets past the ranger-base-xvwfh landing guard; then `main` ships the
check and moves one commit on, so a fast-forward is impossible and the replay
arm is what answers. The check appends its `$PWD` and which of `a.txt`, `b.txt`,
`planted.txt` it can see, and — standing in for the seat, exactly once — writes
and commits `planted.txt` into the SESSION tree while the landing is being
judged.

Four arms, two binaries, same box, within the hour:

| arm | `posse.prev` `e3b9ff5b` | `posse` `1c7eb81a` |
|---|---|---|
| seat plants mid-landing: the cwd the check was handed | the SESSION tree, twice | `<StateDir>/landing/run-<n>/tree`, once |
| …what the check was handed | `ab`, then `b` — the replayed bytes in a tree the seat had just written | `ab` — the replayed bytes, in a tree the seat cannot reach |
| …what the base took | nothing: refused, *"the replay was reset and this attempt landed nothing"* | the replay — `a.txt`, and `planted.txt` appears nowhere in it |
| …what happened to the branch | back at the seat's tip, the undo ADR 0104 D4 deletes | kept where the seat put it, the CAS refusal reported: *"this pass discarded nothing"* |
| no plant at all (control) | lands clean, cwd the session tree | lands clean, cwd the landing tree |

The first reading was taken PRE-SWAP against the installed binary, per
ranger-base-fl9we — that column survives a refusal, and this chain has already
had one bead end with no "before" because it waited for `posse.prev`. The third
is the paired `posse.prev` control ranger-base-fl9we's attempt ten added, which
is what turns "it behaves now" into "it behaves now and did not then, same box,
same hour". **The fourth row is the one that keeps the other three honest**:
without a plant, BOTH binaries land the work cleanly and move the branch onto
the landed tip, so the fix did not buy its result by refusing landings — the
only thing that moved is which tree the verdict was about.

The second fix in the range is pin coverage: nine lines of doc comment and the
rest tests. There is nothing a binary renders to drive, so the claim on it is
`make test` green at the target and no more than that, which is
ranger-base-lznlx's rule about saying the honest thing rather than the
impressive one.

## The verify, and the row that flickered again

```
before: status 7 condition(s), 0 unreadable store(s) · gates 11 persona(s),
        36 not-held row(s), 0 non-zero exit(s) · render-probe 0
after:  status 7 condition(s), 0 unreadable store(s) · gates 11 persona(s),
        36 not-held row(s), 0 non-zero exit(s) · render-probe 0
✓ nothing the binary renders is newly red — the install stands
```

`posse status` read 7 LANE rows either side with the MEMBERSHIP changed: `G11`
gone, which is the install closing it, and in its place the carry-over row
saying the pulse feed has no listener. Minutes later the new binary read **6** —
the waiter came back. ranger-base-duy8f's rule answered it without touching the
class table: `posse.prev`, asked in the same minute, did not render the row
either, the string is present in both binaries (`strings | grep -c` reads 1 on
each) and `git log <range> -S` on the sentence is empty. Shop state, by
measurement. Fourth install running where counting rows would have called a good
install a regression — and the second running for THIS row.

## The wall: the quiet end of the band, with arm 1 provably overlapped

1287s end to end, **no queue at all** — no arm printed a waiting line.

| arm | package | this run | attempt ten (clean) | x15fs (contended) |
|---|---|---|---|---|
| 1 | `internal/posse` | 247.8s | 274.1s | 320.3s |
| 1 | `internal/treepins` | 120.1s | 120.5s | 183.6s |
| 1 | `cmd/posse` | 118.4s | 138.2s | 231.4s |
| 2 | `internal/posse` | 69.8s | 67.7s | 90.6s |
| 3 | `internal/posse` | 117.4s | 113.5s | 147.6s |

The slot stamps place the contention precisely, which is ranger-base-jgq56's
trick used in both directions in one run: **arm 1 took slot 2**, so slot 1 was
held by the sibling seat when it started — overlapped, and it still came in 26s
UNDER attempt ten's unoverlapped reading. Arms 2 and 3 then both took **slot 1
of 2**, so that holder had gone by 04:56Z. Afterwards both stamps name the
verb's own worktree (slot 2 at 04:45:21Z, slot 1 at 05:00:41Z), which is the
other half of the proof: nothing else re-took either slot inside the window.

So the standing price holds and the overlap term keeps shrinking: **~21 minutes,
and one sibling arm-2 suite inside the window cost this run nothing measurable**.
`cmd/posse`, the package x15fs saw move +67%, is back at attempt ten's figure;
`internal/treepins` is flat at 120s for the second install running, two installs
after ranger-base-a3ntx's sweep. Do not re-quote any single arm here as a band —
this is one clean reading beside one contended one.

## The second half, which is the coordinator's

Both dispatch loops are stale by exactly this install and neither restarted
itself: `~/homes/ranger` pid 1259666 and, in the second instance's home, pid
1259664, both started 2026-12-27T21:55:57Z, both still on `0.5.3+e3b9ff5b` at
inode `54:40696216` against an installed `54:41826351` — read at the END from
each instance's own `state/dispatch-watch.pid` and confirmed through
`/proc/<pid>/exe`, because ranger-base-duy8f measured the epilogue's own reading
to be correct-when-printed and routinely obsolete. Two further processes run the
replaced image and are not loops, which the epilogue names.

Restarting a live dispatcher and re-stamping hooks are the operator's or the
coordinator's (guardrail 3, ADR 0092 D6); the request said so itself and the
verb prints the sentence rather than acting on it. The order is
ranger-base-rrgnc's measurement: restart the loops, THEN relaunch seats, then
read the check on a seat whose launch header names `1c7eb81a`.

The second instance is named here by ROLE and not by its name, per
ranger-base-x15fs: this tree is public, that name lives in instance config, and
no door in this tree reads it — the discipline is yours at typing time.

## Not closed here

- ranger-base-d0vap
