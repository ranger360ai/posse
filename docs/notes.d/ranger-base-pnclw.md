## G20 — the pulse carries a row while the constitution is unratified (ranger-base-pnclw)

OBSERVED 2026-12-27 (filed by the coordinator): a hand edit to the home's
`config.yaml` left it not matching `promoted.json`. From that moment every
dispatch pass refused every launch — ADR 0015 §3's launch verify, working as
designed — and logged `0 dispatched` with the refusal beside it. The pulse
heartbeats at 01:16Z and 01:48Z listed cage-realize, coordinator and parked
rows, and nothing about it. The coordinator found it about ninety minutes
later, by reading `dispatch-watch.log` while launching a crew seat by hand.

## What was and was not missing

Not the verdict. `VerifyPromoted` was right, every pass, and
`PromoteVerdict.Line()` named the file. Not the refusal either: dispatch
refuses a bead-carrying launch (`constitutionRefusal`, herdrback.go) before a
session is created, before the bead is claimed and before any prompt is sent,
and the pass that meets one stops rather than printing the same refusal once
per seat (`unratifiedHome`, dispatch.go). Both halves are the design.

What was missing is the governance set. This is ADR 0029's own G12-G15
defect for the fifth time, in that paragraph's words: a fact some other
surface already printed, in a view nobody was reading, while the all-clear
stood the same minute.

The surface it was printed on deserves naming, because it looks like it
should have covered this and cannot. `anchorstate.go`'s line is printed once
at the watch preamble and says which of three ANCHOR STATES the home is in —
`promoted <sha> <date>`, `seeded <date>`, `never promoted`. Its own charter
(ADR 0015 §3, ranger-base-zio33) is "no launch behavior… refuses nothing",
and it reads the manifest's metadata rather than hashing anything. A home
whose every promoted file has changed still reads `promoted <sha> <date>`
there. It says a manifest is THERE; it never says the home still matches it.

## The row

`G20 / constitution-unratified`, URGENT. Predicate: `VerifyPromoted().OK()`
is false. Owner: the home's promoted set, its `promoted.json`, and this
binary's `PromotedPaths` — the same three the launch verify reads, read the
same way, through `App.ConstitutionGovRows` (promote.go), which is where the
whole argument lives. Scope: this home. The detail is the verify's own
`Line()` plus the command that clears it, and on a single-tree home the hint
that fits that shape instead (`SingleTreeRefreshFor`, ranger-base-qnn6j).

Four decisions worth keeping:

- **URGENT on 0029's own definition rather than by argument.** While this
  stands, every dispatched launch is refused and the pass stops. That is the
  shop stopped, by a fact one operator command clears. Only the second row
  under 0029's bar that can be URGENT (G16's cliff is the first).
- **No arming gate**, unlike G7's `arm-broken`. A dispatched launch is
  refused whoever asks for it — the watch loop, the cockpit's `d`, a
  hand-typed dispatch — so the stop does not wait on a loop being armed;
  arming changes only how soon somebody would have noticed. A gate would also
  retire the row at the moment an operator disarms the loop to find out why
  nothing is launching.
- **One key, and no home in it.** One key for every cause the verdict can
  carry — changed, missing, unpromoted, promoted-set drift, a manifest this
  binary cannot parse — because the fact and the remedy are one
  (`posse promote`); that is the `pulse-unarmed` carry-over's rule rather
  than G7's key-per-cause, and 0029 forbids keying on the detail, which is
  what names the cause. No home in the key, on G8's precedent: one instance
  has one home, so a path would discriminate nothing a set can hold two of
  and would open a fresh pulse episode for a home that was merely renamed.
  The bead's ASK suggested `+constitution-drift:<home>` as an example; this
  is that row with the scope token dropped for that reason, and `drift` not
  reused because `PromoteVerdict.Drift` already means one specific cause (a
  promoted-set disagreement) rather than the condition.
- **An unreadable manifest is the ROW, not a partial view.** This is the one
  place this arm parts company with G16's and G17's "a store that cannot be
  READ is not a store that says no": here the thing being reported is what
  dispatch DOES with that store, and dispatch refuses on an unreadable
  manifest exactly as hard as on a changed file.

## Scope — what is not here

The ASK's second half was "or while a dispatch pass refuses for any home-wide
reason". Every other home-wide refusal already has a row: a pause is G8, a
budget stop G6, a blind or stuck plan guard G5/G4. A freeze (ADR 0102) is
label-scoped and not home-wide. The constitution verify was the only
home-wide stop with no row, so that is the row, and no "+dispatch-refused"
mechanism was built: a row read from the PASS's own output would be a
snapshot the watch loop writes, which ADR 0029 rejects in as many words —
"a snapshot the watch loop writes each pass is exactly as honest as that
loop is alive".

## Cost, because the pulse ticks this

One `promoted.json` read and one hash of the promoted set. MEASURED
2026-10-02 (ranger-base-wcy4s, docs/notes.d/ranger-base-wcy4s.md): 121 files
/ 1.2 MB in a fixture twice the live constitution's size, median of 20 at
11-12ms on a box at loadavg 48-70. The same walk every launch already pays,
at pulse cadence instead of per launch, and the same order as the `unpushed:`
carry-over's one `git` per configured repo.

## The upgrade classification, which is the one non-obvious call

`posse upgrade`'s automatic rollback (ADR 0092 D4) partitions every row by
whether its store moves on its own while the verb's `make test` runs.
G20 is classed **binary-rendered** — the rollback arm — and it is G17's
sentence with a different reader: a static thing in the home, judged by this
binary's own hash and its own `PromotedPaths`.

A new binary can create the row two ways and both want the rollback. One is a
binary that hashes or parses the manifest wrongly, which stops every
dispatched launch on the box; a missed rollback there is the expensive error.
The other is the ordinary upgrade order — a release that widens
`PromotedPaths`, installed but not yet promoted, which is exactly the G12
shape this table once reclassified the other way. It is still binary-rendered,
because unlike G12 **the rollback heals it**: the manifest was written by the
binary being restored, which walks the set that manifest names, so the fleet
comes back dispatching instead of waiting on an operator nobody has told. The
report prints the row, whose detail is the verify's own "re-promote to bring
it forward", so the way forward is `posse promote` and then the same install
again. `PromotedPaths` has widened once in this repo's history (`runtimes`,
ADR 0039 D2), so that re-run is rare as well as cheap.

## Pins

`internal/posse/governconstitution_test.go`, five, all through `ShopCheck`
(which is the only way the pulse and `posse status` ever see a row) and all
using `shopSet`, which fatals on any `failed` entry — so each also asserts
this arm reports no partial view:

| pin | what it grades |
|---|---|
| `TestGovG20HomeThatDoesNotMatchItsManifest` | the incident, reduced: a manifest whose `config.yaml` hash is not `config.yaml`'s → the row, URGENT, naming the file and `posse promote` |
| `TestGovG20AHomeWithNoManifestIsNotACondition` | the `(nil, nil)` branch every pre-0015 home and every `RHQ_HOME` test rig lives on |
| `TestGovG20AMatchingHomeIsNotACondition` | the green that matters, seeded from the home's own bytes |
| `TestGovG20AnUnreadableManifestIsTheRow` | garbage JSON is the row and not a `failed` entry |
| `TestGovG20SingleTreeHomeGetsTheHintThatFitsIt` | the hint for the shape `posse promote` cannot serve |

Mutation readings, each planted and reverted (MEASURED 2026-12-26, this
worktree, linux, go test over `./internal/posse -run TestGovG20`):

- the arm never reaches the set (`in.App.ConstitutionGovRows` evaluated and
  discarded) → the three positive pins red, `[]` keys.
- `GovUrgent` → `GovLane` → the two class-asserting pins red.
- the `v.OK()` guard dropped → both negative pins red, detail reading
  "constitution matches its manifest".

`TestQAEveryStatusConditionCodeHasAnUpgradeClass` (door: `make
pkgcensus-check`) finds the new row's literal and demands the classification
above; it was green before this bead only because the row did not exist.
