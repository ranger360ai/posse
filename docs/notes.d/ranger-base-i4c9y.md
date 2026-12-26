# ranger-base-i4c9y — the pre-push gate read who was pushing and never what

ranger-base-ydtaz made the LANDING read every commit it puts on main for a
credential shape. main also moves where no landing runs: the operator's own
commits in the shared checkout, and a branch the push delegate pushes straight
from a seat worktree. The pre-push hook was the last place to catch either,
and it exited 0 on its first line for every caller whose PID does not deny
`git push`. The operator is one of those callers, and so is the push delegate.

MEASURED 2026-12-26, this box (Linux 7.2.15, git 2.56.0), from this bead's
worktree.

## What shipped

- `PrePushHook` (internal/posse/gates.go) no longer exits early when
  `RHQ_TOOLS_DENY` is empty. The deny loop runs first, as before, and over an
  empty list it is a no-op. Every caller it lets through then has git's ref
  list and `$1` handed to `posse gates push-scan`, behind `command -v posse`.
- `RunGatesPushScan` (internal/posse/pushcredential.go) reads the commits each
  ref line carries: `<local> ^<remote-sha> --not --remotes=<name>`. A new ref
  drops the `^<remote-sha>`, a delete is skipped, and a URL push widens the
  exclusion to `--remotes`. It never reads the tree.
- The reader is `credentialInCommits`, factored out of `credentialOnBranch`
  (credentialland.go). Landing and push use one table, one hardened per-commit
  log and one diff reader.
- The judge has three answers, read the way check 4's are. A hit, or a range
  it could not read, exits nonzero with the refusal on stdout and the push is
  refused. A clean range exits 0. Nonzero with nothing on stdout means it
  could not look (no posse, an old posse, a panic). The hook says SKIPPED and
  lets the push through (ADR 0068).
- Override: `POSSE_PUSH_CREDENTIAL_READ=<bead-id>` on the push line. It must
  look like a bead id. The pass is said on stderr and appended to
  `<git-common-dir>/posse-push-overrides.log`. The value is never printed,
  here or in the refusal.

## Cost, and the false-positive rate it inherits

Timed in a remote-less local clone, so the exclusion removes nothing. Load
average was 18-20.

```
range        wall (3 runs)
5 commits    0.161s 0.120s 0.127s
40 commits   0.541s 0.474s 0.517s
600 commits  2.026s 1.027s 1.940s   (stops at its first hit, a9fe894f)
```

The 600-commit range is refused at a9fe894f, a planted test fixture and one of
the three ydtaz counted in main's last 600. A push of main from a box whose
`origin/main` is current reads only the unpushed commits, so it pays for one
fixture-carrying commit about every 200. That push needs the override after a
read.

## Not closed here

- ranger-base-e284p

`--no-verify` and `-c core.hooksPath=` still bypass this hook, as they bypass
every L3 hook (ADR 0025 §1, the cooperative class). The hook's comment says so.
