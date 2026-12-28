# ranger-base-gszjx — cmd/posse's cache fence handed every `go build` shellout a cold GOCACHE

2026-12-27

`ranger-base-otytw` wrote the GOCACHE pin's guard for `internal/treepins` and
filed this: `cmd/posse/configdirfence_test.go`'s `TestMain` has the IDENTICAL
cache fence — `posse.FenceCacheHome(cache, {CacheHomeVar: cache})` — with no
GOCACHE pin ahead of it. Same mechanism, one package over, and the package
with the most `go build` children in the tree.

## The mechanism

`go` resolves `GOCACHE` as `$GOCACHE`, else `os.UserCacheDir()/go-build` —
which on linux IS `$XDG_CACHE_HOME`. The cache fence points that variable at a
fresh `MkdirTemp`, so with `GOCACHE` unset ambiently, which is this box's state
and CI's, every `go build` child of the test binary resolved its build cache
inside the fence's temp dir and built cold.

Five children pay it: `main_test.go:134`'s `buildRhq`, which most tests in the
package reach, plus `version_test.go:33`, `gatesbuildsource_qa_test.go:92`,
`statuslaunchergov_qa_test.go:84` and `gatesrelease_qa_test.go:46`. The cost is
paid once per run of the binary — the builds after the first are warm against
the fence's own temp dir, and the differing `-ldflags` re-link rather than
recompile — which is exactly why it was invisible: a `make test` whose
cmd/posse arm is four seconds longer reads as a green arm.

MEASURED 2026-12-27, go1.27.3 linux/amd64, `GOCACHE` and `XDG_CACHE_HOME` both
unset ambiently:

| | |
|---|---|
| `go build -o <tmp> ./cmd/posse`, warm | 0.37s, 0.38s |
| `env XDG_CACHE_HOME=$(mktemp -d) go build -o <tmp> ./cmd/posse` | 6.98s, 6.88s |

and `env XDG_CACHE_HOME=<d> go env GOCACHE` answers `<d>/go-build`.

The live reading, on one test that shells out to `go build`
(`-run '^TestVersionNamesTheCommitWithoutTheLdflag$'`, `-count=1`):

| | one-minute load | reading |
|---|---|---|
| as the tree ran it, unpinned | 3.94–5.19 | 9.02s, 9.23s |
| with `GOCACHE=$(go env GOCACHE)` | 3.94–5.19 | 4.72s, 5.40s |
| as the tree ran it, unpinned | 21.8–33.0 | 10.374s, 11.397s |
| with `GOCACHE=$(go env GOCACHE)` | 18.1–21.8 | 5.187s, 4.857s |

The first pair is the filing bead's reading; the second two are this bead's, on
a much busier box. The ratio holds across a sixfold change in load, which is
what says the four and a half seconds are the cache and not the queue. After
the fix the same test read 5.679s and 5.243s at a load of 19.97–20.
`internal/posse` needs nothing: its `TestMain` replaces `$HOME` for the whole
binary and already pins both caches (`ranger-base-6vvgs`).

## The fix, and the pin that holds it

Two lines in `cmd/posse/configdirfence_test.go`'s `TestMain` — ask
`go env GOCACHE`, `os.Setenv` the answer — placed BEFORE the `FenceCacheHome`
call, because the fence is what hides the answer the ask wants. `GOMODCACHE` is
deliberately not pinned beside it: it defaults to `$GOPATH/pkg/mod` and so to
`$HOME/go/pkg/mod`, and this fence does not move `HOME` (`main_test.go`'s
`readyEnv` keeps the operator's on purpose). A row that moves nothing is a row
the next reader has to disprove.

The guard is `cmd/posse/gocachefence_qa_test.go`'s
`TestQAGoBuildCacheDoesNotFollowTheFencedCacheHome`, a copy of
`internal/treepins/gocachefence_qa_test.go` (`ranger-base-otytw`) and one
variable over from `internal/posse/gocachetemphome_qa_test.go`
(`ranger-base-6vvgs`), where it is `$HOME` that `TestMain` moves.

**It reads the ENVIRONMENT, not the source, and that is the whole of its
strength.** A source pin would hold a spelling — the
`exec.Command("go", "env", "GOCACHE")` statement, and its position above the
`FenceCacheHome` call — and would go quiet the moment either was rewritten. The
property is that this binary's children get a warm cache, and the environment
is where that property is true or false. It is also why it is not a false alarm
on a box or a CI leg that exports `GOCACHE` itself: there the property already
holds and there is nothing to pin.

It owes the Makefile no door — its subject is the binary's environment and not
the tree, so no rule derives it into the tree-wide class, and
`go test ./cmd/posse` runs it either way. It moves no pin numeral.

MUTATION-GRADED, this box, 2026-12-27, tree restored from a copy after each
(`git status --porcelain` showed only this bead's own two paths both times):

| mutant | compiles | pin |
|---|---|---|
| A — the pin block deleted, and with it the `os/exec` import only it uses | `go vet` clean | **RED**, naming the fenced root: "GOCACHE is unset, so `go` resolves it as `os.UserCacheDir()/go-build` … `/tmp/posse-cache-fence-…`" |
| B — the block MOVED BELOW the fence | `go vet` clean | **RED**: "GOCACHE=`/tmp/posse-cache-fence-…/go-build` is inside this binary's fenced cache root" |

md5 of `configdirfence_test.go` moved `a5245a1e` → `2efd62f7` for A and
`a5245a1e` → `c0ace1b0` for B, so both plants applied.

Mutant A needs the import dropped as well as the block, which is the one
difference from the `internal/treepins` grading: there `os/exec` has other
callers in the same file, here it does not, so a block deleted without its
import does not compile and is not a valid mutant. Dropping it is what an
author deleting the block would do anyway.

B is the reading the prose in `ranger-base-ihco9` and `ranger-base-bgmsy`
asked for and could not enforce — "keep the GOCACHE pin ahead of it" — and
it is now mechanical in both packages that carry the fence.
