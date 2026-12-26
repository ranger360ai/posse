package treepins

// QA pins for ranger-base-m6cm — the ADR 0019 "path 3" detective control.
//
// The defect this came from: ranger-base-zzc closed on a DELETE. The operator
// removed ~/.claude/.credentials.json at 2026-08-26 03:40, coordinator verified it
// clean at 03:05, and a new 994-byte file was created at 11:47:07 the same day
// — 8h06m later — with nothing on the box watching for two days. A one-shot
// remediation of a self-regenerating condition is not a control, so the check
// is now scripts/verify-credential-paths.sh and these are its arms.
//
// Two of them are the whole point:
//   - the RENAMED form. On 2026-08-23 the file was renamed, not removed
//     (.credentials.json.stale-20260823, same bytes, same mode). The instance
//     ADR 0019 D5 used to word the check as the exact path, which passes on
//     that box; it was reconciled to the glob on 2026-08-29 (rangerhq-m10j)
//     and this arm is why. The matcher is a glob or it is theatre.
//   - the EMPTY arm. With no config directory present the script has measured
//     nothing, and "no findings" would be a pass earned by looking at nothing
//     (the negative-control trap in NOTES). It must exit 2, not 0.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const cpScript = "scripts/verify-credential-paths.sh"

// cpRun executes the real script against a scratch HOME. CLAUDE_CONFIG_DIR is
// cleared unless a case sets it, so no case can read the operator's live box.
func cpRun(t *testing.T, home string, extraEnv ...string) (string, int) {
	t.Helper()
	return cpRunIn(t, "", home, extraEnv...)
}

// cpRunIn is cpRun from a chosen cwd ("" is the test's own), for the arms
// whose subject is what the sweep's cwd does to a value (ranger-base-l5v9k).
func cpRunIn(t *testing.T, cwd, home string, extraEnv ...string) (string, int) {
	t.Helper()
	abs, err := filepath.Abs(cpScript)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(abs)
	cmd.Dir = cwd
	cmd.Env = append([]string{"HOME=" + home, "PATH=" + os.Getenv("PATH")}, extraEnv...)
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("%s: %v\n%s", cpScript, err, out)
	}
	return string(out), code
}

// cpHome builds a scratch HOME with a .claude directory holding the named
// files. Contents are a marker string the script must never echo.
const cpMarker = "QA-CREDENTIAL-BODY-MUST-NOT-BE-PRINTED"

func cpHome(t *testing.T, names ...string) string {
	t.Helper()
	home := t.TempDir()
	dir := filepath.Join(home, ".claude")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, n := range names {
		if err := os.WriteFile(filepath.Join(dir, n), []byte(cpMarker), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return home
}

func TestQACredentialPathsCleanDirectoryPasses(t *testing.T) {
	t.Parallel()
	out, code := cpRun(t, cpHome(t))
	if code != 0 {
		t.Fatalf("exit %d, want 0\n%s", code, out)
	}
	// Positive witness: a pass must say what it looked at, so that "clean"
	// cannot be earned by scanning nothing.
	if !strings.Contains(out, "0 findings in 1 scanned") {
		t.Errorf("clean run must report the count it scanned:\n%s", out)
	}
}

func TestQACredentialPathsFindsTheExactName(t *testing.T) {
	t.Parallel()
	out, code := cpRun(t, cpHome(t, ".credentials.json"))
	if code != 1 {
		t.Fatalf("exit %d, want 1\n%s", code, out)
	}
	if !strings.Contains(out, "FINDING") || !strings.Contains(out, ".credentials.json") {
		t.Errorf("must name the file it found:\n%s", out)
	}
}

// The arm the exact-path wording did not have. A rename changes the name, not
// the exposure.
func TestQACredentialPathsFindsTheRenamedStaleForm(t *testing.T) {
	t.Parallel()
	out, code := cpRun(t, cpHome(t, ".credentials.json.stale-20260823"))
	if code != 1 {
		t.Fatalf("exit %d, want 1 — the glob is the whole point\n%s", code, out)
	}
	if !strings.Contains(out, ".credentials.json.stale-20260823") {
		t.Errorf("must name the renamed file:\n%s", out)
	}
}

// Metadata only. A control that prints the credential it found is worse than
// no control.
func TestQACredentialPathsNeverPrintsContent(t *testing.T) {
	t.Parallel()
	out, code := cpRun(t, cpHome(t, ".credentials.json"))
	if code != 1 {
		t.Fatalf("exit %d, want 1\n%s", code, out)
	}
	if strings.Contains(out, cpMarker) {
		t.Fatalf("script printed file CONTENT:\n%s", out)
	}
	for _, want := range []string{"mode ", "size ", "mtime "} {
		if !strings.Contains(out, want) {
			t.Errorf("finding lost its %q metadata column:\n%s", want, out)
		}
	}
}

// It must not find things that are not path 3, or every rotation learns to
// ignore it.
func TestQACredentialPathsIgnoresUnrelatedFiles(t *testing.T) {
	t.Parallel()
	out, code := cpRun(t, cpHome(t, "settings.json", "credentials.json", ".credentials-backup", "history.jsonl"))
	if code != 0 {
		t.Fatalf("exit %d, want 0 — matcher is too wide\n%s", code, out)
	}
}

// The empty arm: nothing present means nothing measured, and that is not a
// pass. Without this, deleting ~/.claude would read as a green check.
func TestQACredentialPathsRefusesToPassWhenNothingWasScanned(t *testing.T) {
	t.Parallel()
	out, code := cpRun(t, t.TempDir())
	if code != 2 {
		t.Fatalf("exit %d, want 2\n%s", code, out)
	}
	if strings.Contains(out, "clean") {
		t.Errorf("an unmeasured run must not say clean:\n%s", out)
	}
	if !strings.Contains(out, "nothing measured") {
		t.Errorf("must say it measured nothing:\n%s", out)
	}
}

// Setting the variable must not be a way to make a finding disappear.
func TestQACredentialPathsEnvOverrideCannotHideTheHomeFinding(t *testing.T) {
	t.Parallel()
	home := cpHome(t, ".credentials.json")
	alt := t.TempDir()
	out, code := cpRun(t, home, "CLAUDE_CONFIG_DIR="+alt)
	if code != 1 {
		t.Fatalf("exit %d, want 1 — CLAUDE_CONFIG_DIR hid the ~/.claude file\n%s", code, out)
	}
	if !strings.Contains(out, "2 scanned") {
		t.Errorf("both directories must be scanned:\n%s", out)
	}
}

// ranger-base-wd4be: the sweep scanned $CLAUDE_CONFIG_DIR and ~/.claude and
// had never heard of the variable that beats both. MEASURED off the shipped
// 2.1.258 bundle (internal/posse/credential.go credentialDir carries the
// source): CLAUDE_SECURESTORAGE_CONFIG_DIR when the variable is PRESENT,
// else CLAUDE_CONFIG_DIR, else ~/.claude. A file the runtime writes into a
// directory the sweep does not scan is exactly the condition this control
// exists to make impossible.
func TestQACredentialPathsScansTheSecureStorageDir(t *testing.T) {
	t.Parallel()
	sec := t.TempDir()
	if err := os.WriteFile(filepath.Join(sec, ".credentials.json"), []byte(cpMarker), 0o600); err != nil {
		t.Fatal(err)
	}
	out, code := cpRun(t, cpHome(t), "CLAUDE_SECURESTORAGE_CONFIG_DIR="+sec)
	if code != 1 {
		t.Fatalf("exit %d, want 1 — the directory the runtime actually writes was not scanned\n%s", code, out)
	}
	if !strings.Contains(out, sec) {
		t.Errorf("must name the file it found under the secure-storage dir:\n%s", out)
	}
}

// Same rule as the CLAUDE_CONFIG_DIR arm above, and the reason the script
// scans the UNION rather than the resolver's winner: the variable moves
// where the runtime writes NEXT, not what is already sitting in the home.
func TestQACredentialPathsSecureStorageCannotHideTheHomeFinding(t *testing.T) {
	t.Parallel()
	home := cpHome(t, ".credentials.json")
	out, code := cpRun(t, home, "CLAUDE_SECURESTORAGE_CONFIG_DIR="+t.TempDir())
	if code != 1 {
		t.Fatalf("exit %d, want 1 — CLAUDE_SECURESTORAGE_CONFIG_DIR hid the ~/.claude file\n%s", code, out)
	}
	if !strings.Contains(out, "2 scanned") {
		t.Errorf("both directories must be scanned:\n%s", out)
	}
}

// The present-but-empty arm. The runtime treats it as ~/.claude and it
// SHADOWS CLAUDE_CONFIG_DIR, so an empty value must not add a scanned
// directory — and must certainly not add the empty string, which would scan
// the cwd and report findings that are not path 3.
func TestQACredentialPathsEmptySecureStorageAddsNoDirectory(t *testing.T) {
	t.Parallel()
	home := cpHome(t, ".credentials.json")
	out, code := cpRun(t, home, "CLAUDE_SECURESTORAGE_CONFIG_DIR=")
	if code != 1 {
		t.Fatalf("exit %d, want 1 — the home finding is still the finding\n%s", code, out)
	}
	if !strings.Contains(out, "1 scanned") {
		t.Errorf("an empty value means ~/.claude, which is already the list — want 1 scanned:\n%s", out)
	}
	// The scanned COUNT alone does not witness this: an empty entry is a
	// directory that does not exist, so it never reaches the count and only
	// shows up as a line about a path with no name. The absent line is the
	// witness — with the home present, a well-behaved run has none.
	if strings.Contains(out, "absent") {
		t.Errorf("an empty value was added to the scan list as a directory:\n%s", out)
	}
}

// ranger-base-l5v9k: a RELATIVE value is refused, for either variable. posse
// resolves both against the launcher's cwd, which the sweep cannot know, and
// taken verbatim the same value read FINDING from one cwd and clean from
// another (MEASURED 2026-10-31, ranger-base-57045). Both cwds are run here:
// the one holding a planted file and the one that does not. Each must exit 2
// and say nothing that reads as clean, so the answer no longer depends on
// where the sweep was typed.
func TestQACredentialPathsRefusesARelativeConfigDir(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"CLAUDE_CONFIG_DIR", "CLAUDE_SECURESTORAGE_CONFIG_DIR"} {
		for _, val := range []string{"rel", "./rel", "rel/"} {
			planted := t.TempDir()
			if err := os.MkdirAll(filepath.Join(planted, "rel"), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(planted, "rel", ".credentials.json"), []byte(cpMarker), 0o600); err != nil {
				t.Fatal(err)
			}
			for _, cwd := range []string{planted, t.TempDir()} {
				out, code := cpRunIn(t, cwd, cpHome(t), name+"="+val)
				if code != 2 {
					t.Errorf("%s=%s from %s: exit %d, want 2\n%s", name, val, cwd, code, out)
				}
				if strings.Contains(out, "clean") || strings.Contains(out, "FINDING") {
					t.Errorf("%s=%s from %s: a refused run measured something:\n%s", name, val, cwd, out)
				}
				if !strings.Contains(out, name+"="+val+" is relative") || !strings.Contains(out, "nothing measured, not a pass") {
					t.Errorf("%s=%s: the refusal must name the variable and say it is not a pass:\n%s", name, val, out)
				}
				if strings.Contains(out, cpMarker) {
					t.Errorf("credential content printed:\n%s", out)
				}
			}
		}
	}
}

// The other side of the refusal: an absolute value, for either variable, is
// still scanned, and set-and-empty still means ~/.claude alone.
func TestQACredentialPathsStillScansAnAbsoluteConfigDir(t *testing.T) {
	t.Parallel()
	for _, name := range []string{"CLAUDE_CONFIG_DIR", "CLAUDE_SECURESTORAGE_CONFIG_DIR"} {
		dir := t.TempDir()
		if err := os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(cpMarker), 0o600); err != nil {
			t.Fatal(err)
		}
		out, code := cpRun(t, cpHome(t), name+"="+dir)
		if code != 1 || !strings.Contains(out, "FINDING  "+filepath.Join(dir, ".credentials.json")) {
			t.Errorf("%s=<absolute>: exit %d, want 1 naming the file\n%s", name, code, out)
		}
		out, code = cpRun(t, cpHome(t), name+"=")
		if code != 0 || !strings.Contains(out, "0 findings in 1 scanned") {
			t.Errorf("%s=<empty>: exit %d, want 0 over ~/.claude alone\n%s", name, code, out)
		}
	}
}

// Two variables naming the SAME directory is one directory. Without the
// dedup the run reports "3 scanned" and prints the same file twice, and a
// control whose count and finding list are inflated is one an operator
// learns to read past.
func TestQACredentialPathsDoesNotScanADirectoryTwice(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, ".credentials.json"), []byte(cpMarker), 0o600); err != nil {
		t.Fatal(err)
	}
	out, code := cpRun(t, cpHome(t), "CLAUDE_CONFIG_DIR="+dir, "CLAUDE_SECURESTORAGE_CONFIG_DIR="+dir)
	if code != 1 {
		t.Fatalf("exit %d, want 1\n%s", code, out)
	}
	if !strings.Contains(out, "2 scanned") {
		t.Errorf("the same directory named twice is one directory:\n%s", out)
	}
	if n := strings.Count(out, "FINDING"); n != 1 {
		t.Errorf("one file, %d findings printed:\n%s", n, out)
	}
}

// All three, all different: the union is what gets scanned.
func TestQACredentialPathsScansAllThreeWhenTheyDiffer(t *testing.T) {
	t.Parallel()
	home := cpHome(t)
	out, code := cpRun(t, home, "CLAUDE_CONFIG_DIR="+t.TempDir(), "CLAUDE_SECURESTORAGE_CONFIG_DIR="+t.TempDir())
	if code != 0 {
		t.Fatalf("exit %d, want 0\n%s", code, out)
	}
	if !strings.Contains(out, "0 findings in 3 scanned") {
		t.Errorf("want all three directories scanned:\n%s", out)
	}
}

// [ -d "$d" ] follows a symlink; find's starting point must too, or a
// symlinked config dir scans as empty (ranger-base-dpuf).
func TestQACredentialPathsFollowsASymlinkedConfigDir(t *testing.T) {
	t.Parallel()
	real := t.TempDir()
	if err := os.WriteFile(filepath.Join(real, ".credentials.json"), []byte(cpMarker), 0o600); err != nil {
		t.Fatal(err)
	}
	home := t.TempDir()
	if err := os.Symlink(real, filepath.Join(home, ".claude")); err != nil {
		t.Fatal(err)
	}
	out, code := cpRun(t, home)
	if code != 1 {
		t.Fatalf("exit %d, want 1 — a symlinked .claude hid the finding\n%s", code, out)
	}
	if !strings.Contains(out, "FINDING") || !strings.Contains(out, ".credentials.json") {
		t.Errorf("must name the file found through the symlink:\n%s", out)
	}
}

// Same trap, reached through CLAUDE_CONFIG_DIR — the header's own claim is
// that setting the variable cannot turn a finding into a silent pass.
func TestQACredentialPathsFollowsASymlinkedConfigDirEnv(t *testing.T) {
	t.Parallel()
	real := t.TempDir()
	if err := os.WriteFile(filepath.Join(real, ".credentials.json"), []byte(cpMarker), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := filepath.Join(t.TempDir(), "cfg")
	if err := os.Symlink(real, cfg); err != nil {
		t.Fatal(err)
	}
	out, code := cpRun(t, cpHome(t), "CLAUDE_CONFIG_DIR="+cfg)
	if code != 1 {
		t.Fatalf("exit %d, want 1 — a symlinked CLAUDE_CONFIG_DIR hid the finding\n%s", code, out)
	}
	if !strings.Contains(out, "FINDING") || !strings.Contains(out, ".credentials.json") {
		t.Errorf("must name the file found through the symlinked CLAUDE_CONFIG_DIR:\n%s", out)
	}
}

// A directory find cannot read is not evidence of clean — it is nothing
// measured, same reasoning as the present==0 arm (ranger-base-dpuf).
func TestQACredentialPathsRefusesToPassOverAnUnreadableDir(t *testing.T) {
	t.Parallel()
	if os.Getuid() == 0 {
		t.Skip("root ignores directory permission bits")
	}
	home := cpHome(t, ".credentials.json")
	dir := filepath.Join(home, ".claude")
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(dir, 0o755)

	out, code := cpRun(t, home)
	if code != 2 {
		t.Fatalf("exit %d, want 2\n%s", code, out)
	}
	if strings.Contains(out, "clean") {
		t.Errorf("an unreadable dir must not read as clean:\n%s", out)
	}
	if !strings.Contains(out, "nothing measured") {
		t.Errorf("must say it measured nothing:\n%s", out)
	}
}

func TestQACredentialPathsIsReadOnlyAndWired(t *testing.T) {
	t.Parallel()
	info, err := os.Stat(cpScript)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&0111 == 0 {
		t.Fatalf("%s is not executable", cpScript)
	}

	body, err := os.ReadFile(cpScript)
	if err != nil {
		t.Fatal(err)
	}
	src := string(body)
	// Deleting a live credential is the operator's, every time (ranger-base-66y),
	// and `security` is denied fleet-wide.
	for _, forbidden := range []string{"rm ", "rm -", "mv ", "unlink", "security ", "shred", "truncate"} {
		for _, line := range strings.Split(src, "\n") {
			s := strings.TrimSpace(line)
			if strings.HasPrefix(s, "#") {
				continue
			}
			if strings.Contains(s, forbidden) {
				t.Errorf("%s must not invoke %q — it is read-only: %s", cpScript, forbidden, s)
			}
		}
	}
	// The matcher is the glob, not the exact path.
	if !strings.Contains(src, "'.credentials.json*'") {
		t.Error("the matcher must be the .credentials.json* glob (a rename is not a removal)")
	}

	mk, err := os.ReadFile("Makefile")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(mk), "verify-credential-paths:\n\tscripts/verify-credential-paths.sh\n") {
		t.Error("Makefile lost the verify-credential-paths target")
	}
	if !strings.Contains(string(mk), "verify-credential-paths ") {
		t.Error("verify-credential-paths is not in .PHONY")
	}
}

// The runbook is the other half of "make the check run somewhere": a script
// nobody is told to run is the same parked check in a new location.
func TestQACredentialRotationRunbookCarriesTheCheck(t *testing.T) {
	t.Parallel()
	body, err := os.ReadFile("docs/runbooks/credential-rotation.md")
	if err != nil {
		t.Fatalf("docs/runbooks/credential-rotation.md is the runbook ranger-base-zzc promised: %v", err)
	}
	doc := string(body)
	for _, want := range []string{
		"make verify-credential-paths", // the command, runnable as written
		".credentials.json*",           // the glob, so doc and script cannot drift
		"rangerhq-m10j",                // whose page this is
		// Until 2026-08-29 this arm read "rangerhq-q65q" — the operator
		// decision the page's other three moves were parked behind, named
		// so a reader could see this section was NOT waiting with them.
		// They have landed, so that reference went with them and the arm
		// holds the fact that outlasted it instead: the file self-renews,
		// which is why the sweep exists and a delete is not a control.
		"ranger-base-1lza",
		"ranger-base-66y", // deleting is the operator's
	} {
		if !strings.Contains(doc, want) {
			t.Errorf("runbook must carry %q", want)
		}
	}
	if !strings.Contains(doc, "Exit 0 is clean") || !strings.Contains(doc, "not a pass") {
		t.Error("runbook must say how to read the exit codes, including that 2 is not a pass")
	}
}

// ranger-base-zm6yw (FINDING 2 of the ranger-base-wq349 verify): and the same
// refusal for $HOME, which is the directory the two arms above cannot reach.
//
// ranger-base-l5v9k closed the two config-dir variables. $HOME it did not:
// the dirs array is seeded with "$HOME/.claude" before add_dir is ever
// called, and the guard there asked only whether HOME was NON-EMPTY, never
// whether it was absolute. So the one directory this sweep always scans — the
// one an operator cannot opt out of, and the arm the script's own head comment
// says covers a present-but-empty CLAUDE_SECURESTORAGE_CONFIG_DIR — was still
// resolved against the sweep's own cwd. MEASURED 2026-10-31 (darwin 25.6.0,
// bash 3.2) before the fix, HOME=relhome with a credential file planted in
// A/relhome/.claude and both config-dir variables set-and-empty:
//
//	cwd=A -> "FINDING  relhome/.claude/.credentials.json", exit 1
//	cwd=B -> "clean    relhome/.claude",                   exit 0
//
// Both of ranger-base-57045's readings: the false clean, and a FINDING line
// naming a relative path that means nothing to whoever reads the report.
//
// This arm is the inversion the live-defect pin it replaces asked for. The
// defect pin shipped GREEN asserting the hole — its third assertion was that
// the two cwds DISAGREE, which no fix can satisfy — so the fix reddened it and
// that red was the instruction to write this. Both cwds now answer 2 and say
// so, which is the whole point: the verdict no longer depends on where the
// sweep was typed. "." is run beside them because it is the relative value a
// shell hands over by accident and the only one that reads as a directory
// that exists.
func TestQACredentialPathsRefusesARelativeHome(t *testing.T) {
	t.Parallel()
	cpRelHome := func(cwd, home string) (string, int) {
		t.Helper()
		abs, err := filepath.Abs(cpScript)
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(abs)
		cmd.Dir = cwd
		// HOME last so no earlier entry can win the dedup, and both config-dir
		// variables set-and-empty so this arm is HOME's alone: empty is what
		// add_dir skips, which keeps l5v9k's own refusal out of the way.
		cmd.Env = []string{
			"PATH=" + os.Getenv("PATH"),
			"CLAUDE_CONFIG_DIR=",
			"CLAUDE_SECURESTORAGE_CONFIG_DIR=",
			"HOME=" + home,
		}
		out, err := cmd.CombinedOutput()
		code := 0
		if ee, ok := err.(*exec.ExitError); ok {
			code = ee.ExitCode()
		} else if err != nil {
			t.Fatalf("%s: %v\n%s", cpScript, err, out)
		}
		return string(out), code
	}

	for _, rel := range []string{"relhome", "./relhome", "relhome/", "."} {
		// One cwd that HOLDS a credential file at the relative path and one
		// that does not. Before the fix these two disagreed; the pin is that
		// they now agree, and on a refusal.
		planted := t.TempDir()
		if err := os.MkdirAll(filepath.Join(planted, "relhome", ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(planted, "relhome", ".claude", ".credentials.json"), []byte(cpMarker), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(planted, ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(planted, ".claude", ".credentials.json"), []byte(cpMarker), 0o600); err != nil {
			t.Fatal(err)
		}
		empty := t.TempDir()
		if err := os.MkdirAll(filepath.Join(empty, "relhome", ".claude"), 0o755); err != nil {
			t.Fatal(err)
		}

		var codes []int
		for _, cwd := range []string{planted, empty} {
			out, code := cpRelHome(cwd, rel)
			codes = append(codes, code)
			if code != 2 {
				t.Errorf("HOME=%s from %s: exit %d, want 2", rel, cwd, code)
			}
			if strings.Contains(out, "clean") || strings.Contains(out, "FINDING") {
				t.Errorf("HOME=%s from %s: a refused run measured something:\n%s", rel, cwd, out)
			}
			if !strings.Contains(out, "HOME="+rel+" is relative") || !strings.Contains(out, "nothing measured, not a pass") {
				t.Errorf("HOME=%s: the refusal must name HOME and say it is not a pass:\n%s", rel, out)
			}
			if strings.Contains(out, cpMarker) {
				t.Errorf("credential content printed:\n%s", out)
			}
		}
		// The defect in one line, inverted: the same value from two cwds must
		// now reach the same verdict. This is the assertion that fails if the
		// refusal is ever replaced by resolving the value against $PWD.
		if codes[0] != codes[1] {
			t.Errorf("HOME=%s answered %d from one cwd and %d from the other — the verdict still depends on where the sweep was typed", rel, codes[0], codes[1])
		}
	}
}

// The other side of the HOME refusal, so the arm above cannot be satisfied by
// a script that refuses everything: an ABSOLUTE HOME is still scanned, and
// still finds the file in ~/.claude.
func TestQACredentialPathsStillScansAnAbsoluteHome(t *testing.T) {
	t.Parallel()
	home := cpHome(t, ".credentials.json")
	out, code := cpRunIn(t, t.TempDir(), home, "CLAUDE_CONFIG_DIR=", "CLAUDE_SECURESTORAGE_CONFIG_DIR=")
	if code != 1 {
		t.Fatalf("exit %d, want 1 — an absolute HOME must still be scanned\n%s", code, out)
	}
	if !strings.Contains(out, "FINDING  "+filepath.Join(home, ".claude", ".credentials.json")) {
		t.Errorf("must name the file it found under an absolute HOME:\n%s", out)
	}
}
