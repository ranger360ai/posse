package posse

// ADR 0024 D2 check 4 (ranger-base-ihp7y, from the operator ruling on
// ranger-base-lcuec): AGENTS.md "Landing the plane" says a residual still
// open under a `vuln-private` bead is named by bead id and nothing else —
// no description, path, mechanism or reproduction — until that residual's
// own fix lands and the bead closes. That was prose with no wall. This file
// is the wall's judge: a filter the commit-guard hook pipes its already-
// computed scan text through (the staged additions of every file but the
// beads jsonl — source included since ranger-base-cq3vi — or the
// cleaned commit message — gates.go's existing $posse_added, the same text
// checks 0-3 already read) and that answers which of this repo's currently
// OPEN `vuln-private` beads is named beside more than its own id.
//
// WHY THIS IS A posse SUBCOMMAND AND NOT A SHELL ARM (the bead's own open
// question: "the hook reaching the bd store at all, and what it does when
// it cannot"). Every other arm in this hook is pure POSIX sh for a reason —
// gates.go's own comments catalogue the class of defect that shell-side
// JSON/diff parsing has produced here before (ranger-base-qg0k8's quoting,
// ranger-base-x9xbk's rename blind spot) — but none of those arms needs a
// LIVE answer from an external process with no bound on how long it takes.
// bd's own timeout is a Go-level mechanism (Bd.Timeout, BdTimeout,
// beads.go) built on exec.CommandContext; POSIX sh has no portable
// equivalent that does not mean backgrounding a process and killing it from
// a sibling — the shape AGENTS.md's "Leaked gate-shell children" paragraph
// already warns is a recurring defect on this box, and inventing a new one
// inside every commit on every repo this hook is installed in is a worse
// trade than one more subprocess. Going through the `posse` binary gets
// Bd.Available()'s PATH-shim-aware probe and bd.OpenLabeledAny's own
// --limit 0, both-store-class-correct open filter (beads.go) for free,
// and keeps the judgment in a language with real string handling and a
// unit test, instead of a second implementation in sed that can disagree
// with the first.
//
// FAILS OPEN (ADR 0068's lockout lesson, which the bead cited by name): no
// bd on PATH, bd unreachable, bd erroring for any reason, or no
// vuln-private bead open at all — every one of these returns no hit and
// leaves the commit to every other arm. A wall that refused on "I could
// not find out" rather than "this is wrong" would be exactly ADR 0068's
// class: a refusal with no remedy the committer can perform, since
// rewriting the message or the staged file cannot fix a store the hook
// could not reach.

import (
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
)

// VulnPrivateLabel is the bd label AGENTS.md "Landing the plane" names
// (operator ruling 2026-11-11, ranger-base-lcuec): a bead carrying it is a
// security residual whose DETAIL belongs in the private store alone. A Route
// (ADR 0103 D2), because check 4 and verify-after both read it back.
var VulnPrivateLabel = staticRoute("vuln-private",
	"it is what withholds a bead from a public rendering, and it is an always-verify label (vulnprivate.go, verifyafter.go)")

// VulnPrivateMarker is the filing convention's other way of asking: a bead
// whose description's FIRST non-blank line opens with it ("VULN-PRIVATE:
// name by id only in public text ...") is withheld exactly as a labelled
// one is (ranger-base-yno5e). Case-sensitive and anchored at the start of
// that line, because beads that DISCUSS the convention mention the word in
// prose and ask for nothing.
const VulnPrivateMarker = "VULN-PRIVATE:"

// vulnPrivateAsked says whether an issue asks for check 4's withholding:
// the label, or the marker opening its description's first non-blank line.
func vulnPrivateAsked(is BdIssue) bool {
	if is.Labels.Has(VulnPrivateLabel) {
		return true
	}
	for _, line := range strings.Split(is.Description, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		return strings.HasPrefix(line, VulnPrivateMarker)
	}
	return false
}

// VulnPrivateRule is what a check-4 refusal names.
const VulnPrivateRule = "AGENTS.md \"Landing the plane\" (operator ruling 2026-11-11, ranger-base-lcuec), " +
	"read with ADR 0024 D1: a residual still open under a `vuln-private` bead is named " +
	"by bead id and nothing else — no description, path, mechanism or reproduction — " +
	"until that residual's own fix lands and the bead closes."

// VulnPrivateWayThrough is the content/path-arm remedy: the staged file is
// still on disk and still the writer's own to edit, unlike the message arm
// below.
//
// IT NAMES THE RULE AND NOT A LIST OF BYTES (ranger-base-68631 finding 6).
// The sentence used to promise "a list bullet, backticks, bold and
// surrounding punctuation", over a whitelist of eleven punctuation bytes
// that admitted none of `[id]`, `"id"`, `'id'`, `_id_`, `<id>`, `> id`,
// `| id |`, a bullet glyph, an em dash or a trailing `/` — ten shapes a
// writer types and the remedy said were fine. A remedy that is wrong about
// what it allows is ADR 0068's class one step in: the way through does not
// go through. vulnPrivateBare is the rule now — no LETTER beside the id, in
// any script — so this sentence can be true without enumerating anything.
const VulnPrivateWayThrough = "the way through: write the bare id alone — whitespace, a list bullet or " +
	"numbering, backticks, bold markers, brackets, quotes and punctuation are all " +
	"fine; a LETTER is not, because a word beside the id is the description the " +
	"rule refuses. The detail belongs on the bead, where the audience is already " +
	"the right one. One id is never flagged here: the bead this tree's branch is " +
	"recorded for, whose fix is landing in this commit. So a flagged id names " +
	"ANOTHER hole — or this tree carries no such record, which a session worktree " +
	"always has and a shared checkout never does: write the fragment from your " +
	"worktree."

// VulnPrivateMessageWayThrough mirrors IdentityMessageWayThrough's shape
// (visibility.go): the text is not in a file the writer can edit, it is
// .git/COMMIT_EDITMSG, local and unreplicated until the next commit
// overwrites it.
const VulnPrivateMessageWayThrough = "the way through: rewrite the commit message so the open `vuln-private` id " +
	"stands alone — punctuation and decoration are fine, a LETTER beside the id " +
	"is not, so a description, path, mechanism or reproduction is out. " +
	"Nothing was committed: HEAD is unchanged and your tree " +
	"and index are exactly where you left them. The message you typed is still " +
	"in .git/COMMIT_EDITMSG, a local file that never replicates and that your " +
	"next commit overwrites. One id is never flagged here: the bead this tree's " +
	"branch is recorded for, whose fix is landing in this commit. So a flagged id " +
	"names ANOTHER hole — or this tree carries no such record, which a session " +
	"worktree always has and a shared checkout never does."

// vulnPrivateBare reports whether what is left of a unit after every open
// vuln-private id in it is removed still reads as "named by bead id and
// nothing else": NO LETTER, in any script.
//
// THE RULE IS THE COMPLEMENT OF A WHITELIST, and that is the whole of
// ranger-base-68631 findings 5 and 6. This used to be
// `strings.Trim(rest, " \t.,:;()*+#`-0123456789") == ""`, and the comment on
// that set already said the operative half out loud — "A LETTER IS NEVER IN
// THIS SET" — while the set itself had to guess every byte that is not one.
// It guessed short twice, in opposite directions:
//
//   - `\r` was missing, so a BARE id on a CRLF line was refused with a
//     remedy telling the writer to do the thing they had just done
//     (finding 5). Base rate zero in this tree — `git grep -lI $'\r'` finds
//     no tracked file with a CR and there is no .gitattributes eol policy —
//     but the MESSAGE arm reads text git never normalizes.
//   - ten ordinary quoting and decoration shapes were missing, all of them
//     promised by the remedy sentence (finding 6).
//
// A letter test cannot guess short: descriptive text needs words, a word
// needs a letter, and unicode.IsLetter says so for every script rather than
// for ASCII alone — so a Cyrillic or Han description is refused by the same
// line that refuses an English one, which no byte whitelist of this shape
// was ever going to do. Digits stay allowed, as they were (`1.` numbering,
// and a date beside an id discloses nothing a bd id does not).
//
// ONE EXCEPTION, AND IT IS AN EXACT-MATCH WORD LIST (vulnPrivateLabels,
// ranger-base-cq3vi). Since check 4's content arm reads source and not only
// markdown, this tree's established way of naming a residual in a Go comment
// — `// Residual: <id>.` — is in scope, and a letter test alone reads the
// LABEL as a description: MEASURED 2026-11-14 on ranger-base-cq3vi,
// five of the eight `Residual:` sites in internal/posse red the moment the
// pathspec widens, every one a line a reader would call correct. Dropping the
// label from every site leaves a naked id that says nothing about what it
// is; allowing "any short prefix" reopens a sentence-shaped escape. So each
// maximal run of letters left in the unit must be one of the listed words,
// whole — `residual` passes, `residual mask` does not, and neither does
// `residualmask`. The text is already ASCII-lowercased by vulnPrivateHits, so
// the list is lowercase.
func vulnPrivateBare(rest string) bool {
	word := strings.Builder{}
	flush := func() bool {
		ok := word.Len() == 0 || vulnPrivateLabels[word.String()]
		word.Reset()
		return ok
	}
	for _, r := range rest {
		if unicode.IsLetter(r) {
			word.WriteRune(r)
			continue
		}
		if !flush() {
			return false
		}
	}
	return flush()
}

// vulnPrivateLabels is the whole of what may stand beside an open
// vuln-private id: words that say the id IS a residual and nothing about
// what the residual is. It is a decision, widened only by a reviewed edit —
// the same posture as MarkdownPathspecs and PublicDocsGenres.
var vulnPrivateLabels = map[string]bool{
	"residual":  true,
	"residuals": true,
}

// VulnPrivateArm says which of check 4's two arms a scan is reading. It is
// the one fact about the text that the TEXT cannot carry, and it is the whole
// of ranger-base-gi6ge.
//
// The content arm's text is `git diff --cached -U0 … | grep -a '^+'`
// (gates.go's $posse_added), so every line of it carries a unified-diff `+`
// that is no part of the file. The message arm's text is the cleaned commit
// message, whose lines carry nothing — git normalizes a commit message not at
// all. Only the caller knows which, and the caller always does: gates.go
// renders one arm each (vulnPrivateContentCheck, vulnPrivateSource). Reading
// it off the text would be a guess, and a guess is wrong on the one shape
// that matters — a message every line of which begins with `+`.
//
// THE CONTENT ARM IS THE ZERO, and that is about SKEW rather than taste. A
// rendered hook is a COPY of this binary's render, and only two things
// re-render one — `posse gates install-hooks` and a session create
// (hookfresh.go) — so an installed hook older than the posse on PATH passes
// no arm at all. With the content arm as the zero, that window behaves
// exactly as this tree behaved before this fix: the message-arm hole below
// stays open until the hook is re-rendered, and nothing that worked stops
// working. With the message arm as the zero it would be the CONTENT arm that
// silently lost its continuation reading in that same window — a new hole
// opened by a fix, in the arm that was never wrong.
type VulnPrivateArm bool

const (
	// VulnPrivateContentArm: every line carries a unified-diff `+`.
	VulnPrivateContentArm VulnPrivateArm = false
	// VulnPrivateMessageArm: the lines are the commit message's own.
	VulnPrivateMessageArm VulnPrivateArm = true
)

// vulnPrivateDiffHeader is the token that opens a file in the content arm's
// stream, and the one line of a diff header that no ADDED line can imitate:
// an added line carries the arm's `+`. The shell keeps it (gates.go,
// vulnPrivateContentCheck) and vulnPrivateUndiff below blanks it, so the
// grep and the reader cannot drift into two spellings of one boundary
// (ranger-base-pdcf6).
const vulnPrivateDiffHeader = "diff --git "

// vulnPrivateUndiff discounts ONE leading unified-diff `+` from every line of
// the CONTENT arm's text, so that everything below it reads plain markdown
// and nothing in the markdown reader knows what a diff is. Without it
// `+- <id>` and `+  <description>` both read as column 0 and the continuation
// rule below would be dead in the one arm that reads a file.
//
// IT IS PER-TEXT AT THE ARM BOUNDARY, AND NOT PER-LINE INSIDE THE READER,
// which is ranger-base-gi6ge (escaped from ranger-base-ckcly finding 1). The
// strip used to sit inside the line readers, where it ran on the message
// arm's lines too — and `+` is BOTH a markdown bullet marker and the diff
// marker this discounts, which at column 0 are the same byte. So a message
// line `+ <id>` lost its `+` before vulnPrivateListItem could see a bullet,
// read as prose at indent 1, carried no lazy continuation, and the
// description below it bought a unit of its own and passed SILENT. MEASURED
// 2026-11-14 end-to-end through the shipped subcommand, one open id and a
// description on the next line at column 0: `- <id>`, `* <id>` and `1. <id>`
// each rc 1, `+ <id>` rc 0 — and `+ <id>` with the description INDENTED rc 1,
// so one space was the whole of the difference.
//
// The comment that used to sit here reasoned the risk away: a message line
// that genuinely begins with a `+` "loses a column of indent, which can only
// make a unit narrower." It loses a column of indent AND its list-item
// identity, and since ranger-base-ckcly the list-item identity is what
// carries the continuation — so "narrower" was narrower by exactly the line
// that holds the description. That understatement is what hid this.
//
// Stripping here keeps the marker's one reader in one place and leaves `+` a
// plain bullet everywhere else: the content arm still reads `++ <id>` as a
// bulleted id (one `+` survives the strip), and the message arm reads
// `+ <id>` as one.
//
// AND A `+++` HEADER IS A FILE BOUNDARY, NOT A DROPPED LINE
// (ranger-base-4og5l). The content arm's text used to be
// `… | grep -a '^+' | grep -av '^+++'` — one stream of every staged file's
// added lines with no file boundary left in it — so the unit grouping ran
// ACROSS files: a markdown list item opened in an early file (by path order)
// kept its unit open over every later file's added lines until a blank added
// line appeared. The shape AGENTS.md's own ruling prescribes is a "Not closed
// here" section of bare ids, and such a section is usually the last thing in
// its file, so the last bare id's unit was continued by whatever the next
// file added. MEASURED 2026-11-21 through the shipped subcommand, two stdins
// of added lines:
//
//	(i)  `- <open id>` then `\t// a later file's added line`   HIT, rc 1
//	(ii) `## Not closed here`, a blank line, `- <open id>`     clean, rc 0
//
// The remedy the refusal prints — "write the bare id alone" — had already
// been performed, which is ADR 0068's class, so the `+++` line the second
// grep discarded comes through to here instead and lands as a BLANK line:
// the one token this grouping already reads as "close every open unit".
// The header's path is discarded with it — this judge prints no text and has
// no business carrying one — and the discount stays what it was, ONE reader
// of the diff format at the arm boundary with nothing below it knowing what
// a diff is.
//
// A HEADER IS KNOWN BY ITS POSITION, NOT BY ITS PREFIX (ranger-base-pdcf6,
// escaped from ranger-base-4og5l; named as finding 2 of ranger-base-x78s5).
// No prefix test can do this job. In a `-U0` stream of added lines an added
// line whose own text begins `++` ARRIVES as `+++`, and one that begins
// `+++ b/` arrives as `++++ b/` — so `^+++` blanks content, and `^+++ b/`
// blanks it too, over a shape a tracked file already holds
// (etc/herdr/herdr-bob/darwin-portability.patch carries three content lines
// beginning `+++ b/`). ranger-base-4og5l's own comment named that collision
// and reasoned it away as "read exactly as it was read before": it was not.
// The grep it replaced DROPPED such a line, leaving the lines around it
// ADJACENT so a continuation still continued its id; blanking CLOSED the
// unit instead. That is a fail-open in the control that keeps an open
// residual's detail off this public tree, and it is this bead's.
//
// What distinguishes a header is that it is NOT AN ADDED LINE — every added
// line carries the arm's `+` — and that it sits where git puts it. So the
// pipeline keeps the `diff --git ` line as well (gates.go,
// vulnPrivateContentCheck), which no added line can begin with for the same
// reason, and the two blanked shapes here are: a line beginning
// `diff --git `, and a `+++ ` line IMMEDIATELY AFTER one. In the filtered
// stream those are adjacent for every file git emits — `index`, `--- a/…`
// and `@@` are all dropped by the grep. Every other line, `+++` ones
// included, takes the one-`+` discount and reads as content.
//
// WHY THE SECOND BLANKING IS CONDITIONAL AND NOT POSITIONAL ALONE
// (ranger-base-tcho6, correcting what this comment used to say). It is NOT
// because of a file with no `+++` line at all — a pure rename, a mode
// change, an empty new file. That premise is right and the inference from it
// was wrong: the next thing in such a file's stream is the NEXT file's
// `diff --git ` line, which the first case blanks whatever `atFile` says, so
// a positional-alone reading (`case atFile:`) handles those files
// identically. The two readings can only disagree on a line after a
// `diff --git ` that is neither a `+++ ` header nor another `diff --git `,
// and git emits no such line: MEASURED 2026-11-21 over the content arm's
// real filtered stream, `root..HEAD` as one staged diff gives 2,176 file
// headers, 2,176 of them followed by a `+++ ` line, 0 exceptions, and a
// fixture carrying both real no-`+++` shapes has each such header followed
// by the next file's `diff --git `.
//
// The guard is load-bearing against the READER's input instead, because
// RunGatesVulnPrivateScan judges ARBITRARY text while git does not: the arm
// pipes a filtered diff in, but the subcommand reads whatever its stdin
// holds, so a `diff --git ` line followed IMMEDIATELY by a content line is a
// text a caller can hand it — and positional alone blanks that content line.
// The pin is vulnprivate_test.go, "a content line immediately after a
// `diff --git` line is content", with its control beside it; before it,
// `case atFile:` survived internal/posse arms 1, 2 and 3 whole and the
// treepins commit-gate pins.
//
// SKEW GOES THE SAFE WAY ROUND, the same question VulnPrivateArm answers for
// `--message`: an installed hook OLDER than the posse on PATH still greps the
// headers away — both of them, since ranger-base-pdcf6 — so the blanking
// below is inert and that window behaves exactly as this tree behaved before:
// fail-closed for the collision row above, fail-open across file boundaries,
// the bug stays open until the hook is re-rendered and nothing that worked
// stops working. The other order (a hook newer than the binary) can only be
// reached by downgrading posse after an install, since the only two things
// that render a hook — `posse gates install-hooks` and a session create,
// hookfresh.go — render it from the binary that is running.
//
// AND A THIRD SKEW IS WHAT SENDS A SEAT TO THIS FILE AT ALL: the BINARY
// against the TREE, rather than the hook against the binary
// (ranger-base-wiklv). Both orders above are hook-vs-binary, and neither
// explains what a seat sees. A hook is rendered FROM the posse on PATH at
// every session create, so those two agree and the hook wall reads green —
// while that binary can be any number of landed commits behind main, and in
// this arm the binary IS the judge. So the refusal a seat reads and the fix
// a seat reads here can both be current and still disagree, with nothing on
// screen to break the tie. MEASURED 2026-11-22, this fix landed and the
// bead's own repro fed to the posse on PATH: still refused, because that
// install was 0.5.3+00601dfe, built 2026-11-21 06:26, 150 commits behind
// main. ranger-base-cso5z is what that costs — the same bug re-filed three
// hours after the fix landed, closed with no code change.
//
// THE TIE-BREAKER IS NOT IN THIS FILE and is not to be re-derived from it:
// `posse gates <persona>` counts the landed commits the judging binary is
// missing and breaks them out by what they judge. MEASURED 2026-11-22 from
// the seat whose repro had just red: its "judging a commit-time gate" row
// named bfc068fa, eb3f34fc and e3a389ac — this fix and its two corrections,
// nothing else — and printed the remedy, `make install`, which is an
// operator's hand and no seat's. That is the reading every commit-guard
// refusal already ends by pointing at (gates.go, hookJudgeFunc, from
// ranger-base-li3up, whose cost was this same arm), so read it BEFORE
// reproducing $posse_added by hand. A freshness DOOR that refuses instead
// was priced and declined (ranger-base-v81vo §4): it would red every seat
// for the whole gap between a landing and an install, over a condition no
// seat can fix.
//
// ranger-base-wiklv ITSELF WAS NOT THAT SKEW, and the distinction is the
// reason this file keeps both paragraphs. It was filed 2026-11-21 01:28,
// 55 minutes after ranger-base-4og5l (00:33) and 6h49m before that fix
// landed (08:17) — two seats finding one bug in the same hour from
// different work, which no reading of any binary would have prevented. It
// asked for one thing those rows did not already cover, the symmetric
// escape across the boundary, and ranger-base-cso5z pinned that meanwhile.
//
// AND THE BOUNDARY IS EXACT, MEASURED 2026-11-21 over the whole tracked tree
// (2,115 files, 688,033 added lines, every bd id in them read as an open
// vuln-private id): with the headers, judging the tree as ONE staged diff
// flags the same (file, id) pairs as judging each file on its own — 0 pairs
// of difference either way. Without them the same corpus mis-attributes 3
// pairs across a file boundary, which is this bug caught in the live tree
// and not only on a fixture. docs/notes.d/ranger-base-4og5l.md has the
// method.
func vulnPrivateUndiff(text string) string {
	lines := strings.Split(text, "\n")
	atFile := false // the line before this one opened a file
	for i, line := range lines {
		switch {
		case strings.HasPrefix(line, vulnPrivateDiffHeader):
			lines[i] = ""
			atFile = true
		case atFile && strings.HasPrefix(line, "+++ "):
			lines[i] = ""
			atFile = false
		default:
			lines[i] = strings.TrimPrefix(line, "+")
			atFile = false
		}
	}
	return strings.Join(lines, "\n")
}

// vulnPrivateUncomment cuts a leading `//` comment marker and ONE following
// space, so the markdown the readers below judge is the markdown a Go
// comment's writer sees.
//
// THE MARKER AND ONE SPACE is go/doc/comment's own reading of a doc comment
// — `// ` is the gutter and `//\t` opens a code block — and it is load-
// bearing twice over. Cut LESS (the marker alone) and a tab-indented comment
// line lands in the same column as the prose above it, each its own unit, so
// a bare id written under a sentence in a comment is not charged to it:
// ranger-base-68631 finding 1's escape read upwards, "the text above an
// indented bare id is the same escape upside down", open again in `.go`.
// Cut MORE (every leading space) and a bulleted comment's own continuation
// lines land in the bullet's column and stop continuing it. Replacing the
// marker with SPACES rather than cutting it is a third answer and a worse
// one: comment content then sits two columns DEEPER than the code around it,
// so a struct's or a func's line absorbs the whole comment block below it
// (MEASURED 2026-11-21, census over the tracked tree: that variant red 16
// sites where this one reds 9).
//
// WHY ONLY `//` (ranger-base-4og5l). A comment-marker line used to open no
// block at all: vulnPrivateListItem reads a bullet after leading whitespace
// and a `/` is not one, so no line of a Go comment could POP an earlier list
// item, and the tidy spelling `//   - <id>` read as a CONTINUATION of
// whatever was above rather than as a list item of its own. MEASURED
// 2026-11-21 through the shipped subcommand, three added lines in one stdin:
//
//	`- an earlier bullet`, `// a go comment line`, `//   - <open id>`   HIT, rc 1
//
// So the only reliable way to name an open residual's id in Go source was to
// not name it there — ranger-base-dw2du's commit did exactly that, forced by
// the tool rather than chosen. `//` is the whole of what needs cutting
// because it is the only comment marker in this tree's languages that this
// reader does not already see through: `#` opens a heading, `*` and `-` are
// bullet markers (`* <id>` is already a list item), and a `/*` block comment
// appears in no tracked `.go` file of this tree (MEASURED 2026-11-21:
// `git grep -n '^\s*/\*'` over the tracked tree finds none). A marker only
// counts at the head of the line, so `fmt.Println("// - <id>")` is unchanged.
//
// WHAT IT COSTS, MEASURED 2026-11-21 over the whole tracked tree (2,115
// files, every bd id in them read as an open vuln-private id, each file as
// if wholly added): 30 (file, id) pairs stop being flagged and 9 start.
// The 30 are the comment reading's own point — THREE of them live open
// vuln-private ids, each a `// Residual: <id>.` line inside a struct body
// whose opening line used to take every tab-indented line under it, so the
// refusal was over a remedy the writer had performed. (Their sites stay on
// the bead: AGENTS.md's ruling says a still-open residual is named by id and
// nothing else, and a census row is a path.) The 9 are all one shape: an id
// on its own line inside a tab-aligned table in a doc comment, under the
// text of the row above it, which is the indented-bare-id rule above doing
// in `.go` what it has always done in markdown — eight of them one file's
// door tables
// (internal/treepins/treewidedoor_qa_test.go), none of them a currently open
// vuln-private id, and all of them remediable with a blank comment line.
// docs/notes.d/ranger-base-4og5l.md has the method and the full lists.
func vulnPrivateUncomment(line string) string {
	ind := vulnPrivateIndent(line)
	rest := line[ind:]
	if !strings.HasPrefix(rest, "//") {
		return line
	}
	n := 2
	for n < len(rest) && rest[n] == '/' {
		n++
	}
	if n < len(rest) && rest[n] == ' ' {
		n++ // the gutter space, and never a TAB — see above
	}
	return line[:ind] + rest[n:]
}

// vulnPrivateIndent is the column a line's content starts at.
func vulnPrivateIndent(line string) int {
	n := 0
	for n < len(line) && (line[n] == ' ' || line[n] == '\t') {
		n++
	}
	return n
}

// vulnPrivateListItem reports whether a line opens a markdown LIST item — a
// bullet or a numbered item — as opposed to a heading or ordinary prose.
// A list marker needs whitespace after it, which is both markdown's own rule
// and what keeps `**bold**` on an indented line from reading as a bullet and
// buying itself a unit.
//
// It is separate from vulnPrivateOpensUnit because a list item is the only
// block here that takes a LAZY CONTINUATION — see vulnPrivateUnits.
func vulnPrivateListItem(line string) bool {
	s := strings.TrimLeft(line, " \t")
	if s == "" {
		return false
	}
	switch s[0] {
	case '-', '*', '+':
		return len(s) == 1 || s[1] == ' ' || s[1] == '\t'
	}
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	return i > 0 && i < len(s) && (s[i] == '.' || s[i] == ')')
}

// vulnPrivateOpensUnit reports whether a line begins a markdown block of its
// own — a list item or a heading — rather than continuing the one above it.
func vulnPrivateOpensUnit(line string) bool {
	if vulnPrivateListItem(line) {
		return true
	}
	s := strings.TrimLeft(line, " \t")
	return s != "" && s[0] == '#'
}

// vulnPrivateUnits groups lines into the blocks the bareness test judges:
// each line's index maps to the index of the line that OPENS its block, so a
// bullet and the lines that continue it are one unit.
//
// WHY A UNIT AND NOT A LINE (ranger-base-68631 finding 1). The check was
// strictly per-line, and the shape AGENTS.md's own ruling prescribes is a
// "Not closed here" SECTION — so a description on the line BELOW a bare id
// passed clean, MEASURED end-to-end through the shipped subcommand:
//
//   - <open id> <text>      flagged, rc 1
//   - <open id>\n  <text>   SILENT, rc 0
//
// The second is how anyone writes a bullet with detail under it, and it is
// the whole of what this file exists to refuse. A unit is a bullet plus its
// continuation, in BOTH directions — a bare id indented under a line that
// carries the text is the same escape read upwards — and the grouping is one
// pass with a stack, so the cost is linear in the text however deep it nests.
//
// AND THE CONTINUATION IS LAZY, NOT INDENTED (ranger-base-ckcly finding 1,
// escaped from the fix above). The pop loop dropped every opener at or past
// the current line's indent, so text at COLUMN 0 under a top-level bullet
// bought a unit of its own and passed SILENT — one space fewer than the
// indented shape this grouping was written to catch:
//
//   - <open id>\n  <text>   flagged, rc 1
//   - <open id>\n<text>     SILENT, rc 0, before this
//
// Markdown reads the second as a lazy continuation of the list item, so a
// line that does not open a block of its own never pops a LIST item off the
// stack, whatever its indent. It is the list item alone, and not every
// opener: a heading wrapped onto a second line is NOT a lazy continuation —
// its second line opens a new paragraph — and charging one to the heading
// above it reds a bare id written under a wrapped `### Finding N: …`, which
// this tree already contains (docs/notes.d/ranger-base-nr3qf.md, MEASURED:
// 2 ids newly flagged over 674 tracked markdown files by the wider rule,
// 0 by this one).
//
// THREE RESIDUALS ARE DELIBERATE, and the first is the PARAGRAPH:
//
//	## Not closed here\n\n- <open id>\n\n<text>   SILENT, rc 0
//
// A blank line closes every open unit, so a description in its own paragraph
// below the section is not charged to the ids above it. Widening to the
// paragraph or to the SECTION was weighed and refused: ranger-base-lcuec.md's
// own "Not closed here" names ordinary beads — not vuln-private, and so not
// this check's business at all (TestVulnPrivateHitsIgnoresUnknownIDs) — in
// full sentences, in the same section as the bare ids. Section scope reds
// that document, which is a refusal with no remedy the writer can perform
// over text the rule does not bind: ADR 0068's class, bought to close a
// shape nobody has typed. The continuation rule has no such cost, so it
// lands and the paragraph stays open, stated here and pinned as deliberate
// by TestVulnPrivateHitsLeavesTheSeparateParagraphOpen.
//
// The second is a description written as a block of its OWN under the bare
// id — a nested bullet, a numbered item, a heading:
//
//   - <open id>\n  - <text>   SILENT, rc 0
//
// That one is bought rather than merely left: ranger-base-lcuec.md's own
// section names ANOTHER bead, in a sentence, in a nested bullet under a bare
// id, and charging it upwards reds that document for text the rule does not
// bind. Pinned as a control in
// TestVulnPrivateHitsFlagsADescriptionOnTheContinuationLine.
//
// The third is a prose RUN at column 0 with no list item above it:
//
//	<open id>\n<text>   SILENT, rc 0
//
// Markdown reads that as one paragraph and this grouping reads two units,
// because a non-opener continues a LIST item and nothing else. A BLOCKQUOTED
// bullet falls inside this one rather than beside it (ranger-base-uc338's
// shape census): nothing here reads `>` as anything, so `> - <id>` is prose
// and `> <text>` under it has no list item above it. Closing it —
// letting a non-opener continue a non-opener too — was MEASURED at 36 ids
// newly flagged over the 679 tracked markdown files of this tree, every one
// of them ordinary prose naming a bead id on its own line, so it is ADR
// 0068's class again and stays open. The remedy AGENTS.md prescribes is a
// bulleted "Not closed here" section, which the first rule above covers.
//
// And one more the TEXT cannot carry: the content arm reads ADDED lines
// only, so a continuation already in the file is not in $posse_added at all
// — the same bound checks 0-3 share, and not this grouping's to fix.
func vulnPrivateUnits(lines []string) []int {
	// Every rule below asks a markdown question about a line, so a comment
	// marker is cut once, here, and nothing downstream knows what a
	// comment is (vulnPrivateUncomment, ranger-base-4og5l). It is the
	// grouping's own reading and not the unit's TEXT: vulnPrivateBare asks
	// about letters, and a `/` is not one, so the bareness test never cared.
	uncommented := make([]string, len(lines))
	commented := make([]bool, len(lines))
	for i, line := range lines {
		uncommented[i] = vulnPrivateUncomment(line)
		commented[i] = uncommented[i] != line
	}
	lines = uncommented
	unitOf := make([]int, len(lines))
	var openers []int // stack of opener line indices, by ascending indent
	prev := -1        // the last line that was neither blank nor closed out
	for i, line := range lines {
		unitOf[i] = i
		if strings.TrimSpace(line) == "" {
			openers = openers[:0] // a blank line closes every open unit
			prev = -1
			continue
		}
		// AND SO DOES A COMMENT BLOCK'S EDGE (ranger-base-4og5l). A `//`
		// block is a document of its own and the code around it is no part
		// of it, so the transition either way closes every open unit —
		// exactly as the file boundary does one level up (vulnPrivateUndiff).
		// Without it the comment reading above buys a NEW false positive in
		// place of the one it fixes: the compliant shape
		// `// Not closed here:\n// - <open id>` ends a comment block on a
		// list item, so the `func` line below it read as that bullet's lazy
		// continuation and red the one spelling AGENTS.md prescribes
		// (MEASURED 2026-11-21: bwraphide_qa_test.go's own section, one of
		// 10 sites the comment reading red before this line went in).
		if prev >= 0 && commented[i] != commented[prev] {
			openers = openers[:0]
		}
		prev = i
		ind := vulnPrivateIndent(line)
		opens := vulnPrivateOpensUnit(line)
		for len(openers) > 0 {
			top := openers[len(openers)-1]
			if !opens && vulnPrivateListItem(lines[top]) {
				break // markdown's lazy continuation of that list item
			}
			if vulnPrivateIndent(lines[top]) < ind {
				break
			}
			openers = openers[:len(openers)-1]
		}
		if len(openers) > 0 && !opens {
			unitOf[i] = unitOf[openers[len(openers)-1]]
			continue
		}
		openers = append(openers, i)
	}
	return unitOf
}

// vulnPrivateHits reports which of ids is named, in some UNIT of text
// (vulnPrivateUnits: a line and the lines that continue it), beside
// anything vulnPrivateBare refuses — the shape AGENTS.md "Landing the plane"
// refuses. Every id present in a unit is stripped from it before the
// bareness test runs, so "- ranger-base-a, ranger-base-b" reads as bare for
// both (two bare ids sharing one bullet, exactly the form
// ranger-base-lcuec.md's own "Not closed here" uses), and an id entirely
// absent from text costs nothing beyond one strings.Contains.
//
// SO EVERY OPEN ID MUST BE PASSED, and an id the CALLER wants to let by is
// dropped from the returned slice and never from ids (ranger-base-n2veh,
// escaped from ranger-base-ed07e). The sentence above is an invariant over
// what is passed, not a promise this function can keep on its own: hold one
// id back and its own letters stop being stripped, so they are read as a
// description of whatever other id shares the unit, and `- <held>, <other>`
// is refused naming <other> over a remedy the writer already performed.
// RunGatesVulnPrivateScan's own-bead exemption is the only such caller and
// it filters the result.
//
// ids are bd's own issue ids — alnum and a hyphen, dispatch.go's beadIDRe —
// so a literal strings.ReplaceAll never needs escaping the way a shell ERE
// would.
//
// CASE-INSENSITIVE (ranger-base-68631 finding 7). It was strings.Contains
// over the text as typed, so `- RANGER-BASE-<ID> heap overflow` was
// invisible — the lowest-cost miss of that bead's seven and the least likely
// to be typed, but a check whose whole job is a mechanical reading of an id
// has no business caring how the writer shifted it. The fold is done ONCE
// over the whole text rather than per comparison: a bd id is ASCII, so
// ASCII-folding it is exact, and nothing downstream reads the text's case —
// vulnPrivateBare asks about letter-ness, which survives folding, and
// vulnPrivateHitLine prints the id as the CALLER spelled it and never the
// line (which is the one thing this check exists to keep out of a terminal).
func vulnPrivateHits(text string, ids []string) []string {
	if text == "" || len(ids) == 0 {
		return nil
	}
	lower := strings.ToLower(text)
	// folded ids, paired with the caller's own spelling for the report.
	type foldedID struct{ id, folded string }
	present := make([]foldedID, 0, len(ids))
	for _, id := range ids {
		if id == "" {
			continue
		}
		if f := strings.ToLower(id); strings.Contains(lower, f) {
			present = append(present, foldedID{id, f})
		}
	}
	if len(present) == 0 {
		return nil
	}
	lines := strings.Split(lower, "\n")
	unitOf := vulnPrivateUnits(lines)
	units := make(map[int]string, len(lines))
	order := make([]int, 0, len(lines))
	for i, line := range lines {
		u := unitOf[i]
		if _, seen := units[u]; !seen {
			order = append(order, u)
		}
		units[u] += line + "\n"
	}
	hit := make(map[string]bool, len(present))
	for _, u := range order {
		unit := units[u]
		var inUnit []foldedID
		for _, p := range present {
			if strings.Contains(unit, p.folded) {
				inUnit = append(inUnit, p)
			}
		}
		if len(inUnit) == 0 {
			continue
		}
		rest := unit
		for _, p := range inUnit {
			rest = strings.ReplaceAll(rest, p.folded, "")
		}
		if !vulnPrivateBare(rest) {
			for _, p := range inUnit {
				hit[p.id] = true
			}
		}
	}
	if len(hit) == 0 {
		return nil
	}
	out := make([]string, 0, len(hit))
	for id := range hit {
		out = append(out, id)
	}
	sort.Strings(out)
	return out
}

// vulnPrivateHitLine is one flagged id's line in RunGatesVulnPrivateScan's
// output — which the shell arm folds straight into $posse_bad (gates.go) —
// and it is deliberately the only thing about the match that prints: never
// the line, never the description, which is the one thing this check
// exists to keep out of a terminal and refusals.log alike (the same
// class-only rule ADR 0048 D2 and ADR 0050 D2 already hold a CONFIGURED
// pattern's value to).
//
// It names the UNIT and not the line (ranger-base-68631 finding 1): the
// scope is a line plus whatever continues it, and a committer told "a line
// here" who then reads a clean-looking bullet has been sent to the wrong
// place to look. Which line it was stays withheld either way.
//
// It says CONTINUING and not "indented under" (ranger-base-ckcly finding 1):
// markdown's lazy continuation sits at column 0, so the old wording sent a
// committer looking for an indent that is not there.
func vulnPrivateHitLine(id string) string {
	return "  " + id + ": a line here, or a line continuing it, carries more than the bare id — the text is withheld (AGENTS.md \"Landing the plane\")\n"
}

// vulnPrivateOwnBead answers which bead the COMMITTING TREE was cut for, so
// check 4 can leave that one id alone. "" is "this tree answers for no bead",
// and it is the only honest answer for a tree with no record — never a guess.
//
// WHY THERE HAS TO BE AN EXEMPTION AT ALL (ranger-base-ed07e). AGENTS.md
// "Landing the plane" says a public commit message or notes fragment MAY
// describe the hole its fix CLOSES; only a residual still OPEN is named by
// bead id and nothing else. This check judges by LIVE bead status, and a
// dispatched fix cannot close its bead before it commits — the close is what
// fast-forwards the branch onto the repo's branch, so closing first strands
// the work in a tree that is retired. For the whole of the window in which a
// vuln-private fix is committable, its own bead is open, and the wall read
// the fix's own subject line as a disclosure of the hole it was closing.
//
// MEASURED 2026-11-14 on this repo's main: SEVEN commits whose entire
// subject is a bare bead id, 2026-11-13 16:48 through 2026-11-14 00:18 —
// ranger-base-76mcd, -g8fmb, -yaha3, -a544g, -wj93u, -k06gw, -heypq, every
// one of them a vuln-private bead's own fix, every one of them with no
// subject, no body and no fragment. Zero in the 2,590 commits up to and
// including check 4's own landing. That is AGENTS.md's provenance rule ("599 of 608
// commits on main name a bead, and everything that asks 'why is this here'
// reads that") answered with an id and nothing else, and three of those
// fixes' notes fragments held back on their beads, unlanded
// (ranger-base-g8fmb, -yaha3, -wj93u — the three instances this bead was
// filed over). The alternative decision, a documented landing order, has no
// order to document: close-then-commit races the launcher's fast-forward,
// and a follow-up commit after the close is a commit in a retired tree.
//
// THE SIGNAL IS THE BRANCH RECORD AND NEVER A PARSE OF A NAME.
// `branch.<branch>.posseBead` (beadKey) is written at every launch into a
// session tree and says which bead that tree was cut FOR — the same record
// landClosedTrees refuses to guess past, and `unaccountedFor` says why a
// parse of the session NAME is not an answer: SessionForBead joins persona,
// repo and bead with '-' and all three may contain one. A tree with no
// record gets no exemption, which is the shared checkout's `main`: there the
// committer is one of eleven personas and git cannot say which, so the
// remedy sentences send them to their worktree instead of guessing.
//
// A DETACHED HEAD STILL HAS A BRANCH RECORD. A container-tier seat is
// launched on a detached HEAD on purpose, because a ref-less commit is what
// buys the `:ro` common dir (PrepareSessionHead, ranger-base-t4f1), so
// `symbolic-ref` answers nothing there. The branch its work belongs to is
// the one `spliceDetachedWork` puts it back on, and that branch is derivable
// from the linked worktree's own admin dir name, which IS the session
// (SessionBranch: "the branch is derivable from the name alone — which is
// what lets a kill or a merge find the branch with nothing but the meta").
// The derivation names the BRANCH only; the bead still comes from the
// record, so a worktree someone made by hand gets nothing.
//
// THE RESIDUAL, stated rather than closed: a commit in a session tree that
// describes its own bead's hole WITHOUT carrying the fix — a WIP commit, or
// a session that lands a fragment and is then blocked — publishes that
// description. No commit-time wall can tell a fix from a WIP, and the one
// signal that could (the bead closing) is the signal that is unavailable by
// construction, which is the whole of why this exemption exists. What bounds
// it is that the exempted id is the committing tree's OWN: the writer is the
// one person who both knows the hole and is landing against it.
func vulnPrivateOwnBead(dir string) string {
	if branch, err := git(dir, "symbolic-ref", "--short", "HEAD"); err == nil && branch != "" {
		return beadOf(dir, branch)
	}
	gitDir, err := git(dir, "rev-parse", "--git-dir")
	if err != nil || filepath.Base(filepath.Dir(gitDir)) != "worktrees" {
		return ""
	}
	return beadOf(dir, SessionBranch(filepath.Base(gitDir)))
}

// RunGatesVulnPrivateScan is check 4's judge: stdin is the text a
// commit-guard arm already computed (the staged additions, or the
// cleaned commit message — gates.go's $posse_added either way), arm says
// WHICH of those two it is, dir is the repo whose beads store answers, and
// the return says whether anything was printed — which is also the whole of
// what the shell side needs to know (gates.go's posse_vp_check: empty output
// is a clean scan, exactly posse_check's own idiom).
//
// ARM IS A PARAMETER AND NEVER A READING OF THE TEXT (VulnPrivateArm, and
// ranger-base-gi6ge): the content arm's lines each carry a unified-diff `+`
// and the message arm's carry nothing, `+` is also a markdown bullet marker,
// and at column 0 the two are the same byte. The caller knows; the text does
// not say.
//
// THE QUERY RUNS ONCE PER CALL, not once per candidate id in the text:
// bd.OpenIssues already pages --limit 0 and already drops closed rows
// on both store classes bd ships (beads.go, OpenLabeledAny's own doc) —
// the exact "still open" set this check needs, and not what a bare
// `bd list --status open` would answer (beads.go: in_progress, blocked and
// deferred are open questions too).
//
// THE ID SET IS THE LABEL OR THE MARKER (ranger-base-yno5e): an open bead
// is withheld when it carries VulnPrivateLabel OR its description's first
// non-blank line opens with VulnPrivateMarker — the filing convention's own
// words for asking. Keyed on the label alone, a writer who wrote the line
// and forgot the label asked for withholding and got none; MEASURED
// 2026-11-13, three open beads were in exactly that shape (ranger-base-
// u0ynq). So the one query is now bd.OpenIssues — the same open set
// OpenLabeledAny means, without the label filter — and both arms are read
// off its rows.
//
// ONE OPEN ID IS DROPPED BEFORE THE SCAN: the bead `dir`'s own branch is
// recorded for (vulnPrivateOwnBead). AGENTS.md already allows a fix to
// describe the hole it CLOSES, and this is the only place that permission
// can be realized — the fix must commit while its bead is still open.
func RunGatesVulnPrivateScan(bd Bd, dir string, arm VulnPrivateArm, stdin io.Reader, stdout io.Writer) (hit bool) {
	// FIRST, ahead of every early return and whatever the verdict: the commit
	// guard that called us is this repo reporting itself to G12 (ADR 0092
	// D10.1, hooksighting.go). A commit whose staged text is nothing but file
	// boundaries returns two lines down having read no bd and no git, and it
	// is still a sighting — the fact recorded is that a hook of this repo
	// execs this binary, which that commit proved.
	recordHookSighting(dir)
	content, err := io.ReadAll(stdin)
	if err != nil || len(content) == 0 {
		return false
	}
	text := string(content)
	if arm == VulnPrivateContentArm {
		text = vulnPrivateUndiff(text)
	}
	// NOTHING BUT FILE BOUNDARIES IS NOTHING TO JUDGE, and that is what keeps
	// this arm's cost where it was (ranger-base-4og5l). Since the `+++`
	// headers come through instead of being grepped away, a commit that
	// stages only DELETIONS has a non-empty $posse_added — every one of its
	// lines a header — where before it had none and the shell's own
	// `[ -n "$posse_added" ]` skipped the arm. Asked here rather than in the
	// shell for the same reason every other fact about the text is: the
	// boundary is this file's own notion, and a second emptiness test in sh
	// would be a copy of it to keep in sync. Before the bd query, so such a
	// commit pays no subprocess at all.
	if strings.TrimSpace(text) == "" {
		return false
	}
	if !bd.Available() {
		return false
	}
	issues, err := bd.OpenIssues(dir)
	if err != nil {
		return false
	}
	ids := make([]string, 0, len(issues))
	for _, is := range issues {
		if vulnPrivateAsked(is) {
			ids = append(ids, is.ID)
		}
	}
	if len(ids) == 0 {
		return false
	}
	// EVERY open id goes INTO the scan, and the exemption comes off what
	// comes OUT (ranger-base-n2veh, escaped from ranger-base-ed07e).
	// vulnPrivateHits strips the ids it finds in a unit before asking
	// whether any letter is left, so an id held back from the call is an id
	// whose own letters are read as a description of whatever OTHER open id
	// shares its unit: `- <own>, <other>` was REFUSED naming <other>, over a
	// remedy — "a flagged id names ANOTHER hole", "write the bare id alone" —
	// the writer had already performed. That is ADR 0068's class, and it is
	// the cost the doc comments here cite as the one to avoid. Dropping the
	// own id from the REPORT is the same exemption over a unit the function
	// can still read whole, so vulnPrivateHits' stated invariant — every id
	// present in a unit is stripped from it — stays true of every call.
	flagged := vulnPrivateHits(text, ids)
	// Asked only once something is flagged, so a clean commit message pays
	// no git call at all — the same reason the bd query sits behind
	// Available() rather than in front of it.
	if len(flagged) > 0 {
		if own := vulnPrivateOwnBead(dir); own != "" {
			kept := flagged[:0]
			for _, id := range flagged {
				// EqualFold because vulnPrivateHits is case-insensitive and
				// this has no business being stricter than the thing it
				// reads: the record is bd's own id as posse wrote it, but a
				// committer who shifted the id in their message is still
				// naming their own bead.
				if strings.EqualFold(id, own) {
					continue
				}
				kept = append(kept, id)
			}
			flagged = kept
		}
	}
	for _, id := range flagged {
		fmt.Fprint(stdout, vulnPrivateHitLine(id))
	}
	return len(flagged) > 0
}
