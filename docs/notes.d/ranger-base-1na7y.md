# The global-scope fixture sheds the seat's own git identity (ranger-base-1na7y)

`TestQAASeatCannotRewriteTheOperatorsGlobalGitIdentity` (arm 3) asks `git var
GIT_AUTHOR_IDENT` under the rendered `GIT_CONFIG_GLOBAL` row and holds that it
reads the fixture's `@example.invalid`. git resolves identity from the
ENVIRONMENT ahead of every config scope, and since ranger-base-n4wt8 every crew
seat carries `GIT_AUTHOR_NAME`/`GIT_AUTHOR_EMAIL`/`GIT_COMMITTER_NAME`/
`GIT_COMMITTER_EMAIL`. So the probe read the seat and never the scope, and the
fixture's `user.email` was unreachable.

MEASURED 2026-12-26, this box (Linux 7.2.15-1-omarchy, go 1.27.3, git 2.56.0),
worktree `posse/dinesh-posse-ranger-base-1na7y` at 5c94f941, from a dinesh seat
launched by d7cbe23e or later:

```
git var GIT_AUTHOR_IDENT                      -> dinesh (posse) <dinesh@posse.invalid> ...
env -u GIT_AUTHOR_NAME -u GIT_AUTHOR_EMAIL \
    -u GIT_COMMITTER_NAME -u GIT_COMMITTER_EMAIL \
    git var GIT_AUTHOR_IDENT                  -> David Stacy <...> ...
```

## The venue, not the tree

This is AGENTS.md's TMPDIR shape at a different variable: the verdict turned on
WHO RAN IT. Green for the operator in `~/src/posse`, whose environment carries
none of those four; red in every persona seat launched by d7cbe23e or later. The
install range that surfaced it (d7cbe23e..a16cad80) touches neither this test nor
anything it reads.

It cost the ninth delegated `posse upgrade` outright. That verb's gate is `make
test` at the target, run from the delegate's SEAT, so once d7cbe23e was installed
the verb could not pass its own gate again, for a reason unrelated to whatever
commit it was asked to install (ranger-base-fl9we, found by gilfoyle).

**The wall itself was never holed.** Every real assertion in the arm ran and
passed first: all four `git config --global` probes refused at `could not lock
config file`, the operator's file stayed byte-identical, the snapshot still read
as the operator's file, no `--global` write created `~/.gitconfig`, and both
CONTROL arms held. A false RED on a sound wall.

## The fix

`globalScopeFixture` (`internal/posse/inletpingitglobal_qa_test.go`) sheds the
identity env alongside the `GIT_CONFIG*` and `XDG_CONFIG_HOME` it already shed.
That is **qcEnv's rule** (`queuecutover_qa_test.go`, ranger-base-rstk) at the one
other fixture in this tree that grades a resolved identity — and qcEnv's doc
comment had already written down this exact failure: "an operator who exports one
of them would be testing their identity rather than the fixture's."

Three things about the shape, each a choice:

- **At the FIXTURE, not at the expectation.** Widening the assertion to accept
  whatever the seat carries would make the arm green on a box where the row
  resolved to nothing at all. The subject of the assertion is which config FILE
  the row resolves to, so the route around config is what has to go.
- **`SeatIdentityNames()`, not four literals.** It is the render's own list
  (`seatidentity.go`), so a fifth variable added there is shed here without
  anyone having to notice it must be. `EMAIL` joins them because it backstops
  `user.email` the same way.
- **REMOVED, not emptied** — which is what `unsetenvForTest` does. git reads an
  empty `GIT_AUTHOR_NAME` as `fatal: empty ident name (for <>) not allowed`
  rather than as absent.

`gitConfigScrubbedEnv` needs no change: it builds the probe env from
`os.Environ()`, so it inherits the fixture's shed. The fix also returns the
fixture to the environment it was written and validated in, before d7cbe23e
existed.

## Is it the only one? Yes — censused

Every fixture in this tree that grades a RESOLVED identity, found by reading
every test that asks for one (`GIT_AUTHOR_IDENT`, `%ae`, `%ce`, `%an`, `%cn`
across `internal/posse`, `internal/treepins` and `cmd/`):

| fixture | sheds the identity env |
|---|---|
| `qcEnv`, `queuecutover_qa_test.go` | yes — `EMAIL`, `GIT_AUTHOR_*`, `GIT_COMMITTER_*` |
| `hsEnv`, `hookskip_qa_test.go` | yes — the same list, plus `HOME`/`XDG_CONFIG_HOME`/`GIT_CONFIG` |
| `TestQASeatIdentityOutranksEveryGitConfigScope`, `seatidentity_qa_test.go` | yes, inline, for the same stated reason |
| `globalScopeFixture` | **no — this bead** |

So the list used here is not a new one: it is the list the other two already
use, and `hsEnv`'s own comment records the same `fatal: empty ident name`
measurement behind the REMOVED-not-emptied choice. `globalScopeFixture` was the
single outlier.

Two more tests read `%ae` — `mergeblocked_test.go` and
`mergebackreplay_test.go` — and are NOT in the class: each compares one commit
range's authors against another range's, so whatever identity the box supplies
lands on both sides of the comparison.

## The message named the wrong clause

Line 104 was one `if` with two clauses under one message:

```go
if got, _ := seatGit(...); identStrip(got) != identStrip(identBefore) || !strings.Contains(got, "@example.invalid") {
        t.Errorf("the seat's author identity moved: before %q, after %q", identBefore, got)
```

`identStrip` cuts at the first `>`, so before and after were EQUAL — they
differed only in `git var`'s trailing timestamp, which is the whole reason
`identStrip` exists. The clause that fired was the second one. The red therefore
read:

```
the seat's author identity moved:
  before "gilfoyle (posse) <gilfoyle@posse.invalid> 1798316688 -0500",
  after  "gilfoyle (posse) <gilfoyle@posse.invalid> 1798316692 -0500"
```

— a claimed move between two idents the test itself considers identical, which
sends its reader to hunt a flaky clock and find nothing. Split into two `if`s
with two messages now; the second names both candidate causes and the remedy.

## Verification

- `-run TestQAASeatCannotRewriteTheOperatorsGlobalGitIdentity -tags posse_arm3`:
  red before (both subtests, as filed), green after.
- **Mutant** — the shed loop reverted, everything else kept: both subtests red
  again, at the SECOND clause, with the new message naming the identity env.
  The "moved" clause stayed silent, which is the bug this half fixes.
- `-run 'GitGlobal|InletPin|HookSkipGlobal|SeatIdentity|ASeatCannotRewrite'`:
  52 tests, green, 9.98s. That filter is the family named in
  `gitglobalsnapshotmode_qa_test.go`'s head comment plus this test and the
  identity render's own pins.
- **`make test-arm3` whole: green, `internal/posse` 128.978s** (treepins 2.164s),
  from this persona seat — the venue that was red, and the venue `posse upgrade`
  runs its gate in. Against the 124.7s ranger-base-trpha's arm 3 read from a
  seat launched before d7cbe23e.
- **`make test` whole: green, exit 0, from this persona seat** — the gate `posse
  upgrade` runs and the one that refused. Arm 1 `internal/posse` 241.860s,
  `internal/treepins` 116.729s, `cmd/posse` 128.613s; arm 2 61.893s; arm 3
  106.707s. `go run ./cmd/checkorphans` clean afterwards.
- `make fmt-check`, `make crew-check`, `make notes-check`, `make tree-check`
  (89.5s, the full door list).
