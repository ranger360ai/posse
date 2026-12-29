# ranger-base-9onf2 — three pins that were wrong about what they measured

From the ranger-base-q33n3 verify of four closes (ranger-base-fntws,
ranger-base-g4l0h, ranger-base-w1fvh, ranger-base-z54g4). No behaviour was
wrong anywhere: each subject function is correct, and each close's own
mutation table replayed as written. What escaped in all three cases is the
same shape — a pin that grades the spelling of a property instead of the
property — so each fix is a clause, a control, and a measurement.

MEASURED 2026-12-28, this box, linux/amd64, go1.27.3, at 4d68a5ec. Every
mutant was planted in a tracked file and restored from a byte-for-byte copy;
`md5sum internal/posse/cage.go` read `8488e591178e9dfedb3da2fdb7bcb58d` and
`internal/posse/ciwatch.go` `60ebe61b5b70f0d8065466e979239222` either side of
every plant, `git status` was empty before and after, and
`go run ./cmd/checkorphans` was clean.

## 1 — a loop pin that read shape and not control flow

`internal/treepins/cagebdreadsite_qa_test.go`, property 2 (`cbrLoop`), from
ranger-base-fntws (commit 0e97a172).

The pin's name, its doc comment and its red all said "every candidate has to
be tried, first that opens". What it checked was that the candidate slice is
the subject of a `range`, that the range value reaches some call, and that
the slice is never indexed. A loop satisfying all three and reading only the
first candidate was green.

Reproduced, both mutants planted at `internal/posse/cage.go:1806-1810`:

| mutant | `go vet` | pin BEFORE | pin AFTER |
|---|---|---|---|
| M6 the loop kept, `break` unconditional | clean | `ok` 0.016s | RED, 1 finding |
| M10 the error sense inverted (`rerr != nil`) | clean | `ok` 0.019s | RED, 1 finding |
| M11 the read on its own line + a success guard, host pair through locals (CORRECT) | clean | — | GREEN |

M6 is behaviourally identical to the close's own M3 ("loop dropped, host pair
right"), which the pin reds with 2 arms. M10 is the plausible one: one
character, the exact shape property 2 reads. On a native host `cand[0]` opens,
the loop goes on to `cand[1]` which does not, `rerr` is set and the build dies
at "linux bd not where go install left it" — ranger-base-1blsm's symptom, on
the one host class the bead was filed for.

**The fix** is property 3 (`cbrExits`/`cbrFlow`): every exit from the range
before it is exhausted — a `break` that binds to it, a `return` from any
depth, a `continue` to an enclosing loop's label — must be guarded by the
SUCCESS of the read the body performs on the candidate. Gating alone is not
enough, because M10 is gated; the sense is the property. What a success test
may be stated over is derived — the names bound from a call that was handed
the candidate, whatever that call is — so the clause names no function, as
property 2 does not. The one thing it spells is `== nil`, which is how Go says
a read opened.

Three spellings of the same guard pass, each with its own control in arm 2:
`if b, rerr = os.ReadFile(p); rerr == nil { break }`; the read on its own line
then the guard; and `if rerr != nil { continue }` with the exit after it. So
do a labelled break out of a success test, a labelled continue to the range's
own label, and a bare `break` inside a nested switch (which binds to the
switch). Arm 2 went from 14 cases to 27: six controls and seven reds.

Said out loud in the file, because it costs the next writer something: the
clause is STRICTER than "every candidate is tried". A hard-error abort
(`if !os.IsNotExist(rerr) { return rerr }`) reds, deliberately — abandoning
the remaining candidates on a condition that is not "this one opened" is the
whole of what broke, whatever the condition is. A `goto` reds too, saying it
cannot be read rather than passing.

## 2 — a BdNew census past a post-literal field assignment

`internal/treepins/bdnewlabels_qa_test.go`, clause 5 / `bnlAllowedRefs`, from
ranger-base-w1fvh (commit 0d758570).

Clause 5 grades an identifier's POSITION, and the type of a composite literal
is an allowed position — correctly, since clauses 1-4 grade that literal. But
they grade the literal as WRITTEN, and an assignment to the value's `Labels`
field afterwards undoes the composition without producing any `BdNew`
identifier for clause 5 to see.

Reproduced, appended to `internal/posse/ciwatch.go`:

```go
func qp3PlantOverwrite(bd Bd, dir string, scope []string) (string, error) {
	n := BdNew{Title: "t", Type: "bug", Labels: labelsWith(labelsOf(CIRedLabel), scope...)}
	n.Labels = labelsOf(CIRedLabel, CIRedLane)
	return bd.Create(dir, n)
}
```

`go build ./...` clean; the pin read `ok` 0.266s BEFORE, and AFTER it reds at
`internal/posse/ciwatch.go:1771` with one finding naming the assignment, the
twelve literals (eleven live plus the plant's, which is clean — what is wrong
with that filer is the line after it) all still graded.

**The fix** is clause 6: in a non-test file, no assignment's left side selects
a `Labels` field. It resolves nothing — it reads the selector's name and never
what it selects on, the same trade clause 2 makes on the callee and clause 5
on the identifier, and it can only over-derive in the loud direction. MEASURED
2026-12-28: `grep -rn '\.Labels *=' --include='*.go' .` over this module's
non-test Go returns zero lines, so the clause is derived from today's tree,
vacuous today, and needs no exemption table (ADR 0098 D4). It reads the LEFT
side only: `got := n.Labels` is a read, not a composition, and passes.

Six self-test cases (21 → 27), including clause 6's false-positive control —
the same literal with nothing assigned after it. Three clause-5 cases now
expect two findings, since a declared-then-assigned filer is clause 5's value
and clause 6's assignment; the self-test harness grew a `wantAlso` field for
that.

Cost: 0.098-0.102s warm over three runs (one-minute load average 7.67, one
suite slot held by a sibling seat), against 0.112-0.145s for clause 5's own
reading. Clause 6 adds no pass — it is a case in the `ast.Inspect` switch
clause 5 already walks — so the reading came back below the one before it,
which is a cost inside this command's run-to-run spread and not a speed-up.

## 3 — a witness register with no floor

`internal/posse/walldenyfileleaf_qa_test.go`, `dflUnsearchable` and its guard,
from ranger-base-z54g4 (commit 4d68a5ec).

The unsearchable-directory arm runs only for a row named in `dflUnsearchable`.
The guard beside it grades the register's KEYS — each must name a row of
`dflCases` — and never its count. Empty the map and the arm runs nowhere, the
guard's loop iterates zero times, and the pin is green: the same class of edit
the bead was filed to stop.

Reproduced:

| mutant | pin BEFORE | pin AFTER |
|---|---|---|
| `var dflUnsearchable = map[string]bool{}` | `ok` 9.303s | RED: "dflUnsearchable is empty" |
| the arm narrowed so one registered row no longer reaches it | — | RED: "ran in 2 subtests, want 3" |
| live tree | `ok` 9.303s | `ok` 10.131s |

The close's own pairing — the empty register plus `denyFileLeafRefusal`'s
lstat-error arm narrowed to a `continue`, which reds three subtests on its own
— read `ok` 8.865s before this fix, the arm narrowed and its witness gone,
both silent.

**The fix** is a floor, in two independent arms: an empty register is a
finding whatever the euid, and the count of subtests that actually reached the
arm must equal `len(dflUnsearchable)`. The count arm stands down as root,
where a mode-000 directory is searchable and the arm cannot run at all; it
logs that it did. The subtests are sequential (no `t.Parallel` anywhere there,
because the fixture sets HOME), so a plain increment is the count.

## Not a finding

`ranger-base-g4l0h` verified clean on the verify bead; nothing here touches
it. The verify's own re-grading of all three closes' mutation tables is on
ranger-base-9onf2's description and was not re-run.
