//go:build !posse_arm2 && !posse_arm3

package posse

// QA pins for ranger-base-59sn2 / ADR 0092 D10.1 — the two hook-invoked verbs
// record the repo they ran in, so G12 can read a checkout no list names.
//
// THE PROCESS THESE PROTECT (ADR 0006 §7): the operator who closes an install
// believing the push gate is live everywhere, reads a clean G12, and is right
// about every repo a list names and wrong about the undeclared checkout that
// ran last week. The sighting is the only thing that can put that checkout in
// front of them — so a write that silently stops happening is the whole defect
// coming back, and a write that reaches stdout is a refused commit for whoever
// is holding the other end (measured below, and it is not the push: see the
// mutation reading).
//
// THREE LAYERS, because they fail differently. The rendered hooks run for real
// against a built binary (arms 1 and 2: a hook run of each verb leaves exactly
// one record naming its tree, and the push and the commit are otherwise
// untouched); the writer is driven in-process (arms 3 to 5 and 7 to 10: one
// record per repo however many worktrees, nothing recorded outside a working
// tree, no verdict moved when the store cannot be written at all, a record
// written ahead of the push verb's earliest early return, no write at all when
// the content would not change, a changed record RENAMED over rather than
// rewritten in place, and a temp name the reader's glob misses); and each verb
// is run as the PROCESS a hook runs, over clean input, with its stdout read as
// the verdict channel it is and its stderr read where the verb has nothing of
// its own to say (arm 6).
//
// ARMS 7 TO 10, AND ARM 6'S STDERR RULE, ARE ranger-base-c59mg — findings 4 to
// 7 of ranger-base-kk51b's verify of this close. All four hold properties
// ranger-base-59sn2's `Build:` paragraph STATES and its `Pins:` paragraph did
// not ask to be witnessed, so the escape was in the acceptance and not in the
// work: the six arms asked for were all present, correct and graded. Each was a
// surviving mutant, measured on this box at main ec6ec1df.
//
// EVERY ARM ISOLATES XDG_CACHE_HOME under t.TempDir(), and the hook arms give
// the child a scratch HOME as well, so nothing here can write the box's own
// ~/.cache/posse/hook-sightings — a test that seeded the operator's G12 with
// its own scratch repos would be this file putting rows in the report it
// exists to keep honest.
//
// MUTATION-CHECKED (2026-12-27, this box, `go test -run TestQAHookSighting
// ./internal/posse`, one mutation at a time):
//
//   - the recordHookSighting call dropped from RunGatesPushScan reds arms 1 and
//     6 (6's push case); dropped from RunGatesVulnPrivateScan, arms 2 and 6
//     (6's two commit cases). Nothing else moves either way, so each verb's
//     write is held by two arms and neither verb's covers the other.
//   - the writer printing a line to os.Stdout reds arms 2 and 6, and NOT arm
//     1, which is the one reading worth having from this battery. The pre-push
//     hook acts on the judge's stdout only when its exit code is also nonzero
//     (`[ -n "$posse_cs_out" ] && [ "$posse_cs_rc" -ne 0 ]`), so a stray line
//     on a clean push is swallowed there; the commit guard's arm is
//     `[ -n "$posse_vp_hit" ]` alone, so the same line becomes $posse_bad and
//     the commit is REFUSED. Arm 5 stays green too: in-process the verdict goes
//     to a buffer the caller owns and fd 1 is the test's own. Arm 6 is what
//     holds the rule both halves of that depend on.
//   - the record keyed on the working tree instead of the repo root reds arm 3
//     alone, reading two records where one repo ran two trees' hooks.
//   - the not-a-working-tree guard dropped reds arm 4 alone.
//   - the MkdirAll error return dropped — so the write is attempted into a
//     store that cannot exist — leaves every arm green, which is the point of
//     arm 5 being a byte-for-byte comparison rather than a count of syscalls:
//     what it defends is the verdict, and a doomed CreateTemp costs it nothing.
//
// RE-MEASURED WITH ARMS 7 TO 10 AND ARM 6'S STDERR RULE (ranger-base-c59mg,
// 2026-12-27, this box, same command, one plant at a time from a clean tree
// and `git restore --source=HEAD` between runs). Every one of the five was a
// mutant that survived all six arms before; each now reds EXACTLY ONE, so no
// arm is standing in for another:
//
//   - the recordHookSighting call moved below RunGatesPushScan's parsePushRefs
//     error return reds arm 7 alone. Arms 1 and 6 do not see it: both push a
//     well-formed ref list, which is the branch past the one that moved.
//   - the read-and-compare early return deleted reds arm 8 alone.
//   - os.Create(path) in place of os.CreateTemp + os.Rename reds arm 9 alone,
//     and reds it on the INODE: `tmp` is then `path`, so the rename is onto
//     itself and every arm that reads the record's line is green.
//   - the temp pattern spelled `"*" + hookSightingSuffix` reds arm 10 alone.
//   - os.Stderr.WriteString in the writer reds arm 6 alone, in its two
//     vuln-private cases. Arm 1 cannot hold it (the hook discards the judge's
//     stderr), and arm 6's push case must not (ranger-base-fejz6's ls-remote
//     note is that verb's own legitimate line).

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"
)

// hsgZeroSHA is git's "the destination has no such ref" sha — the new-branch
// shape, which makes the judge read the commits the branch carries without
// needing a remote to list.
const hsgZeroSHA = "0000000000000000000000000000000000000000"

// hsgPosse builds a real posse. The hook arms cannot take a stub: what they
// measure is a side effect of the verb's own body, which only the binary has.
func hsgPosse(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "posse")
	out, err := exec.Command("go", "build", "-o", bin, "github.com/ranger360ai/posse/cmd/posse").CombinedOutput()
	if err != nil {
		t.Fatalf("go build ./cmd/posse: %v\n%s", err, out)
	}
	return bin
}

// hsgEnv is the environment a hook child runs with: a PATH that leads with the
// built posse and otherwise holds the box's tools outside every gates dir (the
// hooks call git, grep and sed), a scratch HOME, and the scratch cache this
// file's whole claim is about.
func hsgEnv(posseBin, home, cache string) []string {
	return []string{
		"PATH=" + filepath.Dir(posseBin) + ":" + PathOutsideGates(""),
		"HOME=" + home,
		"XDG_CACHE_HOME=" + cache,
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@t",
		"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@t",
	}
}

// hsgRecords lists the records under cache, each as its content. The glob is
// the reader's own (`*<suffix>`), so a half-written temp file would be
// invisible here exactly as it is to G12.
func hsgRecords(t *testing.T, cache string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(cache, "posse", hookSightingsRel, "*"+hookSightingSuffix))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatalf("reading the record %s: %v", p, err)
		}
		out = append(out, string(b))
	}
	sort.Strings(out)
	return out
}

// hsgWantOneRecord is the assertion every arm makes: exactly one record, and
// its one line is the working tree the verb ran in.
func hsgWantOneRecord(t *testing.T, what, cache, tree string) {
	t.Helper()
	got := hsgRecords(t, cache)
	want := absResolve(tree) + "\n"
	if len(got) != 1 || got[0] != want {
		t.Fatalf("%s: records = %q, want exactly one holding %q", what, got, want)
	}
}

// 1. THE PRE-PUSH HOOK. Run as git runs it, against the real binary: the push
// is clean, nothing reaches the pusher's stdout, the exit code is zero — and
// the repo is now in the store G12 reads.
//
// The three facts are one run on purpose. The verdict channel is a command
// substitution in the hook, so a writer that printed a byte to stdout would
// not look like a stray line here; it would look like a refused push.
func TestQAHookSightingThePrePushHookRecordsTheRepoItRanIn(t *testing.T) {
	t.Parallel()
	bin := hsgPosse(t)
	repo, home, cache := wtRepo(t), t.TempDir(), t.TempDir()
	hook := filepath.Join(t.TempDir(), "pre-push")
	if err := WriteExecutable(hook, []byte(PrePushHook), 0o755); err != nil {
		t.Fatal(err)
	}
	tip := strings.TrimSpace(mustGit(t, repo, "rev-parse", "main"))

	cmd := exec.Command("/bin/sh", hook, "origin", "https://example.invalid/r.git")
	cmd.Dir = repo
	cmd.Env = hsgEnv(bin, home, cache)
	cmd.Stdin = strings.NewReader("refs/heads/main " + tip + " refs/heads/main " + hsgZeroSHA + "\n")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("the hook refused a clean push: %v\nstdout: %q\nstderr: %s", err, out.String(), errb.String())
	}
	if out.String() != "" {
		t.Errorf("the hook printed to the pusher's stdout: %q", out.String())
	}
	if strings.Contains(errb.String(), "refused") {
		t.Errorf("the hook said it refused something:\n%s", errb.String())
	}
	hsgWantOneRecord(t, "after one pre-push run", cache, repo)
}

// 2. THE COMMIT GUARD. The same, for the other verb and through the hook git
// really dispatches — installed by the installer rather than assembled here,
// so what runs is the render an operator gets. An unmarked repo is stamped
// public (the fail-closed default), which is the stamp whose guard calls
// `posse gates vuln-private-scan` at all.
//
// GIT DISPATCHES IT, from a real commit in the crew's own form (`git add --
// <path>` then `git commit -F - -- <path>`, AGENTS.md): the same guard refuses
// an unqualified commit before it reaches check 4 at all, so a hand-run of the
// slot would be pinning the wrong half of the hook.
//
// The staged line and the path are deliberately plain: this guard also scans
// for identity literals derived from the box it is installed on, and a fixture
// that tripped one of those would red this arm over something that is not its
// subject (ranger-base-c7i8t's class).
func TestQAHookSightingTheCommitGuardRecordsTheRepoItRanIn(t *testing.T) {
	t.Parallel()
	bin := hsgPosse(t)
	repo, home, cache := wtRepo(t), t.TempDir(), t.TempDir()
	if _, err := installCommitGuard(repo); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(repo, "notes.txt"), "seed line\n")
	mustGit(t, repo, "add", "--", "notes.txt")

	cmd := exec.Command("git", "commit", "-q", "-F", "-", "--", "notes.txt")
	cmd.Dir = repo
	cmd.Env = hsgEnv(bin, home, cache)
	cmd.Stdin = strings.NewReader("fixture\n")
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		t.Fatalf("the guard refused a plain staged line: %v\nstdout: %s\nstderr: %s", err, out.String(), errb.String())
	}
	hsgWantOneRecord(t, "after one commit-guard run", cache, repo)
}

// 3. ONE RECORD PER REPO, HOWEVER MANY WORKTREES. The key is the resolved
// `--git-common-dir`, so a clone with thirty linked worktrees is one row in
// G12's report and not thirty — and the line each record holds is the LAST
// tree to have run a hook, which is what the reader re-derives the repo from.
//
// Keyed on the tree instead, this arm reads two records.
func TestQAHookSightingIsOneRecordPerRepoAcrossWorktrees(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	repo := wtRepo(t)
	linked := filepath.Join(gitTempDir(t), "wt")
	mustGit(t, repo, "worktree", "add", "-q", "-b", "topic", linked)

	recordHookSighting(repo)
	hsgWantOneRecord(t, "the main checkout alone", cache, repo)
	recordHookSighting(linked)
	hsgWantOneRecord(t, "after a linked worktree ran a hook too", cache, linked)
}

// 4. A DIRECTORY THAT IS NOT A WORKING TREE RECORDS NOTHING. A hand-typed verb
// outside a repo cannot put a row in a report about hooks, and the store the
// reader reads under a cap stays free of paths no hook will ever run in.
func TestQAHookSightingRecordsNothingOutsideAWorkingTree(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	recordHookSighting(t.TempDir())
	if got := hsgRecords(t, cache); len(got) != 0 {
		t.Fatalf("a directory with no .git was recorded: %q", got)
	}
}

// 5. AN UNWRITABLE STORE COSTS THE SIGHTING AND NOTHING ELSE. Both verbs are
// run twice over identical input — once with a writable cache, once with a
// cache dir that cannot be created at all (its parent is a regular file, which
// is ENOTDIR for any uid, root included, so this arm measures the same thing
// in a container as on the box) — and the two runs are compared byte for byte
// on stdout and verdict.
//
// IN-PROCESS, so it measures the writer against the verdict WRITER the verbs
// are handed and not against this binary's file descriptor 1 — which is why it
// takes a stdout mutant's measure not at all, and why arm 6 exists.
func TestQAHookSightingFailsSilentlyAndLeavesTheVerdictAlone(t *testing.T) {
	repo := wtRepo(t)
	tip := strings.TrimSpace(mustGit(t, repo, "rev-parse", "main"))
	refs := "refs/heads/main " + tip + " refs/heads/main " + hsgZeroSHA + "\n"
	// bd is deliberately absent: the content scan's own early return is two
	// lines past the sighting, so this measures the verb's cheapest path —
	// the one that reaches stdout with nothing at all and must keep doing so.
	noBd := Bd{Bin: "posse-qa-no-such-bd"}
	if noBd.Available() {
		t.Fatalf("fixture premise: %q must not resolve on this box", noBd.Bin)
	}

	run := func(cache string) (pushOut string, pushRefused bool, vpOut string, vpHit bool) {
		t.Helper()
		t.Setenv("XDG_CACHE_HOME", cache)
		var po, pe, vo bytes.Buffer
		pushRefused = RunGatesPushScan(repo, "origin", "", strings.NewReader(refs), &po, &pe)
		vpHit = RunGatesVulnPrivateScan(noBd, repo, VulnPrivateContentArm, strings.NewReader("+a line\n"), &vo)
		return po.String(), pushRefused, vo.String(), vpHit
	}

	good := t.TempDir()
	wantOut, wantRefused, wantVP, wantHit := run(good)
	if wantOut != "" || wantRefused || wantVP != "" || wantHit {
		t.Fatalf("fixture premise: a clean repo with no bd must print nothing and refuse nothing; got push %q/%v, scan %q/%v",
			wantOut, wantRefused, wantVP, wantHit)
	}
	if n := len(hsgRecords(t, good)); n != 1 {
		t.Fatalf("the writable run left %d records, want 1", n)
	}

	blocked := filepath.Join(t.TempDir(), "a-file", "cache")
	write(t, filepath.Dir(blocked), "not a directory\n")
	gotOut, gotRefused, gotVP, gotHit := run(blocked)
	if gotOut != wantOut || gotRefused != wantRefused || gotVP != wantVP || gotHit != wantHit {
		t.Errorf("an unwritable store moved a verdict:\n push %q/%v want %q/%v\n scan %q/%v want %q/%v",
			gotOut, gotRefused, wantOut, wantRefused, gotVP, gotHit, wantVP, wantHit)
	}
	if _, err := os.Stat(blocked); err == nil {
		t.Errorf("fixture premise: %s must not be creatable", blocked)
	}
}

// 6. THE VERDICT CHANNEL IS FILE DESCRIPTOR 1, and this is the arm that reads
// it. Each verb is run as the PROCESS a hook runs, over input that is clean,
// and the contract cmd/posse states for both is asserted whole: a clean scan is
// exit 0 with nothing on stdout. A record is written by the same run, so the
// two facts are measured together rather than in two fixtures that could drift.
//
// WHY IT IS NOT ARM 1'S JOB, measured rather than assumed (2026-12-27): the
// pre-push hook reads the judge's stdout through a command substitution and
// acts on it only when the exit code is also nonzero, so a stray line on a
// CLEAN push is swallowed there and arm 1 stays green over it. The commit
// guard is the opposite — `[ -n "$posse_vp_hit" ]` alone folds the line into
// $posse_bad — so arm 2 reds, and reds as a refused commit. Neither tells a
// reader what the rule actually is, and the rule is this arm.
func TestQAHookSightingTheVerbsPrintNothingOnTheVerdictChannel(t *testing.T) {
	t.Parallel()
	bin := hsgPosse(t)
	repo, home, cache := wtRepo(t), t.TempDir(), t.TempDir()
	tip := strings.TrimSpace(mustGit(t, repo, "rev-parse", "main"))

	for _, c := range []struct {
		what string
		args []string
		// quiet: and stderr is empty too. "A failure writes nowhere at all,
		// NOT EVEN STDERR" is hooksighting.go's own first bullet, and nothing
		// held it — an os.Stderr.WriteString in the writer left all six arms
		// green (ranger-base-c59mg, finding 7). This arm already captures the
		// child's stderr and in these two cases it is empty today, so saying
		// so costs one line and kills that mutant.
		//
		// THE PUSH CASE CANNOT, and the reason belongs in the pin rather than
		// in a reader's head: `posse gates push-scan` writes a legitimate note
		// to stderr when the destination's refs cannot be listed, which
		// `https://example.invalid` guarantees (ranger-base-fejz6). So the
		// stdout rule is every case's and the stderr rule is these two.
		quiet bool
		stdin string
	}{
		{"push-scan over a clean range", []string{"gates", "push-scan", "origin"}, false,
			"refs/heads/main " + tip + " refs/heads/main " + hsgZeroSHA + "\n"},
		{"vuln-private-scan over a clean staged line", []string{"gates", "vuln-private-scan"}, true, "+a line\n"},
		{"vuln-private-scan over a clean message", []string{"gates", "vuln-private-scan", "--message"}, true, "fixture\n"},
	} {
		// A cache of its own per case: each run must be the FIRST write for
		// its store, or a second run's "the content would not change" early
		// return would be what made stdout empty.
		runCache := filepath.Join(cache, strings.ReplaceAll(c.what, " ", "-"))
		cmd := exec.Command(bin, c.args...)
		cmd.Dir = repo
		cmd.Env = hsgEnv(bin, home, runCache)
		cmd.Stdin = strings.NewReader(c.stdin)
		var out, errb bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &errb
		err := cmd.Run()
		if out.String() != "" {
			t.Errorf("%s printed to the verdict channel: %q", c.what, out.String())
		}
		if err != nil {
			t.Errorf("%s exited nonzero over clean input: %v\nstderr: %s", c.what, err, errb.String())
		}
		if c.quiet && errb.String() != "" {
			t.Errorf("%s wrote to stderr: %q. The sighting writer may write NOWHERE at all on a failure (hooksighting.go's first bullet), and this verb says nothing of its own over clean input", c.what, errb.String())
		}
		hsgWantOneRecord(t, c.what, runCache, repo)
	}
}

// hsgRecordPaths is hsgRecords' sibling for the arms whose subject is the FILE
// rather than its line: the same reader glob, the paths themselves.
func hsgRecordPaths(t *testing.T, cache string) []string {
	t.Helper()
	paths, err := filepath.Glob(filepath.Join(cache, "posse", hookSightingsRel, "*"+hookSightingSuffix))
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(paths)
	return paths
}

// 7. THE RECORD IS WRITTEN WHATEVER THE VERDICT — AHEAD OF EVERY EARLY RETURN,
// for the PUSH verb (ranger-base-c59mg, finding 4 of ranger-base-kk51b's
// verify).
//
// hooksighting.go's fourth bullet and both call sites' own comments say the
// call "sits at the head of each verb, ahead of every early return". Arm 5
// holds that for RunGatesVulnPrivateScan — it drives that verb's own early
// return with an absent bd — and nothing held it for RunGatesPushScan: moving
// `recordHookSighting(dir)` below the `parsePushRefs` error return left all
// six arms green, and a push whose ref list cannot be read then recorded
// NOTHING, although it had just proved that a hook of that repo execs this
// binary. That is the one reading the sighting exists for, lost on the one
// push a human is most likely to be looking at.
//
// A THREE-FIELD REF LINE is the earliest return the verb has: parsePushRefs
// refuses git's four fields, the verb prints its refusal on stdout and returns
// refused. Both halves are asserted — the refusal, so the fixture cannot
// quietly stop reaching the branch, and the record, which is the claim.
func TestQAHookSightingThePushVerbRecordsAheadOfItsEarliestEarlyReturn(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	repo := wtRepo(t)

	var out, errb bytes.Buffer
	refused := RunGatesPushScan(repo, "origin", "", strings.NewReader("refs/heads/main deadbeef refs/heads/main\n"), &out, &errb)
	if !refused {
		t.Fatalf("fixture premise: a ref line with three fields must be refused, not judged — stdout %q, stderr %q", out.String(), errb.String())
	}
	if !strings.Contains(out.String(), "ref list could not be read") {
		t.Fatalf("fixture premise: the refusal is not parsePushRefs' — stdout %q", out.String())
	}
	hsgWantOneRecord(t, "after a push whose ref list could not be read", cache, repo)
}

// 8. THE STEADY STATE IS A READ AND NOTHING ELSE (ranger-base-c59mg, finding 5).
//
// "Write only when content would change" is ranger-base-59sn2's own Build
// list, and the code says why: a repo whose hooks run fifty times a day holds
// the same line every time, so the common path is one open-and-read — "which
// is also what keeps a record's mtime from turning into a liveness claim
// nobody pinned". Deleting the read-and-compare early return left all six arms
// green, because every arm reads the record's CONTENT and the content is the
// same either way.
//
// So this reads the file and not the line: same inode, same mtime, after a
// second call that would write the identical body. The inode is what a
// temp+rename replaces, and the mtime is the claim the header disclaims.
func TestQAHookSightingWritesNothingWhenTheContentWouldNotChange(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	repo := wtRepo(t)

	recordHookSighting(repo)
	paths := hsgRecordPaths(t, cache)
	if len(paths) != 1 {
		t.Fatalf("the first call left %d records, want 1", len(paths))
	}
	// Backdated FIRST, so this arm does not rest on a filesystem's stamp
	// resolution: a second write of the identical body is then detected by
	// the mtime having been brought forward to now, which is an hour away.
	old := time.Now().Add(-time.Hour)
	if err := os.Chtimes(paths[0], old, old); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(paths[0])
	if err != nil {
		t.Fatal(err)
	}

	recordHookSighting(repo)
	after, err := os.Stat(paths[0])
	if err != nil {
		t.Fatalf("the second call replaced the record with something this reader cannot stat: %v", err)
	}
	if !after.ModTime().Equal(before.ModTime()) {
		t.Errorf("a second sighting of the same tree moved the record's mtime from %s to %s. The steady state is one read and no write at all (hooksighting.go), and a record whose mtime moves on every hook run is a liveness claim nobody pinned",
			before.ModTime().UTC(), after.ModTime().UTC())
	}
	if !os.SameFile(before, after) {
		t.Errorf("a second sighting of the same tree replaced the record's inode — a temp+rename ran where the content would not change")
	}
	if got := hsgRecords(t, cache); len(got) != 1 || got[0] != absResolve(repo)+"\n" {
		t.Errorf("after the second call the store reads %q, want the one unchanged line", got)
	}
}

// 9 AND 10. ATOMIC TEMP+RENAME, BOTH HALVES (ranger-base-c59mg, finding 6).
//
// The rename is what makes the swap atomic; the NAME is what makes the file
// mid-rename invisible, and neither half was witnessed. Writing the body with
// os.Create in place of CreateTemp+Rename left all six arms green, and so did
// spelling the temp pattern `"*"+hookSightingSuffix`, which makes every
// half-written file match every reader's glob although both
// hookSightingSuffix's comment ("the temp file an atomic write leaves
// mid-rename carries a LEADING dot instead — so a reader globbing
// `*<suffix>` cannot pick up a half-written one") and hsgRecords' own comment
// rest on it not matching. No arm looked at the file, only at its line.
//
// A RACE IS NOT WORTH A FIXTURE, so neither half is read by catching a
// half-written file. Both are read as properties:
//
//   - the rename, by the INODE. A temp+rename replaces the file; an in-place
//     write keeps it and truncates. So a sighting whose line CHANGES — the
//     same repo, a different worktree, which is arm 3's own move — must leave
//     a different inode behind, and os.Create cannot produce one. That is
//     also the whole of what a concurrent reader is promised: it holds the
//     old inode, whole, or opens the new one.
//   - the name, off the constant the writer really hands os.CreateTemp. The
//     pattern RENDERS names the reader's glob misses and hookSightingName
//     renders names it matches, both asserted against ONE glob, the reader's
//     own.
func TestQAHookSightingReplacesTheRecordRatherThanRewritingItInPlace(t *testing.T) {
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	repo := wtRepo(t)
	linked := filepath.Join(gitTempDir(t), "wt")
	mustGit(t, repo, "worktree", "add", "-q", "-b", "topic", linked)

	recordHookSighting(repo)
	paths := hsgRecordPaths(t, cache)
	if len(paths) != 1 {
		t.Fatalf("the first call left %d records, want 1", len(paths))
	}
	before, err := os.Stat(paths[0])
	if err != nil {
		t.Fatal(err)
	}

	// The same REPO through a different working tree: one record, a new line.
	recordHookSighting(linked)
	hsgWantOneRecord(t, "after the linked worktree ran a hook", cache, linked)
	after, err := os.Stat(paths[0])
	if err != nil {
		t.Fatalf("the record is gone after a content change: %v", err)
	}
	if os.SameFile(before, after) {
		t.Errorf("a sighting whose line CHANGED kept the record's inode, so the body was written in place and not renamed over. A reader holding that file open sees a truncated record — the atomic temp+rename in the SAME directory is what promises it the old line or the new one and never half of either (hooksighting.go)")
	}
}

// 10. AND THE NAME, which is arm 9's second half and a unit test: no store, no
// writer, no race. Kept a function of its own because it is the only arm in
// this file that touches no record at all.
func TestQAHookSightingTheTempNameIsInvisibleToTheReadersGlob(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	glob := func(p string) bool {
		ok, err := filepath.Match("*"+hookSightingSuffix, filepath.Base(p))
		if err != nil {
			t.Fatal(err)
		}
		return ok
	}

	// The record's own name, which the reader MUST see. Keyed on a path, so
	// this is also the one assertion that the suffix is on the record at all.
	if name := hookSightingName("/some/repo"); !glob(name) {
		t.Errorf("hookSightingName renders %q, which the reader's `*%s` glob does not match — then no record is readable at all", name, hookSightingSuffix)
	}

	// And the temp name, which it must NOT. Rendered by os.CreateTemp itself
	// rather than by this test's idea of what the pattern expands to: the `*`
	// is the pattern's own, and a reader that modelled the expansion would be
	// a second implementation of it.
	for i := 0; i < 8; i++ {
		f, err := os.CreateTemp(dir, hookSightingTempPattern)
		if err != nil {
			t.Fatal(err)
		}
		name := filepath.Base(f.Name())
		f.Close()
		if glob(name) {
			t.Fatalf("os.CreateTemp(%q) rendered %q, which the reader's `*%s` glob MATCHES — so a reader listing the store mid-rename can read a half-written record as a whole one, and both hookSightingSuffix's comment and hsgRecords' rest on it not matching",
				hookSightingTempPattern, name, hookSightingSuffix)
		}
	}
}
