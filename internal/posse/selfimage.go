package posse

// A long-lived process that LAUNCHES renders walls from its own image
// (ranger-base-olxbv, from ranger-base-5lg3w).
//
// G18 (watchimage.go) is the reading for the `dispatch --watch` loop: a
// rename(2) install leaves it on its old inode, and it reports that as a row.
// The cockpit is the same class in a process no reading counted: it builds an
// in-process Dispatcher, and `d` calls LaunchBead in the COCKPIT's image, so
// the seat it starts is walled by whatever binary the pane was opened from.
// MEASURED 2026-12-29 (ranger-base-olxbv): a cockpit started
// 2026-12-27 08:17 ran a deleted inode that predated the previous install.
//
// The cockpit is operator-driven and one keypress at a time, so unlike the
// loop it can REFUSE: nothing is stopped by declining a launch the operator
// can repeat after restarting the pane. ImageStamp is what makes that
// decision: the process's own image identity, taken when it starts, compared
// at each launch with what the path it was started from names now.
//
// Taken AT START and not re-derived at the launch, because only /proc can
// name the running image later. On darwin selfImage falls back to stat'ing
// os.Executable's path, which after an install names the NEW file — so a
// launch-time read there would always say "current". The start-time stamp is
// right everywhere except an install landing between exec and the stamp.
//
// An empty stamp (no inode on this platform, nothing readable) ABSTAINS: no
// evidence is not a verdict, the same rule G18 keeps, and refusing on it would
// take `d` away on every reader that cannot see an inode.

import "fmt"

// ImageStamp is a process's own image as it started: the dev:ino it runs and
// the path it was executed from.
type ImageStamp struct {
	ID   string
	Path string
}

// StampSelfImage reads this process's image. Call it once, at start.
func StampSelfImage() ImageStamp {
	id, path := selfImage()
	return ImageStamp{ID: id, Path: path}
}

// Replaced is the refusal for a launch from a process whose path no longer
// names its image; "" when the image is still what the path names, or when
// the stamp carries nothing to compare. what names the process for the
// operator ("this cockpit").
func (s ImageStamp) Replaced(what string) string {
	if s.ID == "" || s.Path == "" {
		return ""
	}
	now := fileIdentity(s.Path)
	if now == s.ID {
		return ""
	}
	held := "has been replaced since it started (inode " + s.ID + " is no longer there)"
	if now == "" {
		held = "holds nothing"
	}
	return fmt.Sprintf("nothing launched: %s runs posse %s and %s %s, so a seat launched from here would carry the walls of the old image — restart the pane, then launch again (ranger-base-olxbv)",
		what, VersionString(), AbbrevHome(s.Path), held)
}
