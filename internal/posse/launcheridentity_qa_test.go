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
