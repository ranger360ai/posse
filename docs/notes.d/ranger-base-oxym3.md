# The dropped-re-run mutant had two readings, and they red different arms

`internal/posse/landedcheckplan_qa_test.go` recorded, as MUTATIONS MEASURED
2026-11-22, that *dropping the `serial_rerun` call from the script's red path*
reds `TestQALandedCheckTailIsTheFailedDoorsAndNotASlowGreenSiblings` and
`TestQALandedCheckADoorGreenWhenReRunAloneIsStillRed`, **and nothing else**.
ranger-base-5bdkg found that sentence aged: a near mutant red six arms, and
`…ADoorGreen…` was not among them.

What that bead could not settle, and the reason this was its own bead, is that
*the sentence has two readings* — and the record gave no way to tell which was
measured. `scripts/posse-landed-check`'s red path is

```sh
  rerun_rc=0
  serial_rerun "$first_door" || rerun_rc=$?
  print_captured
  if [ "$rerun_rc" -ne 0 ]; then exit "$rerun_rc"; fi
  die "$first_door red under -j$jobs_at_a_time and green alone — …"
```

so "dropping the call" can mean the one line, or the block it sits in. Both are
spellings somebody would plant, both are valid bash, and they are not the same
mutant: the one-line deletion leaves `rerun_rc` at 0, so every red falls
through to the green-alone `die`, and the script re-runs nothing **while
reporting every dead door as a flake**.

## MEASURED 2026-12-29

linux 7.2.15, 16 cores, GNU Make 4.4.1, one-minute load average 2.0–16.9 over
the window, with one of the two suite slots held by a sibling seat for part of
it. (a) and (b) were each run three times and their sets were identical every
time, which matters here: these fixtures are the load-dependent ones
ranger-base-5bdkg hardened, so a one-run set could be a fixture guard and not a
mutant. (a2) and (hatch) were run once each.
`go test -count=1 -tags posse_arm2 -run LandedCheck -v ./internal/posse`, which
is 26 arms (this file's 22, three in sibling files, one live arm that skips).
Baseline green, 4.07s. Each mutant planted by `sed` into the script and
restored from HEAD; every plant was diffed against HEAD before its run and
`bash -n`'d, because a missed anchor plants nothing and the arms then read
green — which is how a mutant reads as survived.

| mutant | arms red |
|---|---|
| **(a)** the `serial_rerun` CALL deleted, nothing else | 6 |
| **(a2)** that line replaced by `rerun_rc=0` — 5bdkg's "near" mutant | 6, the same 6 |
| **(b)** the whole re-run BLOCK, `exit "$rc"` in its place | 8 |
| **(hatch)** the script header's own three deletions | 10 |

- **(a)** reds `…TailIsTheFailedDoorsAndNotASlowGreenSiblings`,
  `…ReRunsTheFirstFailedDoorAloneWhenTwoDied`,
  `…TailNamesTheDoorUnderARecursiveDoor`, `…StripsALevelUnderAnAliasedMake`,
  `…RunsWhereMakeHasNoOutputSync` and
  `…DoesNotReadAnIgnoredErrorAsTheCause`. Three arms that read the last line
  **survive** it — `…ADoorGreenWhenReRunAloneIsStillRed`,
  `…StopsAtTheFirstRedAndTheTailNamesIt` and `…IgnoresAnInheritedKeepGoing` —
  because the green-alone `die` this mutant keeps names the door on that line.
  `…ADoorGreen…` asserts a nonzero exit, a last line naming the door, and the
  words "green alone", and the mutant delivers all three while running no
  second make at all.
- **(b)** reds those five, plus `…ADoorGreenWhenReRunAloneIsStillRed`,
  `…StopsAtTheFirstRedAndTheTailNamesIt` and
  `…IgnoresAnInheritedKeepGoing` — the three that read the tail's LAST line,
  which with no re-run is a green sibling's output. It does **not** red
  `…DoesNotReadAnIgnoredErrorAsTheCause`, because with the `die` gone nothing
  says "green alone" at all.

So neither set contains the other, and the arm the 2026-11-22 record named
second is in exactly one of them.

**Neither reproduces the 2026-11-22 record, and "arms added since" does not
explain it.** Four of (b)'s eight arms postdate 221d4621, the commit that wrote
the record: `…ReRunsTheFirstFailedDoorAloneWhenTwoDied`,
`…RunsWhereMakeHasNoOutputSync`, `…StripsALevelUnderAnAliasedMake` and
`…TailNamesTheDoorUnderARecursiveDoor`. The other four were all there.
`…StopsAtTheFirstRedAndTheTailNamesIt` and `…IgnoresAnInheritedKeepGoing` each
asserted, verbatim, the same "last non-empty line names door-a" they assert
today, over a red path byte-identical to today's (MEASURED: `git show
221d4621:scripts/posse-landed-check` differs from HEAD's `if [ "$rc" -ne 0 ]`
block in nothing). So (b) reddened them then as well, and (a) left
`…ADoorGreen…` green then as now. The record was **incomplete when it was
written**, not only aged. It has been re-measured rather than audited: the
script and these fixtures have both moved since (ranger-base-ont3e, -0w5bl,
-1jj1g, -5bdkg), so the 2026-11-22 reading cannot be reproduced on this tree
and nothing here claims to have checked it on its own.

(a2) is not a near mutant of (a); it is (a) —
`rerun_rc=0` has preceded the call since ranger-base-25kki wrote both, so the
bead's premise that the bare deletion leaves `rerun_rc` unset under `set -u` is
wrong, and MEASURED wrong: (a) ran clean, 6 arms, no unbound-variable error.

## The decision

**(b) is the spelling**, recorded at
`…TailIsTheFailedDoorsAndNotASlowGreenSiblings` and cross-referenced from the
other two mutation blocks. It is the only one that is the thing the record
calls it: `…ADoorGreen…`'s own record reasons "with no second make there is no
serial verdict to misread", which is true of (b) and false of (a) — under (a)
the serial verdict is still there and is still misread, on every red. (a) is
kept in the record as the contrast, because it is the reading a careful person
plants first and the arm it reds that (b) does not is the evidence for the
distinction.

**And no mutation set in this file claims exclusivity any more.** Two records
here did; both failed within five weeks, and both the same way — an arm written
for an unrelated clause of ADR 0088 D6 reads the tail, so it reds on anything
that stops the tail being made. Four of (b)'s eight arms postdate the record;
two of the four that predate it should have been in it. A count of reddened
arms is a fact about how many arms exist, which every landing may move; the
claim worth keeping is that the mutant reds THIS arm.

The failure mode is structural, and worth naming because it will recur: an
"and nothing else" is a claim about *every arm in the file*, written by
somebody thinking about *one*. Nothing prompts the author of a mutation record
to enumerate twenty-two arms and ask which of them read the thing the mutant
removes, so the claim is cheap to write, expensive to check, and false at
roughly the rate arms get added for unrelated reasons. Recording the measured
set with its date keeps the evidence and drops the claim.

## The exit hatch is one deletion short

Found while measuring, and it is in `scripts/posse-landed-check`'s header, not
in the test file:

> THE EXIT HATCH is three deletions now — `-j$jobs_at_a_time`, the
> `${output_sync:+…}` word with the probe above it, and the `serial_rerun`
> call — which restores the serial runner this replaced.

That is reading (a) of the ambiguous sentence, and it does not restore the
serial runner. MEASURED: the pre-ranger-base-25kki script's red path was one
line, `step make --no-print-directory $goals`, under `set -e` — no `rc`
capture, no re-run, no green-alone `die`. Planting the three deletions as
written leaves the `die` behind, so the serial runner it produces reports every
red door as "red under -j4 and green alone" — a flake finding on a bead for a
door that really failed, the exact class
`…DoesNotReadAnIgnoredErrorAsTheCause` exists to catch. It does catch it: that
arm reds under the hatch at `landedcheckplan_qa_test.go:790`, "the check
re-ran the IGNORED door, found it green, and reported a door red under -j4 and
green alone — that is a wrong finding, not a missed one". (Four of the hatch's
ten reds are the plan arms, which hold `-j4` and `--output-sync` as text and
are documented to red; three more are fixture guards that fatal after a 30s
wait, because a serial body never forks the second door — both expected.)

The hatch needs the whole block gone, which is (b). Filed to the code lane as
ranger-base-3ainz; it is a header sentence, so nothing a process does changes
until somebody follows it.

### The rewritten sentence, run (ranger-base-3ainz)

The header says the block now, and the recipe it prescribes has been FOLLOWED
and measured rather than only reasoned about — same box and filter as above,
baseline green at 4.345s. Planted all three deletions as the new sentence
spells them (`-j4`, the `${output_sync:+…}` word with its probe, and the block
replaced by `exit "$rc"`), diffed against HEAD and `bash -n`'d:

| mutant | arms red |
|---|---|
| **(hatch)** as it READ — three deletions, `serial_rerun` call as the third | 10 |
| **(hatch′)** as it reads NOW — three deletions, the re-run BLOCK as the third | 10 |

The count is the same and the set is not. `…DoesNotReadAnIgnoredErrorAsTheCause`
is in the first and not the second: under (hatch′) it PASSES in 1.04s, as do
`…StopsAtTheFirstRedAndTheTailNamesIt` and `…IgnoresAnInheritedKeepGoing` (30.07s
each, the fixture guard's own wait). So the restored runner reds on a red and
names the door, which is what the sentence claims and what reading (a) did not
deliver. (hatch′)'s ten are the four plan arms, which hold `-j4` and
`--output-sync` as text; three fixture guards that fatal after a 30s wait
because a serial body never forks the second door
(`…ReRunsTheFirstFailedDoorAloneWhenTwoDied`, `…RunsWhereMakeHasNoOutputSync`,
`…TailIsTheFailedDoorsAndNotASlowGreenSiblings`); and
`…StripsALevelUnderAnAliasedMake`, `…TailNamesTheDoorUnderARecursiveDoor`,
`…ADoorGreenWhenReRunAloneIsStillRed`. All ten are arms whose subject IS the
parallel design, so somebody taking the hatch is updating them on purpose —
none of them is a wrong finding. No exclusivity is claimed for either set, for
the reason the section above gives.
