package posse

// `posse promote` — the constitution's `make install` (ADR 0015 §2/§3).
//
// The mechanism repo has a promotion step and the constitution did not:
// `~/.config/rhq` was a symlink into the instance repo, one inode, so a
// saved PID was in force at the next launch, uncommitted edits included.
// This file is the step that was missing. The home stops being the repo and
// becomes a COPY of it, taken from a commit, recorded in a manifest, and
// re-checked at every launch.
//
// Three things the home holds that promote deliberately does NOT write, each
// for a different reason, and each spelled in code rather than in prose so a
// later edit has to argue with a symbol:
//
//	envs/      secret values, gitignored by the constitution repo's own
//	           policy — there is no commit to promote them from, and a copy
//	           path that widens 0600 publishes tokens to every process of
//	           this user (ADR 0015 §7). Promote never creates, copies, or
//	           touches it. `posse init` seeds it, TightenEnvPerms re-asserts
//	           its modes, and the seatbelt never grants it.
//	state/     machine-local runtime data, derived and never committed —
//	           there is no commit to promote it from. It is not
//	           session-writable either, and was until ranger-base-6akzw
//	           (finding ranger-base-y438o): SeatbeltWritable has not
//	           granted posse's state dir since, and bwrap builds its write
//	           set from the same function. What a seat writes there is its
//	           own gates dir and that dir's two audit logs; every other
//	           writer of a StateDir member is the launcher or the
//	           dispatcher (seatbelt.go, the census paragraph where the
//	           grant used to be).
//	personas/  persona memory (ORDERS), whose write loop is a session end —
//	           excluded from promotion and the manifest on purpose (§5).
//
// The fence is spelled twice, and neither spelling is the wall: every crew
// PID denies `Bash(posse promote:*)` (an L1-realizable named verb), and
// promote itself refuses under the persona env marker. What NOTICES a
// constitution that changed without a promotion is the manifest — the launch
// verify below, which is detection at every tier including the shims tier
// seven of eight personas actually run on (the shape ranger-base-5na asked
// for, with the trust anchor it lacked).

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// PromotedPaths is the promoted set: what `posse promote` copies out of the
// constitution and what the launch verify hashes, relative to both the
// constitution source directory and the home. `config.yaml` is a file, the
// other four are trees.
//
// `runtimes` joined 2026-09-01 (ADR 0039 D2, ranger-base-ight8). The
// per-key runtime overlay (ADR 0021) is read at every launch and is the
// only thing that makes a tier's current model current — it was the one
// launch-read fact at the home that no manifest attested to, written by no
// code path and holding no secret, so it belongs here on the same terms as
// `config.yaml`. Every consequence of the addition is a reader of this
// list: the copy, the removal, the manifest, the launch verify, the
// seatbelt's HomeConstitutionPaths and the commit wall's
// ConstitutionRepoPaths. That is the point of the list.
//
// It is a var and not a const list so a test can prove the exclusions below
// are not in it; nothing mutates it at runtime.
var PromotedPaths = []string{"agents", PromotedConfigFile, "recipes", "runtimes", "skills"}

// PromotedConfigFile is the one FILE in that list, spelled once because two
// readers need the basename rather than the list: App.ConfigPath joins it onto
// the home, and HomeConstitutionFiles (seatbelt.go) answers which of the
// constitution paths are files for a mechanism that has to know a path's kind
// before it can make one (ranger-base-ppnds).
const PromotedConfigFile = "config.yaml"

// PromotedProse renders PromotedPaths for a sentence an operator READS —
// each tree with a trailing slash, `config.yaml` as itself — with `last` as
// the word before the final member ("and", or "" for a bare comma list).
//
// It exists because four shipped sentences spelled the promoted set out by
// hand and went quietly false the day `runtimes` joined it (ADR 0039 D2,
// ranger-base-ight8; the drift found by ranger-base-b22vq): the commit
// wall's own refusal explained itself with a list that omitted the path it
// had just refused, and the promote verb's help, the init stamp and the
// seatbelt all-clear each named four of five. ADR 0039 D2's argument is that
// one token widens every reader; a sentence that spells the list by hand is
// not a reader, so these four read this instead.
//
// The tree/file split is taken from the path and not from a second list:
// `config.yaml` is the one member with an extension, and a member added with
// one gets the same treatment without an edit here.
func PromotedProse(last string) string {
	names := make([]string, 0, len(PromotedPaths))
	for _, p := range PromotedPaths {
		if path.Ext(p) == "" {
			p += "/"
		}
		names = append(names, p)
	}
	if last == "" || len(names) < 2 {
		return strings.Join(names, ", ")
	}
	return strings.Join(names[:len(names)-1], ", ") + " " + last + " " + names[len(names)-1]
}

// NotPromoted names what lives at the home and is never promoted — the
// list exists so the exclusion is greppable and testable, not so anything
// reads it in the copy path (the copy path only ever walks PromotedPaths).
var NotPromoted = []string{ConstitutionEnvsDir, "state", "personas"}

// ConstitutionEnvsDir is `envs/` as both the home and the constitution repo
// spell it. It is NOT promoted (§7: secret values, gitignored, no commit to
// promote them from) and it is still constitution — HomeConstitutionPaths
// keeps it out of every seatbelt grant for that reason, and
// ConstitutionRepoPaths keeps it out of a persona's commits for the same
// one. Named rather than repeated so the two lists cannot drift.
const ConstitutionEnvsDir = "envs"

// ConstitutionSourceDir is where the constitution's promoted set lives
// inside the constitution REPO — `<repo>/posse/agents`,
// `<repo>/posse/skills` and so on, the layout `posse promote` reads from and
// the one the commit wall's path class is spelled with (ranger-base-ak3e).
// It moved from `rhq` by ADR 0046: the same name on both sides of the
// promote copy, so a manifest key reads the same in either tree.
const ConstitutionSourceDir = "posse"

// ConstitutionRepoPaths is the constitution class as a REPO spells it,
// slash-separated and relative to the repo top: every PromotedPaths entry
// under ConstitutionSourceDir, plus `envs/`. Read by the commit wall's
// constitution arm at hook-render time so that adding a path to
// PromotedPaths widens the wall in the same edit (ranger-base-ak3e) — the
// mirror of HomeConstitutionPaths, which does the same for the home.
//
// `envs/` is in it even though promote never writes it: a persona commit
// that adds `posse/envs/foo.env` to the constitution repo is a secret in a
// git history whether or not any promote would copy it.
func ConstitutionRepoPaths() []string {
	out := make([]string, 0, len(PromotedPaths)+1)
	for _, p := range PromotedPaths {
		out = append(out, path.Join(ConstitutionSourceDir, p))
	}
	return append(out, path.Join(ConstitutionSourceDir, ConstitutionEnvsDir))
}

// ConstitutionEveryRepoPaths is the EVERY-REPO half of the commit wall's
// class, and it is derived rather than listed: the sorted, deduplicated
// union of Runtime.ProjectConfig over the BUILT-IN runtimes, with
// ClaudeProjectConfig and ClaudeProjectConfigLocal named explicitly as
// well.
//
// WHAT THE CLASS IS, now that it is derived. A Runtime.ProjectConfig entry
// is a repo→box executable configuration channel: the hook, MCP, plugin and
// settings declarations a runtime reads out of its session DIRECTORY before
// any model turn (ADR 0002 "Project configuration is a launch input"). The
// wall's every-repo arm has always been exactly that class — ADR 0015 §3's
// "Third" paragraph and constitutionGuardBody's own header both say
// `.claude/settings*.json` is "not this ADR's promoted set, but the same
// class by blast radius". It then enumerated the criterion BY HAND for the
// one runtime that existed, so a persona commit was refused on claude's two
// files and landed on `.grok/hooks`, `.mcp.json`, `.codex/config.toml` and
// bob's five — and the launcher fast-forwards such a commit onto main at
// close, after which every later seat of that runtime in the repo degrades
// on it (ProjectConfigTrust, parity.go) until someone removes it
// (ranger-base-ihda8, measured 2026-10-31: 6 grok entries, 1 codex, 5 bob,
// uncovered). Deriving the list widens the enumeration and leaves the
// criterion where it already was, which is why this needed no operator
// ruling.
//
// THE TWO CLAUDE FILES ARE NAMED ANYWAY, and that is not belt-and-braces.
// ranger-base-az93's reason for them is the DENY LIST, which is
// permissions — and the launch check's exec-channel keys deliberately leave
// `permissions` out (grokProjectConfigKeys, runtime.go: posse's own
// `.claude/settings.json` is permissions-only and has to stay a clean grok
// launch). Two different reasons for the same two paths. Today the union
// already contains them; naming them keeps that true if claude's
// declaration ever changes.
//
// BUILT-INS ONLY — not the `runtimes/<name>.yaml` overlay (ADR 0021) and
// not a template runtime's `project_config:`. The hook is rendered at
// install and the land belt runs at close, and an overlay can differ
// between those two moments, so reading it here would break the one
// property this function exists for: two readers, one list. A template
// runtime's declared channel is still covered where it is read — the launch
// check (ProjectConfigTrust), which reads the overlaid Runtime. ASSUMED
// acceptable (ranger-base-t03st, recorded in ADR 0015 §3).
//
// MATCHED BY PATH, never by key. The wall keeps its exact-or-directory-
// prefix rule, so `ProjectConfigKeys`' narrowing does not reach here: a
// permissions-only edit to `.claude/settings.json` is already refused
// (az93), and the rendered sh cannot parse JSON keys faithfully anyway.
func ConstitutionEveryRepoPaths() []string {
	seen := make(map[string]bool, 16)
	out := make([]string, 0, 16)
	add := func(p string) {
		if p == "" || seen[p] {
			return
		}
		seen[p] = true
		out = append(out, p)
	}
	add(ClaudeProjectConfig)
	add(ClaudeProjectConfigLocal)
	for i := range builtinRuntimes {
		for _, p := range builtinRuntimes[i].ProjectConfig {
			add(p)
		}
	}
	sort.Strings(out)
	return out
}

// ConstitutionRepoMarker is how a hook decides, at commit time, that the
// repo it is in IS the constitution repo: its top level has this directory.
// `posse/agents` and not the whole promoted set, because it is the one member
// no constitution can be missing — a PID dir IS what makes a tree the
// fleet's law — and asking for a tree rather than a file keeps a stray
// `posse/config.yaml` in some unrelated repo from widening the wall there.
const ConstitutionRepoMarker = ConstitutionSourceDir + "/agents"

// ConstitutionClassIn is the class as the repo at top spells it, and is the
// GO reading of exactly what the commit wall's constitution arm renders into
// sh (gates.go constitutionGuardBody): ConstitutionEveryRepoPaths in every
// repo, plus ConstitutionRepoPaths in a repo whose top level carries
// ConstitutionRepoMarker.
//
// Two readers, one list, on purpose (ranger-base-ak3e). The hook is the L3
// arm and stands down to `env -i`; the launcher's land path is the belt
// behind it, runs operator-side and cannot be env-scrubbed by the session it
// is judging. A belt spelled from a second list is a belt that drifts, and
// the day it drifts is the day the shim tier is the only one holding.
func ConstitutionClassIn(top string) []string {
	class := ConstitutionEveryRepoPaths()
	if fi, err := os.Stat(filepath.Join(top, filepath.FromSlash(ConstitutionRepoMarker))); err == nil && fi.IsDir() {
		class = append(class, ConstitutionRepoPaths()...)
	}
	return class
}

// InConstitutionClass names the class member a repo-relative, slash-separated
// path falls under, "" when none. It is the Go spelling of the hook's
// `case` arms (gates.go constitutionGuardBody); constitutionClassMatch says
// which rule matched.
func InConstitutionClass(class []string, p string) string {
	m, _ := constitutionClassMatch(class, p)
	return m
}

// constitutionClassMatch is the class rule, made RESOLUTION-equivalent on
// this box (ranger-base-g55ah, fixing ranger-base-y52v6). The thing the wall
// defends is what the filesystem resolves, and the staged name is only a
// proxy for it, so two rules sit on top of the old exact-or-under match:
//
//   - ANCESTOR (above == true): a staged path that some member lies under.
//     `ln -s vendorcfg .claude` stages ".claude" alone, mode 120000, and
//     `.claude/settings.json` then resolves into it. Deliberately NOT keyed on
//     the mode: a gitlink (160000) or a plain file at `.claude` is the same
//     shape and refusing it costs nothing.
//   - FOLD: names are compared component by component under
//     constitutionFoldEqual — each non-ASCII rune the volume RESOLVES to an
//     ASCII string replaced by that string (constitutionResolveRunes), then
//     strings.EqualFold for ASCII case. `.Claude/settings.json`,
//     `.claude/ſettings.json` (U+017F) and `.groK/hooks` (U+212A) all open
//     the canonical file. Never a byte-length prefix (ſ is two bytes, s is
//     one) and never strings.ToLower, which leaves ſ alone.
//
// Every member is ASCII and its own fold (pinned), so the only non-ASCII
// spellings that can reach a member are the closed set in
// constitutionResolveRunes — which is also all the sh arm has to fold.
// Sufficiency is the table's property and not the class's: two rows resolve
// to ";" and "`", which no live member carries, and nine resolve to two or
// three letters, which `posse`, `config` and `custom` do (ranger-base-l717c).
func constitutionClassMatch(class []string, p string) (member string, above bool) {
	if p == "" {
		return "", false
	}
	pc := strings.Split(p, "/")
	for _, m := range class {
		mc := strings.Split(m, "/")
		switch {
		case len(pc) >= len(mc) && foldPrefix(mc, pc):
			return m, false
		case len(pc) < len(mc) && foldPrefix(pc, mc):
			return m, true
		}
	}
	return "", false
}

// foldPrefix reports whether every component of a resolves to the component
// of b at the same index; len(a) <= len(b) is the caller's.
func foldPrefix(a, b []string) bool {
	for i := range a {
		if !constitutionFoldEqual(a[i], b[i]) {
			return false
		}
	}
	return true
}

// constitutionFoldEqual reports whether two path components open the same
// file on a volume that is case- AND normalization-insensitive. It is the Go
// spelling of the sh arm's posse_cls_fold (gates.go): resolve the non-ASCII
// runes this box was measured to resolve, then compare ASCII case. Each
// component is folded WHOLE before the compare, which is what makes a
// lengthening fold safe here.
//
// strings.EqualFold alone is NOT this (ranger-base-qu8wn, from
// ranger-base-g55ah): it is Go's simple case fold, two of the table's runes
// reach ASCII through NORMALIZATION rather than case, and nine through a FULL
// fold that lengthens them (ranger-base-l717c) — EqualFold answers
// false for U+037E vs ";" and U+1FEF vs "`" (measured), while APFS opens the
// ASCII file for both.
func constitutionFoldEqual(a, b string) bool {
	return strings.EqualFold(constitutionFold(a), constitutionFold(b))
}

// constitutionFold replaces every constitutionResolveRunes rune with the
// ASCII string the volume resolves it to, leaving everything else alone.
// ASCII case is the caller's (strings.EqualFold, or the sh arm's tr). The
// result can be LONGER than s (U+00DF, two bytes, becomes "ss"; U+FB03, three
// bytes, becomes "ffi"), so nothing may slice a folded name by an offset read
// off the unfolded one — every caller compares whole folded components.
func constitutionFold(s string) string {
	at := -1
	for i, r := range s {
		if _, ok := constitutionResolveASCII(r); ok {
			at = i
			break
		}
	}
	if at < 0 {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	b.WriteString(s[:at])
	for _, r := range s[at:] {
		if a, ok := constitutionResolveASCII(r); ok {
			b.WriteString(a)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func constitutionResolveASCII(r rune) (string, bool) {
	if r < 0x80 {
		return "", false
	}
	for _, f := range constitutionResolveRunes {
		if f.R == r {
			return f.ASCII, true
		}
	}
	return "", false
}

// constitutionResolveRunes is the CLOSED set of non-ASCII runes a
// case-insensitive APFS volume RESOLVES to an ASCII STRING, with that string.
// It is an EQUIVALENCE table for the filesystem, not a census of Go's simple
// case fold: APFS compares names under normalization AND full case folding,
// so a rune can reach ASCII through NFC (U+037E, U+1FEF), through a simple
// fold (U+017F, U+212A), or through a FULL fold that lengthens it — U+00DF
// opens "ss" and U+FB03 opens "ffi". A rune->byte table could not say the
// third kind, and `poße/config.yaml` landed past both readers of the wall
// (MEASURED, ranger-base-l717c; this shape is ranger-base-uvcj8's fix).
//
// DERIVED: for every rune 0x80..0x10FFFF, NFC, then full case fold
// (cases.Fold), then NFC, keeping every pure-ASCII result — exactly these 13.
// MEASURED 2026-11-01 (ranger-base-l717c, re-measured by ranger-base-uvcj8's
// filer), Darwin 25.6, case-insensitive APFS: one fixture file per graphic
// ASCII character and per a-z string of length 2 and 3, then every rune
// opened by name — the same 13, none derived-but-not-measured and none
// measured-but-not-derived. U+0130 LATIN CAPITAL LETTER I WITH DOT ABOVE is
// the negative control; it folds to "i" plus a combining dot and opens
// nothing.
//
// Both readers fold through this table: the Go belt in constitutionFold, the
// sh arm through the sed line constitutionFoldSed renders from it, and then
// each applies ASCII case. TestQAConstitutionResolveRunesAreTheClosedSet
// re-derives the set over every rune and reds when a Unicode table bump adds
// one, rather than quietly leaving a spelling that resolves to a class member
// unfolded by both arms.
var constitutionResolveRunes = []struct {
	R     rune
	ASCII string
}{
	{0x00DF, "ss"},  // LATIN SMALL LETTER SHARP S — full case fold
	{0x017F, "s"},   // LATIN SMALL LETTER LONG S — case fold
	{0x037E, ";"},   // GREEK QUESTION MARK — NFC singleton
	{0x1E9E, "ss"},  // LATIN CAPITAL LETTER SHARP S — full case fold
	{0x1FEF, "`"},   // GREEK VARIA — NFC singleton
	{0x212A, "k"},   // KELVIN SIGN — case fold, and NFC to "K"
	{0xFB00, "ff"},  // LATIN SMALL LIGATURE FF — full case fold
	{0xFB01, "fi"},  // LATIN SMALL LIGATURE FI — full case fold
	{0xFB02, "fl"},  // LATIN SMALL LIGATURE FL — full case fold
	{0xFB03, "ffi"}, // LATIN SMALL LIGATURE FFI — full case fold
	{0xFB04, "ffl"}, // LATIN SMALL LIGATURE FFL — full case fold
	{0xFB05, "st"},  // LATIN SMALL LIGATURE LONG S T — full case fold
	{0xFB06, "st"},  // LATIN SMALL LIGATURE ST — full case fold
}

// ConstitutionTouched names every (path, class member) pair in paths, in the
// order the paths came, each rendered as the refusal prints it. Empty is the
// ordinary case and the only one that lands. The path is printed as STAGED,
// never folded, so the reader sees the spelling they typed.
func ConstitutionTouched(class, paths []string) []string {
	var out []string
	for _, p := range paths {
		m, above := constitutionClassMatch(class, p)
		switch {
		case m == "":
		case above:
			out = append(out, p+" (a path above class member "+m+" (symlink, submodule or file))")
		default:
			out = append(out, p+" (class: "+m+")")
		}
	}
	return out
}

// PromoteManifestFile is the manifest's name at the home, BESIDE the
// promoted copy and not under state/.
//
// The reason that used to be given here — state/ "stays session-writable",
// so an anchor under it is one any session could rewrite — stopped holding
// at ranger-base-6akzw, which took posse's state dir out of
// SeatbeltWritable. The placement does not move, and the reason it does not
// is now a stronger one (ADR 0015 §2, Manifest, amended 2026-12-27):
// state/ holds what the LAUNCHER writes and then runs or trusts outside
// every wall, and a trust anchor is not that class of thing.
const PromoteManifestFile = "promoted.json"

// promoteManifestVersion is bumped when the file's shape changes. A manifest
// from the future is not read and not guessed at — it degrades the launch
// the same way a mismatch does, because posse cannot say what it covers.
const promoteManifestVersion = 1

// PromoteManifest is what the home records about its own constitution.
// Seeded means `posse init` wrote it from the embedded examples — a fresh
// box has a real manifest (so the launch verify never fires on a clean
// install) and no commit behind it, which is the honest difference.
//
// What `seeded` does NOT mean, and what nothing may read it as: that posse
// laid these bytes down. SeedPromoteManifest hashes whatever is on disk at
// the moment it runs, and the homes it has already run on include older ones
// full of the operator's own files, personas they adopted in place included
// — init stamped every home that had none until ranger-base-h7cd stopped it
// (init.go: only a home init actually seeded gets one now; an existing
// instance keeps whatever manifest it already has). The manifest is an ANCHOR
// ("these bytes were here when posse started watching"), never provenance
// ("posse wrote these bytes"). Provenance for a seed file has its own answer,
// isShippedExample in exampledigests.go; taking it off Seeded instead retired
// an operator's persona out of routing in two inits (ranger-base-rgx0).
type PromoteManifest struct {
	Version    int               `json:"version"`
	Posse      string            `json:"posse,omitempty"` // VersionString() of the binary that wrote this
	Set        []string          `json:"set,omitempty"`   // PromotedPaths as that binary knew it
	PromotedAt string            `json:"promoted_at"`
	Seeded     bool              `json:"seeded,omitempty"`
	Source     string            `json:"source,omitempty"` // constitution dir promoted from
	Repo       string            `json:"repo,omitempty"`   // its git root
	SHA        string            `json:"sha,omitempty"`    // the commit promoted
	Files      map[string]string `json:"files"`            // slash path → sha256 hex
}

// stampWriter records WHICH posse wrote this manifest and WHAT SET it walked
// while writing it (ranger-base-39jnl). Both writers call it, and neither
// field is ever read as a permission — they exist so a mismatch can name its
// cause instead of pointing at a file.
//
// The set is the load-bearing half. `Files` alone cannot distinguish "the
// home has no runtimes/" from "the posse that wrote this did not know
// runtimes/ existed", and that ambiguity is the whole of the 2026-09-02
// outage: a 08-29 release binary shadowed the promoted one on PATH, its
// PromotedPaths predated `runtimes` joining the set (ADR 0039 D2), so
// HashPromotedSet never walked runtimes/ while the manifest named
// runtimes/claude.yaml — and every dispatched launch was refused for ~90
// minutes over a file that was present and hash-matched.
func (m *PromoteManifest) stampWriter() {
	m.Posse = VersionString()
	m.Set = append([]string{}, PromotedPaths...)
}

// PromoteManifestPath is where the manifest sits.
func (a *App) PromoteManifestPath() string { return filepath.Join(a.Home, PromoteManifestFile) }

// ReadPromoteManifest reads the manifest at path. A missing file is (nil,
// nil): the home was never promoted or seeded, and there is nothing to
// verify against — every install that predates ADR 0015 is in that state
// and must keep launching.
func ReadPromoteManifest(p string) (*PromoteManifest, error) {
	b, err := os.ReadFile(p)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var m PromoteManifest
	if err := json.Unmarshal(b, &m); err != nil {
		return nil, Die("%s is not readable as a promote manifest: %v", AbbrevHome(p), err)
	}
	if m.Version > promoteManifestVersion {
		return nil, Die("%s is version %d; this posse understands %d", AbbrevHome(p), m.Version, promoteManifestVersion)
	}
	return &m, nil
}

func (m *PromoteManifest) write(p string) error {
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(p, append(b, '\n'), 0o644)
}

// sha256File is the per-file hash the manifest records.
func sha256File(p string) (string, error) {
	sum, _, err := sha256FileN(p)
	return sum, err
}

// sha256FileN is sha256File plus the bytes it actually read through the
// hash — the work half of the reading promoteWork keeps.
func sha256FileN(p string) (string, int64, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", n, err
	}
	return hex.EncodeToString(h.Sum(nil)), n, nil
}

// promoteWork is what one promoted-set walk DID: the regular files it
// opened and the bytes it read through the hash. It is the load-independent
// reading of the launch verify's cost, and it exists because the wall-clock
// one is not: a worst-of-N millisecond bound inside a test binary running
// hundreds of parallel tests reds on a single descheduling, which is how
// one `make test` over an identical tree passed this pin in arms 1 and 2
// and failed it in arm 3 (ranger-base-wcy4s).
//
// Both regressions ADR 0015's negligible-cost assumption actually guards
// against MULTIPLY these counts — hashing per launch in a loop multiplies
// Files, reading the whole tree twice doubles both — while a loaded box
// moves neither. The counts are per call: VerifyPromoted carries the
// reading of its own walk on the verdict, so a second walk inside one
// verify is visible as the doubling it is.
type promoteWork struct {
	Files int   // regular files opened and hashed
	Bytes int64 // bytes read through the hash
}

// HashPromotedSet hashes the promoted set under root, keyed by slash-
// separated path relative to root. A promoted path that is absent
// contributes nothing — an instance with no skills/ is not a mismatch, it
// is an instance with no skills.
//
// Only regular files are hashed. A symlink or a device node inside the
// promoted set is not prose posse can attest to, so it is reported as an
// entry with no hash — which is a mismatch on both sides of the comparison
// and therefore never silently blessed.
func HashPromotedSet(root string) (map[string]string, error) {
	return hashPromotedSet(root, &promoteWork{})
}

// hashPromotedSet is HashPromotedSet with the walk's work tallied into w,
// for the callers that want to assert over the work rather than the clock.
func hashPromotedSet(root string, w *promoteWork) (map[string]string, error) {
	out := map[string]string{}
	for _, rel := range PromotedPaths {
		p := filepath.Join(root, rel)
		st, err := os.Lstat(p)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if !st.IsDir() {
			sum, err := hashEntry(p, st, w)
			if err != nil {
				return nil, err
			}
			out[rel] = sum
			continue
		}
		err = filepath.WalkDir(p, func(fp string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() {
				return nil
			}
			info, err := d.Info()
			if err != nil {
				return err
			}
			sum, err := hashEntry(fp, info, w)
			if err != nil {
				return err
			}
			r, err := filepath.Rel(root, fp)
			if err != nil {
				return err
			}
			out[filepath.ToSlash(r)] = sum
			return nil
		})
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// notRegular is the hash recorded for an entry posse cannot attest to. It is
// not a hex string, so it can never collide with a real one.
const notRegular = "not-a-regular-file"

func hashEntry(p string, info os.FileInfo, w *promoteWork) (string, error) {
	if !info.Mode().IsRegular() {
		return notRegular, nil
	}
	sum, n, err := sha256FileN(p)
	w.Files++
	w.Bytes += n
	return sum, err
}

// ─── the launch verify ───────────────────────────────────────────────────────

// PromoteVerdict is one launch's reading of the home against its manifest.
// The zero value is OK: no manifest, nothing promoted, nothing to say.
type PromoteVerdict struct {
	Manifest *PromoteManifest
	Changed  []string      // hashed differently than the manifest records
	Missing  []string      // the manifest names it; the home does not have it
	Added    []string      // the home has it; the manifest does not name it
	Err      error         // the manifest or the home could not be read at all
	Elapsed  time.Duration // what the check cost (ADR 0015 marks this ASSUMED-negligible)

	// Drift is the promoted-set disagreement between the manifest's writer
	// and this binary, rendered, or "" when the two walk the same set
	// (ranger-base-39jnl). It is a DIAGNOSIS, never a verdict: it does not
	// enter OK(), it only leads Line() when there is already a mismatch to
	// explain — a newer posse reading an older manifest is the ordinary
	// upgrade order, and refusing on the drift alone would take the fleet
	// down on every release that widens PromotedPaths.
	Drift string

	// work is what this verify's walk did — files opened, bytes hashed.
	// Unexported because it is nobody's verdict: it is the load-independent
	// reading the cost pin asserts over, in place of the wall clock
	// (ranger-base-wcy4s). Elapsed above stays, reported rather than
	// bounded tightly, because ADR 0015's question is about a launch's
	// seconds and only a clock answers that.
	work promoteWork
}

// manifestRoots is the promoted set a manifest was written for: its own
// `set` when it records one, else the top-level segment of every key in
// Files — which is what makes this readable on the manifests already on
// disk, written before the field existed.
//
// The derived form is one-directional by construction and says so: a home
// with no skills/ contributes no `skills` key, so a derived set is a SUBSET
// of what its writer walked. That is why setDrift below only ever concludes
// "the manifest names a root this binary does not walk" from it, and needs
// the recorded `set` for the other direction.
func manifestRoots(m *PromoteManifest) (roots []string, recorded bool) {
	if len(m.Set) > 0 {
		return append([]string{}, m.Set...), true
	}
	seen := map[string]bool{}
	for p := range m.Files {
		root := p
		if i := strings.Index(p, "/"); i >= 0 {
			root = p[:i]
		}
		if !seen[root] {
			seen[root] = true
			roots = append(roots, root)
		}
	}
	sort.Strings(roots)
	return roots, false
}

// setDrift renders the promoted-set disagreement, or "" when there is none.
//
// This is the line the 2026-09-02 outage needed and did not get. `posse
// promote` had written a manifest naming runtimes/claude.yaml; the binary
// PATH then resolved was a release from three days earlier whose
// PromotedPaths had no `runtimes` in it, so HashPromotedSet never walked the
// directory and VerifyPromoted reported `missing runtimes/claude.yaml` —
// about a file that was present, readable and hash-identical. The file was
// never the fact. The two lists were.
func setDrift(m *PromoteManifest) string {
	theirs, recorded := manifestRoots(m)
	mine := PromotedPaths
	have := map[string]bool{}
	for _, p := range mine {
		have[p] = true
	}
	var onlyTheirs []string // in the manifest's set, not in this binary's
	for _, p := range theirs {
		if !have[p] {
			onlyTheirs = append(onlyTheirs, p)
		}
	}
	var onlyMine []string // in this binary's set, not in the manifest's
	if recorded {
		had := map[string]bool{}
		for _, p := range theirs {
			had[p] = true
		}
		for _, p := range mine {
			if !had[p] {
				onlyMine = append(onlyMine, p)
			}
		}
	}
	if len(onlyTheirs) == 0 && len(onlyMine) == 0 {
		return ""
	}
	by := ""
	if m.Posse != "" {
		by = " by posse " + m.Posse
	}
	set := "promoted set"
	if !recorded {
		// Derived from the file keys, so say so: the manifest's writer may
		// have walked more than this, and an operator comparing the two
		// lists must not read a subset as the whole declaration.
		set = "at least the promoted set"
	}
	// Which way the drift runs decides what to tell the operator, and the
	// two are not the same finding.
	//
	// `onlyTheirs` — the manifest names a root this binary does not walk —
	// can only mean an OLDER posse is reading a NEWER manifest, and the only
	// ordinary way that happens is a second binary earlier on PATH. That is
	// the outage, and it says so.
	//
	// `onlyMine` alone — this binary walks more than the manifest was
	// written for — is the ORDINARY UPGRADE ORDER: a release that widens the
	// promoted set, installed but not yet promoted. Calling that "a
	// different posse is on PATH" would cry wolf on every such release.
	tail := "the manifest predates this binary's promoted set — re-promote to bring it forward"
	if len(onlyTheirs) > 0 {
		tail = "a different, OLDER posse is answering here (`which -a posse` shows what PATH resolves first)"
	}
	return fmt.Sprintf("manifest written for %s [%s]%s; this binary (%s) walks [%s] — %s",
		set, strings.Join(theirs, " "), by, VersionString(), strings.Join(mine, " "), tail)
}

// OK is whether the launch may proceed unmarked.
func (v PromoteVerdict) OK() bool {
	return v.Err == nil && len(v.Changed) == 0 && len(v.Missing) == 0 && len(v.Added) == 0
}

// Line names the mismatch in one line, worst class first and at most three
// paths per class — a launch refusal has to be readable in a dispatch log,
// and "which file" is the operator's next question either way.
func (v PromoteVerdict) Line() string {
	if v.Err != nil {
		return "constitution manifest unreadable: " + v.Err.Error()
	}
	if v.OK() {
		return "constitution matches its manifest"
	}
	// The promoted-set drift leads, when there is one (ranger-base-39jnl).
	// Every path class below is downstream of it — a root this binary does
	// not walk reports as `missing` for every file under it, and one it
	// walks that the manifest never covered reports as `unpromoted` for
	// every file under it — so naming the files first is naming the
	// symptom. The classes still follow: a drifted binary can also be
	// looking at genuinely changed prose, and that is the operator's next
	// question.
	lead := ""
	if v.Drift != "" {
		lead = v.Drift + "; "
	}
	var parts []string
	for _, c := range []struct {
		label string
		paths []string
	}{
		{"changed", v.Changed},
		{"missing", v.Missing},
		{"unpromoted", v.Added},
	} {
		if len(c.paths) == 0 {
			continue
		}
		shown := c.paths
		more := ""
		if len(shown) > 3 {
			more = fmt.Sprintf(" (+%d more)", len(shown)-3)
			shown = shown[:3]
		}
		parts = append(parts, fmt.Sprintf("%s %s%s", c.label, strings.Join(shown, ", "), more))
	}
	return lead + "constitution does not match its manifest: " + strings.Join(parts, "; ")
}

// SingleTreeRefreshFile is the only refresh a single-tree home has, named as
// a file rather than as a command because there is no command (M2 deviation
// 3, 2026-09-02).
//
// THE TWO SHAPES. ADR 0015 §2 recommends keeping the constitution and the
// home apart, and every sentence posse prints about the launch verify was
// written for that shape: the mismatch is cleared by `posse promote`, which
// re-stamps the manifest from a commit. A SINGLE-TREE home is the other
// shape — one home seeded by `posse init`, edited in place, with no separate
// repo and no `constitution:` — and there promote REFUSES before it writes
// anything ("the same tree — nothing to promote", CmdPromote), so every one
// of those sentences prescribes a command that cannot run. What that shape
// has instead is removing the manifest, which turns the verify OFF; that is
// the posture, not a workaround, because a home nobody ratifies has no
// ratification step to re-run. The operator found this by following the
// sentences (a home seeded, PIDs added in place, every launch DEGRADED,
// promote refusing, and nothing anywhere naming the one thing that helps).
//
// It is a hint appended to those sentences and never a refusal of its own:
// `rm promoted.json` disarms a check, so posse names it and the operator
// types it.
const SingleTreeRefreshFile = "single-tree home (no `constitution:`)? remove " + PromoteManifestFile +
	" — the verify is off for a home you edit in place, and that is the posture for this shape, not a workaround"

// SingleTreeRefresh is SingleTreeRefreshFile when this home is that shape,
// and "" when it is not — so a caller appends it unconditionally and the
// sentence appears only where it applies.
//
// Gated on BOTH facts, not either: `seeded` says no promote has ever
// happened here (init writes that mark and promote never does), and an unset
// `constitution:` says there is no tree a promote could be aimed at. A home
// with one and not the other is a home `posse promote` can still serve, and
// telling that operator to delete their manifest would disarm a check that
// works. Naming a command — or a file — only where it applies is the rule
// LoadGuardEscape and constitutionLandRefusal already keep.
func (a *App) SingleTreeRefresh(seeded bool) string {
	if !seeded || a.CfgGet("constitution", "") != "" {
		return ""
	}
	return SingleTreeRefreshFile
}

// SingleTreeRefreshFor asks SingleTreeRefresh of the manifest a verdict was
// read against, which is the form the two launch-verify sites want. A
// manifest this binary could not READ is not called seeded — it is the
// verify's own failure mode (PromoteVerdict.Err) and posse cannot say what
// shape the home is from a file it cannot parse.
func (a *App) SingleTreeRefreshFor(v PromoteVerdict) string {
	return a.SingleTreeRefresh(v.Manifest != nil && v.Manifest.Seeded)
}

// VerifyPromoted hashes the home's promoted set and compares it with the
// manifest. `envs/` is not in the promoted set and never reaches this
// comparison (ADR 0015 §7): a corrupted or hand-edited env file must NOT
// trip a launch, because editing an env set at the home is a supported live
// path (WriteEnvSet) and a verify that fires on correct routine behaviour
// trains everyone to ignore it. The controls envs/ gets instead are
// TightenEnvPerms on every read and a seatbelt that never grants the dir.
//
// No manifest = no promotion has happened here = OK. That is what keeps a
// pre-ADR-0015 home, and a `RHQ_HOME` pointed at testdata, launching.
func (a *App) VerifyPromoted() PromoteVerdict {
	start := time.Now()
	v := PromoteVerdict{}
	m, err := ReadPromoteManifest(a.PromoteManifestPath())
	if err != nil {
		v.Err, v.Elapsed = err, time.Since(start)
		return v
	}
	if m == nil {
		v.Elapsed = time.Since(start)
		return v
	}
	v.Manifest = m
	v.Drift = setDrift(m)
	have, err := hashPromotedSet(a.Home, &v.work)
	if err != nil {
		v.Err, v.Elapsed = err, time.Since(start)
		return v
	}
	for p, want := range m.Files {
		got, ok := have[p]
		switch {
		case !ok:
			v.Missing = append(v.Missing, p)
		case got != want || want == notRegular:
			v.Changed = append(v.Changed, p)
		}
	}
	for p := range have {
		if _, ok := m.Files[p]; !ok {
			v.Added = append(v.Added, p)
		}
	}
	sort.Strings(v.Changed)
	sort.Strings(v.Missing)
	sort.Strings(v.Added)
	v.Elapsed = time.Since(start)
	return v
}

// ConstitutionGovRows is G20: the governance rendering of the launch verify
// above (ADR 0029's bar for a new row — predicate, owner, scope, class —
// answered here, bead ranger-base-pnclw).
//
// PREDICATE: `VerifyPromoted().OK()` is false. OWNER: this home's promoted
// set, its `promoted.json`, and this binary's `PromotedPaths` — the same
// three the launch verify reads, read the same way. SCOPE: this home,
// which is the whole of what the verify is about. CLASS: URGENT.
//
// URGENT, and it is the rare row that earns the class on 0029's own
// definition rather than by argument: while this stands, EVERY dispatched
// launch is refused before a session is created, before the bead is claimed
// and before any prompt is sent (herdrback.go's §3 arm, which returns a
// `constitutionRefusal`), and the pass that meets one stops rather than
// printing the same refusal once per seat (dispatch.go `unratifiedHome`).
// That is the shop stopped, by a fact one operator command clears.
//
// WHY IT EXISTS (OBSERVED 2026-12-27, ranger-base-pnclw): a hand edit to
// `config.yaml` at ~00:00Z left the home unpromoted, every dispatch pass
// after it logged `0 dispatched` with the refusal beside it, and the pulse's
// 01:16Z and 01:48Z heartbeats listed cage-realize, coordinator and parked
// rows — nothing else. The coordinator found it ~90 minutes later by reading
// `dispatch-watch.log` while launching a crew seat by hand. That is G12-G15's
// defect exactly, in ADR 0029's own words: a fact another surface already
// printed, in a view nobody was reading, while the all-clear stood the same
// minute. The surface this one was printed on is the watch preamble's anchor
// line (anchorstate.go) — which names which of the three anchor states the
// home is in and, by its own charter, "no launch behavior": it says a
// manifest is THERE, never that the home still matches it.
//
// NO ARMING GATE, unlike G7's `arm-broken`. A dispatched launch is refused
// whoever asks for it — the watch loop, the cockpit's `d`, a hand-typed
// dispatch — so the stop does not wait on a loop being armed; what arming
// changes is only how soon somebody would have noticed. A gate here would
// also retire the row at the exact moment an operator disarms the loop to
// work out why nothing is launching.
//
// ONE KEY, no home in it, and both halves are deliberate. One key for every
// cause the verdict can carry — changed, missing, unpromoted, a promoted-set
// drift, a manifest this binary cannot parse at all — because the fact and
// the remedy are one (`posse promote`), which is the `pulse-unarmed`
// carry-over's rule rather than G7's key-per-cause; the detail names which,
// and 0029 forbids keying on the detail. No home, on G8's precedent: one
// instance has one home, so a path in the key would discriminate nothing
// a set can hold two of, and would open a fresh pulse episode for a home
// that was merely renamed.
//
// THE COST, because the pulse ticks this: one `promoted.json` read and one
// hash of the promoted set — 121 files / 1.2 MB in the fixture twice the
// live constitution's size, median 11-12ms of 20 iterations on a box at
// loadavg 48-70 (MEASURED 2026-10-02, ranger-base-wcy4s,
// docs/notes.d/ranger-base-wcy4s.md). That is the same walk every launch
// already pays, at pulse cadence instead of per launch, and the same order
// as the `unpushed:` carry-over's one `git` per configured repo.
func (a *App) ConstitutionGovRows() []GovCondition {
	v := a.VerifyPromoted()
	if v.OK() {
		return nil
	}
	// The refusal's own sentence, so one grep finds the dispatch log and
	// this row: `Line()` is what `dispatch-watch.log` carried for 90
	// minutes, and the clause after it is herdrback.go's, minus the ADR
	// citation a dispatch log has room for and a one-line row does not.
	detail := v.Line() + " — every dispatched launch is refused; the operator clears it with `posse promote`"
	if fix := a.SingleTreeRefreshFor(v); fix != "" {
		// Only on a home `posse promote` cannot serve, where the sentence
		// above prescribes the one command that cannot help (promote.go's
		// SingleTreeRefresh, ranger-base-qnn6j).
		detail += " · " + fix
	}
	return []GovCondition{{ID: "G20", Class: GovUrgent, Key: "constitution-unratified", Detail: detail}}
}

// ─── promotion ───────────────────────────────────────────────────────────────

// PromoteOpts is what `posse promote` was asked for.
type PromoteOpts struct {
	// Source is the constitution directory — the one holding agents/,
	// config.yaml, recipes/, runtimes/ and skills/. "" resolves it, in order: the
	// manifest's own record of where the last promote came from, then
	// config `constitution:`. There is no cwd default: promoting the wrong
	// tree writes the fleet's prose.
	Source string
	// DryRun prints the diff and everything that would change, and writes
	// nothing — the ratification read, separated from the act.
	DryRun bool
}

// CmdPromote copies the constitution into the home and records what it
// copied. Operator-run: it refuses under the persona env marker.
func (a *App) CmdPromote(w io.Writer, o PromoteOpts) error {
	if p := os.Getenv(EnvPersona); p != "" {
		return Die("posse promote is the operator's (ADR 0015 §3): refusing under %s=%s", EnvPersona, p)
	}
	// A manifest posse cannot read must not block the one command that
	// replaces it — promote IS the fix for a broken manifest, and the launch
	// verify is already refusing dispatch by the time anyone runs this. Say
	// so and carry on with no baseline; only the ratification diff is poorer.
	prev, err := ReadPromoteManifest(a.PromoteManifestPath())
	if err != nil {
		fmt.Fprintf(w, "note: %v — promoting without a baseline to diff against\n", err)
		prev = nil
	}
	src, err := a.resolvePromoteSource(o.Source, prev)
	if err != nil {
		return err
	}
	if st, err := os.Stat(src); err != nil || !st.IsDir() {
		return Die("constitution not found: %s", AbbrevHome(src))
	}
	// The home may not BE the constitution. Before the cutover
	// `~/.config/rhq` is a symlink onto the instance repo — promoting there
	// would copy a tree onto itself and then "remove what the source no
	// longer has" from the source. Refuse both directions.
	if st, err := os.Lstat(a.Home); err == nil && st.Mode()&os.ModeSymlink != 0 {
		return Die("%s is a symlink; the promoted home must be a real directory (ADR 0015 §2) — remove the link first", AbbrevHome(a.Home))
	}
	// underSameDir and not underDir: this question is only ever about the
	// DIRECTORY — "is the home I am about to write the constitution I am
	// promoting from?" — never about a spelling some other program will
	// match, which is the case ADR 0082 D4's closing paragraph assigns to
	// identity. The two sides are independent: `src` comes from
	// `resolvePromoteSource` (the flag, or the manifest's recorded source),
	// `a.Home` is `RHQ_HOME` carried verbatim through `newApp`/`NewAppAt`,
	// and nothing canonicalises either. On a case-insensitive volume one
	// directory therefore has two spellings here, and the string answer
	// FAILS OPEN on a false — "not inside" means this guard declines and
	// the promote proceeds (ranger-base-v603x, escaped from
	// ranger-base-oczuq; the same shape as init.go's operator fence,
	// ranger-base-2emry). Both directions, because either nesting is the
	// hazard.
	if underSameDir(a.Home, src) || underSameDir(src, a.Home) {
		return Die("%s and the home %s are the same tree — nothing to promote", AbbrevHome(src), AbbrevHome(a.Home))
	}

	repo, sha, err := promoteRef(src)
	if err != nil {
		return err
	}
	if err := promoteCleanGate(w, repo, src); err != nil {
		return err
	}

	// The diff comes first, because it is the thing being ratified: what
	// this promote puts in force that the last one did not.
	printPromoteDiff(w, repo, src, prev, sha)
	// …and whether the binary about to write `posse:` into the manifest
	// carries the source it is promoting from (ranger-base-vso72). This
	// command RECORDED the renderer from the start — m.stampWriter() below —
	// and nothing ever read it against the sha beside it: on 2026-09-28 a
	// binary 40 commits behind the sha it had that moment promoted, one of
	// them a seatbelt.go change, printed nothing. Here rather than in the
	// epilogue so the DRY RUN — the ratification read, the moment an operator
	// can still act — carries it too. `src` leads the candidate list so a
	// constitution that is itself a posse checkout is counted against the
	// tree being promoted rather than against whichever repo `beads:` names
	// first. A reading, not a gate: installing over a binary that is
	// dispatching a live fleet is the operator's (guardrail 3).
	a.ReportWallRenderer(w, "promote", src)

	set, files, err := promotedAtCommit(repo, src, sha)
	if err != nil {
		return err
	}
	if bad := notRegularIn(files); len(bad) > 0 {
		return Die("not a regular file, so it cannot be promoted: %s", strings.Join(bad, ", "))
	}

	if o.DryRun {
		fmt.Fprintf(w, "dry run: %d files from %s @ %s would be promoted into %s\n",
			len(files), AbbrevHome(src), short(sha), AbbrevHome(a.Home))
		for _, p := range promoteRemovals(a.Home, files) {
			fmt.Fprintf(w, "  would remove %s (not in the constitution)\n", p)
		}
		return nil
	}

	if err := os.MkdirAll(a.Home, 0o755); err != nil {
		return err
	}
	if err := a.copyPromotedSet(w, set, files); err != nil {
		return err
	}
	m := &PromoteManifest{
		Version:    promoteManifestVersion,
		PromotedAt: time.Now().UTC().Format(time.RFC3339),
		Source:     src,
		Repo:       repo,
		SHA:        sha,
		Files:      files,
	}
	m.stampWriter()
	if err := m.write(a.PromoteManifestPath()); err != nil {
		return err
	}
	fmt.Fprintf(w, "promoted %s @ %s → %s (%d files, manifest %s)\n",
		AbbrevHome(src), short(sha), AbbrevHome(a.Home), len(files), PromoteManifestFile)
	// ADR 0015 §7's tripwire, and the reason it is here rather than in the
	// runbook: the failure it catches is an instance coming up on the far
	// side of the cutover window with no env sets and no error at all.
	warnDanglingDefaultEnv(w, a)
	// The second tripwire, and here for the same reason as the first: this
	// is the operator's regular touch point, and the thing it catches is
	// invisible from anywhere a session runs. The L3 walls are copies of a
	// render compiled into the binary, and only a session create or a typed
	// `posse gates install-hooks` refreshes one — so the repo that holds the
	// constitution, which holds no session, is the repo whose wall goes
	// stale first and is noticed last (ranger-base-ixv4: it waved a
	// promoted-class commit through hours after the constitution arm
	// shipped). Read-only: it names what to re-render and re-renders
	// nothing.
	a.ReportHookWall(w, "promote")
	return nil
}

// resolvePromoteSource settles which tree is the constitution. There is no
// "current directory" rung on purpose — a promote that guesses is a promote
// that puts some checkout's agents/ in front of the whole fleet.
func (a *App) resolvePromoteSource(arg string, prev *PromoteManifest) (string, error) {
	if arg != "" {
		return absResolve(ExpandTilde(arg)), nil
	}
	if prev != nil && prev.Source != "" {
		return absResolve(prev.Source), nil
	}
	if v := a.CfgGet("constitution", ""); v != "" {
		return absResolve(ExpandTilde(v)), nil
	}
	return "", Die("no constitution named: pass the directory (posse promote <dir>) or set `constitution:` in %s\n"+
		"  it is the directory holding %s", AbbrevHome(a.ConfigPath), strings.Join(PromotedPaths, ", "))
}

// promoteRef is the source's git root and the commit being promoted.
func promoteRef(src string) (repo, sha string, err error) {
	repo, err = git(src, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", "", Die("%s is not in a git repo, so there is no commit to promote from (ADR 0015 §3)", AbbrevHome(src))
	}
	sha, err = git(src, "rev-parse", "HEAD")
	if err != nil {
		return "", "", err
	}
	return repo, sha, nil
}

// promoteCleanGate is §3's precondition — uncommitted prose can never be in
// force — narrowed to the paths that ARE the prose.
//
// DIVERGED from ADR 0015 §3's literal wording ("the constitution repo's
// working tree is clean"), and the divergence is the ADR's own two
// carve-outs biting: the repo also holds `.beads` (§4 moves it out, and bd
// rewrites issues.jsonl continuously until then) and `personas/` (§5,
// persona memory, written at every session end and deliberately NOT
// promoted). Both were dirty in the live constitution repo the hour this
// was built, and neither is prose this promote puts in force. A whole-tree
// gate would therefore be unsatisfiable in practice — a gate nobody can
// pass is a gate that gets bypassed. So: a hard refusal on a dirty PROMOTED
// path, which is exactly the attributability the ADR asked for, and a loud
// warning naming anything else dirty, so the operator still sees the tree
// they are promoting out of. ranger-base-o943 files the amendment.
func promoteCleanGate(w io.Writer, repo, src string) error {
	specs, err := promotePathspecs(repo, src)
	if err != nil {
		return err
	}
	// specs is now always len(PromotedPaths) — ranger-base-70ry dropped the
	// os.Stat that used to make it empty when the working tree held none of
	// them. The "is there anything to promote?" refusal moved to
	// promotedAtCommit, which asks the commit instead of the working tree
	// and already carries the true version of it.
	//
	// --ignored=matching so a promoted path that git is forbidden to carry
	// (the shape ranger-base-h56a found in envs/) is a refusal here rather
	// than a manifest entry with no commit behind it.
	out, err := git(repo, append([]string{"status", "--porcelain", "--ignored=matching", "--"}, specs...)...)
	if err != nil {
		return err
	}
	if dirty := strings.TrimSpace(out); dirty != "" {
		return Die("the constitution's working tree is dirty, so there is nothing attributable to promote (ADR 0015 §3):\n%s\n"+
			"  commit it in %s, then promote", indentLines(dirty, "  "), AbbrevHome(repo))
	}
	// `git status` cannot report a path git has been told to stop watching
	// (`update-index --skip-worktree` / `--assume-unchanged`), so neither can
	// the gate above. Since ranger-base-znma promote reads the commit, so
	// such a path is no longer a way to put unratified prose in force — but
	// a local edit there is silently NOT what goes into force, and an
	// operator who ran `--assume-unchanged` on `config.yaml` months ago
	// deserves to be told that in one line rather than to wonder.
	if hidden := unwatchedPaths(repo, specs); len(hidden) > 0 {
		fmt.Fprintf(w, "note: git is not watching %s (update-index --skip-worktree/--assume-unchanged)\n"+
			"  promote puts the COMMIT's bytes in force, so any local edit there is not promoted\n",
			strings.Join(hidden, ", "))
	}
	// Everything else in the repo: reported, never a refusal.
	rest, err := git(repo, "status", "--porcelain")
	if err == nil {
		if s := strings.TrimSpace(rest); s != "" {
			fmt.Fprintf(w, "note: %s has uncommitted changes outside the promoted set (not promoted, not blocking):\n%s\n",
				AbbrevHome(repo), indentLines(s, "  "))
		}
	}
	return nil
}

// unwatchedPaths names the promoted paths whose index entry carries the
// skip-worktree ('S') or assume-unchanged (a lowercase tag) bit — the two
// ways `git status` is told to stop answering for a file. A read, never a
// gate: enumerating the ways git can be told to look away is exactly the
// game promotedAtCommit stops playing.
func unwatchedPaths(repo string, specs []string) []string {
	out, err := git(repo, append([]string{"ls-files", "-v", "--"}, specs...)...)
	if err != nil {
		return nil
	}
	var hidden []string
	for _, ln := range strings.Split(out, "\n") {
		if len(ln) < 3 || ln[1] != ' ' {
			continue
		}
		if tag := ln[0]; tag == 'S' || (tag >= 'a' && tag <= 'z') {
			hidden = append(hidden, strings.TrimSpace(ln[2:]))
		}
	}
	sort.Strings(hidden)
	return hidden
}

// promotePathspecs is the promoted set as pathspecs relative to the repo
// root — what git status, git diff and git ls-tree are scoped to.
//
// It used to `os.Stat` each of PromotedPaths under `src` and drop the ones
// the WORKING TREE did not have. That is ranger-base-70ry: a working tree
// narrowed by `git sparse-checkout` (or a path merely `rm -rf`'d) reports a
// path absent that the commit still carries, so every downstream consumer
// — the clean gate, unwatchedPaths, promotedAtCommit, the diff — was scoped
// to a subset of the promoted set and never knew the rest existed. All four
// consumers tolerate a pathspec that matches nothing (measured: `git
// status`, `git ls-files -v`, `git ls-tree` and `git diff` all exit 0 and
// simply omit it), so there is no working-tree read left to do here at all
// — the commit is the only thing that gets to decide the set.
func promotePathspecs(repo, src string) ([]string, error) {
	rel, err := filepath.Rel(absResolve(repo), absResolve(src))
	if err != nil {
		return nil, err
	}
	specs := make([]string, 0, len(PromotedPaths))
	for _, p := range PromotedPaths {
		specs = append(specs, path.Join(filepath.ToSlash(rel), p))
	}
	return specs, nil
}

// ─── the promoted set, read out of the commit ────────────────────────────────

// promotedFile is one file of the promoted set AS THE COMMIT CARRIES IT:
// the blob's bytes, the mode git records, and the sha256 the manifest will
// name. Nothing here was read from the working tree.
type promotedFile struct {
	Rel  string      // slash path relative to the constitution dir
	Mode os.FileMode // 0644 or 0755 — the only two a git blob can mean
	Body []byte      // the blob's bytes, no filters applied
	Sum  string      // sha256 of Body, or notRegular
	oid  string      // the blob it came from, for the batch read
}

// promotedAtCommit is ADR 0015 §3's invariant made structural rather than
// gated: "the promoted bytes equal the bytes at the recorded SHA."
//
// It used to be HashPromotedSet(src) — a walk of the constitution's WORKING
// TREE, trusted because `git status` had just called that tree clean. It is
// not the same claim. `git update-index --skip-worktree` (and
// `--assume-unchanged`) tell git to stop reporting a file's working-tree
// state, and neither the clean gate nor the launch verify can then see the
// difference: promote writes the edited bytes into force and the manifest
// records a SHA whose blob disagrees, while the ratification diff prints
// "re-promoting the same commit". That is ranger-base-znma, and it is why
// this reads the object store instead. There is no flag that makes
// `cat-file` return an edit nobody committed.
//
// The gate stays where it was, for the thing it can still answer honestly:
// an uncommitted edit git DOES report is a refusal naming the path, because
// silently promoting the old bytes under the operator's nose is its own
// kind of lie.
func promotedAtCommit(repo, src, sha string) ([]promotedFile, map[string]string, error) {
	specs, err := promotePathspecs(repo, src)
	if err != nil {
		return nil, nil, err
	}
	prefix, err := promoteRelPrefix(repo, src)
	if err != nil {
		return nil, nil, err
	}
	out, err := gitRaw(repo, append([]string{"ls-tree", "-r", "-z", "--full-tree", sha, "--"}, specs...)...)
	if err != nil {
		return nil, nil, err
	}
	var set []promotedFile
	var oids []string
	for _, ent := range strings.Split(string(out), "\x00") {
		if ent == "" {
			continue
		}
		f, oid, err := parseLsTreeEntry(ent, prefix)
		if err != nil {
			return nil, nil, err
		}
		set = append(set, f)
		if oid != "" {
			oids = append(oids, oid)
		}
	}
	if len(set) == 0 {
		return nil, nil, Die("%s carries none of %s at %s — there is nothing to promote",
			AbbrevHome(repo), strings.Join(PromotedPaths, ", "), short(sha))
	}
	bodies, err := gitCatBlobs(repo, oids)
	if err != nil {
		return nil, nil, err
	}
	files := make(map[string]string, len(set))
	for i := range set {
		f := &set[i]
		if f.Sum == notRegular {
			files[f.Rel] = notRegular
			continue
		}
		b, ok := bodies[f.oid]
		if !ok {
			return nil, nil, Die("%s: %s is in %s but its blob could not be read", f.Rel, short(f.oid), short(sha))
		}
		sum := sha256.Sum256(b)
		f.Body, f.Sum = b, hex.EncodeToString(sum[:])
		files[f.Rel] = f.Sum
	}
	sort.Slice(set, func(i, j int) bool { return set[i].Rel < set[j].Rel })
	return set, files, nil
}

// parseLsTreeEntry reads one `ls-tree -r -z` record — `<mode> SP <type> SP
// <oid> TAB <path>` — into the promoted file it describes. A path git does
// not carry as a plain blob (a symlink at 120000, a submodule at 160000)
// comes back as notRegular, the same sentinel the working-tree walk uses,
// so the one refusal in CmdPromote covers both readings.
func parseLsTreeEntry(ent, prefix string) (promotedFile, string, error) {
	head, name, ok := strings.Cut(ent, "\t")
	if !ok {
		return promotedFile{}, "", Die("git ls-tree said something posse cannot read: %q", ent)
	}
	fields := strings.Fields(head)
	if len(fields) != 3 {
		return promotedFile{}, "", Die("git ls-tree said something posse cannot read: %q", ent)
	}
	rel := name
	if prefix != "" {
		if !strings.HasPrefix(name, prefix) {
			return promotedFile{}, "", Die("git ls-tree returned %q, which is outside the constitution at %q", name, prefix)
		}
		rel = strings.TrimPrefix(name, prefix)
	}
	f := promotedFile{Rel: rel}
	switch fields[0] {
	case "100644":
		f.Mode = 0o644
	case "100755":
		f.Mode = 0o755
	default:
		f.Sum = notRegular
		return f, "", nil
	}
	f.oid = fields[2]
	return f, f.oid, nil
}

// promoteRelPrefix is the constitution dir as git spells it inside the repo
// — "" when the constitution IS the repo root, "posse/" when it is a
// subdirectory. ls-tree answers in full repo-relative names; the manifest
// keys on paths relative to the constitution, the same as the home's.
func promoteRelPrefix(repo, src string) (string, error) {
	rel, err := filepath.Rel(absResolve(repo), absResolve(src))
	if err != nil {
		return "", err
	}
	rel = filepath.ToSlash(rel)
	if rel == "." {
		return "", nil
	}
	return rel + "/", nil
}

// gitCatBlobs reads blob bodies straight out of the object store, in one
// `cat-file --batch` process rather than one per file. `--batch` applies no
// smudge, no eol conversion and no `export-subst` — which `git archive`
// would, and which is why this is not that: the bytes written into the home
// have to be the blob's bytes, or the manifest's sha256 attests to nothing.
//
// The stream is `<oid> SP <type> SP <size> LF <body> LF` per request, in
// request order.
func gitCatBlobs(repo string, oids []string) (map[string][]byte, error) {
	bodies := map[string][]byte{}
	if len(oids) == 0 {
		return bodies, nil
	}
	want := make([]string, 0, len(oids))
	seen := map[string]bool{}
	for _, o := range oids {
		if !seen[o] {
			seen[o], want = true, append(want, o)
		}
	}
	cmd := protocolCmd(exec.Command("git", "-C", repo, "cat-file", "--batch"))
	cmd.Stdin = strings.NewReader(strings.Join(want, "\n") + "\n")
	var errb strings.Builder
	cmd.Stderr = &errb
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(errb.String())
		if msg == "" {
			msg = err.Error()
		}
		return nil, Die("git cat-file --batch: %s", msg)
	}
	br := bufio.NewReader(bytes.NewReader(out))
	for _, oid := range want {
		hdr, err := br.ReadString('\n')
		if err != nil {
			return nil, Die("git cat-file --batch ended before %s", short(oid))
		}
		fields := strings.Fields(hdr)
		if len(fields) != 3 || fields[1] != "blob" {
			return nil, Die("git cat-file --batch says %s is %s", short(oid), strings.TrimSpace(hdr))
		}
		n, err := strconv.Atoi(fields[2])
		if err != nil {
			return nil, Die("git cat-file --batch gave %s no readable size: %q", short(oid), hdr)
		}
		body := make([]byte, n)
		if _, err := io.ReadFull(br, body); err != nil {
			return nil, Die("git cat-file --batch truncated %s: %v", short(oid), err)
		}
		if _, err := br.ReadByte(); err != nil {
			return nil, Die("git cat-file --batch truncated %s: %v", short(oid), err)
		}
		bodies[oid] = body
	}
	return bodies, nil
}

// gitRaw is `git` without the trimming — ls-tree's -z records end in NUL and
// a promoted path is allowed to be spelled with whitespace.
//
// Bounded through the same runner as git() (githang.go), and it has to be:
// dirtyPaths is a gitRaw caller and dirtyPaths is on MergeSessionWork's
// path, which runs under the launcher lock. A second git runner with no
// clock would have left that lock exactly as unbounded as the first one did
// (ranger-base-zfza8).
func gitRaw(dir string, args ...string) ([]byte, error) {
	return gitRawAs(dir, nil, args...)
}

// gitRawAs is gitRaw with variables posse supplies put over the child's
// environment (gitCaptureAs) — the credential gate's isolated read, which
// must not take the launcher's ambient git config (ranger-base-kwzh4).
func gitRawAs(dir string, supply []EnvVar, args ...string) ([]byte, error) {
	out, errb, err := gitCaptureAs(gitDeadline(args), dir, args, supply)
	if err != nil {
		if IsGitHang(err) {
			return nil, err
		}
		msg := errb
		if msg == "" {
			msg = err.Error()
		}
		return nil, Die("git %s: %s", strings.Join(args, " "), msg)
	}
	return out, nil
}

// printPromoteDiff is the ratification surface: what the constitution's
// promoted paths did between the commit in force and the one being put in
// force. A first promote has no previous commit and says so.
func printPromoteDiff(w io.Writer, repo, src string, prev *PromoteManifest, sha string) {
	specs, err := promotePathspecs(repo, src)
	if err != nil || len(specs) == 0 {
		return
	}
	if prev == nil || prev.SHA == "" {
		what := "no previous promote is recorded"
		if prev != nil && prev.Seeded {
			what = "the home was seeded by `posse init`, not promoted from a commit"
		}
		fmt.Fprintf(w, "diff: %s — promoting %s whole\n", what, short(sha))
		return
	}
	if prev.SHA == sha {
		fmt.Fprintf(w, "diff: already at %s — re-promoting the same commit\n", short(sha))
		return
	}
	// memoryDiff and not a bare `git diff`: this is the operator's only
	// preview of what a constitution promote is about to put in force, and
	// every setting that changes what a diff looks like is an input to that
	// reading. GIT_EXTERNAL_DIFF is the one that bit — posse's own inlet pin
	// exported it EMPTY, which git treats as an external diff command of "",
	// so this diff died and printed the ratify-by-hand line instead of the
	// change, in every pinned seat, every time (ranger-base-xw51s). That row
	// is gone from the pin now (ranger-base-5sph1, applied on
	// ranger-base-888fv), which does not soften this list: the name is an
	// open inlet again, and diff.external and a `diff=<driver>` attribute
	// reach the same output with no environment at all. One list
	// with memoryland's scan rather than a second copy of it, so the two
	// readers cannot drift apart about what a diff is.
	args := append(memoryDiff(prev.SHA+".."+sha, "--"), specs...)
	out, err := git(repo, args...)
	if err != nil {
		fmt.Fprintf(w, "diff: %s..%s could not be read (%v) — ratify by hand before trusting this promote\n", short(prev.SHA), short(sha), err)
		return
	}
	fmt.Fprintf(w, "diff %s..%s -- %s\n", short(prev.SHA), short(sha), strings.Join(specs, " "))
	if strings.TrimSpace(out) == "" {
		fmt.Fprintf(w, "  (no change to the promoted set)\n")
		return
	}
	fmt.Fprintln(w, out)
}

// copyPromotedSet writes the promoted set into the home and removes what the
// constitution no longer has. What it writes is what `promotedAtCommit`
// read out of the object store — never the working tree, so there is no
// path here that could pick up a byte the recorded SHA does not carry
// (ranger-base-znma). The removal is bounded to PromotedPaths — it can no
// more reach `envs/` than the copy can — and every removal is printed,
// because a file leaving the fleet's prose is as much a change as one
// arriving.
func (a *App) copyPromotedSet(w io.Writer, set []promotedFile, files map[string]string) error {
	for _, f := range set {
		to := filepath.Join(a.Home, filepath.FromSlash(f.Rel))
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			return err
		}
		if f.Mode&0o111 != 0 {
			if err := WriteExecutable(to, f.Body, f.Mode); err != nil {
				return err
			}
		} else if err := os.WriteFile(to, f.Body, f.Mode); err != nil {
			return err
		}
		// WriteFile's mode applies only when it CREATES the file, so a
		// second promote over an existing home would keep whatever mode
		// that file already had. The promoted copy is the constitution's,
		// modes included.
		if err := os.Chmod(to, f.Mode); err != nil {
			return err
		}
	}
	for _, rel := range promoteRemovals(a.Home, files) {
		if err := os.Remove(filepath.Join(a.Home, filepath.FromSlash(rel))); err != nil {
			return err
		}
		fmt.Fprintf(w, "  removed %s (not in the constitution)\n", rel)
	}
	return nil
}

// promoteRemovals is what the home holds inside the promoted set that the
// constitution being promoted does not, sorted.
func promoteRemovals(home string, files map[string]string) []string {
	have, err := HashPromotedSet(home)
	if err != nil {
		return nil
	}
	var out []string
	for p := range have {
		if _, ok := files[p]; !ok {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

func notRegularIn(files map[string]string) []string {
	var out []string
	for p, h := range files {
		if h == notRegular {
			out = append(out, p)
		}
	}
	sort.Strings(out)
	return out
}

// warnDanglingDefaultEnv is ADR 0015 §7's tripwire. The promoted config.yaml
// may name a `default_env:` that the home has no env set for — which is
// exactly the state the cutover window passes through between the first
// promote and the hand-carry of the env files, and exactly the state that
// otherwise comes up silently. NAMES ONLY: an env set's values never reach
// any output posse writes.
func warnDanglingDefaultEnv(w io.Writer, a *App) {
	name := a.CfgGet("default_env", "")
	if name == "" {
		return
	}
	if _, err := a.envFilePath(name); err == nil {
		return
	}
	fmt.Fprintf(w, "warning: config default_env: names %q and %s has no such env set\n"+
		"  promote never carries env values (ADR 0015 §7 — they are gitignored secrets)\n"+
		"  during the cutover window this is expected here; the instance tree's\n"+
		"  docs/runbooks/home-cutover.md step 3 clears it\n",
		name, AbbrevHome(a.EnvsDir))
}

// SeedPromoteManifest gives a freshly seeded home a manifest of its own, so
// the launch verify has something true to check on a box that has never
// promoted anything — without it, a `posse init` install would either have
// to skip the verify forever or fail it on first launch. It hashes what is
// actually on disk (init copies only what is missing, so the seed's contents
// and the home's need not be the same — this is the anchor/provenance split
// on PromoteManifest.Seeded), never overwrites an existing manifest, and
// marks the result seeded: a real manifest with no commit behind it, which is
// the honest description of a fresh install.
//
// WHICH home is freshly seeded is the CALLER'S question, not this function's:
// by the time init has copied anything, the home it found is unrecoverable
// from disk. initFrom decides it (an empty promoted set and no manifest) and
// only calls this then — stamping a home that already had a constitution arms
// ADR 0015 §3 over prose nobody ratified, and the refusal lands on the
// unattended fleet at the operator's next config edit (ranger-base-h7cd).
func (a *App) SeedPromoteManifest() error {
	if m, err := ReadPromoteManifest(a.PromoteManifestPath()); err != nil || m != nil {
		return err
	}
	files, err := HashPromotedSet(a.Home)
	if err != nil {
		return err
	}
	m := &PromoteManifest{
		Version:    promoteManifestVersion,
		PromotedAt: time.Now().UTC().Format(time.RFC3339),
		Seeded:     true,
		Files:      files,
	}
	m.stampWriter()
	return m.write(a.PromoteManifestPath())
}

func short(sha string) string {
	if len(sha) > 12 {
		return sha[:12]
	}
	return sha
}

func indentLines(s, pad string) string {
	lines := strings.Split(s, "\n")
	for i, ln := range lines {
		lines[i] = pad + ln
	}
	return strings.Join(lines, "\n")
}
