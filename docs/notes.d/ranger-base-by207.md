# ranger-base-by207 — the next posse release: version, notes, cuts, landing page

*Proposal, 2026-12-27 (richard). The tag and the publish belong to the
operator, so everything below that he has to decide is a question bead with
options. This page is the reasoning behind them.*

## What is being released

`v0.5.3` was tagged 2026-10-22. From there to `242b6ece` is 1,004 commits
across about 840 bead ids, plus 29 ADRs (0075-0103) (MEASURED,
`git log v0.5.3..HEAD`, 2026-12-27). The `## Unreleased` CHANGELOG section
describes about a dozen changes in detail, 33 KB of them, but only 21 of those
commits touched CHANGELOG.md. The changes a stranger notices first had no
entry at all: Rex, the Linux wall, `freeze`, `upgrade`, `pulse wait` and the
landing gates. The summary this bead adds at the top of `## Unreleased` fills
that gap at the level of outcomes and points to the ADRs.

## Version: v0.6.0 (recommended) or v1.0.0

Pre-1.0 semver: a minor bump covers new features and behaviour changes. Two
changes alter what an existing deployer sees without them asking for it:
seat commits are now authored `<persona> (posse)`, and a seat's environment is
typed rather than inherited (ADR 0077). Either one rules out a patch number.

- **v0.6.0.** Says "large and compatible-ish, still moving". It matches
  DIRECTION.md's stance (thin, fast-moving, slots swap) and Rex's beta label.
  It costs nothing.
- **v1.0.0.** Says "the finish line", which is how this release has been
  described. The cost is a compatibility promise over the CLI, the config keys
  and the PID format, and posse's own direction refuses to make that promise:
  every layer is a slot, one multiplexer is in beta, and codex parity is
  deferred. If 1.0 means "done, maintenance only", that is a statement about
  staffing, and a version number does not need to carry it.

The Go proxy makes either number permanent once fetched (docs/runbooks/release.md).

## Platform scope, and the darwin artifacts

The release scope excludes macOS. Even so, the release workflow builds four
darwin artifacts (two tarballs, two bottles) next to the four Linux ones, and
`ci.yml` still runs macOS legs. Three options:

- **(a) Ship them, unclaimed (recommended).** The notes make no macOS claim.
  One line says the macOS builds are published but were outside this
  release's test scope. No code changes, and nobody installing on a Mac
  loses a route that worked in v0.5.3.
- **(b) Drop them.** This edits `release-artifacts.sh`, `release.yml`,
  `tap-formula.sh`, the runbook's ten-asset list and their pins. Every brew
  user on a Mac is left on v0.5.3 with nothing telling them so.
- **(c) Ship them and say nothing.** Publishing an artifact implies support
  for it, and that is exactly the claim the scope ruled out.

## Cut or rename before it goes public

Cheap, and each is a doc or help-text change (one `-l code` bead):

1. README `## Status` says **Released: v0.5.1**. Two releases stale.
2. README's title and the catalog's `sessions (herdr workspaces)` say
   "herdr-native", but Rex has been a supported multiplexer since ADR 0076.
3. `posse new --cage` help reads `seatbelt = sandbox-exec file gate`. On
   Linux the same tier is realized by bubblewrap (`CageLabel` prints
   `seatbelt (bwrap)`), so the help is wrong on the release's only in-scope
   platform.
4. Neither README nor INSTALL names `bwrap` as a requirement for the
   `seatbelt` tier on Linux. The measurements quoted in the code are against
   bwrap 0.13.1. This release's headline Linux feature is undocumented.

Considered and **not** proposed: renaming the `seatbelt` tier value itself.
It is written into PIDs and session records and compared on read, so a rename
needs an alias and a migration. The darwin-flavoured name hurts less than a
broken `cage:` line would. The help text (item 3) is the cheap fix.

One separate finding, not a rename: `CageBdVersion` pins bd **v0.49.1** into
the container image, while README requires bd **0.50.3 exactly**. That is
either deliberate and unexplained or a skew, and it gets its own bead.

## The landing page (www/)

It needs an update. Its "What's next" block promises "an enforced cage on
Linux, to match the one macOS seats already run in". That cage has since
landed, and the sentence is a macOS claim. Proposed replacement, for the
operator to approve (a www/ change is published the moment main is pushed,
so it waits on him):

> What's next — a cockpit for Rex, so both multiplexers get the blocked-first
> view, and more runtimes reporting their own state on Rex.

The install block is brew, which also serves the Linux bottles, so it stays.

## What gates the cut

The remaining release-scope beads (see the cut bead's dependencies), the
three operator questions above, and the runbook's preconditions:
`make test-linux` at the tagged commit, a section of its own in
`make release-notes VERSION=…`, and the docs merged before the tag.
