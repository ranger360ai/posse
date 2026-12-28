# A filer added tomorrow is held to the one composition (ranger-base-d86f7)

2026-12-28. ADR 0102 D6a's own residual, named in ranger-base-1kklf's Lineage
row the day D6a's ten filers landed and in ranger-base-ela93's the day the
eleventh did.

D6 names posse's filers by hand — eleven `bd.Create` calls in eight files —
and those two beads wired all eleven through
`labelsWith(labelsOf(<class>), <scope or repo label>...)`. Nothing held a
twelfth to it. A filer landing next month writes `Labels: labelsOf(MyLabel)`
and the bead it files is outside every freeze's scope, silently: the absent
label reds nothing, `posse freeze` holds a bead carrying the label or whose
direct `discovered-from` parent does and nothing else (D3), and the bead still
routes to its own lane — so a reader sees a working filer. This is the shape
D6 was amended for. MEASURED 2026-12-26, over the live store hours after every
live bead had been labelled by hand: 12 of 30 open beads carried no repo label
and 6 of those 12 were verify beads, because these filers file while nobody is
watching.

## What changed

- `internal/treepins/bdnewlabels_qa_test.go` — the pin, in two tests: the
  census over the tree, and the self-test that drives the same per-file scan
  over thirteen planted sources so a clause that stopped matching does not
  look like a green tree (environread_qa_test.go's reason).
- `internal/posse/verifyafter.go` — `fileVerifyBead` spells
  `labelsWith(labels, carry...)` in the `BdNew` literal rather than composing
  into `labels` three lines above it. One line moved, its explanatory comment
  with it; no behaviour change, and `-run Verify` over internal/posse is green
  either way.
- ADR 0102's Lineage row.

## The rule, and the one decision in it

Four clauses, over every `BdNew` composite literal in a non-test `.go` file of
this module:

1. in package `posse`, it has a `Labels:` field;
2. that field's value is a DIRECT call to `labelsWith`;
3. the call carries at least one scope argument — two arguments or more;
4. outside package `posse`, the literal is itself the finding.

**Clause (3) is not decoration.** `labelsWith(labelsOf(MyLabel))` returns
byte for byte what `labelsOf(MyLabel)` returns — the composition with nothing
to compose — so a pin that read the callee alone would wave the defect
through under the fix's own name. All eleven live sites pass two arguments or
more, so the clause costs nothing today and is the only one that can catch a
filer which has read the pin and not the ADR.

**Clause (4) is free and currently vacuous.** `labelsWith` is unexported, so
no spelling outside package `posse` can satisfy clause (2) at all; the fix for
such a filer is to file through package posse, not to compose the labels
again. MEASURED 2026-12-28: zero `BdNew` literals outside internal/posse, and
the only mentions of the name out there are in the pin itself.

**The decision: a DIRECT call, which is why verifyafter.go moved a line.**
`fileVerifyBead` read

```go
labels = labelsWith(labels, carry...)
qid, err := bd.Create(dir, BdNew{..., Labels: labels, ...})
```

which is the same composition and reads perfectly well. The census that
accepts it is the problem, not the code: it has to find the last assignment to
that identifier before the literal, within the enclosing function, and then
say what that means when the assignment sits inside a branch and the literal
comes after it. That is a dataflow walk with a residual, written to admit one
site. The alternative — an exemption naming `fileVerifyBead` — moves the drift
instead of removing it (ADR 0098 D4), which is the whole reason this pin is
derived rather than registered. So the call moved into the literal, and the
rule stayed syntactic: no `go/types`, no call graph, no table. A filer that
must build its base conditionally still builds it, and still calls
`labelsWith` in the literal over whatever it built.

**Parse-only, and constraint-blind on purpose.** `parser.ParseFile` compiles
nothing and applies no build constraint, so a filer in `loadavg_darwin.go` or
behind `//go:build !darwin && !linux` is read on this linux box exactly as one
in `ciwatch.go` is — mutations 7 and 8 below are that claim, made concrete.
labelroute_qa_test.go type-checks internal/posse once per GOOS and pays 1.2s
for it because its arms need resolved types; this rule needs none.

## The ten mutations

Each plant edits a TRACKED file, runs the pin, and restores the file from a
byte-for-byte backup verified by SHA-256
(`scripts`-shaped battery kept in the session scratchpad, run by path). One
caveat worth recording for the next person: internal/treepins IMPORTS
internal/posse, so a plant in a file this box compiles must also type-check —
a plant that breaks the build does not red the pin, it stops the pin running,
which grades nothing. That is why mutation 6 spells all eight `BdNew` fields
positionally.

| # | plant | file | result |
|---|---|---|---|
| 1 | a new filer with `Labels: labelsOf(CIRedLabel)` | ciwatch.go | RED, clause 2: `Labels: is built by labelsOf, not by labelsWith` |
| 2 | a new filer with no `Labels:` field | ciwatch.go | RED, clause 1: `no Labels: field: a bead filed with no labels is in no lane and outside every freeze's scope` |
| 3 | `labelsWith(labelsOf(CIRedLabel))` | ciwatch.go | RED, clause 3: `calls labelsWith with no scope argument` |
| 4 | `append(labelsWith(...), "extra")` | ciwatch.go | RED, clause 2: `is built by append, not by labelsWith` |
| 5 | the REAL D6b site put back the way it read before this bead — composed into `labels`, `Labels: labels` | verifyafter.go | RED, clause 2: `Labels: is labels, not a labelsWith(...) call` |
| 6 | a positional eight-field literal | ciwatch.go | RED: `a positional BdNew literal: the Labels: field cannot be read by name` |
| 7 | clause-2 shape in a platform-suffixed file | loadavg_darwin.go | RED on this linux box, which compiles that file nowhere |
| 8 | clause-2 shape behind `//go:build !darwin && !linux` | backupvolume_other.go | RED on this linux box, which compiles that arm nowhere |
| 9 | `posse.BdNew{Labels: nil}` | cmd/posse/main.go | RED, clause 4: `outside package posse: labelsWith is unexported` |
| 10 | NEGATIVE — clause-2 shape in a `_test.go` file | verifyafter_test.go | GREEN, as designed |

Every plant reported exactly ONE finding and named its own clause; none
reddened another's. The control was green before the battery and after it, and
`git status` named no plant residue when it finished. The self-test's thirteen
cases cover the same ground plus a pointer literal (`&BdNew{...}`, which
reaches the scan as the same node, so the `&` needs no clause), a bare
`BdNew{...}` in a non-`posse` package (clause 4 resolves nothing, so it
reaches that spelling too) and one negative that must grade nothing at all —
`BdIssue{Labels: ...}`, another struct's field of the same name.

## What it costs

**0.086s, 0.089s and 0.090s warm over three runs** (MEASURED 2026-12-28 on
this box, at a one-minute load average of 4.48 over a five-minute 5.85, with
one suite slot held by a sibling seat throughout). It grades 11 `BdNew`
literals out of 250 non-test `.go` files, parses them and nothing else, and
takes no suite slot. `make treepins-check` is the door and needed no edit:
the file set is discovered by a `WalkDir` rooted at a relative path, which is
treewidedoor_qa_test.go's internal/treepins key, and ADR 0098's complement
door runs the package minus a priced table, so the pin was doored the moment
it was written. `TestQAEveryTreeWidePinHasADoor` and
`TestQATheTreeWideDoorsReportRealDrift` are green over it with no row added
anywhere.

## Residuals

- A filer that builds no `BdNew` literal — one handed a `BdNew` it did not
  construct, or one reaching bd by argv — is not read here. `BdNew` is this
  tree's only bead-filing struct and bdwritesources_qa_test.go is the pin on
  bd's write path; a filer past both would be a larger finding than a missing
  label. **This residual was read as covering more than it said, and
  ranger-base-w1fvh closed the rest of it.** `var n BdNew` followed by
  `n.Labels = labelsOf(MyLabel)` constructs its own `BdNew` and calls
  `Bd.Create` exactly as all eleven live filers do, so it is past neither
  spelling above — and it was graded by nothing, because all four clauses key
  on a composite literal. Clause (5) reads the identifier's POSITION instead:
  see docs/notes.d/ranger-base-w1fvh.md. What stays residual here is the
  sentence as written — a signature, which clause (5) allows on purpose.
- Clause (3) counts arguments, so `labelsWith(base, "")` passes. It is also
  harmless: `labelsWith` drops empty strings, which is `RepoLabel`'s own
  answer when it has no label it can stand behind, so abstaining and stamping
  are one call either way.
- The callee is matched by NAME, not by type (bdwritesources_qa_test.go's own
  trade): a local shadowing `labelsWith` would pass. Inside one package it is
  the identifier every reader resolves, and the error can only run toward
  over-derivation elsewhere.
- Clause (3) holds the SHAPE and never the argument. A filer handing
  `labelsWith` a label that is wrong for its bead passes here, and must: what
  a filer may copy is `BeadLabels.Scope`'s answer and nothing else, which is
  ADR 0103 D3's pin's subject one file over.
