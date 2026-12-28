//go:build !posse_arm2 && !posse_arm3

package posse

// Verifying ranger-base-dckz1's close (ranger-base-bykfz finding 1, filed as
// ranger-base-otytw).
//
// dckz1 corrected four shipped comments that still called posse's state dir
// session-writable. The grant went at ranger-base-6akzw (finding
// ranger-base-y438o) — SeatbeltWritable has not granted it since, and bwrap
// builds its write set from the same function — so each of those four read as
// permission for a write the wall refuses. Nothing guarded them.
//
// THE ESCAPE IS ALREADY ON ITS SECOND PASS. 6akzw removed the grant on
// 2026-11-11 and left every comment describing it; the comments were found by
// hand 46 days later and fixed in two beads (ranger-base-4zwz8 for ADR 0015,
// dckz1 for the code). MEASURED 2026-12-27 at HEAD 713d7536 by the bykfz
// verify: with backup.go's exact pre-fix sentence planted back — "state/ is
// machine-local and session-writable by design" — `go build ./...` exited 0
// and `make doc-check`, `make identity-check`, `make ops-check` and
// `make crew-check` were all green. The plant applied (backup.go's md5 moved
// b85b9ca4 -> 47b5268f); nothing read it. So this is the guard, and it is the
// shape of its neighbour in this door:
// TestQANoCodeStringCallsTheDarwinCredentialsFileAStaleLeftover, a shipped
// comment that still calls something by its now-false name, with a positive
// witness so an absence cannot pass for a clean tree.
//
// WHY THIS IS NOT A BAN ON THE WORD, which is where it differs from the
// coxn8 sibling. "stale leftover" is dead everywhere; `session-writable` is
// not. Three shipped sources carry it today and all three DENY it of state/
// (backup.go, promote.go twice), and outside the code it is a true word about
// other things — ADR 0023 says the L3 probe execs session-writable files, ADR
// 0038 that a redirected `commondir` points at a session-writable fake. A rule
// that banned the adjective would red on prose that is correct and would have
// to be silenced by a register. So the subject here is the CLAIM, in two
// readable predicates: the comment block names `state/`, and the clause
// leading up to the phrase does not retire it.
//
// WHAT IT CANNOT SEE, stated because the two predicates are each a place to
// hide:
//
//   - a claim in a comment block that never spells `state/`. That is the
//     price of not banning the adjective, and it is the narrower error: a
//     block discussing the state dir without naming it is a block whose next
//     reader cannot tell what it is about either.
//   - a `/* */` comment. This tree has none — the house spelling is `//` and
//     gofmt does not convert — so the walk below reads line comments only.
//   - markdown. ADR 0015 §2 carried the same claim and was dckz1's sibling
//     fix (ranger-base-4zwz8); it is a struck line with its amendment under
//     it now, which is that genre's convention and not this pin's class.

import (
	"regexp"
	"strings"
	"testing"
)

// The subject of the retired claim. Assembled for the reason the coxn8
// sibling assembles its phrase: so this file's own source is not a hit when a
// later scanner is pointed at a wider set than shipped .go.
var otytwDeadSubject = "session-" + "writable"

// otytwStateDir is the second predicate: the hit's comment block has to be
// talking about posse's state dir for the claim to be this pin's. Spelled
// with the trailing slash, which is how all four of dckz1's sites and the ADR
// write it.
const otytwStateDir = "state/"

// otytwRetired is what turns the claim into its own retirement. Two of these
// three are live in the tree today — `not` at backup.go and promote.go's
// bullet, `used to be` at PromoteManifestFile — and `no longer` is the house's
// other way of saying it, in the tree at bwrap.go's DIVERGED note one
// correction over.
//
// Deliberately NOT in this list: `never`. It is the most common word in these
// files and a re-assertion would carry it by accident — "machine-local,
// derived and never committed, and session-writable by design" would read as
// retired while asserting the thing. A marker has to be about the grant.
var otytwRetired = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\bnot\b`),
	regexp.MustCompile(`(?i)used to be`),
	regexp.MustCompile(`(?i)no longer`),
}

// otytwHit is one occurrence of the subject in a shipped source.
type otytwHit struct {
	line   int    // 1-based
	code   bool   // not inside a line comment at all
	block  string // the contiguous `//` block the hit sits in
	clause string // that block's text, flowed, cut back to the last sentence end before the hit
}

// otytwComment reports whether a source line is a line comment, and returns
// its text with the marker and the indent taken off. A comment that trails
// code on the same line is not one: `x := 1 // state/ is session-writable`
// would be read as code below, which is the louder of the two answers and the
// one that asks a human to look.
func otytwComment(line string) (string, bool) {
	t := strings.TrimSpace(line)
	if !strings.HasPrefix(t, "//") {
		return "", false
	}
	return strings.TrimSpace(strings.TrimPrefix(t, "//")), true
}

// otytwHits finds every occurrence of the subject in one file's source.
//
// A line carrying the subject twice is read at its FIRST occurrence, which
// gives the SHORTEST clause and so the strictest reading; a second occurrence
// on one line is in that same clause anyway.
func otytwHits(body string) []otytwHit {
	lines := strings.Split(body, "\n")
	var out []otytwHit
	for i, line := range lines {
		if !strings.Contains(line, otytwDeadSubject) {
			continue
		}
		text, ok := otytwComment(line)
		if !ok {
			out = append(out, otytwHit{line: i + 1, code: true})
			continue
		}
		// The contiguous run of comment lines this one belongs to. A blank
		// `//` line is part of the run — it is how one doc comment holds two
		// paragraphs, and PromoteManifestFile's correction is in the second.
		start := i
		for start > 0 {
			if _, ok := otytwComment(lines[start-1]); !ok {
				break
			}
			start--
		}
		end := i
		for end+1 < len(lines) {
			if _, ok := otytwComment(lines[end+1]); !ok {
				break
			}
			end++
		}
		var flow []string
		for j := start; j <= end; j++ {
			t, _ := otytwComment(lines[j])
			flow = append(flow, t)
		}
		block := strings.Join(flow, " ")

		// The clause: the block up to the hit, cut back to the last sentence
		// end. The flow joins lines with a space, so a period at a line end
		// reads as `. ` here exactly as one mid-line does.
		var lead []string
		for j := start; j < i; j++ {
			t, _ := otytwComment(lines[j])
			lead = append(lead, t)
		}
		lead = append(lead, text[:strings.Index(text, otytwDeadSubject)])
		run := strings.Join(lead, " ")
		if k := strings.LastIndex(run, ". "); k >= 0 {
			run = run[k+2:]
		}
		out = append(out, otytwHit{line: i + 1, block: block, clause: run})
	}
	return out
}

func otytwIsRetired(clause string) bool {
	for _, re := range otytwRetired {
		if re.MatchString(clause) {
			return true
		}
	}
	return false
}

func TestQANoCodeCommentCallsPosseStateDirSessionWritable(t *testing.T) {
	t.Parallel()
	// The same walk the coxn8 sibling uses, and deliberately the same one:
	// shipped .go in every package, `_test.go` excluded because this file has
	// to spell the dead claim out. A second walker here would be a second
	// definition of "shipped source" to keep in step by hand.
	srcs := coxnGoSources(t)
	if len(srcs) < 50 {
		t.Fatalf("the walk found %d shipped .go files — too few to be the tree, so the absence below measures nothing", len(srcs))
	}

	// The positive arm: "no shipped source makes the claim" is equally true
	// of a walk that read nothing and of a needle misspelled so that it
	// matches nothing. The file-count floor above proves the walk; this
	// proves the MATCH, and it is the bare subject rather than dckz1's
	// corrected wording on purpose — a witness spelled "Not session-writable"
	// lives in the same comment as the claim it witnesses, so reverting that
	// one comment reds the witness and the hit at that line is never named.
	// MEASURED: that is exactly what the first draft of this pin did to
	// mutant A below.
	var witness int
	for _, body := range srcs {
		witness += strings.Count(body, otytwDeadSubject)
	}
	if witness == 0 {
		t.Fatalf("no shipped source carries %q at all — the walk read %d files and found none of the three sites ranger-base-dckz1 corrected, so either the needle no longer matches this tree's bytes or the comments are gone. Either way this pin is measuring nothing: fix the needle, or retire the pin and say on the bead that the claim has no carrier left.",
			otytwDeadSubject, len(srcs))
	}

	for name, body := range srcs {
		if !strings.Contains(body, otytwDeadSubject) {
			continue
		}
		for _, h := range otytwHits(body) {
			switch {
			case h.code:
				t.Errorf("%s:%d says %q outside a comment — this pin reads comments, and a CLAIM about posse's state dir in a string or an identifier is a thing a human has to look at: the grant went at ranger-base-6akzw and nothing has granted it since",
					name, h.line, otytwDeadSubject)
			case !strings.Contains(h.block, otytwStateDir):
				// Not this pin's: the adjective is true of other things
				// (ADR 0023's probe inputs, ADR 0038's redirected commondir).
			case !otytwIsRetired(h.clause):
				t.Errorf("%s:%d calls %s %s and the clause does not retire it (%q) — SeatbeltWritable stopped granting posse's state dir at ranger-base-6akzw (finding ranger-base-y438o) and bwrap builds its write set from the same function, so this reads as permission for a write the wall refuses. This is ranger-base-dckz1's correction coming back, which is itself the second pass. Say what state/ IS (machine-local runtime data the launcher writes) and deny the grant by name, as backup.go:96 and promote.go do.",
					name, h.line, otytwStateDir, otytwDeadSubject, strings.TrimSpace(h.clause))
			}
		}
	}
}
