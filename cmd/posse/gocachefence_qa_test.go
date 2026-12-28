package main

// QA pin for ranger-base-gszjx (from ranger-base-otytw, finding 2's sibling
// one package over): the GO build cache must not move with the cache root
// this binary's TestMain fences.
//
// WHAT IT HOLDS. configdirfence_test.go's TestMain points $XDG_CACHE_HOME at
// a MkdirTemp, because the plan-usage store, the suite slots and the bd-write
// locks all answer that variable AHEAD of $HOME and this package keeps the
// operator's HOME on purpose — main_test.go's readyEnv wants it, so that the
// child abbreviates paths against the same $HOME this process does
// (ranger-base-h3n11). `go` resolves GOCACHE as $GOCACHE, else
// os.UserCacheDir()/go-build, which on linux IS $XDG_CACHE_HOME — so the row
// hands every `go build` child of this binary a COLD build cache unless
// GOCACHE is pinned to the real one FIRST. There are five such children:
// main_test.go's buildRhq, which most tests in this package reach, plus
// version_test.go, gatesbuildsource_qa_test.go, statuslaunchergov_qa_test.go
// and gatesrelease_qa_test.go.
//
// MEASURED 2026-12-27, go1.27.3 linux/amd64, GOCACHE and XDG_CACHE_HOME both
// unset ambiently — this box's state, and CI's:
//
//	go build -o <tmp> ./cmd/posse                       0.37s, 0.38s
//	env XDG_CACHE_HOME=$(mktemp -d) go build -o <tmp>    6.98s, 6.88s
//	go test . -run '^TestVersionNamesTheCommitWithoutTheLdflag$'
//	  unpinned, as the tree ran it before the fix        9.02s, 9.23s
//	  with GOCACHE=$(go env GOCACHE)                     4.72s, 5.40s
//
// and `env XDG_CACHE_HOME=<d> go env GOCACHE` answers `<d>/go-build`. The
// cost is paid once per run of this binary — the builds after the first are
// warm against the fence's own temp dir, and the differing -ldflags re-link
// rather than recompile — which is exactly why it is invisible: a `make test`
// whose cmd/posse arm is four seconds long reads as a green arm.
//
// WHY IT READS THE ENVIRONMENT AND NOT THE SOURCE, which is the whole of its
// strength. A source pin would hold a SPELLING — the `exec.Command("go",
// "env", "GOCACHE")` statement, and its position above the FenceCacheHome
// call — and would go quiet the moment either was rewritten. The property is
// that this binary's children get a warm cache, and the environment is where
// that property is true or false. It therefore catches both ways the pin
// rots: the block deleted (GOCACHE unset, so `go` falls to the fenced root),
// and the block moved BELOW the fence (GOCACHE pinned to the fenced root's
// own go-build, which is colder still). It is also why it is not a false
// alarm on a box or a CI leg that exports GOCACHE itself: there the property
// already holds and there is nothing to pin.
//
// It owes the Makefile no door: its subject is this binary's environment and
// not the tree, so no rule derives it into the tree-wide class, and
// `go test ./cmd/posse` runs it either way.
//
// This is internal/treepins/gocachefence_qa_test.go's pin, one package over,
// and internal/posse/gocachetemphome_qa_test.go's one variable over (there
// it is $HOME that TestMain moves, ranger-base-6vvgs).
//
// GOMODCACHE is deliberately not asked about. It defaults to $GOPATH/pkg/mod
// and so to $HOME/go/pkg/mod, and this fence does not move HOME — so a pin on
// it here would hold a row that moves nothing, which is a row the next reader
// has to disprove. configdirfence_test.go's TestMain says the same.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ranger360ai/posse/internal/posse"
)

// gcfUnder reports whether p is at or inside dir. filepath.Rel's error is a
// different volume, which is "not under it" — the answer this pin wants.
func gcfUnder(dir, p string) bool {
	rel, err := filepath.Rel(dir, p)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

func TestQAGoBuildCacheDoesNotFollowTheFencedCacheHome(t *testing.T) {
	t.Parallel()
	// The pin is TestMain reading `go env`, so a box without `go` is a box
	// where it cannot have run — the precondition, stated rather than
	// assumed. Both siblings state the same one.
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go on PATH")
	}
	fence := os.Getenv(posse.CacheHomeVar)
	if fence == "" {
		t.Fatalf("%s is unset in this test binary — TestMain's cache fence is gone, so the plan-usage store, the suite slots and the bd-write locks this binary and its children resolve are all in the operator's own ~/.cache/posse (ranger-base-h3n11). That is the finding this pin is the price of, and it has to be fixed before the question below means anything.", posse.CacheHomeVar)
	}

	v := os.Getenv("GOCACHE")
	switch {
	case v == "":
		t.Errorf("GOCACHE is unset, so `go` resolves it as os.UserCacheDir()/go-build — which on linux is $%s, this binary's fenced cache root %s. Every `go build` child of this binary then builds against a COLD cache: 9.02s against 4.72s for one test that shells out, MEASURED 2026-12-27 (ranger-base-gszjx). configdirfence_test.go's TestMain pins it from `go env GOCACHE` AHEAD of the fence; that block is gone or no longer sets it.",
			posse.CacheHomeVar, fence)
	case gcfUnder(fence, v):
		t.Errorf("GOCACHE=%q is inside this binary's fenced cache root %q, so it is empty and every go-build child here pays a cold cache (ranger-base-gszjx). configdirfence_test.go's TestMain asks `go env GOCACHE` and pins the answer — that ask has to come BEFORE the fence, because the fence is what hides the answer it is asking for.",
			v, fence)
	}
}
