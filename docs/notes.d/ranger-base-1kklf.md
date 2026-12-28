# posse's own filers carry a repo label: the complement predicate reaches the ten non-verify Create sites (ranger-base-1kklf)

2026-12-28. ADR 0102 D6a, the implementation. Every bead a SEAT files has
carried a repo label since ranger-base-73hl5 (AGENTS.md, "Every bead you file
carries one label naming the repo it is about"); every bead POSSE files
carried only its own class label. MEASURED 2026-12-26 over the live store,
hours after the live beads were labelled: 12 of 30 open beads carried no repo
label, 6 of them verify beads. That is the leak `posse freeze <repo>` is armed
against — a freeze holds a bead carrying the label or whose direct
`discovered-from` parent does, and nothing else.

## The two halves, and where they live

Both sit in `internal/posse/labelroute.go`, beside the registry whose
complement they are, and NOT in `freeze.go` where the bead first put them:
ADR 0103 landed between the filing of this bead and its dispatch, and D6a's
copy set is `BeadLabels.Scope(*App)` — already written there by
ranger-base-c9a6b with no consumer. This bead is that consumer, plus the half
Scope has no answer for.

- **`Scope`** (already there) is every label on a bead that no registered arm
  names. A label D2 would refuse is a label that ROUTES, and copying one onto
  a filed bead moves that bead to another lane or changes the tier its seat is
  hired at.
- **`RepoLabel(a, dir)`** is the other half, for the four filers that have no
  source bead at all: the repo's own directory name, or `<name>-repo` when
  `posse freeze` would refuse that name, by the same predicate the refusal
  runs rather than a second reading of it.
- **`labelsWith(base, scope...)`** is the filing-side composition of the two,
  so none of the ten sites open-codes the append. Scope goes LAST, which is
  what keeps every existing argv pin (`-l code`, `-l security`,
  `-l ci-red,ci`) reading as its own prefix, and it is deduped against the
  list the filer has just built — nothing stops a repository from being called
  `code`.

**`RepoLabel` goes one step past D6a's shorthand of "the directory's base
name", and the step is `repoRootOfTree`.** Three of the four callers are
handed a repo root, so the resolution is the identity for them. The fourth is
wall-watch, whose directory is a SEAT's cwd — a session worktree whose base
name is the seat (`dinesh-posse-ranger-base-1kklf`) and not the repository. A
label spelled per seat is one no freeze can be armed on and no two beads
share, which is the opposite of what a repo label is for. The resolution reads
two files git itself wrote and never shells out (clonescan.go).

**It answers `""` rather than a label it cannot stand behind**, and a filer
that gets `""` files exactly what it filed before: a base that is not a label
token at all (`my.repo`, `-dashed`), where the `-repo` suffix fixes nothing
because `ValidFreezeLabel` refuses the suffixed spelling for the same reason;
and a base whose `-repo` form ALSO routes, where both spellings would be a
misroute.

## The sites

Four have a source bead and copy its `Scope`: the two merge-blocked filers
(`closeddirty.go` §2, `dispatch.go`'s `noteMergeBlocked`), the settle
escalation (`settleopen.go`) and verify-after's chain stop
(`verifyafter.go`). Four have none and stamp `RepoLabel`: ci-watch, landed
health, landed file, and wall-watch's three filings.

The two merge-blocked filers take the scope AS AN ARGUMENT rather than
deriving it. Both are given a bead's id and not the bead; all three call sites
of each (mergeBack, the landing sweep, the kill's landing) already hold the
`BdIssue`, because reading it is how each decides the bead is closed at all.
One expression per call site beats a second `bd show` in a filer whose whole
contract is best-effort.

**The settle escalation is the one site where the label is the WHOLE of the
scope.** Its create deliberately carries no `discovered-from` edge
(ranger-base-23oo: bd will not hold that edge and a `blocks` edge between the
same pair, and the block is the deliverable), so D3's one-hop predicate has no
parent to inherit through. Every other filer here has the edge as well — and
carries the label anyway, because the edge is the write bd can commit the
issue without.

**The chain stop is the site whose absence would have been invisible.** It
REPLACES the verify bead that close would otherwise have got, and that bead
carries the same labels by D6b. Without the carry, the one close in a lineage
whose rounds ran out is the one close whose work leaves the freeze's scope,
and every other round stays inside it.

## wall-watch: the launch resolves the label, because the sidecar reads no config

`posse wall-watch` is a seat's own sidecar, started by a rendered launch line
in front of bwrap, and "it reads no config" is its stated invariant — the one
`wallWatchRecordDir` is shaped around, and the reason it is a top-of-main
entry point beside the cage verbs. `RepoLabel` needs an `*App`: two of the
three arms whose complement it is are the roster and the live config.

So the launch answers the question and passes the answer, exactly as it passes
`--seat` and `--dir`: `WallWatchPrefix` gained a `--repo-label` flag,
`wallWatchOpts` a field, and the sidecar writes it into the per-seat record
(`wallWatchRecord.RepoLabel`) so the dispatch-tick backstop — a different
process, with no seat to ask — files its own two beads under the same label
the watcher would have. The flag is optional and an empty value renders
nothing, so an older launch line and an older record both parse and both
degrade to what they filed before.

## Grading

Seven mutations, each planted in the live source, run, and restored
byte-identical (`cmp -s` per restore). Every one red; the restored tree is the
tree that landed.

| # | mutation | what it reds |
|---|---|---|
| M1 | `labelsWith` ranges an empty slice instead of its `scope` | all three arms: the `labelsWith` table, both merge-blocked handoffs, the settle escalation, landed file, landed health, wall-watch, ci-watch, the chain stop |
| M2 | `RepoLabel` drops the `-repo` arm and answers `""` | the RepoLabel table's two routing rows |
| M3 | `RepoLabel` reads `filepath.Base(dir)`, not the resolved repo root | the session-worktree row |
| M4 | both `dispatch.go` call sites hand `noteClosedDirty`/`noteMergeBlocked` a nil scope | the merge-blocked end-to-end |
| M5 | the backstop's two filings drop `r.RepoLabel` | the wall-watch filings test |
| M6 | the watcher's own detach drops `d.RepoLabel` | the same |
| M7 | the launch line resolves no label for the sidecar | the bwrap render's launch line, the prefix pin, the socket-wall position pin |

M4 is the one worth naming: without it, every assertion in this bead could be
green over four filers that are never asked for a scope. That is why the
merge-blocked arm runs a real pass (`wtqaPassWithLabeledWork`, a closed bead
carrying `[go, posse]`) rather than calling the two filers with a scope handed
in.

An eighth attempt failed to plant — its anchor matched one construction and
not two, because the backstop's detach arm carries `Missing: gone` and the
kill arm does not. Nothing was planted, the test ran unmutated and read `ok`,
and the run is recorded here as the non-reading it was: M5 above is that
mutation, re-aimed at the two `Labels:` expressions instead.

## Not closed here

- ranger-base-ela93
- ranger-base-d86f7
