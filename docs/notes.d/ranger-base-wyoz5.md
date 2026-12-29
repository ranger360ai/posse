# What makes a paragraph a promise: the release-render pin's gate (ranger-base-wyoz5)

`internal/treepins/releaseversiondoc_qa_test.go` judges the reader pages on
what `posse version` prints per route. Every arm it has runs behind one gate,
`rvdPromisesBare`, and that gate asks for the literal `posse version` (or
`posse-go version`) in the paragraph. A paragraph that states the defect's own
false claim without naming the command is not a promise, so no arm looks at
it — and ranger-base-orzjg's exact claim, the bare render attributed to a
downloaded release, can return to either page under a pin that stays green.

The gate is right about the two bare version tokens the pages already carry
for other reasons: `brew info`'s expected output in INSTALL §2 and README's
`## Status` *Released:* line promise nothing about this render. The question
is whether it can be widened to "a bare render token beside a download-route
word, command named or not" without reding those. It can, and it is: the gate
now reads either clause, and the twelve placements below are controls.

## The widening

```go
func rvdPromisesBare(para string) bool {
	if !rvdBarePromise.MatchString(rvdShaPromise.ReplaceAllString(para, "`X")) {
		return false
	}
	return rvdAny(para, rvdVersionCommand) || rvdAny(para, rvdDownloadAttribution)
}
```

Naming the command was the only clause. The second is: a bare token
attributed to a download route is a promise about this render whether or not
it names the command, because there is nothing else a reader could take it to
be about.

## MEASURED: it costs the shipped pages nothing

2026-12-29, over the tracked bytes at 39b4c54d — `README.md`, `INSTALL.md`,
`www/index.html`, the three `rvdSurfaces`. Deterministic over those bytes: no
clock, no box, no build. Every paragraph carrying a bare version token, and
whether each is a promise under the old gate and under the widening:

| page · para | today | widened | why |
|---|---|---|---|
| README `## Status` *Released:* | no | **no** | names no download word at all |
| README `go install` Verify | yes | yes | names the command |
| INSTALL §2 `brew info` output | no | **no** | the fence naming `brew info` is a *separate* paragraph |
| INSTALL §3 `@latest` prose | no | no | carries `+<sha>` only |
| INSTALL §3 `go install` Verify | yes | yes | names the command |

**Zero new promise sites.** Both pages still pass, so the widening is free
where it has to be free.

## MEASURED: it closes the escape

The three spellings of ranger-base-orzjg's claim without the command, each
appended to a page that otherwise PASSES — at the end of the page, and
inserted straight after that page's shipped Verify so arm 1's two-paragraph
window carries the route token. Twelve placements:

| spelling | today | widened |
|---|---|---|
| "A release install prints `0.6.0`, with no sha." | PASSES ×4 | **RED ×4** |
| "`brew install …/posse` gives a binary that prints `0.6.0`." | PASSES ×4 | **RED ×4** |
| "The downloaded tarball's binary prints `0.6.0`." | PASSES ×4 | **RED ×4** |

**The arm that catches it is arm 1, not arm 3**, for nine of the twelve: a
paragraph attributing the bare render to a download route names no
`go install` and no `@latest`, so it reds on "without naming the route that
produces it" before arm 3 is reached. Arm 3 catches the other three — the
escapes inserted after README's Verify, which names `go install` in its own
paragraph, so arm 1's window passes. (INSTALL's Verify does not: its
`@latest` sits in the paragraph *above*, which stops being adjacent once a
paragraph is inserted between them, so that placement is arm 1 as well.)

That division is right and not an accident: arm 1 is "you may not promise the
bare render without naming the route that produces it", and a download route
is by construction not that route; arm 3 is for a paragraph that names the
right route and then contradicts it, which is what INSTALL's historical Verify
did. Nine of the twelve therefore do not involve arm 3 at all.

## The word list this needs

The widening reads `rvdDownloadAttribution` — `rvdDownloadRoute` plus
`release install` — and **not** `rvdDownloadRoute`. MEASURED over the same
twelve placements with the narrower list: 4 of 12 still passed, and they are the
first row of the table above — ranger-base-orzjg's claim in the words the bead
leads with, on both pages, in both positions. "A release install prints
`0.6.0`" names brew, tarball and download not at all.

`rvdDownloadAttribution` is ranger-base-khqkj's, added for arm 3, and its head
comment gave one reason the two lists are separate (arm 2 is satisfied BY
those words, so the arms must move independently). The widening gives it a
third reader — what makes a paragraph a promise at all — so a word added to it
now widens three things, and the comment carries a third clause saying so.

## The residual, which the widening does not avoid

Two plausible reflows of lines the pages carry today become false promises
under the widening, and each reds on arm 1. Neither exists today; both are one
editor's reflow away. MEASURED, same date and bytes:

- INSTALL §2's `brew info` prose is clean **only** because the fence naming
  `brew info` is a separate paragraph. Fold the command into the sentence —
  "`brew info …/posse | head -1` must name this page's version — `0.6.0`" —
  and it is a promise.
- README's *Released:* line is clean because it names no download word.
  "`v0.6.0` (2026-12-28), downloadable from the releases page" is a promise.

Both fire on `brew`/`download`, present in either word list, so neither is
the cost of `release install`. The fix for each is a reflow, and **arm 1's
message now says so**: it offers the reflow as the remedy when the token is
not a claim about what a binary prints, and it no longer calls the thing it
rejects a "`posse version` render", which under the second clause it may not
be.

**The alternative measured and not taken**: additionally requiring a print
verb (`prints`, `outputs`, `reports`) when the command is unnamed pardons both
residuals and keeps all twelve reds — every escape spelling says "prints". It
was rejected for buying a narrower false-positive surface with a new
false-negative one ("The brew binary is `0.6.0`." names no verb), which is the
failure this chain is already three beads long over: ranger-base-m3a,
ranger-base-orzjg and ranger-base-khqkj were each a pin green over the page it
said it held. A doc pin's false red is loud, immediate and cheap; its false
green is none of those. Over-inclusive is the correct side here.

## The controls, and what they grade

`TestReleaseVersionDocPinRejectsTheClaimSpelledWithoutTheCommand` is the
twelve placements above, run as controls: each escape appended to a page **as
it ships**, with the base page asserted to PASS first, so a red can only be
the appended paragraph. Two mutants, both MEASURED 2026-12-29:

| mutant | rows that red |
|---|---|
| the pre-wyoz5 gate (`rvdVersionCommand` alone) | **all 12**, plus 2 in the historical table |
| `rvdDownloadRoute` in place of `rvdDownloadAttribution` | **4** — every one of them the "a release install prints it" spelling, on both pages, in both positions |

The second is why that word list is named in `rvdPromisesBare`'s comment: the
controls do not merely pass, they fail in exactly the shape the measurement
predicted, which is the difference between a control and a decoration.

`rvdInsertAfterVerify` fails rather than returning the page unchanged. A
placement helper that silently inserts nowhere would make the second placement
a copy of the first and both would pass for the wrong reason — the class
ranger-base-khqkj found in this very file.

## What this landing also carries

ranger-base-khqkj closed with its commit cut from `9a52b5bb` while `main` had
moved to `39b4c54d`, so the launcher could not fast-forward it and no
merge-back bead was filed. By the time this bead was redispatched, that work
had been landed on `main` as a rebased copy (`801c072a`), so this branch is
simply rebased onto it — but the first attempt here merged the pre-rebase
commit, and that merge was dropped once `main` was re-read. The lesson is the
cheap one: re-read `main` before building on a blocker that "closed", because
a closed bead and a landed commit are not the same event.
