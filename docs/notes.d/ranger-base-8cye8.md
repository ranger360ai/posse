# ranger-base-8cye8 — the landing's replay does not commit as the operator

The second half of ranger-base-n4wt8's ruling (the operator's, 2026-12-16,
option (a)), which is about the COMMITTER: a crew commit must not carry the
operator's identity unless the operator wrote the change.

n4wt8 put four variables on the seat, and the seat half works. What it could
not reach is the landing: a branch whose base has moved is REPLAYED onto it,
and the replay is a git child of the launcher's own process, whose git
identity is the operator's global config. So the commit a reader finds on main
said the persona authored it and the operator committed it.

MEASURED 2026-12-26, on the first seat commit made after the n4wt8 install
(posse 4ef08fab), by the bead's filer:

```
author    = <persona> (posse)   author-date 15:01:17
committer = <the operator>      commit-date 15:02:37
```

The seat's own commit, 80 seconds earlier, carried the persona for both — and
a sibling landing of the same seat era that took the fast-forward arm and no
replay reads `<persona> (posse)` for both fields on main. So the defect was
confined to the replay, which is also the common arm: ADR 0051 puts the rebase
share of landings at 36%.

## What runs

`launcherCommitterVars` (internal/posse/seatidentity.go) renders two
variables — `GIT_COMMITTER_NAME = "posse (launcher)"`,
`GIT_COMMITTER_EMAIL = "posse+launcher@posse.invalid"` — and `gitAsLauncher`
(worktree.go) is `git` with them put over the child's environment. Two call
sites, both the landing's replay: the `git rebase` in `MergeSessionWork`, and
the `git rebase --continue` in `continuePastGeneratedIndex` that writes a
replayed commit whose generated-file conflict the landing resolved for itself.

`gitCaptureAs` is the one new seam under `git()`: gitCapture with variables
posse supplies, applied through `gitSuppliedEnv`, which calls `protocolEnv`
first so ADR 0077 D3's gates-free PATH is still what the child runs with —
internal/treepins' protocolchildpath census derives its binders rather than
listing them, and an `.Env` assignment reaching none of them reds there.

## The three choices, and why

**Posse's own name, not each original's committer.** The bead offered both and
asked for the simpler. Preserving every commit's own committer needs a replay
that is per-commit: `git rebase` replays N commits in ONE child with ONE
environment, so the alternative is an `--exec` that amends each commit, or a
hand-rolled cherry-pick loop — a second replay implementation beside the one
dispatch.go documents for personas, written to assert something that is not
even true. The launcher did write these commit objects: it chose the base and
it resolved what was resolved.

**The environment, not `-c user.email`.** The environment outranks every git
config scope (n4wt8's measurement, re-taken by
`TestQASeatIdentityOutranksEveryGitConfigScope`), so a `-c` render is defeated
by any `GIT_COMMITTER_*` the launching process happens to carry — which is a
live case here, since a persona may run `posse worktrees --land` from its own
seat and that seat's environment carries n4wt8's render. MEASURED 2026-12-27,
git 2.56.0, from such a seat: a `git rebase` with nothing supplied wrote that
SEAT's `<persona> (posse)` as committer, inherited straight through the child.
So the unset case is not "the operator" but "whoever ran the landing", and
only a variable posse sets over it answers for both.

**The committer pair alone.** MEASURED 2026-12-27, git 2.56.0: setting all
four variables on a `git rebase` child and setting the committer pair alone
produce byte-identical commits — same shas — because rebase re-supplies
`GIT_AUTHOR_*` per replayed commit from the original it is replaying. So the
author half is inert on this path, and rendering it would be two variables
that look like they are doing something, on the one field the landing's own
pairing is keyed on (`replayKey`, worktree.go).

## The address no persona can render

`posse+launcher` carries a `+`: legal in an e-mail local part, refused by
`seatIdentityPersona`, so no PID name renders this address — including a
persona actually called `launcher` or `posse`. Both identities share
`seatIdentityDomain` because they share the reason for it (RFC 2606:
unregistrable, undeliverable). The disjointness is held by a pin rather than
trusted to the spelling, in both directions — a widened persona pattern, or a
launcher address respelled without the `+`, would otherwise put a persona and
the launcher at one address with nothing saying so.

## Pinned, and mutation-checked

- `TestQATheLandingReplayCommitsAsTheLauncher` (arm 3) is the bead's own ask:
  a seat commit, a base that moves, a real `MergeSessionWork` replay, and
  `%an/%ae/%cn/%ce` read off the commit that lands. Its control is the same
  commit read BEFORE the replay, which must carry the persona for both fields
  — without it a green run is payable by a fixture whose seat identity never
  took. It also asserts the author SURVIVED, which is n4wt8's half and the one
  `git log`'s default one-liner prints.
- `TestTwoFragmentBranchesLandBackToBack` (arm 2) gains the committer
  assertion for the `--continue` site, because its indexed case is the only
  fixture in the tree that reaches that call.

MEASURED 2026-12-27: dropping `gitAsLauncher` at the rebase reds the arm-3 pin
(`committer is "<persona> (posse)"`, the seat that ran the landing) and BOTH
cases of the arm-2 test; dropping it at `--continue` alone reds the arm-2
indexed case and nothing else.

## Residuals, stated

Residuals 1 and 2 are CLOSED by ranger-base-am87g (2026-12-27): posse's own
three commits moved to two new doors, and the census that reds a fourth
committing site added through plain `git` is
`internal/treepins/commitidentity_qa_test.go`. Its first run red 8cye8's own
`rebase --continue` when that door was reverted — the site this page said a
reader could see from the helper. docs/notes.d/ranger-base-am87g.md has the
ruling on the AUTHOR half, which this bead was not asked.

1. **A third call site added through plain `git` is not caught.** The two that
   exist are named in `gitAsLauncher`'s own comment, and a census that read
   this package's sources for a committing replay verb would be a member of
   the doored tree-wide class — worth writing when residual 2 moves, not for
   two call sites a reader can see from the helper.
2. **The commits posse writes ENTIRELY on its own behalf still carry the
   operator**, author and committer both: the landing commit that reproduces a
   generated index (`commitGeneratedIndex`), the memory landing at a kill
   (`LandPersonaMemory`), and the queue projection commit (`queuejsonl.go`).
   Each already says "Committed by posse" in its own body, so the identity is
   the one thing about them that disagrees with the message. Censused on this
   bead and filed as its own, because the AUTHOR of those is a question this
   bead was not asked: posse, or the persona whose work it is.
3. **Commits already on main keep the identity they were made with**, as
   n4wt8's residual 2 says. Nothing here rewrites history.
4. A seat that exports its own `GIT_COMMITTER_*` is unaffected — that is the
   seat's commit and the shims tier's standing property. This changes what the
   LAUNCHER does, which no seat can export over.
