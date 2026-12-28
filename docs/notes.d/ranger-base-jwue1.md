# The type becomes the boundary: ADR 0103 D3's pin, and the thirty-one gradings that hold it (ranger-base-jwue1)

2026-12-28. Slice 3 of 3 of ADR 0103. Slices 1 and 2 (ranger-base-c9a6b,
ranger-base-grqp5) gave a bead's labels one named type and gave every label
posse routes on one registered constructor, then migrated every read site onto
them. This is the thing that keeps them migrated:
`internal/treepins/labelroute_qa_test.go`, four arms, doored by
`make treepins-check` with no Makefile variable to register it in.

One production change came with it, and it is the subject of arm (d) —
`labelAnySelector` in `internal/posse/labelroute.go`, with
`Bd.OpenLabeledAny` and `Bd.AllLabeledAny` (`internal/posse/beads.go`)
spreading it. Before that move, the bd argv that SELECTS by label was built at
the two `bd list` calls; the ADR's D3(d) and this bead's title both say it
belongs where the Routes it names come from.

## Why a pin at all, said once

Nothing in the compiler holds slices 1 and 2. `BeadLabels` is a named slice,
so it still ranges, still indexes, and is still assignable to a `[]string`
parameter; `Route`'s fields are unexported only to callers OUTSIDE package
posse, where no reader that matters lives. The migration is a state one
landing can undo by accident, which is the same thing ADR 0103's Context says
about a hand-kept census — `freezeRoutedLabels` was wrong one day after it
landed.

**The boundary file is never typed.** It is `fset.Position(obj.Pos())` of the
type object itself, so moving or renaming `labelroute.go` moves the boundary
with it and there is no second copy of the file name to drift from the first.
That is ADR 0098 D4's rule one level down: no exemption table, because there
is nothing to exempt.

## What it reads

Every non-test file of `internal/posse`, type-checked with `go/types`, once
per GOOS (linux and darwin), plus every other non-test package in this module
that imports it — derived from `go list`'s own `.Imports`, which today is the
root package and three under `cmd/`, and typed nowhere.

Two decisions worth knowing about:

- **The file set per GOOS comes from `go/build`'s `MatchFile`**, so a
  `//go:build` line, a legacy `// +build` line and a `_darwin.go` filename
  suffix are all read by the thing that defines them. Sixteen of
  internal/posse's non-test files are behind a constraint and ten carry a
  platform suffix.
- **The dependencies are resolved from EXPORT DATA, not from source**: one
  `go list -deps -export` per GOOS, read back through
  `importer.ForCompiler(fset, "gc", lookup)`. That is what makes the darwin
  pass honest — a darwin file importing `golang.org/x/sys/unix` is checked
  against darwin's `unix` and not against this box's. A source importer
  (`importer.ForCompiler(…, "source", …)`) takes a pointer to the global
  `build.Default`, so varying GOOS through it would mean mutating process-wide
  state from a `t.Parallel` test; export data needs no such mutation. A type
  error is fatal to the pin rather than collected and ignored, because every
  arm reads `info.Types` and a check that failed quietly is an arm that
  reports nothing.

## One test, five subtests, and why not five tests

Parsing and type-checking both platforms is the whole cost of this pin — 1.2s
against microseconds for any arm that reads the result — so five top-level
tests would either do that work five times or share it through a package-level
memo. The first draft did the latter, and `make test`'s `verify-parallel`
prerequisite caught it immediately: `cmd/testparallel` reported all five tests
`UNCLEARED` on `pkgvar(lrpLoadFor:lrpCache)`, and the remedy on offer was five
clearance rows in `parallelOK` arguing the mutex (the fifth kind of clearance,
which `acReCache` already holds). That argument would have been true. It was
also avoidable: the pin is now ONE test whose body loads both platforms and
whose arms are subtests reading what it loaded, so the package has no mutable
state to argue about, the work is done once, and `parallelOK` gained nothing.
A seat that wants one arm filters it —
`-run 'TestQALabelRouteIsTheBoundary/linux/b_'`.

The gate was right and it was right at no cost. Worth recording because the
first shape looked correct, compiled, and passed its own tests; what reddened
was the prerequisite nobody types.

## The thirty-one gradings, planted in the live source

MEASURED 2026-12-28, this box, linux/amd64, go1.26.10, over `internal/posse`,
`cmd/posse` and the two platform-only files named below, at HEAD `0e97a172`
plus this bead's own changes. Every mutation is planted in a TRACKED file, the
pin is run, the file is restored from a byte-for-byte backup, and the restore
is verified by SHA-256 against the pre-plant digest — not by `git restore`,
which would have taken this bead's own uncommitted work with it. The rig is
`lrplib.py` and `lrp-grade.py`, run by path from the session scratchpad
(AGENTS.md, "Shapes that stall the seat": a battery that mutates goes in a
script file).

**31 of 31 behaved as designed.** Every positive reds its own arm and no
other, and every negative reds nothing.

### One per arm, no leaks between the four

| arm | planted in | the mutation |
|---|---|---|
| (a) | verifyafter.go | `verifyOneLine(is.Labels.Display())` → `verifyOneLine(strings.Join(is.Labels, ", "))` |
| (a) | dispatch.go | the prompt head's `labels:` line rewritten as a `range ctx.Labels` |
| (b) | verifyafter.go | one element of `[]Route{verifySkipSecurityLabel, …}` replaced by an elided `{label: "security", why: "forged"}` |
| (c) | beads.go | a second decoder: `type bdLabelPeek struct { Labels []string \`json:"labels"\` }` |
| (d) | beads.go | `Bd.OpenLabeledAny` put back to its pre-fix shape, `"--label-any"` spelled at the `bd list` call |
| (d) | beads.go | a new `b.listIssues(dir, "list", "-l", l, "--json")` — bd's own `-l` on a listing verb, no writing verb in the argv |

The (b) mutation is that arm's whole content. `[]Route{a, b}` is NOT a Route
composite literal — the literal's own type is the slice and its elements are
already Routes — so verifyafter.go's live slice keeps compiling, while an
elided `{…}` inside it is recorded by `go/types` as a `Route` and reds. The
arm reads `info.Types` and not `cl.Type` for exactly that reason.

### Every remaining branch of arm (a)

Arm (a) is one sentence and fourteen shapes, and a branch that ships ungraded
is a branch that is not there. Each of these is a planted function in
verifyafter.go, each reds (a) alone under both platforms: **indexed**;
**sliced**; **converted** (`[]string(bl)`); **returned** as a `[]string`
result; **appended** into a `[]string`; **copied** into one; **declared** into
a `var out []string = bl`; **assigned** to one; used as a **struct field**, a
**map value** and a **slice element** of type `[]string`; **sent** into a
`chan []string` and into a **defined channel type** over one; and reached
**through an alias** (`type lrpAlias = BeadLabels`).

The alias row is why the predicates call `types.Unalias` and not
`Underlying()`. An alias is the same type under another spelling and must
answer the same; a DEFINED type over the same underlying slice is a different
type and must not — which is the whole of what arm (a) is about. Both halves
are graded: the alias reds, and a `type lrpDefined []string` does not. The
channel is the one place the question goes the other way, and the pin says so
at the branch: a `type C chan []string` still sends `[]string` elements, so
there the reading IS through `Underlying`.

### Arm (c) reads the tag the way encoding/json reads it

Two more plants, each reddening (c) alone: `json:"Labels"` on a `[]string`
field, and `json:"labels,omitempty"`. The first is the one that matters —
encoding/json prefers an exact tag match and then falls back to a
case-insensitive one, so `json:"Labels"` decodes bd's `labels` exactly as
`json:"labels"` does, and the first draft of this arm compared bytes and would
have waved it through. A `json:"labels,omitempty"` field that IS a
`BeadLabels` reds nothing, which is the options half read from the other
side.

### The negatives, because a discriminator that says yes to everything is none

| planted in | the mutation | red |
|---|---|---|
| verifyafter.go | `len`, `cap` and two method receivers on a BeadLabels | nothing |
| verifyafter.go | `BeadLabels(ss)` and `append(BeadLabels(nil), bl...)` — filling a BeadLabels slot, and converting INTO one | nothing |
| verifyafter.go | `type lrpDefined []string` ranged and joined | nothing |
| verifyafter.go | a `json:"labels,omitempty"` field that IS a `BeadLabels` | nothing |
| verifyafter.go | a `Bd` method whose argv is `{"update", id}` then `append(…, "-l", l)` | nothing |
| herdr.go | `-l label` added to `[]string{"workspace", "create", "--label", …}` | nothing |

The last is the false positive ADR 0103 D3(d) names by name. herdr's receiver
is its own backend and not `posse.Bd`, so the arm never looks at that call's
arguments — held now by a reading rather than by a sentence. The one above it
is the other half of the same line: filing a label is not routing on one, and
`Bd.Create`'s real argv shape (`args := []string{"create", …}` then
`append(args, "-l", …)`) is what arm (d)'s one-function literal walk exists to
read.

### The venue controls

| planted in | compiled by | red |
|---|---|---|
| proctable_darwin.go | darwin only | `GOOS=darwin` **and no other** |
| wallwatch_linux.go | linux only | `GOOS=linux` **and no other** |
| cmd/posse/main.go | both, and its view of the type is EXPORT DATA | **both** |

The first two are the reason the second GOOS pass exists: a reader of
`proctable_darwin.go` is invisible to a check run on this box alone, which is
the decay `armtags_qa_test.go`'s arm 8 and `make land-check`'s cross-GOOS steps
were each written for. The third is the reason type identity here is
`(package path, name)` and never pointer equality — the subject package is
checked from source and its importers against its export data, so the same
declaration is two different `*types.Named` values, and a pointer comparison
would have answered false for every venue but the first while looking exactly
like this one does.

### The non-vacuity half, in the suite itself

The `the_census_can_still_say_no` subtest is the part that stops a green run
from meaning nothing, because the gradings above are evidence from one
afternoon and this one runs on every landing. Per GOOS it holds: at least two
venues; a subject file set of at least 100 files; a `_<thisgoos>.go` file
present and the other platform's absent; both boundary files existing on disk
and being the SAME file (the ADR draws one boundary, and two would be a pin
whose prose disagrees with it); and lower bounds on each of the five readings
an arm depends on — a BeadLabels-typed expression, a Route composite literal,
a call whose receiver is `posse.Bd`, a `--label-any` literal, and two
`json:"labels"` fields. Lower bounds and never exact counts, because an exact
one is a line every unrelated landing has to come back and edit.

## What it costs

MEASURED 2026-12-28, this box, linux/amd64, 16 cores, warm build cache, one
suite slot held throughout by a sibling seat running a full suite, with the
second free. The pin's own three runs are the FINAL file; the two door
readings are the final file too, taken immediately after:

| reading | wall | load (1/5/15 min) |
|---|---|---|
| the pin, warm, three runs | **1.197s · 1.220s · 1.202s** | 5.24 / 5.77 / 8.91 |
| the pin, first run of a session (darwin export data cold) | 4.347s | — |
| `make treepins-check` with the pin on the line | 51.393s | 17.60 / 9.03 / 9.82 |
| `make tree-check` | 64s | 14.28 / 9.92 / 10.08 |

An earlier shape of the same pin, before the arm-tag refactor and arm (c)'s
EqualFold, read 1.251s · 1.225s · 1.084s at a load of 9.73, inside a
`treepins-check` of 54.861s and a `tree-check` of 76s. Nothing here moved for
a reason that is the code's: 1.08-1.25s against 1.197-1.220s over six runs at
loads of 5 to 10 is one band, and the 2.3s a door lost is the box.

ADR 0103 D3 priced a `go/types` check of internal/posse's non-test files at
1.38s and 1.63s from a scratch module with one unresolved import, and ASSUMED
the in-module figure within a second of it. **In-module, both platforms, four
venues and five subtests: 1.20s** — so the ASSUMED figure was right, and the
second platform and the three importing packages are inside it. That is the
one number this bead could have got wrong.

The 4.347s first reading is the cross-GOOS cache and not the pin: `go list
-deps -export` for darwin took 1.997s with that cache cold and 0.440s warm,
measured directly. `make land-check` — already on `tree-check`'s line — vets
`GOOS=darwin` over the same graph, so on any tree where that door has run the
cache is warm before this pin asks. A genuinely cold box pays the
cross-compile once.

`make treepins-check` read 49-52s on 2026-12-26 (ranger-base-a3ntx) at a
one-minute load of 7.32-9.24 with both slots free; this 51.393s is at a load
of 17.60 with one slot held, and the pin's own ~1.2s is inside it. Neither of
this bead's door readings is like-for-like against that entry on both
variables that entry says track, and this fragment does not claim one —
the 51.393s is inside the same band at more than twice the load, and the only
honest reading of that is that the pin cost less than the box's noise.

## Residuals, accepted

- `BeadLabels.Display()` returns a string and a string can be searched. ADR
  0103 accepts this already; no type check follows output.
- Labels decoded into a `map[string]any` are not a `json:"labels"` field, so
  arm (c) cannot see them.
- Arm (d)'s `--label`/`-l` half reads the literals of one call and of the
  slice variable it spreads, within the enclosing function — the shape
  `Bd.Create` actually has (`args := []string{"create", …}` then
  `append(args, "-l", …)`). An argv assembled across two functions, or one
  whose flag is a computed string, is outside it. The `--label-any` half needs
  no such walk at all, which is why `labelAnySelector` exists and why that is
  the spelling the readers use.
- `lrpWritingVerbs` is `create` and `update`, and it is the one hand-kept
  thing in the pin. It is FAIL-CLOSED, which is what makes that acceptable: a
  bd verb added tomorrow that takes `-l` and is not in that set reds, so the
  list can only cost somebody a deliberate row with a reason, never a silence.
- TEST files are not read. D3 says so in as many words, and it is deliberate
  rather than a gap: the 123 `Labels: []string{...}` literals in
  internal/posse's tests are exactly what the named-slice decision was made to
  keep compiling (ADR 0103 D1), so a test ranging a BeadLabels is not the
  thing this pin is about.
- A routing site in another repository is outside this tree.
