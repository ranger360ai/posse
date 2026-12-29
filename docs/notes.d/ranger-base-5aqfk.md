## Four pins whose only reader was a macos leg (ranger-base-5aqfk)

Triaged in ranger-base-xvmxg: GitHub CI red on macOS
for every push since 2026-11-22 while both ubuntu arms stayed green. Six
tests, four unrelated causes, one thing in common — each asserts a decision
that a later, linux-green landing had already changed, in a venue no seat on
this box and neither ubuntu arm of ci.yml can reach. The staling landing could
not have seen it and neither could its author. That is
[ranger-base-jyqk4](ranger-base-jyqk4.md)'s class, and this is its fourth
instance; `seatbeltinstancestate_qa_test.go` is in both.

MEASURED 2026-12-29, macos-latest (runner image macos-26-arm64
20261215.0569.1, macOS 26.7.3, Darwin 25.6.0 arm64, git 2.56.1, GNU Make 3.81,
go1.26.10), run 52445364640 at 5625a32c, all three macos arms. Fixed from a
linux seat, so the verification venue for the darwin-only halves is the next
push's leg; what could be graded from here was graded from here, and each way
is named below.

### 1 — `/var` is a link to `/private/var`

Two tests composed a path from `t.TempDir()` and compared it against one the
product had resolved. On darwin the temp root is under `/var/folders/…` and
`/var` resolves to `/private/var`, so the two spellings name one directory and
compare unequal. Staled by [ranger-base-aji0d](ranger-base-aji0d.md) (a0dfefd0)
and [ranger-base-aabw9](ranger-base-aabw9.md) (697738fa), both of which added a
resolution where there had been none.

`TestGatesPathResolveCacheStaysBounded` (untagged, so all three arms) asserts
`gatesPathResolve(d) == d` for a freshly made directory, as the guard on a
pin whose subject is the cache's SIZE. The temp root is resolved once at the
top now, so the guard asserts what it means — the resolution is the identity
for a plain directory — rather than a property of the box's temp root.

`TestQAHookSightingReachesG12AsASlotKeyedRow` (arm 2) looks a governance row
up at `"hook-wall:prepare-commit-msg:" + AbbrevHome(outside)`. The row is
keyed off `recordHookSighting`'s `absResolve`d tree, so the two keys differ
wherever an ancestor of the fixture's clone is a link. `hsdFixture` and
`hsdGovFixture` resolve the clone's parent now. The arm beside it survived on
darwin for an accidental reason worth writing down: it asserts
`strings.Contains(out, AbbrevHome(outside))`, and `/var/folders/…` IS a
substring of `/private/var/folders/…` — so one exact comparison red and one
containment stayed green over the same defect.

GRADED HERE by reproducing the shape: with a symlink hop planted in
`hsdGovFixture`'s clone path, the arm reds on linux with both spellings
printed, exactly as the macos leg printed them, and passes with the resolve.

### 2 — ranger-base-2tc4f's state-dir deny, against two darwin-only pins

ranger-base-2tc4f (93de6a20) made
`SeatbeltCarveOut` deny `<home>/state` WHOLE and unconditionally, where before
it named `state/gates` and `state/hooks` and nothing else. Both pins below run
only behind `sbSkipUnlessSandboxable`, so a darwin host is their only reader.

`TestQACarveOutRefusesUnderSandboxExecAndTheControlDoesNot`'s row `posse's own
state beside the gates` was a COST CHECK — `sbAllow`, "what a session must
keep" — and is a carve-out deny now, moved up into the deny block where it
belongs. The control still allows it, which is the premise
`TestQAStateDirIsDeniedWholeAndTheAuditLogsSurvive` asserts one function over,
so the row grades the deny and not an absent grant. What a seat really writes
under state is its two audit logs, and those rows are unchanged — Keep
re-allows them BELOW the deny.

`TestQAKernelGrantsOwnInstanceStateAndRefusesTheOthers`'s control 1 could no
longer flip. It puts [ranger-base-6akzw](ranger-base-6akzw.md)'s grant back and
recomputes the carve-out over the widened set, deliberately — and the
recomputation re-denied the very path the widening granted, with SBPL's
last-match-wins giving the deny the word. `control: <home2>/state is refused
even when granted`. The refusal a probe there grades is two beads deep now:
6akzw took the grant away, 2tc4f denied the subtree. So `sbInstanceStateProfile`
drops the extra path's own entry from the recomputed Deny and RETURNS how many
entries came out, which each control asserts — one for control 1, none for
control 2, whose path this App's carve-out never names. Only that one entry is
lifted: `state/gates`, `state/hooks` and the launcher roots stay denied, so
the control is still a wall and not a profile with nothing in it.

GRADED HERE as far as a box with no sandbox kernel can: the SPELLING both
probes ask the kernel — `writeGranted` over the set and `sbDenied` over the
carve-out — reads as it must for every arm, on the shipped render and on both
controls. The kernel's own verdict is the next macos leg's.

### 3 — a venue that does not exist on darwin

`TestQALauncherTreeTheJudgesOwnRunDirIsStillGranted` (arm 1) asserted that
BOTH `landedCageJudge` and `landedCageVenue` render. ADR 0097 D1's venue is a
bwrap and ADR 0096 made no darwin change, so on a sandbox-exec host
`boxLandedCage` returns the refusal that says exactly that, and the pin read
it as the launcher-tree rule catching the judge. Staled by
[ranger-base-rg6gy](ranger-base-rg6gy.md) (68d16904).

Not a skip. The pin's claim is still askable there — the refusal must not be
this rule's — so the venue arm reads the refusal instead of waving past it: a
refusal naming a launcher-tree root is still a failure on that host, which is
the one host where that confusion is possible at all.

And a new arm reads the same claim FROM HERE.
`TestQALauncherTreeTheVenuesAbsenceIsNotThisRule` forces `wallMechanismHost`
to darwin and asks for the venue; `boxLandedCage`'s sandbox-exec arm returns
the venue's refusal before it asks `SeatbeltAvailable()`, so the arm needs no
sandbox kernel and runs on both platforms. That is what stops a fifth instance
of this family being invisible again. MUTATION, MEASURED 2026-12-29 on linux:
replacing the venue refusal with `refuseLauncherTreeGrant`'s error reds the new
arm and nothing else in the file, and so does deleting the refusal outright.

### 4 — a capture failure BSD mktemp will not produce

`TestQAChainedPrePushRefusesWhenTheCaptureFails` (arm 1) forced the pre-push
dispatcher's `mktemp` to fail by pointing `TMPDIR` at a directory that does
not exist. GNU coreutils' mktemp fails there. darwin's falls back, the
dispatcher succeeds, and all three of the test's assertions read a green push:
code 0, empty output, both stub hooks run. From
[ranger-base-e284p](ranger-base-e284p.md) (9f7bf897), which is the landing that
turned macos arm 1 red.

The product stayed fail-closed either way — what went unmeasured on darwin was
the GUARD, not the behaviour. The arm plants an `mktemp` that always fails on
the front of `PATH` now, which asks the dispatcher's question directly and on
every platform (mktemp failed, so refuse) instead of asking it through one
coreutils build's choices about a temp root.

It keeps [ranger-base-pgdh2](ranger-base-pgdh2.md)'s discriminator intact,
which was the thing to get right: the stub prints nothing, so with the mktemp
guard deleted `t` is empty, `cat >"$t"` fails on the empty filename, and cat's
guard refuses in its place — the pin then reds on the guard's own sentence,
exactly as that bead's mutation run found. MUTATION, MEASURED 2026-12-29: a
stub that exits 0 instead reds the arm at `could not capture the ref list`,
so the stub is what forces the refusal and not the fixture.

### Not closed here

- ranger-base-bvyr6
- ranger-base-0w5bl — the ten `TestQALandedCheck` arm-2 reds, which are GNU
  Make 3.81 and not a pin.
- ranger-base-ndp6t — the operator decision the parent bead waits on.
- ranger-base-ulp2a — the gap under family 2's first half, and the one that
  would let a fifth instance through: the carve-out probe table's WANTS are
  graded by no linux reader, only by the leg, which is how both that row and
  jyqk4's store-hooks row went stale invisibly. Filed with the measurement
  saying a reader is derivable for most rows and what the rest would need.
