# ranger-base-fejz6 — the push scan excludes what the destination advertises, and the regen operand is pinned

Two findings from the verify of ranger-base-hpinu and ranger-base-i4c9y
(ranger-base-jpsjn). Both closes held on their own acceptance; these are what
survived them.

MEASURED 2026-12-27, this box (Linux 7.2.15, go 1.27.3, git 2.56.0), from this
bead's worktree over main at e6f72e19.

## 1. The push scan's exclusion came from a file every worktree can write

`RunGatesPushScan` (internal/posse/pushcredential.go) read each ref line as
`<local> ^<remote-sha> --not --remotes=<name>`. Remote-tracking refs are a
local cache in the git COMMON dir, shared by every session worktree of the
repo. A tracking ref planted at the tip, under any name below
`refs/remotes/<that remote>/`, took the whole range out of the read, and the
push passed with stdout and stderr both empty. The plant lasts, so the push
can come days later. A push to a URL widened the exclusion to `--remotes`, so
there any remote's tracking refs hid it.

Now the exclusion is `^<sha>` for every commit the DESTINATION advertises
(`git ls-remote` at each push URL of a named remote, or at the URL itself)
that this repo has, filtered to commits through one `cat-file --batch-check`.
A named remote with several push URLs excludes only commits every URL
advertises. If a destination cannot be listed, nothing but the ref list's own
remote shas is excluded, and stderr says so. That over-reads, and may refuse a
new branch over history the remote already has. It never under-reads.

What it costs: one ls-remote per push URL per push. The push is already a
network operation. That cost buys the two cases the old exclusion covered (a
new branch, and a commit already public on another branch) without a writable
input, so the architecture question the finding raised does not arise.

A refusal's `git log -p` line now shows the destination's exclusions as a
count rather than one `^<sha>` per remote ref.

Pinned by arm 15 of pushcredential_qa_test.go
(`TestQAPushScanATrackingRefPlantDoesNotEmptyTheRange`). It plants at the tip
under `refs/remotes/origin/` and under another remote's name, and pushes to the
named remote and to its URL, both as an update and as a new ref. An unlistable
destination must over-read and say so. MEASURED: putting
`--not --remotes` back into `pushRevs` reds arm 15 (all 8 plant rows) and the
end-to-end arm. The end-to-end arm (11) used to simulate "the remote before
the push" by moving the tracking ref, which is the assumption removed here. It
now rolls back the bare remote's own ref.

The description of the range in docs/notes.d/ranger-base-i4c9y.md is that
bead's record of what it shipped and is left as written. The file header of
pushcredential.go is the current statement.

## 2. The regen compare's operand was pinned by nothing

ranger-base-hpinu made `regenTip` compare the re-read branch against the sha
`commitGeneratedIndex` returned. Arm 7 drives the compare. Nothing told that
sha apart from a second re-read of the ref: `made = refSHA(t.Repo, t.Branch)`
at the binding (worktree.go, `refreshGeneratedIndex`) left every landing test
green, per the verify's mutant H4.

Arm 10 of landingtip_qa_test.go
(`TestQALandingTipOperandIsTheShaTheGeneratedCommitReturned`) is a source pin
in arm 5's shape, for arm 5's reason: only a hook that commits mid-pass could
drive it, and that pins the hook's timing. It checks every link of the chain:

- inside `refreshGeneratedIndex`, `made` is only `""` or the name bound from
  `commitGeneratedIndex`'s first result;
- that name is assigned from nothing else;
- the success return hands `made` back;
- at both consumers (`regenTip`'s `want`, `replayTipRefusal`'s `made`), the
  operand is the name bound from `refreshGeneratedIndex`'s second result.

The pin fails closed on the consumer count. MEASURED, every mutant red: H4 at
the binding; reassigning the sha from `refSHA` before the binding; and a
`refSHA(...)` operand at each consumer call site.
