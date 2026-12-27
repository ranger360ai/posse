package treepins

// QA pin for ranger-base-gmovs: every `git bundle create` argv the shipped
// tree types is memory-bounded.
//
// THE DEFECT, MEASURED and not inferred. 2026-12-27 17:30Z the dispatch
// loop's daily backup ran `bundle create --all` over the queue repo and its
// pack-objects child reached 7.8 GB RSS. Beside two crew suites at ~6.5 GB
// each, available memory on a 27 GB box fell to 0.3-0.7 GB, zram took 12 GB
// of swap, and the runtime reaped background shells for memory pressure twice
// that day. pack-objects deltifies inside `pack.window` (default 10) inflated
// objects per thread, `pack.threads` of them at once (default: one per core,
// 16 here), and `pack.windowMemory` — the only cap on a window — defaults to
// 0, meaning none. The queue repo's objects are a ~40 MB JSONL's successive
// whole versions, so the ceiling was set by the blobs: 16 x 10 x ~17 MB.
//
// WHY A PIN AND NOT THE COMMENT THAT IS ALREADY THERE. The bound is two `-c`
// options on one argv. Dropping them changes no signature, breaks no build,
// reds no test and produces a byte-identical bundle — MEASURED the same day
// over the repacked store, where bounded and unbounded both peaked at 121 MB
// in under a second and `cmp` found the two bundles identical. The whole
// failure mode is a cost that lands on OTHER processes, months later, the
// first time this verb meets an object store nobody has packed. There is no
// run in which its absence is visible, which is what a census is for.
//
// THE RULE IS OVER THE ARGV, derived and not listed: a statement that spells
// both "bundle" and "create" is building this verb's argv, and it must reach
// gitArchivePackBounds. "create" is what separates an argv from a reading of
// one — githang.go's own `gitVerb(args) == "bundle"` is the deadline table
// asking which verb this is, and it names no subcommand, so the rule passes
// over it with no exemption written anywhere. A second bundle call site added
// tomorrow is censused without anyone remembering this file.
//
// ARM 2 reads the helper's own source. A bound naming one key is not a bound:
// windowMemory is PER THREAD, so 256m against an unpinned thread count is
// 4 GB on this box and 32 GB on a 128-core one. The pair is the budget, and
// the arm exists because dropping the thread half is the plausible edit — it
// looks like a performance win and leaves a bound-looking bound behind.
//
// SCOPE, stated. The unit is the INNERMOST enclosing statement, so an argv
// assembled across statements with the bounds call in neither is invisible
// here; backup.go's shape puts both in one assignment, which is what makes
// the statement the right unit. Grading the enclosing function instead would
// pass the moment the bounds call appeared anywhere near it. And it judges
// the shipped tree only: a fixture that bundles a three-commit scratch repo
// is the suite's business, and several deliberately do.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

// apbBoundsHelper is the one door, and the name the census looks for.
const apbBoundsHelper = "gitArchivePackBounds"

// apbSite is one `bundle create` argv the walk found.
type apbSite struct {
	file  string
	where string
	bound bool
}

// apbWords is every string literal and every identifier in the subtree under
// n, which is how one statement is graded.
func apbWords(n ast.Node) (strs, idents map[string]bool) {
	strs, idents = map[string]bool{}, map[string]bool{}
	ast.Inspect(n, func(x ast.Node) bool {
		switch v := x.(type) {
		case *ast.BasicLit:
			if v.Kind == token.STRING {
				if s, err := strconv.Unquote(v.Value); err == nil {
					strs[s] = true
				}
			}
		case *ast.Ident:
			idents[v.Name] = true
		}
		return true
	})
	return strs, idents
}

// apbScan returns one site per innermost statement in f that builds a `bundle
// create` argv.
//
// The stack is how "innermost" is got: ast.Inspect calls back with nil after
// the children of every node it descended into, so a push on entry and a pop
// on nil keeps the top of the stack at the nearest enclosing statement of
// whatever literal the walk is looking at.
func apbScan(fset *token.FileSet, rel string, f *ast.File) []apbSite {
	var out []apbSite
	var stack []ast.Stmt
	graded := map[ast.Stmt]bool{}

	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		encl := ast.Stmt(nil)
		if len(stack) > 0 {
			encl = stack[len(stack)-1]
		}
		if st, ok := n.(ast.Stmt); ok {
			encl = st
		}
		stack = append(stack, encl)

		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING || encl == nil || graded[encl] {
			return true
		}
		if s, err := strconv.Unquote(lit.Value); err != nil || s != "bundle" {
			return true
		}
		strs, idents := apbWords(encl)
		if !strs["create"] {
			return true
		}
		graded[encl] = true
		p, e := fset.Position(encl.Pos()), fset.Position(encl.End())
		where := fmt.Sprintf("line %d", p.Line)
		if p.Line != e.Line {
			where = fmt.Sprintf("lines %d-%d", p.Line, e.Line)
		}
		out = append(out, apbSite{file: rel, where: where, bound: idents[apbBoundsHelper]})
		return true
	})
	return out
}

// TestQAEveryBundleArgvTheTreeTypesIsMemoryBounded is arm 1.
func TestQAEveryBundleArgvTheTreeTypesIsMemoryBounded(t *testing.T) {
	t.Parallel()

	fset := token.NewFileSet()
	rels := ewdGoFiles(t)
	if len(rels) < 100 {
		t.Fatalf("the walk read %d non-test .go files under %s — the corpus this pin censuses is not there",
			len(rels), ewdCorpusRoot)
	}

	var sites []apbSite
	for _, rel := range rels {
		f, err := parser.ParseFile(fset, rel, nil, 0)
		if err != nil {
			t.Fatalf("parsing %s: %v", rel, err)
		}
		sites = append(sites, apbScan(fset, rel, f)...)
	}

	// The liveness check, and deliberately not a count: a floor set to
	// today's number reds the day somebody legitimately adds or retires a
	// bundle call. What must be true is that the census reached the one call
	// site the tree has — if backup.go's argv never turns up, the walk is
	// reading somewhere else and the verdict below is green over nothing.
	reached := false
	for _, s := range sites {
		if s.file == "internal/posse/backup.go" {
			reached = true
		}
	}
	if !reached {
		t.Fatalf("the census found no `bundle create` argv in internal/posse/backup.go (%d site(s) elsewhere: %v) — it is reading the wrong tree, and every verdict below passed on an empty scan",
			len(sites), apbFiles(sites))
	}

	for _, s := range sites {
		if !s.bound {
			t.Errorf("%s %s builds a `git bundle create` argv that never reaches %s() — unbounded, pack-objects took 7.8 GB RSS over this instance's queue repo on 2026-12-27 and starved the box it was backing up (ranger-base-gmovs)",
				s.file, s.where, apbBoundsHelper)
		}
	}
}

// apbFiles is the files the scan did find, for the liveness failure.
func apbFiles(sites []apbSite) []string {
	var out []string
	for _, s := range sites {
		out = append(out, s.file+" "+s.where)
	}
	return out
}

// TestQATheArchivePackBoundCensusCanStillSayNo runs the reader above over
// planted sources, positive and negative, because a census whose live answer
// is "one site, bounded" is indistinguishable from a census that found
// nothing and said so. Each row is the shape it is named for, and the two
// that must NOT be reported are the point: a verb comparison is not an argv,
// and a fixture's own bundle is not the shipped tree's.
func TestQATheArchivePackBoundCensusCanStillSayNo(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name       string
		src        string
		wantSites  int
		wantUnound int
	}{
		{
			"the shipped shape — bounds and argv in one statement",
			`package p
func f(q, dest string) {
	b := append(gitArchivePackBounds(), "bundle", "create", dest, "--all")
	_, _ = git(q, b...)
}`,
			1, 0,
		},
		{
			"the same argv with the bounds dropped — the edit this pin exists for",
			`package p
func f(q, dest string) {
	b := []string{"bundle", "create", dest, "--all"}
	_, _ = git(q, b...)
}`,
			1, 1,
		},
		{
			"the argv written inline at the call, unbounded",
			`package p
func f(q, dest string) { _, _ = git(q, "bundle", "create", dest, "--all") }`,
			1, 1,
		},
		{
			"a verb COMPARISON is not an argv — githang.go's own deadline table",
			`package p
func f(args []string) bool { return gitVerb(args) == "bundle" }`,
			0, 0,
		},
		{
			"`bundle` with no subcommand is not this verb's argv either",
			`package p
func f(q, dest string) { _, _ = git(q, "bundle", "list-heads", dest) }`,
			0, 0,
		},
		{
			"the bounds call in a DIFFERENT statement is not read as bounding this one",
			`package p
func f(q, dest string) {
	_ = gitArchivePackBounds()
	b := []string{"bundle", "create", dest, "--all"}
	_, _ = git(q, b...)
}`,
			1, 1,
		},
	} {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "planted.go", c.src, 0)
		if err != nil {
			t.Fatalf("%s: parsing the planted source: %v", c.name, err)
		}
		sites := apbScan(fset, "planted.go", f)
		unbound := 0
		for _, s := range sites {
			if !s.bound {
				unbound++
			}
		}
		if len(sites) != c.wantSites || unbound != c.wantUnound {
			t.Errorf("%s: scan found %d site(s), %d unbounded; want %d and %d",
				c.name, len(sites), unbound, c.wantSites, c.wantUnound)
		}
	}
}

// TestQATheArchivePackBoundIsAPairAndNotOneKey is arm 2: the helper the
// census points at must bound BOTH window memory and thread count.
func TestQATheArchivePackBoundIsAPairAndNotOneKey(t *testing.T) {
	t.Parallel()

	const src = "internal/posse/githang.go"
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, src, nil, 0)
	if err != nil {
		t.Fatalf("parsing %s: %v", src, err)
	}

	var body *ast.FuncDecl
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == apbBoundsHelper {
			body = fd
		}
	}
	if body == nil {
		t.Fatalf("%s declares no %s() — the census in this file points at a door that is not there", src, apbBoundsHelper)
	}

	strs, _ := apbWords(body)
	var words []string
	for s := range strs {
		words = append(words, s)
	}
	all := strings.Join(words, " ")

	for _, key := range []struct{ name, why string }{
		{"pack.windowMemory", "the only cap on a delta window, and its default is 0, meaning none"},
		{"pack.threads", "windowMemory is PER THREAD, so without this the bound scales with the core count — 4 GB on this box, 32 GB on a 128-core host"},
	} {
		if !strings.Contains(all, key.name) {
			t.Errorf("%s() does not spell %s — %s (ranger-base-gmovs)", apbBoundsHelper, key.name, key.why)
		}
	}
}
