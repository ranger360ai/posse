# ranger-base-ydtaz — the landing gates read which paths a branch touches and never a line of what it says

A seat commit carrying a credential literal fast-forwarded onto this repo's
main with every landing gate green (the incident, ranger-base-w8f5j). This is
what shipped, and why it did not ship where the bead said to put it.

MEASURED 2026-12-26, this box (Linux 7.2.15, go 1.27.3, git 2.56.0), from this
bead's worktree.

## Where it went, and the measurement that moved it

The bead prescribed `scripts/posse-land-check` — ADR 0087's pre-landing check,
which blocks, runs inside the fleet lock, and executes nothing the branch
wrote. Every one of those properties is right. The placement is not, and one
reading says why:

```
$ git log -1 --format='author=%ai committer=%ci' 869413b5
author=2026-12-12 23:11:47 -0500 committer=2026-12-12 23:11:47 -0500
```

Identical times: nothing rewrote that commit, so it landed through the
**unreplayed fast-forward arm**. ADR 0087 D2 runs the land check on the replay
arm alone, and its "check the first fast-forward arm too" Alternative says why
it cannot be extended there cheaply. So a scan inside that script is a scan the
incident's own commit would have walked past.

```
$ git log -300 --format='%ai|%ci' main | awk -F'|' '{ $1==$2 ? ff++ : rp++ } END {...}'
ff(unreplayed)=50 replayed=250
```

17% of landings, by construction, on the arm that script never sees. Three
further costs of that placement, each avoidable at the launcher:

- the script is handed a cwd and no arguments, so it cannot name the base to
  diff against — only `branch.<b>.posseBase`, a launcher record, can, and only
  on the arm where HEAD is a branch at all (ADR 0087 D4 runs the same script
  over the base, detached);
- a credential red would ride ADR 0087 D3's ratchet, so a pre-existing literal
  on main would make the BUILD arm land unjudged for everyone;
- the shape table would have to be written a second time, in shell.

## What runs, which is nothing new

`memoryCredShapes` and `firstCredShapeInDiff` (internal/posse/memoryland.go) —
the table and the unified-diff reader ADR 0029's memory landing has used since
ranger-base-vd1bo, including its `++ `-renders-as-`+++ ` boundary fix
(ranger-base-txd57) and `memoryDiff`'s hardened argv, whose own header prices
seven git settings that each empty a diff scan while the commit still reports
success. Persona memory and a work branch are the same question asked of two
diffs.

The gate is `credentialOnBranch` (internal/posse/credentialland.go), called in
`MergeSessionWork` beside `constitutionOnBranch` — above the arm split, so it
reads the branch before anything replays it, and below it every fast-forward of
the base in this tree (`grep -rn '"merge", "--ff-only"'` names two call sites,
both in that function, both under this gate).

## Added lines, and the two corpora that settle it

| corpus | what the table matches |
|---|---|
| this tree, every tracked line read as added | **107 lines in 30 files** |
| the added lines of main's last 600 commits | **3** (da79a784, 64346298, a9fe894f) |

Nearly every tree hit is a test fixture whose SUBJECT is a credential shape, so
a whole-tree scan refuses every landing forever. All three commit hits are
planted fixtures too — `"PRIVATE-KEY-WRITTEN-AFTER-LAUNCH"` and friends.

## The one rule shape the bead asked for and the table does not carry

The bead's rule list asks for assignments to `*PASSWORD`, `*SECRET`, `*TOKEN`
and `*KEY`. The table's assigned-secret shape carries the first three and
`api[_-]?key`, and `SECRET_KEY`/`CLIENT_SECRET` arrive through `secret` — a
bare `key` is the only part of the ask that is missing. It stays missing, and
the reason is a reading rather than a preference. The same 600 commits, with
`|key|passphrase` added to that alternation:

| table | refused of main's last 600 |
|---|---|
| as shipped | **3**, all planted test fixtures |
| with a bare `key` | **6** |

The three it adds are `wallcheck.go:94`, `wallcheck.go:184` and
`landedhealth.go:83` — two prose comments and a git config key name
(`landedQuietKey = "posse.landedCheckQuiet"`). Double the refusals, in product
code, for no additional true positive on this corpus. Widening it would also
be a change to the MEMORY landing's table, which is a different blast radius
from this bead's.

## And those three are why there is no allow list

One refused landing per 200 commits is a diff for the operator to read.
`scripts/silent-reverts.allow`'s header already argued the general case: a path
glob is a standing statement about every future commit that touches that path,
which nobody can make, and what it would excuse unread is this gate's whole
subject. So the remedy is `constitutionLandRefusal`'s, the proven one in the
same function — refuse, name the shape and the line, and hand the operator the
`log -p` that reads it and the `merge --ff-only` that lands it once they have.
A human has then looked at every credential-shaped line that reaches main,
which is what the incident asked for.

The refusal names the shape's description, the file and the new line number and
**never the bytes**: `o.Reason` is embedded verbatim in a merge-back bead by
`noteMergeBlocked` and reprinted by every pass until the branch moves. That is
also why it carries no length and no digest of the value, which the bead asked
for — every further field is a derivative of the suspected bytes travelling the
same route, to save a reader one `log -p`.

## What it costs

31ms over a five-commit range, warm. Main's last 40 landings add a median of
174 lines each (min 2, p90 834, max 1186). ADR 0087's check is 13-16s on the
replay arm alone, so this is not a cost the landing path can feel.

## What is pinned

`internal/posse/credentialland_qa_test.go` (arm 2, beside the rest of the
merge-gate family), eight arms: the fast-forward arm, the replay arm with
`o.Rebased` false (the gate is ABOVE the split), the value never reaching
`o.Reason` over six shape classes, a shape already on the base still landing,
an added line that renders as a diff header, ordinary work and prose carrying
the WORDS still landing, an unread diff refusing, and this change's own sources
tripping nothing — read one named file at a time, so the pin stays out of the
tree-wide class.

Every plant is composed from pieces at run time and matches nothing where it is
written; the last arm asserts both halves. A test for a credential scanner
whose fixtures are spelled out in its source is a file nobody can edit again:
the gate reads added lines, so the next commit touching it adds its own
positives and is refused by the scanner it is testing.

Positive control, with the gate's call site neutralised: all six shape classes
land (`Merged:true`), and the replay arm's fixture comes back `Rebased:true` —
the two things this gate exists to stop.

Two rows were added to `mergeBlockedCases` for the two new refusal sentences,
which `mergereasonfloor_qa_test.go` requires and which found a real collision:
the constitution gate's `arm` was `"so whether"`, a substring of the first
draft of the unread-diff sentence.

## Not closed here

- ranger-base-i4c9y

## Closed later

- ranger-base-b2hcd: this gate read the NET diff of `base...tip`, so a line a
  later commit removed landed in the commit that added it. It reads every
  commit now; see that fragment.
