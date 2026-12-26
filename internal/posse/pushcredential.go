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
//   - and every line also excludes what this box already knows the remote
//     holds (`--not --remotes=<name>`), so a new branch reads only commits on
//     no remote-tracking ref of that remote, and a commit already public on
//     another of its branches is not re-judged: refusing it could prevent
//     nothing.
//
// A push to a URL rather than a named remote has no tracking refs of its
// own, so the exclusion widens to every remote (`--remotes`). That is a
// stated residual: a commit on some OTHER remote's tracking ref, pushed to a
// URL that lacks it, is not read.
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
//     stdout. An unreadable range is refused and not waved through —
//     credentialOnBranch's rule — because, unlike a missing binary, it has a
//     remedy this refusal can name (the override below);
//   - could not look at all (no posse on PATH, a usage error, a panic):
//     nonzero with nothing on stdout. The hook says so out loud and lets the
//     push through — ADR 0068's lockout lesson, and the same fail-open check
//     4 has: a hook that refused every push on a box without posse would be
//     a wall nobody can pass and everybody learns to `--no-verify`.
//
// THE OVERRIDE IS LOUD AND NAMES A BEAD: `POSSE_PUSH_CREDENTIAL_READ=<id>`
// on the push's own line passes a hit once a human has read it — the
// ranger-base-ydtaz incident's ask, that a human has LOOKED at every
// credential-shaped line that leaves. The pass is said on stderr and
// appended to `<git-common-dir>/posse-push-overrides.log` (and the persona's
// refusals.log, by the hook, where there is one), naming the bead, the
// shape, the place and the commit. It is an env var and not an allow list
// for credentialland.go's reason: a pattern is a standing statement about
// every future commit, which nobody can make.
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
	"path/filepath"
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
// `remotes` is the exclusion pushRemoteExclusion chose for the whole push.
func pushRevs(dir string, r pushRef, remotes string) []string {
	if allZeroSHA(r.LocalSHA) {
		return nil
	}
	revs := []string{r.LocalSHA}
	if !allZeroSHA(r.RemoteSHA) {
		if _, err := gitRaw(dir, "cat-file", "-e", r.RemoteSHA+"^{commit}"); err == nil {
			revs = append(revs, "^"+r.RemoteSHA)
		}
	}
	return append(revs, "--not", remotes)
}

// pushRemoteExclusion is `--remotes=<name>` when git's $1 names a configured
// remote, else `--remotes` (a push to a URL: see the file header). Matched
// against `git remote`'s own list rather than trusted, so a $1 carrying glob
// characters or a URL is never handed to git as a ref pattern.
func pushRemoteExclusion(dir, remote string) string {
	out, err := gitRaw(dir, "remote")
	if err == nil {
		for _, name := range strings.Split(string(out), "\n") {
			if name = strings.TrimSpace(name); name != "" && name == remote {
				return "--remotes=" + name
			}
		}
	}
	return "--remotes"
}

// RunGatesPushScan is `posse gates push-scan <remote>`: PrePushHook's
// credential judge. It reads git's ref list from stdin and returns refused
// when any commit the push carries adds a credential-shaped line (or when a
// range could not be read), with the refusal written to stdout. override is
// the value of PushCredentialOverrideEnv; a valid bead id there turns a hit
// into a logged pass. stderr carries the pass notice.
func RunGatesPushScan(dir, remote, override string, stdin io.Reader, stdout, stderr io.Writer) (refused bool) {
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
	excl := pushRemoteExclusion(dir, remote)
	for _, r := range refs {
		revs := pushRevs(dir, r, excl)
		if revs == nil {
			continue
		}
		what, file, line, commit, err := credentialInCommits(dir, revs...)
		if err != nil {
			fmt.Fprintf(stdout, "refused by posse gate: git push — the commits %s would carry could not be read: %v\n", r.LocalRef, err)
			fmt.Fprintf(stdout, "  An unread range is not a clean one (ranger-base-i4c9y). Read `git log -p %s` yourself, then push with %s=<bead-id> on the line.\n", strings.Join(revs, " "), PushCredentialOverrideEnv)
			return true
		}
		if what == "" {
			continue
		}
		where := credentialAt(file, line)
		if id := strings.TrimSpace(override); id != "" {
			if !beadIDRe.MatchString(id) || !strings.Contains(id, "-") {
				fmt.Fprintf(stdout, "refused by posse gate: git push — %s carries %s %s in commit %s, and %s=%q is not a bead id, so it passes nothing.\n", r.LocalRef, what, where, shortSHA(commit), PushCredentialOverrideEnv, id)
				return true
			}
			msg := fmt.Sprintf("git push %s carries %s %s in commit %s — PASSED under %s=%s", r.LocalRef, what, where, shortSHA(commit), PushCredentialOverrideEnv, id)
			fmt.Fprintf(stderr, "posse gate: %s. Logged to %s.\n", msg, pushOverrideLog)
			appendPushOverrideLog(dir, msg)
			continue
		}
		fmt.Fprintf(stdout, "refused by posse gate: git push — %s carries %s %s, added in commit %s (ranger-base-i4c9y).\n", r.LocalRef, what, where, shortSHA(commit))
		fmt.Fprintf(stdout, "  The value is not printed. Read it: git show %s -- %s\n", commit, pushFileArg(file))
		fmt.Fprintln(stdout, "  If it is a credential, it is in a COMMIT, so removing it in a new commit still pushes it: rotate it, and rewrite the commit before pushing.")
		fmt.Fprintf(stdout, "  If you have read it and it is not one (a test fixture, a doc example), push again with %s=<bead-id> on the line; the pass is logged.\n", PushCredentialOverrideEnv)
		return true
	}
	return false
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
