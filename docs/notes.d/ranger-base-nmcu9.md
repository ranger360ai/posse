# ranger-base-nmcu9 — the seat records which posse rendered it

The bead asked whether posse should notice at all that an install does not
reach a running `dispatch --watch`, and offered two undesigned shapes:
(a) the loop notices its own exe moved under it, (b) the launch records which
posse rendered the env.

**Shape (a) was already built, and it works.** I wrote the bead from
ranger-base-7l0td's reading 1 without checking the tree, and the tree has had
it since ranger-base-rrgnc: `internal/posse/watchimage.go` is G18, the loop's
image identity (`/proc/<pid>/exe` where readable, else the identity the loop
stamps into `dispatch-watch.pid`) against what its start path names now. It
is raised by `ShopCheck`, evaluated on the watch loop's own pulse tick
(`pulse.go`, every `pulse_interval`), in `posse status` and in the cockpit,
and its sentence already reads *"launches render the old walls until this
loop restarts — restart the dispatch loop, then relaunch seats"*. ADR 0092 D6
carries the remedy, ranger-base-nqaa1 the scope clause, ranger-base-bekle the
pid-attribution rule, ranger-base-is1qp / D8 the box-wide reading in the
upgrade verb.

**Shape (b) was half built.** `state/launch/<session>.sh`'s header has read
`rendered by posse <version> at launch` for as long as the file has existed,
and ranger-base-7l0td added `env_at:` — *when* a session's environment was
rendered.

## What was actually missing

MEASURED 2026-12-27, this box (linux 7.2.15-1-omarchy), over the whole of
`~/homes/ranger/state/dispatch-watch.log` that the instance still held —
2026-12-26 into 2026-12-27 — by a throwaway scanner that interleaves
`pulse: feed … ±dispatch-image:` lines with `creating session` lines:

```
windows (episodes where G18 stood)                7
episodes cleared by a loop restart                7   (all of them)
sessions CREATED while G18 stood                 15   over 4 of the 7
largest single episode                            6 seats
```

Every one of those 15 seats was created by a loop G18 had already flagged, so
each got the launch environment of a binary that was no longer installed —
and the moment the loop restarted, G18 cleared and nothing in the shop could
still name them. The row's own remedy has two steps and only the first had a
reading: at the moment "then relaunch seats" becomes actionable, there was no
answer to "which seats". The seat's record said *when* its environment was
rendered and never *by what*, so the question a reader of a surprising seat
actually has — "did this seat get the render that landed at 14:27?" — had no
answer anywhere but the install history and a comment line in a generated
shell script.

That is this bead's title, and it is why it is not closed as a duplicate of
ranger-base-rrgnc.

## What runs now

`seatRender` (`internal/posse/seatrender.go`) is which posse rendered one
seat's environment: version, image identity, exe path — exactly the triple
`dispatch-watch.pid` already records for the loop, recorded per session.
`HerdrMeta.EnvBy` / `EnvImage` / `EnvExe` (`env_by:`, `env_image:`,
`env_exe:`) carry it, written once in `startPlanned` at the same instant
`env_at:` is and bumped by nothing, blanked with it in `keepRecipe` — a
recipe names no session, so there is no environment for either to describe.

The **identity decides** and the **version is what a human reads**: a rebuild
of the same commit carries the same version string and a different inode, and
that is precisely the install this is about. The **exe path** is recorded
because an identity means nothing without the path it was supposed to still
be at, and a seat created by a posse run from somewhere other than the
installed path must be compared against *that* path.

Two readings, both where somebody is already asking:

- **At the create** (`startPlanned`, through the same warn writer that
  carries the DEGRADED line, so every create path has it — dispatch,
  `posse new`, a relaunch's own tail):

  ```
  posse: <session> is being created by posse <version>, whose image is no
  longer the file at ~/.local/bin/posse — the process rendering this launch
  was replaced on disk after it started, so this seat carries the old
  binary's launch environment, and so does every other seat this process
  creates until it is restarted (G18; when it is the dispatch loop the
  remedy is restart the dispatch loop, then relaunch seats — ADR 0092 D6,
  and restarting a live dispatcher is the operator's or the coordinator's,
  guardrail 3)
  ```

  One line per seat and printed only while the rendering process is out of
  date: 15 lines over the measured day, in a log that takes thousands. It
  says "this process" and not "this dispatch loop" because every create path
  reaches it and only one of them is the loop — the sentence has to stay
  true when an operator types `posse new` from a build directory they have
  since rebuilt.

- **On the resume line** (ranger-base-7l0td's, which named the instant and
  not the binary). That bead's stated residual 1, and this bead's shape (b)
  in its own words: *"so a later reader can compare it to the running one"*.
  `envAtPhrase` now appends the renderer, and the two halves decline
  independently — a record can carry the instant and no renderer (every
  session created between the two beads), so `seatRender.phrase` returns ""
  for that and the sentence stays whole without it.

## What was deliberately NOT built

**A governance row.** After any install EVERY live seat is stale until it is
reaped, and this box installs several times a day, so a per-seat row would
stand almost permanently and with most of the shop's sessions in it. ADR 0029
asks a row to be a fact somebody acts on; a condition that is always on is
noise. The operator-facing telling stays G18's, which exists and already
names both steps of the remedy. What this bead adds is the per-seat
attribution that second step needs and could not get.

What the absent row costs, said plainly: there is no surface that LISTS the
stale seats. The records hold the fact now, so the list is a loop over them
— MEASURED 2026-12-27 against three fixture records, one current, one stale
and one carrying no renderer; it named the stale one and was silent for the
other two:

```sh
for f in "$RHQ_HOME"/state/herdr/*.yaml; do
  i=$(sed -n 's/^env_image: //p' "$f")
  e=$(sed -n 's/^env_exe: //p' "$f")
  [ -n "$i" ] && [ -n "$e" ] || continue            # no renderer recorded
  [ "$i" = "$(stat -c %d:%i "$e" 2>/dev/null)" ] && continue
  echo "$(basename "$f"): rendered by $(sed -n 's/^env_by: //p' "$f")"
done
```

That is a reading somebody has to take, and it is the trade this decision
makes: a row nobody can act on, standing every day, against this loop on the
day an operator wants the list.

**Any re-rendering.** posse cannot read a live pane's environment back, and
replacing one means killing and recreating a session under its bead's own
live claim (ranger-base-7l0td, residual 3). Restarting a live dispatcher is
the operator's or the coordinator's (guardrail 3). Everything here reports.

**A verdict a reader cannot support.** Every abstention is one: an empty
`env_image:` or `env_exe:` (a pre-nmcu9 session, or a process that could not
name its own image) adds no clause at all, and a path holding *nothing* gets
its own sentence rather than "no longer the file at X", which would send a
reader looking for a file that is not there — the same split
`WatchImage.Sentence` makes for the loop.

## Pins

`internal/posse/seatrender_qa_test.go`, arm 2, six arms: the create records
the renderer and it round-trips through the bytes on disk; the resume line
names it beside the instant; a replaced renderer is said to be replaced and a
current one is said to be current; a record naming no renderer adds no clause
and claims nothing either way; a create by a replaced binary warns and one by
a current binary is silent; and `keepRecipe` blanks the renderer with the
instant.

The staleness itself cannot be produced any other way — a test binary cannot
be renamed under itself — so `HerdrBackend.renderSelf` is the seam. It is a
field and not a package var on purpose: a package var swapped by one test is
swapped under every parallel test in this package, and `internal/posse` runs
parallel.

MUTATION-CHECKED 2026-12-27, eight mutants, every one red:

| mutant | reds |
|---|---|
| `startPlanned` does not warn at a create by a replaced binary | the create arm |
| `startPlanned` does not stamp the renderer | four arms |
| `writeMeta` does not emit `env_image` | the record arm |
| `readMeta` does not parse `env_by` | four arms |
| `replaced()` inverted | the comparison and create arms |
| `keepRecipe` leaves the renderer on a recipe | the recipe arm |
| `phrase()` speaks for a record naming no renderer | the decline arm |
| a path holding nothing reads as a path holding another image | the comparison arm |

## Not closed here

- Whether the 2026-12-26 loop that ranger-base-7l0td started from was itself
  stale remains unmeasurable: that loop is gone and its start time is not
  recoverable from `state/`. Nothing here claims it either way.
- Seats already up when this lands carry no renderer, and every reader says
  "not recorded" for them rather than guessing.
- G18's reading is still one instance's (ADR 0092 D6's nqaa1 clause, D8). The
  seat-level stamp is per-seat and so has no such scope question, but the
  loop-level row it complements does.
