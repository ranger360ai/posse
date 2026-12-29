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
word, command named or not" without reding those. It can. This fragment is
the measurement; the edit is **not landed here** (last section).

## The candidate

```go
func rvdPromisesBare(para string) bool {
	if !rvdBarePromise.MatchString(rvdShaPromise.ReplaceAllString(para, "`X")) {
		return false
	}
	if rvdAny(para, rvdVersionCommand) {
		return true   // named the command: a promise about this render, full stop
	}
	return rvdAny(para, rvdDownloadAttribution) // command unnamed: a promise anyway
}                                              // when the render is attributed
                                               // to a download route
```

## MEASURED: it costs the shipped pages nothing

2026-12-29, over the tracked bytes at 39b4c54d — `README.md`, `INSTALL.md`,
`www/index.html`, the three `rvdSurfaces`. Deterministic over those bytes: no
clock, no box, no build. Every paragraph carrying a bare version token, and
whether each is a promise today and under the candidate:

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

**The arm that catches it is arm 1, not arm 3**, for eight of the twelve: a
paragraph attributing the bare render to a download route names no
`go install` and no `@latest`, so it reds on "without naming the route that
produces it" before arm 3 is reached. Arm 3 catches the other four — the
placements where the window carries the shipped route token. That is the
right division and not an accident: arm 1 is "you may not promise the bare
render without naming the route that produces it", and a download route is
by definition not that route; arm 3 is for a paragraph that names the right
route and then contradicts it, which is what INSTALL's historical Verify did.
Eight of the twelve therefore do not involve arm 3 at all.

## The word list this needs, which is the sequencing

The candidate reads `rvdDownloadAttribution` — `rvdDownloadRoute` plus
`release install` — and **not** `rvdDownloadRoute`. MEASURED over the same
twelve placements with the narrower list: 4 of 12 still pass, and they are the
first row of the table above — ranger-base-orzjg's claim in the words the bead
leads with, on both pages, in both positions. "A release install prints
`0.6.0`" names brew, tarball and download not at all.

`rvdDownloadAttribution` is ranger-base-khqkj's, added for arm 3, and its head
comment gives one reason the two lists are separate (arm 2 is satisfied BY
those words, so the arms must move independently). The candidate gives it a
third reader — what makes a paragraph a promise at all — so a word added to it
now widens three things, and the comment wants a third clause saying so.

## The residual, which the widening does not avoid

Two plausible reflows of lines the pages carry today become false promises
under the candidate, and each would red on arm 1 with a message that is wrong
about what the paragraph claims. Neither exists today; both are one editor's
reflow away. MEASURED, same date and bytes:

- INSTALL §2's `brew info` prose is clean **only** because the fence naming
  `brew info` is a separate paragraph. Fold the command into the sentence —
  "`brew info …/posse | head -1` must name this page's version — `0.6.0`" —
  and it is a promise.
- README's *Released:* line is clean because it names no download word.
  "`v0.6.0` (2026-12-28), downloadable from the releases page" is a promise.

Both fire on `brew`/`download`, present in either word list, so neither is
the cost of `release install`. The fix for each is a reflow, and the arm-1
message should name that.

**The alternative measured and not taken**: additionally requiring a print
verb (`prints`, `outputs`, `reports`) when the command is unnamed pardons both
residuals and keeps all twelve reds — every escape spelling says "prints". It
was rejected for buying a narrower false-positive surface with a new
false-negative one ("The brew binary is `0.6.0`." names no verb), which is the
failure this chain is already three beads long over: ranger-base-m3a,
ranger-base-orzjg and ranger-base-khqkj were each a pin green over the page it
said it held. A doc pin's false red is loud, immediate and cheap; its false
green is none of those. Over-inclusive is the correct side here.

## Not landed here

The one-function edit above is not in this commit. It cannot be written on
`main`: it reads `rvdDownloadAttribution` and asserts its controls by arm
name, and both are ranger-base-khqkj's, in flight and uncommitted in another
seat's worktree, in the same file and the same hunks. Writing it here would
mean either a second definition of that list (a guaranteed compile conflict at
the merge) or retyping another persona's uncommitted work under this bead's
id. ranger-base-khqkj also already carries the two control rows named for
these shapes — "…, over a page arm 2 already reds" — which red on arm 2 and
measure nothing about the shape they are named for; retiring those names is
part of the edit, and they are not in this tree either.

ranger-base-wyoz5 depends on ranger-base-khqkj, so it leaves `bd ready` until
that lands and returns with this measurement already in the tree. What remains
is the predicate above plus two controls: each escape spelling appended to a
page that PASSES, asserting `rvdArmRouteUnnamed`.
