package posse

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The cross-call half of gatesSplitPath's symlink walk (ranger-base-aji0d,
// from ranger-base-sspjk). Two counters and one re-point, which are the two
// halves of the same claim: that the walk stops asking the filesystem for an
// answer it already has, AND that it still asks when the answer has moved.
//
// WHY IT IS COUNTED AND NOT TIMED. MEASURED 2026-12-28, crew box (linux
// 7.2.15, 16 cores, 27.2 GiB, go1.27.3-X:nodwarf5): a CPU profile of
// internal/posse arm 1 charged PathOutsideGates 26.40s of 184.28s of samples
// — 14.33% of the arm — 55.80% of it under protocolEnv (once per bounded
// child) and 42.05% under resolveOutside (once per shim rendered). The defect
// was never one slow call; it was the same seventeen EvalSymlinks walks
// repeated per exec. So the property is a RATIO — walks must stop growing
// with calls — and a wall-clock pin would read the box instead.
//
// NEITHER TEST IS PARALLEL, and not only because of t.Setenv: gatesPathAsked
// and gatesPathWalked are package-level, so a concurrent caller would be
// counted into this one's deltas (cmd/testparallel filter 2).

// The two counters. The regression this fails on is a cache that is consulted
// but never hit — a key that changes per call, a validator that never
// matches — which reads as one walk per element per call and nothing else in
// the suite would notice, because the answers would all still be right.
func TestGatesPathResolveStopsWalkingAnUnchangedPath(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real", "bin")
	keep := filepath.Join(dir, "keep", "bin")
	for _, d := range []string{real, keep} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// A symlinked element and a plain one: the first is what a resolution is
	// FOR, the second is what most of a real PATH is.
	link := filepath.Join(dir, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	sep := string(os.PathListSeparator)
	t.Setenv("PATH", strings.Join([]string{link, keep}, sep))

	want := PathOutsideGates("") // the warm call: both elements resolved once
	if want != strings.Join([]string{link, keep}, sep) {
		t.Fatalf("PathOutsideGates(\"\") = %q — neither element is gates-shaped, so this pin measures nothing", want)
	}

	const n = 200
	asked0, walked0 := gatesPathAsked.Load(), gatesPathWalked.Load()
	for i := 0; i < n; i++ {
		if got := PathOutsideGates(""); got != want {
			t.Fatalf("call %d of an unchanged PATH answered %q, want %q", i, got, want)
		}
	}
	asked := gatesPathAsked.Load() - asked0
	walked := gatesPathWalked.Load() - walked0

	// Two elements per call, so the asks are the denominator and they have to
	// be there: a cache consulted ABOVE the ask would make the ratio below
	// look perfect while measuring nothing.
	if asked < 2*n {
		t.Errorf("gatesSplitPath asked about %d elements over %d calls, want at least %d — the counter is not on the path this pin grades", asked, n, 2*n)
	}
	// Measured expectation is exactly 0: both elements were resolved by the
	// warm call and neither moved. The slack is for a concurrent product
	// caller in this binary resolving an element of its own for the first
	// time; a per-call regression is 2*n = 400, two orders out.
	if walked > 4 {
		t.Errorf("gatesSplitPath ran %d symlink walks over %d calls of an UNCHANGED PATH (want 0, slack 4) — the cross-call answer is not being reused, which is the whole of ranger-base-aji0d", walked, n)
	}
}

// The re-point. This is the test that would be STALE under a cache keyed on
// the element path alone, which is the invalidation question the bead was
// filed on: the PATH string does not change here, only what one of its
// elements resolves to. Nothing in internal/posse or cmd/posse did this when
// the cache landed (censused 2026-12-28, by the twelve test files that both
// create a symlink and set PATH: every one of them plants the link BEFORE
// putting it on PATH and never re-points it). So it is written here on
// purpose, to be the member of that class rather than to find one.
func TestGatesPathResolveSeesAnElementRepointedUnderAnUnchangedPath(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain", "bin")
	gatesBin := filepath.Join(dir, "state", "gates", "alpha", "bin")
	for _, d := range []string{plain, gatesBin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	alias := filepath.Join(dir, "tools") // spells nothing a literal match catches
	if err := os.Symlink(plain, alias); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", alias)

	if got := PathOutsideGates(""); got != alias {
		t.Fatalf("PathOutsideGates(\"\") = %q, want %q — an alias to a plain bin dir is handed on", got, alias)
	}

	// Same PATH string, same element name, different destination.
	if err := os.Remove(alias); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(gatesBin, alias); err != nil {
		t.Fatal(err)
	}
	if got := PathOutsideGates(""); got != "" {
		t.Errorf("after %s was re-pointed at a gates bin dir under an unchanged $PATH, PathOutsideGates(\"\") still answered %q — a cross-call cache went stale and handed a child another persona's shim dir (ADR 0077 D2, ranger-base-c33j6 for what that cost)", alias, got)
	}
	if got := ForeignGatesElements(""); len(got) != 1 || got[0] != alias {
		t.Errorf("ForeignGatesElements(\"\") = %v, want [%s] — the other half of the same walk reads the same re-point", got, alias)
	}
}

// The bound. gatesPathCache's keys are $PATH elements, so a posse process
// sees a handful — but this package's own tests plant thousands of temp
// directories on PATH over one binary, and an unbounded map of os.FileInfo is
// memory the suite was just taught not to spend (ranger-base-vqcsv).
func TestGatesPathResolveCacheStaysBounded(t *testing.T) {
	// Under gatesPathMu, which is where gatesPathResolve READS the cap: this
	// test is serial, but a product goroutine left running by an earlier test
	// is not, and an unlocked write here would be a race for -race to find.
	setCap := func(n int) int {
		gatesPathMu.Lock()
		defer gatesPathMu.Unlock()
		was := gatesPathCacheMax
		gatesPathCacheMax = n
		return was
	}
	old := setCap(8)
	t.Cleanup(func() { setCap(old) })
	capWas := 8

	dir := t.TempDir()
	for i := 0; i < 4*capWas; i++ {
		d := filepath.Join(dir, "e"+strconv.Itoa(i), "bin")
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		if got := gatesPathResolve(d); got != d {
			t.Fatalf("gatesPathResolve(%q) = %q — a plain directory resolves to itself", d, got)
		}
		gatesPathMu.RLock()
		n := len(gatesPathCache)
		gatesPathMu.RUnlock()
		if n > capWas {
			t.Fatalf("gatesPathCache holds %d entries after %d distinct elements, cap is %d", n, i+1, capWas)
		}
	}
}
