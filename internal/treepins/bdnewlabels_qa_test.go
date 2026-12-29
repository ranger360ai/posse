package treepins

// BDNEWLABELS — the pin that holds ADR 0102 D6a to a filer written TOMORROW
// (bead ranger-base-d86f7, the residual D6a's own implementation named).
//
// Design: docs/adr/0102-a-freeze-is-a-scoped-pause-keyed-on-a-label-and-inherited-one-hop.md,
// D6/D6a (scope labels and repo labels on every bead posse files), D6b (the
// verify bead, ranger-base-ela93).
//
// WHAT D6a LEFT OPEN. D6 names the filers by hand — eleven `bd.Create` calls
// in eight files — and ranger-base-1kklf wired ten of them through
// `labelsWith(labelsOf(...), <scope or repo label>)`, ranger-base-ela93 the
// eleventh. Nothing in the compiler, and nothing in any test, held a TWELFTH
// to it. A filer landing next month writes `Labels: labelsOf(MyLabel)` and
// the bead it files is outside every freeze's scope, silently: the label's
// absence reds nothing, `posse freeze` holds a bead carrying the label or
// whose direct `discovered-from` parent does and nothing else (ADR 0102 D3),
// and the bead still routes to its own lane — so a reader sees a working
// filer. That is the shape of the defect D6 was amended for: MEASURED
// 2026-12-26 over the live store, hours after every live bead had been
// labelled by hand, 12 of 30 open beads carried no repo label and 6 of those
// 12 were verify beads, because posse's filers file while nobody is watching.
//
// WHY A PIN AND NOT A TYPE. The honest alternative is to make the field
// unspellable — a `BdNew.Labels` of some `composedLabels` type only
// `labelsWith` can return. It is ADR 0103's own move one field down, and it
// was not taken here: `BdNew` is the harness's wire struct, projected onto a
// bd argv field by field (beads.go, bdline.go), and a named slice type whose
// only constructor is unexported is still assignable from a conversion
// inside the same package, which is where every filer lives. So the type
// would buy a conversion to read in the diff rather than a call, and the pin
// would still be the thing that says no. ADR 0103 D3's own pin says the same
// about `BeadLabels`, in as many words: being a named slice stops nothing
// inside package posse.
//
// ─── what it reads ───────────────────────────────────────────────────────────
//
// Every non-test `.go` file in this module, PARSED and not type-checked, and
// with no build constraint applied at all — `parser.ParseFile` compiles
// nothing, so a filer added to `proctable_darwin.go`, or behind the
// `//go:build !darwin && !linux` line `backupvolume_other.go` carries — an
// arm no box in this shop compiles at all — is read here exactly as one in
// `ciwatch.go` is. That is the one place this pin is deliberately wider than
// labelroute_qa_test.go, which type-checks internal/posse once per GOOS and
// pays 1.2s for it: the rule here is syntactic — a field's value is a call to
// a named function — so nothing is resolved, and the platform-conditional
// half that the tree has twice learned is the half that rots
// (armtags_qa_test.go's arm 8, `make land-check`'s cross-GOOS steps) is read
// by construction rather than by a second pass.
//
// The file set is DISCOVERED (`filepath.WalkDir(".")`, from the repo root
// this package's TestMain installs), which is what puts this pin in
// treewidedoor_qa_test.go's internal/treepins half and therefore inside
// `make treepins-check` — ADR 0098's door, named by what it does NOT run, so
// a pin written here is doored the moment it is written and there is no
// Makefile variable to add it to.
//
// ─── the rule, in six clauses and no exemptions ──────────────────────────────
//
// For every `BdNew` composite literal in a non-test file:
//
//	(1) in a file whose package clause is `posse`, it has a `Labels:` field.
//	    A filer that sets none files a bead outside every freeze AND in no
//	    lane; there has never been one.
//	(2) that field's value is a DIRECT call to `labelsWith`. Not an
//	    identifier, not an `append` over one, not `labelsOf` — the one
//	    filing-side composition (labelroute.go), called where the diff shows
//	    it.
//	(3) the call carries at least one scope argument, i.e. two arguments or
//	    more. `labelsWith(labelsOf(MyLabel))` is `labelsOf` with extra steps
//	    and returns exactly what the defect above returns, so a pin that read
//	    the callee alone would wave the defect through under its own name.
//	(4) in a file whose package clause is NOT `posse`, the literal itself is
//	    the finding. `labelsWith` is unexported, so no spelling out there can
//	    satisfy (2) at all; the fix is to file through package posse rather
//	    than to compose the labels again. MEASURED 2026-12-28: zero such
//	    literals in this module, and the only mentions of `BdNew` outside
//	    internal/posse are in this file.
//
// And over every ASSIGNMENT in a non-test file, whatever its right side:
//
//	(6) its left side does not SELECT a `Labels` field. Clauses 1-4 grade the
//	    literal as WRITTEN, and the type of a composite literal is an allowed
//	    position under clause (5) — correctly, since those clauses grade it —
//	    so a filer that composes the field perfectly in the literal and then
//	    overwrites it undoes the composition without producing any `BdNew`
//	    identifier for clause (5) to see, and is graded by nothing
//	    (ranger-base-9onf2, escaped ranger-base-w1fvh). MEASURED 2026-12-28,
//	    linux/amd64, go1.27.3: a filer appended to `ciwatch.go` reading
//	    `n := BdNew{…Labels: labelsWith(labelsOf(CIRedLabel), scope...)}`
//	    then `n.Labels = labelsOf(CIRedLabel, CIRedLane)` built clean and this
//	    pin read `ok` in 0.266s, filing a bead with no scope and no repo
//	    label. The clause RESOLVES NOTHING: it reads the selector's name and
//	    never what it selects on, which is the same trade clause (2) makes on
//	    the callee and clause (5) on the identifier, and it can only
//	    over-derive in the loud direction. MEASURED 2026-12-28:
//	    `grep -rn '\.Labels *=' --include='*.go' .` over this module's
//	    non-test Go returns ZERO lines, so the clause is derived from today's
//	    tree, vacuous today, and needs no exemption table (ADR 0098 D4). The
//	    fix when it reds is the one every filer already has: compose the
//	    whole value in the literal, conditionally if it must, and assign the
//	    field nowhere.
//	    EVERY SPELLING OF THE WRITE, which for one session it was not
//	    (ranger-base-k2hse, from the ranger-base-s5i53 verify). The clause
//	    asserted `lhs.(*ast.SelectorExpr)` outright, so a write THROUGH the
//	    field was no left side it recognised and an overwrite that is no
//	    assignment at all was no `AssignStmt`: MEASURED 2026-12-29,
//	    linux/amd64, go1.27.3, two more filers appended to `ciwatch.go` over
//	    the same correct literal — `n.Labels[0] = labelsOf(CIRedLane)[0]` and
//	    `copy(n.Labels, labelsOf(CIRedLane))` — `go build ./...` and `go vet
//	    ./internal/posse` clean for both and this pin reading `ok` for both,
//	    each reaching `Bd.Create` with a Labels value clauses 1-4 never saw,
//	    where the plain field assignment above and a re-slice of it both red.
//	    `bnlFieldSel` peels an index, a slice, a pointer dereference and a
//	    paren before the selector, and a `copy` whose destination is the
//	    field is the same finding. Vacuity re-derived the same way, MEASURED
//	    2026-12-29 over this module's non-test Go under cmd and internal:
//	    `copy(.*\.Labels` returns ZERO lines and `\.Labels\[` returns exactly
//	    ONE, `dispatch.go:1936`'s `primary := ag.Labels[0]`, which is a READ
//	    on the right side and so is no subject of a left-side-only clause
//	    either way. Derived from today's tree, vacuous today, no exemption
//	    table.
//
// And over every `BdNew` IDENTIFIER in a non-test file, whatever it is part of:
//
//	(5) it is the type's own declaration, a signature (parameter, result or
//	    receiver), or the type of a composite literal — the three positions
//	    today's tree has for the name. Anything else is a `BdNew` value the
//	    four clauses above cannot reach, because every one of them grades a
//	    literal: `var n BdNew` followed by `n.Labels = labelsOf(MyLabel)`
//	    type-checks, compiles, calls `Bd.Create` exactly as all eleven live
//	    filers do, and files a bead with no scope or repo label — which is the
//	    whole of what this pin exists to stop (ranger-base-w1fvh, escaped
//	    ranger-base-d86f7). `new(BdNew)` and the `[]BdNew` of a slice whose
//	    elements elide their type (`[]BdNew{{Labels: ...}}`, which reaches
//	    `bnlIsBdNew` as a literal with a nil type and is graded by nothing)
//	    are the same hole in two more spellings. MEASURED 2026-12-28: this
//	    module's non-test Go holds five mentions of `BdNew` that are not
//	    literals — the declaration (beads.go:1594), two signatures
//	    (beads.go:1618, wallwatch.go:383) and two comments, which are not
//	    identifiers — so the clause is derived from today's tree, vacuous
//	    today, and needs no exemption table (ADR 0098 D4). It stays syntactic:
//	    it reads a declaration's position, never a dataflow.
//
// WHY A DIRECT CALL, when D6b's site did not have one. `fileVerifyBead`
// composed into a local — `labels = labelsWith(labels, carry...)` three lines
// above `Labels: labels` — which is the same composition and reads fine. The
// census that accepts it is not: it has to find the last assignment to that
// identifier before the literal, in the enclosing function, and then say what
// it means when the assignment is inside an `if` and the literal is after it.
// That is a dataflow walk with a residual, written to admit ONE site. So this
// bead moved the call into the literal instead (one line in verifyafter.go,
// its explanatory comment with it), and the rule costs a reader nothing: a
// filer that must build its base conditionally still builds it, and still
// calls `labelsWith` in the literal over whatever it built. The alternative
// to both — an exemption naming `fileVerifyBead` — moves the drift instead of
// removing it (ADR 0098 D4), which is the whole reason this pin is derived.
//
// NOT a census of WHICH scope labels. Clause (3) holds the shape, never the
// argument: a filer handing `labelsWith` a label that is wrong for its bead
// passes here, and must. What a filer may copy is `BeadLabels.Scope`'s answer
// and nothing else, which is ADR 0103 D3's pin's subject one file over
// (labelroute_qa_test.go, arm (a)) and not this one's.
//
// ─── MUTATION-CHECKED ────────────────────────────────────────────────────────
//
// Ten mutations, each planted in a TRACKED file, run, and the file restored
// from a byte-for-byte backup verified by SHA-256; plus the twenty-seven-case
// self-test below, which drives the same per-file scan over source it writes
// itself. One per clause reddening its own clause and no other; the
// `append`-over-`labelsWith`, bare-`labelsOf`, composed-local and `nil`
// spellings of clause (2), the composed local being how `fileVerifyBead`
// really read before this bead; a positional literal; a plant in
// `loadavg_darwin.go` and one behind `//go:build !darwin && !linux`, both red
// on this linux box, which compiles neither — the constraint-blind claim above
// made concrete; and one negative that must red nothing, a wrong-shaped
// literal in a `_test.go` file. Every plant reported exactly one finding and
// named its own clause. The plants and the readings are in
// docs/notes.d/ranger-base-d86f7.md.
//
// Four more for clause (5), planted and restored the same way
// (ranger-base-w1fvh, docs/notes.d/ranger-base-w1fvh.md): the
// declare-then-assign filer that escaped the four clauses, verbatim from the
// finding; `new(BdNew)`; a `[]BdNew` whose elements elide their type; and a
// bare `[]BdNew` in `loadavg_darwin.go`, red on this linux box, which
// re-measures the constraint-blind claim for this clause too. Each reported
// exactly one finding at its own line, and the eleven live literals went on
// being graded through all four.
//
// One more for clause (6), planted and restored the same way
// (ranger-base-9onf2, docs/notes.d/ranger-base-9onf2.md): the filer that
// composes its labels correctly in the literal and then assigns the field
// afterwards, verbatim from the finding. MEASURED 2026-12-28: green before
// the clause (`ok`, 0.266s) and after it RED at ciwatch.go:1771, one finding,
// naming the assignment — with the eleven live literals still graded (twelve
// with the plant's, which the clause leaves clean, because what is wrong with
// that filer is the line after it). Its control is the self-test's "clause 6's
// control": the same literal with nothing assigned after it, clean.
//
// One caveat for the next person to plant one: internal/treepins IMPORTS
// internal/posse, so a plant in a file this box compiles must also
// type-check. A plant that breaks the build does not red the pin, it stops
// the pin running, which grades nothing.
//
// ─── what it costs ───────────────────────────────────────────────────────────
//
// 0.098-0.102s warm over three runs with clause (6) and its six self-test
// cases on the line (MEASURED 2026-12-28, ranger-base-9onf2, at a one-minute
// load average of 7.67 with one suite slot held by a sibling seat). Clause (6)
// adds no pass: it is a case in the same `ast.Inspect` switch clause (5)
// already walks, so it costs a type switch arm per assignment statement and
// the reading came back BELOW the one below it, which is what a cost under
// this command's run-to-run spread looks like and not a speed-up.
// 0.112-0.145s warm over three runs with clause (5) and its eight self-test
// cases on the line (MEASURED 2026-12-28, ranger-base-w1fvh, at a one-minute
// load average of 5.90 with both suite slots free), against 0.086-0.090s for
// the four clauses alone (MEASURED 2026-12-28, ranger-base-d86f7; the box, the
// load and the file counts are at the foot of
// docs/notes.d/ranger-base-d86f7.md). Clause (5) adds one identifier pass per
// file over the parse both halves already pay. A parse of this module's
// non-test Go, no type checking and no subprocess. Inside
// `make treepins-check`, which takes no suite slot.
//
// ─── residuals, accepted and said out loud ───────────────────────────────────
//
//   - A filer handed a `BdNew` it did not construct — a parameter, a result,
//     a field read off another struct — or one that reaches bd by argv, is
//     not read here. Clause (5) allows a signature on purpose: a function
//     taking a `BdNew` is not the thing that chose its labels, and the
//     literal that was handed to it is graded wherever it was written.
//     `BdNew` is the only bead-filing struct in this tree and
//     `bdwritesources_qa_test.go` is the pin on bd's write path; a filer that
//     bypassed both would be a bigger finding than a missing label. This
//     residual used to be read as covering the declare-then-assign spelling
//     as well; it never did — that filer constructs its own `BdNew` and calls
//     `Bd.Create` like every other, so it is past neither spelling named
//     here, and it is clause (5)'s now (ranger-base-w1fvh).
//   - Clause (3) counts arguments, so `labelsWith(base, "")` passes. It is
//     also harmless: `labelsWith` drops empty strings, which is `RepoLabel`'s
//     own answer when it has no label it can stand behind (labelroute.go), so
//     the shape a filer uses to abstain and the shape it uses to stamp are
//     one call either way.
//   - The callee is matched by NAME and not by type, the trade
//     bdwritesources_qa_test.go's third clause names: a local named
//     `labelsWith` shadowing the function would pass. It can only
//     over-derive in the other direction, and inside one package it is the
//     same identifier every reader resolves.
//   - Clause (6) reads a selector's NAME and resolves nothing, so an
//     assignment to SOME OTHER struct's `Labels` field reds here too. That is
//     over-derivation in the loud direction and it is the trade on purpose:
//     the alternative is to resolve what the selector selects on, which is
//     the dataflow walk the head comment declines above, and the clause is
//     vacuous over today's tree either way. A filer whose own `Labels` field
//     really must be assigned says so in a bead, not in an exemption table
//     (ADR 0098 D4). It reads only the LEFT side: `x = n.Labels` is a read,
//     not a composition, and passes.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

// bnlStruct is the one bead-filing struct in this tree (beads.go), and
// bnlComposition is the one filing-side composition of a class label with
// the scope or repo label that goes beside it (labelroute.go, ADR 0102 D6a).
const (
	bnlStruct      = "BdNew"
	bnlLabelsField = "Labels"
	bnlComposition = "labelsWith"
	bnlPackage     = "posse"
)

// bnlFiling is one `BdNew` composite literal, and the verdict on it, or (when
// `ref`) one `BdNew` identifier that is no literal at all — clause (5) — or
// an assignment to a `Labels` field — clause (6).
// `fault` is "" when the literal satisfies every clause; `spelling` is what
// the `Labels:` value reads as, for the fatal.
type bnlFiling struct {
	file     string
	line     int
	pkg      string
	fault    string
	spelling string
	ref      bool
}

// bnlFilingsIn is the per-file scan, split out so the self-test below can run
// the clauses over source it writes itself rather than over the tree. A
// census whose predicates are only ever fed a green tree is a census nobody
// has seen say no (environread_qa_test.go's reason, verbatim).
func bnlFilingsIn(name string, fset *token.FileSet, f *ast.File) []bnlFiling {
	pkg := f.Name.Name
	allowed := bnlAllowedRefs(f)
	var out []bnlFiling
	ast.Inspect(f, func(n ast.Node) bool {
		switch t := n.(type) {
		case *ast.CompositeLit:
			if !bnlIsBdNew(t.Type) {
				return true
			}
			g := bnlGrade(name, pkg, t)
			g.line = fset.Position(t.Pos()).Line
			out = append(out, g)
		case *ast.AssignStmt:
			// Clause (6). The left side is read by NAME and resolved no
			// further: a selector of this field is the finding whatever it
			// selects on, which is the same trade clause (2) makes on the
			// callee. Every spelling of assignment counts — `=`, `+=`, an
			// `append` over the field's own value, and a write THROUGH the
			// field (`n.Labels[0] = x`, `n.Labels[:1] = ...`, `(*p).Labels
			// = ...`) — because each of them reaches `Bd.Create` with a
			// value clauses 1-4 never saw.
			for _, lhs := range t.Lhs {
				if bnlFieldSel(lhs) == nil {
					continue
				}
				out = append(out, bnlAssignFault(name, pkg, fset.Position(lhs.Pos()).Line,
					types.ExprString(lhs)+" "+t.Tok.String()+" ..."))
			}
		case *ast.CallExpr:
			// Clause (6)'s other half: a mutation that is no assignment at
			// all. `copy` writes through the field without ever putting it
			// on a left side, so the arm above cannot see it, and the value
			// that reaches `Bd.Create` is again one clauses 1-4 never saw
			// (ranger-base-k2hse, from the ranger-base-s5i53 verify).
			if id, is := t.Fun.(*ast.Ident); !is || id.Name != "copy" || len(t.Args) == 0 {
				return true
			}
			if bnlFieldSel(t.Args[0]) == nil {
				return true
			}
			out = append(out, bnlAssignFault(name, pkg, fset.Position(t.Pos()).Line,
				"copy("+types.ExprString(t.Args[0])+", ...)"))
		case *ast.Ident:
			// Clause (5).
			if t.Name != bnlStruct || allowed[t.Pos()] {
				return true
			}
			fault := "a " + bnlStruct + " value that is no composite literal (`var n " + bnlStruct +
				"`, `new(" + bnlStruct + ")`, `[]" + bnlStruct + "{...}`): every clause above grades a" +
				" literal, so a filer that declares one and then assigns its fields is graded by nothing — "
			if pkg == bnlPackage {
				fault += "compose the whole literal where the diff shows it (ADR 0102 D6a)"
			} else {
				fault += "file through package " + bnlPackage + ", where the one composition is (clause 4)"
			}
			out = append(out, bnlFiling{
				file: name, line: fset.Position(t.Pos()).Line, pkg: pkg, ref: true, fault: fault,
			})
		}
		return true
	})
	return out
}

// bnlFieldSel is the selector of the graded field under whatever wrapping a
// write target carries, or nil. An index, a slice, a pointer dereference and
// a paren all leave the SAME value mutated, so each of them is a spelling of
// clause (6) and not a case the clause is silent about (ranger-base-k2hse).
// Before this peel the clause asserted `lhs.(*ast.SelectorExpr)` outright,
// and a filer that composed its labels correctly and then overwrote them
// through the field was graded by nothing: MEASURED 2026-12-29, two filers
// appended to a live non-test file — `n.Labels[0] = ...` and `copy(n.Labels,
// ...)` — `go build ./...` and `go vet` clean and the census reading `ok`
// for both, where the plain field assignment and a re-slice of it both red.
// Still resolved no further than the name, exactly as the clause says: a
// selector of this field is the finding whatever it selects on.
func bnlFieldSel(e ast.Expr) *ast.SelectorExpr {
	for {
		switch x := e.(type) {
		case *ast.ParenExpr:
			e = x.X
		case *ast.IndexExpr:
			e = x.X
		case *ast.SliceExpr:
			e = x.X
		case *ast.StarExpr:
			e = x.X
		case *ast.SelectorExpr:
			if x.Sel != nil && x.Sel.Name == bnlLabelsField {
				return x
			}
			return nil
		default:
			return nil
		}
	}
}

// bnlAssignFault is clause (6)'s finding, with `spelling` the write as it was
// written — shared by the assignment arm and the `copy` arm so one wording
// covers every spelling of the same mutation.
func bnlAssignFault(file, pkg string, line int, spelling string) bnlFiling {
	fault := "an assignment to a " + bnlLabelsField + " field (" + spelling +
		"): clauses 1-4 grade the literal as WRITTEN, so a" +
		" filer that composes the field and then overwrites it undoes the composition and is graded by" +
		" nothing — "
	if pkg == bnlPackage {
		fault += "compose the whole value in the literal, conditionally if it must, and assign the field nowhere (ADR 0102 D6a)"
	} else {
		fault += "file through package " + bnlPackage + ", where the one composition is (clause 4)"
	}
	return bnlFiling{file: file, line: line, pkg: pkg, ref: true, fault: fault, spelling: spelling}
}

// bnlAllowedRefs marks every `BdNew` identifier in a file that sits in one of
// the three positions today's tree has for the name: the type's own
// declaration, a signature (a parameter, a result or a receiver — being
// HANDED one is residual 1 and not a filer), and the type of a composite
// literal, which the clauses above grade. Every other identifier of that name
// is clause (5)'s finding — including the `[]BdNew` of a slice whose elements
// elide their type, which `bnlIsBdNew` cannot see and no clause above reads.
func bnlAllowedRefs(f *ast.File) map[token.Pos]bool {
	ok := map[token.Pos]bool{}
	mark := func(e ast.Expr) {
		if e == nil {
			return
		}
		ast.Inspect(e, func(n ast.Node) bool {
			if id, is := n.(*ast.Ident); is && id.Name == bnlStruct {
				ok[id.Pos()] = true
			}
			return true
		})
	}
	markFields := func(fl *ast.FieldList) {
		if fl == nil {
			return
		}
		for _, fd := range fl.List {
			mark(fd.Type)
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch t := n.(type) {
		case *ast.TypeSpec:
			if t.Name != nil && t.Name.Name == bnlStruct {
				ok[t.Name.Pos()] = true
			}
		case *ast.FuncDecl:
			markFields(t.Recv)
		case *ast.FuncType:
			markFields(t.Params)
			markFields(t.Results)
		case *ast.CompositeLit:
			if bnlIsBdNew(t.Type) {
				mark(t.Type)
			}
		}
		return true
	})
	return ok
}

// bnlIsBdNew answers whether a composite literal's type is the filing struct,
// in either spelling: the bare identifier package posse writes, and the
// qualified `posse.BdNew` any other package would have to write. A pointer
// literal (`&BdNew{...}`) reaches here as the same CompositeLit, so the `&`
// needs no clause of its own.
func bnlIsBdNew(e ast.Expr) bool {
	switch t := e.(type) {
	case *ast.Ident:
		return t.Name == bnlStruct
	case *ast.SelectorExpr:
		return t.Sel != nil && t.Sel.Name == bnlStruct
	}
	return false
}

// bnlGrade applies clauses 1-4 to one literal. The line is its caller's
// to fill, from the fileset the file was parsed with.
func bnlGrade(file, pkg string, lit *ast.CompositeLit) bnlFiling {
	g := bnlFiling{file: file, pkg: pkg}
	// Clause (4). Outside package posse the one composition is unreachable —
	// `labelsWith` is unexported — so there is no spelling to grade and the
	// literal is the finding.
	if pkg != bnlPackage {
		g.fault = "a " + bnlStruct + " literal outside package " + bnlPackage + ": " + bnlComposition +
			" is unexported, so no spelling here can carry the bead's scope or repo label (ADR 0102 D6a)"
		return g
	}
	var value ast.Expr
	for _, el := range lit.Elts {
		kv, ok := el.(*ast.KeyValueExpr)
		if !ok {
			// A positional literal. The field cannot be read by name at
			// all, and `go vet`'s `composites` check only flags an unkeyed
			// literal of a type imported from ANOTHER package — which is
			// never a filer, every one of them being in package posse — so
			// say so here rather than reporting a missing field.
			g.fault = "a positional " + bnlStruct + " literal: the " + bnlLabelsField +
				": field cannot be read by name — key the fields"
			return g
		}
		if id, ok := kv.Key.(*ast.Ident); ok && id.Name == bnlLabelsField {
			value = kv.Value
		}
	}
	// Clause (1).
	if value == nil {
		g.fault = "no " + bnlLabelsField + ": field: a bead filed with no labels is in no lane and outside" +
			" every freeze's scope (ADR 0102 D6a)"
		return g
	}
	g.spelling = types.ExprString(value)
	// Clause (2).
	call, ok := value.(*ast.CallExpr)
	if !ok {
		g.fault = bnlLabelsField + ": is " + g.spelling + ", not a " + bnlComposition + "(...) call"
		return g
	}
	id, ok := call.Fun.(*ast.Ident)
	if !ok || id.Name != bnlComposition {
		g.fault = bnlLabelsField + ": is built by " + types.ExprString(call.Fun) + ", not by " + bnlComposition
		return g
	}
	// Clause (3).
	if len(call.Args) < 2 {
		g.fault = bnlLabelsField + ": calls " + bnlComposition + " with no scope argument (" + g.spelling +
			"), which returns what the class labels alone return"
		return g
	}
	return g
}

// bnlFilings walks this module's non-test Go from the repo root and grades
// every literal it finds. Parse-only and constraint-blind on purpose: see
// the head comment, "what it reads".
func bnlFilings(t *testing.T) []bnlFiling {
	t.Helper()
	var out []bnlFiling
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, path, nil, 0)
		if perr != nil {
			t.Fatalf("parse %s: %v", path, perr)
		}
		out = append(out, bnlFilingsIn(filepath.ToSlash(path), fset, f)...)
		return nil
	})
	if err != nil {
		t.Fatalf("walk: %v", err)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].file != out[j].file {
			return out[i].file < out[j].file
		}
		return out[i].line < out[j].line
	})
	return out
}

// TestQAEveryBdNewLabelsFieldIsBuiltByTheOneComposition is the pin.
func TestQAEveryBdNewLabelsFieldIsBuiltByTheOneComposition(t *testing.T) {
	t.Parallel()
	filings := bnlFilings(t)
	lits := 0
	for _, g := range filings {
		if !g.ref {
			lits++
		}
	}
	if lits == 0 {
		t.Fatalf("no %s literal found in this module's non-test Go: the census has stopped reading the filers it exists for", bnlStruct)
	}
	// What it read, so a `-v` run says so rather than leaving the reader to
	// grep for the same literals by hand. No count is asserted: the number of
	// filers is a thing beads change, and a pin that holds it would red for
	// every honest one.
	t.Logf("graded %d %s literals in this module's non-test Go", lits, bnlStruct)
	for _, g := range filings {
		if g.fault == "" {
			continue
		}
		t.Errorf("%s:%d: %s\n\tEvery bead posse files carries the scope labels of the bead it was filed from, or the repo label of the directory it reports on (ADR 0102 D6a/D6b).\n\tThe one filing-side composition is %s(labelsOf(<class labels>), <scope or repo label>...) — internal/posse/labelroute.go.",
			g.file, g.line, g.fault, bnlComposition)
	}
}

// TestQATheBdNewLabelsCensusCanStillSayNo drives every clause over source
// this test writes, because the tree is green by construction and a clause
// that silently stopped matching would look exactly the same. The tree
// mutations are in docs/notes.d/ranger-base-d86f7.md; this is the half that
// runs on every pass.
func TestQATheBdNewLabelsCensusCanStillSayNo(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		src  string
		want string // a substring of the first finding's fault, or "" for "must grade clean"
		// wantAlso is a substring of a SECOND finding's fault, for the
		// spellings two clauses both reach — a declared-then-assigned filer
		// is clause (5)'s value and clause (6)'s assignment, and a composed
		// literal overwritten afterwards is a clean literal and clause (6).
		// Empty means exactly one finding.
		wantAlso string
		wantNone bool // no literal of this struct at all
	}{{
		name: "the shape every filer has today",
		src:  "package posse\nfunc f() { _ = BdNew{Title: \"t\", Labels: labelsWith(labelsOf(X), RepoLabel(a, dir))} }\n",
	}, {
		name: "the scope spread, which is the other half of today's tree",
		src:  "package posse\nfunc f() { _ = BdNew{Labels: labelsWith(labelsOf(X), scope...)} }\n",
	}, {
		name: "clause 2: labelsOf alone, which is the defect",
		src:  "package posse\nfunc f() { _ = BdNew{Labels: labelsOf(MyLabel)} }\n",
		want: "not by " + bnlComposition,
	}, {
		name: "clause 2: a composed local, which is what D6b's site had",
		src:  "package posse\nfunc f() { labels := labelsWith(labelsOf(X), scope...); _ = BdNew{Labels: labels} }\n",
		want: "not a " + bnlComposition + "(...) call",
	}, {
		name: "clause 2: appended past the composition",
		src:  "package posse\nfunc f() { _ = BdNew{Labels: append(labelsWith(labelsOf(X), scope...), extra)} }\n",
		want: "not by " + bnlComposition,
	}, {
		name: "clause 2: a nil literal",
		src:  "package posse\nfunc f() { _ = BdNew{Labels: nil} }\n",
		want: "not a " + bnlComposition + "(...) call",
	}, {
		name: "clause 3: the composition with nothing to compose",
		src:  "package posse\nfunc f() { _ = BdNew{Labels: labelsWith(labelsOf(MyLabel))} }\n",
		want: "no scope argument",
	}, {
		name: "clause 1: no Labels field at all",
		src:  "package posse\nfunc f() { _ = BdNew{Title: \"t\", Actor: \"a\"} }\n",
		want: "no " + bnlLabelsField + ": field",
	}, {
		name: "a positional literal, whose field cannot be read by name",
		src:  "package posse\nfunc f() { _ = BdNew{\"t\", \"d\"} }\n",
		want: "positional",
	}, {
		name: "clause 4: a qualified literal in another package",
		src:  "package main\nfunc f() { _ = posse.BdNew{Labels: posse.LabelsOf(X)} }\n",
		want: "outside package " + bnlPackage,
	}, {
		name: "clause 4 reaches a bare spelling too, since the pin resolves nothing",
		src:  "package other\nfunc f() { _ = BdNew{Labels: labelsWith(labelsOf(X), scope...)} }\n",
		want: "outside package " + bnlPackage,
	}, {
		name: "a pointer literal is the same literal",
		src:  "package posse\nfunc f() { _ = &BdNew{Labels: labelsOf(X)} }\n",
		want: "not by " + bnlComposition,
	}, {
		name:     "another struct's Labels field is not this pin's subject",
		src:      "package posse\nfunc f() { _ = BdIssue{Labels: labelsOf(X)} }\n",
		wantNone: true,
	}, {
		name:     "clause 5: declared and then assigned field by field, which is the escape",
		src:      "package posse\nfunc f(bd Bd, dir string) (string, error) { var n BdNew; n.Labels = labelsOf(X); return bd.Create(dir, n) }\n",
		want:     "no composite literal",
		wantAlso: "an assignment to a " + bnlLabelsField + " field",
	}, {
		name:     "clause 5: new(BdNew)",
		src:      "package posse\nfunc f() { n := new(BdNew); n.Labels = labelsOf(X) }\n",
		want:     "no composite literal",
		wantAlso: "an assignment to a " + bnlLabelsField + " field",
	}, {
		name: "clause 5: a slice whose elements elide their type, which bnlIsBdNew cannot see",
		src:  "package posse\nvar bs = []BdNew{{Labels: labelsOf(X)}}\n",
		want: "no composite literal",
	}, {
		name:     "clause 5: a var declaration outside package posse too",
		src:      "package main\nfunc f() { var n posse.BdNew; n.Labels = nil; _ = n }\n",
		want:     "no composite literal",
		wantAlso: "file through package " + bnlPackage,
	}, {
		name:     "the type's own declaration is not a filer",
		src:      "package posse\ntype BdNew struct{ Labels []string }\n",
		wantNone: true,
	}, {
		name:     "a signature is not a construction (residual 1)",
		src:      "package posse\nfunc f(n BdNew) BdNew { return n }\ntype i interface{ Create(dir string, n BdNew) (string, error) }\n",
		wantNone: true,
	}, {
		name: "a factory's signature is allowed and its literal is still graded",
		src:  "package posse\nfunc f() BdNew { return BdNew{Labels: labelsWith(labelsOf(X), scope...)} }\n",
	}, {
		name:     "a method on it is a signature too",
		src:      "package posse\nfunc (n BdNew) pretty() string { return n.Title }\n",
		wantNone: true,
	}, {
		name:     "clause 6: composed in the literal and then overwritten, which is the escape",
		src:      "package posse\nfunc f(bd Bd, dir string, scope []string) (string, error) { n := BdNew{Title: \"t\", Labels: labelsWith(labelsOf(X), scope...)}; n.Labels = labelsOf(X, Y); return bd.Create(dir, n) }\n",
		wantAlso: "an assignment to a " + bnlLabelsField + " field",
	}, {
		// Clause (6)'s false-positive control: the same literal with nothing
		// assigned after it. A clause that reds correct code is one the next
		// reader deletes.
		name: "clause 6's control: the same literal and no assignment after it",
		src:  "package posse\nfunc f(bd Bd, dir string, scope []string) (string, error) { n := BdNew{Title: \"t\", Labels: labelsWith(labelsOf(X), scope...)}; return bd.Create(dir, n) }\n",
	}, {
		name:     "clause 6: appended to past the composition",
		src:      "package posse\nfunc f(scope []string) { n := BdNew{Labels: labelsWith(labelsOf(X), scope...)}; n.Labels = append(n.Labels, extra) }\n",
		wantAlso: "an assignment to a " + bnlLabelsField + " field",
	}, {
		// ranger-base-k2hse. Each of the next four composes the field
		// correctly and then overwrites it THROUGH the field, which is the
		// same value reaching Bd.Create; the first two were MEASURED green
		// as live filers appended to a non-test file, with vet and build
		// clean.
		name:     "clause 6: written through an index",
		src:      "package posse\nfunc f(scope []string) { n := BdNew{Labels: labelsWith(labelsOf(X), scope...)}; n.Labels[0] = other }\n",
		wantAlso: "an assignment to a " + bnlLabelsField + " field",
	}, {
		name:     "clause 6: copied over, which is no assignment at all",
		src:      "package posse\nfunc f(scope []string) { n := BdNew{Labels: labelsWith(labelsOf(X), scope...)}; copy(n.Labels, labelsOf(Y)) }\n",
		wantAlso: "an assignment to a " + bnlLabelsField + " field",
	}, {
		name:     "clause 6: a slice of the field as the target",
		src:      "package posse\nfunc f(scope []string) { n := BdNew{Labels: labelsWith(labelsOf(X), scope...)}; n.Labels[:1][0] = other }\n",
		wantAlso: "an assignment to a " + bnlLabelsField + " field",
	}, {
		// The receiver is a signature, so clause 5 is quiet here and clause
		// 6 is the only finding.
		name: "clause 6: through a pointer dereference",
		src:  "package posse\nfunc f(n *BdNew) { (*n).Labels[0] = other }\n",
		want: "an assignment to a " + bnlLabelsField + " field",
	}, {
		// The peel's own false-positive controls: a write through an index
		// of something that is not this field, and a READ of the field
		// through an index, which is the one live occurrence in the tree
		// (dispatch.go, `primary := ag.Labels[0]`).
		name: "clause 6's control: an index write to another field is not this one",
		src:  "package posse\nfunc f(scope []string) { n := BdNew{Labels: labelsWith(labelsOf(X), scope...)}; n.Deps[0] = other }\n",
	}, {
		name: "clause 6's control: an index READ of the field is not a write to it",
		src:  "package posse\nfunc f(scope []string) string { n := BdNew{Labels: labelsWith(labelsOf(X), scope...)}; return n.Labels[0] }\n",
	}, {
		name: "clause 6's control: a copy whose destination is not the field",
		src:  "package posse\nfunc f(scope []string, dst []string) { n := BdNew{Labels: labelsWith(labelsOf(X), scope...)}; copy(dst, n.Labels) }\n",
	}, {
		name: "clause 6: a field read off another struct, which resolves to nothing here",
		src:  "package posse\nfunc f(x *thing) { x.n.Labels = labelsOf(X) }\n",
		want: "an assignment to a " + bnlLabelsField + " field",
	}, {
		name: "clause 6 reads the left side only: reading the field is not composing it",
		src:  "package posse\nfunc f(scope []string) []string { n := BdNew{Labels: labelsWith(labelsOf(X), scope...)}; got := n.Labels; return got }\n",
	}, {
		name: "clause 6 does not read a plain identifier: a local named Labels is not a field",
		src:  "package posse\nfunc f(scope []string) { Labels := labelsOf(X); _ = BdNew{Labels: labelsWith(labelsOf(X), scope...)}; _ = Labels }\n",
	}}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, "planted.go", tc.src, 0)
			if err != nil {
				t.Fatalf("parse planted source: %v", err)
			}
			got := bnlFilingsIn("planted.go", fset, f)
			if tc.wantNone {
				if len(got) != 0 {
					t.Fatalf("graded %d literals, want none: %+v", len(got), got)
				}
				return
			}
			exp := 1
			if tc.wantAlso != "" {
				exp = 2
			}
			if len(got) != exp {
				t.Fatalf("graded %d filings, want %d: %+v", len(got), exp, got)
			}
			check := func(i int, want string) {
				switch {
				case want == "" && got[i].fault != "":
					t.Errorf("finding %d graded %q, want clean", i, got[i].fault)
				case want != "" && !strings.Contains(got[i].fault, want):
					t.Errorf("finding %d fault = %q, want it to name %q", i, got[i].fault, want)
				}
			}
			check(0, tc.want)
			if exp == 2 {
				check(1, tc.wantAlso)
			}
		})
	}
}
