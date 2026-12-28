package posse

// The landing sweep (ranger-base-nurl): every pass lands the session tree of
// every bead the store of record now calls CLOSED, whoever closed it and
// whenever.
//
// What it is for. mergeBack (dispatch.go) runs where a pass JUDGES a close,
// and that is not every close. A bead whose wait ran out keeps its claim and
// is not judged this pass; a persona that closes it ten minutes later closes
// it in front of nobody, and its branch is then unlanded with nothing left
// watching. MEASURED 2026-08-27, four closed beads at once whose commits were
// on their session branch and not on main — one of them a 2172-line
// governance surface a later bead then built on and could not find. Nothing
// was lost (the branch holds it, `posse worktrees --land` finishes it), but
// the invariant the ADR 0006 §3 verify pass reads — closed means it is on
// main — was false four times over, and the only way to see that was to run
// the census by hand.
//
// Why it reads GIT and not the session list. autoReapPass already sweeps
// closed beads, and lands what it reaps; this exists for what that sweep
// cannot see. It walks live herdr sessions, so a tree whose session was
// killed, whose herdr restarted, or whose meta a kill removed on its way out
// (rangerhq-09o2) is invisible to it — and those are precisely the trees
// that strand. The one record that survives every path is the one git keeps:
// the worktree registration, the branch, and the two values recorded on that
// branch (worktree.go baseKey/beadKey).
//
// The transition, and the second record. A tree cut before the branch was
// stamped still has a session meta naming its bead where it is alive, and
// beadFromMeta joins on it and writes the answer onto the branch — so the
// backfill happens once, on the first pass that looks, and survives the kill
// that takes the meta away.
//
// Why it never guesses the bead. The branch name carries the bead id
// (SessionForBead), and parsing it back out would be a guess: persona names
// and repo basenames both contain '-'. So the sweep asks the record instead,
// and a branch with no record is REPORTED and not landed — the whole point
// is that "closed means it is on main" stops being asserted from something
// nobody wrote down.
//
// WHAT IT DOES NOT DO, AND WHAT IT DOES NOW (ADR 0058). This paragraph used
// to read "it does not remove a tree (that is `posse kill`'s, which refuses
// while anything would be lost)". That restraint was written about `--land`,
// which reads git alone and so cannot tell a dead session's tree from one a
// persona is working in this second — and it was never true of this sweep,
// which reads the bead fresh from the store of record, walks live herdr
// sessions and holds the launcher lock. Read as a design intent for two
// weeks, it made the trees permanent: MEASURED 2026-09-05, 70 standing in
// ~/src/posse, 38 of them dead, clean, closed and fully landed, 36 by plain
// fast-forward, with the `n == 0` continue below the only thing that had
// ever looked at them.
//
// So a tree the four facts of ADR 0058 D1 all hold for is retired here, with
// the lock held and facts 2 and 3 read again inside it (retire.go). What is
// still not this sweep's, and prints exactly the sentence it printed before:
// an OPEN bead's tree (the persona is working in it), a tree no bead record
// accounts for (ADR 0006 — `--land --force` is the operator's word), and a
// dirty tree (ADR 0041).
//
// THE FOURTH ROW OF THAT LIST IS GONE (ADR 0058's amendment 2026-09-06,
// ranger-base-qz3cr) and it is the one this file used to name last: a commit
// whose landing is a DECISION — git's `-x` trailer, an identity match on a
// replay — rather than a measurement. The decision is still no licence to
// delete anything, and every refusal that says so still says it. What the
// amendment measured is that leaving the tree was not protecting the bytes
// either: 14 such trees standing here, up to nine days old, seven unrun hand
// recipes filed against them, and a do-not-land verdict that re-files a P1
// every time its dedupe window closes. So the tip is KEPT first —
// refs/posse/retired/<branch>, written under this same lock and read back —
// and then the tree goes, on the ref's licence and nobody's word. What still
// keeps such a tree is the launcher not being done with the branch: an open
// merge-back block, or an unpaired tip with no verdict or one the branch has
// moved past.
//
// WHAT IT FILES, AND WHY THE SPAM OBJECTION WAS NEVER THE RIGHT ONE
// (ranger-base-5nf8m). This paragraph used to refuse to file a merge-back
// bead here at all: "mergeBack files there because a judged close happens
// once; this runs every pass, and a bead per pass over a permanently
// conflicted branch is spam, not a handoff. The ⚠ line repeats instead."
// Fourteen lines below it, the same file already answered that objection for
// the bead it DOES file — and the answer applies unchanged: the spam is
// priced by the KEY, not by the site. Both handoffs dedupe on their OPEN title (the
// merge-back's carries branch+base, which a branch cut per bead cannot move;
// closeddirty's carries the bead id at a fixed offset) and the closed-dirty
// comment dedupes on its `closed dirty [` marker, so N passes over one
// blocked or dirty tree leave one bead and one comment, not N. A bead per
// pass is what the paragraph ruled out and none of these is one.
//
// So both are filed from here, for the reason this file exists: the sweep is
// the only site that sees a close nobody watched, which makes it the site
// most likely to be a strand's ONLY reader, and a ⚠ line on a pass nobody
// was watching is not a record. ranger-base-aupee is the measurement —
// closed at 861b0e6, 134 files that never reached main, no merge-back bead
// in the store, and a human finding it hours later by hand.
//
//   - a blocked merge → noteMergeBlocked (dispatch.go), the same handoff the
//     judged close files. ranger-base-dybv fixed the inference in landed()
//     and closed over the reporting on the stated assumption that this site
//     already filed one. It did not; now it does.
//   - uncommitted paths → noteClosedDirty (closeddirty.go, ADR 0041 §1–§2),
//     routed back to the closer because a close nobody watched is exactly
//     the one whose dirt nobody is going to notice.

import (
	"fmt"
	"strconv"
	"time"
)

// landClosedTrees lands every session tree whose bead is closed. Called at
// pass start, after the reap and before routing: a pass that dies in gather
// (every --watch instance on record has died somewhere in that window,
// ranger-base-v674) still lands what the previous pass left, and a bead
// closed after this pass stops watching lands on the next one.
//
// Best effort throughout, and never quiet in the direction that matters: a
// pass that dispatched real work does not fail because a merge could not
// happen, but a closed bead whose code is not on the base is said out loud
// every time it is true.
func (d *Dispatcher) landClosedTrees(dirFilter string) {
	dirs := d.App.BeadsDirs()
	if dirFilter != "" {
		dirs = []string{dirFilter}
	}
	// The pins first, and OUTSIDE the tree walk, because a pin outlives the
	// tree that earned it: by the time a block's pin is droppable its
	// worktree is gone, so SessionTreesIn no longer reaches that branch at
	// all and nothing below this line would ever see it again
	// (ranger-base-m3195). A dry run reads and reports; it does not delete.
	if !d.DryRun {
		for _, repo := range mainCheckoutsOf(dirs) {
			prunePinnedBlocks(d.Bd, repo, d.eprintf)
			// Every seat's own object store, once per pass, live or not
			// (ranger-base-xcucy, design ranger-base-dvw0w D4). Before the
			// tree walk, so every reader of a tip below runs after an import
			// in this same pass; and every pass, because a staged blob in a
			// seat's index that the shared store lacks fails an operator's
			// `gc` until it is imported. Additive and ref-free, so it takes
			// no lock; a store that will not import is said and kept.
			if err := importAllSeatStores(repo); err != nil {
				d.eprintf("posse: a seat's object store in %s was not imported this pass: %v\n", AbbrevHome(repo), err)
			}
		}
	}
	trees, err := SessionTreesIn(dirs)
	if err != nil {
		d.eprintf("posse: session worktrees could not be listed (%v) — unlanded work is not being checked this pass\n", err)
		return
	}
	var lock *LaunchLock
	defer func() {
		if lock != nil {
			lock.Release()
		}
	}()
	grace := d.App.graceAfter("retire_tree_after", DefaultRetireTreeAfter, d.errWriter())
	// One merge-back read per repo for the whole pass, not one per tree: the
	// kept retire asks whether a landing is still owed on a branch, and
	// blockedRecord's doc says why that question may be held where fact 1's
	// may not. The prune above already paid this exact query once per repo.
	blocks := newBlockedRecord(d.Bd)
	for _, t := range trees {
		// Whether there is anything to land at all, asked on BOTH tips a
		// session's work can sit on (nothingToLand, below). `landed` is where
		// 36 of the 70 trees on this box sit: this used to `continue` here in
		// silence, which is why nothing in posse had ever looked at them (ADR
		// 0058's census). It still lands nothing — what it now goes on to ask
		// is whether anything is left for the tree to be FOR.
		//
		// The BRANCH count alone would not do, and ranger-base-vavx2 measured
		// why: `<base>..<branch>` is ZERO over a tree whose HEAD is DETACHED,
		// so a container-tier session's whole work reads as landed and never
		// reaches MergeSessionWork at all. Both tips here, and the retire's
		// fact 2 asks them again from removalTips (retire.go) — two readings,
		// and the stricter one governs the destroy.
		landed := nothingToLand(t)
		id := t.Bead
		if id == "" {
			id = d.beadFromMeta(t)
		}
		if id == "" {
			if landed {
				// ADR 0006's rule, restated as ADR 0058 D4: no record
				// accounts for this tree, so nothing unattended may act on
				// it — and there is no unlanded work to report either. The
				// listing says the sentence; a line per pass here would only
				// repeat it at somebody who has not been asked to act.
				continue
			}
			d.printf("◑ %s holds work that is not on %s and no record says which bead — `posse worktrees` shows it and `--land --force` decides it\n",
				t.Branch, orDetached(t.Base))
			continue
		}
		// Read the bead fresh from the store of record, like the reap does
		// (autoreap.go): this sweep's whole premise is a close nobody
		// watched, so nothing cached can have seen it. Since ADR 0058 the
		// read is made for every tree and not only for one holding work —
		// the retire's fact 1 is this answer, and the landed trees are the
		// population it exists for. So is beadFromMeta's backfill above,
		// which now reaches a LANDED tree whose branch was never stamped:
		// that stamp is the only thing that can ever name such a tree's
		// bead once the kill has taken its meta, and a tree nothing can
		// name is one nothing may retire.
		is, err := d.Bd.Show(t.Repo, id)
		if err != nil {
			if landed {
				// The old sentence would be false here (nothing is
				// unlanded), and the retire needs an answer it did not get,
				// so the tree stands. Said on every pass it is true: an
				// unreadable store is not a transient the operator should
				// have to infer from a tree that never goes away.
				d.printf("◑ %-14s %s kept: bd could not say whether it is closed (%v)\n", id, t.Branch, err)
				continue
			}
			d.printf("◑ %-14s %s holds unlanded work and bd could not say whether it is closed (%v)\n", id, t.Branch, err)
			continue
		}
		if is.Status != "closed" {
			continue // open: the persona is still working in it
		}
		said := false
		if !landed {
			if d.DryRun {
				d.printf("would land %s from %s onto %s (bead %s closed)\n", t.Branch, AbbrevHome(t.Path), orDetached(t.Base), id)
				continue
			}
			// The lock is taken once, on the first tree that needs it, and
			// held for the rest of the sweep: moving a repo's branch is
			// check-then-act against a store two launchers share (ADR 0011
			// §1). Taken lazily so the common pass — nothing to land and
			// nothing to retire — never waits on another launcher at all.
			if lock == nil {
				if lock, err = lockLaunches(d.App, d.outWriter()); err != nil {
					d.eprintf("posse: unlanded work not swept — the launcher lock is unavailable (%v)\n", err)
					return
				}
			}
			var (
				o   MergeOutcome
				err error
			)
			reason, dirty, skip := standingMergeBlock(t, blocks)
			if skip {
				// Skip the mutating rebase probe entirely: this exact tip
				// already has a merge-back verdict on record, unmoved since
				// it was recorded, nothing the verdict was ABOUT has moved
				// either (standingMergeBlock re-reads the base and the dirt
				// for itself, ranger-base-ejju3), and asking git the same
				// question again could only reproduce the same answer while
				// writing to the tree — `rebase (start): checkout main` /
				// `rebase (abort): returning to refs/heads/<branch>`, both in
				// logs/HEAD, at a cadence under any grace this dial can hold
				// (retire.go's header, MEASURED). That write is what kept a
				// stranded branch's tree "just written" every single pass and
				// its grace clock from ever reaching zero (ranger-base-9u5zy).
				// o.Commits is read without touching the tree so the line
				// below still says how much is stuck.
				//
				// Dirty comes back from the skip's own read (ADR 0041 §1-§2,
				// closeddirty.go): it is the persona's own uncommitted work
				// and not the rebase probe, it is reported on every pass
				// whether the block stands or not, and `git status` alone
				// does not reproduce the write the header above measures.
				// Returned rather than read again here because the skip now
				// has to ask it anyway — git will not rebase over dirt, so
				// while it is there the answer cannot have changed — and two
				// `git status` runs for one question is two readings that can
				// disagree.
				o = MergeOutcome{Branch: t.Branch, Base: t.Base, Reason: reason, Dirty: dirty, Standing: true}
				o.Commits, _ = unlandedCount(t)
			} else {
				o, err = MergeSessionWork(d.App, t)
			}
			switch {
			case err != nil:
				d.printf("⚠ %-14s %s not landed onto %s: %v — the branch still holds the work\n", id, t.Branch, orDetached(t.Base), err)
			case len(o.Equivalent) > 0:
				// Not a strand and not a landing this pass did: the base was
				// already holding the work under other shas (ranger-base-g2xf).
				d.printf("≡ %-14s %s\n", id, o.EquivalentNote())
			case o.Merged && o.Commits > 0:
				how := "fast-forwarded"
				if o.Rebased {
					how = "rebased and fast-forwarded"
				}
				d.printf("⤴ %-14s %d commit(s) %s from %s onto %s in %s (closed after its pass)\n",
					id, o.Commits, how, t.Branch, t.Base, AbbrevHome(t.Repo))
				// ADR 0088 D1/D2, and this is the site D4's coalescing was
				// written for: a sweep lands every closed bead's branch into
				// one repo under one lock, and five landings here are one
				// question about the tip they leave behind.
				d.scheduleLandedCheck(t, o)
			case !o.Merged:
				d.printf("⚠ %-14s %d commit(s) on %s did NOT reach %s: %s\n", id, o.Commits, t.Branch, orDetached(t.Base), o.Reason)
				// And on the bead, or the ⚠ line is the whole record again and
				// this sweep repeats it every pass with nobody reading it — the
				// half ranger-base-dybv's close assumed mergeBack covered and
				// mergeBack cannot (see the header). Deduped on the handoff's
				// own title, so a permanently blocked branch costs one bead.
				// The closer is the bead's assignee, then whoever filed it — bd
				// records no close actor (verifyCloser).
				noteMergeBlocked(d.Bd, t.Repo, id, verifyCloser(is), is.Labels.Scope(d.App), t, o, d.printf, d.eprintf)
			}
			// A commit the launcher wrote on the persona's behalf, said out
			// loud on the pass that wrote it (ranger-base-7h8k4): the
			// generated notes index is reproduced at landing rather than
			// replayed, and `git log` on main will otherwise show a commit
			// nobody in the session typed. Printed after the switch because
			// it is true of a landing and of a refusal alike — the replay can
			// resolve the index and then lose the fast-forward race.
			if note := o.RegeneratedNote(); note != "" {
				d.printf("⟳ %-14s %s\n", id, note)
			}
			// And the replayed landing nothing judged green (ADR 0087 D3,
			// landcheck.go), for the same reason and in the same place: the
			// base was already red, or the check could not answer, and it
			// landed anyway. Nothing is filed — this arm landed.
			if o.LandCheckWarning != "" {
				d.printf("⚠ %-14s %s\n", id, o.LandCheckWarning)
			}
			// And the session the landing could not put on the landed tip
			// (ADR 0104 D3), in the same place and for the same reason:
			// main has the commits, so nothing is filed.
			if o.SessionWarning != "" {
				d.printf("⚠ %-14s %s\n", id, o.SessionWarning)
			}
			if len(o.Dirty) > 0 {
				d.printf("◑ %-14s %d uncommitted path(s) left in %s — closed, and this part did not land\n",
					id, len(o.Dirty), AbbrevHome(t.Path))
				// The bead is where that has to be written, or the pass line is
				// the only record again and this sweep repeats it forever with
				// nobody reading it (ADR 0041 §1–§2, closeddirty.go). The marker
				// dedupes across all three sites, so the sweep's every-pass
				// cadence costs at most the one comment mergeBack may already
				// have left. The closer is the bead's assignee, then whoever
				// filed it — bd records no close actor (verifyCloser).
				noteClosedDirty(d.Bd, t.Repo, id, verifyCloser(is), is.Labels.Scope(d.App), t, o, d.printf, d.eprintf)
			}
			// This pass has now said something about this tree, and a
			// second line saying it is still standing would be that
			// sentence again in other words. The retire below is asked
			// anyway — a tree whose work was equivalent or just landed is
			// exactly the one that becomes retirable — but its KEEP is
			// left to the line above.
			said = true
		}
		d.retireTree(t, id, is.Status, blocks, grace, &lock, said)
	}
}

// standingMergeBlock is ranger-base-9u5zy's fix: true when this branch's tip
// already carries a merge-back verdict the store holds ON RECORD — an OPEN
// handoff pinned at this exact sha, or a CLOSED one the branch has not moved
// past since (priorMergeBlocked's own "still stands" rule, dispatch.go) —
// with the sentence to report in place of asking git the same question
// again.
//
// WHY THE QUESTION MUST NOT BE ASKED AGAIN. MergeSessionWork's rebase probe
// mutates the tree exactly like a human's checkout would to answer it:
// `rebase (start): checkout main` immediately followed by `rebase (abort):
// returning to refs/heads/<branch>`, both writing logs/HEAD (retire.go's
// header, MEASURED at a max gap of 46m over 641 probes and two days — always
// under the 1h default grace). Asked every pass over a branch whose answer
// cannot have changed, that write is indistinguishable from a human's own
// and keeps ADR 0058's fact 4 from ever being reached: the tree reads as
// "just written" forever, and `posse worktrees --retire` can never take it
// (MEASURED live on ranger-base-zrbff, 63 replays in one day's log). Skipping
// the probe here is what lets the tree actually go quiet, so the grace
// clock — and, once a human answers the handoff, the retire behind it — can
// run at all.
//
// AND WHY THE BRANCH IS ONLY HALF THE KEY (ranger-base-ejju3). Every reason
// MergeSessionWork blocks on is a statement about the BASE — "main moved on
// and replaying conflicts", "main moved on and <tree> has uncommitted
// changes", notOnBase, the detached base, the constitution refusal — so a
// record keyed on the branch alone caches the answer against the wrong
// operand. Keyed that way this skip made the premise above false exactly
// when the base moves, which is every time anything lands on main: a closed
// bead's work that WOULD now land was never landed by a pass, and a strand
// whose work had since reached main under another sha was reported a strand
// forever, both until a human closed the block by hand.
//
// So the operands are re-read on every pass, and blockStillStands is where
// the tension is paid: it asks the three questions that can change the
// answer without writing the session tree — the base moved back under the
// branch, the work reached the base under other shas, the dirt was cleaned —
// and, for the one that used to need the rebase, asks the replay itself in
// the repo's object store (mergesCleanly) behind a record of the base that
// replay last really ran against (probedBaseKey, ranger-base-c6ohn). Keying
// the skip on the base's sha instead would re-probe on every base move, which
// is most passes, and that is the every-pass tree write ranger-base-9u5zy
// removed — the record is what buys the fourth question at one probe per base
// MOVEMENT rather than one per pass.
//
// ("", nil, false) whenever the answer might be new: no block on record yet
// (the first attempt still has to happen and file one), the pin cannot be
// read (an OPEN block's only evidence that its branch has not moved — a
// missing pin falls back to asking git for real, which self-heals the pin on
// the very next pass), the branch has moved since a CLOSED verdict, which is
// a question nobody has answered yet, or an operand of the question itself
// has moved.
func standingMergeBlock(t *SessionTree, blocks *blockedRecord) (string, []string, bool) {
	prior, err := blocks.on(t)
	if err != nil || prior.ID == "" {
		return "", nil, false
	}
	// Hoisted, because every arm below needs it and the two that used to ask
	// separately (workHead here, workHeadTime's own call) must not be able to
	// answer about two different commits.
	head, ok := workHead(t)
	if !ok {
		return "", nil, false
	}
	var say string
	if prior.Open {
		pinned, err := git(t.Repo, "rev-parse", "--verify", "--quiet", blockedPinRef(t.Branch))
		if err != nil || pinned == "" || pinned != head {
			return "", nil, false
		}
		say = fmt.Sprintf("%s already answered this and is still open — not retried, so %s is left untouched", prior.ID, AbbrevHome(t.Path))
	} else {
		if prior.Verdict.IsZero() {
			return "", nil, false
		}
		tip, tok := commitTime(t.Repo, head)
		if !tok || tip.After(prior.Verdict) {
			return "", nil, false
		}
		say = fmt.Sprintf("%s already answered this and closed it, and %s has not moved since — not retried, so %s is left untouched", prior.ID, t.Branch, AbbrevHome(t.Path))
	}
	dirty, stands := blockStillStands(t, head, prior)
	if !stands {
		return "", nil, false
	}
	return say, dirty, true
}

// blockStillStands re-asks the standing verdict's question over the operands
// it was actually about, and it asks them IN MERGESESSIONWORK'S OWN ORDER so
// the two can never disagree about which obstacle comes first: fast-forward,
// equivalence, dirt, replay. false is "this could land now — probe for real",
// and the dirt it read comes back either way because the caller reports it on
// every pass (ADR 0041 §1–§2) and a second `git status` would be a second
// reading of the same question.
//
// NONE OF THESE WRITES THE SESSION TREE, which is the whole constraint
// (ranger-base-9u5zy, ADR 0058 fact 4). Two run in the repo — merge-base and
// equivalentOnBase's rev-list/cherry — and the third is `git status`, which
// the pass already ran here before this function existed.
//
// THAT THIRD ONE DID WRITE, and this header said it did not (ranger-base-
// a8tqz). The claim was "MEASURED writes nothing over a blocked tree in the
// steady state, dirt or no dirt" — measured on an idle box, where the stat
// cache settles in a pass or two. `git status` refreshes a racy index and
// writes it back, an aborted rebase is what makes the index racy, and under
// load the refresh can repeat on every pass without end (MEASURED, 3 trials,
// one of which never went quiet in 8 — dirtyPaths' header has the numbers).
// lastTreeWrite reads the newest mtime in the git dir, so that write held the
// grace clock open exactly the way the rebase probe used to. dirtyPaths now
// passes --no-optional-locks, which is what makes this paragraph's first
// sentence true rather than aspirational; the pins in mergeblocked_qa_test.go
// are what caught it, on ubuntu under the full suite.
//
// AND THE FOURTH OPERAND, WHICH IT NOW DOES ASK (ranger-base-c6ohn): whether
// a base that moved FORWARD would replay cleanly — the conflicting commit
// reverted by a NEW commit rather than reset away, or fixed on main some other
// way. Nothing above can see it: the base is not an ancestor of the branch, so
// there is no fast-forward; the work is on main under no sha at all, so there
// is no equivalence; the tree is clean, so it is not the dirt arm. Only the
// replay answers it, and the replay is the tree write this whole mechanism
// exists to stop. It is asked as a FILTER and a RECORD, because either half
// alone is one of the two bugs this file is about:
//
//   - the filter is `git merge-tree --write-tree` (mergesCleanly), which
//     merges in the repo's object store with no worktree at all, so asking it
//     every pass writes nothing the grace clock reads. It is not an authority —
//     a whole-branch merge is not a commit-by-commit replay — so a clean answer
//     is "worth asking git for real" and never "this will land".
//   - the record is the base sha the replay last actually ran against
//     (probedBaseKey, written by MergeSessionWork). Without it, the branch where
//     the filter and the rebase disagree is probed on every pass forever, which
//     is ranger-base-9u5zy's bug back wearing the other operand's clothes; with
//     it, a probe costs one tree write per base MOVEMENT.
//
// THE RESIDUAL, STATED RATHER THAN HIDDEN: a branch where the two disagree,
// over a base that moves every pass, still probes every pass. Nothing cheaper
// than the replay can tell that branch from the one that would now land, and
// the population is narrow — a branch whose net diff is empty where its own
// commits conflict one at a time. A base that moves and STILL conflicts is the
// common case and costs nothing: the filter answers no, and the tree stays
// quiet (TestABaseThatMovesAndStillConflictsKeepsTheBlockAndTheTreeQuiet).
//
// A base with nothing to land on (t.Base == "") is left standing: the block's
// reason is that the branch records no base at all, and that is not a fact
// about anything read here.
func blockStillStands(t *SessionTree, head string, prior priorBlock) ([]string, bool) {
	dirty := dirtyPaths(t.Path)
	if t.Base == "" {
		return dirty, true
	}
	// A PARK HOLDS A COMMIT THIS LANDING WOULD PUT BACK (ranger-base-3s2ig).
	// First, because MergeSessionWork asks it first — this function's whole
	// contract is that the two cannot disagree about which obstacle comes
	// first — and because the answer is a fact about the REPO's refs that
	// neither the base moving nor the dirt can change. Without it the arms
	// below reach mergesCleanly, which answers "worth asking git for real"
	// over a carrier whose replay is clean (MEASURED: that merge-tree exits 0,
	// which is the defect's own measurement), so every pass re-entered
	// MergeSessionWork to be refused again by the guard there.
	//
	// It has the pass that can see it stop being true, which is what every
	// reason here is held to: the park ref is lifted, or its commits reach the
	// base, and `parkedInRange` answers empty on the very next pass.
	//
	// Nothing here writes the session tree — the reads are refs and rev-lists
	// in the REPO — which is this function's other constraint (ADR 0058
	// fact 4).
	//
	// A read that FAILS falls through rather than standing: the authority on an
	// unaskable question is MergeSessionWork, which refuses on it in words, and
	// a probe is how this function hands a question it cannot answer back to
	// the thing that can.
	if ref, _, err := parkedInRange(t.Repo, t.Base, t.Branch); err == nil && ref != "" {
		return dirty, true
	}
	// The base moved back under the branch — the operator reset or reverted
	// what conflicted — and the landing is now the fast-forward that touches
	// no worktree at all.
	if reaches(t.Repo, head, t.Base) {
		return dirty, false
	}
	// Or the work reached the base under other shas while the block stood
	// (ranger-base-g2xf). That is the arm that ENDS a strand — Merged with
	// nothing left to land — and it is the one ADR 0058 D2 needs to reach for
	// the tree to become retirable by the measured path.
	if len(equivalentOnBase(t.Repo, t.Base, head)) > 0 {
		return dirty, false
	}
	// git will not rebase over uncommitted paths, so while they are there the
	// answer cannot have changed whatever the base did.
	if len(dirty) > 0 {
		return dirty, true
	}
	// And the other side of that: a block that WAS the dirt, over a tree that
	// is clean now. The persona deleted the stray file and restored the
	// edited one — dirtyPaths reads empty, nothing was committed, so neither
	// the branch nor the base moved and nothing above this line can see it —
	// and the rebase that would now succeed was never attempted again
	// (ranger-base-ejju3, the findings bead's second trigger). The verdict's
	// own body is the record of which obstacle it was.
	//
	// AND THAT BODY IS KEPT CURRENT, which is what bounds this un-skip
	// (ranger-base-zyrr4). It used to be written once and never again, so on
	// a tree whose dirt was cleaned while the base still CONFLICTED this line
	// said un-skip on every pass forever and the replay it let through wrote
	// the tree every time — ranger-base-9u5zy's bug back, silent because the
	// handoff was deduped. restateMergeBlocked now rewrites an open block's
	// description when the obstacle stops being the dirt, so the probe this
	// line allows happens ONCE: it returns the conflict reason, the handoff is
	// restated to it, and the next pass reads a body that no longer names the
	// dirt. The two ends read the same predicate so they cannot drift.
	if blockedOnDirt(prior.Why) {
		return dirty, false
	}
	// And the last operand, the one only the replay can answer — a base that
	// moved FORWARD past the conflict (ranger-base-c6ohn; the header has the
	// shape and the residual). The base's sha is resolved once and used for
	// both halves, so the record cannot be compared against one commit while
	// the filter merges another.
	base := refSHA(t.Repo, t.Base)
	if base == "" {
		// The base does not resolve. That is not "it still conflicts" and it
		// is not a licence to write the tree either: it is a question that
		// could not be asked, and every one of those here leaves the block
		// standing.
		return dirty, true
	}
	if base == probedBase(t.Repo, t.Branch) {
		// A replay already ran against this exact base and the block is what
		// it produced. Asking again could only reproduce the same answer while
		// writing the tree — ranger-base-9u5zy's sentence, now keyed on the
		// operand the answer is actually about.
		return dirty, true
	}
	return dirty, !mergesCleanly(t.Repo, base, head)
}

// retireTree is ADR 0058 D2: the landing sweep's own act on a tree there is
// nothing left to keep. It is the last thing said about a tree, after the
// landing, because a tree that just landed is exactly the one that becomes
// retirable — the equivalence case prints its `≡` line one final time and
// then goes.
//
// The predicate is asked TWICE and that is the point (ADR 0011 §2's reclaim
// rule, rangerhq-3a5t): once outside the launcher lock, cheaply, so that the
// common tree — inside its grace, or with a session still alive — costs no
// lock at all; and then facts 2 and 3 again with the lock HELD, because
// evidence read before the lock is a fact about the instant it was read and
// not about the instant `worktree remove` lands. Between the two a `posse
// new` can create this session's name again, and a commit can arrive in the
// tree.
//
// `said` is whether the caller already printed a line about this tree. One
// tree, one line: a keep is worth saying on every pass it holds (kftx), and
// saying it twice is how a board of 70 trees stops being read at all.
func (d *Dispatcher) retireTree(t *SessionTree, id, status string, blocks *blockedRecord, grace time.Duration, lock **LaunchLock, said bool) {
	v := retirable(t, status, blocks, d.HB, grace)
	if !v.retire {
		if !v.quiet && !said {
			d.printf("◑ %-14s %s kept: %s\n", id, t.Branch, v.why)
		}
		return
	}
	if d.DryRun {
		// It writes NO ref either (ADR 0058's amendment, point 4). --dry-run
		// promises a pass that changes no state, and a ref under
		// refs/posse/retired that nothing prunes is state.
		//
		// THE KEPT ARM IS NOT REACHED FROM THE SWEEP TODAY and the pin says
		// so out loud (retirekept_qa_test.go): landClosedTrees under
		// --dry-run says `would land …` and continues for every tree with
		// anything ahead of the base, and a kept retire is by definition a
		// tree that has. The sentence lives here because this is where it
		// belongs the moment that changes, and widening the continue is a
		// change to what --dry-run predicts over every other class — a tree
		// that would fast-forward reads as unpaired until it has, so the
		// retire asked before the land answers about a tree that will not
		// exist. Left to whoever revisits the dry run (ranger-base-daa60).
		if v.kept.ref != "" {
			d.printf("would retire %s and %s, keeping %s commit(s) at %s (bead %s: %s)\n",
				AbbrevHome(t.Path), t.Branch, v.kept.n, v.kept.ref, id, v.why)
			return
		}
		d.printf("would retire %s and %s (bead %s: %s)\n", AbbrevHome(t.Path), t.Branch, id, v.why)
		return
	}
	if *lock == nil {
		l, err := lockLaunches(d.App, d.outWriter())
		if err != nil {
			d.eprintf("posse: %s not retired — the launcher lock is unavailable (%v)\n", t.Branch, err)
			return
		}
		*lock = l
	}
	keep, why := retireHeldOrAlive(t, blocks, d.HB)
	if why != "" {
		// It changed under us in the window the lock exists to close. Said
		// whatever the caller printed: this is not the standing condition
		// `said` covers, it is the race being caught.
		d.printf("◑ %-14s %s kept: %s (it changed while the lock was being taken)\n", id, t.Branch, why)
		return
	}
	// The ref goes down BEFORE anything is removed, and it is the RE-READ's
	// answer that decides whether there is one — a landing that arrived
	// while the lock was being taken turns a kept retire into a measured
	// one, and the sentence is rebuilt from the same reading so the line
	// describes the act rather than the guess that preceded it.
	if keep.ref != "" {
		if w := keepRetiredTip(t); w != "" {
			d.printf("◑ %-14s %s kept: %s\n", id, t.Branch, w)
			return
		}
	}
	if err := RemoveSessionTree(t, false); err != nil {
		d.printf("⚠ %-14s %s not retired: %v\n", id, t.Branch, err)
		return
	}
	d.printf("⌫ %-14s %s retired: %s\n", id, t.Branch, retireWhy(t, keep, grace))
}

// nothingToLand is the sweep's landing test: true only when this tree holds
// nothing the base does not, on EITHER of the two tips a session's work can
// sit on, which is the one state with nothing to land and nothing to say
// about landing. It used to be the SKIP test and the whole of what this
// sweep asked; since ADR 0058 a true answer only means the landing half has
// nothing to do, and the tree goes on to the retire below.
//
// IT ASKS BOTH TIPS (ranger-base-vavx2), for removalTips' reason
// (ranger-base-v2rj7): `<base>..<branch>` is ZERO over a worktree whose HEAD
// is DETACHED, because a commit made there writes no ref and the branch is
// still where it was cut — and that is what a container-tier session is
// launched on ON PURPOSE, since a ref-less commit is what buys the `:ro`
// common dir (PrepareSessionHead, ranger-base-t4f1). So the whole of such a
// session's work read here as "already on the base", and the tree was skipped
// before the bead was read, before MergeSessionWork was called, and before
// any line was printed — over exactly the population this sweep exists for, a
// close nobody watched. MEASURED 2026-09-05: a stamped detached tree with one
// commit on it and a CLOSED bead drew the empty string out of this pass and
// left main not reaching the commit.
//
// The head is not asked INSTEAD, which would be a trade and not a fix: a
// branch holding a commit its own worktree walked away from is landable work
// the head does not reach, and MergeSessionWork lands the branch for it.
// Skipping is what has to be unanimous, so any tip with something ahead of
// the base sends this tree on to be read, merged and reported.
//
// Every unanswerable question fails to the same side the count always did: a
// detached REPO (no base) or a tip git would not count is not "nothing to
// land", so it goes on to ask the bead and lets MergeSessionWork say in words
// why it cannot happen (ranger-base-gs9j).
func nothingToLand(t *SessionTree) bool {
	if t.Base == "" {
		return false
	}
	branchSHA := ""
	if branchExists(t.Repo, t.Branch) {
		branchSHA, _ = git(t.Repo, "rev-parse", "refs/heads/"+t.Branch)
		if n, ok := unlandedCount(t); !ok || n > 0 {
			return false
		}
	}
	// `head != branchSHA` and not "is the HEAD detached", removalTips'
	// threshold: what matters is whether the branch tip above already
	// accounted for this commit, and where the two are the same commit it
	// did — so this arm is the detached case and only it, a no-op over a tree
	// whose HEAD is on its own branch.
	if head, ok := workHead(t); ok && head != branchSHA {
		if n, ok := unlandedAhead(t, head); !ok || n > 0 {
			return false
		}
	}
	return true
}

// unlandedCount is how many commits the BRANCH has that its base does not,
// and whether the question could be answered at all. false is a detached
// repo or a branch git would not count — neither of which is "nothing to
// land", so both go on to ask the bead and let MergeSessionWork say in words
// why it cannot happen.
//
// The branch tip and nothing else, because that is one of the two questions
// its callers ask and they compose the other themselves: the SWEEP asks
// nothingToLand above, and unaccountedFor (worktree.go) asks this first —
// its sentences are the branch's, `git log <base>..<branch>` to read and
// `--land --force` to run — and then asks unlandedAhead of the tree's HEAD
// when the branch has nothing, rewriting the sentence for the tip it found
// (ranger-base-qihvt). Neither caller may take this count for the whole
// answer: it is ZERO over a detached tree holding a session's entire work.
func unlandedCount(t *SessionTree) (int, bool) { return unlandedAhead(t, t.Branch) }

// unlandedAhead is that count asked of one named tip.
func unlandedAhead(t *SessionTree, tip string) (int, bool) {
	if t.Base == "" {
		return 0, false
	}
	out, err := git(t.Repo, "rev-list", "--count", t.Base+".."+tip)
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(out)
	if err != nil {
		return 0, false
	}
	return n, true
}

// beadFromMeta is the other record, and the transition: a tree cut before
// the branch was stamped (every tree standing when this landed) still has a
// live session meta naming its bead, and that is the record mergeBack itself
// reads. Joined on the branch and not on the name alone — a meta whose
// session was recreated elsewhere is a different tree's record — and the
// answer is written onto the branch, so the backfill happens once and
// survives the kill that takes the meta away.
//
// "" whenever the two records cannot be joined, which the caller reports and
// never guesses past.
func (d *Dispatcher) beadFromMeta(t *SessionTree) string {
	m, ok := d.HB.readMeta(SessionOfBranch(t.Branch))
	if !ok || m.Bead == "" || m.Branch != t.Branch {
		return ""
	}
	// The backfill is a WRITE, so --dry-run reads the meta and stamps
	// nothing: the flag's whole promise is that a diagnostic pass changes no
	// state, git config included.
	if !d.DryRun {
		if err := recordBead(t.Repo, t.Branch, m.Bead); err != nil {
			d.eprintf("posse: %s not stamped with bead %s (%v)\n", t.Branch, m.Bead, err)
		}
	}
	return m.Bead
}
