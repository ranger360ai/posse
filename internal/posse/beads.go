package posse

// Every beads invocation goes through Bd.run — the third substrate runner
// (herdr = presentation/oversight, beads = durable work graph). posse
// never grows an issue tracker; it grows a dispatcher over bd. Beads
// databases are per-repo (`bd init`), so calls carry a working directory.
//
// Persona binding: a persona's durable identity is its beads assignee name
// (herdr agent names die with the process). `bd ready --assignee/--label`
// is the routing surface the dispatch loop selects work with.

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

type Bd struct {
	Bin string // bd binary; RHQ_BD_BIN overrides (testing)

	// The child deadline (ranger-base-wj7e9), zero in production and set
	// only by the pin — see BdTimeout and runOnce. Hangw takes the one line
	// a blown deadline writes; nil is the process's unowned-notice stream,
	// which is the operator's stderr unless the process routed it
	// (processnotices.go — a Bd is built fresh at a dozen call sites, so
	// this field is nobody's to assign and the default is the whole of it).
	Timeout time.Duration // 0 = BdTimeout
	Hangw   io.Writer
}

func NewBd() Bd {
	bin := os.Getenv("RHQ_BD_BIN")
	if bin == "" {
		bin = "bd"
	}
	return Bd{Bin: bin}
}

// Available is whether there is a bd posse can actually RUN — the same
// judgement bin() makes, over the same PATH, and never a wider one.
//
// ranger-base-g1xnt: this was `exec.LookPath(b.Bin)`, which searches THIS
// process's $PATH. On a gated seat that PATH leads with the launching
// persona's gates bin dir, and that dir holds a `bd` shim, so the probe said
// yes on the shim while bin() refused the same name (protocolAvailable,
// protocolchild.go, carries the mechanism). posse walked past its own
// availability gate — cmd/posse/cockpit.go, cmd/posse/main.go,
// internal/posse/govern.go, seven call sites in three files — and then
// failed at every bd call with "executable file not found outside posse's
// gates dirs". Nothing silent: a wrong answer followed by a right one. Before ranger-base-cwsi8 the same
// box deadlocked on ADR 0073's store lock instead, so the honest error is
// new and the hang is gone.
//
// THE DIRECTION, which the bead left to whoever took it: no-bd UP FRONT, not
// a gate that opens and seven call sites that each discover the refusal per
// call. A probe exists so a caller can decide before it spends anything, and
// a shim is not a bd posse can run — every call through it refuses, and
// refusing is the shim's whole job. All seven already have an honest
// bd-is-missing path (a `(none)` section the cockpit still stamps, govern's
// "G2/G3/G9 unknown" row, `needBd`'s die with an install hint), and each of
// those says more than the resolution error would.
//
// What an operator on such a box should read is "not found on PATH outside
// posse's gates dirs", which is what the four that REFUSE now say (the other
// three degrade silently and have nowhere to say it): on a
// shim-only box `bd` IS in PATH, and the old sentence sent the reader
// looking for the thing they already have.
func (b Bd) Available() bool { return protocolAvailable(b.Bin) }

// NoBdLine is the one sentence every caller of Available() refuses with, and
// it names the condition Available() actually tested (ranger-base-g1xnt).
// "bd not found in PATH" was true of a box with no bd at all and misleading
// on the box this probe exists for: a gated seat's PATH leads with a gates
// bin dir whose `bd` shim is very much in PATH, and the thing posse has not
// got is a bd OUTSIDE those dirs (ADR 0077 D3). A reader sent looking for a
// bd they already have does not find the install they are missing.
const NoBdLine = "bd not found on PATH outside posse's gates dirs"

// bdGlobalFlags go in front of every verb Bd.run invokes.
//
// `--no-daemon` is the pin's tripwire, not a speedup (ADR 0056 D1). On the
// pinned bd 0.50.3 it is a documented deprecated no-op that costs nothing:
// MEASURED 2026-09-04 (ranger-base-a67nu), same timing both arms, same
// rows, 0 bytes stderr, same staleness refusal. On any bd past the pin's
// line — 0.51.0, homebrew's 1.2.2 keg — every posse call fails `unknown
// flag: --no-daemon`, rc 1, at the flag parser, before a store is opened.
//
// HISTORY (bd 0.49.1, measured 2026-08-30, ranger-base-cwu7/p969):
//
// `--no-daemon` is a 12x speedup, not a preference (ranger-base-cwu7,
// measured 2026-08-30 on bd 0.49.1 against the fleet's own store, 1275
// issues): every store-touching call cost ~5.6s, and ~5.3s of that was bd
// trying to reach a daemon it could not start — flat across result size,
// so one row and 180 rows cost the same. `--no-auto-import`,
// `--no-auto-flush` and `--allow-stale` each changed nothing; `--sandbox`
// matched `--no-daemon` exactly, so the daemon dial is the whole of it.
// The same calls with the flag: 0.36-0.49s. That is 5.3s off each of the
// cockpit's two scans, off every dispatch pass and off every `posse status`.
//
// It is not a semantic change here, and that is measured rather than
// assumed: `bd info` in the configured beads dir already answers
// `Mode: direct, Connected: no` — bd pays the full dial, gives up, and does
// the work directly anyway. Same store, same rows. Writes and
// `sync --flush-only` behave the same way and still export to JSONL, so the
// flag belongs on the runner rather than on a hand-picked list of read
// verbs; scripts/verify-bd-pin.sh and scripts/queue-cutover.sh already
// spell our calls this way, and CageBdFlags carries it into the cage.
//
// The one delta, for whoever revisits this once a daemon CAN connect
// here: a live daemon auto-imports a JSONL newer than the
// database, and direct mode refuses instead — "Database out of sync with
// JSONL". It fails CLOSED and loudly, it is already what our scans get
// today because the daemon does not start, and it is the side this repo
// has twice chosen on its own: worktree.go declines to hand a persona
// `--allow-stale` or `bd sync --import-only` for that same message, and
// WarnLostBeads (rangerhq-fuom) exists because that auto-import can delete
// rows and log nothing when it does.
//
// UPDATED ranger-base-p969: "twice chosen" above was about a persona
// hand-walking a *different* trap — the worktree's own materialized jsonl,
// which never actually triggers this check (worktree.go). This is the real
// thing, and refusing it unconditionally turned out to be the wrong default
// for a --no-daemon reader running alongside daemon-path writers. Measured
// 2026-08-30 (ranger-base-p969): a dispatch --watch pass failed its ready
// scan on this exact message nine times across ~20 minutes, triggered by
// ANY daemon-path bd write (close/create/comment) from another actor in the
// same repo in roughly the preceding ten minutes — and a `sync
// --import-only` run immediately after a failure, by hand, repeatedly
// reported "0 created / 0 updated": nothing was actually stale. The refusal
// is a timestamp/marker check, not a content check, so a daemon flush that
// rewrites issues.jsonl without changing it still trips it. WarnLostBeads
// runs every pass regardless of why an import happened, so it remains the
// backstop for the case this staleness check exists to catch — an import
// that silently drops rows; it just no longer stands between that backstop
// and the pass being able to see the queue at all. So `run` now treats this
// one message as recoverable: import once, retry the call once. A second
// failure (including a second "out of sync") is returned as-is — no loop.
var bdGlobalFlags = []string{"--no-daemon"}

// staleDBMessage is the substring bd puts in stdout (--json verbs) or
// stderr (text verbs) when its staleness check — issues.jsonl's mtime
// against an import marker — refuses; on the pinned 0.50.3 it is identical
// with and without --no-daemon (MEASURED 2026-09-04, two rigs, either
// order). Writers that trip it on 0.50.x: a git pull or merge, bd's own
// pre-commit hook rewriting issues.jsonl, the launcher's explicit Bd.Flush
// (0.50.x no longer auto-flushes), another worktree's flush, a bare touch.
// It is the one bd error `run` treats as self-healing rather than fatal.
const staleDBMessage = "Database out of sync with JSONL"

func (b Bd) run(dir string, args ...string) ([]byte, error) {
	out, err := b.runOnce(dir, args...)
	if err == nil || !strings.Contains(err.Error(), staleDBMessage) {
		return out, err
	}
	// The import call goes through runOnce directly, not run: a failure here
	// (e.g. "database is locked") must not itself be treated as a stale-db
	// hit and retried, or a lock contest turns into a loop.
	if _, ierr := b.runOnce(dir, "sync", "--import-only"); ierr != nil {
		// err is still the raw staleness message (runOnce left it unwrapped
		// for this exact check) — this is its FINAL return, so ADR 0072 D4's
		// census check is applied here instead (beads.go runOnce).
		return nil, b.checkLineCliff(dir, err)
	}
	return b.runOnce(dir, args...)
}

// ─── the child deadline (ranger-base-wj7e9) ──────────────────────────────────
//
// The bead was filed over a herdr child a --watch loop held for 7h11m on an
// unbounded exec.Command — a sleep and not a hang, as herdr.go's block
// records — and its ask is "every exec of herdr (and any other child) from
// the watch loop". bd is the other one: a pass reads the
// ready set, shows a bead, syncs and comments, all through this runner, and
// a store that stops answering would wedge the loop in exactly the same way
// and for exactly the same reason. No bd hang has been observed here; the
// deadline is not a diagnosis, it is the same missing clock.
//
// MEASURED on this box 2026-09-03 against the fleet's own store: `bd
// --no-daemon ready --json` answers in 177ms. BdTimeout is a thousand times
// that, because it also has to cover the slowest thing this runner does —
// `sync --import-only` over the whole JSONL, which `run` fires on its own
// after a stale-db refusal.
//
// UNLIKE the herdr one, the cancel is a SIGTERM with a kill behind it. bd
// writes SQLite, and half of these calls are writes: a TERM gives it the
// chance to close the database and roll the WAL back cleanly, and WaitDelay
// is what makes sure a bd that ignores the TERM is still not this loop's
// problem.
const BdTimeout = 3 * time.Minute

// bdKillGrace is how long a TERMed bd has to exit before it is killed, and
// how long os/exec will keep waiting on pipes a descendant still holds.
const bdKillGrace = 10 * time.Second

// BdHangError is a bd child that blew its deadline and was signalled. Typed
// for the same reason HerdrHangError is: "bd said no" and "bd said nothing
// at all" are different facts, and only the second one is about this box.
type BdHangError struct {
	Argv   []string
	Dir    string
	Limit  time.Duration
	Waited time.Duration
}

func (e *BdHangError) Error() string {
	where := e.Dir
	if where == "" {
		where = "."
	}
	return fmt.Sprintf("bd child hung: %s (in %s) — no answer in %s (deadline %s), signalled; the caller is not waiting on it",
		strings.Join(e.Argv, " "), where, e.Waited.Round(time.Millisecond), e.Limit)
}

// IsBdHang reports whether err is a blown bd child deadline.
func IsBdHang(err error) bool {
	var be *BdHangError
	return errors.As(err, &be)
}

func (b Bd) hangw() io.Writer {
	if b.Hangw != nil {
		return b.Hangw
	}
	return processNotices()
}

func (b Bd) timeout() time.Duration {
	if b.Timeout > 0 {
		return b.Timeout
	}
	return BdTimeout
}

func (b Bd) runOnce(dir string, args ...string) ([]byte, error) {
	argv := append(append([]string{}, bdGlobalFlags...), args...)
	// Before the lock, not after: a binary we cannot resolve is an answer
	// already, and taking a store lock to find that out would hold the
	// store shut for nothing (ranger-base-cwsi8).
	bin, err := b.bin()
	if err != nil {
		return nil, err
	}
	// ADR 0073 D1: every write takes this store's lock before bd runs at
	// all, and the self-heal's `sync --import-only` (Bd.run, above) is a
	// write like any other — classified the same way, through this same
	// call. A timeout refuses the write outright; bd is never started.
	if bdVerbWrites(argv) {
		lock, lerr := bdWriteLock(bdWriteStore(dir), argv, BdWriteLockWait)
		if lerr != nil {
			return nil, lerr
		}
		defer lock.Release()
	}
	limit := b.timeout()
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	cmd := protocolCmd(exec.CommandContext(ctx, bin, argv...))
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = bdKillGrace
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = bdChildEnv(os.Environ(), dir)
	var out, errb bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &errb
	started := time.Now()
	err = cmd.Run()
	if ctx.Err() != nil {
		hang := &BdHangError{Argv: append([]string{b.Bin}, argv...), Dir: dir, Limit: limit, Waited: time.Since(started)}
		fmt.Fprintf(b.hangw(), "◷ %s\n", hang.Error())
		return nil, hang
	}
	if err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = bdStdoutError(out.Bytes())
		}
		if msg == "" {
			msg = err.Error()
		}
		// The full argv, flags included: an operator who retypes the verb
		// without them gets the daemon path, and possibly a different answer.
		rerr := Die("bd %s: %s", strings.Join(argv, " "), msg)
		if strings.Contains(msg, staleDBMessage) {
			// run's self-heal inspects THIS exact message to decide whether
			// to retry; ADR 0072 D4's wrap must not stand in its way, so it
			// is applied only where run returns this message as final
			// (beads.go run, the self-heal-also-failed branch).
			return nil, rerr
		}
		return nil, b.checkLineCliff(dir, rerr)
	}
	return out.Bytes(), nil
}

// bin is the binary this runner execs. ADR 0077 D3: posse's own children run
// outside every gates dir, so a bare name is resolved against the gates-free
// PATH rather than left to Go's exec.LookPath, which searches THIS process's
// $PATH and nothing else — not even the cmd.Env we are about to set.
//
// This is the measured half of D3 (ranger-base-c33j6, twice): a dispatch from
// a gated seat has the launching persona's gates bin leading its PATH, posse
// takes ADR 0073's per-store write lock and then execs `bd`, the bare name
// lands on that dir's `bd` shim, and the shim takes the SAME lock on a new
// open file description. posse waited BdWriteLockWait on itself and refused
// the write, every time. The walls bind what a persona TYPES (ADR 0009);
// posse's own calls are posse's, and ADR 0073 already serializes them in Go.
//
// SINCE ranger-base-bm6j8 THE RULE ITSELF LIVES IN protocolBin
// (protocolchild.go), and so does ranger-base-cwsi8's correction to it: what
// an explicit path does, what a bare name resolveOutside answers does, and
// why a bare name nothing outside the gates answers is an ERROR rather than
// something handed to exec. Every other binary posse execs as part of its own
// protocol reads that same one function, so a second copy of the rule here
// would be the copy that goes stale — the measurement and the "why it has not
// fired on this box" margin are recorded there with it.
//
// This is that one call, kept as a method because runOnce's error text and
// Bd's fixtures both name b.Bin. The error reaches the caller from here and
// not from exec, which is what lets runOnce resolve BEFORE taking the store
// lock (above, ranger-base-cwsi8).
func (b Bd) bin() (string, error) { return protocolBin(b.Bin) }

// bdChildEnv is the environment one bd child runs with: the store binding
// bdStoreEnv builds (below, and only for a call that NAMED a directory), and
// ADR 0077 D3's gates-free PATH over both arms.
//
// The PATH is protocolEnv's, which is also where the argument for setting it
// rather than merely resolving past it is written — bd's own git hooks call
// `bd` by name, so the hazard reaches a grandchild bin() cannot speak for
// (ASSUMED; the measured deadlock was the direct call, ranger-base-c33j6).
//
// It is the one thing posse does type onto a dir == "" call, whose
// environment bdStoreEnv deliberately leaves alone: that call names no
// directory, so the session's own store binding IS the requested store — but
// no call of posse's own wants the session's shims in front of its binaries.
func bdChildEnv(env []string, dir string) []string {
	if dir != "" {
		env = bdStoreEnv(env, dir)
	}
	return protocolEnv(env)
}

// bdStoreEnvShed names every environment variable MEASURED to repoint bd
// 0.50.3's store. bdStoreEnv sheds all of them and then sets exactly one,
// `BEADS_DIR`: it is the only one of the two that names a DIRECTORY, which
// is what beadsHome(dir) resolves to.
//
// MEASURED 2026-09-10 (ranger-base-k45gn), pinned bd 0.50.3, production argv
// (`--no-daemon`), from a git root holding no `.beads`, each arm read against
// a baseline so no zero is taken off an empty scan:
//
//	BEADS_DIR unset, no store            -> "Error: no beads database found"   (baseline)
//	BEADS_DB=<another repo>/beads.db     -> that repo's rows                   (REDIRECTS)
//	BEADS_DB=<a file of plain text>      -> "sqlite3: file is not a database"  (path honoured)
//	BEADS_JSONL=<another repo>/x.jsonl   -> the baseline error                 (INERT)
//	--db <another repo>/beads.db         -> that repo's rows                   (flag control)
//
// `BEADS_JSONL` is deliberately NOT on this list: it bought nothing when it
// was measured, and a row here would read as a redirect somebody confirmed.
// If a later bd honours it, measure it again and add it then.
//
// Spelled as NAMES, not as the `"BEADS_DB="` prefix a child env row is built
// from, on purpose. verify_k45gn_qa_test.go censuses shipped files for that
// prefix; shedding a variable is the opposite of building one and must not
// read as one.
//
// This comment quotes the prefix deliberately, and is the live witness that
// the census reads PARSED STRING LITERALS and not file bytes
// (ranger-base-15txf). A byte census reds here, on prose, naming a row this
// file does not build; revert that pin to bytes and this paragraph turns it
// red on the same run.
var bdStoreEnvShed = []string{"BEADS_DIR", "BEADS_DB"}

// bdStoreEnv binds one bd child to the store of the directory its caller
// ASKED FOR, rather than to whatever store this process happens to be bound
// to (ranger-base-ub2x9, codex review finding 1). `cmd.Dir` alone does not
// do it: bd resolves `$BEADS_DIR` FIRST and the working directory only after
// — so a posse process running inside a session, which planLaunch
// deliberately gives `BEADS_DIR=beadsHome(<that session's dir>)`
// (herdrback.go), read one store while every caller here believed it had
// named another. ReadyAll then stamped each row `RepoIssue{Dir: dir}` with
// the directory it INTENDED to query (ReadyAll, below), so one repo's queue
// came back wearing another repo's name and an exact bead id no longer
// authenticated its repository.
//
// MEASURED 2026-09-10, bd 0.50.3 (the pin), two synthetic single-row stores
// under $HOME: with cwd = B and `BEADS_DIR` naming A's `.beads`,
// `bd --no-daemon list --json` returns A's row, exit 0, no stderr. The
// environment wins; the chdir is decoration.
//
// beadsHome(dir) is the answer, and it is deliberately the SAME answer the
// census, the seatbelt writable set, the cage mount and the launch line
// already take (ADR 0012 D3-C, ADR 0055 D1): one resolver, one store, so
// this runner cannot disagree with the grant it was launched under. The
// redirect hop is beadsHome's, which is why a no-db bd — which reads no
// redirect at all — still lands on the right directory here.
//
// UNSET, not left alone, where the resolved directory is not there: a repo
// with no `.beads` has no store of its own, and an inherited value naming
// ANOTHER repo is the whole of the bug. The shed runs whatever the directory
// resolves to, so an inherited `BEADS_DB` — which can only arrive from
// outside the process tree, since nothing posse ships builds one — cannot
// survive into a child a caller pointed elsewhere either (ranger-base-tqcrp).
// Shedding hands the question back to bd's own resolution from `cmd.Dir` —
// FindBeadsDir walks a worktree to its main checkout and a subdirectory to
// its repo root — which is the honest answer for a directory that names no
// store, where a no-db bd says "no .beads directory found" and means it.
// Same condition as planLaunch's `isDirPath(home)`, for the same reason.
//
// Callers that pass dir == "" keep the inherited environment untouched
// (runOnce sets no Env at all then): that call names no directory, so the
// session's own binding IS the requested store — AGENTS.md tells a persona
// to leave `BEADS_DIR` alone and to shed it per call, and this is posse
// honouring the same rule at its own cross-repository boundary.
//
// SETTING it buys no new refusal class, which had to be measured rather
// than assumed: worktree.go's PLACEMENT block measured bd 0.49.1 refusing
// every `BEADS_DIR` under /tmp by name ("BEADS_DIR points to unsafe
// location"), on the ~50 verbs that call GetRepoContext. MEASURED
// 2026-09-10 on the pinned 0.50.3, a `BEADS_DIR` naming a fixture under
// /private/tmp: `list`, `ready`, `blocked`, `show`, `create`, `close` and
// `sync --flush-only` each opened THAT store and answered from it, in a
// no-db fixture and a database fixture alike — no location refusal on any
// of them. (`close` and `sync` failed there, on the fixture's own missing
// row and empty database; neither failure is about the path.) So the live
// suite's temp-dir stores, and any store outside $HOME, keep working.
func bdStoreEnv(env []string, dir string) []string {
	out := make([]string, 0, len(env)+1)
	for _, kv := range env {
		if bdStoreVar(kv) {
			continue
		}
		out = append(out, kv)
	}
	if home := beadsHome(dir); isDirPath(home) {
		out = append(out, "BEADS_DIR="+home)
	}
	return out
}

// bdStoreVar reports whether an environment entry is one of the redirecting
// bindings, matched by EXACT name: `BEADS_DIRS` and anything else merely
// sharing a prefix is somebody else's variable and is kept.
func bdStoreVar(kv string) bool {
	for _, v := range bdStoreEnvShed {
		if strings.HasPrefix(kv, v+"=") {
			return true
		}
	}
	return false
}

// bdStdoutError recovers the reason from a --json verb that reported its
// failure on STDOUT. bd 0.49.1 prints `{"error": "..."}` there and leaves
// stderr empty for at least `dep list` (measured, rangerhq-aas), so a
// runner that reads stderr only hands the operator "exit status 1" and
// drops the sentence that says what went wrong.
//
// It returns "" for anything that is not that shape — a JSON array, a
// half-written page, an object with no error key — so the caller keeps its
// err.Error() fallback rather than quoting a payload at the operator.
func bdStdoutError(stdout []byte) string {
	var v struct {
		Error string `json:"error"`
	}
	if json.Unmarshal(bytes.TrimSpace(stdout), &v) != nil {
		return ""
	}
	return strings.TrimSpace(v.Error)
}

type BdIssue struct {
	ID          string     `json:"id"`
	Title       string     `json:"title"`
	Description string     `json:"description"`
	Status      string     `json:"status"`
	Priority    int        `json:"priority"`
	IssueType   string     `json:"issue_type"`
	Assignee    string     `json:"assignee"`
	Labels      BeadLabels `json:"labels"`
	Created     time.Time  `json:"created_at"`
	Updated     time.Time  `json:"updated_at"`
	// Scorecard fields (rangerhq-h2c). CreatedBy is the bd actor at create
	// time — a persona's name when it filed the bead from its session.
	CreatedBy   string     `json:"created_by"`
	Owner       string     `json:"owner"`
	ClosedAt    *time.Time `json:"closed_at"`
	CloseReason string     `json:"close_reason"`
	// DeferUntil is the date `bd defer --until` parks a bead until
	// (ranger-base-5aln): a defer with a future date is an answer someone
	// already gave — the answer is a date — not silence.
	//
	// It is orthogonal to Status, which `bd defer --until` does not always
	// touch (ranger-base-03ada): on 0.50.3 a deferred bead can read back
	// status "open" with a date, and a status "deferred" bead can carry no
	// date at all. NIL IS NOT "NOT DEFERRED" — ask deferredNow, which reads
	// this field and the status together and says why.
	DeferUntil *time.Time `json:"defer_until"`
}

// deferredNow is the one reader of "this bead is parked right now", for every
// surface that treats a defer as an answer: governance G3's unanswered-question
// row and the pulse key derived from it (govern.go), and the claimed half of
// the dispatch queue (interrupted.go).
//
// THE DATE DECIDES WHEN THERE IS ONE; OTHERWISE THE STATUS DOES. Both halves
// are measurements, not a preference, and each is the only signal its store
// class offers:
//
//   - A DATE, whatever the status. `bd defer --until` writes defer_until and
//     does not reliably move the status (ranger-base-03ada: a deferred bead
//     reading back status "open" with a date), so a reader that gated the date
//     on a status string would miss the park. A date in the PAST is the park
//     expired with nobody revisiting it — unanswered again, and still the
//     status's answer is not consulted, which is why this returns on the date
//     alone once it is present.
//   - NO DATE, status "deferred". MEASURED 2026-10-03, bd 0.50.3, on a
//     `no-db: true` JSONL store (hand-written scratch store, and the shop's
//     own ~/src/hcn): `bd defer <id> --until 2026-10-16`, `bd defer <id>
//     --until=tomorrow` and `bd update <id> --defer 2026-10-16` all print
//     success, set status "deferred", and write NO defer_until — not into
//     .beads/issues.jsonl, not into `bd list --json`, not into `bd show
//     --json`, and `bd show`'s human frame prints ❄ DEFERRED with no date
//     line. The date the operator typed is discarded by that store class, so
//     there is no date to read and the status is the whole signal. This is
//     what kept hcn-4/7/11/12 paging the coordinator every tick after the
//     operator had parked all four (ranger-base-nkjjg).
//
// So nil-and-"deferred" is a park with no end date — `bd defer <id>` with no
// --until is bd's own status-based defer, and an indefinite park is still an
// answer ("not now"). Nil-and-anything-else is silence, which is what the
// aging-question row exists to report.
func deferredNow(is BdIssue, now time.Time) bool {
	if is.DeferUntil != nil {
		return is.DeferUntil.After(now)
	}
	return is.Status == "deferred"
}

// staleIndefinitePark reports whether a park with NO end date has outlived
// `max`. It is the complement of deferredNow and only exists because of what
// that function conceded: a dateless `deferred` is an answer ("not now"), and
// an answer with no end date, read by a surface that re-surfaces nothing,
// is silence forever (ranger-base-pm5zo).
//
// NOTHING ELSE RE-SURFACES ONE. MEASURED 2026-10-03, bd 0.50.3, both store
// classes: a bead whose defer_until is four weeks past is still absent from
// `bd ready`, on the SQLite queue and on a no-db store with a hand-written
// past date alike. The only thing that has ever made a park loud again is
// governance's own reader — and it keys on the date, which is exactly the
// field one store class discards (ranger-base-bwp7h). So a dateless park had
// no clock at all.
//
// THE CLOCK IS Updated, because it is the only one that dates the PARK.
// MEASURED 2026-10-03/04, bd 0.50.3, darwin 25.4.0:
//
//   - `bd defer <id> --until <date>` and `bd defer <id>` both stamp
//     updated_at at the moment of the park on a no-db store, while writing no
//     defer_until. The live store that prompted this agrees: five dateless
//     parks whose updated_at falls inside the 43 minutes the operator spent
//     parking them, over created_at values spanning the five and a half hours
//     before that.
//   - So Created is the WRONG clock, and not marginally: the earliest of
//     those five was created 5h28m before it was parked, and this row's
//     caller has already required the bead to be older than
//     attn_question_age. Keyed on Created, every one of them would be loud
//     the instant it was parked — ranger-base-nkjjg un-fixed.
//   - `bd comments add` does NOT move updated_at on that store class, so
//     writing a note on a parked question does not buy it another window.
//     `bd update --priority` and `--assignee` DO. That is this reading's one
//     imprecision, and it is in the safe direction: the row can be LATE,
//     never early, and what postpones it is somebody writing to this very
//     bead. A row that fires early is the symptom ranger-base-nkjjg was
//     filed on; a row that fires late is this one, a fortnight later.
//
// A ZERO Updated is quiet, matching what the caller does three lines above
// with a zero Created, and for the same reason: a clock that cannot be read
// does not date a park, and a row nobody can clear is the defect this
// predicate exists to avoid — fail quiet on a destructive-to-attention row,
// and say which ids are on the old path. MEASURED: there are none. Every
// record in both of the shop's stores carries updated_at, in the JSONL and in
// `bd list --json`; bd writes it on every create and every update.
func staleIndefinitePark(is BdIssue, now time.Time, max time.Duration) bool {
	if is.DeferUntil != nil {
		// A dated park is re-surfaced by its own date (deferredNow), on
		// both sides of it. This horizon must never reach one, or a park
		// the operator deliberately set a month out would be reported as
		// forgotten at the fortnight.
		return false
	}
	if is.Status != "deferred" || is.Updated.IsZero() {
		return false
	}
	return now.Sub(is.Updated) >= max
}

// ─── the work class (ADR 0006 §1, amended 2026-09-02) ────────────────────────
//
// One reader for one rule, because three surfaces answer with it and a
// second derivation is a second answer: the scorecard's class census
// (beadpulse.go), the shop pulse line `posse status`, the cockpit and the
// watch log print, and verify-after's filer, which stamps the class it
// inherits onto the bead it mints. Read through BeadClass; never re-derive
// from a title, a graph, or any label but `debt`.
//
// The rule, in the ADR's order — issue_type wins, then the label, then
// nothing:
//
//	issue_type feature -> feature
//	issue_type bug     -> bug
//	label debt         -> debt
//	otherwise          -> unclassified
//
// Type wins over the label deliberately: `-t bug` carrying `-l debt` is a
// filing error the groom clears, and until it does the bead is a bug. And
// unclassified is a REPORTED bucket, never an inferred class — a shop where
// most beads are unclassified must see that number, not a census quietly
// rounded into feature/bug/debt (ranger-base-dwlb1; 0 of 153 open beads
// carried `debt` on the day this was written, so the gap is the whole
// point).
const (
	ClassFeature      = "feature"
	ClassBug          = "bug"
	ClassDebt         = "debt"
	ClassUnclassified = "unclassified"
)

// classDebtRoute is `debt` as a Route (ADR 0103 D2) — the one of the four
// class names that is read off a bead's LABELS rather than off its
// issue_type, which is what makes it routing and the other three not.
//
// The class name stays a const because that is a different domain: it is the
// string the pulse line, the scorecard's columns and verify-after's class
// switch compare against, none of which is a bead label at all. The Route is
// derived FROM that const, so the two cannot drift — a rename moves both.
var classDebtRoute = staticRoute(ClassDebt,
	"it is a bead CLASS: BeadClass reads it off the labels, so every census and the shop pulse line count a bead carrying it as debt (beads.go)")

// BeadClasses is the REPORTING order, and it is the one the shop pulse line
// spells (`open 19F/59B/52D/13U`), so an eye moving from the line to the
// scorecard's table does not have to re-map the columns. It is deliberately
// NOT a precedence: verify-after picks the most urgent class of a batch in
// its own order (bug, feature, debt, unclassified — ADR 0006 §3), which is a
// different question from what order a census prints in.
var BeadClasses = []string{ClassFeature, ClassBug, ClassDebt, ClassUnclassified}

// BeadClass is the one reader of the class rule above.
func BeadClass(is BdIssue) string {
	switch is.IssueType {
	case ClassFeature:
		return ClassFeature
	case ClassBug:
		return ClassBug
	}
	if is.Labels.Has(classDebtRoute) {
		return ClassDebt
	}
	return ClassUnclassified
}

// Flush exports the database to its JSONL projection and leaves git alone:
// `bd sync --flush-only` is documented as "only export pending changes to
// JSONL (skip git operations)", where a plain `bd sync` also skips them
// today but does not say so in its name, and `bd sync --full` commits AND
// pushes (measured on 0.49.1, `bd sync --help`) — which no persona and no
// launcher of ours may do.
//
// It is what the launcher calls before committing the projection in the
// queue repo (ADR 0015 §4, queuejsonl.go): the database is the store of
// record, so committing without exporting first commits the state from
// before the close.
func (b Bd) Flush(dir string) error {
	_, err := b.run(dir, "sync", "--flush-only")
	return err
}

// ─── an empty list is a question (ADR 0071) ──────────────────────────────────
//
// On the pinned bd 0.50.3 a store whose database holds ZERO issues over a
// `.beads/issues.jsonl` that holds N answers every `--json` read verb with
// `[]`, exit 0, nothing on either stream (MEASURED 2026-10-09; the
// eight-fixture table that reaches the state, and the two ways in — a read
// over an uncommitted jsonl, and a read-only import that failed — are in
// docs/notes.d/ranger-base-a5st4.md). Every reader posse ships then printed
// "no ready work" over a queue it could not read: an unreadable queue and an
// empty one were the same bytes, on every stream the pass can see.
//
// So every reader of a bd issue LIST goes through listIssues below, and an
// empty parsed list is not an answer until bd's own count agrees with it.
// Posse reports and does not repair (ADR 0071 D4): the one verb that works
// is the operator's, and the two repairs differ in what they keep.

// listIssues runs a list verb, parses the rows, and asks emptyIsReadable
// before it serves an empty list as an answer. A non-empty answer is
// returned exactly as it was before this existed — no second call, no cost
// on a read that found anything.
func (b Bd) listIssues(dir string, args ...string) ([]BdIssue, error) {
	out, err := b.run(dir, args...)
	if err != nil {
		return nil, err
	}
	issues, err := parseBdIssues(out)
	if err != nil {
		return nil, err
	}
	if len(issues) == 0 {
		if err := b.emptyIsReadable(dir); err != nil {
			return nil, err
		}
		return nil, nil
	}
	return issues, nil
}

// emptyIsReadable answers whether an empty list read is the store's honest
// answer. Two reads, cheapest first, and both compare against ZERO only
// (ADR 0071 D2):
//
//   - the census, beadsHome(dir)/issues.jsonl. No file, or no record in it,
//     and there is no census to contradict bd with — a brand-new store
//     before its first bead, or a repo that is not a queue. No fork.
//   - bd's own `issue_count`, asked of the same store through its own front
//     door. Non-zero means the graph is there and this list was empty on its
//     own terms.
//
// NEVER equality, never a threshold. MEASURED 2026-10-09 on the live store
// of record: 2950 distinct ids in the jsonl against 2948 in bd — three
// tombstone rows `--all` does not list, and one id bd holds that 0.50.x has
// not flushed. The two counts drift on every busy day, so a reader that
// tried to reconcile them would be a second resolver over one fact; bd's
// count is the authority and the census is consulted only for "is there
// anything at all". Zero against a census holding a record is the only
// reading that is a defect by construction: a database holding no issue at
// all over a projection holding one is a database that never imported.
//
// The stale-past-zero class (two rows under a HEAD with three, a5st4
// finding 4) is deliberately NOT detected here — that is the lost-bead
// sweep's domain (beadloss.go) and bd's own flush discipline.
//
// An `info` that cannot answer (non-zero exit, missing field, unparseable)
// is the store being unreadable by a second route, and is returned as THAT
// error rather than swallowed into nil, nil: the whole of this record is
// that an unanswerable question does not read as "empty".
func (b Bd) emptyIsReadable(dir string) error {
	store := beadsHome(dir)
	if !censusHasRecord(filepath.Join(store, beadsJSONL)) {
		return nil
	}
	n, err := b.issueCount(dir)
	if err != nil {
		return err
	}
	if n > 0 {
		return nil
	}
	return &BdStoreUnreadError{Dir: dir, Store: store}
}

// censusHasRecord reports whether path holds at least one JSONL record — a
// line beginning `{`. It reads to the FIRST one and stops: the live census
// is 22.7 MB and the question is "at least one", never "how many".
//
// ReadSlice and not a Scanner, because a bead description makes a line of no
// bounded length: a record longer than the buffer comes back as
// ErrBufferFull with its HEAD in hand, which is all the first byte needs,
// and the rest of that line is skipped without allocating it.
func censusHasRecord(path string) bool {
	f, err := os.Open(path)
	if err != nil {
		return false
	}
	defer f.Close()
	r := bufio.NewReaderSize(f, 4096)
	for {
		line, err := r.ReadSlice('\n')
		if t := bytes.TrimSpace(line); len(t) > 0 && t[0] == '{' {
			return true
		}
		for err == bufio.ErrBufferFull {
			_, err = r.ReadSlice('\n')
		}
		if err != nil {
			return false
		}
	}
}

// bdInfo is the sliver of `bd info --json` this package reads. The count is
// a POINTER so a payload WITHOUT the field is told apart from one answering
// zero — and zero is the whole discriminator, so the two must never collapse
// (ADR 0071 D2, third bullet).
type bdInfo struct {
	IssueCount *int `json:"issue_count"`
}

// issueCount asks bd how many issues its store holds. `bd info` is a
// documented verb with a documented field, whose own help says it exists to
// "debug issues where bd is using an unexpected database" — which is why it
// is the discriminator here and not bd's `auto-import failed` warning
// sentence, a pinned binary's prose that is absent over half the fixtures
// anyway (ADR 0071, Alternatives rejected).
//
// Through runOnce and not run: the staleness self-heal `run` carries fires
// `sync --import-only`, which over this very state MEASURED exit 1
// (`import failed: ... issue_prefix config is missing`, 0 rows after, over
// both zero-row fixtures), so a retry here would buy nothing on the one
// store it would ever be asked about.
//
// Cost MEASURED 2026-10-09 on the live store of record, three runs: 0.49s,
// 0.54s, 0.68s, against 0.31-0.32s for `ready --json --limit 0`. It is paid
// only on an empty list read over a repo that has a census.
func (b Bd) issueCount(dir string) (int, error) {
	out, err := b.runOnce(dir, "info", "--json")
	if err != nil {
		return 0, err
	}
	var info bdInfo
	if jerr := json.Unmarshal(bytes.TrimSpace(out), &info); jerr != nil {
		return 0, Die("bd info --json: bad JSON output: %v", jerr)
	}
	if info.IssueCount == nil {
		return 0, Die("bd info --json: no issue_count field — the store cannot answer its own count")
	}
	return *info.IssueCount, nil
}

// BdStoreUnreadError is bd answering an empty list over a census that
// carries rows while holding zero issues itself: the store is unreadable,
// not empty. Typed and errors.As-able for the same reason BdHangError is —
// "the queue is empty" and "the queue could not be read" are different
// facts, and only the second one names a repair.
//
// Every caller already carries it honestly (ADR 0071 D5): ReadyAll returns
// it as a ScanError, dispatch prints `✗ ready scan failed` per repo and dies
// "the queue is unknown, not empty" when nothing was readable, `posse ready`
// dies the same way, governance collects it, and retire keeps "unreadable"
// apart from "no such bead" by name. The silent shape existed only because
// `[]` never reached those paths.
type BdStoreUnreadError struct {
	Dir   string // the repo the read was made from
	Store string // the beads dir bd is actually reading (beadsHome, redirect resolved)
}

// Error names the repair as the OPERATOR's and names the REPO to type it in,
// because on this instance the store of record is reached through a
// `.beads/redirect` and the repo a persona is sitting in is not the repo that
// owns the store (AGENTS.md, "Reading ANOTHER repo's queue": bd reads the
// DIRECTORY, so the chdir is the whole of it).
func (e *BdStoreUnreadError) Error() string {
	return fmt.Sprintf("bd store unreadable: %s holds 0 issues over a census (%s) that carries rows — bd 0.50.3's zero-row database (a read over an uncommitted jsonl, or a read-only import that failed — ADR 0071); posse does not repair it, the operator runs `bd import -i .beads/issues.jsonl` from %s, the repo that owns the store",
		e.Store, filepath.Join(e.Store, beadsJSONL), filepath.Dir(e.Store))
}

// IsBdStoreUnread reports whether err is bd's zero-row database over a
// census that holds rows.
func IsBdStoreUnread(err error) bool {
	var se *BdStoreUnreadError
	return errors.As(err, &se)
}

// BdWriteNotLandedError is a bd write that exited 0 and printed success, but
// whose read-back disagrees (ADR 0073 D3): the record posse re-read does not
// say what the write just claimed. Typed and errors.As-able for the same
// reason BdStoreUnreadError is — "it printed success" and "it actually
// landed" are different facts, and the rig this ADR is built on (34-36 of 48
// concurrent creates lost in no-db mode, exit 0 every time) is why neither
// may be inferred from the other. Never retried (ADR 0073 D3): a write whose
// read-back disagrees may still have landed under a race with the read
// itself, and a retry on top of a lost update races again.
type BdWriteNotLandedError struct {
	Verb string // the bd verb this write ran, e.g. "create", "close"
	ID   string // the issue the write was about
	Want string // what the write claimed — the title filed, the status set, the comment text, the blocker id, …
	Got  string // what the read-back actually found there
}

func (e *BdWriteNotLandedError) Error() string {
	return fmt.Sprintf("bd %s %s: exited 0 but the read-back disagrees — wanted %q, store holds %q (ADR 0073 D3, not retried)",
		e.Verb, e.ID, e.Want, e.Got)
}

// IsBdWriteNotLanded reports whether err is a bd write whose read-back found
// something other than what the write claimed.
func IsBdWriteNotLanded(err error) bool {
	var ne *BdWriteNotLandedError
	return errors.As(err, &ne)
}

// BdWriteUnverifiedError is a bd write whose read-back could not be run at
// all (ADR 0073 D3) — unlike BdWriteNotLandedError, this is silent about
// whether the write landed; only that posse could not check. Wraps the
// read's own error so Unwrap and errors.As both reach it alongside this
// type. Never retried, for the same reason: the write may have landed fine
// and a retry would duplicate it.
type BdWriteUnverifiedError struct {
	Verb string
	ID   string
	Err  error
}

func (e *BdWriteUnverifiedError) Error() string {
	return fmt.Sprintf("bd %s %s: could not be read back to confirm it landed — %v (ADR 0073 D3, not retried: it may have landed anyway)",
		e.Verb, e.ID, e.Err)
}

func (e *BdWriteUnverifiedError) Unwrap() error { return e.Err }

// IsBdWriteUnverified reports whether err is a bd write whose read-back
// itself could not be done.
func IsBdWriteUnverified(err error) bool {
	var ue *BdWriteUnverifiedError
	return errors.As(err, &ue)
}

// ListAll returns every issue in the repo, closed included (bd list --all,
// no limit) — the scorecard's raw material.
func (b Bd) ListAll(dir string) ([]BdIssue, error) {
	return b.listIssues(dir, "list", "--all", "--json", "--limit", "0")
}

// BdEdge is one row of a bead's `dependencies` as bd's `--json` renders it:
// the PARENT the edge points at, and the relation that names why.
//
// It is `depends_on_id` and nothing else of the row. The other side,
// `issue_id`, is the bead the row is already nested under, so reading it
// back would be one more way for a parse to disagree with where it found
// the edge.
type BdEdge struct {
	DependsOn string `json:"depends_on_id"`
	Type      string `json:"type"`
}

// BdLineageRow is one bead as the LINEAGE read sees it: its id, its labels,
// and its edges. Three fields of the row and not BdIssue's twenty, because
// this read's whole subject is the graph — see Lineage.
type BdLineageRow struct {
	ID     string     `json:"id"`
	Labels BeadLabels `json:"labels"`
	Edges  []BdEdge   `json:"dependencies"`
}

// Lineage is every bead in the store WITH ITS EDGES — `bd list --all --json`,
// the one read ADR 0102 D5 prices at 0.32s over 4,590 beads and the only
// listing that carries edges at all (`bd ready --json` carries none,
// MEASURED 2026-12-26 under ranger-base-3ye0z).
//
// It is `--all` and not the open list, which is the opposite of OpenIssues'
// reasoning and for a reason that only holds here: the freeze predicate asks
// about a bead's PARENT, and a parent is very often closed — the leak ADR
// 0102 was written for ran from closed source beads through verify beads to
// open findings. An open-only read would resolve no parent at all for most
// of the queue, which under the predicate's own fail-closed rule would hold
// every one of those beads.
//
// IT PARSES ITS OWN ROW TYPE rather than widening BdIssue. BdIssue is the
// shape every other listing in this file hands back and is compared,
// rendered and stored by a dozen readers; adding an edge list to it would
// put a field on all of them for one caller's sake. BdLineageRow names what
// this read is for.
//
// A SHORT OR EMPTY ANSWER IS NOT SOFTENED HERE, and that is deliberate.
// listIssues asks emptyIsReadable whether an empty list is the store's
// honest answer (ADR 0071 D2); this does not, because the predicate reading
// it already fails closed on a bead whose own row is absent (freezegate.go,
// frozenBy). An empty read therefore holds the whole queue rather than
// freezing nothing, which is stronger than any discriminator this call could
// take — and it costs no second fork on the ordinary pass.
func (b Bd) Lineage(dir string) ([]BdLineageRow, error) {
	out, err := b.run(dir, "list", "--all", "--json", "--limit", "0")
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil, nil
	}
	var rows []BdLineageRow
	if err := json.Unmarshal(trimmed, &rows); err != nil {
		return nil, Die("bd list --all: bad JSON output: %v", err)
	}
	return rows, nil
}

// Ready lists unblocked open work in the repo at dir, optionally filtered to
// one assignee (persona) — the head of the dispatch loop. --limit 0 lifts
// bd's default cap of 10 (rangerhq-47v): dispatch and the cockpit must see
// every unblocked bead, not the first page.
//
// It is `bd ready` MINUS `bd blocked`, because `bd ready` alone does not
// mean unblocked in every store bd makes (ranger-base-lpz0o). MEASURED
// 2026-09-01, one bd 0.50.3 binary, two stores, the same argv:
//
//	a store `bd init` writes today — .beads/config.yaml carries
//	`no-db: true`, JSONL only, no beads.db at all: `dep add <trigger>
//	<blocker>` against a blocker already holding `discovered-from:<trigger>`
//	is ACCEPTED, no cycle check, and <trigger> then comes back in `bd ready`
//	AND in `bd blocked` at once.
//
//	a SQLite beads.db (the operator's queue, and every repo an older bd
//	inited): the same add is REFUSED — "cannot add dependency: would create
//	a cycle", exit 1 — so the edge never lands and <trigger> stays ready.
//
// Either way the block does not take. Only its loudness varies, and which
// one a repo gets is a property of the store, not of the bd version — so no
// caller of ours may reason from the refusal, and none may take `bd ready`
// as the definition of unblocked. This asks the store its own "what is
// stuck" question and subtracts the answer, which is right under both
// shapes: on SQLite `bd blocked` lists nothing extra, and on the JSONL store
// it lists exactly the bead `bd ready` should not have.
//
// It cannot hide work whose blocker is gone: closing the blocker takes the
// bead out of `bd blocked` immediately — measured in both stores and both
// arms, with `bd ready` returning it again in the same breath.
//
// A `bd blocked` that fails makes the repo's queue UNKNOWN, not ready
// (rangerhq-llse), so the error is returned rather than swallowed: serving
// the raw `bd ready` set on a failed cross-check would put the silent shape
// back exactly when the store is least trustworthy. It costs one extra read
// per call — `bd blocked --json` measured at 0.13-0.17s against the 1551-bead
// queue db, the same as `bd ready` itself.
func (b Bd) Ready(dir, assignee string) ([]BdIssue, error) {
	args := []string{"ready", "--json", "--limit", "0"}
	if assignee != "" {
		args = append(args, "--assignee", assignee)
	}
	issues, err := b.listIssues(dir, args...)
	if err != nil {
		return nil, err
	}
	blocked, err := b.Blocked(dir)
	if err != nil {
		return nil, err
	}
	if len(blocked) == 0 {
		return issues, nil
	}
	stuck := make(map[string]bool, len(blocked))
	for _, r := range blocked {
		stuck[r.ID] = true
	}
	kept := issues[:0]
	for _, is := range issues {
		if !stuck[is.ID] {
			kept = append(kept, is)
		}
	}
	return kept, nil
}

// InProgress lists the repo's claimed work — every bead somebody is holding
// (`bd list --status in_progress`). The mirror of Ready, and the raw material
// of the cockpit's IN PROGRESS section (ADR 0004 §2): ready work is what is
// waiting, this is what is being done. --limit 0 for the same reason Ready
// carries it (rangerhq-47v) — the cockpit must see every held bead, not the
// first page.
func (b Bd) InProgress(dir string) ([]BdIssue, error) {
	return b.listIssues(dir, "list", "--status", "in_progress", "--json", "--limit", "0")
}

// OpenLabeledAny lists the repo's OPEN issues carrying at least one of the
// labels (`bd list --label-any a,b`). It is the governance surface's G3
// query: `-l question` / `-l risk` beads are decisions waiting on a human,
// and unlike Ready they are wanted whether or not they are unblocked — a
// question that is itself dep-blocked is still a question nobody answered.
//
// OPEN IS THIS FUNCTION'S PROMISE, NOT bd's. `bd list --label-any` drops
// closed rows on the shop's SQLite store (391 of 396 `-l qa` beads are
// closed and 5 come back) and KEEPS them on the `no-db: true` JSONL store
// `bd init` writes on bd 0.50.3 — both measured 2026-09-04 (ranger-base-
// bwrp8, found by ciwatch_live_test.go, which runs against a store of the
// second class and failed on it). Every reader here is asking what is still
// WAITING, and a closed bead is answered: G3 would count answered questions
// into a gate it is holding open, and the closed-dirty handoff's dedupe
// would adopt a handoff somebody already finished and never file the next
// one. So the closed rows are dropped HERE, where the doc comment promises
// it, on both store classes.
//
// The drop is a filter and not `--status open`, which would be a narrowing:
// bd's statuses are open, in_progress, blocked, deferred and closed, and
// `--status open` answers with only the first — measured on the shop store,
// `--label-any qa` is 3 open and 2 in_progress, and a held question is
// still unanswered. Only `closed` is an answer.
//
// --limit 0 for the same reason Ready carries it (rangerhq-47v): a capped
// page of a set the caller is counting is a silent undercount. A cap would
// apply BEFORE this filter runs, so on the keep-closed store it would be
// spent on rows about to be dropped — the reason this stays uncapped rather
// than merely paged.
func (b Bd) OpenLabeledAny(dir string, labels ...Route) ([]BdIssue, error) {
	if len(labels) == 0 {
		return nil, nil
	}
	args := append([]string{"list"}, labelAnySelector(labels)...)
	args = append(args, "--json", "--limit", "0")
	issues, err := b.listIssues(dir, args...)
	if err != nil {
		return nil, err
	}
	open := issues[:0]
	for _, is := range issues {
		if is.Status == "closed" {
			continue
		}
		open = append(open, is)
	}
	return open, nil
}

// OpenIssues is OpenLabeledAny with no label filter: every OPEN issue in
// the repo, by the same promise — closed rows dropped here on both store
// classes, in_progress/blocked/deferred kept, --limit 0. Its one reader is
// check 4 (RunGatesVulnPrivateScan, ranger-base-yno5e), which needs the
// open beads whose DESCRIPTION asks for withholding as well as the labelled
// ones, in one query.
//
// Not ListAll: `--all` hands back every closed bead too, only for this to
// drop them — MEASURED 2026-11-14 on the shop store, 0.25s for `list --all`
// against 0.06s for the bare list, and this runs inside every commit.
func (b Bd) OpenIssues(dir string) ([]BdIssue, error) {
	issues, err := b.listIssues(dir, "list", "--json", "--limit", "0")
	if err != nil {
		return nil, err
	}
	open := issues[:0]
	for _, is := range issues {
		if is.Status == "closed" {
			continue
		}
		open = append(open, is)
	}
	return open, nil
}

// AllLabeledAny is the same query with `--all` and no open filter: every
// issue carrying one of the labels, CLOSED ONES INCLUDED — and included on
// both store classes, where OpenLabeledAny excludes them on both.
//
// It exists for one reader — the merge-back handoff's dedupe
// (priorMergeBlocked) — and the two queries are kept apart rather than
// merged because the callers want opposite things from a closed row.
// OpenLabeledAny's readers (governance G3, the closed-dirty handoff) are
// asking what is still WAITING, and a closed bead is answered. This one is
// asking what has already been ANSWERED, and the answer is the whole point:
// a merge-back block closed do-not-land is a verdict, and re-asking costs a
// dispatched seat (ranger-base-j8qmj).
//
// --limit 0 for the reason Ready carries it and for a sharper one here:
// bd's default cap is 50 and the closed rows are the old ones, so a capped
// page of `--all` is exactly the page with the verdicts missing.
func (b Bd) AllLabeledAny(dir string, labels ...Route) ([]BdIssue, error) {
	if len(labels) == 0 {
		return nil, nil
	}
	args := append([]string{"list", "--all"}, labelAnySelector(labels)...)
	args = append(args, "--json", "--limit", "0")
	return b.listIssues(dir, args...)
}

// BdBlocked is one row of `bd blocked --json`: an issue that is not in
// `bd ready` because something else is holding it, and the ids doing the
// holding.
type BdBlocked struct {
	ID        string   `json:"id"`
	Status    string   `json:"status"`
	BlockedBy []string `json:"blocked_by"`
}

// Blocked lists every blocked issue in the repo with its blockers — ONE
// call for the whole graph, where `dep list --direction=up` is one call per
// bead asked about.
//
// That difference is the whole reason this exists. The governance surface's
// G3 asks "does this question hold work out of the queue" of every aging
// question bead; on the store this was written against that was 24 `dep
// list` calls per view (~4.5s of the ~5.6s measured, rangerhq-81y0), and
// this is one. It is also the better question: `dep list --direction=up`
// answers "what points at me", while this answers "what is actually stuck",
// which is what the row means.
func (b Bd) Blocked(dir string) ([]BdBlocked, error) {
	out, err := b.run(dir, "blocked", "--json")
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil, nil
	}
	var bl []BdBlocked
	if err := json.Unmarshal(trimmed, &bl); err != nil {
		return nil, Die("bd blocked: bad JSON: %v", err)
	}
	return bl, nil
}

// BdComment is one row of `bd comments <id> --json`. The text is what the
// escalation ladder's protocol prefixes (`BLOCKED:`, `REFUSED:`) are read
// out of — see govern.go's ladderSubtype.
type BdComment struct {
	ID      int       `json:"id"`
	IssueID string    `json:"issue_id"`
	Author  string    `json:"author"`
	Text    string    `json:"text"`
	Created time.Time `json:"created_at"`
}

// Comments returns an issue's comments, oldest first (bd's own order). The
// mirror of CommentCount, which is deliberately kept: a caller that only
// wants "are there any" should not pay to decode them.
func (b Bd) Comments(dir, id string) ([]BdComment, error) {
	out, err := b.run(dir, "comments", id, "--json")
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil, nil
	}
	var cs []BdComment
	if err := json.Unmarshal(trimmed, &cs); err != nil {
		return nil, Die("bd comments %s: bad JSON: %v", id, err)
	}
	return cs, nil
}

// ClaimLostError reports that the bead is held by somebody else: the claim
// went to another actor. Callers that race for work (dispatch) treat this as
// a clean skip; every other claim error is a real failure.
type ClaimLostError struct {
	ID     string
	Holder string
}

func (e ClaimLostError) Error() string {
	if e.Holder == "" {
		return fmt.Sprintf("claim on %s lost", e.ID)
	}
	return fmt.Sprintf("claim on %s lost: held by %s", e.ID, e.Holder)
}

// Claim claims an issue for actor, reporting resumed=true when the bead was
// already this actor's rather than freshly won. actor becomes the assignee —
// pass a persona name to claim on its behalf; "" uses bd's default actor
// (BD_ACTOR / git user).
//
// The id is resolved before the claim runs (requireExactID): bd resolves
// prefixes on `update --claim` as well, and a claim that lands on the wrong
// bead has already taken somebody else's work away by the time the answer
// can be checked (ranger-base-s92di).
//
// The exit code cannot decide this (rangerhq-kux): bd 0.49.1 refuses a claim
// with "already claimed by X" on stderr, empty stdout — and exit 0. So the
// outcome is read from the bead itself. A won claim prints the updated issue;
// anything else is settled by reading the bead back, which also covers the
// assignee-routed case: bd refuses --claim on a bead already assigned to this
// actor and leaves it open, so the status is set here instead.
func (b Bd) Claim(dir, id, actor string) (resumed bool, err error) {
	if err := b.requireExactID(dir, "update --claim", id); err != nil {
		return false, err
	}
	out, runErr := b.run(dir, bdArgs(actor, "update", id, "--claim", "--json")...)
	if runErr == nil {
		// The claim was won iff bd handed back the claimed issue — about the
		// id asked for. bd resolves prefixes (ranger-base-cz2nw measured the
		// same shape for `bd show`; ranger-base-n7lod measured it again for
		// `bd update --claim`): a wrong-id answer must fall through to Show
		// below rather than being trusted as a win.
		if issues, perr := parseBdIssues(out); perr == nil && len(issues) == 1 &&
			issues[0].ID == id &&
			issues[0].Status == "in_progress" && (actor == "" || issues[0].Assignee == actor) {
			return false, nil
		}
	}
	cur, showErr := b.Show(dir, id)
	if showErr != nil {
		if runErr != nil {
			return false, runErr
		}
		return false, showErr
	}
	if cur.Assignee == "" {
		// Nobody holds it and no claim came back: the update did not take.
		if runErr != nil {
			return false, runErr
		}
		return false, Die("bd update %s --claim: no claim taken (status %q, unassigned)", id, cur.Status)
	}
	// With no actor name there is nothing to compare the holder against, so
	// a refused claim reads as lost — the honest answer for `posse claim` and
	// the cockpit, which claim as the operator.
	if actor == "" || cur.Assignee != actor {
		return false, ClaimLostError{ID: id, Holder: cur.Assignee}
	}
	// Held by this actor already: an interrupted run, or a bead routed by
	// its assignee that bd will not --claim. The work is ours either way;
	// make the status say so rather than leaving it open forever.
	if cur.Status == "open" {
		if _, err := b.run(dir, bdArgs(actor, "update", id, "--status", "in_progress", "--json")...); err != nil {
			return false, err
		}
	}
	return true, nil
}

// bdArgs prefixes bd's global --actor flag (bd wants it before the verb).
func bdArgs(actor string, rest ...string) []string {
	if actor == "" {
		return rest
	}
	return append([]string{"--actor", actor}, rest...)
}

// Unclaim reverts a Claim: status back to open, assignee cleared. Used when
// the dispatcher claimed a bead on a persona's behalf but the prompt never
// reached the agent (rangerhq-81d) — leaving it claimed strands the bead
// as in_progress with nobody working it.
//
// The id is resolved before the update runs (requireExactID) for the same
// reason Close resolves it: bd prefix-resolves this verb too, and an unclaim
// on the wrong bead reopens and unassigns a bead somebody is working
// (ranger-base-s92di). The cockpit's unclaim takes a typed id.
//
// keepAssignee leaves the assignee in place: the bead was resumed, not
// claimed by this pass, so its routing was somebody else's decision (usually
// the operator's) and clearing it would throw that away (rangerhq-kux).
// It then reads the bead back (ADR 0073 D3): a write bd exits 0 for is not
// the record on a store that loses concurrent writes, and "open" is cheap to
// confirm against the same Show a caller would reach for anyway.
func (b Bd) Unclaim(dir, id, actor string, keepAssignee bool) error {
	if err := b.requireExactID(dir, "update --status open", id); err != nil {
		return err
	}
	args := []string{"update", id, "--status", "open"}
	if !keepAssignee {
		args = append(args, "--assignee", "")
	}
	if _, err := b.run(dir, bdArgs(actor, append(args, "--json")...)...); err != nil {
		return err
	}
	issue, err := b.Show(dir, id)
	if err != nil {
		return &BdWriteUnverifiedError{Verb: "update --status open", ID: id, Err: err}
	}
	if issue.Status != "open" {
		return &BdWriteNotLandedError{Verb: "update --status open", ID: id, Want: "open", Got: issue.Status}
	}
	return nil
}

// BdIDMismatchError is bd answering about a DIFFERENT id than the one asked
// for: its prefix resolution, the one failure shape that means a verb is
// about to act, or has just acted, on the wrong bead. It is a type rather
// than a sentence because requireExactID has to tell it apart from every
// OTHER reason a read can fail — see there (ranger-base-s92di).
type BdIDMismatchError struct {
	Verb     string
	Asked    string
	Answered string
}

func (e BdIDMismatchError) Error() string {
	return fmt.Sprintf("bd %s %s: answered about %s", e.Verb, e.Asked, e.Answered)
}

// Show fetches one issue's current state (bd show returns a one-item array).
//
// bd RESOLVES PREFIXES: `bd show <prefix>` returns rc=0 with the one issue
// that prefix names, even when that issue's id is not the id asked for.
// Bead ids on a store are not fixed width, so one full id being another's
// prefix is a shape a store can hold (ranger-base-cz2nw). Every caller here
// passes an id it already holds programmatically (a session's bead
// pointer, a `bd ready`/`bd list` result) rather than one typed by hand, so
// there is nothing that depends on prefix resolution succeeding — the
// mismatch is checked here rather than pushed onto each caller.
func (b Bd) Show(dir, id string) (BdIssue, error) {
	out, err := b.run(dir, "show", id, "--json")
	if err != nil {
		return BdIssue{}, err
	}
	issues, err := parseBdIssues(out)
	if err != nil || len(issues) == 0 {
		return BdIssue{}, Die("bd show %s: no issue in response", id)
	}
	if issues[0].ID != id {
		return BdIssue{}, BdIDMismatchError{Verb: "show", Asked: id, Answered: issues[0].ID}
	}
	return issues[0], nil
}

// requireExactID refuses a MUTATING verb whose id does not resolve to
// itself, before the verb runs.
//
// bd resolves prefixes on every verb that takes an id — measured live on
// 0.50.3 for `show` (ranger-base-cz2nw) and for `update --claim` and
// `close` (ranger-base-n7lod). Checking the ANSWER afterwards, which is
// what Bd.Close and Bd.Claim did, names the mistake but does not undo it:
// the store has already lost the longer bead, and the caller gets an error
// about a write that happened (ranger-base-s92di, finding 2 of the codex
// outside-in review). So the read comes FIRST: Bd.Show already reports the
// collision as a typed BdIDMismatchError, and this is that call with the
// verb named and both ids in the sentence the operator sees.
//
// It is on the verbs an operator can reach with an id TYPED BY HAND —
// `posse close`/`posse claim` (cmd/posse/main.go), the cockpit's claim and
// unclaim — because that is where a prefix is a plausible input at all. The
// id-taking verbs left without it (Comment, DepAdd) are only ever called
// with an id posse just read back from a listing or a create, which is the
// same argument Bd.Show's own comment makes; the answer-side checks stay
// where they are either way.
//
// ONE failure shape refuses, and it is deliberately not "the read failed".
// A read that answers about ANOTHER id is the prefix collision itself: the
// store holds a longer id, the verb is about to write to it, and refusing
// is the whole fix. A read that fails any other way — no such issue, a
// locked database, bd unreachable — says nothing about a collision, and
// there is no wrong write to prevent: bd refuses a verb on an id it cannot
// resolve, and the answer-side check is still there for the case where it
// resolves one anyway. Failing CLOSED on those would turn every unreadable
// store into a refused close while preventing nothing, so this fails open
// on them, and the verb reports its own error as it always did.
func (b Bd) requireExactID(dir, verb, id string) error {
	var mismatch BdIDMismatchError
	if _, err := b.Show(dir, id); errors.As(err, &mismatch) {
		return Die("bd %s %s: refusing to write, that id resolves to %s — pass the full id",
			verb, id, mismatch.Answered)
	}
	return nil
}

// BdDep is one entry of `bd dep list <id> --json`: a parent of the issue
// with the relation type (blocks | discovered-from | parent-child | …).
type BdDep struct {
	BdIssue
	DependencyType string `json:"dependency_type"`
}

// DepList returns the issue's dependencies (parents) with relation types.
func (b Bd) DepList(dir, id string) ([]BdDep, error) {
	return b.deps(dir, id, "")
}

// DepAdd makes id depend on (be blocked by) blocker: `bd dep add <id>
// <blocker>`, whose default type is `blocks`. It is the ASK rung's own
// mechanism — the edge that takes a bead out of `bd ready` until a question
// is answered — and dispatch files one for a bead it has stopped
// re-prompting (settleopen.go).
//
// The exit code is deliberately NOT the whole answer: an edge that is
// already there is a refusal with nothing wrong, and ADR 0073 D3 extends
// that same rule to the write that lands cleanly and loses the race anyway —
// so this reads the graph back itself rather than leaving it to callers, and
// an edge DepList finds reads as landed whatever the add's own exit code
// said. Only when the graph does not carry it does the add's own error (the
// more specific of the two, when there is one) stand.
func (b Bd) DepAdd(dir, id, blocker, actor string) error {
	_, addErr := b.run(dir, bdArgs(actor, "dep", "add", id, blocker)...)
	deps, err := b.DepList(dir, id)
	if err != nil {
		if addErr != nil {
			return addErr
		}
		return &BdWriteUnverifiedError{Verb: "dep add", ID: id, Err: err}
	}
	for _, d := range deps {
		if d.ID == blocker {
			return nil
		}
	}
	if addErr != nil {
		return addErr
	}
	return &BdWriteNotLandedError{Verb: "dep add", ID: id, Want: blocker, Got: bdDepIDs(deps)}
}

// bdDepIDs renders a dependency listing as BdWriteNotLandedError's Got: the
// ids DepList actually found, so the sentence says what IS there rather than
// only what is not.
func bdDepIDs(deps []BdDep) string {
	if len(deps) == 0 {
		return "no dependencies"
	}
	ids := make([]string, len(deps))
	for i, d := range deps {
		ids[i] = d.ID
	}
	return strings.Join(ids, ", ")
}

// Dependents returns the issues that depend on this one — the child side of
// a handoff edge (ADR 0006 §1: `discovered-from` is the edge a handoff
// leaves behind). `bd dep list --direction=up`.
func (b Bd) Dependents(dir, id string) ([]BdDep, error) {
	return b.deps(dir, id, "up")
}

func (b Bd) deps(dir, id, direction string) ([]BdDep, error) {
	args := []string{"dep", "list", id, "--json"}
	if direction != "" {
		args = append(args, "--direction="+direction)
	}
	out, err := b.run(dir, args...)
	if err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil, nil
	}
	var deps []BdDep
	if err := json.Unmarshal(trimmed, &deps); err != nil {
		return nil, Die("bd dep list %s: bad JSON: %v", id, err)
	}
	return deps, nil
}

// CommentCount returns how many comments an issue has (0 on any error —
// the prompt only says "comments carry decisions" when it knows).
func (b Bd) CommentCount(dir, id string) int {
	out, err := b.run(dir, "comments", id, "--json")
	if err != nil {
		return 0
	}
	var cs []json.RawMessage
	if json.Unmarshal(bytes.TrimSpace(out), &cs) != nil {
		return 0
	}
	return len(cs)
}

// Close marks an issue done.
//
// bd RESOLVES PREFIXES on `close` too (ranger-base-n7lod, the same shape
// ranger-base-cz2nw measured for `bd show`): rc=0 with the wrong issue
// closed when id is a strictly-shorter prefix of another. `posse close <id>`
// takes that id from the operator's hand (cmd/posse/main.go), so the prefix
// is a real input here and not a theoretical one.
//
// TWO checks, and the ORDER is the point (ranger-base-s92di). The id is
// resolved first (requireExactID), so a prefix is refused BEFORE bd closes
// the bead it names — the earlier version of this function checked only the
// answer, which reported the wrong close accurately and one call too late.
// The answer check stays as the second line: it is what catches a bd whose
// resolution changes between the two calls, or a store that gained a
// colliding id in between.
//
// A THIRD check follows, and it is ADR 0073 D3's: the two above read bd's
// own answer on the wire, which is exactly what a lost update still prints
// on its way out (exit 0, the closed issue echoed back) even when the write
// never survives a concurrent one. So the bead is read back with a Show that
// owes that answer nothing, and only that read decides landed.
func (b Bd) Close(dir, id, actor string) error {
	if err := b.requireExactID(dir, "close", id); err != nil {
		return err
	}
	argv := bdArgs(actor, "close", id, "--json")
	if err := b.refuseIfCrossing(dir, argv); err != nil {
		return err
	}
	out, err := b.run(dir, argv...)
	if err != nil {
		return err
	}
	issues, perr := parseBdIssues(out)
	if perr != nil || len(issues) == 0 {
		return Die("bd close %s: no issue in response", id)
	}
	if issues[0].ID != id {
		return BdIDMismatchError{Verb: "close", Asked: id, Answered: issues[0].ID}
	}
	issue, serr := b.Show(dir, id)
	if serr != nil {
		return &BdWriteUnverifiedError{Verb: "close", ID: id, Err: serr}
	}
	if issue.Status != "closed" {
		return &BdWriteNotLandedError{Verb: "close", ID: id, Want: "closed", Got: issue.Status}
	}
	return nil
}

// BdNew is a bead to file: the fields the harness itself ever sets. The
// only writer today is verify-after (ADR 0006 §3) — personas file their own
// beads by typing `bd create`, which is the point.
type BdNew struct {
	Title       string
	Description string
	Assignee    string
	Labels      []string
	Deps        []string // "type:id" — e.g. "discovered-from:rangerhq-8q3"
	Priority    string   // "" = bd's default
	// Type is bd's `-t`: bug | feature | task | epic | chore | decision
	// (measured on bd 0.50.3's `bd create --help`). "" passes no flag and
	// leaves bd's own default, which is `task` — and `task` with no `debt`
	// label is the UNCLASSIFIED bucket ADR 0006 §1 reports rather than
	// guesses at, so an empty Type is an answer here, not a gap.
	Type  string
	Actor string // bd audit actor
}

// Create files a bead and returns its id. bd --json answers with the created
// issue as an object; the array form and a bare id are both accepted so a bd
// that changes its mind does not break the caller.
//
// The id this parses out of bd's own stdout is exactly what a lost update
// still prints (ADR 0073's rig: 34-36 of 48 concurrent creates exited 0 with
// a printed id and were gone), so it is not the answer — it is read back
// with a Show, independent of this call, before Create reports success.
func (b Bd) Create(dir string, n BdNew) (string, error) {
	args := []string{"create", n.Title, "--json"}
	if n.Description != "" {
		args = append(args, "-d", n.Description)
	}
	if n.Assignee != "" {
		args = append(args, "-a", n.Assignee)
	}
	if len(n.Labels) > 0 {
		args = append(args, "-l", strings.Join(n.Labels, ","))
	}
	if len(n.Deps) > 0 {
		args = append(args, "--deps", strings.Join(n.Deps, ","))
	}
	if n.Priority != "" {
		args = append(args, "-p", n.Priority)
	}
	if n.Type != "" {
		args = append(args, "-t", n.Type)
	}
	argv := bdArgs(n.Actor, args...)
	if err := b.refuseIfCrossing(dir, argv); err != nil {
		return "", err
	}
	out, err := b.run(dir, argv...)
	if err != nil {
		return "", err
	}
	// bd prints its advisory notes on stderr, but a note that ever lands on
	// stdout must not cost us the id: start at the first JSON delimiter.
	trimmed := bytes.TrimSpace(out)
	if i := bytes.IndexAny(trimmed, "{["); i > 0 {
		trimmed = trimmed[i:]
	}
	id := ""
	var one BdIssue
	if json.Unmarshal(trimmed, &one) == nil && one.ID != "" {
		id = one.ID
	} else if issues, perr := parseBdIssues(trimmed); perr == nil && len(issues) == 1 && issues[0].ID != "" {
		id = issues[0].ID
	} else if t := strings.TrimSpace(string(trimmed)); beadIDRe.MatchString(t) {
		id = t
	} else {
		return "", Die("bd create: no issue id in response")
	}
	issue, serr := b.Show(dir, id)
	if serr != nil {
		return id, &BdWriteUnverifiedError{Verb: "create", ID: id, Err: serr}
	}
	if issue.Title != n.Title {
		return id, &BdWriteNotLandedError{Verb: "create", ID: id, Want: n.Title, Got: issue.Title}
	}
	return id, nil
}

// SetDescription REPLACES an issue's description. bd has no patch verb for
// this field, so the caller renders the whole body and this writes it —
// which makes every caller's job "re-render from the current facts", never
// "edit what is there".
//
// Its one caller is the merge-back handoff's restatement (restateMergeBlocked):
// an open block whose obstacle has changed under it is a bead posse wrote,
// about a branch posse owns, and the text being corrected is text posse
// generated. Nothing here rewrites a description a HUMAN wrote, and nothing
// should — a persona's own words are not posse's to replace.
//
// The id is resolved before the update runs (requireExactID) for the reason
// Close and Unclaim resolve theirs: bd prefix-resolves this verb, and a
// description written onto the wrong bead destroys whatever that bead said
// (ranger-base-s92di).
// It then reads the description back (ADR 0073 D3), for the same reason
// Close and Create do: the exit code bd prints is not the record on a store
// that can lose a concurrent write and say nothing about it.
func (b Bd) SetDescription(dir, id, desc, actor string) error {
	if err := b.requireExactID(dir, "update --description", id); err != nil {
		return err
	}
	argv := bdArgs(actor, "update", id, "-d", desc, "--json")
	if err := b.refuseIfCrossing(dir, argv); err != nil {
		return err
	}
	if _, err := b.run(dir, argv...); err != nil {
		return err
	}
	issue, serr := b.Show(dir, id)
	if serr != nil {
		return &BdWriteUnverifiedError{Verb: "update --description", ID: id, Err: serr}
	}
	if issue.Description != desc {
		return &BdWriteNotLandedError{Verb: "update --description", ID: id, Want: desc, Got: issue.Description}
	}
	return nil
}

// Comment adds a comment to an issue, then reads the comment back (ADR 0073
// D3): the match is exact text, the author when actor is set, and a
// created_at not before this call started — truncated to the second, bd's
// own stamping resolution — so a stale comment this same text already left
// on an earlier pass is never mistaken for this write landing.
func (b Bd) Comment(dir, id, text, actor string) error {
	argv := bdArgs(actor, "comments", "add", id, text)
	if err := b.refuseIfCrossing(dir, argv); err != nil {
		return err
	}
	start := time.Now()
	if _, err := b.run(dir, argv...); err != nil {
		return err
	}
	cs, err := b.Comments(dir, id)
	if err != nil {
		return &BdWriteUnverifiedError{Verb: "comments add", ID: id, Err: err}
	}
	if !bdCommentLanded(cs, text, actor, start) {
		return &BdWriteNotLandedError{Verb: "comments add", ID: id, Want: text, Got: bdCommentsGot(cs)}
	}
	return nil
}

// bdCommentLanded is ADR 0073 D3's Comment row: an exact-text match, the
// author too when actor was passed (an actor-less call stamps whatever bd's
// own default resolves to, which this cannot predict), and a created_at that
// is not BEFORE the write started — both truncated to the second, bd's own
// timestamp resolution, so a write landing in the same wall-clock second it
// started still counts.
func bdCommentLanded(cs []BdComment, text, actor string, start time.Time) bool {
	startSec := start.Truncate(time.Second)
	for _, c := range cs {
		if c.Text != text {
			continue
		}
		if actor != "" && c.Author != actor {
			continue
		}
		if c.Created.Truncate(time.Second).Before(startSec) {
			continue
		}
		return true
	}
	return false
}

// bdCommentsGot renders BdWriteNotLandedError's Got for a comment write: not
// the whole list, just whether there was anything there to miss by.
func bdCommentsGot(cs []BdComment) string {
	if len(cs) == 0 {
		return "no comments"
	}
	return fmt.Sprintf("%d comment(s), none matching", len(cs))
}

// ─── multi-repo aggregation ──────────────────────────────────────────────────

// BeadsDirs is where ready work is gathered from: every configured `beads:`
// path, or the current directory when the key is absent. Configured paths are
// kept even when they cannot be resolved so ReadyAll can report their queues
// as unknown; dropping them here can silently turn an all-missing list into
// the caller's cwd. A present-but-empty list names no repos.
func (a *App) BeadsDirs() []string {
	var out []string
	for _, d := range YamlList(a.ConfigPath, "beads") {
		out = append(out, ExpandTilde(d))
	}
	if len(out) == 0 && !yamlHasKey(a.ConfigPath, "beads") {
		cwdFallbackNotice(noticeWriter, a.ConfigPath)
		out = append(out, "")
	}
	return out
}

var cwdFallbackNotices sync.Map

// noticeWriter is where BeadsDirs says it fell back. A var only so a test can
// assert the silence half of this fix — that a configured `beads:` key emits
// nothing — which is not observable if the notice goes straight to os.Stderr.
var noticeWriter io.Writer = os.Stderr

// cwdFallbackNotice is the other half of rangerhq-wmrb. Whether the cwd
// fallback should exist was settled elsewhere and kept (ranger-base-5b5), so
// the defect that survives is not the fallback — it is that it says nothing.
// A scan that FAILS in the cwd now names it (DirLabel), but a scan that
// SUCCEEDS was the silent case the bead is titled for: `posse dispatch` typed
// in the wrong directory, or run under a second instance whose config never
// set `beads:`, dispatches whatever repo the process happened to start in and
// looks exactly like a correct pass. One line on stderr is the whole fix: the
// queue is still served, and the operator can see which repo served it.
//
// Read-only and said once per config path, for legacyHomeNotice's reason —
// BeadsDirs is called several times per command, and a notice that repeats is
// a notice that gets filtered out.
func cwdFallbackNotice(stderr io.Writer, configPath string) {
	if stderr == nil {
		return
	}
	if _, loaded := cwdFallbackNotices.LoadOrStore(configPath, struct{}{}); loaded {
		return
	}
	fmt.Fprintf(stderr, "posse: no `beads:` in %s — using the process cwd %s as the only beads source\n",
		AbbrevHome(configPath), cwdLabel())
}

// RepoIssue is a BdIssue tagged with the repo it came from.
type RepoIssue struct {
	BdIssue
	Dir string
}

// ScanError is one repo's failed scan, carrying the repo so a caller can
// name it. It exists so an aggregated scan can hand back its failures
// instead of folding them into an empty result (rangerhq-llse): a repo that
// could not be read is a repo whose queue is UNKNOWN, and reporting that as
// "no ready work" is how a --watch loop goes idle without saying why.
type ScanError struct {
	Dir string
	Err error
}

func (e ScanError) Error() string { return DirLabel(e.Dir) + ": " + e.Err.Error() }
func (e ScanError) Unwrap() error { return e.Err }

// DirLabel names a beads source for the operator. The "" BeadsDirs returns
// for an absent `beads:` key is not "no directory": it is the process cwd,
// which is what bd inherits when cmd.Dir is unset. Rendering it verbatim is
// how a failed scan of that source came out as `ready scan failed: :`, an
// error naming no repo at all — the silent-cwd hazard (rangerhq-wmrb) wearing
// an error message. Whether the cwd fallback is the right default is settled
// elsewhere and deliberately (ranger-base-5b5 kept it, and reports configured
// paths that do not resolve rather than dying); what is not defensible is
// running there without saying so. The suffix is the point: it tells the
// operator this source came from the fallback, not from config.yaml.
func DirLabel(dir string) string {
	if dir != "" {
		return AbbrevHome(dir)
	}
	return cwdLabel() + " (process cwd)"
}

// cwdLabel names the directory bd inherits when cmd.Dir is unset.
func cwdLabel() string {
	wd, err := os.Getwd()
	if err != nil {
		return "the process cwd"
	}
	return AbbrevHome(wd)
}

// UnresolvedDirs is the configured paths that are not there at all, as
// ScanErrors. BeadsDirs keeps an unresolvable path on purpose (ranger-base-5b5)
// so callers can name it, and a caller that reaches bd learns of it from bd's
// own chdir failure. The git census cannot: it is deliberately quiet where a
// repo has no census (beadloss.go, TestLostBeadsQuietWithoutACensus), which
// makes "no repo here" read exactly like "nothing was ever dropped here". A
// caller that walks BeadsDirs without bd asks this instead. "" is the cwd
// fallback for the unset key and always resolves.
func UnresolvedDirs(dirs []string) []error {
	var failed []error
	for _, d := range dirs {
		if d == "" {
			continue
		}
		st, err := os.Stat(d)
		switch {
		case err != nil:
			failed = append(failed, ScanError{Dir: d, Err: Die("no such directory")})
		case !st.IsDir():
			failed = append(failed, ScanError{Dir: d, Err: Die("not a directory")})
		}
	}
	return failed
}

// ReadyAll aggregates ready work across the configured beads repos. Repos
// whose bd call fails (most commonly: no database) are skipped rather than
// fatal — the cockpit shouldn't die because one repo isn't bd-initialized
// yet — but they come back as ScanErrors, and every caller must say so.
// Skipping is not the same as finding nothing there.
//
// The result is ONE queue, ordered by OrderBeads across every source, not a
// concatenation of per-repo lists (ranger-base-xotg). The concatenation is
// exactly where priority died: each repo's beads kept whatever order bd's
// query gave them and the second repo's P1 landed behind the first repo's
// P3s, so raising a bead's priority moved it backward. Sorting here rather
// than at each call site means a queue can only be read in queue order —
// `posse ready`, the cockpit's READY WORK, and the dispatch pass alike.
func (b Bd) ReadyAll(a *App, assignee string) ([]RepoIssue, []error) {
	var out []RepoIssue
	var failed []error
	for _, dir := range a.BeadsDirs() {
		issues, err := b.Ready(dir, assignee)
		if err != nil {
			failed = append(failed, ScanError{Dir: dir, Err: err})
			continue
		}
		for _, is := range issues {
			out = append(out, RepoIssue{BdIssue: is, Dir: dir})
		}
	}
	OrderBeads(out, false)
	return out, failed
}

// InProgressAll aggregates claimed work across the configured beads repos —
// the mirror of ReadyAll, skipping repos whose bd call fails so a repo that
// isn't bd-initialized cannot take the cockpit down. It stays silent about
// them: this list is a display, and the queue dispatch acts on is ReadyAll's.
func (b Bd) InProgressAll(a *App) []RepoIssue {
	var out []RepoIssue
	for _, dir := range a.BeadsDirs() {
		issues, err := b.InProgress(dir)
		if err != nil {
			continue
		}
		for _, is := range issues {
			out = append(out, RepoIssue{BdIssue: is, Dir: dir})
		}
	}
	return out
}

func parseBdIssues(out []byte) ([]BdIssue, error) {
	trimmed := bytes.TrimSpace(out)
	if len(trimmed) == 0 || string(trimmed) == "null" {
		return nil, nil
	}
	var issues []BdIssue
	if err := json.Unmarshal(trimmed, &issues); err != nil {
		return nil, Die("bd: bad JSON output: %v", err)
	}
	return issues, nil
}
