package treepins

// QA pin for ranger-base-otytw finding 2 (from the ranger-base-bykfz verify):
// the GO build cache must not move with the cache root this binary's TestMain
// fences.
//
// WHAT IT HOLDS. configdirfence_test.go's TestMain points $XDG_CACHE_HOME at a
// MkdirTemp, because posseCacheDir (internal/posse/suitelock.go) answers that
// variable AHEAD of $HOME and this package keeps the operator's HOME on
// purpose — so without the row, every cache-rooted store this binary and its
// children resolve is the operator's own ~/.cache/posse (ranger-base-a42aa,
// from -h3n11). `go` resolves GOCACHE as $GOCACHE, else
// os.UserCacheDir()/go-build, which on linux IS $XDG_CACHE_HOME — so the row
// hands every `go build`, `go run` and scripts/gotest.sh child in this package
// a COLD build cache unless GOCACHE is pinned to the real one FIRST. a42aa
// wrote that pin and put it ahead of the fence; nothing read it.
//
// MEASURED 2026-12-27 at HEAD 713d7536 (the bykfz verify, one-minute load
// average 3.75-4.82, both suite slots free): with the pin block deleted,
//
//	go test . -run '^TestClaudeConfigDirIsFenced$'   0.443s -> 7.244s
//	make treepins-check                              38.0s -> 73.4s
//
// and nothing red. `go vet` was clean and the mutant compiled, so the
// complement door nearly doubled with no test saying so. ranger-base-ihco9 and
// ranger-base-bgmsy each carry "keep the GOCACHE pin ahead of it" in prose,
// which is what this makes mechanical.
//
// WHY IT READS THE ENVIRONMENT AND NOT THE SOURCE, which is the whole of its
// strength. A source pin would hold a SPELLING — the `exec.Command("go", "env",
// "GOCACHE")` statement, and its position above the FenceCacheHome call — and
// would go quiet the moment either was rewritten. The property is that this
// binary's children get a warm cache, and the environment is where that
// property is true or false. It therefore catches both ways the pin rots: the
// block deleted (GOCACHE unset, so `go` falls to the fenced root), and the
// block moved BELOW the fence (GOCACHE pinned to the fenced root's own
// go-build, which is colder still). It is also why it is not a false alarm on
// a box or a CI leg that exports GOCACHE itself: there the property already
// holds and there is nothing to pin.
//
// It owes the Makefile no door — its subject is this binary's environment and
// not the tree, so no rule derives it into the tree-wide class — and
// `make treepins-check` runs it either way (ADR 0098 D4). This is
// internal/posse/gocachetemphome_qa_test.go's shape, one package over and one
// variable over: there it is $HOME that TestMain moves (ranger-base-6vvgs),
// here the cache root.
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
	// assumed. gocachetemphome_qa_test.go states the same one.
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go on PATH")
	}
	fence := os.Getenv(posse.CacheHomeVar)
	if fence == "" {
		t.Fatalf("%s is unset in this test binary — TestMain's cache fence is gone, so every cache-rooted store this binary and its children resolve is the operator's own ~/.cache/posse (ranger-base-a42aa). That is the finding this pin is the price of, and it has to be fixed before the question below means anything.", posse.CacheHomeVar)
	}

	v := os.Getenv("GOCACHE")
	switch {
	case v == "":
		t.Errorf("GOCACHE is unset, so `go` resolves it as os.UserCacheDir()/go-build — which on linux is $%s, this binary's fenced cache root %s. Every `go build`, `go run` and scripts/gotest.sh child in this package then builds against a COLD cache: 0.443s -> 7.244s for one test and 38.0s -> 73.4s for `make treepins-check`, MEASURED 2026-12-27 (ranger-base-otytw). configdirfence_test.go's TestMain pins it from `go env GOCACHE` AHEAD of the fence; that block is gone or no longer sets it.",
			posse.CacheHomeVar, fence)
	case gcfUnder(fence, v):
		t.Errorf("GOCACHE=%q is inside this binary's fenced cache root %q, so it is empty and every go-build child in this package pays a cold cache (ranger-base-otytw). configdirfence_test.go's TestMain asks `go env GOCACHE` and pins the answer — that ask has to come BEFORE the fence, because the fence is what hides the answer it is asking for.",
			v, fence)
	}
}
