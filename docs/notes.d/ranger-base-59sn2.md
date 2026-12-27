# The hook-invoked verbs record the repo they ran in (ranger-base-59sn2)

ADR 0092 D10 item 1, built 2026-12-27 from ranger-base-cwpn6's design.

G12's two existing sources are lists somebody was told: the `beads_visibility:`
keys the declared sweep reads, and the roots `clonescan.go` walks. A checkout
that no home declares, with no working tree under any walked root, is in
neither — MEASURED 2026-12-26 by hoover (ranger-base-pk2fu): one such checkout
on this box carried an old-render posse pre-push and no instance's `posse
status` named it.

D10's answer needs no third list, because the copies already call the binary.
The pre-push calls `posse gates push-scan` on every push (since
ranger-base-i4c9y) and a public-stamped repo's commit guard calls `posse gates
vuln-private-scan` on every commit that adds lines (since ranger-base-ihp7y),
both with the copy's own repo as the cwd. This bead is the writing half: the
two verbs write down that they were called. ranger-base-aabw9 is the reading
half (D10.2-D10.4) and is what turns a record into a G12 row.

## What landed

- `internal/posse/hooksighting.go` — `recordHookSighting(dir)`, called first
  thing in `RunGatesPushScan` (`pushcredential.go`) and
  `RunGatesVulnPrivateScan` (`vulnprivate.go`), ahead of every early return and
  whatever the verdict. One record per repo under
  `posseCacheDir()/hook-sightings/`, named `<16 hex>.sighting` — sha256 of the
  resolved repo root, truncated to the width and for the reason
  `bdWriteLockPath` already carries — holding one line: the working tree the
  verb ran in.
- `internal/posse/hooksighting_qa_test.go` — six arms (ADR 0006 §7), arm 1 of
  the suite.

Three choices worth naming, because each had an obvious alternative:

- **The repo is resolved with `repoRootOfTree` and not `hookRepo`.** Both
  answer `--git-common-dir` with a trailing `.git` dropped, and `hookRepo` is
  what the installers ask — but it asks *git*, two `rev-parse` subprocesses,
  and this runs on every commit that adds a line. `repoRootOfTree` reads `.git`
  and `commondir` as files. The deciding reason is not the cost: it is that the
  reader re-derives the repo root with that same function, so a writer asking a
  different question would key records the reader cannot reconcile.
- **A dir that is not the top of a working tree records nothing.** One stat
  buys it. A hook's own cwd always passes (git chdirs to the top of the tree
  before it runs one), so what the guard keeps out is a hand-typed verb in a
  directory no hook will ever run in — and the reader reads this store under a
  cap, which records that can never raise a row would spend.
- **The steady state is one `ReadFile` and no write at all.** The content is
  compared before anything is opened for writing, so a repo whose hooks run
  fifty times a day pays one read and leaves the record's mtime alone — which
  also keeps that mtime from quietly becoming a liveness claim nobody pinned.

## The mutation reading

MEASURED 2026-12-27 on this box, `go test -run TestQAHookSighting
./internal/posse`, one mutation at a time (the battery is six `sed` edits and a
restore; arms are numbered as the pin file numbers them):

| mutation | reds |
| --- | --- |
| the call dropped from `RunGatesPushScan` | 1, 6 |
| the call dropped from `RunGatesVulnPrivateScan` | 2, 6 |
| the writer prints a line to `os.Stdout` | 2, 6 |
| keyed on the working tree, not the repo root | 3 |
| the not-a-working-tree guard dropped | 4 |
| the `MkdirAll` error return dropped | nothing |

Two rows are worth more than the pins they confirm.

**The stdout mutant does not red the pre-push arm.** The hook reads the judge's
stdout through a command substitution and acts on it only when the exit code is
nonzero as well — `[ -n "$posse_cs_out" ] && [ "$posse_cs_rc" -ne 0 ]` — so a
stray line on a CLEAN push is swallowed there and arm 1 stays green over it.
The commit guard's arm is `[ -n "$posse_vp_hit" ]` alone, so the identical line
becomes `$posse_bad` and the commit is refused. Both are deliberate (the
pre-push's three answers are "nonzero with stdout", "zero", "nonzero with
nothing"), and neither is a hole — but it means the cost of a byte on stdout
lands on the committer and not the pusher, which is the opposite of where the
design bead's prose puts it. Arm 6 was added for this: it runs each verb as the
process a hook runs, over clean input, and asserts the contract `cmd/posse`
states for both — exit 0, nothing on fd 1.

**Dropping the `MkdirAll` error return reds nothing, and that is arm 5 working
rather than arm 5 asleep.** What arm 5 defends is the verdict: the same input
through both verbs with a writable cache and with a cache that cannot exist
(its parent is a regular file, ENOTDIR for any uid, root included), compared
byte for byte on stdout and on the returned verdict. A doomed `CreateTemp`
after a doomed `MkdirAll` costs that nothing. An arm that counted syscalls
would have called this a defect; the error return stays because the function
reads better with it, not because a pin demands it.

Arm 5 is also blind to a stdout mutant by construction, and says so: in-process
the verdict goes to a buffer the caller owns, while a mutant writes to the test
binary's own fd 1.

## What this does not close

The residual is ADR 0092 D10.4's and is unchanged by this bead: a checkout
whose copies predate both verbs' calls, one whose guard is stamped non-public
beside a pre-i4c9y pre-push, one no hook of which has run since the first
install carrying this writer, and one whose write was refused (no posse on
PATH, a cage that grants the cache dir nothing, a container seat with its own
`$HOME`). `clone_roots:` still covers the first two. Nothing is READ yet
either: until ranger-base-aabw9 lands, these records are written and nobody
looks at them.

## Verified

- `make fmt-check` rc 0, `make notes-check` rc 0.
- `make tree-check` green in 59.9s. It red twice first, both the class
  ranger-base-a1n52's fragment warns about: `crew-check` on a crew persona's
  name in the MEASURED attribution copied out of ADR 0092 (a doc may name
  them, `internal/` may not), and `treepins-check` on three of these six arms
  being able to take `t.Parallel()` and not doing so.
- `make coldexec-check RUN=TestQAHookSighting` green, 5 cold first execs held
  2.5s each — the arms plant and exec a built binary and a rendered hook, and
  none of them is under a deadline.
- `make tmpdir-check RUN=TestQAHookSighting` green. Not a MUST case under ADR
  0098 D5.2 — no wall predicate moved and no fixture `$HOME` drives a render
  here — typed because these arms do hand a child a scratch `$HOME`.
- `make test` green, rc 0, 36m24s wall, most of it queued behind sibling
  seats. `go run ./cmd/checkorphans` clean afterwards.
- The mutation battery above, and the neighbouring filters green before and
  after: `-run VulnPrivate` in arm 1 and `-run
  'VulnPrivate|PushScan|PrePushHook|HookWall|CloneScan'` under `-tags
  posse_arm2`.
- The box's own `~/.cache/posse/hook-sightings` does not exist after all of
  it, which is the property every arm's scratch `XDG_CACHE_HOME` is for.
- One live reading, 2026-12-27, from this session worktree with a scratch
  `XDG_CACHE_HOME`: `posse gates vuln-private-scan --message` exits 0, prints
  nothing, and leaves one record `94577879bbf909ee.sighting` holding this
  worktree's path — where `printf '%s' <the main checkout> | sha256sum` is
  `94577879bbf909ee…`. A linked worktree's hook run keys the record on the
  clone, which is the whole of the one-record-per-repo claim, read outside a
  fixture.
