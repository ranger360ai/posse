# Witnesses for two render refusals' non-link arms (ranger-base-z54g4)

*2026-12-28 · gwart · from ranger-base-vfkdd's verify of ranger-base-mwdaq and ranger-base-fo1vb*

## What changed

No behaviour. Each of three refusal arms was correct, and each survived a
mutant that turned it back into a silent skip. The pins now catch all three.

- `codexMemoriesDB`'s lstat-error arm (`internal/posse/wallexecconfig.go`).
  `TestQAWallRuntimeConfigCodexMemoriesDBNonRegularNameRefuses` gets an
  `unsearchable codex home` subtest. It makes `<codex home>` mode 000, so the
  lstat fails with EACCES and not ENOENT. Then it asserts that
  `codexMemoriesDBRefusal` and both renders cite mwdaq. The direct call is
  the strict check. With the arm mutated, the renders still refuse, but on
  fo1vb's lstat of another leaf in the same home.
- `denyFileLeafRefusal`'s lstat-error arm (`internal/posse/seatbelt.go`).
  `TestQAWallDenyFileLeafRefusesAPlantedLinkAtEveryPlantableProducer` now
  makes the leaf's directory mode 000 for the rows in `dflUnsearchable`
  (claude exec config, grok exec member, claude masked cache) and asserts
  that both renders refuse. The codex rows are left out because mwdaq refuses
  first there. The git rows: ranger-base-ah0q5.
- `denyFileLeafRefusal`'s non-regular arm, past a link. The same test's inner
  loop now also plants a directory and a FIFO at every producer's leaf.

## Verified

MEASURED 2026-12-28, linux, this worktree. Each mutant below goes red under
its narrow filter, and goes back to green when restored:

| mutant | filter | before | after |
|---|---|---|---|
| mwdaq lstat-error arm → `return nil, nil` | `TestQAWallRuntimeConfigCodexMemoriesDB` | ok | FAIL |
| fo1vb lstat-error arm → `continue` | `WallDenyFileLeaf` | ok | FAIL |
| fo1vb `!IsRegular()` → `ModeSymlink != 0` | `WallDenyFileLeaf` | ok | FAIL |

The mode-000 arms skip when the test runs as root, which can search a mode-000
directory.

## Not closed here

- ranger-base-ah0q5
