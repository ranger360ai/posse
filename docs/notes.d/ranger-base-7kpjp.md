# ranger-base-7kpjp — an outside kill a chatty seat cannot abstain on, and the half of its account the bead never got

Two halves of one incident, filed together because the first is why the second
could not be diagnosed. Found by holden verifying ranger-base-3shug in ADR
0097 D1's venue: `scripts/posse-wall-check` red with

    FAIL TestLiveBwrapWithoutHideReachesTheRuntimeDir:
    bwraphide_qa_test.go:352: bwrap [--die-with-parent --ro-bind / / …]:
    exit status 137

and nothing else. 137 is 128+SIGKILL — a seat the box ended — and ADR 0088
D5's ratchet files that as one P1 `-l code` bead against whoever landed last,
which on that run had compiled no wall at all. It is the sixth shape of that
class (ranger-base-a688i, -w6kke, -axt1f, -s9h52, -3shug are the five before
it) and the first in a runner that ALREADY routes the abstention, so neither
ranger-base-ussk1's per-path rule nor ranger-base-3shug's unrouted path would
have caught it.

Everything below was MEASURED 2026-12-27 on this box: linux 7.2.15-1-omarchy,
go1.27.3, bubblewrap 0.13.1, uncaged, both suite slots free.

## Half 1 — the account's other half was behind the newline

`internal/posse/bwraphide_qa_test.go:305`, reported at its caller's line
because `bhLive.probe` calls `t.Helper()`:

    t.Fatalf("bwrap %v: %v\n%s", argv, err, out)

`evidence()` carries the first `file.go:NN:` line and nothing after it (ADR
0097 D3), so `out` — the seat's own words, the only account of WHY, and
unreproducible once the red has gone — was dropped in transit. The status was
on line 1 and arrived; the words did not.

### Why no pin saw it

`internal/treepins/wallmemberaccount_qa_test.go` is the whole-set census for
exactly this class, and its arm 2's subject is an ACCOUNT: a value one of the
house folds produced, by four routes (a runner's last string result, a folded
local, an inline fold, a parameter). A message that renders the seat's STATUS
and the seat's WORDS as two separate raw arguments carries an account too — it
is `bgSeatAccount`'s own pair, written out by hand — and no route of that key
can see it. Arm 1 was satisfied (it asks only that the child's error be
rendered SOMEWHERE) and arm 2 graded nothing, so the seam between the two arms
is where the message sat.

The per-file rule the bead named
(`TestQABwrapGitRefsFailuresSpendTheirFirstLineOnTheCause`, which forbids a
newline in any testing format string in `bwrapgitrefslive_test.go`) is
stricter, and reads one `bgaSubject` const.

### The census, re-taken

The bead's figures were a grep's: 26 files, 23 carrying a newline-bearing
format string, 193 occurrences. Read with `go/parser` over real top-level
`FuncDecl`s the member set is **24 files and 57 members**, with **178**
newline-bearing testing format strings in **22** of them. The difference is
the planted `func TestLiveWallX` fixtures inside raw string literals in
`wallseatabstain_qa_test.go` and `wallmemberaccount_qa_test.go`, which a text
scan counts as member declarations. 24 is the number
`wmaMemberFiles`/`wsaMembers` have read all along.

Those 178 are why the wide rule is not available — the head comment of
`wallmemberaccount_qa_test.go` carries ranger-base-s9h52's own reading of it
and of why narrowing by prose shape does not converge.

### The rule: arm 8

`TestQAEveryWallMemberRawSeatPairLandsOnTheFirstLine`. In a frame that runs a
bwrap seat, a message that renders the seat's status AND its raw words must
put the later of the two on the line a bead gets. It asks nothing about
whether a first line is a good one:

- a message that renders the status and no words is arm 1's business;
- a message that renders the words and no status is not reporting the run.

The second exclusion is what keeps `wallclaudesessionstate_qa_test.go`'s nine
`…\n script: %s\n out: %s` rows out: their `%v` is a host `os.ReadFile`'s
error, their first line carries the whole finding, and `out` behind it is
supporting. **The frame is the unit** and that is what distinguishes them: the
status is read in the message's own frame — a FuncDecl body or a FuncLit body,
never descending into a nested closure — because `err` is a name a host read
rebinds in the same test. The LAUNCH is read over the enclosing FuncDecl, for
`wmaUnfoldedLocals`' reason one key over: `mcpstrict_live_test.go` launches
its seat from a builder closure, and a frame-scoped launch would miss it.

Measured over the member set: **24 seat-running frames, 7 findings**, in six
files.

    internal/posse/bwraphide_qa_test.go:305        bwrap %v: %v\n%s
    internal/posse/bwraptmp_qa_test.go:354         bwrap %v: %v\n%s
    internal/posse/wallseatwall_qa_test.go:475     bwrap %v: %v\n%s
    internal/posse/sshidentity_qa_test.go:417      bwrap: %v\n%s
    internal/posse/mcpstrict_live_test.go:141      CONTROL: …(ADR 0080 D19): %v\n%s
    internal/posse/wallruntimeconfig_qa_test.go:322  …read-only under the rendered wall: %v\n%s
    internal/posse/wallruntimeconfig_qa_test.go:665  …(the seatbelt reading): %v\n%s

All seven are folded into `bgSeatAccount(err, string(out))` in this landing.
mcpstrict's is the one that needed more than a fold: its claim is 175
characters of prose, so the account went in front and the claim behind the
newline, where D3 says prose costs nothing.

**And one the arm cannot see**: `bwraphide_qa_test.go:415`, the same shape in
the same file, whose `run` closure calls `exec.Command(args[0], args[1:]...)`
— a VARIABLE program. That is the blind spot arm 1 shares and
`wsaVariableCommandRegister` registers one pin over; it is folded here anyway
because it is the same defect, and the arm reports 7 rather than 8 because of
it.

### What floors it

The findings go to zero when the tree is clean, so a floor on them would be a
floor on a defect. What goes to zero when the KEY breaks is how many
seat-running frames it can see — a frame that launches a bwrap seat and binds
both its words and its status — and that is a property of the member set and
not of anybody's prose. Floored at 16 over 24.

`TestQATheWallMemberRawPairRuleMatchesWhatItClaims` (arm 9) is the hermetic
half: ten planted rows through the same reader, each asserting the graded
messages AND the frame count, with the negative cases that decide the rule —
a frame that runs no seat, a status bound in another frame, a builder closure,
words with no status, a status with no words, quoted words, unescaped words in
front of the status, an indexed verb.

## Half 2 — the abstention cannot fire for a seat that talks

`bgSeatStatusFromOutside` was a conjunction: the seat said NOTHING **and** a
supervisor's signal ended it (128+9, 128+15, or bwrap itself signalled).
`bhLive.probe` routes the abstention before its fatal, so the criterion WAS
asked and answered false — and the only conjunct that can have declined is
the silence one, because 137 satisfies the other two. So `out` was non-empty.

And it would be. The probe's script echoes one line per endpoint:

    for p in "$@"; do … echo "$p=$st" ; done
    echo "DBUS=…" ; echo "SSH=…"

Six sockets, a FIFO and two env lines. **A seat the box ends partway through
that loop has said something, so the conjunction is unreachable for it.**
ranger-base-evx07 measured the criterion on seats that print NOTHING; a seat
that prints as it goes was never in that measurement. It is not one member's
fixture either: `wallunixlive_test.go`'s signal-scope seat runs a whole `go
test -test.v` inside the wall.

### Widening the criterion is refused by a live member

MEASURED, and this is what decided the shape. Drop the silence conjunct from
the shared core — both doors at once — and
`TestLiveWallWatchKillsASeatItsBwrapLeftRunning/its_bwrap_is_killed_under_a_live_leader`
becomes a permanent SKIP:

    wallwatchlive_test.go:743: NOTHING MEASURED: the watcher exited 137, and
    the pane holds "posse wall-watch: KILLED seat seat-o: its bwrap (pid …)
    ended with the seat's leader (pid …) still running, …"

That arm EXPECTS 137 — its leader was alive when its bwrap died — and the
watcher's own `KILLED` line is what says so. Abstaining there is ADR 0097 D3's
exit 3 nailed open, the one direction D5's ratchet cannot see, which is
ranger-base-3shug's own warning. So the answer is not a widening.

### The split: whose words they are

What the SEAT door is handed is the output of the process that DIED. A
supervisor's signal says that run did not finish, so whatever it managed to
print is a partial reading and not an answer about the wall. What the WATCHER
door is handed is a SURVIVOR's pane: `runWallWatch` returned a value and wrote
its own verdict into it, so there words mean the supervisor explained the
death and a member can read it.

    bgSupervisorSignal(code, signalled)   the signal half, shared, spelled once
    bgSeatSaidNothing(out)                the silence half
    bgSeatEndedFromOutside(err)           the seat door: the signal alone
    bgSeatStatusFromOutside(code, …, out) the watcher door: both

`bgSeatEndedFromOutside` loses its `out` parameter, because it no longer reads
it. `bgSeatAbstainIfOutside` keeps both: the words are what the NOTHING
MEASURED line carries.

MEASURED, with the silence conjunct dropped from the seat door alone: the
whole member set stays green — **57 PASS, 0 SKIP, 0 FAIL, 85.2s** against an
**88.8s** baseline of the same 57, `go test ./internal/posse -count=1 -run
'^Test(QA)?Live(Bwrap|Wall)'`. The only reds were two rows of the criterion's
own hand-built table, which are the claim being changed.

### What now holds the other direction

The silence conjunct was also a second line of defence against abstaining on a
status THIS test produced: a seat killed at our own deadline is ours, and
routing it would read every real hang as an outside kill. The first line of
defence is the per-path rule — `bgaAccountFails` and `wallseatabstain_qa_test.go`'s
arm 4 refuse a path that both kills the seat and routes — and it is now the
only one. Under ranger-base-ussk1, a mutant that credited a kill of ANY
spelling left the live member set green, so no routed path in the set has a
kill of any kind before it. A new deadline branch that kills and then routes is
the shape to refuse, and that pin is where it is refused.

### The residual on the watcher door

The pane carries the watcher's words AND its bwrap's, the seat inheriting
those fds, so a watcher-run seat that CHATTERED would defeat the silence half
there exactly as the probe defeated it in the seat door. No member runs a
chatty seat under a watcher — every one of them writes to a file and says
nothing on the pane — so there is nothing in the tree to measure it on. It is
stated in `bgSeatStatusFromOutside`'s own comment rather than filed.

## What was mutated

Ten mutants, one at a time over a pristine copy restored by `cp` with md5
checked on both sides, each graded by the arms it is written for:

    M1   bwraphide:305's fold reverted            RED, arm 8 at that line, 1 finding
    M2   sshidentity:417's fold reverted          RED, arm 8 at that line
    M3   mcpstrict:141's swap reverted            RED, arm 8 at that line
    M4   the frame scoping dropped to the
         enclosing FuncDecl's body                RED, arm 9's frame counts, two rows
    M4b  wmaFrameChild descending into a
         nested closure                           RED, all NINE wallclaudesessionstate
                                                  rows become findings, 38 frames
    M5   the launch requirement dropped           RED, arm 9's no-seat row, and the
                                                  live set grades git's own messages
    M6   the folded-account escape dropped        RED, arm 9's witness row
    M7   the LATER of the two not the key         RED, two of arm 9's rows read no cause
    M8   the silence conjunct restored to
         the SEAT door                            RED, the three chatty rows of the
                                                  criterion's own table
    M9   the silence conjunct taken off the
         WATCHER door too                         RED, the pane row of the same table

M4b is the one worth keeping: M4 alone reds only the planted rows, because
`wmaInspectFrame` already stops at a nested literal whichever body it is given
— so the claim "the nine rows are not graded" is witnessed by M4b and by
nothing else.

M6 needed a fixture before it would red at all. The account routes and the raw
pair are mutually exclusive over every shape the tree has: a folded account
has the status INSIDE the fold, so there is no raw status argument left for
arm 8 to find. The one shape that distinguishes them is an account in front
and the pair repeated behind it, which is arm 9's own row rather than a
member's.

## Not closed here

Nothing.
