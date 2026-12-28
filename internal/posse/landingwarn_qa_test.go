//go:build !posse_arm2 && !posse_arm3

package posse

// A census over the LANDING SURFACES: every place that prints what a landing
// did must say both of the two things a landing can owe a reader
// (ranger-base-trkog, from ranger-base-vxe2t finding 2).
//
// THE GAP. MergeOutcome.SessionWarning — ADR 0104's one declared divergence,
// the ⚠ owed when main TOOK the commits and the session's own tree could not
// then be put on them — is printed at four sites and was asserted at none of
// them. Delete any one of the four blocks and the suite stays green: the two
// behavioural pins over this field are in arm 2
// (TestALandedReplayTheSessionTreeWouldNotTakeSaysSo over the field,
// TestTheSessionWarningReachesTheSurfacesThatOweIt over two of the four
// surfaces), and the fixture that drives the warn arm is too expensive to
// stand up four times. Its sibling LandCheckWarning was in the same state at
// two of the same four — the pin that reaches the other two says so in its
// own header (ranger-base-sjjf4 finding 6).
//
// THE CLASS IS DERIVED FROM A THIRD THING, deliberately. "A landing surface"
// is a function in this package that prints a MergeOutcome's
// RegeneratedNote() — the sibling note these warnings were modelled on, and
// the one all four code comments name as what they stand beside. Anchoring on
// the note rather than on one of the two warnings is what makes the census
// one-sided-safe: deleting BOTH warning blocks at a site would satisfy a rule
// of the form "whoever prints one prints the other", and reds here instead.
// A fifth surface added tomorrow is in the class without anyone editing a
// list, and reds if it says only half of what a landing owes.
//
// WHAT IT PINS AND WHAT IT DOES NOT, said rather than left to be rediscovered.
// It pins that the surface READS the field behind an empty-string guard and
// routes the value somewhere inside that guard — which is the whole of the
// mutant it exists to kill, because deleting the block deletes the read. It
// does NOT pin that the value reaches a stream: the two spellings in this
// package route it differently (three `printf` it, KillLanding.Lines appends
// it to the slice it returns), so "a printer" is not one callee set here. The
// arm-2 pins above are what assert a surface's bytes, for the two surfaces
// whose fixture is affordable.
//
// NOT A TREE-WIDE PIN: the scan is a glob of THIS package's own non-test
// sources with no climb to a repo root, which is the derivation
// internal/treepins/treewidedoor_qa_test.go keys on (`qibRepoRoot`). Its door
// is $(QA_PKGCENSUS_PINS) and it needs no new Makefile target. What that
// scope does not cover: a landing surface assembled in another package. None
// exists today — all four are in internal/posse, and MergeOutcome's printers
// are not exported machinery anyone outside it drives.
//
//	go test ./internal/posse -run 'LandingSurface' -v

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// lwNote is the call that makes a function a landing surface, and lwWarnings
// are the two fields every one of them owes.
const lwNote = "RegeneratedNote"

var lwWarnings = []string{"LandCheckWarning", "SessionWarning"}

// lwCalleeName is the last component of a call's callee — `RegeneratedNote`
// for `o.RegeneratedNote()` and for `l.Merge.RegeneratedNote()` alike.
// Scope-free on purpose: the claim is about the verb, not about who holds it.
func lwCalleeName(c *ast.CallExpr) string {
	switch fn := c.Fun.(type) {
	case *ast.Ident:
		return fn.Name
	case *ast.SelectorExpr:
		return fn.Sel.Name
	}
	return ""
}

// lwQualified is a declaration's name with its receiver, `(*KillLanding).Lines`
// for a method and `LandSessionTrees` for a plain function. Qualified because
// `Lines` alone is not a key in this package — several types declare one, and
// a census that read the first body under that name would be green over every
// other (MEASURED while writing this pin: it was, and said so).
func lwQualified(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return fn.Name.Name
	}
	var recv string
	switch rt := fn.Recv.List[0].Type.(type) {
	case *ast.Ident:
		recv = rt.Name
	case *ast.StarExpr:
		if id, ok := rt.X.(*ast.Ident); ok {
			recv = "*" + id.Name
		}
	}
	if recv == "" {
		return fn.Name.Name
	}
	return "(" + recv + ")." + fn.Name.Name
}

// lwEmptyStringLit reports whether e is the literal "".
func lwEmptyStringLit(e ast.Expr) bool {
	lit, ok := e.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	v, err := strconv.Unquote(lit.Value)
	return err == nil && v == ""
}

// lwSelects reports whether e reads the field `.name` off anything.
func lwSelects(e ast.Expr, name string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	return ok && sel.Sel.Name == name
}

// lwGuardedAndRouted reports whether body holds `if <x>.<field> != "" { … }`
// or `if v := <x>.<field>; v != "" { … }`, with the value used inside. Those
// are the two spellings this package has; a third reds and the message says
// so, because "the surface says it" is the property and a new spelling of it
// is a new thing to keep true.
func lwGuardedAndRouted(body *ast.BlockStmt, field string) (guarded bool, routed bool, pos token.Pos) {
	ast.Inspect(body, func(n ast.Node) bool {
		ifs, ok := n.(*ast.IfStmt)
		if !ok {
			return true
		}
		// The bound name, if the field was read in the init.
		bound := ""
		if as, ok := ifs.Init.(*ast.AssignStmt); ok && len(as.Lhs) == 1 && len(as.Rhs) == 1 {
			if id, ok := as.Lhs[0].(*ast.Ident); ok && lwSelects(as.Rhs[0], field) {
				bound = id.Name
			}
		}
		// The guard is `<it> != ""`, over the bound name or over the field.
		cmp, ok := ifs.Cond.(*ast.BinaryExpr)
		if !ok || cmp.Op != token.NEQ || !lwEmptyStringLit(cmp.Y) {
			return true
		}
		switch x := cmp.X.(type) {
		case *ast.Ident:
			if bound == "" || x.Name != bound {
				return true
			}
		case *ast.SelectorExpr:
			if bound != "" || !lwSelects(x, field) {
				return true
			}
		default:
			return true
		}
		guarded, pos = true, ifs.Pos()
		// …and the value is used inside the guard, rather than the guard
		// firing over a body that drops it.
		ast.Inspect(ifs.Body, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.Ident:
				if bound != "" && v.Name == bound {
					routed = true
				}
			case *ast.SelectorExpr:
				if bound == "" && lwSelects(v, field) {
					routed = true
				}
			}
			return !routed
		})
		return !routed
	})
	return guarded, routed, pos
}

func TestQAEveryLandingSurfaceReadsBothOfALandingsWarnings(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	names, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	var files []*ast.File
	for _, name := range names {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		f, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		files = append(files, f)
	}
	if len(files) == 0 {
		t.Fatal("no non-test .go source in this package — a census over nothing passes for a reason that is not the property")
	}

	// THE CLASS: a function whose body prints a landing's generated-file note.
	// The note's own declaration is not a surface, and neither is anything
	// that merely holds a MergeOutcome.
	surfaces := map[string]*ast.FuncDecl{} // qualified name -> its declaration
	where := map[string]string{}
	for _, f := range files {
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil || fn.Name.Name == lwNote {
				continue
			}
			found := false
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				if c, ok := n.(*ast.CallExpr); ok && lwCalleeName(c) == lwNote {
					found = true
				}
				return !found
			})
			if !found {
				continue
			}
			q := lwQualified(fn)
			if _, dup := surfaces[q]; dup {
				t.Fatalf("%s is declared more than once in this package's non-test sources (%s and %s) — this census reads one body per qualified name", q, where[q], fset.Position(fn.Pos()))
			}
			surfaces[q], where[q] = fn, fset.Position(fn.Pos()).String()
		}
	}

	// THE FLOOR, against the class emptying out under the census rather than a
	// surface going quiet inside it: the four this bead was filed about. A
	// surface genuinely retired comes off this list in the bead that retires
	// it, which is the whole of the ceremony.
	for _, want := range []string{"(*KillLanding).Lines", "(*Dispatcher).mergeBack", "(*Dispatcher).landClosedTrees", "LandSessionTrees"} {
		if _, ok := surfaces[want]; !ok {
			t.Errorf("%s no longer prints a landing's RegeneratedNote, so it has left the class this census derives — either it was retired (remove it here, in the bead that retires it) or the note moved and took every landing surface's only witness with it", want)
		}
	}
	if len(surfaces) < 4 {
		var have []string
		for n := range surfaces {
			have = append(have, n)
		}
		sort.Strings(have)
		t.Fatalf("the landing-surface class holds %d member(s): %v. There are four (herdrback.go's KillLanding.Lines, dispatch.go's mergeBack, landsweep.go's landClosedTrees, worktree.go's LandSessionTrees) and a census that finds fewer is watching a class that has emptied out under it", len(surfaces), have)
	}

	// AND EVERY MEMBER SAYS BOTH THINGS.
	var at []string
	for n := range surfaces {
		at = append(at, n)
	}
	sort.Strings(at)
	for _, fn := range at {
		for _, field := range lwWarnings {
			guarded, routed, pos := lwGuardedAndRouted(surfaces[fn].Body, field)
			switch {
			case !guarded:
				t.Errorf("%s (%s) prints a landing's generated-file note and never reads o.%s behind an empty-string guard — a landing that reached this surface says half of what it owes, and deleting that block reds nothing (ranger-base-vxe2t finding 2). The shape is `if o.%s != \"\" { … }` or `if v := o.%s; v != \"\" { … }`",
					fn, where[fn], field, field, field)
			case !routed:
				t.Errorf("%s (%s) guards on o.%s at %s and the body drops the value — the guard fires and the surface says NOTHING, which is the state the field was filed about",
					fn, where[fn], field, fset.Position(pos))
			}
		}
	}
}
