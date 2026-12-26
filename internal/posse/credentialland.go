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
// check on the replay arm alone, it is not a cost this path can feel.
//
// RESIDUALS, STATED. (1) A credential inside a BINARY blob is not seen: git
// prints `Binary files … differ` and no `+` line, so there is nothing for
// the table to read. (2) The diff is read whole into memory, as
// scanMemoryChanges's already is, bounded in practice by what a session
// commits and by nothing here. (3) The operator's own commits in the shared
// checkout never pass through this path, and neither does anything a push of
// main carries that main did not get from a landing. (4) The table is the
// table: a credential in no shape it knows lands exactly as it did before.

import "fmt"

// credentialOnBranch names the FIRST credential shape in the lines this
// branch would add to the base, as the shape's description, the file and the
// new line number — never the bytes.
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
// The three-dot form, so a base that moved on carrying somebody else's
// credential-shaped fixture is not this branch's to answer for — the same
// reason constitutionOnBranch uses it, and the thing that keeps this gate
// off every landing once one such line is on main.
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
func credentialOnBranch(t *SessionTree, tip string) (what, file string, line int, err error) {
	if tip == "" {
		return "", "", 0, nil
	}
	out, err := gitRaw(t.Repo, memoryDiff("--unified=0", t.Base+"..."+tip)...)
	if err != nil {
		return "", "", 0, err
	}
	f, n, w := firstCredShapeInDiff(string(out))
	return w, f, n, nil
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
