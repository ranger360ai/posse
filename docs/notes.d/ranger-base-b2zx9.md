# ranger-base-b2zx9 — a §3a skip's comment is also its dedupe key

ADR 0006 §3a (landed under ranger-base-3yitq) lets verify-after skip a close
that shipped only prose. A skip files no bead, so its record is a comment on
the close — `verify skipped: prose-only (<n> commits; ADR 0006 §3a)` — and
that is deliberately the only record there is.

Nothing read that comment back. The dedupe that protects a FILING is
`verifyAlreadyFiled`: the harness's own `already` map, then a `bd dep list
--direction=up` for a dependent carrying the verify label. A skipped close has
no such dependent and never will, so that check answers "not filed" for it on
every pass, forever.

## Why a skipped close gets re-read at all

The watermark advances only while every EARLIER candidate was handled
(verifyafter.go, the `high, stuck` loop). So one unhandled close freezes it,
and every close that sorts after that one is re-read next pass. Both ways a
close stays unhandled are ordinary:

- a trailing partial batch, HELD until `verify_batch_age` (default 24h). This
  instance runs `verify_batch: 4`, so a batch of 1-3 is held routinely.
- `vaFailed` — a bd read or write this pass could not make.

Re-read, re-skipped, re-commented. At the ranger loop's `--watch 5m` against a
24h hold that is up to ~288 identical comments on one closed bead. §3a's whole
argument for the comment is that it IS the record; a record written 288 times
is not one.

Not a suppressor: it over-records, it never hides a close. Latent until the
operator sets `verify_skip: prose`, which is why it was filed as debt.

## The fix

Before writing, a skip reads the close's comments and writes nothing if one
already opens with `verify skipped: `.

**The key is the PREFIX, not the comment.** The reason is recomputed from the
repo on every pass, so a commit landing on the trail between two passes
rewrites it (`prose-only (1 commit…)` → `(2 commits…)`) and a key carrying the
reason would read a re-seen close as a fresh one. Same reasoning as
`closedDirtyPrefix`, including the scan being of the TEXT and not the author:
nothing here has ever read `BdComment.Author` back from real bd.

**A read that could not run decides nothing.** The close stays `vaFailed` —
PENDING — exactly as a write that did not land leaves it. Both guesses are
defects: writing anyway is the duplicate this closes, and assuming the record
is there skips a close silently, which §3a forbids. That is also this loop's
existing posture: every bd failure in it is `vaFailed`.

This differs from `commentClosedDirty`, which comments anyway on a failed
read. That site has no third option; this one does, because the watermark
remembers a pending close and will retry it next pass.

**The stdout line still prints**, with ` (recorded on an earlier pass)`
appended. A candidate this pass saw and decided belongs in this pass's report
— the held batch's `~` line already repeats the same way — and the clause is
what lets a reader of a `--watch` log tell pass 288 from pass 1.

## Cost

One `bd comments <id>` per close that actually SKIPS, per pass, inside the
launcher lock. Nothing is added to a close that files: the read sits inside
`if skip`, after `verifySkipReason` has already spent `gitProseTrailFor` and an
uncapped `gitBranchRecordsFor` on that close.

It is a check-then-act pair with the write, and only a dedupe because
`VerifyAfter` holds the launcher lock around both — the same standing that
`verifyAlreadyFiled`'s own comment claims for its pair.

The prose at the watermark block said re-seeing "costs no bd call it did not
already make". §3a made that false. It now says no bd WRITE, and names the
reads.

## Witnesses (arm 3, internal/posse)

- `TestVerifyAfterSkipDoesNotRecommentWhileAnEarlierCloseIsHeld` — the defect.
  Two closes, `verify_batch: 2`: a-1 ships code and is held as a partial
  batch, a-2 ships a notes fragment and skips. Pass 1 writes one record, pass
  2 writes none, and the watermark is asserted frozen so the re-read window is
  real and not assumed. Pass 3 lands a second commit naming a-2 so the reason
  moves to `(2 commits…)` and writes none either — that pass is what pins the
  key to the prefix.
- `TestVerifyAfterSkipHoldsTheWatermarkWhenItsDedupeReadFails` — the read's
  own failure arm, via the fake's `fake-comments-read-fail`: no comment
  written, "stays pending" on stderr, watermark frozen, and the thaw on the
  pass where the read works.

MEASURED 2026-12-27, this box, mutation-checked:

| mutation | result |
|---|---|
| `if false && verifySkipRecorded(cs)` | pass 2 red: a second comment, and no `(recorded on an earlier pass)` |
| the read error swallowed (`_ = cerr`, fall through) | read-fail test red: a record written over a read that could not rule out an earlier one |
| key is the whole comment text with THIS pass's reason | pass 3 red: a comment after the reason moved |

A fourth mutation — key is the whole text but matched against pass 1's literal
reason — stayed green, and correctly: the stored comment still reads
`(1 commit…)` in that fixture, so the key matches. That is why the live
mutation has to thread the CURRENT pass's reason through.

ADR 0006 §3a is amended with the dedupe, the prefix-only key and the
read-failure rule.
