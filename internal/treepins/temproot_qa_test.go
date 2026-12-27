package treepins

// QA pins for ranger-base-qbg7c — a Go or Python temp root made straight
// inside a shared temp directory names a namespace scripts/reap-test-tmp.sh
// has a class for.
//
// THE DEFECT IS A CENSUS, NOT A ROOT, and this is the fourth bead in the
// family to say so and the first to say it about these two languages.
// ranger-base-7hyn8 fixed cmd/coldexec's door build dir; ranger-base-4dw7b
// fixed cmd/testparallel's tool dir and scripts/pattern-kill-census.py's
// fixture root; ranger-base-w8n6w wrote mktemproot_qa_test.go, which holds
// `mktemp -d` under scripts/ and said in its own head comment that a root
// created by Go's os.MkdirTemp was "pinned nowhere here". Three sites found
// one at a time, by hand, over two days, and then a pin for one language of
// three. This file is the other two.
//
// WHAT THE PREFIX BUYS, since it is easy to read `posse-` as decoration.
// Every one of these roots HAS a remover — a t.Cleanup, a TestMain, a
// try/finally, a `with` block — so none of them is accumulating. What no
// remover covers is the half that matters on this box: a SIGKILL and a
// `-timeout` panic run no finally, no defer and no t.Cleanup, and this box
// kills suites (AGENTS.md, "Ending anything" — eleven confirmed suite kills
// across five personas). The root such a run leaves is then collectable only
// by scripts/reap-test-tmp.sh, whose posse-scratch class is the glob
// `posse-*` at a 120m grace; every other class of that table names Go's
// `$WORK`, t.TempDir's `Test*[0-9]`, the harness's own scratchpads, or a dead
// fixture name kept to drain a pre-fix backlog. A root outside the namespace
// is matched by no row, so it is unreapable at any age, by any spelling of
// that script, forever — and /tmp here is a 14G tmpfs with 1,048,576 inodes
// shared by every seat as one uid, which hit 100% of its INODES on
// 2026-11-11 with the byte gauge reading 29% (ranger-base-vw1cp,
// ranger-base-l23nb).
//
// THE RULE. A live `os.MkdirTemp`, `tempfile.mkdtemp` or
// `tempfile.TemporaryDirectory` whose PARENT is a shared temp directory
// carries a prefix beginning `posse-`. There is deliberately no exemption
// list: complying is six characters, the namespace constrains nothing but the
// name, and an exemption mechanism here would only ever be used to re-open
// the class. (mktemproot_qa_test.go next door has one, for a reason that does
// not arise in either of these languages: a shell root whose darwin PATH has
// to be hardcoded against a 104-byte sun_path cap.)
//
// WHAT COUNTS AS A SHARED TEMP PARENT (trTempParents). The TMPDIR-defaulting
// spelling — Go's `os.MkdirTemp("", …)` and `os.TempDir()`, Python's `dir=`
// omitted — plus the three absolute spellings of the same idea: `/tmp`,
// `/private/tmp` (what darwin's /tmp resolves to, and the one the reaper's
// own default root reaches there) and `/var/tmp`. The reaper's default roots
// are /tmp and this shell's $TMPDIR when that is somewhere else
// (reap-test-tmp.sh, "Default:"), so the first four spellings all land
// somewhere it looks. `/var/tmp` is NOT one of them and is in this list
// anyway: it is a shared temp directory on both hosts, a leak there is
// box-wide the same way, and the prefix is the whole of what would let
// `reap-test-tmp.sh --root /var/tmp` collect one. The tree's single root
// there (wallUngrantedDir, internal/posse/wall_helpers_test.go) already
// spells `posse-ungranted-`, so including it costs nothing today and closes
// the hole rather than waiting for a bead to find it.
//
// WHAT IS OUT OF SCOPE, and this is ranger-base-qbg7c's third deliverable —
// the decision said once, rather than an exemption row per site:
//
//   - A ROOT WHOSE PARENT IS NOT A SHARED TEMP DIRECTORY is covered by its
//     parent and is not this pin's business. The census reads the parent
//     argument and scores anything else out, which is the rule and not a
//     waiver. Five live roots are in that position and every one of them
//     was audited rather than assumed: internal/posse/app_test.go's
//     `abbrev-probe-` and internal/posse/readingslog_qa_test.go's `rl-repo-`
//     both sit under this test binary's temp HOME, which IS
//     `posse-testhome-*` (internal/posse/herdr_test.go:198);
//     internal/posse/landedcheck.go's `run-` sits under the launcher's state
//     dir, which is not in any temp root at all;
//     internal/posse/upgrade.go:857's `posse-upgrade-run.` sits under
//     `upgradePrivateRoot()`, which is `<a blanket temp grant>/posse-upgrade`
//     — inside the namespace itself, so the posse-scratch glob collects the
//     parent (`/tmp/posse-upgrade` was live on this box while this was
//     audited); and internal/posse/wall_helpers_test.go:265's
//     `posse-ungranted-` sits under whatever root the SEAT declared in
//     `envUngrantedFixtureRoot`, which is a value no source reader can read.
//     The last two were in this census until ranger-base-yq5bx, on a literal
//     another function's local of the same name held; see trScope.
//     Collecting the parent takes the child with it; naming the parent's
//     namespace again in the child would be a second place for it to drift.
//   - A TEMP FILE, not a directory: `os.CreateTemp`, `tempfile.mkstemp`,
//     `tempfile.NamedTemporaryFile`, `mktemp` with no `-d`. Every class in
//     the reaper's table finds candidates with `-type d`, so a leaked FILE is
//     collected by no row whatever it is called and a `posse-` prefix on one
//     would be a claim of coverage that does not exist. This is the same line
//     mktemproot_qa_test.go draws, drawn for the same reason.
//   - `t.TempDir()`, which the reaper's `Test*[0-9]` class already globs, and
//     which is the right answer wherever the length of the path does not
//     matter. Three of the roots this bead renamed are MkdirTemp precisely
//     because a unix socket under them has to fit in 104 or 108 bytes.
//   - SHELL. `mktemp -d` under scripts/ is mktemproot_qa_test.go's subject
//     behind `make scripts-check`, and the two pins are deliberately not one
//     reader: that one is line-based because a shell parse is not something
//     to write here, this one is a go/parser census plus a line reader for
//     Python. `mktemp -d` elsewhere in the tree is covered by NEITHER —
//     docs/adr/*.probe.sh holds a dozen of them, five bare, which are frozen
//     evidence records and a different decision (ranger-base-ym8pl, filed
//     with the census that found them and the reason they were left).
//
// MEASURED 2026-11-12 (linux, this box), after this bead's renames: the walk
// reads 1026 .go files in 8 package directories and 15 .py files; the census
// reports 15 in-scope Go roots and 7 in-scope Python roots, and every one of
// the 22 is inside the namespace. 0.30s, which is the whole cost of parsing
// those 1026 files. Before the renames EIGHT of those 22 were outside it —
// three Go (`bwh`, `posse6so`, `bwt7wdb7-`) and five Python
// (`nodb-set-defer-selftest-`, `nodb-defer-`, `nodb-defer-selftest-`,
// `page-currency-selftest-`, `d3-reader-eval.`) — beside two darwin shell
// roots this file does not read (`pselfclose.`, `pghost.`, renamed under the
// same bead and rostered next door). Each of the eight was planted back and
// re-run: the census reds naming the site and the line, eight for eight, and
// the arm is green over the tree as it stands.
//
// MEASURED 2026-11-13 (linux, this box), after ranger-base-sxez7's two fixes
// below: 15 Go roots and 7 Python over 1029 .go files in 8 package
// directories and 15 .py files, 0.36s, all 22 inside the namespace — the same
// 22, because no live site has an ambiguous temp parent today. Three probes
// answered: qbg7c's own incident replayed (`varTmpRoot` renamed back to
// `base`) now reads 15 and not 14, a planted site whose parent name the
// package binds to both "/tmp" and "/var/tmp" reds where it used to pass, and
// a live root taken out of scope by a spelling no reader here can read
// (`os.Getenv("X")+varTmpRoot`) reds at the roots floor where it used to pass
// at 14. docs/notes.d/ranger-base-sxez7.md has the three readings.
//
// THE ELEVENTH SITE IS WHY THE PARENT IS RESOLVED THROUGH IDENTIFIERS.
// ranger-base-qbg7c's own hand census named ten sites and the reader found
// one more: internal/posse/bwraptmp_qa_test.go's `bwt7wdb7-`, whose parent is
// the package const `bwrapTmpMount` — `"/tmp"`, declared in a different file
// of that package (wallseatcache.go). A grep for `MkdirTemp("/tmp"` cannot
// see that line and neither can a grep for `MkdirTemp(""`. So the reader
// resolves a name to its literal through the scope chain that call sits in
// (trScope), whose foot is the package's own declarations — a package const
// in another file of the package resolves, a local in another FUNCTION of it
// does not. A PREFIX it cannot read is scored RED, because there the strict
// answer is the safe one and the remedy is one line at the call site.
//
// AN AMBIGUOUS PARENT IS SCORED IN, NOT OUT (ranger-base-sxez7, and this is
// the first of the two rules in this file that have been reversed; the other
// is the scope chain ranger-base-yq5bx put under it, below). trStrings used to DROP
// any name the package binds to two different literals, and a dropped name
// took its call site out of the census with it — so a root could leave the
// census in silence, for a reason the author of the rename that caused it
// could not see. That is not hypothetical, and the evidence is this census's
// own first run in this same package: internal/posse/wall_helpers_test.go's
// `/var/tmp` root held its parent in a local `const base`, internal/posse
// also binds `base` to a seven-line yaml literal in systemdunit_test.go, the
// name was dropped, and the census read 14 Go roots where a hand count said
// 15. ranger-base-qbg7c caught that by hand-counting and fixed the CALL SITE
// (`base` -> `varTmpRoot`), and left the reader's rule standing; nobody would
// be hand-counting the next one.
//
// The rule now (trParent): a name its own scope binds to more than one
// literal is still not RESOLVED to either — the reader does not guess which
// one a call site meant — but if ANY of those bindings is a shared temp
// parent, the root is IN scope and its prefix is demanded. That can only add
// in-scope roots and never remove one; it costs a false positive only at a
// call site whose parent name really is bound to a shared temp directory in
// that same scope, and the remedy there is the one-token rename
// ranger-base-qbg7c already made once. Prefix resolution is unchanged and
// still strict: an ambiguous name in a PREFIX resolves to nothing, which
// reds.
//
// A NAME IS READ IN ITS OWN SCOPE, NOT THE PACKAGE'S (ranger-base-yq5bx, the
// second reversal). The rule above was written over one flat name-to-literal
// map for the whole package, function bodies and all, so a bare ident at a
// call site inherited any single-literal binding of that name from anywhere —
// another function, another file, with no relation to the call. A PARAMETER
// therefore resolved, which is the one thing a parameter cannot do, and two
// live roots were in the census for that reason and no other. trScope is the
// chain that reads it the way Go does, and the measurement of what it moved
// is at trGoRoots. What it does NOT touch is the reading that found site
// eleven: a parent resolved across files through a package-level const, which
// is the foot of every chain.
//
// WHAT IS STILL LOOSE, said here rather than half-handled: a parent this
// reader cannot read AT ALL — a function parameter, a name bound to no string
// literal, a `+` chain over either — is scored OUT of scope. That is now what
// the reader actually does, which is the half ranger-base-yq5bx fixed; it was
// the stated rule for four weeks before it was the implemented one. The ROOTS
// FLOOR at the foot of the pin is what covers that direction, and it is why
// the floor sits AT the live count rather than under it: a root that leaves
// the census for any reason, including one this reader never learns to read,
// reds the door instead of passing it. Block scoping inside one function is
// not modelled either, and trBindStmts says why that direction is safe.
//
// (Site three of the ten was not a site: internal/treepins/
// gittempdirroot_qa_test.go:373's `os.MkdirTemp("/tmp", "x")` is TEXT inside
// a raw string literal, one of that pin's planted Go fixtures, and creates
// nothing. A go/parser census is immune to it by construction — a string
// literal yields no CallExpr — which is the second reason this half is an AST
// read and not a grep.)

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// trRequired is the one prefix a shared-temp root may carry: the reaper's
// posse-scratch glob is `posse-*`, WITH the hyphen. One of this bead's own
// ten sites was `posse6so`, which looks like it is inside the namespace and
// is matched by no class at all.
const trRequired = "posse-"

// trGoRoots and trPyRootsN are the live in-scope root counts, and the roots
// floor below is the count ITSELF rather than a margin under it
// (ranger-base-sxez7). A margin is what the files floor wants, because a
// landing moves the file count every day and nothing is learned from it; a
// ROOT count moves only when somebody adds or removes a temp root, and the
// whole job of that floor is to notice one leaving. At `gos < 8` against a
// live 15 it noticed nothing: seven roots could have left the census one at a
// time, by ordinary rename, with the door green every time — and one already
// had, on this census's first run (see the head comment).
//
// So these are exact, and a landing that legitimately REMOVES a temp root
// reds this arm and edits these two lines, which is the intended cost and the
// cheap half of it. They are the numbers the t.Logf below prints, so a run
// with -v re-measures them.
//
// EXACT IN ONE DIRECTION ONLY, which is the drift ranger-base-6ca29 walked
// into: the arm is `gos < trGoRoots`, so a landing that ADDS a root passes it
// in silence and leaves this line under the live count — the very state
// ranger-base-sxez7 wrote the paragraph above about, reached from the other
// side. MEASURED 2026-11-13 (linux, this box): the census read 16 Go roots
// against a trGoRoots of 15 with ranger-base-6ca29's own change backed out,
// so one root had been added here since sxez7's reading without this line
// moving; 17 with wwTempRoot's `/tmp` root, which is the number below. So
// RE-READ THE LOGGED COUNT WHEN YOU ADD A TEMP ROOT and set this to it: the
// floor cannot ask you to.
//
// MEASURED 2026-11-21 (linux, this box, ranger-base-ydw7p): 19 Go roots and 8
// Python over 1164 .go files, and 18 Go over 1163 at the commit before that
// bead — so one of the two the Go line moved by is ranger-base-ydw7p's own
// (`wallUngrantedDir`'s declared-root arm, whose parent name is ambiguous and
// so scored IN by the sxez7 rule) and one was already live and above a
// trGoRoots of 17, which is exactly the silence the paragraph above predicts.
// The Python line is left at 7 against a live 8 deliberately: that root is
// nobody's in this bead, the floor is one-directional so it reds nothing, and
// moving a number this bead did not measure the before-reading of would be
// the drift this file is about in the other direction.
//
// MEASURED 2026-11-22 (linux, this box, ranger-base-1aayx): 21 Go roots over
// 1172 .go files, and 20 at the commit before that bead — so one of the two
// the Go line moves by is ranger-base-1aayx's own (`wallStandDownDir`, the
// root wgFixtureAnyBox cuts its fixture tree and its HOME under) and one was
// ranger-base-zbmxc's `posse-bwsd-`, already live and above a trGoRoots of
// 19. That is the one-directional silence twice over, and it is why this
// line is set from the LOGGED count and not from the diff. The Python line
// does not move: this bead added no Python root and still has no
// before-reading of the live 8.
//
// MEASURED 2026-12-27 (linux, this box, ranger-base-yq5bx) — and this is the
// first landing to LOWER the Go line. Before the scope fix the census read 22
// Go roots against a trGoRoots of 21, the one-directional silence for a third
// time; after it, 20. The two that left are the two the flat package-wide map
// had scored in on another function's local, named in trScope's comment
// (internal/posse/upgrade.go:857 and
// internal/posse/wall_helpers_test.go:265), and every one of the other 20 is
// byte-identical in file, line, parent, prefix and verdict across the two
// runs — which is the whole of what makes this a conformance fix rather than
// a rule change. Neither call has a shared temp parent, so neither was ever
// this pin's business; both carry a `posse-` prefix anyway, which is why four
// weeks of green said nothing about it.
//
// The Python line moves 7 -> 8, which is a SEPARATE decision with its own
// before-reading and is not this bead's defect: the Python half anchors
// trPyAssign at column 0, so it never read a function-local binding and never
// had this hole. 8 is the live count both before and after the fix, so the
// reading ranger-base-ydw7p and ranger-base-1aayx each declined to take for
// want of a before-reading is now taken: a floor one under the live count
// reds nothing, and that is the state this file's own argument is against.
const (
	trGoRoots  = 20
	trPyRootsN = 8
)

// trTempParents — the parent directories that make a root this pin's
// business. The empty string is Go's "use $TMPDIR else /tmp"; the three
// absolute spellings are the same idea written out. See the head comment for
// why /var/tmp is in here and what the reaper does and does not reach.
var trTempParents = map[string]bool{
	"":             true,
	"/tmp":         true,
	"/private/tmp": true,
	"/var/tmp":     true,
}

// trRoot is one temp-root creation the census found in scope.
type trRoot struct {
	File   string // repo-relative, slash-separated
	Line   int
	Code   string // the call as the source spells it, for the diagnostic
	Parent string // how the parent was read, for the diagnostic
	Prefix string // the resolved prefix
	Known  bool   // false when the prefix is an expression the reader cannot read
}

// At returns the `path:line` a diagnostic leads with.
func (r trRoot) At() string { return fmt.Sprintf("%s:%d", r.File, r.Line) }

// ─── the Go half ─────────────────────────────────────────────────────────────

// trScope resolves a string name the way Go's own scoping does: the innermost
// function that knows the name answers, and the package answers only for a
// name no enclosing function knows at all.
//
// A CHAIN AND NOT ONE FLAT MAP (ranger-base-yq5bx, and this is the second
// rule in this file to be reversed). trStrings used to build ONE
// name-to-literal map for the whole package — package level and function
// level alike, every file of the package in it — and trParent applied it to a
// bare ident. So a PARAMETER inherited whatever literal some other function's
// local of the same name was bound to, in another file, with no relation to
// the call at all. MEASURED 2026-12-27 (linux, this box), before this fix,
// over the tree as it then stood: two of the 22 in-scope Go roots were in
// scope for exactly that reason and for no other —
// internal/posse/upgrade.go's `os.MkdirTemp(root, …)`, whose `root` is a
// local bound to `upgradePrivateRoot()` and which the census reported under a
// parent of `""` taken from memoryland.go's two `root := ""` lines, and
// internal/posse/wall_helpers_test.go's `os.MkdirTemp(declared, …)`, whose
// `declared` comes out of a three-value assignment the reader binds nothing
// from and which it reported as ambiguous on the strength of
// prephostfence.go's `declared = ""` and wallungrantedroot_qa_test.go's
// `const … declared = "/elsewhere/ungranted"`. Neither call has a shared temp
// parent; both diagnostics would have named a parent the code does not have.
// ranger-base-yq5bx was filed from a THIRD site that hit the same reader and
// renamed its parameter to get out of the way.
//
// The flatness was load-bearing for one reading and one only: a parent
// resolved across FILES, which is how site eleven was found —
// `bwrapTmpMount` is a package const in wallseatcache.go used in
// bwraptmp_qa_test.go. That is the package scope at the foot of the chain,
// and it is unchanged. What the chain takes away is the rest of it: a
// function-level binding is now visible to its own function (and the closures
// inside it) and to nothing else, which is what Go itself says and what the
// sites above were each paying for by hand.
//
// AMBIGUITY SURVIVES, PER SCOPE. ranger-base-sxez7's rule — a name bound to
// several literals resolves to none of them, but puts its call site IN scope
// when any of those literals is a shared temp parent — is intact and now
// reads the scope that owns the name rather than the package. The incident it
// was written for (a local `const base = "/var/tmp"` in one function against
// seven `base` yaml literals in another, which dropped a live root out of the
// census) is not ambiguous at all under the chain: each function's `base` is
// its own, so wall_helpers_test.go's root is IN by resolution rather than by
// bias. The bias is still what covers a name a single scope really does bind
// twice — `dir := "/tmp"` with a `dir = "/private/tmp"` under a GOOS switch
// is the live shape — and the control arm plants all three readings of it.
type trScope struct {
	parent *trScope
	env    map[string]string   // names this scope binds to exactly one distinct literal
	amb    map[string][]string // names this scope binds to two or more, sorted
	names  map[string]bool     // every name this scope KNOWS, the unreadable ones included
}

// trBinding is what the scope chain knows about one name. `Owned` is the
// answer that matters to trParent: a name some enclosing function knows but
// binds to no literal — a parameter, a receiver, a result, a local bound to a
// call — is read as unreadable, which is out of scope, and NOT as whatever
// the package happens to bind that name to somewhere else.
type trBinding struct {
	Lit   string   // the one literal, when Known
	Known bool     // the name resolves to exactly one literal
	Amb   []string // every literal, when the owning scope binds it to two or more
	Owned bool     // some scope in the chain knows this name
}

// lookup walks out from the innermost scope. The first scope that KNOWS the
// name answers, whether or not it can say what the name holds — that is what
// shadowing means, and a parameter shadows its package's const of the same
// name just as a local does.
func (s *trScope) lookup(name string) trBinding {
	for sc := s; sc != nil; sc = sc.parent {
		if !sc.names[name] {
			continue
		}
		b := trBinding{Owned: true, Amb: sc.amb[name]}
		if lit, ok := sc.env[name]; ok {
			b.Lit, b.Known = lit, true
		}
		return b
	}
	return trBinding{}
}

// trBinder collects one scope's string-literal bindings and, separately,
// every name it knows. The two are not the same set and the difference is
// this bead: `names` is what stops a lookup falling through to an outer
// scope, and a name with no readable literal belongs in it.
type trBinder struct {
	all   map[string][]string
	names map[string]bool
}

func newTrBinder() *trBinder {
	return &trBinder{all: map[string][]string{}, names: map[string]bool{}}
}

// know records a name this scope declares and says nothing about its value.
func (b *trBinder) know(name string) {
	if name == "" || name == "_" {
		return
	}
	b.names[name] = true
}

// bind records a name this scope declares, with its literal when the
// right-hand side is one. A non-literal right-hand side still KNOWS the name:
// `root := upgradePrivateRoot()` is the live shape and the whole point.
func (b *trBinder) bind(name string, rhs ast.Expr) {
	if name == "" || name == "_" {
		return
	}
	b.names[name] = true
	lit, ok := trLit(rhs)
	if !ok {
		return
	}
	for _, prev := range b.all[name] {
		if prev == lit {
			return
		}
	}
	b.all[name] = append(b.all[name], lit)
}

// scope splits what was collected the way ranger-base-sxez7's rule needs it:
// one literal resolves, two or more are held apart and resolve to nothing.
func (b *trBinder) scope(parent *trScope) *trScope {
	s := &trScope{parent: parent, env: map[string]string{}, amb: map[string][]string{}, names: b.names}
	for name, lits := range b.all {
		if len(lits) == 1 {
			s.env[name] = lits[0]
			continue
		}
		sort.Strings(lits)
		s.amb[name] = lits
	}
	return s
}

// trBindStmts collects the bindings a scope's own statements make, and stops
// at a nested function: a name declared inside a closure belongs to that
// closure's scope, which trFuncScope builds with this scope as its parent.
//
// Block scoping inside one function is NOT modelled, deliberately: a `dir`
// declared in an if-branch and a `dir` declared in the else-branch are read as
// one name bound twice, which is sxez7's ambiguous reading and scores the call
// site in rather than out. Modelling blocks could only ever take a root out of
// the census, which is the direction this file does not go.
func trBindStmts(b *trBinder, n ast.Node) {
	ast.Inspect(n, func(x ast.Node) bool {
		if x == nil {
			return false
		}
		switch v := x.(type) {
		case *ast.FuncLit, *ast.FuncDecl:
			return false
		case *ast.ValueSpec:
			for i, name := range v.Names {
				if i < len(v.Values) {
					b.bind(name.Name, v.Values[i])
					continue
				}
				b.know(name.Name)
			}
		case *ast.AssignStmt:
			if len(v.Lhs) == len(v.Rhs) {
				for i := range v.Lhs {
					if id, ok := v.Lhs[i].(*ast.Ident); ok {
						b.bind(id.Name, v.Rhs[i])
					}
				}
				return true
			}
			// A multi-value assignment — `declared, dark, refusal :=
			// ungrantedFixtureRoot()`. No literal to read, and the names are
			// still this scope's.
			for _, l := range v.Lhs {
				if id, ok := l.(*ast.Ident); ok {
					b.know(id.Name)
				}
			}
		case *ast.RangeStmt:
			if id, ok := v.Key.(*ast.Ident); ok {
				b.know(id.Name)
			}
			if id, ok := v.Value.(*ast.Ident); ok {
				b.know(id.Name)
			}
		}
		return true
	})
}

// trPkgScope is the foot of every chain: the package's own `const` and `var`
// declarations, across all its files, and nothing from inside a function
// body. Reading those files in sorted order is what makes an ambiguous name's
// literal list deterministic.
func trPkgScope(files map[string]*ast.File) *trScope {
	b := newTrBinder()
	paths := make([]string, 0, len(files))
	for p := range files {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		for _, d := range files[p].Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok {
				continue // a FuncDecl's body is its own scope
			}
			for _, sp := range gd.Specs {
				vs, ok := sp.(*ast.ValueSpec)
				if !ok {
					continue
				}
				for i, name := range vs.Names {
					if i < len(vs.Values) {
						b.bind(name.Name, vs.Values[i])
						continue
					}
					b.know(name.Name)
				}
			}
		}
	}
	return b.scope(nil)
}

// trFuncScope is one function's own scope over its parent's: the receiver,
// the parameters and the results — none of which has a literal the reader can
// read — plus every name the body binds outside a nested function.
//
// Type parameters are not collected. A type parameter is a type and cannot be
// a temp parent, and naming one `root` would shadow nothing this reader looks
// at; it is named here so the omission is a decision rather than a gap.
func trFuncScope(fn ast.Node, parent *trScope) *trScope {
	b := newTrBinder()
	var ftype *ast.FuncType
	var body *ast.BlockStmt
	switch v := fn.(type) {
	case *ast.FuncDecl:
		ftype, body = v.Type, v.Body
		if v.Recv != nil {
			for _, f := range v.Recv.List {
				for _, n := range f.Names {
					b.know(n.Name)
				}
			}
		}
	case *ast.FuncLit:
		ftype, body = v.Type, v.Body
	default:
		return b.scope(parent)
	}
	if ftype != nil {
		for _, fl := range []*ast.FieldList{ftype.Params, ftype.Results} {
			if fl == nil {
				continue
			}
			for _, f := range fl.List {
				for _, n := range f.Names {
					b.know(n.Name)
				}
			}
		}
	}
	if body != nil {
		trBindStmts(b, body)
	}
	return b.scope(parent)
}

// trLit unquotes a string literal, and nothing else.
func trLit(e ast.Expr) (string, bool) {
	bl, ok := e.(*ast.BasicLit)
	if !ok || bl.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(bl.Value)
	if err != nil {
		return "", false
	}
	return s, true
}

// trStr resolves an expression to the whole string it names: a literal, a
// name the scope chain binds to one literal, or a `+` chain of those.
func trStr(e ast.Expr, sc *trScope) (string, bool) {
	switch v := e.(type) {
	case *ast.BasicLit:
		return trLit(v)
	case *ast.Ident:
		b := sc.lookup(v.Name)
		return b.Lit, b.Known
	case *ast.ParenExpr:
		return trStr(v.X, sc)
	case *ast.BinaryExpr:
		if v.Op != token.ADD {
			return "", false
		}
		l, lok := trStr(v.X, sc)
		r, rok := trStr(v.Y, sc)
		if !lok || !rok {
			return "", false
		}
		return l + r, true
	}
	return "", false
}

// trHead resolves the LEADING text of an expression — the part a prefix check
// needs. `"posse-probe-" + rt.Name + "-"` is a prefix inside the namespace
// even though its tail is a runtime value (internal/posse/runtimeprobe.go),
// so the rule is stated over what the string STARTS with and not over what it
// is.
func trHead(e ast.Expr, sc *trScope) (string, bool) {
	switch v := e.(type) {
	case *ast.ParenExpr:
		return trHead(v.X, sc)
	case *ast.BinaryExpr:
		if v.Op != token.ADD {
			return "", false
		}
		return trHead(v.X, sc)
	}
	return trStr(e, sc)
}

// trIsTempDirCall reports whether e is `os.TempDir()`, which is the other
// spelling of "straight into $TMPDIR".
func trIsTempDirCall(e ast.Expr) bool {
	call, ok := e.(*ast.CallExpr)
	return ok && ewdIsSel(call.Fun, "os", "TempDir")
}

// trUnparen strips redundant parentheses.
func trUnparen(e ast.Expr) ast.Expr {
	for {
		p, ok := e.(*ast.ParenExpr)
		if !ok {
			return e
		}
		e = p.X
	}
}

// trParent reads a call's PARENT argument: whether it names a shared temp
// directory, and how it was read, for the diagnostic.
//
// Three readings, in the order that matters (see the head comment, "AN
// AMBIGUOUS PARENT IS SCORED IN, NOT OUT"):
//
//   - `os.TempDir()`, the other spelling of "straight into $TMPDIR".
//   - A string the reader resolves outright — a literal, a name the scope
//     chain binds once, or a `+` chain of those. In scope iff that string is
//     one of trTempParents.
//   - A bare name whose OWN scope binds it to SEVERAL literals, which the
//     reader refuses to resolve to any one of them. In scope if ANY of those
//     bindings is a shared temp parent, so that the next `dir = "/private/tmp"`
//     under a GOOS switch does not take its call site out of the census in
//     silence. Only the name itself, through parens: a `+` chain over an
//     ambiguous name is not read this way, because the concatenation would
//     have to come out equal to "/tmp" and no live site spells that.
//
// A name an enclosing function knows and binds to no literal at all — a
// parameter, a receiver, a result, a local bound to a call — reaches none of
// the three: lookup stops at the scope that owns it, so it is unreadable and
// OUT, which is the rule the head comment has always stated and the thing
// ranger-base-yq5bx fixed (trScope).
func trParent(e ast.Expr, sc *trScope) (string, bool) {
	if trIsTempDirCall(e) {
		return "os.TempDir()", true
	}
	if s, ok := trStr(e, sc); ok {
		if trTempParents[s] {
			return strconv.Quote(s), true
		}
		return "", false
	}
	id, ok := trUnparen(e).(*ast.Ident)
	if !ok {
		return "", false
	}
	amb := sc.lookup(id.Name).Amb
	var hits []string
	for _, s := range amb {
		if trTempParents[s] {
			hits = append(hits, strconv.Quote(s))
		}
	}
	if len(hits) == 0 {
		return "", false
	}
	return fmt.Sprintf("%s, which its own scope binds to %d different literals — %s among them",
		id.Name, len(amb), strings.Join(hits, " and ")), true
}

// trGoPkg reads one package directory's files and returns every in-scope
// os.MkdirTemp in them.
//
// parser.ParseFile applies no build constraints, so the untagged, posse_arm2
// and posse_arm3 files of internal/posse are all read by one call — which is
// what keeps this census out of the escape 2115efb1 fell into, where a fix
// was verified under one tag and the sites under another were never compiled
// (gittempdirroot_qa_test.go's head comment tells that story).
func trGoPkg(files []string) ([]trRoot, error) {
	fset := token.NewFileSet()
	parsed := map[string]*ast.File{}
	for _, p := range files {
		f, err := parser.ParseFile(fset, p, nil, 0)
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", p, err)
		}
		parsed[p] = f
	}
	pkg := trPkgScope(parsed)
	var out []trRoot
	paths := make([]string, 0, len(parsed))
	for p := range parsed {
		paths = append(paths, p)
	}
	sort.Strings(paths)
	for _, p := range paths {
		f := parsed[p]
		// One walk per file, carrying the scope a call sits in. A nested
		// function is walked with its OWN scope over this one, which is the
		// chain trScope documents: an inner closure sees its enclosing
		// function's locals, and a parameter of either shadows them.
		var walk func(n ast.Node, sc *trScope)
		walk = func(n ast.Node, sc *trScope) {
			ast.Inspect(n, func(x ast.Node) bool {
				if x == nil {
					return false
				}
				if x != n {
					switch x.(type) {
					case *ast.FuncDecl, *ast.FuncLit:
						walk(x, trFuncScope(x, sc))
						return false
					}
				}
				call, ok := x.(*ast.CallExpr)
				if !ok || !ewdIsSel(call.Fun, "os", "MkdirTemp") || len(call.Args) != 2 {
					return true
				}
				parent, inScope := trParent(call.Args[0], sc)
				if !inScope {
					return true
				}
				pos := fset.Position(call.Lparen)
				prefix, known := trHead(call.Args[1], sc)
				out = append(out, trRoot{
					File:   filepath.ToSlash(p),
					Line:   pos.Line,
					Code:   trExprText(call, fset),
					Parent: parent,
					Prefix: prefix,
					Known:  known,
				})
				return true
			})
		}
		walk(f, pkg)
	}
	return out, nil
}

// trExprText renders a call the way a diagnostic can print it: the function
// and its two argument expressions, source-spelled, with no newlines.
func trExprText(call *ast.CallExpr, fset *token.FileSet) string {
	var parts []string
	for _, a := range call.Args {
		parts = append(parts, trOneLine(a, fset))
	}
	return "os.MkdirTemp(" + strings.Join(parts, ", ") + ")"
}

// trOneLine prints one expression. A literal and a name print themselves; an
// expression the reader did not resolve prints its own source span, which is
// what tells the author which line to change.
func trOneLine(e ast.Expr, fset *token.FileSet) string {
	switch v := e.(type) {
	case *ast.BasicLit:
		return v.Value
	case *ast.Ident:
		return v.Name
	case *ast.CallExpr:
		return trOneLine(v.Fun, fset) + "(…)"
	case *ast.SelectorExpr:
		return trOneLine(v.X, fset) + "." + v.Sel.Name
	case *ast.BinaryExpr:
		return trOneLine(v.X, fset) + " " + v.Op.String() + " " + trOneLine(v.Y, fset)
	case *ast.ParenExpr:
		return "(" + trOneLine(v.X, fset) + ")"
	}
	return fmt.Sprintf("<%T at %s>", e, fset.Position(e.Pos()))
}

// ─── the Python half ─────────────────────────────────────────────────────────

// trPyCall matches a directory-making tempfile call, as a word so that
// neither `mkstemp` nor a sentence about `mkdtemp` in prose is read as one.
// The `(` is required, which is also what keeps the f-string in
// scripts/pattern-kill-census.py's own assertion ("handing mkdtemp another
// literal reds here") out of the census.
var trPyCall = regexp.MustCompile(`\b(?:tempfile\.)?(mkdtemp|TemporaryDirectory)\s*\(`)

// trPyKwarg reads one keyword argument's value: a single-quoted or
// double-quoted literal, or a bare name.
var trPyKwarg = func(kw string) *regexp.Regexp {
	return regexp.MustCompile(`\b` + kw + `\s*=\s*(?:(?:"((?:[^"\\]|\\.)*)")|(?:'((?:[^'\\]|\\.)*)')|([A-Za-z_][A-Za-z0-9_]*))`)
}

var (
	trPyPrefix = trPyKwarg("prefix")
	trPyDir    = trPyKwarg("dir")
)

// trPyAssign matches a module-level `NAME = "literal"`, which is how
// scripts/pattern-kill-census.py holds its own prefix (SELFTEST_DIR_PREFIX).
// Anchored at column 0 so a local inside a function is not read as one — a
// local is bound at the call site's own indentation and a reader that took
// both would have the same collision problem the Go half answers in
// trParent.
var trPyAssign = regexp.MustCompile(`^([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(?:(?:"((?:[^"\\]|\\.)*)")|(?:'((?:[^'\\]|\\.)*)'))\s*(?:#.*)?$`)

// trPyRoots reads one .py file and returns every in-scope mkdtemp /
// TemporaryDirectory in it.
//
// LINE-BASED AND LOOSE IN THE SAFE DIRECTION, the way mktemproot_qa_test.go's
// shell reader is. A line whose stripped text starts with `#` is prose and
// creates nothing. Everything else that names one of the two calls counts,
// including a line the interpreter would never reach; over-counting costs the
// author six characters and under-counting is the next bead in this family.
// All 7 live in-scope calls open and close on one line (MEASURED
// 2026-11-12), and a call whose arguments run past the line is read to the
// end of the line, which can only lose a `prefix=` and therefore only ever
// reds.
func trPyRoots(path string) ([]trRoot, error) {
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	lines := strings.Split(string(b), "\n")
	// env and amb split the module's string names the way a Go scope's are
	// split (trBinder), and for the same reason: a name bound twice resolves
	// to nothing, but an ambiguous `dir=` still puts its call site IN scope
	// when any of those bindings is a shared temp parent, rather than
	// dropping the root in silence (ranger-base-sxez7).
	//
	// MODULE LEVEL ONLY, and that is why the Python half never had
	// ranger-base-yq5bx's defect: trPyAssign is anchored at column 0, so a
	// binding inside a function is not read here at all and cannot be
	// mistaken for another function's local the way a Go ident was. A
	// function-local `dir` in Python is simply unresolved, which is out of
	// scope and covered by the roots floor.
	all := map[string][]string{}
	for _, line := range lines {
		m := trPyAssign.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		val, seen := m[2]+m[3], false
		for _, prev := range all[m[1]] {
			if prev == val {
				seen = true
				break
			}
		}
		if !seen {
			all[m[1]] = append(all[m[1]], val)
		}
	}
	env, amb := map[string]string{}, map[string][]string{}
	for name, vals := range all {
		if len(vals) == 1 {
			env[name] = vals[0]
			continue
		}
		sort.Strings(vals)
		amb[name] = vals
	}

	var out []trRoot
	for i, line := range lines {
		code := strings.TrimSpace(line)
		if code == "" || strings.HasPrefix(code, "#") {
			continue
		}
		loc := trPyCall.FindStringIndex(code)
		if loc == nil {
			continue
		}
		args := trPyArgs(code[loc[1]:])
		// Scope: `dir=` omitted is tempfile's own "use the default temp
		// directory", which is $TMPDIR else /tmp.
		parent, inScope := "dir= omitted", true
		if m := trPyDir.FindStringSubmatch(args); m != nil {
			val, name := m[1]+m[2], m[3]
			switch {
			case name != "":
				switch s, ok := env[name]; {
				case ok && trTempParents[s]:
					parent = "dir=" + name + " (" + strconv.Quote(s) + ")"
				case ok:
					inScope = false
				default:
					if hits := trPyTempHits(amb[name]); hits != "" {
						parent = "dir=" + name + ", which this module binds to " +
							strconv.Itoa(len(amb[name])) + " different literals — " + hits + " among them"
					} else {
						inScope = false
					}
				}
			case trTempParents[val]:
				parent = "dir=" + strconv.Quote(val)
			default:
				inScope = false
			}
		}
		if !inScope {
			continue
		}
		r := trRoot{File: filepath.ToSlash(path), Line: i + 1, Code: code, Parent: parent}
		if m := trPyPrefix.FindStringSubmatch(args); m != nil {
			if name := m[3]; name != "" {
				r.Prefix, r.Known = env[name], env[name] != ""
			} else {
				r.Prefix, r.Known = m[1]+m[2], true
			}
		} else {
			// No prefix at all. tempfile's default is `tmp`, which the
			// reaper's bare-`tmp.??????????` class globs only at mktemp's
			// template width — so this is a root outside the namespace and
			// not a root with a name someone might argue about.
			r.Prefix, r.Known = "", true
		}
		out = append(out, r)
	}
	return out, nil
}

// trPyTempHits renders the shared temp parents among an ambiguous name's
// bindings, and the empty string when none of them is one.
func trPyTempHits(vals []string) string {
	var hits []string
	for _, s := range vals {
		if trTempParents[s] {
			hits = append(hits, strconv.Quote(s))
		}
	}
	return strings.Join(hits, " and ")
}

// trPyArgs returns the argument text of a call whose opening paren has
// already been consumed, stopping at the paren that closes it. Quotes are
// tracked so a `)` inside a string literal does not end the list.
func trPyArgs(s string) string {
	depth := 1
	var quote rune
	escaped := false
	for i, c := range s {
		if escaped {
			escaped = false
			continue
		}
		switch {
		case quote != 0:
			// The flag, not a `continue` on the backslash: a bare continue
			// advances to the escaped character and then judges it, so `\'`
			// inside a single-quoted literal would close the quote and the
			// next `)` would end the argument list early.
			if c == '\\' {
				escaped = true
				continue
			}
			if c == quote {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '(' || c == '[' || c == '{':
			depth++
		case c == ')' || c == ']' || c == '}':
			depth--
			if depth == 0 {
				return s[:i]
			}
		}
	}
	return s
}

// ─── the census ──────────────────────────────────────────────────────────────

// trSources walks the tree and returns the .go files grouped by package
// directory, plus the .py files.
//
// It WALKS from a relative literal, which is what puts the pin below in the
// tree-wide class the register derives (treewidedoor_qa_test.go) — and it is
// the right reading rather than an accident of spelling: the file set is
// discovered, so a .go or .py file an unrelated bead adds joins this census
// without anyone editing it. That is the whole of what the three hand censuses
// before it did not have.
//
// `testdata` is skipped, the way ewdGoFiles skips it: a .go file under there
// is a planted fixture that no build compiles, and gittempdirroot_qa_test.go
// keeps its fixtures as raw strings rather than files for the same reason.
// MEASURED 2026-11-12: this tree holds no .go or .py file under any testdata
// directory at all, so the skip subtracts nothing today and is there for the
// day a planted fixture that does not compile would otherwise fail the
// parse.
func trSources(t *testing.T) (goPkgs map[string][]string, pys []string) {
	t.Helper()
	goPkgs = map[string][]string{}
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			n := d.Name()
			if path != "." && (strings.HasPrefix(n, ".") || n == "node_modules" || n == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !d.Type().IsRegular() {
			return nil
		}
		rel := filepath.ToSlash(path)
		switch {
		case strings.HasSuffix(rel, ".go"):
			dir := filepath.Dir(path)
			goPkgs[dir] = append(goPkgs[dir], path)
		case strings.HasSuffix(rel, ".py"):
			pys = append(pys, path)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walking the tree for Go and Python sources: %v", err)
	}
	for dir := range goPkgs {
		sort.Strings(goPkgs[dir])
	}
	sort.Strings(pys)
	return goPkgs, pys
}

// Every Go or Python temp root made straight inside a shared temp directory
// is inside posse's own temp namespace.
//
// This is the pin ranger-base-qbg7c exists for: three beads before it renamed
// the roots they found by hand and left nothing in the tree that asserts the
// property, so site eleven was found by this reader and site twelve would
// have been found by the next leak.
func TestQAEveryTempRootInTheTreeIsInPossesTempNamespace(t *testing.T) {
	t.Parallel()
	goPkgs, pys := trSources(t)

	// Reader sanity before the arms trust it. An assertion that every root
	// is in the namespace is satisfied by a walk that found none, and a walk
	// that found none is silent about it. THESE floors sit well under the live
	// counts (1029 .go files in 8 package directories, 15 .py files, MEASURED
	// 2026-11-13) so an ordinary landing does not move them; the ROOTS floor
	// at the foot of this function is exact, for the reason trGoRoots gives.
	goFiles := 0
	for _, files := range goPkgs {
		goFiles += len(files)
	}
	if goFiles < 500 || len(goPkgs) < 5 {
		t.Fatalf("the walk found %d .go file(s) in %d package directory(ies) — the walk is broken, not the tree (1029 in 8, MEASURED 2026-11-13)", goFiles, len(goPkgs))
	}
	if len(pys) < 10 {
		t.Fatalf("the walk found %d .py file(s) — the walk is broken, not the tree (15, MEASURED 2026-11-13): %v", len(pys), pys)
	}

	var roots []trRoot
	dirs := make([]string, 0, len(goPkgs))
	for dir := range goPkgs {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	for _, dir := range dirs {
		found, err := trGoPkg(goPkgs[dir])
		if err != nil {
			t.Errorf("reading %s: %v", dir, err)
			continue
		}
		roots = append(roots, found...)
	}
	for _, p := range pys {
		found, err := trPyRoots(p)
		if err != nil {
			t.Errorf("reading %s: %v", p, err)
			continue
		}
		roots = append(roots, found...)
	}

	for _, r := range roots {
		if !r.Known {
			t.Errorf("%s makes a temp root under a shared temp directory (%s) with a prefix this census cannot read:\n  %s\n"+
				"Spell the prefix as a string literal, or as a const bound to one in this function or at package level — the census resolves a name through the scope chain the call sits in (trScope) and resolves a name its own scope binds to two different literals to nothing at all. A parameter or a local bound to a call resolves nowhere, by design. A prefix nobody can read is a prefix nobody can check, and what is being checked is that it begins %q.",
				r.At(), r.Parent, r.Code, trRequired)
			continue
		}
		if strings.HasPrefix(r.Prefix, trRequired) {
			continue
		}
		t.Errorf("%s makes a temp root under a shared temp directory (%s) as\n  %s\n"+
			"  prefix: %q\n"+
			"  want:   a prefix beginning %q\n"+
			"Only scripts/reap-test-tmp.sh's posse-scratch class (glob `posse-*`, 120m grace) reaches a root of this shape, and its remover — a t.Cleanup, a TestMain, a try/finally — runs on no SIGKILL and no -timeout panic, which is how suites end on this box. A root outside the namespace is therefore collected by no class at any age, against a /tmp that hit 100%% of its 1,048,576 inodes on 2026-11-11. This hole has now been found by hand four times (ranger-base-7hyn8, -4dw7b, -w8n6w, -qbg7c); internal/treepins/temproot_qa_test.go is the census that was supposed to end that.",
			r.At(), r.Parent, r.Code, r.Prefix, trRequired)
	}

	// And the floor on the ROOTS, not just the files: a reader that silently
	// stopped recognising either call would pass every arm above.
	var gos, pyn int
	for _, r := range roots {
		if strings.HasSuffix(r.File, ".py") {
			pyn++
		} else {
			gos++
		}
	}
	// Logged as well as floored, so the numbers this file's head comment and
	// these floors rest on are re-measurable by anyone who runs the door with
	// -v, rather than being a date and a claim.
	t.Logf("in-scope temp roots: %d Go, %d Python, over %d .go files in %d package directories and %d .py files",
		gos, pyn, goFiles, len(goPkgs), len(pys))
	if gos < trGoRoots || pyn < trPyRootsN {
		t.Fatalf("the census found %d in-scope Go root(s) and %d Python root(s), want at least %d and %d (MEASURED 2026-12-27, linux, this box)\n"+
			"A root LEAVING this census is what this floor is for, and it does not care why: a reader that stopped recognising a call, a parent spelled some way trParent cannot read, or a temp root genuinely deleted all read the same here. Check the diff for a call site whose parent or prefix changed spelling; if a root really was removed, trGoRoots/trPyRootsN at the head of this file are the two lines to lower, and lowering them is a decision rather than a formality — a floor under the live count is the state this pin was in when ranger-base-sxez7 found that seven roots could leave it in silence.", gos, pyn, trGoRoots, trPyRootsN)
	}
}

// The reader and the rule, over planted sources, because an assertion that
// only ever ran over a tree that passes is a census nobody has shown can say
// no — and "it reds on a root renamed back out of the namespace" is this
// bead's own done-when.
//
// It walks nothing: the fixtures are absolute paths under t.TempDir(), so
// this arm is not in the tree-wide class and needs no door of its own (the
// shape mktemproot_qa_test.go's control arm uses next door).
func TestQATheTempRootCensusCanStillSayNo(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	write := func(name, body string) string {
		t.Helper()
		p := filepath.Join(dir, name)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
		return p
	}

	// ─── Go ───
	// Two files of one package, because resolving the parent ACROSS files is
	// what found site eleven.
	consts := write("consts.go", strings.Join([]string{
		"package probe",
		``,
		`const tmpMount = "/tmp"`,
		`const goodPrefix = "posse-probe-"`,
		`const badPrefix = "probe-"`,
		`const nonTemp = "/opt/a"`,
		"",
	}, "\n"))
	body := write("probe.go", strings.Join([]string{
		"package probe",
		``,
		`func f(parent, runtimeName string) {`,
		`	os.MkdirTemp("", "posse-a-")`,                    // 4  ok
		`	os.MkdirTemp("", "a-")`,                          // 5  RED
		`	os.MkdirTemp("/tmp", goodPrefix)`,                // 6  ok
		`	os.MkdirTemp(tmpMount, badPrefix)`,               // 7  RED, the site-11 shape
		`	os.MkdirTemp(os.TempDir(), "posse-b-")`,          // 8  ok
		`	os.MkdirTemp("/var/tmp", "c-")`,                  // 9  RED
		`	os.MkdirTemp("/private/tmp", "posse-d-")`,        // 10 ok
		`	os.MkdirTemp("", "posse-e-"+runtimeName+"-")`,    // 11 ok, head-resolved
		`	os.MkdirTemp("", "e-"+runtimeName)`,              // 12 RED, head-resolved
		`	os.MkdirTemp("", runtimeName)`,                   // 13 RED, unreadable prefix
		`	os.MkdirTemp(parent, "f-")`,                      // 14 out: parent unreadable
		`	os.MkdirTemp(someHome, "g-")`,                    // 15 out: parent unbound
		`	os.CreateTemp("", "i-")`,                         // 16 out: a FILE
		`	_ = "os.MkdirTemp(\"/tmp\", \"x\") in a string"`, // 17 out: text, not a call
		`	t.TempDir()`,                                     // 18 out: the Test*[0-9] class
		`	os.MkdirTemp(nonTemp, "k-")`,                     // 19 out: a package const, not a temp parent
		`	local := "/var/tmp"`,                             // 20
		`	os.MkdirTemp(local, "l-")`,                       // 21 RED: this function's own local
		`}`,                                                // 22
		``,                                                 // 23
		// ranger-base-yq5bx, and the pair is the whole fix: g's `root` is a
		// PARAMETER and h's is a local bound to "". Under the flat
		// package-wide map that preceded trScope, line 25 inherited h's
		// literal and was scored in under a parent of `""` it does not have
		// — which is what two live roots were doing. Line 31 is the other
		// half, and the reason the fix is a scope chain rather than "score
		// any function-declared name unknown": h's own `root` must still
		// resolve, exactly as wall_helpers_test.go's local `const
		// varTmpRoot` must.
		`func g(root string) {`,     // 24
		`	os.MkdirTemp(root, "m-")`, // 25 out: a parameter, though h binds `root` to ""
		`}`,                         // 26
		``,                          // 27
		`func h() {`,                // 28
		`	root := ""`,               // 29
		`	_ = root`,                 // 30
		`	os.MkdirTemp(root, "n-")`, // 31 RED: h's OWN root is ""
		`}`,                         // 32
		``,                          // 33
		// ranger-base-sxez7's rule, re-planted as a scope really binds a
		// name twice: a default and a GOOS override, which is the live
		// shape. Three readings to tell apart, exactly as before — both
		// bindings temp (35-38), one of them temp (41-44), neither (47-50).
		`func amb(darwin bool) {`,             // 34
		`	dir := "/tmp"`,                      // 35
		`	if darwin { dir = "/private/tmp" }`, // 36
		`	os.MkdirTemp(dir, "o-")`,            // 37 RED: two bindings, BOTH temp
		`	os.MkdirTemp("", dir)`,              // 38 RED: ambiguous PREFIX, unreadable
		`}`,                                   // 39
		``,                                    // 40
		`func half(alt bool) {`,               // 41
		`	dir := "/tmp"`,                      // 42
		`	if alt { dir = "/opt/scratch" }`,    // 43
		`	os.MkdirTemp(dir, "p-")`,            // 44 RED: two bindings, ONE temp
		`}`,                                   // 45
		``,                                    // 46
		`func nope(alt bool) {`,               // 47
		`	dir := "/opt/a"`,                    // 48
		`	if alt { dir = "/opt/b" }`,          // 49
		`	os.MkdirTemp(dir, "q-")`,            // 50 out: two bindings, NEITHER temp
		`}`,                                   // 51
		``,                                    // 52
		// Shadowing, both ways round, because "the innermost scope that
		// knows the name answers" is not the same claim as "a local is
		// preferred when it has a literal".
		`func shadow() {`,               // 53
		`	tmpMount := "/opt/elsewhere"`, // 54
		`	os.MkdirTemp(tmpMount, "r-")`, // 55 out: the local shadows the package const "/tmp"
		`}`,                             // 56
		``,                              // 57
		`func unshadow() {`,             // 58
		`	nonTemp := "/tmp"`,            // 59
		`	os.MkdirTemp(nonTemp, "s-")`,  // 60 RED: the local shadows the package const "/opt/a"
		`}`,                             // 61
		``,                              // 62
		// A closure sees its enclosing function's locals and its own
		// parameter shadows them, which is the chain and not one scope.
		`func closure() {`,           // 63
		`	base := "/tmp"`,            // 64
		`	run(func(base string) {`,   // 65
		`		os.MkdirTemp(base, "t-")`, // 66 out: the closure's own parameter
		`	})`,                        // 67
		`	run(func() {`,              // 68
		`		os.MkdirTemp(base, "u-")`, // 69 RED: the enclosing function's local
		`	})`,                        // 70
		`}`,                          // 71
		``,                           // 72
		// The chain runs one way. A binding made INSIDE a closure is that
		// closure's, so `d` here stays "/opt/a" and this root stays out;
		// were trBindStmts to walk into the FuncLit, `d` would be ambiguous
		// over "/opt/a" and "/tmp" and the root would be scored in on the
		// strength of a literal that is not in its scope.
		`func litscope() {`,      // 73
		`	d := "/opt/a"`,         // 74
		`	run(func() {`,          // 75
		`		d := "/tmp"`,          // 76
		`		_ = d`,                // 77
		`	})`,                    // 78
		`	os.MkdirTemp(d, "v-")`, // 79 out: the closure's `d` is not this scope's
		`}`,                      // 80
		"",
	}, "\n"))
	got, err := trGoPkg([]string{consts, body})
	if err != nil {
		t.Fatal(err)
	}
	type seen struct {
		line   int
		prefix string
		known  bool
	}
	var gotSeen []seen
	for _, r := range got {
		gotSeen = append(gotSeen, seen{r.Line, r.Prefix, r.Known})
	}
	wantSeen := []seen{
		{4, "posse-a-", true},
		{5, "a-", true},
		{6, "posse-probe-", true},
		{7, "probe-", true},
		{8, "posse-b-", true},
		{9, "c-", true},
		{10, "posse-d-", true},
		{11, "posse-e-", true},
		{12, "e-", true},
		{13, "", false},
		{21, "l-", true},
		{31, "n-", true},
		{37, "o-", true},
		{38, "", false},
		{44, "p-", true},
		{60, "s-", true},
		{69, "u-", true},
	}
	if fmt.Sprint(gotSeen) != fmt.Sprint(wantSeen) {
		t.Errorf("the Go reader found\n  %v\nwant\n  %v\n"+
			"The lines that must be IN are the four parent spellings, the two the head resolution reaches, this function's own local (21), another function's own local (31), the two ambiguous parents (37, 44), a local that shadows a non-temp package const (60) and a closure's reading of its enclosing function's local (69). The ones that must be OUT are a parameter (14), an unbound name (15), os.CreateTemp, a call inside a string literal, t.TempDir(), a package const that is not a temp parent (19), an ambiguous name no binding of which is one (50), a local that shadows a temp-parent package const (55), a closure's own parameter (66) and a name a closure bound that the enclosing function did not (79).\n"+
			"Lines 25 and 31 are ranger-base-yq5bx, and they are one claim in two halves: `root` is g's PARAMETER and is OUT even though h binds the same name to \"\" — the state before trScope read the package as one flat map and scored line 25 IN under a parent of `\"\"` — while h's own `root` must still resolve, because a fix that scored every function-declared name unknown would take the live local `const varTmpRoot` out of the census with it.\n"+
			"Lines 37, 44 and 50 are ranger-base-sxez7's rule and the three readings it has to tell apart, re-planted as a scope really does bind a name twice (a default and an override): `dir` is bound to \"/tmp\" and \"/private/tmp\" and is IN, to \"/tmp\" and \"/opt/scratch\" and is IN on the strength of the one binding, and to two non-temp literals and is OUT. Line 38 is the other half of that rule — an ambiguous name in a PREFIX resolves to nothing, which is unreadable and reds.", gotSeen, wantSeen)
	}
	var reds int
	for _, r := range got {
		if !r.Known || !strings.HasPrefix(r.Prefix, trRequired) {
			reds++
		}
	}
	if reds != 12 {
		t.Errorf("the Go rule reds %d of the planted roots, want 12 (lines 5, 7, 9, 12, 13, 21, 31, 37, 38, 44, 60 and 69) — a census that cannot say no is not a census", reds)
	}

	// ─── Python ───
	py := write("probe.py", strings.Join([]string{
		"import tempfile",
		``,
		`GOOD = "posse-probe-"`,
		`BAD = "probe-"`,
		`TMP = "/tmp"`,
		`ELSEWHERE = "/opt/scratch"`,
		``,
		`def f(parent):`,
		`    # tempfile.mkdtemp(prefix="in-a-comment-") creates nothing`,
		`    a = tempfile.mkdtemp(prefix="posse-a-")`,                   // 10 ok
		`    b = tempfile.mkdtemp(prefix="b-")`,                         // 11 RED
		`    c = tempfile.mkdtemp(prefix=GOOD)`,                         // 12 ok
		`    d = tempfile.mkdtemp(prefix=BAD)`,                          // 13 RED
		`    e = tempfile.mkdtemp()`,                                    // 14 RED, no prefix
		`    with tempfile.TemporaryDirectory(prefix="posse-f-") as g:`, // 15 ok
		`        pass`,
		`    h = tempfile.mkdtemp(dir=TMP, prefix="h-")`,                  // 17 RED
		`    i = tempfile.mkdtemp(dir="/var/tmp", prefix="posse-i-")`,     // 18 ok
		`    j = tempfile.mkdtemp(dir=ELSEWHERE, prefix="j-")`,            // 19 out: not a temp parent
		`    k = tempfile.mkdtemp(dir=parent, prefix="k-")`,               // 20 out: unresolved parent
		`    fd, m = tempfile.mkstemp(prefix="m-")`,                       // 21 out: a FILE
		`    n = 'tempfile.mkdtemp(prefix="n-") inside a string'`,         // 22 IN (loose, and reds)
		`    o = tempfile.mkdtemp(prefix="posse-o-")  # trailing comment`, // 23 ok
		`    p = tempfile.mkdtemp(prefix="posse-p-(1)")`,                  // 24 ok, paren in a literal
		// An escaped quote inside the literal, with a trailing comment that
		// names `dir=`. Mishandle the escape and the quote closes early, the
		// argument text runs to the end of the line, the comment's
		// `dir="/opt"` is read as this call's parent, and the root drops OUT
		// of the census silently. This is the arm that discriminates.
		`    q = tempfile.mkdtemp(prefix='posse-q\'s-')  # not dir="/opt"`,
		// ranger-base-sxez7's rule in the Python half, and the bindings sit
		// AFTER the calls that use them on purpose: trPyRoots reads every
		// module-level assignment in one pass before it reads any call, so a
		// second binding further down the file is what makes the name
		// ambiguous for a call above it, and that is the shape a rename
		// actually arrives in.
		`AMB = "/tmp"`,     // 26
		`AMB = "/var/tmp"`, // 27  both bindings are temp parents
		`HALF = "/tmp"`,    // 28
		`HALF = "/opt/b"`,  // 29  one binding is
		`NOPE = "/opt/a"`,  // 30
		`NOPE = "/opt/b"`,  // 31  neither is
		``,                 // 32
		`def g():`,         // 33
		`    r = tempfile.mkdtemp(dir=AMB, prefix="r-")`,  // 34 RED
		`    s = tempfile.mkdtemp(dir=HALF, prefix="s-")`, // 35 RED
		`    t = tempfile.mkdtemp(dir=NOPE, prefix="t-")`, // 36 out: no temp binding
		`    u = tempfile.mkdtemp(dir=TMP, prefix=AMB)`,   // 37 RED: ambiguous prefix
		"",
	}, "\n"))
	pyGot, err := trPyRoots(py)
	if err != nil {
		t.Fatal(err)
	}
	var pySeen []seen
	for _, r := range pyGot {
		pySeen = append(pySeen, seen{r.Line, r.Prefix, r.Known})
	}
	pyWant := []seen{
		{10, "posse-a-", true},
		{11, "b-", true},
		{12, "posse-probe-", true},
		{13, "probe-", true},
		{14, "", true},
		{15, "posse-f-", true},
		{17, "h-", true},
		{18, "posse-i-", true},
		{22, `n-`, true},
		{23, "posse-o-", true},
		{24, "posse-p-(1)", true},
		{25, `posse-q\'s-`, true},
		{34, "r-", true},
		{35, "s-", true},
		{37, "", false},
	}
	if fmt.Sprint(pySeen) != fmt.Sprint(pyWant) {
		t.Errorf("the Python reader found\n  %v\nwant\n  %v\n"+
			"The comment line, the mkstemp, the non-temp dir= and the unresolved dir= must be OUT; a mkdtemp inside a string literal is deliberately IN, because a line-based reader that tried to tell those apart would need a Python parse and the cost of being wrong here is six characters.\n"+
			"Lines 34-37 are ranger-base-sxez7's rule, the same three readings the Go arm above makes: an ambiguous `dir=` whose bindings include a shared temp parent is IN (34, 35), one whose bindings include none is OUT (36), and an ambiguous `prefix=` resolves to nothing and reds (37).", pySeen, pyWant)
	}
	var pyReds int
	for _, r := range pyGot {
		if !r.Known || !strings.HasPrefix(r.Prefix, trRequired) {
			pyReds++
		}
	}
	if pyReds != 8 {
		t.Errorf("the Python rule reds %d of the planted roots, want 8 (lines 11, 13, 14, 17, 22, 34, 35 and 37) — including the one with no prefix= at all, whose default is tempfile's own `tmp`", pyReds)
	}
}
