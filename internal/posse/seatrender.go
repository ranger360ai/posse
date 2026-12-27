package posse

// WHICH posse rendered a seat's environment — ranger-base-nmcu9, the seat
// half of G18.
//
// WHAT WAS ALREADY THERE. `posse upgrade` swaps ~/.local/bin/posse by
// rename(2) (ADR 0092 D3.5) and rename leaves a running process on its old
// inode, so a `dispatch --watch` loop started before an install keeps
// rendering every launch from the binary it started with. G18
// (`watchimage.go`, ranger-base-rrgnc) is that fact about the LOOP: its row
// says "launches render the old walls until this loop restarts — restart the
// dispatch loop, then relaunch seats", and ADR 0092 D6 carries the remedy.
// It works: MEASURED 2026-12-27 over this instance's whole
// state/dispatch-watch.log, seven `+dispatch-image:` episodes, every one
// cleared by a loop restart.
//
// WHAT WAS NOT. G18's subject is the loop, and the row goes away the instant
// the loop restarts — while the seats that loop rendered are still up, still
// carrying the old environment, for as long as their beads stay open. The
// same seven episodes hold **15 `creating session` lines**: 15 seats created
// by a loop G18 had already flagged, and after the restart nothing in the
// shop could still name them. A seat's record said WHEN its env was rendered
// (`env_at:`, ranger-base-7l0td) and never by WHAT, so the one question a
// reader of a surprising seat actually asks — "did this seat get the render
// that landed at 14:27?" — had no answer anywhere but the install history and
// a comment line in state/launch/<session>.sh.
//
// SO THE SEAT CARRIES ITS RENDERER. Three fields beside `env_at:`, written
// once at the create (`startPlanned`) and bumped by nothing, exactly the
// triple `dispatch-watch.pid` already carries for the loop: the version, the
// image identity, and the path it was executed from. The identity is what
// decides and the version is what a human reads — a rebuild of the same
// commit has the same version string and a different inode, and that is
// precisely the install this is about.
//
// TWO READINGS, BOTH WHERE SOMEBODY IS ALREADY ASKING:
//
//   - at the CREATE, through the same warn writer that prints the DEGRADED
//     line, when the rendering process's own image is no longer the file at
//     its path. One line per seat, printed only while the loop is stale —
//     15 lines in the measured day, in a log that takes thousands.
//   - on the RESUME line (ranger-base-7l0td), which until now named the
//     instant and not the binary. This is that bead's stated residual 1 and
//     this bead's own shape (b): "the launch records WHICH posse rendered the
//     env, so a later reader can compare it to the running one".
//
// AND DELIBERATELY NOT A GOVERNANCE ROW. After any install EVERY live seat is
// stale until it is reaped, and this box installs several times a day, so a
// per-seat row would stand almost permanently and with most of the shop's
// sessions in it — a condition that is always on is noise, and ADR 0029 asks
// a row to be a fact somebody acts on. The operator-facing telling is G18's,
// which already exists and already names the remedy. What is added here is
// the per-seat ATTRIBUTION the remedy's second step ("then relaunch seats")
// needs and could not get.
//
// NOTHING HERE RE-RENDERS ANYTHING. Re-rendering a live seat's environment
// means killing and recreating a session under its bead's own live claim,
// which nobody has asked for (ranger-base-7l0td, residual 3), and restarting
// a live dispatcher is the operator's or the coordinator's (guardrail 3).

import "fmt"

// seatRender is which posse rendered one seat's environment: the triple
// `WatchPid` carries for the loop, recorded per session.
//
// A zero value is a record that names no renderer, which is every session
// created before this landed, and it reads as "not recorded" everywhere —
// never as "the renderer is gone".
type seatRender struct {
	Version string // the renderer's build stamp, for a human
	Image   string // dev:ino of the image it ran, which is what decides
	Exe     string // the path it was executed from
}

// selfSeatRender is this process describing itself, for the stamp at a
// create. selfImage is G18's own reader (watchimage.go): /proc/self/exe
// first, because the path can be replaced between the exec and the read and
// the magic link cannot.
func selfSeatRender() seatRender {
	id, path := selfImage()
	return seatRender{Version: VersionString(), Image: id, Exe: path}
}

// replaced reports whether the image this renderer ran is no longer what its
// path names.
//
// known=false is an abstention and never an all-clear: a renderer with no
// image or no path recorded cannot be compared with anything, and neither
// can one whose path this reader is not allowed to stat. Every caller says
// "not recorded" for it rather than "current".
//
// gone distinguishes the two ways the answer can be yes — the path holds a
// DIFFERENT image, or it holds nothing at all — because only the first is an
// install and the second sends a reader looking for a file that is not
// there. It is the same split WatchImage.Sentence makes for the loop.
func (r seatRender) replaced() (yes, gone, known bool) {
	if r.Image == "" || r.Exe == "" {
		return false, false, false
	}
	onDisk := fileIdentity(r.Exe)
	if onDisk == "" {
		return true, true, true
	}
	return onDisk != r.Image, false, true
}

// who names the renderer for a human. The version when it was recorded;
// failing that the inode, which is WatchImage.Old's own fallback — a
// renderer that recorded what it RAN and not what it was still identifies
// itself to anyone holding the other binary.
func (r seatRender) who() string {
	if r.Version != "" {
		return "posse " + r.Version
	}
	return "an image carrying no version (inode " + r.Image + ")"
}

// phrase names the renderer and, when it can say so, that the renderer is no
// longer the file at its own path. "" when the record names no renderer at
// all, which is what makes this safe to append to a sentence that has to
// stay sayable without it.
func (r seatRender) phrase() string {
	if r.Version == "" && r.Image == "" {
		return ""
	}
	who := r.who()
	yes, gone, known := r.replaced()
	switch {
	case !known:
		return "by " + who
	case gone:
		return "by " + who + ", and nothing is at " + AbbrevHome(r.Exe) + " now"
	case yes:
		return "by " + who + ", which is no longer the file at " + AbbrevHome(r.Exe)
	}
	// SAID OUT LOUD, and not left as silence. Three outcomes reach this
	// function and silence would be ambiguous between all of them — current,
	// replaced, and a comparison nobody could take — so the common case
	// names itself too, and a reader of this line knows the comparison was
	// made.
	return "by " + who + ", which is still the file at " + AbbrevHome(r.Exe)
}

// staleRenderWarning is the line a create prints when the process doing the
// rendering has itself been replaced on disk — the seat-level half of G18,
// said at the moment the seat gets the old environment rather than only in a
// row that will clear before the seat does.
//
// "" when the renderer is current, and "" on every abstention: a process
// that cannot name its own image says nothing rather than guessing, on G18's
// rule and G11's before it.
func staleRenderWarning(session string, r seatRender) string {
	yes, gone, known := r.replaced()
	if !known || !yes {
		return ""
	}
	what := "is no longer the file at " + AbbrevHome(r.Exe)
	if gone {
		what = "is gone and nothing is at " + AbbrevHome(r.Exe) + " now"
	}
	// "THIS PROCESS", not "this dispatch loop": every create path reaches
	// here — a pass, `posse new`, a relaunch's own tail — and only one of
	// them is the loop. The loop is where it matters and the parenthetical
	// names its remedy, but the sentence has to be true when an operator
	// types `posse new` from a build directory they have since rebuilt.
	return fmt.Sprintf("%s is being created by %s, whose image %s — the process rendering this launch was replaced on disk after it started, so this seat carries the old binary's launch environment, and so does every other seat this process creates until it is restarted (G18; when it is the dispatch loop the remedy is restart the dispatch loop, then relaunch seats — ADR 0092 D6, and restarting a live dispatcher is the operator's or the coordinator's, guardrail 3)",
		session, r.who(), what)
}
