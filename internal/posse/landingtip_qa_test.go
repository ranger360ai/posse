//go:build posse_arm2

package posse

// QA for ranger-base-jkbol: THE LANDING GATES READ THE COMMIT THAT LANDS.
//
// What was wrong. Every content gate on MergeSessionWork's path took its diff
// from workHead — the WORKTREE's HEAD first, the branch only for a tree that
// is gone — while the landing fast-forwards the BRANCH. Those are one commit
// for a tree sitting on its own branch and for a retired tree, which is nearly
// every session, and two the moment a seat steps HEAD off the tip it
// committed. MEASURED 2026-12-26 in a scratch repo, plain git: commit a
// credential-shaped line on the session branch, `git checkout --detach HEAD~1`
// in the worktree, and `base...HEAD` adds nothing while `merge --ff-only
// <branch>` puts the line on main — three gates green over a diff that was not
// the landing's.
//
// Who could reach it: any seat that can write its own refs/heads/<branch>,
// which is a shim or degraded seat. A walled seat cannot — its branch moves
// only by spliceDetachedWork, which takes the tree's HEAD, so a commit it
// stepped off is on no ref at all.
//
// WHAT EACH ARM IS FOR, because the fixtures below look alike:
//
//   - arm 1 is the repro, once per gate: the shape is on the branch, the
//     tree's HEAD is one commit behind it, and all three must refuse. This is
//     the positive control for the whole change — with the gates reading
//     workHead every one of these arms lands.
//   - arm 2 is the same on the REPLAY arm, and what it adds is WHICH refusal:
//     a detached tree the base moved under was already refused there by
//     attachForReplay (ranger-base-wg4z1), so only naming the credential
//     shape shows the gate read the tip rather than something downstream
//     catching the tree.
//   - arm 3 is the negative control and the reason this is a fix and not a
//     fence: a tree whose HEAD is one commit back and whose branch adds
//     nothing to refuse still LANDS. The gates refuse by content, never by
//     the shape of the tree.
//   - arm 4 is the strand, which is the other half of asking the branch: with
//     no gate reading the tree at all, a HEAD off its own branch would have
//     the branch landed under it. Asked before the merge, nothing lands.
//   - arm 5 is fix 2, and it is the one arm no fixture can drive: between the
//     last gate and the fast-forward the ref can move again, so the merge
//     must take the SHA the gates read. Pinned over the source, because the
//     window is the launcher lock's and a test that raced it would pin a
//     hook's timing.
//   - arm 6 is regenTip's accept arm — the launcher's OWN commit moves the
//     ref on purpose, and a re-read that refused it would refuse every
//     landing that reproduces an index.
//   - arm 7 is regenTip's refuse arm, and it is fix 3 (ranger-base-hpinu):
//     the re-read used to check how FAR the ref had moved and not WHICH
//     commit it had moved to, so a seat's own one-commit child of the read
//     tip was accepted by a count of 1. Driven here because it is the sha
//     compare that refuses it — the distance-worded refusals keep their
//     fixture in mergeBlockedCases, which asserts the sentence and not which
//     operand failed.
//   - arms 8 and 9 are that same pair on the REPLAY arm (ranger-base-x6t0h,
//     hpinu's residual), where the re-read has two commits it may be at —
//     the reproduction's, or the tip the rebase left when there was nothing
//     to reproduce — and until that bead it was checked against neither. Arm
//     5 cannot stand in for them: it asserts the merge takes a local sha and
//     cannot see what that sha was checked against.
//   - arms 13 and 14 are the same pair at the THIRD operand on that path
//     (ranger-base-stxck, x6t0h's residual): the tip the rebase STARTS from.
//     Arms 8 and 9 judge the tip the replay LEFT and cannot see it — a replay
//     of the wrong commits leaves a tip this pass did make, so every operand
//     they read is satisfied.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// landTipStepBack is the mechanism, once: commit on the session branch, then
// put the tree's HEAD one commit behind the tip it just made. It returns the
// branch tip, which is the commit every gate has to be reading.
//
// Both premises are asserted rather than assumed. The tree's HEAD must differ
// from the tip, or the fixture is an ordinary session and every arm below
// passes without exercising anything; and the BRANCH must still be on the
// commit, or something spliced it back (spliceDetachedWork) and the arm would
// be measuring a splice.
func landTipStepBack(t *testing.T, tr *SessionTree, path, body, subject string) string {
	t.Helper()
	commitIn(t, tr.Path, path, body, subject)
	tip := mustGit(t, tr.Path, "rev-parse", "HEAD")
	mustGit(t, tr.Path, "checkout", "--detach", "HEAD~1")
	if head := mustGit(t, tr.Path, "rev-parse", "HEAD"); head == tip {
		t.Fatalf("fixture: the tree's HEAD is still the branch tip %s, so nothing here is off the landing's commit", tip)
	}
	if got := mustGit(t, tr.Repo, "rev-parse", "refs/heads/"+tr.Branch); got != tip {
		t.Fatalf("fixture: %s is at %s and not at the commit %s, so this arm would measure a splice and not a gate", tr.Branch, got, tip)
	}
	return tip
}

// landTipShape is one gate's repro: the fixture, the commit that carries its
// shape, and the substrings its refusal has to name.
type landTipShape struct {
	name     string
	tree     func(*testing.T) (*App, string, *SessionTree)
	path     string
	body     func() string
	subject  string
	wants    []string
	landWant string // what must NOT be in the base's checkout afterwards
}

func landTipShapes() []landTipShape {
	return []landTipShape{
		{
			// ADR 0015 §3's belt. The one class whose bypass is DELIBERATE
			// rather than a mistake: a seat edits the law on its branch,
			// steps HEAD off it, and the edit lands unrefused.
			name: "the constitution gate",
			tree: func(t *testing.T) (*App, string, *SessionTree) {
				return constitutionLandTree(t, true)
			},
			path:     ConstitutionRepoMarker + "/developer.md",
			body:     func() string { return "rewritten\n" },
			subject:  "s-1: edit the law",
			wants:    []string{ConstitutionRepoMarker + "/developer.md", "touches the constitution"},
			landWant: ConstitutionRepoMarker + "/developer.md",
		},
		{
			// ranger-base-ydtaz's gate, and the incident's own shape: an
			// assigned secret, which from main the next push puts on a
			// public remote.
			name:     "the credential gate",
			tree:     credLandTree,
			path:     "note.md",
			body:     credLandLine,
			subject:  "s-1: a note",
			wants:    []string{"an assigned secret", "at note.md:1"},
			landWant: "note.md",
		},
		{
			// ranger-base-xvwfh's gate, the deterministic half: a commit
			// that names no bead is a commit nothing in this shop vetted.
			name:     "the bead gate",
			tree:     beadLandTree,
			path:     "note.md",
			body:     func() string { return "a note\n" },
			subject:  "add note",
			wants:    []string{"names no bead", "nothing in the graph accounts for"},
			landWant: "note.md",
		},
	}
}

// 1. THE REPRO, ONCE PER GATE. The shape is committed on the branch, the
// tree's HEAD is stepped one commit back, and the landing is the plain
// fast-forward — the arm ADR 0087's land check does not run on at all, and
// the arm the credential incident landed through.
func TestQALandingGatesReadTheBranchTipAndNotTheTreesHead(t *testing.T) {
	t.Parallel()
	for _, s := range landTipShapes() {
		t.Run(s.name, func(t *testing.T) {
			t.Parallel()
			a, repo, tr := s.tree(t)
			landTipStepBack(t, tr, s.path, s.body(), s.subject)

			o, err := MergeSessionWork(a, tr)
			if err != nil {
				t.Fatal(err)
			}
			if o.Merged {
				t.Fatalf("a branch whose tip carries the shape must not land because the TREE's HEAD stepped off it: %+v", o)
			}
			for _, want := range s.wants {
				if !strings.Contains(o.Reason, want) {
					t.Errorf("the reason must carry %q — a refusal that reached some other arm is not this gate reading the tip, got:\n%s", want, o.Reason)
				}
			}
			if _, err := os.Stat(filepath.Join(repo, s.landWant)); err == nil {
				t.Errorf("%s reached the base's checkout — the gate read the tree's HEAD and the fast-forward took the branch", s.landWant)
			}
		})
	}
}

// 2. THE SAME ON THE REPLAY ARM, and the claim is which refusal arrives. A
// detached tree whose base moved has been refused there since
// ranger-base-wg4z1 by attachForReplay, which asks nothing about content — so
// this arm passes only if the sentence names the credential shape, which is
// the gate having read the branch tip above the split.
func TestQALandingGatesReadTheBranchTipOnTheReplayArmToo(t *testing.T) {
	t.Parallel()
	a, repo, tr := credLandTree(t)
	landTipStepBack(t, tr, "note.md", credLandLine(), "s-1: a note")
	// The base moves under the session, which is what sends a landing down
	// the replay arm (ADR 0087 D2).
	commitIn(t, repo, "elsewhere.md", "main moved\n", "main: move on")
	was := mustGit(t, repo, "rev-parse", "HEAD")

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if o.Merged {
		t.Fatalf("a replayed branch whose tip adds a credential shape must not land either: %+v", o)
	}
	if !strings.Contains(o.Reason, "an assigned secret") {
		t.Errorf("the reason does not name the shape, so something below the gate caught the tree instead of the gate reading the tip:\n%s", o.Reason)
	}
	if o.Rebased {
		t.Errorf("the branch was replayed before it was read — this gate must sit above the arm split: %+v", o)
	}
	if now := mustGit(t, repo, "rev-parse", "HEAD"); now != was {
		t.Errorf("the base moved from %s to %s over a refused landing", was, now)
	}
}

// 3. THE NEGATIVE CONTROL, and the reason this is a fix and not a fence. The
// same stepped-back tree, with nothing on the branch any gate refuses, still
// lands — every arm above it would pass over gates that refused everything.
func TestQALandingStillLandsWhenTheTreesHeadIsMerelyBehind(t *testing.T) {
	t.Parallel()
	a, repo, tr := credLandTree(t)
	tip := landTipStepBack(t, tr, "work.md", "the work\n", "s-1: ordinary work")

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if !o.Merged {
		t.Fatalf("ordinary work must land whatever the tree's HEAD is sitting on: %+v", o)
	}
	if got := mustGit(t, repo, "rev-parse", "HEAD"); got != tip {
		t.Errorf("the base is at %s and the branch tip was %s — the landing did not take the tip", got, tip)
	}
	if _, err := os.Stat(filepath.Join(repo, "work.md")); err != nil {
		t.Errorf("work.md did not reach the base's checkout: %v", err)
	}
}

// 4. THE STRAND, asked before anything merges. Once every gate reads the
// branch, nothing on the path reads the tree at all — so a tree sitting on
// work its own branch does not reach would have the branch landed under it
// and the rest left behind, with o.Merged false and "nothing was landed"
// already untrue. landed() has had the words since ranger-base-dybv; this is
// the arm that makes them true when they are printed.
func TestQALandingRefusesAStrandedTreesHeadBeforeTheFastForward(t *testing.T) {
	t.Parallel()
	a, repo, tr := wtTreeWithWork(t)
	was := mustGit(t, repo, "rev-parse", "HEAD")
	detachTreeHead(t, tr)

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if o.Merged {
		t.Fatalf("a tree holding work off its own branch is not a landing: %+v", o)
	}
	if !strings.Contains(o.Reason, "the tree's HEAD is off its own branch") {
		t.Errorf("the reason must be landed()'s off-branch sentence, got:\n%s", o.Reason)
	}
	if now := mustGit(t, repo, "rev-parse", "HEAD"); now != was {
		t.Errorf("the base moved from %s to %s while the outcome said nothing was landed", was, now)
	}
	if _, err := os.Stat(filepath.Join(repo, "fix.txt")); err == nil {
		t.Errorf("fix.txt reached the base's checkout — the branch landed under a tree whose work it does not reach")
	}
}

// 5. THE FAST-FORWARD TAKES A SHA, on both arms (fix 2). The gates read a tip
// resolved before them; `merge --ff-only <branch>` would take wherever the ref
// is at the moment git is asked, so a seat that moves its own ref after the
// last gate lands commits nothing read — the same hole one step later.
//
// Pinned over the source and not driven by a fixture, deliberately: the window
// is inside the launcher lock, and the only way to open it in a test is a hook
// that commits mid-pass, which pins the hook's timing rather than this. What
// the pin can say exactly is that neither merge names the branch.
//
// IT FAILS CLOSED on the count: a third landing arm added tomorrow gets no
// assertion from the two below, and a merge that stops being spelled as four
// arguments is a call this reader cannot judge.
func TestQAEveryLandingFastForwardTakesAShaAndNotTheBranchName(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "worktree.go", nil, 0)
	if err != nil {
		t.Fatalf("parse worktree.go: %v", err)
	}
	found := 0
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		id, ok := call.Fun.(*ast.Ident)
		if !ok || id.Name != "git" || len(call.Args) < 2 {
			return true
		}
		verb, ok := call.Args[1].(*ast.BasicLit)
		if !ok || verb.Value != `"merge"` {
			return true
		}
		where := fset.Position(call.Pos())
		if len(call.Args) != 4 {
			t.Errorf("worktree.go:%d merges in a shape this pin cannot read (%d arguments) — it must be `git(repo, \"merge\", \"--ff-only\", <sha>)` or this assertion is silently reading nothing", where.Line, len(call.Args))
			return true
		}
		found++
		if _, ok := call.Args[3].(*ast.Ident); !ok {
			t.Errorf("worktree.go:%d fast-forwards to an expression that is not a local sha — a branch NAME resolves at merge time, which is after every gate in the pass has read, and landing a commit no gate read is ranger-base-jkbol", where.Line)
		}
		return true
	})
	if found != 2 {
		t.Errorf("%d fast-forward(s) in worktree.go, want 2 (the unreplayed arm and the replay's) — a new one is unasserted and a missing one means this pin is reading nothing", found)
	}
}

// 6. regenTip's ACCEPT arm. The launcher's own generated-index commit moves
// the branch after the gates have read it, so the tip is re-read — and a
// re-read that refused its own commit would refuse every landing that
// reproduces an index, which is five branches in one day (ranger-base-7h8k4).
// The refusal arm is driven by mergeBlockedCases.
func TestQALandingTipTakesTheLaunchersOwnGeneratedIndexCommit(t *testing.T) {
	t.Parallel()
	_, repo, tr := wtTreeWithWork(t)
	base := mustGit(t, repo, "rev-parse", "main")
	tip := mustGit(t, repo, "rev-parse", "refs/heads/"+tr.Branch)

	// One commit past the tip the pass read, that commit is the one the
	// reproduction made, and one commit is what it made: the launcher's own
	// move and nothing else.
	moved, why := regenTip(tr, base, tip, 1)
	if why != "" {
		t.Fatalf("a branch standing at the commit this pass made, one past the read tip, is the launcher's own move and must be taken: %s", why)
	}
	if moved != tip {
		t.Errorf("the re-read returned %s, want the branch tip %s", moved, tip)
	}
}

// 7. regenTip's REFUSE-BY-SHA arm (ranger-base-hpinu), and the one arm 6
// cannot stand in for. The accept above holds for every operand the re-read
// used to check — the branch reaches the tip the pass read and sits exactly
// one commit past it — so a seat that points its own refs/heads/<branch> at
// its OWN one-commit child of that tip, in the window between
// commitGeneratedIndex and the re-read, satisfies all of them and lands a
// commit no gate in this pass read. What refuses it is naming the commit:
// the sha commitGeneratedIndex made is what the branch has to be AT.
//
// The distance operands are asserted to still hold, which is what makes this
// a test of the sha compare rather than of something downstream: with the
// count as the only check, every line below passes and the landing takes
// `theirs`.
func TestQALandingTipRefusesAnotherCommitTheSameDistancePastTheReadTip(t *testing.T) {
	t.Parallel()
	_, repo, tr := wtTreeWithWork(t)
	base := mustGit(t, repo, "rev-parse", "main")
	made := mustGit(t, repo, "rev-parse", "refs/heads/"+tr.Branch)

	// The seat's own child of the tip the pass read, written straight onto
	// the branch — `commit-tree` and `update-ref`, which is the whole of what
	// a shim or degraded seat needs. Its tree is the read tip's, so nothing
	// but the sha distinguishes it from a landing that would be fine.
	theirs := mustGit(t, repo, "commit-tree", base+"^{tree}", "-p", base, "-m", "a seat's own child of the read tip")
	if theirs == made {
		t.Fatalf("fixture: the seat's commit is the launcher's commit %s, so this arm has nothing to refuse", made)
	}
	mustGit(t, repo, "update-ref", "refs/heads/"+tr.Branch, theirs)

	// The positive control, and the reason this arm is not already covered:
	// both operands the re-read used to decide on are still satisfied.
	if !reaches(repo, theirs, base) {
		t.Fatalf("fixture: %s does not reach the read tip %s, so the old re-read would have refused it on ancestry and not on the sha", theirs, base)
	}
	if c := mustGit(t, repo, "rev-list", "--count", base+".."+theirs); c != "1" {
		t.Fatalf("fixture: the seat's commit is %s commit(s) past the read tip, want 1 — the old re-read would have refused it on the count and not on the sha", c)
	}

	moved, why := regenTip(tr, base, made, 1)
	if why == "" {
		t.Fatalf("the re-read took %s, which is a seat's commit and not the %s this pass committed — a fast-forward would land a commit no gate in this pass read", moved, made)
	}
	if moved != "" {
		t.Errorf("a refused re-read returned the sha %s as well as a refusal; a caller that reads the sha would land it", moved)
	}
	for _, want := range []string{abbrevSHA(theirs), abbrevSHA(made)} {
		if !strings.Contains(why, want) {
			t.Errorf("the refusal does not name %s, so a reader cannot tell which commit the branch is at and which one this pass made: %s", want, why)
		}
	}
}

// 8. THE REPLAY ARM'S ACCEPT (ranger-base-x6t0h). The re-read there has two
// commits it may be at and never both, so both have to be taken or ordinary
// landings stop: a replay that reproduced nothing must be taken at the tip the
// rebase left, and one that reproduced an index must be taken at the commit
// that reproduction made. The refusal arm is below; the sentence is driven by
// mergeBlockedCases.
func TestQALandingTipTakesTheReplaysOwnTipAndItsReproduction(t *testing.T) {
	t.Parallel()
	_, repo, tr := wtTreeWithWork(t)
	tip := mustGit(t, repo, "rev-parse", "refs/heads/"+tr.Branch)
	made := mustGit(t, repo, "commit-tree", tip+"^{tree}", "-p", tip, "-m", "landing: regenerate the index")

	// Nothing reproduced: the tip the rebase left is the one this pass made.
	if why := replayTipRefusal(tr, tip, tip, ""); why != "" {
		t.Errorf("a branch standing where the replay left it, with nothing reproduced, is this pass's own tip and must be taken: %s", why)
	}
	// Reproduced: the branch is at that commit, which is one past the
	// replay's tip, and taking it is what keeps main's index current.
	if why := replayTipRefusal(tr, made, tip, made); why != "" {
		t.Errorf("a branch standing at the commit the reproduction made is this pass's own commit and must be taken: %s", why)
	}
}

// 9. THE REPLAY ARM'S REFUSE (ranger-base-x6t0h), and the arm 5 above cannot
// stand in for: that pin reads the source and asserts the fast-forward takes a
// local sha rather than the branch NAME, which is true of a sha read from a ref
// nobody checked. Until this bead the replay arm's re-read was exactly that —
// `replayed := refSHA(...)`, compared to nothing — so a seat that can write its
// own refs/heads/<branch> and points it at its own commit between the rebase
// and that read has the fast-forward take a commit no gate in this pass read.
// There is no distance operand to satisfy here, which is why the old re-read
// needed nothing at all: any sha that resolved was taken.
//
// Both directions, because the arm has two expected tips. A seat's own commit
// where the replay left its tip is the credential-and-constitution shape; the
// replay's own tip where the reproduction committed is the OTHER one, and the
// reason `made` takes precedence — that branch has had the reproduction taken
// off it, so landing it puts a stale index on main with o.Regenerated claiming
// otherwise (ranger-base-7h8k4's defect with a report over it).
func TestQALandingTipRefusesACommitTheReplayDidNotMake(t *testing.T) {
	t.Parallel()
	_, repo, tr := wtTreeWithWork(t)
	tip := mustGit(t, repo, "rev-parse", "refs/heads/"+tr.Branch)

	// The seat's own child of the replayed tip, written straight onto the
	// branch — `commit-tree` and `update-ref`, the whole of what a shim or
	// degraded seat needs. Its tree is the replay's, so nothing but the sha
	// tells it from a landing that would be fine.
	theirs := mustGit(t, repo, "commit-tree", tip+"^{tree}", "-p", tip, "-m", "a seat's own child of the replayed tip")
	mustGit(t, repo, "update-ref", "refs/heads/"+tr.Branch, theirs)
	if got := refSHA(repo, tr.Branch); got != theirs {
		t.Fatalf("fixture: the re-read reads %s and not the seat's commit %s, so this arm would refuse something else", got, theirs)
	}

	why := replayTipRefusal(tr, theirs, tip, "")
	if why == "" {
		t.Fatalf("the re-read took %s, which is a seat's commit and not the %s this pass replayed — a fast-forward would land a commit no gate in this pass read", theirs, tip)
	}
	for _, want := range []string{abbrevSHA(theirs), abbrevSHA(tip)} {
		if !strings.Contains(why, want) {
			t.Errorf("the refusal does not name %s, so a reader cannot tell which commit the branch is at and which one this pass made: %s", want, why)
		}
	}

	// The other direction: this pass reproduced an index and the branch is
	// back at the tip the rebase left, which is the reproduction removed.
	made := mustGit(t, repo, "commit-tree", tip+"^{tree}", "-p", tip, "-m", "landing: regenerate the index")
	stale := replayTipRefusal(tr, tip, tip, made)
	if stale == "" {
		t.Fatalf("the re-read took the replay's tip %s after this pass committed %s onto it — a fast-forward would put a stale index on the base and report it as reproduced", tip, made)
	}
	if !strings.Contains(stale, abbrevSHA(made)) {
		t.Errorf("the refusal does not name the commit this pass made (%s): %s", abbrevSHA(made), stale)
	}
}

// 10. THE OPERAND IS THE SHA THE COMMIT RETURNED, and nothing re-read
// (ranger-base-fejz6, verifying ranger-base-hpinu). Arms 7 and 9 drive the
// compare; nothing drove what it is handed. ranger-base-hpinu's whole point
// was that commitGeneratedIndex knows the commit it made, so the re-read is
// checked against THAT sha — and `made = refSHA(t.Repo, t.Branch)` at the
// binding, which is the pre-fix reading rebuilt one step earlier, left every
// landing test green (MEASURED 2026-12-27 by the verify): the compare then
// asks a re-read whether it equals a re-read, and the protection is a
// property of the window again.
//
// Pinned over the source, for arm 5's reason: the only fixture that tells the
// two apart is a hook that commits between the generated-index commit and a
// re-read, which pins the hook's timing (mergeblocked_test.go declined it for
// this call). What the pin says exactly is the chain, link by link:
//
//   - inside refreshGeneratedIndex, `made` is only ever "" or an identifier
//     bound from commitGeneratedIndex's first result, that identifier is
//     assigned nowhere else, and the success return hands `made` back;
//   - at every consumer (regenTip's `want`, replayTipRefusal's `made`) the
//     operand is the identifier bound from refreshGeneratedIndex's second
//     result in the same function.
//
// It fails closed on the count: a consumer that disappears, or a third one
// that appears, is a chain this pin is no longer reading.
func TestQALandingTipOperandIsTheShaTheGeneratedCommitReturned(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "worktree.go", nil, 0)
	if err != nil {
		t.Fatalf("parse worktree.go: %v", err)
	}
	callee := func(e ast.Expr) string {
		if c, ok := e.(*ast.CallExpr); ok {
			if id, ok := c.Fun.(*ast.Ident); ok {
				return id.Name
			}
		}
		return ""
	}
	// boundFrom is every identifier name bound at LHS[i] of an assignment
	// whose single RHS is a call to fn, inside body.
	boundFrom := func(body ast.Node, fn string, i int) map[string]bool {
		names := map[string]bool{}
		ast.Inspect(body, func(n ast.Node) bool {
			if as, ok := n.(*ast.AssignStmt); ok && len(as.Rhs) == 1 && callee(as.Rhs[0]) == fn && len(as.Lhs) > i {
				if id, ok := as.Lhs[i].(*ast.Ident); ok && id.Name != "_" {
					names[id.Name] = true
				}
			}
			return true
		})
		return names
	}
	var refresh *ast.FuncDecl
	for _, d := range file.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Name.Name == "refreshGeneratedIndex" {
			refresh = fd
		}
	}
	if refresh == nil {
		t.Fatal("no refreshGeneratedIndex in worktree.go — this pin is reading nothing")
	}

	// The binding.
	shas := boundFrom(refresh.Body, "commitGeneratedIndex", 0)
	if len(shas) != 1 {
		t.Fatalf("refreshGeneratedIndex binds commitGeneratedIndex's sha to %d name(s), want 1: %v", len(shas), shas)
	}
	fromCommit := 0
	ast.Inspect(refresh.Body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for k, l := range as.Lhs {
			id, ok := l.(*ast.Ident)
			if !ok {
				continue
			}
			line := fset.Position(as.Pos()).Line
			if shas[id.Name] && !(len(as.Rhs) == 1 && callee(as.Rhs[0]) == "commitGeneratedIndex") {
				t.Errorf("worktree.go:%d assigns %s, the sha commitGeneratedIndex returned, from something else", line, id.Name)
			}
			if id.Name != "made" {
				continue
			}
			if len(as.Rhs) != len(as.Lhs) {
				t.Errorf("worktree.go:%d assigns made in a shape this pin cannot read", line)
				continue
			}
			switch r := as.Rhs[k].(type) {
			case *ast.BasicLit:
				if r.Value != `""` {
					t.Errorf("worktree.go:%d sets made to %s, want \"\" or the commit's own sha", line, r.Value)
				}
			case *ast.Ident:
				if !shas[r.Name] {
					t.Errorf("worktree.go:%d sets made from %s, which is not the sha commitGeneratedIndex returned", line, r.Name)
				} else {
					fromCommit++
				}
			default:
				t.Errorf("worktree.go:%d sets made from an expression — a re-read of the ref in its place is ranger-base-hpinu's defect rebuilt at the binding (ranger-base-fejz6)", line)
			}
		}
		return true
	})
	if fromCommit != 1 {
		t.Errorf("made is set from commitGeneratedIndex's sha %d time(s), want 1", fromCommit)
	}
	handed := false
	ast.Inspect(refresh.Body, func(n ast.Node) bool {
		if r, ok := n.(*ast.ReturnStmt); ok && len(r.Results) == 3 {
			if id, ok := r.Results[1].(*ast.Ident); ok && id.Name == "made" {
				handed = true
			}
		}
		return true
	})
	if !handed {
		t.Error("refreshGeneratedIndex never returns made as its second result")
	}

	// The consumers.
	consumers := map[string]int{"regenTip": 2, "replayTipRefusal": 3}
	seen := map[string]int{}
	for _, d := range file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		bound := boundFrom(fd.Body, "refreshGeneratedIndex", 1)
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			at, ok := consumers[callee(c)]
			if !ok {
				return true
			}
			seen[callee(c)]++
			line := fset.Position(c.Pos()).Line
			if len(c.Args) <= at {
				t.Errorf("worktree.go:%d calls %s in a shape this pin cannot read", line, callee(c))
				return true
			}
			if id, ok := c.Args[at].(*ast.Ident); !ok || !bound[id.Name] {
				t.Errorf("worktree.go:%d hands %s an operand that is not the sha refreshGeneratedIndex returned — a re-read compared with a re-read checks nothing (ranger-base-fejz6)", line, callee(c))
			}
			return true
		})
	}
	for fn := range consumers {
		if seen[fn] != 1 {
			t.Errorf("%d call(s) of %s in worktree.go, want 1 — a missing one means this pin reads nothing and a new one is unasserted", seen[fn], fn)
		}
	}
}

// 11. THE OPERAND THAT WAS NEVER READ (ranger-base-x6t0h's third answer,
// found unwitnessed by the verify ranger-base-v01dn). replayTipRefusal says
// one of three things and arms 8 and 9 drive two of them: take the re-read,
// and refuse a commit this pass did not make. The third is "the tip the
// replay left could not be read at all" — `rebased` empty with nothing
// reproduced — and nothing drove it. MEASURED 2026-12-27 by the verify: that
// case returning "" instead of its sentence left arms 8 and 9, every
// mergeBlockedCases row and every landing test in this file green, which is
// the pre-fix re-read restored for the one population this call site exists
// for.
//
// It is not a dead arm. `rebased` is `refSHA` taken straight after a rebase
// that returned success, so "" there is a ref that went between the two
// calls — a seat writing its own refs/heads/<branch>, which is
// ranger-base-jkbol's population exactly, and the re-read below it then
// resolves whatever that seat put back. With `want` empty the compare has
// nothing to be against, so the only honest answer is to refuse: this pass
// cannot say what it replayed.
func TestQALandingTipRefusesAReplayWhoseOwnTipWasNeverRead(t *testing.T) {
	t.Parallel()
	_, repo, tr := wtTreeWithWork(t)
	tip := mustGit(t, repo, "rev-parse", "refs/heads/"+tr.Branch)

	why := replayTipRefusal(tr, tip, "", "")
	if why == "" {
		t.Fatalf("the re-read took %s with neither operand read — this pass does not know what it replayed, so the fast-forward takes whatever the ref is at (ranger-base-x6t0h)", tip)
	}
	if !strings.Contains(why, "could not be read") {
		t.Errorf("the refusal does not say the tip could not be read, so a reader cannot tell this arm from a branch standing at the wrong commit: %s", why)
	}
	// And it must not borrow the wrong-sha arm's wording, which names two
	// commits: there is only one here, and the second would render empty.
	for _, borrowed := range []string{"this pass replayed the branch as", "this pass reproduced the generated index as"} {
		if strings.Contains(why, borrowed) {
			t.Errorf("the unread-tip refusal says %q, which names a commit this arm never had: %s", borrowed, why)
		}
	}

	// The control, inside this arm's own window: an operand that WAS read,
	// with the branch standing on it, is still taken. Without it a pin that
	// refused everything would read exactly like this one.
	if ok := replayTipRefusal(tr, tip, tip, ""); ok != "" {
		t.Errorf("a branch standing where the replay left it is this pass's own tip and must still be taken: %s", ok)
	}
}

// 12. AND THE REPLAY'S OTHER OPERAND IS NOT A RE-READ EITHER (found by the
// verify ranger-base-v01dn). Arm 10 above pins `made` — the sha the
// generated-index commit returned — at both consumers, because
// ranger-base-fejz6 measured that rebuilding it as `refSHA(...)` at the
// binding left every landing test green: a compare that asks a re-read
// whether it equals a re-read checks nothing. replayTipRefusal has TWO
// operands and arm 10 reads one of them.
//
// MEASURED 2026-12-27 by the verify, build-valid and behaviour-silent: one
// line, `rebased = refSHA(t.Repo, t.Branch)` immediately above the re-read it
// is compared with, and arms 8 to 11, every mergeBlockedCases row, arm 10
// itself and the whole landing set stayed green — with the protection gone on
// the `made == ""` arm, which replayTipRefusal's own comment calls "every
// landing in a repo that ships no generator and most of the rest". Dropping
// the operand outright does not need a pin: the compiler says `declared and
// not used`. Rebuilding it does.
//
// What this says is the ORDER the two operands sit in, which is the whole of
// the distinction: the tip the rebase left is taken before the reproduction,
// and the tip the fast-forward takes is taken after it. Two readings with the
// reproduction between them are two different questions; two side by side are
// one question asked twice. Both operands are DERIVED from the call, so
// renaming either moves this pin with the code.
//
// Since ranger-base-ty6di only the second is a reading at all: the replay is
// handed its starting sha and leaves its output on a detached HEAD, so the
// branch is moved by replaySwap and the first operand is the sha that call
// wrote. The order is unchanged and so is the reason for it; what each operand
// may come FROM is now asserted per operand, below.
func TestQATheReplayTipOperandIsReadBeforeTheReproductionAndNotAtTheCompare(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "worktree.go", nil, 0)
	if err != nil {
		t.Fatalf("parse worktree.go: %v", err)
	}
	calleeName := func(e ast.Expr) string {
		if c, ok := e.(*ast.CallExpr); ok {
			if id, ok := c.Fun.(*ast.Ident); ok {
				return id.Name
			}
		}
		return ""
	}

	// The one call, and the names it hands over. Fails closed: arm 10 owns
	// the count, and a second call site would make "the assignment" below
	// ambiguous rather than wrong.
	var host *ast.FuncDecl
	var call *ast.CallExpr
	for _, d := range file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		ast.Inspect(fd.Body, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok && calleeName(c) == "replayTipRefusal" {
				host, call = fd, c
			}
			return true
		})
	}
	if host == nil || call == nil {
		t.Fatal("no call to replayTipRefusal in worktree.go — this pin is reading nothing")
	}
	if len(call.Args) != 4 {
		t.Fatalf("replayTipRefusal is called with %d argument(s) — this pin cannot read that shape", len(call.Args))
	}
	names := make([]string, 3)
	for i, at := range []int{1, 2, 3} { // moved, rebased, made
		id, ok := call.Args[at].(*ast.Ident)
		if !ok {
			t.Fatalf("replayTipRefusal's argument %d is not an identifier — this pin reads the assignment each operand comes from", at)
		}
		names[i] = id.Name
	}
	moved, rebased := names[0], names[1]

	// Where the reproduction is: the call whose results this arm threads.
	repro := token.NoPos
	ast.Inspect(host.Body, func(n ast.Node) bool {
		if as, ok := n.(*ast.AssignStmt); ok && len(as.Rhs) == 1 && calleeName(as.Rhs[0]) == "refreshGeneratedIndex" {
			repro = as.Pos()
		}
		return true
	})
	if repro == token.NoPos {
		t.Fatalf("no refreshGeneratedIndex assignment in %s — the two reads this pin orders have nothing between them", host.Name.Name)
	}

	// Every assignment to either operand, with what it was assigned from.
	type bind struct {
		pos token.Pos
		rhs string
	}
	binds := map[string][]bind{}
	ast.Inspect(host.Body, func(n ast.Node) bool {
		as, ok := n.(*ast.AssignStmt)
		if !ok {
			return true
		}
		// One call into several names is the shape the swap below uses, and
		// the census in mergereasonfloor_qa_test.go reads it the same way:
		// the callee is the single RHS whichever target is being read.
		for i, l := range as.Lhs {
			id, ok := l.(*ast.Ident)
			if !ok || (id.Name != moved && id.Name != rebased) {
				continue
			}
			switch {
			case len(as.Rhs) == len(as.Lhs):
				binds[id.Name] = append(binds[id.Name], bind{as.Pos(), calleeName(as.Rhs[i])})
			case len(as.Rhs) == 1:
				binds[id.Name] = append(binds[id.Name], bind{as.Pos(), calleeName(as.Rhs[0])})
			default:
				t.Errorf("worktree.go:%d assigns %s in a shape this pin cannot read (%d values into %d targets)",
					fset.Position(as.Pos()).Line, id.Name, len(as.Rhs), len(as.Lhs))
			}
		}
		return true
	})

	// WHAT EACH OPERAND MAY COME FROM, and they are no longer the same thing
	// (ranger-base-ty6di). The tip the fast-forward takes is a READ and can be
	// nothing else — it is asked after everything this pass does to the ref,
	// and its whole job is to say where the branch ended up. The tip the
	// replay left was a read too, for as long as an attached rebase moved the
	// branch itself and posse had no sha of its own; the replay is handed one
	// now and leaves its output detached, so the branch is moved by
	// replaySwap's compare-and-swap and that call ANSWERS the sha it wrote.
	// Taking the value instead of re-reading the ref it was written to is this
	// pin's own argument applied one operand over: a compare between two reads
	// of the same ref checks nothing. refSHA here would be exactly that, and
	// it is what this arm now refuses.
	from := map[string]string{rebased: "replaySwap", moved: "refSHA"}
	for _, name := range []string{rebased, moved} {
		got := binds[name]
		if len(got) != 1 {
			for _, b := range got {
				t.Logf("  worktree.go:%d assigns %s from %s()", fset.Position(b.pos).Line, name, b.rhs)
			}
			t.Errorf("%s is assigned %d time(s) in %s, want 1 — a second read of the same ref makes this compare ask a re-read whether it equals a re-read, which is ranger-base-fejz6's defect on the other operand",
				name, len(got), host.Name.Name)
			continue
		}
		if got[0].rhs != from[name] {
			t.Errorf("worktree.go:%d assigns %s from %s(), want %s — %s",
				fset.Position(got[0].pos).Line, name, got[0].rhs, from[name],
				map[string]string{
					"refSHA":     "this operand is a reading of the branch ref and nothing else",
					"replaySwap": "this operand is the sha the swap put on the branch, and a re-read of the ref in its place is ranger-base-fejz6's defect rebuilt here (ranger-base-ty6di)",
				}[from[name]])
		}
	}
	if len(binds[rebased]) != 1 || len(binds[moved]) != 1 {
		return
	}

	// The order, which is the claim: the rebase's tip before the
	// reproduction, the tip that lands after it.
	if !(binds[rebased][0].pos < repro) {
		t.Errorf("worktree.go:%d reads %s at or after the reproduction (worktree.go:%d) — the tip the rebase left can only be taken where the rebase left it, and a read taken later is a read of whatever moved the ref since",
			fset.Position(binds[rebased][0].pos).Line, rebased, fset.Position(repro).Line)
	}
	if !(binds[moved][0].pos > repro) {
		t.Errorf("worktree.go:%d reads %s at or before the reproduction (worktree.go:%d) — the tip the fast-forward takes has to be read after everything this pass does to the ref",
			fset.Position(binds[moved][0].pos).Line, moved, fset.Position(repro).Line)
	}
}

// 13. THE REPLAY'S STARTING TIP, ACCEPTED (ranger-base-stxck). The ordinary
// landing is the whole of the accept: the branch is where every gate in this
// pass read it, which is what the invariant says it must be, so a compare that
// refused it would refuse every replay there is.
//
// And the second half is the one landing on this arm where the two are NOT the
// gates' first reading: the first refreshGeneratedIndex commits a reproduced
// index on the branch and regenTip reassigns the pass's tip to the commit it
// made. That case is a base that moved in the window between the reproduction
// and the fast-forward, and it is rare, but a compare that read the gates'
// ORIGINAL tip would refuse it — the launcher's own commit read as a foreign
// move, and the one landing the reproduction exists for.
func TestQALandingTipTakesTheReplayStartingWhereTheGatesRead(t *testing.T) {
	t.Parallel()
	_, repo, tr := wtTreeWithWork(t)
	tip := mustGit(t, repo, "rev-parse", "refs/heads/"+tr.Branch)

	if why := replayStartRefusal(tr, tip, tip); why != "" {
		t.Errorf("a replay starting at the tip every gate read is the ordinary landing and must be taken: %s", why)
	}

	// The launcher's own generated-index commit, threaded as regenTip hands
	// it on: the branch moved, the pass's tip moved with it, and the two are
	// the same commit again.
	made := mustGit(t, repo, "commit-tree", tip+"^{tree}", "-p", tip, "-m", "landing: regenerate the index")
	mustGit(t, repo, "update-ref", "refs/heads/"+tr.Branch, made)
	if got := refSHA(repo, tr.Branch); got != made {
		t.Fatalf("fixture: the branch is at %s and not at the reproduction's commit %s", got, made)
	}
	if why := replayStartRefusal(tr, made, made); why != "" {
		t.Errorf("a replay starting at the commit the reproduction made, which is the tip this pass carries forward, must be taken: %s", why)
	}
}

// 14. THE REPLAY'S STARTING TIP, REFUSED (ranger-base-stxck), and the arm that
// says why arms 8 and 9 cannot stand in for it. Those judge the tip the rebase
// LEFT: a rebase handed a seat's commit replays THAT and leaves a tip this
// pass genuinely made, so `rebased` is correct, the re-read matches it, and
// the fast-forward lands the seat's work with every operand on that arm
// satisfied. The only reading that catches it is the one here — the commits
// the rebase was handed are the commits the gates read.
//
// The window is the widest of the three and the population is the same one:
// a seat that can write its own refs/heads/<branch> and is alive at landing.
// `commit-tree` and `update-ref` is the whole of what such a seat needs, and
// that is what this fixture does.
func TestQALandingTipRefusesAReplayOfCommitsNoGateRead(t *testing.T) {
	t.Parallel()
	_, repo, tr := wtTreeWithWork(t)
	tip := mustGit(t, repo, "rev-parse", "refs/heads/"+tr.Branch)

	// The seat's own child of the tip the gates read. Its tree is the read
	// tip's, so nothing about the content tells it from a landing that would
	// be fine — and it is a DESCENDANT, which is what makes every weaker
	// reading accept it.
	theirs := mustGit(t, repo, "commit-tree", tip+"^{tree}", "-p", tip, "-m", "a seat's own child of the read tip")
	mustGit(t, repo, "update-ref", "refs/heads/"+tr.Branch, theirs)
	if got := refSHA(repo, tr.Branch); got != theirs {
		t.Fatalf("fixture: the branch reads %s and not the seat's commit %s, so this arm would refuse something else", got, theirs)
	}
	// The positive controls: every operand a weaker check could have used is
	// satisfied, which is why nothing before this bead refused it.
	if !reaches(repo, theirs, tip) {
		t.Fatalf("fixture: %s does not reach the tip the gates read %s, so an ancestry check would have refused it and not the sha compare", theirs, tip)
	}
	if c := mustGit(t, repo, "rev-list", "--count", tip+".."+theirs); c != "1" {
		t.Fatalf("fixture: the seat's commit is %s commit(s) past the read tip, want 1 — a distance check would have refused it and not the sha compare", c)
	}

	why := replayStartRefusal(tr, theirs, tip)
	if why == "" {
		t.Fatalf("the replay would start at %s, which is a seat's commit and not the %s every gate in this pass read — the rebase replays it and the fast-forward lands it unread (ranger-base-stxck)", theirs, tip)
	}
	for _, want := range []string{abbrevSHA(theirs), abbrevSHA(tip)} {
		if !strings.Contains(why, want) {
			t.Errorf("the refusal does not name %s, so a reader cannot tell which commit the replay would have started from and which one the gates read: %s", want, why)
		}
	}
	// BOTH UNREADABLE ARMS, which arm 11 is the standing reason to drive: on
	// the sibling call the operand that was never read went unwitnessed, and
	// nothing in the suite said so. Left to the compare instead of asked
	// above it, an empty operand either renders a refusal naming a sha that
	// is not there, or — with both of them empty — is two equal strings and
	// takes any branch at all.
	for _, c := range []struct{ name, pre, tip, says string }{
		{"the gates' tip was never read", tip, "", "the tip this pass read could not be read at all"},
		{"the branch went between the two reads", "", tip, "does not resolve at all"},
	} {
		got := replayStartRefusal(tr, c.pre, c.tip)
		if got == "" {
			t.Errorf("%s: the replay was accepted with an operand this pass never read, so the compare has nothing to be against", c.name)
			continue
		}
		if !strings.Contains(got, c.says) {
			t.Errorf("%s: the refusal does not say which operand was missing (want %q): %s", c.name, c.says, got)
		}
	}
	// And the control inside this arm's own window, without which a function
	// that refused everything would read exactly like this one.
	if ok := replayStartRefusal(tr, tip, tip); ok != "" {
		t.Errorf("a replay starting where the gates read the branch must still be taken: %s", ok)
	}
}

// 15. THE SWAP THAT PUTS THE BRANCH ON THE REPLAY, ACCEPTED
// (ranger-base-ty6di). The ordinary landing is the whole of the accept: the
// replay was handed the tip the gates read, the branch is still at it, and
// what the rebase left is a commit on the base this attempt replayed onto — so
// the swap takes it, the branch moves to it, and the tree comes back onto the
// branch for resetReplay and the reproduction to find.
//
// The rebase here is the real one, run the way the code runs it: with the
// start NAMED, which leaves HEAD detached and the branch where it was. That is
// the state replaySwap exists to resolve, and a fixture that hand-built it
// would be pinning my arithmetic rather than git's behaviour.
func TestQALandingTipSwapsTheBranchOntoWhatTheReplayLeft(t *testing.T) {
	t.Parallel()
	_, repo, tr := wtTreeWithWork(t)
	tip := mustGit(t, repo, "rev-parse", "refs/heads/"+tr.Branch)
	commitIn(t, repo, "other.txt", "meanwhile\n", "main: moved on")
	base := mustGit(t, repo, "rev-parse", tr.Base)

	mustGit(t, tr.Path, "rebase", base, tip)
	left := mustGit(t, tr.Path, "rev-parse", "HEAD")
	if got := refSHA(repo, tr.Branch); got != tip {
		t.Fatalf("fixture: the named replay moved the branch to %s — it is supposed to leave it at %s and detach", got, tip)
	}
	if left == tip {
		t.Fatalf("fixture: the replay left %s, the tip it started from, so this arm would swap nothing", left)
	}

	swapped, why := replaySwap(tr, tip, base)
	if why != "" {
		t.Fatalf("the ordinary landing was refused: %s", why)
	}
	if swapped != left {
		t.Errorf("the swap answered %s and the replay left %s — the operand the compare below it uses would name a commit this pass did not write", swapped, left)
	}
	if got := refSHA(repo, tr.Branch); got != left {
		t.Errorf("%s is at %s after the swap, want the replay at %s — ranger-base-wg4z1 measured what a fast-forward does with a branch the replay never reached", tr.Branch, got, left)
	}
	if got, err := git(tr.Path, "symbolic-ref", "--short", "HEAD"); err != nil || got != tr.Branch {
		t.Errorf("the tree is on %q after the swap (%v), want %s — resetReplay's undo refuses over a detached tree and lands unjudged instead", got, err, tr.Branch)
	}
	if dirty := mustGit(t, tr.Path, "status", "--porcelain"); dirty != "" {
		t.Errorf("the re-attach dirtied the tree, which the next pass reads as uncommitted work:\n%s", dirty)
	}
}

// 16. THE SWAP, REFUSED (ranger-base-ty6di), and the arm that says why arms 13
// and 14 cannot stand in for it. Those are asked ONCE, above the attempt loop,
// of a sha that was read; the rebase below them named no commit at all, so the
// range it replayed was resolved from the ref again at its own invocation and
// a seat looping `update-ref refs/heads/<branch>` was replayed whatever the
// compare had said. Naming the start to git is what closes that, and this is
// the other half: the branch the replay was supposed to come from is moved by
// nobody this pass can attribute, so the swap refuses rather than carrying the
// replay onto a ref that holds somebody else's commit.
//
// The population is the one ranger-base-jkbol names, and `commit-tree` plus
// `update-ref` is the whole of what such a seat needs.
func TestQALandingTipRefusesToSwapOntoABranchSomethingElseMoved(t *testing.T) {
	t.Parallel()
	_, repo, tr := wtTreeWithWork(t)
	tip := mustGit(t, repo, "rev-parse", "refs/heads/"+tr.Branch)
	commitIn(t, repo, "other.txt", "meanwhile\n", "main: moved on")
	base := mustGit(t, repo, "rev-parse", tr.Base)

	mustGit(t, tr.Path, "rebase", base, tip)
	left := mustGit(t, tr.Path, "rev-parse", "HEAD")

	// The seat's own child of the tip the gates read, written onto the branch
	// after the replay was handed its start — the window this swap closes.
	theirs := mustGit(t, repo, "commit-tree", tip+"^{tree}", "-p", tip, "-m", "a seat's own child of the read tip")
	mustGit(t, repo, "update-ref", "refs/heads/"+tr.Branch, theirs)

	swapped, why := replaySwap(tr, tip, base)
	if why == "" {
		t.Fatalf("the swap took %s onto a branch standing at %s, so the fast-forward lands a commit no gate in this pass read", left, theirs)
	}
	if swapped != "" {
		t.Errorf("the refusal answered %s as the tip the branch is on — a refusal that also hands back an operand is one the caller can act on by mistake", swapped)
	}
	if !strings.Contains(why, abbrevSHA(tip)) {
		t.Errorf("the refusal does not name the tip the replay started from, so a reader cannot tell what the swap expected: %s", why)
	}
	// A REFUSAL AND NOT A RESET: the commit this pass cannot attribute is
	// still on the branch, and the replay is still reachable from the tree.
	if got := refSHA(repo, tr.Branch); got != theirs {
		t.Errorf("%s is at %s after the refusal, want the seat's own commit %s — the one thing the launcher must never throw away is work it cannot attribute", tr.Branch, got, theirs)
	}
	if got := mustGit(t, tr.Path, "rev-parse", "HEAD"); got != left {
		t.Errorf("the tree's HEAD is at %s after the refusal, want the replay at %s — the next pass reads this tree and says the two hold different work", got, left)
	}

	// THE OTHER TWO ARMS, which arm 11 is the standing reason to drive: an
	// operand this call cannot read, and a HEAD that is not on the base this
	// attempt replayed onto. Left to the swap instead of asked above it, the
	// first hands git an empty new value and the second carries whatever the
	// seat left in its own tree onto the branch.
	elsewhere := mustGit(t, repo, "commit-tree", tip+"^{tree}", "-m", "a commit on no base of this pass's")
	for _, c := range []struct {
		name, wasAt, says string
		path              string
	}{
		{name: "the replay's own tip could not be read", wasAt: base, says: "could not be read at all", path: t.TempDir()},
		{name: "the replay left a commit that is not on the base", wasAt: elsewhere, says: "is not on"},
	} {
		broken := *tr
		if c.path != "" {
			broken.Path = c.path
		}
		got, said := replaySwap(&broken, tip, c.wasAt)
		if said == "" {
			t.Errorf("%s: the swap answered %s with an operand this pass could not stand behind", c.name, got)
			continue
		}
		if !strings.Contains(said, c.says) {
			t.Errorf("%s: the refusal does not say which operand failed (want %q): %s", c.name, c.says, said)
		}
	}
}

// 17. AND THE START IS NAMED TO GIT (ranger-base-ty6di), which is the half no
// fixture over real objects can show: the defect was that NO posse-side value
// named the rebase's operand, so there is nothing to hand a refusal and
// nothing to compare. The only reading that tells the fixed code from the
// broken code is the argv, and arms 10 and 12 are the standing precedent for
// pinning a chain over the source where the behavioural fixture would pin a
// race's timing instead.
//
// What it says, link by link:
//
//   - the replay is `gitAsLauncher(<dir>, "rebase", <base>, <start>)` — four
//     arguments, and the start an identifier;
//   - every assignment to that identifier is from one of the two operands this
//     pass already holds and checked: the tip handed to replayStartRefusal
//     (the first attempt) and the re-read handed to replayTipRefusal (every
//     attempt after it, which is the half a compare asked once above the loop
//     cannot answer for).
//
// Both operand names are DERIVED from those two calls, so renaming anything
// moves this pin with the code; it fails closed on a rebase this pin cannot
// read at all.
func TestQATheLandingReplayIsHandedTheCommitItReplays(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "worktree.go", nil, 0)
	if err != nil {
		t.Fatalf("parse worktree.go: %v", err)
	}
	calleeName := func(e ast.Expr) string {
		if c, ok := e.(*ast.CallExpr); ok {
			if id, ok := c.Fun.(*ast.Ident); ok {
				return id.Name
			}
		}
		return ""
	}
	literal := func(e ast.Expr) string {
		if b, ok := e.(*ast.BasicLit); ok && b.Kind == token.STRING {
			s, err := strconv.Unquote(b.Value)
			if err == nil {
				return s
			}
		}
		return ""
	}

	// The replay, and the function it lives in.
	var host *ast.FuncDecl
	var replay *ast.CallExpr
	n := 0
	for _, d := range file.Decls {
		fd, ok := d.(*ast.FuncDecl)
		if !ok || fd.Body == nil {
			continue
		}
		ast.Inspect(fd.Body, func(node ast.Node) bool {
			c, ok := node.(*ast.CallExpr)
			if !ok || calleeName(c) != "gitAsLauncher" || len(c.Args) < 2 || literal(c.Args[1]) != "rebase" {
				return true
			}
			host, replay = fd, c
			n++
			return true
		})
	}
	if replay == nil {
		t.Fatal("no `gitAsLauncher(..., \"rebase\", ...)` in worktree.go — this pin is reading nothing")
	}
	if n != 1 {
		t.Fatalf("%d launcher rebases in worktree.go, want 1 — a second one is a replay this pin says nothing about", n)
	}
	if len(replay.Args) != 4 {
		t.Fatalf("worktree.go:%d runs the replay with %d argument(s): `git rebase <base>` names no commit, so the commits it replays are resolved from HEAD at its own invocation and every compare posse makes above it is a sample of the ref it reads again (ranger-base-ty6di)",
			fset.Position(replay.Pos()).Line, len(replay.Args))
	}
	start, ok := replay.Args[3].(*ast.Ident)
	if !ok {
		t.Fatalf("worktree.go:%d hands the replay a start this pin cannot read — it reads the assignments the operand comes from", fset.Position(replay.Pos()).Line)
	}

	// The two operands this pass holds, derived from the calls that check
	// them: replayStartRefusal(t, pre, tip) and replayTipRefusal(t, moved, ...).
	held := map[string]string{}
	for _, c := range []struct {
		fn   string
		at   int
		what string
	}{
		{"replayStartRefusal", 2, "the tip every content gate in this pass read"},
		{"replayTipRefusal", 1, "the re-read this pass checked against the sha the swap wrote"},
	} {
		found := false
		ast.Inspect(host.Body, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok || calleeName(call) != c.fn || len(call.Args) <= c.at {
				return true
			}
			if id, ok := call.Args[c.at].(*ast.Ident); ok {
				held[id.Name], found = c.what, true
			}
			return true
		})
		if !found {
			t.Fatalf("no readable call to %s in %s — this pin derives what the replay may be handed from the operands this pass checks", c.fn, host.Name.Name)
		}
	}

	assigned := 0
	ast.Inspect(host.Body, func(node ast.Node) bool {
		as, ok := node.(*ast.AssignStmt)
		if !ok || len(as.Lhs) != len(as.Rhs) {
			return true
		}
		for i, l := range as.Lhs {
			id, ok := l.(*ast.Ident)
			if !ok || id.Name != start.Name {
				continue
			}
			assigned++
			line := fset.Position(as.Pos()).Line
			src, ok := as.Rhs[i].(*ast.Ident)
			if !ok {
				t.Errorf("worktree.go:%d assigns the replay's start from an expression — a read of the branch ref in its place is the defect ranger-base-ty6di closed, one call earlier", line)
				continue
			}
			if held[src.Name] == "" {
				t.Errorf("worktree.go:%d hands the replay %q, which is neither operand this pass has checked (%v) — the rebase then replays commits nothing in this pass read", line, src.Name, held)
			}
		}
		return true
	})
	if assigned != len(held) {
		t.Errorf("the replay's start is assigned %d time(s) in %s, want %d — one per operand: the first attempt replays the tip the gates read and every later one replays the previous attempt's own output, which is the half a compare above the loop cannot answer for",
			assigned, host.Name.Name, len(held))
	}
}

// 18. AND THE SWAP ANSWERS THE SHA IT WROTE (ranger-base-eomk4, from the
// verify of ranger-base-ty6di). Arm 12 requires that `rebased` is assigned
// from replaySwap() and not from refSHA(), and its own failure message says
// why: "this operand is the sha the swap put on the branch, and a re-read of
// the ref in its place is ranger-base-fejz6's defect rebuilt here". It reads
// the ASSIGNMENT, so the re-read can simply move one frame IN — a replaySwap
// whose success return is `refSHA(t.Repo, t.Branch)` satisfies arm 12's
// spelling and makes its claim false.
//
// MEASURED 2026-12-27 (linux 7.2.15-1-omarchy, go1.27.3), `return left, ""`
// replaced by `return refSHA(t.Repo, t.Branch), ""` at worktree.go:4290 and
// nothing else: `go test -tags posse_arm2 ./internal/posse -count=1 -run
// 'TestQALandingTip|TestQATheLandingReplay|TestQATheReplayTip|TestQAEveryLandingFastForward|TestQAEveryMergeRefusalSentenceHasACase|TestQAEveryMergeBlockedCase'`
// read ok with all 14 arms green. Arm 15 cannot reach it either: after a
// successful update-ref the ref holds the value the swap just wrote, so in
// every fixture the re-read answers the same sha. The population it opens for
// is this family's own — a seat looping `update-ref refs/heads/<branch> <its
// commit>` moves the ref again between the swap and the re-read, `rebased`
// then names the seat's commit, and the fast-forward takes it as a sha (arm 5).
//
// WHAT IT READS, and every name is derived so a rename brings it along:
//
//   - replaySwap makes one `update-ref` call, `git(<dir>, "update-ref", <ref>,
//     <new>, <old>)` — git's own compare-and-swap, five arguments;
//   - <new> is an identifier, and the swap's SUCCESS return (the one whose
//     second result is the empty refusal) returns that same identifier — the
//     value handed back is the value written, not a question asked again;
//   - that identifier is assigned exactly once, from refSHA, and the
//     assignment is ABOVE the swap. One read, before the write: a second one
//     anywhere is arm 12's own argument one frame in.
func TestQATheReplaySwapAnswersTheShaItWroteAndNotAReReadOfTheRef(t *testing.T) {
	t.Parallel()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "worktree.go", nil, 0)
	if err != nil {
		t.Fatalf("parse worktree.go: %v", err)
	}
	calleeName := func(e ast.Expr) string {
		if c, ok := e.(*ast.CallExpr); ok {
			if id, ok := c.Fun.(*ast.Ident); ok {
				return id.Name
			}
		}
		return ""
	}
	literal := func(e ast.Expr) string {
		if b, ok := e.(*ast.BasicLit); ok && b.Kind == token.STRING {
			if s, uerr := strconv.Unquote(b.Value); uerr == nil {
				return s
			}
		}
		return ""
	}

	var swap *ast.FuncDecl
	for _, d := range file.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Body != nil && fd.Recv == nil && fd.Name.Name == "replaySwap" {
			swap = fd
		}
	}
	if swap == nil {
		t.Fatal("no replaySwap in worktree.go — this pin is reading nothing")
	}

	// The compare-and-swap, and the two shas it names to git.
	var write *ast.CallExpr
	n := 0
	ast.Inspect(swap.Body, func(node ast.Node) bool {
		c, ok := node.(*ast.CallExpr)
		if !ok || calleeName(c) != "git" || len(c.Args) < 2 || literal(c.Args[1]) != "update-ref" {
			return true
		}
		write, n = c, n+1
		return true
	})
	if write == nil {
		t.Fatal("no `git(..., \"update-ref\", ...)` in replaySwap — the ref move is what this pin reads the return against")
	}
	if n != 1 {
		t.Fatalf("%d update-ref calls in replaySwap, want 1 — a second one makes \"the sha the swap wrote\" ambiguous rather than wrong", n)
	}
	if len(write.Args) != 5 {
		t.Fatalf("worktree.go:%d moves the ref with %d argument(s), want 5 — `update-ref <ref> <new> <old>` is git's own compare-and-swap, and without the <old> this pass does not name what it expected the branch to be (ranger-base-ty6di)",
			fset.Position(write.Pos()).Line, len(write.Args))
	}
	wrote, ok := write.Args[3].(*ast.Ident)
	if !ok {
		t.Fatalf("worktree.go:%d names the sha it writes with an expression this pin cannot follow to the return — it reads the identifier the swap puts on the branch and hands back", fset.Position(write.Pos()).Line)
	}

	// The success return: two results, the second of them the empty refusal.
	var answers []*ast.ReturnStmt
	ast.Inspect(swap.Body, func(node ast.Node) bool {
		r, ok := node.(*ast.ReturnStmt)
		if !ok || len(r.Results) != 2 {
			return true
		}
		if b, isLit := r.Results[1].(*ast.BasicLit); isLit && b.Kind == token.STRING && literal(b) == "" {
			answers = append(answers, r)
		}
		return true
	})
	if len(answers) != 1 {
		t.Fatalf("%d return(s) in replaySwap carry the empty refusal, want 1 — this pin reads the one answer that says the branch was moved", len(answers))
	}
	got, ok := answers[0].Results[0].(*ast.Ident)
	if !ok {
		t.Fatalf("worktree.go:%d answers the landing with an expression and not with the sha it wrote. A re-read of the ref here is ranger-base-fejz6's defect rebuilt one frame in from where arm 12 refuses it: arm 12 reads the ASSIGNMENT at the call site, so a swap that re-reads its own ref satisfies that arm and makes its claim false. A seat looping `update-ref refs/heads/<branch> <its commit>` moves the ref between the write and the read, and the fast-forward then takes the seat's commit as a sha (ranger-base-ty6di, ranger-base-eomk4).",
			fset.Position(answers[0].Pos()).Line)
	}
	if got.Name != wrote.Name {
		t.Errorf("worktree.go:%d answers with %s and worktree.go:%d wrote %s — the tip this pass hands the fast-forward has to be the one it put on the branch, and any other value is a second question about a ref a seat can write (ranger-base-eomk4)",
			fset.Position(answers[0].Pos()).Line, got.Name, fset.Position(write.Pos()).Line, wrote.Name)
	}

	// And it is read ONCE, before the write.
	reads := 0
	ast.Inspect(swap.Body, func(node ast.Node) bool {
		as, ok := node.(*ast.AssignStmt)
		if !ok {
			return true
		}
		for i, l := range as.Lhs {
			id, isID := l.(*ast.Ident)
			if !isID || id.Name != wrote.Name {
				continue
			}
			reads++
			rhs := as.Rhs[0]
			if len(as.Rhs) == len(as.Lhs) {
				rhs = as.Rhs[i]
			}
			if calleeName(rhs) != "refSHA" {
				t.Errorf("worktree.go:%d assigns %s from %s(), want refSHA() — the sha the swap writes is the tip the replay left on the tree's detached HEAD, read there and nowhere else",
					fset.Position(as.Pos()).Line, wrote.Name, calleeName(rhs))
			}
			if as.Pos() > write.Pos() {
				t.Errorf("worktree.go:%d assigns %s at or after the swap (worktree.go:%d) — the value handed back would then be a reading of the ref taken after the write, which is a compare between two reads of the same ref and checks nothing",
					fset.Position(as.Pos()).Line, wrote.Name, fset.Position(write.Pos()).Line)
			}
		}
		return true
	})
	if reads != 1 {
		t.Errorf("%s is assigned %d time(s) in replaySwap, want 1 — a second assignment is a second reading of a ref a seat can write between them, and the later one is what the landing would take (ranger-base-fejz6)", wrote.Name, reads)
	}
}
