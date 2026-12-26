# The sixth delegated `posse upgrade`: the first reading with provably nothing else in the slots, and it takes the overlap back (ranger-base-jgq56)

MEASURED 2026-12-26, 12:03:35 to 12:24:55 EST (America/New_York), this box
(16 cores), backgrounded and waited on by pid per ADR 0092 D3. Target
`refs/remotes/origin/main`, so the verb with no argument.

```
posse upgrade                      # no args: the default origin/main target
  22c1d03 -> e72fa82 (4 commit(s)) · source ~/src/posse · target ~/.local/bin/posse
wall 1280.1s (21m20s) · installed and standing
upgraded 22c1d03..e72fa82 (4 commits) · gate unchanged ·
  rollback: install -m 0755 ~/.local/bin/posse.prev ~/.local/bin/posse
```

| phase | this run | lznlx | i9fq8 | 76esp | jnf2z |
|---|---|---|---|---|---|
| suite-slot queue, arm 1 | 0s | 0s | 0s | 10s | 146s |
| other slot held during arm 1 | **no (proven)** | yes | — | — | — |
| arm 1 · internal/posse | 256.6s | 266.1s | 232.7s | 244.9s | 214.0s |
| arm 1 · internal/treepins | **300.1s** | 304.8s | 172.9s | 156.9s | 154.5s |
| arm 1 · cmd/posse | 116.1s | 121.9s | 122.3s | 139.1s | 119.1s |
| arm 1 · cmd/coldexec | 1.8s | 1.8s | 1.8s | 1.8s | 2.0s |
| arm 1 · cmd/testparallel | 0.2s | 0.2s | 0.3s | 0.2s | 0.2s |
| arm 2 (`-tags posse_arm2`) | 65.6s | 67.6s | 66.3s | 62.6s | 81.5s |
| arm 3 (`-tags posse_arm3`) | 114.1s | 119.4s | 172.6s | 103.7s | 119.1s |
| silent-revert audit | 3047 commits, 0 untriaged | 3043, 0 | 2817, 0 | 2800, 0 | 2798, 0 |
| wall | **1280.1s** | 1317.0s | 1111s | 1017s | 1148s |
| `internal/treepins` test funcs at the target | 610 | 610 | 551 | 551 | 551 |

## The quiet-box reading, and how it is proven rather than assumed

Every earlier entry in this chain ends with the same disclaimer: "a genuinely
quiet-box reading of this verb remains unmeasured — both slots free AT LAUNCH has
never been both slots free THROUGHOUT." This one closes it, and the evidence is
not a sampled `--status` but a **stamp that did not move**.

`scripts/suite-lock.sh` writes the slot's stamp when a run takes the slot, and the
stamp is the last writer's, kept after release. All three of this run's arms
printed `suite-lock: slot 1 of 2` with no waiting line, so each took slot 1 on
arrival — which also means slot 1 was free at each arm's start, because a held
slot 1 sends the next arm to slot 2. And after the run,
`~/.cache/posse/suite-slot.2.lock` still read:

```
pid: 1823586
since: 2026-12-26T16:06:57Z
worktree: /tmp/posse-upgrade/posse-upgrade-run.1773910457/src
cmd: go test -timeout 25m ./...
```

16:06:57Z is 11:06:57 EST — inside ranger-base-lznlx's window (11:04:25-11:26:22)
and naming lznlx's own upgrade worktree, which is how we know whose it is: this
run's was `posse-upgrade-run.3827214179`, read off `--status` mid-run, and the
verb takes one box-wide flock so no third upgrade can be in the frame. Nothing
wrote that stamp between 16:06:57Z and now, so **nothing took slot 2 for this
run's whole 1280s**, arm 1 included. Loadavg was 1.10 at launch.

The one thing that reading cannot see is a run that could not OPEN the slot files
and went unserialized without stamping anything (AGENTS.md, the caged-seat case).
So the honest claim is "nothing else held a slot", not "nothing else ran" — and
the finding below does not rest on the difference.

**What it also tells us about lznlx's run, for free:** lznlx's arm 1 took
slot *2*, which is only possible if slot 1 was held — so that run really did
overlap a sibling suite, exactly as its fragment said. Two runs, one provably
alone and one provably overlapped, 37s apart at the wall.

## The treepins step is the package, not the overlap — lznlx's attribution is wrong

ranger-base-lznlx read `internal/treepins` at 304.8s against 154.5-172.9s in the
three runs before it, and charged the +132-150s to the sibling suite its arm 1
overlapped. This run, with provably nothing in the other slot, reads **300.1s** —
1.6% below lznlx's, and still +127 to +145s above every 551-func run. So the
overlap bought almost none of it. Correcting the two claims lznlx left:

- **The step is between the 65d90a5 tree and the 6a68c965 tree**, which is where
  this package's test-function count went 551 → 610. Not one landing: 18 commits
  over 2026-11-21 to 11-23 each added 1 to 8 pins
  (`ranger-base-rph5z` first, `ranger-base-thrn2` last). The two targets measured
  at 610 read 300.1s and 304.8s; the three at 551 read 154.5s, 156.9s and 172.9s.
  The count is the MARKER of the window and not a proven mechanism — +10.7% of
  tests against +80% of wall is not proportional, so something in those 18
  landings is slower per test or more serial, and nothing here says which.
  `go run ./cmd/testparallel ./internal/treepins` is the next read; this bead did
  not take it.
- **What a sibling suite inside the two slots actually costs this verb is about
  half a minute at the wall, not four minutes.** 1317.0s overlapped against
  1280.1s alone, with every arm within 2-5% of its twin. lznlx's four-minute
  figure was the treepins step misread as contention. The two-slot discipline
  still does not make the second suite free, but on this evidence it is close.

So the price to quote for a range of this size is **~21 minutes, whether or not
another suite is in the slots** — and the thing that moved it since 76esp's
~17 minutes is internal/treepins growing, not the box filling up.
`scripts/suite-lock.sh --status` before promising a time is still worth the four
seconds, and it now predicts a smaller correction than it used to.

## The install itself

Nothing refused it and nothing was owed the operator.

The pre-flight ran in under a minute and all four arms of it read clean:

- **Crossing (ADR 0092 D4):** `internal/posse/upgradeverify.go` is byte-untouched
  across 22c1d038..e72fa82f and grep of its `"G<n>"` keys reads G1..G19 at both
  shas, so no `posse status` row exists at the target that the installed judge
  cannot name. This is the two-read form ranger-base-78k0w prescribes plus one
  cheaper read — `git log <installed>..<target> -- internal/posse/upgradeverify.go`
  empty settles it before the key sets are compared at all.
- **Gate word (ADR 0092 D5):** no commit in the range touches
  `scripts/bd-argv-gate.sh` or `scripts/bd-argv-gate.py`, and both files at
  `~/.config/posse/gate` were already sha256-equal to e72fa82f's copies. Predicted
  `unchanged`; the run read `unchanged`, the **fifth** consecutive time, and
  `verify-gate-freshness`'s three behaviour arms are green against the installed
  gate. D5's `installed`/`refused`/`unknown` paths have still never run in anger.
- **`verify-hook-freshness`:** `fresh — 4 repo(s)`, stamps agree with config.

`posse status` went 12 conditions to 13 and the verb judged it stands. The gained
row is a **G9** — `ranger-base-ft2ke` became ready and assigned to monica during
the 21 minutes — so it is queue state and not the binary's doing. The G11 row the
install existed to clear is gone: the launcher line now reads
`0.5.3+e72fa82f is the tip of main in ~/src/posse`.

## The dispatch loops: one restarted itself, the other is two installs behind

The first install in this chain where ADR 0092 D6's "restart the loops" is not
owed for the ranger instance. `~/homes/ranger`'s loop **restarted itself at
17:24:51Z**, seconds before the verb's last line, and came up on the installed
image — `state/dispatch-watch.pid` reads inode `54:34108102`, `0.5.3+e72fa82f`,
matching `~/.local/bin/posse`. Seats relaunched through it render e72fa82f's
walls. (That loop's pid moved twice over the day — 3742018 at pre-flight, 1410511
after — so read the pidfile and `/proc/<pid>/exe`, never a pid carried over from
an earlier reading in the same bead.)

`~/homes/weller`'s loop, **pid 1511, is not**: inode `54:30932381`,
`0.5.3+6a68c965`, started 2026-12-24T17:20:39Z. That is two installs behind — not
the binary this install replaced but the one before it — so anything relaunched
through that loop renders walls older than lznlx's install, let alone this one.
Restarting a live dispatcher is the coordinator's or the operator's under
guardrail 3.

## Residual: this run's exit status was not captured, and the verb records none

ADR 0092's done-when is "`posse upgrade` exited 0". What this bead can show is the
verb's own success path — the D4 verify printing `✓ nothing the binary renders is
newly red — the install stands`, the final `upgraded …` line, the rollback command
printed and not run, and `posse version` reading `0.5.3+e72fa82f` — which is
strictly stronger evidence than an exit code about whether the install stands, and
strictly weaker about whether the process ended the way it meant to.

The gap is in the recipe, not the verb: `nohup posse upgrade >> $L 2>&1 &` loses
`$?` with the shell that backgrounded it, and nothing else keeps it.
`~/.cache/posse/upgrade.lock` is an ordinary pidfile — pid, start time, argv — and
is left behind unchanged on either outcome. The fix costs one clause, and the next
install in this chain should carry it:

```
nohup sh -c 'posse upgrade; echo "exit $?"' >> "$L" 2>&1 &
```

## Handed off

`internal/treepins` crossed the 300s line that `scripts/test-times.sh` prints a
paragraph about, and the growth measured here is the case that paragraph is for.
That is not this lane's to fix and it is not this install's blocker — filed as
ranger-base-ir5rx, `-l code -l debt`, with the readings above as its evidence.
