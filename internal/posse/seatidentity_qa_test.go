//go:build posse_arm3

package posse

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// QA pins for ranger-base-n4wt8 — a crew seat's commits carry the persona's
// own git identity, set in the seat env (operator ruling 2026-12-16, option
// (a)).
//
// WHY THESE PINS EXIST. The thing this closes is SILENT by construction: a
// seat whose four variables went missing commits perfectly happily, under
// the operator's global `user.name`/`user.email`, exactly as 869413b5 did —
// no error, no warning, and a `git log` a reader believes. So four of the
// five arms here are about an absence that nothing else would report:
//
//  1. the launch env carries the identity at all, valued at the persona
//     posse resolved (TestQACrewLaunchCommitsAsThePersona), with the wrong
//     arm named: a session with no PID is the operator's own shell and must
//     keep committing as the operator.
//  2. the names cross the container boundary UNCONDITIONALLY, which is what
//     the caged relaunch rests on — there `vars` is the env sets and carries
//     none of planLaunch's render (TestQAContainerRenderForwardsSeatIdentity).
//  3. git really commits under it, over a config that names an identity AND
//     forbids inventing one: the env must outrank every config scope and the
//     parenthesised name must be a legal ident
//     (TestQASeatIdentityOutranksEveryGitConfigScope). That arm is the
//     MEASUREMENT seatidentity.go cites, re-taken on whatever git is here.
//  4. the identity wall is spelled from the operator's config and not from
//     this render, so a seat behind it is walled exactly as it was before
//     (TestQASeatIdentityIsInvisibleToTheIdentityWall).
//  5. the decline can say no, and does not fire on anything the crew
//     actually ships (TestQASeatIdentityDeclinesANameItCannotRender).
//  6. SeatIdentityNames() really is the render's own keys, which is what
//     every reader that sheds or forwards "the identity" by name rests on
//     (TestQASeatIdentityNamesAreTheRendersOwnKeys, ranger-base-4ihqn).

// sidEnv indexes an assembled launch env by name.
func sidEnv(vars []EnvVar) map[string]string {
	env := map[string]string{}
	for _, v := range vars {
		env[v.Key] = v.Value
	}
	return env
}

// sidBackend is a launcher carrying one persona under the given name.
func sidBackend(t *testing.T, persona string) *HerdrBackend {
	t.Helper()
	b, _ := newTestBackend(t)
	write(t, filepath.Join(b.App.AgentsDir, persona+".md"),
		"---\nname: "+persona+"\ndescription: test\n---\nYou are "+persona+".\n")
	return b
}

// Arm 1. The four variables are there, they name the persona posse
// resolved, and a session with no PID gets none of them.
func TestQACrewLaunchCommitsAsThePersona(t *testing.T) {
	t.Parallel()
	b := sidBackend(t, "ranger")
	work := blRepo(t)

	p, err := b.planLaunch(NewSessionOpts{Name: "s1", Dir: work, Agent: "ranger", Crew: true, ByHand: true})
	if err != nil {
		t.Fatalf("crew launch: %v", err)
	}
	env := sidEnv(p.Vars)
	for _, want := range []struct{ key, value string }{
		{"GIT_AUTHOR_NAME", "ranger (posse)"},
		{"GIT_AUTHOR_EMAIL", "ranger@posse.invalid"},
		{"GIT_COMMITTER_NAME", "ranger (posse)"},
		{"GIT_COMMITTER_EMAIL", "ranger@posse.invalid"},
	} {
		if got := env[want.key]; got != want.value {
			t.Errorf("a crew seat's launch env must carry %s = %q, got %q — this seat commits as the operator (ranger-base-n4wt8)",
				want.key, want.value, got)
		}
	}

	// THE WRONG ARM. A launch with no PID is `posse new` with a bare command
	// and the operator's own shell: it must carry none of this, or the
	// operator's own commits start claiming to be a persona's.
	bare, err := b.planLaunch(NewSessionOpts{Name: "s2", Dir: work, Cmd: "sh", ByHand: true})
	if err != nil {
		t.Fatalf("persona-less launch: %v", err)
	}
	for _, n := range SeatIdentityNames() {
		if got, ok := sidEnv(bare.Vars)[n]; ok {
			t.Errorf("a session with no persona must carry no git identity at all: %s = %q", n, got)
		}
	}
}

// Arm 2. The container forwards `-e NAME` and takes the value from the
// pane's own environment, so what matters is that the NAMES are in
// CageEnvNames' fixed list — not that a particular launch's `vars` happened
// to carry them. The caged RELAUNCH passes the env sets alone, which is the
// board where a `vars`-only answer goes quiet.
func TestQAContainerRenderForwardsSeatIdentity(t *testing.T) {
	t.Parallel()
	a := cageApp(t)
	e, err := a.LoadEngine(a.ResolveEngine())
	if err != nil {
		t.Fatal(err)
	}
	ag := cageAgent(t, a, "")
	work := blRepo(t)

	// Named with no vars at all: the relaunch shape.
	for _, n := range SeatIdentityNames() {
		if !containsString(CageEnvNames(nil), n) {
			t.Errorf("%s must cross the boundary by name even when vars carry nothing — a caged relaunch passes the env SETS and nothing else: %v",
				n, CageEnvNames(nil))
		}
	}
	ms := a.CageMounts(ag, e, work, "s1")
	argv := e.RenderArgv(CageRender{Name: "posse-s1", Image: "img:tag", Workdir: work,
		Inner: []string{"sh", "-c", "exec claude"}, Mounts: ms, Env: CageEnvNames(nil)})
	for _, n := range SeatIdentityNames() {
		if !argvHas(argv, "-e", n) {
			t.Errorf("the rendered container argv does not forward %s:\n%q", n, argv)
		}
	}
	// By NAME and never by value: a render that spelled the identity onto
	// the typed line would put it in the pane's scrollback and in the
	// multiplexer's logs, which is the rule every other forwarded name here
	// is held to.
	for _, x := range argv {
		if strings.Contains(x, "@posse.invalid") || strings.Contains(x, " (posse)") {
			t.Errorf("the container argv carries the identity's VALUE, not just its name: %q", x)
		}
	}
}

// Arm 3, and the measurement seatidentity.go cites. The fixture repo's local
// config names an identity AND sets `user.useConfigOnly`, which exists to
// stop git inventing one — so a green run says three things at once: the env
// outranks every config scope, a parenthesised name is a legal git ident, and
// `useConfigOnly` does not stand in the way of an identity that was supplied.
//
// The wrong arm is the same commit with the variables taken away: it must
// come back as the FIXTURE's identity, or the arm above is green because git
// ignored the config rather than because it read the env.
func TestQASeatIdentityOutranksEveryGitConfigScope(t *testing.T) {
	t.Parallel()
	vars, why := SeatIdentityVars("ranger")
	if why != "" {
		t.Fatalf("the render declined a plain persona name: %s", why)
	}

	// gitTempDir and not t.TempDir(): this fixture runs a `git init`, and a
	// git dir under a plain TempDir is the class
	// TestQAEveryGitInitInThePosseTestsSitsOnATolerantRoot holds.
	repo := gitTempDir(t)
	// The box's own routes to an identity, cut out so this measures the
	// fixture and not the operator (qcEnv's rule, ranger-base-rstk). REMOVED
	// and not set empty: an empty `GIT_AUTHOR_NAME` is not an unset one —
	// git answers `fatal: empty ident name (for <>) not allowed` and the
	// control arm below dies instead of measuring anything.
	var env []string
	for _, kv := range os.Environ() {
		if strings.HasPrefix(kv, "GIT_AUTHOR_") || strings.HasPrefix(kv, "GIT_COMMITTER_") ||
			strings.HasPrefix(kv, "GIT_CONFIG") || strings.HasPrefix(kv, "EMAIL=") ||
			strings.HasPrefix(kv, "HOME=") || strings.HasPrefix(kv, "XDG_CONFIG_HOME=") {
			continue
		}
		env = append(env, kv)
	}
	// A HOME of its own, and the fixture's "global" gitconfig under it: with
	// HOME=repo this arm wrote a `gitconfig` file INTO the work tree it then
	// commits from, which is the shape ranger-base-xkf7z cost a seat
	// (guardFixtureHome).
	fixtureHome := guardFixtureHome(t)
	env = append(env, "GIT_CONFIG_SYSTEM=/dev/null", "HOME="+fixtureHome)
	global := filepath.Join(fixtureHome, "gitconfig")
	write(t, global, "[user]\n\tname = global operator\n\temail = global@example.invalid\n")
	env = append(env, "GIT_CONFIG_GLOBAL="+global)

	git := func(t *testing.T, extra []string, args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(append([]string{}, env...), extra...)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	git(t, nil, "init", "-q", "-b", "main", ".")
	// LOCAL scope, the narrowest git has below the command line, plus the
	// key that forbids invention: if the env is read, it is read over BOTH.
	git(t, nil, "config", "user.name", "local operator")
	git(t, nil, "config", "user.email", "local@example.invalid")
	git(t, nil, "config", "user.useConfigOnly", "true")
	write(t, filepath.Join(repo, "f"), "0\n")
	git(t, nil, "add", "--", "f")

	var seat []string
	for _, v := range vars {
		seat = append(seat, v.Key+"="+v.Value)
	}
	git(t, seat, "commit", "-q", "-m", "seat commit", "--", "f")
	if got := git(t, nil, "log", "-1", "--format=%an%x1f%ae%x1f%cn%x1f%ce"); got !=
		"ranger (posse)\x1franger@posse.invalid\x1franger (posse)\x1franger@posse.invalid" {
		t.Errorf("a commit made under the seat identity reads back %q — the env did not outrank the config, or git would not take the name", got)
	}
	// The default `git log` format prints the AUTHOR and nothing else, which
	// is why the author moves too and not the committer alone: this one line
	// is what every reader actually types.
	if got := git(t, nil, "log", "-1"); !strings.Contains(got, "Author: ranger (posse) <ranger@posse.invalid>") {
		t.Errorf("the seat commit is not legible as the persona's in a plain `git log`:\n%s", got)
	}

	// THE WRONG ARM: with the variables gone the same commit is the
	// fixture's, so the arm above measured the env and not the config.
	write(t, filepath.Join(repo, "f"), "1\n")
	git(t, nil, "add", "--", "f")
	git(t, nil, "commit", "-q", "-m", "operator commit", "--", "f")
	if got := git(t, nil, "log", "-1", "--format=%an%x1f%cn"); got != "local operator\x1flocal operator" {
		t.Errorf("CONTROL: with no seat identity in the env the commit must be the fixture's, got %q — this box is supplying an identity from somewhere this test does not control", got)
	}
}

// Arm 4. DeriveIdentityLiterals builds the identity wall from `git config
// --get-all user.email` and never from the environment, so a seat behind
// that wall is walled by the operator's own addresses exactly as it was
// before this render existed. If it ever read `git var` instead, a seat's
// wall would be spelled `<persona>@posse.invalid` — a literal nothing is
// trying to keep out of a commit — and the operator's address would be out
// of it.
//
// NOT PARALLEL, and it is the only arm here that is not: the derivation
// reads git through the package's own `git()` helper, which hands the child
// this PROCESS's environment, so the only way to put the seat identity where
// the derivation would see it is t.Setenv. The two fixtures in this package
// that are identity-sensitive (qcEnv, hsEnv) strip `GIT_AUTHOR_*` and
// `GIT_COMMITTER_*` out of os.Environ() before they run, so a parallel test
// cannot read this one's window.
func TestQASeatIdentityIsInvisibleToTheIdentityWall(t *testing.T) {
	vars, why := SeatIdentityVars("ranger")
	if why != "" {
		t.Fatalf("the render declined a plain persona name: %s", why)
	}
	repo := gitTempDir(t) // a `git init` fixture, as above
	for _, args := range [][]string{
		{"init", "-q", "-b", "main", "."},
		{"config", "user.name", "local operator"},
		{"config", "user.email", "local@example.invalid"},
	} {
		cmd := exec.Command("git", append([]string{"-C", repo}, args...)...)
		cmd.Env = append(os.Environ(), "GIT_CONFIG_SYSTEM=/dev/null")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	// In-process, so the environment this derivation sees is this test's.
	for _, v := range vars {
		t.Setenv(v.Key, v.Value)
	}
	lits, err := DeriveIdentityLiterals(repo)
	if err != nil {
		t.Fatalf("DeriveIdentityLiterals: %v", err)
	}
	var emails []string
	for _, l := range lits {
		if l.Class == "email" {
			emails = append(emails, l.Value)
		}
	}
	if !containsString(emails, "local@example.invalid") {
		t.Errorf("the identity wall lost the operator's configured address: %v", emails)
	}
	if containsString(emails, "ranger@posse.invalid") {
		t.Errorf("the identity wall is being spelled from the SEAT's identity, not the operator's config: %v", emails)
	}
}

// Arm 5. The decline, and the control that it is not firing on the crew.
//
// A PID's name is a file stem and nothing validates it past that, so a name
// carrying `<` or `>` is reachable — and those are the two bytes git refuses
// in an ident outright, which would make every commit in that persona's
// seats fail rather than carry a wrong name. The decline leaves the seat as
// every seat was before this landed and says so on the launch.
func TestQASeatIdentityDeclinesANameItCannotRender(t *testing.T) {
	t.Parallel()
	for _, bad := range []string{"two words", "a<b", "a>b", "a@b", ".hidden", "-lead", "quote'd", "semi;colon"} {
		if vars, why := SeatIdentityVars(bad); vars != nil || why == "" {
			t.Errorf("SeatIdentityVars(%q) rendered %v with reason %q — a name posse cannot put in an address must get no variables and a reason", bad, vars, why)
		}
	}
	// CONTROL: a plain persona name renders, so the refusals above are the
	// guard and not a function that declines everything. The control over
	// every PID this repo SHIPS is a tree read, so it lives in
	// internal/treepins, where ADR 0098's complement doors it the moment it
	// is written (TestQAEveryShippedPIDRendersASeatGitIdentity).
	if vars, why := SeatIdentityVars("ranger"); why != "" || len(vars) != SeatIdentityVarCount {
		t.Fatalf("CONTROL: a plain persona name renders nothing (%s) — the refusals above prove nothing", why)
	}

	// And the launch SAYS so rather than going quiet: the whole class this
	// guard protects against is an identity that silently is not there.
	b := sidBackend(t, "two words")
	var warn bytes.Buffer
	p, err := b.planLaunch(NewSessionOpts{Name: "s1", Dir: blRepo(t), Agent: "two words", Crew: true, ByHand: true, Warn: &warn})
	if err != nil {
		t.Fatalf("launch: %v", err)
	}
	for _, n := range SeatIdentityNames() {
		if got, ok := sidEnv(p.Vars)[n]; ok {
			t.Errorf("the declined persona's launch carries %s = %q anyway", n, got)
		}
	}
	if !strings.Contains(warn.String(), "DEGRADED") || !strings.Contains(warn.String(), "ranger-base-n4wt8") {
		t.Errorf("the launch said nothing about the identity it could not render:\n%s", warn.String())
	}
}

// Arm 6. SeatIdentityNames() is the render's own keys (ranger-base-4ihqn,
// from ranger-base-1na7y).
//
// Three readers shed or forward "the seat's identity" BY NAME with no
// persona in hand — globalScopeFixture (inletpingitglobal_qa_test.go) sheds
// them so a fixture's own user.email is reachable, CageEnvNames forwards
// them across the container boundary, and arms 1 and 5 above check an
// absence with them — and all three are only as complete as that list. It
// was a hand-written copy of the render until this arm landed, nothing
// compared the two, and the fixture's comment claimed the opposite in so
// many words: MEASURED 2026-12-26, a fifth variable added to the render with
// SeatIdentityVarCount and arm 5's own literal both updated as a real change
// would left the list at four and the whole filter green, so the fixture
// stopped shedding the fifth variable silently — ranger-base-1na7y's own
// failure, one variable along.
//
// What this holds now that Names() is derived: that the probe inside it
// still RENDERS (a probe that declined would return an empty list, shed
// nothing, forward nothing and report nothing), and that the list is the
// render's keys in the render's order rather than a copy that has fallen
// behind it again. SeatIdentityVarCount stays a literal so that half is a
// real comparison and not len() against itself.
func TestQASeatIdentityNamesAreTheRendersOwnKeys(t *testing.T) {
	t.Parallel()
	names := SeatIdentityNames()
	if len(names) != SeatIdentityVarCount {
		t.Fatalf("SeatIdentityNames() is %d names and a rendered identity is %d variables (%v) — every reader that sheds or forwards the identity by name is working from a list that is not the render",
			len(names), SeatIdentityVarCount, names)
	}

	// The render for a real persona, which is what those readers are about.
	// Equal as SEQUENCES: a set comparison would pass a list that had drifted
	// into some other order's names, and the order is the render's to choose.
	vars, why := SeatIdentityVars("ranger")
	if why != "" {
		t.Fatalf("the render declined a plain persona name (%s), so this arm compares nothing", why)
	}
	keys := make([]string, 0, len(vars))
	for _, v := range vars {
		keys = append(keys, v.Key)
	}
	if !slices.Equal(names, keys) {
		t.Errorf("SeatIdentityNames() = %v but the render's keys are %v — the list has fallen behind the render it claims to be (the hand-written copy ranger-base-4ihqn replaced)", names, keys)
	}

	// CONTROL. The comparison is over the render's keys and not over "every
	// name that touches a git identity": EMAIL is git's own backstop and
	// globalScopeFixture sheds it by APPENDING it to this list, which is only
	// correct while this list does not already carry it.
	if containsString(names, "EMAIL") {
		t.Errorf("SeatIdentityNames() carries EMAIL, which posse does not render: %v — globalScopeFixture appends that one itself", names)
	}
}
