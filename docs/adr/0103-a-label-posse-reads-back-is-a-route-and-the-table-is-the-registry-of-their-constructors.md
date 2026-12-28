# ADR 0103 — A label posse reads back is a Route, and the table is the registry of their constructors

*Status: accepted 2026-12-26 (ranger-base-u376z) · owner: architect · closes
the membership residual of ADR 0102 D2 (as amended by ranger-base-r2l4r) and
the D6a residual that inherits it; implementation beads named under Lineage*

## Context

ADR 0102 D2 refuses a freeze on any label posse reads back off a bead, and D6a
copies onto a filed bead every label D2 would NOT refuse. Both read one table,
`freezeRoutedLabels` (internal/posse/freeze.go, ranger-base-r2l4r). Its
entries are identifiers, so a rename moves with them; its MEMBERSHIP is typed
by hand. A routing label added tomorrow is in no table. Today that lets a
freeze be armed on a lane. Once D6a lands it misroutes every bead the label
is copied onto.

The gap is not hypothetical. MEASURED 2026-12-26 by reading the table at
ad27592f against main at 5a5b9166: `BeadTier` (dispatch.go) reads
`tier_by_label:` live and falls back to `DefaultTierByLabel`
(`architecture`, `security`, `adr`). That is a config arm the table does not
carry, the table's third config arm after the two it does. `adr` is on no
shipped PID except the architect's, so on an instance that renames that PID,
`posse freeze adr` is accepted, and under D6a `adr` is copied and changes the
tier of the bead it lands on. Separately, wallwatch.go lists `"security"` as
a bare literal beside the constant `verifySkipSecurityLabel` that means the
same thing. One day after the table landed, one reading found one missed
member. That is the failure rate of a hand-kept census.

The bead tested three mechanical denominators and rejected each on
measurement: names ending in `Label`/`Lane`, the arguments of the read-back
functions, and every `ValidName` string constant. Each needs an exemption
table, and an exemption table moves the drift instead of removing it (ADR
0098 D4). This ADR does not try a fourth census. It inverts the dependency,
as the bead suggested.

## Decision

**D1 — A bead's labels are one named type, and its methods are the only
readers.** `BdIssue.Labels` and `BdLineageRow.Labels` (the two
`json:"labels"` fields) become `BeadLabels`, a named `[]string`. JSON decoding
does not change. The 123 `Labels: []string{...}` literals in internal/posse's
tests (MEASURED, 2026-12-26) still compile, because an unnamed slice literal
is assignable to a named slice type. The readers are methods declared in one
new internal/posse file, called `labelroute` here: `Has(Route)`,
`HasAny(...Route)`, `TierOverride()` (the `tier:<x>` prefix rule), `Scope()`
(D6a's copy set, meaning every label no registered arm names, computed next to
the registry), and `Display()` (prompt and verify rendering). `hasLabel` and
`hasAnyLabel` stop accepting bead labels. `BeadClass`, `vulnPrivateAsked`,
`BeadTier`, `LaunchShare.In`, `FreezeScope.FrozenBy` and dispatch's roster
match all call the methods.

**D2 — A Route is a struct built only by a registered arm, and the arms
together are the table.** `Route` has unexported fields, so an untyped string
constant cannot become one. Nothing that takes a Route accepts `"question"`.
There are five arms, all in the `labelroute` file (four as accepted; the
*prefix* arm was **added 2026-12-28, ranger-base-as7x8** — see below and the
Lineage row):

- *static*: a package-level `var X = staticRoute("<label>", "<why>")` that
  registers itself at init. Today's constants (`SettleQuestionLabel`,
  `VerifyLabel`, `CIRedLabel`, …) become these, and the `why` strings move
  from `freezeRoutedLabels` to their declarations.
- *config*: a registered `configArm{key, read func(*App) []string, why}`. A
  Route for a live config value comes only from its arm. Three arms exist:
  `launch_share_label:`, `verify_labels:`, and `tier_by_label:` with its
  default, which is the member the hand table missed.
- *roster*: a PID's `labels:`. This is the D2 walk that already exists, with
  the coordinator included (ADR 0102 D2, Realized).
- *prefix* (added 2026-12-28, ranger-base-as7x8): a registered
  `prefixArm{prefix, why}`, for a label posse reads back by a PREFIX rather
  than whole. `tier:<x>` (ADR 0003 §2's second step, `TierOverride`) is the
  only one, and it was the gap the other four left: each of them answers for
  a label spelled out in full and `freezeRoutes` compares WHOLE, so no arm
  could hold `tier:fast` — the refusal answered "nothing routes this" and
  D6a's copy set, being the complement of that refusal, copied it onto every
  bead posse's filers file, where `BeadTier` then hired their seats at that
  tier. Like the roster arm it answers a QUERY about the label in hand rather
  than enumerating, because a prefix covers an infinite family.
- *freeze key*: constructed only by `ReadFreezes`. It is the one arm that is
  not refused, because it is the thing a freeze is armed on.

`Bd.OpenLabeledAny` and `Bd.AllLabeledAny`, together with the
wall-watch store interface that mirrors them, take `...Route`. `freezeRoutes`
becomes the union of the static, config, roster and prefix arms, with the
reason taken from the arm, and the hand list in `freezeRoutedLabels` goes
away. To route on a label tomorrow, a writer needs a Route. Getting a Route
registers the label. So the table is the source, and it does not need a
census.

**D3 — One pin makes the type the boundary, with no exemption list.** It
lives in internal/treepins, so `make treepins-check` doors it without a
hand-written registration (ADR 0098). It type-checks every non-test file of
internal/posse, once under each GOOS file set, plus every other non-test
package in the module that imports it. It reds on:

- (a) a `BeadLabels` value that is ranged, indexed, sliced, converted, or
  passed or assigned to a `[]string`/`...string` slot, anywhere outside the
  file that declares `BeadLabels`. Being a method receiver or filling a
  `BeadLabels` slot is allowed. The boundary comes from the type's
  declaration position, not from a typed list of files.
- (b) a `Route` composite literal outside that file.
- (c) a struct field tagged `json:"labels"` whose type is not `BeadLabels`.
  This is the route by which a new reader would decode labels for itself.
- (d) a bd argv that selects by label (`--label-any`, and bd's
  `--label`/`-l` on a listing verb) built outside that file. The check
  resolves the callee's type. Herdr's own `--label` (herdr.go) is not bd's.

Each arm needs a mutation that reds it, planted and restored byte-identical
and recorded in the implementation bead's notes fragment. MEASURED
2026-12-26 on linux at a one-minute load of 18-19: a `go/types` check of
internal/posse's 233 non-test files took 1.38s and 1.63s over two runs, with
parsing at 67-88ms. Those runs came from a scratch module with one
unresolved import, so the in-module figure is ASSUMED to be within a second
of it.

**D4 — What stays hand-kept, said once.** The `why` prose is still written by
hand, and nothing can derive it. Every label posse reads at all counts as
routing, for both D2's refusal and D6a's copy. Telling routing apart from
merely reading would be a second judgment, and the safe error is to refuse.

## Consequences

- About 60 read sites in about 20 non-test files change: roughly 37 `.Labels`
  reads, 17 `hasLabel` calls and 13 bd listing calls (MEASURED by grep at
  5a5b9166). The test literals do not change. The compiler does not force the
  migration, because a named slice still ranges, so the sites can be cut
  across two beads and the pin lands last.
- D6a's predicate becomes `BeadLabels.Scope()`. ranger-base-1kklf waits on the
  pin bead, not on this design bead.
- **Residuals, accepted:** a value returned by `Display()` can be
  string-searched (output, which the pin cannot follow). Labels read by
  decoding bd JSON into a `map[string]any` are not seen by (c). The tools under
  scripts/ that read labels (four, MEASURED) are census and repair tools that
  route nothing (ASSUMED from reading their headers). A routing site in
  another repository is outside posse's tree.

## Exit hatches

No state is involved. The registry is a slice built at init, and `BeadLabels`
is `[]string` underneath, so going back means retyping two fields and
restoring the list in `freezeRoutedLabels`.

## Alternatives rejected

- **The bead's three censuses** (name suffix, read-back arguments, every
  `ValidName` constant). Each was rejected on the bead's measurements: each
  needs an exemption table.
- **An opaque `struct{ s []string }`.** The compiler would enforce it outside
  the package, but posse's readers are inside the package, where the same pin
  is needed anyway. It also breaks JSON decoding and all 123 test literals for
  no extra coverage.
- **A runtime registry with string-typed readers** (`route()` registers, and
  `hasLabel` still takes a string). wallwatch's bare `"security"` shows why
  this fails: a string read never has to go through the registry.
- **D6a copies by allow-list** (repo directory names) instead of by
  complement. This is cheap and closes the misroute half. But it leaves the
  freeze-verb half open, and that half is this bead's subject. It brings back
  the second list that D6a refused. And posse does not know every repository
  that a store's beads are about.
- **The clever one: constant propagation from label reads to `==`.** This is
  denominator 2 made sound by data-flow analysis. Loop variables over roster
  and config values are where it stops being sound, and its "unresolved" set
  becomes the exemption table again.
- **Leave the table hand-kept and say so.** This was acceptable while the
  only cost was a freeze armed on the wrong label. D6a turns that cost into a
  misroute.

## Lineage

| date | bead | change |
|---|---|---|
| 2026-12-26 | ranger-base-u376z | written; implementation beads cut as listed in that bead's closing comment |
| 2026-12-27 | ranger-base-c9a6b | D1-D2, slice 1 of 3: `BeadLabels`, `Route`, the four arms registered in internal/posse/labelroute.go; `freezeRoutes` reads the registry and `freezeRoutedLabels` is deleted; the non-dispatch read sites migrated. Two divergences from the wording above, each with its reason at the declaration: `Scope` takes an `*App` (the roster and config arms need one, and it is the complement of `freezeRoutes` rather than a second reading of it), and `TierOverride` answers `(tier, label)` so BeadTier can keep printing which label decided. `Route.String` and `labelsOf` are the filing side — putting a label ON a bead is not routing, which is the same line D3(d) draws. |
| 2026-12-27 | ranger-base-grqp5 | D1, slice 2 of 3: dispatch's own reads migrated — the §4 roster match, `BeadTier`'s two label steps, the prompt head's `labels:` line and `LaunchShare.In`. The two `question` refusals came over in slice 1, forced by the compiler. `hasLabel` keeps only the label lists that are not a bead's. Three additions, each with its reason at the declaration: `BeadLabels.First(...Route) (Route, bool)`, because ADR 0003 §2's third step is "first matching label in BEAD order" and the config arms answer sorted, so `HasAny` plus a range would silently reorder it; `configArm.route(label)`, for a caller holding a value the arm's `read` would re-read, which is what `LaunchShare` resolving the two §5 keys once per pass means; and `rosterRoute`/`rosterRouteFor`, typing the third arm so the sentence the refusal prints is written in one place rather than in `freezeRoutes` alone — §4's matcher asks the same question about the same label and had none to spell. The arm keeps no registry slice: the roster is the table, read live, as the config arms read config.yaml live. |
| 2026-12-28 | ranger-base-jwue1 | D3, slice 3 of 3: the pin, `internal/treepins/labelroute_qa_test.go`, four arms over internal/posse's non-test files under both GOOS plus the three module packages importing it — derived from `go list`'s `.Imports`, with the boundary file derived from each type object's own position and no exemption table anywhere. Two realizations worth naming. The dependencies are resolved from EXPORT DATA (`go list -deps -export` per GOOS, read through `importer.ForCompiler(fset, "gc", lookup)`) rather than from source: a source importer takes a pointer to the global `build.Default`, so varying GOOS through it would mean mutating process-wide state from a `t.Parallel` test, and a darwin file importing `golang.org/x/sys/unix` must be checked against darwin's. And arm (d) needed a production change to be true of this tree at all: the bd argv that SELECTS by label was built at the two `bd list` calls, and is now `labelAnySelector` in labelroute.go, which the two spread — so `--label-any` is spelled in one file and that half of the arm needs no call graph. The four arms are SUBTESTS of one test rather than four tests, because the load is the whole cost and five tests sharing it through a package-level memo is mutable package state `cmd/testparallel` is right to ask about — the parent loads, the arms read, and `parallelOK` gained no row. MEASURED: 1.197-1.220s warm over three runs for both platforms and all four venues, inside D3's ASSUMED figure. Thirty-one gradings, all as designed: one per arm with no leaks between them, every remaining branch of arm (a) including an alias of the type, arm (c) over the tag encoding/json actually accepts (`json:"Labels"` decodes `labels`, so the match is case-insensitive after the options are cut), six negative controls (`len`/`cap`, filling the slot, a DEFINED type over `[]string`, a `json:"labels"` field that IS a BeadLabels, bd's own `-l` beside a writing verb, and herdr's `--label`, which is the false positive D3(d) names by name) and three venue controls — a darwin-only file, a linux-only file, and an importing package whose view of the type comes from export data. All in docs/notes.d/ranger-base-jwue1.md. |
| 2026-12-28 | ranger-base-as7x8 | D2 amended: a FIFTH arm, `prefixArm`, for a label posse reads back by a prefix. **D2's "there are four arms and no other constructor" no longer holds** — the count is five; nothing else in the design moves, and the amendment is the inversion applied to a rule the four arms could not express rather than an exception to it. `tier:<x>` was the live case: `TierOverride` read a bare `"tier:"` literal, `freezeRoutes` compares a label whole, so the refusal said nothing routed it and `Scope` — the complement — copied it onto the beads D6a's filers file, where `BeadTier` hired their seats at that tier. MEASURED 2026-12-28 over this box's store: 1 bead of 4,808 carried one (`tier:fast`), so the class is live and rare. The arm answers a QUERY (`covers`) rather than enumerating, which is the roster arm's shape and the reason `routedRoutes` holds neither: a prefix has no list to contribute. `TierOverride` now answers `(tier string, label Route)` built by the arm, and `tierPinned` takes the prefix from the arm too, so the three sites cannot be split by a rename — the mutation that renames it reds `TestBeadTierResolution` and `TestBudgetStepDownYields/label_pin` as well as the new pins. One thing the fix does NOT buy, said rather than glossed: `posse freeze tier:max` is refused by WriteFreeze's TOKEN check, not by the routing one, because ':' is no `ValidName` character — the routing arm is what a prefix spelled in freeze-able characters would be caught by, and what `Scope` reads on every bead. docs/notes.d/ranger-base-as7x8.md has the four mutations. |
