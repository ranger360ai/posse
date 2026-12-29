//go:build !posse_arm2 && !posse_arm3

package posse

// QA, ranger-base-e284p — in a CHAINED pre-push slot both hooks read git's
// ref list: posse-pre-push's credential scan (ranger-base-i4c9y) and the
// neighbour the dispatcher execs into. The render used to run ours with
// </dev/null, so the scan saw no stdin and said SKIPPED on every push.
// Everything here runs the dispatcher as git does, with stub hooks that
// record what they were handed; nothing is asserted from the text alone.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const e284pRefs = "refs/heads/main a1 refs/heads/main b1\nrefs/tags/v1 a2 refs/tags/v1 b2\n"

// e284pChain writes body at <hooks>/pre-push, a posse-pre-push stub that
// records its stdin to ours.txt and exits oursExit, and a neighbour stub that
// records its argv and stdin to theirs.txt.
func e284pChain(t *testing.T, body string, oursExit int) (hooks string) {
	t.Helper()
	hooks = gitTempDir(t)
	write := func(name, s string) {
		if err := WriteExecutable(filepath.Join(hooks, name), []byte(s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	write("pre-push", body)
	write("posse-pre-push", "#!/bin/sh\ncat > \"$(dirname \"$0\")/ours.txt\"\nexit "+strconv.Itoa(oursExit)+"\n")
	write("theirs-pre-push", "#!/bin/sh\n{ echo \"argv[$*]\"; cat; } > \"$(dirname \"$0\")/theirs.txt\"\n")
	return hooks
}

// A caller may put its own `PATH=` in env and it WINS: os/exec keeps the last
// value for a duplicate key, and the default below is typed first for that
// reason (e284pFailingMktemp is the one caller that uses it).
func e284pRun(t *testing.T, hooks string, env ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(filepath.Join(hooks, "pre-push"), "origin", "https://example.invalid/x.git")
	cmd.Stdin = strings.NewReader(e284pRefs)
	cmd.Env = append([]string{"PATH=" + PathOutsideGates("")}, env...)
	out, err := cmd.CombinedOutput()
	if ee, ok := err.(*exec.ExitError); ok {
		return string(out), ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return string(out), 0
}

func e284pRead(t *testing.T, hooks, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(hooks, name))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

func TestQAChainedPrePushFeedsTheRefListToBothHooks(t *testing.T) {
	t.Parallel()
	hooks := e284pChain(t, chainHookDispatcherWith("pre-push", "theirs-pre-push"), 0)
	if out, code := e284pRun(t, hooks); code != 0 {
		t.Fatalf("a passing gate must let the chain through: code=%d %q", code, out)
	}
	if got := e284pRead(t, hooks, "ours.txt"); got != e284pRefs {
		t.Errorf("posse-pre-push must read the WHOLE ref list (the credential scan judges it):\n got %q\nwant %q", got, e284pRefs)
	}
	want := "argv[origin https://example.invalid/x.git]\n" + e284pRefs
	if got := e284pRead(t, hooks, "theirs.txt"); got != want {
		t.Errorf("the neighbour must get its argv and the WHOLE ref list too:\n got %q\nwant %q", got, want)
	}
	// The capture is unlinked before either hook runs: nothing is left in
	// TMPDIR. Checked in a TMPDIR of our own so a sibling's file is not ours.
	tmp := t.TempDir()
	if _, code := e284pRun(t, hooks, "TMPDIR="+tmp); code != 0 {
		t.Fatal("rerun failed")
	}
	if ents, _ := os.ReadDir(tmp); len(ents) != 0 {
		t.Errorf("the dispatcher left its capture behind: %v", ents)
	}
}

// The gate's refusal still ends the slot, with its own status.
func TestQAChainedPrePushRefusalStillEndsTheSlot(t *testing.T) {
	t.Parallel()
	hooks := e284pChain(t, chainHookDispatcherWith("pre-push", "theirs-pre-push"), 3)
	if _, code := e284pRun(t, hooks); code != 3 {
		t.Errorf("the gate's exit status must be the slot's: got %d want 3", code)
	}
	if got := e284pRead(t, hooks, "theirs.txt"); got != "" {
		t.Errorf("a refused push must not reach the neighbour: %q", got)
	}
}

// e284pFailingMktemp returns a PATH= entry whose first element holds an
// `mktemp` that always fails, silently, and nothing else — so the dispatcher
// resolves ours and every other utility in the body as before.
//
// WHY A STUB AND NOT AN ABSENT TMPDIR (ranger-base-5aqfk, from
// ranger-base-xvmxg's triage). This arm used to point TMPDIR at a directory
// that does not exist. GNU coreutils' mktemp fails there; darwin's does not
// — it falls back and the dispatcher SUCCEEDS, so all three assertions below
// read a green push: code=0, empty output, both stubs run. MEASURED
// 2026-12-29, macos-latest arm 1, which is the only venue that ever saw it
// and is the leg ranger-base-e284p (9f7bf897) turned red. The product stayed
// fail-closed either way; what went unmeasured on darwin was the GUARD. A
// stub asks the dispatcher's question directly and on every platform —
// mktemp failed, so refuse — instead of asking it through one coreutils
// build's choices about a temp root, and it leaves the discriminator below
// intact: the stub prints nothing, so with the mktemp guard deleted `t` is
// empty, `cat >"$t"` fails on the empty filename, and cat's guard refuses in
// its place exactly as the mutation run found.
func e284pFailingMktemp(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := WriteExecutable(filepath.Join(dir, "mktemp"), []byte("#!/bin/sh\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return "PATH=" + dir + string(os.PathListSeparator) + PathOutsideGates("")
}

// A capture that cannot be made refuses: running ours on an empty stdin is
// the silent skip this bead replaced.
func TestQAChainedPrePushRefusesWhenTheCaptureFails(t *testing.T) {
	t.Parallel()
	hooks := e284pChain(t, chainHookDispatcherWith("pre-push", "theirs-pre-push"), 0)
	out, code := e284pRun(t, hooks, e284pFailingMktemp(t))
	if code == 0 || !strings.Contains(out, "posse pre-push dispatcher") {
		t.Errorf("a failed capture must refuse and say why: code=%d %q", code, out)
	}
	// WHICH guard refused, and not merely that one did (ranger-base-pgdh2).
	// The render has two — mktemp's and cat's — and an mktemp that exits
	// nonzero trips the first. Asserting only the shared "posse pre-push
	// dispatcher" prefix could not tell them apart, so DELETING the mktemp
	// guard left this test green: with `t` unset, `cat >"$t"` fails on the empty
	// filename and cat's guard refuses in its place. MEASURED 2026-12-26 by
	// planting that deletion in a throwaway worktree — the product stayed
	// fail-closed (which is why this is the pin's gap and not a hole in the
	// fix), but the guard the ASSUMED on ranger-base-e284p names was held by
	// nothing. The guard's own sentence is the discriminator.
	if !strings.Contains(out, "mktemp failed; refusing rather than judge an empty ref list") {
		t.Errorf("the mktemp guard must be the one that refused, in its own words: %q", out)
	}
	if e284pRead(t, hooks, "ours.txt") != "" || e284pRead(t, hooks, "theirs.txt") != "" {
		t.Error("neither hook may run past a failed capture")
	}
}

// The pre-e284p renders are what installed chains carry. The legacy body is
// pinned against the bytes that shipped — a renderer change cannot quietly
// move what "legacy" means — and both forms are recognised and upgraded.
func TestQALegacyDevNullPrePushChainIsRecognisedAndUpgraded(t *testing.T) {
	t.Parallel()
	shipped := "#!/bin/sh\nd=$(dirname \"$0\")\n\"$d/posse-pre-push\" \"$@\" </dev/null || exit $?\n" +
		"[ -x \"$d/bd-pre-push\" ] || exit 0\nexec \"$d/bd-pre-push\" \"$@\"\n"
	if got := legacyDevNullChainWith("pre-push", "bd-pre-push", true); got != shipped {
		t.Fatalf("the legacy render is not the bytes that shipped:\n got %q\nwant %q", got, shipped)
	}
	unguarded := strings.Replace(shipped, "[ -x \"$d/bd-pre-push\" ] || exit 0\n", "", 1)
	if got := legacyChainHookDispatcherWith("pre-push", "bd-pre-push"); got != unguarded {
		t.Fatalf("the pre-xo65 render is not the bytes that shipped:\n got %q\nwant %q", got, unguarded)
	}
	// The legacy body really did starve ours — the defect, shown.
	starved := e284pChain(t, legacyDevNullChainWith("pre-push", "theirs-pre-push", true), 0)
	if _, code := e284pRun(t, starved); code != 0 || e284pRead(t, starved, "ours.txt") != "" {
		t.Errorf("the legacy body is expected to hand ours an empty stdin; it did not")
	}
	if !isChainHookDispatcher(chainHookDispatcherWith("pre-push", "bd-pre-push"), "pre-push") {
		t.Error("the current render must be recognised")
	}
	if isLegacyChainRender(chainHookDispatcherWith("pre-push", "bd-pre-push"), "pre-push", "bd-pre-push") {
		t.Error("the current render must not be read as legacy")
	}
	for _, slot := range []string{"pre-push", "prepare-commit-msg"} {
		if isLegacyChainRender(chainHookDispatcherWith(slot, "bd-"+slot), slot, "bd-"+slot) {
			t.Errorf("%s: the current render must not be read as legacy", slot)
		}
	}

	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	for name, body := range map[string]string{"guarded": shipped, "unguarded": unguarded} {
		t.Run(name, func(t *testing.T) {
			repo := gitTempDir(t)
			if out, err := exec.Command("git", "-C", repo, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
				t.Fatalf("git init: %v %s", err, out)
			}
			hooks := filepath.Join(repo, ".git", "hooks")
			if _, err := InstallPrePushHook(repo); err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(filepath.Join(hooks, "pre-push"), filepath.Join(hooks, "posse-pre-push")); err != nil {
				t.Fatal(err)
			}
			if err := WriteExecutable(filepath.Join(hooks, "pre-push"), []byte(body), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := WriteExecutable(filepath.Join(hooks, "bd-pre-push"), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
				t.Fatal(err)
			}
			if _, err := InstallPrePushHook(repo); err != nil {
				t.Fatalf("reinstall over a pre-e284p chain must succeed: %v", err)
			}
			b, err := os.ReadFile(filepath.Join(hooks, "pre-push"))
			if err != nil {
				t.Fatal(err)
			}
			if want := chainHookDispatcherWith("pre-push", "bd-pre-push"); string(b) != want {
				t.Errorf("the dispatcher must be upgraded in place:\n got %q\nwant %q", string(b), want)
			}
		})
	}
}
