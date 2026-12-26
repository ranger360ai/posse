# ADR 0102 — A freeze is a scoped pause, keyed on a label and inherited one hop

*Status: accepted 2026-12-26 (ranger-base-3ye0z) · owner: architect · extends
ADR 0029 §3 (PAUSE) with a scoped form; D1-D2 landed 2026-12-26
(ranger-base-miei8), D3-D5 not yet — the remaining slices are the beads named
under Lineage*

## Context

The operator froze all work on two sibling repositories. posse has no freeze,
so the coordinator built one by hand: on each of 31 open beads in scope, a
comment, a label and `bd defer`. It leaked within two hours. The verify lane
kept verifying closes from that scope and filing its findings as new beads,
which the sweep had never seen. Dispatch hired a seat onto one of them, and
that seat built and committed a fix and filed a push bead. Nothing reached a
remote, but a seat-hour went to frozen work. The beads involved are
ranger-base-9ilmf → -m56lg → -14p8n and ranger-base-8a21o → -d2huu.

The ask is one way to say "dispatch nothing for X until I say", which must
(1) hold before hiring, (2) cover beads filed after it is set, verify findings
included, and (3) come off in one step.

| reading (MEASURED 2026-12-26, this box, bd store snapshot of 4,590 beads) | value |
|---|---|
| beads whose title names either frozen repo, and the store/Dir they live in | 173, all in this store, all one Dir |
| frozen-label beads whose title names the *other* frozen repo | ≥1 (ranger-base-268xx) |
| labels on the leak's verify beads (9ilmf, 8a21o, ulnxk) | `qa` only |
| labels on the leak's closed source beads | routing labels only, no freeze label |
| `discovered-from` lineage depth across the store | median 3, p99 60, max 73 |
| open beads a *transitive* walk from the 36 freeze-labelled beads would freeze, that are not in scope | 3, reached through 16–23 hops |
| …the same walk, with every in-scope bead (open or closed) labelled | 24 beyond the labelled set, almost all batched verify beads that mix repos |
| open beads frozen by a *one-hop* rule that are not already labelled | 0 |
| `bd list --all --json` (every bead with its edges) | 0.32s |
| `bd ready --json` carries edges | no |
| edge types in the store | discovered-from 5,210 · blocks 671 · parent-child 0 |

## Decision

**D1 — A freeze is state, not config, with PAUSE's writers.** The command
`posse freeze <label> "<why>"` writes `state/freeze/<label>.yaml`. It holds
`by:`, `at:` and `why:`, the same flat shape `state/pause.yaml` has, and the
why is mandatory for the same reason. `posse thaw <label>` removes that one
file. It is idempotent and it is the whole undo. Bare `posse freeze` lists
the freezes in force, with the count of open beads each one holds. Who may
write a freeze is `PauseActor`'s answer: the operator, and the coordinator.
A freeze is strictly gentler than the pause those two already hold. One file
per label means a thaw cannot race a second freeze, and the directory being
gone means nothing is frozen.

*Realized 2026-12-26 (ranger-base-miei8), internal/posse/freeze.go and
cmd/posse's two arms, with one clause of the listing deferred:* bare `posse
freeze` lists the freezes in force and does NOT print "the count of open
beads each one holds", because that count is D3's own one-hop predicate and
deriving it here would be that predicate written a second time, to disagree
with the first. `FreezeListLines` takes the count as a function and prints
the freeze without a number when none is supplied; ranger-base-6moz5's pass,
which already pays the one `bd list --all --json` D5 prices, is where the
number comes from, and a test holds the listing to claiming no count until it
does. Everything else of D1 is as written, borrowed clause for clause from
pause.go so there is no second dialect: the flat `by:`/`at:`/`why:`, the
mandatory why, the round-trip read-back that warns when the stored form
differs from the typed one, the idempotent clear that names what it lifted,
and `PauseActor` itself rather than a second authority. One addition the
sentence implies but does not say: a second `posse freeze` on a label already
frozen KEEPS the first and says so, which is `posse pause`'s own rule —
overwriting would move `at:` forward and lose the reason the work actually
stopped, and the intent is already in force. And until D3/D5 lands, both the
verb and `posse help` SAY the freeze holds nothing on its own: a freeze that
looks set and is not is the incident this ADR was written for, and a verb that
shipped ahead of its gate without saying so would be that incident with
posse's own name on it. A test holds the sentence, so whoever lands the gate
replaces it rather than discovering it.

**D2 — The key is a label carried by no PID.** It cannot be a repository. The
173 in-scope beads share one store and one `Dir`, so posse holds no repo field
to key on. A freeze label must not appear in any agent's `labels:`, and
`posse freeze` refuses one that does. If a freeze label routed, adding it to a
bead would move the bead to another lane. And with D3, freezing a lane label
such as `code` would freeze the findings of all of that lane's work. Stopping
a lane is a different act, and this ADR does not provide it.

*Realized 2026-12-26 (ranger-base-miei8), and "any agent's" is read to
include the COORDINATOR:* there was already a roster walk for almost this
question — `pidCarryingLabel` (launchshare.go) — and it excludes her, because
its question is "which lane does arming this share seat someone on" and
dispatch never hires that role. That exclusion does not survive here: a label
she carries for triage is still a lane label, and freezing `question` would
freeze that lane's findings, which is the act the paragraph above says this
ADR does not provide. So the walk is written out (`freezeRoutingPID`) with
the divergence stated at its call site, and refusing one more PID costs
nothing, since a freeze label is by construction a label nobody routes on.
MEASURED: re-introducing the exclusion reds one test and nothing else. The
other refusal is `ValidName`'s answer and deliberately not a looser one — the
label becomes a path element, so `..`, `a/b`, `""` and a leading `-` are out
by construction rather than by a sanitizer somebody remembers to call, and
every label this shop routes on satisfies it.

**D3 — A bead is frozen if it carries a frozen label, or its direct
`discovered-from` parent does. One hop, never transitive.** A finding is filed
`--deps discovered-from:<verify bead>` (the verify prompt requires it), so the
finding is frozen whenever its verify bead is. The walk stops at one hop
because lineage here is deep and mixed: a transitive walk freezes unrelated
work through 16–23 hops and through batched verify beads, while one hop
freezes nothing out of scope today. `blocks` is never followed, because a
block is an ordering, not where the work came from. If a parent cannot be read
for one pass, the bead is held for that pass with a skip line. That is a SKIP
in ADR 0029 §3's sense: self-healing, and never latched.

**D4 — verify-after carries the label, because it is the one filer posse
owns.** When verify-after batches closes, a close that carries a frozen label
is grouped only with closes that carry the same set of frozen labels. The
grouping happens inside `verifyRoundGroups`, the way rounds are kept apart
now, and the verify bead it files carries those labels. Since D2 keeps freeze
labels off every PID, this changes no routing. D3 and D4 together cover the
whole chain of the incident without asking any seat to copy a label: the
frozen source, then the verify bead posse files, then the finding a seat
files. verify-after still files the verify bead. Filing is not spend, and a
thaw releases verification that was held, not verification that was lost.

**D5 — The gate stands where PAUSE's does, and the shop still sees what it
holds.** The predicate is checked in `Dispatcher.Run`'s fire loop beside the
question skip, and in `LaunchBead`. Each frozen label prints one summary line
per pass, `frozen: N beads under <label> — by X, at Y, why: Z`, not one line
per bead. A freeze in force is a governance row at LANE severity. The
question-age and parked-age rows (G3) skip a frozen bead. The hand sweep's
`bd defer` bought exactly that, and a freeze that made the operator's frozen
questions start nagging would be a regression. The edge read costs one
`bd list --all --json` per pass, made only while a freeze is in force
(0.32s). With no freeze in force it costs nothing.

## Consequences

- **Arming is still partly a judgment, but only once.** Which beads belong to
  a frozen repo cannot be derived from anything: titles do not decide scope
  (see the table), and posse holds no repo field. So whoever sets the freeze
  labels the in-scope beads once: the open ones, the open verify beads, and
  the in-scope closes verify-after has not yet batched. After that, D3 and D4
  catch new beads, and the coordinator no longer has to sweep at every pulse.
- Seats already running when a freeze is set keep running, as they do under
  PAUSE. Anything they file `discovered-from` a frozen bead is frozen by D3.
- A thaw leaves the labels on the beads. They do nothing once no freeze names
  them, and they show afterwards what was frozen. The hand sweep's defers are
  not touched by a thaw. Lifting them is the coordinator's one-time job when
  the first real freeze replaces the hand-built one.
- **Not caught (residuals, accepted):** a bead in frozen scope filed from
  scratch, with no label and no frozen parent. A finding whose
  `discovered-from` edge bd dropped (ADR 0073). A verify bead filed before the
  freeze that mixes scope, which is left to the arming judgment. Each of these
  is smaller than what the hand sweep has to catch today.

## Exit hatches

All of it is one state directory and one predicate with two callers.
`rm -r state/freeze` thaws everything, and deleting the predicate removes the
gate. The labels it leaves are ordinary labels. It holds no state hostage.

## Alternatives rejected

- **A config list (`freeze_labels:`) armed by promote.** This is the bead's
  own first candidate. It makes a freeze wait on an install, which costs
  minutes (ranger-base-lznlx). It also takes the freeze away from the
  coordinator, who is the one carrying it today. And PAUSE has already ruled
  that a stop with a why is a speech act with its own store, not config.
- **A per-repo freeze keyed on the bead's target repo.** No such field
  exists, and all 173 beads share one `Dir`. Adding a repo field to every bead
  is a far bigger design than this ask needs.
- **Transitive lineage.** It is the natural reading of "inherit", and the
  measurement rejects it: depth 73, and false freezes through long chains and
  mixed verify batches.
- **Every filer copies the freeze labels, told to by the verify prompt.**
  This is seat discipline, and a seat that does not know about the freeze is
  exactly the incident. D3 makes the inheritance mechanical. A prompt line
  alongside it would be a second mechanism to keep in sync.
- **Matching titles or descriptions against the repo's name.** That reads
  prose for an enforcement decision, it is wrong at least once in the frozen
  set itself, and it would freeze any bead that only mentions the repo, this
  one included.
- **`bd defer` as the mechanism.** It covers only the beads that exist at
  sweep time, which is the leak.
- **Stop verify-after filing for frozen closes.** A thaw would then need a
  replay to recover the verification. Holding a verify bead that has been
  filed costs nothing.
- **The clever one: a freeze carrying a scope predicate** (labels, a title
  pattern, an ancestor set, combined). It would derive scope where D2 says
  scope cannot be derived, and every term added is one more thing that can
  freeze the wrong work.

## Lineage

| date | bead | change |
|---|---|---|
| 2026-12-26 | ranger-base-3ye0z | written; implementation beads cut as listed in that bead's closing comment |
| 2026-12-26 | ranger-base-miei8 | D1-D2 implemented (`internal/posse/freeze.go`, `posse freeze` / `posse thaw`, `stopClause` factored out of `PauseClause`), with D1's open-bead count deferred to ranger-base-6moz5 and D2's "any agent" read to include the coordinator — see both Realized notes; docs/notes.d/ranger-base-miei8.md has the mutation check |
