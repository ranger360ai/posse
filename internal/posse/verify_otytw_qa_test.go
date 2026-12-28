//go:build !posse_arm2 && !posse_arm3

package posse

// Verifying ranger-base-dckz1's close (ranger-base-bykfz finding 1, filed as
// ranger-base-otytw). Since ranger-base-ldpxm this is a BAN over shipped .go
// with a priced register, and not a reading of the claim — see "WHY THIS IS A
// BAN NOW" below, which is the one thing about this pin that has changed.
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
// b85b9ca4 -> 47b5268f); nothing read it. So this is the guard, and it is now
// the shape of its neighbour in this door, all the way down:
// TestQANoCodeStringCallsTheDarwinCredentialsFileAStaleLeftover, a shipped
// comment that still calls something by its now-false name, with a positive
// arm so an absence cannot pass for a clean tree.
//
// WHY THIS IS A BAN NOW. otytw deliberately banned no word, because the
// adjective is not dead the way "stale leftover" is: three shipped sources
// carry it today and all three DENY it of state/ (backup.go, promote.go
// twice), and outside the code it is a true word about other things — ADR
// 0023 says the L3 probe execs session-writable files, ADR 0038 that a
// redirected `commondir` points at a session-writable fake. So the subject
// was the CLAIM, in two predicates: the hit's contiguous `//` block names
// `state/`, and the clause leading up to the phrase carries no retirement
// marker (`not`, `used to be`, `no longer`).
//
// That clause rule let a re-assertion through, which is ranger-base-ldpxm
// (from the ranger-base-u9fqs verify). The clause was cut back to the last
// sentence end before the hit, so a bare `not` ANYWHERE in the same sentence
// retired the claim — including a `not` about something else, in a sentence
// asserting the dead thing:
//
//	// state/ is not committed, and is session-writable by design — the
//	// seat writes its own archives there.
//
// compiled, and the pin read the clause "state/ is not committed, and is "
// and called the claim retired. A bare `not` occurs in 10,050 of 99,437
// comment sentence-fragments in this tree's shipped .go, one sentence in ten
// (MEASURED 2026-12-28), so that is a base rate and not a hypothetical. The
// pin's own header had already made the argument against itself: it excluded
// `never` by name as "the commonest word in these files", with the worked
// example "machine-local, derived and never committed, and session-writable
// by design" — which is that mutant with one word changed.
//
// AND THE OBVIOUS REPAIR DOES NOT WORK, which is why this is a ban and not a
// tighter clause. Requiring the marker within the last few words before the
// phrase cannot be tuned: MEASURED 2026-12-28 over the three live hits by
// applying otytw's own clause walk to them, the markers sit 0, 0 and 5 words
// from the phrase (promote.go:438's `used to be` is five: "given here —
// state/ \"stays"), and the mutant's `not` sits 3. No window admits 5 and
// refuses 3. Worse, the window is defeated by construction at any size — drop
// one word and "state/ is not committed, session-writable by design" puts the
// marker one word out. A rule whose evasion is a shorter sentence is not a
// rule.
//
// So the subject is the PHRASE again, over shipped .go, with otytwAllowed
// holding the three sites that deny the claim. That is the smaller mechanism:
// the clause walk it retires was ~140 lines (otytwHits, otytwComment,
// otytwIsRetired and the marker list), against a register of three rows. It
// is also strictly safer — otytw's first declared blind spot, a claim in a
// comment block that never spells `state/`, reds under a ban and did not red
// under any clause rule — and the two others go with it: a `/* */` comment
// and a claim in a string or an identifier are occurrences of the phrase like
// any other now. What the register costs is one row for the next TRUE use of
// the adjective in shipped .go, priced by a human at the moment it is
// written. There is no such use today, and the ADR uses above are markdown,
// which this walk does not read.
//
// WHAT IT CANNOT SEE: markdown. ADR 0015 §2 carried the same claim and was
// dckz1's sibling fix (ranger-base-4zwz8); it is a struck line with its
// amendment under it now, which is that genre's convention and not this
// pin's class.
//
// WHERE THE POSITIVE ARM WENT. otytw counted occurrences of the bare subject
// and failed on zero, because "no shipped source makes the claim" is equally
// true of a walk that read nothing. The register does that job better and
// pays nothing for it: a row whose line is not in the tree is a FAILURE here,
// so the pin asserts three named sites were opened and read, not merely that
// something somewhere matched. A walk that read nothing reds three times.

import (
	"strings"
	"testing"
)

// The subject of the retired claim. Assembled for the reason the coxn8
// sibling assembles its phrase: so this file's own source is not a hit when a
// later scanner is pointed at a wider set than shipped .go. Every row of the
// register below splices it in for the same reason, rather than spelling it.
var otytwDeadSubject = "session-" + "writable"

// otytwAllow is one priced row: a shipped source that carries the phrase and
// is RIGHT to, with the reason a human priced it at.
//
// The key is the file and the whole source line, whitespace-collapsed by
// otytwNorm — so a reflow, a re-indent or a gofmt pass does not red the pin,
// and a REWORDING does. That is the sensitivity a register wants: the row
// prices the words, so changing the words re-prices the row.
type otytwAllow struct {
	file string
	line string
	why  string
}

// otytwAllowed is the whole register: the three sites ranger-base-dckz1
// corrected, each denying the grant rather than describing it.
var otytwAllowed = []otytwAllow{
	{
		file: "internal/posse/backup.go",
		line: "// Not " + otytwDeadSubject + " \u2014 that grant went at ranger-base-6akzw, and",
		why:  "BackupDirName's doc denies the grant by name and says what state/ is instead",
	},
	{
		file: "internal/posse/promote.go",
		line: "// " + otytwDeadSubject + " either, and was until ranger-base-6akzw",
		why:  "the state/ row of promote's class table, continuing \"It is not\" on the line above",
	},
	{
		file: "internal/posse/promote.go",
		line: "// The reason that used to be given here \u2014 state/ \"stays " + otytwDeadSubject + "\",",
		why:  "PromoteManifestFile's doc, quoting the reason it retired and giving the stronger one",
	},
}

// otytwNorm collapses every run of whitespace to one space and trims the ends,
// which is what makes a register row survive an indent change.
func otytwNorm(line string) string { return strings.Join(strings.Fields(line), " ") }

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

	seen := map[int]bool{}
	for name, body := range srcs {
		if !strings.Contains(body, otytwDeadSubject) {
			continue
		}
		for i, line := range strings.Split(body, "\n") {
			if !strings.Contains(line, otytwDeadSubject) {
				continue
			}
			norm := otytwNorm(line)
			priced := -1
			for k, a := range otytwAllowed {
				if a.file == name && a.line == norm {
					priced = k
					break
				}
			}
			if priced >= 0 {
				seen[priced] = true
				continue
			}
			where := "in a comment"
			if !strings.HasPrefix(norm, "//") {
				// The louder of the two answers and the one that asks a
				// human to look: a CLAIM about posse's state dir in a string
				// or an identifier is not prose somebody can correct.
				where = "outside a comment"
			}
			t.Errorf("%s:%d says %q %s and no row of otytwAllowed prices it:\n  %s\n— SeatbeltWritable stopped granting posse's state dir at ranger-base-6akzw (finding ranger-base-y438o) and bwrap builds its write set from the same function, so a shipped source calling it that reads as permission for a write the wall refuses. This is ranger-base-dckz1's correction coming back, which is itself the second pass. Either say what state/ IS (machine-local runtime data the launcher writes) and deny the grant by name, as backup.go and promote.go do — or, if this line is a TRUE use of the adjective about something else, add a row to otytwAllowed saying so.",
				name, i+1, otytwDeadSubject, where, strings.TrimSpace(line))
		}
	}

	// The positive arm, and the reason this pin needs no separate witness: a
	// row the walk never matched is either a comment that moved on without
	// its row being re-priced, or a walk that is not reading this tree.
	for k, a := range otytwAllowed {
		if seen[k] {
			continue
		}
		t.Errorf("otytwAllowed row %d (%s) matched nothing in the %d shipped sources the walk read — its line is %q, priced as: %s. Either that comment was reworded, in which case re-price the row against what it says now, or the walk is not reading what this pin thinks it is. An unmatched row is not a pass: with all three unmatched this pin is measuring nothing.",
			k, a.file, len(srcs), a.line, a.why)
	}
}
