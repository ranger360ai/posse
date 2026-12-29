package treepins

// QA pins for ranger-base-qp1hm — internal/posse's suite is three binaries,
// and this is what keeps the partition total.
//
// Claim: every test in internal/posse runs in at least one arm, the arms are
// the three the Makefile runs, and arm 1 is the DEFAULT build.
//
// The split is a build tag per test-bearing file:
//
//	//go:build !posse_arm2 && !posse_arm3   arm 1, the default build
//	//go:build posse_arm2                   arm 2
//	//go:build posse_arm3                   arm 3
//	(no build line)                         shared — compiled into all three
//
// And one axis that is NOT the partition: a constraint naming no arm tag
// splits the package by BUILD MODE — a flag on the command line, not a tag
// — and a file behind one is in every arm, in the mode that builds it.
// `race` is the whole of it today (armModeAxis). Reading such a file as an
// unknown ARM would be two wrong answers at once: arm 1 would call it a
// file nothing runs, and arm 6 would call the partition drifted, because
// the toolchain does build it and this census would not put it anywhere.
//
// WHY IT NEEDS A PIN AT ALL, and why every arm here is about SILENCE. A
// build tag removes a file from a build; there is no diagnostic for a test
// that stopped being compiled. Four ways this rots, and none of them is
// visible in a green run:
//
//  1. a new test file lands with a tag nobody runs — `posse_arm4`, or
//     `posse_arm2 && posse_arm3`, which is satisfiable by no arm — and its
//     tests are in the tree, gofmt-clean, vetted by nothing and run by
//     nothing. Arm 1 below.
//  2. the Makefile stops running an arm (a target renamed, a recipe edited)
//     and a third of the package goes quiet while `make test` still exits 0.
//     Arm 2.
//  3. arm 1 stops being the default — somebody gives it a positive tag for
//     symmetry — and then a bare `go test ./internal/posse`, which is what
//     78% of measured suite entries actually were (ranger-base-uvzjk's
//     census), runs NO tests and says `ok`. Arm 3.
//  4. a pin named by a Makefile `-run` door drifts out of the arm its door
//     runs, so its filter selects nothing — and a `go test -run` that matches
//     no test exits 0. The door stays green over a pin that no longer runs in
//     it. Arm 4, and it is the one that would have been found last.
//
//     "OUT OF THE ARM ITS DOOR RUNS" was "into arm 2 or 3" until
//     ranger-base-na4rm, when the first two doors to pass `-tags` landed —
//     fifteen one-package censuses were admitted to the tree-wide class at
//     once and seven of them are compiled out of arm 1, so the alternative
//     was moving seven test files between arms to suit their doors. The rot
//     is the same shape and now has two directions: a pin leaving arm 1
//     under an untagged door, and a pin leaving `posse_arm2` under the door
//     that asks for it. Each door's arm is one field in the door table
//     (twdDoors.arm, treewidedoor_qa_test.go), which arm 1 of that file
//     holds to the recipe's own `-tags`.
//
// Arm 5 is this file's own: the classifier has to be able to say no, over a
// planted file of each wrong shape, or the four arms above are a spelling
// exercise.
//
// Arm 6 is TestQAEverySuiteArmTypeChecks, at the foot of this file: the
// partition can be total by TAGS and broken by SYMBOLS, so each arm is also
// vetted for real. `go vet` over a package that matched nothing exits 0
// too, so each arm also asks the toolchain WHICH FILES it built and checks
// that set against what this census puts there — the only way to catch a
// constraint armBuildLine cannot see at all (a platform filename suffix, a
// legacy `// +build` line, a tag like `ignore`), any of which takes a file
// out of every arm while its build line still reads "shared".
//
// Arm 8 is armPlatformAxis held to ci.yml's matrix. The file-set half reads
// the toolchain on the HOST, so once a platform filename suffix became
// something this tree deliberately does — three `_linux_test.go` files
// landed on 2026-11-14 — that half reported all three as missing on darwin
// and reddened three of the matrix's six jobs (ranger-base-0a1jk finding 1,
// fixed under ranger-base-a9gbq). Representing the suffix is the fix, and arm
// 8 is what keeps the representation from being a silencer: a platform the
// matrix stops running is a platform whose files run nowhere. See
// armPlatformAxis.
//
// Arm 7 is the fifth way this rots, found once the first four were held
// (ranger-base-f8zw2). Arm 6 lives in the repo ROOT package, which only arm
// 1's `./...` line builds — so the arms a mistagged file actually reds, 2
// and 3, could not run the pin that explains it. `make test-arm2` and `make
// test-arm3` carry a `-run` door onto it, and arm 7 pins those two lines.
//
// MUTATION-CHECKED. Retagging one file `posse_arm4` reds arm 1 alone;
// dropping the `-tags posse_arm3` line from `make test`'s recipe reds arm 2
// alone, and so does a `test-arm2` recipe whose timeout stops matching
// `test`'s; moving `TestTreeIsGofmtClean` into arm 2 reds arm 4 alone.
// Giving `test-arm1` a `-tags` of its own reds arm 3 AND arm 2 — arm 2
// because the recipe then no longer matches `test`'s, which is a second true
// thing about the same edit rather than a leak between the two.
//
// MUTATION-CHECKED for the mode axis too (ranger-base-0dt50): misspelling
// internal/posse/fakecallcost_test.go's constraint as `!raced` reds arm 1
// ("no arm `make test` runs builds this file") and all three of arm 6's
// file-set halves ("built into arm N and this census does not put it
// there") — the same pair of readings the unlisted spelling `!race`
// produced before the axis was named, and worth having: `!raced` names a
// tag nobody passes, so it is SATISFIED, the toolchain builds the file into
// every arm, and only the census disagrees. Listing a mode is therefore not
// a way to silence either arm; it is a way to answer them.

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// The three arm expressions, in the exact spelling a file must carry. Arm 1
// is written as the negation of the other two so that it IS the default
// build; the map is keyed by expression because that is what the files hold
// and what a typo changes.
var armExpr = map[string]int{
	"!posse_arm2 && !posse_arm3": 1,
	"posse_arm2":                 2,
	"posse_arm3":                 3,
}

// armModeAxis names the build constraints that split internal/posse by
// BUILD MODE rather than by arm, mapped to whether the mode THIS census
// runs in — the default one, no extra flags — compiles the file. A file
// behind one of these is in every arm; what decides whether it is built is
// a flag, so the arm partition has nothing to say about it.
//
// `race` is the whole axis: fakecallcost_test.go and its `_race_test.go`
// sibling declare one constant at two values, because a fixture budget
// bounding work done in forked fake-herdr calls is a different number of
// calls under `-race` (ranger-base-0dt50). Both files are in all three
// arms; exactly one is built in any given run.
//
// Nothing here weakens arm 1's refusal: an expression that is neither an
// arm nor a listed mode is still a file nothing runs. Adding a mode means
// adding BOTH of its spellings here, and the value is the answer for the
// census's own build — so `race` is false, and a pin that lived behind it
// would correctly read as one no untagged `go test` door can select.
var armModeAxis = map[string]bool{
	"!race": true,
	"race":  false,
}

// armPlatformAxis names the GOOS a test file's FILENAME may constrain it to,
// mapped to the ci.yml runner that builds it. It is a THIRD axis that is not
// the arm partition, and it is the only one of the three the build line
// cannot express at all: Go reads the constraint off the NAME, so
// armBuildLine reads "" and every arm above correctly calls the file shared.
// What the file-set half must not then do is call the toolchain a liar for
// declining to build `x_linux_test.go` on darwin.
//
// REPRESENTABLE, and that is the decision this axis is (ranger-base-a9gbq,
// out of ranger-base-0a1jk's finding 1). A deliberately platform-constrained
// test file is legal and sometimes necessary: internal/posse has three, each
// naming a symbol only wallwatch_linux.go declares, and the land gate's
// `GOOS=darwin go vet ./...` (step 5) reds on a test file that does not
// compile there even though nothing would run it. The suffix is a
// DECLARATION, like a build tag, and this census does not second-guess a
// declaration. What it owes its reader is that the file runs in SOME job,
// which is the whole of ranger-base-6m7rd's worry — and that is what this
// axis answers rather than silences.
//
// So the axis holds exactly the GOOSes ci.yml runs, and every other platform
// or architecture suffix is left unrepresented ON PURPOSE. Such a file reads
// as shared, the toolchain builds it in no job of the matrix, and the
// file-set half reds for all three arms with the message that names the
// cause — `x_windows_test.go`, `x_plan9_test.go` and `x_amd64_test.go` each
// get exactly the reading 6m7rd built, because each is a file whose tests run
// nowhere. (An ARCH suffix is unrepresentable rather than merely unlisted:
// the matrix's two runners are amd64 and arm64, so `x_amd64_test.go` runs on
// one of them and not the other, and "which jobs build it" stops being a
// property of the axis. Nothing in the tree has one.)
//
// MEASURED 2026-11-14, this box, at 3d4703e7: `go list` over internal/posse
// names 371 test files natively and 368 under `GOOS=darwin GOARCH=amd64`,
// the three being the `_linux_test.go` files above — which is the whole of
// finding 1, since `want` was computed from the build line alone and so held
// all 371 on either platform.
//
// TestQAArmPlatformAxisIsThePlatformsCIRuns holds this map to that matrix, so
// adding or dropping a runner there is a red here and not a drift: a matrix
// that stopped running macos-latest would make a `_darwin_test.go` file a
// file nothing runs, and the axis would be claiming otherwise.
var armPlatformAxis = map[string]string{
	"linux":  "ubuntu",
	"darwin": "macos",
}

// armFileGOOS is the GOOS a test file's NAME constrains it to, and "" when
// its name constrains nothing this census represents. Only the axis
// spellings count — Go's suffix rule reaches every GOOS and GOARCH its
// toolchain knows, and a suffix outside the axis is deliberately not read
// here (armPlatformAxis).
func armFileGOOS(name string) string {
	stem := strings.TrimSuffix(name, "_test.go")
	for goos := range armPlatformAxis {
		if strings.HasSuffix(stem, "_"+goos) {
			return goos
		}
	}
	return ""
}

// armPlaces answers where a file goes: whether it belongs to arm a at all,
// and whether the build this census measures compiles it there. The two are
// separate questions, and the two axes that are not the arm partition are
// the only things that answer them differently — an arm's own files are
// built whenever their arm is.
//
// It takes the armFile and not the build line because the platform axis is
// a fact about the NAME. That is the one input the build line does not carry
// and the one finding 1 was computed without.
func armPlaces(f armFile, a int) (in, built bool) {
	in, built = armPlacesBuild(f.build, a)
	// The platform axis answers only the second question: a name-constrained
	// file belongs to its arm on every platform and is BUILT only where the
	// toolchain builds it, for the same reason the mode axis's unbuilt half
	// is not built.
	if goos := armFileGOOS(f.name); goos != "" && goos != runtime.GOOS {
		built = false
	}
	return in, built
}

func armPlacesBuild(build string, a int) (in, built bool) {
	if build == "" {
		return true, true
	}
	if b, ok := armModeAxis[build]; ok {
		return true, b
	}
	return armExpr[build] == a, true
}

const armPkgDir = "internal/posse"

// armBuildLine returns the //go:build constraint of a Go source file, or ""
// when it has none. Only a line above the package clause counts: a
// `//go:build` further down is a comment, which is exactly the mistake worth
// catching rather than honouring.
func armBuildLine(src string) string {
	for _, line := range strings.Split(src, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "package ") {
			return ""
		}
		if s, ok := strings.CutPrefix(t, "//go:build "); ok {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

var armTestFunc = regexp.MustCompile(`(?m)^func (Test[A-Za-z0-9_]*)\(`)

// armFile is one test file of the subject package.
type armFile struct {
	name  string
	build string   // "" for shared
	tests []string // top-level Test funcs, TestMain excluded
}

func armFiles(t *testing.T) []armFile {
	t.Helper()
	ents, err := os.ReadDir(armPkgDir)
	if err != nil {
		t.Fatalf("read %s: %v", armPkgDir, err)
	}
	var out []armFile
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(armPkgDir, e.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", e.Name(), err)
		}
		src := string(b)
		f := armFile{name: e.Name(), build: armBuildLine(src)}
		for _, m := range armTestFunc.FindAllStringSubmatch(src, -1) {
			if m[1] != "TestMain" {
				f.tests = append(f.tests, m[1])
			}
		}
		out = append(out, f)
	}
	if len(out) < 100 {
		t.Fatalf("%s: %d test files — the census read the wrong directory", armPkgDir, len(out))
	}
	return out
}

// classify sorts the files and returns the per-arm test counts. Unknown
// carries the files whose build line is neither empty, nor one of the three
// arms, nor one of the build modes that cut across them.
func armClassify(files []armFile) (perArm map[int]int, shared int, unknown []armFile) {
	perArm = map[int]int{1: 0, 2: 0, 3: 0}
	for _, f := range files {
		if len(f.tests) == 0 && f.build == "" {
			continue // a helper-only file, which is the shape helpers should have
		}
		if built, ok := armModeAxis[f.build]; ok {
			// Every arm, but only in one mode. The mode this census does
			// not build is the mode `make test` does not run either, so a
			// file behind it that CARRIES TESTS is rot class 1 wearing a
			// legal tag — reported, not counted. Carrying no tests is the
			// shape that mode belongs in (a constant, a helper), and is
			// what fakecallcost_race_test.go is.
			if !built {
				if len(f.tests) > 0 {
					unknown = append(unknown, f)
				}
				continue
			}
			shared += len(f.tests)
			for a := range perArm {
				perArm[a] += len(f.tests)
			}
			continue
		}
		if f.build == "" {
			shared += len(f.tests)
			for a := range perArm {
				perArm[a] += len(f.tests)
			}
			continue
		}
		a, ok := armExpr[f.build]
		if !ok {
			unknown = append(unknown, f)
			continue
		}
		perArm[a] += len(f.tests)
	}
	return perArm, shared, unknown
}

// ARM 1 — every test-bearing file is either shared or in a named arm, and
// every arm has tests. A tag outside the three is a file nothing runs.
func TestQAEveryPosseTestFileIsSharedOrInANamedArm(t *testing.T) {
	t.Parallel()
	files := armFiles(t)
	perArm, shared, unknown := armClassify(files)
	for _, f := range unknown {
		t.Errorf("%s/%s: build tag %q — no arm `make test` runs builds this file, so nothing runs its tests",
			armPkgDir, f.name, f.build)
	}
	for a := 1; a <= 3; a++ {
		if perArm[a] == 0 {
			t.Errorf("arm %d holds no tests at all", a)
		}
	}
	if shared == 0 {
		t.Error("no shared (untagged) test file — TestMain's file must be one")
	}
	t.Logf("arm1=%d arm2=%d arm3=%d tests (of which %d shared, run in each)",
		perArm[1], perArm[2], perArm[3], shared)
}

// makefileText is the Makefile, read from the repo root this package's
// tests already run in.
func makefileText(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile("Makefile")
	if err != nil {
		t.Fatalf("read Makefile: %v", err)
	}
	return string(b)
}

// armTarget returns a Makefile target's prerequisites, as TOKENS through
// mkPrereqs (ranger-base-hna69) rather than the line's bytes, and its recipe
// lines through makeRecipe. Membership against the result belongs to mkRuns,
// not strings.Contains against a joined string: that shape stops at neither
// a `#` nor a superstring, and is the class ranger-base-exv9h found this
// call site still doing.
func armTarget(t *testing.T, mk, name string) (deps []string, recipe []string) {
	t.Helper()
	_, deps = mkPrereqs(t, mk, name)
	return deps, makeRecipe(mk, name)
}

// ARM 2 — every arm the files declare is a line of `make test`, and every
// per-arm target repeats one of those lines verbatim.
//
// `test` keeps its own recipe rather than becoming an aggregate of the three
// per-arm targets, because six other pins read this target's literal
// prerequisite line and its literal recipe. The price is four duplicated
// lines and this is what keeps them honest: a `make test-arm2` that drifts
// from what `make test` runs would mean CI and a seat testing two different
// things under one name.
func TestQAMakefileRunsEverySuiteArm(t *testing.T) {
	t.Parallel()
	mk := makefileText(t)
	testDeps, testRecipe := armTarget(t, mk, "test")
	joined := strings.Join(testRecipe, "\n")

	// arm 1 is `./...` — the whole tree in the default build — and the two
	// tagged arms name the one package that has arms.
	//
	// The `-count=1` is part of the spelling because it is load-bearing here
	// and not a cache preference: without it cmd/go stores and re-reads
	// internal/posse's 2.95 GB testlog, and the `go test` driver held
	// 8,900 MB of anonymous heap against 58 MB with it (ranger-base-vqcsv,
	// MEASURED 2026-12-28/29). suitecount_qa_test.go holds the flag on every
	// queued line in this file by derivation; this literal holds it on the
	// one line six other pins read by its bytes.
	if !strings.Contains(joined, "test -timeout 25m -count=1 ./...") {
		t.Errorf("`make test`'s recipe no longer runs the default build over ./...:\n%s", joined)
	}
	for a := 2; a <= 3; a++ {
		tag := armTagFor(a)
		if !strings.Contains(joined, "-tags "+tag+" ./internal/posse") {
			t.Errorf("`make test` does not run `go test -tags %s ./internal/posse` — arm %d is in the tree and run by nothing:\n%s", tag, a, joined)
		}
	}

	// each per-arm target is a subset of what `make test` runs, and arm 1
	// carries the same gates, so CI's arm 1 job is not a lighter gate than a
	// seat's.
	for a := 1; a <= 3; a++ {
		deps, recipe := armTarget(t, mk, armTargetName(a))
		for _, line := range recipe {
			if !strings.Contains(joined, line) {
				t.Errorf("%s runs %q and `make test` does not — CI and a seat would be testing different things",
					armTargetName(a), line)
			}
		}
		if a != 1 {
			continue
		}
		for _, gate := range deps {
			if !mkRuns(testDeps, gate) {
				t.Errorf("`test-arm1:` names the gate %s and `test:` does not — the two lines have drifted", gate)
			}
		}
		for _, gate := range testDeps {
			if !mkRuns(deps, gate) {
				t.Errorf("`test:` names the gate %s and `test-arm1:` does not — CI's arm 1 job runs test-arm1 and would skip it", gate)
			}
		}
	}

	// and `make vet` has to see each arm, because `go vet ./...` is arm 1 only
	_, vet := armTarget(t, mk, "vet")
	vetJoined := strings.Join(vet, "\n")
	for a := 2; a <= 3; a++ {
		if !strings.Contains(vetJoined, "vet -tags "+armTagFor(a)+" ./internal/posse") {
			t.Errorf("`make vet` does not vet arm %d — two thirds of the test tree would go unvetted:\n%s", a, vetJoined)
		}
	}
}

func armTargetName(a int) string { return "test-arm" + string(rune('0'+a)) }
func armTagFor(a int) string     { return "posse_arm" + string(rune('0'+a)) }

// ARM 3 — arm 1 is the DEFAULT build. Its expression must be the negation of
// every other arm's tag, so that a bare `go test ./internal/posse` runs an
// arm rather than reporting `ok` over nothing.
func TestQAArmOneIsTheDefaultBuild(t *testing.T) {
	t.Parallel()
	var one string
	for expr, a := range armExpr {
		if a == 1 {
			one = expr
		}
	}
	for a := 2; a <= 3; a++ {
		tag := armTagFor(a)
		if !strings.Contains(one, "!"+tag) {
			t.Errorf("arm 1's expression %q does not exclude %s: with a positive tag on arm 1, "+
				"a bare `go test ./internal/posse` runs no tests and still says ok", one, tag)
		}
	}
	if strings.Contains(strings.ReplaceAll(one, "!posse_arm", ""), "posse_arm") {
		t.Errorf("arm 1's expression %q carries a positive tag", one)
	}
	// and the operational half: arm 1's own target runs `go test` with no
	// -tags at all. An arm 1 that had to be asked for by name would leave the
	// bare `go test ./internal/posse` a seat actually types running nothing.
	mk := makefileText(t)
	_, recipe := armTarget(t, mk, "test-arm1")
	m := strings.Join(recipe, "\n")
	if strings.Contains(m, "-tags ") {
		t.Errorf("test-arm1's recipe passes -tags — arm 1 is not the default build:\n%s", m)
	}
	if !strings.Contains(m, "./...") {
		t.Errorf("test-arm1 does not run `./...` — the other packages lose their run:\n%s", m)
	}
}

// armDoorVars are the Makefile variables holding the `-run` door filters,
// each with the internal/posse build arm its door asks for — 1 for a door
// that passes no `-tags`, which is what every door did until
// ranger-base-na4rm.
//
// DERIVED, not hand-kept (ranger-base-na4rm). It was a list of names typed
// here, and it went a door short for as long as QA_EXECWRITE_PINS existed:
// ranger-base-6cznr found it by renaming that door's pin, which is the exact
// drift this arm exists to catch, on the one door it could not see. The door
// table one file over already holds the variable, the target, the package and
// now the arm, and arm 1 of treewidedoor_qa_test.go holds each recipe to that
// same `arm` number — so a door added there arrives here with its arm
// attached and cannot be forgotten into the default one. A tool door is
// skipped because it names no test at all (its pin is appended by name
// below), and a door into internal/treepins because that package is one
// binary with no arm tags.
var armDoorVars = func() []twdDoor {
	var out []twdDoor
	for _, d := range twdDoors {
		if d.pkg == armPkgDir && !d.tool {
			out = append(out, d)
		}
	}
	return out
}()

// ARM 4 — every pin a Makefile door names is reachable in the arm ITS DOOR
// asks for. This is the silent one: `go test -run` over a name that is not in
// the build exits 0, so a pin that drifts out of its door's arm takes the
// door with it and both stay green.
//
// IT WAS "THE DEFAULT ARM" UNTIL ranger-base-na4rm, and for as long as every
// door ran the default build that was the same sentence. It is not any more:
// two doors carry `-tags`, because the fifteen one-package censuses
// ranger-base-m94g2 admitted to the tree-wide class include seven that are
// compiled out of arm 1, and the alternative to a tagged door was moving
// seven test files between arms to suit their doors. So the question each pin
// is asked is the arm its own door selects — and the complement is held one
// file over, where arm 1 of treewidedoor_qa_test.go reds a recipe whose
// `-tags` and whose `arm` disagree. Neither half is sufficient alone: this
// one would pass a tagged pin whose door quietly lost its tag, and that one
// would pass a door whose tag is right and whose pin has moved.
func TestQAEveryMakefileDoorPinIsReachableInItsDoorsArm(t *testing.T) {
	t.Parallel()
	mk := makefileText(t)
	files := armFiles(t)

	home := map[string]armFile{}
	for _, f := range files {
		for _, name := range f.tests {
			home[name] = f
		}
	}

	// Each pin carries the arm its own door asks for, so the check below is
	// per door rather than per name.
	type doorPin struct {
		name string
		door twdDoor
	}
	var pins []doorPin
	for _, d := range armDoorVars {
		m := regexp.MustCompile(`(?m)^` + d.variable + `\s*:?=\s*(.*)$`).FindStringSubmatch(mk)
		if m == nil {
			t.Errorf("Makefile has no %s — the door census reads a variable that is gone", d.variable)
			continue
		}
		for _, n := range strings.Split(strings.TrimSpace(m[1]), "|") {
			pins = append(pins, doorPin{strings.TrimSpace(n), d})
		}
	}
	// the two doors whose filter is written inline rather than in a variable;
	// both are bare `go test -run`, so both ask for arm 1.
	for _, n := range []string{"TestTreeIsGofmtClean", "TestLiveRuntimeContractWalk"} {
		pins = append(pins, doorPin{n, twdDoor{target: "an inline `-run` filter", arm: 1}})
	}
	sort.Slice(pins, func(i, j int) bool { return pins[i].name < pins[j].name })

	seen := 0
	for _, p := range pins {
		if p.name == "" {
			continue
		}
		f, ok := home[p.name]
		if !ok {
			continue // the pin lives in another package; not this arm's subject
		}
		seen++
		// A pin has to be in the arm its door selects AND built by the
		// default mode — a door passes no mode flag whatever its tag — or
		// the filter selects nothing and the door exits 0.
		// The whole armFile and not its build line: a door pin in a file
		// whose NAME constrains it to another platform is the same rot one
		// axis over — the door exits 0 there over a pin that platform never
		// compiled (armPlatformAxis).
		if in, built := armPlaces(f, p.door.arm); !in || !built {
			t.Errorf("door pin %s lives in %s (%q) and `make %s` runs arm %d on %s: the door's `-run` filter selects nothing there, "+
				"so it exits 0 over a pin it never ran", p.name, f.name, f.build, p.door.target, p.door.arm, runtime.GOOS)
		}
	}
	// A floor, because every check above is over names read off the
	// Makefile: a census that resolved none of them would be silent. Raised
	// with the class by ranger-base-na4rm, which took the door pins living
	// in this package from 34 to 49.
	if seen < 40 {
		t.Fatalf("only %d door pins resolved to a file in %s (49 on 2026-10-31) — the census is reading the wrong names", seen, armPkgDir)
	}
}

// ARM 5 — the classifier can say no. Every arm above asserts an ABSENCE over
// files it read off disk, so a reader that silently classified everything as
// shared would leave all four green over any partition at all.
func TestQAArmClassifierRefusesTheWrongShapes(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name string
		src  string
		want string // expected build line
	}{
		{"arm 2", "//go:build posse_arm2\n\npackage posse\n\nfunc TestX(t *testing.T) {}\n", "posse_arm2"},
		{"arm 1", "//go:build !posse_arm2 && !posse_arm3\n\npackage posse\n", "!posse_arm2 && !posse_arm3"},
		{"shared", "package posse\n\nfunc TestX(t *testing.T) {}\n", ""},
		{"a tag below the package clause is a comment", "package posse\n\n//go:build posse_arm2\n", ""},
		{"an unknown arm", "//go:build posse_arm4\n\npackage posse\n", "posse_arm4"},
		{"an unsatisfiable pair", "//go:build posse_arm2 && posse_arm3\n\npackage posse\n", "posse_arm2 && posse_arm3"},
		{"a build mode, not an arm", "//go:build !race\n\npackage posse\n", "!race"},
		{"the other half of that mode", "//go:build race\n\npackage posse\n", "race"},
	}
	for _, c := range cases {
		if got := armBuildLine(c.src); got != c.want {
			t.Errorf("%s: build line %q, want %q", c.name, got, c.want)
		}
	}
	// and the two shapes arm 1 must reject are rejected
	for _, bad := range []string{"posse_arm4", "posse_arm2 && posse_arm3"} {
		if _, ok := armExpr[bad]; ok {
			t.Errorf("%q reads as a known arm", bad)
		}
	}
	// a file with tests and an unknown tag lands in `unknown`, not silently in an arm
	_, _, unknown := armClassify([]armFile{{name: "x_test.go", build: "posse_arm4", tests: []string{"TestX"}}})
	if len(unknown) != 1 {
		t.Errorf("a file tagged posse_arm4 was not reported as unknown: %v", unknown)
	}

	// THE MODE AXIS says no the same way. A listed mode is every arm — and
	// only the half this census's own build compiles counts as running —
	// while a near-miss spelling is still a file nothing runs.
	for _, c := range []struct {
		build                string
		wantArm1, wantShared int
		wantUnknown          int
		wantIn, wantBuilt    bool
		what                 string
	}{
		{"!race", 1, 1, 0, true, true, "the mode this census builds is in every arm and counted"},
		{"race", 0, 0, 1, true, false, "a TEST behind the mode make test never builds is rot class 1 in a legal tag"},
		{"!raced", 0, 0, 1, false, true, "a near-miss mode tag is a file nothing runs"},
	} {
		perArm, shared, unknown := armClassify([]armFile{{name: "x_test.go", build: c.build, tests: []string{"TestX"}}})
		if perArm[1] != c.wantArm1 || shared != c.wantShared || len(unknown) != c.wantUnknown {
			t.Errorf("%q: arm1=%d shared=%d unknown=%d, want %d/%d/%d — %s",
				c.build, perArm[1], shared, len(unknown), c.wantArm1, c.wantShared, c.wantUnknown, c.what)
		}
		// and the placement the type-check arm reads off the same line —
		// arm 2, so that "every arm" is asserted somewhere other than the
		// default one.
		f := armFile{name: "x_test.go", build: c.build}
		if in, built := armPlaces(f, 2); in != c.wantIn || built != c.wantBuilt {
			t.Errorf("armPlaces(%q, 2) = in=%v built=%v, want in=%v built=%v", c.build, in, built, c.wantIn, c.wantBuilt)
		}
	}

	// THE PLATFORM AXIS says no the same way, and over the input the build
	// line does not carry: the file's NAME. Only an axis spelling is read,
	// so a suffix outside it leaves the file shared-and-built — which is
	// what makes the file-set half red it for all three arms rather than
	// quietly excusing it (armPlatformAxis).
	for _, c := range []struct {
		name     string
		wantGOOS string
		what     string
	}{
		{"wallwatchtty_linux_test.go", "linux", "the axis reads a GOOS the matrix runs"},
		{"x_darwin_test.go", "darwin", "both axis spellings, not just this host's"},
		{"x_windows_test.go", "", "a GOOS the matrix does not run is NOT represented"},
		{"x_amd64_test.go", "", "an architecture suffix is not represented"},
		{"x_linux_amd64_test.go", "", "GOOS_GOARCH is an arch constraint too"},
		{"wallwatchlive_test.go", "", "an ordinary name constrains nothing"},
		{"sublinux_test.go", "", "the suffix is a `_`-delimited component, not a substring"},
	} {
		if got := armFileGOOS(c.name); got != c.wantGOOS {
			t.Errorf("armFileGOOS(%q) = %q, want %q — %s", c.name, got, c.wantGOOS, c.what)
		}
		// A file this host does not build is still IN its arm: the axis
		// answers the second question only, so a `missing` on the other
		// platform is the toolchain agreeing, not a drift.
		in, built := armPlaces(armFile{name: c.name}, 1)
		wantBuilt := c.wantGOOS == "" || c.wantGOOS == runtime.GOOS
		if !in || built != wantBuilt {
			t.Errorf("armPlaces(%q, 1) = in=%v built=%v, want in=true built=%v (on %s)",
				c.name, in, built, wantBuilt, runtime.GOOS)
		}
	}
}

// ARM 8 — the platform axis IS the platforms ci.yml runs.
//
// armPlatformAxis is the one axis in this file whose correctness rests on a
// fact outside it: whether a `_<goos>_test.go` file runs in any job at all is
// a property of the MATRIX, not of this census. Hardcoding the pair and
// asserting nothing would make the axis a way to silence the file-set half —
// drop macos-latest from the matrix and every `_darwin_test.go` file in the
// tree goes quiet, with this census vouching for it.
//
// Both directions, because each is a different mistake: a runner with no axis
// entry is a platform whose own files would be reported as missing on it (the
// finding-1 shape, one platform over), and an axis entry with no runner is a
// suffix the axis excuses and no job builds.
//
// DOORED BY THE COMPLEMENT, and without being named (ADR 0098,
// ranger-base-3cpcg). This arm is NOT in the tree-wide class its siblings are
// in: it reads ONE tracked file by a relative literal and enumerates no
// directory, which is the treepins rule's own negative case
// (treewidedoor_qa_test.go), so no `-run` door could find it and under the
// door model this file was written against it would have had none. It needs
// no entry anyway — `make treepins-check` is this package MINUS
// $(QA_TREEPINS_EXCLUDED)'s priced table, this arm is in none of it, and that
// target is on `make tree-check`'s line. VERIFIED 2026-11-14 on b6baef66.
// No count of that table is stated here on purpose: it is the Makefile's, it
// moved from 12 rows to 11 under ranger-base-gyz7a while this bead's suite
// was running, and a number repeated in prose is a number that drifts
// (AGENTS.md says the same of the tree-wide pin count).
// It is the case 3cpcg's door was named for: "a pin written
// tomorrow is doored the moment it is written", and the pin that most needed
// a door was the one nothing could find.
//
// MUTATION-CHECKED 2026-11-14 at 1d03f9d1 on linux, three mutants, each red
// for its own reason and no other arm moved. Adding `"windows": "windows"` to
// the axis reds the second direction; deleting the `"darwin"` entry reds the
// first; renaming ci.yml's `os:` key reds the fatal. The middle one is the
// control that says why this arm is not redundant with the file-set half: with
// darwin dropped from the axis, TestQAEverySuiteArmTypeChecks stays GREEN on
// this box, because linux is still represented here — the half it silences is
// the one running in the job nobody is looking at.
func TestQAArmPlatformAxisIsThePlatformsCIRuns(t *testing.T) {
	t.Parallel()
	b, err := os.ReadFile(filepath.Join(".github", "workflows", "ci.yml"))
	if err != nil {
		t.Fatalf("read ci.yml: %v", err)
	}
	m := regexp.MustCompile(`(?m)^[\t ]*os:[\t ]*\[([^\]]*)\]`).FindStringSubmatch(string(b))
	if m == nil {
		t.Fatal("ci.yml has no `os: [...]` matrix line: the platform axis cannot be held to a matrix this census " +
			"cannot read, and an unheld axis is a way to silence the file-set half (armPlatformAxis)")
	}
	var runners []string
	for _, r := range strings.Split(m[1], ",") {
		if r = strings.TrimSpace(r); r != "" {
			runners = append(runners, r)
		}
	}
	if len(runners) == 0 {
		t.Fatalf("ci.yml's matrix line %q names no runner", m[0])
	}
	// Every runner is some axis platform's.
	for _, r := range runners {
		found := ""
		for goos, prefix := range armPlatformAxis {
			if strings.HasPrefix(r, prefix) {
				found = goos
				break
			}
		}
		if found == "" {
			t.Errorf("ci.yml's matrix runs %s and armPlatformAxis names no GOOS for it — a `_<goos>_test.go` file "+
				"for that platform would be reported missing in every arm of the job that DOES build it, which is "+
				"ranger-base-0a1jk's finding 1 one platform over. Add it here, or say why it is unrepresentable",
				r)
		}
	}
	// And every axis platform is some runner's.
	for goos, prefix := range armPlatformAxis {
		found := false
		for _, r := range runners {
			if strings.HasPrefix(r, prefix) {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("armPlatformAxis represents GOOS %q (runner prefix %q) and ci.yml's matrix %v runs no such job — "+
				"so a `_%s_test.go` file's tests run NOWHERE, and this axis is excusing the file-set half's report of it",
				goos, prefix, runners, goos)
		}
	}
}

// ARM 6 — every arm TYPE-CHECKS, its test files included.
//
// The five arms above are structural: they read build lines off disk and
// Makefile text, and every one of them asserts a SILENCE. None of them
// compiles anything, so all five were green at a main whose arms 1 and 2 did
// not build at all — ranger-base-gxfd4, out of ranger-base-i469g's verify of
// the ranger-base-g4s6o landing.
//
// The class they missed: an UNTAGGED file — compiled into all three arms —
// referring to a declaration that only ONE arm provides. Two files did it,
// against helpers a landing had just moved behind `//go:build posse_arm3`:
// resolved in arm 3, `undefined:` in arms 1 and 2. The partition was still
// total, every tag was still one of the three, every arm still had a Makefile
// line — arms 1 through 5 were all telling the truth. The tree simply did not
// compile.
//
// It is also a class no seat's own green can rule out, which is why it needs
// a pin rather than care. Each half was a legal partition alone; the two only
// meet at the landing, and the launcher rebases the bead branch onto main's
// tip and fast-forwards AFTER the close's suite run — so the tree that lands
// is not the tree that was measured whenever main moved during the seat's run.
//
// `go vet` is the type-check, and the cheapest one that sees test files: it
// builds the package under the tag it is given, with its `_test.go` files, so
// an undefined identifier in any arm is a nonzero exit here. It is what `make
// vet` already runs as three lines — this is the pin and that target is the
// door, the shape `TestTreeIsGofmtClean` and `make fmt-check` already have.
//
// Arms 2 and 3 are the two only this pin can see: `go test ./...`, which is
// what runs THIS file, builds arm 1 and nothing else. Arm 1 is checked too so
// that the claim is total and so that a break names its arm here, instead of
// arriving as a `[build failed]` line beside an `ok` for this package.
//
// MUTATION-CHECKED, with both halves of the escape this bead fixed. Deleting
// `//go:build posse_arm3` from internal/posse/retirekept_qa_test.go reds
// arm1 and arm2 and leaves arm3 green; putting internal/posse's shared
// verifybox_qa_test.go back on `containsStr`, which pulse_test.go declares
// behind `posse_arm3`, reds the same two. Neither mutant moves any of arms
// 1-5, which is the finding: a build line can be legal and the arm still not
// exist.
//
// And the control that proves the `-tags` is live rather than three spellings
// of one build: an undefined identifier appended to an arm-2-only file
// (accountstage_qa_test.go) reds test-arm2 alone, and the same line appended
// to an arm-3-only file (pulse_test.go) reds test-arm3 alone. Without it the
// two mutants above are equally explained by a pin that compiles arm 1 three
// times.
//
// THE FILE-SET HALF, and why the compile half alone is not enough
// (ranger-base-6m7rd): `go vet` over a package that matched NOTHING also
// exits 0, so if armPkgDir ever stopped naming a real package this arm would
// stay green while reporting that every arm type-checks. The same hole is a
// live class, not just a floor: every arm above decides which arm a file is
// in by reading its `//go:build` line, and Go has other ways to take a file
// out of a build that leave that line untouched and legal — a platform
// filename suffix (`x_windows_test.go`), a legacy `// +build` line with no
// `//go:build` beside it, a tag nothing passes (`//go:build ignore`). The
// filename-suffix case is silent in every direction: armBuildLine reads ""
// (shared, legal), arm 1 is green, and the file's tests run nowhere at all —
// the same shape as the defect this arm exists for. So each arm also asks
// `go list` which test files it actually built and compares that set both
// ways against what armClassify puts there: a name in the census but not in
// the build is a constraint this file cannot see; a name in the build but not
// the census means the two readers have drifted.
//
// THE SUFFIXES THE MATRIX RUNS ARE THE EXCEPTION, and they are read off the
// name rather than excused (armPlatformAxis, arm 8, ranger-base-a9gbq). The
// example above was `x_linux_test.go` until this tree had three of those on
// purpose, at which point "its tests run nowhere at all" stopped being true
// of them and the half reported them as missing on the one platform that
// does not build them. A suffix OUTSIDE the axis is unchanged in every
// direction, which is why the example moved to `x_windows_test.go` rather
// than being dropped.
//
// MUTATION-CHECKED (ranger-base-6m7rd), on ranger-base-pv5vt at 55af5461.
// Renaming a shared file to `*_linux_test.go` failed the file-set half for
// all three arms while the vet half stayed green — the finding in one mutant.
// RE-CHECKED 2026-11-14 at 1d03f9d1 on linux, with the platform axis in —
// and the control is restated rather than dropped, because the axis is
// exactly what moved it. Renaming the shared internal/posse/agents_test.go to
// `agents_windows_test.go` reds the file-set half for all three arms (3
// `reads as arm N` lines, one per arm); renaming the SAME file to
// `agents_linux_test.go` is green, which is the fix. The arm-1-tagged
// wallwatchtty_linux_test.go renamed to `_windows_test.go` reds arm 1 alone,
// because its build line puts it in no other arm's `want` — one line, not
// three, and the same finding.
// Inverting one of the three real files' suffix to `_darwin_test.go` reds
// nothing here and is correctly silent: on this host the axis takes it out of
// `want` and the toolchain takes it out of `built`, which is the two readers
// agreeing. What catches that mutant is the arm the file's own tests are in,
// on the platform that runs them. Giving a shared file `//go:build
// !posse_arm3` fires the "built but not in the census" direction for arms 1
// and 2 (armClassify puts an unrecognized expression in `unknown`, not in any
// arm's set).

// armListTestFiles is the `go list -f` template the file-set half reads the
// `built` set with. It names BOTH of Go's test-file kinds, because armFiles
// censuses both: Go splits a directory's `_test.go` files into the in-package
// ones (.TestGoFiles) and an external `package posse_test` in the same
// directory (.XTestGoFiles), while armFiles reads the DIRECTORY and never the
// package clause. Reading only .TestGoFiles made every legal external test
// file a false `missing` in all three arms — this half reporting that the
// toolchain does not build a file it builds and runs, which is the opposite
// of the truth about legal Go (ranger-base-772ti, escaped from
// ranger-base-6m7rd). TestQAArmListTemplateNamesBothTestFileKinds pins it
// against a real toolchain rather than against this comment.
const armListTestFiles = "{{range .TestGoFiles}}{{.}}\n{{end}}{{range .XTestGoFiles}}{{.}}\n{{end}}"

// armGoTool is the `go` this arm shells out to: the one on PATH, else the one
// beside the GOROOT the running binary was built against. A pin that skipped
// when it could not find one would be a pin that reports nothing on the box
// where it matters, so a missing tool is fatal.
func armGoTool(t *testing.T) string {
	t.Helper()
	if p, err := exec.LookPath("go"); err == nil {
		return p
	}
	if root := runtime.GOROOT(); root != "" {
		p := filepath.Join(root, "bin", "go")
		if _, err := os.Stat(p); err == nil {
			return p
		}
	}
	t.Fatal("no `go` on PATH and none in GOROOT: this arm cannot type-check anything")
	return ""
}

func TestQAEverySuiteArmTypeChecks(t *testing.T) {
	t.Parallel()
	goBin := armGoTool(t)
	files := armFiles(t)
	for a := 1; a <= 3; a++ {
		a := a
		t.Run(armTargetName(a), func(t *testing.T) {
			t.Parallel()
			var tags []string
			if a != 1 {
				// arm 1 is the default build and takes no tag; asking for
				// one by name here would stop measuring the build a bare
				// `go test ./internal/posse` actually runs.
				tags = []string{"-tags", armTagFor(a)}
			}
			run := func(verb string, extra ...string) (out []byte, argv []string, err error) {
				argv = append([]string{verb}, tags...)
				argv = append(argv, extra...)
				argv = append(argv, "./"+armPkgDir)
				out, err = exec.Command(goBin, argv...).CombinedOutput()
				return out, argv, err
			}

			// which files the toolchain actually built for this arm — see
			// "THE FILE-SET HALF" above for why the vet call below cannot
			// stand on its own.
			//
			// BOTH test-file kinds — see armListTestFiles.
			out, argv, err := run("list", "-f", armListTestFiles)
			if err != nil {
				t.Fatalf("`go %s` failed: %v\n%s", strings.Join(argv, " "), err, out)
			}
			built := map[string]bool{}
			for _, line := range strings.Split(string(out), "\n") {
				if n := strings.TrimSpace(line); n != "" {
					built[n] = true
				}
			}
			if len(built) < 100 {
				t.Fatalf("`go %s` named %d test files — the toolchain and this census are not reading the same package",
					strings.Join(argv, " "), len(built))
			}
			want := map[string]bool{}
			for _, f := range files {
				if in, built := armPlaces(f, a); in && built {
					want[f.name] = true
				}
			}
			var missing, extra []string
			for n := range want {
				if !built[n] {
					missing = append(missing, n)
				}
			}
			for n := range built {
				if !want[n] {
					extra = append(extra, n)
				}
			}
			sort.Strings(missing)
			sort.Strings(extra)
			for _, n := range missing {
				t.Errorf("%s/%s reads as arm %d here and the toolchain does not build it there on %s — "+
					"a constraint this census cannot see (a `// +build` line, a tag like `ignore`, or a platform or "+
					"architecture filename suffix outside armPlatformAxis) has taken the file out of the arm while its "+
					"build line still says it is in. A file whose name constrains it to a GOOS the ci.yml matrix RUNS is "+
					"representable — see armPlatformAxis, which is why the three `_linux_test.go` files are not reported "+
					"here on darwin; a suffix outside that axis names no job of the matrix, so its tests run nowhere",
					armPkgDir, n, a, runtime.GOOS)
			}
			for _, n := range extra {
				t.Errorf("%s/%s is built into arm %d and this census does not put it there — the two readers of the partition have drifted",
					armPkgDir, n, a)
			}

			if out, argv, err := run("vet"); err != nil {
				t.Errorf("arm %d does not type-check: `go %s` exited %v.\n"+
					"A file compiled into this arm names something no file in this arm declares — "+
					"most often an UNTAGGED file reaching for a helper that lives behind one arm's tag.\n%s",
					a, strings.Join(argv, " "), err, out)
			}
		})
	}
}

// TestQAArmListTemplateNamesBothTestFileKinds pins armListTestFiles against a
// real toolchain, over a throwaway module holding one of each test-file kind.
//
// The arm above can only catch this over the subject package, and only while
// some file there happens to be an external test package — internal/posse has
// none today, so the defect this pins was latent and the arm was green over
// the very template that was wrong. Here both kinds always exist, so a
// template that names one of them fails whatever the subject package holds.
func TestQAArmListTemplateNamesBothTestFileKinds(t *testing.T) {
	t.Parallel()
	goBin := armGoTool(t)
	dir := t.TempDir()
	for name, src := range map[string]string{
		"go.mod":           "module armlistprobe\n\ngo 1.21\n",
		"p.go":             "package p\n",
		"inpkg_test.go":    "package p\n",
		"xtestpkg_test.go": "package p_test\n",
	} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(src), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	cmd := exec.Command(goBin, "list", "-f", armListTestFiles, ".")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("`go list` in the probe module failed: %v\n%s", err, out)
	}
	got := map[string]bool{}
	for _, line := range strings.Split(string(out), "\n") {
		if n := strings.TrimSpace(line); n != "" {
			got[n] = true
		}
	}
	for _, want := range []string{"inpkg_test.go", "xtestpkg_test.go"} {
		if !got[want] {
			t.Errorf("armListTestFiles does not name %s: %v — armFiles censuses every `_test.go` file in the "+
				"directory, so a kind this template omits becomes a false `missing` in every arm", want, got)
		}
	}
}

// armRunFilter returns the value of a `-run` flag in either spelling
// (`-run X` / `-run=X`, one dash or two), and whether one is present. The
// value arrives with its shell quotes already stripped by shellWords and
// with make's `$$` still doubled, which armDoorMatches undoubles.
func armRunFilter(args []string) (string, bool) {
	for i, a := range args {
		flag := strings.TrimPrefix(strings.TrimPrefix(a, "-"), "-")
		switch {
		case flag == "run" && i+1 < len(args):
			return args[i+1], true
		case strings.HasPrefix(flag, "run="):
			return strings.TrimPrefix(flag, "run="), true
		}
	}
	return "", false
}

// armDoorMatches reports whether a `-run` filter selects a test by name. It
// undoubles make's `$$` first, because the regexp under test is the one the
// SHELL is handed, not the one the Makefile spells.
func armDoorMatches(t *testing.T, filter, name string) bool {
	t.Helper()
	re, err := regexp.Compile(strings.ReplaceAll(filter, "$$", "$"))
	if err != nil {
		t.Errorf("`-run %s` is not a regexp: %v — go test would refuse the door outright", filter, err)
		return false
	}
	return re.MatchString(name)
}

// armDoorBuildsTreePinsPkg reports whether a `go test` argument list names the
// treepins package, which is where the type-check pin lives. `./...`
// counts: it is arm 1's spelling and it builds treepins too.
func armDoorBuildsTreePinsPkg(args []string) bool {
	for _, a := range args {
		if a == "./internal/treepins" || a == "./..." {
			return true
		}
	}
	return false
}

// ARM 7 — the two tagged arms open a DOOR onto arm 6 above
// (ranger-base-f8zw2).
//
// TestQAEverySuiteArmTypeChecks vets all three arms, and it lives in THIS
// package — internal/treepins — which only arm 1's `./...` line builds. So the
// pin whose whole job is catching an untagged file that reaches behind one
// arm's tag ran in exactly one of CI's three jobs, and never in `go test
// -tags posse_arm3 ./internal/posse`, which is the command a seat verifying
// an arm actually types. `make test-arm2` and `make test-arm3` therefore
// carry a `-run` door onto it, and a door is a Makefile line, which is a
// thing that gets edited.
//
// It is arm 4's silence one level up, so the check is that the filter
// MATCHES the name rather than that the line mentions it: a `-run` selecting
// nothing exits 0, and so does a door pointed at ./internal/posse, where
// this pin does not live. Both are read here.
//
// MUTATION-CHECKED, on 2026-09-07. Dropping either door line reds this arm
// alone, and so does dropping the `-run` flag from one (arm 2 reads the
// recipe by substring, and the shorter line is still a substring of `make
// test`'s). Typoing the name inside the filter and repointing the door at
// ./internal/posse red this arm AND arm 2 — arm 2 because the line then no
// longer appears in `make test`'s recipe, which is a second true thing
// about the same edit. Dropping the door line from `make test`'s recipe
// alone reds arm 2 alone.
//
// The counts above were read before arm 8 below, which reads the same door
// and so joins several of them. RE-MEASURED 2026-09-10 (ranger-base-w9ihu),
// two of the four: dropping `test-arm2`'s door line reds this arm AND arm 8,
// and dropping `make test`'s reds arm 2 AND arm 8. The other two were not
// re-run; read every "alone" above as "alone among arms 1-7".
// armTypeCheckPin is the pin every door below is a door ONTO. Named once so
// arms 7 and 8 cannot drift onto two different tests.
const armTypeCheckPin = "TestQAEverySuiteArmTypeChecks"

// armDoorIndex returns the index in a recipe of the first line that is a
// type-check door — a `go test` over the ROOT package whose `-run` filter
// selects armTypeCheckPin — or -1 when the recipe carries none.
//
// isComment first: a recipe comment DISCUSSING the door is not the door, and
// this file's head comment quotes the very line.
func armDoorIndex(t *testing.T, recipe []string) int {
	t.Helper()
	for i, line := range recipe {
		if isComment(line) {
			continue
		}
		args := goTestArgs(line)
		if args == nil || !armDoorBuildsTreePinsPkg(args) {
			continue
		}
		filter, ok := armRunFilter(args)
		if !ok || !armDoorMatches(t, filter, armTypeCheckPin) {
			continue
		}
		return i
	}
	return -1
}

func TestQAEachTaggedArmTargetOpensTheTypeCheckDoor(t *testing.T) {
	t.Parallel()
	mk := makefileText(t)
	for a := 2; a <= 3; a++ {
		name := armTargetName(a)
		_, recipe := armTarget(t, mk, name)
		if armDoorIndex(t, recipe) < 0 {
			t.Errorf("`make %s` runs no `go test` over the treepins package whose `-run` filter selects %s.\n"+
				"That pin type-checks all three arms and lives in the ROOT package, which arm %d's recipe does not build, "+
				"so without this door an untagged file reaching behind one arm's tag reds only in a full `make test`:\n%s",
				name, armTypeCheckPin, a, strings.Join(recipe, "\n"))
		}
	}
}

// ARM 8 — the door runs BEFORE the lines it guards, in every recipe that
// carries one. That is ranger-base-p1r17 for `test-arm2`/`test-arm3` and
// ranger-base-sp5z2 for `test` itself, and until this arm neither fix was
// held by anything: arm 7 above reads only that a door is PRESENT, and both
// recipes carried a present door for the whole time the bug was live. Arm 2
// (TestQAMakefileRunsEverySuiteArm) reads each per-arm line as a SUBSTRING of
// `test`'s recipe, which is order-independent by construction. So a reorder
// — the entire content of both fixes — was a silent revert twice over.
//
// The mechanism: GNU make aborts a recipe on its first non-zero exit (no `-`
// prefix, no `.IGNORE`, and CI passes no `-k`), and the lines the door guards
// — `go test -tags posse_armN ./internal/posse` — are exactly the ones an
// untagged file reaching behind an arm's tag fails to COMPILE. A door written
// after them never runs for the one bug shape it exists to name.
//
// MEASURED 2026-09-10, on this tree, with an untagged
// internal/posse/w9ihuplant_test.go calling i9dbbRead (which lives behind
// `!posse_arm2 && !posse_arm3`): `make test` reds AT the door, naming
// test-arm2 and test-arm3 and the file:line. With the pre-e8f62920 line order
// replayed, the arm-2 line aborts the recipe first and only one `go test`
// runs at all.
//
// MUTATION-CHECKED 2026-09-10. Moving the door to the end of `test`'s recipe
// reds this arm alone; the same move in `test-arm2` reds this arm alone;
// deleting `test`'s door line reds this arm and arm 2, and deleting
// `test-arm2`'s reds this arm and arm 7 (not arm 2, which reads each per-arm
// line as a substring of `test`'s recipe and not the other way round).
func TestQAEveryTypeCheckDoorRunsBeforeTheLinesItGuards(t *testing.T) {
	t.Parallel()
	mk := makefileText(t)
	// `test` is here as well as the two tagged targets: it repeats both
	// tagged lines, so it has the same shape one level up.
	for _, name := range []string{"test", armTargetName(2), armTargetName(3)} {
		_, recipe := armTarget(t, mk, name)
		door := armDoorIndex(t, recipe)
		if door < 0 {
			t.Errorf("`make %s` carries no `-run` door onto %s — arm 7 above says why every recipe here needs one:\n%s",
				name, armTypeCheckPin, strings.Join(recipe, "\n"))
			continue
		}
		for i, line := range recipe {
			if i >= door || isComment(line) || goTestArgs(line) == nil {
				continue
			}
			t.Errorf("`make %s` runs a `go test` at recipe line %d and opens the %s door only at line %d:\n"+
				"\tline %d: %s\n\tline %d: %s\n"+
				"make aborts a recipe on its first non-zero exit, and an untagged file reaching behind an arm's tag "+
				"fails the earlier line's COMPILE — so the door never runs for the shape it exists to name. "+
				"ranger-base-p1r17 and ranger-base-sp5z2 each fixed this once.",
				name, i+1, armTypeCheckPin, door+1, i+1, line, door+1, recipe[door])
		}
	}
}
