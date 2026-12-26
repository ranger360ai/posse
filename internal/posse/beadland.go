package posse

// A LANDING CARRIES NO COMMIT THAT NAMES NO BEAD (ranger-base-xvwfh, from the
// incident on ranger-base-w8f5j).
//
// WHAT WAS UNGATED. 869413b5 "add note" fast-forwarded onto this repo's main
// out of a seat whose bead was being worked in a DIFFERENT repository. Its
// posse worktree should have landed nothing; the reap landed it anyway, with
// every gate green, because not one of them asks the one question this shop
// answers a thousand times a day — which bead is this commit for. The
// credential gate beside it (credentialland.go, ADR 0101) catches that
// commit by what it CONTAINED. This one catches it by what every stray
// commit lacks, whatever it contains, with no table and no heuristic.
//
// THE SIGNAL IS THE BRANCH RECORD. `branch.<branch>.posseBead` (beadKey) is
// written at every launch and says which bead a session branch was cut FOR —
// the record landClosedTrees refuses to guess past and vulnPrivateOwnBead's
// exemption is keyed on. What this gate takes from it is the issue PREFIX
// (beadPrefix): the store that issued the seat's bead is the store its
// commits cite, so the test is "does this message name an id from that
// store", and nothing here is hardcoded to an instance. A rename of the
// prefix moves the gate with it on the next launch.
//
// IT READS THE RECORD AND NEVER t.Bead, and that is load-bearing rather than
// stylistic: only ONE of the two SessionTree constructors fills that field.
// SessionTreesIn does (worktree.go) and SessionTreeOf does not
// (relaunch.go) — and SessionTreeOf is the judged close's and the kill's,
// which is to say the path the incident itself took. A gate keyed on the
// struct field would have stood down on exactly the landing it was filed
// for, silently, while reading as implemented.
//
// NO RECORD IS NO JUDGEMENT, said out loud rather than guessed past. A crew
// session's tree has no bead by design, so does every tree cut before the
// stamp landed, and so does one somebody made by hand — beadOf's own doc
// says "" is not a bead that is open. From here a prefix cannot be derived
// at all, so the gate stands down and the landing is judged by the gates
// above it. `unaccountedFor` is what already refuses that population on the
// `--land` path, and it refuses it for a better reason than a message parse
// could.
//
// THE WHOLE MESSAGE AND NOT THE SUBJECT, which departs from the bead's own
// wording on a measurement. AGENTS.md's provenance promise is `git log --grep
// <id>`, and `--grep` reads the message. MEASURED 2026-12-26 over main at
// e72fa82f, with the prefix `ranger-base-`:
//
//	last 600 commits, id anywhere in the message   600  (0 refused)
//	last 600 commits, id in the SUBJECT            596  (4 refused)
//	all 3,070 commits, id anywhere in the message  3,022
//	23 merge commits, id anywhere                  23   (every one)
//
// The four a subject rule would have refused — bbf05394, 6305ae02, 8fea4c59,
// 9dc0284f — each carry two or three ids in the body and are commits any
// reader would call correct. ADR 0101 D2 accepted 3-in-600 false refusals
// for the credential gate because a credential that leaves the box is
// unrecoverable and rotation is the only fix; a commit whose provenance is
// in its body and not its first line is a style note, so the stricter
// predicate buys nothing and costs a hand landing every few weeks. The 48
// misses over all history are 2026-10-04 and older, 41 of them one
// 2026-09-05 batch of operator ADR-simplification commits and the rest the
// repo's first fortnight — the convention post-dates them.
//
// EXEMPTIONS COST NOTHING BECAUSE THERE ARE NONE. posse's own landing commit
// is `landing: regenerate <path> (<branch>)` (commitGeneratedIndex) and a
// seat's merge of main is `Merge branch 'main' into <branch>`; a session
// branch name carries its bead id by construction (SessionForBead), so both
// subjects name a bead already and neither needs a clause here. That is the
// same thing commitGeneratedIndex's own header says it relies on, asserted
// here rather than assumed.
//
// WHAT IT COSTS, paid on every landing attempt of both arms, inside the
// launcher lock (MEASURED 2026-12-26, this box, warm, loadavg 8.5): 5ms for
// the record read plus 3ms for the log over a five-commit range, 4ms over
// forty and 11ms over three hundred — against the credential gate's 31ms and
// ADR 0087's 13-16s for the land check.
//
// RESIDUALS, STATED. (1) A commit naming only a bead from ANOTHER store is
// refused: zero of main's last 600 are that shape, and the 145 over all
// history that name this instance's RETIRED prefix all predate the current
// store. (2) The gate cannot see WHICH repo a bead's work
// belongs in, which is the incident's other signal and the half of the bead's
// FIX this does not deliver: the repo a bead names lives in the bead's own
// record, not in git, and reading it would be a bd query per landing inside
// the launcher lock. The incident commit is refused here regardless, by
// naming no bead at all. (3) A stray commit that happens to quote an id —
// a reverted hunk, a pasted log — passes. The gate's subject is a commit
// with NO provenance, and that is what it answers. (4) The match is
// lowercase, as every bd id this instance has issued is.

import (
	"fmt"
	"strings"
)

// beadPrefix is the issue prefix of a bead id: everything up to and including
// its last '-'. "" for an id with no '-' at all, which is "this gate cannot
// derive a store from it" and never "every token matches".
//
// The LAST separator and not the first, because a bd prefix may itself carry
// one: this instance's own prefix does and the one it retired did not, so
// both shapes are live here. `unaccountedFor` names the same hazard for the
// session NAME — persona, repo and bead are joined with '-' and all three
// may contain one.
func beadPrefix(id string) string {
	i := strings.LastIndex(id, "-")
	if i < 0 {
		return ""
	}
	return id[:i+1]
}

// namesBead reports whether a commit message cites an id from the store
// `prefix` came from: the prefix, followed by at least one byte a bd suffix
// is made of.
//
// NO LEFT BOUNDARY, deliberately. The one exemption this gate relies on is
// that a session branch name carries its bead id, and in a branch spelled
// `posse/<persona>-posse-ranger-base-xvwfh` the byte before the prefix is a
// '-' — so a rule that required a word boundary on the left would refuse
// every merge commit and every landing commit the launcher writes itself.
// What bounds the match on the right is enough: a bare prefix with nothing
// after it is not an id.
func namesBead(msg, prefix string) bool {
	for rest := msg; ; {
		i := strings.Index(rest, prefix)
		if i < 0 {
			return false
		}
		rest = rest[i+len(prefix):]
		if rest != "" && (rest[0] >= 'a' && rest[0] <= 'z' || rest[0] >= '0' && rest[0] <= '9') {
			return true
		}
	}
}

// beadlessOnBranch names the FIRST commit this branch would add to the base
// whose message cites no bead from the seat's own store, and how many of the
// range are in that shape. `sha == ""` with a nil error is the ordinary
// answer, and it is also the answer for a branch with no bead record at all.
//
// IT RETURNS A SHA AND NEVER THE SUBJECT, which is credentialLandRefusal's
// rule applied to a gate whose subject is not a credential. o.Reason is
// embedded verbatim in a merge-back bead by noteMergeBlocked and printed by
// every pass until the branch moves, and a commit that named no bead is a
// commit nothing has vetted — its subject may be the very line the gate
// above this one refuses to echo. The sha is what `git log -p` opens, it is
// exact, and it cannot carry a value. The COUNT travels because it tells the
// operator whether they are reading one stray commit or a whole branch, and
// a count derives nothing about what the commit says.
//
// TWO-DOT AND NOT THREE, which is where this parts company with the two
// content gates above it. They diff, and a diff wants the three-dot form so
// a base that moved on carrying somebody else's line is not this branch's to
// answer for. This enumerates COMMITS, and `base..head` is already exactly
// that population: the commits the landing would add, and no commit the base
// reached on its own. It is also the range `rev-list --count` above already
// reported as o.Commits, so the gate and the count cannot disagree.
//
// THE TIP IS THE CALLER'S AND IT IS THE BRANCH'S (ranger-base-jkbol), for the
// reason constitutionOnBranch's is: this enumerated from workHead, the
// WORKTREE's HEAD first, while a fast-forward lands the branch — so a stray
// commit the seat stepped HEAD off was enumerated out of the range that lands.
// The retired tree workHead's second arm existed for is the same commit either
// way, a branch ref being what it fell back to.
//
// A log git will not produce is an obstacle and never a green: constitution
// OnBranch's rule two gates up, and a gate that reads its own silence as
// clean is the one failure this class cannot have.
func beadlessOnBranch(t *SessionTree, tip string) (sha string, n int, err error) {
	prefix := beadPrefix(beadOf(t.Repo, t.Branch))
	if prefix == "" {
		return "", 0, nil
	}
	if tip == "" {
		return "", 0, nil
	}
	// `--reverse`, so the enumeration is in LANDING order and "the first of
	// them" in the sentence is the first commit the base would take. git's
	// default is newest-first, which named the last stray on a branch of
	// them and read, wrongly, as the earliest.
	out, err := gitRaw(t.Repo, "log", "-z", "--reverse", "--format=%H%n%B", t.Base+".."+tip)
	if err != nil {
		return "", 0, err
	}
	for _, rec := range strings.Split(string(out), "\x00") {
		id, msg, _ := strings.Cut(rec, "\n")
		if id = strings.TrimSpace(id); id == "" {
			continue
		}
		if namesBead(msg, prefix) {
			continue
		}
		if sha == "" {
			sha = id
		}
		n++
	}
	return sha, n, nil
}

// beadlessWhat spells the hit for a sentence: which commit, and how many of
// them there are. One stray commit on a branch of twenty must not read as a
// branch of twenty strays — the operator drops one commit in the first case
// and rebuilds a branch in the second — and a plural sentence rendered over
// n == 1 is how a reader learns to stop trusting the numbers in a refusal.
//
// abbrevSHA is what every sentence in worktree.go spells a commit with, so
// it is spelled that way here too and the caller hands in the full sha —
// one less thing for a second call site to get differently.
func beadlessWhat(sha string, n int) string {
	if n <= 1 {
		return fmt.Sprintf("commit %s names no bead", abbrevSHA(sha))
	}
	return fmt.Sprintf("%d of this landing's commits name no bead, the first of them %s", n, abbrevSHA(sha))
}
