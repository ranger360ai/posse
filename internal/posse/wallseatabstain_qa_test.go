//go:build !posse_arm2 && !posse_arm3

package posse

// QA, ranger-base-k2quj — EVERY SEAT RUN IN THE WALL CHECK'S MEMBER SET
// ROUTES THE ABSTENTION, and this is the pin that says so for the 23 files
// the first one did not reach.
//
// WHAT WAS WRONG. ranger-base-evx07 landed the criterion
// (bgSeatEndedFromOutside) and the abstention (bgSeatAbstain) and routed them
// in ONE file. MEASURED 2026-11-22 against the check's own definition of the
// set — wallVenueMemberPattern, read rather than retyped — 55 members in 24
// files: 8 in bwrapgitrefslive_test.go, 47 in 23 files that kept their own
// seat runners with no abstention at all. evx07's close said exactly that
// ("the other members in ADR 0097's set keep their own seat runners, so the
// same silent kill can still red them") and filed nothing; ranger-base-2unmh
// found it in verification and handed it here.
//
// WHAT IT COSTS. A seat the box ends — the fleet load guard's kill arm, an
// operator, an OOM killer — exits 128+9 or 128+15, and ranger-base-evx07
// MEASURED that bwrap renders both as an ordinary status. (evx07's own
// sentence here said "says nothing and exits", and a seat that STREAMS its
// account says plenty before the box reaches it — which is
// ranger-base-7kpjp, and why this door's criterion no longer asks.)
// An unguarded runner reduces that to `err == nil` and both polarities are
// then wrong: a refusal arm shaped `if ok { fail }` reads it as the wall
// refusing, which is a FALSE PASS (ADR 0086 D5's open obligation), and a
// success arm reads it as the red that ADR 0097 D3 reports as exit 1 and ADR
// 0088 D5's ratchet files as one P1 `-l code` bead attributed to the NEWEST
// LANDING'S PERSONA. That class has already done it four times —
// ranger-base-a688i, -w6kke, -axt1f, -s9h52 — and none of those landings had
// anything to do with it.
//
// WHY A PIN AND NOT A LIVE ARM. The guarded branch is reached only by a real
// supervisor kill, which no fixture manufactures inside a runner:
// MEASURED under ranger-base-2unmh, deleting BOTH call sites in the one
// converted file left arm 1 green, unfiltered. So the routing has no
// observable, and what is read is the one thing that is always there — the
// call, in the function that runs the seat. Same reasoning and same `qcs*`
// helpers as callsite_qa_test.go (ranger-base-nqw8v) and
// bwrapgitrefsaccount_qa_test.go (ranger-base-axt1f).
//
// AND THE FUNCTION IS NOT THE UNIT — THE PATH IS (ranger-base-ussk1). A
// runner that routes on one exit and reads the seat's status on another
// satisfies "the call, in the function that runs the seat" and is the escape
// ranger-base-3shug came through. Arm 4 below reads the same 33 seat runs per
// path and found a second one; the section it opens says what it grades, what
// it credits and what it deliberately cannot see.
//
// THE WATCHER HALF IS READ PER PATH TOO (ranger-base-6krjw). Arm 3's reading
// was the same per-function one, with the same two escapes — a route written
// AFTER the arm that compares the code, and one of two reads in one function
// left unrouted while its sibling routes — and the router's own docstring is
// where the order it was not reading is written down. Arm 5 reads it. Both
// escapes were planted in a live member and MEASURED 2026-12-27: each reds arm
// 5 at its own line while arm 3 stays green, which is the whole claim. No
// member takes either shape today, so the rule's negative case is the planted
// table's, and seven of this arm's nine mutants leave the live set green.
//
// WHAT A SEAT RUN IS SPELLED LIKE, which this pin got wrong once
// (ranger-base-8752f, found by ranger-base-udagn's verify of
// ranger-base-k2quj). Arm 1's key was `exec.Command` whose argv[0] is the
// literal `"bwrap"`; arm 2's was the NEGATIVE of "names its program with a
// literal at all". A program that IS a literal but is `sh`, `script`,
// `setsid` or `env`, carrying `bwrap --…` in its argument, fell between them —
// not arm 1's key, not a variable, so no row was demanded and NOTHING said so.
// MEASURED 2026-11-22 at 175e7c3b by a planted member file and its control,
// the same seat run twice and the only difference the spelling of the argv:
// `exec.Command("bwrap", "--dev-bind", "/", "/", "/bin/true")` RED, named at
// its line; `exec.Command("sh", "-c", "bwrap --dev-bind / / /bin/true")`
// GREEN, and no register row asked for either. That control is what made the
// green a reading.
//
// The route is not hypothetical: internal/treepins' wmaSeatLaunches closed the
// same hole in the same member set eight hours earlier (ranger-base-hhps5) and
// names two such launches in today's tree. So this pin reads the bwrap command
// WORD now, wherever it reaches the call — the program position in arm 1
// (`/usr/bin/bwrap` is the same direct run), and an argument, one hop included,
// in arm 2's wsaWrappedSeatRun. It goes to the REGISTER and not to arm 1 for a
// measured reason wsaWrappedSeatRun's own comment states: arm 1 owns routing at
// the innermost running frame, and one of the two live wrapper arms must NOT
// route. The planted pair above and its negatives are arm 2's rows in
// TestQAWallMemberAbstentionRuleMatchesWhatItClaims.
//
// WHAT IT DOES NOT READ, said here so the next reader does not come back to
// it. wallvenue_test.go runs a bwrap of its own (bwrapNestProbe) and is NOT a
// member file, deliberately: that probe is the gate, its own comment says
// "EVERY FAILURE IS AN ABSTENTION", and a silent kill of it already becomes a
// skip rather than a measurement. And eight of the 24 member files exec
// nothing at all, so they have no runner to route.
//
// ITS DOOR IS `make pkgcensus-check`. This pin enumerates its own package
// directory and reads every `*_test.go` in it, which is the third seed of
// internal/posse's tree-wide class (twdPosseEnumOnlyTests), so it needs a
// Makefile door like every other one-package census — see
// internal/treepins/treewidedoor_qa_test.go, whose register carries the row.
// No new door: QA_PKGCENSUS_PINS' subject is a reading of this repo's own Go
// sources whose file SET is discovered, and this is that reading.

import (
	"go/ast"
	"go/parser"
	"go/printer"
	"go/token"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// wsaRouter is the ONE routing door every seat run must go through, and
// wsaCriterion is the escape for a test whose SUBJECT is the criterion: it
// calls the decision function directly, so it is grading the rule rather than
// spending it (TestLiveBwrapGitRefsReadsAnOutsideKillAsNothingMeasured and
// TestBgSeatEndedFromOutsideReadsOnlyASupervisorSignalOverSilence). Derived
// and not a name list, so a second such pin needs no edit here.
// The watcher-run half is the SAME rule over the other way a member runs a
// seat (ranger-base-jqdm2): runWallWatch forks bwrap in PRODUCTION code and
// hands the test an int, so there is no `exec.Command("bwrap", …)` in the
// test for arm 1 to read and no *exec.ExitError for wsaRouter to take. Seven
// members are run that way and none of them routed anything until jqdm2.
// wsaWatcherCriterion is the same escape as wsaCriterion, for the pin whose
// subject is the shared decision function.
const (
	wsaRouter    = "bgSeatAbstainIfOutside"
	wsaCriterion = "bgSeatEndedFromOutside"

	wsaWatcherRouter    = "wwAbstainIfOutside"
	wsaWatcherCriterion = "bgSeatStatusFromOutside"
	wsaWatcherRun       = "runWallWatch"
)

// wsaRunVerbs are the calls that make a function the one that RAN the seat,
// as opposed to one that merely built the *exec.Cmd. The distinction is
// load-bearing: mcpstrict_live_test.go's `walled` is a builder — it returns
// the command and runs nothing, so it has no status to read — and the rule
// steps out of it to the function that does read one.
var wsaRunVerbs = map[string]bool{
	"Run": true, "Start": true, "Wait": true, "Output": true, "CombinedOutput": true,
}

// wsaSite is one seat run: where it is, and which function has to route.
//
// `top` is the TOP-LEVEL declaration the site is in, and only the watcher
// half sets it (ranger-base-jqdm2): the ROUTER has to be in the innermost
// function, so that one arm of a member cannot lose it behind a sibling that
// keeps it, while the CRITERION escape is a property of the whole test — a
// pin whose subject is the decision grades it in its arms and may transport
// the status through a closure to get there.
type wsaSite struct {
	line  int
	owner string // the routing function's label, for the message
	body  ast.Node
	top   ast.Node
}

// wsaSeatRe is the bwrap binary read as a command WORD, so that a path to it
// counts and a neighbour whose name merely carries the letters does not:
// `bwrap` and `/usr/bin/bwrap` match, `bwrap-wrapper`, `bwrap.sh` and
// `wrcNeedBwrap` do not. It is internal/treepins' wmaSeatRe, character for
// character and deliberately so: that census and this one make ONE claim
// about ONE member set, and two spellings of "what a seat launch looks like"
// would be two answers about it (ranger-base-8752f).
var wsaSeatRe = regexp.MustCompile(`(?:^|[^\w.-])bwrap(?:$|[^\w.-])`)

// wsaSeatWord reports whether s names the bwrap binary as a command word.
func wsaSeatWord(s string) bool { return wsaSeatRe.MatchString(s) }

// wsaProgramArg is the index of an exec.Command/CommandContext call's program
// argument, and -1 when the call is neither.
func wsaProgramArg(c *ast.CallExpr) int {
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok {
		return -1
	}
	pkg, ok := sel.X.(*ast.Ident)
	if !ok || pkg.Name != "exec" {
		return -1
	}
	switch sel.Sel.Name {
	case "Command":
		return 0
	case "CommandContext":
		return 1
	}
	return -1
}

// wsaStringLit unquotes a string literal expression.
func wsaStringLit(x ast.Node) (string, bool) {
	lit, ok := x.(*ast.BasicLit)
	if !ok || lit.Kind != token.STRING {
		return "", false
	}
	s, err := strconv.Unquote(lit.Value)
	if err != nil {
		return "", false
	}
	return s, true
}

// wsaExprSeatWord reports whether any string literal anywhere under x names
// bwrap as a command word — so a line spelled across a `+` is read too.
func wsaExprSeatWord(x ast.Expr) bool {
	found := false
	ast.Inspect(x, func(n ast.Node) bool {
		if s, ok := wsaStringLit(n); ok && wsaSeatWord(s) {
			found = true
		}
		return true
	})
	return found
}

// wsaExprMentions reports whether x reads any of these names.
func wsaExprMentions(x ast.Expr, names map[string]bool) bool {
	found := false
	ast.Inspect(x, func(n ast.Node) bool {
		if id, ok := n.(*ast.Ident); ok && names[id.Name] {
			found = true
		}
		return true
	})
	return found
}

// wsaSeatWordNames are the names this body builds a bwrap command word INTO:
// `line := "bwrap …"`, `q = append(q, "bwrap")`, `argv := []string{"bwrap", …}`.
// ONE HOP, the same depth internal/treepins' wmaSeatWordNames reads, and it is
// what lets a seat's line reach the call in a variable.
func wsaSeatWordNames(n ast.Node) map[string]bool {
	names := map[string]bool{}
	record := func(lhs, rhs []ast.Expr) {
		carries := false
		for _, r := range rhs {
			if wsaExprSeatWord(r) {
				carries = true
			}
		}
		if !carries {
			return
		}
		for _, l := range lhs {
			if id, ok := l.(*ast.Ident); ok && id.Name != "_" {
				names[id.Name] = true
			}
		}
	}
	ast.Inspect(n, func(x ast.Node) bool {
		switch s := x.(type) {
		case *ast.AssignStmt:
			record(s.Lhs, s.Rhs)
		case *ast.ValueSpec:
			var lhs []ast.Expr
			for _, id := range s.Names {
				lhs = append(lhs, id)
			}
			record(lhs, s.Values)
		}
		return true
	})
	return names
}

// wsaBwrapLiteral answers whether a call is `exec.Command("bwrap", …)` or
// `exec.CommandContext(ctx, "bwrap", …)` — the program named by a string
// literal that IS the bwrap binary, its absolute path included. A LITERAL,
// deliberately: a site whose argv[0] is a variable cannot be read this way and
// is carried by wsaVariableCommandRegister below instead, which is the honest
// shape rather than a rule that guesses.
//
// The program is read as a command WORD rather than compared to `"bwrap"`
// (ranger-base-8752f): `exec.Command("/usr/bin/bwrap", …)` is this same direct
// seat run, and the equality this key used to make was invisible to it while
// a literal program kept it out of the register too.
func wsaBwrapLiteral(c *ast.CallExpr) bool {
	at := wsaProgramArg(c)
	if at < 0 || len(c.Args) <= at {
		return false
	}
	prog, ok := wsaStringLit(c.Args[at])
	return ok && wsaSeatWord(prog)
}

// wsaWrappedSeatRun answers whether a call starts a bwrap seat through a
// WRAPPER: the program is a string literal that is NOT bwrap — `sh`, `script`,
// `setsid`, `env` — and the bwrap command word reaches the call's remaining
// arguments, in a literal of its own or one hop away in a name this body built
// the line in.
//
// WHY IT IS A THIRD ANSWER AND NOT PART OF ARM 1 (ranger-base-8752f, found by
// ranger-base-udagn extending arm 1's key with a planted pair). Such a run is
// a seat by every reading the house has — internal/treepins' wmaSeatLaunches
// counts the same shape — but arm 1 owns routing at the INNERMOST function
// that runs something, and a wrapper arm's status is not always one anybody may
// route: wallunixlive_test.go's second loop starts `sh -c 'bwrap "$@"; :'`,
// SIGKILLs the sh ITSELF and discards its Wait error, which is the grokleader
// family — route it and the criterion abstains on every run and holds the wall
// check at exit 3 forever (ADR 0097 D3). MEASURED 2026-11-22 at 330d6940: with
// this shape folded into arm 1's key instead, arm 1 reds on
// wallunixlive_test.go:473 against a sibling t.Run closure that routes and an
// arm that must not. So the route goes where the pin's other un-gradable
// spelling goes — the register, which has the dispositions and the prose for
// exactly this.
func wsaWrappedSeatRun(c *ast.CallExpr, names map[string]bool) bool {
	at := wsaProgramArg(c)
	if at < 0 || len(c.Args) <= at {
		return false
	}
	prog, ok := wsaStringLit(c.Args[at])
	if !ok || wsaSeatWord(prog) {
		// Not a literal at all is the variable half's; bwrap itself is arm 1's.
		return false
	}
	for _, a := range c.Args[at+1:] {
		if wsaExprSeatWord(a) || wsaExprMentions(a, names) {
			return true
		}
	}
	return false
}

// wsaUngradable is one seat run arm 2 carries: a run this pin cannot grade by
// reading it, which therefore has to be named in the register.
type wsaUngradable struct {
	fn      *ast.FuncDecl // the top-level declaration it is in
	line    int
	wrapper bool // the wrapper route; else the program is not a literal at all
}

// wsaUngradableSeatRuns is arm 2's key over one parsed file, as a function so
// the controls below can drive it over planted source — the same reason
// wsaUnrouted is one.
func wsaUngradableSeatRuns(f *ast.File, fset *token.FileSet) []wsaUngradable {
	var out []wsaUngradable
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil {
			continue
		}
		names := wsaSeatWordNames(fn.Body)
		ast.Inspect(fn.Body, func(x ast.Node) bool {
			c, ok := x.(*ast.CallExpr)
			if !ok {
				return true
			}
			at := wsaProgramArg(c)
			if at < 0 {
				return true
			}
			// "Names its program with a string literal at all": the first
			// half reads the negative, which is the register's original
			// spelling, and the second the literal that is not bwrap.
			literal := false
			if len(c.Args) > at {
				_, literal = wsaStringLit(c.Args[at])
			}
			switch {
			case !literal:
				out = append(out, wsaUngradable{fn: fn, line: fset.Position(c.Pos()).Line})
			case wsaWrappedSeatRun(c, names):
				out = append(out, wsaUngradable{fn: fn, line: fset.Position(c.Pos()).Line, wrapper: true})
			}
			return true
		})
	}
	return out
}

// wsaMembers returns the top-level test names in a parsed file that are
// members of ADR 0097 D3's set, by the pattern the check itself types.
func wsaMembers(f *ast.File) []string {
	re := wallVenueMemberRe()
	var out []string
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || !re.MatchString(fn.Name.Name) {
			continue
		}
		out = append(out, fn.Name.Name)
	}
	return out
}

// wsaSeatSites finds every bwrap seat run in a parsed file and, for each,
// the function that has to route the abstention: the innermost enclosing
// function whose body RUNS something, stepping outward through builders, and
// the top-level declaration if none of them does.
func wsaSeatSites(f *ast.File, fset *token.FileSet) []wsaSite {
	var out []wsaSite
	// The chain of enclosing functions, outermost first, maintained as the
	// walk descends. A FuncLit inside a FuncDecl inside nothing else is the
	// shape almost every seat run has.
	type frame struct {
		node  ast.Node
		label string
	}
	var chain []frame
	var walk func(n ast.Node)
	walk = func(n ast.Node) {
		ast.Inspect(n, func(x ast.Node) bool {
			switch v := x.(type) {
			case *ast.FuncDecl:
				if v.Body == nil {
					return false
				}
				chain = append(chain, frame{v.Body, qcsName(wsaRecv(v), v.Name.Name)})
				walk(v.Body)
				chain = chain[:len(chain)-1]
				return false
			case *ast.FuncLit:
				chain = append(chain, frame{v.Body, "a func literal"})
				walk(v.Body)
				chain = chain[:len(chain)-1]
				return false
			case *ast.CallExpr:
				if !wsaBwrapLiteral(v) {
					return true
				}
				// Innermost first, outward: the first frame that runs
				// something owns the routing.
				owner := -1
				for i := len(chain) - 1; i >= 0; i-- {
					if wsaRuns(chain[i].node) {
						owner = i
						break
					}
				}
				if owner < 0 && len(chain) > 0 {
					owner = 0
				}
				if owner < 0 {
					return true
				}
				out = append(out, wsaSite{
					line:  fset.Position(v.Pos()).Line,
					owner: chain[owner].label,
					body:  chain[owner].node,
				})
				return true
			}
			return true
		})
	}
	walk(f)
	return out
}

// wsaRecv is the receiver type name of a method declaration, "" for a plain
// function, so a message can name `bgLive.walled` the way the house does.
func wsaRecv(fn *ast.FuncDecl) string {
	if fn.Recv == nil || len(fn.Recv.List) == 0 {
		return ""
	}
	return qcsTypeName(fn.Recv.List[0].Type)
}

// wsaRuns: does this body run a command, rather than only build one?
func wsaRuns(n ast.Node) bool {
	for _, c := range qcsCalls(n) {
		if wsaRunVerbs[c] {
			return true
		}
	}
	return false
}

// wsaUnrouted is the rule, over one parsed source: the lines of every bwrap
// seat run whose owning function routes neither the abstention nor the
// criterion. It is a function so the controls below can drive it over planted
// source with no bwrap, no venue and no fixture.
func wsaUnrouted(t *testing.T, name, src string) (unrouted []string, sites int) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	for _, s := range wsaSeatSites(f, fset) {
		sites++
		calls := qcsCalls(s.body)
		if qcsHas(calls, wsaRouter) || qcsHas(calls, wsaCriterion) {
			continue
		}
		unrouted = append(unrouted, name+":"+strconv.Itoa(s.line)+" ("+s.owner+")")
	}
	return unrouted, sites
}

// ─── every PATH, not every function (ranger-base-ussk1) ─────────────────────

// WHAT THIS ADDS TO THE ARM ABOVE, which is kept and not replaced. wsaUnrouted
// asks whether the function that RAN the seat routes ANYWHERE in its body, so
// a runner that routes on one exit path and reads the seat's status on another
// is green there. ranger-base-3shug is that escape measured:
// bgLive.packUnderALiveSeat routed after the release and not in its ready
// wait, so a seat the box SIGKILLed before it wrote `.ready` reached a bead as
// `exit status 137, and the seat said NOTHING` — a P1 `-l code` wall
// regression that ADR 0088 D5's ratchet charged to a landing which compiles no
// wall. That ONE file reads the rule per path now
// (TestQABwrapGitRefsSeatRunnersRouteEveryPathThatReadsASeatsOwnStatus in
// bwrapgitrefsaccount_qa_test.go); this is the same reading over the other 32
// seat runs. Both arms stay: the per-function one demands that a runner route
// AT ALL, which is the thing a runner with no graded failure would otherwise
// owe nobody, and this one demands that each of its paths do.
//
// THE TWO CREDITS ARE bgaAccountFails', spelled the same way and reusing its
// bgaSelectReceives and bgaKill so there is one answer about what a kill is. A
// graded failure must have been preceded ON ITS OWN PATH by the router, or by
// a kill in a select's `default` clause reached past a receive of the status —
// the only spelling in Go of "this test ended a thing it had just found
// alive", whose status is therefore OURS and must NEVER route (route it and a
// hung seat we killed abstains forever: ADR 0097 D3's exit 3 nailed open, the
// one direction D5's ratchet cannot see).
//
// WHAT "READS THE SEAT'S STATUS" IS, and it is narrower than bgaAccountFails'
// key because the other 32 runners share no account helper to interpolate. The
// subject is the ERROR a seat run produced, NAMED at the failure:
//
//   - a seat run is one of Run/Wait/Output/CombinedOutput on a command this
//     body built from a bwrap literal, or on the result of a BUILDER — a func
//     literal holding a bwrap literal that runs nothing, which is the same
//     builder wsaSeatSites already steps out of (mcpstrict_live_test.go's
//     `walled`). `Start` is NOT one: it answers whether fork/exec worked and
//     never carries a wait status, so a `could not start the walled seat`
//     fatal reads nothing the criterion could abstain on.
//   - the status is the ERROR result and not the output. MEASURED on today's
//     tree: mcpstrict_live_test.go's two refusal arms are
//     `if out, err := walled(…).CombinedOutput(); err == nil { t.Fatalf(…,
//     out) } else { route }` — the fatal is on the arm where the status is
//     nil, and grading it would be a false red on a correct runner. Reading
//     only the error gets that right with no nil-polarity analysis at all.
//   - a status handed down a channel is followed: `done <- cmd.Wait()` makes
//     `done` a status channel, so `case werr := <-done:` binds a status and a
//     bare `<-waited` inside a failure's arguments IS one. Seven of the live
//     runners wait that way and the escape this bead fixed was in one.
//   - a call to bgSeatAccount in the arguments counts, which is
//     bgaAccountFails' own key, so a future caller of the house's account
//     helper is graded wherever it lands.
//
// WHAT IT DELIBERATELY DOES NOT READ, said here so the next reader does not
// come back to it. A failure GUARDED by a status it does not name
// (`if err != nil { t.Fatal(out) }`) is not graded — reading the guard would
// need the nil polarity the bullet above buys its way out of, and the strict
// direction under-grades rather than inventing a finding. A failure inside a
// nested func literal is not this owner's: arm 1 gives a closure that runs a
// seat of its own its own owner, and one that does not is not running a seat.
// And a `break` out of a switch or select clause ends that clause for this
// walk, so routing done before it is not carried past the switch — again the
// strict direction, and no member takes it today.
//
// WHAT IT FOUND. MEASURED 2026-12-27 on this box (linux 7.2.15-1-omarchy,
// go1.27.3) over all 33 seat runs in the member set: 15 failures graded, 1 of
// them credited by the drained kill (packUnderALiveSeat's deadline), and ONE
// finding — wallabsentmask_qa_test.go's `read` runner, whose poll loop
// reported `the seat exited (%v) before signalling at %s` on a
// `case werr := <-done:` with no route, while the same runner routed at its
// foot. That is ranger-base-3shug's shape exactly, in a second file and a
// second persona's test, found by reading and not by a bead. It is fixed under
// this bead; the whole-set reading was 1 finding before and 0 after.
//
// AND WHAT THE RULE ITSELF IS WORTH. Nine mutants, each planted alone over the
// restored tree and run as `go test ./internal/posse -count=1 -run
// 'TestQAEveryWallMemberSeatRunRoutesTheAbstention|TestQAWallMemberAbstentionRuleMatchesWhatItClaims'`
// (scripts are in docs/notes.d/ranger-base-ussk1.md):
//
//	the fix reverted                    RED, wallabsentmask_qa_test.go:235
//	the terminating-branch merge gone   RED, wallclaudeprojects_qa_test.go:460
//	the drained-kill credit gone        RED, bwrapgitrefslive_test.go:904, credited 0
//	a kill credited WITHOUT the drain   live set GREEN — the planted pair only
//	Start read as a status verb         RED, 7 correct runners, 22 graded
//	the output read beside the error    RED, mcpstrict_live_test.go:146
//	the status read body-wide           RED, 18 correct runners, 36 graded
//	the criterion escape gone           RED, bwrapgitrefslive_test.go:1059 and :1066
//	nested closures graded here         live set GREEN — 16 graded, one of them
//	                                    mcpstrict's `run` closure, read against
//	                                    a path state that is not its own
//
// The two that the live member set cannot grade are why
// TestQAWallMemberAbstentionRuleMatchesWhatItClaims carries arm 4's own
// planted table, and why each of its rows asserts the GRADED and CREDITED
// counts and not only the findings: with both mutants in place the live arm is
// green and the planted rows are what red.

// wsaAccount is the house's one-line seat account, read here for the same
// reason bgaAccountFails reads it: a failure that interpolates it is spending
// its line on a status.
const wsaAccount = "bgSeatAccount"

// wsaStatusVerbs are the run verbs that answer with a wait status. Start is
// not one of them (see the docstring above), which is why this is not
// wsaRunVerbs.
var wsaStatusVerbs = map[string]bool{"Run": true, "Wait": true, "Output": true, "CombinedOutput": true}

// wsaFailVerbs are the testing verbs that report, and wsaStopVerbs the subset
// that ends the path they are on. t.Errorf keeps going; t.Fatalf does not.
var (
	wsaFailVerbs = map[string]bool{"Fatal": true, "Fatalf": true, "Error": true, "Errorf": true, "Skip": true, "Skipf": true}
	wsaStopVerbs = map[string]bool{"Fatal": true, "Fatalf": true, "FailNow": true, "Skip": true, "Skipf": true, "SkipNow": true}
)

// wsaInspectHere walks n without descending into a nested function literal: a
// closure is a different path, and arm 1 gives one that runs a seat its own
// owner.
func wsaInspectHere(n ast.Node, f func(ast.Node) bool) {
	ast.Inspect(n, func(x ast.Node) bool {
		if _, ok := x.(*ast.FuncLit); ok && x != n {
			return false
		}
		return f(x)
	})
}

// wsaCallsHere is qcsCalls over one statement's own frame.
func wsaCallsHere(n ast.Node) []string {
	var out []string
	wsaInspectHere(n, func(x ast.Node) bool {
		c, ok := x.(*ast.CallExpr)
		if !ok {
			return true
		}
		switch fun := c.Fun.(type) {
		case *ast.Ident:
			out = append(out, fun.Name)
		case *ast.SelectorExpr:
			out = append(out, fun.Sel.Name)
		}
		return true
	})
	return out
}

// wsaHoldsSeatLiteral: does this body build a bwrap seat with a literal
// program anywhere in it?
func wsaHoldsSeatLiteral(n ast.Node) bool {
	found := false
	ast.Inspect(n, func(x ast.Node) bool {
		if c, ok := x.(*ast.CallExpr); ok && wsaBwrapLiteral(c) {
			found = true
		}
		return true
	})
	return found
}

// wsaSeatBuilders names every func literal in a file that BUILDS a seat and
// runs nothing — the same distinction wsaSeatSites makes when it steps out of
// a builder to the function that runs, read here so that
// `walled(ctx, x).CombinedOutput()` is known to be a seat run.
func wsaSeatBuilders(f *ast.File) map[string]bool {
	out := map[string]bool{}
	record := func(lhs, rhs []ast.Expr) {
		if len(lhs) != len(rhs) {
			return
		}
		for i, r := range rhs {
			fl, ok := r.(*ast.FuncLit)
			if !ok || !wsaHoldsSeatLiteral(fl.Body) || wsaRuns(fl.Body) {
				continue
			}
			if id, ok := lhs[i].(*ast.Ident); ok && id.Name != "_" {
				out[id.Name] = true
			}
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.AssignStmt:
			record(v.Lhs, v.Rhs)
		case *ast.ValueSpec:
			var lhs []ast.Expr
			for _, id := range v.Names {
				lhs = append(lhs, id)
			}
			record(lhs, v.Values)
		}
		return true
	})
	return out
}

// wsaBuildsSeat: does this expression evaluate to a seat command?
func wsaBuildsSeat(x ast.Expr, builders map[string]bool) bool {
	c, ok := x.(*ast.CallExpr)
	if !ok {
		return false
	}
	if wsaBwrapLiteral(c) {
		return true
	}
	id, ok := c.Fun.(*ast.Ident)
	return ok && builders[id.Name]
}

// wsaSeatCmdNames are the names one body binds a seat command to.
func wsaSeatCmdNames(body ast.Node, builders map[string]bool) map[string]bool {
	out := map[string]bool{}
	record := func(lhs, rhs []ast.Expr) {
		if len(lhs) != len(rhs) {
			return
		}
		for i, r := range rhs {
			if !wsaBuildsSeat(r, builders) {
				continue
			}
			if id, ok := lhs[i].(*ast.Ident); ok && id.Name != "_" {
				out[id.Name] = true
			}
		}
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.AssignStmt:
			record(v.Lhs, v.Rhs)
		case *ast.ValueSpec:
			var lhs []ast.Expr
			for _, id := range v.Names {
				lhs = append(lhs, id)
			}
			record(lhs, v.Values)
		}
		return true
	})
	return out
}

// wsaSeatRead is everything one runner's body says about where its seat's
// wait status comes from: the names it bound a seat command to, the file's
// builders, and the channels a seat's status is sent down.
type wsaSeatRead struct {
	cmds, builders, chans map[string]bool
}

// isRun: is this expression a run of a seat that answers with a wait status?
func (r wsaSeatRead) isRun(x ast.Expr) bool {
	c, ok := x.(*ast.CallExpr)
	if !ok {
		return false
	}
	sel, ok := c.Fun.(*ast.SelectorExpr)
	if !ok || !wsaStatusVerbs[sel.Sel.Name] {
		return false
	}
	switch recv := sel.X.(type) {
	case *ast.Ident:
		return r.cmds[recv.Name]
	case *ast.CallExpr:
		return wsaBuildsSeat(recv, r.builders)
	}
	return false
}

// holds: does this expression evaluate to a seat's wait status — the run
// itself, or a receive from the channel one was sent down?
func (r wsaSeatRead) holds(x ast.Expr) bool {
	if r.isRun(x) {
		return true
	}
	u, ok := x.(*ast.UnaryExpr)
	if !ok || u.Op != token.ARROW {
		return false
	}
	id, ok := u.X.(*ast.Ident)
	return ok && r.chans[id.Name]
}

// bindings is what an assignment does to each of its left-hand names: the
// ERROR position takes the status and every other name loses whatever it had.
// `out, err := cmd.CombinedOutput()` binds the last name; `err := cmd.Run()`
// and `werr = <-waited` bind the only one.
func (r wsaSeatRead) bindings(as *ast.AssignStmt) map[string]bool {
	out := map[string]bool{}
	errAt := -1
	switch {
	case len(as.Rhs) == 1 && r.holds(as.Rhs[0]):
		errAt = len(as.Lhs) - 1
	case len(as.Lhs) == len(as.Rhs):
		for i, rhs := range as.Rhs {
			if id, ok := as.Lhs[i].(*ast.Ident); ok && id.Name != "_" {
				out[id.Name] = r.holds(rhs)
			}
		}
		return out
	}
	for i, l := range as.Lhs {
		id, ok := l.(*ast.Ident)
		if !ok || id.Name == "_" {
			continue
		}
		out[id.Name] = i == errAt
	}
	return out
}

// namesIn is every name a body binds the status to, used for the one frame
// this walk cannot follow: a goroutine. `go func() { runErr = cmd.Wait() }()`
// is how wallclaudeprojectsattack_qa_test.go's runner waits, and runErr is a
// status from that statement on.
func (r wsaSeatRead) namesIn(n ast.Node) []string {
	var out []string
	ast.Inspect(n, func(x ast.Node) bool {
		as, ok := x.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for name, isStatus := range r.bindings(as) {
			if isStatus {
				out = append(out, name)
			}
		}
		return true
	})
	return out
}

// wsaSeatReadIn reads that out of one owner's body. The command names and the
// status channels are read over the whole body, nested closures included,
// because `go func() { waited <- cmd.Wait() }()` is where most of these
// runners' Wait lives; WHICH NAME HOLDS THE STATUS WHEN is not, and is
// tracked by the walk instead (see wsaFlow.status).
func wsaSeatReadIn(body ast.Node, builders map[string]bool) wsaSeatRead {
	r := wsaSeatRead{cmds: wsaSeatCmdNames(body, builders), builders: builders, chans: map[string]bool{}}
	ast.Inspect(body, func(n ast.Node) bool {
		s, ok := n.(*ast.SendStmt)
		if !ok || !r.isRun(s.Value) {
			return true
		}
		if id, ok := s.Chan.(*ast.Ident); ok {
			r.chans[id.Name] = true
		}
		return true
	})
	return r
}

// wsaReadsStatus: does this failure name the seat's status, as the path knows
// it HERE?
//
// THE NAME HAS TO BE LIVE AT THE FAILURE and not merely bound somewhere in the
// runner, which is this rule's whole false-red surface: `err` is the most
// reused identifier in Go, and a body-wide reading of it graded 68 failures
// over the member set against 14 live ones — every skip and setup fatal in
// every runner that happens to bind a seat's error further down (MEASURED
// 2026-12-27). So the walk carries the binding and a rebinding clears it.
func wsaReadsStatus(c *ast.CallExpr, r wsaSeatRead, status map[string]bool) bool {
	found := false
	for _, a := range c.Args {
		ast.Inspect(a, func(n ast.Node) bool {
			switch v := n.(type) {
			case *ast.Ident:
				if status[v.Name] {
					found = true
				}
			case *ast.UnaryExpr:
				if v.Op == token.ARROW {
					if id, ok := v.X.(*ast.Ident); ok && r.chans[id.Name] {
						found = true
					}
				}
			case *ast.CallExpr:
				if id, ok := v.Fun.(*ast.Ident); ok && id.Name == wsaAccount {
					found = true
				}
			}
			return true
		})
	}
	return found
}

// wsaPathFail is one graded failure and what its own path had done first.
type wsaPathFail struct {
	line   int
	verb   string
	routed bool
	killed bool
}

// wsaFlow is what a path has done, and knows, by the time it reaches a
// statement.
type wsaFlow struct {
	routed, killed bool
	status         map[string]bool // the names holding a seat status HERE
}

func (f wsaFlow) fork() wsaFlow {
	m := make(map[string]bool, len(f.status))
	for k, v := range f.status {
		m[k] = v
	}
	return wsaFlow{f.routed, f.killed, m}
}

// wsaMergeFlows is what survives a branch: a credit holds after it only if
// EVERY path that falls out of it has it, and a name is a status after it only
// if every such path says so.
func wsaMergeFlows(fs []wsaFlow) wsaFlow {
	m := fs[0].fork()
	m.routed, m.killed = true, true
	for _, x := range fs {
		m.routed = m.routed && x.routed
		m.killed = m.killed && x.killed
	}
	for name := range m.status {
		for _, x := range fs {
			if !x.status[name] {
				delete(m.status, name)
				break
			}
		}
	}
	return m
}

// wsaApply is one statement's effect on the path: the router, a kill where a
// drain preceded it, and what the statement binds or rebinds.
func wsaApply(s ast.Node, in wsaFlow, drained bool, r wsaSeatRead) wsaFlow {
	out := in.fork()
	calls := wsaCallsHere(s)
	if qcsHas(calls, wsaRouter) {
		out.routed = true
	}
	if drained && qcsHas(calls, bgaKill) {
		out.killed = true
	}
	if as, ok := s.(*ast.AssignStmt); ok {
		for name, isStatus := range r.bindings(as) {
			out.status[name] = isStatus
		}
	}
	// A goroutine's own assignments are this frame's, because the name it
	// writes is read here.
	ast.Inspect(s, func(n ast.Node) bool {
		fl, ok := n.(*ast.FuncLit)
		if !ok {
			return true
		}
		for _, name := range r.namesIn(fl.Body) {
			out.status[name] = true
		}
		return true
	})
	return out
}

// wsaPathHooks is what ONE per-path arm gives the walk below. There are two
// of them now — arm 4 over the seat runs and arm 5 over the watcher runs
// (ranger-base-6krjw) — and they read the SAME paths: the same branch merge,
// the same terminating branch, the same loop that carries nothing out, the
// same FuncLit skip. What differs is only what a statement does to a flow and
// what each arm grades on one, so the walk is one function and "what is a path
// here" has one answer. Two walks would be two answers, which is the same
// argument wsaSeatRe makes about two spellings of a seat launch.
type wsaPathHooks[F any] struct {
	fork  func(F) F
	merge func([]F) F
	// apply is one statement's effect where the statement is not a path of
	// its own: an `if`'s or a `switch`'s init, and a select clause's comm.
	// `drained` says the statement sits in a select's `default` past a
	// receive, which is arm 4's kill credit and nothing to arm 5.
	apply func(s ast.Node, in F, drained bool) F
	// grade reads one ordinary statement's own frame and records what it
	// finds there. It answers the flow the statement leaves and whether the
	// statement ENDS the path.
	grade func(s ast.Stmt, in F, drained bool) (F, bool)
}

// wsaScan walks one owner's body by path.
//
// A BRANCH THAT ENDS THE PATH DOES NOT DILUTE THE ONES THAT DO NOT, which is
// the one place this walk is cleverer than bgaAccountFails' strictly one-way
// descent, and it has to be: wallclaudeprojectsattack_qa_test.go's runner is
// `select { case <-done: route; case <-time.After(90s): kill; t.Fatalf }`
// followed by `if runErr != nil { t.Fatalf(…bgSeatAccount…) }`. The only path
// that REACHES that fatal is the routed one, and a one-way walk reds it.
func wsaScan[F any](body *ast.BlockStmt, zero F, h wsaPathHooks[F]) {
	var scan func(stmts []ast.Stmt, in F, drained bool) (F, bool)
	clauses := func(list []ast.Stmt, in F, drained bool) (F, bool) {
		var surv []F
		dflt := false
		for _, cl := range list {
			cc, ok := cl.(*ast.CaseClause)
			if !ok {
				continue
			}
			if cc.List == nil {
				dflt = true
			}
			if nxt, term := scan(cc.Body, h.fork(in), drained); !term {
				surv = append(surv, nxt)
			}
		}
		if !dflt {
			surv = append(surv, in)
		}
		if len(surv) == 0 {
			return in, true
		}
		return h.merge(surv), false
	}
	scan = func(stmts []ast.Stmt, in F, drained bool) (F, bool) {
		// Forked and not aliased: this walk is the only writer of its own
		// flow, and a caller's must survive the branch it handed here.
		cur := h.fork(in)
		for _, s := range stmts {
			switch v := s.(type) {
			case *ast.ReturnStmt, *ast.BranchStmt:
				return cur, true
			case *ast.BlockStmt:
				nxt, term := scan(v.List, h.fork(cur), drained)
				if term {
					return cur, true
				}
				cur = nxt
			case *ast.IfStmt:
				if v.Init != nil {
					cur = h.apply(v.Init, cur, drained)
				}
				var surv []F
				if nxt, term := scan(v.Body.List, h.fork(cur), drained); !term {
					surv = append(surv, nxt)
				}
				if v.Else != nil {
					if nxt, term := scan([]ast.Stmt{v.Else}, h.fork(cur), drained); !term {
						surv = append(surv, nxt)
					}
				} else {
					surv = append(surv, cur)
				}
				if len(surv) == 0 {
					return cur, true
				}
				cur = h.merge(surv)
			case *ast.ForStmt:
				// A loop may run zero times, so nothing it does is carried out
				// of it: the strict direction again.
				scan(v.Body.List, h.fork(cur), drained)
			case *ast.RangeStmt:
				scan(v.Body.List, h.fork(cur), drained)
			case *ast.SelectStmt:
				recv := bgaSelectReceives(v)
				var surv []F
				for _, cl := range v.Body.List {
					cc, ok := cl.(*ast.CommClause)
					if !ok {
						continue
					}
					c2 := h.fork(cur)
					if cc.Comm != nil {
						c2 = h.apply(cc.Comm, c2, drained)
					}
					if nxt, term := scan(cc.Body, c2, cc.Comm == nil && recv); !term {
						surv = append(surv, nxt)
					}
				}
				if len(surv) == 0 {
					return cur, true
				}
				cur = h.merge(surv)
			case *ast.SwitchStmt:
				if v.Init != nil {
					cur = h.apply(v.Init, cur, drained)
				}
				nxt, term := clauses(v.Body.List, cur, drained)
				if term {
					return cur, true
				}
				cur = nxt
			case *ast.TypeSwitchStmt:
				nxt, term := clauses(v.Body.List, cur, drained)
				if term {
					return cur, true
				}
				cur = nxt
			case *ast.LabeledStmt:
				nxt, term := scan([]ast.Stmt{v.Stmt}, cur, drained)
				if term {
					return cur, true
				}
				cur = nxt
			default:
				nxt, term := h.grade(s, cur, drained)
				cur = nxt
				if term {
					return cur, true
				}
			}
		}
		return cur, false
	}
	scan(body.List, zero, false)
}

// wsaGradePaths walks one runner's body by path and returns every failure that
// reads the seat's status, with what its path had done first.
func wsaGradePaths(body *ast.BlockStmt, fset *token.FileSet, r wsaSeatRead) []wsaPathFail {
	var out []wsaPathFail
	wsaScan(body, wsaFlow{status: map[string]bool{}}, wsaPathHooks[wsaFlow]{
		fork:  func(f wsaFlow) wsaFlow { return f.fork() },
		merge: wsaMergeFlows,
		apply: func(s ast.Node, in wsaFlow, drained bool) wsaFlow { return wsaApply(s, in, drained, r) },
		grade: func(s ast.Stmt, cur wsaFlow, drained bool) (wsaFlow, bool) {
			stop := false
			wsaInspectHere(s, func(n ast.Node) bool {
				c, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				sel, ok := c.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				if wsaFailVerbs[sel.Sel.Name] && wsaReadsStatus(c, r, cur.status) {
					out = append(out, wsaPathFail{fset.Position(c.Pos()).Line, sel.Sel.Name, cur.routed, cur.killed})
				}
				if wsaStopVerbs[sel.Sel.Name] {
					stop = true
				}
				return true
			})
			return wsaApply(s, cur, drained, r), stop
		},
	})
	return out
}

// wsaPathUnrouted is the per-path rule over one parsed source, a function for
// the same reason wsaUnrouted is: the controls below drive it over planted
// source with no bwrap, no venue and no fixture. It returns the findings, the
// number of failures it graded, and the number a drained kill credited.
func wsaPathUnrouted(t *testing.T, name, src string) (unrouted []string, graded, credited int) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	builders := wsaSeatBuilders(f)
	// One reading per owning function, however many seat runs it holds.
	seen := map[ast.Node]bool{}
	for _, s := range wsaSeatSites(f, fset) {
		body, ok := s.body.(*ast.BlockStmt)
		if !ok || seen[body] {
			continue
		}
		seen[body] = true
		// The criterion escape is arm 1's, unchanged: a test whose SUBJECT is
		// the decision function calls it directly and is grading the rule
		// rather than spending it.
		if qcsHas(qcsCalls(body), wsaCriterion) {
			continue
		}
		for _, pf := range wsaGradePaths(body, fset, wsaSeatReadIn(body, builders)) {
			graded++
			switch {
			case pf.routed && pf.killed:
				unrouted = append(unrouted, name+":"+strconv.Itoa(pf.line)+" ("+s.owner+", t."+pf.verb+") both killed the seat and routed")
			case pf.routed:
			case pf.killed:
				credited++
			default:
				unrouted = append(unrouted, name+":"+strconv.Itoa(pf.line)+" ("+s.owner+", t."+pf.verb+")")
			}
		}
	}
	return unrouted, graded, credited
}

// ─── the watcher-run half (ranger-base-jqdm2) ────────────────────────────────

// wsaWatcherLiveSeat answers three things about a call: whether it is
// runWallWatch, whether the seat it starts is a LIVE bwrap, and whether that
// was readable at all.
//
// THE KEY IS THE RENDERED PROGRAM, as arm 1's is: a `Bwrap:` field whose
// value is a []string literal whose first element is the string "bwrap". The
// three fixtures that pass `[]string{"/bin/false"}` start no sandbox and have
// no seat for the box to kill — their subject is what the watcher does when
// bwrap never reports a child — so they are read and correctly found to be
// nobody's seat, exactly as `exec.Command("git", …)` is in arm 1. A `Bwrap:`
// whose value is a VARIABLE cannot be read this way and is carried by
// wsaWatcherSiteRegister instead, which is the honest shape rather than a
// rule that guesses.
func wsaWatcherLiveSeat(c *ast.CallExpr) (isRun, live, readable bool) {
	id, ok := c.Fun.(*ast.Ident)
	if !ok || id.Name != wsaWatcherRun {
		return false, false, false
	}
	// Bwrap sits inside wallWatchOpts inside the wallWatchRun literal, so
	// the whole argument subtree is searched for the key rather than a fixed
	// path through it: a field order or a nesting change must not silently
	// stop this rule matching.
	for _, a := range c.Args {
		var found *ast.KeyValueExpr
		ast.Inspect(a, func(x ast.Node) bool {
			kv, ok := x.(*ast.KeyValueExpr)
			if !ok {
				return true
			}
			if k, ok := kv.Key.(*ast.Ident); ok && k.Name == "Bwrap" {
				found = kv
			}
			return true
		})
		if found == nil {
			continue
		}
		cl, ok := found.Value.(*ast.CompositeLit)
		if !ok || len(cl.Elts) == 0 {
			return true, false, false
		}
		lit, ok := cl.Elts[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true, false, false
		}
		return true, lit.Value == `"bwrap"` || lit.Value == "`bwrap`", true
	}
	return true, false, false
}

// wsaChanIntNames is every identifier this file makes a `chan int`: the
// watcher's exit status in transit. A watcher runs in a goroutine and sends
// its code down one of these, so the place that READS the status is a receive
// and not the run — and the read is what has to route, because it is the line
// that compares the code to a number the fixture expected.
//
// RESOLUTION IS BY NAME, within the file, and deliberately crude: the type of
// `code` at `c := <-code` cannot be resolved from an AST alone (it is the
// result of a call, in a different function, in the same package). A file
// that declares `code` as a chan int anywhere therefore makes every `<-code`
// in it a status read. The cost is a name collision inside one test file; the
// alternative is a rule that reads no receive at all, which is the hole
// ranger-base-jqdm2 came through — the only member whose seat run arm 1 could
// have seen is launchOn's, and every one of the members that actually red
// reads its status somewhere else.
func wsaChanIntNames(f *ast.File) map[string]bool {
	isChanInt := func(e ast.Expr) bool {
		ct, ok := e.(*ast.ChanType)
		if !ok {
			return false
		}
		id, ok := ct.Value.(*ast.Ident)
		return ok && id.Name == "int"
	}
	out := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.AssignStmt:
			for i, rhs := range v.Rhs {
				call, ok := rhs.(*ast.CallExpr)
				if !ok || len(call.Args) == 0 {
					continue
				}
				if fun, ok := call.Fun.(*ast.Ident); !ok || fun.Name != "make" {
					continue
				}
				if !isChanInt(call.Args[0]) || i >= len(v.Lhs) {
					continue
				}
				if id, ok := v.Lhs[i].(*ast.Ident); ok {
					out[id.Name] = true
				}
			}
		case *ast.Field: // a parameter, or a struct field holding one
			if isChanInt(v.Type) {
				for _, n := range v.Names {
					out[n.Name] = true
				}
			}
		case *ast.ValueSpec:
			if v.Type != nil && isChanInt(v.Type) {
				for _, n := range v.Names {
					out[n.Name] = true
				}
			}
		}
		return true
	})
	return out
}

// wsaWatcherSites is every place a watcher's exit status is READ, owned by
// the innermost function that reads it.
//
// WHAT IS A SITE, and it is not simply "a runWallWatch call". These fixtures
// run the watcher in a `go func()` that sends its status down a channel and
// read it somewhere else entirely — a `t.Run` arm, a helper taking the
// channel, the launch loop's own non-blocking select. So a run whose value is
// SENT to a channel is a producer and no site at all: it hands the status on,
// the way arm 1's builders hand on an *exec.Cmd, and the receive is where an
// arm can be wrong about it. A run whose value is used in place
// (`got := runWallWatch(…)`) is both at once and is a site.
//
// THE OWNER IS THE INNERMOST FUNCTION, literals included, which is what makes
// this rule bite inside a member that has several arms: a test whose two
// `t.Run` closures each read a status must route in BOTH, and attributing the
// pair to their parent would let either one lose its routing silently.
func wsaWatcherSites(f *ast.File, fset *token.FileSet) []wsaSite {
	chans := wsaChanIntNames(f)
	// The runs whose value is handed to a channel: producers, not sites.
	handedOn := wsaWatcherHandedOn(f)

	type frame struct {
		node  ast.Node
		label string
	}
	var chain []frame
	var out []wsaSite
	add := func(n ast.Node) {
		f := chain[len(chain)-1]
		label := f.label
		if len(chain) > 1 {
			label = chain[0].label + "'s " + label
		}
		out = append(out, wsaSite{line: fset.Position(n.Pos()).Line, owner: label, body: f.node, top: chain[0].node})
	}
	var walk func(n ast.Node)
	walk = func(n ast.Node) {
		ast.Inspect(n, func(x ast.Node) bool {
			switch v := x.(type) {
			case *ast.FuncDecl:
				if v.Body == nil {
					return false
				}
				chain = append(chain, frame{v.Body, qcsName(wsaRecv(v), v.Name.Name)})
				walk(v.Body)
				chain = chain[:len(chain)-1]
				return false
			case *ast.FuncLit:
				chain = append(chain, frame{v.Body, "func literal"})
				walk(v.Body)
				chain = chain[:len(chain)-1]
				return false
			case *ast.CallExpr:
				if len(chain) == 0 || handedOn[v] {
					return true
				}
				if isRun, live, _ := wsaWatcherLiveSeat(v); isRun && live {
					add(v)
				}
			case *ast.UnaryExpr:
				if v.Op != token.ARROW || len(chain) == 0 {
					return true
				}
				if id, ok := v.X.(*ast.Ident); ok && chans[id.Name] {
					add(v)
				}
			}
			return true
		})
	}
	walk(f)
	return out
}

// wsaWatcherUnrouted is the watcher half of the rule, over one parsed source,
// and a function for the same reason wsaUnrouted is: the controls drive it
// over planted source with no bwrap and no fixture.
//
// IT READS THE FUNCTION AND wsaWatcherPathUnrouted READS EACH OF ITS PATHS
// (ranger-base-6krjw), and both stay for the reason arm 1 and arm 4 both stay:
// this one demands that a reader route AT ALL — which a read nothing compares
// would otherwise owe nobody — and that one demands the route come before the
// arm that spends it.
func wsaWatcherUnrouted(t *testing.T, name, src string) (unrouted []string, sites int) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	for _, s := range wsaWatcherSites(f, fset) {
		sites++
		if qcsHas(qcsCalls(s.body), wsaWatcherRouter) {
			continue
		}
		// THE CRITERION ESCAPE IS READ ON THE WHOLE TEST, and the router on
		// the innermost function (wsaSite.top says why). The live half of
		// this bead's own criterion is the shape that needs it: it IS the
		// outside killer, so routing it would abstain on every run and hold
		// the check at exit 3 forever (the grokleader row below is the same
		// family), and it grades the decision in its two arms while a
		// transport closure carries the status out to them.
		top := qcsCalls(s.top)
		if qcsHas(top, wsaWatcherCriterion) || qcsHas(top, wsaCriterion) {
			continue
		}
		unrouted = append(unrouted, name+":"+strconv.Itoa(s.line)+" ("+s.owner+")")
	}
	return unrouted, sites
}

// ─── the watcher half read PER PATH (ranger-base-6krjw) ──────────────────────

// WHAT THIS ADDS TO ARM 3, which is kept and not replaced. wsaWatcherUnrouted
// asks whether the function that READ a watcher's status calls
// wwAbstainIfOutside anywhere in its body, which is the per-FUNCTION reading
// ranger-base-ussk1 replaced in arm 1 and has the same two escapes: a route
// written AFTER the arm that compares the code, and one of two reads in one
// function left unrouted while its sibling routes. The router's own docstring
// is where the order is written down — "CALL IT BEFORE ANY ARM READS THE
// CODE" — and until this arm nothing read it.
//
// WHAT IT GRADES, and it is narrower than arm 4's because arm 3's site IS the
// status read: there is no builder to step out of, no error-versus-output
// position and no Start to exclude. A watcher status is what
// wsaWatcherSites already calls a site — a LIVE runWallWatch whose value is
// used in place, or a receive from one of this file's `chan int` — and the
// path binds it to the name the read was assigned to. A failure that NAMES an
// open status, or that holds a read in its own arguments, must have had that
// status routed first on its own path.
//
// NO KILL CREDIT, and that is this arm's one measured departure from arm 4.
// Arm 4 must credit a kill past a drain, or a hung seat the house ended
// abstains forever (ADR 0097 D3's exit 3 nailed open). Nothing here needs it:
// runWallWatch runs IN PROCESS, so a member holds no watcher to signal and
// can only kill the seat's bwrap or its leader — and the watcher then writes
// its own KILLED line to the pane, which bgSeatStatusFromOutside reads as
// words and refuses to abstain on. So routing a status this house produced is
// free here rather than fatal, and the one live arm that kills its own bwrap
// routes on purpose (wallwatchlive_test.go:735, whose comment says exactly
// that). MEASURED 2026-12-27: no watcher arm in the member set needs an
// exemption, and the planted row below asserts that an unrouted read after a
// kill is still the finding. If one ever does, it goes to
// wsaWatcherSiteRegister with its reason, as grokleader's row does for arm 2.
//
// WHAT IT DELIBERATELY DOES NOT READ, so the next reader does not come back to
// it. A status carried out of a closure by its RETURN value is not followed:
// arm 4 does not grade a nested closure either, and the one member that
// transports a status that way is the criterion's own pin, which this arm
// escapes exactly as arm 3 does. A failure that reads the code through a copy
// under another name is not graded — the walk follows the read's own binding
// and nothing else. A read inside a loop is not carried out of it, so a read
// in a loop whose route is after the loop is arm 3's reading and not this
// one's. A read bound to NO name is graded only where it sits in a failure's
// own arguments: a code the fixture never named is a code the router cannot
// have been handed, and the one place to say so is where an arm spends it —
// which means a read in an `if` or `switch` CONDITION is not seen at all,
// the same boundary arm 4 draws when it declines to read a guard. And a read
// nothing ever compares owes this arm no route: it is arm 3 that demands a
// reader route AT ALL, and a code no arm reads cannot be mis-reported. All of
// them under-grade and none of them invent.
type wsaWatchStat struct {
	line   int
	routed bool
}

// wsaWatchFlow is what a path knows by the time it reaches a statement: the
// names holding a watcher's exit status, where each was read, and whether the
// router has been handed it yet.
type wsaWatchFlow struct{ status map[string]wsaWatchStat }

func (f wsaWatchFlow) fork() wsaWatchFlow {
	m := make(map[string]wsaWatchStat, len(f.status))
	for k, v := range f.status {
		m[k] = v
	}
	return wsaWatchFlow{m}
}

// wsaWatchMerge is wsaMergeFlows' direction said the other way round: a name
// is a status after a branch if ANY path out of it says so, and it is routed
// only if every path that has it says so. The lower line wins, so the finding
// names the read and not the branch.
func wsaWatchMerge(fs []wsaWatchFlow) wsaWatchFlow {
	out := wsaWatchFlow{status: map[string]wsaWatchStat{}}
	for _, f := range fs {
		for name, st := range f.status {
			cur, ok := out.status[name]
			if !ok {
				out.status[name] = st
				continue
			}
			if st.line < cur.line {
				cur.line = st.line
			}
			cur.routed = cur.routed && st.routed
			out.status[name] = cur
		}
	}
	return out
}

// wsaWatchWalk reads one file's watcher owners by path.
type wsaWatchWalk struct {
	fset     *token.FileSet
	owner    string
	chans    map[string]bool
	handedOn map[ast.Node]bool
	found    []wsaWatchFound
	graded   int
}

type wsaWatchFound struct {
	line  int
	owner string
}

// reads: is this expression a read of a watcher's exit status? The same two
// spellings wsaWatcherSites counts as a site, and for its reasons — a run
// whose value is SENT to a channel is a producer and hands the status on.
func (w *wsaWatchWalk) reads(x ast.Expr) bool {
	switch v := x.(type) {
	case *ast.CallExpr:
		if w.handedOn[v] {
			return false
		}
		isRun, live, _ := wsaWatcherLiveSeat(v)
		return isRun && live
	case *ast.UnaryExpr:
		if v.Op != token.ARROW {
			return false
		}
		id, ok := v.X.(*ast.Ident)
		return ok && w.chans[id.Name]
	}
	return false
}

// wsaWatchArgIdents is every identifier named anywhere in a call's ARGUMENTS.
// The callee is left out on purpose: `t.Errorf` must not count `t`, and
// `wwAbstainIfOutside`'s own name is not one of the things it was handed.
func wsaWatchArgIdents(c *ast.CallExpr) map[string]bool {
	out := map[string]bool{}
	for _, a := range c.Args {
		ast.Inspect(a, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				out[id.Name] = true
			}
			return true
		})
	}
	return out
}

// step is one statement's whole effect on the path, in the order ast.Inspect
// gives it, which is source order: the router closes the names it was handed,
// a failure that names an OPEN status is the finding, and the statement's own
// reads are bound last — so a read inside a failure's own arguments is graded
// at that failure and does not also arrive as an open name.
func (w *wsaWatchWalk) step(s ast.Node, in wsaWatchFlow) wsaWatchFlow {
	out := in.fork()
	bound := map[ast.Expr]string{}
	bind := func(lhs, rhs []ast.Expr) {
		if len(lhs) != len(rhs) {
			return
		}
		for i, r := range rhs {
			if !w.reads(r) {
				continue
			}
			name := ""
			if id, ok := lhs[i].(*ast.Ident); ok && id.Name != "_" {
				name = id.Name
			}
			bound[r] = name
		}
	}
	report := func(line int) {
		w.found = append(w.found, wsaWatchFound{line, w.owner})
	}
	wsaInspectHere(s, func(n ast.Node) bool {
		switch v := n.(type) {
		case *ast.AssignStmt:
			bind(v.Lhs, v.Rhs)
			// A name rebound to anything that is not a read stops being a
			// status, which is wsaSeatRead.bindings' rule in this arm's
			// much smaller vocabulary.
			for i, l := range v.Lhs {
				id, ok := l.(*ast.Ident)
				if !ok || id.Name == "_" {
					continue
				}
				if len(v.Lhs) == len(v.Rhs) && w.reads(v.Rhs[i]) {
					continue
				}
				delete(out.status, id.Name)
			}
		case *ast.ValueSpec:
			var lhs []ast.Expr
			for _, id := range v.Names {
				lhs = append(lhs, id)
			}
			bind(lhs, v.Values)
		case *ast.CallExpr:
			switch fun := v.Fun.(type) {
			case *ast.Ident:
				if fun.Name != wsaWatcherRouter {
					return true
				}
				for name := range wsaWatchArgIdents(v) {
					if st, ok := out.status[name]; ok {
						st.routed = true
						out.status[name] = st
					}
				}
			case *ast.SelectorExpr:
				if !wsaFailVerbs[fun.Sel.Name] {
					return true
				}
				named := wsaWatchArgIdents(v)
				for name, st := range out.status {
					if !named[name] {
						continue
					}
					w.graded++
					if !st.routed {
						report(st.line)
						// Routed from here on, so one unrouted read is one
						// finding however many arms go on to read it.
						st.routed = true
						out.status[name] = st
					}
				}
				// A read in the failure's own arguments is read by it
				// however it is spelled, and nothing can have routed it.
				for _, a := range v.Args {
					ast.Inspect(a, func(x ast.Node) bool {
						e, ok := x.(ast.Expr)
						if ok && w.reads(e) {
							w.graded++
							report(w.fset.Position(e.Pos()).Line)
						}
						return true
					})
				}
			}
		}
		return true
	})
	for r, name := range bound {
		if name == "" {
			continue
		}
		out.status[name] = wsaWatchStat{line: w.fset.Position(r.Pos()).Line}
	}
	return out
}

func (w *wsaWatchWalk) hooks() wsaPathHooks[wsaWatchFlow] {
	return wsaPathHooks[wsaWatchFlow]{
		fork:  func(f wsaWatchFlow) wsaWatchFlow { return f.fork() },
		merge: wsaWatchMerge,
		apply: func(s ast.Node, in wsaWatchFlow, _ bool) wsaWatchFlow { return w.step(s, in) },
		grade: func(s ast.Stmt, in wsaWatchFlow, _ bool) (wsaWatchFlow, bool) {
			out := w.step(s, in)
			stop := false
			wsaInspectHere(s, func(n ast.Node) bool {
				c, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if sel, ok := c.Fun.(*ast.SelectorExpr); ok && wsaStopVerbs[sel.Sel.Name] {
					stop = true
				}
				return true
			})
			return out, stop
		},
	}
}

// wsaWatcherHandedOn is every watcher run whose value is SENT to a channel:
// a producer and no read at all, read over the whole file because the send is
// nearly always inside a `go func()` of its own.
func wsaWatcherHandedOn(f *ast.File) map[ast.Node]bool {
	out := map[ast.Node]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if s, ok := n.(*ast.SendStmt); ok {
			if c, ok := s.Value.(*ast.CallExpr); ok {
				out[c] = true
			}
		}
		return true
	})
	return out
}

// wsaWatcherPathUnrouted is the watcher half read per path, over one parsed
// source, and a function for the same reason wsaWatcherUnrouted is: the
// controls drive it over planted source with no watcher and no fixture. It
// returns the findings and the number of failures it graded.
func wsaWatcherPathUnrouted(t *testing.T, name, src string) (unrouted []string, graded int) {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name, src, 0)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	w := &wsaWatchWalk{fset: fset, chans: wsaChanIntNames(f), handedOn: wsaWatcherHandedOn(f)}
	seen := map[ast.Node]bool{}
	for _, s := range wsaWatcherSites(f, fset) {
		body, ok := s.body.(*ast.BlockStmt)
		if !ok || seen[body] {
			continue
		}
		seen[body] = true
		// The criterion escape is arm 3's, read on the whole test for the
		// reason wsaSite.top gives. It grades nothing on today's tree — the
		// criterion's own pin carries its status out through a closure
		// return, which this walk does not follow — and it is kept because
		// its REASON is unchanged: a pin whose subject is the decision is
		// grading the rule rather than spending it.
		top := qcsCalls(s.top)
		if qcsHas(top, wsaWatcherCriterion) || qcsHas(top, wsaCriterion) {
			continue
		}
		w.owner = s.owner
		wsaScan(body, wsaWatchFlow{status: map[string]wsaWatchStat{}}, w.hooks())
	}
	sort.Slice(w.found, func(i, j int) bool { return w.found[i].line < w.found[j].line })
	for _, fd := range w.found {
		unrouted = append(unrouted, name+":"+strconv.Itoa(fd.line)+" ("+fd.owner+")")
	}
	return unrouted, w.graded
}

// wsaWatcherSiteRegister is the priced table of watcher-run seats whose
// program this rule cannot read: a `Bwrap:` field whose value is a variable.
// Same job, same arm shape and same reason as wsaVariableCommandRegister one
// table down — the hole is named rather than silently covered, and a NEW
// invisible watcher fixture cannot arrive without a reader.
var wsaWatcherSiteRegister = []struct {
	file, test, why string
	routed          bool
}{
	{
		file: "wallwatchtty_linux_test.go", test: "TestWallWatchARefusedSeatLeavesItsReasonOnDisk",
		routed: false,
		why: "EXEMPT: the table's `Bwrap` is the case's own field, and every case is a bwrap that " +
			"CANNOT RUN — the subject is the refusal runWallWatch writes to the verdict file before " +
			"any seat exists (ranger-base-r9slg), so there is no sandboxed seat for the box to kill. " +
			"It is also not a member: the ratchet reds nothing here.",
	},
}

// wsaVariableCommandRegister is the priced table of seat runs arm 1 cannot
// grade by reading the program, and there are two such spellings: an
// `exec.Command` whose program is a VARIABLE, and one whose program is a
// literal other than bwrap with the seat's line in an argument — the WRAPPER
// route (ranger-base-8752f). Each row is file · the top-level test it is in ·
// what was decided and why. It exists so that the hole is named rather than
// silently covered, and so a NEW invisible seat runner cannot arrive without a
// reader: arm 2 reds on an un-gradable site this table does not name, and on a
// row that names nothing.
//
// The disposition is not a flag this pin acts on — every ROUTED row below is
// already routed in its file and arm 2 says so by reading the owning
// function, exactly as arm 1 does. An EXEMPT row is the one shape where
// routing would be WRONG, and there is one: a seat THIS PROCESS kills. The
// criterion cannot tell our own SIGKILL from the box's, so routing it would
// abstain on every ordinary run and hold the wall check at exit 3 forever
// (ADR 0097 D3) — which is the one direction D5's watchdog reports as silence
// rather than as a wall regression.
var wsaVariableCommandRegister = []struct {
	file, test, why string
	routed          bool
}{
	{
		file: "bwraphide_qa_test.go", test: "TestLiveBwrapHideIsNotWalkedAroundThroughProcRoot",
		routed: true,
		why: "argv[0] is the rendered bwrap argv for the walled arm and `sh` for the control, " +
			"so the program is a variable. The fatal it guards reads the status as the probe failing, " +
			"which is the same false red a literal site has.",
	},
	{
		file: "wallwatchbackstoplive_linux_test.go", test: "TestLiveWallWatchBackstopKillsASeatWhoseWatcherIsGone",
		routed: true,
		why: "the seat runner is posse's own wall-watch verb, exec'd as os.Executable(), not bwrap — " +
			"bwrap is its argument. The fatal reads a missing bgpid file as the seat never running, " +
			"so a watcher the box ended arrives as that finding; the status is read before this " +
			"process's own Kill and non-blocking, since a slow watcher must still reach the fatal.",
	},
	{
		file: "wallwatchbackstoplive_linux_test.go", test: "TestLiveWallWatchBackstopFilesAWatcherThatDiedUnderARunningSeat",
		routed: true,
		why:    "the same runner and the same fatal as the arm above, in the other D3 arm.",
	},
	{
		file: "wallwatchbackstoplive_linux_test.go", test: "TestLiveWallWatchBackstopKillsASeatOrphanedWithItsWatcherGone",
		routed: true,
		why: "the same runner and the same fatal again, in ranger-base-5k7vf's arm — the seat whose " +
			"watcher AND bwrap are both gone. This one SIGKILLs the watcher itself, as the two above " +
			"do, so the status read at the fatal is read BEFORE that kill and non-blocking.",
	},
	{
		file: "wallunixlive_test.go", test: "TestLiveWallUnixScopesSignalsToTheSeat",
		routed: true,
		why: "THE WRAPPER ROUTE: the second loop's arms start `sh -c 'bwrap \"$@\"; :'`, so the seat's " +
			"line is an argument and the program is `sh`. Those arms have no status anybody may route — " +
			"the sh's Start error is a start failure and never a signal, and THIS TEST SIGKILLs the sh " +
			"after reading the seat's self-report and discards its Wait error, which is the grokleader " +
			"row's reason one line down. The routing this row asserts is the first loop's, over the " +
			"literal `exec.Command(\"bwrap\", argv...)` arm, where there is a status and arm 1 reads it.",
	},
	{
		file: "wallruntimeconfig_qa_test.go", test: "TestLiveWallRuntimeConfigCodexRunsWithMemoriesDBReadOnly",
		routed: true,
		why: "the variable program is the real codex binary, run UNCAGED once before the wall renders so " +
			"that the memories db is codex's own (ranger-base-sj78i). It is no seat, but its failure is a " +
			"fatal, and a box SIGKILL would read as codex failing to make the db, so it routes like one. " +
			"The two runs under the wall are literal `exec.Command(\"bwrap\", …)` and arm 1 grades them.",
	},
	{
		file: "grokleader_qa_test.go", test: "TestLiveWallGrokLeaderUseLeaderTUIStartsNoLeader",
		routed: false,
		why: "EXEMPT: the program is util-linux `script`, which holds the bwrap line under a pty, and " +
			"THIS TEST kills it — `cmd.Process.Kill()` on both arms, by design, after the socket " +
			"deadline. Every run therefore ends `signal: killed` and the criterion cannot tell that " +
			"from the box's kill, so routing it would abstain always. Nothing here reads the exit as " +
			"a verdict either: the arms read whether leader.sock appeared and whether any leader " +
			"process is still alive.",
	},
}

// TestQAEveryWallMemberSeatRunRoutesTheAbstention is the widening of
// ranger-base-evx07's one file to the whole of ADR 0097 D3's member set.
func TestQAEveryWallMemberSeatRunRoutesTheAbstention(t *testing.T) {
	t.Parallel()
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), "_test.go") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	members, memberFiles, sites := 0, 0, 0
	var unrouted []string
	// Arm 2's two halves, collected over the same walk: the un-gradable
	// sites found, and the register rows they match. wrapperFound is the
	// subset taking the wrapper route, counted on its own because an
	// invisible spelling does not lower the count of the visible ones —
	// internal/treepins' `wrapped` floor is the same reading for the same
	// reason (ranger-base-8752f).
	found := map[string]bool{}
	wrapperFound := map[string]bool{}
	matched := map[int]bool{}
	// Arm 3 is the watcher-run half (ranger-base-jqdm2), collected the same
	// way: its own unrouted sites, and its own register.
	wSites := 0
	var wUnrouted []string
	// Arm 5 is that watcher half read PER PATH (ranger-base-6krjw): the
	// failures that name a watcher's status, and whether the router had it
	// first.
	wpGraded := 0
	var wpUnrouted []string
	// Arm 4 is the same seat runs read PER PATH (ranger-base-ussk1): the
	// failures that read a seat's own status, and what their path had done.
	pGraded, pCredited := 0, 0
	var pUnrouted []string
	wFound := map[string]bool{}
	wMatched := map[int]bool{}
	for _, name := range names {
		src, rerr := os.ReadFile(name)
		if rerr != nil {
			t.Fatal(rerr)
		}
		fset := token.NewFileSet()
		f, perr := parser.ParseFile(fset, name, src, 0)
		if perr != nil {
			t.Fatalf("%s: %v", name, perr)
		}
		mem := wsaMembers(f)
		if len(mem) == 0 {
			continue
		}
		members += len(mem)
		memberFiles++

		bad, n := wsaUnrouted(t, name, string(src))
		sites += n
		unrouted = append(unrouted, bad...)

		pBad, pn, pc := wsaPathUnrouted(t, name, string(src))
		pGraded += pn
		pCredited += pc
		pUnrouted = append(pUnrouted, pBad...)

		wBad, wn := wsaWatcherUnrouted(t, name, string(src))
		wSites += wn
		wUnrouted = append(wUnrouted, wBad...)

		wpBad, wpn := wsaWatcherPathUnrouted(t, name, string(src))
		wpGraded += wpn
		wpUnrouted = append(wpUnrouted, wpBad...)

		// The watcher half's register: a runWallWatch whose Bwrap is a
		// variable, so this rule cannot tell whether it starts a seat.
		for _, d := range f.Decls {
			fn, ok := d.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(x ast.Node) bool {
				c, ok := x.(*ast.CallExpr)
				if !ok {
					return true
				}
				isRun, _, readable := wsaWatcherLiveSeat(c)
				if !isRun || readable {
					return true
				}
				wFound[name+"\x00"+fn.Name.Name] = true
				for i, row := range wsaWatcherSiteRegister {
					if row.file == name && row.test == fn.Name.Name {
						wMatched[i] = true
						if row.routed && !qcsHas(qcsCalls(fn.Body), wsaWatcherRouter) {
							t.Errorf("%s: %s is registered as routing the abstention for a watcher-run seat whose bwrap argv is a variable, and it does not call %s. %s", name, fn.Name.Name, wsaWatcherRouter, row.why)
						}
						if !row.routed && qcsHas(qcsCalls(fn.Body), wsaWatcherRouter) {
							t.Errorf("%s: %s is registered EXEMPT and now calls %s. Read the row before you keep it: %s", name, fn.Name.Name, wsaWatcherRouter, row.why)
						}
						return true
					}
				}
				t.Errorf("%s:%d: %s runs a seat through %s whose bwrap argv is a VARIABLE, and no row of wsaWatcherSiteRegister names it. This rule reads the literal `Bwrap: []string{\"bwrap\", …}`, so a fixture spelled this way is invisible to it. Add a row saying whether this site routes %s (ranger-base-jqdm2's reason: a seat the box SIGKILLs is silent and the watcher hands that back as 128+9, which every arm here compares to a number it expected) or why routing it would be wrong.",
					name, fset.Position(c.Pos()).Line, fn.Name.Name, wsaWatcherRun, wsaWatcherRouter)
				return true
			})
		}

		// Arm 2's half, in the same member file: every seat run this pin
		// cannot grade by reading it, each of which needs a register row.
		for _, u := range wsaUngradableSeatRuns(f, fset) {
			key := name + "\x00" + u.fn.Name.Name
			found[key] = true
			spelling := "whose program is a VARIABLE"
			if u.wrapper {
				wrapperFound[key] = true
				spelling = "through a WRAPPER — the program is a literal that is not bwrap and the seat's line reaches the call in an argument"
			}
			row := -1
			for i, r := range wsaVariableCommandRegister {
				if r.file == name && r.test == u.fn.Name.Name {
					row = i
					break
				}
			}
			if row >= 0 {
				if matched[row] {
					continue // one reading per row, however many sites it holds
				}
				matched[row] = true
				r := wsaVariableCommandRegister[row]
				if r.routed && !qcsHas(qcsCalls(u.fn.Body), wsaRouter) {
					t.Errorf("%s: %s is registered as routing the abstention for a seat run this pin cannot grade by reading it, and it does not call %s. %s", name, u.fn.Name.Name, wsaRouter, r.why)
				}
				if !r.routed && qcsHas(qcsCalls(u.fn.Body), wsaRouter) {
					t.Errorf("%s: %s is registered EXEMPT and now calls %s. Read the row before you keep it: %s", name, u.fn.Name.Name, wsaRouter, r.why)
				}
				continue
			}
			t.Errorf("%s:%d: %s runs a seat %s, and no row of wsaVariableCommandRegister names it. Arm 1's rule reads the program — `exec.Command(\"bwrap\", …)` and its absolute path — so a seat run spelled this way it cannot grade, and the register is what keeps the hole named rather than silently covered. Add a row saying whether this site routes the abstention (ranger-base-k2quj's reason: a seat the box SIGKILLs is silent and exits 128+9, which a success arm reds and a refusal arm PASSES) or why routing it would be wrong.",
				name, u.line, u.fn.Name.Name, spelling)
		}
	}

	for _, u := range unrouted {
		t.Errorf("%s runs a seat inside a rendered wall and does not route the abstention. Call %s(t, <what ran>, err, out) with the run's status before anything reads it: a seat the box ends says NOTHING and exits 128+9 or 128+15, so an unguarded runner reduces it to `err == nil` and a refusal arm PASSES on it while a success arm REDS — and that red is ADR 0097 D3's exit 1, which ADR 0088 D5's ratchet files as one P1 `-l code` bead against whoever landed last (ranger-base-a688i, -w6kke, -axt1f, -s9h52 were all this). The abstention is D3's exit 3: never a pass, never a red. bwrapgitrefslive_test.go holds the criterion and what was measured of it.",
			u, wsaRouter)
	}

	for _, u := range wUnrouted {
		t.Errorf("%s runs a seat through %s, or reads the status of one, and does not route the abstention. Call %s(t, <what ran>, code, said) with the watcher's exit code before anything compares it to a number: a seat the box ends says NOTHING and the watcher hands that back as 128+9 or 128+15, so a `want 1`, a `want 7` or a `want 137` reads a death that measured nothing as a wall regression — ADR 0097 D3's exit 1, which ADR 0088 D5's ratchet files as one P1 `-l code` against whoever landed last. ranger-base-jqdm2 was exactly that: `watcher exit = 137, want 7 (the seat's own): NOTHING`, charged to a landing that compiles no watcher. The abstention is D3's exit 3: never a pass, never a red. wallwatchlive_test.go holds the door and bwrapgitrefslive_test.go the criterion.",
			u, wsaWatcherRun, wsaWatcherRouter)
	}

	for _, u := range wpUnrouted {
		t.Errorf("%s is a watcher's exit status read on a path that had not routed the abstention (%s) by the time an arm compared it. The arm above reads the FUNCTION and this one reads each of its paths, because %s's own docstring says CALL IT BEFORE ANY ARM READS THE CODE and a route written after the comparison satisfies the function and not the order: a seat the box ends says NOTHING, the watcher hands that back as 128+9 or 128+15, and a `want 1`, a `want 7` or a `want 137` then reads a death that measured nothing as a wall regression — ADR 0097 D3's exit 1, which ADR 0088 D5's ratchet files as one P1 `-l code` against whoever landed last. ranger-base-jqdm2 was exactly that. The second escape this reads is a function with TWO status reads whose sibling keeps the only route; each read is routed on its own here. The abstention is D3's exit 3: never a pass, never a red.",
			u, wsaWatcherRouter, wsaWatcherRouter)
	}

	for _, u := range pUnrouted {
		t.Errorf("%s reads the status of a seat it ran, on a path that neither routed the abstention (%s) nor ended a seat it had just found alive — a kill in a select's `default` clause past a receive of that status, which is the only way a test knows the thing it signalled was still there. The arm above reads the RUNNER and this one reads each of its PATHS, because a runner that routes on one exit and reports a raw status on another is green there: ranger-base-3shug was exactly that, a P1 `-l code` reading `exit status 137, and the seat said NOTHING` from the one path of an already-routed runner that never asked. A seat the box ends says NOTHING and exits 128+9 or 128+15, and ADR 0088 D5's ratchet files that against whoever landed last. The abstention is D3's exit 3: never a pass, never a red.",
			u, wsaRouter)
	}

	for i, row := range wsaWatcherSiteRegister {
		if !wMatched[i] {
			t.Errorf("wsaWatcherSiteRegister row %d names %s in %s, and this walk found no watcher-run seat with a variable bwrap argv there. A stale row is a hole nobody is reading any more: delete it, or follow the site to its new home.", i, row.test, row.file)
		}
	}

	for i, row := range wsaVariableCommandRegister {
		if !matched[i] {
			t.Errorf("wsaVariableCommandRegister row %d names %s in %s, and this walk found no seat run there that arm 1 cannot grade — neither a variable program nor the wrapper route. A stale row is a hole nobody is reading any more: delete it, or follow the site to its new home.", i, row.test, row.file)
		}
	}

	// THE CONTROLS. A pin over a derived set is satisfied by deriving
	// nothing, so each count is floored at well under today's reading and
	// the whole census is logged. 55 members in 24 files with 33 literal
	// bwrap seat runs on 2026-11-22; the floors are there to catch a seed
	// that stopped matching, not a bead that deletes a test.
	if members < 40 || memberFiles < 18 {
		t.Errorf("this pin found %d members in %d files (55 in 24 on 2026-11-22) — the `%s` reading has stopped matching and the class this holds is losing members silently",
			members, memberFiles, wallVenueMemberPattern)
	}
	if sites < 25 {
		t.Errorf("this pin found %d bwrap seat runs in the member set (33 on 2026-11-22) — the literal reading has stopped matching, and an unrouted runner would now pass", sites)
	}
	if len(found) < 3 {
		t.Errorf("this pin found %d member tests running a seat it cannot grade by reading it (5 on 2026-11-22) — arm 2's reading has stopped matching and the register is holding nothing", len(found))
	}
	// And the wrapper route's own floor (ranger-base-8752f). The floor above
	// cannot ask it: a spelling the key cannot see does not lower the count of
	// the ones it can, which is how this route was invisible to both halves
	// for as long as it was. MEASURED 2026-11-22 at 330d6940: one member test
	// takes it — wallunixlive_test.go's `sh -c 'bwrap "$@"; :'` arm.
	if len(wrapperFound) < 1 {
		t.Errorf("this pin found %d member tests launching a seat through a wrapper (1 on 2026-11-22: wallunixlive_test.go's `sh -c 'bwrap \"$@\"; :'` arm) — with none in the tree, nothing but the planted rows in TestQAWallMemberAbstentionRuleMatchesWhatItClaims holds the widening, and a later narrowing of wsaWrappedSeatRun would be green here. If the route really has gone, say so and take this floor out — do not lower it.", len(wrapperFound))
	}
	// The watcher half's floors (ranger-base-jqdm2). MEASURED 2026-11-22: 8
	// sites in the three member files that run a seat that way — 2 runs read
	// in place and 6 reads of a status a producer handed to a channel (the
	// three other live runWallWatch fixtures ARE those producers, so they are
	// counted at their read and not twice).
	if wSites < 6 {
		t.Errorf("this pin found %d watcher-run status sites in the member set (8 on 2026-11-22) — the `%s` reading or the chan-int reading has stopped matching, and an unrouted watcher member would now pass", wSites, wsaWatcherRun)
	}
	if len(wFound) < 1 {
		t.Errorf("this pin found %d member tests running a watcher seat with a variable bwrap argv (1 row on 2026-11-22) — arm 3's register is holding nothing", len(wFound))
	}
	// Arm 4's floors (ranger-base-ussk1). MEASURED 2026-12-27 over the member
	// set: 15 graded failures and 1 of them credited by a drained kill. The
	// second floor is the one that matters — it is this rule's own negative
	// case, the path that must NOT route, and with none of it in the tree the
	// rule has nothing to be wrong about and a narrowing of the credit would
	// be green here.
	if pGraded < 8 {
		t.Errorf("this pin graded %d failure(s) that read a seat's own status (15 on 2026-12-27) — the status reading has stopped matching, and a runner that reports a raw status on one of its paths would now pass. The key is the ERROR of a Run/Wait/Output/CombinedOutput on a bwrap command or on a builder's result, named at the failure or carried there down a channel", pGraded)
	}
	if pCredited < 1 {
		t.Errorf("this pin found %d failure(s) on a path that ended the seat after draining its status (1 on 2026-12-27: bgLive.packUnderALiveSeat's deadline in bwrapgitrefslive_test.go) — that is the path this rule must keep UNROUTED, because routing a hung seat we killed ourselves abstains forever (ADR 0097 D3's exit 3 nailed open). With none of it, the credit arm is unexercised", pCredited)
	}
	// Arm 5's floor (ranger-base-6krjw). MEASURED 2026-12-27 over the member
	// set: 8 failures naming a watcher's status, every one of them routed
	// first. There is no second floor to write, because this arm has no
	// credit: the docstring above measures why a watcher-run member never
	// needs one, so the rule's whole negative case is the planted rows.
	if wpGraded < 5 {
		t.Errorf("this pin graded %d failure(s) naming a watcher's own status (8 on 2026-12-27) — the read-to-name reading has stopped matching, and an arm that compares a code the router has not been handed yet would now pass. The key is a LIVE runWallWatch used in place or a receive from a chan int, bound to the name it was assigned to and named at the failure", wpGraded)
	}
	t.Logf("%d members in %d files, %d literal bwrap seat runs, %d un-gradable member tests (%d of them through a wrapper), %d watcher-run sites, %d variable-argv watcher tests, %d status-reading failures graded per path (%d credited to a drained kill), %d watcher-status failures graded per path", members, memberFiles, sites, len(found), len(wrapperFound), wSites, len(wFound), pGraded, pCredited, wpGraded)
}

// TestQAWallMemberAbstentionRuleMatchesWhatItClaims drives the rule above
// over planted source, positive and negative. The live answer is zero
// unrouted sites once this bead lands, which is exactly when a rule that
// matches nothing looks identical to a tree that is clean.
func TestQAWallMemberAbstentionRuleMatchesWhatItClaims(t *testing.T) {
	t.Parallel()
	const head = "package posse\n"
	for _, c := range []struct {
		name string
		src  string
		want int // unrouted sites
	}{
		{"a runner that routes is clean", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("bwrap", "sh", "-c", "x").CombinedOutput()
	bgSeatAbstainIfOutside(t, "x", err, string(out))
	_ = out
}`, 0},
		{"a runner that does not route is the finding", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("bwrap", "sh", "-c", "x").CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 1},
		{"the criterion's own pin is not a finding", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("bwrap", "sh", "-c", "x").CombinedOutput()
	if !bgSeatEndedFromOutside(err) { t.Fatal("x") }
}`, 0},
		{"a closure runner is read, not its test", head + `
func TestLiveWallX(t *testing.T) {
	try := func(s string) bool {
		out, err := exec.Command("bwrap", "/bin/sh", "-c", s).CombinedOutput()
		_ = out
		return err == nil
	}
	bgSeatAbstainIfOutside(t, "x", nil, "")
	_ = try
}`, 1},
		{"routing inside the closure is what counts", head + `
func TestLiveWallX(t *testing.T) {
	try := func(s string) bool {
		out, err := exec.Command("bwrap", "/bin/sh", "-c", s).CombinedOutput()
		bgSeatAbstainIfOutside(t, "x", err, string(out))
		return err == nil
	}
	_ = try
}`, 0},
		{"a BUILDER steps out to the function that runs", head + `
func TestLiveWallX(t *testing.T) {
	walled := func(s string) *exec.Cmd { return exec.Command("bwrap", "/bin/sh", "-c", s) }
	out, err := walled("x").CombinedOutput()
	bgSeatAbstainIfOutside(t, "x", err, string(out))
	_ = out
}`, 0},
		{"a builder whose caller does not route is the finding", head + `
func TestLiveWallX(t *testing.T) {
	walled := func(s string) *exec.Cmd { return exec.Command("bwrap", "/bin/sh", "-c", s) }
	out, err := walled("x").CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 1},
		{"CommandContext is read too", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.CommandContext(ctx, "bwrap", "/bin/sh", "-c", "x").CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 1},
		{"a seat run started and waited is read", head + `
func TestLiveWallX(t *testing.T) {
	cmd := exec.Command("bwrap", "sh", "-c", "x")
	if err := cmd.Start(); err != nil { t.Fatal(err) }
	if err := cmd.Wait(); err != nil { t.Fatal(err) }
}`, 1},
		{"a command that is not bwrap is nobody's seat", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("git", "status").CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 0},
		{"a variable program is invisible to this rule", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command(args[0], args[1:]...).CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 0},
		// ranger-base-8752f: the program read as a command word rather than
		// compared to `"bwrap"`, and the two neighbours that must stay out.
		{"the seat named by its absolute path is the same direct run", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("/usr/bin/bwrap", "sh", "-c", "x").CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 1},
		{"a program whose NAME merely carries the letters is nobody's seat", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("bwrap-wrapper", "sh", "-c", "x").CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 0},
		{"the WRAPPER route is not arm 1's — the register carries it", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("sh", "-c", "bwrap --dev-bind / / /bin/true").CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 0},
	} {
		got, _ := wsaUnrouted(t, "planted.go", c.src)
		if len(got) != c.want {
			t.Errorf("%s: the rule found %d unrouted site(s) %v, want %d", c.name, len(got), got, c.want)
		}
	}

	// ARM 4'S KEY, over planted source: the same runners read PER PATH
	// (ranger-base-ussk1). Each row says how many findings the rule makes, how
	// many failures it GRADED and how many of those a drained kill credited —
	// all three, because the two counts are where most of this rule's mutants
	// show and a row that only counted findings would pass a rule that had
	// stopped reading anything.
	for _, c := range []struct {
		name                           string
		src                            string
		want, wantGraded, wantCredited int
	}{
		{"a runner that routes before the fatal is clean", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("bwrap", "sh", "-c", "x").CombinedOutput()
	bgSeatAbstainIfOutside(t, "x", err, string(out))
	if err != nil { t.Fatalf("the seat exited badly: %v", err) }
}`, 0, 1, 0},
		// ranger-base-3shug's own shape, which is this arm's whole reason:
		// one exit path routes and the other reads the status raw, and the
		// per-function arm above is green on it.
		{"one exit routes and the ready wait does not", head + `
func TestLiveWallX(t *testing.T) {
	cmd := exec.Command("bwrap", "sh", "-c", "x")
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	for {
		if ready() { break }
		select {
		case werr := <-waited:
			t.Fatalf("the walled seat died before it came up: %v", werr)
		case <-time.After(20 * time.Millisecond):
		}
	}
	err := <-waited
	bgSeatAbstainIfOutside(t, "x", err, "")
	if err != nil { t.Fatalf("the seat exited badly: %v", err) }
}`, 1, 2, 0},
		{"the same runner with both paths routed is clean", head + `
func TestLiveWallX(t *testing.T) {
	cmd := exec.Command("bwrap", "sh", "-c", "x")
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	for {
		if ready() { break }
		select {
		case werr := <-waited:
			bgSeatAbstainIfOutside(t, "x", werr, "")
			t.Fatalf("the walled seat died before it came up: %v", werr)
		case <-time.After(20 * time.Millisecond):
		}
	}
	err := <-waited
	bgSeatAbstainIfOutside(t, "x", err, "")
	if err != nil { t.Fatalf("the seat exited badly: %v", err) }
}`, 0, 2, 0},
		// THE CREDIT AND ITS NEGATIVE, and these two rows are the ones the
		// live member set cannot hold: MEASURED 2026-12-27, crediting ANY
		// kill rather than one past a drain leaves the whole member set
		// green, so the planted pair is the only thing that keeps the drain
		// in the key. A kill written as a plain statement cannot know the
		// thing it signalled was still alive — the pre-fix wait killed a pid
		// that had been dead for 28 seconds and read 137 off the corpse.
		{"a kill in a select default past a receive is the path that must NOT route", head + `
func TestLiveWallX(t *testing.T) {
	cmd := exec.Command("bwrap", "sh", "-c", "x")
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	select {
	case werr := <-waited:
		bgSeatAbstainIfOutside(t, "x", werr, "")
		t.Fatalf("the seat died: %v", werr)
	default:
		_ = cmd.Process.Kill()
		t.Fatalf("still running at the deadline: %s", bgSeatAccount(<-waited, ""))
	}
}`, 0, 2, 1},
		{"the same kill with no drain before it is not credited", head + `
func TestLiveWallX(t *testing.T) {
	cmd := exec.Command("bwrap", "sh", "-c", "x")
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	_ = cmd.Process.Kill()
	t.Fatalf("still running at the deadline: %s", bgSeatAccount(<-waited, ""))
}`, 1, 1, 0},
		{"a path that both killed and routed can honestly be one or the other", head + `
func TestLiveWallX(t *testing.T) {
	cmd := exec.Command("bwrap", "sh", "-c", "x")
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	select {
	case werr := <-waited:
		t.Logf("%v", werr)
	default:
		bgSeatAbstainIfOutside(t, "x", nil, "")
		_ = cmd.Process.Kill()
		t.Fatalf("still running at the deadline: %s", bgSeatAccount(<-waited, ""))
	}
}`, 1, 1, 0},
		// THE MERGE, and its negative. wallclaudeprojects_qa_test.go:460 is
		// this exact shape live, and MEASURED 2026-12-27 a strictly one-way
		// walk (bgaAccountFails') reds it.
		{"a branch that ENDS the path does not take the routing of the one that falls through", head + `
func TestLiveWallX(t *testing.T) {
	cmd := exec.Command("bwrap", "sh", "-c", "x")
	done := make(chan struct{})
	var runErr error
	go func() { runErr = cmd.Wait(); close(done) }()
	select {
	case <-done:
		bgSeatAbstainIfOutside(t, "x", runErr, "")
	case <-time.After(90 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatalf("it hung for 90s")
	}
	if runErr != nil { t.Fatalf("the seat ended badly: %v", runErr) }
}`, 0, 1, 0},
		{"a branch that FALLS THROUGH unrouted does", head + `
func TestLiveWallX(t *testing.T) {
	cmd := exec.Command("bwrap", "sh", "-c", "x")
	done := make(chan struct{})
	var runErr error
	go func() { runErr = cmd.Wait(); close(done) }()
	select {
	case <-done:
		bgSeatAbstainIfOutside(t, "x", runErr, "")
	case <-time.After(90 * time.Second):
		t.Errorf("it hung for 90s")
	}
	if runErr != nil { t.Fatalf("the seat ended badly: %v", runErr) }
}`, 1, 1, 0},
		// WHAT IS A STATUS AND WHAT IS NOT. Each of these three is a mutant
		// of the key that reds a correct member or blinds the rule, and each
		// was measured against the live set on 2026-12-27: Start as a status
		// verb reds 7 correct runners, the output read beside the error reds
		// mcpstrict_live_test.go's refusal arm, and a body-wide reading of
		// the names reds 18.
		{"a Start error is a start failure and never a wait status", head + `
func TestLiveWallX(t *testing.T) {
	cmd := exec.Command("bwrap", "sh", "-c", "x")
	if err := cmd.Start(); err != nil { t.Fatalf("could not start the walled seat: %v", err) }
	if err := cmd.Wait(); err != nil {
		bgSeatAbstainIfOutside(t, "x", err, "")
		t.Fatalf("the seat exited badly: %v", err)
	}
}`, 0, 1, 0},
		{"the OUTPUT is not the status: the refusal arm fires where the error is nil", head + `
func TestLiveWallX(t *testing.T) {
	if out, err := exec.Command("bwrap", "sh", "-c", "x").CombinedOutput(); err == nil {
		t.Fatalf("the write was allowed under the wall: %s", out)
	} else {
		bgSeatAbstainIfOutside(t, "x", err, string(out))
	}
}`, 0, 0, 0},
		{"a rebinding of the name clears the status", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("bwrap", "sh", "-c", "x").CombinedOutput()
	err = os.WriteFile("f", out, 0o644)
	if err != nil { t.Fatalf("the fixture could not write what the seat said: %v", err) }
	bgSeatAbstainIfOutside(t, "x", nil, "")
}`, 0, 0, 0},
		{"a run of something that is not a seat is nobody's status", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("bwrap", "sh", "-c", "x").CombinedOutput()
	bgSeatAbstainIfOutside(t, "x", err, string(out))
	gout, gerr := exec.Command("git", "status").CombinedOutput()
	if gerr != nil { t.Fatalf("the control's git failed: %v %s", gerr, gout) }
}`, 0, 0, 0},
		// THE BUILDER, which is how mcpstrict_live_test.go runs its seat: the
		// bwrap literal is in a func literal that returns the command and
		// runs nothing, so the RUN is `walled(…).CombinedOutput()` and arm 1
		// already steps out to the function that makes it.
		{"a builder's result run is a seat run", head + `
func TestLiveWallX(t *testing.T) {
	walled := func(s string) *exec.Cmd { return exec.Command("bwrap", "/bin/sh", "-c", s) }
	out, err := walled("x").CombinedOutput()
	if err != nil { t.Fatalf("the seat exited badly: %v %s", err, out) }
}`, 1, 1, 0},
		{"a failure inside a nested closure is not this owner's path", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("bwrap", "sh", "-c", "x").CombinedOutput()
	later := func(err error) { t.Fatalf("a different err, on a path of its own: %v", err) }
	bgSeatAbstainIfOutside(t, "x", err, string(out))
	if err != nil { t.Fatalf("the seat exited badly: %v", err) }
	_ = later
}`, 0, 1, 0},
		{"the account in the message is a status read however the carrier is named", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("bwrap", "sh", "-c", "x").CombinedOutput()
	e := wrap(err)
	t.Fatalf("the seat exited badly: %s", bgSeatAccount(e, string(out)))
}`, 1, 1, 0},
		{"the criterion's own pin is graded nowhere", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("bwrap", "sh", "-c", "x").CombinedOutput()
	if !bgSeatEndedFromOutside(err) { t.Fatalf("x: %v", err) }
}`, 0, 0, 0},
	} {
		got, graded, credited := wsaPathUnrouted(t, "planted.go", c.src)
		if len(got) != c.want || graded != c.wantGraded || credited != c.wantCredited {
			t.Errorf("%s: the per-path rule found %d finding(s) %v over %d graded failure(s), %d credited to a drained kill; want %d, %d and %d",
				c.name, len(got), got, graded, credited, c.want, c.wantGraded, c.wantCredited)
		}
	}

	// ARM 2'S KEY, over planted source: the seat runs this pin cannot grade
	// by reading the program, and the neighbours that are no seat at all.
	// ranger-base-udagn's planted pair is the first two rows — the same probe
	// twice, the only difference being how the argv is spelled, which is what
	// made the green a reading when arm 1 saw the first and nothing saw the
	// second.
	for _, c := range []struct {
		name             string
		src              string
		want, wantWrappd int
	}{
		{"the literal bwrap argv entry is arm 1's and nobody's here", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("bwrap", "--dev-bind", "/", "/", "/bin/true").CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 0, 0},
		{"the same seat through a shell is the wrapper route", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("sh", "-c", "bwrap --dev-bind / / /bin/true").CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 1, 1},
		{"CommandContext takes the wrapper route too", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.CommandContext(ctx, "sh", "-c", "bwrap --dev-bind / / /bin/true").CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 1, 1},
		{"the seat's absolute path inside the command line", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("sh", "-c", "exec /usr/bin/bwrap --dev-bind / / /bin/true").CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 1, 1},
		{"the line built one hop away, wallunixlive's own shape", head + `
func TestLiveWallX(t *testing.T) {
	line := "bwrap \"$@\"; :"
	out, err := exec.Command("sh", append([]string{"-c", line, "sh"}, args...)...).CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 1, 1},
		{"the argv appended one hop away and joined into the line", head + `
func TestLiveWallX(t *testing.T) {
	var q []string
	q = append(q, "bwrap")
	out, err := exec.Command("script", "-qfec", strings.Join(q, " "), "/dev/null").CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 1, 1},
		{"a variable program is the OTHER half of the register", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command(args[0], args[1:]...).CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 1, 0},
		{"a shell line that is no seat", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("sh", "-c", "git status --porcelain").CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 0, 0},
		{"a shell line naming a neighbour of bwrap", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("sh", "-c", "bwraptest && bwrap-wrapper && echo bwrap.sh").CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 0, 0},
		{"a skip message that says the word reaches no call", head + `
func TestLiveWallX(t *testing.T) {
	why := "NOTHING MEASURED: no bwrap on this host"
	out, err := exec.Command("git", "status").CombinedOutput()
	if err != nil { t.Skipf("%s: %s", why, out) }
}`, 0, 0},
		{"a run of something that is not a seat at all", head + `
func TestLiveWallX(t *testing.T) {
	out, err := exec.Command("git", "status").CombinedOutput()
	if err != nil { t.Fatal(string(out)) }
}`, 0, 0},
	} {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "planted.go", c.src, 0)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		got := wsaUngradableSeatRuns(f, fset)
		wrapped := 0
		for _, u := range got {
			if u.wrapper {
				wrapped++
			}
		}
		if len(got) != c.want || wrapped != c.wantWrappd {
			t.Errorf("%s: arm 2's key found %d un-gradable site(s), %d of them through a wrapper; want %d and %d", c.name, len(got), wrapped, c.want, c.wantWrappd)
		}
	}

	// THE WATCHER-RUN HALF's controls (ranger-base-jqdm2), over the same
	// planted-source rule. Every row is a shape the three real member files
	// have, plus the two negatives that say what this rule must NOT claim.
	for _, c := range []struct {
		name string
		src  string
		want int // unrouted sites
	}{
		{"a live watcher fixture that routes is clean", head + `
func TestLiveWallX(t *testing.T) {
	got := runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}, Stdout: &out})
	wwAbstainIfOutside(t, "x", got, out.String())
	if got != 7 { t.Errorf("x") }
}`, 0},
		{"a live watcher fixture that does not route is the finding", head + `
func TestLiveWallX(t *testing.T) {
	got := runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}, Stdout: &out})
	if got != 7 { t.Errorf("x") }
}`, 1},
		{"the run in a goroutine and the read in a closure are ONE owner", head + `
func TestLiveWallX(t *testing.T) {
	code := make(chan int, 1)
	go func() { code <- runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}}) }()
	t.Run("arm", func(t *testing.T) {
		c := <-code
		wwAbstainIfOutside(t, "x", c, "")
		if c != 1 { t.Errorf("x") }
	})
}`, 0},
		{"the same shape with the routing deleted is the finding, at the READ", head + `
func TestLiveWallX(t *testing.T) {
	code := make(chan int, 1)
	go func() { code <- runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}}) }()
	t.Run("arm", func(t *testing.T) {
		c := <-code
		if c != 1 { t.Errorf("x") }
	})
}`, 1},
		{"TWO arms, and an arm that loses its routing is found although its sibling keeps one", head + `
func TestLiveWallX(t *testing.T) {
	code := make(chan int, 1)
	go func() { code <- runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}}) }()
	t.Run("killed", func(t *testing.T) {
		c := <-code
		wwAbstainIfOutside(t, "x", c, "")
		if c != 137 { t.Errorf("x") }
	})
	t.Run("control", func(t *testing.T) {
		c := <-code
		if c != 7 { t.Errorf("x") }
	})
}`, 1},
		{"a transport closure in a test whose subject is the criterion is not a finding", head + `
func TestLiveWallX(t *testing.T) {
	run := func(script string) (int, string) {
		code := make(chan int, 1)
		go func() { code <- runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}}) }()
		c := <-code
		return c, ""
	}
	got, said := run("x")
	if !bgSeatStatusFromOutside(got, false, said) { t.Fatal("x") }
}`, 0},
		{"the SAME closure in a test that grades nothing is still the finding", head + `
func TestLiveWallX(t *testing.T) {
	run := func(script string) (int, string) {
		code := make(chan int, 1)
		go func() { code <- runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}}) }()
		c := <-code
		return c, ""
	}
	got, said := run("x")
	if got != 7 { t.Fatal(said) }
}`, 1},
		{"a run whose value is handed to a channel is a producer, not a site", head + `
func TestLiveWallX(t *testing.T) {
	code := make(chan int, 1)
	go func() { code <- runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}}) }()
	_ = code
}`, 0},
		{"a helper that takes the channel is read by its own parameter", head + `
func wwWaitX(t *testing.T, code chan int, said *wwSaid) {
	if c := <-code; c != 1 { t.Errorf("x") }
}
func TestLiveWallX(t *testing.T) { wwWaitX(t, nil, nil) }`, 1},
		{"the criterion's own pin is not a finding", head + `
func TestLiveWallX(t *testing.T) {
	got := runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}})
	if !bgSeatStatusFromOutside(got, false, "") { t.Fatal("x") }
}`, 0},
		{"/bin/false starts no seat, so it is nobody's", head + `
func TestLiveWallX(t *testing.T) {
	got := runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"/bin/false"}}})
	if got == 0 { t.Errorf("x") }
}`, 0},
		{"a variable bwrap argv is invisible to this rule (the register carries it)", head + `
func TestLiveWallX(t *testing.T) {
	got := runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: c.bwrap}})
	if got == 0 { t.Errorf("x") }
}`, 0},
		{"a receive from a channel that is not a chan int is not a status", head + `
func TestLiveWallX(t *testing.T) {
	waited := make(chan struct{})
	<-waited
}`, 0},
		{"a SEND of a status is not a read", head + `
func TestLiveWallX(t *testing.T) {
	code := make(chan int, 1)
	code <- 7
}`, 0},
	} {
		got, _ := wsaWatcherUnrouted(t, "planted.go", c.src)
		if len(got) != c.want {
			t.Errorf("%s: the watcher rule found %d unrouted site(s) %v, want %d", c.name, len(got), got, c.want)
		}
	}

	// ARM 5'S KEY, over planted source: the watcher half read PER PATH
	// (ranger-base-6krjw). Each row says how many findings the rule makes and
	// how many failures it GRADED, both, because the live member set grades
	// NEITHER escape today — all 9 of its watcher reads are routed before
	// anything compares them, so a rule that had stopped reading reads would
	// be green there and only a count says otherwise.
	for _, c := range []struct {
		name             string
		src              string
		want, wantGraded int
	}{
		{"a read routed before the arm that compares it is clean", head + `
func TestLiveWallX(t *testing.T) {
	got := runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}, Stdout: &out})
	wwAbstainIfOutside(t, "x", got, out.String())
	if got != 7 { t.Errorf("watcher exit = %d, want 7", got) }
}`, 0, 1},
		// ranger-base-6krjw's first escape, and arm 3 is green on it: the
		// route is in the body, one line too late.
		{"the route written AFTER the comparison is the finding", head + `
func TestLiveWallX(t *testing.T) {
	got := runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}, Stdout: &out})
	if got != 7 { t.Errorf("watcher exit = %d, want 7", got) }
	wwAbstainIfOutside(t, "x", got, out.String())
}`, 1, 1},
		// The second escape: two reads in ONE function, which is the half of
		// it arm 3's per-function reading cannot see however the arms are
		// spelled, since the router it wants is right there in the body.
		{"two reads in one function and only one of them routed", head + `
func TestLiveWallX(t *testing.T) {
	code := make(chan int, 1)
	go func() { code <- runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}}) }()
	c := <-code
	wwAbstainIfOutside(t, "x", c, "")
	if c != 137 { t.Errorf("watcher exit = %d, want 137", c) }
	c2 := <-code
	if c2 != 7 { t.Errorf("watcher exit = %d, want 7", c2) }
}`, 1, 2},
		{"the same pair with both routed is clean", head + `
func TestLiveWallX(t *testing.T) {
	code := make(chan int, 1)
	go func() { code <- runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}}) }()
	c := <-code
	wwAbstainIfOutside(t, "x", c, "")
	if c != 137 { t.Errorf("watcher exit = %d, want 137", c) }
	c2 := <-code
	wwAbstainIfOutside(t, "x", c2, "")
	if c2 != 7 { t.Errorf("watcher exit = %d, want 7", c2) }
}`, 0, 2},
		// ROUTING IS PER NAME and not per path-so-far, which is what makes
		// the row above a reading: one route handed ONE of the two codes
		// closes that one and leaves its sibling open, however late the
		// second read comes.
		{"one route cannot close two reads", head + `
func TestLiveWallX(t *testing.T) {
	code := make(chan int, 1)
	go func() { code <- runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}}) }()
	c := <-code
	c2 := <-code
	wwAbstainIfOutside(t, "x", c, "")
	if c != 137 { t.Errorf("x %d", c) }
	if c2 != 7 { t.Errorf("x %d", c2) }
}`, 1, 2},
		// THE FALSE-RED CONTROL, and it is why this arm grades a failure that
		// NAMES the code rather than every failure that follows a read. A
		// fixture fatal between the read and the route reads nothing the
		// criterion could abstain on.
		{"a failure that does not name the code does not grade the read", head + `
func TestLiveWallX(t *testing.T) {
	got := runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}, Stdout: &out})
	if _, err := os.Stat(ran); err != nil { t.Fatalf("the fixture never wrote %s: %v", ran, err) }
	wwAbstainIfOutside(t, "x", got, out.String())
	if got != 7 { t.Errorf("watcher exit = %d, want 7", got) }
}`, 0, 1},
		// NO KILL CREDIT, which is this arm's one departure from arm 4 and
		// the thing the live set cannot say: a member that kills its own
		// bwrap routes anyway (wallwatchlive_test.go:735), because the
		// watcher writes a KILLED line and the criterion refuses to abstain
		// on words. So a kill buys an unrouted read nothing here.
		{"a kill of the seat does not credit an unrouted read", head + `
func TestLiveWallX(t *testing.T) {
	code := make(chan int, 1)
	go func() { code <- runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}}) }()
	_ = syscall.Kill(bwrapPid, syscall.SIGKILL)
	select {
	case c := <-code:
		if c != 137 { t.Errorf("watcher exit = %d, want 137", c) }
	default:
	}
}`, 1, 1},
		// THE MERGE, and the live shape it is taken from: backstopwiring's
		// deadline arm ends the path, so the arm that falls through keeps
		// its own reading and the route after the select still counts.
		{"a branch that ENDS the path does not take the reading of the one that falls through", head + `
func TestLiveWallX(t *testing.T) {
	code := make(chan int, 1)
	go func() { code <- runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}}) }()
	var c int
	select {
	case c = <-code:
	case <-time.After(10 * time.Second):
		t.Fatalf("the watcher has not returned: %s", said.String())
	}
	wwAbstainIfOutside(t, "x", c, said.String())
	if c != 1 { t.Errorf("watcher exit = %d, want 1", c) }
}`, 0, 1},
		// And the merge's own negative, which the live shape above cannot
		// make: a terminating branch that binds the SAME name and leaves it
		// unrouted. The arm that falls through is the only one that reaches
		// the comparison, so its route is not diluted — and a strictly
		// one-way walk reds a correct member there. This is arm 4's
		// wallclaudeprojects_qa_test.go:460 row in this arm's vocabulary.
		// The fatal says nothing about the code it is holding, which is why
		// that branch is nobody's finding: this arm grades the failures that
		// NAME a status and that one names none.
		{"a terminating branch that binds the status TOO does not dilute the one that falls through", head + `
func TestLiveWallX(t *testing.T) {
	code := make(chan int, 1)
	other := make(chan int, 1)
	go func() { code <- runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}}) }()
	var c int
	select {
	case c = <-code:
		wwAbstainIfOutside(t, "x", c, said.String())
	case c = <-other:
		t.Fatalf("the other watcher answered first")
	}
	if c != 1 { t.Errorf("watcher exit = %d, want 1", c) }
}`, 0, 1},
		{"a route on only ONE branch of a fork is no route on the other", head + `
func TestLiveWallX(t *testing.T) {
	got := runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}, Stdout: &out})
	if slow { wwAbstainIfOutside(t, "x", got, out.String()) }
	if got != 7 { t.Errorf("watcher exit = %d, want 7", got) }
}`, 1, 1},
		{"a read in the failure's own arguments can have been routed by nothing", head + `
func TestLiveWallX(t *testing.T) {
	code := make(chan int, 1)
	go func() { code <- runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}}) }()
	t.Errorf("the watcher exited %d", <-code)
}`, 1, 1},
		{"a rebinding of the name clears the status", head + `
func TestLiveWallX(t *testing.T) {
	got := runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}, Stdout: &out})
	wwAbstainIfOutside(t, "x", got, out.String())
	got = len(out.String())
	if got != 7 { t.Errorf("the pane is %d bytes, want 7", got) }
}`, 0, 0},
		{"a producer is nobody's read", head + `
func TestLiveWallX(t *testing.T) {
	code := make(chan int, 1)
	go func() { code <- runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}}) }()
	if len(code) != 1 { t.Errorf("x") }
}`, 0, 0},
		{"/bin/false starts no seat, so its code is nobody's status", head + `
func TestLiveWallX(t *testing.T) {
	got := runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"/bin/false"}}})
	if got == 0 { t.Errorf("exit = %d", got) }
}`, 0, 0},
		{"the criterion's own pin is graded nowhere", head + `
func TestLiveWallX(t *testing.T) {
	got := runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}})
	if !bgSeatStatusFromOutside(got, false, "") { t.Fatalf("x: %d", got) }
}`, 0, 0},
		{"a nested closure's read is graded on the closure's own path", head + `
func TestLiveWallX(t *testing.T) {
	read := func(code chan int) {
		c := <-code
		if c != 7 { t.Errorf("watcher exit = %d, want 7", c) }
	}
	got := runWallWatch(wallWatchRun{Opts: wallWatchOpts{Bwrap: []string{"bwrap", "--args", "3"}}, Stdout: &out})
	wwAbstainIfOutside(t, "x", got, out.String())
	if got != 7 { t.Errorf("watcher exit = %d, want 7", got) }
	_ = read
}`, 1, 2},
	} {
		got, graded := wsaWatcherPathUnrouted(t, "planted.go", c.src)
		if len(got) != c.want || graded != c.wantGraded {
			t.Errorf("%s: the watcher per-path rule found %d finding(s) %v over %d graded failure(s); want %d and %d",
				c.name, len(got), got, graded, c.want, c.wantGraded)
		}
	}

	// And the member reading, which is the OTHER half: a file with no member
	// in it is not read at all, so a pattern that stopped matching would
	// take the whole census out while every arm above stayed green.
	for _, c := range []struct {
		name, src string
		want      int
	}{
		{"a live bwrap member", head + "func TestLiveBwrapX(t *testing.T) {}", 1},
		{"a live wall member", head + "func TestLiveWallX(t *testing.T) {}", 1},
		{"a QA live member", head + "func TestQALiveWallX(t *testing.T) {}", 1},
		{"an ordinary test is no member", head + "func TestWallX(t *testing.T) {}", 0},
		{"a helper named like one is no member", head + "func TestLiveWallX(t *testing.T) {}\nfunc (f fx) TestLiveWallY() {}", 1},
		{"a member named past the anchor is no member", head + "func TestXLiveWall(t *testing.T) {}", 0},
	} {
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, "planted.go", c.src, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got := wsaMembers(f); len(got) != c.want {
			t.Errorf("%s: wsaMembers found %v, want %d", c.name, got, c.want)
		}
	}
}

// ─── arm 6: the router's own condition (ranger-base-eomk4) ───────────────────

// wsaAbstention is the call that spends ADR 0097 D3's exit 3, and the one
// thing the router's body may do with the criterion's answer.
const wsaAbstention = "bgSeatAbstain"

// TestQAWallMemberAbstentionRouterAsksTheCriterionAndNothingElse is arm 6,
// and it is the three lines every member goes THROUGH.
//
// WHAT IS ALREADY HELD, and what was not. The criterion is well pinned:
// TestBgSeatEndedFromOutsideReadsOnlyASupervisorSignalOverSilence drives
// bgSeatEndedFromOutside over a table — three of whose rows are
// ranger-base-7kpjp's own, a seat that SAID something and was still ended from
// outside — and TestLiveBwrapGitRefsReadsAnOutsideKillAsNothingMeasured's
// second arm runs a real chatty bwrap seat with a positive control. Both call
// the criterion DIRECTLY, which is the wsaCriterion escape above and is the
// point: they grade the decision rather than spend it. Arms 1 to 5 read
// whether a member REACHES the router. Nothing read the router itself, which
// is where the two meet — and it is the one place where re-adding the silence
// conjunct brings back the whole of the pre-fix behaviour for every member at
// once.
//
// MEASURED 2026-12-27 (linux 7.2.15-1-omarchy, go1.27.3, bubblewrap 0.13.1),
// the pre-fix condition reintroduced at the router — `if bgSeatSaidNothing(out)
// && bgSeatEndedFromOutside(err)` — and nothing else changed: `go test
// ./internal/posse -count=1 -run
// '^(TestQAEveryWallMemberSeatRunRoutesTheAbstention|TestQAWallMemberAbstentionRuleMatchesWhatItClaims|TestQABwrapGitRefs|TestBgSeatEndedFromOutside|TestLiveBwrap|TestLiveWall)'`
// read 63 PASS, 0 FAIL, 0 SKIP in 98.1s — every live wall member included —
// and internal/treepins' account census was green under it too. A seat the box
// ends partway through a loop that echoes as it goes then REDS again, which is
// exactly what that bead closed, and the red is ADR 0097 D3's exit 1: ADR 0088
// D5's ratchet files it as one P1 `-l code` against whoever landed last.
//
// WHY A SOURCE PIN. The branch is reached only by a real supervisor kill, which
// no fixture manufactures inside a runner (ranger-base-2unmh measured that for
// the call, and the per-runner census in bwrapgitrefsaccount_qa_test.go says it
// again for this door). So what is read is the one thing always there: the
// condition, which is three lines with exactly one of them.
func TestQAWallMemberAbstentionRouterAsksTheCriterionAndNothingElse(t *testing.T) {
	t.Parallel()
	ents, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), "_test.go") {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)

	// The declaration, found rather than named: the router is spelled once in
	// this package and a move between files must not need an edit here.
	var fn *ast.FuncDecl
	var fset *token.FileSet
	var where string
	found := 0
	for _, name := range names {
		src, rerr := os.ReadFile(name)
		if rerr != nil {
			t.Fatal(rerr)
		}
		fs := token.NewFileSet()
		f, perr := parser.ParseFile(fs, name, src, 0)
		if perr != nil {
			t.Fatalf("%s: %v", name, perr)
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil || fd.Recv != nil || fd.Name.Name != wsaRouter {
				continue
			}
			fn, fset, where = fd, fs, name
			found++
		}
	}
	if found != 1 {
		t.Fatalf("%d top-level declaration(s) of %s in this package, want 1 — every seat run in the member set is routed through it, and this pin reads its one condition", found, wsaRouter)
	}

	// ONE GUARD, AND NOTHING BESIDE IT BUT `t.Helper()`. A second condition
	// wrapped around the first is the same defect as a second conjunct inside
	// it, and a guard this pin read only the innermost `if` of would be read
	// past. The helper mark is the one statement a three-line router is
	// entitled to: it decides nothing and changes no answer, it only moves the
	// line number a red carries to the caller, which is the member's own.
	var ifs *ast.IfStmt
	guards := 0
	for _, s := range fn.Body.List {
		if g, isIf := s.(*ast.IfStmt); isIf {
			ifs, guards = g, guards+1
			continue
		}
		if es, isExpr := s.(*ast.ExprStmt); isExpr && qcsHas(qcsCalls(es), "Helper") && len(qcsCalls(es)) == 1 {
			continue
		}
		t.Errorf("%s:%d: %s does something besides ask the criterion and mark itself a helper. It is the guard and the abstention and nothing else, so that the criterion it asks is the whole of what decides between ADR 0097 D3's exit 1 and its exit 3",
			where, fset.Position(s.Pos()).Line, wsaRouter)
	}
	if guards != 1 {
		t.Fatalf("%s:%d: %s has %d guard(s), want 1 — a second `if` around the first narrows the abstention for every member of ADR 0097 D3's set at once, and this pin reads the one condition it routes on",
			where, fset.Position(fn.Pos()).Line, wsaRouter, guards)
	}
	if ifs.Init != nil || ifs.Else != nil {
		t.Errorf("%s:%d: %s's guard carries an init statement or an else branch. Either is a second thing this router decides, and the member set has one question to ask here: did the box end the seat (%s)?",
			where, fset.Position(ifs.Pos()).Line, wsaRouter, wsaCriterion)
	}

	// THE CONDITION IS THE CRITERION AND NOTHING ELSE. A call expression, so a
	// conjunct, a negation or a comparison beside it is not this condition —
	// `bgSeatSaidNothing(out) && bgSeatEndedFromOutside(err)` is the pre-fix
	// behaviour reintroduced one layer out from where ranger-base-7kpjp took
	// it off, and every pin of the criterion is green under it.
	call, ok := ifs.Cond.(*ast.CallExpr)
	if !ok {
		t.Fatalf("%s:%d: %s routes on `%s`, and the condition must be a call to %s and nothing else. The criterion decides between redding and abstaining for every member of ADR 0097 D3's set, and a second operand here narrows that decision for all of them at once while the criterion's own pins stay green: ranger-base-7kpjp took the SILENCE conjunct off this door because a seat the box ends partway through a loop that echoes as it goes has said something, and a member that reds on one is ADR 0088 D5's P1 against whoever landed last (ranger-base-eomk4).",
			where, fset.Position(ifs.Cond.Pos()).Line, wsaRouter, wsaExprText(fset, ifs.Cond), wsaCriterion)
	}
	id, ok := call.Fun.(*ast.Ident)
	if !ok || id.Name != wsaCriterion {
		t.Errorf("%s:%d: %s routes on `%s()`, want %s() — the criterion is spelled once so that what a member abstains on is one decision and not one per caller",
			where, fset.Position(call.Pos()).Line, wsaRouter, wsaExprText(fset, call.Fun), wsaCriterion)
	}

	// And the guarded statement spends the abstention: a router that asks the
	// right question and does nothing with the answer is this arm's own
	// negative.
	if !qcsHas(qcsCalls(ifs.Body), wsaAbstention) {
		t.Errorf("%s:%d: %s's guard does not call %s. The abstention is ADR 0097 D3's exit 3 — never a pass, never a red — and a guard that reaches anything else turns a seat the box ended into an answer about the wall",
			where, fset.Position(ifs.Body.Pos()).Line, wsaRouter, wsaAbstention)
	}
}

// wsaExprText renders an expression for a failure message, so a condition this
// arm refuses is QUOTED in the red rather than described.
func wsaExprText(fset *token.FileSet, x ast.Expr) string {
	var b strings.Builder
	if err := printer.Fprint(&b, fset, x); err != nil {
		return "<unprintable>"
	}
	return b.String()
}
