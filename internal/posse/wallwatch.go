package posse

// `posse wall-watch` (ranger-base-ihnnl, design ranger-base-0qpsw D1+D2):
// the sidecar a bwrap seat's launch line starts in front of bwrap. It holds
// the seat to the list of WALL mounts its render put over a name — Hide,
// Private, Masked, Deny, ReadMask (bwrapArgsWatched) — and when one of them
// leaves the seat's mount table it kills the seat and files a P1 security
// bead.
//
// A mount over a name does not survive a host rename or unlink of that name:
// the kernel detaches it in every namespace, the seat's included, and the
// seat then reaches the host's object there. Nothing in the seat's own view
// says so. The watcher is how it is said.
//
// THE LINE, AND WHY THE WATCHER IS BWRAP'S PARENT. The design asks for the
// watcher "beside" bwrap with the seat pid from --info-fd. It is spelled as
// a wrapper that starts bwrap itself — DIVERGED in shape, kept to the
// reason — because:
//   - the pane line is POSIX shell, and a sibling needs a process
//     substitution to share a pipe with bwrap, which is not;
//   - as the parent it can hand bwrap `--block-fd` as well, so the seat's
//     command does not exec until the watcher has read the seat's mount
//     table and found every wall in it — no window at launch;
//   - bwrap runs with --die-with-parent, so a watcher that dies takes the
//     seat with it. A detector that dies says nothing; this one cannot die
//     and leave its seat running.
//
// THE RESPONSE IS A KILL AND NEVER A REPAIR (D2): the kill closes every fd
// the seat holds, which a re-bind cannot. What D2 accepts as residual is on
// ranger-base-0qpsw; the dispatch backstop is ranger-base-zd4d4.

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// WallWatchVerb is argv[1] of the sidecar. An entry point and not a catalog
// verb, for the cage launcher's reason: the pane runs it, nobody types it,
// and it reads no config.
const WallWatchVerb = "wall-watch"

// The kinds of wall a watched mount is. Printed on the bead, so a reader
// knows which part of the render came off.
const (
	WallWatchHide    = "hide"
	WallWatchPrivate = "private"
	WallWatchMasked  = "masked"
	WallWatchDeny    = "deny"
	// WallWatchReadMask is step 5's credential read masks: the ssh dir's
	// tmpfs and the /dev/null binds over another runtime's credential files
	// (ranger-base-w6ip0's decision, cut as ranger-base-y4cm6). Its own kind
	// and not Deny's, because what the reader must do with it differs: a
	// read mask that came off handed the seat a CREDENTIAL in cleartext, so
	// the D2 bead's reviewer judges that credential for ROTATION and not
	// only the writes after the detach time.
	WallWatchReadMask = "read-mask"
)

// wallWatchDedupe is D2's window: a later detection of the same host path
// inside it is a comment on the bead already filed, not a second P1. An
// operator action that renames one shared name reaches every live seat at
// once, and one bead per seat would bury the one fact that matters.
const wallWatchDedupe = 10 * time.Minute

// WallWatchMount is one wall the seat is held to.
type WallWatchMount struct {
	Kind string
	Path string
}

// wallWatchBin is the posse the launch line names. A variable so a render
// pin can name a fixed path; os.Executable in production, the same answer
// the cage launcher's symlink gets.
var wallWatchBin = func() (string, error) { return os.Executable() }

// IsWallWatch says whether this process is the sidecar.
func IsWallWatch(argv []string) bool { return len(argv) > 1 && argv[1] == WallWatchVerb }

// WallWatchPrefix is the launch line's bwrap prefix with the watcher in
// front of the binary:
//
//	3<'<args>' '<posse>' wall-watch --mounts '<mounts>' --seat '<persona>' --dir '<cwd>' [--repo-label '<label>'] -- '<bwrap>' --args 3 -- <runtime cmd>
//
// fd 3 stays the args file, opened by the pane shell exactly as BwrapPrefix
// opens it; the watcher hands it down to bwrap as fd 3.
//
// `repoLabel` is RepoLabel's answer for this seat's repository, resolved by
// the caller because this is the layer that has an App and the sidecar is
// the layer that must not (wallWatchOpts.RepoLabel). An empty one renders no
// flag at all rather than `--repo-label ”`: the flag's absence and its empty
// value mean the same thing to the parser, and the shorter line is the one
// an operator reads off a pane.
func WallWatchPrefix(self, mounts, seat, dir, repoLabel, bin, args string) string {
	label := ""
	if repoLabel != "" {
		label = " --repo-label " + shellQuote(repoLabel)
	}
	return "3<" + shellQuote(args) + " " + shellQuote(self) + " " + WallWatchVerb +
		" --mounts " + shellQuote(mounts) + " --seat " + shellQuote(seat) + " --dir " + shellQuote(dir) + label +
		" -- " + shellQuote(bin) + " --args 3 -- "
}

// wallWatchMountsBytes is the mounts file: kind NUL path NUL per wall, the
// args file's own separator for its reason (bwrapArgsBytes) — a path may
// hold a newline.
//
// EACH PATH IS WRITTEN AS THE KERNEL WILL SPELL IT in the seat's mount
// table: resolved, so a home behind a symlink is compared under the name
// the mount actually sits at. A path that cannot be resolved is written as
// rendered; the watcher's launch check then refuses it loudly rather than
// watching the wrong spelling.
func wallWatchMountsBytes(ms []WallWatchMount) []byte {
	var b bytes.Buffer
	for _, m := range ms {
		p := m.Path
		if r, err := filepath.EvalSymlinks(p); err == nil {
			p = r
		}
		b.WriteString(m.Kind)
		b.WriteByte(0)
		b.WriteString(p)
		b.WriteByte(0)
	}
	return b.Bytes()
}

// parseWallWatchMounts reads that file back.
func parseWallWatchMounts(b []byte) ([]WallWatchMount, error) {
	if len(b) == 0 {
		return nil, nil
	}
	if b[len(b)-1] != 0 {
		return nil, Die("wall-watch: the mounts file does not end in a NUL — it is truncated or not one posse wrote")
	}
	f := strings.Split(string(b[:len(b)-1]), "\x00")
	if len(f)%2 != 0 {
		return nil, Die("wall-watch: the mounts file has %d fields, and every wall is two (kind, path)", len(f))
	}
	var out []WallWatchMount
	for i := 0; i < len(f); i += 2 {
		if f[i] == "" || !filepath.IsAbs(f[i+1]) {
			return nil, Die("wall-watch: the mounts file names %q as a %q wall, and every wall is a kind and an absolute path", f[i+1], f[i])
		}
		out = append(out, WallWatchMount{Kind: f[i], Path: f[i+1]})
	}
	return out, nil
}

// wallWatchOpts is the sidecar's argv.
type wallWatchOpts struct {
	Mounts string
	Seat   string
	Dir    string
	// RepoLabel is the repo label every bead this watcher files carries
	// (ADR 0102 D6a), RENDERED ONTO THE LAUNCH LINE rather than derived
	// here. D6a says a filer with no source bead stamps `RepoLabel(a, dir)`,
	// and resolving that needs an *App: the roster and the config arms are
	// two of the three arms whose complement the label is (labelroute.go).
	// This process has no App and must not get one — "the pane runs it and
	// nobody types it, it reads no config" is the sidecar's own invariant,
	// the one wallWatchRecordDir is shaped around — so the launch, which has
	// the App, answers the question once and passes the answer, exactly as
	// it passes --seat and --dir.
	//
	// EMPTY IS A VALID ANSWER and means no repo label: an older launch line
	// that predates the flag, a hand-run sidecar, and RepoLabel's own
	// abstention all arrive here the same way, and every filing below then
	// files what it filed before D6a.
	RepoLabel string
	Bwrap     []string // the bwrap binary and its own argv, after `--`
}

func parseWallWatchArgv(argv []string) (wallWatchOpts, error) {
	usage := Die("usage: posse %s --mounts <file> --seat <persona> --dir <cwd> [--repo-label <label>] -- <bwrap> <bwrap args…>  (rendered on a bwrap seat's launch line, not typed by hand)", WallWatchVerb)
	var o wallWatchOpts
	rest := argv
	if len(rest) > 1 && rest[1] == WallWatchVerb {
		rest = rest[2:]
	}
	for len(rest) > 0 {
		switch rest[0] {
		case "--":
			o.Bwrap = rest[1:]
			rest = nil
			continue
		case "--mounts", "--seat", "--dir", "--repo-label":
			if len(rest) < 2 {
				return o, usage
			}
			switch rest[0] {
			case "--mounts":
				o.Mounts = rest[1]
			case "--seat":
				o.Seat = rest[1]
			case "--dir":
				o.Dir = rest[1]
			case "--repo-label":
				o.RepoLabel = rest[1]
			}
			rest = rest[2:]
		default:
			return o, usage
		}
	}
	if o.Mounts == "" || len(o.Bwrap) == 0 {
		return o, usage
	}
	return o, nil
}

// wallWatchBwrapArgv is bwrap's argv with the two fds the watcher owns put
// in front of the rendered options: the info fd that hands back the seat's
// pid, and the block fd the seat waits on until the watcher has checked its
// walls. fd 3 (the args file) is the pane shell's and passes through.
func wallWatchBwrapArgv(bw []string) []string {
	out := []string{bw[0], "--info-fd", "4", "--block-fd", "5"}
	return append(out, bw[1:]...)
}

// mountTable is one read of /proc/<pid>/mountinfo: each mount point (field
// five), with the kernel's octal escapes (a space is \040) undone so it
// compares against a path as written, mapped to the ids (field one) of the
// mounts at it — more than one where mounts are stacked at the same point.
type mountTable map[string][]string

func parseMountinfo(data []byte) mountTable {
	out := mountTable{}
	for _, ln := range bytes.Split(data, []byte{'\n'}) {
		f := bytes.Fields(ln)
		if len(f) < 5 {
			continue
		}
		p := unescapeMountinfo(string(f[4]))
		out[p] = append(out[p], string(f[0]))
	}
	return out
}

func unescapeMountinfo(s string) string {
	if !strings.Contains(s, `\`) {
		return s
	}
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == '\\' && i+4 <= len(s) {
			if n, err := strconv.ParseUint(s[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(n))
				i += 3
				continue
			}
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

// wallWatchBaseline is the launch read: the ids of the mounts at each
// watched point once the seat is set up, and the watched points with no
// mount at all — a wall that is already off before the command runs.
//
// IDS AND NOT POINTS are what the watch compares from here on. A wall can
// sit on top of another mount at the same point (the seat's /tmp over the
// host's /tmp mount, which `--ro-bind / /` carries in), and a point-only
// diff would read the lower mount as the wall still being there.
func wallWatchBaseline(watch []WallWatchMount, t mountTable) (base map[string][]string, missing []WallWatchMount) {
	base = map[string][]string{}
	for _, m := range watch {
		if _, done := base[m.Path]; done || wallWatchListed(missing, m.Path) {
			continue
		}
		ids := t[m.Path]
		if len(ids) == 0 {
			missing = append(missing, m)
			continue
		}
		base[m.Path] = append([]string(nil), ids...)
	}
	return base, missing
}

// wallWatchDetached is D1's diff: the watched walls any of whose launch
// mounts is no longer at its point, each path once, in list order.
func wallWatchDetached(watch []WallWatchMount, base map[string][]string, t mountTable) []WallWatchMount {
	var out []WallWatchMount
	for _, m := range watch {
		if wallWatchListed(out, m.Path) {
			continue
		}
		now := map[string]bool{}
		for _, id := range t[m.Path] {
			now[id] = true
		}
		for _, id := range base[m.Path] {
			if !now[id] {
				out = append(out, m)
				break
			}
		}
	}
	return out
}

func wallWatchListed(ms []WallWatchMount, p string) bool {
	for _, m := range ms {
		if m.Path == p {
			return true
		}
	}
	return false
}

// wallWatchRun is one watched seat's inputs, every one of them a parameter
// so the live pin can run a real bwrap under it in-process.
type wallWatchRun struct {
	Opts           wallWatchOpts
	Args           *os.File // handed to bwrap as fd 3
	Stdin          *os.File
	Stdout, Stderr io.Writer
	Store          wallWatchStore
	Lock           string
	Signals        bool // relay SIGTERM/SIGHUP to bwrap (production)
	Now            func() time.Time
	OnDetach       func(wallWatchDetach) // the pin's tap; nil in production
	PollInterval   time.Duration
}

// procStatStateParent reads the state and ppid out of /proc/<pid>/stat,
// past the comm field, which is parenthesised and may hold spaces and
// parentheses of its own.
func procStatStateParent(s string) (byte, int, bool) {
	i := strings.LastIndexByte(s, ')')
	if i < 0 || i+4 > len(s) {
		return 0, 0, false
	}
	var state byte
	var ppid int
	if _, err := fmt.Sscanf(s[i+2:], "%c %d", &state, &ppid); err != nil {
		return 0, 0, false
	}
	return state, ppid, true
}

// wallWatchDetach is one detection: what came off, from which seat, when,
// and what the watcher did about it.
type wallWatchDetach struct {
	Seat string
	Dir  string
	// RepoLabel is the repo label the bead for this detection carries (ADR
	// 0102 D6a) — the launch line's answer, off wallWatchOpts.RepoLabel for
	// the watcher's own detections and off the record for the backstop's.
	// "" is no label, which is what every detection carried before D6a.
	RepoLabel string
	BwrapPid  int
	SeatPid   int
	At        time.Time
	Missing   []WallWatchMount
	Killed    []int
	// AtLaunch is a wall that was not there when the watcher first read the
	// table, before the seat's command ran.
	AtLaunch bool
	// KillErr is the kill's own failure, if the seat could not be ended.
	KillErr string
	// Backstop is set when the dispatch watch tick found the detach rather
	// than the seat's own watcher (ranger-base-zd4d4, 0qpsw D3), and says
	// whether that watcher was still alive at the time.
	Backstop string
}

// wallWatchStore is the slice of Bd the filing uses — an interface so the
// dedupe can be pinned without a bd.
type wallWatchStore interface {
	OpenLabeledAny(dir string, labels ...Route) ([]BdIssue, error)
	Create(dir string, n BdNew) (string, error)
	Comment(dir, id, text, actor string) error
}

// wallWatchMarker is the whole line the bead for one host path carries, so
// a later detection of the same path finds it.
func wallWatchMarker(path string) string {
	return "wall-watch detached: " + path + " (ranger-base-0qpsw D2)"
}

// wallWatchLockPath is the box-wide lock the find-or-file runs under, so two
// watchers that see the same operator action in the same instant do not
// both find no bead and both file. Beside the suite slots.
func wallWatchLockPath() string {
	dir, err := os.UserCacheDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "posse", "wall-watch.lock")
}

// fileWallWatchDetach is D2's record: one P1 security bead per detection,
// unless a bead filed in the last ten minutes already names the same host
// path, in which case the detection is a comment on it. A detection with
// several paths can do both — a comment for the paths already filed, one
// new bead for the rest.
//
// A STORE THAT CANNOT BE READ STILL GETS THE BEAD. The dedupe is a courtesy
// to the reader; a seat that lost a wall and left no record is the failure
// this exists to end, so a twin is the cheap failure.
func fileWallWatchDetach(st wallWatchStore, d wallWatchDetach, now time.Time, lock string) (filed string, commented []string, err error) {
	if lock != "" {
		if mkErr := os.MkdirAll(filepath.Dir(lock), 0o755); mkErr == nil {
			if f, oerr := os.OpenFile(lock, os.O_RDWR|os.O_CREATE, 0o644); oerr == nil {
				defer f.Close()
				_ = flock(f, syscall.LOCK_EX)
			}
		}
	}
	open, rerr := st.OpenLabeledAny(d.Dir, verifySkipSecurityLabel)
	byBead := map[string][]WallWatchMount{}
	var fresh []WallWatchMount
	for _, m := range d.Missing {
		best := BdIssue{}
		if rerr == nil {
			for _, is := range open {
				if !landedDescriptionCarries(is.Description, wallWatchMarker(m.Path)) {
					continue
				}
				if now.Sub(is.Created) > wallWatchDedupe {
					continue
				}
				if best.ID == "" || is.Created.After(best.Created) {
					best = is
				}
			}
		}
		if best.ID == "" {
			fresh = append(fresh, m)
			continue
		}
		byBead[best.ID] = append(byBead[best.ID], m)
	}
	var errs []string
	ids := make([]string, 0, len(byBead))
	for id := range byBead {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if cerr := st.Comment(d.Dir, id, wallWatchComment(d, byBead[id]), VerifyActor); cerr != nil {
			errs = append(errs, fmt.Sprintf("comment on %s: %v", id, cerr))
			continue
		}
		commented = append(commented, id)
	}
	if len(fresh) > 0 {
		id, cerr := st.Create(d.Dir, BdNew{
			Title:       wallWatchTitle(d, fresh),
			Description: wallWatchDescription(d, fresh),
			// The repo label beside the class label (ADR 0102 D6a): a
			// detection names a seat and a host path and no source bead, so
			// the repository the seat was working is its only scope.
			Labels:   labelsWith(labelsOf(verifySkipSecurityLabel), d.RepoLabel),
			Priority: "1",
			Type:     "bug",
			Actor:    VerifyActor,
		})
		if cerr != nil {
			errs = append(errs, fmt.Sprintf("create: %v", cerr))
		}
		filed = id
	}
	if rerr != nil {
		errs = append(errs, fmt.Sprintf("the open security beads could not be read, so this detection was not deduped (%v)", rerr))
	}
	if len(errs) > 0 {
		err = errors.New(strings.Join(errs, "; "))
	}
	return filed, commented, err
}

func wallWatchPaths(ms []WallWatchMount) string {
	var ps []string
	for _, m := range ms {
		ps = append(ps, AbbrevHome(m.Path))
	}
	return strings.Join(ps, ", ")
}

func wallWatchTitle(d wallWatchDetach, ms []WallWatchMount) string {
	if d.KillErr != "" {
		return fmt.Sprintf("security: wall-watch could NOT confirm the kill of seat %s — the mount over %s came off", d.Seat, wallWatchPaths(ms))
	}
	return fmt.Sprintf("security: wall-watch killed seat %s — the mount over %s came off", d.Seat, wallWatchPaths(ms))
}

func wallWatchDescription(d wallWatchDetach, ms []WallWatchMount) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Filed by posse wall-watch (ranger-base-0qpsw D2). A wall this seat's render put over a name left the seat's mount table, so the seat could reach the HOST object at that name from then on. %s\n\n", wallWatchKillSentence(d, "The watcher"))
	fmt.Fprintf(&b, "seat: %s\nsession dir: %s\nbwrap pid: %d · seat pid: %d\ndetached at: %s\n", d.Seat, d.Dir, d.BwrapPid, d.SeatPid, d.At.UTC().Format(time.RFC3339Nano))
	if d.AtLaunch {
		fmt.Fprintf(&b, "when: at launch, before the seat's command ran (it never ran)\n")
	}
	if d.Backstop != "" {
		fmt.Fprintf(&b, "found by: the dispatch watch tick, not the seat's watcher (ranger-base-0qpsw D3) — %s. The detach time above is when the tick SAW it; the detach itself may be up to one tick interval earlier, so review from then.\n", d.Backstop)
	}
	b.WriteString("\nwalls that came off:\n")
	for _, m := range ms {
		fmt.Fprintf(&b, "  - %s (%s)\n", m.Path, m.Kind)
	}
	fmt.Fprintf(&b, "\nkilled: %s\n", wallWatchKilled(d))
	b.WriteString("\nREVIEW: every write to the host object at each path above after the detach time — the seat could make them until the kill. Find what renamed or removed the name; dispatch relaunches the seat behind a fresh render.\n")
	if wallWatchHasKind(ms, WallWatchReadMask) {
		b.WriteString("ROTATE: a " + WallWatchReadMask + " above is what kept a CREDENTIAL unreadable — another runtime's credential file, or the ssh keys this seat may not read. The seat could READ it in cleartext from the detach time until the kill, so judge every credential under those paths for rotation, not only the writes.\n")
	}
	b.WriteString("Later detections of the same path within 10 minutes are comments on this bead.\n\n")
	for _, m := range ms {
		b.WriteString(wallWatchMarker(m.Path))
		b.WriteByte('\n')
	}
	return b.String()
}

func wallWatchHasKind(ms []WallWatchMount, kind string) bool {
	for _, m := range ms {
		if m.Kind == kind {
			return true
		}
	}
	return false
}

func wallWatchComment(d wallWatchDetach, ms []WallWatchMount) string {
	return fmt.Sprintf("wall-watch: seat %s (%s) lost the same wall at %s — %s; killed: %s", d.Seat, AbbrevHome(d.Dir), d.At.UTC().Format(time.RFC3339Nano), wallWatchPaths(ms), wallWatchKilled(d))
}

// ── The backstop (ranger-base-zd4d4, design ranger-base-0qpsw D3) ──────────
//
// The dispatch watch tick runs the SAME diff as the watcher
// (wallWatchDetached) over every live bwrap seat. It can only do that with
// the watcher's launch reading in hand — the diff is by mount id, and the
// ids are the ones the seat had when its command was released — so the
// watcher writes that reading down: one record per seat, in the persona's
// gates dir beside the mounts file the launch handed it, which is a dir no
// seat may write. The watcher removes its record when it returns; a record
// whose watcher is gone is exactly what the backstop is for.
//
// Per record, per tick:
//   - no process left in the seat's mount namespace → the seat is over;
//     the record is dropped once its watcher is gone too. "The seat's"
//     namespace is the pair wallWatchNS carries and not the inode number
//     bwrap reports, which the kernel reuses: keyed on that number alone
//     this arm reads a stranger's seat as the record's own, and every arm
//     below it then acts on the stranger (ranger-base-vd9w9);
//   - a wall missing from the seat's table → D2's response, unchanged: the
//     seat is killed and the detach filed (and deduped) as the watcher
//     would have filed it;
//   - walls intact but the watcher gone → ONE bead for that seat, because a
//     detector that dies says nothing (ranger-base-7idk4's lesson), and the
//     tick keeps diffing the seat for as long as it lives;
//   - walls intact, the watcher gone, AND that seat's leader has outlived
//     its bwrap → the tick kills it (ranger-base-5k7vf, wallWatchSeatOrphaned).
//     On a seat line with no wall-unix step the watcher's own kill was the
//     seat's only lifetime bound, so a watcher that is SIGKILLed leaves the
//     seat running with nothing left to end it. This arm is that kill, one
//     tick late.
//   - either kill above did not confirm → the record is kept and marked,
//     and every later tick retries the kill instead of re-diffing or
//     re-filing, until the seat is over and its beads are told
//     (ranger-base-kzk3u, wallWatchRetryKill).

// wallWatchRecordDir is where a watcher started with this mounts file keeps
// its record: beside the mounts file, so the launch's own dir decides it and
// the sidecar still reads no config.
func wallWatchRecordDir(mounts string) string {
	return filepath.Join(filepath.Dir(mounts), "wall-watch")
}

// wallWatchRecordGlob is every record under one state dir: the gates dir of
// every persona.
func wallWatchRecordGlob(stateDir string) string {
	return filepath.Join(stateDir, "gates", "*", "wall-watch", "*.json")
}

// wallWatchNS is a mount namespace's identity, and it is a PAIR because the
// first half of it is not an identity at all (ranger-base-vd9w9).
//
// Ino is the inode number of /proc/<pid>/ns/mnt, which is what bwrap reports
// on its info fd and what every census here used to key on alone. The kernel
// frees that number when the namespace is destroyed and hands it straight
// back out: MEASURED 2026-12-27 on this box (Linux 7.2.15-1-omarchy,
// bubblewrap 0.13.1), 40 bwrap namespaces created and destroyed one at a
// time took 5 distinct inode numbers between them, one of them 19 times. So
// a record whose seat is over names, by its inode, whatever seat took the
// number next — and a tick that killed by it killed that stranger and filed
// a P1 saying its wall came off.
//
// ID is the same namespace's `mnt_ns_id`, the u64 NS_GET_MNTNS_ID
// (linux/nsfs.h) answers for an nsfs fd, from a counter the kernel does not
// hand out twice: the same 40 namespaces took 40 distinct ids, strictly
// increasing. That is the identity, and Ino is kept beside it because it is
// the cheap half — a stat of every /proc entry, no open and no ioctl — so
// the pair is read as "inode first, id only for what the inode matched".
//
// ID IS 0 WHEN THE KERNEL CANNOT ANSWER: the ioctl is Linux 6.8 and later,
// and a record written by an older posse carries no id either. Every reader
// below then falls back to the inode alone, which is the reading that has
// this defect, and says so where it decides something. Degrade loudly, as
// landedJudgeSocketWallNote does for a Landlock ABI below 9 — not silently.
type wallWatchNS struct {
	Ino uint64
	ID  uint64
}

// ns is the record's namespace as the pair it is.
func (r wallWatchRecord) ns() wallWatchNS { return wallWatchNS{Ino: r.MntNS, ID: r.MntNSID} }

// named reports whether this pair names a namespace INSTANCE, rather than a
// number the kernel may since have given away.
func (ns wallWatchNS) named() bool { return ns.Ino != 0 && ns.ID != 0 }

// wallWatchNSUnnamed is what a line says about a seat the kernel would not
// give an unreusable id for. It is one sentence in one place, so a reader
// who meets it twice meets the same words (bgSeatAbstainAccount's rule).
const wallWatchNSUnnamed = "⚠ this seat's mount namespace was identified by its inode number alone, which this kernel reuses, so the processes killed may be another seat's (ranger-base-vd9w9) — a kernel of 6.8 or later answers NS_GET_MNTNS_ID and this line does not appear"

// wallWatchNSCaveat is that sentence where it belongs and nowhere else: on a
// line that says a seat was KILLED over a record whose namespace is a number
// the kernel may since have given away. A record that names its namespace
// gets no line, which is every record on a kernel that answers, so the arms
// below are silent about the pair until silence would be the wrong answer.
func wallWatchNSCaveat(r wallWatchRecord) string {
	if r.ns().named() {
		return ""
	}
	return wallWatchNSUnnamed
}

// wallWatchRecord is one watched seat, as its watcher saw it at release.
type wallWatchRecord struct {
	Seat string `json:"seat"`
	Dir  string `json:"dir"`
	// RepoLabel is this seat's repo label, copied off the launch line's
	// --repo-label so the backstop's own filings carry what the watcher's
	// would have (ADR 0102 D6a). Omitempty, and absent from every record an
	// older posse wrote: a tick reading one of those files what it filed
	// before D6a, which is the same degradation RepoLabel itself makes.
	RepoLabel string `json:"repo_label,omitempty"`
	// WatcherPid and WatcherStart are the watcher's identity: the start time
	// (/proc/<pid>/stat field 22) is what tells a live watcher from a
	// recycled pid.
	WatcherPid   int    `json:"watcher_pid"`
	WatcherStart string `json:"watcher_start"`
	BwrapPid     int    `json:"bwrap_pid"`
	SeatPid      int    `json:"seat_pid"`
	// SeatStart is the leader's start time: SeatPid's half of exactly the
	// pair above, and for the same reason (ranger-base-vd9w9).
	SeatStart string `json:"seat_start,omitempty"`
	// MntNS and MntNSID are the seat's mount namespace, and it takes BOTH of
	// them to name one: see wallWatchNS, which is the pair.
	MntNS   uint64 `json:"mnt_namespace"`
	MntNSID uint64 `json:"mnt_namespace_id,omitempty"`
	// Watch and Base are wallWatchDetached's two inputs besides the table.
	Watch    []WallWatchMount    `json:"watch"`
	Base     map[string][]string `json:"base"`
	Released time.Time           `json:"released"`
	// OrphanFiled is the bead the backstop filed when it found this seat
	// running with its watcher gone, so it is filed once per seat.
	OrphanFiled string `json:"orphan_filed,omitempty"`
	// KillPending is the failure of a kill the tick made and could not
	// confirm, and KillBeads the beads that kill was filed or recorded on
	// (ranger-base-kzk3u). A seat whose kill did not confirm is NOT over,
	// so its record is kept and every later tick retries the kill — and
	// comments on these beads, never files again — until the seat ends.
	KillPending string   `json:"kill_pending,omitempty"`
	KillBeads   []string `json:"kill_beads,omitempty"`
}

// writeWallWatchRecord writes a record whole or not at all: a reader
// mid-write must never see half of one.
func writeWallWatchRecord(path string, r wallWatchRecord) error {
	b, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func readWallWatchRecord(path string) (wallWatchRecord, error) {
	var r wallWatchRecord
	b, err := os.ReadFile(path)
	if err != nil {
		return r, err
	}
	if err := json.Unmarshal(b, &r); err != nil {
		return r, fmt.Errorf("%s is not a wall-watch record: %v", AbbrevHome(path), err)
	}
	if r.MntNS == 0 || r.WatcherPid <= 0 {
		return r, fmt.Errorf("%s names no mount namespace or no watcher, so no seat can be found from it", AbbrevHome(path))
	}
	return r, nil
}

// wallWatchOrphanMarker is the line the dead-watcher bead carries.
func wallWatchOrphanMarker(r wallWatchRecord) string {
	return fmt.Sprintf("wall-watch gone: watcher %d of seat %s (ranger-base-0qpsw D3)", r.WatcherPid, r.Seat)
}

func wallWatchOrphanTitle(r wallWatchRecord) string {
	return fmt.Sprintf("security: the wall-watch of seat %s is gone and the seat still runs", r.Seat)
}

func wallWatchOrphanDescription(r wallWatchRecord, live []int, at time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Filed by the dispatch watch tick (ranger-base-0qpsw D3). This bwrap seat's `posse wall-watch` sidecar is no longer running, and processes in the seat's mount namespace still are. Its walls were all still up when the tick looked, so nothing has been killed.\n\n")
	fmt.Fprintf(&b, "seat: %s\nsession dir: %s\nwatcher pid: %d (gone) · bwrap pid: %d · seat pid: %d\nreleased at: %s\nfound at: %s\nstill running: %s\n",
		r.Seat, r.Dir, r.WatcherPid, r.BwrapPid, r.SeatPid,
		r.Released.UTC().Format(time.RFC3339Nano), at.UTC().Format(time.RFC3339Nano), wallWatchPidList(live))
	b.WriteString("\nWHAT THIS MEANS: from the moment the watcher ended, a host rename over one of this seat's walls is caught by the watch tick and not within 250 ms — the seat's window is the tick interval. The tick keeps diffing this seat and kills it on a detach as the watcher would have.\n")
	b.WriteString("The seat's leader is still a child of the bwrap above, so the seat ends when that bwrap does; a leader that has outlived its bwrap is killed by the tick instead (ranger-base-5k7vf).\n")
	b.WriteString("REVIEW: find what ended the watcher (it does not exit while its seat runs), and end the seat if it should not be running.\n\n")
	b.WriteString(wallWatchOrphanMarker(r))
	b.WriteByte('\n')
	return b.String()
}

// ── The dead watcher's kill (ranger-base-5k7vf) ────────────────────────────
//
// A seat whose watcher is gone AND whose leader has outlived its bwrap has
// no lifetime bound left at all. Where that is real: a host whose AppArmor
// moves bwrap's exec into another label clears the pdeathsig bwrap set
// (ranger-base-6ec6n), and a seat line with no `posse wall-unix` step —
// Landlock ABI below the signal scope — has nothing that re-arms it. The
// watcher's kill on bwrap's exit was the whole of the bound; a SIGKILLed
// watcher never makes it. So the tick does, and says KILLED where the
// dead-watcher arm says "nothing has been killed".

// wallWatchOrphanKillMarker is the line this kill's bead carries, so every
// seat the tick had to end is one search away.
func wallWatchOrphanKillMarker(r wallWatchRecord) string {
	return fmt.Sprintf("wall-watch gone and seat KILLED: watcher %d of seat %s (ranger-base-5k7vf)", r.WatcherPid, r.Seat)
}

func wallWatchOrphanKillTitle(r wallWatchRecord, d wallWatchDetach) string {
	if d.KillErr != "" {
		return fmt.Sprintf("security: seat %s outlived its wall-watch and its bwrap, and the watch tick could NOT confirm killing it", r.Seat)
	}
	return fmt.Sprintf("security: seat %s outlived its wall-watch and its bwrap, and the watch tick killed it", r.Seat)
}

// wallWatchOrphanKillLines is what the bead says about one such kill,
// whether it is the bead's own description or a comment on the bead the
// dead-watcher arm filed an earlier tick.
func wallWatchOrphanKillLines(r wallWatchRecord, d wallWatchDetach, ppid int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "seat: %s\nsession dir: %s\nwatcher pid: %d (gone) · bwrap pid: %d (no longer the leader's parent; it is now pid %d) · seat pid: %d\nreleased at: %s\nkilled at: %s\nkilled: %s\n",
		r.Seat, r.Dir, r.WatcherPid, r.BwrapPid, ppid, r.SeatPid,
		r.Released.UTC().Format(time.RFC3339Nano), d.At.UTC().Format(time.RFC3339Nano), wallWatchKilled(d))
	b.WriteString("\nWHAT THIS MEANS: the seat's leader was alive in the seat's own mount namespace with its bwrap gone, so bwrap's --die-with-parent had been cleared under it (an AppArmor exec transition does that, ranger-base-6ec6n) and this seat line has no `posse wall-unix` step to re-arm it. Its walls were all up, so nothing says they came off — what was lost is the bound on how long it could run, and the watcher that was that bound is gone.\n")
	b.WriteString("REVIEW: find what ended the watcher (it does not exit while its seat runs). If this host renders no wall-unix step, that is the Landlock ABI it reports, and every seat on it depends on the watcher staying alive.\n\n")
	b.WriteString(wallWatchOrphanKillMarker(r))
	b.WriteByte('\n')
	return b.String()
}

func wallWatchOrphanKillDescription(r wallWatchRecord, d wallWatchDetach, ppid int) string {
	return "Filed by the dispatch watch tick (ranger-base-5k7vf, over ranger-base-0qpsw D3). This bwrap seat's `posse wall-watch` sidecar is gone, its bwrap is gone, and its leader was still running — so nothing was left to end it. " + wallWatchKillSentence(d, "The tick") + "\n\n" +
		wallWatchOrphanKillLines(r, d, ppid)
}

// wallWatchOrphanKillComment is the same reading on the bead an earlier
// tick already filed for this seat's dead watcher — the one that says
// nothing has been killed, which is no longer true.
func wallWatchOrphanKillComment(r wallWatchRecord, d wallWatchDetach, ppid int) string {
	if d.KillErr != "" {
		return "The watch tick TRIED to kill this seat and could NOT confirm it ended (ranger-base-5k7vf): its leader outlived its bwrap as well, so nothing was left to end it. It may still be running — end it by hand; `killed:` below says what the kill left.\n\n" +
			wallWatchOrphanKillLines(r, d, ppid)
	}
	return "The watch tick has now KILLED this seat (ranger-base-5k7vf): its leader outlived its bwrap as well, so nothing was left to end it. The bead above says nothing had been killed, which was true when it was filed.\n\n" +
		wallWatchOrphanKillLines(r, d, ppid)
}

func wallWatchPidList(ps []int) string {
	var s []string
	for _, p := range ps {
		s = append(s, strconv.Itoa(p))
	}
	if len(s) == 0 {
		return "none"
	}
	return "pids " + strings.Join(s, " ")
}

// wallWatchKillHead opens every verdict line that reports a kill, and
// wallWatchKillSentence is the description's sentence about it. Both turn on
// KillErr for one reason (ranger-base-6r6ox): the `killed:` field has always
// said "NOT CONFIRMED" for a kill that did not confirm, but the title and the
// head of the line — what a reader sees in `bd list` and in the pane — said
// KILLED regardless, so the one P1 that most needs a human to end a seat by
// hand told them, at a glance, that it was already ended. A kill that found
// nothing left is still a seat that is over, and reads as killed.
//
// The three heads are constants because a READER of a verdict file matches
// on them (WallWatchVerdictsSay, ranger-base-oe884) — one spelling for the
// writer and the reader, so a renamed head cannot leave the reader quietly
// finding nothing.
//
// wallWatchOverHead is the third, and the only one that ANSWERS another: it
// opens the retry's verdict (wallWatchRetryKill, ranger-base-kzk3u), which
// lands in the same file as the "could NOT confirm" head it resolves. It is
// a head for the same reason the other two are. Before it the retry's block
// carried neither of them, so a file whose kill the tick had retried and
// confirmed went on reading "it may still be RUNNING, so end it by hand" —
// for the life of the file, sending the operator after a seat the tick had
// ended several ticks earlier (ranger-base-6felj). A resolution has to be
// as findable as the alarm it resolves.
const (
	wallWatchKilledHead       = "KILLED seat "
	wallWatchNotConfirmedHead = "could NOT confirm the kill of seat "
	wallWatchOverHead         = "is over — the kill an earlier tick could not confirm"
)

func wallWatchKillHead(d wallWatchDetach) string {
	if d.KillErr != "" {
		return wallWatchNotConfirmedHead + d.Seat
	}
	return wallWatchKilledHead + d.Seat
}

func wallWatchKillSentence(d wallWatchDetach, who string) string {
	if d.KillErr != "" {
		return who + " TRIED to kill the seat and could NOT confirm it ended — it may still be running, so end it by hand; `killed:` below says what the kill left."
	}
	return who + " killed the seat."
}

func wallWatchKilled(d wallWatchDetach) string {
	if d.KillErr != "" {
		return "NOT CONFIRMED — " + d.KillErr
	}
	var ps []string
	for _, p := range d.Killed {
		ps = append(ps, strconv.Itoa(p))
	}
	if len(ps) == 0 {
		return "nothing was left to kill"
	}
	return "pids " + strings.Join(ps, " ")
}

// wallWatchProbe is what the backstop asks the live process table. An
// interface so the decisions below are pinned without a seat; the Linux
// answer is wallWatchProcProbe.
type wallWatchProbe interface {
	// WatcherAlive: the record's watcher pid is running AND is the process
	// that wrote the record (same start time).
	WatcherAlive(r wallWatchRecord) bool
	// SeatPids: every live process of the seat — in its mount namespace, or
	// descended from one that is. THE RECORD'S namespace, which takes both
	// halves of wallWatchNS to name: the inode number alone is a number the
	// kernel reuses, and a census keyed on it answers about whatever seat
	// holds that number now (ranger-base-vd9w9).
	SeatPids(r wallWatchRecord) []int
	// Table: the seat's mount table, read through the first of pids that
	// still answers.
	Table(pids []int) (mountTable, error)
	// Kill: end the seat as the watcher's D2 does.
	Kill(r wallWatchRecord) (killed []int, errText string)
	// LeaderParent is the record's seat leader as the process table has it:
	// its parent pid, and whether it could be read as that leader at all —
	// running, in the record's mount namespace, and the process the record
	// calls the leader (wallWatchLeaderLive's checks, so a reaped and
	// recycled pid reads false, and so does a live stranger that took the
	// namespace's freed inode number — ranger-base-vd9w9). It READS and
	// decides nothing; wallWatchSeatOrphaned is the decision.
	LeaderParent(r wallWatchRecord) (ppid int, ok bool)
}

// wallWatchSeatOrphaned: has this seat outlived its bwrap? Its leader is
// alive in the seat's own mount namespace and its parent is NOT the bwrap
// the watcher started, so it has been reparented and bwrap cannot end it.
// With the watcher gone too, that is a seat nothing bounds (ranger-base-5k7vf).
//
// POSITIVE EVIDENCE ON BOTH COUNTS, as the watcher's own gate is
// (wallWatchLeaderLive, ranger-base-xxtmo): a record naming no bwrap buys no
// kill, because the comparison that would say "reparented" cannot be made
// against it. The error direction is the safe one either way — a parent that
// still reads as the record's bwrap leaves the seat alone, which is what
// every tick before this did.
func wallWatchSeatOrphaned(r wallWatchRecord, p wallWatchProbe) (ppid int, orphaned bool) {
	ppid, ok := p.LeaderParent(r)
	if !ok || r.BwrapPid <= 0 {
		return ppid, false
	}
	return ppid, ppid != r.BwrapPid
}

// wallWatchBackstop is one tick of D3 over every record under stateDir. It
// returns the lines worth printing; a tick that found every seat holding
// its walls under a live watcher returns none.
func wallWatchBackstop(stateDir string, st wallWatchStore, lock string, now func() time.Time, p wallWatchProbe) []string {
	paths, err := filepath.Glob(wallWatchRecordGlob(stateDir))
	if err != nil {
		return []string{fmt.Sprintf("⛨ wall-watch backstop: cannot list the seat records (%v) — no bwrap seat was checked this tick", err)}
	}
	var out []string
	for _, path := range paths {
		r, err := readWallWatchRecord(path)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				continue // its watcher returned between the glob and the read
			}
			out = append(out, fmt.Sprintf("⛨ wall-watch backstop: %v — that seat is NOT checked", err))
			continue
		}
		alive := p.WatcherAlive(r)
		pids := p.SeatPids(r)
		if r.KillPending != "" {
			// An earlier tick condemned this seat and its kill did not
			// confirm (ranger-base-kzk3u). Nothing is re-diffed or re-filed:
			// the seat is killed again, or found over, and its beads told.
			out = append(out, wallWatchRetryKill(path, r, alive, pids, st, now, p)...)
			continue
		}
		if len(pids) == 0 {
			// The seat is over. A watcher still alive owns its record and
			// removes it on its way out; a dead one cannot.
			if !alive {
				_ = os.Remove(path)
			}
			continue
		}
		t, terr := p.Table(pids)
		if terr != nil {
			if len(p.SeatPids(r)) == 0 {
				continue // it ended between the census and the read
			}
			out = append(out, fmt.Sprintf("⛨ wall-watch backstop: cannot read seat %s's mount table (%v) — its walls are NOT checked this tick", r.Seat, terr))
			continue
		}
		if gone := wallWatchDetached(r.Watch, r.Base, t); len(gone) > 0 {
			d := wallWatchDetach{Seat: r.Seat, Dir: r.Dir, RepoLabel: r.RepoLabel, BwrapPid: r.BwrapPid, SeatPid: r.SeatPid, At: now(), Missing: gone}
			d.Backstop = fmt.Sprintf("its watcher (pid %d) was gone", r.WatcherPid)
			if alive {
				d.Backstop = fmt.Sprintf("its watcher (pid %d) was alive and had not acted", r.WatcherPid)
			}
			d.Killed, d.KillErr = p.Kill(r)
			// Every line below goes to the seat's verdict file as well as
			// to this tick's output, and to the file first
			// (ranger-base-pfcci). The tick's output is the dispatch
			// session's scrollback, which the seat this is about has no
			// part of: a reader who comes to the seat finds it here.
			v := &wallWatchSaid{Path: wallWatchVerdictPath(path), Pane: func(s string) { out = append(out, s) }}
			v.note(wallWatchVerdictHeader(d))
			v.say("⛨ wall-watch backstop: %s — the wall over %s came off; %s (ranger-base-0qpsw D3)", wallWatchKillHead(d), wallWatchPaths(gone), d.Backstop)
			if c := wallWatchNSCaveat(r); c != "" {
				v.say("  %s", c)
			}
			if d.KillErr != "" {
				v.say("  killed: %s", wallWatchKilled(d))
			}
			filed, commented, ferr := fileWallWatchDetach(st, d, now(), lock)
			if filed != "" {
				v.say("  filed %s", filed)
			}
			for _, id := range commented {
				v.say("  recorded on %s (the same path, inside ten minutes)", id)
			}
			if ferr != nil {
				v.say("  ⚠ the record is incomplete: %v — this line is the record", ferr)
			}
			if d.KillErr != "" {
				beads := commented
				if filed != "" {
					beads = append([]string{filed}, commented...)
				}
				wallWatchKeepUnconfirmed(v, path, r, d, beads, st)
			} else if !alive {
				_ = os.Remove(path)
			}
			v.close()
			continue
		}
		if alive {
			continue
		}
		// THE WATCHER IS GONE AND EVERY WALL IS UP. Two seats look like
		// this and only one of them is still bounded: one whose leader is
		// still a child of its bwrap, which ends when that bwrap does, and
		// one whose leader has been reparented — its pdeathsig cleared by
		// an AppArmor exec transition, no wall-unix step to re-arm it, its
		// bwrap gone and the watcher that would have killed it the very
		// thing this arm has just found missing. Nothing bounds that seat,
		// so the tick does (ranger-base-5k7vf).
		//
		// BEFORE the OrphanFiled check, deliberately: a seat can be found
		// in the bounded shape on one tick and the unbounded one on a
		// later tick, and that is the tick that must kill it. The bead this
		// seat already has is commented rather than filed twice.
		if ppid, orphaned := wallWatchSeatOrphaned(r, p); orphaned {
			d := wallWatchDetach{Seat: r.Seat, Dir: r.Dir, RepoLabel: r.RepoLabel, BwrapPid: r.BwrapPid, SeatPid: r.SeatPid, At: now()}
			d.Killed, d.KillErr = p.Kill(r)
			// The verdict file first, for the detach arm's reason
			// (ranger-base-pfcci): this seat's pane went with its watcher,
			// and the tick's output is a dispatch session's scrollback the
			// seat has no part of.
			v := &wallWatchSaid{Path: wallWatchVerdictPath(path), Pane: func(s string) { out = append(out, s) }}
			v.note(wallWatchOrphanVerdictHeader(r, d.At))
			v.say("⛨ wall-watch backstop: %s — its watcher (pid %d) is gone and its leader (pid %d) outlived its bwrap (pid %d; its parent is now pid %d), so nothing bounded it (ranger-base-5k7vf); killed %s",
				wallWatchKillHead(d), r.WatcherPid, r.SeatPid, r.BwrapPid, ppid, wallWatchKilled(d))
			if c := wallWatchNSCaveat(r); c != "" {
				v.say("  %s", c)
			}
			var beads []string
			if r.OrphanFiled != "" {
				if cerr := st.Comment(r.Dir, r.OrphanFiled, wallWatchOrphanKillComment(r, d, ppid), VerifyActor); cerr != nil {
					v.say("  ⚠ %s still says nothing was killed (%v) — this line is the record", r.OrphanFiled, cerr)
				} else {
					v.say("  recorded on %s, which this seat's dead watcher already has", r.OrphanFiled)
				}
				// Its bead either way: it names this seat, and a later
				// tick's word on the kill belongs there.
				beads = []string{r.OrphanFiled}
			} else if id, cerr := st.Create(r.Dir, BdNew{
				Title:       wallWatchOrphanKillTitle(r, d),
				Description: wallWatchOrphanKillDescription(r, d, ppid),
				// The record's repo label (ADR 0102 D6a) — the one the
				// seat's own watcher would have filed under, which is why
				// it is written into the record at launch.
				Labels:   labelsWith(labelsOf(verifySkipSecurityLabel), r.RepoLabel),
				Priority: "1",
				Type:     "bug",
				Actor:    VerifyActor,
			}); cerr != nil || id == "" {
				v.say("  ⚠ the kill could not be filed (%v) — this line is the record", cerr)
			} else {
				v.say("  filed %s", id)
				beads = []string{id}
			}
			if d.KillErr != "" {
				wallWatchKeepUnconfirmed(v, path, r, d, beads, st)
			} else {
				// The watcher that owns this record is gone and the seat
				// it named is over, so nothing will come back to it.
				_ = os.Remove(path)
			}
			v.close()
			continue
		}
		if r.OrphanFiled != "" {
			continue
		}
		// Walls intact, watcher gone, the leader still its bwrap's child:
		// say so once for this seat.
		id, cerr := st.Create(r.Dir, BdNew{
			Title:       wallWatchOrphanTitle(r),
			Description: wallWatchOrphanDescription(r, pids, now()),
			// The record's repo label (ADR 0102 D6a), as the kill arm above.
			Labels:   labelsWith(labelsOf(verifySkipSecurityLabel), r.RepoLabel),
			Priority: "1",
			Type:     "bug",
			Actor:    VerifyActor,
		})
		if cerr != nil || id == "" {
			line := fmt.Sprintf("⛨ wall-watch backstop: seat %s runs with its watcher (pid %d) gone, and the bead could not be filed (%v) — this line is the record; the tick keeps diffing the seat", r.Seat, r.WatcherPid, cerr)
			// The same double failure the verdict file exists for, so it
			// gets a durable copy too — ONCE per seat, because this arm
			// repeats every tick for as long as the store is down
			// (ranger-base-pfcci).
			vp := wallWatchOrphanVerdictPath(path)
			if werr := writeWallWatchVerdictOnce(vp, wallWatchOrphanVerdictHeader(r, now())+"\n"+line+"\n"); werr != nil {
				line += fmt.Sprintf(" (⚠ and it could not be written to %s either: %v — this line really is all there is)", AbbrevHome(vp), werr)
			}
			out = append(out, line)
			continue
		}
		r.OrphanFiled = id
		line := fmt.Sprintf("⛨ wall-watch backstop: seat %s runs with its watcher (pid %d) gone — filed %s; the tick keeps diffing the seat", r.Seat, r.WatcherPid, id)
		if werr := writeWallWatchRecord(path, r); werr != nil {
			line += fmt.Sprintf(" (⚠ could not mark the record filed, %v — the next tick files again)", werr)
		}
		out = append(out, line)
	}
	return out
}

// ── A kill that did not confirm (ranger-base-kzk3u) ────────────────────────
//
// Both of the backstop's kill arms used to drop the seat's record once they
// had acted — the detach arm when the watcher was dead, the orphan arm
// always — on the reading that a killed seat is over. A kill that did NOT
// confirm leaves a seat that is not over, and with its record gone no later
// tick read its mount table or tried again: the P1 was the only trace left,
// and nothing ever came back to say whether the seat ended. So the record
// is kept, marked, and every tick after retries the kill and tells the
// beads it already has — one comment when the seat is finally over, none
// for each failed retry, which would be a comment per tick.

// wallWatchKeepUnconfirmed marks the record of a seat whose kill did not
// confirm, so the next tick retries it, and says so on its beads.
func wallWatchKeepUnconfirmed(v *wallWatchSaid, path string, r wallWatchRecord, d wallWatchDetach, beads []string, st wallWatchStore) {
	r.KillPending = d.KillErr
	r.KillBeads = beads
	if err := writeWallWatchRecord(path, r); err != nil {
		v.say("  ⚠ the kill did not confirm and the seat's record could not be marked for a retry (%v) — no later tick is sure to try again; end seat %s by hand", err, r.Seat)
		return
	}
	v.say("  the kill did not confirm, so the seat's record is kept and every tick retries the kill until the seat is over (ranger-base-kzk3u)")
	for _, id := range beads {
		if err := st.Comment(r.Dir, id, wallWatchRetryNote(r), VerifyActor); err != nil {
			v.say("  ⚠ %s does not say the tick is retrying (%v)", id, err)
		}
	}
}

func wallWatchRetryNote(r wallWatchRecord) string {
	return fmt.Sprintf("wall-watch: the kill of seat %s (%s) did not confirm, so the watch tick keeps the seat's record and retries the kill every tick (ranger-base-kzk3u). A later comment here says when the seat is over; until one does, treat it as running.", r.Seat, AbbrevHome(r.Dir))
}

// wallWatchRetryKill is one tick over a seat an earlier tick condemned and
// could not confirm ended: kill it again, or find it over, and drop the
// record only once its beads have been told.
func wallWatchRetryKill(path string, r wallWatchRecord, alive bool, pids []int, st wallWatchStore, now func() time.Time, p wallWatchProbe) []string {
	var out []string
	var what string
	if len(pids) == 0 {
		what = fmt.Sprintf("seat %s %s (%s) is confirmed by its mount namespace being empty", r.Seat, wallWatchOverHead, r.KillPending)
	} else {
		d := wallWatchDetach{Seat: r.Seat, Dir: r.Dir, BwrapPid: r.BwrapPid, SeatPid: r.SeatPid, At: now()}
		d.Killed, d.KillErr = p.Kill(r)
		if d.KillErr != "" {
			// Pane only: this repeats every tick for as long as the seat
			// survives, and the verdict file and the beads already carry
			// the first failure.
			line := fmt.Sprintf("⛨ wall-watch backstop: seat %s is still running after a kill that did not confirm — retried, killed: %s; the next tick retries again (ranger-base-kzk3u)", r.Seat, wallWatchKilled(d))
			r.KillPending = d.KillErr
			if werr := writeWallWatchRecord(path, r); werr != nil {
				line += fmt.Sprintf(" (⚠ could not update the record, %v)", werr)
			}
			return append(out, line)
		}
		what = fmt.Sprintf("seat %s %s (%s) was retried, and this one did: killed %s", r.Seat, wallWatchOverHead, r.KillPending, wallWatchKilled(d))
	}
	v := &wallWatchSaid{Path: wallWatchVerdictPath(path), Pane: func(s string) { out = append(out, s) }}
	v.say("⛨ wall-watch backstop: %s (ranger-base-kzk3u)", what)
	// This arm re-censuses from the same record on EVERY tick while
	// KillPending is set, so a record whose namespace is a reusable number
	// repeats whatever that number names (ranger-base-vd9w9): once per tick,
	// not once. The pair is what ends that; where there is no pair, the line
	// says so every time the arm acts, which is the same frequency.
	if c := wallWatchNSCaveat(r); c != "" && len(pids) > 0 {
		v.say("  %s", c)
	}
	var unsaid []string
	for _, id := range r.KillBeads {
		if err := st.Comment(r.Dir, id, "wall-watch: "+what+". The tick has stopped retrying it.", VerifyActor); err != nil {
			v.say("  ⚠ %s still says the kill did not confirm (%v) — the record is kept and the next tick tells it again", id, err)
			unsaid = append(unsaid, id)
			continue
		}
		v.say("  recorded on %s", id)
	}
	if len(r.KillBeads) == 0 {
		v.say("  no bead holds the kill that did not confirm — this line is the record")
	}
	v.close()
	if len(unsaid) > 0 {
		r.KillBeads = unsaid
		if werr := writeWallWatchRecord(path, r); werr != nil {
			out = append(out, fmt.Sprintf("  ⚠ could not update the record (%v)", werr))
		}
		return out
	}
	if !alive {
		_ = os.Remove(path)
		return out
	}
	// A live watcher owns its record and removes it on its way out; it
	// only stops being one the tick retries.
	r.KillPending, r.KillBeads = "", nil
	if werr := writeWallWatchRecord(path, r); werr != nil {
		out = append(out, fmt.Sprintf("  ⚠ could not clear the record's retry mark (%v) — the next tick says this again", werr))
	}
	return out
}

// ── The verdict file (ranger-base-pfcci) ──────────────────────────────────
//
// The watcher SAYS its verdict — three lines on the respond path above —
// and says it to the pane. Since ranger-base-1l1en exec'd every launch
// line the watcher IS the pane's process, so when it returns the block
// closes and the scrollback goes with it, that instant: MEASURED
// 2026-11-15 on this box (rex 0.0.1794069975-g6c6689, scratch server), a
// `rex capture` of a returned watcher's block answers `block target "<id>"
// not found`.
//
// On the happy path nothing is lost — the filed bead is the record and it
// is durable. What this file exists for is the double failure the third
// line was WRITTEN for: the wall came off AND bd could not be written, so
// the only remaining copy of the reason was the pane. Before
// ranger-base-1l1en an operator could read it there; now there is nothing
// to read.
//
// WHERE: beside the seat's backstop record, under a name the backstop's
// `*.json` glob does not match — so neither the watcher's own clean return
// nor a backstop tick removes it. NOTHING removes it. A detach is a P1
// security event and the operator who reads it is the one who takes it.
// `posse gates <persona>` prints a persona's; `posse peek` names them when
// the pane it was asked for is not there.
//
// A render that is not a live launch writes its mounts file somewhere
// other than the gates dir (renderBwrapWall's `dest`), so a verdict from
// such a watcher lands beside THAT file and the readers below never glob
// it. That is the right answer: they report what this instance's seats
// did, and a probe's temp dir is not a seat.

// wallWatchVerdictPath is the verdict beside one seat's record.
func wallWatchVerdictPath(record string) string {
	return strings.TrimSuffix(record, ".json") + ".verdict"
}

// wallWatchOrphanVerdictPath is the dead-watcher arm's own file, separate
// because that arm repeats (see writeWallWatchVerdictOnce).
func wallWatchOrphanVerdictPath(record string) string {
	return strings.TrimSuffix(record, ".json") + ".orphan.verdict"
}

// wallWatchVerdictGlob is every verdict under one state dir: the gates dir
// of every persona, which is wallWatchRecordGlob's own reach.
func wallWatchVerdictGlob(stateDir string) string {
	return filepath.Join(stateDir, "gates", "*", "wall-watch", "*.verdict")
}

// wallWatchVerdictHeader opens one detection's block with what the lines
// under it do not carry: the session dir and the pids. File-only — the
// reader at the pane has all of it in front of them already, and the point
// of this change is that the file must stand alone when they do not.
func wallWatchVerdictHeader(d wallWatchDetach) string {
	return fmt.Sprintf("── posse wall-watch verdict · %s · seat %s · dir %s · bwrap pid %d · seat pid %d",
		d.At.UTC().Format(time.RFC3339Nano), d.Seat, d.Dir, d.BwrapPid, d.SeatPid)
}

// wallWatchRefusedVerdictHeader opens the block of a REFUSAL — a watcher that
// would not release the seat, or killed it before its command ran, or could
// not see it any more (ranger-base-r9slg). Its own header because the detach
// one's pids are the thing it cannot always carry: at the first of those
// refusals there is no bwrap and no seat, and a header printing 0 for either
// is a number a reader would try to look up. They are named as they become
// known and left out until then.
func wallWatchRefusedVerdictHeader(seat, dir string, watcher, bwrapPid, seatPid int, at time.Time) string {
	s := fmt.Sprintf("── posse wall-watch verdict · %s · seat %s · dir %s · watcher pid %d",
		at.UTC().Format(time.RFC3339Nano), seat, dir, watcher)
	if bwrapPid > 0 {
		s += fmt.Sprintf(" · bwrap pid %d", bwrapPid)
	}
	if seatPid > 0 {
		s += fmt.Sprintf(" · seat pid %d", seatPid)
	}
	return s
}

func wallWatchOrphanVerdictHeader(r wallWatchRecord, at time.Time) string {
	return fmt.Sprintf("── posse wall-watch verdict · %s · seat %s · dir %s · watcher pid %d (gone) · seat pid %d",
		at.UTC().Format(time.RFC3339Nano), r.Seat, r.Dir, r.WatcherPid, r.SeatPid)
}

// appendWallWatchVerdict adds one line. The caller says on the pane that it
// failed (wallWatchSaid.close), which is the honest degraded answer and all
// that is left.
func appendWallWatchVerdict(path, line string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	if _, err := f.WriteString(line + "\n"); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// writeWallWatchVerdictOnce writes a verdict that must not repeat. The
// backstop's dead-watcher arm runs on EVERY tick for as long as the store
// is down, and this is a record and not a log: a file already there is an
// earlier tick's copy of the same fact and is left alone.
func writeWallWatchVerdictOnce(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if errors.Is(err, os.ErrExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if _, err := f.WriteString(text); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// wallWatchSaid is one detection's lines, written to the durable file and
// said on the pane — THE FILE FIRST, because the pane may not outlive the
// next line.
type wallWatchSaid struct {
	Path string
	Pane func(string)
	// Err is the first write that failed. Said once, by close.
	Err error
}

// note writes one line to the durable file alone.
func (v *wallWatchSaid) note(line string) {
	if v.Err == nil && v.Path != "" {
		v.Err = appendWallWatchVerdict(v.Path, line)
	}
}

// say writes one line to the durable file and then to the pane.
func (v *wallWatchSaid) say(format string, a ...any) {
	line := fmt.Sprintf(format, a...)
	v.note(line)
	v.Pane(line)
}

// close says on the pane that the durable copy was not written — the one
// case where the pane is the record again, and the reader has to be told
// that it is.
func (v *wallWatchSaid) close() {
	if v.Err != nil {
		v.Pane(fmt.Sprintf("⚠ this verdict could not be written to %s (%v) — the line above is the only copy, and it goes with this pane (ranger-base-pfcci)", AbbrevHome(v.Path), v.Err))
	}
}

// WallWatchVerdict is one verdict file as a reader finds it.
type WallWatchVerdict struct {
	Path string
	Seat string // the persona whose gates dir it sits under
	At   time.Time
	Text string
}

// WallWatchVerdicts is every verdict this state dir holds, oldest first.
// seat != "" narrows it to one persona.
func (a *App) WallWatchVerdicts(seat string) []WallWatchVerdict {
	return readWallWatchVerdicts(a.StateDir, seat)
}

func readWallWatchVerdicts(stateDir, seat string) []WallWatchVerdict {
	paths, err := filepath.Glob(wallWatchVerdictGlob(stateDir))
	if err != nil {
		return nil
	}
	var out []WallWatchVerdict
	for _, p := range paths {
		// <state>/gates/<persona>/wall-watch/<pid>.verdict
		s := filepath.Base(filepath.Dir(filepath.Dir(p)))
		if seat != "" && s != seat {
			continue
		}
		v := WallWatchVerdict{Path: p, Seat: s}
		if fi, serr := os.Stat(p); serr == nil {
			v.At = fi.ModTime()
		}
		b, rerr := os.ReadFile(p)
		// SAID AND NOT SKIPPED: a verdict that is on disk and cannot be
		// read is the one thing a reader of this surface must not be told
		// is absent.
		if rerr != nil {
			v.Text = "⚠ this verdict is on disk and could not be read: " + rerr.Error()
		} else {
			v.Text = strings.TrimRight(string(b), "\n")
		}
		out = append(out, v)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].At.Equal(out[j].At) {
			return out[i].Path < out[j].Path
		}
		return out[i].At.Before(out[j].At)
	})
	return out
}

// ── What a reader may assert over a verdict it did not write ──────────────
//
// A verdict file is prose for the human who comes to a seat after its pane
// is gone, and the two readers of it — `posse gates <persona>` and `posse
// peek` — put ONE line over a persona's whole set. That line said "a seat
// of this persona was KILLED for a wall that came off" over every verdict
// on disk, whatever each one said (ranger-base-oe884). Since
// ranger-base-6r6ox a kill that did not confirm opens its line with "could
// NOT confirm the kill of seat X", so the summary asserted the opposite of
// the body it was summarizing — on the one reading whose whole point is
// that a human has to go and end that seat by hand. A verdict that reports
// a REFUSAL (ranger-base-r9slg) names no kill at all and was reported as a
// kill too, as is one that is on disk and could not be read.
//
// So the summary counts what each text SAYS and asserts nothing else. The
// key is the writer's own head strings (the three constants beside
// wallWatchKillHead), and the pin is a round trip through a tick that
// really detached rather than a hand-written fixture: a head the reader no
// longer finds reds it.
//
// And the reading of a file is the LAST thing it says about the kill, not
// the union of everything it says (ranger-base-6felj). appendWallWatchVerdict
// appends, so a file holds every block its watcher wrote in the order they
// happened, and one block can ANSWER an earlier one: since
// ranger-base-kzk3u a tick retries a kill that did not confirm and writes
// wallWatchOverHead when the seat is finally over. Under the Contains rule
// this reader was written with, that resolution was invisible — a file that
// held both heads took "the louder reading", which was right for the two
// independent events it was written for (a refusal and then a detach,
// neither of which answers the other) and wrong for the one it was not:
// the alarm outlived its own answer for the life of the file.

// wallWatchReading is what one verdict file's text says became of its seat.
type wallWatchReading int

const (
	// wallWatchReadsNoKill: no head at all — a refusal (ranger-base-r9slg),
	// or a verdict that is on disk and could not be read.
	wallWatchReadsNoKill wallWatchReading = iota
	wallWatchReadsKilled
	wallWatchReadsNotConfirmed
)

// wallWatchVerdictSays is what one verdict's text reports: the reading of
// its LAST head, so a retry that confirmed the seat over reads as killed
// and a fresh unconfirmed kill after one still reads as unconfirmed.
func wallWatchVerdictSays(text string) wallWatchReading {
	// A seat the tick found over after a kill it could not confirm is a
	// seat that is over, and reads as killed — the same reading
	// wallWatchKillHead gives a kill that found nothing left.
	last := wallWatchReadsNoKill
	at := -1
	for _, c := range []struct {
		head string
		says wallWatchReading
	}{
		{wallWatchKilledHead, wallWatchReadsKilled},
		{wallWatchNotConfirmedHead, wallWatchReadsNotConfirmed},
		{wallWatchOverHead, wallWatchReadsKilled},
	} {
		if i := strings.LastIndex(text, c.head); i > at {
			at, last = i, c.says
		}
	}
	return last
}

// WallWatchVerdictsSay is the clause a reader may put over a set of
// verdicts: what their text says became of the seats, the three readings
// counted apart. "" for an empty set — each caller has its own line for
// the nothing-on-disk case, and they do not read alike.
func WallWatchVerdictsSay(vs []WallWatchVerdict) string {
	var killed, notConfirmed, noKill int
	for _, v := range vs {
		switch wallWatchVerdictSays(v.Text) {
		case wallWatchReadsNotConfirmed:
			notConfirmed++
		case wallWatchReadsKilled:
			killed++
		default:
			noKill++
		}
	}
	// One reading over the whole set reads as a sentence; more than one is
	// counted, because the counts are the whole of what a reader needs.
	switch {
	case len(vs) == 0:
		return ""
	case killed == len(vs):
		return "a seat was KILLED for a wall that came off (ranger-base-0qpsw D2)"
	case notConfirmed == len(vs):
		return "a wall came off and the kill of the seat could NOT be confirmed (ranger-base-0qpsw D2) — it may still be RUNNING, so end it by hand"
	case noKill == len(vs):
		return "no kill is reported — a watcher that refused to start its seat (ranger-base-r9slg), or a verdict that could not be read"
	}
	var says []string
	if killed > 0 {
		says = append(says, fmt.Sprintf("%d report a seat KILLED for a wall that came off (ranger-base-0qpsw D2)", killed))
	}
	if notConfirmed > 0 {
		says = append(says, fmt.Sprintf("%d could NOT confirm the kill, so that seat may still be RUNNING — end it by hand", notConfirmed))
	}
	if noKill > 0 {
		says = append(says, fmt.Sprintf("%d report no kill at all (a watcher that refused to start its seat, or a verdict that could not be read)", noKill))
	}
	return strings.Join(says, "; ")
}

// WallWatchVerdictNotice is what `posse peek` adds when the pane it was
// asked to read is not there. A seat whose wall came off was killed — or
// the kill was tried and not confirmed — and its pane closed with the
// watcher, so "no such session" and "block target not found" are both what
// an operator sees when the reason is on disk and nowhere else. "" when
// there is no verdict.
//
// With a persona it prints the newest verdict in full; with none it prints
// the count and the path and nothing more, because peek is also what an
// operator types at a session name they mistyped, and a stranger persona's
// month-old detach must not bury that error.
func (a *App) WallWatchVerdictNotice(seat string) string {
	vs := a.WallWatchVerdicts(seat)
	if len(vs) == 0 {
		return ""
	}
	last := vs[len(vs)-1]
	if seat == "" {
		return fmt.Sprintf("posse wall-watch has %d verdict(s) on disk — %s. The pane closes with the watcher, so the reason is in those files and in no scrollback (ranger-base-pfcci) — newest %s; `posse gates <persona>` prints a persona's in full.",
			len(vs), WallWatchVerdictsSay(vs), AbbrevHome(last.Path))
	}
	var b strings.Builder
	fmt.Fprintf(&b, "posse wall-watch has %d verdict(s) on disk for %s — %s. The pane closes with the watcher, so this is the reason and there is no scrollback left to read (ranger-base-pfcci). The most recent, %s:",
		len(vs), seat, WallWatchVerdictsSay(vs), AbbrevHome(last.Path))
	for _, ln := range strings.Split(last.Text, "\n") {
		b.WriteString("\n  " + ln)
	}
	if len(vs) > 1 {
		fmt.Fprintf(&b, "\n`posse gates %s` prints all %d.", seat, len(vs))
	}
	return b.String()
}
