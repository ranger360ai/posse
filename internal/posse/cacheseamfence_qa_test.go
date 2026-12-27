package posse

// TestMain's CACHE fence (ranger-base-5ed71 found it, ranger-base-h3n11 is
// this), the CLI-home fence's sibling one variable over.
//
// WHAT HAPPENED. TestMain replaces $HOME with a tempdir so that no locator in
// this binary reads the OPERATOR's live store, and FenceCLIHomes takes the CLI
// home overrides out of force because those resolvers answer a variable ahead
// of $HOME. posseCacheDir (suitelock.go) answers one too — $XDG_CACHE_HOME —
// and nothing fenced it, so on a seat or a CI leg whose environment exports
// that variable the five stores it roots were the real box-wide ones for the
// whole binary: the suite slots, the upgrade lock, the bd-write locks, the
// hook-sightings records and the plan-usage snapshot.
//
// MEASURED 2026-12-27, this box, linux, a pre-built arm-1 binary with
// XDG_CACHE_HOME pointed at a scratch store holding one planted hook-sighting
// record: TestQAHookWallReportCountsAManagedRepoUnderNeitherSkipHeadingTwice
// (managedhookspath_qa_test.go) read that record and reddened; with the
// variable unset, green 5 for 5. ranger-base-5ed71 fixed the two call sites it
// found with the per-test seam; the fence is this bead's.
//
// WHAT HOLDS NOW. FenceCacheHome (cachefence.go) unsets every name in
// CacheOverrideVars — the consts the resolvers themselves read — and then ASKS
// the resolvers where they land, stopping the binary on an answer outside the
// temp HOME. So a sixth store, or a new environment input to one of the five,
// is fenced by construction.
//
// WHY THESE PINS ARE NOT CI-BLIND. XDG_CACHE_HOME is absent on this box and on
// every CI leg, which is exactly the state a fence that does nothing also
// reports. Arm 2 puts each honoured variable INTO force itself, so it fires
// everywhere: the outcome check must SEE the variable, and the fence must take
// it out again. The census is the other end — a read the fence's ask does not
// cover is a store nothing can see from either side.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// ─── arm 1: the running binary ───────────────────────────────────────────────

// What every test in this binary is entitled to assume: no cache-root
// variable is in force at all — unset, not "" — and every cache-rooted store
// answers inside the temp HOME.
func TestQAEveryCacheRootedStoreIsFencedInsideTheTempHome(t *testing.T) {
	t.Parallel()

	home := os.Getenv("HOME")
	if home == "" {
		t.Fatal("no $HOME — TestMain always sets one")
	}

	for _, key := range CacheOverrideVars() {
		if _, set := os.LookupEnv(key); set {
			t.Errorf("%s is SET in the test binary — TestMain's cache fence must os.Unsetenv every cache-root override, because scripts/suite-lock.sh reads `${%s:-…}` and so takes \"\" as a value", key, key)
		}
	}
	if esc := CacheFenceEscapes(home); len(esc) > 0 {
		t.Errorf("%s answer outside the temp HOME — this binary resolves a store it shares with every other session on this box (ranger-base-5ed71 is what that costs)", strings.Join(esc, ", "))
	}

	// The five stores, each named, so a resolver dropped from the ask shows
	// up here as a store nobody mentions rather than as a shorter green list.
	// Not the ANSWERS: an escaped answer is a path into a live store, which
	// is CacheFenceEscapes' own rule.
	want := []string{"PlanUsagePaths", "SuiteLockDir", "UpgradeLockPath", "bdWriteLockDir", "hookSightingsDir", "posseCacheDir"}
	got := append([]string(nil), CacheResolverNames()...)
	sort.Strings(got)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("the cache fence asks %v, want %v — a store added to or dropped from cacheResolutions (cachefence.go) moves what the fence can see, and the census below is keyed on this same list", got, want)
	}
}

// ─── arm 2: every honoured variable, put into force on purpose ───────────────

// csfKeepCacheVars restores every cache-root variable EXACTLY — the value it
// had on the way in, or absent if it was absent — however the calling test
// ends. Every sequential test below applies a fence through os.Setenv and
// os.Unsetenv, which carry no cleanup of their own, and FenceCacheHome unsets
// ALL of CacheOverrideVars whichever one the test is about.
//
// THIS IS WHAT KEEPS ARM 1 HONEST, and it is not a precaution: arm 1 is
// parallel, so it runs after every sequential test in the binary, and a
// sequential test that leaves the cache root unset hands it a fence nobody put
// up. MEASURED 2026-12-27 (ranger-base-h3n11) against the first draft of this
// file, with the FenceCacheHome call deleted from TestMain and XDG_CACHE_HOME
// exported at a scratch store: arm A of the probe PASSED, through two routes
// at once — a cleanup here that re-fenced by calling FenceCacheHome, and arm
// 2's POSSE_SUITE_LOCK_DIR subtest, whose t.Setenv restores the one variable
// it named while FenceCacheHome had unset both.
//
// t.Setenv is not a substitute: it restores only the name it was handed, and
// the fence under test moves the whole list.
func csfKeepCacheVars(t *testing.T) {
	t.Helper()
	for _, name := range CacheOverrideVars() {
		prev, had := os.LookupEnv(name)
		t.Cleanup(func() {
			if had {
				if err := os.Setenv(name, prev); err != nil {
					t.Errorf("restoring %s: %v", name, err)
				}
				return
			}
			if err := os.Unsetenv(name); err != nil {
				t.Errorf("restoring %s to absent: %v", name, err)
			}
		})
	}
}

// For each name the cache resolvers honour: pointed at a scratch dir outside
// the fence, the outcome check SEES it (else the check is blind, or the name
// is no longer honoured and should leave the list); then FenceCacheHome takes
// it out of force and the resolvers answer inside the temp HOME again. The ""
// arm is the third state: the fence must UNSET it, not leave it present.
//
// Not parallel: t.Setenv, and it moves process env the parallel tests read.
// They are paused while a sequential top-level test runs.
func TestQAEveryHonouredCacheVariableIsSeenAndFenced(t *testing.T) {
	csfKeepCacheVars(t)
	home := os.Getenv("HOME")
	vars := CacheOverrideVars()
	if len(vars) != 2 {
		t.Fatalf("CacheOverrideVars() = %v — not the two names this fence was written against; the derivation gained or lost one and the arms below no longer cover it", vars)
	}
	for _, name := range vars {
		t.Run(name, func(t *testing.T) {
			t.Setenv(name, t.TempDir())
			if esc := CacheFenceEscapes(home); len(esc) == 0 {
				t.Errorf("%s points outside the temp HOME and no cache-rooted store answered outside it — either the outcome check is blind or nothing honours %s any more", name, name)
			}
			if err := FenceCacheHome(home, nil); err != nil {
				t.Errorf("FenceCacheHome did not take %s out of force: %v", name, err)
			}
			if _, set := os.LookupEnv(name); set {
				t.Errorf("%s survived FenceCacheHome", name)
			}

			t.Setenv(name, "")
			if err := FenceCacheHome(home, nil); err != nil {
				t.Errorf("FenceCacheHome with %s present-but-empty: %v", name, err)
			}
			if _, set := os.LookupEnv(name); set {
				t.Errorf("%s present-but-empty survived FenceCacheHome — it must be UNSET, not cleared: suite_lock_dir() in scripts/suite-lock.sh reads it with `${…:-}`, which takes \"\" as the answer", name)
			}
		})
	}
}

// A row the fence NAMES lands under the root, which is the half internal/posse
// does not use and cmd/posse's TestMain does (it keeps the operator's HOME, so
// unsetting alone would leave every store on the operator's own
// ~/.cache/posse). Pinned here because this is the package the function lives
// in, and a row-less fence would pass every other arm in this file.
func TestQATheCacheFenceHonoursARowThatNamesADirectory(t *testing.T) {
	csfKeepCacheVars(t)
	root := t.TempDir()
	if err := FenceCacheHome(root, map[string]string{CacheHomeVar: root}); err != nil {
		t.Fatalf("FenceCacheHome with a row naming %s: %v", root, err)
	}
	if got := os.Getenv(CacheHomeVar); got != root {
		t.Errorf("the row did not survive the fence: %s = %q, want %q", CacheHomeVar, got, root)
	}
	if esc := CacheFenceEscapes(root); len(esc) > 0 {
		t.Errorf("%s answer outside the row's own root — a row the fence applies and then judges as an escape fences nothing anyone can use", strings.Join(esc, ", "))
	}
}

// AND THE ASK REFUSES. The half FenceCacheHome's header calls the one that
// holds is the error it returns when a store lands outside the fence after
// every row has been applied — the arms above would all pass a fence that
// unsets the list and then judges nothing, because on this box and on every
// CI leg the variables are absent and nothing escapes. MEASURED 2026-12-27
// (ranger-base-h3n11): with the CacheFenceEscapes block deleted from
// FenceCacheHome, the whole of this file passed, with XDG_CACHE_HOME exported
// at a scratch store and with it unset.
//
// The escape is arranged with a ROW rather than by leaving a variable in
// force, because the row is applied AFTER the unset: it is the one input that
// can still point a store outside the fence at the moment the ask runs, which
// is what a caller that names a directory can get wrong.
func TestQATheCacheFenceRefusesAStoreOutsideTheFence(t *testing.T) {
	csfKeepCacheVars(t)
	root := t.TempDir()
	elsewhere := t.TempDir()

	err := FenceCacheHome(root, map[string]string{CacheHomeVar: elsewhere})
	if err == nil {
		t.Fatalf("FenceCacheHome fenced %s while its own row pointed the cache root at %s — the ask is gone, and a binary whose fence names the wrong directory would run every test against a store it does not own", root, elsewhere)
	}
	msg := err.Error()
	for _, name := range CacheResolverNames() {
		if !strings.Contains(msg, name) {
			t.Errorf("the refusal does not name the escaped resolver %s: %q", name, msg)
		}
	}
	if !strings.Contains(msg, CacheHomeVar) {
		t.Errorf("the refusal does not name the variable in force: %q", msg)
	}
	// NAMES and never the answers, CLIHomeFenceEscapes' rule: an escaped
	// answer is a path into a store, and the error is printed by a binary
	// that is about to stop.
	if strings.Contains(msg, elsewhere) {
		t.Errorf("the refusal carries the escaped PATH %s, not just the resolver and variable names: %q", elsewhere, msg)
	}
}

// The list is the resolvers' own consts, not a third copy of them.
func TestQACacheOverrideVarsIsDerived(t *testing.T) {
	t.Parallel()

	want := []string{CacheHomeVar, SuiteLockDirVar}
	got := CacheOverrideVars()
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("CacheOverrideVars() = %v, want %v", got, want)
	}
	got[0] = "MUTATED"
	if CacheOverrideVars()[0] == "MUTATED" {
		t.Error("CacheOverrideVars hands out a shared backing array — a caller can edit the fence's own list through it")
	}
}

// ─── the census: every read of a cache-root variable is a store the ask covers ─

// csfCacheVarNames is the two names as a census target: the string literals
// AND the constants that hold them, because a read spelled either way is the
// same read. hvHomeVarNames (runtimehome_qa_test.go) is the same device for
// the runtime homes.
var csfCacheVarNames = map[string]bool{
	CacheHomeVar: true, SuiteLockDirVar: true,
	"CacheHomeVar": true, "SuiteLockDirVar": true,
}

// csfExcluded names each function that reads one of those variables and is
// NOT a store the cache fence may move, with the reason priced at the row.
// An exclusion and not a silence: the census prints the table it applied, so
// a reader can see what it chose not to fence.
var csfExcluded = map[string]string{
	"goBuildCache": "the GO build cache and not one of posse's stores: $GOCACHE, else $XDG_CACHE_HOME/go-build, else the per-OS default (landedcheck.go). Pointing it into a temp home hands every `go build` child a COLD cache — minutes a run, and a module re-download on any box whose GOMODCACHE is not separately pinned, which is the cost herdr_test.go's TestMain pins both of those variables to avoid (ranger-base-6vvgs). It is named in landedcheck.go to say what must NOT be writable inside the cage, never to place a store.",
}

// csfEnvReadsIn reports every environment READ in one parsed file whose
// argument NAMES a cache-root variable, as "<file>:<line>: <func>: <callee>".
// The FUNCTION is what the census judges — a store is a resolver, and the
// fence's ask is a list of resolvers — so a read outside any function body
// (a package-level var initialiser) is reported under "" and fails, which is
// the honest answer: the fence cannot ask an initialiser anything.
//
// It matches the read and not the name: this package's prose says
// XDG_CACHE_HOME some dozens of times, scripts/suite-lock.sh's two names are
// quoted in refusal messages (suitelock.go's two parity sentences), and
// CacheOverrideVars carries both in a list of names to ASK ABOUT rather than
// read. None of those moves a store; a Getenv does.
func csfEnvReadsIn(fset *token.FileSet, file *ast.File) []string {
	var out []string
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		enclosing := ""
		var body ast.Node = file
		if ok {
			if fn.Body == nil {
				continue
			}
			enclosing, body = fn.Name.Name, fn.Body
		} else {
			body = decl
		}
		ast.Inspect(body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) != 1 {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			pkg, ok := sel.X.(*ast.Ident)
			if !ok || (pkg.Name != "os" && pkg.Name != "syscall") {
				return true
			}
			if sel.Sel.Name != "Getenv" && sel.Sel.Name != "LookupEnv" {
				return true
			}
			arg := ""
			switch a := call.Args[0].(type) {
			case *ast.BasicLit:
				if a.Kind == token.STRING {
					if v, err := strconv.Unquote(a.Value); err == nil {
						arg = v
					}
				}
			case *ast.Ident:
				arg = a.Name
			}
			if !csfCacheVarNames[arg] {
				return true
			}
			pos := fset.Position(call.Pos())
			out = append(out, fmt.Sprintf("%s:%d: %s: %s.%s(%s)",
				filepath.Base(pos.Filename), pos.Line, enclosing, pkg.Name, sel.Sel.Name, arg))
			return true
		})
	}
	return out
}

// csfReadFunc is the function name out of one census line.
func csfReadFunc(line string) string {
	parts := strings.Split(line, ": ")
	if len(parts) < 2 {
		return ""
	}
	return parts[1]
}

// THE CENSUS. The fence can only fence the stores it ASKS about
// (cacheResolutions, cachefence.go), and the ask is a list — the one shape
// ranger-base-vxir7 already retired once here, when a hand-kept list of CLI
// home variables went a name short twice and nothing redded, because a fence
// gap only shows on a seat whose launcher exports the variable and CI exports
// none. So the list is derived from the other end instead: every READ of a
// cache-root variable in this package's own non-test sources must sit in a
// function the ask names, or in csfExcluded with its reason.
//
// SCOPE, stated rather than implied: this package's non-test .go files, which
// is where every reader of these two variables lives — MEASURED 2026-12-27 by
// grep over cmd/ and internal/, which carry none outside this package (the
// variable is NAMED in cmd/posse's and internal/treepins' TestMains, both test
// files and both fences rather than readers).
//
// A TREE-WIDE PIN, and it has a Makefile door — `make pkgcensus-check`, under
// $(QA_PKGCENSUS_PINS) — for its sibling's reason
// (TestNoSecondReadOfARuntimeHomeVariable, runtimehome_qa_test.go): the
// reading ENUMERATES, so a bead that adds a .go file to this package reds this
// pin without ever having read it, and the ~950s arm run would otherwise be
// its only route. The root comes from qibRepoRoot, the package's one repo-root
// helper, which is what puts it inside the class treewidedoor_qa_test.go
// derives rather than beside it (ranger-base-sx2dq).
func TestNoUndeclaredReadOfACacheRootVariable(t *testing.T) {
	t.Parallel() // a parse of tracked sources: no env, no cwd move
	dir := filepath.Join(qibRepoRoot(t), "internal", "posse")
	ents, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	declared := map[string]bool{}
	for _, name := range CacheResolverNames() {
		declared[name] = true
	}
	// One pass, because both halves below ask about the same hits: whether
	// each is covered, and whether every priced exclusion is still a reader.
	var scanned int
	readers := map[string]bool{}
	var hits []string
	for _, e := range ents {
		name := e.Name()
		if e.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		scanned++
		// Mode 0: comments are not retained, so prose naming the variable
		// cannot be read as a call.
		fset := token.NewFileSet()
		file, perr := parser.ParseFile(fset, filepath.Join(dir, name), nil, 0)
		if perr != nil {
			t.Fatalf("parse %s: %v", name, perr)
		}
		for _, hit := range csfEnvReadsIn(fset, file) {
			hits = append(hits, hit)
			readers[csfReadFunc(hit)] = true
		}
	}
	if scanned < 50 {
		t.Fatalf("the census scanned %d non-test .go files in %s — it is reading the wrong directory, and a census that reads nothing passes", scanned, dir)
	}
	if len(hits) == 0 {
		t.Fatalf("the census found no read of a cache-root variable at all in %s — posseCacheDir and bdWriteLockDir are two of them, so this is a matcher that stopped matching and not a clean tree", dir)
	}
	for _, hit := range hits {
		fn := csfReadFunc(hit)
		if declared[fn] || csfExcluded[fn] != "" {
			continue
		}
		t.Errorf("%s reads a cache-root variable in a function the cache fence does not ask about — so a test binary that fences the cache (herdr_test.go's TestMain, cmd/posse's) cannot see this store, and on a seat that exports %s it is the real box-wide one. Either add the resolver to cacheResolutions (cachefence.go), or price a row in csfExcluded saying why this read is not a store of posse's. (ranger-base-h3n11; the class is ranger-base-5ed71.)", hit, CacheHomeVar)
	}
	// Every priced exclusion is still a reader. A row for a function that no
	// longer reads the variable — renamed, deleted, resolved another way — is
	// a row that would silence the NEXT function to take that name.
	for fn := range csfExcluded {
		if !readers[fn] {
			t.Errorf("csfExcluded prices %q, and nothing in this package reads a cache-root variable there any more — drop the row, or the next function to take that name is excluded by inheritance", fn)
		}
	}
}

// The matcher, against sources that cannot drift: the census above must find
// nothing undeclared in a clean tree, which is exactly the state a broken
// matcher also reports. These arms are what distinguishes the two.
func TestTheCacheRootReadCensusMatchesTheReadAndNotTheName(t *testing.T) {
	t.Parallel() // sources in memory, nothing shared
	for _, c := range []struct {
		what string
		src  string
		hit  bool
		fn   string // the function the matcher must name when hit
	}{
		{"the cache root, spelled as a literal", `package p
func f() string { if c := os.Getenv("XDG_CACHE_HOME"); c != "" { return c }; return "" }`, true, "f"},
		{"the same read spelled with the constant", `package p
func posseCacheDir() string { return os.Getenv(CacheHomeVar) }`, true, "posseCacheDir"},
		{"the suite queue's own override", `package p
func SuiteLockDir() string { return os.Getenv(SuiteLockDirVar) }`, true, "SuiteLockDir"},
		{"LookupEnv, the other spelling of the same question", `package p
func g() { _, ok := os.LookupEnv("POSSE_SUITE_LOCK_DIR"); _ = ok }`, true, "g"},
		{"syscall, below os", `package p
func h() { _ = syscall.Getenv("XDG_CACHE_HOME") }`, true, "h"},
		{"a method, named by its own name", `package p
func (a *App) PlanUsagePaths() (string, string) { return os.Getenv(CacheHomeVar), "" }`, true, "PlanUsagePaths"},
		{"a read in a package-level initialiser, which the fence cannot ask anything", `package p
var cacheRoot = os.Getenv("XDG_CACHE_HOME")`, true, ""},
		{"prose naming the variable is not a read", `package p
// XDG_CACHE_HOME moves the cache root, and os.Getenv("XDG_CACHE_HOME") is how
// posseCacheDir asks.
func f() {}`, false, ""},
		{"the name passed to a message is not a read", `package p
func f() error { return fmt.Errorf("a slot dir moved by %s", "XDG_CACHE_HOME") }`, false, ""},
		{"a list of names to ask ABOUT is not a read", `package p
func CacheOverrideVars() []string { return []string{CacheHomeVar, SuiteLockDirVar} }`, false, ""},
		{"the fence's own unset is not a read", `package p
func FenceCacheHome() { _ = os.Unsetenv(CacheHomeVar) }`, false, ""},
		{"a name taken as a parameter names nothing", `package p
func runtimeHomeOverride(name string) (string, bool) { v := os.Getenv(name); return v, v != "" }`, false, ""},
		{"another variable entirely", `package p
func f() { _ = os.Getenv("GOCACHE") }`, false, ""},
		{"a different package's Getenv", `package p
func f() { _ = cfg.Getenv("XDG_CACHE_HOME") }`, false, ""},
	} {
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, "scratch.go", c.src, 0)
		if err != nil {
			t.Fatalf("%s: fixture does not parse: %v", c.what, err)
		}
		hits := csfEnvReadsIn(fset, file)
		if !c.hit {
			if len(hits) > 0 {
				t.Errorf("%s: matcher reported %v, want no hit — the census over a clean package answers zero either way, so this table is the only thing that says it is still looking at the right thing", c.what, hits)
			}
			continue
		}
		if len(hits) != 1 {
			t.Errorf("%s: matcher reported %v, want exactly one hit", c.what, hits)
			continue
		}
		if got := csfReadFunc(hits[0]); got != c.fn {
			t.Errorf("%s: matcher names the enclosing function %q, want %q — the census judges the FUNCTION against the fence's ask, so a wrong name excuses a store or fails a declared one", c.what, got, c.fn)
		}
	}
}
