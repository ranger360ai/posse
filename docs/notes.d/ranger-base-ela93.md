# verify-after groups by scope set, and the verify bead always carries it (ranger-base-ela93)

2026-12-28. ADR 0102 D6b, the implementation — and with it the eleventh and
last of the `bd.Create` sites D6 names, the ten others having landed the same
day under ranger-base-1kklf.

D4 (ranger-base-wpiwa) partitions a verify batch by the FROZEN labels its
closes carry and puts that set on the bead it files, which is what keeps a
verifier's finding one hop from a frozen bead instead of two. D6b is that rule
with the predicate widened by one step: the key is the close's SCOPE labels —
every label on it that no registered arm names — and the bead carries them
whether or not a freeze is in force at all.

**Why the widening is the point, not a tidying.** A verify bead filed BEFORE a
freeze is armed carries no repo label. When the freeze goes on, D3's one hop
reaches that bead through its closes — but the finding filed FROM it is two
hops from the only labelled bead in the lineage, and D3 is one hop, never
transitive, which is a measurement and not a simplification. That is ADR
0102's Context exactly: frozen close → verify bead → finding → a seat hired
onto frozen work. MEASURED 2026-12-26 (ADR 0102 D6), over the live store hours
after every live bead had been labelled by hand: 12 of 30 open beads carried no
repo label and 6 of those 12 were verify beads, because this filer is the one
that files while nobody is watching.

## What changed

- `BeadLabels.ScopeSet(*App)` (`internal/posse/labelroute.go`) — `Scope`
  sorted and deduped. It is the one reading, the way `FreezeScope.FrozenLabels`
  is D4's.
- `verifyRoundGroup` gains `Scope`, `Key()` renders (round, scope set, frozen
  set), and `Carry()` is the labels the bead gets.
- `verifyRoundGroups` takes an `*App`, because the predicate reads the roster
  and config live.
- `fileVerifyBead` takes the group's `Carry()` and composes through
  `labelsWith`, replacing the hand-rolled frozen-label dedupe it had — the
  same composition D6a's ten other sites read.
- `verifyScopeNote` on the held-partial-batch line.

## Three things the ADR's paragraph implies and does not say

**The scope set is SORTED, where D4's frozen set came pre-sorted.** D4 got its
order from `ReadFreezes` and argued for it: a group is a rendering, and two
renderings of one shop must not disagree about which group a close is in. The
source here is the bead itself, so there is no sorted reading to borrow and
the sort is explicit. `ReadFreezes` is sorted by label too, so the two orders
AGREE on the frozen subset and every D4 arm reads unchanged — including the
one that asserts a close carrying `frz-b, frz-a` files `-l qa,frz-a,frz-b` and
never the bead's own order. `Scope` itself keeps the bead's order and is
untouched: D6a's four source-bead filers each copy onto ONE bead, where there
is no set for two readings to disagree about, and reordering their label lists
would be a change to a landed filing for no reason.

**The frozen set is still half the key.** D6b rests on the frozen set being a
subset of the scope set, and that is a property of how a freeze is ARMED, not
an invariant: `posse freeze` refuses a routing label (D2), so a frozen label is
a scope label — but a freeze file written PAST that refusal is a frozen label
that routes, and `Scope` drops it. `verifyafterfreeze_test.go`'s
`vaFrozenByHand` is exactly that case, on `debt`, which is a static `Route`.
Keying on both sets means D6b never narrows D4's promise, and on every freeze
the verb would accept the two halves name the same partition and the key is the
same key. The partition arm's last two rows are that case, and dropping
`Frozen` from `Key()` reds them.

**The held-batch line names the scope; the filed line does not.** Each group
holds its own tail, and one beads store serves several repositories — this
ADR's own incident had 173 in-scope beads in one store and one `Dir` — so with
D6b the pass prints one hold line per repository, and without a note they are
the same line twice. That is verifyFrozenNote's own argument one key out. It
names only the scope labels the frozen clause does NOT already name, so a group
whose scope set is exactly its frozen set reads byte for byte as it read before
D6b, and no label is said twice on one line. The FILED line is left alone: the
stop is news and the repo label is not, and the label is on the bead either
way.

## The cost, and the memo that is not there

A roster walk per label per pending close: `freezeRoutes` loads every PID and
reads three config keys for each label it is asked about, and `ScopeSet` asks it
once per label. ASSUMED, not measured: this shop's roster is a dozen PIDs, so
that is a dozen small file reads per label — no bd call, and nothing new inside
the launcher lock verify-after holds, which is the cost D4 declined to pay by
reading `FrozenBy` instead of the close's own labels.

**A memo was written and then removed, by the tree's own pin.** Keying one on
the close's label list needs that list as a string, which is a bead's labels
read outside `BeadLabels`' methods — exactly what ADR 0103 D3(a) refuses, and
`TestQALabelRouteIsTheBoundary` named the line under both GOOS within a minute
of `make tree-check` reaching it. The available spelling, `Display()`, is a
rendering two different label lists can share, so it would have traded a wrong
scope set for file reads nobody has measured as a cost. The pin was right: if
this ever becomes a cost, the memo belongs BEHIND the type, not in front of
it.

## The residual, filed rather than hidden

`tier:<x>` is read back off a bead by a PREFIX rule (`BeadLabels.TierOverride`,
read by `BeadTier`), and a `Route` compares labels WHOLE — so no registered arm
names it, `ScopeSet` keeps it, and a close labelled `tier:fast` files a verify
bead the dispatcher then hires at that tier. It is D6a's gap and not D6b's: all
five copying filers have it, this one has it most often. MEASURED 2026-12-28
over this box's store: 1 bead of 4,808 carries such a label. Filed as
ranger-base-as7x8 — the fix is a decision ADR 0103 owns, since a prefix arm in
the registry and a second rule in `Scope` are not the same answer, and it is
worth taking with ranger-base-d86f7, D6a's other residual.

## Verified

`make fmt-check`, `go build ./...`, and `make tree-check` green — including
`make land-check`'s seven steps (both GOOS, every arm) and
`TestQALabelRouteIsTheBoundary`, which is the pin that removed the memo. Then
the full `make test`, exit 0, no `FAIL` line in it: arm 1 282.6s, arm 2 71.9s,
arm 3 115.7s, `cmd/posse` 146.8s, `internal/treepins` 127.7s, and the
silent-revert audit over 3,182 commits with 0 untriaged.
`go run ./cmd/checkorphans` clean afterwards.

Neither `make tmpdir-check` nor `make coldexec-check` is this change's venue
and neither was run: ADR 0098 D5.2's two MUST cases are a change to what a wall
rule refuses and a test whose fixture `$HOME` drives a render, and verify-after
renders no wall and plants no executable.

## Mutation check

Twelve mutants, twelve killed. Nine graded against arm 3 (D6b's own arms plus
D4's six, `go test -tags posse_arm3`) and three against arm 2's `ScopeSet` unit
arm. Each mutant was one `sed` over one tracked file, run from a script under
the session's scratchpad and restored from a copy afterwards.

| mutant | verdict |
|---|---|
| `Key()` drops the scope set | killed — 3 tests, including D6b's whole split |
| `Key()` drops the frozen set | killed — the partition arm's `debt` rows |
| `Carry()` drops the scope set | killed — 6 tests |
| `Carry()` drops the frozen set | killed — the partition arm |
| `fileVerifyBead` puts nothing on the bead | killed — 7 tests, D4's two label arms among them |
| the hold line loses its scope note | killed — 2 tests |
| the scope note names the whole set, not the residue | killed — the no-label-twice arm |
| `ScopeSet` does not sort | killed — 4 tests, **D4's own partition arm among them** |
| `ScopeSet` does not dedupe | survived arm 3, killed by arm 2's unit arm |
| `ScopeSet` short-circuits at `len < 3` | killed — arm 2's unit arm |

Two of those are worth reading twice. **`ScopeSet does not sort` reds D4's own
`TestVerifyRoundGroupsPartitionsByRoundAndFrozenSet`**, which is the subset
claim showing up as evidence: that arm's `p-ba` and `p-ab` carry one set in
opposite orders and were one group under `FrozenLabels`' sorted reading, so
they stay one group only if the wider key sorts too. **`ScopeSet does not
dedupe` survived every end-to-end arm**, and had to: no fixture can get a
duplicate label past the filer that made it, since `labelsWith` dedupes what
posse writes. Its cost is a group of one that batches with nothing — a lost
verify bead rather than a wrong label — so the pin is the unit arm in
`repolabelfilers_test.go`, beside `Scope`'s, and that arm is where the claim
lives.

## Not closed here

- ranger-base-as7x8
- ranger-base-d86f7
- ranger-base-egech
