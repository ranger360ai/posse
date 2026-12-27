//go:build posse_arm3

package posse

import (
	"os/exec"
	"strings"
	"testing"
)

// QA pins for ranger-base-8cye8 — the landing's REPLAY does not commit as the
// operator (the second half of ranger-base-n4wt8's ruling, 2026-12-16).
//
// Next to the seat render's pins and in the same arm on purpose: the two
// identities share a domain, must never share an address, and answer the same
// question about the same commit. A reader who finds one finds the other.
//
// WHY A PIN AT ALL, and it is the seat render's reason one layer out: a
// replay that stopped carrying the committer commits perfectly happily, under
// whatever identity the launching process runs as, with no error and no
// warning — which is precisely how this bead was found, 80 seconds after a
// seat commit that had the render and reading back as the operator's.
//
//  1. the replay arm, end to end: a seat commit replayed onto a base that
//     moved comes back with the PERSONA as author and POSSE as committer
//     (TestQATheLandingReplayCommitsAsTheLauncher). That is the bead's own
//     ask — "a test on the replay arm that reads %cn of a replayed seat
//     commit" — and its control is the same commit read before the replay.
//  2. the launcher's address is one no persona can render, so the two
//     identities cannot collide however the crew is named later
//     (TestQALauncherAddressIsDisjointFromEverySeatIdentity).
//  3. the render REPLACES whatever the launching process already carried,
//     rather than shadowing it — the case where that matters is a persona
//     landing from its own seat, which carries the render of (1)'s subject
//     (TestQATheLauncherIdentityReplacesTheLaunchingProcesssOwn, added by the
//     verify ranger-base-v01dn, which measured the arm unwitnessed).
//  4. and ranger-base-am87g's half, the commits posse writes on its OWN
//     behalf: the renders behind them read against each other and against the
//     seat's, including the decline arm no call site shows
//     (TestQATheCommitsPosseWritesOnItsOwnBehalfRenderPosseAsAuthor).
//
// The second committing site on this arm — `rebase --continue`, which writes
// a replayed commit whose conflict the landing resolved — is pinned where the
// fixture that reaches it already lives (TestTwoFragmentBranchesLandBackToBack,
// arm 2, the indexed case).

// seatCommitIn is commitIn with a seat's own git identity supplied the way
// posse supplies it — the four variables on the child, over the fixture's
// config. Spelled here rather than taken from SeatIdentityVars so that a
// render that changed under this test would red it: the subject is what the
// REPLAY does to a committer, and a fixture that read the render would move
// with it.
func seatCommitIn(t *testing.T, dir, path, body, msg, name, email string) {
	t.Helper()
	write(t, dir+"/"+path, body)
	mustGit(t, dir, "add", "--", path)
	// Through exec and not through the package's own git(): that helper
	// hands the child THIS process's environment, and the identity has to be
	// this fixture's rather than the seat running `make test`.
	cmd := protocolCmd(exec.Command("git", "-C", dir, "commit", "-q", "-m", msg, "--", path))
	cmd.Env = gitSuppliedEnv(nil, []EnvVar{
		{"GIT_AUTHOR_NAME", name}, {"GIT_AUTHOR_EMAIL", email},
		{"GIT_COMMITTER_NAME", name}, {"GIT_COMMITTER_EMAIL", email},
	})
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("seat commit in %s: %v\n%s", dir, err, out)
	}
}

// Arm 1, and the bead's own ask. The fixture is the measured incident: a seat
// commits in its own worktree under the persona's identity, the base moves, and
// the landing replays the branch onto it.
func TestQATheLandingReplayCommitsAsTheLauncher(t *testing.T) {
	t.Parallel()
	a := wtApp(t)
	repo := wtRepo(t) // its config names the fixture's own identity, `t`
	tr, err := a.EnsureSessionTree(repo, "s-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	const (
		seatName  = "ranger (posse)"
		seatEmail = "ranger@posse.invalid"
	)
	seatCommitIn(t, tr.Path, "fix.txt", "the work\n", "s-1: the fix (ranger-base-8cye8)", seatName, seatEmail)

	// THE CONTROL, read before anything replays it: the seat's own commit
	// carries the persona for both fields. Without it a green run below is
	// payable by a fixture whose seat identity never took.
	if got := mustGit(t, tr.Path, "log", "-1", "--format=%an%x1f%ae%x1f%cn%x1f%ce"); got !=
		seatName+"\x1f"+seatEmail+"\x1f"+seatName+"\x1f"+seatEmail {
		t.Fatalf("fixture: the seat's own commit is %q, not the persona's for both fields — this test measures the replay and not the seat", got)
	}

	// The base moves, so the landing cannot fast-forward and must replay.
	commitIn(t, repo, "other.txt", "meanwhile\n", "main moved")

	o, err := MergeSessionWork(a, tr)
	if err != nil {
		t.Fatal(err)
	}
	if !o.Merged || !o.Rebased {
		t.Fatalf("fixture: the landing did not replay (%+v) — there is no replayed commit to read", o)
	}

	// main's tip IS the replayed commit: one commit on the branch, replayed
	// onto the base and fast-forwarded there.
	got := mustGit(t, repo, "log", "-1", "--format=%an%x1f%ae%x1f%cn%x1f%ce", "main")
	f := strings.Split(got, "\x1f")
	if len(f) != 4 {
		t.Fatalf("unreadable identity on the replayed commit: %q", got)
	}
	// The committer, which is this bead.
	if f[2] != "posse (launcher)" || f[3] != "posse+launcher@posse.invalid" {
		t.Errorf("the replayed commit's committer is %q <%s> — a replay commits as the launcher, never as whoever the launching process runs as (ranger-base-8cye8; before this it was the operator, MEASURED on posse 4ef08fab)",
			f[2], f[3])
	}
	// The author, which is ranger-base-n4wt8 and must survive the replay:
	// `git log`'s default one-liner prints this field and nothing else, so a
	// replay that moved it would make every landed seat commit illegible as
	// the persona's.
	if f[0] != seatName || f[1] != seatEmail {
		t.Errorf("the replay moved the AUTHOR to %q <%s>, want the persona's %q <%s> — git re-supplies it per replayed commit and nothing here may take it away (ranger-base-n4wt8)",
			f[0], f[1], seatName, seatEmail)
	}
	// And the one thing the whole chain exists to stop: the fixture's own
	// config identity — the operator's, on the real box — on a commit it did
	// not make. Read as a second assertion rather than left implicit, because
	// this is the sentence the ruling is written in.
	if cfg := mustGit(t, repo, "config", "user.name"); f[2] == cfg {
		t.Errorf("the replayed commit's committer is the repository's CONFIGURED identity (%q) — that is the operator's on the real box, and it is the field the 2026-12-16 ruling is about", cfg)
	}
	// The work is really there: an attribution pin that passed over a landing
	// that lost the commit would be worse than no pin.
	if subject := mustGit(t, repo, "log", "-1", "--format=%s", "main"); !strings.Contains(subject, "s-1: the fix") {
		t.Errorf("main's tip is not the replayed seat commit: %q", subject)
	}
}

// Arm 3 (ranger-base-am87g). The RENDERS for the commits posse writes on its
// own behalf, read against each other — the three behavioural pins live where
// the fixtures that reach each site already are
// (TestLandingRegeneratesAnUnindexedFragmentsIndex and
// TestKillCommitsThePersonaMemoryNothingElseWould in arm 2,
// TestQueueCommitLandsTheProjectionThroughARedirect in this one), and what
// none of them can see is the shape of the renders themselves: that the author
// pair really is the committer pair's own value with the keys rewritten, and
// that a persona name the seat render refuses falls back to POSSE and never to
// the launching process, which on this box is the operator.
func TestQATheCommitsPosseWritesOnItsOwnBehalfRenderPosseAsAuthor(t *testing.T) {
	t.Parallel()

	byKey := func(vars []EnvVar) map[string]string {
		m := map[string]string{}
		for _, v := range vars {
			if _, dup := m[v.Key]; dup {
				t.Errorf("%s is rendered twice — git takes the last, so a duplicate is a render nobody can read off the call site", v.Key)
			}
			m[v.Key] = v.Value
		}
		return m
	}

	// posse's own: four variables, one identity, and the author half derived
	// from the committer half rather than typed beside it.
	own := byKey(launcherIdentityVars())
	if len(own) != 4 {
		t.Fatalf("launcherIdentityVars renders %d variable(s), want the four git takes: %+v", len(own), own)
	}
	for _, pair := range [][2]string{{"GIT_AUTHOR_NAME", "GIT_COMMITTER_NAME"}, {"GIT_AUTHOR_EMAIL", "GIT_COMMITTER_EMAIL"}} {
		if own[pair[0]] == "" {
			t.Errorf("launcherIdentityVars renders no %s — a commit posse wrote the CONTENT of must say so in the field `git log` prints", pair[0])
		}
		if own[pair[0]] != own[pair[1]] {
			t.Errorf("%s is %q and %s is %q — posse's own commit is authored and committed by one identity", pair[0], own[pair[0]], pair[1], own[pair[1]])
		}
	}
	for _, v := range launcherCommitterVars() {
		if own[v.Key] != v.Value {
			t.Errorf("launcherIdentityVars renders %s as %q and launcherCommitterVars as %q — the two must be one identity, which is what deriving the author pair from the committer pair is for", v.Key, own[v.Key], v.Value)
		}
	}

	// A persona's own writing: the persona authors, posse commits. The same
	// pair a replayed seat commit carries, which is the point — one scheme,
	// read the same way whoever wrote the lines.
	seat, why := SeatIdentityVars("dev")
	if why != "" || len(seat) != SeatIdentityVarCount {
		t.Fatalf("fixture: the seat render declined a name it accepts (%q): %+v", why, seat)
	}
	wrote := byKey(personaAuthoredVars("dev"))
	if len(wrote) != 4 {
		t.Fatalf("personaAuthoredVars renders %d variable(s), want four: %+v", len(wrote), wrote)
	}
	for _, v := range seat {
		if !strings.HasPrefix(v.Key, "GIT_AUTHOR_") {
			continue
		}
		if wrote[v.Key] != v.Value {
			t.Errorf("personaAuthoredVars renders %s as %q and the seat render as %q — a persona's standing orders are authored by the persona, in the spelling every other commit of theirs carries", v.Key, wrote[v.Key], v.Value)
		}
	}
	for _, v := range launcherCommitterVars() {
		if wrote[v.Key] != v.Value {
			t.Errorf("personaAuthoredVars renders %s as %q, want posse's %q — the persona cannot make this commit (ranger-base-qxvh), so posse is the committer", v.Key, wrote[v.Key], v.Value)
		}
	}

	// THE DECLINE ARM, which is the one a reader cannot see from the call
	// site: a name the seat render refuses must still render POSSE for both
	// fields. An empty render leaves the author to whoever ran the kill — the
	// operator, on this box, on a persona's prose — which is the whole defect
	// and not a smaller version of it. Unreachable today (the whole crew
	// renders, which the shipped-PID pin holds) and that is exactly why it is
	// measured rather than reasoned about.
	const refused = "not an e-mail local part"
	if vars, why := SeatIdentityVars(refused); why == "" || len(vars) != 0 {
		t.Fatalf("fixture: the seat render accepted %q, so this arm is not the decline arm", refused)
	}
	declined := byKey(personaAuthoredVars(refused))
	if len(declined) != 4 {
		t.Fatalf("personaAuthoredVars declines to %d variable(s) for a name the seat render refuses — git then takes the launching process's identity for the missing half: %+v", len(declined), declined)
	}
	for k, v := range own {
		if declined[k] != v {
			t.Errorf("for a persona it cannot name, personaAuthoredVars renders %s as %q, want posse's own %q — posse claims what it knows (it made this commit) and never lets the field fall through", k, declined[k], v)
		}
	}
}

// Arm 2. The two identities share seatIdentityDomain, so nothing but the
// local part keeps them apart — and `posse+launcher` carries a byte that
// seatIdentityPersona refuses, which is why no PID name can ever render it.
// Held rather than trusted: a widened persona pattern, or a launcher address
// respelled without the `+`, would otherwise put a persona and the launcher at
// one address with nothing saying so.
func TestQALauncherAddressIsDisjointFromEverySeatIdentity(t *testing.T) {
	t.Parallel()
	launcher := launcherCommitterVars()
	if len(launcher) != 2 {
		t.Fatalf("the launcher identity is %d variables, want the committer pair alone: %+v", len(launcher), launcher)
	}
	var email string
	for _, v := range launcher {
		switch v.Key {
		case "GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL":
		default:
			t.Errorf("the launcher identity renders %s — the author half is inert on a replay (git re-supplies it) and rendering it would claim otherwise", v.Key)
		}
		if v.Key == "GIT_COMMITTER_EMAIL" {
			email = v.Value
		}
	}
	if !strings.HasSuffix(email, seatIdentityDomain) {
		t.Errorf("the launcher address %q is outside the reserved domain %q — RFC 2606 is what makes every address posse renders undeliverable", email, seatIdentityDomain)
	}
	local := strings.TrimSuffix(email, seatIdentityDomain)
	if seatIdentityPersona.MatchString(local) {
		t.Errorf("a persona named %q would render the launcher's own address %q — the local part must carry a byte the persona pattern refuses, which is what `+` is for",
			local, email)
	}
	// The other direction, over the names the crew actually has: no shipped
	// PID renders this address today either, which the pattern above already
	// implies and which is cheap to measure rather than infer.
	for _, persona := range []string{"ranger", "seat", "launcher", "posse", local} {
		vars, _ := SeatIdentityVars(persona)
		for _, v := range vars {
			if v.Key == "GIT_COMMITTER_EMAIL" && v.Value == email {
				t.Errorf("persona %q renders the launcher's address %q", persona, email)
			}
		}
	}
}

// Arm 3. THE SUPPLIED VARIABLE REPLACES THE LAUNCHING PROCESS'S OWN, which
// is the half of gitSuppliedEnv's comment that nothing drove (found by the
// verify ranger-base-v01dn). MEASURED 2026-12-27: its envPut replaced by a
// plain append left both arms above green and every landing pin in arm 2
// green too.
//
// The case the comment is written for is this instance's real one — a
// persona runs `posse worktrees --land` from its own seat, so the launching
// process's environment already carries GIT_COMMITTER_NAME from the n4wt8
// render, which is why `-c user.email` was rejected in the first place
// (seatidentity.go, THE ENVIRONMENT AND NOT `-c user.email`). The child must
// then carry ONE copy of that name and it must be the launcher's.
//
// MEASURED 2026-12-27, git 2.56.0 on this box: a child handed the name twice
// takes the LAST copy, because os/exec dedups cmd.Env keeping the last — so
// an append lands the same commit TODAY. That is a property of the Go
// runtime and not of this code, and it is the thing gitSuppliedEnv's own
// comment declines to rest an attribution on. Pinned over the list the
// helper returns, which is where that claim is made, rather than over a
// commit, which would be measuring os/exec.
//
// The PATH assertion is the behavioural half of internal/treepins'
// protocolchildpath census: that census reads gitSuppliedEnv as a derived
// env BINDER because its body calls protocolEnv, and a syntactic derivation
// cannot say the binding reached anything.
func TestQATheLauncherIdentityReplacesTheLaunchingProcesssOwn(t *testing.T) {
	t.Parallel()
	const seatName = "ranger (posse)"
	ambient := []string{
		"PATH=/nowhere",
		"GIT_COMMITTER_NAME=" + seatName,
		"GIT_COMMITTER_EMAIL=ranger@posse.invalid",
		"GIT_AUTHOR_NAME=" + seatName,
	}
	count, value := map[string]int{}, map[string]string{}
	for _, kv := range gitSuppliedEnv(ambient, launcherCommitterVars()) {
		k, v, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		count[k]++
		value[k] = v
	}

	for _, k := range []string{"GIT_COMMITTER_NAME", "GIT_COMMITTER_EMAIL", "PATH"} {
		if count[k] != 1 {
			t.Errorf("the child is handed %s %d time(s), want 1 — the launching process's own copy is shadowed and not replaced, and which copy a child reads is not something to rest a commit's attribution on (ranger-base-8cye8)",
				k, count[k])
		}
	}
	if value["GIT_COMMITTER_NAME"] != launcherIdentityName {
		t.Errorf("the committer name the child ends up with is %q, want the launcher's %q — the seat that happened to run the landing did not write these commits",
			value["GIT_COMMITTER_NAME"], launcherIdentityName)
	}
	if want := launcherIdentityLocal + seatIdentityDomain; value["GIT_COMMITTER_EMAIL"] != want {
		t.Errorf("the committer address the child ends up with is %q, want %q", value["GIT_COMMITTER_EMAIL"], want)
	}
	// What it must NOT do. gitAsLauncher supplies the committer pair and
	// nothing else, so a variable the caller did not name is left exactly as
	// the launching process had it — the author half is ranger-base-n4wt8's
	// field and a replay carries it through.
	if value["GIT_AUTHOR_NAME"] != seatName {
		t.Errorf("GIT_AUTHOR_NAME came back %q, want the seat's %q — gitSuppliedEnv supplies what it was handed and must leave the rest alone",
			value["GIT_AUTHOR_NAME"], seatName)
	}
	// And the gates-free PATH is really on it, which is what makes this
	// helper a binder rather than a clobber of one (ADR 0077 D3).
	if value["PATH"] == "/nowhere" {
		t.Error("gitSuppliedEnv handed the child the launching process's own PATH — it must go through protocolEnv, or a gated seat's shim answers posse's own git (ADR 0077 D3, ranger-base-c33j6's deadlock)")
	}
}
