# The seventh delegated `posse upgrade`: the wall number reproduces, and the treepins step is confirmed to be the package (ranger-base-cm5ts)

MEASURED 2026-12-26, 13:03:05 to 13:24:30 EST (America/New_York), this box.
Range `e72fa82..dcac80c`, 3 commits. Exit 0, gate `unchanged`, nothing refused
and nothing owed the operator.

This bead was filed as a *batch* — its own title range was one ADR-only commit,
and the description argued it was cheaper to wait than to spend ~21 minutes of
box putting a document on disk that `~/src/posse` already had. Two more commits
landed before the seat opened, one of them launcher code
(`internal/posse/beadland.go`, `internal/posse/worktree.go`), so the condition
the description named was met and the install ran over the superset —
ranger-base-jnf2z's "two beads whose ranges overlap: run the superset once",
with this title's range as the floor, exactly as written.

## The readings

| phase | this run | jgq56 | lznlx | i9fq8 | 76esp | jnf2z |
|---|---|---|---|---|---|---|
| suite-slot queue, arm 1 | 0s | 0s | 0s | — | 10s | 146s |
| other slot held during arm 1 | unproven (see below) | **no (proven)** | yes | — | — | — |
| arm 1 · internal/posse | 246.9s | 256.6s | 266.1s | 232.7s | 244.9s | 214.0s |
| arm 1 · internal/treepins | **299.9s** | **300.1s** | 304.8s | 172.9s | 156.9s | 154.5s |
| arm 1 · cmd/posse | 116.5s | 116.1s | 121.9s | 122.3s | 139.1s | 119.1s |
| arm 1 · cmd/coldexec | 2.0s | 1.8s | 1.8s | 1.8s | 1.8s | 2.0s |
| arm 1 · cmd/testparallel | 0.2s | 0.2s | 0.2s | 0.3s | 0.2s | 0.2s |
| arm 2 (`-tags posse_arm2`) | 64.9s | 65.6s | 67.6s | 66.3s | 62.6s | 81.5s |
| arm 3 (`-tags posse_arm3`) | 125.0s | 114.1s | 119.4s | 172.6s | 103.7s | 119.1s |
| silent-revert audit | 3050 commits, 0 untriaged | 3047, 0 | 3043, 0 | 2817, 0 | 2800, 0 | 2798, 0 |
| wall | **1285.0s** | 1280.1s | 1317.0s | 1111s | 1017s | 1148s |
| `internal/treepins` test funcs at the target | 610 | 610 | 610 | 551 | 551 | 551 |

Loadavg 1.32 at launch, both slots free by `scripts/suite-lock.sh --status`.

## What this run can and cannot prove about the slots

Weaker than jgq56's, and worth saying so rather than inheriting its adjective.

**Proven:** all three arms printed `suite-lock: slot 1 of 2` with no waiting
line, so each took slot 1 on arrival — and a held slot 1 sends the next arm to
slot 2, so slot 1 was free at every arm's start. `--status` read both slots free
at ~18:02:4xZ, seconds before launch.

**Not proven:** slot 2's occupancy *during* the test phase. jgq56 could prove its
window because a stamp from before its run was still sitting in
`suite-slot.2.lock`; here that stamp is gone, overwritten at **18:23:13Z** by a
sibling seat taking slot 2. 18:23:13Z is 13:23:13 EST — inside this run's window,
but 77s from its end and therefore *after* the last arm released, in the
`clean-build`/verify/epilogue phase, which takes no slot and runs no `go test`.
So no sibling suite overlapped this run's arms at the point a stamp can see, and
nothing survives to rule out one that took and released slot 2 between 18:03 and
18:23. The honest claim is "slot 1 free at each arm's start, and no overlap in
the final 77s that was not post-test"; jgq56 remains the quiet-box reading of
record, and this one is a second reading that happens to agree with it.

## The treepins step is the package size — a third reading at 610 settles it

ranger-base-lznlx read `internal/treepins` at 304.8s and charged the step to the
sibling suite its arm 1 overlapped. jgq56 read 300.1s with provably nothing in
the other slot and corrected the attribution to the package's own growth
(551 → 610 test functions over 18 commits, 2026-11-21 to 11-23). This run reads
**299.9s** at the same 610 — the count is byte-identical at `e72fa82f` and
`dcac80c4`, and `dcac80c4`'s 398 new test lines are in `internal/posse`, not here.

Three readings at 610: **299.9s, 300.1s, 304.8s** — a 1.6% spread across one
provably-unoverlapped run, one overlapped run and this one. Against 154.5s,
156.9s and 172.9s at 551. The overlap buys ~1.6% at most; the package size buys
+127 to +145s. jgq56's correction holds on independent evidence, and the open
question it left is unchanged and still untaken: +10.7% of tests against +80% of
wall is not proportional, so something in those 18 landings is slower per test or
more serial. `go run ./cmd/testparallel ./internal/treepins` is still the next
read, and this bead did not take it either.

## The price to quote

**~21 minutes for a range of this size** — 1285.0s against jgq56's 1280.1s,
0.4% apart, on two runs a little over an hour apart with the same target-tree
size. That is now two readings rather than one, so the figure in jgq56's
"The price to quote" section stands without amendment.

## jgq56's exit-status residual is closed

jgq56 recorded that its run's exit status was lost: a plainly backgrounded
`posse upgrade` discards `$?` and the verb records none of its own. Its
prescription —

```
nohup sh -c 'posse upgrade; echo "exit $?"' >> "$L" 2>&1 &
```

— was used verbatim here and worked: the log's last line is `exit 0`, beside the
verb's own summary line. The residual is answered by a typing habit, not by a
change to the verb, so there is nothing to land; this paragraph is the record
that it was tried and held.

## The dispatch loops: both stale by exactly this install, and weller has caught up

The verb's D6 reading, box-wide: **2 dispatch loops, 2 on the image the rename
replaced** — `~/homes/ranger` pid 1410511 and `~/homes/weller` pid 2609155, both
STALE, **both on inode 54:34108102**.

That shared inode is the correction this bead owes its own description. This bead
was filed saying `~/homes/weller`'s loop was pid 1511 on inode 54:30932381
running 0.5.3+6a68c965, three installs behind and heading for four. Both halves
have moved: the pid is different and the inode is now *ranger's* inode. One image
cannot be two versions, and `~/homes/ranger`'s loop restarted itself at the end
of jgq56's install — so weller's restarted too, somewhere between that install
and this one, and both loops entered this install on `e72fa82f`. They are
therefore behind by **exactly this install**, which is the ordinary post-install
state and not a drift anyone has to chase. Nothing was escalated on weller's
behalf, and the "four installs behind" this fragment would otherwise have
recorded was never true.

Neither 54:34108102 nor the loops' image is either file on disk now
(`~/.local/bin/posse` is 54:34254420, `~/.local/bin/posse.prev` is 54:12547206,
the latter written 22s *after* the former): the verb leaves `posse.prev` as a
fresh copy rather than a rename of the image it replaced, so the loops hold an
unlinked inode that no path names. That is why the D6 reading has to come from
`/proc/<pid>/exe` and cannot be had by comparing paths — and a caged seat cannot
read that link itself (`readlink /proc/<pid>/exe` returned nothing here for
either pid), which is the verb's reading to make and not the seat's.

Restarting a live dispatcher is the coordinator's or the operator's
(ADR 0092 D6, guardrail 3), and relaunching seats is monica's, so an install on
top of this leaves that state exactly as it found it and says so on the bead.
Until a loop restarts, seats launched through it render the walls of the older
binary. The two "other processes on this binary are not dispatch loops" rows
(pids 3101620, 3757795) are ranger-base-is1qp's reading working as intended —
both were correctly excluded by their instance's own `dispatch-watch.pid`.

## Pre-flight, all clean and all predicted correctly

- **Crossing (ADR 0092 D4):** `internal/posse/upgradeverify.go` byte-untouched
  across `e72fa82f..dcac80c4`, and reads G1..G19 at both shas. Nothing tripped.
- **Gate word (ADR 0092 D5):** no commit in the range touches
  `scripts/bd-argv-gate.sh` or `scripts/bd-argv-gate.py`. Both files' sha256 at
  `origin/main` were byte-identical to the installed copies at
  `~/.config/posse/gate` before the run, so `unchanged` was predicted and
  `unchanged` is what the epilogue printed — nothing written.
- **Verify (ADR 0092 D4):** 13 status conditions before, 14 after, 0 unreadable
  stores either side; gates 11 personas and 36 not-held rows unchanged;
  render-probe 0 both sides. The verb ruled nothing newly red and the install
  stands. The one added condition is the D6 dispatch-staleness row this install
  itself created.
- **`verify-hook-freshness`:** `fresh — 4 repo(s)` match this binary's render,
  stamps agree with config.
- **`verify-gate-freshness`:** behaviour holds on all three arms against the
  installed gate.
- **Orphans:** `go run ./cmd/checkorphans` clean after the backgrounded run.

## Handed off

A security re-verify bead for hoover, naming this range and the
`security`/`vuln-private` bead ids inside it by bare id: ranger-base-xvwfh
(landed at `dcac80c4`), ranger-base-w8f5j and ranger-base-ydtaz (both cited by
commits in the range; ydtaz's own work landed inside the previous install's
range). Nothing else about any of the three is said here, per AGENTS.md.
