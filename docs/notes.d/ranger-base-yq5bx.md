# ranger-base-yq5bx — the temp-root census reads a name in its own scope

The tree-wide temp-root census
(`internal/treepins/temproot_qa_test.go`, `make treepins-check`) built ONE
name-to-literal map for the whole Go package — package level and function
bodies alike, every file of the package in it — and applied it to the bare
ident a call site spells as its parent. So a PARAMETER resolved, which is the
one thing a parameter cannot do: `os.MkdirTemp(root, …)` inherited whatever
literal some other function's local `root` happened to hold, in another file,
with no relation to the call. `trScope` replaces the flat map with the scope
chain Go itself uses: the innermost function that KNOWS a name answers,
whether or not it can say what that name holds, and the package's own `const`
and `var` declarations are the foot of the chain.

The reading that found site eleven is untouched: a parent resolved across
files through a package-level const (`bwrapTmpMount`, declared in
`wallseatcache.go` and used in `bwraptmp_qa_test.go`). What is gone is the
rest of that reach.

## What it moved (MEASURED 2026-12-27, linux, this box)

The census over the tree at `5e8871f3`, before and after, every root dumped
with its file, line, parent reading, prefix and verdict:

| | Go roots | Python roots |
|---|---|---|
| before | 22 | 8 |
| after | 20 | 8 |

The 20 that stayed are byte-identical across the two runs in file, line,
parent, prefix and verdict. The two that left were in the census on another
function's local and on nothing else:

- `internal/posse/upgrade.go:857` — `os.MkdirTemp(root, "posse-upgrade-run.")`.
  Its `root` is `root := upgradePrivateRoot()`, a local bound to a CALL. The
  census reported its parent as `""`, taken from `memoryland.go`'s two
  `root := ""` lines.
- `internal/posse/wall_helpers_test.go:265` — `os.MkdirTemp(declared, "posse-ungranted-")`.
  Its `declared` comes out of a three-value assignment the reader binds
  nothing from. It was reported as ambiguous over two literals, on the
  strength of `prephostfence.go`'s `declared = ""` and
  `wallungrantedroot_qa_test.go`'s `const … declared = "/elsewhere/ungranted"`.

Neither call has a shared temp parent, and both were audited rather than
assumed before being let go of: upgrade's parent is
`<a blanket temp grant>/posse-upgrade`, which is INSIDE the namespace itself,
so the reaper's `posse-*` glob collects the parent and the child with it
(`/tmp/posse-upgrade/posse-upgrade-run.48937323` was live on this box while
this was read); `wall_helpers_test.go`'s is whatever root the seat declared in
`envUngrantedFixtureRoot`, a value no source reader can read, and
`ungrantedGrantRefusal` makes that arm fail outright if the declared root
turns out to be inside a blanket temp grant. Both are now named in the head
comment's audited out-of-scope roster, which goes from three live roots to
five. So neither was ever this pin's business, and both carry a `posse-`
prefix anyway — which is why four weeks of
green said nothing about it. `trGoRoots` moves 21 -> 20 (the first landing to
LOWER it) and `trPyRootsN` 7 -> 8, the latter a separate decision with its own
before-reading: the Python half anchors its assignment regexp at column 0, so
it never read a function-local binding and never had this hole, and 8 is the
live count on both sides of the fix.

## The repro

The site this bead was filed from has not landed on `main` yet — its parameter
was renamed there to get out of the reader's way — so the shape was planted on
the live tree instead:
`func zzYq5bxRun(repo, root string)` over `os.MkdirTemp(root, "run-")`, in
`internal/posse`, with that package's `memoryland.go` unchanged.

- Reader as it stood: **FAIL** —
  `internal/posse/zzyq5bxrepro.go:9 makes a temp root under a shared temp
  directory ("") as os.MkdirTemp(root, "run-")`, 23 in-scope Go roots. The
  parent named is one the code does not have.
- Scoped reader: **PASS**, 20 in-scope Go roots; the planted call is out of
  scope, which is what the head comment's "WHAT IS STILL LOOSE" paragraph has
  said about a parameter since the pin was written.

## Mutants, six for six, each for its own planted line

The tree arm does NOT catch a revert of this fix: the two false-ins come back,
the count goes UP, and the roots floor is one-directional. The control arm
(`TestQATheTempRootCensusCanStillSayNo`) is the whole of what holds it, which
is why the fixture now plants the defect rather than only the rule.

| mutant | verdict | the line it named |
|---|---|---|
| the flat package-wide map restored (the fix reverted) | control RED, tree arm GREEN at 22 | +19, +25, +50, +55, +66, +79 — six roots in scope on another scope's literal, line 25 being the bead's own defect |
| `trFuncScope` forgets receiver, parameters and results | control RED | +66, a closure's own parameter resolved from the enclosing local |
| `lookup` answers from the outermost scope that knows the name | control RED | +55 and -60: shadowing inverted, caught in both directions |
| `trBindStmts` walks into a nested function | control RED | +79, a name a closure bound reaching the enclosing scope |
| `lookup` falls through a scope that knows a name but binds it to no literal | control RED | +66 |
| `trGoRoots` raised one above the live count | tree arm FATAL | `found 20 … want at least 21` |

Line 25 and line 31 of the planted fixture are one claim in two halves, and
the second is why the fix is a scope chain rather than "score any
function-declared name unknown": `g`'s `root` is a parameter and must be OUT
even though `h` binds the same name to `""`, while `h`'s own `root` must still
resolve — because the live local `const varTmpRoot = "/var/tmp"` in
`wall_helpers_test.go` is that same shape, and a blunter fix would have taken
it out of the census too.

## Not closed here

- ranger-base-rg6gy
- ranger-base-nq49m
