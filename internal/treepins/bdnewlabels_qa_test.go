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
// ─── the rule, in five clauses and no exemptions ─────────────────────────────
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
// from a byte-for-byte backup verified by SHA-256; plus the twenty-one-case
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
// One caveat for the next person to plant one: internal/treepins IMPORTS
// internal/posse, so a plant in a file this box compiles must also
// type-check. A plant that breaks the build does not red the pin, it stops
// the pin running, which grades nothing.
//
// ─── what it costs ───────────────────────────────────────────────────────────
//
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
// `ref`) one `BdNew` identifier that is no literal at all — clause (5).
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

// bnlGrade applies the four clauses to one literal. The line is its caller's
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

// TestQATheBdNewLabelsCensusCanStillSayNo drives the four clauses over source
// this test writes, because the tree is green by construction and a clause
// that silently stopped matching would look exactly the same. The tree
// mutations are in docs/notes.d/ranger-base-d86f7.md; this is the half that
// runs on every pass.
func TestQATheBdNewLabelsCensusCanStillSayNo(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name     string
		src      string
		want     string // a substring of the fault, or "" for "must grade clean"
		wantNone bool   // no literal of this struct at all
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
		name: "clause 5: declared and then assigned field by field, which is the escape",
		src:  "package posse\nfunc f(bd Bd, dir string) (string, error) { var n BdNew; n.Labels = labelsOf(X); return bd.Create(dir, n) }\n",
		want: "no composite literal",
	}, {
		name: "clause 5: new(BdNew)",
		src:  "package posse\nfunc f() { n := new(BdNew); n.Labels = labelsOf(X) }\n",
		want: "no composite literal",
	}, {
		name: "clause 5: a slice whose elements elide their type, which bnlIsBdNew cannot see",
		src:  "package posse\nvar bs = []BdNew{{Labels: labelsOf(X)}}\n",
		want: "no composite literal",
	}, {
		name: "clause 5: a var declaration outside package posse too",
		src:  "package main\nfunc f() { var n posse.BdNew; n.Labels = nil; _ = n }\n",
		want: "no composite literal",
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
			if len(got) != 1 {
				t.Fatalf("graded %d literals, want 1: %+v", len(got), got)
			}
			switch {
			case tc.want == "" && got[0].fault != "":
				t.Errorf("graded %q, want clean", got[0].fault)
			case tc.want != "" && !strings.Contains(got[0].fault, tc.want):
				t.Errorf("fault = %q, want it to name %q", got[0].fault, tc.want)
			}
		})
	}
}
