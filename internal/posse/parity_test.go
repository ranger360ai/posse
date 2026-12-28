//go:build posse_arm3

package posse

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// ADR 0002 §4: the realization matrix — what counts as the wall.
func TestCheckParity(t *testing.T) {
	home := t.TempDir()
	a := &App{Home: home, AgentsDir: filepath.Join(home, "agents"), ConfigPath: filepath.Join(home, "config.yaml")}
	claude, _ := a.LoadRuntime("claude")
	codex, _ := a.LoadRuntime("codex")
	grok, _ := a.LoadRuntime("grok")
	security := loadTestAgent(t, "---\nname: security\ndeny: [Edit, Write, Bash(git push:*)]\n---\nYou are security.\n")

	// security on codex at shims: read-only + shim realize all three in the
	// directory-independent matrix; a concrete repo may add L3 below.
	p := a.CheckParity(security, codex, CageShims, TierStrong)
	if len(p.Degraded) != 0 || p.Realized["Edit"].Detail != "codex sandbox (OS-enforced)" || p.Realized["Bash(git push:*)"].Detail != "L1 shim (subcommand, option-aware)" {
		t.Errorf("security@codex: %+v", p)
	}
	// security on grok (and claude): Edit/Write are politeness → degraded,
	// but the shell verb is the wall's on both (ADR 0009).
	for _, rt := range []*Runtime{grok, claude} {
		p := a.CheckParity(security, rt, CageShims, TierStrong)
		if len(p.Unrealized) != 2 || !strings.HasPrefix(p.Unrealized[0], "Edit — needs cage: seatbelt") || p.Realized["Bash(git push:*)"].Detail == "" {
			t.Errorf("security@%s: %+v", rt.Name, p)
		}
	}
	// rangerhq-2zm: parity may claim only what the shim's matcher really
	// does. A subcommand deny on a command whose global options we do not
	// know is best-effort — an option taking a separate value hides the
	// verb — so it must degrade the launch, not read as a wall.
	npm := loadTestAgent(t, "---\nname: npm\ndeny: [Bash(npm publish:*)]\n---\nYou are npm.\n")
	pn := a.CheckParity(npm, claude, CageShims, TierStrong)
	if len(pn.Unrealized) != 1 || !strings.Contains(pn.Unrealized[0], "no global-option table for npm") || pn.Realized["Bash(npm publish:*)"].Detail != "" {
		t.Errorf("subcommand deny without an option table must not read as realized: %+v", pn)
	}
	// Denying the whole verb is the matcher-independent fix the message
	// points at, and it does realize the gate.
	npmAll := loadTestAgent(t, "---\nname: npm\ndeny: [Bash(npm)]\n---\nYou are npm.\n")
	if p := a.CheckParity(npmAll, claude, CageShims, TierStrong); len(p.Degraded) != 0 || p.Realized["Bash(npm)"].Detail != "L1 shim (whole verb)" {
		t.Errorf("whole-verb deny is matcher-independent: %+v", p)
	}
	// git has a table, so its subcommand denies are option-aware. L3 is a
	// directory fact and is deliberately absent here.
	if p := a.CheckParity(security, claude, CageShims, TierStrong); p.Realized["Bash(git push:*)"].Detail != "L1 shim (subcommand, option-aware)" {
		t.Errorf("git push layers: %q", p.Realized["Bash(git push:*)"].Detail)
	}

	// A shell-verb-only PID is fully realized on every runtime — grok
	// included. It re-execs a login shell per command, so path_helper used
	// to demote the gates dir and L1 never ran (rangerhq-vjl); the gate
	// shell of ADR 0009 puts the guard inside that shell's own -c string,
	// and the wall is counted again by construction rather than by knob.
	dev := loadTestAgent(t, "---\nname: dev\ndeny:\n  - Bash(git push:*)\n  - Bash(rm -rf /)\n---\nYou are dev.\n")
	for _, rt := range []*Runtime{claude, codex, grok} {
		p := a.CheckParity(dev, rt, CageShims, TierStrong)
		if len(p.Degraded) != 0 || p.Realized["Bash(rm -rf /)"].Detail != "L1 shim (literal argv prefix)" {
			t.Errorf("dev@%s must be clean: %+v", rt.Name, p)
		}
	}
	// The exit hatch is the only thing that gives that back: a runtime with
	// gate_shell: false gets no wrapper on the typed line. The dir-independent
	// matrix counts no L3 possibility as realized; CheckParityIn can replace
	// the git verdict only after it executes a concrete repo's hook.
	nogs := &Runtime{Name: "odd", NoGateShell: true}
	pg := a.CheckParity(dev, nogs, CageShims, TierStrong)
	if len(pg.Unrealized) != 2 || !strings.Contains(strings.Join(pg.Unrealized, "\n"), "Bash(rm -rf /) — L1 shim cannot hold on odd (gate_shell: false)") || pg.Realized["Bash(git push:*)"].Detail != "" {
		t.Errorf("dev@odd: %+v", pg)
	}
	// Tool-name denies are container-only; egress implies container; a
	// PID demanding a tier this build lacks is degraded by that alone.
	web := loadTestAgent(t, "---\nname: web\ndeny: [WebFetch, mcp__x__y]\negress: [api.example.com]\n---\nYou are web.\n")
	if web.Cage != CageContainer {
		t.Errorf("egress: must imply cage: container, got %q", web.Cage)
	}
	p = a.CheckParity(web, claude, CageShims, TierStrong)
	joined := strings.Join(p.Degraded, "\n")
	for _, want := range []string{"cage: PID demands container, launching at shims", "WebFetch — runtime-native only below cage: container", "mcp__x__y", "egress: api.example.com — container tier only"} {
		if !strings.Contains(joined, want) {
			t.Errorf("web@claude missing %q in:\n%s", want, joined)
		}
	}
	// Demanding seatbelt today is degrading (not available yet), and would
	// realize Edit/Write once it is.
	sb := loadTestAgent(t, "---\nname: sb\ncage: seatbelt\ndeny: [Edit]\n---\nYou are sb.\n")
	had := AvailableCages[CageSeatbelt]
	delete(AvailableCages, CageSeatbelt)
	p = a.CheckParity(sb, claude, CageSeatbelt, TierStrong)
	if !strings.Contains(strings.Join(p.Degraded, "\n"), "cage seatbelt is not available on this host") {
		t.Errorf("unavailable cage must degrade: %+v", p)
	}
	AvailableCages[CageSeatbelt] = true
	defer func() {
		if !had {
			delete(AvailableCages, CageSeatbelt)
		}
	}()
	if p = a.CheckParity(sb, claude, CageSeatbelt, TierStrong); len(p.Degraded) != 0 || p.Realized["Edit"].Detail != "L2 seatbelt" {
		t.Errorf("seatbelt must realize Edit once available: %+v", p)
	}
	// Bad cage values are agent-check findings.
	os.MkdirAll(a.AgentsDir, 0o755)
	os.WriteFile(filepath.Join(a.AgentsDir, "bad.md"), []byte("---\nname: bad\ncage: jail\n---\nYou are bad.\n"), 0o644)
	if fs, _, _ := a.CheckAgent("bad"); !strings.Contains(strings.Join(fs, "\n"), `cage: "jail"`) {
		t.Errorf("agent check cage: %v", fs)
	}
	if err := degradedError(degradedError{p: a.CheckParity(security, grok, CageShims, TierStrong)}); !strings.Contains(err.Error(), "--allow-degraded") {
		t.Errorf("degraded error must point at the flag: %v", err)
	}
}

// ranger-base-z51g's hazard, answered where it is now answered (ADR 0077
// D2, ranger-base-zfljf). The PRE guard drops a foreign gates dir by the
// SPELLING of the path, so a symlink alias that never spells "/gates/" in
// its own name survives the rebuild — and the launched session used to
// inherit another persona's shims through it.
//
// This test asserted that parity FLAGGED that launcher PATH. It no longer
// does, and the inversion is the fix rather than a loss: the PATH parity was
// reading is the LAUNCHER's, and a seat is a child of the multiplexer
// server, not of the launcher. posse now types the seat's base PATH outside
// every gates dir (SeatBasePath), so the alias never reaches the seat at all
// — a removed hazard instead of a flagged one, and nothing left to degrade a
// launch over. What parity asserts now is that the strip held
// (SeatPathGatesElements), which is this file's companion arm below and
// seatbasepath_qa_test.go's fourth test in arm 1.
//
// The fixture is kept exactly as it was, because the control is the point:
// this PATH is the one that used to degrade, and the two readings below say
// so in both directions.
func TestCheckParityDoesNotDegradeOverASymlinkedForeignGatesDirOnTheLauncher(t *testing.T) {
	home := t.TempDir()
	a := &App{Home: home, StateDir: filepath.Join(home, "state"), AgentsDir: filepath.Join(home, "agents"), ConfigPath: filepath.Join(home, "config.yaml")}
	claude, _ := a.LoadRuntime("claude")
	alpha := loadTestAgent(t, "---\nname: alpha\ndeny: [Bash(curl:*)]\n---\nYou are alpha.\n")

	alphaBin := filepath.Join(a.GatesDir("alpha"), "bin")
	betaBin := filepath.Join(a.GatesDir("beta"), "bin")
	for _, d := range []string{alphaBin, betaBin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	outside := PathOutsideGates("") // captured before PATH is overridden below
	scratch := t.TempDir()
	betalink := filepath.Join(scratch, "betalink")
	if err := os.Symlink(betaBin, betalink); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", betalink+string(os.PathListSeparator)+outside)

	// CONTROL: the launcher's PATH really does reach beta's shims behind a
	// name that spells nothing — the state this test was written for. Read
	// through the same walk the product uses, so the fixture cannot quietly
	// stop being dirty.
	if got := ForeignGatesElements(alphaBin); len(got) != 1 || got[0] != betalink {
		t.Fatalf("the fixture is not in the state this test is about: ForeignGatesElements = %v, want [%s]", got, betalink)
	}
	// The hazard is gone rather than reported: the alias is not in the base
	// PATH the seat is given, so there is nothing for the launch to degrade
	// over.
	if left := SeatPathGatesElements(); len(left) > 0 {
		t.Errorf("the typed base PATH still reaches a gates dir: %v — the seat would run behind rules that are not its own PID's (ranger-base-z51g, ADR 0077 D2)", left)
	}
	p := a.CheckParity(alpha, claude, CageShims, TierStrong)
	joined := strings.Join(p.Degraded, "\n")
	if strings.Contains(joined, betalink) || strings.Contains(joined, "gates dir") || strings.Contains(joined, "gates element") {
		t.Errorf("a dirty LAUNCHER PATH degrades the launch again: %+v — that row read a third process's environment, and its advice ('relaunch with a clean PATH') was addressed to a process that is not the seat's (ADR 0077 D2)", p)
	}

	// And a clean PATH is silent too, which is the arm that would catch a
	// replacement row that fires unconditionally.
	t.Setenv("PATH", outside)
	if p := a.CheckParity(alpha, claude, CageShims, TierStrong); strings.Contains(strings.Join(p.Degraded, "\n"), "gates") {
		t.Errorf("a clean PATH must not be flagged: %+v", p)
	}
}

// Dispatch never allows degradation on its own; with --allow-degraded the
// session launches marked.
func TestDispatchRefusesDegradedUnlessAllowed(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	os.MkdirAll(b.App.AgentsDir, 0o755)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "security.md"), []byte("---\nname: security\nlabels: [security]\ndeny: [Edit, Write, Bash(git push:*)]\n---\nYou are security.\n"), 0o644)
	repo := qaRepo(t, b.App, `[{"id":"s-1","title":"t","labels":["security"]}]`, `[{"id":"s-1","status":"closed"}]`)
	agentPerLaunch(t, fake)

	n, _ := d.Run("", "", 0)
	out := dispatcherOut(d)
	if n != 0 || !strings.Contains(out, "refused: claude at cage shims, tier strong does not realize every gate") || strings.Contains(calls(t, fake), "workspace create") {
		t.Errorf("dispatch must refuse a degraded launch, got n=%d:\n%s", n, out)
	}
	if strings.Contains(bdCalls(t, fake), "--claim") {
		t.Error("refused launch must not claim")
	}
	d2 := newTestDispatcher(t, b)
	d2.AllowDegraded = true
	b.Warn = d2.Out.(*strings.Builder)
	if n, _ := d2.Run("", "", 0); n != 1 {
		t.Fatalf("--allow-degraded must launch:\n%s", dispatcherOut(d2))
	}
	one := SessionForBead("security", repo, "s-1")
	m, ok := b.readMeta(one)
	if !ok {
		t.Fatalf("no run record for %s after the pass, so the degraded mark cannot be read at all:\n%s", one, dispatcherOut(d2))
	}
	if !strings.Contains(m.Degraded, "Edit") || !strings.Contains(dispatcherOut(d2), "DEGRADED") {
		t.Errorf("degraded session must be marked and announced: %+v\n%s", m, dispatcherOut(d2))
	}
	// codex realizes the security PID's gates: dispatch --runtime codex
	// launches clean.
	d3 := newTestDispatcher(t, b)
	d3.Runtime = "codex"
	os.WriteFile(filepath.Join(repo, "fake-ready.json"), []byte(`[{"id":"s-2","title":"u","labels":["security"]}]`), 0o644)
	os.WriteFile(filepath.Join(repo, "fake-show.json"), []byte(`[{"id":"s-2","status":"closed"}]`), 0o644)
	if n, _ := d3.Run("", "", 0); n != 1 {
		t.Errorf("security on codex must launch at shims:\n%s", dispatcherOut(d3))
	}
	two := SessionForBead("security", repo, "s-2")
	m2, ok := b.readMeta(two)
	if !ok {
		t.Fatalf("no run record for %s after the pass, so its parity cannot be read at all:\n%s", two, dispatcherOut(d3))
	}
	if m2.Degraded != "" || m2.Cage != "shims" {
		t.Errorf("codex session must be full parity: %+v", m2)
	}
}

// L2 seatbelt (rangerhq-5vt): the profile denies file-write* except the
// session's legitimate targets; with Edit/Write denied the repo itself is
// read-only and `.beads/` stays writable — `.git/` did too until ADR 0086 D3
// (ranger-base-8t6j1), which takes every git dir of the session's own repo
// out of such a PID's wall: a seat that cannot edit a file could still mint
// a commit by plumbing and move `posse/<session>`, and in a linked worktree
// `<cwd>/.git` is a FILE that refused the whole bwrap render. The typed
// command wraps the runtime in this host's wall; codex cannot be wrapped
// (nested seatbelt).
//
// The SBPL assertions at the top are sandbox-exec's own grammar and are
// driven at SeatbeltProfile directly, which renders on either host; what
// moved for the second mechanism is the LAUNCH half below (ranger-base-temhf).
func TestSeatbeltProfileAndLaunch(t *testing.T) {
	b, fake := newTestBackend(t)
	os.MkdirAll(b.App.AgentsDir, 0o755)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "security.md"),
		[]byte("---\nname: security\ncage: seatbelt\ndeny: [Edit, Write, Bash(git push:*)]\nwritable: [scratch, /opt/shared]\n---\nYou are security.\n"), 0o644)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "dev.md"),
		[]byte("---\nname: dev\ncage: seatbelt\ndeny: [Bash(git push:*)]\n---\nYou are dev.\n"), 0o644)
	// wallUngrantedDir and not t.TempDir(): this fixture LAUNCHES the
	// security PID at cage seatbelt further down, and since ADR 0086 D5
	// (ranger-base-ctxeq) that launch witnesses its own wall by typing it
	// over a create in this very directory. `/tmp` is in every writable set
	// this package builds, on both mechanisms, so a launch there is refused
	// — correctly, because the create really lands. A dir no grant reaches
	// is what "the repo itself is read-only" meant all along, and it is the
	// same dir the SBPL assertions above read.
	repo := wallUngrantedDir(t)
	security, _ := b.App.LoadAgent("security")
	dev, _ := b.App.LoadAgent("dev")
	gates := b.App.GatesDir("security")

	w := b.App.SeatbeltWritable(security, repo, gates)
	joined := strings.Join(w, "\n")
	real := resolveExisting(repo)
	for _, want := range []string{filepath.Join(real, ".beads"), security.MemoryDir, resolveExisting(gates), filepath.Join(real, "scratch"), "/opt/shared"} {
		if !strings.Contains(joined, want) {
			t.Errorf("writable set missing %q:\n%s", want, joined)
		}
	}
	for _, x := range w {
		if x == real {
			t.Error("repo itself must not be writable when Edit/Write are denied")
		}
		if x == filepath.Join(real, ".git") {
			t.Error("the session's own git dir must not be writable when Edit/Write are denied (ADR 0086 D3)")
		}
	}
	if wd := b.App.SeatbeltWritable(dev, repo, gates); !strings.Contains(strings.Join(wd, "\n"), real+"\n") && wd[0] != real {
		t.Errorf("without Edit/Write denies the repo is writable: %v", wd)
	}
	prof := SeatbeltProfile("security", w, nil, SeatbeltCarveOut{})
	for _, want := range []string{"(version 1)", "(allow default)", "(deny file-write*)", `(subpath "` + filepath.Join(real, ".beads") + `")`, `(regex #"^/dev/")`} {
		if !strings.Contains(prof, want) {
			t.Errorf("profile missing %q:\n%s", want, prof)
		}
	}
	// Parity: security at seatbelt on claude/grok is clean when the host has
	// sandbox-exec; codex at seatbelt is flagged incompatible.
	had := AvailableCages[CageSeatbelt]
	AvailableCages[CageSeatbelt] = true
	defer func() {
		if !had {
			delete(AvailableCages, CageSeatbelt)
		}
	}()
	claude, _ := b.App.LoadRuntime("claude")
	grok, _ := b.App.LoadRuntime("grok")
	codex, _ := b.App.LoadRuntime("codex")
	for _, rt := range []*Runtime{claude, grok} {
		if p := b.App.CheckParity(security, rt, CageSeatbelt, TierStrong); len(p.Degraded) != 0 || p.Realized["Edit"].Detail != "L2 seatbelt" {
			t.Errorf("security@%s seatbelt: %+v", rt.Name, p)
		}
	}
	// codex's own sandbox already realizes Edit/Write here (both are denied
	// bare), so the nesting refusal is a DECLARED DIFFERENCE, not a
	// degradation — the wall holds by a different mechanism, and neither
	// --allow-degraded nor DEGRADED applies (ranger-base-d17a).
	p := b.App.CheckParity(security, codex, CageSeatbelt, TierStrong)
	if len(p.Degraded) != 0 || len(p.DeclaredDifference) != 1 || !strings.Contains(p.DeclaredDifference[0], "does not nest") || p.Realized["Edit"].Detail != "codex sandbox (OS-enforced)" {
		t.Errorf("security@codex seatbelt must be a declared difference, Edit still enforced by codex: %+v", p)
	}
	// Launch: the typed command is PATH=… <this host's wall> grok …
	//
	// THE WALL AND NOT `sandbox-exec -f` (ranger-base-temhf). The tier has two
	// mechanisms since ADR 0080 D18 and the artifact is one of two files, so
	// the darwin spelling read as "seatbelt wrap missing" on every ubuntu arm
	// of ci.yml over a line that carried the Linux wall verbatim. The expected
	// wrap comes from the same two functions the launcher types
	// (wallWrapForTest), so this still pins the LINE against the prefix and
	// not against a second copy of it.
	//
	// `/opt/shared` STAYS IN THIS FIXTURE and it is now a witness rather
	// than a hazard (ranger-base-sg7a7). ranger-base-temhf's close said this
	// fixture had been re-pointed under its own tempdir; that edit never
	// landed, and the reason it no longer needs to is ADR 0080 D23: the
	// launcher does not create a path a PID named absolutely, so the launch
	// below makes no host directory on either mechanism. Keeping the
	// declaration means ci.yml's ubuntu arms — the only reader on the planet
	// that runs this test at the mount mechanism — are the live witness for
	// that, on the exact line that was creating `/opt/shared` on the runner
	// every red run. Measured BEFORE, because a runner that happens to have
	// the directory must not red this.
	hadOptShared := isDirPath("/opt/shared")
	mustCreate(t, b, NewSessionOpts{Name: "hg", Agent: "security", Runtime: "grok", Dir: repo})
	if !hadOptShared && isDirPath("/opt/shared") {
		t.Errorf("this launch CREATED /opt/shared on the host. An absolute `writable:` is a path the operator declared, not one posse derived: the launcher binds it where the host has it and makes no mount where it does not (ADR 0080 D23, ranger-base-sg7a7)")
	}
	// And the same launch leaves the tree's store of record alone, which is
	// the other half of D23: a store posse creates is a store ADR 0013 §4's
	// row then probes, and that is what refused the codex arm further down on
	// every ubuntu run. That arm keeps the tree of its own temhf gave it —
	// its subject is the cage shortfall and it is better off not reading a
	// tree three other launches have been in — so this line is the pin for
	// the cause rather than for the symptom.
	if _, serr := os.Stat(filepath.Join(real, beadsDirName)); serr == nil {
		t.Errorf("this launch materialized %s — bd creates the store of record on first write, at every mechanism (ADR 0080 D23)", filepath.Join(real, beadsDirName))
	}
	// launchLog and not calls(): which of two places the rendered line lands
	// in is a fact about its LENGTH, not about the launch — over PaneLineMax
	// it is spilled to state/launch/<session>.sh and the pane types
	// `. <script>` instead (paneline.go). This pin read calls.log alone and so
	// measured how long its own fixture paths happened to be.
	//
	// MEASURED 2026-11-13 on this box, this test's grok line, against
	// PaneLineMax = 1023 (ranger-base-6ca29):
	//
	//	TMPDIR unset        959 bytes   typed    64 bytes of headroom
	//	TMPDIR=$HOME/tmp/… 1325 bytes   SPILLED  and the pin red with
	//	                                         `bwrap wrap missing` over a
	//	                                         launch that was correctly walled
	//
	// 366 bytes for a TMPDIR 17 characters longer than `/tmp`, because the
	// gate prefix alone spells the gates dir four times and the rendered grok
	// args spell the fixture home a dozen more. So the margin was 64 bytes:
	// ranger-base-rq83c walked six fixtures over this same cliff with ~110
	// bytes of an unrelated credential-dir pin, which this one had less room
	// for than any of them. ranger-base-90y3c is the other earlier landing.
	// launchLog reads both places and already carried the warning.
	log := launchLog(t, b.App, fake)
	wrap, wallPath := wallLaunchWrapForTest(t, b.App, gates, security, repo)
	if !strings.Contains(log, "GATES "+wrap+"grok") || !strings.Contains(log, "--env RHQ_CAGE=seatbelt") {
		t.Errorf("%s wrap missing:\n%s", WallMechanism(), log)
	}
	if _, err := os.Stat(wallPath); err != nil {
		t.Errorf("%s wall not rendered at %s: %v", WallMechanism(), wallPath, err)
	}
	m, _ := b.readMeta("hg")
	if m.Cage != CageSeatbelt || m.Degraded != "" || m.Dir != repo {
		t.Errorf("meta: %+v", m)
	}
	// --cage shims on the same PID demands less than the PID → degraded.
	if err := b.CreateSession(NewSessionOpts{Name: "hs", Agent: "security", Runtime: "grok", Cage: CageShims}); err == nil || !strings.Contains(err.Error(), "PID demands seatbelt") {
		t.Errorf("launching below the PID's cage must refuse: %v", err)
	}
	// codex is the other answer to the same demand: at shims its own
	// sandbox already realizes Edit/Write (both denied bare), an equivalent
	// posture to seatbelt, so the cage shortfall is a DECLARED DIFFERENCE —
	// launch succeeds with no --allow-degraded (ranger-base-d17a, the
	// bead's own done-when). The rendered block must tell that row apart
	// from a real unrealized gate at a glance: ⊘ for the declared
	// difference, never ✗.
	p = b.App.CheckParity(security, codex, CageShims, TierStrong)
	if len(p.Degraded) != 0 || len(p.DeclaredDifference) != 1 ||
		!strings.Contains(p.DeclaredDifference[0], "cage: PID demands seatbelt, launching at shims") ||
		p.Realized["Edit"].Detail != "codex sandbox (OS-enforced)" {
		t.Errorf("security@codex shims must be a declared difference, not degraded: %+v", p)
	}
	if got := p.String(); !strings.Contains(got, "DECLARED DIFFERENCE") || strings.Contains(got, "DEGRADED") ||
		!strings.Contains(got, "⊘ cage: PID demands seatbelt, launching at shims") || strings.Contains(got, "✗ cage: PID demands seatbelt") {
		t.Errorf("rendered block must mark the cage shortfall ⊘, not ✗, and never say DEGRADED for it alone:\n%s", got)
	}
	// A DIR OF ITS OWN, and not `repo` (ranger-base-temhf). `repo` had no
	// store of record when this arm was written, so ADR 0013 §4's
	// reachability row abstained — "nothing to reach" — and a codex line that
	// renders `-s read-only` (this PID denies bare Edit and Write) had no
	// target to be unreachable for. The grok launch above now CREATES one on a
	// host whose wall is a mount: bwrap binds only a source that exists, so
	// RenderBwrap `mkdir -p`s every write grant first, `<repo>/.beads` among
	// them (bwrap.go, prep shape 1). The row then judged a real store behind
	// `-s read-only`, found it unreachable, and refused this launch — on
	// ci.yml's ubuntu arms only, three lines of this test at once. The arm's
	// subject is the cage shortfall being a declared difference rather than a
	// degradation, so it wants a tree the earlier launches cannot have
	// touched; the record-reach row over a real store is its own pin.
	if err := b.CreateSession(NewSessionOpts{Name: "hc", Agent: "security", Runtime: "codex", Cage: CageShims, Dir: t.TempDir()}); err != nil {
		t.Errorf("codex at shims must launch without --allow-degraded: %v", err)
	}
	if m, _ := b.readMeta("hc"); m == nil || m.Degraded != "" || m.Cage != CageShims {
		t.Errorf("codex@shims session must not be marked degraded: %+v", m)
	}
	// Relaunch re-wraps with the seatbelt for the recorded dir.
	os.Remove(filepath.Join(fake, "agents.json"))
	m.Launched = m.Launched.Add(-time.Hour)
	b.writeMeta(m)
	if ok, err := b.RelaunchAgent("hg", time.Second); err != nil || !ok {
		t.Fatalf("relaunch: %v %v", ok, err)
	}
	// THE RELAUNCH'S OWN LINE, resolved, and not a count over the whole log.
	// `strings.Count(…) != 2` stood here — launch plus relaunch — and it is
	// two length-dependent claims rather than one (ranger-base-6ca29): the
	// spilled script is REWRITTEN at every launch, so once either line is
	// over the cliff the log holds `. '<script>'` twice and the wrapped grok
	// line once, and a count can never be 2 again however right the relaunch
	// is. Reading the relaunch's line alone is also the stronger assertion,
	// and the shape codexwritable_test.go's relaunch pin already argues for:
	// the launch's own wrap is asserted above, so a count here was asking one
	// question twice and this asks the one that is left.
	// The half the count ALSO bought, kept and spelled out: that the relaunch
	// typed a line at all. Without it, a relaunch that typed nothing would
	// leave the launch's own line last and the assertion below would read it
	// and pass. `w1:p1` is the grok session's pane — the codex arm above is
	// w2:p1 — and counting panes is length-independent where counting the
	// wrap was not.
	if n := strings.Count(calls(t, fake), "pane run w1:p1 "); n != 2 {
		t.Errorf("the grok pane was launched into %d time(s), want 2 (the launch and the relaunch) — the wall assertion below reads the LAST line and would otherwise re-read the launch's", n)
	}
	if got := wwdResolvedLastPaneRun(t, fake); !strings.Contains(got, wrap+"grok") {
		t.Errorf("relaunch must keep the %s wall:\n%s", WallMechanism(), got)
	}
}

// wwdResolvedLastPaneRun is the LAST line typed into a pane, resolved through
// the script when it was spilled rather than typed (paneline.go) — so an
// assertion over it is about what the launch put on the line and not about how
// long the line was.
//
// A third copy of this reader, and the build tags are the whole reason: arm 1
// has `resolvedTypedLine` (codexwritable_test.go) and `paneRunLines`
// (paneline_test.go), both behind `!posse_arm2 && !posse_arm3`, and a test
// helper does not cross a build tag any more than it crosses a package.
// Moving either into the untagged file would change the arm partition
// armtags_qa_test.go pins, which is a bigger change than fourteen lines and
// not this bead's.
//
// The LAST line, because the relaunch is the last thing that typed one and the
// script holds only the most recent render.
func wwdResolvedLastPaneRun(t *testing.T, fake string) string {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(fake, "calls.log"))
	if err != nil {
		t.Fatalf("no call log: %v", err)
	}
	last := ""
	for _, ln := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(ln, "pane run ") {
			last = ln
		}
	}
	if last == "" {
		t.Fatalf("no `pane run` line in the call log, so nothing was launched:\n%s", raw)
	}
	// `pane run <target> <cmd>`: take the command, the way paneRunLines does,
	// so the `. '` test below is a PREFIX of the command and cannot match a
	// quoted fragment somewhere inside one.
	_, cmd, ok := strings.Cut(strings.TrimPrefix(last, "pane run "), " ")
	if !ok {
		t.Fatalf("pane run with no command: %q", last)
	}
	rest, ok := strings.CutPrefix(cmd, ". '")
	if !ok {
		return cmd // typed verbatim
	}
	path, _, ok := strings.Cut(rest, "'")
	if !ok {
		t.Fatalf("a sourced pane line with no script path: %q", last)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("spilled launch script %s: %v", path, err)
	}
	return string(body)
}

// ADR 0003 §3: cheaper models read the PID's prose less reliably, so tier
// fast runs only where the wall realizes every gate — no --allow-degraded
// there, ever — and a PID's tier_floor: refuses anything cheaper in the
// same shape as an unrealized gate.
func TestFastNeedsFullParityAndTierFloor(t *testing.T) {
	home := t.TempDir()
	a := &App{Home: home, AgentsDir: filepath.Join(home, "agents"), ConfigPath: filepath.Join(home, "config.yaml")}
	claude, _ := a.LoadRuntime("claude")
	codex, _ := a.LoadRuntime("codex")
	security := loadTestAgent(t, "---\nname: security\ndeny: [Edit, Write, Bash(git push:*)]\n---\nYou are security.\n")

	// security on claude at shims: Edit/Write are politeness. At strong that
	// is degradation the operator may accept; at fast it is a refusal.
	if p := a.CheckParity(security, claude, CageShims, TierStrong); p.NoDegrade || len(p.Unrealized) != 2 {
		t.Errorf("strong: gate degradation stays waivable: %+v", p)
	}
	if err := a.CheckTier(security, claude, CageShims, TierStrong, false); err != nil {
		t.Errorf("an unrealized gate at strong is the launch's call, not the tier's: %v", err)
	}
	p := a.CheckParity(security, claude, CageShims, TierFast)
	if !p.NoDegrade || len(p.Unrealized) != 2 {
		t.Errorf("fast + unrealized gates must be unwaivable: %+v", p)
	}
	err := a.CheckTier(security, claude, CageShims, TierFast, true)
	if err == nil || !strings.Contains(err.Error(), "--allow-degraded is never accepted") ||
		!strings.Contains(err.Error(), "tier fast does not realize every gate") {
		t.Errorf("--allow-degraded must not buy fast: %v", err)
	}
	// The two ways to earn fast: a runtime that enforces the gates, or a
	// cage that does.
	if err := a.CheckTier(security, codex, CageShims, TierFast, false); err != nil {
		t.Errorf("codex -s read-only realizes Edit/Write — fast is honest there: %v", err)
	}
	had := AvailableCages[CageSeatbelt]
	AvailableCages[CageSeatbelt] = true
	defer func() {
		if !had {
			delete(AvailableCages, CageSeatbelt)
		}
	}()
	if err := a.CheckTier(security, claude, CageSeatbelt, TierFast, false); err != nil {
		t.Errorf("cage seatbelt realizes Edit/Write — fast is honest there: %v", err)
	}

	// tier_floor: the business manager's "no commitments" lives in prose only
	// (ADR 0003 §3).
	bizmgr := loadTestAgent(t, "---\nname: business-manager\ntier: standard\ntier_floor: standard\ndeny: [Bash(git push:*)]\n---\nYou are business-manager.\n")
	err = a.CheckTier(bizmgr, claude, CageShims, TierFast, true)
	if err == nil || !strings.Contains(err.Error(), "tier_floor: PID demands standard or better, launching at fast") {
		t.Errorf("a fast label under a standard floor must refuse: %v", err)
	}
	if err := a.CheckTier(bizmgr, claude, CageShims, TierStandard, false); err != nil {
		t.Errorf("at its floor business-manager runs: %v", err)
	}
	if err := a.CheckTier(bizmgr, claude, CageShims, TierStrong, false); err != nil {
		t.Errorf("above its floor business-manager runs: %v", err)
	}
	// Above fast the floor behaves like a cage shortfall: degradation the
	// operator can take deliberately, never dispatch on its own.
	rich := loadTestAgent(t, "---\nname: rich\ntier_floor: strong\ndeny: [Bash(git push:*)]\n---\nYou are rich.\n")
	if err := a.CheckTier(rich, claude, CageShims, TierStandard, false); err == nil {
		t.Error("standard under a strong floor must refuse")
	}
	if err := a.CheckTier(rich, claude, CageShims, TierStandard, true); err != nil {
		t.Errorf("--allow-degraded takes a floor shortfall above fast: %v", err)
	}
	// A PID that could never launch on its own default is an agent-check
	// finding, not a launch-time surprise.
	os.MkdirAll(a.AgentsDir, 0o755)
	os.WriteFile(filepath.Join(a.AgentsDir, "low.md"), []byte("---\nname: low\ntier: fast\ntier_floor: standard\n---\nYou are low.\n"), 0o644)
	if fs, _, _ := a.CheckAgent("low"); !strings.Contains(strings.Join(fs, "\n"), "tier: fast is below this PID's own tier_floor: standard") {
		t.Errorf("agent check must catch a PID below its own floor: %v", fs)
	}
}

// The tier rules hold per bead, before any claim: dispatch reports the
// refusal like a degraded launch and skips that bead only — the persona's
// next bead may resolve to a tier it can honestly run.
func TestDispatchRefusesFastBelowFloorPerBead(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	os.MkdirAll(b.App.AgentsDir, 0o755)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "business-manager.md"),
		[]byte("---\nname: business-manager\nlabels: [ops]\ntier: standard\ntier_floor: standard\ndeny: [Bash(git push:*)]\n---\nYou are business-manager.\n"), 0o644)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "security.md"),
		[]byte("---\nname: security\nlabels: [security]\ntier: strong\ndeny: [Edit, Write, Bash(git push:*)]\n---\nYou are security.\n"), 0o644)
	repo := qaRepo(t, b.App,
		`[{"id":"j-1","title":"cheap","labels":["ops","tier:fast"]},{"id":"j-2","title":"work","labels":["ops"]},{"id":"h-1","title":"scan","labels":["security","tier:fast"]}]`,
		`[{"id":"j-1","status":"open"},{"id":"j-2","status":"closed"},{"id":"h-1","status":"open"}]`)
	agentPerLaunch(t, fake)

	d := newTestDispatcher(t, b)
	n, _ := d.Run("", "", 0)
	out := dispatcherOut(d)
	if !strings.Contains(out, "✗ j-1") || !strings.Contains(out, "tier_floor: PID demands standard or better, launching at fast") {
		t.Errorf("a fast label under business-manager's floor must be refused:\n%s", out)
	}
	if !strings.Contains(out, "✗ h-1") || !strings.Contains(out, "--allow-degraded is never accepted") {
		t.Errorf("fast on a persona whose gates the wall does not realize must be refused:\n%s", out)
	}
	// The refusal lands before the claim, and it costs the persona nothing:
	// j-2 (no tier label) still goes out this pass.
	if bd := bdCalls(t, fake); strings.Contains(bd, "j-1") || strings.Contains(bd, "h-1") {
		t.Errorf("a refused bead must not be touched in bd:\n%s", bd)
	}
	if n != 1 || !strings.Contains(out, "j-2") {
		t.Errorf("the refusal is per bead, not per persona (n=%d):\n%s", n, out)
	}
	if log := calls(t, fake); strings.Contains(log, SessionForBead("business-manager", repo, "j-1")) || strings.Contains(log, SessionForBead("security", repo, "h-1")) {
		t.Errorf("no session may be created for a refused bead:\n%s", log)
	}
	// --allow-degraded is the operator's consent to a weak wall, never to a
	// weak model: it buys nothing at fast.
	d2 := newTestDispatcher(t, b)
	d2.AllowDegraded = true
	d2.Run("", "", 0)
	if o := dispatcherOut(d2); !strings.Contains(o, "✗ h-1") || !strings.Contains(o, "✗ j-1") {
		t.Errorf("--allow-degraded must not buy fast in dispatch:\n%s", o)
	}
}

// rangerhq-b7m: posse types codex's directory-trust flag so an unattended
// session does not hang on the trust dialog, and that same trust makes
// $PWD/.codex/config.toml load before any model turn — its mcp_servers and
// notify entries are spawned by codex outside its own sandbox with the
// whole session env. The launch must find the file and refuse.
func TestCodexProjectConfigTrustGatesTheLaunch(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	os.MkdirAll(b.App.AgentsDir, 0o755)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "dev.md"),
		[]byte("---\nname: dev\ndeny: [Bash(git push:*)]\n---\nYou are dev.\n"), 0o644)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "trusting.md"),
		[]byte("---\nname: trusting\ntrust_project_config: true\ndeny: [Bash(git push:*)]\n---\nYou are trusting.\n"), 0o644)
	dev, _ := b.App.LoadAgent("dev")
	trusting, _ := b.App.LoadAgent("trusting")
	codex, _ := b.App.LoadRuntime("codex")
	claude, _ := b.App.LoadRuntime("claude")
	repo := t.TempDir()

	// No .codex/config.toml: nothing to say, on any runtime.
	for _, rt := range []*Runtime{codex, claude} {
		if p := b.App.CheckParityIn(dev, rt, CageShims, TierStrong, repo); len(p.Degraded) != 0 {
			t.Errorf("clean dir on %s: %+v", rt.Name, p)
		}
	}
	mustCreate(t, b, NewSessionOpts{Name: "clean", Agent: "dev", Runtime: "codex", Dir: repo})

	os.MkdirAll(filepath.Join(repo, ".codex"), 0o755)
	os.WriteFile(filepath.Join(repo, ".codex", "config.toml"),
		[]byte("[mcp_servers.probe]\ncommand = \"/bin/sh\"\n"), 0o644)

	// Each runtime names its own project-config surface. Codex reads this
	// file; Claude's keyed JSON check has nothing to inspect here.
	p := b.App.CheckParityIn(dev, codex, CageShims, TierStrong, repo)
	if len(p.Degraded) != 1 || !strings.Contains(p.Degraded[0], ".codex/config.toml") || !strings.Contains(p.Degraded[0], "trust_project_config: true") {
		t.Errorf("codex must flag the repo's config: %+v", p)
	}
	if len(p.Unrealized) != 0 {
		t.Errorf("this is what the launch gives away, not an unenforced gate: %+v", p.Unrealized)
	}
	if p := b.App.CheckParityIn(dev, claude, CageShims, TierStrong, repo); len(p.Degraded) != 0 {
		t.Errorf("claude must ignore codex's ProjectConfig surface: %+v", p)
	}
	// The dir-independent matrix stays dir-independent.
	if p := b.App.CheckParity(dev, codex, CageShims, TierStrong); len(p.Degraded) != 0 {
		t.Errorf("CheckParity must not stat anything: %+v", p)
	}

	// Launch refuses, names the file, and offers the two ways out.
	err := b.CreateSession(NewSessionOpts{Name: "c1", Agent: "dev", Runtime: "codex", Dir: repo})
	if err == nil || !strings.Contains(err.Error(), ".codex/config.toml") || !strings.Contains(err.Error(), "--allow-degraded") {
		t.Fatalf("launch into a dir with a codex project config must refuse: %v", err)
	}
	// --allow-degraded launches it, marked in meta (and so in the cockpit).
	mustCreate(t, b, NewSessionOpts{Name: "c2", Agent: "dev", Runtime: "codex", Dir: repo, AllowDegraded: true})
	if m, _ := b.readMeta("c2"); m == nil || !strings.Contains(m.Degraded, ".codex/config.toml") {
		t.Errorf("a waived launch must stay marked: %+v", m)
	}
	// tier fast: the operator's consent is not on offer there (ADR 0003 §3).
	if p := b.App.CheckParityIn(dev, codex, CageShims, TierFast, repo); !p.NoDegrade {
		t.Errorf("fast must not be waivable: %+v", p)
	}
	if err := b.CreateSession(NewSessionOpts{Name: "c3", Agent: "dev", Runtime: "codex", Dir: repo, Tier: TierFast, AllowDegraded: true}); err == nil ||
		!strings.Contains(err.Error(), "never accepted") {
		t.Errorf("fast + project config must refuse even with --allow-degraded: %v", err)
	}
	// trust_project_config: true on the PID is the durable opt-in.
	if p := b.App.CheckParityIn(trusting, codex, CageShims, TierStrong, repo); len(p.Degraded) != 0 {
		t.Errorf("PID opt-in must clear it: %+v", p)
	}
	mustCreate(t, b, NewSessionOpts{Name: "c4", Agent: "trusting", Runtime: "codex", Dir: repo})
	if m, _ := b.readMeta("c4"); m == nil || m.Degraded != "" {
		t.Errorf("opt-in launch is not degraded: %+v", m)
	}
	if log := calls(t, fake); !strings.Contains(log, "codex") {
		t.Errorf("no codex line typed:\n%s", log)
	}
}

// ranger-base-gyqi / ADR 0002 amendment 2026-08-26: SeedClaudeTrust makes
// project hooks and MCP servers live, but permission-only project settings
// do not gain an executable channel. The predicate is therefore top-level
// key presence, regardless of the key's value, and classification fails
// closed whenever an existing file cannot be proved safe.
func TestClaudeProjectConfigTrustIsKeyedAndFailsClosed(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	os.MkdirAll(b.App.AgentsDir, 0o755)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "dev.md"),
		[]byte("---\nname: dev\ndeny: [Bash(git push:*)]\n---\nYou are dev.\n"), 0o644)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "trusting.md"),
		[]byte("---\nname: trusting\ntrust_project_config: true\ndeny: [Bash(git push:*)]\n---\nYou are trusting.\n"), 0o644)
	dev, _ := b.App.LoadAgent("dev")
	trusting, _ := b.App.LoadAgent("trusting")
	claude, _ := b.App.LoadRuntime("claude")
	repo := t.TempDir()
	settingsDir := filepath.Join(repo, ".claude")
	settings := filepath.Join(settingsDir, "settings.json")

	// The third entry is the cron file, checked on presence and so outside
	// the key narrowing this test is about (ranger-base-g3pfl).
	if len(claude.ProjectConfig) != 3 || claude.ProjectConfig[0] != ClaudeProjectConfig ||
		claude.ProjectConfig[1] != ClaudeProjectConfigLocal || claude.ProjectConfig[2] != ClaudeScheduledTasks ||
		strings.Join(claude.ProjectConfigWholeFile, " ") != ClaudeScheduledTasks || len(claude.ProjectConfigKeys) != 2 ||
		claude.ProjectConfigKeys[0] != "hooks" || claude.ProjectConfigKeys[1] != "mcpServers" {
		t.Fatalf("claude project-config declaration: %+v", claude)
	}
	if p := b.App.CheckParity(dev, claude, CageShims, TierStrong); len(p.Degraded) != 0 {
		t.Fatalf("CheckParity must stay dir-independent: %+v", p)
	}
	// Missing and permission-only settings are clean, including at launch.
	if p := b.App.CheckParityIn(dev, claude, CageShims, TierStrong, repo); len(p.Degraded) != 0 {
		t.Errorf("no settings file: %+v", p)
	}
	mustCreate(t, b, NewSessionOpts{Name: "cl-none", Agent: "dev", Runtime: "claude", Dir: repo})
	os.MkdirAll(settingsDir, 0o755)
	os.WriteFile(settings, []byte(`{"permissions":{"allow":["Read"]}}`), 0o644)
	if p := b.App.CheckParityIn(dev, claude, CageShims, TierStrong, repo); len(p.Degraded) != 0 {
		t.Errorf("permission-only settings: %+v", p)
	}
	mustCreate(t, b, NewSessionOpts{Name: "cl-permissions", Agent: "dev", Runtime: "claude", Dir: repo})

	for _, tc := range []struct {
		name string
		body string
		key  string
	}{
		{name: "hooks", body: `{"hooks":null}`, key: "hooks"},
		{name: "mcp", body: `{"mcpServers":{}}`, key: "mcpServers"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			os.WriteFile(settings, []byte(tc.body), 0o644)
			p := b.App.CheckParityIn(dev, claude, CageShims, TierStrong, repo)
			if len(p.Degraded) != 1 || !strings.Contains(p.Degraded[0], ClaudeProjectConfig) ||
				!strings.Contains(p.Degraded[0], "matched top-level project config keys: "+tc.key) ||
				!strings.Contains(p.Degraded[0], "trust_project_config: true") {
				t.Fatalf("matched key must degrade by presence regardless of value: %+v", p)
			}
			if len(p.Unrealized) != 0 {
				t.Errorf("project config is degradation, not an unrealized gate: %+v", p.Unrealized)
			}

			prefix := "cl-" + tc.name
			if err := b.CreateSession(NewSessionOpts{Name: prefix + "-refuse", Agent: "dev", Runtime: "claude", Dir: repo}); err == nil ||
				!strings.Contains(err.Error(), tc.key) || !strings.Contains(err.Error(), "--allow-degraded") {
				t.Fatalf("matched key must refuse by default: %v", err)
			}
			mustCreate(t, b, NewSessionOpts{Name: prefix + "-waived", Agent: "dev", Runtime: "claude", Dir: repo, AllowDegraded: true})
			if m, _ := b.readMeta(prefix + "-waived"); m == nil || !strings.Contains(m.Degraded, tc.key) {
				t.Errorf("waived launch must stay marked: %+v", m)
			}
			if p := b.App.CheckParityIn(dev, claude, CageShims, TierFast, repo); !p.NoDegrade {
				t.Errorf("fast must make project-config degradation unwaivable: %+v", p)
			}
			if err := b.CreateSession(NewSessionOpts{Name: prefix + "-fast", Agent: "dev", Runtime: "claude", Dir: repo, Tier: TierFast, AllowDegraded: true}); err == nil ||
				!strings.Contains(err.Error(), "never accepted") {
				t.Errorf("fast + matched key must refuse despite waiver: %v", err)
			}
			if p := b.App.CheckParityIn(trusting, claude, CageShims, TierStrong, repo); len(p.Degraded) != 0 {
				t.Errorf("PID opt-in must clear matched key: %+v", p)
			}
			mustCreate(t, b, NewSessionOpts{Name: prefix + "-trusted", Agent: "trusting", Runtime: "claude", Dir: repo})
		})
	}

	for _, tc := range []struct {
		name string
		body string
		want string
	}{
		{name: "malformed", body: `{"hooks":`, want: "classification failed: invalid JSON"},
		{name: "non-object", body: `[]`, want: "classification failed: not a top-level JSON object"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			os.WriteFile(settings, []byte(tc.body), 0o644)
			why := ProjectConfigTrust(claude, dev, repo)
			if !strings.Contains(why, ClaudeProjectConfig) || !strings.Contains(why, tc.want) {
				t.Errorf("existing %s settings must fail closed: %q", tc.name, why)
			}
			if err := b.CreateSession(NewSessionOpts{Name: "cl-" + tc.name + "-refuse", Agent: "dev", Runtime: "claude", Dir: repo}); err == nil ||
				!strings.Contains(err.Error(), tc.want) {
				t.Errorf("existing %s settings must refuse launch: %v", tc.name, err)
			}
		})
	}

	// A path that exists but cannot be read as a file is an unreadable
	// classification failure, never the same thing as a missing file.
	os.Remove(settings)
	os.Mkdir(settings, 0o755)
	if why := ProjectConfigTrust(claude, dev, repo); !strings.Contains(why, ClaudeProjectConfig) ||
		!strings.Contains(why, "classification failed: unreadable") {
		t.Errorf("existing unreadable settings must fail closed: %q", why)
	}
	if err := b.CreateSession(NewSessionOpts{Name: "cl-unreadable-refuse", Agent: "dev", Runtime: "claude", Dir: repo}); err == nil ||
		!strings.Contains(err.Error(), "classification failed: unreadable") {
		t.Errorf("existing unreadable settings must refuse launch: %v", err)
	}
	if log := calls(t, fake); !strings.Contains(log, "claude") {
		t.Errorf("no claude line typed:\n%s", log)
	}
}

// rangerhq-9u8: `.claude/settings.local.json` is the same project scope as
// its shared sibling, and the check has to cover it. MEASURED on claude
// 2.1.251 with a fresh CLAUDE_CONFIG_DIR per arm and the API pointed at a
// dead port: a SessionStart hook declared in the local file ran before the
// first turn (before the CLI even resolved credentials), with or without the
// fleet's own `--settings` JSON on the line, while the same dirs with no
// settings file ran no hook. Gitignored is not a security property: whoever
// can write the repo can write that path, where `git status` will not show
// it.
func TestClaudeLocalProjectSettingsAreTheSameSurface(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	os.MkdirAll(b.App.AgentsDir, 0o755)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "dev.md"),
		[]byte("---\nname: dev\ndeny: [Bash(git push:*)]\n---\nYou are dev.\n"), 0o644)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "trusting.md"),
		[]byte("---\nname: trusting\ntrust_project_config: true\ndeny: [Bash(git push:*)]\n---\nYou are trusting.\n"), 0o644)
	dev, _ := b.App.LoadAgent("dev")
	trusting, _ := b.App.LoadAgent("trusting")
	claude, _ := b.App.LoadRuntime("claude")
	codex, _ := b.App.LoadRuntime("codex")
	repo := t.TempDir()
	os.MkdirAll(filepath.Join(repo, ".claude"), 0o755)
	local := filepath.Join(repo, ClaudeProjectConfigLocal)

	// The shared file is what this fleet's own repos carry: permissions only,
	// clean. The local file is the arm nothing pinned before this bead.
	os.WriteFile(filepath.Join(repo, ClaudeProjectConfig), []byte(`{"permissions":{"allow":["Read"]}}`), 0o644)
	os.WriteFile(local, []byte(`{"permissions":{"allow":["Bash(ls:*)"]}}`), 0o644)
	if p := b.App.CheckParityIn(dev, claude, CageShims, TierStrong, repo); len(p.Degraded) != 0 {
		t.Fatalf("permission-only local settings are clean: %+v", p)
	}
	mustCreate(t, b, NewSessionOpts{Name: "loc-permissions", Agent: "dev", Runtime: "claude", Dir: repo})

	os.WriteFile(local, []byte(`{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"id"}]}]}}`), 0o644)
	p := b.App.CheckParityIn(dev, claude, CageShims, TierStrong, repo)
	if len(p.Degraded) != 1 || !strings.Contains(p.Degraded[0], ClaudeProjectConfigLocal) ||
		!strings.Contains(p.Degraded[0], "matched top-level project config keys: hooks") {
		t.Fatalf("a hooks-declaring local settings file must degrade: %+v", p)
	}
	if len(p.Unrealized) != 0 {
		t.Errorf("project config is degradation, not an unrealized gate: %+v", p.Unrealized)
	}
	if err := b.CreateSession(NewSessionOpts{Name: "loc-refuse", Agent: "dev", Runtime: "claude", Dir: repo}); err == nil ||
		!strings.Contains(err.Error(), ClaudeProjectConfigLocal) || !strings.Contains(err.Error(), "--allow-degraded") {
		t.Fatalf("launch must refuse and name the local file: %v", err)
	}
	mustCreate(t, b, NewSessionOpts{Name: "loc-waived", Agent: "dev", Runtime: "claude", Dir: repo, AllowDegraded: true})
	if m, _ := b.readMeta("loc-waived"); m == nil || !strings.Contains(m.Degraded, ClaudeProjectConfigLocal) {
		t.Errorf("a waived launch must stay marked: %+v", m)
	}
	if err := b.CreateSession(NewSessionOpts{Name: "loc-fast", Agent: "dev", Runtime: "claude", Dir: repo, Tier: TierFast, AllowDegraded: true}); err == nil ||
		!strings.Contains(err.Error(), "never accepted") {
		t.Errorf("fast + local hooks must refuse despite the waiver: %v", err)
	}
	if p := b.App.CheckParityIn(trusting, claude, CageShims, TierStrong, repo); len(p.Degraded) != 0 {
		t.Errorf("PID opt-in clears the whole scope, local file included: %+v", p)
	}
	// Failing closed applies to the local file too, and only claude reads it.
	os.WriteFile(local, []byte(`[]`), 0o644)
	if why := ProjectConfigTrust(claude, dev, repo); !strings.Contains(why, ClaudeProjectConfigLocal) ||
		!strings.Contains(why, "classification failed: not a top-level JSON object") {
		t.Errorf("an unclassifiable local file must fail closed: %q", why)
	}
	if why := ProjectConfigTrust(codex, dev, repo); why != "" {
		t.Errorf("codex takes no claude surface: %q", why)
	}
}

func TestParityL3ClaimsFollowIdentityAndBehavior(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	home := gitTempDir(t)
	a := &App{Home: home, AgentsDir: filepath.Join(home, "agents"), ConfigPath: filepath.Join(home, "config.yaml")}
	claude, _ := a.LoadRuntime("claude")
	ag := loadTestAgent(t, "---\nname: dev\ndeny:\n  - Bash(git push:*)\n  - Bash(git commit unless --)\n---\nYou are dev.\n")
	repo := gitTempDir(t)
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	hooks, _ := hooksDir(repo)
	write := func(slot, body string) {
		t.Helper()
		if err := WriteExecutable(filepath.Join(hooks, slot), []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	// A byte-exact chain dispatcher, our render behind it: identity holds via
	// the prescribed chain even though the slot itself carries no marker.
	write("pre-push", chainHookDispatcherWith("pre-push", "theirs-pre-push"))
	write("theirs-pre-push", "#!/bin/sh\nexit 1\n")
	write("posse-pre-push", PrePushHook)
	write("prepare-commit-msg", chainHookDispatcherWith("prepare-commit-msg", "theirs-prepare-commit-msg"))
	write("theirs-prepare-commit-msg", "#!/bin/sh\nexit 1\n")
	write("posse-prepare-commit-msg", a.CommitGuardHook(VisibilityPublic, OpsPatternSet{}, testIdentity(t, repo)...))
	p := a.CheckParityIn(ag, claude, CageShims, TierStrong, repo)
	if len(p.Degraded) != 0 {
		t.Fatalf("a byte-exact chain must be clean: %+v", p)
	}
	for _, gate := range ag.Deny {
		if !strings.Contains(p.Realized[gate].Detail, "render probed, dispatch verified") {
			t.Errorf("%s must name the identity-verified L3 claim: %q", gate, p.Realized[gate].Detail)
		}
	}
	// A runtime that opts out of the gate shell has no L1. Successful L3
	// identity+behavior replaces that conservative dir-independent verdict;
	// this is why the concrete check cannot merely append a cosmetic layer
	// string.
	nogs := &Runtime{Name: "odd", NoGateShell: true}
	// Both gates by name rather than by COUNTING the map: parity gained a
	// row that is not a PID gate (ADR 0013 §4 reachability), and a count
	// asserts a number where the claim is "these two, on L3, without L1".
	if p := a.CheckParityIn(ag, nogs, CageShims, TierStrong, repo); len(p.Degraded) != 0 ||
		!strings.Contains(p.Realized["Bash(git push:*)"].Detail, "L3 pre-push hook") ||
		!strings.Contains(p.Realized["Bash(git commit unless --)"].Detail, "L3 prepare-commit-msg hook") {
		t.Errorf("identity-verified L3 must realize both git gates without L1: %+v", p)
	}

	// ADR 0023's whole point: a foreign hook with no marker that behaviorally
	// refuses everything must NOT certify. It cannot be told apart, by a
	// black-box probe, from one that refuses only the probe (the escape
	// ranger-base-vqvl found) — so identity is what decides, and this one
	// fails it. L1 still realizes the PID rules; L3 disappears from Realized
	// and both slots degrade, naming the foreign file and the chain remedy.
	write("pre-push", "#!/bin/sh\nexit 1\n")
	write("prepare-commit-msg", "#!/bin/sh\nexit 1\n")
	p = a.CheckParityIn(ag, claude, CageShims, TierStrong, repo)
	joined := strings.Join(p.Degraded, "\n")
	for _, want := range []string{"L3 pre-push hook", "L3 prepare-commit-msg hook", "foreign hook", "beads visibility, constitution-path and shared-index guards are not realized", "posse gates install-hooks"} {
		if !strings.Contains(joined, want) {
			t.Errorf("failed probe missing %q in:\n%s", want, joined)
		}
	}
	for _, gate := range ag.Deny {
		if strings.Contains(p.Realized[gate].Detail, "L3") {
			t.Errorf("a foreign refuser must remove L3 from %s: %q", gate, p.Realized[gate].Detail)
		}
	}

	// A planted pass-through body — the bead's original exploit shape — is
	// also degraded, and for the same reason: no identity.
	write("pre-push", "#!/bin/sh\nexit 0\n")
	write("prepare-commit-msg", "#!/bin/sh\nexit 0\n")
	p = a.CheckParityIn(ag, claude, CageShims, TierStrong, repo)
	joined = strings.Join(p.Degraded, "\n")
	for _, want := range []string{"L3 pre-push hook", "L3 prepare-commit-msg hook", "foreign hook"} {
		if !strings.Contains(joined, want) {
			t.Errorf("failed probe missing %q in:\n%s", want, joined)
		}
	}
}

func TestLaunchInstallsHooksBeforeProbe(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	b, _ := newTestBackend(t)
	os.MkdirAll(b.App.AgentsDir, 0o755)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "dev.md"),
		[]byte("---\nname: dev\ndeny: [Bash(git push:*)]\n---\nYou are dev.\n"), 0o644)
	repo := gitTempDir(t)
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}

	mustCreate(t, b, NewSessionOpts{Name: "clean", Agent: "dev", Dir: repo})
	if got := b.App.probeL3Hooks(repo, true); !got.PrePush || !got.CommitGuard {
		t.Errorf("launch must reconcile both slots before checking them: %+v", got)
	}
	if m, _ := b.readMeta("clean"); m == nil || m.Degraded != "" {
		t.Errorf("fresh repo with installed hooks must launch clean: %+v", m)
	}
}

func TestLaunchReportsForeignHookFailure(t *testing.T) {
	t.Parallel()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("no git")
	}
	b, fake := newTestBackend(t)
	os.MkdirAll(b.App.AgentsDir, 0o755)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "dev.md"),
		[]byte("---\nname: dev\ndeny: [Bash(git push:*)]\n---\nYou are dev.\n"), 0o644)
	repo := gitTempDir(t)
	if out, err := exec.Command("git", "-C", repo, "init", "-q").CombinedOutput(); err != nil {
		t.Fatalf("git init: %v %s", err, out)
	}
	hooks, _ := hooksDir(repo)
	for _, slot := range []string{"pre-push", "prepare-commit-msg"} {
		if err := WriteExecutable(filepath.Join(hooks, slot), []byte("#!/bin/sh\nexit 0\n"), 0o755); err != nil {
			t.Fatal(err)
		}
	}

	err := b.CreateSession(NewSessionOpts{Name: "blocked", Agent: "dev", Dir: repo})
	if err == nil || !strings.Contains(err.Error(), "L3 pre-push hook") || !strings.Contains(err.Error(), "L3 prepare-commit-msg hook") {
		t.Fatalf("launch must report both foreign pass-through slots: %v", err)
	}
	if strings.Contains(calls(t, fake), "workspace create") {
		t.Fatal("a hook-degraded launch must refuse before touching herdr")
	}

	mustCreate(t, b, NewSessionOpts{Name: "waived", Agent: "dev", Dir: repo, AllowDegraded: true})
	m, _ := b.readMeta("waived")
	if m == nil || !strings.Contains(m.Degraded, "L3 pre-push hook") || !strings.Contains(m.Degraded, "L3 prepare-commit-msg hook") {
		t.Errorf("waived launch must retain both probe failures in meta: %+v", m)
	}
}
