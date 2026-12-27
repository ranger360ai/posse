# ranger-base-t3fgx — a refusal that named a remedy it does not honour

The push credential gate (`RunGatesPushScan`, internal/posse/pushcredential.go,
ranger-base-i4c9y) refuses a range it could not READ as well as a range that
carries a hit. The unread-range refusal printed:

```
  An unread range is not a clean one (ranger-base-i4c9y). Read `git log -p <range>`
  yourself, then push with POSSE_PUSH_CREDENTIAL_READ=<bead-id> on the line.
```

The second half opens nothing. The err arm returns refused BEFORE the
override is consulted — deliberately, and the file header says why: a bead id
vouches for the lines this gate NAMED, and an unread range names none. So the
human who does exactly what the refusal says is refused a second time,
identically, and the next thing they type is `git push --no-verify`, which
skips the whole gate. ADR 0068's lesson read backwards: a refusal naming a
remedy it does not honour costs what a refusal naming none does.

READ FROM THE CODE 2026-12-26 (ranger-base-1zvn0's implementation), and the
behaviour was already pinned that way by arm 13 of pushcredential_qa_test.go,
which asserts the refusal under a valid bead id.

## What shipped

The bead offered two fixes: (a) drop the override half and name what does
pass an unread range, or (b) move the err branch after the id check so the
override DOES pass one. (a) shipped. (b) widens what a bead id can vouch for
— from "I read these lines" to "I read a range this gate could not" — which
is a different claim and would need its own reading; the behaviour is the
right one and the sentence was the defect.

- internal/posse/pushcredential.go: the unread-range refusal now lists the
  hits the readable ranges DID carry, says that the override does NOT lift
  this arm and why, names the two routes that do make a range readable
  (rewrite a merge of more than two parents as two-parent merges; fetch the
  objects git could not read), prints the range, and says what to do when the
  error is neither of those — a log this gate cannot parse, which nothing
  typed to git fixes. The file header's two claims about the remedy were
  corrected with it.
- internal/posse/pushcredential_qa_test.go: arm 13 now pins the offer phrase
  on BOTH refusals — present on the hit refusal, where a bead id does pass,
  and absent from the unread-range one, where it does not. `pushScanOverrideOffer`
  spells it once. A pin on the absence alone would pass over a gate that had
  stopped offering the override anywhere.

As a reader sees it now (MEASURED 2026-12-27, arm 13's own octopus fixture;
RE-MEASURED 2026-12-27 on the merged tree under ranger-base-3ldgh, which is
where the range's tail comes from — ranger-base-fejz6 landed between this
work and its landing and replaced `--not --remotes=<name>` with one `^<sha>`
per advertised commit, stood in for by `pushHeldNote`):

```
refused by posse gate: git push — the commits refs/heads/topic would carry could not be read: 997f6a19 is a merge of 3 parents, and no diff git writes reads what an octopus merge adds
  The ranges this DID read carry 1 credential-shaped line:
  refs/heads/main carries an assigned secret at conf/app.env:1, added in commit 04bd8359
    read it: git show 04bd8359... -- 'conf/app.env'
  An unread range is not a clean one (ranger-base-i4c9y), and POSSE_PUSH_CREDENTIAL_READ does NOT lift this one: a bead id vouches for the lines this gate named, and an unread range names none.
  What passes it is a range git can read — rewrite a merge of more than two parents as two-parent merges, or fetch the objects git could not read — and then the same push. The range is `997f6a19... --not <the 1 commits the destination advertises>`.
  If the error above is neither of those, this gate met a log it cannot parse: nothing you type to git fixes that, so file it and push the refs it can read on their own.
```

## The pin fails against the old sentence

MUTATION 2026-12-27, three mutants, each red for its own reason and the tree
green between them:

| mutant | what arm 13 said |
|---|---|
| the old sentence verbatim | offers the override on the unread-range refusal, and does not say `does NOT lift`, `two-parent merges` or `fetch the objects git could not read` — four errors |
| the override half dropped, no route named | the three missing-route errors, and no offer error |
| the offer dropped from the HIT refusal too | a hit refusal does not offer the override |

The second mutant is the one worth keeping: dropping the half that lies is
not the fix on its own, because a refusal with no route at all is the same
`--no-verify` the first mutant buys.

## Residual

The gate still refuses an unread range, and (b) is unargued rather than
refused — a human who has read an octopus merge's content by hand has no way
to say so to this gate. Nobody has made an octopus merge on a seat branch
(credentialland.go), so the route is unexercised and was not widened on a
guess.
