package posse

// Gates L2 — the seatbelt tier (ADR 0002 §3): the runtime command runs
// under `sandbox-exec -f RHQ_HOME/state/gates/<persona>/seatbelt.sb`, a
// profile that denies file-write* everywhere except what a persona
// session legitimately writes: the repo (unless the PID denies Edit/
// Write — then only its .beads/), the persona's memory dir, the LAUNCHING
// runtime's own state and no other runtime's (state_dir:, ADR 0012 D4 —
// narrowed from the union of all three built-ins by ranger-base-9fl),
// posse's own state dir under the home it resolved, TMPDIR, the gates dir
// (for refusals.log), /dev, the atomic-write siblings of any grant that
// names a FILE (SeatbeltSiblings, ranger-base-cypy1), and the PID's
// `writable:` extras. What it never grants is the rest of the home:
// after ADR 0015 §2 that is the promoted constitution, and a promoted copy
// stays in force because no session can write it. This is the only
// runtime-proof file gate: it realizes Edit/Write-class denies on any
// runtime, model behind it notwithstanding. sandbox-exec is deprecated by
// Apple but is what codex itself ships on today; its successor is the
// container tier.

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
)

// SeatbeltAvailable reports whether this HOST can run the seatbelt tier.
// Deliberately a host question and not a process one: what it gates is a
// session posse is about to launch, and that session's `sandbox-exec` is
// typed into a herdr pane (startPlanned's PaneRun), so it runs in herdr's
// process tree and not in this one's sandbox. A posse command run inside a
// caged persona session may not apply a profile itself and can still launch
// a caged session — those are two different questions, and the second one
// is sandboxApplyRefusal below (ranger-base-heur).
//
// SO THE LOOKUP STAYS THIS PROCESS'S GATED $PATH, and this is the one member
// of its class that keeps it (ranger-base-npqem). A probe for a name a
// shipped protocolCmd/protocolBin site execs otherwise has to read ADR 0077
// D3's gates-free PATH, or it answers true where the resolution refuses
// (ranger-base-g1xnt filed Bd.Available, ranger-base-d0nyb the rest). The
// binary THIS answer is about is not one of posse's own children: it is the
// `sandbox-exec` startPlanned types into a herdr pane, which runs in herdr's
// process tree carrying the seat's PATH, so the gated lookup is the one that
// matches how it will be resolved. A gates-free probe here would answer a
// question neither AvailableCages[CageSeatbelt] nor the launch gate asked.
//
// What DID need the other PATH is sandboxApplyProbe below, which execs
// sandbox-exec in THIS process through protocolCmd — and since
// ranger-base-npqem it resolves its own binary rather than reading this
// answer as a licence.
func SeatbeltAvailable() bool {
	if runtime.GOOS != "darwin" {
		return false
	}
	_, err := exec.LookPath("sandbox-exec")
	return err == nil
}

// The table fill this used to do is wall.go's init now, which asks the same
// question for both mechanisms (ADR 0080 D16). This answer is still one of
// its two inputs, and still exported, because the launch gate and the
// reachability probe ask it directly.

// sandboxApplyProbeProfile is what the probe below applies: everything
// allowed and one deny on a path that is not there, so the child it wraps
// is constrained in no way that matters and the only thing measured is
// whether the kernel accepted the apply at all.
//
// The deny is not decoration. MEASURED over all four corners on darwin
// 25.4.0 (ranger-base-xjw9, TestQASandboxApplyProbeGrid): a deny in EITHER
// profile refuses the nested apply, so under a lenient allow-default
// wrapper a lenient probe reports "sandboxable" while every profile
// SeatbeltProfile actually emits — it carries `(deny file-write*)`
// unconditionally — is refused. A probe has to be shaped like the thing it
// predicts.
const sandboxApplyProbeProfile = `(version 1)
(allow default)
(deny file-write* (subpath "/nonexistent-rhq-sandbox-apply-probe"))
`

// sandboxApplyRefusal is "" when THIS PROCESS was MEASURED able to apply a
// seatbelt profile, and otherwise a sentence saying why that was not
// established. Usually the kernel's own words, because usually it may not:
//
//	$ sandbox-exec -p '(version 1)(allow default)' /usr/bin/true
//	sandbox-exec: sandbox_apply: Operation not permitted
//
// A posse command run inside a caged persona session is in exactly that
// position — sandbox-exec is still on PATH there (measured, ranger-base-xjw9)
// and the kernel refuses the nested apply outright. Every check posse
// performs BY applying a profile has to ask this before it believes its own
// result: the reachability probe (reachability.go) reported the refusal as
// a store of record the profile denies, which is a finding about the grant
// drawn from a measurement that never happened, and it degraded the launch
// (ranger-base-heur).
//
// "" IS A PERMISSION — every caller reads it as "go ahead and believe what
// you are about to measure" — so only a measurement may produce it, and
// anything that stops the probe short answers with a reason instead
// (ranger-base-npqem). "Could not ask" is not "may apply".
//
// A variable so a test can drive both answers on a kernel that only gives
// one; liveSandboxApplyRefusal is what production runs.
var sandboxApplyRefusal = liveSandboxApplyRefusal

var (
	sandboxApplyOnce sync.Once
	sandboxApplyWhy  string
)

// liveSandboxApplyRefusal asks the kernel, once per process: the answer can
// only change by this process gaining a sandbox, which posse never does to
// itself, and the reach probe would otherwise pay for a fork per target.
//
// The memo and the asking are two functions so that a pin can drive the ask
// on a fixture PATH: by the time any test calls THIS one, whatever called it
// first in the binary has already cached the box's own answer, and a
// sync.Once cannot be re-armed (ranger-base-npqem).
func liveSandboxApplyRefusal() string {
	sandboxApplyOnce.Do(func() { sandboxApplyWhy = sandboxApplyProbe() })
	return sandboxApplyWhy
}

// sandboxApplyProbe is that ask, unmemoized — and it resolves its own binary
// before it runs it, against the same gates-free PATH the run uses (ADR 0077
// D3).
//
// It has to, because the exec below is one of posse's own children and the
// probe above it is not. protocolCmd puts a protocolBin refusal on cmd.Err,
// so CombinedOutput comes back `out ""`, `err "sandbox-exec: executable file
// not found outside posse's gates dirs …"` having forked nothing — and at
// this call site a non-apply error is DROPPED by design (see below). What
// came out the other end was the one answer no caller may be handed on a
// guess: "", which reads as "this process may apply a profile".
//
// MEASURED 2026-11-01 (darwin 25.6.0, the filing seat's ranger-base-d0nyb
// worktree at main 0861d88d) with PATH = one gates bin dir holding a
// `sandbox-exec` shim plus one ordinary dir holding none:
// SeatbeltAvailable() true (it found the shim), protocolCmd out "" and that
// error, isSandboxApplyRefusal("") false, sandboxApplyWhy "". So the
// abstention ranger-base-heur added
// did not fire and reachability.go believed a measurement that never
// happened — heur's own failure, one layer further out, and this time silent
// and PERMISSIVE (ranger-base-npqem).
//
// NOT the question SeatbeltAvailable answers, which is why the fix is here
// and not one line up there: that one is about the sandbox-exec a herdr pane
// will type, and reads this process's gated PATH on purpose. Two probes, two
// different binaries, each now resolved the way the thing it predicts is
// run.
//
// The early "" on a host with no sandbox-exec at all is a don't-care rather
// than a permission: every caller asks SeatbeltAvailable first and the
// seatbelt tier is unavailable there, so nothing reads this answer.
func sandboxApplyProbe() string {
	if !SeatbeltAvailable() {
		return ""
	}
	if _, err := protocolBin("sandbox-exec"); err != nil {
		return "could not ask: " + err.Error()
	}
	out, err := protocolCmd(exec.Command("sandbox-exec", "-p", sandboxApplyProbeProfile, "/usr/bin/true")).CombinedOutput()
	if err == nil {
		return ""
	}
	// Only an apply refusal is ours to abstain on. Anything else — no
	// /usr/bin/true, a profile this OS version rejects — is a real problem
	// with this host, and the check that meets it should report it as itself
	// rather than disappear into an abstention. (A missing sandbox-exec is no
	// longer in that set: it is answered above, where it can be told apart
	// from a host problem.)
	if s := strings.TrimSpace(string(out)); isSandboxApplyRefusal(s) {
		return s
	}
	return ""
}

// isSandboxApplyRefusal separates the kernel refusing the APPLY from the
// sandboxed child being refused a WRITE. The first is sandbox-exec's own
// `sandbox_apply: Operation not permitted` and means nothing was measured;
// the second is the shell's `Operation not permitted` on a path, and is the
// finding the reachability row exists to make. Both carry the same three
// words, which is how one was read as the other.
func isSandboxApplyRefusal(s string) bool {
	return strings.Contains(s, "sandbox_apply")
}

// sbQuote quotes a path for SBPL (double-quoted string, backslash-escaped).
func sbQuote(p string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(p) + `"`
}

// sbSiblingRegex renders the SBPL pattern matching every path that extends
// p with a dot and something — `<p>.lock`, `<p>.tmp.<pid>.<hex>`,
// `<p>.backup` — and nothing else. NOT p itself: the base is granted by its
// own `(subpath …)` entry or it is not granted at all, so this adds
// siblings and never a root (siblingBases, and the property
// ConstitutionGrants below is extended to check).
//
// The dot is load-bearing and MEASURED (2026-09-02, darwin 25.4.0, four
// arms on one fixture): a bare prefix `^<p>` also grants `<p>Xlock` and
// `<p>` itself — the shape that would hand a `~/.codex` grant this box's
// `~/.codexbar` and a `~/.grok` grant its `~/.grokbot`, both of which
// exist. Anchored at `\.` those are refused and only the sibling
// namespace is allowed.
//
// `#"…"` is NOT the same lexer as `"…"`, also measured: it passes
// backslashes through raw to the regex engine (an sbQuote-style `\\.`
// reaches it as an escaped backslash and matches nothing), and it has no
// escape for a `"` at all — a quote in the path ends the literal and
// sandbox-exec refuses the whole profile at parse time ("unbound
// variable"). So the base is regexp-quoted, never sbQuote'd, and a path
// carrying a `"` is dropped upstream rather than rendered here.
func sbSiblingRegex(p string) string {
	return `#"^` + regexp.QuoteMeta(p) + `\."`
}

// SeatbeltCarveOut is the profile's trailing block: what stays unwritable
// however wide the allow block above it got (ranger-base-h15, and ADR 0014
// §3's slot — a PID's path-scoped denies join Deny here).
//
// It exists because the allow block cannot be made narrow enough. `cwd` is
// granted whole to any PID that does not deny Edit/Write, and a session
// dispatched into the constitution repo is handed `posse/agents` inside an
// ordinary project grant (ranger-base-6ne, and measured again on
// ranger-base-0djg). Since the ADR 0015 cutover the home is a real
// directory — only `home/personas` is a symlink into the repo (§5's named
// exception) — so `posse/agents` there is the DRAFT, not the live PIDs
// every gate is rendered from (those sit under `home`, ranger-base-eqy7g).
// Narrowing the grant is not available: the session is there to work in
// that tree.
//
// The four lists are four different SBPL shapes and are kept apart for
// that reason, not for tidiness:
//
//   - Deny: subpaths, denied after the allow. MEASURED (2026-08-28, macOS
//     26.4): a trailing deny beats an enclosing allow for touch, `sed -i`,
//     python, rm, mkdir — and a `subpath` naming a FILE (promoted.json)
//     denies that file. Same last-match-wins as ADR 0014 §3 measured for
//     the path-scoped case.
//
//   - Seal: literals on the directories an allowed rename could carry a
//     denied tree out from under its own deny. `mv rhq rhq2` is a write on
//     `rhq`, which the allow grants and no subpath deny below it names, and
//     the constitution is then writable at a path the profile never heard
//     of — MEASURED, allowed before the seal and refused after. A literal
//     deny on the directory does not stop writes INSIDE it (measured:
//     touch/mkdir/rm in `rhq` still pass), so this costs nothing.
//
//   - Keep: literals re-allowed after the deny, because the gates dir the
//     deny closes is also where the session's own audit trail lands: L1's
//     `refusals.log` and the gate shell's `shell.log`. Both are appended to
//     from INSIDE the cage, and both are created on first append —
//     measured: a `literal` allow under a denied subpath creates and
//     appends. Nothing else in that directory (the shims, seatbelt.sb, or
//     another persona's dir) comes back.
//
//   - DenyRead: literals denied `file-read*` (ranger-base-hw18, ADR 0019
//     D2 item 3) — not a subtree, because the only thing worth walling is
//     the credential file itself, not the directory it sits in (a
//     runtime's own state dir is still granted `file-write*` above and
//     needs no read wall at all). Computed by credentialReadDenyLiterals,
//     which is where the runtime-aware reasoning and the GOOS shape live.
//     Unlike Deny/Seal/Keep this list answers no question about the
//     allow block above it: nothing in this profile ever allows a read,
//     so there is nothing for it to outvote — it stands alone in its own
//     `(deny file-read* …)` block (SeatbeltProfile) rather than joining
//     the write carve-out's last-match-wins trick.
//
// A hardlink needs no rule of its own, and the profile deliberately does
// not carry one: `ln <denied>/x ./x` into a granted directory is REFUSED by
// the file-write* deny already — measured, under both spellings of the
// path, with the error on the destination. An earlier reading of this said
// otherwise; that measurement had renamed the tree in an earlier probe, so
// the source it linked was no longer under the deny.
//
// The residual the tier cannot close is unchanged and named in ADR 0025:
// SBPL cannot tell an append from a truncation, so the session a log
// records can still forge it. The deny takes the log out of reach of every
// OTHER persona's session, which is what item 2 of the bead asked for.
//
// DenyFile is the one field that is not a list of its own: it says which
// Deny entries their PRODUCER means as a FILE, and it exists because the
// other mechanism of this tier has to know (ranger-base-ppnds, finding 1 of
// the verify at ranger-base-vnp01).
//
// SBPL never needed it. `(deny file-write* (subpath "<path>"))` is the same
// statement whether the path is a file, a directory or absent, and the
// profile says nothing about paths that are not there. A MOUNT has to be
// made of something: bwrap can only bind a source that exists, so BwrapArgs
// creates an absent deny on the host before it mounts it, and a path's KIND
// is then a thing the launcher writes into the shared repo in the seat's
// name. It cannot work the kind out — an absent path's shape is exactly what
// cannot be stat'd — and it must not guess, because at these paths a guess
// is `mkdir -p <gitdir>/config.lock` and `git config` then dies at
// `error: could not lock config file` for every reader of that repo, not
// only for the seat (the five costs are measured in BwrapArgs' own comment).
//
// So the producers say. They are the only ones who know: sessionGitConfigFiles
// names a config file and its lockfile, sessionWorktreeIdentityFiles names
// five pointer files, HomeConstitutionFiles names config.yaml and the promote
// manifest — all of them FILES by construction, several of them absent on
// every healthy repo. Everything else in Deny is a directory a session writes
// INTO, which is what the unmarked case means.
//
// It is a SUBSET of Deny and never a list beside it: an entry here that is
// not in Deny denies nothing, and the mount order is Deny's. Marking a
// directory file-shaped costs a deny its mount when the path is absent, so
// the rule for a new producer is the producer's own question — "is this a
// path a session writes into, or a path a session writes" — and not a guess
// at this call site.
type SeatbeltCarveOut struct {
	Deny     []string // subpaths no grant above may reach
	Seal     []string // directories whose rename would carry a Deny path away
	Keep     []string // literals re-allowed after the deny
	DenyRead []string // literal files no session may file-read*, whatever grants it
	DenyFile []string // the Deny entries their producer means as FILES (see above)
	Seed     []string // the DenyFile entries the launcher creates when absent (see Seeded)
	// Mask is the DenyFile entries bwrap covers with /dev/null instead of
	// with themselves, present or absent, and never seeds (see Masked).
	// Seatbelt renders them as the plain Deny they also are.
	Mask []string
	// Anchor is the Deny DIRECTORIES bwrap keeps non-empty: before the
	// mount, the launcher seeds an empty wallAnchorName file inside each one
	// (see Anchored). Seatbelt renders them as the plain Deny they also are.
	Anchor []string
	// Hide is the directories a seat sees EMPTY, whatever is in them on the
	// host: the user runtime dir and nothing else today (bwrapRuntimeDirs,
	// ranger-base-ludpp). Like Seed, the bwrap mechanism needs it and
	// seatbelt has no spelling for it — a mount namespace can put an empty
	// tmpfs over a directory, an SBPL path rule cannot stop a connect(2) on
	// a socket the profile can read. Filled by bwrapRender only, so the
	// seatbelt profile never sees it; the darwin side of the same question
	// is its own bead.
	Hide []string
	// Tmp is the host directory bwrap binds over /tmp, so a seat writes its
	// own temp files and never the host's shared /tmp (SeatTmpDir,
	// ranger-base-7wdb7). bwrap-only like Hide, filled by bwrapRender; ""
	// leaves /tmp as the write set says. The darwin side is its own bead.
	Tmp string
	// Private is the members of a SHARED write grant that a seat gets a copy
	// of its own: bwrap binds each Src (a per-seat host dir) over its Dst, so
	// the seat writes there and never sees what other seats wrote at Dst
	// (claudePrivateSessionState, ranger-base-5632o). bwrap-only like Tmp,
	// filled by bwrapRender.
	Private []PrivateBind
	// Narrow is ORDERED write rules rendered between the allow block and the
	// trailing deny, each outvoting the one before: claude's projects/ denied,
	// the seat's own key reopened, its memory/ denied again
	// (seatbeltProjectsNarrow, ranger-base-r2uxm). Seatbelt-only: bwrap says
	// the same with in-place binds in Private, and bwrapRender clears this.
	// Above the carve-out's Deny, so a trailing deny still has the last word
	// over anything a reopen here names (ADR 0001, deny wins).
	Narrow []SeatbeltNarrow
	// DenyAll is subpaths denied READ AND WRITE, rendered after everything
	// else so no grant or reopen outvotes them: claude's sessions/ peer
	// registry (claudeSessionsRegistry, ranger-base-yaha3), its prompt
	// history and paste cache (claudePromptHistory, ranger-base-wj93u), and
	// its served-catalog cache beside the box's retention throttle
	// (claudeCacheAndCleanupMarker, ranger-base-mbcbv).
	// Seatbelt-only
	// like Narrow: bwrap gives the same member a private bind, and
	// bwrapRender clears this.
	DenyAll []string
	// SSHDir is the ~/.ssh directories a seat that is not the pusher reads
	// NOTHING in but sshDirAllowlist (ranger-base-12ggv): an allowlist over
	// the directory, so a key no ssh config names is unreadable too —
	// DenyRead's list is ssh's own resolution and cannot see one. Both
	// mechanisms render it: bwrap as an empty tmpfs with the allowlist
	// re-bound, seatbelt as a subpath read deny with literal allows AFTER it
	// (last match wins). Filled by withSSHKeyReadDeny, beside the key list.
	SSHDir []string
	// DenyReadDir is directories no seat reads ANYTHING under, with nothing
	// bound back: SSHDir's shape without its allowlist. The rex tsnet node's
	// state today (withRexNodeReadDeny, ranger-base-k06gw). Both mechanisms
	// render it: bwrap as an empty tmpfs, seatbelt as a subpath read deny
	// after every read allow.
	DenyReadDir []string
	// DenyReadDirMake is the DenyReadDir entries bwrap CREATES when they are
	// absent, 0700, so the tmpfs has a directory to cover and a credential
	// written during the seat's life lands inside the mask instead of at a
	// readable name (see MakesDenyReadDir, ranger-base-bncbk). Seatbelt needs
	// no such list: a subpath read deny covers a path that is not there.
	DenyReadDirMake []string
	// DenyConnect is paths no seat may connect(2) to a unix socket at:
	// grok's leader and daemon sockets today (grokSocketPaths). It is the
	// ONE field about an operation that is not a file operation at all —
	// connecting to a pathname socket is `network-outbound` in SBPL, which
	// no file-read* or file-write* rule above it reaches and nothing in this
	// profile ever allows by name. So it needs no last-match-wins position
	// against the blocks above; it is rendered last anyway, which is the
	// cheaper invariant to keep (SeatbeltProfile).
	//
	// Seatbelt-only, like Narrow and DenyAll: the other mechanism answers
	// the same question with a mount and a Linux wall of its own, and
	// bwrapRender clears this.
	//
	// ASSUMED, NOT MEASURED: that the kernel resolves the path at CONNECT
	// time, so a socket bound after the seat launched, or unlinked and
	// re-bound at the same name, is refused too. That is the whole property
	// the field is worth anything for, and this box is Linux — there is no
	// darwin host behind this render. The live pin that measures it, with a
	// control arm, is seatbeltunixconnect_qa_test.go; on a non-darwin host
	// it reads NOTHING MEASURED and on a darwin one it reds if the
	// assumption is wrong.
	DenyConnect []string
	// ReadMaskDir is another runtime's credential STORE, masked as a
	// DIRECTORY: a seat whose runtime does not own that store sees it EMPTY
	// but for credentialStoreAllowlist, bound back read-only
	// (ranger-base-a8qfg). SSHDir's shape (ranger-base-12ggv) at the same
	// wall, and it exists because a /dev/null over the credential FILE
	// fails open in two ways a mount cannot cover:
	//
	//   - A FILE THAT IS NOT THERE AT LAUNCH gets no mount at all — bwrap
	//     can only bind over a name that exists — so a first `codex login`
	//     during a live seat's life lands at a readable path, and no mount
	//     ever existed for `posse wall-watch` to see detach. Masking the
	//     DIRECTORY covers the name before it is a name: a login writes
	//     INSIDE the empty tmpfs, where the host's object never appears.
	//   - A REFRESH BY ATOMIC RENAME detaches a mount over a file in every
	//     namespace (MEASURED under ranger-base-y4cm6: claude's credential
	//     file has birth and mtime 1ms apart after a refresh, so its
	//     refresher does write a new inode), which under that bead's watch
	//     is a kill per refresh for every seat masking it. A rename INSIDE a
	//     masked directory is not a mount event at all.
	//
	// Filled by bwrapRender and bwrap-only, like Hide and Private: seatbelt
	// needs no such list, because `(deny file-read* (literal …))` covers a
	// path that is not there — which is the whole of the difference between
	// the two mechanisms here.
	//
	// CLAUDE'S OWN CREDENTIAL IS DELIBERATELY NOT IN IT, and the file mask
	// keeps it: on linux that file sits in the config DIRECTORY, which is a
	// tree posse reads and binds member by member in the same render
	// (claudeProjectsBinds, claudeManagedCache, claudePrivateSessionState) —
	// an empty tmpfs over it would hide all of that to cover one file.
	// Residual: ranger-base-1c0r6.
	ReadMaskDir []string
}

// credentialStoreMember is one member of credentialStoreAllowlist: the name
// under the store, its shape, and (once joined by readMaskDirAllowed) the
// path. The SHAPE is checked and not assumed, for the reason the ssh allow
// arm gives: a directory at a name posse reads as a file is not that file,
// and binding it would reopen a tree nobody asked to reopen.
type credentialStoreMember struct {
	name string
	dir  bool
	path string
}

// credentialStoreAllowlist is what a seat still reads under a masked
// credential store (ReadMaskDir): every member POSSE'S OWN readers ask for
// under a sibling runtime's home, and not one of them a credential. The
// store's credential file is at the root (`auth.json`) or under `settings/`
// (bob), so no entry here can name one.
//
// It is an allowlist of three because the mask is a DIRECTORY and posse runs
// in-seat. The fix shape on ranger-base-a8qfg ASSUMED the other way — "no
// in-seat posse verb reads a sibling state dir, the cost adapters run in the
// dispatcher" — and that is false as an invariant: an adapter runs wherever
// the verb is TYPED, and three of these readers are reachable from a seat.
// MEASURED 2026-11-13 by reading every join on codexHomeIn / grokHomeIn /
// bobHomeIn in this package:
//
//   - `config.toml` — the danger-silence probes (grokPrivacyProbe,
//     grokAutoUpdateProbe, codexUpdateProbe, interstitial.go) and grok's
//     rex config (grokrex.go). `posse runtime check` reports those probes
//     as a BLOCKING gap (DangerUnsilenced), and it is a verb a seat types:
//     under an un-allowlisted tmpfs the probe reads ENOENT, which
//     probeAbsent reads as a READING and not as an inability — so the wall
//     would be reported as a fact about the operator's box, the exact
//     reading probeAbsent exists to refuse.
//   - `version.json` — codexUpdateProbe's installed-version tap, same verb.
//   - `sessions` — the cost adapters (cost_codex.go, cost_grok.go), the
//     codex plan hint (planhint_codex.go) and grok's turn-outcome reader.
//     `posse cost` is typable in a seat, and ADR 0018 §3 reads an absent
//     root as "never ran the CLI": $0 spent, no error, no uncounted line.
//     That is ranger-base-z65xu's silent-zero failure, reached through a
//     wall instead of through a moved $GROK_HOME.
//
// Each is READABLE from a seat today, so binding it back widens nothing: the
// mask's whole subject is the credential file, and what this list keeps is
// the status quo for everything that is not one.
var credentialStoreAllowlist = []credentialStoreMember{
	{name: "config.toml"},
	{name: "sessions", dir: true},
	{name: "version.json"},
}

// credentialStoreAllowlistNames is the allowlist as the report prints it, in
// the list's own order. A directory member is printed with its slash, because
// the difference is what the render checks.
func credentialStoreAllowlistNames() []string {
	out := make([]string, 0, len(credentialStoreAllowlist))
	for _, m := range credentialStoreAllowlist {
		if m.dir {
			out = append(out, m.name+"/")
			continue
		}
		out = append(out, m.name)
	}
	return out
}

// readMaskDirAllowed is the allowlist's members under dir, less any the
// carve-out read-denies AT OR INSIDE one: a literal deny is never outvoted
// by this allow, in either mechanism (sshDirAllowed's rule, ADR 0001 — deny
// wins).
//
// CONTAINMENT AND NOT AN EXACT NAME, because one member is a DIRECTORY
// (ranger-base-jgipg). The exact-name drop this function was born with came
// over from sshDirAllowed, whose allowlist is `config` and `known_hosts` —
// both files, for which equality and containment are the same question.
// `sessions` with dir:true is the first directory member either allowlist
// has had, and over it the two questions part: a DenyRead literal at
// <store>/sessions/<file> equals no member NAME, so `sessions/` was bound
// back read-only over it — and bwrapCarveArgs' DenyRead loop one level down
// then skipped that same literal too, because `writeGranted(storeMasked, f)`
// is true for anything under a masked store, so no /dev/null was rendered
// for it either. The deny was outvoted twice over, with this comment and
// the pin's own name saying it could not be.
//
// DROPPING THE WHOLE MEMBER is the conservative arm, and it is what makes
// that DenyRead skip honest: with the member gone the store's own tmpfs
// covers the denied path, so the skip is "already behind the mask" in fact
// and not only in its comment. Binding a holed directory member back
// child-by-child instead would widen what the allow reaches on exactly the
// render that has a deny in it.
//
// Nothing reached it: credentialSiblingStores spells every store's
// credential at the store root (`auth.json`) or under `settings/`, never
// under `sessions/`, so the hole was one table row away rather than live
// (ranger-base-ujp0c finding 1). underDir is the containment every other arm
// of this render already asks by (`own()`/credentialStoreOwned carry the
// same reasoning for the store itself), asked in the direction a directory
// member needs: is the DENY inside the MEMBER.
func (c SeatbeltCarveOut) readMaskDirAllowed(dir string) []credentialStoreMember {
	var out []credentialStoreMember
	for _, m := range credentialStoreAllowlist {
		m.path = filepath.Join(dir, m.name)
		if c.deniesReadAtOrUnder(m.path) {
			continue
		}
		out = append(out, m)
	}
	return out
}

// deniesReadAtOrUnder reports whether the carve-out read-denies p itself or
// anything inside it. readMaskDirAllowed, its only caller, says why that is
// the question a directory allowlist member has to ask.
func (c SeatbeltCarveOut) deniesReadAtOrUnder(p string) bool {
	for _, d := range c.DenyRead {
		if underDir(p, d) {
			return true
		}
	}
	return false
}

// sshDirAllowlist is what a masked seat still reads under an SSHDir: ssh's
// client config and the host keys it checks a server against. No key is
// either, and a seat that is not the pusher has no key to connect with anyway
// (ranger-base-ighvi's COST), so this is what keeps `ssh -G` and a known_hosts
// lookup answering and nothing more.
var sshDirAllowlist = []string{"config", "known_hosts"}

// sshDirAllowed is the allowlist's paths under dir, less any the carve-out
// read-denies by name: a literal deny is never outvoted by this allow, in
// either mechanism (ADR 0001, deny wins).
func (c SeatbeltCarveOut) sshDirAllowed(dir string) []string {
	var out []string
	for _, n := range sshDirAllowlist {
		p := filepath.Join(dir, n)
		if !containsString(c.DenyRead, p) {
			out = append(out, p)
		}
	}
	return out
}

// SeatbeltNarrow is one entry of SeatbeltCarveOut.Narrow: a subpath that is
// write-allowed or write-denied at its place in the list.
type SeatbeltNarrow struct {
	Path  string
	Allow bool
}

// PrivateBind is one entry of SeatbeltCarveOut.Private: Src is the host dir
// the seat sees at Dst. An empty Src is an empty tmpfs at Dst instead: the
// seat's own copy lives only as long as the seat, for members whose contents
// belong to one process and never outlive it (codexEphemeralDirs,
// ranger-base-6ob20).
//
// Src == Dst is a bind IN PLACE, not a copy: the host dir itself, re-bound so
// that ReadOnly can narrow a write grant over it or a later entry can reopen
// one inside it (claudeProjectsBinds, ranger-base-ajkqx). ReadOnly renders
// `--ro-bind` instead of `--bind`.
//
// File makes it a FILE bind: Src and Dst are regular files, and the render
// refuses anything else at either name — a link, a dir, a fifo — rather than
// following it (claude's history.jsonl, ranger-base-a544g). An absent one is
// created empty at 0600 by the launcher, since a mount needs a name to cover.
// File binds take a Src of their own; in place and tmpfs are dir shapes.
//
// SrcRoot IS THE DEEPEST COMPONENT OF Src THIS RENDER TRUSTS, and an entry
// with a Src of its own is refused without one (ranger-base-wsgus) — so
// every component of Src BELOW this root is lstat'd and must be a real
// directory, and a link anywhere along it refuses the render. The last
// component takes the arm's own rule: a regular file for File, a directory
// for the dir copy. Checking only the last one was not enough while the
// source lived under the seat's own cache dir: the seat could write
// <SeatCacheDir>/claude itself, so a link planted at that PARENT made
// <seat>/claude/history.jsonl lstat as the target's own regular file, which
// a544g's final-component check passed, and bound a file of the seat's
// choosing read-write into the next launch's namespace.
//
// THE WALK IS NOT WHAT MAKES THE SOURCE SAFE, and ADR 0100 D1 is where that
// was settled: a walk judges the components an instant before bwrap resolves
// them again, so a seat that can write one of them toggles it in a loop and
// needs no timing at all. The sources live under the seat's WALL dir now
// (SeatWallDir), which no render grants, and the walk stays as the refusal a
// link planted by anything else — a stale cache dir, the operator's own hand
// — still meets.
//
// IT IS THE EXACT PREFIX Src WAS COMPOSED FROM, spelled as the producer
// spelled it (claudePrivateSessionState passes SeatWallDir's answer
// unresolved), because the containment test below it is lexical. Nothing AT
// or ABOVE the root is inspected: the root is the launcher's own path, a seat
// cannot replace it (nothing grants its parent), and demanding its ancestors
// be link-free would refuse every launch on a host whose home or cache dir is
// reached through one.
type PrivateBind struct {
	Src, Dst string
	SrcRoot  string
	ReadOnly bool
	File     bool
}

// Seeded reports whether a file-shaped Deny entry is one the launcher may
// CREATE, empty, when it is absent, so that a mount can cover it.
//
// The bwrap mechanism needs this and seatbelt does not. An SBPL subpath deny
// over a name that is not there refuses its creation; a mount cannot be put
// over a name that is not there at all, so an absent file-shaped deny renders
// nothing and the session can create the file (BwrapArgs' deny arm). For
// git's lockfiles that residual is priced and accepted, because creating them
// would break the repo. For claude's executable config it is not acceptable —
// a created settings.json is read by every other claude on the box — and an
// EMPTY one is as inert as none for the CLI that reads it (seedBody). So the
// producer that knows says which, the way DenyFile says which entries are
// files.
//
// "AS INERT AS NONE" IS A CLAIM ABOUT THE CLI, AND POSSE'S OWN CLASSIFIER IS
// NOT A CLI (ranger-base-f67jx) — SO THE CLASSIFIER GAVE, NOT THE SEED
// (ADR 0091, from ranger-base-mkrsv). ProjectConfigTrust reads the session
// dir, so for a session whose dir IS the home a seed here was also a
// project-config entry there, and the claim held for only one of the three
// shapes: `{}` under a keyed list reads clean (claude's settings.json,
// ranger-base-6akzw), while a ZERO-BYTE seed is `invalid JSON` and a `{}`
// seed under a whole-file entry degrades on presence alone. Since
// ranger-base-zmk4q seeded `.codex/config.toml` and `.grok/config.toml` —
// neither of them `.json`, so neither gets a body — a codex or grok launch in
// $HOME was refused over a file posse made, and removing it was undone by the
// next launch.
//
// ADR 0091 D1 answers it on the other side: a declared executable member of a
// CLI home is not project scope at all, because nothing a repo's committer
// controls can write one (ProjectConfigTrust has the argument;
// cliHomeExecMembers is the list both sides read). So this claim no longer
// has to be true of posse's classifier — the classifier no longer asks it of
// these paths — and it stays what it always was, a claim about the CLI that
// reads the seed. Nothing here is conditioned on D1 either way: the wall
// still has to cover the name.
//
// The exemption is the SAME on darwin, where nothing is seeded, and that is
// mechanical rather than assumed: the carve block that produces these members
// (SeatbeltCarveOut, the claudeExecConfig / runtimeConfigFiles /
// runtimeExecMembers calls) takes no GOOS and narrows the launching runtime's
// own state grant, which is GOOS-independent too — only the writable set's
// cache and temp grants are per-GOOS (homeCacheGrants, seatbeltTempGrants),
// and those feed no carve here. TestQAWallExecConfigCarvesClaudesExecutableConfig
// renders the profile and reads the deny lines back on every GOOS, so a
// darwin divergence would red there.
//
// MEASURED, with the whole census and the directory arm, in
// wallseedprojectconfig_qa_test.go.
//
// A subset of DenyFile, and of Deny with it; an entry here that is not in
// both seeds nothing.
func (c SeatbeltCarveOut) Seeded(p string) bool {
	if !c.FileShaped(p) {
		return false
	}
	for _, f := range c.Seed {
		if f == p {
			return true
		}
	}
	return false
}

// Masked reports whether a file-shaped Deny entry is one bwrap covers with
// /dev/null (ranger-base-l751c, claudeManagedCache). It is for a file whose
// CONTENT is an answer a later reader obeys, so that neither the seat's write
// nor a seed of posse's would be inert. The mask hides whatever the host has
// at the name from the seat, and the name cannot be written, renamed over or
// removed while the mount is on it. Absent, the launcher makes an empty 0600
// mount point, which that file's reader takes as no answer at all.
//
// A subset of DenyFile, and of Deny with it; an entry here that is not in
// both masks nothing.
func (c SeatbeltCarveOut) Masked(p string) bool {
	if !c.FileShaped(p) {
		return false
	}
	for _, f := range c.Mask {
		if f == p {
			return true
		}
	}
	return false
}

// Anchored reports whether a directory Deny entry is one bwrap keeps
// non-empty (ranger-base-v84cn, claudeSweptConfigDirNames). A read-only bind
// over an EMPTY directory is a mount over a name that any host process can
// rmdir, and on Linux an rmdir on the host detaches the mount in every other
// namespace: the seat then writes into whatever the host recreates at that
// name. MEASURED 2026-11-14 (bwrap 0.13.1, Linux 7.2.15): with the bind over
// an empty dir, a host rmdir succeeds, the mount leaves the seat's
// mountinfo, and the seat's write lands in the host's new dir. With one
// empty file inside, the rmdir fails with ENOTEMPTY, the mount stays, and the
// seat's write is refused. The anchor does not stop a remover that empties
// the directory first. That remover still detaches the wall, and wall-watch
// still kills the seat (ranger-base-0qpsw D2).
//
// THE CLASS IS NOT "A DIRECTORY CLAUDE SWEEPS" — IT IS "A MOUNT POINT THIS
// RENDER LEAVES EMPTY ON THE HOST" (ranger-base-ua625 finding 1, from the
// verify at ranger-base-pxprm). The property that makes a mount point
// removable is emptiness and nothing about who made it or what is normally
// kept there, so every empty host directory the render mounts over is one
// host rmdir from detaching, whatever mounts over it. This field is the DENY
// half of that class and is not the whole of it: the credential-store tmpfs
// (bwrap.go step 5c) and the private binds over claude's shared state
// (bwrap.go step 2) mount over host directories the launcher itself leaves
// empty, and they are anchored at their own arms rather than through Deny,
// because neither is a Deny entry. MEASURED 2026-11-14, same box and bwrap:
// the --tmpfs arm detaches on a host removal exactly as the --ro-bind arm
// does, mountinfo 1 -> 0, and the seat then READS a file the host wrote at
// that name after launch. `~/.bob` was in that shape on this box when the
// finding was filed — present, zero entries, returned by
// credentialStoreReadMaskDirs for every claude seat.
//
// WHAT IS DELIBERATELY NOT ANCHORED, and the reason it is a list and not a
// rule: claudeExecConfigDirNames' other members. Fourteen of them are empty
// directories on this box and in the same STRUCTURAL shape, and MEASURED
// 2026-11-14 across a sweep that took all seven swept dirs, the remover took
// none of them. They are directories claude LOADS CODE from, where an empty
// dotfile is not measured inert, so they get no anchor on a guess. That is
// the one exclusion, and it is a judgement about the directory's reader and
// never about the shape.
//
// A subset of Deny, and of the non-file-shaped part of it. An entry here that
// is not in Deny anchors nothing.
func (c SeatbeltCarveOut) Anchored(p string) bool {
	if c.FileShaped(p) {
		return false
	}
	for _, d := range c.Anchor {
		if d == p {
			return true
		}
	}
	return false
}

// MakesDenyReadDir reports whether bwrap may CREATE this DenyReadDir entry
// when the host has nothing at the name (ranger-base-bncbk). Step 5b masks
// every entry that resolves, on every GOOS — wider than any one runtime's
// own resolution, which is the safe direction for a mask and keeps
// rexNodeStateDirs a pure function. CREATING one is the opposite kind of
// decision: a directory posse makes is a directory posse has to be right
// about, and `mkdir -p ~/Library/Application\ Support/rex/tsnet` on linux is
// a name nothing on this box will ever write, at a path that would then be
// masked and anchored forever.
//
// So the PRODUCER says, which is DenyReadDir's own rule one field up and step
// 3's rule for Seed and Anchor: it is the only one that knows which of the
// paths it listed is the one its runtime resolves on THIS GOOS
// (rexNodeStateDirNative). A subset of DenyReadDir; an entry here that is not
// in DenyReadDir creates nothing, because the create is emitted from inside
// that list's own loop.
func (c SeatbeltCarveOut) MakesDenyReadDir(p string) bool {
	for _, d := range c.DenyReadDirMake {
		if d == p {
			return true
		}
	}
	return false
}

// FileShaped reports whether a Deny entry's producer means it as a file. The
// predicate and not the field, because the question is asked per path by a
// renderer that has no business knowing how the answer is stored — and
// because "not marked" has to mean "a directory", which is a default a
// caller reading the slice could forget to apply.
func (c SeatbeltCarveOut) FileShaped(p string) bool {
	for _, f := range c.DenyFile {
		if f == p {
			return true
		}
	}
	return false
}

// Empty reports whether the block renders nothing.
func (c SeatbeltCarveOut) Empty() bool {
	return len(c.Deny) == 0 && len(c.Seal) == 0 && len(c.DenyRead) == 0 && len(c.Narrow) == 0 && len(c.SSHDir) == 0 && len(c.DenyReadDir) == 0 && len(c.DenyAll) == 0
}

// SeatbeltProfile renders the SBPL profile text: the default deny, the
// allow block, and then the carve-out the allow block cannot outvote.
//
// `siblings` is the atomic-write sibling namespace of a grant that names a
// FILE (SeatbeltSiblings, ranger-base-cypy1) — rendered as regexes inside
// the same allow block, because a `(subpath …)` naming a file covers the
// file and nothing beside it.
func SeatbeltProfile(persona string, writable, siblings []string, carve SeatbeltCarveOut, createOnly ...string) string {
	var b strings.Builder
	// The renderer, not only the render: this profile is written by the
	// INSTALLED binary, so a seat that does not find the deny it expects
	// needs to tell "relaunch pending" from "install pending"
	// (ranger-base-vso72; renderstamp.go has the incident).
	fmt.Fprintf(&b, ";; posse seatbelt for %s — %s from the PID at launch; do not edit (rangerhq-5vt)\n", persona, RenderedByPosse())
	b.WriteString("(version 1)\n(allow default)\n(deny file-write*)\n")
	b.WriteString("(allow file-write*\n")
	for _, p := range writable {
		if p == "" {
			continue
		}
		fmt.Fprintf(&b, "  (subpath %s)\n", sbQuote(p))
	}
	// The scratch names beside a granted FILE: `<p>.lock`, `<p>.tmp.…`.
	// Without these a CLI that replaces its config atomically loses every
	// write and says nothing (ranger-base-cypy1).
	for _, p := range siblings {
		if p == "" {
			continue
		}
		fmt.Fprintf(&b, "  (regex %s)   ; atomic-write siblings of %s\n", sbSiblingRegex(p), filepath.Base(p))
	}
	b.WriteString("  (regex #\"^/dev/\")\n")
	b.WriteString("  (literal \"/dev/null\")\n")
	b.WriteString(")\n")
	// Create-only, and above the carve-out so the carve-out still outvotes
	// it: the directories git must MAKE to write a ref it may write
	// (sessionRefDirs, ranger-base-uuze). A subpath here would grant every
	// sibling session's ref; this grants the mkdir and nothing inside.
	if len(createOnly) > 0 {
		b.WriteString(";; create-only (ranger-base-uuze): making these paths is allowed,\n;; writing anything inside them is not.\n")
		b.WriteString("(allow file-write-create\n")
		for _, p := range createOnly {
			if p == "" {
				continue
			}
			fmt.Fprintf(&b, "  (literal %s)\n", sbQuote(p))
		}
		b.WriteString(")\n")
	}
	// claude's projects/ (ranger-base-r2uxm): one rule per block, in order,
	// because the order IS the rule. Before the carve-out, so its denies
	// still outvote a reopen here.
	if len(carve.Narrow) > 0 {
		b.WriteString(";; claude projects/ (ranger-base-r2uxm): LAST match wins, so each line\n;; narrows or reopens the one before; the carve-out below still beats all.\n")
		for _, n := range carve.Narrow {
			verb := "deny"
			if n.Allow {
				verb = "allow"
			}
			fmt.Fprintf(&b, "(%s file-write* (subpath %s))\n", verb, sbQuote(n.Path))
		}
	}
	if len(carve.Deny) > 0 || len(carve.Seal) > 0 {
		b.WriteString(";; the carve-out (ranger-base-h15): LAST match wins in SBPL, so these\n;; override every grant above them, cwd included.\n")
		b.WriteString("(deny file-write*\n")
		for _, p := range carve.Deny {
			fmt.Fprintf(&b, "  (subpath %s)\n", sbQuote(p))
		}
		for _, p := range carve.Seal {
			fmt.Fprintf(&b, "  (literal %s)   ; rename seal\n", sbQuote(p))
		}
		b.WriteString(")\n")
		if len(carve.Keep) > 0 {
			b.WriteString("(allow file-write*\n")
			for _, p := range carve.Keep {
				fmt.Fprintf(&b, "  (literal %s)\n", sbQuote(p))
			}
			b.WriteString(")\n")
		}
	}
	if len(carve.DenyRead) > 0 {
		// No allow-block to outvote (ranger-base-hw18's own note): nothing
		// above ever allows file-read*, so this needs no last-match-wins
		// positioning and stands in its own block rather than joining the
		// write carve-out above.
		b.WriteString(";; credential read deny (ranger-base-hw18, ADR 0019 D2 item 3)\n")
		b.WriteString("(deny file-read*\n")
		for _, p := range carve.DenyRead {
			fmt.Fprintf(&b, "  (literal %s)\n", sbQuote(p))
		}
		b.WriteString(")\n")
	}
	if len(carve.SSHDir) > 0 {
		// ORDERED, unlike the block above: the allows outvote the subpath
		// deny only because they come after it (last match wins). They never
		// outvote a DenyRead literal — sshDirAllowed drops any it names.
		b.WriteString(";; ~/.ssh read allowlist (ranger-base-12ggv): LAST match wins, so the\n;; subpath deny comes first and ssh's config and known_hosts come back after it.\n")
		b.WriteString("(deny file-read*\n")
		for _, d := range carve.SSHDir {
			fmt.Fprintf(&b, "  (subpath %s)\n", sbQuote(d))
		}
		b.WriteString(")\n")
		var allow []string
		for _, d := range carve.SSHDir {
			allow = append(allow, carve.sshDirAllowed(d)...)
		}
		if len(allow) > 0 {
			b.WriteString("(allow file-read*\n")
			for _, p := range allow {
				fmt.Fprintf(&b, "  (literal %s)\n", sbQuote(p))
			}
			b.WriteString(")\n")
		}
	}
	// After the ssh allowlist, so no read allow above outvotes it (last
	// match wins).
	if len(carve.DenyReadDir) > 0 {
		b.WriteString(";; directory read deny (ranger-base-k06gw): nothing under these is read, nothing is allowed back.\n")
		b.WriteString("(deny file-read*\n")
		for _, d := range carve.DenyReadDir {
			fmt.Fprintf(&b, "  (subpath %s)\n", sbQuote(d))
		}
		b.WriteString(")\n")
	}
	// LAST, so it has the last word over every allow above (the ssh
	// allowlist and the carve-out's Keep included).
	if len(carve.DenyAll) > 0 {
		b.WriteString(";; read and write deny (ranger-base-yaha3): nothing above reopens these.\n")
		b.WriteString("(deny file-read* file-write*\n")
		for _, p := range carve.DenyAll {
			fmt.Fprintf(&b, "  (subpath %s)\n", sbQuote(p))
		}
		b.WriteString(")\n")
	}
	// Last, and about an operation nothing above this line mentions: a
	// connect(2) to a pathname unix socket is `network-outbound` in SBPL and
	// not a file write, so the write deny over a socket's directory and the
	// grant that reaches a socket's own name both say nothing about it
	// (ranger-base-q9bqu). `(allow default)` at the top is the only rule
	// above that reaches it, which is what this one is here to take back.
	//
	// `subpath` and not `path-literal` for every entry, including the ones
	// their producer means as a single socket. Both spellings are attested
	// for a unix-socket filter and `subpath` is the one this tree already
	// emits (landedCheckSeatbeltNet), so a targeted deny costs no new
	// unmeasured spelling; over a socket path a subpath is never narrower
	// than a literal, only wider by names underneath a socket, of which
	// there are none. There is no darwin host here to measure either on
	// (the field's own comment, and the live pin).
	//
	// NOT a broad `(deny network-outbound (remote unix-socket))` with
	// allow-backs, which would match the other mechanism's shape: macOS
	// resolves DNS through a unix socket at /private/var/run/mDNSResponder
	// (sourced from third-party sandbox profiles 2026-11-14, not measured
	// here), so the broad form needs an allowlist of what a darwin seat
	// really needs, and that census is a darwin box's to take. Residual:
	// ranger-base-11upf.
	if len(carve.DenyConnect) > 0 {
		b.WriteString(";; host unix sockets (ranger-base-q9bqu): a connect(2) is network-outbound\n;; in SBPL, which no file rule above reaches.\n")
		b.WriteString("(deny network-outbound\n")
		for _, p := range carve.DenyConnect {
			fmt.Fprintf(&b, "  (remote unix-socket (subpath %s))\n", sbQuote(p))
		}
		b.WriteString(")\n")
	}
	return b.String()
}

// wallRendered reports whether this launch's L2 wall is one posse renders
// itself: the tier asked for it, the box can provide it, and the runtime
// does not sandbox itself (in which case posse renders nothing and wrapping
// it would be a second wall over a first).
//
// MECHANISM-NEUTRAL, and named that way since ADR 0080 D16: the question is
// "did this launch get an L2 wall", and the answer is the same shape whether
// the wall is a sandbox-exec profile or a bwrap mount namespace
// (WallMechanism, wall.go). Every caller asks it about the wall and not
// about the binary, which is why the rename cost its callers nothing.
// `!rt.SelfSandbox` IS UNCONDITIONAL HERE, ON BOTH MECHANISMS, and D21 — the
// one proposal to change that — IS RETIRED (ADR 0080 D25). It would have
// dropped the term on bwrap, where bwrap-in-bwrap nesting was MEASURED to
// work (probe B7), and it was gated on probe T6 — codex's OWN sandbox nested
// in ours. T6 ran on the D1 host and read refused against an expected
// allowed (ranger-base-r5m98, ranger-base-bjk4k), so the flip was not built;
// then the operator ruled the D1 host claude-only (ranger-base-0ka8a (a),
// D24), which leaves no codex seat there for the flip to protect, and D25
// retired it. So this reading is settled by a RULING and not only by that
// measurement: Linux codex keeps darwin's posture, posse renders it no wall,
// and parity says so as a mechanism-neutral DeclaredDifference. The T6
// reading does not prove D21 wrong either — the probe could not say whether
// codex's nested sandbox denied the write or never started — and D21's
// as-measured note carries both halves. Reopening it is the operator's call;
// a reopen starts with the amended T6/T6z run (ranger-base-1jhgv).
//
// A FLIP HERE IS MECHANISM-BLIND TO THIS SUITE, which is why there is a
// tripwire on the SOURCE of this function and not only on its answer:
// `wallRendered(CageSeatbelt, codex)` is false on darwin whether or not a
// `WallMechanism() == WallBwrap` disjunct has been added beside the
// SelfSandbox term, so the behavioral pins would stay green over any such
// flip, D21's or a later one's
// (TestQANoPosseWallForASelfSandboxRuntimeOnEitherMechanism, which survives
// D21's retirement for exactly that reason — ADR 0080 D26).
//
// One predicate, two call sites, and that is the whole reason it is a
// function. The launcher renders the profile at one point in the launch and
// asks a question ABOUT that profile at a much later one — whether an env
// set is about to move the credential file out from behind its read-deny
// (credentialDirVarsIn, ranger-base-x5f6p). Spelled twice, the second
// spelling is a copy that can drift into asking about a wall this launch
// never put up, and the failure is silent both ways: a refusal for a
// session with no wall, or no refusal for one that has it.
func wallRendered(cage string, rt *Runtime) bool {
	return cage == CageSeatbelt && AvailableCages[CageSeatbelt] && rt != nil && !rt.SelfSandbox
}

// SeatbeltWritable computes the writable set for a persona session:
// cwd unless the PID denies Edit or Write (then only cwd/.beads so bd can
// still claim/comment/close), the store of record when a redirect puts it
// in another repo, memory dir, the LAUNCHING runtime's state dirs (the
// stateDirs argument, and no other runtime's — ranger-base-9fl), posse's
// own state dir, TMPDIR, the gates dir, plus the PID's writable: extras
// (relative to cwd).
//
// What it does NOT return is the sibling namespace of an entry that names
// a file: `~/.claude.json` is granted here, and `~/.claude.json.lock` and
// `~/.claude.json.tmp.<pid>.<hex>` — the two paths claude actually writes —
// are not, because `subpath` is component-aware. That is SeatbeltSiblings,
// kept apart because it renders as a regex and not as a subpath, and
// because every reader of this slice treats its elements as subpaths.
//
// It hangs off App because one of those paths is under the home, and after
// ADR 0015 §2 the home is a real directory holding the promoted
// constitution beside `state/`. A grant spelled as a literal path — which
// this was, `~/.config/rhq/state` — is a grant that names the wrong home
// the day the home moves, and the profile then silently loses the state
// dir it meant to open (ranger-base-cpyb). Ask the App: it resolved the
// home this process is actually running against.
func (a *App) SeatbeltWritable(ag *AgentFile, cwd, gatesDir string, stateDirs ...string) []string {
	// No home is not an error here, it is the arm above: with nothing to
	// resolve against, each sibling names nothing rather than something in
	// the session's cwd.
	home, _ := os.UserHomeDir()
	deniesFiles := deniesFileWrite(ag.Deny)
	var out []string
	add := func(p string) {
		if p == "" {
			return
		}
		out = append(out, absResolve(p))
	}
	if cwd != "" {
		if deniesFiles {
			// ADR 0086 D3: cwd/.beads AND NOTHING ELSE OF THE SESSION'S
			// REPO. bd still claims, comments and closes; git writes
			// nothing. A `cwd/.git` grant stood here — "index refresh,
			// hooks' own logs — never a push" — beside the
			// sessionGitGrants loop in the else arm below, and D3 takes
			// both away from this arm; sessionGitGrantsFor is where the
			// whole reason is written. The store of record's own grants
			// (beadsHome and beadsGitDirs, below) are NOT in that: bd
			// commits there, and it is another repo — and since
			// ranger-base-o8us6 the git half of that grant TESTS for
			// another repo instead of assuming one, because a redirect
			// inside this repo made `beadsGitDirs` answer with these very
			// git dirs (D3's sixth door).
			add(filepath.Join(cwd, ".beads"))
		} else {
			add(cwd) // the tree whole, `.git` in a main checkout with it
			// A session worktree's `.git` is a FILE, and its index, HEAD,
			// objects and refs live outside the tree entirely
			// (rangerhq-09o2). Granting cwd alone leaves a persona that
			// cannot commit in its own tree — the same shape as the
			// redirect grant below, for the session's own repo instead of
			// the store of record. Empty in the main checkout, and narrowed
			// below the common dir (ranger-base-m2wf).
			for _, g := range sessionGitGrantsFor(ag, cwd) {
				add(g)
			}
		}
		// The store of record is not under cwd when a redirect moves it
		// (ADR 0012 D3-C): cwd/.beads holds a path and the database, its
		// jsonl, socket and lock live in the instance repo it names. The
		// two grants above then cover a directory bd never writes, and
		// every mutation lands outside the profile — measured
		// (ranger-base-rhw): `bd sync` and `bd export` fail on the db file
		// ("operation not permitted"), and a commit of anything in that
		// repo — the persona's own ORDERS.md included — fails on
		// .git/index.lock. Grant the resolved DIRECTORY and nothing else:
		// the instance tree stays unwritable, which is the point of the
		// tier, and so does that repo's `.git` (ranger-base-kfrpv, the
		// block below — the git half of this grant is gone, and the half
		// of ranger-base-rhw's measurement it answered went with ADR 0015
		// §4).
		//
		// realizeCodex names the same directory for the runtimes that cage
		// themselves (runtime.go, ranger-base-0fb); this is that grant at
		// L2, same resolver, same one-hop bound (ranger-base-7kw).
		//
		// "Already covered" is NOT "under cwd": for a deniesFiles persona
		// cwd itself is never granted (only cwd/.beads, above), so a
		// redirect that stays under cwd but outside .beads —
		// cwd/inner/.beads, say — read as covered under that test when
		// nothing above actually grants it, and bd's own database came
		// back "operation not permitted" (ranger-base-f5dg, REPRO 2). The
		// boundary already granted for this persona is cwd/.beads in that
		// branch and cwd whole in the other; test against that, not cwd.
		//
		// THE STORE REPO'S GIT DIRS ARE NOT GRANTED, AND THE SECOND
		// QUESTION THEY USED TO ASK IS GONE WITH THEM (ranger-base-kfrpv,
		// from the security lane's verify on ranger-base-julaf).
		// `beadsGitDirs(home)`
		// stood here, and for a store in ANOTHER repo it granted that
		// repo's `--git-dir` and `--git-common-dir` WHOLE — so `objects`,
		// `objects/info`, `info/`, `packed-refs`, `refs/heads`,
		// `refs/replace`, `index` and `logs` were all writable from inside
		// the wall with no seat store over any of them. VERIFIED on a live
		// bwrap seat 2026-11-15 (the security lane, main 955667e8): rw bind on
		// `<store repo>/.git` whole, ro binds only on its `config` and
		// `hooks`, no deeper mount anywhere, access(W_OK) true on `.git`,
		// `objects` and `refs/heads`. That is ADR 0099's D1 hole for the
		// store repo — a seat that is already compromised rewrites the
		// object files uncaged readers trust, moves `refs/heads/main` for
		// the operator's next push, or plants `objects/info/alternates`.
		//
		// IT WAS GRANTED BECAUSE `bd sync` COMMITTED THERE, AND IT DOES
		// NOT. The reason was written for ranger-base-rhw on 2026-08-26,
		// when the store lived in the CONSTITUTION repo and a persona
		// committed its own ORDERS.md beside it; ADR 0015 §4 then moved
		// the store into a repo of its own and gave the JSONL commit to the
		// LAUNCHER, uncaged and under the launcher lock
		// (Dispatcher.commitQueue → App.CommitQueueJSONL). MEASURED
		// 2026-11-20, bd 0.50.3: `bd sync --help` says "Does NOT stage or
		// commit - that's the user's job", the committing spelling is `bd
		// sync --full`, and every crew PID denies it. MEASURED the same
		// day over every session transcript on this box, by
		// `scripts/store-git-write-census.py` — 631 files, 190 seat-session
		// commands naming the store repo, every git verb among them a read
		// (status, log, rev-parse, remote, rev-list, branch, show,
		// ls-files) and the WRITE set EMPTY. All ten writes are the
		// operator's own uncaged session. Re-run it; the corpus grows.
		// MEASURED by construction: with `<store repo>/.git` bound
		// read-only (control arm: a create there answers `Read-only file
		// system`), `bd show`, `bd list`, `bd ready`, `bd sync --status`
		// and `bd comments add` all exit 0.
		//
		// L4 ALREADY GRANTED THE DIRECTORY AND NOT ITS GIT (CageMounts:
		// "The target alone, not its `.git` … the grant L2 needs for a sync
		// buys nothing here and would mount a second repo's history
		// read-write"). This is that ruling at the tiers that never
		// followed it, so the three mechanisms agree.
		//
		// WHAT GOES WITH IT, because each existed only for this grant: the
		// store repo's arm of `sessionHooksDirs` and of
		// `sessionGitConfigFiles` (a deny over a path no grant covers buys
		// nothing, and at L3 an existing deny is a ro bind wall-watch
		// kills the seat over — so an operator `git config` in the store
		// repo no longer ends every live seat), and the git half of
		// `recordGitTargets`, which asks for exactly what this grants.
		//
		// WHAT IT COSTS: a seat can no longer commit in the store repo at
		// all. Nothing asks it to — the launcher commits the projection —
		// and an instance with `queue_repo:` unset whose store is in
		// another repo now has no committer for its JSONL, which is a
		// configuration to fix and not a write to hand a walled seat.
		grantedBeadsBase := cwd
		if deniesFiles {
			grantedBeadsBase = filepath.Join(cwd, ".beads")
		}
		if home := beadsHome(cwd); !underDir(grantedBeadsBase, home) {
			add(home)
		}
	}
	// §5's named exception: memory is not law. `home/personas` is a symlink
	// into the constitution repo, and this is the one grant that follows it
	// — absResolve resolves the link, so the profile matches the REAL
	// directory and the spelling cannot dodge the wall in either direction:
	// another persona's dir is not granted under either name, and the
	// session's own dir is granted under both.
	add(ag.MemoryDir)
	add(gatesDir)
	// posse's own state dir is NOT granted, and was until ranger-base-6akzw
	// (finding ranger-base-y438o). It holds what the LAUNCHER and the
	// dispatcher write and later run or trust outside every wall: the
	// spilled launch lines a pane sources (launch/), the session records
	// that carry a seat's `cage:` (herdr/), the rendered skills trees,
	// backups, the dispatcher's pid and lock files, the work prompts.
	// A seat that could write those could plant something an uncaged
	// process runs next. The grant was the legacy `~/.config/rhq/state`
	// literal made home-relative (ranger-base-cpyb) and never had a
	// measured writer behind it: every writer of a StateDir member in this
	// tree is the launcher or the dispatcher (census 2026-11-11,
	// `filepath.Join(a.StateDir, …)` over cmd/ and internal/). What a seat
	// does write there is its own gates dir, granted on the line above,
	// and its two audit logs, re-allowed by SeatbeltCarveOut's Keep.
	// The promoted set, its manifest and `envs/` were never granted, and
	// ConstitutionGrants is how that is checked rather than asserted
	// (ADR 0015 §2/§3/§7).
	//
	// The generic caches every CLI on this box writes through. These are
	// NOT runtime state and stay a literal: they belong to npm, to macOS and
	// to the XDG layout, not to any engine.
	//
	// The Go toolchain's local telemetry counters are that class too, and
	// they were 18% of one day's denial volume before this line: `go`,
	// `compile`, `link` and `asm` each mmap a counter file under
	// `local/` on every invocation and each denied write is logged
	// (~2,300/day across two caged sessions, ranger-base-gr3ow). The
	// build succeeds either way — the counters are local-only and nothing
	// reads them — so this buys quiet, not function.
	//
	// `local` and NOT its parent, deliberately: `telemetry/mode` sits
	// beside it and is the only thing that decides whether the toolchain
	// UPLOADS those counters to telemetry.go.dev. Granting the parent
	// would let a session flip the operator's box from "local" to "on" —
	// an egress the operator never chose (crew guardrail 4). Granted this
	// way the counters are writable and the switch is not.
	//
	// The env route the bead proposed does not exist: GOTELEMETRY is a
	// derived, non-settable `go env` value read from that mode file, and
	// `go env -w GOTELEMETRY=off` is refused by name. Measured — a build
	// with GOTELEMETRY=off in the environment writes exactly the four
	// counter files a build without it does. The only lever that stops
	// the writes is the mode file, which is account-global and hand-
	// applied; this is the versioned one.
	//
	// PER GOOS SINCE ADR 0080 D17's RESIDUAL (ranger-base-qoamy §4, built
	// under D18). Three of these were darwin paths spelled unconditionally,
	// which at L2 costs nothing — a `(subpath …)` for a path that is not
	// there grants nothing, and nothing writes it. At the bwrap mechanism a
	// missing grant is NOT free: bwrap cannot bind a source that does not
	// exist, so the launcher `mkdir -p`s it first, OUTSIDE the namespace and
	// as the seat's user (BwrapArgs shape 1). Unnarrowed, every Linux seat's
	// prep list would therefore carry three junk directories in the home —
	// `Library/Caches` among them, on a box that has no Library — created by
	// posse and used by nothing. The list is the generic caches every CLI on
	// the box writes through, so the honest spelling is this box's layout.
	for _, d := range homeCacheGrants(runtime.GOOS) {
		if home != "" {
			add(filepath.Join(home, d))
		}
	}
	// The seat's own build and package cache, in place of the shared ones
	// homeCacheGrants no longer names (ranger-base-olr0g). One per session
	// dir, so nothing a seat writes there reaches another process's build.
	add(SeatCacheDir(home, cwd))
	// The LAUNCHING runtime's own state dirs, and no other runtime's.
	// `~/.claude ~/.claude.json ~/.codex ~/.grok` were spelled here as a
	// literal until ADR 0012 D4, which is why a third-party CLI declared in
	// runtimes/<name>.yaml got a READ-ONLY state dir under `cage: seatbelt`
	// and no line anywhere said so: it re-ran its first-run flow every
	// launch, or died on a config write.
	//
	// D4 made the key declarable but kept granting the UNION of the
	// built-ins on top, so a claude session could write ~/.codex and
	// ~/.grok. That is not a config inconvenience, it is an integrity
	// vector (ranger-base-9fl, from the ADR 0019 posture review): swap
	// ~/.grok/auth.json for a token on an attacker-controlled account and
	// the NEXT grok session on this box sends its transcripts there — an
	// exfil channel that outlives the session that planted it, and one no
	// read deny can close because the planting is a WRITE. The read half is
	// already narrowed the same way (credentialReadDenyLiterals): a runtime
	// is denied every credential store but its own. This is that rule on
	// the write side, and the two now agree on which runtime the session is.
	//
	// So: stateDirs, nothing else. A caller with no runtime in hand grants
	// no runtime state at all — the fail-closed direction, and visible as
	// the first-run flow D4 already named rather than as a silent grant.
	// Every production caller resolves the launch's runtime and passes
	// rt.StateDirs (planLaunch and RelaunchAgent in herdrback.go, the reach
	// probe in reachability.go, `posse gates` in cmd/posse/main.go). A
	// built-in's declaration IS overlayable from runtimes/<name>.yaml since
	// ranger-base-otoq8 (state_dir names where THIS box's CLI keeps its
	// state, which is an instance fact by ADR 0021 D1), so ~/.claude can be
	// moved — or, with an explicit empty list, removed — from a claude
	// launch by configuration. Loudly: that file is the promoted config
	// root (ADR 0039 D2), no session can write it, and `runtime check`
	// credits the key to it by name. The failure it buys is the visible
	// one D4 already named — a CLI re-running its first-run flow — not a
	// silent grant.
	for _, d := range stateDirs {
		add(ExpandTilde(d))
	}
	for _, d := range seatbeltTempGrants(runtime.GOOS, os.Getenv("TMPDIR")) {
		add(d)
	}
	out = append(out, pidWritableExtras(ag, cwd)...)
	return dedupeStrings(out)
}

// seatbeltTempGrants names the BLANKET temp grants every rendered profile
// carries, for a GOOS and a TMPDIR. Blanket because they are not derived
// from this launch at all: every seat on the box gets the same three,
// whatever its PID, its cwd or its persona says.
//
// It is a named function rather than four lines inline for the reason
// homeCacheGrants and seatbeltTierAvailableOn are: a host-shaped decision a
// pin has to be able to read.
//
// AND A VAR, for the reason bwrapResolves, bwrapApplyRefusal, bwrapBin and
// wallMechanismHost are vars: the arm a pin needs is one the box it runs on
// will not provide. Every sandbox grant pin in this package builds a
// hermetic fixture — its own home, its own state dir — and then asks
// whether the grant under test reaches it. That question has an answer only
// if the fixture is outside these three grants, and on a box whose TMPDIR
// is under /tmp (unset, which is the default everywhere, or /tmp by hand)
// no `t.TempDir()` can be: `/tmp` reaches the fixture whatever the grant
// under test does, and a pin satisfied by that cannot fail for the reason
// it exists. MEASURED 2026-11-11: 123 tests and subtests across 14 QA files
// skipped themselves on that premise rather than answer, which is the
// defect ranger-base-u8xk4 was filed for. sbRoot stubs this to nil on such
// a box, so the profile those fixtures measure is the profile a launch
// outside a temp root would have had.
//
// PRODUCTION NEVER WRITES IT, and a write in production would be a seat
// whose profile is missing the temp grant every tool on the box assumes.
//
// ORDER IS THE PROFILE'S ORDER and not an accident: a grant set renders in
// list order into the allow block, so reordering these rewrites every
// seat's seatbelt.sb for a change that means nothing.
//
// The `/private/tmp` entry is the fourth of ADR 0080 D17's residual
// literals, and the one whose cost is a REFUSED launch rather than a junk
// directory: on Linux there is no `/private`, so the prep that grant
// renders is a `mkdir -p` at the filesystem root that an unprivileged
// launcher cannot make. On darwin the line is redundant anyway — the
// caller absResolves, `/tmp` IS `/private/tmp` there, and dedupeStrings
// folds the two — so guarding it changes that profile not at all, which is
// what TestQASeatbeltWritableTmpGrantIsOneDirectoryOnDarwin holds.
var seatbeltTempGrants = func(goos, tmpdir string) []string {
	var out []string
	if tmpdir != "" {
		out = append(out, tmpdir)
	}
	if goos == "darwin" {
		out = append(out, "/private/tmp")
	}
	return append(out, "/tmp")
}

// homeCacheGrants names the generic cache directories under the home that
// every CLI on the box writes through, for a GOOS. NOT runtime state and
// never derived from a runtime declaration: these belong to npm, to the
// operating system and to the XDG layout, which is why they are a literal
// list and why the list is per OS.
//
// PARAMETERIZED SO A DARWIN PIN CAN READ THE LINUX ANSWER, the rule this
// file's other host-shaped decisions already follow (seatbeltTierAvailableOn,
// credentialReadDenyLiterals). The Linux arm is unreachable on the box that
// builds it, and an unreachable arm that decides a WRITE GRANT is the one
// nobody may hand over on a guess.
//
// The shared two are the XDG layout and are real on both. What differs:
//
//   - `Library/Caches` and `Library/Logs` are darwin's own and have no
//     Linux equivalent to name — `.cache` already is it.
//   - the Go toolchain's telemetry counters live under `os.UserConfigDir()`,
//     which is `Library/Application Support` on darwin and `.config` on
//     Linux. Same directory, two spellings, and the REASON travels with it:
//     `local` and never its parent, because `telemetry/mode` sits beside it
//     and is the only thing that decides whether the toolchain UPLOADS
//     those counters. Granting the parent would let a session flip the
//     operator's box from "local" to "on" — an egress the operator never
//     chose (crew guardrail 4).
//
// The darwin list's ORDER is the one it had before it was a function, and it
// is kept: a grant set is rendered in list order into the profile's allow
// block, and reordering it would rewrite every seat's `seatbelt.sb` on a
// change that means nothing.
//
// `.local/share` IS NOT A CACHE AND LEFT THE LIST (ranger-base-6akzw, finding
// ranger-base-y438o). XDG_DATA_HOME is where installed software lives:
// mise's installs and its command wrappers (first on every seat's PATH on a
// box that uses it), systemd user units, desktop entries, editor plugins,
// keyrings. Everything there runs later and outside the wall, so a grant over
// it let a seat replace code every other seat and the operator execute.
// Nothing a seat needs writes there: MEASURED 2026-11-11 on the D1 host,
// `claude -p` under bwrap with `.local/share` read-only exits 0 with its
// answer, and the files modified there in the prior two days were the
// operator's shell (zoxide), systemd, mise itself, and one desktop entry
// claude writes best-effort at startup.
//
// `.cache`, `.npm` AND `Library/Caches` LEFT IT TOO (ranger-base-olr0g). They
// hold content later builds and tools execute without re-checking it — Go's
// build cache above all, which the operator's own builds of posse read — so
// what comes back is the one member a seat must share with other seats,
// `.cache/posse` (the box's lock dir), and each seat builds through a cache of
// its own instead (wallseatcache.go says what was measured and what it costs).
// `Library/Caches` is darwin's spelling of the same directory — GOCACHE's
// default there — and goes for the same reason; ASSUMED from the Linux
// reading, since this box has no darwin seat to measure.
func homeCacheGrants(goos string) []string {
	if goos == "darwin" {
		return []string{"Library/Logs", ".cache/posse", "Library/Application Support/go/telemetry/local"}
	}
	return []string{".cache/posse", ".config/go/telemetry/local"}
}

// SeatbeltStateDirs is rt.StateDirs as the sandbox-exec mechanism grants
// them: BwrapStateDirs' rule (ADR 0080 D19) at this mechanism, which is ADR
// 0090 D2. Every seatbelt render reads its state dirs from here — the
// profile, the report, the reach probe and the MCP-file refusal — so no two
// of them can disagree about whether the home config file is writable.
//
// Only claude's list is reshaped, and only when CLAUDE_CONFIG_DIR is in
// force, because that is exactly when the line types it (RuntimeHomePin) and
// so exactly when the seat's config file is not `$HOME/.claude.json`. Unset,
// the seat writes the home file and the declaration stands (ranger-base-cypy1).
// Unlike bwrap, an unset variable is not a refusal: sandbox-exec can grant a
// file plus its sibling namespace, which bwrap cannot (probe B8).
//
// The declared tree it reshapes is `~/.claude`, not the variable's directory
// (ranger-base-10dh6): when CLAUDE_CONFIG_DIR names a directory other than
// `~/.claude`, that directory must join the grant — seatbeltClaudeStateDirs
// is where it does.
func SeatbeltStateDirs(rt *Runtime) []string {
	if rt == nil {
		return nil
	}
	if rt.Name != "claude" {
		return rt.StateDirs
	}
	// $HOME for the reason BwrapStateDirs gives: the dropped entry must
	// resolve against the same home ExpandTilde resolves the kept ones.
	home := os.Getenv("HOME")
	dir, inForce := runtimeHomeOverride(ClaudeConfigDirVar)
	return seatbeltClaudeStateDirs(rt.StateDirs, dir, inForce, home)
}

// seatbeltClaudeStateDirs is that answer with the environment already read,
// so a pin can drive every arm from any host.
//
// One narrowing beyond D2's letter: a config dir that IS $HOME puts the
// seat's file at `$HOME/.claude.json` again, so the entry stays — dropping
// it there would put ranger-base-cypy1's lost write back. The declared list
// is otherwise copied verbatim, order intact (an overlaid `state_dir:` keeps
// its shape, ADR 0021 D1).
//
// THE DIRECTORY ITSELF JOINS THE LIST (ranger-base-10dh6), the way
// bwrapClaudeStateDirs puts it first: the declared tree is `~/.claude`, and
// when CLAUDE_CONFIG_DIR names a DIFFERENT directory that directory was
// granted nowhere — the profile walled `~/.claude` and the seat wrote
// `dir/.claude.json`, outside every grant, the file lost in exactly the
// shape D19 fixed at bwrap and this mechanism had not. When `dir` IS
// `~/.claude` (the default-location arm) it is already in `declared`, so it
// is left there rather than duplicated.
func seatbeltClaudeStateDirs(declared []string, dir string, inForce bool, home string) []string {
	if !inForce || home == "" || dir == "" {
		return declared
	}
	homeFile := absResolve(filepath.Join(home, claudeConfigFileName))
	if homeFile == "" || absResolve(filepath.Join(dir, claudeConfigFileName)) == homeFile {
		return declared
	}
	out := make([]string, 0, len(declared)+1)
	if absResolve(dir) != absResolve(filepath.Join(home, ".claude")) {
		out = append(out, dir)
	}
	for _, d := range declared {
		if absResolve(ExpandTilde(d)) == homeFile {
			continue
		}
		out = append(out, d)
	}
	return out
}

// SeatbeltSiblings names the grants whose atomic-write SIBLINGS a caged
// session must be able to create, and is the whole of ranger-base-cypy1.
//
// A `state_dir:` entry may name a FILE — `~/.claude.json` is one, and the
// key has said "directories (and single files)" since ADR 0012 D4. The
// writable set renders every entry as `(subpath …)`, and `subpath` is
// component-aware: `(subpath "$HOME/.claude.json")` covers that path and
// what is under it, which for a file is nothing. But claude does not WRITE
// that file. It creates `$HOME/.claude.json.tmp.<pid>.<hex>` beside it,
// holds `$HOME/.claude.json.lock`, and renames the temp into place — and
// `$HOME` is granted by nothing, deliberately. So both siblings are refused
// at the kernel, the rename never happens, and the CLI prints `Added stdio
// MCP server …`, prints `File modified: <path>`, and exits 0 with the file
// unchanged. Every in-session write from a caged session — MCP adds,
// seenNotifications, tips, history, projects[<dir>] — has been lost this
// way for as long as the tier has existed, silently.
//
// MEASURED on this box, 24h of `log show` (2026-09-02): the two sibling
// paths are the #1 and #2 denials by volume, 97 `.claude.json.lock` and 88
// `.claude.json.tmp.<pid>.<hex>`, ahead of everything else in $HOME
// combined. The lock denials ranger-base-gr3ow asked about are the SYMPTOM,
// not the cause: with the containing directory writable and the lock path
// denied last-match-wins the write still lands (3/3), so a fix aimed at the
// logged path would have fixed nothing.
//
// The namespace and not the two names, because the two names are the CLI's
// to change: `~/.claude.json.backup` is already a third one on this box,
// and a release that renames the temp scheme puts this bug back with no
// line anywhere saying so. `<p>.` + anything is exactly the scratch space a
// writer of `<p>` owns; nothing else can be spelled into it without also
// being spelled into `<p>`.
//
// Three narrowings, each one measured rather than argued:
//
//   - the SEPARATOR dot. A bare `^<p>` prefix also grants `<p>` itself and
//     `<p>Xanything`; on this box that is a `~/.codex` grant reaching
//     `~/.codexbar` and a `~/.grok` grant reaching `~/.grokbot`, which are
//     real directories belonging to other tools (sbSiblingRegex).
//   - DIRECTORY entries get nothing. `~/.claude`, `~/.codex` and `~/.grok`
//     are granted whole already and no CLI replaces a state TREE by rename,
//     so a sibling grant there would be reach with no writer behind it —
//     and it is the reach that ranger-base-9fl spent a bead removing. A
//     path that does not exist yet gets the grant: it cannot be told apart
//     from a file, the CLI is about to create it, and the alternative is a
//     grant that appears only on boxes that have run the CLI before.
//   - a base the carve-out DENIES gets nothing. The siblings sit in the
//     base's own directory, so a deny covering that directory covers them
//     too — but a deny naming the base FILE (a PID's `Edit(~/.claude.json)`,
//     ADR 0014 §3) would not, and a wall that leaves the scratch namespace
//     open is a wall with a note beside it. Dropped instead, which is the
//     tier's own fail-closed direction.
//
// WHEN THE LINE TYPES CLAUDE_CONFIG_DIR, `~/.claude.json` IS NOT HERE AT ALL
// (ADR 0090 D2). This comment used to reject `CLAUDE_CONFIG_DIR=$HOME/.claude`
// because it "moves the operator's file". That was overtaken: ADR 0077 D1
// types the variable onto every claude line where it is in force
// (RuntimeHomePin), so such a seat already writes `$CLAUDE_CONFIG_DIR/
// .claude.json`, inside the granted config tree, and never the home file. The
// home file and its siblings are then a grant with no writer behind it — and
// the file the operator's own uncaged claude reads its MCP servers from.
// SeatbeltStateDirs drops the declared entry before it reaches this function,
// so both the `(subpath …)` and the sibling regex go. With the variable NOT
// in force the seat does write the home file, and everything above holds.
func SeatbeltSiblings(stateDirs []string, carve SeatbeltCarveOut) []string {
	var out []string
	for _, d := range stateDirs {
		p := absResolve(ExpandTilde(d))
		if p == "" {
			continue
		}
		if fi, err := os.Stat(p); err == nil && fi.IsDir() {
			continue
		}
		// `#"…"` has no escape for a quote: rendering one ends the literal
		// and sandbox-exec refuses the whole profile, which would turn a
		// lost config write into a dead pane. Drop it — the base keeps its
		// own subpath grant and the behaviour is today's.
		if strings.Contains(p, `"`) {
			continue
		}
		if writeGranted(carve.Deny, p) {
			continue
		}
		out = append(out, p)
	}
	return dedupeStrings(out)
}

// pidWritableExtras resolves the PID's `writable:` extras for a session in
// cwd. ADR 0014 §4 promotes the key from "seatbelt extras" to allow-list
// paths at BOTH tiers, so this is one function and not two: L2 adds these
// to the profile's writable set and L4 mounts them read-write over a `:ro`
// repo, and the day the two readers disagree is the day `posse gates`
// prints a grant one tier holds and the other silently drops. Same shape as
// ranger-base-4ks made `wholeTreeWriteDeny` for the deny side.
//
// `~` expands, a relative extra joins the session dir, and the result goes
// through the same resolver as every other path in the profile so a
// symlinked spelling cannot dodge the grant in either direction. An extra
// with no session dir to join against is dropped rather than guessed at —
// the same answer `Resolve` gives a relative subtree glob.
func pidWritableExtras(ag *AgentFile, cwd string) []string {
	if ag == nil {
		return nil
	}
	var out []string
	for _, w := range ag.Writable {
		if p, ok := pidWritableResolve(w, cwd); ok {
			out = append(out, p)
		}
	}
	return dedupeStrings(out)
}

// pidWritableResolve is that resolution on ONE declared entry, and it is a
// function because two readers need the identical answer and used to each
// carry their own copy of it: this one, which puts the path INTO the
// writable set, and pidHostWritable (bwrap.go), which decides whether the
// launcher may create it (ADR 0080 D23). The entry kept out of the set and
// the entry put into it have to be one spelling, or the no-create list
// names a path the set does not hold and the member silently stops
// applying. pidHostWritable's own comment asserted that sameness; this
// makes it structural.
//
// ok is false for an entry there is no resolution for: a relative one with
// no session dir to join against, or an empty entry, which names nothing.
func pidWritableResolve(w, cwd string) (string, bool) {
	w = ExpandTilde(w)
	if w == "" {
		return "", false
	}
	if !filepath.IsAbs(w) {
		if cwd == "" {
			return "", false
		}
		w = filepath.Join(cwd, w)
	}
	return absResolve(w), true
}

// sessionGitGrants is LinkedGitDirs narrowed to what a worktree session
// actually writes (ranger-base-m2wf, from the posture check on
// ranger-base-sipu). LinkedGitDirs names two directories, and the second is
// the COMMON git dir — the operator's main checkout's `.git`, shared with
// every other session on that repo. Granted whole, as it was, a persona
// dispatched into an isolated tree could:
//
//   - move any ref in the repo it was dispatched into, `refs/heads/main`
//     included. `git update-ref` is not `git push`, so L1's push shim never
//     sees it and L3's pre-push never fires; the launcher's own ff-merge of
//     the session branch fires no hook either (worktree.go). Un-gated, and
//     the whole point of the worktree model was that it could not happen.
//   - overwrite the shared `hooks/` slots, disarming L3 for the repo and for
//     every other worktree on it, persistently. The carve-out already denies
//     that path (sessionHooksDirs); this takes it out of the grant as well,
//     so the deny is no longer the only thing standing there.
//
// What a commit in a linked worktree really writes outside its own tree,
// MEASURED under the narrowed profile (seatbeltworktreegit_qa_test.go):
// `<common>/objects`, `<common>/logs`, and its OWN loose ref
// `<common>/refs/heads/<branch>` with the `.lock` git renames onto it.
// `<common>/packed-refs.lock` joins them by ADR 0059 D1 — a lock git takes
// on every ref transaction and removes again, granted write+unlink so that
// git can clean up after itself; the block below this function is that
// decision and why the create-only spelling stays rejected.
// Everything else there — `config`, `packed-refs`, `packed-refs.new`,
// `hooks/`, other refs, other sessions' `worktrees/<name>` dirs — stays
// under the default deny.
//
// The ref is granted as that pair of subpaths rather than as the posture
// check's prescribed `(regex #"^<common>/refs/heads/<branch>")`: the pair is
// strictly narrower (the regex is a prefix match, so it would also cover a
// sibling branch whose name extends this one) and it stays inside the
// writable set, which is a []string every caller of SeatbeltWritable reads
// as subpaths. A detached HEAD has no branch and gets neither entry —
// a commit there moves only the per-worktree HEAD, which is inside the
// per-worktree dir this still grants whole.
//
// The ref's PARENT directories are not in this list and cannot be: they are
// granted for creation only, in a shape a subpath cannot say. See
// sessionRefDirs below — without them this list is enough to commit only
// while nothing has packed the repo's refs.
//
// LinkedGitDirs itself is deliberately unchanged: it is also what codex and
// grok are handed as `--add-dir` roots (herdrback.go), and `--add-dir` is
// directory-granular. It cannot name a single ref, so any grant that lets
// those runtimes commit exposes `refs/heads` whole. That gap is ACCEPTED
// and stated rather than closed — closing it needs an alternate object/ref
// store spliced on completion, which is a design, not a narrowing.
func sessionGitGrants(cwd string) []string {
	dirs := LinkedGitDirs(cwd)
	if len(dirs) != 2 {
		return dirs // main checkout: cwd's own grant already covers .git
	}
	own, common := dirs[0], dirs[1]
	out := []string{own, filepath.Join(common, "objects"), filepath.Join(common, "logs"),
		filepath.Join(common, "packed-refs.lock")} // ADR 0059 D1 — the lock, not packed-refs
	if b := repoBranch(cwd); b != "" {
		ref := filepath.Join(common, "refs", "heads", b)
		out = append(out, ref, ref+".lock")
	}
	return out
}

// sessionGitGrantsFor is that set under the PID's own rule, and ADR 0086 D3
// is the whole of it: A PID THAT DENIES THE WHOLE TREE GETS NO WRITE GRANT
// INTO ANY GIT DIR OF ITS SESSION. It answers nothing — not the per-worktree
// git dir, not `objects`, not `logs`, not the ref pair, and (in
// SeatbeltWritable's arm above) not `<cwd>/.git` either.
//
// MECHANISM-NEUTRAL, which is why it is here and not in bwrap.go: the
// producer says what the PID gets and the last step says how each mechanism
// grants it, so darwin's profile narrows by the same line that fixes the
// Linux render. The store of record is NOT in this — `beadsHome` and
// `beadsGitDirs` are a different repo's, bd commits there, and
// SeatbeltWritable keeps them for every PID. A DIFFERENT REPO is the whole
// of that exception, and SeatbeltWritable's own door now tests it rather
// than inheriting it: a `.beads/redirect` that stays inside the session's
// repo makes `beadsGitDirs` name the git dirs THIS function refuses, so for
// a whole-tree-deny PID that grant is skipped and D3 holds in that shape too
// (ranger-base-o8us6, ADR 0086 D3's sixth door).
//
// Two things it fixes, both MEASURED 2026-11-11 on the D1 host (ADR 0086's
// table):
//
//   - R0, the render. In a linked worktree `<cwd>/.git` is a FILE, and bwrap
//     refuses to bind one (`bwrap cannot grant write on <cwd>/.git: it is
//     not a directory`, BwrapArgs shape 1's B8 arm). That refusal was the
//     whole render, so a whole-tree-deny PID could not launch at this
//     mechanism in ANY dispatched worktree. On darwin the same grant was
//     already dead — the carve-out denies `<cwd>/.git`'s config chain and
//     the hooks dir, and SBPL's last match wins — so nothing is lost by
//     taking it out and one host stops refusing.
//   - W14/W15, the point of the rule. With `objects` and the ref directory
//     writable, a seat that cannot edit a FILE still mints a commit by
//     plumbing (`hash-object -w`, `commit-tree`) and moves
//     `posse/<session>`, which the launcher fast-forwards onto `main` when
//     the bead closes. An Edit/Write deny exists to make a findings-only
//     seat's output findings; a wall that lets it land commits keeps the
//     rule's letter and loses its point.
//
// WHAT IT COSTS, measured as G1–G4: `git status`, `git diff` and `git log`
// still work — status just no longer saves its index refresh — and
// `git hash-object -w` is refused. A `git fetch` from inside the seat is
// refused too. None of that is in the intents of a PID that denies writing
// the tree it is reading; if such a seat ever needs to commit, it does not
// have a whole-tree deny, and its deny list is the place to say so.
func sessionGitGrantsFor(ag *AgentFile, cwd string) []string {
	if ag != nil && deniesFileWrite(ag.Deny) {
		return nil
	}
	return sessionGitGrants(cwd)
}

// sessionRefDirsFor is the create-only half under the same rule, for the
// same reason: the directory git makes to write a ref is a write into the
// session's git dir, and ADR 0086 D3 takes it with the ref it was for.
// Without this the darwin profile would still carry a `file-write-create`
// line over `<common>/refs/heads/posse` for a PID granted no ref — a grant
// for a write that cannot complete, which is the kind of leftover an
// operator reads off `posse gates` as a capability.
func sessionRefDirsFor(ag *AgentFile, cwd string) []string {
	if ag != nil && deniesFileWrite(ag.Deny) {
		return nil
	}
	return sessionRefDirs(cwd)
}

// sessionRefDirs names the directories git must CREATE to write that ref,
// and is the create-only half of the same grant (ranger-base-uuze).
//
// The leaf grant above is a file two directories deep: the fleet's branches
// are `posse/<session>`, so the loose ref is `refs/heads/posse/<session>`
// and git has to `mkdir refs/heads/posse` before it can take the lock.
// That directory is not the ref and no grant named it. While it happens to
// exist a commit works — which is why the narrowing shipped green — but
// `git pack-refs --all` deletes the loose refs and then prunes the emptied
// directory, and `git gc` packs refs by default and runs itself at
// gc.auto. One gc leaves EVERY live session on the repo unable to commit,
// at `fatal: cannot lock ref 'HEAD': unable to create directory for …`,
// with the commit lost; a session cannot repair it from inside, because
// making that directory is the write it is refused.
//
// MEASURED three ways on one fixture, varying only the directory
// (2026-08-30, darwin 25.4.0), with `refs/heads` itself unwritable so only
// this create is in question: loose ref present and the directory there —
// commit lands; refs packed and the directory pruned — the fatal above,
// nothing committed; refs packed and the directory recreated by hand —
// commit lands. So the missing write is the mkdir and nothing else.
//
// Granted as `file-write-create` on the directory rather than as another
// writable subpath, because a subpath would hand back `refs/heads/posse`
// whole — every other session's branch ref, which is most of what
// ranger-base-m2wf narrowed away. Creating the path is allowed; writing
// anything inside it is not, and the leaf pair above is what makes the
// session's own ref writable. `refs/heads` itself is never named: git
// leaves it in place across a pack (measured), and a create grant on it
// would let a session cut a top-level branch.
//
// Every ancestor between `refs/heads` and the leaf, not just the first,
// because git creates them all and a branch may carry more than one slash.
// A detached HEAD and a slashless branch get nothing — there is no
// intermediate directory to make.
func sessionRefDirs(cwd string) []string {
	dirs := LinkedGitDirs(cwd)
	if len(dirs) != 2 {
		return nil
	}
	b := repoBranch(cwd)
	if b == "" {
		return nil
	}
	base := filepath.Join(dirs[1], "refs", "heads")
	parts := strings.Split(b, "/")
	var out []string
	d := base
	for _, part := range parts[:len(parts)-1] {
		d = filepath.Join(d, part)
		if !underDir(base, d) || absResolve(d) == absResolve(base) {
			return nil // a name that climbs out is not a ref this grants
		}
		out = append(out, absResolve(d))
	}
	return out
}

// packed-refs.lock is GRANTED, write and unlink (ADR 0059 D1, from
// ranger-base-71g2f's zero-exit sequencer leak) — the one entry above that
// names a file in the shared common dir for anything other than this
// session's own ref.
//
// The history it replaces, because it is also the reason the pin below
// survives. ranger-base-msex measured a commit under the narrowed grant
// printing
//
//	error: Unable to create '<common>/packed-refs.lock': Operation not permitted
//
// on stderr and then succeeding, unconditionally — git's ref transaction
// takes this lock speculatively on every ref update to check the packed
// backend, needs nothing from it when the session's ref lives loose, and
// falls back cleanly when refused. The tempting fix then was a CREATE-ONLY
// grant, the shape sessionRefDirs uses above. MEASURED and rejected:
// create-only buys the create and not git's own cleanup unlink, so every
// commit strands the lock FILE in the operator's git dir, and it kills
// the operator's unsandboxed `git gc` and `git pack-refs` at rc 128 until a
// human removes it. That rejection stands, and
// TestQAPackedRefsLockCreateGrantIsUnsafe still pins it — on a writable set
// with this entry REMOVED, or the subpath grant outvotes the create-only
// line the test exists to measure.
//
// What msex never measured is the other shape, and ADR 0059 does: the lock
// as a WRITABLE SUBPATH — create AND unlink — with `packed-refs` and
// `packed-refs.new` still denied. What the refusal actually cost was not
// the stderr line. Every git operation that ends by DELETING a pseudo-ref —
// `cherry-pick`, `revert`, `rebase`, on `--abort`, `--quit`, `--continue`,
// and on a clean run that never conflicted — asks for this lock, is
// refused, gives up the delete and exits 0. CHERRY_PICK_HEAD survives, and
// the session's next path-limited commit — the only form its PID allows —
// dies at `fatal: cannot do a partial commit during a cherry-pick`. With
// the unlink granted git finishes its own cleanup: every one of those verbs
// exits as git says, silently, leaving no blocker and no lock, and the
// commit after it lands.
//
// MEASURED by `docs/adr/0059-packed-refs-lock.probe.sh` (2026-09-11, darwin
// 25.4.0, git 2.50.1 Apple Git-155), and pinned by execution under the
// rendered profile with the shipped grant as the control, in
// TestQAWorktreeCommitLeavesNoStrayPackedRefsLock's D2 arms. Those arms are
// sandbox-execs and skip wherever a session may not apply a profile — which
// is every dispatched session on this fleet — so the PREMISE under them is
// measured a second way, without a sandbox, in
// TestQASequencerNeedsThePackedRefsLock: refuse the create by making the
// common dir read-only and the clean cherry-pick still exits 0, still
// strands CHERRY_PICK_HEAD, and the path-limited commit after it still dies.
//
// What the grant does NOT buy — probe-measured, and pinned by the D2.4 arms
// alone, since a read-only directory cannot tell these apart: the lock name
// is not a route to anything else. A hard link of `packed-refs` onto it is refused;
// a symlink can be planted at the name but a write THROUGH it is refused,
// because the profile resolves paths; renaming the lock onto `packed-refs`
// or onto `refs/heads/main` is refused; `packed-refs.new` is refused. A
// rewrite git genuinely wants to make — deleting a ref that is packed —
// fails at `packed-refs.new`, git rolls back, removes its own lock, and
// `packed-refs` is byte-identical afterwards.
//
// D3 — a stray `packed-refs.lock` is the OPERATOR's to remove, never a
// session's, and no gate prescribes its removal. Git's lock files carry no
// holder identity and no expiry, so a session cannot tell a stranded lock
// from a live `gc` holding one; the 71g2f recipe keeps naming the pseudo-
// refs in the session's OWN git dir and nothing under the common dir. This
// grant lets git clean up after ITSELF. It does not make the session a
// cleaner of shared state, and the PID cannot spell "only the lock you
// created", so that line is cooperative and is said here rather than
// dressed as a wall.
//
// What it adds is not a new class. A SIGKILL landing in the window a git
// process holds the lock strands it (SIGTERM and SIGHUP do not — git's own
// signal cleanup removes it); the same kill in the same window under the
// SHIPPED grant already strands `refs/heads/<branch>.lock` and the
// per-worktree `index.lock`, and the operator's `gc` already dies at rc 128
// on the stranded ref lock. Those signal arms and the window are MEASURED
// by `docs/adr/0059-packed-refs-lock.probe.sh` (2026-09-11, darwin 25.4.0,
// git 2.50.1), not by a test in this package — no arm here kills a git
// mid-transaction. Likewise the hand a session gains is the `pack-refs`
// exit code and not the ability to block the operator: a session that
// plants its OWN `refs/heads/<branch>.lock` has killed `gc` at rc 128 since
// m2wf.
//
// D4 — no L4 twin, and that is a decision rather than an omission. At L4
// the common dir is `:ro` with three overlays and no `.lock` sibling is
// ever bound, because a bind of an ABSENT source makes the source a
// DIRECTORY on the host (ADR 0038 decision 4, measured) — and this lock is
// absent whenever nothing holds it, so the bind would leave a
// `packed-refs.lock` DIRECTORY in the operator's git dir: the msex landmine
// made permanent. The sequencer verbs at L4 keep 71g2f's arm as their
// floor. See sessionCommonDirWrites in cage.go, which says the same thing
// where the other wall's reader stands.
//
// Exit hatch: delete the one entry. Every pin flips back to the shipped
// shape and the 71g2f arm is already the floor.
//
// `git gc` from inside a session dying separately at `gc.pid.lock:
// Operation not permitted` is not this: a session should not gc the shared
// repo, and that refusal is the point, not a gap — noted here because msex
// raised both and this is where the first one's answer lives.

// SeatbeltCarveOut computes the trailing block for a session: the three
// artifact classes ranger-base-6ne walked through, ENUMERATED at the
// artifact level and never at a repo root.
//
// That enumeration is the constraint, not a style: the store of record
// lives in the same tree as the constitution, and the writable set follows
// `.beads/redirect` into it so a caged persona can claim, comment and close
// (ranger-base-rhw). MEASURED on the security persona's live profile
// (2026-08-26):
// add the instance repo's `.beads` to this list and `touch` in it is refused
// — the deny beats the redirect grant exactly as it beats cwd — and the
// record stage dies with no observable, because parity grades denies and a
// cage that denies too much still prints "all gates realized". So: name
// `agents`/`state/gates`/the hook slots, never the tree they sit in, and if
// that ever changes, re-allow beadsHome(cwd) and beadsGitDirs after the
// deny.
//
//  1. The constitution — the promoted set, `envs/` and the manifest, read
//     off HomeConstitutionPaths so this list and the detector below cannot
//     drift apart. `personas/` is not in it: §5's exception is memory, and
//     memory is not law.
//
//  2. `state/gates` — every persona's L1 shims, rendered seatbelt profiles
//     and refusals logs. Rendered fresh at launch, so persistence was
//     already bounded; what was not bounded is WITHIN the session, where
//     rewriting a shim defeats L1 (the Bash(security:*) keychain tripwire
//     of ranger-base-khu, say) and erases the record that it did.
//
//  3. The L3 hook slots, asked of git rather than derived: `core.hooksPath`
//     moves them, and a worktree's live in the common git dir the profile
//     grants for commits (ranger-base-flz7 / rangerhq-b38m). Both repos a
//     session writes get it — its own, and the store of record's when a
//     redirect points there, since that repo's `.git` is granted too and
//     its prepare-commit-msg slot is what stamps the beads visibility
//     guard.
//
//     ADR 0038 adds the rest of that one rule — the persistent state that
//     tells a LATER, unsandboxed git which code to run is no session's to
//     write. `.git/config` and its `config.lock` sibling
//     (sessionGitConfigFiles), because `core.hooksPath` in it moves the
//     slot the line above denies and `fsmonitor`/`filter.*.clean`/an alias
//     are commands in their own right; and a linked worktree's identity
//     chain (sessionWorktreeIdentityFiles), because those files select
//     WHICH config and hooks that git reads. Not the transient
//     `git -c core.hooksPath=` form: no file is written, so no file deny
//     reaches it, and ADR 0038 item 3 names it a residual rather than
//     letting anyone read this block as "the redirect is closed".
//
//  4. ADR 0014 §3 — the PID's OWN path-scoped denies. `deny:
//     [Edit(docs/adr/**)]` is a subtree file-write deny (ADR 0014 §1), and
//     this block is the only place L2 can say it: the rule names a
//     directory INSIDE cwd, and cwd is granted whole to any PID that does
//     not deny Edit/Write bare, so nothing in the allow block can express
//     it. `parity.go` has claimed "L2 trailing deny (subpath …)" since
//     ranger-base-4ks; until this list existed, that claim was a row about
//     a profile line nobody rendered.
//
//     Only Subtree rules join it. A bare spelling (`Edit(**)`) is the
//     whole-tree rule and is realized by SeatbeltWritable omitting cwd, not
//     by a subpath; a file filter (`Edit(**/*.md)`) is unrealized at every
//     tier, and emitting a directory deny for it would be the wall claiming
//     a rule it does not hold. Both fall out of Resolve returning "".
//
//     `writable:` extras overlapping one of these lose, and lose HERE
//     rather than by arithmetic on the allow block: the deny is below the
//     grant, so last-match-wins is what makes deny-wins (ADR 0001) true at
//     this tier. `posse agent check` warns; the profile just refuses.
//
//  5. Known credential-store literals (ranger-base-hw18, ADR 0019 D2's
//     third store) — never a subtree, a file-read* deny on the file
//     itself. See credentialReadDenyLiterals for the runtime-aware,
//     GOOS-shaped reasoning; stateDirs is the launching runtime's own
//     state_dir declaration (ADR 0012 D4), the same value RenderSeatbelt
//     already carries, threaded through here so a runtime can still read
//     its own credential.
//
// writable is the allow block this block will follow: the seal needs to
// know which ancestors a grant made renamable.
func (a *App) SeatbeltCarveOut(ag *AgentFile, cwd, gatesDir string, writable []string, stateDirs ...string) SeatbeltCarveOut {
	var c SeatbeltCarveOut
	add := func(dst *[]string, p string) {
		if p != "" {
			*dst = append(*dst, absResolve(p))
		}
	}
	// addFile is add for an entry its producer means as a FILE: the same
	// path, except that a leaf a seat could have planted keeps its own name
	// (denyFileLeaf, ranger-base-fo1vb). Every list one file-shaped entry
	// joins goes through it, so Deny, DenyFile, Seed and Mask name it alike.
	addFile := func(dst *[]string, p string) {
		if p != "" {
			*dst = append(*dst, denyFileLeaf(p, writable))
		}
	}
	if a.Home != "" {
		for _, p := range a.HomeConstitutionPaths() {
			add(&c.Deny, p)
		}
		// Two of those are files (HomeConstitutionFiles), for the reason the
		// git chain below records the same thing. ADR 0015 §2 keeps the whole
		// area out of every grant and ConstitutionGrants is how that is
		// checked, so the bwrap render should never reach the missing-deny arm
		// over one of these — recorded anyway, because "unreachable" is a
		// property of another function and this is a property of the path.
		for _, p := range a.HomeConstitutionFiles() {
			add(&c.DenyFile, p)
		}
	}
	if a.StateDir != "" {
		// THE STATE DIR WHOLE, and the two named members below it are kept
		// all the same (ranger-base-2tc4f, finding ranger-base-lfkuk).
		//
		// `state/gates` and `state/hooks` were the whole of this block's
		// answer, and the answer was a LIST where the grant is a SUBTREE: a
		// session whose cwd CONTAINS posse's home is granted cwd whole, so
		// every member of state/ this list does not name stays writable.
		// MEASURED 2026-12-27 (ranger-base-lfkuk) over this package's own
		// constitution fixture, at 5e8871f3, write-granted and not denied
		// to that seat:
		// `state/` itself, `launch`, `herdr`, `prompts`, `pause.yaml`,
		// `dispatch-watch.pid`, `skills/<p>/claude`, `runtimes`,
		// `cages/<p>`. seatbelt.go:1209's census says what each of those is
		// and why none of it may be seat-writable — `launch/` holds the
		// spilled launch lines a pane sources OUTSIDE every wall, `herdr/`
		// the session records that carry a seat's `cage:`, `pause.yaml` and
		// the freeze dir control dispatch. That is a full wall escape, so
		// the deny is the subtree and not another name on the list.
		//
		// NOTHING A SEAT LEGITIMATELY WRITES IS LOST, and that is the same
		// census rather than an argument: every writer of a StateDir member
		// in this tree is the launcher or the dispatcher. What a seat writes
		// under state is its own gates dir's two audit logs, and Keep
		// re-allows those BELOW this deny at both mechanisms exactly as it
		// already does below the `state/gates` one — SBPL resolves last
		// match wins and SeatbeltProfile emits Keep after Deny; bwrap binds
		// the denies shallowest-first (so this one lands under
		// `state/gates`, not over it) and the Keep file binds after all of
		// them.
		//
		// THE TWO LINES BELOW STAY. dedupeStrings keeps the overlap from
		// growing the list, and each says something this one does not: a
		// reader of `state/gates`' paragraph is told which escape that deny
		// closes, and the pins that name them keep asserting the member and
		// not the subtree that happens to contain it today.
		add(&c.Deny, a.StateDir)
		add(&c.Deny, filepath.Join(a.StateDir, "gates"))
		// ADR 0052 D2's redirect dir, denied for exactly the reason
		// `.git/hooks` is below: on a managed hooks path that is where L3
		// lives, so a session able to write it is a session able to disarm
		// its own prepare-commit-msg — the same escape item 3 closes, one
		// directory over. Denied whole and unconditionally: the deny costs
		// a launch with no redirect nothing, and keying it on this launch
		// having one would leave the hole open on the next.
		add(&c.Deny, filepath.Join(a.StateDir, "hooks"))
		// The launcher's own worktree roots (launchertree.go), denied on the
		// same terms and for the same shape of reason: what lies under them
		// is a tree the launcher judges or replays a landing in, and a
		// session able to write one decides a verdict about bytes it wrote.
		//
		// A DENY HERE AND A REFUSAL AT THE RENDER, and the two are about two
		// grants. refuseLauncherTreeGrant refuses a render whose write set
		// reaches a root through a grant posse CHOSE or a PID declared,
		// because ADR 0100 D2(a)'s reason holds there — a wall that silently
		// narrows a promised grant fails later and somewhere else, and the
		// remedy is the PID's own list. The one grant that cannot be refused
		// is the session's working directory: the operator says where the
		// seat works, and a posse home that lives inside that directory is
		// the shape ADR 0015 §2 already answers HERE, with a printed
		// carve-out. MEASURED 2026-12-27 over this package's own
		// constitution fixture (sbNewFixture, where the home is a link into
		// the session's repo): `state/gates` and `state/hooks` were denied
		// and every other member of `state/` — the launcher roots among them
		// — was write-granted to that seat.
		//
		// Unconditional, for the reason the line above gives: a deny over a
		// root no grant reaches costs that launch nothing, and keying it on
		// this launch's grants would leave the hole open on the next one.
		for _, r := range launcherTreeRoots(a) {
			add(&c.Deny, r)
		}
	}
	for _, h := range sessionHooksDirs(cwd) {
		add(&c.Deny, h)
	}
	// ADR 0038: the file that can move that hooks dir, and the chain that
	// selects which config file a later git reads at all.
	//
	// Every path either producer names is a FILE, and that is recorded rather
	// than left for a consumer to infer: at the bwrap mechanism an absent deny
	// is created on the host before it is mounted, and three of these are
	// absent on every healthy repo (`config.lock`, `config.worktree`,
	// `config.worktree.lock`). DenyFile is where the producer says so.
	for _, p := range sessionGitConfigFiles(cwd) {
		addFile(&c.Deny, p)
		addFile(&c.DenyFile, p)
	}
	for _, p := range sessionWorktreeIdentityFiles(cwd) {
		addFile(&c.Deny, p)
		addFile(&c.DenyFile, p)
	}
	for _, d := range pidDeniedSubtrees(ag, cwd) {
		add(&c.Deny, d.Path)
	}
	// claude's executable config, read-only over the config-dir grant
	// (ranger-base-6akzw; claudeExecConfig says why and what was measured).
	// The files are seeded empty when absent, because a mount cannot cover a
	// name that is not there and the session could otherwise create it.
	rtGrants := runtimeStateGrants(stateDirs)
	cdirs, cfiles := claudeExecConfig(wallHome(), rtGrants)
	for _, d := range cdirs {
		add(&c.Deny, d)
		if claudeSweptConfigDir(d) {
			add(&c.Anchor, d) // kept non-empty at bwrap (ranger-base-v84cn)
		}
	}
	// codex's and grok's config.toml, read-only the same way (ADR 0090 D3;
	// runtimeConfigFiles has the measurement).
	cfiles = append(cfiles, runtimeConfigFiles(wallHome(), rtGrants)...)
	// ...and the rest of those homes' executable members
	// (ranger-base-zvgql; runtimeExecMembers has the measurement).
	xdirs, xfiles := runtimeExecMembers(wallHome(), rtGrants)
	for _, d := range xdirs {
		add(&c.Deny, d)
	}
	// codex's per-process tmp/ and shell_snapshots/, and grok's daemon/run/
	// (ranger-base-76mcd): read-only HERE, which is
	// the seatbelt reading. bwrapRender takes them back out of Deny and gives
	// the seat a private tmpfs over each instead (codexEphemeralDirs,
	// ranger-base-6ob20).
	for _, d := range runtimeEphemeralDirs(wallHome(), rtGrants) {
		add(&c.Deny, d)
	}
	// ...and the CONNECT half of the same question, which that write deny
	// does not answer: grok's leader and daemon sockets are paths a seat
	// may not connect(2) to (grokSocketPaths, ranger-base-q9bqu). Spelled
	// against the same home, and deliberately NOT narrowed by rtGrants —
	// grokSocketPaths' own comment says why a seat with no grok grant is
	// the case that matters. bwrapRender clears it.
	for _, p := range grokSocketPaths(wallHome()) {
		add(&c.DenyConnect, p)
	}
	// claude's debug/, the same two-step: write-denied HERE, and taken back
	// out by bwrapRender, which binds a private copy over it instead
	// (claudeDebugDir, ranger-base-ntt1w). A subpath deny, so it covers
	// CREATING and UNLINKING a name under it and not only writing one that is
	// already there — the deny has to stop a link being planted at
	// <cfg>/debug/<session id>.txt, which an uncaged claude would then follow.
	// The directory itself is denied too, so it cannot be replaced wholesale.
	add(&c.Deny, claudeDebugDir(wallHome(), rtGrants))
	cfiles = append(cfiles, xfiles...)
	for _, f := range cfiles {
		addFile(&c.Deny, f)
		addFile(&c.DenyFile, f)
		addFile(&c.Seed, f)
	}
	// claude's server-policy caches: a write deny with NO seed, and at bwrap
	// a /dev/null mask (ranger-base-l751c; claudeManagedCache has the
	// measurement).
	for _, f := range claudeManagedCache(wallHome(), rtGrants) {
		addFile(&c.Deny, f)
		addFile(&c.DenyFile, f)
		addFile(&c.Mask, f)
	}
	// codex's memories db: a read-only deny when it is there at launch, never
	// seeded, with no carve over -wal or -shm (ranger-base-sj78i;
	// codexMemoriesDBName has the measurement). A name that is not a regular
	// file carves nothing HERE and is refused by both renders
	// (codexMemoriesDBRefusal, ranger-base-mwdaq).
	dbs, _ := codexMemoriesDB(wallHome(), rtGrants)
	for _, f := range dbs {
		addFile(&c.Deny, f)
		addFile(&c.DenyFile, f)
	}
	// `posse upgrade`'s staging root, denied in EVERY profile and under
	// every blanket temp grant (ranger-base-ua625 finding 2;
	// upgradePrivateRootName has the measurement and says why the copy is
	// not simply moved somewhere else). The verb fetches a fresh checkout
	// there and then runs `make test` out of it, UNCAGED, as its caller —
	// so a seat able to write that tree for the twenty minutes the suite
	// takes is a seat choosing what the operator's box executes. The temp
	// grants are blanket, so the deny is too: it is rendered whether or not
	// an upgrade is running, because a seat's profile is fixed at its own
	// launch and the verb starts later.
	//
	// AT BWRAP IT IS RENDERED EXACTLY WHERE THE BLANKET GRANT SURVIVES
	// (ADR 0100 D5). Where a private /tmp is bound, step 1c and
	// bwrapDropTmpGrants take the grants this deny sits under out of the
	// write set, so nothing is left to deny and the render emits nothing for
	// it — and that is every production launch, which is the whole of what
	// the sentence this replaces was saying unconditionally. Where
	// bwrapSeatTmp STANDS DOWN (the home or the session dir is itself under
	// /tmp, which is every wall fixture of this package) no private /tmp is
	// bound, the blanket grants stay, and the deny IS rendered under them:
	// absent and inside a write grant, it gets the prep every such deny gets
	// (ADR 0080 D17/D18 shape 1) — `mkdir -p <grant>/posse-upgrade`, then
	// the mount over it. For a LAUNCH in that shape that is this wall doing
	// its job, since a seat that may write /tmp and holds no mount over
	// /tmp/posse-upgrade is the ranger-base-ua625 hole, so the prep is not
	// to be suppressed. For a test binary run UNCAGED the same step lands on
	// the host temp root, which the prep host fence admits by declaration;
	// D5 states that as a residual and prices it (prepHostFenceRootList).
	//
	// THE VERB STAGES UNDER ONE OF THESE AND NEVER UNDER os.TempDir()
	// (ranger-base-18brx): a deny over the grant ROOTS is not a deny over
	// the grants, because a TMPDIR can name a path strictly under one of
	// them, and the staging root used to be read from the TMPDIR of
	// whoever RAN the verb rather than from whoever rendered this profile.
	// upgradePrivateRoot takes the one member of this list that no launch
	// can vary, so a profile rendered here denies it whatever TMPDIR this
	// process read. The per-TMPDIR member stays all the same, and costs a
	// line: it is the root an OLDER installed binary stages under, which is
	// exactly the binary running during an upgrade that installs this one.
	for _, d := range upgradePrivateDenied(runtime.GOOS, os.Getenv("TMPDIR")) {
		add(&c.Deny, d)
	}
	// posse's plan-usage snapshot, read-only over the `.cache/posse` lock-dir
	// grant (ranger-base-olr0g): the dispatcher's usage guard trusts it, and
	// its readers already fail quiet on a dir they cannot write.
	for _, d := range posseCacheReadOnly(wallHome()) {
		if writeGranted(writable, absResolve(d)) {
			add(&c.Deny, d)
		}
	}
	c.Deny = dedupeStrings(c.Deny)
	c.DenyFile = dedupeStrings(c.DenyFile)
	c.Seed = dedupeStrings(c.Seed)
	c.Mask = dedupeStrings(c.Mask)
	c.Anchor = dedupeStrings(c.Anchor)
	// The session's own audit trail, by literal so no new file joins it.
	// Both are already inside a grant (the gates dir), so this re-allows
	// rather than widens.
	//
	// THE DIRECTORY IS RESOLVED AND THE LEAF IS NOT (ranger-base-xab99). Every
	// other entry here goes through absResolve, which follows a link at the
	// LAST component too — so a link planted at <gates>/refusals.log put its
	// target on this list, re-allowed for write at L2 and bound read-write at
	// its own spelling by bwrap. The gates dir is resolved like every grant
	// (the profile matches real paths); the leaf keeps its declared name, and
	// both renders refuse when that name is not a plain file (keepLeafRefusal,
	// bwrapLeafStat).
	if gatesDir != "" {
		gd := absResolve(gatesDir)
		for _, f := range []string{"refusals.log", "shell.log"} {
			c.Keep = append(c.Keep, filepath.Join(gd, f))
		}
	}
	// claude's projects/: read-only but for the seat's own key, whose memory/
	// is read-only again (ranger-base-r2uxm). The same list bwrap binds in
	// place (claudeProjectsBinds), read as ordered SBPL rules.
	c.Narrow = seatbeltProjectsNarrow(claudeProjectsBinds(wallHome(), rtGrants, a.claudeOwnSessionTree(cwd)))
	// claude's sessions/ peer registry: no read, no write (ranger-base-yaha3).
	c.DenyAll = claudeSessionsRegistry(wallHome(), rtGrants)
	// claude's prompt history and paste cache: no read, no write
	// (ranger-base-wj93u).
	c.DenyAll = append(c.DenyAll, claudePromptHistory(wallHome(), rtGrants)...)
	// claude's served-catalog cache and the box's retention throttle: no
	// read, no write (ranger-base-mbcbv).
	c.DenyAll = append(c.DenyAll, claudeCacheAndCleanupMarker(wallHome(), rtGrants)...)
	c.Seal = renameSeal(c.Deny, writable)
	for _, p := range credentialReadDenyLiterals(runtime.GOOS, stateDirs) {
		add(&c.DenyRead, p)
	}
	c.DenyRead = dedupeStrings(c.DenyRead)
	return c
}

// credentialReadDenyLiterals names the file-read denies ranger-base-hw18
// asks for: known credential-store files a caged session should never be
// able to read (ADR 0019 D2 item 3), minus whichever one belongs to the
// runtime THIS session is launching on — stateDirs is that runtime's own
// state_dir declaration (rt.StateDirs, ADR 0012 D4), the same value
// RenderSeatbelt already threads through, matched by the same literal
// spelling builtinRuntimes declares it in. A runtime denied its own
// credential cannot authenticate itself; every other runtime's credential
// file is never this session's business, ADR 0019's own words for it.
//
// Claude's own credentials file is the one exception denied even for a
// claude-launched session, and only on darwin: D2 store 3 names it the
// runtime's own keychain-fallback store — live when the keychain item is
// missing (S3, `security` exit 44), frozen once the keychain holds it again
// (S2) — written and read by the same login/refresh loop, never the store
// of record itself (the keychain item is, D2 store 1). A caged claude
// session authenticates with CLAUDE_CODE_OAUTH_TOKEN when it needs a
// credential injected at all (cageCredential, ADR 0002 §4) rather than by
// reading this file, so the deny protects the fallback file exactly in S3,
// at the accepted cost that a seatbelt-caged claude session cannot
// authenticate through it until the operator unlocks or re-grants the
// keychain. That is backwards on any other platform: D2 names the same
// path the store of record there, so denying it to a CLAUDE seat would
// strand that session's own credential behind a wall posse itself put up —
// goos is a parameter, not `runtime.GOOS` read here directly, so the branch
// a linux box would take is provable from a darwin one too (credential.go's
// meterStore made the same call, for the same reason).
//
// SINCE ADR 0080 D19 the non-darwin arm is "not THIS seat's runtime" and
// no longer "nobody". Being the store of record is a reason to spare the
// seat that owns it and is not a reason to open it to the three that do
// not, which is the rule the siblings below have always followed; before
// D19 a Linux codex, grok or bob seat could read claude's credential. The
// own() test is the same one the siblings take, and since ranger-base-ppnds
// it is a CONTAINMENT test over the declared state dirs rather than a string
// match on their spelling — see own() itself for what the match cost on this
// arm, which is the one arm where it stranded a seat.
//
// WHICH file that is, this function does not spell: it asks
// credentialFileCandidates. The deny was a home-shaped literal for as long
// as it existed, and CLAUDE_SECURESTORAGE_CONFIG_DIR / CLAUDE_CONFIG_DIR
// move where the runtime writes without moving the wall — a caged session
// on a box with either variable set had a deny over a path the runtime no
// longer uses and no deny over the one it does (ranger-base-x5f6p, off the
// security review at ranger-base-7pf1h). The resolution is the runtime's own,
// measured, and it lives in credential.go beside the reader that follows
// it, so the wall and the reader cannot come to disagree about where the
// file is. The literal lives there too: ADR 0019 D1 keeps credential
// spellings in the seam, and a second one here was an unregistered
// acquisition site by absencerules_qa_test.go's rule.
//
// The candidates are absResolve'd on the way in, like every other path in
// this carve-out — an SBPL literal filter matches the CANONICAL path
// (underDir's own note below), so a config dir reached through a symlink
// would otherwise be walked straight past. Denying a path that is not
// there costs nothing: the read is ENOENT either way.
//
// The THREE SIBLING runtimes are resolved the same way, and were not for as
// long as the claude half was (ranger-base-x5cbz, one runtime over from
// x5f6p): `~/.codex/auth.json` and `~/.grok/auth.json` were ExpandTilde
// literals while `$CODEX_HOME` / `$GROK_HOME` move those CLIs' homes, so on
// a box exporting either one the wall named a file the runtime no longer
// uses and missed the one it does. posse holds exactly one rule per sibling
// CLI for that — codexHomeIn / grokHomeIn (interstitial.go), which every
// other reader of those stores already asks (the cost adapters, the plan
// hint, the turn-outcome reader) — and this function was the third holder of
// the hardcoded spelling ranger-base-z65xu's sweep did not reach.
//
// bob is the third sibling and the newest (ranger-base-prjck, off the
// finding ranger-base-9k9ff). ranger-base-ymmiv landed bob as a fourth
// built-in with state_dir `~/.bob` (ADR 0060 D1, runtime.go), and D2 item 3's
// rule then had a fourth name to apply to with no deny behind it: MEASURED
// 2026-09-28 from a seatbelt-caged claude seat, `~/.bob/settings/auth-secrets.json`
// was READABLE (2062 bytes; the operator's Bob API token set) while the codex
// and grok stores beside it answered "operation not permitted". Its file name
// is NESTED — `settings/auth-secrets.json`, not a bare `auth.json` — which
// both spellings below take without comment, `stateDir + "/" + file` and
// filepath.Join alike. bobHomeIn has no env branch because the bundle has no
// override to honour; the measurement is in its own comment.
//
// BOTH spellings are denied per sibling, home-shaped and resolved, for the
// reason credentialFileCandidates gives for keeping claude's home
// unconditionally: whatever the CLI wrote before the variable moved it is
// still sitting in the home (ADR 0019 D2 store 3's keychain-fallback file), and
// a deny over an absent path costs nothing — the read is ENOENT either way.
// own() spares BOTH spellings for the owning runtime, as it always has: a
// runtime denied its own credential cannot authenticate itself wherever that
// credential now lives. What changed in ranger-base-ppnds is how it decides
// the store is this seat's — containment of the store's files in a declared
// state dir, not equality of two spellings of a directory name.
//
// The dedupe is INSIDE this function and not left to the caller's. With no
// variable set the two spellings per sibling are the same path, and while
// SeatbeltCarveOut does dedupe c.DenyRead, this function's OUTPUT is what
// the table pins compare with reflect.DeepEqual — an un-deduped pair would
// red them on the arm nothing moved at all.
//
// The no-home arm is guarded by the same `add` closure credentialFileCandidates
// uses, and for the same two shapes: codexHomeIn("") is "", whose
// filepath.Join with the file name is the RELATIVE path `auth.json`, and
// ExpandTilde with no HOME hands back its `~/…` literal. Both are made
// absolute against the SESSION's cwd by the deny loop, so either one
// unguarded is a wall over an ordinary file in the working directory rather
// than over a credential.
//
// RESIDUAL, stated rather than closed here because it is not this
// function's to close: these are read from the LAUNCHER's environment, and
// the launcher overlays the session's env sets on the child after this
// profile is rendered. The launch refuses when an env set carries either
// name — credentialDirVarsIn, herdrback.go — which is the wall for that
// hole; what this function cannot see, it does not pretend to.
//
// The sibling half reads CODEX_HOME / GROK_HOME from that same launcher
// environment, and deliberately gets NO env-set refusal beside
// credentialDirVarsIn's: the file this wall covers is written by ANOTHER
// runtime in the operator's environment, so a persona env set cannot move
// where the operator's codex or grok already wrote. The one arm where it
// could — a codex- or grok-launched session under the seatbelt on a box
// exporting its own home variable — is the arm own() spares anyway, by
// owning the DECLARED spelling and sparing the pair
// (ranger-base-b52r3's residual, stated there in full; ranger-base-ppnds
// kept that arm where it was on purpose).
func credentialReadDenyLiterals(goos string, stateDirs []string) []string {
	// own reports whether THIS seat's runtime owns a credential store, and it
	// asks the question the wall is about: does any file of that store lie
	// under a directory this launch DECLARED.
	//
	// It was a string equality against the declared state_dir literal until
	// ranger-base-ppnds, which is a different question wearing the same name
	// (finding 2 of the verify at ranger-base-vnp01). `state_dir:` REPLACES the
	// built-in list rather than merging (runtime.go, ADR 0021 D1), so the
	// literal that arrives here is whatever this box's operator typed — and
	// MEASURED on the linux arm, where ADR 0080 D19 newly subjects claude to
	// this test: `[<home>/.claude]` (the same directory, spelled absolutely)
	// and `["~/.claude/"]` (one trailing slash) both read as "not a claude
	// seat" and masked the seat off the credential it authenticates with,
	// which on linux is the store of record and not a keychain fallback
	// (ADR 0019 D2) — the one thing this function's own comment says a
	// runtime must never be denied.
	//
	// underDir is the containment rule every other such question in this file
	// uses, and it resolves both sides, so a spelling cannot dodge the test in
	// either direction. ExpandTilde first, because the declared value is a
	// `~/…` literal in every built-in: absResolve alone would hang it off the
	// session's cwd. A declared entry that is still not absolute after that
	// (no HOME to expand against) names no directory and is skipped rather
	// than resolved against cwd — credentialDenyable's own reasoning, one
	// caller over.
	//
	// WHOLE-STORE and not per-file, the same way the siblings have always
	// been: ownership is a fact about the RUNTIME, so a seat that owns the
	// store is spared every spelling of it, including the home copy whatever
	// the CLI wrote before a variable moved the write (ADR 0019 D2 store 3).
	// That is also what keeps the CODEX_HOME / GROK_HOME arm where
	// ranger-base-b52r3's residual left it: a codex seat declaring `~/.codex`
	// on a box exporting a moved CODEX_HOME is spared BOTH spellings, as it
	// was before this change, because the declared one is owned.
	//
	// A declared state dir wide enough to contain ANOTHER runtime's store
	// spares that store too — `state_dir: ["~"]` is the shape. That is not a
	// hole this wall can close: SeatbeltWritable grants every declared state
	// dir WRITE (its stateDirs loop), so a read deny inside one is theatre
	// anyway, and the breach is the grant. `posse runtime check` is where an
	// overlay that wide gets caught.
	// The rule itself is a package function since ranger-base-a8qfg, because
	// a SECOND wall asks it: the directory mask over a sibling store
	// (credentialStoreReadMaskDirs) spares exactly the store this one spares,
	// and two spellings of "is this seat's" would be two walls that can come
	// to disagree about whose credential it is.
	own := func(paths ...string) bool { return credentialStoreOwned(stateDirs, paths...) }
	var out []string
	add := func(p string) {
		if !credentialDenyable(p) {
			return
		}
		for _, q := range out {
			if q == p {
				return
			}
		}
		out = append(out, p)
	}
	// claude's own credential store. WHO it is denied to is two questions,
	// and only the first of them is GOOS's.
	//
	// On darwin the file is the runtime's keychain-FALLBACK store and the
	// keychain is the store of record (ADR 0019 D2 store 1), so it is denied
	// to every seat INCLUDING claude's own — the paragraph above has that
	// reasoning and its accepted cost in full.
	//
	// Everywhere else the file IS the store of record, so it follows the
	// rule every sibling runtime's credential already follows below: denied
	// to every seat but the one whose runtime owns it. That is own()'s
	// question and not GOOS's, and until ADR 0080 D19 this branch asked only
	// the GOOS one — so on Linux a codex, grok or bob seat could read
	// claude's credential, which is the ranger-base-9fl posture with the
	// runtimes swapped. On Linux the file sits inside the config directory
	// D19 grants a claude seat whole, so it is not masked there and the own()
	// arm is not a courtesy: a runtime denied its own credential cannot
	// authenticate itself.
	//
	// credentialFileCandidates either way — the resolver and not a literal
	// — so the Linux arm follows CLAUDE_SECURESTORAGE_CONFIG_DIR and
	// CLAUDE_CONFIG_DIR to wherever the runtime writes next, for the reason
	// ranger-base-x5f6p paid for on the darwin arm.
	//
	// own() asks whether a candidate lies under a declared state dir, so
	// this arm follows the config dir BwrapStateDirs puts first (bwrap.go)
	// as readily as it follows the `~/.claude` tree beside it. D19 keeps
	// both and should go on keeping both — whatever the CLI wrote in the
	// home before CLAUDE_CONFIG_DIR moved the write is still sitting there
	// — but a list that had lost the tree no longer reads here as "not a
	// claude seat", which is the coupling ranger-base-tc41o pinned and
	// ranger-base-ppnds took the sharp edge off.
	claude := credentialFileCandidates()
	if goos == "darwin" || !own(claude...) {
		for _, p := range claude {
			add(p)
		}
	}
	home, _ := os.UserHomeDir()
	for _, s := range credentialSiblingStores {
		// Both spellings, then one ownership question over the pair: the
		// declared spelling and the one the CLI's own home variable moves
		// the write to. No second guard on homeIn's answer: Join("", file)
		// is the relative `auth.json` and Join("mycodex", file) is
		// "mycodex/auth.json", and add refuses both for the one reason it
		// refuses either — neither is absolute (ranger-base-o05yg). own()
		// skips a non-absolute candidate for the same reason.
		files := s.files(home)
		if own(files...) {
			continue
		}
		for _, p := range files {
			add(p)
		}
	}
	return out
}

// credentialSiblingStore is one sibling runtime's credential store: the
// built-in `state_dir` spelling, the credential file inside it, and the CLI's
// own home resolver — which is the ONE rule per CLI for where that home is
// (interstitial.go, ranger-base-x5cbz).
type credentialSiblingStore struct {
	stateDir string
	file     string
	homeIn   func(string) string
}

// credentialSiblingStores is the table, and it is a table because TWO walls
// read it since ranger-base-a8qfg: credentialReadDenyLiterals names the
// credential FILE (both spellings) and credentialStoreReadMaskDirs names the
// DIRECTORY it sits in (both spellings), for the bwrap mask that covers a
// credential which is not there at launch. A second `~/.codex` spelled beside
// this one would be the unregistered-acquisition-site class ranger-base-x5cbz
// paid for one runtime over, so the dir mask derives its paths from here.
//
// THE ORDER IS THE APPEND ORDER the credential-deny table pins compare with
// reflect.DeepEqual (crdWant, seatbeltcredentialread_qa_test.go: claude,
// then codex, grok, bob), so it is not a set and must not be sorted.
//
// bob's file is NESTED and its resolver takes no environment override
// (bobHomeIn's own measurement); the two spellings per store are the same
// path whenever the CLI's home variable is unset, which is why both consumers
// dedupe their own output.
var credentialSiblingStores = []credentialSiblingStore{
	{"~/.codex", "auth.json", codexHomeIn},
	{"~/.grok", "auth.json", grokHomeIn},
	{"~/.bob", "settings/auth-secrets.json", bobHomeIn},
}

// files is the store's credential file, in both spellings: the declared
// state_dir's and the one this CLI's home variable moves the write to.
func (s credentialSiblingStore) files(home string) []string {
	return []string{ExpandTilde(s.stateDir + "/" + s.file), filepath.Join(s.homeIn(home), s.file)}
}

// dirs is the same pair as DIRECTORIES — the store itself, which is what the
// bwrap mask covers.
func (s credentialSiblingStore) dirs(home string) []string {
	return []string{ExpandTilde(s.stateDir), s.homeIn(home)}
}

// credentialStoreOwned reports whether THIS seat's runtime owns a credential
// store, and it asks the question both walls are about: does any file of that
// store lie under a directory this launch DECLARED. credentialReadDenyLiterals'
// own() carries the reasoning in full — why containment and not spelling
// (ranger-base-ppnds), why ExpandTilde before IsAbs, why whole-store and not
// per-file, and which hole a declared state dir wide enough to contain a
// sibling's store leaves open for `posse runtime check` rather than for this
// function.
func credentialStoreOwned(stateDirs []string, paths ...string) bool {
	for _, d := range stateDirs {
		dir := ExpandTilde(d)
		if !filepath.IsAbs(dir) {
			continue
		}
		for _, p := range paths {
			// credentialDenyable on the candidate for the same reason
			// filepath.IsAbs guards the declared dir: a relative
			// candidate resolves against the session's cwd, and this
			// test is all-or-nothing per store, so one of those reading
			// as owned would spare the ABSOLUTE spelling beside it. add
			// refuses the relative one anyway; this keeps it from
			// deciding for its sibling.
			if credentialDenyable(p) && underDir(dir, p) {
				return true
			}
		}
	}
	return false
}

// credentialStoreReadMaskDirs is SeatbeltCarveOut.ReadMaskDir's content: the
// sibling credential STORES this seat's runtime does not own, as directories,
// in both spellings and deduped. The field's own comment says what the mask
// is for and why claude's credential is not in this list.
//
// The ownership question is asked over the store's FILES and not over its
// directories, so it is the same question credentialReadDenyLiterals asks:
// whatever spares a seat the file spares it the directory around the file,
// and a seat cannot end up masked off a store it is trusted to read.
//
// A spelling that is not absolute is SKIPPED and never resolved against the
// session's cwd — grokHomeIn("") is "" and a relative CODEX_HOME names no
// home — which is credentialDenyable's rule for the file half. Absent is
// fine: the dir mask is the one wall here that does not care, because the
// render MAKES the directory it is about to cover (bwrap step 5b).
func credentialStoreReadMaskDirs(stateDirs []string) []string {
	home, _ := os.UserHomeDir()
	var out []string
	for _, s := range credentialSiblingStores {
		if credentialStoreOwned(stateDirs, s.files(home)...) {
			continue
		}
		for _, d := range s.dirs(home) {
			if !filepath.IsAbs(d) {
				continue
			}
			if d = absResolve(d); !containsString(out, d) {
				out = append(out, d)
			}
		}
	}
	return out
}

// credentialDenyable reports whether p can be named to the sandbox as a
// credential wall, which is one question and not three: is it ABSOLUTE. The
// deny loop absResolve's whatever it is handed, so anything else lands the
// wall under the session's working directory — a wall over an ordinary file
// the session may legitimately need, and no wall at all over a credential
// (ranger-base-b52r3 decision 3).
//
// Several routes reach that and one predicate closes all of them, which is
// why it is a predicate and not a guard at each: "" is no candidate at all;
// `~/…` is ExpandTilde handing its literal back because there is no HOME to
// expand against (ExpandTilde's own note, app.go); and a RELATIVE
// $CODEX_HOME or $GROK_HOME used to be codexHomeIn returning the variable
// verbatim (interstitial.go) for filepath.Join to hang the file name off,
// with the same relative value in CLAUDE_CONFIG_DIR reaching
// credentialFileCandidates, which shares this predicate for that reason.
//
// The first two were closed by spelling, each at its own site. The third
// reached the same place through the variable and was invisible to both,
// because the guard it walked past asked whether there was a home to name
// (`h != ""`) and a relative home is not empty (ranger-base-o05yg, measured
// before the fix: CODEX_HOME=mycodex denied "mycodex/auth.json", resolving
// inside the session's own directory).
//
// SINCE ranger-base-sczjy THE THIRD ROUTE NO LONGER ARRIVES HERE, and the
// predicate's answer to it has inverted for the right reason rather than
// gone away. runtimeHomeOverride (runtimehome.go) makes a relative value
// absolute at the ONE read of these variables, because the typed line hands
// the SEAT that same value and the seat resolves it against a different cwd.
// So `CODEX_HOME=mycodex` now yields the candidate
// `<posse's cwd>/mycodex/auth.json`, this predicate ADMITS it, and admitting
// it is correct: RuntimeHomePin types that same absolute value, so the
// directory walled and the directory the seat's CLI writes are one
// directory. What the relative value used to buy was no wall at all over a
// real credential file, which is the worse half of decision 3's sentence.
// CLAUDE_SECURESTORAGE_CONFIG_DIR is the fourth such variable and is read
// in credentialDirNamed (credential.go), not runtimeHomeOverride, because
// its set-and-empty arm must shadow CLAUDE_CONFIG_DIR; since
// ranger-base-8sxf5 that read makes a relative value absolute the same way,
// so the directory walled is the directory credentialDirPin types.
// The predicate stays for the two shapes no variable can carry.
//
// It stays a wall over an ABSOLUTE $CODEX_HOME — that is the arm the control
// in TestQACredentialReadDenyNamesNothingUnderTheCwdWithNoHome keeps honest.
func credentialDenyable(p string) bool { return filepath.IsAbs(p) }

// sessionHooksDirs names where git dispatches hooks for the repos a session
// can write: cwd's, and only cwd's. Asked of git (hooksDir), because a
// derived path is a statement about a file and not about git's behavior.
//
// THE STORE OF RECORD'S REPO IS NOT ONE OF THEM SINCE ranger-base-kfrpv,
// because it is not a repo a session can write any more: that grant was
// `beadsGitDirs` in SeatbeltWritable, and it is gone. A deny over a path no
// grant covers buys nothing, and at L3 it costs — an EXISTING deny renders
// a read-only bind whatever the grants say (bwrapPrivateArgs' loop only
// skips an ABSENT one), wall-watch lists that bind, and a host rename of
// the path under it kills the seat. So an operator `git config` or
// `branch -D` in the store repo used to end EVERY live bwrap seat on the
// box, which is the adjacent cost ranger-base-kfrpv names and this line
// ends.
func sessionHooksDirs(cwd string) []string {
	if cwd == "" {
		return nil
	}
	var out []string
	if h, err := hooksDir(cwd); err == nil {
		out = append(out, h)
	}
	return dedupeStrings(out)
}

// sessionGitConfigFiles is the other half of that deny (ADR 0038 decision
// 1). The hooks deny alone was UNSOUND — ADR 0023 non-goal 3 said so and
// left it open — because `core.hooksPath` moves the slot: plant a value in
// `.git/config` pointing at a directory the session may write, and the
// denied slot is simply not the one git dispatches from any more. And
// hooksPath is only the nearest spelling; `core.fsmonitor`, a
// `filter.*.clean`, an alias — each is a command a LATER, UNSANDBOXED git
// runs, whether that is the operator's daily git in the checkout, the next
// launch's L3 probe, or the launcher's own `git -C <worktree> rebase` at
// land time (worktree.go). Plain `git config core.hooksPath …` is not a bd
// verb, so no PID denies that spelling: where `.git` is writable today, any
// session can plant the persistent redirect.
//
// So: the same repo sessionHooksDirs walks — cwd's, and since
// ranger-base-kfrpv cwd's alone, for the reason that function's own note
// gives — and the same doctrine, asked of git (`gitPath`) rather than
// joined onto a git dir, because in a linked worktree the config git reads
// is the COMMON one and a derived path would have said otherwise.
//
// `config.lock` joins it as the SIBLING of the answered path, not as
// another question put to git: the lock git takes is the lockfile beside
// whatever config file it resolved, so the sibling is right by construction
// at any git version. What denying it buys, stated as what a measurement
// sees (ranger-base-xwepd): the refusal moves to LOCK CREATION. Under the
// deny git says "could not lock config file" and nothing of the attempted
// config reaches the disk at all; with the sibling allowed and the config
// still denied it says "could not write config file", because it already
// holds the lock with the whole new config written into it and fails one
// step later at the rename. Both arms measured by execution in
// seatbeltgitidentity_qa_test.go.
//
// This paragraph used to close "and no stray `config.lock` left in shared
// state ... the packed-refs.lock discipline (ranger-base-msex) applied
// before the fact". RETRACTED: `git config` removes its own lock when the
// rename fails, so no stray lock is left with this entry or without it
// (git 2.50.1, measured in both arms). The pin still asserts no stray lock,
// in both arms, as a regression guard — a stray one really would kill the
// operator's next `git config` and `git gc` — but it is not this entry's
// witness and must not be read as one.
//
// The measured cost of all of it is nothing (ranger-base-j5s0's table): the
// only in-cage-reachable config writers are bd verbs already denied at L1
// crew-wide, and posse's own `recordBead` stamping of `branch.*.posseBase`
// runs in the UNSANDBOXED launcher, which no profile touches.
func sessionGitConfigFiles(cwd string) []string {
	if cwd == "" {
		return nil
	}
	var out []string
	add := func(dir string) {
		c, err := gitPath(dir, "config")
		if err != nil {
			return
		}
		out = append(out, c, c+".lock")
	}
	add(cwd)
	return dedupeStrings(out)
}

// sessionWorktreeIdentityFiles names the files that select WHICH config and
// hooks a later git reads for this session's tree (ADR 0038 decision 2).
// Denying the config file above is only worth what the chain pointing at it
// is worth: `<worktree>/.git` is a one-line pointer at the per-worktree git
// dir, and `gitdir`, `commondir` and `config.worktree` inside that dir say
// where the tree is, which common dir it belongs to, and what extra config
// applies. The per-worktree git dir is granted WHOLE (sessionGitGrants — it
// holds the index and HEAD a commit writes), so all three are writable
// today, and `<worktree>/.git` sits in cwd, which is granted whole too.
//
// The reachable escape is not hypothetical: worktree.go runs
// `git -C <worktree> rebase` at land time, UNSANDBOXED, inside the tree the
// session just had. Point `commondir` at a directory the session may write
// and that git reads a config and a hooks dir of the session's choosing —
// the config deny walked around for exactly the git that matters most.
//
// Cost was ASSUMED zero rather than measured (these are written once, by
// `git worktree add`, and rewritten only by `git worktree move`/`repair`,
// which no session legitimately runs), so ADR 0038 item 2 asks for
// measurement by execution and for any literal a legitimate writer turns
// out to need to be dropped and RECORDED. MEASURED in
// seatbeltgitidentity_qa_test.go, and measured without a sandbox so the
// reading holds in a caged session too: a whole session's life — add,
// commit, checkout, status, rev-parse, the store of record's commit, and
// the launcher's own land-time rebase in the tree — leaves all five files
// byte-, inode- and mtime-identical (`config.worktree.lock` absent
// throughout, which is the reading that would have to change before that
// literal could be dropped), with a wrong arm showing the instrument does
// see a write. Nothing was dropped. The sandbox arms that grade the WALL
// are a separate question and skip inside a caged session
// (ranger-base-xjw9), which is why the cost half does not depend on them.
//
// Only a linked worktree has any of this. A main checkout's `.git` is a
// directory inside cwd with no pointer file and no `gitdir`/`commondir`,
// and its `config.worktree` is inert unless `extensions.worktreeConfig` is
// set — which is a write to the config file this same carve-out denies.
//
// The store of record's own identity chain is NOT here, deliberately: ADR
// 0038 item 2 is about the tree the session was dispatched into, and posse
// only ever makes the store a main checkout (`bd worktree create` writes
// the redirect from the worktree INTO the store, never the other way). A
// store that was itself a linked worktree would need this treatment too;
// that shape does not exist, and inventing a grant-shaped answer for it
// here would be a wall nobody has measured.
func sessionWorktreeIdentityFiles(cwd string) []string {
	dirs := LinkedGitDirs(cwd)
	if len(dirs) != 2 {
		return nil
	}
	var out []string
	// The pointer FILE lives at the worktree top level, which is cwd for a
	// dispatched session but need not be for `posse gates <persona>` run
	// from a subdirectory — so ask git rather than joining onto cwd, the
	// same reason gitPath exists.
	if top := worktreeTop(cwd); top != "" {
		out = append(out, filepath.Join(top, ".git"))
	}
	// `config.worktree.lock` is the same sibling reasoning as the config
	// file's own lock above, applied in the one place it was not
	// (ranger-base-xwepd). git writes config.worktree through a lockfile
	// like any other config file, so without the sibling a refused
	// `git config --worktree` lands at "could not write" with the whole
	// attacker-chosen file already on disk in the lock, instead of at
	// "could not lock" with nothing written (both MEASURED, git 2.50.1).
	// Costs nothing: no legitimate writer of this file exists in a caged
	// session, which is why the file itself is denied.
	for _, n := range []string{"gitdir", "commondir", "config.worktree", "config.worktree.lock"} {
		out = append(out, filepath.Join(dirs[0], n))
	}
	return dedupeStrings(out)
}

// worktreeTop is the working tree's root as git reports it. "" when git
// cannot answer — a bare repo, or no repo at all — and the caller then
// names no pointer file rather than guessing at one.
func worktreeTop(dir string) string {
	out, err := protocolCmd(exec.Command("git", "-C", dir, "rev-parse", "--show-toplevel")).Output()
	if err != nil {
		return ""
	}
	top := strings.TrimSpace(string(out))
	if top == "" {
		return ""
	}
	if !filepath.IsAbs(top) {
		top = filepath.Join(dir, top)
	}
	return top
}

// pidDeniedSubtrees resolves the PID's path-scoped write denies for a
// session in cwd — ADR 0014 §3's list, in the order the PID wrote them.
//
// Resolve does the deciding and this does not second-guess it: `~` expands,
// a relative glob joins the session dir, the result goes through the same
// resolver as every other path in the profile (so a symlinked spelling
// cannot dodge the wall in either direction), and everything that is not a
// subtree — the bare spellings, the file filters — comes back "" and is
// dropped. What is left is exactly the set parity.go's `L2 trailing deny
// (subpath …)` row names.
//
// Nothing here asks whether the path is inside a grant. A deny outside one
// is already covered by the profile's default deny and costs a line; a deny
// INSIDE one is the whole point. The one thing the caller must not do is
// put these anywhere but the trailing block: deny-before-allow leaks
// (MEASURED, ADR 0014 §3).
func pidDeniedSubtrees(ag *AgentFile, cwd string) []pidDeny {
	if ag == nil {
		return nil
	}
	var out []pidDeny
	for _, d := range pathScopedWrites(ag.Deny) {
		if p := d.Resolve(cwd); p != "" {
			out = append(out, pidDeny{Rule: d.Rule, Path: p})
		}
	}
	return out
}

// pidDeny is one such rule beside the directory it resolved to. The pair
// travels together because `posse gates` prints both: a resolved path with
// no rule beside it is a line an operator cannot check against the PID.
type pidDeny struct {
	Rule string // the rule as the PID wrote it, e.g. "Edit(docs/adr/**)"
	Path string // the resolved directory the profile denies
}

// renameSeal names the directories that must be denied as LITERALS so a
// rename cannot carry a denied tree out from under its own deny. A subpath
// deny is a statement about a PATH: `mv rhq rhq2` is a write on `rhq`,
// which no deny below it names, and `rhq2/agents` is then writable — the
// whole carve-out walked around in one command, silently and reversibly
// (measured, and refused once the literal is there).
//
// It walks up from each denied path while BOTH the directory and its own
// parent are granted, because a rename needs write on the source and on the
// destination beside it: the first ancestor whose parent no grant covers
// cannot be renamed anywhere, and the walk stops there rather than emitting
// denies for every directory up to /. In the ordinary session — cwd is a
// project, the home is elsewhere — that is one entry or none; it is the
// session dispatched INTO the constitution repo that grows the list, which
// is the session this bead is about.
// It takes a pathMemo because it is one of the four loops pathMemo's comment
// prices: every ancestor of every denied path asked the whole writable set,
// and each question re-resolved both sides. The denied paths share their
// ancestors, so the distinct set is small and the memo is nearly all of the
// saving.
func renameSeal(denied, writable []string) []string {
	return renameSealWith(newPathMemo(), denied, writable)
}

// renameSealWith is renameSeal with the memo supplied, so a pin can read how
// many paths one call resolved (sealresolve_qa_test.go).
func renameSealWith(m *pathMemo, denied, writable []string) []string {
	var out []string
	for _, d := range denied {
		for p := filepath.Dir(d); ; p = filepath.Dir(p) {
			parent := filepath.Dir(p)
			if parent == p || !writeGrantedMemo(m, writable, p) || !writeGrantedMemo(m, writable, parent) {
				break
			}
			out = append(out, p)
		}
	}
	return dedupeStrings(out)
}

// writeGranted reports whether any entry of a writable set covers p — the
// question the sandbox asks of the allow block, not string equality.
func writeGranted(writable []string, p string) bool {
	return writeGrantedMemo(nil, writable, p)
}

// writeGrantedMemo is writeGranted resolving through m. Beside the memo it
// also hoists p's own resolution out of the loop: underDir resolved BOTH
// sides per entry, so a 20-entry writable set asked p's resolution twenty
// times for one question. Same answer — one call, one filesystem — and it is
// the half of the saving every one of writeGranted's own callers gets for
// free, memo or not.
func writeGrantedMemo(m *pathMemo, writable []string, p string) bool {
	rp := m.resolve(p)
	for _, w := range writable {
		if insideDir(m.resolve(w), rp) {
			return true
		}
	}
	return false
}

// HomeConstitutionPaths names what at the home is prose in force, and so
// must be in NO session's writable set (ADR 0015 §2/§3): the promoted set,
// the manifest that anchors it, and — §7 — the secret env values, which are
// not promoted but are no session's to write either. `secrets/` joins them
// on the same terms one class up (ADR 0019 D1): a store a session may not
// be handed is not a store a session may edit.
//
// The three things at the home that are deliberately NOT here: `state/`,
// which is posse's own runtime data — no longer granted to a seat
// (ranger-base-6akzw), but not prose in force either; `personas/<self>`,
// §5's named exception; and the gates dir, which lives under state/.
func (a *App) HomeConstitutionPaths() []string {
	var out []string
	for _, p := range PromotedPaths {
		out = append(out, filepath.Join(a.Home, p))
	}
	return append(out, a.EnvsDir, a.SecretsDir, a.PromoteManifestPath())
}

// HomeConstitutionFiles is the FILE-shaped subset of that list: the promoted
// `config.yaml` and the promote manifest. Everything else it names is a
// directory.
//
// Joined onto a.Home the way HomeConstitutionPaths joins, and off the same
// PromotedConfigFile constant that list is built from, so the two cannot come
// to disagree about either half of the path — not about the home (an App
// built by hand with no ConfigPath set is the shape that would have), and not
// about the basename the day the seed renames it. Its one caller is
// SeatbeltCarveOut's DenyFile, whose own comment says what a consumer does
// with the answer.
func (a *App) HomeConstitutionFiles() []string {
	return []string{filepath.Join(a.Home, PromotedConfigFile), a.PromoteManifestPath()}
}

// ConstitutionGrants reports which of those a writable set reaches. Empty
// is the property ADR 0015 §2 claims — "seatbelt never grants the home's
// constitution area" — and returning the offenders rather than a bool is
// what lets `posse gates` PRINT the answer: a wall an operator can read off
// the output is a wall that gets checked, and this one replaced a carve-out
// list nobody could audit.
//
// Containment is tested both ways round. A grant that covers the area is
// the obvious breach; a grant that lands INSIDE it (a PID's `writable:`
// naming `~/.config/posse/agents/x`) is the same breach spelled smaller.
// The sibling regexes are checked too, and by their own rule rather than
// by underDir (ranger-base-cypy1). `<base>.<suffix>` is not UNDER `<base>`
// — filepath.Rel says `../<base>.<suffix>` — so a base whose sibling
// namespace happens to contain a constitution path would pass this check
// while granting it. `~/.config/posse/config` as a `state_dir:` is the
// shape: its siblings include `config.yaml`. Prefix-matched here, which is
// exactly the reach sbSiblingRegex renders.
func (a *App) ConstitutionGrants(writable []string, siblings ...string) []string {
	var out []string
	for _, p := range a.HomeConstitutionPaths() {
		hit := false
		for _, w := range writable {
			if underDir(w, p) || underDir(p, w) {
				hit = true
				break
			}
		}
		for _, b := range siblings {
			if hit {
				break
			}
			if strings.HasPrefix(absResolve(p), absResolve(b)+".") {
				hit = true
			}
		}
		if hit {
			out = append(out, p)
		}
	}
	return out
}

// absResolve is the path the sandbox will match on: absolute, with
// symlinks resolved over the longest existing prefix.
func absResolve(p string) string {
	pathCensusCount(&pathCensusReads, p)
	if abs, err := filepath.Abs(p); err == nil {
		p = abs
	}
	return resolveExisting(p)
}

// pathMemo answers absResolve once per distinct path for ONE UNIT OF WORK.
//
// absResolve is a filesystem read — filepath.EvalSymlinks over the longest
// existing prefix, one Lstat per component, and resolveExisting climbs when
// the leaf does not exist yet — and the render path asks it of the same
// FIXED lists inside nested loops: a grant set per path component per bind
// source (bwrapCarvePins, bwrapPinned, bwrapGrantMounts), a writable set per
// ancestor per denied path (renameSeal). None of those lists changes while
// the loop runs, and every iteration re-resolved all of it.
//
// MEASURED 2026-12-28, this box (linux 7.2.15, 16 cores, 27.2 GiB,
// go1.27.3-X:nodwarf5), internal/posse's arm 1 run whole with its testlog
// streamed to a counter: 70,579,600 logged os calls, 69,682,242 of them
// `stat`, and 45.8% of the package's CPU samples inside
// filepath.EvalSymlinks. Four loops were 30.8% of the arm between them —
// bwrapCarvePins 17.7%, renameSeal 8.0%, bwrapPinned 3.8%, bwrapGrantMounts
// 1.3% — all of it spent re-resolving a list each had already resolved. The
// arm's own wall, the two binaries run back to back in one suite slot:
// 310s before, 198s after. ranger-base-sspjk has the census;
// docs/notes.d/ranger-base-sspjk.md has the per-caller table.
//
// SCOPED TO A CALL AND NOT TO THE PROCESS, and that is the whole of its
// safety. A package-level cache would be a claim that no path this process
// resolves ever moves, and this package's own tests plant a symlink at a
// name, render, remove it and render again — the second answer has to be the
// new one, which is the defect those tests exist to catch. A memo made at
// the top of one render claims only that the filesystem does not move DURING
// that render, which every one of these loops already assumed: each resolved
// the same string repeatedly and compared the answers as if they were one
// answer. Where that claim does not hold the loop was already incoherent.
//
// A NIL *pathMemo RESOLVES EVERY TIME, which is the behaviour before this
// existed. It is the right value for a call site with nothing to memoise —
// one question about one path — and it keeps the helpers below usable from
// the twenty-odd callers that are not in a loop without making each of them
// declare a scope it does not have.
// TWO COUNTERS AND NOT ONE, because a pin needs both halves to be
// discriminating (sealresolve_qa_test.go). `resolves` alone cannot see a
// loop that stops asking the memo at all — a call site put back to
// absResolve, or handed nil — because such a loop reports zero, which reads
// exactly like the cheapest possible answer. `asks` is what says the
// questions are still being asked, and the property is the RATIO: ask the
// nested loop's worth, resolve the distinct paths. Neither a wall clock nor
// a syscall count is a thing a test on this box can assert.
type pathMemo struct {
	seen     map[string]string
	asks     int // calls to resolve, memo hits included
	resolves int // calls that reached absResolve, i.e. the filesystem
}

func newPathMemo() *pathMemo { return &pathMemo{seen: make(map[string]string)} }

// resolve is absResolve, once per distinct path for the life of m.
func (m *pathMemo) resolve(p string) string {
	pathCensusCount(&pathCensusAsks, p)
	if m == nil {
		return absResolve(p)
	}
	m.asks++
	if r, ok := m.seen[p]; ok {
		return r
	}
	r := absResolve(p)
	m.resolves++
	m.seen[p] = r
	return r
}

// pathCensus is how a pin reads what a PRODUCTION call resolved, rather than
// what a memo the TEST made resolved.
//
// WHY IT EXISTS (ranger-base-dda5z). Every counter pin in
// sealresolve_qa_test.go reads its asks/resolves pair off a memo the test
// itself constructed and handed to a `*With` variant, and checks the
// production wrapper only through reflect.DeepEqual of its ANSWER — which a
// nil memo satisfies BY DESIGN, the memo being required not to change the
// answer. So the one line each `*With` variant exists for,
// `xWith(newPathMemo(), …)`, was covered by nothing: MEASURED 2026-12-28,
// reverting any of bwrapPinned, bwrapGrantMounts, bwrapCarvePins or
// bwrapIsMountDstMemo to resolve without a memo left all six pins green, and
// the testlog backstop's 2.6x margin did not reach the worst of them either.
// aji0d's gatesPathAsked/gatesPathWalked, landed in the same window, is the
// shape that does not have this hole, and this is that shape: the counter
// the PRODUCTION path increments, read around a production call.
//
// THE ENUMERATION ABOVE IS WHAT THAT PASS MEASURED AND NOT WHAT THE TREE HAS
// (ranger-base-2yjcn). `grep -rn 'newPathMemo()' --include='*.go' internal
// cmd | grep -v _test.go` names SIX production call sites, and that pass
// armed four of them — bwrapPinned, bwrapGrantMounts, bwrapCarvePins and
// renameSeal, with bwrapIsMountDstMemo covered as a fifth revert inside the
// carve arm's loop. The two left were ADR 0100's refusal arms,
// bwrapRefuseUnpinnedSource and bwrapRefuseUnpinnedDst, each hoisting one
// memo outside a loop that asks bwrapPinnedWith once per mount, which is
// bwrapCarvePins' shape. Both are on BwrapArgs' own path, so every walled
// seat render runs both. They have arms of their own now
// (sealresolve_qa_test.go); run that grep before adding a call site, because
// the backstop reaches none of this — MEASURED 2026-12-29, the same box: with
// both sites reverted to `var pm *pathMemo` the backstop read 784,322 os
// calls SHIPPED and 784,322 MUTANT, not one call of movement.
//
// SCOPED BY PREFIX, because the counters are package-level and arm 1 runs
// parallel. absResolve is called from nearly everything here, so a bare
// delta around one call would count sibling tests' reads as this call's. A
// census counts only paths under the root its pin registered — each arm's
// fixture root is a name nothing else in the package uses — and both halves
// are filtered identically, so the RATIO the pins assert is unchanged by
// what the filter drops (the components above the root: `/`, and a temp
// root's own ancestors).
//
// ONE RELAXED ATOMIC LOAD per absResolve and per memo ask is its whole cost
// on the production path, against the EvalSymlinks walk it is counting;
// with no census registered the load answers nil and nothing else runs.
// (gatesPathAsked pays two unconditional adds on a path about to fork a
// process, which is the same trade one notch less careful.)
var (
	pathCensusPrefix atomic.Pointer[string]
	pathCensusAsks   atomic.Int64
	pathCensusReads  atomic.Int64

	// pathCensusMu serializes the censuses against each other: there is one
	// counter pair, so two at once would each read the other's work.
	pathCensusMu sync.Mutex
)

// pathCensusStart begins a census of paths at or under prefix and returns
// the stop that ends it and reads it back: asks is every pathMemo question
// about such a path, reads is every absResolve of one, memo or no memo.
//
// It holds pathCensusMu for the window, so stop goes IMMEDIATELY after the
// call being measured, with nothing that can t.Fatal in between — a census
// left open holds the lock and every other arm waits on it until the
// package's own timeout.
func pathCensusStart(prefix string) func() (asks, reads int64) {
	pathCensusMu.Lock()
	pathCensusAsks.Store(0)
	pathCensusReads.Store(0)
	p := prefix
	pathCensusPrefix.Store(&p)
	stopped := false
	return func() (int64, int64) {
		asks, reads := pathCensusAsks.Load(), pathCensusReads.Load()
		if !stopped {
			stopped = true
			pathCensusPrefix.Store(nil)
			pathCensusMu.Unlock()
		}
		return asks, reads
	}
}

// pathCensusCount adds one to c when a census is running and p is under its
// prefix.
func pathCensusCount(c *atomic.Int64, p string) {
	if pre := pathCensusPrefix.Load(); pre != nil && strings.HasPrefix(p, *pre) {
		c.Add(1)
	}
}

// underDir reports whether p is dir or inside it, compared as the sandbox
// sees them — /tmp and its /private/tmp real path are the same directory.
//
// A STRING comparison, deliberately, and it stays one. Its callers decide
// sandbox grants, cage mounts, PID `writable:` reach and store placement,
// and for most of them the spelling is the subject: a containment rule
// about a path some other program will match has to compare what that
// program matches, which is also why insideDir below is split out
// (ranger-base-ie68e). The cost is that two spellings of
// one directory can disagree: on a case-insensitive volume `real/REPO` and
// `real/Repo` are one directory and EvalSymlinks keeps the caller's case,
// so Rel reports `..`. A caller whose question is only ever about the
// DIRECTORY wants underSameDir (visibility.go), which answers by identity;
// widening this one would move grant decisions, which is nobody's accident
// to have (ADR 0082 D4, ranger-base-oczuq).
func underDir(dir, p string) bool {
	return insideDir(absResolve(dir), absResolve(p))
}

// insideDir is underDir's comparison with no resolution of its own: both
// sides arrive resolved as far as the caller means them to be. Split out
// because one caller needs the two sides resolved DIFFERENTLY — a
// containment rule about a path some other program will read has to compare
// the spelling that program matches, not the inode the write lands on
// (personamode.go's refusePersonaModeGlobalWrite, ranger-base-ie68e).
func insideDir(dir, p string) bool {
	rel, err := filepath.Rel(dir, p)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// beadsGitDirs names the git directories of the repo the store of record
// lives in: `<root>/.git`, and whatever `--git-dir` and `--git-common-dir`
// answer for it. `git rev-parse` is the only thing that can tell those two
// apart — a worktree's .git is a file, and beadsHome follows a redirect
// into one. <repo>/.git leads regardless, so a target git cannot answer
// for is still named.
//
// IT GRANTS NOTHING ANY MORE, and that is the whole of ranger-base-kfrpv.
// It was SeatbeltWritable's and launchWritableRoots' answer to "what does
// a session write when the store is in another repo", on the reason that bd
// committed there — and for a store in another repo the set it returns is
// that repo's git dirs UNNARROWED, so objects, objects/info, info/,
// packed-refs, refs/heads, refs/replace, index and logs were all writable
// from inside the wall. Both grants are gone; nothing commits in the store
// repo but the launcher, uncaged.
//
// ONE CALLER IS LEFT, and the store it answers for is the SESSION's own:
// recordGitTargets' main-checkout arm, where `sessionGitGrants` answers
// nothing on purpose because cwd's own grant already covers `.git`, and
// this names exactly that `<cwd>/.git`. A second caller that wants another
// repo's git dirs is a grant, and the measurement above is why there is not
// one.
func beadsGitDirs(home string) []string {
	root := filepath.Dir(home)
	out := []string{filepath.Join(root, ".git")}
	for _, flag := range []string{"--git-dir", "--git-common-dir"} {
		b, err := protocolCmd(exec.Command("git", "-C", root, "rev-parse", flag)).Output()
		if err != nil {
			continue
		}
		g := strings.TrimSpace(string(b))
		if g == "" {
			continue
		}
		if !filepath.IsAbs(g) {
			g = filepath.Join(root, g)
		}
		out = append(out, g)
	}
	return dedupeStrings(out)
}

// RenderSeatbelt writes the profile for a persona LAUNCH and returns its
// path (RHQ_HOME/state/gates/<persona>/seatbelt.sb).
func (a *App) RenderSeatbelt(ag *AgentFile, cwd string, stateDirs ...string) (string, error) {
	return a.renderSeatbeltInto(wallWrite{}, ag, cwd, stateDirs...)
}

// renderSeatbeltInto is that render with `w` saying where the profile lands
// (wallWrite, wall.go): the live gates dir for a launch, and this process's
// report dir for a reader — `posse gates <persona>` and parity's two probes.
// renderBwrapWall's twin half of ranger-base-6s5mo, and the same rule in the
// same words: the render is identical, the gates dir is an input to it
// either way, and only a LAUNCH writes into it.
//
// `w.Prep` is nothing here, deliberately: sandbox-exec grants a path that
// does not exist, so this mechanism has no prep to make, to skip or to
// require (RenderBwrap's own note on why the other one has all three, and
// wallPrep's on what a reader's probe does about it).
func (a *App) renderSeatbeltInto(w wallWrite, ag *AgentFile, cwd string, stateDirs ...string) (string, error) {
	gatesDir := a.GatesDir(ag.Name)
	dest := w.Dir
	if w.live() {
		dest = gatesDir
		if err := os.MkdirAll(dest, 0o755); err != nil {
			return "", err
		}
	}
	p := filepath.Join(dest, "seatbelt.sb")
	// With the seat store's wall applied (ranger-base-5blmt, seatbeltseatstore.go).
	writable, carve := a.seatbeltSets(ag, cwd, gatesDir, stateDirs...)
	// The ssh keys a seat that is not the pusher must not read
	// (ranger-base-7m3up; ighvi closed the bwrap arm of the same list).
	if _, err := withSSHKeyReadDeny(ag, cwd, &carve); err != nil {
		return "", err
	}
	withRexNodeReadDeny(&carve)
	if err := keepLeafRefusal(carve.Keep); err != nil {
		return "", err
	}
	if err := codexMemoriesDBRefusal(stateDirs); err != nil {
		return "", err
	}
	// The launcher's own landing trees are in no seat's write set, at this
	// mechanism as at the other (refuseLauncherTreeGrant, launchertree.go).
	// One function for both renders, so a `writable:` extra that bwrap
	// refuses is not a profile sandbox-exec writes.
	if err := refuseLauncherTreeGrant(a, cwd, writable); err != nil {
		return "", err
	}
	// A file-shaped deny whose name a seat could have planted as a link
	// (ranger-base-fo1vb); bwrapRender asks the same function.
	if err := denyFileLeafRefusal(carve, writable); err != nil {
		return "", err
	}
	prof := SeatbeltProfile(ag.Name, writable, SeatbeltSiblings(stateDirs, carve), carve, sessionRefDirsFor(ag, cwd)...)
	return p, os.WriteFile(p, []byte(prof), 0o644)
}

// denyFileLeaf is the carve-out entry for a FILE-shaped deny: absResolve(p),
// except where the seat could have made the leaf itself, in which case the
// directory is resolved and the leaf keeps its name (ranger-base-fo1vb).
//
// WHY. absResolve follows a link at the LAST component too, so a link at a
// file-shaped deny's name put its TARGET on the deny list. SBPL then denied
// the target and bwrap bound it over itself, and nothing covered the name: it
// stayed a link inside a directory the seat writes, which the seat could
// repoint or replace with a file of its own, and which an uncaged reader
// follows to wherever the seat pointed it. Every producer whose leaf sits in
// a seat-writable directory can be planted that way while the file is
// absent: the CLI homes' executable config and their seeds, claude's
// server-policy caches, codex's memories db, and git's lockfiles and
// per-worktree identity files.
//
// "COULD HAVE MADE" IS "ITS DIRECTORY IS INSIDE THE WRITE SET". That is the
// census rather than a list: a name the seat can create is a name in a
// directory it may write. HomeConstitutionFiles never qualifies (ADR 0015 §2
// keeps that area out of every grant), so an operator's own link at
// config.yaml is still followed, as before, and its target is what is denied.
//
// The kept leaf is refused by both renders when it is not a regular file
// (denyFileLeafRefusal), the way the mask arm refuses a masked name; following the link and judging the target
// instead is the check-then-use ADR 0100 rejects A2 for. For a leaf that is
// a regular file or absent, the two spellings are the same path.
func denyFileLeaf(p string, writable []string) string {
	abs := p
	if a, err := filepath.Abs(p); err == nil {
		abs = a
	}
	dir := resolveExisting(filepath.Dir(abs))
	if !writeGranted(writable, dir) {
		return absResolve(p)
	}
	return filepath.Join(dir, filepath.Base(abs))
}

// denyFileLeafRefusal is denyFileLeaf's other half, asked by both renders
// before they emit anything: a file-shaped deny whose directory the seat may
// write must be a regular file or nothing. A link — live or dangling — is
// refused, because no rule over the name can stop the seat replacing it (a
// mount follows it to its target, and SBPL matches the resolved path). Any
// other non-regular file is refused with it, as the mask arm does.
// A skip would leave the name exactly as writable as the bug did.
//
// A HARD LINK is refused too (ranger-base-w23y4): it is a regular file, but
// its inode has another name the seat may write, so a read-only carve over
// this name leaves the content seat-controlled. storeSingleEntry's rule, as
// keepLeafRefusal uses it; it fails closed when the count cannot be read.
//
// A DANGLING LINK AT A SEEDED NAME was not a write through the link before
// this either: PrepSeed is O_EXCL, so the seed failed EEXIST and the ro-bind
// of a missing source then failed the launch. It is refused here first, with
// the remedy named.
func denyFileLeafRefusal(c SeatbeltCarveOut, writable []string) error {
	for _, p := range c.DenyFile {
		if !writeGranted(writable, filepath.Dir(p)) {
			continue
		}
		fi, err := os.Lstat(p)
		switch {
		case os.IsNotExist(err):
			continue
		case err != nil:
			return Die("posse cannot wall %s read-only: lstat: %v — a name that cannot be asked about is not certified to be the file this deny is for (ranger-base-fo1vb)", p, err)
		case !fi.Mode().IsRegular():
			return Die("posse cannot wall %s read-only: it is a %s, not a regular file, in a directory this seat may write, so a deny over it would land on whatever it names and leave the name writable. Remove it on the host and relaunch, and never exempt it (ranger-base-fo1vb)", p, fi.Mode().Type())
		case !storeSingleEntry(fi):
			return Die("posse cannot wall %s read-only: it is a hard link, a regular file with more than one name, in a directory this seat may write, so a deny over this name leaves the same inode writable through its other name. Replace the hard link with a plain copy on the host and relaunch (ranger-base-w23y4)", p)
		}
	}
	return nil
}

// keepLeafRefusal is the L2 half of ranger-base-xab99: a Keep literal is
// `(allow file-write* (literal <p>))` after the carve-out's deny, and it is
// only the session's own audit log while <p> is a plain regular file with one
// name, or nothing yet (sandbox-exec creates it on first append). A link at
// <p> is refused rather than followed: following it and judging the target is
// the check-then-use ADR 0100 rejects A2 for, and at L2 the literal itself
// grants unlink and create at that name, so a seat could plant the link
// during one session for its next. A hard link is refused for the same
// reason — another file's inode under the log's name (storeSingleEntry's
// rule, which fails closed when the count cannot be read).
func keepLeafRefusal(keep []string) error {
	for _, p := range keep {
		fi, err := os.Lstat(p)
		switch {
		case os.IsNotExist(err):
			continue
		case err != nil:
			return Die("posse cannot re-allow %s for write: lstat: %v — a Keep leaf that cannot be asked about is not certified to be the session's audit log (ranger-base-xab99)", p, err)
		case fi.Mode()&os.ModeSymlink != 0:
			return Die("posse cannot re-allow %s for write: it is a symlink, and the audit log's write allow would reach whatever it points at. Remove it and relaunch, and never exempt it (ranger-base-xab99)", p)
		case !fi.Mode().IsRegular() || !storeSingleEntry(fi):
			return Die("posse cannot re-allow %s for write: it is not a regular file with one name, so the audit log's write allow would reach another file's inode. Remove it and relaunch (ranger-base-xab99)", p)
		}
	}
	return nil
}

// SeatbeltReport renders the profile for a launch in cwd and prints the
// writable set it grants, then ADR 0015 §2's structural claim CHECKED
// against that set rather than restated: the home holds a promoted copy of
// the constitution, and what keeps a promoted copy in force is that no
// session can write it.
//
// It prints rather than asserts because the property replaced a carve-out
// deny-list, and a deny-list's whole failure mode is that nobody can tell
// by looking whether it is still complete. This one is one line under the
// set it is a property of; `posse gates <persona>` is where an operator
// reads it (ADR 0015 verification items 5 and 6).
func (a *App) SeatbeltReport(ag *AgentFile, cwd string, out io.Writer, stateDirs ...string) error {
	// A REPORT, so the profile lands in this process's report dir and never
	// over the live one — BwrapReport's own reason, at the other mechanism
	// (ranger-base-6s5mo).
	w, err := a.wallWriteToRead(ag.Name, prepSkip)
	if err != nil {
		return err
	}
	prof, err := a.renderSeatbeltInto(w, ag, cwd, stateDirs...)
	if err != nil {
		return err
	}
	gatesDir := a.GatesDir(ag.Name)
	writable, carve := a.seatbeltSets(ag, cwd, gatesDir, stateDirs...)
	sshKeys, err := withSSHKeyReadDeny(ag, cwd, &carve)
	if err != nil {
		return err
	}
	withRexNodeReadDeny(&carve)
	isSSHKey := map[string]bool{}
	for _, k := range sshKeys {
		isSSHKey[k] = true
	}
	siblings := SeatbeltSiblings(stateDirs, carve)
	fmt.Fprintf(out, "  %s rendered for cwd %s (writable set below):\n", AbbrevHome(prof), AbbrevHome(cwd))
	fmt.Fprintf(out, "    (a REPORT copy, rendered from this shell's environment. The profile a launch reads is %s and this command did not write it — only a launch does; ranger-base-6s5mo)\n",
		AbbrevHome(filepath.Join(gatesDir, "seatbelt.sb")))
	for _, w := range writable {
		fmt.Fprintf(out, "    w %s\n", AbbrevHome(w))
	}
	// A sibling grant is a grant, and it is not a subpath — so it gets its
	// own marker rather than a "w" line an operator would read as the
	// directory being writable (ranger-base-cypy1, same reason as "+").
	for _, b := range siblings {
		fmt.Fprintf(out, "    ~ %s.* (atomic-write siblings only — the .lock and .tmp.<pid> names beside a granted FILE; %s itself is the w line above)\n",
			AbbrevHome(b), AbbrevHome(b))
	}
	// Create-only grants are grants, so an operator reads them here too —
	// under their own marker, because "w" would say the directory is
	// writable and it is not (ranger-base-uuze).
	for _, d := range sessionRefDirsFor(ag, cwd) {
		fmt.Fprintf(out, "    + %s (create only — the directory git makes for the session's ref; nothing inside it is writable)\n", AbbrevHome(d))
	}
	// The carve-out under the set it takes back from, for the same reader:
	// a deny that only a profile knows about is a deny nobody checks.
	//
	// A path the PID's own rule put there is named by that rule. The two
	// lists render into one block on purpose (ADR 0014 §3), but they answer
	// different questions for an operator: posse's entries are a wall the
	// PID cannot spell, and this one is the PID's own line, printed back at
	// the tier that realizes it. Reading `Edit(docs/adr/**)` off `posse
	// gates` beside the directory it resolved to is how a relative glob
	// that joined the wrong session dir gets caught before a launch.
	// Every rule that resolved to the path, not the last one: ADR 0014 §1's
	// union is normally written as all three tool names over one directory,
	// and printing one of them would tell an operator that deleting it
	// re-opens the tree.
	byRule := map[string][]string{}
	for _, d := range pidDeniedSubtrees(ag, cwd) {
		byRule[d.Path] = append(byRule[d.Path], d.Rule)
	}
	for _, p := range carve.Deny {
		if r := byRule[p]; len(r) > 0 {
			fmt.Fprintf(out, "    x %s (trailing deny — the PID's %s; ADR 0014 §3)\n", AbbrevHome(p), strings.Join(r, ", "))
			continue
		}
		fmt.Fprintf(out, "    x %s (trailing deny — beats every grant above; ranger-base-h15)\n", AbbrevHome(p))
	}
	for _, n := range carve.Narrow {
		if n.Allow {
			fmt.Fprintf(out, "    w %s (re-allowed inside the projects/ deny: this seat's own key dir; ranger-base-r2uxm)\n", AbbrevHome(n.Path))
			continue
		}
		fmt.Fprintf(out, "    x %s (projects/ deny, in order with the line before; ranger-base-r2uxm)\n", AbbrevHome(n.Path))
	}
	for _, p := range carve.DenyAll {
		fmt.Fprintf(out, "    x %s (read and write deny: claude's shared session state; ranger-base-yaha3, ranger-base-wj93u, ranger-base-mbcbv)\n", AbbrevHome(p))
	}
	for _, p := range carve.Seal {
		fmt.Fprintf(out, "    x %s (rename seal only — writes inside it are unaffected)\n", AbbrevHome(p))
	}
	for _, p := range carve.Keep {
		fmt.Fprintf(out, "    w %s (re-allowed after the deny: the session's own audit trail)\n", AbbrevHome(p))
	}
	for _, p := range carve.DenyRead {
		if isSSHKey[p] {
			fmt.Fprintf(out, "    r %s (file-read* deny — an ssh key, and this seat is not the pusher; ranger-base-7m3up)\n", AbbrevHome(p))
			continue
		}
		fmt.Fprintf(out, "    r %s (file-read* deny — credential-store literal; ranger-base-hw18, ADR 0019 D2)\n", AbbrevHome(p))
	}
	for _, d := range carve.SSHDir {
		fmt.Fprintf(out, "    r %s/ (file-read* subpath deny — this seat is not the pusher, so it reads nothing here but %s; ranger-base-12ggv)\n", AbbrevHome(d), strings.Join(sshDirAllowlist, " and "))
	}
	for _, d := range carve.DenyReadDir {
		fmt.Fprintf(out, "    r %s/ (file-read* subpath deny — the rex tsnet node's state, a tailnet credential no seat reads; ranger-base-k06gw)\n", AbbrevHome(d))
	}
	// Its own marker, `c`, because it is the one line here about an
	// operation that is neither a read nor a write: a connect(2) to a unix
	// socket is network-outbound in SBPL, and an operator reading `x` or `r`
	// beside one of these paths would be told the wrong thing about what is
	// walled (ranger-base-q9bqu). Printed at all for this block's own stated
	// reason — a deny that only a profile knows about is a deny nobody
	// checks.
	for _, p := range carve.DenyConnect {
		fmt.Fprintf(out, "    c %s (network-outbound deny — no seat connects to a unix socket here, whatever its runtime; grok's leader and daemon sockets)\n", AbbrevHome(p))
	}
	// A grant that reaches the constitution is still named, deny or no
	// deny: the carve-out is a wall, not a licence to grant it. What the
	// deny changes is the verdict — a grant it covers is refused at the
	// kernel, so it is a PID to fix rather than a hole to close tonight.
	a.reportConstitutionGrants(ag, out, writable, siblings, carve.Deny)
	return nil
}

// reportConstitutionGrants is the last block of a wall report: ADR 0015 §2's
// structural claim CHECKED against the grants above it rather than restated.
//
// SHARED BY BOTH MECHANISMS (ADR 0080 D18), and it is the one part of the
// report that had to be. The rest of a report is the mechanism's own
// spelling — a subpath grant and a sibling regex on one, a bind mount and a
// prep step on the other — but this block is a property of the GRANT SET,
// and the set is the same list on both (SeatbeltWritable). Spelled twice it
// would be two deny-lists to keep complete, which is the exact failure the
// block exists to replace: a carve-out nobody can tell by looking is still
// whole.
//
// deny is the carve-out's trailing-deny list, which decides the VERDICT and
// not the finding: a grant the deny covers is refused at the wall, so it is
// a PID to fix rather than a hole to close tonight. siblings is empty at any
// mechanism that cannot name a namespace beside a file.
func (a *App) reportConstitutionGrants(ag *AgentFile, out io.Writer, writable, siblings, deny []string) {
	if bad := a.ConstitutionGrants(writable, siblings...); len(bad) > 0 {
		open := false
		for _, p := range bad {
			if writeGranted(deny, p) {
				fmt.Fprintf(out, "    ✗ GRANT REACHES THE CONSTITUTION: %s — refused by the trailing deny below it (ADR 0015 §2, ranger-base-h15); fix the PID\n", AbbrevHome(p))
				continue
			}
			fmt.Fprintf(out, "    ✗ GRANT REACHES THE CONSTITUTION: %s (ADR 0015 §2)\n", AbbrevHome(p))
			open = true
		}
		// Either way the all-clear below would be a lie — it says the
		// constitution is in no grant, and it is in one.
		if !open {
			fmt.Fprintf(out, "    every grant above that reaches the constitution is taken back by the deny; nothing at %s is writable — ADR 0015 §2/§7\n", AbbrevHome(a.Home))
		}
		return
	}
	// Same list as the bad-grant branch above reports members of, and read
	// from the same place: the all-clear an operator sees on a clean home
	// used to spell four of the five promoted paths by hand, so it went
	// stale the day `runtimes` joined the set (ranger-base-b22vq).
	fmt.Fprintf(out, "    constitution at %s (%s, %s/, %s): in no grant above — ADR 0015 §2/§7\n",
		AbbrevHome(a.Home), PromotedProse(""), ConstitutionEnvsDir, PromoteManifestFile)
	fmt.Fprintf(out, "    memory %s is granted and no other persona's is — ADR 0015 §5\n", AbbrevHome(ag.MemoryDir))
}

// SeatbeltPrefix is typed between the PATH assignment and the runtime
// command: the pane shell expands "$(cat {file})" first, then execs
// sandbox-exec, which execs the runtime inside the profile.
func SeatbeltPrefix(profile string) string {
	return "sandbox-exec -f " + shellQuote(profile) + " "
}

// resolveExisting resolves symlinks on the longest existing prefix of p
// and re-joins the rest: sandbox-exec matches real paths (/private/tmp,
// /private/var), and a path that does not exist yet (a fresh .git,
// .beads) must still land inside the allowed subtree.
func resolveExisting(p string) string {
	rest := []string{}
	cur := p
	for {
		if real, err := filepath.EvalSymlinks(cur); err == nil {
			for i := len(rest) - 1; i >= 0; i-- {
				real = filepath.Join(real, rest[i])
			}
			return real
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return p
		}
		rest = append(rest, filepath.Base(cur))
		cur = parent
	}
}
