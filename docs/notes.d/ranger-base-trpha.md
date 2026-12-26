# The eighth delegated `posse upgrade`: the first one verified by driving the fix, and the first overlapped reading since lznlx (ranger-base-trpha)

MEASURED 2026-12-26, 19:02:23Z to 19:25:56Z (14:02-14:25 EST), this box
(Linux 7.2.15, go 1.27.3, git 2.56.0). Range `dcac80c4..d7cbe23e`, 4 commits.
Exit 0, gate `unchanged`, nothing refused and nothing rolled back.

This bead asked for something no install bead in this chain has asked for
before: not "its suite passed green at the target" but **verify by
BEHAVIOUR** — drive ranger-base-jkbol's own reproduction against the
installed binary and show the landing is refused. That is the part of this
fragment worth keeping; the wall table is the usual bookkeeping.

## The behavioural verification, with its controls

The harness builds a scratch repo with its own `RHQ_HOME` (so the launcher
lock is NOT the live instance's), its own `BEADS_DIR` and no persona, puts
two commits on a `posse/<name>` branch, records
`branch.<branch>.posseBead`, optionally steps the worktree's HEAD back one
commit with plain git, and runs `posse worktrees --dir <scratch> --land`.
Four arms, each run against both binaries — `~/.local/bin/posse.prev`
(0.5.3+dcac80c4, the hole) and `~/.local/bin/posse` (0.5.3+d7cbe23e).

| arm | shape | pre-fix dcac80c4 | post-fix d7cbe23e |
|---|---|---|---|
| detached-cred | tip adds an assigned-secret-shaped line, tree HEAD one commit back | **LANDED**, and the line is on main | **REFUSED** (credential), line not on main |
| detached-beadless | tip's last commit names no bead, tree HEAD one commit back | **LANDED** | **REFUSED** (beadless), naming the sha |
| onbranch-cred | the same line, tree HEAD ON the tip | refused | refused |
| detached-clean | tree HEAD one commit back, nothing any gate objects to | landed | landed |

The two controls are what make the first two rows a reading rather than an
assertion. `onbranch-cred` refused on BOTH binaries, so the pre-fix landing
was never a table that failed to match — the shape was matched perfectly
well, by a gate that was reading the wrong commit. `detached-clean` landed on
BOTH, so the fix did not buy its refusals by refusing every detached tree:
`reaches(t.Branch, head)` is the threshold, and a HEAD the branch still
reaches is ordinary work. Pre-fix, `main...<tree HEAD>` added zero matching
lines while `main...<tip>` added one, which is the whole mechanism in two
numbers the harness prints before each land.

Both post-fix refusals are the content gates' own sentences — the credential
one naming the shape and the file and deliberately not the bytes, the
beadless one naming the sha and deliberately not the subject — so what the
fix did is let those gates see the commit the merge takes, not add a new
refusal on top of them.

**The third shape was not driven and this is the record that it was not.** The
constitution half of the same bypass needs a constitution key path, which
comes from config, and a scratch `RHQ_HOME` has none; driving it would have
meant pointing the harness at the live instance's config, which is a landing
gate reading real paths from a seat that should not be arranging that. The
fix resolves the tip ONCE and threads it to all three content gates plus the
count, `parkedLanding`, `landingGateReason` and `alreadyOnBase`, so two of
three driven is two of three readers of one value — and jkbol's own pin
(`TestQALandingGatesReadTheBranchTipAndNotTheTreesHead`) covers all three at
the target, which the suite ran green here. Saying "verified by behaviour"
about the two arms that ran, and nothing about the third, is the honest split.

The harness is `jkbol-repro.sh`, kept in this seat's scratchpad rather than
committed: it writes an assigned-secret-shaped fixture, and a tracked copy of
that would be a file every credential gate in this tree has to be taught to
except.

## The readings

| phase | this run | cm5ts | jgq56 | lznlx | i9fq8 | 76esp |
|---|---|---|---|---|---|---|
| suite-slot queue, arm 1 | 0s | 0s | 0s | 0s | — | 10s |
| other slot held during the arms | **yes (proven)** | unproven | no (proven) | yes | — | — |
| arm 1 · internal/posse | 270.7s | 246.9s | 256.6s | 266.1s | 232.7s | 244.9s |
| arm 1 · internal/treepins | **346.3s** | 299.9s | 300.1s | 304.8s | 172.9s | 156.9s |
| arm 1 · cmd/posse | 139.5s | 116.5s | 116.1s | 121.9s | 122.3s | 139.1s |
| arm 1 · cmd/coldexec | 1.8s | 2.0s | 1.8s | 1.8s | 1.8s | 1.8s |
| arm 1 · cmd/testparallel | 0.2s | 0.2s | 0.2s | 0.2s | 0.3s | 0.2s |
| arm 2 (`-tags posse_arm2`) | 84.8s | 64.9s | 65.6s | 67.6s | 66.3s | 62.6s |
| arm 3 (`-tags posse_arm3`) | 124.7s | 125.0s | 114.1s | 119.4s | 172.6s | 103.7s |
| silent-revert audit | 3054 commits, 0 untriaged | 3050, 0 | 3047, 0 | 3043, 0 | 2817, 0 | 2800, 0 |
| wall | **1413.5s** | 1285.0s | 1280.1s | 1317.0s | 1111s | 1017s |
| `internal/treepins` test funcs at the target | 611 | 610 | 610 | 610 | 551 | 551 |

Loadavg 2.67 at launch; both slots read free seconds before it.

## The slot reading: overlapped, and provably so

This is the opposite of jgq56's and the stamps say so outright rather than by
absence. `~/.cache/posse/suite-slot.2.lock` was taken at **18:45:36Z** by one
sibling seat, and re-taken at **19:14:58Z** by another — both inside this
run's 19:02:23-19:25:56Z window, both `go test -timeout 25m ./...`, so slot 2
carried a sibling full suite across essentially the whole test phase. Slot 1
was mine: all three arms printed `suite-lock: slot 1 of 2` with no waiting
line, which is 0s of queue and also says slot 1 was free at each arm's
arrival; the stamp there was overwritten at 19:24:50Z, the instant arm 3
released it.

So **every arm of this run ran beside another seat's full suite**, and every
arm reads long: +23.8s on internal/posse, +23.0s on cmd/posse, +19.9s on arm
2, +46.4s on treepins, with arm 3 the one exception at -0.3s. The wall is
1413.5s against cm5ts's 1285.0s on the same box an hour and a half earlier —
**+128.5s, +10.0%**.

## What this run does NOT settle about treepins

`internal/treepins` went 610 to 611 test functions in this range (the new PID
census in `seatidentitypids_qa_test.go`, from ranger-base-n4wt8) and its wall
went 299.9s to 346.3s, +46.4s. Two candidate causes and this run separated
neither:

1. the sibling suite in slot 2, which the stamps prove was there, and which
   jgq56 priced at about 1.6% for this package — call it 5s, not 46s; and
2. the one new pin, whose class (`make pid-check`) the Makefile door list
   prices at ~10s.

5 + 10 does not make 46, so something is unaccounted for and this bead is not
the venue: ranger-base-ir5rx, filed off jgq56's open question, landed in
`~/src/posse` DURING this install under the title "the +80% is two tests and
one arm, and the price table that hid it". Read that rather than re-deriving
it here. What this fragment adds to the chain is one more row and the
honest label on it: **overlapped, and the only one in the chain proven
overlapped from the stamps rather than from a `--status` sample.**

## The price to quote

**~21 minutes on a quiet box, ~23.5 minutes beside one sibling full suite.**
cm5ts and jgq56 agreed at 1285.0s and 1280.1s with the other slot free or
near-free; this run is 1413.5s with it provably occupied throughout. lznlx's
1317.0s sits between them and was also overlapped. That is now three
overlapped readings (1317.0s, 1413.5s, and lznlx's) against two unoverlapped
(1280.1s, 1285.0s), and the overlap premium across them is 3-10% — which
revises jgq56's "price this verb at ~21 min whether or not another suite is
in the slots" to "~21 min alone, and add up to two minutes when it is not".
The package's own growth is still the bigger term, as jgq56 established.

## Pre-flight, four arms, all clean and all predicted correctly

Under a minute before a twenty-three minute run, which is the fifth time this
chain has said so.

- **Crossing (ADR 0092 D4):** `git log dcac80c4..origin/main --
  internal/posse/upgradeverify.go` empty, so the verify key sets cannot have
  moved and nothing needed comparing. ranger-base-78k0w's cheaper first move,
  for the second install running.
- **Gate word (ADR 0092 D5):** no commit in the range touches
  `scripts/bd-argv-gate.sh` or `scripts/bd-argv-gate.py`, and both files'
  sha256 at `origin/main` were byte-identical to the installed copies under
  `~/.config/posse/gate` before the run. `unchanged` predicted, `unchanged`
  printed, nothing written — the sixth consecutive time, and D5's other three
  words have still never run in anger.
- **Suite slots:** both free at the read, which is a sample and was promptly
  falsified by the stamps above. The stamps are the reading; `--status` is
  the headline.
- **Loops:** both pidfiles read 0.5.3+dcac80c4 on inode 54:34254420 before
  the run, which is what made the post-run staleness ordinary rather than
  drift.

The D4 verify read 12 status conditions before and 13 after, 0 unreadable
stores either side, gates 11 personas and 36 not-held rows unchanged,
render-probe 0 both sides. The one added condition is the D6 dispatch-
staleness row this install itself created. `verify-gate-freshness` holds on
all three arms; `verify-hook-freshness` reads `fresh — 4 repo(s)`;
`go run ./cmd/checkorphans` clean after the backgrounded run.

## The exit status, captured

cm5ts closed jgq56's residual by prescribing

```
nohup sh -c 'posse upgrade; echo "exit $?"' >> "$L" 2>&1 &
```

and this run used it with `POSSE_KEEP=ranger-base-trpha` added inside the
`-c` body, so the marker is in the backgrounding shell's argv where the load
guard can read it and the verb inherits it too. The log's last line is
`exit 0`. Both halves held: no leak, and an exit status on the record.

## The dispatch loops: both stale by exactly this install

The verb's D6 reading, box-wide: **2 dispatch loops, 2 on the image the
rename replaced** — `~/homes/ranger` pid 307827 and `~/homes/weller` pid
307860, both STALE, both on inode 54:34254420 — the image cm5ts's install
wrote, not the 54:34108102 that bead's loops were holding — both
`0.5.3+dcac80c4`. Both had restarted at 18:25:17Z, after cm5ts's install and
before this one, so they entered this install on `dcac80c4` and are behind by
exactly one install — the ordinary post-install state, as cm5ts recorded for
its own pair, and nothing anyone has to chase.

`~/.local/bin/posse` is inode 54:34524535 now and `posse.prev` is 54:12547206,
so neither path names the image the loops hold: the D6 reading has to come
from `/proc/<pid>/exe` and is the verb's to make, not the seat's.

Restarting a live dispatcher is the coordinator's or the operator's (ADR 0092
D6, guardrail 3) and relaunching seats is the coordinating persona's, so this
install left both exactly as it found them and said so on the bead. The two
"other processes on this binary are not dispatch loops" rows (pids 3712434,
3757795) are ranger-base-is1qp's reading working as intended.

## What this install opened

`~/src/posse`'s `main` moved past `origin/main` during the run — `posse
status` read "2 commit(s) behind main" immediately afterwards, one of them
ranger-base-ir5rx's landing above. That is the next install request's
business and not this bead's; the verb installs only what the coordinator has
pushed, which at launch was `d7cbe23e`, and it refused nothing because
nothing asked it to.

## Handed off

The ADR 0092 D5 security re-verify bead, naming this range and every
`security`/`vuln-private` bead id in it by bare id and nothing else:
**ranger-base-x5fyb** (`-l security`, assigned to the security persona,
`discovered-from: ranger-base-trpha`, edge confirmed by `bd dep list`).
