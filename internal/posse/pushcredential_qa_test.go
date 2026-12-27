//go:build posse_arm2

package posse

// THE PUSH READS WHAT IT CARRIES (ranger-base-i4c9y). The landing gate
// (credentialland_qa_test.go) reads every commit a LANDING puts on main;
// these pin the pre-push judge that reads every commit a PUSH carries, for
// every caller the deny rules let through — the operator first.
//
// Two layers, because they fail in different ways: RunGatesPushScan against
// real repositories and a real bare remote (what a range IS), and the
// rendered PrePushHook run as git runs it with a stub `posse` (that the ref
// list reaches the judge whole, and that the judge's three answers are read
// the way its doc says). The stub is what keeps the hook arm from needing a
// built binary; the judge arm is the real code.
//
// Plants come from credLandPlants (credentialland_qa_test.go), assembled
// from pieces so this file's own source matches no shape — the push that
// carries this file would otherwise be refused by the gate it pins.

import (
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// pushScanRepo is a repo whose main is already on a bare `origin`, with the
// tracking ref git's own push leaves behind.
func pushScanRepo(t *testing.T) (repo, bare string) {
	t.Helper()
	repo = wtRepo(t)
	bare = gitTempDir(t)
	mustGit(t, bare, "init", "-q", "--bare", ".")
	mustGit(t, repo, "remote", "add", "origin", bare)
	mustGit(t, repo, "push", "-q", "origin", "main")
	return repo, bare
}

func pushScanRev(t *testing.T, repo, rev string) string {
	t.Helper()
	return strings.TrimSpace(mustGit(t, repo, "rev-parse", rev))
}

const pushScanZero = "0000000000000000000000000000000000000000"

// pushScanOverrideOffer is the tail of the sentence that tells a reader to
// push again with the override on the line. Spelled here once because arm 13
// asserts it on the refusal the override lifts and asserts its ABSENCE on the
// one it does not (ranger-base-t3fgx) — two assertions over one phrase, which
// drift apart the moment there are two spellings of it.
const pushScanOverrideOffer = PushCredentialOverrideEnv + "=<bead-id> on the line"

func pushScan(t *testing.T, repo, remote, override, stdin string) (refused bool, out, errOut string) {
	t.Helper()
	var o, e bytes.Buffer
	refused = RunGatesPushScan(repo, remote, override, strings.NewReader(stdin), &o, &e)
	return refused, o.String(), e.String()
}

// 1. THE OPERATOR'S OWN COMMIT, the bead's subject: a credential-shaped line
// committed on main and not yet on the remote is refused at the push, by
// shape, file, line and commit, and the value is never printed.
func TestQAPushScanRefusesACredentialInThePushedRange(t *testing.T) {
	t.Parallel()
	repo, _ := pushScanRepo(t)
	old := pushScanRev(t, repo, "main")
	commitIn(t, repo, "conf/app.env", "a\n"+credLandLine()+"\n", "operator: config")
	tip := pushScanRev(t, repo, "main")

	refused, out, _ := pushScan(t, repo, "origin", "",
		"refs/heads/main "+tip+" refs/heads/main "+old+"\n")
	if !refused {
		t.Fatalf("a push carrying %q passed the judge; out=%q", "an assigned secret", out)
	}
	for _, want := range []string{"an assigned secret", "conf/app.env:2", shortSHA(tip), PushCredentialOverrideEnv} {
		if !strings.Contains(out, want) {
			t.Errorf("refusal does not name %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, credLandValue) {
		t.Errorf("the refusal printed the value it suspects is a credential:\n%s", out)
	}
}

// 2. THE RANGE AND NEVER THE TREE. The same line, already on the remote, is
// not this push's to answer for: a clean commit on top passes even though
// the tree it points at still holds the shape. A whole-tree scan would
// refuse every push of this repo forever (107 lines in 30 files, MEASURED by
// ranger-base-ydtaz).
func TestQAPushScanDoesNotReJudgeWhatTheRemoteAlreadyHolds(t *testing.T) {
	t.Parallel()
	repo, _ := pushScanRepo(t)
	commitIn(t, repo, "conf/app.env", credLandLine()+"\n", "fixture")
	mustGit(t, repo, "push", "-q", "origin", "main")
	old := pushScanRev(t, repo, "main")
	commitIn(t, repo, "README.md", "seed\nmore\n", "ordinary work")
	tip := pushScanRev(t, repo, "main")

	if refused, out, _ := pushScan(t, repo, "origin", "",
		"refs/heads/main "+tip+" refs/heads/main "+old+"\n"); refused {
		t.Fatalf("a clean push was refused over a line the remote already has:\n%s", out)
	}
}

// 3. A NEW BRANCH reads only the commits no ref the destination advertises
// reaches — git sends an all-zero remote sha, and the empty tree is never the
// base. The shape in main's (already pushed) history passes; the shape the
// branch itself adds does not.
func TestQAPushScanNewBranchReadsOnlyCommitsTheRemoteLacks(t *testing.T) {
	t.Parallel()
	repo, _ := pushScanRepo(t)
	commitIn(t, repo, "fixture.txt", credLandLine()+"\n", "fixture on main")
	mustGit(t, repo, "push", "-q", "origin", "main")

	mustGit(t, repo, "checkout", "-q", "-b", "topic")
	commitIn(t, repo, "notes.md", "plain\n", "topic: clean")
	clean := pushScanRev(t, repo, "topic")
	if refused, out, _ := pushScan(t, repo, "origin", "",
		"refs/heads/topic "+clean+" refs/heads/topic "+pushScanZero+"\n"); refused {
		t.Fatalf("a new branch was refused over main's already-pushed history:\n%s", out)
	}

	commitIn(t, repo, "deploy.txt", credLandPlants()["a GitHub token"]+"\n", "topic: token")
	dirty := pushScanRev(t, repo, "topic")
	refused, out, _ := pushScan(t, repo, "origin", "",
		"refs/heads/topic "+dirty+" refs/heads/topic "+pushScanZero+"\n")
	if !refused || !strings.Contains(out, "a GitHub token") || !strings.Contains(out, "deploy.txt:1") {
		t.Fatalf("a new branch adding a token was not refused by name: refused=%v\n%s", refused, out)
	}
}

// 4. A COMMIT ADDED AND THEN TAKEN BACK OUT is still pushed — a push carries
// commits, not a net tree (ranger-base-b2hcd's lesson, at this gate).
func TestQAPushScanReadsEveryCommitAndNotTheNetDiff(t *testing.T) {
	t.Parallel()
	repo, _ := pushScanRepo(t)
	old := pushScanRev(t, repo, "main")
	commitIn(t, repo, "conf/app.env", credLandLine()+"\n", "oops")
	carrier := pushScanRev(t, repo, "main")
	commitIn(t, repo, "conf/app.env", "redacted\n", "take it back out")
	tip := pushScanRev(t, repo, "main")

	refused, out, _ := pushScan(t, repo, "origin", "",
		"refs/heads/main "+tip+" refs/heads/main "+old+"\n")
	if !refused || !strings.Contains(out, shortSHA(carrier)) {
		t.Fatalf("the carrying commit was pushed unread under a clean net diff: refused=%v\n%s", refused, out)
	}
}

// 5. A DELETE carries no content and passes; so does a push to a URL with no
// named remote over commits that some remote already holds.
func TestQAPushScanDeleteAndURLPush(t *testing.T) {
	t.Parallel()
	repo, bare := pushScanRepo(t)
	if refused, out, _ := pushScan(t, repo, "origin", "",
		"(delete) "+pushScanZero+" refs/heads/gone "+pushScanRev(t, repo, "main")+"\n"); refused {
		t.Fatalf("a delete was refused:\n%s", out)
	}
	commitIn(t, repo, "fixture.txt", credLandLine()+"\n", "fixture")
	mustGit(t, repo, "push", "-q", "origin", "main")
	tip := pushScanRev(t, repo, "main")
	// $1 is the URL itself, and it is listed at that URL, which holds the
	// fixture (ranger-base-fejz6).
	if refused, out, _ := pushScan(t, repo, bare, "",
		"refs/heads/main "+tip+" refs/heads/mirror "+pushScanZero+"\n"); refused {
		t.Fatalf("a URL push of already-public commits was refused:\n%s", out)
	}
}

// 6. THE OVERRIDE IS LOUD AND NAMES A BEAD. A bead id passes the hit, says so
// on stderr and appends the pass to the common dir's log; anything else
// passes nothing.
func TestQAPushScanOverrideNeedsABeadIDAndIsLogged(t *testing.T) {
	t.Parallel()
	repo, _ := pushScanRepo(t)
	old := pushScanRev(t, repo, "main")
	commitIn(t, repo, "x_test.go", "// "+credLandLine()+"\n", "fixture")
	tip := pushScanRev(t, repo, "main")
	line := "refs/heads/main " + tip + " refs/heads/main " + old + "\n"

	if refused, out, _ := pushScan(t, repo, "origin", "yes please", line); !refused {
		t.Fatalf("a non-bead override passed the hit:\n%s", out)
	}
	refused, out, errOut := pushScan(t, repo, "origin", "ranger-base-abc12", line)
	if refused || out != "" {
		t.Fatalf("a bead-id override did not pass: refused=%v out=%q", refused, out)
	}
	if !strings.Contains(errOut, "PASSED") || !strings.Contains(errOut, "ranger-base-abc12") {
		t.Errorf("the pass was not said on stderr: %q", errOut)
	}
	logged, err := os.ReadFile(filepath.Join(repo, ".git", pushOverrideLog))
	if err != nil {
		t.Fatalf("the pass was not logged: %v", err)
	}
	if !strings.Contains(string(logged), "ranger-base-abc12") || !strings.Contains(string(logged), "x_test.go:1") {
		t.Errorf("the log line does not name the bead and the place: %q", logged)
	}
	if strings.Contains(string(logged)+errOut, credLandValue) {
		t.Errorf("the override's notice or log carries the value")
	}
}

// 7. NO REF LIST IS NOT A CLEAN ONE, and an unreadable one is refused.
func TestQAPushScanEmptyStdinIsSaidAndMalformedIsRefused(t *testing.T) {
	t.Parallel()
	repo, _ := pushScanRepo(t)
	refused, out, errOut := pushScan(t, repo, "origin", "", "")
	if refused || out != "" || !strings.Contains(errOut, "SKIPPED") {
		t.Fatalf("empty stdin: refused=%v out=%q err=%q — want a pass that SAYS it read nothing", refused, out, errOut)
	}
	if refused, _, _ := pushScan(t, repo, "origin", "", "refs/heads/main abc\n"); !refused {
		t.Fatal("a ref line that is not git's four fields was read as clean")
	}
	// A remote sha this box has never seen (a force push over unfetched
	// work) falls back to the tracking-ref exclusion instead of failing.
	commitIn(t, repo, "a.txt", "fine\n", "fine")
	tip := pushScanRev(t, repo, "main")
	if refused, out, _ := pushScan(t, repo, "origin", "",
		"refs/heads/main "+tip+" refs/heads/main "+strings.Repeat("ab", 20)+"\n"); refused {
		t.Fatalf("an unknown remote sha refused a clean push:\n%s", out)
	}
}

// pushHookRun runs the rendered PrePushHook as git does — `$1` the remote,
// `$2` its URL, the ref list on stdin — with env on top of a PATH that holds
// stubDir (if any) and the system tools outside every gates dir.
func pushHookRun(t *testing.T, stubDir, stdin string, env ...string) (code int, stderr string) {
	t.Helper()
	dir := t.TempDir()
	hook := filepath.Join(dir, "pre-push")
	if err := WriteExecutable(hook, []byte(PrePushHook), 0o755); err != nil {
		t.Fatal(err)
	}
	// No stub means no posse at all: the box's own posse may sit on the
	// system PATH, so that arm gets an EMPTY dir as its whole PATH — the
	// hook's not-refusing path needs nothing but sh builtins.
	path := t.TempDir()
	if stubDir != "" {
		path = stubDir + ":" + PathOutsideGates("")
	}
	cmd := exec.Command("/bin/sh", hook, "origin", "https://example.invalid/r.git")
	cmd.Dir = dir
	cmd.Env = append([]string{"PATH=" + path, "HOME=" + dir}, env...)
	cmd.Stdin = strings.NewReader(stdin)
	var e bytes.Buffer
	cmd.Stderr = &e
	err := cmd.Run()
	if ee, ok := err.(*exec.ExitError); ok {
		return ee.ExitCode(), e.String()
	} else if err != nil {
		t.Fatal(err)
	}
	return 0, e.String()
}

// pushHookStub plants a `posse` that records its argv and stdin and answers
// with the given stdout and exit code.
func pushHookStub(t *testing.T, stdout string, rc int) (dir, argvFile, stdinFile string) {
	t.Helper()
	dir = t.TempDir()
	argvFile, stdinFile = filepath.Join(dir, "argv"), filepath.Join(dir, "stdin")
	body := "#!/bin/sh\nprintf '%s\\n' \"$@\" > " + shellQuote(argvFile) +
		"\ncat > " + shellQuote(stdinFile) + "\n"
	if stdout != "" {
		body += "printf '%s\\n' " + shellQuote(stdout) + "\n"
	}
	body += fmt.Sprintf("exit %d\n", rc)
	if err := WriteExecutable(filepath.Join(dir, "posse"), []byte(body), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir, argvFile, stdinFile
}

const pushHookRefs = "refs/heads/main 1111111111111111111111111111111111111111 refs/heads/main 2222222222222222222222222222222222222222\n" +
	"refs/heads/t 3333333333333333333333333333333333333333 refs/heads/t 0000000000000000000000000000000000000000\n"

// 8. THE HOOK HANDS THE OPERATOR'S PUSH TO THE JUDGE. No RHQ_TOOLS_DENY (an
// operator shell): the hook used to exit 0 on its first line without reading
// stdin. Now the judge gets the whole ref list and $1, and its refusal is
// the push's.
func TestQAPrePushHookHandsEveryUndeniedPushToTheJudge(t *testing.T) {
	t.Parallel()
	stub, argv, in := pushHookStub(t, "refused by posse gate: git push — stub", 1)
	code, stderr := pushHookRun(t, stub, pushHookRefs)
	if code != 1 || !strings.Contains(stderr, "stub") {
		t.Fatalf("the judge's refusal was not the push's: exit %d, stderr %q", code, stderr)
	}
	gotIn, _ := os.ReadFile(in)
	if string(gotIn) != pushHookRefs {
		t.Errorf("the judge did not receive the whole ref list:\n got %q\nwant %q", gotIn, pushHookRefs)
	}
	gotArgv, _ := os.ReadFile(argv)
	if string(gotArgv) != "gates\npush-scan\norigin\n" {
		t.Errorf("the judge's argv = %q, want gates push-scan origin", gotArgv)
	}
}

// 9. THE JUDGE'S OTHER TWO ANSWERS: clean passes silently; nonzero with
// nothing on stdout is "could not look", said and passed (ADR 0068) — as is
// no posse on PATH at all.
func TestQAPrePushHookReadsCleanAndCouldNotLook(t *testing.T) {
	t.Parallel()
	stub, _, _ := pushHookStub(t, "", 0)
	if code, stderr := pushHookRun(t, stub, pushHookRefs); code != 0 || stderr != "" {
		t.Errorf("a clean judge: exit %d, stderr %q — want 0 and silence", code, stderr)
	}
	stub, _, _ = pushHookStub(t, "", 3)
	if code, stderr := pushHookRun(t, stub, pushHookRefs); code != 0 || !strings.Contains(stderr, "SKIPPED") {
		t.Errorf("a judge that could not look: exit %d, stderr %q — want 0 and SKIPPED said", code, stderr)
	}
	if code, stderr := pushHookRun(t, "", pushHookRefs); code != 0 || !strings.Contains(stderr, "no posse on PATH") {
		t.Errorf("no posse on PATH: exit %d, stderr %q — want 0 and SKIPPED said", code, stderr)
	}
}

// 10. THE DENY STAYS FIRST. A persona whose PID denies the verb is refused
// by the rule before any scan runs — the judge is never asked.
func TestQAPrePushHookDenyRefusesBeforeTheJudge(t *testing.T) {
	t.Parallel()
	stub, argv, _ := pushHookStub(t, "", 0)
	code, stderr := pushHookRun(t, stub, pushHookRefs, "RHQ_TOOLS_DENY=Bash(git push:*)", "RHQ_PERSONA=probe")
	if code != 1 || !strings.Contains(stderr, "deny: Bash(git push:*)") {
		t.Fatalf("a denied push: exit %d, stderr %q", code, stderr)
	}
	if _, err := os.Stat(argv); err == nil {
		t.Error("the judge ran for a push the deny rule had already refused")
	}
	// And a deny list that does not name push falls through to the judge.
	stub, argv, _ = pushHookStub(t, "", 0)
	if code, _ := pushHookRun(t, stub, pushHookRefs, "RHQ_TOOLS_DENY=Bash(rm:*)"); code != 0 {
		t.Fatalf("an undenied persona push: exit %d", code)
	}
	if _, err := os.Stat(argv); err != nil {
		t.Error("the judge never ran for a persona whose PID allows the push (the push delegate's case)")
	}
}

// 11. END TO END THROUGH GIT: a real `git push` to a bare remote through the
// installed hook hands the stub exactly the ref list git writes, and that
// list, fed to the real judge, refuses the planted commit.
func TestQAPushScanEndToEndThroughGitPush(t *testing.T) {
	t.Parallel()
	repo, bare := pushScanRepo(t)
	if _, err := InstallPrePushHook(repo); err != nil {
		t.Fatal(err)
	}
	commitIn(t, repo, "conf/app.env", credLandLine()+"\n", "operator: config")
	stub, _, in := pushHookStub(t, "", 0)
	cmd := exec.Command("git", "-C", repo, "push", "-q", "origin", "main")
	cmd.Env = append(os.Environ(), "PATH="+stub+":"+PathOutsideGates(""))
	cmd.Env = filterEnv(cmd.Env, "RHQ_TOOLS_DENY")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git push through the hook with a clean stub: %v\n%s", err, b)
	}
	refs, err := os.ReadFile(in)
	if err != nil || len(refs) == 0 {
		t.Fatalf("git's ref list never reached the judge: %v", err)
	}
	// The push went through with the stub; roll the remote back so the
	// recorded list describes a push still to be made, then judge it.
	f := strings.Fields(string(refs))
	if len(f) != 4 {
		t.Fatalf("git wrote %q, not one four-field line", refs)
	}
	refused, out, _ := pushScan(t, repo, "origin", "", string(refs))
	if refused {
		// Already on the remote after the push: must pass.
		t.Fatalf("a range the remote now holds was refused:\n%s", out)
	}
	// The REMOTE's ref, not the tracking ref: the destination is what is
	// listed (ranger-base-fejz6).
	mustGit(t, bare, "update-ref", "refs/heads/main", f[3])
	if refused, out, _ := pushScan(t, repo, "origin", "", string(refs)); !refused || !strings.Contains(out, "conf/app.env:1") {
		t.Fatalf("git's own ref list, before the push, was not refused: refused=%v\n%s", refused, out)
	}
}

// 12. EVERY HIT, AND ONE LOG LINE PER HIT (ranger-base-1zvn0). The judge took
// the FIRST hit per ref: refusing, it returned on it, and under the override
// it logged that one and went to the next REF — so a second credential-shaped
// line in the same range was named nowhere and logged nowhere, behind a human
// who had cleared the first. Three shapes of "later hit" are driven here,
// because the old reader lost them at three different places: a second COMMIT
// in the range (the loop over commits returned), a second FILE in one commit
// and a second LINE in one file (firstCredShapeInDiff returned on the first,
// and its line counter never advanced past a matching line).
func TestQAPushScanNamesEveryHitAndLogsOnePassPerHit(t *testing.T) {
	t.Parallel()
	repo, _ := pushScanRepo(t)
	plants := credLandPlants()
	old := pushScanRev(t, repo, "main")
	// Two lines in one file, and a second file, in ONE commit.
	write(t, filepath.Join(repo, "conf/app.env"), credLandLine()+"\n"+plants["a vendor API key"]+"\n")
	write(t, filepath.Join(repo, "conf/aws.env"), plants["an AWS access key id"]+"\n")
	mustGit(t, repo, "config", "user.email", "p@example.com")
	mustGit(t, repo, "config", "user.name", "p")
	mustGit(t, repo, "add", "conf/app.env", "conf/aws.env")
	mustGit(t, repo, "commit", "-q", "-m", "three in one commit", "--", "conf/app.env", "conf/aws.env")
	first := pushScanRev(t, repo, "main")
	// And a second commit in the same range.
	commitIn(t, repo, "deploy.txt", plants["a GitHub token"]+"\n", "and a later commit")
	tip := pushScanRev(t, repo, "main")
	line := "refs/heads/main " + tip + " refs/heads/main " + old + "\n"

	// THE REFUSAL NAMES ALL FOUR, each with the commit that carries it.
	refused, out, _ := pushScan(t, repo, "origin", "", line)
	if !refused {
		t.Fatalf("a push carrying four credential shapes passed the judge; out=%q", out)
	}
	for _, want := range []string{
		"4 credential-shaped lines",
		"an assigned secret", "conf/app.env:1",
		"a vendor API key", "conf/app.env:2",
		"an AWS access key id", "conf/aws.env:1",
		"a GitHub token", "deploy.txt:1",
		shortSHA(first), shortSHA(tip),
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the refusal does not name %q — a hit a human is not shown is a hit the override passes unread:\n%s", want, out)
		}
	}
	for what, plant := range plants {
		if strings.Contains(out, plant) {
			t.Errorf("the refusal printed the value it suspects is %s", what)
		}
	}

	// THE OVERRIDE LOGS FOUR, not one. The old judge logged the first hit
	// of the first ref and passed the rest in silence.
	refused, out, errOut := pushScan(t, repo, "origin", "ranger-base-abc12", line)
	if refused || out != "" {
		t.Fatalf("a bead-id override did not pass: refused=%v out=%q", refused, out)
	}
	if n := strings.Count(errOut, "PASSED under "+PushCredentialOverrideEnv+"=ranger-base-abc12"); n != 4 {
		t.Errorf("the override said %d passes on stderr, want one per hit (4):\n%s", n, errOut)
	}
	logged, err := os.ReadFile(filepath.Join(repo, ".git", pushOverrideLog))
	if err != nil {
		t.Fatalf("the passes were not logged: %v", err)
	}
	if n := strings.Count(string(logged), "ranger-base-abc12"); n != 4 {
		t.Errorf("%d lines in %s, want one per hit (4) — a hit nobody logged is a hit nobody vouched for:\n%s", n, pushOverrideLog, logged)
	}
	for _, want := range []string{"conf/app.env:1", "conf/app.env:2", "conf/aws.env:1", "deploy.txt:1"} {
		if !strings.Contains(string(logged), want) {
			t.Errorf("the override log does not name %q:\n%s", want, logged)
		}
	}
	for what, plant := range plants {
		if strings.Contains(string(logged)+errOut, plant) {
			t.Errorf("the override's notice or log carries the value it suspects is %s", what)
		}
	}
}

// 13. EVERY REF, not the first that carries a hit: refusing used to return on
// the first hit, so a second ref's hits were never read at all
// (ranger-base-1zvn0). And an unread range is refused whatever the override
// says — nothing named what a human would have read — with the hits the
// readable ranges DID carry still listed.
//
// THE REMEDY EACH REFUSAL NAMES IS THE ONE IT HONOURS (ranger-base-t3fgx).
// The behaviour above is right and the SENTENCE was wrong: the unread-range
// refusal printed "read the log yourself, then push with
// POSSE_PUSH_CREDENTIAL_READ=<bead-id> on the line", and this arm is the
// proof it opens nothing — the same push with a valid id is refused again,
// identically. A human who follows a printed remedy and is refused twice
// reaches for `--no-verify`, which skips the whole gate, so that sentence
// cost what ADR 0068 is about. The two halves are pinned together on
// purpose: the offer phrase must be on the HIT refusal, where a bead id does
// pass, and absent from the unread-range one, where it does not. A pin on
// the absence alone would pass over a gate that had stopped offering the
// override anywhere.
func TestQAPushScanReadsEveryRefAndRefusesAnUnreadRangeUnderTheOverride(t *testing.T) {
	t.Parallel()
	repo, _ := pushScanRepo(t)
	old := pushScanRev(t, repo, "main")
	commitIn(t, repo, "conf/app.env", credLandLine()+"\n", "main: fixture")
	tip := pushScanRev(t, repo, "main")
	mustGit(t, repo, "checkout", "-q", "-b", "topic", old)
	commitIn(t, repo, "deploy.txt", credLandPlants()["a GitHub token"]+"\n", "topic: token")
	topic := pushScanRev(t, repo, "topic")
	both := "refs/heads/main " + tip + " refs/heads/main " + old + "\n" +
		"refs/heads/topic " + topic + " refs/heads/topic " + pushScanZero + "\n"

	refused, out, _ := pushScan(t, repo, "origin", "", both)
	if !refused {
		t.Fatalf("a two-ref push carrying two shapes passed:\n%s", out)
	}
	for _, want := range []string{"2 credential-shaped lines", "refs/heads/main", "conf/app.env:1", "refs/heads/topic", "deploy.txt:1"} {
		if !strings.Contains(out, want) {
			t.Errorf("the refusal does not name %q — the second ref was never read:\n%s", want, out)
		}
	}
	// The offer, on the refusal a bead id DOES pass.
	if !strings.Contains(out, pushScanOverrideOffer) {
		t.Errorf("a hit refusal does not offer the override (%q) — a hit is what a bead id vouches for, "+
			"and the human who is shown none reaches for --no-verify:\n%s", pushScanOverrideOffer, out)
	}

	// An octopus merge is the one commit shape no diff git writes can read,
	// so it is this gate's unreadable range. With a valid bead id on the
	// line it is still refused, and the readable ref's hit is still listed.
	mustGit(t, repo, "checkout", "-q", "-b", "o1", old)
	commitIn(t, repo, "o1.txt", "one\n", "o1")
	mustGit(t, repo, "checkout", "-q", "-b", "o2", old)
	commitIn(t, repo, "o2.txt", "two\n", "o2")
	mustGit(t, repo, "checkout", "-q", "topic")
	mustGit(t, repo, "merge", "-q", "--no-ff", "-m", "octopus", "o1", "o2")
	octo := pushScanRev(t, repo, "topic")
	refused, out, _ = pushScan(t, repo, "origin", "ranger-base-abc12",
		"refs/heads/main "+tip+" refs/heads/main "+old+"\n"+
			"refs/heads/topic "+octo+" refs/heads/topic "+pushScanZero+"\n")
	if !refused {
		t.Fatalf("an unread range passed under the override:\n%s", out)
	}
	for _, want := range []string{"could not be read", "octopus merge", "conf/app.env:1"} {
		if !strings.Contains(out, want) {
			t.Errorf("the refusal does not name %q:\n%s", want, out)
		}
	}
	// And the sentence matches the behaviour this arm just measured: the
	// override is named as what does NOT lift an unread range, the routes
	// that do are named, and the offer is nowhere.
	if strings.Contains(out, pushScanOverrideOffer) {
		t.Errorf("the unread-range refusal offers %q, and the push above was refused with a valid bead id on "+
			"the line — a remedy that opens nothing, followed once and refused twice (ranger-base-t3fgx):\n%s",
			pushScanOverrideOffer, out)
	}
	for _, want := range []string{
		PushCredentialOverrideEnv + " does NOT lift",
		"two-parent merges",
		"fetch the objects git could not read",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the unread-range refusal does not say %q — it must name what this gate does honour, "+
				"or the reader is refused with no route at all (ADR 0068):\n%s", want, out)
		}
	}
}

// 14. ONE LINE IS ONE HIT, however many rows of the table read it
// (ranger-base-8d3tt, verifying ranger-base-1zvn0). Collecting every hit
// instead of the first introduced a distinction the returning reader never
// had to make: credShapesInDiff (memoryland.go) breaks out of the shape loop
// on the first row that matches a `+` line, so a line several shapes read is
// one hit and not several. Nothing read that break — MEASURED 2026-12-27:
// removing it left every arm of this file and of credentialland_qa_test.go
// green, because every plant in credLandPlants is written to match exactly
// one row.
//
// What the break buys is the count a human is asked to clear and the size of
// the audit trail: without it, ONE line a reviewer reads once is counted
// three times in the refusal's lead sentence, listed three times under it
// with three identical `git show` lines, and logged three times under the
// override as three separate vouchings. The fixture is a line TWO rows read
// (an assigned secret and a vendor API key, in that table order), and the
// arm asserts that it is multi-matching before it asserts anything else: a
// table edit that made this plant single-match would otherwise leave the pin
// passing over a fixture that cannot reach the distinction at all.
func TestQAPushScanCountsALineSeveralShapesReadAsOneHit(t *testing.T) {
	t.Parallel()
	repo, _ := pushScanRepo(t)
	old := pushScanRev(t, repo, "main")
	// Assembled from pieces, like every plant in credLandPlants and for the
	// same reason — this file's own source must match no shape.
	multi := credLandName + "=" + `"` + "sk-" + strings.Repeat("A", 20) + `"`
	var reads []string
	for _, s := range memoryCredShapes {
		if s.Re.MatchString(multi) {
			reads = append(reads, s.What)
		}
	}
	if len(reads) < 2 {
		t.Fatalf("the plant is read by %d shape(s) (%v), so this arm cannot reach the one-hit-per-line "+
			"rule it exists for — a clean result below would be the fixture passing, not the break holding. "+
			"Compose a plant two rows of memoryCredShapes read", len(reads), reads)
	}
	commitIn(t, repo, "conf/app.env", multi+"\n", "one line, two shapes")
	tip := pushScanRev(t, repo, "main")
	line := "refs/heads/main " + tip + " refs/heads/main " + old + "\n"

	refused, out, _ := pushScan(t, repo, "origin", "", line)
	if !refused {
		t.Fatalf("a push carrying a credential-shaped line passed the judge; out=%q", out)
	}
	if !strings.Contains(out, "1 credential-shaped line") {
		t.Errorf("the refusal does not count the line once — %d shapes read it (%v) and the lead sentence "+
			"is what tells a human how many lines to go and read:\n%s", len(reads), reads, out)
	}
	if n := strings.Count(out, "conf/app.env:1"); n != 1 {
		t.Errorf("the refusal names conf/app.env:1 %d time(s), want 1 — one line listed twice is two `git show` "+
			"lines that open the same line:\n%s", n, out)
	}
	if !strings.Contains(out, reads[0]) {
		t.Errorf("the refusal does not name %q, the first row of memoryCredShapes that reads the line:\n%s", reads[0], out)
	}

	// And the override vouches for it once: the log is what says a human read
	// a line, so a line logged twice is a reading that did not happen twice.
	refused, out, errOut := pushScan(t, repo, "origin", "ranger-base-abc12", line)
	if refused || out != "" {
		t.Fatalf("a bead-id override did not pass: refused=%v out=%q", refused, out)
	}
	if n := strings.Count(errOut, "PASSED under "+PushCredentialOverrideEnv+"=ranger-base-abc12"); n != 1 {
		t.Errorf("the override said %d passes on stderr for one line, want 1:\n%s", n, errOut)
	}
	logged, err := os.ReadFile(filepath.Join(repo, ".git", pushOverrideLog))
	if err != nil {
		t.Fatalf("the pass was not logged: %v", err)
	}
	if n := strings.Count(string(logged), "ranger-base-abc12"); n != 1 {
		t.Errorf("%d lines in %s for one line, want 1:\n%s", n, pushOverrideLog, logged)
	}
	if strings.Contains(out+errOut+string(logged), credLandValue) || strings.Contains(out+errOut+string(logged), multi) {
		t.Errorf("the refusal, the notice or the log carries the value it suspects")
	}
}

// filterEnv drops every NAME= entry.
func filterEnv(env []string, name string) []string {
	out := env[:0:0]
	for _, kv := range env {
		if !strings.HasPrefix(kv, name+"=") {
			out = append(out, kv)
		}
	}
	return out
}

// 15. A TRACKING REF IS NOT THE REMOTE (ranger-base-fejz6, verifying
// ranger-base-i4c9y). The exclusion read `--not --remotes=<name>`, and the
// remote-tracking refs it named are files in the git COMMON dir that every
// worktree of the repo can write: one planted at the tip emptied the range
// and the push passed with stdout and stderr both empty. The exclusion is
// what the destination advertises now, so the plant changes nothing — under
// the named remote, under another remote's name, and under a push to the
// URL, which used to widen to every remote's tracking refs. And a
// destination that cannot be listed over-reads and says so: a new branch is
// then judged over its whole history, which carries the fixture.
func TestQAPushScanATrackingRefPlantDoesNotEmptyTheRange(t *testing.T) {
	t.Parallel()
	repo, bare := pushScanRepo(t)
	old := pushScanRev(t, repo, "main")
	commitIn(t, repo, "conf/app.env", "a\n"+credLandLine()+"\n", "operator: config")
	tip := pushScanRev(t, repo, "main")
	line := "refs/heads/main " + tip + " refs/heads/main " + old + "\n"
	newRef := "refs/heads/main " + tip + " refs/heads/side " + pushScanZero + "\n"

	for _, plant := range []string{"refs/remotes/origin/evil", "refs/remotes/elsewhere/evil"} {
		mustGit(t, repo, "update-ref", plant, tip)
		for _, c := range []struct{ remote, stdin string }{
			{"origin", line}, {"origin", newRef}, {bare, line}, {bare, newRef},
		} {
			refused, out, errOut := pushScan(t, repo, c.remote, "", c.stdin)
			if !refused || !strings.Contains(out, "conf/app.env:2") {
				t.Errorf("with %s planted at the tip, a push to %q passed: refused=%v\nout=%q\nerr=%q", plant, c.remote, refused, out, errOut)
			}
		}
		mustGit(t, repo, "update-ref", "-d", plant)
	}

	// An unlistable destination: the new branch's history holds the
	// fixture main already pushed, so the over-read refuses it, and says why.
	commitIn(t, repo, "fixture.txt", credLandLine()+"\n", "fixture")
	mustGit(t, repo, "push", "-q", "origin", "main")
	mustGit(t, repo, "checkout", "-q", "-b", "topic")
	commitIn(t, repo, "notes.md", "plain\n", "topic: clean")
	topic := pushScanRev(t, repo, "topic")
	topicLine := "refs/heads/topic " + topic + " refs/heads/topic " + pushScanZero + "\n"
	if refused, out, _ := pushScan(t, repo, "origin", "", topicLine); refused {
		t.Fatalf("premise: a clean new branch over pushed history was refused:\n%s", out)
	}
	gone := filepath.Join(gitTempDir(t), "no-such-remote")
	refused, out, errOut := pushScan(t, repo, gone, "", topicLine)
	if !refused || !strings.Contains(out, "fixture.txt:1") {
		t.Errorf("an unlistable destination under-read: refused=%v\n%s", refused, out)
	}
	if !strings.Contains(errOut, "could not be listed") {
		t.Errorf("the over-read was not said on stderr: %q", errOut)
	}
}
