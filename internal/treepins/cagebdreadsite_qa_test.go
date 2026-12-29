package treepins

// QA pins for ranger-base-fntws (the one live finding of the
// ranger-base-g9v77 verify): the CALL SITE that ranger-base-1blsm was filed
// about is held by nothing.
//
// THE DEFECT, as it shipped. `posse cage build` copies the bd it just
// fetched out of a staged GOPATH, and go leaves that binary at
// bin/<name> for a native build and bin/<goos>_<goarch>/<name> for a cross
// one — a property of the PAIR, not of the target. BuildCageImage read
// bin/linux_<arch>/bd unconditionally, so a native-Linux operator could not
// build the image at all. 0271bda2 fixed it two ways at once: goInstallBins
// (internal/posse/cage.go) orders both candidates by comparing the target
// pair to a host pair it takes as a PARAMETER, and the call site reads every
// candidate it returns, first that opens.
//
// WHAT WAS LEFT UNHELD. The fix's own pins
// (internal/posse/cagebdinstallpath_test.go) are good and were graded
// against five mutants — but both arms are stated over goInstallBins, and
// the defect was never in goInstallBins. It was in BuildCageImage, one
// scope out, and three properties of that call site carry the fix:
//
//  1. the host pair argument is the REAL host — runtime.GOOS and
//     runtime.GOARCH. The helper takes it as a parameter so the darwin case
//     is testable from a Linux box, which means this argument is the one
//     place the real host enters, and a hermetic test of the helper cannot
//     see it.
//  2. the read LOOPS over every candidate. Index the slice instead and one
//     wrong-ordered pair is a dead build again.
//  3. and the loop RUNS. Property 2 reads the loop's shape; a range that
//     leaves after the first candidate has that shape exactly and does what
//     the index did, so every exit before exhaustion has to be guarded by
//     the read OPENING (ranger-base-9onf2, escaped ranger-base-fntws).
//
// MEASURED 2026-12-28, this box (linux/amd64, go1.27.3), at HEAD e76c09cc:
// the filed defect planted back verbatim —
//
//	cand := goInstallBins(gopath, "bd", "linux", arch, "darwin", "arm64")
//	b, rerr := os.ReadFile(cand[0])
//
// — was green under `go vet ./internal/posse`, `go build ./...`, both of
// those pins, and `go test -run 'Cage|cage' ./internal/posse`. Each half
// alone is behaviourally harmless, which is the fix's belt working: with the
// loop intact a wrong host pair falls through to the path that holds the
// binary, and with the pair right the first candidate IS the right one. So
// the regression needs both edits — and dropping the loop as redundant is
// the likelier one, leaving the tree correct today and wrong the day anyone
// re-orders the helper.
//
// GRADED AGAINST THE LIVE SOURCE, not against itself — which is the whole of
// why this bead exists. The close's own grading planted `if false &&` on the
// host comparison INSIDE goInstallBins, new code written to be read by the
// new pin, and the bead's defect was never in that function. So every mutant
// below is planted in internal/posse/cage.go, restored after each, md5
// 8488e591178e9dfedb3da2fdb7bcb58d before and after. MEASURED 2026-12-28,
// linux/amd64, go1.27.3, at HEAD e76c09cc
// (scripts are session scratch; the battery is reproducible from this table):
//
//	M0 unmutated                                 vet clean · helper pins GREEN · this pin GREEN
//	M1 the filed defect verbatim, both halves    vet clean · helper pins GREEN · this pin RED (4)
//	M2 host pair hard-coded, loop intact         vet clean · helper pins GREEN · this pin RED (2)
//	M3 loop dropped, host pair right             vet clean · helper pins GREEN · this pin RED (2)
//	M4 signature re-ordered, call not updated    vet clean · helper pins RED   · this pin RED (2)
//	M5 host pair via locals (CORRECT refactor)   vet clean · helper pins GREEN · this pin GREEN
//
// Property 3 was added later, and its own two mutants were MEASURED green
// against this pin as it stood, which is why it exists. Planted in
// internal/posse/cage.go the same way, restored after each, md5 unchanged
// either side; MEASURED 2026-12-28, linux/amd64, go1.27.3, at 4d68a5ec
// (ranger-base-9onf2, from the ranger-base-q33n3 verify):
//
//	M6  the loop kept, break unconditional   vet clean · BEFORE: GREEN · now RED (1)
//	M10 the error sense inverted             vet clean · BEFORE: GREEN · now RED (1)
//	M11 the read on its own line + a success
//	    guard, host pair through locals
//	    (CORRECT refactor)                   vet clean · helper pins GREEN · GREEN
//
// M6 is behaviourally identical to M3 above, which this pin reds with 2 arms,
// and M10 is the plausible one: a one-character edit that keeps the exact
// shape property 2 reads. On a native host cand[0] opens, the loop goes on to
// cand[1] which does not, rerr is set and the build dies at "linux bd not
// where go install left it" — ranger-base-1blsm's symptom restored, on the one
// host class the bead was filed for. M11 is property 3's false-positive
// control on the live file; arm 2 carries six more below.
//
// M1-M3 are the escapes: every other test in the tree was green over them.
// M4 is not an escape — the existing table reds on a re-ordered signature by
// itself — and it is here because it is the one case where a POSITIONAL pin
// would have read the call wrong, so it grades the derivation rather than the
// property. M5 is the false-positive control: a pin that reds on correct code
// is a pin the next reader deletes.
//
// WHY A SOURCE PIN, and what keeps it from being a spelling. The standing
// objection to a source pin is that it holds a spelling and goes quiet the
// moment the spelling changes. This one holds neither argument POSITION nor
// an identifier:
//
//   - the host-pair positions are DERIVED from goInstallBins' own parameter
//     list, by the names hostOS and hostArch. Re-order the signature and the
//     pin reads the new order — which matters, because "someone re-orders
//     the helper" is the exact future the loop is insurance against. A
//     positional pin would have gone green on a re-ordering that silently
//     swapped target for host.
//   - the loop half asks that the returned slice be the subject of a range
//     whose value is passed to something, and that it never be indexed. It
//     names no function: `os.ReadFile` could become anything and the
//     property is unchanged.
//   - the control-flow half (property 3) names no function either. What a
//     success test may be stated over is DERIVED: the names bound from a call
//     that was handed the candidate, whatever that call is. The one thing it
//     spells is `== nil`, which is not a style choice — it is how Go says a
//     read opened — and it accepts the three spellings of the same guard
//     (`if …; err == nil { break }`, the read on its own line then the
//     guard, and `if err != nil { continue }` with the exit after it), each
//     with its own control below.
//
// A one-hop resolution is allowed on the host pair, so
// `host := runtime.GOOS; goInstallBins(…, host, hostArch)` passes — a
// correct refactor that a literal match would have reddened, and a pin that
// reds on correct code is a pin that gets deleted.
//
// WHY NOT A BEHAVIOUR PIN. Reaching that read needs a container engine on
// PATH and a ~13s `go install` of bd, which is why the close wrote none and
// why `posse cage build` is unreachable on this instance today (ADR 0074,
// "Live exposure today: none"). Lifting the read into a `firstThatExists`
// helper with a table row was the other shape offered: it would hold
// property 2 hermetically and property 1 not at all, so the source pin would
// still have to exist — and it would churn a function nothing here can run.
// Recorded as considered and declined on ranger-base-fntws.
//
// WHERE IT LIVES. internal/treepins, like every source pin whose subject is
// internal/posse: that package is ~950s and a pin nobody's `-run` filter
// names is unreachable exactly when it matters (ranger-base-rulbl's class).
// It reads ONE NAMED FILE and enumerates nothing, which is the enumeration
// rule's own stated negative case, so no Makefile door variable derives it
// and `make treepins-check` runs it as the complement either way
// (ADR 0098 D4).
//
// NOT CLAIMED: that this is dataflow. The one-hop resolution accepts any
// assignment of the right selector to the name anywhere in the body, so a
// name assigned runtime.GOOS and then overwritten reads as clean. Holding
// that would need a real analysis, and the shape it would catch is one
// nobody writes; the properties above are the three the defect was made of.
//
// Property 3's own limits, said out loud (ranger-base-9onf2):
//
//   - It is STRICTER than "every candidate is tried". An exit on any
//     condition other than the read opening reds, a hard-error abort
//     (`if !os.IsNotExist(rerr) { return rerr }`) included. That is the
//     clause working: abandoning the remaining candidates on a condition that
//     is not "this one opened" is the whole of what broke, whatever the
//     condition is. A loop that must do it changes this pin on a bead, and
//     the control case below says which one.
//   - A success test is read over the read's result names and not over its
//     TYPES, because this pin type-checks nothing. `if b == nil { break }`
//     passes, b being bound from the same call. Holding the error position
//     would need the type information the head of this file explains the
//     absence of.
//   - A `goto` is not read: it reds, saying so. A goto can leave the range or
//     stay inside it and nothing here can tell which, and silence over a
//     shape the rule cannot read is the failure this whole file exists to
//     stop (the same answer cbrCheck gives when its subject is gone).
//   - A TERMINATING CALL on an ungated path reds the same way, and for one
//     session it did not (ranger-base-k2hse, from the ranger-base-s5i53
//     verify). `scan` read `return` and `break` and nothing else, so
//     `os.Exit(1)` — a statement, not a branch — left the range from an
//     ungated path in silence: MEASURED 2026-12-29, planted at the live
//     call site in two spellings (`os.Exit(1)` and `panic(rerr)` after the
//     success break), both `go vet` clean, `go build ./...` clean and this
//     pin GREEN, each abandoning cand[1..] exactly as the dropped loop did
//     and restoring ranger-base-1blsm's symptom on the host it was filed
//     for. 43 `os.Exit(` call sites and 2 `panic(` in this module's
//     non-test Go under cmd and internal, so it is a house idiom and not a
//     hypothetical. The callee is matched by NAME (cbrTerminators), which
//     is why the red says the rule cannot tell rather than that the loop
//     exits: a recovered panic returns, and a `Fatal`-named method need not
//     end anything. On the read's SUCCESS path it is not read at all,
//     because an exit gated by the read opening is the property and not a
//     breach of it — which is also the one difference from the `goto`
//     above, whose target a gate says nothing about.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// cbrSource is the file both arms are stated over: the helper's declaration
// and its one call site live in it, so one parse derives the rule and applies
// it.
var cbrSource = filepath.Join("internal", "posse", "cage.go")

const (
	cbrHelper = "goInstallBins"
	cbrCaller = "BuildCageImage"
	// cbrHostOS and cbrHostArch name the helper's host-pair parameters, by
	// the names the declaration gives them, and are the ONLY spellings this
	// pin holds of the call. Everything positional is derived from them.
	cbrHostOS   = "hostOS"
	cbrHostArch = "hostArch"
)

// cbrWant pairs a host-pair parameter with the package selector that is the
// real host it must be given.
var cbrWant = map[string]string{cbrHostOS: "runtime.GOOS", cbrHostArch: "runtime.GOARCH"}

// cbrHostNames is cbrWant's keys in a fixed order, so a red reads the same
// way twice and the control arm's counts do not depend on map order.
var cbrHostNames = []string{cbrHostOS, cbrHostArch}

// cbrCheck is the rule. It returns one line per unheld property, and an
// error when the file does not contain the two declarations the rule is
// stated over — which is a different answer from "green", because a rule
// that cannot find its subject reports absence exactly as a clean tree does.
func cbrCheck(fset *token.FileSet, file *ast.File) ([]string, error) {
	// Which argument positions are the host pair, asked of the declaration.
	pos := map[string]int{}
	var params int
	var decl *ast.FuncDecl
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Name.Name != cbrHelper {
			continue
		}
		decl = fn
	}
	if decl == nil {
		return nil, fmt.Errorf("%s is not declared here — the rule derives its argument positions from that declaration and has nothing to read", cbrHelper)
	}
	for _, f := range decl.Type.Params.List {
		names := f.Names
		if len(names) == 0 {
			names = []*ast.Ident{{Name: "_"}} // an unnamed parameter still occupies a position
		}
		for _, n := range names {
			if _, ok := cbrWant[n.Name]; ok {
				pos[n.Name] = params
			}
			params++
		}
	}
	for _, name := range cbrHostNames {
		if _, ok := pos[name]; !ok {
			return nil, fmt.Errorf("%s's parameter list names no %q — this pin derives the host-pair argument positions from those names, so a rename retires it and the property goes unheld (ranger-base-fntws)", cbrHelper, name)
		}
	}

	var caller *ast.FuncDecl
	for _, d := range file.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Name.Name != cbrCaller {
			continue
		}
		caller = fn
	}
	if caller == nil || caller.Body == nil {
		return nil, fmt.Errorf("%s is not declared here — the call site this rule is about is gone or has moved out of %s", cbrCaller, cbrSource)
	}

	// Every expression assigned to a name anywhere in the caller's body, for
	// the one-hop resolution.
	assigned := map[string][]ast.Expr{}
	ast.Inspect(caller.Body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for i, lhs := range as.Lhs {
			id, ok := lhs.(*ast.Ident)
			if !ok || i >= len(as.Rhs) {
				continue
			}
			assigned[id.Name] = append(assigned[id.Name], as.Rhs[i])
		}
		return true
	})

	var bad []string
	calls := 0
	// The names the helper's result is bound to, so the loop half knows what
	// to look for.
	results := map[string]string{}
	ast.Inspect(caller.Body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for i, rhs := range as.Rhs {
			call, ok := rhs.(*ast.CallExpr)
			if !ok || !cbrIsIdent(call.Fun, cbrHelper) || i >= len(as.Lhs) {
				continue
			}
			if id, ok := as.Lhs[i].(*ast.Ident); ok && id.Name != "_" {
				results[id.Name] = cbrAt(fset, call.Pos())
			}
		}
		return true
	})
	// Property 1, over every call however its result is handled.
	ast.Inspect(caller.Body, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || !cbrIsIdent(call.Fun, cbrHelper) {
			return true
		}
		calls++
		bad = append(bad, cbrArgs(fset, call, pos, params, assigned)...)
		return true
	})
	if calls == 0 {
		return nil, fmt.Errorf("%s does not call %s — the properties this rule holds are properties of that call (ranger-base-fntws)", cbrCaller, cbrHelper)
	}
	// Property 2. A call whose result reaches no name at all — discarded, or
	// handed straight to something else — is a candidate list nothing can
	// loop over, which is the same hole the index was.
	if len(results) == 0 {
		bad = append(bad, fmt.Sprintf("%s never binds %s's result to a name, so nothing loops over the candidates it returns — every one has to be tried, first that opens (ranger-base-fntws)",
			cbrCaller, cbrHelper))
	}
	for name, at := range results {
		bad = append(bad, cbrLoop(fset, caller.Body, name, at)...)
	}
	sort.Strings(bad)
	return bad, nil
}

// cbrArgs is property 1: the host pair the call hands the helper is the real
// host and not a literal, a target value, or anything else.
func cbrArgs(fset *token.FileSet, call *ast.CallExpr, pos map[string]int, params int, assigned map[string][]ast.Expr) []string {
	var bad []string
	if len(call.Args) != params {
		// Not a style complaint: the positions are derived from the
		// declaration, so a call of a different arity is one this rule
		// cannot read, and silence over it is the failure it exists to stop.
		return []string{fmt.Sprintf("%s at %s is called with %d arguments against a %d-parameter declaration — this rule derives the host-pair positions from that declaration and cannot say which arguments they are (ranger-base-fntws)",
			cbrHelper, cbrAt(fset, call.Pos()), len(call.Args), params)}
	}
	for _, name := range cbrHostNames {
		want := cbrWant[name]
		arg := call.Args[pos[name]]
		if cbrResolves(arg, want, assigned) {
			continue
		}
		bad = append(bad, fmt.Sprintf("%s's %s argument (position %d) at %s is %s, not %s — the helper takes the host pair as a parameter so the darwin case is testable from a Linux box, which makes this argument the one place the real host enters, and a hermetic test of the helper cannot see it (ranger-base-1blsm, pinned under ranger-base-fntws)",
			cbrHelper, name, pos[name], cbrAt(fset, arg.Pos()), cbrExpr(arg), want))
	}
	return bad
}

// cbrResolves reports whether arg is want (`runtime.GOOS`), either written
// there or one assignment hop away.
func cbrResolves(arg ast.Expr, want string, assigned map[string][]ast.Expr) bool {
	if cbrExpr(arg) == want {
		return true
	}
	id, ok := arg.(*ast.Ident)
	if !ok {
		return false
	}
	for _, rhs := range assigned[id.Name] {
		if cbrExpr(rhs) == want {
			return true
		}
	}
	return false
}

// cbrLoop is property 2: the candidate slice is ranged over, every element
// handed to something, and never indexed. It names no reader on purpose —
// what the body does with a candidate may change; that it is given every
// candidate may not. Property 3 (cbrExits) is folded in here because it is
// stated over the same range: the SHAPE being right is not the loop running,
// and a range that leaves after the first candidate is behaviourally the
// index this clause reds (ranger-base-9onf2).
func cbrLoop(fset *token.FileSet, body *ast.BlockStmt, name, at string) []string {
	var bad []string
	ranged, used := false, false
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.IndexExpr:
			if cbrIsIdent(x.X, name) {
				bad = append(bad, fmt.Sprintf("%s indexes %s at %s — %s returns MORE THAN ONE candidate because the layout go uses is a property of the host pair, and taking one of them is the read that broke a native-Linux `posse cage build` (ranger-base-1blsm, pinned under ranger-base-fntws)",
					cbrCaller, name, cbrAt(fset, x.Pos()), cbrHelper))
			}
		case *ast.RangeStmt:
			if !cbrIsIdent(x.X, name) {
				return true
			}
			ranged = true
			v, ok := x.Value.(*ast.Ident)
			if !ok || v.Name == "_" {
				return true
			}
			// Every candidate reaches something, asked without naming it.
			ast.Inspect(x.Body, func(m ast.Node) bool {
				call, ok := m.(*ast.CallExpr)
				if !ok {
					return true
				}
				for _, a := range call.Args {
					if cbrIsIdent(a, v.Name) {
						used = true
					}
				}
				return true
			})
			bad = append(bad, cbrExits(fset, body, x, v.Name, name)...)
		}
		return true
	})
	switch {
	case !ranged:
		bad = append(bad, fmt.Sprintf("nothing in %s ranges over %s, bound from %s at %s — every candidate has to be tried, first that opens (ranger-base-fntws)",
			cbrCaller, name, cbrHelper, at))
	case !used:
		bad = append(bad, fmt.Sprintf("%s ranges over %s but hands no candidate to anything — the loop is the read, not a formality (ranger-base-fntws)",
			cbrCaller, name))
	}
	return bad
}

// cbrExits is property 3: the loop's CONTROL FLOW, which is what property 2
// turned out not to read. Every exit from the range before it is exhausted —
// a `break` that binds to it, a `return` from anywhere under it, a call that
// may never return — must be guarded by the SUCCESS of the read the body
// performs on the candidate. Nothing else need be true: `continue` is the
// property, and a loop with no early exit at all tries every candidate by
// construction.
//
// Why the sense and not just the gating. A `break` guarded by the read's
// FAILURE is one character from the live shape and restores the filed defect
// on a native host — cand[0] opens, cand[1] does not, and the build dies at
// "linux bd not where go install left it" (ranger-base-1blsm's symptom). So
// "gated by the read" is not enough; it has to be gated by the read opening.
//
// What it costs the writer: an exit on any condition OTHER than success is
// red here, a hard-error abort (`if !os.IsNotExist(rerr) { return … }`)
// included. That is deliberate and not a gap — abandoning the remaining
// candidates on a condition that is not "this one opened" is the whole of
// what broke, whatever the condition is. A loop that must do it says so in a
// bead.
func cbrExits(fset *token.FileSet, body *ast.BlockStmt, rng *ast.RangeStmt, v, name string) []string {
	f := &cbrFlow{
		fset:  fset,
		read:  cbrReadNames(rng.Body, v),
		name:  name,
		label: cbrLabelOf(body, rng),
	}
	f.scan(rng.Body.List, false, 0)
	return f.bad
}

// cbrFlow carries what the walk below needs to say no: the fileset for a
// position, the read's own result names, the candidate slice's name for the
// message, and the range's own label if it has one — which is how a labelled
// `continue` is told from a labelled `break` out of an enclosing loop.
type cbrFlow struct {
	fset  *token.FileSet
	read  map[string]bool
	name  string
	label string
	bad   []string
}

// cbrLabelOf is the label the range carries, or "" — read from the statement
// that wraps it, since a RangeStmt does not know its own.
func cbrLabelOf(body *ast.BlockStmt, rng *ast.RangeStmt) string {
	label := ""
	ast.Inspect(body, func(n ast.Node) bool {
		if l, ok := n.(*ast.LabeledStmt); ok && l.Stmt == ast.Stmt(rng) && l.Label != nil {
			label = l.Label.Name
		}
		return true
	})
	return label
}

// cbrReadNames is every name bound from a call that was handed the candidate
// — or handed a name already derived from it — anywhere in the range body.
// Those are the read's own results, the only thing a success test may be
// stated over. It names no function, exactly as property 2 does not:
// `os.ReadFile` could become anything.
//
// The CHAIN, and why it is a fixpoint rather than one pass
// (ranger-base-k2hse). A correct loop may normalise the candidate before the
// read sees it —
//
//	for _, p := range cand {
//		q := filepath.Clean(p)
//		if b, rerr = os.ReadFile(q); rerr == nil {
//			break
//		}
//	}
//
// — and with one pass `q` was a read name and `rerr` was not, so the break
// read as ungated and this pin reddened a loop that tries every candidate and
// takes the first that opens. MEASURED 2026-12-29: planted at the live call
// site, vet and build clean, arm 1 RED at cage.go:1809. A pin that reds on
// correct code is a pin the next reader deletes (this file's own standing
// reason), so the derivation walks as far as it goes. It terminates: each
// round either adds a name the body spells or stops.
func cbrReadNames(body *ast.BlockStmt, v string) map[string]bool {
	read := map[string]bool{}
	for {
		grew := false
		ast.Inspect(body, func(n ast.Node) bool {
			as, ok := n.(*ast.AssignStmt)
			if !ok {
				return true
			}
			took := false
			for _, rhs := range as.Rhs {
				call, is := rhs.(*ast.CallExpr)
				if !is {
					continue
				}
				for _, a := range call.Args {
					ast.Inspect(a, func(m ast.Node) bool {
						if id, is := m.(*ast.Ident); is && (id.Name == v || read[id.Name]) {
							took = true
						}
						return true
					})
				}
			}
			if !took {
				return true
			}
			for _, lhs := range as.Lhs {
				id, is := lhs.(*ast.Ident)
				if !is || id.Name == "_" || read[id.Name] {
					continue
				}
				read[id.Name] = true
				grew = true
			}
			return true
		})
		if !grew {
			return read
		}
	}
}

// cbrTerminators are the callees this rule reads as ENDING the process or the
// goroutine, by name and in full; cbrTerminatorPrefixes are the two prefixes
// Go's libraries use for the same thing on a receiver (`log.Fatalf`,
// `logger.Panicln`). They are SPELLED, where everything else in this file is
// derived, because "this call never returns" is not a shape an ast carries —
// it is a fact about the callee, and matching it by name is the whole of what
// a pin without type information can do. That is also why the red says the
// rule cannot TELL: see the head of this file.
var (
	cbrTerminators        = []string{"panic", "os.Exit", "runtime.Goexit"}
	cbrTerminatorPrefixes = []string{"Fatal", "Panic"}
)

// cbrTerminator renders the callee when a call may end the process, and ""
// otherwise.
func cbrTerminator(fun ast.Expr) string {
	var name, sel string
	switch x := fun.(type) {
	case *ast.Ident:
		name, sel = x.Name, x.Name
	case *ast.SelectorExpr:
		if x.Sel == nil {
			return ""
		}
		sel = x.Sel.Name
		if id, ok := x.X.(*ast.Ident); ok {
			name = id.Name + "." + sel
		} else {
			name = "..." + sel
		}
	default:
		return ""
	}
	for _, t := range cbrTerminators {
		if name == t {
			return name
		}
	}
	// `panic` is a builtin and cannot be a selector; the prefixes are a
	// method or package function and cannot be a bare identifier.
	if _, isSel := fun.(*ast.SelectorExpr); isSel {
		for _, p := range cbrTerminatorPrefixes {
			if strings.HasPrefix(sel, p) {
				return name
			}
		}
	}
	return ""
}

// scan walks a statement list in source order, carrying whether control
// reaching it is already on the read's success path. depth counts the nested
// loops and switches a bare `break` binds to instead of the range.
func (f *cbrFlow) scan(stmts []ast.Stmt, gated bool, depth int) {
	leaves := func(verb string, p token.Pos) {
		if gated {
			return
		}
		f.bad = append(f.bad, fmt.Sprintf("%s %ss out of the range over %s at %s on a path the candidate's own read does not gate by its SUCCESS — every candidate has to be tried, first that OPENS, and a loop that leaves before exhaustion on anything else tries one of them, which is the read that broke a native-Linux `posse cage build` (ranger-base-1blsm, pinned under ranger-base-9onf2)",
			cbrCaller, verb, f.name, cbrAt(f.fset, p)))
	}
	for _, st := range stmts {
		switch s := st.(type) {
		case *ast.IfStmt:
			opened := cbrNilTest(s.Cond, f.read, token.EQL)
			failed := cbrNilTest(s.Cond, f.read, token.NEQ)
			f.scan(s.Body.List, gated || opened, depth)
			switch e := s.Else.(type) {
			case *ast.BlockStmt:
				f.scan(e.List, gated || failed, depth)
			case *ast.IfStmt:
				f.scan([]ast.Stmt{e}, gated || failed, depth)
			}
			// `if <the read failed> { continue }` sends every failing path
			// back round, so the statements AFTER it are the success path.
			if failed && f.continues(s.Body) {
				gated = true
			}
		case *ast.BlockStmt:
			f.scan(s.List, gated, depth)
		case *ast.ForStmt:
			f.scan(s.Body.List, gated, depth+1)
		case *ast.RangeStmt:
			f.scan(s.Body.List, gated, depth+1)
		case *ast.SwitchStmt:
			f.scan(s.Body.List, gated, depth+1)
		case *ast.TypeSwitchStmt:
			f.scan(s.Body.List, gated, depth+1)
		case *ast.SelectStmt:
			f.scan(s.Body.List, gated, depth+1)
		case *ast.CaseClause:
			f.scan(s.Body, gated, depth)
		case *ast.CommClause:
			f.scan(s.Body, gated, depth)
		case *ast.LabeledStmt:
			f.scan([]ast.Stmt{s.Stmt}, gated, depth)
		case *ast.ExprStmt:
			// A call that never returns is an exit from the range that no
			// branch statement spells, and the two spellings this module
			// actually writes — `os.Exit` and `panic` — were MEASURED green
			// here (ranger-base-k2hse). Only on an ungated path: a
			// terminating call after the read OPENED is the exit the break
			// is, and the property is the gate, not the verb.
			if call, ok := s.X.(*ast.CallExpr); ok && !gated {
				if who := cbrTerminator(call.Fun); who != "" {
					f.bad = append(f.bad, fmt.Sprintf("%s calls %s in the range over %s at %s on a path the candidate's own read does not gate by its SUCCESS — this rule reads `break`, `return`, `continue` and `fallthrough`, and cannot tell whether a call by that name returns, so it cannot say whether the remaining candidates are tried; silence over a shape it cannot read is the failure it exists to stop (ranger-base-k2hse, over ranger-base-9onf2's clause)",
						cbrCaller, who, f.name, cbrAt(f.fset, s.Pos())))
				}
			}
		case *ast.ReturnStmt:
			leaves("return", s.Pos()) // a return leaves the range from any depth
		case *ast.BranchStmt:
			switch {
			case s.Tok == token.BREAK && s.Label == nil:
				// A bare break binds to the nearest enclosing loop, switch
				// or select; only at depth 0 is that the range.
				if depth == 0 {
					leaves("break", s.Pos())
				}
			case s.Tok == token.BREAK:
				// A labelled break resolves outward from here, so it is
				// either the range's own label or an enclosing statement's —
				// an exit from the range at any depth, either way.
				leaves("break", s.Pos())
			case s.Tok == token.CONTINUE && (s.Label == nil || s.Label.Name == f.label):
				// `continue` IS the property: the next candidate is the point.
			case s.Tok == token.CONTINUE:
				// A continue to an ENCLOSING loop's label leaves this one.
				leaves("continue", s.Pos())
			case s.Tok == token.FALLTHROUGH:
				// Stays inside a nested switch and leaves nothing.
			default:
				f.bad = append(f.bad, fmt.Sprintf("%s has a %s in the range over %s at %s — this rule reads `break`, `return`, `continue` and `fallthrough`, and cannot say whether that one exits before exhaustion; silence over a shape it cannot read is the failure it exists to stop (ranger-base-9onf2)",
					cbrCaller, strings.ToLower(s.Tok.String()), f.name, cbrAt(f.fset, s.Pos())))
			}
		}
	}
}

// cbrNilTest answers whether a condition tests one of the read's results
// against nil with op — `rerr == nil` for success, `rerr != nil` for failure.
// `&&` holds if either side does, `||` only if both do, which is the
// conservative reading in each direction: a wider success claim would wave an
// exit through, and a wider failure claim would call a path gated that is not.
func cbrNilTest(e ast.Expr, read map[string]bool, op token.Token) bool {
	switch x := e.(type) {
	case *ast.ParenExpr:
		return cbrNilTest(x.X, read, op)
	case *ast.BinaryExpr:
		switch x.Op {
		case token.LAND:
			return cbrNilTest(x.X, read, op) || cbrNilTest(x.Y, read, op)
		case token.LOR:
			return cbrNilTest(x.X, read, op) && cbrNilTest(x.Y, read, op)
		case op:
			l, r := cbrExpr(x.X), cbrExpr(x.Y)
			return (l == "nil" && read[r]) || (r == "nil" && read[l])
		}
	}
	return false
}

// continues answers whether a block's last statement sends control back round
// THIS range — the `if <failed> { continue }` spelling of the same guard,
// which leaves what follows on the success path. A labelled continue counts
// only for the range's own label; one naming an enclosing loop leaves here.
func (f *cbrFlow) continues(b *ast.BlockStmt) bool {
	if b == nil || len(b.List) == 0 {
		return false
	}
	br, ok := b.List[len(b.List)-1].(*ast.BranchStmt)
	if !ok || br.Tok != token.CONTINUE {
		return false
	}
	return br.Label == nil || br.Label.Name == f.label
}

// Arm 1: the live source.
func TestQACageBdReadFollowsEveryCandidateFromTheRealHost(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, cbrSource, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", cbrSource, err)
	}
	bad, err := cbrCheck(fset, file)
	if err != nil {
		t.Fatalf("%s: %v", cbrSource, err)
	}
	for _, v := range bad {
		t.Errorf("%s", v)
	}
}

// Arm 2: the control. Arm 1 reports absence, and absence is what a rule that
// has quietly stopped reading also reports — so every shape below is planted
// on purpose, starting with the mutant that was MEASURED green against
// everything else in the tree.
func TestQACageBdReadSiteRuleCanStillSayNo(t *testing.T) {
	t.Parallel()
	const decl = `func goInstallBins(gopath, name, goos, goarch, hostOS, hostArch string) []string {
		native := filepath.Join(gopath, "bin", name)
		cross := filepath.Join(gopath, "bin", goos+"_"+goarch, name)
		if goos == hostOS && goarch == hostArch {
			return []string{native, cross}
		}
		return []string{cross, native}
	}
	`
	// The signature re-ordered, which is the future the loop is insurance
	// against and the case a positional pin reads wrong.
	const swapped = `func goInstallBins(gopath, name, hostOS, hostArch, goos, goarch string) []string {
		return nil
	}
	`
	const live = `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			if b, rerr = os.ReadFile(p); rerr == nil {
				break
			}
		}
		_, _ = b, rerr`

	for _, tc := range []struct {
		name string
		decl string
		body string
		want int // unheld properties; -1 means the rule must refuse to grade
	}{{
		name: "the live shape",
		body: live,
	}, {
		name: "the filed defect, both halves — MEASURED green everywhere else",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, "darwin", "arm64")
		b, rerr := os.ReadFile(cand[0])
		_, _ = b, rerr`,
		want: 4, // both host args, the index, and nothing ranging over it
	}, {
		name: "half A alone: a hard-coded host pair, behaviourally harmless today",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, "darwin", "arm64")
		for _, p := range cand {
			if _, err := os.ReadFile(p); err == nil {
				break
			}
		}`,
		want: 2,
	}, {
		name: "half B alone: the loop dropped as redundant, the likelier edit",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		b, rerr := os.ReadFile(cand[0])
		_, _ = b, rerr`,
		want: 2, // the index, and nothing ranges over it
	}, {
		name: "the target pair passed twice, so the host is the target",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, "linux", arch)
		for _, p := range cand {
			_, _ = os.ReadFile(p)
		}`,
		want: 2,
	}, {
		name: "one hop: the host pair through locals is correct code",
		body: `hostOS := runtime.GOOS
		hostArch := runtime.GOARCH
		cand := goInstallBins(gopath, "bd", "linux", arch, hostOS, hostArch)
		for _, p := range cand {
			_, _ = os.ReadFile(p)
		}`,
	}, {
		name: "a loop that hands no candidate to anything",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		for _, p := range cand {
			_ = p
		}`,
		want: 1,
	}, {
		name: "the result discarded entirely",
		body: `_ = goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)`,
		want: 1,
	}, {
		name: "signature re-ordered and the call follows it — still correct",
		decl: swapped,
		body: `cand := goInstallBins(gopath, "bd", runtime.GOOS, runtime.GOARCH, "linux", arch)
		for _, p := range cand {
			_, _ = os.ReadFile(p)
		}`,
	}, {
		name: "signature re-ordered and the call does not follow it",
		decl: swapped,
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		for _, p := range cand {
			_, _ = os.ReadFile(p)
		}`,
		want: 2,
	}, {
		name: "the helper gone: no subject, so no verdict",
		decl: " ",
		body: live,
		want: -1,
	}, {
		name: "the call gone: no subject, so no verdict",
		body: `_ = gopath`,
		want: -1,
	}, {
		name: "the host pair dropped from the signature: the rule retires, loudly",
		decl: `func goInstallBins(gopath, name, goos, goarch string) []string { return nil }
		`,
		body: `cand := goInstallBins(gopath, "bd", "linux", arch)
		for _, p := range cand {
			_, _ = os.ReadFile(p)
		}`,
		want: -1,
	}, {
		name: "called at an arity the derived positions cannot read",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS)
		for _, p := range cand {
			_, _ = os.ReadFile(p)
		}`,
		want: 1,
	}, {
		// Property 3, ranger-base-9onf2. Every row below satisfies property
		// 2 — the slice is ranged over, the candidate is handed to a call,
		// nothing is indexed — so each is a shape the SHAPE clause reads as
		// clean, and the first two were MEASURED green against the whole
		// tree before this clause existed.
		name: "property 3: the loop kept and the break unconditional — behaviourally the dropped loop",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			b, rerr = os.ReadFile(p)
			break
		}
		_, _ = b, rerr`,
		want: 1,
	}, {
		name: "property 3: the error sense inverted, one character, the exact shape property 2 reads",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			if b, rerr = os.ReadFile(p); rerr != nil {
				break
			}
		}
		_, _ = b, rerr`,
		want: 1,
	}, {
		name: "property 3's control: the read on its own line, then the guard",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			b, rerr = os.ReadFile(p)
			if rerr == nil {
				break
			}
		}
		_, _ = b, rerr`,
	}, {
		name: "property 3's control: the failing path diverted with continue, then the break",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			if b, rerr = os.ReadFile(p); rerr != nil {
				continue
			}
			break
		}
		_, _ = b, rerr`,
	}, {
		name: "property 3's control: the break in the else of a failure test",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			if b, rerr = os.ReadFile(p); rerr != nil {
				_ = p
			} else {
				break
			}
		}
		_, _ = b, rerr`,
	}, {
		name: "property 3's control: a bare break inside a nested switch binds to the switch",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			switch {
			case p == "":
				break
			}
			if b, rerr = os.ReadFile(p); rerr == nil {
				break
			}
		}
		_, _ = b, rerr`,
	}, {
		name: "property 3's control: a labelled break out of a success test is the same exit",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
	read:
		for _, p := range cand {
			if b, rerr = os.ReadFile(p); rerr == nil {
				break read
			}
		}
		_, _ = b, rerr`,
	}, {
		name: "property 3: a labelled break on a path the read does not gate",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
	read:
		for _, p := range cand {
			b, rerr = os.ReadFile(p)
			break read
		}
		_, _ = b, rerr`,
		want: 1,
	}, {
		// Deliberately strict, and said out loud at cbrExits: abandoning the
		// remaining candidates on a condition that is not "this one opened"
		// is the whole of what broke, whatever the condition is.
		name: "property 3: a hard-error return that abandons the remaining candidates",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			if b, rerr = os.ReadFile(p); rerr == nil {
				break
			}
			if !os.IsNotExist(rerr) {
				return rerr
			}
		}
		_, _ = b, rerr`,
		want: 1,
	}, {
		name: "property 3: a goto, a shape the rule says it cannot read rather than passing",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			if b, rerr = os.ReadFile(p); rerr == nil {
				goto done
			}
		}
	done:
		_, _ = b, rerr`,
		want: 1,
	}, {
		// ranger-base-k2hse. A statement, not a branch: `scan` read neither
		// of the next two, and both were MEASURED green at the live call
		// site with vet and build clean.
		name: "property 3: os.Exit abandons the remaining candidates and spells no branch",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			if b, rerr = os.ReadFile(p); rerr == nil {
				break
			}
			os.Exit(1)
		}
		_, _ = b, rerr`,
		want: 1,
	}, {
		name: "property 3: a panic on the failing path is the same exit",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			if b, rerr = os.ReadFile(p); rerr == nil {
				break
			}
			panic(rerr)
		}
		_, _ = b, rerr`,
		want: 1,
	}, {
		name: "property 3: a Fatal-named call on a receiver, which is Go's other spelling of it",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			b, rerr = os.ReadFile(p)
			a.logger.Fatalf("%v", rerr)
		}
		_, _ = b, rerr`,
		want: 1,
	}, {
		// The gate is the property, not the verb: an exit after the read
		// OPENED is the exit the break is.
		name: "property 3's control: a terminating call on the read's success path",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			if b, rerr = os.ReadFile(p); rerr == nil {
				os.Exit(0)
			}
		}
		_, _ = b, rerr`,
	}, {
		name: "property 3's control: an ordinary call on an ungated path is not an exit",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			log.Printf("trying %s", p)
			if b, rerr = os.ReadFile(p); rerr == nil {
				break
			}
		}
		_, _ = b, rerr`,
	}, {
		// The loud direction recorded on ranger-base-k2hse: a CORRECT loop
		// that normalises the candidate before reading it. One pass over the
		// read names bound `q` and not `rerr`, so the break read as ungated
		// and this pin reddened code that tries every candidate.
		name: "property 3's control: the candidate normalised through a local before the read",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			q := filepath.Clean(p)
			if b, rerr = os.ReadFile(q); rerr == nil {
				break
			}
		}
		_, _ = b, rerr`,
	}, {
		name: "property 3's control: the chain does not reach a name the candidate never touched",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			other := os.Getenv("HOME")
			b, rerr = os.ReadFile(p)
			if other == nil {
				break
			}
		}
		_, _ = b, rerr`,
		want: 1,
	}, {
		name: "property 3's control: a labelled continue to the range's own label is the next candidate",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
	read:
		for _, p := range cand {
			if b, rerr = os.ReadFile(p); rerr != nil {
				continue read
			}
			break
		}
		_, _ = b, rerr`,
	}, {
		name: "property 3: a continue to an ENCLOSING loop's label leaves this one",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
	outer:
		for _, q := range dirs {
			for _, p := range cand {
				b, rerr = os.ReadFile(p)
				continue outer
			}
			_ = q
		}
		_, _ = b, rerr`,
		want: 1,
	}, {
		name: "property 3: a success test on a name the candidate's read never bound",
		body: `cand := goInstallBins(gopath, "bd", "linux", arch, runtime.GOOS, runtime.GOARCH)
		var b []byte
		var rerr error
		for _, p := range cand {
			b, rerr = os.ReadFile(p)
			if other == nil {
				break
			}
		}
		_, _ = b, rerr`,
		want: 1,
	}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			d := tc.decl
			if d == "" {
				d = decl
			}
			src := "package posse\n\n" + d + "\nfunc (a *App) " + cbrCaller + "(src string) error {\n" + tc.body + "\nreturn nil\n}\n"
			fset := token.NewFileSet()
			file, err := parser.ParseFile(fset, "planted.go", src, parser.SkipObjectResolution)
			if err != nil {
				t.Fatalf("parse planted source: %v\n%s", err, src)
			}
			bad, cerr := cbrCheck(fset, file)
			if tc.want < 0 {
				if cerr == nil {
					t.Fatalf("rule graded a file it has no subject in: %v", bad)
				}
				return
			}
			if cerr != nil {
				t.Fatalf("rule refused to grade: %v", cerr)
			}
			if len(bad) != tc.want {
				t.Fatalf("got %d unheld properties, want %d: %v", len(bad), tc.want, bad)
			}
		})
	}
}

func cbrIsIdent(e ast.Expr, name string) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == name
}

func cbrAt(fset *token.FileSet, p token.Pos) string {
	at := fset.Position(p)
	return fmt.Sprintf("%s:%d", at.Filename, at.Line)
}

// cbrExpr renders the shapes the rule compares — a selector, an identifier
// and a string literal — and anything else as its Go type, so a red says what
// it actually found.
func cbrExpr(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.SelectorExpr:
		if id, ok := x.X.(*ast.Ident); ok {
			return id.Name + "." + x.Sel.Name
		}
	case *ast.Ident:
		return x.Name
	case *ast.BasicLit:
		if x.Kind == token.STRING {
			if s, err := strconv.Unquote(x.Value); err == nil {
				return strconv.Quote(s)
			}
		}
		return x.Value
	}
	return strings.TrimPrefix(fmt.Sprintf("%T", e), "*ast.")
}
