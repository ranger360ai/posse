# The credential gate's isolated read still took the launcher's own git config

*ranger-base-kwzh4 (gwart, 2026-12-27), discovered from ranger-base-ckfau ·
filed by hoover · P3 hardening*

ranger-base-ckfau moved the credential land gate's merge read into a temp
git dir, so the repo's config and attributes no longer reach the remerge.
Its comment said `-c merge.default=text` covered "the one source left". It
did not. git still read, from outside the repo:

- the launcher user's global and system config, and so a global
  `merge.<name>.driver` and a global `core.attributesFile`;
- the global attributes file git reads with no config at all,
  `$XDG_CONFIG_HOME/git/attributes` (else `~/.config/git/attributes`), and
  the system attributes file;
- whatever `GIT_*` the launcher, or on the push arm the pre-push hook,
  inherited: `GIT_CONFIG_GLOBAL`, `GIT_CONFIG_SYSTEM`,
  `GIT_CONFIG_PARAMETERS`, `GIT_CONFIG_COUNT`, `GIT_ATTR_SOURCE`.

A driver named from any of those re-ran in the launcher and re-merged its
own line away. A `-diff` from any of the attribute sources turned the added
line into `Binary files … differ`, which the gate cannot read.

Nothing on this box reached it (hoover, MEASURED 2026-12-27: global config
holds only `diff.*`, no global or system attributes file). That and the
fact that the push-arm environment is the pusher's own is why it was P3.

## Measured, not assumed

MEASURED 2026-12-27, git 2.56.0, this box. Scratch repo, a real merge made
by a driver that text-merges and appends an AWS-key-shaped line, read in
an isolated dir. Each source alone, in an `env -i` environment:

| source | gate as afeae305 shipped it | this fix |
|---|---|---|
| `GIT_CONFIG_GLOBAL`: driver + `core.attributesFile` | 0 lines, driver ran | 1 line, not run |
| `GIT_CONFIG_SYSTEM`: same | 0, ran | 1, not run |
| `GIT_CONFIG_PARAMETERS`: same | 0, ran | 1, not run |
| `GIT_CONFIG_COUNT`: same | 0, ran | 1, not run |
| `GIT_CONFIG_GLOBAL`: `core.attributesFile` with `-diff` | binary | 1 line |
| `$XDG_CONFIG_HOME/git/attributes` with `-diff` | binary | 1 line |
| `GIT_ATTR_SOURCE` at a tree whose `.gitattributes` says `-diff` | binary | 1 line |
| `GIT_WORK_TREE` holding a `-diff` `.gitattributes` | 1 line | 1 line |

The last row is the one the bead predicted wrongly: `log` does not read
attributes from a work tree named by `GIT_WORK_TREE`. The fix pins it anyway.

An empty `GIT_ATTR_SOURCE` is fatal to git (`bad --attr-source or
GIT_ATTR_SOURCE`). That matters because a supply list can only set a value
over the ambient one and cannot remove it.

## The fix

The one log call runs under `credentialReadEnv`: `GIT_CONFIG_NOSYSTEM=1`,
`GIT_CONFIG_GLOBAL=/dev/null`, `GIT_CONFIG_COUNT=0`,
`GIT_CONFIG_PARAMETERS=` (empty), `GIT_ATTR_NOSYSTEM=1`,
`GIT_ATTR_SOURCE=<empty tree>` and `GIT_WORK_TREE=<the temp dir>`. It also
passes `-c core.attributesFile=/dev/null` on the command line, because the
default XDG attributes file needs no config to be read. `gitRawAs` is
`gitRaw` with a supply list, through the existing `gitCaptureAs`.

`GIT_ATTR_SOURCE` is the empty tree rather than unset for the reason above.
A git too old to know the variable ignores it. A SHA-256 repository dies on
it, which the isolated read already fails closed on.

Dropping global config costs the read nothing: `memoryDiff` already pins
every diff-shape setting it depends on (`--no-ext-diff`, `--no-textconv`,
prefixes, colour, context).

## Proof

`TestQACredentialLandShutsOutTheLaunchersGlobalGitConfig` (arm 18,
credentialland_qa_test.go, arm 2) sets the gate's own environment with
`t.Setenv`. It does not write the shared `$HOME`. It has three subtests:
a global driver plus attributes file, a global `core.attributesFile` with
`-diff`, and the XDG default attributes file with `-diff`. Each asserts its
fixture first.

It is not parallel. `t.Setenv` panics under `t.Parallel`, so it is a
top-level test of its own and not arm 17's third subtest, which the bead
asked for: arm 17's parent is parallel. Arm 17's body is now the shared
helper `credLandDriverMergeIsRead`.

Mutants, MEASURED the same day:

- call reverted to afeae305's shape: all three subtests red, and the driver
  subtest reds on all three of its assertions;
- supply kept, `core.attributesFile` pin removed: the XDG subtest alone reds.

`GIT_CONFIG_SYSTEM`, `GIT_CONFIG_PARAMETERS`, `GIT_CONFIG_COUNT` and
`GIT_ATTR_SOURCE` are covered by the probe table above. The test does not
pin each one.
