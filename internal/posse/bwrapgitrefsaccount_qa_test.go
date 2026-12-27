//go:build !posse_arm2 && !posse_arm3

package posse

// QA, ranger-base-axt1f — THE GIT-REFS WALL PINS SPEND THEIR ONE LINE ON A
// CAUSE, and these two pins are the behaviour half and the call-site half of
// that.
//
// THE CLASS IS docs/notes.d/ranger-base-a688i.md's, read a second time at a
// different member. `scripts/posse-wall-check` reports a failed member by
// `evidence()`: the first `file.go:NN:` line of that test's output which is
// not the venue marker, 300 characters, and nothing after it (ADR 0097 D3).
// The launcher puts that one line on a P1 bead. So a member's budget is ONE
// line, and a format string ending in `:\n%s` whose `%s` is the only account
// of WHY spends that budget on nothing.
//
// WHAT ARRIVED. ranger-base-axt1f's entire text was `bwrapgitrefslive_test.go:477:
// the seat's commit failed after an outside pack-refs --all --prune:` — a
// symptom, a colon, and a dropped tail. The red did not reproduce (the
// notes fragment has the counts), so the tail was the only account there was
// ever going to be, and it went out of reach in transit exactly as
// ranger-base-a688i's did.
//
// WHY A SOURCE PIN FOR THE CALL. The fold has an observable and is pinned on
// its own below; the CALL has none a behavioural test can reach. Every fatal
// it guards fires only when a real bwrap seat fails a real commit, which is
// the case neither of these two reds reproduced at any count. So what is read
// is the one thing that is always there: the call, in the functions that must
// make it — the same reasoning, and the same `qcs*` helpers, as
// callsite_qa_test.go (ranger-base-nqw8v).
//
// IT NAMES ITS ONE FILE AND ENUMERATES NOTHING, so it is not in
// internal/treepins' one-package-census class and needs no Makefile door
// (treewidedoor_qa_test.go's derived key: discovered file sets need a door,
// named ones do not). Neither pin is a member of the wall-check set and
// neither is named like one (`^Test(QA)?Live(Bwrap|Wall)`): they measure no
// wall and they need no bwrap, no venue and no fixture.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
)

// bgaSubject is the one file both pins read. A rename has to bring them
// along, which is the point.
const bgaSubject = "bwrapgitrefslive_test.go"

// TestQABwrapGitRefsSeatAccountNamesItsStatusOnOneLine is the behaviour half:
// what a seat run in that file hands its caller.
//
// THE EXIT STATUS IS THE ROW THE RED DID NOT HAVE. Both runners there reduced
// `err` to `err == nil` before any message was formatted, so a git that
// exited 128 at `cannot lock ref` and a seat ended from outside produced
// byte-identical reports, and the P1 could not say which it had been. The
// two exec errors below are made by running a real `/bin/sh`, not
// hand-built, because the words are the product's and not this pin's:
// `exit status 7` is the wall or git, `signal: killed` is neither.
func TestQABwrapGitRefsSeatAccountNamesItsStatusOnOneLine(t *testing.T) {
	t.Parallel()
	exitErr := exec.Command("/bin/sh", "-c", "exit 7").Run()
	if exitErr == nil {
		t.Fatal("CONTROL: /bin/sh -c 'exit 7' exited 0, so this pin has no real exit error to render")
	}
	killErr := exec.Command("/bin/sh", "-c", "kill -9 $$").Run()
	if killErr == nil {
		t.Fatal("CONTROL: /bin/sh -c 'kill -9 $$' exited 0, so this pin has no real signal error to render")
	}

	for _, c := range []struct {
		name string
		err  error
		out  string
		want []string
	}{
		{"a git refusal carries the status and the words", exitErr,
			"fatal: cannot lock ref 'HEAD': unable to create directory\n",
			[]string{"exit status 7", "cannot lock ref"}},
		{"a seat ended from outside is named as a signal", killErr, "",
			[]string{"signal: killed", "NOTHING"}},
		{"an allowed run reads as exit 0", nil, "",
			[]string{"exit 0", "NOTHING"}},
		{"words with no error still carry them", nil, "it worked\n",
			[]string{"exit 0", "it worked"}},
	} {
		got := bgSeatAccount(c.err, c.out)
		for _, want := range c.want {
			if !strings.Contains(got, want) {
				t.Errorf("%s: bgSeatAccount(%v, %q) = %q, want it to name %q", c.name, c.err, c.out, got, want)
			}
		}
		// THE WHOLE CONTRACT. Anything after a newline is what the wall
		// check drops, so an account that carries one has put part of
		// itself out of reach of the bead (ADR 0097 D3).
		if strings.ContainsAny(got, "\n\r") {
			t.Errorf("%s: bgSeatAccount(%v, %q) = %q — it carries a newline, so `scripts/posse-wall-check` drops what is after it", c.name, c.err, c.out, got)
		}
	}

	// A seat that said nothing reads as a finding and never as empty
	// quotes, because that absence IS the discriminator: no git error and
	// no bwrap refusal is the shape of a run ended from outside.
	for _, in := range []string{"", "\n", "  \n\t\n"} {
		if got := bgSeatAccount(nil, in); !strings.Contains(got, "NOTHING") {
			t.Errorf("bgSeatAccount(nil, %q) = %q, want the silence named as a finding", in, got)
		}
	}
}

// TestQABwrapGitRefsFailuresSpendTheirFirstLineOnTheCause is the call-site
// half, and it reads three things in that one file:
//
//   - no format string anywhere in it carries a newline. That is the shape
//     ranger-base-a688i named — `:\n%s` where the `%s` is the only account of
//     WHY — pinned as the simple rule a member file can hold rather than as a
//     judgement about which second lines are supporting output. A member that
//     genuinely needs a second line is a member whose second line the bead
//     will not get.
//   - both seat runners build their answer with bgSeatAccount. That call is
//     what puts the exit status into every message at once, and deleting it
//     leaves every live arm green.
//   - bgSeatAccount folds with wwOneLine. Two spellings of "put this on one
//     line" are two answers waiting to disagree about what a member's line may
//     contain, and wallwatchlive_test.go's is the one that is already pinned.
func TestQABwrapGitRefsFailuresSpendTheirFirstLineOnTheCause(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile(bgaSubject)
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, bgaSubject, src, 0)
	if err != nil {
		t.Fatal(err)
	}

	// The format verbs of testing.TB, which are the calls whose first
	// argument reaches a reader through evidence().
	verbs := map[string]bool{"Fatalf": true, "Errorf": true, "Logf": true, "Skipf": true}
	read := 0
	ast.Inspect(f, func(n ast.Node) bool {
		c, ok := n.(*ast.CallExpr)
		if !ok || len(c.Args) == 0 {
			return true
		}
		sel, ok := c.Fun.(*ast.SelectorExpr)
		if !ok || !verbs[sel.Sel.Name] {
			return true
		}
		read++
		// Every string literal of the format expression, so a format
		// spelled as a concatenation is read too. Unquoted and not read as
		// source, so a raw-string literal carrying a real newline is caught
		// and a `\n` written inside one is not miscounted: what matters is
		// the byte the message ends up with.
		ast.Inspect(c.Args[0], func(x ast.Node) bool {
			lit, ok := x.(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			text, uerr := strconv.Unquote(lit.Value)
			if uerr != nil || !strings.ContainsAny(text, "\n\r") {
				return true
			}
			t.Errorf("%s:%d: this t.%s format string carries a newline. `scripts/posse-wall-check` reports a failed member by its FIRST `file.go:NN:` line and nothing after it (ADR 0097 D3, 300 chars), and the launcher puts that one line on a P1 bead — so a message that names a symptom and leaves the reason on line 2 reaches the bead as `the seat's commit failed after an outside pack-refs --all --prune:` with no cause in it, which is ranger-base-axt1f exactly. Fold it onto the first line (bgSeatAccount).",
				bgaSubject, fset.Position(lit.Pos()).Line, sel.Sel.Name)
			return true
		})
		return true
	})
	// The control: a pin that found nothing to read would pass for the
	// wrong reason, and this file's arms are built out of these calls.
	if read < 10 {
		t.Errorf("%s: this pin read %d testing format call(s), want at least 10 — it is meant to read every message in the file, so a count this low means it is no longer finding them", bgaSubject, read)
	}

	// EVERY RETURN OF EACH RUNNER, and not "the function calls it
	// somewhere". MEASURED while grading this pin: a mutant that left
	// packUnderALiveSeat's deadline fatal calling bgSeatAccount and took it
	// out of the RETURN — the normal path, the one every arm in the file
	// reads — passed an "is it called in this body" check with every live
	// arm green. What has to hold is that the value handed BACK is the
	// account, so that is what is read.
	for _, c := range []struct{ recv, name string }{
		{"bgLive", "walled"},
		{"bgLive", "packUnderALiveSeat"},
	} {
		fn, rfset := qcsFuncDecl(t, bgaSubject, c.recv, c.name)
		returns := 0
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			r, ok := n.(*ast.ReturnStmt)
			if !ok || len(r.Results) != 2 {
				return true
			}
			returns++
			if !qcsHas(qcsCalls(r.Results[1]), "bgSeatAccount") {
				t.Errorf("%s:%d: %s returns a second value that is not built by bgSeatAccount. That call is the whole of ranger-base-axt1f's fix — the exit status and the seat's folded words, on the one line `scripts/posse-wall-check` carries to the bead (ADR 0097 D3) — and this is the value every failure message in this file interpolates. Without it a git that exited 128 and a seat ended from outside report the same words, which is what made that P1 unanswerable.",
					bgaSubject, rfset.Position(r.Pos()).Line, qcsName(c.recv, c.name))
			}
			return true
		})
		// The control: a runner whose two-value return this pin cannot
		// find is a runner it is not reading.
		if returns == 0 {
			t.Errorf("%s has no two-value return for this pin to read — it is the seat runner whose answer every arm in %s interpolates, so a reshaped signature has to bring this pin along", qcsName(c.recv, c.name), bgaSubject)
		}

		// AND EACH RUNNER ROUTES THE ABSTENTION (ranger-base-evx07, pinned
		// here by ranger-base-2unmh). bgSeatEndedFromOutside decides whether
		// a member REDS or ABSTAINS, and the criterion's own pin
		// (TestBgSeatEndedFromOutsideReadsOnlyASupervisorSignalOverSilence)
		// calls the function DIRECTLY — so it grades the criterion and says
		// nothing about whether the two runners ask it. Neither can a live
		// run: the branch is reached only by a real supervisor kill (silent
		// or not, since ranger-base-7kpjp), which no fixture manufactures
		// inside a runner. MEASURED
		// 2026-11-22: deleting BOTH call sites and running ./internal/posse
		// arm 1 UNFILTERED left it green (PASS, 0 FAIL), and the deletion is
		// the pre-fix behaviour — walled's refusal arms (`if ok { fail }`)
		// read a silent outside kill as the wall refusing, a FALSE PASS, and
		// its success arms read it as the red that ADR 0097 D5's ratchet
		// files as a P1 against whoever landed last. This is the positive
		// control that was missing.
		//
		// ONE NAME NOW, not the guard and the skip (ranger-base-k2quj). The
		// pair is spelled once, in bgSeatAbstainIfOutside, because the other
		// 23 member files have 33 seat runs between them and almost no
		// shared runner — three lines at 33 sites is 33 chances for the
		// guard and the abstention to come apart. This arm reads the door
		// these two runners must go through; the whole member set is read by
		// TestQAEveryWallMemberSeatRunRoutesTheAbstention, which covers
		// these two runners as well and would not notice if this file's
		// per-runner reading were deleted. Both are kept: that pin reads a
		// bwrap call's enclosing function, and these two runners are the
		// ones whose SHAPE (a two-value return every arm interpolates) the
		// rest of this test is about.
		if want := "bgSeatAbstainIfOutside"; !qcsHas(qcsCalls(fn.Body), want) {
			t.Errorf("%s does not call %s. A seat the box SIGKILLs says nothing and exits 128+9, and without this guard that status reaches both of this runner's polarities as an answer about the wall: a refusal arm passes on it and a success arm reds on it (ranger-base-evx07, ADR 0086 D5's false pass). The abstention is ADR 0097 D3's exit 3 — never a pass, never a red.",
				qcsName(c.recv, c.name), want)
		}
	}

	// And the fold is wwOneLine's, wherever in the body it is reached:
	// there is one call and a body that stopped making it is the mutant.
	if fn, _ := qcsFuncDecl(t, bgaSubject, "", "bgSeatAccount"); !qcsHas(qcsCalls(fn.Body), "wwOneLine") {
		t.Errorf("bgSeatAccount does not call wwOneLine. Two spellings of \"put this on one line\" are two answers waiting to disagree about what a member's line may contain, and wallwatchlive_test.go's fold is the one that is already pinned (TestQAWallWatchFixtureFoldsWhatTheWatcherSaidOntoOneLine, ranger-base-a688i).")
	}
}

// ─── every PATH, not every function (ranger-base-3shug) ──────────────────────

// bgaRouter is the routing door and bgaKill the one call that makes a seat's
// death this test's doing. Both are spelled once here for the reason
// bgSeatAbstainIfOutside is spelled once over there.
const (
	bgaRouter = "bgSeatAbstainIfOutside"
	bgaKill   = "Kill"
)

// bgaAccountFail is one testing-verb failure in a seat runner whose message
// interpolates bgSeatAccount, together with what preceded it ON ITS OWN PATH.
type bgaAccountFail struct {
	line   int
	verb   string
	routed bool // bgSeatAbstainIfOutside ran first, so the status is the SEAT's
	killed bool // this test ended a seat it had just found alive, so it is OURS
}

// bgaAccountFails reads those failures out of one runner.
//
// THE WALK IS BY PATH AND THE DESCENT IS ONE-WAY. A statement that routes or
// kills marks the statements AFTER it in its own list, and the statements
// nested inside those; it never marks its siblings' earlier lines and never
// leaks out of the block it sits in. So a router reached only inside an `if`
// counts for nothing outside that `if` — the strict direction, which
// under-credits routing and never invents it.
//
// `killed` IS NOT "THERE IS A KILL ON THIS PATH", and that distinction is the
// whole pin (see the test below): the kill must sit in the `default` clause of
// a select that also offers the seat's own status. A kill written as a plain
// statement cannot know whether the thing it signalled was still alive — the
// pre-fix wait killed a pid that had been dead for 28 seconds and then read
// 137 off the corpse — so a status taken after one is not this test's answer
// and gets no credit. A `default` clause reached past a receive IS that
// knowledge, and in Go it is the only spelling of it.
func bgaAccountFails(fn *ast.FuncDecl, fset *token.FileSet) []bgaAccountFail {
	verbs := map[string]bool{"Fatalf": true, "Errorf": true, "Skipf": true, "Logf": true}
	var out []bgaAccountFail
	// routed and killed are the two credits; drained says this block is a
	// select's default clause reached past a receive, which is what lets a
	// kill in it earn the second one.
	var scan func(stmts []ast.Stmt, routed, killed, drained bool)
	scan = func(stmts []ast.Stmt, routed, killed, drained bool) {
		for _, s := range stmts {
			switch st := s.(type) {
			case *ast.BlockStmt:
				scan(st.List, routed, killed, drained)
			case *ast.IfStmt:
				scan(st.Body.List, routed, killed, drained)
				if st.Else != nil {
					scan([]ast.Stmt{st.Else}, routed, killed, drained)
				}
			case *ast.ForStmt:
				scan(st.Body.List, routed, killed, drained)
			case *ast.RangeStmt:
				scan(st.Body.List, routed, killed, drained)
			case *ast.SelectStmt:
				recv := bgaSelectReceives(st)
				for _, cl := range st.Body.List {
					cc, ok := cl.(*ast.CommClause)
					if !ok {
						continue
					}
					// The default clause of a select that offers a receive is
					// the one place a kill can know what it is killing.
					scan(cc.Body, routed, killed, cc.Comm == nil && recv)
				}
			case *ast.SwitchStmt:
				scan(st.Body.List, routed, killed, drained)
			case *ast.TypeSwitchStmt:
				scan(st.Body.List, routed, killed, drained)
			case *ast.CaseClause:
				scan(st.Body, routed, killed, drained)
			case *ast.LabeledStmt:
				scan([]ast.Stmt{st.Stmt}, routed, killed, drained)
			default:
				ast.Inspect(s, func(n ast.Node) bool {
					c, ok := n.(*ast.CallExpr)
					if !ok || len(c.Args) == 0 {
						return true
					}
					sel, ok := c.Fun.(*ast.SelectorExpr)
					if !ok || !verbs[sel.Sel.Name] || !qcsHas(qcsCalls(c), "bgSeatAccount") {
						return true
					}
					out = append(out, bgaAccountFail{fset.Position(c.Pos()).Line, sel.Sel.Name, routed, killed})
					return true
				})
				calls := qcsCalls(s)
				if qcsHas(calls, bgaRouter) {
					routed = true
				}
				// However the kill is spelled — bare, discarded into `_`, or
				// read for its error — and only where a drain preceded it.
				if drained && qcsHas(calls, bgaKill) {
					killed = true
				}
			}
		}
	}
	scan(fn.Body.List, false, false, false)
	return out
}

// bgaSelectReceives answers whether a select offers the seat's status at all:
// at least one clause that RECEIVES. A select of sends and a default is not
// the drain this rule credits.
func bgaSelectReceives(st *ast.SelectStmt) bool {
	for _, cl := range st.Body.List {
		cc, ok := cl.(*ast.CommClause)
		if !ok || cc.Comm == nil {
			continue
		}
		found := false
		ast.Inspect(cc.Comm, func(n ast.Node) bool {
			if u, ok := n.(*ast.UnaryExpr); ok && u.Op == token.ARROW {
				found = true
			}
			return true
		})
		if found {
			return true
		}
	}
	return false
}

// TestQABwrapGitRefsSeatRunnersRouteEveryPathThatReadsASeatsOwnStatus is
// ranger-base-3shug, and it is the routing arm above read PER PATH.
//
// WHAT WAS WRONG. That arm reads whether the runner calls
// bgSeatAbstainIfOutside ANYWHERE in its body, and
// TestQAEveryWallMemberSeatRunRoutesTheAbstention reads the same thing over
// the whole member set — the enclosing function, one call, green. Both were
// green on 2026-12-27 while packUnderALiveSeat had TWO exits and only one of
// them routed: the abstention sat after the release, and a seat that never
// reached its ready file never got there. The ready wait polled that file
// alone and, at 30s, killed and FAILED on whatever Wait then gave it.
//
// So ranger-base-3shug arrived as a P1 `-l code` wall regression reading
// `bwrapgitrefslive_test.go:827: the walled seat never came up (no …/.ready
// after 30s): exit status 137, and the seat said NOTHING` — silence and
// 128+SIGKILL, which was then the exact conjunction bgSeatEndedFromOutside
// abstains on and is now rather more than it asks (ranger-base-7kpjp took the
// silence half off this door), through the one path of that runner that never
// asked it. ADR 0088 D5's
// ratchet charged it to the newest landing, a freeze-label change that
// compiles no wall at all. That is the fifth time this class has done that
// (ranger-base-a688i, -w6kke, -axt1f, -s9h52 are the four the routing door's
// own docstring names) and the first a routed runner produced.
//
// THE KILL IS THE OTHER HALF AND IT IS NOT AN EXEMPTION. A status read after
// this test ended a seat it had just found ALIVE is OURS, and routing it
// would read a hung seat we killed as an outside kill — abstaining on every
// real hang forever, which is ADR 0097 D3's exit 3 nailed open and the one
// direction D5's ratchet cannot see. So each path must have done exactly one
// of the two before it spends an account: routed, because the status is the
// seat's, or killed-after-a-drain, because it is not.
//
// AND `killed` DEMANDS THE DRAIN, which is what makes this pin's two keys
// something other than a restatement of the bug. The pre-fix wait killed too
// — unconditionally, at the deadline, on a pid that had been dead for 28
// seconds — and a rule that credited any kill would have called that status
// ours and passed the thing it was written for. A kill in a select's
// `default` clause has looked for the seat's status and not found it; a kill
// anywhere else has not looked.
//
// MEASURED 2026-12-27 on this box (linux 7.2.15-1-omarchy, go1.27.3) by four
// mutants of the fix, each run as `go test ./internal/posse -run
// TestQABwrapGitRefsSeatRunnersRouteEveryPathThatReadsASeatsOwnStatus`:
//
//   - the router taken out of the ready wait: RED at the `died before it came
//     up` fatal, and at the routed==0 control.
//   - the router moved in FRONT of the deadline kill: RED at the `never came
//     up` fatal, "both killed the seat and routed".
//   - the pre-fix wait restored whole (Kill, Wait, Fatalf, no goroutine and no
//     drain): RED at that one fatal, with neither control satisfied.
//   - the drain select dropped, so the deadline kills straight away: RED at
//     the `never came up` fatal and at the killed==0 control, which is this
//     key's own negative case.
//
// AND THE LIVE ARMS CANNOT GRADE THE THIRD, which is the pre-fix tree itself:
// `go test ./internal/posse -run TestLiveBwrapGitRefs -v` is GREEN over all
// six members with it in place, in ADR 0097 D1's venue, measuring. That is
// the positive control — the routed branch is reached only by a real silent
// supervisor kill, which no fixture manufactures inside a runner
// (ranger-base-2unmh measured the same thing for the call that was missing
// then). What DOES reach it is a seat that kills itself before it can write
// its ready file, planted for one run (`inner` replaced by `exec sh -c "kill
// -9 $$"`), and the two readings of that plant are the whole bead:
//
//	pre-fix:  FAIL, 30.04s, `bwrapgitrefslive_test.go:827: the walled seat
//	          never came up (no …/.ready after 30s): exit status 137, and the
//	          seat said NOTHING` — ranger-base-3shug's line, to the character
//	          and the line number.
//	fixed:    SKIP, 0.04s, `NOTHING MEASURED: exit status 137, and the seat
//	          said NOTHING — the seat was to hold at its ready file for an
//	          outside pack-refs --all --prune (t4e) …` — ADR 0097 D3's exit 3.
func TestQABwrapGitRefsSeatRunnersRouteEveryPathThatReadsASeatsOwnStatus(t *testing.T) {
	t.Parallel()
	routed, killed := 0, 0
	for _, c := range []struct{ recv, name string }{
		{"bgLive", "walled"},
		{"bgLive", "packUnderALiveSeat"},
	} {
		fn, fset := qcsFuncDecl(t, bgaSubject, c.recv, c.name)
		for _, s := range bgaAccountFails(fn, fset) {
			switch {
			case s.routed && s.killed:
				t.Errorf("%s:%d: this t.%s spends a seat account on a path that both killed the seat and routed the abstention, and it can honestly be one or the other. If the kill is this test's own, the status is OURS and routing it reads a hung seat we ended as an outside kill — every real hang then abstains instead of redding, which is ADR 0097 D3's exit 3 nailed open and the one direction D5's ratchet cannot see. Route the paths that read the SEAT's own status; kill on the one that does not.",
					bgaSubject, s.line, s.verb)
			case s.routed:
				routed++
			case s.killed:
				killed++
			default:
				t.Errorf("%s:%d: this t.%s spends a seat account on a path that neither routed the abstention (%s) nor ended a seat it had just found alive — a kill in a select's `default` clause past a receive of the status, which is the only way a test knows the thing it signalled was still there. So it reads a status the SEAT produced and reports it as an answer about the wall. A seat the box ends says NOTHING and exits 128+9 or 128+15 (ranger-base-evx07), and ADR 0088 D5's ratchet files that as a P1 `-l code` against whoever landed last: ranger-base-3shug is this exact escape, in a runner that already called %s on its other path.",
					bgaSubject, s.line, s.verb, bgaRouter, bgaRouter)
			}
		}
	}
	// THE CONTROLS, two because the rule has two arms: a pin that found no
	// routed path would be reading something other than these runners, and one
	// that found no credited kill would never have had to tell the seat's
	// status from ours — which is the whole discriminator.
	if routed == 0 {
		t.Errorf("this pin found no seat account spent on a path that routed the abstention first. The two runners in %s read a seat's own status and %s is the door they go through; a reading that finds none of them is a reading of something else.", bgaSubject, bgaRouter)
	}
	if killed == 0 {
		t.Errorf("this pin found no seat account spent on a path that ended the seat after draining its status. packUnderALiveSeat's ready wait kills a seat still running at its deadline and reports OUR status for it, and that path is the negative case this rule keeps unrouted — with none of it, the rule has nothing to be wrong about.")
	}
}
