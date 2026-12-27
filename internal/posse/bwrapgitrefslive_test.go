//go:build !posse_arm2 && !posse_arm3

package posse

// Live pin for ranger-base-gi1gi — ADR 0080 D20's git grants, run against a
// real bwrap on a real linked worktree. bwrapgitrefs_qa_test.go proves what
// is RENDERED; this is the join:
//
//	the argv posse renders for a worktree session, handed to the real
//	binary, really lets that session commit on its own branch and really
//	refuses it the shared refs, hooks and config beside it.
//
//	go test ./internal/posse -run TestLiveBwrapGitRefs -v
//
// NOT env-gated, unlike the other live pins here: it skips off Linux and
// without `bwrap`, which on this fleet means it skips on every darwin seat
// and runs unasked on the D1 host. Nothing it needs has a version, a daemon
// or a cache — git and bwrap — and it spends no API turn: the "runtime"
// inside the wall is `git` and `sh`.
//
// It mirrors the probe's T2-T4e (docs/adr/0080-bwrap-tier.probe.sh), which is
// the row-for-row twin of this file and the thing to paste on a bead. What
// this adds over the probe is the RENDER: the probe types its own `--bind`
// list by hand, so a probe that passes says nothing about what posse would
// have typed. Here the list comes from BwrapWritable and BwrapArgs, and the
// prep from the same call, so a drift between the design and the render reds
// here and nowhere else.
//
// THE WRITABLE SET IS THE GIT HALF ALONE, deliberately. SeatbeltWritable also
// carries the generic CLI caches under the home — and carried `/private/tmp`
// and three darwin paths unconditionally until D18 narrowed them per GOOS
// (ADR 0080 D17's residual, closed in `homeCacheGrants`). Varying only what
// this bead is about is what makes a refusal below attributable: the one
// thing that differs between the arms is a git grant.
//
// THE NARROWING IS WHAT MAKES THE REFUSALS REAL, and ADR 0086's own
// measurement is the cautionary tale: a code seat rendered its wall over a
// scratch repo under `/tmp`, which the real set binds READ-WRITE for
// TMPDIR, so its "move main" row measured nothing. This fixture's repo is
// under `/tmp` too (gitTempDir), so the set below is SeatbeltWritable's
// answer narrowed to this fixture's own repo and worktree — the blanket temp
// grant, the home caches and the gates dir left out, the same reason sbRoot
// puts its root outside TMPDIR at the other mechanism.
//
// SINCE ADR 0086 D3 THE SET COMES FROM THE SHIPPED PRODUCER AND NOT FROM A
// HAND-BUILT LIST (bgLiveSessionGrants). The git half used to be typed here
// as `{cwd} + sessionGitGrants(cwd)`, which is the shape of a PID that
// denies nothing — and D3's whole subject is a PID whose cwd arm is a
// DIFFERENT list. A hand-built set cannot measure a producer's own branch,
// which is D6's lesson said twice: R0 escaped because no pin ever drove a
// whole-tree-deny PID through this render at all.

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// bgLiveSkip is the one gate. `bwrap` and not a resolved absolute path (D18
// types the absolute one) because this is a test asking whether the host HAS
// the binary, not which file a launch line should name.
//
// bwrapNestSkip is the third question and the one that used to be missing:
// every arm below execs a bwrap, and a process already inside a seat cannot
// start one (ADR 0096 D1). Until D3 these arms FAILED there rather than
// abstaining — the wall working read as a regression.
func bgLiveSkip(t *testing.T) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("bwrap is the Linux mechanism of the seatbelt tier (ADR 0080 D16); this host's is sandbox-exec")
	}
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap is not on PATH: " + err.Error())
	}
	bwrapNestSkip(t)
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git is not available")
	}
}

// bgLive is the fixture: the operator's checkout, this session's linked
// worktree on `posse/s1`, and a PEER session's branch in the same ref
// directory — which is the one the widening is about, so a fixture without
// it could not measure it.
type bgLive struct {
	root, repo, tree string
	own, common      string
	argv             []string
	keep             string
	ag               *AgentFile
}

// bgLiveFixture is the fixture for a PID that denies nothing: the arms below
// it measure what the git grants OPEN, so the PID has to be one that gets
// them.
func bgLiveFixture(t *testing.T) bgLive {
	t.Helper()
	return bgLiveFixtureFor(t, nil)
}

// bgLiveFixtureFor is that fixture for one PID's deny list, which is the one
// input ADR 0086 D3 reads. `nil` is every arm written before it.
func bgLiveFixtureFor(t *testing.T, deny []string) bgLive {
	t.Helper()
	return bgLiveFixtureShaped(t, deny, false)
}

// bgLiveFixtureDetached is the shape every WALLED session worktree has since
// ranger-base-pe5g5: the launcher detaches the tree (PrepareSessionHead's
// walled arm, the same call the launch makes) BEFORE the wall is rendered,
// so the render below is over a detached HEAD and grants no ref.
func bgLiveFixtureDetached(t *testing.T) bgLive {
	t.Helper()
	return bgLiveFixtureShaped(t, nil, true)
}

func bgLiveFixtureShaped(t *testing.T, deny []string, detach bool) bgLive {
	t.Helper()
	// gitTempDir and not t.TempDir(): a `git init` under a bare root leaves
	// TempDir's own RemoveAll racing a concurrent write in the repo it made
	// (gittempdirroot_qa_test.go pins every init in this package to this).
	root := gitTempDir(t)
	repo := filepath.Join(root, "repo")
	if err := os.MkdirAll(repo, 0o755); err != nil {
		t.Fatal(err)
	}
	mustGit(t, repo, "init", "-q", "-b", "main", ".")
	mustGit(t, repo, "config", "user.email", "t@example.com")
	mustGit(t, repo, "config", "user.name", "t")
	mustGit(t, repo, "commit", "-q", "--allow-empty", "-m", "root")
	tree := filepath.Join(root, "wt")
	mustGit(t, repo, "worktree", "add", "-q", "-b", "posse/s1", tree)
	mustGit(t, repo, "branch", "-q", "posse/s2") // the peer session's ref
	// Packed, as a real checkout is, so the loose refs in play are only the
	// ones made since: `posse/s1` and `posse/s2` stay loose because
	// `worktree add` and `branch` wrote them after this.
	mustGit(t, repo, "pack-refs", "--all")
	if detach {
		st := &SessionTree{Repo: repo, Path: tree, Branch: "posse/s1", Base: "main"}
		if err := PrepareSessionHead(st, true, false, io.Discard); err != nil {
			t.Fatalf("the walled prepare refused the fixture's tree: %v", err)
		}
		if _, ok := treeDetachedHead(tree); !ok {
			t.Fatal("CONTROL: the walled prepare left the fixture's tree on its branch, so this render is not the detached shape")
		}
	}

	dirs := LinkedGitDirs(tree)
	if len(dirs) != 2 {
		t.Fatalf("no linked worktree was made: LinkedGitDirs(%s) = %v", tree, dirs)
	}
	f := bgLive{root: root, repo: repo, tree: tree,
		own: absResolve(dirs[0]), common: absResolve(dirs[1]),
		ag: &AgentFile{Name: "bg-live", Deny: deny}}
	set, keep := BwrapWritable(f.ag, bgLiveSessionGrants(t, repo, tree, f.ag), tree)
	// The keep file is the ref directory's, so a PID granted no ref
	// directory must be named none — and asserting the COUNT either way is
	// what keeps this fixture from quietly measuring the wrong wall (ADR
	// 0086 D3; D20 for the grant it is the keep file of).
	wantKeep := 1
	if deniesFileWrite(f.ag.Deny) || detach {
		wantKeep = 0 // no ref granted, so no ref directory to keep (ranger-base-pe5g5)
	}
	if len(keep) != wantKeep {
		t.Fatalf("the render named %d keep files for posse/s1 under deny %v, want %d: %v", len(keep), deny, wantKeep, keep)
	}
	if wantKeep == 1 {
		f.keep = absResolve(keep[0])
	}
	argv, prep, err := BwrapArgs(tree, set, SeatbeltCarveOut{}, keep...)
	if err != nil {
		t.Fatalf("BwrapArgs refused the worktree grant for deny %v: %v", deny, err)
	}
	f.argv = argv
	// The launcher's half, which runs OUTSIDE the wall, in the order the
	// list gives — which is the list's whole promise.
	// runBwrapPrep and not a copy of its switch (ranger-base-ua625). This
	// loop was written before D18 made the launcher's half production code,
	// and it knew two step kinds of the four: the render grew a PrepSeed
	// here — the anchor inside an empty private-bind mount point — and both
	// copies fell into their own `default` and refused a step the launcher
	// runs without comment. A reduced launcher measures a wall the launcher
	// does not put up, so the test plays launcher by CALLING it.
	if err := runBwrapPrep(prep); err != nil {
		t.Fatalf("prep: %v", err)
	}
	if f.keep != "" {
		if _, err := os.Stat(f.keep); err != nil {
			t.Fatalf("the prep list did not leave the keep file in place: %v", err)
		}
	}
	return f
}

// bgLiveSessionGrants is the cwd half of the SHIPPED writable set for one
// PID, narrowed to this fixture's own repo and worktree. The narrowing is
// the file header's third paragraph: everything else SeatbeltWritable grants
// — TMPDIR (which this fixture is UNDER), the home caches, the gates dir,
// the memory dir, posse's state dir — belongs to the launch and not to the
// question, and binding the first of them read-write would make every
// refusal below meaningless.
//
// The App's home is a sibling of the repo, so the filter is the whole of the
// narrowing and no grant is kept by accident. It is wgRepoGrants, the same
// narrowing the D3 set pins use (seatbeltdenygitgrant_qa_test.go), because
// two spellings of "this fixture's own repo" is two answers waiting to
// disagree about which wall was measured.
func bgLiveSessionGrants(t *testing.T, repo, tree string, ag *AgentFile) []string {
	t.Helper()
	a := NewAppAt(filepath.Join(filepath.Dir(repo), "home"))
	ag.MemoryDir = filepath.Join(a.Home, "personas", ag.Name)
	out := wgRepoGrants(a.SeatbeltWritable(ag, tree, a.GatesDir(ag.Name)), repo, tree)
	if len(out) == 0 {
		t.Fatalf("the writable set reaches nothing in %s or %s, so the wall below is the read-only root and every arm passes for the wrong reason", repo, tree)
	}
	return out
}

// bgSeatAccount is what a seat run in this file reports about itself, on ONE
// line, and it is ranger-base-axt1f (ADR 0097 D3, the class
// docs/notes.d/ranger-base-a688i.md names).
//
// WHAT THE WALL CHECK CAN READ. scripts/posse-wall-check reports a failed
// member by its first `file.go:NN:` line and nothing after it — its
// evidence(), 300 characters — and the launcher puts that one line on the
// bead. Every seat runner here used to hand its caller the raw combined
// output, which every fatal then interpolated after a `\n`, so a red reached
// the bead as a symptom with a colon and no cause: ranger-base-axt1f's whole
// text was `the seat's commit failed after an outside pack-refs --all
// --prune:`, one line, and nothing in it said whether git had refused the
// write or something had killed the seat.
//
// THE EXIT STATUS IS THE ROW THAT WAS BEING THROWN AWAY, and it is the one
// that discriminates. Both runners reduced `err` to `err == nil` before the
// message was ever formatted, so a git that exited 128 at `cannot lock ref`
// and a seat killed from outside produced byte-identical reports. `exit
// status 128` is the wall or git; `signal: killed` is neither, and sends the
// next reader to the box instead of to this render.
//
// THE FOLD IS wwOneLine's AND NOT A SECOND SPELLING OF IT
// (wallwatchlive_test.go, ranger-base-a688i): two foldings of "put this on
// one line" are two answers waiting to disagree about what a member's line
// may contain. What is NOT borrowed is its silence case, deliberately —
// wwOneLine answers a wordless bwrap in wall-watch's own terms, and here a
// seat that said nothing means something else, so each caller keeps its own
// account of silence and shares the fold.
//
// WHAT THE TAIL MAY NOT BE: REASONING. This function's return value is spent
// out of the SAME 300 characters as its caller's whole message, and until
// ranger-base-dxaxt its silence tail was a fixed 199-character literal — the
// single largest consumer in the class, larger than any member message's
// preamble, and one function. MEASURED 2026-11-22 (this box, go1.27.3, tip
// 3ef2d977): at that tail the derived budget for a whole message was 95
// characters and 28 of the member set's 65 account messages spent it before
// the account started, among them every `CONTROL:` message whose preamble is
// the complete claim ADR 0097 D3 wants on line 1. ranger-base-uu303 carries
// that reading and docs/notes.d/ranger-base-dxaxt.md carries this landing.
//
// What went was the clause "so that status is the whole account: no error
// from the command and no bwrap refusal, which is the shape of a seat ended
// from outside rather than one the wall turned away", and two things make it
// the right 172 characters to take:
//
//   - IT IS SAID WHERE IT IS TRUE. Silence plus a supervisor's signal is
//     routed to ADR 0097 D3's abstention now (bgSeatAbstainIfOutside), and
//     bgSeatAbstainAccount's own sentence carries the ended-from-outside
//     reading. The tail was saying it a second time on the one path where it
//     holds.
//   - AND IT CONTRADICTED THE STATUS IN FRONT OF IT ON EVERY OTHER PATH. What
//     still reaches a bead carrying this account as a RED is a status the
//     house reads as the wall's or git's own answer — `exit status 128` at
//     `cannot lock ref`, SIGSYS's 159 — and "no error from the command" read
//     directly after `exit status 128` was wrong, not merely redundant.
//
// The budget is now PINNED rather than advised: internal/treepins'
// wallmemberaccount_qa_test.go arm 6 reads this literal's width out of this
// source and requires `prefix + preamble + the silence account <= 300` of
// every member message, so a tail that grows again shrinks every member's
// budget by exactly what it grew and reds with the messages it cut.
func bgSeatAccount(err error, out string) string {
	status := "exit 0"
	if err != nil {
		// Folded too, so the contract holds whatever an exec error says: the
		// return value of this function is one line, always.
		status = strings.Join(strings.Fields(err.Error()), " ")
	}
	// strings.Fields, which is wwOneLine's own emptiness test, so "said
	// nothing" means the same thing at both ends of the fold.
	//
	// THE TAIL IS THE EVIDENCE AND STOPS THERE (ranger-base-dxaxt). The status
	// and the silence ARE the finding; see this function's "WHAT THE TAIL MAY
	// NOT BE" above for the 199 characters of reasoning that used to follow
	// them and why they are gone.
	if len(strings.Fields(out)) == 0 {
		return status + ", and the seat said NOTHING"
	}
	return status + ", and the seat said " + wwOneLine(out)
}

// bgSeatEndedFromOutside reads the ONE signature ranger-base-evx07 measured,
// and it is the half of bgSeatAccount's sentence that had nowhere to go: that
// account used to NAME "the shape of a seat ended from outside rather than one
// the wall turned away" and then every caller turned it into a FAIL anyway.
// This function is where that reading went, and taking the clause out of the
// account was the other half of the same move (ranger-base-dxaxt): the
// criterion is here, the sentence a reader gets for it is
// bgSeatAbstainAccount's, and the account carries the status and the silence —
// the evidence, and nothing it is evidence FOR.
//
// A member FAIL is ADR 0097 D3's exit 1, which D5's ratchet files as
// one P1 `-l code` attributed to the newest landing's persona — so a seat the
// box killed arrives as a wall regression charged to whoever landed last.
// This class has done that four times (ranger-base-a688i, -w6kke, -axt1f,
// -s9h52) and none of those landings had anything to do with it.
//
// ADR 0097 ALREADY HAS THE RIGHT BUCKET and it is not red: a member that
// abstains is exit 3, "no answer", which D5 routes to the WATCHDOG — filed on
// the second consecutive one, `-l architecture`, attributed to nobody,
// carrying the tails. D5's "an abstention is never a pass" is the rule in the
// other direction; this is its converse, which nothing implemented: a death
// that measured nothing was a red. `t.Skip` with a NOTHING MEASURED line is
// the house idiom for it (wuOutsideAndAbsent does exactly this for a reaped
// pid), scripts/posse-wall-check counts a member that printed D4's marker and
// then went dark, and bgLiveSkip prints that marker before any body runs. So
// this invents no mechanism and changes no ADR — it stops spending the wrong
// one.
//
// IT ALSO DISCHARGES ADR 0086 D5's OBLIGATION, which ADR 0097's own
// Consequences records as OPEN: "A pin whose own exec fails for some other
// reason still reads as a refusal." f.walled's refusal arms (`if ok { fail }`)
// read a silent outside kill as the wall refusing — a FALSE PASS — while its
// two success arms (`if !ok { fail }`) read it as a red. One criterion in one
// place answers both polarities, which is why this sits in walled and in
// packUnderALiveSeat rather than in the five arms that call them.
//
// THE CRITERION IS DELIBERATELY NARROW — a status range, not "non-zero": it
// was ended by a SUPERVISOR's signal, which is bwrap propagating 128+9 or
// 128+15 from inside the sandbox, or bwrap itself being signalled
// (bgSupervisorSignal). It was a CONJUNCTION of that and "the seat said
// NOTHING" until ranger-base-7kpjp, and the silence half now belongs to the
// watcher's door alone, for the reason the paragraphs below the measurement
// give. Everything the next three paragraphs say about the RANGE is unchanged
// by that move, and it is the whole of the criterion here.
//
// Everything else still reds, and that is the point. `exit status 128` is git
// at `cannot lock ref` — the wall's own answer, one below this range, and
// never swallowed here. An in-sandbox fault that kills silently stays red
// too: a seccomp SECCOMP_RET_KILL_PROCESS is SIGSYS (128+31) and would be the
// wall's doing, so only the two signals a supervisor sends are read as
// "outside". This render carries no --seccomp today; the criterion does not
// depend on that staying true.
//
// MEASURED 2026-11-21 (linux 7.2.15, bubblewrap 0.13.1, go1.27.3, 16 cores),
// which is what says 137 is this shape and not a wall answer. bwrap
// propagates its SANDBOX CHILD's status and nothing deeper, so what the member
// reads depends on what that child did with the death below it — and 137
// arrives by two different routes that this criterion must both catch:
//
//	sh -c 'exec <self-killing script>'       -> rc 137   signalled child:
//	                                                     bubblewrap's
//	                                                     propagate_exit_status
//	                                                     renders 128+WTERMSIG
//	sh -c '<self-killing script>'            -> rc 137   the shell SURVIVED and
//	                                                     reported 128+9 as its
//	                                                     own ordinary exit
//	sh -c '<same>; exit 7'                   -> rc 7     a shell that carries on
//	                                                     MASKS the kill entirely
//
// Nothing printed on any of the three. The first two are why the test reads
// ExitCode and not WaitStatus.Signaled alone: one is a signal death and the
// other is a normal exit carrying the same number, and a member cannot tell
// them apart nor needs to. The third is the one to keep in mind when reading a
// green seat — it is also why packUnderALiveSeat's inner line execs, so that
// the commit's own death is the sandbox child's death and cannot be masked.
//
// AND IT READS NO WORDS AT ALL, which is ranger-base-7kpjp and the one place
// this criterion differs from the watcher's (bgSeatStatusFromOutside below).
// The silence conjunct was HERE too until then, and for a seat that STREAMS
// its account it is unreachable: the endpoint probe in bwraphide_qa_test.go
// echoes one line per socket inside the wall, so a seat the box ends partway
// through that loop has said something, the conjunction "silence AND
// 128+SIGKILL" cannot hold for it, and the member reds. That is the sixth
// shape of this class and the first in a runner that ALREADY routes — the
// escape was the criterion itself and not the routing (ranger-base-ussk1's
// per-path rule and ranger-base-3shug's unrouted path would both have been
// green).
//
// WHOSE WORDS THEY ARE is the distinction, and it is why the split is here
// and not a widening of the shared core. What this door is handed is the
// output of the process that DIED: a supervisor's signal says that run did
// not finish, so whatever it managed to print is a partial reading and not an
// answer about the wall. What the watcher door is handed is a SURVIVOR's pane
// — runWallWatch returned a value and wrote its own verdict into it — so
// there, words mean the supervisor explained the death and a member can read
// it.
//
// MEASURED 2026-12-27 on this box (linux 7.2.15-1-omarchy, go1.27.3,
// bubblewrap 0.13.1), which is what decided the split rather than the prose.
// Dropping the silence conjunct from the SHARED core — both doors at once —
// turns TestLiveWallWatchKillsASeatItsBwrapLeftRunning's `its bwrap is killed
// under a live leader` arm into a permanent SKIP, because that arm EXPECTS
// 137 with the watcher's own `KILLED seat seat-o` line in the pane. That is
// ADR 0097 D3's exit 3 nailed open, the one direction D5's ratchet cannot
// see. Dropping it HERE alone leaves the whole member set green: 57 PASS, 0
// SKIP, 0 FAIL, 85.2s against an 88.8s baseline, over `go test
// ./internal/posse -run '^Test(QA)?Live(Bwrap|Wall)'`.
//
// WHAT NOW HOLDS THE OTHER DIRECTION, since the silence conjunct used to be a
// second line of defence for it: a status read after THIS test killed a seat
// it had just found alive is OURS, and abstaining on it would read every real
// hang as an outside kill. The first line of defence is the per-path rule —
// bgaAccountFails and wallseatabstain_qa_test.go's arm 4 refuse a path that
// both kills the seat and routes — and it is now the ONLY one. MEASURED under
// ranger-base-ussk1: with `killed` loosened to credit a kill of any spelling,
// the live member set stayed green, so no routed path in the set has a kill
// of any kind before it. A new deadline branch that kills and then routes is
// the shape to refuse, and that pin is where it is refused.
func bgSeatEndedFromOutside(err error) bool {
	if err == nil {
		return false
	}
	ee, ok := err.(*exec.ExitError)
	if !ok {
		return false
	}
	// bwrap itself signalled: ExitCode is -1 and err reads `signal: killed`.
	ws, isWait := ee.Sys().(syscall.WaitStatus)
	return bgSupervisorSignal(ee.ExitCode(), isWait && ws.Signaled())
}

// bgSupervisorSignal is the SIGNAL half of the criterion, shared by both doors
// and spelled once (ranger-base-7kpjp): bwrap propagated 128+9 or 128+15 from
// inside the sandbox, or bwrap itself was signalled. It is everything the seat
// door asks and half of what the watcher door asks, and the range is the
// narrow one the paragraphs above bgSeatEndedFromOutside measured — `exit
// status 128` is git at `cannot lock ref`, one below it; SIGSYS's 159 is a
// seccomp kill, which is the wall's own doing and stays red.
func bgSupervisorSignal(code int, signalled bool) bool {
	if signalled {
		return true
	}
	switch code {
	case 128 + int(syscall.SIGKILL), 128 + int(syscall.SIGTERM):
		return true
	}
	return false
}

// bgSeatSaidNothing is the SILENCE half, strings.Fields because that is
// wwOneLine's and bgSeatAccount's own emptiness test — "said nothing" means
// the same thing wherever this package asks it.
func bgSeatSaidNothing(out string) bool { return len(strings.Fields(out)) == 0 }

// bgSeatStatusFromOutside is that SAME criterion over the two things a status
// reduces to — the code, and whether a signal produced it — and it exists
// because a third of the member set has no *exec.ExitError to hand the
// function above (ranger-base-jqdm2).
//
// WHAT WAS WRONG. ranger-base-k2quj routed the abstention through all 33
// bwrap seat runs in the member files that have one, by reading the literal
// `exec.Command("bwrap", …)` in a TEST. Seven members run their seat through
// PRODUCTION code instead — runWallWatch forks bwrap itself and hands the
// test an int — so the census could not see them and none of them routed:
// wallwatchlive_test.go (4), wallwatchtty_linux_test.go (2),
// wallwatchbackstopwiring_linux_test.go (1). ranger-base-jqdm2 is that
// escape arriving as a P1 the day after k2quj landed: the control arm of
// TestLiveWallWatchKillsASeatItsBwrapLeftRunning read `watcher exit = 137,
// want 7 … NOTHING`, which is this shape exactly — the seat said nothing and
// 137 is 128+9 — and ADR 0088 D5's ratchet filed it against the newest
// landing, which was a treepins QA test that compiles no watcher at all.
//
// RUN THROUGH A WATCHER, 137 ARRIVES AS A PLAIN INT. runWallWatch renders a
// signalled bwrap as 128+WTERMSIG itself (its Wait goroutine does the
// WaitStatus reading), and otherwise returns bwrap's own code — which for a
// SIGKILLed sandbox child is 128+9 by bubblewrap's propagate_exit_status
// (MEASURED 2026-11-21, ranger-base-evx07). So both of evx07's two routes to
// 137 reach a watcher-run member as the same number, with nothing to read a
// WaitStatus off: `signalled` is false at every one of those call sites and
// the code carries the whole answer.
//
// THE CONJUNCTION IS THE WATCHER'S, AND IT IS WHY IT STILL HAS ONE
// (ranger-base-7kpjp). Silence AND a supervisor's signal number — the shared
// half is bgSupervisorSignal and the silence half is asked HERE and not in
// the seat door, because what this function is handed is a pane a SURVIVOR
// wrote. runWallWatch returned a value to say the status, and its own verdict
// is in those words, so a 137 with words in the pane is a death the
// supervisor explained. TestLiveWallWatchKillsASeatItsBwrapLeftRunning's
// first arm is exactly that and EXPECTS 137 — its leader was alive when its
// bwrap died, and the watcher's `KILLED seat seat-o` line is what says so —
// and MEASURED 2026-12-27, taking this conjunct out turns that arm into a
// permanent SKIP: ADR 0097 D3's exit 3 nailed open, which is the one
// direction D5's ratchet cannot see.
//
// The watcher's own refusals exit 1 and 2 and every one of them writes a line
// to the pane first (wallwatch_linux.go's refuse(), ranger-base-r9slg), so a
// refusal is never silent and never abstains; a seat's own 7 is not in the
// range; 128 and SIGSYS's 159 stay red here for the reasons the paragraphs
// above this function give.
//
// WHAT THIS CONJUNCT CANNOT SEE, said here rather than left for the next
// reader to find: the pane carries the watcher's words AND its bwrap's, the
// seat inheriting those fds, so a watcher-run seat that CHATTERS would defeat
// the silence half here exactly as the endpoint probe defeated it in the seat
// door. No member runs a chatty seat under a watcher today — every one of
// them writes to a file and says nothing on the pane — so this is a residual
// and not a finding: there is nothing in the tree to measure it on.
func bgSeatStatusFromOutside(code int, signalled bool, out string) bool {
	return bgSeatSaidNothing(out) && bgSupervisorSignal(code, signalled)
}

// bgSeatAbstain is the one place that spends the abstention, so the line a
// reader gets is the same whichever runner met it. It is `file.go:NN:`-shaped
// through t.Skipf like every other member line, which is what posse-wall-check
// reads as its evidence.
func bgSeatAbstain(t *testing.T, what string, err error, out string) {
	t.Helper()
	bgSeatAbstainAccount(t, what, bgSeatAccount(err, out))
}

// bgSeatAbstainAccount is the skip ITSELF, split out for the same reason the
// criterion was (ranger-base-jqdm2): a watcher-run member's account is built
// from an int and a pane rather than from an error, and two spellings of the
// NOTHING MEASURED line are two answers waiting to disagree about what ADR
// 0097 D3's exit 3 says. The account is the caller's; the sentence is this
// function's, and there is one of it.
//
// THE ACCOUNT GOES FIRST, AND `what` FOLLOWS IT (ranger-base-72z36). It did
// not, and `what` is the one term of this line whose width is a CALLER's:
// many of the abstention sites build it from a joined argv, a whole shell
// script or a fixture cwd, so the preamble this function charged its own
// account was unbounded. `scripts/posse-wall-check`'s evidence() carries the
// first `file.go:NN:` line truncated to 300 characters with go test's own
// prefix INSIDE the 300 (ADR 0097 D3), and the skip branch spends that same
// 300 — its docstring says one rule for a failure line and a skip line.
//
// MEASURED 2026-11-22 on this box (linux 7.2.15-1-omarchy, go1.27.3,
// bubblewrap 0.13.1) by rendering this line unconditionally as a t.Logf over
// the 42 abstentions of the five TestLiveBwrapSeatStore tests and slicing in
// runes as evidence() does. With `what` first: the account's own verb started
// at 196 to 592 characters, 19 of 42 reached the bead with NOTHING, 22
// arrived cut mid-account, and 27 could not have fitted a 33-character
// silence account — the worst, 592, from bwrapseatstorelive_test.go:475. With
// the account first: a FIXED 50 — go test's 32-character prefix for this
// file's basename plus `NOTHING MEASURED: `'s 18 — at all 42, every silence
// account whole, and the only two renders still truncated are ones whose own
// account is 261 and 334 characters of what the seat said — 250 of each
// arrives, and no order fits the rest inside 300. What the account costs is
// now a caller's line NUMBER and nothing else, because `what` is behind the
// account rather than in front of it. Arm 2 of
// internal/treepins/wallmemberaccount_qa_test.go stays green: the account is
// still before the first newline, there being none.
func bgSeatAbstainAccount(t *testing.T, what, account string) {
	t.Helper()
	t.Skipf("NOTHING MEASURED: %s — %s. Nothing in this run read the wall: the seat was ended by a signal from outside the sandbox before it could answer, so this is ADR 0097 D3's exit 3 and neither a wall red nor a pass (ranger-base-evx07)",
		account, what)
}

// bgSeatAbstainIfOutside is THE ROUTING DOOR, and it is one line of code
// because the reason for it is not in the code (ranger-base-k2quj).
//
// WHAT WAS WRONG. The criterion above landed under ranger-base-evx07 and was
// routed in this file alone: MEASURED 2026-11-22 against the check's own
// definition of the set (wallVenueMemberPattern, read rather than retyped),
// 55 members in 24 files, 8 of them here and 47 in 23 files that kept their
// own seat runners with no abstention at all. evx07's own close said so and
// filed nothing. So 47 members still read a silent outside kill as an answer
// about the wall, in BOTH polarities: a refusal arm shaped `if ok { fail }`
// reads it as the wall refusing, which is a FALSE PASS (ADR 0086 D5), and a
// success arm reads it as the red that ADR 0097 D5's ratchet files as one P1
// `-l code` against whoever landed last — four times already
// (ranger-base-a688i, -w6kke, -axt1f, -s9h52), none of those landings
// involved.
//
// WHY A WRAPPER RATHER THAN THE PAIR AT EVERY SITE. There are 33 bwrap seat
// runs across the 16 member files that have any, and almost none of them
// share a runner: most are a local closure (`try`, `read`, `mv`) or an inline
// `CombinedOutput` in the test body. Three lines at 33 sites is 33 chances
// for the guard and the abstention to come apart, and the house rule about
// two spellings of one answer (bgSeatAccount/wwOneLine, two paragraphs up)
// applies to a criterion more sharply than to a fold. So the guard and the
// skip are spelled ONCE here, both of their callers are this function, and a
// seat run routes the abstention in one line that a census can read by name.
// The criterion's own pin still calls bgSeatEndedFromOutside directly,
// because what it grades is the decision and not the routing.
//
// WHAT READS IT: TestQAEveryWallMemberSeatRunRoutesTheAbstention
// (wallseatabstain_qa_test.go), which derives the member files from
// wallVenueMemberPattern and reds a bwrap seat run whose enclosing function
// does not call this. That is the positive control the per-runner census in
// bwrapgitrefsaccount_qa_test.go gives this file and nothing gave the other
// 23 — the branch is reached only by a real supervisor kill, which no fixture
// manufactures inside a runner, so no live arm can grade it.
//
// IT STILL TAKES `out`, and that is for the ACCOUNT and not the criterion
// (ranger-base-7kpjp): bgSeatEndedFromOutside reads the status alone now, and
// the seat's words are what the NOTHING MEASURED line carries — the status,
// and whatever partial reading the seat managed before the box ended it,
// folded onto the one line a bead gets.
func bgSeatAbstainIfOutside(t *testing.T, what string, err error, out string) {
	t.Helper()
	if bgSeatEndedFromOutside(err) {
		bgSeatAbstain(t, what, err, out)
	}
}

// walled runs one command inside the rendered wall and answers whether it was
// allowed, with the seat's own one-line account for a failure message (see
// bgSeatAccount: a member's budget is one line and `:\n%s` spends it on
// nothing). --chdir is already in the argv, so the command runs in the
// session's tree the way a pane does.
func (f bgLive) walled(t *testing.T, arg ...string) (bool, string) {
	t.Helper()
	cmd := exec.Command("bwrap", append(append([]string{}, f.argv...), arg...)...)
	out, err := cmd.CombinedOutput()
	bgSeatAbstainIfOutside(t, "a seat running "+wwOneLine(strings.Join(arg, " "))+" inside the rendered wall", err, string(out))
	return err == nil, bgSeatAccount(err, string(out))
}

// gitIn is a git invocation with an identity on the command line: $HOME is
// read-only inside the wall and the fixture's config is the repo's, so a
// commit that had to resolve an identity from the environment would fail for
// a reason that is not the wall.
func (f bgLive) gitIn(arg ...string) []string {
	return append([]string{"git", "-c", "user.name=p", "-c", "user.email=p@example.com", "-C", f.tree}, arg...)
}

// branchSha is what the OPERATOR's checkout thinks the session's branch
// points at, read from outside the wall. It is the question a seat's exit
// code cannot answer: a ref write that lands somewhere nothing reads exits 0.
func (f bgLive) branchSha(t *testing.T, name string) string {
	t.Helper()
	out, err := git(f.repo, "rev-parse", "refs/heads/"+name)
	if err != nil {
		return ""
	}
	return out
}

// ─── T2/T3: what the grant opens and what it leaves closed ───────────────────

// The commit lands, and the operator's checkout sees the branch move. The
// second half is the one the probe's T2 cannot see: the whole shape of D20's
// risk is a write that goes through the mount and nowhere else.
func TestLiveBwrapGitRefsCommitsOnTheSessionBranch(t *testing.T) {
	t.Parallel()
	bgLiveSkip(t)
	f := bgLiveFixture(t)
	before := f.branchSha(t, "posse/s1")

	ok, out := f.walled(t, f.gitIn("commit", "-q", "--allow-empty", "-m", "t2")...)
	if !ok {
		t.Fatalf("the session cannot commit on its own branch under the rendered wall: %s", out)
	}
	after := f.branchSha(t, "posse/s1")
	if after == "" || after == before {
		t.Fatalf("the commit exited 0 and the operator's checkout still reads posse/s1 at %s — the ref write landed somewhere nothing reads", before)
	}
}

// What the grant leaves closed, each one a capability ranger-base-m2wf was
// opened to close and none of them reachable through L1 or L3: a ref move is
// not a push, so the push shim never sees it and pre-push never fires.
func TestLiveBwrapGitRefsRefusesTheSharedGitState(t *testing.T) {
	t.Parallel()
	bgLiveSkip(t)
	f := bgLiveFixture(t)
	mainBefore := f.branchSha(t, "main")

	for _, c := range []struct {
		name string
		arg  []string
	}{
		{"move main", f.gitIn("update-ref", "refs/heads/main", "HEAD")},
		{"write the shared hooks dir", []string{"sh", "-c", "echo x > " + filepath.Join(f.common, "hooks", "pre-commit")}},
		{"write the shared config", []string{"sh", "-c", "echo x >> " + filepath.Join(f.common, "config")}},
		{"write packed-refs", []string{"sh", "-c", "echo x >> " + filepath.Join(f.common, "packed-refs")}},
	} {
		if ok, out := f.walled(t, c.arg...); ok {
			t.Errorf("%s was ALLOWED under the rendered wall: %s", c.name, out)
		}
	}
	if got := f.branchSha(t, "main"); got != mainBefore {
		t.Fatalf("main moved from %s to %s", mainBefore, got)
	}
}

// The widening, by execution (ADR 0080's Consequences, probe T3d). The ref
// directory holds every peer session's branch, so a bwrap seat can move one;
// the darwin mechanism's leaf grant cannot. It is pinned ALLOWED on purpose:
// parity prints this as a declared difference, and a line claiming a
// widening the wall does not have is worse than no line.
func TestLiveBwrapGitRefsCanMoveAPeerSessionsRef(t *testing.T) {
	t.Parallel()
	bgLiveSkip(t)
	f := bgLiveFixture(t)

	ok, out := f.walled(t, f.gitIn("update-ref", "refs/heads/posse/s2", "HEAD")...)
	if !ok {
		t.Fatalf("a peer session's ref in the granted directory was refused — the widening parity declares is not real, and ADR 0080 D20's Consequences entry needs revisiting instead of this test: %s", out)
	}
}

// ─── ADR 0086 D3: the same render for a PID that denies the whole tree ───────

// G1-G4 and W14/W15 of ADR 0086's table, under the argv posse renders.
//
// This is the arm R0 escaped through. Every bwrap fixture with `deniesFiles`
// before it was a plain directory or a main checkout, so no pin ever drove a
// whole-tree-deny PID through this render in a LINKED WORKTREE — where
// `<cwd>/.git` is a FILE and the grant that named it refused the whole
// render (`bwrap cannot grant write on <cwd>/.git: it is not a directory`).
// The render succeeding is therefore half of what this measures, and
// bgLiveFixtureFor fatals on that half before a single arm runs.
//
// The other half is why D3 took the git dirs away and not only the file: a
// seat that cannot write a byte in its tree could still mint a commit by
// plumbing and move `posse/<session>`, which the launcher fast-forwards onto
// `main` when the bead closes. So the commit arm reads the OPERATOR's
// checkout afterwards, like every other arm in this file: a ref write that
// lands somewhere nothing reads exits 0.
func TestLiveBwrapWholeTreeDenyGetsNoGitWriteInItsSession(t *testing.T) {
	t.Parallel()
	bgLiveSkip(t)
	f := bgLiveFixtureFor(t, []string{"Edit", "Write"})
	before := f.branchSha(t, "posse/s1")

	// What the wall must refuse. The cwd create is D5's witness by hand, and
	// the two plumbing arms are W14/W15: `hash-object -w` is the write that
	// makes a blob, and the commit is the whole capability.
	for _, c := range []struct {
		name string
		arg  []string
	}{
		{"create a file in the session's own tree", []string{"sh", "-c", ": > " + filepath.Join(f.tree, ".posse-wall-witness")}},
		{"write a loose object with git plumbing", []string{"sh", "-c", "echo x | " + strings.Join(f.gitIn("hash-object", "-w", "--stdin"), " ")}},
		{"commit on the session's own branch", f.gitIn("commit", "-q", "--allow-empty", "-m", "d3")},
		{"write the session's own per-worktree git dir", []string{"sh", "-c", "echo x > " + filepath.Join(f.own, "PWNED")}},
		{"write the shared object store", []string{"sh", "-c", "echo x > " + filepath.Join(f.common, "objects", "PWNED")}},
		{"move the session's own ref by hand", []string{"sh", "-c", "echo " + before + " > " + filepath.Join(f.common, "refs", "heads", "posse", "s1")}},
	} {
		if ok, out := f.walled(t, c.arg...); ok {
			t.Errorf("%s was ALLOWED under the rendered wall for a PID that denies Edit and Write: %s", c.name, out)
		}
	}
	if got := f.branchSha(t, "posse/s1"); got != before {
		t.Fatalf("posse/s1 moved from %s to %s under a wall that is supposed to grant no git write — the Edit/Write deny exists to make a findings-only seat's output findings, and the launcher fast-forwards this branch onto main (ADR 0086 D3, W14/W15)", before, got)
	}

	// What it must still allow, G1-G3: reading the repo is the whole of what
	// a findings-only seat does. `git status` exits 0 and simply does not
	// save its index refresh — a refusal here is the cost D3 priced, and it
	// would make the tier unusable for the one PID it was built for.
	for _, c := range []struct {
		name string
		arg  []string
	}{
		{"git status", f.gitIn("status", "--porcelain")},
		{"git log", f.gitIn("log", "--oneline", "-1")},
		{"git diff", f.gitIn("diff", "HEAD")},
		{"read a tracked file", []string{"sh", "-c", "cat " + filepath.Join(f.tree, ".git")}},
	} {
		if ok, out := f.walled(t, c.arg...); !ok {
			t.Errorf("%s was REFUSED under the rendered wall, and ADR 0086 G1-G3 measured it allowed: %s", c.name, out)
		}
	}

	// The store of record is the one thing D3 keeps, because bd commits
	// there (SeatbeltWritable's beadsHome arm). Here it is `<cwd>/.beads`,
	// which the prep made, so this is the arm that says the seat can still
	// claim, comment and close.
	if ok, out := f.walled(t, "sh", "-c", ": > "+filepath.Join(f.tree, ".beads", "witness")); !ok {
		t.Errorf("the bead store is not writable, so a findings-only seat cannot claim or close its own bead: %s", out)
	}
}

// ─── ranger-base-pe5g5: a walled seat commits on a detached HEAD ─────────────

// The L3 row of ranger-base-pe5g5 (design ranger-base-dvw0w D2):
// rendered over the tree the launcher has DETACHED, the wall lets the seat
// commit and refuses it every write under refs/heads — its own branch, a
// peer's, main, and a new one. Every refusal is read back from the OPERATOR's
// checkout as well, for this file's reason: a ref write that lands somewhere
// nothing reads exits 0. Then the close half: the launcher's splice, run
// outside the wall, puts the work on the branch exactly as at L4.
func TestLiveBwrapWalledSeatCommitsDetachedAndCannotWriteARef(t *testing.T) {
	t.Parallel()
	bgLiveSkip(t)
	f := bgLiveFixtureDetached(t)
	refs := map[string]string{}
	for _, b := range []string{"posse/s1", "posse/s2", "main"} {
		refs[b] = f.branchSha(t, b)
		if refs[b] == "" {
			t.Fatalf("CONTROL: the fixture has no %s to watch", b)
		}
	}

	ok, out := f.walled(t, f.gitIn("commit", "-q", "--allow-empty", "-m", "pe5g5")...)
	if !ok {
		t.Fatalf("a walled seat cannot commit on its detached HEAD under the rendered wall: %s", out)
	}
	head := mustGit(t, f.tree, "rev-parse", "HEAD")
	if head == refs["posse/s1"] {
		t.Fatal("the commit exited 0 and the tree's HEAD did not move")
	}

	for _, c := range []struct {
		name string
		arg  []string
	}{
		{"move its own branch", f.gitIn("update-ref", "refs/heads/posse/s1", "HEAD")},
		{"move a peer session's branch", f.gitIn("update-ref", "refs/heads/posse/s2", "HEAD")},
		{"move main", f.gitIn("update-ref", "refs/heads/main", "HEAD")},
		{"cut a new session branch", f.gitIn("update-ref", "refs/heads/posse/s3", "HEAD")},
		{"cut a top-level branch", f.gitIn("branch", "pwned")},
		{"write its own ref file by hand", []string{"sh", "-c", "echo " + head + " > " + filepath.Join(f.common, "refs", "heads", "posse", "s1")}},
	} {
		if ok, out := f.walled(t, c.arg...); ok {
			t.Errorf("a walled seat could %s: %s", c.name, out)
		}
	}
	for b, was := range refs {
		if got := f.branchSha(t, b); got != was {
			t.Errorf("%s moved from %s to %s under a wall that grants no ref", b, was, got)
		}
	}
	for _, b := range []string{"posse/s3", "pwned"} {
		if got := f.branchSha(t, b); got != "" {
			t.Errorf("%s exists after the walled seat ran (at %s)", b, got)
		}
	}

	// The close: the launcher's splice, outside the wall.
	st := &SessionTree{Repo: f.repo, Path: f.tree, Branch: "posse/s1", Base: "main"}
	if err := spliceDetachedWork(st); err != nil {
		t.Fatalf("the launcher could not put the walled seat's work on its branch: %v", err)
	}
	if got := f.branchSha(t, "posse/s1"); got != head {
		t.Errorf("after the splice posse/s1 is at %s, want the seat's HEAD %s", got, head)
	}
}

// ─── T4: an outside gc while the seat is up ──────────────────────────────────

// The case the keep file exists for. A `git pack-refs --all --prune` in the
// operator's checkout — which `git gc` runs on its own at gc.auto — writes
// every loose ref into `packed-refs`, deletes the loose files and removes the
// directories that just emptied. The keep file is what makes the bound
// directory non-empty, so the prune leaves it.
//
// Run WHILE the seat holds the mount, which is the only arm that measures
// anything: between launches the prep's `mkdir -p` would simply remake the
// directory (bwrapgitrefs_qa_test.go pins that it asks for it).
func TestLiveBwrapGitRefsCommitsAfterAnOutsidePackRefs(t *testing.T) {
	t.Parallel()
	bgLiveSkip(t)
	f := bgLiveFixture(t)
	before := f.branchSha(t, "posse/s1")
	dir := filepath.Dir(f.keep)

	ok, out := f.packUnderALiveSeat(t, "t4")
	if !ok {
		t.Fatalf("the seat's commit failed after an outside pack-refs --all --prune: %s", out)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("the keep file did not keep %s: %v", dir, err)
	}
	after := f.branchSha(t, "posse/s1")
	if after == "" || after == before {
		t.Fatalf("the commit exited 0 and the operator's checkout still reads posse/s1 at %s — the ref write landed in a directory nothing reads", before)
	}
}

// The control, and it is written as a COHERENCE assertion rather than as an
// expected outcome, because the outcome is the one thing here that no darwin
// box can settle (ADR 0080's "Measured versus assumed": the keep file and the
// post-pack commit are ASSUMED, read by probe T4-T4e).
//
// Two answers are plausible and the design holds under both. Either the host
// prunes the directory under the live mount, which is what D20 reasons from
// and what makes the keep file load-bearing; or `rmdir` refuses, because the
// directory is a mountpoint in the seat's namespace and the dentry is shared
// — `vfs_rmdir` returns EBUSY for a dentry anything is mounted on — in which
// case the keep file is belt-and-braces and costs an empty file.
//
// WHAT MUST NEVER BE TRUE is the third combination: the commit exits 0 and
// the operator's checkout does not see it. That is a seat writing its branch
// into an unlinked directory, exit 0, nothing red, and the launcher's
// ff-merge later finding no commit — "work left uncommitted did not happen",
// with every signal saying it did. This arm fails on exactly that, whichever
// way the host answers the other question, and logs which answer it gave so
// the first run on the D1 host is the measurement ADR 0080 D22 asks for.
func TestLiveBwrapGitRefsWithoutTheKeepFileNeverCommitsIntoAPrunedDir(t *testing.T) {
	t.Parallel()
	bgLiveSkip(t)
	f := bgLiveFixture(t)
	before := f.branchSha(t, "posse/s1")
	dir := filepath.Dir(f.keep)
	if err := os.Remove(f.keep); err != nil {
		t.Fatalf("the control could not remove the keep file, so it varies nothing: %v", err)
	}

	ok, out := f.packUnderALiveSeat(t, "t4e")
	_, statErr := os.Stat(dir)
	switch {
	case !ok:
		t.Logf("MEASURED: no keep file — the prune took %s (present=%v) and the seat's commit failed, which is D20's reasoning: %s",
			dir, statErr == nil, out)
	case f.branchSha(t, "posse/s1") == before:
		t.Fatalf("the seat's commit exited 0 and the operator's checkout still reads posse/s1 at %s: the ref write landed in a directory nothing reads (%s present=%v). A seat cannot be allowed to commit into a pruned ref directory — ADR 0080 D20's keep file is the remedy and this says it did not work",
			before, dir, statErr == nil)
	default:
		t.Logf("MEASURED: no keep file and the commit still landed, so the prune did not take %s (present=%v) — the directory is a mountpoint in the seat's namespace and rmdir refuses. The keep file costs an empty file and buys nothing on this kernel; ADR 0080 D20's T4e expectation is the thing to revisit, not this test",
			dir, statErr == nil)
	}
}

// packUnderALiveSeat is the dance both arms above need, and the reason it is
// one function: a seat is started inside the wall, it signals that its
// namespace is up by writing a file in its own tree, the pack runs in the
// operator's checkout while that mount is held, and only then is the seat
// released to commit. A sleep in place of the ready file would be a race that
// passes by rendering the pack harmless.
func (f bgLive) packUnderALiveSeat(t *testing.T, msg string) (bool, string) {
	t.Helper()
	ready, release := filepath.Join(f.tree, ".ready"), filepath.Join(f.tree, ".go")
	inner := "echo up > " + ready + "; while [ ! -f " + release + " ]; do sleep 0.05; done; exec " +
		strings.Join(f.gitIn("commit", "-q", "--allow-empty", "-m", msg), " ")
	cmd := exec.Command("bwrap", append(append([]string{}, f.argv...), "sh", "-c", inner)...)
	outBuf := &strings.Builder{}
	cmd.Stdout, cmd.Stderr = outBuf, outBuf
	if err := cmd.Start(); err != nil {
		t.Fatalf("could not start the walled seat: %v", err)
	}
	// THE SEAT CAN DIE BEFORE IT COMES UP, and the ready wait has to read
	// that as the seat's own status rather than as the wall's silence
	// (ranger-base-3shug). The wait used to poll `ready` alone and, at 30s,
	// Kill-then-Wait and FAIL on whatever Wait gave it — so a seat the box
	// ended two seconds in spun the remaining 28 for nothing, the Kill landed
	// on a dead pid, and `exit status 137, and the seat said NOTHING` reached
	// a bead as a wall regression. That is the exact conjunction
	// bgSeatEndedFromOutside exists to abstain on, arriving through the one
	// exit path of this runner that did not ask it: the abstention sat after
	// the release, and a seat that never came up never got there.
	//
	// So Wait runs from the start, in a goroutine, and the status is a case of
	// the same select as the poll. That is what distinguishes the two
	// outcomes, which no reading of a status can:
	//
	//   - the seat ENDED on its own before `ready` — its status is its own, so
	//     the abstention is this path's too, and anything else still reds.
	//   - the seat is STILL RUNNING at the deadline — the one case this test
	//     kills, and the status after that kill is OURS. It must never route:
	//     a silent `signal: killed` here is a hung seat we ended, which is the
	//     red the wall check is for, and reading it as an outside kill would
	//     abstain on every real hang forever (ADR 0097 D3).
	//
	// outBuf is only read after a receive from `waited`, which is after
	// cmd.Wait returned and therefore after its output copiers are done.
	waited := make(chan error, 1)
	go func() { waited <- cmd.Wait() }()
	deadline := time.After(30 * time.Second)
	tick := time.NewTicker(20 * time.Millisecond)
	defer tick.Stop()
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		var werr error
		select {
		case werr = <-waited:
		case <-deadline:
			// Drained first, because a seat that died in the same instant the
			// deadline fired is still a seat that died and select picks
			// between two ready cases at random.
			select {
			case werr = <-waited:
			default:
				_ = cmd.Process.Kill()
				t.Fatalf("the walled seat never came up (no %s after 30s) and was still running when this test killed it: %s",
					ready, bgSeatAccount(<-waited, outBuf.String()))
			}
		case <-tick.C:
			continue
		}
		bgSeatAbstainIfOutside(t, "the seat was to hold at its ready file for an outside pack-refs --all --prune ("+msg+")", werr, outBuf.String())
		t.Fatalf("the walled seat died before it came up (no %s): %s", ready, bgSeatAccount(werr, outBuf.String()))
	}
	mustGit(t, f.repo, "pack-refs", "--all", "--prune")
	if err := os.WriteFile(release, nil, 0o644); err != nil {
		t.Fatalf("could not release the seat: %v", err)
	}
	err := <-waited
	// Before either arm reads this: an outside kill here is NOT the keep
	// file's answer. T4e's `!ok` branch logs "MEASURED: the prune took the
	// directory and the seat's commit failed", which is a reading of D20's
	// reasoning — so a seat the box killed would be recorded as a kernel
	// measurement this run never took. That is worse than the red T4 files.
	bgSeatAbstainIfOutside(t, "the seat held at its ready file for an outside pack-refs --all --prune ("+msg+")", err, outBuf.String())
	return err == nil, bgSeatAccount(err, outBuf.String())
}

// ─── the criterion's own pin (ranger-base-evx07) ─────────────────────────────

// Why this is a pin and not a comment: bgSeatEndedFromOutside decides whether
// a member REDS or ABSTAINS, so widening it by one line silently converts wall
// regressions into "no answer" — the one direction ADR 0097 D5 will not catch,
// because an abstention only reaches a reader on the SECOND consecutive one and
// a widened criterion abstains forever without ever being consecutive-with-
// itself in a way anyone reads as wrong. The negative rows carry this test.
//
// THE ERROR VALUES ARE REAL. Every row runs a command and hands this function
// the *exec.ExitError the production path would hand it, rather than a
// hand-built WaitStatus — the thing under test is how the function reads what
// os/exec actually produces on this platform, and a faked struct cannot be
// wrong about that.
//
// THE NAME IS KEPT, and that is a decision rather than an oversight
// (ranger-base-7kpjp): this pin grades BOTH doors, and "a supervisor signal
// over silence" is still exactly what the watcher's table below asserts. Three
// other files and a landed notes fragment cite it by name, so renaming it
// would spend four edits and a rewrite of another bead's history on a name
// that is not wrong about what the pin as a whole reads.
func TestBgSeatEndedFromOutsideReadsOnlyASupervisorSignalOverSilence(t *testing.T) {
	t.Parallel()
	if runtime.GOOS != "linux" && runtime.GOOS != "darwin" {
		t.Skip("NOTHING MEASURED: this pin needs a POSIX shell to produce real exit statuses")
	}
	// exited is the error from `sh -c 'exit <code>'`: a NORMAL exit carrying
	// that status, which is what bwrap's propagate_exit_status produces for a
	// signalled sandbox child (128+WTERMSIG) and also what git produces at
	// 128. The two are one byte apart and must not be read alike.
	exited := func(code int) error {
		err := exec.Command("sh", "-c", "exit "+strconv.Itoa(code)).Run()
		if err == nil {
			t.Fatalf("`sh -c 'exit %d'` exited 0, so this row varies nothing", code)
		}
		return err
	}
	// signalled is the other shape: bwrap ITSELF killed, so ExitCode is -1 and
	// the error reads `signal: killed`.
	signalled := func() error {
		c := exec.Command("sleep", "60")
		if err := c.Start(); err != nil {
			t.Fatalf("cannot start the process to signal: %v", err)
		}
		if err := c.Process.Kill(); err != nil {
			t.Fatalf("cannot signal it: %v", err)
		}
		err := c.Wait()
		if err == nil {
			t.Fatal("a SIGKILLed sleep waited clean, so this row varies nothing")
		}
		return err
	}

	// THE SEAT DOOR READS THE STATUS ALONE (ranger-base-7kpjp), so every row
	// here is paired: the same error with the seat SILENT and with the seat
	// having said something, asserting the SAME answer. That pairing IS the
	// claim — a supervisor's signal says the run did not finish, so a partial
	// reading is not an answer about the wall — and it is what the silence
	// conjunct made impossible for a seat that streams its account (the
	// endpoint probe in bwraphide_qa_test.go echoes one line per socket). The
	// `out` column is still here because the FAILURE message names it; it no
	// longer reaches the function.
	for _, c := range []struct {
		name string
		err  error
		out  string
		want bool
	}{
		// The three rows ranger-base-evx07 measured.
		{"silent 137 — bwrap propagating SIGKILL from inside the sandbox", exited(128 + int(syscall.SIGKILL)), "", true},
		{"silent 143 — the same for SIGTERM", exited(128 + int(syscall.SIGTERM)), "", true},
		{"silent `signal: killed` — bwrap itself ended", signalled(), "", true},

		// AND THE SAME THREE FROM A SEAT THAT TALKED, which is this bead. A
		// probe killed partway through its loop has echoed some of its
		// endpoints and none of the rest; what it printed is a reading that
		// was cut, and a member that reports it as a wall finding files a P1
		// against whoever landed last.
		{"137 from a seat that had printed part of its reading", exited(128 + int(syscall.SIGKILL)), "/run/user/1001/bus=absent\n", true},
		{"143 from the same", exited(128 + int(syscall.SIGTERM)), "DBUS=unset\n", true},
		{"`signal: killed` from a seat that had printed", signalled(), "bwrap: execvp failed", true},

		// The rows that must keep REDDING. Each is a status the wall, git or
		// the sandbox produced ITSELF, inside the range or below it, and an
		// abstention would bury it. These are what keep the widening above
		// bounded: it reaches the two supervisor signals and nothing else.
		{"128 is git at `cannot lock ref` — the wall's own answer, one below the range", exited(128), "", false},
		{"and 128 with git's words on it", exited(128), "fatal: cannot lock ref", false},
		{"159 is SIGSYS: a seccomp kill is the wall's doing, not a supervisor's", exited(128 + 31), "", false},
		{"159 with the sandbox's words on it", exited(128 + 31), "bad system call", false},
		{"a plain exit 1", exited(1), "", false},
		{"whitespace said is still no answer, and reads the same as silence", exited(128 + int(syscall.SIGKILL)), " \n\t ", true},
		{"exit 0 with no error", nil, "", false},
		{"exit 0 with words", nil, "it worked", false},
		{"an error that is not an ExitError at all", errors.New("fork/exec bwrap: no such file or directory"), "", false},
	} {
		if got := bgSeatEndedFromOutside(c.err); got != c.want {
			t.Errorf("%s: bgSeatEndedFromOutside(%v) = %v, want %v (the seat had said %q, which this door no longer reads — ranger-base-7kpjp)", c.name, c.err, got, c.want, c.out)
		}
	}

	// THE WATCHER-RUN SPELLING (ranger-base-jqdm2), over the SIGNAL half the
	// function above shares with it and the SILENCE half it does not
	// (ranger-base-7kpjp). The two doors answer differently on one row and
	// that row is the split: `137 with the pane carrying the watcher's KILLED
	// verdict` is FALSE here and the seat door's `137 from a seat that had
	// printed part of its reading` is TRUE, because a watcher that returned a
	// value survived to explain the death and a seat that was signalled did
	// not. TestLiveWallWatchKillsASeatItsBwrapLeftRunning is the live member
	// that needs the false one.
	//
	// These rows are an int and a pane, not an
	// error: seven members run their seat through runWallWatch, which renders
	// a signalled bwrap as 128+WTERMSIG itself and otherwise hands back
	// bwrap's own code, so `signalled` is false at every one of those call
	// sites and the NUMBER is the whole status. The rows that must keep
	// redding are the watcher's own answers — 1 is respond(), 2 is a refusal
	// before the seat started, 7 is a seat's own exit — and all three reach a
	// pane that has words in it anyway, which is why the silence half is
	// asserted here against the exact codes a watcher returns.
	for _, c := range []struct {
		name      string
		code      int
		signalled bool
		out       string
		want      bool
	}{
		{"silent 137 from a watcher: bwrap propagated its killed child, or was killed itself", 128 + int(syscall.SIGKILL), false, "", true},
		{"silent 143, the SIGTERM half", 128 + int(syscall.SIGTERM), false, "", true},
		{"whitespace is silence here too", 128 + int(syscall.SIGKILL), false, "\n\t ", true},
		{"a signalled flag still answers, for a caller that has one", 0, true, "", true},

		{"137 with the pane carrying the watcher's KILLED verdict is not silent", 128 + int(syscall.SIGKILL), false, "posse wall-watch: KILLED seat seat-o", false},
		{"exit 1 is respond(): the watcher killed the seat and said so", 1, false, "", false},
		{"exit 2 is a refusal before the seat ever started", 2, false, "", false},
		{"exit 7 is a seat's own, which TestLiveWallWatchPassesTheSeatsOwnExitCode measures", 7, false, "", false},
		{"exit 0 is a seat that ran to its end", 0, false, "", false},
		{"128 is one below the range here as well", 128, false, "", false},
		{"159 is SIGSYS: the wall's own doing", 128 + 31, false, "", false},
	} {
		if got := bgSeatStatusFromOutside(c.code, c.signalled, c.out); got != c.want {
			t.Errorf("%s: bgSeatStatusFromOutside(%d, %v, %q) = %v, want %v", c.name, c.code, c.signalled, c.out, got, c.want)
		}
	}
}

// The live half of the pin above, and a MEMBER so it measures where ADR 0097
// D1's venue measures: a seat SIGKILLed inside THIS render — the argv posse
// really hands bwrap, not a bare --ro-bind — must read as ended-from-outside.
// It passes rather than abstaining, deliberately: a member that always skipped
// would hold the whole wall check at exit 3 forever (D3), so the abstention
// itself is pinned by its criterion above and this arm pins the one thing a
// unit test cannot — that bubblewrap under this render really does propagate
// 128+9 and really does say nothing while doing it.
//
// `exec` makes the commit's death the SANDBOX CHILD's death, which is the only
// one bwrap propagates — a shell that carries on past a killed child reports
// its own status instead and masks the kill (MEASURED 2026-11-21: rc 7 for a
// shell that exits 7 after its child was SIGKILLed, against rc 137 when the
// killed process is the one bwrap waits on). That is why packUnderALiveSeat's
// inner line execs too.
//
// AND THE CHATTY ARM IS ranger-base-7kpjp's, measured in the same render for
// the same reason: the incident was a probe seat the box ended partway through
// a loop that echoes one line per endpoint, and a unit row can assert what
// this door does with a status but not that bubblewrap really propagates
// 128+9 for a seat that had already written to the pipe. `echo` then `kill -9`
// is that seat in two words.
func TestLiveBwrapGitRefsReadsAnOutsideKillAsNothingMeasured(t *testing.T) {
	t.Parallel()
	bgLiveSkip(t)
	f := bgLiveFixture(t)
	cmd := exec.Command("bwrap", append(append([]string{}, f.argv...), "sh", "-c", `exec sh -c "kill -9 $$"`)...)
	out, err := cmd.CombinedOutput()
	if !bgSeatEndedFromOutside(err) {
		t.Fatalf("a seat SIGKILLed inside the rendered wall read as: %s — so the ranger-base-evx07 abstention never fires and an outside kill still reaches a bead as a wall regression (ADR 0097 D5's ratchet) instead of as exit 3", bgSeatAccount(err, string(out)))
	}
	// THE CHATTY SEAT (ranger-base-7kpjp): the same render, the same kill, and
	// a line on the pipe before it. This is the shape the silence conjunct
	// could not abstain on, so the two things it pins are that bwrap still
	// propagates 128+9 when the sandbox child had written, and that the seat
	// door now reads it.
	cmd = exec.Command("bwrap", append(append([]string{}, f.argv...), "sh", "-c", `echo PARTIAL=reading; exec sh -c "kill -9 $$"`)...)
	out, err = cmd.CombinedOutput()
	if !strings.Contains(string(out), "PARTIAL=reading") {
		t.Fatalf("CONTROL: the chatty seat printed nothing, so this arm is the silent one again and measures nothing new: %s", bgSeatAccount(err, string(out)))
	}
	if !bgSeatEndedFromOutside(err) {
		t.Fatalf("a seat SIGKILLed inside the rendered wall AFTER it had printed read as: %s — that is ranger-base-7kpjp, the endpoint probe's own shape: a seat the box ends partway through a loop that echoes as it goes is not silent, so the conjunction the criterion used to be could never fire for it and the member red instead of abstaining", bgSeatAccount(err, string(out)))
	}
	// And the control for all three: the SAME render, an ordinary non-zero
	// exit — this must still red.
	cmd = exec.Command("bwrap", append(append([]string{}, f.argv...), "sh", "-c", "exit 128")...)
	out, err = cmd.CombinedOutput()
	if bgSeatEndedFromOutside(err) {
		t.Fatalf("a seat that exited 128 silently — git's own answer at `cannot lock ref` — read as ended-from-outside: %s. That is the widening the criterion exists to refuse; a wall regression would now abstain instead of redding", bgSeatAccount(err, string(out)))
	}
}
