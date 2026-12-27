package posse

// A PUSH CARRYING A CREDENTIAL SHAPE DOES NOT LEAVE THE BOX UNREAD
// (ranger-base-i4c9y, discovered from ranger-base-ydtaz).
//
// WHAT WAS UNGATED. credentialOnBranch (credentialland.go) reads every
// commit a LANDING puts on main. main also moves where no landing runs — the
// operator's own commits in the shared checkout (ADR 0011 §1: the one store
// the launcher lock does not govern) — and a branch can reach a remote
// without ever being landed, pushed straight from a seat worktree by the
// push delegate. Nothing read the content of a push: the pre-push gate read
// WHO was pushing (RHQ_TOOLS_DENY) and exited 0 before reading stdin for
// every caller whose PID allows the verb, the operator included. The push
// is the moment an exposure becomes irreversible — once a secret is on a
// public remote, rotation is the only fix.
//
// WHAT RUNS. PrePushHook (gates.go) hands its stdin — git's ref list, one
// `<local-ref> <local-sha> <remote-ref> <remote-sha>` line per ref — and its
// $1 to `posse gates push-scan`, which reads the commits each line would
// carry through credentialInCommits: the same table, the same hardened
// per-commit log and the same diff reader the landing gate uses, so the two
// cannot come to disagree about what a commit adds.
//
// THE RANGE AND NEVER THE TREE. The shape table matches 107 lines in 30
// tracked files of this tree (MEASURED 2026-12-26 by ranger-base-ydtaz),
// nearly all test fixtures whose subject is a credential shape, so a scan of
// what a ref POINTS AT would refuse every push forever. What a push carries
// is the commits the remote does not have:
//
//   - a delete (local sha all zeros) carries no content and is skipped;
//   - an update reads `<local> ^<remote-sha>`, where git has that commit —
//     which it does for every fast-forward, because git rejects a
//     non-fast-forward before the hook runs;
//   - and every line also excludes what the DESTINATION advertises it holds
//     (`git ls-remote` at each push URL, `^<sha>` for every advertised
//     commit this repo has), so a new branch reads only commits no ref of
//     the destination reaches, and a commit already public on another of
//     its branches is not re-judged: refusing it could prevent nothing.
//
// THE DESTINATION AND NEVER THE TRACKING REFS (ranger-base-fejz6). This
// excluded `--not --remotes=<name>`, and remote-tracking refs are a local
// cache in the git COMMON dir that every worktree of the repo can write: a
// tracking ref planted at the tip took the whole range out of the read and
// the push passed with nothing said, durably, however long before the push.
// What the destination advertises over the wire is not a file on this box.
// It costs one ls-remote per push URL per push. A push to a URL is listed
// at that URL, so the old widening to every remote's tracking refs is gone
// too. If a destination cannot be listed, nothing but the ref list's own
// remote shas is excluded and that is said on stderr — an over-read, which
// may refuse a new branch over history, and never an under-read.
//
// IT NEVER ECHOES WHAT IT MATCHED — credentialland.go's rule, for its
// reason: a refusal that prints the bytes has published them into a
// terminal and a log. It names the shape, the file, the line and the
// commit, which is what an operator opens.
//
// THE THREE ANSWERS, which the hook reads off the exit code and stdout the
// way check 4's judge is read (vulnPrivateChecks, gates.go):
//
//   - clean: exit 0, nothing on stdout;
//   - a hit, or a range this could not READ: exit 1 with the refusal on
//     stdout, naming EVERY hit the push carries and not the first
//     (ranger-base-1zvn0: the first was all a human was shown, and under the
//     override all that was logged). An unreadable range is refused and not
//     waved through —
//     credentialOnBranch's rule — because, unlike a missing binary, it has a
//     remedy this refusal can name: a range git can read. That is the merge
//     of more than two parents rewritten, or the objects git could not read
//     fetched, and it is NOT the override (ranger-base-t3fgx — the refusal
//     used to name the override and the override does not lift this arm);
//   - could not look at all (no posse on PATH, a usage error, a panic):
//     nonzero with nothing on stdout. The hook says so out loud and lets the
//     push through — ADR 0068's lockout lesson, and the same fail-open check
//     4 has: a hook that refused every push on a box without posse would be
//     a wall nobody can pass and everybody learns to `--no-verify`.
//
// THE OVERRIDE IS LOUD AND NAMES A BEAD: `POSSE_PUSH_CREDENTIAL_READ=<id>`
// on the push's own line passes the hits once a human has read them — the
// ranger-base-ydtaz incident's ask, that a human has LOOKED at every
// credential-shaped line that leaves. The pass is said on stderr and
// appended to `<git-common-dir>/posse-push-overrides.log` (and the persona's
// refusals.log, by the hook, where there is one), naming the bead, the
// shape, the place and the commit — ONE LINE PER HIT, because the log is
// what says a human read that line and a bead id beside one of two hits
// vouches for the other by silence. It is an env var and not an allow list
// for credentialland.go's reason: a pattern is a standing statement about
// every future commit, which nobody can make.
//
// IT PASSES HITS AND NOT AN UNREAD RANGE, and the refusal says so out loud
// (ranger-base-t3fgx). A bead id vouches for lines this gate NAMED, and an
// unread range names none — so the err arm below returns refused before the
// id is looked at, deliberately. What that refusal printed until
// ranger-base-t3fgx was "read the log yourself, then push with
// POSSE_PUSH_CREDENTIAL_READ=<bead-id> on the line": a remedy that opens
// nothing, so the human who follows it is refused a second time, identically,
// and the next thing they type is `--no-verify`. That is ADR 0068's lesson
// read backwards — a refusal naming a remedy it does not honour costs what a
// refusal naming none does.
//
// RESIDUALS, STATED, and every one is the cooperative class (ADR 0025 §1):
// `git push --no-verify` skips the hook outright and `-c core.hooksPath=`
// redirects past it, as for every L3 hook. Not closed here:
//
//   - ranger-base-e284p
//
// And the table's own residuals (binary blobs, shapes it does not know) are
// credentialland.go's, unchanged.

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// PushCredentialOverrideEnv names the env var that passes a push-scan hit.
const PushCredentialOverrideEnv = "POSSE_PUSH_CREDENTIAL_READ"

// pushOverrideLog is the per-repo audit file an override pass is appended
// to, under the git COMMON dir so every worktree of the repo shares it.
const pushOverrideLog = "posse-push-overrides.log"

// pushRef is one line of git's pre-push stdin.
type pushRef struct {
	LocalRef, LocalSHA, RemoteRef, RemoteSHA string
}

// allZeroSHA is git's spelling of "no object" on the pre-push protocol, at
// either hash length.
func allZeroSHA(s string) bool {
	return s != "" && strings.Trim(s, "0") == ""
}

// parsePushRefs reads git's pre-push ref list. A line that is not four
// fields is an error: the protocol is git's own and fixed, so a line this
// cannot read is a range this cannot judge.
func parsePushRefs(r io.Reader) ([]pushRef, error) {
	var refs []pushRef
	sc := bufio.NewScanner(r)
	for sc.Scan() {
		ln := strings.TrimSpace(sc.Text())
		if ln == "" {
			continue
		}
		f := strings.Fields(ln)
		if len(f) != 4 {
			return nil, fmt.Errorf("a pre-push ref line with %d fields, not git's four", len(f))
		}
		refs = append(refs, pushRef{f[0], f[1], f[2], f[3]})
	}
	return refs, sc.Err()
}

// pushRevs is the revision set one ref line carries, or nil for a delete.
// `held` is the exclusion pushRemoteHeld read for the whole push: commits
// the destination itself advertised, as `^<sha>`.
func pushRevs(dir string, r pushRef, held []string) []string {
	if allZeroSHA(r.LocalSHA) {
		return nil
	}
	revs := []string{r.LocalSHA}
	if !allZeroSHA(r.RemoteSHA) {
		if _, err := gitRaw(dir, "cat-file", "-e", r.RemoteSHA+"^{commit}"); err == nil {
			revs = append(revs, "^"+r.RemoteSHA)
		}
	}
	return append(revs, held...)
}

// pushRemoteHeld is `^<sha>` for every commit the push DESTINATION
// advertises and this repo has, read off `git ls-remote` and never off the
// remote-tracking refs (ranger-base-fejz6: see the file header). A named
// remote is listed at each of its push URLs and only a commit every one of
// them advertises is excluded, because a commit one destination holds is
// still carried to the others. ok is false when a destination could not be
// listed; the caller then excludes nothing but the ref list's own remote
// shas, which over-reads and never under-reads.
func pushRemoteHeld(dir, remote string) (held []string, ok bool) {
	urls := []string{remote}
	if out, err := gitRaw(dir, "remote"); err == nil {
		for _, name := range strings.Split(string(out), "\n") {
			if strings.TrimSpace(name) == remote && remote != "" {
				pu, err := gitRaw(dir, "remote", "get-url", "--push", "--all", remote)
				if err != nil {
					return nil, false
				}
				urls = strings.Fields(string(pu))
				break
			}
		}
	}
	if len(urls) == 0 {
		return nil, false
	}
	var common map[string]bool
	for _, u := range urls {
		// `--` so a destination spelled like an option is a repository.
		out, err := gitRaw(dir, "ls-remote", "--", u)
		if err != nil {
			return nil, false
		}
		here := map[string]bool{}
		for _, ln := range strings.Split(string(out), "\n") {
			if f := strings.Fields(ln); len(f) == 2 && (common == nil || common[f[0]]) {
				here[f[0]] = true
			}
		}
		common = here
	}
	if len(common) == 0 {
		return nil, true
	}
	// Only the objects this repo has and that are commits: an advertised
	// sha this box never fetched cannot be an exclusion, and the peeled
	// `^{}` line of an annotated tag already names its commit.
	shas := make([]string, 0, len(common))
	for s := range common {
		shas = append(shas, s)
	}
	cmd := protocolCmd(exec.Command("git", "-C", dir, "cat-file", "--batch-check=%(objectname) %(objecttype)"))
	cmd.Stdin = strings.NewReader(strings.Join(shas, "\n") + "\n")
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	for _, ln := range strings.Split(string(out), "\n") {
		if f := strings.Fields(ln); len(f) == 2 && f[1] == "commit" {
			held = append(held, "^"+f[0])
		}
	}
	sort.Strings(held)
	return held, true
}

// pushHit is one credential-shaped line a push carries, with the ref whose
// range carries it. The hit itself is credentialland.go's credHit — the
// shape, the place and the commit, and never the bytes.
type pushHit struct {
	Ref string
	credHit
}

// RunGatesPushScan is `posse gates push-scan <remote>`: PrePushHook's
// credential judge. It reads git's ref list from stdin and returns refused
// when any commit the push carries adds a credential-shaped line (or when a
// range could not be read), with the refusal written to stdout. override is
// the value of PushCredentialOverrideEnv; a valid bead id there turns the
// hits into logged passes. stderr carries the pass notices, one per hit.
//
// EVERY HIT THE PUSH CARRIES, COLLECTED BEFORE ANYTHING IS DECIDED
// (ranger-base-1zvn0). This took the FIRST hit per ref and acted on it: with
// the override set it logged that one and went straight to the next REF, so
// a second credential-shaped line in the same range was shown nowhere and
// logged nowhere; and refusing, it returned on the first hit, so a later
// ref's hits went unnamed as well. MEASURED 2026-12-26 by the verify of
// ranger-base-i4c9y (ranger-base-ww6yv): two shape-bearing commits in one
// range, override set — rc=0, one log line, the second file named nowhere.
// Reproduced here as a mutation: arm 12 of pushcredential_qa_test.go reads 1
// pass on stderr and 1 line in the log against the 4 it wants, the moment
// the collector is asked for one hit. The override is the EXPECTED route for
// a fixture (about one per 200 commits, credentialland.go), so the hit a
// human clears was exactly the hit that hid the rest, and the clearing
// bead's own id went in the log beside one of two lines it was vouching for
// and never saw. The refusal now lists every
// hit and the override logs one line per hit, so what a human passes is what
// a human was shown.
func RunGatesPushScan(dir, remote, override string, stdin io.Reader, stdout, stderr io.Writer) (refused bool) {
	// FIRST, ahead of every early return and whatever the verdict: the hook
	// that called us is this repo reporting itself to G12 (ADR 0092 D10.1,
	// hooksighting.go). It writes nothing to either stream and cannot change
	// what this function returns.
	recordHookSighting(dir)
	refs, err := parsePushRefs(stdin)
	if err != nil {
		fmt.Fprintf(stdout, "refused by posse gate: git push — the ref list could not be read (%v), so what this push carries was not judged (ranger-base-i4c9y).\n", err)
		return true
	}
	if len(refs) == 0 {
		// git sends at least one line for every push that moves a ref, so
		// an empty list is a caller that gave us none. Said, never read as
		// clean.
		fmt.Fprintln(stderr, "posse gate: the push credential scan was SKIPPED, not passed — no ref list on stdin. Nothing read whether this push carries a credential shape.")
		return false
	}
	held, ok := pushRemoteHeld(dir, remote)
	if !ok {
		fmt.Fprintf(stderr, "posse gate: the push destination's refs could not be listed (git ls-remote %s), so the credential scan reads every commit each ref carries past the remote sha git sent — a new branch's whole history included (ranger-base-fejz6).\n", shellQuote(remote))
	}
	var hits []pushHit
	for _, r := range refs {
		revs := pushRevs(dir, r, held)
		if revs == nil {
			continue
		}
		// max 0: every hit. An unread range is refused and not waved
		// through, override or not — nothing named what a human would have
		// read, so there is nothing for a bead id to vouch for. The refusal
		// says that, and names the range git CAN read as what passes it
		// (ranger-base-t3fgx): it used to offer the override here, which
		// this arm returns past.
		found, err := credentialHitsInCommits(dir, 0, revs...)
		if err != nil {
			fmt.Fprintf(stdout, "refused by posse gate: git push — the commits %s would carry could not be read: %v\n", r.LocalRef, err)
			pushListHits(stdout, hits, fmt.Sprintf("  The ranges this DID read carry %s:", pushHitCount(len(hits))))
			fmt.Fprintf(stdout, "  An unread range is not a clean one (ranger-base-i4c9y), and %s does NOT lift this one: a bead id vouches for the lines this gate named, and an unread range names none.\n", PushCredentialOverrideEnv)
			fmt.Fprintf(stdout, "  What passes it is a range git can read — rewrite a merge of more than two parents as two-parent merges, or fetch the objects git could not read — and then the same push. The range is `%s`.\n", strings.Join(revs[:len(revs)-len(held)], " ")+pushHeldNote(len(held)))
			fmt.Fprintln(stdout, "  If the error above is neither of those, this gate met a log it cannot parse: nothing you type to git fixes that, so file it and push the refs it can read on their own.")
			return true
		}
		for _, h := range found {
			hits = append(hits, pushHit{Ref: r.LocalRef, credHit: h})
		}
	}
	if len(hits) == 0 {
		return false
	}
	id := strings.TrimSpace(override)
	switch {
	case id == "":
		fmt.Fprintf(stdout, "refused by posse gate: git push — it carries %s, and no value of them is printed (ranger-base-i4c9y).\n", pushHitCount(len(hits)))
	case !beadIDRe.MatchString(id) || !strings.Contains(id, "-"):
		fmt.Fprintf(stdout, "refused by posse gate: git push — %s=%q is not a bead id, so it passes nothing: this push carries %s (ranger-base-i4c9y).\n", PushCredentialOverrideEnv, id, pushHitCount(len(hits)))
	default:
		// A pass is said and logged ONCE PER HIT: the log is what says a
		// human read this line, and a line nobody logged is a line nobody
		// vouched for.
		for _, h := range hits {
			msg := fmt.Sprintf("git push %s carries %s %s in commit %s — PASSED under %s=%s", h.Ref, h.What, credentialAt(h.File, h.Line), shortSHA(h.Commit), PushCredentialOverrideEnv, id)
			fmt.Fprintf(stderr, "posse gate: %s. Logged to %s.\n", msg, pushOverrideLog)
			appendPushOverrideLog(dir, msg)
		}
		return false
	}
	pushListHits(stdout, hits, "")
	fmt.Fprintln(stdout, "  Each is in a COMMIT, so removing it in a new commit still pushes it: rotate it, and rewrite the commit before pushing.")
	fmt.Fprintf(stdout, "  If you have read EVERY line above and none of them is a credential (a test fixture, a doc example), push again with %s=<bead-id> on the line; one log line per hit is appended.\n", PushCredentialOverrideEnv)
	return true
}

// pushHeldNote stands in for the destination's exclusions in a refusal's
// `git log` line, which would otherwise print one `^<sha>` per remote ref.
func pushHeldNote(n int) string {
	if n == 0 {
		return ""
	}
	return fmt.Sprintf(" --not <the %d commits the destination advertises>", n)
}

// pushHitCount spells the size of a hit list for a sentence.
func pushHitCount(n int) string {
	if n == 1 {
		return "1 credential-shaped line"
	}
	return fmt.Sprintf("%d credential-shaped lines", n)
}

// pushListHits writes one hit per two lines — what and where, then the
// `git show` that reads it — under lead, which is written only when there
// is something to list. The bytes are never among them.
func pushListHits(w io.Writer, hits []pushHit, lead string) {
	if len(hits) == 0 {
		return
	}
	if lead != "" {
		fmt.Fprintln(w, lead)
	}
	for _, h := range hits {
		fmt.Fprintf(w, "  %s carries %s %s, added in commit %s\n", h.Ref, h.What, credentialAt(h.File, h.Line), shortSHA(h.Commit))
		fmt.Fprintf(w, "    read it: git show %s -- %s\n", h.Commit, pushFileArg(h.File))
	}
}

// pushFileArg is the path for the refusal's `git show` line, or "." when the
// diff header named none (credentialAt's case).
func pushFileArg(file string) string {
	if file == "" {
		return "."
	}
	return shellQuote(file)
}

// appendPushOverrideLog writes one line to <git-common-dir>/posse-push-
// overrides.log. Best effort: the pass was already said on stderr, and a
// log that cannot be written must not turn into a refusal the override was
// meant to lift.
func appendPushOverrideLog(dir, msg string) {
	common, err := git(dir, "rev-parse", "--git-common-dir")
	if err != nil || common == "" {
		return
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(dir, common)
	}
	f, err := os.OpenFile(filepath.Join(common, pushOverrideLog), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	fmt.Fprintf(f, "%s %s\n", time.Now().UTC().Format(time.RFC3339), msg)
}
