package posse

import (
	"os"
	"path/filepath"
	"strings"
)

// claude's config directory is two things in one directory, and the wall has
// to tell them apart (ranger-base-6akzw, finding ranger-base-y438o).
//
// It is the runtime's STATE — the CLI writes `.claude.json`, history,
// projects/, sessions/, shell snapshots and caches there on every turn, and
// ADR 0080 D19 grants the whole directory at the bwrap mechanism because a
// directory grant is the only one that survives the atomic replace those
// writers make (probe B8).
//
// It is also EXECUTABLE CONFIG for every other claude on the box that shares
// the directory — uncaged seats, and the operator's own claude. Hooks in
// settings.json are commands; skills, agents, commands, output styles and
// CLAUDE.md are instructions; plugins/ holds marketplace clones and plugin
// code. A seat that can write those can plant something that runs, or is
// obeyed, outside its own wall, and keeps running after the seat is gone.
//
// So the members below are carved READ-ONLY over the grant, the way the git
// config chain is carved over a worktree grant (sessionGitConfigFiles).
// MEASURED 2026-11-11 on the D1 host, claude through mise's wrapper: with
// settings.json, skills/, plugins/ and `.local/share` all bound read-only, a
// `claude -p` turn exits 0 with its answer, and its debug log records no
// refused write. That is one print-mode turn, not every code path: the
// interactive marketplace refresh writes plugins/known_marketplaces.json and
// is expected to fail quietly here — which is the point, since that file
// names where plugin code is fetched from. ranger-base-y438o's re-verify
// from a live seat is the full-lifecycle reading.
//
// The names are the ones the CLI was MEASURED reading at user scope (its
// debug log stats settings.json, agents/, commands/, output-styles/ and
// skills/, and loads plugins/), plus the documented ones it reads when
// present (CLAUDE.md, rules/, hooks/) and settings.local.json, which costs
// nothing to cover and closes the next release that starts reading it.
//
// NOT HERE, AND STATED: `.claude.json` itself. It also carries commands —
// user-scope MCP servers — and it cannot be read-only, because it is the file
// the CLI rewrites every turn. Closing that needs a per-seat config directory,
// which is a design and not a carve: ranger-base-nv3el.
//
// The second half of the list is ranger-base-d0rnr's, and its census is
// claude's OWN: the 2.1.322 binary's sandbox write-deny names these members
// of the config dir beside the ones above, and its file tools refuse them.
// MEASURED 2026-11-11 on the D1 host, claude 2.1.322 under bwrap, a scratch
// CLAUDE_CONFIG_DIR, one unbilled `-p` turn against a local fake endpoint
// that logged every request body:
//
//   - workflows/: a script planted there is IN THE REQUEST, listed as an
//     invocable skill beside a planted command — a saved Workflow, a JS
//     script that spawns agents when it is named.
//   - routines/: claude lists it with commands/, skills/ and workflows/
//     among the config dirs its own permission rules guard. A planted .md
//     did not reach a `-p` request; its reader is UNMEASURED.
//   - daemon.json, daemon/: read from the binary's text, not exercised —
//     "the service that runs background sessions starts the workers listed
//     there without asking anyone", and "a file there can start a
//     background session without asking anyone". daemon.json also holds the
//     daemon's cron tasks (prompts and permission modes).
//   - scheduled_tasks.json, launch.json: claude reads both at
//     `<project>/.claude/`, so in the default config dir they are the HOME
//     project's: durable cron prompts a later session in `~` fires, and the
//     Preview launch config's commands. `{}` loads as no tasks (no `tasks`
//     array).
//   - With all six bound read-only (the dirs empty, the files `{}`), the
//     turn exits 0, its Bash call runs, the debug log names no refused
//     write, and the files are byte-identical afterwards. No member exists
//     in this box's live config dir, so no seat on it has written one.
//
// Residual: ranger-base-h5vij. Its caches are claudeManagedCache's.
//
// The third part of the list is ranger-base-ka66w's. These are the rest of
// claude 2.1.322's own sandbox write-deny over the config dir, read from
// the binary at the block that write-denies `jobs`, `seed-admin`,
// `cowork_plugins` and `loop.md`, and at its `Qgo` list (todos, statsig,
// logs, access-audit). What a later claude does with each one (read from
// the binary's text, NOT exercised):
//
//   - cowork_plugins/ is the alternate plugin root (CLAUDE_CODE_USE_COWORK_PLUGINS).
//     seed-admin/ is the plugin-seed admin dir. claude makes it itself, 0700, when
//     it sandboxes. Both hold code a later claude loads.
//   - agent-memory/ is user-scope subagent memory, read into a later
//     subagent's prompt. agent-memory-local/ is the local-scope one at
//     `<cwd>/.claude/`, so in the default config dir it belongs to the
//     HOME project, for the reason scheduled_tasks.json does above.
//   - jobs/ is background-session state. claude groups it with daemon/ as
//     something the daemon acts on without asking.
//   - mcp-skill-archives/ holds skills. mcp-discovery-cache/, shares/,
//     state/ and the Qgo four are on claude's list. Their readers are
//     UNMEASURED, so they are carved on claude's word, as routines/ was.
//
// None of them exists in this box's live config dir after months of seats
// (MEASURED 2026-11-12), so no seat has needed to write one.
//
// local/ is ranger-base-g8fmb's, the member ka66w's read missed. claude
// 2.1.322 and 2.1.323 both push `<config>/local` onto the same deny, in the
// statement just before `jobs`. It is the legacy local-install dir:
// node_modules and the claude launcher, so code a later claude RUNS when it
// is launched from that install. It is a persistence path only on a box that
// uses the legacy installer (this one runs claude from mise), and it is
// absent from this box's live config dir (MEASURED 2026-11-12).
//
// Residual: ranger-base-uygrb.
//
// loop.md is the default /loop prompt. claude 2.1.322 reads
// `<project>/.claude/loop.md`, then `<config>/loop.md`. It trims each one
// and takes an empty one as "no loop file": the reader returns null when the
// trimmed length is 0 (read from the binary). seedBody gives a `.md` name an
// EMPTY seed and never `{}`, so the seed is no prompt. To an uncaged claude,
// the empty file is the same as the file being absent.
//
// It is seeded and not /dev/null-masked like claudeManagedCache. MEASURED
// 2026-11-12, bwrap 0.13.1: the mask reads as EACCES inside the wall, because
// bwrap binds nodev. claude's loop reader returns null on a not-found test and
// on EISDIR, and rethrows anything else (read from the binary). Whether that
// test admits EACCES is UNMEASURED, so a mask could break a seat's own /loop.
// Inside the wall the seed reads as empty.
//
// Residual: ranger-base-66k22.
var (
	claudeExecConfigDirNames = []string{
		"access-audit", "agent-memory", "agent-memory-local", "agents", "commands", "cowork_plugins",
		"daemon", "hooks", "jobs", "local", "logs", "mcp-discovery-cache", "mcp-skill-archives",
		"output-styles", "plugins", "routines", "rules", "seed-admin", "shares", "skills",
		"state", "statsig", "todos", "workflows",
	}
	claudeExecConfigFileNames = []string{"CLAUDE.md", "daemon.json", "launch.json", "loop.md", "scheduled_tasks.json", "settings.json", "settings.local.json"}
)

// claudeSweptConfigDirNames are the members of claudeExecConfigDirNames that
// something on the host keeps REMOVING while they are empty
// (ranger-base-v84cn). The launcher makes them as empty directories when they
// are absent, and the read-only bind goes over that empty dir. MEASURED
// 2026-11-14 on the D1 host: these seven, and only these seven of the config
// dir's members, were deleted together and recreated together by the next
// bwrap launch's prep (same birth time to the millisecond, alphabetical
// order). Each delete took the bind off a live bwrap seat, and wall-watch
// killed that seat. Five kills between 00:52Z and 02:25Z, under
// ranger-base-v84cn and its duplicates ranger-base-1kavg and
// ranger-base-5xwad. The list is claude 2.1.325's own: it is the
// `["mcp-skill-archives","mcp-discovery-cache","shares"]` loop plus the
// `mPo` four (todos, statsig, logs, access-audit) in its sandbox deny
// builder. claude's bwrap cleanup rmdirs a mount point it finds empty, and
// its scrub rmdirs a "planted empty dir" at a deny path (read from the
// binary). Both use rmdirSync, which an anchor file inside the dir refuses.
// Which process did the removing is NOT measured.
//
// The anchor is an empty dotfile. No reader of these seven is measured to
// ignore it; they are the caches and logs ka66w carved on claude's word
// (above). The directories that load code (skills, commands, agents, hooks,
// daemon, jobs, ...) are not on the list and get no anchor. None of them was
// removed.
var claudeSweptConfigDirNames = []string{
	"access-audit", "logs", "mcp-discovery-cache", "mcp-skill-archives", "shares", "statsig", "todos",
}

// wallAnchorName is the empty file the launcher keeps inside an Anchored
// deny directory, so the directory is never empty on the host.
const wallAnchorName = ".posse-wall-anchor"

// claudeSweptConfigDir reports whether d, one of claudeExecConfig's dirs, is
// on claudeSweptConfigDirNames.
func claudeSweptConfigDir(d string) bool {
	for _, n := range claudeSweptConfigDirNames {
		if filepath.Base(d) == n {
			return true
		}
	}
	return false
}

// claudeExecConfig names those members for the config directory a seat on
// this box would use — CLAUDE_CONFIG_DIR when it is in force, `<home>/.claude`
// otherwise, the same answer BwrapStateDirs grants — and only when the
// launching runtime's own state grant reaches that directory. That grant is
// what this carve narrows (ADR 0080 D19's, or seatbelt's `~/.claude`), and it
// is the only grant that reaches the directory on a box whose home is not
// itself under a granted path. A seat on another runtime gets no deny lines
// for a directory nothing granted it.
//
// The names, the paths and the grant they are narrowing are
// cliHomeExecMembers': this is that one list's claude rows, filtered
// (ADR 0091 D2).
func claudeExecConfig(home string, stateGrants []string) (dirs, files []string) {
	return carvedCLIHomeExecMembers(home, stateGrants, carveClaudeExecConfig)
}

// claude's config dir also holds CACHES of server-fetched policy, and one of
// them is obeyed as policy (ranger-base-l751c, census ranger-base-h5vij).
// remote-settings.json is the stored copy of the account's managed settings,
// loaded at POLICY tier for an account claude deems eligible: any API-key
// login against api.anthropic.com, team and enterprise OAuth. Policy tier
// carries env, permissions and hooks. policy-limits.json is the stored copy of
// the org's policy limits. The rest of the list is their signature, stamp and
// consent siblings, the same set claude 2.1.322's own sandbox write-denies
// (read from its binary, at the `remote-settings-helper-consent` loop and the
// `rEe`/`u4e`/`FQe`/`d_t` name helpers it applies to each cache).
//
// MEASURED 2026-11-12 on the D1 host, claude 2.1.322, bwrap 0.13.1, unbilled:
// a scratch CLAUDE_CONFIG_DIR, an API-key login with no base-URL override, run
// in a private user+net+mount namespace where api.anthropic.com resolves to a
// local TLS fake (the namespace has only lo, so nothing left the box). The
// fake fails the settings fetch, so a stored copy is the only source, and asks
// for one Bash call that prints the env it got.
//
//   - An UNSIGNED planted `{"env":{...}}` is OBEYED: its variable reaches the
//     Bash tool. The stored-copy gate is the server flag tengu_fizzy_widget,
//     and its served value is cached in `.claude.json`'s
//     cachedGrowthBookFeatures, which the seat writes every turn (it cannot
//     be carved: ranger-base-nv3el). Flag false: obeyed. Flag absent (a fresh
//     cache): obeyed. Flag true: refused. So the gate cannot protect this
//     cache against a seat, and this carve is the only control.
//   - With /dev/null bound over every member, the same planted copy is NOT
//     obeyed, the turn exits 0, and settings the server serves are still
//     applied for the run (claude holds them in memory; a `-p` run persists
//     nothing anyway).
//   - An EMPTY 0600 member reads as no stored copy ("no cached settings") to
//     an uncaged eligible claude, and that turn exits 0 too.
//
// So the members are NOT seeded. A `{}` seed would be a stored answer of
// posse's making ("no managed settings") that every claude on the box reads.
// At bwrap, /dev/null is bound over each one, present or absent
// (SeatbeltCarveOut.Mask), and an absent one gets an empty 0600 mount point
// first, because bwrap's own is 0444 and claude rewrites these caches IN
// PLACE (O_TRUNC, no rename), so a 0444 one would stop the operator's own
// claude from ever caching again. At seatbelt, the write deny needs no name.
//
// This box's own login is a Max OAuth account, which reads as ineligible, and
// none of these exists in its live config dir. The exposure is a box running
// posse on an API key or a team plan.
var claudeManagedCacheFileNames = []string{
	"policy-limits.json",
	"policy-limits.json.signature-iat.json",
	"policy-limits.json.signature.json",
	"policy-limits.json.stamp.json",
	"remote-settings-consent.json",
	"remote-settings-helper-consent",
	"remote-settings.json",
	"remote-settings.json.signature-iat.json",
	"remote-settings.json.signature.json",
	"remote-settings.json.synced-at",
}

// claudeManagedCache names those members for the config dir a seat on this box
// would use, under the same guard as claudeExecConfig: only when the
// launching runtime's state grant reaches that dir.
func claudeManagedCache(home string, stateGrants []string) (files []string) {
	if home == "" {
		return nil
	}
	cfg := ClaudeConfigDirIn(home)
	if !filepath.IsAbs(cfg) {
		return nil
	}
	cfg = absResolve(cfg)
	if !writeGranted(stateGrants, cfg) {
		return nil
	}
	for _, n := range claudeManagedCacheFileNames {
		files = append(files, filepath.Join(cfg, n))
	}
	return files
}

// codex and grok keep their command-bearing config in ONE file each, and
// unlike claude's `.claude.json` that file can be read-only (ADR 0090 D3,
// ranger-base-zmk4q). `config.toml` under the CLI's home declares MCP
// servers, codex's `notify`, grok's hooks, notification hooks, status-line
// and auth-provider commands — commands every later reader of the file
// starts outside the wall that wrote it.
//
// D3's rule is a launch override where the CLI has one, else a read-only
// carve if the CLI runs with it. MEASURED 2026-11-11 on the D1 host, codex
// 0.167.1 and grok 1.0.77, scratch homes, one unbilled turn each against a
// local fake endpoint:
//
//   - codex: `-c notify=[]` beats the file; `-c mcp_servers={}` does NOT —
//     codex merges tables, so the file's servers survive it. No override
//     covers the key, so the file is carved. The interactive TUI rewrites
//     the file mid-session (`[tui]` bookkeeping); bound read-only it logs
//     the refused write (EBUSY) and completes the turn.
//   - grok: no flag or env reaches `mcp_servers` (its `GROK_CONFIG` overlay
//     is allowlisted and drops it). It rewrites the file at startup in both
//     `-p` and the TUI (`[marketplace]` bookkeeping); bound read-only both
//     complete the turn.
//
// The carve covers every key in the file at once, including the ones no
// census here named, which is why the per-key override is not also typed:
// a caged seat that cannot write the file cannot plant `notify` in it.
//
// The other executable members of those homes are runtimeExecMembers'
// (ranger-base-zvgql), and both halves are rows of the one
// cliHomeExecMembers list this filters (ADR 0091 D2).
func runtimeConfigFiles(home string, stateGrants []string) (files []string) {
	_, files = carvedCLIHomeExecMembers(home, stateGrants, carveRuntimeConfigFile)
	return files
}

// config.toml is not the only member of a codex or grok home that a later
// reader starts or obeys (ranger-base-zvgql, the class 6akzw carved for
// claude). The members below are carved read-only over the same state grant,
// by the same rule: dirs whole, files seeded empty when absent so the mount
// can cover them.
//
// MEASURED 2026-11-11 on the D1 host, codex 0.167.1 and grok 1.0.77, scratch
// homes, one unbilled turn each against a local fake endpoint that logged
// every request body. "In the request" means a token planted in the member
// reached the model; "started" means a planted command touched a marker.
//
//   - codex: AGENTS.md, AGENTS.override.md and a skill's description under
//     skills/ are in the request. hooks.json is the CLI's hook file (feature
//     `hooks`, stable, on); a planted hook did not fire here because codex
//     gates hooks on a trust review — firing UNMEASURED. plugins/, prompts/
//     and rules/ (exec-policy approvals) are documented readers, not
//     exercised. codex installs its system skills into skills/.system at
//     startup, scripts included; read-only, it skips that install and
//     completes the turn. A
//     managed_config.toml or requirements.toml under CODEX_HOME started
//     nothing while the same server in config.toml did, so neither is here.
//   - grok: a hooks/*.json SessionStart and UserPromptSubmit hook ran, in
//     an untrusted folder. lsp.json's server command ran. A plugin under
//     plugins/ loads with its hooks and MCP server (`grok inspect`).
//     rules/*.md, a home AGENTS.md, skills/ and commands/ are in the
//     request, and so are all six instruction names it reads at home level.
//     managed_config.toml and requirements.toml are DELETED by grok's
//     startup when it can delete them, which is why ranger-base-zmk4q saw
//     them start nothing — read-only, both files' hooks ran and both MCP
//     servers started. They are carved because a seat must not be the one
//     to write them. trusted_folders.toml decides where project hooks run
//     for every later grok. Its seed is an empty file, which grants nothing:
//     ADR 0007 §6f's "posse does not seed the grant" still holds, and the
//     carve keeps the grant the operator's act, which is that section's
//     point. installed-plugins/ is where installs land.
//     agents/, personas/ and workflows/ are documented readers (agents can
//     declare MCP servers and hooks), not exercised.
//   - With every member here bound read-only, codex exec and grok -p (with
//     and without --trust) complete the turn and leave every member
//     byte-identical. An empty AGENTS.override.md does not shadow
//     AGENTS.md, and an empty hooks.json is accepted.
//
// A seat on another runtime gets no deny for a home nothing granted it.
//
// The second half of each list is ranger-base-6ob20's (finding
// ranger-base-74pqi, whose comments carry the per-member readings):
//
//   - grok's census is grok's OWN: its sandbox doc
//     (docs/user-guide/18-sandbox.md, "Direct global write protection", as
//     shipped with grok 1.0.77) write-denies bundled/ and bundles/ ("anything
//     placed there loads as a built-in skill, agent, or workflow"),
//     hooks-paths (a registry whose absolute targets load as hook JSON) and
//     sandbox.toml (the profiles a config.toml profile name selects). Beside
//     those: bin/, the managed install a running leader relaunches onto, with
//     channel-switch.json, which picks its channel; and memory-v2/, whose
//     index is injected into every later session when memory is on. A seat
//     has no business updating the operator's grok, so its line also carries
//     GROK_DISABLE_AUTOUPDATER=1 (the runtime's LineEnv). grok makes an empty
//     hooks-paths itself, so the empty seed is the vendor's own shape.
//   - codex: .tmp/ holds a git clone of the curated plugin marketplace and its
//     sha, and `codex plugin list` names plugin sources inside that clone, so
//     a writer's copy is installed under the curated label. memories/ is read
//     by an operator who turns the memories feature on.
//   - codex's tmp/ and shell_snapshots/ are a different class and are not in
//     these lists: codexEphemeralDirs has them.
//
// MEASURED 2026-11-12 on the D1 host, codex 0.167.2 and grok 1.0.77, the
// zvgql method (scratch homes, a local fake endpoint, no billed turn): with
// every member here bound read-only, `codex exec` and `grok -p` complete the
// turn and leave every seeded member byte-identical
// (TestLiveWallRuntimeConfigEachCLIRunsWithItsConfigReadOnly). The rest of
// the readings are in docs/notes.d/ranger-base-6ob20.md.
//
// Residual: ranger-base-qyq59.
var (
	codexExecDirNames  = []string{".tmp", "memories", "plugins", "prompts", "rules", "skills"}
	codexExecFileNames = []string{"AGENTS.md", "AGENTS.override.md", "hooks.json"}
	grokExecDirNames   = []string{"agents", "bin", "bundled", "bundles", "commands", "hooks", "installed-plugins", "memory-v2", "personas", "plugins", "rules", "skills", "workflows"}
	grokExecFileNames  = []string{
		"AGENT.md", "AGENTS.md", "Agents.md", "CLAUDE.local.md", "CLAUDE.md", "Claude.md",
		"channel-switch.json", "hooks-paths",
		"lsp.json", "managed_config.toml", "requirements.toml", "sandbox.toml", "settings.json", "trusted_folders.toml",
	}
)

// cliHomeExecCarve names which of the three carves claims a member. One
// list, three consumers (ADR 0091 D2): the member set is declared once and
// each carve is that list filtered, so a name dropped from a carve drops out
// of the classifier's exemption in the same edit, and a name added to the
// exemption is carved. They cannot drift, for the same reason
// personaModeOwnsAll reads PersonaMode.
type cliHomeExecCarve int

const (
	carveClaudeExecConfig  cliHomeExecCarve = iota // claudeExecConfig
	carveRuntimeConfigFile                         // runtimeConfigFiles
	carveRuntimeExecMember                         // runtimeExecMembers
)

// cliHomeExecMember is one declared executable member of one CLI home,
// spelled the way the carve that claims it has always spelled it.
//
// guard is the path whose write grant admits the member, and it is NOT always
// the member itself: claude's members are admitted by the config DIRECTORY's
// grant and codex's and grok's exec members by their HOME's — those carves
// narrow a directory grant whole — while each config.toml is admitted by its
// own path. Keeping the guard as data per member is what makes this one list
// byte-identical to the three functions it replaced. writeGranted asks
// containment, so a grant that covers a home covers every member under it and
// the three guards agree; where they part is a grant that lands INSIDE a home
// (a PID's `writable:` naming one member, or one subdirectory), which admits
// the narrower carve's member and not the wider carve's — the answer those
// three functions already gave, and the one
// TestQAWallExecConfigCarvesAreTheOneMemberListFiltered's last arm reads back
// over a grant naming a config.toml alone.
type cliHomeExecMember struct {
	path  string           // the member, absolute and symlink-resolved
	guard string           // the path whose write grant admits it
	dir   bool             // directory-shaped, not file-shaped
	carve cliHomeExecCarve // which carve claims it
	// homeVar is the variable that can relocate this member's home
	// (CLAUDE_CONFIG_DIR, CODEX_HOME or GROK_HOME). Only the classifier
	// reads it — trustExemptCLIHomeExecMembers, ranger-base-afqqz — and the
	// carves ignore it.
	homeVar string
}

// cliHomeExecMembers is the UNFILTERED set of declared executable members of
// every CLI home a seat on this box reads: claude's config dir
// (ClaudeConfigDirIn, following CLAUDE_CONFIG_DIR) with its dir and file
// names, and codex's and grok's homes (codexHomeIn / grokHomeIn, following
// CODEX_HOME / GROK_HOME) with theirs plus `config.toml`. `home` is
// wallHome(), the $HOME the carve resolves against.
//
// Both sides read this one list (ADR 0091 D2). The three carves take it
// filtered by writeGranted — carvedCLIHomeExecMembers — and ProjectConfigTrust
// reads it UNFILTERED, because the reason a member is not project scope is
// that no seat can write it either way round: a seat whose state grant
// reaches the home gets the member carved read-only, and a seat whose grant
// does not reach it cannot write there at all. A filtered list would exempt
// only the first of those two. (UNFILTERED by grant only: the classifier
// takes it through trustExemptCLIHomeExecMembers, which drops a home whose
// variable was typed relative — ranger-base-afqqz.)
//
// Every member is joined onto a RESOLVED home and its leaf is never resolved
// (ranger-base-fo1vb). config.toml used to be resolved WHOLE, guard included,
// so a link at that name either carved its target and left the name a
// writable link, or — pointed outside the home — failed the guard and was not
// carved at all. Now its guard is still its own path but unresolved at the
// leaf (guardGranted), the carve-out keeps the name, and the renders refuse a
// link there (denyFileLeaf, denyFileLeafRefusal).
func cliHomeExecMembers(home string) []cliHomeExecMember {
	if home == "" {
		return nil
	}
	var out []cliHomeExecMember
	add := func(carve cliHomeExecCarve, homeVar, guard, path string, dir bool) {
		out = append(out, cliHomeExecMember{path: path, guard: guard, dir: dir, carve: carve, homeVar: homeVar})
	}
	if cfg := ClaudeConfigDirIn(home); filepath.IsAbs(cfg) {
		cfg = absResolve(cfg)
		for _, n := range claudeExecConfigDirNames {
			add(carveClaudeExecConfig, ClaudeConfigDirVar, cfg, filepath.Join(cfg, n), true)
		}
		for _, n := range claudeExecConfigFileNames {
			add(carveClaudeExecConfig, ClaudeConfigDirVar, cfg, filepath.Join(cfg, n), false)
		}
	}
	for _, cli := range []struct {
		home, homeVar string
		dirs, files   []string
	}{
		{codexHomeIn(home), CodexHomeVar, codexExecDirNames, codexExecFileNames},
		{grokHomeIn(home), GrokHomeVar, grokExecDirNames, grokExecFileNames},
	} {
		if !filepath.IsAbs(cli.home) {
			continue
		}
		h := absResolve(cli.home)
		cfgFile := filepath.Join(h, "config.toml")
		add(carveRuntimeConfigFile, cli.homeVar, cfgFile, cfgFile, false)
		for _, n := range cli.dirs {
			add(carveRuntimeExecMember, cli.homeVar, h, filepath.Join(h, n), true)
		}
		for _, n := range cli.files {
			add(carveRuntimeExecMember, cli.homeVar, h, filepath.Join(h, n), false)
		}
	}
	return out
}

// trustExemptCLIHomeExecMembers is the member set ProjectConfigTrust's
// exemption reads (ADR 0091 D1): cliHomeExecMembers UNFILTERED by grant, less
// every member whose home variable's RAW value is set and not absolute
// (ranger-base-afqqz, finding ranger-base-lu513).
//
// WHY THE RAW VALUE. runtimeHomeOverride absolutizes a relative
// CLAUDE_CONFIG_DIR/CODEX_HOME/GROK_HOME against posse's own cwd, on purpose
// (c33j6/sczjy), so by the time cliHomeExecMembers asks filepath.IsAbs the
// answer is always yes and that check refuses nothing a variable can carry.
// posse's cwd is the session dir whenever the operator types `posse <persona>`
// in the repo, so `CLAUDE_CONFIG_DIR=.claude` makes the REPO's `.claude` the
// "home", and D1 then exempted exactly the committer's settings.json — the
// file the check exists to read. D1's premise is that a member has no writer
// the operator did not choose; a cwd-relative home breaks it, because the
// cwd chooses.
//
// Narrowed HERE and nowhere else: the carves keep the members (a read-only
// carve over the path is right either way round), and runtimeHomeOverride
// keeps absolutizing for every other consumer. The default $HOME derivation
// and absolute overrides are untouched, so D1's $HOME-launch case stands.
// Empty is unset, as everywhere in posse.
func trustExemptCLIHomeExecMembers(home string) []cliHomeExecMember {
	var out []cliHomeExecMember
	for _, m := range cliHomeExecMembers(home) {
		if v := os.Getenv(m.homeVar); v != "" && !filepath.IsAbs(v) {
			continue
		}
		out = append(out, m)
	}
	return out
}

// isCLIHomeExecMember reports whether p IS one of the declared members in
// members — ADR 0091 D1's exemption, asked by ProjectConfigTrust of every
// project-config entry resolved against the session dir.
//
// EQUALITY, NEVER CONTAINMENT (D3). The member path itself has no writer a
// repo's committer could be; a path merely UNDER a home does, because a seat
// whose state grant reaches the home can write anything there that no carve
// names. `underDir` here would exempt `~/.claude/.claude/settings.json`,
// which is a live repo→box channel for a session whose dir is `~/.claude`.
//
// samePath and not string equality, for samePath's own reason (two spellings
// of one path, case included) plus one of D1's: a repo can symlink its entry
// AT a home member (`.grok/config.toml → ~/.grok/config.toml`), and samePath
// follows the link, so that entry is exempt. Accepted deliberately — the repo
// supplies a pointer and the operator supplies the content, and a repo cannot
// write the target.
//
// members is the caller's hoisted trustExemptCLIHomeExecMembers(wallHome()): one runtime
// declares up to ten entries and the set is the same for all of them.
func isCLIHomeExecMember(members []cliHomeExecMember, p string) bool {
	for _, m := range members {
		if samePath(p, m.path) {
			return true
		}
	}
	return false
}

// carvedCLIHomeExecMembers is the one filter the three carves share: the
// members one carve claims and a state grant reaches, dirs and files apart,
// in the order cliHomeExecMembers declares them.
func carvedCLIHomeExecMembers(home string, stateGrants []string, carve cliHomeExecCarve) (dirs, files []string) {
	for _, m := range cliHomeExecMembers(home) {
		if m.carve != carve || !guardGranted(stateGrants, m.guard) {
			continue
		}
		if m.dir {
			dirs = append(dirs, m.path)
		} else {
			files = append(files, m.path)
		}
	}
	return dirs, files
}

// guardGranted is writeGranted for a guard that arrives with its directory
// resolved and its leaf as declared: the grant is resolved, the guard is not
// resolved again. writeGranted would follow a link at the leaf, so a
// config.toml linked outside its home failed its own guard and was carved
// not at all, leaving the name writable (ranger-base-fo1vb). For a guard that
// is a resolved directory, or a regular file, the two answers are the same.
func guardGranted(stateGrants []string, guard string) bool {
	for _, w := range stateGrants {
		if insideDir(absResolve(w), guard) {
			return true
		}
	}
	return false
}

// codexEphemeralDirNames are the members of a codex home that hold
// per-PROCESS state another process then runs (ranger-base-6ob20, finding
// ranger-base-74pqi rows 1 and 2):
//
//   - tmp/: every codex process makes a fresh `tmp/arg0-linux/codex-arg0*`
//     dir and puts it FIRST on PATH for every command it runs. MEASURED
//     (74pqi): each process makes its own, and removes stale ones whose lock
//     is not held.
//   - shell_snapshots/: a `<thread>.sh` written at every start, shell code
//     the session sources before its commands.
//
// Nothing there persists past the process that made it, so the exposure is a
// LIVE window: while an uncaged codex sharing the home runs, its dir sits
// inside a caged seat's grant. The answer is the 5632o shape, not a carve: on
// bwrap each seat gets an empty private tmpfs over both (bwrapRender), so it
// writes its own and sees nobody else's; seatbelt cannot mount, so it carves
// them read-only (SeatbeltCarveOut). MEASURED (74pqi) codex prints `could not
// create PATH aliases` and proceeds when tmp/ is unwritable.
var codexEphemeralDirNames = []string{"shell_snapshots", "tmp"}

// codexEphemeralDirs names those dirs for the codex home a seat's state grant
// reaches, following CODEX_HOME, or nothing.
func codexEphemeralDirs(home string, stateGrants []string) (dirs []string) {
	return cliEphemeralDirs(cliEphemeralHome(home, codexHomeIn, stateGrants), codexEphemeralDirNames)
}

// codexMemoriesDBName is codex's memories database (ranger-base-sj78i). Its
// content is instructions that a later codex reads when the operator turns
// memories on. codex makes it even with memories off.
//
// The carve covers the db only, and only when the db is there at launch. It
// is never seeded, and its -wal and -shm are never carved. MEASURED
// 2026-12-28 (linux 7.2.15, bwrap): sqlite unlinks -wal and -shm on its last
// close, and a host unlink of a file bound read-only into a seat takes the
// bind off. A bind over either file would therefore come off whenever an
// uncaged codex exited, and wall-watch would kill the seat. MEASURED
// 2026-11-13, codex 0.167.2: with the db and its side files read-only, codex
// exec completes and leaves the db byte-identical. Seeding an empty db
// silently changed what codex creates beside it, so the db is not seeded.
// Operator ruling 2026-12-28 (ranger-base-mg7ug, option B).
const codexMemoriesDBName = "memories_1.sqlite"

// codexMemoriesDB names codex's memories db for the codex home a seat's
// state grant reaches, following CODEX_HOME, when a REGULAR file is there
// now, or nothing. The caller marks it file-shaped and never seeds it.
//
// ANYTHING ELSE AT THE NAME IS AN ERROR, never a skip (ranger-base-mwdaq).
// The carve-out absResolves what it is handed, so a link at the name put
// its TARGET on the deny list: bwrap bound the target over itself, SBPL
// denied the target, and the name itself stayed a writable link inside the
// writable codex home. A seat that once found the db absent could plant
// that link and keep the carve off for good, and an uncaged codex would
// follow it to wherever the seat pointed. Skipping the name leaves it just
// as writable, so the renders refuse instead (codexMemoriesDBRefusal), the
// way the mask arm refuses a non-file at a masked name. A dangling link is
// a link and is refused the same way.
func codexMemoriesDB(home string, stateGrants []string) ([]string, error) {
	h := cliEphemeralHome(home, codexHomeIn, stateGrants)
	if h == "" {
		return nil, nil
	}
	p := filepath.Join(h, codexMemoriesDBName)
	fi, err := os.Lstat(p)
	switch {
	case os.IsNotExist(err):
		return nil, nil
	case err != nil:
		return nil, Die("posse cannot carve codex's memories db %s read-only: lstat: %v — a name that cannot be asked about is not certified to be the db (ranger-base-mwdaq)", p, err)
	case !fi.Mode().IsRegular():
		return nil, Die("posse cannot carve codex's memories db %s read-only: it is a %s, not a regular file, so a read-only mount would land on whatever it names and leave the name writable. Remove it on the host and relaunch; codex recreates it as a file (ranger-base-mwdaq)", p, fi.Mode().Type())
	}
	return []string{p}, nil
}

// codexMemoriesDBRefusal is codexMemoriesDB's error for a launch with these
// state dirs, asked by BOTH renders before they emit anything. The carve-out
// itself has no error to return, so it carves nothing on that error and the
// render refuses.
func codexMemoriesDBRefusal(stateDirs []string) error {
	_, err := codexMemoriesDB(wallHome(), runtimeStateGrants(stateDirs))
	return err
}

// cliEphemeralHome is the CLI home a seat's state grant reaches, resolved,
// or "" — the filter both producers in this file carried a copy of, and the
// one runtimeEphemeralDirParents needs on its own (it answers in RELATIVE
// member names, so it cannot read the home back off a composed path).
func cliEphemeralHome(home string, homeIn func(string) string, stateGrants []string) string {
	if home == "" {
		return ""
	}
	h := homeIn(home)
	if !filepath.IsAbs(h) {
		return ""
	}
	h = absResolve(h)
	if !writeGranted(stateGrants, h) {
		return ""
	}
	return h
}

// cliEphemeralDirs composes the member names under that home, or nothing
// where there is no granted home.
func cliEphemeralDirs(h string, names []string) (dirs []string) {
	if h == "" {
		return nil
	}
	for _, n := range names {
		dirs = append(dirs, filepath.Join(h, n))
	}
	return dirs
}

// grokEphemeralDirNames is grok's member of the same class
// (ranger-base-76mcd): daemon/run/ holds the unix sockets of grok's
// per-name daemons (`daemon/run/<name>`, grok 1.0.77's own strings). A read-
// only carve does not stop connect(2) on a socket (the x9f3s class), so on
// bwrap each seat gets an empty private tmpfs there: it sees no socket an
// uncaged grok made, and the one it makes is its own. MEASURED 2026-11-13,
// bubblewrap 0.13.1, D1 host: a socket a host process creates in daemon/run
// after the seat launched is ENOENT under the tmpfs.
//
// The seat's own grok is kept off any leader by GrokNoLeaderFlag.
//
// Residual: ranger-base-l2gk9.
var grokEphemeralDirNames = []string{filepath.Join("daemon", "run")}

// grokEphemeralDirs names those dirs for the grok home a seat's state grant
// reaches, following GROK_HOME, or nothing.
func grokEphemeralDirs(home string, stateGrants []string) (dirs []string) {
	return cliEphemeralDirs(cliEphemeralHome(home, grokHomeIn, stateGrants), grokEphemeralDirNames)
}

// grokLeaderSockName is grok's leader socket at the root of its home (grok
// 1.0.77's own string). A seat's own grok never makes one — GrokNoLeaderFlag
// is on every line posse renders (ranger-base-76mcd) — so a name under a
// grok home spelled here is the OPERATOR's leader and not the seat's.
const grokLeaderSockName = "leader.sock"

// grokSocketPaths names every path under a grok home that holds a grok
// leader's or daemon's unix socket: the leader socket at the home root and
// the per-name daemon sockets under daemon/run (grokEphemeralDirNames).
// Nothing a seat needs is at either — a grok seat starts no leader, and on
// seatbelt daemon/run is a directory WRITE deny already, so a seat has no
// socket of its own there to lose (grokleader_qa_test.go reads that deny).
//
// It is the seatbelt mechanism's list and the carve-out's DenyConnect is
// where it lands: connecting to a unix socket is `network-outbound` in SBPL
// and not a file write, so neither the write deny over daemon/run nor the
// home grant that reaches leader.sock says anything about a connect(2). The
// bwrap mechanism answers the same question with a mount and a Linux-only
// wall and never reads this (bwrapRender clears DenyConnect).
//
// NO STATE-GRANT FILTER, unlike grokEphemeralDirs beside it, and that is
// the whole difference between the two mechanisms' reach. A mount can only
// cover what is in the seat's view, so the bwrap tmpfs is keyed on the home
// being granted; a seatbelt profile is `(allow default)` over the WHOLE
// filesystem, so a codex or claude seat with no grok grant at all can still
// resolve and connect to a grok home's sockets. Keying the deny on this
// launch's grant would leave it open for every seat that is not a grok
// seat — the same reasoning the state dir's `hooks` deny records, one
// directory over.
//
// `home` is the wall's home (wallHome), and GROK_HOME moves the answer
// exactly as it moves grokEphemeralDirs'.
func grokSocketPaths(home string) (paths []string) {
	if home == "" {
		return nil
	}
	h := grokHomeIn(home)
	if !filepath.IsAbs(h) {
		return nil
	}
	h = absResolve(h)
	paths = append(paths, filepath.Join(h, grokLeaderSockName))
	for _, n := range grokEphemeralDirNames {
		paths = append(paths, filepath.Join(h, n))
	}
	return paths
}

// cliEphemeralCLIs IS THE CLASS, as a table: each CLI's home resolver beside
// its own ephemeral member names, in the order the renders have always
// emitted them. The two functions below both read it, so a third CLI joining
// the class is one row here and not two loops to keep in step — and the
// per-CLI entry points above stay for the pins that name one CLI.
var cliEphemeralCLIs = []struct {
	homeIn func(string) string
	names  []string
}{
	{codexHomeIn, codexEphemeralDirNames},
	{grokHomeIn, grokEphemeralDirNames},
}

// runtimeEphemeralDirs is every CLI's per-process dirs the seat's state
// grant reaches: codex's and grok's. Both mechanisms read this one list.
func runtimeEphemeralDirs(home string, stateGrants []string) []string {
	var out []string
	for _, cli := range cliEphemeralCLIs {
		out = append(out, cliEphemeralDirs(cliEphemeralHome(home, cli.homeIn, stateGrants), cli.names)...)
	}
	return out
}

// runtimeEphemeralDirParents is every directory STRICTLY BETWEEN a granted
// CLI home and one of the members above — today exactly one path, because
// exactly one member name in the table above has a parent in it at all.
//
// IT EXISTS FOR ADR 0100 D4(a), and it is the bwrap mechanism's only reader.
// A tmpfs over a member makes THAT name a mount, so nothing can rename it
// from inside a namespace that holds it (MEASURED, P4/P4b: EBUSY). A parent
// BETWEEN the granted home and the member was a mount of nothing while lying
// strictly inside that grant, which is D4(a)'s loose component exactly: a
// leftover of the seat itself renames the parent away and plants its own
// directory at that name, the tmpfs rides the renamed dentry, and the name
// the seat opens resolves to the plant (ADR 0100's Context, MEASURED
// 2026-11-15 for the same shape over `<cfg>/<member>`). The one path in that
// state when D4(a)'s census ran has a bead of its own, named in ADR 0100's
// D4(a) amendment and only there, by bead id and nothing else, because its
// surface is an open residual (operator ruling 2026-11-11).
// bwrapRender binds each of these IN PLACE, read-write, which is what
// refuses that rename — the fix D4(a) prescribes for a miss, never an
// exemption.
//
// IT WIDENS NOTHING. Every path it names lies inside a grant that already
// made it read-write, and bwrapPrivateArgs renders an in-place bind only
// where the render's own grants cover it — the same condition step 2a-bis
// carries for the source arm, and for the same reason: where no grant covers
// the path the identical line would hand out a write nobody asked for.
//
// SHALLOWEST FIRST, because the caller appends them as mounts in list order
// and a nested one must land on top of the one that contains it. They are
// all emitted BEFORE the tmpfs members themselves, for the sharper version
// of the same rule: an in-place bind of a parent rendered AFTER the tmpfs
// over its own child would cover that tmpfs with the host's directory, which
// is exactly what the tmpfs exists to keep out.
func runtimeEphemeralDirParents(home string, stateGrants []string) []string {
	var out []string
	for _, cli := range cliEphemeralCLIs {
		h := cliEphemeralHome(home, cli.homeIn, stateGrants)
		if h == "" {
			continue
		}
		for _, n := range cli.names {
			for d := filepath.Dir(n); d != "." && d != string(filepath.Separator); d = filepath.Dir(d) {
				out = append(out, filepath.Join(h, d))
			}
		}
	}
	return shallowestFirst(dedupeStrings(out))
}

// runtimeExecMembers names those members for each CLI home the launching
// runtime's state grant reaches, following CODEX_HOME / GROK_HOME the way
// runtimeConfigFiles does — the same cliHomeExecMembers list, the same
// filter, a different carve (ADR 0091 D2).
func runtimeExecMembers(home string, stateGrants []string) (dirs, files []string) {
	return carvedCLIHomeExecMembers(home, stateGrants, carveRuntimeExecMember)
}

// seedFileWhole creates p holding body, and fails with an IsExist error when
// p is already there, the way O_CREATE|O_EXCL does. A body that is not empty
// is written to a temp file beside p and hard-linked into place, so no reader
// ever sees p with zero bytes. A seed lands in a home that other CLIs read
// while it is written, and a zero-byte `settings.json` is invalid JSON to
// them (ranger-base-zvgql: a grok project-config classifier in a parallel
// test read one mid-seed). The link and not a rename, because a rename would
// replace a file that appeared since the render.
func seedFileWhole(p, body string) error {
	if body == "" {
		f, err := os.OpenFile(p, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
		if err != nil {
			return err
		}
		return f.Close()
	}
	tmp, err := os.CreateTemp(filepath.Dir(p), "."+filepath.Base(p)+".posse-seed-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	_, werr := tmp.WriteString(body)
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr == nil {
		werr = os.Chmod(tmp.Name(), 0o644)
	}
	if werr != nil {
		return werr
	}
	return os.Link(tmp.Name(), p)
}

// wallHome is the home the wall resolves `~` against: $HOME, the value
// ExpandTilde reads, so a deny and the grant it narrows are spelled against
// one home (BwrapStateDirs' own note on the same choice).
func wallHome() string { return os.Getenv("HOME") }

// seedBody is what the launcher writes into a Seed file that is not there
// yet, so a read-only mount can cover it. It is the EMPTY value of the file's
// own format and nothing else: `{}` for JSON, which every settings reader
// takes as "no settings", and zero bytes for anything else, which is an empty
// CLAUDE.md. A seed never carries content of posse's choosing beyond that,
// because the file it creates is read by the operator's own claude too.
func seedBody(p string) string {
	if strings.HasSuffix(p, ".json") {
		return "{}\n"
	}
	return ""
}
