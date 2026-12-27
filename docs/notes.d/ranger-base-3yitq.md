# verify_skip: prose, as built (ranger-base-3yitq)

ADR 0006 §3a, designed under ranger-base-8ne4i and answered A by the operator
on 2026-12-26 (ranger-base-a5u24: "A, then"). The rule, the price and the
rejected widenings are all in the ADR and in `scripts/verify-skip-census.py`;
this fragment is only the three decisions the build had to make that §3a does
not settle, and the two readings taken while making them.

## Where the predicate runs, which is not where the bead said

The implementation bead said "inside `verifyAfterRepo`'s candidate loop, after
the ci-red and rejection exemptions". It is in the CLASSIFICATION loop
instead — the `for i, is := range cands` below it — and the same bead's own
next clause is why: "mark the close `vaFailed` so the watermark holds", and
`vaFailed` exists only there. Two more reasons, each of which the candidate
loop gets wrong:

- The candidate loop runs BEFORE the `!seeded` early return. A skip there
  would comment `verify skipped:` on every prose close in a repo's whole
  closed history the first time the harness ever saw that repo, which is the
  flood the seeding exists to prevent, wearing a different verb.
- It runs before `verifyAlreadyFiled`. A close that already HAS its verify
  bead — filed last pass, filed by its own closer, or left as an orphan by a
  timed-out create (ranger-base-muoo) — would be told "no verify bead" while
  its verify bead sat in the queue.

It also runs BEFORE the chain walk and the depth bound, which §3a does settle:
"a later-round close that shipped only prose skips like any other". So a
prose-only close at `verify_chain_max` is skipped rather than escalated —
there is nothing for an operator to decide about a notes fragment — and the
walk's `bd dep list` reads are not spent on a close that needs no rounds
counted.

## Two git execs for the trail, not one

`gitProseTrailFor` reads the trail twice: once `--format=%s` for subjects
(condition 2), once `--format=%x1e%h --name-only --diff-merges=first-parent`
for paths (condition 3).

One call would be cheaper and is wrong. A single `--format=%x1e%h %s
--name-only` carries the commit SUBJECT inside the record stream, and the
subject is attacker-shaped here in the one way that matters: the author of
the commit is the persona whose own close is being decided. A record
separator written into a subject splits that commit's record and drops its
first path out of the reading — which is the same suppression `verifyOneLine`
exists to prevent one field earlier, and the paths pass is exactly where a
suppression buys a skip. With `%h` alone the record stream is a hex sha and
cannot hold a separator; the subjects pass is read by line and needs no
separator at all.

MEASURED 2026-12-26 on this box, by mutation: deleting
`--diff-merges=first-parent` reds the merge row of
`TestVerifySkipReasonAppliesTheFourConditionsInOrder` and nothing else. Under
a plain `--name-only` a merge prints no paths, so a merge of a branch full of
code reads as touching nothing and skips. That flag is load-bearing, not
decoration.

## The boundary on "its own commit", and the alphabet it is asked of

Condition 2 is a subject that BEGINS with the close's id. A bare `HasPrefix`
lets `a-12:` answer for `a-1`, so `verifySubjectOwns` requires the character
after the id not to be an id character — and asks `beadIDRe` for that
alphabet rather than retyping it.

It asks with a letter in front (`beadIDRe.MatchString("a" + rest[:1])`), and
the first draft did not. `beadIDRe` is `^[A-Za-z0-9][A-Za-z0-9._-]*$`: its
FIRST character class is the narrow one and its continuation class is the one
this needs. Matching the bare character read `-`, `.` and `_` as boundaries,
so `a-1-b:`, `a-1.2:` and `a-1_b:` — all of them bead ids — were read as
owning `a-1`. Three rows of `TestVerifySubjectOwnsNeedsTheWholeID` caught it
before it landed; the rows stay, because the derivation is the thing that can
rot and the spelling of the ask is what makes it right.

## Rendering: one divergence from §3a's template, deliberately

§3a writes the skip's record as `verify skipped: prose-only (<n> commits; ADR
0006 §3a)`. The code renders the count through `plural()`, so one commit
reads `(1 commit; …)`. `<n> commits` in an ADR is template notation for a
count, and an English rendering of a count is not a departure from it. The
file's own third spelling (`%d commit(s)`, used by the ci-red and rejection
lines) was the alternative and was not taken: it reads worse at the one place
a persona meets this text, which is a comment on their own close.

## What this does NOT address

No path rule stops a drifting verify chain, and this one does not either. The
three lineages that motivated ranger-base-8ne4i changed non-test code at
every round or ran through test-only closes; `verify_chain_max` is still the
whole of that control. §3a buys about 1% of verify slots and one line per
section saying which rule fired, and the second half is worth more than the
first.
