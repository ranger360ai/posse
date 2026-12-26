# The ninth and tenth delegated `posse upgrade`: a refusal that stopped the chain, the fix for it, and the install that followed (ranger-base-fl9we)

One bead, two runs of the same verb at the same seat, four hours apart. The
first refused and the second installed, and the interesting part is the thing
that sat between them: a red that was reachable from the delegate's seat and
from nowhere else, put there by the install BEFORE it.

MEASURED 2026-12-26, this box (Linux 7.2.15, go 1.27.3, git 2.56.0).

| | attempt nine | attempt ten |
|---|---|---|
| target | `a16cad80` (then `origin/main`) | `894982b6` |
| range from the installed stamp | 7 commits | 14 commits |
| window | 20:04:27-20:26:34Z | 22:03:35-22:24:39Z |
| outcome | **REFUSED** — `make test` red, nothing written | **upgraded**, gate `unchanged`, no rollback |
| loadavg at launch | 7.01 | 1.10 |

## Attempt nine: the red, and the clause that actually fired

Arms 1 and 2 were green. Arm 3 (`-tags posse_arm3`) failed on exactly one
test, `TestQAASeatCannotRewriteTheOperatorsGlobalGitIdentity`, both subtests:

    gitglobalsnapshot_qa_test.go:104: the seat's author identity moved:
      before "<persona ident> 1798316688 -0500"
      after  "<persona ident> 1798316692 -0500"

The two quoted idents differ only in `git var`'s trailing timestamp, which is
what the arm's own `identStrip` exists to drop — so the clause the message
names is the clause that did NOT fire. Line 104 was one `if` with two, and the
second was a `Contains` on the fixture's own domain. The seat's environment
carries the four `GIT_AUTHOR_*`/`GIT_COMMITTER_*` variables; git resolves
identity from the environment ahead of every config scope; the probe's env was
built from `os.Environ()` with only `GIT_CONFIG_*` scrubbed. So the fixture's
`user.email` was unreachable from inside the test, and the arm read the seat's
identity whatever the snapshot row resolved to. Twenty minutes went into
chasing a clock before anybody read the `||`.

**The wall the test guards was intact throughout.** Every assertion before
line 104 ran and passed: all four `git config --global` probes refused at
`could not lock config file`, the operator's file was byte-unchanged, the
snapshot still read as that file, no `--global` write created a home config,
and both of the arm's CONTROL assertions held. A false red on a sound wall.

### Why it stopped the chain rather than costing one re-run

The variables are rendered into a seat's launch by
`internal/posse/seatidentity.go`, which was CREATED by `d7cbe23e` — the commit
the EIGHTH delegated upgrade installed, three hours earlier
(ranger-base-trpha). So the verdict turned on the **venue**: green where no
persona identity is in the environment, red in every seat launched by that
binary or later. `posse upgrade`'s gate is `make test` at the target run from
the delegate's seat, which made this the one red a delegated install could not
run away from — and re-running the verb could not have changed it. The eighth
install closed the door the ninth had to walk through.

That class is already named in this repo's standing orders: a test whose
answer depends on where it runs rather than on the tree, which `make
tmpdir-check` exists for. This is a second instance with a different
discriminator — the seat's own inlet rather than the box's temp root — and,
like that class, it was found from the one venue that is not the author's.
The fix (ranger-base-1na7y) sheds the identity env in `globalScopeFixture`
beside the `GIT_CONFIG*` and `XDG_CONFIG_HOME` it already shed.

## The pre-flight that attempt ten ran first, and what it bought

Before spending another twenty-two minutes, the failing arm was run FILTERED
at the new target, from the seat that had been red, in a throwaway detached
worktree:

    go test -count=1 -tags posse_arm3 \
      -run TestQAASeatCannotRewriteTheOperatorsGlobalGitIdentity ./internal/posse
    ok   9.075s

**9.1 seconds to learn what the previous attempt spent 1327 seconds and a
held suite slot to learn.** It takes no suite slot and it answers the one
question the chain's existing pre-flight never asked — not "did the verify
keys move" (ADR 0092 D4) or "did the bd gate move" (D5), both of which were
clean across both ranges, but *will the suite pass in the venue the verb is
about to run it from*. That used to be a formality. Since d7cbe23e it is a
live question, and it is now the first thing the delegate types.

## The behavioural verification, both halves, paired on one box

The bead asked for `ranger-base-b2hcd` — the credential land gate reading
every commit rather than the net diff — to be verified by BEHAVIOUR and not by
a green suite. Four arms, scratch repo, scratch `RHQ_HOME` (so the launcher
lock is not a live instance's), scratch `BEADS_DIR`, no persona, each driving
`posse worktrees --dir <scratch> --land`. The pre-fix column was taken before
attempt nine against the installed binary ITSELF rather than a copy, which is
why it survived the refusal; after the install the same four arms were run
against both `~/.local/bin/posse` and the `posse.prev` the verb kept, so the
table below is one paired reading on one box within the same hour.

| arm | shape | `d7cbe23e` | `894982b6` |
|---|---|---|---|
| addremove | c2 adds a credential-shaped line, c3 removes it, tip tree clean | **LANDED**, `log -S` names 2 commits on the base | **REFUSED** |
| remedy | pass 1 refused, then the refusal's own first remedy followed literally | pass 2 **LANDED**, value on the base again | pass 2 **REFUSED** |
| onbranch | the same line, still on the tip | refused | refused |
| clean | three commits, nothing any content gate objects to | landed | landed |

The two controls are what make the first two rows a reading rather than an
assertion. `onbranch` refused on BOTH binaries, so the pre-fix landing was
never a table that failed to match the shape — it was a gate reading the wrong
commits. `clean` landed on BOTH, so the fix did not buy its refusals by
refusing everything. And the mechanism is two numbers the harness prints before
each land: on the `addremove` arm the NET diff `base...tip` matches **0** added
lines while the per-commit log `base..tip` matches **1**, on both binaries —
the gate's input was there to be read all along.

The post-fix refusal is the content gate's own sentence and it does four things
the pre-fix one did not: it names the CARRYING commit rather than the branch,
it prescribes rotating the credential and rewriting the branch, it says in so
many words that a later deleting commit leaves the line in that commit, and its
read recipe is two-dot. The `remedy` arm is the whole point of that rewrite —
pre-fix, following the sentence's own first branch landed the line; post-fix,
the same sequence is refused a second time.

The harness is `b2hcd-repro.sh`, kept in this seat's scratchpad rather than
committed, for the reason trpha's was: it writes a credential-shaped fixture,
and a tracked copy would be a file every credential gate in this tree has to be
taught to except.

## The readings

Both runs unoverlapped and nearly provably so: every arm of both printed
`suite-lock: slot 1 of 2` with no waiting line, so 0s of queue and slot 1 free
at each arrival; across attempt nine slot 2 read FREE at 20:07-20:08Z and its
stamp did not move again until 20:31:30Z, and attempt ten launched with both
slots free at a one-minute load of 1.10, the quietest launch this chain has
had.

| phase | attempt ten | attempt nine | trpha | cm5ts |
|---|---|---|---|---|
| suite-slot queue, arm 1 | 0s | 0s | 0s | 0s |
| other slot held during the arms | no | no (stamp) | yes (proven) | unproven |
| `tree-check`'s treepins door | **36.1s** | 79.4s | — | — |
| arm 1 · internal/posse | 248.8s | 274.1s | 270.7s | 246.9s |
| arm 1 · internal/treepins | **120.5s** | 199.5s | 346.3s | 299.9s |
| arm 1 · cmd/posse | 122.8s | 138.2s | 139.5s | 116.5s |
| arm 1 · cmd/coldexec | 1.8s | 1.8s | 1.8s | 2.0s |
| arm 1 · cmd/testparallel | 0.2s | 0.2s | 0.2s | 0.2s |
| arm 2 (`-tags posse_arm2`) | 76.7s | 67.7s | 84.8s | 64.9s |
| arm 3 (`-tags posse_arm3`) | 120.6s | 113.5s **FAIL** | 124.7s | 125.0s |
| wall | **1263.6s**, to the install | 1327s, to the refusal | 1413.5s | 1285.0s |

**`internal/treepins` is the row to read.** 346.3s at trpha, 199.5s at attempt
nine, **120.5s at attempt ten** — and `tree-check`'s treepins door fell 79.4s
to 36.1s across the same step. Attempt nine's range ended at `a16cad80`
(ranger-base-8jxnl, "back under the 300s line") and attempt ten's picked up
`4ef08fab` as well (ranger-base-a3ntx, "internal/treepins joins the parallel
gate"). So this is both of those beads' own claims measured from outside the
beads that made them, at the install gate, on a quiet box with neither slot
contended — 65% off that package's arm-1 wall and 55% off its door across the
two landings together. Nothing else in the column moved by more than the
spread the chain already attributes to load.

The two walls are not quite comparable and are marked so: attempt nine stopped
at arm 3's failure and never reached the clean build, the swap, the verify or
the epilogue, so **~22 minutes is what the gate costs to say no** and ~21
minutes is what the whole verb costs to say yes. That the refusing run is the
LONGER of the two is the load difference (7.01 against 1.10), not the work.

## Pre-flight, and the second half

Both runs' ADR 0092 pre-flight was clean and cost under a minute, which is the
sixth and seventh time this chain has said so: `internal/posse/upgradeverify.go`
byte-untouched across both ranges, so no verify key set could have moved, and
no bd-argv-gate file in either. The epilogue's gate copy arm found the
installed gate already at the target's bytes and wrote nothing — the seventh
consecutive unchanged reading, predicted and printed.

The install's verify step is worth quoting for its own sake, because it is the
amended D4/D7 arm doing exactly what it was amended to do: `posse status` went
from 16 condition rows to 21, and rather than reading five new reds and rolling
back, the verb classified four of them as hook-wall rows that say *the
install's second half has not happened* — each repo's git hook being a copy of
a render this range changed — and printed the one command that finishes it, for
the operator to type, noting that this verb never runs it. A binary whose own
install leaves a known, named, single-command remainder is a better outcome
than one that silently rewrites four checkouts' hooks; the remainder is filed.

## Not closed here

- ranger-base-ckfau
- ranger-base-c5zru
