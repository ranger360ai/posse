# ranger-base-3shug — the ready wait was the exit path that never routed

Wall pins went red at tree `51d58d66382a` with one member failing:

    bwrapgitrefslive_test.go:827: the walled seat never came up (no
    …/wt/.ready after 30s): exit status 137, and the seat said NOTHING

Silence and 128+SIGKILL is the exact conjunction `bgSeatEndedFromOutside`
exists to ABSTAIN on (ranger-base-evx07, ADR 0097 D3's exit 3). It reached a
bead as a RED anyway, and ADR 0088 D5's ratchet charged it to the newest
landing in the window — a freeze-label change that compiles no wall at all.
That is the fifth time this class has done that; the four before it are
ranger-base-a688i, -w6kke, -axt1f and -s9h52.

## What was wrong

`bgLive.packUnderALiveSeat` had TWO exits and only one of them routed.

    cmd.Start()
    for { if .ready exists { break }            ← exit A: no router anywhere
          if past 30s { Kill; Wait; Fatalf } }
    pack-refs; release
    err := cmd.Wait()
    bgSeatAbstainIfOutside(…, err, …)          ← exit B: the router
    return err == nil, bgSeatAccount(err, …)

A seat the box ends before it writes its ready file never reaches exit B. The
poll watched the FILE alone, so the death went unread for the remaining 28
seconds; the `Kill` then landed on a pid that had been dead that long, and
`Wait` handed back the corpse's own `exit status 137` — bubblewrap's
`propagate_exit_status` rendering its SIGKILLed sandbox child — which the
fatal reported as an answer about the wall.

Both pins over this were green throughout, and correctly so by their own
keys: `TestQABwrapGitRefsFailuresSpendTheirFirstLineOnTheCause` and
`TestQAEveryWallMemberSeatRunRoutesTheAbstention` read whether the enclosing
FUNCTION calls `bgSeatAbstainIfOutside`. `packUnderALiveSeat` did.

## The fix

`cmd.Wait` runs from the start, in a goroutine, and its status is a case of
the same `select` as the poll. That is what tells the two outcomes apart, and
no reading of a status can:

* the seat **ended on its own** before `.ready` — the status is its own, so
  the abstention is this path's too, and anything else still reds;
* the seat is **still running** at the deadline — the one case this test
  kills, and the status after that kill is OURS. It must never route: a
  silent `signal: killed` there is a hung seat we ended, which is the red the
  wall check is for, and reading it as an outside kill would abstain on every
  real hang forever.

The deadline branch drains the status channel non-blockingly before it kills,
because a seat that died in the same instant the deadline fired is still a
seat that died and `select` picks between two ready cases at random.

## The reproduction, and the pin

MEASURED 2026-12-27 on this box (linux 7.2.15-1-omarchy, bubblewrap 0.13.1,
go1.27.3, 16 cores), uncaged, in ADR 0097 D1's venue, measuring — the probe
is a seat that kills itself silently before it can write its ready file,
`inner` replaced for one run by `exec sh -c "kill -9 $$"`:

| source | T4/T4e |
|---|---|
| pre-fix | FAIL, 30.04s, `bwrapgitrefslive_test.go:827: the walled seat never came up (no …/.ready after 30s): exit status 137, and the seat said NOTHING` |
| fixed | SKIP, 0.04s, `NOTHING MEASURED: exit status 137, and the seat said NOTHING — the seat was to hold at its ready file for an outside pack-refs --all --prune (t4e) …` |

The pre-fix row is the bead's own line to the character and the line number,
which is what says this is that red and not a neighbour of it.

Without that plant the pre-fix tree is GREEN over all six
`TestLiveBwrapGitRefs` members in the same venue — the routed branch is
reached only by a real silent supervisor kill, which no fixture manufactures
inside a runner. So the routing has no observable and the pin is a source
pin: `TestQABwrapGitRefsSeatRunnersRouteEveryPathThatReadsASeatsOwnStatus`
(`internal/posse/bwrapgitrefsaccount_qa_test.go`) reads the routing arm's rule
PER PATH, walking each runner's statement lists one way and crediting only
what preceded a failure on its own path.

**The kill is the rule's other half and `killed` demands a DRAIN.** A status
read after this test ended a seat it had just found alive is ours and must
NOT route. But the pre-fix wait killed too — unconditionally, at the
deadline, on a pid long dead — so a rule that credited any kill would have
passed the very thing it was written for. A kill in a `select`'s `default`
clause reached past a receive of the status has looked for the seat and not
found it; a kill anywhere else has not looked. That is the difference between
the two, and in Go it is the only spelling of it.

Graded by four mutants of the fix, each red at the line named and the control
green:

| mutant | verdict |
|---|---|
| the router taken out of the ready wait | RED at the `died before it came up` fatal, and at the `routed==0` control |
| the router moved in FRONT of the deadline kill | RED at the `never came up` fatal, "both killed the seat and routed" |
| the pre-fix wait restored whole | RED at that one fatal, with neither control satisfied |
| the drain `select` dropped | RED at the `never came up` fatal and at the `killed==0` control |

## Not closed here

* `ranger-base-ussk1` — the member-set pin
  (`TestQAEveryWallMemberSeatRunRoutesTheAbstention`) still keys per
  FUNCTION, so the other seat runs in the member set — 33 across the 16
  member files that run one, by ranger-base-k2quj's count — can escape it the
  same way. Whether this path walk generalises to them needs measuring rather
  than asserting: `wsaWrappedSeatRun`'s own docstring already measures one
  live wrapper arm that SIGKILLs its seat and must NOT route, or the wall
  check sits at exit 3 forever.
