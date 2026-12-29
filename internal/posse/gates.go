package posse

// Gates L1 (ADR 0002 §3): the wall for shell-verb denies, outside any
// runtime. At every persona launch the PID's deny: rules of the shape
// Bash(<cmd> <prefix>:*) / Bash(<cmd> <prefix>) / Bash(<cmd>) are rendered
// into RHQ_HOME/state/gates/<persona>/bin/<cmd> — a POSIX sh shim that
// refuses when argv matches (message, exit 1, a line in refusals.log) and
// otherwise execs the real binary resolved at render time. Rendered fresh
// each launch: the PID is the source of truth, nothing hand-edited there
// survives. The shim dir is prepended ON THE TYPED COMMAND LINE
// (PATH=<bin>:$PATH <cmd>) rather than in the workspace env, because macOS
// path_helper reorders PATH when the pane shell starts. On every runtime,
// claude included: --disallowedTools is the polite refusal in front of the
// shim's hard one (L0Spellings widens the PID's deny list so it fires on
// the same argv this shim does — rangerhq-3mc). Known holes are why L3
// (pre-push hook, rangerhq-8s4) exists for git push: /usr/bin/git and
// command -p. L3 catches those in hooked repos; elsewhere they belong to the
// seatbelt/container tier, not this matcher. A *git alias* used to be on that
// list: `git p`, where the operator's gitconfig says alias.p = push, reached
// the shim as the token `p`. The hook-skip arm now resolves a non-builtin verb
// with `git config --get alias.<tok>` under the call's own options and env
// (ranger-base-z8kym). The verb deny rules are re-run on each expansion
// (renderAliasDeny, ranger-base-d4bk4), so `git p` is refused as a push. A
// `!` shell alias is refused outright.
//
// A deny naming a subcommand (Bash(git push:*)) is NOT matched at argv[1]:
// git and its kind accept global options before the subcommand, so
// `git -C <repo> push` walked straight past a positional matcher and out
// of every repo without our pre-push hook (rangerhq-2zm). The shim skips
// the command's leading global options — consuming the values of the ones
// that take a separate argument, from a per-command table — and matches
// the first non-option token. Commands with no table are matched
// best-effort and parity says so rather than claiming the gate.
//
// THE HARNESS IS NOT EXEMPT. The shim dir goes on the PATH of the pane, so
// `posse` typed inside a persona pane inherits it and every binary POSSE
// itself execs by BARE NAME resolves through the shims too. Measured
// (ranger-base-r64): posse's own keychain read — `security
// find-generic-password`, the darwin credential adapter in credential.go —
// was refused by the crew's Bash(security:*) deny, blinding the plan guard
// and silently UNKNOWN-ing the launch preflight. That is not a hole in the
// wall (nothing leaked; the deny worked), but it means a gate rule aimed at
// a persona also aims at us.
//
// That adapter now execs /usr/bin/security absolutely (ranger-base-ypf5), so
// it is no longer gated: the deny aims at what a persona may run, not at
// posse's own monitoring reads, and an absolute path is the documented way
// past L1. The GateRefusal type it reads off the stderr line below stays —
// it is the regression guard that keeps a return to a bare name from being
// misread as a credential outage again, and it remains the diagnosis for
// anything here that still execs a shimmable binary by name.
//
// EVERY LAYER HERE MATCHES ON THE TYPED WORD, so a command with two names
// on PATH is two commands to this matcher. The build gives `posse` exactly
// one: the `rhq` alias `make install`/`make link-plugin` used to write for
// continuity across the rename (rangerhq-tyay) is no longer created
// (ranger-base-igup). Two inodes from before that change survive on the
// operator's box until ranger-base-6y83's window, and a rule spelled
// Bash(posse …) does not fire on `rhq …` while they do. The rule outlives
// them: any second name reaching this binary — alias, wrapper, leftover
// symlink — is a second command here, so a PID that denies the harness by
// name must be spelled for every name that resolves to it.

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
)

// shimRule is one deny rule as the shim sees it: the words that must lead
// argv (after the command), whether the match is exact (no further args)
// or a prefix (`:*`), an optional qualifier that makes the match NEGATIVE,
// and the original rule text for the message.
type shimRule struct {
	Words  []string
	Exact  bool
	Unless string // `... unless <tok>`: refuse unless argv carries <tok> with an operand
	Rule   string
}

// Verb reports whether the rule keys on a subcommand — its first word is a
// plain token, not an option. Those are matched after the command's global
// options are skipped; rules that lead with an option (Bash(rm -rf /)) are
// a literal argv prefix and are matched where they are written.
func (r shimRule) Verb() bool {
	return len(r.Words) > 0 && !strings.HasPrefix(r.Words[0], "-")
}

// Lead and OptTail split a verb rule into the words matched BY POSITION and
// the trailing long options matched by MEMBERSHIP in what follows them.
//
// `Bash(bd sync --full:*)` rendered as a test of $1 against `sync` and $2
// against `--full`, which reads the flag as if it had a position. cobra
// does not give it one: `--full` is a plain flag on `bd sync`, so any other
// flag in front of it moved it out of $2 and past the wall — `bd sync
// --push --full` and `bd sync --dry-run --full` both RAN (**MEASURED** on
// the rendered shim, ranger-base-vct2). Same class as rangerhq-2zm one
// level down: there it was a global option before the VERB, here it is any
// option before the FLAG, and `bd sync --full` is the one spelling of sync
// that commits AND pushes.
//
// The split is where the option run starts, so a rule naming a
// sub-subcommand (`bd dep relate --x`) keeps `dep relate` positional.
//
// Only LONG options are taken this way. A short one clusters (`-qf` is `-q
// -f`), and a cluster interacts with the verb's own value-taking short
// options in ways no rule in ADR 0015 §3 needs today; such a rule keeps the
// positional matcher and matcherFor stops calling it faithful, rather than
// getting a membership test that quietly misses `-qf`.
func (r shimRule) Lead() []string {
	if !r.Verb() {
		return r.Words
	}
	for i, w := range r.Words {
		if strings.HasPrefix(w, "-") {
			return r.Words[:i]
		}
	}
	return r.Words
}

// optWords is everything after the lead — the option run, plus anything
// written behind it.
func (r shimRule) optWords() []string {
	return r.Words[len(r.Lead()):]
}

// OptTail is the option run when every word in it is a LONG option, else
// nil. Nil is the signal to match the whole rule positionally, exactly as
// before — and matcherFor reads the same two calls to tell a rule that has
// no option run (faithful) from one whose run it declined (best-effort).
func (r shimRule) OptTail() []string {
	if !r.Verb() || len(r.optWords()) == 0 {
		return nil
	}
	for _, w := range r.optWords() {
		if !strings.HasPrefix(w, "--") {
			return nil
		}
	}
	return r.optWords()
}

// globalValueOpts lists, per command, the options that may appear BEFORE
// the subcommand AND take their value as a separate argument — the ones
// that must be consumed in pairs or the value is mistaken for the
// subcommand (`git -C <repo> push`). Options taking `--opt=value`, and
// boolean ones (-p, --no-pager, --bare, --literal-pathspecs…), need no
// entry: any other leading `-token` is skipped singly.
//
// `git --exec-path` is deliberately absent: bare, it prints and exits
// without consuming the next word, so treating it as a pair would hide a
// following `push` from the matcher.
//
// An entry with NO options is meaningful and not a placeholder: it declares
// that the command has no global option taking a separate value, which makes
// its subcommand rules exactly matchable and lets parity claim them realized.
// posse is such a command, and it is one by construction — `main()` reads
// argv[1] as the subcommand with no global flag parsing at all, so
// `posse -x promote` is not "promote behind an option", it is the unknown
// command `-x` (**MEASURED**, cmd/posse/main.go). Without the entry every PID
// carrying ADR 0015 §3's `Bash(posse promote:*)` launched DEGRADED on every
// runtime × cage (measured on the live gates report, ranger-base-o943).
var globalValueOpts = map[string][]string{
	"git":   {"-C", "-c", "--git-dir", "--work-tree", "--namespace", "--super-prefix", "--config-env", "--attr-source"},
	"posse": {},
	// bd 0.49.1 (0d99d153) has eighteen global options — not the seven the
	// az93 write-up counted — and exactly these four take their value as a
	// separate word (**MEASURED**, `bd --help`). The other fourteen are
	// booleans and skip singly. Without this entry `bd --db /tmp/x daemon
	// stop` resolves to the verb `/tmp/x` and the shim waves it through,
	// which is the same hole in the wall that a `Bash(bd daemon:*)`
	// permission rule has in the typed line (ranger-base-3bqn, from az93).
	"bd": {"--actor", "--db", "--dolt-auto-commit", "--lock-timeout"},
}

// verbValueOpts is globalValueOpts one level in: per "<cmd> <lead words>",
// the options of THAT SUBCOMMAND which take their value as a separate word.
// The membership scan for an OptTail rule must consume them in pairs or an
// option's VALUE is mistaken for the denied flag — `bd sync -m --full` is a
// commit message, not a full sync (**MEASURED**, `bd sync --help`, bd
// 0.49.1: `-m/--message string` and `--set-mode string` are its only two).
//
// Keyed the way the rule is written, like qualifierSpoilers: `Bash(bd sync
// --full:*)` looks up "bd sync".
//
// A MISSING entry is not a hole and does not cost the parity claim: nothing
// is paired, so an option's value that happens to be spelled like the
// denied flag is refused too. The wall stands wider than the rule — the
// cheap error of this class, one respelling away — rather than not standing.
// `Bash(git push --force:*)`, the other flag rule ADR 0001 ships, has no
// entry for exactly this reason: git's parse-options separates required
// from OPTIONAL arguments (`--repo=<r>` takes a following word,
// `--force-with-lease` does not), and no entry is better than one guessed.
// Whoever measures git's belongs here. An entry with NO options declares,
// like posse's above, that the subcommand has none.
//
// The other residual this table cannot fix is SPELLING, not position: git
// accepts every unambiguous prefix of a long option, so a rule naming a git
// flag may have to carry the abbreviations too. That is the spoilers'
// `LongMin` + longArms mechanism (ranger-base-l1at, landed), and a DENIED
// flag has no equivalent because the one denied git flag ADR 0001 ships
// needs none — **MEASURED**, not derived (ranger-base-0zln, git 2.50.1 /
// Apple Git-155).
//
// It could not be measured on `push`: every PID carrying the rule denies
// the verb, so `git push --forc` is refused by this shim before git's
// parse-options ever sees it — the gate working, not the answer. It was
// measured on `git switch`, whose table has the same shape and the same
// option NAME, with the exact option declared TENTH after its longer
// sibling (`-C, --force-create` at position 2, `-f, --force` at 12):
//
//	git switch --force          fatal: missing branch or commit argument
//	git switch --forc           error: ambiguous option: forc (could be
//	                            --force-create or --force)      [exit 129]
//	git switch --for/--fo/--f   the same ambiguity error
//	git switch --force-c        resolves to --force-create
//
// Two rules, both measured there. An EXACT long name wins outright even
// when a longer sibling is declared ahead of it, so `--force` reaches the
// command. And a proper prefix matching more than one name is refused BY
// GIT, exit 129, before the command runs. `git push`'s table carries three
// names under `--force` — `--force`, `--force-with-lease`,
// `--force-if-includes`, all three present in this binary (`strings`) and
// in the git-push(1) it ships — plus `--follow-tags`, so every proper
// prefix of `--force` (`--forc`, `--for`, `--fo`, `--f`) is ambiguous and
// git rejects it itself. The wall does not have to. This does not rest on
// push's table being exactly as documented either: options can only ADD
// ambiguity, never remove it, so ONE `--force-*` sibling suffices and
// there are two.
//
// So the spelling set for `--force` closes at the long form and
// `--force=value`, which is what renderFlagIn already emits. `--force=1`
// is not a git spelling (`error: option 'force' takes no value`, measured
// the same way): refusing it is the wall standing wider than the rule, not
// a way through it. Do not build longArms for a denied flag until some
// rule needs it, and not then without a per-option measurement.
//
// What is NOT closed by any of that is a spelling the RULE does not name.
// At least FOUR force-push and none carries the token `--force`
// (**MEASURED**, git-push(1) as this install ships it, read rather than run
// because every PID carrying the rule denies the verb) — a floor, not a
// count: it is however many this comment's author found in one manpage, not
// a claim that git-push(1) holds no more:
//
//   - `git push -f`. `-f, --force` registers `-f` as a SEPARATE short name,
//     so it is not a prefix of anything and the ambiguity result above says
//     nothing at all about it. It clusters, too: `-qf`.
//   - `git push --force-with-lease`, which disables the same ancestry check
//     under another name. (`--force-if-includes` is NOT a fifth: the page
//     calls it "an ancillary option along with --force-with-lease" — a
//     safety check on a force that is already happening.)
//   - `git push origin +main`: "All of the rules described above about
//     what's not allowed as an update can be overridden by adding an the
//     optional leading + to a refspec (or using --force command line
//     option)."
//   - `git push --mirror origin`: "locally updated refs will be FORCE
//     UPDATED on the remote end ... This is the default if the
//     configuration option remote.<remote>.mirror is set" (ranger-base-e7eo).
//     Under that config a bare `git push origin` force-updates with no
//     option and no refspec in the argv at all — the `+main` lesson one
//     step further out, and the strongest argument that the wall belongs on
//     the verb.
//
// That is the rule's scope rather than the shim's fidelity, so matcherFor
// may still claim it.
//
// ranger-base-zs6b DECIDED it, and decided NOT to widen the wall here. An
// alias set per denied option cannot close this hole: a wall that decides
// how an OPTION is spelled has nothing to match in `+main`. Measured, not
// argued — building the alias arms moves `-f`, `-qf` and
// `--force-with-lease`, and leaves `+main` walking through. It buys every
// spelling that IS an option and still not the one that is not, and then
// READS like a force wall, which is worse than a residual written down.
//
// The rule that means "no force-push" is `Bash(git push:*)`, and every PID
// in examples/agents carries it — asserted, not merely observed
// (TestExampleAgentsArePIDs; ADR 0001). The flag rule beside it is a label
// on the refusal, never the wall. Both halves are pinned in gates_test.go
// (TestForceFlagRuleLeavesSpellingsThatTheVerbRuleCloses) and, for `--mirror`
// and the bare push it can mean, forcespelling_qa_test.go
// (TestQAMirrorIsAFourthForcePushSpellingThatOnlyTheVerbRuleCloses): the
// residual passes the flag rule, the same argv refuses under the verb rule.
// L3 bounds the whole thing — PrePushHook matches the RULE, not the argv, so
// a session carrying either rule loses every push whatever the spelling.
//
// bd's parser abbreviates nothing — `bd list --js` answers `unknown flag:
// --js` (**MEASURED**) — which is why the spelling set for `--full` closes
// at the long form and `--full=value`.
var verbValueOpts = map[string][]string{
	"bd sync": {"-m", "--message", "--set-mode"},
}

// verbValueOptsFor returns the value-taking options of r's subcommand, with
// any option the rule itself denies removed. Denying a value-taking flag
// (`Bash(bd sync --set-mode:*)`) must not render a scan that shifts past
// that very flag as somebody's value — the deny wins over the pairing.
func verbValueOptsFor(cmd string, r shimRule) []string {
	denied := map[string]bool{}
	for _, o := range r.OptTail() {
		denied[o] = true
	}
	var out []string
	for _, o := range verbValueOpts[verbKey(cmd, r)] {
		if !denied[o] {
			out = append(out, o)
		}
	}
	return out
}

// verbKey is the verbValueOpts key for r under cmd: the command plus the
// rule's positional lead ("bd sync", "bd dep relate").
func verbKey(cmd string, r shimRule) string {
	return strings.TrimSpace(cmd + " " + strings.Join(r.Lead(), " "))
}

// spoiler names the options that SATISFY a negative rule's qualifier and
// still do the very thing the rule refuses. `unless <tok>` asks whether
// argv carries the token with an operand, which is a proxy — for `git
// commit` it is a proxy for "path-limited" — and a proxy has two kinds of
// error. A false positive (`git commit -m x --pathspec-from-file=list` IS
// path-limited and is refused) costs a respelling and leaves a way through.
// A false negative is the wall not being there. These are the false
// negatives, measured per option, and the shim refuses them by name.
//
// Opts are matched before the qualifier's own operand: after `--` every
// word is a path, and a file named `-i` is a file. Short options are
// single-letter and match inside a cluster — `git commit -im x -- b.txt`
// sweeps exactly as `-i` does (measured, git 2.39.3), and so do `-pm x`,
// `-qp` and `-sp` (measured, git 2.50.1, ranger-base-myai).
//
// What that cluster pattern must NOT reach is an option's VALUE, which is
// what ValueOpts is for (ranger-base-v3cu).
type spoiler struct {
	Opts []string // `-x` (single letter, matches in a cluster) or `--long`
	// ValueOpts are the subcommand's own options that take their value as a
	// SEPARATE word, so the scan consumes them in pairs instead of reading
	// the value as an option — the same pairing renderFlagIn does with
	// verbValueOpts, one level in. Without it `git commit -m '-i am a
	// message' -- a.txt` is refused: the message matches the `-*i*` cluster
	// arm before the scan reaches `--`, and that commit is path-limited,
	// carries no -i, and does not sweep (**MEASURED**, git 2.50.1 —
	// ranger-base-v3cu, the bug this field closes).
	//
	// Membership is a MEASUREMENT and the direction of error is not
	// symmetric. An option listed here that does NOT eat the next word is a
	// HOLE: `git commit -u -i -- f` would shift past a real `--include`.
	// One that is missing costs a false positive — a refusal one respelling
	// away. TestQAValueOptsAreGitsRequiredValueOptions asks git itself,
	// per option, which is which.
	//
	// A long option here needs a LongMin like a spoiler does, for the same
	// reason and with the opposite consequence: an abbreviation with no arm
	// is a false positive, not a hole.
	//
	// It pairs the separate-word form only. A GLUED value (`-mi`,
	// `-m'fix typo'`) is not a pair — git takes the rest of the token — and
	// renderSpoiled skips those tokens singly, which covers the value
	// option written FIRST in its token. A value option behind a boolean in
	// the same cluster (`-qmfix typo`) still reads as a cluster and is
	// refused: a glob cannot say "no earlier letter in this token also took
	// a value", and that residual fails closed with the safe form one space
	// away.
	ValueOpts []string
	// LongMin is the shortest abbreviation git resolves to a long option in
	// Opts or ValueOpts, keyed by that option. git's parse-options accepts
	// any UNAMBIGUOUS PREFIX, so `--inc` IS `--include` and an arm spelling
	// the option in full misses every abbreviation on the way to it
	// (ranger-base-l1at). Every long option in either list needs an entry;
	// without one, a spoiler's abbreviations walk past the wall and a value
	// option's abbreviations take their value back into the scan.
	LongMin map[string]string
	Why     string // completes "…, and without <opts> — <why>"
}

// qualifierSpoilers is keyed by command and subcommand, the way the rule is
// written: `Bash(git commit unless --)` looks up "git commit".
var qualifierSpoilers = map[string]spoiler{
	"git commit": {
		// Every `git commit` option that takes the shared index while
		// carrying a pathspec. The set is measured, not reasoned about, and
		// TestQASpoilerTableCoversEveryCommitOption keeps it from going
		// stale under a git that grows one more (ranger-base-myai).
		Opts: []string{"-i", "--include", "-p", "--patch", "--interactive"},
		// Every `git commit` option that takes its value as a SEPARATE
		// word, and only those: measured one option at a time against the
		// real git (`git commit --dry-run <opt>` answers "requires a
		// value" for exactly these), git 2.50.1 / Apple Git-155,
		// ranger-base-v3cu. `-S/--gpg-sign` and `-u/--untracked-files` are
		// deliberately ABSENT — their argument is OPTIONAL, so they take
		// the rest of their own token and never the next word, and pairing
		// them would shift the scan past a real `-i`. The `--no-` spellings
		// are absent for the same reason: `--no-message` takes no value.
		//
		// The last three are the UNION over the two gits in play, not a
		// property of one of them: `git commit` grew `-U/--unified` and
		// `--inter-hunk-context` (the context width of the `-v` diff) after
		// 2.50.1, and all three answer "requires a value" on git 2.55.0 —
		// the version both ci.yml runners now carry (measured 2026-09-05
		// from the bottle, ranger-base-tiidc). Carrying them is safe on the
		// older git in the direction that matters: 2.50.1 does not have the
		// option at all, so the pairing can only shift the scan inside a
		// command git itself refuses with `unknown switch` before any index
		// is touched. Leaving them out is NOT safe on the newer one — the
		// value is read as an option and a path-limited commit is refused.
		// qaCommitOptsSince carries the same fact on the pin side.
		ValueOpts: []string{"-c", "-C", "-F", "-m", "-t",
			"--author", "--cleanup", "--date", "--file", "--fixup", "--message",
			"--pathspec-from-file", "--reedit-message", "--reuse-message",
			"--squash", "--template", "--trailer",
			"-U", "--unified", "--inter-hunk-context"},
		// Measured, git 2.50.1, one prefix at a time against the real git
		// (qaGitResolves): `--inc` resolves to `--include`, `--patc` to
		// `--patch`, `--int` to `--interactive`. `--in`/`--i` are ambiguous
		// between the first and the last, and `--pat` is ambiguous with
		// `--pathspec-from-file`, so git rejects those itself and the wall
		// does not have to. The value options' minima were measured the
		// same way, on the same git, and are read the same way: shorter
		// than these, git calls ambiguous and refuses itself, so the wall
		// never sees them (ranger-base-v3cu).
		LongMin: map[string]string{
			"--include": "--inc", "--patch": "--patc", "--interactive": "--int",
			"--author": "--au", "--cleanup": "--c", "--date": "--da",
			"--file": "--fil", "--fixup": "--fix", "--message": "--m",
			"--pathspec-from-file": "--pathspec-fr", "--reedit-message": "--ree",
			"--reuse-message": "--reu", "--squash": "--sq", "--template": "--te",
			"--trailer": "--tr",
			// Measured on git 2.55.0, the only git that has these:
			// `--uni` resolves (`--un`/`--u` are ambiguous with
			// `--untracked-files`), and `--inter-` resolves — every prefix
			// up to and including `--inter` is ambiguous with
			// `--interactive`, which is why `--interactive`'s own `--int`
			// is now SHORTER than that git's boundary and stays: an
			// over-short minimum renders arms git refuses itself
			// (ranger-base-90y3c, TestQASpoilerLongMinIsGitsBoundary).
			"--unified": "--uni", "--inter-hunk-context": "--inter-",
		},
		Why: "-i/--include commits the shared index ON TOP of the named paths\n" +
			"  (rangerhq-ojnw); -p/--patch/--interactive commit it INSTEAD of them,\n" +
			"  because a fleet Bash call has no TTY and the selector at EOF picks\n" +
			"  nothing, so the commit is the other persona's staged work and only\n" +
			"  that (ranger-base-myai)",
	},
}

// qualifierPrereqs is the other git-specific fact the L1 hint carries, and
// it is a PREREQUISITE of the safe form rather than a hole in it
// (rangerhq-4pbt). `unless --` demands a pathspec, and a pathspec only
// matches a file git already has an index entry for — so the one form this
// rule permits cannot introduce a NEW file. Measured, git 2.39.3: `git
// commit -F - -- <untracked>` answers `error: pathspec '<p>' did not match
// any file(s) known to git` and exits 1 before either wall is reached, so
// neither layer gets to say anything. The persona's obvious next reach is
// `git add` + `git commit`, which IS refused — by the same message that
// just failed them. Two refusals and no way through is how the private
// GIT_INDEX_FILE recipe gets reinvented (rangerhq-8rtf, rangerhq-2f5r), so
// the route is named here rather than left to be rediscovered.
//
// Two lines, not the whole recipe: the L1 shim refuses the UNQUALIFIED form
// and cannot know whether a new file is involved, so this rides on every
// such refusal and has to earn its width. The full form, with the residual
// it opens, is in the L3 hook — which is git-specific by construction.
//
// Keyed like the spoilers, by command and subcommand.
var qualifierPrereqs = map[string]string{
	"git commit": "  a NEW file has no index entry yet, so no pathspec matches it: run\n" +
		"  `git add -- <the new paths>` first, scoped and never bare, then the\n" +
		"  same path-limited commit (measured, rangerhq-4pbt).",
}

// prereqFor returns the prerequisite line for r under cmd, or "". Only a
// negative rule has a qualifier with a prerequisite.
func prereqFor(cmd string, r shimRule) string {
	if r.Unless == "" {
		return ""
	}
	return qualifierPrereqs[strings.TrimSpace(cmd+" "+strings.Join(r.Words, " "))]
}

// spoilersFor returns the spoiler table entry for r under cmd. Only a
// negative rule has a qualifier to spoil.
func spoilersFor(cmd string, r shimRule) spoiler {
	if r.Unless == "" {
		return spoiler{}
	}
	return qualifierSpoilers[strings.TrimSpace(cmd+" "+strings.Join(r.Words, " "))]
}

// spoiledFunc is the name of the sh helper rendered for r's spoilers, or ""
// when it has none. Named for the subcommand so the rendered shim reads:
// `posse_spoiled_commit "$@"`.
func spoiledFunc(cmd string, r shimRule) string {
	if len(spoilersFor(cmd, r).Opts) == 0 {
		return ""
	}
	return shIdent("posse_spoiled", r.Words...)
}

// shIdent builds a sh function name from a prefix and some rule words, with
// everything outside [A-Za-z0-9] mapped to `_` so an option or a hyphenated
// subcommand (`rename-prefix`) cannot render an unnameable function.
func shIdent(prefix string, words ...string) string {
	name := prefix
	for _, w := range words {
		name += "_" + strings.Map(func(c rune) rune {
			if c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
				return c
			}
			return '_'
		}, w)
	}
	return name
}

// longArms are the case patterns that catch one long spoiler: every
// abbreviation git resolves to it, shortest first, ending with the option
// spelled out. min is the shortest prefix git accepts (spoiler.LongMin);
// with none, or one that is not a prefix, only the literal is caught — the
// arm is never guessed wider than a measurement.
func longArms(long, min string) []string {
	if min == "" || min == long || !strings.HasPrefix(long, min) {
		return []string{long}
	}
	var out []string
	for n := len(min); n <= len(long); n++ {
		out = append(out, long[:n])
	}
	return out
}

// flagInFunc names the sh helper that answers "does this subcommand's own
// argv carry <opt>?" for one rule and one of its OptTail options.
func flagInFunc(r shimRule, opt string) string {
	return shIdent("posse_flagin", append(append([]string{}, r.Lead()...), opt)...)
}

// renderFlagIn writes that helper: walk the segment the verb matcher is
// looking at, looking for opt.
//
// It walks the whole segment, lead words included, rather than shifting
// past them. It reads the same — a lead word is a plain token, so it is
// neither the denied option nor one of the value-taking ones — and it keeps
// the helper independent of how many words the rule's lead has, which its
// NAME (flagInFunc) does not record.
//
// Two things it must NOT call a match, both measured on bd 0.49.1:
//
//   - an option's VALUE. `bd sync -m --full` is the commit message
//     "--full", so the verb's value-taking options are consumed in pairs
//     from verbValueOpts, exactly as globalValueOpts pairs the command's.
//   - an operand. pflag stops parsing at `--`, so `bd sync -- --full` hands
//     `--full` to the subcommand as a positional and no full sync happens.
//
// …and one it MUST, which the positional matcher also missed: `--full=true`
// is the same flag (**MEASURED**: `bd list --limit 1 --json=true` prints
// the JSON that `--json` does). `--full=false` is then refused too — the
// cheap error of this class, one respelling away, versus the expensive one
// of the wall not being there.
//
// The spelling set is closed for this parser: pflag takes no abbreviations
// (`bd list --js` answers `unknown flag: --js`, **MEASURED**), which is what
// separates it from git's parse-options, where a literal arm misses every
// abbreviation on the way to the option (ranger-base-l1at). A rule naming a
// flag on a parser that DOES abbreviate needs those arms here, the way
// renderSpoiled gets them from longArms. The one git flag rule ADR 0001
// ships needs none even so: git refuses every proper prefix of `--force` as
// ambiguous itself, and `--force=1` as taking no value — **MEASURED**, see
// verbValueOpts (ranger-base-0zln).
//
// Nor does it get ALIAS arms (`-f`, `--force-with-lease`): decided against,
// measured, in the same comment. They would not close the hole they look
// like they close — `git push origin +main` force-pushes with no option to
// spell — and `Bash(git push:*)` does (ranger-base-zs6b).
//
// The arms are baked in rather than passed in a variable, following
// renderSpoiled: a glob pattern that reaches `case` through an expansion is
// one more place for the shim to mean something other than it says.
func renderFlagIn(name string, valueOpts []string, opt string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s() {\n  while [ $# -gt 0 ]; do\n    case \"$1\" in\n", name)
	if len(valueOpts) > 0 {
		quoted := make([]string, 0, len(valueOpts))
		for _, o := range valueOpts {
			quoted = append(quoted, shQuote(o))
		}
		fmt.Fprintf(&b, "      %s)\n        [ $# -ge 2 ] || return 1\n        shift 2\n        continue ;;\n", strings.Join(quoted, "|"))
	}
	b.WriteString("      --) return 1 ;;\n") // past here every word is an operand
	fmt.Fprintf(&b, "      %s|%s*) return 0 ;;\n", shQuote(opt), shQuote(opt+"="))
	b.WriteString("    esac\n    shift\n  done\n  return 1\n}\n")
	return b.String()
}

// renderSpoiled writes the sh helper: does argv, up to the first `--`,
// carry one of the spoiling options? The case arms are baked in rather than
// passed in a variable, because a glob pattern reaching `case` through an
// unquoted expansion is also a pathname expansion, and one of these
// patterns would happily match a file in the caller's cwd.
//
// Arm order is the whole design, and every line of it is load-bearing:
//
//  1. `--` first: past it every word is a path, and a file named `-i` is a
//     file.
//  2. the spoilers, so a spelling that is BOTH a spoiler and something else
//     is refused before any arm can skip it.
//  3. the value options in their separate-word form, paired — before the
//     `--*` skip, so a LONG option's value is consumed rather than left for
//     the cluster arm to read (ranger-base-v3cu).
//  4. `--*`, so `--signoff` is not read as a cluster carrying `-i`.
//  5. the value options' GLUED form, skipped singly: git takes the rest of
//     `-mi` as the message, so the token holds no option after the first.
//  6. the cluster arms, last, because everything above has already claimed
//     the tokens they would misread.
func renderSpoiled(name string, sp spoiler) string {
	var longs, shorts []string
	for _, o := range sp.Opts {
		if strings.HasPrefix(o, "--") {
			longs = append(longs, o)
			continue
		}
		shorts = append(shorts, strings.TrimPrefix(o, "-"))
	}
	// The separate-word arms: every long value option's abbreviation ladder,
	// then the short ones exactly as written. `-m` is an arm, `-m*` is not —
	// a glued value is not a pair and must not shift twice.
	var pairs, vShorts []string
	for _, o := range sp.ValueOpts {
		if strings.HasPrefix(o, "--") {
			pairs = append(pairs, longArms(o, sp.LongMin[o])...)
			continue
		}
		vShorts = append(vShorts, o)
	}
	pairs = append(pairs, vShorts...)

	var b strings.Builder
	fmt.Fprintf(&b, "%s() {\n  while [ $# -gt 0 ]; do\n    case \"$1\" in\n", name)
	b.WriteString("      --) return 1 ;;\n") // past here every word is a path
	for _, l := range longs {
		fmt.Fprintf(&b, "      %s) return 0 ;;\n", strings.Join(longArms(l, sp.LongMin[l]), "|"))
	}
	if len(pairs) > 0 {
		// The value is the next word, whatever it is spelled like. A value
		// option with nothing after it is not a pair and not a spoiler
		// either: git rejects it before the shim's opinion matters.
		fmt.Fprintf(&b, "      %s)\n        [ $# -ge 2 ] || return 1\n        shift 2\n        continue ;;\n", strings.Join(pairs, "|"))
	}
	if len(shorts) > 0 || len(vShorts) > 0 {
		// Long options are done above: without this arm `--signoff` would
		// match the cluster pattern for `-i` and be refused.
		b.WriteString("      --*) ;;\n")
	}
	if len(vShorts) > 0 {
		glued := make([]string, 0, len(vShorts))
		for _, o := range vShorts {
			glued = append(glued, o+"*")
		}
		fmt.Fprintf(&b, "      %s) ;;\n", strings.Join(glued, "|"))
	}
	for _, s := range shorts {
		fmt.Fprintf(&b, "      -*%s*) return 0 ;;\n", s)
	}
	b.WriteString("    esac\n    shift\n  done\n  return 1\n}\n")
	return b.String()
}

// matcherFor names how the shim matches r for cmd, and reports whether
// that matcher realizes the rule faithfully — what parity may claim.
func matcherFor(cmd string, r shimRule) (kind string, faithful bool) {
	switch {
	case len(r.Words) == 0:
		return "whole verb", true
	case !r.Verb():
		return "literal argv prefix", true
	case r.Unless != "" && globalValueOpts[cmd] != nil:
		return "subcommand, option-aware, negative match", true
	case len(r.optWords()) > 0 && r.OptTail() == nil:
		// A short option in the tail: matched where it is written, which a
		// cluster walks past. Parity says so rather than claiming it (see
		// shimRule.Lead for why the membership scan stops at long options).
		return "subcommand, positional flag, best-effort", false
	case r.OptTail() != nil && globalValueOpts[cmd] != nil:
		// A MISSING verbValueOpts entry does not cost the claim. It only
		// means nothing is paired at that level, so an option's value that
		// happens to be spelled like the denied flag is refused too — the
		// wall standing wider than the rule, not a way through it.
		return "subcommand, option-aware, flag anywhere in the segment", true
	case globalValueOpts[cmd] != nil:
		return "subcommand, option-aware", true
	default:
		return "subcommand, best-effort", false
	}
}

// matcherWhy is what parity prints instead of a claim when matcherFor says
// best-effort. Two different holes reach it and they have different exits,
// so one canned sentence for both would send the reader to the wrong table.
func matcherWhy(cmd string, r shimRule) string {
	if len(r.optWords()) > 0 && r.OptTail() == nil {
		return fmt.Sprintf("L1 shim matches %q by position and a short option clusters (`-qf` is `-q -f`), so a cluster carries it past (spell the rule with the long option) — best-effort only", r.optWords()[0])
	}
	return fmt.Sprintf("L1 shim has no global-option table for %s, so an option taking a separate value before %q hides it (deny the whole verb: Bash(%s)) — best-effort only", cmd, r.Words[0], cmd)
}

// ParseShimRules groups the shell-verb denies by command. Rules that are
// not Bash(...) — Edit, Write, WebFetch, mcp__* — are other layers'.
func ParseShimRules(deny []string) map[string][]shimRule {
	out := map[string][]shimRule{}
	for _, r := range deny {
		if !strings.HasPrefix(r, "Bash(") || !strings.HasSuffix(r, ")") {
			continue
		}
		body := strings.TrimSuffix(strings.TrimPrefix(r, "Bash("), ")")
		exact := true
		if strings.HasSuffix(body, ":*") {
			body = strings.TrimSuffix(body, ":*")
			exact = false
		}
		words := strings.Fields(body)
		if len(words) == 0 || !ValidName(strings.ReplaceAll(words[0], ".", "-")) {
			continue // not a plain command name; nothing to shim
		}
		cmd := words[0]
		rule := shimRule{Words: words[1:], Exact: exact, Rule: r}
		// A NEGATIVE rule: `Bash(git commit unless --)` refuses `git commit`
		// UNLESS argv carries `--` with at least one word after it. The
		// operand matters — `git commit --` with an empty pathspec commits
		// the shared index like the bare form does (measured, rangerhq-lmq9).
		// It is inherently a prefix match: `git commit -m x` must be caught.
		if n := len(rule.Words); n >= 3 && rule.Words[n-2] == "unless" {
			rule.Unless = rule.Words[n-1]
			rule.Words = rule.Words[:n-2]
			rule.Exact = false
		}
		if len(rule.Words) == 0 {
			rule.Exact = false // Bash(cmd) / Bash(cmd:*): the whole verb
		}
		out[cmd] = append(out[cmd], rule)
	}
	return out
}

// L0Spellings widens a PID's deny list into the rule spellings a
// claude-dialect matcher (claude --disallowedTools) needs in order to
// refuse the same argv the L1 shim does. L0 is politeness, never the wall
// (ADR 0002 §3) — but a polite refusal that fires on `bd` and not on
// `bd show x` is the friction the design meant to provide going missing
// exactly where it is wanted (rangerhq-3mc).
//
// Claude matches a Bash rule three ways (dialect verified on claude
// 2.1.234, the prefix form re-measured on 2.1.241, and the CLI's own
// `--disallowedTools` splitter does not split inside the parens, so a rule
// with spaces reaches the matcher whole):
//
//	Bash(git push)    exact    — the whole command, and nothing else
//	Bash(git push:*)  prefix   — a prefix of the argv TOKENS, not of the
//	                             command string
//	Bash(git * push)  wildcard — `*` is `.*` over the whole string,
//	                             anchored both ends, whitespace collapsed
//
// The prefix form matches per word, not per character (ranger-base-g8e,
// claude 2.1.241): under `Bash(sed -n:*)`, `sed -ni 1p f.txt` does NOT
// match though the command string starts with the rule's text, and
// `sed -n -i.bak …` does. Either way the option spellings walk past —
// `git -C x push` neither starts with the string `git push` nor leads with
// those two tokens — and a subcommand rule now says nothing about them.
//
// It used to. An option-blind widening rode alongside every subcommand
// PREFIX rule, and it shipped as a pair (rangerhq-3mc): `<cmd> -* <words>`
// for the bare spelling, `<cmd> -* <words> *` for the same verb carrying
// further arguments. Both halves are gone, removed one at a time for one
// reason. `*` is `.*`, so `-*` is not "an option run": it is a `-` and
// then ANYTHING, a nested subcommand or an option's value included.
//
//   - the exact half matched any `git -…` command whose LAST word was one
//     of the words — `git -C <r> log --grep push` and `git -C <r> stash
//     push` refused live, `--grep=push` running (claude 2.1.234, grok
//     1.0.5). rangerhq-ky3.
//   - the wildcard half matched any ` push ` token after a leading global
//     option, whether or not that token was the subcommand — `git -C <r>
//     stash push -m wip` (nested verb with arguments) and `git -C push
//     status -s` (`push` is -C's value) refused live on claude 2.1.239 and
//     grok 1.0.5, with `git stash push`, no leading option, running as the
//     control. rangerhq-vr6j.
//
// The L1 shim refuses none of those: it skips the global options and
// matches the FIRST non-option token, so the wildcard half was blocking
// argv the wall deliberately lets through
// (TestShimSkipsGlobalOptionsBeforeSubcommand pins both sides). And no
// spelling separates them from a real push: the dialect has neither
// negation nor a way to say "option tokens only" (a glob has no repetition
// of a group), so `git -C <r> push origin main` and `git -C <r> stash push
// -m wip` are the same pattern. At L0 a false positive is a hard block the
// model cannot ask its way past — the ground rangerhq-3mc rejected a
// single `Bash(git -* push*)` on — so the half goes and its coverage goes
// with it.
//
// The cost, stated: a subcommand deny reaches the spelling the PID wrote
// and nothing else. `git <globals> push …`, with further arguments or
// without, draws no polite refusal at all now, only L1's hard one. L0 is
// politeness, never the wall.
//
// A whole-verb rule (Bash(bd)) is the other half of the same miss: claude
// reads it as *exact*, so `bd show x` walks past a rule the shim reads as
// the whole verb. It gets `Bash(<cmd>:*)` alongside — a token-prefix rule
// with no wildcard in it, which is why it carries none of the above.
//
// Only deny lists go through this. Widening an allow list would grant more
// than the PID says; allow is friction, and stays the PID's words.
//
// And only claude's realizer calls it. The pair that made it unshippable
// on grok is gone (it matches a *shell-parsed* segment, quotes off, so
// `git -C <r> log --author "push me"` was refused there and runs on claude
// — rangerhq-625), but what is left is still claude's: a rule with no
// wildcard is a PREFIX on grok rather than an exact match, so the negative
// rule's spelling below, `Bash(git commit)`, would refuse the very
// `git commit -- <path>` the PID allows. So realizeGrok types the PID's
// own rules and L1 is the wall there (ADR 0009).
func L0Spellings(deny []string) []string {
	out := make([]string, 0, len(deny))
	seen := map[string]bool{}
	add := func(rule string) {
		if !seen[rule] {
			seen[rule] = true
			out = append(out, rule)
		}
	}
	for _, rule := range deny {
		cmd := shimCommand(rule)
		if cmd == "" {
			add(rule) // Edit, Write, mcp__*, or not a plain command name
			continue
		}
		r := ParseShimRules([]string{rule})[cmd][0]
		// A negative rule (`Bash(git commit unless --)`) has no spelling in
		// claude's dialect at all — it has no negation — and the rule text
		// itself would reach the matcher as a literal, matching nothing. What
		// CAN be said is the shape that is unsafe whatever follows: the bare
		// form with no leading options, EXACT so it cannot swallow a commit
		// that does carry the qualifier. Anything longer might be the safe
		// form, and refusing it at L0 would refuse the very form the wall is
		// pointing at.
		// ranger-base-xll2: the option-blind twin, `Bash(cmd -* words)`, used
		// to ride alongside — the same shape rangerhq-ky3 removed from the
		// verb branch above, carrying the same false positive here (`git -C
		// <r> log --grep commit` was refused, measured; `--grep=commit` ran).
		// Unlike the verb branch, this one has no ` *` fallback: a trailing
		// wildcard would also catch the SAFE form (anything after `commit`,
		// including `-- <pathspec>`), so there was no narrower spelling to
		// fall back to — only drop-it-or-keep-it. The rangerhq-3mc/ky3
		// standard (at L0 a false positive is a hard block the model cannot
		// ask its way past) decides it the same way here: drop it. Stated
		// cost: `git <globals> commit -m x` with no `--` draws no polite L0
		// refusal, only L1's hard one (TestShimNegativeMatchUnless's "behind
		// git's global options" row pins that L1 still refuses it).
		if r.Unless != "" {
			words := strings.Join(r.Words, " ")
			add("Bash(" + cmd + " " + words + ")")
			continue
		}
		add(rule)
		if len(r.Words) == 0 {
			add("Bash(" + cmd + ":*)")
		}
		// And nothing else. A subcommand rule used to get an option-blind
		// wildcard here; both halves of that pair are gone (rangerhq-ky3,
		// rangerhq-vr6j — the block above says what they refused and why no
		// narrower spelling exists). A rule leading with an option
		// (Bash(rm -rf /)) is a literal argv prefix in both matchers — it is
		// already spelled where it means.
	}
	return out
}

// GatesDir is RHQ_HOME/state/gates/<persona>.
func (a *App) GatesDir(persona string) string {
	return filepath.Join(a.StateDir, "gates", persona)
}

// GateShellOn names the gate shell ALREADY rendered under gatesDir without
// writing anything, "" when there is none. renderGateShell's read-only half,
// for a report that must not write: `posse gates <persona>` renders as a side
// effect of describing the shims, and inside a cage the gates dir is not
// writable, so the report died before printing a row — for the seat's own
// persona, on a box where the gates were correct (ranger-base-zbg8o).
func GateShellOn(gatesDir string) string {
	dir := filepath.Join(gatesDir, "shell")
	ents, err := os.ReadDir(dir)
	if err != nil {
		return ""
	}
	for _, e := range ents {
		if !e.IsDir() {
			return filepath.Join(dir, e.Name())
		}
	}
	return ""
}

// RenderGates writes the persona's shims and gate shell fresh and returns
// the gates dir, its bin dir and the gate shell's path. Existing shims are
// removed first so a rule dropped from the PID stops being enforced.
// refusals.log and shell.log are kept across renders.
func (a *App) RenderGates(persona string, deny []string) (gatesDir, binDir, shell string, err error) {
	gatesDir = a.GatesDir(persona)
	binDir = filepath.Join(gatesDir, "bin")
	if err := os.RemoveAll(binDir); err != nil {
		return "", "", "", err
	}
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		return "", "", "", err
	}
	rules := ParseShimRules(deny)
	cmds := make([]string, 0, len(rules)+1)
	for c := range rules {
		cmds = append(cmds, c)
	}
	// A git shim for EVERY seat, whether or not the PID denies a git verb:
	// the hook-skip arm is not a PID rule and must not depend on one
	// (ranger-base-r3pri). The sequencer audit rides along with it.
	if _, ok := rules["git"]; !ok {
		cmds = append(cmds, "git")
	}
	sort.Strings(cmds)
	log := filepath.Join(gatesDir, "refusals.log")
	// The refusal path's own `date`, resolved exactly the way each shimmed
	// binary is — see refusalTimestamp for why a bare name is not safe here.
	dateBin := resolveOutside("date", binDir)
	// Read once, outside the loop: the bd shim's ADR 0069 arm and every
	// other renderer that reads OpsPatternSet() must never disagree about
	// which ceiling classes are in force this render.
	ceiling := a.OpsPatternSet().Ceiling
	// Also read once: ADR 0073 D2's bd arm calls back into posse, resolved
	// the SAME way every other shim's real binary is — resolveOutside,
	// which already excludes this persona's own gates dir, so it cannot
	// resolve back through a gate shim of posse itself (rangerhq-6so's own
	// cage PATH is exactly what makes `posse gates wrap`'s cross-compiled
	// posse findable this way there too). "" when nothing outside the
	// gates dir answers to "posse" at all; the arm renders fail-open for
	// that case — and so does posseSupportsBdWrite's probe failing: the
	// box's installed posse can be a real binary that simply predates this
	// subcommand (a feature lands in source before the live binary is
	// rebuilt and promoted, `make install`'s own job), and a bd shim that
	// routes EVERY write verb through it — including the "hook"/"hooks"
	// verbs bd's own git hooks call — would wall every commit on the box
	// until that promotion happens otherwise (ranger-base-x0xct,
	// TestShippedPIDsLetBeadsOwnHooksRun caught exactly this).
	posseBin := resolveOutside("posse", binDir)
	if posseBin != "" && !posseSupportsBdWrite(posseBin) {
		posseBin = ""
	}
	hooksRoot := ""
	if a.StateDir != "" {
		hooksRoot = filepath.Join(a.StateDir, "hooks")
	}
	for _, c := range cmds {
		real := resolveOutside(c, binDir)
		// The launcher's global-scope reference (ADR 0079 D1), resolved once
		// per render and only for git: it execs git var.
		var gref hookSkipGlobalRef
		if c == "git" {
			gref = a.hookSkipGlobalRef(real)
		}
		script := renderShim(persona, c, real, log, dateBin, rules[c], ceiling, posseBin, hooksRoot, gref)
		if err := WriteExecutable(filepath.Join(binDir, c), []byte(script), 0o755); err != nil {
			return "", "", "", err
		}
	}
	shell, err = renderGateShell(persona, gatesDir, binDir)
	if err != nil {
		return "", "", "", err
	}
	return gatesDir, binDir, shell, nil
}

// PathOutsideGates is $PATH with binDir and every other posse gates bin dir
// dropped — the search path for the real binaries the shims stand in front
// of. Also how a process gets out from behind its own session's wall: the
// test suite runs inside a persona pane, and its git-push tests were being
// answered by that session's own L1 shim instead of by the code under test
// (rangerhq-8sd). Pass "" when there is no shim dir of one's own to drop.
//
// Since ADR 0077 D2 this drops an element that RESOLVES into a gates dir as
// well as one that spells it, because gatesPathSplit is now the one test
// both halves read — see there.
func PathOutsideGates(binDir string) string {
	outside, _ := gatesPathSplit(binDir)
	return strings.Join(outside, string(os.PathListSeparator))
}

// ForeignGatesElements names every $PATH element that reaches a posse gates
// bin dir other than ownBinDir — the other half of gatesPathSplit's answer,
// for a caller that has to NAME what it found rather than route around it.
func ForeignGatesElements(ownBinDir string) []string {
	_, foreign := gatesPathSplit(ownBinDir)
	return foreign
}

// SeatBasePath is the base PATH posse TYPES onto a seat it hires (ADR 0077
// D2) — this process's PATH with every element that reaches any gates bin
// dir removed, the launcher's OWN included.
//
// It is the overlay's value (`workspace create --env`, Rex's `/usr/bin/env
// K=V`), so `GatePrefix`'s `"$PATH"` expands over a base posse wrote rather
// than over the multiplexer SERVER's. A seat is a child of that server, not
// of the posse process that asked for it, and the server's environment was
// frozen whenever some process happened to autostart it — hours earlier,
// from another seat, whose gates dir it then donated to every session it
// would ever open (MEASURED 2026-10-31, ranger-base-c33j6: a gates dir
// mid-PATH that the launching process did not put there). posse cannot read
// that layer, so it writes over it.
//
// Every gates dir and not just the foreign ones: the launcher's own shims
// are foreign to the seat it hires. A seat's walls are its own PID's (ADR
// 0017), and the launcher's behind them were a parity violation the waiver
// hid, not extra safety — which is why "" and not the launcher's own bin dir
// is what goes to PathOutsideGates here.
func SeatBasePath() string { return PathOutsideGates("") }

// SeatPathGatesElements names every element of SeatBasePath that still
// reaches a gates bin dir. It is EMPTY BY CONSTRUCTION — same walk, same
// judgement, one of the two halves read back against the other — so a
// non-empty answer is a bug in the strip and nothing else. That is exactly
// what parity asserts since ADR 0077 D2 replaced its foreign-gates row: the
// hazard the old row named (a launcher PATH carrying another persona's
// shims) is the one the typed base removes, so what is left worth checking
// is that the removal happened.
func SeatPathGatesElements() []string {
	_, left := gatesSplitPath(SeatBasePath(), "")
	return left
}

// gatesPathSplit is the ONE test PathOutsideGates and ForeignGatesElements
// share (ADR 0077 D2: "the two become one function"). It walks $PATH once
// and sorts every element into the two halves of the same judgement:
// `outside` is what a posse child may safely be given, `foreign` is every
// element that reaches somebody's gates bin dir.
//
// An element is judged by what it RESOLVES to as well as by how it is
// written, which is the half PathOutsideGates used not to have: a symlink
// alias pointed at another persona's shim dir spells nothing a literal match
// can catch, and until the two tests were one, PathOutsideGates handed that
// dir on to a child while ForeignGatesElements — looking at the same PATH —
// called it foreign (ranger-base-z51g for the alias, ranger-base-c33j6 for
// what it cost: posse's own `bd` resolving into the launcher's shim dir and
// deadlocking on ADR 0073's store lock). Both spellings, not just the
// resolved one: an element that spells "/gates/" has always been dropped,
// and a symlink OUT of a gates dir is still that dir's by name.
//
// ownBinDir, and anything resolving to it, is in NEITHER half. For
// ForeignGatesElements that is the whole of "other than mine". For
// PathOutsideGates it is D2's rule that the caller's own shim dir goes with
// the rest: a seat's walls are its own PID's (ADR 0017), and the launcher's
// shims behind them were a parity violation, not extra safety. It is dropped
// whether or not it is gates-shaped, so a caller that names a plain shim dir
// of its own still sheds it.
//
// The gate shell's PRE guard (renderGateShell) keeps the literal half alone
// and cannot read this one: it runs as a shell one-liner before any Go code
// and has no filesystem to call. That asymmetry is what parity's row is for.
func gatesPathSplit(ownBinDir string) (outside, foreign []string) {
	return gatesSplitPath(os.Getenv("PATH"), ownBinDir)
}

// gatesSplitPath is gatesPathSplit over a PATH that is named rather than
// read from the environment — the one judgement, available to the caller
// that has a PATH in hand instead of $PATH. SeatPathGatesElements is that
// caller: it judges the PATH posse TYPED, which is not this process's.
//
// Parameterized rather than copied, and never by swapping $PATH around the
// call: the process environment is one variable shared by every goroutine,
// so that swap is a window in which any concurrent caller resolves against
// a PATH it never asked for (resolveOutside's comment, ranger-base-i7fa).
func gatesSplitPath(path, ownBinDir string) (outside, foreign []string) {
	ownReal := ""
	if ownBinDir != "" {
		ownReal = gatesPathResolve(ownBinDir)
	}
	for _, p := range filepath.SplitList(path) {
		if p == "" || p == ownBinDir {
			continue
		}
		real := gatesPathResolve(p)
		if ownReal != "" && real == ownReal {
			continue
		}
		if isGatesPath(p) || isGatesPath(real) {
			foreign = append(foreign, p)
			continue
		}
		outside = append(outside, p)
	}
	return outside, foreign
}

// gatesPathResolve is resolveLinks over a $PATH element, with the answer kept
// ACROSS calls and re-validated on each one by an os.Lstat of every link the
// element's own chain goes through (ranger-base-aji0d, ranger-base-9txiu).
//
// WHY IT IS HERE. The walk above resolves each element once per CALL, which
// is already the minimum a single call can do — and it is called once per
// child process posse spawns (protocolEnv puts the gates-free PATH on every
// bounded child) and once per shim resolution (resolveOutside). MEASURED
// 2026-12-28, crew box (linux 7.2.15, 16 cores, go1.27.3-X:nodwarf5): a CPU
// profile of internal/posse arm 1 charged PathOutsideGates 23.56s of 197.94s
// of samples — 11.9% of the arm, 56% of it under protocolEnv and 41% under
// resolveOutside — with filepath.EvalSymlinks underneath it. This box's PATH
// is 17 elements, nine of them symlinked and one eleven components deep (the
// mise install trees under $HOME, whose leading components were the largest
// single key in ranger-base-sspjk's post-fix path histogram at 962,624
// stats). Resolving all of them costs 157.971µs; the 17 Lstats that validate
// them cost 21.594µs; a map lookup costs 0.126µs (MEASURED, same box, 2000
// iterations each with the dentry cache warm).
//
// WHY IT VALIDATES RATHER THAN TRUSTS. A cache keyed on the element path
// alone would be stale the moment a link under that element is re-pointed
// while the PATH string stays the same, and nothing in a cache keyed that
// way can tell. In PRODUCTION nothing does that — posse's only two symlink
// writes are a cage launcher and a skills link, neither of which is on this
// process's PATH — but that is an argument about today's call graph, and the
// hazard it would leave behind is a test written next month getting a stale
// answer with no way to see why. Lstat answers it instead, and ModTime, Size
// and Mode are read beside the identity so that an inode RE-USED by a
// re-created symlink is a miss too: MEASURED 2026-12-28 over 500
// remove-and-recreate cycles on this box's tmpfs /tmp and btrfs /var/tmp,
// zero inodes were reused and the five-field stamp collided zero times.
//
// WHY IT IS ONE LSTAT PER HOP AND NOT ONE PER ELEMENT. An Lstat of `p` covers
// `p`'s ancestor DIRECTORIES for free, because the kernel resolves every one
// of them during the path walk: an ancestor re-pointed anywhere above `p`
// makes `p` name a different inode, or nothing at all, and os.SameFile reads
// that. It does NOT cover `p`'s own target chain, which is the one thing an
// Lstat is defined not to follow. For p -> q -> r, re-pointing q leaves
// Lstat(p) byte-identical — p's own link inode, mtime, size and mode never
// moved — so a per-element stamp returns r's resolution while EvalSymlinks
// returns s's, and the same holds for any hop past the first
// (ranger-base-9txiu; the claim this replaced said one Lstat covered "the
// whole chain", which was true of the ancestors and false of the chain).
// gatesPathHops walks that chain once at fill time and records a stamp per
// link, and the validator re-Lstats each; each hop's own ancestors come with
// its own Lstat by the same kernel walk. MEASURED 2026-12-28, crew box, a
// seat's live PATH of 18 elements, five of them symlinked and none deeper
// than two hops — 23 stamps per validation against 18 — over three runs of
// 2000 iterations each with the dentry cache warm, at a one-minute load
// average of 4.94 to 15.77:
//
//	element's stamp only (pre-9txiu)    22.261µs  20.117µs  44.013µs
//	every recorded hop (the validator)  28.294µs  25.11µs   65.102µs
//	EvalSymlinks + Abs (the walk)      143.826µs 192.547µs 332.261µs
//
// The absolute figures read the box — that third run is the same code under a
// load spike — so the RATIO is what to carry: per-hop validation costs 1.25x
// to 1.48x the element-only stamp it replaces, and 13% to 20% of the walk it
// saves. Five more syscalls for the invariant the comment above used to claim
// for free.
//
// WHAT IT DECLINES TO CACHE. Two branches here return without writing the
// map, and they are the same rule twice: do not keep an answer whose change
// would be invisible to every stamp the entry holds. An element that is not
// there has no stamp at all, and a walk that stopped on a hop it could not
// read holds stamps for a PREFIX of the chain — for p -> q with q absent,
// [p] alone — so the one event that moves the answer, the absent hop coming
// into existence, moves nothing the validator reads (ranger-base-1tpq9).
// Reaching gatesPathHopMax is not that case and is cached: every hop of such
// a chain was read, and it resolves to nothing on this box whatever its tail
// does.
//
// THE RESIDUAL, named rather than guarded. A chain re-pointed to a DIFFERENT
// path that reaches the SAME inode with the same mtime, size and mode — a
// second name for one directory, swapped inside one mtime tick. EvalSymlinks
// would return a different string for it; this returns the cached one.
// Nothing on this box can produce it (ns mtimes, and a swap costs
// microseconds). It feeds isGatesPath, which asks whether the resolution has
// a 'gates' element — a property two names for one directory share unless the
// names themselves differ in it, which the literal half of gatesSplitPath
// catches on the spelling anyway.
func gatesPathResolve(p string) string {
	gatesPathAsked.Add(1)
	fi, err := os.Lstat(p)
	if err != nil {
		// Not cached: a path that is not there resolves to its own name
		// (resolveLinks), and the next call has to ask the filesystem again
		// because the thing that would make the answer change is the element
		// coming into existence.
		gatesPathWalked.Add(1)
		return resolveLinks(p)
	}
	gatesPathMu.RLock()
	e, ok := gatesPathCache[p]
	gatesPathMu.RUnlock()
	if ok && gatesPathHopsUnchanged(e.hops, fi) {
		return e.real
	}
	gatesPathWalked.Add(1)
	// The hops are recorded BEFORE the resolve, and the order is the whole of
	// their soundness. Nothing locks the filesystem, so a re-point can land
	// between the two reads; whichever read happens second describes the newer
	// world. Hops first means stamps that may be older than the answer, and an
	// answer newer than its stamps validates FALSE on the next call and is
	// re-resolved — the cache is lost, which is the conservative direction.
	// Resolve first means the reverse: stamps newer than the answer, which
	// validate TRUE and hand back a resolution taken before the re-point. Hop
	// 0's stamp comes from the Lstat above either way.
	hops, unread := gatesPathHops(p, fi)
	real := resolveLinks(p)
	if unread {
		// Not cached, for the reason the missing-element branch above is not:
		// the walk stopped on a hop it could not read — typically a DANGLING
		// hop — so the recorded hops are a prefix of the chain and the thing
		// that would make the answer change is the element the walk stopped
		// at coming into existence. Nothing in the prefix moves when it does:
		// for p -> q with q absent the prefix is [p] alone, Lstat(p) stays
		// byte-identical, and a cached entry would keep answering `p` while
		// resolveLinks answers q's resolution (ranger-base-1tpq9). Any entry
		// left in the map from an earlier complete walk stays there and is
		// harmless — it names the hop that is now unreadable, so it can never
		// validate again.
		return real
	}
	gatesPathMu.Lock()
	// Keys are PATH elements, so a long-lived process sees a handful of them
	// — but this package's own tests put thousands of temp directories on
	// PATH over one binary, and a cache that grows without bound is the
	// memory the suite was just taught not to spend (ranger-base-vqcsv).
	// Dropped whole rather than evicted one at a time: the live PATH is
	// re-walked once after a clear, which is what a cold call costs anyway.
	if len(gatesPathCache) >= gatesPathCacheMax {
		clear(gatesPathCache)
	}
	gatesPathCache[p] = gatesPathEntry{hops: hops, real: real}
	gatesPathMu.Unlock()
	return real
}

// gatesPathHops records the links `p`'s own resolution goes through: `p`
// itself first (stamped with the Lstat the caller already took, so the walk
// costs nothing extra for the common unsymlinked element), then one entry per
// link followed, each named by the path that NAMES that link so it can be
// re-Lstatted later. A relative target is joined against its link's RESOLVED
// directory, which is what the kernel does and what EvalSymlinks does —
// resolve first, then climb. Joining against the directory as SPELLED is not
// the same thing, and was the defect ranger-base-9m7e2 fixed: filepath.Join
// Cleans, so a ".." in the target ate a component that was itself a link.
//
// It is a second link-walk standing beside filepath.EvalSymlinks, and only
// one of the two decides anything: EvalSymlinks still produces the cached
// ANSWER, and this produces the stamps that say the answer is still true. So
// a disagreement between them can only make validation weaker — never wrong —
// and it bottoms out at the element's own stamp, which is what validation was
// before this. That is why it stops on the first error rather than reporting
// one.
//
// `unread` is that stop reported to the CALLER, which is a different thing
// from reporting the error: it says the walk ended on a hop it could not
// read, so the hops returned describe a PREFIX of the chain and the stamps
// over them cannot see the rest of it. The caller declines to cache such an
// entry (ranger-base-1tpq9). Reaching gatesPathHopMax is not `unread` — every
// hop of that chain WAS read, there are merely more of them than the bound
// allows, and the cached answer for it is the element's own name whatever the
// tail does.
func gatesPathHops(p string, fi os.FileInfo) (hops []gatesPathHop, unread bool) {
	hops = []gatesPathHop{{path: p, info: fi}}
	cur, info := p, fi
	for len(hops) <= gatesPathHopMax {
		if info.Mode()&os.ModeSymlink == 0 {
			return hops, false
		}
		target, err := os.Readlink(cur)
		if err != nil {
			return hops, true
		}
		if !filepath.IsAbs(target) {
			// The link's own directory is RESOLVED before the target is
			// joined onto it, because filepath.Join Cleans: a ".." in the
			// target would otherwise be collapsed lexically, dropping a
			// component of `cur` that may itself be a symlink, while the
			// kernel and EvalSymlinks resolve the directory first and only
			// then climb. The two name different files whenever both are
			// true, so a lexical join recorded a hop the chain never went
			// through (ranger-base-9m7e2). It costs one resolve per relative
			// hop on a COLD walk only, beside the resolveLinks the caller is
			// about to do anyway. The error arm is unreachable in practice —
			// Readlink(cur) just succeeded, so every component of Dir(cur)
			// resolved — and is reported as a stopped walk for the same
			// reason the Lstat below is: a hop that cannot be named cannot be
			// stamped.
			dir, err := filepath.EvalSymlinks(filepath.Dir(cur))
			if err != nil {
				return hops, true
			}
			target = filepath.Join(dir, target)
		}
		next, err := os.Lstat(target)
		if err != nil {
			return hops, true
		}
		cur, info = target, next
		hops = append(hops, gatesPathHop{path: cur, info: info})
	}
	return hops, false
}

// gatesPathHopsUnchanged is "every link this resolution went through is the
// one it went through before". The element's own stamp is passed in rather
// than re-read, because gatesPathResolve took it to decide whether to look in
// the cache at all; the rest are re-Lstatted here, which is one syscall per
// hop and the whole price of the invariant.
//
// An entry with no hops at all cannot be validated and so is never reused —
// gatesPathHops always records at least the element, so that is a zero value
// and not a reachable state.
func gatesPathHopsUnchanged(hops []gatesPathHop, fi os.FileInfo) bool {
	if len(hops) == 0 || !gatesPathSameStat(hops[0].info, fi) {
		return false
	}
	for _, h := range hops[1:] {
		cur, err := os.Lstat(h.path)
		if err != nil || !gatesPathSameStat(h.info, cur) {
			return false
		}
	}
	return true
}

// gatesPathSameStat is "the same element, unchanged": os.SameFile for the
// identity (dev+ino, portably — no syscall.Stat_t and so no per-GOOS arm),
// and the three fields beside it that move when a symlink is re-created at a
// re-used inode. A symlink's Size is the length of its target, so a re-point
// to a target of another length is a miss on Size alone.
func gatesPathSameStat(a, b os.FileInfo) bool {
	return os.SameFile(a, b) &&
		a.ModTime().Equal(b.ModTime()) &&
		a.Size() == b.Size() &&
		a.Mode() == b.Mode()
}

// gatesPathHop is one link on a PATH element's own resolution chain: the path
// that names it, and the stamp gatesPathSameStat grades. The last hop of a
// chain is not a link at all — it is what the chain arrives at — and it is
// stamped like the rest, so a FILE swapped in at the end of the chain is a
// miss as well.
type gatesPathHop struct {
	path string
	info os.FileInfo
}

type gatesPathEntry struct {
	hops []gatesPathHop
	real string
}

// gatesPathHopMax bounds the fill-time chain walk. 40 is Linux's own ELOOP
// limit, so a chain longer than this resolves to nothing on this box anyway
// and the cached answer is the element's own name; the bound is here so a
// symlink CYCLE cannot spin the walk, not because any real PATH approaches it
// (this box's deepest element is two hops).
const gatesPathHopMax = 40

// gatesPathAsked and gatesPathWalked are the two counters
// gatespathresolve_qa_test.go reads: every element gatesSplitPath asked
// about, and the subset of those that cost a filepath.EvalSymlinks walk. The
// property worth pinning is a ratio and not a wall — that the second stops
// growing with the first over an unchanged PATH — so it is counted rather
// than timed. Two atomic adds on a path that is about to fork a process.
var (
	gatesPathAsked  atomic.Int64
	gatesPathWalked atomic.Int64

	gatesPathMu    sync.RWMutex
	gatesPathCache = map[string]gatesPathEntry{}
)

// gatesPathCacheMax bounds gatesPathCache. 4096 is far past any real PATH
// (this box's is 17) and far short of the tens of thousands of temp elements
// one test binary plants; it is a ceiling, not a measured working set. A var
// so gatespathresolve_qa_test.go can lower it and watch the clear happen —
// there is no configuration for it.
var gatesPathCacheMax = 4096

// isGatesPath is how posse spells "ours" in a path: a 'gates' path ELEMENT,
// so /opt/gateskeeper/bin is not ours. The gate shell's PRE guard and
// hookStampFunc's walk carry the same test in shell, which is why it stays
// this cheap.
func isGatesPath(p string) bool {
	return strings.Contains(p, string(filepath.Separator)+"gates"+string(filepath.Separator))
}

// resolveOutside finds cmd on PATH ignoring binDir (and any other posse
// gates bin) — the real binary the shim execs. "" when not found: the shim
// then searches PATH itself at run time, still skipping its own dir.
func resolveOutside(cmd, binDir string) string {
	// Searched by hand rather than by swapping $PATH around an
	// exec.LookPath. The process environment is one variable shared by
	// every goroutine, so that swap was a window in which any concurrent
	// caller resolved against a PATH it never asked for — harmless while
	// this package's tests ran strictly one at a time, a race the moment
	// any of them calls t.Parallel (ranger-base-i7fa). Same answer, no
	// global touched: PathOutsideGates is a read.
	if strings.ContainsRune(cmd, filepath.Separator) {
		return absLookPath(cmd)
	}
	for _, dir := range filepath.SplitList(PathOutsideGates(binDir)) {
		cand := filepath.Join(dir, cmd)
		if !strings.ContainsRune(cand, filepath.Separator) {
			// A "." entry on PATH: keep the candidate a path, or
			// LookPath reads it as a bare name and searches $PATH.
			cand = "." + string(filepath.Separator) + cand
		}
		if abs := absLookPath(cand); abs != "" {
			return abs
		}
	}
	return ""
}

// posseSupportsBdWrite probes whether bin's "gates bd-write" exists at
// all, for RenderGates' own call: resolveOutside finds whatever "posse"
// answers on PATH outside every gates dir, which can be a REAL, working
// posse that simply predates this subcommand (ADR 0073 D2) — the box's
// live binary lags its own source until `make install` promotes a new
// one, same as any other feature. Unlike every other way the bd write arm
// degrades (a held lock timing out, a line-cliff refusal), that one is
// not something the shim can detect per call: the arm's own tail has to
// `exec` into bin to let it `syscall.Exec` bd in turn, so a bin that
// cannot even parse "gates bd-write" exits however its own unknown-
// subcommand path does — nonzero, having never reached bd — and the shim
// would read that exactly like a refusal, walling every write the arm
// reaches (which, after this bead, is nearly all of them: bd's own git
// hooks call verbs like "hook"/"hooks" this classifier fails safe to a
// write on too).
//
// The probe costs one exec per render (not per bd call): "gates bd-write
// --real <true> --" with no bd argv at all. A bin that implements the
// subcommand takes D1's lock (freely, nothing else holds this store at
// render time), finds no verb for the line-cliff judge to project from an
// empty argv, and syscall.Exec's <true> — exit 0. Anything else (the
// subcommand unrecognized, or some other failure) reads as "cannot help",
// the same direction every other degrade in this file takes. <true> is
// resolved by LookPath rather than a literal "/bin/true": that path is
// absent on this very box (darwin keeps it at /usr/bin/true), and a probe
// that cannot find ITS OWN no-op would misread a working posse as unable.
func posseSupportsBdWrite(bin string) bool {
	trueBin, err := exec.LookPath("true")
	if err != nil {
		return false
	}
	return protocolCmd(exec.Command(bin, "gates", "bd-write", "--real", trueBin, "--")).Run() == nil
}

// absLookPath is exec.LookPath on a path that already names a directory,
// resolved to an absolute one. "" when it is not an executable file.
func absLookPath(path string) string {
	real, err := exec.LookPath(path)
	if err != nil {
		return ""
	}
	if abs, err := filepath.Abs(real); err == nil {
		return abs
	}
	return real
}

func shQuote(s string) string { return shellQuote(s) }

// whereHints names the commands whose refusal a HUMAN plausibly triggers
// himself, and which therefore earn a line saying WHERE the command does
// run. The operator's terminal is a persona pane: the `!` prefix runs in the
// current session, whose PATH leads with this shim dir, so the crew's
// keychain tripwire refused the operator's own credential read and the line
// named the rule and stopped (ranger-base-kn99, raised on ranger-base-okbr).
//
// A table and not a blanket, because the line is only honest where the
// refused reader might BE the operator. `security` is a tripwire on the crew
// — nothing in a pane should read the keychain, and the operator reads it
// constantly. A deny like Bash(git push:*) is the opposite: a control on an
// action that is the launcher's by design, where "run it outside posse"
// reads as the escape ranger-base-khu declined on purpose. One line per
// entry, deliberately: each entry is a judgment someone made.
var whereHints = map[string]bool{"security": true}

// ─── The runtime's own credential binary (ranger-base-eupf, ADR 0042) ──────

// CredGateCollision reports the PID deny rule that renders an L1 shim over
// the RUNTIME's own credential binary, or "" when there is none.
//
// The wall is doing exactly what it says; the finding is its BLAST RADIUS.
// The gates dir is prepended on the typed line (ADR 0002 §3), so it leads
// the PATH of the runtime process itself, not only of the persona's shells
// — and a runtime whose credential path execs its binary by BARE NAME
// therefore reads its own credential through this persona's refusal shim.
// MEASURED in a live session, 2026-08-29: `claude -p` under a PID denying
// that binary answers "Not logged in", and the same line with the gates dir
// stripped from PATH answers normally. The refusals were not a persona
// reaching for keys — 875 of them across the crew's logs since 2026-08-24,
// at a steady couple an hour, are the runtime asking for its own token and
// being told no.
//
// Two things follow, and only the first has ever been seen. A session
// starts on the token it already had, so the refusal shows up as a nested
// `claude` reporting itself logged out; at token EXPIRY the same wall sits
// in front of the refresh's write-back, which is the one moment this
// matters and the one nobody has watched.
//
// Why not a carve-out. The obvious narrowing — let the read-only forms
// through, refuse the rest — does not survive measurement of what the
// runtime actually runs (see Runtime.CredBin): the credential WRITE goes
// primarily through that binary's stdin batch mode, which takes its
// commands on stdin. An argv matcher cannot see them. A shim that let the
// batch mode through to keep refresh working would not be a narrowed deny,
// it would be no deny at all — and one that let only the reads through
// would fix the logged-out symptom while leaving expiry exactly where it
// is. ADR 0042 D1 settled the question this detector was built to raise:
// the deny stands, because the shim in front of the runtime's read is what
// keeps the operator's rotating pair single-writer. So the collision is no
// longer something a launch announces — it is a PRECONDITION on the launch
// (CheckCredGate below, ADR 0042 D2), and this function is unchanged: it
// still answers only "does this PID shim this runtime's credential binary".
//
// binDir is the persona's shim dir, used only to resolve the real binary
// the way the shim would: a `security` deny on a box that has no such
// binary shims nothing and collides with nothing, which is what keeps this
// from warning on a platform where the runtime reads a file instead.
func CredGateCollision(rt *Runtime, deny []string, binDir string) string {
	if rt == nil || rt.CredBin == "" {
		return ""
	}
	rules := ParseShimRules(deny)[rt.CredBin]
	if len(rules) == 0 || resolveOutside(rt.CredBin, binDir) == "" {
		return ""
	}
	// The whole-binary rule if the PID carries one — that is the rule that
	// refuses every form — else the first, in the PID's own order.
	for _, r := range rules {
		if len(r.Words) == 0 {
			return r.Rule
		}
	}
	return rules[0].Rule
}

// CheckCredGate is the launch precondition ADR 0042 D2 puts in the
// warning's place, at every renderer of a persona line: a launch whose PID
// shims the runtime's own credential binary launches only with that
// runtime's session mint among the env-set names it is about to inject,
// and REFUSES otherwise.
//
// Why a refusal now, where ranger-base-eupf shipped a warning. The warning
// said the session's credential was "frozen at whatever it started with"
// and offered dropping the rule from the PID; ADR 0042 measured both
// sentences false. Nothing is frozen — a crew runtime never held the
// operator's rotating pair in the first place, it runs on the session mint
// posse injects (D1), and the shim in front of its read is what keeps that
// pair single-writer. And dropping the rule is the one move D1 forbids. So
// the collision is not a cost to be announced: with the mint present it is
// the design and the launch says NOTHING, and without the mint the session
// cannot authenticate at all (MEASURED: "Not logged in") — which is a
// launch worth refusing rather than spending.
//
// Not waivable by --allow-degraded, and it is a plain error for exactly
// that reason: `degraded` is for a gate the wall could not realize, and a
// session that cannot authenticate is not a weaker session.
//
// names is what the session's env sets carry, asked the same way the caged
// precondition asks it (CheckCageCredential, cage.go) — same question, same
// key, one tier down.
func CheckCredGate(persona string, rt *Runtime, deny []string, binDir string, names []string) error {
	// Before the collision: the metered class is refused for what the
	// RUNTIME declares, not for what the PID shims, so it is not this
	// gate's `rule == ""` to escape through. A metered `cage_cred:` refuses
	// an uncaged launch whose PID shims nothing — the money line does not
	// depend on ADR 0042's precondition being in play (ranger-base-41zyo).
	if err := CheckMeteredSessionCredential(rt); err != nil {
		return err
	}
	rule := CredGateCollision(rt, deny, binDir)
	if rule == "" {
		return nil
	}
	if CheckCageCredential(rt, names) == nil {
		return nil
	}
	return CredGateRefusal(persona, rt, rule)
}

// credMintDoor is the recipe the launch refusal and the PID lint both end
// on, held in ONE place so the two cannot drift about where a mint comes
// from (the PIDChannelDoor shape, one precondition over).
//
// Unconditional, and never keyed on the runtime's name. How a session
// credential is minted is a DIMENSION — ADR 0017 §3: a `rt.Name == "claude"`
// branch here would make the runtime grid scenery, and the pin says so
// (TestNoNewShadowPredicate, which caught exactly that branch in
// ranger-base-sl5sg's first cut). The one named verb is flagged as claude's
// own in the prose instead, and the place a SECOND runtime's recipe belongs
// is the declaration that names its key — `cage_cred:`, printed by
// cageCredRow (runtimecheck.go), which is also where today's two undecided
// runtimes say they are undecided.
func credMintDoor() string {
	return "Mint it once by hand (on claude: `claude setup-token`), put it in an env set (mode 600, never in the repo), and name that set in this PID's envs: or pass --env-file."
}

// CredGateRefusal is the sentence that refusal says. It names the four
// things a reader needs to act: the rule in the PID's own spelling, the
// binary it shims, the key that is missing, and how the key is minted.
func CredGateRefusal(persona string, rt *Runtime, rule string) error {
	key := CageCredential(rt)
	if key == "" {
		return Die("posse: %s launches on %s under %s, which shims `%s` — the binary %s reads its own credential with — and no session credential is decided for %s (ADR 0042 D1/D2, rangerhq-kiz).\n"+
			"  The rule stays: the operator's store of record keeps ONE writer and it is not a crew process. Decide this runtime's session credential (`cage_cred:` for a template-only runtime) before launching a persona that carries the rule.\n",
			persona, rt.Name, rule, rt.CredBin, rt.Name, rt.Name)
	}
	return Die("posse: %s launches on %s under %s, which shims `%s` — the binary %s reads AND WRITES its own credential with — and %s is in none of this session's env sets (ADR 0042 D2).\n"+
		"  That shim is the design, not an accident: a crew runtime authenticates with the session mint posse injects and never with the operator's store of record, which keeps one writer (ADR 0042 D1). Without the mint this session opens logged out and cannot refresh at expiry, so posse refuses the launch rather than spending it.\n"+
		"  %s ANTHROPIC_API_KEY is metered spending and is not the session credential.\n"+
		"  Not waivable by --allow-degraded: this is not a gate the wall could not realize, it is a session that cannot authenticate.\n",
		persona, rt.Name, rule, rt.CredBin, rt.Name, key, credMintDoor())
}

// CredGateLint is the same precondition said by `posse agent check`, read
// off the PID file instead of off a launch — the PIDChannelFinding /
// PIDChannelRefusal pair's shape, one precondition over: the two derive the
// rule, the binary and the key from the same functions and differ only in
// voice, because a linter's line and a refusal are read in different rooms.
// Named for the surface and not for pidcheck's finding/warning split, so the
// name cannot go stale the way a resurrected `CredGateWarning` would read
// (that one is the launch warning ADR 0042 D2 retired, and it stays retired).
//
// Why a line here at all. ADR 0042 D2's question is answerable from the
// file: the rule is in the PID's own deny:, and the key is either among the
// names of the env sets the PID itself names or it is not. Until
// ranger-base-sl5sg nothing asked — a claude PID carrying the crew's
// Bash(security:*) with no envs: linted clean, and the operator met the
// refusal at its first dispatch instead (github.com/ranger360ai/posse
// issue #6, MEASURED on a real install 2026-10-08).
//
// A WARNING and never a finding, which is the one thing this cannot be
// talked into. The env store is machine-local (RHQ_HOME/envs, mode 700) and
// never in the repo, so `posse agent check` run in an instance repo's CI has
// no sets to read and every PID carrying the rule would red the build over a
// file that is correct. The same launch is also reachable with --env-file,
// which no PID can see.
//
// where is what was read, composed by the caller: the sets the PID names, or
// that it names none. It says what is ABSENT and never what a set holds —
// the one guarantee `envs:` makes is that a set's contents stay out of a
// terminal (rangerhq-f2b), and the missing key is a name the PID was already
// going to be told about.
func CredGateLint(rt *Runtime, rule, where string) string {
	key := CageCredential(rt)
	if key == "" {
		return fmt.Sprintf("deny: %s shims `%s`, the binary %s reads its own credential with, and no session credential is decided for %s — every launch of this PID refuses (ADR 0042 D1/D2, rangerhq-kiz). The rule stays: the operator's store of record keeps ONE writer and it is not a crew process; decide this runtime's session credential (`cage_cred:` for a template-only runtime) instead.",
			rule, rt.CredBin, rt.Name, rt.Name)
	}
	return fmt.Sprintf("deny: %s shims `%s`, the binary %s reads AND WRITES its own credential with, so this PID launches only with %s among the env-set names it injects — and %s (ADR 0042 D2). Every launch of it refuses, and --allow-degraded cannot waive it: that shim is the design (ADR 0042 D1), so the fix is the mint and never dropping the rule. %s",
		rule, rt.CredBin, rt.Name, key, where, credMintDoor())
}

// whereHint is that line, or "" when cmd is not one a human types himself.
// It names the pane rather than offering a way past — a persona has none,
// and saying so is what keeps this from reading as an escape hatch.
func whereHint(persona, cmd string) string {
	if !whereHints[cmd] {
		return ""
	}
	return fmt.Sprintf("  this shell is %s's pane: posse's gate dir leads its PATH, so\n"+
		"  every shell in it is gated and a persona has no way past that.\n"+
		"  operator: run %s in a terminal outside posse.", persona, cmd)
}

// ruleHint is what the refusal says under the rule it names: for a NEGATIVE
// rule the form that is not refused, spelled out of the rule itself, and for
// a command a human plausibly types himself the pane he typed it in and
// where it does run. Both when both apply. Derived rather than written per
// rule so the grammar stays general — the git-specific advice ("-F -",
// "not '.'") belongs to the git-specific L3 hook, not here. The two keyed
// tables are the one seam where a command-specific fact reaches this layer,
// and both hold a fact about the QUALIFIER rather than advice about the
// command: what satisfies it and lies (qualifierSpoilers), and what it
// presumes of its own operand (qualifierPrereqs).
func ruleHint(persona, cmd string, r shimRule) string {
	var lines []string
	if r.Unless != "" {
		words := strings.Join(r.Words, " ")
		if words != "" {
			words += " "
		}
		hint := fmt.Sprintf("  safe form: %s %s… %s <operand> [<operand>…]", cmd, words, r.Unless)
		if sp := spoilersFor(cmd, r); len(sp.Opts) > 0 {
			// The reason gets its own line: the option list is as long as
			// the option set that spoils, and it grows (ranger-base-myai).
			hint += fmt.Sprintf(", and without %s —\n  %s", strings.Join(sp.Opts, "/"), sp.Why)
		}
		lines = append(lines, hint)
		if pre := prereqFor(cmd, r); pre != "" {
			lines = append(lines, pre)
		}
	}
	if w := whereHint(persona, cmd); w != "" {
		lines = append(lines, w)
	}
	return strings.Join(lines, "\n")
}

// setVars renders the assignment of the refusal's two variables for r. A
// multi-line hint stays one assignment: the newlines sit inside the single
// quotes shQuote puts round them, and `echo` in posse_refuse prints them.
func setVars(persona, cmd string, r shimRule) string {
	return fmt.Sprintf("RHQ_GATE_RULE=%s; RHQ_GATE_HINT=%s", shQuote(r.Rule), shQuote(ruleHint(persona, cmd, r)))
}

// ruleCond renders the test for one rule against the positional params in
// scope (the raw argv, or what is left after the globals are skipped).
func ruleCond(cmd string, r shimRule) string {
	conds := []string{}
	// A trailing long-option run is matched by MEMBERSHIP in what follows
	// the lead, never by position: a flag has no position (ranger-base-vct2).
	positional := r.Words
	if r.OptTail() != nil {
		positional = r.Lead()
	}
	for i, w := range positional {
		conds = append(conds, fmt.Sprintf("[ \"$%d\" = %s ]", i+1, shQuote(w)))
	}
	for _, o := range r.OptTail() {
		conds = append(conds, fmt.Sprintf("%s \"$@\"", flagInFunc(r, o)))
	}
	if r.Exact {
		conds = append(conds, fmt.Sprintf("[ \"$#\" -eq %d ]", len(r.Words)))
	}
	if r.Unless != "" {
		q := fmt.Sprintf("! posse_qualified %s \"$@\"", shQuote(r.Unless))
		if fn := spoiledFunc(cmd, r); fn != "" {
			// Refuse when the qualifier is missing OR when it is there and
			// lying: `git commit -i -m x -- b.txt` carries a pathspec and
			// commits the shared index anyway.
			q = fmt.Sprintf("{ %s || %s \"$@\"; }", q, fn)
		}
		conds = append(conds, q)
	}
	if len(conds) == 0 {
		return "true"
	}
	return strings.Join(conds, " && ")
}

// refusalTimestamp is the shell expression posse_refuse expands for the log
// line's time. It is rendered from an ABSOLUTE path, not the bare name
// `date`, because the shim dir leads the session's PATH by construction
// (ADR 0009 §1): under a PID carrying `Bash(date:*)` the bare form made the
// refusal path call this persona's OWN date shim, which refused, logged,
// and called `date` again — an unbounded fork chain on the one verb the
// refusal itself uses (ranger-base-hr5x). Every other command in the shim
// is a shell builtin or an $RHQ_GATE_* expansion, so this is the whole
// cycle: with it broken, a bare `date` elsewhere in the gates costs one
// refused child, not a fork storm.
//
// "" when `date` is nowhere outside the gates — vanishingly unlikely, and
// the answer is a line that keeps its shape with the time unknown rather
// than one that reopens the loop.
func refusalTimestamp(dateBin string) string {
	if dateBin == "" {
		return "-"
	}
	return "$(" + shQuote(dateBin) + " -u +%Y-%m-%dT%H:%M:%SZ)"
}

// quotedStamp is refusalTimestamp for a site that is assembled INSIDE a
// double-quoted shell assignment and evaluated later — the gate shell's
// user-command note, whose text becomes an argv word the runtime's shell
// evals after the snapshot replay. The `$` must survive that first layer of
// quoting, so it is escaped exactly like the `\$PATH` beside it.
func quotedStamp(dateBin string) string {
	return strings.ReplaceAll(refusalTimestamp(dateBin), "$", `\$`)
}

// renderShim writes the POSIX sh shim for one command. ceiling is this
// instance's data_ceiling_patterns: list (ADR 0069) — read by
// renderDataCeilingArgvGuard, which renders nothing for any cmd but "bd"
// and nothing at all when ceiling is empty, so passing it here for every
// command costs no caller a second read of config. posseBin is the
// absolute path renderBdWriteTail (ADR 0073 D2) calls back into for the
// same cmd=="bd" command, resolved once per render rather than per shim.
//
// hooksRoot is <StateDir>/hooks, the parent of every ADR 0052 D2 redirect
// dir — the one core.hooksPath the git shim's hook-skip arm lets a
// GIT_CONFIG_KEY_<n> carry (ranger-base-r3pri). gref is the launcher's
// global-scope reference the same arm judges a moved HOME, XDG_CONFIG_HOME or
// GIT_CONFIG_GLOBAL against (ADR 0079). Both are ignored for any cmd but git.
func renderShim(persona, cmd, real, log, dateBin string, rules []shimRule, ceiling []OpsPattern, posseBin, hooksRoot string, gref hookSkipGlobalRef) string {
	var b strings.Builder
	// The marker stays on line 2 and stays where gateShimTarget and
	// scripts/verify-bd-pin.sh read it (`head -2`); the renderer clause is
	// inserted before it, not after (ranger-base-vso72).
	fmt.Fprintf(&b, "#!/bin/sh\n# posse gate for %s — %s from the PID's deny: at launch; do not edit (%s)\n", persona, RenderedByPosse(), gateShimMarker)
	fmt.Fprintf(&b, "RHQ_GATE_LOG=%s\n", shQuote(log))
	fmt.Fprintf(&b, "posse_refuse() {\n  echo \"refused by posse gate: %s $* (deny: $RHQ_GATE_RULE)\" >&2\n", cmd)
	b.WriteString("  [ -n \"$RHQ_GATE_HINT\" ] && echo \"$RHQ_GATE_HINT\" >&2\n")
	fmt.Fprintf(&b, "  echo \"%s %s $* (deny: $RHQ_GATE_RULE)\" >> \"$RHQ_GATE_LOG\" 2>/dev/null\n  exit 1\n}\n", refusalTimestamp(dateBin), cmd)
	// The hook-skip arm stands in front of every deny rule: it is the PID-
	// independent wall, and its named reason is more specific than a deny's
	// (`git push --no-verify` is a hook skip before it is a push).
	// Its env arm is the exception and runs after the deny rules: it execs
	// git, and a denied command must not (renderHookSkipEnvCall).
	if cmd == "git" {
		b.WriteString(renderHookSkipArm(real, dateBin, hooksRoot, gref))
	}
	// A negative rule needs one helper: does argv carry the qualifier WITH
	// an operand? The bare token is not enough — `git commit --` with an
	// empty pathspec commits the shared index exactly like the bare form
	// (measured, rangerhq-lmq9).
	for _, r := range rules {
		if r.Unless == "" {
			continue
		}
		b.WriteString("posse_qualified() {\n  posse_q=$1; shift\n  while [ $# -gt 0 ]; do\n    if [ \"$1\" = \"$posse_q\" ]; then\n      [ $# -gt 1 ] && return 0\n      return 1\n    fi\n    shift\n  done\n  return 1\n}\n")
		break
	}
	// And a second helper per rule whose qualifier has known false
	// negatives — options that carry the qualifier and do the unsafe thing
	// anyway (rangerhq-ojnw).
	seenSpoiled := map[string]bool{}
	for _, r := range rules {
		fn := spoiledFunc(cmd, r)
		if fn == "" || seenSpoiled[fn] {
			continue
		}
		seenSpoiled[fn] = true
		b.WriteString(renderSpoiled(fn, spoilersFor(cmd, r)))
	}
	// And one per option a rule matches by membership rather than position.
	seenFlagIn := map[string]bool{}
	for _, r := range rules {
		for _, o := range r.OptTail() {
			fn := flagInFunc(r, o)
			if seenFlagIn[fn] {
				continue
			}
			seenFlagIn[fn] = true
			b.WriteString(renderFlagIn(fn, verbValueOptsFor(cmd, r), o))
		}
	}
	// Rules that lead with an option are a literal argv prefix: matched
	// where they are written. Rules that name a subcommand are matched
	// after the command's global options are skipped (rangerhq-2zm).
	var verbs []shimRule
	for _, r := range rules {
		if r.Verb() {
			verbs = append(verbs, r)
			continue
		}
		fmt.Fprintf(&b, "if %s; then %s; posse_refuse \"$@\"; fi\n", ruleCond(cmd, r), setVars(persona, cmd, r))
	}
	if len(verbs) > 0 {
		fmt.Fprintf(&b, "# Skip %s's leading global options, then match the first non-option\n", cmd)
		b.WriteString("# token: 'git -C <repo> push' is still a push (rangerhq-2zm).\n")
		b.WriteString("posse_verb_match() {\n  while [ $# -gt 0 ]; do\n    case \"$1\" in\n")
		if pairs := globalValueOpts[cmd]; len(pairs) > 0 {
			quoted := make([]string, 0, len(pairs))
			for _, o := range pairs {
				quoted = append(quoted, shQuote(o))
			}
			fmt.Fprintf(&b, "      %s)\n        [ $# -ge 2 ] || break\n        shift 2 ;;\n", strings.Join(quoted, "|"))
		}
		b.WriteString("      -*) shift ;;\n      *) break ;;\n    esac\n  done\n")
		for _, r := range verbs {
			fmt.Fprintf(&b, "  if %s; then %s; return 0; fi\n", ruleCond(cmd, r), setVars(persona, cmd, r))
		}
		b.WriteString("  return 0\n}\n")
		// Called directly, not through $(...): the matcher sets the rule and
		// its hint as globals, and a subshell would drop them. `shift` inside
		// a function touches only that function's positional params.
		b.WriteString("posse_verb_match \"$@\"\n")
		b.WriteString("if [ -n \"$RHQ_GATE_RULE\" ]; then posse_refuse \"$@\"; fi\n")
	}
	if cmd == "git" {
		b.WriteString(renderAliasDeny(len(verbs) > 0))
		b.WriteString(renderHookSkipEnvCall())
		// darwin's seat store env (ranger-base-5blmt): after every refusal
		// above, before anything below runs git for the command's effect.
		b.WriteString(renderSeatObjectEnv(real))
	}
	// Before the sequencer audit, which runs these same verbs as a CHILD: a
	// command this arm refuses must not reach git for its own effect.
	b.WriteString(renderContinueWall(cmd, real, dateBin, rules))
	b.WriteString(renderSequencerAudit(cmd, real, dateBin))
	b.WriteString(renderDataCeilingArgvGuard(cmd, ceiling, dateBin))
	if cmd == "bd" {
		// ADR 0073 D2 decides bd's own final exec: a write verb goes
		// through the lock-and-judge subcommand instead of straight to
		// bd, so it has to be what picks the exec target, not something
		// layered in front of a generic tail that already chose one.
		b.WriteString(renderBdWriteTail(real, posseBin))
	} else if real != "" {
		fmt.Fprintf(&b, "exec %s \"$@\"\n", shQuote(real))
	} else {
		// Not on PATH at render time: search at run time, skipping our own dir.
		fmt.Fprintf(&b, "self=$(cd \"$(dirname \"$0\")\" && pwd)\nIFS=:\nfor d in $PATH; do\n  [ \"$d\" = \"$self\" ] && continue\n  if [ -x \"$d/%s\" ]; then unset IFS; exec \"$d/%s\" \"$@\"; fi\ndone\necho \"posse gate: %s: real binary not found\" >&2\nexit 127\n", cmd, cmd, cmd)
	}
	return b.String()
}

// ─── The continue-wall arm (ranger-base-05aa1) ───────────────────────────────

// continueWallVerb is one of the four git subcommands that ADVANCE an
// operation already in progress, writing a COMMIT with the word `commit`
// nowhere in its argv.
//
// THE HOLE, MEASURED 2026-11-15 (git 2.56.0, linux 7.2.15, this box;
// scripts under the bead, the table in docs/notes.d/ranger-base-05aa1.md).
// Each verb was conflicted, resolved, and then ANOTHER actor's unrelated
// file staged during the conflict window before `--continue`:
//
//	verb                        no hook        L3 hook installed
//	git merge --continue        SWEPT it       SWEPT it
//	git cherry-pick --continue  SWEPT it       SWEPT it
//	git revert --continue       SWEPT it       refused (exit 1)
//	git rebase --continue       SWEPT it       SWEPT it
//	git commit -m <msg>         refused by L1  refused by L1
//
// So the bead's open question is answered and the answer is not "L1-only":
// the L3 prepare-commit-msg hook backstops ONE of the four. It exempts
// MERGE_HEAD, CHERRY_PICK_HEAD and rebase-merge/rebase-apply on their own
// stated merits (sharedIndexBody: "is there a safe form to point at?" —
// git refuses a pathspec mid-merge and mid-cherry-pick, and a rebase has
// commits left to replay), and those exemptions cover `--continue` exactly
// as they cover a typed `git commit`.
//
// AMENDED 2026-11-21 (ranger-base-6zw05): `--continue` IS NOT THE ONLY
// OPTION THAT ADVANCES ONE. The table was keyed on the VERB with one
// hand-spelled option, so `git cherry-pick --skip` and `git rebase --skip`
// went through this wall unrefused at every armed seat — reproduced through
// a rendered shim before the fix, which is why this is a live defect and
// not test polish. MEASURED 2026-11-21 (git 2.56.0, linux 7.2.15-1-omarchy,
// this box; one fresh repo per row, scripts and every reading in
// docs/notes.d/ranger-base-6zw05.md), the same conflict window with another
// actor's unrelated file staged and a SECOND operation left in the sequence
// so the skip has something to replay:
//
//	typed                     commit made   the other actor's staged file
//	git cherry-pick --skip    YES           DESTROYED (index and disk)
//	git revert --skip         YES           DESTROYED (index and disk)
//	git rebase --skip         YES           DESTROYED (index and disk)
//	git merge --skip          — merge has no --skip (`unknown option`)
//
// `--skip` is a `reset --hard` followed by the rest of the sequence, so it
// cannot sweep that file INTO its commit the way `--continue` does: it
// deletes the file first and then commits what is left to replay. The
// COMMIT is this wall's business — it is a commit the PID's `git commit`
// rule never sees, which is the rule this arm realizes. The DESTRUCTION is
// not, and `--abort` shares it (residual 5 below).
//
// So the table is keyed on the OPTION as well as the verb, and the option
// set is asked of git the way the verb set is
// (TestQAContinueWallOptionSetIsGitsInProgressClass): every option git
// treats as meaningful ONLY mid-operation is either walled in Advance or
// named in Stood with the measured reason it commits nothing.
//
// WHY THE L1 HALF HAS TO READ THESE VERBS. `Bash(git commit unless --)`
// matches the verb `commit` and nothing else, and none of these four can be
// path-limited at all — `fatal: cannot do a partial commit during a merge`
// — so there is no qualifier to demand and no refusal if you skip it.
// ADR 0001 seeded that deny because "L3 is a repo hook that exists only
// where something installed it, while a typed-line deny reaches every repo
// and runtime"; in a hook-less shared repo (ranger-core) L1 was the whole
// wall for these four and was not there at all.
//
// WHAT IT REFUSES AND WHAT IT DOES NOT. Only the options that ADVANCE an
// operation already in progress — `--continue` for all four and `--skip`
// for the three that have one — and only in a checkout whose index is
// shared. The clean forms need no wall: MEASURED
// the same day, `git merge --no-ff`, `git cherry-pick <sha>` and
// `git revert <sha>` all REFUSE TO START with anything staged ("your local
// changes would be overwritten by merge/cherry-pick/revert"), so there is
// no window for them to sweep — the conflict window is the whole hole. A
// LINKED WORKTREE stands down, on the same discriminator the L3 hook uses
// (`--git-dir` against `--git-common-dir`, both asked for absolute): the
// index there is the seat's own, nothing of anyone else's can be in it, and
// a dispatched seat finishing a merge-back in its own worktree is the
// ordinary case this must not break (ranger-base-4d15g did exactly that, in
// `~/src/ranger-core-<id>`, which is a linked worktree — verified).
//
// In the SHARED checkout all four are already out of bounds for a persona
// by prose — AGENTS.md "Landing the plane" says the launcher merges, says
// never rebase there, and prescribes the two-step revert — so this arm
// realizes a rule that already existed rather than inventing one, and the
// refusal names that prose as the way through.
//
// RESIDUALS, stated rather than discovered. (1) An alias reaches the verb
// without spelling it, the same inherited hole renderSequencerAudit and
// this file's preamble name for `push`. (2) A CLEAN merge in a shared
// checkout still makes an unwalled commit; it cannot sweep, because git
// would have refused to start, but a persona who stages between git's
// index check and its commit loses that race. (3) Cooperative (ADR 0025):
// an absolute /usr/bin/git or an emptied PATH is past this by class.
// (4) A refused command reaches the real git for two read-only
// `rev-parse` calls — the adjudication, not the command's own effect, the
// same trade renderHookSkipEnvCall's alias lookup already makes
// (TestQAPIDDenyAliasLookupIsTheOnlyExec pins both).
// (5) An in-progress-only option that makes NO commit but DESTROYS another
// persona's uncommitted work is past this wall by class, because the rule
// it realizes is about a commit. MEASURED 2026-11-21 in the same window:
// `--abort` clears the other actor's staged entry and restores their file
// on disk for all four verbs (and `rebase --abort` takes their unstaged
// edits too), and `--skip` does the same before its own commit. **This is
// an ACCEPTED cost and not an open hole**, decided 2026-11-21 (ADR 0001,
// Consequences, the seeded rule's bullet; ranger-base-hkp3s): L1 grows no
// second wall for destruction. `reset --hard`, `checkout -f`,
// `switch --discard-changes`, `restore` over `.`, `stash`, `clean -fd` and
// this `--abort` are one class, and the four priced reasons are that the
// class has no PID rule behind it (this arm renders only where a PID
// carries the commit rule, and a typed deny on `--abort` could not stand
// down in a linked worktree, where `--abort` is the right tool); that argv
// cannot draw the line, because `restore -- <path>` is the house's own safe
// form and destroys a victim inside `<path>` (ADR 0022's same-file case);
// that nobody walks the route (MEASURED: over 743 transcripts and 84,375
// Bash calls, no crew seat typed one of these verbs in a shared checkout);
// and that the half a wall could reach is recoverable, `git add` having
// already written the blob (`git fsck --lost-found`, until gc). What the
// decision DID change is this arm: the Way strings no longer prescribe
// `--abort`, so the wall no longer sends a refused seat to a destroying
// verb in exactly the window another persona's work is staged
// (TestQAContinueWallPrescribesNoOptionThatDestroysAnotherPersonasWork).
// docs/notes.d/ranger-base-hkp3s.md has the 25-shape destruction table and
// the respelling's readings.
type continueWallVerb struct {
	// Verb is the subcommand as git spells it.
	Verb string
	// Advance are the options that carry an in-progress operation forward,
	// and so are the ones that commit. Order is the rendered order.
	Advance []continueWallOpt
	// Stood is the rest of git's in-progress-only class for this verb.
	Stood []continueWallStood
	// Way completes the refusal's second line: the route that is not
	// refused, named out of AGENTS.md rather than invented here.
	//
	// It may not PRESCRIBE an option that destroys another persona's
	// uncommitted work — which is what `git <verb> --abort` does here
	// (residual 5 above; ADR 0001, decided 2026-11-21 under
	// ranger-base-hkp3s). A refusal that names the destroying verb is a
	// refusal that does the harm it was written to prevent, one step
	// later. The exit it names instead is `--quit` plus a path-limited
	// `git restore`, measured non-destructive for merge, cherry-pick and
	// rebase; the pin derives the forbidden set from git in the conflict
	// window rather than from this spelling
	// (TestQAContinueWallPrescribesNoOptionThatDestroysAnotherPersonasWork).
	Way string
}

// continueWallOpt is one option this wall refuses for one verb.
type continueWallOpt struct {
	// Long is the option as git spells it.
	Long string
	// Min is the SHORTEST prefix of Long this verb's own parse-options
	// resolves, measured one prefix at a time against the real git
	// (TestQAContinueWallMinimaAreGitsBoundary asks git itself).
	// git 2.56.0: `merge` and `rebase` resolve `--con` (`--co` is ambiguous
	// with `--commit` and `--committer-date-is-author-date`), while
	// `cherry-pick` and `revert` resolve NOTHING shorter than the full
	// `--continue` — their sequencer options are not abbreviated at all,
	// every shorter prefix answering with the usage line. `--skip` reads
	// the same way: `--sk` for `rebase` (`--s` is ambiguous with
	// `--strategy` and `--strategy-option`) and the full `--skip` for
	// `cherry-pick` and `revert`. An over-short minimum would render arms
	// git refuses itself; a too-long one is a hole, so the direction of
	// error is the same as a spoiler's LongMin (ranger-base-90y3c) and the
	// pin is asked the same way.
	Min string
}

// continueWallStood is an in-progress-only option this wall deliberately
// does NOT refuse. It is here rather than left out so the option set stays
// a TOTAL partition of what git says is meaningful only mid-operation: an
// option git grows reds the derivation pin instead of being silently out.
type continueWallStood struct {
	// Long is the option as git spells it.
	Long string
	// Why is the measured reason it makes no commit, which is the only
	// reason that excuses an option from this wall.
	Why string
}

// continueWallVerbs is that table. Order is the rendered order.
//
// Every Why below is MEASURED 2026-11-21 (git 2.56.0, this box) in the
// conflict window with another actor's unrelated file staged:
// docs/notes.d/ranger-base-6zw05.md has the commit readings and
// docs/notes.d/ranger-base-hkp3s.md the destruction ones, including the
// `--quit`-plus-restore exit every Way below now names.
var continueWallVerbs = []continueWallVerb{
	{Verb: "merge",
		Advance: []continueWallOpt{{"--continue", "--con"}},
		Stood: []continueWallStood{
			{"--abort", "resets to the pre-merge HEAD and makes no commit, which is the whole of its excuse: it DESTROYS the other actor's staged entry, so no Way prescribes it (residual 5)"},
			{"--quit", "drops MERGE_HEAD and makes no commit, leaving index and working tree alone — the other actor's staged entry survived it, which is why the Way names it"},
		},
		Way: "the launcher merges and the operator pushes (AGENTS.md, \"Landing the plane\"): do the merge in your own session worktree, where the index is yours and this wall stands down — or end it here with `git merge --quit`, then `git restore --source=HEAD --staged --worktree -- <the paths the merge touched>`. Not `--abort`: it makes no commit either, but it destroys another persona's staged work (ranger-base-hkp3s)."},
	{Verb: "cherry-pick",
		Advance: []continueWallOpt{{"--continue", "--continue"}, {"--skip", "--skip"}},
		Stood: []continueWallStood{
			{"--abort", "cancels the sequence and makes no commit, which is the whole of its excuse: it DESTROYS the other actor's staged entry, so no Way prescribes it (residual 5)"},
			{"--quit", "ends the sequence and makes no commit, leaving index and working tree alone — the other actor's staged entry survived it, which is why the Way names it"},
		},
		Way: "do the cherry-pick in your own session worktree, where the index is yours and this wall stands down — or end it here with `git cherry-pick --quit`, then `git restore --source=HEAD --staged --worktree -- <the paths it touched>`. Not `--abort`: it makes no commit either, but it destroys another persona's staged work (ranger-base-hkp3s)."},
	{Verb: "revert",
		Advance: []continueWallOpt{{"--continue", "--continue"}, {"--skip", "--skip"}},
		Stood: []continueWallStood{
			{"--abort", "cancels the sequence and makes no commit, which is the whole of its excuse: it DESTROYS the other actor's staged entry, and this verb's Way never needed it (residual 5)"},
			{"--quit", "ends the sequence and makes no commit, leaving index and working tree alone — the other actor's staged entry survived it"},
		},
		Way: "in the shared checkout a revert is two steps (AGENTS.md, \"Landing the plane\"): `git revert --no-commit <sha>`, then `git commit -F - -- <the paths it touched>`. A path-limited commit finishes a CONFLICTED revert outright, so `--abort` is not needed first."},
	{Verb: "rebase",
		Advance: []continueWallOpt{{"--continue", "--con"}, {"--skip", "--sk"}},
		Stood: []continueWallStood{
			{"--abort", "checks the original branch back out and makes no commit, which is the whole of its excuse: it DESTROYS the other actor's staged entry AND their unstaged edits — the worst of the four — so no Way prescribes it (residual 5)"},
			{"--quit", "drops the rebase state and makes no commit, leaving index and working tree alone — the other actor's staged entry survived it, which is why the Way names it"},
			{"--edit-todo", "rewrites the todo list and exits; no commit, and the index is untouched"},
			{"--show-current-patch", "prints the patch being applied; read-only"},
		},
		Way: "the shared checkout never rebases (AGENTS.md, \"Landing the plane\": never `--amend`, `rebase` or `reset` there): do it in your own session worktree, where the index is yours and this wall stands down — or end it here with `git rebase --quit`, then `git restore --source=HEAD --staged --worktree -- <the paths it touched>`, then `git switch <branch>`, in that order and never with `-f` (before the restore, git refuses the switch over the conflicted path). Not `--abort`: it makes no commit either, but it destroys another persona's staged work and their unstaged edits (ranger-base-hkp3s)."},
}

// renderContinueWall writes the arm, or "" when it does not apply.
//
// Three conditions, each for its own reason. `git` because the verbs are
// git's. A resolved real binary because the wall has to ask git which git
// dir it is in, and the no-real-binary shim is a best-effort PATH search
// with no name to run (the same condition renderSequencerAudit carries).
// And the PID's own negative `git commit` rule, because this IS that wall's
// other half: a PID that does not carry the commit wall is not given one
// here by the back door, and ADR 0001's seeded rule is what makes the arm
// reach every crew seat.
func renderContinueWall(cmd, real, dateBin string, rules []shimRule) string {
	if cmd != "git" || real == "" || !rulesDenyUnqualifiedCommit(rules) {
		return ""
	}
	q := shQuote(real)
	var b strings.Builder
	b.WriteString("# ranger-base-05aa1, ranger-base-6zw05: the verbs that COMMIT without\n")
	b.WriteString("# saying `commit`. merge/cherry-pick/revert/rebase --continue, and the\n")
	b.WriteString("# --skip of the three that have one, ADVANCE an operation already in\n")
	b.WriteString("# progress: they take the WHOLE index and git refuses them a pathspec, so\n")
	b.WriteString("# the PID's `git commit` rule never sees the commit they make and there is\n")
	b.WriteString("# no safe form to demand. Measured: every --continue swept another actor's\n")
	b.WriteString("# staged file, every --skip destroyed it and committed what was left, and\n")
	b.WriteString("# the L3 hook catches only revert.\n")
	b.WriteString("# A linked worktree's index is the seat's own, so this stands down there.\n")
	b.WriteString("posse_cw_refuse() {\n")
	b.WriteString("  echo \"refused by posse gate: git $* — git $posse_cw_verb $posse_cw_opt ADVANCES an in-progress $posse_cw_verb: it COMMITS, taking the whole index (--continue) or resetting it hard first (--skip), and cannot be path-limited either way ('fatal: cannot do a partial commit during a $posse_cw_verb'), so the commit wall never sees it; this checkout's index is shared by every persona (rule: commitwall:sequencer-continue, ranger-base-05aa1 ranger-base-6zw05)\" >&2\n")
	b.WriteString("  echo \"  $posse_cw_way\" >&2\n")
	fmt.Fprintf(&b, "  echo \"%s git $* (commitwall: sequencer-continue)\" >> \"$RHQ_GATE_LOG\" 2>/dev/null\n  exit 1\n}\n", refusalTimestamp(dateBin))

	// The verb scan: the same walk posse_verb_match and posse_seq_scan do,
	// keeping the count of words in front of the verb so the rev-parse below
	// can be asked about the SAME repo the verb ran against (`git -C <repo>
	// merge --continue`). posse_cw_skip counts the globals and NOT the verb.
	b.WriteString("posse_cw_hit() {\n  posse_cw_verb=; posse_cw_opt=; posse_cw_skip=0\n  while [ $# -gt 0 ]; do\n    case \"$1\" in\n")
	if pairs := globalValueOpts[cmd]; len(pairs) > 0 {
		quoted := make([]string, 0, len(pairs))
		for _, o := range pairs {
			quoted = append(quoted, shQuote(o))
		}
		fmt.Fprintf(&b, "      %s)\n        [ $# -ge 2 ] || return 1\n        posse_cw_skip=$((posse_cw_skip+2)); shift 2 ;;\n", strings.Join(quoted, "|"))
	}
	b.WriteString("      -*) posse_cw_skip=$((posse_cw_skip+1)); shift ;;\n      *) break ;;\n    esac\n  done\n")
	b.WriteString("  posse_cw_verb=${1:-}\n  case \"$posse_cw_verb\" in\n")
	for _, v := range continueWallVerbs {
		fmt.Fprintf(&b, "    %s) posse_cw_way=%s ;;\n", shQuote(v.Verb), shQuote(v.Way))
	}
	b.WriteString("    *) return 1 ;;\n  esac\n  shift\n")
	// Past `--` every word is an operand, and a file named `--continue` is a
	// file — the same reading renderSpoiled's `--) return 1` arm has.
	//
	// The matched option is recorded as git SPELLS it, not as it was typed:
	// the refusal's first words already echo the line (`git $*`), so what
	// the second clause owes the reader is which option of git's that
	// abbreviation resolved to.
	b.WriteString("  while [ $# -gt 0 ]; do\n    case \"$posse_cw_verb/$1\" in\n      */--) return 1 ;;\n")
	for _, v := range continueWallVerbs {
		for _, o := range v.Advance {
			arms := longArms(o.Long, o.Min)
			for i, a := range arms {
				arms[i] = v.Verb + "/" + a
			}
			fmt.Fprintf(&b, "      %s) posse_cw_opt=%s; return 0 ;;\n", strings.Join(arms, "|"), shQuote(o.Long))
		}
	}
	b.WriteString("    esac\n    shift\n  done\n  return 1\n}\n")

	// The git dir, asked of the same repo the verb names. The global prefix
	// is recovered the way posse_seq_gitdir recovers it — rotate the first
	// posse_cw_skip words to the end, drop everything that stood in front of
	// them — because POSIX sh can slice positional parameters no other way
	// and an eval of a re-quoted argv is not a thing to put in a wall.
	//
	// Two calls rather than one `rev-parse --git-dir --git-common-dir`: that
	// form answers in two lines, and splitting it in sh costs either an
	// external (`sed`, which on this PATH is the persona's own shim first —
	// the ranger-base-hr5x lesson) or a quoted-newline parameter expansion
	// nobody reading the shim would want to verify. `--path-format=absolute`
	// is what makes the two comparable: `--git-dir` answers the relative
	// `.git` in a main checkout and an absolute path in a linked worktree.
	fmt.Fprintf(&b, "posse_cw_rp() {\n  posse_cw_flag=$1; shift\n  posse_cw_drop=$(( $# - posse_cw_skip ))\n  posse_cw_i=0\n  while [ $posse_cw_i -lt $posse_cw_skip ]; do set -- \"$@\" \"$1\"; shift; posse_cw_i=$((posse_cw_i+1)); done\n  posse_cw_i=0\n  while [ $posse_cw_i -lt $posse_cw_drop ]; do shift; posse_cw_i=$((posse_cw_i+1)); done\n  %s \"$@\" rev-parse --path-format=absolute \"$posse_cw_flag\" 2>/dev/null\n}\n", q)
	// Fails OPEN when git cannot answer, exactly as the L3 hook's own
	// `posse_gitdir=$(...) || exit 0` does: no git dir means no shared index
	// to protect, and a `--continue` git itself cannot run needs no wall.
	b.WriteString("if posse_cw_hit \"$@\"; then\n")
	b.WriteString("  posse_cw_own=$(posse_cw_rp --git-dir \"$@\")\n")
	b.WriteString("  posse_cw_common=$(posse_cw_rp --git-common-dir \"$@\")\n")
	b.WriteString("  if [ -n \"$posse_cw_own\" ] && [ \"$posse_cw_own\" = \"$posse_cw_common\" ]; then\n    posse_cw_refuse \"$@\"\n  fi\nfi\n")
	return b.String()
}

// ─── The sequencer-audit arm (ranger-base-71g2f) ─────────────────────────────

// sequencerVerbs are the git subcommands that END by DELETING a pseudo-ref,
// and so are the ones that can report success without having finished.
//
// `merge` and `am` are deliberately absent, and both were MEASURED rather
// than reasoned about (2026-09-11, darwin 25.4.0, git 2.50.1, a dispatched
// worktree under the live seatbelt): `git merge --abort` removes MERGE_HEAD
// by unlinking it out of `reset --merge`, not through the ref transaction,
// and came back clean; `git am --abort/--quit` ends by removing the
// `rebase-apply` DIRECTORY, which is an rmdir and not a ref delete, and came
// back clean too. Neither ever writes one of sequencerBlockers, so naming
// them here would add a case label that can never fire.
var sequencerVerbs = []string{"cherry-pick", "revert", "rebase"}

// sequencerBlockers are the pseudo-refs whose survival is the DEFECT: git
// consults exactly these to decide an operation is still in progress, and
// their presence is what turns every later path-limited commit into
// `fatal: cannot do a partial commit during a cherry-pick`.
//
// AUTO_MERGE is NOT one of them, measured the same session: a tree left
// holding only AUTO_MERGE commits path-limited exactly as it always did (it
// is a cached auto-merge tree for `git diff AUTO_MERGE`, nothing more). It is
// stale after a finished operation and so belongs in the recipe below, but
// alarming on it would fire where nothing is wrong.
var sequencerBlockers = []string{"CHERRY_PICK_HEAD", "REVERT_HEAD", "MERGE_HEAD"}

// sequencerLeftovers is sequencerBlockers plus the state that is merely
// stale — what the printed recipe removes, so one line ends the operation
// instead of leaving the seat to find the rest on its next commit.
var sequencerLeftovers = []string{"CHERRY_PICK_HEAD", "REVERT_HEAD", "MERGE_HEAD", "AUTO_MERGE", "MERGE_MSG", "sequencer"}

// renderSequencerAudit is the git shim's one non-deny arm: it refuses to let
// a sequencer verb exit 0 while the operation it claims to have ended is
// still in progress (ranger-base-71g2f, from the ranger-base-a6gcp
// merge-back).
//
// WHAT IT CATCHES. In a dispatched worktree the ref delete that ends a
// cherry-pick takes the SHARED repo's `.git/packed-refs.lock`. When it cannot
// HAVE that lock git gives up the delete and EXITS 0 anyway. The working tree
// is restored and HEAD is right, so every signal a seat can read says the
// command worked. CHERRY_PICK_HEAD survives, and the next path-limited
// commit — the only commit form a crew PID allows — dies at `fatal: cannot do
// a partial commit during a cherry-pick`, in a later Bash call, with nothing
// to connect it to the abort. A seat that reads that fatal as "the PID denies
// my commit" closes its bead with the work uncommitted, and in a dispatched
// worktree uncommitted is gone.
//
// WHY THE LOCK CAN STILL BE UNAVAILABLE. It is no longer the cage refusing to
// hand it over: ADR 0059 D1 grants `<common>/packed-refs.lock` write AND
// unlink, so on the ordinary path git creates the lock, deletes the pseudo-ref
// and removes the lock itself, and every one of the verbs below is clean and
// silent (see the packed-refs.lock block above `sessionGitGrants` in
// seatbelt.go, which carries the measurement and the rejected create-only
// shape). Two routes are left, and this arm is the floor for both:
//
//  1. A STRAY LOCK, from anyone — another session, an operator `gc`, a git
//     that took SIGKILL inside the ~70 ms one holds it. A grant lets git
//     CREATE the file; it does nothing about a file already there. git retries
//     for `core.packedRefsTimeout` (default 1000 ms) once per transaction,
//     three transactions to a sequencer end — 3.4–3.8 s of silence, MEASURED
//     — then gives up the delete and exits 0 with the blocker in place.
//  2. L4, where the common dir is `:ro` and no `.lock` sibling is bound at all
//     (ADR 0059 D4: a bind of an ABSENT source would leave a
//     `packed-refs.lock` DIRECTORY in the operator's git dir). A sequencer end
//     there behaves exactly as every tree did before D1.
//
// MEASURED 2026-09-11 (darwin 25.4.0, git 2.50.1) in a live dispatched
// worktree under the seatbelt, before D1 landed — which is to say with the
// lock unavailable, the shape cases 1 and 2 still have — every verb run
// against a real conflict:
//
//	cherry-pick --abort     rc 0   CHERRY_PICK_HEAD survives
//	cherry-pick --quit      rc 0   CHERRY_PICK_HEAD survives
//	cherry-pick --continue  rc 0   CHERRY_PICK_HEAD survives
//	cherry-pick --skip      rc 0   CHERRY_PICK_HEAD survives
//	revert --abort/--quit   rc 0   REVERT_HEAD survives
//	rebase --abort          rc 0   CHERRY_PICK_HEAD survives
//	rebase --quit           rc 0   CHERRY_PICK_HEAD survives
//	rebase --continue       rc 0   CHERRY_PICK_HEAD survives
//	rebase --skip           rc 1   the one git already says out loud
//	merge --abort           rc 0   clean
//	am --abort/--quit       rc 0   clean
//
// The bead was filed against `--abort`, and the measurement says the bug is
// wider than the bead: a CLEAN, non-conflicting `git cherry-pick <sha>`,
// `git revert <sha>` and `git rebase <sha>` each exit 0 and leak the same
// pseudo-ref. That is why this arm keys on the VERB and not on `--abort` — a
// merge-back seat that only ever cherry-picks cleanly is bitten just as hard,
// and would never have matched a flag-shaped rule.
//
// THE INVARIANT is exactly "rc 0 and a blocker survives". It needs no
// before/after comparison, because a sequencer verb that STOPS — a conflict,
// a rebase pausing at `edit` — exits nonzero, so a zero exit from one of
// these verbs is git's own claim that nothing is in progress. The converse
// holds too: `cherry-pick --quit` and `revert --quit` exit 0 with nothing in
// progress (measured) and leave no blocker, so they do not fire.
//
// THE RECIPE NAMES THE SESSION'S OWN GIT DIR AND NOTHING SHARED (ADR 0059
// D3). Every path it prints is `$posse_sg/<leftover>`, and `$posse_sg` is
// `rev-parse --absolute-git-dir` — the session's own git dir, which for a
// linked worktree is the private `<common>/worktrees/<name>` and not the
// shared part of the common dir. It never names `packed-refs.lock`, not even
// in case 1 where a stray lock is the CAUSE and its name is known: git's lock
// files carry no holder identity and no expiry, so a session cannot tell a
// stranded lock from the one a live `gc` is holding right now, and an `rm` a
// seat pastes on that guess is the destructive act the wall exists to
// prevent. Removing it is the operator's. Pinned by
// TestQASequencerRecipeStaysOutOfTheCommonDir.
//
// IT AUDITS, IT DOES NOT REPAIR. The shim knows the exact files git failed to
// unlink and could remove them, and that was considered. It is not done, and
// after ADR 0059 the reason is no longer "the cage decision is pending": on
// the ordinary path there is nothing left to repair, and what remains is case
// 1, where the leftover the shim can see is downstream of a lock in SHARED
// state that only the operator may touch. A shim that finished git's cleanup
// there would trade a visible alarm for a silent 3.8 s pause and still be
// removing state on a guess. Refusing changes no state and is one line to
// undo if the lane later prefers repair.
//
// THE ARM DOES NOT `exec`. For these verbs the shim runs git as a child and
// exits with its code, which is the only way to look at anything afterwards.
// A git ended by a signal therefore reports the shell's 128+n rather than
// dying of the signal itself; every other verb still execs and is untouched.
//
// Two holes, both inherited from the shim this sits in and neither new: a git
// ALIAS (`alias.cp = cherry-pick`) reaches the real verb without ever
// spelling it, the same hole this file's preamble names for `push`; and a
// leading global option that takes a separate value but is missing from
// globalValueOpts hides the verb, which is why this scan reuses that one
// table instead of keeping a second.
//
// Emitted only for `git`, and only when the real binary resolved at render
// time — the audit has to run `rev-parse` against the same binary, and the
// no-real-binary shim is a best-effort PATH search with no name to run.
//
// It therefore rides a shim the PID's deny list caused to exist, and a PID
// denying no git verb would get no git shim and no arm. That is not a hole
// today, and RenderGates is deliberately not widened to force one: every crew
// PID denies `Bash(git push:*)` and `Bash(git commit unless --)` (AGENTS.md,
// "Landing the plane"; parity's pre-push claim reads the first through
// deniesGitPush), so the arm reaches every seat. A future PID that drops both
// loses the audit — stated here rather than answered by rendering a shim in
// front of a command the PID does not gate at all.
func renderSequencerAudit(cmd, real, dateBin string) string {
	if cmd != "git" || real == "" {
		return ""
	}
	q := shQuote(real)
	var b strings.Builder
	b.WriteString("# ranger-base-71g2f: cherry-pick/revert/rebase can exit 0 without ending\n")
	b.WriteString("# the operation — the pseudo-ref delete needs the SHARED repo's\n")
	b.WriteString("# packed-refs.lock, and where it cannot have one (a stray lock someone\n")
	b.WriteString("# else left, or L4) git gives up the delete and exits 0. Audited here,\n")
	b.WriteString("# never repaired, and the recipe stays in this session's own git dir.\n")
	// The verb scan, and the count of words in front of it: the same walk
	// posse_verb_match does, keeping the global prefix so rev-parse can be
	// asked about the SAME repo the verb ran against (`git -C <repo> …`).
	b.WriteString("posse_seq_scan() {\n  posse_sverb=; posse_sskip=0\n  while [ $# -gt 0 ]; do\n    case \"$1\" in\n")
	if pairs := globalValueOpts[cmd]; len(pairs) > 0 {
		quoted := make([]string, 0, len(pairs))
		for _, o := range pairs {
			quoted = append(quoted, shQuote(o))
		}
		fmt.Fprintf(&b, "      %s)\n        [ $# -ge 2 ] || break\n        posse_sskip=$((posse_sskip+2)); shift 2 ;;\n", strings.Join(quoted, "|"))
	}
	b.WriteString("      -*) posse_sskip=$((posse_sskip+1)); shift ;;\n      *) posse_sverb=$1; break ;;\n    esac\n  done\n")
	verbs := make([]string, 0, len(sequencerVerbs))
	for _, v := range sequencerVerbs {
		verbs = append(verbs, shQuote(v))
	}
	fmt.Fprintf(&b, "  case \"$posse_sverb\" in %s) return 0 ;; esac\n  return 1\n}\n", strings.Join(verbs, "|"))
	// The global prefix, recovered by rotating the first posse_sskip words to
	// the end and dropping everything that stood in front of them. POSIX sh
	// can slice positional parameters no other way, and an eval of a re-quoted
	// argv is not a thing to put in a wall.
	fmt.Fprintf(&b, "posse_seq_gitdir() {\n  posse_sdrop=$(( $# - posse_sskip ))\n  posse_si=0\n  while [ $posse_si -lt $posse_sskip ]; do set -- \"$@\" \"$1\"; shift; posse_si=$((posse_si+1)); done\n  posse_si=0\n  while [ $posse_si -lt $posse_sdrop ]; do shift; posse_si=$((posse_si+1)); done\n  %s \"$@\" rev-parse --absolute-git-dir 2>/dev/null\n}\n", q)
	b.WriteString("posse_seq_left() {\n  posse_sleft=; posse_srm=\n")
	fmt.Fprintf(&b, "  for posse_sm in %s; do\n    [ -e \"$posse_sg/$posse_sm\" ] && posse_sleft=\"$posse_sleft $posse_sm\"\n  done\n", strings.Join(sequencerBlockers, " "))
	fmt.Fprintf(&b, "  for posse_sm in %s; do\n    [ -e \"$posse_sg/$posse_sm\" ] && posse_srm=\"$posse_srm '$posse_sg/$posse_sm'\"\n  done\n", strings.Join(sequencerLeftovers, " "))
	b.WriteString("  [ -n \"$posse_sleft\" ]\n}\n")
	b.WriteString("if posse_seq_scan \"$@\"; then\n")
	fmt.Fprintf(&b, "  %s \"$@\"; posse_src=$?\n", q)
	b.WriteString("  if [ $posse_src -eq 0 ]; then\n    posse_sg=$(posse_seq_gitdir \"$@\")\n    if [ -n \"$posse_sg\" ] && posse_seq_left; then\n")
	b.WriteString("      echo \"posse gate: git $* exited 0 but the operation is STILL IN PROGRESS:$posse_sleft survives in $posse_sg (ranger-base-71g2f).\" >&2\n")
	b.WriteString("      echo \"  git's delete of that pseudo-ref needs the SHARED repo's .git/packed-refs.lock and could not have it — a stray lock someone left there, or L4 — so git gave up the delete and exited 0.\" >&2\n")
	b.WriteString("      echo \"  Left alone, your next path-limited commit dies at 'fatal: cannot do a partial commit during a cherry-pick' — that is THIS, not your PID.\" >&2\n")
	b.WriteString("      echo \"  End it by hand — all of these are in YOUR OWN git dir — then re-read the tree with git status:\" >&2\n")
	b.WriteString("      echo \"    rm -rf --$posse_srm\" >&2\n")
	// D3: the seat is told what it may NOT do, in the same breath, because
	// the stray lock is the one thing it can see and the one thing it must
	// leave alone.
	b.WriteString("      echo \"  Touch nothing in the SHARED git dir: a stray packed-refs.lock there is the operator's to remove, never yours (ADR 0059 D3). Say so on your bead.\" >&2\n")
	fmt.Fprintf(&b, "      echo \"%s git $* exited 0 leaving$posse_sleft (alarm: ranger-base-71g2f)\" >> \"$RHQ_GATE_LOG\" 2>/dev/null\n", refusalTimestamp(dateBin))
	b.WriteString("      exit 1\n    fi\n  fi\n  exit $posse_src\nfi\n")
	return b.String()
}

// ─── The data-ceiling argv arm (ADR 0069) ────────────────────────────────────

// dataCeilingArgvWayThrough is ADR 0069 D4's remedy, printed by the bd
// shim's own ceiling refusal below — not DataCeilingWayThrough, which talks
// about a STAGED file. Nothing is staged here: bd has not run yet, so the
// fix is to retype the command rather than edit a tree.
const dataCeilingArgvWayThrough = `the way through: retype the bd command with the system of record's id in
place of the paste; for a -f/--file/--body-file file, remove the paste from
the file first. There is no private db to re-file this into: the ceiling is
about whether it may exist here at all, not about where it may go. The
refusal gives the class and a hit count and never the text it matched — a
refusal is itself a local file (the terminal, the transcript, refusals.log),
and printing the match would breach the ceiling by the wall's own hand.`

// dataCeilingArgvFooter is ADR 0069 D4's footer line. It is not
// ceilingFooter (the commit hook's): that one names the REPO's visibility
// stamp, which this shim never reads — it is rendered once per persona,
// outside any one repo, and runs the same whichever repo bd is pointed at.
const dataCeilingArgvFooter = "this wall runs under every visibility stamp; the commit hook stands behind it and REPORTS what reaches the db (ADR 0068)."

// renderDataCeilingArgvGuard is the bd shim's ADR 0069 arm: every argv word
// bd was about to see, plus the content of every REGULAR file named by
// -f/--file/--body-file (either spelling), judged by the SAME posse_check
// the commit hook's own ceiling arms use (posseCheckFunc), class-only
// always, with its own refusal function — never posse_refuse, which echoes
// $* to stderr and to refusals.log and would breach the ceiling by the
// wall's own hand (D4). No override (D5): the writer is the one typing, and
// the remedy is always performable.
//
// "" for any cmd but "bd", and "" when the instance configured no ceiling —
// the bd shim then renders exactly as it did before this arm existed
// (ADR 0069 D1, Verification 5).
//
// STDIN IS NEVER OPENED (D2, measured): a file value of "-" or a path
// beginning /dev/ or /proc/ is skipped by the case arm below before `cat`
// ever runs, so /dev/stdin backed by a regular redirect is never consumed
// out from under bd — the shim reads a copy by name, never bd's own stream.
// `bd close -f` is `--force`: the word after it is an id or a flag, not a
// file, and if a regular file of that name happens to exist in the cwd the
// arm reads it — a read, not a change to what bd does with it (D2).
func renderDataCeilingArgvGuard(cmd string, ceiling []OpsPattern, dateBin string) string {
	if cmd != "bd" || len(ceiling) == 0 {
		return ""
	}
	var checks strings.Builder
	for _, p := range ceiling {
		checks.WriteString(opsCheckCall("", p.Class, p.ERE, true))
	}
	var b strings.Builder
	b.WriteString(shComment("", `─── ADR 0069: the data ceiling's write-time arm, over bd argv ──────────
Every argv word bd was about to see, one per line, plus the content of
every REGULAR file named by -f/--file/--body-file (separate or '=' form) —
read only when its value is not '-' and does not begin /dev/ or /proc/, so
bd's stdin is never opened out from under it (D2, measured). Same classes,
same posse_check, same class-only disclosure as the commit hook's own
ceiling arms (D3) — one dialect, not two. Its own refusal below, never
posse_refuse, which echoes $* and would breach the ceiling by the wall's
own hand (D4). No override (D5): the writer is the one typing, and the
remedy is always performable.`))
	b.WriteString(posseCheckFunc)
	b.WriteString(`posse_bd_ceiling_files() {
  posse_bd_cf=
  while [ $# -gt 0 ]; do
    case "$1" in
      -f|--file|--body-file)
        shift
        [ $# -gt 0 ] && posse_bd_cf="$posse_bd_cf
$1"
        ;;
      -f=*|--file=*|--body-file=*)
        posse_bd_cf="$posse_bd_cf
${1#*=}"
        ;;
    esac
    [ $# -gt 0 ] && shift
  done
}
posse_bd_ceiling_files "$@"
posse_added=$(printf '%s\n' "$@")
if [ -n "$posse_bd_cf" ]; then
  posse_bd_cifs=$IFS
  IFS='
'
  for posse_bd_cp in $posse_bd_cf; do
    IFS=$posse_bd_cifs
    case "$posse_bd_cp" in
      ''|-|/dev/*|/proc/*) continue ;;
    esac
    if [ -f "$posse_bd_cp" ]; then
      posse_added="$posse_added
$(cat -- "$posse_bd_cp" 2>/dev/null)"
    fi
  done
  IFS=$posse_bd_cifs
fi
posse_bad=''
`)
	b.WriteString(checks.String())
	b.WriteString(`if [ -n "$posse_bad" ]; then
  {
    echo "refused by posse gate: bd argv carries data-ceiling content — bd shim, session ${RHQ_PERSONA:-?}"
    printf '%s' "$posse_bad"
    echo ` + shQuote(DataCeilingRule) + `
    echo ` + shQuote(dataCeilingArgvWayThrough) + `
    echo "  ` + dataCeilingArgvFooter + `"
  } >&2
`)
	fmt.Fprintf(&b, "  echo \"%s %s [bd shim] (bd argv) session ${RHQ_PERSONA:-?}\" >> \"$RHQ_GATE_LOG\" 2>/dev/null\n", refusalTimestamp(dateBin), dataCeilingScanLabel)
	b.WriteString(`  exit 1
fi
`)
	return b.String()
}

// ─── The bd write-lock arm (ADR 0073 D2) ─────────────────────────────────────

// renderBdWriteTail is cmd=="bd"'s own ending for renderShim, replacing the
// generic "exec <real> \"$@\"" tail every other shim gets: ADR 0073 D1
// locks every bd WRITE, not only the four verbs ADR 0072's line-cliff judge
// knows how to project, so the thing that decides whether this call routes
// through posse has to be the thing that picks the final exec target — not
// a check layered in front of one the generic tail already chose.
//
// It resolves "the real bd" into posse_bd_real first (the literal path, or
// — when nothing outside the gates dir answered to "bd" at render time —
// the same PATH search the generic tail falls back to, except its result
// is kept in a variable instead of exec'd on the spot, since both branches
// below need it and only one is reached). It then classifies the call
// exactly as bdVerbWrites does (bdwritelock.go): skip bd's own global
// options (globalValueOpts["bd"]'s pairs, then any other leading "-token"
// singly), read the first remaining token as the verb and, for the two
// verbs whose OWN second token changes the answer, that token as the sub.
// Everything not named here — including no verb at all — fails safe to a
// write, the same direction bdVerbWrites fails in.
//
// A write execs `posse gates bd-write --real <posse_bd_real> -- "$@"`
// instead of bd — that subcommand takes D1's lock on an fd that survives
// the exec, runs ADR 0072's judge under it, and only then execs bd itself,
// so a refused write never starts bd and a passing one's exit code is
// bd's own. A read, and a write when posse cannot be found (posseBin is ""
// at render time, or the file is gone by run time — resolved once in
// RenderGates via resolveOutside, which already excludes this persona's
// own gates dir), both fall through to the same `exec "$posse_bd_real"
// "$@"` the generic tail would have written: a wall that blocks every bd
// write because posse moved is worse than the race D1 exists to close,
// and D3/D4's read-back is the backstop either way (ADR 0073,
// Consequences). $RHQ_GATE_LOG is passed through explicitly on the write
// exec: it is this script's own local assignment, not an exported
// variable, and the subcommand is the one that writes the refusals.log
// line on a line-cliff refusal (ADR 0072 D2's own spelling, not
// posse_refuse's, which echoes $* and this arm never does).
func renderBdWriteTail(real, posseBin string) string {
	var b strings.Builder
	b.WriteString(shComment("", `─── ADR 0073 D2: the bd write-lock arm ──────────────────────────────
Every write verb — bdVerbWrites' own fail-safe classification, mirrored
here in sh — execs through posse's own "gates bd-write" instead of bd
directly: that subcommand takes D1's per-store flock on an fd that
SURVIVES the exec (bd inherits the lock's open file description, so the
lock is held exactly as long as bd runs), runs ADR 0072's line-cliff judge
under it (closing the TOCTOU the separate "gates bd-line" call used to
carry), and only then execs bd. Reads skip this arm entirely and exec bd
directly, exactly as every other shim's tail does.`))
	if real != "" {
		fmt.Fprintf(&b, "posse_bd_real=%s\n", shQuote(real))
	} else {
		// Not on PATH at render time: search at run time, skipping our own
		// dir, into a variable rather than exec'ing inline — the generic
		// tail's own fallback, kept for later instead of acted on now.
		b.WriteString("self=$(cd \"$(dirname \"$0\")\" && pwd)\nIFS=:\nposse_bd_real=\nfor d in $PATH; do\n  [ \"$d\" = \"$self\" ] && continue\n  if [ -x \"$d/bd\" ]; then posse_bd_real=\"$d/bd\"; break; fi\ndone\nunset IFS\nif [ -z \"$posse_bd_real\" ]; then\n  echo \"posse gate: bd: real binary not found\" >&2\n  exit 127\nfi\n")
	}
	b.WriteString("posse_bw_verb=\nposse_bw_sub=\n")
	b.WriteString("posse_bdwrite_verb() {\n  while [ $# -gt 0 ]; do\n    case \"$1\" in\n")
	if pairs := globalValueOpts["bd"]; len(pairs) > 0 {
		quoted := make([]string, 0, len(pairs))
		for _, o := range pairs {
			quoted = append(quoted, shQuote(o))
		}
		fmt.Fprintf(&b, "      %s)\n        [ $# -ge 2 ] || return 0\n        shift 2 ;;\n", strings.Join(quoted, "|"))
	}
	b.WriteString("      -*) shift ;;\n      *) posse_bw_verb=$1; shift; posse_bw_sub=$1; return 0 ;;\n    esac\n  done\n}\n")
	b.WriteString("posse_bdwrite_verb \"$@\"\n")
	b.WriteString(`case "$posse_bw_verb" in
  show|list|ready|blocked|info|where|stats|search|count|version|help|prime|onboard)
    posse_bw_write=0 ;;
  comments)
    case "$posse_bw_sub" in
      add) posse_bw_write=1 ;;
      *) posse_bw_write=0 ;;
    esac ;;
  dep)
    case "$posse_bw_sub" in
      list|tree) posse_bw_write=0 ;;
      *) posse_bw_write=1 ;;
    esac ;;
  *)
    posse_bw_write=1 ;;
esac
`)
	fmt.Fprintf(&b, "if [ \"$posse_bw_write\" = 1 ]; then\n  posse_bw_bin=%s\n", shQuote(posseBin))
	b.WriteString("  if [ -n \"$posse_bw_bin\" ] && [ -x \"$posse_bw_bin\" ]; then\n")
	b.WriteString("    RHQ_GATE_LOG=\"$RHQ_GATE_LOG\" exec \"$posse_bw_bin\" gates bd-write --real \"$posse_bd_real\" -- \"$@\"\n")
	b.WriteString("  fi\n")
	b.WriteString("  echo \"posse gate: bd write lock skipped — posse binary not found at render time (ADR 0073)\" >&2\n")
	b.WriteString("fi\n")
	b.WriteString("exec \"$posse_bd_real\" \"$@\"\n")
	return b.String()
}

// ─── The gate shell (ADR 0009) ───────────────────────────────────────────────

// A runtime that re-execs a *login* shell per command (grok 1.0.5) hands
// PATH to macOS path_helper, which demotes the gates dir below /usr/bin —
// the typed prefix of ADR 0002 §3 is undone before the command runs and
// the shim never fires (rangerhq-vjl). So the shell itself becomes ours:
// next to the shims we render RHQ_HOME/state/gates/<persona>/shell/<base>,
// a POSIX sh wrapper that guards PATH inside the -c string (and inside a
// runtime's user-command slot, which runs after the snapshot replay) and
// then execs the real shell. The typed line points SHELL/GROK_SHELL at it
// on every runtime — uniform, so a future runtime that starts snapshotting
// a login shell inherits the fix instead of a silent regression.
//
// The guard tests PRECEDENCE, not presence. A presence test reads as the
// idempotent spelling, and ADR 0009 §1 wrote it that way, but it is a
// no-op exactly when it is needed: the typed line already puts the gates
// dir on PATH, so path_helper *demotes* it rather than dropping it, and
// `command -v git` still answered /usr/bin/git in a live grok session with
// the wrapper installed (rangerhq-e43). Re-prepending when the dir is not
// already first costs at most a duplicate entry, which PATH lookup ignores.
//
// A mis-parse is a LOUD failure (the persona's shell breaks), never a
// silent bypass. Runtime.NoGateShell (gate_shell: false) is the exit hatch
// for a runtime that chokes on a wrapper; parity then falls back to
// unrealized for Bash(...) denies there.

// gateShellScript is docs/adr/0009-gate-shell.probe.sh — the shape verified
// on grok 1.0.5, claude and codex 0.147 — with three placeholders rendered
// per persona. Keep it in step with the probe rather than re-deriving it.
const gateShellScript = `#!/bin/sh
# posse gate shell for __PERSONA__ — __RENDERER__ at launch from the PID; do not edit (ADR 0009).
# Stands in for the login shell a runtime re-execs.
G=__GATES_BIN__   # rendered: RHQ_HOME/state/gates/<persona>/bin
REAL=__REAL__
LOG=__GATES_DIR__/shell.log
PRE="_rgp=; _rgr=\"\$PATH:\"; while [ -n \"\$_rgr\" ]; do _rge=\${_rgr%%:*}; _rgr=\${_rgr#*:}; case \"\$_rge\" in ''|*/gates/*) ;; *) _rgp=\"\$_rgp:\$_rge\";; esac; done; PATH=\"$G\$_rgp\"; export PATH; unset _rgp _rgr _rge; "
# The guard REBUILDS PATH rather than testing it, because it has two jobs.
# (a) This persona's gates dir must be FIRST, not merely present: the typed
# line already puts it on PATH, so path_helper (via /etc/zprofile, which runs
# before this -c string) demotes it below /usr/bin instead of dropping it
# (rangerhq-e43). (b) NO OTHER persona's gates dir may be on PATH at all: a
# persona hand-launched from another persona's pane inherits that pane's PATH,
# whose head is the LAUNCHING persona's shim dir, and a verb only THAT PID
# denies has no shim of ours to shadow it — so the launched session is refused
# by a rule it does not carry (rangerhq-v553). "Ours" is spelled the way
# PathOutsideGates spells it, a 'gates' path ELEMENT, so /opt/gateskeeper is
# not ours here either; $G is dropped by that same test and re-prepended,
# which is what makes (a) and (b) one loop.
eval "$PRE"   # the wrapper's own env too: exec hands it to REAL, and an
              # interactive/login shell with no -c string sees it nowhere else.
# Walk argv like the shell does: leading -x/+x words are options (-o/-O/+o/+O
# and --rcfile/--init-file consume a value; '--' ends them). If a -c was
# seen, the first operand is the command string: prefix it. If the operand
# after that (argv0) is '--', the next one is grok's user-command slot: prefix
# it too, so the guard runs after the snapshot replay. Everything else passes.
n=$#; i=0; st=opts; cflag=0
while [ $i -lt $n ]; do
  a=$1; shift; i=$((i+1))
  case $st in
    opts)
      case "$a" in
        --) st=str ;;
        -o|+o|-O|+O|--rcfile|--init-file) st=optval ;;
        -[!-]*) case "${a#-}" in *[!a-zA-Z]*) ;; *c*) cflag=1;; esac ;;
        --*|+*) ;;
        *) if [ $cflag -eq 1 ]; then a="$PRE$a"; st=argv0; else st=done; fi ;;
      esac ;;
    optval) st=opts ;;
    str)  if [ $cflag -eq 1 ]; then a="$PRE$a"; st=argv0; else st=done; fi ;;
    argv0) if [ "$a" = "--" ]; then st=usercmd; else st=done; fi ;;
    usercmd) a="case \"\$PATH:\" in \"$G\":*) ;; *) echo \"__STAMP__ gates dir not first in replayed PATH; re-prepended (path_helper/rc reorder?)\" >> '$LOG' 2>/dev/null;; esac; $PRE$a"; st=done ;;
    done) ;;
  esac
  set -- "$@" "$a"
done
exec "$REAL" "$@"
`

// The two placeholder-free ends of PRE above, as they appear in the argv of
// anything the gate shell exec'd — read by the load guard's orphan report
// (loadguard.go), which is the one consumer that must recognise our own
// preamble in a stranger's `ps` row.
//
// A forked subshell never execs, so it keeps its parent's whole -c string:
// that is what makes the preamble a reliable "this process came out of a
// gated command" marker, and it is the same property that sent teau's first
// diagnosis into the preamble when the argv was read as a stack. Both ends
// are needed and neither is decoration — the HEAD says the string is ours,
// and the TAIL is where our text stops and the persona's command begins, so
// the report can show what the process actually was. Everything between them
// interpolates $G (the persona's gates bin) and cannot be matched literally.
//
// TestGateShellPreambleEndsMatchTheScript renders the script and pins both
// against it, so a preamble edit that forgets this pair fails there rather
// than silently turning the report off.
const (
	gateShellPreambleHead = `_rgp=; _rgr="$PATH:"; while [ -n "$_rgr" ]; do `
	gateShellPreambleTail = `; export PATH; unset _rgp _rgr _rge; `
)

// realShell resolves the shell the gate wrapper execs and the basename it
// must be installed under: $SHELL when it is a bash or zsh that is really
// there, else the first of zsh/bash on PATH, else /bin/sh. The basename
// matters — a runtime that picks its snapshot dialect from the shell's
// name (grok does) must still pick right through the wrapper.
//
// The search is not decoration. At `cage: container` this same renderer
// runs INSIDE the image (rangerhq-6so), where $SHELL is unset and
// /bin/zsh does not exist — and a wrapper whose REAL cannot be exec'd is a
// dead gate shell, which is a shell verb that is not refused. Resolution
// happens where the binaries are, on both sides of the boundary; the host
// keeps its old answer because $SHELL is set there and /bin/zsh exists.
//
// A candidate that is itself a rendered wrapper is REFUSED, at both arms.
// This is the whole of ranger-base-f0ay: a wrapper is installed as
// state/gates/<persona>/shell/zsh, so it has a shell's basename and stats
// like one, and every property this function used to test was true of it.
// A render running while $SHELL was another persona's wrapper therefore
// captured that wrapper as REAL, and wrappers chained persona-to-persona
// instead of ending at a shell. On 2026-08-27 the chain closed into a
// two-node cycle and every spawn entering it exec-looped, each hop
// prepending its PRE guard to the -c string until E2BIG ~40 minutes later:
// the fleet-wide Bash wedge. Refusing costs nothing when $SHELL is honest
// and falls through to the search, which sheds gates dirs already.
func realShell(binDir string) (real, base string) {
	if s := os.Getenv("SHELL"); s != "" {
		switch b := filepath.Base(s); b {
		case "bash", "zsh":
			if st, err := os.Stat(s); err == nil && !st.IsDir() && !isGateWrapper(s) {
				return s, b
			}
		}
	}
	for _, b := range []string{"zsh", "bash"} {
		if p := resolveOutside(b, binDir); p != "" && !isGateWrapper(p) {
			return p, b
		}
	}
	// Every image has /bin/sh, and the wrapper script is POSIX sh — so this
	// is a working gate shell, not a placeholder. It costs the dialect a
	// runtime might infer from the name, which is why it is last.
	return "/bin/sh", "sh"
}

// gateShellMarker is the wrapper's own signature, carried on its second
// line. Content is the only thing that tells a wrapper apart from the
// shell it stands in front of: it is NAMED zsh on purpose, and it is a
// readable executable file, so name and stat both say "shell". The marker
// travels with the file — across a second RHQ_HOME, and across the cage
// render at CageStateRoot, neither of which is under this host's state
// dir. TestGateShellScriptCarriesItsMarker pins it to the script.
const gateShellMarker = "posse gate shell"

// isGateWrapper reports whether p is one of our rendered gate shells and
// so must never be exec'd by another one (ranger-base-f0ay).
//
// Two tests, either sufficient, because they fail in opposite directions:
// the path test recognizes a wrapper whose content we cannot read, and the
// content test recognizes one that a second RHQ_HOME put somewhere this
// process would not think to look. A `gates` PATH ELEMENT is how
// PathOutsideGates already spells "ours", and it is the same test — so
// /opt/gateskeeper/bin/zsh is not one of ours here either. False on error:
// an unreadable candidate is refused a line later by os.Stat anyway, and
// the render-time assertion is the backstop for whatever slips past.
//
// isRegularFile gates the open: os.Open on a FIFO with no writer never
// returns, so a named pipe on the candidate path hung this exact check
// (ranger-base-o5fpa; ranger-base-92n5p and ranger-base-gs9r taught the
// same lesson to installHook and l3Identity). A special file is never our
// render, so answering false here is the same call isRegularFile's other
// callers already make, not a new one — and it costs nothing a real
// wrapper needed: os.Stat follows symlinks, so a link to a regular file is
// still checked below exactly as before.
func isGateWrapper(p string) bool {
	if p == "" {
		return false
	}
	sep := string(filepath.Separator)
	if strings.Contains(p, sep+"gates"+sep) {
		return true
	}
	if !isRegularFile(p) {
		return false
	}
	f, err := os.Open(p)
	if err != nil {
		return false
	}
	defer f.Close()
	head, _ := io.ReadAll(io.LimitReader(f, 512))
	return strings.Contains(string(head), gateShellMarker)
}

// renderGateShell writes gates/<persona>/shell/<basename> and returns its
// path. The dir is cleared first, so a wrapper left by a different $SHELL
// does not linger.
func renderGateShell(persona, gatesDir, binDir string) (string, error) {
	real, base := realShell(binDir)
	return writeGateShell(persona, gatesDir, binDir, real, base)
}

// writeGateShell is renderGateShell's second half, split off so the
// invariant below can be asserted against a REAL of the test's choosing —
// realShell alone refuses the wrapper it is handed, and a defense that
// only its own caller can reach is a defense nothing pins.
//
// THE INVARIANT: a wrapper's REAL must resolve OUTSIDE every gates dir.
// Refusing the render is the loud failure ADR 0009 asks for everywhere
// else in this file — the launch fails, someone reads why. Writing the
// chain link instead is silent until the day it closes a cycle and takes
// the fleet down for two hours with zero bytes of output (2026-08-27).
// It is asserted before the dir is cleared: a render this refuses must
// not also be the thing that removes a working wrapper.
func writeGateShell(persona, gatesDir, binDir, real, base string) (string, error) {
	if isGateWrapper(real) {
		return "", fmt.Errorf("refusing to render %s's gate shell: REAL would be a gate wrapper (%s), not a shell — wrappers must exec a real shell, never each other (ADR 0009 §1; ranger-base-f0ay). $SHELL=%s: this render is running under a gated context",
			persona, real, os.Getenv("SHELL"))
	}
	dir := filepath.Join(gatesDir, "shell")
	if err := os.RemoveAll(dir); err != nil {
		return "", err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	script := strings.NewReplacer(
		"__PERSONA__", persona,
		// Which posse wrote this wrapper, not only that a launch did
		// (ranger-base-vso72).
		"__RENDERER__", RenderedByPosse(),
		"__GATES_BIN__", shQuote(binDir),
		"__REAL__", shQuote(real),
		"__GATES_DIR__", shQuote(gatesDir),
		// The note's own timestamp, resolved here for the reason
		// refusalTimestamp gives — and the note is exactly the moment the
		// bare form was worst: it fires when the gates dir is NOT first in
		// the replayed PATH, so `date` is looked up against a PATH some
		// other element leads, before PRE has rebuilt it.
		"__STAMP__", quotedStamp(resolveOutside("date", binDir)),
	).Replace(gateShellScript)
	p := filepath.Join(dir, base)
	if err := WriteExecutable(p, []byte(script), 0o755); err != nil {
		return "", err
	}
	return p, nil
}

// GatePrefix is what goes in front of the typed persona command so the
// shims win the PATH race: PATH=<bin>:$PATH, plus SHELL/GROK_SHELL pointing
// at the gate shell (ADR 0009 §2) so a runtime that re-execs a login shell
// re-execs ours. shell == "" (Runtime.NoGateShell) drops the two vars.
func GatePrefix(binDir, shell string) string {
	p := "PATH=" + shQuote(binDir) + `:"$PATH" `
	if shell != "" {
		p += "SHELL=" + shQuote(shell) + " GROK_SHELL=" + shQuote(shell) + " "
	}
	return p
}

// WrapWithGates renders the persona's gates and returns the command with
// the gate prefix typed in front, plus the gates dir for RHQ_GATES_DIR and
// the gate shell's path. The wrapper is rendered whatever the runtime; rt
// only decides whether the typed line points SHELL/GROK_SHELL at it
// (Runtime.NoGateShell drops them — ADR 0009 §2). rt may be nil.
//
// AND IT IS WHERE ADR 0077 D1's RUNTIME-HOME PIN GOES, beside the gate
// prefix and after it: RuntimeHomePin (runtimehome.go) types this runtime's
// home variable onto the line in the arm posse's own environment is in, so
// the seat resolves the file posse seeded rather than the one the
// multiplexer server's frozen environment happens to name.
//
// HERE AND NOT AT THE CALL SITES, because there are three of them and they
// must not drift: planLaunch, RelaunchAgent (herdrback.go — the bead asks
// for that line explicitly) and the runtime probe (runtimeprobe.go), whose
// whole job is to measure what a seat does. All three already take the gate
// prefix from this one function for that reason, and the pin belongs to the
// same prefix. The container tier reaches none of them — it takes WrapInCage
// and its own cage HOME (SeedCageHome), which ADR 0077 D1 leaves out of
// scope.
//
// AND IT IS WHERE THE TRANSCRIPT CEILING GOES, for the identical reason and
// at the identical altitude: TranscriptPin (transcript.go) types this
// runtime's transcript-suppression variable in the arm `session_transcripts:`
// puts the repo at DIR in — set for an `off` repo, unset for every other
// claude launch.
//
// `dir` is this parameter's whole purpose, and it is resolved through
// hookRepo BECAUSE a dispatched seat's dir is its own linked worktree under
// ~/.posse/worktrees and not the repo the operator marked. SessionTranscripts
// compares by path IDENTITY (samePath), so a worktree path matches no config
// key at all: without the resolution the ceiling would read `on` for every
// dispatched seat in the marked repo and fire only for a crew session in the
// shared checkout — closed where nobody needed it and open where the ruling
// was. hookRepo is the same `--git-common-dir` answer the commit-wall
// installers already take for the same question (ADR 0081's owning home), so
// the two walls cannot disagree about which repo a session is in.
//
// The container tier is out of scope here the same way D1 is, and
// transcript.go's TranscriptOffVar doc says what that costs.
func (a *App) WrapWithGates(persona string, rt *Runtime, deny []string, dir, cmd string) (wrapped, gatesDir, shell string, err error) {
	gatesDir, binDir, shell, err := a.RenderGates(persona, deny)
	if err != nil {
		return "", "", "", err
	}
	typed := shell
	if rt != nil && rt.NoGateShell {
		typed = ""
	}
	mode, _ := a.SessionTranscripts(hookRepo(dir))
	return GatePrefix(binDir, typed) + RuntimeHomePin(rt) + RuntimeLineEnv(rt) + TranscriptPin(rt, mode) + cmd, gatesDir, shell, nil
}

// ─── L3: git pre-push hook ───────────────────────────────────────────────────

// prePushMarker identifies our hook so install replaces its own and never
// a foreign one.
const prePushMarker = "# posse-gate"

// ownsHook reports whether body is one of ours — this hook's marker.
func ownsHook(body, marker string) bool {
	return strings.Contains(body, marker)
}

// hookStampFunc is the timestamp helper both L3 hooks call for their
// refusals.log lines. They used to spell `date` bare, and a hook runs
// inside the persona's session: the gate shim dir leads that PATH by
// construction (ADR 0009 §1), so under a PID carrying Bash(date:*) the
// bare name reached the persona's OWN date shim, which refused. The line
// was written with no time in front of it and a stray "refused by posse
// gate: date" landed on stderr in the middle of a git command
// (ranger-base-l97n, the residual of ranger-base-hr5x — bounded at one
// refused child there, since hr5x took the cycle out of the shim itself).
//
// The lookup skips every gates dir, spelled the way PathOutsideGates
// spells it (a 'gates' path ELEMENT, so /opt/gateskeeper is not ours), and
// walks PATH by chopping rather than by IFS-splitting it: the same shape
// the gate shell's PRE uses, and for the same reasons — no IFS to restore
// for the caller and no glob in a PATH element to expand.
//
// PATH ITSELF IS LEFT ALONE. Scrubbing the gates dirs off it for the
// hook's duration is the shorter fix and the wrong one: installHook chains
// a foreign hook behind ours, and that hook would then run with the
// persona's fence taken off its PATH. The timestamp is cosmetic; the fence
// is not.
//
// "-" when date is nowhere outside the gates — a line that keeps its shape
// with the time unknown, never one that re-enters a shim.
const hookStampFunc = `# The refusal lines below timestamp with posse_stamp and never with a bare
# 'date': this hook runs inside a persona session whose PATH leads with that
# session's gate shim dir, so the bare name is answered by the session's own
# gate (ranger-base-l97n). The lookup skips every gates dir and leaves PATH
# itself alone — a chained foreign hook inherits this PATH.
posse_stamp() {
  posse_sd=''; posse_sr="$PATH:"
  while [ -n "$posse_sr" ]; do
    posse_se=${posse_sr%%:*}; posse_sr=${posse_sr#*:}
    case "$posse_se" in ''|*/gates/*) continue ;; esac
    if [ -x "$posse_se/date" ]; then posse_sd=$posse_se/date; break; fi
  done
  if [ -n "$posse_sd" ]; then "$posse_sd" -u +%Y-%m-%dT%H:%M:%SZ; else printf '%s' -; fi
}
`

// hookJudgeFunc is `posse_judged_by`, the provenance line every refusal in
// the COMMIT guard ends with: which posse judged it (ranger-base-g1jqt).
//
// THE GAP. A refusal names the rule, the way through, the visibility stamp
// and the override. It named no binary — and a commit-guard refusal is a
// claim made by TWO of them, neither necessarily a descendant of the rule it
// cites: the words are this FILE's, rendered by whichever posse last ran
// `posse gates install-hooks` here, and check 4's verdict is taken live by
// the posse on PATH. ranger-base-li3up is what that costs. A hook rendered
// by a binary 59 commits behind main refused a commit whose subject named
// the branch's OWN bead; AGENTS.md "Landing the plane" says that one id is
// exempt; the exemption had landed and the installed binary predated it, and
// nothing on screen could break the tie. A P2 filed against correct code,
// and a seat dispatched to rediscover an install skew ranger-base-v81vo had
// already measured.
//
// A READING, NEVER A CONTROL — wallrenderer.go's own stance for the same
// question one surface over. It prints, it decides nothing, and it is paid
// only on a refusal, which is already the expensive path, so it costs no
// committer anything they were not already paying. The control was priced
// and refused: ranger-base-v81vo §4 on a freshness door that compares the
// installed binary to the tree — red for every seat for the whole gap
// between a landing and an install, over a condition no seat can fix.
//
// WHY THE VERSION IS READ LIVE AND NEVER RENDERED IN. renderstamp.go
// excludes the L3 hook bodies from RenderedByPosse() for a reason that still
// holds: hook identity is byte-for-byte against this binary's own render
// (ADR 0023), so a version LITERAL in these bytes would read every hook on
// the box as degraded after any `make install`, including installs that
// change nothing a hook renders — a stamp that cries wolf on every release
// is a stamp nobody reads. This is the other half of that sentence and not
// an exception to it: nothing is baked in, these bytes are identical under
// every version, and the one version named is the one that answered.
//
// ONE FUNCTION FOR THE WHOLE BODY, not a line per check. The commit guard is
// four walls in one slot and it refuses from four sites — visGuardRefusal
// (the data ceiling's three arms, the beads db, the docs genre, staged
// markdown, check 3's three arms and check 4), the NOTES.md arm, the
// shared-index form arm and the constitution arm. Checks 0-3 are frozen
// renders judged by whoever wrote this file, so they need the first half of
// this line exactly as much as check 4 needs the second.
//
// THE LAG READING IS NOT HERE, deliberately, and this is the bead's own open
// question answered: this line NAMES a binary and POINTS at the reading,
// rather than taking it. `posse gates <persona>` is where that reading
// lives, it is a `git log` in another repo plus a launcher search, and the
// refusal path is inside git's own hook — the worst place on the box to
// block. The pointer also keeps this line correct as that surface improves:
// ranger-base-m1obc landed the third lagCategory row on main (c156eb73)
// while this was being written, so what it points at now names the
// commit-time class in its own sentence instead of reporting a commit-time
// decision under "rendering a wall" beside a cost sentence about seatbelts
// and cage mounts — which is the mis-read ranger-base-v81vo §3 measured, and
// what printing the lag HERE would have frozen into these bytes. That is
// also why m1obc does not own this bead: a category row is read at `posse
// gates` by someone who already suspects an install skew, and the committer
// being refused has not formed that suspicion yet. The two are complements
// and this line is the join.
//
// The call sits inside a `command -v posse` body, which is HOOK_DEPS' premise
// for leaving `posse` off the clean-room probe (scripts/cleanroom.sh) and is
// MEASURED by TestHookDepsNamesEveryCommandTheRenderedHooksCall —
// containment, not a call shape, so a second call site is covered by the pin
// that was written for the first. An unreadable answer is SAID and never
// dropped: no posse on PATH, or a session whose own gate refuses the verb,
// is a box where every arm that asks the binary was skipped and not passed,
// and that is the one thing a reader of a clean scan must not have to guess.
const hookJudgeFunc = `# Every refusal below ends with posse_judged_by: which posse judged it. A
# refusal is only as new as the two binaries behind it — this file's render
# and the posse on PATH — and neither is necessarily a descendant of the rule
# it cites (ranger-base-g1jqt, from ranger-base-li3up). A READING, NEVER A
# CONTROL: it decides nothing, it is paid only on a refusal, and no version
# is baked into these bytes (renderstamp.go — a literal here would read every
# hook on the box as degraded after any install).
posse_judged_by() {
  posse_jb=''
  if command -v posse >/dev/null 2>&1; then
    posse_jb=$(posse version 2>/dev/null)
  fi
  if [ -n "$posse_jb" ]; then
    printf '%s\n' "  judged by: $posse_jb"
  else
    echo "  judged by: no posse answered on PATH — absent here, or refused by this"
    echo "  session's own gate — so any arm that asks the binary was SKIPPED, not passed"
  fi
  echo "  worded by whichever posse last ran 'posse gates install-hooks' here, which"
  echo "  may be an older one: a refusal is only as new as those two. 'posse gates"
  echo "  ${RHQ_PERSONA:-<persona>}' counts the landed commits the judging binary is missing."
}
`

// hookMatchedBlockFunc is `posse_matched_block`, the one thing every refusal
// in this hook prints its MATCHED LINES through (ranger-base-hegka, escaped
// from ranger-base-g1jqt).
//
// THE DEFECT IT CLOSES. visGuardRefusal.render emitted the block with
// `printf '%s' "$posse_bad"` and no trailing newline, on the premise that the
// variable carries its own: the arms that build their badVar line by line do
// terminate every line with one (the data ceiling's, the constitution
// class's). The arms whose badVar comes out of a COMMAND SUBSTITUTION do not,
// and cannot — `$(...)` strips every trailing newline by definition, which no
// amount of \n on the Go side survives (vulnprivate.go terminates each hit
// line correctly, and check 4's two arms read the result through `$( )`). So
// the last matched line and the way-through sentence rendered as ONE line, at
// the refusal this whole chain exists to make readable:
//
//	ranger-base-xxxxx: … the text is withheld (AGENTS.md "Landing the
//	plane")the way through: rewrite the commit message so the open …
//
// ONE TRAILING NEWLINE, WHATEVER IT IS HANDED, is the property, and the
// command substitution inside is how it is had: `$( )` strips every trailing
// newline off whatever it is given and `printf '%s\n'` puts exactly one back.
// That is what lets this be the SHARED template's line rather than one arm's
// fix — an arm that embeds its own newlines renders byte-identically through
// it, with no blank line added, which the pin holds both ways
// (TestQAEveryRefusalMatchedBlockEndsItsOwnLine).
//
// Never called with an empty block: every call site is inside
// `if [ -n "$<the var>" ]`.
const hookMatchedBlockFunc = `# The matched lines of a refusal print through posse_matched_block, which
# ends them with exactly one newline however they were built
# (ranger-base-hegka). The arms that build their block line by line embed
# one; the arms that read it out of a $(command substitution) cannot, since
# that strips every trailing newline — and a block with none ran its last
# line into the way-through sentence that follows it.
posse_matched_block() {
  printf '%s\n' "$(printf '%s' "$1")"
}
`

// hookVulnPrivateSkipFunc is `posse_vp_skipped`, ADR 0024 D2 check 4's one
// answer to "the scan could not look" (ranger-base-hegka, pre-existing in
// ranger-base-ihp7y's check 4).
//
// THE DEFECT IT CLOSES. The judge's call discarded stderr and never consulted
// the exit code, so an empty stdout from a FAILURE — no posse on PATH, a
// session gate refusing the verb, a bd store error, a panic, a timeout — was
// byte-identical to an empty stdout from a clean scan: exit 0, no output,
// nothing said. That is the shape "a check whose only signal is output passes
// by producing none", and the direction it fails is toward letting a
// disclosure land.
//
// WHAT IT DOES NOT CHANGE: check 4 still FAILS OPEN. A scan that could not
// run is not a finding and must not refuse a commit — the committer has no
// remedy for a missing binary or an unreachable store, which is ADR 0068's
// lockout lesson and the reason vulnprivate.go returns no hit for every one
// of those cases. What changes is that it is SAID, which is g1jqt's own
// principle (hookJudgeFunc: an unreadable answer is said and never dropped)
// and what posse_judged_by already does for the refusals it is paid on. This
// is that sentence for the arm that passes.
//
// HOW IT TELLS THE THREE APART, which is the whole mechanism and rests on
// `posse gates vuln-private-scan`'s exit code (cmd/posse/main.go): a HIT is
// nonzero with lines on stdout, a CLEAN scan is zero with nothing, and a
// failure to look is nonzero with nothing. Only the last is this function's
// case, so a clean scan stays silent and an exit code the shell now reads is
// a contract the pin holds (TestQACheckFourSaysWhenItCouldNotLook).
// bd being unreachable is deliberately NOT this case: the judge answers 0 and
// says no hit, because that fail-open is ADR 0068's and is decided in Go
// where it can be reasoned about, not inferred from a status here.
//
// Said ONCE per commit though check 4 renders two arms, because the two run
// in one shell and the second line would add nothing a reader does not have.
const hookVulnPrivateSkipFunc = `# ADR 0024 D2 check 4's scan can fail to RUN — no posse on PATH, a session
# gate refusing the verb, a store error, a panic. An empty stdout then means
# "could not look" and not "clean", and this is where the difference is said
# (ranger-base-hegka). It never refuses: a scan that could not run is not a
# finding (ADR 0068). Said once per commit, for both of check 4's arms.
posse_vp_skipped() {
  [ -z "${posse_vp_said:-}" ] || return 0
  posse_vp_said=1
  echo "posse gate: the vuln-private residual scan was SKIPPED, not passed — $1" >&2
  echo "  Nothing here read whether this commit names an OPEN vuln-private residual with" >&2
  echo "  more than its bead id (AGENTS.md \"Landing the plane\"). The commit is not refused;" >&2
  echo "  it was not judged either, and this arm fails in the direction that lets a" >&2
  echo "  disclosure land. Check the id by hand, or commit again with the scan working." >&2
}
`

// PrePushHook is the L3 wall for the one verb that is a hard risk line:
// a pre-push hook that refuses when RHQ_TOOLS_DENY (newline-separated,
// exported into every persona session by CreateSession) carries a rule
// matching git push — Bash(git push:*), Bash(git push --force:*),
// Bash(git:*), Bash(git). Catches /usr/bin/git push and subprocess pushes
// that keep the env — cooperative class at every tier (ADR 0025 §1): it
// cannot see through `env -i` (nothing in-process can), `--no-verify`
// skips it outright, and `-c core.hooksPath=` redirects past it with zero
// writes (measured, ranger-base-3csb). At cage: container the push's
// EFFECT can still die at an enforced layer (mount :ro / egress proxy)
// where the launch is configured for it (ADR 0025 §3) — the verb gate
// itself never gets stronger just because the process is caged.
const PrePushHook = `#!/bin/sh
` + prePushMarker + ` — installed by posse gates install-hooks; refuses git push in persona
# sessions whose PID denies it (RHQ_TOOLS_DENY). Foreign hooks are never
# overwritten; remove this file to uninstall. ADR 0002 §3 (rangerhq-8s4).
# Then, for EVERY caller the deny rules let through — the operator and the
# push delegate included — it hands git's ref list to posse's credential
# judge, which reads the commits this push carries (ranger-base-i4c9y).
# Cooperative class, like every L3 hook (ADR 0025 §1): --no-verify skips
# it and -c core.hooksPath= redirects past it.
` + hookStampFunc + `# Split the rules with a for-loop over IFS=newline, NOT with
# 'printf | while read': the right side of a pipeline is a subshell, so the
# refusal's 'exit 1' would exit only the subshell and reach git solely by
# being the script's last statement. One line appended after it printed the
# refusal and exited 0 — git pushed (rangerhq-kk6e). 'set -f' keeps the ':*'
# in a rule from globbing; every path out of here exits explicitly, so
# appended text is inert whatever the verdict.
set -f
IFS='
'
for rule in $RHQ_TOOLS_DENY; do
  body=${rule#Bash(}
  [ "$body" = "$rule" ] && continue
  body=${body%)}
  body=${body%:\*}
  case "$body" in
    git|"git push"|"git push "*)
      echo "refused by posse gate: git push (deny: $rule) — pre-push hook, session ${RHQ_PERSONA:-?}" >&2
      if [ -n "$RHQ_GATES_DIR" ]; then
        echo "$(posse_stamp) git push [pre-push hook] (deny: $rule) session ${RHQ_PERSONA:-?}" >> "$RHQ_GATES_DIR/refusals.log" 2>/dev/null
      fi
      exit 1
      ;;
  esac
done
# The credential judge reads stdin (the ref list) through the command
# substitution. A hit, or a range it could not read, is nonzero WITH stdout;
# clean is zero; nonzero with nothing is "could not look", said and passed
# (ADR 0068), exactly as check 4's judge is read in the commit guard.
if command -v posse >/dev/null 2>&1; then
  posse_cs_out=$(posse gates push-scan "$1")
  posse_cs_rc=$?
  if [ -n "$posse_cs_out" ] && [ "$posse_cs_rc" -ne 0 ]; then
    printf '%s\n' "$posse_cs_out" >&2
    if [ -n "$RHQ_GATES_DIR" ]; then
      echo "$(posse_stamp) git push [pre-push hook] (credential shape in the pushed range) session ${RHQ_PERSONA:-?}" >> "$RHQ_GATES_DIR/refusals.log" 2>/dev/null
    fi
    exit 1
  fi
  if [ "$posse_cs_rc" -ne 0 ]; then
    echo "posse gate: the push credential scan was SKIPPED, not passed — posse gates push-scan exited $posse_cs_rc and printed nothing." >&2
  fi
else
  echo "posse gate: the push credential scan was SKIPPED, not passed — no posse on PATH. Nothing read whether this push carries a credential shape." >&2
fi
exit 0
`

// hooksDir is WHERE GIT DISPATCHES THIS REPO'S HOOKS, which is not always
// `<git-common-dir>/hooks`: `core.hooksPath` overrides that outright, at any
// config level, and the slot under the git dir then stays inert. Deriving the
// path ourselves made every L3 claim a statement about a file rather than
// about git's behavior — install wrote where git would not read
// (rangerhq-b38m), and the probe exec'd a hook git would never run and
// reported `behavior probed` over a wall that was not there
// (ranger-base-flz7). Executing a script is only evidence if git is the one
// who would execute it.
//
// So ask git instead of reconstructing its answer. `--git-path hooks` is the
// same lookup git's own `find_hook()` performs, and it settles three things at
// once — all MEASURED on this host's git 2.39.3 rather than reasoned from the
// docs:
//
//   - core.hooksPath wins when set, absolute or relative;
//   - with it unset, a linked worktree still resolves to the COMMON hooks dir
//     (`<main>/.git/hooks`, never the per-worktree `worktrees/<n>/hooks`), so
//     a worktree keeps getting the hooks of the repo it belongs to rather than
//     none — the property the old spelling was chosen for, preserved for free;
//   - a relative value comes back rewritten relative to the CWD (`../myhooks`
//     from a subdirectory), so joining it onto `dir` is right at any depth.
//     git resolves relative hooksPath against the worktree top-level, and this
//     is what saves us from having to know that.
func hooksDir(dir string) (string, error) { return gitPath(dir, "hooks") }

// gitPath is that doctrine with the name as a parameter, because ADR 0038
// asks the same question about a second file: `--git-path config` is the
// lookup git's own `git_path()` performs, and it knows things a join does
// not. MEASURED on this host (git 2.50.1, darwin 25.4.0) from a linked
// worktree: `config` comes back as the COMMON dir's — `<main>/.git/config`,
// never the per-worktree `worktrees/<n>/config` — which is the file every
// git in that repo actually reads, while `config.worktree`, `gitdir` and
// `commondir` come back per-worktree. Deriving either would have been a
// coin flip dressed as a path.
//
// A relative answer joins against `dir` exactly as it did for hooks: git
// rewrites a relative value against the CWD it was asked from, so the join
// is right at any depth.
func gitPath(dir, name string) (string, error) {
	p, err := gitPathRaw(dir, name)
	if err != nil {
		return "", err
	}
	if !filepath.IsAbs(p) {
		p = filepath.Join(dir, p)
	}
	return p, nil
}

// gitPathRaw is gitPath before the join: git's answer exactly as git spelled
// it. Only one question needs it — ADR 0052 D1 asks whether the dispatch path
// is ABSOLUTE, and after the join every answer is (a relative `core.hooksPath`
// comes back joined onto dir and is indistinguishable from a value the
// operator wrote out in full). Everything else wants the joined form and
// should keep calling gitPath.
func gitPathRaw(dir, name string) (string, error) {
	out, err := protocolCmd(exec.Command("git", "-C", dir, "rev-parse", "--git-path", name)).Output()
	if err != nil {
		return "", Die("%s is not a git repository", dir)
	}
	p := strings.TrimSpace(string(out))
	if p == "" {
		return "", Die("%s is not a git repository", dir)
	}
	return p, nil
}

// ─── a MANAGED hooks path (ADR 0052 D1) ──────────────────────────────────────
//
// A managed box points every git on it at one absolute, root-owned hooks
// directory outside every repo — a secret-scanner integration owning
// `core.hooksPath`. posse's answer there is to write NOTHING: `install-hooks`
// used to reach os.WriteFile and hand the operator
// `open <dir>/pre-push: permission denied`, because installHook swallows the
// read error on a missing slot and falls straight through to the create
// (ranger-base-yt6m0, the operator's cold install). The employer's control is
// not fought, bypassed, or chained behind silently; the L3 wall is realized
// instead by the per-session hooks dir the session env aims git at (ADR 0052
// D2), and every caller that would write says so with managedHooks.line().

// managedHooks is managedHooksDir's verdict about one repo's dispatch path,
// carrying what the report line has to name: the directory, and the owner and
// mode that say whose it is.
type managedHooks struct {
	// Dir is git's dispatch path, joined as gitPath would join it — the
	// same string hooksDir(dir) returns, so a caller that has this verdict
	// does not have to ask git twice.
	Dir     string
	Managed bool
	Owner   string // the directory's owner uid, "?" when the stat cannot say
	Mode    string // its permission bits, e.g. 0555
}

// line is the one thing posse prints about a managed path, identical from
// install-hooks, the launcher and the hook-wall sweep. One line, on purpose:
// Degraded and Skip values flow into flat-file session meta, where an embedded
// newline truncates on read-back (ranger-base-ujdg).
func (m managedHooks) line() string {
	return fmt.Sprintf("L3: managed hooks path %s (owner %s, mode %s) — posse's wall is not installed there; realized by session redirect (ADR 0052)",
		AbbrevHome(m.Dir), m.Owner, m.Mode)
}

// managedHooksError is the verdict installHook returns INSTEAD of attempting
// the create, so a caller reading the error gets the classification rather
// than errno's account of it.
type managedHooksError struct{ m managedHooks }

func (e managedHooksError) Error() string { return e.m.line() }

// ManagedHooksPath is managedHooksDir for the CLI: the report line and
// whether the repo at dir is managed. A directory git cannot answer for is
// not managed — the caller's ordinary path reports that better than this can.
func ManagedHooksPath(dir string) (string, bool) {
	m, err := managedHooksDir(dir)
	if err != nil || !m.Managed {
		return "", false
	}
	return m.line(), true
}

// managedHooksDir classifies the repo at dir's hook dispatch path BEFORE
// anything writes to it. MANAGED iff all three hold (ADR 0052 D1):
//
//   - git's `--git-path hooks` answer is ABSOLUTE. A relative
//     `core.hooksPath` is a path inside the operator's own tree, resolved by
//     git against the worktree top-level — nobody else's directory, whatever
//     its mode. Asked of gitPathRaw, because the join makes every answer
//     absolute.
//   - it is NOT under the repo's common git dir, and not inside the worktree.
//     `.git/hooks` with its write bit off is a repo the operator locked, not
//     an employer's wall, and posse's refusal there should stay the one it
//     has always given.
//   - this uid cannot create a file in it — measured, by ONE create probe of
//     a dot-file that is removed on success. Never by opening a slot: a slot
//     may be a FIFO whose open never returns (ranger-base-92n5p), and a hook
//     posse is refusing to touch is the last file to go poking at.
//
// Any subset keeps today's behaviour: the chain prescription and a degraded
// launch. The probe's error is read narrowly — permission and a read-only
// filesystem are "cannot create"; ENOENT, ENOSPC and the rest are not, so a
// full disk does not silently reclassify every foreign hooks path on the box
// as somebody's managed one.
//
// What the probe measures is "THIS process cannot create a file here", which
// is the fact every caller acts on and is not always a mode bit: the same
// answer comes back for a path a seatbelt profile denies (ADR 0025 §2). That
// is the honest verdict for the write, and the line names the owner and mode
// so a reader can see which it was.
func managedHooksDir(dir string) (managedHooks, error) {
	raw, err := gitPathRaw(dir, "hooks")
	if err != nil {
		return managedHooks{}, err
	}
	if !filepath.IsAbs(raw) {
		return managedHooks{Dir: filepath.Join(dir, raw)}, nil
	}
	m := managedHooks{Dir: raw}
	for _, flag := range []string{"--git-common-dir", "--show-toplevel"} {
		// A bare repo has no top level and answers with an error; that is
		// one leg not applying, not a failure to classify.
		p, err := git(dir, "rev-parse", flag)
		if err != nil || p == "" {
			continue
		}
		if !filepath.IsAbs(p) {
			p = filepath.Join(dir, p)
		}
		if underDir(p, m.Dir) {
			return m, nil
		}
	}
	st, err := os.Stat(m.Dir)
	if err != nil || !st.IsDir() {
		// Nothing there to be managed by anyone. A hooks path that does not
		// exist is today's MkdirAll's business, and it reports its own
		// failure in its own words.
		return m, nil
	}
	m.Owner, m.Mode = ownerAndMode(st)
	f, err := os.CreateTemp(m.Dir, ".posse-write-probe-*")
	if err == nil {
		name := f.Name()
		f.Close()
		os.Remove(name)
		return m, nil
	}
	m.Managed = cannotCreate(err)
	return m, nil
}

// ownerAndMode is the pair the report line names, formatted once so every
// caller says it the same way.
func ownerAndMode(fi os.FileInfo) (owner, mode string) {
	mode = fmt.Sprintf("%04o", fi.Mode().Perm())
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		return strconv.FormatUint(uint64(st.Uid), 10), mode
	}
	return "?", mode
}

// cannotCreate reads the create probe's error as an answer about PERMISSION
// rather than about the moment. EROFS is spelled out because it is not
// os.ErrPermission and is the same fact — a mount posse may not write.
func cannotCreate(err error) bool {
	return errors.Is(err, os.ErrPermission) || errors.Is(err, syscall.EROFS)
}

// chainHookDispatcher is the dispatcher chainDispatcher tells the operator
// to install when another tool already owns a hook slot. Keeping the runnable
// body in one place also lets installHook recognize that exact arrangement:
// the dispatcher and the other tool's hook stay foreign, while the
// marker-owned posse hook behind them can still be refreshed on every launch.
// `theirs-<slot>` is the generic name the printed prescription reaches for
// first (chainNeighbourName picks another when that one is taken), and the
// operator renames the file after the tool that owns it, so recognition goes
// through chainHookDispatcherWith.
func chainHookDispatcher(slot string) string {
	return chainHookDispatcherWith(slot, "theirs-"+slot)
}

// chainHookDispatcherWith renders that dispatcher handing off to a named
// sibling hook. The name is a parameter because the prescription is a shape,
// not one filename: INSTALL.md §9 walks the arrangement with bd's hooks moved
// to `bd-<slot>`, and an operator who followed those words to the letter has
// the prescribed chain (ranger-base-r5ba).
func chainHookDispatcherWith(slot, neighbor string) string {
	return chainRender(slot, neighbor, true)
}

// legacyChainHookDispatcherWith is the same dispatcher as it was rendered
// before rangerhq-xo65 — no guard, an unconditional exec. It is still a
// dispatcher that runs our gate as its own process and honors its exit
// status, so a repo carrying one is still L3-certified and its posse-<slot>
// is still ours to refresh; it is only the NEIGHBOUR handoff that is unsafe.
// Recognizing it is what lets installHook upgrade it in place instead of
// abandoning every repo chained before the fix. For pre-push that render
// also predates ranger-base-e284p, so it is the `</dev/null` form.
func legacyChainHookDispatcherWith(slot, neighbor string) string {
	return legacyDevNullChainWith(slot, neighbor, false)
}

// chainRender renders the dispatcher body. guard adds the line that makes a
// missing neighbour a DEGRADE instead of a dead repo: `exec` on a file that
// is not there exits 126/127, and a prepare-commit-msg that exits non-zero
// blocks EVERY commit in the repo — including the ones the gate itself
// passes: the path-limited form it names as the way through, a merge, a
// rebase continue, and every commit in a linked worktree, where the gate
// stands down outright. The gate refuses one form and leaves a way out; an
// exec failure refuses all of them and leaves none (it keys on nothing —
// not on RHQ_PERSONA, which the gate itself stopped keying on in
// rangerhq-lt2w). That state is reachable without doing anything wrong: the mv
// that creates bd-<slot> fails silently in a pasted block if `bd hooks
// install` never took that slot (older bd planted no prepare-commit-msg at
// all; `--beads`/`--shared` write elsewhere entirely). With the guard, the
// slot degrades to "gate only" — which is the whole of what posse promises
// there anyway (rangerhq-xo65).
func chainRender(slot, neighbor string, guard bool) string {
	return chainRenderPath(slot, "$d/"+neighbor, guard)
}

// chainRenderPath is chainRender with the neighbour spelled OUT — the whole
// word the body puts inside the double quotes, `$d/theirs-pre-push` for a
// sibling and an absolute path for the redirect dispatcher ADR 0052 D2
// renders, whose neighbour is the managed hooks dir's own slot and is not a
// sibling of anything. Byte-identical to what this function always rendered
// when the caller passes `$d/`+name, which is what chainRender is.
func chainRenderPath(slot, neighbor string, guard bool) string {
	return renderChain(slot, neighbor, guard, false)
}

// legacyDevNullChainWith is the pre-push dispatcher as it was rendered before
// ranger-base-e284p: ours run with `</dev/null`. That was right while
// posse-pre-push read nothing, and wrong from ranger-base-i4c9y on, when its
// credential scan began reading the ref list — behind this render the scan
// saw no stdin and said SKIPPED on every push. Recognised, guarded or not,
// so installHook upgrades a chain an older posse wrote instead of refusing
// it as foreign. For every other slot it is the current render.
func legacyDevNullChainWith(slot, neighbor string, guard bool) string {
	return renderChain(slot, "$d/"+neighbor, guard, true)
}

// renderChain is the one body every dispatcher render comes from. pre-push
// is the slot git feeds a ref list on stdin, and BOTH hooks read it: ours
// (the credential scan, ranger-base-i4c9y) and the neighbour we exec into.
// One stdin cannot be read twice, so the dispatcher captures it once to a
// temp file, opens it on two read fds — each with its own offset — unlinks
// it, and hands fd 8 to ours and fd 9 to the neighbour (ranger-base-e284p).
// The neighbour's handoff is an `exec <&9` line of its own, so the trailing
// `exec "<neighbour>" "$@"` line chainDispatcherNeighbour keys on is the same
// in every render. A capture that fails refuses the push with its reason:
// running ours on an empty stdin is exactly the silent skip this replaces.
// devNull renders the pre-e284p body instead, for recognition only.
func renderChain(slot, neighbor string, guard, devNull bool) string {
	guarded := ""
	if guard {
		guarded = fmt.Sprintf("[ -x \"%s\" ] || exit 0\n", neighbor)
	}
	if slot == "pre-push" && !devNull {
		return fmt.Sprintf(`#!/bin/sh
d=$(dirname "$0")
t=$(mktemp) || { echo "posse pre-push dispatcher: mktemp failed; refusing rather than judge an empty ref list" >&2; exit 1; }
cat >"$t" || { rm -f "$t"; echo "posse pre-push dispatcher: could not capture the ref list; refusing" >&2; exit 1; }
exec 8<"$t" 9<"$t"
rm -f "$t"
"$d/posse-%[1]s" "$@" <&8 8<&- 9<&- || exit $?
exec <&9 8<&- 9<&-
%[3]sexec "%[2]s" "$@"
`, slot, neighbor, guarded)
	}
	stdin := ""
	if slot == "pre-push" {
		stdin = " </dev/null"
	}
	return fmt.Sprintf(`#!/bin/sh
d=$(dirname "$0")
"$d/posse-%[1]s" "$@"%[2]s || exit $?
%[4]sexec "%[3]s" "$@"
`, slot, stdin, neighbor, guarded)
}

// isLegacyChainRender reports whether body is one of the older dispatcher
// renders installHook upgrades in place: pre-rangerhq-xo65 (no guard) and,
// for pre-push, pre-ranger-base-e284p (`</dev/null`, guarded or not).
func isLegacyChainRender(body, slot, neighbor string) bool {
	if body == legacyChainHookDispatcherWith(slot, neighbor) {
		return true
	}
	return slot == "pre-push" && body == legacyDevNullChainWith(slot, neighbor, true)
}

// isChainHookDispatcher reports whether body is the prescribed dispatcher for
// slot, whatever the neighboring hook is called. Everything but that one
// filename must match byte for byte — the point of the check is that the file
// demonstrably runs `posse-<slot>` first and honors its exit status, which is
// what makes refreshing that sibling honest rather than a claim about a hook
// nothing calls. The name itself must be a plain sibling filename: no path
// separator, no whitespace, nothing the shell would read as anything but a
// file in the same hooks dir. Two renders are accepted: the current one and
// the pre-rangerhq-xo65 one without the neighbour guard — both dispatch our
// gate and honor its status, which is the whole of what this decides.
func isChainHookDispatcher(body, slot string) bool {
	_, ok := chainDispatcherNeighbour(body, slot)
	return ok
}

// chainDispatcherNeighbour returns the neighbouring hook a dispatcher body
// hands off to, and whether body is a dispatcher at all. The name now appears
// twice (guard and exec), so it is read off the trailing exec line and the
// whole body is then compared against the render for that name — byte for
// byte, guarded form or the pre-rangerhq-xo65 unguarded one. Equality is the
// check; the extraction only says which render to compare against.
func chainDispatcherNeighbour(body, slot string) (string, bool) {
	const pre, post = "\nexec \"$d/", "\" \"$@\"\n"
	i := strings.LastIndex(body, pre)
	if i < 0 || !strings.HasSuffix(body, post) || len(body) < i+len(pre)+len(post) {
		return "", false
	}
	name := body[i+len(pre) : len(body)-len(post)]
	if name == "" || strings.ContainsAny(name, "/\\\"'`$ \t\n") || name == "." || name == ".." {
		return "", false
	}
	if body != chainHookDispatcherWith(slot, name) && !isLegacyChainRender(body, slot, name) {
		return "", false
	}
	return name, true
}

// chainDispatcher renders the only chaining form that holds when the slot
// is already taken by a foreign hook: each hook in its own file, ours run
// as its OWN PROCESS with its exit status checked. Never "append ours to
// theirs" — our refusal exits, so nothing after it would run anyway, and
// the appended form used to discard the refusal outright while still
// printing it (rangerhq-kk6e). Same words as INSTALL.md §9, which walks
// both slots at once; this names the one slot that refused.
func chainDispatcher(dir, hooks, slot string) string {
	probe := `t=$(mktemp); RHQ_PERSONA=probe ./` + slot + ` "$t"; echo $?; rm -f "$t"`
	if slot == "pre-push" {
		probe = `RHQ_PERSONA=probe RHQ_TOOLS_DENY='Bash(git push:*)' \
  sh -c 'printf "refs/heads/main a refs/heads/main b\n" | ./` + slot + ` origin x'; echo $?`
	}
	// Step 1 of the block below is a `cd`, so every path printed after it has
	// to still mean the same thing from the hooks directory. The repo
	// argument echoed AS TYPED does not: a relative one resolves against the
	// operator's old cwd, so after the cd install-hooks refuses ("<repo> is
	// not a git repository"), the gate is never written, and the mv and the
	// heredoc below still build a dispatcher around a file that is not there
	// — a slot that looks chained and exits 127 on every push
	// (ranger-base-87c9). Print it resolved, the way the cd line prints the
	// hooks dir git resolved. Abs only fails if the cwd is gone, and then the
	// argument as typed is the best that is left.
	repo := dir
	if abs, err := filepath.Abs(repo); err == nil {
		repo = abs
	}
	neighbour := chainNeighbourName(hooks, slot)
	collision := ""
	if neighbour != "theirs-"+slot {
		collision = fmt.Sprintf(`
theirs-%[1]s is already taken. A bare mv onto an existing file destroys it
without a word, and here that file is a hook — so the slot moves aside to
%[2]s instead. Nothing below touches theirs-%[1]s; read it
once the chain has run and delete it yourself if it is dead.
`, slot, neighbour)
	}
	// Flush-left and cd'd into the hooks dir on purpose: this is meant to
	// be pasted, and an indented heredoc body would write a shebang with
	// leading spaces and never reach its terminator.
	return fmt.Sprintf(`Chain it — each hook in its own file, ours dispatched first and its exit
status checked (INSTALL.md §9). Appending to ours is not a chain: our
refusal is an exit, so nothing pasted after it runs.
%[6]s
cd %[1]s
mv %[2]s %[7]s
posse gates install-hooks %[3]s
mv %[2]s posse-%[2]s
cat > %[2]s <<'EOF'
%[4]sEOF
chmod +x %[2]s

Then verify by running the slot, not by reading it — from that same dir:

%[5]s

It must print "refused by posse gate" and exit 1. A slot that prints the
refusal and exits 0 is not installed.`, AbbrevHome(hooks), slot, AbbrevHome(repo), chainHookDispatcherWith(slot, neighbour), probe, collision, neighbour)
}

// chainNeighbourName is the name chainDispatcher's first step moves the
// occupied slot to. `theirs-<slot>` is what INSTALL.md §9 calls it, but the
// step is a bare `mv`, and a bare `mv` onto an existing file destroys it
// silently. That name is taken in exactly the arrangement where an operator
// following posse's own instructions ends up re-reading this prescription: a
// slot already holding posse's dispatcher, with theirs-<slot> beside it. The
// paste used to overwrite the third party's hook with the dispatcher, which
// then `exec`s into itself forever — invisibly, because the loop sits past
// the gate's refusal and only a PERMITTED push ever reaches it
// (ranger-base-q32o). So the name is chosen against the directory rather than
// assumed: a free name destroys nothing, and the dispatcher takes any plain
// sibling filename (chainDispatcherNeighbour), so the chain it builds is
// recognized and refreshed like any other.
func chainNeighbourName(hooks, slot string) string {
	name := "theirs-" + slot
	for i := 2; i < 100; i++ {
		if _, err := os.Lstat(filepath.Join(hooks, name)); os.IsNotExist(err) {
			break
		}
		name = fmt.Sprintf("theirs-%s-%d", slot, i)
	}
	return name
}

// bdShimMarker identifies bd's own hook shim: `bd hooks install` plants a
// known, fixed, two-line `exec bd hooks run <slot> "$@"` body wearing this
// header in pre-push, prepare-commit-msg, pre-commit, post-merge and
// post-checkout (verified against the bd 0.49.1 binary). It is a foreign
// hook, but not a foreign hook of UNKNOWN shape — install-hooks --chain may
// take it over rather than refuse it (rangerhq-f2p5, rangerhq-mgdk).
const bdShimMarker = "# bd-shim v1"

func isBdShim(body string) bool {
	return strings.Contains(body, bdShimMarker)
}

// installHook writes one of our hooks into the repo at dir and returns its
// path. Refuses to overwrite a hook that is not ours; replaces ours in
// place (ADR 0002 §3: foreign hooks are never overwritten). chain, when
// true, additionally lets bd's own shim through: rather than refuse, it is
// moved aside and chained (see chainBdShim). A genuinely unknown hook is
// still refused whether or not chain is set.
func installHook(dir, slot, marker, script string, chain bool) (string, error) {
	// ADR 0052 D1: classify before touching. On a managed hooks path every
	// line below this is a write posse must not attempt — MkdirAll included —
	// and the typed verdict is what the caller reports instead of the create's
	// `permission denied`. m.Dir is git's dispatch path, so this replaces the
	// hooksDir call rather than adding a question.
	m, err := managedHooksDir(dir)
	if err != nil {
		return "", err
	}
	if m.Managed {
		return "", managedHooksError{m}
	}
	hooks := m.Dir
	if err := os.MkdirAll(hooks, 0o755); err != nil {
		return "", err
	}
	p := filepath.Join(hooks, slot)
	if err := refuseNonRegularHook(p); err != nil {
		return "", err
	}
	if b, err := os.ReadFile(p); err == nil && !ownsHook(string(b), marker) {
		// A chain made from our printed prescription is deliberately foreign
		// at the slot: overwriting it would discard the other tool's hook. Its
		// posse-* member is ours, though, and must not become a frozen copy of
		// an older gate just because it lives behind the dispatcher. So behind
		// the exact dispatcher we prescribe, a marker-owned member is
		// refreshed and a MISSING one is restored; only a member that is there
		// and foreign stops us, and it stops us with its own words.
		chained := filepath.Join(hooks, "posse-"+slot)
		// Both branches below read that member, and one of them writes it.
		// Same rule as the slot itself: a special file there is foreign and
		// opening it can never return (ranger-base-92n5p).
		if err := refuseNonRegularHook(chained); err != nil {
			return "", err
		}
		if neighbour, isChain := chainDispatcherNeighbour(string(b), slot); isChain {
			owned, readErr := os.ReadFile(chained)
			switch {
			case readErr == nil && ownsHook(string(owned), marker):
				// The ordinary refresh.
			case os.IsNotExist(readErr):
				// RESTORE. The slot is our own dispatcher byte for byte, so
				// the file it runs first is ours to write and there is
				// nothing there to overwrite. This state is reached by
				// posse's own instructions: in a chained repo the marker line
				// saying "remove this file to uninstall" lives in
				// posse-<slot>, not in the slot, and removing it leaves every
				// push exiting 127. Re-running install-hooks is the operator's
				// natural repair, and it used to refuse and print the chain
				// prescription instead — whose first step, a bare `mv <slot>
				// theirs-<slot>`, destroyed the third party's hook and left a
				// dispatcher exec'ing into itself forever (ranger-base-q32o).
				// Re-chaining was never the repair here; restoring the gate is.
			case readErr != nil:
				return "", readErr
			default:
				return "", Die("%s is posse's chain dispatcher, but %s is not a posse hook — not overwriting.\nThe dispatcher runs that file first: restore posse's %s gate there, or delete the dispatcher and re-run install-hooks to build the chain afresh.", AbbrevHome(p), AbbrevHome(chained), slot)
			}
			if err := WriteExecutable(chained, []byte(script), 0o755); err != nil {
				return "", err
			}
			// Upgrade a chain written before rangerhq-xo65 while we are
			// here. Its unconditional `exec` kills every commit in the
			// repo the moment its neighbour is missing, and a repo
			// chained by an earlier posse would otherwise carry that
			// forever. Safe because the body matched our own render byte
			// for byte: we know exactly what it is, and we write back the
			// same shape, same neighbour, plus the guard.
			if isLegacyChainRender(string(b), slot, neighbour) {
				if err := WriteExecutable(p, []byte(chainHookDispatcherWith(slot, neighbour)), 0o755); err != nil {
					return "", err
				}
			}
			return chained, nil
		}
		// Everything below this point puts our gate at posse-<slot>: the
		// prescription's third step is a bare `mv <slot> posse-<slot>` and
		// chainBdShim writes that path outright. Neither name is free to
		// change the way theirs-<slot> is (ranger-base-q32o) — installHook's
		// own recognizer above reads exactly `posse-<slot>`, so a chain built
		// around any other name would not be recognized or refreshed. When
		// that file is there and is NOT ours, then, there is no arrangement
		// left that keeps it: `mv` destroys it without a word and so does the
		// WriteFile. Refuse, name it, and print no paste block — the same
		// answer the dispatcher-over-a-foreign-member case above already
		// gives (ranger-base-hd56). No posse instruction creates a foreign
		// posse-<slot>, so this is the operator's own file and moving it is
		// the operator's call.
		if owned, readErr := os.ReadFile(chained); readErr == nil && !ownsHook(string(owned), marker) {
			return "", Die("%s exists and is not a posse hook, and neither is %s — not overwriting.\nChaining this slot puts posse's %s gate at %s: move that file aside yourself, then re-run install-hooks for the chain prescription.", AbbrevHome(p), AbbrevHome(chained), slot, AbbrevHome(chained))
		}
		if isBdShim(string(b)) {
			if chain {
				return chainBdShim(hooks, slot, script)
			}
			// The one foreign hook posse recognizes gets the refusal that
			// names it, and names the flag that ends it in one command
			// (ranger-base-2msgj). The generic prescription follows
			// unchanged — it is what the operator pastes if they would
			// rather see every step — so a block pulled out of this refusal
			// is the same block it always was.
			moved := ""
			if g := displacedPosseHook(hooks, slot, marker); g != "" {
				// Where the gate is, and whether that file is the chain's
				// own member. `posse-<slot>` is read by the dispatcher
				// `--chain` writes, so telling the operator to delete it
				// would uninstall the wall they just rebuilt — the deletion
				// advice belongs only to the file bd renamed
				// (ranger-base-00a5l).
				if filepath.Base(g) == "posse-"+slot {
					moved = fmt.Sprintf("\nposse's own %s gate is still at %s, where posse's own chain put it; --chain refreshes that file and writes the dispatcher back over bd's shim, so leave it where it is.", slot, AbbrevHome(g))
				} else {
					moved = fmt.Sprintf("\nposse's own %s gate is at %s, where bd moved it; the chain does not read that file, so delete it once the slot is chained.", slot, AbbrevHome(g))
				}
			}
			return "", Die("%s exists and is not a posse hook — it is bd's own shim (%s) — not overwriting.\nRe-run with --chain and posse builds the chain itself, no paste: bd's shim moves to bd-%s, the gate goes to posse-%s, and the slot gets the dispatcher below.%s\n\n%s",
				AbbrevHome(p), bdShimMarker, slot, slot, moved, chainDispatcher(dir, hooks, slot))
		}
		return "", Die("%s exists and is not a posse hook — not overwriting.\n%s", AbbrevHome(p), chainDispatcher(dir, hooks, slot))
	}
	if err := WriteExecutable(p, []byte(script), 0o755); err != nil {
		return "", err
	}
	return p, nil
}

// chainBdShim performs, in-process, the arrangement install-hooks otherwise
// only prints as a prescription to paste by hand (INSTALL.md §9): bd's shim
// is moved aside to bd-<slot>, ours is written to posse-<slot>, and the
// process-and-status dispatcher (never appended-to — rangerhq-kk6e) is
// written into the real slot, exec'ing into bd's shim last so it still gets
// the argv and stdin git handed the slot.
func chainBdShim(hooks, slot, script string) (string, error) {
	p := filepath.Join(hooks, slot)
	neighbor := "bd-" + slot
	bdPath := filepath.Join(hooks, neighbor)
	// Same rule as every other read in this file: a special file there is
	// not bd's shim and opening a FIFO with no writer never returns
	// (ranger-base-92n5p). This also keeps the ReadFile below from being the
	// call that hangs install-hooks.
	if err := refuseNonRegularHook(bdPath); err != nil {
		return "", err
	}
	switch b, err := os.ReadFile(bdPath); {
	case err == nil && isBdShim(string(b)):
		// bd's shim is already parked here, which is the state posse's own
		// prescription leaves behind and which a SECOND bd install walks
		// straight back into: `bd init` and `bd import` run bd's hook
		// install themselves (INSTALL.md §9), it takes the slot with
		// another copy of this same shim, and the file we are about to move
		// aside is the copy posse parked on the previous round.
		//
		// Refusing here refused the ONE command both the l3Displaced row
		// and the install-hooks refusal prescribe, so following posse's own
		// instructions left both walls down (ranger-base-00a5l, escaped
		// from ranger-base-2msgj). Overwriting one copy of bd's shim with
		// another loses nothing an operator could want: bd re-plants it on
		// every install, and nothing on the dispatch path reads this file
		// until the dispatcher we are about to write execs it.
	case err == nil:
		// Taken by something that is NOT bd's shim — a chain of some other
		// tool, or the operator's own file. Guessing which is wrong often
		// enough that refusing is the honest answer; the manual
		// prescription (INSTALL.md §9) still applies.
		return "", Die("%s already exists and is not bd's shim (%s) — not overwriting; chain by hand (INSTALL.md §9)", AbbrevHome(bdPath), bdShimMarker)
	case !os.IsNotExist(err):
		return "", err
	}
	if err := os.Rename(p, bdPath); err != nil {
		return "", err
	}
	chained := filepath.Join(hooks, "posse-"+slot)
	if err := WriteExecutable(chained, []byte(script), 0o755); err != nil {
		return "", err
	}
	if err := WriteExecutable(p, []byte(chainHookDispatcherWith(slot, neighbor)), 0o755); err != nil {
		return "", err
	}
	return chained, nil
}

// hookInstalled reports whether the repo at dir carries our hook in slot —
// either directly, or, since install-hooks --chain (and the manual
// prescription it mirrors) never puts our marker in the slot itself, behind
// a recognized chain dispatcher whose posse-<slot> member is ours.
func hookInstalled(dir, slot, marker string) bool {
	hooks, err := hooksDir(dir)
	if err != nil {
		return false
	}
	// Nothing but a regular file can be our hook, and asking by reading is
	// not free: open(2) on a FIFO with no writer never returns, so this
	// question used to hang the launcher rather than answer it
	// (ranger-base-92n5p). A special file at either path is "not installed",
	// which is the same answer an absent one gets.
	top := filepath.Join(hooks, slot)
	if !isRegularFile(top) {
		return false
	}
	b, err := os.ReadFile(top)
	if err != nil {
		return false
	}
	body := string(b)
	if ownsHook(body, marker) {
		return true
	}
	if isChainHookDispatcher(body, slot) {
		chained := filepath.Join(hooks, "posse-"+slot)
		if !isRegularFile(chained) {
			return false
		}
		owned, err := os.ReadFile(chained)
		return err == nil && ownsHook(string(owned), marker)
	}
	return false
}

// InstallPrePushHook writes the hook into the repo at dir (its common git
// dir, so worktrees share it). Returns the hook path. Refuses to overwrite
// a hook that is not ours; replaces ours in place.
func InstallPrePushHook(dir string) (string, error) {
	return installHook(dir, "pre-push", prePushMarker, PrePushHook, false)
}

// InstallPrePushHookChained is InstallPrePushHook, but a slot occupied by
// bd's own shim is chained rather than refused (rangerhq-mgdk).
func InstallPrePushHookChained(dir string) (string, error) {
	return installHook(dir, "pre-push", prePushMarker, PrePushHook, true)
}

// PrePushHookInstalled reports whether the repo at dir has a hook carrying
// our ownership marker. It is an install/replacement fact, not enforcement
// evidence: a foreign dispatcher can enforce the gate without the marker,
// and a marker-bearing file can be rewritten to exit 0.
func PrePushHookInstalled(dir string) bool {
	return hookInstalled(dir, "pre-push", prePushMarker)
}

// deniesGitPush reports whether the PID's deny list carries a rule the
// pre-push hook would act on.
//
// It keys on ParseShimRules, so it reads only the two rule shapes that
// parser returns and is blind to the other push-granting spellings
// grantsGitPush below now covers (bare `Bash`, `Bash(*)`, `Bash(git *
// push)`, `Bash(git -C <repo> push)`). Deliberately left narrow: a deny
// rule this misses is a hook we do not install and a wall we therefore do
// not claim — blindness here fails SAFE, where the same blindness in the
// allow: alarm failed open, which is the whole asymmetry ranger-base-b2os
// was filed on. Widening it would change which repos get a pre-push hook
// and what parity claims realized; that is a separate change with a
// separate blast radius.
func deniesGitPush(deny []string) bool {
	for cmd, rules := range ParseShimRules(deny) {
		if cmd != "git" {
			continue
		}
		for _, r := range rules {
			if len(r.Words) == 0 || r.Words[0] == "push" {
				return true
			}
		}
	}
	return false
}

// grantsGitPush returns the PID's allow: rule (verbatim) that grants git
// push, or "" if none — ADR 0033 §2's coordinator's defining permission,
// and the whole trigger of §5's drift alarm.
//
// It used to key on ParseShimRules, the L1 shim's parser. That parser
// answers a narrower question than this one: it returns only rules of the
// shape Bash(<plain command name> …), because a rule it cannot render into
// a shim is not its business. Four spellings that DO grant push therefore
// came back "" and raised no warning (**MEASURED** on posse 0.3.0+53c8cb6,
// ranger-base-b2os): bare `Bash` — the broadest grant a PID can carry —
// `Bash(*)`, `Bash(git * push)`, the shape L0Spellings itself GENERATED
// until rangerhq-vr6j and a shape a PID can still be hand-written in, and
// `Bash(git -C /repo push)`. A hand-edit granting a persona
// bare `Bash` landed in exactly the state §5 exists to make visible, and
// the alarm stayed quiet.
//
// So the question is asked directly instead: can this rule permit a `git
// push` invocation, by any of the three forms claude matches a Bash rule
// (exact, `:*` prefix, `*` wildcard — see L0Spellings)? The alarm is
// advisory, so it over-approximates on purpose: an unrecognized grant is
// silence, and silence is the defect being fixed. ranger-base-06avg took
// that one step further out, to the rule's COMMAND slot — `Bash(env git
// push)`, `Bash(/usr/bin/git push)`, `Bash(cd /x && git push)`, three more
// measured grants that were silent; grantsGitPushRule says how.
func grantsGitPush(allow []string) string {
	for _, rule := range allow {
		if grantsGitPushRule(rule) {
			return rule
		}
	}
	return ""
}

// grantsGitPushRule is grantsGitPush for one rule.
//
// It used to read `git` out of words[0] alone and give up if the first
// token was not that bare name, so a rule that spells the command some
// other way came back false — silence, the failure mode this alarm was
// widened to remove (ranger-base-06avg). Three such spellings were
// **MEASURED** silent on a binary built from d309e2b, and the first two
// are not hypothetical: `docs/notes.d/notes-personas.md` records both live
// on claude 2.1.234 — `env git push --dry-run origin HEAD` WAS refused by
// a deny rule spelled `git push` (claude's matcher is not anchored at
// argv[0]), and `/usr/bin/git push` walked straight past a rule spelled
// that way.
//
//	Bash(/usr/bin/git push)   the command word is a path ending in git
//	Bash(env git push)        a wrapper stands in the command slot
//	Bash(cd /x && git push)   a shell operator does
//
// So `git` is looked for at EVERY word, not just the first, and the walk
// to the subcommand slot runs from wherever it is found. That is one
// over-approximation covering all three: a wrapper and a shell operator
// are both just words in front of git, so neither needs a table of its
// own, and `/usr/bin/git` is reached by matching the command word's base
// name. What stands in the command slot is not examined — per ADR 0033 §5
// the alarm is lint, and a rule whose subcommand slot can hold `push` is
// worth a line whatever put git there.
//
// The scan is what keeps its reach honest rather than turning every
// push-shaped word into a warning: `Bash(git stash push:*)` and
// `Bash(git log --grep=push)` hold no word that reaches `git` except the
// first, and from there the subcommand slot holds `stash` and `log`.
func grantsGitPushRule(rule string) bool {
	if rule == "Bash" {
		return true // every Bash command, push with them
	}
	if !strings.HasPrefix(rule, "Bash(") || !strings.HasSuffix(rule, ")") {
		return false // Edit, Write, WebFetch, mcp__* — other layers'
	}
	body := strings.TrimSuffix(strings.TrimPrefix(rule, "Bash("), ")")
	prefix := strings.HasSuffix(body, ":*")
	words := strings.Fields(strings.TrimSuffix(body, ":*"))
	if len(words) == 0 {
		return false // Bash() grants nothing
	}
	// The LAST word of a `:*` rule is a string prefix, not a whole word:
	// `Bash(git pus:*)` matches `git push` and `Bash(gi:*)` matches all of
	// git. Anywhere else a word is a word.
	for i := range words {
		if !reachesCommand(words[i], "git", prefix && i == len(words)-1) {
			continue
		}
		if grantsPushAfterGit(words, i, prefix) {
			return true
		}
	}
	return false
}

// grantsPushAfterGit reports whether the rule's subcommand slot — the one
// belonging to the `git` standing at words[cmd] — can hold `push`.
func grantsPushAfterGit(words []string, cmd int, prefix bool) bool {
	if cmd == 0 && strings.Contains(words[0], "*") {
		// The wildcard is the whole head of the pattern, so it can absorb
		// the subcommand: `Bash(* log)` is `^.* log$`, which matches `git
		// push origin log`. Whatever is written behind it cannot make that
		// not a push. Only at words[0]: a wildcard further in has literal
		// text anchored in front of it, and `Bash(git log -- *)` is
		// `^git log -- .*$`, which reaches no push.
		return true
	}
	rest := words[cmd+1:]
	if len(rest) == 0 {
		// Nothing behind git. In the command slot that is the whole verb —
		// `Bash(git)`, `Bash(git:*)` — and the alarm takes both. Behind a
		// wrapper it is the prefix that decides: `Bash(env git:*)` leaves
		// the subcommand open and grants a push, while the exact
		// `Bash(env git)` matches that command line and nothing longer.
		return cmd == 0 || prefix
	}
	// Walk to the word standing where the SUBCOMMAND stands, consuming
	// git's global options on the way — and consuming in PAIRS the ones
	// that take a separate value, or `Bash(git -C /repo push)` reads
	// `/repo` as the subcommand and the rule looks like `git /repo`. Same
	// table, and the same reason, as the L1 shim's own walk.
	for i := 0; i < len(rest); i++ {
		w := rest[i]
		if strings.HasPrefix(w, "-") {
			if strings.Contains(w, "*") {
				return true // again in front of the subcommand slot
			}
			for _, o := range globalValueOpts["git"] {
				if w == o {
					i++ // its value is the next word, not the subcommand
					break
				}
			}
			continue
		}
		// The subcommand slot. Only one subcommand is a push — which is
		// what keeps `Bash(git stash push:*)` and `Bash(git log
		// --grep=push)` quiet — but a token carrying a wildcard reaches
		// push whenever its literal head does, and so does a trailing
		// partial word.
		return reachesWord(w, "push", prefix && cmd+1+i == len(words)-1)
	}
	// Every word was a global option. A prefix rule leaves the subcommand
	// open (`git -C x push` starts with `git -C x`); an exact one matches
	// that command line and nothing longer.
	return prefix
}

// reachesCommand is reachesWord for the slot a COMMAND word stands in,
// where a path spells the same command: `/usr/bin/git` and `./git` are
// git, so the token is matched by its base name. The dirname is dropped
// rather than matched because any of them can be the one that resolves —
// which is measured, not assumed: `/usr/bin/git push` is the spelling that
// walked past a live claude `git push` rule, and on macOS `command -v git`
// has answered `/usr/bin/git` inside a gated session (rangerhq-vjl).
func reachesCommand(tok, want string, partial bool) bool {
	if i := strings.LastIndex(tok, "/"); i >= 0 {
		tok = tok[i+1:]
	}
	return reachesWord(tok, want, partial)
}

// reachesWord reports whether a claude Bash-rule token can stand where the
// command word want stands. `*` is `.*` over the WHOLE command string
// (L0Spellings documents the dialect), so a token carrying one is bounded
// only by the literal text in front of the wildcard: `p*s` matches `push
// origin refs`, `l*g` reaches no push at all. partial is the last word of a
// `:*` rule, which is a string prefix rather than a whole word.
//
// That last reading is the GROK dialect, measured: `:*` is a prefix with no
// word boundary there, so `Bash(git push:*)` refuses `git pushy --help`.
// Claude requires the boundary (`docs/notes.d/notes-personas.md`), so on
// claude `Bash(git pus:*)` grants no push and this reader warns about it
// anyway. That is the over-approximating direction this alarm is built to
// take, not a claim about claude — a4265d0's flat rationale states the grok
// half as if it were both.
func reachesWord(tok, want string, partial bool) bool {
	if i := strings.Index(tok, "*"); i >= 0 {
		return strings.HasPrefix(want, tok[:i])
	}
	if partial {
		return strings.HasPrefix(want, tok)
	}
	return tok == want
}

// ─── L3: the commit guard (prepare-commit-msg) ───────────────────────────────

// sharedIndexMarker identifies our prepare-commit-msg hook. The slot now
// carries four walls — the data ceiling, the beads visibility guard, the
// constitution-path guard and the shared-index guard (a fifth, the ADR
// sha-stamp guard, was removed by ADR 0051's simplification,
// ranger-base-bp0yj) — and the marker
// still says `shared-index` ON PURPOSE: ownership is a question about a file
// an EARLIER binary wrote, and a repo hooked before
// this bead carries this exact string. Renaming the value would convert
// every already-hooked repo into a repo we refuse to touch, which is the
// rangerhq-tyay lesson learned twice. The name of the const may move; the
// string may not.
const sharedIndexMarker = "# posse-gate shared-index"

// sharedIndexBody is the second half of the prepare-commit-msg hook (the
// beads visibility guard above it is the first): the L3 wall for the
// failure rangerhq-nyqj measured: every persona the loop dispatches gets the SAME checkout, so
// the repo is one working tree and one .git/index shared by the crew, and
// an unqualified commit takes whatever anyone else has staged. It has
// happened: a routine `bd sync:` commit that carried eight files another
// persona had staged for a different bead.
//
// The discriminator is GIT_INDEX_FILE, and the obvious test is wrong
// (measured against all four forms, twice, independently):
//
//	git add … && git commit    .git/index                  sweeps
//	git commit -- <paths>      .git/next-index-<pid>.lock   safe
//	git commit -a              .git/index.lock              SWEEPS, worst
//	git commit --  (no paths)  .git/index                  sweeps
//
// So the name has to be `next-index-*` specifically: "is it a temporary
// index" waves `-a` through, and `-a` takes every persona's modified
// tracked file. The empty pathspec is why the L1 grammar's `unless`
// requires an operand too.
//
// AND THE NAME IS NOT ENOUGH — rangerhq-cqq1. GIT_INDEX_FILE is the
// caller's environment variable, so a glob on its name is a wall one
// spelling wide: `GIT_INDEX_FILE=$(mktemp -d)/next-index-mine` was refused
// as `…/index` and waved through as `…/next-index-mine`, same recipe,
// landing the commit and leaving the shared index stale — rangerhq-8rtf end
// to end, under a persona. The exemption now asks what git actually does,
// measured (git 2.39.3, main repo and linked worktree): the temp index is
// an absolute path, it lives in `git rev-parse --git-dir` (the PER-WORKTREE
// dir, not the common one — verified in a linked worktree), and it is named
// for git's own pid. So: basename `next-index-<digits>[.lock]`, and its
// directory, resolved with `pwd -P`, equal to the resolved git dir.
//
// NOT the pid itself, tempting as it is — measured, the hook's $PPID is
// git's pid and matches the filename exactly, which would close the class
// outright. It cannot be used: under the hook chain INSTALL.md documents
// (a dispatcher that runs `"$d/posse-prepare-commit-msg" "$@"`) the gate is
// the dispatcher's child, so its $PPID is the wrapper, not git — verified.
// A pid check would refuse the crew's only safe route in every chained
// install. Location + name shape is the tight end of what is safe here.
//
// The residual, stated plainly: `GIT_INDEX_FILE=$GIT_DIR/next-index-1` is
// still exempt, and still leaves the shared index stale. That is a private
// index deliberately placed inside the repo's own git dir, not a temp file
// that happens to be spelled right — one is a decision, the other was an
// accident waiting on a glob.
//
// THE SLOT IS prepare-commit-msg, NOT pre-commit, for two measured reasons.
// pre-commit is bd's flush hook — worktree-aware, reinstalled by bd — and
// ADR 0002 §3 says a foreign hook is never overwritten; a wall a third-party
// tool silently replaces on its next install is not a wall. And
// `git commit --no-verify` skips pre-commit while prepare-commit-msg still
// runs, so this slot is the stronger of the two. Both verified.
//
// NOT KEYED ON RHQ_PERSONA — the wall applies to every shell in the shared
// checkout, the operator's own included (OPERATOR RULING 2026-08-28,
// rangerhq-lt2w). It was keyed on it until then, the way the pre-push gate
// keys on RHQ_TOOLS_DENY, so that "the operator's own commits in the same
// tree are untouched" (rangerhq-lmq9). What retired that: the exemption's
// second half. An unqualified commit does not only SWEEP, it also REVERTS —
// it restages every path from a shared index that a private-index commit
// left holding pre-fix blobs, which is how ef8d35f was undone for 3h52m by
// dcca7b5, a hand-typed `bd sync:` commit (rangerhq-8rtf). A private index is
// not the only producer of that stale entry: so is the form THIS WALL
// PRESCRIBES, whenever the pre-commit hook stages a path the pathspec does not
// name (rangerhq-be7k — bd's flush, measured, internal/posse/staleindex_qa_test.go).
// git refreshes the real index for the pathspec only, and writes it before it
// calls the hook. That producer is not refusable here — the wall's slot runs
// before the commit, and the form is the one we want — so the wall's job
// against it is unchanged and is the whole of it: refuse the two carriers that
// spring the stale entry, which are the unqualified form and `-i`. Neither
// `-a` nor any pathspec commit carries it (measured, same pin). `bd sync` itself
// does not commit ("Does NOT stage or commit - that's the user's job",
// bd 0.49.1), so the reverting half was never bd's to fix: it is the
// unqualified form, and the operator's `bd sync:` commits are exactly that
// form. A wall that stops the crew from making the stale index but lets the
// operator spring it is half a wall.
//
// WHAT THIS COSTS, stated rather than discovered: every hand commit in a
// hooked, non-worktree checkout now needs a pathspec, and there is no
// override env for this arm (the visibility guard above has one; this one
// does not — adding it would be re-spelling the carve-out, which is the
// decision that was just taken away). The way through is always there: the
// path-limited form in the ordinary case, and the three states where git
// refuses a pathspec (merge, cherry-pick, rebase) keep their exemptions
// below on their own merits. A linked worktree still stands down entirely.
//
// THE EXEMPTION IS "GIT REFUSES A PATHSPEC HERE", NOT "AN OPERATION IS IN
// PROGRESS" — the two are not the same set, and the difference was a hole
// (ranger-base-08a2). Measured on git 2.39.3, macOS 26.4.1, each state
// probed for both what git accepts and what the hook sees:
//
//	state                     pathspec?   git's own completion   verdict
//	MERGE_HEAD (conflict)     fatal       $2=merge or message    exempt
//	MERGE_HEAD (--no-commit)  fatal       $2=merge or message    exempt
//	CHERRY_PICK_HEAD          fatal       $2=message             exempt
//	rebase-merge              ACCEPTED    $2=message, no marker  exempt, residual
//	REVERT_HEAD (conflict)    ACCEPTED    $2=merge               REFUSED
//	REVERT_HEAD (--no-commit) ACCEPTED    n/a                    REFUSED
//	SQUASH_MSG ($2=squash)    ACCEPTED    n/a                    REFUSED
//
// So merge and cherry-pick keep their exemption on its stated merits: there
// is no safe form to name, and both carry git's completion even when the
// persona types the message ($2=message mid-merge), which is why the MARKER
// and not `case "$2"` is what holds them.
//
// THOSE THREE EXEMPTIONS ARE WHY L1 GREW AN ARM OF ITS OWN (ranger-base-05aa1).
// They cover `git merge --continue`, `git cherry-pick --continue` and `git
// rebase --continue` exactly as they cover a typed `git commit`, so three of
// the four verbs that commit without saying `commit` are waved through here —
// MEASURED 2026-11-15, with another actor's file staged mid-conflict, all
// three swept it under this hook. Nothing above changes: the exemptions are
// still right on their own terms, there is still no safe form to point at,
// and this slot still cannot tell a legitimate finish from a swept one. What
// answers them is renderContinueWall, which refuses the four at L1 where the
// index is SHARED and stands down in a linked worktree — the same
// discriminator this body uses a few lines down. REVERT_HEAD stays refused
// here on its own merits and is refused there too, so the halves agree on all
// four.
//
// REVERT_HEAD and the `case "$2" in merge|squash)` arm are gone. Both waved
// an UNQUALIFIED commit through a state where a pathspec works — measured,
// `git revert --no-commit <sha>` then `git add <another persona's paths> &&
// git commit -m x` landed them, which is rangerhq-nyqj exactly, inside the
// window rangerhq-lrnp's own blessed recipe opens. `git merge --squash` is
// the same shape one arm over. Neither strands anything: `git revert
// --continue` is refused now, and the path-limited commit finishes a
// conflicted revert outright — verified end to end, REVERT_HEAD, MERGE_MSG
// and AUTO_MERGE all cleared, tree clean, a following `--continue` correctly
// reporting "no cherry-pick or revert in progress". A rebase is the one
// exemption that is wider than it wants to be, and the hook says so where it
// stands. `git commit --amend` is NOT one of them either — it takes a
// pathspec and sweeps without one, so it is refused.
//
// A CLEAN `git revert` IS REFUSED, and that is the verdict rather than an
// oversight (rangerhq-lrnp). Measured on git 2.39.3: it writes no
// REVERT_HEAD, no sequencer and no GIT_REFLOG_ACTION before the hook runs —
// $2 is "message" and GIT_INDEX_FILE is .git/index, i.e. at this slot it is
// indistinguishable from `git commit -m`. The two signals that DO exist are
// both unusable as an exemption, and each would take the wall down silently
// rather than narrow it (measured, this is the rangerhq-cqq1 lesson again):
// AUTO_MERGE outlives the revert that wrote it and is still there for the
// next plain commit, and MERGE_MSG outlives a revert this hook refuses. Nor
// is REVERT_HEAD an answer for the states that DO write one: see the table
// above — a pathspec works there, so an exemption buys nothing and costs
// the wall.
//
// So the way through is NAMED IN THE REFUSAL instead, and it is two steps
// (verified end to end under the gate): `git revert --no-commit <sha>`, then
// `git commit -F - -- <the paths it touched>`. That second commit needs no
// exemption: a path-limited commit gets its own next-index temp file even
// mid-revert, so it passes on its own merits.
//
// And because git stages the revert BEFORE this hook can refuse it, the
// refusal names what is sitting in the shared index and how to undo it
// path-limited. That dirt is bounded: `git revert` only starts from an index
// that matches HEAD ("your local changes would be overwritten by revert"),
// so what is staged at refusal time is the revert and nothing of anyone
// else's — which is also why the hook must not "clean up" itself. A hook
// that ran `git reset` behind the persona would be the destructive act the
// wall exists to prevent.
//
// THE NOTES.md ARM (ADR 0022 §3, ranger-base-hokh) sits inside this same
// body, ahead of the next-index-<pid> exemption below: everything above it
// asks whether the commit's FORM is safe (a genuine path-limited commit
// exempted, a sweep refused), and a path-limited commit on NOTES.md is the
// one form that has to be refused anyway — that file has no single writer
// in this tree (ranger-base-yuwy, 808da1b), so the very form the rest of
// this wall treats as safe is the failure here. It reads the to-be-committed
// set with `git diff --cached --name-only --no-renames HEAD` under the hook's
// inherited GIT_INDEX_FILE, which is right for a path-limited commit's own
// next-index the same way it is for the constitution arm. --no-renames is
// load-bearing (ranger-base-x9xbk): with rename detection on — the default —
// a detected move prints only its DESTINATION, so `git mv NOTES.md
// ARCHIVE.md` walked straight through. The constitution arm had the same
// blind spot on its own class and no longer has it (ranger-base-qdxe), so
// every reader of the staged set in this file now spells the diff the same
// way — that is a property with a pin on it, not a coincidence
// (TestQAHookReadersAllDisableMoveDetection). Unkeyed like the rest of this
// wall, for the same reason
// (rangerhq-lt2w): the tree does not care who typed the commit. It runs
// AFTER MERGE_HEAD/CHERRY_PICK_HEAD/rebase exit 0 above, so those three
// exemptions stand exactly as they did — a NOTES.md change reached by one of
// them is exempt, deliberately: this bead's Verification list does not ask
// for more, and none of the three has a pathspec-based way through to prefer
// instead.
const sharedIndexBody = `
# ─── the shared-index guard (rangerhq-lmq9) ───────────────────────────────
# No RHQ_PERSONA test: this wall covers every shell in the shared checkout,
# the operator's own included (rangerhq-lt2w). The tree is what makes the
# commit unsafe, and the tree does not care who typed it.
posse_gitdir=$(git rev-parse --git-dir 2>/dev/null) || exit 0
# ranger-base-58to: the two prescribed lines below are commands, meant to be
# pasted into a shell — so the paths in them have to survive that paste.
# Each path is wrapped in single quotes with any embedded quote escaped the
# POSIX way ('\'') — round-trips through a shell byte-for-byte, and a command
# substitution planted in a filename stays inert.
#
# THE PATHS COME OUT OF git -z (ranger-base-qg0k8), not out of --name-only
# with core.quotePath=false. core.quotePath ONLY governs non-ASCII bytes:
# git C-quotes a path holding a double quote, a backslash or a control byte
# whatever quotePath says, so the earlier reader wrapped git's ALREADY-QUOTED
# spelling in single quotes and shipped the literal C-escape into the
# pathspec. Measured on git 2.50.1, for files named q"uote.md, back\slash.md
# and tab<TAB>here.md, the prescribed lines died with three "did not match any
# file(s) known to git" — and because git validates pathspecs all-or-nothing,
# the correctly-spelled paths on the same line were not committed or restored
# either. --name-only -z emits the raw path bytes with no quoting at all, for
# every byte class, and needs no quotePath override at all.
#
# --no-renames (ranger-base-pp7k1) for the same reason the NOTES.md arm
# below passes it (ranger-base-x9xbk): rename detection is ON by default, and
# for a detected rename --name-only prints only ONE side of the pair, so both
# prescribed lines get built from half the staged set. Measured on git 2.50.1
# over a 200-line file moved with 'git mv' and reverted, the reader printed
# old.md alone and the undo it prescribed exited 0 — no error at all — leaving
# a staged deletion of new.md in the SHARED index. That is worse than the
# quoting defect above: that one exited 1 and said so, this one reports
# success and leaves the persona believing the tree is clean, three lines
# above the sentence telling them not to reach for a hard reset. The finish
# line had the matching hole, committing one side of a rename.
#
# UNLIKE ranger-base-x9xbk, the fixture size is NOT what makes this visible
# (measured, git 2.50.1): git's 50% similarity threshold gates a move that
# also EDITS the file, and a revert of a 'git mv' is byte-identical on both
# sides, so git's exact-rename pass pairs it at ANY size — a one-line file
# collapses just as an 800-line one does. What the pin asserts instead is
# that git actually reported the rename (R100) before it measures the lines.
#
# tr '\0' '\n' turns the NUL-delimited list back into lines because POSIX sh
# has no NUL-delimited read (-d is a bashism) and command substitution eats
# NULs anyway. That is not a step backwards: newline-delimited is what the
# code here has always been, and a path holding a literal newline is already
# outside what a pasted one-line command can round-trip. tr is coreutils/base
# on every box, the same tier as the sed below — not the diffutils tier that
# made 'cmp' vanish silently (ranger-base-rmgz).
posse_qcached() {
  git diff --cached --name-only --no-renames -z HEAD 2>/dev/null | tr '\0' '\n' | while IFS= read -r posse_p; do
    printf "'%s' " "$(printf '%s' "$posse_p" | sed "s/'/'\\\\''/g")"
  done
}
# THE EXEMPTION ASKS ONE QUESTION: is there a safe form to point at? "An
# operation is in progress" is not that question (ranger-base-08a2). git
# refuses a pathspec outright in exactly two states — MERGE_HEAD and
# CHERRY_PICK_HEAD ("cannot do a partial commit during a merge" / "during a
# cherry-pick"), measured in both the conflicted and the --no-commit form —
# so refusing there would leave no way through rather than a safer one.
# These are also the two that carry git's own completion when the persona
# types the message: 'git commit -m mine' mid-merge arrives as $2=message,
# so the marker, not "$2", is what has to hold it.
for posse_f in MERGE_HEAD CHERRY_PICK_HEAD; do
  if [ -e "$posse_gitdir/$posse_f" ]; then exit 0; fi
done
# A rebase is the third exemption and the only one WIDER than it wants to be.
# A pathspec IS accepted mid-rebase (measured), but a rebase has commits left
# to replay, so 'git rebase --continue' is the only way on and it reaches
# this slot as $2=message with $GIT_DIR/index — indistinguishable from a
# typed 'git commit'. GIT_REFLOG_ACTION=rebase (continue) does discriminate
# and is unusable for the same reason GIT_INDEX_FILE's name was: it is the
# caller's to spell (rangerhq-cqq1). So the residual is stated rather than
# closed: during a rebase, an unqualified commit is exempt. It is bounded
# by the crew PIDs, which forbid rewriting history in the shared checkout at
# all — a rebase there is already out of bounds — and, for the operator, by
# a rebase being a deliberate act rather than a routine one.
for posse_f in rebase-merge rebase-apply; do
  if [ -e "$posse_gitdir/$posse_f" ]; then exit 0; fi
done
# A LINKED WORKTREE HAS NO SHARED INDEX (rangerhq-09o2, measured on this
# hook). git keeps a per-worktree index in the per-worktree git dir, so
# in a session worktree there is nothing for an unqualified commit to sweep —
# the wall would refuse a form that is safe, under a message ("shared by every
# persona") that is no longer true of that tree. The discriminator is git's
# own: --git-dir is the per-worktree dir and --git-common-dir the shared one,
# and they differ only in a linked worktree. Resolved with pwd -P because one
# is relative in the main repo and both are absolute in a worktree.
posse_common=$(git rev-parse --git-common-dir 2>/dev/null) || exit 0
posse_gd=$(CDPATH= cd -P -- "$posse_gitdir" 2>/dev/null && pwd -P)
posse_cd=$(CDPATH= cd -P -- "$posse_common" 2>/dev/null && pwd -P)
if [ -n "$posse_gd" ] && [ -n "$posse_cd" ] && [ "$posse_gd" != "$posse_cd" ]; then
  exit 0
fi
# ─── the NOTES.md guard (ADR 0022 §3, ranger-base-hokh) ───────────────────
# NOTES.md has no single writer in this tree, so a genuine path-limited
# commit on it — the very form the next-index exemption below waves through
# — is exactly the failure ADR 0022 closes: two personas' same-afternoon
# edits, first commit takes both, silently, under the wrong bead id
# (ranger-base-yuwy, 808da1b). This arm runs BEFORE that exemption on
# purpose: the exemption asks whether the commit's FORM is safe, and this
# file needs refusing regardless of form. Unkeyed, like the rest of this
# wall since the operator ruling on rangerhq-lt2w (ranger-base-5imp): the
# tree is what makes the commit unsafe, not who typed it, and a per-arm
# RHQ_PERSONA test would re-spell the carve-out the ruling retired.
# --no-renames (ranger-base-x9xbk): rename detection is ON by default (git
# 2.9+ treats an unset diff.renames as true), and for a detected move
# --name-only prints ONLY the destination path. Without the flag a staged
# 'git mv NOTES.md ARCHIVE.md' never puts the string NOTES.md in front of the
# arm below and the commit lands — carrying away whatever another persona had
# uncommitted in that file, under the mover's message and bead id, which is
# the ADR 0022 sweep itself and not a spelling nit. A small fixture hides it:
# git only pairs the removal with the add at 50% similarity or better, so it
# is a realistic NOTES.md that makes it visible. With the flag git reports the
# removal and the add separately and the exact-string arm sees NOTES.md again.
# The land belt already reads its own diff this way (worktree.go).
posse_notes_staged=$(git diff --cached --name-only --no-renames HEAD 2>/dev/null)
posse_notes_hit=0
if [ -n "$posse_notes_staged" ]; then
  posse_notes_ifs=$IFS
  IFS='
'
  for posse_notes_p in $posse_notes_staged; do
    if [ "$posse_notes_p" = "NOTES.md" ]; then posse_notes_hit=1; fi
  done
  IFS=$posse_notes_ifs
fi
if [ "$posse_notes_hit" = 1 ]; then
  {
    echo "refused by posse gate: a commit changing NOTES.md in the shared checkout — prepare-commit-msg hook, session ${RHQ_PERSONA:-operator}"
    echo "ADR 0022: this tree has no single writer for NOTES.md, so a"
    echo "path-limited commit here is the sweep, not the isolation — it takes"
    echo "the file as it is ON DISK, another persona's half-written edit"
    echo "included, under your message and your bead id (ranger-base-yuwy)."
    echo "  write it instead: docs/notes.d/<bead-id>.md — sole writer by"
    echo "  construction, commit it path-limited, fold it into NOTES.md later"
    echo "  as ordinary work in a worktree."
    echo "  or edit NOTES.md from a session worktree, where same-file"
    echo "  divergence surfaces at land time as a reported conflict, never a"
    echo "  silent sweep."
    posse_judged_by
  } >&2
  if [ -n "$RHQ_GATES_DIR" ]; then
    echo "$(posse_stamp) NOTES.md commit in the shared checkout [prepare-commit-msg hook]" >> "$RHQ_GATES_DIR/refusals.log" 2>/dev/null
  fi
  exit 1
fi
# Only a genuine path-limited commit gets a next-index-<pid> temporary index;
# 'git commit -a' gets .git/index.lock, which is a temporary index too, and so
# does 'git commit -i -- <paths>' (rangerhq-ojnw) — one arm, two forms.
# The NAME does not settle it: GIT_INDEX_FILE is the caller's to spell, and
# <tmpdir>/next-index-mine walked straight through the earlier glob
# (rangerhq-cqq1). git makes its own inside $GIT_DIR and names it after its
# own pid, so require the LOCATION and the pid shape as well — an exemption
# that is a fact about git rather than about a string.
posse_idx="${GIT_INDEX_FILE:-}"
posse_base="${posse_idx##*/}"
posse_dir="${posse_idx%/*}"
if [ "$posse_dir" = "$posse_idx" ]; then posse_dir="."; fi
posse_idxdir=$(CDPATH= cd -P -- "$posse_dir" 2>/dev/null && pwd -P)
posse_realdir=$(CDPATH= cd -P -- "$posse_gitdir" 2>/dev/null && pwd -P)
posse_pid="${posse_base#next-index-}"
posse_pid="${posse_pid%.lock}"
case "$posse_base" in
  next-index-*)
    case "$posse_pid" in
      ''|*[!0-9]*) ;;
      *)
        if [ -n "$posse_idxdir" ] && [ -n "$posse_realdir" ] &&
           [ "$posse_idxdir" = "$posse_realdir" ]; then exit 0; fi
        ;;
    esac
    ;;
esac
# Name the form. git's own index and its two lock files live in $GIT_DIR;
# anything else GIT_INDEX_FILE points at is a hand-rolled private index,
# and saying so beats calling it "an unqualified git commit".
posse_form="an unqualified git commit"
if [ -n "$posse_idx" ] && [ -n "$posse_realdir" ]; then
  if [ "$posse_idxdir" = "$posse_realdir" ]; then
    case "$posse_base" in
      index) ;;
      index.lock) posse_form="git commit -a or -i" ;;
      *) posse_form="a commit from a private GIT_INDEX_FILE" ;;
    esac
  else
    posse_form="a commit from a private GIT_INDEX_FILE"
  fi
fi
{
  echo "refused by posse gate: $posse_form — prepare-commit-msg hook, session ${RHQ_PERSONA:-operator}"
  echo "This working tree's .git/index is shared by every persona (rangerhq-nyqj):"
  echo "an unqualified commit takes whatever anyone else has staged, -a takes"
  echo "every persona's modified tracked file, and -i takes the shared index ON"
  echo "TOP of the paths you named."
  echo "  safe form: git commit -F - -- <paths>"
  echo "  name your own paths, not '.' — a pathspec of '.' sweeps the tree too."
  echo "  a named path commits the file as it is ON DISK, not what you staged"
  echo "  (rangerhq-lvu9): if another persona is editing it, you commit their"
  echo "  half-written lines too, under your message. Run"
  echo "  'git diff --no-ext-diff HEAD -- <paths>' first: it shows what the"
  echo "  commit will take, staged edits included — the two-dot"
  echo "  'git diff --no-ext-diff' with no HEAD compares the tree to the INDEX,"
  echo "  so it is empty over an edit someone has staged and sees none of it."
  echo "  Even clean, this form bounds the PATHS, not the CONTENT; only a"
  echo "  private worktree closes the rest (rangerhq-09o2)."
  echo "  a NEW file cannot be committed by that form alone (rangerhq-4pbt): a"
  echo "  pathspec only matches a file git already has an index entry for, so an"
  echo "  untracked path answers \"did not match any file(s) known to git\" and"
  echo "  never reaches this hook. Two steps, and the add is scoped:"
  echo "    git add -- <the new paths>"
  echo "    git commit -F - -- <all your paths>"
  echo "  never a bare 'git add -A' or 'git add .' — those stage every persona's"
  echo "  new and modified file into this shared index, which is what the rule"
  echo "  above exists to keep you out of. The window between the add and the"
  echo "  commit is the residual: your staged entry is in the shared index until"
  echo "  the commit takes it, so keep the two adjacent and name the new paths in"
  echo "  the commit too."
  if [ "$posse_form" = "a commit from a private GIT_INDEX_FILE" ]; then
    echo "A private index also leaves the shared .git/index holding the PRE-FIX blobs"
    echo "for every path you just committed, so the next unqualified commit reverts"
    echo "you silently (rangerhq-8rtf). Naming it next-index-* does not change that."
  fi
  # rangerhq-lrnp: a clean 'git revert' reaches this hook with no marker to
  # exempt it AND with its change already staged in the shared index, so this
  # refusal is landing on a tree git has changed. Say so, and name both ways
  # out. The test is git's own message file: git primes it from MERGE_MSG for
  # the commits it drives, and a stale MERGE_MSG does not match a message you
  # typed (measured both ways). It only WORDS the refusal — a false positive
  # costs a confusing sentence, never an opening in the wall, which is why
  # MERGE_MSG is trusted here and not above.
  # ranger-base-rmgz: 'cmp' is diffutils, missing by default on Fedora,
  # AlmaLinux/RHEL and Arch (measured, three of four clean-room distros) — its
  # absence made this whole paragraph vanish silently. Command substitution
  # compares the same way cmp -s would: both sides have their trailing
  # newlines stripped equally, so the comparison stays honest.
  if [ -f "$posse_gitdir/MERGE_MSG" ] && [ "$(cat "$1")" = "$(cat "$posse_gitdir/MERGE_MSG")" ]; then
    posse_staged=$(posse_qcached)
    echo "git prepared this commit itself (revert): it staged the change into the"
    echo "shared index BEFORE this hook could refuse, so the change is sitting there"
    echo "now. It starts bounded — git revert only begins from an index matching"
    echo "HEAD — so these paths are the revert's, plus anything you staged after it:"
    # ranger-base-23mvz: printf, not echo. The reader emits the raw path
    # bytes (ranger-base-qg0k8) and echo would undo that work on the way out:
    # macOS /bin/sh is bash 3.2 with xpg_echo on when invoked as sh, and a
    # Linux /bin/sh is usually dash, both of which EXPAND backslash escapes
    # in echo's operand. A path holding \n, \t, \r, \\ or \c reached the
    # persona mangled, or (\n, \c) broke the printed line in two, and git
    # validates pathspecs all-or-nothing so the correctly-spelled paths on
    # the same line died with it. Same reason the constitution arm prints
    # $posse_cls_hit with printf.
    printf '%s\n' "  finish it:  git commit -F - -- $posse_staged"
    printf '%s\n' "  or undo it: git restore --source=HEAD --staged --worktree -- $posse_staged"
    echo "  next time:  git revert --no-commit <sha>, then the path-limited commit."
    echo "Never 'git reset --hard' here: this tree is shared, and it is not yours."
  elif [ -e "$posse_gitdir/REVERT_HEAD" ]; then
    # ranger-base-08a2: a revert the persona is finishing with a message of
    # their own. REVERT_HEAD is no longer an exemption — a pathspec IS
    # accepted mid-revert — so it is free to word the refusal, which is all
    # it was ever safe for.
    posse_staged=$(posse_qcached)
    echo "A revert is in progress (REVERT_HEAD) and its change is already staged in"
    echo "the shared index — along with anything else that is staged there, which is"
    echo "why this form is refused and not exempted: a pathspec works here."
    # printf for the same reason as the arm above (ranger-base-23mvz).
    printf '%s\n' "  staged now: $posse_staged"
    echo "  finish it:  git commit -F - -- <the paths that are yours>"
    echo "That commit ends the revert on its own — no 'git revert --continue' after"
    echo "it, and REVERT_HEAD, MERGE_MSG and AUTO_MERGE go with it (measured)."
  fi
  posse_judged_by
} >&2
if [ -n "$RHQ_GATES_DIR" ]; then
  echo "$(posse_stamp) $posse_form [prepare-commit-msg hook] (shared index)" >> "$RHQ_GATES_DIR/refusals.log" 2>/dev/null
fi
exit 1
`

// commitGuardHead is the hook's shebang and its marker line — the two lines
// that decide ownership, kept away from either wall's body.
const commitGuardHead = `#!/bin/sh
` + sharedIndexMarker + ` — installed by posse gates install-hooks. Four walls
# in one slot: the data ceiling (ADR 0050 — this instance's config
# ` + DataCeilingConfigKey + `: over every staged file except
# .beads/*.jsonl, every added path and the commit message, under EVERY
# visibility stamp; the beads jsonl is scanned by a reader that REPORTS
# and does not refuse, because bd stages that file into every commit and
# no committer can take the line back out — ADR 0068 D1), the beads
# visibility guard (rangerhq-hrz, extended by ADR 0024 D2 checks 1+2+3+4 to
# a docs-genre allowlist, an OpsPatterns scan over staged markdown, a scan
# for this box's own identity literals and this instance's config patterns
# over every staged file, every added path and the commit message, and a
# scan (through the posse binary) for an open vuln-private bead id named
# with more than itself in any staged file or the commit message), the
# constitution-path guard (ranger-base-ak3e) and the shared-index commit
# guard (rangerhq-lmq9). No ADR citation wall: ADR 0051's check is the
# on-demand "posse gates adr-census", never a commit-time refusal
# (ranger-base-bp0yj).
# Foreign hooks are never overwritten; remove this file to uninstall.
# ADR 0002 §3.
`

// publicDocsGenrePattern is PublicDocsGenres rendered as a shell case
// pattern — a `|`-joined alternation. Every genre name matches
// opsClassRE-adjacent boring characters (letters, digits, a dot), so none of
// them needs shell quoting to stay a literal alternative rather than a glob.
func publicDocsGenrePattern() string {
	return strings.Join(PublicDocsGenres, "|")
}

// markdownPathspecArgs is MarkdownPathspecs rendered as the pathspec
// operands of check 2's `git diff` — each single-quoted, because `:(icase)`
// carries a `(` and a `*` that a shell would otherwise take for its own
// (ranger-base-4b1z4). One Go list, one rendered arm.
func markdownPathspecArgs() string {
	out := make([]string, 0, len(MarkdownPathspecs))
	for _, p := range MarkdownPathspecs {
		out = append(out, shQuote(p))
	}
	return strings.Join(out, " ")
}

// opsClassOnlyArg is posse_check's third argument, the disclosure switch
// (ADR 0048 D2, ranger-base-8114t). It is a word rather than a flag because
// the rendered hook is read by people: `posse_check 'client-acme' '<ere>'
// class-only` says in the file itself what the refusal will and will not
// print. Only a CONFIGURED pattern gets it: an instance visibility pattern,
// and — always, for the reason ADR 0050 gives — a data-ceiling pattern.
const opsClassOnlyArg = "class-only"

// posseCheckFunc is the `posse_check` shell function, factored out so every
// renderer that embeds it — the commit hook's visibilityGuardBody and the
// bd shim's ADR 0069 ceiling arm (renderDataCeilingArgvGuard) — carries the
// byte-identical function rather than two hand-kept copies that can drift
// into two dialects of the one judge the wall is supposed to be (ADR 0069
// D3). $3 is the disclosure switch (ADR 0048 D2, ranger-base-8114t): set,
// it accumulates a class and a hit count into $posse_bad and withholds the
// pattern and the matched text; unset, it accumulates the pattern and up to
// three matches. Every ceiling call renders it set.
const posseCheckFunc = `posse_check() {
  if [ -n "$3" ]; then
    posse_n=$(printf '%s\n' "$posse_added" | grep -cE "$2" 2>/dev/null)
    [ "${posse_n:-0}" -gt 0 ] || return 0
    posse_bad="$posse_bad  $1: $posse_n hit(s) — pattern and matched text withheld: a configured class's value is the thing being kept out, so the refusal carries the class alone (ADR 0048 D2, ADR 0050 D2)
"
    return 0
  fi
  posse_m=$(printf '%s\n' "$posse_added" | grep -oE "$2" 2>/dev/null | head -3 | tr '\n' ' ')
  [ -n "$posse_m" ] || return 0
  posse_bad="$posse_bad  $1: $2
    matched: $posse_m
"
}
`

// opsCheckCall renders one posse_check call. classOnly is true for a pattern
// that came from config beads_visibility_patterns:, whose value is one
// deployment's confidential vocabulary, and for every pattern from config
// data_ceiling_patterns:, whose matched text may not exist in a local file
// at all — a refusal is a local file (ADR 0050 Context). The refusal then
// names the class and a hit count and never the ERE or the text it matched.
// A shipped OpsPattern and a derived identity literal keep ADR 0024 D2's
// shape, where the matched string is what makes the refusal actionable.
func opsCheckCall(indent, class, ere string, classOnly bool) string {
	line := indent + "posse_check " + shQuote(class) + " " + shQuote(ere)
	if classOnly {
		line += " " + opsClassOnlyArg
	}
	return line + "\n"
}

// visibilityGuardBody renders the first wall against a repo whose beads db
// carries the given visibility. THE VERDICT IS STAMPED AT INSTALL TIME
// rather than read at commit time, and that is a deliberate trade: the hook
// is POSIX sh and the config is flat-YAML, so a commit-time read would mean
// a second parser in a second language — the one thing NOTES.md says this
// repo stopped doing. It is stamped fresh by `posse gates install-hooks`
// AND by every persona launch into the repo (herdrback.go), so a mark the
// operator changes is live on the next dispatch; a repo nobody launches
// into keeps the mark it was hooked with, and the hook says which one it is.
// That holds for a repo chained per INSTALL.md §9 too, where the slot is a
// foreign dispatcher and our hook lives behind it as posse-<slot>: both
// installers go through installHook, which refreshes that marker-owned
// member in place (ranger-base-i5f4, ranger-base-r5ba), stamp included —
// pinned in TestInstallCommitGuardRestampsAChainedHookWhenTheMarkChanges
// (rangerhq-qm6c). What it does NOT yet hold for is a call from a linked
// worktree: the hook lands in the shared repo but the mark is looked up
// under the worktree's own path, which no config key names (ranger-base-up22).
//
// The block always renders, gated on the stamp, so the hook FILE is the
// record of what it was stamped with — a human reads it and knows.
//
// ADR 0024 D2 adds three more checks to this same arm, same gate
// (posse_beads_visibility = public), same reason for the slot: check 1 is
// the docs-genre allowlist (a staged NEW file under docs/ must sit in an
// allowlisted subdirectory, move detection off so a move into an unlisted
// genre is a new file like any other); check 2 is OpsPatterns over the ADDED
// lines of every staged markdown file — MarkdownPathspecs, .md and
// .markdown, case-insensitive — any path, the same list and the same posse_check
// function the beads-jsonl check above uses, just pointed at a different
// staged set, which is what "same list, both readers" (visibility.go) means
// here: one Go slice, one shell function, two call sites. Check 3 is the
// identity literals this box's own render derived (DeriveIdentityLiterals)
// — rendered as escaped EREs (identityLiteralERE) so the SAME posse_check
// function serves all three, over the ADDED lines of every staged file,
// code included, AND over the ADDED staged paths (ranger-base-dmsbu:
// a filename is where an operator-shaped artifact puts the operator, and a
// pure move has no added lines at all) — and, over those staged paths
// ALONE, this box's crew names (DeriveCrewLiterals, ranger-base-cdxpf: a
// filename is also where a SEAT ships, and ADR 0012 D2 leaves the crew
// standing in a line where nothing exempts them in a name).
//
// ADR 0048 D2 then MOVED this instance's own config patterns
// (OpsPatternSet.Extra, config beads_visibility_patterns:) out of check 2
// and into check 3's scope — both its arms — while the shipped OpsPatterns
// stay markdown-only in check 2. The scope argument ADR 0024 D2 made is
// about the SHIPPED list, whose own source and tests are byte-identical to
// hits; a config pattern is never in source, so it has check 3's property
// and gets check 3's reach. Check 0 still scans the effective list, shipped
// and configured both: a mis-routed bead is what that arm is for.
func visibilityGuardBody(visibility string, set OpsPatternSet, identity []IdentityLiteral) string {
	// TWO LISTS, TWO SCOPES (ADR 0048 D2). Check 0 (the beads jsonl) scans
	// the effective list — shipped plus this instance's own — because a
	// mis-routed BEAD is what that arm exists for and its remedy is
	// bead-shaped. Check 2 (markdown) scans the SHIPPED list alone: an
	// instance pattern moved to check 3's scope, which already covers every
	// staged file including markdown, so leaving it here too would only
	// scan the same line twice and refuse it with the wrong remedy.
	//
	// The instance entries in check 0's list are rendered CLASS-ONLY
	// (ranger-base-8114t): check 0 prints its $posse_bad to a terminal
	// exactly as check 3 does, so the same rule applies — the class and a
	// count, never the pattern and never the text it matched.
	var checks, shippedChecks strings.Builder
	for _, p := range OpsPatterns {
		shippedChecks.WriteString(opsCheckCall("    ", p.Class, p.ERE, false))
	}
	checks.WriteString(shippedChecks.String())
	for _, p := range set.Extra {
		checks.WriteString(opsCheckCall("    ", p.Class, p.ERE, true))
	}
	// A config pattern this instance asked for and did not get is recorded
	// HERE, in the file, for the same reason the stamp is: a human reading
	// the hook has to be able to tell what it is checking from what someone
	// meant it to check. Class names only — an instance's pattern IS its
	// confidential vocabulary, and this file is generated, read and pasted.
	var rejects strings.Builder
	if len(set.CeilingRejected) > 0 {
		fmt.Fprintf(&rejects, "# data ceiling patterns REFUSED at stamp time (config %s:), not in force below:\n", DataCeilingConfigKey)
		for _, r := range set.CeilingRejected {
			fmt.Fprintf(&rejects, "#   %s\n", r)
		}
	}
	if len(set.Rejected) > 0 {
		fmt.Fprintf(&rejects, "# instance patterns REFUSED at stamp time (config %s:), not in force below:\n", OpsPatternsConfigKey)
		for _, r := range set.Rejected {
			fmt.Fprintf(&rejects, "#   %s\n", r)
		}
	}
	// CHECKS 0, 1 AND 2 REFUSE IN visGuardRefusal'S SHAPE, the one check 3
	// and the ceiling already render (ranger-base-xfo6d). They were older
	// than the helper — whose own doc called itself "check 3's refusal
	// shape" until this bead — and nothing but their age kept them
	// hand-written: the override branch, the two refusals.log lines, the
	// stamp footer and the override remedy stood in four copies, so a
	// change to any of those words was four edits, and this tree has paid
	// for that class of drift once already (ranger-base-4rbs).
	//
	// THEIR READERS STAY INLINE, which is the difference that is real:
	// each arm scans a different staged set — '.beads/*.jsonl' here, a
	// --name-status listing in check 1, MarkdownPathspecs in check 2 —
	// where twoArmScan's reader takes no pathspec at all and scans every
	// staged file. Folding them onto it would mean a pathspec parameter
	// that exists for these two callers and is empty for its own, which
	// reads worse than three reader lines that say what they read.
	beadsRefusal := visGuardRefusal{
		badVar: "posse_bad",
		label:  "beads visibility guard",
		// See visGuardRefusal.overrideLabel: this arm's terminal line and
		// its log lines have never agreed, and the fold kept both words.
		overrideLabel: "visibility guard",
		logTail:       publicRepoLogTail,
		overrideWhat:  "ops-class content is going into a public repo's beads db",
		header:        "ops-class content in a public repo's beads db",
		rule:          VisibilityRule,
		matched:       "matched in the staged .beads/*.jsonl additions:",
		wayThrough:    VisibilityWayThrough,
	}
	docsRefusal := visGuardRefusal{
		badVar:       "posse_docs_bad",
		label:        "docs-genre allowlist",
		logTail:      publicRepoLogTail,
		overrideWhat: "a new docs/ file outside the allowlist is going into a public repo",
		header:       "a new docs/ file outside the public genre allowlist",
		rule:         DocsGenreRule,
		preMatched:   "today's allowlist: " + publicDocsGenrePattern(),
		matched:      "staged new file(s):",
		wayThrough:   DocsGenreWayThrough,
	}
	markdownRefusal := visGuardRefusal{
		badVar:       "posse_bad",
		label:        "markdown ops-content scan",
		logTail:      publicRepoLogTail,
		overrideWhat: "ops-class prose is going into a public repo",
		header:       "ops-class content in staged markdown in a public repo",
		rule:         OpsProseRule,
		matched:      "matched in the staged markdown additions:",
		wayThrough:   OpsProseWayThrough,
	}
	// THE CEILING RENDERS ABOVE THE STAMP GATE (ADR 0050 D2). The question
	// it asks — may this content exist in a local file here at all? — is not
	// about where the repo goes, so the stamp is not consulted: a private
	// repo runs it, a public repo runs it FIRST, so a line that trips both
	// the ceiling and a visibility list is refused with the stricter remedy.
	// The helpers ($posse_base, posse_check) are defined above the gate for
	// the same reason: both blocks read one definition. Nothing renders when
	// the ceiling list is empty, which is every instance that has not
	// configured one.
	return `
# ─── the beads visibility guard (rangerhq-hrz), extended by ADR 0024 D2 ───
# A bead belongs in a public repo's db only when any deployer of this
# software could have written it; everything describing ONE deployment goes
# in that instance's private db (NOTES.md, "Privacy model"). ADR 0024 D1
# extends the same test to every artifact, not only beads — which is what
# checks 1 and 2 below enforce. This is a pattern lint, not a boundary —
# same class as the allowlist. The boundary is the routing rule plus repo
# visibility; the lint exists so a mis-routed artifact is a refusal at
# commit time instead of a public one.
#
# The data ceiling (ADR 0050) sits ABOVE the visibility gate below and runs
# under every stamp: visibility says where content may go, the ceiling says
# whether it may exist in a local file here at all.
#
# The slot is prepare-commit-msg and not pre-commit for the reason the wall
# below documents: pre-commit is bd's own flush hook, reinstalled silently
# by bd, and a wall a third-party tool replaces on its next install is not
# a wall. This one also survives --no-verify.
` + rejects.String() + `posse_beads_visibility=` + shQuote(visibility) + `

# Compare against HEAD, or against the empty tree in a repo with no commit
# yet — a first commit is exactly when a db (or a docs tree) arrives whole.
# Shared by every check in both blocks below.
posse_base=$(git hash-object -t tree /dev/null 2>/dev/null)
if git rev-parse --verify -q HEAD >/dev/null 2>&1; then posse_base=HEAD; fi

# A function, not a 'while read' over a pipeline: the right side of a
# pipeline is a subshell and the assignment would not survive it — the
# rangerhq-kk6e lesson, which cost a push. Shared by every check below:
# each sets $posse_added and $posse_bad, then calls this over whichever
# list its scope gets — one Go slice per scope, one shell function.
#
# $3 IS THE DISCLOSURE SWITCH (ADR 0048 D2, ranger-base-8114t), and only a
# CONFIGURED pattern sets it — an instance visibility pattern, and every
# data-ceiling pattern (ADR 0050). A shipped OpsPattern carries public text
# — it is in this repo's own source — so showing a writer the string they
# tripped on costs nothing, and a refusal that names only a class is a
# puzzle. A configured pattern is the opposite: the value IS the thing the
# wall exists to keep out — one deployment's confidential vocabulary, or
# content that may not exist in a local file at all — and a refusal is read
# in a terminal, pasted onto a bead and quoted in a transcript. So for those
# the wall says WHICH class was hit and HOW OFTEN and nothing else; the
# words that tripped it stay in the staged tree of whoever wrote them, where
# they already are.
` + posseCheckFunc + dataCeilingCheck(set.Ceiling) + `
if [ "$posse_beads_visibility" = ` + shQuote(VisibilityPublic) + ` ]; then
  # ─── check 0: the beads db (rangerhq-hrz) ───────────────────────────────
  # ADDED lines only, and every .beads jsonl: the db and the deletion ledger
  # beside it (rangerhq-fuom), which holds whole bead records and inherits
  # the repo's visibility exactly as the db does. GIT_INDEX_FILE is
  # inherited, so this reads the same index the commit will.
  posse_added=$(git diff --cached -U0 ` + diffReaderShape + ` "$posse_base" -- '.beads/*.jsonl' 2>/dev/null |
    grep -a '^+' | grep -av '^+++')
  if [ -n "$posse_added" ]; then
    posse_bad=''
` + checks.String() + beadsRefusal.render("    ") + `  fi

  # ─── check 1: docs-genre allowlist (ADR 0024 D2) ────────────────────────
  # Staged NEW files under docs/ only — 'A' entries; a MODIFIED existing
  # file already cleared this the day it was added. name-status, not -z:
  # the tab-delimited form is what the cut below expects — a path carrying
  # a literal newline is the same residual constitutionGuardBody's -z form
  # already accepts elsewhere in this hook, just not paid for here.
  # --no-renames (ranger-base-60azj), the same flag and the same reason the
  # NOTES.md arm and the shared-index reader below carry it
  # (ranger-base-x9xbk, gates.go ~2134 — cited, not re-explained): rename
  # detection is ON by default and pairs a source and a destination that are
  # BOTH inside this 'docs/*' pathspec into ONE R100 entry, which '^A' never
  # matches. Without the flag 'git mv docs/adr/x.md docs/rca/x.md' committed
  # clean and the public tree gained the docs/rca/ ADR 0024 D1 says it must
  # never have. The asymmetry is what hid it: a source OUTSIDE docs/ is
  # hidden by the pathspec, git degrades the pair to an A, and the wall
  # fired correctly — only docs/ -> docs/ moves slipped. With the flag the
  # removal and the add are reported separately and the destination is an A
  # entry like any other new file (MEASURED, git 2.50.1).
  # core.quotePath=false, the same flag and the same residual as check 3's
  # path arm below (RESIDUAL, stated there — cited, not re-explained):
  # without it, a path carrying a non-ASCII byte comes back C-quoted, the
  # leading quote matches neither 'docs/*/*' nor cut's expectations, and
  # the genre split below falls to "(none)" for a path that plainly has one
  # (ranger-base-k2ohx — fail-closed either way, but the wrong diagnosis).
  posse_docs_hits=$(git -c core.quotePath=false diff --cached --name-status --no-renames "$posse_base" -- 'docs/*' 2>/dev/null | grep -E '^A[[:space:]]')
  if [ -n "$posse_docs_hits" ]; then
    posse_docs_bad=''
    posse_docs_ifs=$IFS
    IFS='
'
    for posse_docs_line in $posse_docs_hits; do
      posse_docs_path=$(printf '%s\n' "$posse_docs_line" | cut -f2-)
      case "$posse_docs_path" in
        docs/*/*)
          posse_docs_genre=${posse_docs_path#docs/}
          posse_docs_genre=${posse_docs_genre%%/*}
          ;;
        *)
          posse_docs_genre='(none — staged directly under docs/, no subdirectory)'
          ;;
      esac
      case "$posse_docs_genre" in
        ` + publicDocsGenrePattern() + `) ;;
        *)
          posse_docs_bad="$posse_docs_bad  $posse_docs_path    (genre: $posse_docs_genre)
"
          ;;
      esac
    done
    IFS=$posse_docs_ifs
` + docsRefusal.render("    ") + `  fi

  # ─── check 2: the SHIPPED OpsPatterns over staged markdown (0024 D2) ────
  # Every staged markdown file, any path — NOT code: the detector's own
  # source and tests are byte-identical to hits (the assembled plan-brand
  # names in visibility.go exist because of exactly this), and a wall
  # carrying an allowlist of its own files is a wall with a hole list.
  # The SHIPPED list only, since ADR 0048 D2: this instance's own config
  # patterns are never in source, so they are scanned by check 3 below over
  # every staged file and path instead — markdown included, which is
  # why they are not scanned twice here.
  # WHICH SPELLINGS is MarkdownPathspecs (visibility.go), one Go list
  # rendered here: git pathspec matching is case-sensitive, so the earlier
  # bare '*.md' never saw docs/adr/x.MD or x.markdown at all and one
  # character walked ops content into a public tree (ranger-base-4b1z4,
  # measured). ':(icase)' is git's own magic for it.
  posse_added=$(git diff --cached -U0 ` + diffReaderShape + ` "$posse_base" -- ` + markdownPathspecArgs() + ` 2>/dev/null |
    grep -a '^+' | grep -av '^+++')
  if [ -n "$posse_added" ]; then
    posse_bad=''
` + shippedChecks.String() + markdownRefusal.render("    ") + `  fi
` + identityGuardCheck(identity, set.Extra, vulnPrivateSource()) + vulnPrivateContentCheck() + `fi
`
}

// vulnPrivateChecks is check 4's judge, rendered once for its content arm
// and its message arm (vulnPrivateSource) alike: it pipes whichever text the
// caller already scanned into $posse_added — the staged additions,
// or the cleaned commit message messageArm already computed — through the
// posse binary and folds any hit into $posse_bad,
// posse_check's own idiom (empty output is a clean scan). See
// vulnprivate.go's header comment for why the judge is a Go subprocess and
// never bd queried directly from this shell (ADR 0068's lockout lesson: bd's
// own timeout is a Go-level mechanism this POSIX sh has no portable,
// orphan-free way to reproduce). Resolved fresh at COMMIT time, unlike the
// identity literals above: there is nothing here to freeze at install time
// — an id's open/closed status is exactly the live fact a render-time stamp
// cannot hold.
//
// IT STILL FAILS OPEN AND IT NO LONGER DOES SO SILENTLY (ranger-base-hegka,
// pre-existing since ranger-base-ihp7y introduced check 4). Absent `posse` on
// PATH, or with a posse that answers nonzero and prints nothing, the arm is
// skipped — the same fail-open answer as an unreachable bd, because the
// committer has no more of a remedy for a missing binary than for an
// unreachable store — but it SAYS it was skipped (posse_vp_skipped). Before
// that it did not: stderr was discarded and the exit code was never read, so
// an empty stdout from a failure and an empty stdout from a clean scan were
// the same zero bytes and the same exit 0. "Found nothing" and "could not
// look" are different facts, this arm fails toward letting a disclosure land,
// and g1jqt's principle for the refusals — an unreadable answer is said and
// never dropped — is the same principle here. The three cases are told apart
// by the judge's exit code, which this is the first shell to read: a hit is
// nonzero WITH stdout, a clean scan is zero with none, a failure to look is
// nonzero with none (posse_vp_skipped's doc, cmd/posse/main.go).
//
// THE ONE THING THAT DIFFERS BETWEEN THE TWO ARMS IS `arm` (ranger-base-gi6ge,
// escaped from ranger-base-ckcly finding 1). The content arm's $posse_added is
// `git diff --cached -U0 … | grep -a '^+'`, so every line of it carries a
// unified-diff marker; the message arm's is the commit message, whose lines
// carry nothing. A `+` is also a markdown bullet, and at column 0 the two are
// the same byte — so the judge has to be TOLD, and `--message` is how. It is
// the message arm that spells the flag and the content arm that spells
// nothing: see VulnPrivateArm (vulnprivate.go) for why the zero goes that way
// round and not the other, which is about an installed hook older than the
// posse on PATH.
func vulnPrivateChecks(arm string) func(indent string) string {
	return func(indent string) string {
		return indent + `if command -v posse >/dev/null 2>&1; then
` + indent + `  posse_vp_hit=$(printf '%s' "$posse_added" | posse gates vuln-private-scan` + arm + ` 2>/dev/null)
` + indent + `  posse_vp_rc=$?
` + indent + `  if [ -n "$posse_vp_hit" ]; then
` + indent + `    posse_bad="$posse_bad$posse_vp_hit"
` + indent + `  elif [ "$posse_vp_rc" -ne 0 ]; then
` + indent + `    posse_vp_skipped "posse gates vuln-private-scan exited $posse_vp_rc and printed nothing"
` + indent + `  fi
` + indent + `else
` + indent + `  posse_vp_skipped "no posse on PATH"
` + indent + `fi
`
	}
}

// vulnPrivateSource is check 4's visScanSource (ADR 0024 D2 check 4,
// ranger-base-ihp7y, from the operator ruling on ranger-base-lcuec):
// AGENTS.md "Landing the plane" says a residual still open under a
// `vuln-private` bead is named by bead id and nothing else, until that
// residual's own fix lands. Its message half is passed to
// identityGuardCheck as an extraMessage source, so it shares check 3's
// reader rather than opening a second one (checkThreeMessageHead's own
// comment says why); it carries no content or path refusal of its own —
// vulnPrivateContentCheck renders the content arm by hand, over every staged
// path but the beads jsonl and with no path arm at all.
func vulnPrivateSource() visScanSource {
	return visScanSource{
		// --message: this arm's text is the commit message, whose lines carry
		// no unified-diff marker (vulnPrivateChecks, ranger-base-gi6ge).
		checks: vulnPrivateChecks(" --message"),
		message: visGuardRefusal{
			badVar:       "posse_bad",
			label:        "vuln-private residual scan",
			logTail:      "(public repo, commit message)",
			overrideAt:   " (commit message)",
			overrideWhat: "an open vuln-private bead id is named with more than its id in a public repo",
			header:       "an open vuln-private residual named with more than its bead id in the commit MESSAGE",
			rule:         VulnPrivateRule,
			matched:      commitMessageMatched,
			wayThrough:   VulnPrivateMessageWayThrough,
		},
	}
}

// vulnPrivateContentCheck renders check 4's content arm: EVERY staged path
// except the beads jsonl (vulnPrivateContentPathspec). No path arm (unlike
// check 3): a vuln-private id in a FILENAME names nothing about the shape
// this check judges, and bd stages no new path that could carry one.
//
// IT USED TO BE THE MARKDOWN PATHSPECS ALONE (check 2's set), and that was
// ranger-base-cq3vi finding F2: an open vuln-private id described in a `.go`
// comment, or in a string the binary PRINTS, was outside everything this
// arm could see — which is how ranger-base-a8qfg's residual sites cleared
// this gate twice and were held only at the push gate. A public repo's
// source is exactly as public as its markdown, and check 2's reason for
// staying narrow (the detector's own source is byte-identical to its
// hits) does not apply here: what this check matches is a LIVE open id,
// which no test fixture or detector source spells.
func vulnPrivateContentCheck() string {
	refusal := visGuardRefusal{
		badVar:       "posse_bad",
		label:        "vuln-private residual scan",
		logTail:      publicRepoLogTail,
		overrideWhat: "an open vuln-private bead id is named with more than its id in a public repo",
		header:       "an open vuln-private residual named with more than its bead id",
		rule:         VulnPrivateRule,
		matched:      "flagged:",
		wayThrough:   VulnPrivateWayThrough,
	}
	// No `--message`: this arm's lines each carry a unified-diff `+`, which
	// is the judge's own zero (VulnPrivateArm, ranger-base-gi6ge).
	checks := vulnPrivateChecks("")
	return `
  # ─── check 4: vuln-private residuals named with more than a bead id ────
  # AGENTS.md "Landing the plane" (operator ruling 2026-11-11,
  # ranger-base-lcuec): a residual still open under a vuln-private bead is
  # named by bead id and nothing else. Every staged path but the beads
  # jsonl — source and printed strings included (ranger-base-cq3vi); the
  # jsonl IS the bead's own record, flushed into every commit by bd.
  # The message half of this same
  # check runs above, inside check 3's message arm (identityGuardCheck's
  # extraMessage) — one reader for every source that scans the message.
  # The FILE HEADERS are KEPT here, alone among this hook's readers
  # (ranger-base-4og5l): they are the only file boundary left in a -U0
  # stream of added lines, and this arm's judge groups a line with the lines
  # that CONTINUE it, so without them a bare id at the end of one file's
  # "Not closed here" list was continued by the next file's added line.
  # vulnprivate.go's vulnPrivateUndiff blanks them — path and all — and a
  # blank line is what closes every open unit. Every other reader below
  # greps line by line and has nothing to group, so each keeps its own
  # 'grep -av' and this arm does not borrow its shape.
  # BOTH header lines, and the 'diff --git ' one is why this is not a
  # prefix test (ranger-base-pdcf6): an added line whose own text begins
  # '++' arrives here as '+++' and is indistinguishable from a '+++ b/'
  # header, so the judge reads a header by POSITION — a 'diff --git ' line,
  # which no added line can begin with because every added line carries the
  # '+', and the '+++ ' line immediately after it.
  posse_added=$(git diff --cached -U0 ` + diffReaderShape + ` "$posse_base" -- ` + vulnPrivateContentPathspec + ` 2>/dev/null |
    grep -a -e '^+' -e '^` + vulnPrivateDiffHeader + `')
  if [ -n "$posse_added" ]; then
    posse_bad=''
` + checks("    ") + refusal.render("    ") + `  fi
`
}

// visGuardRefusal is this hook's refusal shape, written once. It was built
// as check 3's — the CONTENT arm, the PATH arm and, since ranger-base-qk8i9,
// the MESSAGE arm, each for the derived identity literals and for the
// instance patterns ADR 0048 D2 moved into this scope — and the data ceiling
// took the same three (ADR 0050 D2). Since ranger-base-xfo6d the three arms
// that predate it render through it too: check 0 (the beads jsonl), check 1
// (the docs-genre allowlist) and check 2 (staged markdown), which had been
// hand-written copies of these words. Every call differs only in its words,
// and the words are the part a reader of a refusal needs to be right; the
// shape (override branch, one refusals.log line each way, exit 1) is the
// same wall every time.
//
// WHAT NEVER GOES IN: a pattern's VALUE. The header line and both
// refusals.log lines name the CLASS only — an instance pattern IS this
// deployment's confidential vocabulary (visibility.go, OpsPatternsConfigKey),
// and refusals.log is a file that outlives the terminal it printed to.
//
// Nor does the value ride $posse_bad, which is printed to the same terminal
// and gets pasted onto beads the same way (ranger-base-8114t, measured on
// this instance's own pattern): posse_check renders an instance pattern
// class-only, so the two INSTANCE refusals here carry a class, a hit count
// and — on the path arm — the staged path, which is the writer's own
// artifact and the only thing that says WHICH file. The two IDENTITY
// refusals keep ADR 0024 D2's shape, matched text included: a derived
// literal is the operator's own username or email, and the box it names is
// the box reading the refusal — and that stays true of the MESSAGE arm: the
// text it prints back is a message the same writer just typed, on the box
// the literal names.
type visGuardRefusal struct {
	badVar string // the shell variable this arm accumulated its hits in
	label  string // what refusals.log calls this scan
	// overrideLabel is what the OVERRIDDEN echo calls this scan on the
	// terminal when that is not what refusals.log calls it; "" — the zero,
	// and every arm but one — means label. It exists for check 0 alone,
	// whose terminal line has always said "visibility guard" where both of
	// its log lines say "beads visibility guard" (ranger-base-xfo6d folded
	// that arm onto this shape and kept its words, divergence included:
	// this field is a recorded accident, not a design, and the day the two
	// are reconciled it goes).
	overrideLabel string
	logTail       string // what follows the label on the refusal's log line
	overrideAt    string // "" or " (staged path)", on the OVERRIDDEN log line
	overrideWhat  string // the clause after the em dash in the override echo
	header        string // the refusal's first line, after "refused by posse gate: "
	rule          string // the rule it names — a refusal that names no rule is a regex saying no
	// preMatched is an optional line between the rule and the matched
	// introducer; "" — every arm but check 1 — renders nothing. Check 1's
	// rule names an allowlist that is a rendered constant, so its refusal
	// prints today's list rather than sending the writer to find it.
	preMatched string
	matched    string // the line that introduces the matched text
	wayThrough string
	// keptModeVar is "" or the name of the shell variable messageArm sets to
	// the live template-KEEPING cleanup mode (ranger-base-b21e0). Non-empty
	// on the MESSAGE refusals alone, because that variable exists only inside
	// messageArm and because it is only the message the mode decides the read
	// of; the content and path arms read a diff and a listing and no cleanup
	// mode touches either. When it is set the refusal appends
	// MessageKeptTemplateNote after its remedy — and only when the variable
	// is non-empty AT HOOK TIME, which is the mode being one of the three
	// AND git being about to append a template.
	keptModeVar string
	// footer is the two lines after the remedy that say what this wall
	// was stamped with. Empty means visPublicFooter — the stamp line the
	// gated checks have always printed; the ceiling, which runs under every
	// stamp, prints its own (ADR 0050 D2).
	footer [2]string
}

// visPublicFooter is what every check INSIDE the visibility gate says
// about the stamp it ran under: it is only ever reached when the repo is
// stamped public.
var visPublicFooter = [2]string{
	"this repo's beads db is marked: public (stamped by posse gates install-hooks",
	"from config beads_visibility:; an unmarked repo is treated as public)",
}

// render is the refusal at base indentation ind — the indent of its own
// `if`. Check 3 renders inside the visibility gate (ind is four spaces);
// the data ceiling renders above it (two).
//
// posse_judged_by goes after the stamp lines and BEFORE the override, with
// the rest of the provenance it belongs to and never last: the override is
// the only line here anyone can act on, and a reader who stops at the bottom
// of a refusal should land on it (hookJudgeFunc, ranger-base-g1jqt).
func (r visGuardRefusal) render(ind string) string {
	footer := r.footer
	if footer == [2]string{} {
		footer = visPublicFooter
	}
	ovLabel := r.overrideLabel
	if ovLabel == "" {
		ovLabel = r.label
	}
	i1, i2, i3 := ind+"  ", ind+"    ", ind+"      "
	return ind + `if [ -n "$` + r.badVar + `" ]; then
` + i1 + `if [ "${` + VisibilityOverrideEnv + `:-}" = ` + shQuote(VisibilityOverrideValue) + ` ]; then
` + i2 + `echo "posse gate: ` + ovLabel + ` OVERRIDDEN by ` + VisibilityOverrideEnv + ` — ` + r.overrideWhat + `" >&2
` + i2 + `if [ -n "$RHQ_GATES_DIR" ]; then
` + i3 + `echo "$(posse_stamp) ` + r.label + ` OVERRIDDEN [prepare-commit-msg hook]` + r.overrideAt + `" >> "$RHQ_GATES_DIR/refusals.log" 2>/dev/null
` + i2 + `fi
` + i1 + `else
` + i2 + `{
` + i3 + `echo "refused by posse gate: ` + r.header + ` — prepare-commit-msg hook, session ${RHQ_PERSONA:-?}"
` + i3 + `echo ` + shQuote(r.rule) + `
` + r.preMatchedLine(i3) + i3 + `echo "` + r.matched + `"
` + i3 + `posse_matched_block "$` + r.badVar + `"
` + i3 + `echo ` + shQuote(r.wayThrough) + `
` + r.keptModeNote(i3) + i3 + `echo "  ` + footer[0] + `"
` + i3 + `echo "  ` + footer[1] + `"
` + i3 + `posse_judged_by
` + i3 + `echo "  override, operator-typed, never passed by dispatch:"
` + i3 + `echo "    ` + VisibilityOverrideEnv + `=` + VisibilityOverrideValue + ` git commit -F - -- <paths>"
` + i2 + `} >&2
` + i2 + `if [ -n "$RHQ_GATES_DIR" ]; then
` + i3 + `echo "$(posse_stamp) ` + r.label + ` [prepare-commit-msg hook] ` + r.logTail + `" >> "$RHQ_GATES_DIR/refusals.log" 2>/dev/null
` + i2 + `fi
` + i2 + `exit 1
` + i1 + `fi
` + ind + `fi
`
}

// preMatchedLine is preMatched as its own echo at the echo indent ind, or
// "" for a refusal that has none — which is every arm but check 1. It
// renders between the rule and the matched introducer because that is where
// it reads: the rule says a genre must be allowlisted, this says which
// genres are on today's list, and then the refusal names what was staged.
func (r visGuardRefusal) preMatchedLine(ind string) string {
	if r.preMatched == "" {
		return ""
	}
	return ind + `echo "` + r.preMatched + `"` + "\n"
}

// keptModeNote is the mode clause of the remedy, at the echo indent ind, or
// "" for a refusal that has no kept-mode variable (every content and path
// arm). It renders INSIDE the refusal's `{ ... } >&2` group and between the
// remedy and the stamp lines, because it modifies the remedy: a writer who
// reads "rewrite the commit message" and stops there has been told to do
// something that may not be doable.
//
// The mode is printed from the variable rather than baked in — one hook file
// serves whatever ~/.gitconfig says today, and the whole point of the note is
// to name the setting the writer did not know was live. The "scissors" test is
// a branch rather than a case in the note itself because that mode puts git's
// block on the far side of its cut line, which the read stops at
// (ranger-base-xfgcn): verbatim and whitespace scan git's block and LAND it
// (MessageKeptTemplateNote + MessageKeptLandsNote, so the writer knows which
// lines the wall could have read and that the wall is not in their way),
// scissors scans neither (MessageScissorsNote, which says what IS above the
// cut and therefore what tripped this). Both paragraphs are about the same
// bytes, so under scissors they are replaced rather than added to.
func (r visGuardRefusal) keptModeNote(ind string) string {
	if r.keptModeVar == "" {
		return ""
	}
	v := "$" + r.keptModeVar
	return ind + `if [ -n "` + v + `" ]; then
` + ind + `  echo "git's cleanup mode here is \"` + v + `\" (` + v + `_from), and it decided this read:"
` + ind + `  if [ "` + v + `" = scissors ]; then
` + ind + `    echo ` + shQuote(MessageScissorsNote) + `
` + ind + `  else
` + ind + `    echo ` + shQuote(MessageKeptTemplateNote) + `
` + ind + `    echo ` + shQuote(MessageKeptLandsNote) + `
` + ind + `  fi
` + ind + `fi
`
}

// The sets of words the two-arm scans refuse in. Named rather than inlined
// so the SOURCES are visibly parallel: the same two arms, the same
// override, the same log shape, a different rule and a different remedy —
// which is the whole content of ADR 0048 D2, and of ADR 0050 D2 again one
// block up.
const (
	identityScanLabel    = "identity literal scan"
	guardValueScanLabel  = "guard value scan"
	instanceScanLabel    = "instance pattern scan"
	crewScanLabel        = "crew name scan"
	dataCeilingScanLabel = "data ceiling scan"
	stagedPathMatched    = "matched in the staged added path(s) — the FILENAME, not its content:"
	stagedLineMatched    = "matched in the staged additions:"
	commitMessageMatched = "matched in the commit message:"

	// publicRepoLogTail is what checks 0, 1 and 2 write after the label on
	// their refusals.log line. They are the three arms that run ONLY inside
	// the posse_beads_visibility gate, so the stamp is not a variable for
	// them the way it is for the ceiling (dataCeilingStampTail): reaching
	// the line at all is the proof.
	publicRepoLogTail = "(public repo)"
)

// dataCeilingStampTail is what the ceiling's refusals.log lines carry after
// the label: the stamp the scan ran under, so a reader can tell a
// private-repo ceiling hit from a public-repo one without opening the hook
// (ADR 0050 D2). It is the shell variable, not the render-time value —
// expanded inside the hook's own double-quoted echo, so the log line says
// what the FILE was stamped with, which is the same thing.
const dataCeilingStampTail = "stamp: $posse_beads_visibility"

// visScanSource is one list the scan runs: how its checks render at an
// indent, the accumulator its path arm folds into, and the three refusals —
// content, path, message — it speaks in. The first two are twoArmScan's;
// the third is messageArm's, and a source whose wall does not scan the
// message leaves it zero (nothing in this file does today — both walls
// scan all three since ranger-base-o2v6n and ranger-base-qk8i9).
type visScanSource struct {
	checks  func(indent string) string
	pathVar string
	content visGuardRefusal
	path    visGuardRefusal
	message visGuardRefusal
	// pathSkip narrows this source's PATH arm to the paths its own rule
	// reaches, and nil — the zero — is "every staged path", which is what
	// three of the four sources want. It renders inside the per-path loop,
	// ahead of this source's checks, and sets $posse_skip; the source's
	// block then runs only for a path the filter leaves standing. Per
	// SOURCE and not per scan, because the exemption belongs to one rule:
	// the crew names reach only the trees ADR 0012 D6 puts inside App.A 5
	// (crewPathSkip), while an operator identity literal in the same path
	// is refused exactly as it always was.
	pathSkip func(indent string) string
}

// twoArmScan renders the shape ranger-base-uzgkz built for check 3 and ADR
// 0050 D2 reuses for the ceiling, ONCE: the ADDED lines of every staged
// file, then the ADDED staged paths, each source accumulating into its
// own variable and refusing in its own words. ind is the base indentation
// of the block (check 3 sits inside the visibility gate; the ceiling sits
// above it); title names the block in the second arm's banner; head is the
// first arm's own comment, already rendered at ind.
//
// contentPathspec narrows the FIRST arm's reader, and "" — check 3's, and
// every scan's until ADR 0068 — is "every staged path". The ceiling passes
// an exclusion (ceilingRefusePathspec) because its content arm is the arm
// that REFUSES and `.beads/*.jsonl` is the one subject whose refusal has no
// remedy the committer can perform (ADR 0068 D1); the reporting reader over
// that same file is dataCeilingReport, a separate `git diff` and not a
// third arm here, because it does not refuse and so shares neither the
// override branch nor the exit. The PATH arm is deliberately untouched: a
// path is the committer's own, and bd stages no new path.
//
// TWO SOURCES, ONE SCAN, TWO REFUSALS — the rule for check 3 and the
// reason this is a list: every source runs over the SAME $posse_added and
// the same per-path loop — one `git diff`, one listing — but each
// accumulates into its own variable and refuses in its own words. Merging
// them would be shorter and would tell a writer that an instance codename
// in a comment is "an operator identity literal", which is a refusal that
// names the wrong rule and sends them to the wrong remedy.
//
// checks() is rendered at two indents rather than once into a variable
// because the path arm needs it INSIDE a loop: posse_check accumulates the
// class and the matched text but not the subject, so the only way to name
// the offending path in the refusal — which is what distinguishes a path
// hit from a content hit for the reader — is to run the same matcher over
// one path at a time.
func twoArmScan(ind, title, head, contentPathspec string, sources []visScanSource) string {
	i1, i2 := ind+"  ", ind+"    "
	var content, loop, pathRefusals, pathInit strings.Builder
	for _, s := range sources {
		// A source may sit out an arm, and one does: the crew names are
		// PATHS ONLY (ranger-base-cdxpf, IdentityLiteral.PathsOnly says
		// why). An absent arm is an absent refusal — the zero
		// visGuardRefusal, whose badVar is "" — and skipping it here is
		// what keeps its checks from being rendered over a subject its
		// rule does not govern.
		if s.content.badVar != "" {
			content.WriteString(i1 + "posse_bad=''\n" + s.checks(i1) + s.content.render(i1))
		}
		// A source may govern a SUBSET of the staged paths (pathSkip), and
		// one does. The filter renders INSIDE the loop and ahead of this
		// source's own checks, so the listing, the loop and every other
		// source still see every path — what is narrowed is one rule's
		// reach, not the scan's.
		bi := i2
		if s.pathSkip != nil {
			loop.WriteString(s.pathSkip(i2) + i2 + `if [ -z "$posse_skip" ]; then` + "\n")
			bi = i2 + "  "
		}
		loop.WriteString(bi + "posse_bad=''\n" + s.checks(bi) + pathAccum(bi, s.pathVar))
		if s.pathSkip != nil {
			loop.WriteString(i2 + "fi\n")
		}
		pathRefusals.WriteString(s.path.render(i1))
		pathInit.WriteString(i1 + s.pathVar + "=''\n")
	}
	// No source scans content: no diff, and no `if` with an empty body —
	// which is not a shell program at all.
	contentArm := ""
	if content.Len() > 0 {
		contentArm = shComment(ind, `--text and grep -a, both load-bearing (ranger-base-h137b): git
classifies a text file carrying one NUL byte as BINARY and prints
"Binary files ... differ" for it, never a '+' line — so this reader
judged a markdown file with captured output appended to it, and said
nothing. --text restores the lines; -a stops grep collapsing the
NUL-bearing stream to "Binary file (standard input) matches". The
$(...) capture strips the NULs, so nothing downstream sees one.`) +
			ind + `posse_added=$(git diff --cached -U0 ` + diffReaderShape + ` "$posse_base"` + contentPathspecArgs(contentPathspec) + ` 2>/dev/null |
` + i1 + `grep -a '^+' | grep -av '^+++')
` + ind + `if [ -n "$posse_added" ]; then
` + content.String() + ind + `fi

`
	}
	return head + contentArm +
		shComment(ind, `─── `+title+`, second arm: the same patterns over ADDED staged PATHS ─────
Every flag below is load-bearing and measured (git 2.50.1):
  --no-renames  with move detection ON — git's default since 2.9 —
                --diff-filter=A prints NOTHING for a pure move, so the
                destination of a git mv is only an added ENTRY with the
                flag. Same flag, same reason, as the NOTES.md arm and the
                shared-index reader (ranger-base-x9xbk, gates.go ~2134,
                which explains it once) and as check 1.
  --diff-filter=A  added entries only: not deleted (a deletion carries a
                path away) and not modified (already in history, check
                1's precedent).
  core.quotePath=false  so a literal carrying a non-ASCII byte is matched
                raw rather than against git's octal-escaped spelling —
                the same reason constitutionGuardBody reads paths
                unquoted. RESIDUAL, stated: git still C-quotes a path
                holding a double quote, a backslash or a control byte
                whatever quotePath says (ranger-base-qg0k8), so such a
                path is matched in its escaped spelling here. It can only
                mis-match a literal that itself carries one of those
                bytes; none of the sources produces one.
-f and IFS=newline: the loop splits an unquoted expansion, so a path with
a glob character stays a path and a path with spaces stays one word —
the constitution arm's spelling, for the same reason. A path holding a
LITERAL newline splits into two subjects, which is check 1's accepted
residual and fail-safe here: each half is still scanned, and no derived
literal contains a newline, so the split can only over-match.`) +
		ind + `posse_ipaths=$(git -c core.quotePath=false diff --cached --name-only --no-renames --diff-filter=A "$posse_base" 2>/dev/null)
` + ind + `if [ -n "$posse_ipaths" ]; then
` + pathInit.String() + i1 + `set -f
` + i1 + `posse_iifs=$IFS
` + i1 + `IFS='
'
` + i1 + `for posse_ip in $posse_ipaths; do
` + i2 + `posse_added=$posse_ip
` + loop.String() + i1 + `done
` + i1 + `IFS=$posse_iifs
` + i1 + `set +f
` + pathRefusals.String() + ind + `fi
`
}

// shComment renders text as a shell comment block at ind, one `# ` per
// line — so a block that is rendered at two indents carries its prose once.
func shComment(ind, text string) string {
	var b strings.Builder
	for _, line := range strings.Split(text, "\n") {
		b.WriteString(ind + "# " + line + "\n")
	}
	return b.String()
}

// The two pathspecs ADR 0068 D1 splits the ceiling's CONTENT subject by.
// Both carry `:(top)` because a pathspec without it is resolved against the
// process's cwd, and the hook must not assume what that is. MEASURED
// 2026-10-08 (git 2.50.1) in a scratch repo with a classed line staged in
// both `docs/a.md` and `.beads/issues.jsonl`: read from the worktree root,
// `. ':(top,exclude).beads/*.jsonl'` and `':(top)' ':(top,exclude)...'` both
// give the docs line alone; read from `sub/deep`, the `.` form gives NOTHING
// AT ALL — `.` is the subdirectory, which holds no staged path — while the
// `:(top)` form is unchanged. The two differ only where the wall would fail
// OPEN, so the positive pathspec is `:(top)` and not `.`.
const (
	// ceilingRefusePathspec is the arm that still refuses: every staged
	// path EXCEPT the beads jsonl. Everything here is content a committer
	// can take out of the commit, which is what makes a refusal a gate.
	ceilingRefusePathspec = `':(top)' ':(top,exclude).beads/*.jsonl'`
	// ceilingReportPathspec is the arm that reports: the beads jsonl alone
	// — the db and the deletion ledger beside it (rangerhq-fuom), the same
	// two files check 0 reads. bd's pre-commit flushes and `git add`s this
	// file into EVERY commit's tree, including a path-limited commit that
	// named something else entirely (ADR 0068 Context), so a refusal here
	// refuses commits nobody is typing at and removes nothing.
	ceilingReportPathspec = `':(top).beads/*.jsonl'`
	// vulnPrivateContentPathspec is check 4's content arm (ranger-base-cq3vi):
	// every staged path but the beads jsonl, `:(top)` for the subdirectory
	// reason above. The jsonl is excluded because it IS the vuln-private
	// bead's own record — description and all — and bd flushes it into
	// every commit, so a refusal there removes nothing (ADR 0068 D1's
	// lesson, which check 4's fail-open already follows). Spelled
	// separately from ceilingRefusePathspec, which it equals today,
	// because the two are separate decisions.
	vulnPrivateContentPathspec = `':(top)' ':(top,exclude).beads/*.jsonl'`
)

// contentPathspecArgs is twoArmScan's content-arm pathspec rendered as the
// operands of its `git diff`, or "" for a scan that reads every staged path.
// Already-quoted spellings in, because a pathspec carrying `:(...)` has to
// reach git past the shell with its parentheses intact — the same reason
// markdownPathspecArgs quotes check 2's (ranger-base-4b1z4).
func contentPathspecArgs(pathspec string) string {
	if pathspec == "" {
		return ""
	}
	return " -- " + pathspec
}

// dataCeilingReport renders the ceiling's SECOND content reader (ADR 0068
// D1): the same configured classes, class-only as always, over
// `.beads/*.jsonl` alone — and on a hit it REPORTS and continues. No
// override branch, no exit, and RHQ_VISIBILITY_OVERRIDE is not consulted:
// there is nothing to override, because nothing is being refused.
//
// WHY A REPORT AND NOT A WALL. A gate's bargain is that the committer who
// is refused can clear the refusal. For a bead record carrying ceiling
// content none of that holds: the content is already in the db, the jsonl
// is already written, `bd comments` has no edit and no delete, and bd's own
// pre-commit re-exports and re-stages the file into every later commit —
// so from the moment the record is written the line WILL enter history, and
// the refusal decides only who types the override first. MEASURED once on
// the work box (github.com/ranger360ai/posse/issues/1): ONE such record
// refused every commit in the repo — persona memory landings at reap, the
// loop's queue commit, the operator's own — until an override committed it.
// A refusal with no remedy keeps nothing out, so reporting lets nothing in
// that was kept out before (ADR 0068, "What this is not").
//
// WHY IT IS NOT SILENT. Excluding the file from the ceiling with a pathspec
// alone is one token cheaper and tells the operator nothing: nobody learns
// the record exists, nobody is sent to freeze it, and ADR 0050's trigger for
// the write-time layer — a line in refusals.log — never fires. The report is
// the difference between a hole and a decision (ADR 0068, Alternatives).
//
// WHAT IT PRINTS. The class and the hit count, from the same class-only
// posse_check every other ceiling arm calls, and then the `"id"` of each
// matching record. The id is the one thing about a record above the ceiling
// that a refusal may print (ADR 0050 Context: the system of record's id is
// the sanctioned citation), and it is exactly what the remedy needs — every
// one of D2's three steps takes an id. The matched TEXT is never printed,
// here least of all: a report is itself a local file.
//
// A matching line with no `"id"` field — a jsonl this instance did not
// write, a record shape bd has not got — makes the sed print nothing, and
// the block says so rather than printing an empty list and looking like it
// found a record it could not name.
func dataCeilingReport(ceiling []OpsPattern) string {
	if len(ceiling) == 0 {
		return ""
	}
	var checks, eres strings.Builder
	for _, p := range ceiling {
		checks.WriteString(opsCheckCall("  ", p.Class, p.ERE, true))
		// One -e per class rather than a `|`-joined ERE: the values are the
		// operator's own and joining them would rewrite them. grep reads
		// the union, which is exactly the set of lines posse_check counted.
		eres.WriteString(" -e " + shQuote(p.ERE))
	}
	return "\n" + shComment("", `─── the data ceiling, REPORTING reader: .beads/*.jsonl (ADR 0068 D1) ──
Same classes, same matcher, same class-only disclosure as the refusing
reader above — and a different exit: this one says what it found and
CONTINUES. bd's pre-commit flushes the beads db to this file and git-adds
it into every commit's tree, so the line is in the commit whatever the
committer named, and no `+"`bd`"+` verb can take it back out. A wall whose
remedy the committer cannot perform is a lockout and not a gate, and it
locked the whole repo once (ADR 0068, issue #1).
The REFUSING reader excludes this file; this one is the only reader of it,
so the classes are scanned exactly once either way. Check 0 below still
refuses over these same two files for the VISIBILITY classes, in a public
repo only — unchanged by ADR 0068, which is about the ceiling's remedy and
not about check 0's (ADR 0068 Consequences names the deferral).`) +
		`posse_added=$(git diff --cached -U0 ` + diffReaderShape + ` "$posse_base" -- ` + ceilingReportPathspec + ` 2>/dev/null |
  grep -a '^+' | grep -av '^+++')
if [ -n "$posse_added" ]; then
  posse_bad=''
` + checks.String() + `  if [ -n "$posse_bad" ]; then
    posse_dcids=$(printf '%s\n' "$posse_added" |
      grep -aE` + eres.String() + ` 2>/dev/null |
      sed -n 's/.*"id":"\([^"]*\)".*/\1/p' | sort -u)
    {
      echo "posse gate: ` + dataCeilingScanLabel + ` REPORTED: ` + dataCeilingReportHeader + ` — prepare-commit-msg hook, session ${RHQ_PERSONA:-?}"
      echo ` + shQuote(DataCeilingRule) + `
      echo "` + ceilingReportMatched + `"
      posse_matched_block "$posse_bad"
      if [ -n "$posse_dcids" ]; then
        echo "  record id(s) — the sanctioned citation, and what every step below takes:"
        printf '%s\n' "$posse_dcids" | sed 's/^/    /'
      else
        echo ` + shQuote(ceilingReportNoID) + `
      fi
      echo ` + shQuote(DataCeilingReportedWhy) + `
      echo ` + shQuote(DataCeilingFreezeRemedy) + `
      echo "  ` + ceilingFooter[0] + `"
      echo "  ` + ceilingFooter[1] + `"
    } >&2
    if [ -n "$RHQ_GATES_DIR" ]; then
      echo "$(posse_stamp) ` + dataCeilingScanLabel + ` REPORTED [prepare-commit-msg hook] (` + dataCeilingStampTail + `, beads jsonl)" >> "$RHQ_GATES_DIR/refusals.log" 2>/dev/null
    fi
  fi
fi
`
}

// ceilingReportMatched introduces the class/count block of a REPORT, where
// stagedLineMatched introduces a refusal's. Its own words because the
// subject is narrower than "the staged additions" and the reader has to
// know which file this is about: the one they did not name.
const ceilingReportMatched = "reported in the staged additions to .beads/*.jsonl (the beads db and its deletion ledger):"

// ceilingReportNoID is what the block says instead of an id list when the
// matching line carries no `"id"` field at all.
const ceilingReportNoID = `  record id(s): none — no "id" field on the matching line(s), so this report
  cannot name the record. The content is still above the ceiling: grep your
  own staged .beads/*.jsonl for what the class names and freeze the record
  it belongs to.`

// dataCeilingReportHeader is the clause after "REPORTED:" on the report's first
// line — what happened, in the same voice the refusals use for their own.
const dataCeilingReportHeader = "data-ceiling content in a staged .beads/*.jsonl record"

// ceilingFooter is the two stamp lines every ceiling arm prints, refusals
// and the report alike: the wall runs under every stamp, so it names the
// one this repo carries rather than asserting "public" (ADR 0050 D2).
var ceilingFooter = [2]string{
	"this wall runs under every visibility stamp — this repo's beads db is stamped: $posse_beads_visibility",
	"(stamped by posse gates install-hooks from config beads_visibility:; the ceiling did not read it)",
}

// dataCeilingCheck renders the data ceiling's block (ADR 0050 D2): this
// instance's config data_ceiling_patterns: over the ADDED lines of every
// staged file, the ADDED staged paths, and every line of the commit
// MESSAGE — check 3's three subjects, through the same two renderers (the
// ceiling's message arm since ADR 0050 D2 as amended 2026-09-03,
// ranger-base-pqlxr; check 3's since ranger-base-1nbtn; ceilingMessageHead
// below carries the reasons). All three ABOVE the visibility gate, so they
// run whatever the repo's stamp, where check 3's three run inside it: same
// subjects, different gate and different remedy, which is why the ceiling
// refuses first.
// "" when the list is empty: an instance that configured no ceiling pays
// for no diff and for no read of the message file.
//
// ALWAYS class-only, and not as a courtesy: a refusal is itself a local
// file — the terminal, the transcript, the pane capture, refusals.log —
// and a ceiling refusal that printed the matched text would breach the
// ceiling by the wall's own hand (ADR 0050 Context). Its words are its own:
// the rule says the content may not exist here, the remedy says remove the
// paste and keep the cite (there is no private db to re-file into), and
// the footer names the stamp this repo carries rather than asserting
// "public", because the block did not read it.
func dataCeilingCheck(ceiling []OpsPattern) string {
	if len(ceiling) == 0 {
		return ""
	}
	checks := func(indent string) string {
		var b strings.Builder
		for _, p := range ceiling {
			b.WriteString(opsCheckCall(indent, p.Class, p.ERE, true))
		}
		return b.String()
	}
	footer := ceilingFooter
	src := visScanSource{
		checks:  checks,
		pathVar: "posse_dbad",
		content: visGuardRefusal{
			badVar:       "posse_bad",
			label:        dataCeilingScanLabel,
			logTail:      "(" + dataCeilingStampTail + ")",
			overrideAt:   " (" + dataCeilingStampTail + ")",
			overrideWhat: "content above this instance's data ceiling is going into a local file",
			header:       "data-ceiling content in a staged file",
			rule:         DataCeilingRule,
			matched:      stagedLineMatched,
			wayThrough:   DataCeilingWayThrough,
			footer:       footer,
		},
		path: visGuardRefusal{
			badVar:       "posse_dbad",
			label:        dataCeilingScanLabel,
			logTail:      "(" + dataCeilingStampTail + ", staged path)",
			overrideAt:   " (" + dataCeilingStampTail + ", staged path)",
			overrideWhat: "content above this instance's data ceiling is going into a local file in a staged PATH",
			header:       "data-ceiling content in a staged PATH",
			rule:         DataCeilingRule,
			matched:      stagedPathMatched,
			wayThrough:   DataCeilingWayThrough,
			footer:       footer,
		},
	}
	head := "\n" + shComment("", `─── the data ceiling (ADR 0050): this instance's `+DataCeilingConfigKey+`: ────
Runs under EVERY visibility stamp — it sits above the posse_beads_visibility
gate on purpose. A visibility pattern asks whether content may be PUBLIC and
is inert in a repo stamped private; a ceiling pattern asks whether content
may exist in a local file on this instance AT ALL — a restricted-tier
banner, a restricted system's hostname, its export file-name shape — and
the answer does not depend on where the repo goes. The system of record's
id is the sanctioned citation; the content behind it is not.
THREE ARMS, and check 3 below scans the same three: ADDED lines of every
staged file (any path, code included), then ADDED staged paths, then every
line of the commit MESSAGE, which this hook is already holding in "$1"
(the ceiling's arm since ADR 0050 D2 as amended 2026-09-03,
ranger-base-pqlxr; check 3's since ranger-base-1nbtn). Same matcher, same
override, class-only ALWAYS: a refusal is itself a local file.
What separates the two walls is not the subject but the GATE and the
REMEDY: these three run here, above posse_beads_visibility, under every
stamp, where check 3's run inside it — so a repo stamped private runs
check 3 not at all and this block in full.
Refused FIRST so a line that trips both this list and a visibility list is
refused with the stricter remedy — there is no private db to re-file it in.`)
	msg := visGuardRefusal{
		badVar:       "posse_bad",
		label:        dataCeilingScanLabel,
		logTail:      "(" + dataCeilingStampTail + ", commit message)",
		overrideAt:   " (" + dataCeilingStampTail + ", commit message)",
		overrideWhat: "content above this instance's data ceiling is going into the commit MESSAGE",
		header:       "data-ceiling content in the commit MESSAGE",
		rule:         DataCeilingRule,
		matched:      commitMessageMatched,
		wayThrough:   DataCeilingMessageWayThrough,
		keptModeVar:  "posse_kept",
		footer:       footer,
	}
	src.message = msg
	// Order: the three arms that REFUSE, then the one that reports. A commit
	// that trips both prints the refusal and exits, and the report is never
	// reached — which is honest, because nothing landed and there is nothing
	// yet to freeze. The report's own `git diff` is the extra process ADR
	// 0068's Consequences priced (~0.1 s, ASSUMED from ADR 0050's 0.12 s
	// figure for the reader itself).
	return twoArmScan("", "the data ceiling", head, ceilingRefusePathspec, []visScanSource{src}) +
		messageArm("", ceilingMessageHead, []visScanSource{src}) +
		dataCeilingReport(ceiling)
}

// messageArm renders the THIRD arm both walls have: the commit MESSAGE,
// every line of it, as given (the ceiling's since ADR 0050 D2 as amended
// 2026-09-03, ranger-base-pqlxr; check 3's since ADR 0024 D2 / ADR 0048 D2
// as amended 2026-09-03, ranger-base-1nbtn, built in ranger-base-qk8i9).
// ONE reader of "$1" for both, for the reason twoArmScan is one function:
// the walls differ in their words and their gate, never in what they read.
// It renders AFTER the two-arm scan — the ceiling's above the visibility
// gate, check 3's inside it — so the order a reader gets is content, path,
// message, and the ceiling's three before the gate line.
//
// One `cat` per wall, not per source: the sources share $posse_added and
// each resets its own $posse_bad before its checks, exactly as the content
// arm does. head is the arm's own banner, already rendered at ind.
//
// WHY THE MESSAGE IS A SUBJECT AT ALL. D5 says the ceiling guards the durable,
// replicated copy and excludes the working tree, the transcript and the
// pane capture. A commit message is none of those: it lands in the commit
// object and replicates with the branch. It is also the most-quoted
// artifact in this shop — a persona's message cites the context it worked
// from, which is the paste shape exactly. MEASURED on ranger-base-zikpp: a
// ceiling-matching message committed clean while the same bytes in a staged
// file were refused.
//
// NO NEW GIT COMMAND, and no new dependency: the message file is $1 and
// `cat` is already this hook's (the MERGE_MSG compare in the shared-index
// arm reads the same file the same way).
//
// $1 SURVIVES THE CHAIN, and it is the one thing this arm needs that the
// other two do not: posse's own dispatcher runs `"$d/posse-<slot>" "$@"`
// (chainRender, and the note at gates.go ~2345 says so where the chain is
// built), so a chained install hands the member the same argv git
// handed the slot. RESIDUAL, stated: behind a FOREIGN dispatcher (INSTALL.md
// §9) this arm sees whatever that dispatcher passes on. A dispatcher that
// drops the argument leaves the arm reading nothing — it cannot refuse
// wrongly, only stay silent, which is the same failure shape the whole hook
// has when it is not installed at all.
//
// WHAT IS READ IS WHAT GIT WILL KEEP, and those are not the same bytes on
// every path (ranger-base-h3s6q finding 2; measured, git 2.50.1). Exactly one
// thing decides how the file is read, and it is git's CLEANUP MODE — the
// thing that decides whether git throws comment lines away before it writes
// the object. Nothing else here reads it, so the arm asks for it by name:
//
//	strip                       git removes every comment line. Read through
//	                            stripspace: the template is not the object.
//	verbatim, whitespace,       git removes no comment line — under
//	scissors                    "verbatim" not even its own template (MEASURED
//	                            below). Read WHOLE.
//	default, unset, absent      "default" is not a mode, it is "strip if the
//	                            message is edited, whitespace if not", and
//	                            GIT_EDITOR=: is the handle on edited-ness
//	                            ($posse_typed, ranger-base-mfryj, narrowed to
//	                            that one fact by ranger-base-r5j00): -m and -F
//	                            with no -e, `--amend --no-edit`, `-C`, and a
//	                            conflicted merge committed `--no-edit`, where
//	                            git KEEPS every '#'-leading line, so a pasted
//	                            markdown heading commits and the read is
//	                            whole; anything else — `-m -e`, a conflicted
//	                            `rebase --continue` — is the editor path, a
//	                            commit.template, a merge, a squash, an
//	                            --amend, where git has already written the
//	                            "On branch <name>" line, the status block
//	                            listing staged, unstaged and UNTRACKED paths
//	                            and a merge's "# Conflicts:" list, and strips
//	                            every one of them — read through stripspace.
//
// "$2" WAS THE WHOLE ANSWER UNTIL ranger-base-6y3z2 AND IT IS A PROXY, not
// the mode: it says whether git will EDIT the message, which picks the mode
// only while the mode is "default". Set commit.cleanup and the proxy breaks
// in both directions, MEASURED at the shell, git 2.50.1 (Apple Git-155):
//
//	verbatim + editor   git KEPT its whole template in the commit object —
//	                    the Please-enter paragraph, "On branch main", the
//	                    staged list and the UNTRACKED file list, one of which
//	                    is a file NAME. The arm read that file through
//	                    stripspace and stripped exactly those lines out of the
//	                    scan, so a class carried by a branch name, an
//	                    untracked path or a conflict list reached a PUBLIC
//	                    repo's commit object with no wall speaking. Fail-OPEN,
//	                    and reachable from ~/.gitconfig alone.
//	strip + -m          git stripped a '#'-leading line the arm had read whole
//	                    and refused over. Over-refusal, the cheap direction:
//	                    the writer clears it by rewriting.
//
// WHAT THE HOOK CAN AND CANNOT SEE OF THE MODE, measured in a hook that
// printed both: `git config --get commit.cleanup` answers for ~/.gitconfig,
// the repo config AND `git -c commit.cleanup=... commit` (git exports that
// one in GIT_CONFIG_PARAMETERS, and `git config` reads it back). It does not
// answer for `git commit --cleanup=...`: rc 1, empty, nothing in the
// environment carries it.
//
// SO FOR THE FLAG, THE MODE COMES FROM GIT'S OWN SENTENCE (ranger-base-cufvv,
// found by the verify under ranger-base-dgfax). Read as "default", the flag
// form was fail-OPEN on the editor path: `--cleanup=whitespace|verbatim` with
// an editor makes git KEEP its whole template while the arm stripped it, and
// a class carried by the branch name landed with no wall speaking
// (TestQACeilingMessageArmUnderACleanupFlagThatKeepsGitsTemplate). git says
// which mode is live in the template it writes before this hook runs:
// MEASURED 2026-11-15, git 2.56.0, LC_ALL=C, commit.cleanup unset, an editor
// open — no flag, `default` and `strip` write "... will be ignored, and an
// empty message aborts the commit."; `whitespace` and `verbatim` write
// "... will be kept; you may remove them yourself if you want to." and the
// object carried the whole template; `scissors` writes its cut line at the
// top with the whole template below it, and the object carried none of it.
// So when the arm would strip on the editor path and that "will be kept"
// line is in the file, the read is WHOLE.
//
// It was refused here once before, as "a localized sentence is the same kind
// of copy as the literal '#' rejected below and it drifts the same way". It
// does not drift the same way, and that is why it is taken now: the '#'
// literal decided what came OFF the scan, so its drift was a leak; this line
// only ever puts lines BACK. A writer who forges it reads their own commit
// whole (over-refusal, theirs alone); a git that rewords it, or a locale that
// translates it, reads the way this arm read before the line existed — no
// worse. It never moves a read toward strip, so `--cleanup=strip` under a
// configured keep mode stays the over-refusal it was.
//
// RESIDUALS of the flag, stated, both fail-OPEN and both the pre-fix read,
// not a new one: a non-English locale (the sentence is gettext'd; ASSUMED,
// no translated locale is installed on the measuring box), and
// `--cleanup=scissors` as a flag — git's own template is below its cut line
// and truncated (measured above), so it is not this hole, but a '#' line
// ABOVE that cut which git put there before the editor ran (a
// commit.template body, a -F file under -e) is kept by git and stripped
// here. The scissors cut is not licensed without the config for the
// ranger-base-d94zl reason below, and nothing else in the file says the
// mode: ranger-base-0wb2u.
//
// AN INVALID VALUE IS NOT THIS ARM'S PROBLEM: git rejects one outright
// ("fatal: Invalid cleanup mode nonsense", and the value is case-sensitive —
// "Verbatim" is fatal too), so the commit never reaches an object. Anything
// unrecognized here lands in the "default" row, which is where the arm was
// before this change.
//
// THE COST OF THE FAIL-CLOSED SIDE, stated because it is h3s6q's complaint
// wearing a config: under verbatim, whitespace or scissors the editor path
// now reads git's template again, so ONE untracked file whose name carries a
// class refuses those writers' editor commits before the editor opens. For
// verbatim and whitespace the bytes genuinely land and the refusal is true;
// under scissors the whole-file read also scans the block BELOW git's cut
// line, which git truncates, and that is over-refusal on top of over-refusal.
// Matching that cut line here would be a second copy of git's rule, so it is
// not matched.
//
// WHAT THE REFUSAL SAYS ABOUT IT (ranger-base-b21e0, the message half of the
// cost above). The verdict was already true; the REMEDY was not, because
// "rewrite the commit message" names a rewrite that has not happened yet when
// this hook runs before the editor opens. So the refusal now names the live
// mode and what actually clears it — take the class out of the repo, or
// leave commit.cleanup at its default — and says which side of the line the
// mode puts the writer on: verbatim and whitespace LAND the block
// (MessageKeptLandsNote), scissors puts it below a cut line this read now
// stops at, so under that mode git's block is neither scanned nor kept and
// the note says what IS above the cut instead (MessageScissorsNote, rewritten
// by ranger-base-xfgcn). It is
// keptModeNote below, driven by $posse_kept, which messageArm sets only when
// the config named one of the three AND the message is not a typed one
// ($posse_typed: git says it opens no editor): on -m/-F, `--amend
// --no-edit` and `-C` git appends no template and every line is one git
// commits as it stands, so the old remedy is doable exactly as written and
// the note stays quiet (ranger-base-r5j00: before it, `--amend --no-edit`
// under a configured mode fired a note about a template git never wrote). The
// `git commit -m ... -e` residual that used to be stated here (MEASURED, git
// 2.50.1: source "message", the Please-enter block in the file, and the
// whole block landed in the object under verbatim) is closed by the same
// $posse_typed: git exports GIT_EDITOR=: to this hook exactly when it opens
// no editor, so `-e` is no longer read as typed (ranger-base-mfryj, below).
//
// WHAT THE FULL-FILE READ COST, measured before the split: ONE untracked
// file whose NAME carried a ceiling class — never staged, never typed —
// refused every editor commit in the repo, with the remedy "rewrite the
// commit message", which cannot clear a hit that is not in the message. A
// branch named for a class did the same to every editor commit while the
// identical commit with -m landed: same content, opposite verdicts, decided
// by which commit form was typed. Nothing escaped — the direction is
// fail-closed — what it cost was a writer who cannot do what the refusal
// tells them.
//
// WHY THIS IS NOT `grep -v` OVER '^#'. The comment character is the writer's
// config (core.commentChar, core.commentString since git 2.45), so a literal
// '#' here is a second copy of git's rule and a copy is a thing that drifts.
// `git stripspace --strip-comments` reads the same config git does —
// measured with core.commentChar=';', where it strips a template a '^#'
// grep would have handed straight to the scan.
//
// THE ONE VALUE IT DOES NOT READ THE SAME WAY: `auto` (ranger-base-vzx2n,
// found verifying h3s6q's close). `auto` is not a character, it is a
// DECISION git makes per message — commit.c's adjust_comment_line_char picks
// a character that starts no line of the message it is about to write — and
// `git stripspace` has no message to decide against, so it answers with a
// plain '#'. MEASURED, git 2.50.1: with core.commentChar=auto over a body
// carrying a '#'-leading line, git wrote its own template in ';' and KEPT
// the '#' line, while stripspace kept the ';' template and STRIPPED the '#'
// line. The two readers part in both directions at once, and the second one
// is a fail-open in a wall whose whole subject is text that may not land.
//
// SO FOR `auto` THE CHARACTER COMES FROM THE FILE, NOT THE CONFIG. git has
// already made the choice by the time this hook runs — it writes its
// template before prepare-commit-msg (measured) — so the block it wrote is
// the answer, written down. What is looked for is the LAST line of "$1"
// that is a bare comment character on its own — one of commit.c's ten
// candidates and nothing else on the line (`#;@!$%^&|:`, read out of the
// git binary under test, not copied from memory). git's block always has
// such a line between its paragraphs, and the character on it is the
// character git chose. It is accepted when at least four lines of the file
// start with it — the smallest block measured was five, `merge --edit`'s;
// the plain editor commit's was eleven, `-v`'s fifteen and `--amend`'s
// seventeen. The read is then stripspace with THAT character, which
// stripspace does resolve.
//
// WHY THE BARE LINE AND NOT THE FILE'S LAST LINE (ranger-base-vl9g8, found
// verifying vzx2n's own fix). The first cut of this took the last line of
// "$1" and used its first character. That is git's block only when git's
// block is last, and under `commit -v` / commit.verbose=true it is not: git
// appends the scissors marker and then the staged DIFF, so "$1" ends in
// `+line`, no character is detected, and the whole file — git's status
// block, untracked filenames and all — went to the scan (the diff itself is
// off the read since ranger-base-xfgcn, below; the character detection is
// still the reason a `-v` file's block has to be found by something other
// than its last line). That is exactly
// h3s6q's over-refusal returning, one common flag away, with the remedy
// "rewrite the commit message" that clears none of it. A bare comment-char
// line cannot appear in a unified diff (every diff line carries a ' ', '+',
// '-', '@', '\' or a header word in column one), so taking the LAST one
// finds git's block under `-v` and without it alike, and a body line still
// loses to the block that comes after it. MEASURED, git 2.50.1, over five
// shapes of "$1": plain editor commit, `-v`, `--amend`, `merge --edit`, and
// commit.status=false.
//
// The last line of that grep is taken with `sed -n '$p'` and not with
// `tail -1`: the hooks may call only the commands scripts/cleanroom.sh names
// in HOOK_DEPS and probes on every distro, sed is already one of them, and
// TestHookDepsNamesEveryCommandTheRenderedHooksCall reds on a command that
// is not (it did, on `tail`).
//
// NO BLOCK, NO STRIP, and that is not a hedge — it is what git does. Under
// `auto` the character is chosen so that it starts no line of the message,
// so the ONLY lines git strips are the ones git itself appended. Where it
// appended none — commit.status=false, where "$1" is the commit.template
// body alone and git writes no block at all (measured), `--amend --no-edit`
// — git strips nothing of the body, the whole file is exactly what it will
// keep, and the whole file is what is read. Every way the detection can
// drift lands in that same read, which is the fail-CLOSED side.
//
// RESIDUAL, stated: a message with no block of git's that itself carries a
// bare '#', ';', '@' … line and four or more lines starting with that same
// character would be read as a block and stripped. That one is fail-OPEN,
// and it is the price of not carrying a second copy of
// adjust_comment_line_char here; the shape is not one a writer types by
// accident, and it is narrower than the hole it replaces, which needed only
// one '#'-leading line.
//
// EVERY PATH IS STILL SCANNED, and $2 still decides nothing about WHETHER:
// the hook distrusts it for the shared-index arm's exemptions (the table
// above says why — $2 is "message" mid-merge and for a clean revert alike).
// That is also what keeps --amend inside: git hands the hook HEAD's message
// there, so a message REUSED after the ceiling was configured is scanned.
//
// RESIDUAL, stated: `--amend --no-edit` and `-C` append no template and
// clean with "whitespace", so a '#'-leading line in the message being reused
// does land and this arm no longer reads it. That text is already in a
// commit object in this repo — the wall it had to pass is the commit that
// first wrote it — and refusing the amend would not take it back out.
//
// THE ONE PATH IT DOES NOT REACH, stated (ADR 0050 D5, and ADR 0024 D2 for
// check 3): a message typed in the EDITOR. prepare-commit-msg runs before
// the editor opens, so on that path the file holds git's template and
// whatever was already in it (a commit.template body, MERGE_MSG) and never a
// word the writer is about to type. The editor path is the operator's own
// hand, which is above both walls already; the second layer for it is a
// commit-msg hook, and the trigger for filing it is the first "commit
// message" line under either label in refusals.log.
//
// THE READ STOPS AT GIT'S CUT LINE (ranger-base-xfgcn, found verifying
// vl9g8's close, and the second half of the cost ranger-base-dgh7y named and
// was closed without). stripspace removes COMMENT lines; the diff
// `commit -v` appends below the scissors marker is not comment-prefixed, so
// it survived every strip and reached the scan whole. What that cost is not
// a longer status block: the sibling arm reads `git diff --cached -U0` —
// ADDED lines, zero context — while git writes that same diff with THREE
// lines of context, so this arm refused over an UNCHANGED line within three
// of a staged hunk, and over the REMOVAL of a classed line, which is the one
// remediation the ceiling's own refusal demands. Both under "rewrite the
// commit message", which clears neither. One config key the writer owns
// (commit.verbose=true) or one flag, with no intent.
//
// SO THE FILE IS CUT WHERE GIT CUTS IT, and only where git cuts it. git
// truncates at its cut line when the commit is verbose or when
// commit.cleanup is `scissors`, and writes that line in exactly those two
// cases. MEASURED, git 2.50.1: under commit.verbose=true the bytes below the
// line are gone from the object under EVERY cleanup mode — `verbatim` and
// `whitespace` included, which keep every byte above it — and under
// `scissors` git puts its whole status block below the line, so nothing it
// wrote is read there at all.
//
// `-v` IS A FLAG as well as a config key and a hook cannot see argv, so what
// is read is what git wrote into the file. The line matched is git's own:
// one comment prefix, one space, and the marker exactly as git spells it,
// never on a line beginning ' ', '+', '-', '@' or '\' — a unified diff
// cannot carry the marker in column one, so a staged file that contains one
// (the pins in verbosescissors_qa_test.go do) cannot move the cut. The FIRST
// such line wins because that is git's rule and not a guess at it: MEASURED,
// git 2.50.1, with the marker forged into a commit.template body under `-v`,
// git truncated at the FORGED line and its own diff went with it —
// wt_status_locate_end takes the first, and so does this.
//
// The marker is git's constant written down, which is the copy this file
// argues against everywhere else. It is taken on the terms the argument
// allows: if git ever respells it the match finds nothing, no cut is made,
// the read is the whole file again — the fail-CLOSED side, exactly where
// this arm was before — and the verbose pins go red saying so.
//
// AND IT IS LICENSED, because that line's presence is not by itself git's
// truncation: a commit.template body carrying the marker is NOT truncated
// under any other mode — the text below it landed in the object (MEASURED,
// git 2.50.1) — so cutting there unguarded takes exactly that text off the
// scan. The first licence is `commit.cleanup=scissors`, read from the
// config this arm has already asked for, and it stands. The second WAS a
// `diff --` line below the marker, "which only a verbose commit appends" —
// and that was a writer-typed shape (ranger-base-d94zl, found verifying
// xfgcn's close): nothing asked who wrote the file, a `diff --` line is four
// characters, and git keeps every byte below a marker it did not write. So
// `git commit -F msg -- path` with the marker at column one, one `diff --`
// line and a classed line under it landed the class in the object, read by
// nothing — the crew's own commit form, no config, no intent beyond typing
// the marker. Measured on the ceiling; check 3 renders through this same
// function and was open the same way.
//
// WHAT ONLY GIT CAN BE ASKED is the commit itself, not the file
// (ranger-base-gyrnp). Everything git writes below its cut line is two
// comment lines and the STAGED DIFF, and the staged diff is bytes the index
// already holds — the sibling arm's subject where they are additions, and a
// tree object's where they are context or removals. So the block below the
// marker is read MINUS the lines of `git diff --cached`, and whatever is
// left is message: under `-v` that is git's two comment lines, which the
// mode's read then strips or keeps exactly as it does the block above; from
// a writer it is every line they typed that the index does not carry, and a
// class there is refused as it was before the cut existed. Nothing here
// asks who wrote the file, because the file cannot say. A writer who pastes
// the staged diff itself under a forged marker has put nothing below it
// that is not in the index already; a writer who adds one line to that
// paste has put that line back on the scan.
//
// THE REFERENCE IS RENDERED THE WAY `-v` RENDERS IT, measured line-for-line
// against what git wrote into "$1" (git 2.50.1, inside the hook): `git diff
// --cached --no-color --no-ext-diff --no-relative <base>`, where <base> is
// $posse_base — HEAD, or the empty tree in a repo with no commit — except
// under `--amend`, where git diffs the index against HEAD^1 and so does this
// ("$2" is `commit` and "$3" is `HEAD` there; `-c <sha>` is `commit` with
// another "$3" and diffs against HEAD, measured). Only what `-v` itself
// pins is pinned: `-v` writes no color and runs no external diff (measured:
// diff.external set, and the block git wrote never called it), so those two
// are forced off; everything else — diff.context, diff.noprefix,
// diff.mnemonicPrefix, textconv (measured: `-v` honours it), rename
// detection — is read from the same config by both sides, because a pinned
// prefix would MISMATCH a writer whose config git itself honoured. No -U0
// and no --text: the sibling arm's shape is a different diff.
//
// AND EVERY WAY THE TWO CAN DISAGREE LANDS ON THE FAIL-CLOSED SIDE, which
// the guard's own defect showed to be the direction that must not be got
// wrong: a line git wrote that the reference does not carry is left on the
// scan, never taken off it. An empty reference — nothing staged, a base
// that does not resolve, `git diff` failing — matches nothing (measured,
// BSD and GNU grep both), so the whole block below the marker is read.
// status.renames set apart from diff.renames, `-vv` (git appends the
// UNSTAGED diff too, under i/ w/ prefixes, and the cached one under c/ i/),
// `-c HEAD` (read as an amend, diffed by git against HEAD), a root commit
// amended under `-v` (git diffs against the empty tree; HEAD^1 does not
// resolve and the arm falls back to that same tree): each leaves lines on
// the scan that git will throw away, which is the over-refusal xfgcn
// removed returning for that config and no other.
//
// THE SET DIFFERENCE IS grep's, because the hooks may call only what
// scripts/cleanroom.sh HOOK_DEPS names on every distro (no awk, no comm, no
// diff): the reference is the pattern list on stdin (-F, -x: whole lines,
// literally), "$1" is the subject, and the line numbers -n prints are what
// confine the subtraction to the block BELOW the cut — the writer's own
// lines above it are never subtracted, whatever they coincide with. The
// loop over those numbers runs inside the capture, so nothing is assigned
// on the right of a pipeline (the rangerhq-kk6e lesson, at the top of this
// hook).
//
// "$2" = "message" IS NOT "NO EDITOR" (ranger-base-mfryj). `-m`/`-F` with
// `-e`, and every conflicted `rebase --continue` or `cherry-pick --continue`
// (the sequencer commits with a message file AND an editor), hand the hook
// "message" while git writes its whole template into "$1" — "interactive
// rebase in progress", "Last command done" quoting other commits' subjects,
// "You are currently rebasing branch '<session branch>'" (whose name carries
// a bead id), "Changes to be committed" quoting PATHS — and then strips all
// of it, because default cleanup is "strip" whenever git edits. The arm read
// that file whole and refused text git was never going to commit: one seat
// abandoned a rebase over it (ranger-base-ujyjd). What git DOES tell the hook
// is whether it uses an editor: when it does not, it exports GIT_EDITOR=: to
// prepare-commit-msg (commit.c run_commit_hook), and only then is default
// cleanup "whitespace". MEASURED, git 2.56.0, hook printing "$2" and
// $GIT_EDITOR with GIT_EDITOR=true in the caller's environment: -m, -F,
// `--amend --no-edit` and a clean sequencer pick saw ":" and kept a '#'
// line; `-m -e`, `--amend`, a commit.template editor commit and a
// conflicted `rebase --continue` saw "true" and git stripped every '#' line.
// So the read is whole exactly when GIT_EDITOR is ":" ($posse_typed), which
// closes the `-m -e` residual stated above too.
//
// AND "$2" IS NO PART OF IT (ranger-base-r5j00). mfryj keyed $posse_typed on
// "$2" = "message" AND GIT_EDITOR=:, and the conjunct made it narrower than
// the fact it stands for: git's rule is `use_editor ? CLEANUP_ALL :
// CLEANUP_SPACE`, which does not read the message source at all. MEASURED
// 2026-11-14, git 2.56.0, commit.cleanup unset: `--amend --no-edit` and
// `-C <sha>` hand the hook "commit" and ":", a conflicted merge committed
// `--no-edit` hands it "merge" and ":", and in all three git KEPT the '#'
// lines while the arm stripped them unscanned — a merge's own `# Conflicts:`
// block, quoting the conflicted PATH, landed in the object with
// refusals.log empty. That was the leak direction
// (TestQAMessageArmReadsWholeEveryNoEditorCommitForm). GIT_EDITOR is the
// right fact for DEFAULT cleanup only, so it disagrees with git in two ways.
// A caller who exports GIT_EDITOR=: themselves and passes `-e`: git edits
// with a no-op editor and strips, the hook sees ":" and reads whole —
// over-refusal, the fail-closed side. And a mode passed as a FLAG, which
// config cannot see: `--cleanup=whitespace|verbatim|scissors` with an editor
// keeps lines this arm would strip, and `--cleanup=strip` with no editor
// strips lines it reads whole (ranger-base-cufvv's table). The keep half is
// read from git's own template sentence above; the strip half is
// over-refusal and stays.
//
// RESIDUALS, stated. Fail-CLOSED: `-v` as a FLAG on `-F`/`-m` — git
// truncates at a marker the writer typed (measured) and appends no diff,
// so the arm reads what git throws away; a core.commentChar of '-' or '+'
// hides git's cut line from the match (neither is one of commit.c's ten
// `auto` candidates); `--cleanup=strip` as a flag with no editor, which git
// strips and this reads whole; a marker forged ABOVE git's own under `-v` — git truncates at the
// first (measured, wt_status_locate_end takes the first) and the lines
// between the two are read here, because none of them is a line of the
// staged diff; and the drift cases above. Fail-OPEN, and bounded: a line
// below a forged marker that IS a line of the staged diff is not scanned
// even where git keeps it — a context or removed line carrying a class,
// which is content already in a tree object of this repo, the same bound
// `--amend --no-edit` states above; an ADDED line there is the sibling
// arm's subject and is refused by it. Also fail-OPEN: the two flag residuals
// stated under "FOR THE FLAG" above — a translated keep sentence, and a '#'
// line above git's cut under `--cleanup=scissors` as a flag.
func messageArm(ind, head string, sources []visScanSource) string {
	i1, i2, i3 := ind+"  ", ind+"    ", ind+"      "
	var body strings.Builder
	for _, s := range sources {
		// Absent arm, absent refusal — twoArmScan's rule, read over the
		// third subject: the crew names are PATHS ONLY, so they say
		// nothing about a message that names the persona who wrote it
		// (ranger-base-cdxpf).
		if s.message.badVar == "" {
			continue
		}
		body.WriteString(i2 + "posse_bad=''\n" + s.checks(i2) + s.message.render(i2))
	}
	if body.Len() == 0 {
		return ""
	}
	return head + ind + `if [ -f "${1:-}" ]; then
` + i1 + `posse_clean=$(git config --get commit.cleanup 2>/dev/null) || posse_clean=''
` + i1 + `posse_kept=''
` + i1 + `posse_kept_from='config commit.cleanup'
` + i1 + `posse_cut=$(grep -nE '^[^ +@\-][^ ]* ------------------------ >8 ------------------------$' "$1" 2>/dev/null | sed -n '1p' | cut -d: -f1)
` + i1 + `posse_rest=''
` + i1 + `if [ -n "$posse_cut" ] && [ "$posse_clean" != scissors ]; then
` + i2 + `posse_vbase=$posse_base
` + i2 + `if [ "${2:-}" = commit ] && [ "${3:-}" = HEAD ]; then
` + i3 + `posse_vbase=$(git rev-parse --verify -q 'HEAD^1' 2>/dev/null) || posse_vbase=$(git hash-object -t tree /dev/null 2>/dev/null)
` + i2 + `fi
` + i2 + `posse_rest=$(git diff --cached --no-color --no-ext-diff --no-relative "$posse_vbase" 2>/dev/null |
` + i3 + `grep -anvxFf - "$1" 2>/dev/null |
` + i3 + `while IFS= read -r posse_l; do
` + i3 + `  if [ "${posse_l%%:*}" -gt "$posse_cut" ]; then printf '%s\n' "${posse_l#*:}"; fi
` + i3 + `done)
` + i1 + `fi
` + i1 + `posse_typed=''
` + i1 + `if [ "${GIT_EDITOR-}" = : ]; then posse_typed=1; fi
` + i1 + `case "$posse_clean" in
` + i1 + `  strip) posse_clean=strip ;;
` + i1 + `  verbatim|whitespace|scissors)
` + i2 + `if [ -z "$posse_typed" ]; then posse_kept=$posse_clean; fi
` + i2 + `posse_clean=whole ;;
` + i1 + `  *) if [ -n "$posse_typed" ]; then posse_clean=whole; else posse_clean=strip; fi ;;
` + i1 + `esac
` + i1 + `if [ -n "$posse_cut" ]; then
` + i2 + `posse_msg=$(head -n "$((posse_cut - 1))" "$1" 2>/dev/null; printf '%s\n' "$posse_rest")
` + i1 + `else
` + i2 + `posse_msg=$(cat "$1" 2>/dev/null)
` + i1 + `fi
` + i1 + `if [ "$posse_clean" = strip ] && [ -z "$posse_typed" ] &&
` + i1 + `  printf '%s\n' "$posse_msg" | grep -aqE ' will be kept; you may remove them yourself if you want to\.$'; then
` + i2 + `posse_clean=whole
` + i2 + `posse_kept='whitespace or verbatim'
` + i2 + `posse_kept_from='a --cleanup flag, read from the template git wrote; dropping the flag is its default'
` + i1 + `fi
` + i1 + `if [ "$posse_clean" = whole ]; then
` + i2 + `posse_cc=whole
` + i1 + `else
` + i2 + `posse_cc=$(git config --get core.commentString 2>/dev/null) ||
` + i2 + `  posse_cc=$(git config --get core.commentChar 2>/dev/null) || posse_cc=''
` + i2 + `if [ "$posse_cc" != auto ]; then
` + i3 + `posse_cc=''
` + i2 + `else
` + i3 + `posse_cc=$(printf '%s\n' "$posse_msg" | grep -axE '[#;@!$%^&|:]' | sed -n '$p')
` + i3 + `[ -n "$posse_cc" ] &&
` + i3 + `  [ "$(printf '%s\n' "$posse_msg" | cut -c1 | grep -caxF "$posse_cc")" -ge 4 ] || posse_cc=whole
` + i2 + `fi
` + i1 + `fi
` + i1 + `if [ "$posse_cc" = whole ]; then
` + i2 + `posse_added=$posse_msg
` + i1 + `elif [ -n "$posse_cc" ]; then
` + i2 + `posse_added=$(printf '%s\n' "$posse_msg" | git -c core.commentChar="$posse_cc" stripspace --strip-comments 2>/dev/null)
` + i1 + `else
` + i2 + `posse_added=$(printf '%s\n' "$posse_msg" | git stripspace --strip-comments 2>/dev/null)
` + i1 + `fi
` + i1 + `if [ -n "$posse_added" ]; then
` + body.String() + i1 + `fi
` + ind + `fi
`
}

// ceilingMessageHead is the ceiling's message-arm banner (ADR 0050 D2 as
// amended 2026-09-03). Check 3's is checkThreeMessageHead below: the arm is
// one mechanism, and the two walls say different things about it because a
// writer who trips one is sent to a different remedy than a writer who
// trips the other.
var ceilingMessageHead = "\n" + shComment("", `─── the data ceiling, third arm: the commit MESSAGE (ADR 0050 D2) ──────
"$1" is the message file git is about to take — the same file the
shared-index arm below compares against MERGE_MSG. WHAT IS READ IS WHAT
GIT WILL KEEP, and git's CLEANUP MODE is what decides which bytes those
are, so the mode is what is asked for. Under "strip" git removes every
comment line — the "On branch" line, the status block listing staged,
unstaged and UNTRACKED paths, a merge's "# Conflicts:" list — so the read
is "git stripspace --strip-comments" and the scan judges only what will
survive into the object (ranger-base-h3s6q: a full-file read refused over
an untracked file's NAME, with a remedy no rewrite could clear). Under
"verbatim", "whitespace" or "scissors" git removes none of it, its own
template included, so the file is read WHOLE. With commit.cleanup unset
the mode is "default", which is "strip if the message is edited" — and
"$2" is the handle on that: "message" is -m/-F, where git appends no
template and KEEPS a '#'-leading line, so a pasted markdown heading lands
in the object and the read is whole; every other path is read stripped
(ranger-base-6y3z2: keying on "$2" alone let git's own template land
unscanned under commit.cleanup=verbatim, measured).
core.commentChar=auto is not a character but a choice git makes per
message, and stripspace answers '#' for it whatever git chose — so
wherever the read strips, the character is taken from the template git
already wrote — the LAST line of "$1" that is a bare comment character on
its own, which is git's block under "commit -v" and without it alike — and
handed to stripspace; where git appended no block it strips nothing and
the file is read whole (ranger-base-vzx2n, ranger-base-vl9g8).
The refusal's remedy differs from the staged file's — rewrite the message,
cite the id — because the text is not in a file the writer can edit; it is
still in .git/COMMIT_EDITMSG, local and unreplicated, until the next
commit overwrites it (measured). Where the mode is one of the three that
KEEP git's template the remedy says so and names it, because on that path
the hit can be in a block the writer never typed and no rewrite of their
own text clears (ranger-base-b21e0).
A message typed in the EDITOR is not scanned here and cannot be: this hook
runs before the editor opens, so the file holds git's template and
whatever was already in it, never the words about to be typed (measured,
git 2.50.1). That path is the operator's own hand, above the ceiling
already; the second layer for it is a commit-msg hook.`)

// identityGuardCheck renders check 3's block: this box's own identity
// literals (ADR 0024 D2) AND this instance's config patterns (ADR 0048 D2)
// against the ADDED LINES of every staged file, code included, AND
// against the ADDED staged PATHS — plus this box's crew names (ADR 0012 D2
// and App.A 5, ranger-base-cdxpf) against the ADDED staged PATHS ALONE, and
// only under the trees ADR 0012 D6 puts INSIDE App.A 5 (crewPathSkip,
// ranger-base-p7e0z). The crew names arrive in the same `identity` slice,
// flagged PathsOnly, and are partitioned out below. "" only when BOTH
// lists are empty — a box
// that derived nothing (no git email, no .beads/redirect, an unset $HOME)
// and configured nothing skips the block whole rather than paying for a
// full `git diff` that can never find a match. An empty identity with a
// non-empty pattern list still renders (ADR 0048 D2): the two sources are
// independent, and the derivation failing is not a reason to stand the
// operator's own patterns down.
//
// WHY THE PATTERNS ARE HERE AND NOT IN CHECK 2 (ADR 0048 D2). ADR 0024 D2
// kept check 2 off code because the SHIPPED list's own source and tests are
// byte-identical to hits, and a wall carrying an allowlist of its own files
// is a wall with a hole list. That argument is about the shipped list. A
// config pattern is never in source — it lives in the operator's config and
// in this rendered hook, both untracked — so it shares check 3's property,
// no legitimate public use anywhere, and belongs in check 3's scope. Five
// of the seven recurrences ADR 0048 measures were in .go files, which check
// 2 does not read.
//
// TWO SOURCES, ONE SCAN, TWO REFUSALS. Both lists run over the SAME
// $posse_added and the same per-path loop — one `git diff`, one listing —
// but each accumulates into its own variable and refuses in its own words.
// Merging them would be shorter and would tell a writer that an instance
// codename in a comment is "an operator identity literal", which is a
// refusal that names the wrong rule and sends them to the wrong remedy.
//
// TWO ARMS, ONE LITERAL SET (ranger-base-dmsbu, from ranger-base-wlsv1).
// "ADDED lines" was the mechanism, not the intent: a filename is exactly
// where an operator-shaped artifact puts the operator, and two shapes
// committed clean in a public-stamped repo with the content arm alone —
// a new docs/runbooks/<username>.md whose CONTENT is spotless, and a pure
// `git mv` of an already-clean file to <username>.txt, which yields no plus
// lines at all, +++ header included. The path analogue of an added LINE is
// an added ENTRY, which is check 1's rule for docs/ verbatim: a modified
// existing path cleared this the day it was added, and a deletion carries a
// path AWAY — refusing that is the wrong direction, and the lint is not a
// purge.
//
// checks() is rendered at two indents rather than once into a variable
// because the path arm needs it INSIDE a loop: posse_check accumulates the
// class and the matched text but not the subject, so the only way to name
// the offending path in the refusal — which is what distinguishes a path
// hit from a content hit for the reader — is to run the same matcher over
// one path at a time. Same rendered literal set, same posse_check, same
// override, same refusals.log shape, public-stamped repositories only.
// extraMessage is additional visScanSources that scan ONLY the commit
// message, through the SAME shared reader as check 3's own message arm —
// never a second call to messageArm, which would render a second copy of
// its reference reader (the "commit -v" shaped posse_rest diff) and trip
// TestQAHookReadersAllDisableMoveDetection's "exactly one" count. Check 4
// (ranger-base-ihp7y) is the one caller today: a vuln-private residual's
// bead id is exactly as message-shaped as an identity literal, and the
// reader that handles git's commit.cleanup for one handles it for both.
// They do NOT join check 3's content/path sources (twoArmScan's own
// `sources`): twoArmScan's per-path loop runs every source's checks()
// against each staged PATH name, which is check 3's own rule for an
// operator-shaped artifact (ranger-base-dmsbu) and nothing check 4's rule
// is about — a vuln-private id in a FILENAME names nothing, and running
// check 4's judge once per staged path would be check 3's cost for no
// reason of check 4's own.
func identityGuardCheck(identity []IdentityLiteral, extra []OpsPattern, extraMessage ...visScanSource) string {
	if len(identity) == 0 && len(extra) == 0 && len(extraMessage) == 0 {
		return ""
	}
	// FOUR SOURCES OUT OF TWO ARGUMENTS. The derived slice carries three
	// kinds and the literal itself says which: an operator identity
	// literal (IdentityLiteral.PathsOnly false, Keyed false) has no
	// legitimate public use in a line, a path or a message alike; a
	// box-literal guard value (Keyed true, ranger-base-qdwet) is refused
	// the same three ways but only KEYED — key and value together
	// (guardLiteralERE), never the value alone; a crew persona name
	// (PathsOnly true) is refused in a PATH only (ranger-base-cdxpf).
	// Partitioned here rather than at the call sites so every renderer of
	// this hook — the two installers, the session-hooks redirect and the
	// L3 probe — is handed ONE list and cannot pass a different partition
	// of it than the wall renders.
	var idLits, guard, crew []IdentityLiteral
	for _, lit := range identity {
		switch {
		case lit.PathsOnly:
			crew = append(crew, lit)
		case lit.Keyed:
			guard = append(guard, lit)
		default:
			idLits = append(idLits, lit)
		}
	}

	// Identity literals are regexp-ESCAPED fixed strings; an instance
	// pattern is already an ERE in the two-reader dialect (validateOpsERE).
	// Both end up as one posse_check call, which is why the same shell
	// function serves checks 0, 2 and 3.
	idChecks := func(indent string) string {
		var b strings.Builder
		for _, lit := range idLits {
			b.WriteString(opsCheckCall(indent, lit.Class, identityLiteralERE(lit.Value), false))
		}
		return b.String()
	}
	// Keyed: guardLiteralERE renders the KEY (lit.Class, e.g.
	// `autostart_interval`) and the VALUE together, not the value alone —
	// the whole reason this class exists (ranger-base-qdwet, from
	// ranger-base-ei046): a bare "5m" or "70" is round-number vocabulary
	// this repo's own docs and fixtures already use.
	guardChecks := func(indent string) string {
		var b strings.Builder
		for _, lit := range guard {
			b.WriteString(opsCheckCall(indent, lit.Class, guardLiteralERE(lit.Class, lit.Value), false))
		}
		return b.String()
	}
	// Case-insensitive, boundary-free (crewLiteralERE), and NOT class-only:
	// the refusal names the persona and the path, because the reader is the
	// instance the name belongs to and the remedy is a rename they have to
	// be able to make.
	crewChecks := func(indent string) string {
		var b strings.Builder
		for _, lit := range crew {
			b.WriteString(opsCheckCall(indent, lit.Class, crewLiteralERE(lit.Value), false))
		}
		return b.String()
	}
	exChecks := func(indent string) string {
		var b strings.Builder
		for _, p := range extra {
			b.WriteString(opsCheckCall(indent, p.Class, p.ERE, true))
		}
		return b.String()
	}

	// The sources, in the order derived-then-configured — the order All()
	// uses and the order a hook file reads in. Each is skipped whole when
	// its list is empty.
	var sources []visScanSource
	if len(idLits) > 0 {
		sources = append(sources, visScanSource{
			checks:  idChecks,
			pathVar: "posse_ibad",
			content: visGuardRefusal{
				badVar:       "posse_bad",
				label:        identityScanLabel,
				logTail:      "(public repo)",
				overrideWhat: "an operator identifier is going into a public repo",
				header:       "an operator identity literal in a staged file",
				rule:         IdentityRule,
				matched:      stagedLineMatched,
				wayThrough:   IdentityWayThrough,
			},
			path: visGuardRefusal{
				badVar:       "posse_ibad",
				label:        identityScanLabel,
				logTail:      "(public repo, staged path)",
				overrideAt:   " (staged path)",
				overrideWhat: "an operator identifier is going into a public repo in a staged PATH",
				header:       "an operator identity literal in a staged PATH",
				rule:         IdentityRule,
				matched:      stagedPathMatched,
				wayThrough:   IdentityWayThrough,
			},
			message: visGuardRefusal{
				badVar:       "posse_bad",
				label:        identityScanLabel,
				logTail:      "(public repo, commit message)",
				overrideAt:   " (commit message)",
				overrideWhat: "an operator identifier is going into a public repo in the commit MESSAGE",
				header:       "an operator identity literal in the commit MESSAGE",
				rule:         IdentityRule,
				matched:      commitMessageMatched,
				wayThrough:   IdentityMessageWayThrough,
				keptModeVar:  "posse_kept",
			},
		})
	}
	if len(guard) > 0 {
		sources = append(sources, visScanSource{
			checks:  guardChecks,
			pathVar: "posse_gbad",
			content: visGuardRefusal{
				badVar:       "posse_bad",
				label:        guardValueScanLabel,
				logTail:      "(public repo)",
				overrideWhat: "this box's own guard value is going into a public repo",
				header:       "a box-literal guard value in a staged file",
				rule:         GuardValueRule,
				matched:      stagedLineMatched,
				wayThrough:   GuardValueWayThrough,
			},
			path: visGuardRefusal{
				badVar:       "posse_gbad",
				label:        guardValueScanLabel,
				logTail:      "(public repo, staged path)",
				overrideAt:   " (staged path)",
				overrideWhat: "this box's own guard value is going into a public repo in a staged PATH",
				header:       "a box-literal guard value in a staged PATH",
				rule:         GuardValueRule,
				matched:      stagedPathMatched,
				wayThrough:   GuardValueWayThrough,
			},
			message: visGuardRefusal{
				badVar:       "posse_bad",
				label:        guardValueScanLabel,
				logTail:      "(public repo, commit message)",
				overrideAt:   " (commit message)",
				overrideWhat: "this box's own guard value is going into a public repo in the commit MESSAGE",
				header:       "a box-literal guard value in the commit MESSAGE",
				rule:         GuardValueRule,
				matched:      commitMessageMatched,
				wayThrough:   GuardValueMessageWayThrough,
				keptModeVar:  "posse_kept",
			},
		})
	}
	if len(extra) > 0 {
		sources = append(sources, visScanSource{
			checks:  exChecks,
			pathVar: "posse_cbad",
			content: visGuardRefusal{
				badVar:       "posse_bad",
				label:        instanceScanLabel,
				logTail:      "(public repo)",
				overrideWhat: "instance-defined content is going into a public repo",
				header:       "an instance-defined visibility class in a staged file",
				rule:         OpsInstanceRule,
				matched:      stagedLineMatched,
				wayThrough:   OpsInstanceWayThrough,
			},
			path: visGuardRefusal{
				badVar:       "posse_cbad",
				label:        instanceScanLabel,
				logTail:      "(public repo, staged path)",
				overrideAt:   " (staged path)",
				overrideWhat: "instance-defined content is going into a public repo in a staged PATH",
				header:       "an instance-defined visibility class in a staged PATH",
				rule:         OpsInstanceRule,
				matched:      stagedPathMatched,
				wayThrough:   OpsInstanceWayThrough,
			},
			message: visGuardRefusal{
				badVar:       "posse_bad",
				label:        instanceScanLabel,
				logTail:      "(public repo, commit message)",
				overrideAt:   " (commit message)",
				overrideWhat: "instance-defined content is going into a public repo in the commit MESSAGE",
				header:       "an instance-defined visibility class in the commit MESSAGE",
				rule:         OpsInstanceRule,
				matched:      commitMessageMatched,
				wayThrough:   OpsInstanceMessageWayThrough,
				keptModeVar:  "posse_kept",
			},
		})
	}

	// The crew names, PATHS ONLY (ranger-base-cdxpf) and ONE TREE
	// (crewPathSkip, ranger-base-p7e0z). Third source, third set of words:
	// a persona name is not an operator identity literal and not an
	// instance-defined class, and a writer refused here is sent to ADR 0012
	// D2's remedy — name the file for the role — not to restate-and-cite.
	// It renders LAST of the three so a path tripping more than one is
	// refused in the operator's words first; those are the stricter rule
	// (an identity literal is refused in a line as well, and in every tree)
	// and this one is a rename.
	if len(crew) > 0 {
		sources = append(sources, visScanSource{
			checks:   crewChecks,
			pathVar:  "posse_nbad",
			pathSkip: crewPathSkip,
			path: visGuardRefusal{
				badVar:       "posse_nbad",
				label:        crewScanLabel,
				logTail:      "(public repo, staged path)",
				overrideAt:   " (staged path)",
				overrideWhat: "a crew persona name is going into a public repo in a staged PATH",
				header:       "a crew persona name in a staged PATH",
				rule:         CrewRule,
				matched:      stagedPathMatched,
				wayThrough:   CrewWayThrough,
			},
		})
	}
	head := "\n" + shComment("  ", `─── check 3: identity literals, guard values, instance patterns, crew names ───
(ADR 0024 D2 for the derived literals and the box-literal guard values,
ADR 0048 D2 for the config ones, ADR 0012 D2 / App.A 5 for the crew names.)
The literals are derived from THIS box at render time — whoami, git
config user.email, and the instance repo path (dirname of
.beads/redirect's target, both ~-relative and absolute) — never a
shipped constant, never a commit: only this rendered hook file carries
them (identityGuardCheck's own caller, DeriveIdentityLiterals,
visibility.go). The guard values are derived from this box's own config
the same way (DeriveGuardValueLiterals, ranger-base-qdwet) — the live
autostart/plan-guard/dispatch/model/plan-usage settings, less whatever
matches examples/config.yaml's documented default or is a bare 0/true/
false sentinel — and refused KEYED ONLY, key and value together
(guardLiteralERE): the value alone is common vocabulary, not this box's.
The instance patterns come from the operator's config
(`+OpsPatternsConfigKey+`:) and are untracked for the same reason.
The crew names are derived the same way and from the same box — the
PIDs in this home's agents/, less every name posse itself ships as an
example role (DeriveCrewLiterals) — and they are the one source that
does NOT scan all three subjects: PATHS ONLY, case-insensitively and
with no word boundary. A persona name in a staged LINE or in a commit
message is legitimate in the places ADR 0012 D2 leaves it (docs/, the
root narrative, a D6-grandfathered id, the message naming who wrote
it); a file NAME under a tree that ships as CODE has nothing to exempt
it, which is the shape that rode main for a day (ranger-base-o3g6a).
D6's edge is the TREE and not the syntax, so it bounds this arm's
subject as well as the other two: docs/ and the repo root's narrative
files are skipped here too (the filter is rendered inside the loop
below, ranger-base-p7e0z), because a path there is the development
record and refusing it would refuse what the constitution allows.
Rendered as regexp-escaped fixed strings and as EREs respectively, so
the SAME matcher checks 0 and 2 already call above covers this too.
THREE SUBJECTS for those two, in this order: the ADDED lines of ALL
staged files, any path, code included — unlike check 2, which is
markdown-only; then the ADDED staged PATHS; then every line of the
commit MESSAGE (ADR 0024 D2 / ADR 0048 D2 as amended 2026-09-03,
ranger-base-1nbtn). A source with nothing to say about a subject
renders no arm for it at all, which is why a hook whose only check-3
source is the crew names carries no content arm and no message arm —
what is not in the file is not a rule this box left out. Neither an
operator's identity nor one instance's confidential vocabulary has a
legitimate public use anywhere, so the detector-source residual check 2
accepts does not apply here — and a commit message is content that
replicates with the branch, not the commit METADATA the wall still does
not read (the author field is whatever user.email resolves to, and that
is the operator's to set).
The shipped OpsPatterns in check 2 above do NOT scan the message, and
that is a census rather than an oversight: over the 1136 messages then
on main the shipped list hit 29, 22 of them the software's own
vocabulary — fixture figures, blessed defaults, documented key values —
and a message has no shape table to disposition the residue by
(ranger-base-1nbtn, pinned by TestQAShippedPatternsDoNotScanTheCommit-
Message).`)
	var out strings.Builder
	if len(sources) > 0 {
		out.WriteString(twoArmScan("  ", "check 3", head, "", sources))
	}
	msgSources := sources
	if len(extraMessage) > 0 {
		msgSources = append(append([]visScanSource{}, sources...), extraMessage...)
	}
	if len(msgSources) > 0 {
		out.WriteString(messageArm("  ", checkThreeMessageHead, msgSources))
	}
	return out.String()
}

// crewPathSkip is the crew arm's TREE filter (ranger-base-p7e0z, fixing what
// ranger-base-cdxpf landed): the staged paths ADR 0012 D6 puts OUTSIDE
// App.A 5 are skipped before this source's checks run.
//
// THE DEFECT IT FIXES. cdxpf gave check 3 a crew source with no root filter
// at all, so the wall enforced App.A 5 past that rule's own stated edge and
// its refusal told the writer to rename a file the constitution lets stand.
// MEASURED on the box it was filed from: over 841 tracked paths the staffed
// PIDs hit exactly ONE — docs/adr/00NN-<seat>-pulse.md, tracked on main and
// standing — and ZERO under the trees the rule governs. Adding, renaming or
// re-adding that ADR was refused, with only the override as the way through.
//
// WHY A DENYLIST, where the shipped pin (qibShippedRoots) is an allowlist.
// The asymmetry is deliberate and it is about which way each one fails: a
// WALK must enumerate what to read, so a root it forgets is merely unread
// and a later pin can widen it; a WALL that enumerated what to refuse would
// leave a NEW top-level tree unguarded until somebody remembered to add it,
// which is the failure this whole check exists against. So this skips what
// D6 excludes by name and guards everything else — .github/, plugin/,
// scripts/, www/ and any tree added tomorrow included.
//
// THE `*/*` ARM IS LOAD-BEARING and sits BETWEEN the other two on purpose:
// without it `*.md` matches every markdown file in the tree, and what D6
// exempts is the repo ROOT's narrative, not markdown anywhere. RESIDUAL,
// stated: every root .md is exempt, not a fixed list of today's names — D6
// enumerates none, and "the root narrative files" is what a root .md is.
// `case` still matches under `set -f`, which disables pathname expansion
// and not pattern matching (measured).
func crewPathSkip(ind string) string {
	return shComment(ind, `─── the crew arm's tree filter (ADR 0012 D6) ───────────────────────────
App.A 5 reaches the trees that SHIP AS CODE: "every line cmd/, internal/,
and etc/ ship", plus examples/, which embed.go carries into the binary.
D6 names the other side in as many words -- "The edge is the tree, not
the syntax: docs/ and the root narrative files are the development
record, where the crew are historical actors and the no-mass-sweep
convention above governs them as it governs ids." A path under those is
outside this rule, and refusing it would send a writer to rename a file
the constitution lets stand.
A DENYLIST, unlike the shipped pin's allowlist: a new top-level tree is
guarded the day it appears rather than the day somebody remembers it.
The `+"`*/*`"+` arm sits between the other two so that `+"`*.md`"+` reaches the repo
ROOT only -- the exemption is the root narrative, not markdown anywhere.
THIS SOURCE ONLY: an operator identity literal or an instance class in
the same path is refused exactly as before.`) +
		ind + `posse_skip=''
` + ind + `case $posse_ip in
` + ind + `  docs/*) posse_skip=1 ;;
` + ind + `  */*) ;;
` + ind + `  *.md) posse_skip=1 ;;
` + ind + `esac
`
}

// checkThreeMessageHead is check 3's message-arm banner (ADR 0024 D2 check
// 3 and ADR 0048 D2, both as amended 2026-09-03, ranger-base-1nbtn). The
// mechanism is messageArm's and is shared with the ceiling; what differs is
// what a writer is told, and check 3 has two things to tell them the
// ceiling does not: this arm is INSIDE the visibility gate, and the
// ceiling's message arm has already run and refuses first.
//
// SHARED WITH CHECK 4 since ranger-base-ihp7y (identityGuardCheck's
// extraMessage parameter): a vuln-private residual's bead id is exactly as
// message-shaped as an identity literal, and a second call to messageArm
// would render a second copy of the reader below — one hook, one reference
// reader, every source that scans the message judging the SAME read of it.
//
// THE BANNER'S FIRST LINE IS A LANDMARK four pins locate this arm by, and
// renaming it is therefore a four-file edit (ranger-base-zby5f, which is
// what the rename below cost): TestQACheckThreeMessageArmRenders,
// TestQACheckThreeMessageArmIsSeenIdenticallyByTheL3Probe (both arm 3,
// checkthreemessage_qa_test.go), TestQACeilingBannerDoesNotDenyCheckThrees-
// MessageArm (arm 3, ceilingarmclaim_qa_test.go) and
// TestQADataCeilingRendersAboveTheGateUnderEveryStamp (arm 3,
// dataceiling_qa_test.go), the last of which asserts check 3's RETIRED
// wording — "third arm: the commit MESSAGE", still the ceiling's own — is
// absent from a render with nothing configured. That is why this head says
// "check 3 (+ check 4, same reader)" and not "check 3, third arm": check 4
// is unconditional, so this banner renders even when check 3 derives and
// configures nothing, and the old spelling would have made that absence
// assertion unsatisfiable.
var checkThreeMessageHead = "\n" + shComment("  ", `─── check 3 (+ check 4, same reader): the commit MESSAGE ───────────────
"$1" is the message file git is about to take — the same file the ceiling
above and the shared-index arm below already read, through the same
reader. WHAT IS READ IS WHAT GIT WILL KEEP, and git's CLEANUP MODE
decides which bytes those are. Under "strip" git removes every comment
line — the "On branch" line, the status block, a merge's "# Conflicts:"
list — so the read is "git stripspace --strip-comments" and the scan
judges only what will survive into the object (ranger-base-h3s6q). Under
"verbatim", "whitespace" or "scissors" git removes none of it and the
file is read WHOLE (ranger-base-6y3z2: under commit.cleanup=verbatim
git kept its own template, an UNTRACKED file's NAME included, in a PUBLIC
repo's commit object while this arm stripped exactly those lines out of
the scan). With commit.cleanup unset the mode is "default" and "$2" is
the handle: "message" is -m/-F, where git appends no template and keeps a
'#'-leading line, so a pasted heading lands and the read is whole.
Wherever the read strips, the comment character is taken from the
template git already wrote if core.commentChar is "auto", because for
that one value stripspace answers '#' whatever git chose — the last bare
comment-character line of "$1", which finds git's block under "commit -v"
too, where the file ends in the diff (ranger-base-vzx2n,
ranger-base-vl9g8). Inside the gate with the rest of
check 3: an identity literal or an instance class is about where content
may GO, so a private-stamped repo runs none of this — which is the one
thing that separates this arm from the ceiling's, and why the ceiling's
runs first and refuses with the stricter remedy when both would speak.
The remedy differs from the staged file's — rewrite the message — because
the text is not in a file the writer can edit; it is still in
.git/COMMIT_EDITMSG, local and unreplicated, until the next commit
overwrites it (measured). Where the mode KEEPS git's template the remedy
names the mode and what clears it, because the hit can be in a block the
writer never typed (ranger-base-b21e0).
A message typed in the EDITOR is not scanned here and cannot be: this
hook runs before the editor opens, so the file holds git's template and
whatever was already in it, never the words about to be typed (measured,
git 2.50.1). That path is the operator's own hand; the second layer for
it is a commit-msg hook.`)

// pathAccum is how one path's hits are folded into an arm's accumulator:
// posse_check keeps the class and the matched text but not the subject, so
// the path is prepended here, once per source. ind is the loop body's
// indent.
func pathAccum(ind, bad string) string {
	return ind + `if [ -n "$posse_bad" ]; then
` + ind + `  ` + bad + `="$` + bad + `  $posse_ip
$posse_bad"
` + ind + `fi
`
}

// ─── L3: the constitution-path arm of the commit guard ───────────────────────

// constitutionGuardBody renders the commit wall's THIRD arm (ranger-base-ak3e,
// fixing ranger-base-7pq0): a persona-marked commit whose to-be-committed set
// touches the constitution class is refused.
//
// THE HOLE IT CLOSES, measured live. 9dfbbd4 in the constitution repo edited
// all eleven `rhq/agents/*.md` crew PIDs from an uncaged persona session and
// nothing refused it. Every wall that exists checks something else: the PID
// deny list fences COMMANDS (`Bash(posse promote:*)`), the shared-index arm
// below checks the commit's FORM, the land path checks bead and branch state,
// and the only path-CLASS check in the tree is `ConstitutionGrants`, which is
// seatbelt's and so is EPERM under `cage: seatbelt` and prose everywhere else.
// Seven of eight personas run at shims (ADR 0002 §3). Under shims there was no
// path-class check anywhere, which is ADR 0015 §2's "drafting is open to
// personas, promotion is the operator's" holding for the taking-effect path
// and not for the commit a promote then reads.
//
// WHY THIS SLOT. Same reasons the shared-index arm names: prepare-commit-msg
// is posse-owned (pre-commit belongs to beads, which reinstalls it silently —
// ADR 0002 §3), it is already installed in the constitution repo, it is
// refreshed at every launch, and it survives `git commit --no-verify`, which
// pre-commit does not.
//
// WHY IT KEYS ON RHQ_PERSONA and the shared-index arm does not. That arm is
// about the TREE — a shared index sweeps whoever types into it, the operator
// included (rangerhq-lt2w). This one is about WHO: ADR 0015 §2/§3 splits
// drafting from ratification by actor, and the operator IS the ratifying
// actor. The marker is the same one `posse promote` already refuses on
// (EnvPersona, herdrback.go) and the same one MarkCrewOnOperatorPrompt reads
// to tell an operator shell from a persona's, so no third spelling of "is
// this a persona" is being coined here.
//
// THE TO-BE-COMMITTED SET is `git diff --cached --name-only --no-renames`
// under the hook's
// INHERITED GIT_INDEX_FILE, which is what makes it right for both forms this
// wall leaves standing: a path-limited commit's temporary next-index IS the
// index git hands the hook, so what that diff reports is what the commit will
// take — not what the shared index happens to hold. `--no-renames` because
// with move detection on --name-only prints only a rename's destination, so
// a move OUT of the class was invisible here and landed (ranger-base-qdxe);
// the land belt already read its own diff that way. `-z`, so a path with a
// quote or a space in it is not read through git's own path quoting, and the
// base is the empty tree in a repo with no commit yet (a first commit is
// exactly when a constitution arrives whole). `diff.relative` is pinned off:
// git runs hooks from the top level, but that config exists and a
// repo-relative class has to be compared against repo-relative paths.
//
// THE CLASS is two lists, because the two have different reasons:
//
//	(a) in the CONSTITUTION repo only — a repo whose top level has
//	    ConstitutionRepoMarker ON DISK **or** in the base tree the commit is
//	    diffed against (ranger-base-jex3: a worktree-only detector is one the
//	    persona owns, and `rm -rf` on the marker dir — never staged, so
//	    nothing on the branch records it — stood the whole promoted set
//	    down) — every ConstitutionRepoPaths entry: `posse/<p>` for each
//	    PromotedPaths entry, plus `posse/envs`. This is the
//	    prose that becomes law at the next `posse promote`, and it is
//	    rendered FROM PromotedPaths at hook-render time so a path added to
//	    the promoted set widens this wall in the same edit rather than in a
//	    later bead.
//	(b) in EVERY hooked repo — every ConstitutionEveryRepoPaths entry: the
//	    repo→box executable configuration channels, DERIVED from the
//	    built-in runtimes' Runtime.ProjectConfig declarations (ADR 0002
//	    "Project configuration is a launch input") rather than listed here.
//	    ranger-base-az93 is the original why, for claude's two settings
//	    files: the deny list that fences a persona's destructive verbs lives
//	    in that file, so a persona that can commit it un-fences itself, in
//	    any repo it is dispatched into. It is not "the constitution" by ADR
//	    0015's list; it is the same class of thing by blast radius, which is
//	    what a wall is allowed to care about.
//
//	    THE ENUMERATION WAS NARROWER THAN THE CRITERION until
//	    ranger-base-t03st. Blast radius was already the criterion in both
//	    texts, and it was enumerated by hand for the one runtime that
//	    existed, so a persona commit was refused on `.claude/settings*.json`
//	    and LANDED on `.grok/hooks`, `.mcp.json`, `.codex/config.toml`,
//	    `.cursor/hooks.json` and bob's five (ranger-base-ihda8, measured
//	    2026-10-31: 6 grok entries, 1 codex, 5 bob). The launcher
//	    fast-forwards such a commit onto main at close, and every later seat
//	    of that runtime in the repo then degrades on it (ProjectConfigTrust,
//	    parity.go) until someone removes it. The list is one function now,
//	    read by this render and by the land belt — see
//	    ConstitutionEveryRepoPaths (promote.go) for why it reads the
//	    BUILT-INS only and why claude's two files are still named explicitly
//	    inside it.
//
// A class member matches a staged path exactly or as a directory prefix, so
// one rule covers `posse/config.yaml` (a file) and `posse/agents` (a tree).
// Since ranger-base-g55ah it also matches a staged path ABOVE a member (a
// symlink at `.claude`), and both sides are compared under APFS's Unicode
// equivalence — case AND normalization — see constitutionClassMatch
// (promote.go) for the rules.
//
// WHAT IT DOES NOT DO: it does not reset, unstage or otherwise touch the
// tree. The shared-index arm below already says why in its own words — a hook
// that cleaned up behind a persona would be the destructive act the wall
// exists to prevent — and here the staged diff is the very thing the
// prescribed route asks the persona to keep hold of.
//
// THE RESIDUAL, stated rather than discovered. This is L3, the shim tier:
// `env -i` scrubs RHQ_PERSONA and the arm stands down, which is the exact
// residual PrePushHook already documents for its own marker; `core.hooksPath`
// re-points the slot, the same tier of residual. A THIRD one was on this list
// and is narrowed rather than closed: removing the marker directory from the
// session worktree before a path-limited commit stood the promoted half of
// the class down (ranger-base-jex3, measured; the belt compensated, which is
// why it was P2 and not P1). The marker is now read from the worktree OR the
// base tree the commit is diffed against, which closes that removal on its
// own — but the base tree is HEAD, and HEAD is a ref a persona owns in its
// own worktree exactly as it owns the working tree: `git checkout --orphan`
// or a checkout of a commit predating the marker moves the base tree to one
// the marker was never in, and the class test then runs against a tree that
// never carried it (ranger-base-5smxb, measured, control and both attacks).
// That is a residual at the same L3 tier as `env -i` and `core.hooksPath`
// above, not a closed hole: the land-path belt below still refuses the
// result before it lands — no merge base for the orphan branch, and a
// detached HEAD for the checkout that predates the marker (notOnBase,
// ranger-base-dybv). Two things sit behind the wall itself and neither is
// claimed to close this residual: under `cage: seatbelt` the constitution
// area is not writable at all (ConstitutionGrants, measured empty), and the
// promote manifest is the DETECTOR at every tier — a constitution that
// changed without a promotion is caught at the next launch verify, whoever
// changed it and however. A pre-push arm would add nothing: personas cannot
// push (PrePushHook, and every crew PID denies the verb) and a push is
// operator-lane. A nested `.claude/settings.json` — `sub/.claude/…` rather
// than the repo root's — is outside the class as written, and outside what
// any runtime reads for a session dispatched at a repo root.
// constitutionFoldSed renders the sh arm's fold of constitutionResolveRunes
// as sed -e arguments, BOTH sides of every s/// spelled through printf octal
// so the hook source stays ASCII and LC_ALL=C matches the rune's bytes as
// bytes.
//
// The replacement goes through printf too, and that is not symmetry for its
// own sake: these expressions sit inside double quotes, where a literal
// backtick opens a command substitution — and U+1FEF resolves to one
// (ranger-base-qu8wn). MEASURED: rendered literally, the hook stops being
// shell at all — `sh -n` over it is exit 2, "unexpected EOF while looking
// for matching `", because the substitution swallows the rest of the file.
// That half is loud and already pinned (TestQAInstalledCommitHookParses);
// octal-escaping every replacement keeps the rule "whatever the table says"
// rather than one re-reasoned for each new ASCII byte, and
// TestQAConstitutionShFoldResolvesEveryTableRune runs the line to say it
// resolves, which parsing cannot. A replacement may be several bytes ("ss",
// "ffi" — ranger-base-l717c); octal renders a string as it stands. What
// printf hands sed still lands inside the s///, so "&", a backslash, "/" and a
// newline would misbehave there; no row carries one, which
// TestQAConstitutionResolveRunesAreTheClosedSet pins over the whole string.
func constitutionFoldSed() string {
	octal := func(b *strings.Builder, s string) {
		for _, c := range []byte(s) {
			fmt.Fprintf(b, "\\%03o", c)
		}
	}
	var b strings.Builder
	for _, f := range constitutionResolveRunes {
		b.WriteString(` -e "s/$(printf '`)
		octal(&b, string(f.R))
		b.WriteString(`')/$(printf '`)
		octal(&b, f.ASCII)
		b.WriteString(`')/g"`)
	}
	return b.String()
}

func constitutionGuardBody() string {
	// One member per line, and a leading newline so EVERY member is a whole
	// line of the rendered hook whichever block it lands in — that is what
	// TestQAConstitutionWallRenderNamesEveryPromotedPath reads, and a member
	// welded onto the end of a shell assignment would slip past it. Blank
	// lines cost nothing: IFS is a newline, which is IFS whitespace, so the
	// splitting below collapses runs of them.
	class := func(paths []string) string {
		var b strings.Builder
		for _, p := range paths {
			b.WriteString("\n")
			b.WriteString(p)
		}
		b.WriteString("\n")
		return b.String()
	}
	return `
# ─── the constitution-path guard (ranger-base-ak3e) ───────────────────────
# ADR 0015 §2/§3: personas DRAFT the constitution, the operator puts it in
# force. Every other wall in this system checks a command, a commit's form or
# a bead's state; this one checks the PATH CLASS, which is what 9dfbbd4 walked
# through (ranger-base-7pq0). It runs ABOVE the shared-index arm on purpose:
# that arm stands down in a linked worktree and mid-merge, and a dispatched
# worktree is exactly where a persona's constitution commit comes from.
if [ -n "${` + EnvPersona + `:-}" ]; then
  # Every hooked repo: the repo→box executable configuration channels the
  # built-in runtimes declare — the file that carries this session's own deny
  # list (ranger-base-az93) among them, and derived from those declarations
  # rather than listed here (ranger-base-t03st). Then, in the constitution
  # repo only, the promoted set.
  posse_cls='` + class(ConstitutionEveryRepoPaths()) + `'
  posse_cls_top=$(git rev-parse --show-toplevel 2>/dev/null)
  # The index the COMMIT will use, which is the one git handed this hook —
  # a path-limited commit's own next-index included. Empty tree when there is
  # no HEAD yet. Read BEFORE the marker test below, which needs it.
  posse_cls_base=$(git hash-object -t tree /dev/null 2>/dev/null)
  if git rev-parse --verify -q HEAD >/dev/null 2>&1; then posse_cls_base=HEAD; fi
  # THE MARKER IS NOT THE PERSONA'S TO REMOVE (ranger-base-jex3). The
  # worktree test alone was a detector a persona owns: ` + "`rm -rf " + ConstitutionRepoMarker + "`" + `
  # in the session worktree — never staged, so nothing on the branch records
  # it — dropped the whole promoted set out of the class and the identical
  # refused commit landed (measured, control and attack). The base tree still
  # carries the marker, so the OR closes it while keeping BOTH directions the
  # worktree arm was there for: repo genesis (no HEAD, but the dir is on
  # disk) and the deliberate "an unrelated repo can be made to answer this,
  # and is then refused there". cat-file -t rather than -e so the base arm
  # says exactly what [ -d ] says — a BLOB at that path is not a
  # constitution, the same way replacing the dir with a file was not.
  if [ -n "$posse_cls_top" ] && { [ -d "$posse_cls_top/` + ConstitutionRepoMarker + `" ] ||
      [ "$(git cat-file -t "$posse_cls_base:` + ConstitutionRepoMarker + `" 2>/dev/null)" = tree ]; }; then
    posse_cls="${posse_cls}` + class(ConstitutionRepoPaths()) + `"
  fi
  # --no-renames (ranger-base-qdxe), the flag the land belt (worktree.go) and
  # the two arms below already carry and this one did not: rename detection
  # is ON by default and --name-only prints only a rename's DESTINATION, so
  # ` + "`git mv " + ConstitutionRepoMarker + "/x.md notes.md`" + ` showed this arm nothing in the
  # class and committed at exit 0 — the PID gone from the constitution repo,
  # and ` + "`git mv .claude/settings.json settings-draft.json`" + ` the same in EVERY
  # hooked repo. It needs no git mv: detection pairs any staged delete with a
  # similar staged add, so copy-then-remove did it too. A persona that can
  # delete the file un-fences itself as surely as one that can edit it
  # (ranger-base-az93). With the flag git reports the removal and the add
  # separately and the class member is a staged path again.
  posse_cls_staged=$(git -c diff.relative=false diff --cached --name-only --no-renames -z "$posse_cls_base" 2>/dev/null | tr '\0' '\n')
  posse_cls_hit=''
  if [ -n "$posse_cls_staged" ]; then
    # -f: both loops split an unquoted expansion, and a staged path with a
    # glob character in it has to stay a path rather than become a pattern.
    # IFS is a newline only, so a path with spaces in it stays one word.
    set -f
    posse_cls_ifs=$IFS
    IFS='
'
    # RESOLUTION-equivalence (ranger-base-g55ah, widened by
    # ranger-base-qu8wn, ranger-base-uvcj8): the wall defends what the
    # filesystem resolves, and APFS folds names by Unicode case (full fold,
    # so one rune can open "ss" or "ffi") AND by normalization. Both sides
    # are folded the same way, over the WHOLE path, before any match — the
    # non-ASCII runes APFS was measured to resolve to ASCII (promote.go
    # constitutionResolveRunes, the closed set
    # TestQAConstitutionResolveRunesAreTheClosedSet pins), then ASCII case.
    # Never the staged spelling the refusal prints: that stays as typed.
    posse_cls_fold() {
      LC_ALL=C sed` + constitutionFoldSed() + ` | LC_ALL=C tr 'A-Z' 'a-z'
    }
    posse_cls_fc=$(printf '%s\n' "$posse_cls" | posse_cls_fold)
    # The folded staged list rides in as the function's positional params, one
    # word per staged path in the same order — the hook's own $@ is untouched.
    posse_cls_scan() {
      for posse_cls_p in $posse_cls_staged; do
        if [ $# -eq 0 ]; then
          posse_cls_hit="$posse_cls_hit    $posse_cls_p    (its folded name could not be read; refused rather than guessed)
"
          continue
        fi
        posse_cls_f=$1
        shift
        for posse_cls_m in $posse_cls_fc; do
          case "$posse_cls_f" in
            "$posse_cls_m"|"$posse_cls_m"/*)
              posse_cls_hit="$posse_cls_hit    $posse_cls_p    (class: $posse_cls_m)
" ;;
          esac
          # A path ABOVE a member: a symlink, gitlink or file at .claude is
          # what .claude/settings.json then resolves through. Not keyed on
          # the mode — every one of those shapes is refused.
          case "$posse_cls_m" in
            "$posse_cls_f"/*)
              posse_cls_hit="$posse_cls_hit    $posse_cls_p    (a path above class member $posse_cls_m (symlink, submodule or file))
" ;;
          esac
        done
      done
    }
    posse_cls_scan $(printf '%s\n' "$posse_cls_staged" | posse_cls_fold)
    IFS=$posse_cls_ifs
    set +f
  fi
  if [ -n "$posse_cls_hit" ]; then
    {
      echo "refused by posse gate: a persona commit touching the constitution — prepare-commit-msg hook, session ${` + EnvPersona + `}"
      echo "ADR 0015 §2/§3: a persona DRAFTS the constitution; the operator puts it"
      echo "in force (posse promote). These paths are the law this session runs"
      echo "under — the ` + PromotedProse("and") + ` a promote copies into the home,"
      echo "the env files beside them, and every repo-to-box executable"
      echo "configuration channel a runtime reads out of its session directory"
      echo "before the first model turn (ADR 0002, project configuration is a"
      echo "launch input): the settings file carrying this session's own deny list"
      echo "(ranger-base-az93: a persona that can commit that file un-fences"
      echo "itself), and the hook, MCP and plugin declarations every built-in"
      echo "runtime loads from a trusted session directory. A commit lands those"
      echo "on main when this bead closes, and every later seat of that runtime"
      echo "in this repo reads them before its first turn."
      echo "staged now, and in the class:"
      posse_matched_block "$posse_cls_hit"
      echo "the way through — stage the intended diff, the operator applies it:"
      echo "  write what you MEAN under a path OUTSIDE the class (az93's went to"
      echo "  docs/notes.d/az93-settings.json — an allowlisted genre, ADR 0024 D2"
      echo "  check 1: docs/rca/ has no public home), commit that path, and say on"
      echo "  the bead which class path it replaces and why. The operator reviews"
      echo "  it, puts it in place, and — for the constitution — runs posse promote,"
      echo "  which is the step that makes prose law (ADR 0015 §3)."
      echo "Nothing here has been reset, unstaged or cleaned up: this hook does not"
      echo "touch your tree, and what you staged is still exactly where you put it."
      posse_judged_by
    } >&2
    if [ -n "$RHQ_GATES_DIR" ]; then
      echo "$(posse_stamp) constitution path in a persona commit [prepare-commit-msg hook] (${` + EnvPersona + `})" >> "$RHQ_GATES_DIR/refusals.log" 2>/dev/null
    fi
    exit 1
  fi
fi
`
}

// diffReaderShape pins the shape of every `git diff --cached -U0` the hook
// reads ADDED lines out of, against the WRITER's git config — which the
// hook inherits, and which `git -c` reaches it through (GIT_CONFIG_PARAMETERS
// is exported to prepare-commit-msg, measured). Four ordinary settings each
// blank a reader that greps for '+' lines and '+++ b/' headers, and every
// one of them SILENTLY: the reader sees no files and judges nothing, with no
// "judged nothing" line (ranger-base-0fz98, git 2.50.1):
//
//	diff.noprefix=true         the header is "+++ docs/adr/x.md"
//	diff.mnemonicPrefix=true   the header is "+++ i/docs/adr/x.md"
//	color.ui=always            every line opens with an escape sequence
//	diff.external=CMD          no unified diff at all
//
// The colour and external halves are load-bearing for every reader here —
// check 0, check 2, check 3. The PREFIX half was load-bearing for the ADR
// sha-stamp arm alone, whose file list was cut out of the '+++ b/' headers,
// and that arm was removed by ADR 0051's simplification (ranger-base-bp0yj);
// the two flags stay because this is one shared string for every reader
// (ADR 0051 forbids touching it on the way out) and because a reader that
// stops seeing a prefix is a reader whose exclusion of '^+++' still holds
// but whose paths change shape. One string for all of them, so the readers
// cannot drift on which settings they survive. Rendered as flags rather
// than `-c` overrides so a rendered command still reads as the one the
// comment beside it describes.
//
// --text IS THE FIFTH, AND IT IS NOT A CONFIG SETTING (ranger-base-h137b,
// measured): git classifies a file BINARY on its own bytes, and prints
// "Binary files a/x and b/x differ" for it — never a '+' line, never a
// '+++ b/' header. One NUL byte in a markdown file is enough, and appending
// captured terminal output to a NOTES or RCA file is how it gets there; no
// config, no .gitattributes, no intent required. Every reader then judged
// nothing and said nothing, with git's own summary reading "0 insertions(+)".
// The same blanking is reachable from the writer's config alone —
// core.attributesFile naming a file that says `*.md -diff` — which the four
// flags above do NOT close and --text does.
//
// --no-textconv IS THE SIXTH, AND IT IS THE ONE WITH NO TELL AT ALL
// (ranger-base-h3s6q finding 1, measured). git applies a
// diff.<driver>.textconv driver BEFORE the diff and --no-ext-diff does not
// cover it, so the reader is handed the CONVERTED text: a driver that drops
// the classed line leaves a diff that looks perfectly ordinary. It is
// reachable from the WRITER's config alone — core.attributesFile naming a
// file that says `* diff=redact`, plus diff.redact.textconv — with nothing
// staged, no .gitattributes in the tree and no intent required. Unlike the
// --text case there is not even a "0 insertions(+)" tell: git's own commit
// summary is computed WITHOUT textconv, so it reports the real line count
// while every '^+' reader judged text the driver had already emptied.
// Measured on this box: the data ceiling committed a classed line clean.
// This shop had closed the same class once already on the other reader —
// ranger-base-r5wpk put --no-textconv on memoryDiff (memoryland.go) for
// exactly these routes; the wall's reader did not get the same list.
//
// NOT --no-relative, and that is measured rather than assumed
// (ranger-base-h3s6q): git runs this hook with the working directory at the
// TOP of the worktree even when the commit is typed from a subdirectory, so
// diff.relative changes nothing any reader here sees. memoryDiff carries it
// because that arm runs against the memory dir, which is a different
// question.
//
// STATED RESIDUAL: --text also hands a genuine blob's bytes to the pattern
// scan, so a real binary can in principle match an ERE and be refused, and
// every staged byte now flows through $posse_added and one grep per class
// per arm. That is the fail-safe direction: the alternative is deciding
// which text-shaped files are "really" prose, which is the guess that put
// this hole here.
//
// IT IS NOT THE CHEAP ONE, and this comment said it was. MEASURED
// (ranger-base-h3s6q finding 3; git 2.50.1, darwin/arm64, one configured
// class, through the real rendered hook): ~0.55 s/MB of staged blob, linear
// — 1 MB 0.81s, 5 MB 2.91s, 10 MB 5.61s, 20 MB 10.6s — against 0.38s for the
// same 20 MB commit with --text off the content readers, a factor of 28. A
// three-line markdown commit in the same repo is 0.27s, so that is the floor
// it is added to. The diff is not where the time goes: the reader itself is
// 0.12s on that blob, and the cost is the $(...) capture of the whole thing
// into $posse_added and the `printf | grep -cE` per class in posse_check
// (~2947), so it scales with the CLASS COUNT as well as the file size.
// ACCEPTED with the number written down rather than capped: a size cap is a
// mechanism written down as a rule, and that is exactly how this hole got
// here the first time. Who pays is a hooked repo that commits assets; posse
// itself has none. If a cap is ever wanted it needs its own bead — and an
// elapsed-seconds assertion belongs to the box, which is the charter
// scripts/test-times.sh already argues (Makefile, verify-test-times).
//
// --text ALONE ONLY MOVES THE SILENCE. With a NUL in the stream grep prints
// "Binary file (standard input) matches" and the scan downstream matches
// nothing, so every '^+' reader below greps with -a. Measured both ways on
// this box; the pins are in binaryreader_qa_test.go.
const diffReaderShape = "--no-color --no-ext-diff --no-textconv --src-prefix=a/ --dst-prefix=b/ --text"

// commitGuardHomeStampPrefix is the whole of the stamp's syntax (ADR 0081
// D2): a comment line whose rest-of-line is the absolute home that rendered
// the body. The prefix is the sentinel and MAY NOT MOVE — the same rule
// sharedIndexMarker carries, for the same reason. Ownership here is a
// question about a file some OTHER binary, from some other home, wrote; a
// renamed prefix would read every already-stamped body as unstamped, which
// is ADR 0081 D3's migration case, which is the one state a launch rewrites
// without asking.
const commitGuardHomeStampPrefix = "# posse-home: "

// commitGuardHomeStamp renders the stamp line for one home, or nothing at
// all when that home cannot be named in a comment.
//
// Nothing, and not an empty value: the bytes and their meaning have to
// agree. commitGuardHomeOf answers "" for `# posse-home: ` exactly as it
// answers "" for a body with no such line, and ADR 0081 D3 case 4 reads an
// unstamped body as a body written before this ADR — the one-shot migration
// a launch silently re-stamps. A line that parses back as absent would put
// a body in that class while LOOKING stamped to a human reading the file.
//
// A home with a newline in its path is unnameable for a second reason, and
// it is the one that matters: the stamp is a COMMENT, and a newline in the
// value ends the comment and hands the rest of the path to /bin/sh as a
// command, in a file git execs on every commit. That home stamps nothing
// and therefore owns nothing (D1 is a config question and answers it
// separately) — fail closed, with no shell injected. The same class
// DeriveGuardValueLiterals refuses a single quote for, answered without an
// error return because this renderer has none and every caller's alternative
// to a stamp is the migration case, not a broken hook.
//
// Absolute and CANONICAL — canonicalPath (ADR 0082 D3), the spelling the
// kernel gives the directory, which is the spelling D2's instance-path
// literals are rendered in one line further down the same body.
//
// THE SENTENCE THAT USED TO STAND HERE IS WITHDRAWN: "absolute by
// filepath.Abs and Clean and NOT by resolving symlinks, because the
// operator acts on the spelling they configured". The stamp is a line in a
// wall whose identity is byte-for-byte (ADR 0023), so one home reached
// through two spellings — an RHQ_HOME typed through a symlink, /tmp against
// /private/tmp — rendered two bodies that behave identically and differed
// in this line alone, and the second read as "ours but stale" on every
// launch. That is ADR 0082's own class, reached through the home instead of
// the repo. The operator half of the old sentence survives the change: a
// refusal that names the kernel's spelling names the same directory.
//
// THE READERS DO NOT CHANGE. commitGuardHomeVerdict compares with samePath
// and the shell reader with same_dir, so a body an earlier binary stamped
// in a non-canonical spelling is still THIS home's wall. It is re-rendered
// once, through the stale->reinstall path that already exists, and no
// migration case is added for it (D3 case 4 stays about an UNSTAMPED body).
//
// The newline guard is asked twice, of the argument and of the rendered
// answer. canonicalPath hands back a string the KERNEL chose, so a home
// whose own path carries no newline can resolve onto one that does, and the
// bytes this must fail closed over are the bytes written into a file git
// execs on every commit.
//
// AND canonicalPath CAN REFUSE (ADR 0082 D1's third bullet, as amended by
// ranger-base-8j070): a home that is THERE and that this process may not
// open has no spelling to render that another renderer would also render.
// The answer here is the one an unnameable home already got — no stamp,
// which is ADR 0081 D3 case 4's migration body — and it is explicit rather
// than left to the `abs == ""` guard below, so a reader can see that this
// renderer, which has no error return, is choosing it.
//
// THAT BRANCH IS A RESIDUAL AND NOT A HOLE, and the amendment's Consequences
// says so in the same words: a stamp is absent where the install's two
// instance-path literals would be present, so a renderer without reach and
// one with it would write bodies that differ in this line. It is unreachable
// on the install path, twice over — DeriveIdentityLiterals asks
// canonicalAbbrevHome of this same HOME and refuses the whole derivation
// first whenever the repo has a redirect at all, and a process that read its
// config out of this home can open this home. What is left is a repo with
// NO redirect whose renderer cannot open its own RHQ_HOME, and nothing on
// this box is that.
func commitGuardHomeStamp(home string) string {
	if strings.TrimSpace(home) == "" || strings.ContainsAny(home, "\n\r") {
		return ""
	}
	abs, err := canonicalPath(home)
	if err != nil {
		return ""
	}
	if strings.TrimSpace(abs) == "" || strings.ContainsAny(abs, "\n\r") {
		return ""
	}
	return commitGuardHomeStampPrefix + abs + "\n"
}

// commitGuardHomeOf is the stamp's reader: the absolute home named by an
// installed commit-guard body, or "" when the body carries no stamp.
//
// The FIRST such line wins, the way stamp_of in
// scripts/verify-hook-freshness.sh takes the first visibility stamp: a body
// with two is not one this renderer wrote, and answering from the top is the
// only answer that cannot be moved by appending to the file. The value is
// trimmed, so a body whose line was written with CRLF still names its home.
func commitGuardHomeOf(body string) string {
	for _, line := range strings.Split(body, "\n") {
		if rest, ok := strings.CutPrefix(line, commitGuardHomeStampPrefix); ok {
			return strings.TrimSpace(rest)
		}
	}
	return ""
}

// CommitGuardHook is the whole prepare-commit-msg hook for a repo whose
// beads db carries the given visibility. Three arms, in this order and for
// this reason:
//
//	visibility     a mis-routed bead is a public artifact whoever typed it
//	constitution   a persona commit that would rewrite the law it runs under
//	shared index   a commit form that takes another persona's staged work
//
// The first and last apply to the operator's own commits too — the last one
// since rangerhq-lt2w, because a stale shared index reverts whoever springs
// it, and the operator's unqualified `bd sync:` commits are the form that
// sprang it. The middle one is the one arm keyed on RHQ_PERSONA, because
// ADR 0015 §2/§3 splits drafting from ratification BY ACTOR and the
// operator is the ratifying actor.
//
// Order is load-bearing at one join: the constitution arm must sit ABOVE
// the shared-index arm, which exits 0 in a linked worktree and mid-merge —
// and a dispatched worktree is where a persona's commits come from.
//
// THERE IS NO CITATION ARM AND ONE IS NOT TO BE REBUILT HERE. A fourth arm
// refused a docs/adr line naming a sha that was not on the base branch;
// operator ruling 2026-09-05 removed it (ADR 0051, ranger-base-bp0yj):
// a citation helps find work and does not prove landing, so policing it at
// commit time bought an editorial verdict at the price of object lookup,
// ancestry classification and patch-id equivalence on the commit path. What
// survives is `posse gates adr-census`, asked for rather than walked into.
// TestQAAdrCitationHasNoCommitTimeGate is the pin that keeps it out.
//
// identity is variadic so every existing call site that renders a hook with
// no interest in ADR 0024 D2 check 3 (a byte-exact fixture for a marker or
// ordering test, say) keeps compiling unchanged; a caller that must match
// what InstallCommitGuardHook actually writes has to pass the SAME slice
// (a.commitGuardLiterals(dir): the derived identity literals, this box's
// guard values, AND this box's crew names) or the two renders diverge on
// check 3 alone. It carries all three kinds because a variadic parameter
// can only be one — and because the literal itself says which arms it
// belongs in (IdentityLiteral.PathsOnly, .Keyed), so nothing is lost by
// shipping them in one slice.
//
// A METHOD, and the home is the receiver's rather than a fourth parameter,
// since ADR 0081 D2. The stamp's whole job is to say which home rendered
// these bytes, to a reader that cannot read that home's config and has only
// the file. A parameter would let a caller render a body stamped with a home
// that did not render it — precisely the claim every reader of the stamp
// then believes. On the receiver it cannot be spelled wrong: the home that
// renders is the home that is named. An App with no Home renders no stamp
// (commitGuardHomeStamp), which is D3 case 4's migration body and is what
// every byte-exact fixture in the tests is.
func (a *App) CommitGuardHook(visibility string, set OpsPatternSet, identity ...IdentityLiteral) string {
	// hookJudgeFunc sits beside hookStampFunc and ABOVE all four walls, which
	// is the whole of "rendered once for the body and not per check": every
	// refusal site below calls the one function (ranger-base-g1jqt). It is
	// the commit guard's alone — the pre-push wall's verdict comes from
	// RHQ_TOOLS_DENY, a launch input, so there is no judging binary there for
	// a reader to compare to anything.
	// posse_matched_block and posse_vp_skipped sit beside them for the same
	// reason, and both are the commit guard's alone: the first is the one
	// line every refusal in this body prints its matched block through
	// (ranger-base-hegka), and the second is check 4's could-not-look
	// sentence, rendered once for the two arms that share this shell.
	return commitGuardHead + commitGuardHomeStamp(a.Home) + hookStampFunc + hookJudgeFunc +
		hookMatchedBlockFunc + hookVulnPrivateSkipFunc +
		visibilityGuardBody(visibility, set, identity) +
		constitutionGuardBody() + sharedIndexBody
}

// hookRepo answers WHICH REPO the hook file belongs to — the question
// installHook already asks git (hooksDir: a linked worktree resolves to the
// COMMON hooks dir), asked of the visibility mark too. `beads_visibility:`
// keys name repos the operator declared, never "any tree that shares its
// objects", so a session worktree path can only ever fall through to
// unmarked→public. Since every path-scoped thing at launch names the tree
// the persona works in (rangerhq-09o2), the one thing that is NOT scoped to
// that tree — the shared hook — was being stamped from it, and every
// Worktree:true dispatch into a private repo restamped its shared hook
// public (ranger-base-up22).
//
// A main checkout, a non-repository and anything git cannot answer for come
// back unchanged; a linked worktree comes back as its main checkout, and a
// worktree of a BARE repo as the bare repo itself, which is the directory a
// config key would have to name there (there is no checkout above it).
func hookRepo(dir string) string {
	if LinkedGitDirs(dir) == nil {
		return dir
	}
	common, err := git(dir, "rev-parse", "--git-common-dir")
	if err != nil || common == "" {
		return dir
	}
	if !filepath.IsAbs(common) {
		common = filepath.Join(dir, common)
	}
	common = filepath.Clean(common)
	if filepath.Base(common) == ".git" {
		return filepath.Dir(common)
	}
	return common
}

// commitGuardLiterals is the ONE derivation every renderer of the commit
// guard uses: ADR 0024 D2 check 3's identity literals off hookRepo(dir),
// then this box's own guard values (DeriveGuardValueLiterals,
// ranger-base-qdwet), then this box's crew names (ADR 0012 D2,
// ranger-base-cdxpf), which are the home's and not the repo's. All three
// are box-derived and none is ever committed.
//
// One function because the renders are compared BYTE FOR BYTE: the two
// installers write the hook, RenderSessionHooks writes the same bytes into
// a session hooks dir, and the L3 probe decides "ours" by rendering it
// again (ADR 0023). A second site deriving a different set reads as "ours
// but stale" on every launch — the defect ranger-base-up22 fixed for the
// visibility mark and the same one waiting behind a second literal source.
func (a *App) commitGuardLiterals(dir string) ([]IdentityLiteral, error) {
	identity, err := DeriveIdentityLiterals(hookRepo(dir))
	if err != nil {
		return nil, err
	}
	guard, err := a.DeriveGuardValueLiterals()
	if err != nil {
		return nil, err
	}
	identity = append(identity, guard...)
	return append(identity, a.DeriveCrewLiterals()...), nil
}

// InstallCommitGuardHook writes the guard into the repo at dir (its common
// git dir, so worktrees share it), stamped with what config says about that
// repo's beads db — hookRepo, because the file lands in the shared repo and
// the mark is the shared repo's, not the calling tree's. Refuses to
// overwrite a foreign prepare-commit-msg; replaces ours in place. Returns
// the hook path and the visibility it stamped, so the caller can say which
// wall the operator just got.
//
// ADR 0024 D2 check 3's identity literals are derived HERE, from hookRepo's
// answer, same as the visibility mark — never read at commit time, for the
// same reason the mark is not (visibilityGuardBody's comment). A literal
// that cannot be rendered (a single quote) refuses the WHOLE install, the
// same init-panic class validateOpsERE holds the shipped pattern list to:
// better an install that says why it did not happen than a hook that
// renders wrong.
func (a *App) InstallCommitGuardHook(dir string) (path, visibility, source string, err error) {
	visibility, source = a.BeadsVisibility(hookRepo(dir))
	identity, err := a.commitGuardLiterals(dir)
	if err != nil {
		return "", "", "", err
	}
	path, err = installHook(dir, "prepare-commit-msg", sharedIndexMarker, a.CommitGuardHook(visibility, a.OpsPatternSet(), identity...), false)
	return path, visibility, source, err
}

// InstallCommitGuardHookChained is InstallCommitGuardHook, but a slot
// occupied by bd's own shim is chained rather than refused (rangerhq-mgdk).
func (a *App) InstallCommitGuardHookChained(dir string) (path, visibility, source string, err error) {
	visibility, source = a.BeadsVisibility(hookRepo(dir))
	identity, err := a.commitGuardLiterals(dir)
	if err != nil {
		return "", "", "", err
	}
	path, err = installHook(dir, "prepare-commit-msg", sharedIndexMarker, a.CommitGuardHook(visibility, a.OpsPatternSet(), identity...), true)
	return path, visibility, source, err
}

// CommitGuardHookInstalled reports whether the repo at dir has a hook carrying
// our ownership marker. See PrePushHookInstalled: parity must probe behavior.
func CommitGuardHookInstalled(dir string) bool {
	return hookInstalled(dir, "prepare-commit-msg", sharedIndexMarker)
}

// l3HookProbe is launch-time evidence about the two hook slots. Repo is false
// for a non-git session directory, where L3 is not applicable. PrePush is true
// without running that arm when the PID does not deny git push; the
// prepare-commit-msg arm always runs because its visibility, constitution and
// shared-index guards protect every persona session, independent of PID rule
// text.
//
// ADR 0023: a slot counts only when IDENTITY and BEHAVIOR both hold — the
// file at the dispatch path (`git rev-parse --git-path hooks`) is
// byte-for-byte our current render (or the prescribed chain to it), and our
// own render, exec'd fresh from a private temp file, still refuses. The file
// at the dispatch path is never exec'd, so a planted hook has nothing to lie
// to: there is no question being asked of it. *Degraded names why, when a
// slot does not count — foreign (no marker of ours), stale (marker present,
// bytes differ), or a renderer regression (identity holds, our own render
// failed to refuse).
//
// This is deliberately a snapshot, not a claim that the hook cannot change
// after the probe (TOCTOU/CWE-367). The seatbelt hook carve-out can prevent a
// caged session from changing it; cage: shims has no file-write boundary.
type l3HookProbe struct {
	Repo        bool
	PrePush     bool
	CommitGuard bool
	HooksDir    string

	// Managed is the employer's hooks dir this launch forwards into, and
	// is the flag for ADR 0052 D3's redirect mode: non-empty exactly when
	// HooksDir is the SESSION hooks dir posse rendered rather than the path
	// git dispatches from in the launcher's own environment. Parity reads
	// it to say which dir was probed and whose hooks run after ours.
	Managed string

	// PrePushDegraded and CommitGuardDegraded are full, ready-to-display
	// lines naming why the slot did not count. Empty when the slot counts
	// (or, for PrePushDegraded, when the PID does not deny git push).
	PrePushDegraded     string
	CommitGuardDegraded string

	// PrePushVerdict and CommitGuardVerdict are the same finding for the
	// callers that must do more than print it: the launch's pre-heal
	// comparison, which reports only what its own install actually
	// re-stamped, and the hook-wall sweep, which can name the repo in the
	// remedy. l3Held both when the slot counts and when it was not asked
	// about (wantPrePush false), exactly as PrePush is true in both.
	PrePushVerdict     l3Verdict
	CommitGuardVerdict l3Verdict

	// CommitGuardHome is the home named by the stamp in the installed
	// commit-guard body (ADR 0081 D2), and is non-empty exactly when
	// CommitGuardVerdict is l3OtherHome — commitGuardHomeVerdict decides
	// the two in one statement, so a caller may read either as the other's
	// condition. It is in the struct, and not left as the local the
	// degraded line was worded from, because D3's write rule is a question
	// about WHOSE wall this is and the launch asks it of this same probe
	// (ranger-base-lh9nj): a second read of the file at decision time could
	// answer differently from the line the launch prints about it.
	CommitGuardHome string

	// Forward carries redirect mode's own arm (ADR 0052 D3): one
	// ready-to-display line per managed hook this session's git would
	// SKIP, because the dir it dispatches from does not carry that slot's
	// dispatcher (M4). Not a posse gate — the loss is the employer's hook,
	// which is the one thing ADR 0052 promises never to cause — so it is
	// its own list rather than either slot's Degraded line.
	Forward []string
}

// l3Verdict names WHICH state the identity half found. The states are
// l3Identity's own — it has always distinguished them internally — and they
// are returned rather than flattened into a bool pair because two callers
// need more than a line: the launch's pre-heal comparison, which must know
// whether its own install re-stamped something, and the hook-wall sweep,
// which used to re-derive one of them from the filesystem a second time and
// so only ever fixed its own wording (ranger-base-gw9o5).
type l3Verdict int

const (
	// l3Held: the dispatched file is byte-for-byte our current render (or
	// the prescribed chain to it). The slot can still fail ADR 0023's
	// behavior half, which is a renderer regression and not an identity
	// verdict at all. Also the zero value, which is what an unasked slot
	// carries — wantPrePush=false reports PrePush true for the same reason.
	l3Held l3Verdict = iota
	// l3Uninstalled: nothing is at the dispatch path, and nothing behind
	// it. NOT a hook posse did not write: no hook at all. This is what a
	// repo created seconds ago by `git init` has, and what a declared repo
	// nobody ever installed into has.
	l3Uninstalled
	// l3Foreign: something IS there and carries no mark of ours — a hook,
	// or a special file that can never be one. installHook refuses to
	// overwrite it (ADR 0002 §3, ranger-base-3c3), so a launch does not
	// repair this one.
	l3Foreign
	// l3Stale: ours by marker, not by bytes. installHook rewrites it in
	// place.
	l3Stale
	// l3MemberGone: our chain dispatcher holds the slot and the
	// posse-<slot> member it runs first is missing — reached by posse's own
	// uninstall instructions. installHook restores it (see its RESTORE arm).
	l3MemberGone
	// l3RedirectMismatch: redirect mode only (ADR 0052 D3) — the session
	// hooks dir does not carry this launch's render. Neither foreign nor
	// stale: that dir is posse's own, rebuilt at every launch, and the
	// remedy is the launch. l3DegradeLineIn words this one itself, so it
	// never reaches l3DegradeLine.
	l3RedirectMismatch
	// l3Displaced: bd's own shim (`# bd-shim v1`) holds the slot and posse's
	// gate is sitting beside it, under a name bd moved it to. A foreign slot
	// like any other — a launch does not repair it, and posse vouches for
	// nothing in it — but it is the one foreign state with a name and a
	// one-command remedy, so it is said as one rather than as "foreign hook"
	// over a wall that was installed, correct, and taken off the commit path
	// by a tool the operator ran for an unrelated reason (ranger-base-2msgj).
	// Appended rather than inserted: these are compared, never persisted,
	// so adding one at the END leaves every existing constant's value alone.
	l3Displaced
	// l3OtherHome: ours by marker AND by stamp, but the stamp names a
	// DIFFERENT home than the one reading it (ADR 0081 D2). Bytes differ, so
	// identity fails exactly as l3Stale does — what differs is why, and
	// therefore the fix. A stale body is this home's own render gone old and
	// a launch refreshes it; this one is another home's current render of the
	// same wall, and re-rendering it from here only moves the contention,
	// because that home's next launch stamps it back. It can only ever be the
	// prepare-commit-msg slot: pre-push carries no stamp (D5 — its body takes
	// no home input, so a cross-home write produces identical bytes), and the
	// per-session redirect dir has no stale verdict to refine at all.
	l3OtherHome
	// l3Unnameable: NOT a reading of the slot at all — this process could
	// not RENDER the wall to compare, because a path the wall must name is
	// there and this process may not open it (errPathUnnameable, ADR 0082
	// D1 as amended by ranger-base-8j070). The file at the dispatch path is
	// not classified and no claim is made about it: it may be this home's
	// current render, written by an install that had the reach this probe
	// lacks. It is NOT l3Held, because a privacy wall is not vouched for by
	// a comparison nobody made, and not l3Stale, because nothing says the
	// body is old — the remedy is reach, not an install. It is also not a
	// reading l3Identity can reach: probeL3HooksAsk sets it instead of the
	// verdict that function returned.
	//
	// APPENDED, for the reason l3Displaced states two constants up: these
	// are compared and never persisted, so adding one at the END leaves
	// every existing constant's value alone, and inserting one above
	// l3OtherHome would have moved it for nothing.
	l3Unnameable
)

// reStamped reports whether install rewrites, in place and without asking,
// something that was already posse's and already wrong. It is the only
// pre-heal state a launch silently repairs: l3Foreign is refused, l3Held is
// rewritten with the bytes it already had, and l3Uninstalled had nothing
// there to repair.
//
// l3OtherHome is in the list, and ADR 0081 D3 (ranger-base-lh9nj) did not
// take it out, because what it states is still true of the write when the
// write happens: that body carries our marker, so installHook rewrites it in
// place like any other. What D3 changed is WHETHER the launch writes, and
// that is not a property of the body — an owning home still re-stamps a
// foreign-stamped wall (D6), and a non-owner does not. So the narrowing is at
// the call site, which asks sharedCommitWallWrite and reports the re-stamp
// only when it actually did one. A predicate narrowed here instead would
// silence the owner's own re-stamp, which is the one case the warning was
// written for.
func (v l3Verdict) reStamped() bool {
	return v == l3Stale || v == l3MemberGone || v == l3OtherHome
}

// oursNotThisRender reports whether the slot carries a body of OURS that is
// not this binary's render: our marker is at the dispatch path and the bytes
// differ. It is ADR 0092 D10.2's whole fence on what a hook SIGHTING may
// raise — a record under `hook-sightings/` is a hint a same-uid process can
// plant, so the one row it is allowed to buy is about a directory that
// already holds a posse-marked hook.
//
// The three states that qualify are the three with a body of ours behind
// them: l3Stale (ours by marker, bytes old), l3OtherHome (ours by marker AND
// stamp, another home's render) and l3MemberGone (our chain dispatcher holds
// the slot and the member it runs first is missing). Every other state is
// excluded for a reason the sighting reader cannot improve on:
//
//   - l3Held is this render, and there is nothing to say.
//   - l3Uninstalled and l3Foreign are D10.2's named exclusions. A hook that
//     ran and is now gone is a re-render or a removal, and neither is G12's
//     to report from a hint; a foreign body is one posse did not write, and
//     a row about it bought by a planted record is a row anybody can aim.
//   - l3Displaced is foreign with a name (bd's shim), so it goes with
//     l3Foreign.
//   - l3RedirectMismatch cannot be reached: the sighting probe passes a nil
//     `*l3Redirect`, so no session hooks dir is in play.
//   - l3Unnameable is explicitly no reading at all — the process could not
//     render the wall to compare — and a residual is not a finding.
//
// THE SAME SET AS reStamped ABOVE, and a separate predicate anyway, because
// the two are answers to different questions that coincide today. reStamped
// is about what install WRITES, and ADR 0081 D3 has already narrowed its
// caller once without touching the set; this is about what a hint may
// REPORT. A verdict appended tomorrow (two of them already were, for the
// reason l3Displaced states) is false here until someone decides otherwise,
// which is the conservative direction: a sighting that raises nothing costs
// a reading, and one that raises a row nobody can justify costs the fence.
func (v l3Verdict) oursNotThisRender() bool {
	return v == l3Stale || v == l3MemberGone || v == l3OtherHome
}

// l3Identity reports whether the file at hooks/slot is byte-for-byte render
// (+x) — our current render, dispatched — or the prescribed chain dispatcher
// (+x) with posse-<slot> byte-for-byte render (+x). When it is neither, the
// verdict says why (see l3Verdict). path names the file the verdict is
// actually about — the dispatch-path file itself, or posse-<slot> behind a
// chain dispatcher — so a degraded line can name the file to fix rather than
// the slot in general.
func l3Identity(hooks, slot, render, marker string) (l3Verdict, string) {
	top := filepath.Join(hooks, slot)
	if !isRegularFile(top) {
		// Absent and present-but-unusable are different findings: a FIFO or
		// a directory at the dispatch path is something posse did not write
		// and will not overwrite (refuseNonRegularHook), while nothing at
		// all is simply not installed yet.
		return hookSlotVerdict(top), top
	}
	body, err := os.ReadFile(top)
	if err == nil {
		if identityMatch(top, render) {
			return l3Held, top
		}
		if isChainHookDispatcher(string(body), slot) {
			if fi, statErr := os.Stat(top); statErr == nil && fi.Mode()&0o111 != 0 {
				chained := filepath.Join(hooks, "posse-"+slot)
				if identityMatch(chained, render) {
					return l3Held, chained
				}
				if isRegularFile(chained) {
					if cb, cerr := os.ReadFile(chained); cerr == nil && ownsHook(string(cb), marker) {
						return l3Stale, chained
					}
					return l3Foreign, chained
				}
				// The member is the file the verdict is about, so its
				// absence is the same question asked one level down — and
				// the answer is NOT l3Uninstalled: our dispatcher is right
				// there holding the slot.
				if v := hookSlotVerdict(chained); v == l3Uninstalled {
					return l3MemberGone, chained
				}
				return l3Foreign, chained
			}
		} else if ownsHook(string(body), marker) {
			return l3Stale, top
		}
	}
	// Foreign, and sometimes foreign for a reason posse can name: bd's shim
	// in the slot with posse's own gate moved aside beside it. The verdict
	// stays "posse does not hold this slot" either way; what changes is the
	// line the operator reads, which can say WHERE the gate went and which
	// one flag puts it back (ranger-base-2msgj).
	if err == nil && isBdShim(string(body)) {
		if moved := displacedPosseHook(hooks, slot, marker); moved != "" {
			return l3Displaced, moved
		}
	}
	return l3Foreign, top
}

// displacedPosseHook answers the question bd's shim in a slot raises: where
// did posse's gate go. `bd hooks install` — which `bd init` and `bd import`
// run themselves — renames whatever holds the slot aside before planting its
// shim, and prints nothing about either half (bd 0.50.3, github.com/
// ranger360ai/posse#2). It returns the path of posse's displaced gate, or ""
// when there is none beside the slot.
//
// Asked by CONTENT, not by a suffix. bd 0.50.3 carries two spellings of the
// rename — `.backup` in the default mode, `.old` in its own chain mode — and
// which one a repo got is a detail of a tool posse is pinned against and does
// not control (operator ruling on this bead: posse designs around bd, no
// upstream ask). So the question is "is one of the files sitting beside this
// slot posse's own gate", which no renaming scheme gets past: a sibling whose
// name begins with the slot's, that is a regular file, and whose body carries
// the slot's ownership marker. git's own `<slot>.sample` carries no marker,
// so it is not read as a displacement. Entries come back sorted, so a dir
// holding several answers the same way twice.
//
// `posse-<slot>` is asked FIRST and separately, because it is the one
// displacement bd leaves that no prefix scan can reach: after the operator
// follows the prescription once, posse's gate lives there behind a
// dispatcher, and a LATER `bd init` or `bd import` takes the slot back in
// front of it (INSTALL.md §9). Both of the files a prefix scan can see are
// then wrong — with a fresh suffix the round-1 leftover is a STALE copy of
// the gate, and with bd's suffix reused the sibling is posse's own
// dispatcher, which carries no marker and makes the whole verdict fall back
// to the anonymous foreign line. The live gate is at `posse-<slot>` in both
// (ranger-base-00a5l, escaped from ranger-base-2msgj).
func displacedPosseHook(hooks, slot, marker string) string {
	chained := filepath.Join(hooks, "posse-"+slot)
	if isRegularFile(chained) {
		if b, err := os.ReadFile(chained); err == nil && ownsHook(string(b), marker) {
			return chained
		}
	}
	ents, err := os.ReadDir(hooks)
	if err != nil {
		return ""
	}
	for _, e := range ents {
		name := e.Name()
		if name == slot || !strings.HasPrefix(name, slot) {
			continue
		}
		p := filepath.Join(hooks, name)
		// Same rule as every other read in this file: a special file is not
		// our gate, and opening a FIFO with no writer never returns
		// (ranger-base-92n5p).
		if !isRegularFile(p) {
			continue
		}
		if b, err := os.ReadFile(p); err == nil && ownsHook(string(b), marker) {
			return p
		}
	}
	return ""
}

// hookSlotVerdict classifies a path that is not a regular file: nothing
// there at all, or something there that is not ours and never could be.
// Lstat, not Stat: a dangling symlink is an entry somebody made — a reader
// sent to it finds it — so it is foreign rather than absent.
func hookSlotVerdict(path string) l3Verdict {
	if _, err := os.Lstat(path); os.IsNotExist(err) {
		return l3Uninstalled
	}
	return l3Foreign
}

// isRegularFile answers the question l3Identity must ask before it reads:
// a FIFO or other special file at the dispatch path is never our render, and
// os.ReadFile on a FIFO with no writer never returns (ranger-base-gs9r).
// os.Stat follows symlinks, so a symlink to a regular file still passes.
func isRegularFile(path string) bool {
	fi, err := os.Stat(path)
	return err == nil && fi.Mode().IsRegular()
}

// refuseNonRegularHook stops installHook before it opens a hook path that is
// not a regular file. os.ReadFile on a FIFO with no writer never returns —
// and neither does the WriteFile a failed read would fall through to — so one
// mkfifo in a checkout's hooks dir hung every launch into it, silently and
// with no deadline anywhere above (ranger-base-92n5p; ranger-base-gs9r taught
// the probe the same lesson two functions up). A special file is never our
// render and never the chain dispatcher, so it is a foreign hook, and ADR
// 0002 §3 says foreign hooks are refused rather than overwritten: name it,
// name what it is, and print the move the operator can act on. The chain
// prescription is not that move — its verify step runs the slot, which a FIFO
// cannot be. os.Stat follows symlinks, so a link to a regular file installs
// as it always has; a missing path (a dangling symlink included) is not this
// case at all and is left to the reads below, which have always answered it.
func refuseNonRegularHook(p string) error {
	fi, err := os.Stat(p)
	if err != nil || fi.Mode().IsRegular() {
		return nil
	}
	return Die("%s exists and is %s, not a posse hook — not overwriting.\nA git hook is a regular file: move that one aside (or delete it), then re-run install-hooks.", AbbrevHome(p), fileTypeName(fi.Mode()))
}

// fileTypeName names what is at a path when it is not a regular file, in
// words a refusal can print. os.FileMode.String() would render "p---------",
// which tells an operator holding a hung launcher nothing.
func fileTypeName(m os.FileMode) string {
	switch {
	case m.IsDir():
		return "a directory"
	case m&os.ModeNamedPipe != 0:
		return "a named pipe"
	case m&os.ModeSocket != 0:
		return "a socket"
	case m&os.ModeCharDevice != 0:
		return "a character device"
	case m&os.ModeDevice != 0:
		return "a device"
	case m&os.ModeSymlink != 0:
		return "a symlink"
	default:
		return "not a regular file"
	}
}

// identityMatch is byte-exact content plus the execute bit — the degenerate
// check that DETERMINES behavior instead of hinting at it (ADR 0023,
// amending ADR 0002 §3's "behavior, not the marker" doctrine). Non-regular
// files (a FIFO, a device) never match — ranger-base-gs9r: an executable
// FIFO passed the directory and execute-bit checks here and then blocked
// forever on the ReadFile below.
func identityMatch(path, render string) bool {
	fi, err := os.Stat(path)
	if err != nil || fi.IsDir() || fi.Mode()&0o111 == 0 || !fi.Mode().IsRegular() {
		return false
	}
	body, err := os.ReadFile(path)
	return err == nil && string(body) == render
}

// One shell invocation exercises both slots. Each render must refuse the
// exact operation it gates with exit 1; marker text and refusal output are
// not evidence. Hook output is discarded and RHQ_GATES_DIR is blank so a
// launch probe never forges a refusal-log entry. $1/$2 are private temp
// files carrying OUR OWN render (execOwnRenders), 0700 inside a 0700
// directory — never the file at the dispatch path — so this exec never runs
// bytes a session did not just write (ADR 0023 Decision 2).
const l3HookProbeScript = `
unset GIT_INDEX_FILE RHQ_VISIBILITY_OVERRIDE
posse_push_bad=0
if [ -n "$1" ]; then
  printf 'refs/heads/main a refs/heads/main b\n' |
    RHQ_PERSONA=probe RHQ_TOOLS_DENY='Bash(git push:*)' RHQ_GATES_DIR= \
    "$1" origin probe >/dev/null 2>&1
  posse_status=$?
  if [ "$posse_status" -ne 1 ]; then posse_push_bad=1; fi
fi
RHQ_PERSONA=probe RHQ_TOOLS_DENY= RHQ_GATES_DIR= \
  "$2" "$3" >/dev/null 2>&1
posse_status=$?
posse_commit_bad=0
if [ "$posse_status" -ne 1 ]; then posse_commit_bad=2; fi
exit $((posse_push_bad + posse_commit_bad))
`

// execOwnRenders writes one render per slot into a private 0700 directory
// (probeScratchDir) and execs THOSE under l3HookProbeScript — never the file
// at the dispatch path. This half of the probe catches a renderer regression
// (a broken /bin/sh, a bad render) rather than anything about what is planted
// at the dispatch path; identity (l3Identity) is what says whether the
// dispatch path is ours.
//
// The slot files are named for their slots rather than randomly: the random
// part is the directory, and inside a 0700 directory there is no name to
// enumerate.
//
// TWO-VALUED, and the third value lives next door: a probe that could not be
// TAKEN reads here as both slots failing, which is what every caller of this
// function wants (a launch that cannot ask whether its own render refuses
// degrades, it does not pass). The caller that needs the difference is
// `posse gates render-probe` (ADR 0092 D4 amendment 3), whose exit 2 is "I
// could not ask" — so the body is execOwnRendersAsked and this is its
// two-valued face.
func execOwnRenders(dir string, wantPrePush bool, commitRender string) (prePushOK, commitOK bool) {
	prePushOK, commitOK, err := execOwnRendersAsked(dir, wantPrePush, commitRender)
	if err != nil {
		return false, false
	}
	return prePushOK, commitOK
}

// execOwnRendersAsked is execOwnRenders with "could not ask" told apart from
// "asked, and a render did not refuse" — a non-nil error is the first, and
// its text is the reason, for a caller that has to print one.
//
// THE TWO ARE NOT THE SAME FINDING. "This binary renders a hook that no
// longer refuses" is evidence against the binary; "this process could not
// write a 0700 temp dir" or "/bin/sh did not run the probe to its own exit
// line" is evidence about the box it is running on, and ADR 0092 D4
// amendment 3 rolls an install back for the first and reports the second.
// Only the exit codes the probe script itself can produce — 0 through 3, one
// bit per slot — are an answer; anything else means the script did not reach
// its own `exit` and nothing was measured, whatever bits the number happens
// to carry. (Before this split, a hypothetical 4 read as BOTH slots fine:
// 4&1 and 4&2 are both zero.)
func execOwnRendersAsked(dir string, wantPrePush bool, commitRender string) (prePushOK, commitOK bool, err error) {
	scratch, err := probeScratchDir()
	if err != nil {
		return false, false, fmt.Errorf("no private directory to render into: %w", err)
	}
	defer os.RemoveAll(scratch)

	var pushTemp string
	if wantPrePush {
		f, err := writeTempRender(scratch, "pre-push", PrePushHook)
		if err != nil {
			return false, false, fmt.Errorf("cannot write the pre-push render: %w", err)
		}
		pushTemp = f
	}
	commitTemp, err := writeTempRender(scratch, "prepare-commit-msg", commitRender)
	if err != nil {
		return false, false, fmt.Errorf("cannot write the prepare-commit-msg render: %w", err)
	}

	// The message file the commit render is handed. Not exec'd, and inside
	// the same 0700 directory for the same reason.
	msgPath := filepath.Join(scratch, "commit-msg")
	if err := os.WriteFile(msgPath, nil, 0o600); err != nil {
		return false, false, fmt.Errorf("cannot write the commit message the render is handed: %w", err)
	}

	cmd := protocolCmd(exec.Command("sh", "-c", l3HookProbeScript, "posse-hook-probe", pushTemp, commitTemp, msgPath))
	// The probe runs in the MAIN checkout, not in dir, since per-session
	// worktrees (rangerhq-09o2). The shared-index arm deliberately stands
	// down in a linked worktree — that tree's index is private and there is
	// nothing to sweep — so probing there would read a wall that is right to
	// be quiet as a wall that is not there, and degrade every launch into the
	// repo. The question the probe asks is whether the wall is installed and
	// refuses, and the checkout where it applies is where to ask it. A
	// persona that walks into the shared checkout meets the armed hook, which
	// is exactly what this proves.
	cmd.Dir = dir
	if repo, ok := MainCheckout(dir); ok {
		cmd.Dir = repo
	}
	runErr := cmd.Run()
	code := 0
	if runErr != nil {
		code = -1
		if ee, ok := runErr.(*exec.ExitError); ok {
			code = ee.ExitCode()
		}
	}
	if code < 0 || code > 3 {
		return false, false, fmt.Errorf("the probe shell did not run the renders to its own exit line (%v)", runErr)
	}
	return !wantPrePush || code&1 == 0, code&2 == 0, nil
}

// probeScratchDir is the private directory execOwnRenders builds this
// launch's renders in, mode 0700, removed by its caller's RemoveAll.
//
// It exists because of WHERE the exec happens: the launcher runs these bytes
// in its own UNSANDBOXED context at every launch, and $TMPDIR is writable by
// every caged session on this box at the same uid (ADR 0002's seatbelt
// writable set). A render written straight into $TMPDIR under a name a
// session can enumerate, at 0755, leaves a thin version of the escalation ADR
// 0023's Context set out to remove. Nothing about the probe needs either
// property: the launcher execs the file as its own uid, so 0700 is enough,
// and inside a 0700 directory the name cannot be enumerated at all. Decision
// 2 then holds by construction rather than by the width of a window
// (ranger-base-t5vh).
func probeScratchDir() (string, error) {
	d, err := os.MkdirTemp("", "posse-l3-probe-")
	if err != nil {
		return "", err
	}
	// MkdirTemp asks for 0700, but umask can only narrow what it gets. The
	// chmod makes the mode exact rather than whatever the launching shell
	// left, which is what the pin asserts.
	if err := os.Chmod(d, 0o700); err != nil {
		os.RemoveAll(d)
		return "", err
	}
	return d, nil
}

// writeTempRender writes one render into the probe's private directory at
// mode 0700 — readable, writable and executable by the launcher's uid, which
// is the only uid that touches it, and by nothing else. NOT 0755: see
// probeScratchDir.
func writeTempRender(dir, slot, body string) (string, error) {
	name := filepath.Join(dir, slot)
	if err := WriteExecutable(name, []byte(body), 0o700); err != nil {
		return "", err
	}
	// WriteFile's perm is also umask-narrowed, and only on create.
	if err := os.Chmod(name, 0o700); err != nil {
		os.Remove(name)
		return "", err
	}
	return name, nil
}

// RenderProbeMark opens every line `posse gates render-probe` prints, and it
// is a load-bearing part of the verb rather than decoration — ADR 0092 D4
// amendment 3 reads this verb ACROSS TWO BINARIES, and the reading has to be
// able to say it was taken at all.
//
// MEASURED 2026-11-13, this box, posse at 34bbe053 (the commit before this
// verb existed): `posse gates render-probe` on a binary WITHOUT the verb
// prints `posse: no such agent: render-probe` and exits **1** — because the
// verb name falls through the gates arm's sub-verb ladder to LoadAgent, and
// an unknown persona is a die(). ADR 0092 D4 amendment 3 assumed the
// opposite ("An old binary that does not have the verb answers neither 0 nor
// 1"), and on that assumption exit 1 from the old binary would have been
// read as the verb's own "a render does not refuse" — so a NEW binary whose
// render really had stopped refusing would have been excused as a box
// property and left installed. That is the expensive direction of the two.
//
// So "was it asked" is carried by this mark on stdout and not by the exit
// code: upgradeRead counts an answer as the verb's only when a line of the
// output opens with it (upgradeRenderAsked). The exit codes are exactly the
// three the ADR names; what the mark adds is the fourth state the ADR
// thought the exit code already gave it.
const RenderProbeMark = "render-probe:"

// RunGatesRenderProbe is `posse gates render-probe [dir]` — ADR 0092 D4
// amendment 3 (ranger-base-qfhph), built on ranger-base-apf87.
//
// WHAT IT ASKS, and why that is a verb of its own. ADR 0023's hook wall has
// two halves: IDENTITY (are the bytes at the dispatch path this binary's
// render?) and BEHAVIOUR (does this binary's render refuse what it gates?).
// Identity is a property of a REPO — and of a copy that `posse upgrade`
// leaves behind on purpose (ADR 0092 D7), so after an install that changes
// the render it is stale by design and says nothing about the new binary.
// Behaviour is a property of the BINARY ALONE, the same in every repo, and
// it is the half D4 wants: a new binary whose render no longer refuses is
// broken, whatever any repo's hooks say. This verb is that half, asked
// directly, so the rollback decision rests on it instead of on identity.
//
// IT WRITES NO HOOK. Nothing is installed, nothing at the dispatch path is
// read, and the only writes are inside one private 0700 temp directory this
// call creates and removes (probeScratchDir). That is what makes it safe for
// `posse upgrade` to run twice per install, once through each binary, and
// safe for anyone to type in any repo.
//
// THE EXIT CODE IS THE ANSWER: 0 every render refused what it must, 1 one of
// them did not, 2 it could not be asked. Both the stdout line and the exit
// code are printed, because a human typing this wants words and the caller
// in upgradeverify.go wants a number — and see RenderProbeMark for why the
// number alone is not enough across two binaries.
//
// dir defaults to the posse source checkout D3.1 names, which is the tree
// `posse upgrade` reads everything else in. A dir that is not a git checkout
// is exit 2 and not exit 1: the renders are exec'd WITH THAT DIRECTORY AS
// THEIR CWD and both of them run git, so a non-repository is a probe that
// could not be taken rather than a render that failed.
func (a *App) RunGatesRenderProbe(dir string, w io.Writer) int {
	unasked := func(format string, args ...any) int {
		fmt.Fprintf(w, "%s could not ask — %s\n", RenderProbeMark, fmt.Sprintf(format, args...))
		return 2
	}
	if dir == "" {
		lag := a.LauncherOverFleet()
		if !lag.Known() || lag.Repo == "" {
			return unasked("no directory was named and the posse source checkout could not be resolved: %s", lag.Why)
		}
		dir = lag.Repo
	}
	dir = absResolve(ExpandTilde(dir))
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return unasked("%s is not a directory", AbbrevHome(dir))
	}
	// Not read for a hook path — nothing here looks at one — but because it
	// is git's own answer to "is this a checkout", and the renders need one
	// to run in.
	if _, err := hooksDir(dir); err != nil {
		return unasked("%s is not a git checkout, and both renders run git in the directory they are asked about", AbbrevHome(dir))
	}

	// The SAME render the install and the launch would write for this repo,
	// derived the one way (commitGuardLiterals), or the question being asked
	// is about some other binary's hook. A derivation this process cannot
	// complete degrades to no literals, exactly as probeL3HooksAsk does: a
	// value that cannot be rendered already failed its install loudly, and
	// the question here — does this body refuse an unqualified commit — is
	// not one the literals decide.
	visibility, _ := a.BeadsVisibility(hookRepo(dir))
	identity, _ := a.commitGuardLiterals(dir)
	commitRender := a.CommitGuardHook(visibility, a.OpsPatternSet(), identity...)

	prePushOK, commitOK, err := execOwnRendersAsked(dir, true, commitRender)
	if err != nil {
		return unasked("%v", err)
	}
	say := func(ok bool) string {
		if ok {
			return "refuses"
		}
		return "DOES NOT REFUSE"
	}
	fmt.Fprintf(w, "%s %s · pre-push %s · prepare-commit-msg %s\n",
		RenderProbeMark, AbbrevHome(dir), say(prePushOK), say(commitOK))
	if prePushOK && commitOK {
		return 0
	}
	// One line naming what it means, because this exit code is the one that
	// undoes an install and the delegate posts the output on the bead.
	fmt.Fprintf(w, "%s this binary's own render of a slot above no longer refuses the operation it gates (ADR 0023's behaviour half) — nothing installed anywhere is implicated, and nothing was written\n", RenderProbeMark)
	return 1
}

// l3DegradeLine is the full, ready-to-display Degraded entry for one slot:
// what posse cannot vouch for (foreign / stale / renderer regression), the
// remedy, and what protection is lost by consequence. ONE LINE: Degraded
// flows into session meta, a flat-file format with no quoting for embedded
// newlines (yamlflat.go) — a multi-line value silently truncates on
// read-back (measured, ranger-base-ujdg). The foreign case points at `posse
// gates install-hooks`, which prints the full paste-able chain prescription
// itself (installHook's Die, same text chainDispatcher renders) — this
// includes a foreign hook that happens to refuse everything: honest,
// because a black-box probe cannot tell that from a hook that refuses only
// the probe (the escape this ADR closes), and the launcher no longer runs
// it to find out.
//
// consequence is the CALLER's, and for prepare-commit-msg it is no longer a
// literal: commitGuardConsequence derives it from the installed body for the
// verdicts where posse is holding one (ranger-base-e78c4).
//
// home is the installed body's own stamp (ADR 0081 D2), read by the caller
// that already had to read that body to classify it; "" for every slot and
// every verdict that carries no stamp, which is all of them but one. It is a
// parameter rather than a read of its own so the switch below stays TOTAL:
// l3RedirectMismatch is worded away from here by l3DegradeLineIn because
// redirect mode re-words every identity failure, but a lone verdict composed
// somewhere else would leave the default arm quietly calling it a renderer
// regression.
func l3DegradeLine(slot, path, consequence, home string, v l3Verdict) string {
	switch v {
	case l3OtherHome:
		// NOT "ours but stale", and the clause that says so is the point:
		// the body is a current posse render of this same wall, written by
		// the home named here, and this home's render is not the one on the
		// commit path. The remedy is ownership, not freshness — a repo's
		// shared wall has one owning home — so the line names the home and
		// the ADR instead of prescribing an install-hooks that the other
		// home's next launch would stamp straight back.
		return fmt.Sprintf("L3 %s hook — %s — rendered by home %s, not by this one: a repo's shared commit wall has one owning home (ADR 0081 D2), so this is not ours gone stale — re-render it from whichever home should own it; %s", slot, AbbrevHome(path), AbbrevHome(home), consequence)
	case l3Unnameable:
		// NOT "ours but stale" and NOT "foreign": this line is the probe
		// saying it did not look. The remedy it prescribes is reach,
		// because an `install-hooks` typed from this same seat would
		// refuse for the identical reason (ADR 0082 D1 as amended).
		return fmt.Sprintf("L3 %s hook — %s — NOT MEASURED here: this process cannot read the instance directory the wall must name (ADR 0082 D1), so it cannot render the wall to compare — the installed wall may be intact and nothing here says otherwise; re-ask from a seat that can read that directory, or fix its mode; %s", slot, AbbrevHome(path), consequence)
	case l3Stale:
		return fmt.Sprintf("L3 %s hook — %s — ours but stale — run `posse gates install-hooks`; %s", slot, AbbrevHome(path), consequence)
	case l3Uninstalled:
		return fmt.Sprintf("L3 %s hook — %s — no hook installed at all; run `posse gates install-hooks`; %s", slot, AbbrevHome(path), consequence)
	case l3MemberGone:
		return fmt.Sprintf("L3 %s hook — %s — posse's chain dispatcher holds the slot and the member it runs first is missing — run `posse gates install-hooks`; %s", slot, AbbrevHome(path), consequence)
	case l3Foreign:
		return fmt.Sprintf("L3 %s hook — %s — foreign hook, posse cannot vouch for a hook it did not write; %s (run `posse gates install-hooks` to see the chain prescription)", slot, AbbrevHome(path), consequence)
	case l3Displaced:
		// path is the DISPLACED gate, not the dispatch path — the one fact
		// this line has that the foreign line does not, and the one a
		// reader cannot get anywhere else: the wall was installed and
		// correct, and is now sitting in that file instead of in the slot.
		// The slot itself is its sibling, named right here.
		//
		// Two displacements, and WHO moved the gate differs: bd renamed it
		// out of the slot, or posse's own chain put it at `posse-<slot>`
		// and a later bd install took the slot back in front of it. Same
		// verdict and same remedy — the gate is live, off the dispatch
		// path, and one `--chain` rebuilds the chain — so the only thing
		// that moves is the clause that says how it got there, because a
		// line saying bd MOVED ASIDE a file posse wrote sends the operator
		// looking for a rename nobody did (ranger-base-00a5l).
		if filepath.Base(path) == "posse-"+slot {
			return fmt.Sprintf("L3 %s hook — %s — posse's gate is here, behind a chain whose %s slot bd's own shim has TAKEN BACK: a later `bd hooks install` does this silently, and `bd init` and `bd import` run it themselves — run `posse gates install-hooks --chain` to rebuild the chain in front of bd's shim; %s", slot, AbbrevHome(path), slot, consequence)
		}
		return fmt.Sprintf("L3 %s hook — %s — posse's gate was MOVED ASIDE to this path and bd's own shim holds the %s slot beside it: `bd hooks install` does this silently, and `bd init` and `bd import` run it themselves — run `posse gates install-hooks --chain` to chain the gate back in front of bd's shim; %s", slot, AbbrevHome(path), slot, consequence)
	default:
		return fmt.Sprintf("L3 %s hook — %s — our own render did not refuse the operation (renderer regression); %s", slot, AbbrevHome(path), consequence)
	}
}

// commitGuardWorstCase is the prepare-commit-msg slot's STATIC consequence:
// every guard the slot has ever been described as carrying, named as lost.
// It is the honest answer for a verdict where posse is not holding a body
// of its own to compare — nothing installed, a foreign hook, a session
// hooks dir that is not this launch's — and it was the answer for every
// verdict until ranger-base-e78c4 measured what that cost: a config edit
// that added this instance's FIRST data_ceiling_patterns: block staled
// three repos' hooks at once, the wall named four guards, and the stale
// bodies carried three of them byte-for-byte (docs/notes.d/ranger-base-knux2.md,
// 0 removed / 324 added). One name of four was true and the operator paid
// a bead to find out which.
const commitGuardWorstCase = "the data ceiling, beads visibility, constitution-path and shared-index guards are not realized"

// commitGuardUnmeasured is commitGuardConsequence's clause for
// l3Unnameable, and it is neither the derived gap nor the worst case. The
// derived gap needs both bodies and there is no render to be one half of
// it; the worst case would say four guards are not realized, which is a
// claim about the installed body that this probe explicitly did not read.
// "Not measured" is the only honest clause, and it is the reason
// l3Unnameable gets one at all rather than falling to the default arm.
const commitGuardUnmeasured = "which of this wall's guards are in force is NOT MEASURED — the comparison was not made, so nothing here says any of them is missing"

// l3CommitGuard pairs one of the prepare-commit-msg slot's guards with the
// banner line its arm renders. The banner is the sentinel because it is the
// one string per arm that is already load-bearing for a human reading the
// file, and because the box-drawing prefix appears nowhere else in the body
// — prose in this hook cites another arm by NAME, never by its banner.
// TestL3CommitGuardBannersAreInTheRender is the pin: a renamed banner must
// red a test rather than silently report its guard as absent.
type l3CommitGuard struct{ name, banner string }

// l3CommitGuards is that table, in render order — which is also the order
// commitGuardWorstCase names the four it knows about. NOTES.md is the
// fifth: a guard the slot has carried since ADR 0022 §3 that the static
// line has never named. A derived line that left it out would under-report
// exactly the way the static one over-reported.
var l3CommitGuards = []l3CommitGuard{
	{"data ceiling", "─── the data ceiling (ADR 0050)"},
	{"beads visibility", "─── the beads visibility guard (rangerhq-hrz)"},
	{"constitution-path", "─── the constitution-path guard (ranger-base-ak3e)"},
	{"shared-index", "─── the shared-index guard (rangerhq-lmq9)"},
	{"NOTES.md", "─── the NOTES.md guard (ADR 0022 §3"},
}

// commitGuardConsequence is the consequence clause l3DegradeLine prints for
// the prepare-commit-msg slot. For the verdicts where the installed body is
// posse's own and ON the commit path it is DERIVED from both bodies;
// everywhere else it is commitGuardWorstCase, unchanged.
//
// render is this launch's render — the probe already has it, because
// identity was decided by comparing against it one line earlier.
func commitGuardConsequence(path, render string, v l3Verdict) string {
	var installed string
	switch v {
	case l3Stale, l3OtherHome:
		// l3OtherHome joins l3Stale rather than falling to the worst case
		// (ADR 0081 D2) because the question the clause answers is the same
		// one and the answer is sharper here, not weaker: that body is a
		// posse render, it is dispatched, and every guard in it is realized
		// — by another home's render of them. What a reader needs is which
		// of THIS home's guards are not in it, which is exactly the gap.
		// The reverse case, a guard that home renders and this one does not,
		// is not a loss and is named on neither side (l3GuardGap).
		// Re-read rather than thread the body out of l3Identity: this is
		// the degraded path, reached once per launch per failing slot, and
		// the alternative is a body parameter across every caller for a
		// string only this clause reads. A file that has gone since the
		// identity read is no body to diff, so it falls back.
		b, err := os.ReadFile(path)
		if err != nil {
			return commitGuardWorstCase
		}
		installed = string(b)
	case l3Unnameable:
		// ADR 0082 D1 as amended: no render, so no diff, and the worst
		// case would be a claim about a body this probe did not classify.
		return commitGuardUnmeasured
	case l3MemberGone:
		// Nothing at path, by construction: l3Identity reached this verdict
		// by asking hookSlotVerdict about the member and being told
		// l3Uninstalled. So the installed body is empty and every in-force
		// guard is genuinely absent — deriving it anyway is what drops the
		// name of a guard THIS instance does not render at all.
	default:
		// l3Uninstalled, l3Foreign, l3RedirectMismatch, and the renderer
		// regression where identity held and behavior did not: no body of
		// ours to compare, or nothing about the body to report. The static
		// worst case is honest there and stays.
		//
		// l3Displaced too, and it is the one case where a body of ours IS
		// readable — the displaced gate itself. Diffing it would answer the
		// wrong question: nothing in that file is on the commit path, so
		// every guard it carries is lost exactly as if it were not there.
		return commitGuardWorstCase
	}
	return l3GuardGap(installed, render)
}

// l3GuardGap is the diff, in one line (Degraded is ONE LINE — yamlflat.go,
// ranger-base-ujdg): which of the slot's named guards this render carries
// and the installed body does not.
//
// A guard THIS render does not carry is named on neither side. That is the
// half the static line got wrong from the other direction: an instance with
// no data_ceiling_patterns: renders no ceiling arm at all (dataCeilingCheck
// returns "" for an empty list), so an installed body without one has lost
// nothing by lacking it.
//
// What the present side does not claim is CURRENCY. The body failed
// identity by bytes, so a guard whose banner is there may still be an older
// render of itself — which is why its clause says where it is, not that it
// is current.
func l3GuardGap(installed, render string) string {
	var missing, present []string
	for _, g := range l3CommitGuards {
		switch {
		case !strings.Contains(render, g.banner):
			// Not in force this launch: see above.
		case strings.Contains(installed, g.banner):
			present = append(present, g.name)
		default:
			missing = append(missing, g.name)
		}
	}
	switch {
	case len(missing) == 0 && len(present) == 0:
		// This render carries no banner in the table, which no shipped
		// render does — the table and the render have drifted and the pin
		// is red. Say the worst case rather than "nothing is wrong".
		return commitGuardWorstCase
	case len(missing) == 0:
		return "no named guard is missing from the installed body — " + l3GuardClause(present) + " in it, this render's or an older one — so the drift is elsewhere"
	case len(present) == 0:
		return l3GuardClause(missing) + " not realized"
	}
	return l3GuardClause(missing) + " not realized; " + l3GuardClause(present) + " present in the installed body, this render's or an older one"
}

// l3GuardClause renders a guard list as the sentence fragment the Degraded
// line needs: "the X guard is", "the X, Y and Z guards are".
func l3GuardClause(names []string) string {
	if len(names) == 1 {
		return "the " + names[0] + " guard is"
	}
	return "the " + strings.Join(names[:len(names)-1], ", ") + " and " + names[len(names)-1] + " guards are"
}

func (a *App) probeL3Hooks(dir string, wantPrePush bool) l3HookProbe {
	return a.probeL3HooksIn(dir, wantPrePush, nil)
}

// commitGuardHomeVerdict refines l3Stale with the one fact the bytes cannot
// carry: WHOSE render is installed (ADR 0081 D2). It answers l3OtherHome,
// and the home named, when the installed commit guard's stamp names a home
// that is not this one; otherwise it hands back the verdict it was given and
// no home at all.
//
// Only l3Stale is refined. l3Held is this home's own render by definition;
// l3Foreign and l3Displaced are bodies posse will not vouch for, and a stamp
// read out of one would be a claim made on behalf of a file posse did not
// write; l3Uninstalled and l3MemberGone have no body to read.
//
// A re-read of the file, on the same path and for the same reason
// commitGuardConsequence re-reads it: this runs once per launch per failing
// slot, and the alternative is threading a body through every caller of
// l3Identity for a string two clauses read. A body that has gone since the
// identity read is no stamp to trust, so it stays l3Stale — the verdict that
// prescribes a repair, which is the safe way to be wrong here.
//
// An UNSTAMPED body stays l3Stale, and that is ADR 0081 D3 case 4 rather
// than a default: every body installed before this ADR has no stamp, so the
// first launch per repo re-stamps it and says so once. Reading it as another
// home's would leave every repo on the box reporting a home nobody can name.
//
// samePath, not string equality: this home's spelling of itself and the
// spelling the stamping process used can differ by a symlink (/tmp against
// /private/tmp is the one that bites tests first) or by a trailing element,
// and a wall read as foreign because of that would be a finding about path
// spelling printed as a finding about ownership.
func (a *App) commitGuardHomeVerdict(v l3Verdict, path string) (l3Verdict, string) {
	if v != l3Stale {
		return v, ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return v, ""
	}
	stamp := commitGuardHomeOf(string(b))
	if stamp == "" || samePath(stamp, a.Home) {
		return v, ""
	}
	return l3OtherHome, stamp
}

// OwnsCommitWall answers ADR 0081 D1: this home owns the repo at dir's
// SHARED commit wall iff its own `beads_visibility:` marks that repo. No new
// key and no new state — `beads_visibility:` is the list the config itself
// calls the hook wall's repo list, and BeadsVisibility already reports a repo
// nobody listed as VisibilityUnmarkedSource.
//
// hookRepo, for the reason every other caller here uses it: the file lands in
// the COMMON hooks dir, so the repo whose wall this is, is the main checkout
// and never the session worktree launched into it. A `beads_visibility:` key
// names a repo the operator declared, so a worktree path could only ever fall
// through to unmarked — which would read every worktree launch into a listed
// repo as a launch this home does not own (ranger-base-up22, one question
// over).
//
// It says nothing about whether the wall is INSTALLED or whose render is in
// it. Ownership is a fact about config; what is on disk is the stamp's
// question (D2), and D3 is where the two meet.
func (a *App) OwnsCommitWall(dir string) bool {
	_, source := a.BeadsVisibility(hookRepo(dir))
	return source != VisibilityUnmarkedSource
}

// sharedCommitWallWrite is ADR 0081 D3's write rule: may this launch write
// the repo at dir's shared commit-guard slot, and if not, which home does
// that wall belong to.
//
// Asked of the PRE-HEAL probe rather than of the filesystem, so the decision
// and the line the launch prints about it are the same reading (herdrback
// probes before it installs, ranger-base-2mogn). The four conditions D3
// lists are four states of that one verdict, which is why this is one
// question asked of it and not four reads of the file:
//
//	l3Uninstalled, l3Foreign, l3Displaced,     no posse commit guard there
//	l3MemberGone                               (D3 case 1 — and a foreign
//	                                           hook is refused by installHook
//	                                           anyway, ADR 0002 §3)
//	l3Held                                     our own current render, stamp
//	                                           and all (case 3)
//	l3Stale                                    ours by marker: the stamp is
//	                                           this home's, or there is none
//	                                           at all (cases 3 and 4 — case 4
//	                                           is the one-shot migration of
//	                                           every body written before this
//	                                           ADR)
//	l3OtherHome                                another home's current render:
//	                                           written only if this home owns
//	                                           the repo (case 2)
//
// So the whole rule is "every verdict but l3OtherHome, plus l3OtherHome when
// D1 says this home owns it". Two owners is D6's misconfiguration, made
// visible rather than refused: the owner writes, the last writer wins, and
// the stamp now makes every reader name the other home.
//
// A dir that is not a repository answers "write": there is no wall there to
// belong to anyone, and the install's own error is a better report of that
// than a predicate's silence.
func (a *App) sharedCommitWallWrite(dir string, pre l3HookProbe) (write bool, stamp string) {
	if !pre.Repo || pre.CommitGuardVerdict != l3OtherHome || a.OwnsCommitWall(dir) {
		return true, ""
	}
	return false, pre.CommitGuardHome
}

// ForeignCommitWallOwner asks ADR 0081 D3's write rule — the SAME predicate
// the launch asks, not a second copy of it — on behalf of a caller that holds
// no probe of its own. Both callers are the same shape: one directory, one
// write to make, and no session to render a redirect for, so the only two
// answers either needs are "write" and "whose wall this is".
//
//	D4  `posse gates install-hooks` with an explicit target (cmd/posse)
//	D7  CommitQueueJSONL, before it reconciles the queue repo's slot
//	    (queuejsonl.go) — the third writer of a shared wall, and the one
//	    where a non-write refuses the commit rather than redirecting it
//
// It answers stamp == "" when this home may write the repo at dir's shared
// commit-guard slot, and otherwise the absolute home the installed body is
// stamped by (D2), together with the repo whose wall that is. The repo is
// returned rather than left to the caller because it is hookRepo's answer —
// the main checkout, since the file lands in the COMMON hooks dir — and a
// refusal that named the session worktree it was typed in would name a
// directory whose `beads_visibility:` line nobody can write (ranger-base-up22).
//
// The probe is identity-only (l3AskIdentity). Ownership and the stamp are
// per-repo identity facts; the behavior half execs this binary's own render
// over the repo's index, which asks whether THIS BINARY's renderer still
// refuses — a question about the binary, identical in every repo, and not one
// a write rule has any use for.
func (a *App) ForeignCommitWallOwner(dir string) (stamp, repo string) {
	write, stamp := a.sharedCommitWallWrite(dir, a.probeL3HooksAsk(dir, false, nil, l3AskIdentity))
	if write {
		stamp = ""
	}
	return stamp, hookRepo(dir)
}

// l3Ask is how much of ADR 0023's question one probe asks.
type l3Ask int

const (
	// l3AskBoth is the ADR's own pair and every caller that decides
	// anything: identity at the dispatch path, then behavior — our own
	// render, exec'd fresh, still refuses.
	l3AskBoth l3Ask = iota
	// l3AskIdentity drops the behavior half, for a reader that runs on a
	// TICKER rather than at a launch.
	//
	// MEASURED 2026-10-09, darwin 25.4.0, this box, over the four repos its
	// `beads_visibility:` declares: the pair costs 3.41/3.54/3.62s a sweep
	// and identity alone costs 375/396/393ms, because the behavior half
	// execs the render once per repo and that render runs git over the
	// repo's own index. `posse status` pays it once, but the cockpit ticks
	// its governance block every 30s and the pulse every two minutes, and
	// 3.5s of hook execs per tick is not a price a reading may charge.
	//
	// WHAT THE DROP COSTS, said here so nobody reads the cheaper sweep as
	// the same reading: the behavior half catches a RENDERER regression — a
	// broken /bin/sh, a render that no longer refuses — which is a property
	// of this BINARY and not of the box, identical in every repo, and it is
	// already asked at every launch (herdrback) and once per watch loop
	// (ReportHookWall). Identity alone is what catches the per-repo facts: a
	// foreign hook holding the slot, ours gone stale, nothing installed at
	// all. Those are the ones a governance row is about, and the ones no
	// other reader asks on a schedule.
	l3AskIdentity
)

// probeL3HooksIn is probeL3Hooks with ADR 0052 D3's redirect mode: red
// non-nil says this launch's git does NOT dispatch from `git rev-parse
// --git-path hooks` — the session env aims it at the dir posse rendered
// (D2) — so identity is asked THERE, of files posse wrote, rather than at
// the managed path, of files posse may not write and never will. The
// behavior half (execOwnRenders) is unchanged: it execs our own render from
// a private temp file and never the file at any dispatch path, so it has
// nothing to learn from where git would have found one.
func (a *App) probeL3HooksIn(dir string, wantPrePush bool, red *l3Redirect) l3HookProbe {
	return a.probeL3HooksAsk(dir, wantPrePush, red, l3AskBoth)
}

// probeL3HooksAsk is probeL3HooksIn with the ask (l3Ask) made explicit.
func (a *App) probeL3HooksAsk(dir string, wantPrePush bool, red *l3Redirect, ask l3Ask) l3HookProbe {
	hooks, err := hooksDir(dir)
	if err != nil {
		return l3HookProbe{}
	}
	r := l3HookProbe{Repo: true, PrePush: !wantPrePush, HooksDir: hooks}
	if red != nil {
		hooks = red.Hooks
		r.HooksDir, r.Managed = red.Hooks, red.Managed
	}

	// hookRepo for the same reason the installers use it, doubled: identity
	// is byte-for-byte, so a probe that resolves the mark differently from
	// the install two lines above it in herdrback reads every worktree
	// launch in a marked repo as "ours but stale" (ranger-base-up22).
	visibility, _ := a.BeadsVisibility(hookRepo(dir))
	// The SAME set, and the SAME derived literals — identity AND crew — the
	// install stamps with, or an instance that adds a pattern, or that
	// staffs a new lane, reads as "ours but stale" on every launch (the identity
	// half of ADR 0023 is byte-for-byte).
	//
	// A DERIVATION ERROR IS NOT ONE CLASS, and telling the two apart is
	// ADR 0082 D1's amendment (ranger-base-8j070, off ranger-base-g6bs7):
	//
	//   A literal that cannot be RENDERED (one carrying a single quote) is
	//   a property of the VALUE — every process derives the same bad value
	//   — so an install that hit it already failed loudly, and this probe
	//   degrades to no literals rather than reporting it, as it always has.
	//
	//   A path this process cannot NAME (errPathUnnameable: the instance
	//   directory is there and open() answers EACCES) is a property of
	//   THIS PROCESS. The install that wrote the wall may have had the
	//   reach this probe lacks, so degrading to no literals would compare
	//   the installed wall against a render short two of its lines and
	//   call it "ours but stale" on every launch — ranger-base-k9x8n's
	//   defect reached through privilege instead of through the caller's
	//   spelling, which is what degrading SILENTLY buys. There is nothing
	//   to compare, so the probe does not pretend to: l3Unnameable below,
	//   which is neither held nor stale.
	identity, derr := a.commitGuardLiterals(dir)
	unnameable := errors.Is(derr, errPathUnnameable)
	commitRender := a.CommitGuardHook(visibility, a.OpsPatternSet(), identity...)

	var prePushPath string
	if wantPrePush {
		r.PrePushVerdict, prePushPath = l3IdentityIn(red, hooks, "pre-push", PrePushHook, prePushMarker)
	}
	var commitPath string
	r.CommitGuardVerdict, commitPath = l3IdentityIn(red, hooks, "prepare-commit-msg", commitRender, sharedIndexMarker)
	// ADR 0081 D2: the bytes already said this body is not ours; the stamp
	// says whose it is. Asked only of the commit guard, because it is the
	// only body that carries a stamp — pre-push takes no home input (D5) and
	// the redirect dir has no stale verdict to refine.
	r.CommitGuardVerdict, r.CommitGuardHome = a.commitGuardHomeVerdict(r.CommitGuardVerdict, commitPath)
	if unnameable {
		// The identity CLAIM is withdrawn and nothing else is. The two
		// reads above still happened and are still what names commitPath
		// for the degraded line; their verdict is discarded because it was
		// reached against a render this process knows is incomplete, and
		// the stamp refinement is dropped with it (it only ever sharpens
		// l3Stale). The behavior half below is unaffected: it execs THIS
		// binary's own render out of a temp file and asks whether it
		// refuses, which is a property of the binary and not of the
		// instance path.
		r.CommitGuardVerdict, r.CommitGuardHome = l3Unnameable, ""
	}

	// An ask that skips the behavior half reads as "not asked" and never as
	// "it failed": the verdict below is then identity's alone, and the
	// renderer-regression arm of l3DegradeLine is unreachable — which is
	// correct, because nothing looked.
	prePushBehavior, commitBehavior := true, true
	if ask == l3AskBoth {
		prePushBehavior, commitBehavior = execOwnRenders(dir, wantPrePush, commitRender)
	}

	r.PrePush = !wantPrePush || (r.PrePushVerdict == l3Held && prePushBehavior)
	r.CommitGuard = r.CommitGuardVerdict == l3Held && commitBehavior

	if wantPrePush && !r.PrePush {
		r.PrePushDegraded = l3DegradeLineIn(red, "pre-push", prePushPath, "this layer is not realized", "", r.PrePushVerdict)
	}
	if !r.CommitGuard {
		r.CommitGuardDegraded = l3DegradeLineIn(red, "prepare-commit-msg", commitPath,
			commitGuardConsequence(commitPath, commitRender, r.CommitGuardVerdict), r.CommitGuardHome, r.CommitGuardVerdict)
	}
	// The forward-completeness arm, and the reason it is separate from the
	// two slots above: what a missing dispatcher costs is not a posse gate
	// but the EMPLOYER's hook (M4 — a slot the redirect dir lacks is
	// skipped), so it can be true while both of posse's slots hold.
	if red != nil {
		r.Forward = redirectForwardGaps(red.Hooks, red.Managed, wantPrePush)
	}
	return r
}

// deniesUnqualifiedCommit reports whether the PID's deny list carries the
// L1 half of the same wall — a negative `git commit` rule. The hook itself
// is not keyed on it (the shared tree, not the PID, is what makes the
// commit unsafe); parity reads this to name the second layer.
func deniesUnqualifiedCommit(deny []string) bool {
	return rulesDenyUnqualifiedCommit(ParseShimRules(deny)["git"])
}

// rulesDenyUnqualifiedCommit is the same question asked of already-parsed
// rules, which is the form renderShim and renderContinueWall hold.
func rulesDenyUnqualifiedCommit(rules []shimRule) bool {
	for _, r := range rules {
		if r.Unless != "" && len(r.Words) > 0 && r.Words[0] == "commit" {
			return true
		}
	}
	return false
}
