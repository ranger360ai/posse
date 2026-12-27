# The hook-wall note says whose repos it named (ranger-base-a1n52)

ADR 0092 D9, built 2026-12-27 from ranger-base-2hjnr's design.

`posse upgrade`'s hook-wall note (D4 amendment 1) prints when the swap raises
G12 rows, and tells the operator to re-render the copies with `posse gates
install-hooks <repos>`. Both halves of it are read in ONE home — the gain from
that home's `posse status`, the repos from that home's `beads_visibility:` —
while the pre-push render those copies carry is the binary's alone
(`InstallPrePushHook` takes no `*App`) and the binary is box-wide. The note
said "each repo's git hook is a COPY of this binary's render", which names a
box-wide subject, and said nothing at all about its own reach. An operator ask
filed off a live install report read it as covering every slot on this box
(ranger-base-c5zru); a sibling instance's declared repo had in fact kept the
old render, and only that instance's own `posse status` showed the row
(MEASURED 2026-12-26 by hoover on ranger-base-6a5to, the
d7cbe23e..894982b6 install, over ranger-base-i4c9y's render change).

## What landed

- `upgradePlan.Home` (`internal/posse/upgrade.go`) — whose home `Repos` came
  from. `cmdUpgrade` sets it from the delegate's own `*App`, on the line after
  `plan.Repos`, so the note's scope and the note's repos come from the same
  reading.
- `hookWallScopeSentence(home)` (`internal/posse/upgradeverify.go`) — D9's
  four points in one function, `watchScopeSentence`'s shape one subject over.
  It uses `AbbrevHome` and falls back to `this home` for an empty home. It
  lives beside its only caller rather than beside `watchScopeSentence`, which
  the bead allowed: the renderer and the line it closes must not be able to
  drift apart.
- `upgradeHookWallLine` appends it on BOTH printing branches, with repos and
  without. The trigger is untouched: the note still prints only on a G12 gain
  in this home.

Nothing was widened. D9 prices and refuses all three ways to produce the other
homes' commands (a union over D8's loop census, an enumeration of the box's
homes, a box ledger written by `install-hooks`), so the sentence hands its
reader where to look next — each home's own `posse status`, the homes on this
report's `dispatch (box):` line — and names what nothing here can see.

## The mutants

The battery was a script under the session scratchpad — one tracked file
edited per arm by exact string replacement, the filter run, every file
restored to its original sha256 before the next arm and the restore verified
and reported. It is not committed because the four operands ARE the battery
and they are short enough to write down:

```
S3  internal/posse/upgrade.go       delete the line `plan.Home = a.Home`
M1  internal/posse/upgradeverify.go delete the scope Fprintf in the `len(plan.Repos) == 0` branch
M2  internal/posse/upgradeverify.go delete the scope Fprintf after the install-hooks command
M3  internal/posse/upgradeverify.go replace both `hookWallScopeSentence(plan.Home)` operands with
                                    a helper returning `plan.Box().Loops()[0].Home` when there is one
```

Filter for every arm:

```
^TestUpgrade|^TestQA(The)?Upgrade|^TestQATheHookWall
```

MEASURED 2026-12-27, this box (linux 7.2.15-1-omarchy, go1.27.3), warm build
cache, both suite slots free:

| arm | mutation | rc | wall | reds |
|---|---|---|---|---|
| S3 | delete `plan.Home = a.Home` from `cmdUpgrade` | 1 | 13.0s | `TestQATheUpgradeVerbSaysWhoseReposTheReRenderCovers` |
| M1 | drop the sentence from the no-repos branch | 1 | 15.6s | `…WithoutRepos`, `…SaysWhoseReposTheReRenderCovers` |
| M2 | drop the sentence from the repos branch | 1 | 15.1s | `…WithRepos`, `…HomeIsNeverLiftedFromTheBoxCensus` |
| M3 | source the home from `plan.Box` (the /proc census) | 1 | 13.4s | `…HomeIsNeverLiftedFromTheBoxCensus` |

Three batteries that day, over the three states this landing passed through:
before the five renderer pins took `t.Parallel()` (`cmd/testparallel` requires
it of this package and `make treepins-check` is what says so), after it, and
after the sentence's opening clause was reworded — the first draft read "the
repos named are the ones X declares" on a branch that names no repos, which is
the half of (a) a reader of that branch would have had to forgive. Every arm
red in every battery with the witnesses above unchanged; the walls spread
12.3-15.9s and track nothing but the box. The table is the last battery's,
over the code that landed.

M1 reds the wiring pin as well because that pin reads the no-repos branch — a
home with no `beads_visibility:` has no repos to name, which is what makes it
hermetic — and M2 reds the box pin because the box pin's own subject is the
repos branch. The pin named first in each row is the one whose claim the arm
is about.

M3 is D9's one negative, and the reason it is a pin rather than a comment: the
plan already carries `plan.Box`, ADR 0092 D8's census, and every home in it is
a string lifted out of another process's environment. A home sourced from
there would read identically in every report on this box and would be the
shortest way to make the sentence "cover the box" — and it would put a
same-uid plant's chosen string into a note the operator acts on, which is the
escalation D9 refused when it priced the union-over-loops derivation. Its
fixture sets `Box` so the mutant renders instead of panicking: a nil `Box`
would make that arm red for being a crash.

## Verified

`make fmt-check` (rc 0), `make doc-check` (ok), `make notes-check` (rc 0),
`make tree-check` green in 59.3s, and the upgrade/hook-wall filter green clean
before and after each arm. `make tree-check` red twice on the way there and
both are worth knowing: `crew-check` reds on a crew persona's name in a
shipped file, which the two MEASURED attributions copied out of ADR 0092 had
(a doc may name them, `internal/` may not), and `treepins-check` reds on a
test in internal/posse that can take `t.Parallel()` and does not, which all
five renderer pins could.

## The one point that has an expiry date

Item (d), "a checkout no home declares is read by nobody", is true as this
lands and is not meant to stay true. ADR 0092 D10 decided how G12 reaches such
a checkout — the hook-invoked verbs record a sighting, and `sweepHookWall`
reads it as a hint it re-probes — and D10 item 4 narrows D9's item 4 to the
residual that is left once it does. That work is ranger-base-59sn2 and
ranger-base-aabw9, neither landed at this writing, so the sentence says what
is true today. Whoever lands them narrows this clause and the pin's `(d)`
fragment with them; `a1n52Points` in
`internal/posse/upgradehookwallscope_qa_test.go` is the one place it is
spelled.
