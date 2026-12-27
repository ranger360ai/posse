# A routed label is a type now, not a table entry (ranger-base-c9a6b)

ADR 0102 D2's refusal used to read a hand-kept list, `freezeRoutedLabels`.
Its entries were identifiers, so a rename moved with them — but its
MEMBERSHIP was typed by hand, and a label routed on tomorrow was in no table.
One reading of that list the day after it landed found one member it had
missed (`tier_by_label:`, ranger-base-2vqz7). That is the failure rate of a
hand-kept census, and ADR 0103 pays it by inversion rather than by a fourth
one: a routing site cannot ask a bead about a label without a `Route`, and
getting a `Route` registers the label.

This is slice 1 of 3 (D1-D2, the non-dispatch half). Slice 2 is
ranger-base-grqp5 (dispatch's reads); slice 3 is D3's pin, which is what
turns the convention into a boundary, and it lands last on purpose.

## What landed

`internal/posse/labelroute.go`, new:

- `BeadLabels`, a named `[]string`, typing the two `json:"labels"` fields
  (`BdIssue.Labels`, `BdLineageRow.Labels`). JSON decoding is unchanged and
  every `Labels: []string{...}` literal in the package's tests still
  compiles, because an unnamed slice literal is assignable to a named slice
  type. Methods: `Has`, `HasAny`, `TierOverride`, `Display`, `Scope`.
- `Route`, a struct with unexported fields, so an untyped string constant
  cannot become one. `Bd.OpenLabeledAny`, `Bd.AllLabeledAny` and the
  wall-watch store interface take `...Route`.
- the four arms: `staticRoute(label, why)` registering at init; three
  registered `configArm`s (`launch_share_label:`, `verify_labels:`,
  `tier_by_label:`); the roster walk, unchanged; and `freezeKeyRoute`,
  built only where a freeze is read off disk and registered nowhere, which
  is what "the one arm that is not refused" means.

`freezeRoutes` is the roster arm then `routedRoutes(a)` — static ∪ config
off the registry — and the hand list is deleted, its `why` strings moved to
the declarations they describe.

Eleven static Routes. Ten of them REPLACE a string constant of the same name
(`SettleQuestionLabel`, `SettleRiskLabel`, `VulnPrivateLabel`, `CIRedLabel`,
`CIRedLane`, `VerifyLabel`, `verifySkipSecurityLabel`, `MergeBlockedLabel`,
`landedFileLabel`, `landedHealthLabel`); the eleventh, `classDebtRoute`, is
new beside the `ClassDebt` class name, which stays a const — see below. Read sites migrated in freeze, freezegate,
settleopen, govern, ciwatch, wallwatch, landedfile, landedhealth, retire,
closeddirty, verifyafter, vulnprivate and beads (`BeadClass`).

## Three decisions a reader will want the reason for

**`ClassDebt` stays a const and the Route is derived from it.** `debt` is
the one of the four class names read off a bead's LABELS rather than off its
`issue_type`, and that is what makes it routing. The class NAME is a
different domain — the pulse line's columns, the scorecard's census and
verify-after's class switch all compare against it, and none of those is a
bead label — so the const stays and `classDebtRoute = staticRoute(ClassDebt,
…)` takes the label from it. A rename moves both.

**Filing is not routing, which is why `Route.String` and `labelsOf` exist.**
`-l qa` on a create WRITES a label; `--label-any qa` on a listing READS one
back, and only the second is a decision posse makes about a bead somebody
else filed. D3's pin arm (d) draws the line in the same place — it reds on a
bd argv that selects by label and leaves a create's `-l` alone — so the
filing sites read `Labels: labelsOf(CIRedLabel, CIRedLane)` and the one
place that turns Routes back into strings is the registry's own file.

**`Has` trims and `hasLabel` did not.** The package carried two readings of
"does this bead carry that label": `hasLabel` compared bare, while
`BeadClass` and `vulnPrivateAsked` compared `strings.TrimSpace(l)`. `Has`
keeps the wider one. No live store has produced the difference — bd
normalizes what it stores — but one answer is worth more than two that agree
today.

Two divergences from the ADR's literal wording, both recorded in its Lineage
row: `Scope` takes an `*App`, because the roster and config arms need one and
it is the complement of `freezeRoutes` rather than a second reading of it;
and `TierOverride` answers `(tier, label)`, so `BeadTier` can go on printing
which label decided. `TierOverride` and `Scope` have no caller yet — slice 2
and ranger-base-1kklf — and the compiler does not force either, because a
named slice still ranges.

## The static arm is sorted, and that is not cosmetic

TWO STATICS SHARE A LABEL: `MergeBlockedLabel` and `landedFileLabel` are
both `code`, each with its own true reason. The hand table ordered them by
hand; a registry built by init-time appends orders them by whatever order gc
happens to initialize two files' package-level vars in, which is a compiler
detail and not a decision anyone made. `sortedStaticRoutes` sorts by (label,
why), so which of the two reasons `code` answers with is a function of the
data alone. MEASURED below: it is the merge-back one, twice in a row, with
the roster emptied so the static arm is the one answering.

The config arms are not sorted with it and are read after it, so a label
that is both keeps the STATIC reason — the more specific of the two. Two of
the eight `DefaultTierByLabel` keys are: `architecture` is
`landedHealthLabel` and `security` is `verifySkipSecurityLabel`.

## The live probe

MEASURED 2026-12-27 on linux (7.2.15-1-omarchy, one-minute load average
9.8), `go build ./cmd/posse` in this worktree, against a scratch `RHQ_HOME`
carrying a seven-PID roster whose personas are renamed `p1`…`p7` and whose
`labels:` are this shop's lane vocabulary, plus `launch_share_label:
project`. `RHQ_PERSONA` is shed for each call so the authority check (ADR
0029 §3) does not answer before the predicate under test is reached; the home
is a scratch `mktemp -d` and nothing live is written.

    question      exit 1  no file   "the operator's lane and the rung a blocked seat escalates on"
    risk          exit 1  no file   "governance G3 reads it back beside `question`"
    debt          exit 1  no file   "it is a bead CLASS: BeadClass reads it off the labels"
    project       exit 1  no file   "`launch_share_label:` in this instance's config"
    vuln-private  exit 1  no file   "what withholds a bead from a public rendering"
    ci-red        exit 1  no file   "the ci-watch dedupe"

    doc groom triage scaffold hygiene
                  exit 1  no file   "`tier_by_label:` in this instance's config, and BeadTier reads it back"
    adr           exit 1  no file   the p2 PID carries it — the roster arm answers first

    code qa security architecture devops product verify bug feature
    orchestration ops
                  exit 1  no file   each names the PID that carries it, as before

    frozen-upstream, frozen_repo_alpha, fz, code2
                  exit 0  WROTE     a label nothing routes on still freezes

The last row is the control: without it the predicate could be a verb that
refuses everything. `adr` is the row ranger-base-r2l4r measured as ACCEPTED
and 2vqz7 fixed; it is refused here by the roster, because this scratch
roster gives it to a PID — the config arm is what refuses it on an instance
that does not, which is the `doc`/`groom`/`triage` row.

With the roster emptied so the static arm answers, `posse freeze code`
twice:

    refused: code routes work — it routes the merge-back handoff and is the
    listing that handoff's dedupe reads back (dispatch.go, retire.go)
    refused: code routes work — it routes the merge-back handoff and is the
    listing that handoff's dedupe reads back (dispatch.go, retire.go)

## Mutation check

`bash` over five plants, each restored from a saved copy and verified
byte-identical with `cmp`, arm 2 (`-tags posse_arm2`), `-run Freeze`,
MEASURED 2026-12-27. The first four are ranger-base-r2l4r's, re-run against
the registry.

| plant | result |
|---|---|
| baseline | green |
| M1 — drop the registry arm, roster only (D2's rule as it was) | RED: 7 subtests of `…RoutesOrClassifiesOn`, 2 of `…ReadFromTheInstance`, 2 of `…TierByLabelKey…` |
| M2 — put the COORDINATOR exclusion back | RED: `TestWriteFreezeRefusesALabelSomePIDRoutesOn` |
| M3 — drop only the three CONFIG arms | RED: `project`, `infra`, `scratchwork`, `adr`, `lane-of-its-own` |
| M4 — `freezeRoutes` returns "" past the roster walk | RED: as M1 |
| M5 — drop `tier_by_label:` alone (2vqz7's member) | RED: `adr`, `lane-of-its-own` |

M2 reds for a REASON THAT MOVED, and it is worth writing down. r2l4r
rewrote that assertion onto `triage` — a label only the coordinator carries —
because the one it used before (`question`) had become a code-arm refusal
and went green with the exclusion restored. `triage` is also a
`DefaultTierByLabel` key, so with the exclusion back the refusal still
fires; what reds is that it names `tier_by_label:` where the assertion asks
for the coordinator. The arm is still pinned, by the refusal's WORDING
rather than by its existence. A third label would pin it by existence again,
and there is none in this shop that only she carries and no arm reads —
`orchestration` is the one the ADR argues the arm on, and nothing routes on
it.

M5 is this slice's own: it proves the registry carries the member the hand
table missed, and that removing one config arm of three reds only that arm's
rows.

## One assertion the type change had to be read through, not around

Five wall-watch tests red on the first full run, all on the same line:
`reflect.DeepEqual(is.Labels, []string{"security"})`. `DeepEqual` requires
IDENTICAL types, so a `BeadLabels{"security"}` is not equal to a
`[]string{"security"}` — the labels were right and the comparison was
asking a question about the type. The fix is not a cast. It reads
`len(is.Labels) != 1 || !is.Labels.Has(verifySkipSecurityLabel)`: the label
now comes from the Route the filer itself uses rather than from a string
retyped in the test, and the `len` keeps the "and nothing else" the DeepEqual
had. MEASURED 2026-12-27: with `Labels: labelsOf(verifySkipSecurityLabel)`
mutated to `nil` at all three filing sites in wallwatch.go, all five tests
red; restored byte-identical with `cmp`.

That is the one class worth knowing about for slice 2: a named slice is
assignable to a `[]string` parameter, so the compiler says nothing — but
`reflect.DeepEqual` is not assignability, and neither is a type switch. Grep
for `DeepEqual(.*\.Labels` before changing the field, as this bead did not.

## Not closed here

- ranger-base-grqp5 — slice 2, dispatch's reads. Two of its sites came over
  early because the compiler forced them (`SettleQuestionLabel` became a
  Route, so the two question refusals could not go on calling `hasLabel`);
  the roster match, `BeadTier`, `LaunchShare.In` and the prompt's label line
  are still string reads, and `hasLabel`'s doc comment names them.
- ranger-base-1kklf — D6a's copy set, which waits on D3's pin and is
  `Scope`'s only consumer.
