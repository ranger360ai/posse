# The work prompt teaches the bead's repo label, because a seat elsewhere reads no AGENTS.md of ours (ranger-base-egech)

2026-12-28. ADR 0102 D6c, the implementation — the twelfth of D6's filers and
the first that is a person. D6a landed the ten non-verify `bd.Create` sites
(ranger-base-1kklf) and D6b the eleventh, the verify bead (ranger-base-ela93),
both the same day.

D6's rule is that every bead carries one label naming the repository it is
about, so that `posse freeze <repo>` cannot leak: a bead filed with no repo
label and no frozen parent is outside both D3's one hop and the arming sweep,
which is ADR 0102's incident. D6a and D6b put that on posse's own filers,
where it is mechanical. D6c is the half that cannot be mechanical, because
the filer is a persona typing `bd create` off the escalation ladder — so the
ladder renders the flags for it.

**Why the ladder and not a standing order.** AGENTS.md already says it
("Every bead you file carries one label naming the repo it is about"), and
that sentence reaches a seat working in THIS repository. A seat dispatched
onto a bead in another repository reads that repository's orientation files
and never posse's: the work prompt is the only text it holds that posse
wrote, and the ladder is the part of it that is the same on every bead. The
alternative ADR 0102 already rejected for the freeze labels — "every filer
copies them, told to by the prompt" — was rejected as the whole mechanism,
not as a line beside one; here there is no mechanism to be second to, because
nothing but the seat does the filing.

## What changed

All in `internal/posse/dispatch.go`:

- `scopeFlags(scope []string) string` — the rendering: one ` -l <label>` per
  scope label, `""` for an empty scope, leading space included.
- `EscalationLadder` takes `scope []string` beside the id, operator and
  class, and splices one rendering into the three rungs that file a bead.
- `PromptContext.Scope` carries `BeadLabels.Scope`'s answer, set by
  `promptContext` — the one layer with the `*App` the roster and config arms
  of the registry read live (ADR 0103 D2).

Rendered, on a bead labelled `code, posse`:

```
- SPIKE … `bd create "spike: <question>" -t feature -l <runner's lane> -l posse` …
- ASK   … `bd create "<question>" -t feature -l question -l posse -a opuser` …
- HANDOFF … `bd create "<title>" -l <their label> -l posse --deps discovered-from:<id>` …
```

## Three decisions the ADR's paragraph implies and does not say

**The flags go after the last `-l` the rung already spells, not at the end of
the line.** That is `labelsWith`'s own "scope last" rule read one layer out:
the ordinary filing's label list is unchanged byte for byte in front of the
scope, so every existing argv pin still reads as its own prefix. ASK's `-a`
follows the flags because an assignee is not a label, and HANDOFF's `--deps`
stays last because the `Provenance:` caveat under the ladder is about the end
of that command. The position is pinned, not left to the code's shape: a
mutant that renders HANDOFF's flags after `--deps` reds three assertions.

**It renders `Scope` and not `ScopeSet`.** A rung files ONE bead, which is
the venue `Scope` is declared for — there is no group whose two orderings
could disagree, which is the whole of why D6b needed the sort. And the prompt
HEAD prints `labels: code, posse` in the bead's own order a few lines above,
so a sorted flag list would read as a second and different set of the same
bead's labels. What D6c does borrow from the filing side is the DEDUPE:
`scopeFlags` normalizes through `labelsWith` with a nil base, so what a
filer's label list may hold is one rule for posse's filers and for a
persona's argv alike, and a bead carrying a label twice is not taught as
`-l posse -l posse`. The nil base is the only difference from the ten D6a
sites — the class labels a rung spells (`-l question`, `-l <their label>`)
are literal prompt text rather than a list being built, and D2 keeps each of
them out of `Scope`'s answer anyway, every one being a registered `Route`.

**The three rungs that file nothing stay flagless, and that is an
assertion.** NOTE, ASSUME and REFUSE name no `bd create`, so a flag on one of
them would be teaching a command that does not exist — and NOTE is the rung a
persona reaches for most. The `Provenance:` line is held to the same rule.

## The field's type, and the one direction the boundary allows

`PromptContext.Scope` is a `[]string` where `PromptContext.Labels` is a
`BeadLabels`, and the difference is ADR 0103 D3(a) rather than inattention.
The pin refuses a `BeadLabels` VALUE reaching a `[]string` slot outside
`labelroute.go`; `Scope` RETURNS a `[]string`, because what it answers is no
longer a bead's label set but a list a filer carries onto another bead. The
field holds that answer as the same type D6a's four copying filers hold it as,
so the one thing this surface can do with it is what they do with theirs:
render it onto a filing. The neighbouring `Labels` field stays a `BeadLabels`
for the opposite reason — the only thing the head does with it is `Display()`.

## Verified

`make fmt-check` and `go build ./...` green. `make tree-check` green twice:
84.8s at a one-minute load average of 1.89 with both suite slots free and the
cross-GOOS vet caches cold, then 55.6s at a load of 11.37 with one slot held
by a sibling seat — the second is the warm reading to compare with the chain
in AGENTS.md. It includes `make land-check`'s seven steps (both GOOS, both
declared arms) and `TestQALabelRouteIsTheBoundary`, which is the pin the new
field's type is written against. `make adr-check` and `make doc-check` green,
and `make notes-check` after this fragment was indexed.

Then the full `make test` on the final tree, exit 0, with no `FAIL` line in it
— the one `FAIL` the log holds is a self-test's own label for a deliberate red
(`ok [1] red: a member FAILed`). 24m55s wall, 06:41:53 to 07:06:48, starting
at a one-minute load average of 14.45 with one suite slot held by a sibling
seat and ending at 3.67 with both free: arm 1's `internal/posse` 253.7s,
`internal/treepins` 39.0s and `cmd/posse` 121.4s, arm 2 70.9s, arm 3 129.9s,
and the silent-revert audit over 3,183 commits with 0 untriaged.
`go run ./cmd/checkorphans` clean afterwards, both slots free.

An earlier run of the same suite was ENDED rather than read: it was
backgrounded without the `POSSE_KEEP=<bead>` marker AGENTS.md asks for, and
it outlived the shell that launched it — a `make test` reparented away from
its seat is exactly the shape the fleet load guard's kill arm is written for.
It was ended by pid, child-first, with `cmd/checkorphans` and
`suite-lock.sh --status` read afterwards; the run above is the declared
relaunch, and it is also the only one whose tree is the one being committed,
since two files changed after the first was launched.

Neither `make tmpdir-check` nor `make coldexec-check` is this change's venue
and neither was run (ADR 0098 D5.2): the change renders prompt text, touches
no wall rule and plants no executable, and the one test it adds that builds a
fixture at all takes its `$HOME` from nothing.

## Mutation check

Seven mutants, seven killed, each a single replacement in `dispatch.go`
delivered through `go test -overlay` — so the tracked tree was never written
to and there is no restore step to get wrong. The script is in the session
scratchpad. All seven were graded against one arm-2 run list of six tests:
`TestEscalationLadderRendersTheBeadsScopeLabels`,
`…ClassFlagsSpikeAndAsk`, `…HandoffFilesToTheLane`, `…ProvenanceCaveat`,
`…SpikeFilesNoProvenanceEdge` and
`TestWorkPromptFilingRungsCarryTheBeadsRepoLabel`. The assertion counts below
are over that list and not over the whole arm, so they understate: the three
other tests that read this text were left out of the grading on purpose, to
keep each count readable as "which of the arms written for D6c answered".

| mutant | verdict |
|---|---|
| `scopeFlags` returns `""` — the feature deleted | killed — 16 assertions |
| ASK's rung drops the flags — the half-applied edit | killed — 7 |
| HANDOFF renders them after `--deps` | killed — 3 |
| `promptContext` reads `ScopeSet`, not `Scope` | killed — 1 |
| `promptContext` copies the bead's whole label set | killed — 1 |
| `scopeFlags` ranges `scope` directly, dropping the dedupe | killed — 3 |
| NOTE's rung carries the flags | killed — 2 |

Two are worth reading twice. **`promptContext` reading `ScopeSet` survived
the first grading**, and the pin that was supposed to catch it had asserted
`-l posse -l upstream` — a pair already in sorted order, so sorted and
bead-order rendered the same bytes. The arms carry `upstream, posse` now,
in both the unit arm and the end-to-end one, which is the only pair that
tells the two readings apart. **`promptContext` copying the whole label set**
is the mutation that matters most and is killed by the fewest assertions: it
is the misroute ADR 0103's Context is about — a handoff filed with `-l code`
on it goes to a lane the finding does not belong to — and the arm that holds
it is the end-to-end one, because `EscalationLadder` called directly with a
hand-picked slice cannot see which predicate chose it.

## Not closed here

- ranger-base-as7x8
- ranger-base-d86f7
