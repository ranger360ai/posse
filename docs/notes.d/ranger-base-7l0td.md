# ranger-base-7l0td — a resumed seat carries the env of its own create, and says so

A seat committed under the operator's git identity three hours after
ranger-base-n4wt8's seat-identity render was installed, and the pass that put
the bead in that seat printed `launched 17:02:07` five minutes before the
commit. Two readings were filed with the bead, both about the LAUNCH: a
long-running `posse dispatch --watch` still executing the pre-install binary,
or the degraded seatbelt→shims arm not carrying `planLaunch`'s render.

Neither is it.

## What actually happened

The pass at 17:02 did not launch that session. It **resumed** one created at
11:02:01 the same day — two hours before the install's commit existed at all —
and a resume delivers a work prompt and nothing else.

MEASURED 2026-12-27, reading this instance's own dispatch log and seat ledger
(the commits that started this are named on the bead and in no tracked file,
AGENTS.md's other-repository rule):

```
16:02:01Z  · <bead> label:code (seat 2/3: <persona>; … busy)
16:02:01Z  · <bead> creating session <session>          ← the create. The env is set HERE.
16:02:01Z  posse: <session> launches DEGRADED on claude @ shims — cage_realize: linux seatbelt→shims
16:08:49Z  ◑ <bead> settled "done" but issue is "open" — review <session>
                                                        ← settled, NOT reaped: the bead stayed open,
                                                          so the workspace stayed up for six hours
22:02:07Z  · <bead> already claimed by <persona> — resuming
22:02:07Z  · <bead> → <session>  (prompted, standard via PID) [class: project]
                                                        ← no create line. Nothing else said so.
22:05:08Z             the commit, under the operator's identity
22:06:51Z  ✓ <bead> closed
22:06:51Z  reaped <session>
```

and the seat ledger for the same seat, whose own vocabulary is the other half
of the confusion:

```
2026-12-26T16:02:01Z launch <seat> <bead> claude
2026-12-26T16:08:49Z settle <seat> <bead> done
…
2026-12-26T22:02:07Z launch <seat> <bead> claude     ← `launch` here means "a bead was prompted
2026-12-26T22:06:51Z settle <seat> <bead> done          into the seat" (seatidle.go, SeatLaunch)
```

So the mechanism is neither reading. `planLaunch` renders the identity
unconditionally inside its `ag != nil` block and nothing in the degrade path
touches it — a shims-tier seat launched today carries all four variables,
read back off a live seat's own environment — and a stale watcher would have
been the explanation only if 17:02 had been a launch. It was not. A session's
environment is handed to the multiplexer once, at `Mux.Create`, and no later
pass re-renders it, so a resumed seat lives under every launch-time decision
of whatever posse created it, however long ago that was.

The 11:02 create really was before the install, which is what the bead's
originating finding guessed. What the check could not see is that the 17:02
figure was not a launch at all.

## Why it was invisible

Two things, and the second is why the first was never noticed:

1. **The only difference between a resume and a create in a pass's output was
   the ABSENCE of the `creating session` line.** For this seat that absence
   was six hours and roughly two thousand log lines above the line a reader
   was looking at.
2. **The output calls a prompt a launch.** `◷ idle-to-next … → <bead>
   launched 22:02:07` is correct for what it measures — `SeatRefill` is a
   seat-occupancy window, and the seat was refilled at 22:02:07 — but read as
   a launch time it is six hours wrong about the environment.

## What runs now

`HerdrMeta.EnvAt` (`env_at:` in the record, herdrback.go) is the instant
`planLaunch`'s `vars` were handed to `Mux.Create`. Written once, at the
create, in `startPlanned`, and bumped by nothing — a write that moved it would
be a record claiming a session got an env it never got. Blanked only where the
workspace is (`keepRecipe`, relaunch.go): a recipe names no session, so there
is no environment for the stamp to be the age of.

It is a new field rather than a reader of `launched:` because `launched:` is
the instant a command was last TYPED into the pane, and both of the other
things that type one leave the environment alone — `RelaunchAgent` re-types
the persona's line into the surviving workspace and bumps `launched`, and a
session created with no command gets no `launched` stamp while its env is
already set. A line built on it would understate the env's age by exactly the
distance a relaunch moved it, which is the same class of wrong number this
work exists to retire.

`launchSession`'s `resolveErr == nil` arm now prints, on every resume:

```
· <bead> <session> is already up — this pass delivers a PROMPT and no launch
  env; it carries the environment of its own create, rendered <instant>
```

Unconditional on the arm, and not a predicate over what has changed since:
**posse cannot read a live pane's environment back** — there is no env verb on
the `Mux` interface and the pane is occupied by the runtime — so "this seat's
env is stale" is not a fact available at that point and would be a guess. What
is available is which launch the env is, and that is what the line names.
`envAtPhrase` (dispatch.go) declines twice rather than invent an instant: a
record with no `env_at` (every session already up when this lands) and a
record this pass cannot read each report what is not known, while the half
that matters — that this pass delivered no environment — is said either way.

## Pins

`internal/posse/envatresume_qa_test.go`, arm 2, four arms: the line fires on a
resume and names the create's recorded instant; it does NOT fire on a create,
which really did deliver the env; a record with no instant declines and no zero
time reaches the line in any spelling; and `env_at` round-trips and is the
field the line reads — set apart from `launched` in the direction a relaunch
really moves them, because on an ordinary create the two are the same instant
and a test that only created a session could not tell which was being read.

MUTATION-CHECKED 2026-12-27, five mutants, every one red: dropping the resume
printf reds the resume and decline arms; pointing `envAtPhrase` at `Launched`
reds the field and decline arms (and not the resume arm — which is what the
field arm is for); dropping the `EnvAt` stamp at the create, renaming the key
`writeMeta` emits, and dropping `readMeta`'s parse each red three.

## Not closed here

- Whether posse should notice at all that an install has not reached a running
  `dispatch --watch` — a silent class wider than this render, and the bead's
  own first reading. Nothing here detects it: the resume line says which
  launch the env is, not whether that launch's posse was current.
- Commits already made under the wrong identity keep it. Nothing rewrites
  history.
- A resume still delivers no environment. This makes that legible; it does not
  make it re-renderable, which would mean killing and recreating the session
  under the bead's own claim.
