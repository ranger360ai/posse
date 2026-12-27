package posse

// A SESSION BRANCH CARRYING A CREDENTIAL SHAPE DOES NOT BECOME main's
// (ranger-base-ydtaz, from the incident on ranger-base-w8f5j).
//
// WHAT WAS UNGATED. Every landing gate on MergeSessionWork's path asks about
// the SHAPE of a landing — can the base take it, is the branch's work in the
// shared store, does it touch the constitution, does the replayed tip still
// compile (ADR 0087). Not one of them read a line of what the branch adds. So
// a seat commit carrying a credential literal fast-forwarded onto main with
// every gate green, and the next push of main would have put it on a public
// remote, where rotation is the only fix and no attacker is needed: a seat's
// own mistake is enough.
//
// MEASURED on the incident commit, 869413b5: its author and committer times
// are identical, so nothing rewrote it — it landed through the UNREPLAYED
// fast-forward arm, which `scripts/posse-land-check` does not run on at all
// (ADR 0087 D2 and its "check the first fast-forward arm too" Alternative).
// 50 of main's last 300 commits are unreplayed on the same reading. That is
// why this gate is here and not in the land check: a scan inside the repo's
// own check would be a scan 17% of landings never reach, and it would have
// missed the one commit it was filed for.
//
// WHAT RUNS, and it is nothing new: memoryCredShapes and
// firstCredShapeInDiff, the table and the diff reader ADR 0029's memory
// landing has used since ranger-base-vd1bo (memoryland.go). Persona memory
// and a work branch are the same question asked of two diffs — "do the lines
// this commit ADDS carry a credential shape" — and the table is the one that
// has been measured, widened and held to a corpus. A second spelling of it
// here, in this package or in shell, would be a second thing to keep in step
// by hand, which is how the narrower copy goes quietly out of date while
// both look authoritative.
//
// ADDED LINES AND NOT THE TREE, which is scanMemoryChanges's load-bearing
// choice one domain over and is load-bearing here for a second reason.
// MEASURED 2026-12-26 over this tree: the shape table matches 107 lines in
// 30 tracked files, nearly all of them test fixtures whose SUBJECT is a
// credential shape — so a whole-tree scan would refuse every landing
// forever. Over the ADDED lines of main's last 600 commits it matches 3
// (da79a784, 64346298, a9fe894f), each a planted fixture in a test.
//
// AND THOSE THREE ARE WHY THERE IS NO ALLOW LIST. One refused landing per
// 200 commits is a diff for the operator to read, and scripts/
// silent-reverts.allow's own header says why the excuse cannot be a pattern:
// a path glob is a standing statement about every future commit that touches
// that path, which nobody can make, and the thing it would excuse unread is
// this gate's whole subject. The remedy is constitutionLandRefusal's, which
// is the proven one in this file's neighbourhood: refuse, name what was
// found, and hand the operator the `log -p` that reads it and the
// `merge --ff-only` that lands it once they have. A human has then LOOKED at
// every credential-shaped line that reaches main, which is what the incident
// asked for.
//
// IT NEVER ECHOES WHAT IT MATCHED — scanMemoryChanges's rule, and here the
// reason is sharper than a terminal: o.Reason is embedded VERBATIM in a
// merge-back bead by noteMergeBlocked, and the bead graph is not where a
// suspected credential goes. firstCredShapeInDiff returns the shape's
// DESCRIPTION, the file and the new line number and never the bytes, so the
// refusal cannot print the value even by accident. That is also why this
// gate reports no length and no digest of it: the path and the line are what
// an operator opens, and every further field would be a value derivative
// travelling through a bead to save a reader one `log -p`.
//
// WHAT IT COSTS, paid on every landing attempt of both arms, inside the
// launcher lock: 31ms over a five-commit range (MEASURED 2026-12-26, this
// box, warm), against a median of 174 added lines per landing over main's
// last 40 (min 2, p90 834, max 1186). Against ADR 0087's 13-16s for the land
// check on the replay arm alone, it is not a cost this path can feel. The
// per-commit read that replaced the net diff (ranger-base-b2hcd) is the same
// order: 23-80ms against 22-72ms for the net diff over main's last 5
// commits, and 92-205ms against 45-101ms over its last 40 (MEASURED
// 2026-12-26, this box, warm, five runs each at a load average of 6-15).
//
// RESIDUALS, STATED. (1) A credential inside a BINARY blob is not seen: git
// prints `Binary files … differ` and no `+` line, so there is nothing for
// the table to read. (2) The diff is read whole into memory, as
// scanMemoryChanges's already is, bounded in practice by what a session
// commits and by nothing here. (3) The operator's own commits in the shared
// checkout never pass through this path, and neither does anything a push of
// main carries that main did not get from a landing — those are read at the
// PUSH instead, by the same reader (pushcredential.go, ranger-base-i4c9y).
// (4) The table is the table: a credential in no shape it knows lands
// exactly as it did before.
//
// AND ONE THAT WAS NOT STATED AND IS CLOSED (ranger-base-b2hcd): this gate
// first read the NET diff of base...tip, so a line one commit added and a
// later commit removed was in no diff it read, while the fast-forward put
// the carrying commit on the base for `log -p` and the next push to read —
// and the refusal's own "take it out of the branch" was that route.
// credentialOnBranch now reads every commit in the range, and the refusal
// says that a credential is rotated and the branch rewritten.
//
// AND (5), CLOSED (ranger-base-ckfau): the remerge that reads a merge ran in
// the repo, so it ran whatever merge driver the repo's config and attributes
// named, and a line that driver added re-merged to itself and was read by
// nothing — with the driver's command executed by the launcher on every
// landing. The log now runs in a git dir holding nothing of the repo's but
// its objects (credentialReadDir says how, and what that costs).

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// credentialOnBranch names the FIRST credential shape in the lines any
// commit of this branch adds — the commits a fast-forward would put on the
// base, read one at a time — as the shape's description, the file, the line
// number in that commit's tree and the commit that carries it; never the
// bytes.
//
// The error is constitutionOnBranch's second return in the shape this file
// can carry: a diff that cannot be READ is an obstacle, reported as such,
// and never waved through. `what == ""` with a nil error is the ordinary
// answer.
//
// IT RETURNS THE FACT AND NOT THE SENTENCE, which is landCheckGate's split
// and is enforced rather than preferred: mergereasonfloor_qa_test.go derives
// the class of merge refusals by parsing worktree.go alone and fails closed
// on a producer declared anywhere else, so the wording of both arms lives
// there (credentialLandRefusal, credentialDiffRefusal) and the mechanism
// lives here.
//
// EVERY COMMIT AND NOT THE NET DIFF (ranger-base-b2hcd). This read
// `diff base...tip`, the tree the branch adds up to — but a fast-forward
// does not land a tree, it lands COMMITS, and `git log -p` on the base reads
// every one of them. So a line one commit added and a later commit took back
// out was in no diff this gate read and on the base after a green landing;
// and since the refusal's own first remedy was "take it out of the branch",
// a seat that followed it with a new commit — AGENTS.md's own "correct a bad
// commit with a NEW one" — emptied the net diff and the next pass landed the
// carrying commit unread (MEASURED 2026-12-26 by ranger-base-z6o44's probe, both the
// overwrite and the delete arm). The subject is the commit, so each one is
// read: `log --patch base..tip`, with memoryDiff's flags, through the same
// firstCredShapeInDiff reader, one commit's diff at a time so the hit can
// name the commit that carries it.
//
// The two-dot RANGE, which selects the commit set the three-dot diff did:
// commits on the tip that the base cannot reach. A base that moved on
// carrying somebody else's credential-shaped fixture is not this branch's to
// answer for — constitutionOnBranch's reason — and neither is a commit of
// the base's that a seat merged into its branch, since that commit is
// reachable from the base and outside the range.
//
// MERGES ARE READ AS WHAT THE MERGE ITSELF ADDS (`--diff-merges=remerge`):
// the merge's tree against git's own re-merge of its parents. That is
// exactly the lines a conflict resolution or an "evil" merge introduces, and
// nothing either parent carried — which the range already reads, commit by
// commit, or the base already holds. A plain `log -p` shows a merge NO diff,
// and first-parent would re-read every line of main a seat merged in; one is
// a hole and the other refuses every branch that ever merged a fixture.
//
// `--root` because a branch may carry a root commit and `log.showRoot` is a
// setting; `--no-show-signature` because `log.showSignature` is another; the
// format is the marker alone, so no commit message reaches the reader. Every
// other flag is memoryDiff's, taken from memoryDiff itself so the hardened
// set stays written once.
//
// THE TIP IS THE CALLER'S AND IT IS THE BRANCH'S (ranger-base-jkbol), for the
// reason constitutionOnBranch's is and with the same measurement behind it:
// this read workHead, the WORKTREE's HEAD first, while a fast-forward lands
// the branch — so a seat that committed a credential literal and then stepped
// HEAD off that commit (`checkout --detach HEAD~1`, which is how a seat
// "undoes" one) diffed to zero added lines here and landed it. The retired
// tree workHead's second arm existed for is the same commit either way, a
// branch ref being what it fell back to.
//
// memoryDiff's argv and not a bare `diff`, because every setting that
// changes what a diff LOOKS like is an input to a credential check and each
// of them, alone, empties the scan while the landing still reports success
// (memoryDiff's own header prices all seven, measured). `--unified=0` beside
// them for the same reason scanMemoryChanges passes it: a context line is a
// line this branch did not add, and firstCredShapeInDiff's line counter only
// advances on `+`.
func credentialOnBranch(t *SessionTree, tip string) (what, file string, line int, commit string, err error) {
	if tip == "" {
		return "", "", 0, "", nil
	}
	return credentialInCommits(t.Repo, t.Base+".."+tip)
}

// credHit is one credential-shaped line a revision set adds: the shape's
// description, where to open it, and the commit that put it there. Never the
// bytes — this file's header says why, and a struct is the one place a field
// carrying them could be added without anybody noticing, so there is none.
type credHit struct {
	What, File string
	Line       int
	Commit     string
}

// credentialInCommits is credentialOnBranch's reader over any revision set
// git's log takes — `base..tip` for a landing, `<tip> ^<old> ^<each commit
// the destination advertises>` for a push (pushcredential.go,
// ranger-base-i4c9y, ranger-base-fejz6). One
// reader for both, so the two gates cannot come to disagree about what a
// commit adds. It is credentialHitsInCommits stopped at the first hit, which
// is the whole of what a LANDING needs: one refusal naming one line, and the
// operator reads the range (credentialLandRefusal, worktree.go).
func credentialInCommits(repo string, revs ...string) (what, file string, line int, commit string, err error) {
	hits, err := credentialHitsInCommits(repo, 1, revs...)
	if err != nil || len(hits) == 0 {
		return "", "", 0, "", err
	}
	return hits[0].What, hits[0].File, hits[0].Line, hits[0].Commit, nil
}

// credentialHitsInCommits reads a revision set once and returns the first
// `max` credential-shaped lines its commits add, oldest commit first and in
// diff order within each; max <= 0 returns EVERY hit.
//
// EVERY HIT IS THE PUSH GATE'S ANSWER (ranger-base-1zvn0). RunGatesPushScan
// took the first hit per ref, logged that one under the override and went on
// to the next REF, so a second credential-shaped line in the same range was
// never shown and never logged. The override is the EXPECTED route — about
// one fixture per 200 commits (credentialland.go's own measurement) — so the
// hit a human clears is the hit that hid the rest. The bound on the list is
// the bound on the diff: residual (2) above, what a session commits, and
// nothing here.
func credentialHitsInCommits(repo string, max int, revs ...string) ([]credHit, error) {
	rng := strings.Join(revs, " ")
	iso, ids, err := credentialReadDir(repo, revs)
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(iso)
	out, err := gitRawAs(iso, credentialReadEnv(iso), append([]string{"--git-dir", iso,
		"-c", "merge.default=text", "-c", "core.attributesFile=" + os.DevNull},
		credentialLog(append([]string{"--unified=0"}, ids...)...)...)...)
	if err != nil {
		return nil, err
	}
	if len(out) > 0 && !strings.HasPrefix(string(out), credLandCommitMark) {
		// Whatever came before the first marker would be read by nothing.
		return nil, fmt.Errorf("the log of %s did not start on a commit marker", rng)
	}
	var hits []credHit
	// Each commit's diff starts on a marker line the format writes and no
	// diff line can begin with: git prefixes every content line with one of
	// ` `, `+`, `-`, and every header line it writes with a keyword of its
	// own. Read oldest first (`--reverse`), so the commit named is the one
	// that put the line there.
	//
	// The marker line carries the parents too, for the one commit shape
	// remerge cannot read: git documents it for TWO-parent merges, and an
	// octopus shows no diff of its own at all. An octopus on a session
	// branch is something no seat has ever made, so it is not read some
	// other way — it is an unread diff, and nothing lands on one.
	for _, chunk := range strings.Split("\n"+string(out), "\n"+credLandCommitMark)[1:] {
		head, body, _ := strings.Cut(chunk, "\n")
		ids := strings.Fields(head)
		if len(ids) == 0 {
			return nil, fmt.Errorf("a commit marker with no commit id in the log of %s", rng)
		}
		if len(ids) > 3 {
			return nil, fmt.Errorf("%s is a merge of %d parents, and no diff git writes reads what an octopus merge adds", ids[0], len(ids)-1)
		}
		credShapesInDiff(body, func(f string, n int, w string) bool {
			hits = append(hits, credHit{What: w, File: f, Line: n, Commit: ids[0]})
			return max <= 0 || len(hits) < max
		})
		if max > 0 && len(hits) >= max {
			break
		}
	}
	return hits, nil
}

// credentialReadDir is the git dir credentialHitsInCommits reads in: a fresh
// temp directory holding HEAD, an empty refs/ and an objects/ whose
// info/alternates names repo's object store — so every object of repo's
// history reads, and nothing ELSE of repo's does: no config, no
// info/attributes, no worktree .gitattributes, no replace refs. `revs` are
// resolved to object ids in repo first, since no name resolves in a dir with
// no refs. The caller removes the dir.
//
// WHY A DIR OF ITS OWN (ranger-base-ckfau). `--diff-merges=remerge` reads a
// merge against git's own re-merge of its parents, and that re-merge runs the
// merge DRIVER the repo's attributes and config name for each path. A merge
// whose added line came from a configured driver therefore re-merges to its
// own tree when the launcher reads it, its remerge diff is empty, and the
// line is read by nothing — while the driver, a shell command out of the
// shared config, runs inside the launcher on every landing. MEASURED
// 2026-12-27, git 2.56.0, this box, a driver that text-merges and appends an
// AWS-key-shaped line: named from .git/info/attributes, 0 added lines in the
// remerge and the driver ran; named by `merge.default` alone, with no
// attributes file at all, the same; `--attr-source` at the empty tree, and
// GIT_ATTR_SOURCE with GIT_ATTR_NOSYSTEM, the same — neither reaches
// info/attributes, and neither touches `merge.default`, so the fix shape the
// bead first proposed closes nothing. In this dir: 1 added line, driver not
// run. The dir alone does NOT cover the sources outside the repo — the
// launcher user's global and system config, the attributes files those name
// or default to, and the ambient GIT_* environment — and the call site shuts
// those out separately (credentialReadEnv, ranger-base-kwzh4).
//
// It reads as if no driver were configured, which is what this gate read on
// this box anyway (no `merge.*` config, MEASURED 2026-12-26): a driver that
// would have resolved a conflict cleanly now re-merges to conflict markers,
// and the resolved lines read as what the merge adds — the same answer a
// hand resolution gets, and every one of those lines came from a parent.
//
// It closes a second door of the same kind for free: an attribute of `-diff`
// or `binary` from info/attributes turned an ordinary text file into
// `Binary files … differ`, which the table cannot read (residual (1) by
// configuration rather than by content; MEASURED in the same probe, 0 lines
// in repo and 1 here). What remains of (1) is content git itself calls
// binary, which no config decides.
//
// It costs two `rev-parse` calls and a temp dir: 95-98ms against 80-103ms
// for the same log in the repo over main's last 40 commits (MEASURED
// 2026-12-27, this box, warm, five runs each at a load average of 12-20).
//
// What the dir cannot read fails closed, as an unread diff and never a
// green: a shallow or partial clone, whose missing parents and objects this
// dir has no way to fetch, and a repo whose object format is not the default.
func credentialReadDir(repo string, revs []string) (string, []string, error) {
	raw, err := gitRaw(repo, append([]string{"rev-parse"}, revs...)...)
	if err != nil {
		return "", nil, err
	}
	ids := strings.Fields(string(raw))
	for _, id := range ids {
		if !credObjectID.MatchString(id) {
			return "", nil, fmt.Errorf("the range %s did not resolve to commit ids (%q)", strings.Join(revs, " "), id)
		}
	}
	objs, err := gitRaw(repo, "rev-parse", "--path-format=absolute", "--git-path", "objects")
	if err != nil {
		return "", nil, err
	}
	iso, err := os.MkdirTemp("", "posse-credland-")
	if err != nil {
		return "", nil, err
	}
	files := []struct{ path, body string }{
		{"HEAD", "ref: refs/heads/none\n"},
		{filepath.Join("objects", "info", "alternates"), strings.TrimSpace(string(objs)) + "\n"},
	}
	for _, d := range []string{"refs", filepath.Join("objects", "info")} {
		if err = os.MkdirAll(filepath.Join(iso, d), 0o700); err != nil {
			break
		}
	}
	for _, f := range files {
		if err != nil {
			break
		}
		err = os.WriteFile(filepath.Join(iso, f.path), []byte(f.body), 0o600)
	}
	if err != nil {
		os.RemoveAll(iso)
		return "", nil, err
	}
	return iso, ids, nil
}

// credentialReadEnv is the environment the isolated read runs under: every
// config and attribute source outside credentialReadDir's own dir is shut out,
// so the remerge runs no driver and no attribute turns a text file binary.
// With the call site's `-c core.attributesFile=/dev/null` — the global
// attributes file git reads by DEFAULT ($XDG_CONFIG_HOME/git/attributes, else
// ~/.config/git/attributes) even with global config gone — and `-c
// merge.default=text`, which now only restates git's default.
//
// WHY (ranger-base-kwzh4). credentialReadDir drops repo config and
// attributes, but git still read the launcher user's global and system
// config and attributes, and whatever GIT_* the launcher or, on the push arm,
// the pre-push hook inherited. A driver named from any of them re-ran in the
// launcher and re-merged its own line away; a `-diff` from any of the
// attribute ones turned the added line into `Binary files … differ`. MEASURED
// 2026-12-27, git 2.56.0, this box, each source alone in a scrubbed env, the
// gate's log as it shipped in afeae305 against this shape: GIT_CONFIG_GLOBAL,
// GIT_CONFIG_SYSTEM, GIT_CONFIG_PARAMETERS and GIT_CONFIG_COUNT each naming a
// driver plus its attributes file — 0 added lines and the driver ran, against
// 1 line and not run; a `-diff` from a global core.attributesFile, from
// $XDG_CONFIG_HOME/git/attributes and from GIT_ATTR_SOURCE's tree — binary,
// against 1 line. A GIT_WORK_TREE holding a `-diff` .gitattributes read 1
// line under both (the log does not consult it), and is pinned here anyway
// so the dir's own empty work tree is the only one git can name.
//
// WHAT IS PINNED, variable by variable (ranger-base-jgu5r). Every line here
// is load-bearing except GIT_WORK_TREE, and the five a test can drive from
// its own environment each have a subtest of their own —
// GIT_CONFIG_NOSYSTEM, GIT_CONFIG_GLOBAL, GIT_CONFIG_COUNT,
// GIT_CONFIG_PARAMETERS and GIT_ATTR_SOURCE, in arm 20 of
// credentialland_qa_test.go, where dropping one line of this function reds
// one subtest and only that one. GIT_COMMON_DIR is arm 19's.
// GIT_ATTR_NOSYSTEM is PROBE-ONLY and nothing reds when it goes: it shuts
// /etc/gitattributes, which no test can write and which git gives no
// environment override naming, the way GIT_CONFIG_SYSTEM names the system
// config — so it was probed by hand and is pinned by nothing, and a reader
// should not take its presence in a green suite as coverage.
// GIT_OBJECT_DIRECTORY fails closed (`fatal: bad object`, below), so there is
// no green for a test to catch, and GIT_WORK_TREE asserts nothing because the
// log never consults it.
//
// THIS LIST IS HELD TO THE FUNCTION (ranger-base-eomk4). It was a second copy
// kept by hand beside arm 20's five names, and the next variable to land would
// have gone unnamed in both: arm 21
// (TestQACredentialLandSupplyIsTotallyAccountedFor) calls credentialReadEnv and
// reds unless every variable it returns is either a subtest of arm 20 or a
// priced row of credLandUnpinnedSupply, and unless this comment names it. A row
// whose variable has gone reds too. So a tenth line added below needs a word
// here and an account there, and a line taken out cannot leave either behind.
//
// Each variable is SET, never removed, because a supply list can only put a
// value over the ambient one (gitSuppliedEnv). That is why GIT_ATTR_SOURCE is
// the empty tree rather than unset: an empty value is fatal to git, and the
// empty tree holds no .gitattributes. A git too old to know the variable
// ignores it; a repo whose object format is not the default dies on it, which
// credentialReadDir already says fails closed. Dropping global config costs
// the read nothing: memoryDiff's flags pin every diff-shape setting it has.
//
// GIT_COMMON_DIR IS THE ONE THE DIR ITSELF CANNOT SHUT (ranger-base-stb4m).
// `--git-dir <iso>` overrides an ambient GIT_DIR, and nothing overrides an
// ambient GIT_COMMON_DIR: git takes config and info/attributes from the
// common dir, so one pointing at the repo hands the read back exactly the two
// sources credentialReadDir built the dir to drop. MEASURED 2026-12-27, git
// 2.56.0, this box, over an iso dir built as credentialReadDir builds it and
// a repo carrying `foo.bar=REPOVALUE` in its config and `f.txt -diff` in
// .git/info/attributes: with no GIT_COMMON_DIR the config value is absent and
// the log reads `+x`; with GIT_COMMON_DIR at the repo's .git the value is
// REPOVALUE and the log reads `Binary files … differ`; with this supply put
// over that one, absent and `+x` again. Git does NOT export it to hooks —
// the captured env of pre-commit and post-checkout in a linked worktree
// carries GIT_DIR and not this — so the only route in is an environment set
// by hand, which is why it was a P3 and not the push arm's.
//
// GIT_OBJECT_DIRECTORY is hygiene in the same edit, not a hole: an ambient
// one replaces iso/objects, so the alternates file naming the repo's store is
// never read and the ids resolve to nothing — `fatal: bad object`, an error
// the gate returns and never a green (MEASURED in the same probe, against the
// read succeeding with this supply over it). Named here because the next
// reader of credentialReadDir's alternates file should not have to re-derive
// which variable can step in front of it.
func credentialReadEnv(iso string) []EnvVar {
	return []EnvVar{
		{"GIT_CONFIG_NOSYSTEM", "1"},
		{"GIT_CONFIG_GLOBAL", os.DevNull},
		{"GIT_CONFIG_COUNT", "0"},
		{"GIT_CONFIG_PARAMETERS", ""},
		{"GIT_ATTR_NOSYSTEM", "1"},
		{"GIT_ATTR_SOURCE", credEmptyTree},
		{"GIT_WORK_TREE", iso},
		{"GIT_COMMON_DIR", iso},
		{"GIT_OBJECT_DIRECTORY", filepath.Join(iso, "objects")},
	}
}

// credEmptyTree is git's empty tree in the default (SHA-1) object format.
const credEmptyTree = "4b825dc642cb6eb9a060e54bf8d69288fbee4904"

// credObjectID is one line of `rev-parse` over a revision set: an object id,
// excluded or not.
var credObjectID = regexp.MustCompile(`^\^?[0-9a-f]{40}([0-9a-f]{24})?$`)

// credLandCommitMark heads each commit in credentialLog's output.
const credLandCommitMark = "posse-credland-commit "

// credentialLog is memoryDiff's hardened argv as a per-commit `log --patch`
// (credentialOnBranch says why each flag it adds is there).
func credentialLog(rest ...string) []string {
	return append([]string{"log",
		"--format=" + credLandCommitMark + "%H %P",
		"--patch", "--reverse", "--root", "--diff-merges=remerge", "--no-show-signature",
	}, memoryDiff(rest...)[1:]...)
}

// credentialAt spells the hit for a sentence: the shape, and where to open
// it. `file` is empty when the diff carried a header this reader does not
// recognize — firstCredShapeInDiff's own stated cost, which can only ever
// lose the attribution of the file it could not name, never the hit itself
// — and a refusal that said "at :0" would read as a bug in the gate rather
// than as the one thing it is: a line this branch adds, in a diff the
// operator is about to be told to read.
func credentialAt(file string, line int) string {
	if file == "" {
		return "in a file its diff header did not name"
	}
	return fmt.Sprintf("at %s:%d", file, line)
}
