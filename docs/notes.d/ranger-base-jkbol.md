# ranger-base-jkbol — the landing gates read the commit that lands

Every content gate on `MergeSessionWork`'s path took its diff from `workHead` —
the WORKTREE's HEAD first, the branch ref only for a tree that is already gone —
while a landing fast-forwards the BRANCH. For a tree sitting on its own branch,
and for a retired tree, those are one commit; they are two the moment a seat
steps HEAD off the tip it committed, and then three gates read a diff that was
not the landing's.

Found while re-verifying the 22c1d038..e72fa82f install (ranger-base-q4p06),
which shipped the credential gate the pattern was carried into.

MEASURED 2026-12-26, this box (Linux 7.2.15, go 1.27.3, git 2.56.0), from this
bead's worktree over main at dcac80c4.

## The reading

- `credentialOnBranch` (credentialland.go), `constitutionOnBranch` and
  `beadlessOnBranch` each took `workHead(t)` and diffed `t.Base...head`.
- `workHead` (worktree.go) asks the worktree's `rev-parse HEAD` first and falls
  back to `refs/heads/<branch>` only when the tree is gone.
- What lands is the BRANCH: `merge --ff-only t.Branch` on the unreplayed arm and
  on the replay's. Between the last gate and either merge, nothing compared the
  tree's HEAD with the branch tip. `landed()`'s off-branch refusal runs AFTER the
  merge.

The reproduction is the finding's own, in a scratch repo with plain git: commit
a credential-shaped line on `sess`, then `git checkout --detach HEAD~1` in the
worktree. `base...HEAD` adds zero lines, `main..sess` is one commit, and
`merge --ff-only sess` puts the line on main.

Who can reach it: a seat that can write its own `refs/heads/<branch>`, which is
a shim or degraded seat. A walled seat cannot — its branch moves only by
`spliceDetachedWork`, which takes the tree's HEAD, so a commit it steps off is on
no ref at all. The credential half needs a seat to commit a literal and then
leave HEAD off it (checking out an earlier commit to "undo" one is how). The
constitution half is the same bypass and can be used on purpose.

## The fix

1. The tip is resolved ONCE, from the ref the merge moves, after the splice and
   before the count: `tip := refSHA(t.Repo, t.Branch)`. Every reader on the path
   takes it — the count, `parkedLanding`, `landingGateReason`, the three content
   gates and `alreadyOnBase` — so the gate and the landing cannot be about two
   commits, and three reads of a ref a seat can still move cannot be three
   answers.
2. Both merges take that SHA and not the branch name, which closes the window
   between the last gate and the fast-forward. git refuses a sha exactly as it
   refuses a name, and a seat that moves its ref after the gates ran simply
   lands the read tip with the rest left for the next pass to read.
3. The tree's own HEAD is asked before anything merges: a HEAD its branch does
   not reach returns through `landed()`, which already has the words and the
   `equivalentOnBase` escape with them. Asked on the fast-forward arm only —
   `attachForReplay` refuses the identical shape before the replay's merge and
   in sharper words, so asking here on that arm would replace a refusal that
   names the rebase with one that does not.
4. `regenTip` is the one re-read the path still needs: `refreshGeneratedIndex`
   commits the reproduced index ON the branch, after the gates, so a
   fast-forward to the gates' sha would drop the very commit it just made
   (ranger-base-7h8k4's defect, with `o.Regenerated` claiming otherwise). It
   takes the new tip only when the launcher's own commits are all that moved it
   — the new tip reaches the old one AND the distance is exactly the count
   reported — and refuses otherwise rather than landing commits no gate read.

A finding kept rather than fixed: the REPLAY arm was never reachable by this
shape. `attachForReplay` refuses a detached tree whose branch tip differs from
its HEAD, in either direction, so a base that had moved stopped the bypass for
reasons that had nothing to do with content. The fast-forward arm — the arm ADR
0087's land check does not run on at all, and the arm the credential incident
landed through — was the whole of the exposure.

## The positive controls

Both mutants were applied to a copy and restored from it (the work was not
committed when they ran), and the restore was asserted by `grep -c MUTANT`.

Mutant 1, the pre-fix reading — the three content gates back on `workHead` and
the unreplayed merge back on the branch name, everything else as it is now:

- `TestQALandingGatesReadTheBranchTipAndNotTheTreesHead` lands all three shapes.
  Each subtest reports `Commits:1 Merged:true` over a branch whose tip carries
  the constitution edit, the assigned secret and the beadless commit
  respectively — the fast-forward returned nil, so the base is at the tip and
  the lines are in its checkout.
- `TestQALandingGatesReadTheBranchTipOnTheReplayArmToo` reds differently, which
  is the arm's point: the refusal that arrives is `attachForReplay`'s and names
  no shape.
- `TestQAEveryLandingFastForwardTakesAShaAndNotTheBranchName` reds on the merge
  it renamed.
- `TestQALandingStillLandsWhenTheTreesHeadIsMerelyBehind` passes, as it must:
  ordinary work landed before this change too.

Mutant 2, the pre-merge off-branch question deleted:

- `TestQALandingRefusesAStrandedTreesHeadBeforeTheFastForward` reds on both
  halves — "the base moved from 76cfd51e to a9e0ac9a while the outcome said
  nothing was landed", and `fix.txt` reached the base's checkout. That is the
  partial landing with a report over it that fix 3 removes.

## Residuals

- Everything `credentialland.go` and `beadland.go` already state about their own
  tables and ranges is unchanged: this bead moved WHICH commit they read and
  nothing about what they can see in it.
- A seat that moves its own ref between the tip read and the merge still has the
  extra commits land on a later pass, which is correct — they land over gates
  that have read them — but the sweep will print one pass of "nothing to land"
  arithmetic computed from the earlier tip.
- `regenTip`'s refusal is the one new merge sentence, and it shares one wording
  across its arms on purpose: they differ in what the parenthetical says, never
  in what was decided, and every merge refusal needs a case in
  `mergeBlockedCases` a fixture can actually drive.
