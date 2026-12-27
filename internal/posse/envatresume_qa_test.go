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
// resume, it does not fire on a create, and it declines honestly, in BOTH of
// the two ways the phrase declines, for a record that carries no instant and
// for one this pass cannot read at all — and two over the record: `env_at` is
// written at the create, round-trips, and is the field the line reads, which
// `launched` is not (arm 4); and a real RelaunchAgent bumps `launched` and
// leaves `env_at` exactly where the create put it (arm 5).
//
// ARM 5 AND ARM 3'S SECOND DECLINE ARE ranger-base-c59mg, findings 1 to 3 of
// ranger-base-kk51b's verify of this close. Each was a surviving mutant: the
// unreadable-record arm of envAtPhrase could return the other decline's
// sentence OR render the zero time as a date with all four arms green, and
// RelaunchAgent could bump `env_at` beside `launched` — the write the field's
// docstring forbids — with all four arms green. MEASURED 2026-12-27 on this
// box at main ec6ec1df; all five plants (including both one-term narrowings
// of the `!ok || m.Unreadable` predicate) now red, and each reds the one arm
// that holds it.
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

	// THE SECOND DECLINE, which the docstring promised and nothing held
	// (ranger-base-c59mg, findings 1 and 2 of ranger-base-kk51b's verify).
	// envAtPhrase "declines TWICE rather than invent an instant" and only the
	// zero-stamp decline above was pinned, so BOTH mutants of the other arm
	// survived: returning the zero-stamp sentence from it, which is merely
	// the wrong words, and returning `rendered <the zero time>` — which is
	// the very defect the loop above exists to forbid, one branch over, so a
	// resume over a record this pass cannot read would print
	// `rendered 0001-01-01T…` as a date.
	//
	// OFF THE FUNCTION AND NOT THROUGH A RESUME, which is a reading and not a
	// shortcut (MEASURED 2026-12-27, both fixtures tried). The arm is
	// unreachable from LaunchBead: a workspace no meta CLAIMS is listed as
	// foreign (listSessions), and launchSession's foreign backstop refuses
	// the bead — `a-1 held by a foreign workspace … (no session meta)` — many
	// lines above the resume line. That holds for both halves of the
	// predicate, because both are a record that does not claim: with the file
	// removed readMeta answers ok=false, and with its `name:` line gone it
	// answers Unreadable, and listSessions withholds the name either way. So
	// what this reads is the function, the way arm 4 reads it, and the
	// unreachability is the reason rather than an omission.
	//
	// BOTH HALVES, because they are one return and two conditions. The file
	// removed is `!ok`; the file there with no readable `name:` line is
	// `m.Unreadable` — readMeta's own criterion, so every other key of the
	// create's record is left exactly where it put it. A predicate narrowed
	// to either term alone reds on the other.
	full := readLines(b.metaPath(session))
	var kept []string
	for _, l := range full {
		if !strings.HasPrefix(l, "name:") {
			kept = append(kept, l)
		}
	}
	if len(kept) != len(full)-1 {
		t.Fatalf("the record carries %d `name:` line(s), want 1 — this fixture takes it away to model bytes that carry no record:\n%s", len(full)-len(kept), strings.Join(full, "\n"))
	}
	for _, c := range []struct {
		what  string
		plant func()
	}{
		{"no record at all (readMeta answers ok=false)", func() {
			if err := os.Remove(b.metaPath(session)); err != nil {
				t.Fatal(err)
			}
		}},
		{"a file carrying no readable `name:` line (HerdrMeta.Unreadable)", func() {
			if err := os.WriteFile(b.metaPath(session), []byte(strings.Join(kept, "\n")+"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if m, ok := b.readMeta(session); !ok || !m.Unreadable {
				t.Fatalf("the fixture did not produce an unreadable record: ok=%v meta=%+v", ok, m)
			}
		}},
	} {
		c.plant()
		got := d.envAtPhrase(session)
		if !strings.Contains(got, "could not read off the record") {
			t.Errorf("over %s, envAtPhrase = %q, want the decline that says the record could not be READ", c.what, got)
		}
		if strings.Contains(got, "the record does not carry") {
			t.Errorf("over %s, envAtPhrase said the record carries no instant (%q) — that is the OTHER decline, and the two say different things: one pass could not read the record, the other read it and found no env_at", c.what, got)
		}
		// The zero time, however it is spelled, must not reach this decline
		// either — the loop above forbids it one branch over.
		for _, no := range []string{"0001-01-01", "1970-01-01", "rendered 0001"} {
			if strings.Contains(got, no) {
				t.Errorf("over %s, envAtPhrase rendered a zero stamp as a date (%q): %q", c.what, no, got)
			}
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

// Arm 5, the write the field's docstring FORBIDS, driven through a real
// producer (ranger-base-c59mg, finding 3 of ranger-base-kk51b's verify).
//
// `EnvAt` is "WRITTEN ONCE, at the create, and bumped by nothing, because a
// write that moved it would be a record claiming a session got an env it
// never got, which is the whole defect this field exists to make visible"
// (HerdrMeta.EnvAt, herdrback.go). Arm 4 above sets the two fields apart BY
// HAND through writeMeta and then asks which one the phrase reads — so it
// grades the reader and says nothing about any writer. Adding
// `m.EnvAt = time.Now()` beside RelaunchAgent's existing `m.Launched =
// time.Now()` left all four arms green, and the resume line then reports the
// relaunch as the environment's own instant: the 2026-12-26 defect again,
// with the number coming from the record instead of from the ledger.
//
// ONE CALL SITE AND NOT A CLASS. Census on ranger-base-c59mg: of the nine
// `writeMeta` call sites, seven are read-modify-write and preserve `EnvAt`
// without saying so, one is keepRecipe (relaunch.go), which BLANKS it on
// purpose — a recipe names no session, so there is no environment for it to
// be the age of — and the ninth is the create that writes it. RelaunchAgent
// is the only one that both re-types a persona line into a surviving
// workspace and moves a stamp, which is what makes it the site where the two
// questions come apart.
func TestQAARelaunchBumpsLaunchedAndLeavesTheEnvInstantAlone(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	writePersona(t, b.App, "ranger", "[go]")
	agentPerLaunch(t, fake)
	repo := t.TempDir()
	session, _ := envAtLiveSession(t, b, fake, repo)

	m, ok := b.readMeta(session)
	if !ok || m.EnvAt.IsZero() {
		t.Fatalf("the create recorded no env_at: ok=%v meta=%+v", ok, m)
	}
	env := m.EnvAt

	// The state RelaunchAgent is for: the workspace is alive, the launch is
	// past its grace, and the CLI is gone.
	stale := time.Now().Add(-time.Hour)
	m.Launched = stale
	if err := b.writeMeta(m); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(fake, "agents.json")); err != nil {
		t.Fatal(err)
	}

	if ok, err := b.RelaunchAgent(session, time.Second); err != nil || !ok {
		t.Fatalf("the premise: a session whose CLI died past its grace must re-type — ok=%v err=%v", ok, err)
	}

	back, ok := b.readMeta(session)
	if !ok {
		t.Fatalf("no record for %s after the relaunch", session)
	}
	// The relaunch happened, which is what makes the other assertion a
	// reading: a relaunch that wrote nothing at all would preserve `env_at`
	// too, and say nothing about whether this path leaves it alone.
	if !back.Launched.After(stale) {
		t.Fatalf("the relaunch did not bump `launched` (%s, still the backdated %s), so nothing here witnessed a write to this record at all", back.Launched.UTC(), stale.UTC())
	}
	if !back.EnvAt.Equal(env) {
		t.Errorf("the relaunch moved `env_at` from %s to %s. It re-types the persona's line into the SURVIVING workspace and renders no environment, so a record that moved this stamp claims the session got an env it never got — which is the defect the field exists to make visible (HerdrMeta.EnvAt: written once, at the create, and bumped by nothing)", env.UTC(), back.EnvAt.UTC())
	}
	// And the line still names the create's instant and not the relaunch's.
	if got := d0EnvAtPhrase(t, b, session); !strings.Contains(got, env.Local().Format(time.RFC3339)) {
		t.Errorf("after the relaunch the resume line reads %q, want the create's instant %s", got, env.Local().Format(time.RFC3339))
	}
}

// d0EnvAtPhrase: the resume line's phrase for a session, off a dispatcher
// built on this backend. A local helper because arm 5's subject is the
// BACKEND and it has no dispatcher of its own, and the phrase is what makes
// the record's stamp a reader-visible claim rather than a field.
func d0EnvAtPhrase(t *testing.T, b *HerdrBackend, session string) string {
	t.Helper()
	return newTestDispatcher(t, b).envAtPhrase(session)
}
