# CHANGELOG

Notable changes, newest first, one section per release. Write these for
someone deciding whether to upgrade, not for the person who wrote the fix.

A release's section is what `.github/workflows/release.yml` puts at the TOP of
that release's notes on GitHub, above the generated commit list —
`scripts/release-notes.sh` is the reader, `make release-notes VERSION=vX.Y.Z`
prints exactly what will be prepended. Renaming `## Unreleased` to the version
being cut is a precondition of the tag; see `docs/runbooks/release.md`.

## v0.6.0

*2026-12-28. A feature release two months after v0.5.3: 1,092 commits on
`main` and 31 new ADRs (0075-0105), led by Rex, the Linux cage, and the
landing gates.*

**At a glance.** This release lets a crew run unattended on an always-on
Linux host. It also makes a seat's work harder to land broken or leaky. The
detailed entries below cover the most recent changes; this summary covers the
release as a whole, and each item names the ADR that holds the detail.

- **Rex is a second multiplexer, in beta** (ADRs 0076, 0080). Set
  `multiplexer: rex` on a home and its seats run as Rex sessions, with the
  runtime reporting its own state instead of herdr reading the screen.
  claude, codex and grok report; bob stays on herdr. herdr remains the
  default, and the cockpit pane remains herdr's.
- **Seats on Linux run inside an enforced file wall.** The `seatbelt` cage
  tier now has a Linux implementation built on bubblewrap (`bwrap`), and
  `posse gates <persona>` prints it as `seatbelt (bwrap)` (ADRs 0095-0100).
  **A file-shaped deny in that wall keeps its own name**: such an entry used
  to be resolved through a link at the name, so the name itself was covered by
  nothing. Both renderers refuse a launch that finds one there (entry below).
- **The dispatch loop runs as a service.** `posse systemd` prints the loop as
  a systemd user unit for a home, and it never runs `systemctl` itself.
- **Landings are judged.** A replayed landing runs the repo's own check and
  may not turn a green base red (ADR 0087). After every landing the landed
  tree is read again, and a red is filed as one bead naming the landings in
  the window (ADR 0088). A landing that adds a credential-shaped string is
  refused (ADR 0101).
- **`posse freeze <label>` and `posse thaw <label>`** pause the beads under
  one label instead of the whole shop. The freeze is inherited one hop down
  `discovered-from` (ADR 0102).
- **`posse upgrade`** installs a pushed commit of posse over the running
  binary once that commit's tests pass, and prints the rollback before it
  swaps (ADR 0092).
- **`posse pulse wait`** gives the coordinator its pulse as a command that
  exits, so nothing is typed into its pane (ADR 0093).

**Upgrading from v0.5.3, two changes you will see without asking for them.**
A persona seat's commits are now authored as `<persona> (posse)`, not as you
(entry below). A seat's environment is typed, not inherited: every variable
posse reads to decide something about a seat is written onto that seat's
launch line, set or explicitly unset (ADR 0077). Several new config keys
appear on the surface; `examples/config.yaml` lists them all.

**Platform scope.** The macOS builds are published, but macOS was outside
this release's test scope.

**Security — a file-shaped deny in a caged seat's wall no longer follows a
link at its own name, and a launch that finds one there refuses.**

*Affected: the file-shaped deny entries themselves arrived during this
release's own work, so no published release carried one — the flaw and its fix
land together, and the fixed version is v0.6.0. Nothing to install beyond
upgrading, and a box that already has a non-regular file at one of those names
is told so on the next launch instead of being walled around it.*

A caged seat's wall denies two kinds of thing on the write side: a directory
subtree, and — new in this release — a single named file. Every deny entry was
resolved to its
real path before it was written out, and that resolution follows a link at the
LAST component too. So where such a name was a symlink, what reached the deny
list was the link's TARGET: the target was denied, and bound read-only over
itself, while the name was covered by nothing. It stayed a link inside a
directory the seat writes, which the seat could repoint or replace, and which
an uncaged reader of that file would follow to wherever it pointed. The names
this can reach are the ones that are legitimately ABSENT when the wall is
rendered, because an absent name is one a seat can create — which is why "carved
read-only once present" was not, on its own, a property that took hold.

The repair is one rule rather than one per deny entry. When a deny's own
directory is inside the seat's write set, the deny **keeps the leaf's name**
instead of resolving through it; and both renderers — `bwrap` on Linux,
seatbelt on macOS — then REFUSE the launch when a kept name is a symlink (live
or dangling), a directory, or anything else that is not a regular file. The
refusal names the remedy: remove it on the host and relaunch. It does not skip
the entry, because a skip would leave the name exactly as writable as the bug
did. A link an operator put at a path *outside* the seat's write set is still
followed and its target still denied, as it always was, so nothing changes for
a deny you placed yourself. The same check is made one layer earlier in the
producer for a runtime database the wall carves read-only only when it is
present: a non-regular file at that name is an error there, and the carve
covers nothing rather than naming whatever the link pointed at.

**Known limit, stated rather than left to be found.** The check runs at render
time, so a name planted between the render and the mount by another process
sharing that directory is not covered. That is the same race ADR 0100 D1
prices for every look-then-mount in the render, and it is not widened here.

**How it is held.** One subtest per producer of a file-shaped deny, each with a
regular-file control that must still render, a link and a dangling link that
must refuse both renders, and the negative case that must NOT refuse. The arms
that are not about links carry witnesses of their own — a directory and a FIFO
at the name, and a status call that fails for a reason other than
not-exist — each MEASURED surviving a mutant that turned the refusal back into
a silent skip, which is what a correct-but-unwitnessed guard looks like from
the outside. Related: the live pin over that runtime database now FAILS rather
than abstaining when a host that *has* the runtime leaves nothing at the
expected name, which was the one case it existed to catch and the one case it
used to skip. `docs/notes.d/ranger-base-fo1vb.md`,
`docs/notes.d/ranger-base-mwdaq.md`, `docs/notes.d/ranger-base-z54g4.md` and
`docs/notes.d/ranger-base-w1fvh.md` carry the measurements.

**`make test` peaks at a quarter of the memory it did, and the suite now says
what the box has left before it starts.**

*A Makefile change and two diagnostic lines. Nothing about what is tested
changes; if you build from source on a shared machine, what that costs does.*

Two full suites at once could leave a 27 GiB box with a couple of hundred MB
available, with the runtime reaping background processes for memory pressure
while the box-wide suite queue was working exactly as designed. What the queue
was admitting was 8.5-9.1 GB **per suite held in one process** — the `go test`
driver itself, anonymous heap, with every test binary already exited and no
child alive to attribute it to.

It is the test cache. cmd/go writes a testlog — one line per file operation —
so it can later decide whether a cached result is still valid, and loading that
file to hash it and re-check its entries is what balloons. So a package whose
result was CACHED paid in full: the fast path was the expensive one. The
largest of those logs here was 2.9 GB, 98.5% of it file-status lines, and the
same log is billed a second time as a multi-gigabyte temp-directory holder in
any work dir a killed run left behind and a third time as build-cache bulk.

Every suite-shaped line in the Makefile carries `-count=1` now, which was
already on most of them; with it, cmd/go passes no testlog path at all, so
nothing is written, nothing is stored, and there is no cached entry to
validate. MEASURED on a 16-core development box: **281s and a 2,095 MB peak
against 786-1,031s
and 8.9-11.4 GB** — and the fast run tested *more* than the slow one, which had
the large package cached. Three bounds that were asked for first are measured
and rejected in `docs/notes.d/ranger-base-vqcsv.md`: `go test -p` cannot reach
a peak whose process has no children, a hard memory cap turns a legitimate
8.7 GB into a killed suite, and sizing the queue from total memory would have
been a mechanism built against a number that stopped existing.

Beside it, two diagnostics, because this condition reports itself as nothing —
a full filesystem is ~80 unrelated test failures, a full box is a missing
process and a green suite. `scripts/test-times.sh` prints available-of-total
memory before the packages run and warns under a floor of one suite's measured
peak times the two slots the queue hands out; on a platform with no equivalent
reading it prints a sentence rather than a number nobody has validated against
a real reaping. And its disk-quota epilogue censuses the whole temp directory
instead of one glob of its own trees: the holder it used to name accounted for
about 2 MB of the 9 GB actually in use, so it now names a killed `go test` work
dir as the other recurring holder, with the five readings that tell a live one
from a dead one and why no single reading is enough, and it says that a failing
run's own work dirs come back when it exits — a census taken before that blames
bytes about to be released. Both warn, neither fails, and neither decides: what
to stop on a shared box is the operator's call, because the biggest process on
it belongs to somebody else's seat and nothing inside it says whose.

**`posse dispatch --watch` no longer reads a repository's whole bead history
into memory on every pass.**

*Bug fix, nothing to configure. It reaches any home whose configured repo has
accumulated commits to its bead store — which is every home, eventually.*

The bead-loss census runs once per configured repo per pass, over `git log -p`
of `.beads/issues.jsonl`, and it read that whole output into one buffer. The
trap is that the output's size is the HISTORY's and not the store's: each
commit's diff is the lines the last sync restamped, so the output grows with
every commit forever while the file itself stays roughly flat. MEASURED over a
41 MB store with 2,285 commits touching it: 767 MB of output, and a growing
buffer doubles, so **2,386,620 kB of peak RSS** for the walk — with the pass
peaking near 3 GB and freeing it again, once a pass. On a box also carrying
seats, that transient is what tipped it into memory pressure.

The census streams now, holding one line at a time: **6,476 kB** over the same
history, the same findings, the same bytes read, about 7s slower because the
scanner's work moved alongside git's instead of after it. Against a live store
the shipped walk reads 66 MB of peak RSS where the old one took 2.33 GB.

Two guards came with it, and both are about what the census is allowed to
*claim*. A line too long to read leaves a PARTIAL census, so the walk now
distinguishes git's own failure — no checkout, no history, a bad range, all of
which mean "no census here" — from a read this process could not finish, which
is shouted about instead of being reported as a count. And the budget is pinned
at the PASS and not only at the walk: a pin whose subject is one census walk
cannot see a retention anywhere else in the pass, and a mutant that had a pass
hold its history for no reason took it to 551 MB with that walk's own pin still
green. A pass as shipped reads 11 MB of heap.

**`posse scorecard` reads each revision's change instead of each revision's
content — 80.6s against 570.1s over a 2,286-revision bead history.**

*Bug fix to a command you type by hand. The same counts come out, and three
edges that used to answer a number now answer "unknown".*

`closed-no-reopen` is computed by walking the git history of the bead store and
counting closed→not-closed transitions per id, because bd's own snapshot
carries no status history. That walk read one whole REVISION at a time —
`git show <sha>:./issues.jsonl` for every sha, each blob read whole and then
copied again as a string. On a 41 MB store over 2,286 revisions that is
**94.2 GB read and re-parsed per `posse scorecard`**, and 219.2 GB allocated.

It is one `git log -p` walk now with a running per-id status map, on the
reasoning that only a line that CHANGED can carry a transition and a changed
line is exactly a `-`/`+` pair in the diff. MEASURED over the same history:
**80.6s against 570.1s, 11.4 MB of heap against 290.8 MB, 1.76 MB allocated
against 219.2 GB — and the same seven reopens over the same seven ids.** That
last column is the equivalence claim checked against a real history with real
merges in it, rather than against a fixture built to agree.

Three edges moved, all toward saying less: a history with fewer than two
revisions still answers *unknown* rather than zero; a read that could not
finish now answers unknown too, where the walk it replaced silently skipped
the revision it could not fetch; and a commit that deletes the census outright
empties the running map, where the old walk kept the previous revision's
content. The scorecard renders an unknown as a ceiling (`N closed, reopens
unknown → ≤N`) rather than as a clean zero, which is the whole contract here: a
read that did not finish is not a measurement. Both guards are pinned now, each
MEASURED surviving its own mutant first — the failure they prevent never looks
like a failure, because a dropped guard prints a plausible number and nothing
on the page says the read was short.

**Which revisions that census reads is a decision now rather than an accident**
(ADR 0105, accepted 2026-12-28). Keeping a merge's net change in view also
turned git's history simplification off, so the streamed walk selects a
revision set the per-revision walk never saw, and a bead reopened only on a
side branch a merge discarded could score a reopen. The answer is that
`closed-no-reopen` counts reopens in the history the repository kept, read
along its main line: a delta walk keeps ONE running map, which models one line
of trees, and over full history interleaved branches stop matching any tree the
repository ever had. The argv change that implements the decision is filed
separately. Every fixture behind the two guards above is linear on purpose
— on a history with no merge the two revision sets are the same — so neither
guard moves when it lands.

**A scope label must be a label `posse freeze` would accept — both halves of
that, not one.**

*ADR 0102 D6a, amended, plus D6d. It changes which labels a filed bead copies
forward and which repository names get a repo label. If every label in your
store is a plain name token, nothing changes.*

`posse freeze <label>` refuses a label on two counts: it is not a name token —
the label becomes a path element — and something already routes it, because a
routing label on a filed bead moves that bead to another lane. "A scope label
is a label `posse freeze` would accept" had two implementations and they asked
different halves of that: the one that copies labels forward from a source bead
asked only whether something routes it, while the one that composes a repo
label from a directory name asked both. MEASURED over a 4,816-bead store with
59 distinct labels: six labels fail the token check, and five of those were live
scope spellings — bd accepts a label holding a space, and `-l "code debt"` is
how one gets filed.

The harm lands where the filer is a PERSON. A scope label is rendered as a
literal ` -l ` plus the label into the `bd create` lines a dispatched seat is
told to type, so a bead carrying `code debt` taught its seat a command that
files on the developer lane with a stray positional and no repo label at all —
a misroute, and a bead outside the freeze's own one-hop sweep, arriving through
the very text that teaches the rule against it. Both implementations read one
predicate now, spelled once, and a label that is not a token is **dropped
rather than quoted**: quoting would preserve a label no freeze can ever be
armed on, which is no scope however the argv spells it. The verb still spells
its two refusals itself, because an operator reading one needs to be told
whether to pick another label or respell this one and a boolean cannot say
which fired; a test keeps the predicate and the verb in agreement rather than
hard-coding a verdict per row, so a third refusal added to the verb reds there.

**And a repository whose directory name is no label token now gets a repo label
instead of none** (D6d). That label is composed from the repository's directory
name, and a name that was not a token used to answer with nothing at all — so
beads about a repository named `my.repo` carried nothing a freeze could be
armed on. The name is folded first: every maximal run of characters outside
`[A-Za-z0-9_-]` becomes ONE `-` — one per run, not one per character — trimmed
at both ends, and the routing rule then runs on the fold, so `my.repo` is
`my-repo` and `code.` is `code-repo`. A name that is already a token is never
folded, trailing dash and all, so no label spelling in an existing store moves.
Two directory names can fold to one label, and a freeze on it then holds both:
too much pause, never a leak.

Two pins that were wrong about what they measured were corrected alongside.
A label carrying a NEWLINE — the worst shape of the same class, since it renders
a whole second command line into a rung a persona is told to type — is dropped
by that same token check, and the test whose subject is what a scope read drops
now asserts it directly instead of leaning on a neighbour that killed the
mutant only as a side effect of comparing two patterns. And the census that
requires every one of posse's own bead filers to carry a scope or repo label
keyed on a composite literal, so a filer that declared its struct and then
assigned the fields one at a time was graded by nothing while filing a bead
with no label at all; it reads the identifier's POSITION now — the type's own
declaration, a signature, or a literal's type, and anything else is itself the
finding — which also catches `new(…)` and a slice whose elements elide their
type, with no exemption table and nothing registered anywhere.

**A dispatch pass that resumes into a session already up now says it is
delivering a prompt and no launch environment.**

*One new line per resume in the dispatch output, and one new key — `env_at:`
— in the session record. Nothing to set, and no change to what any launch
does.*

A session's environment is handed over once, when the session is created, and
no later pass re-renders it. So a bead dispatched into a session that is still
up from an earlier pass runs under every launch-time decision of whatever
posse created that session — the seat's git identity, `BEADS_DIR`, the tool
lists, all of it — however long ago that was and whatever has been installed
since.

That was already true and nothing said so. The only thing distinguishing a
resume from a create in a pass's output was the *absence* of the `creating
session` line, and the seat ledger's own word for a prompt is `launch`, so the
output read `<bead> launched 17:02:07` for a session created six hours
earlier. On this shop that cost two wrong diagnoses of a seat that committed
under the wrong git identity: both went looking at the 17:02 launch, and the
launch was not the one that set the environment.

The resume line names the instant the environment it *is* carrying was
rendered, read from the new `env_at:` key. Sessions already up when you
upgrade carry no such key, and the line says the instant is unrecorded rather
than inventing one.

**What this does not do.** posse cannot read a live session's environment
back, so the line never claims that environment is out of date — it says which
launch it is, and leaves the comparison to you.

**A session now records which posse rendered its environment, and a launch by
a binary that has been replaced on disk says so.**

*Three new keys in the session record — `env_by:`, `env_image:`, `env_exe:` —
and one new line in the dispatch output, printed only while the launching
binary is out of date. Nothing to set, and no change to what any launch does.*

`posse upgrade` replaces the binary by renaming a new one over it, and a
running process keeps the file it started from. `posse dispatch --watch` is
such a process and it is what renders every launch, so after an install the
loop keeps rendering seats from the binary it started with until somebody
restarts it. That part was already reported: it is the `G18 /
dispatch-image:…` condition, on the pulse, in `posse status` and in the
cockpit, and its remedy has always been *restart the dispatch loop, then
relaunch seats*.

What was missing was the second half. G18 is about the loop and it clears the
moment the loop restarts, while the seats that loop created are still up and
still carrying the old environment — so at the moment you go to relaunch
seats, nothing can tell you which ones. On this shop, over one day's dispatch
log: seven episodes, and fifteen seats created inside them that nothing could
name afterwards.

Each session's record now carries the version, image identity and path of the
posse that rendered it, written once at the create. Two places read it: a
create by a binary that is no longer the file at its own path prints a line
saying so, next to the seat it just gave the old environment to; and the
resume line above names the renderer beside the instant, saying when that
renderer is no longer installed.

**What this does not do.** It is not a new governance row — after any install
every live seat is stale until it is reaped, so a per-seat condition would
stand almost permanently and tell you nothing you can act on. It also does not
re-render anything: a live seat's environment can only be replaced by killing
and recreating the session, and restarting a dispatcher stays yours. Sessions
already up when you upgrade carry no renderer, and every reader says so rather
than guessing.

**A home that does not match its promoted manifest is a governance condition
now, not just a line in the dispatch log.**

*One new URGENT row, `G20 / constitution-unratified`, on the pulse tick, in
`posse status` and in the cockpit's governance block. Nothing to set, no
change to what any launch does.*

Edit a promoted file without re-promoting and every dispatched launch is
refused from that moment — that is ADR 0015 §3 working as designed, and the
fix is one `posse promote`. What was missing was anyone being told. The
refusal is printed per pass in `dispatch-watch.log` and nowhere else: on this
instance a hand edit to `config.yaml` stopped the whole fleet for about
ninety minutes while two pulse heartbeats in that window carried their usual
rows and no mention of it, and the shop came back only because somebody read
the dispatch log while launching a seat by hand. The row carries the
verify's own sentence — which file changed, went missing, or is unpromoted —
and the command that clears it, including the different one a single-tree
home needs. A manifest posse cannot parse at all is the same row rather than
an unreadable-store footnote: dispatch refuses on it identically. A home
that was never promoted is still not a mismatch and still raises nothing.

**A persona seat's git commits are made as `<persona> (posse)`, not as you.**

*Four variables on the seat environment — `GIT_AUTHOR_NAME`,
`GIT_AUTHOR_EMAIL`, `GIT_COMMITTER_NAME`, `GIT_COMMITTER_EMAIL` — rendered
from the PID's own name. Nothing to set, nothing to turn on, and your own
sessions are untouched.*

Until now every commit a persona seat made carried the box's global
`user.name` and `user.email`, which is to say yours. `git log` could not tell
your commit from a seat's, or a seat's stray commit from its intended work —
and a seat's mistake was published under your name. This shop hit that for
real: a commit landed on a public `main` out of a seat working an entirely
different repository, and every gate of the day passed it.

A seat now commits as its persona, at an address under the reserved
`.invalid` TLD, so the address can never be registered or delivered to. The
author moves as well as the committer, deliberately: `git log`'s default
format prints the author and nothing else, so moving the committer alone
would leave the one command every reader types saying exactly what it said
before.

**What this costs you.** GitHub credits a commit to an account when the
author or committer address is one of that account's own, so seat commits
stop appearing on your contribution graph. That is the intended reading: a
seat commit was not written by you.

**What does not move.** A session with no PID — `posse new` with a bare
command, and your own shell — commits as you, as it always did. Commits
already in a history keep the identity they were made with; nothing is
rewritten. A seat that exports its own `GIT_AUTHOR_*`/`GIT_COMMITTER_*` still
wins, as it always could.

**`posse status` now says whether the load guard's KILL arm is armed on this
box.**

*One new line, printed only when the arm is not in its shipped-off default.
No change to the arm itself, and nothing to set.*

The kill arm TERMs and then KILLs leaked gate-shell children, and its only
voice was the load-guard line — which speaks solely on a pass the load guard
was already skipping that *also* found an undeclared leak. So on every healthy
pass an armed box and a disarmed one printed the same thing: nothing. That
left the implementing file's header comment as the only standing answer to
"could that arm have signalled this", and a comment cannot track config: the
header said SHIPPED OFF, which was true of the release that shipped the arm
and false on the first instance to run it, where the operator armed it the
next day. An incident reading that header ruled the arm out and went looking
elsewhere. `posse status` prints the live reading now — the arm, the config
key, the file the value came from, and the predicate's own floors, so the arm
can be ruled in or out against a process you are holding. It is silent on the
shipped default, and loud on a `load_guard_kill:` that is neither `true` nor
`false`: that leaves the arm OFF while the operator believes otherwise, and
until now it said so only once the box held a leak. A reading, not a
condition — it joins no governance row and moves no exit code.

**A seat that ends its turn with a background task no longer holds its lane
forever, and a kill that refuses says what it was looking at.**

A claude seat that finishes its turn with a background shell still running
keeps reporting `working` with no end — MEASURED over one seat's own turn
boundary, 36 samples 20s apart, 36 of them `working`, never idle, never done.
The end-of-pass reaper read that as "somebody is in there", so a seat whose
bead had CLOSED and whose tree was clean held a lane for 41.6h while nothing
anywhere said so: 252 land-sweep lines, 53 refill lines naming the busy lane,
and not one line about a reap. The sweep now takes such a seat — but only with
the whole conjunction behind it: dispatch's own per-bead session, the bead
closed per the store of record, the footer naming live background work with
claude's `esc to interrupt` NOT in it, nothing unsent in the box, a tree
holding nothing, and `reap_working_after:` (1h) past the last launch or
prompt. Anything it cannot read keeps the seat and says so on every pass;
`off` disarms the kill and keeps the line.

And `posse kill`/`posse relaunch`, when their landing turn will not settle,
now print the evidence under the refusal: which leg refused, the reading the
occupant held (on Rex that is the `program_status` record, its `msg` and
`updated_at` included), what the pane is holding, and — on a kill — whether a
kill would take anything at all, which is what makes `--no-land` a decision
instead of a guess. The refusal still refuses on the same evidence; a refusal
that could read nothing prints exactly the sentence it printed before.

**Six more config keys are on the surface, including the reaper's three
graces and the load guard's kill arm — and a census now holds the rest.**

*Documentation, no behaviour change: every default is what it already was, and
there is nothing to set unless you want to.*

`examples/config.yaml` is the file `posse init` copies into a fresh instance,
so it is the spec an operator reads. Six keys the harness reads were named
nowhere in it. `auto_reap:` switches the sweep that ENDS a finished session
(on by default); `reap_crew_after:` (4h), `reap_unpointed_after:` (1h) and
`retire_tree_after:` (1h) are that sweep's three graces, and each is the only
thing standing between a conversation you walked away from and a closed
workspace — all three take `off`/`never` to disarm that arm entirely.
`load_guard_kill:` is the load guard's kill arm, shipped off, and the paragraph
above it in the seed has always said the guard kills nothing, which was the
shipped default and not a law. All five have blocks now, with the graces'
ordering argument and the kill arm's `POSSE_KEEP=` exception. The sixth,
`backup_max_age:`, stays described in prose where the backup block already
discusses it: its default is a rule rather than a number, and a documented
line for it would be a claim nothing can hold.

What stops the next one arriving the same way is a census rather than a
reviewer: the config keys the harness reads are derived from the flat-YAML
readers' own bodies, the paths that name the instance config, and a
fixpoint over the shared readers that take a key as a parameter — so a key
read through `attnAge`, through a string constant, through a `[]string` the
code loops over, or through a closure is in the census — and each one must be
documented in the seed or carry a register row saying why it is not.

**The pulse's four config keys are on the config surface at last — including
the one that switches its channel off.**

*Documentation, plus one behaviour change: a `pulse_renag:` that is not an
interval is now named on stderr instead of being ignored. Nothing to do if you
never set it; the defaults are unchanged.*

`examples/config.yaml` is what `posse init` copies into a fresh instance, and
it named no `pulse_*` key at all: not `pulse_interval:`, whose mere presence
arms the shop-check ticker inside `posse dispatch --watch`; not
`pulse_persona:`; not `pulse_renag:`; and not `pulse_feed:`, the exit hatch
that turns off the delta feed, the waiter probe, the typed reminder and the
`pulse-unarmed` condition together. If you have been running a pulse, you
configured it from an ADR or from the source. There is a block for it now, in
the governance neighbourhood, with the arm-switch rule, the measured default
behind the 30m repeat interval, and what the hatch does and does not switch
off.

Documenting a default here means pinning it, so `pulse_renag:` gained a reader
of its own and the seed's documented-default census compares that 30m against
the constant. One consequence an operator can see: a `pulse_renag:` the
grammar refuses used to be swallowed in silence and the shop ran at the
default; it now says so once, with the default standing — the same treatment
`attn_*`, `dispatch_epoch:` and the `autostart_max_*` keys already got. The
arm switch is still the one key in the family that is an error rather than a
diagnostic: a ticker whose interval does not parse disarms the pulse for that
watch loop and says which key did it.

**A relaunch into a container-tier session worktree no longer dies before it
starts.**

*Bug fix, no new key, nothing to configure. It reaches only a session that has
both a per-session worktree and `cage: container`, and there it reached the
SECOND launch into that session, every time.*

A caged worktree session commits on a detached HEAD — that is what lets the
container tier's git grant name no ref at all. The launcher makes the tree
first, before anything else reads the directory, and decides which HEAD it
works on later, once the tier is resolved. So a second launch into such a
session — a relaunch, a resume, a `--cage container` re-entry — met its own
tree on the detached HEAD the last launch left there, and the check that
recognizes a session's tree read that off-branch HEAD as a directory belonging
to some other repository: `is on "", not "posse/<session>"`, and no launch at
all. The one off-branch HEAD posse itself records is accepted now, and the
commits on it are spliced back onto the session branch as they always were.
An off-branch HEAD posse did NOT record is still refused: that is a tree whose
commits no ref reaches, and saying so is the whole point of the check.

**A dispatch pass no longer hands a bead back when the WAIT on it fails — the
claim is kept and the seat is left working.**

*Bug fix, no new key, nothing to configure. If you have ever re-claimed a bead
by hand after a `herdr update --handoff`, or found two seats working one bead,
this is that.*

A watch pass prompts a seat and then waits on it in legs. Once the first leg
has come back — timed out over a working agent, or with herdr reporting a turn
under way — every leg after it is an `agent wait`, a call that submits nothing
and therefore cannot say anything about whether the prompt landed. The pass
read it as if it could: the guard was "not herdr's `timeout` code", so a leg
that died any OTHER way — a killed child, a replaced server, a blown deadline
— was spent as *"the prompt to <session> failed"*, and the bead went open and
unassigned while its seat kept working. Both ends of that are now fixed: a
re-wait leg's error keeps the claim and goes to the one question that was ever
relevant (what is the agent doing?), and the drain check moved above the
hand-back, so a Ctrl-C — which kills the `herdr agent wait` child along with
the loop, since a SIGINT reaches the whole process group — unclaims nothing on
the way out.

**What it cost when it fired.** One bead was handed to a second persona 23
minutes before the first seat committed its finished implementation; the
second seat found that worktree holding uncommitted work with no commit on its
branch, read it as an interrupted session about to be retired, and adopted it.
Two branches ended up holding byte-identical single commits for one bead, of
which only one can land. A claim here is a lease *without* expiry on purpose —
expiry without a fencing token the resource checks is double-dispatch — and
unclaiming on a wait error was that expiry arriving through an exec failure.

**What has NOT changed**, because it is the other half of the same contract: a
prompt that genuinely never reached the agent still hands the bead back, so a
failed prompt does not strand a bead as in-progress with nobody working it.
The discriminator is which leg failed, never which error it was. **Still live:
the FIRST leg failing unreadably** — a killed or hung `agent prompt` call —
where posse cannot tell a submitted prompt from an unsubmitted one and still
hands the bead back on that ignorance. It is filed for architecture with the
mechanism attached (`judgeStall` already re-probes the agent and reads the
branch for commits before handing anything back; whether an unreadable
delivery earns that reading is a decision, not a patch).

**`verify_chain_max: 3` — verify-after stops handing one lineage round after
round and asks the operator instead.**

*New, ON by default, and it changes nothing for a close that is not already
the product of three verify rounds. It binds at every `verify_batch:`; if you
batch, "It binds at any batch size" below says what that does to your
filing.*

verify-after files a verify bead for a close; the verifier files one findings
bundle from it; the fix closes; verify-after files a bead about THAT close.
Nothing counted the rounds. One project crew ran about twenty rounds on a
single config-test pin that way — bash quoting, then rsync pattern grammar,
then ANSI-C escapes — before a human noticed and paused the home. Every round
was locally reasonable: real findings, real fixes, the rule working as
written. `verify_batch:` does not help, because it divides how many closes
one verify bead answers and not how many times a lineage comes back.

The new key counts the rounds already spent on a close's **lineage** — this
close was filed `discovered-from` a verify bead, that bead answered the close
before it, and so on up — and at the bound it files one `-l question` bead
for your `operator:` instead of another verify bead. That is the whole stop:
no verify bead, no verifier session, no findings bundle, no next close. The
question bead carries the chain, the close's own evidence and the three
decisions available (buy one more round by hand, change the design, or accept
the thing as it stands). Nothing is blocked and nothing is reopened — the
subject is a close, so there is nothing in the queue to hold.

Below the bound the filing is what it always was, plus one line at the head
saying which round it is; the last round says it is the last, so a verifier
can stop before the harness has to. A first-round verify bead — 78% of them —
is byte for byte unchanged.

**Why 3.** MEASURED over one shop's whole bead store, 3,353 beads across 89
days, by `scripts/chain-depth-census.py`: 78.0% of closes have spent no
verify round at all, 20.0% one, 1.6% two, and the deepest chain the shop has
ever produced is four. At 3 the bound would have asked the operator about 11
closes in those 89 days, about one a week. Set `verify_chain_max: 0` to turn
it off, and then not one dependency edge is read for it.

The count errs SHORT on purpose, three ways: a verify bead that answers
several closes is counted through the SHALLOWEST of them, because which one a
findings bundle answered is written nowhere; a `discovered-from` edge bd lost
is a round the walk cannot see; and a dependency read that fails yields a
floor that is named on stderr and never escalated on. An undercount costs one
more round; an overcount costs a question nobody earned. Keying the chain on
the touched FILE instead was
measured and rejected — in a tree where most closes touch one or two large
files it chains unrelated subjects together and reports depths nobody has
worked at (`docs/notes.d/ranger-base-ewnas.md` has both halves).

**It binds at any batch size, and that takes two halves.** A verify bead that
answers N closes does not say which of the N a findings bundle was about, so
the count continues through the shallowest of them — never deeper than the
truth — and a batch is filed LIKE WITH LIKE, its closes grouped by the rounds
they have already spent, so every close in one has the same count and the
shallowest is the answer rather than merely a safe guess. Neither half works
alone: without the grouping a batch mixes depths, the count reads its
shallowest member's for all of them, and a deep lineage keeps its rounds
hidden. What the grouping costs, MEASURED by replaying the same store's
closes at `verify_batch: 4`: 3.5% more verify beads, and a p90 wait of 3.9h
against 1.5h, because a lone close several rounds deep now waits for another
like it rather than for the next close of any depth. At `verify_batch: 1`
there is nothing to group and nothing changes.

Walking all N closes of a batched verify bead and taking the deepest chain
would be the obvious repair, and it is worse than the gap: MEASURED on the
same store, it reads 17 rounds where the lineage reads 1 and would escalate
7.65% of closes against the real 0.42%, over chains that are visibly a dozen
unrelated subjects fused by batching. A batch is no more an artifact than a
hot file is. The shallowest is 18x cheaper and errs the other way: 11 closes
against 202. `docs/notes.d/ranger-base-bu8rz.md` has the measurement that
rejected the deepest, `ranger-base-rffxq.md` the one that chose the
shallowest and the grouping, and `ranger-base-fswbr.md` what the build
measured.

**`session_transcripts: <repo>: off` — a claude seat in that repo writes no
session transcript to disk.**

*New, and off unless you mark a repo. Nothing changes for an existing home.*

The data ceiling's rule names three places restricted content may not enter —
the bead db, **transcripts** and memory. Two had a mechanism
(`data_ceiling_patterns:` over the first, auto-memory off fleet-wide); the
third did not, so a seat dispatched into a repo whose content may not exist in
a local file wrote the whole conversation — every file it read, every tool
result — under the transcript root, where it sat until the 30-day cleanup.

The new key is a one-level map of repo → `on|off` and it is not a scan: it
reads nothing and closes the channel outright, because the case a pattern list
cannot see is exactly the paste nobody thought to write a pattern for. Mark
the REPO, not a session directory — a dispatched seat works in its own linked
worktree and the key is resolved through that worktree's git common dir, so
one line covers every seat in the repo.

**Unmarked keeps the transcript**, which is the opposite default from the two
lints beside it. posse reads two facts off a seat's transcript and loses both
when it is off: turn outcome (the transcript *is* the reader that tells an
exhausted account from an agent that settled without closing its bead) and
cost (`posse cost` and the cockpit footer price what they can read under the
transcript root, so a marked seat's spend becomes a floor rather than a
total). `claude --resume` goes with it. Only an explicit `off` buys the
suppression, and a marked launch says one line on the warn stream naming what
was given up — a channel closed in silence is indistinguishable from a channel
nobody closed.

Two limits, stated rather than left to be discovered. It is **claude only**: a
suppression surface has been measured for claude and for no other CLI, and a
runtime without one renders no ceiling rather than a pretence of one. And the
**container tier** carries no pin — that tier renders its own wall inside the
cage — so a marked repo dispatched on a `cage: container` persona is told, on
that launch, that the ceiling is not in force.

Three levers that look closer and are not, each measured and ruled out in
`docs/notes.d/ranger-base-ac22n.md`: a retention period of `0` (rejected by
the runtime's own settings validator — and a rejected row makes it discard the
whole `--settings` payload in silence, credential-dir pin and all),
`--no-session-persistence` (refused outside `--print`, so unusable for an
interactive seat) and a per-launch config-directory redirect (loses to a
managed-settings `env` at policy scope: it moves the config file and leaves
the transcript exactly where it was).

**`posse systemd` renders the dispatch loop as a systemd user unit, for a
host that runs no herdr.**

*New. Nothing changes on a herdr host.*

The only autostart posse has had is herdr's `[[startup]]` hook, so a home
whose multiplexer is Rex had none at all. `posse systemd` prints the loop as
a systemd **user** service — one per `RHQ_HOME`, `ExecStart` carrying this
binary's absolute path and the argv the home's `autostart_*` keys describe,
ordered `After=`/`Requires=` the unit named by
`autostart_multiplexer_unit:`, `Restart=on-failure` — and `--write` puts it
under `~/.config/systemd/user/`. It never runs `systemctl`: it prints the
lines.

The unit also carries `Environment=PATH=`, and it is the `PATH` the render
ran with — posse's own gates bin dirs dropped, relative elements dropped,
systemd's default appended. A user manager reads no shell profile, so its
minimal `PATH` does not include `~/.local/bin`, which is where INSTALL's `bd`
step puts `bd`: without this the loop exited `bd not found on PATH outside
posse's gates dirs` on its first pass and restarted every five seconds.
Render it from a shell where `bd`, `git` and the runtime CLI work; it says so
on stderr if the `PATH` it just wrote cannot find `bd` or `git`.

`autostart_via: herdr | systemd` (default `herdr`) says which mechanism owns
a home's loop. On `systemd` the startup hook stands down by name, the render
refuses unless the key says it, and `posse status`'s G7 names the unit
instead of the hook. Both arming is not two loops but a race the unit loses,
so a value that is neither name is refused by all three readers rather than
read as the default. `autostart_multiplexer_unit:` has no default on
purpose. See ADR 0080 D5/D9 and INSTALL.md step 12.

**An attacker's git config can no longer reach a posse-launched claude
session through `GIT_CONFIG_GLOBAL`, `XDG_CONFIG_HOME` or `HOME`, on a box
whose git global scope is one file.**

*Affected: every build so far, claude seats only. Nothing to install.*

Three environment names steer which file git reads as global scope, and a
lower-scope settings `env` block pointing any of them at a config naming
`core.hooksPath` ran that hook in the session. The launch pin now carries
`GIT_CONFIG_GLOBAL` set to the file git itself reads with the variable unset,
resolved at launch: the one global file that exists, or `~/.gitconfig` when
there is none. An absolute value there replaces git's whole global-file
lookup, so the one row closes all three names for git. Your identity is
unchanged: `user.name`, `user.email` and the visibility wall read the same
file they read before. This supersedes ranger-base-37y0z for a box with zero
or one global file. That ruling accepted the inlet because every fixed value
(`/dev/null`, `""`) silently misattributes commits, and a per-launch value
does not.

If you have **both** `~/.config/git/config` (or `$XDG_CONFIG_HOME/git/config`)
**and** `~/.gitconfig`, git reads both and no single value is neutral. The pin
then carries no row, the inlet stays open as it was, and every launch prints
`DEGRADED: git global scope has two files; GIT_CONFIG_GLOBAL inlet NOT
pinned`. Merge the two files to close it. posse never falls back to
`/dev/null` here. That is the opposite of the `GIT_CONFIG_SYSTEM` row's
fallback, because what `/dev/null` loses in global scope is who you are.
The policy drop-in does not carry this row, for the same reason it no longer
carries `GIT_CONFIG_SYSTEM`. So a claude you start yourself keeps these
inlets, as before.

**A commit scanner configured in system git scope now runs in posse-launched
claude sessions.**

*Affected: every build since v0.5.0, claude seats only. The policy drop-in
changes too, and installing it is yours.*

Since v0.5.0 the launch pin set `GIT_CONFIG_SYSTEM=/dev/null` to shut an
inlet: a lower-scope settings `env` pointing git at an attacker's config
naming `core.hooksPath`. That value also emptied system scope, so a
pre-commit hook or scanner configured only there was skipped on every seat
commit, at exit 0, with nothing said (gh ranger360ai/posse#15). The pin now
carries the file git itself reads with the variable unset, resolved at launch
against the git the seat runs. That file is git's build-time sysconfdir:
`/etc/gitconfig` for `/usr/bin/git` and a distro git, and
`/opt/homebrew/etc/gitconfig` for a Homebrew git on apple silicon. The inlet
stays shut, and system scope — its hooks, and any `user.email` in it, which
the visibility wall reads — reaches the session as it does outside posse. If
the launcher cannot resolve the path, the row falls back to `/dev/null` and
the launch prints a `DEGRADED: git system scope is NOT carried` line.
On this box, which has no `/etc/gitconfig`, nothing visible changes.
`TestQATheGitConfigSystemPinCarriesASystemScopeManagedHook` runs a
system-scope pre-commit through the pin, and
`TestQATheGitConfigSystemPinKeepsASystemScopeIdentityLiteral` holds this
paragraph.

`etc/claude/managed-settings.d/10-posse-inlet-pin.json` no longer carries the
row: the drop-in is one file for every git on a box, and no constant is right
for all of them. So a claude you start yourself is back at git's default for
this one variable, and keeps that inlet the way it already keeps
`GIT_CONFIG_GLOBAL`'s. `make verify-policy-pins` reports the installed copy
STALE until you reinstall it.

**The wall-renderer and launcher-lag readings now find the checkout the binary
was installed from, so they are no longer permanently UNKNOWN on a box whose
queue is not posse.**

*Fixes a reading that could never resolve. No configuration needed.*

`posse gates <persona>` and `posse status` read the running binary's freshness
by finding a posse checkout that holds the commit its build stamp names. They
looked in `beads:` and the directory the command was typed in — and on an
instance whose crew works on something other than posse, neither of those ever
names a posse checkout. So the line read `UNKNOWN whether this binary carries
the wall renders and the launch-time checks that landed` on every pass,
forever, with the checkout `make install` was run from sitting on the same
disk; `G11` went dark with it, because an unreadable lag raises no condition.

`make build` and `make install` now stamp the directory they built in, and the
reading consults it LAST — after `beads:` and the cwd, so it can only turn an
UNKNOWN into an answer and never move a reading another candidate settled. A
stamped path is still tested like any other candidate (a git checkout,
declaring the module, holding the commit), so a checkout that has moved or
been replaced degrades to the same abstention rather than to a wrong number.
Nothing that leaves this box carries the stamp: a release binary's answer is
its tag, as before.

`posse_repo:` is the manual override for an install the stamp cannot name — a
binary copied in from another machine, or a box with two clones where the
reading must prefer one. It is read ahead of `beads:`. Unset, nothing changes.

An abstention also names every candidate it rejected and why — `(not a git
checkout)`, `(not a posse checkout)`, `(posse, but it does not hold that
commit)` — so a mistyped `posse_repo:` or a moved checkout is visible instead
of silently inert.

**`posse gates install-hooks` with several repos now installs into every one of
them. It used to install into the LAST one and exit 0.**

*Affected: every build with this verb. If you have a multi-repo install line in
your notes or your tooling, it refreshed one repo — re-run it once on this
build.*

The argument loop assigned a single target, so each positional overwrote the
one before it. MEASURED 2026-11-08 on 0.5.3+8433641d: one `posse gates
install-hooks` over a brace expansion naming four repos, which the shell
expands to four arguments, printed the LAST repo's two `installed` lines and
exited 0, with the other three repos' hooks not rewritten and one of their
stale-wall rows still standing. Nothing in the output distinguished that from a
run that installed all four.

This is the verb every degraded hook line, every G12 row and `make
verify-hook-freshness` prescribes, and nothing else re-renders a repo that
holds no session — so the repos a sweep silently skipped were the ones that
stay skipped.

Every positional is a target now. One target prints exactly what it always
printed. Several print a header naming each repo and a count at the end
(`install-hooks: 3 repo(s), 2 ok, 1 refused or failed`), and **every target is
attempted even when an earlier one refuses** — the ADR 0081 D4 refusal used to
end the whole command where it stood — with the exit code decided once, at the
end. A positional that looks like a flag is now a usage error naming it,
instead of being taken for a repo path.

## v0.5.3

*2026-10-22. A security and patch release ten days after v0.5.2, led by the
toolchain fix, with the bd-store fixes behind github issues #12-#14 from the
operator's work box.*

**Upgrade: every earlier binary carries known Go vulnerabilities.** v0.5.2
and everything before it were built on Go 1.26.5. `govulncheck` finds 16
vulnerabilities reachable from posse's own code: 15 in that standard library
(`net/http`, `crypto/tls`, `crypto/x509`, `net/url`, `net/textproto`,
`encoding/asn1`, `os`), fixed across Go 1.26.6-1.26.10, and two in
`golang.org/x/text` v0.33.0. v0.5.3 builds on Go 1.26.10 with
`golang.org/x/text` v0.43.0, and the same scan reports none
(ranger-base-sigtb). Nothing else about the toolchain changes: `go.mod`
still carries no `toolchain` line, and CI and the release build from it.

**bd writes that report success now have to have happened.** A `--no-db` bd
store lost concurrent writes and printed a success line for each (#13; on
the rig, 34-36 of 48 creates lost): every posse bd write now takes a
per-store lock, reads its record back, and the read-back rule ships in the
work prompt and the seed PIDs (ADR 0073). One issue over bd's 64 KB line
limit made the whole store unreadable (#14): the crossing write is now
judged once, by bd's own encoder, refused at the shim, and `posse status`
warns at 48 KB and goes urgent past the limit as **G16** (ADR 0072). A caged
`--no-db` write into a SQLite store was never imported and the next host
flush erased it, so the container tier refuses that store shape rather than
lose the write (ADR 0074).

**Skill roots are declared, not assumed** (#12). Where posse renders a
runtime's skills into the working directory, that root is now a declared,
version-verified fact or `UNPROVEN`, an unproven render refuses, drift from
the declaration is reported, and a render under any runtime's declared
global skill root is refused (ADR 0007 §6). Bob gets posse's own root, and
`skills_verified:` is named in the onboarding footer.

**grok.** From grok 1.0.52 the coding-data consent is persisted
server-side, so the pin's no-handler defense is void and the lift gate is
stated instead; `scripts/verify-grok-pin.sh` now reports a missing pin file
as exit 2 rather than as the box drifting off the pin.

## v0.5.2

*2026-10-12. A patch release eight days after v0.5.1: 92 commits on `main`,
cut from the operator's work-box shakedown (github issues #1-#11).*

**What this release is.** v0.5.1 added the Bob runtime; v0.5.2 is the same
harness with what running it on a real box, unattended, turned up. The data
ceiling that walls a bead's content off a commit now REPORTS over
`.beads/*.jsonl` instead of refusing every commit in the repo for one record
nobody at the commit could clear, and gets a second, write-time arm inside
the bd shim that refuses the write itself instead of the commit that follows
it (ADR 0068, ADR 0069). `bd init`/`bd import` silently displacing posse's
own pre-push and prepare-commit-msg hooks with bd's own — the gate renamed
aside, intact, and off the commit path — is now a named Degraded condition
with the `--chain` that puts it back (ranger-base-2msgj). An empty `bd
--json` answer is checked against bd's own count before it is read as an
empty queue, and refused instead of served as `[]` when the two disagree
(ADR 0071). The governance surface gains four rows it had no way to print
before — a foreign hook in the slot, a queue repo that cannot take a commit,
a persona's memory with nothing left to land it, a session degraded by gates
its own wall does not see (**G12**-**G15**, ADR 0029) — plus a fifth for a
launcher running behind its own repo (**G11**). `posse <verb> --help` now
answers from one usage catalog for every verb and sub-verb, where before
seventeen of forty-two read `--help` as their own first argument. A poured
brew install or a `go install` can now hand over the upstream-detection
filings its own refusal names, embedded in the binary the way `examples/`
already was (`posse runtime filing <kind>`). And under claude's
`--permission-mode auto`, a PID's own session verbs are carried as a
declared exception in the `--settings` blob rather than fought for at the
classifier, which reads intent and never an allow rule (ADR 0070). Upgrade
if you run posse under auto mode, read `posse status`'s governance block, or
have ever watched a bead refuse a commit it had no way to unblock.

**`posse <verb> --help` answers, for every verb.** `posse help`'s preamble has
always said a subcommand prints its own usage for `-h`/`--help`, and that rule
was realized in one helper that only some verbs call — 25 of the 42 verb
spellings, measured. The other seventeen read `--help` as whatever their own
flag loop made of it: `posse cage --help` and `posse recipes --help` did their
real work and reported, `posse scorecard --help` scanned bd for every persona,
`posse list --help` reached for herdr, and the rest printed a usage line and
exited 1. `posse agent new --help` scaffolded a persona called `--help` and
opened it in `$EDITOR`. Every verb now prints its own entry from the usage
catalog and exits 0, before its flag loop sees anything, and so does a
sub-verb (`posse backup status --help`, `posse cage down --help`). The
catalog is the only copy, so what you read a verb at a time is what you read
whole. A literal `--` still ends the reading, so `posse kill -- --help` kills
a session with that name, and free text is still text: `posse prompt <s>
--help` sends `--help`. One verb answers with more than its entry, and says
so in the code: `posse backup --help` carries the `backup_*` config keys and
the `queue_repo:` they arm over, because those keys are what an operator asks
that verb about — its sub-verbs (`posse backup status --help`) read like every
other sub-verb's. What a verb prints has changed shape — the catalog
entry, with its flags and their explanations, rather than a one-line usage —
and `posse up --help` and `posse local --help` now describe create-or-focus
instead of `posse attach`.

**The crew's keychain refusals are documented as the design.** Every claude
session start logs two refusals of the keychain CLI into
`state/gates/<persona>/refusals.log`: that is the runtime reading its OWN
credential, refused because the shim in front of that read is what keeps the
operator's store of record single-writer (ADR 0019 §3). Correct, and nowhere
an operator reads — the decision sat in a superseded ADR's body and one
sentence of its successor, so the lines looked like the wall catching a
persona reaching for keys. INSTALL.md §7 now says what they are inside the
`posse gates <persona>` step, where the operator meets `refusals.log (last
10)`, and §14 carries the symptom row. No tag is coming and the page says
why: the shim reads argv and never the caller, so it cannot tell the
runtime's read from a persona typing the same read, and an `expected:` tag
would mark a real reach as expected the moment it asked for the same item
(ADR 0042 D4). Reading that log is a subtraction instead, and §7 gives the
one-liner and a Verify. No behaviour changed; the re-measurement behind the
prose is in `docs/notes.d/ranger-base-xko4n.md`.

**The backup keys are documented where you would look for them.** Backups of
the store of record have been a built verb since 0036, and the only prose that
named their config keys was that ADR: `examples/config.yaml` — the file `posse
init` copies into every fresh instance — carried none of `queue_repo:`,
`backup_interval:`, `backup_dir:`, `backup_keep:`, `backup_min_free_mb:` or
`backup_max_age:`, and neither did INSTALL.md. So an operator who got the LANE
row `no backup of the store of record on this box` had no documented way to
answer it short of reading an ADR. The seed now ships a commented backup block
with each key, each default and the on-box-only refusal, and INSTALL.md §9 has
the operator's half: what the row means, that its subject is `queue_repo:` and
a cold instance has none, and that writing no key at all is the right state
until the queue is cut over into its own tree. No behaviour changed — the keys,
the defaults and the row are the ones the binary already read.

**Four more facts the governance surface used to deny.** `posse status` ends
with `nothing needs a human`, and that sentence is simply the rendering of an
empty condition set — so anything the surface does not read, it denies. Four
things it did not read: a foreign or stale L3 hook in a repo `beads_visibility:`
declares (**G12**, `hook-wall:<slot>:<repo>`); a `queue_repo:` that is not a
checkout, or is unmarked in `beads_visibility:` and so is scanned as public,
either of which refuses every close's jsonl commit (**G13**); a persona's
memory with lines no commit holds and no live session left to land them
(**G14**, `memory-unlanded:<persona>`); and a session running
with gates its wall does not realize, which `posse ls` has marked
`⚠️degraded` all along (**G15**). All four are class LANE — none stops the
shop — and all four end the all-clear, exit `posse status` non-zero, draw in
the cockpit's GOVERNANCE block and reach the coordinator through the pulse.

Each row names its own remedy, and every remedy is a human's: `posse gates
install-hooks`, a line in `beads_visibility:`, reading a persona's ORDERS.md
and committing it, raising a cage or a tier. The hook row asks the cheap half
of the wall question on purpose — identity at the dispatch path, not a fresh
exec of the render — because the pair costs 3.5s a sweep against 390ms and
this surface recomputes every 30 seconds in the cockpit; what that gives up is
written down rather than quietly dropped. G14 fires only when nothing of that
persona is running, so a working session's own notes are never a condition.

**Expect G12 right after an upgrade that changes the hook body.** The hooks
are compiled into the binary and only two things re-render one — `posse gates
install-hooks`, typed by hand, and a session create, which refreshes the one
repo it was cut from. So a repo that holds no session carries the hooks of
whichever binary last wrote them, and the first `posse status` after such an
upgrade says so, per repo and per slot. That is the row doing its job: one
`posse gates install-hooks <repo>` clears each, and before this release
nothing but a promote epilogue or a watch preamble ever mentioned it.

**`brew install posse` could not send the filing its own refusal named.**
A dispatched Bob seat refuses by name — herdr has no `bob` kind — and the
door that refusal prints ends "posse ships the filing at
`etc/herdr/agent-detection/upstream-bob.md` and the operator sends it".
The release tarball and the Homebrew bottle carry `posse`, README.md and
INSTALL.md and nothing else, so on a poured install that path named no file
on the box: the one route out of the refusal was the one route the release
did not carry, and the operator could not send what he did not have
(github issue #4). `go install` was the same story, for the same reason.

The filings are **embedded in the binary** now — the mechanism `posse init`
already used for `examples/` — and there is a verb that hands them over:

```sh
posse runtime filing bob                 # the covering note, stdout alone, so it pipes
posse runtime filing bob --out ./filing  # plus the draft manifest and the pane snapshots
```

`--out` takes a directory that is absent, empty, or holds nothing but a
previous run's own output, and there is no `--force`. Every detection door
now leads with that command and keeps the repo path in parentheses, because
the command is true on a checkout, a tarball, a bottle and a `go install`
while the path is true on exactly one of them. A built-in posse carries no
filing for is unchanged: its door is a `herdr --version` check, not a file.
Nothing is published by any of this — ADR 0060 D2 is still "posse carries
the filing, the operator sends it".

**A launcher that is behind its own repo is a condition, not just a line.**
`posse status` has printed how many landed commits the running binary is
missing since v0.5.0 — a sentence ending "only installing closes it" — and
nothing on the governance surface read it, so the same view could print that
sentence and `nothing needs a human` two lines beneath it, every pass, for as
long as nobody installed. There is now a governance row for it: **G11**, class
LANE, key `launcher-behind:<depth>`, raised once the count passes
`launcher_behind_max:` (default 16 commits). It draws in the cockpit's
GOVERNANCE block, counts in the header, exits `posse status` non-zero, and
reaches the coordinator through the pulse like any other row — re-prompting on
a doubling (16, 32, 64) rather than on every commit that lands.

It remains a signal and not a remedy: the row gates nothing, declines no
launch and installs nothing, because installing over a binary that is
dispatching a live fleet is a live change and stays the operator's. A binary
whose stamp names no commit — a `go run`, or a plain `go build` from a linked
worktree — raises nothing and does not make the view partial; `posse status`
says so in a line, as it always has. The count is taken over the checkouts
`beads:` names, so an instance that dispatches no copy of posse's own repo is
unaffected. The default is argued from measurement rather than picked, and
`0` means any lag at all is a condition.

## v0.5.1

*2026-10-04. A patch release three weeks after v0.5.0: 152 commits on `main`
(cf85bc94), cut so that a release binary carries the Bob runtime.*

**What this release is.** v0.5.0 was the harness that could run a crew
unattended; v0.5.1 is the same harness with a fourth engine in it and a
month of its own incidents paid for. IBM Bob (`bob`) joins claude, codex and
grok as a built-in: a persona launches on it by hand today, and dispatches
onto it on an instance that installs the herdr-bob watcher and says so in
`runtimes/bob.yaml` (ADR 0060–0062). The rest is dispatch telling the truth
more often. A slow first screen under load is no longer read as a lost
prompt; a bead left claimed by a dead session is found and resumed instead
of being invisible to every pass; a landing regenerates the notes index
instead of conflicting on it; a parked question goes loud again after a
fortnight; a laptop that slept is told apart from a loop that hung; and
every line a launch says now lands in the watch log rather than on a stderr
nobody holds. Nothing is removed from `config.yaml`, no promoted path
changed shape, and the install is `make install` alone. Upgrade if you run
Bob, run a crew on a machine that sleeps, or have ever found a finished
branch on an open bead.

### Upgrading

**`make install`, and nothing else is required.** No config key is retired
and nothing needs re-promoting. What changes on the first pass with the new
binary:

**The first pass reads the claimed half of the queue.** `bd ready` excludes
`in_progress` rows — MEASURED 2026-10-03 on bd 0.50.3, both store classes —
so until now a bead left claimed by a killed, reaped or crashed session was
invisible to every pass: no relaunch, no "held by", no skip, not even under
`--resume`. Dispatch now reads `bd list --status in_progress` beside the
ready scan and offers each claim that has no live session under it back to
its own holder, spelled exactly — never re-laned by label, never across a
case fold. The consequence on your first pass is that every stale claim your
queue has accumulated becomes a relaunch candidate at once. Run `bd list
--status in_progress` before you arm `--watch`, and close or `bd update <id>
--status open` whatever should not come back. Verified against real bd: the
same fixture answers "no ready work" on the v0.5.0 binary and offers the
claim on this one. `docs/notes.d/ranger-base-eh1kr.md` has the measurement
and the accepted reach of `--resume`.

**An indefinite park is loud again after a fortnight, instead of silent
forever.** A question or risk bead parked with NO end date — `bd defer <id>`
with no `--until`, and every park at all on a store class that discards the
date it is given — now raises a new G3 row, `parked:<id>`, once the park is
older than `attn_parked_age:` (default 14 days). Before this, the fix below
made such a park quiet and nothing ever made it loud again: MEASURED on bd
0.50.3, `bd ready` excludes a park whose date is four weeks past on BOTH store
classes, so the only thing that has ever re-surfaced one is this surface, and
it keyed on the date. The clock is `updated_at`, which is when the park
happened; a DATED park is still re-surfaced by its own date and this horizon
never reaches one. `bd defer <id>` again buys another window.

The key is Go's duration grammar, which has no day unit, so a fortnight is
`336h` and `14d` is a typo (named on stderr, default standing). `0` means
every tick. `docs/notes.d/ranger-base-pm5zo.md` argues the 14 days against
every park horizon the shop has actually asked for.

**A question bead deferred on a `no-db: true` beads store stops paging the
coordinator.** Governance row G3 — and the `question:<id>` pulse key and the
cockpit panel derived from it — treated a defer as an answer only when it
could read a `defer_until` date. MEASURED on bd 0.50.3, a JSONL-only store
accepts `bd defer <id> --until <date>`, reports success, sets the status to
`deferred` and writes **no date anywhere**: not the JSONL record, not `bd
list --json`, not `bd show --json`. So every question the operator parked in
such a store kept being reported as unanswered, every tick, forever. The rule
is now the date when there is one and otherwise the status, which is the only
signal each store class offers; a dateless `deferred` is an indefinite park
("not now"), and a date in the past still means the park expired and nobody
revisited it. `docs/notes.d/ranger-base-nkjjg.md` has the measurement.

If you relied on a dateless `bd defer` leaving a question bead on the
governance surface, it no longer does — reopen it with `bd update <id>
--status open` instead.

**Two new runtime-yaml keys, `detection:` and `detection_why:`.** Both are
instance facts and neither is set on any built-in: `detection: reported`
says an authority on THIS box labels that runtime's panes through `herdr
pane report-agent`, and the why names it. Present-but-wrong refuses the
load, and `reported` with no why refuses naming both keys. The Bob section
below is the only reason to write them today.

### Bob, the fourth built-in runtime (ADR 0060, 0061, 0062)

**What works.** `runtime: bob` on a PID, `default_runtime: bob`, or `posse
new <session> --runtime bob --agent <persona>` launches `bob chat` in the
session dir with `--auto-approve`, the license and folder-trust
interstitials pre-answered, and the PID delivered as a **custom mode** posse
renders into the session tree: `<session dir>/.bob/plugins/posse/
custom_modes.yaml`, slug `posse-<persona>`, selected by `--mode`, kept out
of git through `.git/info/exclude`. The launch reads Bob's footer before the
first keystroke and refuses to type at a Bob that came up as `Agent Mode`
instead of `<persona> Mode`. MEASURED on bob 2.0.5 (ranger-base-4mrmc,
2026-10-03/04, one billed turn): the model answers **as the persona** — a
call sign that existed only in the loaded PID came back in the reply, with
the re-rendered file's call sign absent — and on a collision between the PID
and the workspace's AGENTS.md Bob follows the PID on three of three
decidable rules, the same `rules_precedence: pid` codex and grok measured.
The persona mode is granted nine tool groups, not Bob's ten: `mode` is the
`switch_mode` tool, and with it the model could replace the PID with Agent
Mode's own role in one call (ranger-base-mkcsy).

**What does not.** `hidden: true` on the mode hides nothing — MEASURED FALSE:
the persona mode is the fourth Shift+Tab stop and 4/4 in `/mode`, and `Tab`
prints the whole PID, deny list included. Bob takes no per-launch model, so
tiers are UNMAPPED and the model is a setting on Bob's side; there is no
cost adapter (Bob's unit is Bobcoins), so Bob sessions are UNCOUNTED and
`uncounted_cap_bob:` is the only brake; there is no turn-outcome reader, so a
refused turn and a settle look alike; `record: untrusted` until a dispatched
Bob close exists; and no `{allow}`/`{deny}` realizer, so every PID gate goes
to the seatbelt wall. `rules_precedence` on the built-in still prints
UNMEASURED in this binary: the measurement above is in the record, and
promoting it onto the declaration is ranger-base-uqyoz. A `posse new` whose
session dir is your `$HOME` refuses to write the mode file, because
`~/.bob/plugins/*/custom_modes.yaml` is Bob's global modes glob and a PID
written there is loaded by every Bob session on the box (ranger-base-se81d,
-ie68e).

**Dispatch onto Bob needs an instance fact.** herdr ships no `bob` detection
manifest, so a dispatched launch onto a runtime herdr cannot name — and a
`posse relaunch` of one — now **refuses by name** instead of spending a
worktree, a pane and a `startup_wait` on a session that would be
`agent_not_found` forever and then having the next pass type the launch line
into its live composer (ADR 0013 §1, ranger-base-d8riq, -enmu2). `posse new`
still opens one, with a warning. The route around it is the herdr-bob plugin
(MartinLoeper/herdr-bob), which labels Bob panes through `herdr pane
report-agent` on herdr ≥ 0.9.0. On this instance it needed four darwin
patches (`setsid`, `date -Is`, `stat -c`, bash 3.2's `declare -A` — the
watcher had never once run here) and a rules file that reads Bob's real
approval, sign-in and command dialogs rather than firing on its `/` picker:
`make verify-herdr-bob` / `make install-herdr-bob` and `make
verify-herdr-bob-rules` / `make install-herdr-bob-rules` are the proven
copies, operator-gated, neither a prerequisite of `make test`. With the
watcher running, a `bob chat` pane with nothing typed was labelled in 5s
against a 45s `startup_wait` (MEASURED 2026-10-03, herdr 0.9.1). Then
declare it:

```yaml
# $RHQ_HOME/runtimes/bob.yaml
detection: reported
detection_why: herdr-bob watcher, patched and started by make install-herdr-bob
```

A reported label is **identity** and herdr's `pane process-info` is the
**liveness** (ADR 0061): the label outlives its process, so posse reads
whether the pane's foreground is still the CLI before it trusts the label.
Typed prompts reach such a pane by `pane send-text`, because herdr's `agent
prompt` refuses an agent it did not detect itself (ranger-base-8eqaa).
Upstream's own `bob` manifest remains the right fix; the filing is
`etc/herdr/agent-detection/upstream-bob.md`, and a pin goes red the day
herdr evaluates it.

A caged seat on any other runtime can no longer read
`~/.bob/settings/auth-secrets.json` (ranger-base-prjck) — the fourth
credential-store deny beside claude's, codex's and grok's.

### Dispatch fixes an operator feels

**A stalled prompt is an unobserved turn, not an undelivered one.** herdr's
`agent_prompt_stalled` is what an ACCEPTED submission returns when no working
or blocked state is seen inside herdr's own five seconds; posse read it as
"the prompt never arrived" in three places. Dispatch unclaimed the bead
(MEASURED 2026-10-02 under loadavg 94: a seat whose first screen change took
longer than 5s was unclaimed, then edited five files and committed — a
finished branch on an OPEN bead); `posse kill --land` printed "landing prompt
failed … relaunching anyway" and closed the workspace mid-landing-turn; and
`posse runtime probe` recorded a working runtime as one whose prompt does
not land. All three now take a second reading — `agent wait` on the
runtime's own `startup_wait`, then the branch's own commits — and only "no
turn and nothing committed" hands a claim back; when a pass does unclaim,
the bead says so, naming the session and herdr's code (ranger-base-uauvn,
-wjfnp, -3ys1f).

**A landing reproduces the generated notes index instead of fighting over
it.** `docs/notes.d/README.md` is generated, and in one day three landings
put a fragment on main with no index line and five branches could not
fast-forward because their index edit met main's. The landing now regenerates
the index on the branch before each fast-forward and continues a replay
stopped on nothing but that file; an index that cannot be reproduced is one
refusal naming the command, with the generated file restored on EVERY
refusal path so the next pass never reads the launcher's own leftover as the
persona's uncommitted work (ranger-base-7h8k4, -jqe3b).

**The lines a launch says reach the record.** The `--watch` loop has fd 0, 1
AND 2 on `/dev/null` (MEASURED 2026-10-03) and writes its record by teeing
its own streams into `dispatch-watch.log` — and every warning a launch, the
herdr backend, or a process-level notice wrote to `os.Stderr` was discarded:
the stale-wall re-stamp line, a world-readable credential store, five
listing abstentions, a kill that could not note unlanded work. All of it now
goes through the pass's stream, and the cockpit collects the same lines
instead of drawing over its own frame (ranger-base-lcode, -ws20a, -wgzu7,
-2vhqo).

**A machine that sleeps is told apart from a loop that hung.** On
2026-10-01 a box that slept 5h30m woke to `pulse: guard-blind:5h; loop-mute`
one second later — both keys literally true, neither the cause, a P1 filed
as a six-hour hang. The watch process now witnesses a suspend, names it as
one, keeps a ledger of slept spans, and the wall-clock shop conditions
subtract it (ADR 0064); the hiring gate's `plan_guard_blind_max:` does NOT
subtract it, because the evidence it ages is a reading of an account that
kept moving while the box slept (ADR 0065); and a stop requested during a
pass's epilogue is honoured between its stages and before the queue read,
where it can still stop a hire (ranger-base-sqxo1, -szzoj, -m154u).

**Smaller, each one a line you will stop seeing or start seeing:** the
per-pass "settled holder, skipping" line is gone — the governance surface's
G2 row reports a settled holder once, the branch that skips one stays
(ranger-base-9c5bh); the merge-back-blocked bead tells the seat to REPLAY,
never to rebase in a session worktree (-vh2o8, -xea2y), and its P1 body is
one readable line rather than one with git's carriage returns in it
(-bq2jl); a launch into a repo created seconds earlier by `git init` no
longer reports a "foreign hook" over an empty slot (-gw9o5); every wall a
seat launches behind names the binary that rendered it, and `posse promote`
reads that renderer back (-vso72); `posse kill --land` says what it is about
to do, and a landing refusal that points at a retire names the uncommitted
work the retire refuses over (-vy6hc).

### Claude seats: the trust seed and the keychain

**A dispatched seat in a repo you never opened by hand no longer sits on the
folder-trust dialog.** posse seeded `projects["<the session worktree>"]` in
`~/.claude.json`; claude (MEASURED 2026-10-03, 2.1.288) looks a linked
worktree's trust up under its MAIN repo, so three seats in a new repo opened
on the modal with posse's grant sitting there, true and timestamped. The key
is now the canonical repo root — a worktree seeds its main repo and nothing
else, a bare repo's worktree its bare dir, a submodule itself — in the NFC
spelling claude reads it under, both on the host and in the cage.
`scripts/claude-trust-key.sh` asks the CLI which key it wants with no API
turn and no login (ranger-base-elf2v, -d88rp). The keychain mirror is
tightened the same way: posse derives the item name over the NFC form of the
credential directory, as the runtime does (ADR 0019 D2 amended,
ranger-base-snrur), and asks `security` for the runtime's ACCOUNT as well
as its service, so a box holding the service under two accounts answers
with the runtime's row (-tghn5). A cleared refresh field in the stored
credential stops being reported as a refresh (-58qr8).

### Config and credentials

**A repo miscased in `beads_visibility:` is still that repo.** The key was
matched by string; on the APFS default a key typed `~/src/myrepo` never met
the directory git spells `~/src/MyRepo`, so the repo fell through to "unmarked is
public", and the two writers of the shared `prepare-commit-msg` hook —
install-hooks reading config, the next launch reading git — stamped it
private, public, private in one morning. Path keys are matched by filesystem
identity now, which also keeps two case-distinct directories apart on a
case-sensitive volume, where a case fold would have merged them
(ranger-base-99gww).

**A metered credential is a CLASS, refused where a session is admitted (ADR
0019 D7).** The metered API-key variable was refused by `posse refresh`
alone; a runtime yaml whose `cage_cred:` named it was admitted at launch,
caged or not (MEASURED 2026-10-04). One definition of the name set and the
value shape is now asked at the write and at both admission preconditions:
a runtime declaring a metered session credential launches nothing, at any
tier, and `--allow-degraded` does not waive it. The ask that prompted it — a
capped metered class — is answered as not realizable as a hard cap (every
brake posse holds refuses to HIRE and nothing stops an in-flight turn); the
shape that could carry a real cap is a decision filed for the operator
(ranger-base-41zyo).

**A `data_ceiling_patterns:` value that matches its own definition line is
named at stamp time, never refused and never exempted** (ADR 0050 D6,
ranger-base-3gdqv); `scripts/ceiling-fill.sh` arms the key from typed
answers.

### For a tree you build and test yourself

- **`make treepins`** is the spelling that queues an unfiltered
  `internal/treepins` run behind a suite slot: that package is a full suite
  by cost — 363s warm, 679s cold, MEASURED 2026-10-04 — and a bare `go test
  ./internal/treepins` takes no slot, exactly as a bare `go test ./...`
  does not (ranger-base-7zng1, -1a0hi).
- **`make tree-check` is fourteen doors**, now over both packages whose
  pins have the tree as their subject; the notes-index pin has a door, after
  one fragment landed a commit every other door called clean
  (ranger-base-g6sb1).
- **`go run ./cmd/checkorphans` runs from a caged seat**: it reads the
  process table through `sysctl` instead of exec'ing the setuid `/bin/ps`
  that seatbelt refuses (ranger-base-yxmwx). A suite-lock sweep names an
  unopenable slot once per acquire, not once per poll (-xgseo).
- **The release machinery**, for maintainers: the draft is created without
  `--target` and without `--latest` (both refused after the tag is pushed —
  v0.5.0's runs died on each), and `release-notes.sh` keeps whole
  subsections under a 60,000-character cap, because GitHub refuses a release
  body over 125,000 only after the number is spent (ranger-base-597lo).

### Decisions recorded since v0.5.0 (ADR 0063–0067)

- **ADR 0063** — a stalled pass is reported and never acted on. 697 passes
  censused across both watch-log generations: zero awake passes failed to
  come round; every long one was a sleep or a box over the load line, and
  the load guard is the only brake worth having.
- **ADR 0064** — a wall-clock shop condition (`loop-mute`, `guard-blind`)
  is a statement about awake time; the process that witnessed a suspend
  subtracts it.
- **ADR 0065** — the hiring gate ages its evidence on the wall clock:
  `plan_guard_blind_max:` has one meaning, the maximum age of the reading
  the guard will hire on, and a sleep never extends a hire on a stale one.
- **ADR 0066** — a typed-decision model, if posse ever carries one, is a
  second reader that reports and never acts; the readings log comes first.
  That log — every pane-state, dialog, unknown-screen and composer-hold
  reading that ends in a refusal, hand-back, settle-open, retirement or
  hold, recorded with the bytes it read — is coming as ranger-base-3xt9y
  and is not in this release.
- **ADR 0067** — the harness's house words become a posse dictionary in the
  shape of ASD-STE100's; the standard itself is not adopted. The appendix is
  seeded.

ADR 0062 is amended twice in this tree (D1 stands with `hidden` measured
inert; D1.1 grants nine groups), ADR 0013 §1's launch row gains the
detection refusal and its launch path, ADR 0004 §2's "today `bd ready` may
include them" is retired, and ADR 0019 carries both the NFC amendment and
D7.

## v0.5.0

*2026-09-11. Cut at the end of posse's first three weeks public.*

**What this release is.** v0.4.0 was the harness that could run a crew; v0.5.0
is the harness that could run one unattended and be wrong about less. The
1,300 commits between them are mostly walls, each one measured against an
incident: the spend guard keeps gating on its last good reading when the
meter goes blind; every bd call is bound to the store it named and resolves
an exact id before it mutates; a kill lands a branch only when its bead is
closed; a stranded branch stops replaying every pass; the git runner has a
deadline; a session's tree is its own. Two outside-in reviews by other models
are in the tree (`docs/notes.d/ranger-base-b0fsz.md`, `ranger-base-vuosd.md`),
and their first finding — the pins outgrowing the product — is now a rule
(ADR 0006 §7) and a cleanup: the root of the repo holds one Go file, NOTES.md
is a 141-line map, and the test suite is three build-tag arms. Upgrade if you
run a crew you do not watch. The upgrading notes below are the ones that need
a hand.

### Upgrading

**`runtimes/` is now part of the promoted set, so this release needs `make
install` *and* `posse promote` — in that order.**

The per-key runtime overlay (`runtimes/<name>.yaml`, the file that sets a
tier's model) is read at every launch and decides which model a session
actually runs on, but nothing attested to it: it was in no manifest entry
and in no promoted path, so a hand edit at the config home changed every
future launch and no check anywhere noticed. It is promoted prose now, on
the same terms as `config.yaml` — written only by `posse promote`, hashed
into `promoted.json`, in no session's writable set, and walled from persona
commits in the constitution repo as `rhq/runtimes`.

What that means the first time you run the new binary: a config home whose
`promoted.json` predates this release names no `runtimes/` entry, so the
launch verify reads `unpromoted runtimes/<name>.yaml` and **every dispatched
launch refuses** until you promote. That is the fence working. The ritual is
`make install` then `posse promote`; `posse promote` does not itself run the
launch verify, so the two cannot deadlock.

One thing to do before promoting: any `runtimes/*.yaml` you placed at the
config home by hand must be committed to the constitution repo first (as
`rhq/runtimes/<name>.yaml`). Promote copies out what the commit carries and
removes what it does not, printing each removal — so an uncommitted overlay
leaves, loudly, rather than quietly staying in force. `posse promote
--dry-run` shows the whole ratification diff, including the arriving and
departing overlay files, and writes nothing.

**`pulse_renag_max:` is retired, and `state/pulse.yaml` is two fields wide.**

An unchanged shop condition now repeats at one fixed `pulse_renag:` (default
30m) instead of doubling 30m → 60m → 120m up to a `pulse_renag_max:` of 4h.
117.3h of one shop's `dispatch-watch.log` says the ladder never ran: 397
deliveries fell into 386 episodes of one unchanging condition set, 11 of
those repeated once, and not one twice. The doubled interval was computed,
written to disk and read by nothing, and the cap never bound at all. The
condition set churns faster than the ladder climbs — a changed fingerprint
is a fresh prompt, and that is the common case by 35 to 1.

The delivery record shrank with it. `state/pulse.yaml` carried six fields:
an observation snapshot (`at`, `conditions`, `fingerprint`) that no reader
in the codebase has ever parsed back, the retired `renag_interval`, and the
two that actually dedup delivery (`prompted_fingerprint`, `prompted_at`).
Only those two are written now.

**What you may need to do.** Nothing, in either half. A `pulse_renag_max:`
still in your `config.yaml` is inert rather than an error — nothing asks for
the key — and you can delete it whenever you next edit the file. An old
six-field `state/pulse.yaml` loads its two surviving fields, so a watch
restarting across the upgrade does not re-prompt a set it already delivered;
the first tick rewrites the file two keys wide. Two things to know: if you
were leaning on the ladder to quiet a long-lived condition, `pulse_renag:`
is now the only lever and the interval it names is the interval for as long
as the condition stands; and if you were reading `state/pulse.yaml` to see
what the last tick observed, it no longer answers that — the watch log's own
`pulse:` line carries the same keys, dated by its pass header.

**Automatic paid overflow is removed: a tripped plan guard parks the work
that would spend the meter it read, and chooses no provider (ADR 0010 §1).**

`plan_guard_overflow:` and `plan_guard_overflow_cap:` are gone, and so are
the PID `overflow: false` opt-out, the parity/tier eligibility ladder behind
the move, and `$StateDir/overflow.log`. What a threshold trip does now is
what it did for every bead the move never took: beads whose runtime spends
the guarded meter park with the trip's own line, and beads on any other pool
launch ungated (ADR 0013 §3). A blind guard behaves the same way and always
did.

**What you may need to do.** Nothing, unless you had set one of the two
keys. If you did, dispatch prints one stderr line per pass naming it as no
longer read — not silence, and not a "that is not a percent" typo line,
because a brake you still believe in must not disappear quietly. Delete the
key when you next edit the file. Where you want paid work to continue past a
trip, name the runtime yourself: `runtime:` on the PID, or `--runtime` on
the pass; that choice was always honoured and still is. A `overflow: false`
line left in a PID is inert — it only ever refused a move, so nothing is
lost by it going unread. An existing `overflow.log` is left exactly where it
is: nothing reads or writes it any more, and it is your record of what the
mechanism did while it ran.

Everything the removal was measured against is untouched: the guard's
complete per-bead decision table including the blind/headroom rules, the
local pool meters (`grok_guard_week:` and friends), `budget_pass:` /
`budget_day:`, `uncounted_cap_<runtime>:` with its ledger and writability
checks, tier safety, and rolling dispatch.

**An unavailable model is no longer substituted: the launch says so and
opens on what you asked for.**

Until this release, a tier whose model the account could not serve was
quietly moved. The launch walked config `tier_fallback:` — default `strong`
→ `standard` — opened the session on whatever it landed on, and wrote a
`fallback:` line into the session meta so `posse list`, the cockpit, the
relaunch receipt and dispatch could all say the session was not running the
pair its PID names. That is gone (ADR 0003 §3). Availability is advisory
now: the check still reads the catalog and still prints one loud line, and
then the session opens on exactly the runtime, tier and model that were
resolved for it.

```
richard: tier strong wants claude-fable-5-1 — unavailable on this account;
launching as asked, and only an explicit --runtime/--tier/--model or a PID
change moves it
```

**What you gain and what you lose.** The runtime itself may refuse a model
it cannot run, and nothing behind posse will pick another one for you — an
unattended dispatch against a model the account has lost now fails where it
used to continue on a cheaper one. Against that: a PID with `tier_floor:
strong` is no longer refused its launch during an outage, because nothing
falls below the floor any more; and per-tier spend, session identity and the
work prompt's own header stop being three surfaces that had to agree about a
substitution. The removal was measured before it was made — over 2026-08-25
→ 2026-09-06 on this instance's own catalog log (509 reads, 137 successful),
no launch was ever substituted, and the 336 reads that answered 401 were
UNKNOWN, which never substituted anything by construction.

**What you may need to do.** Nothing. A `tier_fallback:` still in your
`config.yaml` is inert rather than an error — nothing reads the key — and
you can delete it whenever you next edit the file. Sessions created before
the upgrade keep the pair they are really running: their meta's `runtime:`
and `tier:` are untouched, `posse relaunch` replays that pair rather than
re-resolving it, and dispatch still tells the persona which tier it is
actually thinking at — it now compares the meta's pair against the bead's
resolved one instead of reading a mark. The `fallback:` line in an existing
meta is simply ignored, and is not rewritten; the `⤵️fallback` tag is gone
from `posse list` and the cockpit, and `FALLBACK:` from the relaunch
receipt. Everything else on this page stands: tier precedence, `tier_floor:`,
the budget step-downs, and the catalog's own lease, cooldown, forced probe
and `model_preflight:` off switch.

**The herdr event subscription is gone; polling and bounded reconciliation
own readiness on their own (ADR 0016).**

Nothing to do — no config key changes, no promote, no state file. `posse
dispatch --watch` no longer opens a Unix socket to herdr, and neither does
`posse cockpit`; the two goroutines, the reconnect schedule and the pane-set
bookkeeping that came with the subscription are gone with it. The watch loop
still takes its next pass the moment a leg it was CARRYING lands — that is
the completion of a wait the process already owns, not an event — and
otherwise on its existing timer and backoff, unchanged. Both cockpit modes
still refresh on their two-second tick.

What you may notice: the `herdr events unavailable — polling` and `herdr
events restored` lines are gone from the watch log, and so is `settle hint
· …`. If you were reading those to tell whether herdr's socket was up, it
is `herdr` itself that answers that now. The measurement behind the removal
is on ranger-base-4dxpo: on this shop the subscriber woke a pass zero times
in 142 passes over 15h31m, and a seat with ready work reached its next
dispatch at p95 2m6s (max 2m48s) inside a 3m reconciliation interval.

### Security

**The hooks lockdown ships as a policy drop-in you install,
`etc/claude/managed-settings.d/30-posse-hooks.json` — and it is the one
change in this family that is not safe to make halfway.**

*Affected: nobody automatically. posse installs nothing here; this is a file
you hand to `install` as root, or do not.*

The file does two things in one change, because either alone is worse than
neither. It sets `allowManagedHooksOnly`, which is the only setting anywhere
that makes the runtime refuse a hook a persona planted in a settings file it
can write. And it re-declares the two hooks this crew actually runs — the
bd argv gate on `PreToolUse`/Bash and herdr's state reporter on
`SessionStart` — at the policy tier, where a persona cannot reach them.
That second half is not tidiness. The runtime's resolver does not FILTER
hooks when the flag is set, it REPLACES the set with the policy tier's own
(claude 2.1.263), so the flag on its own does not harden a box, it disarms
it: the gate stops refusing and nothing prints.

**What changed since the note in the entry below.** That note said this could
only ship as a template with a placeholder, because the two hook paths had to
be absolute and a public repo cannot carry one box's home directory. It can
now be an ordinary drop-in beside the other two, on a measurement that note's
bead could not make without starting a session: **a hook command is
shell-expanded**, so `$HOME` carries both paths. The template
(`21-posse-hooks-lockdown.json.in`) is removed — two installable answers to
one question is one too many, and the drop-in is the better of them.

**The gate arm deliberately fails CLOSED, which `$HOME` makes necessary.** A
`PreToolUse` hook that exits non-zero-but-not-2 is fail-OPEN by Claude Code's
own contract, and posse runs sessions under a scratch HOME where
`$HOME/.config/posse/gate/` does not exist. A bare `exec` there would exit
127 and wave every Bash call through — the lockdown removing the fence it
re-declares, silently, for exactly the seats the fence exists for. The
shipped string tests for the gate and exits 2 instead. The `SessionStart` arm
is the opposite on purpose (exit 0 when absent): it blocks nothing by failing
and would otherwise print on every session start on the box.

**What you may need to do.** Nothing, unless you install it. If you do: any
hook you add to `~/.claude/settings.json` afterwards is inert until it is
added to the root-owned file too, plugin hooks stop unless the plugin is
managed, and `statusLine` becomes policy-only. That cost is permanent and it
is the point. Verify by running the gate, not by looking at the file — a bad
install is silent and the wrong way round. Fully reversible: delete the file,
restart the session.


**The launch also pins the settings FIELDS whose value is a command, which
an `env` pin cannot reach at all.**

*Affected: every build before this one.*

A settings file carries more than an `env` block. Nine of its top-level
fields hold a command string the runtime runs on its own account —
`apiKeyHelper`, `proxyAuthHelper`, `awsAuthRefresh`, `awsCredentialExport`,
`gcpAuthRefresh`, `otelHeadersHelper`, `statusLine`, `subagentStatusLine`,
`fileSuggestion` — and setting an environment variable does not touch one of
them. They now travel pinned in the same `--settings` payload as the env
rows, and the drop-in for the root-owned policy tier ships as
`etc/claude/managed-settings.d/20-posse-field-pin.json`. The table, and the
three-arm measurement behind it, are in `internal/posse/fieldpin.go`.

**What you may need to do.** Nothing, unless you set one of those fields
yourself, in which case the pin now wins over it for posse-launched sessions
and the row is the place to change it. Two names in the runtime's own list
are deliberately *not* pinned and the file says why for each: `processWrapper`
resolves by a rule that skips an empty string, so the only value that closes
it is a real launcher that then gets executed — an operator's call, not a
default; and `policyHelpers` is already refused unless it arrives from an
OS-admin source.

**The pin is all-or-nothing, and that is new information about the pin that
shipped before this one.** A single wrong-typed row makes the runtime
discard the whole `--settings` payload in silence — the credential dirs and
every env row with it, with nothing printed. A live check
(`RHQ_LIVE_CLAUDE=1 go test ./internal/posse -run TestLiveClaudeFieldPin`)
now grades the real rendered payload against the real reader, so a row that
stops being accepted is a red rather than a pin that quietly stopped
existing.

**Hooks are not covered here, and cannot be.** A higher settings scope
cannot refuse a hook a lower one planted: hook lists CONCATENATE rather than
replace (measured against a live user scope). The lever that works is
policy-tier only, and it takes any hook you rely on down with the attacker's
unless the same change re-declares it at that tier — so it ships as the
drop-in below, and not as something posse turns on for you.

**The launch now pins the environment variables that decide what a session
EXECUTES and where its traffic goes — not just the two that decide where it
keeps its credential.**

*Affected: every build before this one, on the same terms as the
credential-dir pin that shipped just before it.*

A settings file's `env` block is applied over the process environment at
startup and is inherited by every child a session runs, so any variable a
lower settings scope names reaches the tools. The credential-dir pin
(`ranger-base-rq83c`) closed the two names that moved a credential store.
They were not the only two: the same channel carries the names that hand a
shell, the dynamic linker, git or node something to run (`BASH_ENV`,
`DYLD_INSERT_LIBRARIES`, `GIT_SSH_COMMAND`, `NODE_OPTIONS`, …), and the ones
that decide which endpoint a session talks to and whose certificate it
trusts (`HTTPS_PROXY` and its lowercase twin, `NODE_EXTRA_CA_CERTS`,
`NODE_TLS_REJECT_UNAUTHORIZED`, `ANTHROPIC_BASE_URL`, …).

All of them are now pinned in the same `--settings` payload, at the same
scope and for the same reason: it is the one scope a launch can name that a
settings file cannot override. The values are not uniform and not guesses —
each is the spelling measured to deny the inlet while leaving the box's
existing behaviour exactly where it was, because the obvious choice is
wrong for several of them. `GIT_SSH_COMMAND=""` is not "no ssh command", it
is the command `""`, and it breaks every ssh remote; `DYLD_INSERT_LIBRARIES`
pointed at `/dev/null` aborts every child process it touches. The table and
the measurement behind each row are in `internal/posse/inletpin.go`.

**`GIT_EXTERNAL_DIFF` is deliberately NOT one of the pinned names**, and it
is the reason the sentence above can say "leaving the box's existing
behaviour exactly where it was" without an exception. It was pinned `""`
during development and taken back out before release, because pinning it
costs something no fleet should pay silently: git does not read set-but-empty
as unset, it execs `""`, so a `git diff` asking for **patch** format dies rc
128 with `error: cannot run :` in every session posse launches. Summary
formats never reach a diff driver and are untouched — `--stat`,
`--shortstat`, `--numstat`, `--name-only`, `--name-status`, `--raw`,
`--check` — and so are `git show`, `git log -p` and `git format-patch`,
because the log family leaves external diffs off unless you ask with
`--ext-diff`. That row cleared its own review on `--shortstat`, which is on
the second list and could not have shown a cost whatever the value was.

There is no neutral spelling to fall back on: every value in that name is
executed, and git's "use the internal diff" is the `--no-ext-diff` **flag**,
which an `env` block cannot supply. Pinning `diff.external` in config instead
does not work either, because the environment variable overrides config. The
protection was also thought never to be at the tier that matters most, and
that half of the reasoning turned out to be wrong — see the entry below: an
empty `env` row in the root-owned policy tier **does** reach a session's
environment, so this row at that tier would have cost the uncaged session a
working `git diff` as well, rather than doing nothing there. Either way the
price is the same porcelain, so the decision stands on the cost alone. It is
**not covered**, on the same standing as `GIT_CONFIG_COUNT` and
`GIT_CONFIG_GLOBAL` below: an attacker who can write a lower-scope settings
`env` block can still point this name at a program of their choosing and have
it run on the next `git diff` a session makes. The measurement is in
`internal/posse/inletpin.go` under `ALSO NOT COVERED`, and
`TestQATheExternalDiffRowIsPinnedWithItsCostOrNotPinnedAtAll` holds it there:
this name is pinned with its cost readable in its row, or absent from both
ends and named as a gap with a reason — never either one silently.

**What you may need to do about that gap:** nothing posse can do for you, but
if you shell `git diff` for patch output from anything that parses the
result, pass `--no-ext-diff`. That is worth doing regardless of this pin —
`diff.external` in any gitconfig and a `diff=<driver>` attribute reach the
same output with no environment involved at all. posse's own four `git diff`
readers each state a format for exactly this reason.

**What you may need to do about the rest of the pin.** Nothing: if you set
none of these variables deliberately, the pin overrides nothing — on the box
this was measured on, none was set anywhere. If you *do* rely on one of them
for your fleet (a corporate proxy, a custom CA, a non-default endpoint), the
pin now wins over it for posse-launched sessions and you will want to change
its row rather than set the variable outside.

**`make verify-policy-pins` is new, and it is the check that says whether the
policy drop-ins pinning your box are the ones this release ships.**

*Affected: anyone who has installed any of `etc/claude/managed-settings.d/`.*

Those three files are source here and root-owned copies there, and posse
installs neither — that is deliberate, and it means a change to one of them
moves nothing on your box until you install it by hand. Until now nothing
compared the two, so a file could sit a release behind in silence. That is not
hypothetical: on the box this was developed on, the drop-in kept a
`GIT_EXTERNAL_DIFF: ""` row for five days after the row came out of the shipped
file, and bare `git diff` died `error: cannot run :` in every session on the
machine for all five. Nothing could see it — both in-repo ends were correct and
already held equal by their own test, and the only witness was the environment
a session actually received.

The check reports three things per file against the main checkout's `HEAD`:
**STALE** (installed, not these bytes), **MISSING** (shipped, not installed)
and **EXTRA** (a `*-posse-*.json` this repo no longer ships, still in force —
the same defect with the whole file retired instead of one row). A drop-in that
is not posse's is never a finding. Exit 0 clean, 1 findings, 2 no policy
directory on this box, which is *not* a pass. It installs nothing, removes
nothing and never runs `sudo`: a finding prints the line for you to type,
because writing that tier is a root change to a live system. It is on the
`make verify-box` roster, so it runs with the other live-box detective checks
rather than only when someone remembers it.

**The lesson underneath it, if you are reading this to decide something:** "an
empty string in the policy tier does not take" is a claim about one READER, not
about the tier. Measured 2026-09-11, an empty `env` row there reaches the
child's environment as a set-but-empty variable; whether that is harmless is
the per-reader question, and git's answer for `GIT_EXTERNAL_DIFF` is to exec
it.

`--settings` reaches only sessions posse launches. The scope that also
covers a claude you start yourself is the root-owned policy tier, and the
drop-in for it ships here as
`etc/claude/managed-settings.d/10-posse-inlet-pin.json`, pinned against the
same table. Installing it is a root-owned change to your box and posse does
not make it for you.

Two more git rows landed after the table did, and two names the table's own
fix spec listed are now written down as *not* covered rather than left out
silently. `GIT_CONFIG_SYSTEM=/dev/null` and `GIT_CONFIG_PARAMETERS=""` are
pinned: both hand git an arbitrary `core.hooksPath` past every other git row,
measured, and both have a neutral spelling. `GIT_CONFIG_COUNT` and
`GIT_CONFIG_GLOBAL` do the same thing and are **not** pinned, because
measurement said the cure is worse — a `GIT_CONFIG_COUNT=0` pin would switch
off posse's own git hooks redirect (the bd argv gate and your managed hooks
travel on that exact mechanism), and any `GIT_CONFIG_GLOBAL` value that
closes the inlet also replaces `~/.gitconfig`, after which git commits under
a hostname-derived identity at exit 0 rather than failing. Both are named in
`internal/posse/inletpin.go` under `ALSO NOT COVERED`, with the measurement,
so the file's claim that "a name that is not here is not covered" is
something a reader can now check. The family is narrowed, not closed.

One cost of the row that IS pinned, and it is not a Linux-only cost.
`GIT_CONFIG_SYSTEM=/dev/null` empties system scope for every git command a
session runs, and the visibility wall that keeps your addresses out of a
public repo is built by walking `git config --get-all user.email` across
every scope — so a `user.email` that lives in `/etc/gitconfig` is dropped
from that wall, with no error. Which file system scope IS depends on the git
binary rather than on one path: git reads its own build-time sysconfdir, so
`/usr/bin/git` and a distro git both read `/etc/gitconfig`, while a Homebrew
git on apple silicon reads `/opt/homebrew/etc/gitconfig` — which is the git
first on PATH on this repo's CI runner. Run
`git config --system --list --show-origin` in a shell where
`GIT_CONFIG_SYSTEM` is UNSET; git then names the file it wanted, and that
answer beats the paths in this paragraph. Run it inside a session that
already carries the pin and it reports on `/dev/null` and prints nothing,
which reads exactly like a box with no system config.
What survives the pin on a Mac is a *different* file — Apple git's
own bundled config under `/Library/Developer/CommandLineTools`, which this
variable does not govern, which is why `osxkeychain` and `init.defaultBranch`
are byte-identical either way — and that file is not the scope this row
empties. So the cost is zero on a box with no `user.email` in system scope,
and that is a property of the box rather than of the platform: the box this
was measured on has no `/etc/gitconfig` at all. Any box that does — a Linux
box, a CI image, a Mac someone put an identity on — is one address short.
The row stays pinned, because it closes a `core.hooksPath` inlet that fires;
whether a box in that position wants it at all is an open operator call and
is not settled here. `TestQATheGitConfigSystemPinKeepsASystemScopeIdentityLiteral`
measures both halves — the drop, and this paragraph — so the note cannot go
stale. Superseded by the gh ranger360ai/posse#15 entry above
(ranger-base-t301k): the row now carries git's own system-scope path instead
of `/dev/null`, so this cost is gone, and the drop-in no longer carries it.

**A persona session could commit your constitution — the PIDs every future
session runs under — and nothing refused it.**

*Affected: every build before this one. Two walls added, both on by default.*

The gates already fenced the *command* (`posse promote` is denied in every
crew PID) and the *form* (an unqualified commit is refused in a shared
checkout), and under `cage: seatbelt` the constitution area was never
writable. Under `cage: shims`, which is what most personas run on, nothing
checked the *path class*: a session could rewrite `rhq/agents/*.md` and commit
it like any other file, and the next promote would put its own edits in force.

The `prepare-commit-msg` hook now carries a third arm. A commit from a session
carrying `RHQ_PERSONA` is refused when it touches `.claude/settings.json` or
`.claude/settings.local.json` in any hooked repo — that file holds the deny
list fencing the session's own destructive commands — and, in the repo whose
top level has `rhq/agents`, when it touches `rhq/agents`, `rhq/config.yaml`,
`rhq/recipes`, `rhq/skills` or `rhq/envs`. Your own shell carries no marker
and is untouched. The refusal names the paths and tells the session to stage
what it means somewhere outside the class for you to apply.

Behind it, the launcher will not fast-forward a session branch whose diff
touches those paths: it reports and leaves the branch alone for you to read
and land. That half runs in your process, so a session cannot scrub its way
past it — which the hook's arm, keyed on an environment variable, can be.
`core.hooksPath` still defeats every hook-tier gate.

Reinstall the hooks in repos you have already hooked (`posse gates
install-hooks <repo>`); a dispatch into a repo refreshes it automatically.

**...and the walls above go stale in every repo no session enters — including
the one that holds the constitution.**

*Affected: every build before this one.*

The hook bodies are compiled into the binary, so every installed hook is a
*copy* of the render that was current when someone wrote it. Only `posse gates
install-hooks` and a dispatch re-render one, and a dispatch refreshes the repo
it was cut from and no other — so a repo that never holds a session keeps
whatever it was given, indefinitely. That is how a constitution repo can run a
`prepare-commit-msg` without the arm above for hours after the arm shipped:
the wall existed exactly where sessions launch, and nowhere else.

`posse promote` and the `posse dispatch --watch` preamble now sweep every repo
`beads_visibility:` names and print the ones whose hooks are not this binary's
render — stale, foreign, or never installed — naming the repo and the command
that fixes it. Both report and rewrite nothing: a hook rewrite in a shared
checkout is a change you should type. A configured repo that is absent or is
not a git repository is skipped, not reported, and an instance with no
`beads_visibility:` block hears nothing at all. `make verify-hook-freshness`
in a posse checkout is the same question on demand.

**The bd argv gate you installed by hand went stale the moment the source
changed, and nothing told you.**

*Affected: every build before this one, on any box where the gate is
installed. Reports only — it installs nothing.*

`scripts/bd-argv-gate.{sh,py}` is source; what fences your box is the copy a
PreToolUse hook names in your Claude settings, installed by hand because posse
renders no box-wide hook (ADR 0015 §3). So a fix landing in this repo moves
nothing, and the copy falls behind in silence — which is how a wrapper that
failed OPEN on any bd call not on a command's first line stayed live after the
fix for it had landed.

`make install` now ends with that comparison, and `make verify-gate-freshness`
asks it on demand. It resolves the wrapper out of your settings rather than
assuming a path, compares both files against the main checkout's HEAD — never
a worktree's, so no unfinished branch is ever prescribed for a box-wide hook —
and then runs the installed wrapper three times, because a byte-perfect gate
with no working `python3` under it passes everything: an allowed verb must get
through, a denied one must be refused by the parser rather than by the
wrapper's own fallback, and an unrelated command must be untouched. A finding
prints the one line to type — a line written to survive the gate it repairs.
A promote is never failed by it, and a box that never installed the gate hears
nothing.

### Changed

**A verify bead's checklist is now the closed bead's own acceptance, read off
that bead — the harness no longer guesses one from the closing persona's PID.**

*Affected: the description `verify_labels:` closes are filed with. No config
key, queue guarantee or default changed, and nothing to do on upgrade.*

The section used to carry a `done when` line mined out of the CLOSER's
`## Intents` table: the row whose intent slug word-matched one of the bead's
labels or its issue type, and where nothing matched, that persona's whole
table quoted and marked unmatched. In its place is one line pointing at the
closed bead's own description as the checklist — and where the bead has no
description, an `acceptance: MISSING` line telling the verifier to record
that as the verification's limit instead of inventing completion criteria.

Why, measured over one shop's whole queue on 2026-09-06 (2229 beads, 2100
closed, 1048 of them carrying a verify label, closed across 25 days): of the
203 verify beads the rule actually filed in that window, the inferred row
appeared in ZERO, and no close of one cites it. Re-run against the matcher as
it stood, 379 of the 1048 closes would have earned a row — and those 379 rows
are TWO distinct sentences between them, 359 of them identical. The cell is a
property of the closing persona's PID and the bead's type, never of the task,
so it could not carry a criterion the task's own acceptance did not already
own; of those 379 source beads, 279 descriptions already said "test".

It also removes an injection surface: operator-written PID prose no longer
reaches a description whose per-close dedupe markers are found by line. The
new line interpolates nothing but the closed bead's own id. The PID
`## Intents` table itself is unchanged and still required — `posse agent
check` lints its header — it is only the harness that stopped reading it.

If your verify beads were thin because the tasks behind them were thin, they
now say so out loud rather than filling the gap with a generic sentence. That
is the intended trade (ADR 0006 §4).

### Fixed

**posse can now tell a prompt somebody typed from the next-prompt suggestion
claude writes into an empty box: the composer is read a second time WITH its
escape sequences, and a box drawn entirely faint is claude's own text.**

*Affected: every reader of a claude pane's composer — `posse status` / the
cockpit's G2 row, the settle judgment, and the read-back `posse prompt` does
after it submits. Nothing to do on upgrade; no configuration.* The release
above dropped the `settled-unsent:` row while a seat has live background
work, and said out loud what it did not reach: a settled seat with NOTHING
running whose box previews a suggestion was still filed `settled-unsent:` on
every tick, by a row nobody could make go false — nobody typed the text, so
nobody could clear it.

herdr's region preview is plain text, so the two cases arrive identical. The
escapes are one call away and they are not: measured over 77 reads of every
idle claude pane on one box, 20s apart (herdr 0.8.2, claude manifest
2026.09.04.1), a suggestion is drawn faint every single time — 60 of 60 — and
an empty box carries no faint run at all, which is what rules out the pane's
theme and herdr's rendering as the explanation. posse now reads the composer
once more through `herdr agent read --format ansi` when, and only when, the
box holds text no store claims, and treats a body whose every printing
character is drawn faint as claude's own.

Three readers change, and all three only REPORT: the G2 row goes back to its
plain `settled:` shape and says which reading changed it, a settle behind a
suggestion is judged instead of being held unjudged forever with its seat
unrefilled, and `posse prompt` stops warning that a prompt it delivered
successfully "was typed but not submitted" — that warning fired because the
box a successful submit leaves behind is usually not empty.

One reader deliberately does not change, and it is the one that types.
`posse dispatch --resume` still refuses to re-prompt a holder whose box is
drawn faint, and now says so in its own line. Half of the measurement above
is missing: that a line somebody TYPED is *not* also drawn faint has been
measured zero times, and if it were, a resuming pass would type on top of a
prompt the operator is still writing. Retiring that refusal needs one run of
`scripts/verify-ghost-composer.sh` from an uncaged shell.

Every failure of the new reading answers "not a suggestion": a herdr that
will not read the pane, a screen with no composer in it, a read that cannot
be joined to the preview posse already has. Each one leaves the box a hold
and every caller behaving exactly as it did before this release.

**The shop check stopped sending the coordinator to clear a prompt claude
had written itself: a seat waiting on its own suite run files no
`settled-unsent:` row, whatever its composer previews.**

*Affected: `posse status` / the cockpit's G2 row, for a claude seat that
went idle with background work still running. Nothing else reads it this
way.* Dropping that row required an EMPTY prompt box, and a settled claude
pane rarely has one — it draws its own next-prompt SUGGESTION there, which
previews in `prompt_box_body` character for character like typed input
(herdr 0.8.2, claude manifest 2026.09.04.1: one plain-text region, no
typed-vs-suggested anywhere in it) and is in no store to check it against,
because claude logs submits and never suggestions. Measured 2026-09-10
~22:30Z: two seats idle behind their own suite runs, boxes previewing "keep
waiting, then commit and close" and "ping me when it's green", both filed
`settled-unsent:` on every tick — and a coordinator that obeys that row
types the suggestion back into a working seat.

Live background work now drops the row whatever the box holds. That is a
deferral, not a silencing: when the work ends the footer's task summary goes
with it, and a box that really is holding an unsent prompt files its
`settled-unsent:` row on the next tick, unchanged. A settled seat with
nothing running is judged exactly as it was, and so is every other reader of
the composer — `posse dispatch --resume` and the settle judgment both
already treat live work as a wait.

One thing this does not reach, said out loud: a seat with NOTHING running
whose box previews a suggestion is still filed `settled-unsent:`. The row is
right — it is a settled holder — and only its subtype is wrong.

**A posse command run inside a session read that session's queue whatever
repo it was asked about — so a shop with more than one `beads:` directory
could see one repo's beads labelled as another's.**

*Affected: shops with more than one `beads:` repo configured, wherever a
posse command runs inside a dispatched or crew session. No action needed on
upgrade beyond running the new binary.* posse launches every session with
`BEADS_DIR` naming that session's store of record (ADR 0055), and bd
resolves `$BEADS_DIR` **before** its working directory. The bd runner set
the child's working directory and nothing else, so `posse ready`, the
cockpit's scans and a dispatch pass typed inside a session all read the
session's store while stamping the rows with the directory they had meant to
query. An exact bead id did not tell you which repo held it. A single-repo
shop never saw it, and neither did any process whose inherited value already
agreed with every configured directory.

MEASURED 2026-09-10 on the pinned bd 0.50.3, two single-row stores: with the
working directory in B and `BEADS_DIR` naming A, `bd --no-daemon list
--json` returns A's row — exit 0, nothing on stderr.

Every bd call posse makes now binds its store explicitly: `BEADS_DIR` set to
the requested directory's own store — the same resolution the census, the
seatbelt writable set, the cage mount and the launch line already take, so
they cannot disagree — and shed entirely where that directory has no store,
because an inherited value must never stand in for one. A call that names no
directory is unchanged and still inherits the session's binding; it named no
store either. Nothing changes for a bd you type yourself: leave `BEADS_DIR`
alone, and shed it for the one call that wants another repo's graph
(`env -u BEADS_DIR bd …`).

**A settle could hand a persona's seat to a second bead while the first was
still working in it — three times in two hours on 2026-09-06, one of them a
two-seat lane running 3/2.**

*Affected: any `--watch` loop (the rolling Run). No action needed on upgrade
beyond running the new binary.* A seat this Run fired into is occupied until
**that bead** settles (ADR 0028 §3), but the release was keyed on the seat's
NAME: whichever bead's settle was judged next deleted whatever hold the seat
happened to be carrying. Those are two different moments — each leg waits in
its own goroutine and drops its result in a channel that nothing drains until
the main loop reaches its gather — so an ordinary fire pass routinely puts a
new bead on the seat in between, and the stale settle then retired a launch
minutes younger than itself. The refill that runs immediately after hired
into it.

MEASURED in `state/dispatch-watch.log`, on a verify lane of two seats:
`ranger-base-6z06r` settled at 14:50:18, the pass fired `ranger-base-hr5j4`
into that lane's second seat at 14:53:18 and correctly told the next bead in
the same lane `qa lane busy: …` — and twelve lines later `↻ refill for
settled seat <that seat> (ranger-base-6z06r settled)` gave that same bead
`seat 2/2` on it while hr5j4 was still working there. The seat-idle ticker said so on the same pass: `previous
settle not observed (last event is ranger-base-hr5j4's launch) — no honest
window`. The other two that day are the same fingerprint with a slower fuse:
the hold was dropped by a stale settle, the seat stayed benched for a while
on the live `working` reading alone, and the moment that agent went idle —
mid-bead, behind its own suite run — the seat read free and was hired into.

A settle now releases only the hold that names its own bead, and says so when
it does not (`↻ <seat> stays held by <bead>: <other> settled, …`). Nothing is
stranded by the refusal: `reconcileSeats` already releases a hold whose seat
has no live session, at the head of every fire pass and every refill, on
evidence rather than on absence.

**A cage image built from a dirty checkout could read CURRENT against a
different dirty checkout, and `posse promote` could not show you the diff it
was asking you to ratify — both whenever an external diff driver is
configured, which at the time every inlet-pinned session was.**

*Affected: `posse cage`'s staleness verdict and the live pin's skip line, and
the ratification diff `posse promote` (and `--dry-run`) prints. No action
needed on upgrade.*

`git diff` runs an external program when one is named — by `diff.external` in
any gitconfig, by a `diff=<driver>` attribute, or by the `GIT_EXTERNAL_DIFF`
environment variable, which posse's own inlet pin set to the empty string
while these two readers were broken. Git does not read set-but-empty as
unset: it tries to exec `""` and the diff dies. Two readers had never been
given `--no-ext-diff`. (The pin no longer carries that row — see the Security
section above — which does not retire the fix: the other two spellings need
no environment at all, and the dropped row leaves the variable settable by
anyone the pin was written to keep out.)

The quiet one was the cage staleness fingerprint. It hashed `git diff HEAD`
and dropped the error, so under a driver *nothing* from the tracked half
reached the hash and every dirty tree fingerprinted the same — a stale image
read as current, with nothing printed to say so. It now states the diff
format like the credential scan does, and a fingerprint that could not read
its input is no longer a fingerprint: the version comes back empty and the
comparison says `unclear`, which claims nothing either way.

The loud one was `posse promote`. Its ratification diff — the only preview of
what a constitution promote is about to put in force — printed `could not be
read … ratify by hand before trusting this promote`, every time, in every
pinned session. It reads now.

The third site was not a reader at all: it was the check posse *tells you to
run*. The commit wall's refusal, AGENTS.md's landing checklist and NOTES.md's
`.beads/issues.jsonl` note each prescribed a bare `git diff HEAD -- <paths>`
as the way to see what a path-limited commit will take — and in a pinned
session that command exits 128 and prints nothing but the driver's death, on
exactly the non-empty case it exists to detect. A clean path exits 0 and looks
fine, which is why nobody hit it first on the day it mattered. All three
prescribe `git diff --no-ext-diff HEAD -- <paths>` now. The refusal is hook
text, so a repo that already has the hook needs `posse gates install-hooks`
(or the next launch that re-renders it) to print the runnable form.

**Four shipped sentences that spell the promoted set out for an operator now
read it instead of repeating it, so `runtimes/` is in all four.**

*Affected: `posse` usage, the `posse init` stamp line, the `posse gates`
all-clear, and the constitution commit wall's refusal — the last one needs
`posse gates install-hooks` (or the next launch that re-renders the hook) to
reach a repo that already has it.*

`runtimes/` joined the promoted set above, and the sweep that landed it
reached every prose site and no OUTPUT site. Four sentences kept naming four
of the five paths, and nothing in the suite asserted any of them — which is
why the sweep and the suite both stayed green. The sharpest was the commit
wall: it refused a persona commit on `rhq/runtimes/claude.yaml`, printed the
class line naming `rhq/runtimes`, and one line above explained the class with
a list that omitted the path it had just refused. The other three are the
sentences that tell an operator what the promoted set IS — at the moment of
refusal, at the moment of seeding, and in the verb's own help.

All four now render `PromotedProse`, one reader of `PromotedPaths` like the
copy, the removal, the manifest, the launch verify, the seatbelt grants and
the wall's own path class — so the next member of the set widens them in the
same edit. Seven pins read the shipped text back and measure it against a
written-out spec, and the spec is written out on purpose: a case list
generated from `PromotedPaths` shrinks with it silently.

**`posse promote`'s help now says the verb REMOVES what the constitution
commit does not carry.** It enumerated what promote never touches (`envs/`,
`state/`, `personas/`) and said nothing about what it takes away, so a
`runtimes/` overlay placed at the home by hand read as untouched. It is not —
it leaves, loudly, printing the removal — and the verb's own help is where
that belongs, not only the Upgrading note above.

### Added

**The bd argv gate now refuses `bd close` typed in a session worktree that
still holds uncommitted paths, and names them.**

*Affected: boxes running posse's dispatch with the gate installed as a
PreToolUse hook. Needs `posse promote` after `make install`, like every other
change to `scripts/bd-argv-gate.{sh,py}` — the gate that fences your box is
your installed copy, and `make verify-gate-freshness` says when it is behind.*

Only commits leave a session worktree: the launcher fast-forwards
`posse/<session>` onto the repo's branch when the bead closes, and whatever is
uncommitted stays in a tree that is retired. A close typed over dirt therefore
claims work nothing carries. One bead closed naming four deliverables whose
branch reflog was a single "Created from main", and a day later a pin file
carried three of those claims, all false at HEAD.

The refusal lists the paths and both ways out — commit them under the bead id,
or discard them — and it fires only where the dirt can be the closer's own: in
a linked worktree on a `posse/` branch. Your shared checkout is silent however
dirty it is, because there the uncommitted files belong to whoever else is
writing in it. So is a clean session tree, a detached HEAD, and any tree git
declines to answer about; git runs at all only on a line whose verb resolved to
`close`, so no other command pays for this.

**It is cooperative, and it says so in its own refusal** (ADR 0025): a
PreToolUse hook holds the runtime's ordinary path and nothing stronger, and
`git checkout -- .` walks around it — which is the point, since only the
persona in that tree knows whether the paths are work. The belt behind it is
operator-side and already shipped: a close that leaves dirt gets `closed dirty
[…]` written under its own close comment on the bead, and a P1 filed back at
the closer.

**`posse status` and every `dispatch --watch` pass now name a second bd
store sitting beside a redirect: `second store: ~/src/<repo>/.beads holds
beads.db, issues.jsonl beside a redirect to ~/src/<instance>/.beads — bd
follows the redirect today and this store answers the day it is lost; delete
it (ADR 0012 D3)`.**

ADR 0012 D3 bought ONE store of record: the database lives in the instance
repo and the working copy's `.beads/` holds a redirect to it — a second
mount point, not a second store. The September 2026 adherence audit found
the rejected shape sitting in the public checkout anyway: a `beads.db` three
weeks old beside the redirect, its shared-memory file touched that morning.
Nothing was wrong that day, because bd resolves the redirect first — and
nothing anywhere would have said so on the day the redirect file was lost,
when a three-week-old graph would have answered every `bd ready` at exit 0.
A wrong graph that exits 0 is the whole failure: the loop dispatches, the
beads it names are stale, and every surface reads as a working shop.

Both surfaces print the same bytes, so one grep finds them. A redirect bd
will NOT follow — an absent target, an empty file — takes the other
sentence, because there bd is already reading the local store and deleting
it would leave bd with no graph at all.

**It reports.** It refuses nothing, deletes nothing, and does not move
`posse status`'s exit code: D3's exit hatch is one `rm` an operator types,
and posse deleting a database nobody asked it to delete is a worse incident
than the stale graph this prevents. A repo whose `.beads/` holds its own
database and no redirect is every ordinary bd repo and says nothing; the
watch loop says a standing finding once rather than on every pass.

**The watch preamble now names the config home's promote-anchor state, once
per loop: `constitution: promoted <sha> <date>`, `constitution: seeded
<date>`, or `constitution: never promoted — no promoted.json`.**

`promoted.json` is what the launch verify checks the home against, and an
ABSENT one is by design not a mismatch — every home that predates the
manifest and every `RHQ_HOME` test rig must keep launching. The consequence
was that a manifest deleted by accident (a cleanup script, a botched restore,
an `rm -rf` one directory up) was invisible on every surface, forever:
nothing said the anchor had gone, and every launch went on verifying clean
against nothing.

This is one read-only line, printed beside the hook-wall sweep at the top of
the log a `--watch` loop writes, and it changes no launch behaviour — it
refuses nothing, degrades nothing, and absence still launches exactly as it
did. It also claims nothing against a session that means it: one that
re-stamps the manifest with its own hashes leaves a home that reads
`promoted` here, which is why ADR 0015 §3 calls the manifest a fence against
accident and drift rather than a wall. What it buys is that an accidental
deletion is visible the next time you read the log instead of never.

**A dispatch pass now RETIRES a session worktree it can prove is finished
with, instead of leaving it standing forever. `retire_tree_after:` (default
`1h`) is the dial and `off` restores the old behaviour.**

The tree of a dispatched bead was only ever removed inside `posse kill`, and a
kill only runs while herdr still lists the session's workspace — so a herdr
restart, a pane closed by hand, a crash, or a kill that lost the launcher-lock
race left the tree standing with nothing in posse that would ever take it.
Measured on one box before the change: 70 session trees, 8 with a live
session, 38 dead, clean, closed and fully landed, 712M of disk, and 51 of the
89 lines of `posse worktrees` saying "nothing unlanded".

The landing sweep now takes those, and only those. All four facts are read
fresh, at the moment of the retire, with the launcher lock held and the last
two read again inside it: the bead reads **closed** in the store of record;
`posse kill`'s own refusal is silent, which means the tree is clean and every
commit is measured onto the base by patch-id AND byte-for-byte; herdr proves
the session gone on the same evidence the meta prune already required; and
nothing has written to the tree's git dir inside `retire_tree_after:`. Every
question that cannot be answered keeps the tree — a herdr that will not
answer, an empty board, a meta written against another server. It prints one
`⌫ <bead> <branch> retired: …` line per tree, `--dry-run` says "would retire"
and removes nothing, and a tree kept for anything but the grace says which
fact kept it, on every pass it is true — unless the same pass already
reported that tree in a landing line, which names the same work and the way
out, and is not worth saying twice.

Never retired unattended, at any age: an open bead's tree, a dirty tree, a
tree no bead record accounts for, and any commit whose landing is somebody's
decision (a `-x` trailer, a hand-resolved replay) rather than a measurement.
Those keep printing what they printed before, and `posse worktrees` is still
where you decide them by hand.

**`posse worktrees --retire` runs that same predicate on demand, and the
listing stops telling you a human can retire the tree.** `--retire` walks
every tree under one blocking launcher lock — `--land`'s shape — and prints
one line each: `⌫ … retired: <why it was safe>`, or `◑ … kept: <the fact that
failed>`. It says the two keeps the unattended sweep swallows (a tree inside
its grace, the dial turned off), because a pass keeps those quiet to stay
readable and a person who just asked is owed an answer about every tree.
**It takes no `--force`**: `posse worktrees --retire --force` is refused as
an unknown flag rather than accepted and quietly ignored, because `--force`
stands down the one refusal that exists to say no while something would be
lost, and it stays the two-command hand recipe that refusal prints. The plain
listing now carries the verdict without acting on it — `retirable — the next
pass takes it`, `kept: <the fact>`, or ADR 0006's sentence for a tree no bead
record accounts for. The sentence it replaces, `a human can retire the tree`,
was printed for two weeks at nobody: measured on one box, 38 trees it was
true of and not one of them ever taken.

**`posse list` and `posse gates <persona>` now say which permission mode each
session's PANE is in — and say plainly when they cannot tell.**

A launch line is a claim about the launch, not a fact about the process. A
hand relaunch, a drifted template, or an argv path that dropped a token all
leave a session in a mode nobody typed, and nothing surfaced that: sessions
have sat blocked on approval dialogs for hours because the flag posse types
was the only thing anyone could read. Every persona row of `posse list` now
carries a `mode:` token read off the live screen tail, and `posse gates
<persona>` reports the same per live session with the reason attached.

The three runtimes do not offer the same contract, so the field is
three-valued per runtime rather than "a mode or a blank" (measured on claude
2.1.251, codex-cli 0.150.1 and grok 1.0.5):

- **claude** names all six modes in its footer — three of them without the
  word "mode" (`accept edits on`, `bypass permissions on`, `don't ask on`),
  which is why the reader matches names and not a pattern. A modal dialog
  REPLACES the footer, so a pane sitting on one reads `mode:?covered`: it
  proves nothing about its own mode, and that is the state worth seeing.
- **grok** names two of six on the composer border (`auto`,
  `always-approve`). The other four, and a pane still on the startup splash,
  render nothing at all and read `mode:?unnamed` — four modes and an unknown,
  never "default". `always-approve` is also what `~/.grok/config.toml`
  produces with no flag, so the report says the mode and not which layer set
  it.
- **codex** renders no approval policy on any screen. Its column is a
  permanent `mode:—`, costs no pane read, and is deliberately not the same
  token as an unknown somebody could close with more work.

Nothing types into a pane to obtain this, and nothing reads the launch
command sitting in the pane's own scrollback. A mode is a default
disposition, not a promise not to block (ADR 0035 §4): the `mode:` token and
the `working`/`blocked` state stay separate facts. This is the compensating
control ADR 0035 §3 names for grok, which gets no second mode layer.

Which reader parses which screen is measured in Go against that CLI's own
captures — there is no yaml key for it, deliberately (ADR 0057). A CLI posse
has not measured lists as `mode:?` with its own name in the reason, never as
a mode and never as codex's measured `mode:—`; onboarding a different screen
is a reader in `permissionmode.go` plus the captures it was measured against.
A `pane_mode:` line in a runtime profile is not read — it warns as an unknown
key, like any other declaration nothing consumes.

**A dispatch pass now files a bead when CI is red on `main`, and says on
that bead when `main` is green again (`ci_workflow:`, on by default where
there is a GitHub gate to read).**

Merge-back fast-forwards a bead branch onto `main` and opens no pull request,
so the repo's CI workflow is the only gate a commit on `main` ever passes and
nothing runs before it lands. Nothing said so anywhere. Measured on this
repo's own `ci.yml` over its whole 300-run history: green at 01:23Z on
2026-08-30, red at 01:53Z, and then **191 consecutive failed runs over five
days and ~120 commits** with nobody noticing. What that costs is not the reds
— it is attribution: for five days a red run said nothing about the commit it
was attached to, so a genuine break (the package not building at all, twice,
for over an hour each) was indistinguishable from the standing noise.
`gh run list` is a command a human has to remember, which is the same reason
the workflow exists at all.

So a pass reads the gate and files ONE bead — `-l ci-red,devops`, P1, `-t
bug` — carrying the streak, both ends of the episode and the two commands
that reproduce the reading. One bead per episode, never one per push: the
dedupe is an open bead carrying that gate's marker, read out of the store
rather than kept in the launcher, and a `cancelled` run is treated as no
verdict at all rather than as red or green. Over the same 300-run history
that files **7 beads in 6.6 days** against 196 red runs; counting cancelled
runs as red would file 16, as green 13. While it stays red the bead's number
is re-said on a doubling cadence — 1, 2, 4, 8, … — so a five-day red earns
eight comments and not 191. When the next verdict-bearing run on the branch
is a success, the bead is told which run cleared the gate — including when
the fix landed under some other bead entirely.

**It closes that bead only if nobody ever claimed it** — status still `open`,
no assignee. That is the one exception ADR 0013 §4 admits, ruled by the
operator rather than assumed here: a bead nothing was ever dispatched onto
grades nobody's record, which is the harm the section names. Six of the seven
episodes measured above self-healed, and each of those would otherwise have
been a dispatched session that reads one comment and closes — about six a
week. The moment a seat claims the bead the close is the seat's again: the
green half is then the comment it always was, naming the run that cleared the
gate and saying to close it, and the harness leaves it alone. A cleared bead
somebody holds does not suppress the next red either — the dedupe reads that
comment back and steps over it.

It abstains wherever it cannot read, and never renders as green. A repo that
has **no gate** — not a git checkout, no such workflow file, no `github.com`
origin — is silent about it, so a shop whose repos have no CI never hears
from this at all. A repo that **has** a gate this pass could not read — no
`gh`, an unauthenticated `gh`, a network that does not answer, no
verdict-bearing run — says so once per process, because that one reads as an
all-clear if it reads as silence. The
branch is the one `origin/HEAD` names (`ci_branch:` overrides), and
`ci_workflow:` present-but-empty turns the whole thing off, the way an empty
`verify_labels:` turns verify-after off. The reading happens OUTSIDE the
launcher lock and only the writes inside it, so a green pass never parks the
fire loop behind a network call.

One interaction worth knowing: verify-after does not file a QA bead for a
`ci-red` bead closed with no commits naming it — closing a bead because the
gate cleared itself built nothing for a session to verify. A `ci-red` bead
that commits DO name is verified like any other close, so a persona who
actually fixed CI still gets the gate.

**A watch pass now says when the launcher binary running it is behind its
own repo, and `posse status` answers the same question on demand.**

A stale launcher does not fail. It dispatches, merges back and files beads
exactly as designed — it just does so with the defects its own repo fixed
hours ago, and the beads it files are indistinguishable from real ones.
`git log` shows nothing, because `main` is perfect; it is the binary that is
behind. On 2026-09-04 a build sat at eight hours and 34 commits behind, two
of which each independently stop one merge-back block from being re-filed,
and the block was filed a fourth time 77 minutes after the second of them
landed — costing a dispatched seat a whole session re-deriving a verdict
that two commits on `main` already held.

The reading is the running binary's own build stamp counted against the
branch of the checkout it came out of, which the stamp itself picks out of
the repos this instance knows about; nothing a session worktree holds can
move it. `posse status` prints it every time, including "not counted" and
why. The watch loop prints it only when it is behind, and then on a doubling
cadence — at 1, 2, 4, 8, 16, 32 commits — so a fleet falling further behind
gets louder while a fleet standing still goes quiet.

It is deliberately in the PASS and not in the loop preamble beside the
binary's identity: a launcher is built from the tip and the loop is started
right after, so a start-of-loop reading speaks at the one moment the number
is always zero (measured at 0 on both of that day's installs). The gap is
created entirely afterwards, under a loop that cannot change its own binary.

A reading, never a control: it prints, it warns, it decides nothing, and it
does not move `posse status`'s exit code. Installing over a binary that is
dispatching a live fleet stays the operator's move.

**`posse gates adr-census [files...]` audits the sha citations in your ADRs,
when you ask it to.**

A record that says "landed `c067486`" can only ever name the writer's own
session tree, and the launcher rebases a third of those trees before it lands
them — 48 of 134 landings measured — which mints a new sha. Twelve of the
thirty-two resolving shas in this repo's own `docs/adr` were ancestors of
nothing by the time anyone looked. The new mode reads every 7–40 hex token in
every record under `docs/adr/` (or the files you name) and classifies it
against the branch your MAIN checkout has checked out: an ancestor is fine, a
non-ancestor sitting beside its landed patch-id twin in the same record is
`ADMITTED` — the shape a census or an incident writeup already has — and a
non-ancestor with no twin is a `REFUSE` line naming the file, the line and the
token. Exit 1 on any refusal, so it drops into a review script.

The count in the summary is the part to read: it says how many distinct tokens
it **judged**. A token that resolves to nothing in your clone is *unjudged*,
not clean, so a run over a pruned object store prints `judged 0` instead of
reading like a pass, and with your main checkout's HEAD detached it has no
base at all, judges nothing, and says so on stderr. A clean census is not a
landing claim; that is a separate question and this does not answer it. Cite
the bead id — `git log --grep <id>` survives the rebase. It replaces
`scripts/adr-sha-census.sh`, which was a second copy of the rule.

Nothing runs it for you. An earlier draft of this release put the same
predicate in the `prepare-commit-msg` hook as a fourth wall that refused the
commit; operator ruling 2026-09-05 removed it before release. A citation
helps someone find work and does not prove it landed, so an editorial verdict
was being bought at the price of an object lookup, an ancestry classification
and a patch-id comparison on every commit touching an ADR. Committing an ADR
invokes none of that. If you hooked a repo from a build between 2026-09-03 and
this release, `posse gates install-hooks` (or the next session launch) rewrites
that hook without the arm.

**A blind plan meter now says how OLD the reading it is still ruling on
is — loudly, in `posse status`, in every `--watch` pass, and in the
cockpit.**

The plan guard has had a clock ("guard blind 40m") and a failure class
("credential stale (401)") for a while. Neither said what the last reading
was or when it was taken, and the headroom rule that decides whether a
blind pass parks or degrades rules on exactly that number. On 2026-09-02
it was ten hours old, every hourly re-ask had come back 429, and the only
trace anywhere was one log line per hour.

Past `plan_usage_stale_after:` (new, default `2h`, `0` disables) all three
surfaces print the same line:

```
plan meter BLIND 10h09m: last reading 2026-09-02T03:23Z (5h 41% · 7d 89%)
— ruling on it under the headroom rule; 10 consecutive 429
```

The streak and its class come from `state/plan-usage.log`, which now marks
each failed read with its class token, so "10 consecutive 429" and "3
consecutive 401" are different sentences. Read only where a
`plan_guard_<window>:` is set — with no meter guard, no headroom rule is
ruling on anything.

The pulse's governance key gains the same two facts:
`guard-blind` is now `guard-blind:10h:429`. The hour bucket is the point —
a blind stretch that keeps growing re-reaches the coordinator once an hour
instead of being fingerprint-deduped after the first delivery, and an hour
is coarse enough that it is an escalation and not a storm. A credential
condition keeps its own `guard-credential:401` key, unchanged.

Nothing about what the guard DOES changed: same thresholds, same blind
budget, same park-vs-degrade rule (ADR 0018).

**`posse runtimes` now says whether the account can actually run each
tier's model, and `--probe` re-asks.**

Under every launch profile whose `egress:` names the model catalog host,
the listing prints one availability verdict per mapped tier — the same
sentence a launch would print, without launching anything. Profiles posse
knows no catalog for (codex, grok, a template pointed elsewhere) print no
such line. `posse runtimes --probe` re-reads the catalog instead of ruling
off the shared snapshot; a live rate-limit cooldown is still honoured
first, so a forced read cannot extend a 429.

**A catalog reading now demotes a tier only while it is fresh, and says
so when it is not.**

The availability check rules off a shared snapshot of the account's model
list. When the probe cannot refresh that snapshot — an expired credential
answers 401, and that can last days — the snapshot used to go on ruling as
fact for as long as the outage lasted: bump a tier to a model id the old
list predates, and every launch in the shop was demoted until somebody
hand-edited `state/model-catalog.json`.

`model_probe_ttl:` (default 1h) is that reading's lease now. Inside it,
nothing changes: a list that does not name the wanted model still demotes,
loudly, per `tier_fallback:`. Past it, with the refresh failing, the
reading is quoted but obeyed by nothing — the launch takes the tier it was
asked for, and when the wanted id is absent from that stale list it says
so, once per launch:

```
architect: tier strong wants claude-fable-5-1 — not in the catalog read
48h00m ago and the probe is failing (401 Unauthorized); availability
UNKNOWN, launching as asked
```

`posse runtimes` and `posse gates` print the same verdict without
launching anything. A rate-limit cooldown still governs whether posse
re-asks the endpoint, and never whether it trusts what it last heard — a
429 renewed all day cannot renew trust in a day-old list. If the default
lease is too short for your account, lengthen `model_probe_ttl:`; there is
no second dial. The sentence that used to end at "unavailable" was true
and taught the wrong lesson — it read as "the account lost the model" when
what had happened was that the probe had been failing for two days. An
operator reading the new one knows to refresh a credential rather than to
edit a state file.

What it gives up, stated plainly: an account that really does lose a model
while its probe is down will launch on an id the CLI cannot serve, bounded
by the line above on every such launch and by `posse cost`, which groups by
the model that did the work rather than by the tier that was asked for.

**`posse backup` — one command that archives the work graph and the
constitution, on this box, and refuses to write anywhere else.**

The queue repo is the store of record for the whole work graph, and on a box
where it has no off-box copy that makes one disk the whole graph and its
journal. Until now the answer to that was whatever each deployment arranged
for itself. It is a verb now.

`posse backup` writes one archive holding the queue repo's history as a
`git bundle --all`, its beads database staged through SQLite's online backup
API against a source posse never writes to, the JSONL projections beside it,
and the config home's promoted set, `runtimes/` and `promoted.json`. `envs/`
and `secrets/` are never archived, and the archive's manifest says so by
name, so a restore reads their absence as policy rather than as loss. The
archive is a plain `tar.gz`: `tar -xzf` is the recovery path and it needs no
posse binary.

**The destination is on-box, and that is not a setting.** A URL, an
scp-style `host:path`, a UNC path, or any directory on a volume the kernel
does not report as local is refused — and so is a volume whose locality
cannot be read at all, because a refusal that fails open is not a refusal.
There is no flag that lifts it.

**The rule is on the destination only.** Your queue repo's own git remotes —
none, one, several, or one that fetches and pushes to different places — are
not read and cannot stop a backup: every `git clone` mints an `origin`, and
refusing to make a local recovery copy because the source's config was
surprising costs you the copy and prevents no transfer. Backup itself makes
no network call and runs no `git push`, and it never fenced any other process
from pushing either. The archive is unchanged by this: the queue half is a
bundle of history and refs, so no remote stanza and no `.git/config` ride
along (ADR 0049).

Every archive is read back and checked against the manifest it carries
BEFORE it is given its name, so an archive that is there is one that
verified — which means the directory itself is the record, with no second
status file that can disagree with it. `posse backup status` reads it;
`posse backup verify` re-opens an archive on demand and extracts nothing.
Retention (`backup_keep:`, default 3) only ever prunes after a newer archive
has verified, so a run that produced garbage cannot destroy the last good
copy on its way down, and a free-space floor (`backup_min_free_mb:`, default
384) refuses rather than filling the disk.

`posse status` grows a line with the age of the newest archive, and past
`backup_max_age:` (default 48h, or twice the interval below) the shop check
carries it as a condition — in the terminal and in the cockpit's governance
block. An install that has never asked for backups says nothing at all; one
that asked and has no archive says so loudly, which is the failure this is
for.

**And it runs on a clock, if you set one.** `backup_interval:` in
config.yaml arms a ticker inside the `posse dispatch --watch` loop — the one
standing process the harness already owns, so there is no plist to install
and no second daemon to leave running. It is level-triggered against the
archive directory rather than against its own tick: it asks how old the
newest archive is, so a watch loop that restarts five times an hour under a
daily interval still makes one archive a day, and a loop that comes up next
to an overdue archive writes one at once instead of waiting out a fresh
interval. `posse pause` does not stop it — pause stops dispatching, and the
queue still mutates in a paused shop. With a schedule armed, `backup_max_age:`
defaults to twice the interval instead of 48h, so changing the cadence moves
the alarm with it. No `backup_interval:` starts no ticker at all, and
`posse backup status` says which of the two you have.

### Fixed

**The L3 hook staleness check called freshly installed hooks STALE — three of
four repos, minutes after installing them.**

*Affected: any box where two configured repos differ in what ADR 0024 D2 check
3 derives from them — a `.beads/redirect` in one and not the other, or a
repo-local `user.email` anywhere.* `make verify-hook-freshness` compared every
repo's hook against ONE reference render, taken into a throwaway repo, with a
single line normalized away on both sides (the visibility stamp). But the
render legitimately varies with the repo it is for: a `.beads/redirect` adds
the `instance-path` and `instance-path-abs` identity literals, and
`user.email` is read from every scope, so a repo-local address adds a literal
the box's other repos do not carry. Whichever side of such a branch the
throwaway repo landed on, every repo on the other side reported
`prepare-commit-msg is STALE` forever — on this box, three of four, immediately
after a hand-typed `posse gates install-hooks` into all four. The wall itself
was fine; the control was crying wolf, which for a detective control is the
same as being off.

The reference is now rendered **per repo**, against the repo being measured,
under the same `core.hooksPath` redirect the managed-box fix introduced — so
every variation the renderer derives from a repo is already in that repo's
reference, and the script does not have to know what any of them are. Nothing
is written into your repos: the render lands in the script's own tmpdir, and
that is pinned by running it and hashing every file under the repo before and
after.

It also reads stricter in the direction that matters. A hook whose repo's
identity moved AFTER it was rendered — you set a repo-local contribution
address, say — no longer matches its reference, and that is correct: the
literal the wall would have used to catch that address leaking is not in the
hook. Re-render it with `posse gates install-hooks <repo>`.

**A `CLAUDE_CONFIG_DIR` that names anywhere but `~/.claude` made every
dispatched claude turn read as unobserved.**

*Affected: any box whose `CLAUDE_CONFIG_DIR` points somewhere other than the
home's own `.claude` — set by the operator, by a managed-settings file, or by
the launch pin.* posse has two readers of claude's transcript store, and only
one of them followed the override. `posse cost`'s walk was moved onto
`CLAUDE_CONFIG_DIR` earlier in this cycle; the turn-outcome reader — the one
that decides whether a dispatched session actually answered — kept joining
`<home>/.claude/projects` directly, so under an override it looked at a root
the CLI never writes and found nothing, with no error to show for it. The
settle line printed "looked for a turn outcome and found none this pass" on
every pass, and both halves of what that reading is for went with it: a turn
the runtime actually refused was never reported as a refusal, and a previous
pass's turn-failure marker was never cleared for a session that had since
recovered — the marker is only ever written under an observed outcome, and
clearing it is that same write carrying an empty message.

Both readers now ask the same resolver for their root. They stay separate
functions, because they differ in the MATCH and not in the root: the cost
walk substring-matches project directories for `posse cost --project`, while
the turn-outcome reader must name one session's own project directory
exactly, or a session rooted under a worktree answers with a stranger's
transcript.

**The L3 hook staleness check measured nothing at all on an
employer-managed box.**

*Affected: any box whose git dispatches hooks from a directory posse may not
write — a global, absolute `core.hooksPath` (ADR 0052).* `make
verify-hook-freshness` exited **2**, `reference render is not public —
nothing measured`, for the whole box. Its reference is deliberately not a
checked-in string: it is a real `posse gates install-hooks` render into a
throwaway repo, so the control cannot drift from the renderer. That
throwaway repo inherited the managed `core.hooksPath` too, so since ADR 0052
the render was correctly classified managed, wrote no hooks and printed no
visibility line — and with nothing to compare against, the detective control
for stale hooks was dead on exactly the box ADR 0052 is about. It failed
safe (it never reported a false finding), and it reported nothing at all.

The reference is now taken with the same config-in-env redirect a session
gets — `GIT_CONFIG_COUNT`/`KEY_n`/`VALUE_n` naming `core.hooksPath`,
appended after any count your environment already carries — aimed at a
scratch directory the script owns, and the script asks git to confirm the
redirect took before it measures anything. The render is byte-identical to
one written into a repo's own `.git/hooks`.

Each configured repo is also classified before it is read, the way the
`promote` and `dispatch --watch` sweeps already do it. A managed repo is
skipped by name and the box is reported **clean**, not unmeasured: nothing
of posse's is installed there to go stale, because the wall is the session
hooks dir rendered fresh at every launch. That is the correction in both
directions — a leftover posse hook in such a repo's own `.git/hooks` is a
file git never runs, and reporting it `fresh` was a pass about a wall that
is not armed, while the employer's own slots read as a finding prescribing
`posse gates install-hooks`, the one write ADR 0052 says not to attempt. A
repo that keeps a hooks path of its own on such a box is still measured, and
a stale hook there is still a finding.

`posse gates managed-hooks [dir]` is new and read-only: the same
classification `install-hooks` asks itself before its first write, exit 0
managed and 1 not, writing nothing either way. It exists so a caller that
only wants the verdict does not have to risk the write to get it — the
freshness script is the first such caller, and one classification is better
than a second spelling of its three legs per caller.

**`make verify-hook-freshness` said "findings above" and left it there, so a
run read through a pipe could report a clean-looking tail while a whole repo's
finding scrolled off the top.**

*Affected: anyone reading the check through `| tail`, `| head`, a CI log
excerpt or a chat paste — which is most reads of it.* The findings are printed
beside the repo that produced them and the closing verdict only pointed back at
them. Measured on a live box: a 30-line run through `tail -25` dropped the
first repo's entire block, its `FINDING` line with it, and the trailer still
said "findings above" about findings that were no longer above anything. The
bead filed off that read named one stale repo and missed the other — which was
630 lines behind the binary and the one repo on that box no session create can
ever re-render, i.e. the exact case the control exists to catch.

The verdict now restates every finding, by repo, immediately above the
prescription, so the end of the stream carries the whole answer. A finding is
printed twice on a full read, which is the intended trade.

Two "nothing measured" verdicts were also reachable with a finding in hand,
because a repo classified before the reference render never increments the
measured count: a box of managed repos plus one repo that escaped the managed
path and had no hooks directory printed its finding and then exited **0**,
`nothing to re-render` — a pass over a finding. Both branches now belong to the
findings exit.

**On git 2.55 the commit wall refused a safe, path-limited commit that carried
`-U`, `--unified` or `--inter-hunk-context`.**

*Affected: any box running git 2.55.0 or later, where `git commit` grew those
three options for the `-v` diff's context width.* They take their value as a
separate WORD, and the wall's scan did not know that, so it read the value as
an option and refused the commit — `git commit -U 3 -m x -- file.go` came back
`refused by posse gate` with no way through but to respell it. The table is
measured against git itself, and it is now the union of the two gits in play
rather than only the older one; a commit carrying a real `-i`/`-p`/
`--interactive` after the pair is still refused, which is what the option
exists to keep true. Nothing else about the wall moved.

**`posse cost` reported $0 of claude spend, silently, on a box that sets
`CLAUDE_CONFIG_DIR`.**

*Affected: anyone who moved claude's config home — including every box whose
managed-settings file names it.* The transcript walk was rooted at
`~/.claude/projects` and nowhere else, while every other reader posse has of
that CLI — the trust file, `history.jsonl`, the credentials file — already
followed the override. Under a moved config home the walk landed on a
directory that does not exist, and an absent root is *never ran the CLI* by
design: no dollars, no error, and no "uncounted" line to say the number was
not measured. `posse cost` printed a zero, the governance shop check read
that same zero as headroom, and a dispatch settle read every turn as
unobserved, because `FindClaudeTurnOutcome` uses the same locator. This is
the collapse this release already fixed for grok and codex; it was still open
on the one runtime that ends in real money.

The walk is rooted at `$CLAUDE_CONFIG_DIR/projects` now, `~/.claude`'s when
the variable is unset or empty — the same rule everything else in posse
reads. Where the CLI keeps that store was measured rather than assumed
before the walk moved: on 2.1.261 the shipped bundle joins `projects` onto
its config home in three independent places, and a headless run with `$HOME`
pointed at a scratch directory wrote its transcript under the config dir, not
the moved home.

Codex's plan hint (`internal/posse/planhint_codex.go`) had the same shape and
is fixed with it: it rooted at `~/.codex/sessions` and ignored `$CODEX_HOME`,
so under an override the newest rate-limit reading on the box read as "codex
never wrote one" and the guard fell back to cap-only. Milder by that type's
own doctrine — a hint informs and never gates — but the same disagreement
inside one binary.

**`posse worktrees --land` took a caged session's work onto your branch with
nothing accounting for it.**

*Affected: any tree a container-tier session worked in — those are launched on
a detached HEAD on purpose — whose branch names no bead.* `--land` reads the
branch's bead record before it merges anything and reports rather than lands a
tree no record accounts for (ADR 0006). It decided "is there anything to land
here" from `<base>..<branch>`, and that count is **zero** over a worktree whose
HEAD is detached: the commits are in the tree and the branch is still where it
was cut. So the gate saw nothing to guard and opened, and the merge behind it
splices a designed detach's work back onto the branch before it counts — the
whole of such a session's work went onto the operator's branch, silently, in
exactly the case ADR 0006's rule exists for. Measured on 2026-09-05: a stamped
detached tree, one commit, no bead record, `⤴ 1 commit(s) onto main`.

The gate now asks the tip the work is actually on, and the refusal says where
that is: `posse/<session> holds 1 commit(s) not on main (on the tree's
detached HEAD 2447e16b73eb, not on the branch — a land splices them onto it
first) and no record says which bead — NOT landed`, with a `git log` you can
run against that tree rather than one that prints nothing. `--force` still
lands it, and a tree whose branch names its bead still lands untouched. An
*accidental* detach is unchanged — no splice can move that work and no land
can take it, so it keeps the merge's own sentence and the `git branch -f`
cure in it.

**A dispatch pass told you "no work ran" about a turn that had been running
for a minute and a half.**

*Affected: any runtime whose account refuses a turn it has already started —
grok today, since it is the runtime whose store records that.* The ⛔ line a
provider refusal prints was written for claude, where the refusal IS the whole
turn: a synthetic message in place of a first answer, with nothing before it.
An account does not only refuse before it serves. One of the seven refusals in
this box's grok history landed six model calls and 190,817 tokens into a turn
that had been going for ninety seconds — a session that may well have edited
files and commented on its bead — and the line said nothing happened and to
relaunch somewhere else.

The line has two arms now, and the runtime's own record decides which one
prints. A refusal with work behind it reads `refused the turn mid-flight …
the turn had already run (6 model calls, 5571 output tokens), so work may
exist: posse peek <session> and check the worktree before relaunching at
another tier`. A refusal with nothing behind it keeps the flat `refused the
first turn … no work ran` — claude's shape, and six of grok's seven. Nothing
else about the stop changes: the bead is still stopped, the session still
marked `🛑turn-failed`, and changing tiers is still yours to decide.

**And on claude it said nothing at all: six dispatched beads whose account
ran out mid-turn were reported as ordinary settles.**

*Affected: every `claude` dispatch whose allotment runs out after the session
has started answering.* The reader that finds claude's refusal stopped at the
first assistant record after the bead prompt — right for a refusal that
arrives *instead of* a first answer, blind to one that arrives after it. A
turn refused twenty calls in therefore read as healthy: the pass printed a
settle-without-close, and a turn-failure marker a previous pass had set was
cleared by it.

That was filed as a wait-for-it — no captured transcript was thought to hold
one. Censusing all 1755 claude transcripts on this box found eleven: of the
13 allotment refusals inside a dispatch turn, only 2 are the first answer,
and those 2 are the records the reader was built from. The other 11 span six
dispatched beads, the deepest 33 model calls and 24,740 output tokens into
the turn.

The reader reads the whole turn now — closed by the next work prompt or by
end of file, and not by the tool_result records a turn's own tool calls put
in the user channel, which is the boundary it was mistaking for the end. A
claude refusal with work behind it prints the same `refused the turn
mid-flight … the turn had already run (27 model calls, 18417 output tokens)`
line grok's does, counted off the transcript's own `usage` objects deduped by
message id. A refusal that really is the first answer still prints the flat
`no work ran`, and a turn that was never refused still reports no work — that
is `posse cost`'s question, off the same records.

**Dispatch read no turn outcome on any session that got its own worktree —
which is every dispatched claude session on a box with per-session trees.**

*Affected: the `claude-transcript` turn-outcome reader, so every
settle-without-close on a worktree dispatch. An account that refused the first
turn printed the "looked for a turn outcome and found none this pass" clause
instead of stopping the bead with the provider's own message.* The reader was
handed the repo the bead lives in, while claude keys `~/.claude/projects` on
the CLI's real working directory — the session's TREE — and it then derived
that project directory's name by replacing slashes only, so even the tree's
own path spelled `-Users-you-.posse-...` for a store claude wrote to
`-Users-you--posse-...`. Both halves had to be wrong for the blindness to be
total, and both were: on the box this was measured, 1301 of 1354 project
directories were worktree paths, every one carrying a dispatch transcript, and
none of them was reachable.

The pass now hands the reader the session's own working directory as the
session meta records it (a launch that fell back to the shared checkout is
unchanged — that path always worked), and the project directory is named by
the encoding claude actually writes: every character that is not a letter or a
digit becomes `-`, verified against all 1349 project directories on that box
that carry a transcript. It is also named exactly rather than matched as a
substring, so a session rooted under the tree — the scratchpad claude hands
every session — can no longer answer the settle for it. A future change to
that encoding goes blind loudly, on the same clause, rather than wrong.

**`posse runtime check` and `posse runtime probe` refused a CLI they could
not see, on a PATH that does not decide whether a launch can see it.**

*Affected: the `exe` preflight gap, on any box where posse's own PATH and the
herdr daemon's differ — herdr started from a login shell and posse run from a
gated session, a stripped PATH, `~/.local/bin`, nvm, asdf.* The check ran
`exec.LookPath` in the posse process, but the pane a launch opens is a child
of the long-running herdr daemon and resolves in the daemon's environment. So
a CLI the daemon has and posse does not was refused with "is not on PATH — a
launch opens a pane that prints command not found", which is exactly what
would not have happened: the pane launches it fine. The refusal also blocked
`posse runtime probe`, the one command that opens a real pane and measures
the CLI the session actually launches — the only thing that could have said
which of the two was true — so a runtime in that shape could not be
onboarded at all.

The gap now reports and does not refuse, and its line says which PATH was
looked on and names `posse runtime probe <name>` as the thing that measures
the session's own answer. An empty `command:` still blocks — no PATH anywhere
makes an absent argv0 launchable. The reverse divergence (posse resolves the
CLI, the daemon does not) is a real dead pane that nothing cheap can see from
outside a pane; the probe row is what answers it, and `posse runtime check`'s
clean line no longer says a runtime "is installed" when what it measured was
posse's own PATH.

**`posse cost` reported $0 of grok (or codex) spend on a box where
`$GROK_HOME` / `$CODEX_HOME` moves the CLI's home — no error, no uncounted
line.**

*Affected: `posse cost`, the cockpit's spend readings and every report built
on them, on any box that sets either variable. Nothing in posse sets them, so
this bit an operator who moved a CLI home by hand.* The two cost adapters
rooted their walk at `~/.grok` / `~/.codex` while posse's other readers of
the same stores — the interstitial version probe and grok's turn-outcome
reader — already honoured the overrides, so the same binary disagreed with
itself about where a CLI keeps its records. A walk on an absent root is "this
machine never ran the CLI" by design (ADR 0018 §3), which is exactly what a
walk on the WRONG root looks like: the spend read as zero rather than as
unreadable. Both adapters now resolve the home the way every other reader
does, and each carries a pin that a store under the override is listed and
counted.

**`posse worktrees` called a caged session's committed work "nothing
unlanded", and the sweep called an already-landed one unreferenced — the two
commands disagreed about the same tree, each in the direction that costs.**

*Affected: `posse worktrees`, `posse worktrees --land` and the launcher's
landing sweep, for any session worktree whose HEAD is not on its own branch —
which is every container-tier session, by design.* The listing asked git a
pure ancestry question about the BRANCH (`<base>..<branch>`), and a caged
session is launched on a detached HEAD on purpose, because a commit that
writes no ref is what buys the read-only git mount. So the branch never
moved, the count was zero, and the listing printed "nothing unlanded" — its
one phrase for a tree that is safe to retire — over the whole of that
session's work, while the merge on the same tree said the work was on neither
the base nor the branch. The listing now asks the tree's own tip, the same
one every other surface here already asks, and when the work is off the
branch it says so and prints the `git branch -f` that puts it back.

The same disagreement ran the other way at the merge. Its report answered by
ancestry alone on the path taken when the branch itself never moved, so a
detached tree whose commits were cherry-picked onto the base was called
"unreferenced and a retire would lose it" over work the base was holding. It
now asks patch equivalence there too, and reports it with its evidence named
— a measurement, or a human's `-x` trailer, which are not the same claim and
are not printed as one.

Nothing changes for a tree whose HEAD is on its branch: the two tips are the
same commit, so the sentence is the one it always was.

**`posse runtime probe` read which binary it had measured off the wrong
PATH, so a passing record could certify a CLI nobody probed.**

*Affected: `state/runtimes/<name>/probe.json` and everything that reads it
— `posse runtime check`, and the `Bash(…)` parity claim on a template-only
runtime. Records written by an older posse go back to `ASSUMED` until you
re-probe once.*

The probe has two PATHs. Its pane is created by the herdr daemon and
inherits that daemon's environment, so the session resolves the CLI there;
`cli_path` and `version` were resolved in the posse process's own PATH
instead, and nothing reconciled the two. Measured, with a decoy named for
the CLI planted in front of posse's PATH alone: the record came back
`passed: true`, `version: "decoy 9.9.9"`, and a `cli_path` naming a
two-line shell script that cannot launch anything — over four observables
taken on the real CLI in the pane. The drift check then compared that decoy
against itself and reported *current*. Nothing needs planting in the field:
any box whose posse runs with a PATH the herdr daemon does not have
(`~/.local/bin`, nvm, asdf, a gated session) diverges the same way.

`cli_path` is now what the **session** resolved, read by typing `command -v`
into the probe's own pane under the launch line's own PATH prefix — before
the launch line, and before a model turn is spent. A pane that will not
answer gets no record at all: the probe refuses rather than name a binary it
did not measure. posse's own answer is kept beside it as
`launcher_cli_path`, because that is the only side `posse runtime check` can
cheaply re-read, so the drift comparison is launcher against launcher. Where
the two named different files at probe time, the check says version drift on
the measured binary *cannot be checked from outside a pane* and asks for a
re-probe after any upgrade, rather than reporting a currency it did not
check.

The probe's own wrong arm was inert for the same reason, and that is the
half that matters for trusting the claim: the opt-in live test that must
FAIL on a CLI whose children resolve in a login shell's demoted PATH
installed its shim by mutating the test process's PATH, which the pane never
sees, so it passed all four observables every time — and then blamed the
production probe. It now reaches the pane by absolute path, re-execs the
login shell itself, and checks a witness that its shim actually ran before
it judges anything.

**The shop check stopped sending the coordinator to clear a prompt that had
already been sent, and `--resume` stopped parking a bead behind one.**

*Affected: `posse status` / the cockpit's G2 row, `posse dispatch --resume`,
and the settle judgment a plain `posse dispatch` pass makes when a persona
went idle without closing its bead — three callers, not two, for any claude
session whose composer previews text.* All three read claude's prompt box
off `herdr agent explain` and called any text there "a prompt sitting UNSENT
in its box". That is a matcher over a screen region
that can hold a line nobody is about to send, and a matcher like that cannot
go false on its own: the same reading took the pulse arm off for about ten
hours on 2026-09-04 (~586 skipped ticks on lines the operator had already
sent), and the G2 row carried a `settled-unsent:` condition into the
coordinator's prompt with nothing anybody could clear.

The reading is now checked against the store that owns the fact — claude's
own submitted-prompt log — scoped to that pane's claude session. A box
previewing the line the pane LAST SUBMITTED is echoing it, not holding it:
`--resume` re-prompts, and the G2 row is the plain `settled:` one and says in
its detail which reading changed its shape. A box previewing anything else is
still a hold, still skipped, still `settled-unsent:` — including both boxes
on the live fleet when this was measured. Every failure on the way answers
"not an echo": no log, an unreadable one, a pane herdr will not name a claude
session for, rows in a shape posse does not know. Nothing changes for codex,
grok or any other runtime, which never had the reading.

One thing this cannot see, said out loud: an operator who retypes the line
this pane most recently submitted, and leaves it unsent, is read as an echo.
Only the LAST row is compared, so what gets typed over in that case is a
duplicate of what was just sent.

**A session could not relaunch itself: it waited the whole landing timeout to
be told to try again later, and the flag that skipped the wait would have
destroyed it.**

*Affected: `posse relaunch <name>` typed inside the session it names — the
long-lived coordinating session's own refresh, which is where the accumulated
context, and the cost, is.* The landing turn waits for the target's agent to
go idle before the workspace closes, and a session running that command is
working precisely because it is running it: the wait could only end at the
bound, and the message then offered a longer `--timeout`, which buys the same
words later. `--no-land` skipped the wait and reached the kill, which is
worse. A process does not outlive closing the workspace its own pane is in —
it ends inside the close call, and `nohup` does not save it, because what goes
down is the pane's process group — so the session would have been destroyed
and its name freed with nothing left running to make the replacement.

`posse relaunch` now recognises the case — the caller pane's own workspace id
against the session record's, on the same herdr server — and refuses **both**
arms in zero seconds, before it plans or waits, saying what each half would
do and naming the way through: run it from another session, or from a shell
outside it. Nothing else changes. A relaunch typed anywhere else is untouched,
`--no-land` is unaffected everywhere but this one case, and a session record
too old to name its herdr server keeps the old behaviour rather than being
refused on a comparison that cannot be made.

The measurement is `scripts/verify-self-close.sh` (`make verify-self-close`),
which also records that a child calling `setsid(2)` first *does* survive
closing its own workspace — so a self-refresh is buildable, and is not built
here: a new session leader cannot inherit the launcher lock that makes the
kill and the recreate one step or neither.

**The pulse arm switched itself off for ten hours a day, skipping on an
"unsent prompt" in a box that was empty.**

*Affected: every install with `pulse:` armed. Measured 2026-09-04: three
episodes in one day, ~586 consecutive skipped shop checks, ~10 of the day's
hours with no pulse at all while 108 commits stacked behind it.*

The pulse would not type a shop check after somebody's unsent prompt, since
the two texts go in as one garbled message. It read the box off herdr's
composer region — and for the coordinator's own pane that region kept
previewing the operator's last **sent** line, answered hours earlier, over a
box `posse peek` showed empty. The skip line quoted that line back every
tick. Nothing could make the reading go false: the persona cannot clear a
box that is already clear, and only a new operator message replaced the
phantom, so the arm stayed off until the operator happened to type again.

The pulse no longer gates on that reading. It still makes it, and prints one
line naming what the box previewed before delivering, so a genuinely garbled
turn stays explicable from the watch log — and a herdr that starts clearing
the composer on submit shows up as that line going quiet. What this costs is
one re-typed line on the rare tick that lands while the operator is actually
mid-keystroke. Everything else is unchanged: a screen herdr can see is
working still refuses the pulse, and `posse prompt`'s warning, its submit
read-back, dispatch's `--resume` skip and the shop check's G2 row all still
read the composer and still act on it — those are about a dispatched
holder's pane, where the reading has not been measured wrong and failing
towards not acting is the safe direction.

**`posse gates <persona>` printed a wall of green for a persona that could
not launch at all, and exited 0.**

*Affected: any persona whose `runtime:` names neither a built-in nor an
existing `runtimes/<name>.yaml`.* The parity table is built by walking the
runtime catalog, so an unresolvable runtime was not a row reading
"unresolvable" — it was no row at all, and every row that did print belonged
to a runtime that persona does not launch on. `posse agent check` had refused
the same PID with `unknown runtime` all along; `posse gates`, which INSTALL.md
§7 sends you to read *before* your first dispatch precisely to avoid a
confusing refusal later, said nothing and exited 0.

It now names the runtime above the table and exits 1, matching
`posse agent check`. The rest of the report still prints — the gates dir, the
shims and the refusals log are true whatever the runtime is. The header also
says whose directory it computed the matrix for (`launching in this shell's
cwd …`): driving a second instance, that is usually the *other* instance's
repo.

**`dispatch --watch` ran for hours without completing a pass on a busy shop,
and half its duties silently did not run.**

*Affected: every `--watch` loop busy enough to keep refilling seats.* A pass
gathered until every prompt it was waiting on had settled, and each settle
refilled the seat it freed — so each refill's own prompt joined the set the
pass was draining, and on a busy shop the set was fed faster than it emptied.
MEASURED 2026-09-04: one loop held `4 prompt(s) in flight, gathering` for
2h20m. The loop looked healthy from the outside — sessions launching, work
landing, the pulse ticking — because refills are not passes: the merge-back
sweep, the hook-wall check, the backup ticker, the plan-guard read, the
launch-cap epoch accounting and any offer of ready work to a seat that became
free with **no settle** behind it all live in the pass, and none of them ran.
A P1 the operator had asked for by name sat ready and unhired for an hour with
its persona's seat empty.

The gather is now bounded per pass. Prompts that settle inside the window are
judged and refill their seats exactly as before; prompts still outstanding are
*carried* into the next pass — the same wait, the same claim, judged by
whichever pass sees it land. A pass that returns with work outstanding says so
in one line, naming the beads, their sessions and how long each has been in
flight:

    … 2 prompt(s) still in flight, carried into the next pass: ranger-base-hl0sp in gwart-posse-… 10m15s, …

And the silence watchdog gained a second reading for whatever holds a pass open
next time: no completed pass inside its budget is a finding, said once, naming
the in-flight set that is holding it. The existing reading watches for the log
stopping, which this incident never did — the refills scrolling past kept it
quiet all night.

**An older `posse` earlier on PATH refused every dispatched launch for 90
minutes, pointing at a file that was present and hash-matched.**

*Affected: any box where two posse binaries are installed — the classic one
is `brew install ranger360ai/tap/posse` on a box whose promoted binary lives
in `~/.local/bin`, since `/opt/homebrew/bin` precedes it.* The release binary
was three days older than the promoted one, from before `runtimes/` joined
the promoted set, so it never walked `runtimes/` while the manifest — written
by the newer binary — named `runtimes/claude.yaml`. The launch verify said
`missing runtimes/claude.yaml`, which was false in every ordinary reading of
the word: the file was there, readable, and byte-identical to what the
manifest recorded. Dispatch refused every launch behind that line for ninety
minutes and burned an entire `-n 30` epoch on the refusals.

Four things changed:

- `promoted.json` now records **which posse wrote it** and **what promoted
  set that posse walked** (`posse`, `set`). Both are additive; an older posse
  reads the file exactly as before.
- The launch verify leads with the disagreement instead of a filename:
  `manifest written for promoted set [agents config.yaml recipes runtimes
  skills] by posse 0.4.0+92da1bc; this binary (0.4.0+feaf301) walks [agents
  config.yaml recipes skills] — a different, OLDER posse is answering here`.
  The path classes still follow it. This also works on the manifests already
  on disk, which record no `set`: the roots are read out of the file keys.
  The other direction — this binary walks *more* than the manifest was
  written for — is the ordinary upgrade order (a release that widens the set,
  installed but not yet promoted), and says so instead: `the manifest
  predates this binary's promoted set — re-promote`. The drift alone never
  refuses a launch.
- `posse status` and every `--watch` preamble now print **which posse binary
  is running**, and warn when PATH would answer `posse` with a different one:
  `warning: PATH resolves posse to /opt/homebrew/bin/posse, not the running
  ~/.local/bin/posse`. A persona session's own gate shim is followed to what
  it execs rather than counted as a shadow.
- A launch refused by the constitution verify **no longer spends the `-n`
  ration**. It creates no session, claims no bead and sends no prompt, so it
  attempted nothing; and since the fact is one reading of one home, the fire
  pass stops instead of reprinting the same refusal once per seat.

**`posse init` now refuses a home that `posse promote` manages.**

*Affected: anyone who runs the install steps on a box that already has a
promoted instance.* Init's operator fence (ADR 0031 §2) keys on the persona
marker, so it fences sessions and not the operator's own hands — and a
by-hand `posse init` on the fleet box re-seeded `examples/` and `secrets/`
under a promoted constitution. A promoted manifest is a claim about a commit
that only `posse promote` may restate, so an init that fills a gap there
leaves the launch verify refusing every dispatched launch with no re-stamp
available to fix it. It now refuses before its first write, naming the
manifest, the commit behind it, and `posse promote`. A **seeded** home is
unchanged: re-running init on one is still the generics upgrade INSTALL.md §7
advertises.

**A 429 storm on the plan-usage endpoint could keep itself alive: posse
honoured `Retry-After` exactly and asked again at the boundary, forever.**

*Affected: any instance with the plan guard armed, during a rate limit that
outlasts one window.* On 2026-09-02 this shop drew fourteen consecutive 429s
between 03:30Z and 16:35Z, each naming `Retry-After: 3600`, and three of the
asks that drew one were made *after* the window the previous 429 had stated
had ended. Every ask plausibly re-arms the hour, so a poller that waits
exactly one window and then asks is a loop that need not terminate — and the
plan guard is blind, and an unattended `--watch` fails closed, for the whole
of it. It was blind for thirteen hours that day.

The honoured cooldown now **doubles per consecutive 429 and resets on the
first success**: 1h, 2h, 4h, then a ceiling of 8h — six requests in a day
where the old cadence made twenty-four. An isolated 429 still costs exactly
what it asked for, and no single `Retry-After` is believed past an hour; what
changed is only the repeat. Nothing is muted silently: the wait is on the
blind line (`… 10 consecutive 429, next ask in 3h12m`), and
`state/plan-usage.log` now carries the endpoint's raw `Retry-After` and the
streak beside the honoured wait — so a reader can finally tell "the endpoint
asked for an hour" from "the endpoint asked for a day and posse truncated
it".

**The load guard stopped being read at all while a `dispatch --watch` pass
waited on its sessions, so nothing ended the leaked processes that were
saturating the box.**

*Affected: any `--watch` loop with a bead in flight — which, since seats
became rolling, is most of the day.* The guard's reading (and, under it, the
orphan report and its kill arm) was taken at the top of a pass. A pass no
longer returns while a bead is in flight, so on one measured loop the reading
happened once and then not again for 1h40m, while the box climbed to load 85
and eight orphaned gate-shell children burned about half a core each for
thirty-seven minutes. Nothing evaluated, nothing was reported, nothing was
ended; the operator killed them by hand.

The reading has its own clock now — one tick per `--interval`, on its own
goroutine beside the pulse and the backup clock, launching nothing and joined
before the loop says it has stopped. It prints only when it has something
true to say, so a healthy box adds no lines to the watch log.

**The orphan census now runs whether or not the box is over `load_guard:`.**

The kill arm rode inside the guard's refusal, so it only ever looked on a
pass the guard was already skipping. On the same incident, a restarted loop
sampled load 44 against `load_guard: 60`, did not skip, and therefore never
looked at the same eight orphans — which had matched the predicate the whole
time. Load was never the predicate: an orphaned, CPU-burning gate-shell child
with no `POSSE_KEEP=` marker is a leak at any load. `load_guard_kill:` is now
the only key gating the kill; `load_guard: 0` turns off the launch gate and no
longer turns off the census with it.

**An agent idle behind its own suite run was read as a persona that
stopped — re-prompted, reported to the coordinator, and on the second pass
escalated to a human.**

*Affected: any session that finishes its edits and then waits on background
work it started — a full-suite run behind a Monitor, a background shell, a
subagent — which is what the shipped developer prompts ask for. Measured
three times on one shop in one morning.*

Nothing posse reads could tell that agent from one that gave up. herdr's
`agent list` carries an agent's status and no word about what it is waiting
on; `agent prompt --wait` returns the instant the turn ends; and claude's
own detection manifest has no rule for a live shell or monitor, so the pane
matches `live_prompt_box` and reports `idle`. Dispatch therefore judged a
settle-without-close, `posse status` and the pulse carried a `settled:`
condition for a session that was working as designed, and a second such
pass would have filed a question bead for the operator about it.

posse now reads the two screen regions herdr previews while evaluating its
rules — claude's footer hint line and its prompt box — and treats an idle
agent that is holding either as WAITING. A settle behind live background
work is not judged and not counted: the claim is kept and the pass says
what it is waiting on (`settled "idle" ... with 1 shell, 1 monitor still
running — waiting, not judged this pass`). `--resume` does not re-prompt
such a holder. The shop check drops the row rather than reporting a
condition nobody earned. A herdr that cannot show a screen changes nothing:
every one of those readings fails back to the behaviour above, because
ignorance that an agent is waiting must never hold a genuinely stuck bead
claimed forever.

**A prompt could be typed into a session and never submitted, and every
surface reported it as delivered.**

*Affected: `posse prompt`, the pulse's shop check, and dispatch's
`--resume`. Measured three times on 2026-09-02; on the last, the text sat
in the composer for four hours.*

herdr answers `agent_prompted` for a prompt it typed, whether or not the
submit landed, so the return value was never evidence that a turn started —
and an agent that was never spoken to settles exactly like one that
finished. `posse prompt` now reads the composer back afterwards and says
what is still in it, and warns before typing when the box already holds
somebody's unsent prompt, since the two texts would otherwise go in as one
garbled message. The pulse skips a pane in that state instead of typing
after it, dispatch does not re-prompt one, and the shop check keeps the row
and names it — nobody has actually spoken to that session, which is the one
thing here a human has to fix. None of these is a refusal: the measured
recovery from this state is a hand `posse prompt`, and a gate in front of
it would block the fix along with the mistake.

**One backup archive stamped in the future stopped the schedule, and the
freshness surface called it fresh.**

*Affected: any install with `backup_interval:` armed whose archive directory
holds a file stamped ahead of the box's clock. Not exotic and needs nobody to
do anything wrong: a box whose clock was ahead when an archive was published
and then corrected, a restore or a hand copy of an archive from such a box, or
a laptop whose clock jumped.*

The watch loop's level trigger asked whether the newest archive was younger
than the interval, and a stamp from the future makes that age NEGATIVE —
under every interval there is. So the loop declined, every tick, for as long
as the stamp led the clock, and being a level trigger that declines it said
nothing while it did it. The freshness reading derived from the same stamp,
where negative durations render as `0s`: `posse status` and `posse backup
status` both answered `0s ago`, the freshest reading there is, and no shop
check fired. Measured: a 72h-ahead stamp under a 6h interval is three days
with no archive and no alarm — the exact failure the verb exists to prevent,
with both of its surfaces agreeing that everything was fine.

An archive that cannot be older than now is no longer treated as evidence the
duty was done. Both readers now skip it as a clock and fall through to the
newest archive they *can* date — or to none, which writes one, because an
extra archive costs disk that `backup_keep:` already bounds and a missing one
costs the store. The file itself is never deleted or renamed: it may well be a
good archive wearing a bad time, and `posse backup verify --archive` still
opens it. What changed is that nothing is silent any more. The watch loop
names it on every tick; `posse status` and `posse backup status` name it on
the freshness line beside the real age; an instance whose archives are *all*
undatable reads `NO USABLE ARCHIVE`, is stale, and raises the same shop-check
carry-over as an instance with no archive at all.

**`instance:` freed a session name only from an instance that also set it.**

*Affected: any machine running two posse homes on one herdr server where only
the newer one sets `instance:` — which is the ordering you get by adding a
second home to a machine that has been running one for a while.*

The tag prefixes this home's herdr labels, so the second home's `posse new
smoke` should go out as `work/smoke` and coexist with the first home's
`smoke`. It did — but only if the *other* home was tagged too. Against an
untagged home's bare `smoke` the create still died on `session 'smoke'
already exists`, the exact sentence the key exists to remove, and the
asymmetry ran the wrong way: the untagged home met `work/smoke` and created
happily, so the only home that lost was the one that had been configured.
Worse, a tagged home could not `posse relaunch` its *own* session while an
untagged home held a bare row of that name — and the refusal told the
operator to rename or close that other home's workspace, which every
destructive posse path otherwise refuses to touch.

Both checks asked predicates that read a bare label as this home's own. They
now compare against the label this home would actually write, so a
differently-labelled row — anyone else's — is no longer in the way of either
a create or a relaunch. One thing got stricter with it: a workspace already
wearing this home's *own* rendered label (two homes sharing one tag, or a row
of yours whose session record is gone) used to slip past the create
altogether and leave herdr holding two workspaces under one label. That
refuses now, naming the row by the name `posse list` prints.

**The bd argv gate read your prose as commands, and refused it.**

*Affected: every build before this one, on any box that installed the gate as
a PreToolUse hook. It now refuses less, and says more when it does; nothing it
refused as an invocation is refused any less.*

Appending a lesson to a notes file with `cat >> file <<'EOF'` was refused
whenever a line of the heredoc *body* happened to open with `bd` and a word.
The gate split the whole typed line on newlines — a newline is a list
separator to a shell — so every line of every heredoc body became a segment
with a command word of its own. A sentence of English resolved as an
invocation of a verb that does not exist, on a line whose `argv[0]` was `cat`,
with no bd binary anywhere on it. The same sentence with one word in front of
it passed all along. Two other spellings of the same thing: a body quoting a
command in backticks was refused as "a construct this gate cannot read", and a
body with an apostrophe in it as "unterminated quote" — refusals aimed at a
shell construct, delivered about a sentence. That is the shape that teaches
people to spell around a fence, and it did, twice in one session.

A heredoc body is data now. The parser recognises the redirection in all its
spellings, keeps the body with the command that opened it, and never tokenizes
it — and asks instead the questions a body can honestly answer: does anything
on the line *execute* what it is handed on stdin (`sh <<'EOF'` and
`cat <<'EOF' | sh` are both still refused, and the shell family is the line —
a `python3 - <<'PY'` whose body quotes a command is prose, the same way
`python3 -c` with that text in it always was), is the delimiter unquoted so
the shell expands a substitution in the body before anyone reads it, and is a
real invocation still standing outside the body. Every refusal now names what
was matched — resolved verb, command word, heredoc body — and where, as
segment N of M with its text on one line, so the next false positive is a bug
report rather than a puzzle.

Measured against every Bash command line in this box's transcripts, 51408 of
them: 1085 stop being refused, 7 start — each of those 7 a heredoc whose line
really does carry a shell.

**A red cage pin could mean the image was two days old, and nothing said so.**

*Affected: every build before this one, on `cage: container`. `posse cage`
prints one more line and `posse cage build` stamps what it builds.*

The L1/L3 wall inside a container is rendered by the posse in the IMAGE, so
every change to that render is invisible in the cage until `posse cage build`
runs again. Nothing ever said the image was behind — the only thing that
noticed was a live test, and it noticed by failing. A FAIL is read as a
regression before it is read at all: one instance cost half an hour proving a
red pin was a two-day-old image and not a broken wall, against an image
carrying a posse thirty commits behind the render it was being asked about.

`posse cage` now prints the image's age above everything else it says about
it: which posse the image carries, which one this source (or, outside a
checkout, this binary) is, and whether those are the same build. `posse cage
build` stamps the posse it puts in the image with the checkout it came from,
so the image can answer that at all — a build from a linked git worktree,
which is where every persona works, carries no commit identity of its own and
called itself "dev". And the live pin that used to fail on a stale image now
skips, naming both versions and the rebuild: "the artifact is too old to be
asked" is a third state, not a broken claim. An image that cannot be asked at
all is still read exactly as before — unclear is not stale, because a pin that
skips on a probe failure is a pin that goes green and stays there.

**Persona memory was never committed by anything, so it accumulated on disk
until a human noticed.**

*Affected: every build before this one, in any home that keeps `personas/`
in git. On by default; homes that keep it outside git are unchanged.*

Every persona appends what it learned to its standing orders
(`$RHQ_PERSONA_DIR/ORDERS.md`) and no path in posse ever committed the
result — measured on one instance at 203 uncommitted lines one day, 1419 the
next, 1538 by the time someone landed them by hand. That file is the one
artifact with no other copy: a bead has the queue behind it and code has git,
but a lesson lives in exactly one place until something commits it, and
sessions get reaped by the dozen.

`posse kill` now commits it — by hand, from the cockpit, and from the
end-of-pass auto-reaper — after the workspace closes and before the session's
worktree is landed. The commit is path-limited to the killed session's own
persona directory, so it can take neither another persona's memory nor
`rhq/agents` beside it, and what it is about to add is scanned for credential
shapes first: a hit holds the commit, names the file and line, and never
prints what it matched. It never pushes.

Killing a session by hand also lands the plane first, the way `posse relaunch`
does: one bounded turn asking the agent to write down what it learned, spent
only when that persona actually has memory no commit holds. A turn that does
not settle refuses the kill rather than closing a workspace mid-commit.
`posse kill --no-land` skips the turn (`--timeout` re-bounds it) and still
commits — the flag declines to spend a turn, not to keep the memory. The
cockpit and the auto-reaper take no turn at all, so neither the TUI nor a
dispatch pass can block behind one.

**`posse cockpit` could take a whole CPU core while sitting there displaying,
and cost a fifth of one even when it did not.**

*Affected: every build with the cockpit's periodic scans. Measured at 101.9%
of a core on a loaded box, 26.3% on an idle one.*

The footer's cost reading re-decoded the entire fourteen-day transcript window
every thirty seconds — on the shop this was measured on, 1211 files and 786 MB,
of which 784.6 MB could not have been written since the previous tick — and the
governance block's budget row scanned a second time on its own tick. That is
the standing cost. The runaway on top of it was the timers: each scan was
started unconditionally, so a scan that outran its own period (the governance
check already used 78% of its thirty seconds on an idle box) had the next tick
start a second one over the top of it, then a third.

The cockpit now keeps its scans' results and re-reads only the transcripts
whose bytes have moved, and it will not start a scan while that scan is still
running — a tick that arrives during one is dropped, because these are level
readings and the next tick takes a fresher one than a queued one would have.
Same numbers on screen, same cadence; 0.69% of a core instead of 26.3%.

`posse cost` and the dispatcher's per-launch budget guard are unchanged: they
scan once and keep nothing, exactly as before.

Not fixed here, and still open: the cockpit's two-second redraw actually takes
around ten seconds, because it reads the bead lists on its own event loop. Key
presses can wait behind one.

**A deny rule naming a subcommand's flag — `Bash(bd sync --full:*)`,
`Bash(git push --force:*)` — only refused the flag in one position.**

*Affected: every PID carrying a rule of that shape, on every runtime.*

The PATH shim rendered a two-word rule as a test of the subcommand followed by
a test of the very next word, so any other flag in front of the denied one
moved it out of position and the command ran: `bd sync --push --full` and `git
push --tags --force` both walked past rules written to stop them. A flag has no
position — the parsers these rules describe accept it anywhere after the
subcommand — so the shim now looks for it anywhere in that subcommand's own
arguments, `--flag=value` included.

Two things it still does not treat as the flag: an option's value (`bd sync -m
--full` is a commit message) and an operand after `--`. Where the flag could be
a value the shim cannot rule out, it refuses — a rule may now stop a spelling
that is technically something else, which a respelling gets past.

Rules naming a *short* flag (`-f`) are unchanged and still matched by position;
`posse gates` reports them best-effort rather than claiming them, because a
short flag can hide inside a cluster.

Read this as a fix to *where the flag may sit*, not as a wall around what the
flag does. A flag rule still walls one spelling, and the spellings below are a
floor, not a count: `git push -f`, `--force-with-lease`, `git push origin
+main` and `git push --mirror origin` all force-push and none of them carries
the token `Bash(git push --force:*)` names. `+main` carries no option to spell
at all; under `remote.<remote>.mirror`, `--mirror`'s force-update is what a
*bare* `git push origin` does, with no option and no refspec in the argv
either. Widening the matcher cannot reach any of these. Deny the verb
(`Bash(git push:*)`) wherever the effect is what must not happen; every PID in
`examples/agents` does, and posse's own tests now require it. ADR 0001 says so
in one paragraph.

**`brew install ranger360ai/tap/posse` 404s on any Homebrew older than 6.0.14.**

*Affected: the published v0.4.0 formula. Fixed in the generator; it reaches
deployers when the tap is re-rendered.*

The v0.4.0 formula states no version of its own, so brew scans one out of the
download URL — and that scan is a property of the brew on the box. Homebrew
6.0.14 (2026-07-28) added the parser that reads `0.4.0` out of
`.../releases/download/v0.4.0/…`; every brew before it reads `64` out of
`posse_0.4.0_darwin_arm64.tar.gz` instead. Since v0.4.0 ships bottles, and brew
names a bottle after the formula's version, such a box asks the release for
`posse-64.<tag>.bottle.tar.gz` and the install exits 1 on a 404.

`scripts/tap-formula.sh` now renders an explicit `version` stanza, so nothing
is scanned and no version of brew can get it wrong. On the published v0.4.0
tap the fix is `brew update` — `INSTALL.md` §2 now says so, and says how to
tell before installing.

**`brew install` still needed a developer toolchain on macOS 13 and older.**

*Affected: v0.4.0 on macOS 13 Ventura, 12 Monterey and 11 Big Sur. Fixed in the
generators; it reaches deployers with the next release's bottles and formula.*

v0.4.0 shipped one bottle per architecture tagged `sonoma`, chosen by reading
`HOMEBREW_MACOS_OLDEST_SUPPORTED` (14) as "the oldest macOS Homebrew supports".
It is not: that constant is the oldest macOS Homebrew *builds bottles for*, and
the oldest it *runs on* is `HOMEBREW_MACOS_OLDEST_ALLOWED` (10.15). brew falls
back only downwards — an older bottle pours on a newer macOS, never the reverse
— so every Mac on macOS 13 or older matched no bottle, took the
build-from-source path, and met the same fatal `Your Command Line Tools are too
outdated` gate the entry below says v0.4.0 closed. Measured against the
published tap on Homebrew 6.0.20: `brew fetch --bottle-tag=ventura` — and
`arm64_ventura`, `monterey`, `arm64_monterey`, `big_sur` — each answered
`Bottle for tag … is unavailable`.

The floor is now **11 Big Sur** on both architectures, the oldest macOS arm64
has at all, so every Mac from Big Sur up pours a bottle and none of them needs
Xcode. The asset count is unchanged: it is the same four bottles, tagged lower.
macOS 10.15 Catalina, Intel only, is what is left on the source path — Homebrew
stops supporting it from September 2026 — and `INSTALL.md` §2 now names it
instead of telling a Ventura reader their tap is out of date.

## v0.4.0

### Security

**Two endpoint environment variables handed the account's OAuth token to any
host they named.**

*Affected: v0.3.0 and every earlier build. Fixed in this release (`8a01e01`,
`0ba56cb`).*

The plan guard and the tier preflight each took their HTTP endpoint from an
environment variable — `RHQ_PLAN_USAGE_URL` and `RHQ_MODEL_LIST_URL` — with no
validation of any kind. Setting either to a URL of the caller's choosing made
posse read the account's Claude Code OAuth token and send it as
`Authorization: Bearer …` to that host. The response was then written into
`state/`, so the same override was a cache-poisoning primitive as well as a way
out for the credential: an override's plan numbers became the fact every posse
process on the instance read for the cache TTL, with no credential needed to
put them there.

**Impact is local.** Reaching this requires setting an environment variable in
the environment posse itself runs in; there is no remote or network-only
vector. What it added over reading the credential directly is that the read
happened *inside* the harness, so it left no trace in the refusal log — and it
would have outlived a re-locked credential store, after which posse is the
process permitted to read the item and arbitrary sessions are not.

The fix is `internal/rhq/credpin.go`, one rule for both readers:

- `RHQ_MODEL_LIST_URL` is **deleted**. Nothing read it but the vulnerability —
  tests inject the reader through a struct field.
- `RHQ_PLAN_USAGE_URL` is honoured only when its host is loopback **by name**,
  so a hostname that resolves to `127.0.0.1` is still refused and DNS rebinding
  cannot buy the override back. A refused override is said out loud, never
  silently swapped back for the real endpoint.
- The credential goes only to the compiled-in endpoint URL, **byte for byte**
  (an identity test, not a host test, so a near-miss spelling is an override
  too). A loopback override is asked with **no `Authorization` header** and the
  credential store is not read for it at all: the test seam keeps working,
  uncredentialed.
- An override's answer is never written to the shared plan snapshot, on the
  cooldown path as well as the success path.

**Upgrade guidance.** Upgrade to this release. On an affected build there is no
configuration workaround: not setting these variables yourself does not help,
because anything that can set them in posse's environment can obtain the token.
If either variable has ever been pointed at a host you do not control on an
affected build, treat the account's OAuth token as exposed and reissue it by
signing out of Claude Code and back in.

### Fixed

**`brew install ranger360ai/tap/posse` no longer needs a working developer
toolchain.**

*Affected: v0.3.0 and every earlier build, on macOS only. Fixed in this
release.*

The Homebrew route is advertised as "a release binary, no Go needed", and for
one class of Mac it was the opposite. The formula shipped per-architecture
tarballs and **no bottle**, so brew took its build-from-source path and ran its
*fatal* developer-tools diagnostics before it unpacked anything. On a Mac whose
Command Line Tools are behind the running macOS, the install died with `Your
Command Line Tools are too outdated` — having never read our formula, and
naming Xcode rather than us.

Releases now ship four Homebrew bottles beside the four tarballs, and the
formula carries a `bottle do` block pointing at them. brew pours the prebuilt
keg and never enters that path. A successful install now prints `Pouring
posse-<version>.<tag>.bottle.tar.gz`.

**Upgrade guidance.** Nothing to do if `brew install` already worked for you —
the binary and its contents are unchanged. If it did **not**, `brew update` and
re-run: with a tap carrying this release's formula, stale Command Line Tools
stop mattering on **macOS 14 Sonoma and newer**. brew falls back only
*downwards*, so this release's one tag per architecture covers every macOS
above Sonoma without a new release each time Apple ships one — and covers none
below it. macOS 13 Ventura and older still built from source here, and still
met the gate; that is the `ranger-base-olwk` entry above.

## v0.3.0

First tagged release. See the release notes on GitHub.
