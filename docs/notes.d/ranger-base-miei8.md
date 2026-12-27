# The freeze store and its two verbs (ranger-base-miei8)

ADR 0102 D1-D2's slice: `internal/posse/freeze.go`, `posse freeze` /
`posse thaw`, and the two refusals. Landed 2026-12-26.

A freeze is a SCOPED pause — pause stops the shop, a freeze stops the beads
under one label — so the store is pause.go's shape held one label at a time:
`state/freeze/<label>.yaml` with the same flat `by:`/`at:`/`why:`, the same
mandatory why, the same read-back that reports what it actually stored, the
same idempotent clear that names what it lifted, and `PauseActor` as the
authority with no second one to drift from it. One file per label is D1's
own reason: a thaw removes one file, so it cannot race a second freeze the
way a rewritten list could, and the directory being gone means nothing is
frozen.

## What the slice does not hold

- The one-hop predicate and the dispatch gate (D3, D5) — ranger-base-6moz5.
- verify-after carrying the label onto the verify bead (D4) —
  ranger-base-wpiwa.
- **The open-bead count D1 asks of bare `posse freeze`.** That count is the
  D3 predicate (a bead carries the label, or its direct `discovered-from`
  parent does), and deriving it here would be that predicate written twice,
  to disagree with the first the week after. This file has no store read at
  all. `FreezeListLines` takes the count as a function and prints the freeze
  without a number when none is supplied, rather than printing a wrong one;
  ranger-base-6moz5's pass, which already pays the one
  `bd list --all --json` D5 prices, is where the number comes from. The verb
  test asserts the listing does NOT claim a count, so filling it in later is
  a visible change and not a silent one.

## It says it is not a stop yet

A freeze set today writes a file nothing reads, because the gate is
ranger-base-6moz5's. An operator who typed `posse freeze` and walked away
would reasonably believe the shop was holding — and a freeze that looks set
and is not is, precisely, the incident in ADR 0102's Context. So the verb's
second line is `recorded — but dispatch does not read a freeze yet (ADR 0102
D3/D5 is not landed), so this holds nothing on its own`, and `posse help`
carries the same caveat ahead of describing the gate. A test asserts the
sentence, so whoever lands the gate replaces it rather than finding it a
month later.

## The coordinator counts, and that is a divergence

> **Superseded in part, 2026-12-26 — see docs/notes.d/ranger-base-r2l4r.md.**
> D2's rule was narrower than its reason: the walk described below is the
> whole of the refusal here, and five labels this shop routes or classifies
> on (`question`, `risk`, `debt`, `project`, `vuln-private`, plus `ci-red`)
> are carried by no PID, so each was accepted. The refusal has a second arm
> now. Two claims in this section are also wrong about `question`
> specifically: the coordinator here does not carry it, so the arm was
> argued on a label it never caught, and the MEASURED line below was true
> only of an assertion written on that label.

D2's refusal walks every PID's `labels:`, `freezeRoutingPID`. There was
already a roster walk for almost this question — `pidCarryingLabel`
(launchshare.go) — and it excludes the coordinator, because its question is
"which lane does arming this share seat someone on" and dispatch never hires
that role.

The question here is stricter. D2 says a freeze label must not appear in
*any* agent's `labels:`, and the reason survives the coordinator exclusion
intact: a label she carries for triage is still a lane label, and with D3
freezing `question` would freeze that lane's findings — which D2 names as the
act this ADR does not provide. Refusing it costs nothing, because a freeze
label is by construction a label nobody routes on. So the walk is written
out rather than reused, with the divergence stated at the call site.
MEASURED: re-introducing the exclusion reds
`TestWriteFreezeRefusesALabelSomePIDRoutesOn` alone (M3 below).

## The label is a filename

`ValidFreezeLabel` is `ValidName`'s answer and deliberately not a looser
one. The label becomes a path element, so `..`, `a/b`, `""` and a leading
`-` have to be out by construction rather than by a sanitizer somebody
remembers to call — and every label this shop routes on (`code`,
`architecture`, `security`, `qa`, `vuln-private`, `question`, `risk`,
`debt`) satisfies it, so nothing an operator would type is turned away. The
accepting control is in the test for that reason.

## One vocabulary

`PauseClause`'s own comment says a stop named two ways is a stop somebody
has to correlate, so `FreezeClause` is the same builder: `stopClause` was
factored out of `PauseClause` in govern.go, with the empty case left per
store because it has to name the file it read. `FreezeLine` is `PauseLine`'s
shape, and D5's per-pass summary is that line with the count in it.

## The arity

`posse freeze` is two forms under one verb (D1), and the bare one is a
LISTING — so the arm settles arity by hand instead of `need(args, 2, …)`: a
verb whose no-argument form lists cannot have its no-argument form die with
a usage line. A label with no why still does, because the why is mandatory.
`catalogHelp` answers `posse freeze --help` with both headers, since
`leadHas` collects every entry whose lead begins with the path.

## Mutation-checked

MEASURED 2026-12-26, this box (Linux 7.2.15-1-omarchy, go 1.27.3), worktree
`posse/dinesh-posse-ranger-base-miei8` at 894982b6, by
`scripts/`-less one-off (the script is a scratchpad file, not tracked):

| mutation | expected | read |
|---|---|---|
| M1 the D1 token refusal removed | red | red, store and verbs |
| M2 the D2 routing refusal removed | red | red, store and verbs |
| M3 the D2 walk skips the coordinator | red | red, store |
| M4 `ClearFreeze` takes the whole directory | red | red, store |
| M5 `ReadFreezes` stops sorting | red | **green** |
| M6 the cmd fixture stops shedding `RHQ_PERSONA` | red | red, verbs |

**M5 is the honest miss and it is in both comments now.** `os.ReadDir`
already returns its entries sorted by filename, so removing
`ReadFreezes`' own `sort.Slice` changes no observable and no test here can
tell. The sort stays for `ListAgents`' stated reason — the order is a
decision the code makes and can be read, not whatever `os.ReadDir` hands
back — and
`TestReadFreezesIsEveryFreezeSortedByLabel` says in its own header that the
ORDER half is not a pin. What it does hold is membership: an absent
directory, a non-`.yaml` file and a directory named `*.yaml` are each not a
freeze.

**M6 is AGENTS.md's venue class at a third variable**, after TMPDIR and
`GIT_AUTHOR_*` (ranger-base-1na7y). `readyEnv` starts from `os.Environ()`,
and a test run from a dispatched SEAT inherits that seat's own
`RHQ_PERSONA` — so without the explicit `RHQ_PERSONA=` every arm of the
verb test reads as "dinesh may not pause the shop" and the file would be
green over a product that never ran. It is green for the operator in
`~/src/posse` either way. The fixture sheds it, and the persona arm puts one
back on purpose.
