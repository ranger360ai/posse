## A cockpit refuses `d` once an install has renamed over its binary (ranger-base-olxbv)

The cockpit builds an in-process Dispatcher, so `d` (dispatch, and resume)
renders the launched seat's walls in the cockpit's own image. A rename(2)
install (ADR 0092 D3.5) leaves a long-lived pane on its old inode, so the
pane went on launching seats behind the walls of whatever binary it was
opened from. G18 reads this for the `dispatch --watch` loop; nothing read it
for the cockpit. MEASURED 2026-12-29 (ranger-base-5lg3w): a live cockpit
running a deleted inode older than the previous install.

**The guard.** `newCockpit` stamps its own image at start
(`posse.StampSelfImage`, internal/posse/selfimage.go: dev:ino from
/proc/self/exe, else os.Executable stat'ed). Each launch compares that stamp
with what the path names now, and if the two differ it launches nothing and
puts `nothing launched: this cockpit runs posse <v> and <path> has been
replaced … restart the pane` on the status line. The check sits before the
launcher seam, so it covers dispatch and resume alike.

- **Stamped at start, not re-read at the launch.** Only /proc can name the
  running image later. On darwin a launch-time stat of os.Executable's path
  names the new file and would always read "current".
- **An empty stamp abstains**, by G18's rule: no evidence is not a verdict,
  and refusing on it would take `d` away from every reader with no inode.
- **The dispatch loop is not given the refusal.** Refusing there stops the
  shop at every install, and a restart is the operator's or the
  coordinator's call (ADR 0092 D6), so the loop keeps G18's report.

Pins: `TestQASelfImageStamp*` (internal/posse) and
`TestQACockpitRefusesALaunchFromAReplacedImage` and
`TestQACockpitStampsItsOwnImage` (cmd/posse). Removing the guard reds the
first cockpit pin, and removing the stamp reds the second.

Not closed here:
- ranger-base-21mxz
