# ranger-base-ussk1 — the member-set abstention pin reads per path now

`TestQAEveryWallMemberSeatRunRoutesTheAbstention`
(`internal/posse/wallseatabstain_qa_test.go`) asked whether the function that
RAN a seat calls `bgSeatAbstainIfOutside` anywhere in its body. A runner that
routes on one exit path and reads the seat's own status on another satisfies
that and is green — which is ranger-base-3shug, measured: one runner, two
exits, one router, and a P1 `-l code` wall regression charged by ADR 0088 D5's
ratchet to a landing that compiles no wall.

ranger-base-3shug fixed that one runner and pinned its own file per path
(`TestQABwrapGitRefsSeatRunnersRouteEveryPathThatReadsASeatsOwnStatus`,
`internal/posse/bwrapgitrefsaccount_qa_test.go`). This bead is the same reading
over the other 32 seat runs — the ones no per-path rule had ever seen.

## What the walk grades

A failure is graded when it NAMES the seat's status, and the status is the
ERROR a seat run produced:

- a seat run is `Run`/`Wait`/`Output`/`CombinedOutput` on a command built from
  a bwrap literal, or on the result of a BUILDER — a func literal that holds a
  bwrap literal and runs nothing, which is the same builder `wsaSeatSites`
  already steps out of. `Start` is not one: it answers whether fork/exec
  worked and never carries a wait status.
- the error and not the output. The output is in hand on BOTH arms of
  `if out, err := walled(…).CombinedOutput(); err == nil { … } else { route }`,
  and only one of them has a status anybody may route.
- a status handed down a channel is followed: `done <- cmd.Wait()` makes
  `done` a status channel, so `case werr := <-done:` binds one and a bare
  `<-waited` inside a failure's arguments is one.
- `bgSeatAccount(…)` in the arguments counts, which is `bgaAccountFails`' own
  key.

A graded failure must have been preceded ON ITS OWN PATH by the router, or by
a kill in a select's `default` clause past a receive of the status — the only
spelling in Go of "this test ended something it had just found alive", whose
status is OURS and must never route.

Two things the walk will not do, both the strict direction: a failure guarded
by a status it does not name is not graded, and a `break` out of a switch or
select clause ends that clause rather than carrying its routing past the
switch. Neither costs a reading on today's tree.

One thing it DOES do that `bgaAccountFails` does not: a branch that ENDS the
path does not dilute the ones that fall through. `select { case <-done: route;
case <-time.After(90s): kill; t.Fatalf }` followed by `if cerr != nil { … }` is
reached only by the routed arm, and a strictly one-way walk reds it.

## What it found

MEASURED 2026-12-27 on this box (linux 7.2.15-1-omarchy, go1.27.3) over all 33
seat runs in the member set: 15 failures graded, 1 credited by a drained kill
(`bgLive.packUnderALiveSeat`'s deadline), and ONE finding —

    wallabsentmask_qa_test.go:223 (a func literal, t.Fatalf)

`TestLiveBwrapAbsentSSHDirMasksAKeyTheHostWritesAfterLaunch`'s `read` runner
polls for the seat's `up` file and, in the same loop, offers

    case werr := <-done:
        t.Fatalf("the seat exited (%v) before signalling at %s; it never
                  reached the read: %s", werr, up, out)

while routing at its foot, after the go-ahead. A seat the box SIGKILLs before
it writes `up` arrives on that case — silent, 128+9 — and the fatal reports it
as the seat ending on its own: ADR 0097 D3's exit 1, and a P1 against whoever
landed last. ranger-base-3shug's shape, in a second file and a second
persona's test, found by reading. Nothing kills the seat on that path, so
routing it is honest; the loop's own deadline, which does kill, keeps its
status unrouted and says so.

With the route added the whole-set reading is 0 findings.

## What the rule itself is worth

Nine mutants, each planted alone over the restored tree and run as

    go test ./internal/posse -count=1 -run \
      'TestQAEveryWallMemberSeatRunRoutesTheAbstention|TestQAWallMemberAbstentionRuleMatchesWhatItClaims'

| mutant | live arm | planted arm |
|---|---|---|
| the fix reverted | RED `wallabsentmask_qa_test.go:235` | RED |
| the terminating-branch merge gone | RED `wallclaudeprojects_qa_test.go:460` | RED |
| the drained-kill credit gone | RED `bwrapgitrefslive_test.go:904`, credited 0 | RED |
| a kill credited WITHOUT the drain | **GREEN** | RED |
| `Start` read as a status verb | RED, 7 runners, 22 graded | RED |
| the output read beside the error | RED `mcpstrict_live_test.go:146` | RED |
| the status read body-wide, not per path | RED, 18 runners, 36 graded | RED |
| the criterion escape gone | RED `bwrapgitrefslive_test.go:1059`, `:1066` | RED |
| nested closures graded here | **GREEN**, 16 graded | RED |

The two the live member set cannot grade are why arm 4's planted table asserts
the GRADED and CREDITED counts and not only the findings. The drain is the one
that matters: a rule crediting ANY kill would have called the pre-fix wait's
status ours — it killed a pid that had been dead for 28 seconds — and passed
the thing it was written for. The closure one is a false GRADE rather than a
false red today: descending into `mcpstrict_live_test.go`'s `run` closure
grades its `t.Fatal(err)` against a path state that is not that closure's, and
it passes only because the outer path happens to be routed by then.

## One local variable called `f` reddened four other files

Worth knowing before the next AST pin is written here. The first draft of
`wsaGradePaths` wrote `cur = f` in its walk, and that made
`TestQAEveryLaunchLineAssertionReadsBothPlacesTheLineLandsIn`
(`internal/treepins`) red on `detection_qa_test.go`, `pidchannel_qa_test.go`
and `reporteddetection_qa_test.go` — three files this bead did not touch.

`llStrings` builds a name→string env out of every ValueSpec and AssignStmt in
internal/posse, function locals included, keyed on the bare identifier; a name
with one distinct resolving value is in it. `f` was already in the env as
`"fake-list.json"`, so `cur = f` gave `cur` a second value and dropped it —
and that one departure moved the fixpoint enough that `ladder`,
`rexCodexFlags` and three more entered the env as `"-s workspace-write"`,
putting four more assertions in scope.

The green here was bought by renaming the local to `nxt` and taking the two
other ident-to-ident copies out (`cur := in.fork()`, `c2 := cur.fork()`),
which is not a fix for anything. The defect is ranger-base-j1klo; the rule for
anyone writing in this package meanwhile is that a short local name is part of
another pin's vocabulary, and `make treepins-check` is where you find out.

## The watcher half is the same class and is NOT fixed here

Arm 3 (`wsaWatcherUnrouted`, ranger-base-jqdm2) reads `wwAbstainIfOutside` over
the innermost function too, so a route written AFTER the status read, or one of
two reads in one function left unrouted, is green there. MEASURED 2026-12-27:
no member takes either shape today — all 9 watcher-run status sites have
distinct owners and 8 of the 9 route, the ninth being the criterion's own pin.
The surface is real and the measurement is clean, so it is a bead and not a
silent extension of this one: see ranger-base-6krjw.
