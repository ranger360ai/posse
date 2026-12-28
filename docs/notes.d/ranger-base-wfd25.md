# A scope label is a label `posse freeze` would accept — both halves of that, not one (ranger-base-wfd25)

2026-12-28. ADR 0102 D6a, amended. Found by the security re-verify
ranger-base-eswz5 over the range that landed D6c (ranger-base-egech), which
is what made a latent disagreement into a live one.

D6a says a scope label is "a label `posse freeze` would accept". That verb
refuses on two counts, in this order:

1. the label is not a name token — `ValidFreezeLabel`, because the label
   becomes a path element (`state/freeze/<label>.yaml`), so `..`, `a/b` and
   the empty string are out by construction;
2. something routes it — `freezeRoutes`, the union of ADR 0103 D2's five
   arms, because a routing label on a filed bead moves it to another lane.

`BeadLabels.Scope` asked only the second. `RepoLabel` — D6a's OTHER half, for
the filers that have no source bead to copy from — has asked both since it
landed. So one decision had two implementations that disagreed about whether
a path-shaped name is a label: `RepoLabel` answered `""` for one, and `Scope`
copied one.

## What the disagreement cost

MEASURED 2026-12-28 over this box's store — 4,816 beads, 59 distinct labels —
six labels fail the token check, and five of those are live scope spellings.
**bd accepts a label holding a space**, and `bd create -l "code debt"` is how
one is filed.

The harm is D6c's, because D6c is the filer that is a PERSON. `scopeFlags`
renders a scope label as a literal ` -l ` plus the label into the `bd create`
the SPIKE, ASK and HANDOFF rungs teach, so a bead carrying `code debt` taught
its seat:

```
- HANDOFF … `bd create "<title>" -l <their label> -l code debt --deps discovered-from:<id>` …
```

A seat that types that files a bead labelled `code` — the developer lane —
with a stray positional `debt` and no repo label at all. That is a misroute
and a bead outside both D3's one hop and the arming sweep, which is ADR 0102's
own incident, arriving through the text that teaches the rule against it.

The richer reading is the same reading. The work prompt is posse's trusted
framing; it already quotes the bead's title "as data", and these labels sat
inside a command the prompt tells the seat to run, sourced from a store any
seat with bd write access can edit. The severity stayed P3 because anyone who
can set a label on a dispatched bead can already write its description, and
the PID gates plus the permission coordinator still sit between the template
and a shell — the harm measured was the mis-filing, not execution. What makes
the metacharacter half ASSUMED rather than MEASURED is that no scratch bd
store can be made from a seat (`bd init` is denied by every crew PID), so what
bd does with a backtick in a `-l` value is untested here. Dropping rather than
quoting is what makes the question stop mattering.

## What changed

- `freezeAccepts(a *App, label string) bool` — `internal/posse/freeze.go`,
  beside `freezeRoutes`. Both of `WriteFreeze`'s refusals, in `WriteFreeze`'s
  order, as one predicate: "a label `posse freeze` would accept", spelled once.
- `BeadLabels.Scope` reads it instead of `freezeRoutes` alone
  (`internal/posse/labelroute.go`). `ScopeSet` is `Scope` sorted and deduped,
  so D6b's partition key inherits it, and so do all five of D6a's
  source-bead filers and D6c's ladder.
- `RepoLabel` reads it twice — once for the base and once for `<base>-repo` —
  where it spelled the token check as an early return above a routing check
  asked twice. Behaviour-identical for every input, and the reason is the
  sentence its own comment already carried: appending `-repo` adds only
  characters `ValidName` allows, and only at the end, so it can fix neither an
  empty base nor a bad character anywhere.

**Dropped and not quoted.** Quoting would keep a label no freeze can be armed
on, which is no scope however the argv spells it — and dropping is already
`RepoLabel`'s answer for a repository whose directory name is not a token. The
rejected alternative is graded below as m8.

## Two things the amendment implies and does not say

**The agreement between the predicate and the verb is kept by a test.**
`WriteFreeze` still spells its two refusals itself, because each prints a
different reason and an operator reading one needs to be told whether to pick
another label or respell this one — a boolean cannot say which fired. That
leaves one agreement to keep by hand, and
`TestFreezeAcceptsAgreesWithTheVerbItNames` keeps it: a table of both refusal
classes and the acceptances, asserting that the two AGREE rather than
hard-coding a verdict per row, so a third check added to the verb reds here.
One divergence is deliberate and pinned rather than left to the table's
silence: the verb trims its argument because it takes one off a command line,
the predicate does not because every caller has trimmed already — and a
predicate that trimmed would call `"  posse  "` acceptable, which is not the
string a filer would then copy onto a bead.

**The prefix arm keeps one of its two reasons, and its pin moved.** ADR 0103
D2's fifth arm (ranger-base-as7x8, landed hours before this) was written with
two: `Scope` reached it for every label on every bead a D6a filer copies from,
which is where that defect was; and it is what a prefix spelled in freeze-able
characters would be caught by. The first has expired. `tier:` holds a ':',
which the token check refuses first, so `Scope` now drops a `tier:` label
without asking `freezeRoutes` at all — exactly as `WriteFreeze` already did,
for the reason written at `freezeRoutes` ("FOR `tier:` ITSELF WriteFreeze
NEVER REACHES THIS LINE"). The second reason stands alone and is sufficient: a
`tier-<x>` arm declared tomorrow is caught there and nowhere else. So
`TestScopeNeverCopiesALabelReadBackByAPrefix` no longer kills the arm's mutant
— its comment said it did, and that sentence is corrected in place — and
`TestFreezeRoutesStillConsultsEveryPrefixArm` now does, by calling
`freezeRoutes` directly, which runs no token check of its own. Its expectation
is built from `prefixArms`, so a second arm is covered with nothing to
register.

## Verified

`make test` green, exit 0, all three arms: arm 1 `internal/posse` 296.8s,
`internal/treepins` 139.1s and `cmd/posse` 144.5s, arm 2 81.3s, arm 3 121.7s,
plus the silent-revert audit over 3,188 commits with 0 untriaged. `make
tree-check` green at 2026-12-28, `make treepins-check` 70.7s of it; `make
fmt-check`, `make crew-check`, `make identity-check`, `make doc-check` and
`make notes-check` green on their own before it. `go build ./...` and `go vet`
clean untagged and under both arm tags, and `scripts/posse-land-check` green
over its seven checks including the three cross-GOOS vets.
`go run ./cmd/checkorphans` clean afterwards, both suite slots free.

Neither `make tmpdir-check` nor `make coldexec-check` is this change's venue
and neither was run (ADR 0098 D5.2): the change is a predicate over a string,
it touches no wall rule, plants no executable, and the fixtures it adds take
their `$HOME` from nothing.

## Mutation check

Eight mutants, seven killed and one survivor that is a survivor by
construction. Each is a replacement in a COPY of a tracked file delivered
through `go test -overlay`, so the tracked tree was never written to and there
is no restore step to get wrong; the script is in the session scratchpad. All
eight were graded against one arm-2 run list of fifteen tests — the three
added here, the three existing `Scope`/`ScopeSet` arms, the two `RepoLabel`
arms, four `WriteFreeze` refusal arms and three ladder/work-prompt arms. The
assertion counts are over that list and understate what the full arm would
say.

| mutant | verdict |
|---|---|
| m1 `freezeAccepts` drops the token check — the defect as filed | killed — 21 assertions |
| m2 `freezeAccepts` drops the routing check | killed — 16 |
| m3 `freezeAccepts` asks the two in the other order | **survived, by construction** |
| m4 `freezeAccepts` trims its argument | killed — 1 |
| m5 `Scope` reads `freezeRoutes` again, not the predicate | killed — 11 |
| m6 `RepoLabel` reads `freezeRoutes` again, not the predicate | killed — 2 |
| m7 the prefix arm deleted from `freezeRoutes` | killed — 1 |
| m8 the rejected alternative: `Scope` keeps the label, `scopeFlags` quotes it | killed — 14 |

Three are worth reading twice.

**m3 survives and must.** `freezeAccepts` is a boolean, so the two checks
commute: no input can tell the orders apart. What the order buys is what
`WriteFreeze`'s own comment says it buys — "a label that cannot be a filename
cannot be compared to anything useful, and the roster walk reads every PID off
disk" — which is a refusal message and a cost, not a verdict. A test that
could red on it would be asserting about the order of two pure reads. It is
listed rather than left out because a reader grading this file again should
not spend the attempt.

**m4 is killed by exactly one assertion, and that is the point of adding it.**
Trimming is invisible to every other row: `Scope` has trimmed before it asks,
`RepoLabel`'s input is a path base, and the verb trims too — so the table of
agreements is green under the mutant. The divergence had to be asserted
directly or the comment claiming it would have been the only thing holding it.

**m8 is the alternative, not a slip.** Keeping the label and quoting it in the
argv renders `-l 'code debt'`, which a seat can type and bd will accept as one
label — so it fixes the mis-filing. It is killed by the `Scope` arms, because
what it preserves is a label no freeze can be armed on: the bead would carry
scope the operator cannot use, and D6a's two halves would still disagree.

## Not closed here

- ranger-base-17ajg
