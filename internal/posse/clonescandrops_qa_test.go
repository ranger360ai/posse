//go:build posse_arm2

package posse

// QA pins for ranger-base-ds3m9 — the clone scan's printed scope is a CENSUS
// now, not a hand-written list of clauses.
//
// WHY A CENSUS, and why the fourth clause was the last one worth typing by
// hand. The scope sentence reportUndeclared prints is a list of the walk's
// blind spots, derived from nothing. Four separate readers have now found a
// class missing from it, each by reading clonescan.go and typing what they
// saw:
//
//	ranger-base-vtkv6   2 of the descent's silent skips (a dot-prefixed entry,
//	                    a symlink to a directory)
//	ranger-base-5a9m3   the 3rd (the descent stops at a working tree), from the
//	                    ranger-base-r20gf verify
//	ranger-base-ds3m9   the 4th, from the ranger-base-3d315 verify: a nested
//	                    `clone_roots:` entry recorded as "already walked", a
//	                    claim false by exactly that root's own depth
//
// The three pins 5a9m3 landed are good pins — they assert literal substrings
// of the scope string, which is what a pin over a printed claim is for. It is
// also the whole of the problem: the completeness of that list is a property
// of how carefully the last reader read ScanClones, and no assertion over its
// text can notice a fifth omission. A fifth clause typed the same way is not
// the fix; this file is.
//
// THE RULE, and it is the shape ranger-base-ldpxm took for the same reason one
// bead earlier (a ban plus a priced register, after ~140 lines of clause rule
// could not be tuned into holding): every BRANCH in the root list and in the
// descent is named in csdDrops with either the printed clause that tells a
// reader about it, or a price — a sentence from a human saying why the reader
// does not need to know. A branch with no row reds. A row matching no branch
// reds. A row whose printed clause is no longer a string this report prints
// reds. So the thing that goes stale is the thing that fails, and the fifth
// omission cannot land silently: the branch that makes it has to be written,
// and writing it reds this pin until somebody prices it.
//
// AND THE SECOND ARM IS WHY THE FIRST IS NOT A SPELLING EXERCISE. A census
// over branches in two named functions is evaded by one move — put the
// decision in a helper and the branch disappears from both functions. So every
// FUNCTION those two call is priced too (csdCallees), with a line saying what
// it can and cannot drop. A new helper reds this pin whatever its body does,
// which is the point: the row is written by the person who wrote the helper,
// at the moment they still know whether it drops anything.
//
// WHAT IT CANNOT SEE, said out loud because this file's whole subject is a
// coverage claim that overstated itself:
//
//   - A drop one level further out. cloneScanRoots is handed its config by
//     YamlList and the report is rendered by reportUndeclared; a `clone_roots:`
//     entry lost in the YAML reader, or a Skip the renderer declines to print,
//     is outside this census. The renderer half has one pin here (arm 3: the
//     line that prints every root's reason) and the parser half has none.
//   - WHETHER A CLAUSE IS TRUE. This pin asks that each branch be accounted
//     for, never that the account is accurate — "already walked" would have
//     passed every arm of it. That question is the behaviour pins' in
//     clonescan_qa_test.go, one per class, and it is why those stay.
//   - PROSE. The comments in clonescan.go and hookfresh.go that explain these
//     branches are not read here. A row's clause has to be a string the
//     report PRINTS, not a sentence about it, which is the one distinction
//     that made the fourth class findable at all.

import (
	"bytes"
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"sort"
	"strings"
	"testing"
)

// The two files: the one that decides, and the one that tells the reader.
const (
	csdDeciderFile = "clonescan.go"
	csdReportFile  = "hookfresh.go"
)

// The two functions whose branches are the census. `walk` is the closure
// inside ScanClones, so ScanClones covers both it and the root loop that
// drives it.
var csdFuncs = []string{"cloneScanRoots", "ScanClones"}

// csdDrop is one priced row: a branch in one of those functions, keyed by the
// function and the whole `if` head — its init statement and its condition,
// whitespace-collapsed, so a reflow or a re-indent does not red the pin and a
// REWORDING of the condition does. That is the sensitivity a register wants:
// the row prices the decision, so changing the decision re-prices the row.
type csdDrop struct {
	fn   string
	cond string
	// says are the printed clauses that tell a reader about this branch —
	// each a substring of a string literal this report actually prints, in
	// the file named by `in`. Empty when nothing printed says anything
	// about it, which is what `why` then has to justify.
	says []string
	in   string
	why  string
}

// csdDrops is the whole register. Every row below was priced by hand, at the
// cost of one sentence; what the rows BUY is that a branch nobody priced is a
// red test and not a fifth reader's finding.
var csdDrops = []csdDrop{
	// ── the root list ───────────────────────────────────────────────────
	{
		fn:   "cloneScanRoots",
		cond: `dir == ""`,
		why: "drops a `clone_roots:` entry that names no directory at all — an empty or whitespace-only list item. " +
			"The reader does not need to know because there is no directory here for them to believe was walked: a row reading " +
			"`(config clone_roots:; NOT walked — )` would be the report inventing a root nobody typed.",
	},
	{
		fn:   "cloneScanRoots",
		cond: "samePath(r.Dir, dir)",
		why: "drops a SECOND SPELLING of a root already in the list. The reader does not need to know because the row that " +
			"remains carries this entry's verdict too — walked, or whatever its skip reason is — so every belief they take from " +
			"the line is true of this spelling as well. What is lost is only that two spellings were typed, which is not a fact " +
			"about coverage.",
	},
	{
		fn:   "cloneScanRoots",
		cond: `r.Skip == "" && underSameDir(r.Dir, dir)`,
		says: []string{"leaving at most %d of the descent's %d levels for its own subtree"},
		in:   csdDeciderFile,
		why: "THE FOURTH CLASS (ranger-base-ds3m9). A root nested inside an earlier one is not walked as a root, so its subtree " +
			"is reached only as far as the OUTER root's remaining depth. The row says that shortfall in levels now; it said " +
			"\"already walked\" until this bead, which is the one sentence on that line an operator acts on and was false by " +
			"exactly this root's own depth.",
	},
	{
		fn:   "cloneScanRoots",
		cond: "st, err := os.Stat(dir); err != nil",
		says: []string{"absent — no such directory"},
		in:   csdDeciderFile,
		why:  "a root that is not there. Recorded rather than dropped, because a dropped root is a root the reader believes was walked.",
	},
	{
		fn:   "cloneScanRoots",
		cond: "!st.IsDir()",
		says: []string{"not a directory"},
		in:   csdDeciderFile,
		why:  "a root that is a file or a device. Same reason, same row.",
	},
	{
		fn:   "cloneScanRoots",
		cond: "wt, err := a.WorktreeRoot(); err != nil",
		in:   csdDeciderFile,
		why: "the session worktree root could not be resolved — a `worktrees:` config error loud enough to refuse a launch. It IS " +
			"reported: the row's reason is that error's own text, printed verbatim on the roots line, so there is no literal of " +
			"ours here for `says` to name. The arm deliberately invents no default, because the launcher would not have used one " +
			"either.",
	},

	// ── the descent ─────────────────────────────────────────────────────
	{
		fn:   "ScanClones",
		cond: "s.Capped",
		says: []string{"the walk STOPPED at %d entries, so this reading is partial"},
		in:   csdReportFile,
		why:  "the entry cap has already been hit, so every later call returns without reading. The clause says the whole reading is partial.",
	},
	{
		fn:   "ScanClones",
		cond: `gitEntryPresent(filepath.Join(dir, ".git"))`,
		says: []string{"stopping the descent at a working tree"},
		in:   csdReportFile,
		why: "THE THIRD CLASS (ranger-base-5a9m3). A working tree ends the descent — below it is the repo's own content, which " +
			"holds no clone of anyone's and would be the whole cost of this walk — so a clone buried inside another clone's tree, " +
			"or under a root that is itself a checkout, is unreached.",
	},
	{
		fn:   "ScanClones",
		cond: "seenTree[dir]",
		why: "drops a SECOND VISIT to one working tree, which happens when two roots both reach it. The reader does not need to " +
			"know because the tree is in the report under its repo's row either way; counting it twice is what would mislead them, " +
			"since the one number here a reader does arithmetic with would otherwise be a function of how the roots were spelled.",
	},
	{
		fn:   "ScanClones",
		cond: "_, ok := byRepo[repo]; !ok",
		why: "drops nothing. It keeps `order` at the walk order of first sighting, so the repo rows are deterministic; both arms " +
			"record the tree.",
	},
	{
		fn:   "ScanClones",
		cond: "depth >= cloneScanMaxDepth",
		says: []string{"depth %d"},
		in:   csdReportFile,
		why: "the depth budget. Named as a NUMBER in the scope rather than as prose, which is what lets a reader see that a tree " +
			"deeper than this is a shortfall rather than deduce it — and, since this bead, what a nested root's own row is priced " +
			"against.",
	},
	{
		fn:   "ScanClones",
		cond: "err != nil",
		says: []string{"directory path(s) under them could NOT be read, starting at %s"},
		in:   csdReportFile,
		why: "a directory this process cannot open — a permission the uid does not have, or a path outside a caged seat's wall. " +
			"A directory the walk could not open is a repo it cannot rule out, so swallowing one would make a caged seat read " +
			"exactly like a box with no clones on it.",
	},
	{
		fn:   "ScanClones",
		cond: `!e.IsDir() || strings.HasPrefix(e.Name(), ".")`,
		says: []string{
			"not entering a dot-prefixed directory entry",
			"not following a symlink to a directory",
		},
		in: csdReportFile,
		why: "THE FIRST TWO CLASSES (ranger-base-vtkv6), and they are one branch: `e.IsDir()` reads the DIRENT's type, so a symlink " +
			"to a directory is false here and is never followed — deliberate, because a root the operator names may link back into " +
			"itself and a scan that is a verdict on coverage must not be the one thing on the box that loops. Two clauses for one " +
			"condition, because a reader who finds a tree behind a link is asking a different question from one who finds it under " +
			"a dot-prefixed directory.",
	},
	{
		fn:   "ScanClones",
		cond: "s.Entries > cloneScanMaxEntries",
		says: []string{"the walk STOPPED at %d entries, so this reading is partial"},
		in:   csdReportFile,
		why: "the cap being reached, as opposed to having been reached — a root is an operator's string and `~` is a legal value " +
			"for it. The same clause reports both.",
	},
	{
		fn:   "ScanClones",
		cond: "!walk(child, depth+1)",
		says: []string{"directory path(s) under them could NOT be read, starting at %s"},
		in:   csdReportFile,
		why: "drops nothing: it is the RECORDING arm for the failed ReadDir above. walk's one false answer is a directory it could " +
			"not open, and this is where that becomes an Unreadable entry rather than a silence.",
	},
	{
		fn:   "ScanClones",
		cond: `s.Roots[i].Skip != ""`,
		why: "declines to walk a root that already carries a reason. The reader does not need to know separately because that root " +
			"is in Roots with its reason and the roots line prints it; this arm is what keeps a recorded root from being walked " +
			"anyway, which would make its row a lie in the other direction.",
	},
	{
		fn:   "ScanClones",
		cond: "!walk(s.Roots[i].Dir, 0)",
		says: []string{"unreadable — this process cannot open it"},
		in:   csdDeciderFile,
		why: "a ROOT that could not be read gets its reason on its own row, which is also why it is not counted among the " +
			"unreadable paths below — it would be in the report twice.",
	},
}

// csdCallees prices every function the two census functions call. It is what
// keeps the branch census from being evaded by the one obvious move: a
// decision taken inside a helper is a branch neither function has.
//
// One line each, and the line says what it can DROP — because that is the
// question, not what it returns.
var csdCallees = map[string]string{
	// cloneScanRoots
	"strings.TrimSpace":   "trims a config string; drops nothing but whitespace, and the empty result is the priced `dir == \"\"` branch",
	"ExpandTilde":         "spells `~`; no decision",
	"absResolve":          "Abs + resolveExisting; no decision, and the resolution is what makes the containment tests below answer about directories rather than spellings",
	"samePath":            "identity, by string then by inode; it ANSWERS the duplicate-spelling branch and takes no decision of its own",
	"underSameDir":        "containment, by string then by an identity climb; it answers the nested-root branch and takes no decision of its own",
	"cloneScanNestedSkip": "builds the nested root's reason, including the depth arithmetic; it never drops a root — the branch that drops it is priced above — and its own three arms are pinned in clonescan_qa_test.go",
	"os.Stat":             "the absent/not-a-directory reading; both outcomes are priced branches",
	"st.IsDir":            "the second half of that reading",
	"a.WorktreeRoot":      "resolves the one root nobody configures; its error is a priced branch",
	"err.Error":           "the text of that error, printed as the row's reason",
	"YamlList":            "reads `clone_roots:`. THE RESIDUAL this file names in its head comment: an entry this reader loses is a root neither census ever sees",
	"add":                 "the closure every root goes through; its branches ARE the cloneScanRoots half of the register",
	"append":              "builds the slices; no decision",
	// ScanClones
	"a.cloneScanRoots":  "the root list, censused above",
	"walk":              "the descent; its branches ARE the ScanClones half of the register",
	"os.ReadDir":        "the one read of a directory's entries; its failure is a priced branch",
	"e.IsDir":           "the DIRENT's type — the symlink half of the entry branch",
	"e.Name":            "the entry's name — the dot-prefix half",
	"strings.HasPrefix": "that same test; no decision of its own",
	"filepath.Join":     "builds child paths; no decision",
	"gitEntryPresent":   "is there a `.git` here — it answers the working-tree stop and takes no decision of its own",
	"repoRootOfTree":    "a working tree to the repo posse would install into, so thirty linked worktrees are one row; it drops no TREE, only the distinction between them, and the row keeps every tree it merged",
	"sort.Strings":      "orders the repo rows; no decision",
}

func csdNorm(s string) string { return strings.Join(strings.Fields(s), " ") }

// csdParse reads one file of this package. Named files and no enumeration: the
// subject is two functions and the report that renders them, so a .go file
// added to this package cannot red this pin.
func csdParse(t *testing.T, name string) (*token.FileSet, *ast.File) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, nil, 0)
	if err != nil {
		t.Fatalf("%s: %v — this pin reads that file by name", name, err)
	}
	return fset, f
}

// csdIfHead renders an `if` the way the register keys it: the init statement
// and the condition, whitespace-collapsed.
func csdIfHead(fset *token.FileSet, s *ast.IfStmt) string {
	var b bytes.Buffer
	if s.Init != nil {
		printer.Fprint(&b, fset, s.Init)
		b.WriteString("; ")
	}
	printer.Fprint(&b, fset, s.Cond)
	return csdNorm(b.String())
}

// csdPrinted is every string this file's source spells as a literal — the
// strings a reader can actually be shown, as against the comments about them.
func csdPrinted(f *ast.File) []string {
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
			out = append(out, lit.Value)
		}
		return true
	})
	return out
}

// THE CENSUS. Every branch priced, every row live, every clause a string the
// report prints.
func TestQAEveryCloneScanDropIsNamedInTheReportOrPriced(t *testing.T) {
	t.Parallel()
	fset, decider := csdParse(t, csdDeciderFile)
	_, report := csdParse(t, csdReportFile)

	printed := map[string][]string{
		csdDeciderFile: csdPrinted(decider),
		csdReportFile:  csdPrinted(report),
	}

	// ARM 1: every branch in the two functions is priced.
	type branch struct {
		fn, cond string
		line     int
	}
	var found []branch
	seenFunc := map[string]bool{}
	for _, d := range decider.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok {
			continue
		}
		var want bool
		for _, n := range csdFuncs {
			if fn.Name.Name == n {
				want = true
			}
		}
		if !want || fn.Body == nil {
			continue
		}
		seenFunc[fn.Name.Name] = true
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			if s, ok := n.(*ast.IfStmt); ok {
				found = append(found, branch{fn.Name.Name, csdIfHead(fset, s), fset.Position(s.Pos()).Line})
			}
			return true
		})
	}
	for _, n := range csdFuncs {
		if !seenFunc[n] {
			t.Fatalf("%s declares no %s — this census is reading nothing, and a renamed function is exactly how it would go quiet", csdDeciderFile, n)
		}
	}
	// A floor beside the two-function check, because a parse that found the
	// functions and no branches would pass every other arm of this pin.
	if len(found) < 15 {
		t.Fatalf("the census found %d branches in %v, which is too few to be those two functions — the walk is not reading what it claims", len(found), csdFuncs)
	}

	priced := map[int]bool{}
	for _, b := range found {
		idx := -1
		for i, row := range csdDrops {
			if row.fn == b.fn && row.cond == b.cond {
				idx = i
				break
			}
		}
		if idx < 0 {
			t.Errorf("%s:%d — %s has a branch `%s` that no row of csdDrops prices.\n"+
				"— This is the census ranger-base-ds3m9 put here instead of a fifth hand-written clause. A branch in the root "+
				"list or the descent either DROPS something a reader of the hook wall report would otherwise believe was looked "+
				"at, in which case name the printed clause that tells them (and add it to reportUndeclared's scope if there is "+
				"none), or it drops nothing a reader needs, in which case add a row saying so in a sentence. Four readers have "+
				"found four separate omissions in that one printed sentence; the fifth is this branch unless you price it.",
				csdDeciderFile, b.line, b.fn, b.cond)
			continue
		}
		priced[idx] = true
	}

	// ARM 2: no row outlived its branch. A stale row is how a register
	// becomes the thing it replaced — prose about code that moved on.
	var stale []string
	for i, row := range csdDrops {
		if !priced[i] {
			stale = append(stale, row.fn+": "+row.cond)
		}
	}
	sort.Strings(stale)
	for _, s := range stale {
		t.Errorf("csdDrops prices a branch %q that is not in %s any more: re-price it against what the code says now, or take the row out — a row matching nothing is a claim this pin stops checking", s, csdDeciderFile)
	}

	// ARM 3: every clause a row names is a string this report PRINTS, in the
	// file the row names — not a comment about it, which is the distinction
	// that made the fourth class findable at all.
	for _, row := range csdDrops {
		for _, says := range row.says {
			if row.in == "" {
				t.Errorf("csdDrops row %q names the clause %q and no file to find it in", row.cond, says)
				continue
			}
			var ok bool
			for _, lit := range printed[row.in] {
				if strings.Contains(lit, says) {
					ok = true
					break
				}
			}
			if !ok {
				t.Errorf("csdDrops prices %s's branch `%s` as reported by the clause %q, and no string literal in %s contains it: "+
					"the report has stopped saying it, or it was reworded — either way that branch is now an unreported drop, "+
					"which is what this whole file is about",
					row.fn, row.cond, says, row.in)
			}
		}
		if len(row.says) == 0 && strings.TrimSpace(row.why) == "" {
			t.Errorf("csdDrops row `%s` names no printed clause and gives no price: one or the other is the whole rule here", row.cond)
		}
	}

	// ARM 4: the one line that carries every root's reason to the reader. The
	// Skip rows above are priced on literals in clonescan.go; this is what
	// says those literals are printed at all, and a report that stopped
	// printing them would pass arms 1 to 3 intact.
	var rendersSkip bool
	for _, lit := range printed[csdReportFile] {
		if strings.Contains(lit, "NOT walked") {
			rendersSkip = true
		}
	}
	if !rendersSkip {
		t.Errorf("%s no longer prints a root's reason under a `NOT walked` heading, so every Skip this register prices is recorded and shown to nobody", csdReportFile)
	}
}

// THE EVASION ARM. A census over branches in two functions is sidestepped by
// moving the decision into a helper, so every callee is priced too.
func TestQAEveryCloneScanDropHelperIsPriced(t *testing.T) {
	t.Parallel()
	fset, decider := csdParse(t, csdDeciderFile)

	calls := map[string]int{}
	for _, d := range decider.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		var want bool
		for _, n := range csdFuncs {
			if fn.Name.Name == n {
				want = true
			}
		}
		if !want {
			continue
		}
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			var b bytes.Buffer
			printer.Fprint(&b, fset, c.Fun)
			if name := csdNorm(b.String()); calls[name] == 0 {
				calls[name] = fset.Position(c.Pos()).Line
			}
			return true
		})
	}
	if len(calls) < 15 {
		t.Fatalf("the callee census found %d distinct calls in %v, too few to be those two functions", len(calls), csdFuncs)
	}

	var names []string
	for name := range calls {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if _, ok := csdCallees[name]; !ok {
			t.Errorf("%s:%d — %s is called from the clone scan's root list or descent and no row of csdCallees prices it.\n"+
				"— Add one line saying what it can DROP. A decision taken inside a helper is a branch neither censused function "+
				"has, which is the one move that gets past csdDrops; this arm is what makes writing the helper cost the same "+
				"sentence as writing the branch.", csdDeciderFile, calls[name], name)
		}
	}
	for name := range csdCallees {
		if _, ok := calls[name]; !ok {
			t.Errorf("csdCallees prices %q, which neither censused function calls any more — take the row out, or re-price it where the call went", name)
		}
	}
}
