# A cockpit launches, so the box census had to be able to see one (ranger-base-21mxz)

2026-12-29. Item 2 of ranger-base-olxbv's fix: `posse upgrade`'s post-swap
box census named a stale dispatch loop and could not name a stale cockpit.

## What was wrong

`posse upgrade` renames one file, and rename(2) leaves every running process
on its old inode (ADR 0092 D3.5), so the verb prints a census of the processes
on this box still running the image it replaced. That census confirmed a
process as something that can LAUNCH through exactly one record — its own
`RHQ_HOME`'s `state/dispatch-watch.pid` — which is the right key for a
dispatch loop and was the whole of the set.

`posse cockpit` builds a `posse.NewDispatcher` in its own process and calls
`LaunchBead` on a 'd' keypress, so a seat it launches gets walls rendered by
the cockpit's image and not by the installed binary. It writes no
`dispatch-watch.pid`. So it was reported as "not a dispatch loop", in a clause
whose header read "they render no launch" — true of the key, false of the
process.

MEASURED 2026-12-29 (hoover, from the re-verify of this verb's own install):
pid 2278703, `posse cockpit`, started 2026-12-27 08:17:18, running a deleted
inode 36016247 (19152235 bytes) that is neither the installed binary nor
`posse.prev` — two installs behind, so it lacked every wall fix since,
including the Dec 27-28 carve-out and deny-leaf fixes. `kill -0` answered
EPERM, so it was alive. One keypress in that pane would have launched a seat
behind pre-install walls, and the report an operator reads after every install
said nothing about it.

## What identifies a launcher, given that argv is forbidden

The open question on the bead. ADR 0092 D8 and AGENTS.md ("Ending anything")
forbid an argv key, because every seat on this box runs byte-identical argv
from a different instance — and `posse cockpit` is the easiest argv in the
tree to match, which makes it the trap rather than the shortcut. `comm` is the
same key one field over. "Holds a Dispatcher" is a fact inside a process and
no reader outside it can see one.

So the process says so, in the direction D8 already established — the record
is a FILTER and never an enumerator. The pid comes from `/proc`; the census
stats the one path that pid's declared home would hold:

    a launcher on this binary = a process whose image came from the path
    being replaced, and which EITHER is its own RHQ_HOME's recorded dispatch
    loop OR left state/launchers/<pid>.launcher in that home naming itself,
    fenced on the kernel's start time for that pid.

No homes root, no config, nothing enumerated — the same properties D8 bought
for the first arm.

## The two halves of a pidfile, kept apart

A pidfile conflates "is it alive" with "is it the one I recorded", and its
truth decays on every exit path nobody wrote. The field's answer is to take
liveness from state the kernel ties to the process — `flock`'s release IS
death — and to check identity separately (ADR 0011 §1 after rangerhq-ct9/ppy9).

This census already has liveness from the kernel: `/proc/<pid>` is there,
never `kill -0`, because under `LANDLOCK_SCOPE_SIGNAL` a caged seat's signal 0
to a process it did not fork is EPERM whether that process is alive or dead.
So the record is asked the identity half alone, and a pidfile is the right
shape for it.

The identity is not the pid NUMBER. A cockpit killed with its pane never
removes its record, and the pid is then recyclable; the number alone would
confirm whatever took it. The record carries `/proc/<pid>/stat` field 22
verbatim, read through the one spelling this package already fences pid reuse
with (`procStartOf`, runtimesession.go), and the census compares it at the
portable chokepoint rather than in the platform reader — the reason
`boxHomeIsWellFormed` is checked twice.

A failed fence WITHHOLDS a confirmation and never drops a process: the
candidate stays on the reading carrying the reader's own reason, which is
exactly where such a process sat before this bead. So the new arm cannot make
the census silent about anything, which is the property the whole reading is
built to keep.

No pruner, deliberately. A leftover record is inert under the fence and is ~80
bytes, and deleting a shared record needs proof of death at delete time plus a
grace period for in-flight actors (ADR 0011 §2, after 9nso) — machinery whose
only payment here would be disk.

One file per pid and not one per home, which is the difference from
`dispatch-watch.pid`. That record is one per home because the invariant it
keeps is "at most one loop dispatching this queue". Nothing says there is at
most one cockpit; a single file would have the second overwrite the first and
leave a live launcher unnamed, which is this bead's own hole one layer in.

## What the line says now

The two kinds are separate clauses, never merged: a loop is confirmed by an
invariant another process keeps about it and its restart is the coordinator's
or the operator's (ADR 0092 D6); a cockpit is confirmed by a note it wrote
about itself and its restart is its pane owner's. Both clauses carry D6's
refusal — this is still a reader, and it restarts, signals and touches
nothing.

    dispatch (box): 2 dispatch loops on this box, 1 still on the image the
    rename replaced — … . 1 other launcher on this binary is not a dispatch
    loop and renders a launch of its own: "~/homes/ranger" pid 2278703
    (cockpit) STALE, runs inode 54:36016247 — a launch from it renders the old
    walls until it is restarted, and restarting a live one is its pane's
    owner's (ADR 0092 D6, guardrail 3). …

Two sentences in the old rendering had to change as well:

- **"no dispatch loop on this box runs `<path>` — nothing a rename of it left
  behind, and nothing it renders either."** That last clause is a claim about
  LAUNCHES, and a cockpit falsifies it while being no dispatch loop at all —
  the live arrangement above, read through the one branch where the sentence
  is worst, because the loop half is a clean all-clear.
- **"N other processes on this binary are not dispatch loops"**, whose own
  doc said they "render no launch". It is a negative claim about processes the
  census knows almost nothing about; it reads "nothing here says they render a
  launch" now, which is ADR 0013's unknown-is-not-no and is what the clause
  always meant.

`kind` travels the same route `RHQ_HOME` does (ranger-base-fugew F1) and gets
the same treatment — a CLOSED vocabulary rather than a byte set, because there
is one word rather than an open path grammar. A kind this binary does not know
still confirms the launcher, because refusing it would go silent about exactly
the process a mixed-image box has, and it renders as the reader's own phrase
with no text out of the record in it.

## Measured

- The live arrangement: pid 2278703 above, hoover's reading, 2026-12-29.
- **The line's byte ceiling moved**, because `boxRowsMaxBytes` is spent once
  per list and there are three lists now. MEASURED 2026-12-29 through the
  package's fixture seam, 64 peers each declaring a 256-byte home the fence
  admits: 908 bytes through the loop list, 1190 through the launcher list,
  1197 through the unattributed one, and **2115 with all three full** —
  against 1435 over two lists (ranger-base-m4w7d). The constant is unchanged;
  what grew is how many lists a reading can carry, and the pin asserts the
  sum. The measured box's own three-process reading is 1078 bytes with
  nothing dropped.
- **15 mutants, all caught**, run as a battery against the named filters:
  the cockpit not registering at all; the removal not deferred (which
  survived a loose "is there a `defer` after it" read — runCockpit has five
  of its own — and is caught now by the literal deferred call); the launcher
  arm never asked; the start-time fence dropped; an empty start time
  accepted; the record's own pid not checked against its path's; the clause
  never rendered; the no-loop branch claiming nothing renders; an unknown
  kind refused outright; the record's own text reaching the line; a loop that
  also left a record reported twice; the launcher list unbounded; a second
  start-time reading beside `procStartOf`; the FIFO fence dropped; and the
  remover ignoring whose record it is.
- Two of those were EQUIVALENT mutants when first run and the pins were
  sharpened rather than the mutants excused. The empty-start-time check is
  reachable only where the comparison after it would fail anyway, so the
  table now asserts the REASON each refusal gives and not only the verdict —
  the reason being the whole of what a reader of the line is given about why
  a process it can see was not confirmed. And `OtherLaunchers`' `!p.Loop` is
  unreachable through the filter (the launcher arm is asked only where the
  loop record did not name the pid), so it is pinned directly on the method
  over a hand-built reading: `BoxReading` and `BoxProc` are exported, and a
  process named in both clauses would be two restarts asked of two different
  people over one pid.

## Not closed here

- ranger-base-olxbv item 1 (the cockpit's own pre-launch guard) is that
  bead's, assigned elsewhere. This item makes the census name a cockpit whose
  image predates that guard, which is the case where the census line is the
  only signal.
- The planted-record residual ADR 0092 D8 states widens by one spelling: a
  same-uid process can plant a launcher record naming its own pid with its own
  real start time, and so present itself as a stale launcher. Same read-only
  nuisance, same uid boundary doing the work — and now a nuisance the fence
  cannot narrow at all, because a process can truthfully say when it started.
  Stated rather than fenced, for D8's reason.
- No pruner for the record directory, argued above. A crashed cockpit leaves
  ~80 inert bytes.
