# A pin graded against itself: the mutant that aims at the code the pin was written against (ranger-base-fntws)

2026-12-28. One live finding of the ranger-base-g9v77 verify, closed by one
new file: `internal/treepins/cagebdreadsite_qa_test.go`. No production code
changed.

## What escaped, and why the close's own grading could not see it

ranger-base-1blsm's fix had two halves. `goInstallBins`
(`internal/posse/cage.go`) orders the two paths `go install` may have left a
cross-built binary at, by comparing the target pair to a host pair it takes as
a **parameter**; and `BuildCageImage`, one scope out, hands it the real host
and reads every candidate it returns, first that opens.

The close wrote two good pins — a four-row table and a live arm that asks `go`
itself — and graded them with five mutants, all killed. Every one of those
mutants, and both of those pins, are stated over `goInstallBins`. The bead was
filed about the `os.ReadFile` in `BuildCageImage`, and nothing read that line
at all. **A mutant aimed at the code the pin was written against grades the
pin against itself**, and the five kills were all real and all beside the
point.

Two properties of the call site were therefore unheld:

1. the host pair argument is `runtime.GOOS, runtime.GOARCH`. The helper takes
   it as a parameter precisely so the darwin case is testable from a Linux
   box, which makes this argument the one place the real host enters — so a
   hermetic test of the helper cannot see it, by construction.
2. the read **loops**. Index the slice and one wrong-ordered pair is a dead
   build again.

Each half alone is behaviourally harmless, which is the fix's belt working, so
the regression needs both edits — and dropping the loop as redundant is the
likelier one. It leaves the tree correct today and wrong the day anyone
re-orders the helper.

## The grading, planted in the live source

MEASURED 2026-12-28, this box, linux/amd64, go1.27.3, at HEAD `e76c09cc`.
Every mutant is planted in `internal/posse/cage.go` and restored after;
md5 `8488e591178e9dfedb3da2fdb7bcb58d` before and after the battery.

| mutant | `go vet` | the helper's own pins | this pin |
|---|---|---|---|
| M0 unmutated | clean | GREEN | GREEN |
| M1 the filed defect verbatim, both halves | clean | GREEN | RED (4) |
| M2 host pair hard-coded, loop intact | clean | GREEN | RED (2) |
| M3 loop dropped, host pair right | clean | GREEN | RED (2) |
| M4 signature re-ordered, call not updated | clean | RED | RED (2) |
| M5 host pair via locals — a CORRECT refactor | clean | GREEN | GREEN |

M1-M3 are the escapes: every other test in the tree was green over them, `go
build ./...` included. **M4 is not an escape** — the existing table reds on a
re-ordered signature by itself — and it is in the battery for a different
reason: it is the one case where a *positional* pin would have read the call
wrong. It grades the derivation, not the property. M5 is the false-positive
control; a pin that reds on correct code is a pin the next reader deletes.

## What keeps a source pin from being a spelling

The standing objection to a source pin is that it holds a spelling and goes
quiet the moment the spelling changes. This one holds one spelling and derives
the rest from it:

- the host-pair argument **positions** are read off `goInstallBins`' own
  parameter list, by the parameter names `hostOS` and `hostArch`. Re-order the
  signature and the pin reads the new order (M4's first half). Rename those
  parameters and the pin **refuses to grade** rather than passing — a rule
  that cannot find its subject reports absence exactly as a clean tree does,
  so absence is a `t.Fatalf` with the reason in it.
- the loop half asks that the returned slice be the subject of a `range` whose
  value is handed to *something*, and that it never be indexed. It names no
  reader: `os.ReadFile` could become anything and the property is unchanged.
- a one-hop resolution is allowed on the host pair, so `host := runtime.GOOS;
  goInstallBins(…, host, …)` passes (M5).

The control arm has 14 planted cases, including every mutant above and four
no-subject cases where the rule must refuse a verdict.

## What was considered and declined

Lifting the read into a `firstThatExists` helper with a row in the existing
table. It holds property 2 hermetically and property 1 **not at all**, so this
file would still have to exist — and it churns a function nothing on this
instance can run (`posse cage build` is unreachable today, ADR 0074, "Live
exposure today: none"). A second behaviour pin is not proposed for the same
reason the close wrote none: reaching that read needs a container engine on
PATH and a ~13s `go install` of bd.

## Where it lives, and its door

`internal/treepins`, like every source pin whose subject is `internal/posse`:
that package is ~950s and a pin nobody's `-run` filter names is unreachable
exactly when it matters (ranger-base-rulbl's class). It reads **one named
file** and enumerates nothing, which is the enumeration rule's own stated
negative case — so no Makefile door variable derives it, and `make
treepins-check` runs it as the complement either way (ADR 0098 D4).

Not claimed: that this is dataflow. The one-hop resolution accepts any
assignment of the right selector to the name anywhere in the body, so a name
assigned `runtime.GOOS` and then overwritten reads as clean. Holding that would
need a real analysis, and the shape it would catch is one nobody writes.
