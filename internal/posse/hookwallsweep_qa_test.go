//go:build posse_arm2

package posse

// QA pins for ranger-base-ixv4 — the hook wall swept across every repo config
// declares, from two places that fire without anyone deciding to check.
//
// THE DEFECT. The L3 hook bodies are compiled into the binary, so every hook
// on a box is a COPY that was correct when it was written. Only a session
// create (which refreshes the COMMON hooks dir of the repo it was cut from,
// and no other) and a typed `posse gates install-hooks` re-render one. So the
// wall exists where sessions launch and goes stale everywhere else — and
// the constitution repo, which HOLDS the promoted set, holds no session. Its
// prepare-commit-msg waved a promoted-class commit through hours after
// ranger-base-ak3e shipped the arm that refuses exactly that. probeL3Hooks
// already asks the right question (ADR 0023: identity at the dispatch path,
// behavior of our own render); it was only ever asked about one repo.
//
// WHAT EACH ARM IS FOR, and why a green one measures something:
//   - FRESH is the wrong-arm control. A sweep that finds a finding everywhere
//     is not a detector; the fixture installs from the renderer under test and
//     must come back clean.
//   - STALE is the regression that shipped: a body that still carries our
//     marker, is still +x and still refuses. A presence check passes it.
//   - STAMP is the half identity would hide if identity were normalized: a
//     PRIVATE repo carrying a PUBLIC-stamped hook leaks ops-class beads. Here
//     the render is built per repo from that repo's own configured visibility,
//     so identity subsumes it — pinned by name so it stays subsumed.
//   - ABSENT-FILE vs FOREIGN: the common real case is a repo the operator
//     declared and never installed into. Naming a foreign hook that is not
//     there sends the reader looking for a file to inspect.
//   - NOTHING MEASURED is the pass earned by looking at nothing.
//   - The two WIRING pins are the whole bead: a control nothing calls is the
//     state this bead was filed about.

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// A repo carrying exactly what this build renders is FRESH — the arm that
// makes every finding below mean something. Without it a sweep that always
// finds a finding would pass every other pin here.
func TestHookWallSweepPassesRepoCarryingThisBuildsRender(t *testing.T) {
	a, _ := hwsFixture(t, map[string]string{"pub": VisibilityPublic, "priv": VisibilityPrivate}, "pub", "priv")
	s := a.SweepHookWall()
	if s.Declared != 2 || s.Measured != 2 {
		t.Fatalf("declared=%d measured=%d, want 2/2", s.Declared, s.Measured)
	}
	if s.Findings != 0 {
		t.Fatalf("a freshly installed wall reported %d finding(s):\n%v", s.Findings, s.Repos)
	}
	out, found := hwsReport(t, a, "pin")
	if found {
		t.Fatalf("ReportHookWall reported a finding over a fresh wall:\n%s", out)
	}
	if !strings.Contains(out, "2 repo(s) carry this binary's render") {
		t.Fatalf("clean line missing — a check whose passing is invisible is a check nobody knows ran:\n%s", out)
	}
}

// The regression that shipped: still ours, still +x, still refuses — and three
// days behind the binary. Only byte identity sees it.
func TestHookWallSweepCatchesAStaleBodyThatStillRefuses(t *testing.T) {
	a, dirs := hwsFixture(t, map[string]string{"pub": VisibilityPublic, "priv": VisibilityPrivate}, "pub", "priv")
	p := hwsHook(t, dirs["priv"], "prepare-commit-msg")
	body, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	// Delete one sentence of guidance, exactly the shape of the real
	// staleness: the marker survives, the refusal survives, the advice rots.
	stale := strings.Replace(string(body), "git diff --no-ext-diff HEAD -- <paths>", "git diff", 1)
	if stale == string(body) {
		t.Skip("render no longer carries the erba sentence this fixture ages")
	}
	if err := WriteExecutable(p, []byte(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if !ownsHook(stale, sharedIndexMarker) {
		t.Fatal("fixture no longer carries our marker — it would be caught as foreign, not as stale")
	}

	out, found := hwsReport(t, a, "pin")
	if !found {
		t.Fatalf("a stale body that still refuses was waved through:\n%s", out)
	}
	if !strings.Contains(out, dirs["priv"]) || !strings.Contains(out, "ours but stale") {
		t.Fatalf("finding does not name the repo and why:\n%s", out)
	}
	if strings.Contains(out, dirs["pub"]) {
		t.Fatalf("the untouched repo was reported too — the sweep is not discriminating:\n%s", out)
	}
}

// pre-push carries no visibility stamp, so nothing about it varies per repo:
// its own arm, pinned separately, because a sweep that only ever looked at
// prepare-commit-msg would pass every pin above.
func TestHookWallSweepCatchesAStalePrePush(t *testing.T) {
	a, dirs := hwsFixture(t, map[string]string{"priv": VisibilityPrivate}, "priv")
	p := hwsHook(t, dirs["priv"], "pre-push")
	body, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteExecutable(p, append(body, []byte("\n# aged\n")...), 0o755); err != nil {
		t.Fatal(err)
	}
	out, found := hwsReport(t, a, "pin")
	if !found || !strings.Contains(out, "L3 pre-push hook") || !strings.Contains(out, "ours but stale") {
		t.Fatalf("a stale pre-push was waved through:\n%s", out)
	}
}

// The half identity would hide if identity were normalized over the stamp: a
// private repo carrying a public-stamped hook is the one that leaks.
func TestHookWallSweepCatchesAStampThatDisagreesWithConfig(t *testing.T) {
	a, dirs := hwsFixture(t, map[string]string{"priv": VisibilityPrivate}, "priv")
	p := hwsHook(t, dirs["priv"], "prepare-commit-msg")
	// Plant the PUBLIC render — a whole, current, marker-bearing hook that
	// is stale in exactly one line, the one that decides the exemption.
	if err := WriteExecutable(p, []byte(a.CommitGuardHook(VisibilityPublic, a.OpsPatternSet())), 0o755); err != nil {
		t.Fatal(err)
	}
	if v, _ := a.BeadsVisibility(dirs["priv"]); v != VisibilityPrivate {
		t.Fatalf("fixture config did not take: visibility is %q", v)
	}
	out, found := hwsReport(t, a, "pin")
	if !found {
		t.Fatalf("a private repo carrying the public render passed the sweep:\n%s", out)
	}

	// The other direction, and the one that matters more
	// (ranger-base-qxwd): config-public / stamp-private is SILENT and fails
	// toward disclosure — the ops-class guard is simply off in a repo the
	// operator has since declared public. Same compare, so it must be the
	// same finding; a check that only ever saw the loud direction would
	// pass everything above.
	cfg, err := os.ReadFile(a.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	flipped := strings.Replace(string(cfg), ": "+VisibilityPrivate, ": "+VisibilityPublic, 1)
	if flipped == string(cfg) {
		t.Fatal("fixture config carries no private entry to flip")
	}
	if err := os.WriteFile(a.ConfigPath, []byte(flipped), 0o644); err != nil {
		t.Fatal(err)
	}
	if v, _ := a.BeadsVisibility(dirs["priv"]); v != VisibilityPublic {
		t.Fatalf("fixture flip did not take: visibility is %q", v)
	}
	if err := WriteExecutable(p, []byte(a.CommitGuardHook(VisibilityPrivate, a.OpsPatternSet())), 0o755); err != nil {
		t.Fatal(err)
	}
	if out, found := hwsReport(t, a, "pin"); !found {
		t.Fatalf("a private-stamped hook in a repo config now calls public passed the sweep — this is the direction that fails toward disclosure:\n%s", out)
	}
}

// A declared repo nobody ever installed into: the common real case. The line
// must say so rather than name a foreign hook that is not there.
func TestHookWallSweepNamesAnUninstalledSlotAsUninstalled(t *testing.T) {
	a, dirs := hwsFixture(t, map[string]string{"priv": VisibilityPrivate}, "priv")
	if err := os.Remove(hwsHook(t, dirs["priv"], "prepare-commit-msg")); err != nil {
		t.Fatal(err)
	}
	out, found := hwsReport(t, a, "pin")
	if !found {
		t.Fatalf("a repo with no commit wall at all passed the sweep:\n%s", out)
	}
	if !strings.Contains(out, "no hook installed at all") {
		t.Fatalf("an absent hook was described as something else:\n%s", out)
	}
	if strings.Contains(out, "foreign hook") {
		t.Fatalf("an absent hook was reported as foreign — the reader goes looking for a file that is not there:\n%s", out)
	}
}

// A hook posse did not write is still a finding, and keeps its own wording:
// the remedy differs (install-hooks refuses to overwrite it and prints the
// chain to paste instead).
func TestHookWallSweepReportsAForeignHookAsForeign(t *testing.T) {
	a, dirs := hwsFixture(t, map[string]string{"priv": VisibilityPrivate}, "priv")
	p := hwsHook(t, dirs["priv"], "prepare-commit-msg")
	if err := WriteExecutable(p, []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	out, found := hwsReport(t, a, "pin")
	if !found || !strings.Contains(out, "foreign hook") {
		t.Fatalf("a foreign hook was not reported as foreign:\n%s", out)
	}
}

// Config outliving a checkout is ordinary. It is not evidence about a wall,
// and it must not be reported as one — but with EVERY declared repo gone the
// sweep has measured nothing, and "no findings" would be a pass earned by
// looking at nothing.
func TestHookWallSweepSeparatesAbsentReposFromFindings(t *testing.T) {
	a, dirs := hwsFixture(t, map[string]string{"priv": VisibilityPrivate, "gone": VisibilityPrivate}, "priv", "gone")
	if err := os.RemoveAll(dirs["gone"]); err != nil {
		t.Fatal(err)
	}
	s := a.SweepHookWall()
	if s.Declared != 2 || s.Measured != 1 || s.Findings != 0 {
		t.Fatalf("declared=%d measured=%d findings=%d, want 2/1/0 — an absent checkout is not a stale wall", s.Declared, s.Measured, s.Findings)
	}
	seen := map[string]string{}
	for _, r := range s.Repos {
		seen[r.Config] = r.Skip
	}
	// Config, not Dir: Dir is absResolve'd, and on darwin the temp root is
	// behind a symlink (/var → /private/var), so a comparison against the
	// raw fixture path matches nothing and the assertion is dead. Measured
	// exactly that way — a mutant renaming the skip reason killed no pin.
	if len(seen) != 2 {
		t.Fatalf("sweep reported %d repos, want both declared: %v", len(seen), seen)
	}
	if !strings.Contains(seen[dirs["gone"]], "absent") {
		t.Fatalf("the vanished repo was recorded as %q, not as absent", seen[dirs["gone"]])
	}
	if seen[dirs["priv"]] != "" {
		t.Fatalf("the present repo was skipped: %q", seen[dirs["priv"]])
	}
	out, found := hwsReport(t, a, "pin")
	if found || !strings.Contains(out, "1 repo(s) carry this binary's render") {
		t.Fatalf("absent repo turned into a finding:\n%s", out)
	}

	if err := os.RemoveAll(dirs["priv"]); err != nil {
		t.Fatal(err)
	}
	out, found = hwsReport(t, a, "pin")
	if found {
		t.Fatalf("nothing measured must not report a finding:\n%s", out)
	}
	if !strings.Contains(out, "nothing measured") {
		t.Fatalf("with no repo present the sweep claimed something:\n%s", out)
	}
	// And WHICH of them, with the reason (ranger-base-m97o0). `0 of 2 …
	// nothing measured` is a count over a list whose entries it does not
	// name, and this is the branch whose reader is most likely to be holding
	// the config they are about to edit.
	for _, name := range []string{"priv", "gone"} {
		if !strings.Contains(out, dirs[name]+"\n    absent") {
			t.Fatalf("declared repo %s was not named with its reason on the nothing-measured branch:\n%s", name, out)
		}
	}
}

// THE SCOPE OF THE CLEAN LINE'S CLAIM (ranger-base-9asz6). The clean line was
// `hook wall (promote): 6 repo(s) carry this binary's render` — a sentence a
// reader takes as a verdict on the BOX, over a sweep that is a verdict on one
// config list. posse reaches a repo's hooks dir by two routes, the launcher's
// install into the repo of a session's own launch dir and this sweep over the
// `beads_visibility:` keys, and both are scoped to a repo posse was told
// about. MEASURED 2026-12-14: two clones on a box were neither, held 43 crew
// worktrees between them, and had hooks dirs untouched since `git clone` —
// every seat having arrived by a hand-typed `git worktree add` from a session
// launched elsewhere. Nothing was broken and nothing reported anything, which
// is what a coverage claim with no stated scope buys.
//
// Pinned on the CLEAN path on purpose: the degraded branch already prints the
// config key of every repo it is talking about, so its scope is visible in its
// own output. The clean line is the one a reader trusts and stops reading, and
// it is the one that named no list. The denominator is asserted with a
// declared repo that is ABSENT, so `Declared` and `Measured` differ and a
// report that printed the same number twice cannot pass.
func TestHookWallSweepCleanLineNamesTheListItSwept(t *testing.T) {
	a, dirs := hwsFixture(t, map[string]string{"priv": VisibilityPrivate, "gone": VisibilityPrivate}, "priv", "gone")
	if err := os.RemoveAll(dirs["gone"]); err != nil {
		t.Fatal(err)
	}
	out, found := hwsReport(t, a, "pin")
	if found {
		t.Fatalf("a fresh wall reported a finding:\n%s", out)
	}
	if !strings.Contains(out, "1 repo(s) carry this binary's render") {
		t.Fatalf("clean line missing:\n%s", out)
	}
	// The denominator, and that it is the DECLARED count and not the measured
	// one said twice.
	if !strings.Contains(out, "of 2 declared in config beads_visibility:") {
		t.Fatalf("the clean line does not say how many repos were declared, so a reader cannot tell what it swept:\n%s", out)
	}
	// And the scope itself, in words: the count is about a list, and a clone
	// that is not on the list is reached by nothing here.
	if !strings.Contains(out, "a clone that list does not name is swept by nothing") {
		t.Fatalf("the clean line states a coverage claim without stating its scope — the whole of ranger-base-9asz6:\n%s", out)
	}
}

// THE GAP THE DENOMINATOR OPENS (ranger-base-m97o0). The pin above asserts
// that the clean line carries `of %d declared` — and that denominator, on its
// own, is a second unstated thing: `1 repo(s) carry this binary's render — of
// 2 declared` reads as "one declared repo does NOT carry the wall", which is a
// finding, and a finding is precisely what the clean branch has just
// established there isn't. MEASURED 2026-12-26 before this pin: against the
// fixture above the whole report was the clean line and the undeclared arm,
// and the `gone` repo appeared in neither.
//
// It escaped because the pin above constructs the divergent state as its
// FIXTURE — it removes a declared repo so Declared and Measured differ — and
// then asserts the ratio without reading what else the branch said about the
// repo it had just removed. So this pin is the same fixture read the other
// way round: not what the numerator claims, but whether the arithmetic closes.
// Measured + Managed + unmeasured == Declared, with every unmeasured repo
// named by the key the operator typed and the reason it was skipped.
//
// BOTH skip reasons, because the arm's filter is `r.Skip == ""` and not a
// reason: `absent — no such directory` from a declared repo that is gone, and
// `not a git repository` from a declared path that exists and never was one.
// The second is appended to the config the fixture wrote rather than declared
// through it — hwsFixture installs this build's hooks into everything it
// declares, and a plain directory takes none.
//
// AND THE KEY AS TYPED, ON EVERY BOX (ranger-base-r20gf). `plain` is declared
// with a TRAILING SLASH, which is a thing an operator types and which
// `filepath.Abs` — inside sweepHookWall's `absResolve(ExpandTilde(key))` —
// cleans away, so HookWallRepo.Config and .Dir differ here with no symlink
// anywhere. That is what hookWallSkipRows' own comment claims to be for, and
// before this spelling nothing in either arm could tell the two fields apart:
// the mutant that prints `r.Dir` was MEASURED green on 2026-12-26 and recorded
// as a venue gap readable only on darwin, where `/var` is behind a symlink.
// It is not a venue gap — it is this fixture's key spelling. MEASURED
// 2026-12-27, this box (Linux 7.2.15-1-omarchy, go1.27.3): with the slash, the
// `r.Dir` mutant reds here; without it, green.
func TestHookWallSweepCleanLineAccountsForTheGapInItsDenominator(t *testing.T) {
	a, dirs := hwsFixture(t, map[string]string{"priv": VisibilityPrivate, "gone": VisibilityPrivate}, "priv", "gone")
	if err := os.RemoveAll(dirs["gone"]); err != nil {
		t.Fatal(err)
	}
	plain := filepath.Join(filepath.Dir(dirs["priv"]), "plain")
	if err := os.MkdirAll(plain, 0o755); err != nil {
		t.Fatal(err)
	}
	cfg, err := os.ReadFile(a.ConfigPath)
	if err != nil {
		t.Fatal(err)
	}
	// The trailing slash is the whole of the discriminator: the key the
	// config carries, and the directory absResolve makes of it, are now two
	// different strings on any box.
	typed := plain + "/"
	if err := os.WriteFile(a.ConfigPath, append(cfg, []byte("  "+typed+": "+VisibilityPrivate+"\n")...), 0o644); err != nil {
		t.Fatal(err)
	}

	s := a.SweepHookWall()
	if s.Declared != 3 || s.Measured != 1 || s.Managed != 0 || s.Findings != 0 {
		t.Fatalf("declared=%d measured=%d managed=%d findings=%d, want 3/1/0/0 — the fixture is not the divergent state this pin is about",
			s.Declared, s.Measured, s.Managed, s.Findings)
	}

	out, found := hwsReport(t, a, "pin")
	if found {
		t.Fatalf("a skipped repo turned into a finding:\n%s", out)
	}
	if !strings.Contains(out, "1 repo(s) carry this binary's render — of 3 declared") {
		t.Fatalf("clean line missing or counting something else:\n%s", out)
	}
	// The arithmetic, said out loud. Without this line the reader of the ratio
	// above has no way to learn that the other two were never measured at all.
	if !strings.Contains(out, "2 of 3 declared in config beads_visibility: were not measured at all") {
		t.Fatalf("the clean line's denominator is 2 larger than its numerator and nothing accounts for the gap:\n%s", out)
	}
	// And each one by name and reason, so the account is a thing a reader can
	// act on rather than a second count.
	if !strings.Contains(out, dirs["gone"]+"\n    absent") {
		t.Fatalf("the declared repo that is gone is not named with its reason:\n%s", out)
	}
	// The KEY, as the config carries it — not the directory absResolve made
	// of it. A reader of this row is being sent to edit that file, so the
	// string in the row has to be a string that is in it.
	if !strings.Contains(out, typed+"\n    not a git repository") {
		t.Fatalf("the declared path that is not a repo is not named with its reason, spelled as the config spells it:\n%s", out)
	}
	if strings.Contains(out, plain+"\n    not a git repository") {
		t.Fatalf("the row prints the RESOLVED directory, so a reader sent to edit their config is handed a string that is not in it:\n%s", out)
	}
	// Not as a finding, and not as a repo that carries the wall: the counts
	// the ratio is built from must not have moved to make the gap close.
	if strings.Contains(out, "do NOT carry this binary's render") {
		t.Fatalf("an unmeasured repo was reported as a stale wall:\n%s", out)
	}
}

// An instance with no beads_visibility: block has made no claim for this to
// check. A line about it in every promote and every watch loop is noise about
// nothing.
func TestHookWallSweepIsSilentWhenConfigDeclaresNoRepo(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "config.yaml"), []byte("default_env: default\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := NewAppAt(home)
	out, found := hwsReport(t, a, "pin")
	if found || out != "" {
		t.Fatalf("sweep spoke over a config that declares no repo: %q", out)
	}
}

// ─── the wiring: a control nothing calls is the state this bead is about ─────

// promote's epilogue. It runs after the promote, beside ADR 0015 §7's dangling
// default_env tripwire and for the same reason: this is the operator's
// constitution touch point, and the constitution repo is the one whose wall
// goes stale first and is noticed last.
//
// Three promotes over one repo, walking it through uninstalled → fresh →
// stale. A pin that only asserted the heading would pass over a sweep wired to
// nothing; each verdict has to be the one the repo's state earns.
func TestPromoteEpilogueSweepsTheHookWall(t *testing.T) {
	t.Parallel()
	a, src, git := promoteFixture(t)
	repo := hwsRepo(t, gitTempDir(t), "declared")

	// The declaration travels IN the constitution, because promote copies
	// config.yaml over the home's — a beads_visibility: written straight
	// into the home would be replaced by the promote whose epilogue reads it.
	cfg := filepath.Join(src, "config.yaml")
	body, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cfg, append(body, []byte("beads_visibility:\n  "+repo+": private\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := git("add", "-A"); err != nil {
		t.Fatalf("git add: %s", out)
	}
	if out, err := git("commit", "-qm", "declare a guarded repo"); err != nil {
		t.Fatalf("git commit: %s", out)
	}

	run := func() string {
		t.Helper()
		var b bytes.Buffer
		if err := a.CmdPromote(&b, PromoteOpts{Source: src}); err != nil {
			t.Fatalf("promote: %v\n%s", err, b.String())
		}
		if !strings.Contains(b.String(), "hook wall (promote)") {
			t.Fatalf("promote's epilogue does not sweep the hook wall — the control fires nowhere:\n%s", b.String())
		}
		return b.String()
	}

	// 1. Declared and never installed into.
	if out := run(); !strings.Contains(out, repo) || !strings.Contains(out, "no hook installed at all") {
		t.Fatalf("epilogue did not name a declared repo with no wall in it:\n%s", out)
	}

	// 2. Installed from this build's renderer.
	if _, _, _, err := a.InstallCommitGuardHook(repo); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallPrePushHook(repo); err != nil {
		t.Fatal(err)
	}
	if out := run(); !strings.Contains(out, "1 repo(s) carry this binary's render") {
		t.Fatalf("epilogue did not clear a freshly installed wall — a sweep that always finds a finding is not a detector:\n%s", out)
	}

	// 3. Aged behind the binary.
	p := hwsHook(t, repo, "pre-push")
	hook, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteExecutable(p, append(hook, []byte("\n# aged\n")...), 0o755); err != nil {
		t.Fatal(err)
	}
	if out := run(); !strings.Contains(out, repo) || !strings.Contains(out, "ours but stale") {
		t.Fatalf("epilogue printed a heading but not the stale repo:\n%s", out)
	}
}

// The watch loop's preamble — once for the life of the loop, beside
// LaunchCapLine. Once and not per pass because the answer can only change when
// the binary does, and a loop IS a binary: a per-pass sweep would re-spawn git
// and sh for every configured repo forever to re-derive an answer that cannot
// have moved.
func TestWatchPreambleSweepsTheHookWallOncePerLoop(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	d := newTestDispatcher(t, b)
	repo := hwsRepo(t, gitTempDir(t), "declared")
	// beads: must point at a scratch dir — without it the dispatcher falls
	// back to the process cwd, which for `go test ./internal/posse` is inside
	// this worktree and resolves to the live fleet queue (ranger-base-uk0v).
	scratch := t.TempDir()
	if err := os.WriteFile(b.App.ConfigPath, []byte("beads:\n  - "+scratch+"\nbeads_visibility:\n  "+repo+": private\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// ranger-base-isq3: assert the line above took, rather than trusting the
	// write. An absent or misspelled `beads:` key is not an error and not a
	// red — BeadsDirs answers [""], the loop reads the operator's live queue
	// once per pass, and the only symptom is wall clock. That surfaces as a
	// flake on whoever happens to be running the suite, scaling with the
	// operator's unlanded worktree count rather than with anything in this
	// file. One equality check makes the regression deterministic and local.
	if got := b.App.BeadsDirs(); len(got) != 1 || got[0] != scratch {
		t.Fatalf("fixture is not hermetic: BeadsDirs() = %q, want [%q] — the loop below would read the live fleet queue", got, scratch)
	}
	if _, _, _, err := b.App.InstallCommitGuardHook(repo); err != nil {
		t.Fatal(err)
	}
	if _, err := InstallPrePushHook(repo); err != nil {
		t.Fatal(err)
	}
	p := hwsHook(t, repo, "pre-push")
	hook, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if err := WriteExecutable(p, append(hook, []byte("\n# aged\n")...), 0o755); err != nil {
		t.Fatal(err)
	}

	const wantPasses = 3
	tap := newPassTap(wantPasses)
	d.Out = tap
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() {
		select {
		case <-tap.reached:
			cancel()
		case <-ctx.Done():
		}
	}()
	done := make(chan int, 1)
	go func() { p, _ := d.Watch(ctx, "", "", 0, 10*time.Millisecond, 20*time.Millisecond); done <- p }()
	select {
	case <-done:
	// This deadline is a hang guard, not a budget, and the distinction is
	// the second half of ranger-base-isq3. ranger-base-fa55 raised it from
	// 30s to 90s and blamed the ~24-31s it was seeing on the ONE real
	// hook-wall sweep the preamble forks git and sh for; that diagnosis was
	// wrong. The cost was the cwd fallback above, and once ranger-base-uk0v
	// gave the fixture its own beads: the whole test — fixture, git init,
	// two hook installs, sweep and three passes — runs in ~1.2-1.4s
	// (measured 2026-09-02), so the sweep is a fraction of that.
	// Left at 90s deliberately: a ceiling ~60x the real cost is no longer a
	// number a slow box can reach, so it cannot be the flake it was, and it
	// still turns a wedged Watch into the tap dump below instead of a
	// package-wide `go test -timeout` panic. The pass count, not this
	// timer, is what ends the loop — tap.reached cancels ctx above.
	case <-time.After(90 * time.Second):
		t.Fatalf("watch never returned:\n%s", tap.String())
	}

	s := tap.String()
	if n := strings.Count(s, "hook wall (watch)"); n != 1 {
		t.Fatalf("hook wall swept %d time(s) across >=%d passes, want exactly 1 — the preamble is per loop, not per pass:\n%s", n, wantPasses, s)
	}
	if !strings.Contains(s, repo) || !strings.Contains(s, "ours but stale") {
		t.Fatalf("the watch preamble printed a heading but not the stale repo:\n%s", s)
	}
	if i, j := strings.Index(s, "hook wall (watch)"), strings.Index(s, passHeader); i > j {
		t.Fatalf("the sweep printed after the first pass, not as its preamble:\n%s", s)
	}
}
