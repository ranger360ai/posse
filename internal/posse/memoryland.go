package posse

// Landing persona memory (ranger-base-qxvh): the commit that makes a
// persona's standing orders durable, taken at the one event that would
// otherwise lose them.
//
// THE DEFECT, measured over three readings in one week (ranger-base-s2bq):
// 203 lines uncommitted on 2026-08-25, 1419 on 2026-08-26, 1538 by the time
// a human noticed and landed them by hand. Every persona that runs appends
// lessons to $POSSE_PERSONA_DIR/ORDERS.md — ADR 0015 §5 keeps that write LIVE
// and ungated on purpose, "on the agents to manage themselves" — and nothing
// ever committed the result. So the backlog rebuilt itself from zero the
// moment it was cleared.
//
// Persona memory is the one artifact with NO other copy. A bead has the
// queue behind it and code has git; a lesson appended to ORDERS.md exists in
// exactly one place, on disk in a shared checkout, until something commits
// it. ~30 sessions were reaped in a single day on this instance and each one
// was a chance to lose it.
//
// WHY POSSE COMMITS IT AND NOT THE PERSONA. All three of the actors that
// could plausibly have done it were measured and cannot (ranger-base-s2bq —
// do not re-derive):
//
//   - a seatbelt-caged persona could not write the file at all (fixed
//     separately, 23c4e54);
//   - the bd daemon exports its jsonl on a timer and never commits anything,
//     measured 10+ minutes stale;
//   - a persona in its own worktree — the common case, since worktrees are
//     default-on — has the auto-mode classifier refuse a content commit
//     outside the session's own cwd, and the memory dir is outside it.
//
// So the WRITE stays the persona's (§5 is a ruling, not an oversight; the
// landing turn only ever ASKS) and the COMMIT is the launcher's. That split
// is the whole mechanism.
//
// WHAT IT WILL NOT DO. It is path-limited to one persona's own memory dir,
// which is narrower than the `posse/personas` the parent bead requires and is
// what keeps it clear of `posse/agents` — the constitution, which ADR 0015
// gates behind `posse promote` and which no sweep may ever take. It scans
// what it is about to add for credential shapes and refuses the commit
// rather than publishing one. It never pushes: pushing stays the operator's.
//
// WHAT IT TAKES INSIDE THAT DIR is everything the dir holds, less what the
// persona's own `.gitignore` there excludes — the one EnsureMemoryDir seeds
// (see memoryIgnoreSeed). The memory dir is where a persona works and not
// only where it writes prose, so evidence files accrete in it and were
// landing as standing orders (ranger-base-c9m7). The filter is git's own
// rather than a list of blessed names here, because an allowlist stops
// landing a persona's real notes SILENTLY — measured: four of the 29 files
// tracked under that instance's personas/ are deliberate work that an
// ORDERS.md-and-pending allowlist would have dropped. An ignore is visible
// in the dir it governs and the persona can edit it.

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MemoryLanding is what a kill did with a persona's memory. Nil means there
// was nothing to do — no persona, no memory dir, no git repo around it, or
// nothing in it that a commit does not already hold — which is the quiet
// majority of kills and says nothing out loud.
type MemoryLanding struct {
	Persona string
	Dir     string   // the memory dir, as the home spells it
	Paths   []string // repo-relative paths the commit took, or would have
	SHA     string   // short sha of the commit ("" when none was made)
	Held    string   // a credential shape stopped it; the file is untouched
	Failed  string   // git refused; the file is untouched
}

// memoryScanMax bounds what the credential scan will read out of one file.
// Persona memory is prose — the largest ORDERS.md on the instance that
// motivated this is under 200KB — so a file past this bound is not the thing
// this feature is for, and the safe answer to "I cannot read it all" is to
// hold the commit and say which file, rather than to commit unscanned bytes.
const memoryScanMax = 4 << 20

// memoryChange is one path a commit of this memory dir would take.
type memoryChange struct {
	Path      string // repo-relative, as git spells it
	Untracked bool   // git has never seen it, so the whole file is new content
}

// MemoryDirtyPaths lists what a persona's memory holds that no commit does.
//
// Empty covers four shapes that all mean "nothing to land", and it is
// deliberately not an error in any of them: the persona has no memory dir
// yet, the dir is clean, the home keeps `personas/` outside git at all (the
// default install — posse must not require the operator to have made one a
// checkout), or git could not answer. It is one git process, which is what
// licenses asking it on the kill path before deciding to spend a turn.
func (a *App) MemoryDirtyPaths(persona string) []string {
	var paths []string
	for _, c := range a.memoryChanges(persona) {
		paths = append(paths, c.Path)
	}
	return paths
}

func (a *App) memoryChanges(persona string) []memoryChange {
	// ValidName is where the path-limiting stops being a convention and
	// becomes a fact. Everything below rests on the memory dir being UNDER
	// PersonasDir, and filepath.Join resolves `..` cheerfully: a persona
	// named `../agents` joins to the constitution, and this would then run
	// git from inside it and commit `.` — the one thing the parent bead
	// states in capitals, reached without a single unscoped git command.
	// LoadAgent does not ask (it only needs a file to exist), so this asks.
	// It is posse's own name predicate and not a new one, so a name this
	// refuses is a name `posse agent new` would never have made.
	if !ValidName(persona) {
		return nil
	}
	dir := filepath.Join(a.PersonasDir(), persona)
	// `-z` and not the plain porcelain, because these paths are read back
	// as filenames and not just shown: the default format QUOTES a path
	// with an odd byte in it and collapses an untracked directory to
	// `dir/`, and both would send the scan below at a name no file has.
	// `--untracked-files=all` is what un-collapses it.
	//
	// The pathspec is `.` against a git run from INSIDE the memory dir —
	// queuejsonl.go's trick — so the scope is this one persona's directory
	// without this code having to work out where the repo starts. That is
	// also the whole path-limiting story: nothing outside the dir can enter
	// this list, so nothing outside it can enter the commit.
	out, err := gitRaw(dir, "status", "--porcelain", "--untracked-files=all", "-z", "--", ".")
	if err != nil {
		return nil
	}
	return porcelainZChanges(out)
}

// porcelainZChanges reads `status --porcelain -z` records. A record is two
// status columns, a space, then the path — so four bytes is the shortest
// real one and anything shorter is the empty tail the last NUL leaves.
//
// A rename or a copy spends a SECOND record on its source path: `-z` drops
// the ` -> ` spelling the human format uses and emits the two names as
// separate fields. Consuming that field is not tidiness — left in place it
// would be read as a record whose first four bytes are a path's, and the
// scan would then be aimed at a filename made of somebody's directory name.
func porcelainZChanges(out []byte) []memoryChange {
	recs := strings.Split(string(out), "\x00")
	var changes []memoryChange
	for i := 0; i < len(recs); i++ {
		r := recs[i]
		if len(r) < 4 {
			continue
		}
		if r[0] == 'R' || r[0] == 'C' {
			i++ // the source path, not a record of its own
		}
		changes = append(changes, memoryChange{Path: r[3:], Untracked: strings.HasPrefix(r, "??")})
	}
	return changes
}

// LandPersonaMemory commits a persona's standing orders where they live.
//
// why is the event that occasioned it, and it goes in the commit message
// because a commit nobody can trace to a cause is the next person's
// mystery: this is the launcher writing on a persona's behalf, at a moment
// the persona is being destroyed, and the message is the only place that is
// legible afterwards.
//
// It returns what it did rather than an error, and the caller is a kill:
// nothing here is a reason not to kill a session. A commit that cannot be
// made leaves the file exactly where it was — which is no worse than every
// build before this one — and the line it returns is how that gets said out
// loud instead of silently.
//
// It takes no launcher lock, and does not need one. Two kills landing two
// personas' memory into one checkout at the same moment contend for git's
// own index.lock, and the loser reports git's refusal and leaves its
// persona's file untouched — which the NEXT kill of that persona lands,
// because the evidence is the file itself and nothing consumed it. The
// failure is self-healing in the direction that matters: memory is never
// destroyed by losing this race, only deferred. Serializing it under the
// launcher lock would instead put every kill behind whatever pass holds it,
// for a store the launcher lock says nothing about.
//
// THE OTHER RACE, which is the opposite shape and is not self-healing: this
// landing SUCCEEDS and is then quietly un-recorded. Before this function
// existed the shared checkout's HEAD moved only when a human or a persona
// typed a commit; now every kill on the box appends one here, at a moment no
// session can predict. So a history-rewriting git verb in that checkout —
// `commit --amend`, `rebase`, `reset` — is unsafe for anyone: an amend
// rebuilds whatever HEAD is NOW, and what is now may be another persona's
// landing. Path-limiting does not save it, because a pathspec governs what
// is ADDED from the working tree and never what the base tree already holds.
// Nothing of the content is lost when that happens — the blob is identical
// either way — but the commit that said which kill landed those lines is,
// and `git log` then names the wrong persona and the wrong bead.
func (a *App) LandPersonaMemory(persona, why, bead string) *MemoryLanding {
	changes := a.memoryChanges(persona)
	if len(changes) == 0 {
		return nil
	}
	dir := filepath.Join(a.PersonasDir(), persona)
	l := &MemoryLanding{Persona: persona, Dir: dir}
	for _, c := range changes {
		l.Paths = append(l.Paths, c.Path)
	}
	if held := scanMemoryChanges(dir, changes); held != "" {
		l.Held = held
		return l
	}
	// The add is not optional and it is not `git add -A`: a path git has
	// never seen has no index entry, so the path-limited commit below
	// matches nothing and fails with "did not match any file(s) known to
	// git" (rangerhq-4pbt, and AGENTS.md says it in the same words). Scoped
	// to `.` from inside the memory dir, it can stage nothing else.
	if _, err := git(dir, "add", "--", "."); err != nil {
		l.Failed = err.Error()
		return l
	}
	subject := fmt.Sprintf("memory: land %s's standing orders (%s)", persona, why)
	body := "Committed by posse on the persona's behalf: a session was closed and its\n" +
		"memory had lines no commit held. ADR 0015 §5 leaves the WRITE to the persona;\n" +
		"the commit is the launcher's, because a persona in its own worktree cannot\n" +
		"make it (ranger-base-qxvh).\n"
	if bead != "" {
		body += "\nBead: " + bead + "\n"
	}
	// THE PERSONA AUTHORS IT AND POSSE COMMITS IT (ranger-base-am87g,
	// gitPersonaAuthored). The body above is the whole argument for the
	// split: ADR 0015 §5 leaves the WRITE to the persona and the commit to
	// the launcher, so the author is the persona whose prose this is and the
	// committer is posse. Both fields used to be the operator's, which made
	// the first sentence of that body the one thing the commit's own
	// identity denied.
	//
	// Path-limited, and in a checkout that may be shared with every other
	// persona: this form takes the WORKING TREE version of the paths it
	// names and ignores whatever anyone else has staged (ADR 0022, measured
	// on git 2.39.3 in ranger-base-nor). The bare form would take their
	// work under this message.
	if _, err := gitPersonaAuthored(persona, dir, "commit", "-m", subject, "-m", body, "--", "."); err != nil {
		l.Failed = err.Error()
		return l
	}
	sha, err := git(dir, "rev-parse", "--short", "HEAD")
	if err != nil {
		l.Failed = err.Error()
		return l
	}
	l.SHA = sha
	return l
}

// Line is the one sentence a memory landing is worth saying out loud, or ""
// when there is nothing to say. Every arm names the persona, because the
// session being killed is not always called after it.
func (l *MemoryLanding) Line() string {
	switch {
	case l == nil:
		return ""
	case l.Held != "":
		return fmt.Sprintf("%s memory NOT committed: %s — read it and land it by hand", l.Persona, l.Held)
	case l.Failed != "":
		return fmt.Sprintf("%s memory NOT committed: %s", l.Persona, l.Failed)
	default:
		return fmt.Sprintf("%s memory committed %s (%s)", l.Persona, l.SHA, dirtyList(l.Paths))
	}
}

// ─── the credential scan ─────────────────────────────────────────────────────

// memoryCredShapes is the scan a human ran by hand over the 1538-line batch
// that motivated this, carried here so the mechanism does not lose it: the
// shapes grepped for were sk-ant keys, JWTs, bearer tokens, accessToken and
// password assignments, and PEM private keys.
//
// Every pattern needs a credential-shaped VALUE and not just the word.
// Persona memory is prose ABOUT this system, so the words themselves are
// everywhere in it — a scan keyed on "password" or "Bearer" would hold the
// commit on a sentence, and a hold that fires on prose is the original
// defect wearing a safety label. Measured against all fifteen live ORDERS
// files (6,107 lines on 2026-09-02, after the 08-30 compaction), and over
// every other file in those persona dirs beside them (26,204 lines as of
// 2026-09-07, which is what this scan actually reads): zero matches for
// every shape below, the widened ones included. The earlier 20,200-line
// figure and the one leak canary it counted are both gone with that
// compaction; the added-lines rule below is what stops a canary a persona
// keeps from re-firing on every future commit.
//
// TWO SPELLINGS AND SIX VENDORS (ranger-base-vd1bo). The assigned-secret
// shape carried a \b on each side of the key word. Underscore is a word
// character, so neither ever fires inside an env-var name: GH_TOKEN=,
// AWS_SECRET_ACCESS_KEY=, client_secret= and refresh_token= — the last
// being the field name in the claude credential file itself — all read as
// prose. Both \b are therefore gone and a [A-Za-z0-9_-]* run absorbs
// whatever the name wraps the key word in. The optional quote before the
// separator is the JSON and quoted-YAML form, `"api_key": "…"`, where a
// quote sits between the key and its colon.
//
// The vendor shapes below are the runtimes and services this fleet actually
// reaches — codex, grok, GitHub, Slack, AWS, Linear — none of which spell a
// key sk-ant. Each catches a value pasted BARE, with no key word beside it
// to hang the assigned-secret shape on; that is the shape an env dump takes
// once it has been through a terminal. The sk- shape is deliberately the
// generic one rather than sk-proj-: the same prefix is what Mistral,
// DeepSeek, Together and OpenAI-compatible gateways all use, and it costs
// nothing, measured — the whole widening matches zero lines of the live
// corpus above and zero of the 44,459 lines of markdown in this repo
// (227 files, 2026-09-07).
//
// BASIC AUTH AND URL USERINFO (ranger-base-4pfwg, split from ranger-base-
// vd1bo's verify — finding 4, two of its five remaining misses judged cheap
// enough to land). Basic is bearer's sibling, same 20-char floor, its own
// base64 charset because Basic's payload is standard base64 and bearer's
// value alphabet is JWT-safe. URL userinfo is the shape a git remote or a
// DSN with an embedded token takes once it is pasted into a note — caught
// today only when the value itself happens to carry a vendor prefix. Both
// measured on 2026-09-07 against every live persona file this session could
// read directly (36 files, 26,097 lines — the fifteen ORDERS.md files plus
// every other file beside them, spot-fixture scripts and patches included)
// and against this repo's markdown (228 files, 44,329 lines): zero matches
// for either shape. Re-run at an 8-char floor on the userinfo password and
// the Basic value, four times narrower than what actually ships: still zero
// matches in either corpus, the same wide margin the six-vendor widening
// measured.
//
// CASE-INSENSITIVE PREFIXES (ranger-base-rlojy). The seven vendor prefix
// shapes below (sk-ant-, sk-, xai-, the ghp/gho/ghu/ghs/ghr group,
// github_pat_, xox[abeprs]-, lin_api_) are spelled (?i) because a case
// change on the PREFIX alone — a line-start autocapitalisation, a
// title-cased heading, an uppercasing clean filter (ranger-base-tcdgh) —
// leaves the value body intact and is one flip from live. JWT (eyJ), the
// PEM header and AKIA/ASIA stay case-sensitive: those are uppercase or
// base64 by format with no prefix separable from the body, so folding
// case there destroys the value instead of merely disguising it. Measured
// 2026-09-07, go1.26.5, current table vs the same table with (?i) added
// to every prefix shape, over whole lines (line counts, not match
// counts): live persona memory (find -L over ~/.config/posse/personas,
// 47 files, 26,204 lines) 0/0 every shape; repo tracked markdown (git
// ls-files '*.md', 227 files, 44,459 lines) 0/0 every shape; repo tracked
// non-markdown, extra (778 files, 292,966 lines) every hit a test
// fixture, current == widened for every shape (36/36 sk-ant, 39/39 sk-,
// 3/3 gh?_, 4/4 xox, 3/3 AKIA, 2/2 xai, 2/2 github_pat, 2/2 lin_api, 1/1
// JWT, 1/1 PEM). The widening costs nothing on any corpus this scan
// reads.
var memoryCredShapes = []struct {
	What string
	Re   *regexp.Regexp
}{
	{"an Anthropic key", regexp.MustCompile(`(?i)sk-ant-[A-Za-z0-9_-]{16,}`)},
	// Both segments, because a JWT's header and payload are both base64 of
	// a `{"` and so both begin `eyJ`. One segment alone matches ordinary
	// base64 and would fire on any pasted blob.
	{"a JWT", regexp.MustCompile(`eyJ[A-Za-z0-9_=-]{8,}\.eyJ[A-Za-z0-9_=-]{8,}\.`)},
	{"a bearer token", regexp.MustCompile(`(?i)\bbearer\s+[A-Za-z0-9._~+/=-]{20,}`)},
	// Basic's payload is standard base64 (RFC 2045: `[A-Za-z0-9+/]`, `=`
	// padding), not the JWT-safe alphabet bearer's value carries — kept as
	// its own charset rather than widening bearer's, same 20-char floor
	// (ranger-base-4pfwg).
	{"a Basic auth token", regexp.MustCompile(`(?i)\bbasic\s+[A-Za-z0-9+/=]{20,}`)},
	{"an assigned secret", regexp.MustCompile(`(?i)(access[_-]?token|api[_-]?key|secret|token|password|passwd)[A-Za-z0-9_-]*["']?\s*[:=]\s*["']?[A-Za-z0-9._~+/=-]{20,}`)},
	{"a private key", regexp.MustCompile(`-----BEGIN [A-Z0-9 ]*PRIVATE KEY-----`)},
	// URL userinfo (ranger-base-4pfwg): a git remote or a DSN pasted into a
	// note carries the credential between `://` and `@` with no key word to
	// hang the assigned-secret shape on. The 20-char floor on the password
	// segment is what keeps this off an ordinary "https://user:pass@host"
	// doc placeholder — measured against the corpora in that bead's close,
	// zero matches. The username segment excludes `:` so it stops at the
	// separator instead of swallowing into the password; the password
	// segment excludes only whitespace, `/` and `@` so it does not care
	// what the value itself looks like.
	{"a URL userinfo credential", regexp.MustCompile(`\b[A-Za-z][A-Za-z0-9+.-]*://[^\s/@:]{1,64}:[^\s/@]{20,}@`)},
	// Bare values, in table order after the shapes above so a line that
	// carries both a key word and a vendor value keeps reporting the
	// assigned secret it always did.
	{"a vendor API key", regexp.MustCompile(`(?i)\bsk-[A-Za-z0-9_-]{20,}`)},
	{"an xAI key", regexp.MustCompile(`(?i)\bxai-[A-Za-z0-9]{20,}`)},
	// github_pat_ carries no \b on purpose: the character before it is
	// usually the `_` of GITHUB_TOKEN=, and \b does not fire between two
	// word characters — the same defect this bead fixed one line up.
	{"a GitHub token", regexp.MustCompile(`(?i)\b(ghp|gho|ghu|ghs|ghr)_[A-Za-z0-9]{20,}`)},
	{"a GitHub token", regexp.MustCompile(`(?i)github_pat_[A-Za-z0-9_]{20,}`)},
	{"a Slack token", regexp.MustCompile(`(?i)\bxox[abeprs]-[A-Za-z0-9-]{20,}`)},
	// ASIA beside AKIA: the STS twin is what a temporary-credential env
	// dump carries, and it is the one a persona is likelier to have.
	{"an AWS access key id", regexp.MustCompile(`\b(AKIA|ASIA)[0-9A-Z]{16}\b`)},
	{"a Linear key", regexp.MustCompile(`(?i)\blin_api_[A-Za-z0-9]{20,}`)},
}

// memoryDiff is a `git diff` argv with the FORMAT stated on it rather than
// left to whatever configuration the box happens to carry. Both diff arms
// of the scan below parse git's output, so every setting that changes what
// a diff looks like is an input to a credential check — and each of these,
// ALONE, empties the scan while the commit still reports success (measured
// on git 2.50.1, ranger-base-r5wpk):
//
//	--no-color     color.ui / color.diff = always: every body line starts
//	               with an SGR escape, so none of them starts with `+`.
//	--no-ext-diff  diff.external, the GIT_EXTERNAL_DIFF env var, and a
//	               diff.<driver>.command reached through a `diff=<driver>`
//	               line in the memory dir's own .gitattributes: git prints
//	               whatever that program prints, which is not a diff.
//	--no-textconv  diff.<driver>.textconv through the same attribute.
//	--no-relative  diff.relative = true: paths come out relative to the
//	               memory dir, so the binary hold joins one under the
//	               checkout ROOT, fails to stat it, reads a modification
//	               as a deletion and commits it unscanned.
//	--src-prefix   diff.noprefix / diff.mnemonicPrefix / diff.srcPrefix:
//	--dst-prefix   the `+++ b/` header stops saying `b/`, so a refusal
//	               names no file. Attribution only — but the refusal is
//	               the whole product here.
//	--inter-hunk-context=0
//	               diff.interHunkContext: with --unified=0 the diff would
//	               otherwise carry no context lines at all, but this
//	               setting re-introduces them to merge nearby hunks.
//	               firstCredShapeInDiff only increments its line counter on
//	               `+` lines, so those re-introduced context lines are
//	               skipped and every hit past the first merged hunk is
//	               reported short by the context line count (ranger-base-
//	               p70ug). Attribution only, same class as the pair above.
//
// The realistic setter is the operator's global gitconfig, not an attacker:
// a persona that wants a credential into a git object can commit one
// directly. This is a guard against accident, and the accident's shape is
// the worst one available — fail-open under a success line.
//
// One list for both arms on purpose. Only --no-relative is load-bearing for
// numstat today (color, ext-diff and textconv leave it alone, measured);
// the rest cost nothing there and keep the two arms from ever disagreeing
// about which paths exist and which of them are binary.
func memoryDiff(rest ...string) []string {
	return append([]string{"diff",
		"--no-color", "--no-ext-diff", "--no-textconv", "--no-relative",
		"--src-prefix=a/", "--dst-prefix=b/", "--inter-hunk-context=0",
	}, rest...)
}

// scanMemoryChanges looks at what this commit would ADD and nothing else,
// and returns why it must not be made, or "".
//
// ADDED LINES, not whole files, and that is the load-bearing choice. A
// persona's memory legitimately quotes credential SHAPES — the fleet's
// security persona keeps a leak canary in its own notes, spelled out — and
// those lines are already committed. Scanning whole files would hold that
// persona's every future commit forever on prose git has held for weeks,
// which is the defect this feature exists to end, arrived at from the other
// side. The delta is also exactly what the human check it replaces looked
// at: what is new since the last landing.
//
// It never echoes what it matched. The whole point is that the bytes are
// suspected of being a credential, and a refusal that prints them has
// published it into a terminal, a log and this process's own output.
//
// Three arms, and only one of them commits: read the untracked files whole,
// hold on any tracked path whose added content git will not spell out, and
// scan the diff of the rest. The middle arm is not an optimization — a diff
// git declines to write is silently indistinguishable here from a diff with
// nothing in it, and the file passes unscanned.
func scanMemoryChanges(dir string, changes []memoryChange) string {
	// Resolved lazily and exactly once, like memoryUnreadableChange's: most
	// memory dirs have no untracked path at all, and this is a git process
	// on the kill path.
	root := ""
	var untracked []string
	for _, c := range changes {
		if c.Untracked {
			untracked = append(untracked, c.Path)
		}
	}
	if len(untracked) > 0 {
		if root = memoryRepoRoot(dir); root == "" {
			// The relative path a "" root leaves does not stat, and the
			// arm this replaced read that as "it went away" and skipped
			// it — a file committed with nothing scanned, under a
			// success line (ranger-base-qvild).
			return fmt.Sprintf("%s could not be located for the credential scan, so it was not checked for credentials", untracked[0])
		}
		// Ask git rather than read the bytes, and ask it BEFORE any of them
		// are read: an untracked path under a clean filter commits the
		// filter's OUTPUT, and the loop below reads the worktree's raw
		// INPUT. A lowercasing filter over an uppercased paste, rot13,
		// base64 -d — none of them leave a shape the regex below would ever
		// see, and no amount of scanning the wrong bytes closes that
		// (ranger-base-cjjm5). One call for every untracked path in this
		// change set, since most memory dirs configure no filter at all.
		//
		// SYMLINKS EXCLUDED from the batch. check-attr answers by pathname
		// pattern, not on-disk type, so it reports a filter for a symlink
		// whose path matches -- but git never runs a clean filter on a
		// symlink's blob (measured, git 2.50.1: `git add` of a symlink
		// commits the raw link text verbatim regardless of a matching
		// `filter=` line). The per-path loop below already reads a
		// symlink's link text, which is exactly what the commit takes,
		// filter or not -- asking check-attr for it here would hold on a
		// filter that provably never touches its bytes (ranger-base-97omd).
		// A path that fails to lstat is left in the batch and reported by
		// the loop below instead, so every lstat error still holds the
		// commit.
		var filterCheck []string
		for _, p := range untracked {
			if st, err := os.Lstat(filepath.Join(root, p)); err == nil && st.Mode()&os.ModeSymlink != 0 {
				continue
			}
			filterCheck = append(filterCheck, p)
		}
		if len(filterCheck) > 0 {
			if held, err := memoryFilteredUntrackedChange(root, filterCheck); err != nil {
				return fmt.Sprintf("the credential scan could not check for a clean filter (%v)", err)
			} else if held != "" {
				return held
			}
		}
	}
	for _, c := range changes {
		if !c.Untracked {
			continue
		}
		// A path git has never seen has no HEAD side to diff against, so
		// the whole file is added content and is read from disk.
		//
		// LSTAT, and a hold on any error. Stat FOLLOWS the link, so an
		// untracked symlink whose target does not exist answered ENOENT —
		// and git commits a symlink as its link TEXT, so the arm skipped
		// the one path whose whole content is the thing it never read
		// (measured, git 2.50.1: `ln -s 'sk-ant-…' link` in the memory dir
		// is listed `??`, skipped here, added, and `git show HEAD:…link`
		// prints it back). Nor is ENOENT the only error a skip swallowed:
		// EACCES, ELOOP and ENAMETOOLONG are not "it went away" either.
		// git status listed this path a moment ago, so a path that cannot
		// be lstat-ed is not gone — and if it really is, the add says so.
		full := filepath.Join(root, c.Path)
		st, err := os.Lstat(full)
		switch {
		case err != nil:
			return fmt.Sprintf("%s could not be read for the credential scan (%v), so it was not checked for credentials", c.Path, err)
		case st.Mode()&os.ModeSymlink != 0:
			// What git will commit is the link text, not the target's
			// bytes, so the link text is what there is to scan. Reading
			// through the link instead would scan bytes this commit does
			// not take and miss the ones it does.
			target, err := os.Readlink(full)
			if err != nil {
				return fmt.Sprintf("%s could not be read for the credential scan (%v), so it was not checked for credentials", c.Path, err)
			}
			if what, _ := firstCredShape([]string{target}); what != "" {
				return fmt.Sprintf("%s is a symlink whose target looks like %s", c.Path, what)
			}
			continue
		case !st.Mode().IsRegular():
			// A fifo, socket or device. `git status` does not list a fifo
			// (measured) so this is mostly unreachable, but ReadFile on one
			// blocks forever, and the kill path is not the place to find out.
			return fmt.Sprintf("%s is not a regular file, so the scan could not read what it adds and it was not checked for credentials", c.Path)
		case st.Size() > memoryScanMax:
			return fmt.Sprintf("%s is %d bytes, past the %d the scan reads, so it was not checked for credentials",
				c.Path, st.Size(), memoryScanMax)
		}
		body, err := os.ReadFile(full)
		if err != nil {
			return fmt.Sprintf("%s could not be read for the credential scan (%v)", c.Path, err)
		}
		// Git's own binary test, so this arm and memoryUnreadableChange
		// agree about what unreadable means: a NUL in the first 8000 bytes.
		// The shapes below are byte patterns over a byte-per-character
		// encoding, so a UTF-16 file spelling `token = sk-ant-…` matches
		// nothing here, commits, and decodes back to the credential with
		// one iconv. This is the same file the tracked arm would hold on
		// its very next edit — holding it now is the two arms saying the
		// same thing about the same file.
		if nulWithin(body, 8000) {
			return fmt.Sprintf("%s is binary to git, so the scan could not read what it adds and it was not checked for credentials", c.Path)
		}
		if what, n := firstCredShape(strings.Split(string(body), "\n")); what != "" {
			return fmt.Sprintf("%s:%d looks like %s", c.Path, n, what)
		}
	}
	if held := memoryUnreadableChange(dir); held != "" {
		return held
	}
	// One diff for every tracked path at once. Worktree against HEAD and
	// not against the index, because that is the comparison the commit
	// itself performs — a path-limited commit takes the worktree version
	// — and because nothing has been staged yet: the scan runs BEFORE the
	// add, so a refusal leaves the index as untouched as the file.
	out, err := gitRaw(dir, memoryDiff("HEAD", "--unified=0", "--", ".")...)
	if err != nil {
		return fmt.Sprintf("the credential scan could not read the diff (%v)", err)
	}
	if file, n, what := firstCredShapeInDiff(string(out)); what != "" {
		return fmt.Sprintf("%s:%d looks like %s", file, n, what)
	}
	return ""
}

// memoryFilteredUntrackedChange names an untracked path under a git clean
// filter, or "". It is non-mutating on purpose — the scan runs before the
// add and must leave the index untouched — so it ASKS git rather than
// running the filter itself: `check-attr` reports what .gitattributes (in
// this dir or any ancestor up to the repo root) says without touching a
// single byte.
//
// A committed clean filter changes what git stores relative to what the
// untracked-file loop reads off disk, and nothing past this point can tell
// the two apart — a filter is configured in gitconfig, which check-attr
// does not need and the loop below has no way to consult. Filter values
// are "unspecified" (no matching gitattributes line) or "unset" (a line
// explicitly turning it off with `-filter`); anything else, including the
// boolean "set", is a name naming an actual clean command and holds.
//
// One call for every untracked path in the change set: most memory dirs
// configure no filter at all, and asking per-file would spend a git
// process on the common case for nothing.
func memoryFilteredUntrackedChange(root string, paths []string) (string, error) {
	out, err := gitRaw(root, append([]string{"check-attr", "-z", "filter", "--"}, paths...)...)
	if err != nil {
		return "", err
	}
	// `-z` triples: path, attribute name, value — each NUL-terminated, so
	// the split leaves one empty tail after the last record.
	recs := strings.Split(string(out), "\x00")
	for i := 0; i+2 < len(recs); i += 3 {
		path, value := recs[i], recs[i+2]
		if value == "unspecified" || value == "unset" {
			continue
		}
		return fmt.Sprintf("%s is under clean filter %s, so the scan cannot read what the commit takes", path, value), nil
	}
	return "", nil
}

// memoryUnreadableChange names a tracked path whose added content the diff
// scan below cannot read, or "". It is the tracked half of the arm the
// memoryScanMax bound already gives untracked files: the safe answer to "I
// cannot read it" is to hold the commit and say which file, never to commit
// unscanned bytes.
//
// Git decides binary by CONTENT and not by name — a NUL byte in the first
// 8000 is enough — and for such a path a diff carries no `+` lines at all,
// only "Binary files a/x and b/x differ". So this is not a story about
// `.bin` files: a persona pasting raw terminal capture into its own
// ORDERS.md is one NUL from it, and from that commit on that file is diffed
// as binary and never scanned again.
//
// CONTENT is not the only route, which is why this asks git rather than
// reading the bytes itself. A `.gitattributes` line marking a path `-diff`
// or `binary` gets the same treatment from an ordinary text file — measured
// on git 2.50.1: an ORDERS.md with `-diff` set diffs as "Binary files …
// differ" and counts `-` `-` here. An operator setting that to keep memory
// out of conflict resolution would otherwise have silently turned the
// credential scan off for the one file it exists for.
//
// `--numstat -z` is git saying it in the one form that needs no unquoting:
// a binary path's two counts are both `-`, and `-z` emits the path raw
// where the default format C-quotes an odd byte and spells a rename
// `old => new`. A rename spends the two names on the NEXT two fields
// instead, which have to be consumed whatever the counts say — left in
// place they would be read as records of their own.
//
// A DELETION counts `-` `-` as well, and a deleted file adds nothing, so it
// must not hold: what separates the two is the working tree, where the file
// a deletion names is gone. That reading is the only thing standing between
// this arm and passing every binary file, so a checkout root it cannot
// resolve holds rather than skips. A pure rename of a binary file holds too,
// since nothing here can tell it from a rename that also edited the bytes.
func memoryUnreadableChange(dir string) string {
	out, err := gitRaw(dir, memoryDiff("HEAD", "--numstat", "-z", "--", ".")...)
	if err != nil {
		return fmt.Sprintf("the credential scan could not read the diff (%v)", err)
	}
	// Resolved lazily: the overwhelming majority of memory dirs hold no
	// binary change at all, and this would otherwise spend a git process on
	// every kill to answer a question nothing asks.
	root := ""
	recs := strings.Split(string(out), "\x00")
	for i := 0; i < len(recs); i++ {
		f := strings.SplitN(recs[i], "\t", 3)
		if len(f) != 3 {
			continue // the empty tail the last NUL leaves
		}
		path := f[2]
		if path == "" { // a rename or a copy: the source, then the target
			if i+2 >= len(recs) {
				break
			}
			path = recs[i+2]
			i += 2
		}
		if f[0] != "-" || f[1] != "-" {
			continue
		}
		if root == "" {
			if root = memoryRepoRoot(dir); root == "" {
				// Without the root, nothing below can tell a modification
				// from a deletion — and of the two answers available then,
				// the silent one is the one this bead is about.
				return fmt.Sprintf("%s could not be located for the credential scan, so it was not checked for credentials", path)
			}
		}
		// LSTAT, so a tracked path replaced by a dangling symlink reads as
		// the modification it is rather than as a deletion. ENOENT is the
		// one error that still skips, and it is not a fail-open: `--numstat`
		// spells a DELETION `-` `-` exactly as it spells a binary
		// modification, and the working tree is the only thing that tells
		// them apart (see the paragraph above, and
		// TestRemovingABinaryMemoryFileDoesNotHoldTheCommit). Every other
		// error — EACCES, ELOOP, ENAMETOOLONG — is a path this cannot read,
		// which is the hold this arm exists to take (ranger-base-qvild).
		if _, err := os.Lstat(filepath.Join(root, path)); err != nil {
			if os.IsNotExist(err) {
				continue // it adds nothing because it is gone; git will say so
			}
			return fmt.Sprintf("%s could not be read for the credential scan (%v), so it was not checked for credentials", path, err)
		}
		return fmt.Sprintf("%s is binary to git, so the scan could not read what it adds and it was not checked for credentials", path)
	}
	return ""
}

// memoryRepoRoot is the checkout the memory dir sits in, which is where
// git's repo-relative paths are rooted. "" if it cannot be found, and BOTH
// callers hold on that, naming the path they could not locate. They did not
// always: the untracked arm used to join the "" and skip the relative path
// that would not stat, which committed that file with nothing scanned
// (ranger-base-qvild, and the fail-open ranger-base-38a1 flagged and left).
// The window is narrow either way — memoryChanges has just run a successful
// `git status` from the same dir, so a rev-parse that fails here means the
// checkout went away mid-kill — and a hold in it costs one deferred landing,
// which the next kill takes.
func memoryRepoRoot(dir string) string {
	root, err := git(dir, "rev-parse", "--show-toplevel")
	if err != nil {
		return ""
	}
	return root
}

// nulWithin is git's own binary test: a NUL byte in the first n bytes. Git
// applies it to decide whether to write a diff at all, so it is the line
// that decides whether a file, once committed, is ever scanned again.
func nulWithin(body []byte, n int) bool {
	if len(body) < n {
		n = len(body)
	}
	return bytes.IndexByte(body[:n], 0) >= 0
}

// firstCredShape is the scan over plain lines, 1-indexed like an editor.
func firstCredShape(lines []string) (string, int) {
	for i, ln := range lines {
		for _, s := range memoryCredShapes {
			if s.Re.MatchString(ln) {
				return s.What, i + 1
			}
		}
	}
	return "", 0
}

// diffHeaderPath is the path a `--- `/`+++ ` header names, with git's
// C-quoting undone and `prefix` (the `a/`/`b/` memoryDiff pins) stripped.
// ok is false for `/dev/null`, for a quoting this cannot read, and for
// anything else not carrying the prefix.
//
// The quoted spelling is NOT a misconfiguration to be turned off. git
// C-quotes a path holding a double quote, a backslash or a control byte
// whatever `core.quotePath` says, and quotePath — which governs the
// non-ASCII bytes on top of that — defaults to TRUE. So `+++ b/` alone
// misses `+++ "b/no\303\253l.md"` on a stock box (ranger-base-y7i7k).
// `git diff --numstat -z` is the escape hatch that needs none of this and
// is why memoryUnreadableChange has `-z` (see there), but a unified diff
// has no `-z`: the line numbers this scan reports only exist in it.
func diffHeaderPath(rest, prefix string) (string, bool) {
	if p, ok := strings.CutPrefix(rest, prefix); ok {
		return p, true
	}
	if !strings.HasPrefix(rest, `"`) {
		return "", false
	}
	raw, ok := gitUnquoteCStyle(rest)
	if !ok {
		return "", false
	}
	// Not `return strings.CutPrefix(...)`: that hands back the whole
	// unstripped string alongside its false, and a caller reading the path
	// before the bool would get a `c/…` where it asked for `b/…`.
	if p, ok := strings.CutPrefix(raw, prefix); ok {
		return p, true
	}
	return "", false
}

// gitUnquoteCStyle undoes git's quote_c_style — a double-quoted string
// whose odd bytes are C escapes: `\a \b \t \n \v \f \r \" \\` and a
// three-digit octal `\nnn` for the rest.
//
// MEASURED, not assumed (git 2.50.1, go1.26.5): strconv.Unquote already
// reads every one of those spellings byte-exactly, octal included — the
// bead filing this said it did not, and that was the one factual error in
// it. So this is a wrapper, not a reader.
//
// The one pre-pass it does need: with `core.quotePath=false` git still
// quotes a path holding a `"`, a `\` or a control byte, but leaves that
// path's non-ASCII bytes RAW inside the quotes — measured, the header for
// `mé"x\.md` is `"b/mé\"x\\.md"`. strconv.Unquote decodes a raw byte
// as a RUNE, so a name whose bytes are not valid UTF-8 (possible on ext4,
// refused outright by APFS) would come back with U+FFFD where the byte
// was. Escaping the high bytes first sidesteps it, and is safe blind: no
// escape sequence git writes contains a byte >= 0x80, so no such byte can
// be part of one.
func gitUnquoteCStyle(q string) (string, bool) {
	if len(q) < 2 || q[0] != '"' || q[len(q)-1] != '"' {
		return "", false
	}
	var b strings.Builder
	b.Grow(len(q))
	for i := 0; i < len(q); i++ {
		if c := q[i]; c >= utf8.RuneSelf {
			fmt.Fprintf(&b, `\%03o`, c)
		} else {
			b.WriteByte(c)
		}
	}
	out, err := strconv.Unquote(b.String())
	return out, err == nil
}

// firstCredShapeInDiff walks a unified diff and scans only its `+` lines,
// keeping the file and the NEW line number so the refusal points at
// something an operator can open. It is credShapesInDiff asked to stop at
// the first hit, and it stays a function of its own because two pins name it
// as the reader the gates reach (internal/treepins/pushgatesources_qa_test.go,
// memorydiffconfig_qa_test.go).
func firstCredShapeInDiff(diff string) (file string, line int, what string) {
	credShapesInDiff(diff, func(f string, n int, w string) bool {
		file, line, what = f, n, w
		return false
	})
	return file, line, what
}

// credShapesInDiff walks a unified diff and scans only its `+` lines,
// calling fn for EVERY line a shape matches, in the order the diff carries
// them, with the file and the NEW line number so a refusal points at
// something an operator can open. fn returns whether to keep walking.
//
// EVERY HIT AND NOT THE FIRST (ranger-base-1zvn0). The push gate takes the
// whole list: a human clearing one fixture must be shown every other
// credential-shaped line in the same range, or the override that clears the
// fixture passes the rest unread. A hit does not stop the line counter —
// the `+` line that matched is a line of the diff like any other, so `n`
// advances past it and the next hit's number is the one `git show` opens.
//
// `--- ` and `+++ ` are read as headers only where the format puts them:
// between a `diff --git` line and the first `@@` hunk of that file. Prefix
// alone is not enough, because a diff renders an added line by prepending
// `+` — so a memory line that itself begins with `++ ` arrives here as
// `+++ …`, and taking that for the header half meant the one line carrying
// the credential was the one line never scanned (ranger-base-txd57).
func credShapesInDiff(diff string, fn func(file string, line int, what string) bool) {
	hunk := regexp.MustCompile(`^@@ -\d+(?:,\d+)? \+(\d+)`)
	var cur string
	var n int
	header := false // between `diff --git` and this file's first hunk
	for _, ln := range strings.Split(diff, "\n") {
		switch {
		case strings.HasPrefix(ln, "diff --git "):
			// The one line the format puts a header after, and the one
			// place `cur` and `n` can be cleared. They ARE reset here, and
			// the earlier reading that called the reset unreachable — every
			// file whose diff carries a `+` line also carries the `+++ b/`
			// and `@@` that set them — was wrong: a header this reader does
			// not recognize is exactly such a file, and without the reset
			// the hit is then attributed to the PREVIOUS file at a line
			// number belonging to this one (ranger-base-y7i7k). Naming no
			// file is a worse refusal than naming the right one and a much
			// better one than naming an innocent file, so an unrecognized
			// header can only ever cost the attribution of its own file.
			header = true
			cur, n = "", 0
		case header && strings.HasPrefix(ln, "+++ "):
			if p, ok := diffHeaderPath(strings.TrimPrefix(ln, "+++ "), "b/"); ok {
				cur = p
			}
			// else /dev/null for a deletion, or a spelling this does not
			// read — `cur` stays empty rather than holding a stale name.
		case header && strings.HasPrefix(ln, "--- "):
			// the other header half, which names the pre-image
		case strings.HasPrefix(ln, "@@ "):
			header = false
			if m := hunk.FindStringSubmatch(ln); m != nil {
				n, _ = strconv.Atoi(m[1])
			}
		case strings.HasPrefix(ln, "+"):
			body := ln[1:]
			for _, s := range memoryCredShapes {
				if s.Re.MatchString(body) {
					if !fn(cur, n, s.What) {
						return
					}
					break // one hit per line: the first shape that reads it
				}
			}
			n++
		}
	}
}

// ─── the governance reading (ADR 0029 G14) ───────────────────────────────────
//
// WHY A ROW. LandPersonaMemory says its one line where the landing happens —
// a kill — and that line is retrospective: `<persona> memory NOT committed:
// <why> — read it and land it by hand`, printed once, into a watch log or a
// terminal nobody is reading, with `nothing needs a human` on the governance
// surface the same minute (bead ranger-base-wmaf9, from
// github.com/ranger360ai/posse/issues/3). Persona memory is the one artifact
// with NO other copy (this file's header), and a refused landing leaves it
// exactly where it was: on disk, in one place, until a hand commits it. The
// 203 → 1419 → 1538 line backlog this feature was built for is what that
// silence accumulates into.
//
// WHY "dirty AND no live session" IS THE PREDICATE, and not the refusal
// itself. A refusal is an event and a condition has to be a level — a fact
// any process can compute twice with the same answer, that heals when the
// remedy lands (ADR 0029). Dirty memory ALONE is not it: a persona appending
// lessons to ORDERS.md while it works is this system functioning as designed
// (ADR 0015 §5 keeps that write live and ungated), and a row that fired on it
// would fire on nearly every working session. What is not designed is dirty
// memory with no session left to kill: the landing that would have taken
// those lines has already run and left them, or never ran at all, and
// nothing in the harness will try again until that persona is hired, worked
// and killed. Both refusal arms land here — the credential-shape HOLD, which
// is level-triggered and will refuse identically forever, and the git
// failure, which is self-healing at the next kill and so resolves itself off
// this row rather than needing a second one.
//
// WHAT IT COSTS. ONE `git status` over the whole personas dir, plus one
// `rev-parse` for the prefix, whatever the persona count. MEASURED 2026-10-09,
// darwin 25.4.0, 11 personas on this instance, same answer both ways:
// 38/35/34ms for the sweep against 194/201ms for a MemoryDirtyPaths call per
// persona. The surface this joins ticks every 30s in the cockpit, so the
// per-persona loop was the wrong shape for it.

// MemoryStrand is one persona's memory that no commit holds.
type MemoryStrand struct {
	Persona string
	Paths   []string // repo-relative, as git spells them — the same strings MemoryDirtyPaths returns
}

// MemoryUnlanded is every persona whose memory dir holds lines no commit
// holds, in persona order.
//
// Nil covers the same four shapes MemoryDirtyPaths's doc calls "nothing to
// land", and for the same reason none of them is an error: no personas dir, a
// clean one, a home that keeps `personas/` outside git at all (the default
// install — posse must not require the operator to have made one a
// checkout), or a git that could not answer.
//
// It is ONE git status over the whole dir rather than one per persona
// (measured above), and it buckets by the first path segment under the
// personas prefix. Paths outside that prefix and files sitting directly in
// `personas/` are skipped: neither is any persona's memory, and the commit
// that lands one is path-limited to a single persona's dir.
//
// ValidName is the same guard memoryChanges applies, asked here for the same
// reason: a bucket LandPersonaMemory would refuse to commit is not a finding
// anyone can act on through the mechanism this row points at.
func (a *App) MemoryUnlanded() []MemoryStrand {
	root := a.PersonasDir()
	if st, err := os.Stat(root); err != nil || !st.IsDir() {
		return nil
	}
	prefix, err := git(root, "rev-parse", "--show-prefix")
	if err != nil {
		return nil
	}
	out, err := gitRaw(root, "status", "--porcelain", "--untracked-files=all", "-z", "--", ".")
	if err != nil {
		return nil
	}
	// `-z` and `--untracked-files=all` for the two reasons memoryChanges
	// gives: the default format QUOTES an odd byte and collapses an
	// untracked directory to `dir/`, and a collapsed directory would bucket
	// as a persona with no file named.
	pfx := strings.TrimSpace(prefix)
	paths := map[string][]string{}
	for _, c := range porcelainZChanges(out) {
		if pfx != "" && !strings.HasPrefix(c.Path, pfx) {
			continue
		}
		rest := strings.TrimPrefix(c.Path, pfx)
		i := strings.Index(rest, "/")
		if i <= 0 {
			continue
		}
		name := rest[:i]
		if !ValidName(name) {
			continue
		}
		paths[name] = append(paths[name], c.Path)
	}
	// Persona order, because this is a SLICE a reader walks in order: it is
	// printed, and it is compared row by row against MemoryDirtyPaths — the
	// per-persona read it must agree with (govern_test.go). A map's
	// iteration order would reshuffle a list whose personas had not changed.
	//
	// NOT for the pulse's fingerprint, which this line used to claim and
	// cannot decide: ShopCheck sorts the whole governance set by Key before
	// returning it (govern.go), and a G14 key is `memory-unlanded:<persona>`,
	// so that order is settled downstream whatever this reading does
	// (ranger-base-7ebv6; the claim went four weeks with nothing able to
	// fail it, because no fixture had more than two dirty personas).
	names := make([]string, 0, len(paths))
	for name := range paths {
		names = append(names, name)
	}
	sort.Strings(names)
	strands := make([]MemoryStrand, 0, len(names))
	for _, name := range names {
		strands = append(strands, MemoryStrand{Persona: name, Paths: paths[name]})
	}
	return strands
}

// GovRow is G14 for one strand: LANE on the backup-stale rule — memory
// nobody has landed stops nothing, and what is at risk is a record with no
// second copy (ADR 0029's URGENT means the shop is stopped).
//
// The key is the persona and not the path set, deliberately: the condition
// is "this persona's memory is not landed", it persists while the operator
// reads the file, and a key that moved every time a line was appended would
// re-prompt the coordinator for the persona's own typing.
func (s MemoryStrand) GovRow(dir string) GovCondition {
	return GovCondition{
		ID:    "G14",
		Class: GovLane,
		Key:   "memory-unlanded:" + s.Persona,
		Detail: fmt.Sprintf(
			"%s has %d path(s) in %s that no commit holds (%s) and no live session left to land them — the landing runs at a kill (ranger-base-qxvh), so this persona's has already run and left them or was refused; persona memory has no second copy, so read it and commit it by hand",
			s.Persona, len(s.Paths), AbbrevHome(dir), dirtyList(s.Paths)),
	}
}
