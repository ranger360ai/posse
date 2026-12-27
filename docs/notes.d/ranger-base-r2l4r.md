# A rule narrower than its own reason: the freeze key predicate (ranger-base-r2l4r)

ADR 0102 D2 says the freeze key must be "a label carried by no PID", and
ranger-base-miei8 implemented exactly that sentence: a walk of the roster's
`labels:` frontmatter and nothing else. Every done-when that bead listed
holds, and the implementation is faithful to both the bead and the ADR. The
rule is what fails. It equates "routes" with "appears in a PID's `labels:`",
and this shop routes or classifies on five labels that no PID carries.

Found by the verify round ranger-base-pgdh2, over four closes. Landed
2026-12-26, the same day the gate that makes it bite landed
(ranger-base-6moz5).

## What was accepted

MEASURED 2026-12-26 on linux, `go build ./cmd/posse` at d3f4de32, against a
scratch `RHQ_HOME` carrying this instance's real 11-PID roster. Each of these
exited 0 and wrote `state/freeze/<label>.yaml`:

    posse freeze question     -> exit 0, written
    posse freeze risk         -> exit 0, written
    posse freeze debt         -> exit 0, written
    posse freeze project      -> exit 0, written
    posse freeze vuln-private -> exit 0, written

and twelve were refused, correctly, by the roster walk — every lane label
the roster carries, `code`, `qa`, `security`, `architecture`, `devops`,
`product`, `verify`, `bug`, `feature`, `orchestration` and `ops` among them.
(One of the twelve is this instance's own vocabulary and is not named here:
the publication gate refused the first draft of this line for it, which is
the gate working. AGENTS.md, "a finding in ANOTHER repository".)

Where the five are read, none of it through a PID's labels:

| label | read at |
|---|---|
| `question` | the fire loop's and `LaunchBead`'s question refusals (dispatch.go), `SettleQuestionLabel` (settleopen.go), governance G3 (govern.go) |
| `risk` | governance G3, beside `question` |
| `debt` | `BeadClass` (beads.go) — a bead CLASS, not a lane: every census and the shop pulse line count it |
| `project` | `launch_share_label:` in config.yaml, read at launchshare.go — "a bead carrying this label is the share's class" |
| `vuln-private` | `VulnPrivateLabel` (vulnprivate.go), and an always-verify label (verifyafter.go) |

A sixth escaped with them and the finding did not probe it: **`ci-red`**,
which is ci-watch's own dedupe — the open bead carrying it is how ci-watch
knows it has already filed — and which verify-after also reads back.
`verify_labels:` is the same shape as `launch_share_label:` and was never
probed either.

## Why it bit the day it was written

The finding was filed expecting the bite at ranger-base-6moz5. That bead
landed first (commit 0104f17c), so the gate was already live when this was
read: `posse freeze question` holds every open `question` bead — the
operator's own ASK beads, and the rung a blocked seat escalates on — and
`posse freeze vuln-private` holds every private-vulnerability bead. ADR 0102
D2's own last sentence names that act as the one the ADR does not provide.

## The fix

`freezeRoutes` (internal/posse/freeze.go), two arms:

1. `freezeRoutingPID` — the roster walk, unchanged, coordinator included.
2. `freezeRoutedLabels` — every label posse's OWN code and config read back
   off a bead.

Every entry of (2) is the **identifier** the routing site uses, or the config
key it is read from — never a string retyped into the table. That is the
whole of what keeps the table from disagreeing with the code it describes: a
rename or a changed value moves both at once. The two config arms
(`launch_share_label:`, `verify_labels:`) are read live, so an instance that
verifies `-l infra` closes or splits its ration on `-l project` has those
refused with no code change. `risk` had no constant; it has one now
(`SettleRiskLabel`), beside `SettleQuestionLabel`, and governance G3 reads
both through it. dispatch's two question refusals spell
`SettleQuestionLabel` rather than a bare `"question"` for the same reason.

The refusal names WHERE, because "pick another label" is useless without
which site took it, and for these there is no PID to name:

    refused: question routes work — it is the operator's lane and the rung a
    blocked seat escalates on — the fire loop and LaunchBead refuse to
    dispatch a bead carrying it, and governance G3 reads it back
    (settleopen.go, dispatch.go, govern.go). A freeze label must not route
    (ADR 0102 D2): ...

## The same probe after the fix

MEASURED 2026-12-26, re-run through `go build ./cmd/posse` on this branch,
against a scratch `RHQ_HOME` carrying a copy of this instance's real 11-PID
roster and its real `config.yaml` (which does set `launch_share_label:
project`). `RHQ_PERSONA` is shed for the call so the authority check
(ADR 0029 §3, `PauseActor`) does not answer before the predicate under test
is reached; the home is a scratch `mktemp -d` and nothing live is written.

    question      exit 1  no file   "the operator's lane and the rung a blocked seat escalates on"
    risk          exit 1  no file   "governance G3 reads it back beside `question`"
    debt          exit 1  no file   "it is a bead CLASS: BeadClass reads it off the labels"
    project       exit 1  no file   "`launch_share_label:` in config.yaml"
    vuln-private  exit 1  no file   "what withholds a bead from a public rendering"
    ci-red        exit 1  no file   "the ci-watch dedupe"

    code qa security architecture devops bug feature orchestration ops
                  exit 1  no file   each names the PID that carries it, as before

    frozen-upstream, frozen_repo_alpha
                  exit 0  WROTE     a label nothing routes on still freezes

The last two rows are the control: without them the predicate could be a verb
that refuses everything. `orchestration` is the row that shows the
coordinator arm earning its keep — no other PID carries it.

## What the table cannot see, and why there is no census

A routing label ADDED tomorrow. The table's own comment says so. Three
mechanical denominators were examined and each was rejected on measurement,
not taste:

- **Constants whose name ends in `Label`/`Lane`.** 15 in internal/posse's
  non-test sources, of which 8 are not bead labels at all — `GovLane` is a
  severity, `skipLaneBusy` a skip reason, five in gates.go are scan names
  with spaces in them, `claudeDetectedLabel` is an agent runtime name. More
  hand-written exemptions than catches, and it misses `ClassDebt` and the
  three bare literals outright.
- **The arguments of the three read-back functions** (`hasLabel`,
  `OpenLabeledAny`, `AllLabeledAny`). Their label arguments are mostly loop
  variables and function returns — `pl`, `l`, `w`, `f.Label`, `s.Label`,
  `a.verifyLabels()` — so resolving them needs a call-graph pass, and the
  cases it cannot resolve become an exemption list with the same drift.
- **Every string constant in the package**, filtered to `ValidName` tokens.
  No syntax separates a bead label from any other token.

Each of those is ADR 0098 D4's objection ("no hand-written exemption
anywhere") pointed the other way: a census that needs an exemption table has
moved the drift, not removed it. Filed as debt rather than invented here.

## Mutation check

`bash` over four plants, each restored byte-identical, arm 2
(`-tags posse_arm2`), MEASURED 2026-12-26:

| plant | result |
|---|---|
| baseline | green |
| M1 — drop the whole code/config arm (D2's rule as it was) | RED: 7 subtests of `…RoutesOrClassifiesOn`, 2 of `…ReadFromTheInstance` |
| M2 — put the COORDINATOR exclusion back | RED: `TestWriteFreezeRefusesALabelSomePIDRoutesOn` |
| M3 — drop only the two CONFIG arms | RED: `project`, `infra` |
| M4 — `freezeRoutes` returns "" past the roster walk | RED: as M1 |

M2 is the interesting one. ADR 0102 D2's Realized note recorded "MEASURED:
re-introducing the exclusion reds one test and nothing else", and that was
true of the test as it stood — but the assertion was written on `question`,
and once the code arm exists `question` is refused whatever the roster says,
so that assertion goes GREEN with the exclusion restored. The coordinator arm
was argued on the wrong label all along: the coordinator here carries
`[orchestration, ops]`, so `question` was accepted with the arm and without
it. The arm stands on `orchestration`, which only she carries, and the
assertion is written on a coordinator-only label now (`triage`) — which is
what makes M2 red for a real reason.

## Not closed here

- ranger-base-u376z — the census this table has no mechanical denominator for
- ranger-base-piv3b — Finding 2 of the same verify round, which is about
  another repository and so is named here by its id and nothing else
  (AGENTS.md, "a finding in ANOTHER repository"). It is a decision, filed
  `-l question`, and the re-measurement is on the bead.
