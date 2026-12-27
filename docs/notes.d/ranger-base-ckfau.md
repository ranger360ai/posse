# The credential gate's merge read ran the repo's merge drivers

*ranger-base-ckfau (dinesh, 2026-12-27), discovered from ranger-base-b2hcd ·
assessed by hoover on the bead · blocks ranger-base-xcnp8 (the release cut)*

ranger-base-b2hcd made the credential land gate read a merge commit as
`log --diff-merges=remerge`: the merge's tree against git's own re-merge of
its parents. That re-merge ran in the launcher's repo, so it ran whatever
merge **driver** the repo's config and attributes name for each path. Two
consequences, one door:

- a line a configured driver added re-merged to the same tree, so the remerge
  diff was empty and the gate read nothing;
- the driver is a shell command out of the shared config, and the launcher
  executed it on every landing that carried a merge, inside the lock.

## Measured, not assumed

MEASURED 2026-12-27, git 2.56.0, this box, with a driver that text-merges and
appends an AWS-key-shaped line (scratch repo, real `git merge`):

| how the driver is reached / how the log is run | `+` lines | driver ran |
|---|---|---|
| `.git/info/attributes`, log in the repo | 0 | yes |
| same, `--attr-source=<empty tree>` | 0 | yes |
| same, `GIT_ATTR_SOURCE=<empty tree>` + `GIT_ATTR_NOSYSTEM=1` | 0 | yes |
| `merge.default` in config, no attributes at all | 0 | yes |
| `-c merge.default=text` over that | 1 | no |
| either, log in an isolated git dir | 1 | no |

So the fix the bead first proposed (an empty attribute source) closes
nothing: `--attr-source` replaces the worktree's attributes and never
reaches `info/attributes`, and `merge.default` needs no attributes file at
all. hoover's review predicted both from the man pages; this is the
measurement.

## The fix

`credentialHitsInCommits` resolves its revisions to object ids in the repo,
then runs the same log in a fresh temp git dir that holds `HEAD`, an empty
`refs/` and an `objects/info/alternates` naming the repo's object store —
every object of history reads, and nothing else of the repo's does: no
config, no attributes, no replace refs. `-c merge.default=text` was meant to
cover the one source left, a `merge.default` in the launcher user's global or
system config; it was not the only one left, and ranger-base-kwzh4 shuts the
rest. It reads as if no driver were configured, which is what this box
read anyway (no `merge.*` config, MEASURED 2026-12-26).

Not the fail-closed shape hoover recommended (refuse any merge when a
driver could apply). Both close the evasion; this one also stops the
launcher executing the driver, and keeps landing branches that merged main
if the house's tracked `.beads/issues.jsonl merge=beads` ever gets a
configured driver, which the fail-closed shape would refuse every time.

It closed a sibling for free: an `-diff` or `binary` attribute from
`info/attributes` turned a text file into `Binary files … differ` (0 lines in
the repo, 1 in the isolated dir, same probe). Content git itself calls binary
is still residual (1) in credentialland.go's header.

Cost: 95-98ms against 80-103ms over main's last 40 commits (MEASURED
2026-12-27, warm, five runs each, load average 12-20).

## Proof

`TestQACredentialLandReadsWhatAConfiguredMergeDriverAdded` (arm 17,
credentialland_qa_test.go, arm 2) configures a driver both ways, makes the
merge for real, asserts the fixture (the driver ran once, its line is in the
merge's tree), lands it, and asserts a refusal naming the merge and the file,
and that the driver did not run during the read. With the log put back in the
repo, both subtests red on all three assertions. Dropping `-c
merge.default=text` leaves it green — global config is not something a
parallel test in a binary with one shared `$HOME` may write.

What fails closed now, as an unread diff: a shallow or partial clone, and a
repository whose object format is not the default.
