# Two pins that were wrong about what they measure (ranger-base-w1fvh)

2026-12-28. Both findings come from the verify of ranger-base-u547e, and
neither was a defect in behaviour: each is a pin that reads green over the one
case it exists to catch. Measured on the D1 host (linux 7.2.15).

## 1 — the carve's db name was graded by nothing

`codexMemoriesDBName` (internal/posse/wallexecconfig.go) is the whole key of
ranger-base-sj78i's carve: codex's memories db is a read-only, file-shaped
deny when a file is at that name, and nothing at all when there is not. Two
pins stood over it and neither could say the name was wrong.

- The render pin composes its expected path FROM the constant
  (`db := filepath.Join(h, codexMemoriesDBName)`), so it is a tautology for
  every value the constant can take.
- The live pin is the one that touches a real codex — and when the uncaged
  turn left no file at that name it answered
  `t.Skipf("NOTHING MEASURED: this codex made no <name> with memories off")`.
  The one case it exists to catch was the one case it abstained on.

MEASURED 2026-12-28, the escape verbatim: with the constant changed to
`memories_2.sqlite`, `go test ./internal/posse -run
'TestQAWallRuntimeConfigCodexMemoriesDBCarvedOnlyWhenPresent|TestLiveWallRuntimeConfigCodexRunsWithMemoriesDBReadOnly'`
read `ok`, exit 0 — a PASS on the render pin and a SKIP on the live one. Six
other mutants of the same close were killed by these two pins; this was the
only survivor. A codex release that renames or relocates the db would leave
`codexMemoriesDB` finding nothing, the carve covering nothing and the hole
sj78i closed silently open, with `make test` and `make tree-check` both green.

Not fully silent, which is worth knowing before reading the fix as the whole
story: the pin prints `wallVenueMarker`, so `scripts/posse-wall-check` in ADR
0097's venue classifies the skip as an abstention and exits 3, which D5 routes
to the watchdog. But that reader is told "a member abstained", which is
indistinguishable from "this host has no codex" — a permanent, structural
abstention reading exactly like a host-capability absence — and the pin a seat
actually runs says the name is right by construction.

**The fix is where the abstention line falls.** Once `wrcRealBinary("codex")`
has resolved AND the uncaged turn has exited 0, the host has every capability
this pin needs, and the only remaining reason for nothing being at that name
is that the name is wrong. So that read is a `t.Fatalf` now, naming
`codexMemoriesDBName` and its file as the thing to re-measure. The skips ABOVE
that point stay, because they are real host-capability abstentions: no codex
binary, no bwrap (`wrcNeedBwrap`), and a seat ended from outside
(`bgSeatAbstainIfOutside`).

MEASURED 2026-12-28 with codex-cli 0.180.0: the uncaged turn makes the db, so
the fault arm is unreached today — green before the plant and after it, 0.85s.
With `memories_2.sqlite` planted, the live pin reds and names the constant; it
is the same single-line plant, restored and verified by `git diff` reading
empty.

## 2 — a BdNew filer the census could not see

`bnlFilingsIn` (internal/treepins/bdnewlabels_qa_test.go) keyed on
`*ast.CompositeLit`, so every one of ranger-base-d86f7's four clauses graded a
literal and nothing else. A filer written as

```go
var n BdNew
n.Title = "t"
n.Labels = labelsOf(CIRedLabel, CIRedLane)
return bd.Create(dir, n)
```

passed every clause by never being graded. It type-checks, compiles, calls
`Bd.Create` exactly as all eleven live filers do, and files a bead with no
scope or repo label — which is the whole of what d86f7 exists to stop.

**d86f7's own residual does not dispose of it.** That residual names two
spellings — a filer "handed a `BdNew` it did not construct" and one "reaching
bd by argv" — and argues that a filer past both would be a larger finding than
a missing label. This one is past neither: it constructs its own `BdNew`.

### Clause (5): the identifier's position, not a dataflow

The honest derivation was already in the finding, as a grep:

    grep -rn 'BdNew' --include='*.go' cmd internal | grep -v '_test.go' | grep -v 'BdNew{'

MEASURED 2026-12-28, that returns five lines — the type declaration
(beads.go:1594), two signatures (beads.go:1618, wallwatch.go:383) and two
comments. So today's tree has exactly three positions for the name, and the
clause is them: **every `BdNew` identifier in a non-test file is the type's own
declaration, a signature (parameter, result or receiver), or the type of a
composite literal; anything else is itself the finding.** Vacuous today, no
exemption table, and ADR 0098 D4's property intact — the pin is the thing that
says no. It stays syntactic: `bnlAllowedRefs` marks the identifiers in those
three positions and the scan reports the rest, so nothing is resolved and no
assignment is followed.

Reading the POSITION rather than the construction is what makes it reach more
than the spelling that escaped. `new(BdNew)` is the same hole; so is the
`[]BdNew` of a slice whose elements elide their type — `[]BdNew{{Labels: …}}`
reaches the scan as a literal with a nil type, which `bnlIsBdNew` cannot see
and no clause above reads. A signature is allowed on purpose: a function
handed a `BdNew` did not choose its labels, and the literal handed to it is
graded wherever it was written. That is d86f7's residual as it was actually
written, and it stays.

### Mutations

Four, each planted in a TRACKED file, run, and restored from HEAD with the
SHA-256 verified (battery in the session scratchpad, run by path — AGENTS.md's
shape). The plants that this box compiles also type-check, for the caveat
d86f7 recorded: a plant that breaks the build stops the pin running, which
grades nothing.

| # | plant | file | result |
|---|---|---|---|
| 1 | the finding verbatim: `var n BdNew`, fields assigned, `bd.Create(dir, n)` | ciwatch.go | RED, clause 5, at the declaration's line |
| 2 | `n := new(BdNew)`, `n.Labels = labelsOf(…)` | ciwatch.go | RED, clause 5 |
| 3 | `[]BdNew{{Title: …, Labels: labelsOf(…)}}` — elements eliding their type | ciwatch.go | RED, clause 5, on the slice's element type |
| 4 | a bare `var … []BdNew` in a platform-suffixed file | loadavg_darwin.go | RED on this linux box, which compiles that file nowhere |

Each reported exactly ONE finding at its own line, and the eleven live
literals went on being graded through all four (`graded 11 BdNew literals`).
Every file was restored with a matching hash; `git status` named no residue.

Eight cases went into the self-test beside them, which drives the same
per-file scan over source it writes itself: the three spellings above, a `var`
declaration outside package `posse`, and four negatives that must grade
clean — the type's own declaration, a signature in both a function and an
interface method, a factory whose result type is `BdNew` and whose literal is
still graded, and a method with a `BdNew` receiver. Twenty-one cases now.

### What it costs

**0.112s, 0.131s and 0.145s warm over three runs** (MEASURED 2026-12-28 on
this box, at a one-minute load average of 5.90 over a five-minute 4.54, with
BOTH suite slots free throughout), against **0.086-0.090s** for the four
clauses alone (d86f7, at a load of 4.48 with one slot held). Clause (5) adds
one identifier pass per file over a parse both halves already pay, and the
self-test grew by eight cases. `make treepins-check` is the door and needed no
edit: the file set is still discovered by a `WalkDir` rooted at a relative
path, which is treewidedoor_qa_test.go's internal/treepins key, so nothing
here is registered anywhere. No pin was added or removed, so the class
`make tree-check` runs is unchanged.

## Residuals

Both of d86f7's remaining residuals stand as written (clause 3 counts
arguments; the callee is matched by name). For finding 1, the render pin is
still a tautology about the NAME and is meant to be — what grades the name is
the live pin, on a host that has a codex, and a host without one still learns
nothing.
