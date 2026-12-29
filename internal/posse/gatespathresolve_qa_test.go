package posse

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"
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

	// THE TEMP ROOT IS RESOLVED FIRST, and that is a venue fix and not
	// tidiness (ranger-base-5aqfk, from ranger-base-xvmxg's triage). The
	// guard below says a plain directory resolves to itself, which is only
	// true where no ANCESTOR of it is a link: on darwin `t.TempDir()` sits
	// under `/var/folders/…` and `/var` is a link to `/private/var`, so
	// gatesPathResolve answered the `/private` spelling and the guard read
	// it as a stale cache. MEASURED 2026-12-29, macos-latest, all three
	// arms (this test is untagged). Resolving the root keeps the guard
	// asserting what it means — the resolution is the identity for a plain
	// directory — on every platform, instead of asserting a property of the
	// box's temp root.
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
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

// The re-point one hop IN, which is the half the element's own Lstat cannot
// see (ranger-base-9txiu). Validating a cached entry by Lstatting the ELEMENT
// covers every ancestor DIRECTORY of it — the kernel resolves those during
// the path walk — but not the element's own TARGET chain: for p -> q -> r,
// re-pointing q leaves Lstat(p) byte-identical, because p's own link inode,
// mtime, size and mode never moved. The cache then answers r's resolution
// while EvalSymlinks answers s's. Same for any hop past the first, which is
// why the record is per-hop and not per-element.
//
// The guard in the middle is what makes this pin a pin: it asserts that the
// element's own stamp really is unchanged across the re-point, so a future
// reader cannot mistake this for the ancestor case the element's Lstat
// already caught.
func TestGatesPathResolveSeesAHopPastTheElementRepointed(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain", "bin")
	gatesBin := filepath.Join(dir, "state", "gates", "alpha", "bin")
	for _, d := range []string{plain, gatesBin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// p -> q -> r. Neither link spells anything the literal half of
	// gatesSplitPath catches, so the answer rests entirely on the resolution.
	q := filepath.Join(dir, "mid")
	p := filepath.Join(dir, "tools")
	if err := os.Symlink(plain, q); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(q, p); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", p)

	if got := PathOutsideGates(""); got != p {
		t.Fatalf("PathOutsideGates(\"\") = %q, want %q — a two-hop alias to a plain bin dir is handed on", got, p)
	}

	before, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	// Same PATH string, same element, same FIRST link: only the middle hop moves.
	if err := os.Remove(q); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(gatesBin, q); err != nil {
		t.Fatal(err)
	}
	after, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	if !gatesPathSameStat(before, after) {
		t.Fatalf("os.Lstat(%q) moved when only %q was re-pointed — the element's own stamp was supposed to be blind to this, so this pin is no longer measuring the hop past it", p, q)
	}

	if got := PathOutsideGates(""); got != "" {
		t.Errorf("after the MIDDLE link of %s -> %s -> ... was re-pointed at a gates bin dir under an unchanged $PATH, PathOutsideGates(\"\") still answered %q — the cached resolution is validated by the element alone and went stale one hop in (ADR 0077 D2, ranger-base-c33j6 for what a stale answer cost)", p, q, got)
	}
	if got := ForeignGatesElements(""); len(got) != 1 || got[0] != p {
		t.Errorf("ForeignGatesElements(\"\") = %v, want [%s] — the other half of the same walk reads the same re-point", got, p)
	}
}

// A RELATIVE hop. gatesPathHops records the path that names each link, and a
// relative target only names one when it is joined against its own link's
// directory — the same thing the kernel and EvalSymlinks do. Recording the
// raw target instead leaves every hop after the first naming a path relative
// to the PROCESS cwd, where its Lstat either errors (and the entry is never
// reused, which only costs walks) or hits an unrelated file of that name and
// validates a chain that has moved. Both are invisible to the absolute-path
// pin above, because every link there is absolute.
func TestGatesPathResolveSeesARepointedRelativeHop(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "plain", "bin")
	gatesBin := filepath.Join(dir, "state", "gates", "alpha", "bin")
	for _, d := range []string{plain, gatesBin} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	q := filepath.Join(dir, "mid")
	p := filepath.Join(dir, "tools")
	if err := os.Symlink(filepath.Join("plain", "bin"), q); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("mid", p); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", p)

	if got := PathOutsideGates(""); got != p {
		t.Fatalf("PathOutsideGates(\"\") = %q, want %q — a relative two-hop alias to a plain bin dir is handed on", got, p)
	}
	if err := os.Remove(q); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("state", "gates", "alpha", "bin"), q); err != nil {
		t.Fatal(err)
	}
	if got := PathOutsideGates(""); got != "" {
		t.Errorf("after the relative middle link %s was re-pointed at a gates bin dir under an unchanged $PATH, PathOutsideGates(\"\") still answered %q — a relative hop was recorded under a name that does not resolve back to it", q, got)
	}
}

// The bound. gatesPathHops follows links to find what to stamp, so a symlink
// CYCLE is a loop in product code on the path that forks every bounded child
// — and a cycle is three syscalls to plant. gatesPathHopMax ends it.
//
// Two assertions, because a bound can be lost two ways. That the call RETURNS
// at all, which is the bound removed outright and reads here as this test's
// own timeout rather than as a diff; and that the recorded chain is no longer
// than the bound, which is the bound LOOSENED — a walk that still terminates
// while recording a million hops per cycled element and re-Lstatting every
// one of them on each later call. The second is the mutant this pin was
// checked against (2026-12-28), because the first cannot be run on a shared
// box without spending its memory to watch it.
//
// The answer is the element's own name, because EvalSymlinks reports ELOOP
// and resolveLinks keeps the original. That makes the element non-gates by
// resolution, so the literal half of gatesSplitPath is what judges it — which
// is the pre-existing behaviour and not something the hop walk changed.
func TestGatesPathResolveTerminatesOnASymlinkCycle(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "tools")
	q := filepath.Join(dir, "mid")
	if err := os.Symlink(q, p); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(p, q); err != nil {
		t.Fatal(err)
	}

	done := make(chan string, 1)
	go func() { done <- gatesPathResolve(p) }()
	select {
	case got := <-done:
		if got != p {
			t.Errorf("gatesPathResolve(%q) = %q over a p -> q -> p cycle, want the element's own name — EvalSymlinks reports ELOOP and resolveLinks keeps the original", p, got)
		}
	case <-time.After(30 * time.Second):
		t.Fatalf("gatesPathResolve(%q) did not return within 30s over a p -> q -> p cycle — the hop walk has no bound, and it runs once per bounded child posse forks", p)
	}

	// 64 is a LITERAL and not gatesPathHopMax+1, which is the first way this
	// assertion was written and the reason mutant 4 escaped it: comparing a
	// bound to the constant that sets it moves the yardstick with the mutant,
	// so a bound loosened to 1<<20 recorded 1<<20+1 hops and passed. It is
	// loose on purpose — above Linux's own ELOOP limit of 40, which is what
	// the bound is set from, and orders below any loosening worth catching.
	// A bound deliberately raised past 64 reds here, which is the pin asking
	// to be re-read rather than a false alarm.
	gatesPathMu.RLock()
	entry, cached := gatesPathCache[p]
	hops := len(entry.hops)
	gatesPathMu.RUnlock()
	// Cached AT ALL is the first half, and it is asserted because this is the
	// one chain gatesPathResolve declines to cache for a NEIGHBOURING reason:
	// a walk that stopped on an unreadable hop is not cached
	// (ranger-base-1tpq9), and reaching gatesPathHopMax is deliberately not
	// that case — every hop of a cycle WAS read. Without this, an entry that
	// stopped being written reads back as the zero value, whose hop count is
	// 0 and passes the bound below.
	if !cached {
		t.Fatalf("gatesPathResolve(%q) over a p -> q -> p cycle cached nothing — reaching gatesPathHopMax is not an unreadable hop, and the next assertion cannot see a bound that was never recorded", p)
	}
	if hops > 64 {
		t.Errorf("a p -> q -> p cycle recorded %d hops — every one of those is an os.Lstat on every later call for this element, and no chain past Linux's ELOOP limit of 40 resolves at all", hops)
	}

	// And again, now that the entry is cached: the validator re-Lstats the
	// recorded hops and must not re-enter the walk looking for more of them.
	done2 := make(chan string, 1)
	go func() { done2 <- gatesPathResolve(p) }()
	select {
	case <-done2:
	case <-time.After(30 * time.Second):
		t.Fatalf("the second gatesPathResolve(%q) over a cycle did not return within 30s — validation of a recorded chain is looping", p)
	}
}

// A chain that STOPPED, which is the one place the answer can change without
// any recorded hop moving (ranger-base-1tpq9, residual (2) of the comment
// ranger-base-9txiu left behind). For p -> q with q absent, gatesPathHops
// reads p, reads its target, cannot Lstat it, and records [p] and nothing
// more. Every stamp that entry holds is then blind to the one event that
// moves the answer: q coming into existence. Lstat(p) stays byte-identical —
// p's own link inode, mtime, size and mode never move when q is created —
// so the entry validates TRUE forever and keeps answering `p` while
// resolveLinks answers q's resolution.
//
// It is the same rule gatesPathResolve already applies one screen up, for an
// element that is not there at all: "the thing that would make the answer
// change is the element coming into existence", so do not cache. The fix is
// that rule extended from the element to any hop the walk could not read.
//
// THE MUTANTS, 2026-12-28. Caching the stopped walk anyway — the behaviour
// before this — reds here; reporting gatesPathHopMax as a stopped walk too
// reds the cycle pin above, which is why that pin now asserts the entry was
// cached at all. One mutant ESCAPED and is left escaped: the arm that stops
// because os.Readlink failed, as against the arm that stops because the
// target could not be Lstatted, which is what this plants. The Readlink arm
// needs a path that Lstat reported as a symlink and Readlink then refused —
// a TOCTOU window between the two syscalls, and nothing else. A denied parent
// directory does not reach it (gatesPathResolve's own Lstat of the element
// fails first, which is the already-uncached branch), so there is no
// deterministic plant for it without a seam in product code. Its whole cost
// if it is ever wrong is a cache entry taken inside that window.
//
// WHY A DANGLING HOP IS WORTH A PIN. Low impact today — the operator-home
// elements this resolves are never re-pointed — but a dangling PATH element
// is the ordinary state of a tool dir between an uninstall and the next
// install, and a seat that resolves one before the install and forks a child
// after it gets a PATH judged on the pre-install world with nothing in the
// counters, the suite or the answer to say so.
func TestGatesPathResolveDoesNotCacheAChainThatStoppedOnADanglingHop(t *testing.T) {
	dir := t.TempDir()
	gatesBin := filepath.Join(dir, "state", "gates", "alpha", "bin")
	if err := os.MkdirAll(gatesBin, 0o755); err != nil {
		t.Fatal(err)
	}
	q := filepath.Join(dir, "mid")
	p := filepath.Join(dir, "tools")
	// p -> q, and q is not there. p itself is, so gatesPathResolve takes the
	// Lstat, walks, and reaches the cache-fill — which is what distinguishes
	// this from the absent-element branch that was already uncached.
	if err := os.Symlink(q, p); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", p)

	before, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	if got := PathOutsideGates(""); got != p {
		t.Fatalf("PathOutsideGates(%q) = %q, want %q — a dangling element does not resolve, so resolveLinks keeps its own name and the literal half judges it", p, got, p)
	}

	// The hop the walk stopped at, now a link to a gates bin dir. Nothing
	// about p changes.
	if err := os.Symlink(gatesBin, q); err != nil {
		t.Fatal(err)
	}
	after, err := os.Lstat(p)
	if err != nil {
		t.Fatal(err)
	}
	if !gatesPathSameStat(before, after) {
		t.Fatalf("os.Lstat(%q) moved when only the dangling hop %q was created — this pin exists because it does NOT, so it is no longer measuring that", p, q)
	}

	if got := PathOutsideGates(""); got != "" {
		t.Errorf("after the dangling hop %s came into existence as a link to a gates bin dir under an unchanged $PATH, PathOutsideGates(\"\") still answered %q — the stopped walk recorded only %s, whose stamp is blind to this, and the entry was cached anyway", q, got, p)
	}
	if got := ForeignGatesElements(""); len(got) != 1 || got[0] != p {
		t.Errorf("ForeignGatesElements(\"\") = %v, want [%s] — the other half of the same walk reads the same creation", got, p)
	}
}

// A relative hop target containing "..", on a link whose own directory path
// traverses a symlink — the one shape the relative pin above cannot reach,
// because every target there is a plain descent with no climb in it
// (ranger-base-9m7e2, from ranger-base-dko75). gatesPathHops used to join the
// target against filepath.Dir(cur), and filepath.Join CLEANS, so ".." was
// collapsed LEXICALLY while the kernel and filepath.EvalSymlinks resolve the
// link's directory FIRST and only then apply it. The two name different
// files, so the recorded hop stamped a file the chain never went through.
//
//	base/slink      -> base/u/real
//	base/u/real/mid -> ../other/bin   (the chain: base/u/other/bin)
//	PATH element p  =  base/slink/mid
//	recorded hop 1  =  base/other/bin (lexical; an unrelated directory)
//
// This arm is the STALE ANSWER half, which needs the lexically joined path to
// EXIST: the walk reads it, the entry is cached, and a re-point of the hop the
// chain really goes through moves nothing that entry recorded — so validation
// answers TRUE and isGatesPath reads false over a gates bin dir (ADR 0077 D2).
// That is ranger-base-9txiu's own defect for a ".." target. The arm below is
// the same mis-join when the lexical path does not exist.
func TestGatesPathResolveSeesARepointedRelativeDotDotHop(t *testing.T) {
	// Resolved, because these two pins compare gatesPathResolve's answer —
	// which is resolveLinks, so already EvalSymlinks'd — against paths built
	// from the temp root. On darwin that root is under /var, which is itself
	// a link to private/var, so an unresolved base makes the fixture's own
	// Fatalf fire on the macos legs and nowhere else.
	base, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	gatesBin := filepath.Join(base, "u", "state", "gates", "alpha", "bin")
	for _, d := range []string{
		filepath.Join(base, "u", "real"),
		filepath.Join(base, "u", "other", "bin"), // what the chain reaches
		filepath.Join(base, "other", "bin"),      // what the lexical join named
		gatesBin,
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Symlink(filepath.Join(base, "u", "real"), filepath.Join(base, "slink")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "other", "bin"), filepath.Join(base, "u", "real", "mid")); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(base, "slink", "mid")
	hop := filepath.Join(base, "u", "other", "bin")

	if got := gatesPathResolve(p); got != hop {
		t.Fatalf("gatesPathResolve(%q) = %q, want %q — fixture is not this shape", p, got, hop)
	}
	gatesPathMu.RLock()
	e := gatesPathCache[p]
	gatesPathMu.RUnlock()
	if len(e.hops) < 2 {
		t.Fatalf("the walk recorded %d hops — it stopped, so this is the other arm's shape", len(e.hops))
	}

	// Re-point the hop the chain REALLY goes through. Under the lexical join
	// nothing the entry recorded moved.
	if err := os.RemoveAll(hop); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(gatesBin, hop); err != nil {
		t.Fatal(err)
	}
	if got := resolveLinks(p); got != gatesBin {
		t.Fatalf("resolveLinks(%q) = %q, want %q — the fixture did not move the chain", p, got, gatesBin)
	}
	if got := gatesPathResolve(p); got != gatesBin {
		t.Errorf("after the hop %s was re-pointed at a gates bin dir, gatesPathResolve(%q) still answered %q, want %q — the recorded hop names a lexically joined path that never moved, so the entry validated TRUE over a chain that has moved (ADR 0077 D2; ranger-base-9txiu's own defect, for a \"..\" target)", hop, p, got, gatesBin)
	}
}

// The same mis-join when the lexically joined path does not EXIST, which is
// the ORDINARY case — `../lib/node_modules/.bin` under a `latest` symlink is
// the npm/mise install shape, and there is no sibling of the symlinked
// directory for the lexical climb to land on. gatesPathHops reported `unread`,
// gatesPathResolve declined to cache (ranger-base-1tpq9's branch, correctly),
// and a fully resolvable element was re-walked once per call — once per
// bounded child posse forks, which is the cost ranger-base-aji0d removed.
//
// Counted and not timed, for the reason the pin at the head of this file
// gives. The slack is 4: the walk is entered once to fill the entry, and a
// cached entry re-Lstats its hops instead of walking.
func TestGatesPathResolveCachesAnElementWithARelativeDotDotHop(t *testing.T) {
	base, err := filepath.EvalSymlinks(t.TempDir()) // resolved — see the pin above
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range []string{
		filepath.Join(base, "u", "real"),
		filepath.Join(base, "u", "other", "bin"),
	} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// base/other/bin is deliberately absent: the lexical join named it.
	if err := os.Symlink(filepath.Join(base, "u", "real"), filepath.Join(base, "slink")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join("..", "other", "bin"), filepath.Join(base, "u", "real", "mid")); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(base, "slink", "mid")
	want := filepath.Join(base, "u", "other", "bin")

	if got := gatesPathResolve(p); got != want {
		t.Fatalf("gatesPathResolve(%q) = %q, want %q", p, got, want)
	}
	const n = 50
	walked0 := gatesPathWalked.Load()
	for i := 0; i < n; i++ {
		if got := gatesPathResolve(p); got != want {
			t.Fatalf("call %d = %q, want %q", i, got, want)
		}
	}
	if walked := gatesPathWalked.Load() - walked0; walked > 4 {
		t.Errorf("%d symlink walks over %d calls of an unchanged element that resolves fine (want 0, slack 4) — the hop walk recorded a lexically joined path that does not exist, reported unread, and the entry is never cached", walked, n)
	}
}
