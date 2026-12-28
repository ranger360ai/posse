# A file-shaped deny a seat could have planted keeps its name (ranger-base-fo1vb)

2026-12-28. One class, closed for every producer of
`SeatbeltCarveOut.DenyFile`.
Measured on the D1 host (linux 7.2.15).

## The hole

`SeatbeltCarveOut`'s `add()` runs every entry through `absResolve`, which
follows a link at the LAST component too. So a link at a file-shaped deny's
name put its TARGET on the deny list: SBPL denied the target, bwrap bound the
target over itself, and nothing covered the name. It stayed a link inside a
directory the seat writes, which the seat could repoint or replace, and which
an uncaged reader of that file follows to wherever the seat pointed it.

A seat can plant that link wherever the file is absent and its directory is
inside the seat's write set. That is git's lockfiles and `config.worktree`
(absent on every healthy repo), codex's memories db (absent until codex makes
it), and any CLI-home member the seat found absent before its carve existed.

One producer was worse. `cliHomeExecMembers` resolved codex's and grok's
`config.toml` WHOLE, guard included. So a link there pointing outside the CLI
home failed the guard, and the name was not carved at all.

## Census

| producer | leaf's directory | plantable |
|---|---|---|
| `HomeConstitutionFiles` | posse home | no — ADR 0015 §2 keeps it out of every grant |
| `sessionGitConfigFiles` | `.git` (main checkout: inside the cwd grant) | yes, main checkout |
| `sessionWorktreeIdentityFiles` | per-worktree git dir (granted whole) | yes |
| `claudeExecConfig` / `runtimeConfigFiles` / `runtimeExecMembers` (seeded) | the CLI home (the state grant) | yes |
| `claudeManagedCache` (masked) | claude's config dir | yes (bwrap's mask arm already lstat'd; seatbelt did not) |
| `codexMemoriesDB` | codex home | yes |

## The fix

One rule, not one per producer. "Plantable" means the leaf's directory is
inside the write set:

- `denyFileLeaf` resolves the directory and keeps the leaf's name when the
  directory is write-granted. Otherwise it is `absResolve` as before, so an
  operator's own link at `config.yaml` is still followed and its target is
  still denied. For a regular file or an absent one, the two spellings are the
  same path.
- `denyFileLeafRefusal` is asked by both renders (`bwrapRender` and
  `renderSeatbeltInto`). A kept leaf that is a link, live or dangling, or any
  other non-regular file, refuses the launch: "Remove it on the host and
  relaunch". A skip would leave the name as writable as the bug did.
- `config.toml` is joined onto the resolved home like every other member. Its
  guard is still its own path, because a state grant may name that file
  alone, and `guardGranted` checks it without following a link at the leaf.

**Seeds were not a second hole.** `PrepSeed` is `O_EXCL`, so a seed over a
dangling link failed `EEXIST`. A live link's target already existed and got no
seed. The launch then failed at bwrap's missing source. The refusal now fires
first and names the remedy.

## Pins

`internal/posse/walldenyfileleaf_qa_test.go`, `-run WallDenyFileLeaf`:

- one subtest per plantable producer (eight). Each has a regular-file control
  that renders, then checks that a link to a seat-writable file and a dangling
  link each refuse both renders, and that the carve never names the target.
- the negative case: an operator's link at `config.yaml`, live and dangling,
  is not refused, and the live one's target is still carved.

Four mutants, all killed: the refusal returning nil (8 reds), the leaf
resolved as before (8 reds), the refusal's grant gate dropped (the dangling
negative arm reds), and the guard check following the leaf again (the
config.toml subtest reds).

## Not closed here

- ranger-base-w23y4
