# ranger-base-b2hcd — the credential gate reads every commit, because a fast-forward lands every commit

ranger-base-ydtaz's gate (`credentialOnBranch`, internal/posse/credentialland.go)
read `diff base...tip`: the NET tree the branch adds up to. A fast-forward does
not land a tree. It lands commits, and `git log -p` on the base reads every one
of them. So a credential line that one commit added and a later commit removed
was in no diff the gate read. The landing reported success, and the commit that
carried the line was on main for the next push to publish.

The refusal's own first remedy was that route: "take it out of <branch> and let
the next pass land it". A seat that did exactly that, with a new commit (what
AGENTS.md's "correct a bad commit with a NEW one" asks for everywhere else),
emptied the net diff, and the next pass landed the carrying commit with nothing
printed.

MEASURED 2026-12-26 by the verify probe of ranger-base-z6o44, on this box at main
dcac80c4, before this fix: the overwrite arm and the delete arm both returned
`Merged=true Rebased=false Reason=""`, and `log -S` found the value in both
commits on the base. Re-run against this fix, both arms refuse and name the
carrying commit.

## What changed

- **The read is per commit.** `git log --patch --reverse base..tip`, with
  `memoryDiff`'s hardened flags taken from `memoryDiff` itself, and each
  commit's diff passed to the same `firstCredShapeInDiff`. The shape table, the
  added-lines rule and the `++ `-renders-as-`+++ ` boundary are unchanged. The
  format line is a marker plus `%H %P` and nothing else, so no commit message
  reaches the reader. `--root` and `--no-show-signature` are there because
  `log.showRoot` and `log.showSignature` are config settings.
- **Merges are read as what the merge itself adds** (`--diff-merges=remerge`):
  the merge's tree compared with git's own re-merge of its parents. A plain
  `log -p` shows a merge no diff at all, which would have been a new hole. A
  first-parent diff would re-read every line of main a seat merged in, and
  refuse every branch that ever merged a planted fixture.
- **An octopus merge is an unread diff.** remerge is documented for
  two-parent merges only, so an octopus refuses through the existing
  unread-diff sentence rather than landing unread.
- **The refusal says rotate and rewrite, and names the commit.** The first
  branch now reads "rotate it and rewrite <branch> so that no commit on it
  carries the line (a later commit that deletes it leaves it in <sha>, and
  every commit is read)". The sha is there because the file and line belong to
  that commit, and the tip may no longer have them. The read recipe is
  `log -p base..branch`, two dots. Three dots in `log` is a symmetric
  difference, so the old recipe also listed the base's own commits.

## What it costs

| range | net diff (old) | per commit (new) |
|---|---|---|
| main's last 5 commits | 22-72ms | 23-80ms |
| main's last 40 commits | 45-101ms | 92-205ms |

MEASURED 2026-12-26, this box, warm, five runs each, at a load average of 6-15.
That is the same order as before, and well below ADR 0087's 13-16s land check.

## What is pinned

Four new arms in `internal/posse/credentialland_qa_test.go`: (9) overwrite and
delete both refuse and name the carrying commit; (10) the refusal says rotate
and rewrite, the old new-commit route is refused, and the rewrite it prescribes
lands with nothing of the value on main; (11) a merge that adds a line of its
own refuses, while a merge of main that already carries a fixture lands; (12)
an octopus refuses as unread.

Mutants, each run against the credential pins and each killed:
`--diff-merges=off` (11), `--diff-merges=first-parent` (11), octopus allowed
(12), reading only the last commit's diff (9 and 10).

## Not closed here

- ranger-base-ckfau
- ranger-base-i4c9y
