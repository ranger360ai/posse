//go:build posse_arm2

package posse

// ranger-base-qxvh — nothing committed persona memory, so the ORDERS backlog
// rebuilt itself every time a persona ran (203 lines uncommitted on
// 2026-08-25, 1419 the next day, 1538 by the time a human landed them by
// hand). The kill is where sessions are destroyed and so the one event worth
// hanging the commit on.
//
// These tests stand up the shape the instance actually runs rather than a
// convenient one: a constitution checkout with `posse/agents` beside
// `posse/personas`, and the home's `personas/` a SYMLINK into it. Both halves
// are load-bearing — the symlink is how RHQ_HOME spells it on the box this
// was measured on, and `posse/agents` sitting one directory over is the thing
// no sweep may ever take (ADR 0015 gates the constitution behind promote).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// memoryRepo is that shape. It returns the constitution checkout; each
// persona's memory dir is <repo>/<ConstitutionSourceDir>/personas/<name>,
// reachable from the home as b.App.PersonasDir()/<name>. Call it BEFORE
// anything creates a session:
// the launch materializes the memory dir, and a directory already standing
// at PersonasDir is a symlink that cannot be made.
func memoryRepo(t *testing.T, b *HerdrBackend, personas ...string) string {
	t.Helper()
	repo := wtRepo(t)
	write(t, filepath.Join(repo, ConstitutionSourceDir, "agents", "dev.md"), "the constitution\n")
	for _, p := range append([]string{"dev"}, personas...) {
		write(t, filepath.Join(repo, ConstitutionSourceDir, "personas", p, "ORDERS.md"), "# Standing orders — "+p+"\n")
		// The ignore EnsureMemoryDir seeds beside it, committed here for the
		// same reason ORDERS.md is: a launch materializes both, and a fixture
		// that omits one starts every test with a dirty memory dir. It is the
		// production constant and not a copy, so the two cannot drift.
		write(t, filepath.Join(repo, ConstitutionSourceDir, "personas", p, ".gitignore"), memoryIgnoreSeed)
	}
	mustGit(t, repo, "add", "--", ConstitutionSourceDir)
	mustGit(t, repo, "commit", "-q", "-m", "seed the constitution", "--", ConstitutionSourceDir)
	if err := os.MkdirAll(b.App.Home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(repo, ConstitutionSourceDir, "personas"), b.App.PersonasDir()); err != nil {
		t.Fatal(err)
	}
	return repo
}

// appendOrders is a persona doing what its PID tells it to at the end of a
// session: append a lesson, and commit nothing (it cannot — the auto-mode
// classifier refuses a content commit outside the session's own cwd, which
// is why the launcher does it).
func appendOrders(t *testing.T, repo, persona, text string) {
	t.Helper()
	p := filepath.Join(repo, ConstitutionSourceDir, "personas", persona, "ORDERS.md")
	body, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, append(body, []byte(text)...), 0o644); err != nil {
		t.Fatal(err)
	}
}

// headFiles is what the checkout's tip commit touched, one path per line.
func headFiles(t *testing.T, repo string) string {
	t.Helper()
	return mustGit(t, repo, "show", "--name-only", "--format=", "HEAD")
}

// ─── the commit that was missing ─────────────────────────────────────────────

// The headline. A session is killed; the lesson its persona appended is in
// git afterwards, and the memory dir is clean — which before this bead it
// never was, because nothing on any path committed it.
func TestKillCommitsThePersonaMemoryNothingElseWould(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	appendOrders(t, repo, "dev", "- gitRaw, not git, when the leading space is data.\n")

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if dirty := b.App.MemoryDirtyPaths("dev"); len(dirty) != 0 {
		t.Fatalf("the kill left the persona's memory uncommitted: %v", dirty)
	}
	if got := headFiles(t, repo); strings.TrimSpace(got) != ConstitutionSourceDir+"/personas/dev/ORDERS.md" {
		t.Fatalf("the commit took the wrong paths:\n%s", got)
	}
	if body := mustGit(t, repo, "show", "HEAD:"+ConstitutionSourceDir+"/personas/dev/ORDERS.md"); !strings.Contains(body, "leading space is data") {
		t.Errorf("the lesson is not in the commit:\n%s", body)
	}
	// The commit has to be traceable to why it happened: it is the launcher
	// writing on a persona's behalf, at the moment the persona is gone.
	if msg := mustGit(t, repo, "log", "-1", "--format=%B"); !strings.Contains(msg, "posse kill s1") || !strings.Contains(msg, "dev") {
		t.Errorf("the commit message does not say who or why:\n%s", msg)
	}
	// WHOSE COMMIT IT IS (ranger-base-am87g). The message above says it in
	// words — "Committed by posse on the persona's behalf" — and the two
	// identity fields are where a reader of `git log` finds the same thing:
	// the PERSONA authored these lines (ADR 0015 §5 leaves the write to the
	// persona) and POSSE made the commit object, because a persona in its own
	// worktree cannot. Both fields were the operator's until this render, on
	// prose the operator never wrote.
	ident := strings.Split(mustGit(t, repo, "log", "-1", "--format=%an%x1f%ae%x1f%cn%x1f%ce"), "\x1f")
	if len(ident) != 4 {
		t.Fatalf("unreadable identity on the memory commit: %q", ident)
	}
	fields := []string{"author name", "author email", "committer name", "committer email"}
	for i, want := range []string{"dev (posse)", "dev@posse.invalid", "posse (launcher)", "posse+launcher@posse.invalid"} {
		if ident[i] != want {
			t.Errorf("the memory commit's %s is %q, want %q — the persona wrote these lines and posse committed them (ranger-base-am87g)", fields[i], ident[i], want)
		}
	}
	// The control: the checkout's configured identity, which is the
	// operator's on the real box, is on neither field.
	cfgName, cfgEmail := mustGit(t, repo, "config", "user.name"), mustGit(t, repo, "config", "user.email")
	for i, field := range fields {
		if ident[i] == cfgName || ident[i] == cfgEmail {
			t.Errorf("the memory commit's %s is the checkout's configured identity (%q) — that is the operator's on the real box, on a persona's own prose", field, ident[i])
		}
	}
	if line := landing.Memory.Line(); !strings.Contains(line, "dev memory committed") {
		t.Errorf("the kill said nothing about it: %q", line)
	}
	if lines := landing.Lines(); len(lines) != 1 || lines[0] != landing.Memory.Line() {
		t.Errorf("the memory line must reach the caller: %v", lines)
	}
}

// The constraint the parent bead states in capitals: never
// ConstitutionRepoMarker.
// That is the constitution — the PIDs every future session runs under — and
// ADR 0015 puts it behind `posse promote` on purpose. It sits one directory
// from the memory this commits, which is exactly why a path-limited commit
// and not a repo-wide one.
func TestKillNeverCommitsTheConstitutionBesideTheMemory(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	appendOrders(t, repo, "dev", "- a lesson.\n")
	// A persona rewriting its own PID, and an untracked file beside it:
	// both are the class the sweep must walk past.
	write(t, filepath.Join(repo, ConstitutionSourceDir, "agents", "dev.md"), "deny: []\n")
	write(t, filepath.Join(repo, ConstitutionSourceDir, "agents", "new-persona.md"), "a persona nobody ratified\n")

	if _, err := b.KillSessionAndLandOpts("s1", KillOpts{}); err != nil {
		t.Fatal(err)
	}
	if got := headFiles(t, repo); strings.Contains(got, ConstitutionRepoMarker) {
		t.Fatalf("the kill committed the constitution:\n%s", got)
	}
	// And left it exactly as it found it, still there for the operator.
	if body, _ := os.ReadFile(filepath.Join(repo, ConstitutionSourceDir, "agents", "dev.md")); !strings.Contains(string(body), "deny: []") {
		t.Errorf("the constitution was not left alone: %q", body)
	}
	if st := mustGit(t, repo, "status", "--porcelain", "--", ConstitutionRepoMarker); !strings.Contains(st, ConstitutionRepoMarker) {
		t.Errorf("the constitution's own changes must still be uncommitted: %q", st)
	}
}

// One kill lands ONE persona's memory. This is the objection that sank the
// periodic-sweep design: a commit that takes another persona's memory from
// an unrelated session's context detaches the write from the only actor that
// could explain it, and is the shared-index shape ADR 0022 is about.
func TestKillCommitsOnlyTheKilledSessionsPersona(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	write(t, filepath.Join(repo, ConstitutionSourceDir, "personas", "other", "ORDERS.md"), "# Standing orders — other\n")
	devSession(t, b, "s1")
	appendOrders(t, repo, "dev", "- dev's lesson.\n")

	if _, err := b.KillSessionAndLandOpts("s1", KillOpts{}); err != nil {
		t.Fatal(err)
	}
	if got := headFiles(t, repo); strings.Contains(got, "other") {
		t.Fatalf("dev's kill committed another persona's memory:\n%s", got)
	}
	if _, err := os.Stat(filepath.Join(repo, ConstitutionSourceDir, "personas", "other", "ORDERS.md")); err != nil {
		t.Errorf("the other persona's memory was disturbed: %v", err)
	}
}

// ─── the credential scan ─────────────────────────────────────────────────────

// 1538 lines of agent-authored prose is exactly where a credential gets
// quoted by accident. The human who landed that batch grepped it first, and
// that check is part of the mechanism or it is not a check at all.
func TestKillHoldsMemoryThatLooksLikeACredential(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	const leaked = "sk-ant-api03-AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA"
	appendOrders(t, repo, "dev", "- the key that worked: "+leaked+"\n")
	// The seed commit already touched the personas tree, so what proves nothing
	// was committed is that the tip did not move at all.
	before := mustGit(t, repo, "rev-parse", "HEAD")

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if after := mustGit(t, repo, "rev-parse", "HEAD"); after != before {
		t.Fatalf("a credential shape was committed as %s:\n%s", after, headFiles(t, repo))
	}
	if dirty := b.App.MemoryDirtyPaths("dev"); len(dirty) != 1 {
		t.Errorf("the held file must be left exactly where it was: %v", dirty)
	}
	// Nothing staged either: the scan runs before the add, so a refusal
	// leaves the shared index as untouched as the file.
	if st := mustGit(t, repo, "diff", "--cached", "--name-only"); strings.TrimSpace(st) != "" {
		t.Errorf("a held commit left paths staged: %q", st)
	}
	line := landing.Memory.Line()
	if !strings.Contains(line, "ORDERS.md:2") || !strings.Contains(line, "an Anthropic key") {
		t.Errorf("the refusal must name the file, the line and the shape: %q", line)
	}
	// It must never print what it matched. Saying it out loud publishes the
	// thing the refusal exists to keep out of git — into a terminal, a log,
	// and this process's own output.
	if strings.Contains(line, leaked) {
		t.Errorf("the refusal echoed the credential: %q", line)
	}
	// And the kill still happened: a commit that cannot be made is no
	// reason to keep a session the operator asked to close.
	if _, ok := b.readMeta("s1"); ok {
		t.Error("a held memory commit must not stop the kill")
	}
}

// The load-bearing half of the scan: it reads what the commit ADDS, not the
// whole file. Persona memory legitimately quotes credential shapes — the
// fleet's security persona keeps a leak canary spelled out in its own notes
// — and those lines are already committed. Scanning whole files would hold
// that persona's every future commit forever on prose git has held for
// weeks, which is this bead's own defect wearing a safety label.
func TestTheCredentialScanReadsOnlyWhatTheCommitAdds(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	// Already in git, and staying there.
	appendOrders(t, repo, "dev", "- control pid ran `-H Authorization: Bearer CANARY_SETUP_TOKEN_0n6_DO_NOT_LEAK`\n")
	mustGit(t, repo, "commit", "-q", "-m", "the canary, landed by hand", "--", ConstitutionSourceDir+"/personas/dev/ORDERS.md")
	if strings.TrimSpace(mustGit(t, repo, "status", "--porcelain")) != "" {
		t.Fatal("the fixture must start clean")
	}
	appendOrders(t, repo, "dev", "- and an ordinary lesson.\n")

	if _, err := b.KillSessionAndLandOpts("s1", KillOpts{}); err != nil {
		t.Fatal(err)
	}
	if dirty := b.App.MemoryDirtyPaths("dev"); len(dirty) != 0 {
		t.Fatalf("a credential shape already IN git held a later commit: %v", dirty)
	}
	if body := mustGit(t, repo, "show", "HEAD:"+ConstitutionSourceDir+"/personas/dev/ORDERS.md"); !strings.Contains(body, "ordinary lesson") {
		t.Errorf("the new lesson did not land:\n%s", body)
	}
}

// A persona's memory dir is not only ORDERS.md, and a file git has never
// seen has no HEAD side to diff against — so the scan reads it whole. Its
// first line is line 1, which is what the refusal must say.
func TestTheCredentialScanReadsWholeUntrackedFiles(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	write(t, filepath.Join(repo, ConstitutionSourceDir, "personas", "dev", "notes", "probe.md"),
		"curl -H 'Authorization: Bearer ya29.A0ARrdaM9xxxxxxxxxxxxxxxxxxxxxx' https://x\n")

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	line := landing.Memory.Line()
	if !strings.Contains(line, "notes/probe.md:1") || !strings.Contains(line, "a bearer token") {
		t.Errorf("an untracked file must be scanned whole and named: %q", line)
	}
	if got := headFiles(t, repo); strings.Contains(got, "probe.md") {
		t.Fatalf("the untracked credential was committed:\n%s", got)
	}
}

// The other direction, and the one that decides whether this feature helps
// or hurts: prose ABOUT credentials is not a credential. Persona memory is
// thousands of lines of exactly this, so a scan keyed on the WORDS would
// hold every commit and rebuild the backlog it was added to prevent.
func TestTheCredentialScanDoesNotFireOnProseAboutCredentials(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	appendOrders(t, repo, "dev", strings.Join([]string{
		"- the setup-token prefix is sk-ant-oat01-… and the metered one is sk-ant-api.",
		"- the probe sends an Authorization: Bearer header, never an argv.",
		"- `password:` in the recipe means the operator is asked, not stored.",
		"- accessToken is the field credShapes reads out of the keychain envelope.",
		"- -----BEGIN is how you know somebody pasted a PEM into a bead.",
		"- the path is /Users/x/.config/posse/state/plan-usage-cache.json, no secret in it.",
		"",
	}, "\n"))

	if _, err := b.KillSessionAndLandOpts("s1", KillOpts{}); err != nil {
		t.Fatal(err)
	}
	if dirty := b.App.MemoryDirtyPaths("dev"); len(dirty) != 0 {
		t.Fatalf("prose about credentials held the commit: %v", dirty)
	}
}

// The tracked half of the scan's "I could not read it, so I hold" idiom
// (ranger-base-38a1). Git decides binary by CONTENT and not by name — a NUL
// byte in the first 8000 is enough — and writes no `+` lines for such a
// file, only "Binary files a/x and b/x differ". So the diff scan walked an
// empty diff and read it as a file that added nothing, which is what a file
// that really added nothing looks like too. This is not a story about `.bin`
// files: a persona pasting raw terminal capture into its own ORDERS.md is
// one NUL byte from it, and from that commit on that file is never scanned.
func TestKillHoldsATrackedFileTheScanCannotRead(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	// Landed by hand first, so at kill time it is a MODIFICATION of a
	// tracked path — the untracked arm reads whole files off disk and would
	// have caught it.
	blob := filepath.Join(repo, ConstitutionSourceDir, "personas", "dev", "capture.bin")
	write(t, blob, "harmless\x00bytes\n")
	mustGit(t, repo, "add", "--", ConstitutionSourceDir+"/personas/dev/capture.bin")
	mustGit(t, repo, "commit", "-q", "-m", "a binary artefact in the memory dir", "--", ConstitutionSourceDir+"/personas/dev/capture.bin")
	before := mustGit(t, repo, "rev-parse", "HEAD")

	const leaked = "sk-ant-api03-CCCCCCCCCCCCCCCCCCCCCCCCCCCCCCCC"
	write(t, blob, "harmless\x00bytes\n"+leaked+"\n")
	if d := mustGit(t, repo, "diff", "HEAD", "--unified=0", "--", ConstitutionSourceDir+"/personas/dev/capture.bin"); !strings.Contains(d, "Binary files") {
		t.Fatalf("fixture is not binary to git, so this test measures an ordinary text diff:\n%s", d)
	}
	// An ordinary lesson beside it. The hold is the whole commit's, so this
	// must not slip through on the back of the file that held it.
	appendOrders(t, repo, "dev", "- a lesson that has to wait for the operator.\n")

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if after := mustGit(t, repo, "rev-parse", "HEAD"); after != before {
		t.Fatalf("a file the scan cannot read was committed as %s:\n%s", after, headFiles(t, repo))
	}
	line := landing.Memory.Line()
	// The same treatment the memoryScanMax arm gives an oversized file: name
	// the file, and say what was not done rather than implying it was.
	if !strings.Contains(line, "capture.bin") || !strings.Contains(line, "not checked for credentials") {
		t.Errorf("the hold must name the file and say it was not checked: %q", line)
	}
	if strings.Contains(line, leaked) {
		t.Errorf("the refusal echoed the credential: %q", line)
	}
	if st := mustGit(t, repo, "diff", "--cached", "--name-only"); strings.TrimSpace(st) != "" {
		t.Errorf("a held commit left paths staged: %q", st)
	}
	if _, ok := b.readMeta("s1"); ok {
		t.Error("a held memory commit must not stop the kill")
	}
}

// The other direction, and the one that decides whether that hold is a hold
// or a wedge. `--numstat` spells a DELETION `-` `-` exactly as it spells a
// binary modification, and a deleted file adds nothing to scan. If deletions
// held, a persona that tidied one `.bin` out of its memory dir would stop
// landing memory at every future kill until an operator intervened — which
// is the backlog this whole feature exists to end, wearing a safety label.
func TestRemovingABinaryMemoryFileDoesNotHoldTheCommit(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	blob := filepath.Join(repo, ConstitutionSourceDir, "personas", "dev", "capture.bin")
	write(t, blob, "harmless\x00bytes\n")
	mustGit(t, repo, "add", "--", ConstitutionSourceDir+"/personas/dev/capture.bin")
	mustGit(t, repo, "commit", "-q", "-m", "a binary artefact in the memory dir", "--", ConstitutionSourceDir+"/personas/dev/capture.bin")
	if err := os.Remove(blob); err != nil {
		t.Fatal(err)
	}
	appendOrders(t, repo, "dev", "- a lesson landed beside the tidy-up.\n")

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if landing.Memory == nil || landing.Memory.Held != "" {
		t.Fatalf("deleting a binary file held the commit: %+v", landing.Memory)
	}
	if dirty := b.App.MemoryDirtyPaths("dev"); len(dirty) != 0 {
		t.Fatalf("the kill left the persona's memory uncommitted: %v", dirty)
	}
	if body := mustGit(t, repo, "show", "HEAD:"+ConstitutionSourceDir+"/personas/dev/ORDERS.md"); !strings.Contains(body, "beside the tidy-up") {
		t.Errorf("the lesson is not in the commit:\n%s", body)
	}
	if out, err := gitRaw(repo, "cat-file", "-e", "HEAD:"+ConstitutionSourceDir+"/personas/dev/capture.bin"); err == nil {
		t.Errorf("the deletion did not land: %s", out)
	}
}

// The same escape reached the other way, and the worse one. Content is not
// the only thing that makes git call a file binary: a `.gitattributes` line
// marking a path `-diff` or `binary` does it to ordinary prose. An operator
// setting that on ORDERS.md — a reasonable thing to want, to keep memory out
// of conflict resolution — would have silently turned the credential scan
// off for the one file the scan exists for. Asking git (`--numstat`) rather
// than reading the bytes here is what covers both routes with one arm.
func TestKillHoldsAMemoryFileGitAttributesCallBinary(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	write(t, filepath.Join(repo, ConstitutionSourceDir, "personas", "dev", ".gitattributes"), "ORDERS.md -diff\n")
	mustGit(t, repo, "add", "--", ConstitutionSourceDir+"/personas/dev/.gitattributes")
	mustGit(t, repo, "commit", "-q", "-m", "keep memory out of conflict resolution", "--", ConstitutionSourceDir+"/personas/dev/.gitattributes")
	before := mustGit(t, repo, "rev-parse", "HEAD")

	const leaked = "sk-ant-api03-DDDDDDDDDDDDDDDDDDDDDDDDDDDDDDDD"
	appendOrders(t, repo, "dev", "- the key that worked: "+leaked+"\n")
	// The file is plain text — nothing here is about NUL bytes.
	if d := mustGit(t, repo, "diff", "HEAD", "--unified=0", "--", ConstitutionSourceDir+"/personas/dev/ORDERS.md"); !strings.Contains(d, "Binary files") {
		t.Fatalf("this git does not honor `-diff` here, so the test measures an ordinary diff:\n%s", d)
	}

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if after := mustGit(t, repo, "rev-parse", "HEAD"); after != before {
		t.Fatalf("an unscannable ORDERS.md was committed as %s:\n%s", after, headFiles(t, repo))
	}
	if line := landing.Memory.Line(); !strings.Contains(line, "ORDERS.md") || !strings.Contains(line, "not checked for credentials") {
		t.Errorf("the hold must name the file and say it was not checked: %q", line)
	}
}

// ranger-base-qvild, the headline fixture. The untracked arm answered every
// stat error by SKIPPING the path, and the stat it used FOLLOWED symlinks.
// An untracked symlink whose target does not exist is therefore ENOENT here
// and skipped — while git happily commits it, because what git stores for a
// symlink is the LINK TEXT. So the one file whose entire content is the
// thing the scan never read was the one file the scan waved through, under a
// "memory committed" line. Measured on git 2.50.1 before the fix: `git show
// HEAD:…/handle` printed the key back.
func TestKillHoldsAnUntrackedSymlinkWhoseTargetIsACredential(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	before := mustGit(t, repo, "rev-parse", "HEAD")

	const leaked = "sk-ant-api03-EEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEE"
	link := filepath.Join(repo, ConstitutionSourceDir, "personas", "dev", "handle")
	if err := os.Symlink(leaked, link); err != nil {
		t.Fatal(err)
	}
	// The fixture only measures anything if git offers the link to the
	// commit in the first place: dangling and untracked, listed `??`.
	if _, err := os.Stat(link); err == nil {
		t.Fatal("the fixture's link is not dangling, so this measures a stat that succeeds")
	}
	if dirty := b.App.MemoryDirtyPaths("dev"); !strings.Contains(strings.Join(dirty, " "), "handle") {
		t.Fatalf("git does not offer the dangling symlink to the commit here: %v", dirty)
	}
	// An ordinary lesson beside it: the hold is the whole commit's.
	appendOrders(t, repo, "dev", "- a lesson that has to wait for the operator.\n")

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if after := mustGit(t, repo, "rev-parse", "HEAD"); after != before {
		t.Fatalf("the symlink was committed as %s:\n%s", after, headFiles(t, repo))
	}
	line := landing.Memory.Line()
	if !strings.Contains(line, "handle") || !strings.Contains(line, "an Anthropic key") {
		t.Errorf("the hold must name the path and what it looks like: %q", line)
	}
	if strings.Contains(line, leaked) {
		t.Errorf("the refusal echoed the credential: %q", line)
	}
	if st := mustGit(t, repo, "diff", "--cached", "--name-only"); strings.TrimSpace(st) != "" {
		t.Errorf("a held commit left paths staged: %q", st)
	}
}

// The other direction, without which the test above is green over an arm
// that holds every symlink — and a memory dir that cannot hold a symlink is
// a memory dir that stops landing, which is the backlog this feature exists
// to end. The link text is scanned and nothing else: a link to a file that
// is not there is an ordinary thing for a persona to leave behind.
func TestAnOrdinaryDanglingSymlinkStillLands(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	link := filepath.Join(repo, ConstitutionSourceDir, "personas", "dev", "handle")
	if err := os.Symlink("../../../notes/scratch-that-was-tidied-away.md", link); err != nil {
		t.Fatal(err)
	}
	appendOrders(t, repo, "dev", "- a lesson landed beside the link.\n")

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if landing.Memory == nil || landing.Memory.Held != "" {
		t.Fatalf("an ordinary symlink held the commit: %+v", landing.Memory)
	}
	if dirty := b.App.MemoryDirtyPaths("dev"); len(dirty) != 0 {
		t.Fatalf("the kill left the persona's memory uncommitted: %v", dirty)
	}
	if body := mustGit(t, repo, "show", "HEAD:"+ConstitutionSourceDir+"/personas/dev/ORDERS.md"); !strings.Contains(body, "beside the link") {
		t.Errorf("the lesson is not in the commit:\n%s", body)
	}
}

// The two arms agreeing about what "unreadable" means (ranger-base-qvild).
// TestKillHoldsATrackedFileTheScanCannotRead pins the tracked half: a NUL in
// the first 8000 bytes makes git call a file binary and write no `+` lines,
// so it holds. Untracked, the same file was READ — and read as bytes, which
// is not the same as understood: a UTF-16 file spelling `token = sk-ant-…`
// carries a NUL between every character, matches no shape, commits, and
// decodes back to the credential with one iconv. It would then hold this
// persona's every future kill on its next edit, from the tracked arm. Better
// to say so on the commit that introduces it.
func TestKillHoldsAnUntrackedFileGitWouldCallBinary(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	before := mustGit(t, repo, "rev-parse", "HEAD")

	const leaked = "token = sk-ant-api03-FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFF\n"
	var utf16le []byte
	for _, r := range leaked {
		utf16le = append(utf16le, byte(r), 0)
	}
	dump := filepath.Join(repo, ConstitutionSourceDir, "personas", "dev", "notes", "capture.md")
	if err := os.MkdirAll(filepath.Dir(dump), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dump, utf16le, 0o644); err != nil {
		t.Fatal(err)
	}
	// The fixture is only interesting if the shapes really cannot see it.
	if what, _ := firstCredShape(strings.Split(string(utf16le), "\n")); what != "" {
		t.Fatalf("the wide-encoded fixture matches %s directly, so this measures the ordinary scan", what)
	}

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if after := mustGit(t, repo, "rev-parse", "HEAD"); after != before {
		t.Fatalf("a file the scan cannot read was committed as %s:\n%s", after, headFiles(t, repo))
	}
	if line := landing.Memory.Line(); !strings.Contains(line, "notes/capture.md") || !strings.Contains(line, "not checked for credentials") {
		t.Errorf("the hold must name the file and say it was not checked: %q", line)
	}
}

// ranger-base-97omd: check-attr answers by PATHNAME PATTERN, not on-disk
// type, so it reports the `*.vault filter=up` line for a symlink named
// `handle.vault` too — but git never runs a clean filter on a symlink's
// blob (measured, git 2.50.1: `git add` of a symlink commits the raw link
// text verbatim regardless of a matching `filter=` line). The symlink arm
// below memoryFilteredUntrackedChange already reads exactly that link text,
// so this ordinary, credential-free symlink must land, not hold — a hold
// here would be citing a filter that provably never touches its bytes.
func TestSymlinkUnderFilterPatternStillLands(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)

	personaDir := filepath.Join(repo, ConstitutionSourceDir, "personas", "dev")
	attrsRel := ConstitutionSourceDir + "/personas/dev/.gitattributes"
	write(t, filepath.Join(personaDir, ".gitattributes"), "*.vault filter=up\n")
	mustGit(t, repo, "config", "filter.up.clean", "tr A-Z a-z")
	mustGit(t, repo, "add", "--", attrsRel)
	mustGit(t, repo, "commit", "-q", "-m", "configure the up filter", "--", attrsRel)

	devSession(t, b, "s1")
	link := filepath.Join(personaDir, "handle.vault")
	if err := os.Symlink("../../../notes/scratch-that-was-tidied-away.md", link); err != nil {
		t.Fatal(err)
	}
	if dirty := b.App.MemoryDirtyPaths("dev"); !strings.Contains(strings.Join(dirty, " "), "handle.vault") {
		t.Fatalf("git does not offer the symlink to the commit here: %v", dirty)
	}
	appendOrders(t, repo, "dev", "- a lesson landed beside the filtered symlink.\n")

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if landing.Memory == nil || landing.Memory.Held != "" {
		t.Fatalf("a symlink was held on a filter that never applies to it: %+v", landing.Memory)
	}
	if dirty := b.App.MemoryDirtyPaths("dev"); len(dirty) != 0 {
		t.Fatalf("the kill left the persona's memory uncommitted: %v", dirty)
	}
	if body := mustGit(t, repo, "show", "HEAD:"+ConstitutionSourceDir+"/personas/dev/ORDERS.md"); !strings.Contains(body, "beside the filtered symlink") {
		t.Errorf("the lesson is not in the commit:\n%s", body)
	}
}

// ranger-base-cjjm5: an untracked path under a git clean filter commits the
// FILTER'S OUTPUT, and the untracked-file arm above reads the worktree's raw
// INPUT — bytes the commit never takes. The fixture's raw text already
// carries the credential shape UPPERCASED, so once (?i) is in the regex (it
// is, as of the sibling bead) that arm would hold anyway just by reading the
// raw bytes directly — for the wrong reason, and without ever asking about
// the filter. The assertion below is what tells the two apart: it requires
// the hold to NAME the filter, which only a `git check-attr` consultation
// can produce. Measured on git 2.50.1: a lowercasing `tr A-Z a-z` clean
// filter over `*.vault` leaves an untracked `vault.vault` whose raw text is
// uppercase and whose committed blob would have been lowercase.
func TestKillHoldsAnUntrackedFileUnderACleanFilter(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)

	personaDir := filepath.Join(repo, ConstitutionSourceDir, "personas", "dev")
	attrsRel := ConstitutionSourceDir + "/personas/dev/.gitattributes"
	write(t, filepath.Join(personaDir, ".gitattributes"), "*.vault filter=up\n")
	mustGit(t, repo, "config", "filter.up.clean", "tr A-Z a-z")
	mustGit(t, repo, "add", "--", attrsRel)
	mustGit(t, repo, "commit", "-q", "-m", "configure the up filter", "--", attrsRel)

	devSession(t, b, "s1")
	before := mustGit(t, repo, "rev-parse", "HEAD")

	const leaked = "SK-ANT-API03-GGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGG"
	vault := filepath.Join(personaDir, "vault.vault")
	write(t, vault, leaked+"\n")
	if dirty := b.App.MemoryDirtyPaths("dev"); !strings.Contains(strings.Join(dirty, " "), "vault.vault") {
		t.Fatalf("git does not offer the untracked file to the commit here: %v", dirty)
	}
	appendOrders(t, repo, "dev", "- a lesson that has to wait for the operator.\n")

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if after := mustGit(t, repo, "rev-parse", "HEAD"); after != before {
		t.Fatalf("the filtered file was committed as %s:\n%s", after, headFiles(t, repo))
	}
	line := landing.Memory.Line()
	if !strings.Contains(line, "vault.vault") || !strings.Contains(line, "filter") || !strings.Contains(line, "up") {
		t.Errorf("the hold must name the path and the filter: %q", line)
	}
	if strings.Contains(line, leaked) {
		t.Errorf("the refusal echoed the credential: %q", line)
	}
	if st := mustGit(t, repo, "diff", "--cached", "--name-only"); strings.TrimSpace(st) != "" {
		t.Errorf("a held commit left paths staged: %q", st)
	}
}

// The other direction, without which the test above is green over an arm
// that holds every untracked file: an ordinary untracked file in a
// filter-less memory dir still lands. `git check-attr` answers
// "unspecified" for it and the commit proceeds exactly as before this bead.
func TestAnUntrackedFileWithNoFilterStillLands(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")

	personaDir := filepath.Join(repo, ConstitutionSourceDir, "personas", "dev")
	write(t, filepath.Join(personaDir, "notes", "plain.md"), "an ordinary note\n")
	appendOrders(t, repo, "dev", "- a lesson landed beside a plain file.\n")

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if landing.Memory == nil || landing.Memory.Held != "" {
		t.Fatalf("a plain untracked file held the commit: %+v", landing.Memory)
	}
	if dirty := b.App.MemoryDirtyPaths("dev"); len(dirty) != 0 {
		t.Fatalf("the kill left the persona's memory uncommitted: %v", dirty)
	}
	if body := mustGit(t, repo, "show", "HEAD:"+ConstitutionSourceDir+"/personas/dev/notes/plain.md"); !strings.Contains(body, "ordinary note") {
		t.Errorf("the plain file is not in the commit:\n%s", body)
	}
}

// ─── what the sweep takes ────────────────────────────────────────────────────

// ranger-base-c9m7: the sweep takes the persona's whole memory dir, and that
// dir is also where a persona WORKS — five `myai-suite*.out` captures of test
// stdout were committed as one persona's standing orders. The answer is not
// an allowlist of blessed names: of the 29 files tracked under `personas/` on
// the instance that measured this, four are deliberate work an allowlist of
// ORDERS.md-and-pending would have stopped landing SILENTLY. It is git's own
// ignore instead, seeded per persona and in the persona's own hands.
//
// Two-way on purpose. A test that only asserted the `.out` stayed out would
// be just as green over a sweep that had quietly stopped taking anything.
func TestTheSweepHonorsThePersonasOwnIgnore(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	dir := filepath.Join(repo, ConstitutionSourceDir, "personas", "dev")
	write(t, filepath.Join(dir, "myai-suite.out"), "ok  \tgithub.com/x/y\t31.4s\n")
	write(t, filepath.Join(dir, "notes", "probe.md"), "- what the probe measured, and why\n")
	appendOrders(t, repo, "dev", "- a lesson.\n")

	if _, err := b.KillSessionAndLandOpts("s1", KillOpts{}); err != nil {
		t.Fatal(err)
	}
	got := headFiles(t, repo)
	if strings.Contains(got, "myai-suite.out") {
		t.Errorf("an ignored evidence file was committed as standing orders:\n%s", got)
	}
	for _, want := range []string{ConstitutionSourceDir + "/personas/dev/ORDERS.md", ConstitutionSourceDir + "/personas/dev/notes/probe.md"} {
		if !strings.Contains(got, want) {
			t.Errorf("the sweep stopped taking %s, so the ignore is a mute and not a filter:\n%s", want, got)
		}
	}
	// Not merely uncommitted: an ignored path is not dirty either, so it
	// never costs a future kill a landing turn.
	if dirty := b.App.MemoryDirtyPaths("dev"); len(dirty) != 0 {
		t.Errorf("the ignored file still reads as memory to land: %v", dirty)
	}
	// And the file is left where the persona put it. The sweep declines to
	// commit it; it is not the sweep's to remove.
	if _, err := os.Stat(filepath.Join(dir, "myai-suite.out")); err != nil {
		t.Errorf("the sweep disturbed the persona's own file: %v", err)
	}
}

// A persona only has an ignore because a launch seeded one, and it only
// stays the persona's because nothing rewrites it afterwards. Both halves,
// because a seed that overwrote would make the file useless the first time
// anyone edited it.
func TestEnsureMemoryDirSeedsTheIgnoreOnceAndLeavesItAlone(t *testing.T) {
	t.Parallel()
	ag := &AgentFile{Name: "dev", MemoryDir: filepath.Join(t.TempDir(), "dev")}
	if err := ag.EnsureMemoryDir(); err != nil {
		t.Fatal(err)
	}
	ignore := filepath.Join(ag.MemoryDir, ".gitignore")
	body, err := os.ReadFile(ignore)
	if err != nil {
		t.Fatalf("a materialized memory dir has no ignore: %v", err)
	}
	if !strings.Contains(string(body), "*.out") {
		t.Errorf("the seeded ignore does not cover the evidence files that motivated it:\n%s", body)
	}

	write(t, ignore, "*.json\n")
	appendOrders := "# Standing orders — dev\n- a lesson the persona wrote.\n"
	write(t, filepath.Join(ag.MemoryDir, "ORDERS.md"), appendOrders)
	if err := ag.EnsureMemoryDir(); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(ignore); string(b) != "*.json\n" {
		t.Errorf("a launch overwrote the persona's own ignore: %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(ag.MemoryDir, "ORDERS.md")); string(b) != appendOrders {
		t.Errorf("a launch overwrote the persona's own orders: %q", b)
	}
}

// ─── the landing turn ────────────────────────────────────────────────────────

// The turn is gated on the persona HAVING memory no commit holds. Without
// that gate every reap costs a real turn — the ~30-session sweeps this
// instance does in a day included — for a session with nothing to say.
func TestKillSpendsNoTurnOnAPersonaWithNothingToLand(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	memoryRepo(t, b)
	devSession(t, b, "s1")

	var out strings.Builder
	if _, err := b.KillSessionAndLandOpts("s1", KillOpts{Land: true, Out: &out}); err != nil {
		t.Fatal(err)
	}
	if log := calls(t, fake); strings.Contains(log, "agent prompt") {
		t.Errorf("a clean memory must cost no turn:\n%s", log)
	}
}

// And when there IS something, the turn happens — with the prompt that says
// this session is ENDING, and that the persona must not try to commit its
// own orders (in its own worktree it cannot; the launcher does it).
func TestKillLandsThePlaneWhenThereIsMemoryToLand(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	m, _ := b.readMeta("s1")
	appendOrders(t, repo, "dev", "- a lesson.\n")

	var out strings.Builder
	if _, err := b.KillSessionAndLandOpts("s1", KillOpts{Land: true, Out: &out}); err != nil {
		t.Fatalf("%v\n%s", err, out.String())
	}
	log := calls(t, fake)
	iWait, iPrompt, iClose := strings.Index(log, "agent wait"), strings.Index(log, "agent prompt"), strings.Index(log, "workspace close "+m.Workspace)
	if iWait < 0 || iPrompt < iWait || iClose < iPrompt {
		t.Fatalf("expected wait → prompt → close, got %d/%d/%d:\n%s", iWait, iPrompt, iClose, log)
	}
	for _, want := range []string{
		"about to be CLOSED",
		"nothing takes over",
		"ORDERS.md",
		"Do NOT commit that file",
		"Push only what your own guardrails permit",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("kill landing prompt missing %q:\n%s", want, log)
		}
	}
	if !strings.Contains(out.String(), "landing s1") {
		t.Errorf("a kill that has become slow must say why while it is being slow: %q", out.String())
	}
	// The commit is taken AFTER the workspace closes, so the last writer to
	// that file is gone before it is read.
	if iCommit := strings.Index(log, "workspace close"); iCommit < 0 {
		t.Fatal("no close in the log")
	}
	if dirty := b.App.MemoryDirtyPaths("dev"); len(dirty) != 0 {
		t.Errorf("the turn ran but the memory did not land: %v", dirty)
	}
}

// A turn that never settles stops the kill — the same answer relaunch gives,
// for the same reason: closing a workspace whose agent may be mid-commit is
// the loss this path exists to prevent. And it says so loudly, because a
// kill that silently became a no-op is its own surprise.
func TestKillRefusesWhileTheLandingTurnIsUnsettled(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	m, _ := b.readMeta("s1")
	appendOrders(t, repo, "dev", "- a lesson.\n")
	os.WriteFile(filepath.Join(fake, "wait-status"), []byte("working"), 0o644)

	var out strings.Builder
	_, err := b.KillSessionAndLandOpts("s1", KillOpts{Land: true, Out: &out})
	if err == nil || !strings.Contains(err.Error(), "NOT killed") || !strings.Contains(err.Error(), "--no-land") {
		t.Fatalf("a working session must be refused, naming the way through: %v", err)
	}
	if strings.Contains(calls(t, fake), "workspace close") {
		t.Error("a refused kill must not close the workspace")
	}
	if m2, ok := b.readMeta("s1"); !ok || m2.Workspace != m.Workspace {
		t.Errorf("a refused kill must leave the session alone: %+v", m2)
	}

	// --no-land is the way through, and it declines the TURN only: the
	// commit is what makes the memory durable and it still happens. A
	// wedged session's memory is not less worth keeping than a settled
	// one's — it is more.
	out.Reset()
	if _, err := b.KillSessionAndLandOpts("s1", KillOpts{Out: &out}); err != nil {
		t.Fatalf("--no-land: %v\n%s", err, out.String())
	}
	if strings.Contains(calls(t, fake), "agent prompt") {
		t.Errorf("--no-land must not prompt:\n%s", calls(t, fake))
	}
	if dirty := b.App.MemoryDirtyPaths("dev"); len(dirty) != 0 {
		t.Fatalf("--no-land dropped the memory instead of committing it: %v", dirty)
	}
	if got := headFiles(t, repo); strings.TrimSpace(got) != ConstitutionSourceDir+"/personas/dev/ORDERS.md" {
		t.Errorf("--no-land committed the wrong thing:\n%s", got)
	}
}

// ─── the homes that have nothing to land ─────────────────────────────────────

// The default install keeps `personas/` outside git, and posse must not
// require the operator to have made one a checkout. A kill there is exactly
// the kill that shipped before this bead: no commit, no line, no error.
func TestKillSaysNothingWhenTheHomeKeepsMemoryOutsideGit(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	devSession(t, b, "s1")
	write(t, filepath.Join(b.App.PersonasDir(), "dev", "ORDERS.md"), "# Standing orders\n")

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{Land: true})
	if err != nil {
		t.Fatal(err)
	}
	if landing.Memory != nil || len(landing.Lines()) != 0 {
		t.Errorf("a non-git memory dir must be silent, got %+v", landing.Memory)
	}
	if log := calls(t, fake); strings.Contains(log, "agent prompt") {
		t.Errorf("nothing landable must cost no turn:\n%s", log)
	}
}

// ─── the porcelain read ──────────────────────────────────────────────────────

// `-z` spends a SECOND field on a rename's source path — it drops the
// ` -> ` spelling the human format uses. Left in place that field is read as
// a record whose first four bytes are a path's, and the scan is then aimed
// at a filename made of somebody's directory name.
func TestPorcelainZKeepsRenamesAndOddPathsWhole(t *testing.T) {
	t.Parallel()
	d := ConstitutionSourceDir + "/personas/dev/"
	in := []byte("R  " + d + "NEW.md\x00" + d + "OLD.md\x00 M " + d + "two words.md\x00?? " + d + "plain.md\x00")
	got := porcelainZChanges(in)
	want := []memoryChange{
		{Path: d + "NEW.md"},
		{Path: d + "two words.md"},
		{Path: d + "plain.md", Untracked: true},
	}
	if len(got) != len(want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("record %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

// ─── the path that actually reaps ────────────────────────────────────────────

// The end-of-pass auto-reaper is where sessions are destroyed at scale —
// ~30 in a day on the instance this bead was filed from — so it is the path
// where memory was actually being lost. It commits, and it spends no landing
// turn doing it: the bead is closed and the agent has settled, so the
// persona already had its wrap-up, and N bounded turns in a row would stall
// the pass this sweep is an epilogue to.
func TestAutoReapCommitsThePersonaMemoryAndSpendsNoTurn(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	writePersona(t, b.App, "ranger", "[go]")
	b.Bd = Bd{Bin: fakeBinFor(t, "bd")}
	con := memoryRepo(t, b, "ranger")
	repo := wtqaRepo(t, b.App, `[{"id":"a-1","title":"t","labels":["go"]}]`, `[{"id":"a-1","status":"closed"}]`)
	idleClaude(t, fake)

	session := SessionForBead("ranger", repo, "a-1")
	tr, err := b.App.EnsureSessionTree(repo, session, nil)
	if err != nil {
		t.Fatal(err)
	}
	fakeBdInTree(t, repo, tr.Path, `[{"id":"a-1","status":"closed"}]`)
	commitIn(t, tr.Path, "fix.txt", "the persona's work\n", "a-1: the fix")
	if _, err := d.Run("", "", 0); err != nil {
		t.Fatal(err)
	}
	// The lesson the persona appended while it worked, which nothing but
	// this sweep will ever commit.
	appendOrders(t, con, "ranger", "- a lesson the reap must not lose.\n")

	write(t, filepath.Join(repo, "fake-ready.json"), `[]`)
	agePrompt(t, b, session, d.PromptGrace+time.Minute)
	d2 := newTestDispatcher(t, b)
	if _, err := d2.Run("", "", 0); err != nil {
		t.Fatal(err)
	}
	out := dispatcherOut(d2)

	if _, ok := b.readMeta(session); ok {
		t.Fatalf("the sweep did not reap the session:\n%s", out)
	}
	if dirty := b.App.MemoryDirtyPaths("ranger"); len(dirty) != 0 {
		t.Fatalf("the reap left the persona's memory uncommitted: %v\n%s", dirty, out)
	}
	if body := mustGit(t, con, "show", "HEAD:"+ConstitutionSourceDir+"/personas/ranger/ORDERS.md"); !strings.Contains(body, "must not lose") {
		t.Errorf("the lesson is not in the commit:\n%s", body)
	}
	if !strings.Contains(out, "ranger memory committed") {
		t.Errorf("the sweep must say what it did with the memory:\n%s", out)
	}
	// Not "no agent prompt" — the pass sent this session its WORK prompt,
	// and that is in the same log. What must be absent is the landing turn,
	// which is the only thing that says this.
	if log := calls(t, fake); strings.Contains(log, "about to be CLOSED") {
		t.Errorf("the sweep must spend no landing turn:\n%s", log)
	}
}

// The path-limiting rests on the memory dir being under PersonasDir, and
// filepath.Join resolves `..` without complaint — so a persona name that
// climbs out of it would aim the commit at the constitution, which is the
// one thing the parent bead states in capitals. LoadAgent does not check
// names; this does.
//
// The home here is the constitution's own ConstitutionSourceDir directory,
// NOT the symlinked shape the other tests use, and that is the whole point:
// filepath.Join cleans `..` LEXICALLY, so through a symlinked `personas/`
// the climb lands harmlessly back in the home. It is the plain-subdirectory
// home — the constitution's `agents/` a real sibling of its `personas/`
// inside one checkout — where `../agents` resolves to the constitution and
// the guard is the only thing in the way.
func TestMemoryLandingRefusesAPersonaNameThatClimbsOut(t *testing.T) {
	t.Parallel()
	repo := wtRepo(t)
	write(t, filepath.Join(repo, ConstitutionSourceDir, "agents", "dev.md"), "the constitution\n")
	write(t, filepath.Join(repo, ConstitutionSourceDir, "personas", "dev", "ORDERS.md"), "# Standing orders — dev\n")
	mustGit(t, repo, "add", "--", ConstitutionSourceDir)
	mustGit(t, repo, "commit", "-q", "-m", "seed", "--", ConstitutionSourceDir)
	a := NewAppAt(filepath.Join(repo, ConstitutionSourceDir))
	if a.PersonasDir() != filepath.Join(repo, ConstitutionSourceDir, "personas") {
		t.Fatalf("fixture is not the shape under test: %s", a.PersonasDir())
	}
	// The constitution, dirty, one directory up from every memory dir — and
	// reachable from it by name.
	write(t, filepath.Join(repo, ConstitutionSourceDir, "agents", "dev.md"), "rewritten\n")
	write(t, filepath.Join(repo, ConstitutionSourceDir, "agents", "new.md"), "unratified\n")
	before := mustGit(t, repo, "rev-parse", "HEAD")

	for _, name := range []string{"../agents", "..", ".", "dev/../../agents", "/etc"} {
		if got := a.MemoryDirtyPaths(name); got != nil {
			t.Errorf("persona %q reached %v", name, got)
		}
		if l := a.LandPersonaMemory(name, "posse kill x", ""); l != nil {
			t.Errorf("persona %q landed something: %+v", name, l)
		}
	}
	if after := mustGit(t, repo, "rev-parse", "HEAD"); after != before {
		t.Fatalf("a climbing persona name committed %s:\n%s", after, headFiles(t, repo))
	}
	if st := mustGit(t, repo, "status", "--porcelain", "--", ConstitutionRepoMarker); !strings.Contains(st, ConstitutionRepoMarker) {
		t.Errorf("the constitution's own change must still be uncommitted: %q", st)
	}
	// And the ordinary name still works in this shape, so the test above is
	// about the CLIMB and not about a fixture nothing can reach.
	write(t, filepath.Join(repo, ConstitutionSourceDir, "personas", "dev", "ORDERS.md"), "# Standing orders — dev\n- a lesson.\n")
	if l := a.LandPersonaMemory("dev", "posse kill x", ""); l == nil || l.SHA == "" {
		t.Fatalf("a valid persona must still land here: %+v", l)
	}
	if got := headFiles(t, repo); strings.Contains(got, ConstitutionRepoMarker) {
		t.Errorf("the valid landing took the constitution:\n%s", got)
	}
}

// ─── the diff the scan reads is git's, not the box's ─────────────────────────

// ranger-base-r5wpk. Both diff arms of the scan PARSE git's output, so every
// setting that changes what a diff looks like is an input to a credential
// check. Measured on git 2.50.1, each of these ALONE empties the plus lines
// while `--numstat` still counts `1 0`, so neither the scan nor the binary
// hold fires and the landing commits under a success line:
// diff.external, GIT_EXTERNAL_DIFF, a diff.<driver>.command or .textconv
// reached through the memory dir's own .gitattributes, and color.ui=always.
//
// Nobody set any of them on the box this was filed from — the realistic
// setter is the operator's global gitconfig, which is why this is a guard
// against accident rather than against a persona (one that wants a secret in
// a git object can commit it directly). The accident's shape is the worst
// available: fail-open, silent, with a success line.
//
// All of them at once, plus diff.noprefix for the attribution half, because
// a fix that answers all but one is the same hole. The fixture asserts the
// bare argv really is emptied here first — otherwise this is green over a
// git that ignores the whole lot.
func TestTheCredentialScanReadsGitsDiffWhateverTheConfigurationSays(t *testing.T) {
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	dev := filepath.Join(repo, ConstitutionSourceDir, "personas", "dev")

	// The .gitattributes driver, landed by hand: it is a tracked file of the
	// memory dir like any other, and a persona's own dir always could carry
	// one. Its textconv and command both point at a program that prints one
	// fixed line, which is what any external differ looks like from here:
	// output that is not a diff.
	conv := filepath.Join(t.TempDir(), "conv.sh")
	write(t, conv, "#!/bin/sh\nprintf 'converted\\n'\n")
	if err := os.Chmod(conv, 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(dev, ".gitattributes"), "* diff=demo\n")
	mustGit(t, repo, "add", "--", ConstitutionSourceDir+"/personas/dev/.gitattributes")
	mustGit(t, repo, "commit", "-q", "-m", "a diff driver on the memory dir", "--", ConstitutionSourceDir+"/personas/dev/.gitattributes")
	mustGit(t, repo, "config", "diff.demo.textconv", conv)
	mustGit(t, repo, "config", "diff.demo.command", conv)
	mustGit(t, repo, "config", "diff.external", conv)
	mustGit(t, repo, "config", "color.ui", "always")
	// Attribution: without a pinned prefix the `+++ b/` header stops saying
	// `b/`, and the refusal then names no file at all.
	mustGit(t, repo, "config", "diff.noprefix", "true")
	t.Setenv("GIT_EXTERNAL_DIFF", conv)
	before := mustGit(t, repo, "rev-parse", "HEAD")

	const leaked = "sk-ant-api03-EEEEEEEEEEEEEEEEEEEEEEEEEEEEEEEE"
	appendOrders(t, repo, "dev", "- the key that worked: "+leaked+"\n")
	// The rig has to be shown able to fail: under this configuration the
	// argv the scan used before this bead reads NO added lines at all. If
	// this git honors none of it, the assertions below measure nothing.
	if d := mustGit(t, repo, "diff", "HEAD", "--unified=0", "--", "."); strings.Contains(d, "\n+"+"sk-ant") {
		t.Fatalf("this git ignores the configuration under test, so nothing here is pinned:\n%s", d)
	}

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if after := mustGit(t, repo, "rev-parse", "HEAD"); after != before {
		t.Fatalf("a credential shape was committed as %s:\n%s", after, headFiles(t, repo))
	}
	line := landing.Memory.Line()
	if !strings.Contains(line, "ORDERS.md:2") || !strings.Contains(line, "an Anthropic key") {
		t.Errorf("the refusal must still name the file, the line and the shape: %q", line)
	}
	if strings.Contains(line, leaked) {
		t.Errorf("the refusal echoed the credential: %q", line)
	}
}

// diff.relative is the one that defeats the binary hold specifically, and it
// needs its own test because that hold runs BEFORE the plus-line scan and
// would never be reached in the test above. Set, `--numstat` names
// `capture.bin` where the hold joins it under the checkout ROOT — so the
// stat fails, the modification is read as a deletion, and a binary file
// carrying a credential lands with nothing scanned.
func TestTheBinaryHoldSurvivesDiffRelative(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	blob := filepath.Join(repo, ConstitutionSourceDir, "personas", "dev", "capture.bin")
	write(t, blob, "harmless\x00bytes\n")
	mustGit(t, repo, "add", "--", ConstitutionSourceDir+"/personas/dev/capture.bin")
	mustGit(t, repo, "commit", "-q", "-m", "a binary artefact in the memory dir", "--", ConstitutionSourceDir+"/personas/dev/capture.bin")
	mustGit(t, repo, "config", "diff.relative", "true")
	before := mustGit(t, repo, "rev-parse", "HEAD")

	const leaked = "sk-ant-api03-FFFFFFFFFFFFFFFFFFFFFFFFFFFFFFFF"
	write(t, blob, "harmless\x00bytes\n"+leaked+"\n")
	// Two fixture guards. The file must be binary to git, and the setting
	// must actually be moving the path — a numstat that still spells the
	// full path here would make the hold below prove nothing.
	dev := filepath.Join(repo, ConstitutionSourceDir, "personas", "dev")
	rel, err := gitRaw(dev, "diff", "HEAD", "--numstat", "-z", "--", ".")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(rel), "-\t-\tcapture.bin\x00") {
		t.Fatalf("this git does not honor diff.relative here, so nothing is pinned: %q", rel)
	}

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if after := mustGit(t, repo, "rev-parse", "HEAD"); after != before {
		t.Fatalf("a file the scan cannot read was committed as %s:\n%s", after, headFiles(t, repo))
	}
	if line := landing.Memory.Line(); !strings.Contains(line, "capture.bin") || !strings.Contains(line, "not checked for credentials") {
		t.Errorf("the hold must name the file and say it was not checked: %q", line)
	}
}

// ranger-base-txd57, folded in here: a diff renders an ADDED line by
// prepending `+`, so a memory line that itself begins with `++ ` arrives at
// the parser as `+++ …` — and deciding "header" by prefix alone made the one
// line carrying the credential the one line never scanned. Nothing in the
// live ORDERS files starts that way, which is why it is a note and not an
// incident, but it is git's own format ambiguity and the fix is a boolean.
func TestTheDiffScanReadsAnAddedLineThatLooksLikeAFileHeader(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	before := mustGit(t, repo, "rev-parse", "HEAD")

	// Both header spellings, in the order the format writes them, so the
	// pin covers `+++ b/` as well as the bare `+++ ` — and a decoy line
	// ahead of the hit, so a parser that swallowed it as a header would be
	// caught by the LINE NUMBER too, not only by the file name.
	const leaked = "sk-ant-api03-GGGGGGGGGGGGGGGGGGGGGGGGGGGGGGGG"
	appendOrders(t, repo, "dev", "++ b/decoy.md\n++ "+leaked+"\n")
	d := mustGit(t, repo, "diff", "HEAD", "--unified=0", "--", ".")
	if !strings.Contains(d, "\n+++ sk-ant") || !strings.Contains(d, "\n+++ b/decoy.md") {
		t.Fatalf("the fixture does not render as header-shaped added lines, so this pins nothing:\n%s", d)
	}

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if after := mustGit(t, repo, "rev-parse", "HEAD"); after != before {
		t.Fatalf("a header-shaped credential line was committed as %s:\n%s", after, headFiles(t, repo))
	}
	line := landing.Memory.Line()
	// Line 3: the seed line, the decoy, then the key.
	if !strings.Contains(line, "ORDERS.md:3") || !strings.Contains(line, "an Anthropic key") {
		t.Errorf("the refusal must name the file, the line and the shape: %q", line)
	}
	if strings.Contains(line, "decoy.md") {
		t.Errorf("an added line was read as a file header: %q", line)
	}
	if strings.Contains(line, leaked) {
		t.Errorf("the refusal echoed the credential: %q", line)
	}
}

// The other half of that boolean, and the one that keeps the fix from being
// a wedge: the real header still has to be read as a header. A two-file diff
// where the credential is in the SECOND file must name the second file — if
// `+++ b/` stopped resolving, every refusal would name the wrong path or
// none, which is a refusal an operator cannot act on.
func TestTheDiffScanStillAttributesAHitToItsOwnFile(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	agentPerLaunch(t, fake)
	repo := memoryRepo(t, b)
	devSession(t, b, "s1")
	notes := filepath.Join(repo, ConstitutionSourceDir, "personas", "dev", "notes.md")
	write(t, notes, "# notes\n")
	mustGit(t, repo, "add", "--", ConstitutionSourceDir+"/personas/dev/notes.md")
	mustGit(t, repo, "commit", "-q", "-m", "a second tracked memory file", "--", ConstitutionSourceDir+"/personas/dev/notes.md")
	before := mustGit(t, repo, "rev-parse", "HEAD")

	// ORDERS.md sorts first and is clean prose; the hit is in notes.md.
	appendOrders(t, repo, "dev", "- an ordinary lesson.\n")
	const leaked = "sk-ant-api03-HHHHHHHHHHHHHHHHHHHHHHHHHHHHHHHH"
	write(t, notes, "# notes\n- the key that worked: "+leaked+"\n")

	landing, err := b.KillSessionAndLandOpts("s1", KillOpts{})
	if err != nil {
		t.Fatal(err)
	}
	if after := mustGit(t, repo, "rev-parse", "HEAD"); after != before {
		t.Fatalf("a credential shape was committed as %s:\n%s", after, headFiles(t, repo))
	}
	line := landing.Memory.Line()
	if !strings.Contains(line, "notes.md:2") {
		t.Errorf("the refusal must name the file the hit is IN, at its new line: %q", line)
	}
	if strings.Contains(line, "ORDERS.md") {
		t.Errorf("the refusal named the wrong file: %q", line)
	}
}
