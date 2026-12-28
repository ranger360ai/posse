//go:build linux

package posse

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/unix"
)

// RunWallWatch is the sidecar's entry point: it returns the exit code the
// pane should see — bwrap's own when the seat ends by itself.
func RunWallWatch(argv []string, stderr io.Writer) int {
	o, err := parseWallWatchArgv(argv)
	if err != nil {
		fmt.Fprintln(stderr, "posse:", err)
		return 2
	}
	// fd 3 is the args file the pane shell opened for bwrap.
	args := os.NewFile(3, "bwrap.args")
	var st unix.Stat_t
	if args == nil || unix.Fstat(3, &st) != nil {
		fmt.Fprintln(stderr, "posse: wall-watch: fd 3 is not open — the launch line opens the bwrap args file there (3<'…/bwrap.args')")
		return 2
	}
	return runWallWatch(wallWatchRun{
		Opts: o, Args: args,
		Stdin: os.Stdin, Stdout: os.Stdout, Stderr: stderr,
		Store: NewBd(), Lock: wallWatchLockPath(),
		Signals: true,
	})
}

type bwrapInfo struct {
	ChildPid     int    `json:"child-pid"`
	MntNamespace uint64 `json:"mnt-namespace"`
}

func runWallWatch(r wallWatchRun) int {
	say := func(format string, a ...any) { fmt.Fprintf(r.Stderr, "posse wall-watch: "+format+"\n", a...) }
	now := r.Now
	if now == nil {
		now = time.Now
	}
	if r.PollInterval == 0 {
		r.PollInterval = wallWatchInterval
	}
	// The two files this watcher keeps beside its mounts file: the backstop's
	// record (written at the release, far below) and the durable verdict
	// (ranger-base-pfcci). Both paths are composed from the mounts file and
	// this pid, which are known at entry — nothing below decides them — so
	// they are settled HERE, ahead of every refusal.
	//
	// AHEAD OF EVERY REFUSAL, and that is ranger-base-r9slg. The nine lines
	// below that end the seat — or run it where nobody can see it — printed
	// to the PANE alone, and since ranger-base-1l1en that pane closes with
	// this process: a seat refused on one of them left the operator a seat
	// that vanished with the reason nowhere, which is the same loss
	// ranger-base-pfcci exists to close, one branch over. pfcci scoped itself
	// to the respond path's say() lines and the backstop's equivalent, so
	// these were residual rather than an escape.
	self := os.Getpid()
	record := filepath.Join(wallWatchRecordDir(r.Opts.Mounts), strconv.Itoa(self)+".json")
	verdict := wallWatchVerdictPath(record)
	// The pids are named in the header as they become known: at the first
	// refusal there is no bwrap and no seat, and a header printing 0 for
	// either is a number a reader would try to look up.
	bwrapPid, seatPid := 0, 0
	// refuse says one line to the durable verdict and then to the pane, in
	// that order and for respond()'s reason: the pane may not outlive the
	// next line. One line per refusal, each its own block — the header
	// carries the seat, the dir and the when, so the file stands alone for a
	// reader who comes to it after the pane is gone.
	refuse := func(format string, a ...any) {
		v := &wallWatchSaid{Path: verdict, Pane: func(s string) { say("%s", s) }}
		v.note(wallWatchRefusedVerdictHeader(r.Opts.Seat, r.Opts.Dir, self, bwrapPid, seatPid, now()))
		v.say(format, a...)
		v.close()
	}
	b, err := os.ReadFile(r.Opts.Mounts)
	if err != nil {
		refuse("cannot read the walls to hold this seat to (%v) — refusing to start the seat unwatched (ranger-base-0qpsw D1)", err)
		return 2
	}
	watch, err := parseWallWatchMounts(b)
	if err != nil {
		refuse("%v — refusing to start the seat unwatched", err)
		return 2
	}

	// The two pipe failures are refusals like every other one here: no seat
	// starts, and the bead ranger-base-r9slg listed nine lines rather than
	// eleven only because these two say less. A reader who finds a pane that
	// closed with nothing needs the same file either way.
	infoR, infoW, err := os.Pipe()
	if err != nil {
		refuse("pipe: %v — refusing to start the seat unwatched", err)
		return 2
	}
	blockR, blockW, err := os.Pipe()
	if err != nil {
		refuse("pipe: %v — refusing to start the seat unwatched", err)
		return 2
	}
	bw := wallWatchBwrapArgv(r.Opts.Bwrap)
	cmd := exec.Command(bw[0], bw[1:]...)
	if r.Stdin != nil {
		cmd.Stdin = r.Stdin
	}
	cmd.Stdout, cmd.Stderr = r.Stdout, r.Stderr
	cmd.ExtraFiles = []*os.File{r.Args, infoW, blockR} // fds 3, 4, 5
	var sigs chan os.Signal
	if r.Signals {
		// The tty's own signals reach bwrap and the seat directly — they
		// share this process group — so the watcher only keeps them from
		// ending ITSELF. A handled signal, not an ignored one: SIG_IGN would
		// be inherited across bwrap's exec into the seat. Registered before
		// the start so none lands in between and ends the watcher alone.
		sigs = make(chan os.Signal, 4)
		signal.Notify(sigs, syscall.SIGINT, syscall.SIGQUIT, syscall.SIGTERM, syscall.SIGHUP)
		defer signal.Stop(sigs)
	}
	if err := cmd.Start(); err != nil {
		refuse("cannot start bwrap: %v", err)
		return 2
	}
	bwrapPid = cmd.Process.Pid
	// From here on every return hands the terminal back to the pane's shell,
	// which is OUTSIDE the cage, so whatever was typed at the seat and not
	// read by it goes with nobody (ranger-base-heypq).
	defer wallWatchDiscardTyped(r.Stdin)
	infoW.Close()
	blockR.Close()
	if sigs != nil {
		// A TERM or HUP aimed at the watcher alone (a pane teardown, an
		// operator's kill of the pane pid) is passed on to bwrap, so the seat
		// ends with its line instead of outliving the watcher's exit.
		proc := cmd.Process
		go func() {
			for s := range sigs {
				if s == syscall.SIGTERM || s == syscall.SIGHUP {
					_ = proc.Signal(s)
				}
			}
		}()
	}
	done := make(chan int, 1)
	go func() {
		err := cmd.Wait()
		code := 0
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
			if ws, ok := ee.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
				code = 128 + int(ws.Signal())
			}
		} else if err != nil {
			code = 1
		}
		done <- code
	}()

	var info bwrapInfo
	derr := json.NewDecoder(infoR).Decode(&info)
	infoR.Close()
	if derr != nil || info.ChildPid <= 0 {
		// bwrap failed before it had a seat (a bad args file, a refused
		// namespace). Its own stderr already said why.
		blockW.Close()
		return <-done
	}
	d := wallWatchDetach{Seat: r.Opts.Seat, Dir: r.Opts.Dir, RepoLabel: r.Opts.RepoLabel, BwrapPid: cmd.Process.Pid, SeatPid: info.ChildPid}
	seatPid = info.ChildPid // every refusal below this line can name it
	// The seat's namespace as the PAIR, read once here and used by every
	// census below (wallWatchNS, ranger-base-vd9w9). bwrap reports the inode
	// number on its info fd and nothing else; the id comes from the kernel,
	// through the child, which exists from the clone that made the namespace.
	// This watcher's own censuses cannot meet a recycled number — their seat
	// is this process's unreaped grandchild — but the record written from it
	// far below outlives all three, and that is the reader the pair is for.
	seatNS := wallWatchSeatNS(info.ChildPid, info.MntNamespace)

	respond := func(missing []WallWatchMount, atLaunch bool) int {
		d.At, d.Missing, d.AtLaunch = now(), missing, atLaunch
		d.Killed, d.KillErr = wallWatchKill(cmd.Process.Pid, seatNS)
		blockW.Close()
		<-done
		// EVERY LINE TO THE FILE FIRST, then to the pane: this process IS
		// the pane since ranger-base-1l1en, so the pane closes the moment
		// this function returns and takes its scrollback with it. The
		// third line below is the one that exists for the case where bd
		// could not be written, and the pane was the only other copy.
		v := &wallWatchSaid{Path: verdict, Pane: func(s string) { say("%s", s) }}
		v.note(wallWatchVerdictHeader(d))
		v.say("%s: the wall over %s came off at %s (ranger-base-0qpsw D2)", wallWatchKillHead(d), wallWatchPaths(missing), d.At.Format(time.RFC3339Nano))
		if d.KillErr != "" {
			v.say("killed: %s", wallWatchKilled(d))
		}
		if r.OnDetach != nil {
			r.OnDetach(d)
		}
		filed, commented, ferr := fileWallWatchDetach(r.Store, d, now(), r.Lock)
		if filed != "" {
			v.say("filed %s", filed)
		}
		for _, id := range commented {
			v.say("recorded on %s (the same path, inside ten minutes)", id)
		}
		if ferr != nil {
			v.say("⚠ the record is incomplete: %v — this line is the record", ferr)
		}
		v.close()
		return 1
	}

	// bwrap writes the info fd right after clone, BEFORE the seat's mounts
	// are up, and the child blocks on the block fd only once they are. So the
	// table is opened only when the child is parked in that read — opened
	// earlier, it would render paths against the root the child had before
	// its pivot, and its first read would be the host's table.
	if err := wallWatchSeatReady(info.ChildPid, 5); err != nil {
		refuse("%v — killing the seat rather than running it unwatched", err)
		_, _ = wallWatchKill(cmd.Process.Pid, seatNS)
		blockW.Close()
		<-done
		return 1
	}
	mi, err := os.Open("/proc/" + strconv.Itoa(info.ChildPid) + "/mountinfo")
	if err != nil {
		refuse("cannot open the seat's mount table (%v) — killing the seat rather than running it unwatched", err)
		_, _ = wallWatchKill(cmd.Process.Pid, seatNS)
		blockW.Close()
		<-done
		return 1
	}
	defer mi.Close()
	live, err := readMountinfo(mi)
	if err != nil {
		refuse("cannot read the seat's mount table (%v) — killing the seat rather than running it unwatched", err)
		_, _ = wallWatchKill(cmd.Process.Pid, seatNS)
		blockW.Close()
		<-done
		return 1
	}
	base, missing := wallWatchBaseline(watch, live)
	if len(missing) > 0 {
		return respond(missing, true)
	}
	// The backstop's copy of this reading (ranger-base-zd4d4, 0qpsw D3),
	// written BEFORE the release: a seat whose command runs is a seat the
	// dispatch tick can find, or it does not run.
	start, serr := procStartTime(self)
	// The leader's start time is NOT a refusal if it cannot be read: unlike
	// the watcher's, it is the narrowing half of an identity whose other half
	// is the namespace pair, and an empty one leaves the backstop reading
	// exactly what it read before (wallWatchLeaderLive).
	seatStart, _ := procStartTime(info.ChildPid)
	if serr == nil {
		serr = writeWallWatchRecord(record, wallWatchRecord{
			Seat: r.Opts.Seat, Dir: r.Opts.Dir, RepoLabel: r.Opts.RepoLabel,
			WatcherPid: self, WatcherStart: start,
			BwrapPid: cmd.Process.Pid, SeatPid: info.ChildPid, SeatStart: seatStart,
			MntNS: seatNS.Ino, MntNSID: seatNS.ID,
			Watch: watch, Base: base, Released: now(),
		})
	}
	if serr != nil {
		refuse("cannot write this seat's record for the dispatch backstop (%v) — killing the seat rather than running it where only this process can see it (ranger-base-0qpsw D3)", serr)
		_, _ = wallWatchKill(cmd.Process.Pid, seatNS)
		blockW.Close()
		<-done
		return 1
	}
	defer os.Remove(record)
	// Every wall is up: let the seat's command run.
	if _, err := blockW.Write([]byte{1}); err != nil {
		refuse("cannot release the seat (%v)", err)
	}
	blockW.Close()

	fds := []unix.PollFd{{Fd: int32(mi.Fd()), Events: unix.POLLPRI}}
	for {
		select {
		case code := <-done:
			// BWRAP ENDED. On its own that is the seat ending: bwrap waits
			// for its child and exits after it, so the leader is reaped and
			// gone. A LEADER STILL RUNNING is the other case — bwrap was
			// killed under it, and the seat's --die-with-parent did not
			// fire. That is what an AppArmor exec transition does to the
			// pdeathsig bwrap set (ranger-base-6ec6n): the seat is
			// reparented and runs on, caged and unsupervised. A seat line
			// whose step re-arms it is covered in the seat; this covers the
			// lines with no step, and the step's own pre-start race. The
			// kill reaches every process in the seat's mount namespace,
			// wallWatchKill's census, and the leader check is what keeps a
			// seat that ended by itself from having its leftovers killed —
			// that stays what it was.
			if wallWatchLeaderLive(info.ChildPid, seatNS, seatStart) {
				killed, kerr := wallWatchKillWith(0, func() []int { return wallWatchSeatPids(0, seatNS) })
				kd := wallWatchDetach{Seat: r.Opts.Seat, Killed: killed, KillErr: kerr}
				refuse("%s: its bwrap (pid %d) ended with the seat's leader (pid %d) still running, so the seat's die-with-parent never fired and nothing else supervised it (ranger-base-6ec6n); killed %s",
					wallWatchKillHead(kd), bwrapPid, seatPid, wallWatchKilled(kd))
			}
			return code
		default:
		}
		// THE EVENT IS NOT ENOUGH, so every wake diffs — the event's and the
		// interval's alike. A detach by rename does not reliably raise
		// POLLPRI. MEASURED 2026-11-13 (ranger-base-ihnnl, Linux 7.2.15,
		// bwrap 0.13.1, the live pin with the interval diff disabled): 3 of
		// 5 host renames over a watched Deny bind did NOT wake the poll —
		// the next POLLPRI came at the seat's exit — and 2 of 5 did.
		// ranger-base-0qpsw's ~1 ms reading was the event when it fires.
		// ASSUMED cause, not read in the kernel source: a namespace's
		// pollers are woken when the box-wide mount event counter has moved
		// past the one that namespace last saw, the detach path does not
		// move it, and the 2 that woke rode another mount elsewhere on the
		// box. Either way the poll is the fast path and the interval is the
		// guarantee.
		fds[0].Revents = 0
		_, perr := unix.Poll(fds, int(r.PollInterval/time.Millisecond))
		if perr != nil && !errors.Is(perr, unix.EINTR) {
			refuse("poll on the seat's mount table failed (%v) — killing the seat rather than running it unwatched", perr)
			_, _ = wallWatchKill(cmd.Process.Pid, seatNS)
			return <-done
		}
		live, err := readMountinfo(mi)
		if err != nil {
			// The seat is gone (its table went with it), or going.
			return <-done
		}
		if gone := wallWatchDetached(watch, base, live); len(gone) > 0 {
			return respond(gone, false)
		}
	}
}

// wallWatchDiscardTyped throws away terminal input nobody has read yet, as
// the watcher's last act (ranger-base-heypq).
//
// THE WATCHER CAN OUTLIVE ITS SEAT. Its kill path files a bead before it
// returns (respond), which is a bd call and seconds long, and in that time
// the watcher is the pane's foreground process while the agent behind it is
// dead. On a Rex instance the watcher is also the program_status record's
// OWNER — Rex records the terminal's foreground process-group leader, and
// the launch line makes the watcher that leader (MEASURED 2026-11-13 on this
// box: a block's `foreground` and its record's owner are the pid that equals
// the tty's tpgid) — so the liveness refusal in RexMux.Prompt reads a live
// owner and lets the keystrokes through. The watcher never reads its stdin,
// so the line discipline holds them, and the next reader is the pane's
// interactive shell: OBSERVED 2026-11-13, a bead prompt typed into a seat the
// watcher had just killed was evaluated by that shell, uncaged, command
// substitutions and all.
//
// A FLUSH ALONE IS NOT ENOUGH, because a flush reaches only what has already
// ARRIVED (ranger-base-69vw5). The terminal's input queue holds 4096 bytes
// and no dispatch work prompt is that small (MEASURED 2026-11-14, Linux
// 7.2.15: the smallest is 4211 bytes, a real one ~4600), so a prompt typed
// at a dead seat is still mid-write when the watcher returns: the queue is
// full, the sender is held behind it, and a flush only makes room for the
// rest — which then arrives into an empty queue whose next reader is the
// shell. So the watcher reads and discards until the sender has stopped
// (nothing for wallWatchDrainQuiet), with ICANON off for the drain so a line
// still waiting for its Enter is as readable as a whole one, then flushes,
// restores the terminal and flushes once more. wallWatchDrainMost bounds a
// sender that never stops. Nothing typed into a dead seat was meant for the
// shell, so none of it is kept.
//
// The drain reads only from a terminal the watcher may read: one whose
// foreground group is the watcher's own, or one that is not its controlling
// terminal at all. A background read of the controlling terminal would stop
// the watcher on SIGTTIN and hand the pane to the shell with the input
// unread; there it falls back to the flush. A stdin that is not a terminal
// has nothing to discard.
//
// Residual: ranger-base-ie4mx.
func wallWatchDiscardTyped(in *os.File) {
	discardTyped(in, wallWatchDrainQuiet, wallWatchDrainMost)
}

// The drain ends after this long with nothing typed, or after the second
// whatever the sender is doing. Rex types a prompt as one `rex send` and its
// Enter as a second call tens of ms later; the quiet window spans that gap,
// so the Enter goes with the text.
const (
	wallWatchDrainQuiet = 250 * time.Millisecond
	wallWatchDrainMost  = 5 * time.Second
)

func discardTyped(in *os.File, quiet, most time.Duration) {
	if in == nil {
		return
	}
	fd := int(in.Fd())
	old, err := unix.IoctlGetTermios(fd, unix.TCGETS)
	if err != nil {
		return // not a terminal
	}
	flush := func() { _ = unix.IoctlSetInt(fd, unix.TCFLSH, unix.TCIFLUSH) }
	if pg, err := unix.IoctlGetInt(fd, unix.TIOCGPGRP); err == nil && pg != unix.Getpgrp() {
		flush()
		return
	}
	raw := *old
	raw.Lflag &^= unix.ICANON
	raw.Cc[unix.VMIN], raw.Cc[unix.VTIME] = 0, 0
	if err := unix.IoctlSetTermios(fd, unix.TCSETS, &raw); err != nil {
		flush()
		return
	}
	buf := make([]byte, 32<<10)
	fds := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLIN}}
	deadline := time.Now().Add(most)
	for {
		wait := time.Until(deadline)
		if wait <= 0 {
			break
		}
		if wait > quiet {
			wait = quiet
		}
		fds[0].Revents = 0
		n, err := unix.Poll(fds, int(wait/time.Millisecond)+1)
		if err != nil {
			if errors.Is(err, unix.EINTR) {
				continue
			}
			break
		}
		if n == 0 {
			break // quiet: the sender has stopped
		}
		if fds[0].Revents&unix.POLLIN == 0 {
			break // hung up or invalid: nobody is typing any more
		}
		if got, err := unix.Read(fd, buf); err != nil && !errors.Is(err, unix.EINTR) && !errors.Is(err, unix.EAGAIN) {
			break
		} else if got == 0 && err == nil {
			break
		}
	}
	flush()
	_ = unix.IoctlSetTermios(fd, unix.TCSETS, old)
	flush()
}

// readMountinfo rereads the table from the top through the fd poll(2) is
// armed on: a reread is what re-arms POLLPRI.
func readMountinfo(f *os.File) (mountTable, error) {
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return nil, err
	}
	b, err := io.ReadAll(f)
	if err != nil {
		return nil, err
	}
	if len(b) == 0 {
		return nil, io.ErrUnexpectedEOF
	}
	return parseMountinfo(b), nil
}

// wallWatchKill ends the seat: bwrap first, then every process still in the
// seat's mount namespace or descended from bwrap, until none is left. bwrap's
// --die-with-parent ends only its direct child, and anything the seat
// started — a backgrounded job, a setsid'd daemon — keeps its fds and its
// view until it is killed too. Several rounds, because a process can fork
// between a scan and its kill.
func wallWatchKill(bwrapPid int, ns wallWatchNS) (killed []int, errText string) {
	return wallWatchKillWith(bwrapPid, func() []int { return wallWatchSeatPids(bwrapPid, ns) })
}

// wallWatchKillWith is the kill rounds over any census. first, when > 0, is
// signalled before the first round (the watcher's own bwrap child); the
// backstop passes 0, because a bwrap pid read from a record whose watcher
// is gone may name a recycled, unrelated process.
func wallWatchKillWith(first int, census func() []int) (killed []int, errText string) {
	seen := map[int]bool{}
	if first > 0 {
		_ = syscall.Kill(first, syscall.SIGKILL)
		killed = append(killed, first)
		seen[first] = true
	}
	for round := 0; round < 20; round++ {
		pids := census()
		left := 0
		for _, p := range pids {
			if first > 0 && p == first {
				continue
			}
			left++
			if err := syscall.Kill(p, syscall.SIGKILL); err == nil && !seen[p] {
				seen[p] = true
				killed = append(killed, p)
			}
		}
		if left == 0 {
			return killed, ""
		}
		time.Sleep(25 * time.Millisecond)
	}
	return killed, fmt.Sprintf("processes in the seat's mount namespace were still alive after 20 rounds of SIGKILL: %v", census())
}

// wallWatchMntNsID is the mount namespace of pid as the kernel's own
// unreusable identity (wallWatchNS.ID): open the nsfs file and ask it.
//
// ok=false is "this is NOT the namespace the pair names", never "probably
// is": a kernel below 6.8 answers ENOTTY and every other failure is a
// process whose nsfs file this process may not open — another user's, or one
// that exited between the stat and the open. A caller with no id to compare
// against never asks, so the only readers of a false here are ones holding
// an id, and for them refusing is the narrow answer.
//
// WHAT THAT COSTS, said rather than left: if a seat's own processes were
// unreadable this way the census would come back empty and the tick would
// read the seat as over and drop its record, leaving a live seat with no
// backstop. A seat's processes are this uid's own and the whole mechanism
// already needs /proc/<pid>/stat and /proc/<pid>/mountinfo readable for
// them, so a host that cannot answer this open cannot answer those either
// and no seat of its ever had a backstop. The other direction — reading a
// stranger as the seat and SIGKILLing it — is the one this bead is about.
func wallWatchMntNsID(pid int) (uint64, bool) {
	f, err := os.Open("/proc/" + strconv.Itoa(pid) + "/ns/mnt")
	if err != nil {
		return 0, false
	}
	defer f.Close()
	var id uint64
	if _, _, errno := unix.Syscall(unix.SYS_IOCTL, f.Fd(), uintptr(unix.NS_GET_MNTNS_ID), uintptr(unsafe.Pointer(&id))); errno != 0 {
		return 0, false
	}
	return id, id != 0
}

// wallWatchSeatNS reads a live seat leader's namespace as the pair: ino from
// bwrap's own info-fd reading, id from the kernel. A kernel that will not
// answer leaves ID 0 and every reader falls back to the inode alone
// (wallWatchNS). So does a stat that disagrees with bwrap about the inode,
// because then the id just read is some other namespace's and a wrong id is
// worse than none.
func wallWatchSeatNS(pid int, bwrapIno uint64) wallWatchNS {
	ns := wallWatchNS{Ino: bwrapIno}
	var st unix.Stat_t
	if unix.Stat("/proc/"+strconv.Itoa(pid)+"/ns/mnt", &st) != nil || st.Ino != bwrapIno {
		return ns
	}
	if id, ok := wallWatchMntNsID(pid); ok {
		ns.ID = id
	}
	return ns
}

// wallWatchSeatPids is the live process table's answer to "which of these
// is the seat": in its mount namespace, or a descendant of bwrap or of a
// process that is (bwrapPid 0 names no bwrap: the backstop's census). A zombie
// holds no fd and no namespace, so it is not counted.
//
// IN ITS MOUNT NAMESPACE IS THE PAIR AND NOT THE INODE (ranger-base-vd9w9).
// The inode number is the cheap half and the one every /proc entry is
// stat'ed for; the id is read only for the entries that inode matched, which
// is normally the seat and nothing else. With no id on the record the inode
// is all there is, and this census then answers what it answered before the
// pair existed — the reading wallWatchNSUnnamed names.
func wallWatchSeatPids(bwrapPid int, ns wallWatchNS) []int {
	ents, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	parent := map[int]int{}
	var all []int
	inNS := map[int]bool{}
	for _, e := range ents {
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(filepath.Join("/proc", e.Name(), "stat"))
		if err != nil {
			continue
		}
		state, ppid, ok := procStatStateParent(string(stat))
		if !ok || state == 'Z' || state == 'X' {
			continue
		}
		all = append(all, pid)
		parent[pid] = ppid
		if ns.Ino != 0 {
			var st unix.Stat_t
			if unix.Stat(filepath.Join("/proc", e.Name(), "ns", "mnt"), &st) != nil || st.Ino != ns.Ino {
				continue
			}
			if ns.ID != 0 {
				// The namespace holding this process has the record's inode
				// number. Only the id says it is the record's NAMESPACE.
				if id, ok := wallWatchMntNsID(pid); !ok || id != ns.ID {
					continue
				}
			}
			inNS[pid] = true
		}
	}
	var out []int
	for _, pid := range all {
		if inNS[pid] {
			out = append(out, pid)
			continue
		}
		for p, hops := parent[pid], 0; p > 1 && hops < 4096; p, hops = parent[p], hops+1 {
			if p == bwrapPid || inNS[p] {
				out = append(out, pid)
				break
			}
		}
	}
	return out
}

// wallWatchLeaderLive reports whether pid is running and is the seat's
// leader: in the seat's mount namespace, and the process that was recorded
// as that leader. Positive evidence on every count, so a zombie reads false
// and so does a recycled pid.
//
// start is the leader's recorded start time (/proc/<pid>/stat field 22), the
// same pair WatcherAlive reads for the watcher. An EMPTY start skips that
// half: a record from a posse before ranger-base-vd9w9 carries none, and the
// watcher's own in-process call has the leader as its grandchild, which no
// recycling can reach while it is unreaped. Both are narrower than the
// namespace check was on its own, never wider.
//
// A PID RECYCLED INSIDE THE SEAT ITSELF is what the start time is for here.
// The namespace pair says "this process is in the record's namespace", and
// the seat's own later forks are: a seat whose leader exited and whose fork
// took its pid number answers the namespace check true, and without the
// start time it would be read as a leader with some other parent — which is
// wallWatchSeatOrphaned's whole input (ranger-base-5k7vf).
func wallWatchLeaderLive(pid int, ns wallWatchNS, start string) bool {
	if pid <= 0 || ns.Ino == 0 {
		return false
	}
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return false
	}
	if st, _, ok := procStatStateParent(string(b)); !ok || st == 'Z' || st == 'X' {
		return false
	}
	var st unix.Stat_t
	if unix.Stat("/proc/"+strconv.Itoa(pid)+"/ns/mnt", &st) != nil || st.Ino != ns.Ino {
		return false
	}
	if ns.ID != 0 {
		if id, ok := wallWatchMntNsID(pid); !ok || id != ns.ID {
			return false
		}
	}
	if start != "" {
		// Read AFTER the namespace, so a pid reaped and re-handed between
		// the two reads fails this one rather than passing both.
		got, serr := procStartTime(pid)
		if serr != nil || got != start {
			return false
		}
	}
	return true
}

// wallWatchSeatReadyWait bounds the wait for bwrap to finish setting up.
// Setup is a few dozen mounts; seconds of it is a seat that is not coming.
const wallWatchSeatReadyWait = 10 * time.Second

// wallWatchSeatReady waits until the seat's child is parked in read(2) on
// the block fd — bwrap reads it only once every mount is up — by reading
// /proc/<pid>/syscall: the syscall number, then its first argument.
//
// The child is this process's grandchild and in a user namespace this uid
// owns, so the file is readable to it. A kernel that cannot answer at all
// (no syscall file) refuses the seat: a baseline taken before setup is the
// host's table, and a watcher holding the seat to that watches nothing.
func wallWatchSeatReady(pid, fd int) error {
	want0, want1 := strconv.Itoa(unix.SYS_READ), "0x"+strconv.FormatInt(int64(fd), 16)
	path := "/proc/" + strconv.Itoa(pid) + "/syscall"
	deadline := time.Now().Add(wallWatchSeatReadyWait)
	var last string
	for {
		b, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("cannot tell whether the seat is set up: %v", err)
		}
		f := strings.Fields(string(b))
		if len(f) >= 2 && f[0] == want0 && f[1] == want1 {
			return nil
		}
		last = strings.TrimSpace(string(b))
		if time.Now().After(deadline) {
			return fmt.Errorf("the seat did not finish its setup within %s (its last syscall: %q)", wallWatchSeatReadyWait, last)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// wallWatchInterval is the longest a detach can go unseen when POLLPRI does
// not fire for it (the loop's comment says when that is). A reread of a
// seat's mount table is a few dozen lines, so four a second per seat is
// noise; the window it leaves is the gap ranger-base-0qpsw accepts, at this
// width rather than its ~1 ms.
const wallWatchInterval = 250 * time.Millisecond

// procStartTime is field 22 of /proc/<pid>/stat: when the process started,
// in clock ticks since boot. With the pid it names one process for the
// life of the box, which the pid alone does not.
func procStartTime(pid int) (string, error) {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(pid) + "/stat")
	if err != nil {
		return "", err
	}
	s := string(b)
	i := strings.LastIndexByte(s, ')')
	if i < 0 {
		return "", fmt.Errorf("/proc/%d/stat has no comm field", pid)
	}
	// Fields after the comm start at field 3 (state); 22 is index 19.
	f := strings.Fields(s[i+1:])
	if len(f) < 20 {
		return "", fmt.Errorf("/proc/%d/stat has %d fields after the comm, want at least 20", pid, len(f))
	}
	return f[19], nil
}

// wallWatchProcProbe is the backstop's reading of the live process table.
type wallWatchProcProbe struct{}

func (wallWatchProcProbe) WatcherAlive(r wallWatchRecord) bool {
	b, err := os.ReadFile("/proc/" + strconv.Itoa(r.WatcherPid) + "/stat")
	if err != nil {
		return false
	}
	if st, _, ok := procStatStateParent(string(b)); !ok || st == 'Z' || st == 'X' {
		return false
	}
	start, err := procStartTime(r.WatcherPid)
	return err == nil && start == r.WatcherStart
}

// SeatPids is by mount namespace alone (and descent from it): the record's
// bwrap pid is not trusted, for wallWatchKillWith's reason. So the namespace
// is the whole key, and it is the PAIR — a record carrying only an inode
// number names a number and not a seat (wallWatchNS, ranger-base-vd9w9).
func (wallWatchProcProbe) SeatPids(r wallWatchRecord) []int {
	return wallWatchSeatPids(0, r.ns())
}

func (wallWatchProcProbe) Table(pids []int) (mountTable, error) {
	var last error
	for _, p := range pids {
		b, err := os.ReadFile("/proc/" + strconv.Itoa(p) + "/mountinfo")
		if err == nil && len(b) > 0 {
			return parseMountinfo(b), nil
		}
		if err == nil {
			err = io.ErrUnexpectedEOF
		}
		last = err
	}
	return nil, last
}

func (wallWatchProcProbe) Kill(r wallWatchRecord) ([]int, string) {
	return wallWatchKillWith(0, func() []int { return wallWatchSeatPids(0, r.ns()) })
}

// LeaderParent reads the record's leader out of /proc, and only as the
// leader: wallWatchLeaderLive first, so a pid that was reaped and recycled
// by some unrelated process answers ok=false instead of handing the
// backstop that process's parent (ranger-base-5k7vf). The two reads are
// not one atom — the pid could be recycled between them — and the second
// one's ENOENT is the same false.
//
// WHAT KEEPS A LIVE STRANGER FROM BEING READ AS THIS SEAT'S LEADER is the
// identity of what wallWatchLeaderLive checks against, and until
// ranger-base-vd9w9 this docstring claimed something the record could not
// buy. A namespace's INODE NUMBER is reused (wallWatchNS has the figures),
// so "a recycled pid is in another namespace" was false whenever that other
// namespace had taken the record's freed number. It holds now for a record
// that carries the namespace's unreusable id and the leader's start time,
// and for a record carrying neither it does not hold at all — a record from
// an older posse, or a kernel below 6.8 (wallWatchNSUnnamed).
func (wallWatchProcProbe) LeaderParent(r wallWatchRecord) (int, bool) {
	if !wallWatchLeaderLive(r.SeatPid, r.ns(), r.SeatStart) {
		return 0, false
	}
	b, err := os.ReadFile("/proc/" + strconv.Itoa(r.SeatPid) + "/stat")
	if err != nil {
		return 0, false
	}
	_, ppid, ok := procStatStateParent(string(b))
	if !ok || ppid <= 0 {
		return 0, false
	}
	return ppid, true
}

// WallWatchBackstop is one dispatch-tick pass of ranger-base-0qpsw D3 over
// every bwrap seat this state dir launched (wallWatchBackstop).
func (a *App) WallWatchBackstop(st wallWatchStore) []string {
	return wallWatchBackstop(a.StateDir, st, wallWatchLockPath(), time.Now, wallWatchProcProbe{})
}
