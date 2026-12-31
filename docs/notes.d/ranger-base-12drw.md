# A one-call pin that read any receiver's render (ranger-base-12drw)

From the verify at ranger-base-evgzj, over the close of ranger-base-231jo.
That close installed `TestQASeatbeltProfileIsRenderedOnlyThroughTheRegister`
in `internal/posse/seatbeltcarveout_qa_test.go` — `go/parser` over that one
file, counting `SeatbeltProfile` call sites and asserting the one is inside
the register's `render`. Everything else the close claimed verified there.
What was wrong is the pin's own selector.

## What it measured, and what it said it measured

The positive half selected the register's method by NAME and the mere
presence of a receiver:

    if !ok || fn.Body == nil || fn.Name.Name != "render" || fn.Recv == nil {

The receiver's TYPE was never read, while both of the pin's messages named
one — `sbProfileArgs.render makes %d SeatbeltProfile calls`, and `%d of them
in render`. So any method named `render`, on any receiver in the file,
counted as the register's. Two consequences, both measured.

**A false green over the exact state the positive half exists to catch.**
That half's own comment says it is there because "without it a file that
renders nowhere at all, its `render` gutted, reads green here". Gut
`sbProfileArgs.render` AND give any other receiver a `render` holding the one
call, and `all == 1`, `inRender == 1`, both arms satisfied, pin green — while
the register renders nothing.

**Misattribution with no gutting at all.** A second `render` on an unrelated
receiver red the pin as `sbProfileArgs.render makes 2 SeatbeltProfile calls`
and named a call site in a declaration that is not that method, so the
diagnostic sent its reader to the wrong `render`.

The suite is not blind to the first shape even where this pin was:
`TestQACarveOutNamesTheConstitutionTheGatesAndTheHooks` and
`TestQAStateDirIsDeniedWholeAndTheAuditLogsSurvive` index the rendered text
and red when `render` returns `a.persona`. So it is this pin failing at its
stated job rather than a hole in the suite — and the second shape needs no
second test to be wrong, and is reachable with one added declaration.

## What landed

The filter reads the receiver's type, value or pointer, and `const recv =
"sbProfileArgs"` is the register's name in one place — both messages are
rendered from it, so they are now true of what the loop counts. The register
is also ASSERTED and not only filtered for: the count of `render`
declarations on that type must be exactly one, because a renamed or retyped
register matches nothing and a filter alone reports that as "0 calls" — a
true count of a method the file no longer has, which is the one reading of
this pin that sends nobody anywhere.

The pin's head comment also now names the limit it did not name: both arms
match the renderer by the IDENTIFIER at the call, so a call through a
function value (`fn := SeatbeltProfile; fn(…)`, or a package-level `var
sbAlias = SeatbeltProfile`) is matched by neither — measured green both ways
on the ranger-base-evgzj verify. Widening the walk to every reference is a
decision and not an oversight: the signature pin two declarations up refers
to `SeatbeltProfile` twice through `reflect`, and those two references would
have to stay exempt.

## The pin, mutated

MEASURED 2026-12-31, linux/amd64, this box, `go test -count=1 -run
TestQASeatbeltProfileIsRenderedOnlyThroughTheRegister ./internal/posse`. Each
mutant planted in the tracked file and restored from a byte copy taken before
anything ran; pin green either side, tree restored clean. Scripts
`mutants.sh` (M0–M5) and `mutants2.sh` (M4a/M4b) in the session scratchpad.
The decoy is

    type sbMutantArgs struct{ persona string }
    func (m sbMutantArgs) render() string {
        return SeatbeltProfile(m.persona, nil, nil, SeatbeltCarveOut{})
    }

| mutant | before | after |
|---|---|---|
| the decoy, register intact | RED, but as "`sbProfileArgs.render` makes 2 calls", naming the decoy's site | RED — "2 call(s) in the file, 1 of them in `sbProfileArgs.render`", both sites named |
| the decoy PLUS `render` gutted to `return a.persona` | **GREEN** | RED — "makes 0 SeatbeltProfile calls" |
| the same, decoy declared BEFORE the register | **GREEN** | RED — identical, so declaration order carries nothing either way |
| the register renamed and this pin not told | n/a | RED — "declares 0 `render` method(s) on sbProfileArgs" |
| the register renamed by one global substitution, `recv` included | n/a | GREEN — a consistent rename is not a defect, and this is the arm that says the assert is not a tripwire on refactoring |
| `render` converted to a pointer receiver, its two composite-literal call sites assigned first | n/a | GREEN — the `*ast.StarExpr` unwrap, which nothing in the file exercises today because both of those call sites render from a literal |

The second and third rows are the finding. The fifth and sixth are the two
arms the fix adds that had to be shown NOT to red: a pin that reds on a
faithful rename, or on the receiver form a future register would most likely
take, buys its strictness from somebody else's afternoon.

## What this costs the table it corrects

`docs/notes.d/ranger-base-231jo.md` grades the same pin over three mutants —
a bare call put back, `render` gutted, a package-level `var` — and all three
are bare-call or gutted-only shapes with no second `render` in the file. The
table is true of what it measured and under-states the pin by the one shape
that defeated it, which is the general lesson here and not a slip: a mutation
battery grades a predicate only over the mutants somebody thought of, so the
shape to reach for is the one that satisfies the pin's arms while breaking
what they stand for.
