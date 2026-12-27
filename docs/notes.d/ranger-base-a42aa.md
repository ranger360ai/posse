# ranger-base-a42aa — the third fence gets its cache root, and what the GOCACHE pin beside it is worth

`internal/treepins`'s `TestMain` fenced the CLI config homes
(`posse.FenceCLIHomes`) and not the cache root. That package keeps the
operator's `HOME` on purpose — `quickstart_test.go` and its siblings need it
— and `posseCacheDir` (`internal/posse/suitelock.go`) answers
`$XDG_CACHE_HOME` ahead of `$HOME`. With that variable unset, which is this
box's state, every cache-rooted store the test binary and its children
resolved was the operator's own `~/.cache/posse`: the suite slots, the
upgrade lock, the bd write lock, the hook-sightings records, and the
plan-usage snapshot with its read log.

Third binary with a fence, and the only one that had no cache fence at all.
`cmd/posse`'s `TestMain` has had one since ADR 0080 D11; `internal/posse`'s
pins `HOME` instead and is ranger-base-h3n11.

## What it was resolving, MEASURED

2026-12-27, linux 7.2.15, go1.27.3 linux/amd64, `XDG_CACHE_HOME` and
`GOCACHE` both unset. Planting the wrong variable name in the fence and
letting its own ask answer:

```
panic: cache fence: with XDG_CACHE_HOME_MUTANT=/tmp/posse-cache-fence-3553900750,
  posse.UpgradeLockPath() answers ~/.cache/posse/upgrade.lock
  — outside the fence
```

That path is the pre-fix reading: the operator's own store, under the
operator's own home. The panic prints that home absolute and this page writes
it as `~`, because the page is public and `make identity-check` cannot catch a
box path built from this username — ADR 0024 D1.3, where the username equals
posse's own module name, so nothing is derived from it and the residual is the
writer's. (The first version of this fragment wrote the literal and the push
was held for it.)

It is also the mutant that kills the ask: the fence asks
`posse.UpgradeLockPath()`, the one exported resolver that reads
`posseCacheDir` with no override of its own — `SuiteLockDir` answers
`$POSSE_SUITE_LOCK_DIR` first, which a seat may set deliberately, so it would
false-red — and panics naming the answer when it lands outside the fence.

## The GOCACHE pin, and why GOMODCACHE is not beside it

`go` resolves `GOCACHE` as `$GOCACHE`, else `os.UserCacheDir()/go-build`,
which on linux **is** `$XDG_CACHE_HOME`. So the fence alone hands every
`go build`, `go run` and `scripts/gotest.sh` child in the package a cold
build cache:

```
$ env XDG_CACHE_HOME=$(mktemp -d) go env GOCACHE
/tmp/tmp.1ApSTkhgze/go-build
```

Priced in isolation, `go build -o <tmp> ./cmd/posse`, three runs each at a
one-minute load average of 11.0–11.3:

| cache root | run 1 | run 2 | run 3 |
|---|---|---|---|
| the box's own (what the pin restores) | 0s | 1s | 0s |
| a fresh `XDG_CACHE_HOME`, `GOCACHE` unpinned | 7s | 6s | 7s |

Roughly 6s per cold `go` child, and **bounded** — the module cache is not
moved, because `GOMODCACHE` defaults to `$GOPATH/pkg/mod` and so to
`$HOME/go/pkg/mod`, and this fence does not move `HOME`. That is also why
`GOMODCACHE` is not pinned here while `internal/posse/herdr_test.go` pins
both (ranger-base-6vvgs): there it is `HOME` that moves. A row that moves
nothing is a row the next reader has to disprove.

On darwin the fence costs nothing at all on this axis: `os.UserCacheDir()`
answers `$HOME/Library/Caches` and does not read `XDG_CACHE_HOME`, so
`GOCACHE` never moves there. The pin makes both platforms read the same.

## The suite, three ways

`make treepins` (one suite slot each, `-count=1`, warm build cache), in the
order run, 2026-12-27 18:00–18:07:

| | package | wall | load at start → end |
|---|---|---|---|
| before, no cache fence | 129.026s | 133s | 4.55 → 14.99 |
| fence + GOCACHE pin | **113.200s** | 114s | 4.87 → 7.06 |
| fence, pin removed | 133.862s | 135s | 5.71 → 17.33 |

All three green. **The honest reading is that the fence costs nothing
measurable at this package's size, and the three walls sit inside the band
this box's own load produces** — the pinned run is 15.8s *faster* than the
unfenced baseline, which no change to a fence can explain. Price the pin
from the isolated table above, not from this one: ~6s per cold `go` child,
paid a handful of times against one shared new cache root. What the suite
table does establish is the thing the bead was worried about — this change
does not move a 2-minute package into a longer bracket.

Note for anyone reading the bead: it prices this package at ~590s. That
figure predates ranger-base-a3ntx, which gave 386 of its tests `t.Parallel`.
It is a 113–134s package now.

## Not closed here

- ranger-base-h3n11
