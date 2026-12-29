//go:build !posse_arm2 && !posse_arm3

package posse

// Pins for ranger-base-fo1vb: a file-shaped deny whose name a seat could have
// planted keeps that name in the carve-out (denyFileLeaf), and both renders
// refuse it when it is a link, live or dangling (denyFileLeafRefusal). For
// ranger-base-w23y4: they refuse a hard link there too, a regular file whose
// inode has another, seat-writable name.
//
//	go test ./internal/posse -run 'WallDenyFileLeaf' -v

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// dflCase is one producer whose leaf sits in a directory the seat writes.
type dflCase struct {
	name string
	rt   string
	// setup prepares the fixture and returns the session dir and the leaf,
	// spelled with its directory resolved, as the carve-out names it.
	setup func(t *testing.T, f wrcFixture) (cwd, leaf string)
	// want is what the refusal must cite: this bead's id, or for codex's db
	// the remedy two refusals share (dflCodexDBWant).
	want []string
	// bwrapBaseline is false where the bwrap render refuses the regular
	// file too, for a reason of its own (ADR 0095 D1, a main checkout).
	bwrapBaseline bool
}

func dflHomeLeaf(rel string) func(t *testing.T, f wrcFixture) (string, string) {
	return func(t *testing.T, f wrcFixture) (string, string) {
		p := filepath.Join(f.home, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		return f.dir, filepath.Join(absResolve(filepath.Dir(p)), filepath.Base(p))
	}
}

// dflCodexDBWant is the remedy both refusals over codex's db print: this
// bead's and the producer's own, which fires first once it is in the tree.
var dflCodexDBWant = []string{"Remove it on the host and relaunch"}

// dflUnsearchable names the producers whose unsearchable directory reaches
// denyFileLeafRefusal's lstat-error arm (ranger-base-z54g4). The rest do not,
// for reasons that are not this arm's: under an unsearchable codex home,
// codexMemoriesDB's own lstat refuses first (its witness is
// TestQAWallRuntimeConfigCodexMemoriesDBNonRegularNameRefuses), so a codex
// row would stay red with this arm narrowed to a skip. The git rows:
// ranger-base-ah0q5.
//
// The register is graded BOTH WAYS (ranger-base-9onf2, escaped
// ranger-base-z54g4). A key that names no row of dflCases reds below, because
// such an arm runs nowhere; and the pin counts the subtests that actually
// reached the arm and holds that count to this map's length, non-zero,
// because a register emptied by one data edit retires the witness with every
// assertion below still green — MEASURED 2026-12-28, linux/amd64, go1.27.3:
// `var dflUnsearchable = map[string]bool{}` read `ok 9.303s`, and paired with
// denyFileLeafRefusal's lstat-error arm narrowed to a `continue` — the mutant
// that reds three subtests on its own — it read `ok 8.865s`, the arm narrowed
// and its witness gone, both silent. A stale half has to be as loud as an
// unregistered site.
var dflUnsearchable = map[string]bool{
	"claude exec config (seeded)":         true,
	"grok exec member (seeded)":           true,
	"claude server-policy cache (masked)": true,
}

func dflCases() []dflCase {
	fo := []string{"ranger-base-fo1vb"}
	return []dflCase{
		{"claude exec config (seeded)", "claude", dflHomeLeaf(".claude/settings.json"), fo, true},
		{"codex config.toml (seeded)", "codex", dflHomeLeaf(".codex/config.toml"), fo, true},
		{"codex exec member (seeded)", "codex", dflHomeLeaf(".codex/hooks.json"), fo, true},
		{"grok exec member (seeded)", "grok", dflHomeLeaf(".grok/settings.json"), fo, true},
		{"claude server-policy cache (masked)", "claude", dflHomeLeaf(".claude/" + claudeManagedCacheFileNames[0]), fo, true},
		{"codex memories db", "codex", dflHomeLeaf(".codex/" + codexMemoriesDBName), dflCodexDBWant, true},
		{"git config.lock, main checkout", "claude", func(t *testing.T, f wrcFixture) (string, string) {
			dflRepo(t, f.dir)
			return f.dir, filepath.Join(absResolve(filepath.Join(f.dir, ".git")), "config.lock")
		}, fo, false},
		{"config.worktree, linked worktree", "claude", func(t *testing.T, f wrcFixture) (string, string) {
			dflRepo(t, f.dir)
			wt := filepath.Join(filepath.Dir(f.dir), "wt")
			mustGit(t, f.dir, "worktree", "add", "-q", "-b", "seat", wt)
			dirs := LinkedGitDirs(wt)
			if len(dirs) != 2 {
				t.Fatalf("LinkedGitDirs(%s) = %v, want the per-worktree and common dirs", wt, dirs)
			}
			return wt, filepath.Join(absResolve(dirs[0]), "config.worktree")
		}, fo, true},
	}
}

func dflRepo(t *testing.T, dir string) {
	t.Helper()
	sbGitInit(t, dir)
	mustGit(t, dir, "config", "user.email", "t@example.com")
	mustGit(t, dir, "config", "user.name", "t")
	write(t, filepath.Join(dir, "README.md"), "seed\n")
	mustGit(t, dir, "add", "README.md")
	mustGit(t, dir, "commit", "-q", "-m", "seed")
}

func dflHasAny(err error, want []string) bool {
	if err == nil {
		return false
	}
	for _, w := range want {
		if strings.Contains(err.Error(), w) {
			return true
		}
	}
	return false
}

// Every producer whose leaf a seat can create: a regular file at the name
// renders and is carved at its name; a link to a seat-writable file and a
// dangling link at the same name refuse BOTH renders, and the carve never
// names the link's target.
func TestQAWallDenyFileLeafRefusesAPlantedLinkAtEveryPlantableProducer(t *testing.T) {
	// No t.Parallel: the fixture sets HOME and the CLI home variables.
	names := map[string]bool{}
	for _, tc := range dflCases() {
		names[tc.name] = true
	}
	for n := range dflUnsearchable {
		if !names[n] {
			t.Errorf("dflUnsearchable names %q, which is no row of dflCases, so its unsearchable arm runs nowhere", n)
		}
	}
	// The floor. The loop above grades the register's KEYS and never its
	// count, so emptying the map runs the arm nowhere and iterates that loop
	// zero times. unsearchable counts the subtests whose unsearchable arm
	// COMPLETED — the increment is the arm's last statement, after both
	// render assertions, not its first (ranger-base-k2hse, from the
	// ranger-base-s5i53 verify). Counting the entry read REACHING, and
	// reaching is not measuring. MEASURED 2026-12-29, linux/amd64, go1.27.3,
	// each planted in this file and restored byte-for-byte: a narrowing one
	// line BELOW an entry-side counter read `ok 1.869s`, and reds "ran to
	// completion in 2 subtests, want 3" with the counter at the end; an arm
	// whose own no-measurement exit is TAKEN — its lstat precondition made
	// lenient, which is what a venue where a mode-000 directory stays
	// searchable does to it — read `ok 1.807s` at the entry and reds with 0
	// of 3 at the end. (That lenient precondition ALONE is green either way
	// HERE, because on this box the lstat really does refuse and the exit is
	// never taken. Which is the point of the floor: it is what reads a venue
	// where the arm measures nothing, and this box is not one.) The two edits
	// the floor was written against stay red — an emptied register, and the
	// same narrowing one line HIGHER, in the guard — and a subtest that dies
	// mid-arm reds on its own. The subtests are sequential (no t.Parallel
	// anywhere here, because the fixture sets HOME), so a plain increment is
	// the count.
	unsearchable := 0
	for _, tc := range dflCases() {
		t.Run(tc.name, func(t *testing.T) {
			f := wrcFixtureIn(t, t.TempDir())
			cwd, leaf := tc.setup(t, f)
			rt := wrcRuntime(tc.rt)
			carve := func() SeatbeltCarveOut {
				w := f.a.SeatbeltWritable(f.ag, cwd, f.gates, rt.StateDirs...)
				if !writeGranted(w, filepath.Dir(leaf)) {
					t.Fatalf("%s's directory is in no write grant of this seat, so it is not a plantable producer: writable=%v", leaf, w)
				}
				return f.a.SeatbeltCarveOut(f.ag, cwd, f.gates, w, rt.StateDirs...)
			}

			// Control: a regular file at the name is carved at the name and
			// renders.
			_ = os.Remove(leaf)
			if err := os.WriteFile(leaf, nil, 0o644); err != nil {
				t.Fatal(err)
			}
			if c := carve(); !containsString(c.Deny, leaf) || !c.FileShaped(leaf) {
				t.Fatalf("control: %s is not a file-shaped deny: deny=%v", leaf, c.Deny)
			}
			if _, err := f.a.RenderSeatbelt(f.ag, cwd, rt.StateDirs...); err != nil {
				t.Fatalf("control seatbelt render: %v", err)
			}
			if tc.bwrapBaseline {
				if _, err := f.a.bwrapRender(f.ag, rt, cwd, f.gates); err != nil {
					t.Fatalf("control bwrap render: %v", err)
				}
			}
			if err := os.Remove(leaf); err != nil {
				t.Fatal(err)
			}

			target := filepath.Join(f.dir, "planted")
			if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			// A link is the case the bead was for; a directory and a FIFO are
			// the refusal's breadth PAST a link, which its comment promises
			// and which no other mechanism witnesses for most producers
			// (ranger-base-z54g4). Narrowing the arm to links alone reds the
			// last two rows.
			for _, pl := range []struct {
				name, to string
				plant    func() error
			}{
				{"link to a seat-writable file", target, func() error { return os.Symlink(target, leaf) }},
				{"dangling link", filepath.Join(f.dir, "nowhere"), func() error { return os.Symlink(filepath.Join(f.dir, "nowhere"), leaf) }},
				{"directory", "", func() error { return os.Mkdir(leaf, 0o755) }},
				{"fifo", "", func() error { return syscall.Mkfifo(leaf, 0o644) }},
			} {
				if err := pl.plant(); err != nil {
					t.Fatal(err)
				}
				r, err := f.a.bwrapRender(f.ag, rt, cwd, f.gates)
				if !dflHasAny(err, tc.want) {
					t.Errorf("%s at %s: bwrap render err=%v, want a refusal citing %v\n argv: %q", pl.name, leaf, err, tc.want, r.Argv)
				}
				if _, err := f.a.RenderSeatbelt(f.ag, cwd, rt.StateDirs...); !dflHasAny(err, tc.want) {
					t.Errorf("%s at %s: seatbelt render err=%v, want a refusal citing %v", pl.name, leaf, err, tc.want)
				}
				if pl.to != "" {
					c := carve()
					if containsString(c.Deny, absResolve(pl.to)) || containsString(c.DenyFile, absResolve(pl.to)) {
						t.Errorf("%s at %s: the carve names the link's target %s: deny=%v", pl.name, leaf, pl.to, c.Deny)
					}
				}
				if _, err := os.Lstat(filepath.Join(f.dir, "nowhere")); !os.IsNotExist(err) {
					t.Errorf("%s at %s: the dangling link's target was created: %v", pl.name, leaf, err)
				}
				if err := os.Remove(leaf); err != nil {
					t.Fatal(err)
				}
			}

			// A name that cannot be ASKED about refuses too
			// (ranger-base-z54g4): the leaf's directory is the seat's to
			// chmod, and with it unsearchable the lstat answers EACCES, not
			// ENOENT, which no plant above reaches.
			if !dflUnsearchable[tc.name] || os.Geteuid() == 0 {
				return // see dflUnsearchable; root searches a mode-000 directory
			}
			dir := filepath.Dir(leaf)
			if err := os.Chmod(dir, 0o000); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = os.Chmod(dir, 0o755) }()
			if _, err := os.Lstat(leaf); err == nil || os.IsNotExist(err) {
				t.Fatalf("lstat %s under a mode-000 directory: err=%v, want a non-ENOENT error, so nothing here is measured", leaf, err)
			}
			r, err := f.a.bwrapRender(f.ag, rt, cwd, f.gates)
			if !dflHasAny(err, tc.want) {
				t.Errorf("unsearchable %s: bwrap render err=%v, want a refusal citing %v\n argv: %q", dir, err, tc.want, r.Argv)
			}
			if _, err := f.a.RenderSeatbelt(f.ag, cwd, rt.StateDirs...); !dflHasAny(err, tc.want) {
				t.Errorf("unsearchable %s: seatbelt render err=%v, want a refusal citing %v", dir, err, tc.want)
			}
			// LAST, so the floor below counts the arms that measured both
			// renders and not the ones that only entered (ranger-base-k2hse).
			unsearchable++
		})
	}
	// An empty register is the finding whatever the euid: it is the one data
	// edit that retires the arm with everything above green.
	if len(dflUnsearchable) == 0 {
		t.Errorf("dflUnsearchable is empty, so denyFileLeafRefusal's lstat-error arm is witnessed by nothing here (ranger-base-z54g4, pinned under ranger-base-9onf2)")
	}
	// As root a mode-000 directory is searchable, so the arm cannot run and
	// the count is not a reading. The key guard above still applies.
	if os.Geteuid() == 0 {
		t.Logf("running as root: the unsearchable arm is unreachable, so %d registered rows went ungraded", len(dflUnsearchable))
		return
	}
	if unsearchable != len(dflUnsearchable) {
		t.Errorf("the unsearchable arm ran to completion in %d subtests, want %d — one per row of dflUnsearchable: a row that stopped reaching it, or that reached it and measured nothing, is as silent as one that was never registered (ranger-base-9onf2, counted at the arm's end under ranger-base-k2hse)",
			unsearchable, len(dflUnsearchable))
	}
}

// The census's negative case: a file-shaped deny in a directory NO grant
// reaches is not plantable, so a link there is the operator's own and is
// followed as before — the target is what is denied, and nothing refuses.
// HomeConstitutionFiles is that producer (ADR 0015 §2). The fixture sits
// outside every blanket temp grant (wallUngrantedDir), because under /tmp the
// fixture's own /tmp grant reaches the posse home and the case is not this one.
func TestQAWallDenyFileLeafFollowsALinkNoSeatCouldHavePlanted(t *testing.T) {
	// No t.Parallel: the fixture sets HOME and the CLI home variables.
	f := wrcFixtureIn(t, wallUngrantedDir(t))
	name := filepath.Join(f.a.Home, PromotedConfigFile)
	real := filepath.Join(f.a.Home, "real-config.yaml")
	if err := os.WriteFile(real, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(real, name); err != nil {
		t.Fatal(err)
	}
	rt := wrcRuntime("codex")
	w := f.a.SeatbeltWritable(f.ag, f.dir, f.gates, rt.StateDirs...)
	if writeGranted(w, filepath.Dir(name)) {
		t.Fatalf("the fixture grants %s, which ADR 0015 §2 forbids: writable=%v", filepath.Dir(name), w)
	}
	c := f.a.SeatbeltCarveOut(f.ag, f.dir, f.gates, w, rt.StateDirs...)
	if !c.FileShaped(absResolve(real)) {
		t.Errorf("an operator's link at %s no longer carves its target: denyfile=%v", name, c.DenyFile)
	}
	if err := denyFileLeafRefusal(c, w); err != nil {
		t.Errorf("an operator's link at %s is refused: %v", name, err)
	}
	if _, err := f.a.RenderSeatbelt(f.ag, f.dir, rt.StateDirs...); err != nil {
		t.Errorf("seatbelt render with an operator's link at %s: %v", name, err)
	}
	if _, err := f.a.bwrapRender(f.ag, rt, f.dir, f.gates); err != nil {
		t.Errorf("bwrap render with an operator's link at %s: %v", name, err)
	}

	// A DANGLING link there is the arm the refusal's own grant gate is for:
	// absResolve cannot follow it, so the carve keeps the name, and only the
	// gate stops the refusal reading an operator's link as a seat's plant.
	if err := os.Remove(real); err != nil {
		t.Fatal(err)
	}
	c = f.a.SeatbeltCarveOut(f.ag, f.dir, f.gates, w, rt.StateDirs...)
	if err := denyFileLeafRefusal(c, w); err != nil {
		t.Errorf("an operator's dangling link at %s is refused: %v", name, err)
	}
	if _, err := f.a.RenderSeatbelt(f.ag, f.dir, rt.StateDirs...); err != nil {
		t.Errorf("seatbelt render with an operator's dangling link at %s: %v", name, err)
	}
}

// ranger-base-w23y4: a HARD link at a plantable name is a regular file, so
// the lstat arms above pass it — but it shares its inode with a file the seat
// writes elsewhere, and a read-only carve over one name leaves the content
// writable through the other. Every plantable producer must refuse it in BOTH
// renders, citing this bead; the codex db's own producer does not see it (its
// arm is IsRegular only), so this refusal is the only one there too.
func TestQAWallDenyFileLeafRefusesAPlantedHardLinkAtEveryPlantableProducer(t *testing.T) {
	// No t.Parallel: the fixture sets HOME and the CLI home variables.
	want := []string{"ranger-base-w23y4"}
	for _, tc := range dflCases() {
		t.Run(tc.name, func(t *testing.T) {
			f := wrcFixtureIn(t, t.TempDir())
			cwd, leaf := tc.setup(t, f)
			rt := wrcRuntime(tc.rt)
			w := f.a.SeatbeltWritable(f.ag, cwd, f.gates, rt.StateDirs...)
			if !writeGranted(w, filepath.Dir(leaf)) {
				t.Fatalf("%s's directory is in no write grant of this seat, so it is not a plantable producer: writable=%v", leaf, w)
			}
			_ = os.Remove(leaf)
			target := filepath.Join(f.dir, "planted")
			if err := os.WriteFile(target, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
			if !writeGranted(w, filepath.Dir(absResolve(target))) {
				t.Fatalf("the link's other name %s is not seat-writable, so nothing here is measured: writable=%v", target, w)
			}
			if err := os.Link(target, leaf); err != nil {
				t.Fatal(err)
			}
			// The fixture is the bug's shape: a regular file, two names.
			if fi, err := os.Lstat(leaf); err != nil || !fi.Mode().IsRegular() || storeSingleEntry(fi) {
				t.Fatalf("plant at %s is not a regular file with two names: fi=%v err=%v", leaf, fi, err)
			}
			r, err := f.a.bwrapRender(f.ag, rt, cwd, f.gates)
			if !dflHasAny(err, want) {
				t.Errorf("hard link at %s: bwrap render err=%v, want a refusal citing %v\n argv: %q", leaf, err, want, r.Argv)
			}
			if _, err := f.a.RenderSeatbelt(f.ag, cwd, rt.StateDirs...); !dflHasAny(err, want) {
				t.Errorf("hard link at %s: seatbelt render err=%v, want a refusal citing %v", leaf, err, want)
			}
			// Control: the same name with one link renders again, so the
			// refusal above is the count and nothing else about the fixture.
			if err := os.Remove(target); err != nil {
				t.Fatal(err)
			}
			if _, err := f.a.RenderSeatbelt(f.ag, cwd, rt.StateDirs...); err != nil {
				t.Errorf("control: one name at %s, seatbelt render: %v", leaf, err)
			}
			if tc.bwrapBaseline {
				if _, err := f.a.bwrapRender(f.ag, rt, cwd, f.gates); err != nil {
					t.Errorf("control: one name at %s, bwrap render: %v", leaf, err)
				}
			}
		})
	}
}
