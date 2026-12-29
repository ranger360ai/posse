# Two pins that graded nothing where it counted (ranger-base-khqkj)

From ranger-base-evjls' verify of four closes. Both findings are in test
files; no production code was implicated and nothing shipped was wrong. What
was wrong is that two pins reported green over the exact thing their close
said they held.

## Finding 1 — a doc pin green over the page it was written for

`internal/treepins/releaseversiondoc_qa_test.go` holds README.md and
INSTALL.md to what `posse version` prints per route (ranger-base-orzjg). Its
arm 1 asks that no bare-render promise stand without the route that produces
it, and its head comment said INSTALL.md's historical paragraph "named neither
`go install` nor `@latest` anywhere near its Verify".

It did. The paragraph above that Verify reads "`@latest` installs the newest
release tag", and `@latest` is one of arm 1's route tokens.

MEASURED 2026-12-29, linux/amd64, go1.27.3, this box — with INSTALL.md ALONE
restored to 62aedfbe (the commit before the fix) and nothing else changed:

    go test -count=1 -run TestReaderDocsSayWhichRoutePrintsTheBareVersion ./internal/treepins
    ok    github.com/ranger360ai/posse/internal/treepins  0.012s

All three surfaces passed. Arm 2 did not reach it either: it asks for the
download route beside a sha render anywhere on the surface, and INSTALL's brew
Verify, 237 lines earlier, already did that and was never touched by the fix.
So neither arm reached the false sentence the whole bead was about — ", which
is how a release install reads".

**Why nobody saw it.** The negative control was a hand-copy. It retyped the
Verify and truncated the paragraph above it to "currently `v0.6.0`, which
trails `main`." — dropping the `@latest` clause, which is the one clause the
real file passes arm 1 on. So the control failed arm 1 while the file passed
it, and the two could not disagree out loud. A judge that reads files and
controls that read excerpts never can.

**The fix, in two parts.**

1. The controls read the pre-fix bytes out of `62aedfbe` (`rvdHistorical`,
   `git show <sha>:<path>`), whole, and the failure is fatal rather than a
   skip: a tree without that object is a tree where the control proves
   nothing. ci.yml checks out at `fetch-depth: 0`. It is not a committed
   fixture because the bytes are already committed, and `git show` cannot
   drop a clause.
2. Each control asserts WHICH arm rejected it, by the arm's own message
   (`rvdArmRouteUnnamed`, `rvdArmDownloadUndocumented`,
   `rvdArmWrongRouteNamed`). A control that reds on the wrong arm measures
   nothing about the arm it is named for, which is how this went a whole bead
   unnoticed.

And arm 3, which is what actually catches the page: **a bare-render promise
may not be attributed to the DOWNLOAD route.** With it, the real pre-fix
INSTALL.md reds, naming the clause.

Asserting the arm left arm 1 with no control, since the row that used to be
its control is arm 3's now. It has one again, and it is SYNTHETIC on purpose:
no page this tree ever shipped promised the bare render with no route named
near it, so there is no file to read it out of. That is the honest version of
what the old arm-1 control was pretending to be.

Two notes on the shape, because both were decisions.

*Not the widening the verify proposed.* The verify offered "require the
qualification in the promise's OWN paragraph" and said the shipped text
already satisfies it. MEASURED 2026-12-29: it does not. The shipped INSTALL
Verify paragraph (lines 473-476) carries `@main` and no other route token; the
qualification it was credited with ("That bare number is this route's render
and no other") is the NEXT paragraph. Narrowing arm 1's window that way would
red the shipped page.

*Paragraph-wide, not sentence-wide,* and that costs something: a promise
paragraph may not name the download route at all, even to contrast with it
correctly. Sentence-wide would red the historical Verify too (the clause and
the promise are one sentence) and would allow an in-place contrast — but it
misses the same claim spelled across a period, which the control table now
carries as a row. Both shipped pages already put the contrast in its own
paragraph, so the wider arm costs them nothing, and that is the shape the
pages were fixed into.

Not closed here:

- ranger-base-wyoz5

## Finding 2 — a register whose stale half pardoned nothing

`internal/posse/seatbeltcarveout_qa_test.go`'s `sbNoSubjectRows` names the
probe rows whose `want` is not one path's verdict, with a reason for each.
`TestQAProbeTableWantsAreTheRenderedSetsOwnAnswer` red both ways the register
documents: a row unregistered and with no subject, and a row registered that
has one.

It did not red the third: a key naming no row at all. The map is consumed by
lookup inside the row loop, so a key nothing matches was never read.

MEASURED 2026-12-29, this box — with `"a row that left the table": "nothing
pardons anything here"` added and nothing else changed, the pin stayed GREEN:
25 rows, all PASS, 0.02s.

That is the house rule from ranger-base-q8dhm: a register's stale half must be
as loud as an unregistered site, or it decays into sentences about code that
left. The `what` strings are the key set, so the fix is a post-loop check that
every key was consumed. Recorded outside the subtest, so a `t.Parallel` added
to those rows later cannot race it. With the key planted it now reds and names
the key; with the key gone the pin is green again.

## The latent arm, taken in the same pass

`sbWallSays` answers "a plain write at this path" by reading three blocks of
the render — the writable allow, Deny/Seal, and Keep's literal re-allow. The
renderer has more that it does not read, and the pin's premise guard asserted
only that Deny, Seal and Keep are non-empty.

MEASURED 2026-12-29 over the live fixture, all three arms: walled renders
Deny=17, Seal=3, Keep=2, with Narrow=0 and DenyAll=0; control and storegit
render an empty carve-out whole. So every row grades correctly today and no
row's subject is reachable by an unmodelled block. The arm nothing held is
that this stays true — a fixture that gained a claude runtime grant would
render Narrow lines, and the predicate would answer over a profile it no
longer describes, silently.

The premise is now a CENSUS rather than a list of two. `sbWallSaysReads` maps
every field of `SeatbeltCarveOut` to what the predicate does with it — read,
not-read-and-write-relevant, or not-read-and-not-about-a-write — and
`sbUnmodelledBlocks` reds a field that is in no row, as well as a
write-relevant unread field that is not empty. A hand-written list of the two
would go stale the first time a field is added, which is the defect this same
bead found one register over.

It earned itself immediately: the first run named `ReadMaskDir`, a field the
verify's own list of three did not have. (It is read-only and bwrap-only, so
it needed classifying and not reading.) The verify's list also missed
`DenyAll`, which is write-relevant and rendered LAST, so it outvotes Keep's
re-allow — the one unread block that could have made a `sbAllow` row wrong.

What the census cannot see: `SeatbeltProfile`'s `siblings` and `createOnly`
are not carve-out fields at all. `sbTry` renders
`SeatbeltProfile("developer", w, nil, carve)` and passes neither, and a census
over the struct has no way to learn that the call changed. A sibling regex or
a create-only literal added there is the one shape of this hole left open.

Not closed here:

- ranger-base-2u7r8

## Not filed, and why

The pins' Keep-is-below-the-deny assumption IS witnessed, so it is not a gap.
MEASURED 2026-12-29 by moving the Keep allow-block above the deny block in
`SeatbeltProfile`: `TestQAProbeTableWantsAreTheRenderedSetsOwnAnswer` stays
green (it reads the sets, not the text), and
`TestQAStateDirIsDeniedWholeAndTheAuditLogsSurvive` — same file, same arm —
reds on "the audit-log allow must come AFTER the state deny". Another arm
answers that question.
