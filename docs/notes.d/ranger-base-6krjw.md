# ranger-base-6krjw — the watcher half of the abstention pin reads per path now

`TestQAEveryWallMemberSeatRunRoutesTheAbstention`
(`internal/posse/wallseatabstain_qa_test.go`) has a watcher-run half — arm 3,
`wsaWatcherUnrouted`, landed under ranger-base-jqdm2 — and it asked whether the
function that READ a watcher's exit status calls `wwAbstainIfOutside` anywhere
in its body. That is the same per-function reading ranger-base-ussk1 replaced
in arm 1 a few hours earlier, with the same two escapes: a route written AFTER
the arm that compares the code, and one of two reads in one function left
unrouted while its sibling routes.

The order is not a new rule invented here. `wwAbstainIfOutside`'s own docstring
has said **CALL IT BEFORE ANY ARM READS THE CODE** since jqdm2 landed it, and
until this bead nothing read that sentence.

## What arm 5 grades

Narrower than arm 4's walk, because arm 3's site IS the status read: there is
no builder to step out of, no error-versus-output position, and no `Start` to
exclude.

- a watcher status is what `wsaWatcherSites` already calls a site — a LIVE
  `runWallWatch` whose value is used in place, or a receive from one of the
  file's `chan int` — bound to the name the read was assigned to.
- a failure that NAMES an open status, or that holds a read in its own
  arguments, must have had that status routed first on its own path.
- **routing is per NAME**, not per path-so-far: one route handed one of two
  codes closes that one and leaves its sibling open.

**No kill credit, and that is the one measured departure from arm 4.** Arm 4
must credit a kill past a drain or a hung seat the house ended abstains forever
(ADR 0097 D3's exit 3 nailed open). Nothing here needs it: `runWallWatch` runs
IN PROCESS, so a member holds no watcher to signal and can only kill the seat's
bwrap or its leader — and the watcher then writes its own `KILLED` line to the
pane, which `bgSeatStatusFromOutside` reads as words and refuses to abstain on.
Routing a status this house produced is therefore free here rather than fatal,
and the one live arm that kills its own bwrap routes on purpose
(`wallwatchlive_test.go:735`, whose comment says exactly that). If a watcher
fixture ever does need an exemption it goes to `wsaWatcherSiteRegister` with
its reason, as grokleader's row does for arm 2.

What it deliberately does not read, all under-grading and none of it
inventing: a status carried out of a closure by its RETURN value (arm 4 does
not grade a nested closure either); a code read through a copy under another
name; a read inside a loop, which is not carried out of it and stays arm 3's
reading; a read bound to no name, except where it sits in a failure's own
arguments — so a read in an `if` or `switch` CONDITION is not seen at all, the
same boundary arm 4 draws when it declines to read a guard.

## One walk, not two

`wsaGradePaths`' control flow is now `wsaScan`, a generic walk both per-path
arms drive through a `wsaPathHooks` of fork/merge/apply/grade. Arm 4's own
reading is byte-identical across the refactor — 15 failures graded, 1 credited
to a drained kill, 0 findings, same as the day ussk1 landed it — and the
argument for one walk is `wsaSeatRe`'s: two walks would be two answers about
what a path is.

## What it found, and what the rule is worth

MEASURED 2026-12-27 on this box (linux 7.2.15-1-omarchy, go1.27.3) over the
member set: **8 failures naming a watcher's own status, every one of them
routed first, 0 findings** — which is what ranger-base-6krjw was filed saying
(all 9 watcher-run status sites have distinct owners and 8 of 9 route, the
ninth being the criterion's own pin). So there is no live escape and this was a
surface, as filed.

Nine mutants, each planted alone over the restored tree
(`go test ./internal/posse -count=1 -run
'TestQAEveryWallMemberSeatRunRoutesTheAbstention|TestQAWallMemberAbstentionRuleMatchesWhatItClaims'`):

| mutant | live arm | planted arm |
|---|---|---|
| the route moved after the comparison, in a live member | RED `wallwatchlive_test.go:457`, **arm 3 GREEN** | GREEN |
| a second unrouted read beside a routed one, in a live member | RED `wallwatchlive_test.go:302`, **arm 3 GREEN** | GREEN |
| the order dropped — a route anywhere in the body closes every read | RED, 0 graded | RED, 10 rows |
| routing read as a path bit, not per name | **GREEN** | RED |
| the merge's `routed` AND read as OR | **GREEN** | RED |
| every failure after a read graded, not the ones that name it | **GREEN** | RED, 5 rows |
| a rebinding no longer clears the status | **GREEN** | RED |
| a read in a failure's own arguments no longer graded | **GREEN** | RED |
| the criterion escape gone | **GREEN** | RED |

The first two rows are the bead: each escape, planted in a live member, reds
arm 5 at its own line while arm 3 — the reading that was there — stays green.
The other seven leave the live member set GREEN and are held only by the
planted table, which is why each of its rows asserts the GRADED count and not
only the findings: with the reading broken, a rule that finds nothing looks
exactly like a tree that is clean.

The criterion escape is the honest odd one out. It grades nothing on today's
tree — the criterion's own pin (`TestLiveWallWatchReadsAnOutsideKillAsNothing
Measured`) carries its status out through a closure return, which this walk
does not follow, so arm 5 never reaches it — and it is kept because its REASON
is unchanged: a pin whose subject is the decision is grading the rule rather
than spending it. The planted row is what holds it.

## A count this bead did not change but did re-read

The census now logs 57 members in 24 files and 6 un-gradable member tests,
against the 55 and 5 the floors' comments quote from 2026-11-22. The floors are
well under both and nothing about them moved here; the tree gained members.
