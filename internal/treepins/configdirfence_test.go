package treepins

// Every posse verb resolves claude's CONFIG dir before it runs — even
// `posse --help`: herdrback.go's NewHerdrBackend calls ClaudeConfigFile,
// which calls ClaudeConfigDirIn (trust.go). That resolution answers
// $CLAUDE_CONFIG_DIR FIRST and only falls to $HOME/.claude when it is
// unset, so hookfreshness_qa_test.go:130's
// append(os.Environ(), "HOME="+r.home, "RHQ_HOME="+r.rhqHome) fences HOME
// but not CLAUDE_CONFIG_DIR — every posse-dispatched seat exports it, so on
// the box this suite actually runs on, the child resolves the operator's
// own live ~/.claude straight past the sandbox HOME.
//
// MEASURED (ranger-base-773pj, from -scts5's sibling finding): a probe
// inside ClaudeConfigDirIn during
// `go test . -run TestQAHookFreshnessFreshBoxPasses -count=1` resolved the
// config dir twice, both to the operator's live ~/.claude.
//
// Nothing READ the operator's data through that resolution — the verb it
// runs (`gates install-hooks`) computes a path and stats two files. What was
// missing was the fence, and the reader is one verb away: `posse runtime
// check claude` reads ~/.claude/.claude.json through this same resolution
// and its OUTPUT changes with operator state. TestClaudeConfigDirIsFenced
// below is that verb, run both ways — the same pin cmd/posse's sibling file
// carries for that package.
//
// The fence is set here, in TestMain, rather than as a row in
// hookfreshness_qa_test.go:130 alone, for the same two reasons as
// cmd/posse/configdirfence_test.go: it also covers any site added tomorrow
// that builds env from os.Environ() the same way, and a test that wants the
// leak can still override it per-test with t.Setenv.
//
// This package cannot borrow internal/posse/herdr_test.go's spelling
// (replace HOME for the whole binary, then clear the fallback) because it
// does not replace HOME for the whole binary — quickstart_test.go and
// others in this package deliberately keep the operator's real HOME — so
// the fence has to name a directory, the same as cmd/posse's TestMain.

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ranger360ai/posse/internal/posse"
)

// cliHomeFenceRoot is the dir TestMain fences every runtime home into, kept
// so credentialfence_test.go can re-apply the same fence.
var cliHomeFenceRoot string

// cliHomeFenceRows points every runtime home INTO root, because this package
// keeps the operator's HOME and unsetting alone would leave each resolver on
// its $HOME fallback. cmd/posse/configdirfence_test.go carries the same rows.
func cliHomeFenceRows(root string) map[string]string {
	return map[string]string{
		posse.ClaudeConfigDirVar: root,
		posse.CodexHomeVar:       filepath.Join(root, ".codex"),
		posse.GrokHomeVar:        filepath.Join(root, ".grok"),
	}
}

func TestMain(m *testing.M) {
	// All tree-relative reads, stats, walks and inherited exec working
	// directories resolve through the same root, before any parallel test.
	// Fixtures that set cmd.Dir explicitly retain their own working directory.
	root, err := repoRoot()
	if err != nil {
		panic(err)
	}
	if err := os.Chdir(root); err != nil {
		panic(err)
	}
	dir, err := os.MkdirTemp("", "posse-configdir-fence-")
	if err != nil {
		panic("config-dir fence: " + err.Error())
	}
	// Set, not appended to some env slice: os.Environ() is what every
	// os.Environ()-based child-env site in this package's test files builds
	// from, so one row here is carried by every child this binary launches.
	//
	// The list of variables is not spelled here (ranger-base-vxir7) — see
	// cmd/posse/configdirfence_test.go's TestMain, which this is: unset every
	// name the resolvers honour, apply cliHomeFenceRows, ask the resolvers,
	// panic naming resolver and variable NAMES if any answers outside dir.
	cliHomeFenceRoot = dir
	if err := posse.FenceCLIHomes(dir, cliHomeFenceRows(dir)); err != nil {
		os.RemoveAll(dir) // a panic skips the RemoveAll at the foot
		panic(err.Error())
	}
	// THE CACHE ROOT, which the fence above does not reach (ranger-base-a42aa,
	// from -h3n11). posseCacheDir (internal/posse/suitelock.go) answers
	// $XDG_CACHE_HOME ahead of $HOME, and this package keeps the operator's
	// HOME on purpose — so with the variable unset, which is this box's state,
	// every cache-rooted store this binary and its children resolve is the
	// operator's OWN ~/.cache/posse — all 66 os.Environ() child-env sites in
	// this package's 29 test files carry the row either way: SuiteLockDir and
	// the slot files `suite-lock.sh --status` reads, UpgradeLockPath,
	// bdWriteLockDir, the hook-sightings records, and the plan-usage snapshot
	// and its read log. One row moves all of them, for this process and for
	// every child alike, the same as the config-dir fence above.
	//
	// THE GOCACHE PIN IS THE PRICE OF THAT ROW, and it goes FIRST because the
	// row is what hides the answer. `go` resolves GOCACHE as $GOCACHE, else
	// os.UserCacheDir()/go-build — which on linux IS $XDG_CACHE_HOME, so the
	// fence below would hand every `go build`, `go run` and scripts/gotest.sh
	// child in this package a COLD build cache. MEASURED 2026-12-27, this box,
	// go1.27.3 linux/amd64 with GOCACHE and XDG_CACHE_HOME both unset:
	// `env XDG_CACHE_HOME=$(mktemp -d) go env GOCACHE` answers
	// `<that dir>/go-build`. internal/posse/herdr_test.go pins the same
	// variable for the same reason one package over (ranger-base-6vvgs), where
	// it is $HOME that moves. A `go` that cannot answer leaves it alone, which
	// is today's behaviour and pays the cold build loudly rather than failing
	// quietly here.
	//
	// GOMODCACHE is deliberately NOT pinned beside it, unlike herdr_test.go's
	// pair: it defaults to $GOPATH/pkg/mod and so to $HOME/go/pkg/mod, and
	// this fence does not move HOME. herdr_test.go pins it because that
	// TestMain does. A row here would move nothing, and a row that moves
	// nothing is a row the next reader has to disprove.
	if out, gerr := exec.Command("go", "env", "GOCACHE").Output(); gerr == nil {
		if v := strings.TrimSpace(string(out)); v != "" {
			if serr := os.Setenv("GOCACHE", v); serr != nil {
				os.RemoveAll(dir)
				panic("cache fence: pinning GOCACHE: " + serr.Error())
			}
		}
	}
	cache, err := os.MkdirTemp("", "posse-cache-fence-")
	if err != nil {
		os.RemoveAll(dir)
		panic("cache fence: " + err.Error())
	}
	if err := os.Setenv(cacheHomeVar, cache); err != nil {
		os.RemoveAll(dir)
		os.RemoveAll(cache)
		panic("cache fence: " + err.Error())
	}
	// And ASK, in the style of the fence above rather than on the strength of
	// one Setenv: UpgradeLockPath is the one EXPORTED resolver that reads
	// posseCacheDir with no override of its own — SuiteLockDir answers
	// $POSSE_SUITE_LOCK_DIR first, which a seat may set on purpose — so it is
	// the resolver that says whether the cache root really moved. Asking beats
	// trusting the write: it is what catches a resolution this fence does not
	// know the shape of, which is ranger-base-vxir7's lesson one variable over.
	//
	// When ranger-base-h3n11 lands posse.FenceCacheHome, this block and
	// cmd/posse/configdirfence_test.go's hand-rolled twin both become one row
	// of that call, which unsets the names the resolvers honour and asks them
	// all. Until then the fence is up and the ask is one resolver deep.
	if got := posse.UpgradeLockPath(); !strings.HasPrefix(got, cache+string(os.PathSeparator)) {
		os.RemoveAll(dir)
		os.RemoveAll(cache)
		panic("cache fence: with " + cacheHomeVar + "=" + cache + ", posse.UpgradeLockPath() answers " + got + " — outside the fence, so every cache-rooted store this binary and its children resolve is still the operator's own")
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.RemoveAll(cache)
	os.Exit(code)
}

// cacheHomeVar is the one name posseCacheDir reads ahead of $HOME. Spelled
// here because internal/posse exports no constant for it yet; it becomes
// posse.CacheHomeVar when ranger-base-h3n11 lands.
const cacheHomeVar = "XDG_CACHE_HOME"

// The pin, two arms one variable apart, on the one verb in this package's
// reach that READS the config dir rather than only resolving it. See
// cmd/posse/configdirfence_test.go's TestClaudeConfigDirIsFenced — this is
// the same pin, one package over.
//
//	RIGHT  the fence TestMain set        -> "state unknown", naming the fence
//	WRONG  a config dir with a trust row -> "already trusted", naming that dir
//
// The wrong arm is not decoration. Without it, a `runtime check` that
// stopped reading the file at all — a renamed key, a probe dropped from the
// interstitial table — would leave the right arm green while measuring
// nothing. It plants its own fixture rather than pointing at the operator's
// real tree, because a control arm that performs the leak is not a control.
func TestClaudeConfigDirIsFenced(t *testing.T) {
	t.Parallel()
	fence := os.Getenv("CLAUDE_CONFIG_DIR")
	if fence == "" {
		t.Fatal("CLAUDE_CONFIG_DIR is unset in this test binary — TestMain's fence is gone, and every child launched from os.Environ() here resolves the operator's ~/.claude")
	}
	if home, err := os.UserHomeDir(); err == nil && fence == filepath.Join(home, ".claude") {
		t.Fatalf("the fence names the operator's own config dir %s — it fences nothing", fence)
	}

	bin := buildRhq(t)
	home := t.TempDir()
	env := append(os.Environ(),
		"RHQ_HOME="+home,
		"RHQ_HERDR_BIN="+filepath.Join(home, "herdr-must-not-run"),
	)

	out, code := runRhq(t, bin, env, "runtime", "check", "claude")
	if code != 0 {
		t.Fatalf("posse runtime check claude: exit %d\n%s", code, out)
	}
	// Through posseRendered, for the reason its comment gives: the fence is a
	// MkdirTemp under the box's TMPDIR and this child carries the operator's
	// own HOME (ranger-base-6ca29).
	if !strings.Contains(out, posseRendered(fence)) {
		t.Errorf("the trust probe never names the fenced config dir %s — the resolution landed somewhere else:\n%s", posseRendered(fence), out)
	}
	for _, live := range []string{"is already trusted in", "is already set in"} {
		if strings.Contains(flatten(out), live) {
			t.Errorf("the probe read live operator state (%q) through the fence:\n%s", live, out)
		}
	}

	// WRONG arm: same binary, same env, a config dir this test wrote.
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	planted := t.TempDir()
	state, err := json.Marshal(map[string]any{
		"projects": map[string]any{
			posse.ClaudeTrustKey(cwd): map[string]any{"hasTrustDialogAccepted": true},
		},
		posse.ClaudeOutsideReadSeenKey: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(planted, ".claude.json"), state, 0o600); err != nil {
		t.Fatal(err)
	}
	out, code = runRhq(t, bin, append(env, "CLAUDE_CONFIG_DIR="+planted), "runtime", "check", "claude")
	if code != 0 {
		t.Fatalf("posse runtime check claude (planted): exit %d\n%s", code, out)
	}
	for _, want := range []string{"is already trusted in", "is already set in", posseRendered(planted)} {
		if !strings.Contains(flatten(out), want) {
			t.Errorf("with a planted config dir the probe never printed %q — this verb no longer reads the config dir, so the arm above proves nothing:\n%s", want, out)
		}
	}
}

// posseRendered is a path as posse PRINTS it, and it is the comparison any
// assertion in this package over a RENDERED path has to make
// (ranger-base-6ca29). cmd/posse/main_test.go holds the same one line for the
// same reason — a test helper does not cross a package, and the reason is
// written out there.
//
// The short version: posse abbreviates a path under $HOME to its tilde form
// before printing it (AbbrevHome, internal/posse/app.go), against the HOME the
// CHILD carries. This package's TestMain fences the CLI config dirs and NOT
// $HOME, so its children carry the operator's own — which makes every fixture
// path here, `t.TempDir()` and `os.MkdirTemp` alike, a path with two spellings
// on any box whose TMPDIR is under the home. Asserting the raw one reds while
// the product is right.
//
// MEASURED 2026-11-13, `make test` with TMPDIR=$HOME/tmp: this was the ONE
// red left in the tree after the three in cmd/posse were fixed, and it was
// found by that full run and not by reading — the two packages that keep the
// operator's HOME are the two where the class can occur, and this is the
// other one.
func posseRendered(p string) string { return posse.AbbrevHome(p) }

func buildRhq(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "posse")
	out, err := exec.Command("go", "build", "-o", bin, "github.com/ranger360ai/posse/cmd/posse").CombinedOutput()
	if err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	return bin
}

func runRhq(t *testing.T, bin string, env []string, args ...string) (string, int) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("posse %s: %v", strings.Join(args, " "), err)
	}
	return string(out), code
}

// flatten undoes the grid's wrapping for phrase matching: wrapGrid never
// breaks a word, it only inserts a newline and an indent BETWEEN words, so
// collapsing every run of whitespace to one space restores the string the
// producer built. Paths stay matchable through it (they are one word), and a
// phrase stops being invisible because of where its row happened to break.
func flatten(s string) string { return strings.Join(strings.Fields(s), " ") }
