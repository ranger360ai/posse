# The renderer's arguments are a register now, not a call (ranger-base-2u7r8)

From ranger-base-khqkj's work on the latent arm of
`internal/posse/seatbeltcarveout_qa_test.go`. Nothing shipped was wrong and
no verdict in that file moved: this is a premise guard that could not see
two of the blocks whose premise it guards.

`sbWallSays` answers one question — "a plain write at this path" — by reading
the writable set and the carve-out, with no sandbox kernel at all.
`sbUnmodelledBlocks` censuses that carve-out field by field, so a block added
to `SeatbeltCarveOut` tomorrow cannot join the render while the predicate goes
on answering over a profile it no longer describes. Two of the renderer's
write blocks are not carve-out fields: `siblings`, the atomic-write sibling
regexes, and `createOnly`, the create-only literal allows. They are
ARGUMENTS, and the call that passed `nil` and nothing for them spelled that
at the call site, where no census could read it.

## What landed

The arguments are data. `sbProfileArgs` holds all five, its `render` method
is the file's only `SeatbeltProfile` call, and `sbProfileArgsReads`
classifies every field by the same rule `sbWallSaysReads` uses — read by the
predicate, or registered with the reason it needs no reading, with a
write-relevant unread field that is non-empty a premise gone.
`sbUnmodelledArgs` is the predicate. `sbArgsFor` is the one producer, so the
want-pin grades what `sbTry` actually passes and not a second spelling of it.

Of the two shapes the bead named, this needs neither: `sbTry`'s signature is
unchanged, because the one call site became the one constructor, and no block
comment is read back out of the profile text.

## MEASURED 2026-12-29, linux/amd64, go1.27.3, this box

Each mutation planted on its own against the fix, by
`/tmp/.../mutate-2u7r8.sh` (scratch; the plants are one `sed` each and are
restated below), run as
`go test -count=1 -run 'TestQASeatbeltProfileTakesTheArgumentsTheCensusKnows|TestQAUnmodelledCensusesNameAnUnreadWriteBlock|TestQAProbeTableWantsAreTheRenderedSetsOwnAnswer' ./internal/posse`:

| plant | verdict |
|---|---|
| a sibling regex passed by `sbArgsFor` | RED, all three arms named |
| a create-only literal passed by `sbArgsFor` | RED, all three arms named |
| a field added to `sbProfileArgs`, classified nowhere, not passed by `render` | RED in all three pins |
| a sixth positional parameter on `SeatbeltProfile` | the COMPILER, 11 call sites in this package |
| the renderer's two `[]string` parameters SWAPPED | GREEN here; 10 other seatbelt render tests in this package RED |
| a sibling regex passed, with the new census arm cut out of the want-pin | GREEN |

Before the fix, both live blocks were absent on every arm — the bead's own
reading, re-confirmed: walled renders Deny=17, Seal=3, Keep=2, and
`siblings`/`createOnly` empty on walled, control and storegit alike. So no
row's answer changed and none could have.

## What this does not close, and why it is not built

Row 4 is the honest limit of the signature pin
(`TestQASeatbeltProfileTakesTheArgumentsTheCensusKnows`): the compiler, not
that pin, is what stops a sixth block arriving unnoticed, because every call
site stops building. The pin's own two contributions are the signpost — a
compiler error names an argument count and says nothing about a register two
files away, and whoever adds the block is exactly the reader who has to
classify it — and the tie between `sbProfileArgs`'s field count and the
renderer's arity, which row 3 shows compiles clean and reds only here.

Row 5 is a shape neither census can reach at all: with the two `[]string`
parameters swapped the type list is byte-identical, every caller compiles, and
each set lands in the other block. A reader that can tell those two apart is
one that reads the profile TEXT, which is the second seatbelt this file's own
comment says not to build — and ten render tests in this package already red
on it, which is where that claim belongs.

Row 6 is the ordinary property of any check: cut the arm out and the arm is
gone. The two censuses are complements, not redundancy — the want-pin runs
them over the live fixture, where they are silent by design, and
`TestQAUnmodelledCensusesNameAnUnreadWriteBlock` plants each arm so that
silence is graded rather than assumed.
