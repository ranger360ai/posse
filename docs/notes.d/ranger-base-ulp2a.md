# ranger-base-ulp2a — the probe table's WANTS, graded with no kernel

`internal/posse/seatbeltcarveout_qa_test.go`'s
`TestQACarveOutRefusesUnderSandboxExecAndTheControlDoesNot` is a 25-row probe
table behind `sbSkipUnlessSandboxable`, so a darwin host is its only reader.
ranger-base-al4n9 already made the third profile's grant SPELLING readable
with no kernel (`TestQAProbeProfilesGrantInTheKernelsSpelling`). What was
still graded nowhere but on a macos leg is each row's WANT — whether
`sbAllow` / `sbCarveDeny` / `sbUngranted` is still the right answer for the
render as it ships.

Twice measured, both in that file's own history:

- ranger-base-kfrpv moved `<store>/.git/hooks` from a grant-with-deny to an
  absent grant; the row stayed `sbCarveDeny` and read `the CONTROL refused it
  too` on every macos leg for a day (ranger-base-jyqk4).
- ranger-base-2tc4f (93de6a20) made the carve-out deny `<home>/state` whole;
  the `posse's own state beside the gates` row stayed `sbAllow` and read
  `want ALLOWED` on every macos leg until ranger-base-5aqfk.

Neither staling landing could have seen it, and neither could any seat on a
linux box.

## What landed

**The subject is in the table, and the command is built FROM it.** `sbProbe`
gained `subject func(f sbFixture) string` — the path whose kernel verdict the
row's `want` is a claim about — and `sh` now takes that path:
`sh func(f sbFixture, subject string) string`. That direction is the point. Two
independent closures would invite exactly the drift this bead is about; a
command derived from the subject cannot name one path and write another, and
`p.command(f)` is the one place that says what a row hands the shell.

**`sbWallSays(w, c, p)`** answers "what does the rendered profile say about a
plain write at p", read off the writable set and the carve-out in SBPL's own
block order, with no kernel:

| last match | answer |
|---|---|
| `Keep` names p (a literal allow below the deny) | `sbAllow` |
| nothing in `w` covers p | `sbUngranted` — the blanket `(deny file-write*)`, not the carve-out |
| `Deny` covers p, or `Seal` names p | `sbCarveDeny` |
| otherwise | `sbAllow` |

The bead's derivation was the first three predicates over `Deny` alone. `Seal`
and `Keep` are the two it was missing, and each buys a family of rows: the
seal is a literal deny AT a directory, so the two rename rows grade with their
source named as the subject (the home is sealed, not denied — a `Deny`-only
predicate calls `mv rhq rhq2` allowed); `Keep` is what makes the two audit-log
rows `sbAllow` over a path the state deny covers.

**`TestQAProbeTableWantsAreTheRenderedSetsOwnAnswer`** grades all three arms
the kernel test grades, from the sets: the walled render against each row's
want, the control arm against `sbCarveDeny` rows (with the carve-out gone they
must be granted, or the row was never a deny), and the `storegit.sb` arm
against `sbUngranted` rows (with ranger-base-kfrpv's grant put back they must
be reachable, or "refused either way" is just a path nothing ever granted).

**The one row it cannot grade is named, not skipped.** `sbNoSubjectRows` is a
name→reason map, and the pin reds both ways: a row with no subject that is not
in it, and a name in it that does carry a subject. One member today — `ln
<denied>/developer.md <cwd>/hard.md && echo pwn >> …` is two paths, and
MEASURED 2026-08-28 (macOS 26.4, the reading `SeatbeltCarveOut`'s own comment
carries) the kernel refuses the `ln` with the error on the GRANTED
destination. The source reads REFUSED and the destination reads ALLOWED, so
neither path's verdict is that row's; a subject there would be a prediction
that agreed by luck.

It never replaces the execution rows. What it grades is whether each row's
want is still the right CLAIM about the render, not whether the kernel honours
it.

## Mutation run

MEASURED 2026-12-29 on this box (linux, no sandbox kernel; `go test -count=1
-run TestQAProbeTableWantsAreTheRenderedSetsOwnAnswer ./internal/posse`, 0.03s
a run). Ten mutants, **all ten killed**:

| # | mutant | the pin's words |
|---|---|---|
| M1 | state row `sbCarveDeny` → `sbAllow` (the ranger-base-2tc4f regression, put back) | `the shipped render answers sbCarveDeny … the row wants sbAllow` |
| M2 | store-hooks row `sbUngranted` → `sbCarveDeny` (the ranger-base-jyqk4 regression) | that, plus `the CONTROL arm answers sbUngranted … or it is an sbUngranted and not a deny` |
| M3 | cwd `README` row `sbAllow` → `sbCarveDeny` | `the shipped render answers sbAllow … the row wants sbCarveDeny` |
| M4 | a graded row's subject set to nil | `names no subject and is not in sbNoSubjectRows` |
| M5 | the hardlink exemption dropped | the same, for the row that has no subject |
| M6 | the exemption moved onto a row that has one | `names a subject and is still exempt in sbNoSubjectRows` |
| M7 | **`seatbelt.go`: `add(&c.Deny, a.StateDir)` removed** | `the shipped render answers sbAllow … the row wants sbCarveDeny` |
| M8 | a row's command no longer writes its subject | `the command does not write the subject` |
| M9 | `sbWallSays` loses its `Seal` arm | `rename_the_home_out_from_under_the_deny` |
| M10 | `sbWallSays` loses its `Keep` arm | both audit-log rows |

M1 and M7 are the two halves of the incident this bead is about — the stale
row and the landing that staled it — and the pin reds on either half alone.

M9 reds ONE of the two rename rows, not both: `<home>/state` is denied whole
since ranger-base-2tc4f, so the Deny arm already covers `mv state state2` and
only the home rename rests on the seal. That is the seal's own bound, not a
gap — `renameSeal`'s list is ancestors of denied paths, and an ancestor that
is itself denied needs no literal to refuse a rename of it.

The scripts are `mutate-ulp2a.sh` (M1–M8) and `mutate2-ulp2a.sh` (M9–M10)
under the session scratchpad; each snapshots the files it touches and
restores from the snapshot rather than from the index, which still held
HEAD's copies.

## Not closed here

- The execution rows still need a kernel and still only run on a macos leg.
  This is the reader that catches a stale want before the leg does, and ADR
  0014 §3's reason stands: a deny asserted by reading profile text is a deny
  nobody has watched refuse anything.
- The hardlink row's want is still graded by a macos leg alone. Grading it
  would mean a predicate over a PAIR of paths, and the measurement that would
  justify the pair's shape is the kernel's, not this box's.
