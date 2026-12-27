# ranger-base-vd9w9 — the seat census keyed on a number the kernel hands back

The wall-watch backstop (ADR 0qpsw D3) identifies "the seat" a record is
about by the **inode number** of its mount namespace, and the kernel frees
that number when the namespace is destroyed and gives it straight to the next
namespace that asks. So a record left behind by a seat whose watcher died —
which is the one shape the backstop exists for — names, by that number,
whatever seat took it next. The tick then read the record's walls against a
stranger's mount table, found them absent, SIGKILLed that stranger and filed
a P1 `security` bead saying a wall had come off. Found by laurie while
verifying ranger-base-r3hkp; the end-to-end reproduction and the premise are
that bead's.

`wallWatchProcProbe.Kill` censuses with `bwrapPid = 0` on purpose (a bwrap
pid read from a dead watcher's record may itself be recycled), so the
namespace was the *whole* key. `LeaderParent`'s docstring asserted the
opposite as a fact — *"what the pair cannot do is read a live stranger as
this seat's leader, because the namespace check is positive evidence about
THIS pid and a recycled one is in another namespace"* — and that other
namespace is exactly the one holding the freed number.

## MEASURED 2026-12-27, this box (Linux 7.2.15-1-omarchy, bubblewrap 0.13.1, go1.27.3)

**The premise, re-measured for the id.** 40 bwrap namespaces, created and
destroyed one at a time, each read for both identities:

```
40 namespaces: 5 distinct inodes, 40 distinct ids
  inode 4026532989 reused 19 times
  inode 4026532988 reused 14 times
  inode 4026532919 reused  3 times
  inode 4026532920 reused  3 times
```

The ids were strictly increasing, two apart. So the kernel already keeps the
identity the record needed: `NS_GET_MNTNS_ID` (`linux/nsfs.h`, `NSIO 5`, a
`__u64` out of an ioctl on an nsfs fd, Linux 6.8 and later) answers it for
`/proc/<pid>/ns/mnt`, and `golang.org/x/sys/unix` carries the constant for
all fifteen linux arches.

**The fix, end to end over the real tick.** laurie's reuse repro — a seat
whose watcher is SIGKILLed, that seat then wholly over, and strangers started
until one takes its freed inode number — run on this tree with the fix in and
with the census's id comparison planted out, same box, same hour:

| the census compares | the repro says |
|---|---|
| inode and id | seat B alive, the tick printed **nothing**, nothing filed |
| inode alone (planted) | `KILLED seat seat-x — the wall over …/cfg/settings.json came off`, `filed t-a`, and seat B's leader and bg both gone |

The reuse itself is the part that has to be waited for: 2 reproductions in
18 trials with the fix in, 1 in 1 with it out. A trial that does not get the
number back reports `NOTHING MEASURED: no inum reuse in N attempts` — the
kernel hands out the lowest free number and a competing allocation elsewhere
on the box takes it first.

## What runs now

`wallWatchNS` is the namespace as a **pair** — `Ino`, which bwrap reports on
its info fd, and `ID`, which the kernel answers for. The inode is kept beside
the id because it is the cheap half: the census stats every `/proc` entry and
opens the nsfs file only for the entries that number matched, which is
normally the seat and nothing else.

- `wallWatchSeatPids`, `wallWatchLeaderLive` and `wallWatchKill` take the
  pair. The record carries both halves (`mnt_namespace_id`), written by the
  watcher at the release from the seat's own `/proc` entry.
- `wallWatchLeaderLive` also takes the leader's **start time**, recorded as
  `seat_start` — the same pid-plus-start-time pair the record has always
  carried for the *watcher*. The namespace pair says "this process is in the
  record's namespace", and the seat's own later forks are: a seat whose
  leader exited and whose fork took its pid number would otherwise read as a
  leader with some other parent, which is `wallWatchSeatOrphaned`'s whole
  input (ranger-base-5k7vf).
- `LeaderParent`'s docstring and `wallWatchSeatPids`'s say what the record
  actually buys, and the probe interface and the arms comment with them.
- `wallWatchRetryKill` re-censuses from the same record on every tick while
  `KillPending` is set, so a stale record in that state repeated the kill
  once per tick rather than once. It reads the pair now, like every other
  arm.

**The field's name for this** is liveness vs identity: a snapshot of a
durable claim whose identifier is recycled, which is the pidfile failure
exactly, and the standard answer is to verify a property of the thing itself
rather than the number that names it. The record already did that for the
watcher's pid and not for its seat's namespace or its seat's leader; it does
for all three now. A reference that is kernel-owned — an open fd on the
namespace, which would make the number unreusable while it is held — is the
other standard answer and does **not** apply here: the only process that
could hold it is the watcher, and a dead watcher is the precondition of the
whole class.

## Degraded, loudly

`MntNSID` is 0 on a kernel below 6.8, and on any record written by a posse
before this. Every reader then falls back to the inode alone — the reading
with the defect — and the arms that KILL over such a record carry one
sentence saying so (`wallWatchNSUnnamed`), on the tick's output and in the
seat's verdict file, which is where a reader of a killed seat actually comes.
A record that names its namespace gets no line, which is every record on a
current kernel; this is `landedJudgeSocketWallNote`'s rule for a Landlock ABI
below 9, at a second place.

## Pins

Arm 1, three files:

- `TestWallWatchSeatCensusRefusesANamespaceThatOnlySharesTheInodeNumber`
  (new) — a real second mount namespace from a `CLONE_NEWUSER|CLONE_NEWNS`
  sleeper, asked about under its own id and under ids that are not its own.
  It **synthesizes** the reuse rather than waiting for it: the discriminating
  shape is "a live namespace whose inode number is the record's and whose
  instance is not", and an id that is not this namespace's is that shape in
  one line, with no skip. It never calls `Kill` — the subject is which pids
  the census answers, and a pin whose failure mode is SIGKILL over a
  namespace it guessed wrong about is not one to run beside other people's
  seats.
- `TestWallWatchLeaderLiveNeedsPositiveEvidenceOnBothCounts` and
  `TestWallWatchProcProbeLeaderParentReadsTheRecordsLeaderAndNoOtherProcess`
  gain the reused-inode and recycled-pid rows, each with its own positive
  control.
- `TestWallWatchBackstopSaysWhenASeatWasFoundByAReusableNumber` (new) — both
  arms of the degraded sentence, on the pane and in the verdict file.
- `wwRecordNamesItsSeat`, called from the two live backstop pins that read a
  record a real watcher wrote. This is the one place the fix can be inert
  while everything else reads green: every reader compares what the record
  carries, so a watcher that wrote neither half would leave each of them
  falling back to the inode and no pin over the readers would say a word.

MUTATION-GRADED 2026-12-27, each plant alone from a golden copy, every one
red:

| plant | reds |
|---|---|
| the census drops the id comparison (the pre-fix census) | the census pin, 3 rows |
| `wallWatchLeaderLive` drops the id comparison | all three leader pins |
| `wallWatchLeaderLive` drops the start-time comparison | two leader pins |
| `wallWatchSeatNS` never reads an id | the census pin |
| the caveat sentence never prints | the degraded pin |
| the record write drops the namespace id | both live backstop pins |
| the record write drops the leader's start time | both live backstop pins |

## Not closed here

- **A kernel below 6.8 still has this defect**, and nothing here raises a
  floor: a posse that refused to start a seat whose namespace it cannot name
  would be a deployment decision, not a bug fix, and this instance and
  ci.yml's ubuntu legs are all well past 6.8. What the fix gives such a host
  is the sentence, not the identity.
- **The degraded sentence is on the tick's output and the verdict file, and
  not on the P1 bead** — which is the artifact that would be wrong, if it
  were ever wrong. The bead's description is built from `wallWatchDetach`
  and not from the record, so carrying it there is a field on that struct
  and a pass through the dedupe and marker machinery; against a sentence
  that cannot appear on any host this shop runs, that was not worth the
  reach. The verdict file is per seat and is where a reader of a killed seat
  comes (ranger-base-pfcci).
- A record written before this lands is read by its inode alone until its
  seat ends, with the same sentence on any kill. Watchers write both halves
  from the moment this is installed; nothing migrates a record in flight,
  because a record's seat outlives no install that matters here.
- The reuse repro is not landed. It is venue-dependent by nature — the
  kernel has to hand the number back — and its premise is MEASURED above and
  in `wallWatchNS`'s docstring. The deterministic pin covers the
  discrimination; the repro covers the premise, and lives on the bead.
