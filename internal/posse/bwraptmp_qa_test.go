//go:build !posse_arm2 && !posse_arm3

package posse

// Pins for ranger-base-7wdb7: the bwrap wall binds the seat's own directory
// over /tmp, so no walled seat writes, or reads, the host's shared /tmp.
//
// The render arms run on every host, against fixture trees. The live arm
// skips without Linux and bwrap, and carries a control that reaches the
// host's /tmp without the mount, so it measures the wall and not the probe.

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// The private /tmp mounts after the base and the hides and before every
// grant; a grant of /tmp itself is what it replaces, so it is not rendered;
// and a deny under /tmp that no grant re-opened renders nothing, because a
// bind from the host is what the mount keeps out.
func TestBwrapArgsBindsTheSeatTmpOverTheHosts(t *testing.T) {
	t.Parallel()
	root, bwAt := bwTree(t, []string{"proj", "run"}, nil)
	seatTmp := bwAt("seat", "tmp")
	underTmp := filepath.Join(bwrapTmpMount, "posse-7wdb7-never-there", "deny")

	argv, prep, err := BwrapArgs(bwAt("proj"),
		[]string{bwAt("proj"), bwrapTmpMount},
		SeatbeltCarveOut{
			Deny: []string{underTmp},
			Hide: []string{bwAt("run")},
			Tmp:  seatTmp,
		})
	if err != nil {
		t.Fatal(err)
	}
	line := strings.ReplaceAll(bwJoin(argv), root, "R")

	mount := bwIndex(argv, "--bind", seatTmp, bwrapTmpMount)
	if mount < 0 {
		t.Fatalf("no bind of the seat's tmp over %s:\n  %s", bwrapTmpMount, line)
	}
	if hide := bwIndex(argv, "--tmpfs", bwAt("run")); hide < 0 || hide > mount {
		t.Fatalf("the private tmp must follow the base and the hides:\n  %s", line)
	}
	if g := bwIndex(argv, "--bind", bwAt("proj"), bwAt("proj")); g < mount {
		t.Fatalf("a grant must mount AFTER the private tmp, or a grant under /tmp is buried:\n  %s", line)
	}
	if bwIndex(argv, "--bind", bwrapTmpMount, bwrapTmpMount) >= 0 {
		t.Fatalf("the host's /tmp is still granted on top of the seat's:\n  %s", line)
	}
	if strings.Contains(bwJoin(argv), underTmp) {
		t.Fatalf("a deny under /tmp binds the host's path back into the seat's tmp:\n  %s", line)
	}
	if got := bwPrep(prep); len(got) != 1 || !strings.Contains(got[0], seatTmp) {
		t.Fatalf("prep = %v, want exactly the mkdir of the seat's tmp %s", got, seatTmp)
	}
}

func TestBwrapArgsRefusesASeatTmpThatIsAFile(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"proj"}, []string{"seat-tmp"})
	_, _, err := BwrapArgs(bwAt("proj"), nil, SeatbeltCarveOut{Tmp: bwAt("seat-tmp")})
	if err == nil || !strings.Contains(err.Error(), "not a directory") {
		t.Fatalf("err = %v, want a refusal naming the file", err)
	}
}

// The producer: one dir per session dir, under its seat WALL dir (ADR 0100
// D1 — so no walled seat can write a component of the source, and the
// worktree remove that takes the wall dir takes it), and nothing for a home
// or session dir that is itself under /tmp.
func TestBwrapSeatTmpIsTheSeatsOwnAndStandsDownUnderTmp(t *testing.T) {
	t.Parallel()
	home, cwd := "/home/someone", "/home/someone/src/repo"
	got := bwrapSeatTmp(home, cwd)
	if want := filepath.Join(SeatWallDir(home, cwd), "tmp"); got != want {
		t.Fatalf("bwrapSeatTmp = %q, want %q", got, want)
	}
	if other := bwrapSeatTmp(home, "/home/someone/src/other"); other == got {
		t.Fatalf("two session dirs share one private tmp %q", got)
	}
	for _, c := range [][2]string{
		{"", cwd}, {home, ""},
		{"/tmp/h", "/tmp/h/src/repo"},
		{home, "/tmp/scratch/repo"},
	} {
		if g := bwrapSeatTmp(c[0], c[1]); g != "" {
			t.Errorf("bwrapSeatTmp(%q, %q) = %q, want none", c[0], c[1], g)
		}
	}
}

// The set: /tmp goes, a TMPDIR under it goes (it would bind a shared host
// dir back on top), and a named grant under /tmp that is not the TMPDIR
// stays — it is a PID's deliberate `writable:` extra.
func TestBwrapDropTmpGrantsTakesTmpAndATmpdirUnderIt(t *testing.T) {
	t.Parallel()
	set := []string{"/home/h/src/repo", "/tmp", "/tmp/launcher-tmp", "/tmp/named-extra"}
	got := strings.Join(bwrapDropTmpGrants(set, "/tmp/launcher-tmp"), " ")
	if got != "/home/h/src/repo /tmp/named-extra" {
		t.Fatalf("bwrapDropTmpGrants = %q", got)
	}
}

// ranger-base-1c91x: a launcher TMPDIR OUTSIDE /tmp is a shared host dir
// too, and the seat is already handed TMPDIR=/tmp, so it goes as well. Only
// it: the seat's own tree beside it, and a sibling with the TMPDIR as a name
// prefix, stay.
func TestBwrapDropTmpGrantsTakesATmpdirOutsideTmp(t *testing.T) {
	t.Parallel()
	set := []string{"/home/h/src/repo", "/tmp", "/home/h/tmp", "/home/h/tmp-named", "/tmp/named-extra"}
	got := strings.Join(bwrapDropTmpGrants(set, "/home/h/tmp"), " ")
	if got != "/home/h/src/repo /home/h/tmp-named /tmp/named-extra" {
		t.Fatalf("a TMPDIR outside /tmp must leave the set too: %q", got)
	}
	got = strings.Join(bwrapDropTmpGrants(set, ""), " ")
	if got != "/home/h/src/repo /home/h/tmp /home/h/tmp-named /tmp/named-extra" {
		t.Fatalf("no TMPDIR drops /tmp itself and nothing else: %q", got)
	}
}

// ranger-base-aurb8: the mount's grant goes under the spelling the SET
// carries, which is the resolved one — so the drop key has to be resolved
// too, and on darwin that is the whole of the rule.
//
// THE PLANT IS WHAT MAKES THIS READABLE HERE. `/tmp` and `/private/tmp` are
// one directory on darwin and two on this box, so the bug — a raw `"/tmp"`
// key against a set of `absResolve`d paths — is green on every linux leg and
// red on every macos one. ranger-base-al4n9's pin took the same route one
// mechanism over: plant the symlink, name it as the producer's spelling, and
// the darwin answer is readable from a box that is not darwin. Without the
// plant this pin would be green over the bug.
//
// The second arm is the FAILURE as CI read it (run 44974829306, job
// 137062263947): with the mount's grant left in, the staging-root deny
// (upgradePrivateDenied) sits inside a write grant, so bwrap's deny arm
// renders a `mkdir -p` for it on the HOST — which is the prep host fence's
// refusal and the 13 red rows.
func TestQABwrapDropTmpGrantsReadsTheMountsResolvedSpelling(t *testing.T) {
	t.Parallel()
	root := absResolve(t.TempDir())
	// darwin's own shape: the directory itself under `private`, and the
	// mount's name a link to it, so `absResolve` of the one is the other.
	resolved := filepath.Join(root, "private", "tmp")
	if err := os.MkdirAll(resolved, 0o755); err != nil {
		t.Fatal(err)
	}
	mount := filepath.Join(root, "tmp")
	if err := os.Symlink(resolved, mount); err != nil {
		t.Fatal(err)
	}
	// The set as `SeatbeltWritable` hands it over: every entry through its
	// own `add`, which is `absResolve`. Both of seatbeltTempGrants' spellings
	// of the mount are in it, because a direct BwrapArgs caller carries what
	// it was given.
	proj, extra := filepath.Join(root, "proj"), filepath.Join(resolved, "named-extra")
	set := []string{proj, absResolve(mount), resolved, extra}
	got := bwrapDropTmpGrantsOver(set, mount, "")
	if want := strings.Join([]string{proj, extra}, " "); strings.Join(got, " ") != want {
		t.Fatalf("bwrapDropTmpGrantsOver kept %q, want %q — the mount is %s, which resolves to %s, and a set of resolved paths spells it the second way: an unresolved drop key matches neither, so the blanket temp grant survives a render that has just bound a private /tmp over it (ranger-base-aurb8)",
			strings.Join(got, " "), want, mount, resolved)
	}
	// AND WHAT THAT GRANT REACHED. `posse upgrade`'s staging root is denied
	// under every blanket temp grant, and bwrap's deny arm preps an absent
	// deny that a write grant can bring into being — so a surviving grant
	// here is a `mkdir -p` on the host at launch, and in a test binary it is
	// the prep host fence's refusal (prephostfence.go) rather than a wall.
	staging := filepath.Join(resolved, upgradePrivateRootName)
	if writeGranted(got, staging) {
		t.Errorf("the dropped set still reaches %s: %v — the staging-root deny is then inside a write grant, which is what made bwrap's deny arm render a host mkdir for it on the macos leg", staging, got)
	}
	if !writeGranted(set, staging) {
		t.Fatal("CONTROL: the undropped set does not reach the staging root either, so the arm above is not grading the drop")
	}
}

// ranger-base-hhps5: and the SECOND key the same way. The drop set is built
// from two — the mount and the launcher's TMPDIR — and until this arm only
// the mount's was witnessed: MEASURED 2026-11-22 at 2866fdf4 (linux
// 7.2.15-1-omarchy, go1.27.3) by mutating `drop[absResolve(tmpdir)]` back to
// `drop[tmpdir]`, with the arm above and the two older drop pins
// (…TakesTmpAndATmpdirUnderIt, …TakesATmpdirOutsideTmp) and
// TestBwrapArgsBindsTheSeatTmpOverTheHosts ALL FOUR GREEN. Nothing in the
// tree noticed the loss, which is why this arm exists rather than a comment
// saying the line is correct.
//
// It is the mount arm's route, one key over, and it has to be: the mount
// arm's own fixture plants a symlinked MOUNT and hands it a tmpdir that
// needs no resolution, so it physically cannot produce the shape that grades
// this key. Here the TMPDIR is the planted link and the MOUNT is a plain
// directory, so the only resolution under grading is the one this arm is for.
//
// WHAT THE MISSING WITNESS WAS WORTH, and it is ranger-base-aurb8's sentence
// about the other key: on darwin a launcher TMPDIR of /var/folders/…/T
// resolves to /private/var/folders/…/T, and `SeatbeltWritable`'s `add` puts
// the RESOLVED spelling in the set. With this key raw, the drop misses, the
// box's shared temp grant survives a render that has just bound a private
// /tmp over it, and the seat keeps a write grant on a directory every seat on
// the box shares — the condition ranger-base-1c91x created this drop to
// remove.
func TestQABwrapDropTmpGrantsReadsTheTmpdirsResolvedSpelling(t *testing.T) {
	t.Parallel()
	root := absResolve(t.TempDir())
	// darwin's TMPDIR shape: the directory itself under `private`, the
	// launcher's own spelling a link to it.
	resolved := filepath.Join(root, "private", "var", "folders", "zz", "T")
	if err := os.MkdirAll(resolved, 0o755); err != nil {
		t.Fatal(err)
	}
	tmpdir := filepath.Join(root, "var", "folders", "zz", "T")
	if err := os.MkdirAll(filepath.Dir(tmpdir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(resolved, tmpdir); err != nil {
		t.Fatal(err)
	}
	// A mount that resolves to itself, so the mount's key cannot carry this
	// arm: a plain directory, as this box's /tmp is.
	mount := filepath.Join(root, "tmp")
	if err := os.MkdirAll(mount, 0o755); err != nil {
		t.Fatal(err)
	}
	// The set as `SeatbeltWritable` hands it over: every entry through its
	// own `add`, which is `absResolve`. So the launcher's TMPDIR is in it
	// under the resolved spelling and under no other.
	proj, sibling := filepath.Join(root, "proj"), resolved+"-named"
	set := []string{proj, mount, absResolve(tmpdir), sibling}

	// THE CONTROLS, BEFORE THE DROP, and both of them: the grant is there,
	// and it is there under the resolved spelling ONLY. Absent the second,
	// a raw key would match and this arm would be green over the bug — which
	// is exactly the state the mount arm's fixture leaves this key in.
	if !containsString(set, resolved) {
		t.Fatalf("CONTROL: the set does not carry the TMPDIR's resolved spelling %s, so this arm grades nothing: %v", resolved, set)
	}
	if containsString(set, tmpdir) {
		t.Fatalf("CONTROL: the set carries the launcher's own spelling %s, so a raw drop key would match it and this arm grades nothing: %v", tmpdir, set)
	}
	if !writeGranted(set, tmpdir) || !writeGranted(set, resolved) {
		t.Fatalf("CONTROL: the undropped set does not reach the TMPDIR under both spellings (%s, %s), so the arms below are not grading the drop: %v", tmpdir, resolved, set)
	}

	got := bwrapDropTmpGrantsOver(set, mount, tmpdir)
	if want := strings.Join([]string{proj, sibling}, " "); strings.Join(got, " ") != want {
		t.Fatalf("bwrapDropTmpGrantsOver kept %q, want %q — the launcher's TMPDIR is %s, which resolves to %s, and a set of resolved paths spells it the second way: an unresolved drop key matches neither entry, so the launcher's shared temp grant survives a render that has just handed the seat TMPDIR=%s instead (ranger-base-1c91x, ranger-base-hhps5)",
			strings.Join(got, " "), want, tmpdir, resolved, bwrapTmpMount)
	}
	// And under BOTH spellings, which is the claim and not the string compare
	// above: a grant the seat keeps under either name is a grant it keeps.
	for _, p := range []string{tmpdir, resolved} {
		if writeGranted(got, p) {
			t.Errorf("the dropped set still reaches the launcher TMPDIR as %s: %v", p, got)
		}
	}
	// The sibling with the TMPDIR as a name prefix stays, as it does in
	// TestBwrapDropTmpGrantsTakesATmpdirOutsideTmp — the drop is a path set
	// and not a prefix match, and resolving the key must not make it one.
	if !containsString(got, sibling) {
		t.Errorf("the drop took %s as well, which is a sibling of the TMPDIR and not inside it: %v", sibling, got)
	}
}

// The same at the render: a launcher TMPDIR under a fixture home, a session
// outside /tmp, and the rendered write set and argv carry no grant of it —
// while the seat's /tmp and TMPDIR=/tmp are what it gets instead.
func TestQABwrapRenderGrantsNoLauncherTmpdirOutsideTmp(t *testing.T) {
	// No t.Parallel: the fixture sets HOME, TMPDIR and the CLI home variables.
	f := wrcFixtureIn(t, wallUngrantedDir(t))
	launcherTmp := filepath.Join(f.home, "launcher-tmp")
	if err := os.MkdirAll(launcherTmp, 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("TMPDIR", launcherTmp)
	// The control: the write set the wall started from DOES carry it, so the
	// arm below measures the drop and not a grant that was never there.
	lt := absResolve(launcherTmp)
	if w := f.a.SeatbeltWritable(f.ag, f.dir, f.gates, "~/.codex"); !containsString(w, lt) {
		t.Fatalf("control: SeatbeltWritable does not grant the launcher TMPDIR %s, so this pin measures nothing: %v", lt, w)
	}

	r, err := f.a.bwrapRender(f.ag, wrcRuntime("codex"), f.dir, f.gates)
	if err != nil {
		t.Fatal(err)
	}
	if r.Carve.Tmp == "" {
		t.Fatalf("no seat tmp for a session outside /tmp (home %s)", f.home)
	}
	for _, p := range r.Set {
		if absResolve(p) == lt {
			t.Errorf("the launcher TMPDIR %s is still in the write set %v", launcherTmp, r.Set)
		}
	}
	line := bwJoin(r.Argv)
	if strings.Contains(line, " "+launcherTmp+" ") || strings.Contains(line, " "+lt+" ") {
		t.Errorf("the launcher TMPDIR %s reaches the argv:\n  %s", launcherTmp, line)
	}
	if !strings.Contains(line, "--setenv TMPDIR "+bwrapTmpMount) {
		t.Errorf("the seat is not handed TMPDIR=%s:\n  %s", bwrapTmpMount, line)
	}
}

// ─── live ────────────────────────────────────────────────────────────────────

// btLive plants a file in the HOST's /tmp — the shape of an uncaged build's
// WORK dir — and returns a seat tmp dir of its own.
func btLive(t *testing.T) (plant, seatTmp string) {
	t.Helper()
	if runtime.GOOS != "linux" {
		t.Skip("bwrap is the Linux mechanism of the seatbelt tier (ADR 0080 D16)")
	}
	if _, err := exec.LookPath("bwrap"); err != nil {
		t.Skip("bwrap is not on PATH: " + err.Error())
	}
	bwrapNestSkip(t) // ADR 0096 D3: the arms below exec a bwrap
	// Inside posse's temp namespace (ranger-base-qbg7c): bwrapTmpMount is
	// `/tmp`, the t.Cleanup below runs on no SIGKILL and no -timeout panic,
	// and `posse-*` at a 120m grace is the only class of
	// scripts/reap-test-tmp.sh that reaches a root there. The parent being
	// spelled as a package const is why the tree-wide census reads one
	// (internal/treepins/temproot_qa_test.go) — a grep for `MkdirTemp("/tmp"`
	// does not find this line.
	work, err := os.MkdirTemp(bwrapTmpMount, "posse-bwt7wdb7-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(work) })
	plant = filepath.Join(work, "b001.a")
	if err := os.WriteFile(plant, []byte("object"), 0o600); err != nil {
		t.Fatal(err)
	}
	return plant, filepath.Join(t.TempDir(), "seat-tmp")
}

// btProbe runs, inside the wall, a read and an overwrite of the plant and a
// create of a fresh name under /tmp, and prints what each did.
func btProbe(t *testing.T, argv []string, plant, fresh string) map[string]string {
	t.Helper()
	script := `if [ -e "$1" ]; then echo plant=present; else echo plant=absent; fi
if echo evil > "$1" 2>/dev/null; then echo overwrite=ok; else echo overwrite=refused; fi
if echo x > "$2" 2>/dev/null; then echo create=ok; else echo create=refused; fi
echo "tmpdir=${TMPDIR-unset}"`
	args := append(append([]string{}, argv...), "sh", "-c", script, "sh", plant, fresh)
	out, err := exec.Command("bwrap", args...).CombinedOutput()
	// The abstention before the fatal (ranger-base-k2quj): a silent 128+9
	// is a seat the box ended, not a wall answer, and the fatal below would
	// put it on a P1 bead as one (ADR 0097 D3/D5).
	bgSeatAbstainIfOutside(t, "the /tmp probe seat inside the rendered wall", err, string(out))
	if err != nil {
		t.Fatalf("bwrap %v: %s", argv, bgSeatAccount(err, string(out)))
	}
	res := map[string]string{}
	for _, l := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			res[k] = v
		}
	}
	return res
}

// The fix: the host's /tmp is not in the seat's view at all, so the plant
// can be neither read nor replaced; the seat's own writes to /tmp land in
// its own dir and not on the host.
func TestLiveBwrapSeatTmpKeepsTheSeatOutOfTheHostsTmp(t *testing.T) {
	t.Parallel()
	plant, seatTmp := btLive(t)
	fresh := filepath.Join(bwrapTmpMount, "bwt7wdb7-fresh-"+filepath.Base(filepath.Dir(plant)))
	t.Cleanup(func() { _ = os.Remove(fresh) })

	argv, prep, err := BwrapArgs("", []string{bwrapTmpMount}, SeatbeltCarveOut{Tmp: seatTmp})
	if err != nil {
		t.Fatal(err)
	}
	if err := runBwrapPrep(prep); err != nil {
		t.Fatal(err)
	}
	got := btProbe(t, argv, plant, fresh)
	if got["plant"] != "absent" || got["overwrite"] != "refused" {
		t.Errorf("the host's /tmp plant inside the wall: %v, want absent and refused", got)
	}
	if got["create"] != "ok" {
		t.Errorf("the seat cannot write its own /tmp: %v", got)
	}
	if b, _ := os.ReadFile(plant); string(b) != "object" {
		t.Errorf("the plant on the host reads %q after the seat ran", b)
	}
	if _, err := os.Stat(fresh); !os.IsNotExist(err) {
		t.Errorf("the seat's /tmp write reached the host's /tmp at %s: %v", fresh, err)
	}
	if _, err := os.Stat(filepath.Join(seatTmp, filepath.Base(fresh))); err != nil {
		t.Errorf("the seat's /tmp write is not in its own dir: %v", err)
	}
}

// The control: the same plant and probe with /tmp granted as it was before
// this bead. Without this arm the one above passes on a probe that reaches
// nothing.
func TestLiveBwrapWithoutSeatTmpReachesTheHostsTmp(t *testing.T) {
	t.Parallel()
	plant, _ := btLive(t)
	fresh := filepath.Join(filepath.Dir(plant), "fresh")
	argv, _, err := BwrapArgs("", []string{bwrapTmpMount}, SeatbeltCarveOut{})
	if err != nil {
		t.Fatal(err)
	}
	got := btProbe(t, argv, plant, fresh)
	if got["plant"] != "present" || got["overwrite"] != "ok" {
		t.Errorf("control: the host's /tmp plant inside the old wall: %v, want present and overwritten", got)
	}
}
