package posse

// The launcher record (ranger-base-21mxz, from ranger-base-olxbv item 2): a
// long-lived process that can RENDER a seat's walls, and that is not its
// instance's `dispatch --watch` loop, leaves a note of itself at
// $RHQ_HOME/state/launchers/<pid>.launcher.
//
// WHY THIS EXISTS. The box-wide census (boxloops.go) confirms a process as a
// launcher only when its own home's `state/dispatch-watch.pid` names it. That
// filter is exactly right for a dispatch loop and it is the whole of what the
// census had, so a `posse cockpit` — which holds an in-process
// `NewDispatcher` and launches a seat on a 'd' keypress (cmd/posse/cockpit.go)
// — was classed "not a dispatch loop" and rendered in the clause whose header
// says those processes render no launch. MEASURED 2026-12-29 (the security persona, on
// ranger-base-olxbv): pid 2278703, `posse cockpit` started 2026-12-27
// 08:17:18, running a DELETED inode 36016247 that is neither the installed
// binary nor posse.prev — two installs behind, so a launch from it renders
// walls without the Dec 27-28 carve-out and deny-leaf fixes. `posse upgrade`
// read it and said nothing an operator would act on.
//
// WHAT IDENTIFIES A LAUNCHER, AND WHAT IS REFUSED. Not argv, and not comm:
// every seat on this box runs byte-identical argv from a different instance,
// which is why AGENTS.md ("Ending anything") and ADR 0092 D8 forbid an argv
// key — and `posse cockpit` would be the easiest argv in the tree to match,
// which is the trap. Not "holds a Dispatcher" either: that is a fact inside a
// process, which no reader outside it can see. What is coined instead is the
// same shape D8 already coined, with a second record kind in it:
//
//	a launcher on this binary = a process whose image came from the path
//	being replaced, and which EITHER is its own RHQ_HOME's recorded
//	dispatch loop OR left a launcher record in that home naming itself.
//
// The record is a FILTER and never an enumerator, exactly as
// `dispatch-watch.pid` is (boxloops.go): the pid comes from `/proc`, and the
// census stats the ONE path that pid's declared home would hold. Nothing
// reads this directory, so no reader needs a homes root and none of this is
// reachable by listing.
//
// LIVENESS IS NOT ASKED OF THIS FILE, which is what makes a pidfile usable
// here at all. The classic pidfile conflates "is it alive" with "is it the
// one I recorded", and its truth decays on every exit path nobody wrote
// (liveness-and-identity: flock's release IS death, a pidfile's is not). This
// file answers the IDENTITY half alone: the census already has liveness from
// the kernel — `/proc/<pid>` is there — and asks this record only whether
// that live pid is a launcher.
//
// THE PID NUMBER IS NOT THE IDENTITY, so the record carries the kernel's own
// start time for it (`/proc/<pid>/stat` field 22, procstart_linux.go — the
// fence runtimesession.go already uses against pid reuse). A cockpit killed
// with its pane never removes its record; if that pid is then recycled onto
// another posse process of the same instance, the pid number alone would
// confirm a stranger. The start time will not match, so the census reads it
// as not-a-launcher and NAMES it among the candidates it could not attribute,
// which is where it sits today. That is the only direction this fence can
// fail in: it can withhold a confirmation, never invent one, and it can never
// make the census silent about a process — a dropped candidate is the failure
// boxloops.go exists to correct.
//
// NO PRUNER, said rather than left to be noticed. A leftover record is inert
// (the fence above) and ~80 bytes, and deleting a shared record needs proof of
// death at delete time plus a grace period for in-flight actors
// (safe-reclamation, ADR 0011 §2) — machinery whose only payment here would be
// disk. The ordinary exit removes its own; a crash leaves one that nothing
// acts on.
//
// ONE FILE PER PID, not one per home, and that is the difference from
// `dispatch-watch.pid`. The watch record is one per RHQ_HOME because the
// invariant it keeps is "at most one loop dispatching this queue"
// (watchpid.go). Nothing says there is at most one cockpit: `posse cockpit`
// is a popup an operator can open twice, and a single file would have the
// second overwrite the first — leaving a live launcher unnamed, which is this
// bead's own hole re-opened one layer in.

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// LauncherKindCockpit is the one kind live today: `posse cockpit`, whose 'd'
// key calls LaunchBead through a Dispatcher of its own process
// (cmd/posse/cockpit.go, ranger-base-olxbv).
const LauncherKindCockpit = "cockpit"

// launcherKinds is a CLOSED vocabulary, and that is a fence and not a tidy
// habit. The value is written by one same-uid process and RENDERED by another
// into a line the install delegate pastes onto a bead, which is the route
// ranger-base-fugew F1 is about: arbitrary text there arrives in that
// persona's context in its own voice. `RHQ_HOME` needed a byte set because a
// path has an open vocabulary; this field does not — there is one word, so
// the fence is the set itself, and anything outside it renders as the
// reader's own phrase with no text from the record in it.
var launcherKinds = map[string]bool{LauncherKindCockpit: true}

// LauncherKindIsKnown says whether a kind read out of a record is one this
// binary coined. A false does NOT drop the process: the census confirms it as
// a launcher on the record's pid and start time, and renders the kind as
// "an unrecognised kind" — a newer posse's cockpit is still a launcher, and a
// reader that refused the whole record over a word it did not know would go
// silent about exactly the process a mixed-image box has.
func LauncherKindIsKnown(kind string) bool { return launcherKinds[kind] }

// LauncherPid is what the file holds: flat-YAML, `pid:` first, so a shell
// reader is one `sed` — the shape WatchPid already established.
type LauncherPid struct {
	Pid int
	// Start is the kernel's start time for Pid, verbatim out of
	// /proc/<pid>/stat field 22. The fence against pid reuse; "" means this
	// record cannot be fenced and the census will not confirm on it.
	Start string
	// Kind is what the process says it is, from launcherKinds.
	Kind string
	// Started is for the human reading the file. Nothing keys on it: a
	// wall-clock stamp is not a fence (the pid could be recycled inside the
	// second), which is what Start is for.
	Started time.Time
}

// LauncherDirPath is the one launcher directory of an RHQ_HOME, beside
// dispatch-watch.pid.
func LauncherDirPath(a *App) string { return filepath.Join(a.StateDir, "launchers") }

// LauncherPidPath is the record one pid of this instance leaves. Derived from
// the pid so the census can stat it without listing anything.
func LauncherPidPath(a *App, pid int) string {
	return filepath.Join(LauncherDirPath(a), strconv.Itoa(pid)+".launcher")
}

// launcherPidPathIn is the same path from a home, for the one reader that has
// a home and not an App: the census lifts `RHQ_HOME` out of a peer's environ
// (boxloops.go) and never builds an App from it.
func launcherPidPathIn(home string, pid int) string {
	return LauncherPidPath(&App{StateDir: filepath.Join(home, "state")}, pid)
}

func WriteLauncherPid(path string, l LauncherPid) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	var s strings.Builder
	fmt.Fprintf(&s, "pid: %d\n", l.Pid)
	if l.Kind != "" {
		fmt.Fprintf(&s, "kind: %s\n", l.Kind)
	}
	if l.Start != "" {
		fmt.Fprintf(&s, "start: %s\n", l.Start)
	}
	if !l.Started.IsZero() {
		fmt.Fprintf(&s, "started: %s\n", l.Started.UTC().Format(time.RFC3339))
	}
	return os.WriteFile(path, []byte(s.String()), 0o644)
}

// ReadLauncherPid returns the record, or false when there is no readable one.
//
// LSTAT FOR A REGULAR FILE BEFORE READING, for ranger-base-cwboz (b)'s reason
// and in the same words as boxRecordedLoopPid: the directory this reaches
// into is named by another process, so the file at the end of it is not ours,
// and an open(2) of a FIFO there blocks forever with no timeout — inside
// `posse upgrade`, after the swap, which is the worst place on this box to
// hang. Lstat and not Stat so a symlink to a FIFO is refused as well.
func ReadLauncherPid(path string) (*LauncherPid, bool) {
	st, err := os.Lstat(path)
	if err != nil || !st.Mode().IsRegular() {
		return nil, false
	}
	pid, err := strconv.Atoi(YamlGet(path, "pid"))
	if err != nil || pid <= 0 {
		return nil, false
	}
	started, _ := time.Parse(time.RFC3339, YamlGet(path, "started"))
	return &LauncherPid{Pid: pid, Start: YamlGet(path, "start"),
		Kind: YamlGet(path, "kind"), Started: started}, true
}

// RemoveLauncherPid deletes the record only while it still names pid — the
// same guard RemoveWatchPid keeps, for the same reason: a process shutting
// down must not delete the record of whatever took its pid.
func RemoveLauncherPid(path string, pid int) {
	if l, ok := ReadLauncherPid(path); ok && l.Pid == pid {
		_ = os.Remove(path)
	}
}

// RegisterLauncher writes THIS process's launcher record and returns the
// function that removes it. The return is always callable, so a caller defers
// it without asking whether the write worked.
//
// It takes the error's own route — the caller's notice writer — rather than
// returning one, because no launcher should fail to start over a census
// record: what an unwritable state dir costs is one line in one report, and a
// cockpit that refused to open over it would trade a reader's completeness
// for the operator's only view of the fleet.
func RegisterLauncher(a *App, kind string) func() {
	if a == nil || a.StateDir == "" {
		return func() {}
	}
	pid := os.Getpid()
	path := LauncherPidPath(a, pid)
	// A start time we could not read is written as "" and the census will
	// not confirm on an unfenced record — honest, and the whole cost is a
	// census line, so there is nothing here to refuse over. Off linux
	// procStartOf answers "not available" and so does the census itself
	// (boxloops_other.go), so the pair stays consistent.
	start, _ := procStartOf(pid)
	rec := LauncherPid{Pid: pid, Start: start, Kind: kind, Started: time.Now()}
	if err := WriteLauncherPid(path, rec); err != nil {
		fmt.Fprintf(processNotices(), "posse: could not write this process's launcher record at %s (%v) — `posse upgrade`'s box census will class it as not a launcher (ranger-base-21mxz)\n",
			AbbrevHome(path), err)
		return func() {}
	}
	return func() { RemoveLauncherPid(path, pid) }
}
