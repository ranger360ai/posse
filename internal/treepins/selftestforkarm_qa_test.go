package treepins

// PARKED QA pin for ranger-base-t07yx finding 1, found verifying
// ranger-base-7hx87's close under ranger-base-kl9ui.
//
// THE DEFECT. ranger-base-7hx87 was an arm of `scripts/test-times.sh
// --self-test` reporting a line absent when what had failed was the matcher,
// and 0b5c1c4 fixed it by taking the fork out of the two `printf | grep -q`
// conditions. One line below them, the cross-check arm still reads
//
//	got_mnt=$(printf '%s' "$out" | sed -n 's/.*DISK: [0-9]* MB free on \(.*\) — .*/\1/p' | head -1)
//
// (scripts/test-times.sh:831). A `sed` that is signalled, or that cannot be
// forked under load — the condition the 2026-09-02 sighting happened in —
// yields an empty $got_mnt, and the arm then reports the DISK line as naming
// nothing. MEASURED 2026-09-05 at 51b1195, two consecutive lines of ONE run
// with a `sed` on PATH whose whole body is `kill -TERM $$`:
//
//	ok    disk: the preflight line names free MB, the filesystem and what fills it
//	FAIL  disk: the line names ''; df says $TMPDIR is on '/System/Volumes/Data'
//
// The fixed arm and the arm below it disagree about the same $out, and the
// second one is wrong. That contradiction is what this pin holds, because it
// needs no tolerance and no fixture: one run, two arms, and only the
// apparatus between them.
//
// It matters here rather than in some cold corner because `make test` runs
// verify-test-times FIRST, so this reds a suite before a single package runs,
// with a message about a DISK line — the least likely thing a reader connects
// to their diff. That is the whole reason ranger-base-7hx87 was a P2.
//
// UN-SKIPPED by ranger-base-t07yx, which took the fork out of the arm. The
// cross-check now reads the mount point out of $out with `line_after` and
// `${...}`, and asks df for the expectation in one capture that bash parses
// rather than a `df | awk` pipeline — so neither side of the comparison can be
// emptied by a matcher that never ran. MEASURED after the fix: with the same
// dying `sed` on PATH both disk arms report ok, where before the second said
// the line named ''.
//
// The arm also stopped conflating the two failures it can have. When df itself
// produces no table there is nothing to compare against, and saying "the line
// names ''" would blame the script for the box; it now says THIS ARM DID NOT
// RUN and dumps $out.
//
// The control arm below is not decoration. A probe that sabotages `sed` could
// pass by breaking the run so thoroughly that neither disk arm reports at all,
// so the same self-test has to be shown green and both arms ok with the real
// `sed` on PATH before the sabotaged run is allowed to mean anything.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

const (
	// The two arm texts this pin rests on, spelled as the script prints them.
	sfPreflightOK = "ok    disk: the preflight line names free MB"
	sfCrossOK     = "ok    disk: the line names the filesystem df attributes"
	sfCrossFAIL   = "FAIL  disk: the line names ''"
)

// sfSelfTest runs the self-test with dir prepended to PATH (empty for none)
// and answers its combined output. The exit status is deliberately not the
// test: a sabotaged run is expected to be non-zero, and what this pin reads
// is which arms reported what.
func sfSelfTest(t *testing.T, dir string) string {
	t.Helper()
	cmd := exec.Command("bash", "scripts/test-times.sh", "--self-test")
	if dir != "" {
		cmd.Env = append(os.Environ(), "PATH="+dir+string(os.PathListSeparator)+os.Getenv("PATH"))
	}
	out, err := cmd.CombinedOutput()
	if _, ok := err.(*exec.ExitError); err != nil && !ok {
		t.Fatalf("bash scripts/test-times.sh --self-test: %v\n%s", err, out)
	}
	return string(out)
}

// sfDyingBin writes a `name` on PATH whose whole body is a TERM to itself.
// A fork failure under load (rc 127) has the same shape and is silent but for
// a stderr line, so this stands in for the load condition without needing one.
func sfDyingBin(t *testing.T, name string) string {
	t.Helper()
	dir := t.TempDir()
	p := filepath.Join(dir, name)
	if err := WriteExecutable(p, []byte("#!/bin/sh\nkill -TERM $$\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestQATheSelfTestsDiskArmsDoNotContradictEachOtherWhenAForkFails(t *testing.T) {
	t.Parallel()
	// CONTROL. With the real `sed` the self-test is green and both disk arms
	// report ok, so the sabotaged run below is measuring the apparatus and not
	// a script that was broken to begin with.
	clean := sfSelfTest(t, "")
	for _, want := range []string{sfPreflightOK, sfCrossOK} {
		if !strings.Contains(clean, want) {
			t.Fatalf("control: the unsabotaged self-test does not report %q, so this pin measures nothing:\n%s", want, clean)
		}
	}

	// And the run under a `sed` that dies of TERM. The DISK line is produced
	// by df and awk, so it is still there and still well formed — the arm
	// above says so in this very output.
	got := sfSelfTest(t, sfDyingBin(t, "sed"))
	if !strings.Contains(got, sfPreflightOK) {
		t.Fatalf("the preflight arm did not report ok under a sabotaged sed, so the contradiction this pin is about cannot arise here:\n%s", got)
	}
	if strings.Contains(got, sfCrossFAIL) {
		t.Errorf("one self-test run says the DISK line names free MB, the filesystem and what fills it, and then says it names '' — the second arm reported a failed fork as a missing filesystem (scripts/test-times.sh:831, ranger-base-t07yx). make test runs this gate before any package, so it reds a suite with a message about a disk:\n%s", got)
	}
}

// ---------------------------------------------------------------------------
// THE SCAN. ranger-base-t07yx asked for a pin over the SHAPE rather than a QA
// allowlist of the sites known today, because the sites known today were
// already wrong twice: ranger-base-7hx87 fixed two `printf | grep -q`
// conditions and left the `sed -n | head -1` on the next line; the verify bead
// that caught that listed three more files and missed scripts/suite-lock.sh,
// which `make test` gates on through verify-suite-lock.
//
// THE INVARIANT: in an assertion arm the MATCHER MUST NOT FORK. Run the thing
// under test — that fork IS the measurement — capture its output, and decide
// with `case`, `[[ ]]` and `${...}`. A matcher that is signalled (143/137),
// that cannot be exec'd under load (127, silent but for a stderr line), or
// that takes EPIPE past the 64 KB pipe buffer (141) otherwise reports the
// property false when the apparatus is what failed.
//
// Two roles are allowed and both are decided mechanically from the line, not
// from a list of places:
//
//	MESSAGE — the fork sits inside an argument to `bad`/`fail`/`note`/`die`/
//	          `say`. The verdict has already been decided; the worst a dead
//	          matcher does is blank the explanation.
//	FIXTURE — `cat` writing a file or opening a heredoc. A dead `cat` there
//	          does not misreport one arm, it fails the whole rig loudly, and
//	          spelling every rig script as `printf` would cost more than it
//	          buys.
//
// Heredoc BODIES are skipped: they are data the script writes out, not its own
// assertion path.
//
// THE SUBJECT READER, and why it is not a third role (ranger-base-mzzs1,
// deciding what ranger-base-vf3pf found). Sometimes a tool ON THE LIST is the
// only thing that can read the subject at all. scripts/verify-herdr-bob-rules.sh
// asks two questions about the CONTENT of etc/herdr/herdr-bob/rules.json —
// does it parse and how many rules has it, and does any pattern carry a
// multibyte character inside a bracket expression — and bash has no JSON
// parser. The coarse bash answer (any `[`-run in the raw bytes holding a
// non-ASCII byte) reds on the very override whose alternations legitimately
// carry one. So that `jq` cannot be taken out of the arm: it IS the
// measurement, the way running the thing under test is.
//
// A third role was considered and REFUSED. Spelled honestly it would read
// "the tool is the only reader of the subject, its status is read against an
// apparatus check, and an apparatus status exits rather than reporting a
// verdict" — and not one of those three clauses can be decided from a line:
//
//	"the only reader of the subject" is a judgement about the whole script,
//	and the two shapes are textually identical anyway. `jq -e '.x' sub.json`
//	reads the subject; `grep -q x "$tmp/m3.log"` reads output the script
//	captured three lines earlier and is the canonical violation. Both are a
//	listed tool with a file path.
//
//	"its status is read against an apparatus check" is dataflow across lines,
//	not a property of one.
//
//	Keying the role on a HELPER NAME instead — excuse the fork when
//	`apparatus` is in the arm — is sfUnswept with extra steps. MESSAGE and
//	FIXTURE are safe because they are STRUCTURALLY bounded: a message's
//	verdict is already decided, so a dead matcher there can only blank an
//	explanation, and a dead `cat` writing a rig fails the whole rig loudly.
//	A subject reader is bounded by nothing — its status is the verdict — so a
//	name-keyed role would excuse exactly the fork this pin exists to catch,
//	for any script that typed the name.
//
// THE ROUTE, which is the answer instead. Put the reader in a rig the script
// WRITES and RUNS — a `cat` heredoc, whose body this scan skips — read the
// rig's exit status, and distinguish an apparatus status (126/127 not exec'd,
// >= 128 signalled) from a verdict, EXITING loudly on the former rather than
// printing a FAIL. That satisfies the invariant the pin is a proxy for: a
// reader that never ran cannot report the property false. The scan stops
// seeing the lines, which is the cost, so the comment at the rig MUST say
// that the route is deliberate and point at this section by name. That is a
// requirement on the script, not on this file, and it is the only part of the
// route nothing mechanical can check: ranger-base-vf3pf's rig carried such a
// comment, and whatever re-lands it (ranger-base-rsgca) inherits the
// requirement along with the 16 arms.
//
// Read the tool list as a proxy and not as the invariant, because the tree
// already shows the difference. verify-id-recycle.sh, verify-self-close.sh
// and verify-prune-guard.sh each read herdr's JSON with `python3` — its
// status, or its workspace list — and each spell the apparatus-vs-verdict
// distinction out (rc 2 means python3 did not answer, and is never printed as
// one). They are the same subject-reader shape, with no rig and no
// heredoc, and they pass this scan for one reason only: `python3` is not on
// sfMatcher's list. Their safety comes from the apparatus check, not from the
// scan — so never "fix" a flagged reader by reaching for an unlisted tool,
// which is the one route that leaves no comment behind.
//
// The route is meant to stay rare and it is measurable. MEASURED 2026-10-03:
// 9 occurrences of a listed tool inside a heredoc body across scripts/, in 5
// files (queue-cutover.sh 4, shell-syntax.sh 2, test-times.sh 1,
// verify-codex-pin.sh 1, verify-grok-pin.sh 1) — all of them rigs or fixture
// data, none of them a subject reader, because vf3pf's landing was reverted
// off main in 65ee98c4 and re-lands under ranger-base-rsgca. If that number
// starts climbing in verify-*.sh, the route is being used as a dodge and this
// doctrine is what it is being measured against.
//
// Both of those roles are bounded, because ranger-base-u2etb measured three
// ways they were not (all three green over a planted violation at 3851edc):
//
//	A MESSAGE ends where the helper's command does. `bad "x"; if printf …
//	| grep -q foo` is a verdict with a helper in front of it, not a message,
//	and so is the same shape on a `bad … \` continuation line. The extent is
//	decided by sfMessageReaches, which walks quoting and `$( … )` nesting.
//	A HEREDOC that never closes is not a heredoc. `<<EOF` in a comment, or
//	`$((1<<shift))`, used to open a body that swallowed every remaining line
//	of the file with the pin still green — one planted line took the scan
//	from 123 occurrences to 118, nowhere near the floor. Those two spellings
//	are blinded, and because no enumeration of them is ever complete, a
//	heredoc still open at EOF is itself reported as a failure.

var (
	sfRegionStart = regexp.MustCompile(`^[a-zA-Z_]*[sS]elf_?[tT]est[a-zA-Z_]*\(\)\s*\{`)
	// Three spellings the first version of this was blind to, all found by
	// hand while sweeping the thirteen (ranger-base-s8b4g) and all measured
	// to add no hit to the tree as it stands — they are here for the NEXT
	// one:
	//
	//	LC_ALL=C grep -qF …   an env assignment before the tool (its value may
	//	                      not carry a quote: `X="${X:-cat cut grep}"` is a
	//	                      list of tool NAMES, not a call, and cleanroom.sh
	//	                      has one). This was the
	//	                      whole assertion helper of verify-govern-honesty.
	//	/usr/bin/grep -q …    an absolute path. It survives a PATH shim, which
	//	                      is presumably why it was written; it does not
	//	                      survive a signal or a failed fork, which is what
	//	                      this invariant is about.
	//	tail=${rest#…}        a VARIABLE named after a tool, which `\b` read as
	//	                      the tool. A false positive is not harmless: it
	//	                      teaches the next reader to route around the scan.
	sfMatcher    = regexp.MustCompile(`(^|[|&;(]|\$\(|` + "`" + `|\b(?:if|elif|while|until)\s+|!\s+)\s*(?:[A-Za-z_][A-Za-z0-9_]*=[^\s"']*\s+)*(?:/[^\s]*/)?(grep|sed|awk|head|tail|cut|tr|sort|uniq|wc|cat|jq|paste|xargs)(?:[^A-Za-z0-9_=]|$)`)
	sfHeredoc    = regexp.MustCompile(`<<-?[ \t]*(['"]?)([A-Za-z_][A-Za-z0-9_]*)['"]?`)
	sfArith      = regexp.MustCompile(`\$?\(\([^()]*\)\)`)
	sfAssertHelp = regexp.MustCompile(`\b(bad|fail|note|die|say)\b[ \t]+["'$]`)
)

// sfUnswept — scripts whose assertion arms still decide through an exec'd
// matcher, keyed by path relative to scripts/ like sfHit.file. EMPTY since
// ranger-base-s8b4g swept the last thirteen: the shape is now enforced
// everywhere in scripts/, so a new violation anywhere reds this test without
// anybody editing anything. Do not add a row to it; the fix is the one the
// failure message spells.
var sfUnswept = map[string]string{}

type sfHit struct {
	// file is the script's path RELATIVE TO scripts/ — "verify-box.sh" for a
	// top-level script, "lib/foo.sh" for one a directory down (ranger-base-qrjt2).
	// It was filepath.Base, which collides between two directories; every
	// message that prints it composes "scripts/%s", so both spellings read as a
	// path. The controls below drive sfScanLines directly and pass "probe.sh".
	file, text string
	line       int
	role       string // "verdict" (a violation), "message", "fixture", "heredoc"
	// whole is the SCAN MODE the hit was read under, and it is a property of
	// the file rather than of the line: true when the whole file was read as
	// an assertion path, false when the read was scoped to a self-test region
	// the region finder had to locate first. It is carried per hit so the
	// floors below can be read per POPULATION — a region-finder regression
	// empties one of the two and leaves the other untouched, which is the
	// whole of ranger-base-lxylc (see THE FLOORS).
	whole bool
}

// sfWalk walks l[from:to] the way the shell lexes it and answers three things
// about the position `to`: the quote context still OPEN there (0 for none),
// whether an unquoted, top-level `;`, `|` or `&` was crossed on the way, and
// how many `$( … )`, backtick and `( … )` frames are still open around it.
// Each caller reads one or two of the three, and they share this walk because
// the state machine is the hard part: quoting, `$( … )` and backtick nesting,
// and the fact that a separator or a `(` inside a quoted string is neither.
//
// THE DEPTH IS THE THIRD ANSWER, added by ranger-base-wzo36 for
// trapstatepick_qa_test.go, whose whole subject is whether a call sits inside
// a subshell: a `$( … )`, a backtick and a `( … )` are three spellings of
// "the assignments made in here die with it", and this walk already told them
// apart to know that a `(` inside quotes is not one. It is the SAME frame
// count the quote stack below is keyed on, so a repair to the nesting reaches
// both readers and they cannot come to disagree about what a subshell is.
//
// A `$( … )` or a backtick RESETS the quote context, because what is inside it
// is a command again — that nesting is the shape every legitimate message fork
// in the tree already has, and it is why a backtick cannot be treated as
// ordinary text: a backquoted grep inside a double-quoted string —
//
//	x="a `grep -q y $f` b"
//
// runs a real grep, and blinding on the enclosing quotes alone would hide it.
func sfWalk(l string, from, to int) (quote byte, sawSep bool, subshell int) {
	if to > len(l) {
		to = len(l)
	}
	depth := 0
	var stack []byte // quote context to restore when a `$( … )` or backtick closes
	var btick []bool // and which of the two each open frame is
	for i := from; i < to; i++ {
		c := l[i]
		if quote == '\'' {
			if c == '\'' {
				quote = 0
			}
			continue
		}
		if c == '\\' {
			i++ // escapes one byte, in `"` and unquoted alike
			continue
		}
		switch {
		case c == '$' && i+1 < to && l[i+1] == '(':
			stack, btick, quote, depth = append(stack, quote), append(btick, false), 0, depth+1
			i++
		case c == '`':
			// Backticks do not nest without escaping, so the innermost open
			// frame being a backtick is what closes it.
			if depth > 0 && btick[depth-1] {
				depth--
				quote, stack, btick = stack[depth], stack[:depth], btick[:depth]
			} else {
				stack, btick, quote, depth = append(stack, quote), append(btick, true), 0, depth+1
			}
		case quote == '"':
			if c == '"' {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		case c == '(':
			stack, btick, depth = append(stack, quote), append(btick, false), depth+1
		case c == ')':
			if depth > 0 && !btick[depth-1] {
				depth--
				quote, stack, btick = stack[depth], stack[:depth], btick[:depth]
			}
		case depth == 0 && (c == ';' || c == '|' || c == '&'):
			sawSep = true
		}
	}
	return quote, sawSep, depth
}

// sfMessageReaches reports whether a matcher whose match ends at `to` is still
// inside the argument list of the helper call that starts at `from`. A message
// role is earned only while the helper's own command is still being written:
// an unquoted, top-level `;`, `|` or `&` ends it, and a matcher past that
// decides a verdict of its own. Separators nested inside a `$( … )` or inside
// a quoted string end nothing.
//
// Before ranger-base-u2etb the role test was `startsMessage[0] < loc[1]`
// alone, so `bad "checking"; if printf … | grep -q foo; then` read as a
// message for all five helpers, and the same hole was inherited by every
// `bad … \` continuation line.
func sfMessageReaches(l string, from, to int) bool {
	_, sawSep, _ := sfWalk(l, from, to)
	return !sawSep
}

// sfIsText reports whether the tool name starting at `at` sits inside an open
// '/" string that is not itself inside a `$( … )` or a backtick — so the shell
// will never run it. It is PROSE: a tool named in a label, a message or a
// usage line, not a call.
//
// This is the `tail=${rest#…}` class one spelling over, found by
// ranger-base-mzzs1 while sweeping ranger-base-vf3pf's 16 arms:
//
//	lbl="BSD grep (/usr/bin/grep) LC_ALL=$loc"
//
// read as a VERDICT, because the `(` is the prefix group, `/usr/bin/` matches
// the absolute-path group and `grep` is the tool. `msg="run (sed) now"` and
// `echo "uses jq (/usr/bin/jq) here"` are the same shape, all MEASURED
// 2026-10-03. The fix for a false positive is not optional: it teaches the
// next reader to route around the scan, and this scan has exactly one route
// (see THE SUBJECT READER above) that is meant to be taken on purpose.
func sfIsText(l string, at int) bool {
	quote, _, _ := sfWalk(l, 0, at)
	return quote != 0
}

// sfQuoted reports whether s ends inside an open '/" string. Same escaping
// rules as sfWalk — backslash escapes one byte outside a single-quoted
// context, and closes nothing inside one — but deliberately NOT the same
// walk: this one asks only about the heredoc OPENER probe, where `$( … )` and
// backtick nesting change no answer in scripts/ as it stands, and widening it
// is a change to ranger-base-5hv8z's arm rather than to this one.
func sfQuoted(s string) bool {
	quote := byte(0)
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case quote == '\'':
			if c == '\'' {
				quote = 0
			}
		case c == '\\':
			i++
		case quote == '"':
			if c == '"' {
				quote = 0
			}
		case c == '\'' || c == '"':
			quote = c
		}
	}
	return quote != 0
}

// sfScanLines classifies every matcher occurrence on an assertion path.
// Exported as a function over lines so the controls below can drive it with
// synthetic input and prove it separates the three roles.
//
// It answers, second, the heredoc opener it was still holding at EOF. A
// heredoc that never closes is not a heredoc — it is a line the scan misread,
// and it silently swallowed every line after it. The caller must red on that
// rather than report the clean tail it produces, because no enumeration of
// phantom spellings is ever complete (ranger-base-u2etb).
func sfScanLines(file string, lines []string, wholeFile bool) ([]sfHit, *sfHit) {
	var hits []sfHit
	var opener *sfHit
	in := wholeFile
	heredoc := ""
	inMessage := false
	for i, raw := range lines {
		// A heredoc body is data the script writes, not its assertion path.
		if heredoc != "" {
			if strings.TrimSpace(raw) == heredoc {
				heredoc, opener = "", nil
			}
			continue
		}
		l := strings.TrimLeft(raw, " \t")
		// A comment carries no assertion AND opens no heredoc. This test
		// runs BEFORE the opener probe: a comment that mentions `<<EOF`
		// used to open a body that never closed, and the rest of the file
		// went unscanned with the pin green (ranger-base-u2etb 1a).
		if strings.HasPrefix(l, "#") {
			continue
		}
		// `<<<` is a here-STRING and opens no body, and `$((1<<shift))` is
		// a left shift by a variable; blind both rather than trying to
		// express "not those" in a Go regexp.
		probe := sfArith.ReplaceAllString(strings.ReplaceAll(raw, "<<<", "\x00\x00\x00"), "")
		// A "<<WORD" inside an odd number of quotes is prose mentioning a
		// heredoc, not a redirection — it opens no body. Checked against the
		// prefix up to the match, with the same quote/escape rules used
		// elsewhere in this scan (ranger-base-5hv8z: an opener like this one
		// that goes on to find a matching WORD later in the file closed the
		// phantom body, so the unterminated-at-EOF backstop never fired and
		// the lines between went unscanned).
		if loc := sfHeredoc.FindStringSubmatchIndex(probe); loc != nil && !sfQuoted(probe[:loc[0]]) {
			heredoc = probe[loc[4]:loc[5]]
			opener = &sfHit{file: file, line: i + 1, text: l, role: "heredoc"}
		}
		if !wholeFile {
			if !in {
				if sfRegionStart.MatchString(l) {
					in = true
				}
				continue
			}
			if strings.HasPrefix(raw, "}") {
				in = false
				continue
			}
		}
		// A `bad …` / `fail …` call continued with a trailing backslash keeps
		// its message role on the next line — suite-lock.sh writes most of
		// its failure messages that way.
		startsMessage := sfAssertHelp.FindStringIndex(l)
		continues := strings.HasSuffix(strings.TrimRight(raw, " \t"), `\`)
		// Read the carried flag BEFORE updating it: this line is part of the
		// message when the PREVIOUS line opened one, and clearing first made
		// every `bad … \` continuation classify as a verdict.
		carried := inMessage
		inMessage = (carried || startsMessage != nil) && continues

		// EVERY match on the line, not the first one, and the first that is
		// not prose wins. Before ranger-base-mzzs1 this was a single
		// FindStringSubmatchIndex, so a tool NAMED in a quoted label earlier
		// on the line was both a false positive in its own right and a
		// blindfold over any real verdict after it on the same line.
		var loc []int
		for _, m := range sfMatcher.FindAllStringSubmatchIndex(l, -1) {
			if !sfIsText(l, m[4]) {
				loc = m
				break
			}
		}
		if loc == nil {
			continue
		}
		tool := l[loc[4]:loc[5]]
		// The message extent is bounded by the END OF THE TOOL NAME, loc[5],
		// and not by loc[1], the end of the whole match. The two were the same
		// index when ranger-base-u2etb wrote these arms — sfMatcher closed on
		// a zero-width `\b` — and ranger-base-s8b4g replaced that with a
		// trailing `(?:[^A-Za-z0-9_=]|$)`, so loc[1] now eats one byte PAST
		// the tool and a `;`, `|` or `&` landing in it would end the message
		// role one match early. MEASURED: swapping loc[5] back to loc[1] here
		// changes no classification in scripts/ and reds nothing, and the
		// shape looks unreachable — sfAssertHelp needs a quote or `$` right
		// after the helper, and sfMatcher needs one of `|&;($` or an `if`/
		// `while` keyword right before the tool, so any depth-0 separator that
		// could occupy that byte has already ended the message earlier in the
		// walk. This is the index that means what the arm says it means, kept
		// because the next widening of sfMatcher may make the gap reachable,
		// not because it fixes a live misread.
		role := "verdict"
		switch {
		case carried && sfMessageReaches(l, 0, loc[5]):
			role = "message"
		case startsMessage != nil && startsMessage[0] < loc[5] && sfMessageReaches(l, startsMessage[0], loc[5]):
			role = "message"
		case tool == "cat" && (strings.Contains(l[loc[5]:], ">") || strings.Contains(l, "<<")):
			role = "fixture"
		}
		hits = append(hits, sfHit{file: file, line: i + 1, text: l, role: role, whole: wholeFile})
	}
	return hits, opener
}

// sfAssertWalkCoversCensus floors the corpus sfScanScripts walked, and it
// floors it by CONTAINMENT against a second, independent reading of the same
// subject rather than against a number anybody typed.
//
// WHY NOT A NUMBER (ranger-base-3stpf, the same class as ranger-base-h6fhy
// one file over). The arm here used to read `if len(files) < 20`, under a
// sentence about the scan "reading almost nothing". MEASURED 2026-12-26:
// scripts/ tracks 48 `.sh` plus the three extensionless bash programs = 51
// shell programs, so 20 was 39% of the census — the same fraction h6fhy's
// 30-over-79 was. A path filter added inside the walk that drops the 20
// `verify-*.sh` leaves 31 files and 48 matcher occurrences, so the walk
// floor, the 30-occurrence floor and the byShebang floor are ALL green (85
// occurrences unfiltered, 48 under the filter, and byShebang is 3 either way
// — exactly as h6fhy found one file over). The 20 it drops are the scripts
// read WHOLE-FILE rather than scoped to a self-test region, which is to say
// the arms this pin is most about, and sfUnswept goes on claiming the shape
// is enforced everywhere in scripts/ over files the scan has quietly stopped
// reading.
//
// Re-typing the floor at 45 would be exact today and stale the next time
// scripts/ grows, which is the history h6fhy's own comment records. The
// census is read here instead, in a pass of its own OUTSIDE the WalkDir, so
// that a filter added inside that closure moves one of the two readings and
// not both — the reading the pin makes is the FILESYSTEM walk, and the census
// it is floored against is `git ls-files`, which is why this is not a second
// WalkDir: a second walk would share the predicate a filter lands in.
//
// Suffix only, by tsIsShell on the PATH alone. The extensionless half stays
// the byShebang floor's job below, as it is in pkAssertCorpusCoversCensus:
// the two arms are deliberately blind to different narrowings, and a corpus
// narrowed back to the suffix test passes this one.
func sfAssertWalkCoversCensus(t *testing.T, walked []string) {
	t.Helper()
	out, err := exec.Command("git", "ls-files", "-z", "--", "scripts").Output()
	if err != nil {
		t.Fatalf("git ls-files -- scripts: %v — the census this floor is derived from needs the checkout", err)
	}
	have := make(map[string]bool, len(walked))
	for _, rel := range walked {
		have[filepath.ToSlash(rel)] = true
	}
	var census, missing []string
	for _, rel := range strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00") {
		if rel == "" || !tsIsShell(rel, nil) {
			continue
		}
		census = append(census, rel)
		if !have[strings.TrimPrefix(rel, "scripts/")] {
			missing = append(missing, rel)
		}
	}
	// NOT the narrowing guard — the containment arm below is. This catches
	// only a `git ls-files` that answered nothing useful, which would leave
	// the census empty and the containment arm vacuous. pkListingFloor is
	// shared with patternkill_qa_test.go for that same reason and sits far
	// below either census on purpose: nothing about it goes stale when the
	// tree grows.
	if len(census) < pkListingFloor {
		t.Fatalf("scripts/ censuses %d shell program(s) by path suffix, want at least %d — the listing "+
			"this floor is derived FROM has failed, so neither it nor the walk it floors is evidence of "+
			"anything", len(census), pkListingFloor)
	}
	if len(missing) > 0 {
		t.Fatalf("the scan read %d of the %d shell program(s) tracked under scripts/: %d tracked by git and "+
			"scanned by nothing, which reads exactly like a clean result and is how a forked matcher goes "+
			"invisible in a file the walk quietly stopped seeing, while sfUnswept still claims the shape is "+
			"enforced everywhere in scripts/ (ranger-base-3stpf). Missing:\n\t%s",
			len(census)-len(missing), len(census), len(missing), strings.Join(missing, "\n\t"))
	}
}

// sfScanScripts scans every *.sh under scripts/, at ANY depth, and keys each
// hit by its path relative to scripts/.
//
// A WALK, not filepath.Glob("scripts/*.sh") (ranger-base-qrjt2, the same defect
// ranger-base-80zqb fixed in a third census of this class). Two things were
// wrong with the glob and only one of them was blindness. A glob pattern reads
// ONE directory level, so a scripts/<dir>/foo.sh was scanned by nothing and its
// forked matcher reddened nothing — and every hit was keyed by
// filepath.Base(f), so two files of the same basename in different directories
// would have COLLIDED in the result and in sfUnswept rather than merely been
// missed. So the key moves to the relative path at the same time as the walk,
// which is the whole of why the two changes are one: a walk alone would have
// INTRODUCED the collision. For a flat scripts/ the two spellings are the same
// bytes, and every "scripts/%s" message below still reads as a path.
//
// scripts/ is flat today — 56 entries, 0 of them directories, MEASURED
// 2026-10-31 — so this is a claim made true about a directory shape nothing
// pins, not a live miss. And deliberately NOT the other way of making it true:
// an assertion that scripts/ holds no subdirectory is a layout ruling a QA pin
// has no business making, and it reds on the first legitimate scripts/lib/.
//
// The whole-file decision stays keyed on the BASENAME, because it is about the
// script's SHAPE and not its address: a verify-*.sh is assertions top to bottom
// wherever in scripts/ it sits.
// THE CORPUS IS THE EXTENSION OR THE SHEBANG (ranger-base-zpagn F3, escaped
// from ranger-base-5pkix). `*.sh` alone read 64 of the 67 tracked programs
// under scripts/ and left out the three EXTENSIONLESS bash programs — the
// landing gate, the post-landing judge and the wall check. That mattered here
// more than the count says: `scripts/posse-wall-check` has thirteen assertion
// arms and a `--self-test`, which is this pin's exact subject, and sfUnswept
// below says the shape "is now enforced everywhere in scripts/" — a claim a
// corpus that could not see the biggest self-test in the tree had no standing
// to make. The reading is tsIsShell (trapstatepick_qa_test.go), the one in
// this package, and not a copy of it; a body is read to ask, which the loop
// below needed anyway, so the walk carries the bytes it read.
func sfScanScripts(t *testing.T) []sfHit {
	t.Helper()
	var files []string
	bodies := map[string][]byte{}
	byShebang := 0
	// WalkDir walks in lexical order, which is the order Glob returned, so
	// every census over the result, and every diagnostic composed from it,
	// reads the same as it did.
	if err := filepath.WalkDir("scripts", func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel("scripts", path)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !tsIsShell(rel, b) {
			return nil
		}
		if !strings.HasSuffix(d.Name(), ".sh") {
			byShebang++
		}
		files = append(files, rel)
		bodies[rel] = b
		return nil
	}); err != nil {
		t.Fatalf("walk scripts/: %v", err)
	}
	sfAssertWalkCoversCensus(t, files)
	// The second floor, pkTrackedShellPrograms' (patternkill_qa_test.go) and
	// for its reason: this is the number that goes to zero when the corpus
	// narrows back to an extension test, and nothing else moves it there.
	// Floored at one rather than at the three the tree holds, so renaming any
	// of them to `.sh` is ordinary work.
	if byShebang < pkShebangFloor {
		t.Fatalf("the walk read %d program(s) under scripts/ whose shebang is what said it was shell, want "+
			"at least %d — the corpus has narrowed back to an extension test, so scripts/posse-wall-check's "+
			"thirteen assertion arms and its --self-test are scanned by nothing and sfUnswept's claim that "+
			"the shape is enforced everywhere in scripts/ stops being true (ranger-base-zpagn F3)",
			byShebang, pkShebangFloor)
	}
	var all []sfHit
	for _, rel := range files {
		b := bodies[rel]
		// A verify-*.sh is assertions from top to bottom; cleanroom.sh is a
		// preflight prober with the same shape and no --self-test to scope to.
		base := filepath.Base(rel)
		whole := strings.HasPrefix(base, "verify-") || base == "cleanroom.sh"
		hits, open := sfScanLines(rel, strings.Split(string(b), "\n"), whole)
		if open != nil {
			t.Errorf("scripts/%s:%d opens a heredoc that never closes, so the scan skipped every line after it and a clean result below is not evidence — either the line is not a redirection and the opener probe must be blinded to it, or the script is malformed:\n  %s", rel, open.line, open.text)
		}
		all = append(all, hits...)
	}
	return all
}

// THE FLOORS, which are the positive witness this whole test rests on: a
// regexp that stopped matching, or a region finder that stopped finding
// self-test bodies, would leave `hits` empty and this test green over a scan
// that reads nothing at all.
//
// ONE FLOOR OVER A SUM IS THE DEFECT (ranger-base-lxylc, adjacent to
// ranger-base-3stpf and found while fixing it). The arm here used to read
// `if len(hits) < 30`, under a comment claiming it caught "a regexp that
// stopped matching, or a region finder that stopped finding self-test bodies"
// — two failures, one number, over a sum of two populations that go blind
// INDEPENDENTLY:
//
//	the WHOLE-FILE population — the verify-*.sh plus cleanroom.sh, read top
//	to bottom — needs no region finder at all, so a region finder that
//	matched nothing anywhere leaves every one of its hits in place;
//
//	the REGION population — every other script, scanned only inside a body
//	sfRegionStart located — is the half the region finder is the apparatus
//	for.
//
// MEASURED 2026-12-26 at this tree: 85 occurrences across 16 files, 38 of
// them whole-file in 12 files and 47 region-scoped in 4. So a region finder
// that went TOTALLY blind took the scan from 85 to 38 and cleared the
// 30-floor by eight — the pin green, with one of the two failures its own
// comment named having happened completely. The 41 that floor was set below
// is a reading from 2026-09-05, two sweeps and 44 occurrences ago.
//
// WHY NOT THE TWO CANDIDATES THE BEAD PRICED. A per-ROLE floor splits on the
// classifier, and the classifier is the one piece of this apparatus already
// covered twice over: break it and the role arm below reds, and so do the
// controls in TestQATheForkedMatcherScanSeparatesTheThreeRoles. Role is not
// a thing the scan can go quietly blind IN. Scan mode is, and nothing else in
// this file reads it. A coverage reading alone — files contributing at least
// one hit — is the right UNIT for one of the two arms per population and not
// a replacement for the count, for the reason the next paragraph measures.
//
// SO: a count floor and a coverage floor, per population, four arms. Each
// population needs both, because one file dominates each of them. MEASURED
// 2026-12-26: suite-lock.sh is 34 of the 47 region hits, so a region finder
// that kept suite-lock.sh and lost the other three files clears any count
// floor worth setting (34 of 47) while three quarters of the region corpus
// reads nothing — the coverage arm is what catches that, and it was MEASURED
// to (mutant 2 in docs/notes.d/ranger-base-lxylc.md). The reverse holds too:
// a matcher narrowed to one spelling can leave a hit in every file and take
// the count to a tenth, which coverage cannot see.
//
// THE NUMBERS ARE HALF THE MEASURED LIVE COUNT, rounded down, and that is the
// whole derivation. There is no second independent reading of "how many
// matcher occurrences are there" to derive these by containment from, the way
// sfAssertWalkCoversCensus derives the corpus floor — the count IS the
// scanner's output. A typed floor is therefore either loose enough to go
// blind or tight enough to go stale, and half is where this file draws that
// line: a population losing two thirds of itself reds (a third is below a
// half), and ordinary work does not, because ordinary work moves these counts
// by ones. The record is 123 (ranger-base-u2etb, old matcher) → 129 → 41 → 85,
// and the one fall in it is ranger-base-s8b4g's sweep of 88 verdicts, which is
// not ordinary work and is not repeatable: sfUnswept is empty, so there are no
// verdicts left to sweep and only fixture and message hits remain — the two
// roles the invariant ALLOWS, which nothing is trying to remove. Since that
// sweep the counts have only grown. Re-measure them, do not nudge them: a
// floor that has been raised to just under a failing reading is a floor that
// has been deleted.
// The live readings are named beside the floors rather than derived back from
// them: half of 47 is 23, and a message that recomputed the live count as
// twice the floor would have reported 46 — a number nobody measured, in the
// one sentence a reader checks the floor against.
const (
	sfWholeHitFloor   = 19 // MEASURED 2026-12-26: live 38
	sfWholeHitLive    = 38
	sfWholeFileFloor  = 6 // live 12
	sfWholeFileLive   = 12
	sfRegionHitFloor  = 23 // live 47
	sfRegionHitLive   = 47
	sfRegionFileFloor = 2 // live 4, of which suite-lock.sh carries 34 of the hits
	sfRegionFileLive  = 4
)

func TestQANoAssertionArmDecidesThroughAForkedMatcher(t *testing.T) {
	t.Parallel()
	hits := sfScanScripts(t)

	type sfPop struct {
		hits                int
		files               map[string]bool
		hitFloor, hitLive   int
		fileFloor, fileLive int
		what, apparatus     string
	}
	pops := map[bool]*sfPop{
		true: {
			files:    map[string]bool{},
			hitFloor: sfWholeHitFloor, hitLive: sfWholeHitLive,
			fileFloor: sfWholeFileFloor, fileLive: sfWholeFileLive,
			what:      "whole-file (the verify-*.sh and cleanroom.sh, read top to bottom)",
			apparatus: "sfMatcher, sfIsText or sfScanLines' heredoc and comment blinding",
		},
		false: {
			files:    map[string]bool{},
			hitFloor: sfRegionHitFloor, hitLive: sfRegionHitLive,
			fileFloor: sfRegionFileFloor, fileLive: sfRegionFileLive,
			what:      "region-scoped (every other script, read only inside a self-test body)",
			apparatus: "sfRegionStart's region finder, or sfMatcher",
		},
	}
	for _, h := range hits {
		p := pops[h.whole]
		p.hits++
		p.files[h.file] = true
	}
	// The region half first, so a total region blinding names the region
	// finder rather than reading as a count that drifted.
	for _, whole := range []bool{false, true} {
		p := pops[whole]
		if p.hits < p.hitFloor {
			t.Fatalf("the %s half of the scan found only %d matcher occurrence(s) across scripts/, want at "+
				"least %d — this half read %d when ranger-base-lxylc halved these floors (2026-12-26), so "+
				"%s has gone blind and a clean result here means nothing. The floors are per POPULATION "+
				"because the two go blind independently: a sum cannot tell this half emptying from the other "+
				"half growing (THE FLOORS)",
				p.what, p.hits, p.hitFloor, p.hitLive, p.apparatus)
		}
		if len(p.files) < p.fileFloor {
			t.Fatalf("the %s half of the scan found its %d occurrence(s) in only %d file(s), want at least %d "+
				"(it was %d on 2026-12-26) — the count clears its floor because one file carries most of it, "+
				"which is exactly how a narrowing of %s reads when the file it still sees is the big one "+
				"(suite-lock.sh was 34 of the 47 region hits). A clean result over a corpus this concentrated "+
				"is not evidence about the rest of it (THE FLOORS)",
				p.what, p.hits, len(p.files), p.fileFloor, p.fileLive, p.apparatus)
		}
	}
	var roles = map[string]int{}
	for _, h := range hits {
		roles[h.role]++
	}
	if roles["message"] == 0 || roles["fixture"] == 0 {
		t.Fatalf("the classifier put nothing in message (%d) or fixture (%d) — it is no longer separating the roles, so every allowed fork would read as a violation and every violation as allowed", roles["message"], roles["fixture"])
	}

	var bad []string
	stillDirty := map[string]bool{}
	for _, h := range hits {
		if h.role != "verdict" {
			continue
		}
		if _, known := sfUnswept[h.file]; known {
			stillDirty[h.file] = true
			continue
		}
		text := h.text
		if len(text) > 100 {
			text = text[:100] + "…"
		}
		bad = append(bad, fmt.Sprintf("scripts/%s:%d: %s", h.file, h.line, text))
	}
	if len(bad) > 0 {
		t.Errorf("%d assertion arm(s) decide through a forked matcher:\n  %s\n\n"+
			"In an assertion arm the MATCHER MUST NOT FORK (ranger-base-t07yx,\n"+
			"ranger-base-7hx87). A grep/sed/awk/head that is signalled, that cannot be\n"+
			"exec'd under load, or that takes EPIPE past the 64 KB pipe buffer makes the\n"+
			"arm report the property false when the apparatus is what failed — and\n"+
			"`make test` gates on verify-test-times and verify-suite-lock before a single\n"+
			"package runs.\n\n"+
			"Run the thing under test, capture its output, and decide with `case`,\n"+
			"`[[ ]]` and `${...}`. scripts/test-times.sh's `line_after`,\n"+
			"scripts/suite-lock.sh's `log_has`/`marker_field` and\n"+
			"scripts/audit-silent-reverts.sh's `sr_has`/`sr_count`/`sr_field2` are the\n"+
			"shapes already in the tree. Do not add a row to sfUnswept for new work.",
			len(bad), strings.Join(bad, "\n  "))
	}

	// A row that has been swept must not sit here claiming debt that is paid:
	// a stale ledger is how the next reader learns to ignore it.
	for f := range sfUnswept {
		if !stillDirty[f] {
			t.Errorf("scripts/%s is on sfUnswept but has no forked-matcher verdict left — delete its row (the sweep is ranger-base-s8b4g)", f)
		}
	}
}

// The controls. A scan is worth exactly what it can be shown to catch, and
// this one has three ways to be quietly wrong: miss a violation, call an
// allowed fork a violation, or classify from a line it never actually read.
func TestQATheForkedMatcherScanSeparatesTheThreeRoles(t *testing.T) {
	t.Parallel()
	cases := []struct {
		want, line string
	}{
		// Verdicts — every spelling this class has actually appeared in.
		{"verdict", `if printf '%s' "$out" | grep -q 'TestBeta'; then`},
		{"verdict", `if grep -q 'waiting for suite lock held by .*/' "$tmp/m3.log" 2>/dev/null; then`},
		{"verdict", `got_mnt=$(printf '%s' "$out" | sed -n 's/.*on \(.*\) —.*/\1/p' | head -1)`},
		{"verdict", `want_mnt=$(df -kP "${TMPDIR:-/tmp}" 2>/dev/null | awk 'NR==2 { print $NF }')`},
		{"verdict", `n=$(printf '%s\n' "$out" | grep -c 'path(s) went backwards')`},
		{"verdict", `if [ "$(tr '\n' ' ' < "$tmp/argv")" = "test -timeout 25m ./... " ]; then`},
		{"verdict", `out=$(cat "$tmp/out")`},
		{"verdict", `	! grep -q 'not a positive integer' "$tmp/m14.log" 2>/dev/null; then`},
		{"verdict", `cachedcount() { find "$T/cache" -name '*.test' | wc -l | tr -d ' '; }`},
		{"verdict", `has() { printf '%s' "$1" | LC_ALL=C grep -qF -- "$2"; }`},
		{"verdict", `if /usr/bin/grep -q '^gen: [0-9][0-9]*$' "$meta"; then`},
		// Messages — the fork runs after the verdict is decided.
		{"message", `*) bad "budget not read: $(printf '%s' "$out" | grep 'package times')" ;;`},
		{"message", `bad "$arm14" "the holder never acquired: $(tr '\n' '|' <"$tmp/m18.log")"`},
		// Fixtures — writing the rig, not reading a verdict.
		{"fixture", `cat >"$tmp/holder.sh" <<'HOLDER'`},
		{"fixture", `cat <<'EOF'`},
		{"fixture", `	cat >>"$pkg/a_test.go" <<-'EOF'`},
	}
	for _, c := range cases {
		got, _ := sfScanLines("probe.sh", []string{c.line}, true)
		if len(got) != 1 {
			t.Errorf("classifier saw %d hits, want 1, on: %s", len(got), c.line)
			continue
		}
		if got[0].role != c.want {
			t.Errorf("classified as %q, want %q: %s", got[0].role, c.want, c.line)
		}
	}

	// Lines that must produce NO hit at all: the fixed shapes. If the scan
	// flagged these, the fix it demands would be impossible to write.
	for _, l := range []string{
		`case $out in *TestBeta*) say "ran" ;; esac`,
		`if [[ $before == *'slot 1: HELD'* ]]; then`,
		`got_mnt=${rest%%' — '*}`,
		`argv_seen=$(<"$tmp/argv")`,
		`suspects=$(signal_suspects 505 <<<"$table")`,
		`sr_has() { case $1 in *"$2"*) return 0 ;; esac; return 1; }`,
		`tail=${rest#"${rest%%[![:space:]]*}"}`,
		`cat=$(printf '%s' "$x")`,
	} {
		if got, _ := sfScanLines("probe.sh", []string{l}, true); len(got) != 0 {
			t.Errorf("the scan flags a FIXED line as %q — the invariant it demands cannot be satisfied: %s", got[0].role, l)
		}
	}

	// A heredoc body is skipped, and the here-STRING that looks like one is
	// not: `<<<` opens no body, so blinding on it would swallow the rest of
	// the file and turn every later violation invisible.
	body := []string{`cat >"$t/rig.sh" <<'RIG'`, `  grep -q x "$f" || exit 1`, `RIG`, `if grep -q 'y' "$out"; then`}
	got, _ := sfScanLines("probe.sh", body, true)
	if len(got) != 2 || got[0].role != "fixture" || got[1].role != "verdict" || got[1].line != 4 {
		t.Errorf("heredoc handling is wrong: %+v — want the opener as fixture and line 4 as a verdict, with the body skipped", got)
	}
	hs := []string{`suspects=$(signal_suspects 505 <<<"$table")`, `if grep -q 'y' "$out"; then`}
	if got, _ := sfScanLines("probe.sh", hs, true); len(got) != 1 || got[0].line != 2 {
		t.Errorf("a here-string was read as opening a heredoc body, so everything after it goes unscanned: %+v", got)
	}
}

// A tool NAMED in a quoted string is prose, and the scan reads past it to the
// call that may follow on the same line (ranger-base-mzzs1, found sweeping
// ranger-base-vf3pf's 16 arms). This is the `tail=${rest#…}` class — a name
// that is not a call — one spelling over, and the same reason applies: a false
// positive teaches the next reader to route around the scan, and this scan has
// exactly one route (THE SUBJECT READER above) that is meant to be taken on
// purpose.
//
// LATENT, and measured to be: 2026-10-03 at HEAD 65ee98c4 the fix changes no
// classification over scripts/ — 57 occurrences, 38 fixture, 19 message, 0
// verdict, before and after. The spelling that provoked it was at
// scripts/verify-herdr-bob-rules.sh:363 in a revision of ranger-base-vf3pf's
// work that never landed; the script itself is reverted off main (65ee98c4,
// re-landing under ranger-base-rsgca) and its label reads differently now.
// So this is here for the NEXT one, exactly as the three spellings listed at
// sfMatcher are — and it does not loosen the pin: scanned with this walker,
// all 16 arms ranger-base-vf3pf names in the reverted 763de34f still read as
// verdicts.
func TestQATheForkedMatcherScanReadsPastAToolNamedInAString(t *testing.T) {
	t.Parallel()
	// PROSE. The shapes that read as verdicts before the fix: the `(` is the
	// prefix group, `/usr/bin/` the absolute-path group, and the tool name
	// closes the match.
	for _, l := range []string{
		`lbl="BSD grep (/usr/bin/grep) LC_ALL=$loc"`,
		`echo "uses jq (/usr/bin/jq) here"`,
		`msg="run (sed) now"`,
		`usage="usage: $0 [--self-test]  (awk, jq)"`,
	} {
		if got, _ := sfScanLines("probe.sh", []string{l}, true); len(got) != 0 {
			t.Errorf("a tool NAMED in a quoted string reads as %q — the fix the scan demands cannot be written: %s", got[0].role, l)
		}
	}

	// And the blindfold the single-match scan laid over the rest of the line:
	// prose first, a real verdict after it, both on one line.
	for _, l := range []string{
		`lbl="(/usr/bin/grep)"; if grep -q y "$f"; then`,
		`msg="run (sed) now"; n=$(printf '%s' "$out" | wc -l)`,
	} {
		got, _ := sfScanLines("probe.sh", []string{l}, true)
		if len(got) != 1 || got[0].role != "verdict" {
			t.Errorf("a tool named in a string earlier on the line hides the real verdict after it (%+v): %s", got, l)
		}
	}

	// The shapes that must NOT be blinded by this, and the reason the rule is
	// a shell walk and not a quote count. Inside a double-quoted string a
	// `$( … )` or a BACKTICK is a command again, so the tool in it runs.
	for _, c := range []struct{ want, line string }{
		{"verdict", "x=\"a `grep -q y $f` b\""},
		{"verdict", "if [ -n \"`grep -c x \"$f\"`\" ]; then"},
		{"verdict", `if [ "$(tr '\n' ' ' < "$tmp/argv")" = "x " ]; then`},
		{"message", `bad "budget not read: $(printf '%s' "$out" | grep 'package times')"`},
		{"message", `bad "$arm14" "the holder never acquired: $(tr '\n' '|' <"$tmp/m18.log")"`},
	} {
		got, _ := sfScanLines("probe.sh", []string{c.line}, true)
		if len(got) != 1 || got[0].role != c.want {
			t.Errorf("a real fork nested inside a quoted string reads as %+v, want one %s: %s", got, c.want, c.line)
		}
	}
}

// The three blind spots ranger-base-u2etb measured, each shown GREEN over a
// planted violation in scripts/test-times.sh before the fix. They share one
// failure mode — the scan reports a clean file it never finished reading, or
// never finished classifying — which the 80-floor cannot see, because dropping
// five lines out of 123 occurrences is not a floor breach.
func TestQATheForkedMatcherScanSeesPastAPhantomHeredocAndAnEarlierMessage(t *testing.T) {
	t.Parallel()
	// 1a. PHANTOM HEREDOC. `<<WORD` in a comment and `$((1<<n))` are not
	// redirections; before the fix either one opened a body that never
	// closed and the violation on the next line was invisible.
	for _, phantom := range []string{
		"# the rig is written with a <<EOF body",
		"  sh=$((1<<shift))",
		"  n=$(( 1 << shift ))",
	} {
		lines := []string{phantom, `if printf '%s' "$out" | grep -q x; then`}
		got, open := sfScanLines("probe.sh", lines, true)
		if open != nil {
			t.Errorf("%q was read as opening a heredoc body: %+v", phantom, *open)
		}
		if len(got) != 1 || got[0].role != "verdict" || got[0].line != 2 {
			t.Errorf("a violation after %q is invisible to the scan: %+v", phantom, got)
		}
	}

	// …and the backstop, which is what makes the two spellings above
	// examples rather than the definition: a heredoc left open at EOF is
	// reported, so the NEXT unenumerated phantom reds instead of silently
	// swallowing the tail of a file.
	if _, open := sfScanLines("probe.sh", []string{`cat >"$t/rig.sh" <<'RIG'`, `  grep -q x "$f" || exit 1`}, true); open == nil {
		t.Errorf("an unterminated heredoc is not reported, so a misread opener still swallows the rest of a file in silence")
	}
	if _, open := sfScanLines("probe.sh", []string{`cat >"$t/rig.sh" <<'RIG'`, `  grep -q x "$f" || exit 1`, `RIG`}, true); open != nil {
		t.Errorf("a heredoc that DOES close is reported as unterminated (%+v) — every rig script in the tree would red", *open)
	}

	// 1b. A message helper EARLIER on the line does not excuse a matcher the
	// shell has already separated from it. Measured for all five helpers.
	for _, h := range []string{"bad", "fail", "note", "die", "say"} {
		l := h + ` "checking"; if printf '%s' "$out" | grep -q foo; then :; fi`
		got, _ := sfScanLines("probe.sh", []string{l}, true)
		if len(got) != 1 || got[0].role != "verdict" {
			t.Errorf("`%s …;` earlier on the line makes a real verdict fork read as %+v", h, got)
		}
	}

	// 1c. The same hole on a `\` continuation line: the carried message role
	// reaches exactly as far as the helper's own command does.
	cont := []string{`bad "$arm" \`, `  "detail"; if printf '%s' "$out" | grep -q foo; then :; fi`}
	if got, _ := sfScanLines("probe.sh", cont, true); len(got) != 1 || got[0].role != "verdict" {
		t.Errorf("a verdict fork past the end of a carried message reads as %+v", got)
	}

	// The carry must still WORK: suite-lock.sh writes most of its failure
	// detail on a continuation line, and those forks are messages. Without
	// this the fix above would turn a dozen honest lines into violations.
	carry := []string{`bad "$arm14" \`, `  "the holder never acquired: $(tr '\n' '|' <"$tmp/m18.log")"`}
	if got, _ := sfScanLines("probe.sh", carry, true); len(got) != 1 || got[0].role != "message" {
		t.Errorf("a real continued message now reads as %+v — the 1c fix broke suite-lock.sh's failure detail", got)
	}
	// And the separators that are NOT separators: nested inside `$( … )` or
	// inside the quoted message itself.
	for _, l := range []string{
		`bad "budget not read: $(printf '%s' "$out" | grep 'package times')"`,
		`bad "queued=$q; alive: $(printf '%s' "$before" | tr '\n' '|'); dead: none"`,
	} {
		if got, _ := sfScanLines("probe.sh", []string{l}, true); len(got) != 1 || got[0].role != "message" {
			t.Errorf("a nested separator ended the message role early, so an allowed fork reads as %+v: %s", got, l)
		}
	}
}

// A PARKED pin, found verifying the close that added the arms above
// (ranger-base-9ufqk over ranger-base-u2etb). That fix answers the heredoc
// sfScanLines is still holding at EOF, and the close reads that backstop as
// what "catches the shapes nobody listed". It catches only a phantom that
// never CLOSES.
//
// A `<<WORD` inside a quoted string on a non-comment line is neither a
// comment — so the comment-first test does not reach it — nor an arithmetic
// expansion — so sfArith does not blind it. It opens a body, and if any later
// line of the same file is exactly WORD the body closes: the opener goes back
// to nil, the EOF backstop never fires, and every line between is skipped with
// the scan green. The word collision is the ordinary case, not the exotic one:
// 43 heredocs across scripts/ today, 33 of them terminated by a line reading
// EOF, in 16 different files.
//
// Not live — there are 0 quoted `<<WORD` occurrences in scripts/ at b306647 —
// but the guard the scan IS for audit-silent-reverts.sh, whose own --self-test
// cannot run from a gated seat, is the reason a latent hole here is worth a
// row. Delete the Skip when the opener probe stops reading a `<<` inside an
// odd number of quotes as a redirection.
func TestQATheForkedMatcherScanSeesPastAPhantomHeredocThatCloses(t *testing.T) {
	t.Parallel()
	viol := `if printf '%s' "$out" | grep -q x; then`
	// The control first, and it is the reason a green below would mean
	// anything: the same line alone is a verdict violation, so a pass cannot
	// come from a matcher or a region finder that stopped working.
	if got, open := sfScanLines("probe.sh", []string{viol}, true); len(got) != 1 || got[0].role != "verdict" || open != nil {
		t.Fatalf("control: the bare line must read as a verdict violation: %+v open=%v", got, open)
	}
	// …and the same line with a phantom above it that CLOSES.
	lines := []string{`  echo "the rig writes a <<EOF body"`, viol, `EOF`}
	got, open := sfScanLines("probe.sh", lines, true)
	if len(got) != 1 || got[0].role != "verdict" || got[0].line != 2 {
		t.Errorf("a phantom heredoc that finds its terminator swallowed the violation between them and the scan reported nothing: %+v open=%v", got, open)
	}
}

// A CONTROL OVER THE REGION FINDER, which had none until ranger-base-lxylc
// wanted one. Every other control in this file drives sfScanLines with
// wholeFile=true — so sfRegionStart, the apparatus the region half of THE
// FLOORS is the positive witness for, was itself witnessed by nothing, and
// those floors would have been the only reader of a region finder that
// matched nothing. Three arms over one body, because what the floors rest on
// is not "the finder works" but the arithmetic: a hit inside a region is
// found, a hit outside one is not, and an opener the finder cannot match
// empties that population rather than spilling it into the other one.
func TestQATheForkedMatcherScanOnlyReadsInsideASelfTestRegion(t *testing.T) {
	t.Parallel()
	body := []string{
		`grep -q before "$f" || exit 1`,
		`self_test() {`,
		`  grep -q inside "$f" || exit 1`,
		`}`,
		`grep -q after "$f" || exit 1`,
	}
	// SCOPED: only the line inside the body, and carrying the scan mode the
	// floors split on.
	got, _ := sfScanLines("probe.sh", body, false)
	if len(got) != 1 || got[0].line != 3 || got[0].role != "verdict" || got[0].whole {
		t.Fatalf("a region-scoped scan read %+v, want exactly one verdict at line 3 with whole=false — the two "+
			"lines outside the self-test body are not this pin's subject, and a hit from either one would put "+
			"the region population's count over a floor it has not earned", got)
	}
	// AN OPENER THE FINDER CANNOT MATCH EMPTIES THE POPULATION. This is the
	// shape the region half of THE FLOORS exists to catch, and the reason it
	// cannot be floored by a sum: the whole-file half of the same scan is
	// untouched by it, so a total stays well clear.
	blind := append([]string(nil), body...)
	blind[1] = `_helper() {`
	if got, _ := sfScanLines("probe.sh", blind, false); len(got) != 0 {
		t.Errorf("a body whose opener sfRegionStart does not match still yielded %d hit(s) — then the scan is "+
			"not actually scoped to the region and the region floor is measuring something else: %+v", len(got), got)
	}
	// AND THE OTHER MODE READS THE SAME BODY WHOLE, which is what makes the
	// two populations two: the same bytes, three hits, all of them flagged the
	// other way.
	whole, _ := sfScanLines("probe.sh", body, true)
	if len(whole) != 3 {
		t.Fatalf("a whole-file scan of the same body read %d hit(s), want 3 — the mode is no longer the thing "+
			"that decides the extent, so splitting the floors by it floors nothing: %+v", len(whole), whole)
	}
	for _, h := range whole {
		if !h.whole {
			t.Errorf("a whole-file scan produced a hit flagged region-scoped (%+v) — the flag the floors split "+
				"on is not carried from the scan mode, so both populations are read from one of them", h)
		}
	}
}
