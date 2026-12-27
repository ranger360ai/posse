//go:build posse_arm2

package posse

// ranger-base-7l0td: a dispatch pass that resumes into a live session
// delivers a PROMPT and no launch environment, and until this landed nothing
// said so.
//
// WHAT WENT WRONG. A seat committed under the operator's git identity three
// hours after ranger-base-n4wt8's seat-identity render was installed, and the
// pass's own output said that seat had been "launched" five minutes before
// the commit. It had not: the pass that printed that line RESUMED a session
// created six hours earlier, before the render existed at all. A session's
// environment is handed to the multiplexer once, at Mux.Create, and no later
// pass re-renders it — so a resumed seat keeps every launch-time decision of
// whatever posse created it, including the one that says whose commit this
// is.
//
// WHAT MADE IT INVISIBLE, twice over. The only thing that distinguished a
// resume from a create in a pass's output was the ABSENCE of the "creating
// session" line — an absence six hours and two thousand log lines above the
// line that was read — and the seat ledger's own vocabulary calls a prompt a
// `launch` (seatidle.go, SeatLaunch: "a bead was prompted into the seat"),
// which is where the 17:02 figure came from. Both readings of the defect
// that were filed before this went to the LAUNCH, because the launch is what
// the output named.
//
// WHAT IS PINNED. Three arms over the resume line itself — it fires on a
// resume, it does not fire on a create, and it declines honestly for a
// record that carries no instant — and one over the record: `env_at` is
// written at the create, round-trips, and is the field the line reads,
// which `launched` is not (RelaunchAgent bumps `launched` while leaving the
// env exactly as it was).
//
// NOT PINNED, and stated: posse cannot read a live pane's environment back,
// so nothing here asserts that a resumed session's env IS stale. The line
// says which launch the env is; "stale" would be a guess, and the install
// that does not reach a running `dispatch --watch` is a wider class than
// this render (noted on the bead).

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// envAtLiveSession brings a per-bead session for a-1 up and idle, with the
// bead in_progress and held by ranger, so `d` on it is the resume path
// (launchSession's `resolveErr == nil` arm) and not a create.
func envAtLiveSession(t *testing.T, b *HerdrBackend, fake, repo string) (string, RepoIssue) {
	t.Helper()
	session := SessionForBead("ranger", repo, "a-1")
	os.WriteFile(filepath.Join(fake, "agents.json"),
		[]byte(`[{"agent":"claude","agent_status":"idle","pane_id":"w1:p1","workspace_id":"w1"}]`), 0o644)
	mustCreate(t, b, NewSessionOpts{Name: session, Dir: repo, Agent: "ranger"})
	ws := fakeLoadWSFrom(t, fake)
	for i := range ws {
		ws[i].AgentStatus = "idle"
	}
	saveWSTo(t, fake, ws)
	os.WriteFile(filepath.Join(repo, "fake-show.json"),
		[]byte(`[{"id":"a-1","title":"resumed into a live session","status":"in_progress","assignee":"ranger"}]`), 0o644)
	return session, RepoIssue{BdIssue: BdIssue{ID: "a-1", Title: "resumed into a live session",
		Labels: []string{"go"}, Status: "in_progress", Assignee: "ranger"}, Dir: repo}
}

// Arm 1, the ask: the resume says it delivers no launch env, and names the
// instant the env it IS carrying was rendered.
func TestQAAResumedSessionSaysItDeliversNoLaunchEnv(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	writePersona(t, b.App, "ranger", "[go]")
	repo := t.TempDir()
	session, is := envAtLiveSession(t, b, fake, repo)

	// The instant the create recorded — what the line must name, read back
	// off the record rather than taken from the test's own clock, so the
	// assertion is about what posse WROTE.
	m, ok := b.readMeta(session)
	if !ok || m.EnvAt.IsZero() {
		t.Fatalf("the create recorded no env_at: ok=%v meta=%+v", ok, m)
	}
	stamp := m.EnvAt.Local().Format(time.RFC3339)

	d.Resume = true
	if _, err := d.LaunchBead(is); err != nil {
		t.Fatalf("resume into the idle session failed: %v", err)
	}
	out := dispatcherOut(d)
	if strings.Contains(out, "creating session "+session) {
		t.Fatalf("the fixture created a session instead of resuming one:\n%s", out)
	}
	for _, want := range []string{
		session + " is already up",
		"delivers a PROMPT and no launch env",
		"rendered " + stamp,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the resume line does not say %q:\n%s", want, out)
		}
	}
}

// Arm 2, the control: a pass that CREATES the session says nothing of the
// kind — it delivered the env, so the line would be false.
func TestQAACreatedSessionDoesNotSayItDeliversNoLaunchEnv(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	writePersona(t, b.App, "ranger", "[go]")
	repo := t.TempDir()
	os.WriteFile(filepath.Join(fake, "agents.json"),
		[]byte(`[{"agent":"claude","agent_status":"idle","pane_id":"w1:p1","workspace_id":"w1"}]`), 0o644)
	os.WriteFile(filepath.Join(repo, "fake-show.json"),
		[]byte(`[{"id":"a-1","title":"a bead with no session yet","status":"in_progress","assignee":"ranger"}]`), 0o644)
	is := RepoIssue{BdIssue: BdIssue{ID: "a-1", Title: "a bead with no session yet",
		Labels: []string{"go"}, Status: "in_progress", Assignee: "ranger"}, Dir: repo}

	d.Resume = true
	session, err := d.LaunchBead(is)
	if err != nil {
		t.Fatalf("create for a bead with no session failed: %v", err)
	}
	out := dispatcherOut(d)
	if !strings.Contains(out, "creating session "+session) {
		t.Fatalf("the fixture did not take the create arm:\n%s", out)
	}
	if strings.Contains(out, "delivers a PROMPT and no launch env") {
		t.Errorf("a create claimed it delivered no launch env:\n%s", out)
	}
	// And the create is what WRITES the instant the resume line reads.
	if m, ok := b.readMeta(session); !ok || m.EnvAt.IsZero() {
		t.Errorf("the create recorded no env_at: ok=%v meta=%+v", ok, m)
	}
}

// Arm 3, the decline: every session already up when this landed carries no
// `env_at` line. The half that matters — that this pass delivered no
// environment — is true either way, so the line still says it, and the
// instant it does not know is reported as unknown rather than as the zero
// time dressed up as a date.
func TestQAAResumeWithNoRecordedInstantDeclinesInsteadOfInventingOne(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	writePersona(t, b.App, "ranger", "[go]")
	repo := t.TempDir()
	session, is := envAtLiveSession(t, b, fake, repo)

	// A pre-ranger-base-7l0td record, made the way one really reads back:
	// the key is simply not in the file.
	m, ok := b.readMeta(session)
	if !ok {
		t.Fatalf("no record for %s", session)
	}
	m.EnvAt = time.Time{}
	if err := b.writeMeta(m); err != nil {
		t.Fatal(err)
	}
	if got := readLines(b.metaPath(session)); strings.Contains(strings.Join(got, "\n"), "env_at:") {
		t.Fatalf("writeMeta emitted env_at: for a zero stamp:\n%s", strings.Join(got, "\n"))
	}

	d.Resume = true
	if _, err := d.LaunchBead(is); err != nil {
		t.Fatalf("resume failed: %v", err)
	}
	out := dispatcherOut(d)
	if !strings.Contains(out, "delivers a PROMPT and no launch env") {
		t.Errorf("the prompt-only half went missing with the instant:\n%s", out)
	}
	if !strings.Contains(out, "the record does not carry") {
		t.Errorf("the missing instant was not reported as missing:\n%s", out)
	}
	// The zero time, however it is spelled, must not reach the line.
	for _, no := range []string{"0001-01-01", "1970-01-01", "rendered 0001"} {
		if strings.Contains(out, no) {
			t.Errorf("a zero stamp was rendered as a date (%q):\n%s", no, out)
		}
	}
}

// Arm 4, the field: the line reads `env_at` and not `launched`. They are the
// same instant on an ordinary create, which is exactly why a test that only
// created a session could not tell which one was being read — so this one
// sets them apart, in the direction a RelaunchAgent really moves them (the
// command re-typed into the surviving workspace, the env untouched).
func TestQAEnvAtIsTheFieldTheResumeLineReadsAndItRoundTrips(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	writePersona(t, b.App, "ranger", "[go]")
	repo := t.TempDir()
	session, _ := envAtLiveSession(t, b, fake, repo)

	env := time.Date(2026, 12, 26, 16, 2, 1, 0, time.UTC)
	relaunch := time.Date(2026, 12, 26, 22, 2, 7, 0, time.UTC)
	m, ok := b.readMeta(session)
	if !ok {
		t.Fatalf("no record for %s", session)
	}
	m.EnvAt, m.Launched = env, relaunch
	if err := b.writeMeta(m); err != nil {
		t.Fatal(err)
	}

	// Round trip: both keys, both values, off the bytes on disk.
	back, ok := b.readMeta(session)
	if !ok {
		t.Fatalf("record unreadable after write")
	}
	if !back.EnvAt.Equal(env) {
		t.Errorf("env_at read back %s, want %s", back.EnvAt.UTC(), env)
	}
	if !back.Launched.Equal(relaunch) {
		t.Errorf("launched read back %s, want %s", back.Launched.UTC(), relaunch)
	}

	got := d.envAtPhrase(session)
	if !strings.Contains(got, env.Local().Format(time.RFC3339)) {
		t.Errorf("envAtPhrase = %q, want the env_at instant %s", got, env.Local().Format(time.RFC3339))
	}
	if strings.Contains(got, relaunch.Local().Format(time.RFC3339)) {
		t.Errorf("envAtPhrase named `launched`, the instant a relaunch bumps without touching the env: %q", got)
	}
}
