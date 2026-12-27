package posse

// App holds resolved paths and the substrate runners. posse is the
// business harness of the Ranger work system: it binds personas, env sets,
// and recipes to herdr (presentation/oversight) and beads (work graph).
// The tmux-era implementation lives on the tmux-reference branch.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

const (
	Version       = "0.5.3"
	FallbackEmoji = "⚙️"
)

// Build and VersionString live in version.go.

type App struct {
	Home       string
	ConfigPath string
	RecipesDir string
	EnvsDir    string
	// SecretsDir is the harness-credential store (secrets.go, ADR 0019 D1):
	// the other reader class, sibling to EnvsDir and never its fallback.
	// Both hold plaintext KEY=VALUE credentials under the home; what
	// separates them is that an env set is injected into the sessions a PID
	// names and this one is injected into nothing, ever.
	SecretsDir string
	StateDir   string
	AgentsDir  string
	// ExamplesDir is the reference shelf: what `posse init` lays down to
	// be READ rather than loaded. Only agents/ lives under it, and that
	// asymmetry is the point — a persona is the one seeded thing the
	// engine picks up by name, so shipping the examples into AgentsDir
	// made every generic a live lane that outranked the operator's own
	// crew alphabetically (ranger-base-qajs). Nothing reads this path;
	// ListAgents never looks here.
	ExamplesDir string
	// ModelLister is the account's model catalog reader (modelavail.go).
	// nil = NewModelLister, which is what every real launch uses; it is a
	// field for the same reason Dispatcher.Plan is one — so a test can hand
	// the availability preflight a fake endpoint instead of the operator's
	// keychain and the live API. A zero-value lister answers "not
	// configured", which the preflight reads as UNKNOWN and launches on,
	// so the hermetic default is also the fail-open one.
	ModelLister *ModelLister
	// Now is the clock the model-catalog preflight dates its reading by
	// (ModelCache.Now). nil = time.Now, which is what every real launch
	// uses. It is a field for the reason Dispatcher.Now is one: the
	// preflight's line quotes the reading's age to the whole minute
	// ("read 48h00m ago"), so a pin on that line over a wall-clock fixture
	// tolerates under 60s between the write and the render — a window a
	// loaded parallel run has been measured past (ranger-base-5hjyh).
	Now func() time.Time
	// Load1 reads the box's 1-minute load average for the load guard
	// (loadguard.go). nil = SysLoad1, the real box, which is what every
	// real launch uses. Tests set it for the reason newTestBackend sets
	// ModelLister: a guard whose reading comes from the machine the suite
	// happens to be running on is red per-day, not per-commit.
	Load1 func() (float64, error)
	// CIRead takes the ci-watch reading — is the gate red on the branch
	// dispatch merges into (ciwatch.go, ranger-base-x9e34). nil = ReadCI,
	// which forks `gh` against the real GitHub, and is what every real pass
	// uses. It is a seam for the reason Load1 is one, and for a sharper one:
	// a reading whose answer comes from whatever GitHub says at the moment
	// the suite runs is red per-day, not per-commit — and this reading FILES
	// AND CLOSES BEADS, so a pin that could not fix it would be writing into
	// the live store.
	CIRead func(CIQuery) CIState
	// CICauses reads the failing test names off a cleared red streak's own
	// runs, for the record ciClear's comment carries forward (ranger-base-
	// d6zyu finding 3: a clear that names no cause spends the attribution a
	// red gate cost instead of banking it). nil = ciCauses, which forks
	// `gh run view --log-failed` against the real GitHub, bounded to
	// ciCauseScanCap runs. It is a seam for the same reason CIRead is one:
	// ciClear's own tests must never shell out to a real gh, and this is a
	// second, independent set of gh calls CIRead does not make.
	CICauses func(dir, slug string, runs []CIRun) []string
	// GitScopeEnv is the environment the git shim's hook-skip arm resolves
	// the launcher's global-scope reference from at render (HOME,
	// XDG_CONFIG_HOME, and the files git reads from them — ADR 0079 D1).
	// nil = os.Environ(), which is what every real launch uses. It is a
	// field because QA tests are t.Parallel and cannot t.Setenv: a fixture
	// whose scratch HOME is not the launcher's would see every commit judged
	// as a moved HOME.
	GitScopeEnv []string
	// TopCPU reads the box's process table for the load guard's culprit
	// line (loadguard.go). nil = SysTopCPU, one bounded `ps` on the real
	// box, which is what every real refusal uses. It is a field for the
	// same reason Load1 is one — a witness assembled from whatever the
	// suite's own machine happens to be running is red per-day, not
	// per-commit — and it is read ONLY on a pass the guard is already
	// skipping.
	TopCPU func() ([]Proc, error)
	// ReapOrphans ends the leaked gate-shell children the load guard's
	// kill arm selected, and reports what happened to each pid
	// (loadguardkill.go, ranger-base-gvp2p). nil = sysReapOrphans, the real
	// TERM/grace/KILL on the real box. It is a seam for the reason TopCPU
	// is one, and more urgently: this is the one arm of posse that signals
	// a process it did not start, and no unit pin may be able to reach the
	// machine the suite is running on.
	ReapOrphans func(targets []Proc) map[int]string
	// WorktreeRootDefault is what WorktreeRoot resolves to when config says
	// nothing. Empty = DefaultWorktreeRoot(), which is what every real App
	// has and every real launch takes; config still wins over it and the
	// under-$HOME rule still runs on the result (worktree.go). It is a
	// field for the reason ModelLister and Load1 are fields — a default
	// that otherwise names one process-wide directory, here
	// ~/.posse/worktrees, which two concurrent tests cutting a session tree
	// land in together (ADR 0047 D2). Nothing product-facing reads it.
	WorktreeRootDefault string
	// PlanUsageDir is where the shared plan-usage snapshot and its read log
	// live (plancache.go, ADR 0080 D11). Empty = planUsageCacheDirIn's
	// answer, `~/.cache/posse/plan-usage`, which is what every real App has
	// and every real process on the box shares — the point of D11 being
	// that they do.
	//
	// It is a field for the reason WorktreeRootDefault is one, and more
	// sharply: the default now names ONE directory per box rather than one
	// per posse home, so without this seam every test in a binary that
	// shares a $HOME (internal/posse's TestMain) would read and write one
	// another's snapshot — a snapshot that is deliberately cross-process
	// shared state. hermetic() sets it per test. Nothing product-facing
	// reads it, and no config key names it.
	PlanUsageDir string
	// HookSightingsDir is where G12's third source reads its records
	// (hooksighting.go, ADR 0092 D10). Empty = hookSightingsDir()'s answer,
	// `~/.cache/posse/hook-sightings`, which is what every real App has and
	// what every posse process on the box shares — the point of D10 being
	// that a sighting is a BOX-wide fact and one binary serves every home.
	//
	// It is a field for PlanUsageDir's reason exactly, and it is a READER's
	// seam only: the writer runs inside a hook's own process and takes no
	// `*App`. Without it every test in a binary that shares a $HOME
	// (internal/posse's TestMain) would sweep whatever records a sibling
	// test's `gates push-scan` or `gates vuln-private-scan` left behind, and
	// four test files drive those verbs with no cache isolation of their
	// own. hermetic() sets it per test. Nothing product-facing reads it, and
	// no config key names it.
	HookSightingsDir string
}

var legacyHomeNotices sync.Map

// NewApp is the App every command runs on, rooted at the home the
// environment names — and it REFUSES rather than root one at a home it had
// to invent. It returns an error for the reason WorktreeRoot does: an
// unresolvable home is a config error, and a caller that has to handle it
// cannot forget to (ranger-base-58b5, ruled by the operator on
// ranger-base-5flf8).
func NewApp() (*App, error) { return newApp(os.Stderr) }

func newApp(stderr io.Writer) (*App, error) {
	// RHQ_HOME wins when both are set (ranger-base-mlc Q2 ruling): an
	// operator's own exported RHQ_HOME, or an installed hook/shim that has
	// not been re-rendered since the both-names window opened, must not be
	// silently overridden by the new name. Drop the POSSE_HOME fallback read
	// once the window closes.
	home := os.Getenv("RHQ_HOME")
	if home == "" {
		home = os.Getenv("POSSE_HOME")
	}
	if home == "" {
		// The refusal, and it is the LAST of the three names rather than a
		// check at the top: a caller that says where posse's home is has
		// already answered this, and only the fallback needs a home to hang
		// itself off.
		//
		// filepath.Join DROPS an empty element, so with no $HOME
		// Join(os.Getenv("HOME"), ".config") is ".config" — RELATIVE, and
		// resolved against whatever cwd the process happens to have.
		// MEASURED on the real binary (ranger-base-a3t1's session, again
		// 2026-09-05): posse read its config out of <scratch>/.config/posse
		// and would have written its state there, a config nobody installed
		// in a directory nobody named. Not a home invented at the
		// filesystem root, which is a3t1's class, but one RE-ROOTED at the
		// cwd, which is where a repo keeps its own dotfiles.
		//
		// And there is no third source to degrade to. MEASURED, go1.26.5
		// darwin/arm64, a binary under `env -i`: os.UserHomeDir() answers
		// ("", "$HOME is not defined") — on unix it IS $HOME. The only
		// other source is the passwd database via os/user, which posse
		// reads nowhere and which would be inventing a home from somewhere
		// the operator did not name — what a3t1 ruled out for
		// AbbrevHome/ExpandTilde and what WorktreeRoot already refuses over.
		hd := os.Getenv("HOME")
		if hd == "" {
			return nil, Die("$HOME is unset and neither RHQ_HOME nor POSSE_HOME names posse's home — posse will not resolve one against the process's working directory, which is what the fallback to ~/.config/posse does when there is no home to join it onto: it becomes ./.config/posse, a config nobody installed and a state directory nobody named. Set RHQ_HOME to say where posse's home is, or run with a HOME in the environment")
		}
		configDir := filepath.Join(hd, ".config")
		preferred := filepath.Join(configDir, "posse")
		legacy := filepath.Join(configDir, "rhq")
		home = preferred
		if _, err := os.Stat(preferred); os.IsNotExist(err) {
			if st, err := os.Stat(legacy); err == nil && st.IsDir() {
				home = legacy
				legacyHomeNotice(stderr, preferred, legacy)
			}
		}
	}
	return NewAppAt(home), nil
}

// NewAppAt is an App rooted at an explicit home, with every path in the
// struct derived from it. One function knows the home's shape, so a caller
// that needs a path under the home asks the App instead of spelling
// `~/.config/...` itself — the seatbelt's state grant used to be spelled,
// and spelled the pre-0015 home (ADR 0015 §2, ranger-base-cpyb).
func NewAppAt(home string) *App {
	return &App{
		Home:        home,
		ConfigPath:  filepath.Join(home, "config.yaml"),
		RecipesDir:  filepath.Join(home, "recipes"),
		EnvsDir:     filepath.Join(home, "envs"),
		SecretsDir:  filepath.Join(home, "secrets"),
		StateDir:    filepath.Join(home, "state"),
		AgentsDir:   filepath.Join(home, "agents"),
		ExamplesDir: filepath.Join(home, "examples"),
	}
}

func legacyHomeNotice(stderr io.Writer, preferred, legacy string) {
	if stderr == nil {
		return
	}
	// Keep the fallback read-only: a durable marker in either home would
	// mutate the legacy instance or make the empty preferred home win on the
	// next command. One process says the transition once for each path pair.
	key := preferred + "\x00" + legacy
	if _, loaded := legacyHomeNotices.LoadOrStore(key, struct{}{}); loaded {
		return
	}
	fmt.Fprintf(stderr, "posse: %s does not exist; using existing home %s (nothing moved)\n", preferred, legacy)
}

// CfgGet reads a top-level config scalar with a default.
func (a *App) CfgGet(key, def string) string {
	if v := YamlGet(a.ConfigPath, key); v != "" {
		return v
	}
	return def
}

// Coordinator is the persona the instance names as its exception handler
// (ADR 0033 §1): the one role dispatch never hires, because coordinator
// authority — session direction and push — must exist only in a session a
// human opened. One fact, one store: config `coordinator:`, the operator's
// file. Absent = no coordinator = pre-0033 behavior, so the engine ships
// carrying no crew name (the rangerhq-gk4k bug class).
func (a *App) Coordinator() string { return a.CfgGet("coordinator", "") }

// ─── small utilities ─────────────────────────────────────────────────────────

// A name may not begin with '-': it would read as a flag everywhere it is
// typed back (rangerhq-qv5 — `posse new --help` used to create a workspace
// literally named '--help').
var validNameRe = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_-]*$`)

func ValidName(name string) bool {
	return name != "" && validNameRe.MatchString(name)
}

// ExpandTilde and AbbrevHome are the two halves of one convention, and both
// refuse to invent a home when $HOME is unset (ranger-base-a3t1). Empty home
// used to make every absolute path a child of it — HasPrefix(p, ""+"/") is
// true for all of them, so /etc/x PRINTED as ~/etc/x — and made every ~/...
// RESOLVE to the filesystem root: measured, `env -i posse beads check --dir
// ~/tmp` censused /tmp and answered "no lost beads" — a clean verdict over a
// directory nobody named. Unknown home: p unchanged, "~" stays "~".
// Reachable only where the environment is scrubbed (`env -i posse ...`, a
// unit file with no HOME); nothing posse itself ships invokes posse that way.
func ExpandTilde(p string) string {
	home := os.Getenv("HOME")
	if home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	if strings.HasPrefix(p, "~/") {
		return home + "/" + strings.TrimPrefix(p, "~/")
	}
	return p
}

func AbbrevHome(p string) string {
	return abbrevHomeAgainst(os.Getenv("HOME"), p)
}

// abbrevHomeAgainst is AbbrevHome's arithmetic with the home spelled by the
// caller. ONE implementation, because ADR 0082 D2 needs exactly this against
// the home's CANONICAL spelling (canonicalAbbrevHome, visibility.go) and a
// second copy would be a second `~` form to keep in step — in the one place
// where the two are compared byte for byte. Empty home still means "unknown
// home" and still returns p untouched (ranger-base-a3t1): every caller is
// reading the environment, and a caller with nothing to read must not get a
// home invented for it here either.
func abbrevHomeAgainst(home, p string) string {
	if home == "" {
		return p
	}
	if p == home {
		return "~"
	}
	if strings.HasPrefix(p, home+"/") {
		return "~/" + strings.TrimPrefix(p, home+"/")
	}
	return p
}

func Die(format string, args ...any) error { return fmt.Errorf(format, args...) }

// EmojiFor consults config: exact match in the emoji map, then substring
// match, then default_emoji, then the fallback. (Explicit recipe emoji wins
// upstream of this.)
func (a *App) EmojiFor(name string) string {
	pairs := YamlMapPairs(a.ConfigPath, "emoji")
	for _, kv := range pairs {
		if kv[0] == name {
			return kv[1]
		}
	}
	for _, kv := range pairs {
		if strings.Contains(name, kv[0]) {
			return kv[1]
		}
	}
	return a.CfgGet("default_emoji", FallbackEmoji)
}
