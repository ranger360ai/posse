# ranger-base-0w5bl — the landed check's `--output-sync` is a make 4 option, and macOS ships 3.81

Lane: devops. From ranger-base-xvmxg's triage (cause 1 of five), which
attributed this repo's month-long macos CI red. The decision is ADR 0088's
amendment "`--output-sync` is asked of make"; this fragment is the readings
behind it and the two things it does **not** settle.

## What broke, and what the leg already measured for us

`scripts/posse-landed-check` ran its derived doors as
`make --no-print-directory -j4 --output-sync=target <goals>`. `--output-sync`
arrived in GNU Make 4.0; macOS ships 3.81.

MEASURED on GitHub Actions run 52445364640's macos arm 2 (runner image
macos-26-arm64 20261215.0569.1, macOS 26.7.3, GNU Make 3.81 from Xcode 26.6):
make printed `unrecognized option '--output-sync=target'`, its usage, and
exited 2. **No door ran**, and all ten real-run arms of
`internal/posse/landedcheckplan_qa_test.go` red on their own fixture guards.

The useful half of that reading is what was GREEN: the five arms that read
`--plan`. Plan mode still runs the derivation — `make -p -n -f Makefile -f -`
over a planted Makefile, scanned inside the `# Files` section — so that leg is
a measurement that **3.81 parses the probe makefile, prints the data base in
the shape the awk expects, and expands prerequisites the same way**. The
divergence was one option, in one position, and nothing else the script does.

## The decision in one line

The flag is **probed and dropped**, not declared a prerequisite, because the
judge claims darwin: ADR 0088 D3 is "bwrap on Linux and sandbox-exec on
darwin", and `boxLandedCage` renders a seatbelt profile for
`landedCageJudge` on that arm. The only kind it refuses on darwin is ADR
0097's wall VENUE, by a hand-written refusal citing ADR 0096. So "the judge
does not run here" was never this repo's position, and a judge exiting 2 on
every darwin landing would reach its reader as a verdict rather than as a
refusal.

## Readings

All on this box unless said otherwise: linux 7.2.15, 16 cores, GNU Make 4.4.1,
2026-12-29.

**The probe discriminates on the option, not on make's mood.**

| command | exit |
|---|---|
| `make --output-sync=target --version` | 0 |
| `make --bogus-option --version` | 2 (`unrecognized option`, then usage) |
| `printf '…' \| make --output-sync=target -n -f - <goal>` | 0 |
| `printf '…' \| make --bogus-option -n -f - <goal>` | 2 |

The `--version` form is the one shipped: one child, no makefile, no TMPDIR, so
a tree whose Makefile does not parse cannot change the answer.

**The degraded path, end to end, behind a planted `make` that refuses the
option as 3.81 does** (the shim answers the probe and execs the real make for
everything else — the one divergence under test, and it emulates 3.81 in no
other respect):

- the step line is `make --no-print-directory -j4 door-a door-b door-c door-d`
  — no stray word where the flag was;
- the script says, before the step, that this make has no `--output-sync` and
  that the four doors' output interleaves below;
- all four doors ran, the five behind the first batch of four did not start,
  and the `test:` recipe (the suite arms) left no witness;
- the tail after the serial re-run is `door-a is unhappy` then
  `make: *** [Makefile:4: door-a] Error 1`, and the slow green sibling's
  chatter is displaced out of it;
- exit 2.

**Mutation, over `-run '^TestQALandedCheck'`:**

- delete the probe so the flag is unconditional (the pre-D6.8 state) →
  `TestQALandedCheckRunsWhereMakeHasNoOutputSync` reds **alone**;
- make the probe always answer "no" so the flag is never passed → the four
  arms that spell step 1 in full red (`…PlansMakeOverTheDerivedPrerequisites`,
  `…DerivationExpandsVariables`, `…ReadsADoubleColonTestRule`,
  `…DropsTheOrderOnlySeparator`), plus that arm's own control.

So the pair reds in opposite places for the two ways to get this wrong. (One
earlier run of mutant A also red
`…TailIsTheFailedDoorsAndNotASlowGreenSiblings` at a one-minute load average
of about 9. It did not reproduce — that arm is green 5/5 in isolation and
green in the mutation run above — so it is recorded here as noise and not as a
finding.)

## The second make-4 dependence: the bead's ASSUMED, now bounded

The bead assumed that deleting the flag would move the red one step, because
make 3.81 prints `*** [<door>] Error <n>` without the `Makefile:N:` prefix
that arrived in 4.3, and the failed doors are parsed back out of those lines.

MEASURED 2026-12-29 over the **shipped** `failed_doors` awk, extracted from
the script by line range rather than retyped, fed each spelling as text:

| input | parses as |
|---|---|
| `make: *** [door-a] Error 1` (pre-4.3) | `door-a` |
| `make: *** [door-a] Error 1` + `*** [door-b] Error 1` | `door-a door-b`, in that order |
| `make: [door-ignored] Error 1 (ignored)` + `*** [door-real] Error 1` | `door-real` |
| `make: *** [Makefile:4: door-a] Error 1` (4.3+, the control) | `door-a` |

The parser's pre-4.3 arm is the `if (match(line, /: [^:]*$/))` guard, which the
script's header already named, and it holds. The pins' own assertions over
make's line — `"*** ["`, `"door-a] Error"`, and the narrated
`2 door(s) died (door-a door-b)` — are satisfied by the pre-4.3 spelling too.
So the bead's second dependence is answered for the parser.

**What is still ASSUMED, and only a macos leg can settle it:** that 3.81 under
`-j4` with no `-k` prints those lines at all, and prints
`Waiting for unfinished jobs....`, the way 4.4.1 does. That is make's
behaviour, not this repo's reading of it, and no box here has a 3.81 to ask.

## Found on the way, and NOT fixed here

A door whose recipe runs a **sub-make** parses as the door `1`, on make 4.4.1
as much as on 3.81 — see **ranger-base-ont3e**. MEASURED 2026-12-29 over a
planted recursive Makefile: the verdict stays red, which is right, and the
tail the bead gets is `make: *** No rule to make target '1'. Stop.`, which
names no door at all. Unreachable today — this repo's Makefile has no
`$(MAKE)` in any recipe — and reachable by the first recursive door anyone
writes.

## Verified

`make fmt-check`, `go vet -tags posse_arm2 ./internal/posse`,
`go test -tags posse_arm2 -run '^TestQALandedCheck' ./internal/posse`,
`make adr-check`, `make notes-check`, `make tree-check`, and
`go run ./cmd/checkorphans`. **Not** verified on darwin, and nobody should
read it as if it were: the venue for the ten pins this bead is about is a
macos CI leg, so the next push's leg is this fix's first reading there.
