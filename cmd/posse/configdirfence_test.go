package main

// Every posse verb resolves claude's CONFIG dir before it runs — even
// `posse --help`: herdrback.go's NewHerdrBackend calls ClaudeConfigFile,
// which calls ClaudeConfigDirIn (trust.go). That resolution answers
// $CLAUDE_CONFIG_DIR FIRST and only falls to $HOME/.claude when it is
// unset, so a child launched with append(os.Environ(), "HOME="+tmp) has
// NOT been sandboxed: every posse-dispatched seat exports the variable, so
// on the box this suite actually runs on the operator's own ~/.claude
// walked straight past the sandbox HOME.
//
// MEASURED before this file existed (ranger-base-jxuiy, from -t7hgi): a
// full `go test ./cmd/posse -count=1` with a probe inside
// ClaudeConfigDirIn resolved the config dir 155 times, 126 of them to the
// operator's own live ~/.claude, from 48 tests across 15 files. The 29 that
// landed in a sandbox were costplan_test.go's planEnvAt, the one helper
// that already carried the row.
//
// Nothing READ the operator's data on those 126 — the verbs those tests
// run compute a path and stat two files. What was missing was the fence,
// and the reader is one verb away: `posse runtime check claude` reads
// ~/.claude/.claude.json through this same resolution and its OUTPUT
// changes with operator state. TestClaudeConfigDirIsFenced below is that
// verb, run both ways.
//
// The fence is set here, in TestMain, rather than as a row in each of the
// 18 env-building sites in this package, for two reasons: it also covers
// the sites that fence nothing at all (main_test.go's readyEnv, exactmodel,
// runtimeprobe, runtimeyamlv2, backupsurface all inherit HOME deliberately,
// and $HOME/.claude is the same operator tree by the other branch), and a
// site added tomorrow inherits it without anyone remembering. A test that
// wants the leak overrides it per-test with t.Setenv — costplan_test.go's
// control arm does exactly that.
//
// internal/posse/herdr_test.go's TestMain is the same fence one package
// over, in its other spelling: it replaces HOME for the whole binary and
// then UNSETS every CLI home override (posse.FenceCLIHomes with no rows),
// because each resolver then falls back to a HOME that is already a tempdir. This
// package cannot borrow that spelling — main_test.go's readyEnv keeps the
// operator's HOME deliberately, so that the child abbreviates paths against
// the same $HOME this process does — so the fence has to name a directory.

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

// cliHomeFenceRows points every runtime home INTO root. This package keeps
// the operator's HOME (main_test.go's readyEnv), so unsetting alone would
// leave each resolver on its $HOME fallback — the operator's ~/.claude,
// ~/.codex and ~/.grok. A test that means a home under its own sandbox HOME
// sets the variable with t.Setenv or on its child's env, as planEnvAt does.
func cliHomeFenceRows(root string) map[string]string {
	return map[string]string{
		posse.ClaudeConfigDirVar: root,
		posse.CodexHomeVar:       filepath.Join(root, ".codex"),
		posse.GrokHomeVar:        filepath.Join(root, ".grok"),
	}
}

func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "posse-configdir-fence-")
	if err != nil {
		panic("config-dir fence: " + err.Error())
	}
	// Set, not appended to some env slice: os.Environ() is what the 18
	// child-env sites in this package's 11 test files build from, so one row
	// here is carried by every child this binary launches.
	//
	// The list of variables is not spelled here (ranger-base-vxir7).
	// posse.FenceCLIHomes UNSETS every name the resolvers honour —
	// CLAUDE_SECURESTORAGE_CONFIG_DIR among them, which outranks
	// CLAUDE_CONFIG_DIR and which this fence once missed (ranger-base-6sddu)
	// — then applies cliHomeFenceRows, then ASKS the resolvers, and panics
	// naming the resolver and the variable NAMES in force if any answers
	// outside dir. credentialfence_test.go puts each honoured variable into
	// force on purpose, so that pin is not blind on CI.
	cliHomeFenceRoot = dir
	if err := posse.FenceCLIHomes(dir, cliHomeFenceRows(dir)); err != nil {
		os.RemoveAll(dir) // a panic skips the RemoveAll at the foot
		panic(err.Error())
	}
	// The cache fence, for the same reason and in the same one place. Since
	// ADR 0080 D11 the plan-usage snapshot and its read log live under
	// `~/.cache/posse/plan-usage` keyed by the config dir above, NOT under
	// $RHQ_HOME/state — so a child that inherits the operator's HOME
	// (main_test.go's readyEnv does, deliberately) appends its read log to
	// a file in the operator's own cache directory. The key is the fence
	// dir's, so it could never be the operator's LIVE snapshot; what it
	// would be is litter in a directory this suite has no business writing
	// to, and the suite slots and bd-write locks are that directory's other
	// tenants. XDG_CACHE_HOME is the resolution's own first branch
	// (planUsageCacheDirIn, bdWriteLockDir, SuiteLockDir), so one row moves
	// all three for every child and for this process alike.
	//
	// It is a ROW of posse.FenceCacheHome rather than a bare os.Setenv
	// (ranger-base-h3n11), for the reason the CLI-home fence above is: the
	// row is the half a list can get wrong, and the ASK afterwards is the
	// half that holds. This binary keeps the operator's HOME on purpose, so
	// unsetting alone would leave every store on its $HOME fallback — the
	// operator's own ~/.cache/posse — which is why the row names a directory
	// here and internal/posse's TestMain passes none.
	//
	// THE GOCACHE PIN IS THE PRICE OF THAT ROW, and it goes FIRST because the
	// row is what hides the answer. `go` resolves GOCACHE as $GOCACHE, else
	// os.UserCacheDir()/go-build — which on linux IS $XDG_CACHE_HOME, so the
	// fence below would hand every `go build` child of this binary a COLD
	// build cache. There are five of them: main_test.go:134's buildRhq, which
	// most tests in this package reach, plus version_test.go:33,
	// gatesbuildsource_qa_test.go:92, statuslaunchergov_qa_test.go:84 and
	// gatesrelease_qa_test.go:46.
	//
	// MEASURED 2026-12-27, go1.27.3 linux/amd64, GOCACHE and XDG_CACHE_HOME
	// both unset ambiently (ranger-base-gszjx, from -otytw):
	//
	//	go build -o <tmp> ./cmd/posse                       0.37s, 0.38s
	//	env XDG_CACHE_HOME=$(mktemp -d) go build -o <tmp>    6.98s, 6.88s
	//	go test ./cmd/posse -run '^TestVersionNamesTheCommitWithoutTheLdflag$'
	//	  unpinned, as the tree ran it before this block     9.02s, 9.23s
	//	  with GOCACHE=$(go env GOCACHE)                     4.72s, 5.40s
	//
	// and `env XDG_CACHE_HOME=<d> go env GOCACHE` answers `<d>/go-build`.
	// internal/treepins/configdirfence_test.go carries this same block ahead
	// of the same fence for the same reason (ranger-base-a42aa, -otytw), and
	// internal/posse/herdr_test.go pins the same variable where it is $HOME
	// that moves (ranger-base-6vvgs). A `go` that cannot answer leaves it
	// alone, which is the behaviour this block replaces: it pays the cold
	// build loudly rather than failing quietly here.
	//
	// GOMODCACHE is deliberately NOT pinned beside it, unlike herdr_test.go's
	// pair: it defaults to $GOPATH/pkg/mod and so to $HOME/go/pkg/mod, and
	// this fence does not move HOME — main_test.go's readyEnv keeps the
	// operator's. A row here would move nothing, and a row that moves nothing
	// is a row the next reader has to disprove.
	//
	// gocachefence_qa_test.go is the pin that holds this block. It reads the
	// ENVIRONMENT rather than this source, so it reds both when the block is
	// deleted and when it is moved below the fence.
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
		panic("cache fence: " + err.Error())
	}
	if err := posse.FenceCacheHome(cache, map[string]string{posse.CacheHomeVar: cache}); err != nil {
		os.RemoveAll(dir) // a panic skips the RemoveAll at the foot
		os.RemoveAll(cache)
		panic(err.Error())
	}
	code := m.Run()
	os.RemoveAll(dir)
	os.RemoveAll(cache)
	os.Exit(code)
}

// planFenced gives an App its own plan-usage store, and it is the price of
// the cache fence above rather than a second fence.
//
// Since ADR 0080 D11 the store is keyed by the LOGIN: `<cache>/posse/
// plan-usage/<sha256 of the resolved config dir>.{json,log}`, and this
// binary pins both halves process-wide — one cache root and one config dir
// for every test in it. So every in-process App resolves ONE file, and a
// snapshot one test writes is read by the next: the arm that found this was
// `quiet flag, no snapshot`, which saw a 3-minute-old reading a sibling
// subtest had just seeded.
//
// It is not solved by moving the fences. They are what keeps a child built
// from os.Environ() out of the operator's own `~/.claude` and `~/.cache`,
// and `XDG_CACHE_HOME` has to win over `$HOME` here because it wins over it
// in the shipped resolver (planUsageCacheDirIn, bdWriteLockDir,
// SuiteLockDir). The seam the move built for exactly this is the field:
// empty is the shipped resolution, which is what every real process gets
// and what the out-of-process pins here still measure through their
// children.
func planFenced(t *testing.T, a *posse.App) *posse.App {
	t.Helper()
	a.PlanUsageDir = filepath.Join(t.TempDir(), "plan-usage")
	return a
}

// The pin, two arms one variable apart, on the one verb in this package's
// reach that READS the config dir rather than only resolving it.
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
	fence := os.Getenv("CLAUDE_CONFIG_DIR")
	if fence == "" {
		t.Fatal("CLAUDE_CONFIG_DIR is unset in this test binary — TestMain's fence is gone, and every child launched from os.Environ() here resolves the operator's ~/.claude")
	}
	if home, err := os.UserHomeDir(); err == nil && fence == filepath.Join(home, ".claude") {
		t.Fatalf("the fence names the operator's own config dir %s — it fences nothing", fence)
	}

	bin := buildRhq(t)
	home := t.TempDir()
	// The bare shape 15 files in this package use, verbatim: RHQ_HOME and a
	// herdr that must not run, and otherwise whatever the process carries.
	env := append(os.Environ(),
		"RHQ_HOME="+home,
		"RHQ_HERDR_BIN="+filepath.Join(home, "herdr-must-not-run"),
	)

	out, code := runRhq(t, bin, env, "runtime", "check", "claude")
	if code != 0 {
		t.Fatalf("posse runtime check claude: exit %d\n%s", code, out)
	}
	// The path is asserted whole and alone: the renderer wraps the ROW, so
	// "unreadable <path>" is split across lines while the path itself is not.
	// Through posseRendered (main_test.go), because the fence is a MkdirTemp
	// under the box's TMPDIR and this child carries the operator's own HOME —
	// so where TMPDIR is under that home the output names the fence in its
	// tilde form and the raw spelling is nowhere in it (ranger-base-6ca29).
	if !strings.Contains(out, posseRendered(fence)) {
		t.Errorf("the trust probe never names the fenced config dir %s — the resolution landed somewhere else:\n%s", posseRendered(fence), out)
	}
	// The PHRASES are asserted against the unwrapped output, because they are
	// several words long and the same wrap that leaves a path intact splits
	// them. wrapGrid (runtimecheck.go) wraps at a fixed 78 columns — not the
	// terminal's width, so this is deterministic — but the row it wraps carries
	// the session dir, so where the break lands moves with the length of the
	// checkout path. That is what born-red meant here: the phrase survived
	// whole in the dispatched seat's worktree and broke after "trusted" in the
	// bare checkout (ranger-base-ikkfn). Collapsing whitespace TIGHTENS this
	// arm — a leaked row whose phrase happened to wrap used to read as absence.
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

// flatten undoes the grid's wrapping for phrase matching: wrapGrid never
// breaks a word, it only inserts a newline and an indent BETWEEN words, so
// collapsing every run of whitespace to one space restores the string the
// producer built. Paths stay matchable through it (they are one word), and a
// phrase stops being invisible because of where its row happened to break.
func flatten(s string) string { return strings.Join(strings.Fields(s), " ") }
