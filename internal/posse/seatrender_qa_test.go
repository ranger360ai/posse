//go:build posse_arm2

package posse

// ranger-base-nmcu9: a seat records WHICH posse rendered its environment,
// and a create by a replaced binary says so.
//
// WHAT WAS ALREADY TRUE. `posse upgrade` renames the binary and a running
// `dispatch --watch` loop stays on its old inode, so every seat that loop
// creates afterwards is rendered by a posse that is no longer installed.
// G18 (watchimage.go, ranger-base-rrgnc) already says that about the LOOP,
// and it works — MEASURED 2026-12-27 over this instance's whole
// state/dispatch-watch.log: seven `+dispatch-image:` episodes, every one
// cleared by a loop restart.
//
// WHAT WAS NOT. G18's row clears the instant the loop restarts, while the
// seats that loop rendered are still up. The same seven episodes hold 15
// `creating session` lines, and after each restart nothing in the shop could
// still name those 15 seats: the record said WHEN the env was rendered
// (`env_at:`, ranger-base-7l0td) and never by WHAT.
//
// WHAT IS PINNED, six arms:
//
//  1. the create writes the renderer triple and it round-trips;
//  2. the resume line names the renderer, in the same breath as the instant;
//  3. a recorded renderer that is no longer the file at its own path is said
//     to be, and one that still is, is not;
//  4. a record carrying no renderer leaves the sentence whole — no dangling
//     "by", no claim either way;
//  5. a create whose own image has been replaced warns at the create, and
//     one whose image is current says nothing;
//  6. keepRecipe blanks the renderer with the instant, because a recipe has
//     no environment for either to describe.
//
// NOT PINNED, and stated: nothing here asserts a live seat's environment is
// stale. posse cannot read a pane's environment back. What is recorded is
// which posse handed one over, and what is compared is that posse's image
// against the path it came from — the same comparison G18 makes, one layer
// down.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// aRenderer is a renderer whose image is still the file at its path: a real
// file, stamped with its own identity.
//
// NOT EXECUTABLE, and nothing here execs it: the subject is a path's (dev,
// inode) and an exec bit would only buy this fixture the ETXTBSY window
// `assertNoExecBitOSWriteFile` exists to keep out of the tree.
func aRenderer(t *testing.T, version string) seatRender {
	t.Helper()
	exe := filepath.Join(t.TempDir(), "posse")
	if err := os.WriteFile(exe, []byte("the posse that rendered a seat\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	id := fileIdentity(exe)
	if id == "" {
		t.Skipf("this platform's stat carries no inode, so there is nothing to compare")
	}
	return seatRender{Version: version, Image: id, Exe: exe}
}

// Arm 1: the create records which posse rendered the env, and the three
// fields survive a round trip through the record on disk.
func TestQAACreateRecordsWhichPosseRenderedTheEnv(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	want := aRenderer(t, "0.5.3+deadbee")
	b.renderSelf = func() seatRender { return want }

	mustCreate(t, b, NewSessionOpts{Name: "s1", Dir: t.TempDir()})

	m, ok := b.readMeta("s1")
	if !ok {
		t.Fatal("no record for s1")
	}
	if m.EnvBy != want.Version || m.EnvImage != want.Image || m.EnvExe != want.Exe {
		t.Errorf("recorded renderer = %q/%q/%q, want %q/%q/%q",
			m.EnvBy, m.EnvImage, m.EnvExe, want.Version, want.Image, want.Exe)
	}
	// Off the bytes, not only the struct: the three keys have to be in the
	// file for a reader in another process — which is every reader of this
	// — to see them at all.
	got := strings.Join(readLines(b.metaPath("s1")), "\n")
	for _, key := range []string{"env_by: " + want.Version, "env_image: " + want.Image, "env_exe: " + want.Exe} {
		if !strings.Contains(got, key) {
			t.Errorf("the record does not carry %q:\n%s", key, got)
		}
	}
}

// Arm 2: the resume line names the renderer beside the instant. Both halves,
// because this is the line ranger-base-7l0td left naming only the instant,
// and the question a reader has is which posse.
func TestQAAResumeLineNamesWhichPosseRenderedTheEnv(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	writePersona(t, b.App, "ranger", "[go]")
	repo := t.TempDir()
	b.renderSelf = func() seatRender { return aRenderer(t, "0.5.3+abc1234") }
	session, is := envAtLiveSession(t, b, fake, repo)

	m, ok := b.readMeta(session)
	if !ok || m.EnvAt.IsZero() {
		t.Fatalf("the create recorded no env_at: ok=%v meta=%+v", ok, m)
	}

	d.Resume = true
	if _, err := d.LaunchBead(is); err != nil {
		t.Fatalf("resume into the idle session failed: %v", err)
	}
	out := dispatcherOut(d)
	for _, want := range []string{
		"delivers a PROMPT and no launch env",
		"rendered " + m.EnvAt.Local().Format(time.RFC3339),
		"by posse 0.5.3+abc1234",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("the resume line does not say %q:\n%s", want, out)
		}
	}
}

// Arm 3: the comparison itself, both ways. A renderer whose image is no
// longer the file at its path is SAID to be; one that still is, is not — and
// the second half is what stops the clause being a sentence that is always
// printed and therefore says nothing.
func TestQAAReplacedRendererIsNamedAndACurrentOneIsNot(t *testing.T) {
	t.Parallel()
	current := aRenderer(t, "0.5.3+current")

	if got := current.phrase(); !strings.Contains(got, "still the file at") {
		t.Errorf("a current renderer reads %q, want it said to be current", got)
	}
	if got := staleRenderWarning("s1", current); got != "" {
		t.Errorf("a current renderer warned at the create: %q", got)
	}

	// The install: the path now names a DIFFERENT image. Written as a
	// rename, which is what `posse upgrade` does (ADR 0092 D3.5) and the
	// whole reason a running process keeps the old inode.
	replaced := current
	next := filepath.Join(filepath.Dir(current.Exe), "posse.next")
	if err := os.WriteFile(next, []byte("the posse that replaced it\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, replaced.Exe); err != nil {
		t.Fatal(err)
	}
	if fileIdentity(replaced.Exe) == replaced.Image {
		t.Fatal("the rename did not change the inode, so this fixture proves nothing")
	}
	got := replaced.phrase()
	if !strings.Contains(got, "no longer the file at") || !strings.Contains(got, "posse 0.5.3+current") {
		t.Errorf("a replaced renderer reads %q, want it named and said to be replaced", got)
	}
	warn := staleRenderWarning("s1", replaced)
	for _, want := range []string{"s1 is being created by posse 0.5.3+current", "no longer the file at", "restart the dispatch loop"} {
		if !strings.Contains(warn, want) {
			t.Errorf("the create warning does not say %q: %q", want, warn)
		}
	}

	// And the path holding NOTHING is its own sentence, because "no longer
	// the file at X" sends a reader looking for a file that is not there.
	gone := current
	gone.Exe = filepath.Join(t.TempDir(), "never-written")
	if g := gone.phrase(); !strings.Contains(g, "nothing is at") {
		t.Errorf("a renderer whose path holds nothing reads %q", g)
	}
}

// Arm 4, the decline: a record that names no renderer — every session
// created before this landed — adds no clause at all. Not a dangling "by",
// not a guess in either direction.
func TestQAARecordWithNoRendererDeclinesInsteadOfGuessing(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	writePersona(t, b.App, "ranger", "[go]")
	repo := t.TempDir()
	session, is := envAtLiveSession(t, b, fake, repo)

	// A pre-ranger-base-nmcu9 record, made the way one really reads back:
	// the keys are simply not in the file.
	m, ok := b.readMeta(session)
	if !ok {
		t.Fatalf("no record for %s", session)
	}
	m.EnvBy, m.EnvImage, m.EnvExe = "", "", ""
	if err := b.writeMeta(m); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(readLines(b.metaPath(session)), "\n"); strings.Contains(got, "env_by:") ||
		strings.Contains(got, "env_image:") || strings.Contains(got, "env_exe:") {
		t.Fatalf("writeMeta emitted a renderer key for an unrecorded renderer:\n%s", got)
	}

	if got := (seatRender{}).phrase(); got != "" {
		t.Errorf("an unrecorded renderer reads %q, want the clause omitted entirely", got)
	}

	d.Resume = true
	if _, err := d.LaunchBead(is); err != nil {
		t.Fatalf("resume failed: %v", err)
	}
	out := dispatcherOut(d)
	if !strings.Contains(out, "delivers a PROMPT and no launch env") {
		t.Errorf("the prompt-only half went missing with the renderer:\n%s", out)
	}
	for _, no := range []string{"by posse ,", "by posse\n", "no longer the file at", "still the file at"} {
		if strings.Contains(out, no) {
			t.Errorf("the line claimed something about a renderer it does not know (%q):\n%s", no, out)
		}
	}
}

// Arm 5, the create: a launch rendered by a process whose own image has been
// replaced says so at the create, through the warn writer that already
// carries the DEGRADED line — and a launch by a current one is silent.
//
// This is the arm G18 cannot cover: its row is about the loop and clears
// when the loop restarts, and the point of this line is that it is attached
// to the SEAT, in the log, next to the create that gave that seat the old
// environment.
func TestQAACreateByAReplacedBinaryWarnsAndACurrentOneDoesNot(t *testing.T) {
	t.Parallel()

	quiet, _ := newTestBackend(t)
	current := aRenderer(t, "0.5.3+current")
	quiet.renderSelf = func() seatRender { return current }
	var said strings.Builder
	quiet.Warn = &said
	mustCreate(t, quiet, NewSessionOpts{Name: "s1", Dir: t.TempDir()})
	if strings.Contains(said.String(), "replaced on disk") {
		t.Errorf("a create by a current binary warned about its own image:\n%s", said.String())
	}

	loud, _ := newTestBackend(t)
	replaced := aRenderer(t, "0.5.3+stale")
	replaced.Image = "0:0" // an identity nothing on this box can have
	loud.renderSelf = func() seatRender { return replaced }
	var warned strings.Builder
	loud.Warn = &warned
	mustCreate(t, loud, NewSessionOpts{Name: "s2", Dir: t.TempDir()})
	for _, want := range []string{"s2 is being created by posse 0.5.3+stale", "replaced on disk", "restart the dispatch loop"} {
		if !strings.Contains(warned.String(), want) {
			t.Errorf("the create warning does not say %q:\n%s", want, warned.String())
		}
	}

	// And the record still carries the renderer: the warning is a reading of
	// the stamp, never a substitute for it.
	if m, ok := loud.readMeta("s2"); !ok || m.EnvBy != "0.5.3+stale" {
		t.Errorf("a warned create recorded env_by %q, want the renderer it warned about", m.EnvBy)
	}
}

// Arm 6: keepRecipe blanks the renderer with the instant. A recipe names no
// session, so there is no environment for either to be about, and a renderer
// left behind would outlive the only env it described.
func TestQAAKeepRecipeBlanksTheRendererWithTheInstant(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	b.renderSelf = func() seatRender { return aRenderer(t, "0.5.3+recipe") }
	mustCreate(t, b, NewSessionOpts{Name: "s1", Dir: t.TempDir()})

	m, ok := b.readMeta("s1")
	if !ok || m.EnvBy == "" {
		t.Fatalf("the create recorded no renderer: ok=%v meta=%+v", ok, m)
	}
	// keepRecipe refuses while the workspace is live (mustNotOrphan), which
	// is the state a recipe is made FROM: the kill has already happened.
	m.Workspace = ""
	if err := b.writeMeta(m); err != nil {
		t.Fatal(err)
	}
	m, _ = b.readMeta("s1")
	b.keepRecipe(m, nil)

	back, ok := b.readMeta("s1")
	if !ok {
		t.Fatal("the recipe record is unreadable")
	}
	if !back.EnvAt.IsZero() || back.EnvBy != "" || back.EnvImage != "" || back.EnvExe != "" {
		t.Errorf("the recipe kept an environment stamp: env_at=%v by=%q image=%q exe=%q",
			back.EnvAt, back.EnvBy, back.EnvImage, back.EnvExe)
	}
}
