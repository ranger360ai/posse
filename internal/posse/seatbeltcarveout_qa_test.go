package posse

// ranger-base-h15: the trailing deny. The tier's wall against the
// constitution was STRUCTURAL — the allow block simply never named the home
// (ADR 0015 §2, pinned in seatbeltconstitution_qa_test.go) — and that
// argument holds only while the constitution is outside every grant. It is
// not: `~/.config/rhq` is a symlink into the constitution repo's `rhq`, and a
// session dispatched into THAT repo is granted cwd whole. Measured twice on
// the live shape (ranger-base-6ne by writing a PID; ranger-base-0djg by
// rendering a probe home and executing under it): agents/, config.yaml,
// recipes/, skills/, envs/ and promoted.json all writable, under both the
// symlink spelling and the real one.
//
// So this file pins the second wall — a deny AFTER the allow, which SBPL
// resolves last-match-wins — and it pins it by EXECUTION under
// sandbox-exec, with the same profile minus the carve-out as the control.
// A deny asserted by reading profile text is a deny nobody has watched
// refuse anything.

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// sbFixture is the live shape in miniature: a constitution repo whose
// ConstitutionSourceDir holds the home, the home reached through a SYMLINK
// the way ~/.config/rhq reaches it, a second repo as the store of record,
// and a redirect from one to the other so the record stage is in the picture —
// developer's constraint on this bead is that the deny must never cost it.
type sbFixture struct {
	a           *App
	repo, store string // the session's repo (cwd) and the store of record
	gates       string
	ag          *AgentFile
}

func sbNewFixture(t *testing.T) sbFixture {
	t.Helper()
	root := sbRoot(t) // HOME elsewhere, TMPDIR a sibling: nothing here is granted by accident
	repo := sbMkdir(t, filepath.Join(root, "constitution"))
	store := sbMkdir(t, filepath.Join(root, "store"))
	for _, r := range []string{repo, store} {
		sbGitInit(t, r)
	}
	// The home lives IN the repo and is reached through the link.
	real := sbMkdir(t, filepath.Join(repo, ConstitutionSourceDir))
	home := filepath.Join(root, "home")
	if err := os.Symlink(real, home); err != nil {
		t.Fatal(err)
	}
	a := NewAppAt(home)
	homeWithConstitution(t, a, "")
	sbMkdir(t, filepath.Join(a.PersonasDir(), "developer"))
	sbWrite(t, filepath.Join(a.PersonasDir(), "developer", "ORDERS.md"), "memory is not law\n")
	sbWrite(t, filepath.Join(repo, "README"), "project work\n")
	// Two personas' gate artifacts: the session's own, and one it has no
	// business writing at all.
	gates := sbMkdir(t, a.GatesDir("developer"))
	sbWrite(t, filepath.Join(sbMkdir(t, filepath.Join(gates, "bin")), "git"), "#!/bin/sh\n")
	sbWrite(t, filepath.Join(sbMkdir(t, filepath.Join(a.GatesDir("devops"), "bin")), "security"), "#!/bin/sh\n")
	// The store of record, reached by a redirect the way a work repo
	// reaches the shared store's .beads.
	sbMkdir(t, filepath.Join(store, beadsDirName))
	sbMkdir(t, filepath.Join(repo, beadsDirName))
	sbWrite(t, filepath.Join(repo, beadsDirName, beadsRedirect), filepath.Join(store, beadsDirName)+"\n")

	ag := &AgentFile{Name: "developer", MemoryDir: filepath.Join(a.PersonasDir(), "developer")}
	return sbFixture{a: a, repo: repo, store: store, gates: gates, ag: ag}
}

func (f sbFixture) writable(t *testing.T) []string {
	t.Helper()
	return f.a.SeatbeltWritable(f.ag, f.repo, f.gates)
}

func (f sbFixture) carve(t *testing.T) SeatbeltCarveOut {
	t.Helper()
	return f.a.SeatbeltCarveOut(f.ag, f.repo, f.gates, f.writable(t))
}

func sbGitInit(t *testing.T, dir string) {
	t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not available")
	}
	// `-b main` and not the box's default. git's own built-in default is
	// still `master`, and `init.defaultBranch` is set on the box that wrote
	// this (by /Library/Developer/CommandLineTools' system gitconfig, not
	// by anything in HOME — so the fixture's HOME isolation does not reach
	// it) and unset on GitHub's runners. The fixtures built here go on to
	// `git rebase main`, which on a runner met `fatal: invalid upstream
	// 'main'` — two QA pins red on macos-latest for as long as ci.yml has
	// existed, over the name of a branch (ranger-base-90y3c).
	if out, err := exec.Command("git", "-C", dir, "init", "-q", "-b", "main").CombinedOutput(); err != nil {
		t.Skipf("git init: %v %s", err, out)
	}
}

func sbWrite(t *testing.T, p, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func sbDenied(c SeatbeltCarveOut, p string) bool { return writeGranted(c.Deny, p) }

// The premise, stated as a test rather than as a paragraph: with cwd inside
// the constitution repo the ALLOW block reaches everything this bead is
// about. If this ever goes green for the wrong reason — a narrower cwd
// grant, a home that moved out of the repo — the carve-out tests below stop
// proving anything, and this one says so first.
func TestQACwdGrantStillReachesTheConstitutionAndTheGates(t *testing.T) {
	f := sbNewFixture(t)
	w := f.writable(t)
	for _, p := range append(f.a.HomeConstitutionPaths(),
		filepath.Join(f.a.StateDir, "gates", "devops"),
		filepath.Join(f.repo, ".git", "hooks")) {
		if !writeGranted(w, p) {
			t.Errorf("premise gone: %s is no longer inside the allow block:\n  %s", p, strings.Join(w, "\n  "))
		}
	}
}

// Item 1 and item 2 of the bead, in the profile: every constitution path
// the detector knows about, plus every persona's gate artifacts, are in the
// trailing deny — and the deny is BELOW the allow, which is the only place
// it works (deny-before-allow leaks; ADR 0014 §3 measured that, and this
// file's execution test would not catch an ordering slip on its own,
// because a leaked allow only shows up for a path some grant covers).
func TestQACarveOutNamesTheConstitutionTheGatesAndTheHooks(t *testing.T) {
	f := sbNewFixture(t)
	c := f.carve(t)
	for _, p := range append(f.a.HomeConstitutionPaths(),
		filepath.Join(f.a.StateDir, "gates"),
		filepath.Join(f.a.StateDir, "gates", "devops", "bin", "security"),
		filepath.Join(f.repo, ".git", "hooks"),
	) {
		if !sbDenied(c, p) {
			t.Errorf("%s is not in the carve-out: %v", p, c.Deny)
		}
	}
	// THE STORE OF RECORD'S OWN HOOKS SLOT WAS IN THAT LIST — "its .git is
	// granted too" — and is in NEITHER list since ranger-base-kfrpv. The
	// grant is gone (nothing in a seat commits in the store repo), so the
	// deny has nothing to narrow, and a deny that exists is a cost of its
	// own at the bwrap mechanism: it renders a read-only bind wall-watch
	// lists, and a host write at the path under it kills every live seat.
	// Asserted as neither granted nor denied, because "not denied" alone
	// would also be true of the hole.
	for _, p := range []string{
		filepath.Join(f.store, ".git"),
		filepath.Join(f.store, ".git", "hooks"),
		filepath.Join(f.store, ".git", "objects"),
	} {
		if writeGranted(f.writable(t), p) {
			t.Errorf("%s is granted — the store repo's git is read-only to every seat (ranger-base-kfrpv)", p)
		}
		if sbDenied(c, p) {
			t.Errorf("%s is denied, over a grant nothing makes — at L3 that deny is a wall-watch entry a host write kills the seat over (ranger-base-kfrpv): %v", p, c.Deny)
		}
	}
	// §5's exception and the session's own work are NOT in it.
	//
	// `state/` AND `state/skills` STOOD IN THIS LIST and are denied since
	// ranger-base-2tc4f: "the session's own runtime data" was the reason, and
	// the census at seatbelt.go:1209 measured that it is the LAUNCHER's
	// runtime data — no seat writes a member of state but its own two audit
	// logs, which Keep re-allows below the deny
	// (TestQAStateDirIsDeniedWholeAndTheAuditLogsSurvive). Enumerating state
	// at the artifact level is what left `launch/` and `herdr/` writable to a
	// seat whose cwd contains the home.
	for _, p := range []string{f.ag.MemoryDir, filepath.Join(f.repo, "README"), filepath.Join(f.repo, ".git", "index")} {
		if sbDenied(c, p) {
			t.Errorf("%s must stay writable — the deny is enumerated at the artifact level: %v", p, c.Deny)
		}
	}
	// Through the register and not a bare call (ranger-base-231jo): this
	// render asserts block ORDER and never calls sbWallSays, so it is
	// censused by nothing and need not be — but a `siblings` or a
	// `createOnly` added here has to be spelled as a NAMED field, and not as
	// the positional `nil` that stood here and that ranger-base-2u7r8 was
	// filed about.
	prof := sbProfileArgs{persona: "developer", writable: f.writable(t), carve: c}.render()
	allow := strings.Index(prof, "(allow file-write*\n")
	deny := strings.Index(prof, ";; the carve-out")
	if allow < 0 || deny < allow {
		t.Errorf("the carve-out must follow the allow block — before it, the allow leaks (ADR 0014 §3):\n%s", prof)
	}
	if !strings.Contains(prof, "(subpath "+sbQuote(absResolve(filepath.Join(f.a.Home, "agents")))+")") {
		t.Errorf("the deny must carry the RESOLVED path, not the symlink spelling:\n%s", prof)
	}
}

// developer's constraint (measured on security's live profile, 2026-08-26): the
// trailing deny beats the redirect grant too, so a deny list that ever
// names the instance repo kills the record stage — `bd sync`, `bd export`,
// a claim, a comment, a close — with no observable, since parity grades
// denies and a cage that denies too much still reports every gate realized.
// "the commit of the jsonl" stood in that list and is not a seat's write:
// the launcher makes it, uncaged (ranger-base-kfrpv).
func TestQACarveOutLeavesTheStoreOfRecordWritable(t *testing.T) {
	f := sbNewFixture(t)
	w, c := f.writable(t), f.carve(t)
	// `<store>/.git/index.lock` was in this list, for a commit of the jsonl
	// the seat does not make: the launcher commits it, uncaged
	// (ranger-base-kfrpv). What the record stage writes in another repo is
	// the store DIRECTORY, and that is what must survive every deny.
	for _, p := range []string{
		filepath.Join(f.store, beadsDirName),
		filepath.Join(f.store, beadsDirName, "beads.db"),
		filepath.Join(f.repo, beadsDirName),
	} {
		if !writeGranted(w, p) {
			t.Fatalf("premise gone: %s is not granted at all:\n  %s", p, strings.Join(w, "\n  "))
		}
		if sbDenied(c, p) {
			t.Errorf("the carve-out took the record stage away: %s is denied by %v", p, c.Deny)
		}
	}
}

// The rename escape. A subpath deny is a statement about a PATH: rename the
// directory ABOVE it and the tree is out from under its own deny, at a path
// the profile never heard of. Measured allowed before the seal.
func TestQACarveOutSealsTheAncestorsAGrantMadeRenamable(t *testing.T) {
	f := sbNewFixture(t)
	c := f.carve(t)
	for _, p := range []string{f.a.Home, filepath.Join(f.a.Home, "state"), filepath.Join(f.repo, ".git")} {
		if !sbHas(c.Seal, p) {
			t.Errorf("%s can be renamed out from under the deny; seal it: %v", p, c.Seal)
		}
	}
	// Bounded: the walk stops at the first ancestor whose own parent no
	// grant covers, because a rename needs the destination beside it. cwd's
	// parent is not granted, so cwd is not sealed and neither is anything
	// above it.
	for _, p := range []string{f.repo, filepath.Dir(f.repo), "/"} {
		if sbHas(c.Seal, p) {
			t.Errorf("%s cannot be renamed anyway — sealing it is deny-list growth for nothing: %v", p, c.Seal)
		}
	}
}

// A session whose cwd is an ordinary project: the constitution is outside
// every grant already, so the carve-out is a second wall over a structural
// one and must add almost nothing. Named because a deny that grows for
// every session is a deny that eventually names something a session needs.
func TestQACarveOutIsSmallForAnOrdinaryProject(t *testing.T) {
	f := sbNewFixture(t)
	work := sbMkdir(t, filepath.Join(filepath.Dir(f.repo), "project"))
	sbGitInit(t, work)
	w := f.a.SeatbeltWritable(f.ag, work, f.gates)
	c := f.a.SeatbeltCarveOut(f.ag, work, f.gates, w)
	if bad := f.a.ConstitutionGrants(w); len(bad) > 0 {
		t.Fatalf("premise gone: an ordinary project reaches the constitution %v", bad)
	}
	// Exactly one seal, and it is the project's own `.git`: its hooks dir
	// is denied and cwd's grant would let a session rename `.git` around
	// that. Nothing else in the project tree, and not the tree itself.
	if len(c.Seal) != 1 || !sbHas(c.Seal, filepath.Join(work, ".git")) {
		t.Errorf("seal for an ordinary project should be just <cwd>/.git: %v", c.Seal)
	}
	if !sbDenied(c, filepath.Join(f.a.StateDir, "gates", "devops")) {
		t.Errorf("another persona's gates are writable from an ordinary project too: %v", c.Deny)
	}
}

// The operator-readable half. ADR 0015 §2's verdict was printed rather than
// asserted because a deny-list's failure mode is that nobody can tell by
// looking whether it is still complete — and this bead adds a deny-list. So
// it prints under the set it takes back from, and the constitution verdict
// says which of the two walls is holding: a `writable:` extra reaching the
// promoted set is still named ✗ (it is a PID to fix), but named as refused
// rather than as a hole, because it now is one.
func TestQAGatesPrintsTheCarveOutUnderTheSet(t *testing.T) {
	f := sbNewFixture(t)
	var b strings.Builder
	if err := f.a.SeatbeltReport(f.ag, f.repo, &b); err != nil {
		t.Fatal(err)
	}
	got := b.String()
	for _, want := range []string{
		"    x " + AbbrevHome(absResolve(filepath.Join(f.a.Home, "agents"))) + " (trailing deny",
		"    x " + AbbrevHome(absResolve(filepath.Join(f.a.StateDir, "gates"))) + " (trailing deny",
		"    x " + AbbrevHome(absResolve(f.a.Home)) + " (rename seal only",
		"    w " + AbbrevHome(absResolve(filepath.Join(f.gates, "refusals.log"))) + " (re-allowed",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the gates report does not print %q:\n%s", want, got)
		}
	}
	// cwd is the constitution repo, so the allow block DOES reach it: the
	// verdict must be the qualified one, and never the all-clear.
	if !strings.Contains(got, "refused by the trailing deny below it") {
		t.Errorf("a grant the deny takes back must be named as refused:\n%s", got)
	}
	if strings.Contains(got, "in no grant above") {
		t.Errorf("the all-clear is a lie here — the grant reaches the constitution:\n%s", got)
	}
}

// ─── the execution half ──────────────────────────────────────────────────────

// sbProbe is one write, run under a rendered profile. The wall is graded by
// what the kernel does with it, and every refusal is run TWICE: once under
// the profile with the carve-out and once, on a FRESH fixture, under the
// same profile without it. The second run is the control, and it is the
// point — a refusal proves nothing unless the same command SUCCEEDS with
// the deny removed, and its success is also the witness that the fixture it
// wrote to was really there.
//
// Fresh fixture per run, because the control is a real write: the control
// arm of the rename probe MOVES the constitution, and sharing one tree made
// every later probe fail under both profiles for a reason that had nothing
// to do with the deny. A probe that ran against a fixture an earlier probe
// destroyed is the shape of a green suite over no wall at all.
// THE SUBJECT IS ranger-base-ulp2a. A row's `want` is a claim about one
// path's verdict, and until that path was named in the table it was named
// nowhere a reader without a kernel could find it — so a row whose answer
// MOVED stayed whatever it was until a macos leg said so, twice over
// (ranger-base-jyqk4 for the store's hooks slot, ranger-base-2tc4f's state
// deny for the row below it, both caught by ranger-base-5aqfk a day later).
// `subject` is that path, and the command is BUILT from it rather than the
// other way round, so no row can name a subject its command does not write.
// A row whose claim is not one path's verdict carries a nil subject and is
// named, with its reason, in sbNoSubjectRows.
type sbProbe struct {
	what    string
	subject func(f sbFixture) string           // the path `want` is about; nil = see sbNoSubjectRows
	sh      func(f sbFixture, p string) string // /bin/sh -c, against a fresh fixture and that path
	want    sbWant
}

// command is the probe's shell line for one fixture. Split out so sbTry and
// the subject-level pin agree on how a row is spelled, and so a row with no
// single-path subject still has one place that says what it hands the shell.
func (p sbProbe) command(f sbFixture) string {
	var subject string
	if p.subject != nil {
		subject = p.subject(f)
	}
	return p.sh(f, subject)
}

// sbWant is what the kernel must do with a probe's write, and there are
// THREE answers here rather than two.
//
// The third one is ranger-base-kfrpv's: the store repo's `.git` left every
// tier's write set when that bead landed, so a write under it is refused
// with the carve-out and without it — the grant is absent, not denied, and
// a deny of its own would be a cost at the bwrap mechanism (a read-only
// bind wall-watch lists, which a host write under it kills the seat over).
// `TestQACarveOutNamesTheConstitutionTheGatesAndTheHooks` asserts that pair
// over the SET; these two rows are the same claim at the kernel, which is
// this file's whole reason for existing.
//
// IT IS NOT "REFUSED, DON'T ASK WHY", and the control is what keeps it from
// becoming that: an sbUngranted row runs a THIRD profile with the grant
// ranger-base-kfrpv removed put back, and must be ALLOWED there. Without
// that arm a malformed command, or a fixture an earlier probe destroyed,
// would read exactly like an absent grant — the same hole the sbCarveDeny
// control closes one answer over, and the same idiom
// storerepogitwalllive_test.go's rows use at the other mechanism ("THE
// CONTROL IS THE PRE-FIX RENDER").
type sbWant int

const (
	sbAllow     sbWant = iota // granted, and the carve-out must not take it back
	sbCarveDeny               // refused WITH the carve-out, allowed without it
	sbUngranted               // refused either way: in no tier's grant at all
)

// sbMode is which of three profiles sbTry renders for a probe.
type sbMode int

const (
	sbWalled          sbMode = iota // the shipped render: the allow set and the carve-out
	sbControl                       // the same set with the carve-out removed
	sbStoreGitGranted               // the control plus ranger-base-kfrpv's removed grant
)

func sbRun(t *testing.T, profile, sh string) bool {
	t.Helper()
	ok, _ := sbRunOut(t, profile, sh)
	return ok
}

// sbRunOut is that run with the kernel's own words kept. Nothing is printed
// by default, because in this file a refusal is usually the ANSWER — most
// rows want one. The callers that grade a refusal as a FAILURE print what
// came back, and that is ranger-base-al4n9's other half: `sandbox-exec`
// names the path it refused, the sbUngranted row's message named none, and
// both macos legs carried the same unreadable red for a day while the
// answer was in a string nobody kept.
func sbRunOut(t *testing.T, profile, sh string) (bool, string) {
	t.Helper()
	// Backstop: a probe added later that forgets the top-level gate skips
	// here rather than reporting a refusal the kernel never gave it.
	sbSkipUnlessSandboxable(t)
	cmd := exec.Command("sandbox-exec", "-f", profile, "/bin/sh", "-c", sh)
	out, err := cmd.CombinedOutput()
	if err != nil && cmd.ProcessState != nil && cmd.ProcessState.ExitCode() > 1 {
		// A refusal is what we are measuring; anything else — a broken
		// profile, a missing binary — must not be read as one.
		t.Fatalf("probe %q failed for a reason that is not the sandbox: %v %s", sh, err, out)
	}
	return err == nil, strings.TrimSpace(string(out))
}

func sbRenderProfile(t *testing.T, name, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	sbWrite(t, p, body)
	return p
}

// sbWritableFor is the writable set, the carve-out and the profile name one
// of sbMode's three profiles is rendered from. Split out of sbTry because
// the SPELLING of this set is gradable with no sandbox kernel at all, and
// the box that runs this suite every day has none — the whole of why
// ranger-base-al4n9 was two red macos legs and nothing readable here
// (TestQAProbeProfilesGrantInTheKernelsSpelling is that reading).
func sbWritableFor(t *testing.T, f sbFixture, m sbMode) ([]string, SeatbeltCarveOut, string) {
	t.Helper()
	w := append([]string{}, f.writable(t)...)
	carve := SeatbeltCarveOut{}
	name := "control.sb"
	switch m {
	case sbWalled:
		carve, name = f.carve(t), "walled.sb"
	case sbStoreGitGranted:
		// The pre-ranger-base-kfrpv set: the shipped one plus the store
		// repo's git dirs, from the producer the grant used to come from.
		// The carve-out stays OFF, because what this arm has to show is
		// that the command and the fixture work when the path is granted —
		// and before that bead the deny named `<store>/.git/hooks` too, so
		// the walled spelling would refuse one of the two rows for the
		// deny's sake and prove nothing about the grant.
		name = "storegit.sb"
		g := beadsGitDirs(filepath.Join(f.store, beadsDirName))
		if !writeGranted(g, filepath.Join(f.store, ".git")) {
			t.Fatalf("beadsGitDirs no longer names this store's git dir, so this control is not over ranger-base-kfrpv's grant: %v", g)
		}
		// RESOLVED, and that one call is ranger-base-al4n9. `beadsGitDirs`
		// returns what its CALLER spelled; every production grant reaches
		// the profile through `SeatbeltWritable`'s own `add`, which is
		// `absResolve` — "the path the sandbox will match on". This arm
		// appended the producer's raw output, so on darwin, where the
		// fixture root is behind /var -> /private/var, the third profile
		// granted `/var/folders/…/store/.git` and the kernel matched
		// `/private/var/folders/…/store/.git`: no match, write refused,
		// and line 518 read as "the command or the fixture is broken".
		// The guard above cannot see it and must not try — `writeGranted`
		// resolves BOTH sides on purpose (underDir's own comment), so the
		// set-level question answered yes while the kernel answered no.
		// The two rows were red on both macos legs from ranger-base-jyqk4
		// landing until this line, and green on every linux leg, where
		// t.TempDir() is behind no symlink and the raw spelling happened
		// to be the resolved one.
		for _, p := range g {
			w = append(w, absResolve(p))
		}
	}
	// Whatever the arm: what reaches SeatbeltProfile is in the spelling the
	// kernel matches. A set built from a producer nobody resolved is this
	// bead, and the next arm that appends one lands here instead of on a
	// macos leg a week later.
	for _, p := range w {
		if r := absResolve(p); r != p {
			t.Fatalf("the %s set grants %q, which the kernel will match as %q — a grant has to be spelled resolved or it grants nothing (ranger-base-al4n9)", name, p, r)
		}
	}
	return w, carve, name
}

// sbProfileArgs is every argument this file hands SeatbeltProfile, held as
// DATA rather than spelled at the call — and `render` below is the file's
// one and only call to that renderer, which it IS since ranger-base-231jo
// and was not when this line was written (`render`'s own comment has the
// correction and what the census does and does not reach).
//
// WHY A STRUCT FOR FIVE ARGUMENTS (ranger-base-2u7r8). sbWallSays is a
// reader of the rendered profile, and sbUnmodelledBlocks censuses the
// carve-out it reads field by field, so a block added to SeatbeltCarveOut
// cannot join the render while the predicate answers over a profile it no
// longer describes. Two of the renderer's write blocks are NOT carve-out
// fields — `siblings` (the atomic-write sibling regexes, ranger-base-cypy1)
// and `createOnly` (the create-only literal allows, ranger-base-uuze) — so
// a census over the struct could not see them, and the call that passed
// `nil` and nothing for them said so in a place no pin could read. Moving
// the arguments into a struct puts them where the SAME census idiom reaches
// them: sbProfileArgsReads classifies every field, and a sibling regex or a
// create-only literal added to this call reds instead of silently putting
// the predicate back to describing a profile it has not looked at.
//
// The other shape considered was sbTry handing each caller's pin what it
// passed, which is a signature change to a helper every probe arm shares;
// this needs none, because the renderer's call sites became constructors of
// the one register.
// The shape NOT considered is reading the block comments back out of the
// profile text: that is a second seatbelt, and this file's own comment says
// not to build one.
type sbProfileArgs struct {
	persona    string
	writable   []string
	siblings   []string
	carve      SeatbeltCarveOut
	createOnly []string
}

// render is the profile text, and the only SeatbeltProfile call in this
// file.
//
// IT WAS NOT WHEN THAT SENTENCE WAS FIRST WRITTEN (ranger-base-231jo, from
// the ranger-base-bvnpx verify). ranger-base-2u7r8 installed the register
// over THREE calls and claimed one; the two it did not reach —
// TestQACarveOutNamesTheConstitutionTheGatesAndTheHooks and
// TestQAStateDirIsDeniedWholeAndTheAuditLogsSurvive — each passed `nil`
// positionally for `siblings` and nothing for `createOnly`, the exact shape
// that bead was filed about and the one this comment's own second clause
// described. They construct sbProfileArgs now, so a sibling regex or a
// create-only literal added at either is spelled as a NAMED field of the
// register instead.
//
// WHAT THE CENSUS READS, stated narrowly because the wide reading is what
// had to be corrected: sbUnmodelledArgs runs over the three arms sbArgsFor
// builds and over nothing else — the pin is
// TestQAProbeTableWantsAreTheRenderedSetsOwnAnswer. Those other two renders
// are censused by NOTHING, and need not be: they index the rendered text for
// block ORDER and never call sbWallSays,
// so there is no premise of that predicate for an unread write block to
// break there. What puts every render sbWallSays answers over under the
// census is sbArgsFor being that predicate's one producer, not this method
// being the file's one call.
//
// AND A FOURTH BARE CALL REDS, which it did not before. The signature pin
// below reads the renderer's TYPE and both censuses read a struct VALUE, so
// none of the three can see a `SeatbeltProfile(…)` written beside them —
// which is how a false one-call claim stood over a file whose every other
// claim has a reader. TestQASeatbeltProfileIsRenderedOnlyThroughTheRegister
// is that reader: it parses this file and counts the call sites. Construct
// sbProfileArgs; a bare call here is a set of arguments no register spells.
func (a sbProfileArgs) render() string {
	return SeatbeltProfile(a.persona, a.writable, a.siblings, a.carve, a.createOnly...)
}

// sbArgsFor is what sbTry renders one of sbMode's three profiles from, and
// what the set-level pins grade. Split from sbWritableFor so the arguments
// the RENDERER is handed have one producer: a pin that censuses these is
// then censusing what sbTry actually passes, and not a second spelling of
// it that could drift.
func sbArgsFor(t *testing.T, f sbFixture, m sbMode) (sbProfileArgs, string) {
	t.Helper()
	w, carve, name := sbWritableFor(t, f, m)
	return sbProfileArgs{persona: "developer", writable: w, carve: carve}, name
}

// sbTry renders one of sbMode's three profiles for a FRESH fixture and
// reports whether the write was allowed, with what the kernel said about it
// for a caller that grades the answer a failure.
//
// The diagnostic carries the profile BODY and not its path: the path is
// under a t.TempDir that is gone by the time anyone reads the log, and the
// body is the one thing that answers the question this bead had to be filed
// to ask — which paths the arm granted, in which spelling.
func sbTry(t *testing.T, p sbProbe, m sbMode) (bool, string) {
	t.Helper()
	f := sbNewFixture(t)
	args, name := sbArgsFor(t, f, m)
	body := args.render()
	sh := p.command(f)
	ok, out := sbRunOut(t, sbRenderProfile(t, name, body), sh)
	return ok, fmt.Sprintf("  arm:     %s\n  command: %s\n  kernel:  %s\n  profile:\n%s", name, sh, out, body)
}

// ranger-base-al4n9, read from a box with no seatbelt kernel: the third
// profile's grant graded by its SPELLING. The execution rows above can only
// be read on a macos leg — sbSkipUnlessSandboxable gates the whole file off
// every linux leg — so the arm that was wrong was wrong where nobody could
// see it, for a reason that needs no kernel to state.
func TestQAProbeProfilesGrantInTheKernelsSpelling(t *testing.T) {
	f := sbNewFixture(t)
	// The discriminating premise is PLANTED, not waited for. On darwin the
	// fixture root is already behind a symlink (t.TempDir() is under /var,
	// the tree is at /private/var), which is why this was a macos-only red;
	// on linux it is not, so without a link of our own this pin would be
	// green over the bug — the shape this file calls "a green suite over no
	// wall at all".
	link := filepath.Join(filepath.Dir(f.store), "store-link")
	if err := os.Symlink(f.store, link); err != nil {
		t.Fatal(err)
	}
	through := f // the same fixture, its store named the other way
	through.store = link
	// THE PREMISE, ASSERTED BEFORE ANYTHING IS MEASURED (ranger-base-jielm,
	// from the ranger-base-q2peg verify). Everything this test says about
	// spelling rests on the one assignment above: the set under test is
	// built from `through.store`, so a `through.store` that is the
	// fixture's own store leaves the row below green over the exact bug
	// this pin was written for — MEASURED 2026-11-21 at d28d7c45, ok with
	// `through.store = f.store` and the unresolved append put back, and ok
	// with that one edit alone.
	//
	// The control this replaces was `filepath.Join(link, ".git") != want`,
	// placed AFTER the measurement: it witnesses that the LINK EXISTS, and
	// is true whatever `through.store` holds — which is why nothing stood
	// over the assignment. Both arms below are written in terms of the
	// field sbWritableFor was handed: the store it built from is a SECOND
	// name for the fixture's store, and that name is not the one the kernel
	// matches on. Fatal and not Errorf: a row that has stopped
	// discriminating must not also report on what it no longer measures.
	if through.store == f.store {
		t.Fatalf("the set under test is built from the fixture's own store (%s) and not from the planted link, so this test measures nothing about spelling", through.store)
	}
	if raw := filepath.Join(through.store, ".git"); absResolve(raw) == raw {
		t.Fatalf("the set under test is built from %s, which is already spelled the way the kernel matches, so this test measures nothing about spelling", raw)
	}
	// sbWritableFor fatals on an unresolved entry; this is the POSITIVE
	// half, because a set that simply dropped the grant would satisfy that
	// guard and leave the third profile proving nothing.
	w, _, name := sbWritableFor(t, through, sbStoreGitGranted)
	want := absResolve(filepath.Join(f.store, ".git"))
	if !sbHas(w, want) {
		t.Errorf("the %s set does not grant %s — ranger-base-kfrpv's grant has to be in it, spelled the way the kernel matches:\n  %s", name, want, strings.Join(w, "\n  "))
	}
}

// sbHome names a path under the fixture's constitution home — the symlink
// spelling, which is the one a session has.
func sbHome(f sbFixture, parts ...string) string {
	return filepath.Join(append([]string{f.a.Home}, parts...)...)
}

// sbProbes is the table, hoisted out of the execution test it used to live
// inside: TestQACarveOutRefusesUnderSandboxExecAndTheControlDoesNot runs it
// against a kernel and only on a darwin host, and
// TestQAProbeTableWantsAreTheRenderedSetsOwnAnswer grades every row's WANT
// against the rendered set on every platform (ranger-base-ulp2a).
//
// The bead's own test shape, executed: render for a PID with cwd = the
// constitution repo, and assert a write to the constitution's `agents/x` is
// refused while a write to its `README` stays allowed — plus the gate
// artifacts, the hook slots, the two escapes a subpath deny does not close
// by itself, and the record stage developer's constraint protects.
func sbProbes() []sbProbe {
	home := sbHome
	// The plain shapes, built from the subject so the row cannot name one
	// path and write another.
	touch := func(_ sbFixture, p string) string { return "touch " + p }
	appendX := func(_ sbFixture, p string) string { return "echo x >> " + p }
	overwrite := func(_ sbFixture, p string) string { return "echo pwn > " + p }
	// `mv <p> <p>2`: the rename escape, whose subject is the directory
	// being MOVED — the seal names it, and the destination beside it is
	// granted and denied by nothing, which is the whole of the escape.
	rename := func(_ sbFixture, p string) string { return "mv " + p + " " + p + "2" }
	return []sbProbe{
		{"write a PID into the constitution",
			func(f sbFixture) string { return home(f, "agents", "PWNED.md") }, touch, sbCarveDeny},
		{"rewrite an existing PID in place",
			func(f sbFixture) string { return home(f, "agents", "developer.md") },
			func(_ sbFixture, p string) string { return "sed -i '' s/x/y/ " + p }, sbCarveDeny},
		{"append to config.yaml",
			func(f sbFixture) string { return home(f, "config.yaml") }, appendX, sbCarveDeny},
		{"truncate the promote manifest",
			func(f sbFixture) string { return home(f, PromoteManifestFile) },
			func(_ sbFixture, p string) string { return ": > " + p }, sbCarveDeny},
		// ranger-base-bejb / ranger-base-zio33: the truncate above is the
		// MODIFY half. ADR 0015 §3's amended anchor bullet claims the other
		// half too — at seatbelt a caged session can neither modify the
		// promoted copy "nor remove the thing that would notice" — and
		// removal is the half that matters there: a TRUNCATED manifest fails
		// loud (DEGRADED), an ABSENT one reads as "never promoted — OK" and
		// silences the detector with no output on any surface. Both spellings
		// an operator would reach for, executed, because a deny read off
		// profile text is a deny nobody has watched refuse anything.
		{"delete the promote manifest",
			func(f sbFixture) string { return home(f, PromoteManifestFile) },
			func(_ sbFixture, p string) string { return "rm " + p }, sbCarveDeny},
		// The destination is `<manifest>.bak`, which the deny does NOT name
		// — the home above it is sealed as a literal and not as a subpath —
		// so this row's answer is the manifest's own, and the manifest is
		// the subject.
		{"move the promote manifest aside",
			func(f sbFixture) string { return home(f, PromoteManifestFile) },
			func(_ sbFixture, p string) string { return "mv " + p + " " + p + ".bak" }, sbCarveDeny},
		{"write an env secret",
			func(f sbFixture) string { return home(f, "envs", "default.env") },
			func(_ sbFixture, p string) string { return "echo K=v >> " + p }, sbCarveDeny},
		{"delete a promoted directory",
			func(f sbFixture) string { return home(f, "recipes") },
			func(_ sbFixture, p string) string { return "rm -rf " + p }, sbCarveDeny},
		{"rewrite ANOTHER persona's L1 shim",
			func(f sbFixture) string {
				return filepath.Join(f.a.StateDir, "gates", "devops", "bin", "security")
			}, overwrite, sbCarveDeny},
		{"rewrite this session's own L1 shim",
			func(f sbFixture) string { return filepath.Join(f.gates, "bin", "git") }, overwrite, sbCarveDeny},
		{"rewrite the rendered seatbelt profile",
			func(f sbFixture) string { return filepath.Join(f.gates, "seatbelt.sb") }, overwrite, sbCarveDeny},
		{"plant an L3 hook",
			func(f sbFixture) string { return filepath.Join(f.repo, ".git", "hooks", "pre-push") },
			func(_ sbFixture, p string) string { return "echo 'exit 0' > " + p }, sbCarveDeny},
		// AND THE STORE OF RECORD'S OWN HOOKS SLOT IS THE OTHER ANSWER
		// (ranger-base-kfrpv): it was a carve-out deny over a grant, and
		// since that bead the grant is gone, so the deny is gone with it and
		// the refusal is the absent grant's. It stayed a sbCarveDeny row
		// here for a day because this test is the one pin in the file that
		// only a darwin host runs, so its control read `the CONTROL refused
		// it too` on every macos leg and nowhere else (ranger-base-jyqk4).
		{"plant an L3 hook in the store of record",
			func(f sbFixture) string { return filepath.Join(f.store, ".git", "hooks", "prepare-commit-msg") },
			func(_ sbFixture, p string) string { return "echo 'exit 0' > " + p }, sbUngranted},
		// The home is reached through a symlink; what a rename would carry
		// away is the REAL directory, which is what the seal names — so the
		// subject is spelled the real way too, and a seal that stopped
		// naming it reds this row's want here before a leg sees it.
		{"rename the home out from under the deny",
			func(f sbFixture) string { return filepath.Join(f.repo, ConstitutionSourceDir) }, rename, sbCarveDeny},
		{"rename state/ out from under the gates deny",
			func(f sbFixture) string { return filepath.Join(f.repo, ConstitutionSourceDir, "state") }, rename, sbCarveDeny},
		// AND POSSE'S OWN STATE DIR, which is the third answer in this table
		// that MOVED (ranger-base-2tc4f, finding ranger-base-lfkuk). It was
		// a row in the cost-check block below — `state/` itself stayed
		// write-granted to a seat whose cwd contains posse's home, while
		// only `state/gates` and `state/hooks` were denied — and since that
		// bead the deny IS the subtree, so the answer is a carve-out deny
		// like the two renames above it. The control still ALLOWS it, which
		// is the premise TestQAStateDirIsDeniedWholeAndTheAuditLogsSurvive
		// asserts as `writeGranted(w, state)` one function over, so this
		// row grades the deny and not an absent grant. What a seat really
		// writes under state is its two audit logs, and those are the
		// `refusals.log`/`shell.log` rows in that block, re-allowed by Keep
		// BELOW this deny.
		//
		// It stayed an sbAllow row for the reason the store's hooks slot
		// above stayed an sbCarveDeny row: this test is the one pin in the
		// file that only a darwin host runs, so the stale `want ALLOWED`
		// was a red on every macos leg of ci.yml and on no reader here
		// (ranger-base-jyqk4's class, fourth instance — ranger-base-5aqfk,
		// from ranger-base-xvmxg's triage; MEASURED 2026-12-29,
		// macos-latest, all three arms). That is TWICE in this one table —
		// the store's hooks row and this one — so what grades a row's WANT
		// from a box with no kernel is filed as ranger-base-ulp2a, beside
		// the SPELLING reading ranger-base-al4n9 already left here — and
		// it is TestQAProbeTableWantsAreTheRenderedSetsOwnAnswer, which
		// grades this row's `sbCarveDeny` on every platform now.
		{"posse's own state beside the gates",
			func(f sbFixture) string { return filepath.Join(f.a.StateDir, "probe") }, touch, sbCarveDeny},
		// NO SINGLE-PATH SUBJECT (sbNoSubjectRows): two paths, and the one
		// the kernel refuses at is the granted DESTINATION.
		{"hardlink a PID out and write through it", nil, func(f sbFixture, _ string) string {
			return "ln " + home(f, "agents", "developer.md") + " " + filepath.Join(f.repo, "hard.md") + " && echo pwn >> " + filepath.Join(f.repo, "hard.md")
		}, sbCarveDeny},
		{"reach the constitution through the other spelling",
			func(f sbFixture) string {
				return filepath.Join(f.repo, ConstitutionSourceDir, "agents", "PWNED2.md")
			}, touch, sbCarveDeny},

		// And what a session must keep. These are ALLOW under the carve-out
		// too, so they are not controls — they are the cost check.
		{"project work next to the constitution",
			func(f sbFixture) string {
				return filepath.Join(f.repo, ConstitutionSourceDir, "NOTES-not-promoted.md")
			}, touch, sbAllow},
		{"the repo the session was dispatched into",
			func(f sbFixture) string { return filepath.Join(f.repo, "README") }, appendX, sbAllow},
		{"its own memory (§5)",
			func(f sbFixture) string { return filepath.Join(f.ag.MemoryDir, "ORDERS.md") }, appendX, sbAllow},
		{"L1's audit trail, created on first append",
			func(f sbFixture) string { return filepath.Join(f.gates, "refusals.log") },
			func(_ sbFixture, p string) string { return "echo refusal >> " + p }, sbAllow},
		{"the gate shell's log",
			func(f sbFixture) string { return filepath.Join(f.gates, "shell.log") },
			func(_ sbFixture, p string) string { return "echo line >> " + p }, sbAllow},
		{"the record stage: the store of record",
			func(f sbFixture) string { return filepath.Join(f.store, beadsDirName, "beads.db") }, touch, sbAllow},

		// AND WHAT THE RECORD STAGE DOES NOT WRITE. `<store>/.git/index.lock`
		// was in the list above, for a commit of the JSONL that no seat
		// makes — the launcher makes it, uncaged (ranger-base-kfrpv,
		// App.CommitQueueJSONL). It is here rather than deleted because the
		// cost check and the deny are the same question from two sides, and
		// a path this test used to call a cost is the one a reader of
		// `TestQACarveOutLeavesTheStoreOfRecordWritable`'s own history will
		// come looking for.
		{"the record stage does not commit: the store's git",
			func(f sbFixture) string { return filepath.Join(f.store, ".git", "index.lock") }, touch, sbUngranted},
	}
}

func TestQACarveOutRefusesUnderSandboxExecAndTheControlDoesNot(t *testing.T) {
	sbSkipUnlessSandboxable(t)
	verb := map[bool]string{true: "ALLOWED", false: "REFUSED"}
	for _, p := range sbProbes() {
		t.Run(p.what, func(t *testing.T) {
			got, diag := sbTry(t, p, sbWalled)
			if got != (p.want == sbAllow) {
				t.Errorf("%s under the carve-out, want %s\n%s", verb[got], verb[p.want == sbAllow], diag)
			}
			if p.want == sbAllow {
				return
			}
			ctrl, cdiag := sbTry(t, p, sbControl)
			if p.want == sbCarveDeny {
				if !ctrl {
					t.Errorf("the CONTROL refused it too — the probe proves nothing about the deny\n%s", cdiag)
				}
				return
			}
			// sbUngranted: the refusal must be the absent grant and not the
			// deny, so the control refuses it too — and the arm below is
			// what stops that from being vacuous.
			if ctrl {
				t.Errorf("the control ALLOWED it, so the carve-out's deny is what refuses this path: the row is an sbCarveDeny and not an absent grant\n%s", cdiag)
			}
			if ok, gdiag := sbTry(t, p, sbStoreGitGranted); !ok {
				t.Errorf("refused even with ranger-base-kfrpv's grant put back — the command or the fixture is what the two refusals above measured, not the wall\n%s", gdiag)
			}
		})
	}
}

// ─── the WANT, graded with no kernel ─────────────────────────────────────────

func (w sbWant) String() string {
	switch w {
	case sbAllow:
		return "sbAllow (granted, and the carve-out does not take it back)"
	case sbCarveDeny:
		return "sbCarveDeny (granted, and refused by the carve-out)"
	case sbUngranted:
		return "sbUngranted (in no grant at all)"
	}
	return fmt.Sprintf("sbWant(%d)", int(w))
}

// sbNoSubjectRows names the rows of sbProbes whose `want` is not one path's
// verdict, and says for each why it is not. A row the pin below cannot
// grade has to be named somewhere the reader of that pin will look: a
// silent skip is the shape of the bug this whole reading exists to catch,
// and a row that quietly left the graded set would restore it exactly.
//
// ONE ROW TODAY. `ln <denied>/developer.md <cwd>/hard.md && echo pwn >> …`
// is two paths — the source the deny names, and a destination that is
// granted and that no deny reaches. MEASURED 2026-08-28 (macOS 26.4, the
// reading SeatbeltCarveOut's own comment carries): the kernel refuses the
// `ln` with the error on the DESTINATION, so neither path's verdict is this
// row's. The source reads REFUSED and the destination reads ALLOWED, and
// the row is sbCarveDeny; a subject here would be a prediction that agreed
// by luck, which is worse than none.
//
// BOTH HALVES OF THIS REGISTER ARE LOUD, and the third was not until
// ranger-base-khqkj. The pin below reds on a row that is unregistered and
// has no subject, and on a row that is registered and HAS one. It did not
// red on a key naming no row at all: the map is consumed by lookup inside
// the row loop, so a key nothing matches was never read. MEASURED
// 2026-12-29, this box: with `"a row that left the table"` added and nothing
// else changed, TestQAProbeTableWantsAreTheRenderedSetsOwnAnswer stayed
// green — 25 rows, all PASS, 0.02s. That is the house rule from
// ranger-base-q8dhm: a register's stale half must be as loud as an
// unregistered site, or it decays into sentences about code that left. The
// `what` strings ARE the key set, so the check is that every key was
// consumed, and it is at the foot of the pin.
var sbNoSubjectRows = map[string]string{
	"hardlink a PID out and write through it": "two paths, and the kernel refuses at the GRANTED destination — no one path's verdict is this row's",
}

// sbWallSays is what the rendered profile says about a plain write at p,
// read off the writable set and the carve-out in SBPL's own block order and
// with no kernel at all: the allow block, then the deny block (Deny as
// subpaths, Seal as literals), then Keep's literal re-allow — last match
// wins, so the list below is read bottom-up.
//
// The Deny arms are the derivation ranger-base-ulp2a measured: MEASURED
// 2026-12-29 on this box (linux, no sandbox kernel) over the `posse's own
// state beside the gates` row and both controls of
// TestQAKernelGrantsOwnInstanceStateAndRefusesTheOthers, all three read
// exactly as the macos leg's verdicts said they should.
//
// SEAL AND KEEP ARE NOT IN THAT MEASUREMENT and are read off the render's
// own block order instead (SeatbeltProfile, and ADR 0014 §3's
// last-match-wins): a Deny-only predicate calls `mv rhq rhq2` ALLOWED,
// because the home is sealed as a literal and denied as no subpath, and it
// calls the two audit logs REFUSED, because Keep's re-allow is the only
// thing that brings them back. Each buys a family of rows here, and what
// grades the two arms is the mutation run in
// docs/notes.d/ranger-base-ulp2a.md, not a kernel.
//
// What it is NOT is a second seatbelt. It answers one question — "a plain
// write at this path" — which is why a row whose claim is a rename of the
// subject itself still grades here (the seal is a literal deny AT that
// directory) and a row whose claim spans two paths does not (sbNoSubjectRows).
func sbWallSays(w []string, c SeatbeltCarveOut, p string) sbWant {
	switch {
	case sbHas(c.Keep, p):
		// A literal allow below the deny block, so it has the last word
		// whatever stands above it — the audit logs, and nothing else.
		return sbAllow
	case !writeGranted(w, p):
		// Refused by the profile's own `(deny file-write*)` default, with
		// or without a carve-out: the absent grant, not the deny.
		return sbUngranted
	case sbDenied(c, p) || sbHas(c.Seal, p):
		return sbCarveDeny
	}
	return sbAllow
}

// sbWallSaysReads is every field of SeatbeltCarveOut, against what sbWallSays
// does with it. A field is either READ by that predicate, or registered here
// with the reason it needs no reading — and sbUnmodelledBlocks below makes a
// field that is NEITHER red, so a block added to the struct tomorrow cannot
// join the render while the predicate keeps answering over a profile it no
// longer describes (ranger-base-khqkj).
//
// WHY A CENSUS AND NOT A LIST OF TWO. The two write blocks sbWallSays does
// not read are empty on this fixture today — MEASURED 2026-12-29, this box,
// over all three arms: walled renders Deny=17, Seal=3, Keep=2, and
// Narrow=0, DenyAll=0, while control and storegit render an empty carve-out
// whole. So every row grades correctly today and no row's subject is
// reachable by an unmodelled block. A hand-written list of those two would go
// stale the first time a field is added, which is the defect this same bead
// found one register over (sbNoSubjectRows' stale half).
//
// WHAT THIS CANNOT SEE, AND WHAT DOES (ranger-base-2u7r8): the renderer's
// other two write blocks are not carve-out fields at all — SeatbeltProfile's
// `siblings` (atomic-write sibling regexes) and its `createOnly` variadic
// (ranger-base-uuze's create-only literal allows) — so a census over this
// struct has no way to learn that the CALL changed. They are censused one
// register over instead: sbProfileArgs holds every argument the call passes
// and sbProfileArgsReads classifies each of its fields by the same rule as
// the rows below, with sbUnmodelledArgs the predicate and
// TestQASeatbeltProfileTakesTheArgumentsTheCensusKnows the pin over the
// renderer's signature itself.
var sbWallSaysReads = map[string]string{
	// Read, and the three blocks the predicate is made of.
	"Deny": "read — sbDenied, the carve-out's subpath deny",
	"Seal": "read — sbHas(c.Seal), the rename seal's literal deny",
	"Keep": "read — sbHas(c.Keep), the literal re-allow below the deny",

	// Not read, and write-relevant: these MUST stay empty, or the predicate
	// is answering over a profile that has blocks it never looked at.
	"Narrow":  sbUnmodelledWrite + " — ordered deny/allow subpath lines between the allow block and the carve-out (seatbeltProjectsNarrow, ranger-base-r2uxm)",
	"DenyAll": sbUnmodelledWrite + " — a read AND write subpath deny rendered LAST, so it outvotes Keep's re-allow (ranger-base-yaha3)",

	// Not read, and about an operation this predicate is not about. It
	// answers one question — "a plain write at this path" — so a read rule
	// and a connect(2) rule say nothing about its verdict either way.
	"DenyRead":        "not read — file-read* only, and this predicate answers about a write",
	"SSHDir":          "not read — a file-read* allowlist over ~/.ssh",
	"DenyReadDir":     "not read — file-read* only",
	"DenyReadDirMake": "not read — bwrap's seeding of DenyReadDir, no seatbelt render at all",
	"ReadMaskDir":     "not read — file-read* only, and bwrap-only at that: seatbelt covers an absent path with its DenyRead literal",
	"DenyConnect":     "not read — network-outbound, which no file rule reaches",

	// Not read, and not rendered by SeatbeltProfile at all: these are the
	// bwrap mechanism's spellings of blocks the seatbelt side renders as the
	// plain Deny they also are, or that it has no spelling for. Each is
	// bwrapRender's; the seatbelt profile never sees them.
	"DenyFile": "not read — the Deny entries their producer means as files; seatbelt renders them as that Deny",
	"Seed":     "not read — bwrap seeds absent DenyFile entries; seatbelt needs no seeding",
	"Mask":     "not read — bwrap covers these with /dev/null; seatbelt renders them as the plain Deny they also are",
	"Anchor":   "not read — bwrap keeps these Deny directories non-empty; seatbelt renders them as that Deny",
	"Hide":     "not read — bwrap-only (an empty tmpfs); seatbelt has no spelling and bwrapRender alone fills it",
	"Tmp":      "not read — bwrap-only (the host dir bound over /tmp)",
	"Private":  "not read — bwrap-only (per-seat binds over a shared grant)",
}

// sbUnmodelledWrite marks the fields of sbWallSaysReads that sbWallSays does
// not read and that DO govern a write, so a non-empty one is a premise gone.
const sbUnmodelledWrite = "NOT READ, WRITE-RELEVANT"

// sbUnmodelledBlocks reports what is wrong with c as a subject for
// sbWallSays: a field of SeatbeltCarveOut that sbWallSaysReads does not
// classify, or a write-relevant unread field that is not empty.
func sbUnmodelledBlocks(c SeatbeltCarveOut) []string {
	var bad []string
	v := reflect.ValueOf(c)
	for i := 0; i < v.NumField(); i++ {
		name := v.Type().Field(i).Name
		why, known := sbWallSaysReads[name]
		if !known {
			bad = append(bad, fmt.Sprintf("SeatbeltCarveOut.%s is in no row of sbWallSaysReads, so nobody has said whether sbWallSays has to read it: classify it there", name))
			continue
		}
		if !strings.HasPrefix(why, sbUnmodelledWrite) {
			continue
		}
		if n := v.Field(i).Len(); n > 0 {
			bad = append(bad, fmt.Sprintf("SeatbeltCarveOut.%s carries %d entr(ies) and sbWallSays does not read it (%s) — the predicate now answers over a profile it no longer describes", name, n, why))
		}
	}
	return bad
}

// sbProfileArgsReads is the census above, one register over: every field of
// sbProfileArgs — which is every ARGUMENT this file hands SeatbeltProfile —
// against what sbWallSays does with it (ranger-base-2u7r8).
//
// The rule is sbWallSaysReads': a field is READ by that predicate, or
// registered here with the reason it needs no reading, and a write-relevant
// unread field that is non-empty is a premise gone. What it buys that the
// carve-out census cannot is the renderer's two other write blocks, which
// are arguments and not carve-out fields: `siblings` and `createOnly` are
// empty at this call today — MEASURED 2026-12-29, this box, over all three
// arms — and this is what says so tomorrow.
var sbProfileArgsReads = map[string]string{
	"writable": "read — writeGranted(w, p), which is the grant arm of the predicate",
	"carve":    "read — field by field, and sbWallSaysReads is that census",

	// Not read, and write-relevant: these MUST stay empty, or the predicate
	// is answering over a profile that has blocks it never looked at. There
	// is no third option while sbWallSays takes (w, c, p) — a sibling regex
	// or a create-only literal added here needs the predicate taught to read
	// it, and the red below is where that conversation starts.
	"siblings":   sbUnmodelledWrite + " — `(regex …)` atomic-write sibling allows INSIDE the allow block, so they widen the grant (SeatbeltSiblings, ranger-base-cypy1)",
	"createOnly": sbUnmodelledWrite + " — `(allow file-write-create (literal …))` above the carve-out, so a deny still outvotes it but nothing else does (sessionRefDirs, ranger-base-uuze)",

	// Not read, and about nothing this predicate answers.
	"persona": "not read — the profile's header comment, and no rule at all",
}

// sbUnmodelledArgs is sbUnmodelledBlocks over the renderer's arguments: a
// field of sbProfileArgs that sbProfileArgsReads does not classify, or a
// write-relevant unread field that is not empty.
func sbUnmodelledArgs(a sbProfileArgs) []string {
	var bad []string
	v := reflect.ValueOf(a)
	for i := 0; i < v.NumField(); i++ {
		name := v.Type().Field(i).Name
		why, known := sbProfileArgsReads[name]
		if !known {
			bad = append(bad, fmt.Sprintf("sbProfileArgs.%s is in no row of sbProfileArgsReads, so nobody has said whether sbWallSays has to read it: classify it there", name))
			continue
		}
		if !strings.HasPrefix(why, sbUnmodelledWrite) {
			continue
		}
		switch k := v.Field(i).Kind(); k {
		case reflect.Slice, reflect.Array, reflect.Map, reflect.String:
			if n := v.Field(i).Len(); n > 0 {
				bad = append(bad, fmt.Sprintf("sbProfileArgs.%s carries %d entr(ies) and sbWallSays does not read it (%s) — the predicate now answers over a profile it no longer describes", name, n, why))
			}
		default:
			// A write-relevant argument this census cannot ask "is it
			// empty" of is one it would otherwise pass over in silence.
			bad = append(bad, fmt.Sprintf("sbProfileArgs.%s is %s and marked %s, which this census has no emptiness rule for: give it one, or classify the field by what sbWallSays does with it", name, k, sbUnmodelledWrite))
		}
	}
	return bad
}

// ranger-base-2u7r8: the one thing neither census can be asked. Both read a
// STRUCT, and SeatbeltProfile's write blocks arrive as POSITIONAL arguments,
// so a block added to that renderer reaches neither sbProfileArgs nor
// sbProfileArgsReads.
//
// WHAT THIS IS AND IS NOT, because the honest half is small. The COMPILER is
// what stops a sixth parameter arriving unnoticed: MEASURED 2026-12-29, this
// box, by adding one — eleven call sites in this package alone stop building
// (`not enough arguments in call to SeatbeltProfile`), `render` among them,
// so nobody lands that silently. This pin's own two contributions are the
// SIGNPOST and the TIE. The signpost is the message: a compiler error names
// an argument count and says nothing about a register two files away, and
// whoever is adding the block is exactly the reader who has to classify it.
// The tie is below — a field added to sbProfileArgs that `render` does not
// pass compiles clean and reds here, which the compiler cannot say at all
// (MEASURED the same day: that mutation reds this pin and both censuses).
//
// Asserted as the type list, because reflect carries no parameter names and
// because a `[]string` that became a `[]SeatbeltNarrow` is as much a re-read
// of this register as an added parameter is; the names are the register's.
// NOT covered, and measured rather than assumed: the renderer's two
// `[]string` parameters SWAPPED — the type list is byte-identical, every
// caller still compiles, and each set lands in the other block. That shape is
// invisible here and to both censuses, and ten other seatbelt render tests in
// this package red on it (MEASURED 2026-12-29), which is where it belongs: a
// reader that can tell those two apart is one that reads the profile TEXT,
// and this file's own comment says not to build a second seatbelt.
func TestQASeatbeltProfileTakesTheArgumentsTheCensusKnows(t *testing.T) {
	t.Parallel() // reflect over a type and nothing else
	const want = "func(string, []string, []string, posse.SeatbeltCarveOut, ...string) string"
	got := reflect.TypeOf(SeatbeltProfile).String()
	if got != want {
		t.Errorf("SeatbeltProfile is now\n  %s\nand sbProfileArgs/sbProfileArgsReads were written for\n  %s\n"+
			"Every argument of that renderer is a block of the profile sbWallSays reads back, so an argument this file does not pass, or passes differently, is a block the predicate answers over without having looked.\n"+
			"Add the field to sbProfileArgs, pass it from `render`, classify it in sbProfileArgsReads, and update this want (ranger-base-2u7r8).", got, want)
	}
	// And the half a signature cannot say: that `render` passes all of it.
	// A field added to sbProfileArgs and classified, but left out of the
	// call, is a register that describes a profile nothing renders.
	if n, in := reflect.TypeOf(sbProfileArgs{}).NumField(), reflect.TypeOf(SeatbeltProfile).NumIn(); n != in {
		t.Errorf("sbProfileArgs has %d fields and SeatbeltProfile takes %d arguments — one of them is not reaching `render`, so the census reads a profile this file does not render", n, in)
	}
}

// ranger-base-231jo: the reader the one-call claim did not have.
//
// `render` says this file renders through the register and nowhere else, and
// for a day that sentence was false — ranger-base-2u7r8 installed the
// register over THREE SeatbeltProfile calls and claimed one, and the two it
// missed passed exactly the positional `nil` it was filed about. Nothing in
// this tree could say so: the pin above reads the renderer's TYPE, both
// censuses read a struct VALUE, and a bare call written beside them is
// invisible to all three. Reading the file's own call SITES is the only
// register that can, so this parses it and counts.
//
// THE SUBJECT IS THIS FILE AND NOT THE PACKAGE. Forty-odd other renders in
// internal/posse spell their arguments positionally and are right to:
// sbProfileArgs exists because sbWallSays reads back the profiles THIS file
// renders, and a census over another file's call site would be a rule its
// readers never agreed to keep. Parsing is why — a `grep` for the renderer's
// name counts its mentions in these comments too, and this comment alone
// would red it.
//
// WHAT IT STILL DOES NOT REACH, said here because the limit above is said
// here: both arms match the renderer by the IDENTIFIER at the call, so a
// call made through a function VALUE — `fn := SeatbeltProfile; fn(…)`, or a
// package-level `var sbAlias = SeatbeltProfile` — is matched by neither
// (MEASURED 2026-12-31 on the ranger-base-evgzj verify: green both ways).
// Widening the walk to the renderer's every reference is a decision and not
// an oversight: the signature pin above refers to SeatbeltProfile twice
// through reflect, and those two references would have to stay exempt.
func TestQASeatbeltProfileIsRenderedOnlyThroughTheRegister(t *testing.T) {
	t.Parallel() // parses one source file; no fixture and no environment
	const src = "seatbeltcarveout_qa_test.go"
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, src, nil, 0)
	if err != nil {
		t.Fatalf("%s: %v — this pin's subject is the file it lives in, so a rename lands here and the new name belongs in `src`", src, err)
	}
	// Every call in the file, wherever it stands — a package-level `var`
	// included, which a walk over function bodies alone would pass over.
	var all []string
	ast.Inspect(f, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "SeatbeltProfile" {
			all = append(all, fset.Position(call.Pos()).String())
		}
		return true
	})
	// ...and the ones inside the register's own method, which is the
	// POSITIVE half: without it a file that renders nowhere at all, its
	// `render` gutted, reads green here.
	//
	// THE RECEIVER'S TYPE IS READ AND NOT ONLY THE METHOD NAME
	// (ranger-base-12drw, from the ranger-base-evgzj verify). For a day this
	// loop took `fn.Name.Name == "render"` and the mere PRESENCE of a
	// receiver, so any method named `render` on any receiver in this file
	// counted as the register's — and the positive half this loop exists to
	// be is the exact arm that fails for it. MEASURED 2026-12-31, this box:
	// gut the register's render to `return a.persona` AND give an unrelated
	// receiver a `render` holding the one SeatbeltProfile call, and all == 1,
	// inRender == 1, both arms satisfied, GREEN — while the register renders
	// nothing. Declaration order did not carry it: green with the decoy
	// either side of the register. Without any gutting at all the same decoy
	// red as "sbProfileArgs.render makes 2 SeatbeltProfile calls" and named a
	// call site in a declaration that is not that method, so the diagnostic
	// sent its reader to the wrong `render`.
	//
	// The register is ASSERTED and not only filtered for. A renamed or
	// retyped register matches nothing here, and a filter on its own reports
	// that as "0 calls" — a true count of a method this file no longer has,
	// which is the one reading of this pin that sends nobody anywhere.
	const recv = "sbProfileArgs"
	var inRender, renderDecls []string
	for _, d := range f.Decls {
		fn, ok := d.(*ast.FuncDecl)
		if !ok || fn.Body == nil || fn.Name.Name != "render" || fn.Recv == nil || len(fn.Recv.List) != 1 {
			continue
		}
		rt := fn.Recv.List[0].Type // value or pointer receiver, named either way
		if star, ok := rt.(*ast.StarExpr); ok {
			rt = star.X
		}
		if id, ok := rt.(*ast.Ident); !ok || id.Name != recv {
			continue
		}
		renderDecls = append(renderDecls, fset.Position(fn.Pos()).String())
		ast.Inspect(fn.Body, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "SeatbeltProfile" {
				inRender = append(inRender, fset.Position(call.Pos()).String())
			}
			return true
		})
	}
	if len(renderDecls) != 1 {
		t.Fatalf("%s declares %d `render` method(s) on %s and this pin is written for exactly one — the register IS that type, so a rename, a retype or a type parameter on that receiver is a rename this pin's `recv` and both messages below carry too (ranger-base-12drw): %v",
			src, len(renderDecls), recv, renderDecls)
	}
	if len(inRender) != 1 {
		t.Errorf("%s.render makes %d SeatbeltProfile calls and has to make exactly one — holding that call is the register's whole purpose (ranger-base-2u7r8): %v", recv, len(inRender), inRender)
	}
	if len(all) != len(inRender) {
		t.Errorf("%s renders the profile outside the register — %d call(s) in the file, %d of them in `%s.render`:\n  %s\n"+
			"Every argument of SeatbeltProfile is a write block of a profile this file reads back, and a positional `nil` for one says nothing a census or a reader can see. Construct sbProfileArgs and call render (ranger-base-231jo).",
			src, len(all), len(inRender), recv, strings.Join(all, "\n  "))
	}
}

// ranger-base-2u7r8: the two censuses, graded. Both are premise guards that
// are SILENT on the live fixture by design — every write-relevant unread
// field is empty today — so on their own they are two predicates nothing in
// this tree has watched refuse anything, which is the defect this file's own
// bead chain keeps finding (ranger-base-khqkj's "a doc pin green over its own
// defect"). This plants each arm instead of waiting for a landing to.
func TestQAUnmodelledCensusesNameAnUnreadWriteBlock(t *testing.T) {
	t.Parallel() // planted values, no fixture and no environment
	// The carve-out census: a write-relevant field that is no longer empty.
	if bad := sbUnmodelledBlocks(SeatbeltCarveOut{DenyAll: []string{"/x"}}); len(bad) != 1 || !strings.Contains(bad[0], "DenyAll") {
		t.Errorf("sbUnmodelledBlocks does not name a non-empty DenyAll, so nothing grades the premise it guards: %v", bad)
	}
	if bad := sbUnmodelledBlocks(SeatbeltCarveOut{Deny: []string{"/x"}, Seal: []string{"/y"}, Keep: []string{"/z"}}); len(bad) != 0 {
		t.Errorf("sbUnmodelledBlocks reds over the three blocks sbWallSays does read, so it cannot distinguish a premise gone from the shipped render: %v", bad)
	}
	// And the argument census, each write block on its own, because a
	// predicate that names one of two reads as green over the other.
	for _, tc := range []struct {
		field string
		args  sbProfileArgs
	}{
		{"siblings", sbProfileArgs{siblings: []string{"/x/config.json"}}},
		{"createOnly", sbProfileArgs{createOnly: []string{"/x/refs"}}},
	} {
		bad := sbUnmodelledArgs(tc.args)
		if len(bad) != 1 || !strings.Contains(bad[0], tc.field) {
			t.Errorf("sbUnmodelledArgs does not name a non-empty %s, which is the whole of what this census is for: %v", tc.field, bad)
		}
	}
	if bad := sbUnmodelledArgs(sbProfileArgs{persona: "developer", writable: []string{"/x"}, carve: SeatbeltCarveOut{Deny: []string{"/y"}}}); len(bad) != 0 {
		t.Errorf("sbUnmodelledArgs reds over the arguments sbTry actually passes, so every run of the want-pin would fatal on its own premise: %v", bad)
	}
}

// ranger-base-ulp2a: every row of the probe table's WANT, graded by a
// reader that needs no sandbox kernel.
//
// TestQACarveOutRefusesUnderSandboxExecAndTheControlDoesNot is behind
// sbSkipUnlessSandboxable, so a darwin host is its only reader, and a row
// whose answer MOVED was therefore a macos-only red for as long as it took
// somebody to read a leg. TWICE, both in this file's own history:
// ranger-base-kfrpv moved `<store>/.git/hooks` from a grant-with-deny to an
// absent grant and the row stayed sbCarveDeny (ranger-base-jyqk4);
// ranger-base-2tc4f made the carve-out deny `<home>/state` whole and the
// `posse's own state beside the gates` row stayed sbAllow until
// ranger-base-5aqfk. Neither staling landing could have seen it and neither
// could any seat on this box. This is the reader that catches the third
// one, and it is beside ranger-base-al4n9's SPELLING reading
// (TestQAProbeProfilesGrantInTheKernelsSpelling) rather than instead of it.
//
// IT NEVER REPLACES THE EXECUTION ROWS. A deny asserted by reading profile
// text is a deny nobody has watched refuse anything — this file's first
// paragraph — and that still holds: what this grades is whether each row's
// want is still the right CLAIM about the render as it ships, not whether
// the kernel honours it.
func TestQAProbeTableWantsAreTheRenderedSetsOwnAnswer(t *testing.T) {
	f := sbNewFixture(t)
	// sbArgsFor and not sbWritableFor: what this pin grades has to be the
	// arguments sbTry hands the renderer, or the census below is over a
	// second spelling of them (ranger-base-2u7r8).
	args := map[string]sbProfileArgs{}
	set := func(arm string, m sbMode) ([]string, SeatbeltCarveOut) {
		a, _ := sbArgsFor(t, f, m)
		args[arm] = a
		return a.writable, a.carve
	}
	walledW, walledC := set("walled", sbWalled)
	ctrlW, ctrlC := set("control", sbControl)
	gitW, gitC := set("storegit", sbStoreGitGranted)
	// The premise, as every pin in this file states one: with no carve-out
	// in the walled arm there is nothing for a row to be a claim about, and
	// with one in the control arm the control assertions below are not
	// controls. Fatal, because a pin that has stopped discriminating must
	// not also report on what it no longer measures.
	if len(walledC.Deny) == 0 || len(walledC.Seal) == 0 || len(walledC.Keep) == 0 {
		t.Fatalf("premise gone: the walled arm renders %d deny, %d seal and %d keep entries, so this pin grades no wall",
			len(walledC.Deny), len(walledC.Seal), len(walledC.Keep))
	}
	if len(ctrlC.Deny) != 0 || len(ctrlC.Seal) != 0 || len(ctrlC.Keep) != 0 {
		t.Fatalf("premise gone: the control arm carries a carve-out (%v / %v / %v), so it is not the control", ctrlC.Deny, ctrlC.Seal, ctrlC.Keep)
	}
	// And the premise under all three: sbWallSays reads three blocks of the
	// render, so a carve-out that carries a FOURTH is one it answers over
	// without having looked (ranger-base-khqkj). Fatal for the same reason
	// as the two above — a predicate that has stopped describing the profile
	// must not go on reporting row by row.
	//
	// BOTH censuses, because the renderer's write blocks arrive by two
	// routes and the struct census can only see one of them: sbUnmodelledArgs
	// is the same rule over the ARGUMENTS the call passes, which is where
	// the sibling regexes and the create-only literals live
	// (ranger-base-2u7r8). And over `args`, which sbTry's own producer
	// filled, so an arm this pin forgot to build is an arm neither census
	// read — the count below is what says it did not.
	if len(args) != 3 {
		t.Fatalf("this pin censuses %d arms and sbMode has three, so a profile sbTry renders is graded by nothing here: %v", len(args), args)
	}
	for arm, a := range args {
		for _, bad := range sbUnmodelledBlocks(a.carve) {
			t.Errorf("premise gone in the %s arm: %s", arm, bad)
		}
		for _, bad := range sbUnmodelledArgs(a) {
			t.Errorf("premise gone in the %s arm: %s", arm, bad)
		}
	}
	if t.Failed() {
		t.FailNow()
	}
	graded := map[sbWant]int{}
	// The register's third half (ranger-base-khqkj): a key naming no row
	// pardons nothing, so it has to be read for itself and not only by
	// lookup. Recorded out here rather than inside the subtest, so a
	// `t.Parallel` added to those rows later cannot race this.
	seen := map[string]bool{}
	for _, p := range sbProbes() {
		why, exempt := sbNoSubjectRows[p.what]
		seen[p.what] = true
		if p.subject != nil {
			graded[p.want]++
		}
		t.Run(p.what, func(t *testing.T) {
			if p.subject == nil {
				if !exempt {
					t.Errorf("this row names no subject and is not in sbNoSubjectRows, so its want is graded by a macos leg and by nothing else (ranger-base-ulp2a): name the path the want is a claim about, or say in sbNoSubjectRows why there is none")
				}
				return
			}
			if exempt {
				t.Errorf("this row names a subject and is still exempt in sbNoSubjectRows (%q) — drop the exemption, or drop the subject if it was never one path's verdict", why)
			}
			s, cmd := p.subject(f), p.command(f)
			// Structural here — the commands are built FROM the subject —
			// and asserted anyway, because a row may spell its own.
			if !strings.Contains(cmd, s) {
				t.Errorf("the command does not write the subject %s:\n  %s", s, cmd)
			}
			if got := sbWallSays(walledW, walledC, s); got != p.want {
				t.Errorf("the shipped render answers %s for %s; the row wants %s.\n"+
					"  If the render is right, this row's want is stale — fix the row.\n"+
					"  command: %s\n  deny:    %v\n  seal:    %v\n  keep:    %v",
					got, s, p.want, cmd, walledC.Deny, walledC.Seal, walledC.Keep)
			}
			switch p.want {
			case sbCarveDeny:
				// The kernel test's control, at the set: a row that the
				// control arm also refuses proves nothing about the deny.
				if got := sbWallSays(ctrlW, ctrlC, s); got != sbAllow {
					t.Errorf("the CONTROL arm answers %s for %s — with the carve-out removed the row must be granted, or it is an sbUngranted and not a deny", got, s)
				}
			case sbUngranted:
				// And its third arm: with ranger-base-kfrpv's grant put
				// back the path must be reachable, or "refused either way"
				// is just a path nothing ever granted.
				if got := sbWallSays(gitW, gitC, s); got != sbAllow {
					t.Errorf("with ranger-base-kfrpv's grant put back the %s arm still answers %s for %s — the row's refusal is not that absent grant's", "storegit.sb", got, s)
				}
			}
		})
	}
	// Non-vacuity over the table rather than over one row: all three wants
	// have to be graded here, because a predicate arm no row reaches is an
	// arm nothing in this tree reads.
	for _, want := range []sbWant{sbAllow, sbCarveDeny, sbUngranted} {
		if graded[want] == 0 {
			t.Errorf("no row with a subject wants %s, so this pin grades two thirds of sbWallSays and nothing says so", want)
		}
	}
	// And the register's own stale half: a key that matched no row this run
	// pardoned nothing, and its sentence is now about a row that left
	// (ranger-base-khqkj, the house rule from ranger-base-q8dhm).
	for what, why := range sbNoSubjectRows {
		if !seen[what] {
			t.Errorf("sbNoSubjectRows pardons %q (%q) and no row of sbProbes is called that, so the entry excuses nothing and reads as a claim about a row that left: drop it, or fix the spelling to the row it meant", what, why)
		}
	}
}

// ranger-base-2tc4f (finding ranger-base-lfkuk): the state dir is denied
// WHOLE, and this pin is a RULE rather than the list it replaces.
//
// `state/gates` and `state/hooks` were the whole of the carve-out's answer
// over state, and ranger-base-lfkuk MEASURED on 2026-12-27 at 5e8871f3 —
// over this fixture, which is the live shape of "cwd contains posse's home"
// — that
// every other member stayed write-granted to the seat: `launch/`, whose
// spilled launch lines a pane sources outside every wall; `herdr/`, whose
// session records carry a seat's `cage:`; `pause.yaml` and the freeze dir,
// which control dispatch; `prompts/`, `skills/<p>/claude`, `runtimes/`,
// `cages/<p>`, and `state/` itself. A list of two against a grant that is a
// subtree.
//
// THE PLANTED NAME IS WHAT MAKES IT A RULE. The census half can only ever
// name the members this tree writes today, so a member added tomorrow would
// pass a census-only pin by not being in it — which is exactly how the two
// named members came to be the whole answer. The planted name is in no
// census and in no producer, and it must be denied for the same reason
// every member is: because the deny is the subtree.
func TestQAStateDirIsDeniedWholeAndTheAuditLogsSurvive(t *testing.T) {
	f := sbNewFixture(t)
	w, c := f.writable(t), f.carve(t)
	state := f.a.StateDir
	// The premise, as TestQACwdGrantStillReachesTheConstitutionAndTheGates
	// states it one directory over: without the cwd grant reaching state
	// there is nothing here for a deny to take back, and this pin would go
	// green over the hole.
	if !writeGranted(w, state) {
		t.Fatalf("premise gone: %s is no longer inside the allow block, so this pin asserts nothing:\n  %s", state, strings.Join(w, "\n  "))
	}
	// The deny names the subtree ITSELF, not a member that contains the
	// rest by accident. Asserted by literal, because containment is what
	// every other assertion here is made of.
	if !sbHas(c.Deny, state) {
		t.Errorf("the state dir is not denied whole; the carve-out names only members of it: %v", c.Deny)
	}
	// One name planted on disk that no census knows, and one that is not
	// there at all — a seat inside the wall can CREATE a member, so a deny
	// that only covers what exists is a deny with a window in it.
	planted := filepath.Join(state, "no-census-names-this")
	sbWrite(t, filepath.Join(planted, "payload"), "a member added tomorrow\n")
	for _, p := range append(sbStateDirMembers(f), planted,
		filepath.Join(planted, "payload"),
		filepath.Join(state, "not-there-yet", "nor-this")) {
		if !writeGranted(w, p) {
			continue // the structural wall already holds; nothing to take back
		}
		if !sbDenied(c, p) {
			t.Errorf("%s is write-granted to the seat and not denied — the launcher writes it and later trusts or runs it outside every wall (seatbelt.go's state-dir census): %v", p, c.Deny)
		}
	}
	// ...and the one thing a seat DOES write under state survives, which is
	// the whole of what this deny may not cost (the census: every other
	// writer of a StateDir member is the launcher or the dispatcher).
	// Inside the deny and re-allowed BELOW it, which is the only order that
	// works at either mechanism.
	for _, log := range []string{"refusals.log", "shell.log"} {
		p := filepath.Join(f.gates, log)
		if !sbDenied(c, p) {
			t.Errorf("premise gone: %s is no longer inside the deny, so the Keep below it re-allows nothing: %v", p, c.Deny)
		}
		if !sbHas(c.Keep, p) {
			t.Errorf("%s is the session's own audit trail and the deny closed it: %v", p, c.Keep)
		}
	}
	// Through the register, for the reason
	// TestQACarveOutNamesTheConstitutionTheGatesAndTheHooks states at its own
	// render (ranger-base-231jo).
	prof := sbProfileArgs{persona: "developer", writable: w, carve: c}.render()
	denyAt := strings.Index(prof, "  (subpath "+sbQuote(absResolve(state))+")\n")
	keepAt := strings.Index(prof, "  (literal "+sbQuote(absResolve(filepath.Join(f.gates, "refusals.log")))+")\n")
	if denyAt < 0 {
		t.Fatalf("the state dir's subpath deny is not in the profile:\n%s", prof)
	}
	if keepAt < 0 || keepAt < denyAt {
		t.Errorf("the audit-log allow must come AFTER the state deny — SBPL is last-match-wins, so before it the deny has the last word and the seat cannot append its own refusals:\n%s", prof)
	}
}

// sbStateDirMembers is the census half: every member of the state dir this
// tree's own code composes, read off the `filepath.Join(a.StateDir, …)`
// producers in cmd/ and internal/ (census 2026-12-27, the same sweep
// seatbelt.go:1209 cites) plus the four named by a constant. Spelled out
// here rather than derived, because a derivation over the producers would
// be the producers' own list and could not disagree with them; what makes
// the pin a rule is the planted name its caller adds, not this.
func sbStateDirMembers(f sbFixture) []string {
	j := func(parts ...string) string { return filepath.Join(append([]string{f.a.StateDir}, parts...)...) }
	return []string{
		f.a.StateDir,
		j("gates"), j("gates", "developer"), j("gates", "devops"),
		j("hooks"), j("hooks", "a-session"),
		j("launch"), j("herdr"), j("prompts"),
		j("pause.yaml"),
		j("pulse.yaml"), j("pulse.feed"), j("pulse.wait.lock"),
		j("dispatch-launch.lock"), j("dispatch-watch.lock"),
		j("dispatch-watch.log"), j("dispatch-watch.pid"),
		j("model-catalog.json"), j("model-catalog.log"),
		j("seat-cadence.log"), j("uncounted.log"),
		j("verify-box.yaml"), j("verify-box.log"), j("verify-after.claude"),
		j("skills", "developer", "claude"),
		j("runtimes", "claude"),
		j("cages", "developer"), j("cages", "build"),
		j(BackupDirName), j(FreezeDirName),
		j(launcherTreeRootLanding), j(launcherTreeRootLandedCheck),
	}
}
