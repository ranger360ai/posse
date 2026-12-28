package posse

// The herdr backend: posse session semantics over herdr workspaces.
//
//   posse session        →  herdr workspace (label = session name)
//   session dir        →  workspace cwd
//   env sets           →  per-workspace env injection (workspace create --env)
//   command / persona  →  typed into the root pane's shell (pane run)
//   active / status    →  herdr's live agent state: working | blocked | idle
//
// Everything posse knows about a session (emoji, env-set names, persona,
// and which workspace/pane herdr gave it) lives in a flat-YAML meta file
// under state/herdr/ — never in the multiplexer, so herdr stays swappable.
// Workspaces created outside posse still show up in listings (no meta file,
// fallback emoji); meta files whose workspace died are pruned on read.

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type HerdrBackend struct {
	App *App
	H   Herdr
	// Warn is where the backend's OWN diagnostic lines go — the ones no
	// single launch owns, and so the ones NewSessionOpts.Warn cannot carry:
	// listSessions' five "kept, not listed" abstentions, the fold-refusals
	// spool refusal at its three sites (killAndLand, RelaunchAgent,
	// closeRecorded) and noteUnlandedOnKill's unlanded-work line. nil = the
	// process's stderr, which is the operator's terminal for `posse list`,
	// `posse new` and `posse kill` and the right place for exactly as long
	// as somebody is standing there.
	//
	// `posse dispatch` is the case where nobody is, and until
	// ranger-base-ws20a this field was assigned NOWHERE in non-test code, so
	// that case was stderr too — /dev/null in a watch loop, whose record is a
	// file the loop opens and tees Out and Err into (watchlog.go). The
	// dispatch command now hands its own writer down:
	// Dispatcher.RouteBackendWarnings(), whose doc carries the measurement.
	//
	// `posse cockpit` is the other case, and it is not a writer handed down
	// by a dispatcher: with the alt screen up, the process's stderr IS the
	// frame the cockpit is drawing, so a line printed there corrupts the one
	// surface the operator is reading and is gone with the next redraw. It
	// sets this field to a sink that collects the lines for a row and a key
	// instead (cmd/posse/cockpitnotices.go, ranger-base-2vhqo).
	Warn io.Writer
	// ClaudeConfig is the claude config the launch seeds directory trust
	// into (trust.go, rangerhq-w4uf) — the ONE file a launch writes that
	// lies outside RHQ_HOME and the session dir, which is why it is a field
	// and not a resolution done down in the seed. NewHerdrBackend fills it
	// with the operator's real one; a backend built without it (every test
	// backend) seeds nothing, so a test can never leave a temp dir behind in
	// the operator's ~/.claude.json. The empty case is a no-op, deliberately
	// not a fallback: a launch that silently writes a file nobody named is
	// worse than one that hits a dialog somebody can see.
	ClaudeConfig string
	// Bd is the beads runner the reap guard reads the store of record with
	// (ADR 0013 §4). Zero value = the ambient binary, resolved on use.
	Bd Bd
	// ClaudeHistory is claude's submitted-prompt log — the store of record
	// for whether a composer is holding a prompt or echoing one already
	// sent (sentline.go, ranger-base-2hvtv). Same discipline as
	// ClaudeConfig above and for the same reason: NewHerdrBackend fills it
	// with the operator's real one, a backend built without it reads NO
	// store, and the empty case is a no-op rather than a fallback — a test
	// must never read the operator's own prompt history, and a reading
	// nobody named is worse than the reading this bead started from.
	ClaudeHistory string
	// ClaudeSeatHome is the home claudeHistoryPath hangs that log off, and
	// the one the bwrap render's private sessions/ bind is spelled against:
	// the rex join reads a caged seat's private session row under
	// claudePrivateStateDir(ClaudeSeatHome, …) before the shared one
	// (runtimesession.go, ranger-base-lx5jk). Same discipline as
	// ClaudeHistory: NewHerdrBackend fills it, every test backend leaves it
	// empty, and empty reads no private row at all.
	ClaudeSeatHome string
	// PaneModes makes Sessions() read each session's pane for the permission
	// mode it is actually in (permissionmode.go). Off by default because it
	// costs one herdr call per readable session and Sessions() is also the
	// cockpit's per-tick refresh; the surfaces that RENDER the mode — `posse
	// list` and `posse gates <persona>` — turn it on. Off, the field stays
	// PaneModeUnread, which every renderer shows as an unknown rather than as
	// a blank.
	PaneModes bool
	// Slot is the multiplexer slot's occupant (ADR 0075 §2, ADR 0076 §1) —
	// the ten verbs this backend drives a seat with, in place of the H
	// client it used to reach for directly.
	//
	// NIL IS HERDR OVER H, not an error. The occupant is chosen per
	// instance (`multiplexer: rex`, ADR 0076 §6) and the default is herdr,
	// so a backend built before this field existed — NewHerdrBackend's own,
	// and every test backend that sets only H — runs on herdr exactly as it
	// did. Read it through Mux(), never directly.
	Slot Mux
	// renderSelf is who this backend says rendered a seat's environment
	// (ranger-base-nmcu9). NIL is this process, read through selfImage, and
	// that is the only value production ever has: the thing being recorded
	// IS the process composing the launch variables, so there is nothing to
	// inject.
	//
	// It is a field rather than a package var because the staleness it
	// reports — the rendering image no longer being the file at its own
	// path — cannot be produced by a test any other way (a test binary
	// cannot be renamed under itself), and a package var swapped by one
	// test would be swapped under every parallel test in this package.
	renderSelf func() seatRender
}

// selfRender is the renderer this backend stamps into a seat's record.
func (b *HerdrBackend) selfRender() seatRender {
	if b.renderSelf != nil {
		return b.renderSelf()
	}
	return selfSeatRender()
}

// Mux is the occupant of this backend's multiplexer slot: herdr over H
// unless an instance put something else there.
func (b *HerdrBackend) Mux() Mux {
	if b.Slot != nil {
		return b.Slot
	}
	return HerdrMux{H: b.H}
}

// herdrMux is the occupant when it is herdr's, and the door to the verbs
// only herdr has (ADR 0076 §4). false is "not available" and never "no":
// every caller of a §4 verb already has the arm for a reading it could not
// take, because a diagnostic that will not answer has never been evidence
// here (promptready.go, "a prompt refused because a diagnostic call failed
// is worse than the race it guards").
//
// Unexported, and so is every door below it: a §4 verb is reached through
// the door that names it, never by a call site taking the assertion for
// itself and deciding on its own what "not herdr" means.
func (b *HerdrBackend) herdrMux() (HerdrMux, bool) {
	hm, ok := b.Mux().(HerdrMux)
	return hm, ok
}

// rexMux is the occupant when it is Rex's, and the door to the one verb only
// REX has: the first-report wait of ADR 0076 §3. It is §4's type assertion
// pointed the other way, and it reads the same: false is "this occupant does
// not report its own state", which is herdr — whose launch row is its
// detection manifest and is asked elsewhere (ReadDetection), not a silence
// anything here has to interpret.
//
// Unexported for §4's reason: the door names the verb, and no call site
// takes the assertion for itself and decides on its own what "not herdr"
// means.
func (b *HerdrBackend) rexMux() (RexMux, bool) {
	rm, ok := b.Mux().(RexMux)
	return rm, ok
}

// explain is §4's detection read taken through the occupant: herdr's full
// working when herdr is in the slot, and the "not available" error every
// caller of it already concedes on otherwise.
//
// One door, like AgentExplain itself, so that no call site learns which
// multiplexer it is talking to in order to ask.
func (b *HerdrBackend) explain(s Seat) (AgentDetection, error) {
	hm, ok := b.herdrMux()
	if !ok {
		return AgentDetection{}, muxNotHerdr("agent explain")
	}
	return hm.Explain(s)
}

// paneAgentSession is §4's runtime-session read: the id the RUNTIME itself
// gives the conversation in the pane, which is the join that tells a
// composer holding a prompt from one echoing a prompt already submitted
// (ranger-base-2hvtv). Its caller asks the store first and treats every
// failure here as "not an echo", so a slot that cannot answer costs the
// reading and nothing else.
//
// IT IS THE ONE §4 DOOR WITH A SECOND ROUTE BEHIND IT (ADR 0076, Amendment
// 6, ranger-base-qzujz), and the door is where that belongs rather than at
// the call site. The FACT — which conversation is in this seat — is not
// herdr's; only the verb that reads it is. On Rex the same fact is in
// claude's own per-session store, joined on the pid that holds the block
// (runtimesession.go), so the reading this feeds stops being herdr-only
// without its caller learning which multiplexer answered. An occupant with
// neither route still answers §4's "not available", unchanged.
func (b *HerdrBackend) paneAgentSession(target Seat) (string, error) {
	if hm, ok := b.herdrMux(); ok {
		return hm.PaneAgentSession(target)
	}
	if rm, ok := b.rexMux(); ok {
		return b.rexAgentSession(rm, target)
	}
	return "", muxNotHerdr("pane get agent_session")
}

// paneReadDetection is §4's CAPTURE: the screen in the shape a detection
// fixture is, which is the shape `agent explain --file` reads back (ADR 0066
// D3). A record whose capture could not be taken holds no region for it,
// which is what its caller already does for the three silences it knows.
func (b *HerdrBackend) paneReadDetection(target Seat) (string, error) {
	hm, ok := b.herdrMux()
	if !ok {
		return "", muxNotHerdr("pane read --source detection")
	}
	return hm.PaneReadDetection(target)
}

// manifests is §4's detection preflight through the occupant: herdr's own
// three answers, or UNKNOWN for all of them when the slot holds something
// else (muxNoManifest). Never a "no" either way.
func (b *HerdrBackend) manifests() ManifestReader {
	if hm, ok := b.herdrMux(); ok {
		return hm
	}
	return muxNoManifest{}
}

// workspaceGet is the other §4 read with a door of its own: herdr's per-id
// query, which both halves of the meta rule ask (idEvidence) because telling
// "ours" from "a stranger wearing our id" needs herdr's label and server
// GENERATION and nothing a seat's state can give. Rex has no such question — its ids are
// UUIDs and are never reissued, so a seat is dead when it is absent from a
// fresh listing (ADR 0076 §5, seatEvidence), and idEvidence branches to
// that before it reaches this door.
//
// There was a `workspaces()` door beside it — herdr's RAW listing, for the
// two readers in relaunch.go whose question was the label — and there is
// not any more: both read the slot's one listing now, which carries the
// session id and the label on every occupant, so a relaunch aims or refuses
// on a Rex instance exactly as it does on herdr (ranger-base-nc91t,
// holdsRecorded). Nothing in ADR 0076 §4's own list moved: `workspace list`
// was never on it.
//
// The error this returns when the slot is not herdr's lands on the arm every
// caller already has for a server that did not answer — "silence is never
// death" (ADR 0011 §2) — so a slot posse cannot ask keeps metas and refuses
// writes, which is the safe direction on both sides.
func (b *HerdrBackend) workspaceGet(id string) (HerdrWorkspace, bool, error) {
	hm, ok := b.herdrMux()
	if !ok {
		return HerdrWorkspace{}, false, muxNotHerdr("workspace get")
	}
	return hm.WorkspaceGet(id)
}

func (b *HerdrBackend) warn(format string, args ...any) {
	fmt.Fprintf(b.warnWriter(), format, args...)
}

// warnWriter is the same stream warn writes to, for the callees that take
// an io.Writer to report a config typo on (App.ModelProbeTTL).
func (b *HerdrBackend) warnWriter() io.Writer {
	if b.Warn == nil {
		return os.Stderr
	}
	return b.Warn
}

// warnWriterFor is warnWriter with ONE launch's own writer (NewSessionOpts
// Warn) over the backend's. It is resolved per launch and never stored on
// b, because the backend is shared: a dispatch pass's gathers run beside
// the launch on goroutines of their own (ADR 0028 §1), and a field set for
// the duration of a launch would route their warnings too, at whatever
// moment they happened to write.
func (b *HerdrBackend) warnWriterFor(w io.Writer) io.Writer {
	if w != nil {
		return w
	}
	return b.warnWriter()
}

type NewSessionOpts struct {
	Name    string
	Dir     string   // "" → config default_dir → $HOME
	Cmd     string   // typed into the root pane's shell, not wrapped; refused beside Agent (CheckCmdAgent)
	Emoji   string   // "" → emoji map
	Envs    []string // "" list → config default_env if that file exists
	Agent   string   // persona name; its RENDERED line replaces Cmd, which is why the pair is refused at the flag boundary
	Runtime string   // launch profile override (CLI --runtime / recipe runtime:) — over the PID's own
	Tier    string   // model tier override (CLI --tier / dispatch) — over the PID's tier: (ADR 0003)
	// Model is an EXACT model id typed on `posse new --model` (ADR 0053).
	// It is the operator's canary: the id replaces only what {model}
	// renders, and everything else — PID, gates, skills, cage, env sets,
	// reasoning effort — is the ordinary persona launch. Accepted only with
	// Agent, an explicitly typed Runtime and an explicitly typed Tier
	// (CheckExactModel), and it makes the launch print the exact-model line
	// where an ordinary launch prints the tier availability verdict, because
	// asking the PROVIDER about THIS id is the point of the session (D3).
	// What the provider's silence is worth is the RUNTIME's declaration, not
	// this field's: a CLI measured to run its own default for an id it does
	// not know (unknown_model: swap) makes a clean launch no evidence at
	// all, and the line printed says which case it is in (ranger-base-jzm04).
	//
	// "" for every other launch, and dispatch never sets it: a pass-wide
	// model experiment is a different risk boundary (D5).
	Model string
	// AllowDegraded launches even when the parity check finds gates no wall
	// layer realizes on this runtime × cage; the session is marked degraded.
	// Never set by dispatch on its own (ADR 0002 §4).
	AllowDegraded bool
	Cage          string // cage tier override (CLI --cage / dispatch) — over the PID's cage:
	// Crew marks the session as one the operator made to talk to, so
	// dispatch leaves it alone (ADR 0008). `posse new` and recipes set it;
	// dispatch's own CreateSession never does.
	Crew bool
	// ByHand says the OPERATOR asked for this one launch, at the keyboard,
	// naming what to launch: `posse new`, `posse up`, `posse recipe`, and
	// the cockpit's `d`. It is the launch's provenance, not the session's —
	// Crew is who the session BELONGS to afterwards, and the two differ in
	// both directions: `d` dispatches fleet work (Crew false) that a human
	// nonetheless typed, and a relaunch reads Crew back off a meta nobody
	// is standing at.
	//
	// The load guard in planLaunch is its only reader (ranger-base-jfe5z):
	// the guard exists so an UNATTENDED loop cannot pile work onto a box
	// that can no longer fork, and an operator typing one command has
	// already made that judgement himself. A pass, its refills and the
	// pulse leave this false and are refused exactly as before.
	ByHand bool
	// Worktree asks for the session's own git worktree, index and HEAD
	// instead of the shared checkout at Dir (rangerhq-09o2, worktree.go).
	// Dispatch sets it for every fleet launch; `posse new` and recipes do
	// not, because a crew session is the operator's own conversation in the
	// operator's own checkout (ADR 0008). A dir that is not a git repo, or a
	// repo on a detached HEAD, warns and launches in the shared checkout.
	Worktree bool
	// PromptFile is the ADR 0013 §2 argv delivery: the assembled work
	// prompt, already written to this path, appended to the rendered launch
	// line as `"$(cat <file>)"` so the CLI takes it as its first user turn.
	// Set by dispatch, and only for a runtime that declares `prompt: argv`;
	// "" is every interactive launch and every typed dispatch.
	PromptFile string
	// Bead is the id this session was dispatched to work (ADR 0013 §4). It
	// is a POINTER, never a status: the bead's own store answers whether it
	// is finished, so nothing here can disagree with it (ADR 0011). Set by
	// dispatch; "" for every interactive launch, and what the reap guard
	// reads to know there is a bead to ask about at all.
	Bead string
	// Recreate says this launch REPLACES a session that is alive right now:
	// `posse relaunch`, and nothing else (RecreateOpts is its only writer).
	// It is not the launch's provenance — ByHand already carries that, and a
	// relaunch is read off a meta nobody is standing at — it is the launch's
	// PRICE: the session being planned is bought with one the operator still
	// has.
	//
	// Its one reader is planLaunch's ADR 0013 §1 detection arm
	// (ranger-base-enmu2), where that price is what decides. A launch with a
	// bead refuses on an undetectable runtime and an interactive one warns and
	// proceeds, because a pane the operator asked for is how the manifest that
	// ends the refusal gets written (ADR 0060 D2). A recreate is neither: it
	// pays for an unreadable session by destroying the live one, and the
	// scrollback it would close is the fixture. So it refuses, above the kill,
	// and the operator still has both the session and `posse new`.
	Recreate bool
	// Warn is where THIS launch's own diagnostic lines go, over
	// HerdrBackend.Warn (ranger-base-lcode). Nil is every interactive
	// launch: `posse new`, a recipe and a relaunch leave it unset and the
	// backend's writer answers — os.Stderr, the terminal the operator typed
	// at, which is the right place for exactly as long as somebody is
	// standing there.
	//
	// Dispatch is the case where nobody is. A launch in a watch loop has
	// fd 1 and fd 2 on /dev/null (the loop's record is a file the loop
	// opens itself, watchlog.go), so a launch line written to the process's
	// stderr is a line nobody will ever read — MEASURED 2026-10-03 on the
	// running loop, pid 52273, which is how the pre-heal drift finding
	// below came to fire zero times in dispatch-watch.log while the wall it
	// reports on was silently re-stamped three times in one pass
	// (docs/notes.d/ranger-base-knux2.md). So the launcher hands its own
	// writer down: Dispatcher.launchWarns(), which is the same stream the
	// "creating session" line this one annotates goes to, serialized by the
	// same mutex.
	Warn io.Writer
}

func NewHerdrBackend(a *App) *HerdrBackend {
	b := &HerdrBackend{App: a, H: NewHerdr(), ClaudeConfig: ClaudeConfigFile(),
		ClaudeHistory: claudeHistoryPath(), ClaudeSeatHome: claudeSeatHome(), Bd: NewBd()}
	// WHICH OCCUPANT HOLDS THIS INSTANCE'S SEATS (ADR 0076 §6). The Slot is
	// filled for a NON-herdr occupant only, and that asymmetry is the
	// mechanical form of "the default stays herdr and herdr's code paths do
	// not change": a herdr home leaves the field nil and Mux() builds
	// HerdrMux over this backend's own H, which is byte-identical to what
	// every backend did before the key existed — including a test backend
	// that sets H and nothing else.
	//
	// A malformed value reads as herdr here (MultiplexerName) and is refused
	// at the launch instead (planLaunch), which is App.Instance's rule: a
	// listing must keep working, and the launch is the one place where a
	// guess costs something.
	if b.App.MultiplexerName() == MuxRex {
		b.Slot = NewRexMux(a)
	}
	return b
}

// ─── meta files ──────────────────────────────────────────────────────────────

type HerdrMeta struct {
	Name string
	// Workspace and Pane are the two halves of this session's Seat, in the
	// occupant's own ids (ADR 0076 §5, Seat below): herdr's workspace and
	// its root pane, Rex's session UUID and its block. posse reads neither
	// — it hands them back to the Mux that issued them — and the two YAML
	// keys keep herdr's spelling because every record on disk carries them
	// and a record has one reader, this one.
	Workspace string
	Pane      string // root pane/block at creation — where the command was typed
	// Mux is the occupant that holds the seat, and "" is MuxHerdr (ADR 0076
	// §5, HerdrMeta.MuxName). An absent key is the default because every
	// record written before this field existed is herdr's, so they read
	// unchanged and are rewritten byte-identical — writeMeta emits the key
	// for a non-herdr occupant only.
	//
	// It is the FIRST thing a reader of one of these records asks, because
	// the two fields above are opaque ids and the two below are facts about
	// a server that only this occupant can be asked about.
	Mux         string
	Emoji       string
	Envs        string // env-set names ("a+b") — names only, never values
	Agent       string
	Runtime     string    // launch profile the persona command was rendered for (ADR 0002)
	Tier        string    // model tier it was rendered at (ADR 0003)
	Model       string    // the EXACT model id this canary session was launched on ("" = the tier's own, ADR 0053 D4)
	Dir         string    // working directory the session was created in (seatbelt re-render on relaunch)
	Repo        string    // the main checkout Dir is a session worktree of ("" = Dir IS the checkout)
	Branch      string    // the session branch the launcher merges back (rangerhq-09o2; "" = no worktree)
	Cmd         string    // raw --cmd, sessions without a persona only (persona lines are re-rendered, never replayed)
	Cage        string    // cage tier the session got (ADR 0002 §4)
	Sockets     string    // container: host sockets the PID declared and the cage mounted ("" = none)
	Degraded    string    // "; "-joined gates the wall does not realize here ("" = full parity)
	TurnFailure string    // provider refused the dispatch turn before model work began ("" = none observed)
	Bead        string    // the bead dispatch launched this session to work (ADR 0013 §4; "" = not a dispatched bead session)
	Crew        bool      // the operator's own session — dispatch treats it as if it did not exist (ADR 0008)
	Socket      string    // the Mux server this session was created against (MuxServer.Addr; herdr's is SocketID)
	Gen         string    // the Mux server *generation* that issued Workspace (MuxServer.Gen); "" = unknown, and empty on an occupant whose ids are never reused
	Launched    time.Time // when the persona/recipe command was last typed into Pane
	// EnvAt is when this session's ENVIRONMENT was rendered and handed to
	// the multiplexer — the instant planLaunch's `vars` reached Mux.Create,
	// which is the only instant a session's env is ever set
	// (ranger-base-7l0td).
	//
	// WHY IT IS NOT Launched. Launched is when a command was last TYPED into
	// the pane, and both of the other things that type one leave the env
	// alone: RelaunchAgent re-types the persona's line into the surviving
	// workspace and bumps Launched, and a session created with no command at
	// all gets no Launched stamp while its env is already set. So Launched
	// answers "how old is the agent in there" and this answers "how old is
	// the environment it is running in", and the two are different questions
	// that a resumed session makes come apart.
	//
	// WRITTEN ONCE, at the create, and bumped by nothing. A write that moved
	// it would be a record claiming a session got an env it never got, which
	// is the whole defect this field exists to make visible: a dispatch pass
	// that resumes into a live session delivers a PROMPT and no env, so a
	// seat keeps the render of whatever posse created it — and on
	// 2026-12-26 that let a seat created at 16:02:01Z commit, at 22:05:08Z,
	// under the git identity its create predated by two hours. Blanked where
	// the workspace itself is blanked (keepRecipe, relaunch.go): a recipe
	// has no session and therefore no env.
	//
	// ZERO is "not recorded", not "epoch": every session already up when
	// this landed has no `env_at` line, and a reader that rendered a zero
	// time as a date would be the lie again. parseLaunched returns the zero
	// time for a missing key and every reader says "unrecorded" for it.
	EnvAt time.Time
	// EnvBy, EnvImage and EnvExe are WHICH posse rendered that environment
	// (ranger-base-nmcu9): its build stamp, the (dev, inode) of the image it
	// ran, and the path it was executed from. The same triple
	// `dispatch-watch.pid` records for the watch loop, recorded per seat,
	// and written at the same instant EnvAt is.
	//
	// WHY THE SEAT CARRIES IT. `posse upgrade` renames the binary and a
	// running loop stays on its old inode, so every seat that loop creates
	// afterwards is rendered by a posse that is no longer installed. G18
	// says that about the LOOP and clears the moment the loop restarts —
	// while the seats it rendered are still up. MEASURED 2026-12-27 over
	// this instance's whole dispatch log: 15 seats created inside the seven
	// episodes G18 raised, and after each restart nothing could still name
	// them. EnvAt answered when; these answer by what, which is the question
	// "did this seat get the render that landed at 14:27?" actually is.
	//
	// EnvImage is what DECIDES — a rebuild of the same commit carries the
	// same version string and a different inode, which is exactly the
	// install this exists for — and EnvBy is what a reader reads. EnvExe is
	// what EnvImage is compared against: the identity means nothing without
	// the path it was supposed to still be at, and a seat created by a posse
	// run from somewhere other than the installed path must be compared with
	// THAT path.
	//
	// WRITTEN ONCE, with EnvAt, and bumped by nothing; blanked with it where
	// the workspace is (keepRecipe, relaunch.go). EMPTY is "not recorded" —
	// every session already up when this landed, and any process that cannot
	// name its own image — and every reader abstains on it rather than
	// reporting a renderer that is gone (seatrender.go).
	EnvBy    string
	EnvImage string
	EnvExe   string
	// Prompted is when a work prompt was last SENT to this session — the run
	// record's half of PromptGrace (ADR 0011 §3). It was per-process memory
	// (`Dispatcher.lastPrompt`) until this landed, so the cockpit's `d` and a
	// running pass could not see each other's prompts and both prompted one
	// bead. Written by every launcher under the launch lock (ADR 0011 §1), so
	// the read-modify-write below cannot interleave with another launcher's.
	//
	// Distinct from Launched, which is when the CLI's own command line was
	// typed: a resumed session is prompted again without being launched
	// again, and it is the prompt herdr's status lags behind.
	Prompted time.Time

	// How L3 was realized in this session's repo, and whose hooks run after
	// ours (ADR 0052 D3). "redirect" = the per-session hooks dir posse
	// rendered and the launch env aims git at, because the repo's dispatch
	// path is employer-managed and posse writes nothing there; "" = the
	// ordinary install into the repo's own .git/hooks. Recorded because the
	// dir is per-session state that is removed with the session: after the
	// kill nothing on the box can answer "was this session's wall the
	// redirect, and what did it chain into" except the record.
	HooksMode    string
	ManagedHooks string

	// Unreadable is the one field that is not IN the record: it is readMeta's
	// verdict on the bytes, true when the file was there and carried no
	// record at all. Never written, and false on a record built by hand — the
	// default has to be "this is a record", because a literal is one.
	//
	// It exists because "no workspace recorded" and "read nothing at all"
	// were one value, and only one of them means the session is gone
	// (ranger-base-82e40). A reader that cannot tell them apart answers a
	// live session's unreadable meta with `recipe` — which is deliberately
	// not withheld — and the seat reads free.
	Unreadable bool
}

// MuxName is the multiplexer that holds this session's seat, with the absent
// key read as herdr (ADR 0076 §5).
//
// EVERY READER ASKS THIS AND NEVER THE FIELD. The record's two spellings of
// herdr — "" for the hundreds of records written before the key existed, and
// the name itself for anything that ever writes it — are one answer here, so
// no caller has to know that an empty string is a multiplexer. The symmetry
// is writeMeta's, which emits no key for either (see there).
func (m *HerdrMeta) MuxName() string {
	if m == nil || m.Mux == "" {
		return MuxHerdr
	}
	return m.Mux
}

// Seat is the multiplexer handle this record names: the pairing of its two
// opaque ids (ADR 0076 §2), spelled once here rather than at every verb's
// call site.
//
// A record naming no seat hands back the zero Seat, which every verb refuses
// on its own ground — the record's own readers ask `Workspace == ""` first,
// because "names no seat" is a recipe a relaunch left behind and not a
// session to address (rangerhq-v52t, listSessions' `recipes`).
func (m *HerdrMeta) Seat() Seat {
	if m == nil {
		return Seat{}
	}
	return Seat{Session: m.Workspace, Pane: m.Pane}
}

// SocketID names the herdr server a session belongs to: the resolved path of
// its api socket. It is recorded in the meta so a pass talking to a
// *different* herdr — a named session, a scratch server, a socket exported
// for one command — can tell "this workspace died" apart from "I am asking
// the wrong server" (rangerhq-snd).
//
// It RESOLVES rather than reads, and that is rangerhq-y4z. This was
// os.Getenv("HERDR_SOCKET_PATH"), with "" documented as "herdr's default
// socket" — but herdr injects the concrete path into every pane it opens, so
// a session created inside one recorded /Users/x/.config/herdr/herdr.sock
// while `posse` from a plain terminal read "". Those name the same server and
// the guard compared them as two, which cost the default-socket board both
// halves of the meta rule at once: a genuinely dead workspace was never
// pruned (its meta immortal, a refusal printed on every listing), and
// backfillServer could never stamp one, because it will not stamp a socket
// this pass cannot name. Resolving the empty value to the path herdr would
// have used makes the two comparable, and the sockets a meta records
// comparable with each other.
//
// The two layouts herdr resolves to are ones this shop has measured rather
// than guessed: ~/.config/herdr/herdr.sock for the default server, and
// ~/.config/herdr/sessions/<name>/herdr.sock for a named session
// (rangerhq-6bg7's scratch server ran on one). A HERDR_SESSION with no socket
// path is therefore resolved, not defaulted — pointing at the default
// server's socket there would name a server posse is not talking to.
//
// "" now means only that the socket cannot be named at all (no $HOME), and
// the asymmetry is deliberate: an unnameable socket costs the comparison —
// nothing is proven ours, so nothing is deleted and no name is opened —
// while a wrongly named one would forge it. A meta recording "" is the same
// unknown one field older: written before `socket:` existed (cannotAnswerFor).
func SocketID() string {
	if p := os.Getenv("HERDR_SOCKET_PATH"); p != "" {
		// Clean and expand, because the comparison is on the string: the
		// same socket spelled ~/... in one pass and /Users/... in the next
		// is one server, and reading it as two is this bead's whole defect.
		return filepath.Clean(ExpandTilde(p))
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	if s := os.Getenv("HERDR_SESSION"); s != "" {
		return filepath.Join(home, ".config", "herdr", "sessions", s, "herdr.sock")
	}
	return filepath.Join(home, ".config", "herdr", "herdr.sock")
}

// EnvWorkspace is the workspace id herdr injects into the env of every pane
// it opens (measured 2026-09-04 in a dispatched pane: HERDR_WORKSPACE_ID sits
// beside HERDR_PANE_ID, HERDR_TAB_ID and HERDR_SOCKET_PATH, and its value is
// the same string that session meta records as `workspace:`).
//
// It is the one env name that tells posse WHICH SESSION it was run from, and
// that is why the self case is not read off EnvPersona. That says only which
// persona, and one persona can be sitting in more than one session at a time
// — a conversation the operator marked crew and a dispatched seat per repo —
// so a name check would refuse a relaunch typed in a sibling of the target.
const EnvWorkspace = "HERDR_WORKSPACE_ID"

// CallerRunsInside answers whether THIS posse process is running inside the
// session `m` describes: the caller's pane belongs to that session's
// workspace, on that session's herdr server.
//
// It exists because a session cannot land ITSELF (ranger-base-521). The
// landing turn waits for the target's agent to go idle, and when the caller
// is the target that never happens — it is working precisely because it is
// running the command that waits. The old answer was a full timeout and then
// generic advice; this is the question that answer was missing.
//
// BOTH halves are required and neither is enough alone. A workspace id is
// unique per server and nothing else, so an id from another herdr server
// (a named session, a scratch server) names a different workspace with the
// same string. And the socket alone says only that two processes talk to one
// server, which every session on the box does.
//
// An unnameable or unrecorded server is NOT self, deliberately — SocketID's
// own asymmetry, applied one layer up: nothing is proven ours, so nothing is
// refused. The cost is that a meta written before `socket:` existed keeps
// the OLD BEHAVIOUR ON BOTH ARMS of the refusal this answers
// (relaunch.go:125), and the two halves are not priced alike
// (ranger-base-eaq7n, from ranger-base-f34bo; the paragraph said "the old
// timeout" until afad67d had already made that the smaller half):
//
//   - the landing arm keeps the old timeout — the wait runs to its bound and
//     then offers a longer one, which is words, not loss;
//   - `--no-land` keeps a way through to closeRecorded, and that is a LOSS:
//     the caller dies inside the close call, the session is destroyed, its
//     name is freed and nothing is left running to recreate it
//     (scripts/verify-self-close.sh measured exactly that).
//
// The trade stands anyway: the alternative is refusing a relaunch on a
// comparison this pass could not make, and a refusal nobody can argue with
// had better be one this pass can prove. The population is also empty — every
// live meta under ~/.config/posse/state/herdr carries `socket:` (measured
// 2026-09-05, 7 of 7) — so this is what the branch would cost, not what it
// has cost. What makes it a trade rather than a hole is that a meta only
// lands here by being older than `socket:`; anything written since names its
// server and is answered on the comparison.
//
// No generation fence (ServerGen), and that is the narrow window this
// accepts: herdr's allocator is max(live id)+1 recomputed at every server
// process start, so a DEAD id can be reissued to a stranger
// (scripts/verify-id-recycle.sh). The caller's own id cannot be — it is live
// by construction, this process is sitting in it — so the only way to a
// wrong yes is a target whose workspace is already dead and whose id this
// caller now wears. A fence would cost more than it buys: a live handoff
// moves the generation without closing a single workspace, so requiring
// m.Gen == ServerGen() would stop detecting the self case after every herdr
// update, which is exactly when a long session is being refreshed.
func CallerRunsInside(m *HerdrMeta) bool {
	if m == nil || m.Workspace == "" || m.Socket == "" {
		return false
	}
	// Both halves below are herdr's own: the env name herdr injects into
	// every pane it opens, and a herdr api socket path. A seat on another
	// occupant answers neither — Rex's blocks take no env at all (ADR 0076
	// §2), so nothing can tell posse it is sitting in one — and a comparison
	// that cannot be true must not be spelled as one that happens not to be.
	// Not self, which is this function's own asymmetry: nothing is proven
	// ours, so nothing is claimed.
	if m.MuxName() != MuxHerdr {
		return false
	}
	if os.Getenv(EnvWorkspace) != m.Workspace {
		return false
	}
	return SocketID() == m.Socket
}

// ServerGen names the herdr server *generation* posse is talking to: the
// device, inode and bind time of its api socket file. herdr recreates that
// file on both a restart and a live handoff, and those are exactly the
// moments its workspace-id allocator is recomputed as max(live id)+1
// (measured, rangerhq-6bg7). So a workspace id is only comparable inside one
// generation, and this is the fence that says which one issued it. Purely
// local: one stat(2), no herdr call, on a path posse already records.
//
// THE TIME IS LOAD-BEARING, and its absence shipped as a defect in the linux
// builds (ranger-base-fjj). This fence read dev:ino alone, above a comment
// asserting that a recreated file gets a new inode. That is an APFS fact,
// not a portable one: Linux hands the just-freed inode straight back.
// Measured in a golang:1.26 container, unlink and recreate at the same path:
//
//	overlayfs (and the ext4 under it)	66:587500 -> 66:587500	recycled
//	tmpfs				95:3     -> 95:4		not recycled
//	APFS				...072   -> ...073	not recycled
//
// so on Linux a restart did not move the fence, and a fence that does not
// move fails OPEN — it reads a stranger's workspace as ours and clears the
// meta, which is the incident it was built to prevent (rangerhq-yt1p).
// Intermittently, too: inode reuse is opportunistic, so the guard worked
// until it did not.
//
// A socket file's mtime is the moment it was bound and never moves again —
// nothing writes to a socket, and herdr's own socket on a server up since
// the 10th still reads the 10th. So two generations now name the same token
// only if the inode was recycled AND both sockets were bound inside one
// filesystem timestamp tick (the kernel stamps these from a coarse clock —
// 1ms on a CONFIG_HZ=1000 runner). A false grant additionally requires a
// meta stamped with the earlier generation, so that tick would have to
// contain a whole posse pass: a herdr round trip and a meta write. It does
// not fit.
//
// mtime and not btime, deliberately. For a file nothing ever writes to they
// are the same instant, so btime discriminates no better — and it is the one
// of the two that is not always there (statx leaves STATX_BTIME unset on
// NFS, and the container above reports it on overlayfs only because ext4
// backs it). Falling back to "unknown" on those filesystems would retire the
// rename arm of notOurWorkspace for no gain in soundness.
//
// A timestamp that moves for some unrelated reason costs nothing: an
// unrecognised generation reads as "not proven ours", which every caller
// answers by doing nothing to the file. This fence's failure direction is
// refusal, never a delete.
//
// "" means the generation is unknown — the socket cannot be named, or is not
// there — and unknown is never read as a match (notOurWorkspace).
func ServerGen() string {
	// The path to stat and the name of the server are one thing since
	// rangerhq-y4z: this used to be a private resolver beside a SocketID()
	// that only read the environment, and the two disagreeing on the default
	// socket was the defect. One resolution, so the fence and the comparison
	// can never again be about different servers.
	p := SocketID()
	if p == "" {
		return ""
	}
	st, err := os.Stat(p)
	if err != nil {
		return ""
	}
	sys, ok := st.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return genToken(fmt.Sprintf("%d:%d", sys.Dev, sys.Ino), st.ModTime())
}

// genToken renders one generation from the api socket's file identity and
// the moment it was bound. It is split out from the stat so that the case
// which broke this fence — the same device and inode, a later bind — is
// pinned by a test on every platform, including the one whose filesystem
// will not reproduce it. The defect shipped because every test of it ran on
// a filesystem that hid it (ranger-base-fjj).
func genToken(file string, bound time.Time) string {
	return fmt.Sprintf("%s:%d", file, bound.UnixNano())
}

func (b *HerdrBackend) metaDir() string { return filepath.Join(b.App.StateDir, "herdr") }

// metaTempPattern names replaceMeta's half-written file. The meta dir is also
// the session NAMESPACE — metaNames reads every `*.yaml` in it as a session —
// so this must be a name no listing can mistake for one: dot-prefixed, and
// with no `.yaml` suffix. A rename removes it on the ordinary path, so what
// the rule is really for is the litter a kill or a power cut leaves between
// the create and the rename: a name, once, is a phantom seat forever.
const metaTempPattern = ".meta-*"

func (b *HerdrBackend) metaPath(name string) string {
	return filepath.Join(b.metaDir(), name+".yaml")
}

// readMeta reads one session record. The bool answers only "is there a file
// here" — a name with no meta — and is deliberately unchanged: every caller
// that reads it as "this home does not hold that session" (nameFree,
// MarkCrew's foreign case, mustNotOrphan) is asking about the FILE.
//
// Whether the file carried a RECORD is a second question, and the record
// answers it itself (HerdrMeta.Unreadable). The two are not the same, and
// reading them as one is ranger-base-82e40: a file with nothing in it read as
// a record with no workspace, which is a `recipe` — a session already gone.
//
// It is ONE read. Every field used to be its own YamlGet, and YamlGet opens
// the file, so a record was 24 separate opens: with the atomic write above
// each of them still sees a whole record, but not necessarily the SAME one,
// so a meta rewritten mid-read could be assembled half from each. One read,
// one record.
func (b *HerdrBackend) readMeta(name string) (*HerdrMeta, bool) {
	p := b.metaPath(name)
	if _, err := os.Stat(p); err != nil {
		return nil, false
	}
	// One read, and every field still names the reader it calls rather than
	// a local helper wrapping it. A gate censuses who may declare an exact
	// model by grepping this package for the reader's own name and the key
	// beside it (ADR 0053 D5, exactmodel_qa_test.go); a `get` closure hid
	// this file's one legitimate read from that scan, and the census went
	// silent rather than red — MEASURED on this bead, and the same trap for
	// any later gate written the same way.
	lines := readLines(p)
	return &HerdrMeta{
		Name: name,
		// writeMeta emits `name:` first and always, with a session name that
		// is never empty, so bytes carrying no readable name are bytes that
		// carry no record: an empty file, a file this pass may not read, or
		// one truncated before its first line landed. Asked of the file's own
		// field rather than of the argument above, which is where the name
		// came from and would say "readable" about anything.
		Unreadable:   yamlGetLines(lines, "name") == "",
		Workspace:    yamlGetLines(lines, "workspace"),
		Pane:         yamlGetLines(lines, "pane"),
		Mux:          yamlGetLines(lines, "mux"),
		Emoji:        yamlGetLines(lines, "emoji"),
		Envs:         yamlGetLines(lines, "envs"),
		Agent:        yamlGetLines(lines, "agent"),
		Runtime:      yamlGetLines(lines, "runtime"),
		Tier:         yamlGetLines(lines, "tier"),
		Model:        yamlGetLines(lines, "model"),
		Dir:          yamlGetLines(lines, "dir"),
		Repo:         yamlGetLines(lines, "repo"),
		Branch:       yamlGetLines(lines, "branch"),
		Cmd:          yamlGetLines(lines, "cmd"),
		Cage:         yamlGetLines(lines, "cage"),
		Sockets:      yamlGetLines(lines, "sockets"),
		Degraded:     yamlGetLines(lines, "degraded"),
		TurnFailure:  yamlGetLines(lines, "turn_failure"),
		Bead:         yamlGetLines(lines, "bead"),
		HooksMode:    yamlGetLines(lines, "hooks_mode"),
		ManagedHooks: yamlGetLines(lines, "managed_hooks"),
		Crew:         yamlGetLines(lines, "crew") == "true",
		Socket:       yamlGetLines(lines, "socket"),
		Gen:          yamlGetLines(lines, "gen"),
		Launched:     parseLaunched(yamlGetLines(lines, "launched")),
		EnvAt:        parseLaunched(yamlGetLines(lines, "env_at")),
		EnvBy:        yamlGetLines(lines, "env_by"),
		EnvImage:     yamlGetLines(lines, "env_image"),
		EnvExe:       yamlGetLines(lines, "env_exe"),
		Prompted:     parseLaunched(yamlGetLines(lines, "prompted")),
	}, true
}

func parseLaunched(s string) time.Time {
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return time.Time{} // legacy meta: never recorded → old enough for anything
	}
	return t
}

func (b *HerdrBackend) writeMeta(m *HerdrMeta) error {
	if err := os.MkdirAll(b.metaDir(), 0o755); err != nil {
		return err
	}
	// Dir, Repo, Branch and TurnFailure are the fields that reach this writer
	// unchecked (ranger-base-kn68j): paths posse did not make and provider
	// text dispatch.go found, none of them one line by construction the way
	// Cmd, Degraded and the timestamps are, and none of them guarded at a
	// call site the way managed_hooks is at planLaunch. Refused here, before
	// any byte is written, on the same predicate that guard asks — a record
	// that quietly reads back as a different value (or grows a `crew: true`
	// line nobody wrote) is worse than a write that did not happen.
	for _, f := range [...][2]string{
		{"dir", m.Dir}, {"repo", m.Repo}, {"branch", m.Branch}, {"turn_failure", m.TurnFailure},
	} {
		if why := flatFieldRefusal(f[0], f[1]); why != "" {
			return Die("posse: %s — session record cannot be written: %s (ranger-base-kn68j)", m.Name, why)
		}
	}
	var s strings.Builder
	fmt.Fprintf(&s, "name: %s\n", m.Name)
	fmt.Fprintf(&s, "workspace: %s\n", m.Workspace)
	fmt.Fprintf(&s, "pane: %s\n", m.Pane)
	fmt.Fprintf(&s, "emoji: %s\n", m.Emoji)
	if m.Envs != "" {
		fmt.Fprintf(&s, "envs: %s\n", m.Envs)
	}
	if m.Agent != "" {
		fmt.Fprintf(&s, "agent: %s\n", m.Agent)
	}
	if m.Runtime != "" {
		fmt.Fprintf(&s, "runtime: %s\n", m.Runtime)
	}
	if m.Tier != "" {
		fmt.Fprintf(&s, "tier: %s\n", m.Tier)
	}
	// ADR 0053 D4: the store of record for an exact-model canary. Written
	// only when one was typed, so an ordinary session's record — and every
	// record written before this field existed — is byte-for-byte what it
	// was, and reads back as a session running its tier's own model.
	if m.Model != "" {
		fmt.Fprintf(&s, "model: %s\n", m.Model)
	}
	if m.Dir != "" {
		fmt.Fprintf(&s, "dir: %s\n", m.Dir)
	}
	// The run record's half of per-session worktrees (ADR 0011 §3): where
	// the work is and where it has to go. A kill or a merge reads these
	// rather than re-deriving a path from the session name, so a session
	// created before this landed — no `repo:`, no `branch:` — is correctly
	// read as one that shares the checkout and has nothing to merge.
	if m.Repo != "" {
		fmt.Fprintf(&s, "repo: %s\n", m.Repo)
	}
	if m.Branch != "" {
		fmt.Fprintf(&s, "branch: %s\n", m.Branch)
	}
	if m.Cmd != "" {
		fmt.Fprintf(&s, "cmd: %s\n", m.Cmd)
	}
	if m.Cage != "" {
		fmt.Fprintf(&s, "cage: %s\n", m.Cage)
	}
	// What the cage was opened for, recorded because it is a claim the tier
	// gives away: a caged persona holding the herdr socket can prompt or
	// close every other pane (ADR 0002 §3).
	if m.Sockets != "" {
		fmt.Fprintf(&s, "sockets: %s\n", m.Sockets)
	}
	if m.Degraded != "" {
		fmt.Fprintf(&s, "degraded: %s\n", m.Degraded)
	}
	// A live CLI can settle idle after the provider refused the turn before
	// any model ran. Keep that outcome beside the live status so a later
	// listing does not present the session as healthy.
	if m.TurnFailure != "" {
		fmt.Fprintf(&s, "turn_failure: %s\n", m.TurnFailure)
	}
	// Which bead this session was dispatched to work (ADR 0013 §4). The
	// reap guard is the only reader: without it a kill cannot tell a
	// session whose work is finished from one still holding an open bead
	// and an uncommitted tree (ranger-base-0fb).
	if m.Bead != "" {
		fmt.Fprintf(&s, "bead: %s\n", m.Bead)
	}
	// ADR 0052 D3. hooks_mode is a mode word; managed_hooks is a path, and
	// an absolute path is NOT a single token — git accepts a core.hooksPath
	// carrying a newline, a " #" or a trailing blank — so the flat-YAML
	// reader, which truncates a newline (ranger-base-ujdg) and MANGLES four
	// more shapes besides (ranger-base-m6szh), is guarded at the launch:
	// planLaunch refuses a managed path that is not one line, and then any
	// path flatScalarRoundTrip says this record would read back as something
	// else, before any record is written (ranger-base-buvq4,
	// ranger-base-m6szh). Nothing else sets it. The guard is the launch's
	// and not this writer's on purpose: refusing generically here would
	// change the outcome of launches whose repo path is pathological today,
	// which is ranger-base-kn68j's decision to make for every field at once.
	if m.HooksMode != "" {
		fmt.Fprintf(&s, "hooks_mode: %s\n", m.HooksMode)
	}
	if m.ManagedHooks != "" {
		fmt.Fprintf(&s, "managed_hooks: %s\n", m.ManagedHooks)
	}
	if m.Crew {
		fmt.Fprintf(&s, "crew: true\n")
	}
	// ADR 0076 §5's one new key, and it is written for a non-herdr occupant
	// ONLY. Both spellings of herdr — the empty field a pre-key record reads
	// back as, and the name itself — emit nothing, so a herdr record is
	// byte-for-byte what it was before this field existed and a record
	// rewritten by a backfill or a relaunch does not grow a line nobody
	// asked for. MuxName() is the reader that makes the two one answer.
	if m.Mux != "" && m.Mux != MuxHerdr {
		fmt.Fprintf(&s, "mux: %s\n", m.Mux)
	}
	if m.Socket != "" {
		fmt.Fprintf(&s, "socket: %s\n", m.Socket)
	}
	if m.Gen != "" {
		fmt.Fprintf(&s, "gen: %s\n", m.Gen)
	}
	if !m.Launched.IsZero() {
		fmt.Fprintf(&s, "launched: %s\n", m.Launched.UTC().Format(time.RFC3339Nano))
	}
	// When this session's environment was rendered (ranger-base-7l0td). Its
	// one reader is the dispatch pass that resumes into a live session and
	// has to say which launch's env that session is carrying, because the
	// pass itself delivers none. Absent on every record written before the
	// field existed, which the reader reports as unrecorded rather than as a
	// date.
	if !m.EnvAt.IsZero() {
		fmt.Fprintf(&s, "env_at: %s\n", m.EnvAt.UTC().Format(time.RFC3339Nano))
	}
	// And by WHICH posse (ranger-base-nmcu9) — the build stamp, the image
	// identity that decides, and the path that identity is compared against.
	// Each written only when the create could name it, so a process that
	// cannot read its own image leaves the key out and every reader reports
	// "not recorded" instead of a renderer that is gone.
	if m.EnvBy != "" {
		fmt.Fprintf(&s, "env_by: %s\n", m.EnvBy)
	}
	if m.EnvImage != "" {
		fmt.Fprintf(&s, "env_image: %s\n", m.EnvImage)
	}
	if m.EnvExe != "" {
		fmt.Fprintf(&s, "env_exe: %s\n", m.EnvExe)
	}
	// When a work prompt was last sent (ADR 0011 §3). PromptGrace reads this
	// rather than a per-process map, so a pass and the cockpit refuse each
	// other's fresh prompts instead of both prompting one bead.
	if !m.Prompted.IsZero() {
		fmt.Fprintf(&s, "prompted: %s\n", m.Prompted.UTC().Format(time.RFC3339Nano))
	}
	return b.replaceMeta(m.Name, s.String())
}

// replaceMeta puts the rendered record at the meta's path in one step, so no
// reader can ever see a half-written one (ranger-base-82e40).
//
// This was os.WriteFile, which TRUNCATES and then writes. Every reader of
// these files runs in another process and takes no lock — listSessions holds
// none, and writeMeta is called on ordinary passes (backfillServer, NoteBead,
// the Prompted stamp) and not only at a launch — so the truncate is a window
// in which a LIVE session's meta reads as a record with no workspace. That is
// not a harmless empty read: listSessions classifies a meta naming no
// workspace as a `recipe`, a session already gone, and deliberately does not
// withhold it, so personaActive finds the seat in neither the rows nor the
// withheld list and reports it FREE. A fresh Run then seats a second bead
// into the live session — ADR 0028 §3's occupancy and ADR 0022's single
// writer defeated through a door ranger-base-5kiu4's fix does not cover.
//
// A rename is the whole fix and needs no lock: readers see either the old
// record or the new one, never a state between them, and that holds for every
// reader of these metas rather than for one path. The temp file is made in
// the meta dir itself — a rename is only atomic within a filesystem — and is
// dot-prefixed with no `.yaml` suffix so metaNames cannot mistake one for a
// session name while it exists, and so a crash between create and rename
// leaves litter rather than a phantom seat.
func (b *HerdrBackend) replaceMeta(name, body string) error {
	dir := b.metaDir()
	f, err := os.CreateTemp(dir, metaTempPattern)
	if err != nil {
		return err
	}
	tmp := f.Name()
	if _, err := f.WriteString(body); err != nil {
		f.Close()
		os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	// CreateTemp opens at 0600; these records are world-readable like every
	// meta written before this landed. They carry env-set NAMES and never
	// values (see HerdrMeta.Envs), so the mode is continuity, not a grant.
	if err := os.Chmod(tmp, 0o644); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, b.metaPath(name)); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

// ─── the crew marker (ADR 0008) ───────────────────────────────────────────────

// CrewTag is what a crew session wears in `posse list` and the cockpit.
const CrewTag = "👤"

// TurnFailureTag marks a live session whose provider refused its dispatch
// turn before model work began. Herdr's idle/done status remains true of the
// CLI process; this tag carries the separate work outcome.
const TurnFailureTag = "🛑turn-failed"

// NoBeadTag marks a session no bead can be read for, so that an operator
// looking at it can see WHY it is judged the way it is rather than conclude
// the reaper broke (ranger-base-kftx, option b).
//
// The sweep's population is "sessions carrying a `bead:` pointer", never
// "sessions whose NAME ends in something that looks like a bead id", and
// that has to stay true: sessionSanitizeRe folds `.` into `-`, so a session
// name is a LOSSY encoding of a bead id and can never be inverted back into
// one. A session wearing a per-bead name with no pointer is therefore
// outside the POINTER sweep permanently — nothing later can supply the id,
// because NoteBead only stamps a session dispatch resumes into, and a closed
// bead is never dispatched again. Since ranger-base-f6lk that is no longer
// the same thing as outside every sweep: such a session is reaped by its own
// arm past `reap_unpointed_after:`, on age and a provably empty tree — the
// strictest evidence any arm demands, precisely because no store can be asked
// about it. The tag is what says which arm a reader is looking at.
//
// MEASURED on the live fleet 2026-08-27: three such sessions, all launched
// within a second of each other, sat over closed beads while the sweep said
// nothing about them. At HEAD nothing can create that shape — every hand
// path (`posse new`, `posse up`/`local`, a recipe) marks the session CREW,
// which ADR 0008 keeps out of the pointer sweep anyway, and dispatch always passes
// `Bead:` — so what wears this tag is a meta written by a binary from before
// the pointer landed (4793e00, 2026-08-26). The tag is how those become
// visible instead of silent while the fleet's installed binary catches up.
const NoBeadTag = "🏷️no-bead"

// UnpointedBeadSession is what NoBeadTag marks: a persona session that is
// not the operator's, not the persona's reusable repo slot, and carries no
// bead pointer for any sweep to ask about. Crew is excluded because a crew
// session is not MISSING a pointer — ADR 0008 answers for it on its own
// account, and it is already tagged as such.
//
// Since ranger-base-f6lk this is not only the tag's predicate but the
// population of the sweep's unpointed arm, and the two must stay one
// definition: a session the listing explains one way and the sweep treats
// another is the silence kftx removed, put back.
func UnpointedBeadSession(s HerdrSession) bool {
	return !s.Crew && !s.Foreign && s.Bead == "" &&
		s.Agent != "" && s.Dir != "" && s.Name != SessionFor(s.Agent, s.Dir)
}

// EnvPersona is set in every persona session's env by CreateSession: its
// presence in *posse's own* env means posse was run by a persona, not by the
// operator.
const EnvPersona = "RHQ_PERSONA"

// EnvLaunchHome is set in every session's env (ADR 0031 §1) to the home the
// launcher created it under. Unlike RHQ_HOME it is not an address — nothing
// resolves paths through it — it is a record of origin that survives a
// persona overriding RHQ_HOME for a scratch run, which is what init (ADR
// 0031 §2) compares the target home against.
const EnvLaunchHome = "RHQ_LAUNCH_HOME"

// SetCrew marks a session as the operator's conversation — dispatch then
// treats it as if it did not exist — or releases it back to the fleet
// (ADR 0008). The mark lives in the session meta, so it dies with the
// session and a session posse did not create cannot carry one.
func (b *HerdrBackend) SetCrew(name string, crew bool) error {
	if !b.HasSession(name) {
		return Die("no such session: %s", name)
	}
	m, ok := b.readMeta(name)
	if !ok {
		return Die("%s was not created by posse (no session meta) — nothing to mark crew", name)
	}
	if m.Crew == crew {
		return nil
	}
	m.Crew = crew
	return b.writeMeta(m)
}

// CrewMarkMissed is the one sentence both operator prompt paths say when
// the mark did not land, and the reason it is a sentence rather than a
// silence (rangerhq-sk6p).
//
// The shield is the meta, not the prompt. An operator who typed into a
// session has every reason to believe ADR 0008 engaged — that is what
// prompting means everywhere else — and the only tell that it did not was
// a missing 👤 in a list they may never open. A mark that cannot be
// recorded is exactly the case where the belief is wrong, so it is the case
// that has to speak. SetCrew and cockpit `o` already Die with a reason;
// this is the same fact said where a prompt cannot fail over it.
//
// It names why rather than assuming the foreign case: a workspace with no
// meta and a meta that would not write are both "unrecorded", and an
// operator reading the line needs to know which one they have.
func CrewMarkMissed(name, why string) string {
	return fmt.Sprintf("the crew mark was NOT recorded on %s (%s) — dispatch reads ADR 0008's shield from the session meta, not from the prompt, so nothing marks this conversation as yours", name, why)
}

// MarkCrew records that the operator just started a conversation with this
// session (cockpit `p`). Best effort by design — a prompt must never fail
// over its marker — so it returns the line to show instead of an error:
// "" when the mark is recorded, CrewMarkMissed when it is not.
func (b *HerdrBackend) MarkCrew(name string) string {
	m, ok := b.readMeta(name)
	if !ok {
		// The foreign case, in ForeignKillRefusal's vocabulary: no meta is
		// not "an unmanaged row", it is the evidence the row is somebody
		// else's — and a mark this home cannot write is one the home that
		// DOES hold the meta will not read.
		return CrewMarkMissed(name, "this posse home holds no session meta for it, so it belongs to another instance or was made in herdr by hand")
	}
	if m.Crew {
		return ""
	}
	m.Crew = true
	if err := b.writeMeta(m); err != nil {
		return CrewMarkMissed(name, err.Error())
	}
	return ""
}

// MarkCrewOnOperatorPrompt is `posse prompt`'s half of the same rule: the
// operator's shell has no RHQ_PERSONA, a persona's session does. So a
// person starting a conversation marks the session crew, and a persona
// handing work to another persona (an orchestrator persona) marks nothing —
// otherwise the dispatch primitive would quietly retire the fleet.
//
// A persona's prompt returns "": nothing was meant to be recorded, so there
// is nothing the operator's mental model got wrong. Only a mark that was
// owed and missed has a line.
func (b *HerdrBackend) MarkCrewOnOperatorPrompt(name string) string {
	if os.Getenv(EnvPersona) != "" {
		return ""
	}
	return b.MarkCrew(name)
}

// MarkTurnFailure persists a provider refusal found after a dispatch turn
// settles, or clears the marker when message is empty and a later first
// answer proves work can run again. It is an outcome marker, not a liveness
// override: the CLI really is still idle and may be inspected normally.
func (b *HerdrBackend) MarkTurnFailure(name, message string) error {
	m, ok := b.readMeta(name)
	if !ok {
		return Die("no session meta for %s", name)
	}
	if m.TurnFailure == message {
		return nil
	}
	m.TurnFailure = message
	return b.writeMeta(m)
}

// metaNames is the session NAMESPACE this box holds a meta for, and the
// error is part of the answer (ranger-base-jzxrh).
//
// It used to drop it, and a meta DIRECTORY that cannot be read then
// answered exactly like one with nothing in it. Both readers turn "no
// names" into "no sessions" and dispatch turns that into a FREE seat: the
// fourth door onto one double-seating, after ranger-base-6swlr,
// ranger-base-5kiu4 and ranger-base-3yqyg — and the one under the third,
// whose repair answers out of this list.
//
// A dir that does not EXIST is deliberately not that abstention. A fresh
// install, or a state dir nothing has written yet, really does hold no
// sessions, and answering that with an error would stop every lane in a new
// shop from hiring (ranger-base-ifjgm in the safe direction, over the whole
// shop). So ErrNotExist is the empty answer it has always been, and every
// other ReadDir failure — EACCES on the dir alone, EIO on a mount that went
// away, EMFILE under fd exhaustion — is returned as one.
func (b *HerdrBackend) metaNames() ([]string, error) {
	ents, err := os.ReadDir(b.metaDir())
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	var out []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".yaml") {
			out = append(out, strings.TrimSuffix(e.Name(), ".yaml"))
		}
	}
	return out, nil
}

// ─── sessions ────────────────────────────────────────────────────────────────

type HerdrSession struct {
	Name        string
	WorkspaceID string
	PaneID      string // "" for workspaces not created by posse
	Emoji       string
	Envs        string
	Runtime     string // persona sessions: the launch profile (ADR 0002)
	Tier        string // persona sessions: the model tier (ADR 0003)
	Model       string // persona sessions: the exact model id the operator named ("" = the tier's own; ADR 0053)
	Cage        string // persona sessions: cage tier
	Sockets     string // persona sessions: host sockets the cage mounted ("" = none)
	Degraded    string // persona sessions: gates the wall does not realize ("" = full parity)
	TurnFailure string // provider refused the dispatch turn before model work began
	Bead        string // the bead dispatch launched this session to work ("" = not a dispatched bead session; ADR 0013 §4)
	Crew        bool   // the operator's own session — dispatch skips it entirely (ADR 0008)
	Dir         string // working directory (from meta; "" for foreign sessions)
	Repo        string // the checkout Dir is a session worktree of ("" = Dir IS the checkout; rangerhq-09o2)
	Agent       string
	Status      string // herdr agent state; "" when no agent detected
	Focused     bool
	Foreign     bool // exists in herdr but wasn't created by posse
	// PermissionMode is the mode this session's PANE is showing — read off
	// the live screen tail, never from the launch template, the meta or the
	// command line in the pane's own scrollback (permissionmode.go, ADR 0035
	// §3). It is three-valued per runtime and its zero value is
	// PaneModeUnread, which is not a mode and not "fine": only a listing that
	// asked for the read (HerdrBackend.PaneModes) carries a reading.
	PermissionMode PaneMode
}

// Seat is the multiplexer handle for this session's workspace and pane (ADR
// 0076 §2). The meta still records the two ids under their herdr names —
// moving the FILE to a Seat is ranger-base-q5gc2's bead — so this is the one
// place that pairing is spelled, rather than at every verb's call site.
func (s *HerdrSession) Seat() Seat {
	return Seat{Session: s.WorkspaceID, Pane: s.PaneID}
}

// Sessions merges herdr's live workspace list with the meta files. Meta
// files pointing at dead workspaces are pruned; foreign workspaces are
// listed under their label so the cockpit shows the whole herd.
//
// It drops listSessions' withheld list, which is the right reading for
// every caller that wants "what is here": a withheld session is not here.
// A caller reasoning about what is GONE must use listSessions instead —
// see its doc.
func (b *HerdrBackend) Sessions() ([]HerdrSession, error) {
	out, _, err := b.listSessions()
	return out, err
}

// listSessions is Sessions with the one thing the listing knows about
// itself and the return value never carried: WHICH session metas it
// WITHHELD — kept on disk, deliberately left out, and warned about on
// stderr (ranger-base-6swlr).
//
// The guards below have four ways to withhold a meta whose session may be
// perfectly alive, and all four return a nil error: emptyBoard and
// cannotAnswerFor (both `kept`), `spared` — prunable() could not prove
// death — and `strangers`, a live workspace under a recycled id. Every one
// of them means "this listing cannot answer for that session", and a
// caller that reads absence-from-the-listing as DEATH is then acting on a
// refusal to answer. reconcileSeats did exactly that and released dispatch
// seats into their own live sessions: one persona, two beads.
//
// `recipes` is not withheld. A meta naming no workspace is not a session
// this listing declined to answer for; it is a session already gone, whose
// recipe was kept for `posse relaunch` (rangerhq-v52t).
//
// It is the meta NAMES, which is the same namespace the listing's own rows
// carry (HerdrSession.Name) and the namespace every seat prefix is written
// in — so a caller asking about one seat can ask about one seat. That is
// what personaActive needs (ranger-base-5kiu4): the whole-listing count
// this first returned could only say "something is unreadable", which is
// an honest abstention for reconcileSeats' whole pass and far too blunt
// for a seat walk, where it would stall every lane in the shop on one
// stale meta. Callers that only want "did this listing abstain at all"
// take len().
func (b *HerdrBackend) listSessions() ([]HerdrSession, []string, error) {
	// The slot's one listing, which is the multiplexer's two (ADR 0076 §2):
	// the seats, and the runtime the occupant detects in each. The rule that
	// used to be spelled here — a status is only a status when a runtime was
	// detected in the workspace, because herdr answers "unknown" for a plain
	// shell — moved into the occupant that has the quirk (HerdrMux.List), so
	// a row's State is already "" when there is nothing there.
	wss, err := b.Mux().List()
	if err != nil {
		return nil, nil, err
	}
	byID := map[string]SeatInfo{}
	for _, ws := range wss {
		byID[ws.Session] = ws
	}

	// Pruning is destructive and unrecoverable: the meta file is everything
	// posse knows about a session (persona, env sets, crew mark, workspace and
	// pane ids), and state/ is deliberately outside git. Two situations look
	// exactly like "every workspace died" and never are (rangerhq-snd, where
	// a pass with the real RHQ_HOME talked to a scratch herdr and deleted the
	// whole fleet's metas in one read):
	//
	//   - an empty workspace listing — a herdr that just came up, or one that
	//     never held these sessions at all;
	//   - a different herdr server — the meta was written against another
	//     socket, so this server's listing says nothing about it;
	//   - a meta with no socket recorded at all — written before the field
	//     existed, or by a binary that predates it. Nothing on disk says this
	//     server ever held that workspace, and absence of evidence that it
	//     lived here is not evidence that it died (rangerhq-8fq: without this
	//     arm the guard cannot fire for any meta written before it landed,
	//     and rangerhq-snd replays against a scratch server that holds one
	//     workspace of its own).
	//
	// All three refuse and say so on stderr; the session is left out of the
	// listing (its workspace is not here, and claiming a status would be a
	// lie) and its meta kept. A genuinely dead workspace is pruned by the
	// next read against its own server.
	//
	// Past the socket guards, absence from the listing is still only a
	// snapshot, and prunable() makes it prove death before any delete
	// (ADR 0011 §2, rangerhq-9nso).
	// Which occupant, which server of it, which generation — asked once, of
	// the slot, and compared against what each record stamped (ADR 0076 §5,
	// MuxServer). On herdr these are SocketID() and ServerGen(), the two
	// calls this line used to make itself.
	srv := b.Mux().Server()
	kept := 0
	var withheld []string   // every meta the guards below left out, by name (metaNames order: os.ReadDir sorts)
	var spared []string     // missing from the listing, but not proven dead — with why
	var strangers []string  // in the listing under an id another workspace now holds
	var recipes []string    // metas naming no workspace: the session is gone, its recipe kept
	var unreadable []string // files carrying no record at all: not gone, unanswerable
	var out []HerdrSession
	claimed := map[string]bool{} // workspace ids owned by a meta file
	// An unreadable meta dir is not an empty herd. Walking a nil slice here
	// would build a CLEAN, empty listing — no rows, nothing withheld, no
	// error — out of a directory nothing could be read from, and every
	// caller reads that as "this box holds no sessions"
	// (ranger-base-jzxrh). An error instead puts personaActive on its own
	// abstention arm, which is already the right answer.
	names, err := b.metaNames()
	if err != nil {
		return nil, nil, fmt.Errorf("read session meta dir %s: %w", b.metaDir(), err)
	}
	for _, name := range names {
		m, ok := b.readMeta(name)
		if !ok {
			continue
		}
		// A file carrying no record at all is not a recipe. It reads like
		// one — no workspace, nothing to prove dead — and that is exactly
		// the trap: `recipe` is a positive claim that the session is GONE,
		// and it is the one classification below that is not withheld, so
		// making it about a live session hands its seat away
		// (ranger-base-82e40). What can be said about these bytes is that
		// this listing cannot answer for the name, which is what withheld
		// means. The meta is kept, like every other withheld one.
		if m.Unreadable {
			unreadable = append(unreadable, name)
			withheld = append(withheld, name)
			continue
		}
		// A meta naming no workspace is not a session that might be alive
		// somewhere — it is a recipe deliberately left behind by a relaunch
		// whose recreate failed after the kill (rangerhq-v52t). It has
		// nothing to be listed as and nothing to prove dead, so it is
		// reported as what it is rather than through the guards below.
		if m.Workspace == "" {
			recipes = append(recipes, name)
			continue
		}
		ws, live := byID[m.Workspace]
		// Present in the listing is not the same as ours. herdr recycles
		// workspace ids across a server restart and a handoff, and the ids
		// it hands out again are precisely the ones stale metas hold
		// (rangerhq-6bg7) — so a listing row matching this meta's id can be
		// a stranger's workspace. Listing the session over it would put its
		// name on somebody else's pane, and every addressing path (Resolve,
		// AgentTarget, KillSession) reads this listing: a prompting pass
		// would then type into that pane, and `posse kill` would close it.
		//
		// So it is left out of the listing and its file is KEPT, exactly
		// like a spared meta: "not mine" must never mean "delete the meta"
		// (rangerhq-yt1p). The id is left unclaimed, so the workspace itself
		// is still listed — under its own meta, or as foreign.
		if live {
			if why := b.notOurWorkspace(m, ws.Label, srv.Gen); why != "" {
				strangers = append(strangers, fmt.Sprintf("%s: %s", name, why))
				withheld = append(withheld, name)
				continue
			}
		}
		if !live {
			// An empty listing is the prune's own arm, and only the prune's:
			// refusing to DELETE costs a kept file, so it is worth paying for
			// the board it covers. The write cannot pay it — see mustNotOrphan
			// (rangerhq-7dn4). The unstamped and wrong-server arms are
			// cannotAnswerFor's, and both halves ask them (rangerhq-y4z).
			if emptyBoard(srv, len(wss)) != "" || cannotAnswerFor(m, srv) != "" {
				kept++
				withheld = append(withheld, name)
				continue
			}
			dead, why := b.prunable(m, srv)
			if !dead {
				spared = append(spared, fmt.Sprintf("%s: %s", name, why))
				withheld = append(withheld, name)
				continue
			}
			// Proven dead — by evidence gathered OUTSIDE the launcher lock,
			// which is a fact about the instant it was read and not about
			// the instant the unlink lands (rangerhq-3a5t). reclaim re-proves
			// it under the lock, where no create can be in flight.
			if why := b.reclaim(name, srv); why != "" {
				spared = append(spared, fmt.Sprintf("%s: %s", name, why))
				withheld = append(withheld, name)
			}
			continue
		}
		claimed[m.Workspace] = true
		b.backfillServer(m, ws.Label, srv)
		out = append(out, HerdrSession{
			Name: name, WorkspaceID: m.Workspace, PaneID: m.Pane,
			Emoji: m.Emoji, Envs: m.Envs, Agent: m.Agent, Runtime: m.Runtime, Tier: m.Tier, Model: m.Model,
			Cage: m.Cage, Sockets: m.Sockets, Degraded: m.Degraded, TurnFailure: m.TurnFailure, Bead: m.Bead, Crew: m.Crew, Dir: m.Dir,
			Repo: m.Repo, Status: ws.State, Focused: ws.Focused,
		})
	}
	for _, ws := range wss {
		if claimed[ws.Session] {
			continue
		}
		name := ws.Label
		if name == "" {
			name = ws.Session
		}
		out = append(out, HerdrSession{
			Name: name, WorkspaceID: ws.Session,
			Emoji: FallbackEmoji, Status: ws.State,
			Focused: ws.Focused, Foreign: true,
		})
	}
	if kept > 0 {
		b.warn("posse: %d session meta file(s) kept, not listed: this %s (%s) does not hold their workspaces\n",
			kept, srv.Name, socketLabel(srv.Addr))
	}
	if len(spared) > 0 {
		b.warn("posse: %d session meta file(s) kept, not listed: missing from this listing but not dead (rangerhq-9nso) — %s\n",
			len(spared), strings.Join(spared, "; "))
	}
	if len(strangers) > 0 {
		b.warn("posse: %d session meta file(s) kept, not listed: another workspace holds the id they recorded, so the name would address a stranger's pane (rangerhq-yt1p) — %s\n"+
			"  repair by matching each meta's filename against the workspace `label` in `herdr workspace list --json` and rewriting workspace:/pane: to it (NOTES, handoff post-flight), or delete the meta in %s to discard the session\n",
			len(strangers), strings.Join(strangers, "; "), b.metaDir())
	}
	if len(unreadable) > 0 {
		b.warn("posse: %d session meta file(s) kept, not listed: the file is there and carries no record, so this listing cannot say whether the session is alive (ranger-base-82e40) — %s\n"+
			"  a session whose meta reads like this holds its dispatch seat until the file is repaired or deleted in %s\n",
			len(unreadable), strings.Join(unreadable, ", "), b.metaDir())
	}
	if len(recipes) > 0 {
		b.warn("posse: %d session(s) closed without a replacement, recipe kept: %s — rebuild with `posse relaunch <name>`, or delete %s to discard\n",
			len(recipes), strings.Join(recipes, ", "), b.metaDir())
	}
	b.fillPaneModes(out)
	sortHerdrSessions(out)
	return out, withheld, nil
}

// fillPaneModes reads each session's pane for the permission mode it is in.
// It runs only when the caller asked for it (see HerdrBackend.PaneModes) and
// it is the ONLY writer of HerdrSession.PermissionMode: the meta records what
// the launch asked for, which is the claim this field exists to check.
//
// WHICH reader parses a pane is posse's own measurement of that CLI's screen,
// reached through the runtime's name (permissionmode.go, paneReaderFor). That
// is ADR 0057's narrow exception to ADR 0017 §3 and nothing wider: it selects
// a DISPLAY OBSERVATION and no launch, guard or dispatch decision reads it.
// The `pane_mode:` declaration this replaced had zero external declarations in
// its one-day life (measured, ranger-base-yi2f8), and loading a runtime yaml
// per listing to learn which of three readers to call was the whole cost of
// the seam — this function no longer opens one at all.
//
// A runtime measured to render nothing (codex) and a runtime nobody has
// measured are both answered without a herdr call, and they are answered
// DIFFERENTLY: `mode:—` is a measurement, `mode:?` with a why naming the
// runtime is not. A listing never renders this column blank.
func (b *HerdrBackend) fillPaneModes(out []HerdrSession) {
	if !b.PaneModes {
		return
	}
	for i := range out {
		s := &out[i]
		switch {
		case s.Runtime == "":
			s.PermissionMode = PaneMode{Why: "this session records no runtime — posse did not launch it, so nothing says what its pane would render"}
		case !PaneModeReadsPane(s.Runtime):
			// codex's measured NEVER, or an unmeasured CLI's loud unread:
			// both are correct answers to no pane at all, which is what
			// makes skipping the read free rather than lossy.
			s.PermissionMode = ReadPaneMode(s.Runtime, "")
		case s.PaneID == "":
			s.PermissionMode = PaneMode{Why: "this session records no pane, so there is no screen to read"}
		default:
			// s.Seat() and not a pane-only Seat: this row already carries
			// the session, and a rex block needs it (ranger-base-nfc2b).
			text, err := b.Mux().Read(s.Seat(), paneModeReadLines, false)
			if err != nil {
				s.PermissionMode = PaneMode{Why: fmt.Sprintf("pane read failed: %v", err)}
				break
			}
			s.PermissionMode = ReadPaneMode(s.Runtime, text)
		}
	}
}

// PruneGrace is how long a meta is immune to the inferential prune: a
// workspace created less than this ago may legitimately be missing from a
// listing another process took before it existed. Five minutes is far wider
// than the observed race (a create-to-listing window of seconds) and far
// narrower than any interval over which a workspace's death goes unnoticed
// — the next read prunes it.
const PruneGrace = 5 * time.Minute

// prunable decides whether a meta whose workspace is missing from the
// listing may be deleted. It is called only after the socket guards above
// have established that this server is the one that would know.
//
// cannotAnswerFor reports why THIS herdr server is not the one that would
// know whether m's workspace is alive, or "" when it is. A per-id query is
// only evidence about a session when the server being asked is the server
// that holds it; otherwise its truthful workspace_not_found is an answer
// about an id it never held, and no evidence at all about the session
// (rangerhq-8fq).
//
// Both halves of the meta rule ask through here — the prune before it may
// delete a meta (Sessions), and the create before it may overwrite one
// (mustNotOrphan). They used to disagree: on the identical board the delete
// kept the file and the create destroyed it one line later (rangerhq-jeu2).
// One predicate is what keeps them from drifting apart again.
//
// What the two callers DO with a refusal is not the same, and cannot be. On
// the delete side "this server cannot know" means keep the file — doing
// nothing is already safe. On the write side doing nothing means refusing
// the create, because proceeding is what destroys the record.
//
// The prune keeps ONE class this does not name, applied at its call site
// because on the write side it is not true (see emptyBoard, mustNotOrphan):
// an EMPTY workspace listing. Refusing to delete costs a kept file, which the
// next listing takes back; refusing to write costs the name.
//
// A meta recording no socket at all used to be the second such class — the
// prune refused it, the create asked about it anyway — and closing
// rangerhq-y4z is what let the two converge. While SocketID() read the
// environment, a `posse` from a plain terminal wrote AND read unstamped
// metas, so refusing here would have made every name on the default board
// unusable the moment its session died. Now every create stamps a resolved
// path, so socket: "" says only what it always meant: written before the
// field existed, by a binary that named no server. Nothing on disk says this
// server ever held that workspace, and absence of evidence that it lived here
// is not evidence that it died — nor that it is free (rangerhq-8fq,
// rangerhq-jeu2). One predicate, both halves, no arm left to drift.
func cannotAnswerFor(m *HerdrMeta, srv MuxServer) string {
	// The MULTIPLEXER first, and it is the same question one layer out
	// (ADR 0076 §5). A record's socket is an address in its own occupant's
	// spelling — a herdr api socket path, a Rex server address — so two
	// occupants' addresses are not comparable at all, and comparing them
	// would answer "a different server" where the truth is "a different
	// kind of server, whose listings say nothing about this seat either
	// way". Same outcome, honest reason: this pass is not the one that
	// would know.
	if m.MuxName() != srv.Name {
		return fmt.Sprintf("the meta was written by %s and this pass is talking to %s", m.MuxName(), srv.Name)
	}
	if m.Socket == "" {
		return "it records no socket, and nothing on disk says this server ever held it"
	}
	if m.Socket != srv.Addr {
		return fmt.Sprintf("the meta was written against %s and this pass is talking to %s", socketLabel(m.Socket), socketLabel(srv.Addr))
	}
	return ""
}

// emptyBoard is the prune's second own arm: this herdr listed no workspaces
// at all. It is the belt added with the socket field itself after a
// pass on a scratch server deleted eleven live sessions' metas in one read
// (rangerhq-snd) — an empty listing looks exactly like "everything died".
//
// It is NOT asked by the write, and the asymmetry is the same one the
// unstamped arm above is: what the two callers pay for a refusal.
//
//   - Its two readings are "a server that just came up" and "one that never
//     held this session". The second is what the socket comparison already
//     decides, and decides better — a meta naming THIS socket says plainly
//     that this server held it. The first does not survive its own evidence
//     either: herdr restores workspaces across a restart (measured,
//     rangerhq-snd), so a server answering on this socket with an empty board
//     is an empty board, not a server mid-re-attach.
//   - The costs are not comparable. On the delete side an empty board costs
//     a kept file, and the belt is worth that for the readings it does catch.
//     On the write side it costs the NAME: a session's name is unusable while
//     the board is empty, which is exactly the board left behind when the last
//     session on it dies, and `posse relaunch <name>` — the recovery command —
//     is refused for the whole fleet at once, since a restart empties the
//     listing for every meta simultaneously (rangerhq-7dn4).
//
// So the write asks the socket comparison and then the per-id query, which
// is the strong evidence anyway: only herdr's own workspace_not_found, from
// the server the meta names, opens a name (ADR 0011 §2).
//
// The occupant's NAME is interpolated where the word "herdr" was a literal,
// so herdr's own line is unchanged to the byte and another occupant's names
// itself. The reading it protects against is the occupant's to disprove:
// herdr restores workspaces across a restart (measured, rangerhq-snd), and
// an occupant that does not would still be answered the same way, because
// the cost of the refusal — one kept file — is what makes the belt worth
// wearing on a board nobody can tell apart.
func emptyBoard(srv MuxServer, listed int) string {
	if listed == 0 {
		return fmt.Sprintf("this %s (%s) lists no workspaces at all — a server that just came up, or one that never held this session (rangerhq-snd)", srv.Name, socketLabel(srv.Addr))
	}
	return ""
}

// notOurWorkspace reports why the workspace herdr just answered with is not
// the one m recorded — "" when nothing here disproves it.
//
// This is the identity half of the two questions a per-id query conflates
// (ADR 0011's liveness-vs-identity canon, in its pid-recycling shape): that
// an id answers proves A workspace holds it, never that it is the one the
// meta recorded. herdr's allocator is max(live id)+1, recomputed from the
// live set at every server process start — a restart and a handoff both —
// so every id above the live high-water is free real estate on the far side,
// and that is exactly the set of ids stale metas hold (rangerhq-6bg7).
//
// Two anchors, and neither works alone:
//
//   - the LABEL. posse creates every workspace with --label
//     <instance tag><session name> (startPlanned, rangerhq-ouf9) and the
//     meta's filename is that name, so a workspace whose label is not one
//     this home would have written for the meta's name is not the meta's
//     workspace. Not conclusive on its own: renaming a workspace in herdr
//     breaks the label without changing whose workspace it is.
//   - the GENERATION. Within one server process an id is never re-issued
//     (measured, same probe). So when the meta's gen: is this server's, the
//     id cannot have been recycled, and a label mismatch can only be a
//     rename — the workspace is still ours, and calling it a stranger would
//     hide a live session from its own name.
//
// Across a generation boundary the two readings — renamed, or recycled to a
// stranger — leave identical evidence, and herdr offers no third anchor:
// `workspace get` carries no creation time, `api snapshot` no server pid or
// boot id, and terminal_id / the root pane's shell_pid are regenerated when
// a pane's terminal is rebuilt, so they call a legitimately restored
// workspace a stranger. The ambiguous case therefore reads as "not proven
// ours", which every caller answers by doing nothing to the file. An unknown
// generation — a meta written before the field, or a pass that cannot name
// its socket — is ambiguous in the same way and is never read as a match:
// the absent-socket arm the prune already takes, applied to the fence.
//
// An empty label is not evidence of a stranger. Positive evidence only: a
// herdr that stopped reporting labels would otherwise turn the entire fleet
// into strangers in one release, and unlabelled workspaces are not the ones
// posse's own creates hand out.
func (b *HerdrBackend) notOurWorkspace(m *HerdrMeta, label, gen string) string {
	// THE FENCE IS HERDR'S, because its second anchor is (ADR 0076 §5). A
	// seat id that is never re-issued cannot be a stranger's: Rex's are
	// UUIDs, so an id that answers is the seat the record meant, and the
	// generation Rex has none of is the generation it does not need. With
	// no fence to ask, the LABEL half must not be asked either — alone it
	// is exactly the reading this function's own doc rejects, a rename read
	// as a recycle, and here it would cost worse than a kept file: a live
	// session withheld from its own name for as long as its seat is
	// renamed, with nothing that can ever clear it.
	//
	// An occupant that DOES recycle ids needs a fence of its own and has to
	// say so here, in its own terms. None does today, and "" is the answer
	// that claims nothing: it says only that nothing here disproves the
	// record, which is all this predicate ever returns.
	if m.MuxName() != MuxHerdr {
		return ""
	}
	if label == "" || b.App.labelWearsName(label, m.Name) {
		return ""
	}
	if gen != "" && m.Gen == gen {
		return "" // same server generation: ids are not re-issued, so this is a rename
	}
	return fmt.Sprintf("workspace %s is labelled %q, not %q, and %s — herdr re-issues workspace ids across a server restart or handoff (rangerhq-6bg7)",
		m.Workspace, label, b.App.WorkspaceLabel(m.Name), genLabel(m.Gen, gen))
}

// genLabel says how much the fence knows, in the voice of a warning line.
func genLabel(metaGen, gen string) string {
	switch {
	case metaGen == "" || gen == "":
		return "which server generation issued that id is unrecorded"
	default:
		return "the id was issued by another generation of this herdr server"
	}
}

// idEvidence asks this herdr server about the workspace id m recorded and
// says what the answer proves about m's *session*. Both halves of the meta
// rule ask through here — the prune before it may delete a meta, and the
// create before it may overwrite one — because they used to disagree on the
// identical board (rangerhq-jeu2), and one predicate is what keeps them from
// drifting apart again. What the two callers DO with a refusal is not the
// same and cannot be: on the delete side "not proven dead" means keep the
// file, on the write side it means refuse, because there proceeding is what
// destroys the record.
//
//   - dead: herdr's own workspace_not_found. A workspace never changes its
//     id while it exists — the ids that survive a restart or a handoff are
//     the live ones, unchanged (rangerhq-6bg7) — so an id nothing holds is a
//     session that is gone, in this generation and any other.
//   - not dead: why says what the answer proved instead — alive and ours,
//     alive and a stranger's, or no answer at all. Silence is never death
//     (ADR 0011 §2).
func (b *HerdrBackend) idEvidence(m *HerdrMeta, srv MuxServer) (dead bool, why string) {
	if m.Workspace == "" {
		return false, "it names no workspace, and absence of a name is not death"
	}
	// A seat on another occupant is answered by that occupant's listing
	// (seatEvidence) rather than by herdr's per-id query, which is §4's and
	// would refuse this call outright.
	if m.MuxName() != MuxHerdr {
		return b.seatEvidence(m)
	}
	ws, found, err := b.workspaceGet(m.Workspace)
	if err != nil {
		return false, fmt.Sprintf("herdr did not answer for workspace %s (%v), and silence is not evidence", m.Workspace, err)
	}
	if !found {
		return true, ""
	}
	if stranger := b.notOurWorkspace(m, ws.Label, srv.Gen); stranger != "" {
		return false, stranger
	}
	return false, fmt.Sprintf("workspace %s is alive", m.Workspace)
}

// seatEvidence is idEvidence for a seat this backend's occupant is not herdr
// for: ADR 0076 §5's liveness rule, which is one listing and no fence.
//
//   - dead: the recorded session id is absent from a listing taken NOW. §5
//     earns that from the ids themselves — Rex's are UUIDs and are never
//     reused — so absence is not "an id nobody holds at the moment" the way
//     it would be on herdr's recycling allocator, and a present id is the
//     seat the record meant without anything further being asked
//     (notOurWorkspace carries why the fence is herdr's).
//   - not dead: a listing this occupant would not give, or one with nothing
//     in it. Silence is never death (ADR 0011 §2), and an empty listing is
//     the belt the prune wears on every occupant (emptyBoard).
//
// IT TAKES ITS OWN LISTING RATHER THAN THE CALLER'S. Both callers hold one —
// listSessions read it a moment ago, reclaim is re-proving under the lock —
// and that is exactly the snapshot rangerhq-9nso says may not be read as a
// fact about another store. herdr's half confirms by per-id query; §2's ten
// verbs have no per-id query, so the confirmation is a fresh List(). It is
// paid once per meta the listing is missing, which is the population the
// prune exists for and not the ordinary pass.
func (b *HerdrBackend) seatEvidence(m *HerdrMeta) (dead bool, why string) {
	mux := b.Mux()
	seats, err := mux.List()
	if err != nil {
		return false, fmt.Sprintf("%s did not answer for its seat listing (%v), and silence is not evidence", m.MuxName(), err)
	}
	if why := emptyBoard(mux.Server(), len(seats)); why != "" {
		return false, why
	}
	for _, s := range seats {
		if s.Session == m.Workspace {
			return false, fmt.Sprintf("seat %s is alive", m.Workspace)
		}
	}
	return true, ""
}

// The listing is a snapshot, and rangerhq-9nso is what happens when a
// snapshot is read as a fact about another store: three concurrent dispatch
// passes, each holding a workspace list taken before the others' workspaces
// existed, deleted each other's fresh metas — live sessions with running
// agents lost their identity, and with it the pane a prompting pass needs.
// So a prune must prove death, never infer it (ADR 0011 §2):
//
//   - (a) a meta younger than PruneGrace is never pruned. This is the whole
//     of the observed window, and it costs nothing: dispatch stamps
//     launched: before it types the command, so the race window is covered
//     by the file's own record.
//   - (d) absence is confirmed by asking herdr for that workspace by id,
//     now. A meta with no workspace recorded, or a query that errors, or a
//     workspace that answers: all keep the file. Only herdr saying
//     workspace_not_found is death.
//
// A meta with no launched: (written before the field, or a session created
// with no command) passes (a) — nothing on disk says it is young — and
// rests entirely on (d), which is the stronger guard anyway.
//
// (d) is asked through idEvidence, the predicate the create side asks too.
// A workspace that answers keeps the file whether it is ours or a stranger
// squatting a recycled id; the reason is carried out so the listing's
// warning can say which, since only one of the two is repairable.
func (b *HerdrBackend) prunable(m *HerdrMeta, srv MuxServer) (dead bool, why string) {
	if time.Since(m.Launched) < PruneGrace {
		return false, fmt.Sprintf("its meta is younger than the %s prune grace", PruneGrace)
	}
	return b.idEvidence(m, srv)
}

// sessionGone says whether THIS herdr server can prove the session named
// here is gone, and when it cannot, why not. It coins no liveness rule: it
// is the question ADR 0011 §2's prune already answers before it destroys a
// session's record, asked about a session NAME rather than about a meta —
// because ADR 0058's retire destroys that session's worktree on the same
// evidence, and a second liveness rule written beside this one is how the
// two ends of a reclaim drift apart (rangerhq-jeu2 is that bug, inside this
// file).
//
// Every reading that is not proof of death KEEPS the session alive for the
// caller: a herdr that did not answer, an empty board, a meta written
// against another socket or carrying no record at all, a workspace that
// answers — ours OR a stranger's on a recycled id. Silence is never death.
//
// The one place it goes past the prune is a name with NO META, which is most
// of the population this exists for: a kill removes the meta and leaves the
// tree standing (rangerhq-09o2), so the trees that strand are exactly the
// ones with no record left to ask about. There is no workspace id to query,
// so the evidence is this server's own listing — no row carries the name,
// and the board is not empty. ADR 0058 records that as an ASSUMPTION and
// names what would break it (a second posse home sharing one worktree root),
// because the prune's own (d) rests on the same premise: this box's herdr is
// the one that would know.
func (b *HerdrBackend) sessionGone(name string) (dead bool, why string) {
	if name == "" {
		return false, "it has no session name to ask about"
	}
	// The SLOT's listing, not herdr's raw one (ADR 0076 §5): this is the
	// liveness question, and liveness has one rule per occupant and not one
	// per multiplexer posse happens to know the verbs of. It reads the two
	// fields SeatInfo and HerdrWorkspace both carry — the session id and the
	// label — so herdr's answer is the same answer; what it adds on herdr is
	// `agent list`'s failure as a second way to get no listing at all, and
	// no listing keeps the tree, which is this function's own direction.
	srv := b.Mux().Server()
	wss, err := b.Mux().List()
	if err != nil {
		return false, fmt.Sprintf("%s did not answer for the seat list (%v), and silence is not evidence", srv.Name, err)
	}
	// The prune's own belt, and for the same reason: an empty listing looks
	// exactly like "everything died" and is also what a server that just
	// came up looks like (rangerhq-snd). Asked before the meta, because it
	// is a fact about the SERVER and holds whether or not a meta survives.
	if why := emptyBoard(srv, len(wss)); why != "" {
		return false, why
	}
	m, ok := b.readMeta(name)
	if !ok {
		for _, ws := range wss {
			// labelWearsName and not WorkspaceLabel, deliberately over-
			// inclusive: its doc warns that the bare-name arm can read
			// another instance's untagged namesake as ours, and here that
			// costs a standing directory, where the harm it warns about
			// (ranger-base-rcwx) was a create and a relaunch being blocked.
			// Any row wearing this name, however spelled, keeps the tree.
			if b.App.labelWearsName(ws.Label, name) {
				return false, fmt.Sprintf("workspace %s is listed under this name with no meta of its own", ws.Session)
			}
		}
		return true, ""
	}
	if m.Unreadable {
		// listSessions' own reading of these bytes: not a session already
		// gone, but a name this pass cannot answer for (ranger-base-82e40).
		return false, "its meta carries no readable record, and unreadable is not gone"
	}
	for _, ws := range wss {
		if ws.Session == m.Workspace {
			if stranger := b.notOurWorkspace(m, ws.Label, srv.Gen); stranger != "" {
				return false, stranger
			}
			return false, fmt.Sprintf("workspace %s is alive", m.Workspace)
		}
	}
	if why := cannotAnswerFor(m, srv); why != "" {
		return false, why
	}
	return b.prunable(m, srv)
}

// reclaim is the unlink itself: the only line in posse that destroys a
// session's record on inference rather than on the operator's word.
//
// prunable() proving death is necessary and is not sufficient, because
// proof and act were two steps over a file another actor writes. Between
// them a create for the SAME name — a launcher's, or a `posse new` that
// took no lock — can legitimately pass mustNotOrphan (the old workspace
// really is dead) and writeMeta a fresh meta at this very path. The Remove
// then deletes the NEW record: a live session loses its identity, which is
// the rangerhq-9nso damage shape reached through the write/delete
// interleave instead of two deletes. The window is milliseconds, and
// CWE-367's own note applies — a narrow race is worse to debug, not safer.
//
// So the act is taken under the launcher lock ADR 0011 §1 already built,
// and the check is taken again INSIDE it. Both halves matter: locking the
// unlink alone would still act on evidence read before the lock, which is
// the same race one step over. Under the lock a create for this name is
// either finished (and the re-read sees its meta, which is young and names
// a live workspace, so prunable spares it) or has not begun (CreateSession
// takes the same lock, underLaunchLock).
//
// A contended lock is answered by sparing the file, never by waiting and
// never by acting: a held lock means a launcher is running, a listing must
// not block behind it (the cockpit reads this on its select loop), and the
// next quiet pass prunes. That answer also makes nesting safe by
// construction — flock is per open file description, so a pass that already
// holds the lock cannot take it again, and its own listings spare every
// meta rather than deadlocking. Nothing is lost: a kept meta is taken back
// by the next read, and the prune is the half of the meta rule whose
// refusal costs a file (prunable, mustNotOrphan).
//
// It returns why the file was kept, "" when it was pruned — or when the
// re-read finds nothing there at all, which is not a sparing: somebody else
// already did the delete this pass had proved.
func (b *HerdrBackend) reclaim(name string, srv MuxServer) string {
	lock, why := tryLockLaunches(b.App)
	if lock == nil {
		// The reason is carried, not fixed: a lock this pass could not even
		// open is not a launcher holding it, and a sparing that says so is
		// the difference between a quiet pass and a broken box
		// (ranger-base-zppcv). The lock is still named, because the sparing
		// is read as a lock answer whichever of the four it was.
		return "the launch lock was not taken (" + why + "), so the unlink is not taken now (ADR 0011 §1, rangerhq-3a5t) — the next quiet pass prunes it"
	}
	defer lock.Release()
	// The whole check again, on the file as it is now. The listing-shaped
	// arm (emptyBoard) is deliberately not re-asked: it is a fact about the
	// snapshot this pass holds, already answered above, and re-asking it
	// would mean a second `workspace list` inside the lock to learn nothing
	// about THIS meta. What can have changed under a concurrent create is
	// the FILE, and every arm below reads it.
	m, ok := b.readMeta(name)
	if !ok {
		return ""
	}
	if m.Workspace == "" {
		return "it now names no workspace: a relaunch left its recipe here while this pass was proving the old workspace dead"
	}
	if why := cannotAnswerFor(m, srv); why != "" {
		return why
	}
	if dead, why := b.prunable(m, srv); !dead {
		return why
	}
	// ADR 0080 D10, and it goes HERE and nowhere else in this function: the
	// record is the only thing that names the seat's id, so a pass that
	// unlinks first has nothing left to destroy with, and one that destroys
	// before the re-proof destroys on evidence read outside the lock.
	if why := b.destroyRecordedSeat(m); why != "" {
		return why
	}
	os.Remove(b.metaPath(name)) // workspace died — stale meta
	return ""
}

// destroyRecordedSeat is ADR 0080 D10: on an occupant that is not herdr, a
// seat this pass has PROVEN dead is destroyed and not only forgotten. It
// returns "" when the seat is gone — destroyed now, or already unknown to
// the server — and the reason to keep the record otherwise.
//
// WHAT IS LEAKING WITHOUT IT. On Rex a seat ends by its block closing, and
// the session then stays on the server holding no terminal block
// (MEASURED 2026-10-31, ADR 0076's §5 correction). The occupant's List()
// drops it, so §5 reads it as dead and the prune unlinks the record — and
// the session is still there, still counted toward the server's
// `--max-sessions` (64 by default), a cap SHARED by every posse home on
// that server (ADR 0080 D2). MEASURED 2026-11-06 on a scratch server at
// `--max-sessions 3`: three sessions whose programs had exited, each listing
// zero blocks, filled the cap, the fourth `rex new` was refused `409
// conflict`, and one `rex kill` of a husk freed the slot
// (docs/notes.d/ranger-base-43mxx.md). Every landed seat costs a slot
// forever, and when they run out every home's Create fails.
//
// HERDR NEEDS NOTHING HERE, which is why the first line is the gate and not
// an optimisation: a dead herdr workspace is gone, so there is no husk to
// destroy, and `workspace close` on an id herdr has recycled would close a
// STRANGER's workspace. The meta's own name is read rather than the live
// occupant's because the record is what aims the call — and by here
// cannotAnswerFor has already refused every record whose mux or server is
// not this pass's, so the two agree.
//
// A FAILED DESTROY KEEPS THE RECORD. That is the direction D10 names and it
// is the only recoverable one: the record is the only thing that names this
// id, so unlinking after a destroy that did not land strands the session
// with nothing left to address it by — the leak, made permanent. Keeping it
// costs one file and one warning line, and the next pass proves the same
// death and retries. The one refusal that is not a failure is the server
// saying it does not know the id, which is positive evidence that the
// destroy has already happened (MuxCloseGone) — an occupant that cannot
// read its own refusal gets the keep, because "not available" is never "no".
func (b *HerdrBackend) destroyRecordedSeat(m *HerdrMeta) string {
	if m.MuxName() == MuxHerdr {
		return ""
	}
	mux := b.Mux()
	err := mux.Close(m.Seat())
	if err == nil {
		return ""
	}
	if gone, ok := mux.(MuxCloseGone); ok && gone.CloseSaysGone(err) {
		return ""
	}
	return fmt.Sprintf("%s refused to destroy seat %s (%v), and its record is the only thing that names that id — kept, and the next pass retries the destroy (ADR 0080 D10)",
		m.MuxName(), m.Workspace, err)
}

// backfillServer records which herdr server — and which generation of it —
// a meta belongs to, the moment this pass finds its workspace live: holding
// the workspace is the proof the meta file never carried. Without it a meta
// written before `socket:` existed is refused forever (it is never pruned,
// and every listing repeats the refusal) until its session is recreated one
// at a time — so the guard above and this are one fix, not two
// (rangerhq-8fq). `gen:` is the same story one field later: every meta
// written before it exists carries none, and a restart or handoff makes even
// a stamped one stale.
//
// Only a pass that knows a concrete socket can stamp one, and since
// rangerhq-y4z that is every pass with a $HOME: SocketID() resolves the
// default server to its own path rather than to "", so a session created
// outside a herdr pane is stamped like any other and the backfill works on
// the default board — where before it could never fire, leaving those metas
// unstamped and so unprunable forever. SocketID() == "" now means the socket
// cannot be named at all, and a pass that cannot name its server must not
// claim a meta for it.
//
// The generation is stamped only on POSITIVE identity — the workspace this
// server holds under that id wears the meta's own name as its label. The
// weaker readings notOurWorkspace tolerates (an unlabelled workspace: no
// evidence either way) must not stamp, because a forged fence is worse than
// an absent one: it would make the next generation trust a recycled id.
// Best effort, like the socket half: a listing must never fail over a
// bookkeeping write.
//
// `mux:` is deliberately NOT backfilled, and there is nothing to backfill:
// a record with no key reads as herdr (MuxName) and every record written
// before the key existed is herdr's, so the absent key is already the right
// answer. Stamping it would rewrite the whole fleet's records to say what
// they already say — and writeMeta would drop the line anyway, since herdr
// is the one name it never writes.
func (b *HerdrBackend) backfillServer(m *HerdrMeta, label string, srv MuxServer) {
	stampSock := m.Socket == "" && srv.Addr != ""
	stampGen := srv.Gen != "" && m.Gen != srv.Gen && label == m.Name
	if !stampSock && !stampGen {
		return
	}
	if stampSock {
		m.Socket = srv.Addr
	}
	if stampGen {
		m.Gen = srv.Gen
	}
	_ = b.writeMeta(m)
}

// socketLabel names a socket in a refusal. "" is no longer "the default
// socket" — since rangerhq-y4z that server has a path like any other — so it
// is the one case left where nothing can be named: a pass with no $HOME, or
// (through cannotAnswerFor's mismatch arm, which "" never reaches) a meta
// from before the field.
func socketLabel(sock string) string {
	if sock == "" {
		return "a socket posse cannot name"
	}
	return sock
}

func sortHerdrSessions(s []HerdrSession) {
	for i := 1; i < len(s); i++ {
		for j := i; j > 0 && s[j].Name < s[j-1].Name; j-- {
			s[j], s[j-1] = s[j-1], s[j]
		}
	}
}

// Resolve finds one session by name: posse-created first (meta file), then
// foreign workspaces by label. Ambiguous foreign labels are an error.
func (b *HerdrBackend) Resolve(name string) (*HerdrSession, error) {
	sessions, err := b.Sessions()
	if err != nil {
		return nil, err
	}
	var found *HerdrSession
	for i := range sessions {
		if sessions[i].Name != name {
			continue
		}
		if !sessions[i].Foreign {
			return &sessions[i], nil
		}
		if found != nil {
			return nil, Die("label '%s' matches several herdr workspaces (%s, %s) — rename one in herdr", name, found.WorkspaceID, sessions[i].WorkspaceID)
		}
		found = &sessions[i]
	}
	if found == nil {
		return nil, Die("no such session: %s", name)
	}
	return found, nil
}

func (b *HerdrBackend) HasSession(name string) bool {
	s, err := b.Resolve(name)
	return err == nil && s != nil
}

// mustNotOrphan is rangerhq-9nso's rule applied to the destructive *write*
// beside the destructive delete it hardened. HasSession answers out of
// Sessions(), and a meta whose workspace is missing from that listing
// snapshot is deliberately left OUT of the listing — spared, but invisible
// (9nso's own scope note). So a racing pass reads "no such session",
// creates a SECOND workspace under the same label, and writeMeta()s over
// the only record of the first: nothing on disk names that workspace any
// more, posse can no longer address it by name, it shows up as a foreign row,
// and the pane a prompting pass needs is gone while its agent keeps
// running. state/ is outside git, so the overwrite is exactly as
// unrecoverable as the os.Remove 9nso closed (rangerhq-cpeh).
//
// Same fact, same evidence, asked the same way: a per-id query answered
// now, never a listing. Only herdr's own workspace_not_found makes a name's
// meta free real estate. A workspace that answers is a live session and
// refuses the create. A query that errors is silence, and inferring death
// from silence is the move ADR 0011 §2 forbids on the delete side — so it
// refuses too, which is also the recoverable direction: a refused create is
// an error message, an overwrite is a lost session.
//
// The prune's 5m grace (guard (a)) is deliberately NOT applied here. It
// exists because absence from a listing is weak evidence about a young
// workspace; this asks herdr directly, so a session whose workspace really
// did die a minute ago may be recreated under its name at once, as always.
//
// The launch lock (rangerhq-tzdf, ADR 0011 §1) closes this window for two
// dispatch passes, which re-read a fresh listing inside the lock, and since
// rangerhq-3a5t for an operator's `posse new` too: CreateSession takes the
// same lock around this check and the writeMeta it authorizes, so the
// unlocked create the paragraph above used to name is gone, and so is the
// prune racing it from the other side (reclaim). It is still a
// serialization and not a guard on the write itself — the guard is here.
func (b *HerdrBackend) mustNotOrphan(name string) error {
	m, ok := b.readMeta(name)
	if !ok || m.Workspace == "" {
		return nil // no record, or one naming no workspace: nothing to orphan
	}
	// Same evidence, asked the same way — which means asked of the same
	// server. The prune reaches its per-id query only behind the socket
	// guards, and prunable()'s own comment says it is "called only after the
	// socket guards above have established that this server is the one that
	// would know". Without them here the create asked whatever herdr posse
	// happens to be pointed at now about a workspace the meta may say
	// plainly belongs to another server, and read that server's truthful
	// not_found as free real estate: on the identical board the prune kept
	// the file and the create overwrote it one line later, destroying the
	// only record of a session alive elsewhere (rangerhq-jeu2).
	//
	// The listing is not read at all, and that is the point: whether this
	// workspace is in it is the snapshot read as a fact about another store,
	// which is the whole of ADR 0011 §2. A name with no meta, or one naming
	// no workspace, has already returned above, so the ordinary create still
	// pays nothing beyond the per-id query below.
	//
	// ONE arm of the prune's is deliberately not taken here, because a
	// refusal costs the two halves different things and only this half can
	// lose a name. It used to be two.
	//
	// The unstamped meta was the other, and rangerhq-y4z closed it. While
	// SocketID() read $HERDR_SOCKET_PATH raw, `posse` from a plain terminal
	// wrote AND read metas recording "", so refusing one here would have cost
	// every name on the default board: a dead session's name could never be
	// reused without deleting its meta by hand, which is the operator's own
	// ordinary path. That was the whole reason the arm was skipped, and it
	// was skipped at the price of the one board where the create still could
	// not tell "same server" from "no idea" — a pre-field legacy meta whose
	// workspace is alive on a NON-default herdr, asked from the default one.
	// SocketID() now resolves, every create stamps a concrete path, and
	// socket: "" means only "written before the field existed". So the arm is
	// taken, inside cannotAnswerFor where both halves ask it, and the two
	// halves are one predicate again.
	//
	// An EMPTY listing is the same trade one bead later (rangerhq-7dn4), and
	// it bites harder. It only ever changes the answer when the sockets
	// MATCH — a mismatch is already refused on the line below, and every
	// unstamped/named combination is a mismatch — so the board it governs is
	// the one where the meta names this very socket, i.e. where the socket
	// evidence says this server IS the one that would know. Refusing there
	// costs the name for as long as the board is empty, which is precisely
	// the board the last session on it leaves behind, and it costs relaunch
	// fleet-wide after a herdr restart, because a restart empties the listing
	// for every meta at once. See emptyBoard for why the reading it protects
	// against ("a server that just came up") does not survive its own
	// evidence: herdr restores workspaces across a restart.
	//
	// Dropping it takes the listing call with it. Nothing else here read the
	// listing, and its failure branch was a weaker copy of the per-id query
	// below: if herdr will not answer, the query errors too, and silence on
	// the write side is already a refusal.
	srv := b.Mux().Server()
	if why := cannotAnswerFor(m, srv); why != "" {
		return Die("session '%s' has a meta naming workspace %s and %s — refusing to overwrite the only record of a session that may be alive on another herdr; the prune keeps this same file for the same reason (rangerhq-8fq). Point posse at the herdr that holds it, or remove %s by hand.", name, m.Workspace, why, b.metaPath(name))
	}
	// The per-id query, through the predicate the prune asks — including its
	// identity arm. An id that answers alive is not this session unless the
	// workspace wearing it is (rangerhq-yt1p): herdr re-issues ids across a
	// restart and a handoff, so a stranger's workspace can answer for the id
	// this meta records. That answer proves nothing about the session, and
	// "proves nothing" on the write side is a refusal — the same board where
	// the prune keeps the file (rangerhq-jeu2).
	//
	// It refuses rather than repairing the meta onto the label-matched
	// workspace. A repair is only ever right when the session is alive under
	// a different id, and a workspace does not change its id while it
	// exists; the operator's post-flight repair (NOTES) stays a deliberate,
	// visible act, and a refusal costs a retry where a wrong repair would
	// point the name at a workspace nobody proved was the session's.
	dead, why := b.idEvidence(m, srv)
	if dead {
		return nil
	}
	return Die("session '%s' has a session meta and %s — refusing to overwrite the only record of a session that may still be alive (try: posse attach %s, or posse list; if it really is stale, remove %s by hand)",
		name, why, name, b.metaPath(name))
}

// nameSyntax is nameFree's first guard on its own, so a create can ask it
// before it takes the launcher lock: it reads no state, which is exactly
// what makes it safe to ask outside the serialization the other two need.
func nameSyntax(name string) error {
	if !ValidName(name) {
		return Die("bad session name '%s' (letters, digits, - and _; may not start with -)", name)
	}
	return nil
}

// nameFree is the trio of guards every create passes: a usable name, no
// live session already wearing it, and no meta this create would orphan.
// Relaunch runs it too — after its kill, which is the only moment the name
// is free — so the guards live here rather than inside CreateSession.
func (b *HerdrBackend) nameFree(name string) error {
	if err := nameSyntax(name); err != nil {
		return err
	}
	if err := b.nameNotTaken(name); err != nil {
		return err
	}
	return b.mustNotOrphan(name)
}

// nameNotTaken is the middle guard: is there already a session, or a herdr
// workspace, that this create would collide with?
//
// It asks about the LABEL this create would write, not about every string
// that answers to <name> (ranger-base-rcwx). HasSession — which this used
// to be — answers out of Resolve, and Resolve addresses a FOREIGN row by
// its displayed label, which is the whole label, tag and all. That is right
// for addressing and wrong for a create: under `instance:` a foreign
// workspace labelled bare `smoke` cannot be in the way of a create this
// home labels `work/smoke`, and refusing over it put the collision
// rangerhq-ouf9 exists to remove back on the one ordering the fleet has —
// the tagged home meeting an UNTAGGED one's bare row. It also refused the
// symmetric case in only one direction: the untagged home met `work/smoke`
// and created happily.
//
// So the question is asked as WorkspaceLabel asks it, on this home's own
// rendering, and the answers line up with what herdr will actually hold:
//
//   - one of OUR sessions under this name — the ordinary "already exists";
//   - a foreign row wearing the exact label this create would write — two
//     homes sharing a tag, or a row of ours whose meta is gone. Today that
//     one slipped through (its displayed name is `<tag>/<name>`, which is
//     not <name>, so Resolve never matched it) and herdr took two
//     workspaces under one label.
//
// The refusal names the collider by its DISPLAYED name, because that is
// what `posse list` prints and what `posse attach` resolves: for a foreign
// row under a tag the two differ from the session name, and pointing the
// operator at the bare name would resolve to nothing.
func (b *HerdrBackend) nameNotTaken(name string) error {
	// A listing this pass cannot read decides nothing here — as before,
	// when Sessions() errors the create goes on to mustNotOrphan, whose
	// per-id query is the guard on the destructive half, and to a herdr
	// call that will fail loudly on its own.
	sessions, err := b.Sessions()
	if err != nil {
		return nil
	}
	label := b.App.WorkspaceLabel(name)
	for _, s := range sessions {
		taken := (!s.Foreign && s.Name == name) || (s.Foreign && s.Name == label)
		if taken {
			return Die("session '%s' already exists (try: posse attach %s)", name, s.Name)
		}
	}
	return nil
}

// launchPlan is everything a launch resolves before herdr is touched: the
// command line to type, the environment to inject, and the meta fields that
// describe what was resolved. Splitting it out is what lets a caller about
// to destroy something prove the replacement is buildable BEFORE the
// destructive step, and then build it from the very plan it verified —
// relaunch's kill-before-recreate lost sessions to a recreate that could
// never have succeeded (rangerhq-v52t).
type launchPlan struct {
	Dir      string
	Repo     string // main checkout Dir is a session worktree of ("" = Dir is the checkout)
	Branch   string // the session branch to merge back ("" = nothing to merge)
	Cmd      string
	Emoji    string
	Envs     []string
	Vars     []EnvVar
	Runtime  string
	Tier     string
	Model    string // the exact model id this launch rendered ("" = the tier's own; ADR 0053)
	Cage     string
	Sockets  string
	Degraded string
	// ADR 0052 D3, both "" on an ordinary launch: how L3 was realized
	// ("redirect" = the per-session hooks dir the env aims git at) and the
	// employer's hooks dir it forwards into.
	HooksMode    string
	ManagedHooks string
}

// planLaunch resolves a launch and refuses it: persona, runtime, tier, cage,
// parity, skills, seatbelt, gates, env sets, working directory. Every
// refusal a launch can raise for reasons that are knowable in advance is
// raised here. Its side effects are the renders a launch always redoes
// (gates, skills, seatbelt profiles, the memory dir) — idempotent by
// design, so planning twice costs nothing and changes nothing.
//
// It used to say "without touching herdr", and that sentence is amended
// rather than defended (ranger-base-d8riq). ADR 0013 §1's launch row is a
// question only herdr can answer — does it have a detection manifest for
// this runtime's argv0 — and the property the ADR sets is "refused before a
// pane or a claim exists", which is this function and not the create below
// it: RelaunchSession plans before it kills, so a refusal raised from
// createSession would arrive on the far side of the kill.
//
// What the old sentence was really promising is still true, and is the
// standard any future reading here has to meet: nothing planLaunch asks of
// herdr CREATES anything, none of it is destructive, and a herdr that cannot
// be asked at all decides nothing (ReadDetection's UNKNOWN). The calls it
// makes are `agent explain` over an empty temp file — read-only, 0.00-0.04s,
// MEASURED 2026-09-28 on herdr 0.9.1 — and, on a runtime that declares
// `detection: reported` and that herdr has no manifest for, `pane
// report-agent --help` (ranger-base-rx7l7). A `--help` and not a report: a
// real report would LABEL a pane posse does not own, and the exit code is the
// whole answer, so nothing here parses herdr's text either.
func (b *HerdrBackend) planLaunch(o NewSessionOpts) (*launchPlan, error) {
	a := b.App

	// Every line this function says goes to warn/warnw, never to b.warn or
	// to os.Stderr: on a dispatch launch o.Warn is the launcher's own
	// stream and the process's stderr is /dev/null (NewSessionOpts.Warn,
	// ranger-base-lcode). Resolved once, above the first of them.
	warnw := b.warnWriterFor(o.Warn)
	warn := func(format string, args ...any) { fmt.Fprintf(warnw, format, args...) }

	// ADR 0053 D1, first because it is pure: an exact model with a missing
	// companion, or an id posse cannot render as one token, is a refusal
	// that reads no state at all. Asking it here — above the load guard,
	// the worktree, the gates and the skills render — is what makes "refuse
	// before a workspace or session record exists" true by construction on
	// every launch path rather than on the one the flag is typed at.
	if err := CheckExactModel(o); err != nil {
		return nil, err
	}

	// The load guard (ranger-base-innx) is first, before this function's
	// renders and before anything is asserted about the home, because the
	// question it answers — can this box still fork? — decides whether the
	// rest is worth doing. Every launch path funnels through here: `posse
	// new`, a recipe, a cockpit key, dispatch, and relaunch, which plans
	// before it kills (rangerhq-v52t) and so refuses with the old session
	// still alive rather than losing it to a box that cannot start the
	// replacement.
	//
	// It applies to the FLEET, never to the crew (ranger-base-jfe5z,
	// operator ruling 2026-09-04): the guard exists so an unattended loop
	// cannot pile work onto a box that can no longer fork, and it has no
	// standing to overrule an operator who typed one command having seen
	// the box himself. o.ByHand is that fact, carried down the launch path
	// from the four entry points a human types at. The reading is still
	// TAKEN on both arms — silence would trade one bad behaviour for
	// another — so an interactive launch prints the same witness and the
	// same culprits as a WARNING and proceeds, marking nothing degraded.
	// The refusal below is what a dispatch pass, its refills and the pulse
	// still get, unchanged; `load_guard: 0` still turns the whole thing off.
	// Its advice half is LoadGuardEscape, which names the re-promote that
	// knob needs on a home whose config.yaml a manifest attests
	// (ranger-base-6s00n) — the fleet ceiling is a legitimate config change,
	// but on a promoted home an unattested one refuses every later dispatch.
	if why := a.LoadHigh(warnw); why != "" {
		if o.ByHand {
			warn("posse: %s — launching %s anyway: this guard holds the FLEET back, not a launch you typed (ranger-base-jfe5z)%s\n",
				why, o.Name, a.LoadCulpritLine())
		} else {
			return nil, Die("%s — refusing to launch %s into a saturated box; wait for it to drain, or %s%s",
				why, o.Name, a.LoadGuardEscape(), a.LoadCulpritLine())
		}
	}
	a.TightenEnvPerms(warnw)    // every launch re-asserts 700/600 on envs/
	a.TightenSecretPerms(warnw) // and on secrets/, which no launch reads

	// The instance tag is checked here, with the other refusals that are
	// knowable before anything is touched (rangerhq-ouf9). It gates every
	// create because every create plans first — `posse new`, a recipe, a
	// cockpit key, dispatch, and relaunch, which plans before it kills. A
	// tag posse cannot render is refused rather than ignored: ignoring it
	// would put this home's sessions back under the bare labels the key was
	// set to move them off, on the one server another instance is watching.
	if _, err := a.Instance(); err != nil {
		return nil, err
	}
	// And the other key that names a server rather than configuring one:
	// which multiplexer holds this instance's seats (ADR 0076 §6). A value
	// that is neither occupant is refused here for the instance tag's exact
	// reason — the fallback is herdr, so an instance that believed it was on
	// Rex would open a herdr workspace and stamp the record with whatever
	// the backend really is. Every create plans first, so this gates them
	// all; the read paths treat the same value as herdr and keep working
	// (App.MultiplexerName).
	if _, err := a.Multiplexer(); err != nil {
		return nil, err
	}

	// ADR 0015 §3, the launch verify: the promoted constitution is hashed
	// against its manifest before anything is launched with it. A DISPATCHED
	// session refuses — nobody is watching that launch, and the fix is one
	// operator command (`posse promote`), so fail-closed is cheap. An
	// interactive launch warns DEGRADED and proceeds: the operator IS the
	// oversight there, and refusing to open a session is how they would fix
	// it. `envs/` is not in the promoted set and never reaches this check
	// (§7): a hand-edited env set is a supported live path, not a mismatch.
	// No manifest = nothing was ever promoted here = nothing to check, which
	// is what keeps every pre-0015 home launching.
	if v := a.VerifyPromoted(); !v.OK() {
		// …and on a single-tree home that one command is not available:
		// `posse promote` refuses a source and a home that are the same
		// tree, so both sentences below prescribe the one thing that cannot
		// help (ranger-base-qnn6j). The hint is empty on every home promote
		// can serve, so it appends unconditionally.
		fix := a.SingleTreeRefreshFor(v)
		if fix != "" {
			fix = "\n  " + fix
		}
		if o.Bead != "" {
			return nil, constitutionRefusal{Die("%s\n  dispatch refuses to launch on a constitution nobody promoted (ADR 0015 §3)\n"+
				"  the operator clears it with: posse promote%s", v.Line(), fix)}
		}
		warn("posse: DEGRADED — %s (ADR 0015 §3; clear it with `posse promote`)%s\n", v.Line(), fix)
	}

	dir := o.Dir
	if dir == "" {
		dir = a.CfgGet("default_dir", os.Getenv("HOME"))
	}
	dir = ExpandTilde(dir)
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		return nil, Die("directory not found: %s", dir)
	}

	// The session's own tree, before anything else reads `dir`: the gates,
	// the hooks, the parity probe, the skills render, the seatbelt profile
	// and claude's directory trust are all path-scoped, and every one of
	// them must name the tree the persona will actually work in
	// (rangerhq-09o2). Doing this first is what makes that true by
	// construction rather than by nine remembered call sites.
	repo, branch := "", ""
	var tree *SessionTree
	if o.Worktree {
		t, err := a.EnsureSessionTree(dir, o.Name, warnw)
		if err != nil {
			return nil, err
		}
		if t != nil {
			tree = t
			dir, repo, branch = t.Path, t.Repo, t.Branch
			// The branch's own copy of `bead:` (worktree.go beadKey): the
			// meta below carries the same pointer and is removed by every
			// kill, and the landing sweep has to find a tree whose session
			// is already gone (ranger-base-nurl). Best effort — a launch
			// must not fail because a git config write did not.
			if err := recordBead(t.Repo, t.Branch, o.Bead); err != nil {
				warn("posse: %s not stamped with bead %s (%v) — a later pass cannot tell what it is holding\n", t.Branch, o.Bead, err)
			}
		}
	}

	emoji := o.Emoji
	if emoji == "" {
		emoji = a.EmojiFor(o.Name)
	}

	// The persona-less session's own line. On a persona launch the o.Agent
	// branch below overwrites it with the render, and that overwrite is why
	// the flag boundary refuses the pair rather than arriving here with two
	// launches named and one openable (CheckCmdAgent, ranger-base-k2olp).
	cmd := o.Cmd
	var ag *AgentFile
	var rt *Runtime
	caged := false // the session really runs inside the L4 cage (ADR 0002 §3)
	// PrepareSessionHead ran where the tier was resolved (ranger-base-pe5g5).
	headPrepared := false
	// ADR 0052 D2: the session hooks dir a managed repo's L3 was rendered
	// into, "" when this launch has none. Declared here because the render
	// happens with the other L3 work and the env that aims git at it is
	// assembled with the rest of the launch vars, far below.
	hooksRedirectDir := ""
	// ADR 0052 D3: what the render just built, handed to the probe that
	// judges this launch. nil for every launch that rendered nothing, which
	// is the probe reading git's own dispatch path as it always has.
	var hooksProbe *l3Redirect
	managedHooksPath := ""
	runtime, tier, gatesDir, cage, degraded := "", "", "", "", ""
	if o.Agent != "" {
		var err error
		if ag, err = a.LoadAgent(o.Agent); err != nil {
			return nil, err
		}
		if err := ag.EnsureMemoryDir(); err != nil {
			return nil, err
		}
	}

	// Env sets: explicit ones (--env-file, recipe env_files) always; the
	// persona's own `envs:` list on top for persona sessions; config
	// default_env only for a session without a persona. The rule itself
	// lives in LaunchEnvSets (envs.go) because the ADR 0019 seam selects
	// the same sets by the same rule when it reads the session credential
	// this launch is about to export (ADR 0039 D3d as amended) — two copies
	// would drift silently.
	//
	// Computed HERE, at the first line where both inputs are final, because
	// the availability preflight a few lines down is handed this same list:
	// the catalog it reads is read with the mint of the sets THIS launch
	// realizes (ADR 0039 D3d as amended, item 3), and the `vars` loop far
	// below exports the values out of those same sets. NAMES only — the
	// values are read where they are used, by `vars` for the launch and by
	// the seam at the moment of the probe.
	envs := a.LaunchEnvSets(o.Envs, ag)

	if o.Agent != "" {
		var err error
		// Runtime: CLI/recipe override > PID runtime: > config default >
		// claude. The PID's own command: applies only on its own runtime.
		own := a.ResolveRuntime("", ag)
		runtime = a.ResolveRuntime(o.Runtime, ag)
		rt, err = a.LoadRuntime(runtime)
		if err != nil {
			return nil, err
		}
		// ADR 0053 D1's last precondition — "the selected runtime must declare
		// a model flag" — has no refusal here on purpose (ranger-base-uih37,
		// escaped from ranger-base-1oyio): no loadable runtime can reach this
		// line with an empty ModelFlag. A file runtime defaults to
		// "--model %s" and is only overwritten by a non-empty model_flag: key
		// (LoadRuntime/overlayBuiltin, runtime.go), and all three built-ins
		// declare one. A guard that no fixture can trip cannot be pinned, so
		// it stayed dead code with a false safety net; ExactModelText's own
		// `rt.ModelFlag == ""` check (runtime.go) is what actually stands
		// between an empty flag and a garbled launch line if that ever
		// changes. ADR 0053's Verification bullet is amended to match.
		tier = a.ResolveTier(o.Tier, ag)
		if !ValidTier(tier) {
			return nil, Die("unknown tier %q (strong | standard | fast)", tier)
		}
		// Availability preflight (rangerhq-oay, modelavail.go): the tier is
		// resolved, so the model id it names is known — ask whether this
		// account can actually run it, and SAY so when it cannot. Loud,
		// never silent, never a refusal of its own, and since ADR 0003 §3
		// never a substitution either: the pair below this call is the pair
		// resolved above it, always. `runtime` and `tier` are read-only from
		// here down, which is what "availability never chooses a
		// replacement" amounts to at this line.
		//
		// It still runs BEFORE the parity check, and now for a simpler
		// reason than it used to have: the wall and the PID's `tier_floor:`
		// rule on the asked-for pair because that is the only pair a launch
		// can open on.
		//
		// ADR 0053 D3 is the one exception, and it is above the call rather
		// than inside it: an exact-model launch is not running the tier's
		// model, so a verdict about the tier's model would describe a launch
		// nobody made. The line printed instead says what is being asked
		// and of whom: the provider, about the exact id, rather than the
		// catalog about the tier's.
		if o.Model != "" {
			warn("posse: %s\n", ExactModelLine(o.Name, runtime, tier, o.Model, rt))
		} else if line := a.TierPreflightFrom(envs, o.Agent, runtime, tier, warnw).Line; line != "" {
			// UNKNOWN or unavailable, and both launch the asked-for id and
			// say so (ADR 0039 D3c, ADR 0003 §3). The line is the whole
			// bound on the risk, and it is now the whole product of the
			// preflight: nothing here writes it to the meta, because a mark
			// that outlives the launch is a claim about a session, and the
			// only claim posse keeps about a session's pair is `runtime:`
			// and `tier:` — what it really opened on.
			warn("posse: %s\n", line)
		}
		// ADR 0013 §2 layer 2 (ranger-base-a9y9, escaped as ranger-base-9r33):
		// a first-run dialog whose DEFAULT ACTION MUTATES THE MACHINE is a
		// launch REFUSE until the operator's own config silences it. Asked
		// HERE for one reason since ADR 0003 §3, where it used to have two:
		// it is above every render below, so a refused launch cuts no
		// worktree, writes no gates and seeds no trust. The second reason
		// was that the availability preflight above could still have moved
		// `rt`, making this the first line where it named the runtime the
		// session would really open on. Nothing moves it now (see the note
		// on that call), so `rt` has been that runtime since it was loaded,
		// and this position buys only the ordering.
		//
		// The dispatched/interactive split is ADR 0015 §3's, twelve lines up,
		// and here it is not merely the same shape: the operator's remedy for
		// codex's update menu is to ANSWER it, in their own codex session, and
		// a posse that refused to open one would have walled off the only way
		// to clear its own refusal. So a launch nobody is watching refuses,
		// and the operator's own is told what it is about to open on and left
		// to decide — which is also the escape hatch, and the reason there is
		// no config key for one.
		//
		// Dispatch does not normally reach this arm: launchSession refuses
		// above the claim, because by the time a launch is being planned the
		// argv path has already taken the bead (dispatch.go). This is the
		// backstop for every other path that carries a bead — the cockpit's
		// `d` on a session it must create, a recipe, a relaunch.
		if line := DangerLine(rt); line != "" {
			if o.Bead != "" {
				return nil, DangerRefusal(rt, line)
			}
			warn("posse: DEGRADED — %s launch opens on %s; an interactive launch proceeds because answering that screen is what you would open a session to do (ADR 0013 §2)\n", rt.Name, line)
		}
		// ADR 0076 D1, beside the danger refusal and with the same
		// asymmetry: on a `multiplexer: rex` instance, a runtime that does
		// not write its own OSC 7501 record cannot be read there at all, so
		// a seat of it is refused before one is opened.
		//
		// IT IS READ OFF THE RUNTIME TABLE AND NEVER OFF A LAUNCH. One of
		// the two runtimes refused today is `prompt: argv`, where the work
		// prompt rides the launch line — so a try-and-see refusal would
		// arrive after a claim, a worktree and a live billed turn, which is
		// what ADR 0013 §1 rule 3 forbids. confirmReports' wait after the
		// launch is the confirmation of this declaration, not its substitute.
		//
		// This is the backstop for every bead-carrying path that is not the
		// dispatch loop — a cockpit `d` on a session it must create, a
		// recipe, a recreate — the same role this function plays for the
		// danger and detection readings above, and for the same reason:
		// launchSession refuses above the claim, because the argv ladder has
		// taken the bead by the time a launch is being planned (dispatch.go).
		//
		// Interactive warns and proceeds (ADR 0013 §1 rule 5, ADR 0076 D1's
		// last line): the operator is at the keyboard, State reads unknown
		// until a record arrives, and looking at the screen is how a runtime
		// nobody has measured on Rex gets measured.
		//
		// TWO READINGS SINCE ADR 0076 D9 ADMITTED A ROUTED REPORT
		// (ranger-base-8gh58). The first is the declaration above. The
		// second is the version it was measured on, and it exists because
		// codex's record is not codex's own output: posse types its reporter
		// onto the line and trusts it with a hash an `[experimental]` RPC
		// reported. A version that route was not measured on most likely
		// fails as a line codex ACCEPTS — a launch that completes and a seat
		// on the startup review dialog — so it is read here, off a
		// declaration, before the claim, rather than found out after the
		// prompt has ridden the line (RexVersionDrift).
		//
		// THREE SINCE AMENDMENT 3 (ranger-base-nhxdx), and the third is a
		// reading of the BOX rather than of a declaration: grok's record is
		// its own output and arrives only while the operator's grok config
		// carries `[ui.notifications] program_status = "on"` — `auto`, the
		// shipped default, is MEASURED silent on Rex and leaking, and `off`
		// is MEASURED silent (RexPreconditionMet). Same two arms as the
		// readings above it: a bead-carrying or recreate launch refuses, and
		// the operator at the keyboard is told what their config says and
		// proceeds. The ORDER is version then precondition, because a grok
		// the key was not measured on falsifies the measurement the
		// precondition rests on.
		if a.MultiplexerName() == MuxRex {
			if !RexAdmits(rt) {
				if o.Bead != "" || o.Recreate {
					return nil, RexRuntimeRefusal(rt)
				}
				warn("posse: %s\n", RexRuntimeDegraded(rt))
			} else if got, ok := RexVersionDrift(rt); !ok {
				if o.Bead != "" || o.Recreate {
					return nil, RexVersionRefusal(rt, got)
				}
				warn("posse: %s\n", RexVersionDegraded(rt, got))
			} else if read, ok := RexPreconditionMet(rt); !ok {
				if o.Bead != "" || o.Recreate {
					return nil, RexPreconditionRefusal(rt, read)
				}
				warn("posse: %s\n", RexPreconditionDegraded(rt, read))
			}
		}
		// ADR 0013 §1's launch row, on the same rung and with the same
		// asymmetry (ranger-base-d8riq, from ranger-base-i3q6g). herdr has no
		// detection manifest for this runtime's argv0, so a session created
		// here can be labelled and never addressed: every state is
		// `agent_not_found`, the prompt cannot be confirmed, the settle
		// cannot be read, and the NEXT pass reads "no agent status" as the
		// CLI-died signal and types the persona's launch line into the live
		// composer as a chat turn.
		//
		// This is the backstop for every bead-carrying path that is not the
		// dispatch loop — a cockpit `d` on a session it must create, a
		// recipe — and for the RECREATE it is the placement that matters:
		// RelaunchSession plans BEFORE it kills, so a refusal here leaves the
		// session the operator asked to refresh still running and still
		// theirs (ADR 0013 §1 property 3).
		//
		// Dispatch does not normally reach it: launchSession refuses above
		// the claim, because the argv ladder has taken the bead by the time a
		// launch is being planned (dispatch.go).
		//
		// Interactive warns and proceeds, and here that asymmetry is
		// load-bearing in the strongest form it takes anywhere: the fixtures
		// an upstream detection filing needs are captured from an interactive
		// session (ADR 0060 D2), so a posse that refused `posse new` here
		// would have walled off the only route that can end its own refusal.
		//
		// A RECREATE is on the refusing side of that asymmetry, and it is the
		// one arm that is not decided by whether a bead rode in
		// (ranger-base-enmu2). `posse relaunch` is typed by the operator, so
		// Bead is whatever the meta happened to carry — "" for every crew
		// session — and the interactive clause above would have let a refresh
		// through on exactly the runtime it was written to protect. What
		// separates it from `posse new` is not who typed it but what it
		// spends: a recreate buys a session posse cannot read with one that is
		// alive, and the screens it would close are the fixtures the manifest
		// is written from. Refusing costs the operator nothing — the session
		// keeps running, and `posse new` is still open — so the escape hatch
		// is not narrowed by making this arm refuse.
		// Two readings out of one call since ADR 0061 D2 (ranger-base-rx7l7).
		// Refuses() is the refusal — the missing manifest, plus a runtime
		// declaring `detection: reported` on a herdr that has no `pane
		// report-agent` verb for anyone to report through — and it keeps the
		// same asymmetry: dispatch and a recreate refuse, `posse new` warns
		// and proceeds.
		//
		// The second reading refuses NOTHING and is the point of the whole
		// record: a reported runtime whose herdr carries the surface launches,
		// and says so once. This is the placement for that line because it is
		// the one function under every launch path — a dispatch, a cockpit
		// `d`, a recipe and `posse new` all plan here — so the sentence is
		// printed once per launch and never twice.
		//
		// The INERT declaration says nothing here on purpose: it changes no
		// launch, and `runtime check` is where an operator is told to drop a
		// key. A launch that printed it would be a line on every pane of a
		// runtime that works perfectly.
		det := ReadDetection(b.manifests(), rt)
		switch {
		case det.Refuses():
			if o.Bead != "" || o.Recreate {
				return nil, DetectionRefusal(rt, det)
			}
			warn("posse: %s\n", DetectionDegraded(rt, det))
		case det.Reported():
			warn("posse: %s\n", DetectionReportedNote(rt, det))
		}
		// Enforcement parity (ADR 0002 §4): the cage the session gets is the
		// best available tier (shims today); the PID may demand more. Any
		// gate no wall layer realizes refuses the launch unless degradation
		// was allowed explicitly — then it launches marked.
		if ag.Cage != "" && !ValidCage(ag.Cage) {
			return nil, Die("%s: cage: %q is not shims | seatbelt | container", o.Agent, ag.Cage)
		}
		if o.Cage != "" && !ValidCage(o.Cage) {
			return nil, Die("--cage %q is not shims | seatbelt | container", o.Cage)
		}
		// `sockets:` is a container-tier key and an opt-in, not a gate: a
		// name that is known is mounted and recorded, a name that is not is
		// a PID error here rather than a silent no-op inside (ADR 0002 §5).
		if err := CheckSockets(ag); err != nil {
			return nil, err
		}
		if ag.TierFloor != "" && !ValidTier(ag.TierFloor) {
			return nil, Die("%s: tier_floor: %q is not strong | standard | fast", o.Agent, ag.TierFloor)
		}
		cage = ResolveCage(o.Cage, ag)
		// `cage_realize_<goos>:` (ADR 0083 D7): the tier this host REALIZES
		// the demand with. From here down `cage` is that tier and nothing
		// else reads the demand — the seatbelt wrap, RHQ_CAGE, the container
		// decision below and the session record all describe what the
		// session GOT. The demand survives in the PID, which is where
		// CheckParity reads it back from to report the waiver.
		//
		// REFUSED, NEVER DEFAULTED, and refused HERE: before a workspace, a
		// render or a record exists. A map posse cannot read is not a map
		// that maps nothing — that reading is how ADR 0080 D9's typo arms
		// the wrong thing — so an unknown OS key, a scalar where a block
		// belongs, an unknown tier or `container` on either side stops the
		// launch with the sentence that names the line.
		//
		// THE ONE RESOLVER (ADR 0086 D2). RealizeCageFor and not a reading
		// of the map here, because this is the LAUNCH's door and parity has
		// two of its own: a second spelling would be a session walled at one
		// tier and recorded at another, which is the defect D2 asks the
		// build to design out. It takes the PID and the runtime because the
		// decline is per PID and per runtime.
		cageRealized, err := a.RealizeCageFor(ag, rt, cage)
		if err != nil {
			return nil, err
		}
		cage = cageRealized.Realized
		// A container tier this host cannot provide is a degradation like
		// any other: refused, or launched on the host and marked. What it
		// never is, is a launch that pretends to be caged.
		caged = cage == CageContainer && a.ContainerAvailable()
		// Which HEAD this session's tree works on, decided from the tier and
		// nowhere else (ranger-base-t4f1), and at EVERY tier posse walls
		// (ranger-base-pe5g5): a walled session commits on a DETACHED head,
		// which is what lets its git grant name no branch ref — the L4 mount
		// writes none, and the L2/L3 producers (sessionGitGrants,
		// sessionRefDirs, bwrapGitSwap) answer none over a detached tree —
		// and the launcher splices the work back onto the branch at close.
		//
		// HERE, the first line where the tier is final, and not beside the
		// cage wrap far below: the parity probe (applyBwrapRefGrant) and the
		// wall render (WallPrefix) both read the tree's HEAD to decide the
		// ref grant, so the detach has to be done before either looks or
		// the first launch into a tree renders the grant this slice drops.
		// `wallRendered` is the render's own predicate, so the HEAD and the
		// wall cannot disagree about whether this launch is walled.
		if tree != nil {
			if err := PrepareSessionHead(tree, caged || wallRendered(cage, rt), caged, warnw); err != nil {
				return nil, err
			}
			headPrepared = true
		}
		// L3 is reconciled before the directory-aware parity check so parity
		// can execute the slots and report what they do. Install errors stay
		// best-effort — a legitimate foreign chain is expected to make install
		// refuse — but a slot that does not actually gate the probe is now a
		// visible degradation instead of a swallowed error.
		//
		// The commit-guard slot is probed BEFORE InstallCommitGuardHook
		// overwrites it (ranger-base-2mogn): install-then-probe always sees
		// this binary's own fresh render, so a repo IN the launch rotation
		// whose stamp had drifted from config self-heals SILENTLY and the
		// operator never learns the wall was wrong, or for how long.
		// preHeal is compared, not enforced — CheckParityIn below still
		// judges the launch on the POST-heal state; this only reports what
		// was actually on disk a moment earlier, so a real drift is a
		// finding rather than a repair nobody heard about.
		//
		// A DRIFT, and nothing else: the line below is about a stamp this
		// launch rewrote in place, so it asks the pre-heal verdict rather
		// than the bare "did not count" (ranger-base-gw9o5). A slot with no
		// hook in it — every first launch into a repo somebody just ran
		// `git init` in — was printed as a foreign hook posse cannot vouch
		// for, at a path that held no file, over an install that repaired
		// nothing because there was nothing there. A foreign hook is not
		// re-stamped either: installHook refuses it (ADR 0002 §3), and the
		// parity check below reports it on the post-heal state it is still
		// in, which is the honest place for it.
		preHeal := a.probeL3Hooks(dir, deniesGitPush(ag.Deny))
		// Did this launch write the repo's SHARED commit-guard slot (ADR
		// 0081 D3)? The pre-heal alarm below is a sentence about that write,
		// so it is asked of the write and not of the body's verdict: the
		// managed arm writes nothing, and the unmanaged arm now writes only
		// when this home may (ranger-base-lh9nj).
		wroteCommitWall := false
		// ADR 0052 D1: on a MANAGED hooks path the install step writes
		// nothing at all — not the two renders, not a chain — and says so
		// on the launch. The pre-heal comparison is skipped with it: the
		// slots there are the employer's, so "the wall was WRONG before this
		// launch re-stamped it" would name a drift nobody caused and a
		// re-stamp that did not happen. The wall itself is bead 2's render.
		mh, _ := managedHooksDir(dir)
		if mh.Managed {
			// ADR 0052 D3 records this path in the session meta, a flat file
			// whose reader stops at the first newline (ranger-base-ujdg). git
			// accepts a core.hooksPath that is not one line and the
			// dispatcher would run it; what posse cannot do is RECORD it —
			// the path's tail would read back as meta fields of its own,
			// `crew: true` among them, on a session that was never crew
			// (ranger-base-buvq4). Refused here, before a render, a workspace
			// or a record exists. Only where the record would be written:
			// the container tier below applies no redirect and records none.
			if !caged && strings.ContainsAny(mh.Dir, "\n\r") {
				return nil, Die("posse: %s — managed hooks path %q is not one line; the session record cannot carry it (ADR 0052 D3)", o.Name, mh.Dir)
			}
			// One line is necessary and not sufficient. The reader that
			// stops at a newline also cuts the value at " #", strips a
			// wrapping pair of double quotes, trims it and reads "~"/"null"
			// as unset — each a legal path, each recorded WRONG rather than
			// truncated, and none of them rescuable by any encoding this
			// reader can decode (ranger-base-m6szh, escaped from
			// ranger-base-buvq4, MEASURED). Refused on the same ground and
			// at the same place: a record that quietly says a different path
			// than the one this launch is running is worse than a launch
			// that did not happen. Asked of the reader rather than of a list
			// of its rules, so the guard cannot fall behind it again.
			if got, ok := flatScalarRoundTrip(mh.Dir); !caged && !ok {
				return nil, Die("posse: %s — managed hooks path %q cannot be recorded: the session record's flat-YAML reader would read it back as %q (ADR 0052 D3)", o.Name, mh.Dir, got)
			}
			warn("posse: %s in %s — %s\n", o.Name, AbbrevHome(dir), mh.line())
			// ADR 0052 D2: the wall posse may not install THERE is rendered
			// here instead — its own dir, per session, and the session's env
			// aims git at it. Rendered before CheckParityIn, so the probe
			// that judges this launch reads the dir this launch just built.
			//
			// Not at the container tier. The env would cross the boundary
			// (CageEnvNames forwards every var name shaped like one), and
			// the dir it names is not on the mount list — a core.hooksPath
			// pointing at a path that does not exist inside is not "ours
			// missing", it is EVERY hook skipped, the employer's included,
			// which is the one thing ADR 0052 promises never to do. So a
			// caged launch on a managed repo keeps today's behaviour and
			// says which half it did not get.
			if caged {
				warn("posse: %s — the session redirect is not applied at the container tier: %s is not inside the cage, and a core.hooksPath naming a path the cage does not have skips every hook there, the managed ones too (ADR 0052 D2)\n", o.Name, AbbrevHome(a.SessionHooksDir(o.Name)))
			} else {
				red, err := a.RenderSessionHooks(o.Name, dir, l3Forward{Dir: mh.Dir, Reason: redirectManaged}, deniesGitPush(ag.Deny))
				if err != nil {
					return nil, err
				}
				hooksRedirectDir, hooksProbe, managedHooksPath = red.Dir, red.probe(), red.Managed
				warn("posse: %s — L3 rendered at %s: %s dispatched into %s\n", o.Name, AbbrevHome(red.Dir), strings.Join(red.Slots, ", "), AbbrevHome(red.Managed))
				for _, skip := range red.Skipped {
					warn("posse: %s — not forwarded from %s: %s\n", o.Name, AbbrevHome(red.Managed), skip)
				}
			}
		} else {
			// pre-push first, and unconditionally: ADR 0081 D5 leaves it
			// alone. PrePushHook is a constant with no home input, so a
			// cross-home write produces identical bytes and there is nothing
			// for two writers to contend over.
			if deniesGitPush(ag.Deny) {
				InstallPrePushHook(dir)
			}
			// ADR 0081 D1/D3. `dir`'s hooks dir is the repo's COMMON one by
			// design (gates.go hooksDir), so this write is a write to a file
			// every session in every worktree of that repo dispatches, and
			// the body is a function of THIS home's config. Before D3 any
			// home on the box rewrote any repo's wall as a matter of course:
			// MEASURED 2026-11-06 (ranger-base-q0np6), two scratch-home
			// launches took ~/src/posse's wall from 1897 lines to 1137,
			// after which every reader from the owning home said "ours but
			// stale" and every install from either home put it back.
			//
			// So the slot is written only when this home may write it, and
			// otherwise the wall this home WOULD have installed is rendered
			// per-session instead (ADR 0052 D2's dir, with the shared hooks
			// dir as the forward target): the session's git runs this home's
			// wall first and then execs the owner's, so it is held by both
			// and never by fewer than the owner's alone.
			write, stamp := a.sharedCommitWallWrite(dir, preHeal)
			switch {
			case write:
				wroteCommitWall = true
				a.InstallCommitGuardHook(dir)
			case caged:
				// No redirect at the container tier — D2's own exclusion,
				// for the reason the managed arm gives above: the env
				// crosses the boundary and the dir it names is not on the
				// mount list, so a core.hooksPath pointing at it would skip
				// every hook in the repo, the owner's included. The session
				// runs under the owner's wall alone, which is strictly more
				// than it would have had before this ADR and strictly less
				// than this home's own gates — the parity check below reads
				// that wall as another home's and reports it, which is the
				// honest verdict and the one that names the remedy.
				warn("posse: %s — %s's commit wall belongs to home %s; not rewritten; the session runs under it, and the container tier applies no redirect (ADR 0081 D3, ADR 0052 D2)\n",
					o.Name, AbbrevHome(hookRepo(dir)), AbbrevHome(stamp))
			default:
				shared, err := hooksDir(dir)
				if err != nil {
					return nil, err
				}
				red, err := a.RenderSessionHooks(o.Name, dir, l3Forward{Dir: shared, Reason: redirectForeignOwner}, deniesGitPush(ag.Deny))
				if err != nil {
					return nil, err
				}
				hooksRedirectDir, hooksProbe = red.Dir, red.probe()
				// managedHooksPath stays empty: there is no employer's
				// directory here, and `managed_hooks` is the record's word
				// for one. What the record says instead is the REASON
				// (hooks_mode: foreign-owner), which is what keeps the
				// cleanup and probe readers from treating the repo's own
				// hooks dir as an employer's (ADR 0081, Consequences).
				warn("posse: %s — %s's commit wall belongs to home %s; not rewritten, L3 rendered at %s — %s dispatched into %s, this home's wall first and then the owner's (ADR 0081 D3)\n",
					o.Name, AbbrevHome(hookRepo(dir)), AbbrevHome(stamp), AbbrevHome(red.Dir), strings.Join(red.Slots, ", "), AbbrevHome(red.Managed))
				for _, skip := range red.Skipped {
					warn("posse: %s — not forwarded from %s: %s\n", o.Name, AbbrevHome(red.Managed), skip)
				}
			}
		}
		// askedByLaunch: this process IS the launcher, so parity's two
		// probes may make the host-side prep the wall they render needs —
		// the same prep WallPrefix below runs a few hundred lines later, and
		// without it a first launch into a fresh tree would judge a wall
		// that cannot come up (parityAsk, wall.go — ranger-base-qd9ei).
		parity := a.checkParityIn(ag, rt, cage, tier, dir, hooksProbe, askedByLaunch)
		if wroteCommitWall && preHeal.Repo && preHeal.CommitGuardVerdict.reStamped() {
			warn("posse: %s launch found the L3 prepare-commit-msg wall in %s WRONG before this launch just silently re-stamped it — %s\n", o.Name, AbbrevHome(dir), preHeal.CommitGuardDegraded)
		}
		// THE REFUSAL READS Degraded; THE RECORD READS BOTH (ADR 0083 D7).
		// A ratified waiver — the cage map lowering a tier the promoted
		// constitution says this host realizes differently — is real
		// degradation and marks the session, but it is not a wall the
		// operator is asked to waive: the waiver is already in the promoted
		// set, hashed by the manifest, and dispatch may launch it. So it
		// never reaches the refusal and it always reaches the meta.
		if len(parity.Degraded) > 0 {
			// ADR 0003 §3: at fast the operator's consent is not on offer —
			// the wall is the only thing left holding the PID's gates.
			if !o.AllowDegraded || parity.NoDegrade {
				return nil, degradedError{parity}
			}
		}
		if parity.AnyDegradation() {
			degraded = parity.DegradedReason()
			warn("posse: %s launches DEGRADED on %s @ %s — %s\n", o.Name, rt.Name, cage, degraded)
		}
		// Skills (ADR 0007 §2): rendered fresh here, like the gates — the
		// tree {skills} points at for claude, the session dir's
		// .agents/skills/ links for codex and grok. A name that resolves to
		// nothing refuses the launch rather than binding a dangling symlink.
		if _, err := a.RenderSkillsFor(ag, rt, dir); err != nil {
			return nil, err
		}
		// The PID channel, on a runtime whose CLI has no launch-time system
		// flag at all (ADR 0062 D1): the persona arrives as a custom mode
		// posse renders into the same session tree, and the `{mode}`
		// rendered below selects it. The skills tree's sibling in every
		// way that matters here — written before the line is typed, by the
		// same paths, refusing rather than overwriting a file posse did
		// not write — and nothing at all on a runtime that declares no
		// such channel.
		if _, err := a.RenderPersonaModeFor(ag, rt, dir); err != nil {
			return nil, err
		}
		// Directory trust (rangerhq-w4uf): on claude the session dir has to
		// be trusted BEFORE the command is typed, or the CLI opens on a
		// modal instead of a composer and the launch is over — the same
		// failure the codex line's trust flag exists to prevent, one
		// runtime over and with no flag to type it on. Not at the container
		// tier: the config a caged claude reads is the cage HOME's, and
		// SeedCageHome seeds it there with the same keys.
		if !caged {
			if _, err := SeedClaudeTrust(b.ClaudeConfig, rt, dir); err != nil {
				return nil, err
			}
		}
		// The store of record must be writable, and under ADR 0012 D3-C it is
		// usually NOT under the session dir: <dir>/.beads holds a redirect and
		// the database lives in the instance repo it names. A self-sandboxing
		// runtime confines writes to its workspace, so unless that target is
		// named here every `bd close` and `bd comments add` from the session
		// is denied — which is exactly what happened to five dispatched codex
		// sessions before anyone noticed the beads were silent, not the agent
		// (ranger-base-0fb). Runtimes posse cages itself ignore this.
		//
		// launchWritableRoots is the whole list — the store, its git dirs
		// when a redirect moves it out (ranger-base-xqwr: `bd sync` commits
		// the JSONL and dies on index.lock without them), and this tree's
		// own git dirs (rangerhq-09o2) — and it is the SAME function ADR
		// 0013 §4's reachability row judges this line with, so the row and
		// the launch cannot disagree about what "writable" meant.
		// The settings pin's GIT_CONFIG_GLOBAL row names a read-only snapshot
		// of the operator's global git file, and the render only NAMES one
		// already on disk; the launch is what writes it (ranger-base-161t2,
		// and qd9ei's rule that only a launch makes a host path). A failure
		// leaves the row on the operator's own file, said here and again by
		// GitGlobalScopeDegraded below.
		if err := PrepareGitGlobalSnapshot(); err != nil {
			warn("posse: DEGRADED: no read-only snapshot of the global git config: %v — a `git config --global` in this session writes the operator's file (ranger-base-161t2)\n", err)
		}
		cmd = ag.RenderCommandForModel(rt, own, tier, o.Model, launchWritableRoots(dir)...)
		// The PID channel is a launch guarantee too, and this is the one
		// place it can be checked: the line exists now, and nothing after
		// this point can put back what a voiding flag discards
		// (ranger-base-64qx). A rendered line naming one of this runtime's
		// PIDVoid flags would open a session carrying every native rulebook
		// and no persona, so it is refused rather than launched marked —
		// `degraded` is for a gate the wall could not realize, and a
		// persona that is not in the session is not a weaker persona.
		// ADR 0053 D1's refusal, asked where it can be MEASURED rather than
		// assumed: the id is on the line, or the launch does not happen.
		// rt.ModelFlag above says the runtime has somewhere to put it; this
		// says the rendered template actually did. The two are different
		// questions because {model} is a PLACEHOLDER — a template that never
		// mentions it renders a perfectly good launch line with the operator's
		// canary silently missing, and the PID's own command: is exactly such
		// a template when the launch is on the persona's own runtime.
		//
		// Refused, not patched: appending the flag ourselves would build the
		// second, drifting runtime template ADR 0053 rejects --cmd for.
		if o.Model != "" {
			if want := rt.ExactModelText(o.Model); want == "" || !strings.Contains(cmd, want) {
				return nil, Die("%s: the rendered %s launch line does not carry --model %s — the template it was rendered from has no {model} for the id to land in, so the session would open on the tier's own model with the record saying otherwise (ADR 0053 D1)\n"+
					"  add {model} to that command: template, or launch this canary on a runtime whose template has one",
					o.Agent, rt.Name, o.Model)
			}
		}
		// ranger-base-k62e, and the same shape as the refusal below it: a
		// self-sandboxing runtime whose line names a root it will refuse
		// opens a session that can run NO command — codex validates its
		// writable roots before it applies the sandbox, and one bad root
		// refuses the whole set. Asked here because here is where the line
		// exists; refused rather than warned because the alternative is the
		// silence ranger-base-c02a cost a P1 for.
		if err := writableRootRefusal(o.Agent, rt, cmd); err != nil {
			return nil, err
		}
		// PIDVoided's sibling, and the gap between them is a whole launch
		// (ADR 0062 D3): PIDVoided asks whether a FLAG on the line makes
		// this CLI discard the PID, and never whether the template carried
		// one at all. ranger-base-5jjtn measured bob's `-p` dead and removed
		// {file} from its template, after which a dispatched seat spent a
		// worktree, a pane and a startup_wait on a session with every native
		// rulebook and no persona — the same harm, through a template that
		// names no flag to refuse on.
		//
		// Asked of the TEMPLATE and not of `cmd`, because by here the
		// placeholder is gone and the PID's absence has no shape on a
		// rendered line (pidchannel.go says why at length).
		//
		// DISPATCHED REFUSES, INTERACTIVE WARNS (ADR 0013 §1 property 5, ADR
		// 0015 §3) — unlike PIDVoided below, which refuses both. The
		// difference is whose file the remedy is in: PIDVoided asks about a
		// flag the operator wrote into their own PID, and this asks about a
		// template the operator may not own. Interactive proceeds because
		// the keyboard can paste the PID, and because `posse runtime probe`
		// renders a persona line and is how the channel that lifts this gets
		// measured.
		//
		// A RECREATE is NOT on the refusing side here, which is where this
		// parts company with the detection arm above (ranger-base-enmu2).
		// There a recreate buys a session posse cannot read with one that is
		// alive, and the screens it closes are the fixtures the manifest is
		// written from. This reading is a fact about a TEMPLATE: it is
		// identical before and after the refresh, so refusing would strand
		// an operator mid-session on a runtime they are driving by hand and
		// buy nothing.
		if len(rt.PIDChannels(ag.LaunchTemplate(rt, own))) == 0 {
			where := ag.LaunchTemplateWhere(rt, own)
			if o.Bead != "" {
				return nil, PIDChannelRefusal(o.Agent, rt, where)
			}
			warn("posse: %s\n", PIDChannelDegraded(rt, where))
		}
		// The settings pin's GIT_CONFIG_SYSTEM row carries git's own
		// system-scope path, resolved here in the launcher; when that fails
		// the row falls back to /dev/null and the seat skips system-scope
		// hooks. Named, never silent (ranger-base-t301k). Only runtimes that
		// carry the pin can lose it.
		if rt.FleetSettings != nil || rt.SettingsPin != nil {
			if d := GitSystemScopeDegraded(); d != "" {
				warn("posse: %s\n", d)
			}
			// A stale policy-tier drop-in outranks that row whatever it
			// resolved to (ranger-base-s69ep).
			if d := PolicyPinDegraded(); d != "" {
				warn("posse: %s\n", d)
			}
			// And its GIT_CONFIG_GLOBAL row, which degrades the other way:
			// no row rather than /dev/null (ranger-base-obdnk).
			if d := GitGlobalScopeDegraded(); d != "" {
				warn("posse: %s\n", d)
			}
		}
		if f := rt.PIDVoided(cmd); f != "" {
			return nil, Die("%s: the rendered %s launch line names %s, which makes %s discard the PID this line delivers — the session would open carrying every native rulebook and no persona at all (measured, ranger-base-64qx; docs/adr/0013-rules-precedence-probe.md)\n"+
				"  drop %s from this PID's command:, or fold the PID into the override text yourself — that replaces the runtime's own system prompt, which is a decision, not a default",
				o.Agent, rt.Name, f, rt.Name, f)
		}
		// ADR 0076 D6/D7/D8's line, and this placement is the decision
		// (ranger-base-8gh58): LAST of the things that go on the runtime's
		// own line, so that every cheap refusal above it — the model id, the
		// writable roots, the PID channel, the voiding flag, and the version
		// pin two hundred lines up — fires BEFORE posse starts a `codex
		// app-server` child to ask what hooks this seat would load. And
		// above the prompt, the seatbelt prefix and the gates wrap, for the
		// same reason the prompt is here: these are arguments to the
		// RUNTIME, not to sandbox-exec and not to `docker run`.
		//
		// Nothing at all on herdr and nothing on a runtime that writes its
		// own record — RexReportLine is the whole of that decision, and it is
		// asked through the same function on the relaunch path, so one seat
		// cannot be typed two ways (codexrex.go).
		//
		// A FAILURE REFUSES, AND WHAT THAT COSTS IS MEASURED, not assumed
		// (ADR 0076 D7 left it ASSUMED): the CLAIM is handed back by the
		// ordinary launch-failure path — createSession returns this error,
		// launchWithPrompt wraps it in unclaimAfterLaunchFailure
		// (dispatch.go) — and the WORKTREE is NOT removed, because
		// EnsureSessionTree cut it two hundred lines above and nothing here
		// unwinds it. That is true of every refusal in this function, and it
		// cannot be otherwise for this one: the ask is ABOUT the tree, so it
		// cannot be asked before there is one. An empty tree is what `posse
		// worktrees --land` removes ("had no commits"), so the cost is a tree
		// that waits for a sweep and never a turn.
		if cmd, err = a.RexReportLine(rt, o.Name, dir, cmd, warnw); err != nil {
			return nil, err
		}
		// ADR 0013 §2, and the reason it is HERE and not further down: the
		// prompt is an argument to the RUNTIME, so it goes on the runtime's
		// line before any wall wraps it. Appended after the seatbelt prefix
		// it would be an argument to sandbox-exec; appended after the cage
		// it would be one to `docker run`.
		if o.PromptFile != "" {
			if rt.PromptMode() != PromptArgv {
				return nil, Die("%s declares prompt: %s — a work prompt cannot ride on its launch line (ADR 0013 §2)", rt.Name, rt.PromptMode())
			}
			cmd += ArgvPromptSuffix(o.PromptFile)
		}
		// L2 seatbelt: the runtime runs behind the wall this host's
		// mechanism puts up — `sandbox-exec -f <profile>` on darwin,
		// `bwrap --args 3` on Linux (WallMechanism, ADR 0080 D16/D18). One
		// function renders it and returns what to type, so the two call
		// sites that prefix cannot type a binary for a wall they did not
		// render; the outer shell expands $(cat {file}) first either way.
		//
		// The RUNTIME and not its state dirs, because the mechanism decides
		// what `state_dir:` (ADR 0012 D4) becomes: on darwin the declared
		// tree joins the writable set — without it a third-party CLI runs
		// under a sandbox that makes its config read-only, which it reports
		// as a first-run flow that never sticks rather than as a denial —
		// and on bwrap claude's entry becomes the config DIRECTORY its
		// CLAUDE_CONFIG_DIR names (BwrapStateDirs, D19).
		if wallRendered(cage, rt) {
			// ADR 0090 D1: a server list the seat can rewrite is the hole
			// --strict-mcp-config closed, reopened by the line itself.
			if err := a.MCPConfigWallRefusal(ag, rt, dir, cmd); err != nil {
				return nil, err
			}
			pre, err := a.WallPrefix(ag, rt, dir)
			if err != nil {
				return nil, err
			}
			cmd = pre + cmd
		}
		// L1 gates (ADR 0002 §3, ADR 0009): shims rendered fresh from deny:,
		// PATH prefixed on the typed line and SHELL/GROK_SHELL pointed at the
		// gate shell — every persona session, every runtime. Not at the
		// container tier: those shims exec host paths and that gate shell is
		// the host's zsh, so typing them in front of the engine would put a
		// dead wall on the line. The cage renders its own inside instead —
		// `posse gates wrap` on the engine's inner line (cageinner.go).
		if !caged {
			cmd, gatesDir, _, err = a.WrapWithGates(o.Agent, rt, ag.Deny, dir, cmd)
			if err != nil {
				return nil, err
			}
			// The one shim that is aimed at the RUNTIME as well as at the
			// persona: the gates dir leads the PATH of the runtime process
			// itself, so a deny over the binary this CLI reads and writes
			// its own credential with gates its login and its refresh
			// (ranger-base-eupf). ADR 0042 D1 keeps that deny — it is what
			// holds the operator's rotating pair to one writer — and D2 puts
			// a precondition where ranger-base-eupf's warning stood: the
			// session runs on the mint posse injects, so the launch needs it
			// among the names it is about to inject and refuses without it.
			// Applied below, at the first point the env sets are resolved;
			// with the mint present nothing is said at all.
		} else {
			// The cage renders its own inside, so the var the session's tools
			// read — the pre-push hook above all, which appends its refusal to
			// $RHQ_GATES_DIR/refusals.log — has to name the path they will
			// find them at. That path is the image's, not the host's; the one
			// file behind it that is the host's is mounted there (CageMounts).
			gatesDir = CageGatesDir(o.Agent)
		}
		// ADR 0050's third channel, said out loud (transcript.go). The pin
		// itself rode in on WrapWithGates above; this is the sentence, and
		// it is here rather than inside that function because that function
		// returns strings and writes nothing — the relaunch path and the
		// probe share it and neither has a reader. BELOW the branch and
		// keyed on `caged`, because the container tier renders no pin at
		// all: for a marked repo that is a silently open channel, which is
		// the one state worth a line of its own. Empty for every repo but a
		// marked one, so the stream stays worth reading.
		tmode, tsource := a.SessionTranscripts(hookRepo(dir))
		if line := TranscriptCeilingLine(rt, tmode, tsource, caged); line != "" {
			warn("%s", line)
		}
		if emoji == "" || emoji == a.EmojiFor(o.Name) {
			if e := a.EmojiExact(runtime); e != "" {
				emoji = e // the cockpit shows what the persona runs on
			}
		}
	} else {
		// The other half of the same guarantee (rangerhq-oaya). A launch
		// with no persona never went near RenderCommandFor, so its line
		// named no mode at all and the session took the CLI's default —
		// which is exactly the thing that moved under the fleet once
		// already (rangerhq-qs5r). The runtime is unnamed here, so the line
		// itself is asked: see EnsureUnattendedLine for what that can and
		// cannot recover, and why a mode already typed is left alone.
		cmd = EnsureUnattendedLine(cmd)
	}

	// The values, at last: `envs` was computed above the preflight (which
	// reads the catalog with the credential these same sets carry), and
	// this is the first line that needs what is IN them.
	var vars []EnvVar
	for _, n := range envs {
		vs, err := a.EnvSetVars(n)
		if err != nil {
			return nil, err
		}
		vars = append(vars, vs...)
	}

	// The other half of the seatbelt's credential read-deny (ADR 0019 D2
	// item 3, ranger-base-x5f6p): the profile was rendered from the
	// LAUNCHER's environment a hundred lines above, and the env sets are
	// overlaid on the child below, so a set exporting either config-dir
	// name would move the runtime's credential write past a wall already
	// written. Asked HERE because this is the first line at which `vars`
	// exists, and asked through the shared helper because RelaunchAgent
	// renders a persona line too and must refuse the same state
	// (ranger-base-179hy). The whole argument lives on the helper.
	if err := credentialDirEnvSetRefusal(cage, rt, vars); err != nil {
		return nil, err
	}

	// env_required (ADR 0012 D4): the runtime declared variable NAMES a
	// session on it cannot work without, and the env sets are resolved, so
	// this is the first moment the question can be answered. It refuses
	// rather than warning because the alternative is the failure it exists
	// to name — a pane that opens, fails to authenticate, and reads to
	// herdr as an agent sitting idle.
	//
	// Checked here and not at the top: `vars` is what the session gets, and
	// an operator who exported the name in their own shell has supplied it
	// just as legitimately as an env set (MissingEnv looks in both). Names
	// only — nothing on this path reads a value.
	if missing := MissingEnv(rt, vars); len(missing) > 0 {
		return nil, EnvRequiredError(rt, missing)
	}

	// The credential precondition of the gates block above (ADR 0042 D2),
	// asked here because this is the first line at which the answer exists:
	// the question is which env-set names this launch injects. Same key and
	// same question as the caged precondition one tier up (CheckCageCredential
	// via WrapInCage, below) — a shimmed runtime and a caged one both
	// authenticate with the mint and nothing else. Not under `degraded`: a
	// session that cannot authenticate is not a weaker session, so this is
	// an error --allow-degraded cannot waive.
	if ag != nil && !caged {
		if err := CheckCredGate(o.Agent, rt, ag.Deny, filepath.Join(gatesDir, "bin"), CageEnvNames(vars)); err != nil {
			return nil, err
		}
	}

	// RHQ_HOME rides every session, persona or crew, because any rhq/bd
	// tool run inside resolves its instance from this var (falling back to
	// ~/.config/rhq otherwise) — a second RHQ_HOME's session addressing the
	// wrong instance's config, queue, and skills silently (ADR 0012 §D2,
	// rangerhq-ysly). Appended after the env-set vars so this instance's
	// identity is authoritative over anything an env file happened to set.
	//
	// POSSE_HOME rides alongside it for exactly one release (ranger-base-mlc
	// Q2 ruling): newApp() reads either, RHQ_HOME winning when both are set,
	// so an installed L3 hook or shim reading the old name does not go quiet
	// mid-transition. Drop POSSE_HOME's sibling read once the window closes.
	vars = append(vars, EnvVar{"RHQ_HOME", a.Home}, EnvVar{"POSSE_HOME", a.Home})

	// The seat's BASE PATH is typed too (ADR 0077 D2): this launcher's PATH
	// with every gates element stripped, so GatePrefix's `"$PATH"` expands
	// over a base posse wrote. Without it the base is the multiplexer
	// SERVER's — frozen whenever some process autostarted that server, hours
	// earlier, from another seat whose gates dir it then donated to every
	// session it would ever open (MEASURED 2026-10-31, ranger-base-c33j6).
	// posse cannot read that layer, which is why it writes over it instead
	// of detecting it; SeatBasePath's doc carries the rest.
	//
	// ONE LINE, BOTH OCCUPANTS: `vars` is the overlay, so this is herdr's
	// `workspace create --env` and Rex's `/usr/bin/env K=V <shell> -i` at
	// once (mux.go's Create row). It rides the overlay and not the typed
	// line, unlike D1's pins — the line is re-rendered per relaunch but
	// costs bytes on a line Rex cuts at 1,024, and PATH needs no `env -u`
	// arm, which is the only thing the overlay cannot express.
	//
	// AFTER the env sets, for the reason RHQ_HOME is: the base has to be one
	// posse wrote, or the parity assertion over it (SeatPathGatesElements)
	// is asserting about a value the launch did not use. A set that names
	// PATH is therefore overridden rather than merged — no shipped set does,
	// and a seat's PATH is not a thing an env file gets to decide.
	//
	// NOT ACROSS THE CAGE BOUNDARY: CageEnvNames leaves PATH behind on
	// purpose (see there). A host PATH forwarded into the image names
	// directories the image does not have, and the inner wall renders its
	// own (cageinner.go).
	vars = append(vars, EnvVar{"PATH", SeatBasePath()})

	// ADR 0052 D2, the other half of the render above: git's own
	// config-in-env form, so every git in this session — including one
	// invoked by absolute path (M2) — dispatches its hooks from the dir
	// posse rendered, and runs the employer's after ours. Appended after
	// the env sets so a count of the operator's own is read and extended
	// rather than overwritten.
	if hooksRedirectDir != "" {
		vars = append(vars, gitConfigHooksPathVars(vars, hooksRedirectDir)...)
	}

	// RHQ_LAUNCH_HOME (ADR 0031 §1): the record of where this session was
	// born, stamped alongside RHQ_HOME but never overridden by a persona's
	// scratch run — that is the whole reason init (ADR 0031 §2) compares
	// against it instead of RHQ_HOME.
	vars = append(vars, EnvVar{EnvLaunchHome, a.Home})

	// BEADS_DIR (ADR 0055 D1-D2): the store of record rides the session
	// env, so the one-graph clause of rangerhq-09o2 stops depending on
	// which mode bd happens to be in. bd in NO-DB mode resolves $BEADS_DIR
	// else $cwd/.beads on both the read and the write-back (cmd/bd/nodb.go,
	// main.go's PersistentPostRun) and never calls FindBeadsDir — so it
	// consults neither the `.beads/redirect` posse seeds nor the worktree's
	// main repo, and a bead filed from a session worktree lands in that
	// worktree's own issues.jsonl while `bd where` names the main store.
	// The fork is invisible to a read, because the worktree's checked-out
	// jsonl carries the main rows by construction; only a write tells them
	// apart (measured 2026-09-04 on bd 0.50.3 — worktree.go's WHAT WAS
	// MEASURED block, no-db bullet). No-db has four doors and posse opens
	// one of them itself: the container tier's inner bd is always `--no-db`
	// (CageBdFlags, cageinner.go), so at that tier the fork is the shipped
	// configuration on EVERY store class.
	//
	// beadsHome(dir) is the answer three other consumers of this same `dir`
	// already take (ADR 0012 D3-C): the seatbelt writable set
	// (RenderSeatbelt → seatbelt.go), the cage mount (CageMounts) and the
	// codex launch line. One resolver, four consumers — bd's own resolution
	// is now the fourth, so the grant, the mount, the launch line and the
	// store bd writes to cannot disagree.
	//
	// EVERY session, persona or crew, on every runtime: which store this
	// directory belongs to is a fact about the directory, not about the
	// persona, which is why this sits outside the `ag != nil` block below
	// rather than beside BD_ACTOR inside it. CageEnvNames names it too, so
	// the container tier forwards it — by name, from the pane's own env,
	// which is also what carries it through a relaunch, where `vars` holds
	// the env sets and nothing else.
	//
	// Set ONLY where the resolved directory exists — the same decline
	// seedBeadsRedirect makes for a repo with no `.beads` (worktree.go):
	// there is nothing to keep unforked, and where bd creates a store on
	// its first write is bd's business, in the directory bd chooses.
	//
	// No store-class detector, no `--no-db` argv grep, no refusal (D3): the
	// fix is mode-independent, so a detector would only add a reader of
	// bd's configuration to posse — a copy of its own isNoDbModeConfigured,
	// covering one door of four, going stale on its own schedule.
	//
	// Appended after the env sets for the reason RHQ_HOME is: the store
	// this launch resolved is authoritative over anything a set happened to
	// carry. A persona that genuinely needs ANOTHER repo's graph sheds it
	// for that one call — `env -u BEADS_DIR bd …` (AGENTS.md). A store
	// under one of bd's unsafe prefixes would make every bd call in the
	// session refuse loudly by name ("BEADS_DIR points to unsafe
	// location"); that refusal is preferred to a launch-time copy of bd's
	// prefix list (ADR 0055 Consequences).
	//
	// AND AT THE CONTAINER TIER THE NAME IS SPELLED IN THE MOUNT SET'S
	// NAMESPACE, not the host's (ranger-base-ayubz). There the filesystem IS
	// the rendered bind list, so a store reached through a host symlink is
	// named inside the cage at a path no mount holds — and the name is the
	// only thing that tells a `--no-db` bd where the store is. CageBeadsDir
	// asks that list (cageCovering, the same resolver CageMounts renders its
	// overlays by), which is why this is a tier-keyed VALUE and not an
	// absResolve here or in beadsHome: at L1 bd reads the operator's own
	// spelling and takes its unsafe-prefix verdict on it, at L2 a seatbelt
	// rule matches the vnode's real path whichever way the env spells it,
	// and at L3 the link is still in the seat's namespace. L4 is the one
	// venue where the spelling does not exist.
	//
	// Keyed on `caged` and not on `cage`, so a container tier this host
	// cannot provide — which runs on the host, marked — keeps the host's
	// answer. Same predicate the cage wrap below is keyed on: two spellings
	// of "is this session really in the cage" is a seat named for a
	// namespace it is not in.
	if home := beadsHome(dir); isDirPath(home) {
		if caged {
			home = a.CageBeadsDir(ag, dir, o.Name, home)
		}
		vars = append(vars, EnvVar{"BEADS_DIR", home})
	}

	if ag != nil {
		// The persona's durable identity rides the environment: BD_ACTOR
		// makes every bd call inside the session attribute to the persona
		// (claims, closes, mail), and the memory dir is there for tooling.
		// RHQ_PERSONA_DIR/POSSE_PERSONA_DIR: same both-names window as
		// RHQ_HOME/POSSE_HOME above — a seeded PID's `Read
		// $RHQ_PERSONA_DIR/ORDERS.md` keeps resolving during the transition.
		vars = append(vars,
			EnvVar{"BD_ACTOR", o.Agent},
			EnvVar{EnvPersona, o.Agent},
			EnvVar{"RHQ_PERSONA_DIR", ag.MemoryDir},
			EnvVar{"POSSE_PERSONA_DIR", ag.MemoryDir},
			EnvVar{"RHQ_RUNTIME", runtime},
			EnvVar{"RHQ_TIER", tier},
			EnvVar{"RHQ_GATES_DIR", gatesDir},
			EnvVar{"RHQ_CAGE", cage},
			// ADR 0007 §2's exit hatch: even a runtime posse cannot point
			// at the skills can be told where they are, by the PID's body or
			// by a wrapper.
			EnvVar{"RHQ_SKILLS_DIR", a.SkillsDir()},
		)
		if len(ag.Skills) > 0 {
			vars = append(vars, EnvVar{"RHQ_SKILLS", strings.Join(ag.Skills, "\n")})
		}
		// The PID's tool lists also ride the env (newline-joined) — ADR
		// 0001's exit hatch: {allow}/{deny} render for claude's flags, and
		// a wrapper for any other runtime applies these its own way.
		if len(ag.Allow) > 0 {
			vars = append(vars, EnvVar{"RHQ_TOOLS_ALLOW", strings.Join(ag.Allow, "\n")})
		}
		if len(ag.Deny) > 0 {
			vars = append(vars, EnvVar{"RHQ_TOOLS_DENY", strings.Join(ag.Deny, "\n")})
		}
		// The persona's GIT identity, beside its bd identity above and for
		// the same reason (ranger-base-n4wt8, operator ruling 2026-12-16 on
		// option (a)): a seat's commits must be legible as the persona's and
		// not as the operator's, who did not make them. seatidentity.go
		// carries the ruling, the author-keyed census it asked for, and the
		// measurement that the env outranks every config scope.
		//
		// INSIDE the `ag != nil` block, unlike BEADS_DIR: whose commit this
		// is is a fact about the PERSONA, and a session with no PID is the
		// operator's own shell, which must keep committing as the operator.
		//
		// After the env sets, as RHQ_HOME and BEADS_DIR are: a set that
		// happened to carry a git identity is not what this seat's commits
		// are attributed by. A persona whose name posse cannot render into
		// an address gets no variables and a DEGRADED line — the seat then
		// commits exactly as every seat did before this landed, which is the
		// honest fallback, and never a sanitized name nobody chose.
		if gitID, why := SeatIdentityVars(o.Agent); why != "" {
			warn("posse: DEGRADED: %s: %s (ranger-base-n4wt8)\n", o.Agent, why)
		} else {
			vars = append(vars, gitID...)
		}
	}

	// A launch with no PID resolves no tier and renders no wall, so its head
	// is decided here instead of where the tier is (above): the unwalled arm,
	// which puts a tree posse detached back on its branch.
	if tree != nil && !headPrepared {
		if err := PrepareSessionHead(tree, false, false, warnw); err != nil {
			return nil, err
		}
	}

	// L4: the runtime command becomes the *inner* command of an engine
	// template (cage.go). Last, so the env names it forwards are the ones
	// the session actually gets — the operator's container credential
	// included, which is the precondition this refuses without.
	if caged {
		var err error
		if cmd, err = a.WrapInCage(ag, rt, o.Name, dir, cmd, CageEnvNames(vars), o.PromptFile); err != nil {
			return nil, err
		}
	}

	sockets := ""
	if ag != nil && caged {
		sockets = CageSocketTag(ag)
	}
	// ADR 0052 D3: how L3 was realized here, on the record. Its absence is
	// the ordinary `.git/hooks` install, so a reader can tell that apart
	// from a redirect without re-classifying a dispatch path that may have
	// changed since — and, since ADR 0081 D3, can tell the two REASONS for
	// a redirect apart as well.
	hooksMode := ""
	if hooksRedirectDir != "" {
		// The render's own word for why it was taken, never a literal here:
		// "redirect" for a managed dispatch path (ADR 0052 D1) and
		// "foreign-owner" for a shared slot this home may not write (ADR
		// 0081 D3). Two reasons, two words, one vocabulary
		// (l3RedirectReason) — a reader that found `redirect` over a repo
		// with no managed path behind it would go looking for an employer
		// who does not exist.
		hooksMode = string(hooksProbe.Reason)
	}
	return &launchPlan{
		Dir: dir, Repo: repo, Branch: branch, Cmd: cmd, Emoji: emoji, Envs: envs, Vars: vars,
		Runtime: runtime, Tier: tier, Model: o.Model, Cage: cage, Sockets: sockets, Degraded: degraded,
		HooksMode: hooksMode, ManagedHooks: managedHooksPath,
	}, nil
}

// startPlanned turns a verified plan into a live session: the workspace,
// the meta that records it, and the command typed into its root pane. This
// is the whole creative half of a launch — everything past it has already
// been decided by planLaunch. Callers guard the name with nameFree first;
// relaunch does so after its kill.
//
// It returns the workspace it created even when it then fails, because a
// caller cleaning up after a partial launch must be able to tell "nothing
// exists" from "a workspace is up and something later went wrong" — the
// second is not a state to write over (rangerhq-v52t).
func (b *HerdrBackend) startPlanned(o NewSessionOpts, p *launchPlan) (string, error) {
	// The label is the session name plus this home's instance tag, and the
	// meta below is written under the NAME (rangerhq-ouf9): the label is
	// what herdr's one shared list shows, the name is what posse addresses.
	// planLaunch has already refused a malformed tag, so nothing here can
	// create a workspace under a label this home would not recognise.
	mux := b.Mux()
	// The instant the env is handed over, taken BEFORE the handover and not
	// after it (ranger-base-7l0td): this stamps when the variables below
	// were rendered, and a Create that blocks would otherwise stamp a
	// session's env later than the posse that made it.
	envAt := time.Now()
	// And WHICH posse is doing the rendering (ranger-base-nmcu9), read
	// before the handover for the same reason the instant is: this
	// describes the process that composed p.Vars, and an install landing
	// during a Create that blocks must not be able to rewrite that answer.
	envBy := b.selfRender()
	seat, err := mux.Create(b.App.WorkspaceLabel(o.Name), p.Dir, p.Vars)
	if err != nil {
		return "", err
	}
	// The seat-level half of G18, said where the seat is made rather than
	// only in a row that clears before the seat does. Empty whenever this
	// process is still the file at its own path, and empty on every
	// abstention; after the Create, so a launch that never happened prints
	// nothing about the environment it did not hand over.
	if w := staleRenderWarning(o.Name, envBy); w != "" {
		fmt.Fprintf(b.warnWriterFor(o.Warn), "posse: %s\n", w)
	}
	wsID, rootPane := seat.Session, seat.Pane
	srv := mux.Server()
	meta := &HerdrMeta{
		Name: o.Name, Workspace: wsID, Pane: rootPane,
		Emoji: p.Emoji, Envs: strings.Join(p.Envs, "+"), Agent: o.Agent, Runtime: p.Runtime, Tier: p.Tier, Model: p.Model,
		Dir: p.Dir, Repo: p.Repo, Branch: p.Branch,
		Cage: p.Cage, Sockets: p.Sockets, Degraded: p.Degraded, Bead: o.Bead, Crew: o.Crew,
		HooksMode: p.HooksMode, ManagedHooks: p.ManagedHooks,
		// WHICH OCCUPANT, which server of it, and which generation of that
		// server issued the seat above — the id alone identifies nothing
		// across a restart or a handoff (rangerhq-yt1p), and on a box
		// running two multiplexers it does not even name one kind of
		// server (ADR 0076 §5, MuxServer). Asked of the slot that just
		// created the seat, so the record and the seat cannot disagree
		// about who holds it; `mux: herdr` writes no line, which is what
		// keeps a herdr record byte-identical to the ones already on disk.
		Mux: srv.Name, Socket: srv.Addr, Gen: srv.Gen,
		// WHEN THE ENV WAS RENDERED (ranger-base-7l0td). Unconditional,
		// unlike Launched below, which is stamped only when a command is
		// typed: a session with no command still has the env this Create
		// just gave it, and the question this answers is asked of every
		// session a later pass resumes into.
		EnvAt: envAt,
		// AND BY WHICH POSSE (ranger-base-nmcu9). Written with the instant
		// and bumped by nothing: a seat lives under the render of whatever
		// created it, and after an install the loop that created it may be
		// a binary nobody can still name any other way.
		EnvBy: envBy.Version, EnvImage: envBy.Image, EnvExe: envBy.Exe,
	}
	if o.Agent == "" {
		// A persona's line is re-rendered from the PID at every launch; a
		// plain session's --cmd exists nowhere else, so relaunch needs it
		// recorded (flat-YAML: one line, no " #").
		meta.Cmd = o.Cmd
	}
	if p.Cmd != "" {
		meta.Launched = time.Now()
	}
	if err := b.writeMeta(meta); err != nil {
		return wsID, err
	}
	if p.Cmd != "" {
		// The pane was created an instant ago and its shell is still
		// starting: a line over PaneLineMax typed now is lost, not delayed
		// (rangerhq-ybec). PaneLine keeps what is typed short.
		line, err := b.App.PaneLine(o.Name, p.Cmd)
		if err != nil {
			return wsID, err
		}
		if err := mux.Start(seat, line); err != nil {
			return wsID, err
		}
		if err := b.confirmReports(o, p, seat); err != nil {
			return wsID, err
		}
	}
	return wsID, nil
}

// confirmReports is ADR 0076 §3's launch rule: on a Rex instance, a launch
// that typed a runtime's line waits a bounded time for that runtime's first
// program_status record, and a launch with nothing to read does not proceed
// to a prompt.
//
// HERE, AND NOT IN planLaunch, because this is the first instant the question
// has an answer: the record is written by a process that does not exist until
// the line above has been typed. That is also why it is a CONFIRMATION and
// never the admission — admission is decided from the runtime table before
// the claim (ADR 0076 D1, RexAdmits), precisely so that this wait is never
// the thing a refusal rests on for a runtime whose prompt rode its launch
// line.
//
// NOTHING AT ALL ON HERDR. The door is the type assertion, and a false
// answer there is "this occupant does not report its own state" — herdr,
// whose launch row is the detection manifest planLaunch already read off a
// file. So a herdr launch takes no extra call, waits no extra second, and
// reaches none of the lines below.
//
// THE BOUND IS THE RUNTIME'S OWN STARTUP PATIENCE (rt.Wait(), `startup_wait:`
// — 45s by default), not a second number coined here. It is the same
// patience the typed ladder gives a composer to appear, it is per runtime
// and MEASURED where anybody has measured it, and a box slow enough to need
// longer needs longer for both.
//
// WHAT THE WAIT COSTS, named because it is spent under the launcher lock
// (ADR 0011 §1) and so is spent by every other launch too. On the happy path
// it is ONE poll: claude's record is there within a second or two (MEASURED,
// ADR 0076 §3), so the first sample usually answers and the lock is held no
// longer than a herdr create holds it. On the failing path it is the whole
// bound once — and only once, because the refusal is a plain error, which
// benches the persona/runtime slot rather than being paid again per bead
// (ADR 0013 §2 property 4). Moving the wait outside the lock would mean a
// second call site holding a seat whose meta is already on disk, which is
// the orphan window mustNotOrphan exists to keep shut.
//
// A RUNTIME THAT WILL NOT LOAD WAITS FOR NOTHING. planLaunch already refused
// every launch whose runtime cannot be read; reaching this with an
// unloadable one would mean asking for a report with no `prompt:` column to
// decide what a miss costs, and guessing that is the one thing D2 is about.
//
// TWO REASONS, ONE LADDER (ranger-base-ybrk6). A launch fails to confirm
// either because nothing reported inside the bound or because the runtime
// ENDED before it reported — a distinction that did not exist until every
// launch line was exec'd (ranger-base-1l1en) and a dead runtime started
// closing its block. Each reason has its own three sentences, and both hand
// them to launchVerdict, which is D2's keyed-on-`prompt:` ladder written
// once. A read that failed for any OTHER reason is ignorance and keeps the
// launch, which is the arm that has always been here.
func (b *HerdrBackend) confirmReports(o NewSessionOpts, p *launchPlan, seat Seat) error {
	rm, ok := b.rexMux()
	if !ok {
		return nil
	}
	rt, err := b.App.LoadRuntime(p.Runtime)
	if err != nil {
		return nil
	}
	read, reported, err := rm.AwaitFirstReport(seat, rt.Wait())
	if reported {
		return nil
	}
	if err != nil {
		// THE RUNTIME ENDED BEFORE IT REPORTED (ranger-base-ybrk6), which is
		// a read that FAILED and still positive evidence about the seat: a
		// Rex block closes with its exec'd program, so the server answering
		// `block target "<id>" not found` is the server answering, not a
		// server that would not. Asked FIRST, because the arm below reads
		// every failure as ignorance and this one is knowledge — the
		// distinction is the whole bead, and before it an operator reading
		// `rex would not answer` went looking at rex.
		if rm.SeatSaysGone(err) {
			return b.launchVerdict(o, rt, rexLaunchVerdict{
				hold:     RexRuntimeEndedHold(rt, o.Name, err),
				refusal:  RexRuntimeEndedRefusal(rt, o.Name, err),
				degraded: RexRuntimeEndedDegraded(rt, o.Name, err),
			})
		}
		// Rex could not be asked. Unknown is never no (ADR 0013 §1): a seat
		// is not refused over a server that did not answer, and the launch
		// keeps whatever it already has. Said out loud, because a silent
		// skip here is a gate that stood down without telling anybody.
		fmt.Fprintf(b.warnWriterFor(o.Warn), "posse: %s launch in %s could not be confirmed — rex would not answer the program_status read (%v); the session is kept and its state reads unknown until a record arrives (ADR 0076 §3; unknown is not no)\n", rt.Name, o.Name, err)
		return nil
	}
	return b.launchVerdict(o, rt, rexLaunchVerdict{
		hold:     RexNoReportHold(rt, o.Name, rt.Wait(), read),
		refusal:  RexNoReportRefusal(rt, o.Name, rt.Wait(), read),
		degraded: RexNoReportDegraded(rt, o.Name, rt.Wait(), read),
	})
}

// rexLaunchVerdict is one REASON a launch did not confirm, in the three
// sentences the ladder below needs. All three are built before the ladder
// chooses, which costs three formatted strings on a path that has already
// spent a bounded wait, and buys the property that matters: the reason
// cannot pick its own verdict.
type rexLaunchVerdict struct {
	hold     string
	refusal  error
	degraded string
}

// launchVerdict is ADR 0076 D2's verdict ladder, written ONCE for every
// reason a launch confirmation can fail. There are two reasons now — no
// record inside the bound, and a runtime that ended before it reported
// (ranger-base-ybrk6) — and they differ in what is KNOWN, never in what a
// miss costs. That is D2's whole content: the cost is keyed on `prompt:` and
// on whether anybody is watching, both of which are facts about the launch
// and not about why it failed. Two copies of this ladder would be two places
// for that key to drift.
//
// The argv arm first, because it refuses nothing: the prompt rode the launch
// line, so this pass knows less than it did and judges no less carefully
// (ADR 0076 D2, ADR 0066 D1).
//
// REACHABLE SINCE ranger-base-8gh58: codex is `prompt: argv` and D9 admitted
// it, so this is the arm a codex seat with no record lands on. What reaches
// it is a reporter codex did not run or a record that did not arrive inside
// rt.Wait() — the declaration, the trust and the version pin are all refused
// on the far side of the launch, before a turn (D6, D7, D9) — and the HOLD is
// correct for it: the work prompt was on the line codex already read.
//
// Then the typed arm. The dispatched/interactive asymmetry is the one the
// danger and detection readings already use (ADR 0013 §1 rule 5): a launch
// nobody is watching refuses, and the operator's own is told what it has and
// left to decide — which on the no-record reason is also the only way a
// runtime's report gets looked at on this box.
func (b *HerdrBackend) launchVerdict(o NewSessionOpts, rt *Runtime, v rexLaunchVerdict) error {
	if rt.PromptMode() == PromptArgv {
		fmt.Fprintf(b.warnWriterFor(o.Warn), "posse: %s\n", v.hold)
		return nil
	}
	if o.Bead != "" || o.Recreate {
		return v.refusal
	}
	fmt.Fprintf(b.warnWriterFor(o.Warn), "posse: %s\n", v.degraded)
	return nil
}

// CreateSession mirrors the tmux CreateSession contract (defaults, env sets,
// persona precedence) on the herdr backend: guard the name, resolve the
// launch, start it. This is the entry for a caller that holds no launcher
// lock — `posse new`, LaunchRecipe, a relaunch's own tail; a launcher that
// already holds one calls createSession and hands it over.
// The whole body runs under the launcher lock (ADR 0011 §1). nameFree's
// mustNotOrphan is the check and startPlanned's writeMeta is the act, and
// mustNotOrphan's own doc named the gap between them as the hole it could
// not close: "it does not cover an operator's `posse new` racing a pass —
// that takes no lock". This closes it, and with it the other side of the
// same window — a prune that has just proved this name's old workspace dead
// and is about to unlink the meta this create is writing (rangerhq-3a5t,
// reclaim). Under LaunchBead the lock is already held and underLaunchLock
// runs the body directly; from `posse new` it is taken here, which makes
// `posse new` the launcher ADR 0011 §1 always said it was.
func (b *HerdrBackend) CreateSession(o NewSessionOpts) error {
	return b.createSession(o, nil)
}

// createSession is CreateSession told which lock it is inside. held is the
// launcher lock the CALLER holds, or nil for one that holds none — including
// a caller on a goroutine of a process whose lock is held somewhere else,
// which waits for it rather than reading it as its own (ranger-base-deaz).
func (b *HerdrBackend) createSession(o NewSessionOpts, held *LaunchLock) error {
	// The name's SYNTAX is checked outside the lock, and it is the one
	// check that can be: it reads no state, so no concurrent actor can
	// change its answer. Taking the launcher lock to reject `posse new -x`
	// would queue a typo behind a running pass and leave a lock file in an
	// RHQ_HOME nothing has launched in yet (cmd/posse: help and a refused
	// name leave no state behind). Everything below it reads the meta dir.
	if err := nameSyntax(o.Name); err != nil {
		return err
	}
	return underLaunchLock(b.App, b.warnWriterFor(o.Warn), held, func(*LaunchLock) error {
		if err := b.nameFree(o.Name); err != nil {
			return err
		}
		p, err := b.planLaunch(o)
		if err != nil {
			return err
		}
		_, err = b.startPlanned(o, p)
		return err
	})
}

// RelaunchAgent re-types the persona command into a live session's root
// pane after its agent process has gone (crash, /exit, the operator closing
// the CLI): the herdr workspace survives as a bare shell that still carries
// the launch env (BD_ACTOR, RHQ_PERSONA_DIR, tool lists), so re-running the
// command there is a full persona restart without a new workspace
// (rangerhq-vk2). Refuses — returns false, nil — when the session is not an
// posse persona session, when herdr currently detects an agent in it, or when
// the last launch is younger than grace: a CLI that is still starting up is
// invisible to detection for a few seconds, and typing a second command
// into it would land inside its input box.
//
// THAT PREMISE IS GONE ON BOTH OCCUPANTS SINCE ranger-base-1l1en, and this
// path is kept rather than retired. A launch line is exec'd now, so the
// runtime IS the pane's process: when it ends the pane closes, the seat drops
// out of List(), Resolve finds no session and the bead takes the CREATE path
// instead of reaching here (MEASURED 2026-11-15 on both — rex drops the block
// and leaves a husk D10 destroys; herdr's pane answers `pane_not_found` and a
// one-pane workspace leaves `workspace list`. ADR 0080's amendment of that
// date has the tables). What can still reach this is a seat launched by a
// posse from before that change, or an occupant that keeps a dead pane open —
// and it is correct for both, because every guard below reads the session as
// it is NOW rather than trusting why it was called. Retiring it is a later,
// measurable call; it would take these refusals with it, and three of them
// (the detection re-type, the PID-channel and the writable-root ones) exist
// only on this path.
func (b *HerdrBackend) RelaunchAgent(name string, grace time.Duration) (bool, error) {
	m, ok := b.readMeta(name)
	if !ok || m.Agent == "" || m.Pane == "" {
		return false, nil
	}
	if time.Since(m.Launched) < grace {
		return false, nil
	}
	// A pane id is only as good as the workspace id it hangs off: herdr
	// re-issues those across a restart and a handoff, so the pane a stale
	// meta remembers can be a stranger's (rangerhq-yt1p). Sessions() leaves
	// such a meta out of the listing — but resolving the NAME does not ask
	// that question. Resolve falls back to FOREIGN workspaces by label, and
	// herdr auto-labels a workspace basename(cwd), so an unrelated namesake
	// answers for a session whose own meta was just dropped as a stranger's:
	// the guard passes on w99 while the pane still points at w1
	// (rangerhq-w4zp). So the row must be this meta's own, and the command
	// goes into ITS pane — a guard only guards the line it precedes
	// (rangerhq-i2g9), and the way to keep that true is for the guard and
	// the action to name one workspace, not two.
	//
	// !Foreign is the arm that fires on the namesake, and it is the only one
	// a test can reach: notOurWorkspace() reads label == name as ours, so a
	// FOREIGN row named `name` can never carry this meta's workspace id, and
	// the two arms cannot disagree on any board one listing can produce. The
	// id comparison covers the board a listing cannot show — the meta being
	// rewritten between the readMeta above and the read inside Sessions()
	// (mustNotOrphan's race, rangerhq-jeu2/cpeh). There s.PaneID would be a
	// pane the rest of this function's m — agent, runtime, cage, envs, and
	// the writeMeta below — no longer describes, so it refuses and lets the
	// next pass read one consistent meta.
	//
	// It costs one listing on a path that only runs when a persona's CLI has
	// already died; typing a persona command into somebody else's pane costs
	// their session, and AgentTarget's error does not tell the two apart.
	s, err := b.Resolve(name)
	if err != nil || s.Foreign || s.WorkspaceID != m.Workspace {
		return false, nil
	}
	if _, err := b.AgentTarget(name); err == nil {
		return false, nil // an agent is there after all
	}
	// A real relaunch from here down — one of ADR 0025 §4's fold points.
	// The old container is gone (its CLI crashed or exited, which is why
	// this path fired at all) but the spool it wrote to is a host file and
	// outlives it; fold whatever it holds before a new container starts
	// appending to the same path. Best effort, same as every other fold
	// site: a fold failure must not block reviving a dead CLI.
	if err := b.App.FoldRefusalsSpool(m.Agent, name); err != nil {
		b.warn("fold refusals spool for %s: %v\n", name, err)
	}
	ag, err := b.App.LoadAgent(m.Agent)
	if err != nil {
		return false, err
	}
	if err := ag.EnsureMemoryDir(); err != nil {
		return false, err
	}
	// Same runtime the session was created for (an override at creation
	// must survive a crash restart), rendered exactly as CreateSession did.
	rt, err := b.App.LoadRuntime(m.Runtime)
	if err != nil {
		return false, err
	}
	// ADR 0013 §1 property 3's third arm, and the only one that types into a
	// pane that already exists (ranger-base-enmu2).
	//
	// Everything above this line read the session as "the CLI died": the
	// workspace is alive, the launch is past its grace, the pane is this
	// meta's own, and AgentTarget found no agent. On every runtime herdr can
	// name, that last fact is the evidence — a CLI that exited leaves a bare
	// shell still carrying the launch env, so re-typing the line there is a
	// full persona restart (rangerhq-vk2). On a runtime herdr CANNOT name it
	// is evidence of nothing: `agent_not_found` is what such a session reads
	// as while its CLI sits there perfectly healthy, so the line would be
	// typed into a live TUI's composer as a chat turn. That is this gap's
	// worst end, and the one the ADR block was written from.
	//
	// It is asked at the first line where the runtime is known, which is also
	// above the meta write that re-stamps `launched:` and above every render
	// and the typing itself. A refusal must not bump that stamp: it is the
	// grace this path measures, and moving it would hide the refusal behind
	// "too young to relaunch" on the next pass.
	//
	// Unconditional, because this path has one caller and it is the
	// unattended one (dispatch.launchSession) — there is no interactive arm to
	// hold the ADR 0015 §3 asymmetry open here. The error is plain, so
	// launchSession's `return launched{}, err` reaches fire's default arm and
	// benches the slot for the pass.
	// NoManifest() and not Refuses(): this arm refuses on a `reported`
	// runtime too (ADR 0061 D3.4). There the signal is the AUTHORITY's
	// silence rather than herdr's ignorance, and it is if anything a weaker
	// reason to believe a CLI died — a live pane its reporter has not
	// labelled reads identically. The refusal's wording says which of the two
	// it is; the predicate does not care.
	if det := ReadDetection(b.manifests(), rt); det.NoManifest() {
		return false, DetectionRetypeRefusal(rt, det, name)
	}
	m.Launched = time.Now()
	if err := b.writeMeta(m); err != nil {
		return false, err
	}
	tier := m.Tier
	if tier == "" {
		tier = b.App.ResolveTier("", ag)
	}
	if _, err := b.App.RenderSkillsFor(ag, rt, m.Dir); err != nil {
		return false, err
	}
	// ADR 0062 D1 on the one other path that renders a persona line, and
	// re-rendered rather than trusted for the reason everything else here
	// is: this re-types a full persona command into a live pane, the PID is
	// re-read from disk, and a mode file carrying the PID as it was two
	// days ago would revive the session as a persona nobody edited.
	if _, err := b.App.RenderPersonaModeFor(ag, rt, m.Dir); err != nil {
		return false, err
	}
	// Does this relaunch really run inside the L4 cage? One local, read by
	// the trust seed below, by PrepareSessionHead and by the cage wrap at
	// the foot of this function (ranger-base-r9slg). planLaunch keeps one
	// `caged` for the same reason: the detach decision and the wrap have to
	// describe one session, and two spellings of it is a seat detached for a
	// wall it is not behind, or behind one it was not detached for.
	caged := m.Cage == CageContainer && b.App.ContainerAvailable()
	// Same reason as the launch, and the same reason RelaunchAgent renders
	// everything else again rather than trusting the meta: this re-types a
	// full persona command into a live pane, so it has to arrive at a
	// promptable screen (rangerhq-w4uf). Idempotent — a dir seeded at
	// launch costs this path one read.
	if !caged {
		if _, err := SeedClaudeTrust(b.ClaudeConfig, rt, m.Dir); err != nil {
			return false, err
		}
	}
	// The same roots planLaunch names, from the same resolver, for the same
	// reason: a self-sandboxing runtime confines writes to its workspace, so
	// unnamed the store of record, that store repo's git dirs and this
	// tree's own are all denied — a revived session is back in the
	// ranger-base-0fb shape, silent beads and a `bd close` that cannot land
	// (ranger-base-qdtw). This path is on the unattended one
	// (dispatch.launchSession), and ADR 0013 §4's reachability row does not
	// cover it: the row runs at CheckParity time against the LAUNCH line,
	// and a relaunch renders its own. Two spellings of "writable" is a
	// crashed CLI coming back degraded with nothing saying so.
	// m.Model rides through for the same reason the runtime and tier do: a
	// relaunch revives THE SAME session, and an exact-model canary that came
	// back on its tier's model would be a launch the operator never asked
	// for wearing a record that says otherwise (ADR 0053 D4). "" on every
	// ordinary session renders what it always did.
	// A relaunch renders its own line, so it prepares the GIT_CONFIG_GLOBAL
	// snapshot as planLaunch does (ranger-base-161t2).
	if err := PrepareGitGlobalSnapshot(); err != nil {
		b.warn("posse: DEGRADED: no read-only snapshot of the global git config for %s: %v — its `git config --global` writes the operator's file (ranger-base-161t2)\n", name, err)
	}
	inner := ag.RenderCommandForModel(rt, b.App.ResolveRuntime("", ag), tier, m.Model, launchWritableRoots(m.Dir)...)
	// The launch's root refusal on the one other path that renders a
	// persona line (ranger-base-k62e). Reachable for the reason PIDVoided is
	// — the roots are re-resolved from the box as it is NOW, so a link that
	// went dangling while the session ran arrives here — and this path
	// retypes into a LIVE pane, where the alternative is a revived session
	// in which every command fails.
	if err := writableRootRefusal(m.Agent, rt, inner); err != nil {
		return false, err
	}
	// Same refusal as planLaunch's, on the one other path that renders a
	// persona line (ranger-base-64qx). It is reachable even though the
	// create was refused: a PID edited after its session opened is
	// re-rendered here, and this path retypes into a LIVE pane, so without
	// it a crashed CLI comes back as a session with no persona in it.
	// PIDVoided's sibling on this path too (ADR 0062 D3): the template
	// carrying no channel at all, rather than the line naming a flag that
	// voids one. Reachable for the same reason — the PID and the runtime
	// file are both re-read from disk, so a {file} edited out of either
	// since the session opened arrives here — and unconditional for the
	// reason the detection re-type refusal is: this path has one caller and
	// it is the unattended one, so there is no interactive arm to hold ADR
	// 0015 §3's asymmetry open.
	if own := b.App.ResolveRuntime("", ag); len(rt.PIDChannels(ag.LaunchTemplate(rt, own))) == 0 {
		return false, PIDChannelRetypeRefusal(m.Agent, rt, name, ag.LaunchTemplateWhere(rt, own))
	}
	if f := rt.PIDVoided(inner); f != "" {
		return false, Die("%s: the rendered %s line names %s, which makes %s discard the PID — refusing to retype a persona session that would carry none (ranger-base-64qx)", m.Agent, rt.Name, f, rt.Name)
	}
	// The same measured guarantee as the launch's (ADR 0053 D1), on the one
	// other path that renders a persona line. Reachable for the same reason
	// PIDVoided is: the PID and the runtime file are re-read from disk, so a
	// {model} edited out of either since the session opened arrives here —
	// and this path retypes into a LIVE pane, where the alternative is a
	// canary silently coming back on its tier's model.
	if m.Model != "" {
		if want := rt.ExactModelText(m.Model); want == "" || !strings.Contains(inner, want) {
			return false, Die("%s: the rendered %s line does not carry --model %s — refusing to retype the canary session %s on its tier's own model (ADR 0053 D1)", m.Agent, rt.Name, m.Model, m.Name)
		}
	}
	// ADR 0076 D6/D7/D8 on the one other path that renders a persona line
	// (ranger-base-8gh58), through the same function planLaunch asks. It is
	// reachable for the reason every refusal above it is — the PID, the
	// runtime file and the box are all re-read here — and it has one of its
	// own: the ask is asked AGAIN rather than its answer remembered, because
	// trust binds to the hash of the declaration asked about, and this
	// re-render can name a different posse binary (an upgrade since the
	// launch) or meet a hook somebody added to the session dir while the
	// session ran. A revived codex carrying the launch's old trust would be
	// a seat on the review dialog; one carrying no declaration at all would
	// be a seat posse cannot read.
	//
	// The refusal is unconditional here, as the detection and PID-channel
	// re-type refusals are and for their reason: this path has one caller
	// and it is the unattended one, so there is no interactive arm to hold
	// ADR 0015 §3's asymmetry open.
	if inner, err = b.App.RexReportLine(rt, name, m.Dir, inner, b.warnWriter()); err != nil {
		return false, err
	}
	// The same question planLaunch asks, through the same function
	// (ranger-base-179hy). Spelled inline here until it was found drifted
	// from the predicate e241b14 extracted for exactly these two sites: the
	// copy had no `rt != nil` arm, and — worse — nothing tied it to the
	// refusal the answer is FOR, twenty lines below.
	// Which HEAD this session's tree works on, on the one other path that
	// renders a persona line (ranger-base-pe5g5, ranger-base-r9slg). The
	// create asks this where the tier is resolved and this asks it here, for
	// the identical reason: WallPrefix two lines below and WrapInCage at the
	// foot of the function both read the tree's HEAD to decide the git grant,
	// so a render that runs before the detach writes the refs/heads grant
	// that slice exists to take out — and the file it writes is what the
	// seat then runs behind for its whole life.
	//
	// Reachable although the create detaches: the two states that arrive here
	// attached are a seat launched by a posse from before pe5g5 and a seat
	// that ran `git checkout <branch>` in its own tree, which is the move the
	// work prompt warns against in words (dispatch.go). Both are relaunched
	// by THIS binary, so this is the line that decides what their wall says.
	//
	// The tree is rebuilt from the meta because the meta is the only record
	// of it this path has — Repo and Branch are what the create wrote there
	// for exactly the readers that cannot call EnsureSessionTree again. Both
	// empty is a session in the shared checkout, where there is no session
	// head to prepare and PrepareSessionHead would answer nil anyway; asking
	// here keeps the shared checkout out of a function that detaches.
	if m.Repo != "" && m.Branch != "" {
		tree := &SessionTree{Repo: m.Repo, Path: m.Dir, Branch: m.Branch}
		if err := PrepareSessionHead(tree, caged || wallRendered(m.Cage, rt), caged, b.warnWriter()); err != nil {
			return false, err
		}
	}
	if wallRendered(m.Cage, rt) {
		if err := b.App.MCPConfigWallRefusal(ag, rt, m.Dir, inner); err != nil {
			return false, err
		}
		pre, err := b.App.WallPrefix(ag, rt, m.Dir)
		if err != nil {
			return false, err
		}
		inner = pre + inner
	}
	// Same shape as CreateSession, and for the same reason: at the container
	// tier the wall is rendered inside the cage, so the host's gate prefix
	// never goes on the line. The workspace still carries the launch env, so
	// the engine's `-e NAME` forwards find the same values they did then;
	// the env sets are re-read for their names (and for the credential
	// check, which must refuse a relaunch exactly as it refused the launch).
	//
	// The names are re-read on BOTH arms now (ranger-base-az23f): the
	// container forwards them with `-e NAME`, and the shims arm asks the
	// same list ADR 0042 D2's credential precondition asks. A set that has
	// gone missing since the launch refuses here for the same reason it
	// refuses there — a revived session whose env the meta no longer
	// describes is the thing this whole function re-renders to avoid.
	var vars []EnvVar
	for _, n := range strings.Split(m.Envs, "+") {
		if n == "" {
			continue
		}
		vs, err := b.App.EnvSetVars(n)
		if err != nil {
			return false, err
		}
		vars = append(vars, vs...)
	}

	// The credential-dir refusal planLaunch makes, on the one other path
	// that renders a persona line (ranger-base-179hy). Reachable for the
	// same reason the mint check below is: the sets are re-read BY NAME, so
	// a CLAUDE_CONFIG_DIR (or CLAUDE_SECURESTORAGE_CONFIG_DIR) exported into
	// one after the session opened arrives here — and the profile above was
	// re-rendered from the LAUNCHER's environment, which never saw it. This
	// is the UNATTENDED path (dispatch.launchSession), so it is the one
	// where nobody is present to read the refusal that never came and the
	// revived runtime just writes its credential outside the wall.
	if err := credentialDirEnvSetRefusal(m.Cage, rt, vars); err != nil {
		return false, err
	}
	cmd := inner
	if caged {
		// No prompt file: a relaunch restarts a persona whose CLI died, it
		// does not re-dispatch the bead (ADR 0013 §2 — resume is a typed
		// prompt into a live session, never a second argv delivery).
		if cmd, err = b.App.WrapInCage(ag, rt, m.Name, m.Dir, inner, CageEnvNames(vars), ""); err != nil {
			return false, err
		}
	} else {
		var gatesDir string
		if cmd, gatesDir, _, err = b.App.WrapWithGates(m.Agent, rt, ag.Deny, m.Dir, inner); err != nil {
			return false, err
		}
		// Same precondition as planLaunch's, on the one other path that
		// renders a persona line (ranger-base-az23f, the shape
		// ranger-base-64qx set for this exact pair). This is the UNATTENDED
		// path — dispatch.launchSession — so it is the one where nobody is
		// present to read a refusal that never came. Reachable even though
		// the create was refused: the PID is re-read from disk, so a deny
		// added to it after the session opened arrives here first, and the
		// env SETS are re-read by name, so a mint edited or rotated out of
		// one since the launch does too. Either way the alternative is a
		// crashed CLI coming back as a session that cannot authenticate.
		if err := CheckCredGate(m.Agent, rt, ag.Deny, filepath.Join(gatesDir, "bin"), CageEnvNames(vars)); err != nil {
			return false, err
		}
	}
	// Same limit as the launch: this pane's shell has long since started, so
	// canonical mode is not the wall here — but the tty is still one, and a
	// line long enough is lost on a settled pane too (rangerhq-ybec).
	line, err := b.App.PaneLine(m.Name, cmd)
	if err != nil {
		return false, err
	}
	if err := b.Mux().Start(s.Seat(), line); err != nil {
		return false, err
	}
	return true, nil
}

// RuntimeTierTag is the listing suffix for a persona session: "" for the
// defaults (claude/strong), else "@runtime/tier" so the cockpit shows what
// the persona runs on and at what spend (ADR 0002/0003).
//
// The tier half is the DISPLAY tier (ADR 0013 §6), not the resolved one: a
// session dispatched at `standard` on grok reads `@grok/default`, because
// grok maps no model id and the name would otherwise be a guarantee nobody
// makes. That is also why this is a method — the mapping is a property of
// the runtime, and a declared runtime's map lives under RHQ_HOME.
//
// The suppression is keyed on the DISPLAYED tier too. Only a mapped
// `strong` on claude renders "" here; a default tier that stopped being
// mapped would surface as a tag rather than vanish into the empty string,
// which is the direction this section exists to protect.
// RuntimeTierModelTag is RuntimeTierTag for a session that named an EXACT
// model (ADR 0053 D4): "@<runtime>/<tier>=<model>". A record with no
// `model:` — an ordinary session, or one written before the field existed —
// falls through to RuntimeTierTag and renders exactly as it always has.
//
// Two things the tag does differently when a model is named, both because
// the model is the fact on display:
//
//   - it is never suppressed. The default pair renders "" precisely because
//     it says nothing; "@claude/strong=some-id" says the one thing an
//     operator needs to see, so hiding it would hide the canary.
//   - the tier is the operator's own word, not DisplayTier's. §6 rewrites an
//     unmapped tier to `default` so a tier name is not read as a guarantee
//     about a model — here the model is named outright, so there is no
//     guarantee to protect and rewriting would only hide what was typed.
func (a *App) RuntimeTierModelTag(runtime, tier, model string) string {
	if model == "" {
		return a.RuntimeTierTag(runtime, tier)
	}
	if runtime == "" {
		runtime = DefaultRuntime
	}
	if tier == "" {
		tier = DefaultTier
	}
	mark := ""
	if a.RuntimeUnknownModel(runtime) == UnknownModelSwap {
		// MEASURED on this runtime: an id it does not know is answered by
		// its own default, silently. So the recorded id is what posse was
		// asked for and may not be what is answering, and the row says so
		// (ModelUncheckedMark, ranger-base-jzm04). Nothing here reads the
		// session — this is the declaration rendered, and the record is
		// still the only store (ADR 0053 D4).
		mark = ModelUncheckedMark
	}
	return "@" + runtime + "/" + tier + ModelTag(model) + mark
}

func (a *App) RuntimeTierTag(runtime, tier string) string {
	if runtime == "" {
		runtime = DefaultRuntime
	}
	if tier == "" {
		tier = DefaultTier
	}
	shown := a.DisplayTier(runtime, tier)
	if runtime == DefaultRuntime && shown == DefaultTier {
		return ""
	}
	return "@" + runtime + "/" + shown
}

func dedupeStrings(in []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range in {
		if x != "" && !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

func (b *HerdrBackend) KillSession(name string) error {
	_, err := b.KillSessionAndLand(name)
	return err
}

// NoteBead records which bead a session is working (ADR 0013 §4), for a
// session this pass did not create and so did not stamp at launch. It is a
// pointer and only a pointer — the bead's own store still answers for its
// status — so writing it back costs nothing when it is already right, and
// a session with no meta is not one posse made and gets none.
func (b *HerdrBackend) NoteBead(name, id string) {
	m, ok := b.readMeta(name)
	if !ok || id == "" || m.Bead == id {
		return
	}
	m.Bead = id
	_ = b.writeMeta(m)
	// The branch keeps its own copy, because the meta does not survive a
	// kill and the tree does (worktree.go beadKey, ranger-base-nurl). Same
	// best-effort rule as the write above.
	if m.Repo != "" && m.Branch != "" {
		_ = recordBead(m.Repo, m.Branch, id)
	}
}

// NoteBeadFromPrompt is NoteBead for a hand-dispatch (`posse prompt <name>
// "<text>"`, ranger-base-v674's second gap): that path never gets a bead id
// argument, so a session someone launched by hand with `posse new` and then
// worked with `posse prompt` never carries the `bead:` pointer autoReapPass
// needs, and sits forever (s.Bead == "" is skipped there on purpose — a
// session with no bead pointer is not Dial F's to judge). It parses the same
// "Work beads issue <id> …" header dispatch's own prompts always carry
// (workPromptRe, shared with the cost scanner and turn-failure reader) and
// stamps only when the text matches; an operator just chatting with a
// session leaves its bead pointer untouched.
func (b *HerdrBackend) NoteBeadFromPrompt(name, text string) {
	if bead, ok := BeadFromWorkPrompt(text); ok {
		b.NoteBead(name, bead)
	}
}

// MarkPrompted records that a work prompt was just sent to this session
// (ADR 0011 §3) — the persisted half of PromptGrace, so the next reader is
// any launcher rather than only this process.
//
// Best effort, deliberately: a prompt that landed must never be reported as
// a failure because its record could not be written, and a session posse did
// not create has no record to write. The cost of a missed write is the
// behaviour that shipped before this — the in-process map still holds — so
// failing quiet here degrades to the old guard rather than to none.
//
// Callers hold the launcher lock (ADR 0011 §1), which is what makes the
// read-modify-write safe: no other launcher is between this read and write.
func (b *HerdrBackend) MarkPrompted(name string, at time.Time) {
	m, ok := b.readMeta(name)
	if !ok || at.IsZero() || at.Before(m.Prompted) {
		return
	}
	m.Prompted = at
	_ = b.writeMeta(m)
}

// RunHolder is the holder join as a LOOKUP (ADR 0011 §3): the live session
// whose own run record says it was created to work this bead in this repo.
//
// It replaces asking herdr about a name pattern. A name answers "is there a
// session that WOULD be called this", which is a guess about who holds the
// bead — the lwx/v330 class, where a holder living under the other name in
// the join went unseen and dispatch launched a twin beside it. `bead:` is
// what dispatch itself wrote at create, so the record answers directly.
//
// The CHECKOUT is compared, not the working directory: one bead id is only
// unique within its repo, and a per-session worktree's Dir is not the repo
// dispatch names (rangerhq-09o2), so the record's repo: is what a dispatch
// dir matches against. Foreign sessions carry no record and never match. A
// session with no agent (Status "") still matches: it holds the bead and is
// relaunched in place, which is exactly what the name walk did.
//
// The persona is part of the key because it is part of both names this
// replaces — a session is <persona>'s slot or <persona>'s bead session, and
// a record pointing at somebody ELSE's session is not the join's answer: it
// is a session running another PID, and prompting it with this bead's work
// would be the reassignment nobody asked for.
func (b *HerdrBackend) RunHolder(dir, persona, bead string) (*HerdrSession, bool) {
	if dir == "" || persona == "" || bead == "" {
		return nil, false
	}
	sessions, err := b.Sessions()
	if err != nil {
		return nil, false
	}
	for i := range sessions {
		s := &sessions[i]
		if !s.Foreign && s.Bead == bead && s.Agent == persona && s.Checkout() == dir {
			return s, true
		}
	}
	return nil, false
}

// CrewHolder is ADR 0030 §1's tiebreak: the assignee's own live conversation
// in the bead's repo, asked only at the one moment a claim is genuinely
// ambiguous — an in_progress bead no live session holds under any name (run
// record, Dial F name, slot). The typed route (a crew session made and
// worked by hand) stamps no `bead:` and carries no naming-convention name,
// so RunHolder and the name walk both come back empty for it; this is the
// question that comes next, and only next — callers ask it after those have
// already answered "nobody", never in place of them.
//
// First match, same shape as RunHolder: a live session's Crew mark, its
// Agent, and its Checkout against the repo. Not keyed to the bead, because
// the whole point is that this session carries no pointer to one — asking
// "does the assignee have ANY live conversation here" is the question
// ADR 0030 answers, not "does this one name the bead".
func (b *HerdrBackend) CrewHolder(dir, persona string) (*HerdrSession, bool) {
	if dir == "" || persona == "" {
		return nil, false
	}
	sessions, err := b.Sessions()
	if err != nil {
		return nil, false
	}
	for i := range sessions {
		s := &sessions[i]
		if s.Crew && s.Agent == persona && s.Checkout() == dir {
			return s, true
		}
	}
	return nil, false
}

// Checkout is the repo a session's work belongs to: the checkout its own
// worktree hangs off, or its working directory when it shares one.
func (s *HerdrSession) Checkout() string {
	if s.Repo != "" {
		return s.Repo
	}
	return s.Dir
}

// ForeignKillRefusal is the one sentence every destructive path says about a
// foreign row, and the check itself: nil for a session this home owns, the
// refusal for one it does not.
//
// A foreign row is a live herdr workspace this RHQ_HOME holds no session
// meta for — another instance's session, or a workspace made in herdr by
// hand. The meta dir is the ownership record (ADR 0012's instance
// boundary), so its absence is not "an unmanaged row we may tidy": it is
// the whole evidence that the row is somebody else's. Read-only paths keep
// the fallback — peek, focus and the listing exist to show the whole herd —
// and only the paths that END something ask this.
//
// It names the workspace id because the name is precisely what is NOT
// unique across instances: the id is what an operator carries to `herdr
// workspace list` or to the other home to find out whose it is.
//
// The override is a flag rather than a prompt because destructive paths run
// unattended (plugin/autostart.sh replaces a restored husk by killing it by
// name), and a caller that means it must be able to say so in the command
// itself. autostart deliberately does NOT say it: its husk replacement aims
// at this home's own session, so on a shared server the refusal is the
// right outcome and surfaces as its existing "still present after kill —
// not started".
//
// What no override can repair is the other side's bookkeeping: the owning
// home's state/herdr/<name>.yaml still points at the workspace this just
// closed, and that file is outside this home — its own next listing prunes
// it (prunable, ADR 0011 §2). One more reason the refusal, not the
// override, is the default.
func ForeignKillRefusal(s *HerdrSession) error {
	if s == nil || !s.Foreign {
		return nil
	}
	return Die("NOT killed: %s is a foreign workspace (%s) — this posse home holds no session meta for it, so it belongs to another instance or was made in herdr by hand; close it where it lives, or `posse kill %s --foreign` to close it from here anyway", s.Name, s.WorkspaceID, s.Name)
}

// KillLanding is what a kill did with a session's own git worktree
// (rangerhq-09o2). Nil Tree means the session shared the checkout — every
// session before per-session worktrees, and every crew session — and there
// was nothing of its own to land.
type KillLanding struct {
	Tree  *SessionTree
	Merge MergeOutcome
	Kept  string // why the worktree was left in place ("" = it was removed)
	// Memory is what the kill did with the persona's standing orders
	// (ranger-base-qxvh). Nil is the quiet majority: no persona, no memory
	// dir, or nothing in it a commit does not already hold.
	Memory *MemoryLanding
}

// KillSessionAndLand ends a session and retires the tree it worked in: kill
// the workspace, merge the session branch onto the repo's branch, then
// remove the worktree and the branch.
//
// The order is deliberate. The kill goes first, so nothing is still writing
// into the tree while it is being read; the merge goes before the removal,
// so the removal has nothing left to destroy; and the removal REFUSES while
// anything would be lost — uncommitted files, or commits the repo's branch
// does not have — because a session worktree is the only copy of what is in
// it. A reap that destroys work is the failure this whole feature exists to
// prevent, so a kill that cannot land its work keeps the tree and says so.
//
// It never forces. An operator who really wants a tree with unmerged work
// gone can say so to git, which is a decision a human should have to make
// in their own words.
func (b *HerdrBackend) KillSessionAndLand(name string) (*KillLanding, error) {
	return b.killAndLand(name, KillOpts{})
}

// ForceKillSessionAndLand is the same kill with the ADR 0013 §4 reap guard
// stood down: the operator has read the refusal and said kill it anyway.
// Nothing else changes — the landing still refuses to destroy a tree that
// holds work (RemoveSessionTree), so a forced kill of a dirty session
// worktree still keeps the tree and says so.
func (b *HerdrBackend) ForceKillSessionAndLand(name string) (*KillLanding, error) {
	return b.killAndLand(name, KillOpts{Force: true})
}

// KillSessionAndLandOpts is the same kill with every refusal the operator
// may stand down spelled out — the form `posse kill` itself calls, since it
// is the one caller that has flags to carry.
func (b *HerdrBackend) KillSessionAndLandOpts(name string, o KillOpts) (*KillLanding, error) {
	return b.killAndLand(name, o)
}

// KillOpts is the consent a kill was given: one field per refusal it may
// stand down, and the zero value refuses both ways. They are separate flags
// because they are separate facts, and reading one refusal is no evidence
// about the other: --force says "I have looked at MY session's unfinished
// work", --foreign says "I mean the row that is not this home's". A foreign
// row carries no meta and so never reaches the reap guard at all, which is
// exactly why --force must not carry it — a flag typed from habit about
// one's own dirty tree would otherwise close another instance's live agent
// (rangerhq-selx).
type KillOpts struct {
	Force   bool // ADR 0013 §4's reap guard: dirty tree + open bead is killed anyway
	Foreign bool // the ownership refusal: a workspace this home holds no meta for is closed anyway

	// Land spends one bounded turn asking the agent to write its lessons
	// down before the workspace closes — relaunch's landing turn, on the
	// path that actually destroys sessions (ranger-base-qxvh).
	//
	// It is opt-IN at this layer and opt-OUT at the command line
	// (`posse kill --no-land`), and the asymmetry is deliberate. A turn is
	// real tokens and real minutes, and two of this method's callers cannot
	// afford either: the cockpit runs a kill on its single select loop,
	// where a ten-minute turn is a frozen TUI, and the auto-reaper runs
	// inside a dispatch pass, where N of them in a row is the fleet stalled
	// behind a sweep. Both reap sessions whose bead is CLOSED and whose
	// agent has settled — a persona that already ran its own wrap-up — so
	// what they need from this feature is the COMMIT, which is not optional
	// and happens on every kill regardless of this field. `posse kill` by
	// hand is the one caller that catches a session mid-anything, which is
	// where a turn earns what it costs.
	Land bool
	// Timeout bounds that turn (0 → DefaultLandTimeout, relaunch's own
	// bound for the same turn with the same prompt).
	Timeout time.Duration
	// Out is where the turn's progress is said. A kill that has become slow
	// must say why while it is being slow; nil says nothing, which is what
	// every caller that does not take a turn wants.
	Out io.Writer
}

func (b *HerdrBackend) killAndLand(name string, opts KillOpts) (*KillLanding, error) {
	// Before anything: the meta is the only record of which tree and branch
	// belong to this session, and the kill below deletes it (ADR 0011 §3).
	m, hadMeta := b.readMeta(name)

	// The reap guard, before the workspace is closed and before the meta is
	// dropped: a session still holding an open bead over an uncommitted
	// tree is not killed (ADR 0013 §4, reapguard.go). It runs on the shared
	// checkout too, which is where the near-miss was — there is no session
	// branch there for the landing below to refuse over.
	if hadMeta && !opts.Force {
		if why := b.ReapRefusal(m); why != "" {
			return nil, Die("NOT killed: %s — look first (posse attach %s), or `posse kill %s --force`", why, name, name)
		}
	}

	s, err := b.Resolve(name)
	if err != nil {
		return nil, err
	}
	// The ownership check (rangerhq-selx), after the row is found and
	// before it is closed. Resolve falls back to foreign workspaces by
	// label on purpose, and for `posse peek`/`posse prompt` that is the
	// point — but a destructive path that follows the fallback closes a
	// live agent belonging to whoever does own it. Measured across two
	// RHQ_HOMEs on one herdr: instance A's `posse kill m1-collide` closed
	// instance B's workspace, exit 0, no warning.
	//
	// Ordered after the reap guard above rather than before it, because
	// the guard reads the meta and Resolve is what makes a row foreign.
	// The two overlap on one board only — a meta whose workspace is
	// missing from this listing while a stranger's row wears its label
	// (rangerhq-yt1p/9nso) — where the guard may speak first. Both refuse,
	// and neither closes anything, which is the property that matters.
	if !opts.Foreign {
		if err := ForeignKillRefusal(s); err != nil {
			return nil, err
		}
	}

	// The landing turn, while the agent is still alive and before anything
	// is closed (ranger-base-qxvh). It is gated on the persona having
	// memory that no commit holds, which is one `git status` and is the
	// difference between a feature that lands what exists and one that
	// taxes every reap for a turn with nothing to say. The cost of that
	// gate is named where it is paid: a session that learned something and
	// never wrote a line of it down is not prompted to.
	//
	// A turn that does not settle inside the bound stops the kill, exactly
	// as it stops a relaunch. The alternative is closing a workspace whose
	// agent may be mid-commit, which is the loss this whole path exists to
	// prevent — and a kill that refuses says so and names both ways
	// through, where a kill that quietly skipped the turn would not.
	if opts.Land && hadMeta && m.Agent != "" && len(b.App.MemoryDirtyPaths(m.Agent)) > 0 {
		timeout := opts.Timeout
		if timeout <= 0 {
			timeout = DefaultLandTimeout
		}
		w := opts.Out
		if w == nil {
			w = io.Discard
		}
		settled, refusal, err := b.landThePlane(w, m, timeout, KillLandingPrompt(m), "closing anyway")
		if err != nil {
			return nil, err
		}
		if !settled {
			// The evidence under the sentence (landrefusal.go,
			// ranger-base-4yefx): the reading this refusal was taken on,
			// what the pane is holding, and — the clause only a kill can
			// add — whether a kill would take anything, which is what makes
			// `--no-land` a decision rather than a guess. MEASURED
			// 2026-11-23: this sentence without them cost two refusals and
			// 30 minutes on a seat whose turn had ended ~41h earlier.
			return nil, Die("NOT killed: %s is still working after %s — let it finish and kill it again (or --timeout %s, or --no-land to close it without the turn)%s",
				name, timeout, (2 * timeout).String(), landRefusalTail(b.landRefusalKillLines(m, refusal)))
		}
	}

	if err := b.Mux().Close(s.Seat()); err != nil {
		return nil, err
	}
	if !s.Foreign {
		os.Remove(b.metaPath(name))
		b.App.DropPaneLine(name)
		// ADR 0052 D2: the session's rendered hooks dir goes with its other
		// per-session records. Nothing outside the session ever reads it —
		// only that session's env named it — and leaving it would leave a
		// stale render of a wall no live session is behind. A foreign row is
		// another home's session and its dir is that home's to remove.
		b.App.RemoveSessionHooks(name)
	}
	l := &KillLanding{}
	if !hadMeta || s.Foreign {
		return l, nil
	}
	// A session close is one of ADR 0025 §4's fold points: whatever the
	// inner shims wrote to this session's spool after the last sweep, fold
	// it in now rather than leave it for the next pass to find. Best
	// effort, the same as the sweep's own — a fold failure is not a reason
	// to fail a kill that has already closed the workspace.
	if err := b.App.FoldRefusalsSpool(m.Agent, name); err != nil {
		b.warn("fold refusals spool for %s: %v\n", name, err)
	}
	// The commit, after the workspace is closed and so after the last
	// writer to that file is gone. It runs on every kill — --no-land, the
	// cockpit, the auto-reaper — because it is the durability this bead is
	// about and it costs one git process; only the TURN above is optional.
	// A foreign row is somebody else's session and carries no persona of
	// ours, which is why it returns above this line.
	l.Memory = b.App.LandPersonaMemory(m.Agent, "posse kill "+name, m.Bead)
	t := SessionTreeOf(m)
	if t == nil {
		return l, nil
	}
	l.Tree = t
	// The landing gate (landgate.go, ranger-base-pqque): the merge below
	// moves the operator's branch, and a bead that is not closed has not
	// released the work it would move. Before the lock, because a kill that
	// is not going to land has no reason to wait on a pass to finish.
	//
	// noteUnlandedOnKill is not skipped in substance by returning here: its
	// two records are both about a CLOSED bead's tree, and both need an
	// outcome carrying dirt or an obstacle — neither exists when no merge
	// was attempted, so it would return at its own first line.
	if why := b.landRefusal(m, t); why != "" {
		l.Kept = why
		return l, nil
	}
	// Moving the repo's branch is a launcher act (ADR 0011 §1) — the same
	// check-then-act against a store a dispatch pass is also writing. The
	// lock is taken around the landing ONLY, never around the kill: a kill
	// must stay instant, and nothing about closing a workspace is shared.
	//
	// And it is taken WITHOUT waiting. The cockpit's `k` runs this on the
	// TUI's single select loop, where blocking behind a firing pass would
	// freeze the cockpit for as long as the pass holds the lock. Losing the
	// race costs nothing but time: the tree and its branch are kept, the
	// line says so, and `posse worktrees --land` lands it afterwards. What
	// it must never do is merge unserialized.
	lock, why := tryLockLaunches(b.App)
	if lock == nil {
		l.Kept = why + " — not landed; `posse worktrees --land` finishes it"
		return l, nil
	}
	defer lock.Release()
	o, err := MergeSessionWork(b.App, t)
	l.Merge = o
	// The third site of ADR 0041 §1–§2 (closeddirty.go) and of the merge-back
	// handoff, and the last chance anything has to write either: a close
	// nobody watched whose branch carried no commits is invisible to the
	// sweep, and this is where its tree is finally read. Before the returns
	// below, because a merge that failed leaves the dirt exactly where it was
	// — and after them the reading is gone. The bead is asked fresh, because
	// a kill lands OPEN beads too (the reap guard refuses that pair only up
	// to `--force`), and both records are about a CLOSED bead's tree: a
	// persona's work in progress is not a finding.
	b.noteUnlandedOnKill(m, t, o)
	if err != nil {
		l.Kept = err.Error()
		return l, nil
	}
	if !o.Merged {
		l.Kept = o.Reason
		return l, nil
	}
	if err := RemoveSessionTree(t, false); err != nil {
		l.Kept = err.Error()
	}
	return l, nil
}

// Lines is everything a kill is worth saying out loud, in the order it
// happened: what became of the persona's memory, then what became of the
// session's tree. Empty when neither had anything to report, which is the
// ordinary kill.
//
// It exists because a kill grew a SECOND thing worth reporting
// (ranger-base-qxvh) and Line() can only carry one. Line() stays what it
// was — the tree's sentence — so every caller and test that asks it that
// question still gets that answer.
func (l *KillLanding) Lines() []string {
	if l == nil {
		return nil
	}
	var out []string
	if ln := l.Memory.Line(); ln != "" {
		out = append(out, ln)
	}
	// And a THIRD, for the same reason there is a second: a kill-time landing
	// may reproduce a generated file and commit it on the branch
	// (ranger-base-7h8k4, worktree.go's refreshGeneratedIndex), and a commit
	// nobody in the session typed is one the kill owes a sentence about. In
	// the order it happened — the memory, then the merge, then what became of
	// the tree.
	if ln := l.Merge.RegeneratedNote(); ln != "" {
		out = append(out, ln)
	}
	// And a FOURTH, for the third's reason (ADR 0087 D3, landcheck.go): a
	// kill-time landing can replay the branch and reach the base without the
	// repo's own check judging the result green, and a kill that went quiet
	// about that is the one record of it.
	if ln := l.Merge.LandCheckWarning; ln != "" {
		out = append(out, ln)
	}
	// And a FIFTH, for the fourth's reason one step further on (ADR 0104 D3):
	// a kill-time landing can reach the base and still fail to put the
	// session's own branch or tree on it, and the kill record is the one place
	// that would say so.
	if ln := l.Merge.SessionWarning; ln != "" {
		out = append(out, ln)
	}
	if ln := l.Line(); ln != "" {
		out = append(out, ln)
	}
	return out
}

// Line is the one sentence a kill's TREE landing is worth saying out loud.
// "" when the session had no tree of its own and there is nothing to report.
func (l *KillLanding) Line() string {
	if l == nil || l.Tree == nil {
		return ""
	}
	t := l.Tree
	switch {
	case l.Kept != "" && len(l.Merge.Equivalent) > 0:
		// The merge found nothing to land and RemoveSessionTree still
		// refused. Since ranger-base-as19 that is every equivalence whose
		// evidence is not a measurement of CONTENT (measuredOnBase), and
		// there are two of those: git's `-x` trailer, which records a
		// human's decision, and a replay paired by author identity, author
		// date and subject (ranger-base-emgdb), which is an identity match.
		// Neither can say what the landing kept, so the branch stays the
		// last copy of its patches. Both facts, in that order, so the
		// refusal reads as the belt it is rather than as lost work
		// (ranger-base-g2xf).
		return fmt.Sprintf("%s KEPT: %s; %s", AbbrevHome(t.Path), l.Merge.EquivalentNote(), l.Kept)
	case l.Kept != "":
		return fmt.Sprintf("%s KEPT: %s", AbbrevHome(t.Path), l.Kept)
	case l.Merge.Commits == 0:
		return fmt.Sprintf("%s had no commits — worktree and %s removed", AbbrevHome(t.Path), t.Branch)
	default:
		how := "fast-forwarded"
		if l.Merge.Rebased {
			how = "rebased and fast-forwarded"
		}
		return fmt.Sprintf("%d commit(s) %s onto %s; worktree and %s removed", l.Merge.Commits, how, t.Base, t.Branch)
	}
}

// FocusSession is the herdr twin of attach: re-aim the herdr UI at the
// session's workspace (meaningful when you're looking at herdr).
func (b *HerdrBackend) FocusSession(name string) error {
	s, err := b.Resolve(name)
	if err != nil {
		return err
	}
	return b.Mux().Focus(s.Seat())
}

// AgentTarget picks the promptable target for a session: the SEAT of the
// agent herdr has detected inside its workspace (root pane preferred, for
// sessions with several agents). This is the dispatch loop's addressing.
//
// Through the slot's own listing (ADR 0076 §2) and not herdr's `agent list`
// alone, because "which pane holds a runtime" is a question every occupant
// must answer and the seat this returns is what every later verb addresses —
// a herdr-only answer here would make dispatch herdr-only. It costs one
// `workspace list` on top of the `agent list` this used to make: the poll
// loop that calls it (awaitTarget) already pays both through Resolve above,
// so the measured count of `agent list` calls per poll — the countable the
// startup-wait pin reads — is unchanged at two.
//
// IT RETURNS BOTH HALVES (ranger-base-k0hd6). This is the one place
// dispatch's addressing is decided, and it is already holding the pairing:
// the loop below has the listing ROW the pane came out of, so the session
// half costs nothing to carry. Returning the pane alone instead made every
// verb downstream hand the occupant half a Seat and the occupant pay to
// resolve the other half back — on Rex a `session ls` plus a `block ls` per
// session, which the one loop that reads a pane on a timer
// (AwaitPersonaMode, every 250ms through a launch) was paying per poll.
//
// The session id is taken off the ROW and not off `s` above, though the
// filter has just made them equal: the row is where the occupant itself
// paired these two ids, which is the fact being returned.
func (b *HerdrBackend) AgentTarget(name string) (Seat, error) {
	s, err := b.Resolve(name)
	if err != nil {
		return Seat{}, err
	}
	seats, err := b.Mux().List()
	if err != nil {
		return Seat{}, err
	}
	var first Seat
	for _, seat := range seats {
		if seat.Session != s.WorkspaceID {
			continue
		}
		for _, p := range seat.Panes {
			if s.PaneID != "" && p.Pane == s.PaneID {
				return Seat{Session: seat.Session, Pane: p.Pane}, nil
			}
			if first.Pane == "" {
				first = Seat{Session: seat.Session, Pane: p.Pane}
			}
		}
	}
	if first.Pane == "" {
		return Seat{}, Die("no agent detected in session %s (herdr sees no claude/codex/... there yet)", name)
	}
	return first, nil
}

// ─── CLI bodies ──────────────────────────────────────────────────────────────

func (b *HerdrBackend) CmdList(w interface{ Write([]byte) (int, error) }) error {
	// This listing RENDERS the permission mode, so it pays for the pane reads
	// (permissionmode.go, ADR 0035 §3). It is set here rather than by the
	// caller because a `posse list` that silently printed `mode:?` for every
	// row would be the blank this column exists to replace.
	was := b.PaneModes
	b.PaneModes = true
	defer func() { b.PaneModes = was }()
	sessions, err := b.Sessions()
	if err != nil {
		return err
	}
	// WHICH MULTIPLEXER THIS INSTANCE RUNS (ADR 0076 §6), in the one word
	// that was already here: the header has said HERDR since before the slot
	// existed, and on a herdr home it still says exactly that, to the byte.
	// A Rex home says REX, and gets the sentence under it — which is the
	// asymmetry §6 asks for everywhere: the default prints what it always
	// printed, and the occupant that is NOT the default is the one that has
	// to announce itself.
	mux := b.App.MultiplexerName()
	fmt.Fprintf(w, "%s SESSIONS\n", strings.ToUpper(mux))
	if mux != MuxHerdr {
		fmt.Fprintf(w, "  %s\n", b.App.MultiplexerLine())
	}
	if len(sessions) == 0 {
		fmt.Fprintf(w, "  (none)\n")
		return nil
	}
	for _, s := range sessions {
		mark := "○"
		if s.Focused {
			mark = "●"
		}
		status := s.Status
		if status == "" {
			status = "-"
		}
		line := fmt.Sprintf("  %s %s %s  %s", mark, s.Emoji, s.Name, status)
		if s.Agent != "" {
			line += "  🎭" + s.Agent + b.App.RuntimeTierModelTag(s.Runtime, s.Tier, s.Model)
			if tag := CageTag(s.Cage, s.Sockets); tag != "" {
				line += "  " + tag
			}
			if s.Degraded != "" {
				line += "  ⚠️degraded"
			}
			if s.TurnFailure != "" {
				line += "  " + TurnFailureTag
			}
			// What the PANE says the session's permission mode is — the
			// compensating control ADR 0035 §3 names, and never a blank: the
			// three unknowns are three different facts and each renders as
			// its own token (PaneMode.Tag). ADR 0035 §4 governs the wording:
			// this names the mode and nothing else, and the status column to
			// its left stays the separate fact about whether it is blocked.
			line += "  " + s.PermissionMode.Tag()
		}
		if s.Crew {
			line += "  " + CrewTag
		}
		if UnpointedBeadSession(s) {
			line += "  " + NoBeadTag
		}
		if s.Envs != "" {
			line += "  🔑" + s.Envs // names only — never values
		}
		if s.Foreign {
			// A row this home does not own, tagged with the occupant that
			// DOES hold it — on herdr the literal this line has always
			// printed, on Rex the occupant that actually answered. The tag
			// is the whole point of the marker: it says where to go ask.
			line += "  (" + mux + ")"
		}
		fmt.Fprintf(w, "%s\n", line)
	}
	return nil
}

// LaunchRecipe is the herdr twin of the tmux LaunchRecipe: same messages,
// but slot preferences don't exist here — herdr owns layout.
func (b *HerdrBackend) LaunchRecipe(w interface{ Write([]byte) (int, error) }, rname string) error {
	r, err := b.App.LoadRecipe(rname)
	if err != nil {
		return err
	}
	// Before anything on the host moves: the pair that names two launches
	// when posse can open one (CheckRecipeCmdAgent, ranger-base-g27p4). Here
	// and not in LoadRecipe, because `posse recipes` drops a recipe that
	// errors and would list one carrying the pair nowhere at all.
	if err := CheckRecipeCmdAgent(r); err != nil {
		return err
	}
	if b.HasSession(r.Name) {
		fmt.Fprintf(w, "session %s already exists — reusing it\n", r.Name)
		return nil
	}
	err = b.CreateSession(NewSessionOpts{
		Name: r.Name, Dir: r.Dir, Cmd: r.Command,
		Emoji: r.Emoji, Envs: r.EnvFiles, Agent: r.Agent, Runtime: r.Runtime, Tier: r.Tier,
		// A recipe is the operator launching something to sit in (ADR 0008),
		// and one they typed just now (ranger-base-jfe5z).
		Crew: true, ByHand: true,
	})
	if err != nil {
		return err
	}
	m, _ := b.readMeta(r.Name)
	emoji := ""
	if m != nil {
		emoji = m.Emoji
	}
	fmt.Fprintf(w, "launched recipe %s → session %s %s\n", rname, emoji, r.Name)
	fmt.Fprintf(w, "focus it with: posse attach %s\n", r.Name)
	return nil
}
