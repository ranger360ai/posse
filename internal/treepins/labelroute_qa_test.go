package treepins

// LABELROUTE — the pin that makes ADR 0103's type a BOUNDARY rather than a
// convention (D3, bead ranger-base-jwue1, slice 3 of 3).
//
// Design: docs/adr/0103-a-label-posse-reads-back-is-a-route-and-the-table-is-the-registry-of-their-constructors.md.
// Slices 1 and 2 (ranger-base-c9a6b, ranger-base-grqp5) gave a bead's labels
// one named type and gave the labels posse routes on one constructor apiece,
// and then migrated every read site onto them. Nothing in the COMPILER holds
// that: `BeadLabels` is a named slice, so it still ranges, still indexes and
// is still assignable to a `[]string` parameter, and `Route` is a struct
// whose fields are unexported only to callers OUTSIDE package posse — where
// every reader that matters is inside it. The migration is therefore a state
// one landing can leave, which is precisely what the ADR's Context says a
// hand-kept census is: `freezeRoutedLabels` was wrong one day after it
// landed. This file is the thing that says no.
//
// It is in internal/treepins and not internal/posse for ADR 0098's reason:
// `make treepins-check` is that package MINUS a priced exclusion table, so a
// pin written here is doored the moment it is written, with no Makefile
// variable to add it to and no door that can go narrower than the pin while
// both look green.
//
// ─── what it reads ───────────────────────────────────────────────────────────
//
// Every non-test file of internal/posse, type-checked for real
// (`go/types`), ONCE PER GOOS — linux and darwin — plus every other non-test
// package in this module that imports it (today the root package and three
// under cmd/, DERIVED from `go list`'s own `.Imports` and never typed here).
//
// Two GOOS because sixteen of internal/posse's non-test files are behind a
// build constraint and ten carry a platform suffix: a reader of
// `proctable_darwin.go` that ranged a BeadLabels would be invisible to a
// check run on this box alone, and the ONE thing this tree has learned twice
// about platform-conditional code is that the half nobody compiles is the
// half that rots (armtags_qa_test.go's arm 8, ranger-base-0a1jk; the
// cross-GOOS steps of `make land-check`, ranger-base-fuwuv). The file set per
// GOOS comes from `go/build`'s own `MatchFile`, so a `//go:build` line, a
// `// +build` line and a filename suffix are all read by the thing that
// defines them.
//
// The DEPENDENCIES are resolved from export data, not from source: one
// `go list -deps -export` per GOOS hands back a compiled export file for
// every package in the graph, and `importer.ForCompiler(fset, "gc", lookup)`
// reads them. That is what makes the darwin pass honest — a darwin file
// importing `golang.org/x/sys/unix` is checked against DARWIN's `unix`, not
// against this box's. A source importer would have had to resolve those from
// a `go/build` context this process cannot vary without mutating the global
// `build.Default`, which no parallel test may do.
//
// ─── the four arms ───────────────────────────────────────────────────────────
//
//	(a) a BeadLabels value ranged, indexed, sliced, converted, or passed or
//	    assigned into a `[]string` / `...string` slot, outside the file that
//	    DECLARES BeadLabels. Being a method receiver, or filling a BeadLabels
//	    slot, is allowed, and `len`/`cap` are allowed: they read no element.
//	(b) a `Route` COMPOSITE LITERAL outside that file. `[]Route{a, b}` is not
//	    one — its elements are already Routes — and that distinction is the
//	    arm's whole content: verifyafter.go builds exactly that slice today
//	    and must keep compiling.
//	(c) a struct field tagged `json:"labels"` whose type is not BeadLabels.
//	    This is the route by which a new reader would decode a bead's labels
//	    for itself and never touch the registry at all. The tag name is
//	    matched the way encoding/json MATCHES it — case-insensitively, after
//	    the options are cut off — because `json:"Labels"` decodes bd's
//	    `labels` just as well and a byte comparison would wave it through.
//	(d) a bd argv that SELECTS by label, built outside that file:
//	    `--label-any` anywhere, and bd's `--label`/`-l` on anything but a
//	    writing verb. The callee is TYPE-RESOLVED — a method on posse.Bd is
//	    bd's, and herdr.go's `--label` on `workspace create` is not, which is
//	    the false positive the ADR names by name.
//
// THE BOUNDARY FILE IS NEVER TYPED. It is `fset.Position(obj.Pos())` of the
// type object itself, so renaming or moving labelroute.go moves the boundary
// with it and a second copy of the file name cannot drift from the first.
// That is the same property ADR 0098 D4 asks of a door, one level down: no
// exemption table, because there is nothing to exempt.
//
// ─── MUTATION-CHECKED ────────────────────────────────────────────────────────
//
// Thirty-one mutations, every one planted in a TRACKED file, run, and the
// file restored from a byte-for-byte backup verified by SHA-256: one per arm
// reddening its own arm and no other; every remaining branch of arm (a)
// (indexed, sliced, converted, returned, appended, copied, declared,
// assigned, struct field, map value, slice element, a channel send and one
// through a DEFINED channel type, and through an ALIAS of the type); arm (c)
// over the tag encoding/json actually accepts (`json:"Labels"`, and
// `json:"labels,omitempty"`); six negatives that must red nothing —
// `len`/`cap` and a method receiver, filling a BeadLabels slot, a DEFINED
// type over `[]string`, a `json:"labels"` field that IS a BeadLabels, bd's
// own `-l` beside a writing verb, and herdr's `--label`; and three venue
// controls: a darwin-only file reporting under darwin alone, a linux-only
// file under linux alone, and cmd/posse under both. All 31 behaved as
// designed; the plants and the readings are in
// docs/notes.d/ranger-base-jwue1.md.
//
// ─── what it costs ───────────────────────────────────────────────────────────
//
// 1.197-1.220s warm over three runs, both platforms and all four venues
// (MEASURED 2026-12-28; docs/notes.d/ranger-base-jwue1.md has the box, the
// load and the cold reading). Inside `make treepins-check`, which takes no
// suite slot.
//
// The arms are SUBTESTS of one test rather than four tests, and that is a
// cost decision: parsing and type-checking both platforms is the whole price
// here, so five tests would either pay it five times or share it through a
// package-level memo — mutable package state held across parallel tests,
// which cmd/testparallel is right to stop and ask about and which costs a
// clearance row apiece. The parent loads, the arms read, and `parallelOK`
// gained nothing. A seat that wants one arm filters it:
// `-run 'TestQALabelRouteIsTheBoundary/linux/b_'`.
//
// ─── residuals, accepted and said out loud ───────────────────────────────────
//
//   - `BeadLabels.Display()` returns a string and a string can be searched.
//     ADR 0103 accepts this; no type check can follow output.
//   - labels decoded into a `map[string]any` are not a `json:"labels"` field
//     and arm (c) cannot see them.
//   - arm (d)'s `--label`/`-l` half reads the literals of ONE call and of the
//     slice variable it spreads, within the enclosing function. An argv
//     assembled across two functions, or one whose flag is a computed string,
//     is outside it — the `--label-any` half needs no such walk, which is why
//     labelAnySelector exists and why that spelling is the one the readers
//     use.
//   - `lrpWritingVerbs` is hand-kept, and it is the one hand-kept thing here.
//     It is FAIL-CLOSED, which is what makes that acceptable: a bd verb added
//     tomorrow that takes `-l` and is not in it REDS, so the list can only
//     cost somebody a deliberate row with a reason, never a silence.
//   - TEST files are not read, which D3 says in so many words and which is
//     deliberate rather than a gap: the 123 `Labels: []string{...}` literals
//     in internal/posse's tests are exactly what the named-slice decision was
//     made to keep compiling (ADR 0103 D1), so a test ranging a BeadLabels is
//     not the thing this pin is about.
//   - a routing site in another repository is outside this tree.

import (
	"fmt"
	"go/ast"
	"go/build"
	"go/importer"
	"go/parser"
	"go/token"
	"go/types"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// lrpSubjectDir is the package whose files are the subject — ADR 0103 D3
// names it, and it is the one path in this file that is typed rather than
// derived. Everything else about the venue set (which other packages import
// it, which files each of them compiles under which GOOS, and which FILE the
// two types are declared in) is read off the toolchain.
const lrpSubjectDir = "internal/posse"

// The two type names D3 is about. They are identifiers in posse's source, so
// a rename reds this pin loudly rather than silently emptying it — which is
// the honest failure for a name that IS the boundary.
const (
	lrpBeadLabelsName = "BeadLabels"
	lrpRouteName      = "Route"
	lrpBdName         = "Bd"
)

// lrpGOOS is the platform axis. It is this tree's cross-GOOS pair and not a
// `go tool dist list`: ci.yml's matrix runs ubuntu and macos legs and
// `make land-check` vets exactly these two, so a third here would be a
// platform nothing else in this repo compiles.
var lrpGOOS = []string{"linux", "darwin"}

// lrpLabelSelectFlags are the bd flags that READ a label back. `--label-any`
// is bd's set-OR filter and appears nowhere else in this tree, so arm (d)'s
// first half needs no call graph. `--label`/`--labels`/`-l` are the ones bd
// shares between its listing and its writing verbs, so they need the callee
// and the verb.
var lrpLabelSelectFlags = map[string]bool{"--label-any": true, "--label": true, "--labels": true, "-l": true}

// lrpWritingVerbs is the FAIL-CLOSED half of arm (d): a bd argv carrying
// `-l` is a finding unless the argv also names a verb that PUTS a label on a
// bead. Filing is not routing (labelroute.go's Route.String says so from the
// other end), so `bd create -l qa` is not this pin's business — but a bd verb
// added tomorrow that takes `-l` and is not in this set REDS, which is the
// direction a reader wants to be wrong in. Adding a row is then a decision
// somebody makes on purpose with a reason, not a silence.
var lrpWritingVerbs = map[string]bool{"create": true, "update": true}

// ─── the loader ──────────────────────────────────────────────────────────────

// lrpVenue is one package this pin type-checks: its import path, its
// repo-relative directory, the non-test files this GOOS compiles, and the
// result of checking them.
type lrpVenue struct {
	importPath string
	relDir     string
	files      []string // repo-relative, sorted
	asts       map[string]*ast.File
	fset       *token.FileSet
	info       *types.Info
	pkg        *types.Package
}

// lrpLoad is one GOOS's whole reading: the venues, and the two boundary
// files derived from the subject package's own type objects.
type lrpLoad struct {
	goos           string
	possePath      string
	subject        *lrpVenue
	venues         []*lrpVenue
	beadLabelsFile string
	routeFile      string
}

// lrpListed is one row of `go list`.
type lrpListed struct {
	importPath string
	export     string
	dir        string
	imports    []string
}

// lrpGoList runs ONE `go list` per GOOS over the whole module and its
// dependency graph: export data for the importer, directories for the file
// walk, and `.Imports` for the venue set. `-deps -export` is what compiles
// the dependencies for the target platform; on a warm build cache it is the
// cheap part of this pin and on a cold one it is a cross-compile, which is a
// cost `make land-check` already pays for the same two platforms.
func lrpGoList(goos, goBin string) ([]lrpListed, error) {
	const tmpl = "{{.ImportPath}}\t{{.Export}}\t{{.Dir}}\t{{join .Imports \" \"}}"
	cmd := exec.Command(goBin, "list", "-deps", "-export", "-f", tmpl, "./...")
	cmd.Env = append(os.Environ(), "GOOS="+goos)
	out, err := cmd.Output()
	if err != nil {
		stderr := ""
		if ee, ok := err.(*exec.ExitError); ok {
			stderr = strings.TrimSpace(string(ee.Stderr))
		}
		return nil, fmt.Errorf("go list -deps -export: %v: %s", err, stderr)
	}
	var rows []lrpListed
	for _, line := range strings.Split(strings.TrimRight(string(out), "\n"), "\n") {
		if line == "" {
			continue
		}
		f := strings.SplitN(line, "\t", 4)
		if len(f) != 4 {
			return nil, fmt.Errorf("go list row %q does not have the four fields this template asks for", line)
		}
		r := lrpListed{importPath: f[0], export: f[1], dir: f[2]}
		if s := strings.TrimSpace(f[3]); s != "" {
			r.imports = strings.Fields(s)
		}
		rows = append(rows, r)
	}
	return rows, nil
}

// lrpMatchedFiles is the non-test Go files of one directory that THIS GOOS
// compiles, asked of go/build's own matcher so that a `//go:build` line, a
// legacy `// +build` line and a `_darwin.go` filename suffix are all read by
// the thing that defines them. The directory is walked by a relative path,
// which is also what puts this pin in internal/treepins' derived tree-wide
// class (treewidedoor_qa_test.go).
func lrpMatchedFiles(ctxt *build.Context, relDir string) ([]string, error) {
	ents, err := os.ReadDir(relDir)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range ents {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		ok, err := ctxt.MatchFile(relDir, name)
		if err != nil {
			return nil, fmt.Errorf("MatchFile %s: %w", filepath.Join(relDir, name), err)
		}
		if ok {
			out = append(out, filepath.Join(relDir, name))
		}
	}
	sort.Strings(out)
	return out, nil
}

func lrpBuild(goos, goBin string) (*lrpLoad, error) {
	root, err := repoRoot()
	if err != nil {
		return nil, err
	}
	rows, err := lrpGoList(goos, goBin)
	if err != nil {
		return nil, err
	}
	exportOf := make(map[string]string, len(rows))
	local := map[string]lrpListed{} // import path -> row, module-local only
	for _, r := range rows {
		if r.export != "" {
			exportOf[r.importPath] = r.export
		}
		if rel, ok := lrpRelTo(root, r.dir); ok {
			r.dir = rel
			local[r.importPath] = r
		}
	}
	var possePath string
	for p, r := range local {
		if r.dir == lrpSubjectDir {
			possePath = p
		}
	}
	if possePath == "" {
		return nil, fmt.Errorf("no module package has directory %s — this pin's whole subject is missing", lrpSubjectDir)
	}

	ctxt := build.Default
	ctxt.GOOS = goos
	ctxt.CgoEnabled = true

	// The venue set: the subject, then every OTHER module-local package whose
	// non-test imports name it. Derived, in sorted order, and never typed.
	paths := []string{possePath}
	var others []string
	for p, r := range local {
		if p == possePath {
			continue
		}
		for _, imp := range r.imports {
			if imp == possePath {
				others = append(others, p)
				break
			}
		}
	}
	sort.Strings(others)
	paths = append(paths, others...)

	l := &lrpLoad{goos: goos, possePath: possePath}
	for _, p := range paths {
		files, err := lrpMatchedFiles(&ctxt, local[p].dir)
		if err != nil {
			return nil, err
		}
		if len(files) == 0 {
			// A package with no files under this GOOS compiles nothing here
			// and can hold no reader. Not an error: it is an honest answer
			// about this platform.
			continue
		}
		v := &lrpVenue{importPath: p, relDir: local[p].dir, files: files}
		if err := lrpTypeCheck(v, goos, exportOf); err != nil {
			return nil, err
		}
		l.venues = append(l.venues, v)
		if p == possePath {
			l.subject = v
		}
	}
	if l.subject == nil {
		return nil, fmt.Errorf("%s compiled no files under GOOS=%s", lrpSubjectDir, goos)
	}
	if l.beadLabelsFile, err = lrpDeclFile(l.subject, lrpBeadLabelsName); err != nil {
		return nil, err
	}
	if l.routeFile, err = lrpDeclFile(l.subject, lrpRouteName); err != nil {
		return nil, err
	}
	return l, nil
}

// lrpRelTo answers whether dir is inside the repo, and where.
func lrpRelTo(root, dir string) (string, bool) {
	if dir == "" {
		return "", false
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", false
	}
	if rel == "." {
		return ".", true
	}
	return rel, true
}

// lrpTypeCheck is the real thing: parse this venue's files and run go/types
// over them with the dependencies resolved from export data. A type error is
// FATAL rather than collected-and-ignored, because every arm below reads
// `info.Types` and a check that failed quietly is an arm that reports
// nothing.
func lrpTypeCheck(v *lrpVenue, goos string, exportOf map[string]string) error {
	v.fset = token.NewFileSet()
	v.asts = make(map[string]*ast.File, len(v.files))
	files := make([]*ast.File, 0, len(v.files))
	for _, rel := range v.files {
		f, err := parser.ParseFile(v.fset, rel, nil, parser.SkipObjectResolution)
		if err != nil {
			return fmt.Errorf("parse %s (GOOS=%s): %w", rel, goos, err)
		}
		files = append(files, f)
		v.asts[rel] = f
	}
	v.info = &types.Info{
		Types:      map[ast.Expr]types.TypeAndValue{},
		Defs:       map[*ast.Ident]types.Object{},
		Uses:       map[*ast.Ident]types.Object{},
		Selections: map[*ast.SelectorExpr]*types.Selection{},
	}
	var errs []string
	conf := types.Config{
		Sizes: types.SizesFor("gc", runtime.GOARCH),
		Importer: importer.ForCompiler(v.fset, "gc", func(path string) (io.ReadCloser, error) {
			p, ok := exportOf[path]
			if !ok || p == "" {
				return nil, fmt.Errorf("no export data for %q under GOOS=%s", path, goos)
			}
			return os.Open(p)
		}),
		Error: func(err error) {
			if len(errs) < 20 {
				errs = append(errs, err.Error())
			}
		},
	}
	pkg, err := conf.Check(v.importPath, v.fset, files, v.info)
	if len(errs) > 0 {
		return fmt.Errorf("type-checking %s under GOOS=%s reported %d error(s), so no arm of this pin can read it:\n\t%s",
			v.importPath, goos, len(errs), strings.Join(errs, "\n\t"))
	}
	if err != nil {
		return fmt.Errorf("type-check %s under GOOS=%s: %w", v.importPath, goos, err)
	}
	v.pkg = pkg
	return nil
}

// lrpDeclFile is where the boundary comes from: the POSITION of the type
// object, never a file name typed into this pin. Move labelroute.go and the
// boundary moves with it.
func lrpDeclFile(v *lrpVenue, name string) (string, error) {
	obj := v.pkg.Scope().Lookup(name)
	if obj == nil {
		return "", fmt.Errorf("package %s declares no %s: ADR 0103's boundary type is gone, and every arm of this pin would read an empty tree", v.importPath, name)
	}
	tn, ok := obj.(*types.TypeName)
	if !ok {
		return "", fmt.Errorf("%s.%s is a %T and not a type", v.importPath, name, obj)
	}
	pos := v.fset.Position(tn.Pos())
	if pos.Filename == "" {
		return "", fmt.Errorf("%s.%s has no position, so this pin has no boundary to derive", v.importPath, name)
	}
	return filepath.ToSlash(pos.Filename), nil
}

// ─── shared predicates ───────────────────────────────────────────────────────

// Unaliased on the way in, here and in lrpPlainStringSlice. `types.Unalias`
// and not `Underlying`: an ALIAS (`type L = BeadLabels`) is the same type
// under another spelling and must answer the same, while a DEFINED type over
// the same underlying slice is a different type and must not — which is the
// whole of what arm (a) is about. Go 1.22 made aliases materialize as
// *types.Alias, so without this a future `type L = BeadLabels` would be a
// spelling this pin reads as "not BeadLabels" and waves through.
func lrpNamed(tp types.Type, pkgPath, name string) bool {
	n, ok := types.Unalias(tp).(*types.Named)
	if !ok {
		return false
	}
	o := n.Obj()
	return o != nil && o.Pkg() != nil && o.Pkg().Path() == pkgPath && o.Name() == name
}

// Identity by (package path, name) and NOT by pointer, deliberately: the
// subject package is checked from source and its importers are checked
// against its EXPORT DATA, so the two readings hold different *types.Named
// for the same declaration. A pointer comparison would silently answer false
// for every venue but the first.
func (l *lrpLoad) isBeadLabels(tp types.Type) bool {
	return tp != nil && lrpNamed(tp, l.possePath, lrpBeadLabelsName)
}

func (l *lrpLoad) isRoute(tp types.Type) bool {
	return tp != nil && lrpNamed(tp, l.possePath, lrpRouteName)
}

// lrpPlainStringSlice is `[]string` and nothing that merely has it
// underneath: the whole point of arm (a) is that BeadLabels is ASSIGNABLE to
// this and must not be assigned to it, so the test is on the type itself and
// never on Underlying().
func lrpPlainStringSlice(tp types.Type) bool {
	if tp == nil {
		return false
	}
	s, ok := types.Unalias(tp).(*types.Slice)
	if !ok {
		return false
	}
	b, ok := types.Unalias(s.Elem()).(*types.Basic)
	return ok && b.Kind() == types.String
}

// ─── the scanner ─────────────────────────────────────────────────────────────

// lrpFinding carries the ARM it belongs to as a letter, and the clause
// citation in its sentence is rendered FROM that letter rather than typed
// beside it. One enumeration of the four arms, so the bucket a finding lands
// in and the clause its message cites cannot disagree — a finding filed under
// (a) whose prose says D3(c) would be a pin lying about its own design.
type lrpFinding struct {
	arm  byte
	pos  token.Position
	what string
}

func (f lrpFinding) String() string {
	return fmt.Sprintf("%s: %s (ADR 0103 D3(%c))", f.pos, f.what, f.arm)
}

// lrpScan walks one venue carrying the two things a context-sensitive arm
// needs and the AST does not give you: the signature of the enclosing
// function (for `return`) and its body (for arm (d)'s one-function argv
// walk).
type lrpScan struct {
	l     *lrpLoad
	v     *lrpVenue
	file  string
	found []lrpFinding
	// counters, for the non-vacuity control
	beadLabelsExprs int
	routeLits       int
	bdCalls         int
	labelAnyLits    int
	jsonLabelFields int
}

func (s *lrpScan) report(arm byte, p token.Pos, format string, a ...any) {
	s.found = append(s.found, lrpFinding{arm: arm, pos: s.v.fset.Position(p), what: fmt.Sprintf(format, a...)})
}

func (s *lrpScan) typeOf(e ast.Expr) types.Type { return s.v.info.TypeOf(e) }

type lrpVisitor struct {
	s    *lrpScan
	sig  *types.Signature
	body *ast.BlockStmt
}

func (v lrpVisitor) Visit(n ast.Node) ast.Visitor {
	if n == nil {
		return nil
	}
	switch x := n.(type) {
	case *ast.FuncDecl:
		next := v
		if obj, ok := v.s.v.info.Defs[x.Name]; ok && obj != nil {
			if sig, ok := obj.Type().(*types.Signature); ok {
				next.sig = sig
			}
		}
		next.body = x.Body
		v.s.node(x, v.sig, v.body)
		return next
	case *ast.FuncLit:
		next := v
		if sig, ok := v.s.typeOf(x).(*types.Signature); ok {
			next.sig = sig
		}
		next.body = x.Body
		v.s.node(x, v.sig, v.body)
		return next
	}
	v.s.node(n, v.sig, v.body)
	return v
}

// node is every arm's per-node work, in one walk. The arms are kept in one
// pass rather than four because the expensive half — parsing and
// type-checking — is already shared, and four walks over the same AST would
// be four places to forget a node kind.
func (s *lrpScan) node(n ast.Node, sig *types.Signature, body *ast.BlockStmt) {
	// Arm (a) bookkeeping: count every BeadLabels-typed expression we see at
	// all, anywhere, so the control below can tell "no findings" from "the
	// type information never resolved".
	if e, ok := n.(ast.Expr); ok && s.l.isBeadLabels(s.typeOf(e)) {
		s.beadLabelsExprs++
	}
	switch x := n.(type) {
	case *ast.RangeStmt:
		s.armAReceiverless(x.X, "ranged")
	case *ast.IndexExpr:
		s.armAReceiverless(x.X, "indexed")
	case *ast.SliceExpr:
		s.armAReceiverless(x.X, "sliced")
	case *ast.SendStmt:
		// Underlying(), unlike everywhere else in this file: a DEFINED
		// channel type (`type C chan []string`) still sends `[]string`
		// elements, so the channel is the one place where "has it
		// underneath" is the right question. What must not be read through
		// Underlying is BeadLabels itself, which is the whole arm.
		if ct := s.typeOf(x.Chan); ct != nil {
			if ch, ok := ct.Underlying().(*types.Chan); ok && lrpPlainStringSlice(ch.Elem()) && s.l.isBeadLabels(s.typeOf(x.Value)) {
				s.armA(x.Value.Pos(), "sent into a channel of []string")
			}
		}
	case *ast.AssignStmt:
		if len(x.Lhs) == len(x.Rhs) {
			for i, rhs := range x.Rhs {
				if s.l.isBeadLabels(s.typeOf(rhs)) && lrpPlainStringSlice(s.typeOf(x.Lhs[i])) {
					s.armA(rhs.Pos(), "assigned to a []string")
				}
			}
		}
	case *ast.ValueSpec:
		if x.Type != nil && lrpPlainStringSlice(s.typeOf(x.Type)) {
			for _, val := range x.Values {
				if s.l.isBeadLabels(s.typeOf(val)) {
					s.armA(val.Pos(), "declared into a []string variable")
				}
			}
		}
	case *ast.ReturnStmt:
		if sig != nil && sig.Results().Len() == len(x.Results) {
			for i, r := range x.Results {
				if s.l.isBeadLabels(s.typeOf(r)) && lrpPlainStringSlice(sig.Results().At(i).Type()) {
					s.armA(r.Pos(), "returned as a []string result")
				}
			}
		}
	case *ast.CompositeLit:
		s.compositeLit(x)
	case *ast.CallExpr:
		s.call(x, body)
	}
}

// armAReceiverless is the three element-reading forms. They are one helper
// because the finding is the same sentence in each: a BeadLabels whose
// ELEMENTS are read outside the file that declares it is a reader that did
// not go through the registry.
func (s *lrpScan) armAReceiverless(x ast.Expr, verb string) {
	if s.l.isBeadLabels(s.typeOf(x)) {
		s.armA(x.Pos(), "a BeadLabels is %s here", verb)
	}
}

func (s *lrpScan) armA(p token.Pos, format string, a ...any) {
	if s.file == s.l.beadLabelsFile {
		return
	}
	s.report('a', p, "%s — outside %s, a bead's labels are read only through BeadLabels' methods",
		fmt.Sprintf(format, a...), s.l.beadLabelsFile)
}

func (s *lrpScan) compositeLit(cl *ast.CompositeLit) {
	// Arm (b): a Route composite literal. `[]Route{a, b}` is NOT one — the
	// literal's own type is the slice, and its elements are already Routes.
	// An elided element literal (`[]Route{{...}}`) IS one, and go/types
	// records its type, which is why this reads info.Types and not cl.Type.
	if t := s.typeOf(cl); s.l.isRoute(t) {
		s.routeLits++
		if s.file != s.l.routeFile {
			s.report('b', cl.Lbrace, "a Route is built by composite literal here — outside %s a Route comes only from a registered arm, "+
				"and a Route nobody registered is a label the freeze refusal cannot see", s.l.routeFile)
		}
	}
	// Arm (a), continued: a BeadLabels filling a []string slot inside a
	// literal — a slice element, a map value or key, a struct field.
	lt := s.typeOf(cl)
	if lt == nil {
		return
	}
	switch u := lt.Underlying().(type) {
	case *types.Slice:
		s.litElems(cl.Elts, func(int) types.Type { return u.Elem() }, "a []string element")
	case *types.Array:
		s.litElems(cl.Elts, func(int) types.Type { return u.Elem() }, "a []string element")
	case *types.Map:
		for _, el := range cl.Elts {
			kv, ok := el.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			if lrpPlainStringSlice(u.Key()) && s.l.isBeadLabels(s.typeOf(kv.Key)) {
				s.armA(kv.Key.Pos(), "used as a []string map key")
			}
			if lrpPlainStringSlice(u.Elem()) && s.l.isBeadLabels(s.typeOf(kv.Value)) {
				s.armA(kv.Value.Pos(), "used as a []string map value")
			}
		}
	case *types.Struct:
		s.structLit(cl, u)
	}
}

func (s *lrpScan) litElems(elts []ast.Expr, elem func(int) types.Type, what string) {
	for i, el := range elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			el = kv.Value
		}
		if lrpPlainStringSlice(elem(i)) && s.l.isBeadLabels(s.typeOf(el)) {
			s.armA(el.Pos(), "used as %s", what)
		}
	}
}

func (s *lrpScan) structLit(cl *ast.CompositeLit, st *types.Struct) {
	byName := map[string]types.Type{}
	for i := 0; i < st.NumFields(); i++ {
		byName[st.Field(i).Name()] = st.Field(i).Type()
	}
	for i, el := range cl.Elts {
		var ft types.Type
		val := el
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			if id, ok := kv.Key.(*ast.Ident); ok {
				ft = byName[id.Name]
			}
			val = kv.Value
		} else if i < st.NumFields() {
			ft = st.Field(i).Type()
		}
		if ft != nil && lrpPlainStringSlice(ft) && s.l.isBeadLabels(s.typeOf(val)) {
			s.armA(val.Pos(), "used as a []string struct field")
		}
	}
}

func (s *lrpScan) call(call *ast.CallExpr, body *ast.BlockStmt) {
	// A CONVERSION: `[]string(bl)` reads every element and hands the result
	// to anything. Converting INTO BeadLabels is how a decoder or a test
	// fills one and is allowed.
	if tv, ok := s.v.info.Types[call.Fun]; ok && tv.IsType() {
		if len(call.Args) == 1 && s.l.isBeadLabels(s.typeOf(call.Args[0])) && !s.l.isBeadLabels(tv.Type) {
			s.armA(call.Args[0].Pos(), "converted to %s", tv.Type)
		}
		return
	}
	if id, ok := call.Fun.(*ast.Ident); ok {
		if _, isBuiltin := s.v.info.Uses[id].(*types.Builtin); isBuiltin {
			s.builtin(id.Name, call)
			return
		}
	}
	sig, _ := s.typeOf(call.Fun).(*types.Signature)
	if sig == nil {
		return
	}
	s.argsIntoStringSlots(call, sig)
	s.armD(call, body)
}

// builtin: `len` and `cap` read no element and are allowed by D3(a) in so
// many words. `append` and `copy` DO read elements, and appending a
// BeadLabels into a plain []string is exactly the escape this arm is for.
func (s *lrpScan) builtin(name string, call *ast.CallExpr) {
	switch name {
	case "append":
		if len(call.Args) == 0 || !lrpPlainStringSlice(s.typeOf(call.Args[0])) {
			return
		}
		for _, a := range call.Args[1:] {
			if s.l.isBeadLabels(s.typeOf(a)) {
				s.armA(a.Pos(), "appended into a []string")
			}
		}
	case "copy":
		if len(call.Args) == 2 && lrpPlainStringSlice(s.typeOf(call.Args[0])) && s.l.isBeadLabels(s.typeOf(call.Args[1])) {
			s.armA(call.Args[1].Pos(), "copied out of a BeadLabels into a []string")
		}
	}
}

func (s *lrpScan) argsIntoStringSlots(call *ast.CallExpr, sig *types.Signature) {
	params := sig.Params()
	if params.Len() == 0 {
		return
	}
	for i, arg := range call.Args {
		if !s.l.isBeadLabels(s.typeOf(arg)) {
			continue
		}
		var pt types.Type
		switch {
		case sig.Variadic() && i >= params.Len()-1:
			last := params.At(params.Len() - 1).Type()
			if call.Ellipsis.IsValid() {
				pt = last
			} else if sl, ok := last.(*types.Slice); ok {
				pt = sl.Elem()
			}
		case i < params.Len():
			pt = params.At(i).Type()
		}
		if pt != nil && lrpPlainStringSlice(pt) {
			s.armA(arg.Pos(), "passed into a []string parameter")
		}
	}
}

// ─── arm (d) ─────────────────────────────────────────────────────────────────

// armD is the label-selecting argv. The callee is TYPE-RESOLVED, which is
// the whole of what keeps herdr.go's `workspace create --label` out of it:
// that call's receiver is herdr's backend and not posse.Bd, so this never
// looks at its arguments at all.
func (s *lrpScan) armD(call *ast.CallExpr, body *ast.BlockStmt) {
	if !s.calleeIsBd(call) {
		return
	}
	s.bdCalls++
	argv := s.argvLiterals(call, body)
	if argv == nil {
		return
	}
	writing := false
	for _, a := range argv {
		if lrpWritingVerbs[a] {
			writing = true
		}
	}
	for _, a := range argv {
		if !lrpLabelSelectFlags[a] {
			continue
		}
		if a != "--label-any" && writing {
			// `bd create -l qa` PUTS a label on a bead. Filing is not
			// routing, which is the same line Route.String draws.
			continue
		}
		if s.file == s.l.routeFile {
			continue
		}
		s.report('d', call.Lparen, "a bd argv carrying %q is built here — a label posse reads BACK off the store is a Route, "+
			"and the one argv that selects by label is built in %s", a, s.l.routeFile)
	}
}

// calleeIsBd resolves the callee and asks whether its receiver is posse.Bd.
// Every bd invocation in this tree goes through a method on that type
// (Bd.run, Bd.runOnce, Bd.listIssues and the verbs above them), so the
// receiver IS the discriminator and no name list is needed.
func (s *lrpScan) calleeIsBd(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	fn, ok := s.v.info.Uses[sel.Sel].(*types.Func)
	if !ok {
		return false
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return false
	}
	rt := sig.Recv().Type()
	if p, ok := rt.(*types.Pointer); ok {
		rt = p.Elem()
	}
	return lrpNamed(rt, s.l.possePath, lrpBdName)
}

// argvLiterals is the string literals this call hands bd: the ones written
// at the call, the ones inside a composite literal passed to it, the ones
// inside a nested call's own arguments (bdArgs(actor, "update", id)), and —
// for a spread variable — the ones contributed to that variable anywhere in
// the SAME function body. That last hop is what lets the pin read
// `args := []string{"create", ...}; args = append(args, "-l", ...)` as one
// argv, which is the shape Bd.Create actually has.
func (s *lrpScan) argvLiterals(call *ast.CallExpr, body *ast.BlockStmt) []string {
	var out []string
	add := func(v string) { out = append(out, v) }
	for _, arg := range call.Args {
		s.collectLiterals(arg, body, add, 0)
	}
	return out
}

func (s *lrpScan) collectLiterals(e ast.Expr, body *ast.BlockStmt, add func(string), depth int) {
	if depth > 3 || e == nil {
		return
	}
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind == token.STRING {
			if v, err := strconv.Unquote(x.Value); err == nil {
				add(v)
			}
		}
	case *ast.CompositeLit:
		for _, el := range x.Elts {
			s.collectLiterals(el, body, add, depth+1)
		}
	case *ast.CallExpr:
		for _, a := range x.Args {
			s.collectLiterals(a, body, add, depth+1)
		}
	case *ast.Ident:
		obj := s.v.info.Uses[x]
		if obj == nil || body == nil {
			return
		}
		ast.Inspect(body, func(n ast.Node) bool {
			switch st := n.(type) {
			case *ast.AssignStmt:
				for i, lhs := range st.Lhs {
					if !s.identIs(lhs, obj) || i >= len(st.Rhs) {
						continue
					}
					s.collectLiterals(st.Rhs[i], nil, add, depth+1)
				}
			case *ast.ValueSpec:
				for i, name := range st.Names {
					if s.v.info.Defs[name] == obj && i < len(st.Values) {
						s.collectLiterals(st.Values[i], nil, add, depth+1)
					}
				}
			}
			return true
		})
	}
}

func (s *lrpScan) identIs(e ast.Expr, obj types.Object) bool {
	id, ok := e.(*ast.Ident)
	if !ok {
		return false
	}
	return s.v.info.Uses[id] == obj || s.v.info.Defs[id] == obj
}

// ─── the whole-tree scan, shared by the arms ─────────────────────────────────

// lrpScanAll walks every file of every venue under one GOOS and returns one
// scan per file, so each arm below can filter the findings it owns. The
// walk is done once per (GOOS, file) and the findings are tagged, rather
// than four walks with four chances to disagree about which nodes exist.
type lrpResult struct {
	findingsA []lrpFinding
	findingsB []lrpFinding
	findingsC []lrpFinding
	findingsD []lrpFinding
	scans     []*lrpScan
}

func (l *lrpLoad) scanAll() *lrpResult {
	r := &lrpResult{}
	for _, v := range l.venues {
		for _, rel := range v.files {
			s := &lrpScan{l: l, v: v, file: filepath.ToSlash(rel)}
			ast.Walk(lrpVisitor{s: s}, v.asts[rel])
			s.armC(v.asts[rel])
			s.armDLabelAnyLiterals(v.asts[rel])
			r.scans = append(r.scans, s)
		}
	}
	// Bucketed by the letter the report site set, which is also the letter
	// the message renders its clause citation from (lrpFinding) — so a
	// finding cannot be filed under one arm while its sentence names
	// another.
	for _, s := range r.scans {
		for _, f := range s.found {
			switch f.arm {
			case 'a':
				r.findingsA = append(r.findingsA, f)
			case 'b':
				r.findingsB = append(r.findingsB, f)
			case 'c':
				r.findingsC = append(r.findingsC, f)
			case 'd':
				r.findingsD = append(r.findingsD, f)
			}
		}
	}
	return r
}

// armC is the json tag arm. It is the ONE arm with no boundary file: the two
// fields it holds live in beads.go, and a third one added anywhere — in any
// venue, labelroute.go included — is a new decoder for a bead's labels.
func (s *lrpScan) armC(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		st, ok := n.(*ast.StructType)
		if !ok || st.Fields == nil {
			return true
		}
		for _, fl := range st.Fields.List {
			if fl.Tag == nil {
				continue
			}
			raw, err := strconv.Unquote(fl.Tag.Value)
			if err != nil {
				continue
			}
			name, _, _ := strings.Cut(reflect.StructTag(raw).Get("json"), ",")
			// EqualFold, because that is what DECODES. encoding/json prefers
			// an exact tag match and then falls back to a case-insensitive
			// one, so `json:"Labels"` on a []string field decodes bd's
			// `labels` exactly as `json:"labels"` does — a reader that this
			// arm would wave through if it compared bytes. The comma split
			// is the options half of the same reading: `labels,omitempty`
			// names the field `labels`.
			if !strings.EqualFold(name, "labels") {
				continue
			}
			s.jsonLabelFields++
			if ft := s.typeOf(fl.Type); !s.l.isBeadLabels(ft) {
				s.report('c', fl.Pos(), "a struct field tagged `json:%q` has type %s and not %s — decoding a bead's labels into "+
					"anything else is a reader that never meets the registry", name, ft, lrpBeadLabelsName)
			}
		}
		return true
	})
}

// armDLabelAnyLiterals is arm (d)'s first half, and it needs no call graph at
// all: `--label-any` is bd's set filter and this tree spells it in exactly
// one place on purpose (labelAnySelector). A literal of it anywhere else IS
// the finding.
func (s *lrpScan) armDLabelAnyLiterals(f *ast.File) {
	ast.Inspect(f, func(n ast.Node) bool {
		bl, ok := n.(*ast.BasicLit)
		if !ok || bl.Kind != token.STRING {
			return true
		}
		v, err := strconv.Unquote(bl.Value)
		if err != nil || v != "--label-any" {
			return true
		}
		s.labelAnyLits++
		if s.file != s.l.routeFile {
			s.report('d', bl.Pos(), "the bd label selector %q is spelled here — the one argv that reads a label back off the store is "+
				"built in %s, where the Routes it names come from", v, s.l.routeFile)
		}
		return true
	})
}

// ─── the arms, as subtests of one test ───────────────────────────────────────

// TestQALabelRouteIsTheBoundary is ADR 0103 D3: four arms and the control
// that keeps them from passing vacuously.
//
// ONE test with subtests, and not five tests, for a reason worth stating
// because the obvious shape is five. Parsing and type-checking both
// platforms is the whole cost of this pin — 1.3s against microseconds for
// every arm that reads the result — so five tests would either do the work
// five times or share it through a package-level memo. A memo is mutable
// package state held across parallel tests, which is a thing
// cmd/testparallel is right to stop and ask about and which costs a
// clearance row apiece (ranger-base-a3ntx's acReCache rows are what that
// shape looks like when it is justified). Here nothing needs justifying:
// the parent loads, the arms read, there is no shared mutable state in the
// package at all, and the work is done once. A seat that wants one arm
// still filters it — `-run 'TestQALabelRouteIsTheBoundary/linux/b_'`.
func TestQALabelRouteIsTheBoundary(t *testing.T) {
	t.Parallel()
	goBin := armGoTool(t)
	for _, goos := range lrpGOOS {
		l, err := lrpBuild(goos, goBin)
		if err != nil {
			t.Fatalf("GOOS=%s: %v", goos, err)
		}
		r := l.scanAll()
		for _, arm := range []struct {
			name  string
			found []lrpFinding
		}{
			{"a_BeadLabels_is_read_only_through_its_methods", r.findingsA},
			{"b_a_Route_is_built_only_by_a_registered_arm", r.findingsB},
			{"c_every_json_labels_field_decodes_into_BeadLabels", r.findingsC},
			{"d_the_bd_label_selecting_argv_is_built_where_the_Routes_are", r.findingsD},
		} {
			t.Run(goos+"/"+arm.name, func(t *testing.T) {
				if len(arm.found) == 0 {
					return
				}
				lines := make([]string, 0, len(arm.found))
				for _, f := range arm.found {
					lines = append(lines, "\t"+f.String())
				}
				sort.Strings(lines)
				t.Errorf("GOOS=%s, ADR 0103 D3(%s): %d finding(s)\n%s",
					goos, arm.name[:1], len(arm.found), strings.Join(lines, "\n"))
			})
		}
		t.Run(goos+"/the_census_can_still_say_no", func(t *testing.T) { lrpControl(t, goos, l, r) })
	}
}

// lrpControl is the half of this file that stops a green run from meaning
// nothing.
//
// Every arm reports by EXCEPTION, so each of them passes vacuously if the
// venue set is empty, if the GOOS axis collapses onto this box, if the type
// information never resolved, or if the boundary file came back as something
// no file is. Each row below is a thing the reading must have SEEN, derived
// from the tree rather than counted into this pin: a lower bound, never an
// exact number, because an exact one is a line every unrelated landing has to
// come back and edit.
func lrpControl(t *testing.T, goos string, l *lrpLoad, r *lrpResult) {
	t.Helper()
	{
		// 1. The venue set is the subject plus its importers, and there is
		//    more than one — if `go list`'s `.Imports` stopped answering,
		//    every arm would silently become "internal/posse only".
		if len(l.venues) < 2 {
			t.Errorf("GOOS=%s: %d venue(s) — the subject package plus every non-test package importing it is at least two, "+
				"so the importer half of D3's venue set is reading nothing", goos, len(l.venues))
		}
		if l.subject == nil || len(l.subject.files) < 100 {
			t.Errorf("GOOS=%s: the subject package compiled %d file(s); internal/posse is the largest package in this tree and "+
				"a file set that small means MatchFile answered no to almost everything", goos, len(l.subject.files))
		}

		// 2. The platform axis is real: this GOOS compiles a file whose name
		//    carries its own suffix and none carrying the other's. Without
		//    this, both passes could be reading this box's file set and the
		//    darwin-only readers would be checked by nothing — which is the
		//    exact decay armtags' arm 8 was written for.
		for _, other := range lrpGOOS {
			want := other == goos
			got := false
			for _, f := range l.subject.files {
				if strings.HasSuffix(f, "_"+other+".go") {
					got = true
					break
				}
			}
			if got != want {
				t.Errorf("GOOS=%s: subject file set %s a `_%s.go` file (want %v) — the GOOS axis is not varying the file set, "+
					"so one of the two passes is reading the other's tree", goos, map[bool]string{true: "contains", false: "contains no"}[got], other, want)
			}
		}

		// 3. The boundary files are real tracked files, and the two types
		//    are declared in the same one — ADR 0103 says "that file" of
		//    arms (b) and (d) meaning the file arm (a) derives, and if they
		//    ever part this pin is drawing two boundaries while its prose
		//    claims one.
		for _, p := range []string{l.beadLabelsFile, l.routeFile} {
			if _, err := os.Stat(p); err != nil {
				t.Errorf("GOOS=%s: derived boundary file %q does not exist: %v", goos, p, err)
			}
		}
		if l.beadLabelsFile != l.routeFile {
			t.Errorf("GOOS=%s: %s is declared in %s and %s in %s — ADR 0103 D3 draws one boundary and this pin would be drawing two",
				goos, lrpBeadLabelsName, l.beadLabelsFile, lrpRouteName, l.routeFile)
		}

		// 4. The readings each arm depends on happened at all.
		var beadLabelsExprs, routeLits, bdCalls, labelAnyLits, jsonFields int
		for _, s := range r.scans {
			beadLabelsExprs += s.beadLabelsExprs
			routeLits += s.routeLits
			bdCalls += s.bdCalls
			labelAnyLits += s.labelAnyLits
			jsonFields += s.jsonLabelFields
		}
		for _, row := range []struct {
			n    int
			min  int
			what string
		}{
			{beadLabelsExprs, 1, "expression of type BeadLabels (arm (a) resolves no types)"},
			{routeLits, 1, "Route composite literal (arm (b) would not see a planted one either)"},
			{bdCalls, 1, "call whose receiver is posse.Bd (arm (d)'s callee resolution is answering no to everything)"},
			{labelAnyLits, 1, "`--label-any` literal (arm (d)'s first half is reading no string literals)"},
			{jsonFields, 2, "struct field tagged `json:\"labels\"` (arm (c) is reading no tags; ADR 0103 D1 names two)"},
		} {
			if row.n < row.min {
				t.Errorf("GOOS=%s: the scan found %d %s — want at least %d", goos, row.n, row.what, row.min)
			}
		}
	}
}
