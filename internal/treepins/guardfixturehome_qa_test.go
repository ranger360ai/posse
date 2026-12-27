package treepins

// The tree-wide pin for ranger-base-35pnd: no test in this tree may hand a
// git child a $HOME that IS the work tree it hands that same child.
//
// THE DEFECT (ranger-base-xkf7z). A fixture repo with posse's commit guard
// installed is not inert text: a public-stamped repo's prepare-commit-msg
// calls `posse gates vuln-private-scan` on every commit, and that verb and
// its `bd --no-daemon list --json` child both cache under $HOME. Point $HOME
// at the fixture repo and those caches land INSIDE the work tree, so the next
// pin that reads the tree gets
//
//	gateschain_qa_test.go:213: the refusal leaves exactly the revert
//	  staged, got "D  b.txt\n?? .cache/"
//
// Four arm-3 pins red on a dispatched seat, 2026-12-27, which cost a seat and
// blocked the install lane outright: ADR 0092's upgrade verb runs `make test`
// at the target sha and refuses before writing anything, so while those four
// were red nothing could be installed on the box.
//
// AND THE RED DOES NOT ARRIVE WHERE A RED IS SUPPOSED TO BE CAUGHT. The hook
// guards its scan call with `command -v posse`, and ci.yml installs neither
// posse nor bd — its arm jobs are `make test-armN` over a checkout — so every
// CI leg runs no scan, writes nothing under $HOME and passes. Green on every
// leg, red on a seat that has posse on PathOutsideGates. That asymmetry is
// why prose was not enough: ranger-base-xkf7z converted the six pins that
// were red, and ranger-base-35pnd then converted 25 more sites across 14
// files — internal/posse, cmd/posse and internal/treepins — none of them red
// TODAY and every one of them one tree assertion away from it. One of those
// 25 — cmd/posse/adrcensus_qa_test.go — this census found after two hand
// passes over the tree had both missed it, which is the argument for a pin
// over a list.
//
// THE DISCRIMINATOR, one expression from the exec site and nothing resolved:
// inside one top-level declaration, the source text of a `"HOME=" + X` is
// compared against the source text of every expression that declaration hands
// git as a work tree — the element after a `"-C"` string literal in a call or
// a slice literal, or the `.Dir` of a command built from a binary whose own
// expression names git. Equal text is the defect. Nothing here type-checks,
// resolves an identifier or follows a call, on purpose: the shape is
// syntactic, the fix is syntactic, and a census that needed a loaded package
// could not run over the whole tree in a second.
//
// THE `.Dir` ARM IS NARROWED TO GIT ON A MEASUREMENT, not on taste. An arm
// that took every `cmd.Dir = X` found four sites in this tree (MEASURED
// 2026-12-27) and NONE of them was this class: a `claude auth status` and a
// `grok inspect` whose fixture home is deliberately also their cwd
// (credentialdirpin_live_test.go, skillsrules_parity_qa_test.go), a rendered
// pre-push hook run by `/bin/sh` in a scratch dir that is no git repo at all
// (pushcredential_qa_test.go), and one real member already flagged by its own
// `-C` (cmd/posse/adrcensus_qa_test.go). "$HOME is the cwd" is an ordinary
// and correct shape for a CLI that keeps its state there; what is never
// correct is $HOME being the work tree a git child is pointed at, because
// only that tree gets read back.
//
// WHAT IT CANNOT SEE, said here rather than discovered later:
//
//   - A $HOME threaded through a PARAMETER. internal/treepins' own
//     bdhookcommit_qa_test.go had exactly this defect and wears the fix
//     (`bhcEnv(home, …)`); judged syntactically, neither the broken nor the
//     fixed form says anything in the function that builds the env, because
//     the work tree is in a different declaration. A fixture that hides the
//     equality behind a helper is invisible to this pin.
//   - A work tree reached by `cmd.Dir` where the command's binary expression
//     does not name git (`exec.Command(bin, …)` with bin built elsewhere), or
//     set on a command held in a field or a struct rather than a local; and
//     any spelling of "the repo" that differs by one character from the
//     spelling $HOME gets.
//   - Anything outside a `_test.go` file.
//   - A fixture written inside a STRING, which is also why this pin does not
//     repeat a text grep's mistake: ranger-base-35pnd's census counted
//     internal/treepins/fixturegitpin_qa_test.go:1249 among its 23 sites, and
//     that line is a synthetic source in a census table, not a fixture. A
//     parser reads it as a string literal and says nothing — the same reason
//     this file's own table below is invisible to the walk above.
//
// Those are the reasons this pin is a floor and not a proof. A fixture whose
// git children cache in the tree they read is still a defect when spelled a
// way the census cannot see.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// gfhFinding is one site: the file, the line of the `"HOME=" + X`, the
// declaration it sits in, and the text both sides agreed on.
type gfhFinding struct {
	file string
	line int
	decl string
	expr string
}

func TestQANoTestFixturePointsHomeAtTheWorkTreeItHandsGit(t *testing.T) {
	t.Parallel()

	var files []string
	// A directory enumeration rooted at a relative path: the file set is the
	// tree's and not a list in this test, so a test file added tomorrow is
	// judged without anyone registering it here.
	if err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "testdata":
				if path != "." {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if strings.HasSuffix(path, "_test.go") {
			files = append(files, path)
		}
		return nil
	}); err != nil {
		t.Fatalf("walk: %v", err)
	}
	if len(files) < 100 {
		t.Fatalf("the walk found %d test files — it measured a tree this is not, so a green run would prove nothing", len(files))
	}

	var findings []gfhFinding
	for _, path := range files {
		src, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		found, err := gfhCensus(path, src)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		findings = append(findings, found...)
	}

	if len(findings) == 0 {
		return
	}
	var b strings.Builder
	for _, fnd := range findings {
		b.WriteString("\n  " + fnd.file + ":" + strconv.Itoa(fnd.line) + " (" + fnd.decl +
			"): HOME is " + fnd.expr + ", which this declaration also hands git as a work tree")
	}
	t.Errorf("%d fixture(s) point $HOME at the very work tree they hand git. "+
		"An installed commit guard caches under $HOME, so those caches land in the tree the fixture reads "+
		"(ranger-base-xkf7z, ranger-base-35pnd). Give the children a scratch $HOME: internal/posse's "+
		"guardFixtureHome(t) in that package, a t.TempDir() of its own elsewhere.%s", len(findings), b.String())
}

// gfhCensus is the whole judgement over one file's source, taken apart from
// the walk so TestQAGuardFixtureHomeCensusCanStillSayNo can hand it sources
// that are not in this tree. A parse error is returned, never swallowed: a
// census that silently skipped a file it could not read would report zero
// findings over the one file most worth reading.
func gfhCensus(path string, src []byte) ([]gfhFinding, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, src, 0)
	if err != nil {
		return nil, err
	}
	text := func(e ast.Expr) string {
		return strings.Join(strings.Fields(string(src[fset.Position(e.Pos()).Offset:fset.Position(e.End()).Offset])), " ")
	}
	var findings []gfhFinding
	for _, d := range f.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		trees, homes := gfhScan(fd.Body, text)
		for _, h := range homes {
			if !trees[h.expr] {
				continue
			}
			findings = append(findings, gfhFinding{
				file: path,
				line: fset.Position(h.pos).Line,
				decl: fd.Name.Name,
				expr: h.expr,
			})
		}
	}
	return findings, nil
}

// gfhHome is one `"HOME=" + X`: the source text of X and where the + is.
type gfhHome struct {
	expr string
	pos  token.Pos
}

// gfhScan walks one declaration and returns the work trees it hands git, by
// source text, and every $HOME it composes. Both halves are collected from
// the WHOLE body, nested func literals included: a fixture's git runner is
// almost always a closure over the repo the enclosing function made, so
// scoping this any tighter would see neither side of the defect.
func gfhScan(body *ast.BlockStmt, text func(ast.Expr) string) (map[string]bool, []gfhHome) {
	trees := map[string]bool{}
	var homes []gfhHome
	// gitCmd: locals assigned an exec.Command whose BINARY expression names
	// git. `cmd := exec.Command("git", …)`, `exec.Command(gitBin, …)` and
	// `exec.Command(filepath.Join(binDir, "git"), …)` all qualify; a command
	// built from `bin`, `"claude"` or `"/bin/sh"` does not. See the `.Dir`
	// paragraph in the head comment for why that distinction is the pin.
	gitCmd := map[string]bool{}
	note := func(list []ast.Expr) {
		for i, e := range list {
			if i+1 >= len(list) {
				break
			}
			if lit, ok := e.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil && s == "-C" {
					trees[text(list[i+1])] = true
				}
			}
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.CallExpr:
			note(x.Args)
		case *ast.CompositeLit:
			note(x.Elts)
		case *ast.AssignStmt:
			if len(x.Lhs) == len(x.Rhs) {
				for i, lhs := range x.Lhs {
					if id, ok := lhs.(*ast.Ident); ok {
						if call, ok := x.Rhs[i].(*ast.CallExpr); ok && gfhIsExecCommand(call) && len(call.Args) > 0 {
							gitCmd[id.Name] = strings.Contains(strings.ToLower(text(call.Args[0])), "git")
						}
					}
					sel, ok := lhs.(*ast.SelectorExpr)
					if !ok || sel.Sel.Name != "Dir" {
						continue
					}
					if base, ok := sel.X.(*ast.Ident); ok && gitCmd[base.Name] {
						trees[text(x.Rhs[i])] = true
					}
				}
			}
		case *ast.BinaryExpr:
			if x.Op != token.ADD {
				return true
			}
			lit, ok := x.X.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			if s, err := strconv.Unquote(lit.Value); err != nil || s != "HOME=" {
				return true
			}
			homes = append(homes, gfhHome{expr: text(x.Y), pos: x.OpPos})
		}
		return true
	})
	return trees, homes
}

// gfhIsExecCommand answers whether a call builds a command: `exec.Command` or
// `exec.CommandContext`, by selector text alone.
func gfhIsExecCommand(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "exec" && (sel.Sel.Name == "Command" || sel.Sel.Name == "CommandContext")
}

// The census can still say no — and still say yes. A pin whose whole output
// over a clean tree is "nothing found" is a pin that cannot tell a working
// matcher from a broken one, so every arm of gfhScan is exercised here
// against source this tree does not contain. The reject cases are the live
// shapes the narrowing above was measured on; the accept cases are the two
// spellings ranger-base-xkf7z and ranger-base-35pnd actually found, plus the
// `cmd.Dir` spelling continuewall_qa_test.go's shim runner used.
func TestQAGuardFixtureHomeCensusCanStillSayNo(t *testing.T) {
	t.Parallel()

	for _, tc := range []struct {
		name string
		src  string
		want bool
	}{{
		name: "the found shape: HOME is the -C argument, in a slice literal",
		src: `func f(t *testing.T) {
			repo := gitTempDir(t)
			base := []string{"PATH=" + outside, "HOME=" + repo}
			cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
			cmd.Env = base
		}`,
		want: true,
	}, {
		name: "the found shape: HOME is the -C argument, passed directly",
		src: `func f(t *testing.T) {
			repo := gitTempDir(t)
			cmd := exec.Command("git", "-C", repo, "init", "-q")
			cmd.Env = []string{"HOME=" + repo}
		}`,
		want: true,
	}, {
		name: "the cmd.Dir spelling, over a git binary built from a path",
		src: `func f(t *testing.T) {
			repo := gitTempDir(t)
			cmd := exec.Command(filepath.Join(binDir, "git"), args...)
			cmd.Dir = repo
			cmd.Env = []string{"HOME=" + repo}
		}`,
		want: true,
	}, {
		name: "the -C and the HOME in different closures of one declaration",
		src: `func f(t *testing.T) {
			repo := gitTempDir(t)
			env := func() []string { return []string{"HOME=" + repo} }
			git := func(args ...string) { 
				cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
				cmd.Env = env()
			}
			git("init")
		}`,
		want: true,
	}, {
		name: "the fix: a scratch HOME of its own",
		src: `func f(t *testing.T) {
			repo := gitTempDir(t)
			base := []string{"PATH=" + outside, "HOME=" + guardFixtureHome(t)}
			cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
			cmd.Env = base
		}`,
		want: false,
	}, {
		name: "the fix: a hoisted scratch HOME, reused across calls",
		src: `func f(t *testing.T) {
			repo := gitTempDir(t)
			fixtureHome := guardFixtureHome(t)
			git := func(args ...string) {
				cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
				cmd.Env = []string{"HOME=" + fixtureHome}
			}
			git("init")
		}`,
		want: false,
	}, {
		name: "a non-git child whose cwd is deliberately its own fixture home",
		src: `func f(t *testing.T, home string) bool {
			cmd := exec.Command("claude", "auth", "status", "--json")
			cmd.Env = append(os.Environ(), "HOME="+home)
			cmd.Dir = home
			out, _ := cmd.Output()
			return len(out) > 0
		}`,
		want: false,
	}, {
		name: "a rendered hook run by sh in a scratch dir that is no repo",
		src: `func f(t *testing.T) {
			dir := t.TempDir()
			cmd := exec.Command("/bin/sh", filepath.Join(dir, "pre-push"), "origin", url)
			cmd.Dir = dir
			cmd.Env = []string{"PATH=" + path, "HOME=" + dir}
		}`,
		want: false,
	}, {
		name: "a different directory, one identifier over",
		src: `func f(t *testing.T) {
			repo := gitTempDir(t)
			wt := filepath.Join(t.TempDir(), "session")
			cmd := exec.Command("git", "-C", wt, "status")
			cmd.Env = []string{"HOME=" + repo}
		}`,
		want: false,
	}, {
		name: "the blind spot this pin declares: HOME threaded through a parameter",
		src: `func env(home string) []string {
			return []string{"HOME=" + home}
		}

		func f(t *testing.T) {
			repo := t.TempDir()
			cmd := exec.Command("git", "-C", repo, "status")
			cmd.Env = env(repo)
		}`,
		want: false,
	}} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			found, err := gfhCensus("synthetic_test.go", []byte("package p\n\n"+tc.src+"\n"))
			if err != nil {
				t.Fatalf("the synthetic source did not parse, so this cell measured nothing: %v", err)
			}
			if got := len(found) > 0; got != tc.want {
				t.Errorf("census reported %d finding(s) (%v), want reported=%v:\n%s", len(found), found, tc.want, tc.src)
			}
		})
	}
}
