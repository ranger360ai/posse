# Four guards nobody could see red (ranger-base-i2vhy)

*2026-12-28 · gwart*

ranger-base-wb1hn verified four closes and found five things. Four of them are
one shape: an invariant the code states in a comment, enforces in a line, and
that no test can see. The fifth is a decision and is not mine — it went to the
architecture lane as `ranger-base-iqzqb`.

All four invariants were MEASURED surviving their mutants before this landed,
on the crew box, 2026-12-28:

| where | the line | mutant | before |
|---|---|---|---|
| `scorecard.go` ReopensFromGit | `if scan != nil { return nil }` | `return out` | green |
| `scorecard.go` ReopensFromGit | `if commits < 2` | `if commits < 1` | green |
| `beadloss.go` readdsID | `return found \|\| run != nil \|\| scan != nil` | `return found` | green |
| a dispatch pass's heap | — | hold the history in `LostBeads` | green |

## Why all four hid in the same place

Three of the four say the same thing in different words: **a read that did not
finish is not a measurement**. The census answers a count or it answers
unknown, and the difference is the whole contract — `ScoreIssues` keys
`ReposWithHistory` on exactly that nil, and `Score.Metric` renders an unknown
as a ceiling (`N closed, reopens unknown → ≤N`) rather than as a clean
`N closed, 0 reopened → N`.

So the failure these guard against never looks like a failure. Drop the
truncation guard and the scorecard prints a number; drop the revision floor
and it prints a number; drop readdsID's fail-loud arm and the bead-loss alarm
goes quiet about a bead it could not check on. Every column stays plausible
and nothing on the page says the read was short. That is also why no fixture
had ever built the conditions: every ledger fixture in the package makes a
range that READS, and no fixture had ever put a line over `beadsLineCap` in
front of the reopen census or handed it a single-revision history
(`TestReopensFromGit` pins the ZERO-revision case, which is the case the floor
is not for).

The truncation guard's TWIN was already pinned, one file away
(`TestCensusDoesNotTruncateSilentlyOnAnOversizedLine` over `removedBeads`). The
shape existed; it had just never been applied to the second census.

## What the pins are

- `scorecardreopenguards_qa_test.go` — the two `ReopensFromGit` guards, each
  asserted twice: the census answers nil, and the metric line the scorecard
  would print says `reopens unknown`. The truncation fixture carries its
  oversized line from the FOURTH revision of five, which puts one reopen
  behind it and one ahead: under the mutant the partial count is
  `map[q-1:1]`, non-empty and missing a reopen, so it cannot be mistaken for
  "no history" or for the census. Each pin stayed green under the other's
  mutant.
- `beadlossreaddguard_qa_test.go` — `readdsID`'s two unreadable-range arms,
  mutated separately (`|| scan != nil` alone reds the git-error arm, `|| run
  != nil` alone reds the scan arm), plus `exemptRange`, which is where the
  cost lands: a false there is the census exempting a removal on the strength
  of a read that never happened. A bare `return found` does not compile, so
  the whole-line mutant must keep the two variables — a build failure is a
  VOID run, not a kill.
- `dispatchpassheap_qa_test.go` — see below.

## The pass-level heap pin, and why the walk pin was not enough

ranger-base-3ywg2 was a dispatch pass peaking near 3.0 GB. What landed for it
bounds one census WALK at 64 MB. Its acceptance asked for the other thing:
bound one PASS. MEASURED 2026-12-28, `grep -rn 'HeapSys' --include='*_test.go'
internal/posse cmd` named two walk pins and nothing else.

The outcome was never in doubt — the live ranger loop read 0.22 GB of peak RSS
over 47 minutes and many passes, against the 3.0 GB the bead measured. The
gap was the guard, and the mutation says exactly how wide it was: **one
discarded `gitBead(… log -p …)` added to `LostBeads` — a pass retaining its
history for no reason anybody would defend — takes the pass to 551 MB and
leaves `TestQABeadLossCensusDoesNotReadTheHistoryIntoMemory` GREEN.** A pin
whose subject is `removedBeads` cannot see a retention anywhere else in the
pass.

MEASURED 2026-12-28 on the crew box, over `blsFixture` (216 MB of `log -p`
over a 365 KB store in 300 commits, 900 lost beads named, 1 bead dispatched):

| | heap from the OS | peak RSS |
|---|---|---|
| one pass, as shipped | 11 MB | 27 MB |
| one pass, holding its history (mutant) | 551 MB | 571 MB |
| the slurp ranger-base-3ywg2 removed | 775 MB | — |

Budget 128 MB, which is twice the walk's: a pass's floor is one line of the
census at a time plus the bd projection it legitimately holds, which is
bounded by the number of beads and not by the history. The pin's wall is 4.3s
warm and it takes no suite slot.

Two things about it worth keeping. The reading is the pass's OWN process: a
pass forks git and both fake substrates, and their pages are theirs, so what
this measures is what posse retains while a pass is in flight — which is where
the 3.0 GB was. And the counterfactual is a WALK, not a pass: `removedBeads`
is reached through `WarnLostBeads` with nothing to inject at, so there is no
"pass that slurps" to run, and what the slurp arm proves is the thing a budget
assertion actually needs proved — that this fixture's history is large enough
that a pass holding it could not come in under the budget.

## The decision this did not make

F1 was not a pin, it was a question: `--diff-merges=first-parent` turned git's
history simplification off, so ranger-base-pk9pd's streamed walk selects a
revision set — 2,305 revisions against 2,290 at one ref — that the walk it
replaced never saw, and a bead reopened only on a side branch a merge
discarded scored a reopen. Both answers looked defensible from here, so it
went to the architecture lane as `ranger-base-iqzqb` rather than being
answered in silence.

It came back the same day as **ADR 0105** (accepted 2026-12-28, commit
48966d92), and the answer is **no** — `closed-no-reopen` counts reopens in the
history the repository kept, read along its main line — with a reason better
than the question had. A delta walk keeps ONE running map, which models one
line of trees; over full history the branches interleave by date and the map
stops matching any tree the repo ever had. The deciding fixture is "phantom":
the shipped walk scores a reopen of a bead that was never closed on main at
the moment it was counted. Implementation is `ranger-base-3pove`
(`-l code`): `--first-parent` in the argv, `--diff-merges=first-parent` kept.

Every fixture in `scorecardreopenguards_qa_test.go` is LINEAR for exactly this
reason — no merges, no side branches — so both guards held through that
decision and will hold through its implementation: on a history with no merge,
`--first-parent` selects the same revisions. A later change to the walk's argv
cannot be mistaken for a change to these guards, which is what the pins were
for.
