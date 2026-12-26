# ranger-base-xvwfh — the deterministic half: a landing carries no commit that names no bead

The same incident as ranger-base-ydtaz (both from ranger-base-w8f5j): a seat
reap fast-forwarded 869413b5 "add note" onto this repo's main out of a seat
whose bead was being worked in a different repository. ydtaz shipped the gate
that reads what such a commit CONTAINS, against a table. This is the gate that
reads what every stray commit LACKS, with no table and no heuristic: the
launcher refuses to land a branch carrying a commit whose message cites no bead
from the store the seat's own bead came from.

MEASURED 2026-12-26, this box (Linux 7.2.15, go 1.27.3, git 2.56.0), from this
bead's worktree, over main at e72fa82f.

## The signal, and the field it must not read

`branch.<branch>.posseBead` (`beadKey`) is written at every launch and says
which bead a session branch was cut FOR — the record `landClosedTrees` refuses
to guess past and `vulnPrivateOwnBead`'s exemption is keyed on. What the gate
takes from it is the issue PREFIX, so nothing is hardcoded to an instance and a
renamed store moves the gate on the next launch.

It reads that record with `beadOf` and never `SessionTree.Bead`, and that is
load-bearing rather than stylistic: only one of the two constructors fills the
field. `SessionTreesIn` does (worktree.go) and `SessionTreeOf` does not
(relaunch.go) — and `SessionTreeOf` is the judged close's and the kill's, which
is to say the path the incident itself took. A gate keyed on the field would
have stood down on exactly the landing it was filed for, silently, while
reading as implemented. `beadLandTree` asserts the record rather than assuming
it, so a fixture cannot hide that regression either.

## The whole message, not the subject

The bead's FIX said "a commit whose subject carries no bead id". It ships
reading the whole message, on a measurement. AGENTS.md's provenance promise is
`git log --grep <id>`, and `--grep` reads the message:

```
last 600 commits, id anywhere in the message   600   (0 would be refused)
last 600 commits, id in the SUBJECT            596   (4 would be refused)
all 3,070 commits, id anywhere in the message  3,022
the 23 merge commits on main, id anywhere      23    (every one)
```

The incident's own commit object is still readable in this repo (it was
dropped from main's history, not from the store), and the predicate was run
against it rather than against a reconstruction: its whole message carries
**zero** ids from the current store, so this gate refuses that landing. No
part of its content was printed to get that reading — only the count.

And the gate holds nothing back that is already waiting: over all 11 unlanded
`refs/heads/posse/*` branches on this box at the time this landed, every one
with a bead record, the predicate found **0 beadless commits** — so the first
landing after it installs refuses nothing, and the first refusal anybody sees
will be about a commit written after this page.

The four a subject rule would have refused — bbf05394, 6305ae02, 8fea4c59,
9dc0284f — each carry two or three ids in the body and are commits any reader
would call correct. ADR 0101 D2 accepted 3-in-600 false refusals for the
credential gate because a credential that leaves the box is unrecoverable and
rotation is the only fix; a commit whose provenance is in its body and not its
first line is a style note, so the stricter predicate buys nothing and costs a
hand landing every few weeks. The 48 misses over all history are 2026-10-04 and
older — 41 of them one 2026-09-05 batch of operator ADR-simplification commits,
the rest the repo's first fortnight — so the convention post-dates them and the
gate is not retroactive about anything that can still land.

## No allow list, and none needed

ADR 0101 D2's posture, and here it costs nothing at all. posse's own landing
commit is `landing: regenerate <path> (<branch>)` (`commitGeneratedIndex`) and
a seat's own merge of a moved base is `Merge branch 'main' into <branch>`; a
session branch name carries persona, repo and bead id by construction
(`SessionForBead`), so both subjects name a bead already. That is what
`commitGeneratedIndex`'s own header says it relies on, and arm 8 of the pin
asserts it over the real format strings instead of a lookalike — five of main's
23 merge commits name their bead through the branch name alone.

The one consequence is for the right-hand side of the match. In
`posse/dinesh-posse-ranger-base-xvwfh` the byte before the prefix is a `-`, so
`namesBead` can take no left-hand word boundary; what bounds it is that a bare
prefix with nothing after it is not an id.

## Placement and cost

In `MergeSessionWork`, after the credential gate and above the arm split — ADR
0101 D3's rule, a gate that reads commits runs above the split, and the
incident landed through the unreplayed fast-forward. After the credential gate
so a branch holding both keeps the sharper refusal. Two-dot and not three,
where the two content gates above it use three: they diff, and a diff wants the
three-dot form so a base that moved on is not this branch's to answer for;
this enumerates COMMITS, and `base..head` is already exactly the commits the
landing would add — the same range `rev-list --count` reports as `o.Commits`,
so the gate and the count cannot disagree. `--reverse`, so "the first of them"
in the sentence is the first commit the base would take; git's default
newest-first named the last stray and read as the earliest.

Paid on every landing attempt of both arms, inside the launcher lock, warm, at
a one-minute load average of 8.54:

```
branch record read (git config --get)              5ms
log over a five-commit range                       3ms
      over forty                                   4ms
      over three hundred                          11ms
```

Against the credential gate's 31ms and ADR 0087's 13-16s for the land check,
it is not a cost this path can feel.

## What the refusal says, and what it will not say

The sha and never the subject — `credentialLandRefusal`'s rule carried to a
gate whose subject is not itself a credential. `o.Reason` is embedded verbatim
in a merge-back bead by `noteMergeBlocked` and printed by every pass until the
branch moves, and a commit that cited no bead is a commit nothing has vetted:
869413b5's own subject was `add note` over a password-shaped literal. The sha
is what `git log -p` opens and it cannot carry a value. The count travels
because one stray commit and a branch of twenty are different readings —
dropping a commit against rebuilding a branch — and a count derives nothing
about what the commit says. Both remedies are prescribed, for
`credentialLandRefusal`'s reason one class over: the launcher cannot tell a
commit belonging to another repository's work from a seat that forgot the id,
and the two answers are opposite.

## Residuals, stated

1. A commit naming only a bead from ANOTHER store is refused. Zero of main's
   last 600 are that shape, and the 145 over all history that name this
   instance's retired prefix all predate the current store.
2. The gate cannot see WHICH repo a bead's work belongs in, which is the
   incident's other signal and the half of the bead's FIX this does not
   deliver. The repo a bead names lives in the bead's own record, not in git,
   and reading it would be a bd query per landing inside the launcher lock.
   The incident commit is refused here regardless, by naming no bead at all.
3. A stray commit that happens to quote an id — a reverted hunk, a pasted log
   — passes. The gate's subject is a commit with NO provenance.
4. A tree with no bead record is not judged: a crew session's tree has none by
   design, so does every tree cut before the stamp landed, and so does one
   made by hand. `unaccountedFor` refuses that population on the `--land` path
   for a better reason than a message parse could give.

## Fixtures this moved

Five existing fixtures recorded a bead on the branch and then committed a
subject that named none — the shape this gate refuses. Each now names its arm's
bead, which is what a dispatched seat commits anyway and what
`landdetached_qa_test.go` already did: `TestKillDefersTheLandingWhileALauncherRuns`,
`TestQADetachedRelaunchStillLandsTheSessionsWork`,
`TestLandSessionTreesFinishesWhatAKillDeferred`,
`TestLandWillNotTakeWorkNoBeadRecordAccountsFor` and the one bead-recording arm
of `TestLandGateAsksTheTipADetachedTreesWorkIsOn`. No assertion changed.
