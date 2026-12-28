# ranger-base-trkog — ADR 0104's fail-closed launcher root and its one declared divergence, pinned

2026-12-27

Two LIVE pin-coverage gaps, found by `ranger-base-vxe2t` verifying
`ranger-base-mznb1`'s close. Both were gaps in what the suite could SEE and
not defects in what the code does: the code is right in both places, and both
were graded there with the subject deleted and a full three-arm `make test`
still green. This bead is the three pins that stop that.

Neither finding was an escape nobody declared. `ranger-base-mznb1` named both
— one as `SLICE 1 HARDENING`, a stated divergence, and the other as the ADR's
one declared divergence — and claimed no pin for either. What was missing was
the guard, not the honesty.

## Finding 1 — the fail-closed launcher root

`landingWorkDir` answers `""` for a nil `App` or an empty `StateDir`, and
`newLauncherRun` refuses a root that is not absolute. Delete EITHER half and
every test in the tree stayed green.

What the second half is worth, MEASURED 2026-12-27 (this box: linux
7.2.15-1-omarchy, go 1.27.3, git 2.56.0) with the `filepath.IsAbs` refusal
removed: `newLauncherRun` cut a tree under `$TMPDIR` — `os.MkdirTemp("", …)`
falls back to it — while `launcherTreeRoots(&App{})` answers `[]`, so
`refuseLauncherTreeGrant` knows about no root at all and the directory a
landing's replay runs and is JUDGED in is one no seat render refuses a write
grant over. That is the hole ADR 0104 D1 and `ranger-base-rg6gy`'s D5 exist to
shut, reached with a zero exit.

The pin is `internal/posse/launchertree_qa_test.go`'s
`TestQALauncherTreeARootThatIsNotAbsoluteIsRefusedRatherThanCut`, arm 1,
covered by that file's own `-run 'LauncherTree'` filter. It asserts both
halves, because `""` is a value the second half has to refuse for the first
one to be safe.

**Its relative spellings are named for the pin** (`zzz-launcherroot-pin`) and
not `landing`. `go test` runs with the PACKAGE directory as cwd, and the pin's
last arm reads whether a refused root was created — so a plausible name would
collide with a leftover from any other run. MEASURED while grading the mutant:
with the refusal gone the loop cut real worktrees at `landing/run-*/tree` and
`state/landing/run-*/tree` inside `internal/posse`, which is both the hole and
the reason for the spelling. The pin removes what it finds.

Mutants killed, re-killed at this tip rather than at mznb1's base:

- `landingWorkDir`'s `return ""` replaced by the relative name → red, and it
  is the only launcher-tree pin that reds.
- the `filepath.IsAbs(root)` refusal deleted, with the `fmt` import it was the
  only user of → red. (The naive deletion does not compile; the honest one
  drops the import too.)

## Finding 2 — `MergeOutcome.SessionWarning`, ADR 0104's one declared divergence

The ⚠ a landing owes when main TOOK the commits and the session's own tree
could not then be put on them. It was asserted EMPTY by two tests
(`landcheck_test.go:857` on the CAS-refusal arm, `:970` on the happy path) and
non-empty by none — at the field and at all four print sites.

Why one line carries it: `landed()` clears `o.Reason` on every arm it measures
`Merged`, so on the warn arm `worktree.go`'s single `o.SessionWarning = why`
is the ONLY record. Delete it and the outcome comes back `Merged`, `Blocked()`
false, `Reason ""` and `SessionWarning ""` — a session tree left detached at a
commit the landing did not put it on, and not one word anywhere — with the
suite green.

Three pins:

**The field, over the real arm.** `landcheck_test.go`'s
`TestALandedReplayTheSessionTreeWouldNotTakeSaysSo` (arm 2), on the new
fixture `landCheckSessionWontTakeTheTip`. The seam is the repo's own land
check, this file's own trick one step further on: the check is the one program
posse runs BETWEEN its dirt read and `moveSessionOntoLanded`, so a GREEN check
that writes an untracked `b.txt` into the session tree — at a path the base's
own commit carries — is a seat that wrote there in that window, with no race
to win. git then refuses the `checkout <branch>` at the foot of
`moveSessionOntoLanded`. The pin also asserts the arm is NOT `Blocked` and
leaves `Reason` empty: a handoff over work that landed is
`ranger-base-g2xf`'s false strand report.

Mutant killed: `o.SessionWarning = why` removed → red, and it is the only test
under `-run 'TestA|TestThe|TestLandCheck'` in arm 2 that reds, which is
the ranger-base-vxe2t grading reproduced.

**Two of the four surfaces, behaviourally.**
`TestTheSessionWarningReachesTheSurfacesThatOweIt` (arm 2), the sibling of the
`LandCheckWarning` pin above it and the same two surfaces for the same reason:
the kill's line set (`KillLanding.Lines`, where it is the FIFTH sentence, in
the order it happened) and the operator's own `posse worktrees --land`, driven
over the real warn arm.

**All four surfaces, censused.**
`internal/posse/landingwarn_qa_test.go`'s
`TestQAEveryLandingSurfaceReadsBothOfALandingsWarnings` (arm 1, door
`$(QA_PKGCENSUS_PINS)`). The fixture that drives the warn arm is too expensive
to stand up four times, so the two surfaces it cannot afford are covered
statically rather than named on a bead and left.

**The class is derived from a THIRD thing, and that is the design.** A landing
surface is a function in this package that prints a `MergeOutcome`'s
`RegeneratedNote()` — the sibling note all four code comments name as what
these warnings stand beside. Anchoring on the note rather than on one of the
two warnings is what makes the census one-sided-safe: a rule of the form
"whoever prints one prints the other" is satisfied by deleting BOTH blocks at
a site, and this one reds instead. A fifth surface added tomorrow is in the
class with nobody editing a list.

Graded 2026-12-27, sixteen mutants, all RED, with the census finding exactly
the four surfaces each time:

| mutant | at each of the four sites |
| --- | --- |
| drop the `LandCheckWarning` block | red, names the surface and the shape |
| drop the `SessionWarning` block | red, same |
| drop BOTH blocks | red — the one-sided-safe claim |
| drop the `RegeneratedNote` block | red on the floor, class drops to 3 |

The census keys on the QUALIFIED name (`(*KillLanding).Lines`), because
`Lines` alone is not a key in this package: several types declare one. The
first draft read one body per bare name and said so.

**What it pins and what it does not**, said here as well as in its header: it
pins that a surface READS the field behind an empty-string guard and routes
the value inside that guard — which is the whole of the mutant, because
deleting the block deletes the read. It does not pin that the value reaches a
stream. The two spellings route it differently (three `printf` it,
`KillLanding.Lines` appends it to the slice it returns), so "a printer" is not
one callee set here; the arm-2 pins are what assert a surface's bytes.

**It covers `LandCheckWarning` at two sites that had no pin either**
(`ranger-base-sjjf4` finding 6 named `dispatch.go` and `landsweep.go` and left
them). That is not a second fix smuggled in — it is the same derivation,
which cannot ask the question of one field only.

## Not closed here

Three stale prose claims recorded on `ranger-base-vxe2t`'s close comment
rather than here, because fixing them changes no process and no pin
(ADR 0006 §6).
