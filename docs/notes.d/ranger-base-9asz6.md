# Two routes to a hooks dir, both of them scoped to a repo posse was told about

ranger-base-9asz6, 2026-12-14. A bead was filed because two clones on this box
held none of posse's hooks while crew seats — seats whose PID denies
`Bash(git push:*)` — were plainly working in them. It listed four candidate
reasons. The reason is a fifth one, and it is not a defect: **posse reaches a
repo's hooks dir by exactly two routes, and neither route had ever been handed
those clones.**

The routes:

- **The launcher**, `internal/posse/herdrback.go`: on a session create, into
  the repo of the session's own launch `dir` — its COMMON hooks dir, so one
  install covers every worktree of that repo, and no other path.
- **The sweep**, `internal/posse/hookfresh.go`: over the `beads_visibility:`
  keys, the operator's own declaration of which repos posse guards.

## What was measured

MEASURED 2026-12-14, this box. Eight clones; six carry both hooks, two carry
neither. The rule fits 8 of 8: **a clone carries posse's wall iff it has been a
launch `dir` or is a `beads_visibility:` key.** The two that carry neither wall
are exactly the two that are neither.

Each of the four candidates the bead listed is ruled out by a reading, not by
an argument:

| candidate | ruled out by |
|---|---|
| the hooks path is managed or the launch was caged | `git rev-parse --git-path hooks` answers the RELATIVE `.git/hooks` in both clones, so `managedHooksDir` returns at its first branch with `Managed=false` and the launch takes the unmanaged arm. From a linked worktree the answer is absolute and the common-dir leg of that loop matches, so `Managed=false` there too. The caged arm does not apply: on the unmanaged arm the pre-push install sits ABOVE the `caged` switch and is reached at every tier. |
| the install ran and failed silently | both hooks dirs are untouched since `git clone` — each dir's mtime equals its 14 `*.sample` files' mtime to the microsecond, and the clone timestamp is in the reflog. A failed install would still have run `MkdirAll` over the dir. |
| something removed the files afterwards | same reading: a removal leaves the dir's mtime LATER than its samples'. (One of the two now reads later, because the bead's own write probe touched it.) |
| the sessions predate the unconditional install | `InstallPrePushHook(dir)` has been on the launcher's unmanaged arm since this repo's first commit, 5668b76e, and both clones postdate it by eleven weeks. |

## How the seats got there without a launch

By typing `git worktree add`. Census over all 513 claude transcript project
directories on this box: 511 have their cwd in a worktree of THIS repo, one is
`$HOME`, one is another declared clone — **not one** has a cwd inside either
unwalled clone. A grep for worktree-add over every transcript accounts for all
43 worktrees in the two clones: each was created by a seat whose launch `dir`
was a worktree of this repo, reaching sideways into another clone. The worktree
names are bead-id suffixes and the branches are persona or topic branches,
neither of which is posse's own naming — `SessionTreePath` gives
`<root>/<repo basename>/<session>`, and a session name carries the persona and
the bead.

So the launcher installed where it was launched, correctly, and the sweep swept
what it was told to sweep, correctly. What nothing did was say which repos that
covers.

## What landed

`ReportHookWall`'s clean line now carries the denominator and names the list:
it used to read `hook wall (promote): 6 repo(s) carry this binary's render`,
which reads as a verdict on the box and is a verdict on a config list. The
degraded branch already printed the config keys it was talking about; the clean
line — the one a reader trusts and stops reading — did not. `hookfresh.go`'s
head comment carries the two routes and this measurement.

Nothing about the two clones' own hooks changed, and nothing here installs
anything: both arms of the bead's DONE WHEN presumed a launch into those
clones, and there is no launch into them to carry an install or to print a
warning.

## Not closed here

- ranger-base-stb15
- ranger-base-emq3y
