# ranger-base-n4wt8 — a seat commit says which persona made it

The third thing to come out of the same incident as ranger-base-ydtaz and
ranger-base-xvwfh (all from ranger-base-w8f5j): 869413b5 "add note" was
authored AND committed as the operator — the box's global `user.name` and
`user.email` — and the operator did not make it. A seat did, working another
repository, and it fast-forwarded onto this repo's main with every landing gate
of the day green.

Those two beads shipped gates that judge the LANDING: one reads what a stray
commit contains, the other reads what it lacks. Neither can say whose commit it
is, and neither runs at all on the commits the operator makes in the shared
checkout. This is the attribution half, and it is not a gate: the seat's
environment carries the persona's git identity, so the answer is in the commit
itself before any gate is asked.

MEASURED 2026-12-26, this box (Linux 7.2.15, go 1.27.3, git 2.56.0), from this
bead's worktree, over main at dcac80c4.

## What history said before this

Over main's whole 3,073 commits, **3,061 carry the operator's own name as
author** and the same as committer. The twelve exceptions are not seats: they
are two fixture identities, `p` (7) and `probe` (5), and the second of those is
the ranger-base-161t2 incident itself — a probe that exported a scratch `HOME`,
rewrote the operator's real global config through the `GIT_CONFIG_GLOBAL` pin,
and left every commit on the box carrying `probe` until somebody noticed
(gitglobalscope.go tells that story where it fixed it).

So no commit on this repo's main has ever said which seat made it. The bead-id
subject convention is the only thing that ever distinguished seat work from the
operator's, and the only thing it distinguishes is work from not-work.

## The ruling, and why both pairs of variables move

The operator ruled option (a) on 2026-12-16, routing it to the developer lane
with one precondition: "First check that nothing keys on author or committer
email." Option (a)'s own text is what was ruled on —

> Seats commit with a crew identity (for example GIT_COMMITTER_NAME/EMAIL =
> "\<persona\> (posse)" on the seat env), and the operator stays the author only
> where they really wrote the change. Cost: history attribution changes. Any
> tooling that keys on the author must be checked.

— so the author moves too. A committer-only render would not have earned that
cost line, and it would not reach the problem either: `git log`'s default format
prints the AUTHOR and nothing else, so a seat commit whose committer alone had
moved reads, in the one command every reader types, exactly as 869413b5 did.

## What runs

`SeatIdentityVars` (internal/posse/seatidentity.go) renders four variables for
a persona — `GIT_AUTHOR_NAME`, `GIT_AUTHOR_EMAIL`, `GIT_COMMITTER_NAME`,
`GIT_COMMITTER_EMAIL` — as `<persona> (posse)` and `<persona>@posse.invalid`.
`planLaunch` appends them inside its `ag != nil` block, beside `BD_ACTOR`: whose
commit this is is a fact about the PERSONA, where the store of record is a fact
about the directory, which is why `BEADS_DIR` sits outside that block and this
sits inside it. A session with no PID is the operator's own shell and renders
nothing.

`CageEnvNames` carries the four names in its FIXED list rather than leaving them
to its `vars` loop, for the reason `BEADS_DIR` is there: the caged relaunch path
passes the env SETS alone and carries none of planLaunch's own render. At that
tier the environment is also the only identity a seat has — a cage `HOME` is
seeded with no git config at all (`SeedCageHome`) and the `GIT_CONFIG_GLOBAL`
row names a host path the container does not mount — so before this a caged
seat's commit had nothing but git's hostname guess to go on.

The reserved `.invalid` TLD (RFC 2606) is deliberate: the address can never be
registered or delivered to, so a public history carrying it leaks nothing and
invites nothing. Resolving the operator's own address into the seat env instead
was considered and dropped — not for disclosure (it is already readable in the
seat through `git config`) but because a value posse resolves is a value posse
must then degrade when the config has none, which is the `GIT_CONFIG_GLOBAL`
row's entire unhappy history.

## The precondition, censused

Every `.go`, `.sh`, `.py` and Makefile in the tree outside `.git`, read for
`%an/%ae/%cn/%ce`, `GIT_AUTHOR_*`, `GIT_COMMITTER_*`, `user.name` and
`user.email`:

- **`replayKey`/`replayIndex`** (worktree.go) key the unreplayed-landing pairing
  on `%ae\x1f%aI\x1f%s` — author identity, author date, subject — and say in
  their own doc that the committer is excluded because a replay rewrites it.
  Both sides of that comparison are one commit and its replay, and a rebase,
  cherry-pick or `am` carries the author through unchanged, so a per-persona
  author email moves both sides together. The measured property it rests on is
  key UNIQUENESS (1,163 commits, 1,163 distinct keys, ranger-base-emgdb); more
  distinct author emails can only widen that.
- **`scripts/audit-silent-reverts.sh`** prints `%an`; **dispatch.go**'s
  re-author recipe reads `%an`/`%ae`/`%aI` off the commit it reproduces;
  **`scripts/queue-cutover.sh`** replays all six identity fields forward. Display
  and preservation, none of them a key, and the last is the behaviour this
  render wants.
- **worktree.go's `%cI`** and **credentialland.go's** reading of 869413b5 take
  committer and author TIMES, not identities.
- **`DeriveIdentityLiterals`** (visibility.go) builds the identity wall from
  `git config --get-all user.email` and never from the environment, so a seat
  behind that wall is walled by the operator's addresses exactly as before.
  Pinned, because the alternative — a derivation that read `git var` — would
  spell a seat's wall `<persona>@posse.invalid` and leave the operator's address
  out of it.
- **the two identity-sensitive fixtures**, `qcEnv` (queuecutover) and `hsEnv`
  (hookskip), already strip `GIT_AUTHOR_*` and `GIT_COMMITTER_*` out of
  `os.Environ()` before they run, under ranger-base-rstk — so a seat running
  `make test` judges its fixtures and not its own seat identity. That hardening
  was done for a different reason (a green-on-macos, red-on-ubuntu hostname
  guess) and it is what makes this change free for the suite.

Nothing else in the tree reads either identity.

## The accepted cost, named

GitHub counts a commit toward an account when the author or committer email is
one of that account's addresses, so seat commits stop appearing on the
operator's contribution graph. monica's recommendation set that aside
explicitly ("GitHub contribution graph aside") and the operator ruled over it.
It is also the honest reading: a seat commit was not written by the operator,
and crediting it to them is the misattribution this closes.

## Measured, on this git

In a repo whose LOCAL config carried `user.name`, `user.email` and
`user.useConfigOnly = true`, with a global config naming a third identity and
the system file at `/dev/null`: a commit made with the four variables set reads
back `%an`, `%ae`, `%cn` and `%ce` as the rendered identity, parentheses in the
name and all, and a plain `git log` prints
`Author: ranger (posse) <ranger@posse.invalid>`. With the variables removed from
the environment the same commit is the fixture's. So the environment outranks
every config scope, a parenthesised name is a legal git ident, and
`user.useConfigOnly` — which exists to stop git INVENTING an identity — does not
stand in the way of one that was supplied.

`TestQASeatIdentityOutranksEveryGitConfigScope` re-takes all of that on whatever
git the reader has.

## The decline

A PID's name is a file stem under the agents dir and nothing validates it past
that, so a name carrying `<` or `>` is reachable — and those are the two bytes
git refuses in an ident outright, which would make every commit in that
persona's seats fail at rc 128 rather than carry a wrong name.
`SeatIdentityVars` renders nothing for a name that is not an e-mail local part
and returns the reason; `planLaunch` prints it as a DEGRADED line and the seat
then commits exactly as every seat did before this landed. The predicate and
the render are one function on purpose: two that can disagree is a seat told it
has an identity it was not given. Every PID this repo ships renders, and the pin
asserts that too — a decline firing on the crew would be a silent return to the
operator's identity for the seats this bead was filed about.

## Mutation-checked

Dropping the `planLaunch` append reds arm 1 and arm 5's launch leg; dropping the
`CageEnvNames` line reds arm 2 alone (both the name list and the rendered
container argv); emptying `seatIdentitySuffix` reds arm 1 and arm 3, arm 3 on
the plain-`git log` legibility line that is the whole reason the author moves.

## Residuals, stated

1. A seat that exports its own `GIT_AUTHOR_*`/`GIT_COMMITTER_*` over these
   commits as whatever it exported. That is the shims tier's standing property,
   not a hole this opens; what it ends is the DEFAULT being the operator's name.
2. Commits already on main keep the identity they were made with. Nothing here
   rewrites history and nothing should.
3. It says which PERSONA committed, not which SESSION. A seat and its relaunch
   are one identity, and two concurrent seats of one persona are too; the bead
   id in the subject separates those, and ranger-base-xvwfh is what enforces it.
4. The operator's own commits in the shared checkout are unchanged, which is the
   point — but it also means `git log` still cannot tell an operator commit from
   a seat commit made before this landed.
