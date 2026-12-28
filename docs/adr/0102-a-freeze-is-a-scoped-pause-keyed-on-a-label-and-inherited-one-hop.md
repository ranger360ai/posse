# ADR 0102 — A freeze is a scoped pause, keyed on a label and inherited one hop

*Status: accepted 2026-12-26 (ranger-base-3ye0z) · owner: architect · extends
ADR 0029 §3 (PAUSE) with a scoped form; D1-D2 landed 2026-12-26
(ranger-base-miei8), D3 with D5's gate the same day (ranger-base-6moz5), so a
freeze is a stop, D2's key rule amended the same day (ranger-base-r2l4r), and
D4 the same day (ranger-base-wpiwa), so the chain the incident ran through is
covered end to end. D6 added 2026-12-26 (ranger-base-73hl5) and implemented
2026-12-28: D6a over the ten non-verify filers (ranger-base-1kklf), D6b over
the eleventh (ranger-base-ela93) and D6c over the twelfth filer, a persona
(ranger-base-egech), so the chain is covered before a freeze is armed and not
only after. D5's governance half is the bead named under Lineage*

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
she carries for triage is still a lane label, and freezing it would freeze
that lane's findings, which is the act the paragraph above says this ADR does
not provide. So the walk is written out (`freezeRoutingPID`) with the
divergence stated at its call site, and refusing one more PID costs nothing,
since a freeze label is by construction a label nobody routes on. The other
refusal is `ValidName`'s answer and deliberately not a looser one — the label
becomes a path element, so `..`, `a/b`, `""` and a leading `-` are out by
construction rather than by a sanitizer somebody remembers to call, and every
label this shop routes on satisfies it, which is why those are refused by the
routing check and named as routing rather than turned away as unspellable.

*Amended 2026-12-26 (ranger-base-r2l4r, from the verify round
ranger-base-pgdh2) — the rule above is narrower than its own reason, and the
code now reads the reason:* "a freeze label must not appear in any agent's
`labels:`" was implemented exactly as written, a roster walk and nothing
else, and every done-when the implementing bead listed holds. What makes a
freeze label dangerous is not that a PID carries it; it is that the shop
READS THE LABEL BACK OFF A BEAD and decides something on it — hiring,
classifying, withholding, deduping — and in this shop five such labels are
carried by no PID at all. MEASURED 2026-12-26 on linux at d3f4de32 against
this instance's real 11-PID roster, before the amendment: `posse freeze
question`, `risk`, `debt`, `project` and `vuln-private` each exited 0 and
wrote `state/freeze/<label>.yaml`. With D3/D5 landed the same day, `posse
freeze question` holds every open `question` bead — the operator's own ASK
beads, and the rung a blocked seat escalates on — and `posse freeze
vuln-private` holds every private-vulnerability bead. Where those five are
read: `question` in the fire loop's and `LaunchBead`'s question refusals,
`SettleQuestionLabel` and governance G3; `risk` in G3 beside it; `debt` in
`BeadClass`, which makes it a bead CLASS and not a lane; `project` in
`launch_share_label:`, read from config.yaml; `vuln-private` in
`VulnPrivateLabel`. `ci-red` escaped with them, unprobed: it is ci-watch's
own dedupe. So the refusal is `freezeRoutes` now, two arms — the roster walk,
unchanged, and `freezeRoutedLabels`, which is every label posse's own code
and config read back. Each entry of that table is the IDENTIFIER the routing
site uses or the config key it comes from, never a string retyped, so a
rename or a changed value moves both and the two config arms are read live
(an instance that verifies `-l infra` closes has `infra` refused without a
code change). What the table cannot see is a routing label ADDED tomorrow:
the candidates are constants and bare literals across a dozen files with no
syntax separating a bead label from any other token, so every mechanical
denominator tried needs more hand-written exemptions than it catches, which
is ADR 0098 D4's objection wearing the other hat. That is said in the table's
own comment and filed as debt rather than left to be rediscovered.

That debt is paid and the table is gone (ADR 0103 D1-D2,
ranger-base-c9a6b, 2026-12-27). The second arm is a REGISTRY now, not a
list: a label posse reads back off a bead is a `Route`, a `Route` comes only
from a registered arm, and getting one registers the label, so there is
nothing to keep in step by hand (`internal/posse/labelroute.go`). The
refusal is still `freezeRoutes` and still names WHERE; only the membership
moved. A reader who comes here looking for `freezeRoutedLabels` should read
that file.

One sentence of the Realized note above was also wrong and is corrected in
it: the coordinator arm was argued on `question`, and `question` is not a
coordinator label in this shop — the coordinator's `labels:` here is
`[orchestration, ops]`, so `question` was accepted with the arm and without
it. The arm stands on `orchestration`, which only she carries, and
`freezeRoutingPID`'s comment says so. The note's "MEASURED: re-introducing the exclusion reds one test and
nothing else" was true of the test as written then, which asserted on
`question`; that assertion was green with the exclusion restored once the code
arm existed, so it is written on `triage` now and the mutation re-MEASURED
(docs/notes.d/ranger-base-r2l4r.md).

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

*Realized 2026-12-26 (ranger-base-6moz5), `internal/posse/freezegate.go`
(`FreezeScope.FrozenBy`) with `Bd.Lineage` as the one read behind it, and one
clause of the paragraph above read WIDER than it is written:* "if a parent
cannot be read" is realized as "if the lineage cannot be resolved", which is
three readings and not one. A named parent the read did not hold is the
written case. The other two are the same question asked earlier: the bead's
OWN row absent from a read that otherwise worked — posse then cannot know
whether it has a parent at all — and the store's read failing outright, which
holds every bead from that store and reports it as ONE line for the store
rather than one per bead. Each is a SKIP on D3's own terms, nothing is
written and nothing latches. The widening is what makes an EMPTY lineage read
fail closed, which is why `Bd.Lineage` deliberately does not take ADR 0071
D2's empty-read discriminator: the predicate already answers that case
harder than the discriminator could. Holding a whole store's queue is the
expensive half and it is bounded twice — it costs nothing unless a freeze is
in force, and a freeze in force is a human having said "dispatch nothing for
X", so when posse cannot tell whether a bead is in that scope, honouring the
stop is the only reading that cannot reproduce this ADR's Context.

Two things the paragraph implies and does not say, both settled here. A bead
with two parents, one carrying a frozen label and one the read did not hold,
is FROZEN under that label and not held as unknown: the answer is already
settled and the unresolved parent could only have settled it the same way. And
a bead carrying two frozen labels is named by the first in `ReadFreezes`'
order, so two renderings of one shop cannot disagree about which freeze is
holding it.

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

*Realized 2026-12-26 (ranger-base-wpiwa), `internal/posse/verifyafter.go` —
`verifyRoundGroups` partitioning on (round, frozen set) and `fileVerifyBead`
appending the set, with `FreezeScope.FrozenLabels` as the one reading.* Three
things the paragraph implies and does not say, all settled here.

The key is the SET and not a label. Two freezes in force make three scopes out
of two labels — A, B, and both — and a close under both shares a bead only
with another close under both, because a bead labelled A and B is held by a
thaw of neither until both are lifted. The set is rendered in `ReadFreezes`'
order rather than the bead's, for D3's own reason one level up: a group is a
rendering, and two renderings of one shop must not disagree about which group
a close is in.

It reads the close's OWN labels and not D3's predicate, which is what "a close
that carries a frozen label" says and also what the chain needs. A verify bead
filed from a frozen close is ALREADY frozen by one hop; what it is not is
labelled, and the next hop is where that costs — the verifier's finding is
filed `discovered-from:<verify bead>`, so without D4 it sits two hops from the
labelled close and D3 is one hop, never transitive. D4 is therefore not
belt-and-braces over D3: it is the link, and the grouping exists because a
batch mixing a frozen close with an unfrozen one could carry the label no way
round — labelling it freezes the unfrozen close's verification, not labelling
it breaks the chain. Reading `FrozenBy` here instead would also put a `bd list
--all --json` inside the launcher lock verify-after holds, which D5 prices for
the fire loop and not for this.

**The residual is one generation further down, and it is accepted here rather
than left to be found.** A FINDING is frozen by inheritance and carries no
label of its own, so when a seat that was already running closes it,
verify-after sees a close with no frozen label and the verify bead for THAT
close is neither labelled nor frozen. It is the Consequences section's "seats
already running keep running" read one hop later, and the cost is one more hop
before a human sees the stop, not a seat hired — the finding's own fix was
already frozen when it was filed. The gentler half of D5 applies: nothing
latches, and a label added by hand to any bead in that chain restores it for
every bead below.

Two surfaces say so where they already said something, and neither says
anything on a pass that froze nothing: the held-partial-batch line names the
freeze, because each group holds its own tail and two groups would otherwise
print one repo's line twice, and the filed line carries a clause naming the
stop the new bead was born under. `docs/notes.d/ranger-base-wpiwa.md` has the
mutation check.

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

*Realized 2026-12-26 (ranger-base-6moz5), the GATE half only — the governance
row and the G3 skip are ranger-base-u7cmj's.* Three readings of "per pass"
were settled by where the gate went, and all three say the same thing: the
reading lives in `fireLoop`, which is the one choke point both the fire pass
and every refill run (ADR 0011 §5's launch share is realized there for the
same reason). So a freeze set while a rolling `--watch` Run is gathering holds
the NEXT refill rather than waiting for the next pass, which is what every
other brake in that path does; the lineage read is once per store per fire
pass, not once per bead; and inside a refill the per-label lines go into that
refill's tally instead of onto the log, because a settle-triggered refill
would otherwise repeat them at every settle for the whole life of a watch
(ADR 0028 §1, refillreport.go).

The gate sits ABOVE §5's class deferral and not merely beside the question
skip, which the bead names and this paragraph did not: a bead the shop is not
allowed to hire for must charge no budget class, or a frozen bead defers
against the allotment of the class it would have been hired under and the
pass reports a share it never spent.

The summary prints for a freeze that held NOTHING too, count and all —
`frozen: 0 bead(s) under X`. A freeze in force is a standing stop an operator
may well have forgotten, and a pass that said nothing about it reads as "the
freeze is off", which is this ADR's Context one more time. And D1's deferred
clause lands here with the predicate it needed: bare `posse freeze` prints the
count of open beads each freeze holds (`FreezeOpenCounts`), asked of the gate's
own predicate rather than derived a second time, and printed as "unreadable"
rather than short when any configured store did not answer.

Two numbers in this ADR moved between the design and the gate, both
re-MEASURED 2026-12-26 on this box over the live store (4,658 beads, 17 MB of
`bd list --all --json`). The edge-type row is short: there are FIVE types, not
three — discovered-from 5,289, blocks 676, related 3, blocked-by 1, caused-by
1, parent-child still 0 — so the filter is realized as a whitelist of the one
edge D3 asks about rather than an exclusion of `blocks`, which would have
followed three types nobody had decided about. And the read's price is about a
second rather than 0.32s: 1.02s, 1.10s then 1.46s at a one-minute load average
of 26-27 with two sibling suites running, 0.86s at a lower load. Still one fork
per fire pass while a freeze is in force and nothing when none is.

The gate's own effect on today's store is in
docs/notes.d/ranger-base-6moz5.md: 120 open beads, 41 held by the one-hop rule,
40 of them already labelled by the hand sweep and ONE inherited — the mechanism
paying for itself with no seat copying anything — against the 3 further beads a
transitive walk would have taken, which reproduces this ADR's own rejection
figure three weeks later. The hand sweep's two labels are routed by no PID, so
`posse freeze <label> "<why>"` takes either as typed: the hand-built freeze can
be replaced in one command per label, which is the Consequences section's
"one-time job". This paragraph does not name them, for the reason the design
bead named neither sibling repository — a freeze label spells the scope it was
armed for, and the scope here is a repository whose name this public tree does
not carry (AGENTS.md, "a finding in ANOTHER repository").

**D6 — Every bead carries one repo label, and posse's own filers carry it
too (amended 2026-12-26, ranger-base-73hl5, on the operator's ruling that
beads are grouped by repository with one label each).** The repo label is
what a freeze is armed on, so D2's refusal decides its spelling: the repo's
directory name under `~/src`, or `<name>-repo` when `posse freeze` would
refuse that name. MEASURED 2026-12-26: one of this box's repo directory
names is already a routing label on five PIDs, so the exception is used and
is not hypothetical. The rule for seats is in AGENTS.md. It does not reach
the seats that work in other repositories, so the work prompt carries it as
well (D6c).

The Consequences below said "arming is a judgment, but only once". With
repo labels on every bead it should be no judgment at all, and three posse
writers are what still stand in the way. MEASURED 2026-12-26 over the live
store, hours after the live beads were labelled: 12 of 30 open beads carried
no repo label, and 6 of those 12 were verify beads. Every `bd.Create` call in
internal/posse (eleven, in eight files) stamps only its own class label.

- **D6a — a scope label is a label `posse freeze` would accept**, which
  means one carried by no PID and read by no posse code (D2 as amended by
  ranger-base-r2l4r). posse cannot tell a repo label from the few other
  labels nobody routes on, and it does not need to: copying those other
  labels is harmless, while copying a routing label would move the bead to
  another lane. So the predicate a filer copies by is D2's refusal, run
  the other way round, and there is no second list. Filers that have a
  source bead copy its scope labels onto the bead they file. These are
  merge-blocked (closeddirty.go, dispatch.go), the settle escalations
  (settleopen.go, and verifyafter.go's chain stop) and the verify bead.
  Filers with no source bead stamp the repo label of the directory whose
  state they report: ci-watch, landed health, landed file and wall-watch.
  That label is the directory's base name, with D6's `-repo` rule applied
  by the same predicate.

  *Amended 2026-12-28 (ranger-base-wfd25): "a label `posse freeze` would
  accept" is BOTH of that verb's refusals, and the copy set ran only one of
  them.* `posse freeze` refuses on two counts, in this order: the label is not
  a name token (`ValidFreezeLabel` — the label becomes a path element), and
  something routes it (`freezeRoutes`). `BeadLabels.Scope` asked only the
  second, so a label bd accepts and the verb does not came back as scope.
  `RepoLabel`, D6a's other half, has asked both since it landed — which is the
  disagreement: one half of one decision said a path-shaped name is no label
  and the other copied it.

  MEASURED 2026-12-28 over this box's store, 4,816 beads and 59 distinct
  labels: six labels fail the token check and five of those are live scope
  spellings. bd accepts a label holding a SPACE, and `-l "code debt"` is how
  one is filed. The harm is D6c's, because D6c renders a scope label as a
  literal `-l <label>` into a `bd create` a persona is told to type: a seat
  reading `-l code debt` files a bead labelled `code` — the developer lane —
  with a stray positional `debt` and no repo label at all. That is D6's own
  leak arriving through the text that teaches the rule, and the richer reading
  is the same one: the label comes from a store any seat can write, and the
  work prompt is posse's trusted framing.

  Such a label is DROPPED and not quoted. Quoting would keep a label no freeze
  can be armed on, which is no scope however the argv spells it, and dropping
  is what `RepoLabel` already answers for a repository whose directory name is
  not a token. The predicate is spelled once now (`freezeAccepts`,
  `internal/posse/freeze.go`), and `WriteFreeze` still spells its two refusals
  itself because each prints a different reason — the agreement between the
  verb and the predicate is held by a test rather than by a comment. One
  divergence is deliberate and pinned: the verb trims its argument, the
  predicate does not, because every caller has trimmed and a predicate that
  trimmed would call `"  posse  "` acceptable when that is not the string a
  filer would copy. `docs/notes.d/ranger-base-wfd25.md` has the eight
  mutations.

  Residual, named here because the measurement found it: a repository whose
  directory name is not a name token had no repo-label spelling at all under
  D6 — the `-repo` suffix cannot fix a bad character, so both spellings are
  refused, `RepoLabel` answers `""`, and as of this amendment `Scope` drops a
  hand-filed one as well. Its beads therefore carried nothing `posse freeze`
  can be armed on and its seats were taught no repo label. One such label is
  live on this box's store today. What spelling such a repository gets was
  D6's to decide and not this bead's: it was filed as ranger-base-17ajg and
  **D6d answers it** — the name is folded to a token first and D6's routing
  rule then runs on the fold. D6d is a derivation from a DIRECTORY name, so
  it does not reach a label filed by hand: a hand-filed non-token label is
  still no scope, which is this amendment's rule and stands.
- **D6b — verify-after groups by scope set, not by frozen set.** D4
  partitions closes by the frozen labels they carry. Here the partition
  key is the scope labels, and the verify bead carries them whether or not
  a freeze is in force. The frozen set is a subset of the scope set, so D4
  is a special case of this. Without D6b, a verify bead filed before a
  freeze carries no label: D3 freezes it through its parents, but the
  findings filed from it are two hops from the label, so they leak. That is
  the incident again, and the arming judgment exists only to cover it.

  *Realized 2026-12-28 (ranger-base-ela93), `internal/posse/verifyafter.go` —
  `verifyRoundGroups` partitioning on (round, scope set, frozen set) and
  `fileVerifyBead` putting the group's labels on the bead through
  `labelsWith`, with `BeadLabels.ScopeSet` as the one reading.* Three things
  the paragraph implies and does not say.

  The scope set is SORTED, where D4's frozen set got its order from
  `ReadFreezes`. The source here is the bead itself, so there is no sorted
  reading to borrow and the sort is explicit — and it is the same argument D4
  made: a group is a rendering, and two closes carrying one set in opposite
  orders must not become two verify beads decided by whichever order bd
  listed. `ReadFreezes` is sorted by label too, so the two orders agree on the
  frozen subset and every D4 arm reads unchanged. `Scope` keeps the bead's own
  order and is untouched, because D6a's four filers each copy onto one bead,
  where there is no set for two readings to disagree about.

  The frozen set is STILL HALF THE KEY, beside the scope set, because the
  subset claim above is a property of how a freeze is armed and not an
  invariant: `posse freeze` refuses a routing label (D2), so a frozen label is
  a scope label — but a freeze file written past that refusal is a frozen
  label that routes, and `Scope` drops it. Keying on both means D6b never
  narrows D4's promise, and on every freeze the verb would accept the two
  halves name the same partition and the key is the same key.

  The held-partial-batch line names the SCOPE as well, for D4's own reason one
  key out: each group holds its own tail, one beads store serves several
  repositories — this ADR's own incident had 173 in-scope beads in one store
  and one `Dir` — so without it the pass prints one repo's line once per
  repository with nothing saying which is which. It names only what the frozen
  clause does not, so a group whose scope set is exactly its frozen set reads
  as it read before D6b. The FILED line is unchanged: the stop is news and the
  repo label is not, and it is on the bead either way.
  `docs/notes.d/ranger-base-ela93.md` has the mutation check.

- **D6c — the work prompt renders the bead's scope labels into every `bd
  create` it teaches** (SPIKE, ASK, HANDOFF), as literal `-l` flags. This
  makes "a finding takes that bead's repo label" something the seat copies
  rather than something it has to remember. If the bead carries no scope
  label, the prompt renders nothing extra.

  *Realized 2026-12-28 (ranger-base-egech), `internal/posse/dispatch.go` —
  `scopeFlags` rendering the flags, `EscalationLadder` taking the scope
  beside the id, operator and class, and `PromptContext.Scope` carrying
  `BeadLabels.Scope`'s answer from `promptContext`, which is the one layer
  with the `*App` the roster and config arms read.* Three things the
  paragraph implies and does not say.

  The flags go IMMEDIATELY AFTER the last `-l` each rung already spells, not
  at the end of the command: `-l <runner's lane> -l posse`,
  `-l question -l posse -a opuser`,
  `-l <their label> -l posse --deps discovered-from:<id>`. That is
  `labelsWith`'s own "scope last" rule — the ordinary filing's label list
  unchanged byte for byte in front of the scope — read one layer out, where
  the argv is typed by a persona rather than built by posse. ASK's `-a`
  follows the flags because an assignee is not a label, and HANDOFF's
  `--deps` stays last because the Provenance caveat below the ladder is
  about the end of that line.

  It renders `Scope` and NOT `ScopeSet`. A rung files one bead, which is the
  venue Scope is declared for: there is no group whose two orderings could
  disagree, and the prompt head printed `labels:` in the bead's own order a
  few lines above, so a sorted flag list would read as a second and
  different set of the same bead's labels. What it does borrow from the
  filing side is the DEDUPE — `scopeFlags` normalizes through `labelsWith`
  with a nil base — so "what a filer's label list may hold" is one rule for
  posse's filers and for a persona's argv alike, and a bead carrying one
  label twice is not taught as `-l posse -l posse`.

  The three rungs that file NOTHING stay flagless, and that is pinned rather
  than left to the code's shape: NOTE, ASSUME and REFUSE name no `bd create`
  at all, so a scope flag on one of them would be teaching a command that
  does not exist. The existing argv pins were UPDATED rather than loosened —
  `TestEscalationLadderClassFlagsSpikeAndAsk` renders both forms of all four
  classes and `TestEscalationLadderHandoffFilesToTheLane` both forms of the
  lane's — because a `Contains` that knows only the unscoped form passes on a
  rung that renders the flag in the wrong place, which is mutation 3 of the
  seven in `docs/notes.d/ranger-base-egech.md`.

- **D6d — a directory name that is no label token is FOLDED first, then D6's
  rule runs on the fold** (amended 2026-12-28, ranger-base-17ajg). D6's
  `-repo` exception answers D2's ROUTING refusal and nothing else. D2 also
  refuses a label that is not a token (`ValidFreezeLabel`, the `ValidName`
  shape, because the label becomes the file name `state/freeze/<label>.yaml`,
  D1). Appending `-repo` adds only allowed characters, and only at the end, so
  it repairs neither a bad first character nor a bad character in the middle.
  A directory named `my.repo` therefore had NO spelling: `RepoLabel` answered
  `""`, `BeadLabels.Scope` drops a hand-filed `my.repo` (ranger-base-wfd25),
  and that repository's beads carried nothing a freeze could be armed on.
  That is this ADR's own incident, kept open for one class of name.

  The spelling, in order. (1) A name that is already a token is used as it
  is, so no existing label changes. (2) Otherwise, every maximal run of
  characters outside `[A-Za-z0-9_-]` becomes one `-`, and `-` is then trimmed
  from both ends: `my.repo` becomes `my-repo`, and `.dotfiles` becomes
  `dotfiles`. (3) D6's routing rule runs on the result unchanged: the fold,
  else `<fold>-repo`, else nothing. (4) A fold that comes out empty answers
  `""`, as today. A seat can apply the rule by hand, which an alias in config
  could not offer, and it gives the same answer on every box and from every
  filer. AGENTS.md's filing rule states it in the same words as `RepoLabel`,
  and `repoLabelSuffix`'s comment already ties the two together.

  **A collision fails SAFE, and that is why a lossy fold is acceptable.** Two
  directories can fold to one label (`a.b` and `a-b`, or `.dotfiles` and
  `dotfiles`). A freeze armed on that label then holds both repositories'
  beads. That is too much pause, and `posse freeze`'s held count shows it.
  It is never a leak. Missing a label is the unsafe failure, and that is the
  failure the fold removes. MEASURED 2026-12-28 on this box: 62 directories
  under `~/src`, one of them not a token, and no fold collides with another
  directory's name. Over the store (4,816 beads, 59 distinct labels), one
  repository-named non-token label is live, on 1 bead. It needs a one-time
  relabel to its fold once this lands, and ranger-base-17ajg names which bead.

  *Rejected.* **Widen `ValidFreezeLabel`**: the label is a path element (D1),
  and the token shape is what keeps `.`, `..`, a hidden file and a leading
  `-` out of `state/freeze/` and out of every argv the label is typed back
  into. **A config alias (directory → label)**: an empty config is where the
  leak lives, because the alias only exists after somebody notices the
  missing label, which is the arming judgment this ADR set out to remove. It
  also makes a seat's spelling depend on instance config the seat cannot
  read, and it needs a new config arm with its own ADR 0103 review. It stays
  the exit hatch: if a collision is ever MEASURED to over-hold work somebody
  needed, an alias that overrides the fold for one directory is the remedy,
  and it holds no state hostage, because removing it gives the fold back.
  **Accept it as a residual**: this costs as much as the fold's four lines,
  leaves the class unlabelled forever, and makes AGENTS.md teach a rule with
  a hole in it. **Fold every name, tokens included** (trimming `foo-` to
  `foo`, say): it changes labels that are live today and strands any freeze
  armed on them, which buys nothing.

Residual: D6a inherits the gap in ranger-base-u376z. A routing label that
posse code adds tomorrow, and that nobody puts in D2's table, would pass as
a scope label, so a filer would copy it and move the copied bead to another
lane. Today it would only let a freeze be armed on that label. With D6a in
place the same gap becomes a misroute, which is a reason to close u376z
before D6a lands, and the reason D6a's bead is blocked on it.
*Decided 2026-12-26 (ranger-base-u376z), in ADR 0103:* the table is no longer
a census. A label posse reads back is a `Route`, and a `Route` can only be
built by a registered arm, so membership comes from how routes are
constructed. D6a's copy set is `BeadLabels.Scope()`. That decision also found
a member the hand table had missed, the `tier_by_label:` config arm.
*Amended 2026-12-28 (ranger-base-as7x8):* and the inversion itself left one
more, found the day D6a's filers landed — a label posse reads back by a
PREFIX, which no arm of ADR 0103 D2 as accepted could express, so `tier:<x>`
passed as a scope label and the copy changed the tier its bead's seat was
hired at. ADR 0103 D2 grew a fifth, prefix arm; the refusal and the copy set
still read one derivation.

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
  freeze that mixes scope, which is left to the arming judgment. And, since
  D4 landed, the verify bead for a close that was frozen only by INHERITANCE
  — a finding carries no label of its own, so when a seat already running
  closes it, verify-after has no label to copy (D4's Realized note). Each of
  these is smaller than what the hand sweep has to catch today.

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
| 2026-12-26 | ranger-base-6moz5 | D3 and D5's GATE implemented (`internal/posse/freezegate.go`, `Bd.Lineage`, the fire loop above §5's class deferral, `LaunchBead`'s refusal), D1's deferred count landed with it, and D3's "a parent cannot be read" realized as the three unresolved readings — see both Realized notes; docs/notes.d/ranger-base-6moz5.md has the mutation check |
| 2026-12-26 | ranger-base-wpiwa | D4 implemented (`verifyRoundGroups` partitions on the frozen SET beside the round, `fileVerifyBead` appends it, `FreezeScope.FrozenLabels` is the one reading) — see the Realized note for why it reads the close's own labels and not D3's predicate, and for the one-generation residual it accepts; docs/notes.d/ranger-base-wpiwa.md has the mutation check |
| 2026-12-26 | ranger-base-73hl5 | D6 added on the operator's repo-label ruling: the label's spelling and its `-repo` exception, scope labels as D2's predicate run the other way round (D6a), verify-after grouping by scope set (D6b, which generalises D4), and the work prompt rendering scope labels into each `bd create` it teaches (D6c); the AGENTS.md filing rule landed with it |
| 2026-12-26 | ranger-base-r2l4r | D2 AMENDED: "must not appear in any agent's `labels:`" widened to "this shop must not route or classify on it", because five such labels (`question`, `risk`, `debt`, `project`, `vuln-private`, plus `ci-red` unprobed) are carried by no PID and were being accepted — see D2's Amended note, which also corrects the Realized note's coordinator sentence; docs/notes.d/ranger-base-r2l4r.md has the readings and the mutation check |
| 2026-12-26 | ranger-base-u376z | D2/D6a membership residual decided by ADR 0103 (labels read back are `Route` values built only by registered arms; the pin makes `BeadLabels` the boundary); the hand table was found missing the `tier_by_label:` arm |
| 2026-12-28 | ranger-base-1kklf | D6a implemented over the ten non-verify `bd.Create` sites: `RepoLabel` and `labelsWith` beside `BeadLabels.Scope` in `internal/posse/labelroute.go` (not `freeze.go` — ADR 0103 moved the predicate to the registry's own file), the four source-bead filers copying `Scope` and the four repo filers stamping `RepoLabel`. Three things worth naming. `RepoLabel` resolves the directory to its REPO first (`repoRootOfTree`), because D6a's "the directory's base name" is the seat and not the repository for wall-watch, whose dir is a session worktree. It answers `""` rather than a label it cannot stand behind — a base that is no label token, and a base whose `-repo` form routes as well — and a filer that gets `""` files what it filed before. And wall-watch's label is resolved by the LAUNCH and passed on the sidecar's argv (`--repo-label`, carried into the per-seat record for the dispatch backstop), because that process reads no config and `RepoLabel` needs an `*App`. The eleventh site is the verify bead, which is D6b's (ranger-base-ela93); the residual that a filer added tomorrow is held to none of this is ranger-base-d86f7. docs/notes.d/ranger-base-1kklf.md has the seven mutations |
| 2026-12-28 | ranger-base-ela93 | D6b implemented, and with it the eleventh `bd.Create` site: `verifyRoundGroups` partitions on (round, scope SET, frozen set) and `fileVerifyBead` puts the group's labels on the bead through `labelsWith`, with `BeadLabels.ScopeSet` — `Scope` sorted and deduped — as the one reading. See the Realized note for why the set is sorted where D4's came pre-sorted from `ReadFreezes`, why the frozen set is still half the key (a freeze armed past D2's refusal is a frozen label `Scope` drops), and why the held-batch line names the scope but the filed line does not. The residual it found is ranger-base-as7x8: `tier:<x>` is read back by a PREFIX rule and a `Route` is a label equality, so `ScopeSet` copies one and all five of D6a's filers do — 1 bead of 4,808 carries such a label. docs/notes.d/ranger-base-ela93.md has the twelve mutations |
| 2026-12-28 | ranger-base-egech | D6c implemented, which is the twelfth filer and the first that is a person: `scopeFlags` in `internal/posse/dispatch.go` renders `BeadLabels.Scope`'s answer as the `-l` flags the SPIKE, ASK and HANDOFF rungs teach, carried from `promptContext` on `PromptContext.Scope`. See the Realized note for why the flags land after the last `-l` each rung already spells rather than at the end of the line, why it is `Scope` and not `ScopeSet` where D6b took the sort, and why the dedupe comes from `labelsWith` with a nil base. It inherits ranger-base-as7x8 as a sixth consumer — a bead carrying `tier:<x>` has that prefix taught as a flag too — and the prompt is the one copy of the rule a seat in another repository can read at all, since those seats read their own AGENTS.md and never posse's. docs/notes.d/ranger-base-egech.md has the seven mutations |
| 2026-12-28 | ranger-base-d86f7 | D6a's residual closed — a filer added TOMORROW is held to the composition: `internal/treepins/bdnewlabels_qa_test.go` grades every `BdNew` composite literal in this module's non-test Go against four clauses (it has a `Labels:` field; the value is a DIRECT `labelsWith` call; the call carries at least one scope argument; and outside package `posse` the literal is itself the finding, `labelsWith` being unexported). Parse-only and build-constraint-blind, so a filer in a `_darwin.go` file or behind a `//go:build` arm is read on any box, and the file set is discovered, which puts it inside `make treepins-check` with nothing to register (ADR 0098). Two things worth naming. Clause (3) exists because `labelsWith(labelsOf(MyLabel))` returns exactly what the defect returns, so a pin reading the callee alone would wave the defect through under its own name. And `fileVerifyBead` now spells the call IN the literal rather than composing into a local three lines above it — one line in `internal/posse/verifyafter.go` — because the census that can read the local needs a dataflow walk with a residual, and the census that cannot needs an exemption naming that one function, which moves the drift instead of removing it (ADR 0098 D4). docs/notes.d/ranger-base-d86f7.md has the ten mutations |
| 2026-12-28 | ranger-base-17ajg | D6d added: a repository directory name that is no label token (`my.repo`) had no spelling under D6, because `-repo` answers only the routing refusal. Such a name is now folded first (each run of non-token characters becomes one `-`, then `-` is trimmed from both ends), and D6's routing rule runs on the fold. A token name is unchanged. A fold collision over-holds and never leaks. A config alias is rejected and kept as the exit hatch. Implementation is the `-l code` bead named in ranger-base-17ajg's closing comment |
| 2026-12-28 | ranger-base-wfd25 | D6a amended — "a label `posse freeze` would accept" is BOTH of that verb's refusals, and `BeadLabels.Scope` ran only the routing one: `freezeAccepts` in `internal/posse/freeze.go` spells the token check and the routing check once, in `WriteFreeze`'s order, and `Scope` and `RepoLabel` — D6a's two halves, which until now disagreed about whether a path-shaped name is a label — both read it. MEASURED over this box's store (4,816 beads, 59 labels): six labels fail the token check, five of them live scope spellings, because bd accepts a label holding a SPACE. The harm was D6c's, since a scope label is rendered as a literal `-l <label>` into a `bd create` a persona types: `-l code debt` files a bead labelled `code` with a stray positional and no repo label, which is D6's leak arriving through the text that teaches the rule. Dropped and not quoted — a label no freeze can be armed on is no scope whatever the argv does with it. Three things worth naming. The agreement between the predicate and the verb is held by a test, because `WriteFreeze` still spells its two refusals itself (each prints a different reason), and the one deliberate divergence — the verb trims, the predicate does not — is pinned rather than left silent. The prefix arm (ranger-base-as7x8) keeps one of its two reasons: `Scope` no longer reaches it for `tier:`, whose ':' the token check refuses first, so its pin moved down to `freezeRoutes` itself, where a prefix spelled in freeze-able characters would still be the only thing that caught it. And the measurement found D6's residual, filed as ranger-base-17ajg and answered by D6d in the row above: a repository whose directory name is not a token had no spelling under D6 at all, because `-repo` cannot fix a bad character. docs/notes.d/ranger-base-wfd25.md has the eight mutations |
| 2026-12-28 | ranger-base-w1fvh | ranger-base-d86f7's pin escaped, and clause (5) closes it: all four clauses key on `*ast.CompositeLit`, so `var n BdNew` followed by `n.Labels = labelsOf(MyLabel)` passed every one of them by never being graded — it constructs its own `BdNew` and calls `Bd.Create` like all eleven live filers, so the stated residual ("handed a `BdNew` it did not construct", "reaching bd by argv") does not reach it. The clause reads the identifier's POSITION instead of its construction: every `BdNew` identifier in a non-test file is the type's own declaration, a signature, or the type of a composite literal, and anything else is the finding. That is today's tree read mechanically (MEASURED 2026-12-28: five non-literal mentions — the declaration, two signatures, two comments), so it is vacuous today and needs no exemption table (ADR 0098 D4). Reading the position is also what reaches `new(BdNew)` and the `[]BdNew` of a slice whose elements elide their type, which `bnlIsBdNew` cannot see at all. A signature stays allowed on purpose: being handed one is d86f7's residual as written. docs/notes.d/ranger-base-w1fvh.md has the four mutations and the eight new self-test cases |
