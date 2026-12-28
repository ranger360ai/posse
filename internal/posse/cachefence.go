package posse

// The CACHE fence a test binary puts round the stores posse resolves under
// this box's `~/.cache/posse`, DERIVED from the resolvers and checked by
// ASKING them (ranger-base-h3n11). FenceCLIHomes' shape, one variable over,
// and clihomefence.go's header is the argument for both.
//
// WHY IT EXISTS. posseCacheDir (suitelock.go) reads $XDG_CACHE_HOME AHEAD of
// $HOME, and five stores resolve through it or spell its branch themselves:
// the suite slots, the box's upgrade lock, the bd-write locks, the
// hook-sightings records G12's third source reads, and the plan-usage
// snapshot. internal/posse's TestMain pins $HOME to one temp home and calls
// FenceCLIHomes, which fences the CLI CONFIG homes only — so on a seat or a
// CI leg whose environment exports $XDG_CACHE_HOME, every one of those five
// was the real box-wide store and not the temp HOME's, for the whole binary.
//
// MEASURED 2026-12-27, this box, linux, a pre-built arm-1 binary, the real
// `~/.cache/posse` never written (ranger-base-5ed71): with $XDG_CACHE_HOME
// pointed at a scratch store holding ONE planted hook-sighting record, a
// sweep pin whose App carried no HookSightingsDir seam read that record and
// reddened; with the variable unset, green 5 for 5. That is the
// ranger-base-m33n5 tmpdir class in a different variable — the verdict turns
// on the environment the box hands the binary, so it is green where it is
// written and red where nobody is watching.
//
// TWO HALVES, and the second is the one that holds — FenceCLIHomes' own
// division, for its own reason:
//
//  1. CacheOverrideVars is the list, taken from the consts the resolvers
//     themselves read (SuiteLockDirVar, CacheHomeVar in suitelock.go) rather
//     than spelled again here. FenceCacheHome UNSETS every one of them
//     before it applies the binary's own rows.
//  2. CacheFenceEscapes then asks the real resolvers where they land. A
//     store that grows a new environment input, or a sixth store added
//     tomorrow, shows up as an answer outside the fence — the code answers,
//     not a hand-kept list. cacheseamfence_qa_test.go's census is the other
//     end of the same rule: a read of either variable in a function this
//     file does not ask is a store the fence cannot see.
//
// WHY IT IS NOT A FOURTH HALF OF FenceCLIHomes, which is where its two
// siblings ride. Its subject is five stores that are nobody's CONFIG home,
// and the three binaries that fence do not agree about the cache the way
// they agree about the config homes. All three fence it; there are two
// shapes, and one call each, named at the call site, is what says which of
// them a binary is doing:
//
//   - internal/posse replaces $HOME with a temp home, so UNSETTING is the
//     whole of its fence and it passes NO rows (herdr_test.go's TestMain).
//   - cmd/posse and internal/treepins keep the operator's $HOME on purpose,
//     so unsetting alone would leave every store on its $HOME fallback — the
//     operator's own ~/.cache/posse — and each passes ONE row naming a
//     directory (each package's configdirfence_test.go; ranger-base-a42aa
//     gave internal/treepins the third fence, ranger-base-ihco9 folded it
//     into this call).
//
// THE ROW HAS A PRICE, which a call site that copies the row inherits: `go`
// resolves GOCACHE as $GOCACHE, else os.UserCacheDir()/go-build, which on
// linux IS $XDG_CACHE_HOME — so a row pointing the cache root at a tempdir
// hands every `go build`, `go run` and scripts/gotest.sh child of that
// binary a COLD build cache. A binary that passes a row pins GOCACHE to the
// real one FIRST, ahead of this call. internal/treepins does, held by a pin
// that reads the ENVIRONMENT and not the source, so it catches the pin
// deleted and the pin moved below the fence alike
// (gocachefence_qa_test.go, ranger-base-otytw); cmd/posse does not — see
// ranger-base-gszjx. internal/posse pins GOCACHE and GOMODCACHE for the
// sibling reason one variable over, its TestMain having moved $HOME
// (ranger-base-6vvgs, held by gocachetemphome_qa_test.go).
//
// MISE_CACHE_DIR IS DERIVED FROM $XDG_CACHE_HOME AND MUST STAY SO. A caller
// that pins mise's dirs off the XDG roots (internal/posse's TestMain, so
// that `claude`, `codex` and `gh` resolve to the operator's real installs
// rather than re-downloading a toolchain into a temp home —
// ranger-base-32bdv) does that derivation BEFORE this fence, never after.

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// CacheOverrideVars names every environment variable this package's
// cache-rooted resolvers honour ahead of $HOME: the cache ROOT, which moves
// every store under it, and the suite queue's own slot-dir override, which
// moves SuiteLockDir alone (and deliberately not the upgrade lock beside it
// — posseCacheDir's header says why). A fresh slice each call.
func CacheOverrideVars() []string {
	return []string{CacheHomeVar, SuiteLockDirVar}
}

// cacheResolutions is every cache-rooted store this package resolves, asked
// in this process's environment, keyed by the resolver's name. An answer
// that cannot be had (no home and no override: posseCacheDir answers "") is
// "" with ok false, which the fence reads as an escape, CLIHomeFenceEscapes'
// reading and for its reason — an unknown location is not a fenced one.
//
// It reads no environment variable itself, which is what lets the census in
// cacheseamfence_qa_test.go say "every read of a cache-root variable is
// inside a resolver this list asks" with no exemption for the asker.
func cacheResolutions() []struct {
	name   string
	answer string
	ok     bool
} {
	// The plan-usage snapshot is asked through the App method and not
	// through PlanUsageCacheDirIn, whose two inputs are PARAMETERS
	// (plancache.go says why): the method is the resolver a real process
	// uses, so it is the one whose answer is worth fencing. A zero App
	// carries no PlanUsageDir seam, so it answers the box's own store.
	snapshot, _ := (&App{}).PlanUsagePaths()
	rows := []struct {
		name   string
		answer string
		ok     bool
	}{
		{"posseCacheDir", posseCacheDir(), posseCacheDir() != ""},
		{"SuiteLockDir", SuiteLockDir(), SuiteLockDir() != ""},
		{"UpgradeLockPath", UpgradeLockPath(), UpgradeLockPath() != ""},
		{"bdWriteLockDir", bdWriteLockDir(), bdWriteLockDir() != ""},
		{"hookSightingsDir", hookSightingsDir(), hookSightingsDir() != ""},
		{"PlanUsagePaths", snapshot, snapshot != ""},
	}
	return rows
}

// CacheResolverNames is cacheResolutions' keys, in order — the declared
// population of cache-rooted stores, exported so a census in another
// package could read it and so that the pin in this one is not a second
// copy of the list it is checking.
func CacheResolverNames() []string {
	out := make([]string, 0, len(cacheResolutions()))
	for _, r := range cacheResolutions() {
		out = append(out, r.name)
	}
	return out
}

// CacheFenceEscapes names each cache-rooted resolver whose answer, in this
// process's environment, is not root or under it. Empty means fenced. It
// returns resolver NAMES only and never the answers: an escaped answer is,
// by definition, a path into a store this box shares with every other
// session on it.
func CacheFenceEscapes(root string) []string {
	// A relative or empty root fences nothing: every answer would be read
	// against whatever cwd the binary happens to have.
	fenced := filepath.IsAbs(root)
	var out []string
	for _, r := range cacheResolutions() {
		// pathUnder is worktree.go's, symlink-resolved, because macOS hands
		// out temp dirs behind /var -> /private/var.
		if !fenced || !r.ok || !pathUnder(r.answer, root) {
			out = append(out, r.name)
		}
	}
	return out
}

// FenceCacheHome unsets every CacheOverrideVars name, applies rows (a
// binary's own fence: the variables it points INTO root — nil when
// unsetting alone already lands every store under root, which is true of a
// binary that has replaced $HOME with root), and then asks the resolvers. A
// non-nil error names the escaped resolvers and the variable NAMES in force
// — never their values — and the caller is expected to stop the binary on
// it.
func FenceCacheHome(root string, rows map[string]string) error {
	for _, name := range CacheOverrideVars() {
		// UNSET and not "": posseCacheDir and bdWriteLockDir both test the
		// value for emptiness, so "" and absent resolve alike today — but
		// scripts/suite-lock.sh's suite_lock_dir() uses `${VAR:-…}`, which
		// reads "" as a value, and a fence whose two halves disagree about
		// the third state is the hole CLAUDE_SECURESTORAGE_CONFIG_DIR was
		// (ranger-base-u3kft).
		if err := os.Unsetenv(name); err != nil {
			return fmt.Errorf("cache fence: unset %s: %v", name, err)
		}
	}
	keys := make([]string, 0, len(rows))
	for k := range rows {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if err := os.Setenv(k, rows[k]); err != nil {
			return fmt.Errorf("cache fence: set %s: %v", k, err)
		}
	}
	if esc := CacheFenceEscapes(root); len(esc) > 0 {
		return fmt.Errorf("cache fence: %s answer outside the fence %s; cache-root variable names in force: %s",
			strings.Join(esc, ", "), root, strings.Join(cacheNamesInForce(), " "))
	}
	return nil
}

// cacheNamesInForce lists, by NAME only, every variable in the environment
// that could plausibly move a cache-rooted store: the honoured list, and any
// path-shaped name (…_DIR, …_HOME, …_PATH, …_FILE) that names a cache or an
// XDG root — the second half is what makes an escape through a variable no
// list knows about legible, cliHomeNamesInForce' reason and its shape.
func cacheNamesInForce() []string {
	seen := map[string]bool{}
	for _, name := range CacheOverrideVars() {
		if _, ok := os.LookupEnv(name); ok {
			seen[name] = true
		}
	}
	for _, kv := range os.Environ() {
		name, _, _ := strings.Cut(kv, "=")
		pathy := false
		for _, s := range []string{"_DIR", "_HOME", "_PATH", "_FILE"} {
			pathy = pathy || strings.HasSuffix(name, s)
		}
		if pathy && (strings.Contains(name, "CACHE") || strings.HasPrefix(name, "XDG_")) {
			seen[name] = true
		}
	}
	out := make([]string, 0, len(seen))
	for n := range seen {
		out = append(out, n)
	}
	sort.Strings(out)
	if len(out) == 0 {
		return []string{"(none)"}
	}
	return out
}
