# Five pins that were wrong about what they measured (ranger-base-k2hse)

From the verify at ranger-base-s5i53, over three closes (ranger-base-bskno,
ranger-base-v38q1, ranger-base-9onf2). All three closes' own claims verified
there, independently, and every mutation table they wrote replayed as written.
Nothing shipped is wrong, no live route moves, and no verdict changes on
today's tree: each of these is a pin whose SCOPE was narrower than the clause
it is stated in, found by a mutant its own fixture could not distinguish. The
class is ADR 0006 §6's — a pin that is wrong about what it measures is live.

Every mutant below was planted in a tracked file and restored byte-for-byte,
md5 checked either side, `go vet ./internal/posse` and `go build ./...` clean
for each. MEASURED 2026-12-29, this box, linux/amd64, go1.27.3.

## 1 and 2 — the anchor pin graded one PID and never the FIRST eligible label

`internal/posse/lanewinninglabel_qa_test.go`,
`TestQAHeadAnchorsOnItsOwnLaneOrASingleLaneLabel`.

ADR 0011 §4 states the rule as "a label's LANES are the first labels of every
non-coordinator PID carrying it", and the alias arm turns on it:
`len(lanes[l]) == 1` has to mean one LANE however many PIDs carry the
spelling. Every alias in the fixture had exactly one carrier, so one lane and
one PID were the same number and the two readings could not be told apart.
Key the register by the PID name instead of its first label — one token at
`dispatch.go:1943` — and all ten lane/route pins in that file stayed GREEN,
while over this instance's live roster two routes move and BOTH change seats,
one of them ranger-base-equhp's own `[bug, security]` shape: the exact route
§4's Alternatives measured when it REJECTED primary-first.

The second gap is in the same pin. `anchor` returns the FIRST eligible matched
label; no fixture gave one candidate two eligible labels, so returning the
LAST kept all ten green while 20 beads over the live census report a lane
label the lane was not chosen on — the defect the pin two functions below
exists to answer in its own words.

The fix is fixture, not code. A second code seat, `aaa-dev-2` carrying
`[code, feature, bug]`, gives the alias two carriers and one lane; rows 7-9's
`want` widens to both seats, and a new row 10 (`[bug, code]`) gives the head
two eligible labels — its own primary and a single-lane alias — so the order
of the two readings is visible in the label the lane is reported on. Rows 1-6
and the two anchor pins beside it are untouched: `aaa-dev-2` carries none of
`team`, `devops`, `security`, and still sorts behind the head.

    the register keyed by PID name   vet clean · BEFORE green (10/10) · now RED, row 9
                                     "lane is [watcher] (security), want aaa-dev,aaa-dev-2 (bug)"
    the anchor returns the LAST      vet clean · BEFORE green (10/10) · now RED, row 10
                                     "lane is [aaa-dev aaa-dev-2] (bug), want aaa-dev,aaa-dev-2 (code)"

## 3 — a terminating CALL left the candidate range unread

`internal/treepins/cagebdreadsite_qa_test.go`, property 3 (`cbrExits`,
`cbrFlow.scan`).

The clause says "every exit from the range before it is exhausted must be
guarded by the SUCCESS of the read", and its default arm reds a `goto` saying
silence over a shape it cannot read is the failure it exists to stop. `scan`
read `*ast.ReturnStmt` and `*ast.BranchStmt` and nothing else, so a call that
never returns left the range from an ungated path in silence. 43 `os.Exit(`
call sites and 2 `panic(` in this module's non-test Go under `cmd` and
`internal`, so it is a house idiom and not a hypothetical.

`scan` reads an `*ast.ExprStmt` now, and reds when the callee names a
terminator (`panic`, `os.Exit`, `runtime.Goexit`, or a selector whose name
begins `Fatal` or `Panic`) on a path the read does not gate. The red says the
rule cannot TELL rather than that the loop exits, because the callee is
matched by NAME and a name is not proof: a recovered panic returns, and a
`Fatal`-named method need not end anything. On the SUCCESS path it is not read
at all — an exit gated by the read opening is the property, which is the one
difference from the `goto` beside it, whose target a gate says nothing about.

    os.Exit(1) after the success break   vet+build clean · BEFORE green · now RED
    panic(rerr) in its place             vet+build clean · BEFORE green · now RED
    gwart's M6 (break unconditional)     still RED
    gwart's M10 (error sense inverted)   still RED

## The loud direction, fixed in the same clause

A CORRECT loop that normalises the candidate before reading it —
`q := filepath.Clean(p)`, then the read on `q` — reddened at
`cage.go:1809` claiming the break was ungated, because one pass over
`cbrReadNames` bound `q` and not `rerr`. It is now a fixpoint: a name bound
from a call handed the candidate, or handed a name already derived from it.
The loop was MEASURED red before and green after, with every other arm
unmoved. This file's own standing reason — a pin that reds on correct code is
a pin the next reader deletes.

## 4 — clause 6 missed every write THROUGH the field

`internal/treepins/bdnewlabels_qa_test.go`, clause (6).

Its own fault message is "a filer that composes the field and then overwrites
it undoes the composition and is graded by nothing" and its doc claims every
spelling of assignment counts. It asserted `lhs.(*ast.SelectorExpr)` outright,
so an index assignment was no left side it recognised, and `copy` is no
assignment at all. Two filers appended to a live non-test file, each composing
its labels correctly and then overwriting them, reached `Bd.Create` with a
Labels value clauses 1-4 never saw:

    n.Labels[0] = labelsOf(CIRedLane)[0]    build+vet clean · BEFORE ok · now RED
    copy(n.Labels, labelsOf(CIRedLane))     build+vet clean · BEFORE ok · now RED

`bnlFieldSel` peels a paren, an index, a slice and a pointer dereference
before the selector, and a `copy` whose destination is the field is the same
finding. Still resolved no further than the name, exactly as the clause says.
Vacuity re-derived the way clause 6's was, MEASURED 2026-12-29 over this
module's non-test Go under `cmd` and `internal`: `copy(.*\.Labels` returns
ZERO lines and `\.Labels\[` returns exactly ONE — `dispatch.go:1936`'s
`primary := ag.Labels[0]`, a READ on the right side, so no subject of a
left-side-only clause either way. Derived from today's tree, vacuous today,
no exemption table (ADR 0098 D4).

## 5 — the unsearchable floor counted entry, not measurement

`internal/posse/walldenyfileleaf_qa_test.go`.

`unsearchable++` sat at the arm's entry and the floor held the count to the
register's length. Its own message is "a row that stopped reaching it is as
silent as one that was never registered" — it held REACHING, and reaching is
not measuring. The increment is the arm's last statement now, after both
render assertions, so the count reads arms that completed.

    a narrowing one line BELOW the counter     entry-side: ok 1.869s · end-side: RED (2 of 3)
    the arm's no-measurement exit TAKEN        entry-side: ok 1.807s · end-side: RED (0 of 3)
    gwart's (a), an emptied register           still RED
    gwart's (b), the narrowing in the guard    still RED

The second of those is the lstat precondition made lenient, which is what a
venue where a mode-000 directory stays searchable does to the arm. The lenient
precondition ALONE is green either way on this box, because here the lstat
really does refuse and the exit is never taken — which is the point of the
floor. It is what reads a venue where the arm measures nothing, and this box
is not one; the mutant simulates that venue by taking the exit.

## Not closed here

- The citation correction holden left on the bead: the "NOT A FINDING" item
  carried from ranger-base-v38q1 names
  `internal/treepins/ambientcensus_qa_test.go:521`; the line is :522 at
  9a52b5bb. The measurement is unchanged — the 7725ba75^ region is 56 lines
  against a 52-line fixture, four comment lines dropped where the provenance
  says three.
- 0 of 4,895 beads in this store carry the cross-cutting label, so findings 1
  and 2 are pin gaps over code that is right today and neither is a live
  dispatch defect. That is why the bundle is `-l debt`.
