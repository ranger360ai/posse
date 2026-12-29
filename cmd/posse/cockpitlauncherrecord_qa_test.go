package main

// QA pins for ranger-base-21mxz (from ranger-base-olxbv item 2): the cockpit
// leaves a launcher record, so `posse upgrade`'s box census can name it when
// its image is the one a rename replaced.
//
// THE DEFECT. The 'd' key calls c.disp.LaunchBead through a Dispatcher built
// in this process (cockpit.go), so a cockpit renders a seat's walls from ITS
// OWN image. `posse upgrade`'s box census (internal/posse/boxloops.go)
// confirmed a launcher through exactly one record, `dispatch-watch.pid`,
// which no cockpit writes — so a cockpit left on a replaced inode was
// reported as "not a dispatch loop" in a clause that read as "renders no
// launch", and nothing in the report named it as something to act on.
// MEASURED 2026-12-29 (the security persona, ranger-base-olxbv): pid 2278703, `posse
// cockpit` started 2026-12-27 08:17:18 on a DELETED inode two installs
// behind, alive, and one keypress from launching a seat behind pre-install
// walls.
//
// WHY THIS PIN READS SOURCE. runCockpit's body is a raw-mode terminal that no
// test has — cockpit.go:836 says so of the constructor seam it sits beside —
// so nothing in this package calls it, and the census arm in
// internal/posse/boxloops_qa_test.go reaches the record's reader and writer
// but not the one line that makes a cockpit write one. That is the same gap
// upgradereportloops_qa_test.go exists for one subject over: the renderers
// were witnessed by eight mutants and the WIRING by nothing. The filter here
// is the register call's presence and its position, read the way
// cockpitnotices_qa_test.go's arm 6 reads the flush.

import (
	"os"
	"strings"
	"testing"
)

// TestQACockpitLeavesALauncherRecordSoTheBoxCensusCanNameIt is the wiring
// arm. Three things have to hold and each is a way the fix goes silently
// away: the register call is in runCockpit, its removal is DEFERRED (a
// cockpit that never takes its record away leaves one for every pane ever
// opened, and launcherpid.go keeps no pruner), and it is not in newCockpit,
// which every test in this package calls.
func TestQACockpitLeavesALauncherRecordSoTheBoxCensusCanNameIt(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("cockpit.go")
	if err != nil {
		t.Fatal(err)
	}
	body := string(src)

	run := strings.Index(body, "func runCockpit(")
	ctor := strings.Index(body, "func newCockpit(")
	if run < 0 || ctor < 0 {
		t.Fatal("no runCockpit or newCockpit in cockpit.go — this pin is reading the wrong file")
	}
	// The constructor's body is everything from its header to the next one,
	// and runCockpit follows it in this file.
	if ctor > run {
		t.Fatal("newCockpit no longer precedes runCockpit — re-aim the slices below before trusting them")
	}
	if strings.Contains(body[ctor:run], "RegisterLauncher") {
		t.Error("newCockpit registers a launcher record: every test in this package calls that constructor, so each would write one into whatever home it built, and a process that is not running a cockpit would be censused as a launcher (RouteProcessNotices' reason, cockpit.go)")
	}

	tty := body[run:]
	reg := strings.Index(tty, "RegisterLauncher(a, posse.LauncherKindCockpit)")
	if reg < 0 {
		t.Fatal("runCockpit does not register this process as a launcher — `posse upgrade`'s box census then has no way to name a cockpit left on a replaced image, which is ranger-base-olxbv's live finding (ranger-base-21mxz)")
	}
	// THE LITERAL DEFERRED CALL, and not "a `defer` somewhere after it" —
	// runCockpit has five of its own, so the looser read passed over a
	// mutant that called the remover IMMEDIATELY, taking the record away
	// while the cockpit was still running and leaving the census blind for
	// the whole life of the pane. MEASURED 2026-12-29: `defer
	// unregisterLauncher()` replaced by `unregisterLauncher()` survived the
	// loose spelling of this arm.
	if !strings.Contains(tty, "defer unregisterLauncher()") {
		t.Error("the launcher record's removal is not deferred: it is either taken away while the cockpit is still running — so the census goes blind about a live launcher — or never, and launcherpid.go keeps no pruner on purpose, so every pane ever opened would leave one behind")
	}
	// It has to come AFTER the notices are routed: an unwritable state dir
	// says so through this package's notice writer, and before the route that
	// writer is os.Stderr — which, with the alt screen about to go up, is the
	// frame being drawn (ranger-base-2vhqo).
	route := strings.Index(tty, "posse.RouteProcessNotices(c.notices)")
	if route < 0 {
		t.Fatal("runCockpit no longer routes the package's notices — re-read ranger-base-2vhqo before re-aiming this")
	}
	if reg < route {
		t.Error("the launcher record is written before the notices are routed, so a failure to write it lands on os.Stderr and is gone with the next redraw")
	}
}
