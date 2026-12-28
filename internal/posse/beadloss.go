package posse

// A bead's store of record is bd's SQLite database. `.beads/issues.jsonl` is
// a projection of it: bd's daemon exports the database to the file after
// every mutation and re-imports the file whenever it changes — both
// directions automatic, unattended, and interleaved with a `git pull`.
//
// The import direction can DELETE. `bd import --no-git-history` documents the
// behaviour it turns off: a "git history backfill for deletions" that reads
// the JSONL's git log and removes from the database whatever a commit
// dropped. The daemon's mutation log names create/status/comment/update and
// has no delete event at all, so that path leaves no line anywhere — no bd
// comment, no log entry, no sync commit. That is how rangerhq-b8i (closed,
// with committed work at 33f9645) and rangerhq-ja2 left the database on
// 2026-08-21: their rows went, and `events`/`comments`/`dependencies` went
// with them on the foreign key's ON DELETE CASCADE (rangerhq-fuom).
//
// posse never deletes a bead — no call site passes `delete` to bd, and
// verify-after only reads and creates — so this is not a guard on posse's own
// writes. It is the alarm the substrate does not ring. Every id a committed
// issues.jsonl ever carried is a git-durable census entry, and the diff is
// cheap to walk: an id the census carries that bd can no longer resolve is
// either a deliberate deletion — which must say so in `.beads/deleted.jsonl`
// — or a bead that vanished silently, which is the thing to shout about.

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	// beadsDirName is where bd keeps a repo's database and its projections
	// — the directory a redirect relocates. The three names below are
	// relative to it, not to a repo root, because under ADR 0012 D3-C the
	// directory bd reads is in a different repo from the one `beads:` names.
	beadsDirName = ".beads"
	// beadsJSONL is the projection bd exports and git tracks — the census.
	beadsJSONL = "issues.jsonl"
	// beadsDeleted is the deliberate-deletion ledger: the record a deletion
	// must leave. It is a sibling of issues.jsonl, tracked by git (nothing
	// in .beads/.gitignore covers it) and never read by bd, so writing it
	// cannot itself perturb the database this file is trying to protect.
	beadsDeleted = "deleted.jsonl"
	// beadsRedirect is bd's cross-repo mount point: a file naming the .beads
	// directory bd should read and write instead of this one.
	beadsRedirect = "redirect"
	// beadsLineCap is how long a census line may be before the walk refuses
	// to read it. A bead's whole description is on one line, so bufio's 64K
	// default truncates the long ones into unparseable halves — and a half
	// line is worse than a refusal, because it parses as nothing and the
	// census goes quiet about a bead it cannot see. Named once because it
	// bounds the walks in BOTH directions now: it is the one thing
	// gitBeadLines holds per line, so it is also this file's whole answer to
	// "how much does the census cost".
	beadsLineCap = 8 * 1024 * 1024
)

// LostBead is a bead a committed issues.jsonl once carried, that bd can no
// longer resolve, and that the deletion ledger does not account for. Record
// is its last JSONL line verbatim: the provenance the database no longer
// holds, and the only thing a restore could be built from.
type LostBead struct {
	ID       string
	Title    string
	Status   string
	Assignee string
	Commit   string    // the commit whose diff dropped it
	When     time.Time // that commit's author time
	Record   string    // its last JSONL line, verbatim
}

// DeletionRecord is one line of .beads/deleted.jsonl — a deletion somebody
// owns. Record carries the bead itself so the ledger is the restore source
// too: once the row is gone from bd, git history and this file are all that
// is left of it. It also does a second job: a rebase or squash rewrites
// Commit out of the history the census walks entirely, and Record is then
// the only thing sameRemoval has left to compare against a replay of the
// same drop under a new sha (ranger-base-6mbz).
//
// Commit is the removal this record accounts for — LostBead.Commit, not a
// clock. A ledger keyed by id alone exempts the id for the life of the repo,
// so a bead restored by `bd import` and then lost again leaves as silently as
// the first time (rangerhq-6he5). Keying on the commit is what makes the
// second loss a new one: git's sha names the removal exactly, where a
// timestamp cannot — commit times are second-granular and At comes from
// whoever called RecordDeletions.
type DeletionRecord struct {
	ID     string          `json:"id"`
	Reason string          `json:"reason"`
	By     string          `json:"by"`
	At     time.Time       `json:"at"`
	Commit string          `json:"commit,omitempty"`
	Record json.RawMessage `json:"record,omitempty"`
}

// LostBeads reports the beads dir has lost without a record. Order is newest
// loss first, then by id.
//
// A repo that is not a git checkout, or whose issues.jsonl git has never
// seen, has no census and so no findings — nil, nil, not an error. This runs
// at the head of a dispatch pass on every configured repo, and a repo that
// cannot be censused must not stop the fleet or say so every pass.
func LostBeads(bd Bd, dir string) ([]LostBead, error) {
	removed, err := removedBeads(dir)
	if err != nil {
		return nil, err
	}
	if len(removed) == 0 {
		return nil, nil
	}
	live, err := bd.ListAll(dir)
	if err != nil {
		return nil, err
	}
	for _, is := range live {
		delete(removed, is.ID)
	}
	ledger, err := ReadDeletionLedger(dir)
	if err != nil {
		return nil, err
	}
	home := beadsHome(dir)
	for id, recs := range ledger {
		lb, ok := removed[id]
		if !ok {
			continue
		}
		// SOME record for the id must cover the removal the census found.
		// One record owns one removal (rangerhq-6he5), so an id with two
		// removals has two records and only one of them covers this one;
		// asking "does any of them" is what keeps the answer independent
		// of the order of an append-only file that git merges, rebases
		// replay and an operator can dedupe by hand (rangerhq-fknq).
		//
		// Covering is sameRemoval, not sha equality: git attributes one
		// removal to more than one commit, so the sha the census reports
		// for a removal moves as history grows (ranger-base-ntsz).
		//
		// A record with no commit predates the field, and the whole of a
		// pre-dc2bc16 ledger looks like that: it must go on exempting the
		// id rather than alarm about deletions it already owns. But the arm
		// is compatibility, not an override — once ANY record for this id
		// names a commit, the writer that produced them keys on removals,
		// and a commit-less line among them cannot claim one those records
		// do not name. That is rangerhq-6he5 reachable through a single
		// appended line, and it is the half that goes silent; the arm's own
		// failure direction is a false alarm, which --record answers.
		var covered, modern bool
		for _, rec := range recs {
			if rec.Commit != "" {
				modern = true
				covered = covered || sameRemoval(home, id, rec.Commit, lb.Commit, rec.Record, json.RawMessage(lb.Record))
			}
		}
		if covered || !modern {
			delete(removed, id)
		}
	}
	lost := make([]LostBead, 0, len(removed))
	for _, lb := range removed {
		lost = append(lost, lb)
	}
	sort.Slice(lost, func(i, j int) bool {
		if !lost[i].When.Equal(lost[j].When) {
			return lost[i].When.After(lost[j].When)
		}
		return lost[i].ID < lost[j].ID
	})
	return lost, nil
}

// removedBeads walks the JSONL's diff history newest-first and keeps, per id,
// the most recent commit that removed its line. An id removed and later put
// back is still in here; the caller drops it when bd resolves it, which is
// the authority — the census only says "git saw this id leave".
//
// A repo that is not a git checkout, or whose issues.jsonl git has never
// seen, has no census and so no findings — nil, nil, not an error (gitBead
// failing is that case, not a scan failure). --diff-merges=first-parent asks
// git for a merge commit's net diff against its first parent, which `-p`
// alone never prints (rangerhq-boco).
//
// That makes the commit reported here a moving answer, and rangerhq-boco's
// claim that it does not — "a removal on a branch is still attributed to that
// commit" — was wrong (ranger-base-ntsz). The walk does still visit the side
// commit, but merging the branch shows the same removal in the merge's net
// diff, and the merge is newer, so the newest-first slot moves off the side
// commit onto the merge. Nothing downstream may treat this sha as the
// removal's identity: sameRemoval is how a reader asks whether two shas are
// one removal.
//
// It STREAMS that history rather than reading it into memory (gitBeadLines),
// because `log -p` over the census is the largest thing posse reads
// anywhere: 767 MB of it on this instance in December 2026, against a 41 MB
// store, because the output's size is the history's and not the file's.
// Slurping it cost 2.3 GB of peak RSS once a pass (ranger-base-3ywg2).
func removedBeads(dir string) (map[string]LostBead, error) {
	removed := map[string]LostBead{}
	sha, when := "", time.Time{}
	run, scan := gitBeadLines(beadsHome(dir), func(line []byte) bool {
		if len(line) > 0 && line[0] == 0 {
			sha, when = parseCommitStamp(string(line[1:]))
			return true
		}
		// One JSON object per line, so a removed bead is exactly "-{…}".
		if !bytes.HasPrefix(line, []byte("-{")) {
			return true
		}
		var is BdIssue
		if json.Unmarshal(line[1:], &is) != nil || is.ID == "" {
			return true
		}
		if _, seen := removed[is.ID]; seen {
			return true // newest-first: the first removal we meet is the last one
		}
		// string() COPIES, which is what makes keeping it legal: line is
		// the scanner's buffer and the next line overwrites it.
		removed[is.ID] = LostBead{
			ID: is.ID, Title: is.Title, Status: is.Status, Assignee: is.Assignee,
			Commit: sha, When: when, Record: string(line[1:]),
		}
		return true
	}, "log", "--format=%x00%H %at", "-p", "--diff-merges=first-parent", "--no-renames", "--", beadsJSONL)
	if run != nil {
		return nil, nil
	}
	// A line over the scanner's cap ends the walk mid-history with no error
	// from Scan itself — the scan error is the only thing that tells the
	// caller this census is partial rather than complete, and a mechanism
	// whose whole contract is "a loss cannot stay quiet" must not go quiet
	// here.
	if scan != nil {
		return nil, fmt.Errorf("scanning %s history: %w", beadsJSONL, scan)
	}
	return removed, nil
}

// sameRemoval reports whether a deletion recorded against commit rec is the
// removal the census attributed to commit found — one removal seen under two
// shas, rather than two removals.
//
// git blames a removal on every commit whose diff drops the line, so the sha
// the census reports moves as history grows: merge the branch that dropped a
// bead and the merge's first-parent diff drops it again, newer than the side
// commit the ledger recorded (ranger-base-ntsz). Ancestry alone cannot tell
// that from a real second loss, because the first drop is an ancestor of the
// second one too. What separates them is that a second loss needs the line
// back first: rec and found are the same removal exactly when rec is an
// ancestor of found and nothing between them puts the id back. A restore in
// the range is rangerhq-6he5's second loss and must stay a finding.
//
// A record naming a commit that is not an ancestor at all — a record from
// another, still-unmerged line of history that never carried the id into
// found's history (ranger-base-ntsz's off-history case) — covers nothing.
// But a rebase or a squash merge ALSO make rec a non-ancestor of found, for a
// different reason: history was rewritten out from under the recorded sha
// rather than merged, so ancestry cannot speak to this pair at all
// (ranger-base-6mbz). Both replay rec's tree change onto whatever the
// branch's base had grown into by the time it landed, so the same question
// moves one commit further back — did nothing between rec's PARENT and found
// put the id back — with two more guards a plain rebase/squash needs and an
// off-history record must fail: the parent must actually have moved (a
// record whose parent equals found's parent forked from that exact point
// with nothing rewritten, which is the off-history shape, not a replay), and
// the replayed line must read back identical, because moving the ancestry
// root back one commit alone reopens exactly the false-exemption ntsz fixed.
//
// A record naming a commit that is not an ancestor by either route covers
// nothing, which is the false alarm direction: `--record` answers it, and
// silence would not.
func sameRemoval(home, id, rec, found string, recRecord, foundRecord json.RawMessage) bool {
	if rec == "" || found == "" {
		return false
	}
	if rec == found {
		return true
	}
	if exemptRange(home, id, rec, found) {
		return true
	}
	if !sameRecord(recRecord, foundRecord) {
		return false
	}
	recParent, err := gitBead(home, "rev-parse", rec+"^")
	if err != nil {
		return false
	}
	foundParent, err := gitBead(home, "rev-parse", found+"^")
	if err != nil {
		return false
	}
	if strings.TrimSpace(string(recParent)) == strings.TrimSpace(string(foundParent)) {
		return false
	}
	return exemptRange(home, id, strings.TrimSpace(string(recParent)), found)
}

// exemptRange reports whether from is an ancestor of to and nothing in
// between puts id's line back — the ancestry-and-no-readdition test
// sameRemoval runs both against a record's own commit and, when history was
// rewritten out from under that commit, against its parent instead.
func exemptRange(home, id, from, to string) bool {
	if _, err := gitBead(home, "merge-base", "--is-ancestor", from, to); err != nil {
		return false
	}
	return !readdsID(home, id, from+".."+to)
}

// sameRecord reports whether two ledger-carried JSONL lines describe the
// same bead state. Structural, not byte, equality: the ledger re-encodes its
// embedded record through encoding/json, which escapes HTML-sensitive
// characters on the way in and so can change bytes a plain string compare
// would trip over even for the same state (a bead title using `&` is enough).
// Either side missing or unparsable answers no — the false-alarm direction,
// never the silent one.
func sameRecord(a, b json.RawMessage) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	var ia, ib BdIssue
	if json.Unmarshal(a, &ia) != nil || json.Unmarshal(b, &ib) != nil {
		return false
	}
	return reflect.DeepEqual(ia, ib)
}

// readdsID reports whether any diff over rev (a `from..to` range) puts id's
// line back. A read it cannot finish answers yes: an unreadable range is no
// proof the bead stayed gone, and this mechanism's failure direction is a
// noisy alarm, never a quiet one. git failing to run at all is that same
// case — the caller took the range from the ledger, so a range git will not
// walk is not an exemption it may grant.
//
// Streamed, and it STOPS at the first re-addition it finds (gitBeadLines):
// the answer is a yes/no over a range whose output is bounded by nothing but
// how far apart the two shas are, and the walk that proves "yes" is almost
// always the first few lines of it.
func readdsID(home, id, rev string) bool {
	found := false
	run, scan := gitBeadLines(home, func(line []byte) bool {
		if !bytes.HasPrefix(line, []byte("+{")) {
			return true
		}
		var is BdIssue
		if json.Unmarshal(line[1:], &is) == nil && is.ID == id {
			found = true
			return false
		}
		return true
	}, "log", "--format=", "-p", "--diff-merges=first-parent",
		"--no-renames", rev, "--", beadsJSONL)
	return found || run != nil || scan != nil
}

// parseCommitStamp splits "<sha> <unix-seconds>".
func parseCommitStamp(s string) (string, time.Time) {
	sha, ts, _ := strings.Cut(strings.TrimSpace(s), " ")
	secs, err := strconv.ParseInt(ts, 10, 64)
	if err != nil {
		return sha, time.Time{}
	}
	return sha, time.Unix(secs, 0)
}

// gitBead runs git from inside a .beads directory, so a pathspec naming a
// file in it needs no repo root: git -C finds whichever checkout the
// directory belongs to, and pathspecs resolve against the cwd. That is what
// lets the census walk a redirect target's history without first working out
// where that repo starts.
func gitBead(home string, args ...string) ([]byte, error) {
	return protocolCmd(exec.Command("git", append([]string{"-C", home}, args...)...)).Output()
}

// gitBeadLines is gitBead for a command whose output is UNBOUNDED — a
// `log -p` over the census, whose size is the whole history of a file that
// is tens of megabytes TODAY and grows with every bead. It hands each line
// of stdout to fn as it arrives and never holds more than one line, where
// gitBead's `.Output()` holds the entire output at once and, because
// bytes.Buffer grows by doubling and copying, briefly holds about twice
// that.
//
// MEASURED 2026-12-28 on the crew box, over this instance's own census
// (41 MB jsonl, 2,285 commits touching it, 767 MB of `log -p` output):
// peak RSS 2,386,620 kB slurped against 6,476 kB streamed — 368x — for the
// same 10,352 removed lines and the same byte count, 61.4s against 68.7s.
// That slurp IS ranger-base-3ywg2: a dispatch pass peaked near 3 GB on a
// 27 GB box shared with up to six seats and freed it again every pass, and
// WarnLostBeads (dispatch.go) calls removedBeads once per configured repo
// per pass. The cost scales with HISTORY, not with the store, so it was
// never going to stop growing on its own.
//
// Two errors, because the callers answer them differently and always have.
// run is git's own — not a checkout, no history, a bad range — which is the
// "no census here" case every caller swallows quietly. scan is a line this
// process could not read, which for a mechanism whose contract is "a loss
// cannot stay quiet" is a PARTIAL census and must be shouted about. They
// are never both set: a scan error closes the pipe under git, so git then
// exits on EPIPE, and that exit is this function's doing rather than a
// verdict on the history — scan wins.
//
// fn returns false to stop the walk early. That is not an error either: the
// pipe is closed, git dies of EPIPE, and the nonzero exit is discarded the
// same way. fn must COPY anything it keeps — the slice it is handed is the
// scanner's buffer and the next line overwrites it. (json.Unmarshal into a
// BdIssue copies, which is what makes the callers below safe.)
//
// stderr goes nowhere, unlike `.Output()`, which keeps its last 32 KB for
// an ExitError. No caller of either has ever read it: they branch on
// err != nil and print their own line.
func gitBeadLines(home string, fn func(line []byte) bool, args ...string) (run, scan error) {
	cmd := protocolCmd(exec.Command("git", append([]string{"-C", home}, args...)...))
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		return err, nil
	}
	if err := cmd.Start(); err != nil {
		return err, nil
	}
	sc := bufio.NewScanner(pipe)
	// A bead line is its whole description on one line; bufio's 64K default
	// truncates the long ones into unparseable halves.
	sc.Buffer(make([]byte, 0, 64*1024), beadsLineCap)
	stopped := false
	for sc.Scan() {
		if !fn(sc.Bytes()) {
			stopped = true
			break
		}
	}
	scan = sc.Err()
	// Close before Wait, whatever ended the read: git may have a history's
	// worth left to write, and a reader that has gone away without closing
	// leaves it blocked on the pipe forever. Closing turns that write into
	// EPIPE, so git exits and Wait returns.
	pipe.Close()
	if err := cmd.Wait(); err != nil && !stopped && scan == nil {
		return err, nil
	}
	return nil, scan
}

// beadsHome is the .beads directory bd actually reads for dir, following
// .beads/redirect ONE hop when one is there. Everything the census touches —
// the git history of the JSONL, the deletion ledger — hangs off this one
// answer, so reader, writer and git can never disagree about which repo they
// are in. Which is why the hop count is bd's and not ours.
//
// Under ADR 0012 D3-C the single `beads:` entry is a working copy whose
// .beads/ holds a redirect and nothing else: the database, its committed
// jsonl and therefore the whole census live in the instance repo the
// redirect names. Without this hop the census walks an empty history and
// LostBeads reports nothing forever — the alarm disarmed without a word,
// which is the exact failure class it exists to shout about (rangerhq-fuom).
//
// The path may be absolute — what the cut-over runbook writes, and what an
// instance fact should be — or relative to the repo root, which is what
// `bd worktree create` writes. A redirect naming something that is not a
// directory falls back to the local .beads: bd warns and reads locally in
// that case, and the census must census what bd is actually reading.
//
// A target that itself holds a redirect ends the walk, because that is where
// bd ends it. Measured on bd 0.49.1 (ranger-base-7kw), work → mid → store:
// bd prints "redirect chains not allowed, ignoring redirect in <mid>/.beads"
// and then treats mid as an ordinary beads dir — it reads mid's issues.jsonl
// and creates mid/beads.db, and store is never touched. Following to store
// would census a repo bd is not using, which is rangerhq-fuom's blindness by
// another route; and where mid holds no database bd errors outright, so the
// census of store was computed and then thrown away on the ListAll error.
// One hop also means a redirect cycle cannot loop here at all.
//
// THE CONTRACT IS A SPELLING AND NOT A RESOLVED PATH, and it stays one
// (ranger-base-1b8yv). What comes back is `<dir>/.beads` with dir exactly as
// the caller spelled it — relative when the caller was relative, which
// `beadsHome(".")` is — or the redirect's target as the operator WROTE it,
// made absolute against the repo root only when it was relative. So where a
// store sits behind a symlink, this answers one of the two spellings of that
// directory and `absResolve` answers the other: `/var/folders/…` against
// `/private/var/folders/…` on every darwin box, which is where that
// difference is routine rather than exotic.
//
// NOT RESOLVED HERE, because this answer's first readers hand it to bd and
// to git, which resolve it themselves and for which the spelling is the
// operator's own: it is the `BEADS_DIR` every session carries (ADR 0055,
// planLaunch's env), the `git -C` the census walks, and the path bd takes
// its own location verdict on — 0.49.1 refused every `BEADS_DIR` under /tmp
// BY NAME, and 0.50.3 was measured refusing none (bdStoreEnv's block,
// beads.go), so what resolving here would do is hand the pinned bd a
// different path than the operator configured, for a verdict that moves
// with the version. No wall would gain by it, because every wall resolves
// already, which is the next paragraph.
//
// SO EVERY CONSUMER WHOSE ANSWER IS A WALL LITERAL OR A CONTAINMENT
// DECISION RESOLVES FIRST, and each one does today: SeatbeltWritable's `add`
// (absResolve, seatbelt.go — so the L2 profile and the L3 bind carry the
// path the kernel matches), cageOverlay's `src := absResolve(p)` (L4's mount
// source) with cageCovering resolving every destination it compares,
// containerReachRow's `absResolve(home)`, recordGitTargets' `underDir(dir,
// home)` and the gate's `anyUnderDir`, and codexWritableRoot for the
// `--add-dir` roots launchWritableRoots names — where an unresolved
// component is not a weak wall but a session that runs no command at all
// (ranger-base-k62e). beadshomespelling_qa_test.go is that paragraph as a
// pin, over a store reached through a symlink on any host.
//
// AND ONE CONSUMER THAT IS NEITHER — the L4 session env — RESOLVES NOTHING
// AND TRANSLATES INSTEAD (CageBeadsDir, cage.go; ranger-base-ayubz). A caged
// bd is handed this answer as its `BEADS_DIR`, and inside a container the
// filesystem IS the rendered bind list: the raw spelling of a store behind a
// host symlink is in no mount, and the RESOLVED spelling is in no mount
// either where the thing behind the link is the session dir, because the
// repo bind's destination is dir exactly as the launch spells it. So that
// consumer asks the mount set which path it gave the store, which is
// cageCovering and not a fifth spelling of this one.
// cagebeadsdir_qa_test.go is that paragraph as a pin.
func beadsHome(dir string) string {
	home, target, _ := beadsRedirectHop(dir)
	if target != "" {
		return target
	}
	return home
}

// beadsRedirectHop is that one hop with the REASON kept, and it is the only
// reader of a redirect file in this package: beadsHome is a projection of it,
// and so is the second-store sweep (secondstore.go), so the census and the
// guard can never disagree about which directory bd is reading — the same
// rule beadsHome's comment above states for reader, writer and git.
//
// home is always <dir>/.beads. target is the directory bd will read INSTEAD,
// and "" when bd reads home itself; why then says which fallback that was,
// and is "" only when there is no redirect file there at all. So the three
// states a caller can be in are: no redirect (target and why both ""), a
// redirect bd follows (target set), and a redirect bd will not follow (why
// set) — which beadsHome collapses to two because it only needs the
// directory, and which the second-store sweep must keep apart because they
// take different sentences.
func beadsRedirectHop(dir string) (home, target, why string) {
	if dir == "" {
		dir = "."
	}
	home = filepath.Join(dir, beadsDirName)
	redirect := filepath.Join(home, beadsRedirect)
	// Lstat first, and never a read: absence is the overwhelmingly common
	// case and it is not a fallback anyone should be told about — a repo
	// with no redirect has not failed to follow one.
	if _, err := os.Lstat(redirect); err != nil {
		return home, "", ""
	}
	// isRegularFile (gates.go) before the open, the same guard the launch
	// path's other readers carry (ranger-base-gs9r, ranger-base-92n5p,
	// ranger-base-fvfve): os.ReadFile on a FIFO with no writer never returns,
	// and this read is on the launch path too — CheckParityIn's
	// applyRecordReach reaches it, measured blocking planLaunch past 60s. A
	// special file is never a redirect bd wrote and cannot be one, so it gets
	// the answer every other unreadable redirect already gets: the local
	// .beads, reached without the open.
	if !isRegularFile(redirect) {
		return home, "", "the redirect file is not a regular file"
	}
	b, err := os.ReadFile(redirect)
	if err != nil {
		return home, "", fmt.Sprintf("the redirect file cannot be read: %v", err)
	}
	// firstLine (cagelauncher.go): bd writes one path and nothing else.
	target = strings.TrimSpace(firstLine(string(b)))
	if target == "" {
		return home, "", "the redirect file names no path"
	}
	if !filepath.IsAbs(target) {
		// bd writes the relative form against the repo root, not against
		// .beads/ — one ".." off and bd falls back too.
		target = filepath.Join(filepath.Dir(home), target)
	}
	if st, err := os.Stat(target); err != nil || !st.IsDir() {
		return home, "", "it names " + AbbrevHome(target) + ", which is not a directory"
	}
	return home, target, ""
}

// ReadDeletionLedger returns the accounted-for deletions, ALL of them, keyed
// by id and in file order. Since rangerhq-6he5 a record owns one removal
// rather than an id, so an id legitimately carries one record per removal and
// a reader that keeps a single record per id keeps whichever line happened to
// land last — handing the verdict to the line order of an append-only trail
// that git merges and rebases replay (rangerhq-fknq). The caller asks whether
// ANY of an id's records covers the removal in hand; the slice is what lets
// it.
//
// A missing ledger is the normal case — no deletions have been owned yet —
// and a line that will not parse is skipped rather than failing the read: the
// ledger's job is to silence what it explains, never to break the check.
func ReadDeletionLedger(dir string) (map[string][]DeletionRecord, error) {
	b, err := os.ReadFile(beadsPath(dir, beadsDeleted))
	if os.IsNotExist(err) {
		return map[string][]DeletionRecord{}, nil
	}
	if err != nil {
		return nil, err
	}
	recs := map[string][]DeletionRecord{}
	for _, line := range strings.Split(string(b), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var r DeletionRecord
		if json.Unmarshal([]byte(line), &r) == nil && r.ID != "" {
			recs[r.ID] = append(recs[r.ID], r)
		}
	}
	return recs, nil
}

// RecordDeletions appends the lost beads to dir's deletion ledger, each with
// the reason somebody is giving for it, the commit that dropped it, and the
// bead's last JSONL line. This is the record the substrate did not leave;
// committing the ledger is what makes it durable.
func RecordDeletions(dir, reason, by string, lost []LostBead, now time.Time) error {
	if len(lost) == 0 {
		return nil
	}
	var buf bytes.Buffer
	for _, lb := range lost {
		r := DeletionRecord{ID: lb.ID, Reason: reason, By: by, At: now, Commit: lb.Commit}
		if json.Valid([]byte(lb.Record)) {
			r.Record = json.RawMessage(lb.Record)
		}
		line, err := json.Marshal(r)
		if err != nil {
			return Die("recording %s: %v", lb.ID, err)
		}
		buf.Write(line)
		buf.WriteByte('\n')
	}
	p := beadsPath(dir, beadsDeleted)
	f, err := os.OpenFile(p, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return Die("opening %s: %v", p, err)
	}
	defer f.Close()
	// One write, so a concurrent recorder interleaves whole lines or none.
	if _, err := f.Write(buf.Bytes()); err != nil {
		return Die("writing %s: %v", p, err)
	}
	return nil
}

// beadsPath locates a file in dir's beads directory — the redirect target's
// when there is one, so the ledger is written and read where the census that
// needs explaining lives, and where git tracks it.
func beadsPath(dir, name string) string {
	return filepath.Join(beadsHome(dir), name)
}

// DeletionLedgerPath names the ledger a caller has just written to, which is
// not under dir when dir redirects — the operator has to commit it in the
// repo it landed in.
func DeletionLedgerPath(dir string) string {
	return beadsPath(dir, beadsDeleted)
}

// WarnLostBeads is the dispatch pass's alarm: one line per bead the census
// says is gone and nothing accounts for. It never blocks the pass — a lost
// bead is already lost, and refusing to dispatch would not bring it back —
// and every failure is one line, the same contract verify-after runs under.
// Returns the number of lost beads named.
func (a *App) WarnLostBeads(bd Bd, dirs []string, errw io.Writer) int {
	n := 0
	for _, dir := range dirs {
		lost, err := LostBeads(bd, dir)
		if err != nil {
			fmt.Fprintf(errw, "bead-loss check: %v\n", err)
			continue
		}
		for _, lb := range lost {
			fmt.Fprintf(errw, "bead-loss: %s (%s) is in git but not in bd — dropped by %s; `posse beads check%s` to see it, --record to own it\n",
				lb.ID, lb.Status, shortSHA(lb.Commit), dirFlag(dir))
			n++
		}
	}
	return n
}

func shortSHA(s string) string {
	if len(s) > 8 {
		return s[:8]
	}
	if s == "" {
		return "an unknown commit"
	}
	return s
}

func dirFlag(dir string) string {
	if dir == "" {
		return ""
	}
	return " --dir " + dir
}
