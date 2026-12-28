# A live pid is not a fixture until it is an identity (ranger-base-fwkrl)

`TestQABoxPlatformReadsAnswerForRealPidsOnThisBox`'s narrowing arm
(internal/posse/boxloops_qa_test.go, arm 1) reds when the live process it
picked as its fixture exits under the three reads it makes of it. One red was
MEASURED 2026-12-28 inside a 258.955s arm-1 run: pid 1155557, comm `bwrap`,
another seat's cage, and BOTH directions of the arm reported over one pid —

```
pid 1155557 (comm "bwrap") was counted against a reading about /nowhere/qa-decoy-progra
pid 1155557 is ours, its exe is refused and its comm "bwrap" names the very
  binary the reading is about, and it was NOT counted
```

— which is a pair the narrowing cannot produce. A pid with no `/proc` entry is
unowned, so `boxRefusalWorthReporting` excludes it in BOTH directions; one far
enough into its exit that `comm` has gone is counted in both. Only a death
between the two calls gives one of each, and the cost of it lands on whoever
runs the next suite.

Box, for every reading below: Linux 7.2.15-1-omarchy, go1.27.3, 16 cores, uid
1001, tree at f1d1a54a, loadavg 4.5-12 with one sibling seat holding one suite
slot.

## Why that fixture and not a better one

The arm pins the three platform reads `boxProbe` otherwise substitutes
(`boxPidOwned`, `boxCommOf`, `boxHomeOf`), so its fixture must be a process
**of this account whose `/proc/<pid>/exe` is refused** — and a test cannot
make one. A child it forks is readable; the refused set is the permanently
non-dumpable four (`systemd`, `(sd-pam)`, `sshd-session`, `gpg-agent`) plus,
on a busy box, another seat's `bwrap`. So "own the fixture", which is what the
`boxHomeOf` arm below it does with a `sleep` child, is not available here, and
the first-match search over `/proc` picks a transient cage as readily as
anything: `os.ReadDir` sorts the names as strings, so `1155557` precedes
`1432`.

## The fix: hold the fixture by identity, collect then report

A pid names a slot, not a process. The arm now carries, for each candidate,
the pair (owner of `/proc/<pid>`, mtime of `/proc/<pid>`) — the mtime being
the start time the kernel records, which is watchimage.go's `procStarted`,
read directly here because that is a package var a pin may be driving. The
three reads are collected into `[]string` rather than reported, the identity
is re-read after them, and only an unchanged identity turns the collection
into `t.Error`s: a process cannot exit and come back, so a pid holding the
same process afterwards held it throughout. A fixture that moved is re-picked
from the rest of the list; a box where none holds still logs its way to green
exactly as a box with no fixture does.

The identity read asks none of the three functions under test —
ranger-base-zm03j's lesson, and the search's ownership test moved off
`boxPidOwned` onto its own `stat` in the same move.

## What the kernel answers (MEASURED 2026-12-28)

From a scratch in-package test, since deleted:

- 200 reads, 1ms apart, of a live `sleep` child: **0 moved** the identity. So
  the guard does not re-pick a fixture that is fine.
- after `Kill` + `Wait`: `ok=false`, `/proc/<pid>` gone. So it does re-pick
  for one that is not.
- as a **zombie** (child reaped by nobody, state `Z`): `ok=true`, comm still
  `sleep`, identity unchanged. That is the right answer rather than a gap — a
  zombie's `/proc` dir is still ours and its comm still reads, so the
  narrowing answers correctly in both directions for it and there is nothing
  to guard against.

## Mutation grading

Each applied alone, subject otherwise untouched, graded against the whole
`^TestQABox|^TestLiveBox|^TestQATheVerbsBoxLine` filter — the three mutants
the arm's own comment names, which is the Done condition, plus the two runs
that say the guard is wired and not merely written.

| mutant | verdict |
|---|---|
| baseline | GREEN |
| `boxPidOwned` returns true without asking the uid | RED (the pid-1 arm) |
| `boxCommOf` answers `("", false)` always | RED (both narrowing errors) |
| `boxHomeOf`'s own fence deleted | RED |
| fault A: the decoy call asks about the fixture's own comm | RED (so a real problem is still reported) |
| fault A + the guard re-reading a pid that is gone | GREEN, 2 candidates tried, 2 drop logs, 1 problem dropped per candidate |

The last row is the fix itself: an injected failure that the arm reports when
the fixture holds, and drops with a log when it does not. The arm ran 10/10
green unmutated.

## Not closed here

- The arm still cannot own its fixture, because nothing a Go test can start
  is non-dumpable; it holds a borrowed one instead. If `prctl(PR_SET_DUMPABLE,
  0)` ever becomes reachable from a child of the test, a fixture the test
  controls is strictly better than a fixture it merely verifies.
