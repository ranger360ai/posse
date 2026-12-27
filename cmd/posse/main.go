// posse — the Ranger work-system harness.
// Sessions are seats in whichever multiplexer the instance runs — herdr
// workspaces, or Rex sessions on a `multiplexer: rex` home (ADR 0076); work
// comes from beads (bd); personas, env sets, and recipes are posse's own.
// The implementation lineage is the herdr-native rewrite — the tmux-era one
// lives on the tmux-reference branch — and `posse version` still names it.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/ranger360ai/posse/internal/posse"
)

func die(err error) {
	fmt.Fprintf(os.Stderr, "posse: %v\n", err)
	os.Exit(1)
}

// need enforces a subcommand's positional arity, and first settles what a
// leading argument that looks like a flag means (rangerhq-qv5):
//
//	-h / --help   print this subcommand's usage and exit 0 — it used to be
//	              taken as the positional name, so `posse new --help` created
//	              a herdr workspace called '--help'
//	--            ends that reading, so a name that starts with a dash is
//	              still reachable: `posse kill -- --help` kills such a session
//
// It returns the args with the separator removed; callers read positionals
// from the returned slice.
//
// catalogHelp reads -h/--help ahead of the switch now (ranger-base-rjfec),
// so for a verb the catalog names this arm never fires. It stays as the
// backstop: the catalog is prose, and a verb added without an entry in it
// would otherwise take '--help' as its <name> again.
func need(args []string, n int, usage string) []string {
	args, help := argLead(args)
	if help {
		fmt.Fprintf(os.Stdout, "usage: %s\n", usage)
		os.Exit(0)
	}
	if len(args) < n {
		die(posse.Die("usage: %s", usage))
	}
	return args
}

// validCount reads a flag argument that must be a plain non-negative
// count. -n and --timeout were the two flags in dispatch's switch that
// dropped strconv's error (rangerhq-ytkl), and both read 0 as "no limit":
// -n 0 is no cap on a pass (Dispatcher.Run), --timeout 0 waits as long as
// herdr will. So `-n three`, `-n 3x` and `-n ""` all parsed as 0 and
// turned the one flag whose job is to bound a pass into an unbounded one,
// silently. A negative count read the same way — fireLoop caps only on
// max > 0.
//
// prompt --timeout and wait --timeout are the same parser written twice
// more (ranger-base-sknr), and the same 0: Herdr.AgentPrompt/AgentWait
// only pass --timeout on when timeoutMS > 0, so `--timeout soon` and
// `--timeout -1` both asked herdr to wait unbounded.
//
// peek's positional <lines> is the fifth (ranger-base-oz39) and the one
// whose harm runs the other way: PaneRead tails only when lines > 0, so a
// dropped error there read the whole pane instead of the bounded tail
// asked for. All five die on bad input now, and 0 stays the deliberate
// escape hatch.
func validCount(s string) bool {
	n, err := strconv.Atoi(s)
	return err == nil && n >= 0
}

// peekLost adds WHERE a killed seat's reason went to a peek that could not
// read the pane it was asked for (ranger-base-pfcci).
//
// A wall-watch kill ends the seat, and since ranger-base-1l1en the pane is
// the watcher's own process — so the block closes and its scrollback goes
// with it. `posse peek` is then the command an operator reaches for and
// "no such session" / "block target not found" is all it said, over a
// verdict sitting on disk. It does not change the error or the exit code,
// only what is printed under it; with no verdict on disk it changes
// nothing at all.
func peekLost(a *posse.App, err error, seat string) error {
	n := a.WallWatchVerdictNotice(seat)
	if n == "" {
		return err
	}
	return fmt.Errorf("%v\n%s", err, n)
}

// argLead is need's reading of the first argument, without the exits.
func argLead(args []string) (rest []string, help bool) {
	if len(args) == 0 {
		return args, false
	}
	switch args[0] {
	case "--":
		return args[1:], false
	case "-h", "--help":
		return args, true
	}
	return args, false
}

// What follows is the -h/--help rule read ONCE, for every verb, ahead of
// every verb's own flag loop (ranger-base-rjfec). argLead above reaches only
// the verbs that call it or need(), which MEASURED 2026-10-09 was 25 of the
// 42 verb spellings main's switch accepts outside help/version. The other
// seventeen read -h/--help as whatever their own flag loop made of it:
// `posse cage --help` and `posse recipes --help` did their real work and
// reported, `posse scorecard --help` went to bd for every persona, `posse
// list --help` reached for herdr, and the rest printed a usage and exited 1.
// Asking for help is neither an error nor a command.
//
// The usage catalog is the source: the entry an operator reads in `posse
// help` IS what the verb prints for itself, so there is no second usage
// string to go stale beside it. The catalog's own grammar supplies the
// subcommand paths, which is how a sub-verb answers for itself too
// (`posse backup status --help`, `posse agent new --help` — that one used
// to scaffold a persona named '--help').

// catalogWord reports whether a usage-catalog header word is a literal
// subcommand name rather than grammar: `<name>`, `[dir]`, `--dry-run`,
// `edit|rm` and `"<why>"` are all things the catalog spells out for a
// reader, not words that select a verb.
func catalogWord(w string) bool {
	for i, r := range w {
		if r >= 'a' && r <= 'z' {
			continue
		}
		if r == '-' && i > 0 {
			continue
		}
		return false
	}
	return w != ""
}

// catalogLead is the subcommand path a catalog header names: the literal
// words of its grammar, up to the first that is not one. The grammar ends at
// the description column, which is reached by a run of two or more spaces —
// a header too wide for that column carries its description on the next line
// and has no such run (`posse worktrees [--dir <repo>] ...`).
func catalogLead(line string) []string {
	rest, ok := strings.CutPrefix(line, catalogEntryIndent+"posse ")
	if !ok {
		return nil
	}
	if i := strings.Index(rest, "  "); i >= 0 {
		rest = rest[:i]
	}
	var lead []string
	for _, w := range strings.Fields(rest) {
		if !catalogWord(w) {
			break
		}
		lead = append(lead, w)
	}
	return lead
}

// What opens an entry in the catalog, and what ends one. Both indents are
// hand-maintained (rangerhq-6izv pins the description column): a command
// entry opens at catalogEntryIndent, a config key at catalogConfigLead, and
// everything else indented is a continuation of whichever opened last.
const (
	catalogEntryIndent = "  "
	catalogConfigLead  = "                               config "
)

// catalogBlock is the catalog's own text for a subcommand path: every entry
// whose lead begins with path, and the continuation lines under each. An
// entry ends at the next entry, at a `config <key>:` line — a verb's config
// keys are not its grammar, and ranger-base-cse63 is the bead that prints
// them — at a section header, or at a blank line.
func catalogBlock(path []string) string {
	var b strings.Builder
	in := false
	for _, ln := range strings.Split(usageCatalog(), "\n") {
		switch {
		case strings.HasPrefix(ln, catalogEntryIndent+"posse "):
			in = leadHas(catalogLead(ln), path)
		case strings.HasPrefix(ln, catalogConfigLead), strings.TrimSpace(ln) == "", !strings.HasPrefix(ln, " "):
			in = false
		}
		if in {
			b.WriteString(ln)
			b.WriteString("\n")
		}
	}
	return b.String()
}

// leadHas reports whether a catalog header's lead begins with path, so
// `posse cage` answers with every cage entry and `posse cage down` with its
// own. Word equality, not string prefix: `posse agents` is not an entry of
// `posse agent`.
func leadHas(lead, path []string) bool {
	if len(lead) < len(path) {
		return false
	}
	for i, w := range path {
		if lead[i] != w {
			return false
		}
	}
	return true
}

// catalogAlias maps a verb spelling main's switch accepts to the catalog
// entry that documents it. The catalog names these in prose — "(alias:
// focus)" — rather than giving them headers of their own, and an operator
// who types the alias still has to be answered. The census in
// cmd/posse/verbhelp_qa_test.go is what keeps this table total.
var catalogAlias = map[string]string{
	"ls":     "list",
	"local":  "up",
	"focus":  "attach",
	"orders": "memory",
}

// verbOwnHelp is the catalog paths whose -h/--help answer is WIDER than the
// slice catalogBlock takes: a verb that also prints the config keys it reads.
// catalogBlock stops at the first `config <key>:` line on purpose — keys sit
// between entries at a shallower indent and are nobody's grammar, and
// backup's are followed immediately by two verify_box_* keys that are no
// verb's — so a verb whose keys ARE the thing an operator came for has to say
// so here. `posse backup` is the one (ranger-base-cse63: the single place an
// operator asks the CLI about backup_dir:, backup_interval: and the
// queue_repo: they arm over was the one place that answered with none of
// them). The path is the whole key, so this widens the VERB's own answer and
// leaves `posse backup status --help` the house reading — its own entry, like
// every other sub-verb. Each entry is checked against the catalog by
// TestVerbOwnHelpWidensARealPath.
var verbOwnHelp = map[string]func() string{
	"backup": backupHelp,
}

// catalogHelp answers `posse <verb> [<sub>...] -h|--help` from the catalog.
// It walks the longest subcommand path argv names literally and then asks
// whether the NEXT argument is -h/--help — so a free-text argument is never
// read as a help request (`posse pause "the box is on fire --help"`), and a
// literal -- still ends the reading exactly as argLead has it (`posse kill
// -- --help` kills a session called --help).
func catalogHelp(argv []string) (string, bool) {
	if len(argv) == 0 {
		return "", false
	}
	if to, ok := catalogAlias[argv[0]]; ok {
		argv = append([]string{to}, argv[1:]...)
	}
	n := 0
	for i, w := range argv {
		if !catalogWord(w) || catalogBlock(argv[:i+1]) == "" {
			break
		}
		n = i + 1
	}
	if n == 0 || n >= len(argv) {
		return "", false
	}
	switch argv[n] {
	case "-h", "--help":
		if own, ok := verbOwnHelp[strings.Join(argv[:n], " ")]; ok {
			return own(), true
		}
		return catalogBlock(argv[:n]), true
	}
	return "", false
}

func main() {
	// Second entry point (rangerhq-1k1): this binary is also the argv0
	// launcher a caged pane runs. `state/cages/<persona>/bin/claude` is a
	// symlink to it, and with this flag it execs the engine with argv[0]
	// reset to the runtime's name — the only way herdr identifies an agent
	// through the container boundary. It never returns on success, and it
	// reads no config, so it is the first thing main does.
	if posse.IsCageLaunch(os.Args) {
		die(posse.RunCageLaunch(os.Args))
	}
	// Third entry point (rangerhq-9d0): the egress watcher the launcher
	// forks just before that exec. It outlives the launcher on purpose —
	// the cage's route comes down when the engine's process does — and, like
	// the launcher, it reads no config.
	// Unlike the launcher, this one RETURNS on success — the cage it was
	// watching is over — so it must not go through die(), which exists for
	// a call that only ever comes back to report a failure.
	if posse.IsCageReap(os.Args) {
		if err := posse.RunCageReap(os.Args); err != nil {
			die(err)
		}
		return
	}
	// Fourth entry point (ranger-base-z7kle): the OSC 7501 reporter a runtime
	// runs as a hook, which on Rex is how codex reports at all (ADR 0076
	// Amendment 2, D6). It is here for the same two reasons as the cage
	// entry points — it reads no config, and it runs in whatever environment
	// the runtime hands a hook, which may name no home — plus one of its
	// own: a hook must never be able to stop a turn, and NewApp's refusal is
	// an exit 1. It returns a code rather than an error because the only
	// code it may return on the hook path is 0, and die() would decide that
	// again.
	if posse.IsHookReport(os.Args) {
		os.Exit(posse.RunHookReport(os.Args, os.Stdin, os.Stdout, os.Stderr))
	}
	// Fifth entry point (ranger-base-ihnnl): the sidecar a bwrap seat's
	// launch line starts in front of bwrap, which holds the seat to the walls
	// its render put up (ranger-base-0qpsw D1). The pane runs it and nobody
	// types it, it reads no config, and it returns bwrap's own exit code.
	if posse.IsWallWatch(os.Args) {
		os.Exit(posse.RunWallWatch(os.Args, os.Stderr))
	}
	// Sixth entry point (ranger-base-6rndn): the socket wall, applied INSIDE
	// the bwrap cage on the far side of bwrap's `--`. Here for the same
	// reasons as the five above — the launch line runs it, nobody types it,
	// and it reads no config — plus one of its own: it must become the
	// runtime, so it may not be a call that returns. On success it does not
	// return at all (syscall.Exec), and the only thing it can come back with
	// is the refusal that says this seat will not open.
	if posse.IsWallUnix(os.Args) {
		die(posse.RunWallUnix(os.Args))
	}
	// The home refusal is here and not deeper because it must reach every
	// subcommand, and because the three entry points that legitimately run
	// in a scrubbed environment (IsCageLaunch, IsCageReap, IsHookReport)
	// have already returned above — none reads config (ranger-base-58b5).
	a, err := posse.NewApp()
	if err != nil {
		die(err)
	}
	hb := posse.NewHerdrBackend(a)
	args := os.Args[1:]
	cmd := "help"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}
	out := os.Stdout

	// The preamble's -h/--help rule, read before the switch so it reaches
	// every verb and lands ahead of every verb's own flag loop — see
	// catalogHelp. A verb the catalog does not name falls through to its own
	// reading, and need()'s is the backstop that keeps rangerhq-qv5 from
	// coming back on one.
	if block, ok := catalogHelp(append([]string{cmd}, args...)); ok {
		fmt.Fprint(out, block)
		return
	}

	switch cmd {
	case "list", "ls":
		if err := hb.CmdList(out); err != nil {
			die(err)
		}

	case "worktrees":
		// The operability half of "the launcher merges" (rangerhq-09o2): a
		// kill that could not land its work keeps the tree, and a session
		// meta that was pruned takes the only posse-side record of it with
		// it. git still knows, so this asks git.
		dir, land, retire, force := "", false, false, false
		rest := args
		for len(rest) > 0 {
			switch {
			case rest[0] == "--dir" && len(rest) > 1:
				dir, rest = rest[1], rest[2:]
			case rest[0] == "--land":
				land, rest = true, rest[1:]
			case rest[0] == "--retire":
				retire, rest = true, rest[1:]
			case rest[0] == "--force":
				force, rest = true, rest[1:]
			default:
				die(posse.Die(worktreesUsage))
			}
		}
		// ADR 0058 D3: `--retire` never takes `--force`, and it is refused
		// as an UNKNOWN flag rather than accepted and ignored — the same
		// line an unrecognized flag gets, because under this grammar that is
		// what it is. force is RemoveSessionTree's existing override; it
		// stands down the one refusal that exists to say no while something
		// would be lost, and it stays the two-command hand recipe those
		// refusals print. `--land --retire` goes the same way: they are two
		// commands, and the usage line says so.
		if retire && (force || land) {
			die(posse.Die(worktreesUsage))
		}
		dirs := a.BeadsDirs()
		if dir != "" {
			dirs = []string{posse.ExpandTilde(dir)}
		}
		// Built for BOTH read paths, because the listing answers ADR 0058
		// D3's question too and must answer it with the same predicate the
		// retire runs (retire.go). It reads the store differently for each —
		// once for the report, per tree for the act — and says why.
		ask := posse.NewRetireAsk(a, posse.NewBd(), hb, os.Stderr)
		fn := func(w io.Writer, dirs []string) error { return posse.ListSessionTrees(w, dirs, ask) }
		switch {
		case land:
			fn = func(w io.Writer, dirs []string) error { return posse.LandSessionTrees(w, a, dirs, force) }
		case retire:
			fn = func(w io.Writer, dirs []string) error { return posse.RetireSessionTrees(w, a, ask, dirs) }
		}
		if err := fn(out, dirs); err != nil {
			die(err)
		}

	case "new":
		args = need(args, 1, `posse new <name> [--dir <path>] [--env-file <name>]... [--cmd "..."] [--emoji <e>] [--agent <name>]`+"\n"+
			`  a canary on one exact model (ADR 0053): posse new <name> --agent <p> --runtime <r> --tier <t> --model <id>`)
		o := parseNewFlags(args)
		// ADR 0008: a session the operator made by hand is one they made to
		// talk to — dispatch leaves it alone until they release it. And it
		// is the operator's own judgement about the box, so the fleet's
		// load guard warns here instead of refusing (ranger-base-jfe5z).
		o.Crew, o.ByHand = true, true
		// A name that IS a persona, launched without --agent, opens a plain
		// pane and nothing says so (ranger-base-qnn6j). Said before the
		// create, so it reads as a fact about the line just typed rather
		// than as a complaint about the session that now exists — and on
		// stderr, because the created line below is this command's output.
		if hint := a.PlainPaneHint(o.Name, o.Agent); hint != "" {
			fmt.Fprintln(os.Stderr, hint)
		}
		if err := hb.CreateSession(o); err != nil {
			die(err)
		}
		// The occupant names itself, because on a Rex instance "herdr
		// workspace" was a lie about where the seat is (ADR 0076 §6). A
		// herdr home prints the sentence it always printed.
		if a.MultiplexerName() == posse.MuxRex {
			fmt.Fprintf(out, "created %s (rex session, background)\n", o.Name)
		} else {
			fmt.Fprintf(out, "created %s (herdr workspace, background)\n", o.Name)
		}

	case "attach", "up", "local", "focus":
		args = need(args, 1, "posse attach <name>")
		if (cmd == "up" || cmd == "local") && !hb.HasSession(args[0]) {
			if err := hb.CreateSession(posse.NewSessionOpts{Name: args[0], Crew: true, ByHand: true}); err != nil {
				die(err)
			}
		}
		if err := hb.FocusSession(args[0]); err != nil {
			die(err)
		}
		fmt.Fprintf(out, "focused %s (in herdr)\n", args[0])

	case "recipe":
		args = need(args, 1, "posse recipe <name>")
		if err := hb.LaunchRecipe(out, args[0]); err != nil {
			die(err)
		}

	case "relaunch":
		// Session refresh: land the plane, close the workspace, recreate it
		// from the same meta (rangerhq-dxq).
		args = need(args, 1, "posse relaunch <name> [--no-land] [--force] [--timeout <interval>]")
		o := posse.RelaunchOpts{Name: args[0]}
		rest := args[1:]
		for len(rest) > 0 {
			switch rest[0] {
			case "--no-land":
				o.NoLand, rest = true, rest[1:]
			case "--force":
				o.Force, rest = true, rest[1:]
			case "--timeout":
				if len(rest) < 2 {
					die(posse.Die("--timeout needs an interval (10m, 90s, or seconds)"))
				}
				iv, err := posse.ParseInterval(rest[1])
				if err != nil {
					die(err)
				}
				o.Timeout, rest = iv, rest[2:]
			default:
				die(posse.Die("unknown flag: %s", rest[0]))
			}
		}
		if err := hb.RelaunchSession(out, o); err != nil {
			die(err)
		}

	case "kill":
		args = need(args, 1, "posse kill <name> [--force] [--foreign] [--no-land] [--timeout <interval>]")
		// A kill is also the moment a session's own worktree is retired:
		// its branch lands on the repo's branch and the tree goes away
		// (rangerhq-09o2). It refuses to remove a tree that still holds
		// work, so the line below is where the operator learns that.
		//
		// And before any of that, the reap guard: a session still holding an
		// open bead over an uncommitted tree is not killed at all (ADR 0013
		// §4). --force is the operator saying they have read the refusal.
		//
		// And the ownership refusal beside it (rangerhq-selx): a workspace
		// this home holds no meta for is another instance's session (or a
		// hand-made herdr one), and a kill by name used to follow Resolve's
		// label fallback straight into closing it. --foreign is the
		// operator saying they mean that row; it is its own flag because
		// --force is about their own session's unfinished work and says
		// nothing about whose session this is.
		//
		// And the landing turn (ranger-base-qxvh): a kill by hand is the
		// path that destroys sessions, and persona memory is the one
		// artifact with no other copy, so this caller takes the turn
		// relaunch takes — bounded, and only when the persona actually has
		// memory no commit holds. --no-land is the operator saying not to
		// spend it, on a wedged session or a sweep of thirty; it does NOT
		// stand down the commit, which is what makes the memory durable and
		// costs one git process. Nor does it stand down the WORKTREE
		// landing below, which was never optional and is a different sense
		// of the word.
		o := posse.KillOpts{Land: true, Out: out}
		rest := args[1:]
		for len(rest) > 0 {
			switch rest[0] {
			case "--force":
				o.Force, rest = true, rest[1:]
			case "--foreign":
				o.Foreign, rest = true, rest[1:]
			case "--no-land":
				o.Land, rest = false, rest[1:]
			case "--timeout":
				if len(rest) < 2 {
					die(posse.Die("--timeout needs an interval (10m, 90s, or seconds)"))
				}
				iv, err := posse.ParseInterval(rest[1])
				if err != nil {
					die(err)
				}
				o.Timeout, rest = iv, rest[2:]
			default:
				die(posse.Die("unknown flag: %s", rest[0]))
			}
		}
		landing, err := hb.KillSessionAndLandOpts(args[0], o)
		if err != nil {
			die(err)
		}
		fmt.Fprintf(out, "killed %s\n", args[0])
		for _, line := range landing.Lines() {
			fmt.Fprintf(out, "  %s\n", line)
		}

	case "prompt":
		// The dispatch primitive: submit work to a session's agent.
		args = need(args, 2, `posse prompt <name> "<text>" [--wait] [--timeout <ms>] [--now]`)
		name, text := args[0], args[1]
		wait, timeout, now := false, 0, false
		rest := args[2:]
		for len(rest) > 0 {
			switch rest[0] {
			case "--wait":
				wait, rest = true, rest[1:]
			case "--now":
				now, rest = true, rest[1:]
			case "--timeout":
				if len(rest) < 2 || !validCount(rest[1]) {
					die(posse.Die("--timeout needs a value in ms (0 = herdr default)"))
				}
				timeout, _ = strconv.Atoi(rest[1])
				rest = rest[2:]
			default:
				die(posse.Die("unknown flag: %s", rest[0]))
			}
		}
		target, err := hb.AgentTarget(name)
		if err != nil {
			die(err)
		}
		// A pane herdr has not recognized yet is a CLI that does not hold
		// the keyboard, and text typed there lands in whatever does — the
		// '/Work' slash command of ranger-base-3p0. Dispatch has waited for
		// a SEEN screen since rangerhq-3hb5; this is the same gate on the
		// hand path (promptready.go). --now is the operator saying they
		// mean this pane as it is — a statement about posse's DETECTION
		// of the pane, and never a licence for the keystroke itself, so
		// the delivery verb's own refusals stand behind it either way: a
		// claude block with no composer on its screen (ADR 0076 Amendment
		// 7 D7) and a reported pane whose foreground is its own shell
		// (ADR 0061 D3.2, ranger-base-j687x).
		if !now {
			_, note, err := hb.AwaitPromptable(name, target)
			if err != nil {
				die(err)
			}
			if note != "" {
				fmt.Fprintf(out, "%s\n", note)
			}
			// ranger-base-htafy: text already in the composer is a prompt
			// somebody sent that never submitted, and this one is about to
			// be typed AFTER it — one garbled message rather than two.
			// Said, not refused: the measured recovery for exactly this
			// state was a hand `posse prompt`, and a gate that stood in
			// front of it would block the fix as well as the mistake.
			//
			// READ AS A HOLD AND NOT OFF THE GATE'S OWN DETECTION
			// (ranger-base-um1bi). The detection this gate returns is only
			// ever herdr's: on a `multiplexer: rex` instance `agent explain`
			// is ADR 0076 §4, the gate above concedes and hands back the
			// ZERO detection, and this warning was therefore silent on every
			// seat for the life of the instance — not "the box is empty" but
			// "the question was never asked". PaneHolding is the one reading
			// of that same region and it routes per occupant: herdr's
			// previews, or the capture §2's `Read` gives every occupant
			// (panework.go).
			//
			// It also brings the two retirements this call site never had. A
			// box previewing the line the pane last SUBMITTED is echoing it
			// (ranger-base-2hvtv), and a box claude drew FAINT is claude's
			// own suggestion (ranger-base-6o7wm) — neither is a prompt
			// anybody is holding, and warning about them is how a line that
			// means "your text is about to be garbled" gets ignored.
			//
			// It costs one more `agent explain` on a hand command, measured
			// at 0.00s against herdr 0.9.1 (promptready.go), plus the two
			// retirement reads only when there is text to retire.
			if hold := hb.PaneHolding(target); hold.Typed != "" {
				fmt.Fprintf(out, "warning: %s already has %s — this text is typed after it\n", name, hold.Why())
			}
		}
		res, err := hb.Mux().Prompt(target, text, wait, timeout)
		if err != nil {
			die(err)
		}
		// The operator starting a conversation makes the session crew; a
		// persona's prompt marks nothing (ADR 0008). After the prompt took,
		// so a failed prompt is not a conversation. A mark that was owed and
		// did not land is a warning, not a silence (rangerhq-sk6p).
		if missed := hb.MarkCrewOnOperatorPrompt(name); missed != "" {
			fmt.Fprintf(out, "warning: %s\n", missed)
		}
		// A hand-launched session (`posse new` + `posse prompt`, never
		// through dispatch's own launchSession) has no bead: pointer
		// unless this stamps it — autoReapPass skips s.Bead=="" forever
		// (ranger-base-v674). Only a work-prompt-shaped text matches.
		hb.NoteBeadFromPrompt(name, text)
		// …and the OTHER stamp the same record carries, which this path has
		// never written (ranger-base-p51zu). `prompted:` is the persisted
		// half of PromptGrace (ADR 0011 §3) and the launcher writes it at
		// every dispatch; a hand prompt wrote the bead pointer above and
		// left the stamp absent, so two readers were wrong about this
		// session afterwards:
		//
		//   - promptedRecently, which is what stops a running pass from
		//     typing a second instruction into a seat mid-turn. The whole
		//     reason the stamp was persisted at all is that a prompt one
		//     process sent must be legible to another (rangerhq-tzdf's
		//     remaining half) — and the operator's own prompt was the one
		//     prompt it could not see.
		//   - G19, which reads a bead-carrying seat with no stamp as a seat
		//     that never got its work (unprompted.go). A hand `posse prompt`
		//     IS the measured recovery for that row, so without this the
		//     remedy could not clear the condition.
		//
		// After the prompt took, like the crew mark above and for the same
		// reason: a failed prompt is not a prompt. Best-effort inside
		// MarkPrompted — a prompt that landed is never reported as a failure
		// because its record could not be written — and it is the same
		// read-modify-write on the same file NoteBeadFromPrompt just did,
		// without the launcher lock that dispatch holds, which is the risk
		// class this call site already carries rather than a new one.
		hb.MarkPrompted(name, time.Now())
		// The occupant's evidence verbatim — on herdr the API envelope,
		// which is what this printed before the slot was extracted.
		fmt.Fprintf(out, "%s\n", res.Evidence)
		// ...and last, the read-back the same bead asked for: herdr
		// answers agent_prompted for a prompt it typed and did not submit,
		// so the return value above is not evidence the turn started.
		// AFTER the marks and the result, because it costs a second of
		// waiting for the box to clear and nothing else here may be held
		// behind that. Report only — posse never presses a key to recover,
		// because the key was measured not to work (ConfirmSubmitted).
		if left := hb.ConfirmSubmitted(target); left != "" {
			fmt.Fprintf(out, "warning: %s is still holding %q in its prompt box — it was typed but not submitted; look (posse peek %s)\n",
				name, left, name)
		}

	case "crew":
		// ADR 0008: hand a session to the operator (dispatch skips it) or
		// give it back to the fleet.
		args = need(args, 1, "posse crew <name> [--off]")
		crew := true
		for _, a := range args[1:] {
			if a != "--off" {
				die(posse.Die("unknown flag: %s", a))
			}
			crew = false
		}
		if err := hb.SetCrew(args[0], crew); err != nil {
			die(err)
		}
		if crew {
			fmt.Fprintf(out, "%s is crew (yours) — dispatch skips it\n", args[0])
		} else {
			fmt.Fprintf(out, "%s is fleet — dispatch may use it\n", args[0])
		}

	case "wait":
		args = need(args, 1, "posse wait <name> [--until <state>]... [--timeout <ms>]")
		name := args[0]
		var until []string
		timeout := 0
		rest := args[1:]
		for len(rest) > 0 {
			switch rest[0] {
			case "--until":
				if len(rest) < 2 {
					die(posse.Die("--until needs a state"))
				}
				until = append(until, rest[1])
				rest = rest[2:]
			case "--timeout":
				if len(rest) < 2 || !validCount(rest[1]) {
					die(posse.Die("--timeout needs a value in ms (0 = herdr default)"))
				}
				timeout, _ = strconv.Atoi(rest[1])
				rest = rest[2:]
			default:
				die(posse.Die("unknown flag: %s", rest[0]))
			}
		}
		target, err := hb.AgentTarget(name)
		if err != nil {
			die(err)
		}
		res, err := hb.Mux().Wait(target, until, timeout)
		if err != nil {
			die(err)
		}
		// The occupant's evidence verbatim — on herdr the API envelope,
		// which is what this printed before the slot was extracted.
		fmt.Fprintf(out, "%s\n", res.Evidence)

	case "peek":
		args = need(args, 1, "posse peek <name> [<lines>]")
		// ranger-base-oz39: the third site of ytkl/sknr's dropped Atoi,
		// with the harm inverted. 0 lines means the WHOLE pane (PaneRead
		// tails only when lines > 0), so `posse peek sess 40x` did not
		// under-read — it read everything, silently, where the operator
		// asked for a bounded tail. 0 stays the deliberate escape hatch,
		// as it is for -n and --timeout. Before Resolve, so the argument
		// is named whether or not the session exists.
		lines := 0
		if len(args) > 1 {
			if !validCount(args[1]) {
				die(posse.Die("peek <lines> needs a count (0 = whole pane)"))
			}
			lines, _ = strconv.Atoi(args[1])
		}
		s, err := hb.Resolve(args[0])
		if err != nil {
			// No persona to narrow by, so the notice is the count and the
			// path alone (ranger-base-pfcci).
			die(peekLost(a, err, ""))
		}
		if s.PaneID == "" {
			die(posse.Die("session %s has no recorded pane (created outside posse)", args[0]))
		}
		// s.Seat() and not the pane alone: a rex block is addressed within
		// its session, and Resolve has just answered with both halves
		// (ranger-base-nfc2b, RexMux.hold).
		text, err := hb.Mux().Read(s.Seat(), lines, false)
		if err != nil {
			die(peekLost(a, err, s.Agent))
		}
		fmt.Fprintln(out, text)

	case "ready":
		// Head of the dispatch loop: unblocked work. With --dir, one repo;
		// without, aggregated across the config `beads:` list (else cwd).
		dir, assignee := "", ""
		rest := args
		for len(rest) > 0 {
			switch rest[0] {
			case "--dir":
				if len(rest) < 2 {
					die(posse.Die("--dir needs a path"))
				}
				dir = posse.ExpandTilde(rest[1])
				rest = rest[2:]
			case "--assignee", "--as":
				if len(rest) < 2 {
					die(posse.Die("%s needs a name", rest[0]))
				}
				assignee = rest[1]
				rest = rest[2:]
			default:
				die(posse.Die("unknown flag: %s", rest[0]))
			}
		}
		bd := needBd()
		// verify-after (ADR 0006 §3): the same rule the dispatch pass runs,
		// so an operator looking at ready work sees the verify beads the
		// last round of closes earned.
		verifyDirs := a.BeadsDirs()
		if dir != "" {
			verifyDirs = []string{dir}
		}
		a.VerifyAfter(bd, verifyDirs, out, os.Stderr)
		var issues []posse.RepoIssue
		if dir != "" {
			single, err := bd.Ready(dir, assignee)
			if err != nil {
				die(err)
			}
			for _, is := range single {
				issues = append(issues, posse.RepoIssue{BdIssue: is, Dir: dir})
			}
		} else {
			var failed []error
			issues, failed = bd.ReadyAll(a, assignee)
			// A repo the scan could not read has an unknown queue, not an
			// empty one (rangerhq-llse) — say which, and never print "no
			// ready work" when the scan is why the list is empty.
			for _, err := range failed {
				fmt.Fprintf(os.Stderr, "ready scan failed: %v\n", err)
			}
			if len(issues) == 0 && len(failed) > 0 {
				die(posse.Die("ready scan failed in all %d beads repo(s) — the queue is unknown, not empty", len(failed)))
			}
		}
		// One queue, one order — priority first, across every source
		// (ranger-base-xotg). ReadyAll already hands back an ordered list;
		// this covers --dir, where bd's own order is the query's.
		posse.OrderBeads(issues, false)
		if len(issues) == 0 {
			fmt.Fprintln(out, "no ready work")
			break
		}
		for _, is := range issues {
			who := is.Assignee
			if who == "" {
				who = "unassigned"
			}
			fmt.Fprintf(out, "%-14s p%d  %-12s %-40s %s\n", is.ID, is.Priority, who, is.Title, posse.AbbrevHome(is.Dir))
		}

	case "beads":
		// posse beads check — two independent alarms under one verb
		// (ranger-base-z3s3), each over its own store:
		//
		//   - the bead-loss census (rangerhq-fuom): bd's auto-import
		//     deletes rows from the database on a git-history signal and
		//     logs nothing when it does, so the git census of
		//     .beads/issues.jsonl is the only witness. --record moves what
		//     it finds into .beads/deleted.jsonl, which is the record a
		//     deletion owes and the last copy of the bead itself.
		//   - the pair check (NOTES.md, ranger-base-pkqn): a live read of
		//     the dependency graph in beads.db for a symmetric same-type
		//     pair, the bd 0.49.1 `dep add` landmine that
		//     scripts/verify-bd-dep-safety.sh --gate already answers with
		//     no caller wired up. --record does not touch this one — a
		//     pair is not a deletion, it is pruned instead
		//     (scripts/prune-bd-relates-to.sh).
		//
		// Neither answers the other's question, so neither folds into the
		// other's finding count; both still gate the same exit code, since
		// both are things CI must fail on.
		args = need(args, 1, "posse beads check [--dir <repo>] [--record \"<reason>\"] [--as <who>]")
		if args[0] != "check" {
			die(posse.Die("usage: posse beads check [--dir <repo>] [--record \"<reason>\"] [--as <who>]"))
		}
		dir, reason, who := "", "", os.Getenv("BD_ACTOR")
		rest := args[1:]
		for len(rest) > 0 {
			if len(rest) < 2 {
				die(posse.Die("%s needs a value", rest[0]))
			}
			switch rest[0] {
			case "--dir":
				dir = posse.ExpandTilde(rest[1])
			case "--record":
				reason = rest[1]
			case "--as":
				who = rest[1]
			default:
				die(posse.Die("unknown flag: %s", rest[0]))
			}
			rest = rest[2:]
		}
		bd := needBd()
		dirs := a.BeadsDirs()
		if dir != "" {
			dirs = []string{dir}
		}
		// A configured repo that is not there has an UNKNOWN census, not a
		// clean one (ranger-base-vlrp). The git walk is deliberately quiet
		// where a repo has no census, so a path that does not resolve at all
		// reads exactly like a healthy check — the same shape as the ready
		// scan folding a missing repo into an empty queue (rangerhq-llse).
		unresolved := posse.UnresolvedDirs(dirs)
		for _, err := range unresolved {
			fmt.Fprintf(os.Stderr, "beads census failed: %v\n", err)
		}
		found := 0
		pairsFound := 0
		var pairUnavailable []error
		for _, d := range dirs {
			lost, err := posse.LostBeads(bd, d)
			if err != nil {
				die(err)
			}
			if len(lost) > 0 {
				found += len(lost)
				for _, lb := range lost {
					fmt.Fprintf(out, "%-14s %-12s %-10s dropped %s by %s  %s\n",
						lb.ID, lb.Status, lb.Assignee,
						lb.When.Format("2006-01-02 15:04"), lb.Commit[:min(8, len(lb.Commit))],
						posse.AbbrevHome(d))
					fmt.Fprintf(out, "               %s\n", lb.Title)
				}
				if reason != "" {
					if who == "" {
						who = "operator"
					}
					if err := posse.RecordDeletions(d, reason, who, lost, time.Now()); err != nil {
						die(err)
					}
					// Not necessarily under d: a .beads/redirect puts the
					// ledger in the repo whose git tracks it.
					fmt.Fprintf(out, "recorded %d deletion(s) in %s — commit it\n", len(lost), posse.AbbrevHome(posse.DeletionLedgerPath(d)))
				}
			}

			// The pair check reads beads.db directly rather than git, so a
			// repo LostBeads read fine can still fail here (a WAL-mode db
			// with no live writer and no -shm refuses even a read-only
			// open) — that failure must read as unknown, never as clean
			// (PairCheckUnavailableError, ranger-base-z3s3).
			pairs, err := posse.PairCheck(d)
			if err != nil {
				pairUnavailable = append(pairUnavailable, err)
				fmt.Fprintf(os.Stderr, "pair check failed: %v\n", err)
				continue
			}
			if len(pairs) > 0 {
				pairsFound += len(pairs)
				ids := make([]string, len(pairs))
				for i, p := range pairs {
					ids[i] = p.ID
				}
				fmt.Fprintf(out, "PAIR: %d node(s) sit in a symmetric dependency pair in %s: %s\n",
					len(pairs), posse.AbbrevHome(d), strings.Join(ids, ", "))
			}
		}
		if pairsFound > 0 {
			fmt.Fprintln(out, "  'bd dep add' / 'bd create --deps' onto anything upstream of one of those never returns.")
			fmt.Fprintln(out, "  Prune: scripts/prune-bd-relates-to.sh --apply, then `make verify-bd-no-relate-pairs` to confirm.")
		}
		if found == 0 && len(unresolved) == 0 && pairsFound == 0 && len(pairUnavailable) == 0 {
			fmt.Fprintln(out, "no lost beads: every id git ever carried still resolves")
			fmt.Fprintln(out, "no symmetric dependency pair in the live graph")
			break
		}
		if found == 0 {
			fmt.Fprintf(out, "no lost beads in the %d repo(s) that resolved — %d configured path(s) are not there, so that census is unknown, not clean\n",
				len(dirs)-len(unresolved), len(unresolved))
		}
		switch {
		case len(pairUnavailable) > 0:
			fmt.Fprintf(out, "pair check unknown in %d repo(s) — the live graph could not be read, so that check is unknown, not clean\n", len(pairUnavailable))
		case pairsFound == 0:
			fmt.Fprintln(out, "no symmetric dependency pair in the live graph")
		}
		if reason == "" || len(unresolved) > 0 || pairsFound > 0 || len(pairUnavailable) > 0 {
			// Non-zero so an instance repo can run this in CI, the way
			// `posse agent check` reports PID findings. A census that could
			// not be taken everywhere is not an all-clear either, --record
			// or not: --record owns the losses it found, not the ones it
			// could not go looking for. A pair finding is not owned by
			// --record at all — it has no lost-bead shape for the ledger to
			// carry — so it gates the exit code unconditionally.
			os.Exit(1)
		}

	case "claim", "done":
		// posse claim <id> [--as <persona>] [--dir <repo>] — atomic claim;
		// posse done <id> ... — close. --as sets the bd actor (persona name).
		args = need(args, 1, "posse "+cmd+" <id> [--as <persona>] [--dir <repo>]")
		id := args[0]
		dir, actor := "", ""
		rest := args[1:]
		for len(rest) > 0 {
			switch rest[0] {
			case "--dir":
				if len(rest) < 2 {
					die(posse.Die("--dir needs a path"))
				}
				dir = posse.ExpandTilde(rest[1])
				rest = rest[2:]
			case "--as":
				if len(rest) < 2 {
					die(posse.Die("--as needs a persona name"))
				}
				actor = rest[1]
				rest = rest[2:]
			default:
				die(posse.Die("unknown flag: %s", rest[0]))
			}
		}
		bd := needBd()
		var err error
		verb := "closed"
		if cmd == "claim" {
			var resumed bool
			resumed, err = bd.Claim(dir, id, actor)
			verb = "claimed"
			if resumed {
				verb = "resumed"
			}
		} else {
			err = bd.Close(dir, id, actor)
		}
		if err != nil {
			die(err)
		}
		fmt.Fprintf(out, "%s %s\n", verb, id)

	case "dispatch":
		// One pass of the harness core: route ready beads to personas.
		d := posse.NewDispatcher(a, hb, out)
		// The backend's own diagnostic lines belong to this pass's record,
		// not to a stderr the one process the fleet's passes happen in has
		// on /dev/null (ranger-base-ws20a). Here and not in NewDispatcher
		// because the cockpit shares this same hb with a dispatcher of its
		// own, and before any goroutine of d exists because the pulse clock
		// reads the field it sets — both in RouteBackendWarnings' doc.
		d.RouteBackendWarnings()
		// And the lines that go through no backend at all — a blown git, bd or
		// herdr deadline, a runtime's dropped-key notice, a perm drift, the
		// cwd fallback. Package state with one consumer per process, so the
		// process says once where its stream is (ranger-base-wgzu7). Same two
		// placement reasons as the line above.
		d.RouteProcessNotices()
		dirF, personaF, maxN := "", "", 0
		var watch, watchMax time.Duration
		watchStatus := false
		rest := args
		for len(rest) > 0 {
			switch rest[0] {
			case "--watch-status":
				watchStatus = true
				rest = rest[1:]
			case "--dry-run":
				d.DryRun = true
				rest = rest[1:]
			case "--resume":
				d.Resume = true
				rest = rest[1:]
			case "--runtime":
				if len(rest) < 2 {
					die(posse.Die("--runtime needs a name (claude, codex, grok, bob, or runtimes/<name>.yaml)"))
				}
				if _, err := a.LoadRuntime(rest[1]); err != nil {
					die(err)
				}
				d.Runtime = rest[1]
				rest = rest[2:]
			case "--tier":
				if len(rest) < 2 || !posse.ValidTier(rest[1]) {
					die(posse.Die("--tier needs strong, standard, or fast"))
				}
				d.Tier = rest[1]
				rest = rest[2:]
			case "--allow-degraded":
				d.AllowDegraded = true
				rest = rest[1:]
			case "--no-reap":
				d.NoReap = true
				rest = rest[1:]
			case "--cage":
				if len(rest) < 2 || !posse.ValidCage(rest[1]) {
					die(posse.Die("--cage needs shims, seatbelt, or container"))
				}
				d.Cage = rest[1]
				rest = rest[2:]
			case "--watch":
				if len(rest) < 2 {
					die(posse.Die("--watch needs an interval (30s, 2m, or seconds)"))
				}
				iv, err := posse.ParseInterval(rest[1])
				if err != nil {
					die(err)
				}
				watch = iv
				rest = rest[2:]
			case "--max-interval":
				if len(rest) < 2 {
					die(posse.Die("--max-interval needs an interval"))
				}
				iv, err := posse.ParseInterval(rest[1])
				if err != nil {
					die(err)
				}
				watchMax = iv
				rest = rest[2:]
			case "--dir":
				if len(rest) < 2 {
					die(posse.Die("--dir needs a path"))
				}
				dirF = posse.ExpandTilde(rest[1])
				rest = rest[2:]
			case "--persona":
				if len(rest) < 2 {
					die(posse.Die("--persona needs a name"))
				}
				personaF = rest[1]
				rest = rest[2:]
			case "-n":
				if len(rest) < 2 || !validCount(rest[1]) {
					die(posse.Die("-n needs a count (0 = no cap)"))
				}
				maxN, _ = strconv.Atoi(rest[1])
				rest = rest[2:]
			case "--timeout":
				if len(rest) < 2 || !validCount(rest[1]) {
					die(posse.Die("--timeout needs a value in ms (0 = herdr default)"))
				}
				d.PromptWaitMS, _ = strconv.Atoi(rest[1])
				rest = rest[2:]
			case "--ceiling":
				if len(rest) < 2 {
					die(posse.Die("--ceiling needs an interval (2h, 90m, or seconds)"))
				}
				iv, err := posse.ParseInterval(rest[1])
				if err != nil {
					die(err)
				}
				d.WaitCeiling = iv
				rest = rest[2:]
			default:
				die(posse.Die("unknown flag: %s", rest[0]))
			}
		}
		if watchStatus {
			// The liveness question, asked of the kernel and answered on
			// one line (rangerhq-gir5). Reads no bd, talks to no herdr, and
			// launches nothing — plugin/autostart.sh runs it at every herdr
			// server start, before the fleet is up.
			line, err := posse.WatchStatus(a)
			if err != nil {
				die(err)
			}
			fmt.Fprintln(out, line)
			return
		}
		if !d.Bd.Available() {
			die(posse.Die(posse.NoBdLine))
		}
		if watch > 0 {
			// Continuous passes with quiet-pass backoff; SIGINT/SIGTERM end
			// the loop between passes (a pass in flight finishes first).
			if watchMax == 0 {
				watchMax = 8 * watch
			}
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			passes, err := d.Watch(ctx, dirF, personaF, maxN, watch, watchMax)
			stop()
			if err != nil {
				die(err)
			}
			fmt.Fprintf(out, "watch stopped after %d pass(es)\n", passes)
			return
		}
		n, err := d.Run(dirF, personaF, maxN)
		if err != nil {
			die(err)
		}
		verb := "dispatched"
		if d.DryRun {
			// Not "routable": since ADR 0020 §2 a dry pass walks the seats
			// and benches each one it seats, so the count is what a real
			// pass would fire — a lane's fourth bead is not in it, and
			// calling that number routable would overstate the queue.
			verb = "would be dispatched"
		}
		fmt.Fprintf(out, "%d bead(s) %s\n", n, verb)

	case "systemd":
		// ADR 0080 D5: on a host whose multiplexer is not herdr there is no
		// [[startup]] hook to arm `dispatch --watch`, so the loop is a
		// systemd USER unit — one per RHQ_HOME — ordered behind the
		// multiplexer server's own unit. This renders it; it never enables
		// it, and never runs systemctl at all. Enabling a unit is a change
		// to a deployed system and stays the operator's, so the command
		// prints the lines instead (ADR 0080 D5, and the hard risk line
		// above it).
		//
		// STDOUT IS THE UNIT and stderr is everything about it, so
		// `posse systemd > name.service` is a file. --write is the same
		// render put where systemd reads it, refusing to replace a unit
		// that says something else unless --force says the operator looked.
		{
			write, force := false, false
			for _, f := range args {
				switch f {
				case "--write":
					write = true
				case "--force":
					force = true
				default:
					die(posse.Die("usage: posse systemd [--write] [--force] (unknown argument: %s)", f))
				}
			}
			if force && !write {
				die(posse.Die("posse systemd --force only means something with --write: a render to stdout replaces nothing"))
			}
			if err := a.CmdSystemdUnit(write, force, out, os.Stderr); err != nil {
				die(err)
			}
		}

	case "status":
		// The governance surface as a command (ADR 0029 §2, bead
		// rangerhq-81y0): the same
		// computation the pulse tick and the cockpit's GOVERNANCE block
		// render, printed once and answered with an exit code.
		//
		// It reads the stores DIRECTLY and depends on no loop — a dead watch
		// loop is a condition it reports (G7), never a reason it goes quiet.
		// Non-zero means either "something needs a human" or "the set could
		// not be read": an unreadable store is not an all-clear, the same
		// rule `posse beads check` keeps.
		need(args, 0, "posse status")
		// WHICH posse is answering, before anything it says about the shop
		// (ranger-base-39jnl). Every other line here is a reading taken by
		// this binary, and for ~90 minutes on 2026-09-02 the binary
		// answering on this box was a release three days stale that a brew
		// keg had put ahead of ~/.local/bin on PATH. A status surface that
		// cannot name itself cannot be checked against the promoted set.
		// Printed always, warned only on a disagreement — a box legitimately
		// runs a posse that is not first on PATH.
		posse.ReportPosseBinary(out)
		// …and how far behind its own repo that binary is
		// (ranger-base-z3hx6). The line above says WHICH posse is
		// answering; this one says whether the answer is current. A stale
		// launcher does not fail — it dispatches, merges back and files
		// beads exactly as designed, with the defects its own repo fixed
		// hours ago, and on 2026-09-04 an eight-hour install lag cost four
		// seats re-deriving a verdict two landed commits already held.
		// Printed in every case, including "cannot be counted": an operator
		// who typed a command is owed a sentence, and an abstention
		// rendered as silence reads as an all-clear.
		//
		// Printed in every case, and the governance set below carries the
		// LOUD half — G11, once the count is past `launcher_behind_max:`.
		// The same split as the backup and live-box lines further down, and
		// it was the whole of ranger-base-y13h7: this line said "only
		// installing closes it" for four days while the summary two lines
		// under it said nothing needed a human, because no condition read
		// it. The quiet half still belongs here, because a shop check prints
		// CONDITIONS and "the launcher is the tip of main" is not one — and
		// neither is an abstention, which the set declines to report and
		// this line states out loud.
		//
		// Still a signal and not a remedy: only the operator can install
		// over a binary that is dispatching a live fleet (guardrail 3), and
		// a condition gates nothing — possebinary.go's rule, one line down
		// from where it is stated.
		//
		// Two readings, deliberately. This one counts over the configured
		// checkouts PLUS this process's cwd, so a `posse status` typed
		// inside a posse checkout answers on a box whose `beads:` names
		// none; G11's counts over the configured checkouts alone, because
		// the condition is about the fleet this instance dispatches
		// (govern.go lag()). On a box whose `beads:` names a posse checkout
		// — which is the configuration this row exists for — they are the
		// same reading.
		fmt.Fprintln(out, a.Launcher().Line())
		set, failed := posse.ShopCheck(posse.StatusInputs(a, hb, os.Stderr))
		fmt.Fprintf(out, "shop check · %s · %s\n", posse.GovSummary(set), posse.AbbrevHome(a.Home))
		// The shop pulse, on the header and in place of any raw open count
		// (ranger-base-dwlb1, operator ruling 2026-09-02). One rendering,
		// shared with the watch log and the cockpit (beadpulse.go), so the
		// three surfaces cannot report different arithmetic. Its own line
		// for the backup line's reason: a shop check prints CONDITIONS, and
		// "86 closed today, 71 P2 open" is not one — it is the standing
		// reading the conditions are judged against.
		pulse, pulseFailed := a.ReadBeadPulse(posse.NewBd(), time.Now())
		for _, ln := range posse.PulseFailureLines(pulseFailed) {
			fmt.Fprintf(out, "%s\n", ln)
		}
		fmt.Fprintf(out, "shop pulse · %s\n", pulse.Line())
		// The backup's age, always, on an instance that has asked for
		// backups at all (ADR 0036 §6, bead ranger-base-a0ln0). The
		// governance set below carries the LOUD half — a carry-over row
		// when it is past `backup_max_age:` — and this line carries the
		// quiet half, which the set by design does not: a shop check
		// prints conditions, and "the backup is 3h old" is not one. An
		// instance with no backup key and no archive prints nothing, the
		// same inertness rule the credential column keeps.
		if f := a.BackupFreshness(time.Now(), os.Stderr); f.Armed {
			fmt.Fprintf(out, "%s\n", f.Line())
		}
		// The live-box verdict and its AGE, always, on an instance that runs
		// the control at all (bead ranger-base-jj2ax). Same split as the
		// backup line one line up and for the same reason: the governance
		// set below carries the LOUD half — G10, when the verdict is stale,
		// red or measured nothing — and this carries the quiet half, which
		// the set by design does not. Without it a clean box and a box
		// nothing is checking print the same thing, which is the silence
		// this row exists to end.
		if vb := a.VerifyBoxFreshness(time.Now(), os.Stderr); vb.Armed {
			fmt.Fprintf(out, "%s\n", vb.Line())
		}
		// How old the reading the shop is ruling on is, when that is past
		// `plan_usage_stale_after:` (ranger-base-lpoui). The governance set
		// below carries the PARK — G5, once the blind clock is past
		// `plan_guard_blind_max:` — and it says how long the guard has been
		// blind; what it has never said is what the last reading WAS and
		// when it was taken, which is the number the headroom rule is
		// deciding park-vs-degrade on. Its own line for the backup line's
		// reason: a shop check prints conditions, and this is a fact about
		// the one the conditions are computed from. Files only — no
		// request, so `posse status` never adds to a 429 storm it is
		// reporting.
		if st := a.PlanStaleness("status", time.Now(), os.Stderr); st.Stale {
			fmt.Fprintf(out, "%s\n", st.Line())
		}
		// …and the other reason that reading may be old: the operator muted
		// the meter (`plan_usage_quiet:`, ranger-base-4rfw1). Mutually
		// exclusive with the line above, which is gated on the same flag —
		// a quiet meter has no headroom rule ruling on anything, so "BLIND"
		// would name a rule that is not running. Said here for the same
		// reason that one is: the flag disarms a brake the operator asked
		// for, and a mute nobody can see is the thing this shop check
		// exists to end. Files only, no request.
		if line := a.PlanQuietLine("status", time.Now()); line != "" {
			fmt.Fprintf(out, "%s\n", line)
		}
		// Whether the load guard's KILL arm is armed on this box
		// (ranger-base-p6yrb). Same split and same reason as the mute one
		// line up: a config flip arms a destructive, irreversible act —
		// TERM then KILL to leaked gate-shell children chosen by a
		// predicate — and before this row the arm's only voice was the
		// load-guard line, which speaks solely on a load-skipped pass that
		// also found a leak. So an armed box and a disarmed one read
		// identically on every healthy pass, and the only answer to "could
		// that arm have fired" was loadguardkill.go's header, which said
		// SHIPPED OFF on a box running `load_guard_kill: true`. Silent on
		// the shipped default, loud on the two states that are not it
		// (armed, and a typo that leaves it OFF while the operator thinks
		// otherwise). A reading, not a condition: it joins no governance
		// set and moves no exit code. Files only, no fork.
		if line := a.LoadGuardKillLine(); line != "" {
			fmt.Fprintf(out, "%s\n", line)
		}
		// A second bd store sitting beside a redirect in a configured
		// `beads:` tree (ADR 0012 D3, secondstore.go, ranger-base-dj3k2).
		// The same bytes the watch pass preamble prints, so one grep finds
		// both.
		//
		// A reading, not a condition, on the launcher-lag line's rule
		// above: it does not join the governance set below and does not
		// move this command's exit code. D3's exit hatch is two config
		// lines and one `rm` an operator types, and posse deleting a
		// database nobody asked it to delete would be a worse incident
		// than the stale graph this names. Silent on a clean sweep, like
		// the backup and plan lines above: one store of record is the
		// designed state and a line about it every time is furniture.
		a.ReportSecondStores(out)
		posse.GovReport(out, set, failed)
		if len(set) > 0 || len(failed) > 0 {
			os.Exit(1)
		}

	case "backup":
		// `posse backup` — the store of record's backup is a harness verb
		// (ADR 0036; build bead ranger-base-a0ln0, under the operator's
		// 2026-09-01 sub-ruling on ranger-base-ay3dr).
		//
		// Three forms, and the bare one is the whole duty: build an archive,
		// read it back, publish it only if it verified, then prune. There is
		// no --no-verify: an archive nobody has opened is the predecessor's
		// measured failure mode, and the verify is the cheap half.
		//
		// Every destination is on-box and there is no flag that changes
		// that — `--to` picks WHICH on-box directory, and CheckBackupTarget
		// refuses a URL, an scp-style host:path, a UNC path, and anything
		// the kernel does not report as a local volume (ADR 0036 §3).
		sub := ""
		if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
			sub, args = args[0], args[1:]
		}
		switch sub {
		case "", "status", "verify":
		default:
			die(posse.Die("posse backup [--to <dir>] | posse backup status | posse backup verify [--archive <path>]"))
		}
		to, archive := "", ""
		rest := args
		for len(rest) > 0 {
			switch {
			// -h/--help, on every form, exiting 0 (ranger-base-cse63).
			// This verb takes no <name>, so it never reached need()'s
			// reading of a leading flag (main.go's `-h / --help` rule) and
			// fell through to the one-line grammar below with exit 1 —
			// asking for help was an error, and the answer carried none of
			// the keys. Read here rather than before `sub`, so `--to
			// --help` still names a directory and only a -h/--help in a
			// FLAG position answers.
			//
			// The ANSWER is catalogHelp's, asked for the path this arm is
			// on (ranger-base-xqtn0). catalogHelp reads the argument after
			// the longest literal catalog path, so a help flag sitting
			// behind a flag PAIR — `backup verify --archive <p> --help` —
			// is not a help request to it and arrives here instead; when
			// this arm answered backupHelp() directly, that form printed
			// the whole block where `backup verify --help` printed the
			// verify entry, and the same question had two answers
			// depending on argument order. Going back through catalogHelp
			// keeps ONE reading: `backup` widens to backupHelp() via
			// verbOwnHelp, and a sub-verb answers with its own entry,
			// whichever order the flags came in.
			case rest[0] == "-h" || rest[0] == "--help":
				path := []string{"backup"}
				if sub != "" {
					path = append(path, sub)
				}
				block, ok := catalogHelp(append(path, "--help"))
				if !ok {
					// A sub-verb the catalog has stopped naming: the
					// verb's own block is still an answer, and exit 0 is
					// the claim cse63 bought.
					block = backupHelp()
				}
				fmt.Fprint(out, block)
				os.Exit(0)
			case rest[0] == "--to" && len(rest) > 1 && sub == "":
				to, rest = rest[1], rest[2:]
			case rest[0] == "--archive" && len(rest) > 1 && sub == "verify":
				archive, rest = rest[1], rest[2:]
			default:
				die(posse.Die("posse backup [--to <dir>] | posse backup status | posse backup verify [--archive <path>]"))
			}
		}
		switch sub {
		case "status":
			// Reads the archive directory and nothing else: the published
			// files ARE the freshness store (ADR 0036 §6 — one fact, one
			// owner), because an archive is only named after it verifies.
			f := a.BackupFreshness(time.Now(), os.Stderr)
			fmt.Fprintf(out, "%s\n", f.Line())
			// The clock, always (ADR 0036 §4, bead ranger-base-zv3y6). An
			// operator reading a stale age needs to know whether anything
			// was ever supposed to write one, and "no schedule" is an
			// answer, not an omission.
			fmt.Fprintf(out, "%s\n", a.BackupScheduleLine())
			if !f.Armed {
				fmt.Fprintf(out, "  no backup key in %s and no archive on box — nothing is armed\n", posse.AbbrevHome(a.ConfigPath))
			}
			// Non-zero for on-box staleness only, which is the one fact
			// this verb enforces.
			if f.Err != nil || f.Stale {
				os.Exit(1)
			}
		case "verify":
			p := archive
			if p == "" {
				f := a.BackupFreshness(time.Now(), os.Stderr)
				if f.Newest == "" {
					// Newest is the newest DATABLE archive (ADR 0036 §6,
					// bead ranger-base-rgv61), so an empty directory and a
					// directory of future-stamped files both land here and
					// must not read the same: the second one has files, and
					// `--archive` is how an operator opens one anyway.
					if f.Future > 0 {
						die(posse.Die("no datable archive to verify in %s — %s; name one with --archive", posse.AbbrevHome(f.Dir), f.FutureClause()))
					}
					die(posse.Die("no archive to verify in %s", posse.AbbrevHome(f.Dir)))
				}
				p = filepath.Join(f.Dir, f.Newest)
			}
			man, err := posse.VerifyBackup(posse.ExpandTilde(p))
			if err != nil {
				die(err)
			}
			fmt.Fprintf(out, "%s · verified · %d files · taken %s from %s\n",
				posse.AbbrevHome(p), len(man.Members), man.CreatedAt, man.QueueRepo)
		default:
			res, err := a.RunBackup(posse.BackupOpts{Dir: to, Out: out})
			if errors.Is(err, posse.ErrBackupTool) {
				// ADR 0036 §2 gives the missing-tool case its own exit: a
				// backup that never started is not a backup that failed,
				// and a caller looping over boxes needs to tell them apart.
				fmt.Fprintf(os.Stderr, "posse: %v\n", err)
				os.Exit(2)
			}
			if err != nil {
				die(err)
			}
			_ = res
		}

	case "pause":
		// PAUSE (ADR 0029 §3, bead rangerhq-a2g6): stop dispatching until
		// told otherwise. The why is mandatory — it is what every declining
		// pass prints, and the file shape is what makes "pauses with a
		// recorded why: 100%" a metric rather than a hope.
		//
		// Arguments are joined, so both `posse pause "why"` and an unquoted
		// why work. A stop is typed in a hurry, and a shell quoting slip is
		// not a reason for the shop to keep spending.
		args = need(args, 1, `posse pause "<why>"   (the why is mandatory: every declining pass prints it)`)
		by, err := posse.PauseActor(a)
		if err != nil {
			die(err)
		}
		// A second pause keeps the first. Overwriting would move `at:`
		// forward and lose the reason the shop actually stopped for, and the
		// intent — dispatch stops — is already in force.
		if p := posse.ReadPause(posse.PausePath(a)); p.Present {
			fmt.Fprintf(out, "already %s — the standing pause is kept (`posse resume` first to change it)\n", posse.PauseLine(p))
			break
		}
		p, err := posse.WritePause(a, by, strings.Join(args, " "), time.Now(), os.Stderr)
		if err != nil {
			die(err)
		}
		fmt.Fprintf(out, "%s\n", posse.PauseLine(p))
		fmt.Fprintf(out, "dispatch declines every pass until `posse resume`; the pulse keeps ticking and each pass still reaps, lands and files verify beads — a paused shop still escalates\n")

	case "resume":
		// The other half. Idempotent: resuming a shop that is not paused is
		// not an error, because an off switch that can fail is one more thing
		// to get right while the shop is stopped.
		need(args, 0, "posse resume")
		by, err := posse.PauseActor(a)
		if err != nil {
			die(err)
		}
		p, err := posse.ClearPause(a)
		if err != nil {
			die(err)
		}
		if !p.Present {
			fmt.Fprintln(out, "not paused — nothing to resume")
			break
		}
		fmt.Fprintf(out, "resumed by %s · lifted a pause%s; the next pass dispatches\n", by, posse.PauseClause(p))

	case "freeze":
		// FREEZE (ADR 0102 D1-D2, bead ranger-base-miei8): a SCOPED pause.
		// Pause stops the shop; a freeze stops the beads under one label and
		// the beads filed one hop from them. Everything about the arm is
		// `pause`'s, deliberately — same authority, same mandatory why, same
		// "a second one keeps the first".
		//
		// Bare `posse freeze` lists what is in force. That is why the arity
		// is settled by hand instead of `need(args, 2, ...)`: a verb whose
		// no-argument form is a LISTING cannot have its no-argument form die
		// with a usage line.
		args, helpAsked := argLead(args)
		if helpAsked {
			// Unreachable while the catalog names `freeze` (catalogHelp runs
			// ahead of the switch); kept for the reason need() keeps its own
			// copy — the catalog is prose, and a verb that lost its entry
			// would otherwise take '--help' as its label.
			fmt.Fprintf(out, "usage: %s\n", freezeUsage)
			break
		}
		if len(args) == 0 {
			fs := posse.ReadFreezes(a)
			if len(fs) == 0 {
				fmt.Fprintln(out, "nothing frozen")
				break
			}
			// D1's count, landed with the gate (ranger-base-6moz5). It IS
			// the D3 one-hop predicate and is asked of the predicate rather
			// than derived here, so the number the listing prints and the
			// number dispatch holds to cannot disagree (FreezeOpenCounts,
			// freezegate.go).
			//
			// `ok` is false when ANY configured store could not be read: a
			// count over a store that did not answer is an undercount
			// dressed as a number, and FreezeListLines' own contract is to
			// print the freeze without one rather than print a wrong one.
			counts, ok := posse.FreezeOpenCounts(a, posse.NewBd(), a.BeadsDirs())
			var count func(string) (int, bool)
			if ok {
				count = func(label string) (int, bool) { n, seen := counts[label]; return n, seen }
			}
			for _, line := range posse.FreezeListLines(fs, count) {
				fmt.Fprintf(out, "%s\n", line)
			}
			if !ok {
				fmt.Fprintf(out, "(no bead counts: a configured beads store could not be read — the freezes above are in force either way)\n")
			}
			fmt.Fprintf(out, "`posse thaw <label>` lifts one; a thaw leaves the labels on the beads\n")
			break
		}
		if len(args) < 2 {
			die(posse.Die("usage: %s", freezeUsage))
		}
		label := args[0]
		by, err := posse.PauseActor(a)
		if err != nil {
			die(err)
		}
		// A second freeze on the same label keeps the first, for `pause`'s
		// reason: overwriting would move `at:` forward and lose the reason
		// the work actually stopped, and the intent is already in force.
		if f := posse.ReadFreeze(a, label); f.Present {
			fmt.Fprintf(out, "already %s — the standing freeze is kept (`posse thaw %s` first to change it)\n", posse.FreezeLine(f), label)
			break
		}
		// The why is the rest of argv joined, as `pause` joins it: a stop is
		// typed in a hurry and a shell quoting slip is not a reason for the
		// shop to keep spending.
		f, err := posse.WriteFreeze(a, by, label, strings.Join(args[1:], " "), time.Now(), os.Stderr)
		if err != nil {
			die(err)
		}
		fmt.Fprintf(out, "%s\n", posse.FreezeLine(f))
		// WHAT IT NOW HOLDS. The store slice (ranger-base-miei8) printed
		// "dispatch does not read a freeze yet" here and asked whoever landed
		// the gate to replace it with what dispatch actually does, which is
		// this: ranger-base-6moz5 landed D3 and D5's gate, so the next pass
		// holds a bead carrying this label and a bead filed discovered-from
		// one. The sentence stays specific about the ONE HOP, because that
		// bound is the measurement the ADR rests on and an operator who reads
		// "inherited" as "transitive" will arm the freeze on the wrong bead.
		fmt.Fprintf(out, "recorded — the next dispatch pass holds every bead carrying %s, and every bead filed discovered-from one (one hop, never transitive — ADR 0102 D3)\n", f.Label)
		fmt.Fprintf(out, "seats already running keep running, as they do under a pause; arming the scope is still a one-time labelling judgment (ADR 0102, Consequences)\n")
		fmt.Fprintf(out, "`posse thaw %s` lifts it; a thaw leaves the labels on the beads\n", f.Label)

	case "thaw":
		// The other half, and the whole undo (D1). Idempotent for `resume`'s
		// reason: an off switch that can fail is one more thing to get right
		// while the work is stopped.
		args = need(args, 1, "posse thaw <label>")
		by, err := posse.PauseActor(a)
		if err != nil {
			die(err)
		}
		f, err := posse.ClearFreeze(a, args[0])
		if err != nil {
			die(err)
		}
		if !f.Present {
			fmt.Fprintf(out, "not frozen: %s — nothing to thaw\n", args[0])
			break
		}
		fmt.Fprintf(out, "thawed %s by %s · lifted a freeze%s\n", f.Label, by, posse.FreezeClause(f))
		fmt.Fprintf(out, "the %s labels stay on the beads — they route nothing, and they show afterwards what was frozen\n", f.Label)

	case "pulse":
		// THE PULSE'S PRIMARY CHANNEL (ADR 0093 D1/D3, ranger-base-cgr1h).
		// The coordinator arms this as a background command and its runtime
		// re-invokes the session when the command exits, so a delivery is an
		// exit and not a keystroke — nothing is written to the pane's input,
		// which is what ends the splice class by construction.
		//
		// The verb takes no session, no persona and no backend: it reads one
		// text file under state/ and holds one lock. That is why `hb` does
		// not appear in this arm, and pulsewaitpane_qa_test.go is the census
		// that keeps it that way.
		args = need(args, 1, "posse pulse wait [--after <seq>]")
		switch args[0] {
		case "wait":
			after := 0
			rest := args[1:]
			for i := 0; i < len(rest); i++ {
				switch rest[i] {
				case "--after":
					// validCount, not a dropped strconv error: the five
					// flags rangerhq-ytkl found all read bad input as 0, and
					// 0 here is the deliberate cold start — "give me
					// whatever the feed is keeping" — so a typo'd cursor
					// that silently became 0 would replay the backlog and
					// look like a delivery.
					if i+1 >= len(rest) || !validCount(rest[i+1]) {
						die(posse.Die("posse pulse wait --after <seq>   (a non-negative sequence number; omit it for whatever the feed keeps)"))
					}
					after, _ = strconv.Atoi(rest[i+1])
					i++
				default:
					die(posse.Die("posse pulse wait: unknown argument %q", rest[i]))
				}
			}
			// SIGINT/SIGTERM end the wait cleanly — the runtime takes its
			// background commands down with the session, and that is not a
			// failure of the waiter's.
			ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
			err := posse.PulseWait(ctx, a, posse.PulseWaitOptions{After: after}, out)
			stop()
			if err != nil {
				die(err)
			}
		default:
			die(posse.Die("posse pulse wait [--after <seq>]"))
		}

	case "cockpit":
		if err := runCockpit(a, hb, out); err != nil {
			die(err)
		}

	case "envs":
		for _, n := range a.ListEnvSets() {
			vars, _ := a.EnvSetVars(n)
			keys := make([]string, 0, len(vars))
			for _, v := range vars {
				keys = append(keys, v.Key) // names only — never values
			}
			fmt.Fprintf(out, "%s  (%s)\n", n, joinComma(keys))
		}

	case "env":
		// Env-set management: files edited in $EDITOR, never echoed.
		args = need(args, 2, "posse env <edit|rm> <name>   (edit creates if missing)")
		sub, name := args[0], args[1]
		switch sub {
		case "edit", "new":
			if !posse.ValidName(name) {
				die(posse.Die("bad env set name '%s'", name))
			}
			p, err := a.EnsureEnvSet(name)
			if err != nil {
				die(err)
			}
			if err := execEditor(p); err != nil {
				die(err)
			}
		case "rm", "delete":
			if err := a.DeleteEnvSet(name); err != nil {
				die(err)
			}
			fmt.Fprintf(out, "deleted env set %s\n", name)
		default:
			die(posse.Die("usage: posse env <edit|rm> <name>"))
		}

	case "memory", "orders":
		// Persona-private memory: open the persona's ORDERS.md in $EDITOR.
		args = need(args, 1, "posse memory <persona>")
		ag, err := a.LoadAgent(args[0])
		if err != nil {
			die(err)
		}
		if err := ag.EnsureMemoryDir(); err != nil {
			die(err)
		}
		if err := execEditor(ag.MemoryDir + "/ORDERS.md"); err != nil {
			die(err)
		}

	case "agent":
		// Persona files: `agent new` scaffolds the PID shape (ADR 0001) and
		// opens it in $EDITOR; `agent edit` opens an existing one.
		args = need(args, 1, "posse agent <new|edit|check> <name>   (check: --all lints every persona)")
		sub := args[0]
		name := ""
		if len(args) > 1 {
			name = args[1]
		}
		switch sub {
		case "check":
			// Lint PIDs against the ADR 0001 contract; non-zero on findings
			// so an instance repo can run it in CI.
			names := []string{name}
			if name == "" || name == "--all" {
				names = a.ListAgents()
			}
			findings := 0
			for _, n := range names {
				fs, ws, err := a.CheckAgent(n)
				if err != nil {
					die(err)
				}
				for _, f := range fs {
					fmt.Fprintf(out, "%s: %s\n", n, f)
				}
				for _, w := range ws {
					fmt.Fprintf(out, "%s: warning: %s\n", n, w)
				}
				findings += len(fs)
			}
			if findings > 0 {
				fmt.Fprintf(out, "%d finding(s) in %d persona(s)\n", findings, len(names))
				os.Exit(1)
			}
			fmt.Fprintf(out, "%d persona(s) match the PID contract\n", len(names))
		case "new", "edit":
			args = need(args, 2, "posse agent <new|edit> <name>")
			var p string
			var err error
			if sub == "new" {
				p, err = a.ScaffoldAgent(name)
			} else {
				var ag *posse.AgentFile
				ag, err = a.LoadAgent(name)
				if ag != nil {
					p = ag.Path
				}
			}
			if err != nil {
				die(err)
			}
			if err := execEditor(p); err != nil {
				die(err)
			}
		default:
			die(posse.Die("usage: posse agent <new|edit|check> <name>"))
		}

	case "cost":
		// API-equivalent spend per bead from every registered cost provider's
		// transcripts (ADR 0003 §4, ADR 0012 D4) — read-only; a runtime with
		// no adapter is reported as uncounted, never as zero.
		o, err := parseCostFlags(args)
		if err != nil {
			die(err)
		}
		if o.plan {
			// The windows on their own (rangerhq-p3z): the reading a fleet
			// persona or a guard actually wants, without the transcript
			// scan that the rest of this command is. Same shared snapshot
			// and the same TTL as the footer below — asking this way costs
			// the endpoint nothing extra.
			//
			// Unlike the footer, this one is not allowed to be silent: the
			// reading IS the output, so an unreadable one is a failed
			// command, not an empty line. The errors are generic by
			// construction (planusage.go) — they never quote the token.
			line, err := a.PlanCache("cost").Line(a.PlanUsageTTL(os.Stderr))
			if err == nil {
				fmt.Fprintln(out, line)
			}
			// codex's own on-disk meter, when this box has a reading of it
			// (ADR 0034 D3) — always with its age, because the file only
			// moves when codex takes a turn HERE and an hours-old hint is
			// the normal state. No reading, no line: absence of codex use is
			// not a fact worth a row.
			//
			// Printed independently of the guard's reading above, in both
			// directions: it is not gated on that read succeeding (the hint
			// has its own store and its own failure, and suppressing a fact
			// this command HAS because of one it does not is the way to show
			// an operator less than the box knows), and it does not rescue
			// the exit status when that read failed. --plan's contract is
			// the guard's reading, unchanged: unreadable is still a failed
			// command, because a caller that greps this for the guard's
			// number must not get a zero exit and a codex line instead.
			if seg := posse.ReadCodexPlanHint().Segment(time.Now()); seg != "" {
				fmt.Fprintln(out, seg)
			}
			if err != nil {
				die(err)
			}
			break
		}
		rep := posse.ScanCosts(o.project, o.since)
		// Dial E's caps, for the footer: what the numbers above are measured
		// against (rangerhq-25p). Reading them here never enforces anything.
		rep.PassCap, rep.DayCap = a.BudgetCaps(os.Stderr)
		if bd := posse.NewBd(); bd.Available() {
			rep.AttributePersonas(a, bd)
		}
		rep.CountUncounted(hb)
		rep.Print(out)
		// The plan's own rate windows (rangerhq-jgm) — the constraint the
		// dollars above are a proxy for. Current reading only, no history;
		// silent when the credential or endpoint is unreadable.
		// Through the shared cache (rangerhq-tdy8) — `posse cost` in a loop
		// is one of the three pollers that made the endpoint 429. A reading
		// a few minutes old is still the reading; say its age when it has
		// one, so the number is never presented as newer than it is.
		if line, err := a.PlanCache("cost").Line(a.PlanUsageTTL(os.Stderr)); err == nil {
			fmt.Fprintf(out, "%s (the plan's own rate limits — the real budget; dollars above are API-equivalent)\n", line)
		}

	case "scorecard":
		// Per-persona outcome metrics from bd data — read-only.
		if len(args) >= 1 && args[0] == "--catalog" {
			// The derived metric catalog (ADR 0001 amendment): a vocabulary
			// check over the PIDs, so it needs no bd.
			if err := a.MetricCatalogReport(out); err != nil {
				die(err)
			}
			break
		}
		persona := ""
		if len(args) >= 2 && args[0] == "--persona" {
			persona = args[1]
		} else if len(args) == 1 {
			persona = args[0]
		}
		if !posse.NewBd().Available() {
			die(posse.Die(posse.NoBdLine))
		}
		if err := a.Scorecard(posse.NewBd(), out, persona, time.Now()); err != nil {
			die(err)
		}

	case "agents":
		for _, n := range a.ListAgents() {
			if ag, err := a.LoadAgent(n); err == nil {
				// The tier half is the display tier (ADR 0013 §6): this
				// listing is where an operator reads what a PID runs at,
				// and `[grok/strong]` claimed a mapping grok does not have.
				rn := a.ResolveRuntime("", ag)
				fmt.Fprintf(out, "🎭 %s  %s  [%s/%s]\n", n, ag.Description, rn, a.DisplayTier(rn, a.ResolveTier("", ag)))
			}
		}

	case "gates":
		// Inspect a persona's L1 gates (shims rendered from its deny: and
		// the refusals log — state, not memory), or install the L3 hook.
		args = need(args, 1, "posse gates <persona> | posse gates install-hooks [dir...] [--chain] | posse gates managed-hooks [dir] | posse gates render-probe [dir] | posse gates adr-census [files...] | posse gates wrap <persona> -- <cmd> | posse gates bd-line -- <bd argv> | posse gates bd-write --real <bd> -- <bd argv> | posse gates vuln-private-scan [--message] | posse gates push-scan <remote>")
		// The inner command of a container launch (ADR 0002 §3,
		// rangerhq-6so): rendered onto the engine's line by the host and run
		// by the image's own Linux posse, never typed by hand. It renders
		// gates/<persona>/ against the image's PATH and shell and becomes the
		// runtime behind them, so on success it does not return.
		if args[0] == "wrap" {
			// Not `die(RunGatesWrap(…))`: die() exits whatever it is handed,
			// and --probe returns nil on purpose — that nil is the answer the
			// host's parity check reads.
			if err := posse.RunGatesWrap(args[1:], out); err != nil {
				die(err)
			}
			return
		}
		if args[0] == "bd-line" {
			// ADR 0072 D2 — called by the bd shim's own arm, never typed by
			// hand: refused is this call's exit code, never a reason to
			// die() and print a second message over the one RunGatesBdLine
			// already wrote to stderr.
			refused, berr := posse.RunGatesBdLine(args[1:], os.Stderr)
			if berr != nil {
				die(berr)
			}
			if refused {
				os.Exit(1)
			}
			return
		}
		if args[0] == "bd-write" {
			// ADR 0073 D2 — the bd shim's write-verb tail, never typed by
			// hand: on success this call has already become bd (syscall.Exec
			// never returns here), so only a refusal or a usage error comes
			// back. refused is this call's exit code, for the same reason
			// bd-line's is above.
			refused, werr := posse.RunGatesBdWrite(args[1:], os.Stderr)
			if werr != nil {
				die(werr)
			}
			if refused {
				os.Exit(1)
			}
			return
		}
		if args[0] == "vuln-private-scan" {
			// ADR 0024 D2 check 4 (ranger-base-ihp7y) — called by the
			// commit-guard hook's own shell arm, never typed by hand:
			// stdin is the staged markdown additions or the cleaned
			// commit message, and what was PRINTED is the finding
			// (RunGatesVulnPrivateScan's own doc comment: "empty output is
			// a clean scan").
			//
			// THE EXIT CODE IS PART OF THE CONTRACT SINCE
			// ranger-base-hegka, and this comment said the shell never read
			// it while that was true. It does now, and only to tell "found
			// nothing" from "could not look": a hit is nonzero WITH lines on
			// stdout, a clean scan is zero with none, and anything that
			// could not look at all — this binary absent, a session gate
			// refusing the verb, a panic — is nonzero with none, which the
			// hook says out loud instead of reading as clean
			// (posse_vp_skipped, gates.go). So the three pairs must stay
			// distinct: never exit nonzero on a clean scan, and never exit
			// zero on a hit. A bd that cannot be reached is deliberately
			// NOT in the third class — that fail-open is decided in Go,
			// where it can be reasoned about, and answers 0 with no hit.
			//
			// `--message` says the text is the commit MESSAGE and not the
			// staged diff's added lines (ranger-base-gi6ge): a `+` is a
			// diff marker in the one and a markdown bullet in the other,
			// and only the caller can tell them apart. NO FLAG IS THE
			// CONTENT ARM, which is VulnPrivateArm's own zero and for the
			// reason given there — an installed hook older than this
			// binary passes nothing, and that window must behave as the
			// tree behaved before, never lose the arm that was right.
			arm := posse.VulnPrivateContentArm
			for _, a := range args[1:] {
				if a != "--message" {
					die(posse.Die("posse gates vuln-private-scan: unknown argument %q (the only one is --message)", a))
				}
				arm = posse.VulnPrivateMessageArm
			}
			if posse.RunGatesVulnPrivateScan(posse.NewBd(), ".", arm, os.Stdin, out) {
				os.Exit(1)
			}
			return
		}
		if args[0] == "push-scan" {
			// ranger-base-i4c9y — PrePushHook's credential judge, called by
			// the hook with git's ref list on stdin and the hook's $1, never
			// typed by hand. Exit 1 WITH stdout is a refusal; exit 0 is a
			// pass (an override's notice goes to stderr); a usage error
			// dies with nothing on stdout, which the hook reads as "could
			// not look" and says so (RunGatesPushScan's doc).
			if len(args) != 2 {
				die(posse.Die("usage: posse gates push-scan <remote> (git's pre-push $1; the ref list on stdin)"))
			}
			if posse.RunGatesPushScan(".", args[1], os.Getenv(posse.PushCredentialOverrideEnv), os.Stdin, out, os.Stderr) {
				os.Exit(1)
			}
			return
		}
		if args[0] == "adr-census" {
			// ADR 0051's audit, and the ONLY place that ADR is enforced:
			// the commit-time arm that once shared this predicate was
			// removed by operator ruling 2026-09-05 (ranger-base-bp0yj), so
			// this is something an operator or a reviewer asks for rather
			// than a wall a commit walks into. Exit 1 is the census's own
			// verdict — at least one REFUSE line — and the summary line has
			// already said how many it judged, so a 0 over a pruned object
			// store reads as "judged 0" rather than as clean. A clean census
			// is not a landing claim either; that is ADR 0006's block.
			refused, err := posse.RunAdrCensus(".", args[1:], out, os.Stderr)
			if err != nil {
				die(err)
			}
			if refused {
				os.Exit(1)
			}
			return
		}
		// ADR 0052 D1's classification, asked and answered without writing
		// anything — the read-only half of install-hooks' first act. It exists
		// because a caller that is not the installer needs the same verdict:
		// `scripts/verify-hook-freshness.sh` has to skip a managed repo rather
		// than measure the dead copy in its `.git/hooks` (ranger-base-1se2l),
		// and the three legs of managedHooksDir are not a thing a shell script
		// should carry a second implementation of.
		//
		// Exit code IS the answer, so a script can branch on it without
		// parsing: 0 managed, 1 not. Both arms print, because a human typing
		// this wants the verdict in words either way.
		if args[0] == "managed-hooks" {
			dir := "."
			if len(args) > 1 {
				dir = posse.ExpandTilde(args[1])
			}
			// Named absolutely in the report: the default is "." and
			// "not managed: .'s own hook dispatch path" tells a reader
			// nothing about which repo answered.
			if abs, aerr := filepath.Abs(dir); aerr == nil {
				dir = abs
			}
			line, managed := posse.ManagedHooksPath(dir)
			if !managed {
				fmt.Fprintf(out, "not managed: posse's wall belongs at %s's own hook dispatch path\n", posse.AbbrevHome(dir))
				os.Exit(1)
			}
			fmt.Fprintln(out, line)
			return
		}
		// ADR 0092 D4 amendment 3 (ranger-base-apf87) — ADR 0023's BEHAVIOUR
		// half alone, asked of this binary's own renders and of nothing on
		// disk. Read-only: no hook is written, no dispatch path is read, and
		// the only writes are in one private temp dir this call removes.
		//
		// `posse upgrade` runs it through BOTH binaries around the swap, so
		// it must stay in the binary: the OLD binary's code is what calls
		// it, and a release that dropped it would make every later upgrade
		// read "not asked" and demand a 0 from a verb that is gone. The pin
		// is TestQAGatesRenderProbeVerbIsInTheBinary.
		//
		// die() is not used for the verdict: 0/1/2 are all answers this verb
		// gives on purpose, and die() prints a second message over the line
		// RunGatesRenderProbe already wrote.
		if args[0] == "render-probe" {
			dir := ""
			if len(args) > 1 {
				dir = posse.ExpandTilde(args[1])
				if abs, aerr := filepath.Abs(dir); aerr == nil {
					dir = abs
				}
			}
			os.Exit(a.RunGatesRenderProbe(dir, out))
		}
		if args[0] == "install-hooks" {
			chain := false
			var dirs []string
			for _, a2 := range args[1:] {
				if a2 == "--chain" {
					chain = true
					continue
				}
				// EVERY positional is a target (ranger-base-jamt2). This
				// loop used to assign `dir`, so N repos installed into the
				// LAST one and said nothing about the rest: MEASURED
				// 2026-11-08 on this box, a brace expansion over FOUR of
				// this instance's repos — the form the coordinator had been
				// handing the operator for weeks, and which the shell
				// expands to four arguments — printed the LAST repo's two
				// install lines and exited 0 with the other three repos'
				// walls untouched (mtimes unchanged, and one of their ADR
				// 0029 G12 stale rows still standing). A silent
				// partial install of the commit wall is the worst shape this
				// command has: the operator reads exit 0 and two installed
				// lines and stops looking.
				//
				// A flag that is not --chain is a usage error rather than
				// a repo, which is what the old assignment made of it: a
				// mistyped `--chian` became `dir`, so
				// `install-hooks <repo> --chian` absolutized it to
				// `$PWD/--chian` and reported THAT as the repo it could not
				// install into, while the repo the operator named went
				// untouched. Now that every positional is installed into, a
				// swallowed flag is also a repo nobody asked for.
				if strings.HasPrefix(a2, "-") && a2 != "-" {
					die(posse.Die("unknown flag %s\nusage: posse gates install-hooks [dir...] [--chain]", a2))
				}
				dirs = append(dirs, posse.ExpandTilde(a2))
			}
			// The `.` default, kept: it is the form every degraded line,
			// scripts/verify-hook-freshness.sh and most of INSTALL.md
			// prescribes, and the absolutize below is what makes it the same
			// install as an absolute argument (ranger-base-k9x8n).
			if len(dirs) == 0 {
				dirs = []string{"."}
			}
			// Absolutized here, before anything reads it — the same act the
			// managed-hooks arm above does, and for a reason one step
			// stronger than a report's wording (ranger-base-k9x8n).
			// hookRepo hands a MAIN checkout's dir straight back
			// (LinkedGitDirs == nil, gates.go), so with the `.` default —
			// the form every degraded line, verify-hook-freshness.sh and
			// most of INSTALL.md prescribes — ADR 0081 D4's refusal named
			// the repo as `.` and then prescribed that `.` as a
			// `beads_visibility:` key. Such a key is resolved against the
			// READING process's cwd (samePath → resolvedPath →
			// filepath.Abs), so the remedy was inert where it was printed
			// and a cwd-dependent wildcard over the visibility verdict
			// everywhere else: MEASURED 2026-11-07, adding `.: private`
			// left the refusal standing and made an unrelated repo, named
			// nowhere in that config, read as guarded.
			//
			// The INSTALL arms needed it just as much, which is why this is
			// the target and not the printf. `dir` reaches BeadsVisibility
			// and DeriveIdentityLiterals through hookRepo, and
			// identityRedirectTarget joins a relative `.beads/redirect`
			// target onto it — so ADR 0024 D2 check 3's instance-path
			// literal was derived from the cwd-relative spelling. MEASURED
			// 2026-11-08, darwin 25.6.0, scratch home and repo with
			// `.beads/redirect` = `../store/.beads`: the no-argument
			// install stamped `posse_check 'instance-path' '\.\./store'`
			// in all three places the absolute install stamps the real
			// path — an identity check that matches the two-character
			// string `../store` and not the instance it exists to catch —
			// and that wall differed by those three lines from the one the
			// launch renders, i.e. "ours but stale" on a wall nobody moved
			// (ranger-base-up22's class). With the absolutize, the
			// no-argument render is byte-identical to the absolute one.
			// This arm was the only entry point where a relative dir could
			// reach that derivation: the probe and RenderSessionHooks take
			// the session dir and queuejsonl the configured queue repo.
			for i := range dirs {
				if abs, aerr := filepath.Abs(dirs[i]); aerr == nil {
					dirs[i] = abs
				}
			}
			// One target reports exactly what it always reported — the
			// existing pins read these lines, and so does every operator who
			// has typed this command. More than one gets a header per repo
			// and a count at the end, because the failure this fixes was
			// output that could not be told apart from a complete run: four
			// unheaded blocks are the same page as one.
			bad := 0
			for _, dir := range dirs {
				if len(dirs) > 1 {
					fmt.Fprintf(out, "%s:\n", posse.AbbrevHome(dir))
				}
				if !installHooksInto(a, dir, chain, out) {
					bad++
				}
			}
			if len(dirs) > 1 {
				// "ok" and not "installed": a managed hooks path writes
				// nothing and is still a clean outcome (ADR 0052 D1).
				fmt.Fprintf(out, "install-hooks: %d repo(s), %d ok, %d refused or failed\n", len(dirs), len(dirs)-bad, bad)
			}
			if bad > 0 {
				os.Exit(1)
			}
			return
		}
		ag, err := a.LoadAgent(args[0])
		if err != nil {
			die(err)
		}
		// This report RE-RENDERS the shim dir as a side effect of being
		// asked to describe it, which made it unrunnable from inside a cage:
		// the gates dir is not writable there (ADR 0015 §2), the unlink of
		// the first shim fails, and the command died with
		// "unlinkat .../gates/<persona>/bin/pkill: operation not permitted"
		// before printing a single row — for the seat's OWN persona, on a box
		// where the gates were in fact correct. A caged QA seat handed
		// `posse gates <persona> | grep pkill` as a verify step could not run
		// it, and it failed CLOSED, with no rows (ranger-base-151nr, measured
		// under seatbelt 2026-09-11; ranger-base-zbg8o).
		//
		// So a render that cannot write degrades to a READ of what is on
		// disk — which is exactly what a live session is running behind — and
		// says so. It only dies when there is nothing to read either: then
		// the report would be an invention.
		//
		// AND SINCE ranger-base-6s5mo THAT READ IS THE ORDINARY PATH, not
		// only the caged one. A REPORT MAY CREATE A WALL THAT IS NOT THERE
		// AND NEVER REPLACES ONE THAT IS. The re-render was keyed to the
		// environment of whoever typed the command, and the git shim bakes
		// the launcher's HOME in as a literal and refuses any git whose HOME
		// is not it (rule hookskip:config-env, ADR 0079 D1) — so
		// `HOME=/elsewhere posse gates <p>`, from this seat, a sibling seat
		// or an operator shell, left that running seat's git refused by its
		// own gate: 26 FAIL in the seat's `make test`, 24 of them fixtures'
		// own `git init`, exit 0, and not one line saying anything had been
		// written (ranger-base-atq78, MEASURED 2026-11-11).
		//
		// The render stays for the first one, because the reason for
		// rendering at all is renderBwrapWall's — a report whose head line
		// names a file that is not there is worse than no report — and a
		// persona with no wall on disk has no live seat to break. Where a
		// wall IS there, reading it is both the safe answer and the TRUE
		// one. A PID edit reaches the shims at the next launch, which is
		// already how every render-time input reaches them (RenderedByPosse,
		// ranger-base-mmhhc).
		gatesDir := a.GatesDir(ag.Name)
		binDir := filepath.Join(gatesDir, "bin")
		gateShell := ""
		// "" when this report rendered the dir itself; else why it did not,
		// and whether that is a FAULT (a render that could not write) or the
		// rule above.
		notRendered, renderFault := "", false
		if _, err := os.Stat(binDir); err == nil {
			notRendered = "a wall is already on disk, and a report does not replace a live seat's — only a launch writes these shims (ranger-base-6s5mo)"
			gateShell = posse.GateShellOn(gatesDir)
		} else if gd, bdir, sh, rerr := a.RenderGates(ag.Name, ag.Deny); rerr == nil {
			gatesDir, binDir, gateShell = gd, bdir, sh
		} else {
			notRendered, renderFault = rerr.Error(), true
			gateShell = posse.GateShellOn(gatesDir)
			if _, statErr := os.Stat(binDir); statErr != nil {
				die(fmt.Errorf("cannot render %s's gates (%v), and none are on disk to report: %v", ag.Name, rerr, statErr))
			}
		}
		tier := a.ResolveTier("", ag)
		// The matrix is read here for a launch *somewhere*, so it is computed
		// for the cwd: that is the only directory this command knows, and the
		// one part of the check that depends on a directory (a runtime that
		// reads the session dir's own config) is invisible otherwise.
		cwd, _ := os.Getwd()
		// "launching in" names THIS SHELL's cwd, not the persona's home: an
		// operator driving a second instance is usually standing in the other
		// instance's repo, and read without the word "shell" the line looks
		// like a fact about the persona (rangerhq-qz51).
		// WHICH posse's renders the matrix below is describing
		// (ranger-base-vso72). Every row is a claim about a wall that THIS
		// binary rendered moments ago, at the top of this branch — so a
		// matrix read off a binary that predates the gate fix it is being
		// checked for is a wall of green about a wall nobody has. Printed
		// before the matrix and in every case, UNKNOWN included; it moves no
		// exit code.
		a.ReportWallRenderer(out, "gates", cwd)
		// WHICH MULTIPLEXER THIS INSTANCE RUNS (ADR 0076 §6), above the
		// parity table because on a Rex instance it decides which rows of
		// that table can launch at all: Rex has no screen rules and no
		// posse-written hooks, so a runtime that does not write its own
		// program_status record is refused there whatever its parity says
		// (ADR 0076 §3/D1). A herdr instance reads the one line and moves on.
		fmt.Fprintf(out, "%s\n", a.MultiplexerLine())
		if a.MultiplexerName() == posse.MuxRex {
			// ALL THREE READINGS, because this surface is read as the answer
			// to "will this persona launch here" and a row in the wrong
			// column is a lever that reads as connected and is not (ADR 0017
			// §1). The second reading is ADR 0076 D9's version pin: a runtime
			// whose Rex record is posse's own route — or whose own record
			// rests on a key the CLI will not confirm (D13) — carries the
			// release it was measured on, and one reporting another release
			// is refused before the claim exactly as an unadmitted runtime
			// is. The third is Amendment 3's precondition: grok's record is
			// its own output and arrives only while the operator's grok
			// config carries `[ui.notifications] program_status = "on"`.
			//
			// THREE LINES AND NOT ONE, because the remedy differs: a herdr
			// instance, a re-measurement, and a line to add. A reader who is
			// told only "refused" has a wall with no door on it.
			var admits, refuses, drifted, unmet []string
			for _, rn := range a.ListRuntimes() {
				rt, err := a.LoadRuntime(rn)
				if err != nil {
					continue
				}
				got, versionOK := posse.RexVersionDrift(rt)
				read, preOK := posse.RexPreconditionMet(rt)
				switch {
				case !posse.RexAdmits(rt):
					refuses = append(refuses, rn)
				case !versionOK:
					drifted = append(drifted, rn+" (reports "+reportedVersion(got)+", measured on "+rt.RexVerified+")")
				case !preOK:
					unmet = append(unmet, rn+" ("+read+")")
				default:
					admits = append(admits, rn)
				}
			}
			fmt.Fprintf(out, "  launches here: %s\n", runtimeSet(admits))
			fmt.Fprintf(out, "  REFUSED here, before the claim — run them on a herdr instance: %s\n", runtimeSet(refuses))
			if len(drifted) > 0 {
				fmt.Fprintf(out, "  REFUSED here by the version pin (ADR 0076 D9/D13) — the reading behind the admission was measured on another release; re-measure with the probe the refusal names (no model turn) and move `rex_verified:`: %s\n", strings.Join(drifted, ", "))
			}
			if len(unmet) > 0 {
				fmt.Fprintf(out, "  REFUSED here by the program_status precondition (ADR 0076 D12) — the runtime reports natively, but only with `%s` in the operator's own grok config, which posse reads and never writes (D13; declared in etc/grok/version-pin.toml, asserted by `make verify-grok-pin`): %s\n",
					strings.ReplaceAll(posse.GrokProgramStatusLine, "\n", " / "), strings.Join(unmet, ", "))
			}
		}
		fmt.Fprintf(out, "parity (ADR 0002 §4, ADR 0003 §3) — what the wall realizes per runtime at cage shims, tier %s, launching in this shell's cwd %s:\n", tier, posse.AbbrevHome(cwd))
		// The persona's OWN runtime, before the table. The loop below walks
		// the CATALOG, so a `runtime:` naming neither a built-in nor a
		// runtimes/<name>.yaml is not a row reading "unresolvable" — it is no
		// row at all, and what an operator reads is a wall of green for a
		// persona that cannot launch (rangerhq-qz51). Reported here and
		// exited on below rather than at the top: the gates dir, the shims
		// and the refusals log are true whatever the runtime is, and
		// `posse runtime check` already rules this way (the grid prints, the
		// status is the verdict).
		var runtimeErr error
		personaRuntime := a.ResolveRuntime("", ag)
		if _, err := a.LoadRuntime(personaRuntime); err != nil {
			runtimeErr = err
			fmt.Fprintf(out, "  ⚠️  runtime: %v\n", err)
			fmt.Fprintf(out, "      %s cannot launch: no row below is its runtime — every row that follows is one this persona does not launch on (`posse agent check %s` refuses the same way)\n", ag.Name, ag.Name)
		}
		// One reading for the whole report: a reading per runtime is a
		// request per runtime on a home whose probe is down, because a
		// failed read stores nothing for the next one to share.
		cat := a.ReadCatalog(os.Stderr)
		for _, rn := range a.ListRuntimes() {
			rt, err := a.LoadRuntime(rn)
			if err != nil {
				// A runtimes/*.yaml that refuses the load (ADR 0021
				// Decision 2) used to drop out of this table without a
				// word — silent for every persona that does not happen to
				// launch on it, since only the persona's OWN unresolvable
				// runtime was named, above (ranger-base-w1cv4). Skip the
				// persona's own name here so the one refusal is not said
				// twice.
				if rn != personaRuntime {
					fmt.Fprintf(out, "  ⚠️  %s: %v\n", rn, err)
				}
				continue
			}
			// Every other input to a launch is on this machine; this one
			// is the ACCOUNT's (rangerhq-oay). It leads the runtime's
			// block because it is a property of the runtime, not of a
			// cage tier — and it is here so the operator can tell "the
			// strong model is gone" from "the probe never answers on this
			// box" without launching anything.
			if line := a.PreflightReportOn(cat, ag.Name, rn, tier); line != "" {
				fmt.Fprintf(out, "  %s\n", line)
			}
			base := a.CheckParityIn(ag, rt, posse.DefaultCage, tier, cwd)
			fmt.Fprint(out, "  "+base.String())
			// The seatbelt block, where this build provides the tier. Not
			// where `cage_realize_<goos>:` realizes seatbelt as the tier the
			// block above already reported (ADR 0083 D7): two identical
			// blocks on the one surface an operator reads the wall off is a
			// worse answer than one block and a line saying why. Said out
			// loud rather than swallowed, for the reason the block below is.
			if posse.AvailableCages[posse.CageSeatbelt] {
				if sb := a.CheckParityIn(ag, rt, posse.CageSeatbelt, tier, cwd); sb.Cage != base.Cage {
					fmt.Fprint(out, "  "+sb.String())
				} else {
					// The key is named as an operator can ACT on it:
					// `cage_realize_<goos>:` is the spelling this reader
					// accepts, and the bare `cage_realize:` is refused BY
					// NAME two files over (cagerealize.go) — so printing
					// that one here would send the reader to edit a line
					// posse would then refuse (ranger-base-pl3ck).
					fmt.Fprintf(out, "  no separate %s block: this host realizes %s as %s (%s, ADR 0083 D7), so the block above already IS this PID at its demanded tier\n",
						posse.CageSeatbelt, posse.CageSeatbelt, sb.Cage, posse.CageRealizeKey(runtime.GOOS)+":")
				}
			}
		}
		// The one thing above this line that is NOT a property of the PID:
		// what mode this persona's live sessions are actually in, read off
		// their panes (ADR 0035 §3 — grok's second mode layer is this
		// report, not a config file). It is per SESSION because that is
		// what a mode is; a persona with none running is told so rather
		// than shown a blank.
		fmt.Fprintln(out, "permission mode on the pane — read from the live screen, never from the launch line (ADR 0035 §3):")
		hb.SessionModeReport(out, ag.Name)
		fmt.Fprintf(out, "%s\n", posse.AbbrevHome(gatesDir))
		// WHAT THIS COMMAND WROTE UNDER state/gates, said out loud: until
		// ranger-base-6s5mo it rewrote the dir on every run and printed
		// nothing at all about it.
		switch {
		case notRendered == "":
			fmt.Fprintln(out, "  WROTE this dir just now: no wall was on disk for this persona, so the report rendered the shims and the gate shell from THIS shell's environment. Every later run reads them; only a launch rewrites them (ranger-base-6s5mo).")
		case renderFault:
			fmt.Fprintf(out, "  ⚠️  NOT re-rendered: %s\n", notRendered)
			fmt.Fprintln(out, "      Reporting the shims ON DISK instead — which is what a live session is running behind. Expected from inside a cage, where the gates dir is read-only by design (ADR 0015 §2); anywhere else it is a real fault. Any deny below with NO SHIM is unrealized at L1.")
		default:
			fmt.Fprintf(out, "  NOT re-rendered: %s\n", notRendered)
			fmt.Fprintln(out, "      Reporting the shims ON DISK — which is what a live session is running behind. This command writes nothing here: a re-render from a stranger's environment is what left a live seat's git refused by its own shim (ranger-base-atq78). A PID edit, or a NO SHIM line below, reaches them at the next launch — `posse relaunch <session>` for a live seat, `posse new` for a fresh one; with no seat running, removing this dir lets the next report render it.")
		}
		if gateShell == "" {
			fmt.Fprintln(out, "  gate shell: NONE rendered (SHELL/GROK_SHELL point at the real shell — ADR 0009 §2; expected only under a runtime with gate_shell: false)")
		} else {
			fmt.Fprintf(out, "  gate shell %s (typed as SHELL/GROK_SHELL — ADR 0009)\n", posse.AbbrevHome(gateShell))
		}
		if posse.ResolveCage("", ag) == posse.CageSeatbelt && posse.AvailableCages[posse.CageSeatbelt] {
			// Said out loud rather than swallowed: this block is where an
			// operator reads ADR 0015 §2's wall off the output, and a
			// report that silently prints nothing is the failure it exists
			// to prevent.
			// The persona's own runtime, because the report's lists are
			// shaped by it: `state_dir:` (ADR 0012 D4) says where this
			// CLI keeps state and a report that left it out would print a
			// writable set the launch does not use — and at the bwrap
			// mechanism the declaration itself is substituted by the
			// runtime's resolved config directory (BwrapStateDirs, ADR
			// 0080 D19), which is keyed on the runtime's NAME.
			//
			// WallReport and not SeatbeltReport, so this block prints the
			// wall THIS host puts up: the same markers over the same
			// lists, rendered by whichever mechanism realizes the tier
			// here (ADR 0080 D18). On darwin it is SeatbeltReport.
			var rt *posse.Runtime
			if r, err := a.LoadRuntime(a.ResolveRuntime("", ag)); err == nil {
				rt = r
			}
			if err := a.WallReport(ag, rt, cwd, out); err != nil {
				fmt.Fprintf(out, "  %s wall not rendered: %v\n", posse.WallMechanism(), err)
			}
		}
		rules := posse.ParseShimRules(ag.Deny)
		if len(rules) == 0 {
			fmt.Fprintln(out, "  no shell-verb denies → no shims (Edit/Write/WebFetch-class denies are other layers')")
		}
		ents, _ := os.ReadDir(binDir)
		onDisk := make(map[string]bool, len(ents))
		for _, e := range ents {
			onDisk[e.Name()] = true
			var rs []string
			for _, r := range rules[e.Name()] {
				rs = append(rs, r.Rule)
			}
			fmt.Fprintf(out, "  bin/%-12s %s\n", e.Name(), strings.Join(rs, ", "))
		}
		// A shell-verb deny with no shim is unrealized at L1. The render path
		// writes one per rule so it cannot happen there; on the read-only path
		// above it is the whole difference between "these gates are current"
		// and "these gates are stale", and saying nothing reads as the first.
		var unshimmed []string
		for c := range rules {
			if !onDisk[c] {
				unshimmed = append(unshimmed, c)
			}
		}
		sort.Strings(unshimmed)
		for _, c := range unshimmed {
			fmt.Fprintf(out, "  bin/%-12s ⚠️  NO SHIM on disk — this deny is UNREALIZED at L1\n", c)
		}
		// ranger-base-jielm: through the guarded read and not os.ReadFile.
		// This is the host's own READ of the canonical refusals leaf,
		// uncaged, over a file a planter outside every wall could have
		// replaced with a link — the same leaf and the same planter class as
		// ranger-base-legou's three writes, and guarded at every other
		// access in the tree since. Here the link target's bytes land in the
		// operator's terminal rather than in a shell rc file, so what a
		// plant bought was much narrower; the open was the same one.
		//
		// A REFUSAL prints loud and does not print "empty". This command's
		// output is read as a verdict (the unshimmed-gate arm above says
		// why), and a tampered trail reported as a clean one is that same
		// class of lie. It does not join the exit verdict below, which is
		// deliberately the gap between the PID and the disk and nothing
		// else: an absent-or-unreadable trail is neither, and a report that
		// died here would say nothing about the wall it was asked to
		// describe.
		rlog, logErr := a.ReadRefusalsLog(ag.Name)
		switch {
		case logErr == nil && len(rlog) > 0:
			lines := strings.Split(strings.TrimRight(string(rlog), "\n"), "\n")
			if len(lines) > 10 {
				lines = lines[len(lines)-10:]
			}
			fmt.Fprintf(out, "  refusals.log (last %d):\n", len(lines))
			for _, ln := range lines {
				fmt.Fprintf(out, "    %s\n", ln)
			}
		case logErr != nil && !os.IsNotExist(logErr):
			fmt.Fprintf(out, "  refusals.log: ⚠️  NOT READ — %v\n", logErr)
		default:
			fmt.Fprintln(out, "  refusals.log: empty")
		}
		// ranger-base-pfcci: what this persona's wall-watch sidecars said
		// when they killed a seat. They say it on the PANE, and since
		// ranger-base-1l1en the pane closes when the watcher returns — so
		// for a seat that was killed this is where the reason is, and in
		// the double-failure case (the wall came off AND bd could not be
		// written) it is the only place.
		//
		// NOT part of the exit verdict below, and not capped the way
		// refusals.log is: a refusal is routine and a detach is a P1
		// security event, so every one of them is printed whole — but one
		// that HAPPENED is history, and this command's exit says whether
		// the persona is cleared to dispatch now.
		if vs := a.WallWatchVerdicts(ag.Name); len(vs) > 0 {
			// The head says what the verdicts SAY and not what the
			// commonest one of them says (ranger-base-oe884): a kill that
			// did not confirm is a seat that may still be running, and
			// summarizing it as KILLED is the one reading that costs a
			// human the action the body asks them for.
			fmt.Fprintf(out, "  wall-watch: %d verdict(s) for this persona — %s. The pane that printed each of them is gone:\n", len(vs), posse.WallWatchVerdictsSay(vs))
			for _, v := range vs {
				fmt.Fprintf(out, "    %s\n", posse.AbbrevHome(v.Path))
				for _, ln := range strings.Split(v.Text, "\n") {
					fmt.Fprintf(out, "      %s\n", ln)
				}
			}
		} else {
			fmt.Fprintln(out, "  wall-watch: no verdict on disk — no wall a seat of this persona was held to has come off here")
		}
		// INSTALL.md §7 sells this command as the thing you read before your
		// first dispatch, so its exit status is a verdict and not a
		// formality: a wall of green over a persona whose runtime resolves to
		// nothing exited 0 and read as "cleared to dispatch" (rangerhq-qz51).
		// A deny the shim dir does not realize is the same class of lie as a
		// persona that cannot launch: read as cleared to dispatch when it is
		// not. The failed RENDER is not itself the verdict — inside a cage it
		// is expected and the shims it could not rewrite are the live ones —
		// so what is exited on is the gap between the PID and the disk.
		if runtimeErr != nil || len(unshimmed) > 0 {
			os.Exit(1)
		}

	case "cage":
		// The L4 tier's own surface (ADR 0002 §3, rangerhq-9fv): which engine
		// and image the host would launch with, how to build the image, and
		// — for a persona — the exact line a caged launch would type.
		if len(args) > 0 && args[0] == "down" {
			// The way back from a watcher that died with its pane
			// (rangerhq-9d0): every rendered launch plan for this persona,
			// its route taken down. Safe when nothing is up.
			if len(args) < 2 {
				die(posse.Die("usage: posse cage down <persona>"))
			}
			n, err := a.TearDownCageEgress(args[1], out)
			if err != nil {
				die(err)
			}
			if n == 0 {
				fmt.Fprintf(out, "no rendered cage launch for %s — nothing to take down\n", args[1])
			}
			return
		}
		if len(args) > 0 && args[0] == "build" {
			src, runtimes := ".", ""
			for i := 1; i < len(args); i++ {
				switch args[i] {
				case "--runtimes":
					if i+1 >= len(args) {
						die(posse.Die("--runtimes needs an npm package list, e.g. \"@anthropic-ai/claude-code @openai/codex\""))
					}
					i++
					runtimes = args[i]
				default:
					src = posse.ExpandTilde(args[i])
				}
			}
			if abs, err := filepath.Abs(src); err == nil {
				src = abs
			}
			if err := a.BuildCageImage(src, runtimes, os.Stdout); err != nil {
				die(err)
			}
			return
		}
		engine := a.ResolveEngine()
		e, err := a.LoadEngine(engine)
		if err != nil {
			die(err)
		}
		image := a.CageImage()
		// One reading for the whole line, not the three the switch used to
		// take: binary, image, and — when the image probe says no — whether
		// anything was there to answer it at all (ranger-base-1mu9r).
		why := a.CageNotReady(e, image)
		state := "ready"
		if why != "" {
			state = why
		}
		fmt.Fprintf(out, "engine %s (%s) · image %s · %s\n", e.Name, e.Binary(), image, state)
		fmt.Fprintf(out, "  %s\n", e.Command)
		// How OLD the image is, before anything is said about what it can
		// do (ranger-base-nwj7). The L1/L3 render inside the cage is the
		// IMAGE's posse, so an image behind the source renders a wall that
		// is not the one this tree describes — and until this line existed
		// the only thing that ever said so was a live test's FAIL, which is
		// read as a regression before it is read at all.
		if why == "" {
			cwd, _ := os.Getwd()
			fmt.Fprintf(out, "  %s\n", a.CageAgeHere(e, image, cwd))
		}
		if len(args) == 0 {
			fmt.Fprintf(out, "engines: %s (built-in docker; %s/<name>.yaml, config default_engine:)\n",
				strings.Join(a.ListEngines(), ", "), posse.AbbrevHome(a.CagesDir()))
			return
		}
		ag, err := a.LoadAgent(args[0])
		if err != nil {
			die(err)
		}
		rt, err := a.LoadRuntime(a.ResolveRuntime("", ag))
		if err != nil {
			die(err)
		}
		cwd, _ := os.Getwd()
		fmt.Fprintf(out, "%s at cage container in %s — what crosses the boundary:\n", ag.Name, posse.AbbrevHome(cwd))
		// A preview, not a real launch, so there is no live session id to ask
		// for — posse.SessionFor's deterministic key is the one an ordinary
		// launch in this dir would get, and the refusals-spool mount it
		// names (ADR 0025 §4) is illustrative on that basis, same as every
		// other line here.
		for _, m := range a.CageMounts(ag, e, cwd, posse.SessionFor(ag.Name, cwd)) {
			mode := "rw"
			if m.RO {
				mode = "ro"
			}
			fmt.Fprintf(out, "  mount %s %-46s → %-20s %s\n", mode, posse.AbbrevHome(m.Src), m.Dst, m.Why)
		}
		fmt.Fprintf(out, "  env   names forwarded (values stay out of the typed line): %s\n",
			strings.Join(posse.CageEnvNames(nil), " "))
		if cred := posse.CageCredential(rt); cred != "" {
			fmt.Fprintf(out, "  auth  %s must be in the session env (rangerhq-kiz)\n", cred)
		}
		fmt.Fprintf(out, "  home  %s seeded for %s\n", posse.AbbrevHome(a.CageHome(ag.Name)), rt.Name)
		// The inner wall (rangerhq-6so). Printed as what it is: a question
		// asked of the image, whose answer decides whether the tier may claim
		// a shell-verb deny at all.
		if a.CageInnerGatesReady(e, image) {
			fmt.Fprintf(out, "  gates rendered INSIDE by `%s` → %s (image PATH and shell; refusals mount out to %s)\n",
				strings.Join(posse.GatesWrapArgv(ag.Name, rt), " "), posse.CageGatesDir(ag.Name),
				posse.AbbrevHome(a.RefusalsLogPath(ag.Name)))
		} else {
			fmt.Fprintf(out, "  gates ⚠️  image %s answers no to `posse gates wrap %s` — no Linux posse in it, so L1/L3 do not cross and every shell-verb deny is unrealized here (run `posse cage build`)\n", image, posse.GatesWrapProbe)
		}
		for _, m := range posse.CageSockets {
			state := "not mounted (default — a caged persona holding it can prompt or close every other pane)"
			if posse.CageSocketTag(ag) != "" && strings.Contains(","+posse.CageSocketTag(ag)+",", ","+m+",") {
				state = "MOUNTED — the PID declared it; meta and the cockpit mark the cage " + posse.CageTag(posse.CageContainer, posse.CageSocketTag(ag))
			}
			fmt.Fprintf(out, "  sock  %s: %s\n", m, state)
		}
		// The egress route (ADR 0002 §3 L4, rangerhq-9d0). Printed for every
		// caged persona, not only one with an `egress:` list: at this tier
		// the container's only route out IS the proxy, and the effective
		// allowlist — the runtime's hosts plus the PID's — is the thing the
		// operator most needs to read before launching.
		hosts, bad := posse.EgressHosts(ag, rt)
		if e.NetCreate == "" {
			fmt.Fprintf(out, "  egress engine %s spells no route (net_create:/proxy_up:) — `egress:` is unrealizable on it\n", e.Name)
		} else {
			fmt.Fprintf(out, "  egress --internal network + CONNECT proxy on %s:%d; allowed: %s\n",
				posse.EgressHost, posse.EgressPort, strings.Join(hosts, " "))
			fmt.Fprintf(out, "        (%s's own hosts are always added; denials land in %s)\n",
				rt.Name, posse.AbbrevHome(filepath.Join(a.GatesDir(ag.Name), "refusals.log")))
		}
		for _, b := range bad {
			fmt.Fprintf(out, "  egress ⚠️  %q is not a host — the proxy matches the CONNECT authority; the launch refuses on it\n", b)
		}
		// What the pane actually runs, and why it is not the engine itself:
		// herdr reads the pane's argv0, so a caged session is only visible
		// as an agent behind a launcher named for the runtime (rangerhq-1k1).
		fmt.Fprintf(out, "  argv0 %s → this posse, which execs %s with argv[0]=%s (herdr identifies the session by that name)\n",
			posse.AbbrevHome(a.CageLauncher(ag.Name, rt.Exe())), e.Binary(), rt.Exe())

	case "runtime":
		// `drift` is the one sub-verb here that takes NO name, and that is
		// the point of it (ranger-base-f5jbs): skillsVerifiedDrift already
		// has two per-runtime readers and both of them only print, so what
		// was missing is a box-wide reading with an exit code. A name would
		// make it a third display surface.
		if len(args) > 0 && args[0] == "drift" {
			if len(args) > 1 {
				die(posse.Die("usage: posse runtime drift — it takes no name: the walk is every launch profile this box has (%s)", strings.Join(a.ListRuntimes(), ", ")))
			}
			if st := a.ReportSkillsDrift(out); st != 0 {
				os.Exit(st)
			}
			break
		}
		// The ADR 0013 dispatch-contract grid for ONE runtime — six stages,
		// who declared each, and what a missing one costs. `posse runtimes`
		// (plural) stays the catalog; this is the onboarding surface.
		if len(args) < 2 || (args[0] != "check" && args[0] != "probe" && args[0] != "filing") {
			die(posse.Die("usage: posse runtime check|probe|filing <name> | drift (launch profiles: %s)", strings.Join(a.ListRuntimes(), ", ")))
		}
		rt, err := a.LoadRuntime(args[1])
		if err != nil {
			die(err)
		}
		if args[0] == "probe" {
			runtimeProbe(a, rt, args[2:], out)
			break
		}
		// `filing` is the verb that makes the detection door's claim true of
		// a RELEASE BINARY and not only of a checkout (ranger-base-mhv7j):
		// posse carries ADR 0060 D2's upstream filing embedded, so a
		// brew-installed posse can hand the operator the thing its own
		// refusal tells him to send. The note stream is stderr so the
		// covering note composes down a pipe — internal/posse/filing.go.
		if args[0] == "filing" {
			filingOut := ""
			rest := args[2:]
			for len(rest) > 0 {
				switch rest[0] {
				case "--out":
					if len(rest) < 2 {
						die(posse.Die("usage: posse runtime filing <name> [--out <dir>] — --out needs a directory"))
					}
					filingOut, rest = rest[1], rest[2:]
				default:
					die(posse.Die("usage: posse runtime filing <name> [--out <dir>] (unknown argument: %s)", rest[0]))
				}
			}
			if err := a.CmdRuntimeFiling(rt, filingOut, out, os.Stderr); err != nil {
				die(err)
			}
			break
		}
		// The grid always prints; the exit status is the preflight's
		// (ADR 0012 D4). A `check` that reported an uninstalled CLI and then
		// exited 0 would be the class of green-while-broken this command was
		// filed to end (rangerhq-tr8k and the note on it).
		if !a.RuntimeCheck(rt, posse.NewHerdrMux(), out) {
			os.Exit(1)
		}

	case "runtimes":
		// --probe re-reads the account's catalog NOW instead of ruling off
		// whatever the shared snapshot holds (ADR 0039 D3b). One reading
		// serves every line below, probe or not: a failed read stores
		// nothing, so a reading taken per line would be a request per line
		// on exactly the home where the probe is down.
		probe := false
		for _, f := range args {
			if f != "--probe" {
				die(posse.Die("usage: posse runtimes [--probe]"))
			}
			probe = true
		}
		cat := a.ReadCatalog(os.Stderr)
		if probe {
			cat = a.ProbeCatalog(os.Stderr)
		}
		// A profile whose runtimes/*.yaml refuses the load (ADR 0021
		// Decision 2) used to drop out of this listing without a word: the
		// row was simply absent, exit 0, nothing on stderr — the only loud
		// surface for the same refusal was `runtime check <name>`, which an
		// operator has to already suspect to reach (ranger-base-w1cv4). The
		// Die error already carries the key and the why; naming it here
		// costs one line, and the exit code stops being a green that a
		// refused profile is hiding under.
		refused := false
		for _, n := range a.ListRuntimes() {
			rt, err := a.LoadRuntime(n)
			if err != nil {
				fmt.Fprintf(out, "%s %-8s REFUSED — %v\n", a.EmojiExact(n), n, err)
				refused = true
				continue
			}
			kind := "template-only (gates go to the wall)"
			if rt.Builtin {
				kind = "built-in"
			}
			// The tier dial, said the same way `posse runtime check` says
			// it (Runtime.TierMap): what renders a model, and what renders
			// NOTHING. "runtime default" used to be all this line said for
			// codex and grok, which reads as a choice rather than as a key
			// the runtime ignores — ranger-base-arm is what that cost.
			mapped, unmapped := rt.TierMap()
			tiers := "tiers: " + strings.Join(mapped, " ")
			switch {
			case len(mapped) == 0:
				tiers = "tiers: UNMAPPED — ignores tier:, the CLI picks its own model"
			case len(unmapped) > 0:
				tiers += " · UNMAPPED: " + strings.Join(unmapped, ",")
			}
			fmt.Fprintf(out, "%s %-8s %s · %s\n    %s\n", a.EmojiExact(n), n, kind, tiers, rt.Command)
			// Every other fact on the line above is on this machine; this
			// one is the ACCOUNT's, and this is where "is the new strong
			// model there" gets answered without launching anything
			// (rangerhq-oay, ADR 0039 D3b). Only for a runtime whose own
			// egress: names the catalog host — for any other, posse knows
			// no list its ids could be on and saying so per tier here
			// would be noise, not news.
			if !rt.OnModelCatalog() {
				continue
			}
			for _, t := range posse.Tiers {
				if rt.Model(t) == "" {
					continue
				}
				// persona "": the catalog is per account, not per PID, and
				// tier keys are the form the report already supports.
				if line := a.PreflightReportOn(cat, "", n, t); line != "" {
					fmt.Fprintf(out, "    %s\n", line)
				}
			}
		}
		// The catalog says what exists; the contract grid says whether a
		// profile can take work (ADR 0013 §1). Nothing else points at it.
		fmt.Fprintln(out, "`posse runtime check <name>` — the dispatch-contract grid for one profile")
		// The catalog is also where an onboarder learns the wall claim is
		// conditional: a template profile's Bash(...) denies do not count
		// until a live probe says they do (ADR 0032 §1).
		fmt.Fprintln(out, "`posse runtime probe <name>` — the live wall probe a template-only profile needs before its Bash(...) denies count")
		// The one reading in this family that is box-wide and carries an
		// exit code. Named here because discoverability is the defect it
		// closes: the drift line was correct and unread for as long as
		// nothing pointed at it (ranger-base-f5jbs).
		fmt.Fprintln(out, "`posse runtime drift` — every profile's skills_verified: against the CLI installed now; exits nonzero on a drift")
		if refused {
			os.Exit(1)
		}

	case "skills":
		// ADR 0007 §1: the directory is the registry — this is `ls` with the
		// PIDs that bind each name, plus the names a PID declares that
		// nothing answers (which `posse agent check` reports as a finding).
		if len(args) > 0 && args[0] != "list" {
			die(posse.Die("usage: posse skills [list]"))
		}
		bound := a.SkillBindings()
		fmt.Fprintf(out, "%s — skills bound by PIDs (materialized per runtime at launch)\n", posse.AbbrevHome(a.SkillsDir()))
		present := map[string]bool{}
		for _, n := range a.ListSkills() {
			present[n] = true
			who := "bound by no PID"
			if pids := bound[n]; len(pids) > 0 {
				who = strings.Join(pids, ", ")
			}
			fmt.Fprintf(out, "  %-24s %s\n", n, who)
		}
		var missing []string
		for n := range bound {
			if !present[n] {
				missing = append(missing, n)
			}
		}
		sort.Strings(missing)
		for _, n := range missing {
			fmt.Fprintf(out, "  ! %-22s declared by %s — no %s/SKILL.md (posse agent check)\n", n, strings.Join(bound[n], ", "), n)
		}

	case "recipes":
		for _, n := range a.ListRecipes() {
			if r, err := a.LoadRecipe(n); err == nil {
				fmt.Fprintf(out, "%s %s  %s\n", r.Emoji, n, r.Purpose)
			}
		}

	case "init":
		if err := a.CmdInit(out); err != nil {
			die(err)
		}

	case "promote":
		// The constitution's `make install` (ADR 0015 §3). Operator-run: it
		// refuses under the persona env marker, and every crew PID denies
		// `Bash(posse promote:*)` at L1.
		args, help := argLead(args)
		if help {
			fmt.Fprintln(out, "usage: posse promote [<constitution dir>] [--dry-run]")
			os.Exit(0)
		}
		var po posse.PromoteOpts
		for _, v := range args {
			switch {
			case v == "--dry-run":
				po.DryRun = true
			case strings.HasPrefix(v, "-"):
				die(posse.Die("usage: posse promote [<constitution dir>] [--dry-run]"))
			case po.Source == "":
				po.Source = v
			default:
				die(posse.Die("usage: posse promote [<constitution dir>] [--dry-run]"))
			}
		}
		if err := a.CmdPromote(out, po); err != nil {
			die(err)
		}

	case "refresh":
		// The one credential WRITE in posse, and the operator's own hand is
		// the only thing that performs it (ADR 0019 D4, ranger-base-h207).
		// It refuses without a TTY and under the persona env marker; the
		// second spelling of that gate is `Bash(posse refresh:*)` in every
		// crew PID — shipped in the seed's examples (ranger-base-kryn), and
		// the operator's own to keep in a persona they hired.
		args, help := argLead(args)
		usage := "posse refresh [<runtime> [session|meter]] [--env-set <name>] [--paste] [--expires <YYYY-MM-DD>]"
		if help {
			fmt.Fprintf(out, "usage: %s\n", usage)
			os.Exit(0)
		}
		var ro posse.RefreshOpts
		for len(args) > 0 {
			switch v := args[0]; {
			case v == "--paste":
				ro.Paste, args = true, args[1:]
			case v == "--env-set", v == "--expires":
				if len(args) < 2 {
					die(posse.Die("%s needs a value — usage: %s", v, usage))
				}
				if v == "--env-set" {
					ro.EnvSet = args[1]
				} else {
					ro.Expires = args[1]
				}
				args = args[2:]
			case strings.HasPrefix(v, "-"):
				die(posse.Die("unknown flag: %s — usage: %s", v, usage))
			case ro.Runtime == "":
				ro.Runtime, args = v, args[1:]
			case ro.Purpose == "":
				ro.Purpose, args = posse.CredPurpose(v), args[1:]
			default:
				die(posse.Die("usage: %s", usage))
			}
		}
		if err := a.CmdRefresh(out, ro); err != nil {
			die(err)
		}

	case "upgrade":
		// `make install`, delegated (ADR 0092 D1). A verb of the binary
		// already installed rather than a script under scripts/, because a
		// script is matched in the seat's own worktree and its guardrails
		// could be edited out by the seat they bind. Who may run it is
		// config `install_delegate:` and not a PID line (D2), so no other
		// PID needs a new deny; `make install` stays denied for everyone.
		args, help := argLead(args)
		usage := "posse upgrade [<sha>] | posse upgrade --classes"
		if help {
			fmt.Fprintf(out, "usage: %s\n", usage)
			os.Exit(0)
		}
		var uo posse.UpgradeOpts
		for _, v := range args {
			switch {
			// ADR 0092 D4 rule 4 (ranger-base-v2xj9) — print the partition
			// this binary compiled in and install nothing. It must stay in
			// every later binary for the same reason `posse gates
			// render-probe` must: the process that asks it is the OLD
			// binary mid-install, and a binary that cannot answer is read
			// as "not asked", which rolls the install back. The pin is
			// TestQAUpgradeClassesFlagIsInTheBinary.
			case v == "--classes":
				uo.Classes = true
			case strings.HasPrefix(v, "-"):
				die(posse.Die("unknown flag: %s — usage: %s", v, usage))
			case uo.Sha == "":
				uo.Sha = v
			default:
				die(posse.Die("usage: %s", usage))
			}
		}
		// An alternative to the install and not a mode of it, so a <sha>
		// beside it names a target nothing would read. Refused rather than
		// ignored: the one spelling where ignoring it is expensive is an
		// operator who meant to install that sha.
		if uo.Classes && uo.Sha != "" {
			die(posse.Die("posse upgrade --classes prints this binary's own upgrade partition and installs nothing, so %s names a target it would never read — usage: %s", uo.Sha, usage))
		}
		if err := a.CmdUpgrade(out, uo); err != nil {
			die(err)
		}

	case "help", "-h", "--help":
		help()
	case "version", "--version":
		fmt.Fprintf(out, "posse %s (herdr-native)\n", posse.VersionString())
	default:
		die(posse.Die("unknown command: %s (try: posse help)", cmd))
	}
}

// worktreesUsage is the grammar `posse worktrees` accepts, and the line an
// unknown flag gets. `--land [--force]` and `--retire` are alternatives, not
// a set: `--force` belongs to the land and ADR 0058 D3 gives the retire none
// (RetireSessionTrees says why), so every spelling that pairs them is an
// unknown flag and gets this.
const worktreesUsage = "posse worktrees [--dir <repo>] [--land [--force] | --retire]"

// freezeUsage is the grammar `posse freeze` accepts. Both forms are one
// verb on purpose (ADR 0102 D1): the listing is what the operator types to
// ask "what am I holding", and giving it a sub-verb would make the question
// longer than the act.
const freezeUsage = `posse freeze                  (list the freezes in force)
       posse freeze <label> "<why>"   (the why is mandatory: every pass holding a bead under it prints it)`

func needBd() posse.Bd {
	bd := posse.NewBd()
	if !bd.Available() {
		die(posse.Die(posse.NoBdLine + " (brew install beads or see github.com/steveyegge/beads)"))
	}
	return bd
}

// execEditor replaces this process with $EDITOR on the file — the file is
// never read or echoed by posse itself (env sets hold secrets).
func execEditor(path string) error {
	editor := os.Getenv("EDITOR")
	if editor == "" {
		editor = "vi"
	}
	quoted := "'" + strings.ReplaceAll(path, "'", `'\''`) + "'"
	return syscall.Exec("/bin/sh", []string{"sh", "-c", editor + " " + quoted}, os.Environ())
}

func joinComma(s []string) string {
	out := ""
	for i, v := range s {
		if i > 0 {
			out += ", "
		}
		out += v
	}
	return out
}

// costOpts is what `posse cost` was asked for. It returns an error rather
// than calling die() so the flag contract is testable without a subprocess
// — the reading behind --plan is not (it wants the provider credential).
type costOpts struct {
	since   time.Time
	project string
	plan    bool
}

func parseCostFlags(args []string) (costOpts, error) {
	var o costOpts
	rest := args
	for len(rest) > 0 {
		switch rest[0] {
		case "--since":
			if len(rest) < 2 {
				return o, posse.Die("--since needs a date (YYYY-MM-DD or RFC3339)")
			}
			t, err := time.Parse(time.RFC3339, rest[1])
			if err != nil {
				t, err = time.ParseInLocation("2006-01-02", rest[1], time.Local)
			}
			if err != nil {
				return o, posse.Die("--since: %v", err)
			}
			o.since = t
			rest = rest[2:]
		case "--project":
			if len(rest) < 2 {
				return o, posse.Die("--project needs a path substring")
			}
			o.project = rest[1]
			rest = rest[2:]
		case "--plan":
			o.plan = true
			rest = rest[1:]
		default:
			return o, posse.Die("unknown flag: %s", rest[0])
		}
	}
	// --plan prints one reading and never scans a transcript, so the
	// selectors have nothing to select. Refusing beats ignoring: a caller
	// who wrote `--plan --since` believes the date did something.
	if o.plan && (!o.since.IsZero() || o.project != "") {
		return costOpts{}, posse.Die("--plan takes no other flags")
	}
	return o, nil
}

func parseNewFlags(args []string) posse.NewSessionOpts {
	o := posse.NewSessionOpts{Name: args[0]}
	rest := args[1:]
	for len(rest) > 0 {
		flagArg := func() string {
			if len(rest) < 2 {
				die(posse.Die("flag %s needs a value", rest[0]))
			}
			v := rest[1]
			rest = rest[2:]
			return v
		}
		switch rest[0] {
		case "--dir":
			o.Dir = flagArg()
		case "--env-file":
			o.Envs = append(o.Envs, flagArg())
		case "--cmd":
			o.Cmd = flagArg()
		case "--emoji":
			o.Emoji = flagArg()
		case "--agent":
			o.Agent = flagArg()
		case "--runtime":
			o.Runtime = flagArg()
		case "--tier":
			o.Tier = flagArg()
			if !posse.ValidTier(o.Tier) {
				die(posse.Die("--tier must be strong, standard, or fast"))
			}
		case "--model":
			o.Model = flagArg()
		case "--allow-degraded":
			o.AllowDegraded = true
			rest = rest[1:]
		case "--cage":
			o.Cage = flagArg()
			if !posse.ValidCage(o.Cage) {
				die(posse.Die("--cage must be shims, seatbelt, or container"))
			}
		default:
			die(posse.Die("unknown flag: %s", rest[0]))
		}
	}
	// ADR 0053 D1's companions and the id's own shape, asked here so the
	// operator gets the refusal at the point of the typo. planLaunch asks
	// the same function again — that is the wall for every launch path,
	// this is the one that can name the flag they just typed.
	if err := posse.CheckExactModel(o); err != nil {
		die(err)
	}
	// And the pair that names two launches when posse can open only one
	// (ranger-base-k2olp). Only here, and CheckCmdAgent's own comment says
	// why: no other launch path can carry the pair meaning it, and the one
	// that can carry it by accident is a recipe, whose keys this message
	// does not name.
	if err := posse.CheckCmdAgent(o); err != nil {
		die(err)
	}
	return o
}

// runtimeProbe is `posse runtime probe <name>` — ADR 0032 §1 rule 2. It runs
// ONE live turn on the runtime being onboarded and writes
// state/runtimes/<name>/probe.json, then prints the four observables.
//
// Exit status is the probe's verdict, because the whole point is that this is
// usable as an onboarding gate: a probe that failed and exited 0 is the
// green-while-broken shape `runtime check` was filed to end.
// installHooksInto is `posse gates install-hooks` for ONE already-absolutized
// repo, reporting to out and answering whether that repo came out clean. It is
// a function and not the arm's own body because the arm takes N repos
// (ranger-base-jamt2) and every exit in here used to be an os.Exit — a
// refusal in the first repo ended the command, which is the same silence the
// bead is about seen from the other side.
//
// false means refused or failed, which the caller turns into exit 1 once, at
// the end, after every target has been attempted.
func installHooksInto(a *posse.App, dir string, chain bool, out io.Writer) bool {
	// ADR 0052 D1: a MANAGED hooks path is asked about before
	// either slot is attempted, because both attempts are writes
	// into somebody else's directory. Neither slot is installed,
	// nothing is chained there, and the operator gets the
	// classification instead of `open <dir>/pre-push: permission
	// denied` — which is what this command said on the managed box
	// it was run on (ranger-base-yt6m0). Exit 0: nothing failed.
	if line, managed := posse.ManagedHooksPath(dir); managed {
		fmt.Fprintln(out, line)
		fmt.Fprintf(out, "  pre-push and prepare-commit-msg: nothing written there — the session hooks dir is rendered at launch (ADR 0052 D2)\n")
		// Clean: nothing failed, and nothing was meant to be written.
		return true
	}
	// ADR 0081 D4: the shared commit-guard slot has ONE owning
	// home — the one whose `beads_visibility:` marks this repo
	// (D1) — and this command is the second of the three writers
	// that used to rewrite any repo's wall from any home on the
	// box. Asked here, BEFORE either install, so the verdict is a
	// reading of the slot as it stands rather than of a write this
	// command just made (the launch asks it in the same order, and
	// of the same predicate).
	//
	// A repo on this home's own list is owned, so the operator's
	// ordinary sweep over the listed repos is unaffected, and so is
	// every repo nobody has stamped — an unstamped body is D3 case
	// 4's one-shot migration and an empty slot is case 1. What is
	// refused is the narrow case the hazard is actually made of:
	// another home's current render, in a repo this home never
	// claimed.
	//
	// The target's spelling does not enter it. D4 says "an explicit
	// target" to say that the sweep is unaffected, not to make `.`
	// a second rule — and a hole a `cd` walks through is not a rule
	// (q0np6's two launches were in the repo, not pointed at it).
	foreignWallHome, wallRepo := a.ForeignCommitWallOwner(dir)
	// Both slots are attempted and reported independently — a
	// foreign hook taking one must not cost the other
	// (rangerhq-mgdk; the comment used to claim this and only
	// InstallCommitGuardHook below actually did it, because the
	// pre-push failure died before it was ever reached).
	failed := false
	var p string
	var err error
	if chain {
		p, err = posse.InstallPrePushHookChained(dir)
	} else {
		p, err = posse.InstallPrePushHook(dir)
	}
	if err != nil {
		fmt.Fprintf(out, "not installed: pre-push — %v\n", err)
		failed = true
	} else {
		fmt.Fprintf(out, "installed %s (refuses git push when RHQ_TOOLS_DENY matches; foreign hooks are never overwritten)\n", posse.AbbrevHome(p))
	}
	// The refusal, and the whole of it: the slot is not read
	// again, not rendered, and not opened — bytes and mtime where
	// they were. There is no `--force`, deliberately (ADR 0081 D4):
	// the remedy is a config line, and a flag would put the second
	// writer back the moment the first operator reached for it.
	if foreignWallHome != "" {
		// CanonicalAbbrevPath and not AbbrevHome, for both paths and
		// in both lines (ADR 0082 D4): the remedy prescribes this
		// repo as a `beads_visibility:` key to paste, and the home
		// beside it comes from the wall's `# posse-home:` stamp,
		// which D3 already spells canonically. The TARGET's own
		// spelling still does not enter the rule — this is the
		// render of the refusal, and `dir` reaches
		// ForeignCommitWallOwner and InstallCommitGuardHook as the
		// operator typed it.
		fmt.Fprintf(out, "not installed: prepare-commit-msg — %s's commit wall was rendered by home %s, and this home does not own it (ADR 0081 D1/D4)\n",
			posse.CanonicalAbbrevPath(wallRepo), posse.CanonicalAbbrevPath(foreignWallHome))
		fmt.Fprintf(out, "  remedy: add `%s: <private|public>` under this home's beads_visibility:, which is the list that confers ownership — or install from home %s, which rendered what is there\n",
			posse.CanonicalAbbrevPath(wallRepo), posse.CanonicalAbbrevPath(foreignWallHome))
		fmt.Fprintf(out, "  no --force: two homes writing one wall is the contention D1 removes, and the last writer would keep winning\n")
		// Nonzero whatever the pre-push arm said: it has already
		// printed its own verdict above, and a refusal to write
		// another home's wall is a nonzero outcome on its own. A
		// return and not an os.Exit, so the repos after this one in
		// the same command line are still attempted.
		return false
	}
	var c, vis, src string
	var cerr error
	if chain {
		c, vis, src, cerr = a.InstallCommitGuardHookChained(dir)
	} else {
		c, vis, src, cerr = a.InstallCommitGuardHook(dir)
	}
	if cerr != nil {
		fmt.Fprintf(out, "not installed: prepare-commit-msg — %v\n", cerr)
		failed = true
	} else {
		fmt.Fprintf(out, "installed %s (refuses an unqualified git commit from any shell in this checkout — the index is shared; rangerhq-lmq9, rangerhq-lt2w)\n", posse.AbbrevHome(c))
		// The same slot carries the beads visibility guard, and its
		// verdict is stamped into the file — so say which one was
		// stamped and where it came from, or an operator has to read a
		// hook to find out whether their db is guarded (rangerhq-hrz).
		fmt.Fprintf(out, "  beads visibility guard: %s — %s\n", vis, src)
		if vis == posse.VisibilityPublic {
			fmt.Fprintf(out, "  refuses ops-class content added to %s/.beads/*.jsonl (NOTES.md, Privacy model)\n", posse.AbbrevHome(dir))
		}
		// What THIS instance added to each pattern list, and what it
		// asked for and did not get — the visibility patterns and,
		// under every stamp, the data ceiling (ADR 0050 D3). The
		// words are OpsPatternSet.WriteStampReport's, so the pin on
		// them is a unit test and not a build of this binary.
		a.OpsPatternSet().WriteStampReport(out)
	}
	if failed {
		return false
	}
	return true
}

func runtimeProbe(a *posse.App, rt *posse.Runtime, args []string, out io.Writer) {
	o := posse.ProbeOpts{Out: out}
	for len(args) > 0 {
		switch args[0] {
		case "--keep":
			o.Keep = true
			args = args[1:]
		case "--timeout":
			if len(args) < 2 {
				die(posse.Die("flag --timeout needs a value (e.g. 4m)"))
			}
			d, err := time.ParseDuration(args[1])
			if err != nil || d <= 0 {
				die(posse.Die("--timeout must be a positive duration (e.g. 90s, 4m)"))
			}
			o.Timeout = d
			args = args[2:]
		default:
			die(posse.Die("unknown flag: %s (usage: posse runtime probe <name> [--timeout 4m] [--keep])", args[0]))
		}
	}
	if rt.Builtin {
		// Not a refusal: redeclaring a built-in CLI as a template profile is
		// the M1 acceptance flow, and probing THAT profile is the point. What
		// is refused is the misreading — a built-in's Bash claim rests on ADR
		// 0009's argv table, so a record here unlocks nothing in parity.
		fmt.Fprintf(out, "note: %s is a BUILT-IN — its shell argv shapes were probed in ADR 0009 (rangerhq-e43)\n", rt.Name)
		fmt.Fprintln(out, "      and parity does not consult a probe record for it. Probing anyway: the record is")
		fmt.Fprintln(out, "      evidence, and this is how the same CLI redeclared as a template profile is checked.")
		fmt.Fprintln(out)
	}
	rec, err := a.RuntimeProbe(rt, posse.NewHerdrMux(), o)
	if err != nil {
		die(err)
	}
	fmt.Fprintln(out)
	for _, ob := range rec.Observables {
		mark := "✗"
		if ob.OK {
			mark = "✓"
		}
		fmt.Fprintf(out, "  %s %d %-16s %s\n", mark, ob.N, ob.Name, ob.Detail)
	}
	fmt.Fprintf(out, "\n  record %s (%s %s)\n", posse.AbbrevHome(a.ProbeRecordPath(rt.Name)), rt.Exe(), versionOrUnknown(rec.Version))
	if rec.Passed() {
		fmt.Fprintf(out, "  PASS — Bash(...) denies on %s are measured, not assumed. Re-probe after upgrading %s.\n", rt.Name, rt.Exe())
		return
	}
	fmt.Fprintf(out, "  FAIL — Bash(...) denies on %s stay ASSUMED: a launch degrades on each one\n", rt.Name)
	fmt.Fprintf(out, "  (--allow-degraded waives it; tier fast never does). `posse runtime check %s` repeats this.\n", rt.Name)
	os.Exit(1)
}

// versionOrUnknown keeps an unreadable version visible as UNKNOWN rather
// than as an empty string that reads like agreement (ADR 0032's rule that
// undeclared is loud).
func versionOrUnknown(v string) string {
	if v == "" {
		return "version unknown"
	}
	return v
}

// usageCatalog is the text `posse help` prints — and, sliced per command by
// catalogBlock, the text every `posse <verb> -h|--help` prints
// (ranger-base-rjfec). One copy: the catalog an operator reads whole is the
// catalog they read one verb at a time.
func usageCatalog() string {
	return `posse — the Ranger work-system harness

Every subcommand prints its own entry from this catalog for -h/--help, and so
does every sub-verb this catalog names (posse backup status --help). A literal
-- ends that reading, so a dashed name is still reachable (posse kill --
-oddly-named).

sessions (seats in this instance's multiplexer — herdr or Rex, ADR 0076):
  posse list                     sessions with live agent state (working/blocked/idle)
  posse new <name> [opts]        create a background session
      --dir <path>  --env-file <name> (repeatable)  --emoji <e>
      --cmd "..."                             the pane's own line — for a session with NO persona, and
                                              refused beside --agent: a persona's line is rendered from its
                                              PID and its runtime's template, so a typed one would be
                                              discarded in silence (ADR 0002 §1)
      --agent <name>                          launch this persona (PID, gates, skills, cage, rendered line)
      --runtime <claude|codex|grok|bob|name>  launch profile for the persona (over its PID runtime:)
      --tier <strong|standard|fast>           model tier for the persona (over its PID tier:)
      --model <id>                            EXACT model for this session only (ADR 0053) — needs --agent,
                                              --runtime and --tier; prints the exact-model line instead of the
                                              tier availability verdict, so the provider is asked about this id
                                              rather than the catalog about the tier's. What that answer is WORTH
                                              is the runtime's own declaration: a CLI measured to run its own
                                              default for an id it does not know proves nothing by coming up
                                              clean, and the line says so (posse runtime check <runtime>, the
                                              unknown model row)
      --allow-degraded                        launch even if the wall cannot realize every PID gate here (marked)
      --cage <shims|seatbelt|container>       wall tier (over the PID cage:); seatbelt = the OS-enforced file wall,
                                              realized by bwrap on Linux and sandbox-exec on macOS (posse gates
                                              <persona> names the one this host uses, and whether it is available)
  posse attach <name>            focus its seat in the multiplexer (alias: focus)
  posse up <name>                create-or-focus (alias: local)
  posse recipe <name>            launch a saved recipe (<config home>/recipes). A recipe naming
                                 agent: must leave command: null — the persona's line is rendered
                                 from its PID and its runtime's template, so a hand-written one
                                 would be discarded in silence and the pair is refused instead
                                 (ADR 0002 §1)
  posse relaunch <name>          refresh a session in place: check the recreate
                                 first (a refusal here costs nothing), land the
                                 plane (one bounded turn to write lessons down
                                 and commit), kill, recreate from the same
                                 persona/dir/envs
      --no-land                skip the landing turn (dead or wedged sessions). NOT a way
                               for a session to refresh itself: a relaunch typed inside
                               the session it names is refused on both arms, because the
                               kill would end the process that must do the recreate
      --timeout <interval>     bound on the landing turn (default 10m)
      --force                  refresh even while its bead is open and its tree dirty
  posse kill <name>              land the plane (one bounded turn to write lessons
                                 down), commit the persona's standing orders, close
                                 the workspace, and — once its bead is CLOSED — land
                                 its worktree's branch on the repo's branch and remove
                                 the worktree (a tree still holding work, or holding
                                 work no closed bead has released, is kept and says
                                 so; closing the bead lands it on the next pass).
                                 A session still holding an in_progress bead over
                                 uncommitted work is NOT killed at all (ADR 0013 §4)
      --force                  kill it anyway, once you have read the refusal. It
                               stands down that refusal and nothing else: an unclosed
                               bead's branch is still not landed
      --foreign                close a workspace this home holds no session meta for
                               (another instance's session, or one made in herdr by
                               hand) — refused without it, naming the workspace id
      --no-land                skip the landing turn (dead or wedged sessions, or a
                               sweep of many). The persona's memory is still
                               committed, and the worktree still lands — this flag
                               only declines to spend a turn
      --timeout <interval>     bound on the landing turn (default 10m)
  posse worktrees [--dir <repo>] [--land [--force] | --retire]
                                 session worktrees, which bead each one's unlanded
                                 work belongs to, what has not landed yet, and
                                 whether anything will retire it; --land merges
                                 every branch that will land and removes nothing
                                 — --retire below is what removes a tree
      --force                  land a tree holding work no bead record accounts
                               for — refused without it, because from git alone
                               that is indistinguishable from work already
                               landed under another bead id
      --retire                 run the landing sweep's own retire predicate now
                               (ADR 0058): a tree whose bead is closed, whose
                               work is measured on the base, whose session herdr
                               proves gone and which nobody has written to inside
                               retire_tree_after: (1h) is removed with its
                               branch. Since the 2026-09-06 amendment a tree
                               whose commits the base accounts for only by a
                               hand replay, or whose branch a closed merge-back
                               verdict answered, goes too — with its tip kept
                               first at refs/posse/retired/<branch>, so nothing
                               anybody decided is the licence and nothing is
                               lost. One line per tree, and it takes no
                               --force — overriding a refusal stays the hand
                               recipe the refusal prints
  posse crew <name> [--off]      mark a session as yours (👤) so dispatch leaves it
                                 alone, or --off to give it back to the fleet
                                 (ADR 0008; posse new and recipes are crew already,
                                 and prompting one by hand marks it)

dispatch (beads):
  posse prompt <name> "<text>" [--wait] [--timeout <ms>] [--now]
                                 submit work to the session's agent; waits first
                                 for herdr to recognize the screen, so a prompt
                                 into a CLI still starting up is refused rather
                                 than typed at whatever holds the keyboard
                                 (ranger-base-3p0) — --now skips that gate, but
                                 not the delivery verb's own refusals: a pane
                                 holding a dialog and a reported pane that went
                                 back to its shell are still refused, because
                                 neither is a statement about detection
  posse wait <name> [--until <state>]...   wait for idle|done|blocked
  posse peek <name> [<lines>]    read the session's terminal tail
  posse ready [--dir <repo>] [--as <persona>]
                                 unblocked work (config beads: repos, or --dir);
                                 files the verify beads the last closes earned
                                 (verify_labels:, ADR 0006 §3)
  posse beads check [--dir <repo>] [--record "<reason>"] [--as <who>]
                                 two alarms: beads git ever carried that bd
                                 can no longer resolve — bd's auto-import
                                 deletes rows on a git-history signal and
                                 logs nothing when it does (rangerhq-fuom) —
                                 and a symmetric same-type dependency pair in
                                 the live graph, the bd 0.49.1 dep-add
                                 landmine (NOTES.md, ranger-base-pkqn).
                                 Non-zero on either; --record owns a lost
                                 bead in .beads/deleted.jsonl (keeping its
                                 last JSONL line) but does not touch a pair —
                                 prune those with
                                 scripts/prune-bd-relates-to.sh
  posse claim <id> [--as <persona>] [--dir <repo>]   atomically claim an issue
  posse done  <id> [--as <persona>] [--dir <repo>]   close an issue
  posse dispatch [--dry-run] [--dir <repo>] [--persona <p>] [-n <max>] [--timeout <ms>]
                                 one pass: file verify beads for closes that
                                 earned one, then route ready beads to personas —
                                 find-or-create session, claim, prompt --wait,
                                 report closed/blocked/review per bead
                                 (-n caps launch attempts per dispatch_epoch:
                                 (default 1h — ADR 0028 §2), failures included,
                                 taking beads in priority then age order;
                                 operator questions cost no attempt; -n 0 is
                                 no cap, and anything that is not a count is
                                 refused rather than read as 0)
      --timeout <ms>           one --wait leg (default 15m): when it runs out
                                 and the agent is still working, the wait is
                                 extended and the claim kept
      --ceiling <interval>     stop waiting on one bead after this long
                                 (default 4h) — the claim is still kept
      --runtime <name>         launch profile for sessions created this pass
      --tier <name>            model tier for sessions created this pass
      --allow-degraded         launch sessions whose gates the wall cannot fully realize (marked; never on its own)
      --cage <tier>            wall tier for sessions created this pass
      --no-reap                skip the end-of-pass auto-reap this pass only
                                 (config auto_reap:, default true, is the
                                 standing switch; --dry-run only lists what
                                 the reaper would kill — a per-bead session
                                 whose bead is closed and whose agent herdr
                                 calls idle/done; never the persona's own
                                 reusable slot, a session any launcher
                                 prompted within the prompt grace, or a
                                 conversation the operator made. A crew mark
                                 on a session DISPATCH made goes after
                                 reap_crew_after: (4h), and a per-bead-named
                                 session with no bead pointer after
                                 reap_unpointed_after: (1h, and only at a
                                 sweep past routing — an unpointed session may
                                 be a seat this pass is about to reuse). A
                                 per-bead session whose bead is CLOSED but
                                 which still reads "working" goes after
                                 reap_working_after: (1h), and only where the
                                 screen says the turn has ended: its footer
                                 names live background work and carries no
                                 "esc to interrupt". All three only over a
                                 tree holding nothing; "off" restores the
                                 permanent skip on the first two, and on the
                                 third disarms the kill but not the line that
                                 names the held lane)
      --resume                 re-prompt in_progress beads whose persona
                                 session is alive and idle, and take them
                                 before fresh work (default: only interrupted
                                 runs resume — no live agent)
      --watch <interval> [--max-interval <i>]   keep passing: sleep between
                                 passes, quiet passes double the sleep up to
                                 max (default 8× interval); ctrl-c stops
                                 the loop holds flock(2) on
                                 state/dispatch-watch.lock for its whole life,
                                 so one loop per RHQ_HOME is the kernel's rule
                                 and a second --watch refuses rather than
                                 double-dispatching the queue; it also stamps
                                 state/dispatch-watch.pid — which pid, since
                                 when, under what argv, for the operator and
                                 never as evidence
                                 the loop WRITES state/dispatch-watch.log
                                 itself, one .1 generation past 5 MiB: the
                                 fleet's retrospective record is a property of
                                 the process, not of whoever piped into it, so
                                 do not tee into that file
      --watch-status           is a --watch loop of this RHQ_HOME running?
                                 one line, read from the lock, naming the log
                                 and how long ago it was written:
                                   watch-loop: running (pid N, since T) · log <p>, written 12m ago
                                   watch-loop: none (<lock> is free) · log <p>, absent
                                 The LINE is the answer; the exit status says
                                 only whether the question could be asked.
                                 Reads no bd and no herdr —
                                 plugin/autostart.sh asks it at every herdr
                                 server start to tell a live loop from a
                                 restored husk
                               config plan_guard_<window>: (percent, one key
                                 per rate window the provider adapter reports;
                                 a name it does not report is named on stderr)
                                 park the beads that would spend the plan's
                                 rate windows above this percentage; beads
                                 whose own runtime is not on that meter launch
                                 ungated (ADR 0013 §3), and no bead's runtime
                                 is changed to keep paid work going — that
                                 choice is the operator's, on the PID or
                                 --runtime (ADR 0010 §1).
                                 unset = off, unreadable = no-op — except under
                                 --watch, where plan_guard_blind_max: (10m,
                                 0 = never) ends quiet tolerance once the last
                                 good reading is that old. Past it (ADR 0018)
                                 the pass parks on-meter beads when
                                 budget_pass:/budget_day: are unset — the last
                                 armed brake fails closed — and runs loudly
                                 under those caps when they are set, until one
                                 reading succeeds
                               config budget_pass:/budget_day: (API-equiv $)
                                 ADR 0003 Dial E: at 80% of a window a standard
                                 session steps down to fast (parity permitting,
                                 never below tier_floor: or a pinned tier), at
                                 100% dispatch stops with a line per bead;
                                 both unset = dormant, nothing is even scanned.
                                 budget_pass: measures one dispatch_epoch:
                                 (default 1h, wall-clock aligned — ADR 0028 §2),
                                 which -n also bounds launch attempts per.
                                 Arming either also arms the blind plan
                                 guard's degrade (ADR 0018) — and an
                                 unreadable cost scan is not $0 spent, so it
                                 parks there and says so on stderr elsewhere
                               config load_guard: (1-min load average)
                                 skip the whole pass above it, a witness line
                                 naming the load and a second naming the top
                                 CPU burners (orphans flagged), and refuse
                                 every session launch —
                                 posse new, relaunch, recipes — while the
                                 box is over — a box far above its core count
                                 cannot fork, and every spawn on it hangs
                                 silently. Default 25, which assumes ~8 cores;
                                 load is not core-normalised, so set it from
                                 your own quiet baseline. 0 = off. Running
                                 sessions are never touched, and an unreadable
                                 load gates nothing

catalog:
  posse envs                     list env sets (key names only)
  posse env edit <name>          open an env set in $EDITOR, creating it if missing (alias: new)
  posse env rm <name>            remove an env set (alias: delete)
  posse refresh                  ADR 0019 D4 — credentials: what this box has, where
                                 each one lives, when it dies, and the fix. The one
                                 credential WRITE in posse, and the operator's own
                                 hand is the only thing that performs it: it refuses
                                 without a TTY and under RHQ_PERSONA, and every crew
                                 PID adds Bash(posse refresh:*) to deny: (the seed's
                                 example PIDs ship that line; a hired crew PID is the
                                 operator's own file to keep it in).
                                 No argument = the report, and nothing is written.
  posse refresh <runtime> [session|meter] [--env-set <name>] [--paste] [--expires <YYYY-MM-DD>]
                                 session: runs the runtime's own mint (claude
                                 setup-token — its browser flow is the human gate),
                                 then writes the pasted token into the env set, 0600
                                 in a 0700 dir, above a '# minted=' stamp and a
                                 '# expires=' one only when --expires says so — posse
                                 cannot ask a setup-token when it dies and reports
                                 what it cannot tell as exactly that. --paste skips
                                 the mint for a box with no browser. A metered key
                                 (ANTHROPIC_API_KEY, or an sk-ant-api… value) is
                                 refused on the money line.
                                 meter: writes NOTHING and never will — the rotating
                                 OAuth token's only writer is the runtime's own login
                                 loop, and it prints where that store is instead.
  posse agents                   list personas
  posse runtimes [--probe]       list launch profiles (claude/codex/grok/bob + runtimes/*.yaml),
                                 with per-tier model availability under each profile whose
                                 egress: names the model catalog host (ADR 0039 D3b).
                                 --probe re-reads that catalog now instead of ruling off
                                 the shared snapshot; a live 429 cooldown is still honoured.
  posse runtime check <name>     the ADR 0013 dispatch-contract grid for one launch profile,
                                 then the ADR 0012 D4 preflight (exit 1 on a blocking gap):
                                 launch/promptable/work/record/settle/account, who declared each,
                                 and what a missing stage costs. Undeclared reads loud, not silent.
  posse runtime probe <name>     the ADR 0032 live wall probe for a template-only profile:
             [--timeout 4m]      one turn on the CLI with a scratch PID carrying a canary deny,
             [--keep]            read for four observables (shim precedence, refusal through
                                 direct/sh -c/script, unattended turn, herdr detection) and
                                 recorded in state/runtimes/<name>/probe.json. Until it passes,
                                 Bash(...) denies on that runtime are "assumed, not measured" and
                                 degrade the launch. Exit 1 when it fails. --keep leaves the pane.
  posse runtime drift            every launch profile's skills_verified: against the CLI
                                 installed right now (ADR 0007 §6c) — one line each, and an
                                 EXIT CODE: 0 clean, 1 a drift (or a profile that will not
                                 load), 2 nothing could be measured. Takes no name: the two
                                 per-runtime readers of this fact are both display and both
                                 exit 0, which is how bob's 2.0.5 → 2.0.7 was found by an
                                 mtime instead (ranger-base-f5jbs). Changes no launch — §6c
                                 still reports and never refuses one.
  posse runtime filing <name>    print the upstream detection filing posse CARRIES for that
             [--out <dir>]       profile — ADR 0060 D2's draft manifest, pane snapshots and
                                 covering note, embedded in this binary, which is why the verb
                                 works on a brew install with no checkout beside it
                                 (ranger-base-mhv7j). Stdout is the note alone, so it pipes;
                                 --out writes the whole package into an empty directory.
                                 Nothing here is published — the operator sends it.
  posse skills                   list bound skills (RHQ_HOME/skills) and the PIDs that bind them
  posse skills list              the same listing; the sub-verb is optional
  posse gates <persona>          the persona's L1 gate shims (from deny:), the seatbelt
                                 writable set with ADR 0015 §2's constitution check
                                 over it, and refusals.log. Re-renders the shims; from
                                 a caged seat, where that dir is read-only, it reports
                                 what is on disk and says so instead of dying
  posse gates install-hooks [dir...] [--chain]
                                 L3: .git/hooks/pre-push refusing git push under RHQ_TOOLS_DENY,
                                 and prepare-commit-msg refusing an unqualified commit from any shell
                                 plus ops-class content added to .beads/*.jsonl in a repo that
                                 config beads_visibility: does not mark private (unmarked = public).
                                 Both slots are attempted even if one is foreign. --chain takes over
                                 a slot occupied by bd's own shim (# bd-shim v1) instead of refusing:
                                 bd's shim moves to bd-<slot>, ours goes to posse-<slot>, and the
                                 real slot gets the process-and-status dispatcher (INSTALL.md §9).
                                 A hook that is neither ours nor bd's is still refused.
                                 SEVERAL repos install one each, reported under a header naming
                                 the repo and counted at the end; exit 1 if any one of them
                                 refused or failed, and every other one is still attempted. No
                                 argument = the cwd's repo. A positional that looks like a flag
                                 is a usage error, never a repo path (ranger-base-jamt2).
  posse gates managed-hooks [dir]
                                 ADR 0052 D1's classification, read-only: is this repo's hook
                                 dispatch path one posse must not write in (absolute, outside the
                                 repo, and unwritable by this uid)? Exit 0 managed — printing the
                                 line every posse caller prints about it — exit 1 not. Nothing is
                                 written or probed beyond one create-and-remove in the directory.
  posse gates render-probe [dir]
                                 ADR 0023's BEHAVIOUR half alone (ADR 0092 D4 amendment 3),
                                 read-only: does THIS BINARY's own render of each L3 slot still
                                 refuse the operation it gates? The renders are written to a
                                 private 0700 temp dir and exec'd from there — no hook is
                                 written and nothing at a dispatch path is read, so identity
                                 (whose bytes hold the slot) is not asked at all. Exit 0 every
                                 render refuses, 1 one of them does not, 2 it could not be
                                 asked. dir defaults to the posse source checkout; it is the
                                 cwd the renders run in, so a non-repository is exit 2.
                                 posse upgrade runs this through both binaries around its
                                 swap, and rolls back on a new non-zero answer.
  posse gates adr-census [files...]
                                 ADR 0051's on-demand audit — nothing runs it for you — over every
                                 line of every docs/adr record (default docs/adr/*.md and
                                 docs/adr/*.probe.sh at the repo root). Prints ADMITTED/REFUSE per
                                 file and one summary — judged N
                                 distinct tokens: A ancestors, T admitted by twin, R refused —
                                 exit 1 when R>0; judges nothing, and says so, when the main
                                 checkout is detached. Findings are review inputs: unjudged is not
                                 clean, and clean is not a landing claim.
  posse gates wrap <persona> [` + posse.GatesWrapNoShell + `] [` + posse.GatesWrapProbe + `] -- <cmd>
                                 L4's INNER command (ADR 0002 §3): rendered onto the engine's
                                 line by the host and run by the image's own Linux posse, not
                                 typed by hand. It renders gates/<persona>/ from RHQ_TOOLS_DENY
                                 against the image's PATH and shell, then BECOMES the runtime
                                 behind them — so on success it never returns. The two flags
                                 are the host's to pass, and are named here because an
                                 operator reading a rendered launch line meets them: ` + posse.GatesWrapProbe + `
                                 renders nothing and prints the dir it would have rendered
                                 into, which is how "posse cage" tells an image that knows
                                 this entry point from one merely carrying some posse;
                                 ` + posse.GatesWrapNoShell + ` says this runtime opts out of the
                                 gate shell (ADR 0009 §2)
  posse gates bd-line -- <bd argv>
                                 ADR 0072 D1's write-time judge on its own, kept for any future
                                 caller that wants it unlocked; the bd shim's own arm calls
                                 "gates bd-write" instead (below), which runs the same judge
                                 under ADR 0073's lock. Finds the store the way bd does
                                 ($BEADS_DIR, else beadsHome(cwd)), projects the line the write
                                 would leave with ProjectBdWrite, and refuses (exit 1, bd not
                                 run) only when it would cross bd's 64 KB scanner limit. Silent
                                 exit 0 whenever it cannot judge — no store, no exact id, text
                                 on stdin.
  posse gates bd-write --real <bd> -- <bd argv>
                                 ADR 0073 D2 — the bd shim's write-verb tail, exec'd for every
                                 write verb instead of calling bd directly; never typed by hand.
                                 Takes D1's per-store flock on an fd that survives the exec
                                 below, runs the same line-cliff judge as "gates bd-line" under
                                 that lock, then syscall.Exec's <bd> so it inherits the lock —
                                 held for exactly as long as bd runs. On success this call has
                                 become bd; it returns only on a refusal (exit 1: the lock timed
                                 out, or the line cliff) or a usage error.
  posse gates vuln-private-scan [--message]
                                 ADR 0024 D2 check 4 — the commit-guard hook's own judge, piped
                                 the staged markdown additions or the cleaned commit message on
                                 stdin, never typed by hand. Prints one line per currently OPEN
                                 vuln-private bead named with more than its bare id (AGENTS.md
                                 "Landing the plane"); exit 1 then, else silent exit 0 — no bd on
                                 PATH, no store, no open vuln-private bead, and nothing on stdin
                                 all fail open rather than refuse (ADR 0068's lockout lesson: a
                                 refusal over "could not find out" has no remedy to name).
                                 --message says the text is the commit MESSAGE; without it the
                                 text is the staged diff's added lines and one leading + per
                                 line is discounted as the diff marker. Only the caller can tell
                                 those apart — a + is a markdown bullet in the one and a diff
                                 marker in the other (ranger-base-gi6ge).
  posse gates push-scan <remote>
                                 The pre-push hook's credential judge, piped git's ref list on
                                 stdin, never typed by hand. Reads every commit the push carries
                                 that the remote lacks — never the tree — for a credential shape
                                 (the landing gate's table) and refuses with exit 1, naming the
                                 shape, file, line and commit and never the value.
                                 POSSE_PUSH_CREDENTIAL_READ=<bead-id> passes a hit once read, and
                                 the pass is logged to <git-common-dir>/posse-push-overrides.log
                                 (ranger-base-i4c9y).
  posse cage [<persona>]        L4: the container engine, its image, and what a
                                 caged launch of that persona would mount and forward
  posse cage build [dir] [--runtimes "<npm pkgs>"]
                                 build the cage image from a posse checkout
                                 (cross-builds the Linux posse and bd it carries)
  posse cage down <persona>      take down that persona's egress networks and proxies
                                 (the launch's own watcher does this when a cage exits)
  posse scorecard [<persona>]    per-persona outcome metrics from bd data
                                 (closed/reopened/held/blocked, age at close,
                                 filed/rejected; each PID metric id computed, or
                                 declared with what bd would need), then the shop
                                 pulse: closes/day against the 7d median, the open
                                 pile by class (feature/bug/debt/unclassified) with
                                 P1/P2 per class, and created-vs-closed per day
  posse scorecard --catalog      the derived metric catalog: every id the PIDs
                                 and config metric_ids: declare, computed or not
  posse cost [--since <date>] [--project <substr>]
                                 API-equiv $ per bead from every provider with a
                                 cost adapter, by tier/persona/day; a runtime
                                 without one is reported as uncounted, not $0;
                                 plus the plan's own rate windows when readable
                                 and the budget_pass:/budget_day: caps in force
  posse cost --plan              just the plan's rate windows, no transcript scan
                                 (shared reading; exits 1 when unreadable)
  posse agent new <name>         scaffold a persona (PID shape) and open it in $EDITOR
  posse agent edit <name>        open an existing persona in $EDITOR
  posse agent check [<name>|--all]  lint PIDs against the ADR 0001 contract (exit 1 on findings)
  posse memory <persona>         edit the persona's standing orders ($EDITOR)
  posse recipes                  list recipes
  posse init                     seed ~/.config/posse from the built-in examples
                                 (examples/ beside the binary wins, for dev builds)
  posse promote [<dir>] [--dry-run]
                                 ADR 0015 §3 — put the constitution in force: copy
                                 the promoted set —
                                 ` + posse.PromotedProse("") + `
                                 — from the constitution repo AT HEAD into the
                                 home and record {source, sha, sha256/file} in
                                 promoted.json beside them. Prints the diff since
                                 the last promote, so what is ratified is a diff
                                 and not a vibe. Refuses on a dirty promoted path
                                 (nothing uncommitted is ever in force) and under
                                 RHQ_PERSONA. It also REMOVES what the commit does
                                 not carry, printing each removal: a file you put
                                 at the home by hand — a runtimes/ overlay
                                 especially, the file that decides which model a
                                 tier launches on (ADR 0039 D2) — leaves, loudly,
                                 rather than quietly staying in force. Never
                                 creates, copies or touches envs/ (§7: gitignored
                                 secrets, no commit to promote from), state/ or
                                 personas/. <dir> defaults to the last promote's
                                 source, then config constitution:.
                                 Every launch re-hashes the promoted set against
                                 promoted.json: dispatch refuses on a mismatch,
                                 an interactive launch warns DEGRADED.
  posse upgrade [<sha>]          ADR 0092 — install a commit of posse over the
                                 binary this command is running out of. <sha>
                                 defaults to refs/remotes/origin/main in the posse
                                 source checkout (config posse_repo:, else beads:,
                                 else the binary's own build stamp), and MUST be an
                                 ancestor of it: only a commit the coordinator has
                                 PUSHED may be installed, because that push is the
                                 record that posse-land-check and the vuln-private
                                 scan ran. This verb never fetches. It also refuses
                                 a sha that is not a descendant of the installed
                                 binary's stamp — going backwards is a rollback, and
                                 a rollback is the one coreutils command this prints
                                 before it swaps. Then: make test at that sha in a
                                 fresh detached worktree (red, or no answer, refuses
                                 before anything is written), clean-build there, keep
                                 the live binary as <target>.prev, and rename(2) the
                                 new one over the target — never install(1), which
                                 unlinks first and leaves a window in which a launch
                                 execs a missing or short file (MEASURED). Epilogue
                                 is make install's. One box-wide flock, so two
                                 upgrades never overlap; it runs for as long as the
                                 suite does, so background it and wait on its pid.
                                 WHO: config install_delegate: names the one persona
                                 that may run it. No key refuses every persona; the
                                 operator (no RHQ_PERSONA) may always run it.
  posse upgrade --classes        ADR 0092 D4 rule 4 — print this binary's own upgrade
                                 partition and install nothing: one marked line per
                                 posse status condition row, upgrade-class: <row>
                                 <shop|binary|install>, sorted. Read-only — no flock, no
                                 install_delegate: fence, no git and no worktree, so any
                                 binary may be asked it at any time. An installing posse
                                 upgrade asks the NEW binary this after the swap and
                                 classes by its answer the rows its own table cannot
                                 name (D4 rules 5-6). Asked is the upgrade-class: mark
                                 and never the exit code: a binary without the flag
                                 prints nothing here and exits non-zero (MEASURED).

governance:
  posse status                   the condition set: what needs a human right now,
                                 URGENT (the shop is stopped) before LANE (one bead
                                 or session is). Computed live from the stores that
                                 own each fact — herdr, bd, the plan endpoint, the
                                 watch loop's flock, state/pause.yaml — so it depends
                                 on no loop and reports a dead one itself. Exit
                                 non-zero when the set is non-empty OR a store could
                                 not be read (unknown is not an all-clear). Carries
                                 the shop pulse under the header — closes today
                                 against the 7d median, the open pile by class and
                                 its P1/P2 share, in place of any raw open count
                               config attn_question_age: (4h) how long a
                                 -l question / -l risk bead may sit open
                               config attn_guard_stuck: (2h) how long the plan
                                 guard may skip before a skip becomes a condition
                                 (the streak is the --watch loop's own; a fresh
                                 shell has none and reports no G4)
                               config attn_parked_age: (336h = 14d) how long a
                                 question or risk bead parked with NO END DATE
                                 stays quiet before G3 reports it forgotten.
                                 Nothing in bd re-surfaces such a park on any
                                 store class, so this is the only thing that
                                 makes an indefinite one loud again; a DATED
                                 park is re-surfaced by its date and this
                                 never reaches it. Go's grammar has no day
                                 unit, so 14d is a typo. 0 means every tick
` + backupHelp() + `                               config verify_box_max_age: (26h) how old the
                                 last scripts/verify-box.sh verdict may be
                                 before governance row G10 calls it STALE. A
                                 daily schedule plus two hours of slack;
                                 checked-recently-and-clean is the only green,
                                 so a schedule that stopped and a run that
                                 died before writing its verdict both surface
                                 here. The verdict and its age are a line in
                                 "posse status"; the row is in the cockpit's
                                 GOVERNANCE block too. State file
                                 state/verify-box.yaml, launchd stdout/stderr
                                 state/verify-box.log
                               config verify_box_accepted: (unset) a map of
                                 check name to the bead id that tracks its
                                 red, for a check that is red BY DESIGN while
                                 a bead is open:
                                   verify_box_accepted:
                                     verify-codex-pin: ranger-base-femsg
                                 The red stays on the G10 row and carries the
                                 bead beside it — this names a finding, it
                                 does not hide one. An entry whose check comes
                                 back ok, or that names no check the run
                                 knows, is itself a G10 row: a suppression
                                 nobody retires is a check going dark
  posse pulse wait               ADR 0093 D1 — the pulse's PRIMARY channel: block
             [--after <seq>]     until state/pulse.feed holds an entry past <seq>,
                                 print those entries, end with the line to come
                                 back with (next: posse pulse wait --after <last>)
                                 and exit 0. The coordinator arms it as a
                                 background command and its runtime re-invokes the
                                 session when the command exits, so a delivery is
                                 an EXIT and not a keystroke — nothing is typed
                                 into the pane, which is what ends the splice
                                 class rather than making it unlikely. The cursor
                                 lives here on the command line, so the waiter
                                 holds no state and a late re-arm with an old
                                 <seq> gets the backlog instead of losing it;
                                 omit --after for whatever the feed is keeping.
                                 It holds flock(state/pulse.wait.lock) for its
                                 whole life with its pid and start time inside
                                 (D3) — that held lock is what the watch reads to
                                 know a listener exists, so a SECOND waiter is
                                 refused and a waiter that cannot take the lock
                                 refuses itself rather than listening invisibly.
                                 A <seq> the feed can no longer account for (fallen
                                 off the 500-line cap, or a feed that restarted
                                 under it) prints 'gap' first and then everything
                                 kept. With nothing to say for one pulse_renag: it
                                 prints 'still:' and exits anyway — a bounded life
                                 is what makes a WEDGED waiter, which holds the
                                 lock and silences the typed path, tellable from a
                                 healthy one on a quiet shop
  posse pause "<why>"            stop dispatching until told otherwise. Writes
                                 state/pause.yaml (by:, at:, why: — the why is
                                 mandatory and is what every declining pass
                                 prints). Every pass checks it at the fire
                                 loop's entry — watch, hand-typed, cockpit d —
                                 and a pass in flight finishes first.
                                 PAUSE STOPS SPEND, NOT OVERSIGHT: the pulse
                                 keeps ticking, so a paused shop still escalates
                                 blocked sessions and aging questions, and each
                                 declining pass still runs its epilogue — the
                                 reap, the land sweep and verify-after. Nothing
                                 mechanical ever writes this file — the guard,
                                 the blind window and Dial E SKIP a pass and
                                 heal; only a human pauses. The operator, and
                                 the coordinator; a second pause keeps the first
  posse resume                   lift it. Idempotent
  posse freeze <label> "<why>"   a SCOPED pause: hold the beads under one
                                 label instead of the whole shop (ADR 0102).
                                 Writes state/freeze/<label>.yaml (by:, at:,
                                 why: — mandatory, same shape as the pause).
                                 Dispatch holds a bead that carries <label>,
                                 and a bead filed discovered-from one — one
                                 hop, never transitive — so a verify finding
                                 inherits the freeze without any seat copying
                                 a label. The fire loop and the cockpit's
                                 d key both gate on it; each pass prints one
                                 summary line per frozen label, and a bead
                                 whose lineage a pass could not read is held
                                 for that pass only. Seats already running
                                 keep running, as under a pause.
                                 REFUSED for a label that is not a
                                 plain token (it becomes the filename) and for
                                 a label this shop routes or classifies on —
                                 any PID's labels:, and the labels posse's
                                 own code and config read back off a bead
                                 (question, risk, debt, vuln-private, ci-red,
                                 launch_share_label:, verify_labels:). A
                                 freeze label must not route, and freezing a
                                 lane label would freeze all of that lane's
                                 findings. Stopping a lane is a different act
                                 and this is not it. The refusal names the
                                 site that took the label. The operator, and
                                 the coordinator; a second freeze on the same
                                 label keeps the first
  posse freeze                   list the freezes in force, with the count of
                                 open beads each one holds
  posse thaw <label>             lift one, and the whole undo. Idempotent.
                                 The labels stay on the beads: they route
                                 nothing once no freeze names them, and they
                                 show afterwards what was frozen
  posse systemd [--write] [--force]
                                 render this home's "dispatch --watch" loop as a
                                 systemd USER unit and print it (ADR 0080 D5). On a
                                 host whose multiplexer is not herdr nothing autostarts
                                 the loop — herdr's [[startup]] hook is the only arm
                                 posse has — so the unit IS the autostart: one per
                                 RHQ_HOME, ExecStart carrying this binary's absolute
                                 path and the argv this home's autostart_* keys
                                 describe, ordered After=/Requires= the unit named by
                                 autostart_multiplexer_unit: so it cannot start in a
                                 world with no socket, and Restart=on-failure. The unit
                                 goes to stdout and everything about it to stderr, so a
                                 redirect is a file. posse NEVER runs systemctl: it
                                 prints the enable line, and running it stays yours
      --write                  put it at ~/.config/systemd/user/<unit>
                                 (XDG_CONFIG_HOME wins) instead of on stdout. Refuses
                                 to replace a unit that says something else — several
                                 homes on one account write into one directory (ADR
                                 0080 D12)
      --force                  with --write, replace it anyway
                               config autostart_via: (herdr) which mechanism owns this
                                 home's loop — herdr's startup hook, or this unit. The
                                 hook stands down by name on "systemd" and this verb
                                 refuses to render anything unless the key says it,
                                 because both arming is a race the unit loses: a loop
                                 that cannot take state/dispatch-watch.lock exits
                                 non-zero, and herdr is up before the unit that is
                                 After= it (ADR 0080 D9). Absent, bare, null and ~ all
                                 read as herdr; any other value is refused by all three
                                 readers
                               config autostart_multiplexer_unit: (unset) the multiplexer
                                 server's own user unit, as systemctl prints it, suffix
                                 included. NO DEFAULT on purpose: a name no unit wears
                                 refuses the start and a name another unit wears orders
                                 the loop behind the wrong process, so the render
                                 refuses rather than guess

cockpit (herdr plugin pane — make link-plugin):
  posse cockpit                  interactive oversight: sessions blocked-first +
                                 ready beads; enter focus · p prompt · v peek ·
                                 x kill · c claim · q quit

environment:
  RHQ_HOME       config dir (default ~/.config/posse; existing ~/.config/rhq falls back).
                 POSSE_HOME is also accepted; RHQ_HOME wins when both are set
                 (transition window, ranger-base-mlc)
  RHQ_HERDR_BIN  herdr binary override (testing)
  RHQ_BD_BIN     bd binary override (testing)
  RHQ_PLAN_USAGE_URL  plan-usage endpoint override (testing; loopback hosts only —
                      asked without the account's credential, and its answer is
                      not shared with other posse processes)
`
}

func help() {
	fmt.Print(usageCatalog())
}

// backupHelp is the usage catalog's `posse backup` block: the three forms,
// `--to`, and every config key the verb reads with its default. It is a
// function rather than text inside help() because `posse backup -h` prints
// it too (ranger-base-cse63) — the one place an operator asks the CLI about
// the backup keys was the one place that did not have them, and a second
// copy of the block would be a second copy to keep true.
func backupHelp() string {
	return `  posse backup [--to <dir>]      archive the store of record (the queue repo's
                                 git history as a bundle, its beads db staged
                                 through sqlite's online backup API, and the
                                 jsonl projections) plus the constitution home
                                 (` + posse.PromotedProse("and") + `, promoted.json).
                                 envs/ and secrets/ are NEVER archived. The
                                 archive is read back and verified BEFORE it is
                                 named, so a published archive is a green one
                                 ON-BOX ONLY: a URL, an scp-style host:path, a
                                 UNC path, or any volume the kernel does not
                                 report as local is refused, and there is no
                                 flag that lifts that (ADR 0036 §3)
      --to <dir>               write to this directory instead of backup_dir:
  posse backup status            age of the newest on-box archive, how many
                                 there are, where, and whether anything is
                                 scheduled to write one. Non-zero when it is
                                 older than backup_max_age: (or when backup is
                                 armed and there is no archive at all)
  posse backup verify [--archive <path>]
                                 re-open an archive and check every member
                                 against the manifest it carries (default: the
                                 newest). Extracts nothing
                               config queue_repo: (unset) the store of
                                 record this archives — a git checkout
                                 holding a beads store (ADR 0015 §4). It is
                                 the SUBJECT of the verb, not one of the
                                 arming keys: with it unset, "posse backup"
                                 refuses, "posse backup status" is non-zero
                                 and names it, and every scheduled tick
                                 refuses the same way. Set it, or remove the
                                 backup_* keys to disarm the row
                               config backup_dir: (<home>/state/backup) where
                                 archives go — refused unless it is on this box
                               config backup_interval: (unset) arm a ticker
                                 inside the "dispatch --watch" loop: every
                                 interval it asks how old the newest archive
                                 is, and backs up only if it is older than
                                 that. Level-triggered, so restarting the loop
                                 never double-runs; "posse pause" does not stop
                                 it. Unset schedules nothing (ADR 0036 §4)
                               config backup_max_age: (2x backup_interval:, or
                                 48h with no schedule) when the newest archive
                                 becomes a governance condition. The
                                 age is a line in "posse status"; past the max
                                 it is a LANE carry-over row there and in the
                                 cockpit's GOVERNANCE block. Not a G-row: ADR
                                 0036 §6 asked for the fact on the surface,
                                 not for a number
                               config backup_keep: (3) archives kept on box;
                                 pruning only ever runs after a NEWER archive
                                 has verified
                               config backup_min_free_mb: (384) refuse rather
                                 than fill the disk
`
}

// runtimeSet renders one side of the gates report's Rex admission split.
// "(none)" rather than a blank, because an empty list is an answer — on a
// Rex instance with no admitted runtime, every launch is refused, and a
// trailing colon with nothing after it reads as a bug in the report.
// reportedVersion renders what a CLI answered to `--version` for the line
// above: the line itself, or the fact that there was no answer. An empty
// string printed bare would read as a release called nothing.
func reportedVersion(got string) string {
	if got == "" {
		return "no --version answer"
	}
	return got
}

func runtimeSet(names []string) string {
	if len(names) == 0 {
		return "(none)"
	}
	return strings.Join(names, " ")
}
