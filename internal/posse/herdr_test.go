package posse

// Hermetic herdr-backend tests: the test binary re-execs as a fake `herdr`
// (TestMain checks RHQ_FAKE_HERDR), keeping state in RHQ_FAKE_DIR. No real
// herdr server is touched — tests/run.sh remains the tmux integration suite.

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// operatorHome is the $HOME this binary was started with, kept because
// TestMain replaces it: the property ranger-base-gvrh bought — no test cuts
// a worktree in the operator's live ~/.posse — is only checkable against
// the home the check is about, and after D1 nothing else can name it.
var operatorHome string

// The two variables that make this package's temp HOME one per test TREE
// rather than one per PROCESS, and keep operatorHome honest across a re-exec
// (ranger-base-32bdv). Set by whichever process creates the home, read by
// every re-exec child of it — which inherits them, because a site that
// re-execs this binary builds the child's environment by taking named
// variables OUT of its own (RHQ_FAKE_HERDR always, which
// reexecenv_qa_test.go is the census for, and RHQ_HOME where the state tree
// is handed over explicitly) rather than by listing what goes in.
const (
	envTestHome         = "RHQ_TEST_HOME"
	envTestOperatorHome = "RHQ_TEST_OPERATOR_HOME"
)

func TestMain(m *testing.M) {
	// THE COLD-EXEC SHIM ARM, AND IT IS FIRST (ADR 0085 D2/D3, see
	// coldexec_test.go). When the injector is on, a planted script's shebang
	// points at this binary, so the kernel execs us as `<binary> <plant>
	// <args…>`. Every arm below is keyed on an environment variable, and a
	// shim child inherits all of them — RHQ_FAKE_HERDR most of all, which is
	// process-wide here — so a shim arm placed after any of them would be
	// answered by a fake substrate instead, and the plant would never run.
	// Keyed on a file this process was handed rather than on the
	// environment: argv[1] naming a file whose line 2 carries the
	// posse-coldexec marker. It never returns.
	if script, nonce, interp, ok := coldExecShimArgs(os.Args); ok {
		coldExecRunShim(script, nonce, interp, os.Args[2:])
	}
	// It also doubles as the two binaries the container tier execs
	// (rangerhq-1k1): posse itself, which a caged pane's launcher symlink
	// points at — the same entry point cmd/posse/main.go has — and, in argv
	// mode, the engine that launcher execs, which records the argv that
	// really arrived so a test can see argv[0] for itself.
	// And as `posse wall-watch`, the same entry point cmd/posse/main.go has,
	// for the backstop's live pin (ranger-base-zd4d4): a watcher that pin can
	// KILL has to be a process of its own, not a goroutine of this one.
	if IsWallWatch(os.Args) {
		os.Exit(RunWallWatch(os.Args, os.Stderr))
	}
	if IsCageLaunch(os.Args) {
		fmt.Fprintln(os.Stderr, RunCageLaunch(os.Args)) // returns only on failure
		os.Exit(1)
	}
	// And as `posse wall-unix`, for the same reason one line up and for one
	// of its own (ranger-base-i92tj). The landed-check judge's cage carries
	// the socket-wall step now (ADR 0080 D27 at ADR 0088 D3.1's rule), and
	// the binary it names is whatever `wallWatchBin` resolves — which in this
	// package is THIS test binary. Without this arm the step reached the
	// RHQ_FAKE_HERDR arm below instead and answered `fake bd: unhandled
	// wall-unix -- …` (MEASURED 2026-11-14, TestLiveLandedCheckCageReadsNoSecret),
	// so a pin whose subject is the judge's READ surface died on an argv the
	// test binary did not know it now receives. Keyed on argv like the two
	// above, so it cannot depend on an environment the cage's own allowlist
	// strips.
	if IsWallUnix(os.Args) {
		fmt.Fprintln(os.Stderr, RunWallUnix(os.Args)) // returns only on failure
		os.Exit(1)
	}
	if out := os.Getenv("RHQ_CAGE_ARGV_OUT"); out != "" {
		os.WriteFile(out, []byte(strings.Join(os.Args, "\n")), 0o644)
		os.Exit(0)
	}
	// And as posse itself for the one question plugin/autostart.sh asks it
	// (rangerhq-gir5). The hook's liveness decision is `posse dispatch
	// --watch-status`, so the fake posse the hook tests drive must answer it
	// for real — same WatchStatus, same lock, same RHQ_HOME — or the tests
	// would only pin a string the shell and the binary agreed on separately.
	// Everything else the hook calls (new, kill) stays scripted.
	if os.Getenv("RHQ_FAKE_POSSE") == "1" {
		a, aerr := NewApp()
		if aerr != nil {
			fmt.Fprintf(os.Stderr, "posse: %v\n", aerr)
			os.Exit(1)
		}
		line, err := WatchStatus(a)
		if err != nil {
			fmt.Fprintf(os.Stderr, "posse: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(line)
		os.Exit(0)
	}
	// And as the `bd` SHIM a persona's gates dir renders, for ADR 0077 D3's
	// pin (ranger-base-rzjie, TestBdRunsOutsideTheLaunchersGatesDir). A
	// symlink to this binary planted in a fake gates bin dir takes ADR
	// 0073's per-store write lock exactly as the rendered `gates bd-write`
	// arm does, so a posse bd child that reaches it refuses on the lock
	// posse itself is already holding — the deadlock MEASURED twice on
	// ranger-base-c33j6. Keyed on this variable and not on argv[0], because
	// a bare-name exec hands the child argv[0] = "bd" whatever path it
	// resolved: the shim cannot see where it was found. Only the test that
	// sets it has it, and the real `bd` beside it on PATH is a shell script
	// that ignores the whole environment.
	if store := os.Getenv("RHQ_FAKE_GATED_BD_STORE"); store != "" {
		os.Exit(fakeGatedBd(store, os.Args[1:]))
	}
	// The test binary doubles as both fake substrates; dispatch on the verb
	// (herdr verbs are workspace/pane/agent; everything else is bd).
	if os.Getenv("RHQ_FAKE_HERDR") == "1" {
		args := os.Args[1:]
		switch {
		case len(args) > 0 && (args[0] == "workspace" || args[0] == "pane" || args[0] == "agent"):
			os.Exit(fakeHerdr(args))
		// …and the third substrate, on the same rule: the VERB, not
		// argv[0]. `run` and `api` are gh's — `gh run list` is ci-watch's
		// reading, `gh run view --log-failed` is its causes, and `gh api
		// .../runs/<id>/jobs` is the job-level vet (ciwatch.go) — and bd has
		// neither verb, so the three fakes stay disjoint without anyone
		// reading a link name.
		case len(args) > 0 && (args[0] == "run" || args[0] == "api"):
			os.Exit(fakeGh(args))
		// …and the fifth, keyed on the one FLAG in the set rather than a
		// verb (ranger-base-bvyr6). ci-watch forks `ssh -G <host>` and
		// nothing else, so `-G` in args[0] is ssh's and is disjoint from
		// every verb above — and it has to be read BEFORE rexFakeVerb,
		// which skips flags and would take the hostname for a verb.
		case len(args) > 0 && args[0] == "-G":
			os.Exit(fakeSSH(args))
		// …and the fourth, on the same rule once more (ranger-base-qlxb5).
		// Rex's verbs lead with GLOBAL FLAGS (`--color never
		// --autostart=false …`), so the verb is the first non-flag word
		// rather than args[0] — rexFakeVerb finds it. The set is disjoint
		// from the three above by construction: rex's reading of `api call`
		// is spelled `block call` here precisely so that `api` stays gh's
		// (Rex.ProgramStatus says so), and bd has none of `new`, `ls`,
		// `kill`, `send`, `send-key`, `capture`, `focus`, `block` or
		// `whoami`.
		case rexFakeVerb(args) != "":
			os.Exit(fakeRex(args))
		default:
			os.Exit(fakeBd(args))
		}
	}
	// The suite runs inside a persona pane, whose PATH leads with that
	// session's gates bin — its git shim answered the pre-push hook's own
	// `git -C <repo> push` before the code under test ever saw it
	// (rangerhq-8sd). Step out from behind our own wall for the whole test
	// binary; tests that want a shim on PATH render one and prepend it.
	os.Setenv("PATH", PathOutsideGates(""))
	// The three process-wide constants newTestBackend used to set per test
	// (ADR 0047 D1, ranger-base-aupee). t.Setenv makes a test ineligible for
	// t.Parallel, and these four calls in one helper held 1431 of this
	// package's 1975 tests — 75% of its wall clock — out of any concurrency
	// (docs/notes.d/ranger-base-i7fa.md §2). Three of them were the same
	// value at all 728 call sites, so they belong here, once:
	//
	//   - HOME: one temp home for the whole binary. What is shared under it
	//     is shared on purpose and planted ONCE below — the codex
	//     credential, the git-global snapshot — and what would otherwise
	//     be, ~/.posse/worktrees, is given back per test by hermetic's
	//     WorktreeRootDefault. Anything else a test leaves under this home
	//     IS state its siblings can read: the GIT_CONFIG_GLOBAL row was
	//     one file on this disk away from a parallel test for a day
	//     (ranger-base-nycra). The point of the temp home is unchanged from
	//     ranger-base-gvrh: a test reaching EnsureSessionTree must not cut a
	//     git worktree in the operator's live ~/.posse.
	//   - RHQ_FAKE_HERDR: the switch the CHILD reads at startup, above.
	//     Never read by the parent, so per-test was always a constant.
	//   - EnvPersona: hermetic against the operator fence (ADR 0031 §2) —
	//     this backend defaults to an operator session, and a test process
	//     running inside a real persona session otherwise inherits
	//     RHQ_PERSONA from the ambient env. A test that means to drive init
	//     as a persona sets it back.
	//
	// The fourth, RHQ_FAKE_DIR, is genuinely per test and is now told to
	// the child through argv[0] instead — see fakeDir and fakeBinFor.
	operatorHome = os.Getenv("HOME")
	// …unless this process is a re-exec child, whose inherited HOME is the
	// PARENT's temp home and not the operator's. Every reader of
	// operatorHome runs in the parent today (ciwatch_live_test.go,
	// credentialaccount_live_test.go, worktree_test.go), two of them
	// asserting operatorHome != $HOME, so without this a child-run test
	// that ever reads it measures a tempdir and the guard proves nothing.
	if v := os.Getenv(envTestOperatorHome); v != "" {
		operatorHome = v
	}
	// ONE TEMP HOME PER TEST TREE, NOT PER PROCESS (ranger-base-32bdv).
	// The removal at the foot of this function is reached only when m.Run
	// RETURNS, and a re-exec child of this binary is routinely not allowed
	// to get there: the fifteen sites that start one kill it when the test
	// that needed it is done, and a child handed argv the testing flag
	// parser rejects exits from inside m.Run. Each such child used to make
	// its own temp HOME first and leave it behind — MEASURED 2026-11-11:
	// 427 dirs on this box's /tmp, 417 of them the 4.0K .codex-only shape a
	// child leaves, and a GREEN three-test arm-1 run
	// (TestLaunchLockHoldsAcrossProcesses and two others) leaked exactly
	// one. /tmp here is a 14G tmpfs mounted usrquota and every seat shares
	// uid posse, so it is one box-wide budget: at 11G used, main's
	// corpus-check failed with EDQUOT.
	//
	// A child never needed one. What it must share with its parent is
	// handed over explicitly — RHQ_HOME for the state tree,
	// RHQ_QA_HOLD_HOME for the lock under test — and nothing it reads wants
	// a FRESH home; the parent's is already private to this binary. So it
	// adopts, and only the process that created the dir removes it. The
	// exits that still leak one are the parent's own abnormal ones (a
	// -timeout panic exits from a watchdog goroutine, a signal does not
	// unwind at all), which are one dir per run and loud; scripts/reap-test-tmp.sh
	// is what collects those.
	home, ownHome := os.Getenv(envTestHome), false
	if home == "" {
		dir, herr := os.MkdirTemp("", "posse-testhome-")
		if herr != nil {
			fmt.Fprintf(os.Stderr, "posse test: temp HOME: %v\n", herr)
			os.Exit(1)
		}
		home, ownHome = dir, true
		// ADR 0089 D1, and it sits immediately after the MkdirTemp on
		// purpose: every statement between the two is a window in which only
		// the grace protects this dir. An adopting child takes no lock — it
		// did not make the dir, and the reaper's /proc scan is what covers it.
		lockTestHome(dir)
	}
	// Whether THIS process made the dir, kept where a pin can read it.
	// testHomeLock is not that fact: it is nil both for an adopting child,
	// which correctly holds no lock, and for a creator whose flock failed,
	// which is the defect — so a pin keyed on it alone skips silently in
	// exactly the case it exists to catch (MEASURED under ranger-base-z056i:
	// deleting the lockTestHome call above left TestTheCreatorHoldsAFlockOn-
	// ItsTempHome SKIPPING rather than redding).
	testHomeOwned = ownHome
	// …and the two pins below are the CREATOR's work alone. An adopting
	// child inherits GOMODCACHE, GOCACHE and the three MISE_*_DIR from the
	// process that set them, so re-deriving them would buy nothing — and
	// `go env` is not free of consequence here: run with HOME already
	// pointing at the adopted temp home, every `go` child writes
	// $HOME/.config/go/telemetry, and GOTELEMETRYDIR is reported by `go
	// env` but is NOT an input that can move it (MEASURED 2026-11-11 on
	// go1.27.3: 8 dirs appear under a temp HOME with the variable set and 8
	// without). That write outlives the parent's RemoveAll and re-creates
	// the dir it just removed — a 4.0K leak per re-exec, which is this
	// bead's own defect in miniature and was MEASURED as one leftover per
	// run until the call moved in here.
	if ownHome {
		// GOMODCACHE and GOCACHE, pinned to what `go` resolves under the REAL
		// home, read here because the temp HOME below hides it
		// (ranger-base-6vvgs). Both default under $HOME — GOMODCACHE to
		// $GOPATH/pkg/mod and so to $HOME/go/pkg/mod, GOCACHE to the user cache
		// dir — so moving HOME moves them both, and every `go build` this
		// package shells out to (buildBdWritePosse, cagePosseBuildArgv) then
		// builds cmd/posse against an EMPTY module cache: it re-downloads
		// golang.org/x/{sys,term,text} from proxy.golang.org on every run of
		// this binary, with the runner's own populated cache sitting right
		// there under its home. That made a transient resolver failure a RED ON
		// MAIN, which is the one gate a commit here ever passes: run
		// 41811904569 (macos-latest, arm 1) failed
		// TestPosseSupportsBdWriteOnARealBinary with `lookup proxy.golang.org:
		// no such host` on three modules, 49.44s in. MEASURED 2026-11-04 on
		// darwin/arm64 with GOPROXY=off: `go build ./cmd/posse` under a temp
		// HOME fails (it cannot even fetch the toolchain go.mod asks for), and
		// with these two pinned it exits 0 and writes the binary. Set here,
		// once, rather than on each exec.Command, so the next `go` shellout a
		// test adds is covered by construction; a `go` that cannot answer
		// leaves both alone, which is today's behaviour and fails loudly at the
		// build rather than quietly here.
		if out, gerr := exec.Command("go", "env", "GOMODCACHE", "GOCACHE").Output(); gerr == nil {
			if lines := strings.Split(strings.TrimSpace(string(out)), "\n"); len(lines) == 2 {
				for i, key := range []string{"GOMODCACHE", "GOCACHE"} {
					if v := strings.TrimSpace(lines[i]); v != "" {
						os.Setenv(key, v)
					}
				}
			}
		}
		// AND MISE'S THREE DIRS, for the same reason one layer out
		// (ranger-base-32bdv). On this box `claude`, `codex`, `grok`, `gh` and
		// `node` are not binaries but mise command-wrappers on PATH, and mise
		// resolves its data, cache and state dirs under $HOME — so moving HOME
		// moves all three, every test that execs one of those by bare name
		// (skills_e2e_test.go, skillsrules_parity_qa_test.go, and the claude
		// live tests, each gated on a LookPath that the wrapper SATISFIES)
		// finds nothing installed, and mise re-installs the whole toolchain
		// into the temp HOME before answering. MEASURED 2026-11-11 on
		// linux/amd64: four leaked temp homes on this box held 5.25G between
		// them, 2.3G in the largest, every byte under .cache/mise and
		// .local/share/mise/installs/{claude,codex,grok} — against 4.0K for a
		// run that reached no wrapper. `mise ls --installed` under a temp HOME
		// prints nothing and creates .cache/mise immediately; with these three
		// set it prints the box's real installs and creates NOTHING under the
		// temp home. It is also the more honest fixture: unpinned, those tests
		// exercise a copy mise downloaded seconds earlier rather than the
		// version /etc/mise/conf.d pins the operator to.
		//
		// Env wins over every other mise source, so setting them is the whole
		// of it. DATA, CACHE and STATE only — never MISE_CONFIG_DIR, which is
		// configuration and so an INPUT to this binary, exactly what the four
		// scrubs below exist to keep out; left under the temp HOME, mise finds
		// no user config there and installs nothing on its own account. A
		// variable the operator already set points outside the temp home
		// already and is left alone.
		for _, d := range []struct{ env, xdg, rel string }{
			{"MISE_DATA_DIR", "XDG_DATA_HOME", ".local/share"},
			{"MISE_CACHE_DIR", "XDG_CACHE_HOME", ".cache"},
			{"MISE_STATE_DIR", "XDG_STATE_HOME", ".local/state"},
		} {
			if os.Getenv(d.env) != "" {
				continue
			}
			base := os.Getenv(d.xdg)
			if base == "" {
				if operatorHome == "" {
					continue
				}
				base = filepath.Join(operatorHome, d.rel)
			}
			os.Setenv(d.env, filepath.Join(base, "mise"))
		}
	}
	// Resolved, because AbbrevHome is a string prefix test and macOS hands
	// out a temp dir behind a symlink: MkdirTemp returns /var/folders/…,
	// every path a test derives from a real tree resolves to
	// /private/var/folders/…, and the prefix never matches. Every pin whose
	// subject is an AbbrevHome-d string then measures an absolute path where
	// the operator sees ~/…, on macOS only — ubuntu-latest, where /tmp is
	// not a link, is the sole reader of the real spelling, and it found one
	// the hard way (ranger-base-tiidc). Resolve once here, before anything
	// reads $HOME, so both platforms measure the same shape.
	if resolved, rerr := filepath.EvalSymlinks(home); rerr == nil {
		home = resolved
	}
	os.Setenv("HOME", home)
	// Exported, so a re-exec child adopts this home rather than cutting a
	// second one, and still knows whose home the operator's is.
	os.Setenv(envTestHome, home)
	os.Setenv(envTestOperatorHome, operatorHome)
	// GIT_CONFIG_GLOBAL goes with HOME, for the same reason. A claude seat
	// carries obdnk's pin (the OPERATOR's ~/.gitconfig) in its env, so a suite
	// run from one read the operator's global git config past the temp HOME,
	// and the git shim's hook-skip arm (ADR 0079) correctly judged every
	// shimmed commit as global scope moved off the launcher's (the temp
	// HOME's). Unset, not emptied: git reads an empty value as a file name.
	os.Unsetenv("GIT_CONFIG_GLOBAL")
	os.Setenv("RHQ_FAKE_HERDR", "1")
	os.Setenv(EnvPersona, "")
	// The CLI home overrides, taken out of force for the same reason HOME is
	// replaced: every locator that honours one reads the OPERATOR's live
	// store when the variable survives into the test binary, and the temp
	// HOME above no longer fences it off. This box exports CLAUDE_CONFIG_DIR
	// and CLAUDE_SECURESTORAGE_CONFIG_DIR from a managed-settings file on
	// every launch; the first once had the cost tests walking
	// ~/.claude/projects (ranger-base-yqdov), and the second — which this
	// fence used to miss, because it named three variables by hand and the
	// resolver honours four — had the package reading the operator's live
	// credential store (ranger-base-u3kft: two tests red in every arm on
	// this box, invisible on CI, which exports neither).
	//
	// So the list is no longer spelled here (ranger-base-vxir7).
	// FenceCLIHomes (clihomefence.go) UNSETS every name the resolvers
	// themselves honour — never "", which for CLAUDE_SECURESTORAGE_CONFIG_DIR
	// is a third state that shadows CLAUDE_CONFIG_DIR — and then ASKS the
	// resolvers: an answer outside this temp HOME stops the binary here,
	// naming the resolver and the variable NAMES in force. That catches the
	// variable no list knows about, too. A test that means to move one sets
	// it with t.Setenv, exactly as the $CODEX_HOME/$GROK_HOME cost tests
	// already do. Not a panic, unlike the other two binaries: a panic here
	// would leave the temp HOME this process just made (ranger-base-32bdv).
	if err := FenceCLIHomes(home, nil); err != nil {
		fmt.Fprintf(os.Stderr, "posse test: %v\n", err)
		if ownHome {
			removeTestHome(home)
		}
		os.Exit(1)
	}
	// AND THE CACHE ROOT, which the home pin above does NOT fence and which
	// FenceCLIHomes is not about (ranger-base-5ed71 found it, ranger-base-h3n11
	// fenced it). posseCacheDir (suitelock.go) reads $XDG_CACHE_HOME AHEAD of
	// $HOME, so on a seat or a CI leg whose environment exports it, every store
	// that resolver serves was the real box-wide one and not this temp HOME's:
	// the suite slots, the upgrade lock, bdWriteLockDir, the hook-sightings
	// records G12's third source reads, the plan-usage snapshot. Unset on THIS
	// box today, which is the only reason the shipped resolution landed under
	// the temp HOME at all — the ranger-base-m33n5 tmpdir class in a different
	// variable, green where it is written and red where nobody is watching.
	//
	// MEASURED 2026-12-27, linux, pre-built arm-1 binary: with XDG_CACHE_HOME
	// pointed at a store holding one hook-sighting record, a sweep pin whose App
	// carried no HookSightingsDir seam read that record and reddened; with it
	// unset, green 5 for 5.
	//
	// NO ROWS: this binary has already replaced $HOME with the temp home, so
	// unsetting the overrides is the whole of the fence and every store falls
	// to `<home>/.cache/posse`. Then FenceCacheHome ASKS the resolvers and
	// stops the binary on an answer outside the home, FenceCLIHomes' second
	// half and for its reason — a sixth store, or a new input to one of the
	// five, is caught by the code and not by this comment. The per-test seams
	// stay what they were and are still the right thing for a test that means
	// its OWN store (`hermetic()` for HookSightingsDir, t.Setenv for the rest:
	// hooksighting_qa_test.go, bdgatesfreepath_test.go).
	//
	// AFTER THE MISE BLOCK, and that order is load-bearing: MISE_CACHE_DIR is
	// DERIVED from $XDG_CACHE_HOME up there so mise finds the operator's real
	// installs, and a fence that ran first would hand it a temp home to
	// re-download a toolchain into (ranger-base-32bdv).
	if err := FenceCacheHome(home, nil); err != nil {
		fmt.Fprintf(os.Stderr, "posse test: %v\n", err)
		if ownHome {
			removeTestHome(home)
		}
		os.Exit(1)
	}
	// AND A CODEX CREDENTIAL, which is a fixture and not a fence.
	//
	// codexSigninProbe (interstitial.go, ranger-base-d1r4x) reads whether
	// THIS box can authenticate codex, and the temp HOME above has no
	// ~/.codex/auth.json — a fact every dispatch test that uses the codex
	// built-in as a hermetic stand-in (ranger-base-9mz: the shipped adapter
	// posse cannot price) never asked about, and now reads as "cannot
	// authenticate" on this box or CI alike (ranger-base-khpbx: n=0 across
	// every such test, all package-wide since HOME above is one temp dir
	// for the whole binary). Plant a credential once, here, before any
	// test runs — never per test, since t.Setenv panics on a parallel test
	// and nearly every test in this package is one. A test that means to
	// exercise the sign-in screen itself points CODEX_HOME at its own dir
	// (runtimecheck_test.go, TestCodexSigninProbeReadsCredentialPresence;
	// interstitial_qa_test.go isolates the same way for the update-menu
	// entry).
	//
	// "ONCE" IS THE CREATOR'S, and that is load-bearing now that the home is
	// shared (ranger-base-32bdv). os.WriteFile truncates before it writes, so
	// two adopting children starting together would leave a third reader —
	// codexSigninProbe is one — seeing a 0-byte file where it expects `{}`,
	// and the probe would read "cannot authenticate" for reasons no test
	// names. Per-process temp homes hid that by construction; this guard is
	// what replaces them. The creator plants it before it starts any test, so
	// a child cannot arrive before the fixture does.
	if ownHome {
		if err := os.MkdirAll(filepath.Join(home, ".codex"), 0o755); err != nil {
			fmt.Fprintf(os.Stderr, "posse test: codex home: %v\n", err)
			removeTestHome(home)
			os.Exit(1)
		}
		if err := os.WriteFile(filepath.Join(home, ".codex", "auth.json"), []byte("{}"), 0o644); err != nil {
			fmt.Fprintf(os.Stderr, "posse test: codex auth fixture: %v\n", err)
			removeTestHome(home)
			os.Exit(1)
		}
		// AND THE GIT-GLOBAL SNAPSHOT, once, for the reason the codex
		// credential gives and for one of its own (ranger-base-nycra).
		//
		// The GIT_CONFIG_GLOBAL row obdnk pins is not a constant: it is the
		// read-only snapshot of this HOME's global file when one is on disk
		// and verifies, and the operator's own file when none is
		// (gitGlobalPinValue, ranger-base-161t2). A LAUNCH prepares that
		// snapshot before it renders the line, and a reader never writes one
		// — so the row every pin reader in this binary sees is a fact about
		// the temp HOME's disk, and the paragraph above claiming "nothing
		// under it is shared state a test can see" was wrong about exactly
		// this file.
		//
		// MEASURED 2026-11-20/21 (ranger-base-hgcmw, then this bead): two
		// PARALLEL tests call PrepareGitGlobalSnapshot() under this HOME
		// (TestQATheInletPinCoversTheGitConfigFamilyOrSaysWhyNot,
		// TestQAInletPinCarriesEveryMeasuredNameAtItsMeasuredValue), so the
		// row flipped from `<temphome>/.gitconfig` to the snapshot path
		// mid-batch, and the three tests that compare a RENDERED launch line
		// against a payload from a SECOND pin read straddled the flip:
		// TestQAFleetLaunchLineDisablesAutoMemory, TestLegacyAgentUnchanged
		// and TestFleetSettingsSurviveRendering, 2/20 runs red over the four
		// of them on this box, 0/20 with the two prepares left out. The red
		// names the launch line and the whole payload with one token
		// different, so it reads as a launch-line defect and sends the next
		// reader to the template; it cost two full arm-3 runs on hgcmw.
		//
		// So the binary starts in the state a launch leaves behind, before
		// any test runs: prepared once here, the two parallel prepares are
		// byte-identical no-ops and move nothing. Fixtures that mean to grade
		// the UNPREPARED row cut their own HOME (globalScopeFixture) and are
		// untouched. The CREATOR's, like the credential above — a re-exec
		// child adopts the prepared snapshot with the home, and a child that
		// re-derived it would pay a `git var` exec to learn what is already
		// on disk.
		//
		// Not fatal, and that is deliberate: a box that cannot snapshot (a
		// global file with an [include] section, two global files) renders
		// the fallback for EVERY read, which is stable too, and is a state
		// the degraded-path pins already grade. The line says so where a
		// reader of a degraded row would look for it.
		if err := PrepareGitGlobalSnapshot(); err != nil {
			fmt.Fprintf(os.Stderr, "posse test: no git-global snapshot under %s (%v): every GIT_CONFIG_GLOBAL row this binary renders is the fallback (ranger-base-nycra)\n", home, err)
		}
	}
	// GIT_EXTERNAL_DIFF, UNSET and not emptied — emptying it is the defect.
	// posse's own inlet pin used to export this variable as the EMPTY STRING
	// in every pinned seat, which is how the defect reached the suite; the
	// row came out on ranger-base-888fv and no posse seat sets it now. This
	// unset stays anyway, and it is not vestigial: the operator's own
	// gitconfig or environment can still carry the name (it is an OPEN inlet
	// since the drop), git reads set-but-empty as an
	// external diff command of "" and dies trying to exec it, and this
	// package's fixtures shell out to a real `git diff` dozens of times to
	// witness what git itself does with a file. Those are FIXTURE PREMISES,
	// not claims about ext-diff: they were reporting a rig failure for a
	// variable the operator's launcher happened to carry, so eight tests
	// red and `make test` exits 2 for every pinned seat (ranger-base-xw51s).
	// Scrubbed here for the same reason as the three above — the operator's
	// live environment is not an input to this binary — and here rather than
	// on ~60 call sites so the next `git diff` a fixture adds is covered by
	// construction. It does NOT hide the two PRODUCT sites this bead fixed:
	// their pins plant `diff.external` in the fixture repo's own config,
	// which is git's other spelling of the same setting and is not env at
	// all (extdiff_qa_test.go, ARMs 1-3).
	os.Unsetenv("GIT_EXTERNAL_DIFF")
	// The cold-first-exec injector, installed only under
	// POSSE_COLD_EXEC_DELAY — which is to say only under `make
	// coldexec-check` (ADR 0085 D3/D6). This is the one assignment of
	// coldExecRewrite in the tree; a shipped binary never reaches it.
	// coldexec_test.go carries the mechanism and the argument.
	coldExec := coldExecInstall()
	code := m.Run()
	coldExec.report()
	// THE WALL FIXTURES' ABSTENTIONS, counted during the run and answered
	// here (ranger-base-ydw7p, wall_helpers_test.go). A test that could not
	// cut a fixture root outside every blanket temp grant measured NOTHING,
	// and until this arm a run full of them exited 0 and printed `ok` — the
	// state ranger-base-oejcn verified a wall fix in. The status is what
	// carries it, because a passing package's stderr is discarded by `go
	// test` without -v (MEASURED; the helper's comment has the reading).
	//
	// THE CREATOR'S, like the removal below: a re-exec child of this binary
	// runs one named test and is killed by the parent that needed it
	// (ranger-base-32bdv), so an exit status this arm moved there would be
	// read as that child's own answer by the test waiting on it.
	if ownHome {
		if next, line := wallUngrantedReport(code); line != "" {
			fmt.Fprintln(os.Stderr, line)
			code = next
		}
		removeTestHome(home)
	}
	os.Exit(code)
}

// removeTestHome takes the temp HOME down and SAYS SO when it cannot
// (ranger-base-vw1cp). It replaces a bare `os.RemoveAll(home)` whose error was
// discarded, on the one path that reached it: the two setup failures above had
// already made the directory and then exited without it, and a RemoveAll that
// fails for any reason — a read-only dir inside, a path the sandbox will not
// unlink — left a tree behind that no later run and no reader could attribute
// to anything.
//
// ALL THREE CALL SITES SIT UNDER ownHome, because removal is the CREATOR's
// (ranger-base-32bdv, met in the merge-back): an adopting child shares the
// parent's home and must not take it down while the parent is still running
// tests in it. The two setup failures above are inside the same guard for the
// same reason — the directory they are cleaning up is one this process made a
// few lines earlier.
//
// WHAT THIS DOES NOT FIX, measured, so nobody reads it as the whole answer
// (ranger-base-glogz). 427 abandoned /tmp/posse-testhome-* trees were counted
// on this box on 2026-11-11 — 5.2G of them two hours earlier, when
// ranger-base-vw1cp counted 425 — and they are not RemoveAll failures:
// MEASURED, a GREEN `go test -tags posse_arm2 ./internal/posse` leaves TWO
// behind, each holding this fixture and nothing else, because this package
// re-execs its own test binary and the holder children exist to be
// `child.Process.Kill()`ed — SIGKILL, which no handler here can see. The
// stderr line below is for the failures this process survives; the rest is a
// design question and has its own bead.
func removeTestHome(home string) {
	if err := os.RemoveAll(home); err != nil {
		fmt.Fprintf(os.Stderr, "posse test: temp HOME %s NOT removed: %v\n", home, err)
	}
}

// testHomeLock is the open file description that holds ADR 0089 D1's
// exclusive flock on this process's temp HOME. It is a PACKAGE var and not a
// local in TestMain for one reason: *os.File carries a finalizer that closes
// the fd when the value becomes unreachable, and a closed fd is a released
// lock. A local that nothing reads again is unreachable the moment m.Run is
// called, so the lock would be dropped by a GC cycle somewhere in the middle
// of the run rather than at death — the one failure this mechanism cannot
// have, because the release IS the death certificate.
//
// nil means this process does not hold the lock, which is three different
// facts: it is an adopting re-exec child (it made no dir), the open failed,
// or the flock failed. testHomeOwned is what separates the first from the
// other two, and a pin that wants to know whether D1 is in effect needs
// both.
var testHomeLock *os.File

// testHomeOwned is TestMain's ownHome, kept for the pins: true in the process
// that CREATED the temp HOME, false in every re-exec child that adopted it.
var testHomeOwned bool

// lockTestHome takes ADR 0089 D1's lock on the temp HOME this process just
// created, so that scripts/reap-test-tmp.sh can read a live run's dir as
// LIVE and not as collectable.
//
// WHY A LOCK AT ALL, when the reaper already scans /proc for anyone naming
// the dir. Because the scan cannot see US. MEASURED 2026-11-11 (ADR 0089,
// from ranger-base-glogz): Go's os.Setenv does not rewrite
// /proc/<pid>/environ, so the `HOME=` the reaper reads off this process is
// still the operator's; our cwd is the package dir; and before this function
// existed we held no fd on the dir either. A dry run against a live probe of
// exactly this shape, with the dir's mtime set back two hours, printed `live
// temp HOMEs seen: 0` and `collectable: 1 dirs`. The 60m grace was the whole
// of the protection, and an arm with `-timeout 60m` on a loaded box outlives
// it.
//
// The lock is on the DIRECTORY's own fd, not on a file inside it, so nothing
// appears under $HOME that a test could see. Go opens with O_CLOEXEC, so a
// re-exec child does not inherit it — which is correct: a child must not be
// able to keep its parent's home alive after the parent is gone, and the
// scan reaches children anyway (they were exec'd after the Setenv, so their
// environ really does name the dir).
//
// EVERY FAILURE IS SOFT. One stderr line and the run goes on: the dir is
// then exactly as protected as it was before this bead — by the scan and by
// the grace — and a suite that refused to run because a lock could not be
// taken would be a worse trade than the leak it was guarding.
//
// Through the package's own flock helper (launchlock.go) and not a bare
// syscall.Flock, which is what every other lock site here does: it carries
// the EINTR retry a Go process needs, because the runtime's own preemption
// signal lands on the call.
func lockTestHome(dir string) {
	f, err := os.Open(dir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "posse test: temp HOME %s NOT locked: %v\n", dir, err)
		return
	}
	if err := flock(f, syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		fmt.Fprintf(os.Stderr, "posse test: temp HOME %s NOT locked: %v\n", dir, err)
		f.Close()
		return
	}
	testHomeLock = f
}

// ─── the fake bd ─────────────────────────────────────────────────────────────

// fakeBd logs argv to bd-calls.log and serves `ready` from ./fake-ready.json
// in its working directory (bd is per-repo, so cwd is part of the contract).
// fakeGatedBd is the gates-dir `bd` shim TestMain dispatches to. It records
// that it ran at all (RHQ_FAKE_GATED_BD_MARK), then answers the way the real
// bd-write arm does when the store lock is already held: a refusal, never a
// pass-through.
//
// Two fixture simplifications, neither of them the subject: the store is
// handed over rather than resolved from the cwd (bdLineCensusHome, the real
// arm's route), because this pin is about WHICH binary posse execs and not
// about store resolution; and the wait is two seconds rather than
// BdWriteLockWait, so the arm that is red before ADR 0077 D3 costs the suite
// seconds instead of the thirty a live seat paid.
func fakeGatedBd(store string, args []string) int {
	if mark := os.Getenv("RHQ_FAKE_GATED_BD_MARK"); mark != "" {
		os.WriteFile(mark, []byte(strings.Join(args, " ")), 0o644)
	}
	lock, err := bdWriteLock(store, args, 2*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "refused by posse gate: %v\n", err)
		return 1
	}
	defer lock.Release()
	fmt.Println("{}")
	return 0
}

func fakeBd(args []string) int {
	f, _ := os.OpenFile(filepath.Join(fakeDir(), "bd-calls.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if f != nil {
		fmt.Fprintln(f, strings.Join(args, " "))
		f.Close()
	}
	sub := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--actor" {
			i++
			continue
		}
		if !strings.HasPrefix(args[i], "-") {
			sub = args[i]
			break
		}
	}
	// bd 0.49.1's THIRD failure shape, opt-in with a `fake-json-error`
	// marker: a --json verb that exits 1 having printed
	// `{"error": "..."}` on STDOUT with stderr empty (measured on `bd dep
	// list <missing-id> --json`, rangerhq-aas). A runner reading stderr
	// only sees nothing and quotes the exit status. The marker's contents
	// are the message, so a test can pin that its own sentence survives.
	if b, err := os.ReadFile("fake-json-error"); err == nil && hasArg(args, "--json") {
		msg := strings.TrimSpace(string(b))
		if msg == "" {
			msg = `resolving x: no issue found matching "x"`
		}
		enc, _ := json.Marshal(map[string]string{"error": msg})
		// A `fake-json-error-stderr` marker beside it fills the OTHER
		// channel too, which is the only fixture that can tell the two
		// precedences apart: with stdout alone, either order reads the
		// same sentence.
		if e, err := os.ReadFile("fake-json-error-stderr"); err == nil {
			fmt.Fprint(os.Stderr, strings.TrimSpace(string(e)))
		}
		fmt.Printf("%s\n", enc)
		return 1
	}
	// The same verb failing with a payload that is NOT that shape — a
	// plain listing on stdout, stderr empty — which must NOT be quoted at
	// the operator as if it were a reason.
	if _, err := os.Stat("fake-opaque-error"); err == nil && hasArg(args, "--json") {
		fmt.Print(`[{"id":"a-1","title":"one"}]`)
		return 1
	}
	switch sub {
	case "ready":
		// ranger-base-p969: bd's own staleness refusal, exactly as it reads
		// in the wild — a --no-daemon reader that finds issues.jsonl newer
		// than the database it resolved to. `run` treats this one message
		// as self-healing (beads.go): import once, retry once. The marker
		// fails every call until the "sync" case below clears it, so a test
		// can tell "healed on retry" from "served straight through" apart.
		// A marker holding "keep" is left alone by that clear, for the test
		// that wants the retry to fail too.
		if _, err := os.Stat("fake-ready-stale"); err == nil {
			fmt.Fprint(os.Stderr, "Database out of sync with JSONL. Run 'bd sync --import-only' to fix.")
			return 1
		}
		// The scan failing the way it fails in the wild: bd exits non-zero
		// with a word on stderr, and the repo's queue is unknown, not empty
		// (rangerhq-llse).
		if _, err := os.Stat("fake-ready-fail"); err == nil {
			fmt.Fprint(os.Stderr, "database is locked")
			return 1
		}
		if b, err := os.ReadFile("fake-ready.json"); err == nil {
			// THREE filters, composed, the way the `list` case composes its
			// own — and the order is the contract: the state overlay first,
			// so a claim this pass made is what the status filter reads
			// (ranger-base-bknod).
			fmt.Print(fakeBdReadyOpenOnly(fakeBdReadyDropClosed(fakeBdApplyState(string(b)))))
		} else {
			fmt.Print("[]")
		}
		// fake-ready-next.json (file) is the SECOND answer, swapped in once
		// the first has been served: a queue that MOVES between two calls of
		// one Run — a bead closed and dropped, a bead filed since. Real bd's
		// does; this fixture's never did, and a canned list that answers
		// every call the same made every mid-Run behaviour untestable
		// (ranger-base-t8tq). One swap, no counter, no clock.
		if _, err := os.Stat("fake-ready-next.json"); err == nil {
			os.Rename("fake-ready-next.json", "fake-ready.json")
		}
		return 0
	case "list":
		// One verb, three queries. `--status in_progress` is the claimed
		// list every caller before the governance surface meant by "list",
		// so it keeps fake-list.json; `--label-any` is G3's question/risk
		// query and gets its OWN file with an empty default, because
		// falling back to fake-list.json would make every fixture in the
		// suite grow question beads it never declared.
		//
		// A create DOES land in the labeled listing though — real bd would
		// answer a label query with the bead it just filed, and a dedupe
		// that reads that query back (settleopen.go) is only pinnable
		// against a fake that does. The labels asked for are honoured, so
		// a create in another lane is not mistaken for a question.
		// The `list` mirror of fake-ready-fail: a repo that RESOLVES but
		// whose bd call fails (a locked database, a repo with no bd init).
		// UnresolvedDirs cannot see this one, so it is the shape a caller
		// that folds a failed scan into an empty result gets wrong silently
		// (ranger-base-ynim).
		if _, err := os.Stat("fake-list-fail"); err == nil {
			fmt.Fprint(os.Stderr, "database is locked")
			return 1
		}
		file, want, status := "fake-list.json", "", ""
		for i, a := range args {
			if a == "--label-any" {
				file = "fake-list-labeled.json"
				if i+1 < len(args) {
					want = args[i+1]
				}
			}
			if (a == "--status" || a == "-s") && i+1 < len(args) {
				status = args[i+1]
			}
		}
		body := "[]"
		if b, err := os.ReadFile(file); err == nil {
			body = string(b)
		}
		if want != "" {
			body = fakeBdFilterLabels(body, want)
		}
		// `--status` is honoured rather than ignored, because a caller that
		// reaches for it is NARROWING and a fake that serves the same rows
		// either way cannot show the narrowing (ranger-base-bwrp8). bd's
		// statuses are open, in_progress, blocked, deferred and closed, so
		// `--status open` is not "not closed": it drops the in_progress row
		// too, which is the wrong fix for a store class that lists closed
		// beads and the mutant OpenLabeledAny's pin has to kill.
		if status != "" {
			body = fakeBdFilterStatus(body, status)
		}
		// `--all` is real bd's own switch — "Show all issues including
		// closed (overrides default filter)" — and WITHOUT it a closed row
		// is not in the answer. The fake used to serve its files whole,
		// which made every open-vs-all distinction untestable: a dedupe
		// that reads only open beads and one that reads closed ones too
		// behaved identically against it, and that is exactly the defect
		// ranger-base-j8qmj is about (the merge-back handoff re-filed a
		// block that was closed do-not-land, every pass).
		// …unless a `fake-list-keep-closed` marker says this store is the
		// OTHER class. Measured 2026-09-04 on bd 0.50.3 (ranger-base-x9e34,
		// ciwatch_live_test.go): the shop's SQLite store drops closed rows
		// from `list --label-any` and the `no-db: true` JSONL store
		// `bd init` writes today keeps them — 391 of 396 `-l qa` beads are
		// closed and the SQLite store answers with 5. A dedupe that adopts
		// a closed bead never files again, and without this marker that
		// mutant survives every hermetic pin in the package.
		// An explicit `--status` is its own filter and overrides the
		// default one, `--all`'s way: measured on bd 0.50.3, `list
		// --label-any qa --status closed` answers with 397 closed rows on a
		// store whose bare `--label-any qa` answers with 5.
		if !hasArg(args, "--all") && status == "" {
			if _, err := os.Stat("fake-list-keep-closed"); err != nil {
				body = fakeBdDropClosed(body)
			}
		}
		fmt.Print(body)
		return 0
	case "blocked": // blocked --json → fake-blocked.json (the whole graph, one call)
		// The same shape fake-ready-fail gives `ready`, because Bd.Ready now
		// asks both questions and a store that cannot answer the second has
		// an unknown queue, not a ready one (ranger-base-lpz0o).
		if _, err := os.Stat("fake-blocked-fail"); err == nil {
			fmt.Fprint(os.Stderr, "database is locked")
			return 1
		}
		if b, err := os.ReadFile("fake-blocked.json"); err == nil {
			fmt.Print(string(b))
		} else {
			fmt.Print("[]")
		}
		return 0
	case "info":
		// ADR 0071's discriminator: bd's own issue_count, which every list
		// reader asks when its list came back EMPTY — because on the pinned
		// 0.50.3 a zero-row database over a census holding rows answers
		// every --json read verb with `[]`, exit 0, both streams empty.
		//
		// Served from ./fake-info.json so a fixture can say 0 (the
		// zero-row database) — and, with no such file, `{"issue_count": 1}`,
		// so every fixture written before this existed keeps meaning what
		// it meant: a genuinely empty queue, not an unreadable store. A
		// fixture repo with no .beads/issues.jsonl never reaches this case
		// at all, which is the cheapest-first order of the check itself.
		body := `{"issue_count": 1}`
		if b, err := os.ReadFile("fake-info.json"); err == nil {
			body = strings.TrimSpace(string(b))
		}
		fmt.Print(body)
		// bd's --json error shape, which is how a store that cannot answer
		// the count at all answers: an `error` key on STDOUT with exit 1
		// and stderr empty (rangerhq-aas, the marker at the head of this
		// fake). Held here too, keyed off the payload rather than a second
		// marker file, so one fixture spells both "bd holds zero" and "bd
		// could not say" — the two the check must never collapse.
		var probe map[string]json.RawMessage
		if json.Unmarshal([]byte(body), &probe) == nil {
			if _, bad := probe["error"]; bad {
				return 1
			}
		}
		return 0
	case "dep": // dep list <id> [--direction=up] --json → fake-deps.json / fake-dependents.json
		// `dep add <id> <blocker>` writes the edge into the same file the
		// list serves, because the caller that files one reads the graph
		// back rather than trusting the exit code (Bd.DepAdd), and a fake
		// that forgets the edge would make that read a false negative.
		for i, a := range args {
			if a == "add" && i+2 < len(args) {
				id, blocker := args[i+1], args[i+2]
				// bd's cycle rule as a SQLite beads.db enforces it — the
				// operator's queue, which is the store this fake models. It
				// spans every dependency type rather than only `blocks`
				// (ranger-base-23oo, measured): if the blocker already
				// carries an edge back to the issue — a `discovered-from`
				// written by the create that filed it, say — this add
				// closes a cycle and that store refuses it, exit 1. A fake
				// that granted it would let the suite pin a block real bd
				// will never make, which is exactly what ten green pins did.
				//
				// A `no-db: true` store ACCEPTS the same add and then keeps
				// the issue in `bd ready` while listing it in `bd blocked`
				// (ranger-base-lpz0o). The fake stays on the loud shape
				// because that is the live queue's, and the silent one is
				// covered where it bites: Bd.Ready subtracts `bd blocked`,
				// pinned in readyblocked_test.go off `fake-blocked.json`.
				if fakeBdReaches(blocker, id) {
					fmt.Fprintf(os.Stderr, "Error: cannot add dependency: would create a cycle (%s → %s → ... → %s)\n", id, blocker, id)
					return 1
				}
				// A `fake-dep-add-fail` marker is bd's own worst shape,
				// opt-in: exit 0 with nothing wrong on the wire and no edge
				// in the graph (the muoo class). It is what makes a caller
				// that reads the graph back distinguishable from one that
				// trusts the status.
				if _, err := os.Stat("fake-dep-add-fail"); err != nil {
					fakeBdAddDep(blocker)
					fakeBdAddEdge(id, blocker)
				}
				fmt.Print("{}")
				return 0
			}
		}
		// `fake-dep-list-fail` is the read half failing on its own — ADR
		// 0073 B3's Bd.DepAdd re-reads the graph after its own add, and a
		// caller must be able to tell "the add worked but the confirming
		// read could not run" (BdWriteUnverifiedError) from either arm
		// succeeding.
		if _, err := os.Stat("fake-dep-list-fail"); err == nil {
			fmt.Fprint(os.Stderr, "database is locked")
			return 1
		}
		file := "fake-deps.json"
		for _, a := range args {
			if a == "--direction=up" {
				file = "fake-dependents.json"
			}
		}
		// PER ISSUE, where a fixture asked for it (ranger-base-ewnas). The
		// two files above are per REPO — enough for a caller asking about
		// the one bead it just filed against, and wrong for a caller that
		// walks a CHAIN: verifyChainRounds asks `dep list` once per hop,
		// and one answer for every id makes hop 2 a repeat of hop 1 rather
		// than the parent's own parents. `fake-deps.<id>.json` is that id's
		// own answer and nothing else's; absent, the per-repo file stands,
		// so every fixture written before this reads exactly as it did.
		//
		// Written by hand only. `dep add` still writes the per-repo file
		// (fakeBdAddDep), so a test that seeds a per-issue answer for a
		// bead and then adds an edge to that same bead would not see it —
		// no caller does both, and the add's own pin reads the per-repo
		// file it writes.
		if id := bdFakeDepSubject(args); id != "" {
			if per := strings.TrimSuffix(file, ".json") + "." + id + ".json"; fileExists(per) {
				file = per
			}
		}
		if b, err := os.ReadFile(file); err == nil {
			fmt.Print(string(b))
		} else {
			fmt.Print("[]")
		}
		return 0
	case "create": // create <title> … --json → a fresh id, counted per fake dir
		id := fakeBdNextID()
		// bd's OTHER failure, and the one the poisoned shape must be told
		// apart from: the create fails having committed NOTHING, so the
		// handoff really does not exist and a caller that reads the graph
		// back must still say so.
		if _, err := os.Stat("fake-create-hard-fail"); err == nil {
			fmt.Fprint(os.Stderr, "Error: database is locked")
			return 1
		}
		// bd 0.49.1's non-atomic create (ranger-base-muoo), opt-in with a
		// fake-create-fail marker: against a parent whose dependency closure
		// is tangled the daemon COMMITS the issue and then outruns the
		// client's 30s socket read timeout, so bd exits 1, prints no id, and
		// the --deps edge never lands. The issue still shows up in the next
		// `bd list`, because in the wild it does — that is the whole reason
		// the flood was invisible to a dedupe that reads the edge.
		// An EMPTY marker poisons every create; a marker holding parent ids,
		// one per line, poisons only the creates whose `--deps` names one —
		// which is the shape the incident actually had. bd's timeout is
		// deterministic PER PARENT (it is the parent's dependency closure the
		// daemon walks), so a real pass files some closes and orphans others,
		// and only a mixed listing can pin that one poisoned close does not
		// cost the healthy ones their handoff.
		if fakeBdCreatePoisoned(args) {
			// The issue commits and the `--deps` edge does NOT — that is the
			// whole shape — so nothing goes into the graph here.
			fakeBdAppendCreated(id, args)
			fmt.Fprint(os.Stderr, "Error: failed to read response: read unix ->bd.sock: i/o timeout")
			return 1
		}
		// A create that SUCCEEDS lands in the store too — the next `bd list
		// --all` sees it, which is how a verify bead filed on one pass
		// dedupes the next one while the watermark still holds its close in
		// view (ranger-base-muoo).
		fakeBdAppendCreated(id, args)
		fakeBdRecordCreateDeps(id, args)
		fmt.Printf(`{"id":%q,"title":"created"}`, id)
		return 0
	case "comments": // comments <id> --json → fake-comments.json; comments add appends to it
		// `comments add` carries no --json, so neither failure marker above
		// reaches it — and a caller that must not act on a comment it could
		// not write (ci-watch closes a bead only after saying why,
		// ciwatch.go) is untestable without one of its own.
		if b, err := os.ReadFile("fake-comment-fail"); err == nil && hasArg(args, "add") {
			msg := strings.TrimSpace(string(b))
			if msg == "" {
				msg = "database is locked"
			}
			fmt.Fprint(os.Stderr, msg)
			return 1
		}
		// An added comment is READ BACK, because the settle-open count is a
		// comment the harness wrote on an earlier pass (settleopen.go) and
		// a fake that dropped it would make every pass look like the first.
		for i, a := range args {
			if a == "add" && i+2 < len(args) {
				// `fake-comment-lost` is ADR 0073's shape for this verb too:
				// exit 0, nothing wrong on the wire, and the comment never
				// actually lands — opt-in so Bd.Comment's read-back has
				// something to disagree with.
				if _, err := os.Stat("fake-comment-lost"); err != nil {
					actor, _ := fakeBdFlag(args, "--actor")
					fakeBdAddComment(args[i+1], args[i+2], actor)
				}
				fmt.Print("{}")
				return 0
			}
		}
		// `fake-comments-read-fail` fails the LIST half on its own — ADR
		// 0073 B3's Bd.Comment re-reads the comments after its own add
		// succeeds, and `fake-comment-fail` above only reaches the add.
		if _, err := os.Stat("fake-comments-read-fail"); err == nil {
			fmt.Fprint(os.Stderr, "database is locked")
			return 1
		}
		if b, err := os.ReadFile("fake-comments.json"); err == nil {
			fmt.Print(fakeBdCommentsFor(string(b), fakeBdID(args, "comments")))
		} else {
			fmt.Print("[]")
		}
		return 0
	case "show":
		// `fake-show-fail` is the read-back's own failure arm (ADR 0073 B3):
		// every write method below calls Show (or Comments/DepList) after
		// its own write succeeds, and a caller must be able to tell "the
		// write may have landed but the confirming read could not run"
		// (BdWriteUnverifiedError) from a read that ran and disagreed.
		if _, err := os.Stat("fake-show-fail"); err == nil {
			fmt.Fprint(os.Stderr, "database is locked")
			return 1
		}
		// ADR 0073 B3: Bd.Create and Bd.SetDescription now read a bead back
		// through Show to confirm what they just wrote, and fake-list.json
		// is where fakeBdAppendCreated and fakeBdSetDescription already keep
		// that content — title, description, status — for exactly this id.
		// A fixture that never bothered with fake-show.json (most of the
		// suite, pre-dating B3) still gets an honest answer rather than the
		// fakeBdState fallback's hardcoded "t" title, which the fallback
		// below is kept for: ids like a claim's or an unclaim's that were
		// never created through this fake at all.
		// fake-show.json answers only the ids it NAMES (ADR 0073 B3, caught
		// building this fallback): a fixture that files it to answer about
		// one bead — or, as most of the suite's `qaRepo`/`claimedRepo` calls
		// do, files a single unrelated placeholder row just so the file
		// exists — must not turn every OTHER id's `show` into "no issue in
		// response". Falling through below is exactly what happens when the
		// file is absent; a present file that is silent about this id is the
		// same case, not a different one.
		id := fakeBdID(args, "show")
		row := ""
		if b, err := os.ReadFile("fake-show.json"); err == nil {
			if r := fakeBdShowByID(string(b), id); r != "[]" {
				row = r
			}
		}
		if row == "" {
			row = fakeBdListRow("fake-list.json", id)
		}
		if row != "" {
			fmt.Print(row)
		} else if st, ok := fakeBdState()[id]; ok {
			fmt.Printf(`[{"id":%q,"title":"t","status":%q,"assignee":%q}]`, st.ID, st.Status, st.assignee())
		} else {
			fmt.Print("[]")
		}
		return 0
	case "update":
		return fakeBdUpdate(args)
	case "close":
		// A closed bead LEAVES the open listings, because that is what real
		// bd does and because a dedupe that reads `bd list --label-any`
		// back is only pinnable against a fake that does (the rule
		// fakeBdAppendCreated already keeps for create). Without it a
		// mechanism that closes its own bead and one that merely says it
		// did are indistinguishable — and ci-watch closes the bead it filed
		// (ciwatch.go), so the file-close-file cycle would have been
		// untestable.
		//
		// The WRITE follows the prefix, not only the answer
		// (ranger-base-s92di): resolved and marked closed in the store
		// BEFORE fake-close-answer.json is consulted, so that marker fakes
		// only what bd ECHOES on the wire — never whether the close itself
		// landed. A guard that PREVENTS the wrong close and a guard that
		// merely reports it afterwards are otherwise indistinguishable,
		// which is exactly what the codex review said the old pin proved;
		// and a caller's own read-back (ADR 0073 D3's Bd.Close) must see
		// the real close on the id actually asked for even when this
		// marker prints a deliberately wrong echo for a different pin.
		id := fakeBdResolvePrefix(fakeBdID(args, "close"))
		// `fake-close-lost` is ADR 0073's own shape (the rig: exit 0 with
		// the closed issue echoed back, and the store never moved) — opt-in
		// so Bd.Close's read-back has something to disagree with.
		if _, err := os.Stat("fake-close-lost"); err != nil {
			fakeBdMarkClosed(id)
		}
		// fake-close-answer.json overrides the id it answers about,
		// regardless of the id asked for — the fake's own version of the
		// prefix resolution ranger-base-n7lod measured live for `bd close`
		// (`show`'s fake-show.json is the same shape).
		if b, err := os.ReadFile("fake-close-answer.json"); err == nil {
			fmt.Print(string(b))
			return 0
		}
		fmt.Printf(`[{"id":%q,"status":"closed"}]`, id)
		return 0
	case "sync":
		// The launcher's pre-commit export (ADR 0015 §4, queuejsonl.go).
		// bd owns the export; what a test can pin is that posse asked for
		// the git-free form, and bd-calls.log above is where it reads that.
		//
		// ranger-base-p969's self-heal import: `--import-only` clears the
		// "ready" case's stale marker so the retry it provokes succeeds,
		// unless the marker itself says "keep" — the fixture for a db that
		// is still out of sync after the import bd actually ran.
		if hasArg(args, "--import-only") {
			if b, err := os.ReadFile("fake-ready-stale"); err == nil && strings.TrimSpace(string(b)) != "keep" {
				os.Remove("fake-ready-stale")
			}
		}
		return 0
	}
	fmt.Fprintf(os.Stderr, "fake bd: unhandled %s\n", strings.Join(args, " "))
	return 1
}

func hasArg(args []string, want string) bool {
	for _, a := range args {
		if a == want {
			return true
		}
	}
	return false
}

// fakeBdCreatePoisoned reports whether this `bd create` is one the
// fake-create-fail marker says must time out after committing the issue. An
// empty marker means every create; a marker listing parent ids (one per
// line, blanks and `#` comments ignored) means only the creates whose
// `--deps` names one of them.
func fakeBdCreatePoisoned(args []string) bool {
	b, err := os.ReadFile("fake-create-fail")
	if err != nil {
		return false
	}
	var want []string
	for _, l := range strings.Split(string(b), "\n") {
		if l = strings.TrimSpace(l); l != "" && !strings.HasPrefix(l, "#") {
			want = append(want, l)
		}
	}
	if len(want) == 0 {
		return true
	}
	deps, _ := fakeBdFlag(args, "--deps")
	for _, d := range strings.Split(deps, ",") {
		if i := strings.Index(d, ":"); i >= 0 {
			d = d[i+1:]
		}
		for _, w := range want {
			if strings.TrimSpace(d) == w {
				return true
			}
		}
	}
	return false
}

// fakeBdAppendCreated puts the issue bd just committed into fake-list.json,
// so the next pass's `bd list --all` sees it the way it would see a real one.
func fakeBdAppendCreated(id string, args []string) {
	flag := func(name string) string {
		for i, a := range args {
			if a == name && i+1 < len(args) {
				return args[i+1]
			}
		}
		return ""
	}
	title := ""
	for i := 0; i < len(args); i++ {
		if args[i] == "--actor" {
			i++
			continue
		}
		if args[i] == "create" && i+1 < len(args) {
			title = args[i+1]
			break
		}
	}
	var list []map[string]any
	if b, err := os.ReadFile("fake-list.json"); err == nil {
		json.Unmarshal(b, &list)
	}
	row := map[string]any{
		"id": id, "title": title, "description": flag("-d"),
		"status": "open", "labels": strings.Split(flag("-l"), ","),
		// created_at, because real bd stamps one and a caller that ORDERS
		// the beads it reads back cannot be pinned against a fake that
		// leaves them all at the zero time — every such row sorts equal, so
		// the assertion holds whichever way the comparison points
		// (ranger-base-x9e34: ci-watch walks its candidates newest first,
		// and a green pass stops at the newest). Nanoseconds, so two
		// creates inside one test are ordered rather than tied; real bd's
		// own stamp is microseconds.
		"created_at": time.Now().Format(time.RFC3339Nano),
	}
	list = append(list, row)
	if b, err := json.Marshal(list); err == nil {
		os.WriteFile("fake-list.json", b, 0o644)
	}
	// And in the labeled listing, which `--label-any` filters: real bd
	// answers a label query with the bead it just filed, and a dedupe that
	// reads that query back is only pinnable against a fake that does.
	var labeled []map[string]any
	if b, err := os.ReadFile("fake-list-labeled.json"); err == nil {
		json.Unmarshal(b, &labeled)
	}
	labeled = append(labeled, row)
	if b, err := json.Marshal(labeled); err == nil {
		os.WriteFile("fake-list-labeled.json", b, 0o644)
	}
	// And in fake-show.json, but ONLY when a fixture already set one up
	// (ADR 0073 B3): Bd.Create reads the id it just filed back through
	// Show, and a test that pins an explicit `show` fixture for ITS OWN
	// ids — qaRepo's third argument, mainly — must still answer about one
	// this call just created, or that read-back fails on an id the fixture
	// never had reason to name. A test that sets no fake-show.json at all
	// keeps getting fakeBdListRow's fallback instead (the `show` case),
	// which is exactly the fixture shape the suite had before B3 existed —
	// creating this file out of nothing here would hide a DIFFERENT id's
	// intended fall-through to fakeBdState elsewhere in the same test.
	if b, err := os.ReadFile("fake-show.json"); err == nil {
		var shown []map[string]any
		if json.Unmarshal(b, &shown) == nil {
			shown = append(shown, row)
			if nb, err := json.Marshal(shown); err == nil {
				os.WriteFile("fake-show.json", nb, 0o644)
			}
		}
	}
}

// fakeBdNextID hands out q-1, q-2, … so a test can assert on the id the
// harness comments back onto the closed bead.
// fakeBdFilterLabels keeps the issues carrying at least one of a comma-list
// of labels — `bd list --label-any`'s own contract, which the fake needs
// once creates land in the labeled listing.
func fakeBdFilterLabels(body, labels string) string {
	var list []map[string]any
	if json.Unmarshal([]byte(body), &list) != nil {
		return body
	}
	want := map[string]bool{}
	for _, l := range strings.Split(labels, ",") {
		want[strings.TrimSpace(l)] = true
	}
	kept := []map[string]any{}
	for _, is := range list {
		ls, _ := is["labels"].([]any)
		for _, l := range ls {
			if s, ok := l.(string); ok && want[s] {
				kept = append(kept, is)
				break
			}
		}
	}
	b, err := json.Marshal(kept)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// fakeBdMarkClosed sets a row's status to closed in both listings the fake
// serves, so `bd list` without `--all` stops answering with it.
func fakeBdMarkClosed(id string) {
	if id == "" {
		return
	}
	// And in fakeBdState, which is `show`'s fallback when no fake-show.json
	// exists (ADR 0073 B3): Bd.Close now reads the bead back through Show
	// after bd's own close answer, and a fake that moved only the listing
	// files left that fallback answering whatever `update --claim` last
	// wrote — in_progress, forever — for a fixture that files no
	// fake-show.json of its own (TestBdClaimClose, measured building B3).
	st := fakeBdState()
	cur := st[id]
	cur.ID, cur.Status = id, "closed"
	st[id] = cur
	fakeBdSaveState(st)
	// fake-show.json is in the list because `bd show` is how a caller asks
	// whether one named bead survived a call (ranger-base-s92di); a fake
	// whose close moved the listings but not the row itself answered "open"
	// for a bead it had just closed. Rows the file does not name are left
	// alone, so a fixture with no such row is untouched.
	for _, f := range []string{"fake-list.json", "fake-list-labeled.json", "fake-show.json"} {
		var list []map[string]any
		b, err := os.ReadFile(f)
		if err != nil || json.Unmarshal(b, &list) != nil {
			continue
		}
		hit := false
		for _, is := range list {
			if s, _ := is["id"].(string); s == id {
				is["status"], hit = "closed", true
			}
		}
		if !hit {
			continue
		}
		if nb, err := json.Marshal(list); err == nil {
			os.WriteFile(f, nb, 0o644)
		}
	}
}

// fakeBdDropClosed is `bd list` WITHOUT `--all`: the closed rows are gone.
// Anything the fixture did not give a status is kept — a row that never
// said it was closed is not.
//
// ONE of a NAMED PAIR: fakeBdReadyDropClosed below is `ready`, and it is not
// a superset of this one to be consolidated into — see its comment for why
// the two questions are separate (ranger-base-pju9t). Deleting either leaves
// ITS OWN call site undefined and the package unbuildable — never the other's.
// Each name has exactly one caller (`grep -n fakeBd.*DropClosed` finds both),
// so there is no cross-reference to go looking for: cut this function and vet
// reports the `list` call site undefined; cut fakeBdReadyDropClosed and it
// reports the `ready` one. That is what 5b4e686 did to the `list` call site
// (`:245` at that commit) — restored by 6ecb521 (ranger-base-jzoci); this
// comment is the half of ranger-base-tenf5's fix that 6ecb521 did not carry,
// re-landed under ranger-base-d91mf and corrected under ranger-base-3fgmo.
//
// A comment is not a reader, and the FOLD this one argues against compiles:
// point `list` at fakeBdReadyDropClosed and the whole package still passed
// (internal/posse ok 668.961s, 0 FAIL, ranger-base-m4730). The reader is
// TestQAListAndReadyFakesAreNotOneFake.
func fakeBdDropClosed(body string) string {
	var list []map[string]any
	if json.Unmarshal([]byte(body), &list) != nil {
		return body
	}
	kept := []map[string]any{}
	for _, is := range list {
		if st, _ := is["status"].(string); st == "closed" {
			continue
		}
		kept = append(kept, is)
	}
	b, err := json.Marshal(kept)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// fakeBdShowByID narrows a fake-show.json body to the one entry `bd show`
// answers with — real bd's own one-item-array contract (beads.go's Bd.Show
// comment). A file holding several fixtures (one per id a test's Run
// touches, e.g. a-1 and a-2) answers each id with ITS OWN entry rather than
// always the array's first, which is what silently satisfied Bd.Show before
// ranger-base-cz2nw taught it to check.
//
// An id the file does not name resolves BY PREFIX, and only by prefix
// (fakeBdResolveIn) — then `[]`.
//
// It used to answer any unnamed id with the WHOLE BODY, which stood in for
// bd's prefix collision without needing a prefix. That was a store no bd can
// hold: `[{"id":"x"}]` is the idiom for "this fixture has nothing to show",
// and it made `bd show a-1` answer about `x`. Nothing read `show` for those
// ids, so the lie sat still — until the ranger-base-s92di preflight read it
// before every claim and, quite correctly, refused to write to a store
// saying a-1 is really x. Resolving by prefix keeps the quirk the guards
// exist to catch and drops the part that was never bd.
func fakeBdShowByID(body, id string) string {
	var list []map[string]any
	if json.Unmarshal([]byte(body), &list) != nil {
		return body
	}
	for _, is := range list {
		if got, _ := is["id"].(string); got == fakeBdResolveIn(list, id) {
			b, err := json.Marshal([]map[string]any{is})
			if err != nil {
				return body
			}
			return string(b)
		}
	}
	return "[]"
}

// fakeBdListRow finds a row by exact id in a `list`-shaped fixture file
// (fake-list.json), rendered as `bd show` would — a one-element array — or
// "" when the file is absent or holds no such row. No prefix resolution:
// that is fake-show.json's own job (fakeBdShowByID), and this is only the
// fallback for ids a test never bothered to put there (ADR 0073 B3's
// Create/SetDescription read-back, over the content fakeBdAppendCreated and
// fakeBdSetDescription already keep here).
func fakeBdListRow(file, id string) string {
	if id == "" {
		return ""
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	var list []map[string]any
	if json.Unmarshal(b, &list) != nil {
		return ""
	}
	for _, is := range list {
		if s, _ := is["id"].(string); s == id {
			if nb, err := json.Marshal([]map[string]any{is}); err == nil {
				return string(nb)
			}
		}
	}
	return ""
}

// fakeBdResolvePrefix is bd's live prefix resolution, applied to the id a
// MUTATING verb was asked about: an id the store does not hold, which is a
// strict prefix of exactly one id it does, resolves to that longer id and
// the write lands there — rc=0, wrong bead (ranger-base-cz2nw measured it
// on `show`, ranger-base-n7lod on `update --claim` and `close`).
//
// It resolves against fake-show.json, the file that describes the store to
// these tests. An EXACT hit wins outright, and no hit or an ambiguous one is
// returned unchanged — so every fixture without a collision, which is every
// fixture in the suite but ranger-base-s92di's, behaves as it always did.
func fakeBdResolvePrefix(id string) string {
	if id == "" {
		return id
	}
	b, err := os.ReadFile("fake-show.json")
	if err != nil {
		return id
	}
	var list []map[string]any
	if json.Unmarshal(b, &list) != nil {
		return id
	}
	return fakeBdResolveIn(list, id)
}

// fakeBdResolveIn is that resolution over a body already parsed — the half
// `show` needs, since it is handed the rows rather than the file.
func fakeBdResolveIn(list []map[string]any, id string) string {
	hit := ""
	for _, is := range list {
		got, _ := is["id"].(string)
		if got == id {
			return id
		}
		if !strings.HasPrefix(got, id) {
			continue
		}
		if hit != "" {
			return id // ambiguous: bd resolves nothing and neither does this
		}
		hit = got
	}
	if hit == "" {
		return id
	}
	return hit
}

// fakeBdFilterStatus keeps the rows whose own status field is exactly this
// one — `bd list --status <s>`'s contract, and the reason it is EXACT rather
// than "not closed" is the whole point of having it: a caller that reaches
// for `--status open` on a store that lists closed rows loses the
// in_progress and deferred ones as well, and a fake that ignored the flag
// would serve that mutant the right answer (ranger-base-bwrp8).
func fakeBdFilterStatus(body, status string) string {
	var list []map[string]any
	if json.Unmarshal([]byte(body), &list) != nil {
		return body
	}
	kept := []map[string]any{}
	for _, is := range list {
		if st, _ := is["status"].(string); st == status {
			kept = append(kept, is)
		}
	}
	b, err := json.Marshal(kept)
	if err != nil {
		return "[]"
	}
	return string(b)
}

// bdFakeDepSubject is the id a `dep list` asks about: the first argument
// after the verb that is not a flag. "" when the call names none, which is
// not a shape bd accepts and so not one this fake answers specially.
func bdFakeDepSubject(args []string) string {
	for i, a := range args {
		if a != "list" {
			continue
		}
		for _, v := range args[i+1:] {
			if !strings.HasPrefix(v, "-") {
				return v
			}
		}
		return ""
	}
	return ""
}

// fakeBdAddDep records `dep add <id> <blocker>` where `dep list <id>` will
// find it. The fake's dep files are per-repo rather than per-issue, which is
// enough for a caller that asks about the one bead it just filed against.
func fakeBdAddDep(blocker string) {
	var deps []map[string]any
	if b, err := os.ReadFile("fake-deps.json"); err == nil {
		json.Unmarshal(b, &deps)
	}
	deps = append(deps, map[string]any{"id": blocker, "dependency_type": "blocks"})
	if b, err := json.Marshal(deps); err == nil {
		os.WriteFile("fake-deps.json", b, 0o644)
	}
}

// ─── the fake's dependency GRAPH ─────────────────────────────────────────────
//
// fake-deps.json is the LISTING `dep list` serves, and it is per-repo rather
// than per-issue — enough for a caller asking about the one bead it just
// filed against, and useless for "does this blocker already reach me". The
// cycle rule needs the second question answered, so the edges bd is ASKED to
// write are recorded separately, keyed by the issue each one leaves, of any
// dependency type (ranger-base-23oo: bd's check spans them all).
//
// Only edges this fake wrote are in here. A fixture that seeds fake-deps.json
// by hand is stating what `dep list` returns, not what the graph holds, and
// does not make a later `dep add` a cycle.

// fakeBdEdges reads the graph: issue → the issues it points at.
func fakeBdEdges() map[string][]string {
	m := map[string][]string{}
	if b, err := os.ReadFile("fake-dep-edges.json"); err == nil {
		json.Unmarshal(b, &m)
	}
	return m
}

// fakeBdAddEdge records one edge, whatever its type.
func fakeBdAddEdge(from, to string) {
	m := fakeBdEdges()
	m[from] = append(m[from], to)
	if b, err := json.Marshal(m); err == nil {
		os.WriteFile("fake-dep-edges.json", b, 0o644)
	}
}

// fakeBdReaches reports whether from reaches to over any chain of edges, so
// `dep add <id> <blocker>` can ask bd's own question: does the blocker
// already reach the issue? An id reaches itself, which is how bd refuses a
// self-dependency too.
func fakeBdReaches(from, to string) bool {
	m := fakeBdEdges()
	seen := map[string]bool{}
	var walk func(string) bool
	walk = func(n string) bool {
		if n == to {
			return true
		}
		if seen[n] {
			return false
		}
		seen[n] = true
		for _, next := range m[n] {
			if walk(next) {
				return true
			}
		}
		return false
	}
	return walk(from)
}

// fakeBdRecordCreateDeps puts a create's `--deps` into the graph. Real bd
// writes those edges in the same breath as the issue, and a fake that dropped
// them — as this one did — cannot refuse the cycle they close.
func fakeBdRecordCreateDeps(id string, args []string) {
	deps, _ := fakeBdFlag(args, "--deps")
	for _, d := range strings.Split(deps, ",") {
		if i := strings.Index(d, ":"); i >= 0 {
			d = d[i+1:]
		}
		if d = strings.TrimSpace(d); d != "" {
			fakeBdAddEdge(id, d)
		}
	}
}

// fakeBdAddComment appends a comment where `bd comments <id>` will read it
// back. It carries its issue_id; fixtures written without one keep matching
// every issue, which is what the suite's older fixtures assume.
// author defaults to "posse" — the fixture's long-standing default, kept for
// every test written before this took one — when the call carried none.
// created_at is stamped because ADR 0073 B3's Comment read-back refuses a
// match whose created_at is before the write started, and a row with none
// unmarshals to the zero time, which is always before: every comment this
// fake ever added would fail that check (measured building B3).
func fakeBdAddComment(id, text, actor string) {
	if actor == "" {
		actor = "posse"
	}
	var cs []map[string]any
	if b, err := os.ReadFile("fake-comments.json"); err == nil {
		json.Unmarshal(b, &cs)
	}
	cs = append(cs, map[string]any{
		"id": len(cs) + 1, "issue_id": id, "text": text, "author": actor,
		"created_at": time.Now().Format(time.RFC3339Nano),
	})
	if b, err := json.Marshal(cs); err == nil {
		os.WriteFile("fake-comments.json", b, 0o644)
	}
}

// fakeBdCommentsFor serves one issue's comments: entries with no issue_id
// belong to every issue (the older fixtures), entries with one belong to it.
func fakeBdCommentsFor(body, id string) string {
	var cs []map[string]any
	if id == "" || json.Unmarshal([]byte(body), &cs) != nil {
		return body
	}
	kept := []map[string]any{}
	for _, c := range cs {
		if s, _ := c["issue_id"].(string); s == "" || s == id {
			kept = append(kept, c)
		}
	}
	b, err := json.Marshal(kept)
	if err != nil {
		return "[]"
	}
	return string(b)
}

func fakeBdNextID() string {
	p := filepath.Join(fakeDir(), "bd-create-count")
	n := 0
	if b, err := os.ReadFile(p); err == nil {
		n, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	n++
	os.WriteFile(p, []byte(strconv.Itoa(n)), 0o644)
	return "q-" + strconv.Itoa(n)
}

// ─── the fake bd's claim state ───────────────────────────────────────────────

// The fake models bd 0.49.1's claim semantics, verified live against it
// (rangerhq-kux): a won claim prints the updated issue array and exits 0; a
// refused claim — including a re-claim by the holder itself — prints
// "already claimed by X" on STDERR and *also exits 0*, with empty stdout.
// State lives per repo in fake-state.json so `ready` and `show` agree with
// what the claims did, as real bd does.

type fakeBdIssue struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	// nil = never set by an update; a set assignee (including "", which is
	// what Unclaim writes) overrides the canned list.
	Assignee *string `json:"assignee"`
}

func (i fakeBdIssue) assignee() string {
	if i.Assignee == nil {
		return ""
	}
	return *i.Assignee
}

// State is kept in the fake's own directory, keyed by the repo (bd's cwd),
// so it never lands in the source tree and dies with the test.
func fakeBdStatePath() string {
	cwd, _ := os.Getwd()
	return filepath.Join(fakeDir(), "bd-state-"+strings.ReplaceAll(strings.TrimPrefix(cwd, "/"), "/", "_")+".json")
}

func fakeBdState() map[string]fakeBdIssue {
	st := map[string]fakeBdIssue{}
	if b, err := os.ReadFile(fakeBdStatePath()); err == nil {
		json.Unmarshal(b, &st)
	}
	return st
}

func fakeBdSaveState(st map[string]fakeBdIssue) {
	b, _ := json.Marshal(st)
	os.WriteFile(fakeBdStatePath(), b, 0o644)
}

// fakeBdID returns the first bare argument after the verb (the issue id).
func fakeBdID(args []string, verb string) string {
	for i := 0; i < len(args); i++ {
		if args[i] == verb && i+1 < len(args) && !strings.HasPrefix(args[i+1], "-") {
			return args[i+1]
		}
	}
	return ""
}

func fakeBdFlag(args []string, name string) (string, bool) {
	for i, a := range args {
		if a == name {
			if i+1 < len(args) {
				return args[i+1], true
			}
			return "", true
		}
	}
	return "", false
}

// fakeBdHolder is who the fake says holds a bead before any claim: the
// fake-claim-lost knob's contents (a persona name), else recorded state.
func fakeBdHolder(id string) string {
	if b, err := os.ReadFile("fake-claim-lost"); err == nil {
		if h := strings.TrimSpace(string(b)); h != "" {
			return h
		}
		return "someone-else"
	}
	return fakeBdState()[id].assignee()
}

// fakeBdRecordStatus is the write half of every `update` that moves a bead's
// STATUS: the claimed LISTING follows it, so `bd list --status in_progress`
// answers with the bead this fake just handed out and stops answering with
// one that was handed back.
//
// Both writes reach it. `update --claim` is one; the OTHER is the
// assignee-routed resume, where bd refuses the claim on a bead already
// assigned to the actor and Bd.Claim finishes the job with `update <id>
// --status in_progress` (beads.go) — a bead that is just as claimed, by a
// path no `--claim` appears in. Bd.Unclaim is the same verb going back:
// `--status open`, and the row leaves the claimed query.
//
// It is fakeBdAppendCreated's and fakeBdMarkClosed's own rule — a write lands
// in the listings a later query reads, because real bd's does — and `--claim`
// was the one write that did not keep it. That did not show while `ready`
// served its file whole: a bead claimed in pass 1 came back from `ready` in
// pass 2 carrying the state overlay's `in_progress`, so the claimed half of
// the queue never had to exist. With `ready` honest (fakeBdReadyOpenOnly,
// ranger-base-bknod) a claimed bead is in NEITHER query unless this lands,
// and a two-pass fixture would have had to declare the row in fake-list.json
// from the start — a store saying one bead is both ready-open and
// in_progress-claimed, which is the same class of impossible queue the
// honest `ready` filter exists to stop serving.
//
// The row is taken from the fixture's own declaration of that bead
// (fake-ready.json, else fake-show.json) so the claimed listing carries the
// title, labels and priority the bead really has rather than a stub; only
// status and assignee are the write's to set.
//
// A row the listing does not already carry is ADDED only when the new status
// is in_progress — the one status that puts a bead into a query a pass reads
// (`bd list --status in_progress`). Every other status updates a row that is
// there and adds none, which is fakeBdMarkClosed's own rule ("rows the files
// do not name are left alone") and keeps a fixture from growing beads it
// never declared.
//
// AND IT WRITES NOTHING AT ALL for a bead this repo's `show` already answers
// CLOSED. That is fakeBdReadyDropClosed's rule applied at the write rather
// than at a read: fake-show.json is the fixture's declared END state,
// written before the pass because the fake has no event for "the persona
// closed it", so a bead declared closed there is finished work and no write
// of this fake's may put it back into a queue. Without the clause, six
// fixtures across the reap and refill families became stores that answered
// `show` with closed and `list --status in_progress` with the same bead:
// each pass reaped the session for a closed bead and then RELAUNCHED that
// bead out of the claimed listing, in the same pass (ranger-base-bknod,
// MEASURED — TestAutoReapRetiresAWorktreeSessionsTreeAndBranch,
// TestAutoReapCommitsThePersonaMemoryAndSpendsNoTurn,
// TestAutoReapSkipsASessionJustPrompted, and the three refill pins).
//
// It is asked of `show` and never of fake-list.json's own row, so a row the
// FIXTURE declared — in_progress in the listing, closed in `show`, which is
// TestQAListAndReadyFakesAreNotOneFake's whole discriminator — is left
// exactly as the fixture wrote it. This clause only declines to write.
//
// TWO files it deliberately does NOT write:
//   - fake-show.json is the fixture's declared answer to `show`, written
//     before the pass as the END state (fakeBdReadyDropClosed's comment), and
//     every claim-lost and resume arm in the suite is driven by making `show`
//     disagree with the claim (Bd.Claim falls back to it). Writing it here
//     would silence those.
//   - fake-list-labeled.json has an empty default on purpose, so a fixture
//     does not grow beads it never declared (the `list` case's comment).
func fakeBdRecordStatus(id, status string, assignee *string) {
	if id == "" || status == "" {
		return
	}
	if fakeBdShownStatus()[id] == "closed" {
		return
	}
	const f = "fake-list.json"
	var list []map[string]any
	if b, err := os.ReadFile(f); err == nil {
		json.Unmarshal(b, &list)
	}
	for _, is := range list {
		if s, _ := is["id"].(string); s == id {
			is["status"] = status
			if assignee != nil {
				is["assignee"] = *assignee
			}
			if nb, err := json.Marshal(list); err == nil {
				os.WriteFile(f, nb, 0o644)
			}
			return
		}
	}
	if status != "in_progress" {
		return
	}
	// ADDING a row means CREATING fake-list.json where a fixture declared
	// none, and bd's cwd is not always a fixture repo: a test whose config
	// carries no `beads:` falls back to the PROCESS cwd, which for a test
	// binary is the package directory — so the first version of this wrote
	// `internal/posse/fake-list.json` into the source tree, where every
	// later run with that same fallback would have read it as a store
	// (ranger-base-bknod, caught by `git status`). A fixture repo always
	// carries fake-ready.json, because qaRepo and every hand-built repo in
	// the suite write one; nothing else does.
	if _, err := os.Stat("fake-ready.json"); err != nil {
		return
	}
	row := map[string]any{"id": id, "title": "t"}
	for _, src := range []string{"fake-ready.json", "fake-show.json"} {
		var rows []map[string]any
		b, err := os.ReadFile(src)
		if err != nil || json.Unmarshal(b, &rows) != nil {
			continue
		}
		found := false
		for _, is := range rows {
			if s, _ := is["id"].(string); s != id {
				continue
			}
			row = map[string]any{}
			for k, v := range is {
				row[k] = v
			}
			found = true
			break
		}
		if found {
			break
		}
	}
	row["status"] = status
	if assignee != nil {
		row["assignee"] = *assignee
	}
	list = append(list, row)
	if nb, err := json.Marshal(list); err == nil {
		os.WriteFile(f, nb, 0o644)
	}
}
func fakeBdUpdate(args []string) int {
	id := fakeBdID(args, "update")
	actor, _ := fakeBdFlag(args, "--actor")
	st := fakeBdState()
	if _, isClaim := fakeBdFlag(args, "--claim"); isClaim {
		// The legacy knob: bd failing loudly (non-zero) on a claim.
		if _, err := os.Stat("fake-claim-fail"); err == nil {
			fmt.Fprint(os.Stderr, "issue already claimed")
			return 1
		}
		// fake-claim-answer.json overrides the id `update --claim` answers
		// about, regardless of the id asked for — the fake's own version of
		// the prefix resolution ranger-base-n7lod measured live for `bd
		// update --claim` (`show`'s fake-show.json is the same shape).
		if b, err := os.ReadFile("fake-claim-answer.json"); err == nil {
			fmt.Print(string(b))
			return 0
		}
		if holder := fakeBdHolder(id); holder != "" {
			fmt.Fprintf(os.Stderr, "Error updating %s: operation failed: already claimed by %s\n", id, holder)
			return 0 // ← the bug this fake exists to reproduce
		}
		cur := st[id]
		cur.ID, cur.Assignee, cur.Status = id, &actor, "in_progress"
		st[id] = cur
		fakeBdSaveState(st)
		fakeBdRecordStatus(id, "in_progress", &actor)
		fmt.Printf(`[{"id":%q,"title":"t","status":"in_progress","assignee":%q}]`, id, actor)
		return 0
	}
	cur := st[id]
	cur.ID = id
	if v, ok := fakeBdFlag(args, "--status"); ok {
		cur.Status = v
	}
	if v, ok := fakeBdFlag(args, "--assignee"); ok {
		cur.Assignee = &v
	}
	st[id] = cur
	fakeBdSaveState(st)
	// ...and the claimed listing moves with it (fakeBdRecordStatus): a bead
	// this verb puts in_progress is in `bd list --status in_progress`, and
	// one it hands back to open is not.
	if v, ok := fakeBdFlag(args, "--status"); ok {
		var who *string
		if a, ok := fakeBdFlag(args, "--assignee"); ok {
			who = &a
		}
		fakeBdRecordStatus(id, v, who)
	}
	// `-d` lands in the LISTINGS, on fakeBdAppendCreated's rule: real bd
	// answers the next `list` with the description it was just given, and a
	// mechanism that reads its own bead's body back (blockStillStands, via
	// priorMergeBlocked) is only pinnable against a fake that does. Without
	// this the restatement and a pass that merely says it restated are
	// indistinguishable — which is exactly ranger-base-zyrr4's defect, in a
	// fixture instead of production.
	// `fake-setdesc-lost` is ADR 0073's shape for this verb: exit 0 with
	// nothing wrong on the wire, and the description never actually moves —
	// opt-in so Bd.SetDescription's read-back has something to disagree
	// with.
	if desc, ok := fakeBdFlag(args, "-d"); ok {
		if _, err := os.Stat("fake-setdesc-lost"); err != nil {
			fakeBdSetDescription(id, desc)
		}
	}
	fmt.Print("{}")
	return 0
}

// fakeBdSetDescription is the write half of `bd update -d`, over the same
// three files fakeBdMarkClosed writes and for the same reason: a caller that
// reads a bead back through `show` must not see the body the `list` query
// has already stopped serving. Rows the files do not name are left alone.
func fakeBdSetDescription(id, desc string) {
	if id == "" {
		return
	}
	for _, f := range []string{"fake-list.json", "fake-list-labeled.json", "fake-show.json"} {
		var list []map[string]any
		b, err := os.ReadFile(f)
		if err != nil || json.Unmarshal(b, &list) != nil {
			continue
		}
		hit := false
		for _, is := range list {
			if s, _ := is["id"].(string); s == id {
				is["description"], hit = desc, true
			}
		}
		if !hit {
			continue
		}
		if nb, err := json.Marshal(list); err == nil {
			os.WriteFile(f, nb, 0o644)
		}
	}
}

// fakeBdReadyDropClosed is bd's own first contract on `ready`, which this fake
// broke for the life of every test (ranger-base-y3x6n): a closed bead is not
// ready work, and no reading of the real store can hand one back.
//
// The fixture cannot read fake-show.json as "closed since the start" — it is
// the END state, written before the pass that is supposed to do the work, so
// filtering on it alone would drop every bead before it was ever dispatched.
// What says the work HAPPENED is the claim, which the fake already records
// (fakeBdUpdate). So: a bead this fake has handed to somebody AND whose show
// answers "closed" is done, and `ready` stops offering it. Both halves are
// read live, so a test that rewrites fake-show.json to un-close a bead, or
// unclaims it, gets it back in the queue.
//
// MEASURED (ranger-base-y3x6n): without this, a Run whose own sweep reaps a
// settled session — any Run slower than PromptGrace, which at the time was
// every one of them under -race, since newTestDispatcher left the 30s
// default alone; it raises the grace past any pass now (ranger-base-rviq5),
// so reaching this needs the grace collapsed on purpose, which is what
// TestQARefillSlowEnoughToReapItsOwnSessionStillLaunchesOnePerBead does —
// got the same bead offered back by the next `ready`,
// found no live holder for it (its session had just been reaped) and
// RELAUNCHED it under ADR 0030 §1's recovery arm. A third `workspace create`
// for two beads, out of a store real bd would never have answered that way.
//
// TWO functions, not one, and NAMED apart on purpose (ranger-base-pju9t).
// `fakeBdDropClosed` above is `list` without `--all`: it drops a row whose
// own status field says closed and nothing else, which is what real bd's
// default filter does. This one is `ready`, and its extra half — a bead the
// fake has HANDED OUT whose `show` now answers closed — is a statement about
// dispatch, not about the store's filter. Merging them gives `list` that
// dispatch half, and against a fake that answers the open query and the
// `--all` query the same, the merge-back dedupe's two reads (OpenLabeledAny,
// AllLabeledAny) cannot be told apart — ranger-base-j8qmj's own defect,
// reachable again through the fixture.
//
// This paragraph used to end "the open-vs-`--all` distinction
// ranger-base-j8qmj's dedupe pins turn on". MEASURED TWICE, and they do not:
// with `list`'s call site pointed at this function, j8qmj's five dedupe pins
// pass unchanged (`go test -overlay`, ranger-base-90y3c, re-measured under
// ranger-base-ntuen: 5/5 PASS on the same overlay that reds the test below)
// and so does the
// whole package (internal/posse ok 668.961s, 0 FAIL, ranger-base-m4730). The
// dedupe CODE turns on the difference; no pin of j8qmj's reads it. What
// holds the pair apart is TestQAListAndReadyFakesAreNotOneFake
// (listreadyfakes_qa_test.go), which fails on the fold in EITHER direction —
// `list`'s call site given this function, and `ready`'s given
// fakeBdDropClosed (both measured, ranger-base-ntuen). A comment claiming a
// reader it does not have is how the other half of this pair got read as
// dead code and deleted (5b4e686). They collided as one name because
// two seats added one each to this file on branches neither could see, and
// merge-back is ff-only, so nothing built the pair until it was
// already on main: `go vet ./...` went red at 3075168 and CI's macos and
// ubuntu jobs both failed on this one line.
func fakeBdReadyDropClosed(list string) string {
	var issues []map[string]any
	if json.Unmarshal([]byte(list), &issues) != nil {
		return list
	}
	st, shown := fakeBdState(), fakeBdShownStatus()
	open := make([]map[string]any, 0, len(issues))
	for _, is := range issues {
		id, _ := is["id"].(string)
		status, _ := is["status"].(string)
		claimed := st[id].assignee() != ""
		if status == "closed" || (claimed && shown[id] == "closed") {
			continue
		}
		open = append(open, is)
	}
	if len(open) == len(issues) {
		return list
	}
	b, err := json.Marshal(open)
	if err != nil {
		return list
	}
	return string(b)
}

// fakeBdReadyOpenOnly is bd's `ready` query itself, which this fake did not
// have at all: `bd ready` serves OPEN rows and nothing else, so a row whose
// status says in_progress, blocked or deferred is not in the answer on any
// store class.
//
// MEASURED 2026-10-03, bd 0.50.3, both store classes, one binary, the same
// argv (`ready --json --limit 0`): the shop's SQLite queue answered with its
// open rows alone — 10 of them, the in_progress bead of the moment absent —
// and a hand-written `no-db: true` JSONL store holding one open and one
// in_progress bead answered with the open one. bd's own help says it too:
// "Excludes in_progress, blocked, deferred, and hooked issues."
//
// The fake served fake-ready.json WHOLE, in_progress rows included, so a
// fixture could put a claimed bead in the ready queue and 49 test files did
// — which made every in_progress branch of the fire loop (the holder join of
// ADR 0004 §2, ADR 0008's crew shield, ADR 0030's orphaned-claim tiebreak,
// rangerhq-zom's settled skip, `--resume`'s override) green against a queue
// real bd cannot produce. ranger-base-eh1kr is what that cost: dispatch read
// `bd ready` for its whole queue, so none of those branches was reachable
// from the store, and two stranded claims (ranger-base-4mrmc,
// ranger-base-mz8ud) were invisible to every pass while the pins stayed
// green. A claimed bead reaches the loop through `bd list --status
// in_progress` now (interrupted.go), and a fixture that wants one in the
// pass declares fake-list.json — heldRepo (interruptedrun_qa_test.go) is
// the shape.
//
// A row with NO status field is OPEN, which is the convention every fixture
// in the suite already writes and the one fakeBdDropClosed keeps on the
// other side ("anything the fixture did not give a status is kept"). Real bd
// always renders the field; the fixtures omit it to mean open, and reading
// the omission as "some other status" would empty every ready queue in the
// package rather than pin anything.
//
// THE THIRD filter of a composed three, and none of them is another's
// superset:
//   - this one is the STORE's query, read off the row's own status field.
//   - fakeBdReadyDropClosed above is DISPATCH's half: a bead this fake
//     handed out whose `show` now answers closed (ranger-base-y3x6n). It is
//     not subsumed, and `Bd.Unclaim` is why — it writes `--status open` and,
//     with keepAssignee, leaves the assignee standing, so the state this
//     filter reads says `open` for a row the fake has handed out and whose
//     show says closed. This one keeps that row; that one drops it.
//   - fakeBdApplyState before both is what makes the pair read the claim
//     this pass made rather than only the canned file.
//
// The reader that holds all three apart is TestQAListAndReadyFakesAreNotOneFake
// and TestQAReadyFakeCannotServeAClaimedRow (listreadyfakes_qa_test.go).
func fakeBdReadyOpenOnly(list string) string {
	var issues []map[string]any
	if json.Unmarshal([]byte(list), &issues) != nil {
		return list
	}
	open := make([]map[string]any, 0, len(issues))
	for _, is := range issues {
		if status, _ := is["status"].(string); status != "" && status != "open" {
			continue
		}
		open = append(open, is)
	}
	if len(open) == len(issues) {
		return list
	}
	b, err := json.Marshal(open)
	if err != nil {
		return list
	}
	return string(b)
}

// fakeBdShownStatus is what this repo's `show` currently answers, by id.
func fakeBdShownStatus() map[string]string {
	b, err := os.ReadFile("fake-show.json")
	if err != nil {
		return nil
	}
	var issues []fakeBdIssue
	if json.Unmarshal(b, &issues) != nil {
		return nil
	}
	st := make(map[string]string, len(issues))
	for _, is := range issues {
		st[is.ID] = is.Status
	}
	return st
}

// fakeBdApplyState overlays recorded claim state on a canned issue list, so
// a second pass sees what the first pass's claims did.
func fakeBdApplyState(list string) string {
	st := fakeBdState()
	if len(st) == 0 {
		return list
	}
	var issues []map[string]any
	if json.Unmarshal([]byte(list), &issues) != nil {
		return list
	}
	for _, is := range issues {
		id, _ := is["id"].(string)
		cur, ok := st[id]
		if !ok {
			continue
		}
		if cur.Status != "" {
			is["status"] = cur.Status
		}
		if cur.Assignee != nil {
			is["assignee"] = *cur.Assignee
		}
	}
	b, err := json.Marshal(issues)
	if err != nil {
		return list
	}
	return string(b)
}

// ─── the fake herdr ──────────────────────────────────────────────────────────

type fakeWS struct {
	WorkspaceID string `json:"workspace_id"`
	Label       string `json:"label"`
	Focused     bool   `json:"focused"`
	AgentStatus string `json:"agent_status"`
}

// fakeDir is where the fake substrates keep their state. Read in the CHILD,
// which finds it from its own argv[0]: the parent links this test binary
// into the test's own directory and execs it through that link (fakeBinFor),
// so the per-test value travels by path and not through a process-wide
// environment variable that would make its setter serial (ADR 0047 D1).
// $RHQ_FAKE_DIR still overrides, which is what the handful of tests that
// deliberately redirect the fake's state — queuejsonl, createcpeh — use.
//
// A parent that wants the same directory asks fakeDirOf(t), not this.
func fakeDir() string {
	if d := os.Getenv("RHQ_FAKE_DIR"); d != "" {
		return d
	}
	d, err := filepath.Abs(filepath.Dir(os.Args[0]))
	if err != nil {
		return filepath.Dir(os.Args[0])
	}
	return d
}

func fakeLoadWS() []fakeWS {
	var ws []fakeWS
	if b, err := os.ReadFile(filepath.Join(fakeDir(), "ws.json")); err == nil {
		json.Unmarshal(b, &ws)
	}
	return ws
}

func fakeSaveWS(ws []fakeWS) {
	b, _ := json.Marshal(ws)
	os.WriteFile(filepath.Join(fakeDir(), "ws.json"), b, 0o644)
}

// fakeHiddenFromList drops the ids named in the hidden-from-list file (one
// per line) from `workspace list` only — `workspace get` still answers for
// them. That is the rangerhq-9nso race in one lever: a listing snapshot
// taken before another process's workspace existed, against a server that
// holds it right now.
func fakeHiddenFromList(ws []fakeWS) []fakeWS {
	b, err := os.ReadFile(filepath.Join(fakeDir(), "hidden-from-list"))
	if err != nil {
		return ws
	}
	hidden := map[string]bool{}
	for _, id := range strings.Fields(string(b)) {
		hidden[id] = true
	}
	var out []fakeWS
	for _, w := range ws {
		if !hidden[w.WorkspaceID] {
			out = append(out, w)
		}
	}
	return out
}

func fakeOK(result string) int {
	fmt.Printf(`{"id":"fake","result":%s}`+"\n", result)
	return 0
}

func fakeErr(code, msg string) int {
	// Real herdr 0.8.0: "CLI server errors are JSON on stderr with exit
	// status 1." The incident on rangerhq-khc was that envelope — including
	// `"id":"cli:agent:prompt"` — on stderr, stdout empty. error-on-stderr
	// is the lever that reproduces it; the default stays on stdout so the
	// older tests keep exercising the envelope-on-stdout parse.
	if _, err := os.Stat(filepath.Join(fakeDir(), "error-on-stderr")); err == nil {
		fmt.Fprintf(os.Stderr, `{"error":{"code":%q,"message":%q},"id":"cli:agent:prompt"}`+"\n", code, msg)
		return 1
	}
	fmt.Printf(`{"error":{"code":%q,"message":%q}}`+"\n", code, msg)
	return 1
}

// fakeBarrierWait bounds the prompt barrier. It is a deadlock guard, not a
// stopwatch on the pass: a gathered pass clears the barrier the moment the
// second prompt arrives, and only a genuinely serial one waits this long.
//
// What it must outlast is therefore the pass's NEXT FIRE — from the first
// prompt going in flight to the second one reaching the fake — and that is
// a whole launch, which is work measured in fake-herdr calls, not in
// seconds. Measured in TestDispatchParallelPass: 24 calls between the two
// `agent prompt`s, 0.44s of them without -race and 23.9s with, because the
// per-call cost is what the build changes (fakeCallCost). Spelled as ten
// seconds this guard was 1200 calls of headroom in one build and ten in
// the other, and it fired on a dispatcher that was gathering correctly —
// the third time a wall-clock margin here has accused one (rangerhq-g6lx,
// rangerhq-3ig1, ranger-base-0dt50).
//
// 40 calls: 1.6x the 24 a launch measured, over a unit that already
// carries its own load margin.
const fakeBarrierWait = 40 * fakeCallCost

// fakeAwaitPrompts registers this prompt's arrival and blocks until n
// prompts are in flight at once. It reports how the prompt was released:
// "gathered" when the nth arrived, "timeout" when it gave up still alone.
func fakeAwaitPrompts(n int) string {
	dir := filepath.Join(fakeDir(), "prompt-arrivals")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d-%d", time.Now().UnixNano(), os.Getpid())), nil, 0o644)
	deadline := time.Now().Add(fakeBarrierWait)
	for {
		// Counting arrivals, not readers: every prompt writes before it
		// looks, so a prompt can never miss itself and the count only grows.
		if ents, err := os.ReadDir(dir); err == nil && len(ents) >= n {
			return "gathered"
		}
		if time.Now().After(deadline) {
			return "timeout"
		}
		time.Sleep(5 * time.Millisecond)
	}
}

// fakeRecordPromptWindow notes that a prompt was in flight from start until
// now and how it was released, in a file of this fake process's own.
func fakeRecordPromptWindow(start time.Time, release string) {
	dir := filepath.Join(fakeDir(), "prompt-windows")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, fmt.Sprintf("%d-%d", start.UnixNano(), os.Getpid())),
		[]byte(fmt.Sprintf("%d %d %s", start.UnixNano(), time.Now().UnixNano(), release)), 0o644)
}

// ─── the held leg's register ─────────────────────────────────────────────────
//
// Ending the LOOP does not end the leg (ranger-base-06bvw). The drain
// abandons an in-flight `agent prompt` on purpose — that is the whole point
// of it — but the abandoned child here is a forked posse.test whose
// RHQ_FAKE_DIR is the subtest's own t.TempDir. Left to itself it sleeps out
// the full delay, long after the subtest returned and t.TempDir removed the
// tree, and then MkdirAlls it BACK to write its window: same path, mode 0755
// instead of t.TempDir's 0700, one tree per abandoned leg per run. Cleanup
// was never failing; it was being undone afterwards, and half the 769 stale
// `Test*` trees in the operator's $TMPDIR (measured 2026-09-02, oldest Aug
// 30) were this one test's two subtests.
//
// So the fake keeps a register of the legs it is holding — one file per pid,
// created before the hold and removed only after the LAST write that leg
// makes into fakeDir — and takes a prompt-release file as "you may stop
// now". Together they let a subtest join its abandoned child instead of
// guessing at it: joinHeldPrompts.

func fakeHoldersDir() string { return filepath.Join(fakeDir(), "prompt-holders") }

// fakeHoldingPrompt runs one held leg — the hold and the window record —
// with this pid registered for the whole of it. The entry outlives the
// window write deliberately: an empty register has to mean "no fake is still
// writing into fakeDir", or the join it anchors is a sleep with extra steps.
func fakeHoldingPrompt(hold func() string) {
	os.MkdirAll(fakeHoldersDir(), 0o755)
	mine := filepath.Join(fakeHoldersDir(), strconv.Itoa(os.Getpid()))
	os.WriteFile(mine, nil, 0o644)
	defer os.Remove(mine)
	start := time.Now()
	fakeRecordPromptWindow(start, hold())
}

// fakeHeldDelay is prompt-delay-ms's hold: the whole delay, unless a joining
// test drops prompt-release first, in which case the leg ends now and says
// so. Polled rather than slept in one go purely so that lever exists — a
// real abandoned agent keeps running, and a fixture that copies that
// literally outlives the directory it writes into.
func fakeHeldDelay(d time.Duration) string {
	release := filepath.Join(fakeDir(), "prompt-release")
	deadline := time.Now().Add(d)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(release); err == nil {
			return "released"
		}
		time.Sleep(5 * time.Millisecond)
	}
	return "delay"
}

// fakeReadFormat is the `--format` an `agent read` argv asked for. An argv
// that names no format is NOT treated as asking for ansi: posse passes the
// flag explicitly (Herdr.AgentReadANSI), so the fake never has to guess
// herdr's default, and a call that dropped the flag is a call whose format
// posse stopped deciding.
func fakeReadFormat(args []string) string {
	for i := 2; i < len(args)-1; i++ {
		if args[i] == "--format" {
			return args[i+1]
		}
	}
	return ""
}

// fakeWaitAsksWorking reports whether this `agent wait` argv asked for a
// WORKING state. One `--until working` is the whole discriminator: posse
// passes the flag explicitly and repeats it per state (Herdr.AgentWait), so
// the fake never has to guess herdr's default set, and the only waits that
// name it are the stall re-reads.
func fakeWaitAsksWorking(args []string) bool {
	for i := 2; i < len(args)-1; i++ {
		if args[i] == "--until" && args[i+1] == "working" {
			return true
		}
	}
	return false
}

// fakeStripEscapes is what the text reading hands back: the same screen with
// its CSI and OSC sequences gone. Its own small walk on purpose, never a call
// into ghostbox.go — a fixture built out of the code under test makes every
// mutant of that code equivalent.
func fakeStripEscapes(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if s[i] == 0x1b && i+1 < len(s) {
			switch s[i+1] {
			case '[':
				j := i + 2
				for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
					j++
				}
				i = j + 1
				continue
			case ']':
				j := i + 2
				for j < len(s) && s[j] != 0x07 {
					j++
				}
				i = j + 1
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func fakeHerdr(args []string) int {
	f, _ := os.OpenFile(filepath.Join(fakeDir(), "calls.log"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if f != nil {
		fmt.Fprintln(f, strings.Join(args, " "))
		f.Close()
	}
	if len(args) < 2 {
		return fakeErr("bad_request", "missing subcommand")
	}
	switch args[0] + " " + args[1] {
	case "workspace create":
		fakeProbeLaunchLock()
		// create-error (file) makes the workspace create fail — the lever
		// for the one relaunch failure no ordering can prevent, on the far
		// side of the kill (rangerhq-v52t). "code|message" like prompt-error.
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "create-error")); err == nil {
			code, msg, ok := strings.Cut(strings.TrimSpace(string(b)), "|")
			if !ok {
				msg = "fake herdr: workspace create refused"
			}
			return fakeErr(code, msg)
		}
		// create-delay-ms holds the create the way a loaded box does: the
		// stagger between fire(A) and fire(B) is this create plus a fake
		// fork. TestDispatchParallelPassGathersDespiteCreateStagger arms it
		// past the 500ms overlap budget that used to false-fail (rangerhq-3ig1).
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "create-delay-ms")); err == nil {
			if ms, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && ms > 0 {
				time.Sleep(time.Duration(ms) * time.Millisecond)
			}
		}
		label := ""
		for i := 2; i < len(args)-1; i++ {
			if args[i] == "--label" {
				label = args[i+1]
			}
		}
		ws := fakeLoadWS()
		// Ids are handed out from a counter, never from the live count: a
		// real herdr does not re-issue the id of a workspace it just closed,
		// and relaunch (create → close → create) would look like a no-op if
		// the fake did.
		id := fmt.Sprintf("w%d", fakeNextWSID())
		ws = append(ws, fakeWS{WorkspaceID: id, Label: label})
		fakeSaveWS(ws)
		return fakeOK(fmt.Sprintf(
			`{"type":"workspace_create","workspace":{"workspace_id":%q,"label":%q},"tab":{"tab_id":"%s:t1"},"root_pane":{"pane_id":"%s:p1"}}`,
			id, label, id, id))
	case "workspace list":
		fakeUnhideWhenLocked()
		// list-error (file) fails the listing itself — the read every seat
		// walk starts from, and the one failure whose blast radius is the
		// whole shop rather than one meta (ranger-base-3yqyg). "code|message"
		// like create-error.
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "list-error")); err == nil {
			code, msg, ok := strings.Cut(strings.TrimSpace(string(b)), "|")
			if !ok {
				msg = "fake herdr: workspace list refused"
			}
			return fakeErr(code, msg)
		}
		// list-delay-ms holds the LISTING the way a loaded box does, which
		// is the lever for a slow status probe: dispatch reads an agent's
		// state off this one call (agentStatus → Resolve → Sessions), so a
		// delay here makes ONE probe cost wall without changing a single
		// thing it reads. "ms", like create-delay-ms, one verb over.
		//
		// A SINGLE SLOW READ and not many quick ones, which is the shape the
		// incident had: under `make coldexec-check` the supervisor charges
		// 2.5s for the first execve of any file it has not seen (ADR 0085),
		// and that was one probe outlasting a whole WaitCeiling
		// (ranger-base-s14uz). The rex arm can already be made slow by
		// seeding unknown records for statusAfterTimeout to re-ask over, but
		// that is a probe that asks REPEATEDLY, which is a different fixture
		// about a different thing.
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "list-delay-ms")); err == nil {
			if ms, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && ms > 0 {
				time.Sleep(time.Duration(ms) * time.Millisecond)
			}
		}
		// Like real herdr, a workspace's agent_status mirrors the agent
		// detected in it (agents.json), unless the test set it directly.
		ws := fakeHiddenFromList(fakeLoadWS())
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "agents.json")); err == nil {
			var agents []struct {
				WorkspaceID string `json:"workspace_id"`
				AgentStatus string `json:"agent_status"`
			}
			json.Unmarshal(b, &agents)
			for i := range ws {
				if ws[i].AgentStatus != "" {
					continue
				}
				for _, ag := range agents {
					if ag.WorkspaceID == ws[i].WorkspaceID {
						ws[i].AgentStatus = ag.AgentStatus
					}
				}
			}
		}
		b, _ := json.Marshal(ws)
		return fakeOK(fmt.Sprintf(`{"type":"workspace_list","workspaces":%s}`, b))
	case "workspace get":
		// The per-id query the prune guard leans on (rangerhq-9nso): a real
		// herdr answers about one workspace now, not from a listing — so it
		// deliberately reads ws.json *before* hidden-from-list is applied.
		if _, err := os.Stat(filepath.Join(fakeDir(), "workspace-get-unreachable")); err == nil {
			return fakeErr("timeout", "no response from the herdr server")
		}
		id := args[2]
		fakeInterleave(id)
		for _, w := range fakeLoadWS() {
			if w.WorkspaceID == id {
				b, _ := json.Marshal(w)
				return fakeOK(fmt.Sprintf(`{"type":"workspace_info","workspace":%s}`, b))
			}
		}
		return fakeErr("workspace_not_found", "workspace "+id+" not found")
	case "workspace close":
		id := args[2]
		ws := fakeLoadWS()
		var kept []fakeWS
		found := false
		for _, w := range ws {
			if w.WorkspaceID == id {
				found = true
				continue
			}
			kept = append(kept, w)
		}
		if !found {
			return fakeErr("workspace_not_found", "workspace "+id+" not found")
		}
		fakeSaveWS(kept)
		return fakeOK(`{"type":"workspace_close"}`)
	case "workspace focus":
		id := args[2]
		for _, w := range fakeLoadWS() {
			if w.WorkspaceID == id {
				return fakeOK(`{"type":"workspace_focus"}`)
			}
		}
		return fakeErr("workspace_not_found", "workspace "+id+" not found")
	case "pane run":
		// pane-run-error (file) fails the typed command — a workspace that
		// came up but never started what it was for (rangerhq-v52t).
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "pane-run-error")); err == nil {
			code, msg, ok := strings.Cut(strings.TrimSpace(string(b)), "|")
			if !ok {
				msg = "fake herdr: pane run refused"
			}
			return fakeErr(code, msg)
		}
		// pane-run-starts-agent (file) makes the typed command "start" an
		// idle claude in that pane, as herdr would detect a moment later —
		// the relaunch lever (rangerhq-vk2).
		if _, err := os.Stat(filepath.Join(fakeDir(), "pane-run-starts-agent")); err == nil && len(args) > 2 {
			pane := args[2]
			ws := strings.SplitN(pane, ":", 2)[0]
			os.WriteFile(filepath.Join(fakeDir(), "agents.json"),
				[]byte(fmt.Sprintf(`[{"agent":"claude","agent_status":"idle","pane_id":%q,"workspace_id":%q}]`, pane, ws)), 0o644)
		}
		return fakeOK(`{"type":"pane_run"}`)
	case "pane read": // plain text, never an envelope — like the real CLI
		// pane-read-log records every read this fake served, one pane id per
		// line. It is how a test can pin that a listing spent NO pane read —
		// `pane_mode: none` is a declared constant, and paying a herdr call
		// per session to re-learn it is the cost the declaration removes
		// (ADR 0057 D1). An absent log is zero reads, which is what the
		// assertion wants to be able to say.
		if len(args) > 2 {
			if f, err := os.OpenFile(filepath.Join(fakeDir(), "pane-read-log"),
				os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err == nil {
				fmt.Fprintln(f, args[2])
				f.Close()
			}
		}
		// pane-text/<pane id, ':' → '_'> is what THAT pane is showing, for
		// the tests that read a screen rather than a JSON field (the
		// permission-mode surface, ranger-base-vwgt). Per pane rather than
		// one file for the board: a listing that reads three panes has to be
		// able to get three different answers, which is the whole shape of
		// the three-valued field.
		//
		// And pane-text/<key>-<n> is what the n-th read of that pane
		// answers, where there is one (ranger-base-dckhf). A reading whose
		// claim is about TWO INSTANTS — the gate's captures from each side
		// of the keystrokes — is measured by nothing if both reads of the
		// pane serve one file: a writer that captured the same screen twice,
		// or stored one capture and copied it, would be green. Numbered
		// files win over the plain one, the count is per pane and lives in
		// the file (each fake call is its own process), and a read past the
		// last numbered file falls back to the plain one.
		if len(args) > 2 {
			key := strings.ReplaceAll(args[2], ":", "_")
			if b, err := os.ReadFile(filepath.Join(fakeDir(), "pane-text", key+"-"+strconv.Itoa(fakePaneReadNth(key)))); err == nil {
				fmt.Print(string(b))
				return 0
			}
			if b, err := os.ReadFile(filepath.Join(fakeDir(), "pane-text", key)); err == nil {
				fmt.Print(string(b))
				return 0
			}
		}
		if _, err := os.Stat(filepath.Join(fakeDir(), "pane-read-error")); err == nil {
			return fakeErr("pane_not_found", "fake herdr: pane read refused")
		}
		fmt.Print("prompt$ echo hi\nhi\nprompt$\n\n\n\n")
		return 0
	case "pane get":
		// The runtime's own session id for the pane (ranger-base-2hvtv).
		// Absent by default — herdr answers this only for a pane it has
		// identified an agent in, and every reading built on it has to
		// survive not getting one.
		//
		//	pane-session   the claude session uuid to report
		//	pane-agent     the agent kind, for the non-claude arm (default claude)
		if len(args) < 3 {
			return fakeErr("bad_request", "fake herdr: pane get needs a pane id")
		}
		b, err := os.ReadFile(filepath.Join(fakeDir(), "pane-session"))
		if err != nil {
			return fakeErr("not_found", "fake herdr: no agent session on that pane")
		}
		agent := "claude"
		if k, err := os.ReadFile(filepath.Join(fakeDir(), "pane-agent")); err == nil {
			agent = strings.TrimSpace(string(k))
		}
		return fakeOK(fmt.Sprintf(
			`{"type":"pane_info","pane":{"pane_id":%q,"agent":%q,`+
				`"agent_session":{"agent":%q,"kind":"id","source":"herdr:%s","value":%q}}}`,
			args[2], agent, agent, agent, strings.TrimSpace(string(b))))
	case "agent list":
		agents := "[]"
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "agents.json")); err == nil {
			agents = string(b)
		}
		return fakeOK(fmt.Sprintf(`{"type":"agent_list","agents":%s}`, agents))
	case "agent prompt": // real shape: result.agent.agent_status
		// agents-on-prompt (file) replaces the agent listing the moment the
		// prompt is handled — what a session looks like when detection
		// changes between the prompt and the status check that judges it
		// (rangerhq-khc).
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "agents-on-prompt")); err == nil {
			os.WriteFile(filepath.Join(fakeDir(), "agents.json"), b, 0o644)
		}
		// wait-error-on-prompt (file) arms `agent wait` to fail from the
		// moment the prompt is handled — the herdr handoff shape
		// (ranger-base-7t4): the prompt landed against the old server, the
		// server was replaced under it, and the *re-wait* leg is the call
		// that fails. Arming it here rather than up front leaves the
		// launch's own `agent wait` (awaitSettled) working, which is what
		// makes the bead claimed and the unclaim reachable at all.
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "wait-error-on-prompt")); err == nil {
			os.WriteFile(filepath.Join(fakeDir(), "wait-error"), b, 0o644)
		}
		// prompt-crash (file) is the FIRST leg dying with NO ENVELOPE AT
		// ALL: nonzero exit, nothing on stdout, nothing on stderr. It is
		// wait-crash's half for `agent prompt --wait`, and it is the shape
		// ADR 0084 is about — a client child that is signalled, hangs past
		// its deadline or loses its server can die before, during or after
		// the submission herdr makes server-side, and the error carries no
		// envelope, so posse cannot tell which. HerdrCodeOf of it is "",
		// which is why a guard written as "not a timeout" read it as a
		// prompt that never landed. prompt-error cannot make this shape: it
		// always writes an envelope. The file's contents are the exit code,
		// or 3.
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "prompt-crash")); err == nil {
			code := 3
			if n, cerr := strconv.Atoi(strings.TrimSpace(string(b))); cerr == nil && n > 0 {
				code = n
			}
			return code
		}
		// prompt-error (file) makes the prompt fail like a herdr --wait
		// timeout / agent_not_ready — the QA suite's error-path lever.
		// "code|message" spells the error herdr actually returned; a bare
		// code keeps the generic message.
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "prompt-error")); err == nil {
			code, msg, ok := strings.Cut(strings.TrimSpace(string(b)), "|")
			if !ok {
				msg = "fake herdr: prompt refused"
			}
			return fakeErr(code, msg)
		}
		// Two levers hold a --wait prompt in flight, and both record the
		// interval they held it (one file per fake process, so a test
		// reading them back cannot race a writer):
		//
		// prompt-barrier (file, a count N) blocks every prompt until N of
		// them have arrived, then releases them together — a rendezvous
		// barrier. It is what makes "the pass gathers" assertable at any
		// load: a gathered dispatcher reaches N whatever the machine is
		// doing, and a serial one can never reach it, so each of its
		// prompts leaves alone on the barrier's timeout. Budgeting a
		// wall-clock margin instead false-failed a correct dispatcher
		// twice (rangerhq-g6lx, rangerhq-3ig1).
		//
		// prompt-delay-ms (file) is the blunter one: sleep that long, then
		// settle. It is for tests that want a prompt merely slow, not
		// synchronised — the launch lock's held prompt (launchlock_test.go).
		//
		// The barrier counts every prompt this fake dir has seen, so it
		// releases one group of N and every later prompt walks through:
		// arm it only where the test also pins the prompt count.
		//
		// Both holds run under fakeHoldingPrompt, which registers this pid
		// for as long as the leg can still write into fakeDir — see the
		// register above. Barrier legs are registered too even though only
		// the delay one has a release lever: a joining test must be able to
		// see everything the fake is holding, not only what it can end.
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "prompt-barrier")); err == nil {
			if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && n > 0 {
				fakeHoldingPrompt(func() string { return fakeAwaitPrompts(n) })
			}
		} else if b, err := os.ReadFile(filepath.Join(fakeDir(), "prompt-delay-ms")); err == nil {
			if ms, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil {
				fakeHoldingPrompt(func() string { return fakeHeldDelay(time.Duration(ms) * time.Millisecond) })
			}
		}
		return fakeOK(`{"type":"agent_prompted","agent":{"agent_status":"idle"}}`)
	case "agent wait": // settles idle unless wait-status overrides (timeout path)
		// stall-wait-status (file) answers only the wait that asks for a
		// WORKING state — the second reading a stalled prompt gets
		// (promptstall.go, ranger-base-uauvn), and the one reportedagent.go
		// mirrors herdr's own stall contract with. Keyed on the `--until`
		// set because that is what tells the two waits of one leg apart in
		// the argv, the way fakeReadFormat keys on `--format`: every other
		// wait in dispatch asks for idle|done|blocked, so a fake dir with
		// no lever behaves exactly as it did before this one existed.
		//
		// "code|message" is spelled here too, because the arm that matters
		// most is the one where herdr REFUSES to say: a stalled prompt over
		// an unreadable agent must keep its claim, and that is a different
		// outcome from a stall over an idle one.
		if fakeWaitAsksWorking(args) {
			if b, err := os.ReadFile(filepath.Join(fakeDir(), "stall-wait-status")); err == nil {
				st := strings.TrimSpace(string(b))
				if code, msg, isErr := strings.Cut(st, "|"); isErr {
					return fakeErr(code, msg)
				}
				return fakeOK(fmt.Sprintf(`{"type":"agent_wait","agent":{"agent_status":%q}}`, st))
			}
		}
		// wait-crash (file) is the wait leg dying with NO ENVELOPE AT ALL:
		// nonzero exit, nothing on stdout, nothing on stderr. That is the
		// one shape wait-error cannot make, and it is the shape of the
		// measured incident (ranger-base-2mqp3): the child was signalled,
		// so `herdr agent wait … --timeout 900000: signal: interrupt` came
		// back through Herdr.Run's last arm as an untyped Die naming the
		// call. HerdrCodeOf of it is "", so every guard that branches on a
		// code reads it as "not that code" — which is why dispatch's
		// hand-back, written as "not a timeout", used to spend it as a
		// failed prompt. The file's contents are the exit code, or 3.
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "wait-crash")); err == nil {
			code := 3
			if n, cerr := strconv.Atoi(strings.TrimSpace(string(b))); cerr == nil && n > 0 {
				code = n
			}
			return code
		}
		// wait-error (file) fails the wait leg itself — what a server that
		// went away under an in-flight prompt returns. "code|message" like
		// prompt-error.
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "wait-error")); err == nil {
			code, msg, ok := strings.Cut(strings.TrimSpace(string(b)), "|")
			if !ok {
				msg = "fake herdr: wait refused"
			}
			return fakeErr(code, msg)
		}
		return fakeOK(fmt.Sprintf(`{"type":"agent_wait","agent":{"agent_status":%q}}`, fakeWaitStatus()))
	case "agent read": // plain text with the escapes in it, like the real CLI
		// composer-ansi (file) is the screen THIS fake shows when posse asks
		// for the attributes rather than the characters — the second read
		// ranger-base-6o7wm's ghost discriminator is taken through
		// (ghostbox.go). Served verbatim, escapes and all, because the whole
		// subject is bytes herdr's other readings strip.
		//
		// agent-read-error (file, "code|message") is the failure arm: a herdr
		// that will not read the pane must leave every caller judging the box
		// exactly as it did before the reading existed.
		//
		// The DEFAULT is a screen with no prompt mark in it at all, not an
		// error: every test in this package that arms a composer through
		// explain-rules and never thinks about the escapes then runs the real
		// reading and gets "not a ghost" out of it, which is the answer that
		// leaves it behaving as it always has.
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "agent-read-error")); err == nil {
			code, msg, ok := strings.Cut(strings.TrimSpace(string(b)), "|")
			if !ok {
				msg = "fake herdr: agent read refused"
			}
			return fakeErr(code, msg)
		}
		// The FORMAT is part of the argv, and serving the escapes whatever
		// was asked for is how this fake stops being able to refuse. herdr
		// answers `agent read --format text` with the SAME screen and the
		// attributes gone — the two readings are measured side by side in
		// ghostbox.go's corpus note — so a fake that dispatched on the verb
		// pair alone left `--format ansi` unpinned: posse could ask for text,
		// find no dim run anywhere on any screen, call every suggestion a
		// typed hold, and this suite would stay green over the whole of
		// ranger-base-6o7wm (measured 2026-09-11: the substitution survived
		// arm2 and arm3 of internal/posse, ranger-base-bettd).
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "composer-ansi")); err == nil {
			if fakeReadFormat(args) != "ansi" {
				fmt.Print(fakeStripEscapes(string(b)))
				return 0
			}
			fmt.Print(string(b))
			return 0
		}
		fmt.Print("prompt$ echo hi\nhi\nprompt$\n")
		return 0
	case "agent get":
		// `agent get <pane>` — the ONE reading that answers for a pane
		// labelled through `pane report-agent`, which `agent explain`
		// refuses outright (ranger-base-8eqaa). Absent lever means the real
		// 0.9.1 answer for a pane with no agent in it: an error, which is
		// what every caller of this fake got before the lever existed and
		// what keeps the reported route unreachable unless a test asks for
		// it.
		//
		//	reported-agent   "<label>|<status>" — the label and the state
		//	                 whoever reported it stated. A bare label means
		//	                 idle; an EMPTY status means the authority has
		//	                 said nothing yet (herdr's "unknown").
		//	agent-get-error  "code|message" — the read fails (the lever shape
		//	                 every other arm here uses)
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "agent-get-error")); err == nil {
			code, msg, ok := strings.Cut(strings.TrimSpace(string(b)), "|")
			if !ok {
				msg = "fake herdr: agent get refused"
			}
			return fakeErr(code, msg)
		}
		b, err := os.ReadFile(filepath.Join(fakeDir(), "reported-agent"))
		if err != nil || len(args) < 3 {
			return fakeErr("agent_not_found", "fake herdr: no agent on that pane")
		}
		label, status, ok := strings.Cut(strings.TrimSpace(string(b)), "|")
		if !ok {
			status = "idle"
		}
		return fakeOK(fmt.Sprintf(`{"type":"agent_info","agent":{"agent":%q,"agent_status":%q,"pane_id":%q}}`,
			label, status, args[2]))
	case "pane send-text":
		// The reported route's delivery. Recorded in calls.log like
		// everything else, which is how a test pins that the text went in
		// this way and not through `agent prompt`.
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "send-text-error")); err == nil {
			code, msg, ok := strings.Cut(strings.TrimSpace(string(b)), "|")
			if !ok {
				msg = "fake herdr: send-text refused"
			}
			return fakeErr(code, msg)
		}
		return fakeOK(`{"type":"pane_send_text"}`)
	case "pane send-keys":
		return fakeOK(`{"type":"pane_send_keys"}`)
	case "pane process-info":
		// The LIVENESS half of the reported reading (ADR 0061 D3.2,
		// ranger-base-nm5i6). Three fields of a rich answer: the pane's own
		// shell, and the pid and executable NAME of each process herdr says
		// is in its foreground (the name is ranger-base-m5rdy's — an exec'd
		// launch line gives the runtime the shell's own pid, so the pid alone
		// stopped telling a live seat from a bare prompt).
		//
		//	pane-foreground     "<shell_pid>|<pid>[:<name>][,<pid>[:<name>]…]"
		//	                    — what herdr reports for this pane. A
		//	                    foreground pid equal to the shell's AND named
		//	                    as this box's own shell is a pane sitting at a
		//	                    bare prompt; anything else is something holding
		//	                    the tty. `<name>` defaults to `sh`, so every
		//	                    fixture written before ranger-base-m5rdy still
		//	                    describes a pane that is NOT at a prompt —
		//	                    which is the direction a stale fixture must
		//	                    fail in (atShell is the lever that arms the
		//	                    other one, and it asks the predicate's own
		//	                    resolver for the name).
		//	process-info-error  "code|message" — the read fails, which is the
		//	                    concession arm: not evidence that the pane is
		//	                    at a shell, so a label stands on its own.
		//
		// The DEFAULT is a LIVE pane, and it has to be the default for the
		// same reason `pane report-agent` defaults present: a fake that put
		// the shell in the foreground unless asked would make every reported
		// label read stale, every reported pane unpromptable, and the whole
		// route unreachable through this fake while its own pins stayed
		// green. The numbers are the measured ones (ADR 0061 Claims fact 2:
		// shell_pid 34661, `sleep` at 82630).
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "process-info-error")); err == nil {
			code, msg, ok := strings.Cut(strings.TrimSpace(string(b)), "|")
			if !ok {
				msg = "fake herdr: pane process-info refused"
			}
			return fakeErr(code, msg)
		}
		shell, fg := "34661", "82630"
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "pane-foreground")); err == nil {
			if s, f, ok := strings.Cut(strings.TrimSpace(string(b)), "|"); ok {
				shell, fg = s, f
			}
		}
		var procs []string
		for _, row := range strings.Split(fg, ",") {
			pid, name, ok := strings.Cut(strings.TrimSpace(row), ":")
			if !ok {
				name = "sh"
			}
			if pid != "" {
				procs = append(procs, fmt.Sprintf(`{"pid":%s,"argv0":%q,"name":%q}`, pid, name, name))
			}
		}
		return fakeOK(fmt.Sprintf(`{"type":"pane_process_info","process_info":{"shell_pid":%s,"foreground_process_group_id":%s,"foreground_processes":[%s]}}`,
			shell, shell, strings.Join(procs, ",")))
	case "pane report-agent":
		// The verb an outside authority states a pane's agent label through,
		// and the one thing a `detection: reported` launch reads before it
		// spends anything (ADR 0061 D2, ranger-base-rx7l7). Only its
		// `--help` is ever asked for from posse — HasReportAgent reads the
		// EXIT CODE and parses no text, because clap exits 0 for a
		// subcommand it has and nonzero for one it does not.
		//
		// PRESENT is the default, and it has to be: this fake models herdr
		// 0.9.1 everywhere else in this file (the reported route, `agent
		// get`, the 5000ms stall window), and a fake that answered "no such
		// verb" by default would be a 0.8.2 wearing a 0.9.1's answers.
		//
		//	no-report-surface (file)  this build has no such subcommand — the
		//	                          0.8.2 shape, which is the second
		//	                          refusing state of the launch row
		//	report-surface-hang (file)
		//	                          the call blows its deadline: UNKNOWN,
		//	                          which must refuse NOTHING. Spelled as a
		//	                          sleep past the control timeout rather
		//	                          than as an exit code, because an exit
		//	                          code is exactly what this reading must
		//	                          not confuse it with.
		// The hang is checked FIRST, and that order is the contract: a box
		// whose herdr both lacks the verb and cannot answer reads UNKNOWN,
		// because the reading has no way to tell those apart and UNKNOWN is
		// the one that refuses nothing. A fake that answered "no such verb"
		// while hung would let a test arm both and pin the weaker rule.
		if _, err := os.Stat(filepath.Join(fakeDir(), "report-surface-hang")); err == nil {
			time.Sleep(5 * time.Second)
		}
		if _, err := os.Stat(filepath.Join(fakeDir(), "no-report-surface")); err == nil {
			return fakeErr("bad_request", "fake herdr: unrecognized subcommand 'report-agent'")
		}
		if containsString(args, "--help") {
			fmt.Println("Report an agent label for a pane\n\nUsage: herdr pane report-agent [OPTIONS] <PANE>")
			return 0
		}
		return fakeOK(`{"type":"pane_report_agent"}`)
	case "agent explain": // a BARE object, like the real `explain --json`
		// `explain --agent <label> --file <screen>` is a different question
		// from `explain <pane>`: it is AgentManifest asking whether herdr
		// has a manifest for one LABEL at all, and it is what decides the
		// prompt route (reportedagent.go). The lever names the labels this
		// herdr was compiled with; absent means every label is known, which
		// is the answer every test that predates the lever needs.
		//
		//	herdr-kinds   space-separated labels this fake has manifests for
		//	explain-agent-error
		//	              this herdr answers the LABEL question neither way:
		//	              the UNKNOWN reading (ADR 0013 §1), which is the
		//	              third answer and the one that must refuse nothing —
		//	              a herdr that cannot be asked is never a "no"
		//	              (ranger-base-d8riq). Separate from explain-error,
		//	              which arms `explain <pane>`, a different question.
		if want := fakeExplainAgentArg(args); want != "" {
			if _, err := os.Stat(filepath.Join(fakeDir(), "explain-agent-error")); err == nil {
				return fakeErr("bad_request", "fake herdr: this build cannot explain a label")
			}
			kinds, err := os.ReadFile(filepath.Join(fakeDir(), "herdr-kinds"))
			if err == nil && !containsString(strings.Fields(string(kinds)), want) {
				fmt.Printf(`{"agent":%q,"fallback_reason":"unknown_agent","manifest_version":null}`+"\n", want)
				return 0
			}
			fmt.Printf(`{"agent":%q,"fallback_reason":null,"manifest_version":"2026.09.28.1"}`+"\n", want)
			return 0
		}
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "explain-error")); err == nil && fakeExplainErrorArmed() {
			code, msg, ok := strings.Cut(strings.TrimSpace(string(b)), "|")
			if !ok {
				msg = "fake herdr: cannot explain"
			}
			return fakeErr(code, msg)
		}
		// `explain <pane>` over a pane whose label came from `pane
		// report-agent` — the real 0.9.1 refuses it when the pane holds a
		// runtime it has no manifest for, and that refusal is the
		// discriminator posse's one detection reading routes on (ADR 0061
		// D3.1, ranger-base-nm5i6; MEASURED shape in reportedagent.go's head
		// comment). Derived from the same two levers the reported route
		// already reads — a label in `reported-agent` that `herdr-kinds` does
		// not name — rather than given a lever of its own, because every pin
		// of the reported arm could otherwise be satisfied by the detected
		// path instead.
		//
		// AND IT IS NOT THE LABEL THAT DECIDES, which is what this branch
		// assumed until ranger-base-xdaw9 ("a fake that could be armed
		// reported-but-explainable would be a herdr that has never existed").
		// That herdr is 0.9.1. MEASURED 2026-11-11 on this box: `pane
		// report-agent --agent fakebob-xdaw9` over a pane running a live
		// claude left `agent get` answering `{"agent":"fakebob-xdaw9",
		// "agent_status":"idle"}` while `agent explain <pane>` went on
		// answering `agent: claude, state: blocked` off its own manifest. The
		// report overrides the LABEL; it does not blind herdr's detection.
		// That is the one pane shape where posse's delivery route and herdr's
		// detection disagree about who holds the keyboard, and it is the shape
		// refuseWithoutComposerPane exists for — so the fake must be able to
		// be in it, derived the same way: explain answers a DETECTION when
		// explain-agent-name names a kind `herdr-kinds` has a manifest for,
		// and refuses otherwise.
		//
		// AFTER explain-error, so a test that arms its own code still gets it:
		// that lever is about a herdr that went away, which can happen over
		// any pane.
		if b, err := os.ReadFile(filepath.Join(fakeDir(), "reported-agent")); err == nil && len(args) > 2 {
			label, _, _ := strings.Cut(strings.TrimSpace(string(b)), "|")
			kinds, kerr := os.ReadFile(filepath.Join(fakeDir(), "herdr-kinds"))
			detected := ""
			if d, derr := os.ReadFile(filepath.Join(fakeDir(), "explain-agent-name")); derr == nil {
				detected = strings.TrimSpace(string(d))
			}
			known := func(name string) bool {
				return kerr == nil && containsString(strings.Fields(string(kinds)), name)
			}
			if !known(label) && !known(detected) {
				return fakeErr("agent_explain_unavailable", "fake herdr: "+args[2]+" does not have a detected agent label")
			}
		}
		fmt.Println(fakeExplain())
		return 0
	case "agent send-keys":
		// What the keypress does to the screen, as a lever:
		//   send-keys-clears  the screen goes away and the agent settles idle
		//   send-keys-rule    a different screen is underneath it
		//   neither           the screen is still drawn afterwards — grok's
		//                     splash, whose composer takes the prompt anyway
		if _, err := os.Stat(filepath.Join(fakeDir(), "send-keys-clears")); err == nil {
			os.WriteFile(filepath.Join(fakeDir(), "wait-status"), []byte("idle"), 0o644)
			os.Remove(filepath.Join(fakeDir(), "explain-rule"))
		} else if b, err := os.ReadFile(filepath.Join(fakeDir(), "send-keys-rule")); err == nil {
			os.WriteFile(filepath.Join(fakeDir(), "explain-rule"), b, 0o644)
		}
		return fakeOK(`{"type":"agent_send_keys"}`)
	}
	return fakeErr("bad_request", "fake herdr: unhandled "+strings.Join(args, " "))
}

// fakeExplainErrorArmed reports whether the explain-error lever is live on
// THIS call. The two countdowns place the failure at either end of a window:
//
//	explain-error-after N  answer N explains normally, then error from the
//	                       next one on — a herdr that went away mid-window
//	                       (rangerhq-lhy2), early polls answered, a late one
//	                       not.
//	explain-error-for N    error the FIRST N explains, then answer normally
//	                       from N+1 on — the other ordering: herdr away at
//	                       the start of the window and back for the rest of
//	                       it (ranger-base-3wc7). It is the arm that keeps a
//	                       fix from being "an error anywhere in the window
//	                       wins", so lastErr must not outlive the guesses
//	                       that followed it.
//
// explain-error-for wins if both are set; there is no ordering that wants
// both, and silently composing two countdowns would make either one's number
// mean something other than what it says.
//
// Both count CALLS because the only other way to place an error at one end
// of the window is a wall clock, and a wall-clock timer races the launch's
// own setup: the first `agent explain` of a fake-herdr launch lands ~305ms
// after the test body starts on an idle box (measured 2026-08-29, 10 runs,
// spread 293-340ms) and later than that on a loaded one. At the late end
// that made "arm it at 700ms, after some guesses" silently mean "arm it
// before the first guess", and the test measured the opposite window
// (ranger-base-4pjw, ~1 red in 3 on the operator's box). At the early end
// the same race is silent instead of red: a 300ms timer that removed
// explain-error beat the first explain 12 times out of 12, so the window
// held no error at all and the test measured nothing (ranger-base-3wc7).
// Each fake call is its own process, so the count lives in the file, the way
// explain-fallback's does.
func fakeExplainErrorArmed() bool {
	// Only a countdown that has RUN OUT disarms: an unreadable number leaves
	// the error armed, the way explain-error-after's does, so a typo in a
	// fixture cannot quietly turn explain-error off and make a test that
	// asserts an absence pass for the wrong reason.
	forP := filepath.Join(fakeDir(), "explain-error-for")
	if b, err := os.ReadFile(forP); err == nil {
		n, numErr := strconv.Atoi(strings.TrimSpace(string(b)))
		if numErr != nil {
			return true
		}
		if n <= 0 {
			return false // the countdown is spent: herdr is back
		}
		os.WriteFile(forP, []byte(strconv.Itoa(n-1)), 0o644)
		return true
	}
	p := filepath.Join(fakeDir(), "explain-error-after")
	b, err := os.ReadFile(p)
	if err != nil {
		return true
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(b)))
	if err != nil || n <= 0 {
		return true
	}
	os.WriteFile(p, []byte(strconv.Itoa(n-1)), 0o644)
	return false
}

// fakePaneReadNth is how many times this pane has been read, counting the
// call being served: 1 for the first, 2 for the second. The count is kept in
// a file for the reason every other fake countdown is — each fake call is a
// separate process, so there is nowhere else to put it — and it is bumped on
// every `pane read` whether or not a numbered fixture exists, so a test that
// arms one mid-run still gets the real ordinal.
func fakePaneReadNth(key string) int {
	p := filepath.Join(fakeDir(), "pane-read-nth", key)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return 1
	}
	n := 0
	if b, err := os.ReadFile(p); err == nil {
		n, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	n++
	os.WriteFile(p, []byte(strconv.Itoa(n)), 0o644)
	return n
}

// fakeExplainAgentArg returns the --agent value on an `agent explain` call,
// or "" when there is none. Its presence is what separates the manifest
// question (explain --agent X --file f) from the screen question (explain
// <pane>) — the real herdr answers both through one verb.
func fakeExplainAgentArg(args []string) string {
	for i := 0; i+1 < len(args); i++ {
		if args[i] == "--agent" {
			return args[i+1]
		}
	}
	return ""
}

// fakeExplain answers `agent explain --json` in one of the two shapes a real
// herdr emits (rangerhq-3hb5), because the readiness gate is built on the
// difference. By default the state is SEEN — a named rule, the visible_*
// flag, no fallback reason — which is what any settled pane looks like.
//
// Levers:
//
//	explain-rule      the rule id that produced the state (default fake_<state>)
//	explain-region    the screen region that rule read (default fake_region)
//	explain-priority  the priority it won at (default 1000)
//	                  Both ride on `matched_rule` beside the id, because a
//	                  real herdr emits all three and has since at least
//	                  0.8.0 — MEASURED on 0.9.1 in AgentDetection.Rule's own
//	                  comment — and the settle refusal names them
//	                  (blockedsettle.go). They are levers rather than
//	                  constants so a pin can arm the real values a measured
//	                  screen produced.
//	explain-state     the state `explain` reports, when it must differ from
//	                  the one `agent wait` settled on — the two are one
//	                  reading in herdr, but sampled at different instants
//	explain-fallback  answer with herdr's GUESS instead: matched_rule null,
//	                  visible_idle false, default_known_agent_idle_fallback.
//	                  A number counts down — that many guesses, then seen,
//	                  which is the boot race. Empty means guess forever.
//	explain-rules     a raw JSON array spliced in as `evaluated_rules` —
//	                  herdr's own working, on BOTH shapes (a real herdr
//	                  evaluates every rule whatever matched, and the region
//	                  previews in those entries are what panework.go reads).
//	                  Absent means the key is absent, which is what an older
//	                  herdr emits and what WhatHerdrSaw must survive.
//	explain-error     `explain` fails outright (see the fake's error lever)
//	explain-error-after
//	                  a countdown: that many explains are answered before
//	                  explain-error arms, for a herdr that goes away partway
//	                  through the window
//	explain-error-for a countdown the other way: that many explains fail
//	                  before explain-error disarms, for a herdr that is away
//	                  at the start of the window and back for the rest of it
func fakeExplain() string {
	state := fakeWaitStatus()
	if b, err := os.ReadFile(filepath.Join(fakeDir(), "explain-state")); err == nil {
		state = strings.TrimSpace(string(b))
	}
	if b, err := os.ReadFile(filepath.Join(fakeDir(), "explain-fallback")); err == nil {
		n, numErr := strconv.Atoi(strings.TrimSpace(string(b)))
		counted := numErr == nil
		if !counted || n > 0 { // no count means guess forever
			if counted {
				os.WriteFile(filepath.Join(fakeDir(), "explain-fallback"), []byte(strconv.Itoa(n-1)), 0o644)
			}
			return fmt.Sprintf(`{%s"state":%q,"matched_rule":null,"visible_idle":false,`+
				`"visible_blocker":false,"visible_working":false,`+
				`"fallback_reason":"default_known_agent_idle_fallback"%s}`, fakeExplainAgent(), state, fakeExplainRules())
		}
	}
	rule := "fake_" + state
	if b, err := os.ReadFile(filepath.Join(fakeDir(), "explain-rule")); err == nil {
		rule = strings.TrimSpace(string(b))
	}
	region := "fake_region"
	if b, err := os.ReadFile(filepath.Join(fakeDir(), "explain-region")); err == nil {
		region = strings.TrimSpace(string(b))
	}
	priority := "1000"
	if b, err := os.ReadFile(filepath.Join(fakeDir(), "explain-priority")); err == nil {
		priority = strings.TrimSpace(string(b))
	}
	return fmt.Sprintf(`{%s"state":%q,"matched_rule":{"id":%q,"region":%q,"priority":%s,"state":%q},`+
		`"visible_idle":%t,"visible_blocker":%t,"visible_working":%t,`+
		`"fallback_reason":null%s}`,
		fakeExplainAgent(), state, rule, region, priority, state, state == "idle", state == "blocked", state == "working", fakeExplainRules())
}

// fakeExplainAgent splices herdr's own `agent` field — the manifest label its
// DETECTION resolved for the pane — in as the head of either shape.
//
//	explain-agent-name   the label `explain <pane>` reports. ABSENT means the
//	                     key is absent, which is a herdr that does not emit it
//	                     and the reading every consumer must survive; it is
//	                     also what keeps every test written before
//	                     ranger-base-xdaw9 reading the same bytes it did.
//
// It is NOT explain-agent-error, which arms the other `explain` question
// entirely (`--agent <label> --file <screen>`, AgentManifest's probe).
func fakeExplainAgent() string {
	b, err := os.ReadFile(filepath.Join(fakeDir(), "explain-agent-name"))
	if err != nil {
		return ""
	}
	return fmt.Sprintf(`"agent":%q,`, strings.TrimSpace(string(b)))
}

// fakeExplainRules splices the explain-rules lever in, as the `,"..."` tail
// of either shape. It rides on BOTH of them since ranger-base-htafy: herdr
// evaluates every manifest rule whatever matched, and the screen regions
// those entries preview are what says whether a settled pane is waiting on
// its own background work or holding an unsent prompt (panework.go). Absent
// means the key is absent — an older herdr, and what the readings must
// survive.
func fakeExplainRules() string {
	b, err := os.ReadFile(filepath.Join(fakeDir(), "explain-rules"))
	if err != nil {
		return ""
	}
	return `,"evaluated_rules":` + strings.TrimSpace(string(b))
}

// fakeWaitStatus is the state the fake settles on: idle unless the
// wait-status lever says otherwise. `agent explain` reports the same state,
// because in a real herdr they are one reading.
func fakeWaitStatus() string {
	if b, err := os.ReadFile(filepath.Join(fakeDir(), "wait-status")); err == nil {
		return strings.TrimSpace(string(b))
	}
	return "idle"
}

// fakeInterleave is rangerhq-3a5t's race harness: a lever that makes
// another process write a file at the exact instant the prune's per-id
// query is answered — i.e. inside the window between prunable() proving a
// workspace dead and the unlink acting on that proof. The fake herdr is a
// separate process (the test binary re-execs it), so this is a real
// concurrent write and not a hook the code under test knows about.
//
// The lever is `interleave-write` in the fake dir: line 1 the workspace id
// to fire on, line 2 the path to write, the rest the content. It fires once
// and removes itself, so a re-check under the lock sees a settled world
// rather than a race that can never end.
func fakeInterleave(id string) {
	p := filepath.Join(fakeDir(), "interleave-write")
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	parts := strings.SplitN(string(b), "\n", 3)
	if len(parts) < 3 || parts[0] != id {
		return
	}
	os.Remove(p)
	os.MkdirAll(filepath.Dir(parts[1]), 0o755)
	os.WriteFile(parts[1], []byte(parts[2]), 0o644)
}

// fakeProbeLaunchLock answers, from the fake herdr's own process, whether
// the launcher lock was held while a workspace create was in flight. It has
// to be asked from another process to mean anything: flock is per open file
// description, so the creating process asking itself would always find it
// free. The lever is `probe-launch-lock` holding the lock path; the answer
// lands in `launch-lock-probe` as "held" or "free".
func fakeProbeLaunchLock() {
	b, err := os.ReadFile(filepath.Join(fakeDir(), "probe-launch-lock"))
	if err != nil {
		return
	}
	ans := "held"
	f, err := os.OpenFile(strings.TrimSpace(string(b)), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		// Never "held": a lock file this probe cannot even open is a probe
		// that measured nothing, and reporting that as contention would let
		// a create that takes no lock at all pass for one that does.
		ans = "unknown: " + err.Error()
	} else {
		if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
			ans = "free"
			syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		}
		f.Close()
	}
	os.WriteFile(filepath.Join(fakeDir(), "launch-lock-probe"), []byte(ans), 0o644)
}

// fakeUnhideWhenLocked is ranger-base-rrg2's lever: a workspace hidden from
// `workspace list` becomes visible the moment the launcher lock is HELD.
//
// That is the window the preflight cannot cover, planted from outside the
// process under test: a listing read before the lock does not show the
// workspace, and every listing the destructive tail takes does. It is keyed
// to the lock rather than to a call count on purpose — a count is a fixture
// about how many listings each phase happens to take today, and would go
// green (or red) on any change to either that has nothing to do with the
// race.
//
// Held is measured the way fakeProbeLaunchLock measures it, and for the same
// reason: flock is per open file description, so only another process can
// tell contended from free.
//
// The lever is `unhide-when-locked` holding the lock path; it fires once and
// takes `hidden-from-list` with it, so the world it reveals is settled.
//
// `unhide-after-bd` BESIDE IT HOLDS IT SHUT until the pass has reached a
// named phase (ranger-base-r5546): its contents are a substring of a bd
// command line, and the lever will not fire until that line is in
// bd-calls.log. "The lock is held" is a statement about the destructive
// TAIL and not about which phase of the pass is running, and a pass takes
// the lock in more than one of them — the reap and the land sweep both run
// before the ready scan and both can list workspaces under it. A fixture
// that needs the world to change between two particular phases has to say
// which, or it inherits whichever order the box gave it that run.
func fakeUnhideWhenLocked() {
	p := filepath.Join(fakeDir(), "unhide-when-locked")
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	f, err := os.OpenFile(strings.TrimSpace(string(b)), os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return // measured nothing; leave the plant hidden rather than guess
	}
	defer f.Close()
	if syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB) == nil {
		syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		return // free: the pass is still in its preflight
	}
	if !fakeBdLogHas(filepath.Join(fakeDir(), "unhide-after-bd")) {
		return // held: but the pass has not reached the phase this plant is about
	}
	os.Remove(p)
	os.Remove(filepath.Join(fakeDir(), "hidden-from-list"))
}

// fakeBdLogHas is the `unhide-after-bd` gate: true when there is no such
// plant, or when the bd command line it names is already in bd-calls.log.
//
// Checked AFTER the lock verdict, so it narrows the window rather than
// replacing it: the lever still fires only under the lock, and now only
// under a lock taken past the phase the plant names.
func fakeBdLogHas(plant string) bool {
	b, err := os.ReadFile(plant)
	if err != nil {
		return true
	}
	want := strings.TrimSpace(string(b))
	if want == "" {
		return true
	}
	log, _ := os.ReadFile(filepath.Join(fakeDir(), "bd-calls.log"))
	return strings.Contains(string(log), want)
}

// fakeNextWSID hands out w1, w2, … per fake dir, monotonically.
func fakeNextWSID() int {
	p := filepath.Join(fakeDir(), "ws-counter")
	n := 0
	if b, err := os.ReadFile(p); err == nil {
		n, _ = strconv.Atoi(strings.TrimSpace(string(b)))
	}
	n++
	os.WriteFile(p, []byte(strconv.Itoa(n)), 0o644)
	return n
}

// ─── harness ─────────────────────────────────────────────────────────────────

// fakeDirs is the per-test fake-substrate state directory, keyed on the
// *testing.T itself. It replaces the $RHQ_FAKE_DIR the parent used to read
// back out of its own environment: nothing process-global, so the setter
// keeps t.Parallel. A test that builds two backends gets the second one's
// directory from fakeDirOf, which is what reading $RHQ_FAKE_DIR gave too.
//
// The KEY is the T and not t.Name() because `go test -count=2` runs the same
// name twice, and with t.Parallel both copies are resumed together: two live
// tests, one key, and each one's Cleanup deleting the other's entry. Measured
// as five FAILs under -count=3 that were green at -count=1 (ranger-base-pj87l).
// The pointer is unique per run by construction, so -count is a non-question.
var fakeDirs sync.Map

// hermeticRun numbers the calls to hermetic so each RUN of a test gets its
// own worktree root — see the comment at the assignment.
var hermeticRun atomic.Int64

func setFakeDir(t *testing.T, dir string) {
	t.Helper()
	fakeDirs.Store(t, dir)
	t.Cleanup(func() { fakeDirs.Delete(t) })
}

// fakeDirOf is this test's fake-substrate state directory — the one
// newTestBackend made, or a fresh one for a test that drives a fake without
// building a backend.
func fakeDirOf(t *testing.T) string {
	t.Helper()
	if v, ok := fakeDirs.Load(t); ok {
		return v.(string)
	}
	dir := gitTempDir(t)
	setFakeDir(t, dir)
	return dir
}

// fakeBinFor links this test binary into the test's own fake dir under name
// and returns the link. Exec'd through it, the child's argv[0] is inside
// that directory, which is how fakeDir finds per-test state with nothing
// exported (ADR 0047 D1). The name is for the reader and for `ps`: TestMain
// dispatches on the verb, not on argv[0].
func fakeBinFor(t *testing.T, name string) string {
	t.Helper()
	bin := filepath.Join(fakeDirOf(t), name)
	if _, err := os.Lstat(bin); err == nil {
		return bin
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(exe, bin); err != nil && !os.IsExist(err) {
		t.Fatal(err)
	}
	return bin
}

// fakeHerdrSeat is the fake herdr's one seat, both halves (ADR 0076 §2's
// Seat): workspace w1 and its root pane w1:p1, which is what every fixture
// in this package seeds. Since ranger-base-k0hd6 posse's addressing plumbing
// takes a Seat and not a pane string, so the pins that used to pass "w1:p1"
// pass this — and they pass the WHOLE seat, because handing an occupant half
// a Seat is the thing that bead removed from the dispatch path.
var fakeHerdrSeat = Seat{Session: "w1", Pane: "w1:p1"}

func newTestBackend(t *testing.T) (*HerdrBackend, string) {
	t.Helper()
	home := gitTempDir(t)
	fake := gitTempDir(t)
	setFakeDir(t, fake)
	b := &HerdrBackend{App: hermetic(t, NewAppAt(home)), H: Herdr{Bin: fakeBinFor(t, "herdr")}}
	captureWarn(t, b)
	return b, fake
}

// hermetic gives an App the two fake-by-construction defaults every launch
// path in a test needs, like RHQ_FAKE_HERDR above. Both fields are nil on a
// real App and nil means the operator's own box (app.go), so a test that
// leaves them there measures the machine the suite happens to be running on
// and is red per-day, not per-commit.
//
//   - ModelLister: an unconfigured lister reads no keychain and reaches no
//     network, and the availability preflight takes that as UNKNOWN and
//     launches the tier exactly as asked (modelavail.go). Tests that want
//     the preflight to DO something seed the snapshot or set this field.
//   - Load1: the load guard (loadguard.go) otherwise reads this box's
//     1-minute load average, and refuses every launch in the test when it
//     is over `load_guard:`. Quiet by construction; the tests that want the
//     guard to fire set this field.
//   - TopCPU: the guard's culprit line otherwise forks `ps` and names
//     whatever the suite's own machine is running. An empty table renders
//     nothing, so a refusal in a test says only what the test set up; the
//     tests that want culprits named supply rows.
//   - PlanUsageDir: empty is ~/.cache/posse/plan-usage, ONE directory per
//     BOX by design (ADR 0080 D11) — every posse process on one Claude
//     login shares that snapshot, which is the whole point of it. In this
//     binary $HOME is one temp home and CLAUDE_CONFIG_DIR is cleared, so
//     the shipped resolution gives all ~2000 tests one key and one file:
//     a 429 cooldown one test's fake endpoint writes would be honoured by
//     the next test's read, and a test asserting the snapshot is ABSENT
//     would be red or green depending on who ran before it. Per test it is
//     per path. Tests that want to WATCH the sharing point two Apps at the
//     same dir on purpose (planlogin_qa_test.go).
//   - WorktreeRootDefault: nil is ~/.posse/worktrees, ONE directory for the
//     whole binary now that $HOME is per binary (TestMain). SessionTreePath
//     is <root>/<repo basename>/<session>, every test repo is a t.TempDir
//     whose first basename is 001, and three tests launch a session named
//     `crew` — so one shared root is one worktree path for three different
//     repos (ADR 0047 §1). Per test it is per path. It stays UNDER $HOME so
//     WorktreeRoot's one placement rule still runs on it for real.
//
// It is a named function rather than four lines inside newTestBackend
// because a test that builds its OWN App and swaps it behind the backend
// silently drops every default installed here — which is what left the
// promote/launch rehearsal reading the live loadavg (ranger-base-w4fb).
// Adopt an App with this, and adding the next default covers both sites.
func hermetic(t *testing.T, a *App) *App {
	t.Helper()
	a.ModelLister = &ModelLister{}
	a.Load1 = func() (float64, error) { return 0, nil }
	a.TopCPU = func() ([]Proc, error) { return nil, nil }
	a.PlanUsageDir = filepath.Join(t.TempDir(), "plan-usage")
	// HookSightingsDir: empty is ~/.cache/posse/hook-sightings, ONE
	// directory per BOX by design (ADR 0092 D10) — a sighting is a box-wide
	// fact and one binary serves every home. In this binary $HOME is one
	// temp home, so the shipped resolution gives all ~2000 tests one store,
	// and four test files drive `gates push-scan` or `gates vuln-private-
	// scan` with no cache isolation of their own: without this seam a
	// sweep pin would read their scratch repos and a `no G12` pin would be
	// green or red depending on who ran before it. Per test it is per path.
	// The WRITER is not seamed and does not need to be — it runs inside the
	// process a hook execs and takes no App — so the tests that mean to
	// measure a real write still isolate XDG_CACHE_HOME themselves
	// (hooksighting_qa_test.go).
	a.HookSightingsDir = filepath.Join(t.TempDir(), "hook-sightings")
	// Under whatever $HOME is current: the binary's temp home for almost
	// every test, and a test that set its own (wtqaHome, wtApp) gets one
	// under that instead — either way the under-$HOME rule holds by
	// construction rather than by waiver.
	// Per RUN and not per NAME: `go test -count=2` gives two live tests one
	// name, and with t.Parallel they are resumed together — the second finds
	// the first's session tree already cut and reports "exists and is not a
	// git worktree", which is a fixture collision wearing a product refusal's
	// clothes. Measured as five FAILs at -count=3 that were green at
	// -count=1 (ranger-base-pj87l). Repeat runs are how this shop measures a
	// flake rate, so the mode has to work.
	a.WorktreeRootDefault = filepath.Join(os.Getenv("HOME"), "worktrees",
		t.Name(), strconv.FormatInt(hermeticRun.Add(1), 10))
	return a
}

// captureWarn points a test backend's warning stream at a per-test buffer.
// A nil Warn is os.Stderr (herdrback.go), and for a test binary that is two
// harms at once (ranger-base-ihd2):
//
//   - Blind assertions. planLaunch passes b.warnWriter() to
//     EnsureSessionTree, TierPreflight and LoadHigh, so a test asserting on
//     the writer it handed CreateSession/RelaunchSession reads a stream
//     those lines never enter — the guard cannot fail, and the regression it
//     names lands green (measured on ranger-base-ljiu).
//   - Misattributed failures. `go test` suppresses a passing package's
//     output and dumps the whole buffered stream only when the package
//     fails, so a passing test's warning surfaces directly above whichever
//     OTHER test failed. ranger-base-ljiu was filed off exactly that shape.
//
// io.Discard would fix the second and make the first worse. The buffer is
// dumped through t.Logf on failure, which attributes it to the test that
// provoked it. A test that wants to READ the stream asks warnBuf, or sets
// its own Warn.
func captureWarn(t *testing.T, b *HerdrBackend) {
	t.Helper()
	buf := &syncBuf{}
	b.Warn = buf
	t.Cleanup(func() {
		if t.Failed() {
			if s := buf.String(); s != "" {
				t.Logf("b.Warn (the launch's warning stream):\n%s", s)
			}
		}
	})
}

// warnBuf is the buffer captureWarn gave b.Warn, for a test that wants to
// read the warning stream without holding one of its own.
func warnBuf(t *testing.T, b *HerdrBackend) *syncBuf {
	t.Helper()
	buf, ok := b.Warn.(*syncBuf)
	if !ok {
		t.Fatalf("b.Warn is %T, not the buffer the harness gave it", b.Warn)
	}
	return buf
}

// gatePrefixRe is the WHOLE prefix posse types in front of a persona
// command: ADR 0002 §3's PATH=<gates bin>, ADR 0009 §2's SHELL/GROK_SHELL
// pointing at the gate shell (absent only for a Runtime.NoGateShell
// runtime), ADR 0077 D1's runtime-home pin (absent only for a runtime with
// no HomeVar — bob) and the transcript ceiling's pin (transcript.go, absent
// only for a runtime with no TranscriptOffVar — everything but claude).
//
// Both PINS are folded in here rather than spelled at each assertion for the
// reason the `GATES ` marker exists at all: each renders one of TWO arms, the
// choice is a fact about something other than the shape being asserted, and
// an assertion naming the persona command after it would otherwise depend on
// that fact. For the home pin the fact is the LAUNCHER's environment — set
// gives `K='<value>' `, unset gives `/usr/bin/env -u K ` — and this box
// exports CLAUDE_CONFIG_DIR while TestMain clears all three, which is a
// fixture decision. For the transcript pin the fact is whether the fixture's
// config marks this session's repo `session_transcripts: off`; no fixture
// here does, so every line below carries the UNSET arm, and an assertion
// spelling `GATES claude` would be asserting the absence of a ceiling nobody
// asked these fixtures about.
//
// Each pin's own two arms are pinned against their real inputs elsewhere —
// runtimehome_qa_test.go and transcriptceiling_qa_test.go — both of which
// read the RAW line (rawCalls/spilled, or WrapWithGates directly) and are not
// collapsed by this.
//
// AND THE `exec ` IS FOLDED IN FOR THE SAME REASON, with one thing extra to
// say about it (ranger-base-1l1en). A launch line replaces the shell that
// runs it, and the shell's word for that goes ON the command word — after
// the assignment prefix, because `exec FOO=bar cmd` is "exec: FOO=bar: not
// found" (MEASURED, launchexec.go). So it does not land in front of this
// prefix, it lands INSIDE it: before whichever `/usr/bin/env -u` arm the
// pins above chose, or, when neither chose one, immediately before the CLI.
// Three positions, all of them the same fact about the launcher and none of
// them a fact about the shape being asserted — which is this expression's
// whole rule. Spelled at each assertion instead, `GATES claude` would have
// become `GATES exec /usr/bin/env -u CLAUDE_CODE_SKIP_PROMPT_HISTORY claude`
// in fifteen pins whose subject is the claude line.
//
// What that costs is that no assertion collapsed by this can see the exec,
// so the exec's OWN pins read the raw line like the two above:
// launchexec_qa_test.go (both Start sites, both PaneLine forms, every
// built-in runtime) and internal/treepins' tree-wide census.
//
// The variable names come from the built-ins' own declarations, so a fourth
// runtime-home pin, or a second runtime that learns a transcript surface,
// cannot leave this expression behind.
var gatePrefixRe = regexp.MustCompile(
	`PATH='[^']*':"\$PATH" (SHELL='[^']*' GROK_SHELL='[^']*' )?` +
		`((` + declaredHomeVars() + `)='[^']*' |(exec )?/usr/bin/env -u (` + declaredHomeVars() + `) )?` +
		`((` + declaredLineEnvVars() + `)='[^']*' )*` +
		`((` + declaredTranscriptVars() + `)='[^']*' |(exec )?/usr/bin/env -u (` + declaredTranscriptVars() + `) )?` +
		`(exec )?`)

// declaredHomeVars is the alternation of every built-in's HomeVar, sorted so
// the expression is stable. Read off the declarations and not listed here,
// for gatePrefixRe's last paragraph.
func declaredHomeVars() string {
	return declaredRuntimeVars(func(rt Runtime) string { return rt.HomeVar })
}

// declaredTranscriptVars is the same alternation over TranscriptOffVar.
func declaredTranscriptVars() string {
	return declaredRuntimeVars(func(rt Runtime) string { return rt.TranscriptOffVar })
}

// declaredLineEnvVars is the alternation of every NAME a built-in's LineEnv
// types (RuntimeLineEnv, ranger-base-6ob20) — grok's updater switch today.
// A fixed pair rather than a two-armed pin, folded in for the same reason:
// an assertion naming the persona command after it is not about it, and
// TestQAWallRuntimeConfigGrokLineDisablesTheUpdater reads the raw line.
func declaredLineEnvVars() string {
	seen := map[string]bool{}
	var names []string
	for _, rt := range builtinRuntimes {
		for _, kv := range rt.LineEnv {
			if k, _, ok := strings.Cut(kv, "="); ok && k != "" && !seen[k] {
				seen[k] = true
				names = append(names, regexp.QuoteMeta(k))
			}
		}
	}
	sort.Strings(names)
	return strings.Join(names, "|")
}

// declaredRuntimeVars is the one derivation both of the above take, so a
// built-in's declaration is read exactly once per pin and the two cannot
// drift into different ideas of "declared".
func declaredRuntimeVars(pick func(Runtime) string) string {
	var names []string
	for _, rt := range builtinRuntimes {
		if v := pick(rt); v != "" {
			names = append(names, regexp.QuoteMeta(v))
		}
	}
	sort.Strings(names)
	return strings.Join(names, "|")
}

// calls returns the fake herdr's call log with each gate prefix collapsed
// to the marker `GATES `, so assertions can name the persona command that
// follows it without spelling out two absolute paths. GatePrefix itself is
// asserted verbatim in gates_test.go.
func calls(t *testing.T, fake string) string {
	t.Helper()
	b, _ := os.ReadFile(filepath.Join(fake, "calls.log"))
	if !gatePrefixRe.Match(b) && strings.Contains(string(b), `:"$PATH" `) {
		t.Errorf("a typed persona line is missing its gate prefix:\n%s", b)
	}
	return gatePrefixRe.ReplaceAllString(string(b), "GATES ")
}

// launchLog is the typed calls log PLUS every launch line that was spilled
// rather than typed. The rendered line lands in one of TWO places and which
// one is a fact about its LENGTH, not about the launch: over PaneLineMax it
// is written to state/launch/<session>.sh and the pane types `. <script>`
// instead (paneline.go). A pin that reads only calls.log therefore measures
// how long the line is rather than what is on it — the trap
// dispatchparity_qa_test.go already names, and the one ranger-base-rq83c
// walked six fixtures into when ~110 bytes of credential-dir pin moved them
// across the cliff.
//
// Every script in the dir, not a named session: the caller is asserting on
// what a launch put on a line, and which session spilled is the accident
// this helper exists to stop mattering.
func launchLog(t *testing.T, a *App, fake string) string {
	t.Helper()
	out := calls(t, fake)
	ents, err := os.ReadDir(a.LaunchDir())
	if err != nil {
		return out // nothing spilled: every line was typed
	}
	for _, e := range ents {
		p := filepath.Join(a.LaunchDir(), e.Name())
		body, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		out += "\n--- " + p + " ---\n" + string(body)
	}
	// Collapsed over the WHOLE thing, not just calls.log: a spilled script
	// carries the same gate prefix the typed line does, so a helper that
	// normalized only one of the two places would still make an assertion
	// depend on which one the line landed in — the exact dependency this
	// helper exists to remove.
	return gatePrefixRe.ReplaceAllString(out, "GATES ")
}

// ─── the line-level readers ─────────────────────────────────────────────────
//
// Four readers of the fake herdr's log live here now, and the reason there
// are four rather than one is that they answer four different questions
// about the same bytes (ranger-base-zb476, whose census is over the first two
// — internal/treepins/launchlineread_qa_test.go). resolvedTypedLine below is
// not a fifth: it is the spill resolver the fourth is built out of, and it is
// the right thing to call when a pin already holds the one line it cares
// about.
//
//	calls           every herdr argv, gate prefixes collapsed. Right for
//	                every assertion about herdr's OWN argv — `workspace
//	                create`, `agent prompt`, `--env RHQ_TIER=fast` — none of
//	                which can spill. WRONG for a launch line.
//	launchLog       calls PLUS every spilled script. "Does any launch carry
//	                this?", and the reader every launch-line assertion wants.
//	paneRunLines    the RAW typed `pane run` commands, in order, with
//	                nothing resolved or collapsed. For a subject that IS the
//	                typed bytes: their length, and whether this line spilled.
//	launchLines     paneRunLines resolved and collapsed. "How many launches
//	                carried this, and in what order?" — which launchLog
//	                cannot answer, because the spilled script is rewritten at
//	                every launch, so one session launched twice leaves ONE
//	                script and a count over launchLog reads 1 where a count
//	                over typed lines reads 2.
//
// paneRunLines and resolvedTypedLine were in paneline_test.go and
// codexwritable_test.go, both arm 1 only, which is why ranger-base-6ca29
// added a third whole-log reader rather than reach for them from a shared
// file. They are here instead: moved, not copied, so there is still one
// reader per question and every arm can ask.

// paneRunLines returns the raw, un-collapsed `pane run` commands the fake
// herdr was given, in the order it was given them — raw because the subject
// it was written for is how long the line is, and calls() rewrites the gate
// prefix to a marker.
func paneRunLines(t *testing.T, fake string) []string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(fake, "calls.log"))
	if err != nil {
		t.Fatalf("no call log: %v", err)
	}
	var out []string
	for _, ln := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(ln, "pane run ") {
			continue
		}
		rest := strings.TrimPrefix(ln, "pane run ")
		_, cmd, ok := strings.Cut(rest, " ")
		if !ok {
			t.Fatalf("pane run with no command: %q", ln)
		}
		out = append(out, cmd)
	}
	return out
}

// resolvedTypedLine is what a typed pane line actually runs: the line
// itself, or the body of the script a spilled line sources (paneline.go).
func resolvedTypedLine(t *testing.T, ln string) string {
	t.Helper()
	rest, ok := strings.CutPrefix(ln, ". '")
	if !ok {
		return ln
	}
	path, _, ok := strings.Cut(rest, "'")
	if !ok {
		t.Fatalf("a sourced pane line with no script path: %q", ln)
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("spilled launch script %s: %v", path, err)
	}
	return string(body)
}

// launchLines is launchLog's LINE-level sibling: one entry per `pane run`,
// in order, each the command that launch really put on the pane, with gate
// prefixes collapsed the way calls() collapses them. It is the two readers
// above composed and nothing else, so no third copy of either rule exists.
//
// Reach for it when the claim is about HOW MANY launches carried something,
// or about which one did. For "does any launch carry this", launchLog is the
// shorter answer.
func launchLines(t *testing.T, fake string) []string {
	t.Helper()
	var out []string
	for _, ln := range paneRunLines(t, fake) {
		out = append(out, gatePrefixRe.ReplaceAllString(resolvedTypedLine(t, ln), "GATES "))
	}
	return out
}

// launchLineCount is how many of those lines carry want — the spill-blind
// `strings.Count(calls(t, fake), want)` done in a way that reads the same
// whether each line was typed or spilled.
func launchLineCount(t *testing.T, fake, want string) int {
	t.Helper()
	n := 0
	for _, ln := range launchLines(t, fake) {
		if strings.Contains(ln, want) {
			n++
		}
	}
	return n
}

// promptWindow is one held `agent prompt`: the interval it was in flight,
// in nanoseconds, and how it was released — "gathered" when the prompt
// barrier reached its count, "timeout" when that prompt was still the only
// one in flight when the barrier gave up, "delay" for a plain
// prompt-delay-ms sleep.
type promptWindow struct {
	start, end int64
	release    string
}

// promptWindows returns one window per `agent prompt` the fake held —
// prompt-barrier or prompt-delay-ms. Each fake process writes its own file,
// so reading them back cannot race the writers.
func promptWindows(t *testing.T, fake string) []promptWindow {
	t.Helper()
	dir := filepath.Join(fake, "prompt-windows")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var out []promptWindow
	for _, e := range ents {
		b, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			t.Fatal(err)
		}
		var w promptWindow
		if _, err := fmt.Sscanf(string(b), "%d %d %s", &w.start, &w.end, &w.release); err != nil {
			t.Fatalf("bad prompt window %q: %v", b, err)
		}
		out = append(out, w)
	}
	return out
}

// joinWait bounds every leg of joinHeldPrompts. Generous for the same
// reason waitForOut's is: each held leg is a forked test binary, and under
// -race running one costs ~1.02s against ~8ms — MEASURED 2026-09-10, and
// corrected here from "tens of seconds", which was the whole launch's
// worth of calls and not one fork's (ranger-base-0dt50). What has to fit
// inside this bound is a leg registering, then the register emptying, so
// it is a handful of those and not a launch's worth; 60s holds in both
// builds and is left alone.
const joinWait = 60 * time.Second

// joinHeldPrompts ends the `agent prompt` legs the fake is holding and waits
// until they are gone, so the subtest's own t.TempDir cleanup is the LAST
// writer to its tree (ranger-base-06bvw). want is how many legs the fixture
// put in flight.
//
// Waiting for them to REGISTER is half the join and not optional: the parent
// prints its "prompted" line before `go AgentPrompt` has forked anything, so
// a register read at cancel time can be empty for a leg that is merely still
// starting — and an empty register is exactly what "all done" looks like.
// Only after `want` of them have been seen is emptiness worth anything.
//
// It joins in three steps, and each one answers a different half of "a green
// test leaves neither a process nor a directory behind":
//
//  1. every leg has registered;
//  2. the register is empty again — no fake is still writing into fake;
//  3. every pid seen is actually gone. The register entry goes first and the
//     exit follows within a syscall or two (TestMain os.Exits on fakeHerdr's
//     return), and os/exec's abandoned Wait is still blocked on the child, so
//     it reaps: ESRCH here is a real exit and not a zombie reading as one.
func joinHeldPrompts(t *testing.T, fake string, want int) {
	t.Helper()
	held := func() []int {
		ents, _ := os.ReadDir(filepath.Join(fake, "prompt-holders"))
		pids := []int{}
		for _, e := range ents {
			if pid, err := strconv.Atoi(e.Name()); err == nil {
				pids = append(pids, pid)
			}
		}
		return pids
	}
	deadline := time.Now().Add(joinWait)
	// An arm that has already failed has no leg worth waiting on — it may
	// never have got one in flight at all — so it does not pay the budget,
	// and it does not get a second, derived failure below either.
	seen := map[int]bool{}
	for len(seen) < want && !t.Failed() && time.Now().Before(deadline) {
		for _, pid := range held() {
			seen[pid] = true
		}
		time.Sleep(5 * time.Millisecond)
	}
	// Steps 2 and 3 get the budget fresh. A register that was slow to fill
	// must not starve the join it exists to anchor — and if step 1 timed
	// out, the legs that DID register still deserve ending.
	os.WriteFile(filepath.Join(fake, "prompt-release"), nil, 0o644)
	deadline = time.Now().Add(joinWait)
	for len(held()) > 0 && time.Now().Before(deadline) {
		// Late arrivals count too: a leg that registered after step 1 was
		// satisfied is still a process this subtest has to outlive.
		for _, pid := range held() {
			seen[pid] = true
		}
		time.Sleep(5 * time.Millisecond)
	}
	alive := []int{}
	for pid := range seen {
		for syscall.Kill(pid, 0) == nil && time.Now().Before(deadline) {
			time.Sleep(5 * time.Millisecond)
		}
		if syscall.Kill(pid, 0) == nil {
			alive = append(alive, pid)
		}
	}
	if t.Failed() {
		return
	}
	if len(seen) < want {
		t.Errorf("the fixture claimed %d prompt leg(s) in flight; the fake registered %d in %s", want, len(seen), joinWait)
	}
	if left := held(); len(left) > 0 {
		t.Errorf("held prompt(s) %v never let go of %s — the tree is removed under a live writer, which is what recreates it at 0755", left, fake)
	}
	if len(alive) > 0 {
		t.Errorf("fake herdr child(ren) %v outlived the subtest that forked them", alive)
	}
}

func mustCreate(t *testing.T, b *HerdrBackend, o NewSessionOpts) {
	t.Helper()
	if o.Dir == "" {
		o.Dir = t.TempDir()
	}
	if err := b.CreateSession(o); err != nil {
		t.Fatalf("CreateSession(%s): %v", o.Name, err)
	}
}

// ─── tests ───────────────────────────────────────────────────────────────────

func TestHerdrCreateSession(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	os.MkdirAll(b.App.EnvsDir, 0o700)
	os.WriteFile(filepath.Join(b.App.EnvsDir, "test.env"), []byte("FOO=bar\n"), 0o600)

	dir := t.TempDir()
	mustCreate(t, b, NewSessionOpts{Name: "proj", Dir: dir, Cmd: "npm run dev", Envs: []string{"test"}})

	log := calls(t, fake)
	for _, want := range []string{
		"workspace create --label proj --no-focus --cwd " + dir,
		"--env FOO=bar",
		// rangerhq-ysly: RHQ_HOME rides every session, not only persona
		// ones — a crew session runs rhq/bd tools too, and without this
		// they would resolve the wrong instance's config, queue, skills.
		"--env RHQ_HOME=" + b.App.Home,
		// ADR 0031 §1: RHQ_LAUNCH_HOME rides every session too (crew
		// included) — it is the origin record init compares against,
		// not an address, so it carries the same value here.
		"--env RHQ_LAUNCH_HOME=" + b.App.Home,
		// A plain session's own --cmd is exec'd like every other launch
		// line (ranger-base-1l1en): the pane must not come back to a shell
		// prompt when what it was started with ends.
		"pane run w1:p1 exec npm run dev",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("calls.log missing %q:\n%s", want, log)
		}
	}

	m, ok := b.readMeta("proj")
	if !ok {
		t.Fatal("meta file not written")
	}
	if m.Workspace != "w1" || m.Pane != "w1:p1" || m.Envs != "test" {
		t.Errorf("bad meta: %+v", m)
	}

	if err := b.CreateSession(NewSessionOpts{Name: "proj", Dir: dir}); err == nil {
		t.Error("duplicate create should fail")
	}
	if err := b.CreateSession(NewSessionOpts{Name: "bad name!", Dir: dir}); err == nil {
		t.Error("invalid name should fail")
	}
	// rangerhq-qv5: a name that starts with '-' reads as a flag everywhere
	// it is typed back, so it never becomes a workspace.
	for _, name := range []string{"--help", "-x", "-"} {
		if err := b.CreateSession(NewSessionOpts{Name: name, Dir: dir}); err == nil {
			t.Errorf("session name %q should be refused", name)
		}
		if _, ok := b.readMeta(name); ok {
			t.Errorf("session name %q left a meta file behind", name)
		}
	}
	if log := calls(t, fake); strings.Contains(log, "--label -") {
		t.Errorf("a dashed name reached herdr:\n%s", log)
	}
}

func TestHerdrSessionsForeignAndStale(t *testing.T) {
	const sock = "/tmp/this/herdr.sock"
	t.Setenv("HERDR_SOCKET_PATH", sock)
	b, fake := newTestBackend(t)
	mustCreate(t, b, NewSessionOpts{Name: "mine"})

	// A workspace created outside posse shows up as foreign. Status only
	// surfaces when herdr detects an agent inside (workspace agent_status
	// says "unknown" even for plain shells, so it can't be trusted alone).
	ws := fakeLoadWSFrom(t, fake)
	ws = append(ws, fakeWS{WorkspaceID: "w9", Label: "handmade", Focused: true, AgentStatus: "working"})
	saveWSTo(t, fake, ws)
	agents := `[{"agent":"claude","agent_status":"working","pane_id":"w9:p1","workspace_id":"w9"}]`
	os.WriteFile(filepath.Join(fake, "agents.json"), []byte(agents), 0o644)

	// A meta file whose workspace died gets pruned — it names this server,
	// so this server's listing is evidence about it (rangerhq-8fq).
	os.WriteFile(b.metaPath("dead"), []byte("name: dead\nworkspace: w404\npane: w404:p1\nemoji: x\nsocket: "+sock+"\n"), 0o644)

	sessions, err := b.Sessions()
	if err != nil {
		t.Fatal(err)
	}
	if len(sessions) != 2 {
		t.Fatalf("want 2 sessions, got %+v", sessions)
	}
	if sessions[0].Name != "handmade" || !sessions[0].Foreign || sessions[0].Status != "working" || !sessions[0].Focused {
		t.Errorf("bad foreign session: %+v", sessions[0])
	}
	if sessions[1].Name != "mine" || sessions[1].Foreign {
		t.Errorf("bad own session: %+v", sessions[1])
	}
	if _, ok := b.readMeta("dead"); ok {
		t.Error("stale meta not pruned")
	}
}

func TestHerdrKillAndFocus(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	mustCreate(t, b, NewSessionOpts{Name: "victim"})

	if err := b.FocusSession("victim"); err != nil {
		t.Fatalf("focus: %v", err)
	}
	if err := b.KillSession("victim"); err != nil {
		t.Fatalf("kill: %v", err)
	}
	if _, ok := b.readMeta("victim"); ok {
		t.Error("meta survived kill")
	}
	if b.HasSession("victim") {
		t.Error("session survived kill")
	}
	if err := b.KillSession("victim"); err == nil {
		t.Error("killing a dead session should fail")
	}
	if !strings.Contains(calls(t, fake), "workspace close w1") {
		t.Error("workspace close not issued")
	}
}

func TestHerdrAgentTarget(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	mustCreate(t, b, NewSessionOpts{Name: "crew"})

	if _, err := b.AgentTarget("crew"); err == nil {
		t.Error("expected error with no agents detected")
	}
	agents := `[{"agent":"claude","agent_status":"idle","pane_id":"w1:p1","workspace_id":"w1"}]`
	os.WriteFile(filepath.Join(fake, "agents.json"), []byte(agents), 0o644)
	target, err := b.AgentTarget("crew")
	if err != nil {
		t.Fatal(err)
	}
	// BOTH HALVES (ranger-base-k0hd6). AgentTarget is the one place
	// dispatch's addressing is resolved, and the session half it returns is
	// the one the occupant's own listing paired with that pane — so no verb
	// downstream hands the occupant half a Seat.
	if want := (Seat{Session: "w1", Pane: "w1:p1"}); target != want {
		t.Errorf("want %+v, got %+v", want, target)
	}
}

func TestHerdrPaneReadTail(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	// Full read trims the padded blank rows the terminal buffer carries.
	text, err := b.H.PaneRead("w1:p1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if text != "prompt$ echo hi\nhi\nprompt$" {
		t.Errorf("bad full read: %q", text)
	}
	// Tail is applied client-side after trimming, so it never returns blanks.
	text, err = b.H.PaneRead("w1:p1", 2)
	if err != nil {
		t.Fatal(err)
	}
	if text != "hi\nprompt$" {
		t.Errorf("bad tail read: %q", text)
	}
}

func TestHerdrRunErrorEnvelope(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	err := b.H.FocusWorkspace("w404")
	if err == nil || !strings.Contains(err.Error(), "workspace_not_found") {
		t.Errorf("want workspace_not_found error, got %v", err)
	}
}

func TestPersonaLaunch(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	os.MkdirAll(b.App.AgentsDir, 0o755)
	persona := "---\nname: ranger\ndescription: test\ncommand: claude --append-system-prompt \"$(cat {file})\" --add-dir {memory}\n---\nYou are ranger.\n"
	os.WriteFile(filepath.Join(b.App.AgentsDir, "ranger.md"), []byte(persona), 0o644)

	mustCreate(t, b, NewSessionOpts{Name: "crew", Agent: "ranger"})

	memdir := filepath.Join(b.App.PersonasDir(), "ranger")
	if _, err := os.Stat(filepath.Join(memdir, "ORDERS.md")); err != nil {
		t.Error("persona memory dir not materialized at launch")
	}
	// launchLog, not calls: the --env rows ride the `workspace create` call and
	// are always in calls.log, but --add-dir is on the TYPED line, and since
	// ranger-base-rflee widened the --settings pin that line is over
	// PaneLineMax and lands in state/launch/<session>.sh instead.
	log := launchLog(t, b.App, fake)
	for _, want := range []string{
		"--env BD_ACTOR=ranger",
		"--env RHQ_PERSONA=ranger",
		"--env RHQ_PERSONA_DIR=" + memdir,
		"--add-dir '" + memdir + "'",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("calls.log missing %q", want)
		}
	}
}

func TestPersonaToolEnv(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	os.MkdirAll(b.App.AgentsDir, 0o755)
	persona := "---\nname: ranger\ndescription: test\ncommand: claude {allow} {deny}\n" +
		"allow:\n  - Bash(bd:*)\n  - Edit\ndeny:\n  - Bash(git push:*)\n---\nYou are ranger.\n"
	os.WriteFile(filepath.Join(b.App.AgentsDir, "ranger.md"), []byte(persona), 0o644)

	mustCreate(t, b, NewSessionOpts{Name: "crew", Agent: "ranger"})

	// launchLog: the --allowedTools/--disallowedTools spelling below is on the
	// typed line, which spills past PaneLineMax (ranger-base-rflee).
	log := launchLog(t, b.App, fake)
	for _, want := range []string{
		"--env RHQ_TOOLS_ALLOW=Bash(bd:*)\nEdit",
		// The env carries the PID's own rules; the typed line goes through
		// L0Spellings (which for this rule now emits it unchanged — the
		// option-blind pair is gone, rangerhq-ky3/rangerhq-vr6j). The L3
		// pre-push hook reads RHQ_TOOLS_DENY and must keep seeing the rule as
		// the PID wrote it either way.
		"--env RHQ_TOOLS_DENY=Bash(git push:*)",
		"GATES claude --allowedTools 'Bash(bd:*)' 'Edit' " +
			"--disallowedTools 'Bash(git push:*)'",
	} {
		if !strings.Contains(log, want) {
			t.Errorf("calls.log missing %q:\n%s", want, log)
		}
	}
}

func TestBdClaimClose(t *testing.T) {
	t.Parallel()
	_, fake := newTestBackend(t)
	bd := Bd{Bin: fakeBinFor(t, "bd")}

	if resumed, err := bd.Claim("", "x-1", "ranger"); err != nil || resumed {
		t.Fatalf("fresh claim: resumed=%v err=%v", resumed, err)
	}
	if err := bd.Close("", "x-1", ""); err != nil {
		t.Fatal(err)
	}
	log, _ := os.ReadFile(filepath.Join(fake, "bd-calls.log"))
	for _, want := range []string{
		"--actor ranger update x-1 --claim --json",
		"close x-1 --json",
	} {
		if !strings.Contains(string(log), want) {
			t.Errorf("bd-calls.log missing %q:\n%s", want, log)
		}
	}
}

func TestReadyAll(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	bd := Bd{Bin: fakeBinFor(t, "bd")}

	repo1, repo2 := t.TempDir(), t.TempDir()
	os.WriteFile(filepath.Join(repo1, "fake-ready.json"),
		[]byte(`[{"id":"a-1","title":"one","priority":1}]`), 0o644)
	os.WriteFile(filepath.Join(repo2, "fake-ready.json"),
		[]byte(`[{"id":"b-1","title":"two","priority":2}]`), 0o644)
	os.WriteFile(b.App.ConfigPath,
		[]byte("beads:\n  - "+repo1+"\n  - "+repo2+"\n"), 0o644)

	issues, failed := bd.ReadyAll(b.App, "")
	if len(issues) != 2 || issues[0].ID != "a-1" || issues[1].ID != "b-1" {
		t.Errorf("bad aggregation: %+v", issues)
	}
	if issues[0].Dir != repo1 || issues[1].Dir != repo2 {
		t.Errorf("issues not tagged with repo dirs: %+v", issues)
	}
	if len(failed) != 0 {
		t.Errorf("two good repos report no failures, got %v", failed)
	}
}

func newTestDispatcher(t *testing.T, b *HerdrBackend) *Dispatcher {
	t.Helper()
	var out strings.Builder
	d := NewDispatcher(b.App, b, &out)
	d.Bd = Bd{Bin: fakeBinFor(t, "bd")}
	d.StartupWait = 2 * time.Second
	d.StatusGrace = 50 * time.Millisecond
	d.Poll = 10 * time.Millisecond
	// NO PASS MAY REAP THE SESSION IT JUST DISPATCHED (ranger-base-rviq5,
	// the class ranger-base-191em found one test of).
	//
	// A fixture that marks its bead CLOSED — which most do, because
	// `closed by ranger` and the verify-after rungs are what a pass is read
	// for — gives the pass's own epilogue sweep a legitimate reap candidate
	// in the session that same pass just launched (autoreap.go, Dial F). The
	// ONLY thing holding the sweep off it is promptedRecently, and PromptGrace
	// unset is 30 seconds (ADR 0028 §3) against a pass that budgets itself
	// DefaultGatherWindow — 3m, with a PromptWaitMS leg of 15m inside it,
	// neither shortened by the three knobs above. So a box that makes one
	// pass spend 30 of its own 180 seconds has the sweep print
	// `reaped <session> (bead a-1 closed)` and REMOVE the record, the tree
	// and the branch the test is about to read: correct behaviour, and a red
	// assertion — or, where the read discards readMeta's ok, a SIGSEGV that
	// takes the whole arm's binary down — in a test measuring something else.
	//
	// The grace moves rather than the pass being made to hurry: a shortened
	// PromptWaitMS or GatherWindow is a new timeout that can expire, the same
	// flake one knob over. It is the DEFAULT because the exposure needs only
	// a closed bead and a post-pass read, which is the ordinary shape of a
	// dispatch test — ranger-base-191em fixed its one test and left 26 files
	// behind it (docs/notes.d/ranger-base-rviq5.md has the census).
	//
	// The two kinds of test that want the sweep to fire are unaffected, and
	// deliberately so:
	//
	//   - one that never prompted its candidate (reapCandidate, reapSession)
	//     is not guarded by this at any size: promptedRecently reads the
	//     run record's `prompted:` stamp, and a zero stamp is "not recent"
	//     however wide the grace (dispatch.go).
	//   - one that wants a LATER pass to reap a session this pass prompted
	//     says so with agePrompt(t, b, session, d.PromptGrace+time.Minute),
	//     which reads the grace off the dispatcher and so moves with it.
	//
	// Pinned by TestQATestDispatcherOutlastsItsOwnPass.
	d.PromptGrace = time.Hour
	// THE WAIT-LEG PACING IS OFF HERE, and off rather than shortened
	// (ranger-base-74tkp). Both knobs bound a RATE in production — 15s
	// between two legs on one bead, one progress line a minute — and every
	// dispatch fixture in this package drives legs that come back in
	// milliseconds, so the production floor would put a 15-second sleep
	// between the legs of 26 files' worth of tests and the production
	// progress interval would hide every line after the first. Zero on both
	// is byte-identical to what this helper handed back before the knobs
	// existed, so no fixture here changes behaviour; the pacing has its own
	// pins, which set both values themselves and assert a ceiling on a rate
	// (waitlegpace_qa_test.go), and the production defaults are held at the
	// constructor by TestQAProductionDispatchCarriesBothPacingNumbers.
	d.LegFloor = 0
	d.ProgressEvery = 0
	d.TurnOutcome = func(string, string, time.Time) (TurnOutcome, bool) { return TurnOutcome{}, false }
	return d
}

// The BASE writer, not d.Out: Watch tees the loop's own log over Out for the
// life of the loop (watchlog.go), so after a Watch call d.Out is a
// MultiWriter and this helper's whole job is to hand back the builder the
// test passed in.
func dispatcherOut(d *Dispatcher) string { return d.baseOut().(*strings.Builder).String() }

// dispatcherOutLive is dispatcherOut for a read taken while a writer
// goroutine is still LIVE, and the lock is the whole of the difference: it
// takes outMu, which every write to Out already holds (quietf, printf and the
// rest — dispatch.go), so the read cannot land inside an append.
//
// WHY THERE ARE TWO. A strings.Builder is not safe for concurrent use and the
// helper above takes no lock, so a read racing an append observes a torn
// slice header and the Builder panics —
//
//	panic: runtime error: unsafe.String: ptr is nil and len is not zero
//
// which ends the whole ARM's binary rather than one test, so every other test
// in that run reports nothing. MEASURED 2026-11-14 (ranger-base-np54s): one
// occurrence in a full `make test`'s arm 3, and deterministic on the first
// iteration under -race. Run alone and unloaded the same test passes in
// 0.034s, which is why the class is worth a named helper instead of a
// re-run.
//
// WHY dispatcherOut STAYS THE DEFAULT. Nearly every one of its call sites
// reads after the writer has STOPPED — the pass returned, or the loop was
// cancelled and its goroutine joined — and those reads are already ordered by
// that join. Widening the common helper would put a lock acquisition on all
// of them to describe a hazard they do not have, and would leave the next
// reader unable to tell the two cases apart. Use this one where there is a
// goroutine you have not joined yet.
//
// THE CENSUS THAT FOUND ONE SITE WAS KEYED WRONG, and its key is the part
// worth copying (ranger-base-hegka, escaped from ranger-base-np54s). np54s
// censused "a `for` loop POLLING dispatcherOut" and found exactly one, in
// suspend_qa_test.go — correctly, because exactly one loop polls it. But the
// hazard is not polling: it is A READ TAKEN WHILE A GOROUTINE THAT WRITES
// d.Out HAS NOT BEEN JOINED, and the two sites that escaped poll the
// FILESYSTEM and read this stream only in their deadline arm
// (backuploop_test.go). Keyed that way the same package held two more.
// TestQANoUnlockedWatchStreamReadBeforeItsJoin (watchoutlive_qa_test.go) is
// that key as a pin, so the next one is caught by a test and not by a verify.
//
// It guards the FIELDS as well as the Builder, and that took a fix on the
// writing side. teeWatchLog's swap of Out and rawOut, and the header lines
// Watch prints after it, took no lock on the theory that Watch's preamble
// runs before any other writer exists. At the 26 test sites that launch
// d.Watch on a goroutine of their own it does not: the preamble runs on the
// WATCH goroutine, concurrently with the launching goroutine's reads — and it
// also follows the backup clock's own goroutine, started above it. Both are
// under outMu now (ranger-base-hegka, dispatch.go's quietOutWriter), which is
// what makes this helper's lock mean anything at those sites. MEASURED
// 2026-11-15: with the Builder half fixed and the field half not, a read here
// 1ms into such a loop still reported WARNING: DATA RACE against watch.go's
// bare Fprintln; with both, 120 iterations across six deadlines report none.
func dispatcherOutLive(d *Dispatcher) string {
	d.outMu.Lock()
	defer d.outMu.Unlock()
	return d.baseOut().(*strings.Builder).String()
}

func writePersona(t *testing.T, a *App, name, labels string) {
	t.Helper()
	os.MkdirAll(a.AgentsDir, 0o755)
	md := "---\nname: " + name + "\ndescription: test\nlabels: " + labels + "\n---\nYou are " + name + ".\n"
	os.WriteFile(filepath.Join(a.AgentsDir, name+".md"), []byte(md), 0o644)
}

func TestDispatchRun(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	writePersona(t, b.App, "ranger", "[go]")

	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "fake-ready.json"),
		[]byte(`[{"id":"a-1","title":"fix the thing","priority":1,"labels":["go"]}]`), 0o644)
	os.WriteFile(filepath.Join(repo, "fake-show.json"),
		[]byte(`[{"id":"a-1","title":"fix the thing","status":"closed"}]`), 0o644)
	os.WriteFile(b.App.ConfigPath, []byte("beads:\n  - "+repo+"\n"), 0o644)

	// The workspace create will yield w1; herdr "detects" claude in its pane.
	os.WriteFile(filepath.Join(fake, "agents.json"),
		[]byte(`[{"agent":"claude","agent_status":"idle","pane_id":"w1:p1","workspace_id":"w1"}]`), 0o644)

	n, err := d.Run("", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("want 1 dispatched, got %d\noutput:\n%s", n, dispatcherOut(d))
	}

	session := SessionFor("ranger", repo)
	log := calls(t, fake)
	if !strings.Contains(log, "workspace create --label "+session) {
		t.Errorf("session not created for persona:\n%s", log)
	}
	if !strings.Contains(log, "agent prompt w1:p1") || !strings.Contains(log, "a-1") {
		t.Errorf("agent not prompted with bead id:\n%s", log)
	}
	bdlog, _ := os.ReadFile(filepath.Join(fake, "bd-calls.log"))
	if !strings.Contains(string(bdlog), "--actor ranger update a-1 --claim --json") {
		t.Errorf("bead not claimed as persona:\n%s", bdlog)
	}
	if !strings.Contains(dispatcherOut(d), "closed by ranger") {
		t.Errorf("closed bead not reported:\n%s", dispatcherOut(d))
	}
}

func TestDispatchResume(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	writePersona(t, b.App, "ranger", "[go]")

	repo := t.TempDir()
	// The bead is CLAIMED, so it is in the claimed listing and not in
	// `ready` — `bd ready` excludes in_progress on every store class, and
	// this fake does too (fakeBdReadyOpenOnly, ranger-base-bknod). It
	// reaches the pass through the scan ranger-base-eh1kr built for exactly
	// this row (interrupted.go).
	os.WriteFile(filepath.Join(repo, "fake-ready.json"), []byte(`[]`), 0o644)
	os.WriteFile(filepath.Join(repo, "fake-list.json"),
		[]byte(`[{"id":"a-1","title":"t","labels":["go"],"assignee":"ranger","status":"in_progress"}]`), 0o644)
	// Claim fails (already held) but the holder is this persona → resume.
	os.WriteFile(filepath.Join(repo, "fake-claim-fail"), nil, 0o644)
	os.WriteFile(filepath.Join(repo, "fake-show.json"),
		[]byte(`[{"id":"a-1","title":"t","status":"closed","assignee":"ranger"}]`), 0o644)
	os.WriteFile(b.App.ConfigPath, []byte("beads:\n  - "+repo+"\n"), 0o644)
	os.WriteFile(filepath.Join(fake, "agents.json"),
		[]byte(`[{"agent":"claude","agent_status":"idle","pane_id":"w1:p1","workspace_id":"w1"}]`), 0o644)

	n, err := d.Run("", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	out := dispatcherOut(d)
	if n != 1 || !strings.Contains(out, "resuming") {
		t.Errorf("want resume dispatch, got n=%d:\n%s", n, out)
	}

	// A different holder is a real conflict — no prompt. The bead is OPEN
	// here, which is the only way a pass can MEET that conflict: the old
	// fixture put an in_progress row assigned to someone-else in `ready`,
	// which no store answers that way, and which the claimed scan drops
	// before the loop anyway — its assignee is not a lane of one at its own
	// holder (interrupted.go's heldLane), so it is not an interrupted run of
	// ANYBODY this app can launch. The claimed listing is emptied with it: a
	// store that says a-1 is open does not also list it as claimed.
	//
	// ranger-base-8qck5: laneFor now denies this outright — an assignee it
	// cannot load as a PID is still an assignment, and it must not fall
	// through to label routing, which used to reach `bd claim` (and the
	// `show` fallback below, now unread) only to lose the race the ready
	// row's own assignee field had already settled. The conflict is caught
	// before any seat, session or worktree is spent on it.
	os.WriteFile(filepath.Join(repo, "fake-ready.json"),
		[]byte(`[{"id":"a-1","title":"t","labels":["go"],"assignee":"someone-else"}]`), 0o644)
	os.WriteFile(filepath.Join(repo, "fake-list.json"), []byte(`[]`), 0o644)
	os.WriteFile(filepath.Join(repo, "fake-show.json"),
		[]byte(`[{"id":"a-1","title":"t","status":"in_progress","assignee":"someone-else"}]`), 0o644)
	claimsBefore := strings.Count(bdCalls(t, fake), "a-1 --claim")
	d2 := newTestDispatcher(t, b)
	d2.Bd = d.Bd
	n, err = d2.Run("", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	out2 := dispatcherOut(d2)
	if n != 0 || !strings.Contains(out2, "unroutable (held by someone-else, which is not a loadable persona") {
		t.Errorf("want unroutable skip, got n=%d:\n%s", n, out2)
	}
	if got := strings.Count(bdCalls(t, fake), "a-1 --claim"); got != claimsBefore {
		t.Errorf("a bead already assigned elsewhere must not be claimed (%d → %d):\n%s", claimsBefore, got, bdCalls(t, fake))
	}
}

func TestDispatchAwaitsIdleBeforePrompt(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	writePersona(t, b.App, "ranger", "[go]")

	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "fake-ready.json"),
		[]byte(`[{"id":"a-1","title":"t","labels":["go"]}]`), 0o644)
	os.WriteFile(filepath.Join(repo, "fake-show.json"),
		[]byte(`[{"id":"a-1","title":"t","status":"closed"}]`), 0o644)
	os.WriteFile(b.App.ConfigPath, []byte("beads:\n  - "+repo+"\n"), 0o644)

	// herdr detects claude, but it is still starting — detection alone must
	// not trigger the prompt (the agent_prompt_stalled race).
	os.WriteFile(filepath.Join(fake, "agents.json"),
		[]byte(`[{"agent":"claude","agent_status":"starting","pane_id":"w1:p1","workspace_id":"w1"}]`), 0o644)

	n, err := d.Run("", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("want 1 dispatched, got %d\noutput:\n%s", n, dispatcherOut(d))
	}
	log := calls(t, fake)
	wait := strings.Index(log, "agent wait w1:p1")
	prompt := strings.Index(log, "agent prompt w1:p1")
	if wait == -1 || prompt == -1 || wait > prompt {
		t.Errorf("prompt must follow a settle wait (wait=%d prompt=%d):\n%s", wait, prompt, log)
	}
	if !strings.Contains(log, "--until idle") {
		t.Errorf("settle wait should target idle:\n%s", log)
	}
}

func TestDispatchWaitNeverSettles(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	writePersona(t, b.App, "ranger", "[go]")

	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "fake-ready.json"),
		[]byte(`[{"id":"a-1","title":"t","labels":["go"]}]`), 0o644)
	os.WriteFile(b.App.ConfigPath, []byte("beads:\n  - "+repo+"\n"), 0o644)
	os.WriteFile(filepath.Join(fake, "agents.json"),
		[]byte(`[{"agent":"claude","agent_status":"starting","pane_id":"w1:p1","workspace_id":"w1"}]`), 0o644)
	// The wait times out with the agent still unsettled — no prompt may fire.
	os.WriteFile(filepath.Join(fake, "wait-status"), []byte("starting"), 0o644)

	n, err := d.Run("", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if n != 0 || !strings.Contains(dispatcherOut(d), "never settled") {
		t.Errorf("want unsettled failure, got n=%d:\n%s", n, dispatcherOut(d))
	}
	if strings.Contains(calls(t, fake), "agent prompt") {
		t.Errorf("prompt fired despite unsettled agent:\n%s", calls(t, fake))
	}
}

func TestLaunchBead(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	writePersona(t, b.App, "ranger", "[go]")

	repo := t.TempDir()
	// The workspace create will yield w1; herdr "detects" claude in its pane.
	os.WriteFile(filepath.Join(fake, "agents.json"),
		[]byte(`[{"agent":"claude","agent_status":"idle","pane_id":"w1:p1","workspace_id":"w1"}]`), 0o644)

	is := RepoIssue{BdIssue: BdIssue{ID: "a-1", Title: "fix the thing", Labels: []string{"go"}}, Dir: repo}
	session, err := d.LaunchBead(is)
	if err != nil {
		t.Fatal(err)
	}
	if want := SessionForBead("ranger", repo, "a-1"); session != want {
		t.Errorf("want session %s, got %s", want, session)
	}
	log := calls(t, fake)
	if !strings.Contains(log, "workspace create --label "+session) {
		t.Errorf("session not created:\n%s", log)
	}
	if !strings.Contains(log, "agent prompt w1:p1") || !strings.Contains(log, "a-1") {
		t.Errorf("agent not prompted with bead id:\n%s", log)
	}
	if strings.Contains(log, "--wait") {
		t.Errorf("cockpit launch must not block on --wait:\n%s", log)
	}
	bdlog, _ := os.ReadFile(filepath.Join(fake, "bd-calls.log"))
	if !strings.Contains(string(bdlog), "--actor ranger update a-1 --claim --json") {
		t.Errorf("bead not claimed as persona:\n%s", bdlog)
	}

	// A busy persona session must not be double-prompted. ADR 0020 §2
	// (amended): with no holder, `d` seats availability-first over the
	// whole lane, so a lane fully busy refuses by naming the LANE, not the
	// one persona (ranger-base-f8m9) — the same line the pass gives.
	ws := fakeLoadWSFrom(t, fake)
	ws[0].AgentStatus = "working"
	saveWSTo(t, fake, ws)
	if _, err := d.LaunchBead(is); err == nil || !strings.Contains(err.Error(), "lane busy") || !strings.Contains(err.Error(), "ranger") {
		t.Errorf("busy lane should refuse dispatch naming the lane, got %v", err)
	}

	// Unroutable beads error instead of silently vanishing.
	orphan := RepoIssue{BdIssue: BdIssue{ID: "a-2", Labels: []string{"mystery"}}, Dir: repo}
	if _, err := d.LaunchBead(orphan); err == nil || !strings.Contains(err.Error(), "unroutable") {
		t.Errorf("unroutable bead should error, got %v", err)
	}
}

func TestDispatchRouting(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	d := newTestDispatcher(t, b)
	writePersona(t, b.App, "ranger", "[go]")
	writePersona(t, b.App, "scribe", "[docs]")

	route := func(assignee string, labels []string) string {
		p, _ := d.Route(RepoIssue{BdIssue: BdIssue{ID: "x", Assignee: assignee, Labels: labels}})
		return p
	}
	if got := route("scribe", []string{"go"}); got != "scribe" {
		t.Errorf("assignee should win, got %q", got)
	}
	if got := route("", []string{"docs"}); got != "scribe" {
		t.Errorf("label routing failed, got %q", got)
	}
	if got := route("", []string{"mystery"}); got != "" {
		t.Errorf("unroutable bead routed to %q", got)
	}
	os.WriteFile(b.App.ConfigPath, []byte("default_persona: ranger\n"), 0o644)
	if got := route("", []string{"mystery"}); got != "ranger" {
		t.Errorf("default_persona fallback failed, got %q", got)
	}
}

func TestDispatchDryRun(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	d.DryRun = true
	writePersona(t, b.App, "ranger", "[go]")

	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, "fake-ready.json"),
		[]byte(`[{"id":"a-1","title":"t","labels":["go"]},{"id":"a-2","title":"u","labels":["mystery"]}]`), 0o644)
	os.WriteFile(b.App.ConfigPath, []byte("beads:\n  - "+repo+"\n"), 0o644)

	n, err := d.Run("", "", 0)
	if err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Errorf("want 1 routable, got %d", n)
	}
	out := dispatcherOut(d)
	if !strings.Contains(out, "a-1") || !strings.Contains(out, "unroutable") {
		t.Errorf("dry-run output incomplete:\n%s", out)
	}
	if strings.Contains(calls(t, fake), "workspace create") {
		t.Error("dry-run must not create sessions")
	}
}

func TestParseBdIssues(t *testing.T) {
	t.Parallel()
	issues, err := parseBdIssues([]byte(`[{"id":"x-1","title":"t","status":"open","priority":1,"issue_type":"task","assignee":"ranger"}]`))
	if err != nil || len(issues) != 1 || issues[0].ID != "x-1" || issues[0].Assignee != "ranger" {
		t.Errorf("bad parse: %+v err=%v", issues, err)
	}
	for _, empty := range []string{"", "null", "[]"} {
		issues, err = parseBdIssues([]byte(empty))
		if err != nil || len(issues) != 0 {
			t.Errorf("empty case %q: %+v err=%v", empty, issues, err)
		}
	}
}

// helpers reading/writing the fake's state from test scope
func fakeLoadWSFrom(t *testing.T, dir string) []fakeWS {
	t.Helper()
	var ws []fakeWS
	if b, err := os.ReadFile(filepath.Join(dir, "ws.json")); err == nil {
		json.Unmarshal(b, &ws)
	}
	return ws
}

func saveWSTo(t *testing.T, dir string, ws []fakeWS) {
	t.Helper()
	b, _ := json.Marshal(ws)
	os.WriteFile(filepath.Join(dir, "ws.json"), b, 0o644)
}

// rangerhq-f2b: an env set is readable by the agent in its session, so a
// persona never receives config default_env implicitly — only its own
// `envs:` plus explicit sets. Plain sessions keep the default.
func TestPersonaSessionsSkipDefaultEnv(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	os.MkdirAll(b.App.EnvsDir, 0o700)
	os.WriteFile(filepath.Join(b.App.EnvsDir, "default.env"), []byte("DEFAULT_TOKEN=x\n"), 0o600)
	os.WriteFile(filepath.Join(b.App.EnvsDir, "gh.env"), []byte("GH_TOKEN=y\n"), 0o600)
	os.WriteFile(filepath.Join(b.App.EnvsDir, "extra.env"), []byte("EXTRA=z\n"), 0o600)
	os.WriteFile(b.App.ConfigPath, []byte("default_env: default\n"), 0o644)
	os.MkdirAll(b.App.AgentsDir, 0o755)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "plain.md"), []byte("---\nname: plain\n---\nYou are plain.\n"), 0o644)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "gh.md"), []byte("---\nname: gh\nenvs: [gh]\n---\nYou are gh.\n"), 0o644)

	mustCreate(t, b, NewSessionOpts{Name: "s1", Agent: "plain"})
	mustCreate(t, b, NewSessionOpts{Name: "s2", Agent: "gh", Envs: []string{"extra"}})
	mustCreate(t, b, NewSessionOpts{Name: "s3", Cmd: "npm run dev"})

	log := calls(t, fake)
	creates := []string{}
	for _, ln := range strings.Split(log, "\n") {
		if strings.HasPrefix(ln, "workspace create") {
			creates = append(creates, ln)
		}
	}
	if len(creates) != 3 {
		t.Fatalf("want 3 creates:\n%s", log)
	}
	if strings.Contains(creates[0], "DEFAULT_TOKEN") {
		t.Errorf("persona session received default_env:\n%s", creates[0])
	}
	if !strings.Contains(creates[1], "--env GH_TOKEN=y") || !strings.Contains(creates[1], "--env EXTRA=z") || strings.Contains(creates[1], "DEFAULT_TOKEN") {
		t.Errorf("persona envs: + explicit set expected, no default:\n%s", creates[1])
	}
	if !strings.Contains(creates[2], "--env DEFAULT_TOKEN=x") {
		t.Errorf("plain session should still get default_env:\n%s", creates[2])
	}
	m, _ := b.readMeta("s2")
	if m.Envs != "extra+gh" {
		t.Errorf("meta should name both sets, got %q", m.Envs)
	}
	m, _ = b.readMeta("s1")
	if m.Envs != "" {
		t.Errorf("persona without envs: must record none, got %q", m.Envs)
	}
}

// rangerhq-f2b: envs/ drifted to 755/644 in the wild; every read/launch
// re-asserts 700/600 and names what it fixed (never contents).
func TestTightenEnvPerms(t *testing.T) {
	t.Parallel()
	b, _ := newTestBackend(t)
	os.MkdirAll(b.App.EnvsDir, 0o755)
	f := filepath.Join(b.App.EnvsDir, "leaky.env")
	os.WriteFile(f, []byte("SECRET=v\n"), 0o644)
	os.Chmod(f, 0o644)
	os.Chmod(b.App.EnvsDir, 0o755)

	var notes strings.Builder
	b.App.TightenEnvPerms(&notes)
	if st, _ := os.Stat(b.App.EnvsDir); st.Mode().Perm() != 0o700 {
		t.Errorf("envs dir mode %04o, want 0700", st.Mode().Perm())
	}
	if st, _ := os.Stat(f); st.Mode().Perm() != 0o600 {
		t.Errorf("env file mode %04o, want 0600", st.Mode().Perm())
	}
	out := notes.String()
	if !strings.Contains(out, "leaky.env was 0644") || strings.Contains(out, "SECRET") {
		t.Errorf("notice must name the file and never its contents:\n%s", out)
	}
	notes.Reset()
	b.App.TightenEnvPerms(&notes)
	if notes.Len() != 0 {
		t.Errorf("second pass must be silent, got:\n%s", notes.String())
	}
	// EnvSetVars tightens on read too.
	os.Chmod(f, 0o644)
	if _, err := b.App.EnvSetVars("leaky"); err != nil {
		t.Fatal(err)
	}
	if st, _ := os.Stat(f); st.Mode().Perm() != 0o600 {
		t.Errorf("EnvSetVars left mode %04o", st.Mode().Perm())
	}
}

// ADR 0002 §1–2: a session's runtime rides the env (RHQ_RUNTIME), the
// meta (runtime:), and the emoji; --runtime overrides the PID; relaunch
// re-renders for the same runtime.
func TestPersonaLaunchRuntime(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	os.MkdirAll(b.App.AgentsDir, 0o755)
	os.WriteFile(filepath.Join(b.App.AgentsDir, "security.md"),
		[]byte("---\nname: security\ndeny: [Edit, Write, Bash(git push:*)]\n---\nYou are security.\n"), 0o644)
	// A PID the wall fully realizes on claude at shims — the only kind that
	// may run at fast (ADR 0003 §3).
	os.WriteFile(filepath.Join(b.App.AgentsDir, "dev.md"),
		[]byte("---\nname: dev\ndeny: [Bash(git push:*)]\n---\nYou are dev.\n"), 0o644)
	os.WriteFile(b.App.ConfigPath, []byte("emoji:\n  claude: ✳️\n  codex: 🪢\n"), 0o644)

	// security denies Edit/Write: on claude at cage shims those are politeness
	// only → the launch refuses unless degradation is allowed (ADR 0002 §4);
	// on codex -s read-only is OS-enforced → launches clean.
	var warn strings.Builder
	b.Warn = &warn
	if err := b.CreateSession(NewSessionOpts{Name: "h1", Agent: "security"}); err == nil || !strings.Contains(err.Error(), "refused") || !strings.Contains(err.Error(), "Edit — needs cage: seatbelt") {
		t.Fatalf("security on claude must refuse at shims: %v", err)
	}
	mustCreate(t, b, NewSessionOpts{Name: "h1", Agent: "security", AllowDegraded: true})
	if !strings.Contains(warn.String(), "h1 launches DEGRADED on claude @ shims") {
		t.Errorf("degraded launch must be announced: %q", warn.String())
	}
	mustCreate(t, b, NewSessionOpts{Name: "h2", Agent: "security", Runtime: "codex"})
	log := launchLog(t, b.App, fake)
	if !strings.Contains(log, "--env RHQ_RUNTIME=claude") || !strings.Contains(log, "--env RHQ_RUNTIME=codex") {
		t.Errorf("RHQ_RUNTIME missing:\n%s", log)
	}
	if !strings.Contains(log, "--env RHQ_HOME="+b.App.Home) {
		t.Errorf("RHQ_HOME missing (rangerhq-ysly):\n%s", log)
	}
	// ADR 0031 §1: RHQ_LAUNCH_HOME is a persona session's origin record —
	// same value as RHQ_HOME at launch, but init compares against this one
	// because a persona overriding RHQ_HOME for a scratch run leaves it
	// standing.
	if !strings.Contains(log, "--env RHQ_LAUNCH_HOME="+b.App.Home) {
		t.Errorf("RHQ_LAUNCH_HOME missing (ADR 0031 §1):\n%s", log)
	}
	if !strings.Contains(log, "GATES claude --model 'claude-fable-5-1' "+ClaudeFleetFlags+" "+ClaudeStrictMCPFlag+" --append-system-prompt") || !strings.Contains(log, "GATES codex -c model='gpt-5.6-sol' -s read-only -a never --disable hooks -c allow_login_shell=false -c \"projects=") {
		t.Errorf("rendered commands:\n%s", log)
	}
	m1, _ := b.readMeta("h1")
	m2, _ := b.readMeta("h2")
	if m1.Runtime != "claude" || m2.Runtime != "codex" {
		t.Errorf("meta runtime: %q %q", m1.Runtime, m2.Runtime)
	}
	if m1.Tier != "strong" || m2.Tier != "strong" || !strings.Contains(log, "--env RHQ_TIER=strong") {
		t.Errorf("tier must ride meta and env: %q %q", m1.Tier, m2.Tier)
	}
	if m1.Cage != "shims" || !strings.Contains(m1.Degraded, "Edit") || m2.Degraded != "" || !strings.Contains(log, "--env RHQ_CAGE=shims") {
		t.Errorf("cage/degraded in meta and env: %+v %+v", m1, m2)
	}
	if ss, _ := b.Sessions(); len(ss) > 0 {
		for _, x := range ss {
			if x.Name == "h1" && x.Degraded == "" || x.Name == "h2" && x.Degraded != "" {
				t.Errorf("session listing degraded flag: %+v", x)
			}
		}
	}
	// --tier overrides the PID's default and renders the model; the
	// listing tag shows runtime/tier when either is not the default.
	mustCreate(t, b, NewSessionOpts{Name: "h4", Agent: "dev", Tier: "fast"})
	if got := launchLog(t, b.App, fake); !strings.Contains(got, "GATES claude --model 'claude-sonnet-5'") || !strings.Contains(got, "--env RHQ_TIER=fast") {
		t.Errorf("--tier fast:\n%s", got)
	}
	m4, _ := b.readMeta("h4")
	if m4.Tier != "fast" || b.App.RuntimeTierTag(m4.Runtime, m4.Tier) != "@claude/fast" || b.App.RuntimeTierTag("claude", "strong") != "" || b.App.RuntimeTierTag("codex", "") != "@codex/strong" {
		t.Errorf("tier tag: %q %q", m4.Tier, b.App.RuntimeTierTag(m4.Runtime, m4.Tier))
	}
	if err := b.CreateSession(NewSessionOpts{Name: "h5", Agent: "security", Tier: "huge", AllowDegraded: true}); err == nil {
		t.Error("unknown tier must fail the launch")
	}
	// ADR 0003 §3 at the launch site: a security PID's Edit/Write are
	// politeness on
	// claude at shims, so fast refuses there and the flag does not buy it.
	if err := b.CreateSession(NewSessionOpts{Name: "h6", Agent: "security", Tier: "fast", AllowDegraded: true}); err == nil ||
		!strings.Contains(err.Error(), "--allow-degraded is never accepted") {
		t.Errorf("fast must refuse a wall that leaves a gate to politeness: %v", err)
	}
	if m1.Emoji != "✳️" || m2.Emoji != "🪢" {
		t.Errorf("runtime emoji: %q %q", m1.Emoji, m2.Emoji)
	}
	if err := b.CreateSession(NewSessionOpts{Name: "h3", Agent: "security", Runtime: "nope"}); err == nil {
		t.Error("unknown --runtime must fail the launch")
	}

	// Relaunch after a crash re-types the codex command, not claude's.
	m2.Launched = time.Now().Add(-time.Hour)
	b.writeMeta(m2)
	os.Remove(filepath.Join(fake, "agents.json"))
	ok, err := b.RelaunchAgent("h2", time.Second)
	if err != nil || !ok {
		t.Fatalf("relaunch: %v %v", ok, err)
	}
	// launchLineCount and not strings.Count over calls(): the claim is that
	// TWO launches carried the codex line, and a count over calls.log counts
	// only the ones that were TYPED — a line over PaneLineMax is spilled to
	// state/launch/<session>.sh (paneline.go). launchLog is no good here
	// either, and this is the one site in the class where that is true: h2's
	// script is rewritten at the relaunch, so a spilled pair leaves ONE copy
	// and the count reads 1. Counting resolved `pane run` lines reads 2
	// either way (ranger-base-zb476).
	if got := launchLineCount(t, fake, "GATES codex -c model='gpt-5.6-sol' -s read-only"); got != 2 {
		t.Errorf("relaunch must reuse the session's runtime (%d of 2 launches typed codex):\n%s", got, launchLog(t, b.App, fake))
	}
	// Recipe runtime: rides through LaunchRecipe.
	os.MkdirAll(b.App.RecipesDir, 0o755)
	// A session dir of its own. With none the recipe launches in $HOME, the
	// test binary's shared home, where any parallel grok render seeds
	// `.grok/config.toml` — a name on grok's project-config list — and this
	// launch then degrades on whatever another test left there
	// (ranger-base-zvgql; red since ranger-base-zmk4q's seed).
	hgDir := t.TempDir()
	os.WriteFile(filepath.Join(b.App.RecipesDir, "hg.yaml"), []byte("name: hg\ndir: "+hgDir+"\nagent: security\nruntime: grok\n"), 0o644)
	var out strings.Builder
	if err := b.LaunchRecipe(&out, "hg"); err == nil || !strings.Contains(err.Error(), "refused") {
		t.Fatalf("security on grok at shims must refuse (grok --deny is L0): %v", err)
	}
	// A recipe for a persona whose gates the wall does realize launches.
	os.WriteFile(filepath.Join(b.App.AgentsDir, "dev.md"), []byte("---\nname: dev\ndeny: [Bash(git push:*)]\n---\nYou are dev.\n"), 0o644)
	os.WriteFile(filepath.Join(b.App.RecipesDir, "hg.yaml"), []byte("name: hg\ndir: "+hgDir+"\nagent: dev\nruntime: grok\n"), 0o644)
	if err := b.LaunchRecipe(&out, "hg"); err != nil {
		t.Fatal(err)
	}
	if got := launchLog(t, b.App, fake); !strings.Contains(got, `GATES grok -m 'grok-4.6' `+GrokFleetFlags+" "+GrokNoLeaderFlag+` --rules="$(cat '`) {
		t.Errorf("recipe runtime: not applied:\n%s", got)
	}
}

// rangerhq-snd (incident): a dispatch pass ran with the fleet's RHQ_HOME
// while HERDR_SOCKET_PATH pointed at a scratch herdr. Every workspace was
// "missing" from that server's listing, and one read deleted the metas of
// eleven live sessions — personas, env sets, crew marks, ids, all of it,
// with no copy anywhere (state/ is outside git by design). Two guards:
// an empty listing never prunes, and a meta written against another socket
// never prunes. Both keep the file and leave the session out of the listing.
func TestHerdrSessionsNeverPruneAgainstTheWrongServer(t *testing.T) {
	stale := func(b *HerdrBackend, name, sock string) {
		t.Helper()
		meta := "name: " + name + "\nworkspace: w404\npane: w404:p1\nemoji: x\n"
		if sock != "" {
			meta += "socket: " + sock + "\n"
		}
		os.MkdirAll(b.metaDir(), 0o755)
		if err := os.WriteFile(b.metaPath(name), []byte(meta), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// An empty workspace listing is a herdr that holds nothing — never
	// evidence that every session died.
	t.Run("empty listing", func(t *testing.T) {
		b, fake := newTestBackend(t)
		var warn strings.Builder
		b.Warn = &warn
		saveWSTo(t, fake, nil)
		stale(b, "dead", "")

		sessions, err := b.Sessions()
		if err != nil {
			t.Fatal(err)
		}
		if len(sessions) != 0 {
			t.Errorf("a meta whose workspace is absent must not be listed: %+v", sessions)
		}
		if _, ok := b.readMeta("dead"); !ok {
			t.Fatal("meta pruned against an empty workspace listing")
		}
		if !strings.Contains(warn.String(), "kept, not listed") {
			t.Errorf("refusal not reported: %q", warn.String())
		}
	})

	// A live workspace elsewhere in the listing proves the server answers;
	// a meta written against a *different* socket still says nothing about
	// that server's herd.
	t.Run("different socket", func(t *testing.T) {
		const sock = "/tmp/this/herdr.sock"
		t.Setenv("HERDR_SOCKET_PATH", sock)
		b, _ := newTestBackend(t)
		var warn strings.Builder
		b.Warn = &warn
		mustCreate(t, b, NewSessionOpts{Name: "mine"})
		stale(b, "elsewhere", "/tmp/some-other/herdr.sock")
		stale(b, "ours", sock)
		stale(b, "unrecorded", "")

		sessions, err := b.Sessions()
		if err != nil {
			t.Fatal(err)
		}
		if len(sessions) != 1 || sessions[0].Name != "mine" {
			t.Errorf("want only the live session listed, got %+v", sessions)
		}
		if _, ok := b.readMeta("elsewhere"); !ok {
			t.Error("meta from another herdr server was pruned")
		}
		// Same server, workspace genuinely gone: this is the case pruning
		// exists for, and it still works.
		if _, ok := b.readMeta("ours"); ok {
			t.Error("a dead workspace on this same server should still be pruned")
		}
		// A meta that records no socket names no server, so no listing is
		// evidence about it — the arm rangerhq-8fq was filed for.
		if _, ok := b.readMeta("unrecorded"); !ok {
			t.Error("a meta with no recorded socket was pruned")
		}
	})

	// rangerhq-8fq: refusing is only half of it. A meta written before
	// `socket:` existed would be refused forever — never pruned, and a
	// refusal on every listing — so the server holding its workspace stamps
	// it on the way past, and the guard has something to compare next time.
	t.Run("backfill", func(t *testing.T) {
		const sock = "/tmp/this/herdr.sock"
		t.Setenv("HERDR_SOCKET_PATH", sock)
		b, fake := newTestBackend(t)
		mustCreate(t, b, NewSessionOpts{Name: "old"})

		// Rewrite it the way a pre-9ac4a16 binary left it: no socket line.
		m, ok := b.readMeta("old")
		if !ok {
			t.Fatal("no meta")
		}
		m.Socket = ""
		if err := b.writeMeta(m); err != nil {
			t.Fatal(err)
		}

		if _, err := b.Sessions(); err != nil {
			t.Fatal(err)
		}
		if m, ok := b.readMeta("old"); !ok || m.Socket != sock {
			t.Fatalf("socket not backfilled for a live workspace: %+v", m)
		}

		// And now that it names a server, its death is prunable.
		saveWSTo(t, fake, []fakeWS{{WorkspaceID: "w9", Label: "other"}})
		if _, err := b.Sessions(); err != nil {
			t.Fatal(err)
		}
		if _, ok := b.readMeta("old"); ok {
			t.Error("backfilled meta not pruned once its workspace died on this server")
		}
	})

	// The default server is a server, and rangerhq-y4z is what made it one:
	// $HERDR_SOCKET_PATH unset resolves to the path herdr itself would use,
	// so a pass outside a pane stamps and backfills like any other. Before
	// that it stamped nothing, and a session created outside a pane left a
	// meta no listing could ever prune.
	t.Run("the default socket is stamped and backfilled like any other", func(t *testing.T) {
		t.Setenv("HERDR_SOCKET_PATH", "")
		b, _ := newTestBackend(t)
		dflt := SocketID()
		if dflt == "" {
			t.Fatal("setup: the default socket must resolve to a path (rangerhq-y4z)")
		}
		mustCreate(t, b, NewSessionOpts{Name: "plain"})
		if m, ok := b.readMeta("plain"); !ok || m.Socket != dflt {
			t.Fatalf("a create outside a pane must stamp the resolved default socket %s: %+v", dflt, m)
		}

		// And the backfill reaches a meta that predates the field.
		m, _ := b.readMeta("plain")
		m.Socket = ""
		if err := b.writeMeta(m); err != nil {
			t.Fatal(err)
		}
		if _, err := b.Sessions(); err != nil {
			t.Fatal(err)
		}
		if m, ok := b.readMeta("plain"); !ok || m.Socket != dflt {
			t.Errorf("a live workspace's pre-field meta was not backfilled on the default socket: %+v", m)
		}
	})

	// A pass that cannot name its socket at all still stamps nothing: it has
	// no server to claim the meta for, and a forged stamp is worse than an
	// absent one. This is the case "" means since rangerhq-y4z.
	t.Run("no backfill when the socket cannot be named", func(t *testing.T) {
		t.Setenv("HERDR_SOCKET_PATH", "")
		b, _ := newTestBackend(t)
		dir := t.TempDir()
		mustCreate(t, b, NewSessionOpts{Name: "plain", Dir: dir})
		m, _ := b.readMeta("plain")
		m.Socket = ""
		if err := b.writeMeta(m); err != nil {
			t.Fatal(err)
		}

		t.Setenv("HOME", "") // os.UserHomeDir errors: nothing to resolve against
		if got := SocketID(); got != "" {
			// Asserted, not skipped: a skip here would go quiet under the
			// very mutation this arm exists to catch (ranger-base-f0y3).
			t.Fatalf("setup: with no $HOME there is nothing to resolve against, got %q", got)
		}
		if _, err := b.Sessions(); err != nil {
			t.Fatal(err)
		}
		if m, ok := b.readMeta("plain"); !ok || m.Socket != "" {
			t.Errorf("a pass that cannot name its own socket must not stamp one: %+v", m)
		}
	})

	// The socket a session was created against is recorded, so the guard has
	// something to compare on the next read.
	t.Run("socket recorded", func(t *testing.T) {
		t.Setenv("HERDR_SOCKET_PATH", "/tmp/scratch/herdr.sock")
		b, _ := newTestBackend(t)
		mustCreate(t, b, NewSessionOpts{Name: "scratchling"})
		m, ok := b.readMeta("scratchling")
		if !ok || m.Socket != "/tmp/scratch/herdr.sock" {
			t.Errorf("socket not recorded in meta: %+v", m)
		}
	})
}

// ─── prune must prove death (rangerhq-9nso, ADR 0011 §2) ─────────────────────

// rangerhq-9nso (incident): three dispatch passes ran concurrently, each
// holding a `workspace list` taken before the others' workspaces existed.
// Every guard from rangerhq-8fq held — the listings were not empty and the
// metas named this very socket — and the passes still deleted each other's
// fresh metas: live sessions, agents running, identity gone, and with it the
// pane the prompting pass needed ("agent_prompt_stalled ... unclaimed").
// Absence from a snapshot is not death. Past the socket guards a prune now
// needs both: the meta is older than PruneGrace, and herdr, asked about that
// workspace by id right now, says it is not there.
func TestHerdrSessionsPruneMustProveDeath(t *testing.T) {
	const sock = "/tmp/this/herdr.sock"

	// age rewinds a meta's launched: past the grace, leaving the direct
	// query as the only thing standing between it and deletion.
	age := func(t *testing.T, b *HerdrBackend, name string) {
		t.Helper()
		m, ok := b.readMeta(name)
		if !ok {
			t.Fatalf("no meta for %s", name)
		}
		m.Launched = time.Now().Add(-2 * PruneGrace)
		if err := b.writeMeta(m); err != nil {
			t.Fatal(err)
		}
	}
	hideFromList := func(t *testing.T, fake, id string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(fake, "hidden-from-list"), []byte(id), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	// setup makes the racing pass's own session (so the listing is never
	// empty) plus the session another pass just created, and returns the
	// latter's workspace id.
	setup := func(t *testing.T) (*HerdrBackend, string, string) {
		t.Helper()
		t.Setenv("HERDR_SOCKET_PATH", sock)
		b, fake := newTestBackend(t)
		mustCreate(t, b, NewSessionOpts{Name: "mine"})
		mustCreate(t, b, NewSessionOpts{Name: "newborn", Cmd: "claude"}) // stamps launched:
		m, ok := b.readMeta("newborn")
		if !ok {
			t.Fatal("no meta for newborn")
		}
		return b, fake, m.Workspace
	}

	// The incident itself: pass B's listing predates pass A's workspace.
	t.Run("young meta missing from the listing", func(t *testing.T) {
		b, fake, ws := setup(t)
		hideFromList(t, fake, ws)

		if _, err := b.Sessions(); err != nil {
			t.Fatal(err)
		}
		if _, ok := b.readMeta("newborn"); !ok {
			t.Fatal("a live session's meta was pruned by a racing pass's stale listing (rangerhq-9nso)")
		}
	})

	// Same shape, but old enough that the grace does not cover it — the
	// per-id query is what has to save it. It is also the general case: a
	// listing can lag for reasons other than youth.
	t.Run("old meta whose workspace is alive", func(t *testing.T) {
		b, fake, ws := setup(t)
		age(t, b, "newborn")
		hideFromList(t, fake, ws)
		os.Remove(filepath.Join(fake, "calls.log"))

		if _, err := b.Sessions(); err != nil {
			t.Fatal(err)
		}
		if _, ok := b.readMeta("newborn"); !ok {
			t.Fatal("meta deleted for a workspace herdr still holds — a listing snapshot is not evidence")
		}
		log, _ := os.ReadFile(filepath.Join(fake, "calls.log"))
		if !strings.Contains(string(log), "workspace get "+ws) {
			t.Errorf("no direct per-id query before the prune decision:\n%s", log)
		}
	})

	// The prune still has to work: this is the case it exists for.
	t.Run("workspace genuinely gone", func(t *testing.T) {
		b, fake, ws := setup(t)
		age(t, b, "newborn")
		saveWSTo(t, fake, []fakeWS{{WorkspaceID: "w1", Label: "mine"}}) // newborn's workspace closed
		os.Remove(filepath.Join(fake, "calls.log"))

		if _, err := b.Sessions(); err != nil {
			t.Fatal(err)
		}
		if _, ok := b.readMeta("newborn"); ok {
			t.Error("a workspace this server confirms is gone was not pruned")
		}
		log, _ := os.ReadFile(filepath.Join(fake, "calls.log"))
		if !strings.Contains(string(log), "workspace get "+ws) {
			t.Errorf("pruned without asking herdr about the workspace:\n%s", log)
		}
	})

	// A server that does not answer has said nothing about the workspace.
	t.Run("herdr does not answer the query", func(t *testing.T) {
		b, fake, _ := setup(t)
		age(t, b, "newborn")
		saveWSTo(t, fake, []fakeWS{{WorkspaceID: "w1", Label: "mine"}})
		if err := os.WriteFile(filepath.Join(fake, "workspace-get-unreachable"), nil, 0o644); err != nil {
			t.Fatal(err)
		}

		if _, err := b.Sessions(); err != nil {
			t.Fatal(err)
		}
		if _, ok := b.readMeta("newborn"); !ok {
			t.Error("meta pruned on a query that errored — silence is not evidence of death")
		}
	})

	// Nothing to ask about is not the same as an answer.
	t.Run("meta with no workspace id", func(t *testing.T) {
		t.Setenv("HERDR_SOCKET_PATH", sock)
		b, _ := newTestBackend(t)
		mustCreate(t, b, NewSessionOpts{Name: "mine"})
		os.WriteFile(b.metaPath("nameless"),
			[]byte("name: nameless\nworkspace: \npane: \nemoji: x\nsocket: "+sock+"\n"), 0o644)

		if _, err := b.Sessions(); err != nil {
			t.Fatal(err)
		}
		if _, ok := b.readMeta("nameless"); !ok {
			t.Error("a meta naming no workspace was pruned; absence of a name is not death")
		}
	})

	// The refusal is reported: the operator sees the race happen rather
	// than a session quietly missing from one listing.
	t.Run("refusal is reported", func(t *testing.T) {
		b, fake, ws := setup(t)
		var warn strings.Builder
		b.Warn = &warn
		hideFromList(t, fake, ws)

		sessions, err := b.Sessions()
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range sessions {
			if s.Name == "newborn" {
				t.Errorf("a workspace absent from the listing must not be listed: %+v", s)
			}
		}
		if !strings.Contains(warn.String(), "not dead") {
			t.Errorf("spared metas not reported: %q", warn.String())
		}
	})
}

// rangerhq-jeu2: the guard has to ask the server that would know. The prune
// reaches WorkspaceAlive only behind the socket guards; the create had none,
// so on a multi-server board it asked whatever herdr posse was pointed at, got
// a truthful "never held that id", and overwrote the record of a session
// alive elsewhere — the file the prune had just spared. cannotAnswerFor is
// now the one predicate both halves ask through.
//
// These bound the arm mustNotOrphan deliberately does not take (an unstamped
// meta): it is not taken only when this pass is unstamped too, which is one
// server talking about itself. Against a named socket it still refuses.
func TestCreateMustAskTheServerThatWouldKnow(t *testing.T) {
	// An unstamped meta plus a named socket is two servers, and refuses:
	// this pass is on a concrete herdr, the meta was not written there.
	t.Run("unstamped meta against a named socket refuses", func(t *testing.T) {
		t.Setenv("HERDR_SOCKET_PATH", "/tmp/jeu2/named.sock")
		b, fake := newTestBackend(t)
		mustCreate(t, b, NewSessionOpts{Name: "mine"})
		mustCreate(t, b, NewSessionOpts{Name: "legacy", Cmd: "claude"})
		m, _ := b.readMeta("legacy")
		ws := m.Workspace
		m.Socket = "" // a meta from before socket: existed
		if err := b.writeMeta(m); err != nil {
			t.Fatal(err)
		}
		saveWSTo(t, fake, []fakeWS{{WorkspaceID: "w1", Label: "mine"}}) // absent from this server

		err := b.CreateSession(NewSessionOpts{Name: "legacy", Cmd: "claude", Dir: t.TempDir()})
		if err == nil {
			t.Fatal("overwrote a meta this server cannot answer for (rangerhq-jeu2)")
		}
		if now, ok := b.readMeta("legacy"); !ok || now.Workspace != ws {
			t.Fatalf("the meta was overwritten behind the refusal: %+v", now)
		}
	})

	// And the board that must NOT refuse, which is the operator's ordinary
	// path: `posse` from a plain terminal. It has $HERDR_SOCKET_PATH unset,
	// and since rangerhq-y4z that resolves to herdr's default socket rather
	// than to "" — so it writes and reads metas naming that server, which is
	// one server talking about itself. Its not_found IS evidence, and a dead
	// session's name stays reusable.
	//
	// Before y4z this row said the same thing for a different reason: the
	// metas were unstamped on both sides and mustNotOrphan skipped the
	// unstamped arm to keep exactly this working. The arm is taken now; what
	// keeps the name reusable is that there is nothing unstamped left to
	// take it on.
	t.Run("the default socket keeps a dead name reusable", func(t *testing.T) {
		t.Setenv("HERDR_SOCKET_PATH", "")
		b, fake := newTestBackend(t)
		mustCreate(t, b, NewSessionOpts{Name: "mine"})
		mustCreate(t, b, NewSessionOpts{Name: "alpha", Cmd: "claude"})
		if m, _ := b.readMeta("alpha"); m.Socket != SocketID() || m.Socket == "" {
			t.Fatalf("setup: a create outside a pane must stamp the resolved default socket %q, got %q", SocketID(), m.Socket)
		}
		saveWSTo(t, fake, []fakeWS{{WorkspaceID: "w1", Label: "mine"}}) // alpha's workspace closed

		if err := b.CreateSession(NewSessionOpts{Name: "alpha", Cmd: "claude", Dir: t.TempDir()}); err != nil {
			t.Fatalf("a dead session's name must stay reusable on the default socket: %v", err)
		}
		if log := calls(t, fake); !strings.Contains(log, "workspace get ") {
			t.Errorf("the name was reused without asking herdr about its workspace:\n%s", log)
		}
	})

	// The arm that IS taken now, and could not be before: a meta recording
	// no socket at all. It is a pre-field legacy meta — no live binary
	// writes one — so it names no server, and this server's silence about
	// its workspace says nothing. The prune keeps the file; the write must
	// refuse rather than overwrite the only record of a session that may be
	// alive on a herdr nobody here can name (rangerhq-y4z, closing the board
	// rangerhq-jeu2 left open).
	t.Run("a pre-field meta refuses on the default socket too", func(t *testing.T) {
		t.Setenv("HERDR_SOCKET_PATH", "")
		b, fake := newTestBackend(t)
		mustCreate(t, b, NewSessionOpts{Name: "mine"})
		mustCreate(t, b, NewSessionOpts{Name: "legacy", Cmd: "claude"})
		m, _ := b.readMeta("legacy")
		ws := m.Workspace
		m.Socket = "" // a meta from before socket: existed
		if err := b.writeMeta(m); err != nil {
			t.Fatal(err)
		}
		saveWSTo(t, fake, []fakeWS{{WorkspaceID: "w1", Label: "mine"}}) // absent from this server

		err := b.CreateSession(NewSessionOpts{Name: "legacy", Cmd: "claude", Dir: t.TempDir()})
		if err == nil {
			t.Fatal("overwrote a meta naming no server at all (rangerhq-y4z)")
		}
		if now, ok := b.readMeta("legacy"); !ok || now.Workspace != ws {
			t.Fatalf("the meta was overwritten behind the refusal: %+v", now)
		}
	})

	// The listing is fetched for one question only — is it empty. Whether
	// this workspace appears in it is exactly the snapshot ADR 0011 §2
	// forbids reading as a fact, and hiding it must change nothing.
	t.Run("a non-empty listing is not consulted for this workspace", func(t *testing.T) {
		t.Setenv("HERDR_SOCKET_PATH", "")
		b, fake := newTestBackend(t)
		mustCreate(t, b, NewSessionOpts{Name: "mine"})
		mustCreate(t, b, NewSessionOpts{Name: "newborn", Cmd: "claude"})
		m, _ := b.readMeta("newborn")
		if err := os.WriteFile(filepath.Join(fake, "hidden-from-list"), []byte(m.Workspace), 0o644); err != nil {
			t.Fatal(err)
		}

		err := b.CreateSession(NewSessionOpts{Name: "newborn", Cmd: "claude", Dir: t.TempDir()})
		if err == nil {
			t.Fatal("a workspace hidden from the listing but alive was overwritten")
		}
		if now, ok := b.readMeta("newborn"); !ok || now.Workspace != m.Workspace {
			t.Fatalf("meta lost: %+v", now)
		}
	})
}

// rangerhq-cpeh: the other half of the same snapshot. 9nso stopped the
// prune from deleting a live session's meta; the create beside it still
// read the same listing and wrote over one. A spared meta is left out of
// that pass's listing by design, so HasSession says no, CreateSession makes
// a second workspace under the label and writeMeta()s over the record of
// the first — the live one is orphaned with its agent running, which is the
// incident's harm reached by the write instead of the delete. So a create
// proves death too, by the same per-id query, before it touches a meta that
// names a workspace.
func TestCreateMustProveDeathBeforeOverwritingAMeta(t *testing.T) {
	const sock = "/tmp/this/herdr.sock"

	// setup is the incident's board: the racing pass's own session (so the
	// listing is never empty, keeping the rangerhq-8fq guards quiet) plus
	// the session another pass just created. Returns the latter's workspace.
	setup := func(t *testing.T) (*HerdrBackend, string, string) {
		t.Helper()
		t.Setenv("HERDR_SOCKET_PATH", sock)
		b, fake := newTestBackend(t)
		mustCreate(t, b, NewSessionOpts{Name: "mine"})
		mustCreate(t, b, NewSessionOpts{Name: "newborn", Cmd: "claude"})
		m, ok := b.readMeta("newborn")
		if !ok {
			t.Fatal("no meta for newborn")
		}
		os.Remove(filepath.Join(fake, "calls.log"))
		return b, fake, m.Workspace
	}
	hideFromList := func(t *testing.T, fake, id string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(fake, "hidden-from-list"), []byte(id), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// The incident, by the write: alive on the server, absent from this
	// pass's listing.
	t.Run("workspace alive but missing from the listing", func(t *testing.T) {
		b, fake, ws := setup(t)
		hideFromList(t, fake, ws)
		if b.HasSession("newborn") {
			t.Fatal("setup: the session was supposed to be invisible to this pass")
		}

		err := b.CreateSession(NewSessionOpts{Name: "newborn", Cmd: "claude", Dir: t.TempDir()})
		if err == nil {
			t.Fatal("created a session over a live workspace's meta (rangerhq-cpeh)")
		}
		m, ok := b.readMeta("newborn")
		if !ok || m.Workspace != ws {
			t.Fatalf("the live session's meta was overwritten: %+v", m)
		}
		if log := calls(t, fake); strings.Contains(log, "workspace create") {
			t.Errorf("a second workspace was created under the label before the refusal:\n%s", log)
		}
		if alive, aerr := b.H.WorkspaceAlive(ws); aerr != nil || !alive {
			t.Errorf("setup: %s should still be alive (alive=%v err=%v)", ws, alive, aerr)
		}
	})

	// The refusal has to be readable: which workspace, and what to do.
	t.Run("the refusal names the workspace", func(t *testing.T) {
		b, fake, ws := setup(t)
		hideFromList(t, fake, ws)

		err := b.CreateSession(NewSessionOpts{Name: "newborn", Dir: t.TempDir()})
		if err == nil || !strings.Contains(err.Error(), ws) || !strings.Contains(err.Error(), "attach newborn") {
			t.Errorf("refusal does not name the workspace and the way out: %v", err)
		}
	})

	// Creating a name must still work: this is the ordinary path, and it
	// is what makes a dead session's name reusable.
	t.Run("workspace genuinely gone", func(t *testing.T) {
		b, fake, ws := setup(t)
		saveWSTo(t, fake, []fakeWS{{WorkspaceID: "w1", Label: "mine"}}) // newborn's workspace closed

		if err := b.CreateSession(NewSessionOpts{Name: "newborn", Cmd: "claude", Dir: t.TempDir()}); err != nil {
			t.Fatalf("a name whose workspace this server confirms is gone must be reusable: %v", err)
		}
		m, ok := b.readMeta("newborn")
		if !ok || m.Workspace == ws || m.Workspace == "" {
			t.Fatalf("the new workspace was not recorded: %+v", m)
		}
		if log := calls(t, fake); !strings.Contains(log, "workspace get "+ws) {
			t.Errorf("overwrote a meta without asking herdr about its workspace:\n%s", log)
		}
	})

	// And at once — the prune's 5m grace is about a listing's weakness and
	// has no business in front of a direct answer. A meta seconds old whose
	// workspace herdr says is gone does not lock its name for five minutes.
	t.Run("a fresh meta whose workspace is gone does not hold the name", func(t *testing.T) {
		b, fake, _ := setup(t)
		m, _ := b.readMeta("newborn")
		if age := time.Since(m.Launched); age > PruneGrace {
			t.Fatalf("setup: meta should be well inside the grace, is %s old", age)
		}
		saveWSTo(t, fake, []fakeWS{{WorkspaceID: "w1", Label: "mine"}})

		if err := b.CreateSession(NewSessionOpts{Name: "newborn", Cmd: "claude", Dir: t.TempDir()}); err != nil {
			t.Fatalf("the prune grace must not gate the create: %v", err)
		}
	})

	// A server that did not answer has said nothing about the workspace.
	// Silence is not evidence of death on this side either, and here the
	// unrecoverable direction is the write.
	t.Run("herdr does not answer the query", func(t *testing.T) {
		b, fake, ws := setup(t)
		saveWSTo(t, fake, []fakeWS{{WorkspaceID: "w1", Label: "mine"}})
		if err := os.WriteFile(filepath.Join(fake, "workspace-get-unreachable"), nil, 0o644); err != nil {
			t.Fatal(err)
		}

		err := b.CreateSession(NewSessionOpts{Name: "newborn", Cmd: "claude", Dir: t.TempDir()})
		if err == nil {
			t.Fatal("overwrote a meta on a query that errored — silence is not evidence of death")
		}
		if m, ok := b.readMeta("newborn"); !ok || m.Workspace != ws {
			t.Fatalf("meta lost behind an unanswered query: %+v", m)
		}
	})

	// Nothing to ask about is not the same as an answer — but nothing is
	// orphaned either, so this one proceeds where the prune abstains.
	t.Run("meta naming no workspace", func(t *testing.T) {
		t.Setenv("HERDR_SOCKET_PATH", sock)
		b, _ := newTestBackend(t)
		mustCreate(t, b, NewSessionOpts{Name: "mine"})
		os.WriteFile(b.metaPath("nameless"),
			[]byte("name: nameless\nworkspace: \npane: \nemoji: x\nsocket: "+sock+"\n"), 0o644)

		if err := b.CreateSession(NewSessionOpts{Name: "nameless", Dir: t.TempDir()}); err != nil {
			t.Fatalf("a meta naming no workspace holds nothing alive: %v", err)
		}
	})

	// The common path pays nothing: a name with no meta asks herdr about no
	// workspace at all.
	t.Run("a name with no meta asks nothing", func(t *testing.T) {
		t.Setenv("HERDR_SOCKET_PATH", sock)
		b, fake := newTestBackend(t)
		mustCreate(t, b, NewSessionOpts{Name: "mine"})
		os.Remove(filepath.Join(fake, "calls.log"))

		mustCreate(t, b, NewSessionOpts{Name: "fresh"})
		if log := calls(t, fake); strings.Contains(log, "workspace get") {
			t.Errorf("per-id query on a name that has no meta:\n%s", log)
		}
	})
}
