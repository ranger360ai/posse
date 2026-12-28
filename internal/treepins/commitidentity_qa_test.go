package treepins

// QA pin for ranger-base-am87g (ranger-base-8cye8's residual 1): every git
// child the shipped tree runs that can WRITE A COMMIT goes through a door that
// supplies the identity it is made under.
//
// THE MECHANISM, which internal/posse/worktree.go's three-door block states.
// A commit posse's own process writes is a child of the launcher, and a git
// child with no identity supplied takes the launching process's — on this box
// the operator's global config, and from a persona's pane that persona's seat
// render (MEASURED 2026-12-27, git 2.56.0, ranger-base-8cye8). So the field
// that says who made a commit is decided by who happened to type the command,
// which is precisely what the ruling of 2026-12-16 on ranger-base-n4wt8
// refuses: a crew commit must not carry the operator's identity unless the
// operator wrote the change. 869413b5 is the incident that started it, and
// every landing gate of that day passed it green.
//
// WHY A CENSUS AND NOT A LIST IN THE HELPER'S COMMENT, which is what
// ranger-base-8cye8 shipped and stated as its residual: the five doored call
// sites are pinned by BEHAVIOUR where the fixtures that reach them already
// live, and behaviour pins cannot see a SIXTH site. A commit-writing call
// added through plain `git` commits perfectly happily, with no error and no
// warning, under whatever identity its process runs as — the whole class is
// invisible at the call site and invisible in a green suite, which is how
// three such sites sat in the tree for the four weeks between n4wt8 and this
// bead.
//
// THE RULE IS OVER THE ARGV, not over the helper, because both shapes reach
// git: a call to one of internal/posse's git runners, and a direct
// `exec.Command("git", …)`. 21 non-test sites run git that second way today
// and every one of them is a read, so the rule has to see them or the next
// committing verb typed there is unjudged.
//
// WHAT IS DERIVED AND WHAT IS RULED. The runner set is derived (a function
// handed an argv that passes it to git, and every wrapper of one), so a
// fourth wrapper written tomorrow is censused without anyone remembering to
// add it. The identity-bearing half is derived too, and by the one property
// that cannot be faked: the door passes a RENDER CALL as the supply, where
// `git` passes nil and `gitAs` passes its own parameter through. What is
// ruled is the two vocabularies — which verbs write a commit object, and
// which options make one of them write none — and each row carries why.
//
// NON-TEST SOURCES ONLY. A fixture's own commits are the suite's business and
// several of them deliberately commit as the fixture, which is how the
// behavioural pins read a control. `scripts/queue-cutover.sh` replays commits
// carrying all six identity variables forward and is outside this walk; that
// is preservation, which is the behaviour the renders want.
//
// MEASURED 2026-12-27 on the landing that wrote this file, and the test logs
// the same line on every run so a later reader compares rather than re-derives:
// 223 git sites in 245 non-test .go files; 11 runners derived and 3 of them
// doors; 5 commit-writing sites and all five doored (the landing replay's two
// through gitAsLauncher, the generated index and the queue projection through
// gitPosseAuthored, the memory landing through gitPersonaAuthored); 4 sites
// excused by an option that writes no commit (two `merge --ff-only`, two
// `rebase --abort`); 11 argv forwards; and NOT ONE call whose verb this reader
// cannot read.
//
// RE-MEASURED 2026-12-27, later the same day (ranger-base-mznb1, ADR 0104 D1):
// 225 git sites in 250 files; the same 11 runners and 3 doors; 5 commit sites
// still all doored; 12 argv forwards; and the excused count is **2**, both of
// them `merge --ff-only`. The two `rebase --abort` sites are gone: the replay
// runs in a worktree the launcher owns and that arm discards it on the way
// out, which MEASURED takes a conflicted rebase's state with it, so there is
// no abort left to call. The arm's floor moved with the tree; `--abort` stays
// in cidNoCommitOptions, which is a claim about git and not a census.
//
// MEASURED the same day, each mutant against the arm it should red
// (scripts are in the bead's notes fragment):
//   - each of the four doored sites reverted to plain `git` reds arm 1 naming
//     that file, that line and that function, and drops the doored count to 4.
//   - without the identifier hop, 9 sites read as having a computed verb;
//     without the composer hop, 6 — and two pathspec helpers
//     (credentialHitsInCommits, credentialInCommits) are then derived as
//     runners, so their callers are read as git calls they are not. Without
//     either hop, 14.

import (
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

// cidCommitVerbs is the first ruled vocabulary: a git verb that can write a
// commit object. The value is why it is here, because "can this write a
// commit" is the one question this pin asks and a reader must be able to
// check each answer against git's own documentation.
var cidCommitVerbs = map[string]string{
	"commit":      "writes one, which is the whole of what it does",
	"commit-tree": "the plumbing form — a commit object straight from a tree, identity and all",
	"merge":       "writes a merge commit unless the merge is a fast-forward or is told not to commit",
	"rebase":      "writes every replayed commit, and `--continue` writes the one whose conflict was resolved",
	"cherry-pick": "writes the picked commit, and `--continue` the resolved one",
	"revert":      "writes the reverting commit unless told not to commit",
	"am":          "writes a commit per patch in the mailbox",
	"pull":        "a fetch and then a merge or rebase, so it writes whatever those write",
	"notes":       "a note is held in a commit on its own ref, written with the caller's identity",
	"stash":       "a stash entry is two commits on refs/stash, written with the caller's identity",
}

// cidNoCommitOptions is the second ruled vocabulary: an option that makes one
// of those verbs write no commit at all. A site carrying one is excused, and
// each row is a claim about git's behaviour.
//
// `--continue` is NOT here and must never be: it is the option that writes a
// commit whose conflict a human or a landing resolved, which is one of the
// two sites ranger-base-8cye8 doored.
var cidNoCommitOptions = map[string]string{
	"--ff-only":            "the merge is refused unless it is a fast-forward, which moves a ref and writes nothing",
	"--abort":              "undoes the operation in progress; it writes no commit (and AGENTS.md prescribes --quit over it in a shared checkout)",
	"--quit":               "drops the operation's state and leaves the tree alone",
	"--no-commit":          "applies the result to the tree and index and stops before the commit",
	"--show-current-patch": "prints the patch a stopped operation is on",
}

// cidGitOptionValues are git's own global options that take a separate
// operand, so the word after one is a VALUE and not the verb. Without this,
// `git -c core.editor=true rebase --continue` reads as the verb
// "core.editor=true" and the real verb is never seen — which is one of the two
// sites this pin exists to hold.
var cidGitOptionValues = map[string]bool{
	"-C": true, "-c": true, "--git-dir": true, "--work-tree": true,
	"--namespace": true, "--exec-path": true, "--super-prefix": true,
	"--config-env": true,
}

// cidRunnerRoot is the package whose git runners this pin resolves by name.
// The direct-exec half of the rule is tree-wide; the runner half is not,
// because a function called `git` is package-scoped and only this package has
// one.
const cidRunnerRoot = "internal/posse/"

// cidSite is one git child the tree runs, as the census reads it.
type cidSite struct {
	file, line string
	fn         string // the enclosing function, for the error message
	door       string // the runner's name, or "exec" for a direct exec.Command
	verb       string // the first argv word that is not an option or its value
	noVerb     bool   // a literal argv whose VERB is computed: unjudgeable
	forwarded  bool   // an argv with no literal in it: judged at the caller
	excuse     string // the no-commit option found in the same argv, if any
	identity   bool   // the door supplies a rendered identity
}

// cidReader reads an argv out of the syntax. TWO HOPS, and the tree is what
// asked for each of them. An IDENTIFIER is
// resolved against the enclosing function's own assignments: posse's commonest
// argv shape is `args := []string{"worktree", "remove", …}`, a conditional
// append, then `git(repo, args...)`. A CALL to a function of this package is
// resolved into that function's return expressions: the other common shape is
// a composer — `gitRaw(dir, memoryDiff("HEAD", "--")...)`,
// `gitRaw(repo, credentialLog(…)...)` — where the verb is a literal inside the
// composer and nowhere else. MEASURED 2026-12-27: without the first hop 9 of
// this tree's sites read as having no readable verb, without the second 6, and
// without either 14; with both, none do.
//
// Depth-bounded rather than visited-set-bounded, because a composer that
// appends to its own argument is both shapes at once and the bound has to hold
// for either.
type cidReader struct {
	funcs map[string]*ast.FuncDecl // every top-level func, by name, for the composer hop
}

// cidNewReader indexes the runner root's top-level functions, which is the
// composer hop's whole table. Only that root: a composer is resolved by NAME,
// and a name is package-scoped.
func cidNewReader(files map[string]*ast.File) cidReader {
	r := cidReader{funcs: map[string]*ast.FuncDecl{}}
	for rel, f := range files {
		if !strings.HasPrefix(rel, cidRunnerRoot) {
			continue
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if ok && fd.Body != nil && fd.Recv == nil {
				r.funcs[fd.Name.Name] = fd
			}
		}
	}
	return r
}

// strs flattens every string literal in an expression, descending into
// `append(…)` and `[]string{…}` so that
// `append([]string{"commit", "-m", msg, "--"}, c.Paths...)` reads as the argv
// it becomes. A non-literal is recorded as "" and holds its place, which is
// what lets the verb scan tell "the word where the verb goes is computed" from
// "the first word is a flag".
func (r cidReader) strs(e ast.Expr, scope *ast.FuncDecl, depth int) []string {
	if depth > 3 {
		return []string{""}
	}
	switch v := e.(type) {
	case *ast.BasicLit:
		if v.Kind == token.STRING {
			s, err := strconv.Unquote(v.Value)
			if err != nil {
				return []string{""}
			}
			return []string{s}
		}
	case *ast.CallExpr:
		if id, ok := v.Fun.(*ast.Ident); ok {
			if id.Name == "append" {
				var out []string
				for _, a := range v.Args {
					out = append(out, r.strs(a, scope, depth)...)
				}
				return out
			}
			if fd, ok := r.funcs[id.Name]; ok && fd.Body != nil {
				if w := r.returned(fd, depth+1); cidHasLiteral(w) {
					return w
				}
			}
		}
	case *ast.CompositeLit:
		var out []string
		for _, el := range v.Elts {
			out = append(out, r.strs(el, scope, depth)...)
		}
		return out
	case *ast.Ident:
		if scope != nil {
			if w := r.assigned(v.Name, scope, depth+1); w != nil {
				return w
			}
		}
	}
	return []string{""}
}

// returned is the flattened first return expression of fn that yields a
// literal — a composer's own argv.
func (r cidReader) returned(fn *ast.FuncDecl, depth int) []string {
	var out []string
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if out != nil {
			return false
		}
		ret, ok := n.(*ast.ReturnStmt)
		if !ok {
			return true
		}
		for _, e := range ret.Results {
			if w := r.strs(e, fn, depth); cidHasLiteral(w) {
				out = w
				return false
			}
		}
		return true
	})
	return out
}

// assigned is the flattened right-hand side of the first assignment to name
// inside fn that yields a literal, or nil. The scope is dropped from the
// recursive read, so `args = append(args, "--force")` cannot recur forever.
func (r cidReader) assigned(name string, fn *ast.FuncDecl, depth int) []string {
	var out []string
	ast.Inspect(fn.Body, func(n ast.Node) bool {
		if out != nil {
			return false
		}
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for i, lhs := range as.Lhs {
			id, ok := lhs.(*ast.Ident)
			if !ok || id.Name != name || i >= len(as.Rhs) {
				continue
			}
			if w := r.strs(as.Rhs[i], nil, depth); cidHasLiteral(w) {
				out = w
				return false
			}
		}
		return true
	})
	return out
}

// cidHasLiteral answers whether a flattened argv holds any literal at all.
func cidHasLiteral(words []string) bool {
	for _, w := range words {
		if w != "" {
			return true
		}
	}
	return false
}

// handsOnArgv answers whether a git call's argv expressions are the enclosing
// function's OWN argv, handed on: its argv parameter appears in them, and
// after flattening the word where the verb goes is the hole that parameter
// left. Both halves are needed, and the second is what the loose reading
// lacked: a helper that splices a pathspec list into a command of its own
// (`unwatchedPaths`, `credentialHitsInCommits`) also carries a list parameter
// into a git call, but its VERB is a literal it typed itself — so it is judged
// where it stands, and its callers are not git call sites at all. MEASURED
// 2026-12-27, developing this pin: without this second half narrowLag,
// credentialInCommits, missingIn, packInto, unwatchedPaths, FindLauncher,
// SessionTreesIn and appendGitExcludes were all derived as runners, and their
// call sites were reported as git calls with an unreadable verb while the
// literal verbs inside them went unread.
func (r cidReader) handsOnArgv(argv []ast.Expr, fn *ast.FuncDecl) bool {
	carries := false
	var words []string
	for _, a := range argv {
		carries = carries || cidForwardsArgv(a, fn)
		words = append(words, r.strs(a, fn, 0)...)
	}
	if !carries {
		return false
	}
	_, readable := cidVerb(words)
	return !readable
}

// cidForwardsArgv answers whether an argv expression carries the enclosing
// function's own ARGV PARAMETER — a `...string` or `[]string` it was handed.
// Such a call is a FORWARD: the words are its caller's, so the verb is judged
// at the caller, where the literal is. Every runner's own body is this shape,
// and so is every `exec.Command("git", append([]string{"-C", dir}, args...)…)`
// inside one.
//
// The distinction that matters is the TYPE of what is forwarded, and it is why
// this is not simply "the argv holds a non-literal": a scalar `verb string`
// parameter in the verb's position is a verb COMPUTED at runtime, which no
// census downstream can judge either, and arm 2 is about exactly that.
func cidForwardsArgv(e ast.Expr, scope *ast.FuncDecl) bool {
	if scope == nil {
		return false
	}
	params := map[string]bool{}
	if scope.Type.Params != nil {
		for _, p := range scope.Type.Params.List {
			isArgv := false
			switch t := p.Type.(type) {
			case *ast.Ellipsis:
				id, ok := t.Elt.(*ast.Ident)
				isArgv = ok && id.Name == "string"
			case *ast.ArrayType:
				id, ok := t.Elt.(*ast.Ident)
				isArgv = ok && id.Name == "string" && t.Len == nil
			}
			if !isArgv {
				continue
			}
			for _, n := range p.Names {
				params[n.Name] = true
			}
		}
	}
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && params[id.Name] {
			found = true
		}
		return !found
	})
	return found
}

// cidVerb reads the git verb out of a flattened argv, skipping options and the
// operands of the options that take one. ok is false when the word where the
// verb should be is not a literal — a verb computed at runtime, which no
// syntactic census can judge and which is therefore a finding of its own.
func cidVerb(words []string) (verb string, ok bool) {
	for i := 0; i < len(words); i++ {
		w := words[i]
		if w == "" {
			return "", false // computed where the verb should be
		}
		if strings.HasPrefix(w, "-") {
			if cidGitOptionValues[w] {
				i++ // its operand, literal or not
			}
			continue
		}
		return w, true
	}
	return "", true // options only, which no commit-writing form is
}

// cidExcuse is the no-commit option this argv carries, or "".
func cidExcuse(words []string) string {
	for _, w := range words {
		if _, ok := cidNoCommitOptions[w]; ok {
			return w
		}
	}
	return ""
}

// cidFuncAt is the innermost function enclosing pos, by name.
func cidFuncAt(f *ast.File, pos token.Pos) string {
	name := "(file scope)"
	best := token.Pos(0)
	ast.Inspect(f, func(n ast.Node) bool {
		fd, ok := n.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			return true
		}
		if fd.Pos() <= pos && pos <= fd.End() && fd.Pos() > best {
			best, name = fd.Pos(), fd.Name.Name
		}
		return true
	})
	return name
}

// cidDeclAt is the top-level function declaration enclosing pos, or nil —
// the scope a local argv variable is resolved in.
func cidDeclAt(f *ast.File, pos token.Pos) *ast.FuncDecl {
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if ok && fd.Body != nil && fd.Pos() <= pos && pos <= fd.End() {
			return fd
		}
	}
	return nil
}

// cidGitExec answers whether a call is `exec.Command("git", …)` or
// `exec.CommandContext(ctx, "git", …)` — the shape that reaches git without
// any of this package's runners.
func cidGitExec(c *ast.CallExpr) bool {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok || id.Name != "exec" {
		return false
	}
	var first int
	switch sel.Sel.Name {
	case "Command":
		first = 0
	case "CommandContext":
		first = 1
	default:
		return false
	}
	if len(c.Args) <= first {
		return false
	}
	lit, ok := c.Args[first].(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return false
	}
	s, err := strconv.Unquote(lit.Value)
	return err == nil && s == "git"
}

// cidExecArgv is the argv of a direct `exec.Command("git", …)` — the
// expressions after the "git" word, which is one position later in the
// context form.
func cidExecArgv(c *ast.CallExpr) []ast.Expr {
	first := 1
	if sel, ok := c.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "CommandContext" {
		first = 2
	}
	if len(c.Args) <= first {
		return nil
	}
	return c.Args[first:]
}

// cidRunner is one derived git runner: where its argv starts in its own
// parameter list, whether that parameter is variadic, and whether it supplies
// a rendered identity.
type cidRunner struct {
	argv     int // parameter index of the args list
	variadic bool
	identity bool
}

// cidRunners derives the git runners: a function that is HANDED an argv and
// passes it to git. The walk is by name, which is what makes a wrapper written
// tomorrow a member without a list to update.
//
// THE TEST IS THE FORWARD, and the looser reading was measured wrong before
// this one was written. "A function with a `[]string` parameter that reaches
// git" takes in a dozen helpers that build a fixed command of their own out of
// a pathspec list — narrowLag, credentialInCommits, missingIn, FindLauncher —
// and then reads their first list parameter as an argv, so every CALL to one
// of them looks like a git call with an unreadable verb while the real call
// inside, which has the verb as a literal, is never judged at all. A runner
// forwards the argv it was GIVEN: its own `args ...string` or `args []string`
// appears in the argv position of a git exec or of another runner's call.
// Nothing else is, and the helpers above are then censused where their own
// literal is.
//
// The argv parameter's POSITION is what the scan drops leading words by, so
// the directory, persona, context or deadline in front of it come off by what
// the signature says rather than by a count typed here: `git(dir, args…)`
// drops one and `gitPersonaAuthored(persona, dir, args…)` drops two, and
// neither number appears in this file.
//
// identity is derived by the one property no spelling can fake: the supply
// argument the runner hands gitAs/gitCaptureAs is a CALL — a render. `git`
// passes nil and `gitAs` passes its own parameter through, so neither is a
// door, and a runner that passes launcherCommitterVars(),
// launcherIdentityVars() or personaAuthoredVars(persona) is.
func cidRunners(r cidReader, files map[string]*ast.File) map[string]cidRunner {
	type decl struct {
		fn    *ast.FuncDecl
		argv  int
		vari  bool
		calls map[string]*ast.CallExpr // callee name → the call, for the supply read
		execs []*ast.CallExpr          // direct git execs in the body
	}
	decls := map[string]decl{}
	for rel, f := range files {
		if !strings.HasPrefix(rel, cidRunnerRoot) {
			continue
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil || fd.Recv != nil {
				continue
			}
			argv, variadic, ok := cidArgvParam(fd)
			if !ok {
				continue
			}
			calls := map[string]*ast.CallExpr{}
			var execs []*ast.CallExpr
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				c, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if cidGitExec(c) {
					execs = append(execs, c)
				}
				if id, ok := c.Fun.(*ast.Ident); ok {
					calls[id.Name] = c
				}
				return true
			})
			decls[fd.Name.Name] = decl{fn: fd, argv: argv, vari: variadic, calls: calls, execs: execs}
		}
	}
	runners := map[string]cidRunner{}
	for grew := true; grew; {
		grew = false
		for name, d := range decls {
			if _, done := runners[name]; done {
				continue
			}
			forwards := false
			for _, c := range d.execs {
				forwards = forwards || r.handsOnArgv(cidExecArgv(c), d.fn)
			}
			for callee, c := range d.calls {
				inner, isRunner := runners[callee]
				if !isRunner || len(c.Args) <= inner.argv {
					continue
				}
				forwards = forwards || r.handsOnArgv(c.Args[inner.argv:], d.fn)
			}
			if forwards {
				runners[name] = cidRunner{argv: d.argv, variadic: d.vari}
				grew = true
			}
		}
	}
	// And which of them supply a render.
	for name, r := range runners {
		d, ok := decls[name]
		if !ok {
			continue
		}
		for callee, i := range map[string]int{"gitAs": 0, "gitCaptureAs": 3} {
			c, ok := d.calls[callee]
			if !ok || len(c.Args) <= i {
				continue
			}
			if _, isCall := c.Args[i].(*ast.CallExpr); isCall {
				r.identity = true
				runners[name] = r
			}
		}
	}
	return runners
}

// cidArgvParam is the parameter index of a function's argv list and whether
// that parameter is variadic. A `...string` is preferred over a `[]string`,
// because gitCaptureAs takes both an `args []string` and a variadic-free
// supply and the argv is the former.
func cidArgvParam(fd *ast.FuncDecl) (idx int, variadic, ok bool) {
	if fd.Type.Params == nil {
		return 0, false, false
	}
	i := 0
	found := -1
	for _, p := range fd.Type.Params.List {
		names := len(p.Names)
		if names == 0 {
			names = 1
		}
		switch e := p.Type.(type) {
		case *ast.Ellipsis:
			if id, ok := e.Elt.(*ast.Ident); ok && id.Name == "string" {
				return i, true, true
			}
		case *ast.ArrayType:
			if id, ok := e.Elt.(*ast.Ident); ok && id.Name == "string" && e.Len == nil && found < 0 {
				found = i
			}
		}
		i += names
	}
	if found >= 0 {
		return found, false, true
	}
	return 0, false, false
}

// cidScan reads one file's git children. scope is the function a call sits
// in, which is what lets an argv built in a local variable be resolved.
func cidScan(r cidReader, fset *token.FileSet, rel string, f *ast.File, runners map[string]cidRunner) []cidSite {
	var out []cidSite
	ast.Inspect(f, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		scope := cidDeclAt(f, c.Pos())
		var door string
		var argv []ast.Expr
		switch {
		case cidGitExec(c):
			// `exec.Command("git", <argv…>)`, or the context form one
			// position later: the word after "git" starts the argv.
			door = "exec"
			argv = cidExecArgv(c)
		default:
			id, ok := c.Fun.(*ast.Ident)
			if !ok || !strings.HasPrefix(rel, cidRunnerRoot) {
				return true
			}
			r, isRunner := runners[id.Name]
			if !isRunner || len(c.Args) <= r.argv {
				return true
			}
			door = id.Name
			if r.variadic {
				argv = c.Args[r.argv:]
			} else {
				argv = c.Args[r.argv : r.argv+1]
			}
		}
		var words []string
		forwards := false
		for _, a := range argv {
			words = append(words, r.strs(a, scope, 0)...)
			forwards = forwards || cidForwardsArgv(a, scope)
		}
		s := cidSite{
			file: rel, line: itoa(fset.Position(c.Pos()).Line), fn: cidFuncAt(f, c.Pos()),
			door: door, excuse: cidExcuse(words), identity: runners[door].identity,
		}
		verb, readable := cidVerb(words)
		switch {
		case readable && cidHasLiteral(words):
			s.verb = verb
		case forwards:
			// A FORWARD: this function was handed the argv and is passing it
			// on, so the verb is judged at the caller, where the literal is.
			s.forwarded = true
		default:
			s.noVerb = true
		}
		out = append(out, s)
		return true
	})
	return out
}

func TestQAEveryCommitPosseWritesGoesThroughAnIdentityDoor(t *testing.T) {
	t.Parallel()

	fset := token.NewFileSet()
	rels := ewdGoFiles(t)
	files := map[string]*ast.File{}
	for _, rel := range rels {
		f, err := parser.ParseFile(fset, rel, nil, parser.ParseComments)
		if err != nil {
			t.Fatalf("parsing %s: %v", rel, err)
		}
		files[rel] = f
	}
	// The positive witness, under the live counts (MEASURED 2026-12-27: 245
	// non-test .go files in the tree).
	if len(files) < 100 {
		t.Fatalf("the walk read %d non-test .go files under %s — the corpus this pin censuses is not there",
			len(files), ewdCorpusRoot)
	}

	r := cidNewReader(files)
	runners := cidRunners(r, files)
	if len(runners) < 4 {
		t.Fatalf("derived %d git runner(s) %v — internal/posse has at least git, gitAs, gitRaw and the three identity doors, so a derivation finding fewer has stopped reading and every arm below is then green over whatever the tree does",
			len(runners), cidSortedRunners(runners))
	}
	if doors := cidDoors(runners); len(doors) < 3 {
		t.Fatalf("derived %d identity door(s) %v — gitAsLauncher, gitPosseAuthored and gitPersonaAuthored are three, and a derivation that finds fewer reads a doored site as an undoored one",
			len(doors), doors)
	}
	if runners["git"].identity || runners["gitAs"].identity {
		t.Errorf("the derivation reads %v as supplying an identity — `git` passes nil and `gitAs` passes its caller's parameter through, so neither decides whose commit it is and a census that thinks otherwise excuses every site in the tree",
			cidDoors(runners))
	}

	var all []cidSite
	for _, rel := range rels {
		all = append(all, cidScan(r, fset, rel, files[rel], runners)...)
	}
	if len(all) < 100 {
		t.Fatalf("found %d git child/children in %d files — the scan is not reading this tree's git calls", len(all), len(files))
	}

	// ARM 1 — every commit-writing site goes through a door.
	doored, excused, computed, forwarded := 0, 0, 0, 0
	for _, s := range all {
		if s.forwarded {
			forwarded++
			continue
		}
		if s.noVerb {
			computed++
			continue
		}
		why, writes := cidCommitVerbs[s.verb]
		if !writes {
			continue
		}
		if s.excuse != "" {
			excused++
			continue
		}
		if s.identity {
			doored++
			continue
		}
		t.Errorf("%s:%s (%s) runs `git %s` through %s, which supplies no identity.\n"+
			"  %s %s, and a git child with nothing supplied commits as whatever the LAUNCHING process is — the operator's global config on this box, or the seat render of whichever persona ran the pass (MEASURED 2026-12-27, git 2.56.0). The ruling of 2026-12-16 (ranger-base-n4wt8) is that a crew commit must not carry the operator's identity unless the operator wrote the change.\n"+
			"  Pick the door by WHO WROTE THE CONTENT (internal/posse/worktree.go's three-door block): gitPosseAuthored when posse composed the bytes, gitPersonaAuthored when a persona did and posse only commits it, gitAsLauncher when the content is a commit being replayed and git re-supplies its author. If this call cannot write a commit, it carries one of %v — add the option, or add it to cidNoCommitOptions with why.",
			s.file, s.line, s.fn, s.verb, s.door, s.verb, why, cidSortedKeys(cidNoCommitOptions))
	}
	// What it read, so a `-v` run says what the census IS and a later reader
	// can compare it to the numbers in this file's head comment rather than
	// re-deriving them by hand.
	t.Logf("%d git site(s) in %d files: %d doored commit, %d excused by a no-commit option, %d forwarded, %d with a computed verb; runners %v, doors %v",
		len(all), len(files), doored, excused, forwarded, computed, cidSortedRunners(runners), cidDoors(runners))

	// Each arm's own positive witness. "No undoored commit site" is exactly
	// what a scan that resolves nothing reports, and these three counts are
	// every route a site can leave arm 1 by.
	if doored < 5 {
		t.Errorf("the scan read %d doored commit site(s), and five sit in the tree today — the landing replay's rebase and its --continue, the generated index, the memory landing and the queue projection. A count this low means the verb scan or the door derivation has stopped resolving, and arm 1 is then an assertion about nothing.",
			doored)
	}
	if excused < 2 {
		t.Errorf("the scan excused %d site(s) on a no-commit option, and two sit in the tree today — both `merge --ff-only`, the ff arm's and the replay arm's. cidNoCommitOptions is the ruled half of this pin and a count this low means it is no longer being read.\n"+
			"  It was four until 2026-12-27: the other two were the replay arm's `rebase --abort` calls, which ADR 0104 D1 deleted. The replay runs in a worktree the launcher owns now and that arm removes it on the way out — MEASURED, `git worktree remove --force` over a tree part-way through a conflicted rebase exits 0 and takes the `rebase-merge` state with it — so there is nothing to abort. `--abort` stays in the vocabulary above because it is a claim about git and not a census of this tree.",
			excused)
	}
	// The forwards are the runners' own bodies and the sites whose argv is a
	// list built out of this reader's reach. Counted and not errored: a
	// forward IS judged, at the caller, where the literal is — but a count
	// that ran away would mean the one-hop resolution had stopped working and
	// arm 1 had quietly gone blind. 11 on 2026-12-27, of 223 sites.
	if forwarded > len(all)/4 {
		t.Errorf("%d of %d git sites forward an argv this reader cannot resolve — it followed a local declaration and a composer's return on 2026-12-27 and 11 were left, every one of them a runner's own body. A share this high means a hop has stopped resolving, and arm 1 is then judging a fraction of the tree.",
			forwarded, len(all))
	}

	// ARM 2 — and every git call whose argv IS literal carries a verb this
	// pin can read. A verb computed at runtime cannot be judged by any
	// syntactic census, so a site that grew one is a hole in arm 1 whatever
	// arm 1 reports. None existed on 2026-12-27, and posse has no reason to
	// compute one: the sites that vary a git command vary an OPTION
	// (`rebase --continue` against `--abort`) or an operand, never the verb.
	for _, s := range all {
		if !s.noVerb {
			continue
		}
		t.Errorf("%s:%s (%s) runs git through %s with a computed verb — this census reads the verb as a literal, so a commit-writing verb reaching this line is unjudged by arm 1.\n"+
			"  Spell the verb and vary the option or the operand instead, the way internal/posse/generatedindex.go varies `rebase --continue` against `--abort`.",
			s.file, s.line, s.fn, s.door)
	}
	if computed != 0 {
		t.Errorf("%d call(s) with a computed verb, and the lines above name them", computed)
	}
}

// cidDoors is the derived identity doors, sorted.
func cidDoors(runners map[string]cidRunner) []string {
	var out []string
	for name, r := range runners {
		if r.identity {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// cidSortedRunners is every derived runner, sorted, for an error message.
func cidSortedRunners(runners map[string]cidRunner) []string {
	var out []string
	for name := range runners {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}

// The two-way half: the reader has to be able to SAY NO. One planted shape per
// route a site can be judged, excused or lost by — because every arm above is
// an assertion of absence, and an absence is what a reader that resolves
// nothing reports.
func TestQATheCommitIdentityCensusCanStillSayNo(t *testing.T) {
	t.Parallel()

	const doors = `
func gitCaptureAs(limit int, dir string, args []string, supply []EnvVar) ([]byte, error) {
	_ = protocolCmd(exec.Command("git", append([]string{"-C", dir}, args...)...))
	return nil, nil
}
func git(dir string, args ...string) (string, error) { return gitAs(nil, dir, args...) }
func gitAs(supply []EnvVar, dir string, args ...string) (string, error) {
	_, _ = gitCaptureAs(0, dir, args, supply)
	return "", nil
}
func gitPosseAuthored(dir string, args ...string) (string, error) {
	return gitAs(launcherIdentityVars(), dir, args...)
}
func gitPersonaAuthored(persona, dir string, args ...string) (string, error) {
	return gitAs(personaAuthoredVars(persona), dir, args...)
}
`
	for _, tc := range []struct {
		name     string
		body     string
		wantBare int // commit-writing sites with no identity door
		wantNoVerb,
		wantDoored,
		wantExcused,
		wantForwarded int
	}{
		{"a commit through plain git", `func f() { _, _ = git("/d", "commit", "-m", "x") }`, 1, 0, 0, 0, 0},
		{"the same commit through the door", `func f() { _, _ = gitPosseAuthored("/d", "commit", "-m", "x") }`, 0, 0, 1, 0, 0},
		{"a persona door's extra leading parameter is not the verb", `func f(persona string) {
	_, _ = gitPersonaAuthored(persona, "/d", "commit", "-m", "x")
}`, 0, 0, 1, 0, 0},
		{"an append'd argv is still read", `func f(paths []string) {
	_, _ = git("/d", append([]string{"commit", "-m", "x", "--"}, paths...)...)
}`, 1, 0, 0, 0, 0},
		{"an argv declared one hop away is still read", `func f(force bool) {
	args := []string{"commit", "-m", "x"}
	if force {
		args = append(args, "--amend")
	}
	_, _ = git("/d", args...)
}`, 1, 0, 0, 0, 0},
		{"a read is not a commit", `func f() { _, _ = git("/d", "status", "--porcelain") }`, 0, 0, 0, 0, 0},
		{"a global option's value is not the verb", `func f() {
	_, _ = git("/d", "-c", "core.editor=true", "rebase", "--continue")
}`, 1, 0, 0, 0, 0},
		{"the same, doored", `func f() {
	_, _ = gitPosseAuthored("/d", "-c", "core.editor=true", "rebase", "--continue")
}`, 0, 0, 1, 0, 0},
		{"--ff-only writes no commit", `func f() { _, _ = git("/d", "merge", "--ff-only", "tip") }`, 0, 0, 0, 1, 0},
		{"--abort writes no commit", `func f() { _, _ = git("/d", "rebase", "--abort") }`, 0, 0, 0, 1, 0},
		{"a direct exec of a commit is caught too", `func f() {
	_ = protocolCmd(exec.Command("git", "-C", "/d", "commit", "-m", "x"))
}`, 1, 0, 0, 0, 0},
		{"a direct exec of a read is not", `func f() {
	_ = protocolCmd(exec.Command("git", "-C", "/d", "rev-parse", "HEAD"))
}`, 0, 0, 0, 0, 0},
		{"a computed verb is a finding of its own", `func f(verb string) { _, _ = git("/d", verb, "--continue") }`, 0, 1, 0, 0, 0},
		{"a wrapper forwarding its own argv is judged at the caller", `func f(args []string) { _, _ = git("/d", args...) }`, 0, 0, 0, 0, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			dir := t.TempDir()
			// Under the runner root, because the runner half of the rule is
			// this package's by name — the planted file has to be where the
			// real one is for the derivation to apply to it.
			rel := filepath.Join(dir, cidRunnerRoot+"x.go")
			if err := os.MkdirAll(filepath.Dir(rel), 0o755); err != nil {
				t.Fatal(err)
			}
			src := "package posse\nimport \"os/exec\"\ntype EnvVar struct{ Key, Value string }\n" +
				"func protocolCmd(c *exec.Cmd) *exec.Cmd { return c }\n" +
				"func launcherIdentityVars() []EnvVar { return nil }\n" +
				"func personaAuthoredVars(p string) []EnvVar { return nil }\n" + doors + tc.body + "\n"
			if err := os.WriteFile(rel, []byte(src), 0o644); err != nil {
				t.Fatal(err)
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, rel, nil, parser.ParseComments)
			if err != nil {
				t.Fatalf("parsing the planted source: %v", err)
			}
			// Keyed by the same relative spelling the real walk uses, so the
			// runner root prefix test reads the same way.
			key := cidRunnerRoot + "x.go"
			files := map[string]*ast.File{key: f}
			r := cidNewReader(files)
			runners := cidRunners(r, files)
			if _, ok := runners["git"]; !ok || !runners["gitPosseAuthored"].identity ||
				!runners["gitPersonaAuthored"].identity || runners["git"].identity || runners["gitAs"].identity {
				t.Fatalf("the derivation over the planted doors is wrong: runners=%v doors=%v",
					cidSortedRunners(runners), cidDoors(runners))
			}
			var bare, noVerb, doored, excused, forwarded int
			for _, s := range cidScan(r, fset, key, f, runners) {
				if s.fn != "f" {
					continue // the doors' own bodies
				}
				switch {
				case s.forwarded:
					forwarded++
					continue
				case s.noVerb:
					noVerb++
					continue
				}
				if _, writes := cidCommitVerbs[s.verb]; !writes {
					continue
				}
				switch {
				case s.excuse != "":
					excused++
				case s.identity:
					doored++
				default:
					bare++
				}
			}
			if bare != tc.wantBare || noVerb != tc.wantNoVerb || doored != tc.wantDoored ||
				excused != tc.wantExcused || forwarded != tc.wantForwarded {
				t.Errorf("read (bare=%d noVerb=%d doored=%d excused=%d forwarded=%d), want (bare=%d noVerb=%d doored=%d excused=%d forwarded=%d)",
					bare, noVerb, doored, excused, forwarded,
					tc.wantBare, tc.wantNoVerb, tc.wantDoored, tc.wantExcused, tc.wantForwarded)
			}
		})
	}
}

func cidSorted(m map[string]bool) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func cidSortedKeys(m map[string]string) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
