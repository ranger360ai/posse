# ranger-base-ont3e — the landed check read `make[1]` as the door, and re-ran a goal called `1`

Lane: devops. Found while measuring `failed_doors` for ranger-base-0w5bl,
which is a different make-4 dependence in the same function. **Not a darwin
bug** — it reproduces on GNU Make 4.4.1 on this box.

## What broke

`scripts/posse-landed-check` makes the tail of a red landing itself (ADR 0088
D6.7): it reads the dead doors out of make's own
`*** [Makefile:N: <door>] Error <n>` lines and re-runs the first one alone,
last, so the last lines of combined output are that door's own complaint. The
runner flattens three of those lines into a bead somebody reads hours later
(`landCheckSaid`), and that is the whole of what says why a landing went red.

A **recursive door** — one whose recipe runs `$(MAKE)` — makes make report the
failure twice, and the inner report carries its recursion level. MEASURED
2026-12-29 (linux 7.2.15, GNU Make 4.4.1, 16 cores) over a planted Makefile
whose one door recurses into a failing target:

```
inner is unhappy
make[1]: *** [Makefile:6: inner] Error 1
make: *** [Makefile:4: door-a] Error 2
```

`failed_doors` stripped everything up to the FIRST open bracket, and on the
sub-make's line that bracket is the one in `make[1]` and not the one that opens
the target. The line became `1]: *** [Makefile:6: inner] Error 1`, the next sub
left `1`, and `1` was then the first dead door — so the script narrated

```
red under -j4 after 0s: 2 door(s) died (1 door-a) — re-running the first alone, last
step 2: make --no-print-directory 1
make: *** No rule to make target '1'.  Stop.
```

The **verdict stayed red**, correctly, and that is why this is a pin about the
tail and not about the exit code. What was lost is the CAUSE: the bead a human
reads carries make refusing a goal nobody wrote, with the recursion's own
complaint displaced off the end of it.

`--no-print-directory` does not help and never did: it suppresses
`Entering directory` / `Leaving directory`, not the level prefix on an error
line (MEASURED, it is spelled on both makes in the fixture).

**The class is wider than `$(MAKE)`.** MEASURED 2026-12-29: a bare `make` in a
recipe prints `make[1]: *** [...]` exactly as `$(MAKE)` does, because make
exports `MAKELEVEL=1` into every recipe environment and the child reads it
there. So any recipe that runs a make at all is in this class, not only one
written with the conventional variable. The bead and the first draft of these
comments had it the other way round; it is corrected here and in both fixtures'
prose.

**Not reachable over this repo's own Makefile**, which runs make in no recipe
at all under either spelling — MEASURED 2026-12-29, the only four hits for
`make` in a recipe line are the word inside an error message. It is reachable
by the first recursive door anyone writes — a door spelled `$(MAKE) test-arm1`
is the obvious one — and it is the same "a wrong finding rather than a missed
one" class that `failed_doors` already guards twice against for `(ignored)`
lines.

## The fix

One sub, before the existing logic:

```awk
sub(/^[^][]*\[[0-9]+\]: /, "", line)
```

After it, the fixture's tail is `inner is unhappy` and
`make: *** [Makefile:6: inner] Error 1`.

**What is named is the INNERMOST target**, not the outer door. The script's
header argues for that one level up — "the door that dies is usually a
prerequisite of one of them and not one of them … re-running the named door is
both more precise and shorter than re-running its parent" — and the argument
does not change under recursion. The rejected alternative was to ignore
level-prefixed lines and re-run the outer door, which always names a goal of
this Makefile but throws away the more precise name in the common case.

## The residual, which is the one every other derived name here carries

A door spelled `$(MAKE) -C subdir thing` re-runs as `thing`, which is not a
goal of the top Makefile, and make answers `No rule to make target` — loud, and
already the accepted class the script's header names for every name it derives.
The narration also reads `2 door(s) died` over one failure reported twice,
which is literally what make printed.

## Mutations

MEASURED 2026-12-29, `-run TestQALandedCheck` over all 22 arms of
`internal/posse/landedcheckplan_qa_test.go`, three runs each. Baseline green
three times.

| mutant | reds |
|---|---|
| no level strip at all (the parser exactly as it shipped) | `TailNamesTheDoorUnderARecursiveDoor`, `StripsALevelUnderAnAliasedMake`, nothing else |
| program name spelled `^make\[[0-9]+\]: ` | `StripsALevelUnderAnAliasedMake` alone |
| `[0-9]+` widened to `.*` | **nothing** |
| `[^][]*` widened to `.*` | **nothing** |

The last two are **equivalent** on every fixture in that file and on every line
this box's make can produce, and the arms say so rather than claiming a pin
they do not hold. The reason is make's output format and not the regex: an
error line carries exactly one `]: `, so a greedy `.*` bounded by `\]: ` lands
where a narrow one does, and a target name holding `]: ` is not a thing make
can be given. The narrow spellings are kept because they are what is MEANT, and
because an equivalence that rests on another program's output format is the
kind of thing that holds until it does not.

The one word a pin does hold is that **the program name is matched and not
spelled**: what make prints before the level is the basename of `$(MAKE)`,
which need not be `make`. MEASURED 2026-12-29: a make reached through a symlink
called `gmake`, named by absolute path in the recipe and never put on `PATH`,
still prints `gmake[1]: *** [...]` — make prints the basename it was invoked
as. `gmake` is the usual other one, and on a box with GNU make installed beside
a vendor make it is the only one.

## The pins

Two arms, both real runs over planted Makefiles, in
`internal/posse/landedcheckplan_qa_test.go`:

- `TestQALandedCheckTailNamesTheDoorUnderARecursiveDoor` — one door running
  `$(MAKE)` into a failing target. Fixture control: make must really have
  printed a level-prefixed `*** [` line, or the arm is a duplicate of the
  baseline. Asserts step 2 is `make --no-print-directory inner`, that the three
  lines the runner keeps carry the innermost recipe's own output, and that they
  never carry `No rule to make target`.
- `TestQALandedCheckStripsALevelUnderAnAliasedMake` — the same shape through a
  `gmake` symlink into a target named `12`. Two fixture controls, for the alias
  and for the numeric target. The numeric half is a control and not a second
  pin, per the table above.

A symlink and not a planted shim, in the second: the subject is make's own
reporting under another basename, so anything that is not make would be
answering the question for it — and a symlink is not a freshly written
executable, so ADR 0085's first-exec assessment is not in that arm at all.

## One thing this cost that is not this bug

Under the mutation battery, with the box at a one-minute load average of 22-27,
`TestQALandedCheckReRunsTheFirstFailedDoorAloneWhenTwoDied` red once and did
not reproduce in three further runs of the same mutant. That fixture orders its
two dead doors with `sleep 1` against `sleep 2`, so its ORDER is the
scheduler's under load. It is not this parser and it is not this fix; it is
noted because the first reading of that mutant looked like an interaction and
was not.
