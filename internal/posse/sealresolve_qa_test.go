//go:build !posse_arm2 && !posse_arm3

// ARM 1, because the backstop's SUBJECT is an arm-1 test. An untagged file is
// built into all three arms (internal/treepins/armtags_qa_test.go), and
// walldenyfileleaf_qa_test.go carries this same tag — so untagged, the
// re-exec below selected no test at all in arms 2 and 3 and the floor fired
// correctly in both (MEASURED 2026-12-28: `logged 1 os calls`, `testing:
// warning: no tests to run`, a red `make test` at 70.19s). The counter arms
// would run in any arm; they need to run once, and the file's subject decides
// where it lives.

package posse

// QA pins for ranger-base-sspjk — the render path resolved its own fixed
// lists inside nested loops, once per iteration, for the life of the package.
//
// Claim: a loop that asks absResolve of a list it already resolved asks a
// pathMemo instead, so the QUESTIONS stay as many as the loop needs and the
// FILESYSTEM READS fall to one per distinct path.
//
// MEASURED 2026-12-28, this box (linux 7.2.15, 16 cores, 27.2 GiB,
// go1.27.3-X:nodwarf5). internal/posse's arm 1 was run whole with its testlog
// streamed into a counting awk rather than onto disk (the 2.95 GB file
// ranger-base-vqcsv found is what made the naive census unaffordable):
// 70,579,600 logged os calls, 69,682,242 of them `stat`, 547,977 `getenv`,
// 349,368 `open`. A CPU profile of the same arm put 45.8% of its samples
// inside filepath.EvalSymlinks, and named four loops as 30.8% of the arm
// between them — bwrapCarvePins 17.7%, renameSeal 8.0%, bwrapPinned 3.8%,
// bwrapGrantMounts 1.3% — every one of them re-resolving a grant set, a
// mount list or a writable set that does not change while it runs.
//
// WHY A COUNTER AND NOT A WALL CLOCK OR A SYSCALL COUNT. The property is
// "this loop reads the filesystem once per distinct path", and on this box a
// test cannot see a syscall (no testlog of its own, no ptrace from a caged
// seat) and must not grade a duration (the load guard's own readings move by
// 3x under a sibling suite). pathMemo counts its own two halves, which is the
// property stated directly.
//
// TWO BOUNDS PER ARM, because one is not discriminating. An upper bound on
// `resolves` alone passes for a loop that stopped asking the memo at all — a
// call site handed nil, or put back to absResolve — because such a loop
// reports zero resolves, which reads as the cheapest answer there is. The
// lower bound on `asks` is what refuses that, and the two together say: the
// questions are still asked, and they are answered from the map.
//
// The ANSWER is pinned beside the count in each arm. A memo that resolved
// once and answered wrongly would satisfy both bounds.
//
// WHAT THE TWO LOOP ARMS READ, MEASURED 2026-12-28 on their own fixtures:
// renameSeal over 12 denies and 10 grants asks 804 times and resolves 14, of
// 28 distinct paths the fixture can name at all; bwrapCarvePins over 12
// mounts asks 3,000 times and resolves 17, which is every path that render
// names and not one more. Before the memo both numbers were the ask count.

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// srAncestors is every ancestor of p up to and including root — a SUPERSET of
// what renameSeal's walk asks about, derived from the fixture rather than
// counted by hand, so a bound built on it cannot go stale when the fixture
// moves.
func srAncestors(root, p string) []string {
	var out []string
	for cur := filepath.Clean(p); strings.HasPrefix(cur, root); cur = filepath.Dir(cur) {
		out = append(out, cur)
		if filepath.Dir(cur) == cur {
			break
		}
	}
	return out
}

func TestQAPathMemoResolvesEachDistinctPathOnce(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	a := filepath.Join(root, "a")
	b := filepath.Join(root, "b")

	m := newPathMemo()
	first := m.resolve(a)
	for i := 0; i < 20; i++ {
		if got := m.resolve(a); got != first {
			t.Fatalf("ask %d answered %q, first answer was %q — a memo that changes its mind is worse than none", i, got, first)
		}
	}
	m.resolve(b)
	if m.resolves != 2 {
		t.Errorf("two distinct paths over 22 asks reached the filesystem %d times, want 2", m.resolves)
	}
	if m.asks != 22 {
		t.Errorf("the memo counted %d asks, want 22 — `asks` is what the lower bounds below are read off", m.asks)
	}
	if first != absResolve(a) {
		t.Errorf("the memo answered %q where absResolve answers %q", first, absResolve(a))
	}
}

// A nil *pathMemo is the documented value for a call site with nothing to
// memoise, and it must be absResolve and nothing else: every helper below
// keeps a nil-taking wrapper so the twenty-odd callers outside a loop did not
// have to declare a scope, and a nil that quietly answered from somewhere
// would make those callers' behaviour turn on a parameter nobody passed.
func TestQANilPathMemoResolvesEveryTimeAndAgrees(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	p := filepath.Join(root, "a")
	var m *pathMemo
	if got, want := m.resolve(p), absResolve(p); got != want {
		t.Errorf("a nil memo answered %q, absResolve answers %q", got, want)
	}
	// Nothing was recorded, which is the point: there is no map to go stale
	// and no counter to read.
	if m != nil {
		t.Errorf("a nil memo materialised itself: %+v", m)
	}
}

// srSealFixture is W grants and D denies sharing one deep directory — the
// shape renameSeal is expensive on, and the shape every seat render has:
// denied paths under a granted tree all walk the same ancestors.
func srSealFixture(t *testing.T) (denied, writable []string, root string) {
	t.Helper()
	root = t.TempDir()
	for i := 0; i < 8; i++ {
		writable = append(writable, filepath.Join(root, "g", string(rune('a'+i))))
	}
	writable = append(writable, filepath.Join(root, "g"), root)
	deep := filepath.Join(root, "g", "a", "b", "c", "d")
	for i := 0; i < 12; i++ {
		denied = append(denied, filepath.Join(deep, "deny"+string(rune('a'+i))))
	}
	return denied, writable, root
}

func TestQARenameSealResolvesEachPathOnceNotPerQuestion(t *testing.T) {
	t.Parallel()
	denied, writable, root := srSealFixture(t)

	m := newPathMemo()
	got := renameSealWith(m, denied, writable)
	if want := renameSeal(denied, writable); !reflect.DeepEqual(got, want) {
		t.Fatalf("renameSealWith answered\n %v\nand renameSeal answers\n %v — the memo changed the seal", got, want)
	}
	if len(got) == 0 {
		t.Fatalf("the fixture sealed nothing, so neither bound below measures renameSeal's walk: denied=%v writable=%v", denied, writable)
	}

	// The upper bound: the grants, plus every ancestor of every denied path
	// inside the fixture root. Both halves come off the fixture.
	seen := map[string]bool{}
	for _, d := range denied {
		for _, a := range srAncestors(root, d) {
			seen[a] = true
		}
	}
	bound := len(writable) + len(seen)
	t.Logf("renameSeal over %d denies and %d grants: %d asks, %d resolves, bound %d", len(denied), len(writable), m.asks, m.resolves, bound)
	if m.resolves > bound {
		t.Errorf("one renameSeal over %d denies and %d grants read the filesystem %d times; at most %d distinct paths are reachable from this fixture, so something is resolving per QUESTION again",
			len(denied), len(writable), m.resolves, bound)
	}
	// The lower bound. MEASURED on this fixture, 2026-12-28: 804 asks
	// against 14 resolves, with 28 distinct paths reachable at all. The
	// floor is one ask per denied path, which is what a loop
	// that still walks and still asks the memo cannot go under; a loop
	// handed nil, or put back to absResolve, reports zero.
	if m.asks < len(denied) {
		t.Errorf("one renameSeal over %d denies asked the memo %d times — a walk that asks less than once per deny is not going through the memo at all", len(denied), m.asks)
	}
	if m.resolves >= m.asks {
		t.Errorf("%d asks and %d resolves: the map answered nothing, so the memo is a counter with no cache", m.asks, m.resolves)
	}
}

// The other two loops of the four, in one arm each. They are smaller than
// bwrapCarvePins and renameSeal — 3.8% and 1.3% of arm 1 against 17.7% and
// 8.0% — and they are pinned for the reason the big two are: the memo reads
// like a cache preference and deletes like one. MEASURED 2026-12-28, the
// mutation that removed it from bwrapPinnedWith SURVIVED every other arm in
// this file.
func TestQAWallPinnedAndGrantMountsResolveEachPathOnce(t *testing.T) {
	t.Parallel()
	grants := []string{"/g", "/g/a/b"}
	dsts := []string{"/g/a/b/c", "/g/a/b/d"}

	m := newPathMemo()
	loose, ok := bwrapPinnedWith(m, "/g/a/b/c/deep/source", grants, dsts)
	if wantLoose, wantOK := bwrapPinned("/g/a/b/c/deep/source", grants, dsts); loose != wantLoose || ok != wantOK {
		t.Fatalf("bwrapPinnedWith answered (%q, %v) and bwrapPinned answers (%q, %v) — the memo changed the verdict", loose, ok, wantLoose, wantOK)
	}
	t.Logf("bwrapPinned over %d grants and %d mount dsts: %d asks, %d resolves", len(grants), len(dsts), m.asks, m.resolves)
	if m.asks == 0 {
		t.Errorf("bwrapPinnedWith asked the memo nothing, so it is resolving directly again")
	}
	if m.resolves >= m.asks {
		t.Errorf("%d asks and %d resolves: the map answered nothing", m.asks, m.resolves)
	}

	g := newPathMemo()
	got := bwrapGrantMountsWith(g, grants)
	if want := bwrapGrantMounts(grants); !reflect.DeepEqual(got, want) {
		t.Fatalf("bwrapGrantMountsWith answered\n %v\nand bwrapGrantMounts answers\n %v — the memo changed the mounts", got, want)
	}
	t.Logf("bwrapGrantMounts over %d grants: %d asks, %d resolves", len(grants), g.asks, g.resolves)
	if g.asks == 0 {
		t.Errorf("bwrapGrantMountsWith asked the memo nothing, so it is resolving directly again")
	}
	if g.resolves >= g.asks {
		t.Errorf("%d asks and %d resolves: the map answered nothing", g.asks, g.resolves)
	}
}

func TestQAWallCarvePinsResolvesEachPathOnceNotPerQuestion(t *testing.T) {
	t.Parallel()
	// Synthetic paths, as wallcarvepins_qa_test.go's own table uses: the
	// question is the resolver's arithmetic and not any real tree.
	grants := []string{"/g"}
	var tail []string
	for i := 0; i < 12; i++ {
		d := "/g/a/b/c/deny" + string(rune('a'+i))
		tail = append(tail, "--ro-bind", d, d)
	}

	m := newPathMemo()
	got := bwrapCarvePinsWith(m, nil, tail, grants)
	if want := bwrapCarvePins(nil, tail, grants); !reflect.DeepEqual(got, want) {
		t.Fatalf("bwrapCarvePinsWith answered\n %v\nand bwrapCarvePins answers\n %v — the memo changed the pins", got, want)
	}
	if len(got) == 0 {
		t.Fatalf("the fixture pinned nothing, so neither bound below measures the loop: tail=%v grants=%v", tail, grants)
	}

	// Every path this call can name: the grant, and every component of every
	// mount source and destination.
	seen := map[string]bool{}
	seen[grants[0]] = true
	for _, mt := range bwrapMounts(tail) {
		for _, p := range []string{mt.Src, mt.Dst} {
			if p == "" {
				continue
			}
			for _, c := range bwrapPathComponents(p) {
				seen[c] = true
			}
		}
	}
	t.Logf("bwrapCarvePins over %d mounts: %d asks, %d resolves, bound %d", len(tail)/3, m.asks, m.resolves, len(seen))
	if m.resolves > len(seen) {
		t.Errorf("one bwrapCarvePins over %d mounts read the filesystem %d times; this render names %d distinct paths, so a list is being resolved per question again",
			len(tail)/3, m.resolves, len(seen))
	}
	if m.asks < len(tail)/3 {
		t.Errorf("one bwrapCarvePins over %d mounts asked the memo %d times — a loop that asks less than once per mount is not going through the memo at all", len(tail)/3, m.asks)
	}
	if m.resolves >= m.asks {
		t.Errorf("%d asks and %d resolves: the map answered nothing, so the memo is a counter with no cache", m.asks, m.resolves)
	}
}

// ─── the production call sites ───────────────────────────────────────────────

// The arms above read a memo the TEST made and handed to a `*With` variant.
// What supplies the memo in production is one line per wrapper —
// `xWith(newPathMemo(), …)` — and no arm above can see it: the answer is the
// only thing those arms read off the production wrapper, and the memo is
// REQUIRED not to change the answer, so a wrapper handed nil answers
// identically and every bound above is read off the test's own memo anyway.
// MEASURED 2026-12-28 (ranger-base-dda5z): reverting bwrapPinned,
// bwrapGrantMounts, bwrapCarvePins or bwrapIsMountDstMemo to resolve without
// a memo left all six arms above green, and the backstop below — 776,092 os
// calls against a 2,000,000 ceiling — reached none of them either, the worst
// getting to 1,018,486.
//
// These arms call the PRODUCTION wrapper and read pathCensus, which the
// production path increments: `asks` in pathMemo.resolve, `reads` in
// absResolve. That makes both reverts visible and by different halves — a
// nil memo resolves every ask, so reads rises to meet asks; a call site put
// back to a bare absResolve stops asking at all, so asks falls while reads
// climbs past the paths the fixture can name. Each arm asserts both, and
// pins the answer beside them.

// The census is the instrument every arm below reads, so it is pinned
// first: delete the counter in absResolve and `reads` reads zero, which is
// the cheapest answer there is and would pass every upper bound beneath it
// — the same shape as the `resolves`-alone hole the arms above are two-sided
// for.
func TestQAPathCensusCountsEveryResolveUnderItsRootAndNothingElse(t *testing.T) {
	t.Parallel()
	root := t.TempDir()
	p := filepath.Join(root, "a")
	outside := filepath.Join(t.TempDir(), "b")

	var nilMemo *pathMemo
	stop := pathCensusStart(root)
	for i := 0; i < 5; i++ {
		nilMemo.resolve(p) // 5 asks, and 5 reads: a nil memo resolves each time
	}
	absResolve(p)       // a sixth read, asked of nobody's memo
	absResolve(outside) // under another root, so neither counter moves
	nilMemo.resolve(outside)
	asks, reads := stop()

	if asks != 5 || reads != 6 {
		t.Errorf("the census read %d asks and %d reads over 5 memo questions, 2 bare resolves and 2 paths outside its root; want 5 and 6 — the instrument the arms below read is not counting what they think it counts", asks, reads)
	}

	// And a census over another root counts none of this one's paths, which
	// is what lets the arms below run in parallel beside every other test in
	// the arm: each registers a root nothing else names, and a sibling's
	// reads are filtered out rather than added in.
	stop2 := pathCensusStart(filepath.Dir(outside))
	absResolve(p)
	nilMemo.resolve(p)
	if a, r := stop2(); a != 0 || r != 0 {
		t.Errorf("a census over another root counted (%d, %d) for two resolves under this one's — the prefix scope is not holding", a, r)
	}
}

// srCensusBound is how many DISTINCT paths under root are among ps: the
// paths one call can reach the filesystem for, derived from the fixture so
// the bound cannot go stale when the fixture moves. Filtered by the same
// prefix the census filters by, since the census counts nothing above the
// root and the components above it are a fixed handful (`/` and, for a temp
// root, its own ancestors).
func srCensusBound(root string, ps ...string) int {
	seen := map[string]bool{}
	for _, p := range ps {
		if strings.HasPrefix(p, root) {
			seen[p] = true
		}
	}
	return len(seen)
}

// srCensusGrade is the two bounds every arm below shares.
func srCensusGrade(t *testing.T, what string, asks, reads int64, floor, bound int) {
	t.Helper()
	t.Logf("%s: %d asks, %d reads, floor %d, bound %d", what, asks, reads, floor, bound)
	if asks < int64(floor) {
		t.Errorf("one %s asked the memo %d times, want at least %d — a call site that resolves without asking is one that has no memo", what, asks, floor)
	}
	if reads > int64(bound) {
		t.Errorf("one %s read the filesystem %d times; this fixture names %d distinct paths, so something is resolving per QUESTION again", what, reads, bound)
	}
	if reads >= asks {
		t.Errorf("%s: %d asks and %d reads — the map answered nothing, so this call site is resolving without a memo", what, asks, reads)
	}
}

func TestQAWallPinnedProductionCallSuppliesTheMemo(t *testing.T) {
	t.Parallel()
	// A root nothing else in this package names: the census is scoped by
	// prefix, and a root a sibling test could also name would count that
	// test's reads into this arm's.
	root := "/g-dda5z-pinned"
	grants := []string{root, root + "/a/b"}
	dsts := []string{root + "/a/b/c", root + "/a/b/d"}
	src := root + "/a/b/c/deep/source"

	stop := pathCensusStart(root)
	loose, ok := bwrapPinned(src, grants, dsts)
	asks, reads := stop()

	if wantLoose, wantOK := bwrapPinnedWith(newPathMemo(), src, grants, dsts); loose != wantLoose || ok != wantOK {
		t.Fatalf("bwrapPinned answered (%q, %v) and bwrapPinnedWith answers (%q, %v)", loose, ok, wantLoose, wantOK)
	}
	// What this call can resolve: each grant (the containment arm resolves
	// the grant side), each mount destination and each component of the
	// source (the mount-dst arm resolves both sides).
	ps := append(append([]string{}, grants...), dsts...)
	ps = append(ps, bwrapPathComponents(src)...)
	srCensusGrade(t, "bwrapPinned", asks, reads, len(grants), srCensusBound(root, ps...))
}

func TestQAWallGrantMountsProductionCallSuppliesTheMemo(t *testing.T) {
	t.Parallel()
	root := "/g-dda5z-grantmounts"
	grants := []string{root, root + "/a/b"}

	stop := pathCensusStart(root)
	got := bwrapGrantMounts(grants)
	asks, reads := stop()

	if want := bwrapGrantMountsWith(newPathMemo(), grants); !reflect.DeepEqual(got, want) {
		t.Fatalf("bwrapGrantMounts answered\n %v\nand bwrapGrantMountsWith answers\n %v", got, want)
	}
	ps := append([]string{}, grants...)
	for _, g := range grants {
		ps = append(ps, bwrapPathComponents(g)...)
	}
	srCensusGrade(t, "bwrapGrantMounts", asks, reads, len(grants), srCensusBound(root, ps...))
}

// This arm covers two of the four call sites at once: bwrapCarvePins' own
// line, and bwrapIsMountDstMemo, which only this loop calls in anger. The
// mount-dst revert ("absResolve(d) == absResolve(c)", verbatim the defect
// ranger-base-sspjk names) shows up in the upper bound rather than the lower
// one: it resolves both sides per destination per component, which is the
// 30-entry mount list asking c's own resolution thirty times.
func TestQAWallCarvePinsProductionCallSuppliesTheMemo(t *testing.T) {
	t.Parallel()
	root := "/g-dda5z-carve"
	grants := []string{root}
	var tail []string
	for i := 0; i < 12; i++ {
		d := root + "/a/b/c/deny" + string(rune('a'+i))
		tail = append(tail, "--ro-bind", d, d)
	}

	stop := pathCensusStart(root)
	got := bwrapCarvePins(nil, tail, grants)
	asks, reads := stop()

	if want := bwrapCarvePinsWith(newPathMemo(), nil, tail, grants); !reflect.DeepEqual(got, want) {
		t.Fatalf("bwrapCarvePins answered\n %v\nand bwrapCarvePinsWith answers\n %v", got, want)
	}
	if len(got) == 0 {
		t.Fatalf("the fixture pinned nothing, so neither bound measures the loop: tail=%v grants=%v", tail, grants)
	}
	ps := append([]string{}, grants...)
	for _, mt := range bwrapMounts(tail) {
		for _, p := range []string{mt.Src, mt.Dst} {
			if p == "" {
				continue
			}
			ps = append(ps, bwrapPathComponents(p)...)
		}
	}
	srCensusGrade(t, "bwrapCarvePins", asks, reads, len(tail)/3, srCensusBound(root, ps...))
}

// ─── ADR 0100's two refusal arms ─────────────────────────────────────────────

// The two call sites of this shape the dda5z fix did not reach
// (ranger-base-2yjcn, from ranger-base-32i6s). `grep -rn 'newPathMemo()'
// --include='*.go' internal cmd | grep -v _test.go` names SIX production
// call sites. The five arms above reach four of them — bwrapPinned,
// bwrapGrantMounts, bwrapCarvePins and renameSeal, the carve arm covering
// bwrapIsMountDstMemo as a fifth revert inside its own loop. The remainder
// are ADR 0100's two refusal arms, bwrapRefuseUnpinnedSource and
// bwrapRefuseUnpinnedDst (bwrap.go), each `pm := newPathMemo()` hoisted
// outside a loop that then calls bwrapPinnedWith once per mount — which is
// bwrapCarvePins' shape exactly.
//
// MEASURED 2026-12-29, this box, both sites reverted to `var pm *pathMemo`
// — the one-word revert dda5z used for its own: every Wall / Pinned /
// Unpinned / Loose pin in the package GREEN, 37 of 37, singly and together,
// the whole of arm 1 GREEN, and the testlog backstop below reading 784,322
// os calls SHIPPED against 784,322 MUTANT — not one call of movement. So
// dda5z's residual ("a production call site no arm calls directly is still
// covered only by the backstop's 2.6x margin") overstates what these two
// had, which was nothing.
//
// WHAT THE MEMO IS WORTH HERE, over the 30 mounts both fixtures below
// render: 1,050 asks / 31 reads shipped against 1,050 / 1,050 nil, at each
// site. 33.9x the EvalSymlinks walks per render — a larger ratio than any
// site the dda5z close did pin (bwrapPinned's arm is 9 asks / 5 reads).
// Both sites are on BwrapArgs' own path, so every walled seat render runs
// both, and landedcheck.go runs them again for a venue's additions.
//
// NO `*With` COMPARISON, which every arm above carries and these two
// cannot: there is no bwrapRefuseUnpinnedSourceWith to answer beside, the
// memo being made inside the function rather than taken as an argument. The
// answer is graded directly instead — a refusal means the loop returned on
// one mount, so the CONTROL below fatals on it rather than reading bounds
// over a single iteration.
//
// NEITHER ARM IS PARALLEL, and that is the fixture and not the census: both
// need a HOME outside every blanket temp grant, because these two refusals
// stand down where bwrapWallRoot() is empty (bwrap.go) — under this
// package's own TestMain the home is below /tmp, both stand down, and a
// parallel arm would read green over a call that returned on its first
// line. srRefusalFixture fatals rather than measuring that.

// srRefusalFixture is a HOME the two refusals do not stand down for, a
// census root under it that nothing else in the package names, and the two
// 30-mount argvs below.
//
// BOTH ARGVS ARE SHAPED TO MAKE THE LOOP RUN, which is the part worth not
// re-deriving (MEASURED 2026-12-29). The obvious fixture — a source deep
// inside a grant with no mount over it — refuses on the FIRST mount (71
// asks, 31 reads) and measures one iteration rather than thirty. In-place
// binds pass the source arm because a path is always a mount destination of
// the mount it is the destination of, so that arm only ever asks about
// their ancestors; the destination arm skips an in-place bind outright
// (`m.Src == m.Dst` → continue), so it needs mounts whose source differs,
// over destinations that are pinned for that same reason.
func srRefusalFixture(t *testing.T) (root string, grants, inPlace, over []string) {
	t.Helper()
	home := wallUngrantedDir(t)
	t.Setenv("HOME", home)
	if bwrapWallRoot() == "" {
		t.Fatalf("CONTROL: the wall root is empty with HOME=%s, so both refusals stand down on their first line and neither arm below measures a loop", home)
	}
	root = filepath.Join(home, "g-2yjcn-refusals")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	grants = []string{root}
	for i := 0; i < 30; i++ {
		p := filepath.Join(root, "m"+strconv.Itoa(i))
		inPlace = append(inPlace, "--ro-bind", p, p)
		over = append(over, "--ro-bind", "/g-2yjcn-outside/src"+strconv.Itoa(i), p)
	}
	return root, grants, inPlace, over
}

// srRefusalPaths is the ps list both arms grade against: every grant, and
// every component of both sides of every mount — the paths one pass of
// either loop can reach the filesystem for, derived from the argv so it
// cannot go stale when the fixture moves. Same construction as the
// bwrapCarvePins arm's, which is the same loop body.
func srRefusalPaths(grants, argv []string) []string {
	ps := append([]string{}, grants...)
	for _, mt := range bwrapMounts(argv) {
		for _, p := range []string{mt.Src, mt.Dst} {
			if p == "" {
				continue
			}
			ps = append(ps, bwrapPathComponents(p)...)
		}
	}
	return ps
}

func TestQAWallRefuseUnpinnedSourceProductionCallSuppliesTheMemo(t *testing.T) {
	root, grants, inPlace, _ := srRefusalFixture(t)

	stop := pathCensusStart(root)
	err := bwrapRefuseUnpinnedSource(inPlace, grants)
	asks, reads := stop()

	if err != nil {
		t.Fatalf("CONTROL: the fixture is refused (%v), so the loop short-circuited on one mount and neither bound measures the other twenty-nine", err)
	}
	srCensusGrade(t, "bwrapRefuseUnpinnedSource", asks, reads,
		len(inPlace)/3, srCensusBound(root, srRefusalPaths(grants, inPlace)...))
}

func TestQAWallRefuseUnpinnedDstProductionCallSuppliesTheMemo(t *testing.T) {
	root, grants, _, over := srRefusalFixture(t)

	stop := pathCensusStart(root)
	err := bwrapRefuseUnpinnedDst(over, grants)
	asks, reads := stop()

	if err != nil {
		t.Fatalf("CONTROL: the fixture is refused (%v), so the loop short-circuited on one mount and neither bound measures the other twenty-nine", err)
	}
	srCensusGrade(t, "bwrapRefuseUnpinnedDst", asks, reads,
		len(over)/3, srCensusBound(root, srRefusalPaths(grants, over)...))
}

// renameSeal's production line is the one of the five the backstop DOES
// reach, because the test it re-execs happens to exercise this path
// (ranger-base-dda5z measured the revert caught there and nowhere else). It
// gets the same arm anyway: the backstop catches it at 2.6x margin and a
// package-level ceiling is not a statement about this call site.
func TestQARenameSealProductionCallSuppliesTheMemo(t *testing.T) {
	t.Parallel()
	denied, writable, root := srSealFixture(t)

	stop := pathCensusStart(root)
	got := renameSeal(denied, writable)
	asks, reads := stop()

	if want := renameSealWith(newPathMemo(), denied, writable); !reflect.DeepEqual(got, want) {
		t.Fatalf("renameSeal answered\n %v\nand renameSealWith answers\n %v", got, want)
	}
	if len(got) == 0 {
		t.Fatalf("the fixture sealed nothing, so neither bound measures the walk: denied=%v writable=%v", denied, writable)
	}
	ps := append([]string{}, writable...)
	for _, d := range denied {
		ps = append(ps, srAncestors(root, d)...)
	}
	srCensusGrade(t, "renameSeal", asks, reads, len(denied), srCensusBound(root, ps...))
}

// ─── the package-level backstop ──────────────────────────────────────────────

// srTestlogSubject is the test that dominated the 2.95 GB testlog: 6,838,184
// of arm 1's 70,579,600 logged os calls came from this one test before the
// memo, 907,768 after it (MEASURED 2026-12-28, the same box).
const srTestlogSubject = "TestQAWallDenyFileLeafRefusesAPlantedLinkAtEveryPlantableProducer"

// srTestlogCeiling is that 907,768 with headroom, and the headroom is what
// decides what this pin is FOR. It is not a budget to tune: the pre-memo
// figure is 7.5x it and every arm below is a regression of the same class
// coming back, so a reading between the two is a real regression wearing a
// number nobody has measured. A landing that moves this test's own work —
// another producer row, another runtime — moves the reading too; raise the
// ceiling WITH the new measurement beside it and not ahead of one.
const srTestlogCeiling = 2_000_000

// srTestlogChild marks the re-exec, so the child can refuse to be this test
// however its -run filter is spelled.
const srTestlogChild = "POSSE_QA_SSPJK_TESTLOG_CHILD"

// srTestlogEnv is this process's environment with the fake-substrate markers
// shed. THIS BINARY IS ALSO A FAKE bd: TestMain (herdr_test.go) sets
// RHQ_FAKE_HERDR process-wide, and every arm there is keyed on an environment
// variable a child inherits — so an unfiltered re-exec answers `fake bd:
// unhandled -test.run …` and exits 1 rather than running any test at all
// (MEASURED 2026-12-28 on the first draft of this pin, which is the same trap
// landedchecklive_test.go documents). Shed for the CHILD rather than with
// t.Setenv, which is process-wide and would make this arm ineligible for
// t.Parallel; the child's own TestMain sets the markers back for its own
// children.
func srTestlogEnv() []string {
	shed := map[string]bool{"RHQ_FAKE_HERDR": true, "RHQ_FAKE_GATED_BD_STORE": true, "RHQ_FAKE_POSSE": true}
	var out []string
	for _, kv := range os.Environ() {
		if k, _, ok := strings.Cut(kv, "="); ok && shed[k] {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// A testlog is one line per file operation, written by the testing package so
// cmd/go can decide whether a cached result is still valid — and it is the
// only thing on this box that can count a test's filesystem reads. This arm
// asks for one directly: it re-execs THIS test binary over one named test
// with -test.testlogfile, and counts the lines.
//
// WHY IT EXISTS BESIDE THE COUNTER ARMS. Those pin four named loops. This one
// pins the PACKAGE's filesystem traffic, which is the property
// ranger-base-sspjk is actually about — a quadratic resolver written
// tomorrow, in a function nobody has thought to seam, is caught here and
// nowhere else. The four loops were found by reading a profile, which is not
// a thing a suite does.
//
// NO `go test -c` AND NO BUILD. os.Executable() in a test IS the arm's test
// binary, so the child costs one run of one test and no compile — which is
// what makes this affordable inside arm 1 rather than inside a door that pays
// for a 39 MB link. It also makes the pin independent of `-count=1`: cmd/go
// passes no testlogfile under that flag (ranger-base-vqcsv, which is why the
// suite stopped writing these at all), and this arm passes its own.
//
// MEASURED 2026-12-28: 5.4s and 61.2 MB for the child, against 9.5s and 497.9
// MB before the memo. The bytes land in t.TempDir() and go with it.
//
// THE FLOOR IS AS LOAD-BEARING AS THE CEILING. A child that ran no test, or
// one whose name stopped matching after a rename, writes a one-line testlog
// and would otherwise read as the best result this pin can print.
func TestQAWallRenderTestlogStaysUnderItsMeasuredSize(t *testing.T) {
	// Eligible, and that is what the env filter below bought: shedding the
	// markers for the CHILD rather than with t.Setenv keeps this arm out of
	// the serial map (cmd/testparallel, which reds on it otherwise).
	t.Parallel()
	if os.Getenv(srTestlogChild) != "" {
		t.Skip("the re-exec runs one named test and never this one")
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v — this arm has no binary to re-exec", err)
	}
	log := filepath.Join(t.TempDir(), "testlog.txt")
	cmd := exec.Command(exe, "-test.run", "^"+srTestlogSubject+"$", "-test.testlogfile", log, "-test.timeout", "10m")
	cmd.Env = append(srTestlogEnv(), srTestlogChild+"=1")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("the re-exec of %s failed: %v\n%s", srTestlogSubject, err, out)
	}
	if !bytes.Contains(out, []byte("PASS")) && !bytes.Contains(out, []byte("ok")) {
		t.Fatalf("the re-exec printed no verdict, so it may have selected no test at all:\n%s", out)
	}
	b, err := os.ReadFile(log)
	if err != nil {
		t.Fatalf("reading the testlog: %v", err)
	}
	lines := bytes.Count(b, []byte("\n"))
	t.Logf("%s logged %d os calls in %d bytes (ceiling %d)", srTestlogSubject, lines, len(b), srTestlogCeiling)
	if lines < 1000 {
		t.Fatalf("%s logged %d os calls, which is too few to be the test this pin names — a rename, a subject that moved to another build arm (this file's own tag), a -run that selected nothing, or a testing package that stopped writing the log:\n%s",
			srTestlogSubject, lines, out)
	}
	if lines > srTestlogCeiling {
		t.Errorf("%s logged %d os calls, over the measured ceiling of %d. Something is resolving a fixed list per question again: run it under a CPU profile and read `go tool pprof -peek 'filepath\\.EvalSymlinks$'` — every member of this class so far has been a loop that re-resolved a grant set, a mount list or a writable set it had already resolved (ranger-base-sspjk)",
			srTestlogSubject, lines, srTestlogCeiling)
	}
}
