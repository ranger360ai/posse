package posse

// Per-session git worktrees (rangerhq-09o2; decided in rangerhq-nyqj,
// merge-back policy ruled by the operator in rangerhq-jbyr).
//
// Dispatch used to hand every persona the same checkout: N personas, one
// working tree, one `.git/index`, one HEAD. The measured damage was five
// distinct failures, and only one of them — a `bd sync` commit sweeping
// another persona's staged fix — is closed by the commit wall (ADR 0002 §3's
// prepare-commit-msg guard). `git checkout <path>` discarding a neighbour's
// edits, `git stash` taking someone else's WIP, half-written files landing
// under a green message, and two personas racing writes to one file all go
// straight through it — and the last two go through the *blessed* commit
// form, because `git commit -- <path>` commits the WORKING TREE content of
// the path you name (measured, rangerhq-2f5r). Isolation is the only fix for
// four fifths of the class, so isolation is what this is.
//
// The shape:
//
//	main checkout          ~/src/<repo>              the operator's, on main
//	session worktree       <root>/<repo>/<session>   one persona, one bead
//	session branch         posse/<session>           cut from the repo's HEAD
//
// and the merge-back is **option A** (rangerhq-jbyr, operator's ruling): the
// launcher merges. Personas keep their `Bash(git push:*)` deny and never
// touch main; posse fast-forwards the session branch onto the repo's own
// branch under the launcher lock it already holds (ADR 0011 §1), so "closed
// means it is on main" stays true for the QA verify pass (ADR 0006 §3).
//
// WHAT WAS MEASURED, so the next reader does not have to (bd 0.49.1, git
// 2.39.3, in a throwaway repo with a tracked `.beads/issues.jsonl`, and
// re-measured on bd 0.50.3 — see WHICH VERSION, WHICH STORE CLASS below,
// because on 0.50.3 the class is the whole of it):
//
//   - With an ABSOLUTE `redirect`, bd reads and writes the main database
//     from the worktree, creates no database of its own, and the graph does
//     not fork. A bead filed in the worktree is in the main repo's db.
//
//   - CORRECTED 2026-08-28 (ranger-base-vczf). This block used to say that a
//     linked worktree with NO redirect forks the graph — bd finding the
//     checked-out `issues.jsonl`, reporting "fresh clone detected", building
//     a second database beside it. It does not, on this bd. bd 0.49.1
//     resolves a linked worktree to the MAIN checkout's `.beads` by itself,
//     and while the main checkout has one it does not read the worktree's
//     `redirect` at all — a redirect pointing at a different LIVE database is
//     ignored and bd goes on reading the main graph. IN DATABASE MODE: that
//     resolution is FindBeadsDir's, and the no-db bullet below is the path
//     that never calls it. Measured in all three
//     shapes: worktree with a checked-out `.beads`, worktree with none, and
//     a main checkout holding a jsonl but no database yet, where the "fresh
//     clone" database is built in the MAIN checkout. bd falls back to the
//     worktree's own redirect only when the main checkout has no `.beads`,
//     which is the one shape seedBeadsRedirect declines to write for.
//     TestLiveWorktreeBdResolvesTheWorktreeItself pins that, so the day it
//     changes is a red test.
//
//   - The staleness trap named in rangerhq-09o2 does NOT fire through a
//     correct redirect. A worktree checkout does materialize the tracked
//     `issues.jsonl` with a fresh mtime, but bd's staleness check compares
//     the mtime of the jsonl beside the database it RESOLVED to — the main
//     repo's. Touching the worktree's own copy forward changes nothing;
//     touching the main repo's copy forward is what raises "Database out of
//     sync with JSONL". So the worktree's materialized jsonl is inert and is
//     left alone deliberately: deleting or back-dating it would dirty a tree
//     the persona is about to commit from, which is a worse bug than the one
//     it would prevent. No `--allow-stale`, no `bd sync --import-only`
//     suggestion for the persona to walk into.
//
//   - `redirect` is in bd's own bundled `.beads/.gitignore`, so writing one
//     leaves the worktree clean in any bd-initialised repo.
//
//   - WHICH VERSION, WHICH STORE CLASS (2026-09-04, ranger-base-9lrzx). What
//     the live pins in worktreelive_test.go assert out of the bullets above
//     is re-measured on bd 0.50.3 and holds there — for a SQLite-backed
//     store, which is what `bd init` built on 0.49.1 and what the operator's
//     queue is.
//     They do NOT hold for a no-db (JSONL-only) store: there bd reads the
//     worktree's `redirect` for the RESOLUTION (`bd where` answers the main
//     checkout's `.beads` and names the redirect that took it there) and
//     then reads and writes the worktree's own `issues.jsonl` anyway, so a
//     bead filed from the worktree never reaches the main graph. The fork is
//     invisible from a read, because the worktree's checked-out jsonl
//     carries the main rows by construction; only a write tells them apart.
//     TestLiveWorktreeNoDbStoreForksTheGraph pins it.
//
//   - NO-DB IS NOT A VERSION, IT IS A MODE, AND IT HAS FOUR DOORS
//     (2026-09-04, bd 0.50.3, ADR 0055). The mechanism is in bd's source,
//     not in a release: `cmd/bd/nodb.go` (read) and `main.go`'s
//     `PersistentPostRun` (write-back) resolve `$BEADS_DIR`, else
//     `$cwd/.beads`, and never call `FindBeadsDir` — so neither the redirect
//     nor the worktree's main repo is consulted, and `$cwd` is the CWD, not
//     the repo root (a no-db `bd` from a subdirectory says "no .beads
//     directory found"). Read in 0.49.1's source; behaviour measured on
//     0.50.3. The doors:
//       1. `no-db: true` in the resolved store's `config.yaml`;
//       2. `--no-db` on the command line — **posse opens this one itself**,
//          at the CONTAINER tier and only there (CageBdFlags, written onto
//          the inner PATH by renderCageBd, whose one non-test call site is
//          the container inner render in cageinner.go), so at that tier the
//          fork is the shipped configuration on EVERY store class, not a
//          store-class accident. NOT "every caged session", which this
//          bullet used to say and the clause after it already contradicted:
//          a `cage: seatbelt` seat's `bd` is the rendered gate shim, which
//          carries no `--no-db` at all — measured from inside a seatbelt
//          seat, `grep -c no-db $RHQ_GATES_DIR/bin/bd` -> 0
//          (ranger-base-43ux4);
//       3. `BD_NO_DB=true` in the environment (measured: it flips a plain
//          `bd create` with nothing in `config.yaml` to see);
//       4. a bd built without CGO falling back with a note on stdout — which
//          is what 0.50.3's default `--backend dolt` does here (ASSUMED as a
//          door; the other three are measured).
//     A store that merely lacks a database is NOT a door: 0.50.3 builds a
//     SQLite `beads.db` on the first plain read, so "jsonl only" is a
//     transient state. CORRECTED 2026-10-09 (ranger-base-a5st4, github issue
//     #5), same binary: that read builds the FILE and not necessarily the
//     GRAPH. The door conclusion stands — bd is in database mode either way
//     — but this bullet used to read "over a bare jsonl", as if the rows came
//     with it. The auto-import source is `git HEAD`, never the working-tree
//     jsonl, and it fires only at ZERO rows in the database: over an
//     UNCOMMITTED jsonl the database comes up empty with no import line, no
//     warning and exit 0, and over a committed one it imports only while no
//     database exists yet — an existing zero-row `beads.db` is opened
//     read-only by a read verb and the import dies `set config: sqlite3:
//     attempt to write a readonly database`, exit 0, `[]` under `--json`
//     with nothing on either stream. Posse's own list readers no longer
//     serve that as an answer: an empty list is checked against `bd info`'s
//     own `issue_count` and refused as `BdStoreUnreadError` (ADR 0071,
//     `emptyIsReadable` in beads.go), so the queue reads unknown rather
//     than empty. The repair is `bd import`, denied to every persona PID.
//     docs/notes.d/ranger-base-a5st4.md has the table.
//     THE FIX IS THE LAUNCH ENV, not this file (ADR 0055 D1): every session
//     posse launches carries `BEADS_DIR=beadsHome(dir)` (planLaunch,
//     herdrback.go), forwarded into the container by name (CageEnvNames) —
//     and at the container tier valued at the MOUNT SET's spelling of that
//     same directory rather than beadsHome's, because there the filesystem
//     is the bind list and a store behind a host symlink has no other name
//     inside (CageBeadsDir, ranger-base-ayubz).
//     Measured on a SINGLE-PREFIX scratch store: with it set, the no-db
//     create from the worktree lands in the MAIN store and the worktree's
//     `bd list` reads it — on the `no-db: true` store and on the `--no-db`
//     invocation over a database-class store alike. The store class is not
//     the only thing that decides this, and the store this shop runs on is
//     the counter-example: pointing `BEADS_DIR` at a store whose issues
//     carry more than one prefix, with `issue-prefix` unset in its
//     `config.yaml`, makes a `--no-db` bd REFUSE to start rather than fork
//     — "failed to detect prefix: issues have mixed prefixes" on stderr,
//     exit 1, no rows (measured 2026-09-04, bd 0.50.3, against this
//     instance's own store of record, whose rows carry two different id
//     prefixes with neither declared). Read the printed line and not `$?`
//     through a pipe: piped to `head` it looks like exit 0. That is a loud
//     failure and not a silent fork, so it is the better of the two, but it
//     is a second refusal mode ADR 0055's Consequences do not enumerate, and
//     its remedy is the instance's: `issue-prefix` in the store's
//     `config.yaml`. Both halves are routed to the architecture lane as
//     ranger-base-jl8q2. Latent here — every PID on this box is
//     `cage: seatbelt`, whose bd carries no `--no-db` (door 2 above).
//     What this file still cannot do is fix it for a bd run with
//     `BEADS_DIR` shed (`env -u`, `env -i`): the resolution is bd's, and
//     seedBeadsRedirect is already naming the right directory.
//
//   - `git merge --ff-only <branch>` in the main checkout succeeds with
//     unrelated uncommitted changes present, and refuses rather than
//     clobbering when they collide — so the operator's dirty tree is not a
//     reason to skip the merge, and never a reason it loses work.
//
// PLACEMENT IS OURS TO ENFORCE, because bd's net is PARTIAL — not because
// it is absent (ranger-base-9ypc corrects rangerhq-80fx, which said the
// latter and fails dangerous). Measured on bd 0.49.1 with a $HOME control on
// every arm: `FindBeadsDir` runs BEADS_DIR through `CanonicalizePath`, which
// EvalSymlinks it BEFORE `isPathInSafeBoundary` judges it, so /tmp is judged
// as /private/tmp and /private IS in unsafePrefixes — every tmp BEADS_DIR is
// refused, on the worktree-create arm included. But only the ~50 commands
// that call GetRepoContext ask at all: `bd list`/`bd status` accept /tmp,
// /var/tmp, even /etc. And `bd worktree create /tmp/<name>` succeeds while
// writing a redirect that does NOT resolve — the relative path is computed
// from the unresolved /tmp target and the tree lands at /private/tmp, one
// component deeper — which stays silent because FindBeadsDir's worktree
// branch reaches the main repo through git, never the redirect. Session
// worktrees go under $HOME because a session scratchpad is REAPED, and a
// reaped worktree under a live session destroys the work in it. WorktreeRoot
// refuses anything outside $HOME rather than trusting a net that holds only
// where someone happens to look.

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// SessionTree is one dispatched session's private checkout: its own working
// tree, its own index, its own HEAD, and the branch the launcher merges back.
type SessionTree struct {
	Repo   string // the main checkout the worktree hangs off
	Path   string // this session's working tree
	Branch string // the branch checked out in it
	Base   string // the branch it was cut from — the merge target, recorded on the branch
	Bead   string // the bead it was cut for, recorded on the branch ("" = not recorded; SessionTreesIn fills it)
}

// SessionBranch is the branch a session's worktree checks out. The session
// name already carries persona, repo basename and bead id (SessionForBead),
// so the branch is derivable from the name alone — which is what lets a kill
// or a merge find the branch with nothing but the meta.
func SessionBranch(session string) string { return "posse/" + session }

// SessionOfBranch is that inverse, and it is one line rather than a parse:
// the prefix is the whole of what SessionBranch adds, and a session name may
// hold anything a workspace label may. A branch that is not a session
// branch comes back unchanged, which is the only honest answer — no caller
// here has one.
func SessionOfBranch(branch string) string { return strings.TrimPrefix(branch, "posse/") }

// DefaultWorktreeRoot is where session worktrees live when config does not
// say. Not under RHQ_HOME: that is `~/.config/...`, which the runtimes'
// own classifiers treat as configuration and refuse to let a persona write
// in — and this is the directory the persona does ALL of its work in.
func DefaultWorktreeRoot() string {
	return filepath.Join(os.Getenv("HOME"), ".posse", "worktrees")
}

// WorktreeRoot resolves config `worktrees:` and enforces the one placement
// rule this feature owns: under $HOME. A root anywhere else is a config
// error and refuses, rather than quietly putting a persona's only copy of
// its work somewhere a reaper walks.
func (a *App) WorktreeRoot() (string, error) {
	def := a.WorktreeRootDefault
	if def == "" {
		def = DefaultWorktreeRoot()
	}
	root := ExpandTilde(a.CfgGet("worktrees", def))
	if !filepath.IsAbs(root) {
		return "", Die("worktrees: %s is not an absolute path", root)
	}
	home := os.Getenv("HOME")
	if home == "" {
		return "", Die("worktrees: $HOME is unset, so the under-$HOME rule cannot be checked")
	}
	if !pathUnder(root, home) {
		return "", Die("worktrees: %s is outside $HOME — session worktrees hold work nothing else has a copy of, and a reaped worktree under a live session is the failure this rule exists for", root)
	}
	return root, nil
}

// pathUnder answers whether p is home or inside it, comparing the deepest
// existing ancestor of each with symlinks resolved — /tmp and /var are
// symlinks on macOS, and a textual prefix test reads those as outside.
func pathUnder(p, home string) bool {
	rp, rh := resolveExisting(p), resolveExisting(home)
	if rp == rh {
		return true
	}
	return strings.HasPrefix(rp, strings.TrimSuffix(rh, string(filepath.Separator))+string(filepath.Separator))
}

// SessionTreePath is where a session's worktree goes: one directory per
// repo basename, one worktree per session inside it. Two repos with the
// same basename collide here — and they already collide in the session name
// itself (SessionFor uses the basename) and in the flat meta dir, so this
// adds no collision class that posse did not already have.
func (a *App) SessionTreePath(repo, session string) (string, error) {
	root, err := a.WorktreeRoot()
	if err != nil {
		return "", err
	}
	return filepath.Join(root, filepath.Base(repo), session), nil
}

// ─── git plumbing ────────────────────────────────────────────────────────────

// git runs a git command in dir and returns its trimmed stdout. The error
// carries git's stderr, which is the only part of a git failure worth
// reading. A caller that parses a porcelain format wants gitRaw
// (promote.go) instead — see dirtyPaths.
//
// BOUNDED, and sized by the call (githang.go): posse's other two children
// have carried a deadline since ranger-base-wj7e9, and this one held the
// launcher lock without one (ranger-base-zfza8). A blown deadline comes back
// as a *GitHangError and NOT as a Die, unwrapped, for the same reason
// capture's does in herdr.go: IsGitHang is how a caller tells "git said no"
// from "git said nothing at all", and only the second leaves the repository
// in a state nobody has read.
func git(dir string, args ...string) (string, error) {
	return gitAs(nil, dir, args...)
}

// THE THREE DOORS A COMMIT-WRITING GIT CHILD GOES THROUGH, and the question
// each answers is WHOSE COMMIT THIS IS (ranger-base-8cye8, ranger-base-am87g).
// Every one of them supplies the launcher's committer pair, because posse's
// process wrote the commit object in all three cases; they differ in the
// AUTHOR, which is whoever wrote the content:
//
//	gitAsLauncher        the committer alone — the content is a commit posse is
//	                     REPLAYING, and git re-supplies its author per commit.
//	gitPosseAuthored     posse wrote the content too: a generated file it
//	                     reproduced, a projection it exported.
//	gitPersonaAuthored   a persona wrote the content and posse only committed
//	                     it: standing orders landed at a kill.
//
// seatidentity.go holds the ruling behind the split and the renders. A fourth
// commit-writing call made through plain `git` — or through a direct
// `exec.Command("git", …)`, which is the other shape that reaches it — is
// caught by a census over the shipped tree's sources
// (internal/treepins/commitidentity_qa_test.go), which is what replaced the
// list of call sites that used to sit in this comment.
//
// Spelled at the call site and not folded into `git` because the question is
// about ONE child and not about the helper: posse runs hundreds of read-only
// git commands per pass, and an identity variable on all of them would be a
// claim about every one of them.

// gitAsLauncher is `git` for a child that WRITES A COMMIT ON POSSE'S OWN
// BEHALF (ranger-base-8cye8): the committer is posse's launcher identity and
// not whoever's git config the launching process happens to run under, which
// on this box is the operator's — the ruling of 2026-12-16 is about exactly
// that field. The author is untouched: on the replay arm git re-supplies it
// per commit from the original, MEASURED in seatidentity.go's block.
//
// TWO CALL SITES, both on the landing's replay arm and both pinned by
// BEHAVIOUR rather than by a census: the rebase itself
// (TestQATheLandingReplayCommitsAsTheLauncher) and the `--continue` that
// writes a replayed commit whose conflict the landing resolved
// (TestTwoFragmentBranchesLandBackToBack's indexed arm).
func gitAsLauncher(dir string, args ...string) (string, error) {
	return gitAs(launcherCommitterVars(), dir, args...)
}

// gitPosseAuthored is `git` for a child that writes a commit posse wrote
// ENTIRELY on its own behalf (ranger-base-am87g): posse is the author and
// posse is the committer, because posse composed the bytes as well as the
// commit object. Two call sites, both pinned by behaviour:
// commitGeneratedIndex (TestLandingRegeneratesAnUnindexedFragmentsIndex) and
// the queue projection (TestQueueCommitLandsTheProjectionThroughARedirect).
func gitPosseAuthored(dir string, args ...string) (string, error) {
	return gitAs(launcherIdentityVars(), dir, args...)
}

// gitPersonaAuthored is `git` for a child that commits a PERSONA's own
// writing (ranger-base-am87g): the persona authors it, posse commits it. One
// call site — LandPersonaMemory, pinned by
// TestKillCommitsThePersonaMemoryNothingElseWould — and the persona is the
// name posse has in hand there, not a guess from the directory.
func gitPersonaAuthored(persona, dir string, args ...string) (string, error) {
	return gitAs(personaAuthoredVars(persona), dir, args...)
}

// gitAs is `git` with variables posse supplies to the child. One error
// shaper for both, because a caller cannot tell the two apart from a
// failure and should not have to.
func gitAs(supply []EnvVar, dir string, args ...string) (string, error) {
	out, errb, err := gitCaptureAs(gitDeadline(args), dir, args, supply)
	trimmed := strings.TrimSpace(string(out))
	if err != nil {
		if IsGitHang(err) {
			return trimmed, err
		}
		msg := errb
		if msg == "" {
			msg = trimmed
		}
		if msg == "" {
			msg = err.Error()
		}
		return trimmed, Die("git %s: %s", strings.Join(args, " "), msg)
	}
	return trimmed, nil
}

// MainCheckout answers the MAIN working tree of the repo dir belongs to, and
// false when dir is not a git repo at all. A linked worktree resolves to the
// checkout it hangs off, so session worktrees never nest.
func MainCheckout(dir string) (string, bool) {
	common, err := git(dir, "rev-parse", "--git-common-dir")
	if err != nil {
		return "", false
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(dir, common)
	}
	// <main checkout>/.git → the main checkout. A bare repo has no working
	// tree to hang a session off, and its common dir has no such parent to
	// mean anything, so it is refused by the HEAD check below either way.
	//
	// Returned in the caller's own spelling, NOT resolved: from the main
	// checkout git answers ".git" and the operator's path survives the join,
	// while from a linked worktree git answers an absolute path it has
	// already resolved through symlinks. So the same repo can come back
	// under two spellings depending on which tree asked — harmless, since
	// every caller either hands the answer to `git -C` or prints it, but
	// it means two answers must be compared with resolveExisting and never
	// as strings. Resolving here instead was measured on ranger-base-q5p1
	// and rejected: the answer is written into each session tree's
	// `.beads/redirect`, and normalizing it rewrites an operator-visible
	// file to buy nothing outside a symlinked checkout.
	return filepath.Clean(filepath.Dir(common)), true
}

// LinkedGitDirs names the git directories a session writes that are NOT
// under its own root, and only a linked worktree has any: a worktree's
// `.git` is a FILE pointing at `<repo>/.git/worktrees/<name>`, where its
// index, HEAD and lock live, and objects and refs land in the common dir
// beside it. Every write boundary posse draws around a session dir — the L2
// seatbelt profile, codex's `--add-dir` roots — has to name these two or the
// persona cannot commit in its own tree at all. In the main checkout `.git`
// is inside the root already, so the answer is empty and nothing is widened.
//
// Resolved the way the rest of the package resolves git dirs (join a
// relative answer against dir) rather than through --absolute-git-dir or
// --path-format, which are newer flags than the floor this code holds to.
func LinkedGitDirs(dir string) []string {
	one := func(flag string) string {
		out, err := git(dir, "rev-parse", flag)
		if err != nil || out == "" {
			return ""
		}
		if !filepath.IsAbs(out) {
			out = filepath.Join(dir, out)
		}
		return filepath.Clean(out)
	}
	gd, cd := one("--git-dir"), one("--git-common-dir")
	if gd == "" || cd == "" || resolveExisting(gd) == resolveExisting(cd) {
		return nil
	}
	return []string{gd, cd}
}

// launchWritableRoots names every directory a self-sandboxing runtime has to
// be TOLD it may write, because its own sandbox confines writes to the
// workspace it starts in:
//
//   - the store of record, which ADR 0012 D3-C usually puts outside the
//     session dir — <dir>/.beads holds a redirect and the database lives in
//     the instance repo it names. Unnamed, every `bd close` and
//     `bd comments add` is denied and the session goes silent
//     (ranger-base-0fb, five of them before anyone read the silence as a
//     cage rather than an agent skipping its bookkeeping).
//   - NOT that store repo's git dirs, and they were here until
//     ranger-base-kfrpv. `beadsGitDirs(home)` stood below, on the reason
//     "`bd sync` COMMITS the JSONL there" (measured, ranger-base-rhw,
//     2026-08-26; this call site, ranger-base-xqwr) — and --add-dir is
//     directory-granular, so it handed a second repo's whole history,
//     refs, hooks and config to a runtime that cages itself. MEASURED
//     2026-11-20: bd 0.50.3 does not stage or commit (`bd sync --help`),
//     the committing spelling `bd sync --full` is denied by every crew
//     PID, and since ADR 0015 §4 the JSONL's committer is the LAUNCHER
//     (App.CommitQueueJSONL), uncaged. SeatbeltWritable's block on the
//     same grant carries the rest of the measurement, and the two sites
//     stay one sentence: the store DIRECTORY is granted, its repo's git is
//     not, at every tier.
//   - in a session worktree, this tree's own git dirs, which hold its index
//     and the repo's objects and sit outside the tree (rangerhq-09o2).
//   - in a tree that carries the box-wide suite queue, its slot dir. The
//     slots are box-wide by design, so they live outside every session's
//     workspace, and a seat that cannot open one cannot run the repo's
//     suite: a codex seat's `make test-arm*` died on
//     `suite-slot.*.lock: Operation not permitted` while claude seats under
//     the seatbelt — which grants ~/.cache whole — took a slot on the same
//     box (ranger-base-r3czg, measured; suitelock.go carries it).
//
// THE TRADE, stated rather than closed: --add-dir is directory-granular, so
// naming THIS tree's own git dirs grants its refs, hooks and config whole.
// ADR 0013 §4 and sessionGitGrants already accept that gap for the session's
// own repo and say so, and nothing narrower is available at this wall — the
// flag cannot name a ref (ranger-base-xqwr). It is no longer extended to
// the STORE repo's: that trade bought a commit nothing makes
// (ranger-base-kfrpv).
//
// One function because three callers must agree: planLaunch renders the line
// the session runs, renderedLaunchLine renders the line ADR 0013 §4's
// reachability row JUDGES, and RelaunchAgent renders the line a session whose
// CLI died comes back on. Two spellings of "the same roots" is a row that
// passes a line nobody launches, or refuses one that would have worked — and
// the relaunch site is the one the row cannot cover at all, since it runs at
// CheckParity time against the launch line (ranger-base-qdtw).
func launchWritableRoots(dir string) []string {
	home := beadsHome(dir)
	roots := append([]string{home}, LinkedGitDirs(dir)...)
	// suiteLockRoot resolves the slot dir exactly as the script does and
	// answers "" in a tree with no queue, so no other repo's session buys a
	// cache grant it has no use for.
	roots = append(roots, suiteLockRoot(dir))
	return dedupeStrings(roots)
}

// repoBranch is the branch checked out in the main repo — the base a session
// branch is cut from and the target the launcher merges back into. "" means
// a detached HEAD, which has no merge-back and so gets no worktree.
func repoBranch(repo string) string {
	b, err := git(repo, "symbolic-ref", "--short", "HEAD")
	if err != nil {
		return ""
	}
	return b
}

// orDetached names a base for a human when there may not be one: a session
// branch cut before posseBase was recorded has no answer, and saying so
// beats printing an empty string mid-sentence.
//
// Every sentence that renders a base goes through it — the persona's work
// prompt, the pass's tree and merge-back lines, `posse worktrees`, the
// merge-back bead's own title and body, and the settle-open escalation's
// tree line (ranger-base-82d9). Base == "" is reachable at all of them
// (ranger-base-nfgh), and the ones that skipped it read
// "never merge to  yourself".
func orDetached(base string) string {
	if base == "" {
		return "the branch it was cut from"
	}
	return base
}

func branchExists(repo, branch string) bool {
	_, err := git(repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+branch)
	return err == nil
}

// baseKey names where a session branch records the branch it was CUT from.
// It is git config on the branch, not a field in the run record, for the
// reason SessionTreesIn reads git too: a kill that could not land its work
// removes the session's meta and leaves the tree standing, so the one record
// that survives every path is the one git keeps. `git branch -d` takes the
// branch's config with it, so retiring a tree leaves nothing behind.
func baseKey(branch string) string { return "branch." + branch + ".posseBase" }

// recordBase writes down the branch the session branch was cut from, at the
// moment it is cut — the only moment the answer is known for certain.
func recordBase(repo, branch, base string) error {
	if base == "" {
		return nil
	}
	_, err := git(repo, "config", baseKey(branch), base)
	return err
}

// beadKey names where a session branch records the bead it was cut FOR — the
// run record ADR 0011 §3 asks for, kept where baseKey is kept and for the
// same reason (ranger-base-nurl). The session meta already carries `bead:`,
// and it is the wrong record for the one question the landing sweep asks:
// the meta is removed by a kill and by a clearDeadMeta, and both of those
// leave the tree and its branch standing. A pointer that disappears exactly
// when the work is stranded cannot be what finds stranded work.
//
// It is a POINTER and never a status, on the same rule as the meta's
// (ADR 0011): what it names is the bead whose store is then asked whether it
// is closed, so nothing here can disagree with the store of record.
func beadKey(branch string) string { return "branch." + branch + ".posseBead" }

// recordBead points a session branch at its bead. Written at every launch
// into the tree rather than only when the branch is cut, because the
// pre-Dial-F slot session (SessionFor(persona, dir)) is reused across beads
// and its pointer moves with it — the same semantics NoteBead gives the
// meta's copy. An empty id clears nothing: an interactive relaunch into a
// bead session must not erase which bead the branch holds.
func recordBead(repo, branch, id string) error {
	if id == "" || branch == "" {
		return nil
	}
	_, err := git(repo, "config", beadKey(branch), id)
	return err
}

// beadOf answers which bead a session branch's commits belong to, or "" when
// nothing recorded it — every branch cut before this landed, and every tree
// made by hand. "" is not a bead that is open: the sweep says out loud that
// it cannot tell rather than landing on a guess (landsweep.go).
func beadOf(repo, branch string) string {
	out, err := git(repo, "config", "--get", beadKey(branch))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// baseOf answers the branch a session's work must land on: the one it was
// cut from. Reading the repo's CURRENT branch instead was the bug in
// ranger-base-5s2o — an operator who switches branches while a persona works
// does not move the target, they just make it temporarily unreachable, and
// merge-back has to say so rather than land the work wherever HEAD happens
// to be.
//
// fallback is what a branch cut before this was recorded gets: the repo's
// own branch, which is the answer that shape always gave. Nothing can
// recover a legacy branch's true base after the fact, and refusing to land
// every tree that predates the fix would strand work that is already in
// flight.
func baseOf(repo, branch, fallback string) string {
	if out, err := git(repo, "config", "--get", baseKey(branch)); err == nil {
		if b := strings.TrimSpace(out); b != "" {
			return b
		}
	}
	return fallback
}

// ─── the detached head a caged session works on (ranger-base-t4f1) ──────────

// detachedKey names where a session branch records that its tree was launched
// on a DETACHED HEAD. Kept in git config on the branch, beside baseKey and
// beadKey and for their reason: the landing sweep has to answer this about a
// tree whose session meta a kill already removed, and `git branch -d` takes
// the record with the branch so a retired tree leaves nothing behind.
//
// It exists because the SPLICE below and the ranger-base-dybv guard read the
// same fact — a worktree HEAD that is off its own branch — and mean opposite
// things by it. Designed-detached is the container tier working as built and
// its work is put back on the branch; accidental is the failure dybv measured
// twice in the field, where a close reported success over commits no ref
// reaches. Without a record the splice would silence the guard for every
// session, which is the one thing it must not do.
func detachedKey(branch string) string { return "branch." + branch + ".posseDetached" }

// recordDetached writes (or clears) that record. Written at every launch into
// the tree rather than only the first, because the tier is a property of the
// LAUNCH: the same tree is relaunched at another cage tier when the PID
// changes, and a record that only ever went on would keep splicing for a
// session posse never detached.
func recordDetached(repo, branch string, on bool) error {
	if branch == "" {
		return nil
	}
	if !on {
		// `--unset` on a key that is not there exits 5. Nothing to clear is
		// not a failure to clear.
		if _, err := git(repo, "config", "--get", detachedKey(branch)); err != nil {
			return nil
		}
		_, err := git(repo, "config", "--unset", detachedKey(branch))
		return err
	}
	_, err := git(repo, "config", detachedKey(branch), "1")
	return err
}

// launchedDetached answers whether posse put this session's tree on a
// detached HEAD. False for every branch cut before this landed and every tree
// made by hand — which is the safe default in both directions: no splice, and
// the dybv guard still reports an off-branch HEAD.
func launchedDetached(repo, branch string) bool {
	out, err := git(repo, "config", "--get", detachedKey(branch))
	return err == nil && strings.TrimSpace(out) == "1"
}

// ─── the base a replay was last attempted against (ranger-base-c6ohn) ────────

// probedBaseKey names where a session branch records the base sha its work
// was last REPLAYED onto — the rebase MergeSessionWork runs, not a question
// anything answered about it. Kept in git config on the branch, beside
// baseKey, beadKey and detachedKey and for their reason: a kill takes the
// session's meta and leaves the tree standing, so the record has to be the
// one git keeps, and `git branch -d` takes it with the branch when the tree
// retires.
//
// WHAT IT IS FOR. The landing sweep skips the replay over a branch that
// already has a merge-back verdict on record, because the replay writes the
// session tree and a tree written every pass never goes quiet
// (ranger-base-9u5zy, ADR 0058 fact 4). One obstacle can change without
// anything the sweep can read changing: a base that moved FORWARD past the
// conflict, the operator answering the handoff by REVERTING the conflicting
// commit rather than resetting main. `git merge-tree` can say the whole-branch
// merge is clean without a worktree (mergesCleanly), but it is a filter and
// not an authority — a whole-branch merge is not a commit-by-commit replay,
// so the two disagree over a branch whose own commits cancel out — and on such
// a branch a filter with no memory lets the replay through on EVERY pass,
// which is the bug it was meant to fix wearing the other operand's clothes.
//
// This is the memory. A replay that already ran against this exact base sha
// is not run again; a base that MOVES is a new question and gets one probe.
// So the cost is one tree write per base movement rather than one per pass,
// and the residual is stated rather than hidden: a branch where merge-tree
// and the rebase disagree, over a base that moves every pass, still probes
// every pass. Nothing cheaper than the replay can tell that branch apart from
// the one that would now land, and the population is narrow — a branch whose
// net diff is empty where its commits conflict one at a time.
func probedBaseKey(branch string) string { return "branch." + branch + ".posseProbedBase" }

// recordProbedBase writes that record, at the moment the replay is about to
// run and from the sha the replay is about to read. Best effort by contract:
// a config write that fails leaves the record where it was, and the worst a
// missing record can do is let the next pass probe again — which is exactly
// what every pass did before this existed.
func recordProbedBase(repo, branch, base string) error {
	if branch == "" || base == "" {
		return nil
	}
	_, err := git(repo, "config", probedBaseKey(branch), base)
	return err
}

// probedBase is the base sha this branch's work was last replayed onto, "" for
// a branch nothing has replayed since this landed. "" un-skips: a question
// nobody recorded an answer to is asked, which is the direction that lands
// work rather than the one that strands it.
func probedBase(repo, branch string) string {
	out, err := git(repo, "config", "--get", probedBaseKey(branch))
	if err != nil {
		return ""
	}
	return strings.TrimSpace(out)
}

// treeDetachedHead is the tree's own HEAD sha when that tree exists and its
// HEAD is on no branch, ("", false) otherwise. Asked of the TREE and not of
// workHead, which deliberately falls back to the branch ref for a retired
// tree — here the fallback would read a tree that is gone as a detached one
// and splice a branch onto itself.
func treeDetachedHead(path string) (string, bool) {
	sha, err := git(path, "rev-parse", "HEAD")
	if err != nil || sha == "" {
		return "", false
	}
	if b, err := git(path, "symbolic-ref", "--quiet", "HEAD"); err == nil && b != "" {
		return "", false
	}
	return sha, true
}

// spliceDetachedWork puts a detached tree's commits back on its session
// branch — the exact command landed() prescribes to a human
// (`git -C <tree> branch -f <branch> HEAD`), run by the launcher for the
// sessions it detached on purpose.
//
// FAST-FORWARD ONLY, and that is not politeness: `branch -f` is a ref write
// with no ancestry check, so a branch tip the tree's HEAD does not reach is
// work this would DELETE. It cannot happen through posse's own paths — the
// branch of a detached tree moves only through this function — so the refusal
// is about the case nothing here controls (an operator's `branch -f`, a
// stale record on a reused branch), and it leaves the dybv guard to report
// the disagreement in the words it already has.
//
// A no-op on every shape that is not a designed detach: a tree that is gone,
// a HEAD on a branch, a branch already at HEAD.
func spliceDetachedWork(t *SessionTree) error {
	head, ok := treeDetachedHead(t.Path)
	if !ok {
		return nil
	}
	// THE IMPORT FIRST (ranger-base-xcucy). A seat with its own object store
	// holds commits the shared store lacks, and over those both questions
	// below are unanswerable: `merge-base --is-ancestor` and `branch -f` exit
	// 128 on a commit git cannot read (MEASURED, design ranger-base-dvw0w
	// D3). A store that will not import refuses the splice, and the work
	// stays in the tree.
	if err := importSeatObjects(t); err != nil {
		return Die("%s's work was not spliced onto %s: %v", AbbrevHome(t.Path), t.Branch, err)
	}
	if tip := refSHA(t.Repo, "refs/heads/"+t.Branch); tip != "" {
		if tip == head {
			return nil
		}
		if !reaches(t.Repo, head, tip) {
			return Die("%s is at %s, which does not reach %s's tip %s — `branch -f` there would delete work, so the splice is refused",
				AbbrevHome(t.Path), abbrevSHA(head), t.Branch, abbrevSHA(tip))
		}
	}
	_, err := git(t.Path, "branch", "-f", t.Branch, "HEAD")
	return err
}

// replayDetachRefusal is the one question MergeSessionWork asks about the
// session TREE before it replays: does the tree's own HEAD hold work the
// branch about to be replayed does not. "" is "the replay may run".
//
// WHY A DETACHED TREE IS A QUESTION AT ALL. The replay is handed the tip every
// content gate in this pass read — `git rebase <base> <from>`, with `from` the
// BRANCH's sha (ranger-base-ty6di) — and runs it in a tree the launcher owns,
// after which moveSessionOntoLanded carries the branch onto what it left
// (ADR 0104 D1/D3). Neither half reads the tree's HEAD. So a tree whose HEAD
// sits on commits the branch does not name has those commits replayed by
// nothing and landed by nothing, and that move carries the branch off them and
// leaves them reachable from that HEAD alone. Which of the two tips is the
// session's work is not a question posse can answer — the branch is where
// posse's own splice puts a designed detach's work, the tree's HEAD is where
// an accidental one left it — so the replay is refused and the sentence names
// the command that settles it.
//
// REFUSED HERE AND NOWHERE ELSE, which is why the words are this function's to
// get right. The fast-forward arm asks a WEAKER form of it for itself, in
// landed()'s words (`reaches(branch, head)`, ranger-base-dybv — there a HEAD
// merely ahead of the tip is ordinary work that lands next pass); on THIS arm
// — the one whose base moved — that read is skipped on purpose, so the refusal
// that arrives is this one and it has to name the replay. The threshold here
// is the stricter `tip != head` because the replay is about to REWRITE the
// range, and a tree one commit ahead of what is replayed would have that
// commit's parent rewritten out from under it.
//
// IT REACHES BOTH KINDS OF DETACH. The accidental one gets here the moment the
// off-branch refusal's own cure is run (offBranchCure); the DESIGNED one gets
// here on every walled session whose base moved, because spliceDetachedWork
// puts the branch on the work and deliberately leaves HEAD where it was
// (PrepareSessionHead, ranger-base-pe5g5). For that second kind the two tips
// AGREE, so the ordinary answer over a walled seat is "" — which is the whole
// of why this function may read the tree and write nothing.
//
// IT USED TO ATTACH, AND NOTHING NEEDS THAT ANY MORE (ranger-base-jrv7p).
// `git rebase <base>` resolving HEAD for itself was the reason it ever did:
// that form moves whatever HEAD names, so over a
// detached tree the replay's output went onto no ref at all while the
// fast-forward under it took a BRANCH the rebase never moved and whose parent
// was no longer the base — one unreferenced commit per pass, no landing ever,
// and the merge-back block re-filing against each new sha. MEASURED 2026-11-14
// on this box, git 2.56.0, one fixture both ways: detached, the base moved,
// `rebase` leaves the branch at the pre-rebase commit and `merge --ff-only`
// answers "Not possible to fast-forward"; with HEAD attached to the same commit
// the rebase updates `refs/heads/posse/s1` and the fast-forward lands
// (ranger-base-wg4z1 — in the field it stranded ranger-base-cq3vi's work pass
// after pass while recovering ranger-base-3iybl).
//
// That measurement still holds, and it is still why the branch must be carried
// onto the replay. What changed is WHO carries it, and ADR 0104 finished the
// job ranger-base-ty6di started: the replay names its own start, runs it in a
// worktree the launcher owns (D1), and the branch is moved onto what it left
// only after main has the commits (D3, moveSessionOntoLanded, which detaches
// this tree for itself first). The two consumers the attach was for were
// exactly what that moved — the reproduction's commit, which asks
// `symbolic-ref HEAD` before it commits at all and now runs in the landing
// tree, and the land check's undo, which refused over a detached tree and
// landed unjudged instead and is deleted outright (D4, a block never moves the
// branch now). ADR 0104's own consequences name the attach left with no
// consumer as its one residual and file it as this bead.
//
// WHAT THE ATTACH STILL COST, once it bought nothing: a walled seat works on a
// detached HEAD BY DESIGN and its two tips agree, so for every one of them the
// attach ran, rewrote the session tree's HEAD file, and moved not one sha —
// including on the landings that then went on to BLOCK, which are meant to
// touch the session tree not at all. And the file is not an arbitrary one:
// ADR 0058 fact 4 denominates the retire grace in writes to the tree's own git
// dir, HEAD among them, so a landing that refused also pushed the retire of
// the tree it refused out by another `retire_tree_after:`.
func replayDetachRefusal(t *SessionTree) string {
	head, detached := treeDetachedHead(t.Path)
	if !detached {
		return ""
	}
	// The branch EXISTS by the time anything reaches here — MergeSessionWork
	// returns through landed() when it does not — so a tip that does not
	// resolve is not one of the answers this has to word.
	tip := refSHA(t.Repo, "refs/heads/"+t.Branch)
	if tip == head {
		return ""
	}
	return fmt.Sprintf("%s moved on and %s has a DETACHED HEAD at %s while %s is at %s — the two hold different work, the replay would carry %s and leave the tree's own commits reachable from nothing but its HEAD, and only you can say which is the session's; `%s`, then `posse worktrees --land`",
		t.Base, AbbrevHome(t.Path), abbrevSHA(head), t.Branch, abbrevSHA(tip), t.Branch, offBranchCure(t))
}

// PrepareSessionHead decides, at every launch into a session worktree,
// whether HEAD sits ON the session branch or off it — because at the
// container tier the answer is what the git grant is made of
// (ranger-base-t4f1, closing ranger-base-6q5e).
//
// A caged session's common-dir mount is `:ro` with read-write overlays of
// `worktrees/<own>`, `objects` and `logs` and NOTHING under `refs`
// (sessionCommonDirWrites, cage.go): the ref half of L2's grant is not a
// mount list, since a bind mount's source must exist and git creates
// `refs/heads/<branch>.lock` at commit time. On a detached HEAD there is no
// ref to write — a commit moves the per-worktree HEAD and lands its objects
// and reflog, all three inside the overlays, measured at L2 in
// seatbeltworktreegit_qa_test.go — so detaching is what buys the narrowing
// rather than costing the session its commit.
//
// Both directions, deliberately. The tier is a property of the launch and the
// tree outlives it: a PID that drops `cage: container`, or a `--cage seatbelt`
// relaunch, would otherwise inherit a detached HEAD forever and take the dybv
// guard's sensitivity with it. So an uncaged launch into a tree posse
// detached splices the work back and checks the branch out again.
//
// Errors REFUSE the launch, and the asymmetry is the point: a caged session
// whose HEAD could not be detached, or whose `logs/` could not be made,
// cannot commit at all inside the cage it is about to enter, and a persona
// discovering that at its first commit is worse than a launch that does not
// happen. The re-attach direction only warns — the work is already on the
// branch by then and the session runs fine off a detached HEAD.
//
// It runs where planLaunch resolves the tier, which on the relaunch path is
// the preflight — outside the launcher lock, and before the old session is
// killed (relaunch.go). That is the same position EnsureSessionTree already
// occupies, and the same reason makes it safe: everything written here is
// this session's own — its tree's HEAD, its own branch's ref and its own
// branch's config — never a store another launcher shares.
//
// The one case worth naming: a relaunch re-enters the plan with the tier the
// meta RECORDED (RecreateOpts passes m.Cage), so it normally finds the tree
// already in the state it wants and does nothing but move the branch up to
// the work. It can differ only when the PID's `cage:` was raised between two
// launches of one session name, and then the detach lands while the old
// session is still alive in that tree — a session this pass is about to kill,
// whose commits the splice keeps either way. Not free, and small enough to
// state rather than restructure the launch around.
//
// EVERY TIER POSSE WALLS, NOT ONLY THE CAGE (ranger-base-pe5g5, design
// ranger-base-dvw0w D2). `walled` is the launch going
// behind an OS wall posse renders — L2 seatbelt, L3 bwrap, L4 container —
// and every one of those now commits on a detached HEAD, so none of their
// git grants names a branch ref: the producers already answer nothing over a
// detached tree (sessionGitGrants, sessionRefDirs, bwrapGitSwap), and the
// launcher calls this BEFORE the parity probe and the wall render read the
// tree (herdrback.go), so what they read is the detached shape. A launch with
// no OS wall keeps the re-attach arm above, as before.
//
// `caged` is the narrower L4 fact and buys only the cage's own furniture
// (prepareCageFurniture): `logs/` and an empty `config.worktree`, which
// exist because a container bind's source must exist. L2 and L3 handle an
// absent `config.worktree` in their own render, so making one there would
// change a wall this slice does not mean to touch. caged implies walled.
func PrepareSessionHead(t *SessionTree, walled, caged bool, warn io.Writer) error {
	if t == nil || t.Path == "" || t.Branch == "" {
		return nil
	}
	if caged {
		walled = true
	}
	if !walled {
		if !launchedDetached(t.Repo, t.Branch) {
			return nil
		}
		if err := spliceDetachedWork(t); err != nil {
			fmt.Fprintf(warnw(warn), "posse: %s keeps a detached HEAD — %v\n", AbbrevHome(t.Path), err)
			return nil
		}
		if _, ok := treeDetachedHead(t.Path); ok {
			if _, err := git(t.Path, "checkout", t.Branch); err != nil {
				fmt.Fprintf(warnw(warn), "posse: %s stays on a detached HEAD (%v) — its work is on %s and lands from there\n", AbbrevHome(t.Path), err, t.Branch)
				return nil
			}
		}
		if err := recordDetached(t.Repo, t.Branch, false); err != nil {
			fmt.Fprintf(warnw(warn), "posse: %s is back on %s but the record did not clear (%v)\n", AbbrevHome(t.Path), t.Branch, err)
		}
		return nil
	}
	if caged {
		if err := prepareCageFurniture(t); err != nil {
			return err
		}
	}
	// The seat's own object store, which the L3 and L4 walls bind over
	// `<common>/objects` (ranger-base-21i98, ADR 0099 D1) and darwin's
	// seatbelt tier grants in place of that dir, which it denies
	// (ranger-base-5blmt).
	if seatStoreMechanism(caged) {
		if err := prepareSeatStoreAt(t, seatStoreSideless(caged)); err != nil {
			return err
		}
	}
	return detachForWall(t, warn)
}

// prepareCageFurniture makes the two sources the container tier's binds need
// and posse never otherwise writes. L4 only (PrepareSessionHead's `caged`).
func prepareCageFurniture(t *SessionTree) error {
	// `logs/` is one of the three overlays and a read-write bind of a source
	// that does not exist is DROPPED by cageOverlay's Stat guard, which would
	// leave `<common>/logs` `:ro` inside the cage. NOT because the session's
	// commit needs it — measured, and it does not: a detached commit's reflog
	// is the per-worktree `worktrees/<own>/logs/HEAD` (probe arms A5/A5b,
	// docs/adr/0014-l4-worktree-narrowing.probe.sh). What the mkdir buys is a
	// rendered mount set that does not depend on whether this repo has ever
	// updated a shared ref, and a cage where a git operation that does update
	// one gets its reflog rather than a fatal.
	dirs := LinkedGitDirs(t.Path)
	if len(dirs) != 2 {
		return Die("%s is not a linked worktree (git names no common dir), so the container tier's narrowed git grant cannot be built for it", AbbrevHome(t.Path))
	}
	if err := os.MkdirAll(filepath.Join(dirs[1], "logs"), 0o755); err != nil {
		return Die("session worktree: %s has no logs/ and one could not be made (%v) — the caged session would reach a :ro reflog for every shared-ref update it makes", AbbrevHome(dirs[1]), err)
	}
	// `config.worktree` is the one file in ADR 0038 decision 4b's `:ro`
	// bind set that does not exist yet: posse never sets
	// `extensions.worktreeConfig`, so no live worktree carries one, and the
	// deny direction's Stat (cageOverlayFile, cage.go) DROPS a bind whose
	// source is absent — which would leave the path creatable by the
	// session, under the read-write `worktrees/<own>` overlay, for the
	// repo where the operator did turn the extension on. Not the Stat's
	// fault and not fixable there: a `-v` bind of an absent source is not
	// refused by the engine, it creates the source as a DIRECTORY, and a
	// `config.worktree` directory makes every git command in the tree
	// fatal ("unknown error occurred while reading the configuration
	// files", MEASURED 2026-09-05, git 2.50.1, ranger-base-n3ywd). So the
	// launcher makes the source, like `logs/` above, and the wall is
	// unconditional instead of keyed on a config key the session cannot
	// reach anyway.
	//
	// An EMPTY file is inert in both directions (MEASURED): with the
	// extension off git never reads it, and with it on there are no keys
	// to read. Never truncating an existing one — that would be posse
	// deleting the operator's own per-worktree config.
	if cw := filepath.Join(dirs[0], "config.worktree"); !fileExists(cw) {
		f, err := os.OpenFile(cw, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return Die("session worktree: %s could not be made (%v) — the caged session's :ro bind of it would be dropped for want of a source, leaving the file that selects this tree's extra config writable inside the cage", AbbrevHome(cw), err)
		}
		if err := f.Close(); err != nil {
			return Die("session worktree: %s was made but not closed (%v)", AbbrevHome(cw), err)
		}
	}
	return nil
}

// detachForWall is PrepareSessionHead's walled arm: the tree goes (or stays)
// on a detached HEAD and the record says posse put it there. Every walled
// tier, L2 through L4.
func detachForWall(t *SessionTree, warn io.Writer) error {
	if _, ok := treeDetachedHead(t.Path); ok {
		// A relaunch into a tree this launcher already detached. Move the
		// branch up to the work FIRST — a kill between two walled sessions
		// would otherwise leave the commits of the first on no ref — and
		// leave HEAD where it is.
		if err := spliceDetachedWork(t); err != nil {
			fmt.Fprintf(warnw(warn), "posse: %s\n", err)
		}
	} else if _, err := git(t.Path, "checkout", "--detach"); err != nil {
		return Die("session worktree: %s could not be detached (%v) — a walled session commits on a detached HEAD and nothing in this tier's git grant can write a ref", AbbrevHome(t.Path), err)
	}
	if err := recordDetached(t.Repo, t.Branch, true); err != nil {
		return Die("session worktree: %s was detached but the record did not stick (%v) — the close would read the tree's HEAD as an accidental detach and refuse to land it", AbbrevHome(t.Path), err)
	}
	return nil
}

// ─── creating a session's tree ───────────────────────────────────────────────

// PlanSessionTree answers WHERE a session's tree would be, without making
// anything. It exists because dispatch has to tell the persona which tree
// and which branch it is working in — in a work prompt written before the
// launch, on the argv path — and a predicted answer that the launch then
// contradicts is worse than no answer. Same predicate, one function, called
// twice: the plan and the launch cannot disagree.
//
// nil, nil is the honest "no worktree here": a dir that is not a git repo,
// or a repo on a detached HEAD with no session branch to return to (nothing
// to cut from, nothing to merge back into). Both fall back to the shared
// checkout, which is what posse did before this landed.
func (a *App) PlanSessionTree(dir, session string) (*SessionTree, error) {
	repo, ok := MainCheckout(dir)
	if !ok {
		return nil, nil
	}
	base := repoBranch(repo)
	branch := SessionBranch(session)
	// A detached checkout is only fatal to a tree this launch would have to
	// CUT: with no branch under HEAD there is no base to cut from. A session
	// branch that already exists needs none — it was cut from a base
	// recorded on the branch itself, and it is still that session's private
	// tree whether or not the operator can take its work today. Answering
	// nil here was ranger-base-q5p1: a relaunch while the operator bisected
	// blanked the recreated record's repo/branch, and close and kill then
	// read a live private tree as a shared checkout and skipped its landing
	// entirely. Deferring the merge-back is the honest cost of a detached
	// HEAD (MergeSessionWork says so in words); forgetting where the work
	// is, is not.
	if base == "" && !branchExists(repo, branch) {
		return nil, nil
	}
	path, err := a.SessionTreePath(repo, session)
	if err != nil {
		return nil, err
	}
	// A branch that already exists was cut from a base recorded then, and
	// that is where its work lands. For one this launch is about to cut, the
	// repo's branch IS the base and baseOf answers it.
	return &SessionTree{Repo: repo, Path: path, Branch: branch, Base: baseOf(repo, branch, base)}, nil
}

// EnsureSessionTree gives the session its own working tree, index and HEAD,
// and is idempotent: a relaunch, a resume, or a second pass over the same
// bead lands in the tree that already exists.
//
// It returns (nil, nil) — no worktree, the shared checkout, a line on warn —
// for the cases PlanSessionTree names. Fail-open is deliberate: a launch must
// not die because the operator is bisecting. Every other failure is an error,
// because a worktree that was asked for and half-made is not a state to
// launch a persona into.
func (a *App) EnsureSessionTree(dir, session string, warn io.Writer) (*SessionTree, error) {
	t, err := a.PlanSessionTree(dir, session)
	if err != nil {
		return nil, err
	}
	if t == nil {
		if repo, ok := MainCheckout(dir); ok {
			fmt.Fprintf(warnw(warn), "posse: %s has a detached HEAD — %s launches in the SHARED checkout (no session worktree, no merge-back)\n", AbbrevHome(repo), session)
		}
		return nil, nil
	}
	// The tree survives a detached checkout; only the landing waits for one.
	// Said here because this is where the operator is looking — the merge
	// itself may not be attempted for hours (ranger-base-q5p1).
	if repoBranch(t.Repo) == "" {
		fmt.Fprintf(warnw(warn), "posse: %s has a detached HEAD — %s keeps its own tree on %s; its work lands on %s once that branch is checked out there (posse worktrees --land)\n",
			AbbrevHome(t.Repo), session, t.Branch, orDetached(t.Base))
	}

	if have, err := existingTree(t); err != nil {
		return nil, err
	} else if have {
		// Seeding is idempotent and re-run on purpose: a redirect the
		// operator deleted, or a link added to config since the tree was
		// made, is repaired on the next launch into it.
		return t, seedTree(t, a)
	}
	if err := os.MkdirAll(filepath.Dir(t.Path), 0o755); err != nil {
		return nil, Die("session worktree: %v", err)
	}
	// A worktree dir removed by hand leaves a registration behind, and git
	// then refuses to re-add the path. Pruning first is what makes this
	// idempotent across an operator's `rm -rf`.
	_ = pruneWorktrees(t.Repo)
	add := []string{"worktree", "add", t.Path, t.Branch}
	cut := !branchExists(t.Repo, t.Branch)
	if cut {
		add = []string{"worktree", "add", "-b", t.Branch, t.Path, t.Base}
	}
	if _, err := git(t.Repo, add...); err != nil {
		return nil, err
	}
	if cut {
		// Written here and nowhere else: this is the one moment the branch's
		// base is a fact rather than a guess about the operator's checkout.
		if err := recordBase(t.Repo, t.Branch, t.Base); err != nil {
			return nil, err
		}
	}
	return t, seedTree(t, a)
}

// existingTree answers whether path is already this session's worktree. A
// path that exists but is something else is an error, never a thing to
// overwrite: it is either another repo's worktree or a directory somebody
// meant to keep.
//
// The one off-branch HEAD it accepts is the detach POSSE RECORDED for this
// branch (ranger-base-p60mv). The launcher runs the two prepares in a fixed
// order: EnsureSessionTree first, before anything else reads `dir`, and
// PrepareSessionHead later, once the tier is resolved (herdrback.go). So a
// first container-tier launch leaves the tree detached, and every SECOND
// launch into that session — a relaunch, a resume, a `--cage container`
// re-entry — hands this function a tree posse itself detached, whatever tier
// that launch goes on to resolve. Refusing it killed the launch before
// PrepareSessionHead could splice or re-attach anything, in the words written
// for a path belonging to another repo.
//
// An ACCIDENTAL detach keeps that refusal: no record, so no splice will move
// its work and no land can take it, which is the dybv failure this guard
// exists for. The record is what tells the two apart, and it is the same pair
// PrepareSessionHead and spliceDetachedWork read.
func existingTree(t *SessionTree) (bool, error) {
	if _, err := os.Stat(t.Path); err != nil {
		return false, nil
	}
	got, ok := MainCheckout(t.Path)
	if !ok {
		return false, Die("session worktree: %s exists and is not a git worktree", t.Path)
	}
	if resolveExisting(got) != resolveExisting(t.Repo) {
		return false, Die("session worktree: %s belongs to %s, not %s", t.Path, got, t.Repo)
	}
	head, err := git(t.Path, "symbolic-ref", "--short", "HEAD")
	if err != nil || head != t.Branch {
		if launchedDetached(t.Repo, t.Branch) {
			if _, detached := treeDetachedHead(t.Path); detached {
				return true, nil
			}
		}
		return false, Die("session worktree: %s is on %q, not %q", t.Path, head, t.Branch)
	}
	return true, nil
}

// seedTree gives the fresh checkout the two things the main checkout has
// that git does not carry: the beads redirect, so the work graph does not
// fork, and whatever gitignored paths the operator declared in
// `worktree_link:`. Then it hides both from git, because a thing the
// LAUNCHER wrote is not the seat's uncommitted work and every reader of
// `git status` in this package would otherwise call it that
// (seedScaffoldExcludes, ranger-base-e01op).
func seedTree(t *SessionTree, a *App) error {
	if err := seedBeadsRedirect(t); err != nil {
		return err
	}
	if err := seedWorktreeLinks(t, a); err != nil {
		return err
	}
	seedScaffoldExcludes(t, a)
	return nil
}

// seedBeadsRedirect points the worktree's `.beads` at the ONE database the
// repo already uses, resolving the main checkout's own redirect first so a
// chain is never built. Absolute, because bd's relative form is measured to
// resolve against the worktree ROOT and not against `.beads/` — one `..` off
// and bd warns once and silently falls back to a stale path (rangerhq-09o2).
// An absolute path has no such arithmetic to get wrong.
//
// Who reads it, since bd does not — not on 0.49.1 and not on 0.50.3 against
// the SQLite store posse runs on, where bd resolves the worktree to the main
// checkout by itself (see the CORRECTED and WHICH VERSION bullets above; a
// no-db store does read this file, and then answers from the worktree's own
// jsonl regardless, so it is no help there either): POSSE does. beadsHome (beadloss.go) resolves this file, and the seatbelt
// writable set and the codex launch line are built from what it answers
// (ADR 0012 D3-C). A worktree with no redirect leaves beadsHome answering
// the worktree's own `.beads`, so a caged persona is granted a directory bd
// never opens and denied the one it does — `failed to open database: …
// operation not permitted`, which is ranger-base-0fb verbatim, out of a bd
// resolution that was correct all along. So this is not belt-and-braces for
// the graph on today's bd; it is the cage's only account of where the store
// is, and it stays the belt for a bd that loses the worktree resolution.
func seedBeadsRedirect(t *SessionTree) error {
	src := filepath.Join(t.Repo, ".beads")
	if st, err := os.Stat(src); err != nil || !st.IsDir() {
		return nil // no beads in this repo: nothing to keep unforked
	}
	target := src
	// isRegularFile (gates.go) before the open, the same guard the launch
	// path's other readers of this file carry (ranger-base-gs9r,
	// ranger-base-92n5p, ranger-base-fvfve): os.ReadFile on a FIFO with no
	// writer never returns, and this read is ABOVE all of theirs — seedTree
	// runs from EnsureSessionTree, which HerdrBackend calls before anything
	// else reads `dir`, so before planLaunch and before both
	// InstallCommitGuardHook and CheckParityIn. One mkfifo in a checkout
	// wedged every dispatched launch into it with nothing printed and no
	// deadline anywhere above (ranger-base-xc2s4). A special file is never a
	// redirect posse wrote and cannot be one, so it gets the answer every
	// other unreadable redirect already gets here: target stays src, reached
	// without the open.
	redirect := filepath.Join(src, "redirect")
	if isRegularFile(redirect) {
		if b, err := os.ReadFile(redirect); err == nil {
			if p := strings.TrimSpace(string(b)); p != "" {
				if !filepath.IsAbs(p) {
					p = filepath.Join(t.Repo, p)
				}
				target = filepath.Clean(p)
			}
		}
	}
	// os.MkdirAll Stats each component, so THAT primitive still follows a
	// symlink at <tree>/.beads itself — the residual ranger-base-42au9 found
	// one component up from the write below, and ranger-base-efe36 closes it
	// the same way the write closed the leaf: resolve through the tree's own
	// directory fd (os.Root = openat/renameat with the kernel's own escape
	// check) rather than through a path the session can redirect with a link.
	// os.Root refuses an escaping component AT THE SYSCALL, so there is no
	// check-then-write window a leftover session process can race — an lstat
	// guard in front of MkdirAll would have had exactly that window. A link
	// INSIDE the tree is still followed (arm G of
	// internal/posse/seedparentescape_test.go): that is fine, the write stays
	// under t.Path either way. A non-directory AT .beads itself — symlink,
	// FIFO, regular file — is the session's and never posse's render, so it
	// gets the leaf's own answer: replaced, not opened and not followed.
	root, err := os.OpenRoot(t.Path)
	if err != nil {
		return Die("session worktree beads redirect: %v", err)
	}
	defer root.Close()
	if fi, err := root.Lstat(".beads"); err == nil && !fi.IsDir() {
		if err := root.Remove(".beads"); err != nil {
			return Die("session worktree beads redirect: %v", err)
		}
	}
	if err := root.Mkdir(".beads", 0o755); err != nil && !os.IsExist(err) {
		return Die("session worktree beads redirect: %v", err)
	}
	// And the WRITE, which is of the same class and was cleared as "the WRITE,
	// not a read" by the census above (ranger-base-lwfhe, escaping
	// ranger-base-xc2s4). It gets a stronger answer than the read's, because it
	// has a stronger problem: this destination is the SESSION's own worktree,
	// which every caged session can write by construction, and the writer is the
	// LAUNCHER, outside the cage. So the session chooses the file at that path
	// and an uncaged process writes to it — the file's TYPE (a FIFO: os.WriteFile
	// opens O_WRONLY|O_CREATE|O_TRUNC, and open(2) for write on a pipe with no
	// reader blocks exactly as open for read on one with no writer does, so one
	// mkfifo wedged every later dispatched launch into that tree with nothing
	// printed and no deadline above, ranger-base-lwfhe) and, through a symlink,
	// its PATH (a guard that Stats answers true for a symlink to a regular file
	// and the write goes THROUGH it, out of the tree and into any file the
	// launcher's uid can write — ranger-base-d14e1, P1, measured as a clobber of
	// the constitution/gate class ADR 0002 §3 walls off from persona writes, and
	// a dangling one CREATES a file out there).
	//
	// Both fall to one primitive, and it is not a check: NEVER OPEN THE
	// DESTINATION — the security lane's ruling on ranger-base-d14e1, carried out
	// here under ranger-base-aojiu and, for the directory above it, under
	// ranger-base-efe36. Write the bytes to a sibling temp (a fresh inode,
	// O_CREATE|O_EXCL, inside .beads so the rename stays within one filesystem
	// and resolved through the same root fd) and rename it over the name.
	// rename(2) replaces the destination's last component without following it
	// and without opening it: a symlink is REPLACED and the file it pointed at
	// is untouched, a FIFO is replaced without the open that blocked, a
	// directory errors (file exists) so Die returns rather than hanging. All
	// three MEASURED, 2026-09-05.
	//
	// It closes a fourth shape of the same class for free, which is the sign
	// the primitive is right rather than merely sufficient: a session that
	// chmods its own redirect 0444 killed every
	// later relaunch into that tree with "permission denied" on both earlier
	// revisions, because the write opened the file; a rename needs write on the
	// DIRECTORY, not on the file it replaces. An lstat guard would have closed
	// the symlink arm and left a check-then-write window a session's leftover
	// background process can race; a rename has no window. O_NOFOLLOW is the
	// wrong primitive here for the same reason the guard was — it refuses the
	// symlink (ELOOP, measured) and still OPENS a FIFO.
	//
	// isRegularFile is deliberately left on os.Stat at all five of its call
	// sites, the read above included — the security lane's census on
	// ranger-base-d14e1. They are READ guards asking "is what I would open
	// regular", where following the link is the point: os.Stat catches a symlink
	// to a FIFO and os.Lstat would not, and refuseNonRegularHook documents that a
	// symlinked hook installs by design. This write was the only site of its
	// class under the session tree (line 691 is O_EXCL; seedWorktreeLinks is
	// Lstat+Symlink, both now against the same root).
	//
	// Rename-over-a-temp is already how this package replaces a file it must not
	// leave half-written: replaceMeta (herdrback.go), plancache.go ×2,
	// modelavail.go, trust.go, refresh.go. As there, a crash between create and
	// rename leaves litter rather than a wrong file; the temp is dot-prefixed so
	// nothing reading this directory for a redirect can mistake one for it, and
	// it carries the pid and a nanosecond timestamp rather than CreateTemp's
	// pattern so two concurrent seeds of the same tree never collide on it.
	tmp := filepath.Join(".beads", fmt.Sprintf(".redirect-%d-%d", os.Getpid(), time.Now().UnixNano()))
	f, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return Die("session worktree beads redirect: %v", err)
	}
	defer root.Remove(tmp) // no-op once the rename has taken it
	if _, err := f.WriteString(target + "\n"); err != nil {
		f.Close()
		return Die("session worktree beads redirect: %v", err)
	}
	// OpenFile above already asked 0644, but honor CreateTemp's old contract
	// explicitly rather than trust the umask: beadsHome reads this on the
	// launch path and the mode is part of it.
	if err := f.Chmod(0o644); err != nil {
		f.Close()
		return Die("session worktree beads redirect: %v", err)
	}
	if err := f.Close(); err != nil {
		return Die("session worktree beads redirect: %v", err)
	}
	if err := root.Rename(tmp, filepath.Join(".beads", "redirect")); err != nil {
		return Die("session worktree beads redirect: %v", err)
	}
	return nil
}

// seedWorktreeLinks symlinks the repo-relative paths named in config
// `worktree_link:` from the main checkout into the fresh worktree. They are
// the gitignored things a checkout does not carry and a session may need —
// `plugin/bin/` and `bin/` in this repo, a local settings file in another.
// Declared rather than guessed: linking every gitignored path would link
// build output and caches two personas would then race over.
//
// Same class as seedBeadsRedirect's parent, same fix (ranger-base-42au9 arm
// J, closed under ranger-base-efe36): os.MkdirAll(filepath.Dir(dst)) Stats
// each component, so a link a caged seat planted at, say, `<tree>/plugin`
// (with `plugin/bin` declared) was FOLLOWED, and the create-only Symlink
// then landed a link named `bin` outside the tree, in the main checkout's
// own directory tree, pointing at `src`. Resolving every write against the
// tree's own directory fd closes it the same way: an escaping component is
// refused at the syscall, and a link INSIDE the tree is still followed by
// design (dst may itself be several components under a declared subdir).
func seedWorktreeLinks(t *SessionTree, a *App) error {
	root, err := os.OpenRoot(t.Path)
	if err != nil {
		return Die("worktree_link: %v", err)
	}
	defer root.Close()
	links, err := declaredWorktreeLinks(t, a)
	if err != nil {
		return err
	}
	for _, clean := range links {
		if _, err := root.Lstat(clean); err == nil {
			continue // git checked it out, or a previous launch linked it
		}
		if err := root.MkdirAll(filepath.Dir(clean), 0o755); err != nil {
			return Die("worktree_link %s: %v", clean, err)
		}
		// The target is absolute — t.Repo joined on the line below — and
		// becomes the symlink's TARGET STRING, not a path Root resolves:
		// Root only walks the LINK's own name (clean), which is what stays
		// inside the tree.
		if err := root.Symlink(filepath.Join(t.Repo, clean), clean); err != nil {
			return Die("worktree_link %s: %v", clean, err)
		}
	}
	return nil
}

// declaredWorktreeLinks is the repo-relative paths `worktree_link:` declares
// that the MAIN CHECKOUT actually has. A declared path the operator never
// made is skipped, not invented; one that escapes the repo refuses the
// launch rather than being dropped quietly, because a misconfiguration that
// links nothing and says nothing is the worse of the two.
//
// A function rather than a loop body because it has two readers now
// (ranger-base-e01op): seedWorktreeLinks makes the links, and
// seedScaffoldExcludes hides the ones it made. One read of the config, one
// escape check, one answer — two spellings of "which paths are declared"
// would be two chances to disagree about what was linked and what was
// excluded.
func declaredWorktreeLinks(t *SessionTree, a *App) ([]string, error) {
	var out []string
	for _, rel := range YamlList(a.ConfigPath, "worktree_link") {
		rel = strings.TrimSpace(rel)
		if rel == "" {
			continue
		}
		clean := filepath.Clean(rel)
		if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
			return nil, Die("worktree_link: %q must be a path inside the repo", rel)
		}
		if _, err := os.Lstat(filepath.Join(t.Repo, clean)); err != nil {
			continue // the main checkout does not have it either
		}
		out = append(out, clean)
	}
	return out, nil
}

// seedScaffoldExcludes hides the launcher's OWN scaffolding from git, so a
// brand-new session tree is `git status --porcelain`-clean before the seat
// types its first command (ranger-base-e01op, upstream issue #10).
//
// THE INCIDENT. Neither thing seedTree writes was excluded. `.beads/redirect`
// is covered only by bd's own `.beads/.gitignore`, which the fresh `.beads`
// seedBeadsRedirect makes — one directory holding one file — does not have;
// and a `worktree_link:` path is a SYMLINK here where the main checkout has
// the directory, so an operator `.gitignore` that spells it `.bob/` matches a
// directory and misses the link (MEASURED 2026-10-09, git 2.50.1: the main
// checkout is clean and the worktree reads `?? .bob`). So a clean seat's tree
// read `?? .beads/redirect` and `?? .bob` before it had done anything, and at
// close the closed-dirty check (ADR 0041) read those two as the persona's
// unlanded work and filed a P1 handoff at it. The cost is one spurious P1 per
// close and a reader trained to discount closed-dirty, which is the one
// signal that must never be discounted.
//
// WHY AT THE SOURCE AND NOT A SUBTRACTION IN THAT CHECK. ADR 0041 is not the
// only reader of this tree's status: `posse worktrees`, the reap guard
// (reapguard.go) and RemoveSessionTree's refusal all read dirtyPaths, and the
// persona reads `git status` with its own eyes. A scaffolding set subtracted
// in one of them is still dirt in the other three, and the last reader is a
// human who would be told the tree is clean by a tool while git says it is
// not. An exclude makes it clean for all five, and the launcher's own
// scaffolding is the one thing here posse is entitled to speak for.
//
// EXACT, NEVER A CLASS. Only a path the tree ACTUALLY holds as posse's own
// render is named: `.beads/redirect` when it is a regular file, and a
// declared link when it is a SYMLINK. A declared path git checked out is
// tracked and gets no pattern — the operator who declares a tracked
// directory by mistake must not then have the seat's NEW files under it go
// invisible, which is the silent-loss mirror of the bug this closes. For the
// same reason there is no `.beads/` and no glob here: the queue files are
// bd's, `issues.jsonl` is tracked in repos that are not this one, and posse
// does not get to decide that for them.
//
// AND NOT A PATTERN THE MAIN CHECKOUT WOULD FEEL (ranger-base-7ebv6, from
// ranger-base-751ha). info/exclude is the COMMON one — git reads no other
// (appendGitExcludes) — so the operator's own checkout reads every line
// written here. A declared path that checkout holds untracked and UN-ignored
// was therefore silently ignored THERE from the first session tree onward:
// `?? .secrets/env` before seeding, nothing after, `!! .secrets/env` under
// `--ignored`, so a `git add -A` salvage in the main checkout would skip it
// (MEASURED 2026-10-09, git 2.50.1). That is posse deciding an ignore for the
// operator's own file, which is the thing the paragraph above declines to do
// for `.beads/` and for a tracked declared path.
//
// So a pattern is written only where it costs that checkout nothing: the path
// is one the main checkout does not have at all, or one git there ALREADY
// ignores (ignoredInMainCheckout). A tracked path answers "not ignored" and
// is withheld too, which is the same rule the symlink test already reaches by
// another road. What it gives up is said plainly: in a repo whose main
// checkout shows the scaffolding path as ordinary dirt, the session tree keeps
// its `??` line and ADR 0041's closed-dirty check can still raise it. That is
// the under-exclude direction — a visible file, not a hidden one — and it is
// the half of the trade that does not lose anybody's work.
//
// AND IT IS SATISFIED IN THE INCIDENT'S OWN SHAPE, which is the measurement
// that matters here: every store this instance reads ignores `.beads/redirect`
// in its MAIN checkout — two of them through a `.beads/` line in the
// operator's `.gitignore`, the third through bd's own `.beads/.gitignore`,
// which is precisely the file the fresh `.beads` seedBeadsRedirect makes does
// NOT have. That asymmetry is the whole of ranger-base-e01op, so the one path
// this gate was most likely to withhold is one it admits (MEASURED
// 2026-10-09). `worktree_link:` declares nothing on this instance at all, and
// is documented for gitignored paths where it does.
//
// Best effort, and after the seeding rather than before: nothing reads the
// tree's status in between, and a pattern for scaffolding that does not exist
// is a line in the operator's file that says nothing. It is re-run on every
// launch into the tree for seedTree's own reason — an exclude the operator
// deleted, or a link added to config since the tree was made, is repaired on
// the next one.
func seedScaffoldExcludes(t *SessionTree, a *App) {
	root, err := os.OpenRoot(t.Path)
	if err != nil {
		return
	}
	defer root.Close()
	var pats []string
	keep := func(clean string) {
		if ignoredInMainCheckout(t.Repo, clean) {
			pats = append(pats, filepath.ToSlash(clean))
		}
	}
	redirect := filepath.Join(".beads", "redirect")
	if fi, err := root.Lstat(redirect); err == nil && fi.Mode().IsRegular() {
		keep(redirect)
	}
	links, err := declaredWorktreeLinks(t, a)
	if err != nil {
		return // seedWorktreeLinks has already refused this launch over it
	}
	for _, clean := range links {
		if fi, err := root.Lstat(clean); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			keep(clean)
		}
	}
	appendGitExcludes(t.Path, "the launcher's own session-tree scaffolding (ranger-base-e01op) — not the seat's work", pats)
}

// ignoredInMainCheckout reports whether a pattern for rel is posse's to write:
// true when the operator's main checkout does not have that path at all, and
// true when git THERE already ignores it. See seedScaffoldExcludes.
//
// Asked of the main checkout and not of the session tree, because the file the
// pattern lands in is the common one and the main checkout is the reader that
// did not ask for it. Asked with `git check-ignore`, which is git's own answer
// to this question rather than a second implementation of pattern matching:
// MEASURED 2026-10-09, git 2.50.1, over a repo whose .gitignore says `.bob/` —
// `check-ignore -q .bob` exits 0 for the bare directory name as well as for
// `.bob/` and `.bob/x`, and exits 1 for a tracked path and for an untracked
// un-ignored one. A tracked path is thus withheld, which is right for a second
// reason: an ignore pattern does not reach a tracked file, so the line would
// buy nothing and only widen what the operator's checkout hides.
//
// Any answer that is not a clean exit 0 withholds the pattern, which is the
// safe direction — a `??` line somebody can see, rather than a file nobody
// can.
func ignoredInMainCheckout(repo, rel string) bool {
	if _, err := os.Lstat(filepath.Join(repo, rel)); err != nil {
		return true // nothing of the operator's there for a pattern to hide
	}
	return protocolCmd(exec.Command("git", "-C", repo, "check-ignore", "-q", "--", rel)).Run() == nil
}

// ─── merging a session's work back ───────────────────────────────────────────

// MergeOutcome is what one merge-back attempt did. Nothing here is inferred:
// Commits is counted, Merged is only true when the base is MEASURED to
// contain the session's work (landed asks), and Reason names the obstacle in
// the operator's words when it did not.
type MergeOutcome struct {
	Branch  string
	Base    string
	Commits int      // commits holding the session's work that base did not have
	Merged  bool     // base now contains them — measured, never assumed
	Rebased bool     // base had moved, so the branch was replayed onto it
	Dirty   []string // uncommitted paths left in the worktree (never merged)
	Reason  string   // why not merged ("" when Merged)

	// Standing says this outcome was NOT produced by attempting the merge:
	// the sweep found a block already on record, skipped the probe that
	// would write the session tree (landsweep.go's standingMergeBlock), and
	// filled Reason with the sentence it reports in place of asking — "<id>
	// already answered this and is still open …". That sentence is a report
	// about the RECORD and not a reading of the obstacle, which matters to
	// anything that would treat Reason as a fresh fact: restateMergeBlocked
	// would otherwise overwrite a still-standing handoff's real reason with
	// it, losing the one thing blockStillStands reads that body for
	// (ranger-base-zyrr4).
	Standing bool

	// Equivalent pairs each commit ahead of the base with the commit on the
	// base that already holds its work under another sha. Non-empty only
	// when EVERY commit ahead is accounted for — that is the whole point of
	// it, and the difference between "already landed, retire freely" and
	// "this tree is the only copy".
	Equivalent []string

	// Unmeasured is what that pairing rests on for the commits no
	// measurement of CONTENT accounts for — git's `-x` trailer, an identity
	// match on a replay, or both — in the words the two other surfaces
	// already use for it (unmeasuredClause). "" says every commit's account
	// is a patch-id measurement, which is the only evidence that can say
	// nothing here is unlanded.
	Unmeasured string

	// Prior is WHY an outcome that merged nothing had nothing to merge, and
	// PriorTip the commit the base already holds — the one state whose two
	// meanings the pass used to print as one sentence (github issue 7,
	// ranger-base-n73bx). Set only when Merged is true and Commits is 0;
	// PriorUnasked on every other outcome.
	Prior    PriorLanding
	PriorTip string

	// LandCheckWarning is the ⚠ a REPLAYED landing owes when the repo's own
	// check (ADR 0087, landcheck.go) did not judge it green and it landed
	// anyway: the base was already red, or the check could not answer at all.
	// "" when the check said green, when the repo ships none, and on every
	// landing that was not a replay.
	//
	// Said out loud at every site that prints a landing, beside
	// RegeneratedNote and for its reason: a tip that reached the base without
	// being judged is a fact about main that nobody else on the pass will
	// mention. It is never filed as a bead — D3 makes this arm a landing, and
	// a handoff over work that DID land is the false strand report
	// ranger-base-g2xf measured.
	LandCheckWarning string

	// SessionWarning is the ⚠ a landing owes when the base TOOK the commits
	// and the session's own branch or worktree could not then be put on them
	// (ADR 0104 D3, moveSessionOntoLanded). "" on every other outcome.
	//
	// It is a warning field and not a Reason BECAUSE IT IS SET ONLY WHERE
	// THIS OUTCOME MERGED, which is the invariant MergeOutcome.Reason's own
	// doc states. MergeSessionWork produces one sentence for this and asks
	// landed() which channel it belongs in: the base holds every commit the
	// session had — a tree that would not check the landed tip out — and it
	// is this ⚠, with Blocked() false and no merge-back bead, because a
	// handoff over work that landed is ranger-base-g2xf's false strand
	// report. The base does NOT hold it — a branch the compare-and-swap
	// refused, because something else put a commit there — and the same
	// sentence stays in Reason, where a human is asked to read it.
	//
	// Said out loud at every site that prints a landing, beside
	// LandCheckWarning and for its reason: a session tree left detached at a
	// commit the landing did not put it on is a fact nobody else on the pass
	// will mention.
	SessionWarning string

	// Regenerated names the generated files this landing REPRODUCED rather
	// than replayed (ranger-base-7h8k4, generatedindex.go) — committed on the
	// branch before the fast-forward, or staged into a replayed commit that
	// had conflicted in nothing else. Said out loud because a commit the
	// launcher wrote on a persona's behalf is one nobody will otherwise
	// expect to find in `git log`, the same reason a memory landing says so.
	Regenerated []string
}

// PriorLanding is the three answers to "there was nothing to merge, so what
// was already there" — the question github issue 7 (ranger-base-n73bx) found
// nobody asking. A seat closes with one commit, the pass fast-forwards it
// ("1 commit(s) fast-forwarded … onto main"), and the NEXT settle of the same
// bead printed "closed with no commit on posse/<branch> — nothing to merge":
// both true in sequence, and the second contradicts the first in the one log
// the operator reads to know whether work landed.
//
// Ancestry cannot tell the two apart, which is why this is a type and not an
// `if`. A branch that never committed sits at the commit it was cut from; a
// branch whose work was fast-forwarded sits at the commit the base was MOVED
// to. Both are reachable from the base, both count zero ahead of it, and
// neither a count nor a `merge-base` distinguishes them without the cut
// point — which posse records nowhere. The branch's own REFLOG does
// (branchEverMoved), and it is the instrument this shop already read for
// exactly this question: ADR 0041's incident is reported as "the branch's
// reflog is a single 'Created from main'".
type PriorLanding string

const (
	// PriorUnasked is every outcome that merged something, or merged
	// nothing because it could not merge at all. The question is only
	// about Merged with Commits == 0.
	PriorUnasked PriorLanding = ""

	// PriorNoCommit is a branch git's reflog says never moved off the
	// commit it was cut at: nothing was ever committed, so there was never
	// anything to land. ADR 0041's shape, and the eight-of-twelve ordinary
	// case its §5 measured — a design, question or verify close.
	PriorNoCommit PriorLanding = "no-commit"

	// PriorLanded is a branch that DID move and whose tip the base already
	// holds: an earlier pass (or an earlier settle of this one) landed it,
	// and this one has nothing left to do.
	PriorLanded PriorLanding = "landed-earlier"

	// PriorUnread is a reflog that answered neither — gone with the branch,
	// expired, or switched off. Said as the unknown it is rather than
	// collapsed into either neighbour, which is the whole defect above.
	PriorUnread PriorLanding = "unread"
)

// EquivalentNote is the sentence that tells an already-landed branch apart
// from a stranded one. Before it, both printed the same words (the strand's)
// and only a hand measurement could say which was which — ranger-base-g2xf.
// "" when there is nothing to tell apart.
//
// It asks the evidence, because "nothing here is unlanded" is a measurement
// claim and two of the three kinds of pairing are not measurements
// (ranger-base-dmzk7). This is the surface that decides whether a human is
// told at all — Blocked() is false on every equivalence and no
// merge-back-blocked bead is filed — and over an identity match it was
// asserting the confident sentence while unaccountedFor, on the same tree in
// the same pass, said "compare before retiring the tree". Two confidences,
// one piece of evidence, and the confident one won where it cost the most:
// a session that AMENDS a commit the launcher already landed keeps the
// author, author date and subject, so the pairing still matches and the new
// bytes are on no ref but this branch.
//
// The unmeasured arm says what unaccountedFor and treeState say, and only
// that. It does NOT report a strand: contentNotOnBase cannot tell the amend
// above from the case this whole arm exists for — a rebase whose conflict a
// human resolved by keeping both sides, where the branch's bytes are on main
// nowhere and the work is nevertheless entirely landed (ranger-base-nw9zg,
// ranger-base-emgdb). Only a person reading the two can say which, so the
// sentence sends them to read it rather than guessing for them in either
// direction.
func (o MergeOutcome) EquivalentNote() string {
	if len(o.Equivalent) == 0 {
		return ""
	}
	if o.Unmeasured == "" {
		return fmt.Sprintf("%d commit(s) on %s are already on %s under other sha(s) (%s) — nothing here is unlanded",
			len(o.Equivalent), o.Branch, o.Base, strings.Join(o.Equivalent, ", "))
	}
	return fmt.Sprintf("%d commit(s) on %s are accounted for on %s under other sha(s), %s; compare (`git log %s..%s`) before retiring the tree",
		len(o.Equivalent), o.Branch, o.Base, o.Unmeasured, o.Base, o.Branch)
}

// Blocked is "the merge was attempted, answered, and the answer was no" —
// the one state that owes a human a handoff (noteMergeBlocked).
//
// Both halves are load-bearing. !Merged alone is also true of the ZERO
// outcome a MergeSessionWork that returned an error leaves behind: no
// branch was read, no obstacle was named, and a P1 whose whole body is
// "reason: " helps nobody. Reason is the witness that the function got as
// far as deciding — it is set on every nil-error return that did not merge
// (landed(), and every early return above it) and cleared on every one that
// did, which is the invariant MergeOutcome.Reason's own comment states.
func (o MergeOutcome) Blocked() bool {
	return !o.Merged && o.Reason != ""
}

// RegeneratedNote is the one sentence a reproduced generated file is worth
// saying out loud, and "" when the landing reproduced nothing. It names the
// branch, because the commit is on the branch and that is where a reader goes
// looking for a commit they did not write.
func (o MergeOutcome) RegeneratedNote() string {
	if len(o.Regenerated) == 0 {
		return ""
	}
	return fmt.Sprintf("%s reproduced on %s at landing — generated file(s), regenerated rather than replayed (`%s`)",
		strings.Join(o.Regenerated, " "), o.Branch, notesIndexCommand)
}

// refreshGeneratedIndex reproduces the generated notes index on the branch
// that is about to fast-forward, and commits it there — so the base takes a
// tip whose generated file matches its own inputs, and the tree pin on main
// stays green over a landing nobody watched (ranger-base-7h8k4;
// generatedindex.go has the measurement and the whole of the reasoning).
//
// It returns the generated paths it committed, the SHA of the commit it made
// on the branch (ranger-base-hpinu — the one operand regenTip can check the
// re-read against, and "" exactly when it committed nothing), and — when the
// index could not be reproduced at all — the refusal to report instead of
// landing. Nothing committed and no refusal is the ordinary answer: this repo
// ships no generator, the branch changed none of the inputs, the seat already
// ran the generator itself, the branch carries a generator of its own, or the
// generated file is the persona's uncommitted work and therefore not this
// function's to overwrite (ADR 0041 §1–§2).
//
// GATED ON THE FAST-FORWARD BEING THE NEXT STEP, which is what `reaches` asks:
// a commit minted on a commit that still has to be REPLAYED would be one more
// hunk against the generated file for the replay to conflict on — this
// function's own defect, handed to the rebase. So it answers "nothing to do"
// until the tree's HEAD is where a fast-forward can take it, and
// MergeSessionWork asks it again on the far side of the replay.
//
// WHICH TREE, AND WHAT ITS HEAD IS ALLOWED TO BE (ADR 0104 D1). `tree` is the
// working tree to reproduce and commit in, and `onto` is the branch that
// tree's HEAD must name — or "" for a tree whose HEAD must be DETACHED,
// because its HEAD is itself what the landing takes. The two callers are the
// two arms:
//
//   - the fast-forward arm passes the SESSION tree and `t.Branch`: the commit
//     moves the branch, which is the ref the fast-forward behind it takes, and
//     regenTip re-reads that ref against the sha this made.
//   - the replay arm passes the LAUNCHER's landing tree and "": the replay
//     left its output on that tree's detached HEAD, the commit moves that HEAD
//     and no ref at all, and `replayed` is read from it afterwards. Nothing in
//     the session's tree or on its branch is written by that arm at all, which
//     is the whole of ranger-base-cfg3o.
//
// THE COMMIT IS ON THE HEAD THE CALLER NAMED OR NOWHERE. A session launched at
// the container tier works on a detached HEAD on purpose (PrepareSessionHead),
// and a commit made in that tree lands on no ref at all — so on the
// fast-forward arm a tree whose HEAD is not this branch is left exactly as it
// is, and its fragment lands with whatever index the seat committed. Named as
// a residual rather than fixed here: putting the work back on the branch is
// spliceDetachedWork's, it has already run by the time anything reaches this
// line, and what it moves is the BRANCH and never the worktree's HEAD. The
// replay arm has the mirror of that guard and it is not a residual there: a
// landing tree whose HEAD is somehow ATTACHED is not a tree this function made
// any assumption about, so it does nothing in it.
func refreshGeneratedIndex(t *SessionTree, tree, onto string) ([]string, string, string) {
	// The generator in the base's checkout, the inputs in the tree being
	// landed, and the fast-forward as the next step — any of the three missing
	// is "nothing to do" and not a refusal. The inputs are asked for because a
	// branch that removed the directory outright removed the generated file
	// with it, and a generator pointed at a directory that is not there would
	// fail in the one shape that reads as a broken generator.
	if !generatorShipped(t.Repo) || !isDirPath(filepath.Join(tree, notesFragmentDir)) {
		return nil, "", ""
	}
	// WHOSE HEAD, ASKED BEFORE IT IS READ. Both arms need the commit this is
	// about, and both need to know that committing here moves what the caller
	// thinks it moves: the branch on one arm, nothing but the tree's own HEAD
	// on the other.
	if onto != "" {
		if cur, err := git(tree, "symbolic-ref", "--short", "HEAD"); err != nil || cur != onto {
			return nil, "", ""
		}
	} else if _, err := git(tree, "symbolic-ref", "--quiet", "HEAD"); err == nil {
		return nil, "", ""
	}
	head, err := git(tree, "rev-parse", "HEAD")
	if err != nil || head == "" {
		return nil, "", ""
	}
	if !reaches(t.Repo, head, t.Base) {
		return nil, "", ""
	}
	touched, ok := branchChangedIndexInputs(t, head)
	switch {
	case !ok || !touched:
		return nil, "", ""
	case !generatorIsTheTreesOwn(t.Repo, tree):
		// THE PROGRAM IN HAND IS NOT THIS TREE'S, so there is nothing honest
		// to run: the branch carries a generator of its own, or the operator
		// is mid-edit on theirs. The index lands as the seat committed it, and
		// generatedindex.go's "whose generator runs" says why that is not a
		// gap — but a seat that closed over a red suite lands a stale index
		// here, as it did before any of this existed.
		return nil, "", ""
	case differsFromHEAD(tree, notesIndexPath):
		return nil, "", "" // uncommitted, and therefore the persona's
	case notesIndexCurrent(t.Repo, tree):
		return nil, "", "" // the seat ran the generator: nothing to reproduce
	}
	// gitSaid for a child that is not git: what it does is flatten the
	// complaint to one line, drop the hint block and bound the length, and
	// this sentence is embedded verbatim in a bead for the same reason every
	// other one here is.
	cause, made := "", ""
	if err := regenerateNotesIndex(t.Repo, tree); err != nil {
		cause = gitSaid(err)
	} else if !differsFromHEAD(tree, notesIndexPath) {
		// The belt behind `--check`: whatever the generator says, the commit
		// is made only when git can see something to commit.
		return nil, "", ""
	} else if sha, err := commitGeneratedIndex(t, tree, notesIndexPath); err != nil {
		cause = gitSaid(err)
	} else {
		made = sha
	}
	if cause != "" {
		// EVERY refusal restores, and the arm that needs it most is the one
		// above it (ranger-base-jqe3b). A generator that WROTE and then failed
		// — killed at generatorTimeout with `Path.write_text` past its
		// truncate, or any write error after it — leaves a short file in the
		// session tree, and the restore used to hang off the commit arm alone.
		// What that costs is worse than the dirt: the NEXT pass reads its own
		// leftover at `differsFromHEAD` above, abstains as if the file were the
		// persona's uncommitted work, and fast-forwards a stale index onto main
		// — the defect ranger-base-7h8k4 was filed to stop, produced by its own
		// fix. MEASURED by TestLandingRefusalDirtLandsAStaleIndex, which was
		// red over the old placement in both of its halves.
		//
		// IT RESTORES THE TREE IT WROTE IN, which on the replay arm is the
		// launcher's own and about to be removed. The call stays there rather
		// than being skipped for it: the file is restored in whatever tree was
		// written, which is the only honest reading of "restore", and the
		// REMEDY the sentence prescribes is still the persona's to run in
		// their own tree — that is where the fragment and the committed index
		// both live, and where the commit has to be made (ADR 0104 D1).
		restoreGeneratedIndex(tree, notesIndexPath)
		return nil, "", fmt.Sprintf("%s is generated from %s/ and this landing could not reproduce it (%s) — nothing was landed; run `%s` in %s, commit it path-limited, and `posse worktrees --land`",
			notesIndexPath, notesFragmentDir, cause, notesIndexCommand, AbbrevHome(t.Path))
	}
	return []string{notesIndexPath}, made, ""
}

// MergeSessionWork is the launcher's half of ADR-0011-§1-serialized option A
// (rangerhq-jbyr): fast-forward the session branch onto the repo's own
// branch, rebasing it first when the branch has moved underneath.
//
// It never merges non-fast-forward and it never commits: a fast-forward
// creates no commit, so the prepare-commit-msg wall is not in the path and
// there is no merge commit for a persona's hook to refuse. Every failure
// leaves the branch and the worktree exactly as they were — a conflicted
// rebase is aborted — so the persona's work is never the thing that is lost
// when a merge cannot happen.
//
// CALLERS MUST HOLD THE LAUNCHER LOCK. This moves the repo's branch, which
// is the same kind of check-then-act against a shared store that ADR 0011 §1
// serializes everything else for.
//
// It takes the App for one reason: constitutionLandRefusal below prescribes
// `posse promote`, and whether that command can run at all is a fact about
// the HOME (its manifest and its `constitution:` key), not about the session
// tree — so the refusal cannot be written honestly without one
// (ranger-base-17cmp). Handing the sentence in instead of the App was the
// alternative and is not cheaper: this is the only caller of that function,
// so the same App would have had to reach this frame regardless. Every
// caller already holds one.
func MergeSessionWork(a *App, t *SessionTree) (MergeOutcome, error) {
	o := MergeOutcome{Branch: t.Branch, Base: t.Base}
	// THE SPLICE (ranger-base-t4f1), before every guard below it. A session
	// launched at the container tier works on a DETACHED HEAD, because that
	// is what lets its git grant name no ref at all (PrepareSessionHead), so
	// its commits are in the TREE and the branch is still where it was cut.
	// That is the shape ranger-base-dybv measured a false Merged over and
	// ranger-base-g2xf a false strand report over, and every guard from here
	// down — branchExists, the rev-list count, constitutionOnBranch, landed
	// — reads it as the anomaly it is for every OTHER session. Putting the
	// work back on the branch first is what keeps those guards catching the
	// ACCIDENTAL case: it runs only for a session posse recorded as detached
	// on purpose, and it is fast-forward only.
	//
	// Under the launcher lock like the rest of this function, and before
	// `t.Base == ""`: a repo whose own HEAD is detached has nowhere to land
	// today, and the work still belongs on its branch for the pass that can.
	//
	// A refused splice is not reported here: what refuses it is a branch tip
	// the tree's HEAD does not reach, which is exactly the disagreement
	// landed() already names in words that send the operator to read it. A
	// second sentence would be the same finding twice.
	//
	// The seat's own store is imported first (ranger-base-xcucy): every read
	// below is a read of the tip's objects. The splice imports for itself;
	// this is the import for a tree the launcher did not detach. A store that
	// will not import is a refusal and not an error, so the sweep files it
	// like any other block — somebody has to read why.
	if err := importSeatObjects(t); err != nil {
		o.Reason = fmt.Sprintf("%s's own object store could not be imported (%v), so nothing in it is landed and the tree is kept", AbbrevHome(t.Path), err)
		return o, nil
	}
	if launchedDetached(t.Repo, t.Branch) {
		_ = spliceDetachedWork(t)
	}
	if t.Base == "" {
		o.Reason = fmt.Sprintf("%s has a detached HEAD — there is no branch for %s to land on", AbbrevHome(t.Repo), t.Branch)
		return o, nil
	}
	if !branchExists(t.Repo, t.Branch) {
		// The branch is gone. That is USUALLY "nothing was ever committed on
		// it" — and used to be read as that and nothing else, which is a
		// guess, and the wrong one whenever the tree is still sitting on
		// commits the branch was retired out from under. landed asks the
		// tree instead of guessing.
		return landed(o, t), nil
	}
	// THE COMMIT THIS LANDING TAKES, RESOLVED ONCE (ranger-base-jkbol, from
	// the re-verify on ranger-base-q4p06).
	//
	// Every content gate below used to read workHead — the WORKTREE's HEAD
	// first and the branch only for a retired tree — while the thing that
	// lands is `merge --ff-only <branch>`. Those are the same commit for a
	// tree sitting on its own branch and for a tree that is gone, which is
	// nearly every session, and they are different commits the moment a seat
	// steps HEAD off the tip it committed: MEASURED 2026-12-26, plain git, a
	// scratch repo — commit a credential-shaped line on `sess`, then
	// `git checkout --detach HEAD~1` in the worktree, and `base...HEAD` has
	// zero added lines while `merge --ff-only sess` puts the line on main.
	// Every gate green over a diff that was not the landing's.
	//
	// Who could reach it: any seat that can write its own refs/heads/<branch>
	// — a shim or degraded seat. A walled seat cannot, because its branch
	// moves only by spliceDetachedWork, which takes the tree's HEAD.
	//
	// So the tip is read HERE, from the ref the merge moves, after the splice
	// has put a detached tree's work on it — and it is read ONCE and threaded,
	// not re-asked per gate: three reads of a ref a seat can still move are
	// three different answers, and the one that matters is the one the merge
	// takes. Which is why the merge takes this SHA and not the name, on both
	// arms: between the last gate and the fast-forward the ref can move again,
	// and a landing of a commit no gate read is the whole of this bead.
	//
	// The retired tree workHead's second arm existed for is covered by
	// construction — a branch ref is what it fell back to. What is NOT covered
	// is the tree's own HEAD off that ref, which no content gate can answer
	// for; that is asked below, before anything merges.
	//
	// "" after branchExists said yes is the branch going between two reads
	// (`branch -D` in the shared checkout, which is nobody's to serialize),
	// and landed() already words a session whose branch is gone.
	tip := refSHA(t.Repo, t.Branch)
	if tip == "" {
		return landed(o, t), nil
	}
	o.Dirty = dirtyPaths(t.Path)
	n, err := git(t.Repo, "rev-list", "--count", t.Base+".."+tip)
	if err != nil {
		return o, err
	}
	if o.Commits, err = strconv.Atoi(n); err != nil {
		return o, Die("git rev-list --count %s..%s: unreadable answer %q", t.Base, tip, n)
	}
	if o.Commits == 0 {
		// Nothing ahead of the base ON THE BRANCH is not nothing ahead of it
		// in the TREE: a worktree whose HEAD is detached takes the persona's
		// commits with it and leaves the branch where it was cut. That read
		// as "nothing to merge" and reported a successful close over work no
		// ref would ever reach (ranger-base-dybv).
		return landed(o, t), nil
	}
	// A LANDING NEVER PUTS BACK WHAT A PARK HOLDS (ranger-base-3s2ig, from
	// the finding in ranger-base-zlvyk; park.go says what a park is and what
	// reading one costs).
	//
	// Asked HERE: after the range is counted, because the range is the
	// question, and before every arm that can move anything — both
	// fast-forwards, the replay, and refreshGeneratedIndex's commit on the
	// branch. The fast-forward is as much a carrier as the replay is: a seat
	// whose branch was cut from the held tip and whose base has NOT moved
	// since the park lands the held commits by sha, with no rebase involved.
	//
	// IT BLOCKS RATHER THAN WARNING, and that is the decision this bead was
	// filed to make. A park is somebody's answer to a push hold; a landing
	// that undoes it costs a second park, a second hold bead and a revert on
	// the base, and the branch cannot be repaired from here because a carrier
	// is checked out by a LIVE seat. So it joins every other verdict in this
	// chain — reported, never repaired — and the sweep re-prints it until the
	// park is lifted or the branch is rebased past it. One park can therefore
	// print a standing block on every pass for hours, which is the cost, and
	// it is paid where the alternative is main holding work a hold refused.
	//
	// It preempts the equivalence report below, which is a real cost and the
	// right side of it: a carrier whose own work HAS reached the base under
	// other shas is reported blocked rather than Merged, so its tree is not
	// retired while a park stands over it — exactly the state ranger-base-zlvyk
	// measured a re-landing out of.
	if ref, sha, why := parkedLanding(t, tip); why != "" {
		o.Reason = why
		return o, nil
	} else if ref != "" {
		o.Reason = parkLandRefusal(t, ref, sha)
		return o, nil
	}
	// THE LANDING GATE (ranger-base-xcucy, design ranger-base-dvw0w D1/D5).
	// After the import, every object the branch reaches beyond the base is
	// in the shared store, or nothing lands: a fast-forward onto a commit
	// whose tree or blobs nobody can read is history every reader of the
	// base then fails on. Asked of the BRANCH, which is what every landing
	// arm below moves the base to — the splice above has already put a
	// detached tree's work there.
	if why := landingGateReason(t, tip); why != "" {
		o.Reason = why
		return o, nil
	}
	// `git merge` moves the branch the repo has CHECKED OUT, which is not
	// necessarily the one this session was cut from: the operator's checkout
	// is the one store here that the launcher lock does NOT govern (ADR 0011
	// §1), and a `git checkout -b` in it between reading the base and acting
	// on it used to land the persona's commit on the operator's own branch
	// while reporting the base merged (ranger-base-5s2o). Asked immediately
	// before the merge, so the window is as small as a check-then-act
	// against somebody else's checkout can be made.
	if why := notOnBase(t); why != "" {
		o.Reason = why
		return o, nil
	}
	// THE BELT BEHIND THE COMMIT WALL (ranger-base-ak3e). The L3 arm that
	// refuses a persona commit touching the constitution keys on RHQ_PERSONA
	// and so stands down to `env -i` — the residual PrePushHook documents for
	// its own marker. This is the same class asked where a session cannot
	// reach: the launcher's own process, operator-side, under the launcher
	// lock, about a branch that is already written. A commit that got past
	// the hook still does not become main's.
	//
	// Reported, never repaired: the branch keeps every commit, the sweep
	// prints its ⚠ line on every pass, and the operator lands it by hand once
	// they have read the diff. That is the intended workflow rather than a
	// degradation of it — ADR 0015 §3 makes putting constitution prose in
	// force the operator's act, and an unattended fast-forward is not that.
	if hit, why := constitutionOnBranch(t, tip); why != "" {
		o.Reason = why
		return o, nil
	} else if len(hit) > 0 {
		if alreadyOnBase(t, tip, &o) {
			return o, nil
		}
		o.Reason = constitutionLandRefusal(a, t, hit)
		return o, nil
	}
	// AND THE SAME BELT OVER WHAT THE BRANCH SAYS, not only over which paths
	// it touches (ranger-base-ydtaz, from the incident on ranger-base-w8f5j).
	// Every gate above this one asks about the SHAPE of a landing and none of
	// them reads a line of it, so a seat commit carrying a credential literal
	// fast-forwarded onto main with every one of them green — and from main
	// the next push puts it on a public remote, where rotation is the only
	// fix. credentialland.go has the measurements, the reuse and the reason
	// this is not in ADR 0087's check: that check does not run on the
	// unreplayed fast-forward arm, which is the arm the incident landed
	// through and 50 of main's last 300 commits with it.
	//
	// Reported, never repaired, and for the constitution gate's reason one
	// step sharper: the launcher cannot tell a planted fixture from a live
	// credential, the two remedies are opposite — land it by hand, or rotate
	// it and rewrite the branch — and only a human who has read the line can
	// choose. Asked AFTER the constitution gate so a branch holding both
	// keeps the refusal it has always had, and before every fast-forward
	// below, which is both arms.
	if what, file, line, commit, err := credentialOnBranch(t, tip); err != nil {
		o.Reason = credentialDiffRefusal(t, err)
		return o, nil
	} else if what != "" {
		if alreadyOnBase(t, tip, &o) {
			return o, nil
		}
		o.Reason = credentialLandRefusal(t, what, file, line, commit)
		return o, nil
	}
	// AND THE DETERMINISTIC HALF BESIDE IT (ranger-base-xvwfh, from the same
	// incident). The gate above reads what a commit CONTAINS, against a table
	// that is a table; this one reads what every stray commit lacks. 869413b5
	// "add note" came out of a seat whose bead was being worked in a different
	// repository, and its posse worktree should have landed nothing — the one
	// question that would have held it back is the one this shop answers a
	// thousand times a day and no gate asked: which bead is this commit for.
	// beadland.go has the measurements (600 of main's last 600 pass), the
	// record it reads and the three residuals.
	//
	// Reported, never repaired, like every gate in this chain. The launcher
	// cannot tell a stray commit from a seat that simply forgot the id, the
	// two remedies are opposite — drop it, or re-message it and land — and
	// only somebody who has read the commit can choose.
	//
	// Asked AFTER the credential gate so a branch holding both keeps the
	// sharper refusal, and above the arm split with it: a gate that reads
	// commits runs above the split (ADR 0101 D3), and the incident landed
	// through the unreplayed fast-forward.
	if sha, n, err := beadlessOnBranch(t, tip); err != nil {
		o.Reason = beadlessLogRefusal(t, err)
		return o, nil
	} else if sha != "" {
		if alreadyOnBase(t, tip, &o) {
			return o, nil
		}
		o.Reason = beadlessLandRefusal(t, sha, n)
		return o, nil
	}
	// AND THE TREE'S OWN HEAD IS ASKED BEFORE ANYTHING MOVES
	// (ranger-base-jkbol, the other half of the tip above). Every gate from
	// here up now reads the commit the merge takes, which is the branch —
	// so nothing above this line reads the tree at all, and a tree sitting
	// on work that is off its own branch would have the branch landed under
	// it and the rest stranded. landed() has said that in words since
	// ranger-base-dybv; it said it AFTER the merge, where "nothing was
	// landed" is already false. Asked here, nothing is.
	//
	// The question is `reaches(t.Branch, head)` and not `head != tip`, and
	// the difference is a race this box runs all day: a seat that commits
	// between the tip above and this line leaves HEAD AHEAD of the tip on
	// its own branch, which is ordinary work and not a strand — that commit
	// simply lands on the next pass, over gates that have read it. Only a
	// HEAD the branch does not reach at all is the anomaly, and it is the
	// same threshold removalTips and nothingToLand already use.
	//
	// landed() and not a sentence of its own: it asks equivalentOnBase for
	// itself, so a detached tree whose work the base already holds under
	// other shas still reports as landed (ranger-base-d8o6) instead of
	// gaining a refusal reprinted every pass forever.
	//
	// ON THE ARM THAT IS ABOUT TO MERGE, and only it. The REPLAY arm refuses
	// this very shape before its own merge and in sharper words
	// (replayDetachRefusal: the replay carries the BRANCH, so a tip that
	// disagrees with the tree's HEAD holds work only a human can attribute)
	// — so asking here on that arm would take a refusal that names the replay
	// and replace it with one that does not. `reaches(branch, base)`
	// is the same question refreshGeneratedIndex asks below for the same
	// reason: it is true exactly when the next step is the fast-forward.
	if reaches(t.Repo, t.Branch, t.Base) {
		if head, ok := workHead(t); ok && !reaches(t.Repo, t.Branch, head) {
			return landed(o, t), nil
		}
	}
	// A GENERATED FILE IS REPRODUCED, NEVER REPLAYED (ranger-base-7h8k4). The
	// fast-forward below is the whole of the landing for a branch the base has
	// not moved under, and three such landings in one day put a fragment on
	// main whose generated index did not name it — so the index is reproduced
	// on the branch HERE, where the tip the base is about to take is the tip
	// this reads. Nothing to reproduce is the ordinary answer and costs one
	// ancestry read; refreshGeneratedIndex's own header has the rest.
	if regen, made, why := refreshGeneratedIndex(t, t.Path, t.Branch); why != "" {
		o.Reason = why
		return o, nil
	} else if len(regen) > 0 {
		o.Regenerated, o.Commits = addPath(o.Regenerated, regen...), o.Commits+len(regen)
		// THE ONE THING ON THIS PATH THAT MOVES THE REF ON PURPOSE
		// (ranger-base-jkbol). The call above commits the reproduced index ON
		// the branch, so the tip the gates read is no longer the tip, and a
		// fast-forward to the gates' sha would drop the very commit it just
		// made — main's index stale again, which is ranger-base-7h8k4's whole
		// defect. So the ref is re-read, and taken only when it is AT the
		// commit that call made (`made`, ranger-base-hpinu) — the distance
		// alone said how far the ref moved and not which commit it moved to.
		moved, why := regenTip(t, tip, made, len(regen))
		if why != "" {
			o.Reason = why
			return o, nil
		}
		tip = moved
	}
	// THE SHA AND NOT THE NAME, on this arm and the replay's (ranger-base-jkbol):
	// a landing of a commit no gate in this pass read is what the tip above
	// exists to prevent, and `merge --ff-only <branch>` would take wherever the
	// ref is NOW. git refuses this exactly as it refuses the name — a sha the
	// base does not reach is not a fast-forward — and a seat that moved its ref
	// after the gates ran simply lands the read tip, with the rest left for the
	// next pass to read.
	if _, err := git(t.Repo, "merge", "--ff-only", tip); err == nil {
		return landed(o, t), nil
	} else if IsGitHang(err) {
		o.Reason = mergeHangReason(t, err)
		return o, nil
	}
	// Ahead by sha is not ahead by work. A commit cherry-picked onto the
	// base keeps its own sha here, so `rev-list --count` still calls the
	// branch ahead; and when the pick was resolved BY HAND the two patches
	// are not identical, so the rebase below cannot drop it by patch-id
	// either. What came out was a strand report word-for-word identical to
	// a real one, over work that was already on the base, re-printed every
	// pass forever (ranger-base-g2xf). Asked before the rebase so it also
	// answers the arms the rebase never reaches — a dirty tree, a checkout
	// that moved — and asked of the tree's HEAD rather than the branch for
	// the same reason landed() is: the branch is not always where the work
	// sits.
	if head, ok := workHead(t); ok {
		if eq := equivalentOnBase(t.Repo, t.Base, head); len(eq) > 0 {
			o.Equivalent, o.Unmeasured = equivNotes(eq), unmeasuredNote(eq, t.Base)
			o.Merged, o.Reason = true, ""
			return o, nil
		}
	}
	// Not a fast-forward: the repo's branch moved while the session worked.
	// Replay the session's commits onto it — in the SESSION's tree, so the
	// operator's checkout is untouched by the risky half.
	//
	// The dirt is the one obstacle here that is a fact about the TREE, and
	// the only one a persona clears without committing anything — so the
	// sentence carries dirtyBlockMark, which is how a later pass recognises
	// its own answer and re-asks it once the tree is clean (landsweep.go's
	// blockStillStands, ranger-base-ejju3).
	if len(o.Dirty) > 0 {
		o.Reason = fmt.Sprintf("%s moved on and %s has uncommitted changes (%s), %s", t.Base, AbbrevHome(t.Path), strings.Join(o.Dirty, " "), dirtyBlockMark)
		return o, nil
	}
	// THE REPLAY CARRIES THE BRANCH, so a tree sitting on work the branch does
	// not name is refused before it runs (ranger-base-wg4z1 for the mechanism,
	// ranger-base-ty6di for who carries it, ranger-base-jrv7p for why this is
	// now a read and not a write). Asked here, after the dirt — which is the
	// one obstacle a persona clears without committing — and before the first
	// `pre` is read, because it is a fact about the tree and the same for
	// every attempt.
	if why := replayDetachRefusal(t); why != "" {
		o.Reason = why
		return o, nil
	}
	// THE TIP THE BRANCH HOLDS NOW, read once before the first attempt. It was
	// ADR 0087 D5's operand as well — the sha a blocked landing reset the
	// branch back to — and it is not any more: the replay runs in a tree the
	// launcher owns and the branch is never moved until main has the commits
	// (ADR 0104 D3/D4), so there is nothing for a block to put back. What is
	// left is the compare below, and it is read once rather than per attempt
	// because it is a fact about where this landing begins.
	//
	// It is taken AFTER the first refreshGeneratedIndex above, which keeps the
	// one landing commit this function may already have made: on this arm that
	// call is almost always a no-op (`reaches` is false — the base moved,
	// which is why we are here), and the exception is a base that moved in the
	// window between it and the fast-forward.
	pre := refSHA(t.Repo, t.Branch)
	// AND IT IS COMPARED WITH THE TIP THE GATES READ, which until
	// ranger-base-stxck nothing asked. Every content gate in this pass read
	// `tip`, and a branch standing anywhere else is a FOREIGN move by the
	// population ranger-base-jkbol names — so replaying it would rebase
	// commits nothing in this pass has read. replayStartRefusal says why that
	// is refused rather than reset.
	//
	// IT IS A PRE-CHECK AND NOT THE BIND, which is ranger-base-ty6di: the
	// compare reads a sha, and `git rebase <base>` named no commit at all — so
	// the commits it replayed were whatever HEAD resolved to AT ITS OWN
	// INVOCATION, and a seat looping `update-ref refs/heads/<branch>` did not
	// have to win a window between two calls to be replayed. What binds is
	// below: the operand is NAMED to git, in a tree whose HEAD no seat can
	// write. This stays because it is the cheap answer — it refuses before a
	// rebase runs at all.
	if why := replayStartRefusal(t, pre, tip); why != "" {
		o.Reason = why
		return o, nil
	}
	preRegen, preCommits := append([]string(nil), o.Regenerated...), o.Commits

	// THE COMMIT THE REPLAY IS HANDED, and the whole of ranger-base-ty6di's
	// fix: a value this pass holds, written into the rebase's argv, rather
	// than a ref the rebase resolves for itself. On the first attempt it is
	// the tip every content gate read; on a later one it is the previous
	// attempt's own replay — the landing tree's own HEAD, which is a value
	// posse read out of a directory no seat can write rather than a ref a
	// seat can move (ADR 0104 D2).
	from := tip

	// THE REPLAY RUNS IN A TREE NO SEAT WRITES (ADR 0104 D1, closing
	// ranger-base-cfg3o). Every step from here to the fast-forward used to run
	// in t.Path — the rebase, the conflict resolution, the generated-index
	// commit, the land check and the base check — and t.Path is the SEAT's.
	// ranger-base-ty6di named the rebase's INPUT to git; its OUTPUT was still
	// learned by asking that tree (`refSHA(t.Path, "HEAD")`), which a walled
	// seat writes on every commit by design (PrepareSessionHead), and so were
	// the bytes both checks judged. There is no value posse already holds for
	// any of those, because the tree IS the only place they exist — so the
	// answer is a tree posse owns, cut for this landing under a state root no
	// seat's wall grants and refused as a `writable:` extra in both mechanisms
	// (launchertree.go, ranger-base-rg6gy).
	//
	// TWO CALLS BACK TO BACK, which is the shape the substrate offers a caller
	// with nothing to do between them: here the run dir and the worktree are
	// one resource — neither is any use without the other and both failures
	// mean the same thing — so they share one sentence naming git's own cause.
	//
	// REMOVED BY EVERY RETURN, including the conflicted and signalled ones.
	// `git worktree remove --force` over a tree part-way through a rebase is
	// the whole of the undo this arm needs: MEASURED 2026-12-27 (linux
	// 7.2.15-1-omarchy, git 2.56.0), a conflicted rebase in a launcher tree
	// removed with exit 0, the tree and its `rebase-merge` state gone with the
	// administrative directory, and the session branch and session tree
	// byte-for-byte untouched. That is why no arm below calls `rebase
	// --abort`: the state it would unwind is in a directory that is about to
	// stop existing.
	landingRoot := landingWorkDir(a)
	lt, done, err := newLauncherRun(t.Repo, landingRoot)
	if err != nil {
		o.Reason = landingTreeRefusal(t, landingRoot, err)
		return o, nil
	}
	defer done()
	if err := lt.add(from); err != nil {
		o.Reason = landingTreeRefusal(t, landingRoot, err)
		return o, nil
	}

	// The rebase and the fast-forward under it are ONE compare-and-swap on
	// the base's ref: the rebase computes a new tip from the base it read,
	// and `merge --ff-only` is the swap, which git refuses unless the base
	// is still exactly where the rebase read it. So a refusal here has two
	// meanings that used to print as one — this branch cannot land, or the
	// swap LOST — and only the second is a retry.
	//
	// It loses often, because the base is the one store in this path the
	// launcher lock does not govern (ADR 0011 §1): the operator commits on
	// main in the shared checkout while the rebase runs. Measured on
	// ranger-base-c02a — rebased onto 523dc33, main took 5ea6b23 forty
	// seconds later, the ff refused, a merge-back-blocked bead was filed at
	// 09:57:11, and the very next pass landed the same untouched branch at
	// 09:57:26. Fifteen seconds, and a bead for a human (ranger-base-59fs).
	//
	// Retried on the MEASURED move and on nothing else: the base's sha is
	// read before the rebase and compared with the one the ff refused over,
	// so a branch that genuinely cannot fast-forward still reports on the
	// first attempt and pays nothing for this loop. Bounded because the
	// launcher lock is held across it and a base that never holds still is
	// a report, not a spin.
	for attempt := 1; ; attempt++ {
		wasAt := refSHA(t.Repo, t.Base)
		// THE RECORD THE SWEEP'S FILTER RESTS ON (ranger-base-c6ohn), written
		// HERE because this is the replay: one line below is the only thing
		// in posse that answers "would this branch land on this base" by
		// running it, and the record has to mean that and nothing weaker.
		// Written from `wasAt` — the sha this attempt is about to read — and
		// on every attempt, because a base that moved between two attempts is
		// two questions and the last one asked is the one that was answered.
		//
		// Written BEFORE the rebase, not after: a replay that crashes the
		// process has still spent a replay, and a record that only lands on
		// the clean paths would let the next pass spend another.
		//
		// Best effort. A config write that fails leaves the next pass probing
		// again, which is what every pass did before this existed — the old
		// behaviour is the failure mode, so it owes nobody a sentence.
		_ = recordProbedBase(t.Repo, t.Branch, wasAt)
		// AS THE LAUNCHER (ranger-base-8cye8). This line rewrites a seat's
		// commits, so it writes their committer — and the launching
		// process's own identity is the operator's, who did not make them.
		// Each replayed commit's AUTHOR is the persona's and stays so;
		// gitAsLauncher has the ruling and the measurement.
		//
		// AND FROM A SHA, NOT FROM WHATEVER HEAD NAMES (ranger-base-ty6di).
		// `git rebase <base>` replays `<base>..HEAD`, resolved inside git at
		// this call — so every compare posse makes above it is a sample of a
		// ref the operand is read from again here, which is the check-then-act
		// shape (CWE-367) against the one population this family is written
		// for: a seat that can write its own refs/heads/<branch> and is alive
		// at landing. `git rebase <base> <from>` is the same replay with the
		// start named: git switches to `from` itself, detached, and replays
		// `<base>..<from>`. MEASURED 2026-12-27 (linux 7.2.15, git 2.56.0),
		// fixture both ways with the branch pointed at a seat's own commit
		// after the gates read: the unnamed form replays that commit and
		// fast-forwards it onto the base; the named form replays the tip the
		// gates read and leaves the seat's commit where it is.
		//
		// AND IN THE LANDING TREE (ADR 0104 D1). It was `t.Path`: the seat's
		// own worktree, where the replay's output lived on a HEAD a walled
		// seat writes by design. Here git switches the LAUNCHER's tree to
		// `from`, detached, and replays onto the base there — so what the
		// replay produced is a commit posse reads out of its own directory,
		// and the session's branch and tree are not touched by this attempt
		// at all.
		if _, err := gitAsLauncher(lt.Path, "rebase", t.Base, from); err != nil {
			// A REPLAY POSSE STOPPED HEARING FROM is not a conflicted one
			// and must not be worded as one (ranger-base-zfza8): the child
			// was signalled part-way through rewriting the session's only
			// copy of its work, and git's exit status is then the signal
			// rather than an answer about the branch. Asked FIRST, above
			// rebaseStopped, because the sequencer directory a killed rebase
			// leaves behind is exactly what rebaseStopped reads as "stopped
			// on a conflict".
			//
			// NO ABORT, and that is ADR 0104 D1 rather than a step dropped:
			// the half-rewritten state is in the LAUNCHER's tree, and the
			// `defer done()` above removes that tree and its rebase state
			// whole — MEASURED, see the comment at the run's creation. An
			// abort would unwind a directory that is about to stop existing,
			// and over a signalled child it would be a second git call into a
			// tree posse has already stopped hearing from. What does NOT run
			// either way is the loop: nothing is retried.
			if IsGitHang(err) {
				o.Reason = rebaseHangReason(t, lt.Path, err)
				return o, nil
			}
			// EVERY non-zero exit used to print as a conflict, and the P1
			// under it told a persona to "fix the conflicts" — over a
			// rebase that never reached a merge at all (ranger-base-5hqa:
			// the box was at 100% disk, and the branch it named replayed
			// onto every main tip in the range cleanly). Ask the rebase
			// state, which only a stopped merge leaves behind, and say what
			// git said either way: git's stderr is the one witness to the
			// real cause and it was being thrown away.
			stopped := rebaseStopped(lt.Path)
			said := gitSaid(err)
			// A STOPPED REPLAY WHOSE ONLY CONFLICT IS A GENERATED FILE IS NOT
			// A CONFLICT A PERSON HAS TO READ (ranger-base-7h8k4). Five
			// branches in one day could not fast-forward because their own
			// docs/notes.d index edit met main's, and every one of them was
			// landed by hand with the same regenerate-then-continue. So that
			// is done here, bounded by the guard that it is the generated file
			// and nothing else; a resolution that cannot be made falls through
			// to the sentence below, exactly as before.
			if stopped && continuePastGeneratedIndex(t, lt.Path) {
				o.Regenerated = addPath(o.Regenerated, notesIndexPath)
			} else {
				// "this attempt changed nothing" and not "the branch is
				// untouched and still holds the work" (ranger-base-m3195).
				// The reason is printed once by the pass, where either
				// reading is true, and then embedded VERBATIM in a merge-back
				// bead that a seat opens some unbounded time later — by which
				// point the branch may have been retired out from under it,
				// and the old wording was a promise about that future rather
				// than a report of what this attempt did.
				//
				// WHAT IT SAYS NOW IS WHERE THE WRECKAGE IS, and that is a
				// fact about the code rather than a hope (ADR 0104 D1/D4):
				// the conflicted replay is in the launcher's own tree, which
				// the deferred removal takes with it, and the session's
				// branch and tree were never written by this attempt. The old
				// sentences said "the rebase was aborted", which named a call
				// this arm no longer makes because it no longer needs one.
				if stopped {
					o.Reason = fmt.Sprintf("%s moved on and replaying %s onto it conflicts — the replay ran in a tree the launcher owns and that tree is discarded, so this attempt changed nothing in %s (git: %s)", t.Base, t.Branch, AbbrevHome(t.Path), said)
				} else {
					o.Reason = fmt.Sprintf("%s moved on and replaying %s onto it failed before any merge — git said: %s — so there are no conflicts to resolve, and the tree the launcher replayed in was discarded", t.Base, t.Branch, said)
				}
				return o, nil
			}
		}
		o.Rebased = true
		// The rebase is the slow half, and the operator can switch branches
		// during it. Ask again rather than trust the answer from before it.
		if why := notOnBase(t); why != "" {
			o.Reason = why
			return o, nil
		}
		// And the replay's own tip is asked the generated-file question again:
		// the conflict resolved above was one REPLAYED COMMIT's, and a later
		// commit that adds a fragment without touching the index leaves the
		// rebased tip stale all the same. This is the site that answers for the
		// tip the fast-forward below actually takes.
		//
		// IN THE LANDING TREE, ON ITS DETACHED HEAD (ADR 0104 D1/D2) — which is
		// what retires the second operand this arm used to need. The
		// reproduction's commit went onto the BRANCH, so the re-read below had
		// two commits it was allowed to be at (the rebase's output, or the
		// reproduction's) and had to be checked against whichever one this pass
		// had made. Here both are the same thing: the commit moves the landing
		// tree's own HEAD, and the one read below takes whatever that HEAD now
		// is. `made` is the fast-forward arm's operand and nothing reads it
		// here.
		regen, _, why := refreshGeneratedIndex(t, lt.Path, "")
		if why != "" {
			o.Reason = why
			return o, nil
		} else if len(regen) > 0 {
			o.Regenerated, o.Commits = addPath(o.Regenerated, regen...), o.Commits+len(regen)
		}
		// THE COMMIT THIS LANDING TAKES, read from the tree the launcher owns
		// (ADR 0104 D2, closing ranger-base-cfg3o). It was `refSHA(t.Repo,
		// t.Branch)` — a read of a ref an unwalled seat can write — and before
		// that, inside replaySwap, a read of `t.Path`'s HEAD, which a WALLED
		// seat writes on every commit by design. Both are gone: the rebase and
		// the reproduction both ran in `lt.Path`, so its HEAD is the replay's
		// output and nothing but the launcher has ever been able to write it.
		//
		// WHAT IS STILL CHECKED, and why it is a check and not a bind: a replay
		// that ran onto `wasAt` leaves a commit that reaches `wasAt` — always,
		// including the case where every commit was dropped and the HEAD is the
		// base itself — so a HEAD that does not is not this rebase's output.
		// Asked BEFORE the land check, which is the expensive call on this path
		// and has nothing to say about a tree standing somewhere this pass did
		// not put it.
		replayed, why := replayedTip(t, lt.Path, wasAt)
		if why != "" {
			o.Reason = why
			return o, nil
		}
		// NOTHING COMPILED THE COMMIT THE REPLAY JUST CREATED, and until ADR
		// 0087 nothing ever had: git refuses textual conflicts only, so a
		// semantic one landed on main silently and every seat's suite went red
		// (ranger-base-qk7w6, the a2327230 incident; landcheck.go's header has
		// the measurement and the whole ratchet). Asked HERE, on the exact
		// commit the fast-forward below will take, after the second notOnBase
		// and the second refreshGeneratedIndex — the last moment at which what
		// is judged and what lands are the same bytes.
		//
		// AND WHAT IT JUDGES IS THE LANDING TREE (ADR 0104 D1/D2). It used to
		// run the repo's check with `cmd.Dir = t.Path`, which is a window of
		// SECONDS during which a seat chooses the bytes its own landing is
		// judged on, and its base check checked `wasAt` out in that same tree.
		// Both run in `lt.Path` now, and the verdict is keyed on the tree id of
		// `replayed` rather than on a read of the branch ref.
		blocked, said, landWarn := landCheckGate(t, lt.Path, replayed, wasAt)
		o.LandCheckWarning = landWarn
		if blocked {
			// Nothing this attempt made is on any ref: the replay and the
			// reproduction are both in the landing tree, which the deferred
			// removal takes. o.Regenerated would otherwise send a reader
			// looking for a commit in a `git log` that never had it.
			o.Regenerated, o.Commits = append([]string(nil), preRegen...), preCommits
			o.Reason = landCheckRefusal(t, said)
			// o.Rebased stays true: the replay DID run, and what the field is
			// read for is the "rebased and fast-forwarded" wording on a
			// landing, which this is not. The Reason says the branch was never
			// moved.
			return o, nil
		}
		_, err := git(t.Repo, "merge", "--ff-only", replayed)
		if err == nil {
			// AND THE SESSION MOVES ONLY NOW (ADR 0104 D3). Main holds exactly
			// the commits every gate in this pass read; the branch and the
			// tree are put on them afterwards, by a compare-and-swap from the
			// sha this pass handed the rebase.
			//
			// WHICH CHANNEL THE SENTENCE TAKES IS A MEASUREMENT AND NOT A
			// CHOICE, and landed() is the one that makes it. Two different
			// things can go wrong here and they owe a reader different things.
			// A tree that would not check the landed tip out is a landing: the
			// base holds every commit the session had, so landed() measures
			// Merged, clears the Reason, and what is left is the ⚠ — a handoff
			// over work that landed is ranger-base-g2xf's false strand report.
			// A branch the swap REFUSED is not: something else put a commit
			// there, the base does not hold it, and landed() measures exactly
			// that — so the sentence stays in Reason, the outcome is Blocked,
			// and a human is asked to read a commit this pass could not
			// attribute. The sentence is the same either way, because what
			// happened is the same; what differs is whether anything of the
			// session's is still unlanded, which only a measurement can say.
			if why := moveSessionOntoLanded(t, replayed, from); why != "" {
				o.Reason = why
				o = landed(o, t)
				if o.Merged {
					o.SessionWarning = why
				}
				return o, nil
			}
			return landed(o, t), nil
		}
		// THE RETRY THIS LOOP MUST NOT MAKE (ranger-base-zfza8). The arm
		// below reads the base's sha and replays again when it MOVED, and a
		// fast-forward posse stopped hearing from is the one failure that
		// moves it: git's ff had every chance to complete between the signal
		// and the wait returning. So the measured move would be this call's
		// OWN effect, read as somebody else's commit, and the answer would
		// be to replay the branch onto a base that already holds it.
		// At-least-once's standard trap, and the standard answer is the
		// one below: stop, and make a human read git.
		if IsGitHang(err) {
			o.Reason = mergeHangReason(t, err)
			return o, nil
		}
		nowAt := refSHA(t.Repo, t.Base)
		if nowAt == wasAt || wasAt == "" || nowAt == "" {
			// The base is where the rebase left it, so the refusal is about
			// this branch and replaying it again would only ask git the same
			// question twice.
			o.Reason = fmt.Sprintf("%s still would not fast-forward after the rebase: %v", t.Base, err)
			return o, nil
		}
		if attempt >= mergeRebaseAttempts {
			// "nothing was landed" and not "%s still holds every commit"
			// (ranger-base-eq3ba, the same reading as the abort arm above):
			// this reason is embedded VERBATIM in a merge-back bead a seat
			// opens some unbounded time later, by which point the branch may
			// have been retired out from under it. What this attempt did is
			// land nothing, and that stays true forever.
			o.Reason = fmt.Sprintf("%s moved again under every one of %d replays (last %s → %s) and never held still long enough for %s to fast-forward onto it — nothing was landed, and the next pass retries",
				t.Base, mergeRebaseAttempts, abbrevSHA(wasAt), abbrevSHA(nowAt), t.Branch)
			return o, nil
		}
		// AND THE NEXT ATTEMPT IS HANDED THIS ONE'S OUTPUT (ranger-base-ty6di),
		// IN THE SAME LANDING TREE (ADR 0104 D4). The base moved, so the work
		// is replayed again — from the commit this attempt made, which
		// `replayed` is: a HEAD posse read out of its own directory. Without
		// this the second attempt's `git rebase <base>` resolved the ref for
		// itself, which is the same unnamed operand one pass further on and
		// the half the compare above the loop cannot answer for. The session's
		// branch has still not moved at this point and will not until one
		// attempt's fast-forward lands, so a loop that runs out of attempts
		// leaves it exactly where the seat did.
		from = replayed
	}
}

// constitutionOnBranch names the constitution-class paths a session branch
// would land, rendered as the pairs the refusal prints. Two returns and not
// one because "nothing in the class" and "git would not say" are different
// answers and only the first is safe to land on: a diff that cannot be read
// is reported as an obstacle, never waved through. The class is read from the
// REPO the branch lands in, so a session worktree of the constitution repo
// gets the promoted set and a session anywhere else gets the settings files.
//
// The three-dot form, so a base that moved on carrying somebody else's
// constitution commit is not this branch's to answer for.
//
// THE TIP IS THE CALLER'S AND IT IS THE BRANCH'S (ranger-base-jkbol). This
// read workHead — the WORKTREE's HEAD first — while what lands is the branch,
// and a tree whose HEAD is off the tip it committed had its diff read over the
// wrong commit: MEASURED, a constitution edit committed on the branch and then
// stepped off with `checkout --detach HEAD~1` diffs to nothing here and lands
// unrefused. The retired tree workHead's second arm existed for is the same
// commit either way — a branch ref is what it fell back to — so nothing this
// gate was written to catch is given up, and MergeSessionWork's own header
// says why the sha is resolved once and threaded.
//
// The neighbouring case, a tree whose HEAD is off its own branch
// (ranger-base-dybv), is not this gate's and never was: notOnBase is about the
// REPO's checkout and answers nothing about the session tree, which is what the
// sentence here used to claim. MergeSessionWork asks it directly, below this
// gate and above every merge.
func constitutionOnBranch(t *SessionTree, tip string) ([]string, string) {
	if tip == "" {
		return nil, ""
	}
	out, err := git(t.Repo, "diff", "--name-only", "-z", "--no-renames", t.Base+"..."+tip)
	if err != nil {
		return nil, fmt.Sprintf("git could not diff %s...%s in %s (%v), so whether %s touches the constitution is unknown — nothing lands on an unread diff (ADR 0015 §2/§3)",
			t.Base, abbrevSHA(tip), AbbrevHome(t.Repo), err, t.Branch)
	}
	var paths []string
	for _, p := range strings.Split(out, "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return ConstitutionTouched(ConstitutionClassIn(t.Repo), paths), ""
}

// alreadyOnBase is the escape both content gates above take before they
// refuse: work already on the base under OTHER shas is not a landing to
// refuse, because there is nothing left to land, and printing a refusal
// every pass over work that is already on main is ranger-base-g2xf's shape
// with a different sentence. true means the outcome has been answered —
// merged, with the equivalence notes on it — and the caller returns.
//
// ONE COPY, not one per gate (ranger-base-ydtaz): the constitution gate had
// it inline and the credential gate beside it needs exactly the same six
// lines, and two spellings of "this is already landed" is two places for one
// of them to stop taking the escape while the other still does — which from
// the outside looks like a gate that refuses some work forever and not like
// a gate missing a clause.
// THE SAME COMMIT THE GATE REFUSED ABOUT (ranger-base-jkbol). It asked
// workHead, which from here is a second opinion about a different tip: a gate
// that refuses over the branch and an escape that forgives over the tree's HEAD
// are two readings of "this is already landed", and the pair is only ever
// consulted together.
func alreadyOnBase(t *SessionTree, tip string, o *MergeOutcome) bool {
	if tip == "" {
		return false
	}
	eq := equivalentOnBase(t.Repo, t.Base, tip)
	if len(eq) == 0 {
		return false
	}
	o.Equivalent, o.Unmeasured = equivNotes(eq), unmeasuredNote(eq, t.Base)
	o.Merged, o.Reason = true, ""
	return true
}

// constitutionLandRefusal is the sentence the sweep prints and the operator
// acts on: the paths, the rule, and the commands that finish the job by hand
// — none of which the launcher will run for them.
//
// `posse promote` is named only when a promoted path is actually in the hit.
// The settings files are in the class in every repo and no promote puts them
// in force, so prescribing one there would send the operator to run a command
// that does nothing about what they just read — the kind of near-right
// instruction that teaches people to skim the refusal.
//
// A SINGLE-TREE home is the same near-right instruction one step further in
// (ranger-base-17cmp): the hit really is a promoted path, and `posse promote`
// still cannot run, because promote refuses a source and a home that are the
// same tree. Here the hint REPLACES the promote step rather than following
// it, which is where this site parts company with the four launch-verify
// sentences ranger-base-qnn6j fixed by appending. Those offer promote as a
// remedy in prose, and a second sentence beside it costs a reader nothing.
// This one is a RECIPE — read the diff, then fast-forward, then N — and a
// recipe whose last step refuses is the defect, not a sentence short of it.
// Both shapes come out runnable end to end: a promoted home is still sent to
// `posse promote` (SingleTreeRefresh answers "" for it and cannot replace
// anything), and a single-tree home is never told to promote and never told
// to remove a manifest that a promote could still re-stamp.
//
// It reports what the launcher DID — landed nothing, changed nothing — and
// never that the branch still holds every commit (ranger-base-eq3ba). This
// sentence is o.Reason, and noteMergeBlocked embeds o.Reason verbatim in a
// merge-back bead read some unbounded time later; "%s still holds every
// commit" was that bead's ranger-base-m3195 promise in one more spelling, on
// an arm that close did not edit. The branch is still named — the `log -p`
// and the `merge --ff-only` need it — but as the thing to act on, not as a
// thing asserted to exist.
func constitutionLandRefusal(a *App, t *SessionTree, hit []string) string {
	promoted := false
	for _, h := range hit {
		if strings.HasPrefix(h, ConstitutionSourceDir+"/") {
			promoted = true
			break
		}
	}
	then := ""
	if promoted {
		then = ", then `posse promote`"
		// The manifest is read for its `seeded` mark and nothing else — not
		// VerifyPromoted, which would hash the whole promoted set to answer a
		// question the mark already answers. An unreadable manifest reads as
		// not-seeded, the same answer SingleTreeRefreshFor gives that arm:
		// posse cannot say what shape a home is from a file it cannot parse,
		// and the shape it does not know is the one it must not prescribe for.
		m, _ := ReadPromoteManifest(a.PromoteManifestPath())
		if hint := a.SingleTreeRefresh(m != nil && m.Seeded); hint != "" {
			then = " — " + hint
		}
	}
	return fmt.Sprintf("it touches the constitution — %s — and ADR 0015 §2/§3 makes putting that in force the operator's act, not a fast-forward the launcher does unattended. Nothing was landed and nothing here was changed. To land it: `git -C %s log -p %s...%s` to read it, then `git -C %s merge --ff-only %s`%s",
		strings.Join(hit, ", "),
		AbbrevHome(t.Repo), t.Base, t.Branch,
		AbbrevHome(t.Repo), t.Branch, then)
}

// credentialDiffRefusal is the credential gate's other sentence: git would
// not produce the diff, so what the branch adds was never read. Nothing lands
// on an unread diff — constitutionOnBranch's rule one gate up, and the
// credential class is the last one to make an exception for.
//
// The BRANCH is named and not the tip's sha, which is where this parts
// company with the constitution gate's wording: this sentence is reached when
// git refused the diff, so a sha read beside it is a sha nothing confirmed,
// and the recipe in the sibling sentence acts on `base..branch` anyway.
func credentialDiffRefusal(t *SessionTree, err error) string {
	return fmt.Sprintf("git could not read the commits of %s..%s in %s (%v) — what %s adds was never read, and nothing lands on an unread diff (ranger-base-ydtaz)",
		t.Base, t.Branch, AbbrevHome(t.Repo), err, t.Branch)
}

// credentialLandRefusal is the sentence a landing refused for a credential
// shape embeds in its merge-back bead (ranger-base-ydtaz; credentialland.go
// has the gate, the reuse and the measurements). Produced HERE, like every
// other merge refusal in this package, because mergereasonfloor_qa_test.go
// derives the class of refusals by parsing this one file and fails closed on
// a sentence written anywhere else.
//
// IT NAMES THE SHAPE AND NEVER THE BYTES. This string is embedded verbatim
// in a bead by noteMergeBlocked and printed by every pass until the branch
// moves, and the bytes it is about are suspected of being a credential — a
// refusal that quoted them would have published the thing it refused into a
// terminal, a log, the launcher's output and the bead graph. The shape's
// description, the file and the line are what an operator opens; there is no
// length and no digest beside them, because every further field is a
// derivative of the value travelling the same route to save a reader one
// `log -p`.
//
// AND IT PRESCRIBES BOTH REMEDIES, which is the one place this parts company
// with constitutionLandRefusal's single recipe. The launcher cannot tell a
// planted fixture from a live credential — 3 of main's last 600 commits are
// the first kind (credentialland.go) and the incident was the second — and
// the two answers are opposite: rotate it and rewrite the branch so no
// commit carries it, or read it, decide it is a fixture, and fast-forward by
// hand. A recipe that offered only one of those would be wrong half the time
// it is read.
//
// REWRITE, AND NEVER "TAKE IT OUT" (ranger-base-b2hcd). The first branch
// used to read "take it out of <branch> and let the next pass land it", and
// a seat that did exactly that — a new commit removing the line, which is
// what AGENTS.md's "correct a bad commit with a NEW one" asks for anywhere
// else — still had the line in the commit it came in on, which the
// fast-forward lands and `log -p` on the base reads. The gate reads every
// commit now, so that route is refused rather than landed; the sentence
// says so out loud, because a refusal whose remedy is refused again is a
// loop that teaches nothing. The COMMIT is named for the same reason: the
// file and line are that commit's, and the branch tip may no longer have
// them.
//
// It reports what this attempt DID — landed nothing, changed nothing — and
// never that the branch still holds every commit (ranger-base-m3195/eq3ba):
// the sentence is read out of a bead some unbounded time later, by which
// point the branch may have been retired out from under it.
func credentialLandRefusal(t *SessionTree, what, file string, line int, commit string) string {
	return fmt.Sprintf("commit %s adds %s %s, and a fast-forward puts every commit of %s on %s, not only its tip — from where the next push puts it beyond recall, because rotation is the only fix for a credential that has left this box (ranger-base-ydtaz). Nothing was landed and nothing here was changed; the shape is named above and the bytes deliberately are not. To finish it: `git -C %s log -p %s..%s` to read the line, then EITHER — if it is a credential — rotate it and rewrite %s so that no commit on it carries the line (a later commit that deletes it leaves it in %s, and every commit is read: ranger-base-b2hcd), OR — if it is a planted fixture and not a credential — `git -C %s merge --ff-only %s`",
		short(commit), what, credentialAt(file, line),
		t.Branch, t.Base,
		AbbrevHome(t.Repo), t.Base, t.Branch,
		t.Branch, short(commit),
		AbbrevHome(t.Repo), t.Branch)
}

// beadlessLogRefusal is the bead gate's other sentence: git would not
// enumerate the range, so which beads the branch's commits name was never
// read. Nothing lands on an unread range — constitutionOnBranch's rule three
// gates up, and this gate is the one that catches the commit no content
// check can describe.
//
// The BRANCH is named and not the tip's sha, credentialDiffRefusal's choice
// and for its reason: this sentence is reached when git refused the read, so
// a sha beside it is a sha nothing confirmed, and the recipe in the sibling
// sentence acts on `base..branch` anyway.
func beadlessLogRefusal(t *SessionTree, err error) string {
	return fmt.Sprintf("git could not list %s..%s in %s (%v) — which bead %s's commits name was never read, and nothing lands on an unread range (ranger-base-xvwfh)",
		t.Base, t.Branch, AbbrevHome(t.Repo), err, t.Branch)
}

// beadlessLandRefusal is the sentence a landing refused for a commit naming
// no bead embeds in its merge-back bead (ranger-base-xvwfh; beadland.go has
// the gate, the record it reads and the measurements). Produced HERE, like
// every other merge refusal in this package, because
// mergereasonfloor_qa_test.go derives the class of refusals by parsing this
// one file and fails closed on a sentence written anywhere else.
//
// IT NAMES THE SHA AND NEVER THE SUBJECT, which is credentialLandRefusal's
// rule carried to a gate whose subject is not itself a credential. This
// string is embedded verbatim in a bead by noteMergeBlocked and printed by
// every pass until the branch moves, and a commit that cited no bead is a
// commit nothing has vetted — its subject may be the very line the gate
// above refuses to echo, which is precisely what 869413b5's was. The sha is
// what `git log -p` opens and it cannot carry a value. The count is beside
// it because one stray commit and a branch of twenty are different readings
// and the operator acts on them differently.
//
// AND IT PRESCRIBES BOTH REMEDIES, credentialLandRefusal's split for the
// same reason one class over: the launcher cannot tell a commit that belongs
// to another repository's work from a seat that simply forgot the id in its
// message, and the two answers are opposite — take the commit out of the
// branch, or re-message it and land. A recipe offering one of them would be
// wrong half the time it is read. `--ff-only` is the hand landing for the
// second, because a message is not worth a rewrite of a branch somebody may
// still be sitting in.
//
// It reports what this attempt DID — landed nothing, changed nothing — and
// never that the branch still holds every commit (ranger-base-m3195/eq3ba):
// the sentence is read out of a bead some unbounded time later, by which
// point the branch may have been retired out from under it.
func beadlessLandRefusal(t *SessionTree, sha string, n int) string {
	return fmt.Sprintf("%s — a fast-forward would put work on %s that nothing in the graph accounts for, which is how a seat working another repo landed a stray commit here (ranger-base-xvwfh). Nothing was landed and nothing here was changed; the sha is named above and the subject deliberately is not. To finish it: `git -C %s log -p %s..%s` to read it, then EITHER take the commit out of %s and let the next pass land it, OR — if it belongs here and only its message is short — `git -C %s merge --ff-only %s`",
		beadlessWhat(sha, n),
		t.Base,
		AbbrevHome(t.Repo), t.Base, t.Branch,
		t.Branch,
		AbbrevHome(t.Repo), t.Branch)
}

// landCheckRefusal is the sentence a landing refused by the repo's own check
// embeds in its merge-back bead (ADR 0087, landcheck.go has the whole
// ratchet). Produced HERE, like every other merge refusal in this package,
// because mergereasonfloor_qa_test.go derives the class of refusals by
// parsing this one file and fails closed on a sentence written anywhere else
// — the mechanism lives in its own file and the wording lives with its
// siblings, which is the split refreshGeneratedIndex already uses.
//
// It reports what this attempt DID — judged the replay, reset it, landed
// nothing, changed nothing — and never that the branch still holds the work
// (ranger-base-m3195/eq3ba): the sentence is read out of a bead some
// unbounded time later, by which point the branch may have been retired out
// from under it.
//
// AND IT NAMES BOTH SIDES, which is the part that makes it actionable. "The
// check fails" sends a seat to look at a tree that passed its own suite; "the
// check fails on the replay and passes on the base" says the two sides
// disagree and that this branch is the side that has to move. The recipe is
// the rebase the seat would have run anyway, so the work is the same work it
// would have been had the base moved before the seat committed.
//
// "THE BRANCH WAS NEVER MOVED" AND NOT "THE REPLAY WAS RESET" (ADR 0104 D4).
// The old sentence named an undo — `reset --hard` back to the pre-replay tip —
// which was the honest word for it when the replay rewrote the session branch
// and a block had to put it back. The replay runs in a worktree the launcher
// owns now, so there is nothing to reset and nothing that can fail to: the
// branch is at the commit the seat left it at because no line in this arm has
// written it. A reader of this sentence is about to rebase by hand, and
// "reset" tells them their branch has been moved once already.
func landCheckRefusal(t *SessionTree, said string) string {
	return fmt.Sprintf("%s moved on and replaying %s onto it fails %s, which %s itself passes — landing it would turn a green %s red (ADR 0087), so the replay was discarded; the branch was never moved and this attempt landed nothing and changed nothing. %s said: %s. To finish it by hand: `git -C %s rebase %s`, make the check pass, commit, and `posse worktrees --land`",
		t.Base, t.Branch, landCheckScript, t.Base, t.Base, landCheckScript, said, AbbrevHome(t.Path), t.Base)
}

// rebaseStopped answers whether a failed `git rebase` STOPPED — the merge
// waiting for a hand resolution — rather than failing outright. The merge
// backend (git's default since 2.26) leaves rebase-merge/ behind while it
// waits and the apply backend leaves rebase-apply/; a rebase that never got
// that far — a full disk, a pre-rebase hook, a lock, an unresolvable base —
// leaves neither. Asked BEFORE `rebase --abort`, which is what removes the
// directory, and asked of git rather than derived from .git, because a
// linked worktree keeps its rebase state under the common dir's worktrees/
// subtree and only git knows where (the same reason the hook probe asks for
// --git-path rather than joining one).
func rebaseStopped(dir string) bool {
	for _, name := range []string{"rebase-merge", "rebase-apply"} {
		p, err := git(dir, "rev-parse", "--git-path", name)
		if err != nil || p == "" {
			continue
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		if _, err := os.Stat(p); err == nil {
			return true
		}
	}
	return false
}

// gitSaid renders git's own complaint for a bead a person reads: one line,
// without the hint block git writes for a human sitting at a terminal, and
// bounded — a description is a handoff, not a transcript.
//
// Split on newline, flattened with oneLine (ranger-base-bq2jl): git writes
// its PROGRESS with a carriage return and no newline, so a split on "\n"
// alone leaves "Rebasing (1/1)\rerror: could not apply …" inside a single
// line — and this string is embedded verbatim in a P1 body, where a terminal
// reads the CR as an instruction to rewrite the line over itself. oneLine is
// the house answer to exactly that and the fallback below already used it;
// now both arms agree.
func gitSaid(err error) string {
	var keep []string
	for _, ln := range strings.Split(err.Error(), "\n") {
		ln = strings.TrimSpace(oneLine(ln))
		if ln == "" || strings.HasPrefix(ln, "hint:") {
			continue
		}
		keep = append(keep, ln)
	}
	said := strings.Join(keep, "; ")
	if said == "" {
		said = strings.TrimSpace(oneLine(err.Error()))
	}
	const most = 400
	if r := []rune(said); len(r) > most {
		said = strings.TrimSpace(string(r[:most])) + "…"
	}
	return said
}

// ─── what a blown git deadline gets said about it (ranger-base-zfza8) ────────
//
// A landing mutation posse stopped hearing from is a THIRD outcome, and the
// two this function already had could not carry it: "merged" claims an
// effect nobody read, and the ordinary refusal wording ("the rebase was
// aborted, so this attempt changed nothing") is a promise about a tree whose
// state is exactly what is unknown. So both sentences below re-read git —
// which is the cheap half, and the half the review asked for by name — and
// then say what they found WITHOUT deciding for the reader.
//
// They are Reason strings and not errors, deliberately: MergeOutcome.Blocked
// is "the merge was attempted, answered, and the answer was no", and a
// signalled child is an answer of that class. Returning an error instead
// would print one line on the pass and file nothing, and this is the outcome
// that most needs a human to go and look.

// baseHoldsBranch is the re-read: does the repo's base now contain every
// commit on the session branch? Tri-state, because the third answer is the
// point — "could not ask" is not "no", and a sentence that flattened the two
// would be guessing on behalf of the person it is written for.
//
// Counted rather than asked with `merge-base --is-ancestor`, whose answer is
// an EXIT STATUS: git() renders every non-zero exit as the same Die, so
// "not an ancestor" (1) and "no such rev" (128) would arrive here
// indistinguishable, and only the first is an answer.
func baseHoldsBranch(t *SessionTree) (held, known bool) {
	n, err := git(t.Repo, "rev-list", "--count", t.Base+".."+t.Branch)
	if err != nil {
		return false, false
	}
	c, err := strconv.Atoi(n)
	if err != nil {
		return false, false
	}
	return c == 0, true
}

// mergeHangReason words a fast-forward that was signalled with no answer.
func mergeHangReason(t *SessionTree, hang error) string {
	found := fmt.Sprintf("git would not say afterwards whether %s holds it", t.Base)
	if held, known := baseHoldsBranch(t); known && held {
		found = fmt.Sprintf("%s DOES now hold every commit on %s, so the fast-forward took effect — but the checkout may still be part-way through updating its index and working tree", t.Base, t.Branch)
	} else if known {
		found = fmt.Sprintf("%s does not hold %s, so the fast-forward did not take effect", t.Base, t.Branch)
	}
	return fmt.Sprintf("the fast-forward of %s onto %s in %s was signalled with no answer (%s); re-read afterwards, %s — nothing was retried, because retrying a merge that may already have moved the base is how one landing becomes two",
		t.Branch, t.Base, AbbrevHome(t.Repo), gitSaid(hang), found)
}

// rebaseHangReason words a replay that was signalled with no answer, and what
// became of the half-rewritten state it was signalled in the middle of.
//
// NOBODY HAS TO ABORT ANYTHING ANY MORE, and that is what this sentence
// stopped saying (ADR 0104 D1). The replay runs in a worktree the LAUNCHER
// cut for this landing, so a stranded rebase is stranded in a directory the
// arm removes on its way out — MEASURED 2026-12-27 (linux 7.2.15-1-omarchy,
// git 2.56.0): `git worktree remove --force` over a tree part-way through a
// conflicted rebase exits 0 and takes the tree, its `rebase-merge` state and
// its administrative directory with it, leaving the session branch and the
// session tree byte-for-byte untouched. The old sentence told a persona their
// own tree was "STILL part-way through a rebase and needs `git rebase --abort`
// by hand", which was true when the replay ran there and is now the one thing
// a reader must not be sent to do: the session tree was never rebased.
//
// WHAT IT STILL ASKS, and not a word more: whether the landing tree was left
// mid-rebase, which says whether the signal landed inside git's own
// transaction or after it. Either way the tree is discarded and nothing is
// retried. The sentence is embedded verbatim in a bead somebody opens much
// later, so it promises nothing about a branch it did not touch.
func rebaseHangReason(t *SessionTree, tree string, hang error) string {
	found := "it had already finished or never started one"
	if rebaseStopped(tree) {
		found = "it was part-way through the replay"
	}
	return fmt.Sprintf("replaying %s onto %s was signalled with no answer (%s) — this is not a conflict, and git's status over a killed replay is the signal rather than an answer about the branch. The replay ran in a worktree the launcher owns and %s; that tree is discarded, so %s and %s are exactly as the seat left them. Nothing was retried",
		t.Branch, t.Base, gitSaid(hang), found, t.Branch, AbbrevHome(t.Path))
}

// mergeRebaseAttempts bounds the replay loop in MergeSessionWork. It is a
// bound and not a budget: every attempt past the first is evidence that the
// base moved under the last one, so the only thing a bigger number buys is a
// longer hold on the launcher lock while a busy base keeps winning. Three
// covers the fleet's measured cadence — main in posse moves every few
// minutes, and the rebase itself is seconds.
const mergeRebaseAttempts = 3

// refSHA is where a ref points right now, "" when it does not resolve. The
// whole reason it exists is to be asked TWICE around a slow operation, so
// that "the fast-forward refused" can be told apart from "the base moved out
// from under it" instead of the two sharing one sentence.
func refSHA(repo, ref string) string {
	sha, err := git(repo, "rev-parse", "--verify", "--quiet", ref)
	if err != nil {
		return ""
	}
	return sha
}

// landed is the ONE place this file is allowed to say a merge happened, and
// it says it from a measurement: the base either reaches the commit the
// session's work is on, or it does not.
//
// Why it exists (ranger-base-dybv). Merged used to be INFERRED — from `git
// merge`'s exit status on the happy path, and from a guess on two others: a
// branch that does not exist was read as "nothing was ever committed", and a
// branch with nothing ahead of the base was read as "nothing to land".
// Neither holds when the persona's commits are in the TREE and not on the
// branch — a detached worktree HEAD, or a branch retired out from under a
// live tree — and both returned Merged with an empty Reason. That is a close
// reporting success over work that is in no tree anyone will ever check out,
// measured twice in the field (rangerhq-81y0/eb03495, rangerhq-vojc/6217c9f)
// and, because a false Merged is what lets `posse kill` go on to retire the
// tree, the same read that would DESTROY it.
//
// The question is asked of the tree's HEAD as it is NOW, never of a sha
// captured on the way in: a rebase legitimately rewrites the work, so the
// pre-rebase sha is on nothing afterwards while the tree's HEAD is on the
// base, and only the second is the fact anyone cares about.
func landed(o MergeOutcome, t *SessionTree) MergeOutcome {
	head, ok := workHead(t)
	if !ok {
		// No tree and no branch: there is no commit left for this session to
		// strand and none for anything here to lose. (A `posse kill --force`
		// can reach this having thrown work away — that is the operator's
		// documented override, and it is loud where it is taken.)
		o.Merged, o.Reason = true, ""
		o.Prior = priorLanding(o, t)
		return o
	}
	if reaches(t.Repo, t.Base, head) {
		o.Merged, o.Reason = true, ""
		o.Prior, o.PriorTip = priorLanding(o, t), head
		return o
	}
	// Ahead by sha is not ahead by work HERE TOO (ranger-base-d8o6). The two
	// sentences below are about work that would be LOST, and neither is true
	// of work the base already holds under another sha: a tree whose commits
	// were picked onto the base keeps its own shas, so `reaches` says no over
	// a branch there is nothing left to land from. MergeSessionWork asks
	// equivalentOnBase of this same tip twice before it rebases — this is the
	// path that runs INSTEAD of those, when the branch itself never moved
	// (o.Commits == 0) or is already gone, and it was the one surface still
	// answering by ancestry alone. Measured: a detached tree whose work was
	// cherry-picked onto main was reported "unreferenced and a retire would
	// lose it" while the listing beside it said "nothing unlanded (… as an
	// equivalent patch on main)" — d8o6's disagreement with the sides
	// swapped, found by the pin that asserts the two agree.
	//
	// `len(eq) > 0` and not measuredOnBase, the same threshold the two
	// sites above use: this decides what to REPORT, and reporting an
	// equivalence with its evidence named (Unmeasured, EquivalentNote) is
	// what those print. What may DESTROY on the strength of it is
	// RemoveSessionTree, which asks the stricter question for itself
	// (ranger-base-as19, ranger-base-x8jp) and still refuses here.
	if eq := equivalentOnBase(t.Repo, t.Base, head); len(eq) > 0 {
		o.Equivalent, o.Unmeasured = equivNotes(eq), unmeasuredNote(eq, t.Base)
		o.Merged, o.Reason = true, ""
		return o
	}
	o.Merged = false
	// Report the honest count: the branch's own is 0 in exactly the case
	// this guard exists for, and "0 commit(s) did NOT reach main" reads as
	// nothing being wrong.
	if n, err := git(t.Repo, "rev-list", "--count", t.Base+".."+head); err == nil {
		if c, cerr := strconv.Atoi(n); cerr == nil && c > o.Commits {
			o.Commits = c
		}
	}
	if o.Reason != "" {
		return o
	}
	if branchExists(t.Repo, t.Branch) && !reaches(t.Repo, t.Branch, head) {
		o.Reason = fmt.Sprintf("%s in %s is on neither %s nor %s — the tree's HEAD is off its own branch, so no merge here can reach it; `%s` puts the work back on the branch and the next pass lands it",
			abbrevSHA(head), AbbrevHome(t.Path), t.Base, t.Branch, offBranchCure(t))
		return o
	}
	o.Reason = fmt.Sprintf("%s in %s is not on %s and no branch here reaches it — the work is unreferenced and a retire would lose it; `%s` names it again",
		abbrevSHA(head), AbbrevHome(t.Path), t.Base, offBranchCure(t))
	return o
}

// offBranchCure is the one command the four surfaces here prescribe for a
// session tree whose own HEAD is off its branch — landed()'s two refusals,
// RemoveSessionTree's and the listing's — written once so they cannot drift
// apart, and so that what is prescribed is what actually works.
//
// IT RE-ATTACHES, AND THAT IS THE WHOLE OF ranger-base-wg4z1. Every one of
// those surfaces used to say `git branch -f <branch> HEAD`, which moves the
// BRANCH and leaves HEAD detached — so it satisfies the off-branch test for
// exactly one pass and then the next pass's replay strands its own output
// (replayDetachRefusal's header has the mechanism and the measurement).
// `checkout -B` does both halves: the ref move `branch -f` did, and the attach
// that let the replay behind it carry the branch. The replay carries the branch
// for itself now (ranger-base-ty6di names the start and ADR 0104 D3 moves the
// ref, in moveSessionOntoLanded), so the ref move alone would do — this stays
// the one prescription because it is also what the off-branch test asks for,
// and a cure that satisfies that test for exactly one pass is what this bead
// was filed about. MEASURED 2026-11-14 on this box, git 2.56.0, the same
// fixture both ways: after `branch -f` the rebase says
// "Successfully rebased and updated detached HEAD", the branch is still at the
// pre-rebase commit and the fast-forward refuses; after `checkout -B` it says
// "updated refs/heads/posse/s1" and the fast-forward lands.
//
// EXCEPT WHERE POSSE DETACHED THE TREE ON PURPOSE. A container-tier session
// works detached because that is what lets its git grant name no ref at all
// (PrepareSessionHead, ranger-base-t4f1), and prescribing an attach to the
// operator of a tree whose session may still be inside that cage would take
// its ability to commit. There the ref move IS the whole cure — it is the one
// posse runs itself (spliceDetachedWork) — and the attach the replay needs is
// the launcher's own, taken under the launcher lock after the bead is closed.
func offBranchCure(t *SessionTree) string {
	if launchedDetached(t.Repo, t.Branch) {
		return fmt.Sprintf("git -C %s branch -f %s HEAD", AbbrevHome(t.Path), t.Branch)
	}
	return fmt.Sprintf("git -C %s checkout -B %s HEAD", AbbrevHome(t.Path), t.Branch)
}

// priorLanding answers PriorLanding's question for an outcome that merged
// NOTHING, and PriorUnasked for every other one — so landed() may set it on
// every arm it returns Merged from, and the sentence that reads it
// (mergeBack, dispatch.go) stays the only place that words any of them.
//
// It is asked of the branch's HISTORY and never of the tip the caller also
// records: whether a commit of this session's ever existed is not a fact
// about where the branch points now, which is the whole of why ancestry
// could not answer it.
func priorLanding(o MergeOutcome, t *SessionTree) PriorLanding {
	if !o.Merged || o.Commits != 0 {
		return PriorUnasked
	}
	moved, known := branchEverMoved(t.Repo, t.Branch)
	switch {
	case !known:
		return PriorUnread
	case moved:
		return PriorLanded
	default:
		return PriorNoCommit
	}
}

// branchEverMoved is whether a branch has moved since it was created, read
// off its own reflog, and whether the reflog answered at all.
//
// EVERY ENTRY PAST THE CREATION IS A MOVEMENT, which is what makes this a
// count and not a parse: a reflog entry is written per ref UPDATE, so a
// branch with one entry has only ever been created and a branch with two has
// been moved once, whatever moved it (a commit in the worktree, the splice's
// `branch -f`, a replay). MEASURED 2026-10-09 (macOS 26.4.1 / darwin 25.4.0,
// git 2.50.1), `worktree add -b` then one commit then `merge --ff-only`: one
// entry `branch: Created from main` before, two after (`commit: work` above),
// and both still there with `rev-list --count main..posse/s` at 0 — which is
// the settle this bead is about.
//
// The message is read on the single-entry case alone, and only to tell a
// creation from an update that EXPIRED down to one: git keeps the newest
// entries, so a lone `commit:` is a branch whose creation entry is gone, not
// a branch that was never moved. Every spelling that creates a branch —
// `branch`, `checkout -b`, `switch -c`, `worktree add -b` — writes
// "branch: Created from <start>" (MEASURED, same environment).
//
// Unreadable is its own answer and never "never moved": a branch that is gone
// (exit 128, MEASURED), a reflog switched off, and `reflog expire
// --expire=all` (exit 0 with no output, MEASURED) all come back false, false,
// and PriorUnread says so in words rather than claiming the close committed
// nothing.
func branchEverMoved(repo, branch string) (moved, known bool) {
	out, err := git(repo, "reflog", "show", "--format=%gs", "refs/heads/"+branch)
	if err != nil {
		return false, false
	}
	var entries []string
	for _, ln := range strings.Split(out, "\n") {
		if strings.TrimSpace(ln) != "" {
			entries = append(entries, ln)
		}
	}
	switch len(entries) {
	case 0:
		return false, false
	case 1:
		return !strings.HasPrefix(entries[0], "branch: Created from"), true
	default:
		return true, true
	}
}

// workHead is the commit this session's work is ON, asked in the order the
// answer survives: the WORKTREE's HEAD first — that is where a persona's
// commit lands whatever branch, or no branch, is checked out there — then
// the branch, for a tree that has already been retired. ("", false) is a
// session with neither, which is nothing left to land.
func workHead(t *SessionTree) (string, bool) {
	if sha, err := git(t.Path, "rev-parse", "HEAD"); err == nil && sha != "" {
		return sha, true
	}
	if sha, err := git(t.Repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+t.Branch); err == nil && sha != "" {
		return sha, true
	}
	return "", false
}

// ─── pinning a blocked branch's work (ranger-base-m3195) ────────────────────

// blockedPinPrefix is the namespace posse pins a BLOCKED branch's work
// under. A merge-back block is a bead that outlives the reading it was
// filed from: the tree it names is retired the moment its merge is no
// longer refused, and every one of RemoveSessionTree's refusals hands the
// operator `git -C … worktree remove … && git -C … branch -D …` to run by
// hand — so the branch can go between the filing and the dispatch and
// nothing in posse is watching when it does.
//
// MEASURED, twice. ranger-base-g7br6's branch was gone at dispatch and its
// only commit survived as an unreachable object — no ref, no reflog, alive
// only because nothing on this box runs `gc --prune` on a schedule.
// ranger-base-nr3eq's went the same way, and its bead was still telling a
// seat the branch "is untouched and still holds every commit".
//
// A ref is the fix rather than a re-check at dispatch, because a re-check
// only narrows the window — the branch can be deleted between the check and
// the seat's first command — where a ref posse owns closes it: `gc` never
// prunes what a ref reaches, and `branch -D` cannot take work a second ref
// names. refs/posse/ and not refs/heads/: this is not a branch, nothing
// should check it out, and `git branch -a` must not grow a row per block.
const blockedPinPrefix = "refs/posse/merge-blocked/"

// blockedPinRef is where THIS branch's work is pinned. The branch name is
// the key and it needs no escaping: it is already a ref path (refs/heads/ +
// branch), so anything git accepted there it accepts here, and the D/F
// conflict a nested name could cause is one refs/heads/ would have had
// first.
func blockedPinRef(branch string) string { return blockedPinPrefix + branch }

// retiredTipPrefix is the namespace posse keeps a RETIRED tree's tip under,
// keyed the way the pin above is and for one reason more (ADR 0058's
// 2026-09-06 amendment, ranger-base-qz3cr).
//
// The class it exists for is the one D4 used to leave to a human: a tree
// whose commits the base accounts for only by git's `-x` trailer or by an
// identity match on a replay. Neither is a measurement of what the landing
// kept — MEASURED 2026-09-06 over the 14 such trees standing here, 16 of
// their 22 paired commits differ in bytes from the commit that landed them,
// and every trailer was typed by a persona replaying by hand, because
// MergeSessionWork writes none — so the pairing is a decision and a decision
// never licences a delete. That sentence stands. What it does not settle is
// where the bytes go: the 14 trees had stood up to nine days with seven
// unrun hand recipes filed against them, and a decayed do-not-land verdict
// re-files a P1 every time its dedupe window closes.
//
// So the tip is written HERE first and the licence is the ref, not anybody's
// word: `gc` never prunes what a ref reaches and `branch -D` cannot take
// work a second ref names, so after this write the branch is provably the
// last copy of nothing and heldByTip says so. refs/posse/ and not
// refs/heads/ for blockedPinPrefix's reasons, unchanged: nothing should
// check it out and `git branch -a` must not grow a row per retire.
//
// NOTHING PRUNES IT, and that is the whole cost of the record: one
// packed-refs line per retired tree and no objects added (they are already
// in the store). `git for-each-ref refs/posse/retired --sort=committerdate`
// is the operator's index and `git update-ref -d` their prune.
//
// POSSE READS IT TOO NOW, and this paragraph used to say it never did. Since
// ranger-base-yc3i3
// parkedwork.go enumerates these refs every pass to find work
// the push gate held — a commit this prefix is the last copy of, whose bead
// is closed and says nothing about it. That reader never writes a ref and
// never prunes one; it writes a comment on the bead.
const retiredTipPrefix = "refs/posse/retired/"

// retiredTipRef is where THIS branch's tip is kept when its tree is retired.
// blockedPinRef's note on escaping applies unchanged: the branch name is
// already a ref path, so anything refs/heads/ accepted this accepts too.
func retiredTipRef(branch string) string { return retiredTipPrefix + branch }

// keepRetiredTip writes the branch's tip under retiredTipRef and reads it
// back, which is the whole of what makes the removal after it safe. "" is
// written and verified; anything else is the refusal, and a refusal here
// means NOTHING is removed (ADR 0058's amendment, point 3).
//
// THE ORDER IS THE POINT. The ref goes down before `worktree remove`, not
// after, because a retire that removed first and then failed to write would
// have taken the only copy of exactly the commits this class is defined by.
// Read back with rev-parse rather than trusting update-ref's exit status:
// the claim being made is "a ref now reaches this sha", and the only
// instrument for that is asking git what the ref resolves to.
//
// An existing ref at ANOTHER sha keeps the tree and names both. That is a
// reopened bead relaunched into the same seat name and retired twice, and
// overwriting would lose the first tip — the remedy is the operator's
// `update-ref -d`, so the sentence hands them it.
func keepRetiredTip(t *SessionTree) string {
	ref := retiredTipRef(t.Branch)
	sha, err := git(t.Repo, "rev-parse", "--verify", "--quiet", "refs/heads/"+t.Branch)
	if err != nil || sha == "" {
		return fmt.Sprintf("%s's tip cannot be read, so there is nothing to keep at %s and nothing is removed", t.Branch, ref)
	}
	if have, err := git(t.Repo, "rev-parse", "--verify", "--quiet", ref); err == nil && have != "" && have != sha {
		return fmt.Sprintf("%s already holds %s and %s is at %s — nothing is removed, and `git -C %s update-ref -d %s` decides which tip is kept",
			ref, abbrevSHA(have), t.Branch, abbrevSHA(sha), AbbrevHome(t.Repo), ref)
	}
	if _, err := git(t.Repo, "update-ref", ref, sha); err != nil {
		return fmt.Sprintf("%s could not be written (%s), so nothing here is kept and nothing is removed", ref, gitSaid(err))
	}
	if back, err := git(t.Repo, "rev-parse", "--verify", "--quiet", ref); err != nil || back != sha {
		return fmt.Sprintf("%s did not read back at %s after it was written, so nothing is removed", ref, abbrevSHA(sha))
	}
	return ""
}

// pinBlockedWork makes a blocked branch's work reachable from a ref posse
// owns, and returns the sha it pinned and the ref it pinned it under. The
// sha comes back even when the pin does not, because a sha in the bead is
// still a handle a human can use today — it is only tomorrow it may be gone.
// ("", "") is a session with no head at all, which is nothing to pin.
//
// Best effort, on noteMergeBlocked's rule: a repo that will not take the ref
// must not cost a blocked merge the bead that says where its code is.
func pinBlockedWork(t *SessionTree) (sha, ref string) {
	sha, ok := workHead(t)
	if !ok {
		return "", ""
	}
	ref = blockedPinRef(t.Branch)
	// Asked of the REPO and not the tree, for workHeadTime's reason: the
	// tree may already be retired, and the object store both share outlives
	// it. The ref lives in the repo either way — a worktree-local ref would
	// be pruned with the worktree that held it, which is the exact failure.
	if _, err := git(t.Repo, "update-ref", ref, sha); err != nil {
		return sha, ""
	}
	return sha, ref
}

// unpinBlockedWork drops the pin for a branch. Its callers are the prune
// (prunePinnedBlocks) and nothing else: a pin is deleted when the block it
// serves has been ANSWERED, never because the branch it names went away —
// that is the case it exists for.
func unpinBlockedWork(repo, branch string) error {
	_, err := git(repo, "update-ref", "-d", blockedPinRef(branch))
	return err
}

// pinnedBlockedBranches is every branch this repo currently holds a pin for,
// read off git rather than off any record posse keeps: the pin is the record.
func pinnedBlockedBranches(repo string) []string {
	out, err := git(repo, "for-each-ref", "--format=%(refname)", blockedPinPrefix)
	if err != nil {
		return nil
	}
	var branches []string
	for _, ln := range strings.Split(strings.TrimSpace(out), "\n") {
		ln = strings.TrimSpace(ln)
		if b := strings.TrimPrefix(ln, blockedPinPrefix); b != ln && b != "" {
			branches = append(branches, b)
		}
	}
	return branches
}

// workHeadTime is WHEN this session's work last moved: the committer date of
// the commit workHead names, in the same order and for the same reason.
//
// The committer date and not the author's, because it is the one a REPLAY
// updates — a rebase, a cherry-pick or an amend rewrites it and keeps the
// author date — so "the branch is the same branch it was" is what this
// measures, not "the same patch was written".
//
// Its one reader is the merge-back dedupe (priorMergeBlocked), which needs
// to know whether a branch has moved since a verdict was recorded about it,
// and (zero, false) is the honest "cannot say" that reader files on.
func workHeadTime(t *SessionTree) (time.Time, bool) {
	sha, ok := workHead(t)
	if !ok {
		return time.Time{}, false
	}
	// Asked of the REPO and not the tree: a retired worktree is exactly the
	// state workHead's second arm covers, and the object store both share
	// outlives it.
	return commitTime(t.Repo, sha)
}

// commitTime is one commit's COMMITTER date — the one a replay updates,
// where the author date survives a rebase, a cherry-pick and an amend — as
// (zero, false) whenever git will not say. Its two readers ask for opposite
// reasons and both need the committer's: the merge-back dedupe asks whether
// a branch is the same branch a verdict was recorded about (workHeadTime),
// and ADR 0058's grace asks when this tip was last WRITTEN, which a replay
// is.
func commitTime(repo, ref string) (time.Time, bool) {
	out, err := git(repo, "show", "-s", "--format=%cI", ref)
	if err != nil {
		return time.Time{}, false
	}
	ts, err := time.Parse(time.RFC3339, strings.TrimSpace(out))
	if err != nil {
		return time.Time{}, false
	}
	return ts, true
}

// equivalentOnBase answers whether base ALREADY HOLDS the work of every
// commit tip is ahead of it by, under other shas, and names the pairing when
// it does. nil is the honest default and means "no": one commit it cannot
// account for and the branch is ahead by real work, which is a strand.
//
// Three ways a commit's work reaches the base under another sha, and the
// bugs that need all three (ranger-base-g2xf, ranger-base-emgdb):
//
//   - patch-id equivalence, which is what `git cherry` measures and what a
//     non-interactive rebase drops on its own. One call for the whole
//     branch, and the case that never reaches a human.
//   - git's own `-x` trailer, `(cherry picked from commit <sha>)`. That is
//     the only evidence a PICK resolved by hand leaves: the resolution
//     amends the patch, so the patch-ids differ, `git cherry` says `+`, and
//     the replay conflicts on the same hunk every time.
//   - the commit's own identity — author, AUTHOR date, subject — carried
//     through unchanged by the rebase that landed it. That is the only
//     evidence a REBASE resolved by hand leaves, because a rebase writes no
//     trailer at all. ADR 0051 measured 48 of 134 landings — 36% — as
//     rebases, so this is the arm the common case needs, not a corner:
//     on ranger-base-nw9zg, main held all five
//     commits (landed 2026-09-02 22:15:47) and only two were patch-id twins
//     — the other three had absorbed a sibling's line in a shared Makefile
//     .PHONY list and a scrub of the fixture literals main made on top. So
//     the strand report was word-for-word a real one over work that was
//     entirely on main, and it cost a P1 and a seat (ranger-base-emgdb).
//
// The three are not the same evidence, and every caller that would DESTROY
// something has to tell them apart, which is why each pairing carries how it
// was answered (ranger-base-as19). Patch-id equivalence is a measurement of
// content: the base holds this patch, so the branch is the last copy of
// nothing. The trailer is a record of somebody's decision and the identity
// pairing is an inference about a replay — neither can say whether the
// resolution kept every hunk, and 34a27b4/6a230eb above is a pair where it
// demonstrably did not — so both are read as "the base holds this work" and
// never as licence to throw the branch away.
func equivalentOnBase(repo, base, tip string) []equiv {
	out, err := git(repo, "rev-list", base+".."+tip)
	if err != nil || out == "" {
		return nil
	}
	upstream := map[string]bool{}
	if c, err := git(repo, "cherry", base, tip); err == nil {
		for _, ln := range strings.Split(c, "\n") {
			if strings.HasPrefix(ln, "- ") {
				upstream[strings.TrimSpace(ln[2:])] = true
			}
		}
	}
	var eq []equiv
	var replay map[string]string // built once, and only if a cheap arm misses
	for _, sha := range strings.Fields(out) {
		if upstream[sha] {
			eq = append(eq, equiv{note: abbrevSHA(sha) + " as an equivalent patch on " + base, byPatch: true})
			continue
		}
		// Bounded to the commits base has and tip does not: a pick of this
		// commit can only be in there, and the bound keeps a miss from
		// walking the whole history.
		pick, err := git(repo, "log", "--format=%H", "-1", "--fixed-strings",
			"--grep=cherry picked from commit "+sha, base, "--not", tip)
		if err == nil && pick != "" {
			eq = append(eq, equiv{note: abbrevSHA(sha) + " as " + abbrevSHA(pick)})
			continue
		}
		key := replayKey(repo, sha)
		if key == "" {
			return nil
		}
		if replay == nil {
			replay = replayIndex(repo, base, tip)
		}
		twin := replay[key]
		if twin == "" {
			return nil
		}
		eq = append(eq, equiv{
			note:     abbrevSHA(sha) + " as " + abbrevSHA(twin) + " (same author, author date and subject)",
			replayed: true,
		})
	}
	return eq
}

// replayKey is the three fields a rebase carries through a commit unchanged
// — author identity, AUTHOR date (not the committer's, which the replay
// rewrites), and subject — and nothing else. "" for a commit git will not
// describe, which the caller reads as unaccounted-for rather than looking
// up: "" is also replayIndex's mark for an AMBIGUOUS key, and an unreadable
// commit must not collide with one.
func replayKey(repo, sha string) string {
	k, err := git(repo, "log", "-1", "--format=%ae%x1f%aI%x1f%s", sha)
	if err != nil {
		return ""
	}
	return k
}

// replayIndex maps that key to the single commit on the base that carries
// it, over the same bound the trailer lookup uses. A key TWO commits share
// is mapped to "" — an ambiguous pairing is not a pairing, and the caller
// reads "" as unaccounted-for, which is the honest default everywhere else
// in equivalentOnBase.
//
// Measured before it was relied on: 1163 commits on this repo's main, 1163
// distinct keys, no collision at all (ranger-base-emgdb).
func replayIndex(repo, base, tip string) map[string]string {
	out, err := git(repo, "log", "--format=%H%x1f%ae%x1f%aI%x1f%s", base, "--not", tip)
	if err != nil {
		return map[string]string{}
	}
	idx := map[string]string{}
	for _, ln := range strings.Split(out, "\n") {
		f := strings.SplitN(ln, "\x1f", 2)
		if len(f) != 2 || f[0] == "" {
			continue
		}
		if _, dup := idx[f[1]]; dup {
			idx[f[1]] = "" // two commits, one key: nothing here is identified
			continue
		}
		idx[f[1]] = f[0]
	}
	return idx
}

// equiv is one commit's account of itself on the base: the sentence a human
// can check by hand, and which of the three kinds of evidence answered it.
//
// byPatch is the only one that is a measurement of CONTENT, and it is the
// one every destructive caller keys on (measuredOnBase). The other two are
// records or inferences about what somebody's landing did, and adding one
// can never widen what may be deleted.
type equiv struct {
	note     string
	byPatch  bool // measured by patch-id
	replayed bool // paired by author identity, author date and subject
	// neither: git's -x trailer said so
}

// equivNotes is the pairing as a reader sees it — the evidence is a fact
// about what may be DELETED, not about what to print.
func equivNotes(eqs []equiv) []string {
	var out []string
	for _, e := range eqs {
		out = append(out, e.note)
	}
	return out
}

// measuredOnBase is the destructive half's question, and it is stricter than
// the reporting half's: is EVERY commit's account a measurement of content
// rather than somebody's assertion? Only then is the branch provably the
// last copy of nothing, and only then may it be deleted without a human
// (ranger-base-as19). Empty is false: nothing accounted for is not proof.
func measuredOnBase(eqs []equiv) bool {
	for _, e := range eqs {
		if !e.byPatch {
			return false
		}
	}
	return len(eqs) > 0
}

// unmeasured is the pairing's UNMEASURED half: the commits no measurement of
// content accounts for. A refusal names those and counts those — it used to
// count every commit ahead of the base and list the patch-measured pairing
// among them, which reads as though a measurement were missing when it is
// not (ranger-base-x8jp).
func unmeasured(eqs []equiv) []string {
	var out []string
	for _, e := range eqs {
		if !e.byPatch {
			out = append(out, e.note)
		}
	}
	return out
}

// unmeasuredEvidence names what the unmeasured half actually rests on. A
// sentence naming the one kind of evidence it does not have is the same
// overstatement ranger-base-x8jp and ranger-base-hk02 both removed, and the
// third kind (ranger-base-emgdb) is not a record of anything.
func unmeasuredEvidence(eqs []equiv) string {
	trailer, replay := false, false
	for _, e := range eqs {
		switch {
		case e.byPatch:
		case e.replayed:
			replay = true
		default:
			trailer = true
		}
	}
	switch {
	case trailer && replay:
		return "git's own -x trailer and a replay of the same commit"
	case replay:
		return "a replay of the same commit"
	default:
		return "git's own -x trailer"
	}
}

// unmeasuredClause is the whole of what a listing may say about the
// unmeasured half: what accounts for it, and — in the same breath, because
// the two were separable once and the second went missing — that it is not a
// measurement of what the landing kept.
func unmeasuredClause(eqs []equiv, base string) string {
	var trailer, replay []string
	for _, e := range eqs {
		switch {
		case e.byPatch:
		case e.replayed:
			replay = append(replay, e.note)
		default:
			trailer = append(trailer, e.note)
		}
	}
	switch {
	case len(trailer) > 0 && len(replay) > 0:
		return fmt.Sprintf("recorded as landed in %s and replayed onto %s as %s — a decision and an identity match, and neither is a measurement of what the landing kept",
			strings.Join(trailer, "; "), base, strings.Join(replay, "; "))
	case len(replay) > 0:
		return fmt.Sprintf("replayed onto %s as %s, which is an identity match and not a measurement of what the replay kept",
			base, strings.Join(replay, "; "))
	default:
		return fmt.Sprintf("recorded as landed in %s, which is a decision and not a measurement of what the resolution kept",
			strings.Join(trailer, "; "))
	}
}

// unmeasuredNote is unmeasuredClause for a pairing that may be wholly
// measured: "" says every commit's account is a patch-id measurement of
// content, and it is the only answer that licenses the confident sentence
// (MergeOutcome.Unmeasured, EquivalentNote). Empty in, empty out — nothing
// accounted for has nothing to say about its evidence, and unmeasuredClause
// would render its trailer default over an empty list.
func unmeasuredNote(eqs []equiv, base string) string {
	if len(eqs) == 0 || measuredOnBase(eqs) {
		return ""
	}
	return unmeasuredClause(eqs, base)
}

// contentNotOnBase names the paths the branch touched whose BYTES the base
// does not hold anywhere. It is the destructive half's second question, and
// it exists because the first one is not what it claims (ranger-base-x8jp).
//
// `git cherry` compares PATCH-IDs, and `git patch-id` normalises whitespace.
// So a hand resolution that only re-indented — a gofmt, an editor, a YAML or
// Makefile fixup — leaves the patch-ids EQUAL: byPatch is true, the trailer
// arm is never consulted, and `branch -D` took the only copy of those exact
// bytes. "The base holds this patch" was never the same statement as "the
// base holds this content", and only the second licenses a delete.
//
// Asked in two layers, because the cheap question over-refuses. The tree
// comparison first: for the paths the branch changed since the merge-base,
// does the base's tree already agree byte for byte? That is the ordinary
// answer and it costs two git calls. Where it disagrees the base may still
// hold those bytes further back — a clean pick that the base then edited on
// top of is exactly that, and refusing it would put back the every-pass
// refusal ranger-base-as19 removed. So each disagreeing path is looked for
// in the commits the BASE has and the branch does not, the same bound the
// trailer lookup uses: a copy of this branch's bytes can only be in there.
//
// Renames are not detected, so a rename is read as the add and the delete it
// is and both sides get compared. A path the branch never touched is none of
// its business: the base moves on while a session works, and that is not
// something the branch is the last copy of.
//
// Strictly narrower than the guard it joins: every commit must still be
// patch-id equivalent first. Nothing this adds can license a deletion the
// old code refused.
//
// And its "no" is no longer the last word. A non-empty answer here is a
// question for the second instrument rather than a refusal on its own —
// baseHoldsBytes asks the whitespace-exact twin over the same bound, and
// EITHER licenses. This walk stays the first one asked because it is the
// cheap common answer and because the refusal's per-path `git diff` pointer
// is its; what it stopped being is the only one (ADR 0058, amendment
// 2026-09-06).
func contentNotOnBase(repo, base, tip string) ([]string, error) {
	touched, err := gitPathsZ(repo, "diff", "--name-only", "--no-renames", "-z", base+"..."+tip)
	if err != nil || len(touched) == 0 {
		return nil, err
	}
	differing, err := gitPathsZ(repo, append([]string{"diff", "--name-only", "--no-renames", "-z", base, tip, "--"}, literalPathspecs(touched)...)...)
	if err != nil || len(differing) == 0 {
		return nil, err
	}
	var lost []string
	for _, path := range differing {
		want := blobAt(repo, tip, path)
		if want == "" {
			// The branch does not have this path at all — it deleted it,
			// and a deletion is an intent, not bytes. There is no content
			// here for the branch to be the last copy of.
			continue
		}
		if !blobInRange(repo, tip+".."+base, path, want) {
			lost = append(lost, path)
		}
	}
	return lost, nil
}

// baseHoldsBytes is ADR 0058 D1 fact 2's second half asked WHOLE, and it is
// one function because two callers ask it (heldByTip, treeHolds) and their
// answers about one tree must be the same answer —
// TestRetireGuardsSeeADetachedTreesWork holds them to it.
//
// "The base holds the branch's bytes" is measured two ways and EITHER
// licenses (ADR 0058, amendment 2026-09-06):
//
//   - for every path the branch touched, the branch's BLOB was on the base
//     somewhere in `tip..base` (contentNotOnBase). The cheap common answer,
//     asked first, and the one that carries the refusal's per-path pointer;
//   - or every commit ahead has a whitespace-EXACT patch-id twin among the
//     base's own commits in the same bound (`git patch-id --verbatim`).
//
// The second exists because the first was empty over the shape this record
// was filed about. A tree reaches the equivalence row because its landing
// was not a fast-forward, and a landing that is not a fast-forward writes a
// NEW blob for every file the base moved in the meantime. For an
// append-heavy file (CHANGELOG.md, NOTES.md) the base has ALWAYS moved it,
// so the branch's blob is on the base nowhere, on any commit, and the tree
// is kept on every pass forever — for bytes the base holds line for line.
// MEASURED 2026-09-06 in ~/src/posse: the olwk tree's commit and its landing
// 7ff3e4da share a --verbatim id while the blob walk loses CHANGELOG.md and
// INSTALL.md.
//
// The twin is not the loose measurement the patch-id name suggests. Plain
// `git patch-id` NORMALISES WHITESPACE, which is the hole ranger-base-x8jp
// opened this second layer over; `--verbatim` is git's own flag for not
// doing that, and it hashes CONTEXT lines too, so a twin is the same hunks
// against the same neighbours, byte for byte. Lines the branch never touched
// are not its to lose — the rule contentNotOnBase already states for paths.
//
// Both arms FAIL CLOSED. A commit the range form prints no id for is a merge
// (or an empty commit) and is unmeasured, not paired. A git that rejects
// `--verbatim` (it is 2.39+, and it cannot be combined with `--stable`) is
// an error, and both callers read an error as a keep.
//
// held is the licence; lost and unpaired are the refusal's words and are
// only meaningful when held is false: the paths whose bytes the base does
// not hold, and the earliest commit ahead the base has no exact twin for.
//
// Cost: the twin arm walks the whole of `tip..base` and is paid ONLY by a
// tree that already passed patch-id and failed the blob walk — 970 ids over
// olwk's 987-commit range in 5.5s wall, measured the same day.
func baseHoldsBytes(repo, base, tip string) (held bool, lost []string, unpaired string, err error) {
	lost, err = contentNotOnBase(repo, base, tip)
	if err != nil {
		return false, nil, "", err
	}
	if len(lost) == 0 {
		return true, nil, "", nil
	}
	unpaired, err = verbatimUnpaired(repo, base, tip)
	if err != nil {
		return false, nil, "", err
	}
	if unpaired == "" {
		return true, nil, "", nil
	}
	return false, lost, unpaired, nil
}

// verbatimUnpaired names the earliest commit in base..tip that the base has
// no whitespace-exact patch-id twin for, and "" when every one of them has
// one. Earliest and not latest because a refusal names ONE commit and the
// first divergence is the one a human goes looking at.
//
// The ahead side is asked first and alone: a commit with no id at all is
// unmeasured, and saying so costs nothing while the twin lookup over the
// base is the expensive half. `rev-list` supplies the commits rather than
// the id stream, because the id stream is exactly what cannot see the merge
// it printed nothing for.
func verbatimUnpaired(repo, base, tip string) (string, error) {
	out, err := git(repo, "rev-list", base+".."+tip)
	if err != nil {
		return "", err
	}
	ahead := strings.Fields(out)
	if len(ahead) == 0 {
		return "", nil
	}
	// rev-list prints newest first; a sentence about the first divergence
	// wants the other order.
	for i, j := 0, len(ahead)-1; i < j; i, j = i+1, j-1 {
		ahead[i], ahead[j] = ahead[j], ahead[i]
	}
	ids, err := patchIDsVerbatim(repo, base+".."+tip)
	if err != nil {
		return "", err
	}
	for _, sha := range ahead {
		if ids[sha] == "" {
			return abbrevSHA(sha) + " (a merge or an empty commit — `git log -p` prints no patch for it, so there is nothing to compare)", nil
		}
	}
	onBase, err := patchIDsVerbatim(repo, tip+".."+base)
	if err != nil {
		return "", err
	}
	// COUNTED, not a set. Two commits ahead can carry one id — an add, a
	// revert and the same add again is the ordinary way — and a base holding
	// ONE of them holds one of them. A set would pair both against it and
	// license deleting the second, which is the whole failure mode this
	// function exists to refuse; a twin is consumed by the commit it pairs.
	twins := map[string]int{}
	for _, id := range onBase {
		twins[id]++
	}
	for _, sha := range ahead {
		if twins[ids[sha]] == 0 {
			return abbrevSHA(sha), nil
		}
		twins[ids[sha]]--
	}
	return "", nil
}

// patchIDsVerbatim is `git log -p --no-ext-diff --no-renames <range> | git
// patch-id --verbatim` — one process pair for the whole range rather than
// one per commit — read back as commit sha to patch id.
//
// A real pipe and not a buffer: the diff of a thousand-commit range is tens
// of megabytes, and the two fds are handed to the children directly so the
// shell's own semantics hold. When patch-id dies on the first line — an
// older git rejecting `--verbatim` — `git log` takes a broken pipe and dies
// too, so patch-id's failure is the one reported: git log's would be the
// same error with the cause filed off.
//
// A commit the stream carries no patch for gets no entry at all, and that
// absence is the caller's fail-closed case, not a lookup miss to shrug at.
//
// BOTH children are on ONE deadline (githang.go), and it is the pipe pair
// that made this worth naming separately from git(): the two processes wait
// on EACH OTHER, so either one wedging holds the other and the caller, and
// this call sits under the launcher lock via MergeSessionWork →
// equivalentOnBase (ranger-base-zfza8). One context cancels both, and the
// range walk is an ordinary read — MEASURED 2.8s over 900 commits and 5.5s
// over 987 (baseHoldsBytes' cost note), against GitTimeout's two minutes.
func patchIDsVerbatim(repo, rng string) (map[string]string, error) {
	return patchIDsVerbatimWithin(GitTimeout, repo, rng)
}

// patchIDsVerbatimWithin is the whole of it, with the deadline passed in.
// Split for one reason and it is the suite's: GitTimeout is two minutes, and
// a test that waited one out would BE the hang it is pinning. The two other
// children solved that with a struct field (Herdr.ControlTimeout,
// Bd.Timeout); this one is a free function, so the seam is a parameter —
// which beats a package var, because a var shrunk by one test is shrunk for
// every other test running beside it.
func patchIDsVerbatimWithin(limit time.Duration, repo, rng string) (map[string]string, error) {
	args := []string{"log", "-p", "--no-ext-diff", "--no-renames", rng}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()

	pr, pw, err := os.Pipe()
	if err != nil {
		return nil, Die("git patch-id --verbatim: %v", err)
	}
	defer pr.Close()
	defer pw.Close()

	logCmd := protocolCmd(exec.CommandContext(ctx, "git", append([]string{"-C", repo}, args...)...))
	idCmd := protocolCmd(exec.CommandContext(ctx, "git", "-C", repo, "patch-id", "--verbatim"))
	bindGitDeadline(ctx, logCmd)
	bindGitDeadline(ctx, idCmd)
	var logErr, idErr, out strings.Builder
	logCmd.Stdout, logCmd.Stderr = pw, &logErr
	idCmd.Stdin, idCmd.Stdout, idCmd.Stderr = pr, &out, &idErr

	started := time.Now()
	if err := idCmd.Start(); err != nil {
		return nil, Die("git patch-id --verbatim: %v", err)
	}
	pr.Close()
	if err := logCmd.Start(); err != nil {
		pw.Close()
		_ = idCmd.Wait()
		return nil, Die("git log -p %s: %v", rng, err)
	}
	// The parent's write end has to go or `git patch-id` never reads EOF.
	pw.Close()
	logWait := logCmd.Wait()
	idWait := idCmd.Wait()
	// Asked before either exit status, because a signalled child's status is
	// the signal and reporting that as git's answer is how a hang gets filed
	// as a defect in the range.
	if ctx.Err() != nil {
		return nil, gitHang(repo, args, limit, time.Since(started))
	}
	if idWait != nil {
		return nil, Die("git patch-id --verbatim: %s", gitErrText(idErr.String(), idWait))
	}
	if logWait != nil {
		return nil, Die("git log -p %s: %s", rng, gitErrText(logErr.String(), logWait))
	}

	ids := map[string]string{}
	for _, ln := range strings.Split(out.String(), "\n") {
		// "<patch id> SP <commit id>", one line per commit that had a patch.
		f := strings.Fields(ln)
		if len(f) != 2 {
			continue
		}
		ids[f[1]] = f[0]
	}
	return ids, nil
}

// gitErrText prefers what git said on stderr to what exec says about the
// exit status: "unknown option `verbatim'" is the sentence that tells the
// operator their git is too old, and "exit status 129" is not.
func gitErrText(stderr string, err error) string {
	if msg := strings.TrimSpace(stderr); msg != "" {
		return msg
	}
	return err.Error()
}

// blobInRange answers whether any commit in the range holds oid at path. The
// range is the caller's bound, not this function's: an unbounded walk over a
// question about destroying work is the wrong kind of slow.
//
// --full-history because the default simplification follows ONE parent
// through a merge, and the commit that put these bytes on the base can be on
// the side it drops. Missing one is a refusal, which is survivable, but the
// question deserves the complete answer.
func blobInRange(repo, rng, path, oid string) bool {
	out, err := git(repo, "rev-list", "--full-history", rng, "--", ":(literal)"+path)
	if err != nil {
		return false
	}
	for _, sha := range strings.Fields(out) {
		if blobAt(repo, sha, path) == oid {
			return true
		}
	}
	return false
}

// blobAt is the object id of path in rev, or "" when rev does not have it.
// `ls-tree` rather than `rev-parse rev:path`, which splits on the FIRST
// colon and so mis-reads a path spelled with one.
func blobAt(repo, rev, path string) string {
	out, err := git(repo, "ls-tree", rev, "--", ":(literal)"+path)
	if err != nil || out == "" {
		return ""
	}
	f := strings.Fields(out)
	if len(f) < 3 || f[1] != "blob" {
		return ""
	}
	return f[2]
}

// literalPathspecs stops a path spelled with a `*` or a `[` from being read
// as a glob and comparing the wrong files.
func literalPathspecs(paths []string) []string {
	out := make([]string, 0, len(paths))
	for _, p := range paths {
		out = append(out, ":(literal)"+p)
	}
	return out
}

// gitPathsZ runs a `-z` path-listing git command and splits it. Not `git`:
// that trims, and a path is allowed to be spelled with whitespace — which is
// the whole subject here.
func gitPathsZ(repo string, args ...string) ([]string, error) {
	out, err := gitRaw(repo, args...)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			paths = append(paths, p)
		}
	}
	return paths, nil
}

// dirtyBlockMark ends the one merge-back reason that is a fact about the
// TREE rather than about the base: git will not rebase over uncommitted
// paths. It is a marker and not a sentence fragment by accident — a standing
// block is honoured on later passes without asking git again, and this is how
// the pass tells the one verdict a persona can invalidate by deleting a file
// from the ones only a commit can (blockStillStands, ranger-base-ejju3).
//
// ONE WRITER AND ONE READER of the same constant, the idiom every other
// marker in this codebase uses (discoveredFromMarkerPrefix, the closed-dirty
// comment's own mark), because the alternative is a reader matching a literal
// the writer is free to reword. The wording is UNCHANGED from before the
// constant existed, so every block already filed against an older posse is
// still recognised by it.
const dirtyBlockMark = "which git will not rebase over"

// parkedLanding is the park guard as MergeSessionWork reads it
// (ranger-base-3s2ig): the park and the commit, or the sentence to refuse
// with when the question could not be asked at all. Here and not beside
// parkedInRange (park.go) for landingGateReason's own reason — every merge
// refusal is written in this file, where TestQAEveryMergeRefusalSentenceHasACase
// can count it.
//
// Three results rather than a (hold, why) pair because the two halves of the
// answer are read by two different sentences and neither is the other's
// default: ("", "", "") is the ordinary landing.
// The tip and not the branch NAME (ranger-base-jkbol): the range this asks
// about has to be the range the merge takes, or a park is read over commits
// that are not the ones landing.
func parkedLanding(t *SessionTree, tip string) (string, string, string) {
	ref, sha, err := parkedInRange(t.Repo, t.Base, tip)
	if err != nil {
		return "", "", fmt.Sprintf("the parks in %s could not be read (%s) — a landing that cannot be asked about them is refused, and nothing was landed",
			AbbrevHome(t.Repo), gitSaid(err))
	}
	return ref, sha, ""
}

// parkLandRefusal is the sentence a carrier branch's merge-back bead embeds.
//
// It names the park, the commit and the two ways out, because the reader is a
// seat opening that bead some unbounded time later and the park is the one
// operand it cannot discover from the branch: a held commit looks like any
// other commit the base does not have. It says what this attempt DID — landed
// nothing — and makes no claim about where the branch will be by then
// (ranger-base-eq3ba's rule, blockedPromise in mergeblocked_test.go).
func parkLandRefusal(t *SessionTree, ref, sha string) string {
	return fmt.Sprintf("landing %s on %s would put %s back on it — that commit is held by the park %s, which is where a push hold put it when %s was reset out from under this branch — so nothing was landed; rebase %s onto %s, or park it too, and the next pass reads the branch again",
		t.Branch, t.Base, abbrevSHA(sha), parkName(ref), t.Base, t.Branch, t.Base)
}

// landingGateReason is the gate as MergeSessionWork words it: "" lands
// (ranger-base-xcucy; missingObjects, seatimport.go, is the reading). Here
// and not beside that reading because every merge refusal is written in this
// file, where TestQAEveryMergeRefusalSentenceHasACase can count it.
// Of the TIP, for parkedLanding's reason one gate down (ranger-base-jkbol):
// the objects that have to be readable are the objects the fast-forward takes,
// and the ref can move between this read and that one.
func landingGateReason(t *SessionTree, tip string) string {
	missing, err := missingObjects(t.Repo, tip, t.Base)
	if err != nil {
		return fmt.Sprintf("whether %s names only objects %s holds cannot be read (%s), so nothing is landed",
			t.Branch, AbbrevHome(t.Repo), gitSaid(err))
	}
	if len(missing) == 0 {
		return ""
	}
	shown := missing
	if len(shown) > 5 {
		shown = shown[:5]
	}
	names := make([]string, len(shown))
	for i, m := range shown {
		names[i] = abbrevSHA(m)
	}
	more := ""
	if len(missing) > len(shown) {
		more = fmt.Sprintf(" and %d more", len(missing)-len(shown))
	}
	return fmt.Sprintf("%s names %d object(s) %s does not hold (%s%s) — the seat's store did not import them, and a landing would put history on %s that nobody can read, so nothing is landed",
		t.Branch, len(missing), AbbrevHome(t.Repo), strings.Join(names, " "), more, orDetached(t.Base))
}

// regenTip is the tip after refreshGeneratedIndex committed on the branch:
// the sha the fast-forward should take now, or the sentence to refuse with
// (ranger-base-jkbol).
//
// It exists because the launcher's own commit is the one thing on the landing
// path that moves the ref AFTER the gates have read it, so the tip has to be
// re-read — and a bare re-read is the hole this bead closes, handed back. What
// makes it safe is that the move is KNOWN: `n` commits, each one this call's,
// on top of the tip the gates read.
//
// SO THE COMMIT IS NAMED AND NOT MEASURED (ranger-base-hpinu). `want` is the
// sha commitGeneratedIndex just made, read in the session tree straight after
// its own `git commit`, and the re-read is taken only when it is byte-equal to
// that — because a distance of `n` says how FAR the ref moved and never WHICH
// commit it moved to. One commit past the gates' tip is exactly what a seat
// that can write its own refs/heads/<branch> produces when it points the
// branch at its own child of that tip in the window between the commit and
// this read: `rev-list --count` answers 1, 1 == n, and the fast-forward takes
// a commit no gate in this pass read — the credential literal, the
// constitution edit, the beadless commit this whole file exists to refuse.
// The window is milliseconds and the race was never demonstrated; the fix is
// two string compares, which is cheaper than the argument about whether a
// millisecond is short enough.
//
// The two distance halves STAY, as a cross-check and not as decoration: `want`
// says the ref is at the commit this pass made, and the ancestry and the count
// say that commit sits exactly `n` past the tip the gates read. They answer a
// move this fix would otherwise miss — a ref moved BEFORE commitGeneratedIndex
// ran, which makes the launcher's own commit a child of a stranger's, with
// `want` byte-equal and the commit underneath it unread. Three reads, one
// question each.
//
// A refusal and not a silent fall back to the gates' tip, which was the
// alternative: that tip is vetted and would land, but it does not carry the
// index this pass reproduced, so main's generated file would go stale with
// o.Regenerated claiming otherwise — ranger-base-7h8k4's defect with a report
// over it. Landing nothing costs one pass, and the next one resolves a fresh
// tip and reads every commit on it.
//
// An unreadable count is an unanswered question and so a refusal, by the rule
// every gate above it keeps: nothing lands on a range nobody read. It shares
// the one sentence rather than taking a second — the two differ in what the
// parenthetical SAYS and not in what was decided, and every merge refusal
// needs a case in mergeBlockedCases that a fixture can actually drive.
func regenTip(t *SessionTree, tip, want string, n int) (string, string) {
	moved := refSHA(t.Repo, t.Branch)
	said := "the branch does not resolve at all"
	switch {
	case moved == "":
		// Said above: the branch went between the commit and this read.
	case moved != want:
		// The decisive one. Said of the commit THIS pass made, so a branch
		// standing at some other commit of the right distance is refused here
		// and not waved through by the count below.
		said = fmt.Sprintf("it is at %s and the commit this pass made is %s", abbrevSHA(moved), abbrevSHA(want))
	case !reaches(t.Repo, moved, tip):
		said = fmt.Sprintf("%s does not reach the tip this pass read", abbrevSHA(moved))
	default:
		c, err := git(t.Repo, "rev-list", "--count", tip+".."+moved)
		got, cerr := strconv.Atoi(c)
		switch {
		case err != nil:
			said = gitSaid(err)
		case cerr != nil:
			said = fmt.Sprintf("git answered %q when asked how far it moved", c)
		case got == n:
			return moved, ""
		default:
			said = fmt.Sprintf("it is %d commit(s) past the tip this pass read and the reproduction made %d", got, n)
		}
	}
	return "", fmt.Sprintf("%s was reproduced on %s and the branch is no longer the commit this pass read (%s), so a fast-forward would take commits no gate in this pass has read — nothing was landed, and the next pass reads the branch again",
		notesIndexPath, t.Branch, said)
}

// replayedTip is the commit this landing takes, read out of the tree the
// launcher replayed in (ADR 0104 D2, closing ranger-base-cfg3o). It answers
// that sha, or the sentence to refuse with.
//
// WHAT IT REPLACES, and why two functions became one. The replay's output was
// learned twice over: `replaySwap` read `t.Path`'s HEAD and moved the branch
// onto it, and `replayTipRefusal` re-read `refs/heads/<branch>` afterwards and
// checked it against the sha the swap had written. Both reads are of a
// directory or a ref a SEAT can write — the tree's own HEAD on every commit a
// walled seat makes (PrepareSessionHead, ranger-base-pe5g5), the branch ref
// for an unwalled one — and the whole of ranger-base-cfg3o is that there is no
// value posse holds to compare either against, because the replay's output
// exists only where the replay ran. So the replay runs somewhere else. There
// is one read now, of `<StateDir>/landing/run-*/tree`, which is in no seat's
// write grant and refused as a PID `writable:` extra in both wall mechanisms
// (refuseLauncherTreeGrant, ranger-base-rg6gy).
//
// THE TWO OPERANDS ARE GONE WITH THEM. `rebased` and `made` existed because
// the rebase and the reproduction each moved the branch, so the expected tip
// was one of two commits and the re-read had to be checked against whichever
// one this pass had made. Here both steps move the same detached HEAD, and
// this read takes it after both — so the question "which commit did this pass
// make" has one answer and this function does not have to ask it.
//
// WHAT IS STILL CHECKED IS WHAT THE SWAP'S OWN GUARD CHECKED, no more and no
// less: a replay that ran onto `wasAt` leaves a commit that REACHES `wasAt` —
// always, including the case where every replayed commit was dropped and the
// HEAD is the base itself — so a HEAD that does not reach it is not this
// rebase's output and must not be landed. It is a sanity check about git and
// not a bind against anybody, which is the honest reading of it now that
// nothing but the launcher can write the thing being read, and it was exactly
// that and no more before (ranger-base-cfg3o said so of replaySwap's version).
//
// A REFUSAL AND NOT A RESET, for the reason its predecessors gave: nothing
// lands, the session's branch and tree have not been written by this attempt
// at all, and the next pass resolves a fresh tip and runs every gate over it.
// One sentence for both refusing arms, by regenTip's rule: they differ in what
// the parenthetical SAYS and not in what was decided, and every merge refusal
// needs a case in mergeBlockedCases a fixture can actually drive.
func replayedTip(t *SessionTree, tree, wasAt string) (string, string) {
	left := refSHA(tree, "HEAD")
	said := ""
	switch {
	case left == "":
		said = "the tip the replay left could not be read at all"
	case wasAt != "" && !reaches(t.Repo, left, wasAt):
		said = fmt.Sprintf("%s is not on %s, so it is not what this replay produced", abbrevSHA(left), abbrevSHA(wasAt))
	default:
		return left, ""
	}
	return "", fmt.Sprintf("%s was replayed onto %s and what the replay left could not be taken from the tree it ran in (%s), so a fast-forward would take commits no gate in this pass has read — nothing was landed, and the next pass reads the branch again",
		t.Branch, t.Base, said)
}

// replayStartRefusal is the same question as regenTip's and
// replayTipRefusal's, asked of the one operand on this path that neither of
// them reads: the tip the rebase STARTS FROM (ranger-base-stxck, the residual
// ranger-base-x6t0h left).
//
// `pre` is read just above the attempt loop. It was read for ADR 0087 D5, as
// the sha the land-check block reset the branch back to, and it was compared to
// nothing; ADR 0104 D4 deleted that undo — a block never moves the branch now —
// so the read survives for THIS compare alone, which is what it was always
// worth. What the rebase replays is whatever refs/heads/<branch>
// names at that moment, because the branch's own tip is what this pass hands
// it as `from`: so `pre` is not merely a record of where the branch was, it IS
// the range the replay rewrites and the fast-forward lands. The tip every
// content gate in this pass read is `tip`, and a `pre` that differs from it is
// a replay of commits no gate read — the credential literal, the constitution
// edit, the beadless commit, carried through a rebase and onto the base.
//
// AND THE INVARIANT IS ALREADY TRUE, which is what makes this a compare and
// not a mechanism. Nothing in MergeSessionWork moves the branch between the
// two reads: spliceDetachedWork runs above the tip read, refreshGeneratedIndex
// is the one thing on the path that moves the ref on purpose and regenTip has
// already reassigned `tip` to the commit it made, and replayDetachRefusal only
// reads — it writes nothing at all, in the tree or anywhere else
// (ranger-base-jrv7p; it used to check the tree's HEAD out, which wrote no ref
// either). So a mismatch is a FOREIGN move, by the population
// ranger-base-jkbol names — a seat that can write its own
// refs/heads/<branch> and is alive at landing.
//
// THE WINDOW IS THE WIDEST OF THE THREE, which is why it is worth a compare
// even though its two siblings are milliseconds: between the gates' read and
// this one sit the park read, the landing gate, notOnBase, three content
// gates, the first refreshGeneratedIndex, a failed `merge --ff-only`,
// equivalentOnBase, the dirt read and the detach guard — every one of them a
// git call, some of them several.
//
// A REFUSAL AND NOT A RESET, for replayedTip's reason said once more: the
// commit the branch is at cannot be attributed by this pass, and a launcher
// that discards work it cannot attribute is worse than one that lands nothing.
// The branch is left as it is for a human to read, and the next pass resolves
// a fresh tip and runs every gate over it.
//
// Asked BEFORE the loop and not per attempt: it is a fact about where the
// replay begins, the same for every attempt, and a later attempt's branch is
// the previous attempt's own rebase output.
//
// One sentence for all three refusing arms, by regenTip's rule: they differ in
// what the parenthetical SAYS and not in what was decided, and every merge
// refusal needs a case in mergeBlockedCases that a fixture can actually drive.
// The two unreadable arms are asked ABOVE the compare and not left to the
// default, which is replayedTip's arrangement and for the same two
// reasons. The caller guarantees a non-empty `tip` today — it returns through
// landed() when the branch does not resolve — so this fails closed against a
// caller that stops: two empty strings are equal, and a compare left to decide
// that would take any branch at all. And an empty operand reached through the
// default renders a sentence naming a sha that is not there, which is a
// refusal a reader cannot act on. A `pre` of "" is the branch going between
// two reads — a `branch -D`, or this same population.
func replayStartRefusal(t *SessionTree, pre, tip string) string {
	said := ""
	switch {
	case tip == "":
		said = "the tip this pass read could not be read at all"
	case pre == "":
		said = "the branch does not resolve at all"
	case pre == tip:
		return ""
	default:
		said = fmt.Sprintf("it is at %s and every gate in this pass read %s", abbrevSHA(pre), abbrevSHA(tip))
	}
	return fmt.Sprintf("%s moved on and %s is not at the tip the gates in this pass read (%s), so replaying it would rebase and land commits nothing in this pass has read — nothing was landed, and the next pass reads the branch again",
		t.Base, t.Branch, said)
}

// landingTreeRefusal is the sentence a landing that could not get a tree to
// replay in reports (ADR 0104 D1). The replay arm cuts a launcher-owned
// worktree per landing — `<StateDir>/landing/run-*/tree`, detached at the
// commit the gates read — and without one there is nowhere to replay that the
// seat being judged cannot write, so the landing does not happen.
//
// ONE SENTENCE FOR BOTH HALVES, which is where this caller parts company with
// ADR 0088's landed check. That check reports a run dir it cannot make as a
// warning and a worktree it cannot add as its "not judged" verdict, because
// those are different answers there. Here neither resource is any use without
// the other and both mean the same thing — no replay — so the cause git or the
// filesystem gave is the whole of what distinguishes them, and it is in the
// parenthetical.
//
// IT NAMES THE DIRECTORY, because the remedies are all facts about it: a full
// disk, a state dir somebody chmod'ed, a `run-*` left standing by a killed
// landing. And it names what the launcher did NOT do, for the reason every
// sentence on this path does: this string is embedded verbatim in a merge-back
// bead read some unbounded time later, so it reports this attempt and promises
// nothing about the branch's future (ranger-base-m3195/eq3ba).
func landingTreeRefusal(t *SessionTree, root string, err error) string {
	return fmt.Sprintf("%s moved on and replaying %s onto it needs a worktree of its own, which the launcher could not make under %s (%v) — the replay runs where the seat cannot write it (ADR 0104) and never in %s, so nothing was landed and nothing here was changed; the next pass tries again",
		t.Base, t.Branch, AbbrevHome(root), err, AbbrevHome(t.Path))
}

// moveSessionOntoLanded is D3: main has the commits, so the session is put on
// them — in that order, and never the other way round (ADR 0104 D3). "" is
// "the session is on the landed tip"; anything else is the one sentence saying
// what of it is not, which the caller carries as a ⚠ over a landing that
// happened or as the Reason for a session left holding work the base does not
// have.
//
// WHY THE ORDER IS THE DECISION. The replay arm used to move the branch first
// and fast-forward main onto it afterwards, so between the two the branch held
// a tip main had not taken — and the thing that decided what main took was a
// read of that branch. Here main is moved to a sha posse read out of its own
// tree, and the session is written only once that has succeeded. A failure
// below therefore never costs a landing: main already holds exactly what every
// gate in this pass read.
//
// THE DETACH IS NOT A FORMALITY AND IT IS THE HALF WORTH MEASURING. `git
// update-ref refs/heads/<branch>` SUCCEEDS over a branch that is checked out
// in a linked worktree — MEASURED 2026-12-27 (linux 7.2.15-1-omarchy, git
// 2.56.0), exit 0 — and it leaves that worktree's index and working tree where
// they were while its HEAD names the new commit. The fixture read `M  f` for a
// path the landed commit had changed, with the OLD bytes still on disk, and
// `git checkout <branch>` afterwards was a no-op because HEAD was already on
// the branch: a session tree permanently reporting a modification nobody made,
// which the next landing's own dirt check then blocks on. Detached first, the
// same fixture came out with HEAD at the landed tip, the working tree updated
// and `git status` empty. So: detach where it stands — which changes no file,
// HEAD and the branch being the same commit, and which is exit 0 over an
// already-detached HEAD — then swap, then check out.
//
// THE SWAP IS GIT'S OWN COMPARE-AND-SWAP from the sha this pass handed the
// rebase, which is what makes "the seat moved its branch" a refusal rather
// than a silent overwrite: MEASURED the same day, a branch pointed at a seat's
// own commit after the gates read came back `cannot lock ref ... is at
// <theirs> but expected <ours>`, exit 128, with the seat's commit left exactly
// where it was and main still holding the replay. Reported and kept, never
// forced — the commit on that branch is one this pass cannot attribute, and a
// launcher that discards work it cannot attribute is worse than one that
// leaves a sentence.
//
// AND THE TREE GOES BACK WHERE POSSE PUT IT. A session recorded as detached on
// purpose (PrepareSessionHead, ranger-base-pe5g5) is left detached at the
// landed tip, because an attached HEAD is what its git grant is rendered
// without; every other session gets its branch checked out. A checkout that
// REFUSES — dirt written since the pass's own dirt check, which the land check
// above is a whole program's worth of opportunity for — leaves the tree
// detached at the commit it was on and says so, rather than being forced:
// MEASURED, `checkout` exits 1 naming the file, HEAD stays detached and the
// dirt is still there to read.
//
// ONE SENTENCE FOR ALL THREE ARMS, by regenTip's rule: they differ in what the
// parenthetical SAYS and not in what was decided — main landed, the session did
// not follow, nothing was discarded — and every merge refusal needs a case in
// mergeBlockedCases that a fixture can actually drive.
func moveSessionOntoLanded(t *SessionTree, replayed, from string) string {
	said := ""
	if _, detached := treeDetachedHead(t.Path); !detached {
		if _, err := git(t.Path, "checkout", "--detach"); err != nil {
			said = fmt.Sprintf("git would not detach %s first (%s), and a branch moved under an attached worktree leaves that tree reporting changes nobody made", AbbrevHome(t.Path), gitSaid(err))
		}
	}
	if said == "" {
		if _, err := git(t.Repo, "update-ref", "refs/heads/"+t.Branch, replayed, from); err != nil {
			said = fmt.Sprintf("git would not swap %s from %s onto it (%s), so something else moved that branch while this landing ran and this pass left what it found", t.Branch, abbrevSHA(from), gitSaid(err))
		} else {
			back := []string{"checkout", t.Branch}
			if launchedDetached(t.Repo, t.Branch) {
				back = []string{"checkout", "--detach", replayed}
			}
			if _, err := git(t.Path, back...); err != nil {
				said = fmt.Sprintf("%s is on it and %s is DETACHED at the commit it was on, because git would not check the landed tip out there (%s) — the working tree has changes that would be overwritten", t.Branch, AbbrevHome(t.Path), gitSaid(err))
			}
		}
	}
	if said == "" {
		return ""
	}
	return fmt.Sprintf("%s was replayed onto %s and %s holds it, and the session could not be put on it (%s) — this pass discarded nothing, and the next pass reads the branch again and lands whatever it is ahead by; read `git -C %s log %s..%s` first",
		t.Branch, t.Base, t.Base, said, AbbrevHome(t.Repo), t.Base, t.Branch)
}

// reaches is the fast-forward precondition, asked of git rather than assumed
// from an exit status somewhere else: does ref already contain sha?
func reaches(repo, ref, sha string) bool {
	if ref == "" || sha == "" {
		return false
	}
	_, err := git(repo, "merge-base", "--is-ancestor", sha, ref)
	return err == nil
}

// mergesCleanly is the FILTER in front of the replay (ranger-base-c6ohn), and
// the only reader of a merge-back obstacle that nothing else here can re-read:
// whether a base that moved FORWARD would now take this work at all.
//
// It answers in the repo's object store with NO WORKTREE — `git merge-tree
// --write-tree` merges two commits and writes the result as a tree — so it
// costs none of the session-tree write the rebase probe costs, which is the
// whole constraint (ranger-base-9u5zy, ADR 0058 fact 4).
//
// AND THE WRITE IT DOES MAKE IS BOUNDED BY THE QUESTION, not by how often it
// is asked, which is what makes it affordable on every pass over every blocked
// tree on the board: git's objects are content-addressed, so re-merging the
// same pair writes the same oids and the store already holds them. MEASURED
// 2026-09-11 (git 2.50.1, macOS 26.4.1), 10 consecutive calls over an unmoved
// pair: 2 loose objects on the first conflicted call and ZERO on the nine
// after it, zero on all ten of the clean case. Only a base that MOVES is a new
// question, and only a new question costs anything.
//
// CLEAN IS READ AS EXIT 0 **AND** AN OBJECT NAME, never the exit status and
// never the output alone. MEASURED 2026-09-11 (git 2.50.1, macOS 26.4.1),
// re-measuring ranger-base-ejju3's 2026-09-10 reading and agreeing with it:
// a clean merge exits 0 with the tree oid as the whole of stdout; a CONFLICT
// exits 1 and also prints a tree oid, followed by the conflicted stages and
// git's own `CONFLICT (add/add)` lines; a revision git cannot resolve exits 1
// with the message on stderr and nothing on stdout. A git before 2.38 has no
// `--write-tree` at all and reads it as a tree-ish, failing the same way. So
// the exit status separates clean from conflicted and the single object name
// separates both from every version and argument accident — and an
// unanswerable question comes back false, which leaves the block standing
// rather than letting a probe through on a reading nobody got.
//
// IT IS A FILTER AND NOT AN AUTHORITY, deliberately. A whole-branch merge is
// not a commit-by-commit replay: a branch whose commits cancel out merges
// clean and rebases into a conflict on its first commit. That is why the
// caller pairs it with probedBaseKey — the filter says "worth asking git for
// real", the record says "already asked, against this base".
func mergesCleanly(repo, base, tip string) bool {
	if repo == "" || base == "" || tip == "" {
		return false
	}
	out, err := git(repo, "merge-tree", "--write-tree", base, tip)
	return err == nil && isObjectName(out)
}

// isObjectName is "this is the whole of what git printed and it is a sha":
// 40 hex for sha1, 64 for sha256. Written out rather than a regexp because
// its one caller is reading an exit-status-plus-output pair on a path where
// the repo may be the thing that is broken, and the answer must not depend on
// anything but the bytes.
func isObjectName(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// abbrevSHA shortens a sha for a sentence a human reads. Not `git
// rev-parse --short`: this runs on a path where the repo may be the thing
// that is broken, and a message about lost work must not need another git
// call to render.
func abbrevSHA(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

// notOnBase says why the repo's checkout cannot take this session's work
// right now, and "" when it can. Not landing is a delay — the branch keeps
// the work and `posse worktrees --land` finishes it once the operator is
// back on the base — where landing on the wrong branch is a mess in the
// operator's history that nothing here could undo.
func notOnBase(t *SessionTree) string {
	cur := repoBranch(t.Repo)
	if cur == t.Base {
		return ""
	}
	if cur == "" {
		return fmt.Sprintf("%s has a detached HEAD, so %s cannot land on %s — check %s out there and `posse worktrees --land`",
			AbbrevHome(t.Repo), t.Branch, t.Base, t.Base)
	}
	return fmt.Sprintf("%s has %s checked out, not %s — %s was cut from %s and lands there or nowhere; check %s out there and `posse worktrees --land`",
		AbbrevHome(t.Repo), cur, t.Base, t.Branch, t.Base, t.Base)
}

// dirtyPaths lists what the worktree holds that no commit does. It is
// reported rather than acted on: uncommitted work is the persona's, and the
// only thing the harness owes it is to never destroy it silently.
//
// A git that would not answer reads as "nothing", and for every caller here
// that is the safe direction: each of them REPORTS this list, and a reader
// told "nothing uncommitted" by a failed read is told the same thing a
// reader of a clean tree is. The one caller that decides on the absence —
// sessionWork (promptstall.go), where "nothing" can reach an unclaim — takes
// dirtyPathsRead instead and keeps the claim on a read that failed.
func dirtyPaths(path string) []string {
	paths, _ := dirtyPathsRead(path)
	return paths
}

// dirtyPathsRead is dirtyPaths with the two answers git can give kept apart:
// (nil, true) is "read, and the tree is clean" and (nil, false) is "git would
// not say". ADR 0084 D3 is why the distinction exists — a work reading that
// can hand a bead back must never read ignorance as absence — and it lives
// here rather than beside that caller so the `--no-optional-locks` lesson
// below has one implementation and not two.
func dirtyPathsRead(path string) ([]string, bool) {
	// gitRaw, not git: the status column's LEADING SPACE is data here. git()
	// trims the whole blob, which takes that space off the first line only —
	// and the ln[3:] below then cuts one real character off the first path
	// (ranger-base-8ogq). git()'s trim stays: every other caller reads a
	// whole value (a count, a branch name, a sha) and wants it.
	//
	// --no-optional-locks BECAUSE THIS READ IS ON THE QUIET TREE'S PATH
	// (ranger-base-a8tqz). `git status` is not read-only: when the stat cache
	// is racy — every file whose mtime is not comfortably older than the
	// index's, which is exactly what an aborted rebase leaves behind — it
	// re-hashes, finds the file clean, and WRITES THE REFRESHED INDEX BACK.
	// That write lands in the session's git dir, and lastTreeWrite (retire.go)
	// takes the newest mtime of every file in it, so a tree asked this
	// question once per sweep pass reads as "just written" forever and
	// `posse worktrees --retire` can never take it. That is ranger-base-9u5zy's
	// bug exactly — its fix removed the rebase probe's write and left this
	// one, and blockStillStands' header asserted this call "MEASURED writes
	// nothing over a blocked tree in the steady state", which was measured on
	// an idle box and is false under load.
	//
	// MEASURED 2026-09-10 (macOS 26.4.1/APFS, git 2.50.1), the aborted-rebase
	// fixture, 8 consecutive `git status --porcelain` over a tree nobody
	// touched, 3 trials: the index was written on passes 2-3, on 2-8 (every
	// pass observed — it never went quiet at all), and on 2-6. With
	// --no-optional-locks: quiet from pass 2, 3 trials of 3, not one write.
	// So the settle is not a window that can be widened — it is unbounded,
	// and a pass-count bound for it cannot be made correct.
	//
	// The flag is git's documented way to say so (git 2.19+, and the repo
	// already spells it this way on the push gate): it skips sub-operations
	// that take a lock, which for `status` is precisely the index refresh.
	// The output is unchanged — git still computes the true status, it just
	// does not cache what it learned — so every caller here reads the same
	// answer and pays a re-hash instead of a write.
	out, err := gitRaw(path, "--no-optional-locks", "status", "--porcelain")
	if err != nil {
		return nil, false
	}
	var paths []string
	for _, ln := range strings.Split(string(out), "\n") {
		// "XY path": two status columns, a space, then the path — so the
		// shortest real record is four bytes and anything shorter (the
		// empty line the trailing newline leaves) is not one.
		if len(ln) < 4 {
			continue
		}
		paths = append(paths, strings.TrimSpace(ln[3:]))
	}
	return paths, true
}

// RemoveSessionTree retires a session's worktree and its branch. It refuses
// while anything would be lost — uncommitted changes, or commits whose work
// the repo's branch does not have — because a session worktree is the only
// copy of what is in it. force is the operator's override and says so in the
// caller.
//
// "Does not have" is asked by patch, not by sha (ranger-base-as19). It used
// to be `rev-list --count base..branch != 0` and nothing else, which counts
// a commit cherry-picked onto the base as unlanded forever: the pick keeps
// its own sha here. So a branch MergeSessionWork had just reported Merged —
// with the pairing named — was refused retirement every pass, and the only
// escape left was the same override that stands down a real strand's
// refusal, one layer down.
//
// It honours only the half of that equivalence that MEASURES content, and
// then it checks what the measurement actually measured. git's `-x` trailer
// says only that a human decided this landed as that, and a hand resolution
// can drop a hunk while writing it — so on that evidence the tree is kept,
// and the refusal says which of the two this is instead of counting shas at
// the operator. THAT SENTENCE IS STILL THE RULE and the decision is still
// never the licence; what changed on 2026-09-06 is that there is now a
// second way for the tip to stop being the last copy of anything, and it is
// not evidence about the base at all. ADR 0058's amendment has the retire
// write the branch tip to refs/posse/retired/<branch> under the launcher
// lock FIRST (keepRetiredTip), and heldByTip then answers off that ref: a
// commit a ref posse owns reaches is held by something other than this
// branch, whatever anybody decided about its landing. So this refusal is
// what a HAND caller still reads over that class — nothing writes the ref
// for them — and the class stopped being one nothing in posse would ever
// take. A patch-id match says the base holds this PATCH, which is a
// weaker statement than it reads as: `git patch-id` normalises whitespace,
// so a resolution that only re-indented is "equivalent" while the bytes
// differ (ranger-base-x8jp). What licenses `branch -D` is both halves — every
// commit measured by patch-id, AND the base holding the branch's BYTES —
// which is itself two measurements, either of which licenses: the base's
// history holding the branch's blob for every path it touched
// (contentNotOnBase), or every commit ahead having a whitespace-exact
// patch-id twin among the base's own commits (`git patch-id --verbatim`).
// A third licence, and the only one that is not a reading of the base:
// retiredTipRef already reaching the tip (above).
// Asked as one question, in baseHoldsBytes, whose doc says why the second
// exists — the blob walk alone covered NONE of the class this guard's
// unattended caller was written for (ADR 0058's 2026-09-06 amendment). (The
// sha guard is not the only by-sha check in this path: `branch -d` refuses
// an unmerged branch too.)
//
// AND IT IS ASKED OF BOTH TIPS, not of the branch alone (ranger-base-v2rj7).
// `<base>..<branch>` is ZERO over a worktree whose HEAD is DETACHED — the
// shape a container-tier session is launched on ON PURPOSE, because on a
// detached HEAD a commit writes no ref and that is what buys the `:ro`
// common dir (PrepareSessionHead, ranger-base-t4f1) — so this refusal, the
// one that exists to say no while anything would be lost, read a whole
// session's committed work as nothing held. MEASURED 2026-09-05, before the
// fix: a stamped detached tree with one commit on it, clean, was removed by
// RemoveSessionTree(t, false) — worktree gone, branch deleted, the commit
// left referenced by nothing. It was not a live loss only because its one
// caller runs MergeSessionWork first and that splices; a guard that holds
// on somebody else's evidence is not a guard. removalTips says why both
// tips and not just the head: `branch -D` below takes the branch whatever
// the tree's HEAD reaches.
func RemoveSessionTree(t *SessionTree, force bool) error {
	// The branch is provably redundant: its every commit's work is on the
	// base under another sha, measured. Nothing here is the last copy.
	redundant := false
	// THE STORE GOES WITH THE TREE (ranger-base-xcucy, design
	// ranger-base-dvw0w D4). `worktree remove` and `worktree prune` delete the
	// per-worktree git dir, and a seat's own object store is inside it, so
	// its objects are imported before anything below can take them — and
	// FORCE DOES NOT SKIP IT: force is the operator's word about uncommitted
	// paths and unlanded commits, which the import is neither of. A store
	// that will not import keeps the tree.
	if err := importSeatObjects(t); err != nil {
		return Die("%s is kept: its own object store could not be imported (%v), and removing the tree would delete the only copy of what is in it", AbbrevHome(t.Path), err)
	}
	if !force {
		if d := dirtyPaths(t.Path); len(d) > 0 {
			return Die("%s has uncommitted changes (%s) — not removed", AbbrevHome(t.Path), strings.Join(d, " "))
		}
		for _, tip := range removalTips(t) {
			// No base is not "nothing is ahead" — it is "the question
			// cannot be asked", and the safe answer to an unanswerable
			// question about destroying work is no.
			if t.Base == "" {
				return Die("%s still exists and %s has a detached HEAD, so what is unmerged cannot be known — not removed", tip.subject, AbbrevHome(t.Repo))
			}
			r, err := heldByTip(t, tip)
			if err != nil {
				return err
			}
			// Only the BRANCH's own redundancy licenses `branch -D` below:
			// that is the ref this deletes, and a measured tip is a
			// statement about the commits that tip reaches and no others.
			if r && tip.isBranch {
				redundant = true
			}
		}
	}
	// The session's own build cache (ranger-base-olr0g) and its wall dir
	// (ADR 0100 D1) go with its tree. Named before the remove, because both
	// names hash the RESOLVED path and a path that is gone resolves to its
	// spelling. Best-effort: a directory left behind costs disk and nothing
	// else, and no other seat is granted either one.
	home, _ := os.UserHomeDir()
	seatCache, seatWall := SeatCacheDir(home, t.Path), SeatWallDir(home, t.Path)
	if _, err := os.Stat(t.Path); err == nil {
		args := []string{"worktree", "remove", t.Path}
		if force {
			args = append(args, "--force")
		}
		if _, err := git(t.Repo, args...); err != nil {
			return err
		}
	}
	if seatCache != "" {
		_ = os.RemoveAll(seatCache)
	}
	_ = pruneWorktrees(t.Repo)
	// LAST, and that is ADR 0100 D1's retire order in full: import both
	// arms, then `worktree remove`/`prune`, then this. The wall dir holds
	// the seat's private /tmp, its private claude state and — since
	// ranger-base-ltmyh — ITS OBJECT STORE, which holds committed work that
	// only the import at the top of this function rescues. That import is
	// what licenses this line: it refuses the whole removal when it fails,
	// so nothing below it ever deletes the last copy of anything. Moving
	// this line above the import, or dropping the import, is the mutation
	// the pins drive.
	if seatWall != "" {
		_ = os.RemoveAll(seatWall)
	}
	if branchExists(t.Repo, t.Branch) {
		del := "-d"
		// `branch -d` asks reachability, which is the same by-sha question
		// the guard above just answered by patch — so the measured case
		// needs -D or the refusal simply moves down here.
		if force || redundant {
			del = "-D"
		}
		if _, err := git(t.Repo, "branch", del, t.Branch); err != nil {
			return err
		}
	}
	return nil
}

// removalTip is one commit a retire would drop the last reference to, and
// the words a refusal about it has to be written in: what to call it, what
// to ask git about, and how the operator keeps it if they want it.
//
// There are two of them and not one because a session tree has two tips
// (ranger-base-v2rj7). The BRANCH is what `branch -D` deletes. The tree's
// own HEAD is what `worktree remove` drops — and on a detached HEAD those
// are different commits, because a commit made there writes NO ref at all,
// which is exactly why a container-tier session is launched detached
// (PrepareSessionHead, ranger-base-t4f1).
type removalTip struct {
	subject  string // what the refusal calls it
	ref      string // what git is asked about: a branch name, or a sha
	tail     string // the clause that says how to keep this one
	isBranch bool   // the session branch itself, the ref `branch -D` takes
}

// removalTips is every tip RemoveSessionTree must ask about before it
// destroys anything, in the order a refusal should reach them: the branch,
// then the tree's own HEAD when that is a DIFFERENT commit.
//
// Both, and not one. Asking the branch alone is what this bead exists for:
// `<base>..<branch>` is zero over a detached tree, so a whole session's
// committed work read as nothing held. Asking the head alone would be a
// trade, not a fix — a branch that holds a commit its worktree's HEAD does
// not reach (a rebase the tree walked away from, a splice that half ran) is
// guarded today and must stay guarded, and `branch -D` below takes that ref
// whatever the head says.
//
// Empty is a session with neither a branch nor a head, which is nothing to
// lose: workHead's own ("", false).
func removalTips(t *SessionTree) []removalTip {
	var tips []removalTip
	branchSHA := ""
	if branchExists(t.Repo, t.Branch) {
		branchSHA, _ = git(t.Repo, "rev-parse", "refs/heads/"+t.Branch)
		tips = append(tips, removalTip{
			subject:  t.Branch,
			ref:      t.Branch,
			isBranch: true,
			tail: fmt.Sprintf("`git -C %s worktree remove %s && git -C %s branch -D %s`",
				AbbrevHome(t.Repo), AbbrevHome(t.Path), AbbrevHome(t.Repo), t.Branch),
		})
	}
	// `head != branchSHA` and not "is the HEAD detached": what matters is
	// whether the branch tip above already accounted for this commit, and
	// when the two are the same commit it did — so this arm is the detached
	// case and only it, the same no-op treeState's fix is over a tree whose
	// HEAD is on its own branch.
	if head, ok := workHead(t); ok && head != branchSHA {
		tips = append(tips, removalTip{
			subject: fmt.Sprintf("%s in %s", abbrevSHA(head), AbbrevHome(t.Path)),
			ref:     head,
			// landed()'s cure, in landed()'s words (offBranchCure): this
			// work is off the session branch, so landing the branch would
			// not carry it and a retire afterwards takes it. Putting the
			// tree back on its branch is what puts the work where the next
			// pass can land it.
			tail: fmt.Sprintf("the tree's HEAD is off %s, so landing the branch would not carry it — `%s` names it first",
				t.Branch, offBranchCure(t)),
		})
	}
	return tips
}

// heldByTip is RemoveSessionTree's refusal asked of ONE tip: nil when this
// tip is the last copy of nothing, and the refusal itself when it is not.
// redundant is the licence to force the ref away — every commit measured by
// patch-id AND the base holding the bytes, or a ref posse owns already
// reaching this tip — and it is only ever true of a tip nothing would lose.
func heldByTip(t *SessionTree, tip removalTip) (redundant bool, err error) {
	n, err := git(t.Repo, "rev-list", "--count", t.Base+".."+tip.ref)
	if err != nil {
		return false, err
	}
	if n == "0" {
		return false, nil
	}
	// THE ONE ARM THAT IS NOT ABOUT THE BASE (ADR 0058's 2026-09-06
	// amendment, ranger-base-qz3cr). Everything below asks whether the BASE
	// accounts for these commits, and answers no for the class that class is
	// defined by — a landing recorded by git's `-x` trailer or paired by
	// identity, which is somebody's decision and not a measurement of what
	// it kept. This asks a different question: is anything OTHER than this
	// tip already keeping these commits? A ref under retiredTipPrefix is,
	// and it is posse's own, written under the launcher lock immediately
	// before the removal that reads it here (keepRetiredTip). So the licence
	// is the ref and never the decision — which is exactly what the
	// amendment decided and what every sentence below still says.
	//
	// It is asked of EACH tip and not of the tree, so v2rj7's shape is kept
	// unchanged: a worktree HEAD holding a commit its branch does not reach
	// is not reachable from a ref written at the branch tip, so this arm is
	// silent about it and the refusal below is the answer.
	if reaches(t.Repo, retiredTipRef(t.Branch), tip.ref) {
		return true, nil
	}
	eq := equivalentOnBase(t.Repo, t.Base, tip.ref)
	switch {
	case measuredOnBase(eq):
		// Patch-id said the base holds these patches. It did NOT say the
		// base holds these bytes — it normalises whitespace — and it is the
		// bytes that are about to be deleted (ranger-base-x8jp). Two
		// instruments answer that and either licenses (baseHoldsBytes, ADR
		// 0058's 2026-09-06 amendment); the refusal names both halves it
		// does not have.
		held, lost, unpaired, err := baseHoldsBytes(t.Repo, t.Base, tip.ref)
		if err != nil {
			return false, err
		}
		if !held {
			return false, Die("%s is ahead of %s by %s commit(s) git calls equivalent by patch-id (%s), but patch-id normalises whitespace, %s has no whitespace-exact twin on %s and %s does not hold its bytes for %s — so it is still the last copy of that content and is not removed here; read `git -C %s diff %s %s -- %s`, then %s",
				tip.subject, t.Base, n, strings.Join(equivNotes(eq), ", "), unpaired, t.Base, t.Base, strings.Join(lost, " "),
				AbbrevHome(t.Repo), t.Base, tip.ref, strings.Join(lost, " "), tip.tail)
		}
		return true, nil
	case len(eq) > 0:
		only := unmeasured(eq)
		return false, Die("%s is ahead of %s by %s commit(s), %d of which have no record of landing beyond %s (%s) — that is somebody's decision or an identity match, not a measurement of what the landing kept, so it is still the last copy of those patches and is not removed here; compare them, then %s",
			tip.subject, t.Base, n, len(only), unmeasuredEvidence(eq), strings.Join(only, ", "), tip.tail)
	default:
		return false, Die("%s has %s commit(s) not on %s — not removed; %s", tip.subject, n, t.Base, tip.tail)
	}
}

// treeHolds is what removing this session tree would take that nothing else
// holds — "" when a removal takes nothing at all. It is RemoveSessionTree's
// unforced refusal above asked as a QUESTION rather than performed as an
// act, over the same two records and the same tips, and it fails closed on
// every question it cannot answer.
//
// Its wording is the reap's and not the refusal's: three callers now ask it
// (the reap before it kills, residueHolds; ADR 0058's retire before the
// landing sweep removes anything; and `posse worktrees --retire`), and all
// three are printing one clause inside a longer sentence, where
// RemoveSessionTree is writing the whole refusal a human acts on. What must
// not drift is the ANSWER, and TestRetireGuardsSeeADetachedTreesWork holds
// the two to it over one fixture per shape.
//
// The tips are removalTips' — the branch, and the tree's own HEAD when that
// is a different commit (ranger-base-v2rj7). `<base>..<branch>` is ZERO over
// a detached worktree, which is how a container-tier session is launched on
// purpose, so asking the branch alone answered "nothing held" over the whole
// of such a session's committed work.
func treeHolds(t *SessionTree) string {
	if dirty := dirtyPaths(t.Path); len(dirty) > 0 {
		return fmt.Sprintf("%s has uncommitted work (%s)", AbbrevHome(t.Path), dirtyList(dirty))
	}
	tips := removalTips(t)
	if len(tips) == 0 {
		// Retired already — `posse worktrees --land` or a kill that landed
		// took the branch, and neither a branch nor a tree HEAD is the last
		// copy of nothing.
		return ""
	}
	// A repo with no base cannot be asked at all — the same unanswerable
	// question RemoveSessionTree refuses over, and it is one fact about the
	// tree rather than one per tip.
	if t.Base == "" {
		return fmt.Sprintf("what %s holds beyond %s cannot be counted", tips[0].subject, orDetached(t.Base))
	}
	for _, tip := range tips {
		n, err := git(t.Repo, "rev-list", "--count", t.Base+".."+tip.ref)
		if err != nil {
			return fmt.Sprintf("what %s holds beyond %s cannot be counted", tip.subject, orDetached(t.Base))
		}
		if n == "0" {
			continue
		}
		if eq := equivalentOnBase(t.Repo, t.Base, tip.ref); measuredOnBase(eq) {
			held, lost, unpaired, err := baseHoldsBytes(t.Repo, t.Base, tip.ref)
			switch {
			case err != nil:
				// Unreadable is a keep, and it keeps for the reason below:
				// what this tip holds could not be established.
			case held:
				continue
			default:
				// THE ONE ARM THAT NEEDED ITS OWN SENTENCE (ADR 0058 D3).
				// Patch-id said the base holds these patches; it did not say
				// the base holds these BYTES, because it normalises
				// whitespace (ranger-base-x8jp), and heldByTip above writes
				// a whole paragraph about exactly that. This function used
				// to flatten it to the generic count below — the same words
				// a plain strand gets — which was survivable while the only
				// reader was a reap line, and stopped being so when D3 put
				// this sentence in the LISTING one line under treeState's
				// "nothing unlanded (… as an equivalent patch on main)".
				// Two answers about one tree from one pass, and the operator
				// with no way to tell which of them was the careful one.
				// MEASURED 2026-09-06 on this box: three trees on the board
				// read exactly that way.
				return fmt.Sprintf("%s's %s commit(s) are on %s as equivalent patches, but patch-id normalises whitespace, %s has no whitespace-exact twin there and %s does not hold their bytes for %s",
					tip.subject, n, orDetached(t.Base), unpaired, orDetached(t.Base), strings.Join(lost, " "))
			}
		}
		return fmt.Sprintf("%s holds %s commit(s) %s does not", tip.subject, n, orDetached(t.Base))
	}
	return ""
}

// warnw is the io.Writer fallback these helpers share: nil means stderr, the
// same contract HerdrBackend.Warn has.
func warnw(w io.Writer) io.Writer {
	if w == nil {
		return os.Stderr
	}
	return w
}

// ─── seeing what has not landed, and finishing it ───────────────────────────

// mainCheckoutsOf is every distinct main checkout the given dirs name, in
// the order they name them. Shared by the two readers that need repos and
// not trees: the session walk below, and the merge-back pin prune, which
// must reach a repo whose session trees have all been retired
// (ranger-base-m3195) and so cannot derive its repos from them.
func mainCheckoutsOf(dirs []string) []string {
	var out []string
	seen := map[string]bool{}
	for _, dir := range dirs {
		repo, ok := MainCheckout(ExpandTilde(dir))
		if !ok || seen[repo] {
			continue
		}
		seen[repo] = true
		out = append(out, repo)
	}
	return out
}

// SessionTreesIn finds every session worktree of the given repos. It reads
// GIT, not the meta dir, on purpose: a kill that could not land its work
// removes the session's meta and leaves the tree standing, so the one record
// that survives every path is the one git keeps.
//
// A DETACHED tree is one of ours too (ranger-base-t4f1). `worktree list
// --porcelain` prints `detached` where it would have printed `branch
// refs/heads/…`, so keying on that line alone dropped every container-tier
// session's tree out of the landing sweep, `posse worktrees` and the merge
// — over exactly the sessions whose work is in the tree and not on the
// branch. The name is recoverable without it: a session tree's directory IS
// its session name (SessionTreePath), and the branch is derivable from the
// name alone (SessionBranch), which is the property that already lets a kill
// find the branch with nothing but the meta.
//
// Confirmed against the repo rather than assumed from the path, so a
// stranger's worktree that happens to sit at `…/posse-something` is not
// claimed as a session. The residual, stated: a detached tree whose branch
// somebody deleted is invisible here — git refuses `branch -D` for a branch a
// worktree has CHECKED OUT, and a detached tree has none, so that guard is
// gone with it. It is the shape landed() reports when the sweep does reach it
// ("no branch here reaches it"), and there is nothing in the porcelain that
// separates such a tree from any other detached worktree.
func SessionTreesIn(dirs []string) ([]*SessionTree, error) {
	var out []*SessionTree
	for _, repo := range mainCheckoutsOf(dirs) {
		base := repoBranch(repo)
		list, err := git(repo, "worktree", "list", "--porcelain")
		if err != nil {
			return nil, err
		}
		path, branch := "", ""
		flush := func() {
			// A LAUNCHER TREE IS NOT A SESSION TREE (launchertree.go). The
			// launcher cuts detached worktrees of this repo for its own
			// steps — ADR 0088's landed check, and the landing's replay —
			// and they transit `<common>/worktrees/` like any other linked
			// worktree, so this listing sees them. They are detached and
			// their directory is named `tree`, which is the recovery below:
			// MEASURED 2026-12-27 — with a branch `posse/tree` in the repo,
			// a live landed-check tree was claimed as a session tree and
			// reported "nothing unlanded", which is a tree the retire sweep
			// offers to remove while the check is reading it. Skipped by
			// the marker beside it and not by its path, because nothing in
			// this function knows posse's state dir.
			if isLauncherTree(path) {
				return
			}
			if path != "" && branch == "" && resolveExisting(path) != resolveExisting(repo) {
				// Never the main checkout itself: it appears in this listing
				// too, and a detached one would otherwise be claimed as a
				// session tree whenever `posse/<repo basename>` happens to be
				// a branch.
				if b := SessionBranch(filepath.Base(path)); branchExists(repo, b) {
					branch = b
				}
			}
			if path != "" && strings.HasPrefix(branch, "posse/") {
				// Each tree's own base: they need not agree, and after an
				// operator branch switch none of them is today's HEAD.
				out = append(out, &SessionTree{
					Repo: repo, Path: path, Branch: branch,
					Base: baseOf(repo, branch, base), Bead: beadOf(repo, branch),
				})
			}
		}
		for _, ln := range strings.Split(list, "\n") {
			switch {
			case strings.HasPrefix(ln, "worktree "):
				flush()
				path, branch = strings.TrimPrefix(ln, "worktree "), ""
			case strings.HasPrefix(ln, "branch "):
				branch = strings.TrimPrefix(strings.TrimPrefix(ln, "branch "), "refs/heads/")
			}
		}
		flush()
	}
	return out, nil
}

// ListSessionTrees prints every session worktree, what each still holds,
// and what is going to happen to it.
//
// THE LAST LINE OF EACH ENTRY IS ADR 0058 D3, and it replaces a promise.
// This listing used to end at treeState — "nothing unlanded", its one phrase
// for a tree that is safe to retire — and leave the acting to a sentence
// addressed to "a human". MEASURED 2026-09-05: 38 of the 70 trees standing
// in ~/src/posse were dead, clean, closed and fully landed, and no human had
// ever run the command that sentence was pointing at. So it now says which
// of the four facts is holding this tree and which pass will take it, in the
// predicate's own words (RetireAsk.clause, retire.go) — the same words the
// sweep and `--retire` print, because a listing that answers the question
// with a lookalike is how two surfaces drift.
//
// THE TWO QUESTIONS STAY TWO LINES, because they are two questions.
// treeState answers what would be LOST by removing this tree, which is a
// fact about git alone; the clause answers whether anything WILL remove it,
// which needs the store of record, herdr and the dial. They agree on the
// common tree and they are not the same answer — a tree with nothing
// unlanded is kept by a live session, and a tree holding work is kept by
// fact 2 whatever herdr says.
func ListSessionTrees(w io.Writer, dirs []string, r *RetireAsk) error {
	trees, err := SessionTreesIn(dirs)
	if err != nil {
		return err
	}
	if len(trees) == 0 {
		fmt.Fprintln(w, "no session worktrees")
		return nil
	}
	for _, t := range trees {
		fmt.Fprintf(w, "%s\n  %s → %s  ·  %s\n  %s\n",
			t.Branch, AbbrevHome(t.Path), orDetached(t.Base), treeState(t), r.clause(t))
	}
	return nil
}

// LandSessionTrees merges every session branch that will land. It is the
// catch-up for the one case the kill defers: `posse kill` takes the launcher
// lock without waiting so the cockpit cannot freeze on it, and a kill that
// lost that race leaves a merged-nothing tree with its meta already gone
// (rangerhq-09o2).
//
// It MERGES and never removes, and that restraint is still the point HERE:
// this reads git and nothing else, so it cannot tell a tree whose session
// ended from one a persona is working in right now, and removing the second
// would destroy live work.
//
// What changed under it is who else may remove one (ADR 0058). The sentence
// this paragraph used to end with — "a tree it leaves reading `nothing
// unlanded` is one a human can retire" — was read for two weeks as a design
// intent and MEASURED 2026-09-05 to have made the trees permanent: 70
// standing, 38 of them dead, clean, closed and fully landed, and no human
// had ever run the command it was pointing at. The retire went to the one
// site that holds more than git — the landing sweep, which reads the bead
// fresh, asks herdr, and takes the launcher lock (landsweep.go, retire.go).
// A tree this command leaves reading "nothing unlanded" is one the next pass
// takes when its session is provably gone and nobody has written to it since;
// `posse worktrees --retire` is the human's run of that same predicate. This
// function is unchanged by any of it, and `--force` here still stands down
// the branch-record gate and nothing else.
//
// The whole sweep runs under one launcher lock (ADR 0011 §1), taken blocking
// — this is a command a person ran and waiting is the honest thing for it to
// do.
//
// It READS THE BEAD RECORD FIRST, and a tree holding work that no record
// accounts for is reported and not landed unless force says otherwise
// (ranger-base-atxe). It used to merge every tree unconditionally, which is
// the one thing in this file that could put stale work back on the operator's
// branch: measured in the field on a session tree whose single commit
// 6217c9f is byte-identical to 2418bde already on main — re-landed by
// hand under another bead id, so no patch-id and no `-x` trailer connects the
// two and equivalentOnBase cannot see it. A blind pass would have replayed
// 778 stale lines onto main or conflicted trying, and the listing paired with
// it said only "1 commit(s) not on main" — true, and no help at all in
// telling that tree from a real strand.
//
// The record is branch.<branch>.posseBead (beadKey), the same one
// landClosedTrees refuses to guess past. Empty is not "nothing to answer
// for": a crew session's tree has no bead by design, and so does every tree
// cut before the stamp landed. Both are legitimate and both still get the
// refusal, because from git alone they are indistinguishable from the vojc
// shape — force is the operator saying which one it is.
//
// IT IS THE ONE LANDING SITE THAT FILES NO BEAD, decided rather than
// overlooked (ranger-base-5nf8m). The other three — the judged close
// (mergeBack), the sweep (landsweep.go) and the kill (noteUnlandedOnKill) —
// write a blocked merge and a dirty tree onto the bead because nobody is
// watching them; this one is a command a HUMAN just ran and is reading the
// output of, which is the whole thing a handoff bead exists to substitute
// for. It also could not file honestly as it stands: it never asks bd for a
// status — the gate reads the BRANCH record, and `--force` waives even that
// — so it cannot tell a closed bead's strand from an open bead's branch that
// simply will not fast-forward yet, and a P1 at a persona still working in
// that tree is a false handoff. Filing here would mean a `bd show` per tree,
// to tell the operator in a bead what the terminal in front of them already
// says.
func LandSessionTrees(w io.Writer, a *App, dirs []string, force bool) error {
	trees, err := SessionTreesIn(dirs)
	if err != nil {
		return err
	}
	if len(trees) == 0 {
		fmt.Fprintln(w, "no session worktrees")
		return nil
	}
	lock, err := lockLaunches(a, w)
	if err != nil {
		return err
	}
	defer lock.Release()
	// ADR 0088 D1/D2's landed check, over whatever this command lands. It is
	// scheduled and joined AFTER the loop and after the lock is dropped, and
	// both halves of that are deliberate: outside the lock because D2 says
	// so, and outside the loop because this writer is a plain one — the run
	// loop is another goroutine, and the dispatcher's serialized writer has
	// no equivalent here. Coalescing makes the two forms identical anyway:
	// five trees landed into one repo are one question about the tip they
	// leave behind.
	landed, moved := newLandedChecker(a, w), map[string]*SessionTree{}
	for _, t := range trees {
		if why := unaccountedFor(t, force); why != "" {
			fmt.Fprintf(w, "◑ %s\n", why)
			continue
		}
		o, err := MergeSessionWork(a, t)
		if o.Merged && o.Commits > 0 {
			moved[t.Repo] = t
		}
		switch {
		case err != nil:
			fmt.Fprintf(w, "⚠ %s not landed: %v\n", t.Branch, err)
		case len(o.Equivalent) > 0:
			fmt.Fprintf(w, "≡ %s\n", o.EquivalentNote())
		case o.Merged && o.Commits == 0:
			fmt.Fprintf(w, "· %s had nothing to land\n", t.Branch)
		case o.Merged:
			fmt.Fprintf(w, "⤴ %s %d commit(s) onto %s\n", t.Branch, o.Commits, t.Base)
		default:
			fmt.Fprintf(w, "⚠ %s did NOT reach %s: %s\n", t.Branch, orDetached(t.Base), o.Reason)
		}
		if note := o.RegeneratedNote(); note != "" {
			fmt.Fprintf(w, "⟳ %s\n", note)
		}
		if o.LandCheckWarning != "" {
			fmt.Fprintf(w, "⚠ %s\n", o.LandCheckWarning)
		}
		if o.SessionWarning != "" {
			fmt.Fprintf(w, "⚠ %s\n", o.SessionWarning)
		}
		if len(o.Dirty) > 0 {
			fmt.Fprintf(w, "  %d uncommitted path(s) stay in %s\n", len(o.Dirty), AbbrevHome(t.Path))
		}
	}
	lock.Release() // idempotent; the deferred one above covers the returns inside the loop
	for _, t := range moved {
		landed.Schedule(t.Repo, t.Base)
	}
	// Joined here for the reason the dispatch pass joins its own: this
	// command's process exits when it returns, and a caged `make` left
	// running past that is an unmarked orphan (AGENTS.md).
	landed.Wait()
	return nil
}

// unaccountedFor is `--land`'s gate: the sentence to print INSTEAD of
// landing, or "" when this tree may be landed. Asked of the branch record
// (beadKey), never of the branch name — SessionForBead joins persona, repo
// and bead with '-' and all three contain it, so parsing it back out is a
// guess, and landsweep.go refuses to make it for the same reason.
//
// Only a tree with something to land is gated. Nothing ahead of the base is
// nothing to get wrong, and a base that cannot be read at all (detached HEAD,
// unreadable count) lands nothing either — MergeSessionWork says why in
// words, which is more use than this refusal would be.
//
// SOMETHING TO LAND IS ASKED OF THE TIP THIS PASS WOULD ACTUALLY TAKE
// (ranger-base-qihvt). `<base>..<branch>` is ZERO over a worktree whose HEAD
// is DETACHED, because a commit made there writes no ref and the branch is
// still where it was cut — and that is what a container-tier session is
// launched on ON PURPOSE, since a ref-less commit is what buys the `:ro`
// common dir (PrepareSessionHead, ranger-base-t4f1). That zero opened this
// gate, and the merge behind it SPLICES a designed detach's work back onto
// the branch before it counts anything (spliceDetachedWork) — so the whole of
// such a session's work went onto the operator's branch with no record
// accounting for it, ADR 0006's rule waived silently by asking a tip the work
// is not on. MEASURED 2026-09-05: a stamped detached tree, one commit, no
// bead record, this gate "" and `⤴ 1 commit(s) onto main` under it.
//
// BOTH tips and not the head instead, nothingToLand's reason
// (ranger-base-vavx2): a branch holding a commit its own worktree walked away
// from is landable work the head does not reach, and a splice this gate
// cannot see refused leaves MergeSessionWork counting the branch anyway. The
// branch is asked FIRST because the sentences here are the branch's — `git
// log <base>..<branch>` is true of a commit on the branch and of nothing
// else — and the head is asked only when the branch has nothing.
//
// The head arm is asked of a tree posse detached ON PURPOSE and no other,
// which is the whole of what this gate can lose. An ACCIDENTAL detach gets no
// splice, so a land takes nothing from it and there is nothing here to refuse;
// landed() answers that tree in a sentence carrying the `git checkout -B` cure
// (offBranchCure), and a refusal here would only displace it with a worse one.
//
// The SENTENCE names the tip as well, or it sends the operator to read a log
// that is empty (ranger-base-3nn9c: the gate and the sentence are two
// questions). What changes for a designed detach is WHERE the commits are to
// be read, not the cure — `--land --force` is still it, because posse runs
// the `branch -f` itself, which is how this work became landable at all.
//
// The GATE asks the record and the SENTENCE says what the tree holds, and
// they are two questions (ranger-base-3nn9c). The refusal used to answer the
// first and then assert the second from a sha count alone — "holds N
// commit(s) not on main … NOT landed" — over a branch the listing beside it
// called nothing unlanded, because ahead by sha is not ahead by work
// (ranger-base-hk02). Both sentences were printed about the same tree by the
// same pass, and the false one sent the operator to --force for work that
// does not exist: --force there lands nothing either, because
// MergeSessionWork answers the same equivalence and reports ≡ instead of
// merging. So the gate still holds on every arm — no record accounts for this
// tree and that is the whole of ADR 0006's rule — and equivalentOnBase, the
// one call treeState already makes, says which of the three true things to
// say about it.
func unaccountedFor(t *SessionTree, force bool) string {
	if force || t.Bead != "" {
		return ""
	}
	tip, where := t.Branch, ""
	look := fmt.Sprintf("git log %s..%s", t.Base, t.Branch)
	n, ok := unlandedCount(t)
	if !ok || n == 0 {
		head, detached := splicedTip(t)
		if !detached {
			return ""
		}
		if n, ok = unlandedAhead(t, head); !ok || n == 0 {
			return ""
		}
		tip = head
		where = fmt.Sprintf(" (on the tree's detached HEAD %s, not on the branch — a land splices them onto it first)", abbrevSHA(head))
		look = fmt.Sprintf("git -C %s log %s..HEAD", AbbrevHome(t.Path), t.Base)
	}
	eq := equivalentOnBase(t.Repo, t.Base, tip)
	switch {
	case measuredOnBase(eq):
		// Every commit is a measured patch-id match on the base: nothing is
		// being lost, which is the only thing this gate protects. Refused
		// still — the record is what it asked and the record is silent — but
		// there is nothing here to land and nothing --force could add.
		//
		// AND IT SAYS WHO RETIRES IT, which used to be "a human can retire
		// the tree" (ADR 0058 D3). That clause was the whole of posse's
		// instruction to anybody about these trees and it was addressed to
		// nobody: MEASURED 2026-09-05, 38 dead landed trees standing and
		// not one of them ever taken. It is not replaced by "the next pass
		// takes it" either, because this arm is a tree NO RECORD ACCOUNTS
		// FOR — the one population fact 1 keeps forever (ADR 0006, D4). So
		// the ADR 0006 sentence stands unchanged and the tail now says what
		// follows from it.
		//
		// AND IT ASKS dirtyPaths BEFORE IT SAYS SO (ranger-base-vy6hc). This
		// is the only arm that ends by pointing at an act, and the act it
		// points at is the one RemoveSessionTree refuses over a dirty tree
		// before it asks anything else. The `--land` pass prints this
		// sentence and `continue`s, so it never reaches the "N uncommitted
		// path(s) stay in …" line it prints for every tree it does land —
		// leaving this the one surface about that tree that named nothing to
		// lose, while the listing beside it named the path and the retire
		// declined. Same call treeState makes, same words RemoveSessionTree
		// refuses in, so the three cannot disagree.
		refusal := fmt.Sprintf("%s holds %d commit(s) not on %s by sha%s and no record says which bead — but every one of them is already on %s as an equivalent patch (%s), so nothing here is unlanded; %s",
			t.Branch, n, t.Base, where, t.Base, strings.Join(equivNotes(eq), "; "), noRecordKeeps)
		if d := dirtyPaths(t.Path); len(d) > 0 {
			refusal += fmt.Sprintf(", and that retire is refused while %s has uncommitted work (%s)", AbbrevHome(t.Path), dirtyList(d))
		}
		return refusal
	case len(eq) > 0:
		// No measurement of content: somebody's decision that this landed
		// (the -x trailer), or an identity match on a replay. Neither says
		// what the resolution kept. Not landed and not settled either — the
		// same answer RemoveSessionTree gives before it declines to delete
		// this shape, and the clause names which of the two it has.
		return fmt.Sprintf("%s holds %d commit(s) not on %s by sha%s and no record says which bead — %s; compare (`%s`) before retiring the tree",
			t.Branch, n, t.Base, where, unmeasuredClause(eq, t.Base), look)
	}
	return fmt.Sprintf("%s holds %d commit(s) not on %s%s and no record says which bead — NOT landed; look at it (`%s`) and `posse worktrees --land --force` when you want it",
		t.Branch, n, t.Base, where, look)
}

// splicedTip is the tip MergeSessionWork would count for this tree that its
// BRANCH is not already at: the HEAD of a tree posse detached ON PURPOSE,
// which the merge splices back onto the branch before it counts anything
// (spliceDetachedWork, THE SPLICE). ("", false) for every other shape — a
// tree whose HEAD is on its own branch, a tree that is gone, and an
// ACCIDENTAL detach, whose work no splice will move and no land can take.
//
// No guard here for a head the branch has already reached: the only caller
// asks this after the BRANCH's own count came back zero or unreadable, and a
// head the branch is at counts the same as the branch did.
func splicedTip(t *SessionTree) (string, bool) {
	if !launchedDetached(t.Repo, t.Branch) {
		return "", false
	}
	return treeDetachedHead(t.Path)
}

// treeState is the one phrase that says whether anything would be lost by
// removing this tree — the only question the listing exists to answer.
//
// It names the bead alongside the count because the count alone was the
// operator's whole basis for running `--land`, and "1 commit(s) not on main"
// is true of a strand and of an already-re-landed duplicate alike
// (ranger-base-atxe). Which bead the work belongs to is the difference, and
// it is one git config read away.
//
// IT ASKS THE TREE'S TIP, NOT THE BRANCH'S (ranger-base-d8o6). Every other
// surface that decides anything about this tree asks workHead — landed()
// says why in its own words, "the branch is not always where the work sits"
// — and the listing asked `<base>..<branch>` alone. That is zero over a
// worktree whose HEAD is DETACHED, which is not an accident and not rare: a
// caged session is launched detached on purpose, because on a detached HEAD
// a commit writes no ref and that is what buys the `:ro` common dir
// (PrepareSessionHead, ranger-base-t4f1). So the listing printed "nothing
// unlanded" — its one phrase for a tree that is safe to retire — over the
// whole of such a session's work, while MergeSessionWork on the same tree
// answered that the work "is on neither" and named the cure that rescues it
// (offBranchCure, a `branch -f` then). Two answers from one binary about one
// tree, the operator-facing one wrong, which is this bead's other half (ranger-base-dybv is the same
// blindness fixed at the merge, and this is the listing beside it). Asking
// workHead changes nothing for a tree whose HEAD is on its branch — the two
// tips are the same commit — so the fix is the detached case and only it.
func treeState(t *SessionTree) string {
	var parts []string
	head, hasWork := workHead(t)
	n, countErr := "", error(nil)
	if t.Base != "" && hasWork {
		n, countErr = git(t.Repo, "rev-list", "--count", t.Base+".."+head)
	}
	if t.Base == "" {
		parts = append(parts, "repo HEAD is detached — cannot say what is unmerged")
	} else if countErr != nil {
		// A count git would not give is not zero (ranger-base-xcucy): a
		// seat's own object store holds commits the shared one lacks until
		// it is imported, and over those `rev-list` exits 128. This line used
		// to fall through to "nothing unlanded", the listing's phrase for a
		// tree safe to retire, over exactly that work (design
		// ranger-base-dvw0w D3: unknown fails toward keeping work).
		parts = append(parts, fmt.Sprintf("what %s holds beyond %s cannot be counted (%s)", abbrevSHA(head), t.Base, gitSaid(countErr)))
	} else if hasWork && n != "0" {
		// Ahead by sha is not ahead by work (ranger-base-hk02): the count
		// alone reads the same for a strand and for a branch RemoveSessionTree
		// is about to delete on the next pass. equivalentOnBase is the same
		// question RemoveSessionTree asks before it deletes, and
		// MergeSessionWork before it reports — the listing wants that answer
		// too, not just the sha count.
		eq := equivalentOnBase(t.Repo, t.Base, head)
		switch {
		case measuredOnBase(eq):
			// Every commit is a measured patch-id match on the base. This
			// comment used to go on "…the same fact that lets
			// RemoveSessionTree delete it unattended", and that has not been
			// the fact since ADR 0058's 2026-09-06 amendment landed
			// (ranger-base-06y60): the ACT needs the base to hold the BYTES
			// as well, measured by the blob walk or by a whitespace-exact
			// twin, because patch-id normalises whitespace. 06y60 amended the
			// two sibling comments that said only the blob licenses and left
			// this one, which made the stronger claim (ranger-base-bbl6r
			// finding 5).
			//
			// So this line prints "nothing unlanded" over a tree
			// RemoveSessionTree then REFUSES, and does today: a hand landing
			// that only re-indented is patch-id equivalent while the branch
			// still holds the last copy of those exact bytes. What keeps the
			// entry honest is the SECOND line and not this one — ADR 0058 D3,
			// RetireAsk.clause reaching treeHolds, which says the base has no
			// whitespace-exact twin and does not hold the bytes for the paths
			// it names. Both directions are pinned in verbatimtwin_test.go, so
			// the day the two lines stop disagreeing in that shape, or the
			// second one stops carrying the careful sentence, something says
			// so. Narrowing what THIS line prints is a change to the
			// operator's screen and belongs to whoever revisits D3, not to a
			// comment fix.
			//
			// No off-branch clause below this arm, and it would be false if
			// there were: the base holds these patches whatever ref does or
			// does not name them.
			parts = append(parts, fmt.Sprintf("nothing unlanded (%s)", strings.Join(equivNotes(eq), "; ")))
		case len(eq) > 0:
			// No measurement of content: the -x trailer, or an identity match
			// on a replay. Neither says what a by-hand resolution kept, so
			// RemoveSessionTree still refuses to delete here — the listing
			// should not read as settled either.
			parts = append(parts, fmt.Sprintf("%s commit(s) not on %s by sha, %s — compare before retiring", n, t.Base, unmeasuredClause(eq, t.Base)))
			parts = appendOffBranch(parts, t, head)
		default:
			who := "no record says which bead"
			if t.Bead != "" {
				who = "for " + t.Bead
			}
			parts = append(parts, n+" commit(s) not on "+t.Base+", "+who)
			parts = appendOffBranch(parts, t, head)
		}
	}
	if d := dirtyPaths(t.Path); len(d) > 0 {
		parts = append(parts, fmt.Sprintf("%d uncommitted path(s)", len(d)))
	}
	if len(parts) == 0 {
		return "nothing unlanded"
	}
	return strings.Join(parts, ", ")
}

// appendOffBranch adds the second half of the count treeState just printed:
// WHERE that work is, when it is not on the session branch. The count alone
// sends an operator to `posse worktrees --land`, and landing moves the
// BRANCH — over a detached tree that lands nothing and says so, and a retire
// afterwards takes the commits with it.
//
// It is landed()'s sentence compressed to a listing's width, keeping the cure
// it prescribes (offBranchCure): the two surfaces are reporting the same fact
// and the cure is the same one, and a listing that names the problem without
// it is a line the operator has to take to a second tool.
//
// ONE sentence where landed() has two, because its second cannot happen
// here. That one answers a tree NO branch reaches, and this listing never
// holds such a tree: SessionTreesIn emits a tree only with a `posse/` branch
// that EXISTS — it says so where it recovers the name of a detached one, and
// names a branchless detached tree as its own stated residual, invisible
// here entirely. An arm for it would be a sentence no fixture built through
// ListSessionTrees could reach.
//
// Reached only from the arms where something is genuinely unlanded. A
// measured equivalence is on the base whatever ref does or does not name it,
// so there is nothing there for a missing ref to lose.
func appendOffBranch(parts []string, t *SessionTree, head string) []string {
	if reaches(t.Repo, t.Branch, head) {
		return parts
	}
	return append(parts, fmt.Sprintf("on the tree's detached HEAD (%s) and not on %s, so landing the branch would not carry it — `%s` first",
		abbrevSHA(head), t.Branch, offBranchCure(t)))
}
