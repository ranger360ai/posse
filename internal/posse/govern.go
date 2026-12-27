package posse

// The governance surface: where "needs a human" is raised.
//
// Design: ADR 0029 §1-2 (docs/adr/0029-governance-surface.md, restating the
// archive's governance-surface ADR; bead rangerhq-81y0, from archive bead
// rangerhq-e37c; amended for G9 by the coordinator-is-not-a-lane ADR,
// restated here as ADR 0033). The design's
// two load-bearing lines are quoted where they decide something below.
//
// **Facts get computed, decisions get beads.** A governance condition is a
// checkable fact — computable by any process, twice, with the same answer —
// never a judgement. Conditions are level-triggered and heal (an approval
// gets clicked, a window cools), so they are computed live from the store
// that owns each one and never written down. Decisions — a question, a risk
// acceptance, a REFUSE needing an operator call — are durable work items and
// are already bead-shaped (`-l question`, `-l risk`); that stays the only way
// a governance item enters the queue. There is deliberately no attention
// file and no attention bead: a snapshot the watch loop writes each pass is
// exactly as honest as that loop is alive, and the loop's own death (G7) is
// one of the conditions.
//
// **One function, three renderings.** ShopCheck computes the set; `posse
// status` (GovReport, and the cockpit's GOVERNANCE block), the pulse tick's
// prompt, and the watch log's lines are three views of that one computation.
// state/pulse.yaml stays delivery dedup state — never a record anyone reads
// for truth.
//
// The view does not depend on the watch loop. `posse status` reads the
// stores directly and reports a dead loop itself (G7, off the kernel's
// flock, where release IS death). What dies with the loop is DELIVERY only.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

// The two classes the set splits into — the honest split, and the only
// judgement this file makes: URGENT means the shop is stopped, LANE means
// one bead or session is stopped and the rest flows.
const (
	GovUrgent = "URGENT"
	GovLane   = "LANE"
)

// Default ages for the three conditions that need one. Code defaults, config
// keys optional (`attn_question_age:`, `attn_guard_stuck:`,
// `attn_parked_age:`); no new arm key — the surface is always on, because a
// surface you have to arm is one more thing that can be off when it is
// needed.
//
// DefaultAttnParkedAge is how long an INDEFINITE park stays quiet: a
// question bead parked with no defer_until at all, which is the only park
// one store class can express (ranger-base-nkjjg). A dated park is
// re-surfaced by its own date and this value never reaches it.
//
// 14 days, and the number is argued rather than inherited (ranger-base-pm5zo
// asked for exactly that):
//
//   - MEASURED 2026-10-03/04, bd 0.50.3, darwin 25.4.0, over every park
//     either of the shop's two stores can account for: the horizons the
//     operator has actually asked for are 5, 6, 6, 6, 6, 13, 14 and 30 days
//     from the park. The five in the middle are the `no-db` store's — the
//     dates bd accepted and discarded, recovered from the typing session's
//     own argv on ranger-base-bwp7h — and they are the population THIS row
//     exists for, because they are the parks that arrive dateless. 13 days
//     is the longest of them, so 14 is the smallest whole-day horizon that
//     fires strictly after every intent in that population, and more than
//     twice the shortest.
//   - It coins no new period: 14 days is already this shop's unit for a
//     reading gone stale (RefreshExpiryWindow) and for a close that stuck
//     (the closed-no-reopen metric).
//   - ASSUMED, and this half is policy rather than measurement: that a
//     deliberate `bd defer <id>` with no --until — an indefinite park, whose
//     intent is unmeasurable by construction — wants reviewing fortnightly.
//     `attn_parked_age:` is the dial, and zero means "every tick", which is
//     the behaviour before ranger-base-nkjjg.
//
// Written here in days because that is the unit it was argued in; the CONFIG
// key cannot be, because attnAge's grammar is Go's and Go has no day unit.
// `attn_parked_age: 14d` is a typo — named on stderr, default standing, like
// any other typo in these keys — and a fortnight is spelled `336h`.
// examples/config.yaml says so on the line itself for that reason.
//
// REJECTED: attn_question_age (4h), which is the shortest honest floor and
// was the shape first suggested — "a dateless park no quieter than a
// question nobody deferred at all". MEASURED consequence: the five parked
// questions in that store would have gone loud again the same afternoon they
// were parked, ~4h later, and then every pulse_renag (30m) until somebody
// closed them. That is ranger-base-nkjjg's reported symptom with a four-hour
// delay. A park IS an answer for as long as it was meant to last, and what
// the operator typed said days.
const (
	DefaultAttnQuestionAge = 4 * time.Hour
	DefaultAttnGuardStuck  = 2 * time.Hour
	DefaultAttnParkedAge   = 14 * 24 * time.Hour
)

// GovCondition is one row of the condition set, computed live.
//
// Key is the whole identity as far as any machine reader is concerned: it is
// what the pulse fingerprints, so it must be stable while the condition
// persists and must change when a different instance of it appears. Detail
// is for a human and may move freely (percentages, ages) — nothing keys on
// it. ID is the design's row name; the two conditions carried over from the
// pulse's own first cut have none and say so.
type GovCondition struct {
	ID     string // a G-row name, or "" for a pulse-era carry-over
	Class  string // GovUrgent | GovLane
	Key    string // stable fingerprint token
	Detail string // one line, for a human
}

// Row is the id as a reader sees it: a carry-over has no row name and must
// not be given one. Not because the enumeration is closed — ADR 0029's
// 2026-09-05 simplification retired that claim in as many words, and G10
// landed under the bar it set instead (a documented predicate, owner, scope
// and class; verifybox.go) — but because a row name is a promise that the
// ADR's table describes this condition, and for a carry-over it does not.
func (c GovCondition) Row() string {
	if c.ID == "" {
		return "—"
	}
	return c.ID
}

// GovSet is the whole computation's answer, sorted by Key so that joining it
// into a fingerprint needs no further ordering.
type GovSet []GovCondition

func (s GovSet) Keys() []string {
	out := make([]string, 0, len(s))
	for _, c := range s {
		out = append(out, c.Key)
	}
	return out
}

// Fingerprint is the pulse's dedup key: the sorted keys joined. Unchanged in
// shape from the pulse's first cut, so a state/pulse.yaml written by the
// older binary still compares.
func (s GovSet) Fingerprint() string { return strings.Join(s.Keys(), "|") }

// GovInputs is everything the check may read, and the seams the three
// renderings differ on. Everything else it reads live from the store that
// owns the fact.
type GovInputs struct {
	App *App
	HB  *HerdrBackend
	Bd  Bd
	Now func() time.Time

	// PulsePersona is who the pulse would deliver to, and Pulsing says the
	// pulse is armed. Together they gate the `no-live:` carry-over: "the
	// coordinator's session is gone" is a fact about DELIVERY, so a shop
	// with no pulse armed is not missing anything by it. In the pulse's own
	// tick both are true by construction, which is why nothing regresses.
	PulsePersona string
	Pulsing      bool

	// PulseFeed and PulseWedge are the two things the `pulse-unarmed`
	// carry-over needs out of the pulse's config and cannot read for
	// itself: whether ADR 0093's channel is on at all (`pulse_feed:`), and
	// how old a lock-holding waiter may be before it is wedged rather than
	// listening (pulse_renag plus one tick, pulseWedgeBound).
	//
	// Both come from LoadPulseConfig in every caller, like PulsePersona
	// above, and a zero PulseWedge ages nothing — a reader that cannot say
	// what the bound is must not judge a holder against a default this
	// instance does not run.
	PulseFeed  bool
	PulseWedge time.Duration

	// GuardTrippedSince is G4's streak clock — when the plan guard first
	// tripped in the current unbroken run of tripped passes. It lives in the
	// watch process's memory like blindSince, lost on restart, and a fresh
	// loop earning a fresh grace is correct rather than a bug. Zero means no
	// streak is known, which is every process that is not the watch loop:
	// such a process reports no G4 at all rather than inventing a streak
	// from one reading (a guard that trips once is a SKIP — mechanism,
	// self-healing — and only a sustained one is a governance condition).
	GuardTrippedSince time.Time

	// Suspended is how much of the window from since to now THIS process
	// witnessed the box suspended (suspend.go suspendedSince, ADR 0064 D2).
	//
	// The second watch-process-only reading, and here for the same reason as
	// the first above: a wall-clock shop condition is a statement about AWAKE
	// time (ADR 0064 D1), so G5's blind clock and G7's log age subtract this
	// before the threshold compare and the `guard-blind:Nh` bucket is the
	// awake age. Same keys, same classes, same thresholds — a row fires
	// exactly when the shop was awake and quiet past its budget, which is
	// what both thresholds always meant and what G4 already does by
	// construction.
	//
	// nil reads as zero, which is every process that did not witness the
	// sleep: `posse status` and the cockpit are separate processes with no
	// witness and keep the wall reading, and the cost of that is NAMED in
	// ADR 0064 D4 rather than paid for with a store nobody has filed a bead
	// on. It never corrects in the other direction either — a backward wall
	// step is reported by the witness and subtracted by nothing (D6).
	Suspended func(since time.Time) time.Duration

	// Spend is the cost scan behind G6; nil = ScanCosts. Injected so a test
	// never reads the operator's live ledger — and so a caller that runs
	// this check on a TIMER can hand in a scanner with a memory, rather than
	// re-decoding the whole transcript pile every tick (posse.CostScanner,
	// ranger-base-325q: the cockpit was paying for this scan and its own,
	// twice per thirty seconds).
	Spend func(time.Time) *CostReport

	// Plan is the plan-window reader behind G5/G6; nil = the instance's
	// adapter. The read goes through the shared snapshot either way, so the
	// whole instance still makes at most one request per TTL.
	Plan PlanReader

	// Lag is the launcher-lag reading behind G11 (launcherlag.go); nil = the
	// instance's own, taken over its CONFIGURED checkouts. A seam for the
	// reason dispatch.Lag is one: the reading keys off VersionString(), a
	// TEST binary carries no vcs stamp at all, and every pin in this package
	// would otherwise see the same "+dev" abstention.
	Lag func() LauncherLag

	// Image is the dispatch loop's image reading behind G18
	// (watchimage.go); nil = ReadWatchImage over this instance. A seam so a
	// pin can hand in a loop that is not this home's.
	Image func() (WatchImage, bool)

	// Caller is the name a plan-endpoint request lands under in
	// the login's plan-usage read log ("status", "pulse", "cockpit"); "" reads as
	// "govern". The log is only evidence if it says who asked — that is
	// what settled whether the 2026-08-22 429 storm was ours.
	Caller string

	// Errw takes the config-typo lines the readings below would otherwise
	// swallow; nil = io.Discard (the pulse tick, which has its own writer
	// and no business printing a config complaint every two minutes).
	Errw io.Writer
}

func (in GovInputs) now() time.Time {
	if in.Now != nil {
		return in.Now()
	}
	return time.Now()
}

func (in GovInputs) caller() string {
	if in.Caller != "" {
		return in.Caller
	}
	return "govern"
}

func (in GovInputs) errw() io.Writer {
	if in.Errw != nil {
		return in.Errw
	}
	return io.Discard
}

// lag is the launcher reading G11 is computed from.
//
// The default counts against the instance's CONFIGURED checkouts (BeadsDirs)
// and deliberately NOT, as App.Launcher() does, against those plus the
// process's working directory. Two reasons, both about what the row claims.
//
// A governance condition is a statement about the fleet THIS INSTANCE
// dispatches, and that fleet is its configured repos; a reading that resolved
// only through the cwd is a statement about the directory whoever typed the
// command happens to be standing in. The cwd candidate exists so `posse
// status` typed inside a posse checkout still prints a LINE on a box whose
// `beads:` names none (App.Launcher's own header) — a line is owed to
// whoever typed the command, a condition is owed to the fleet.
//
// And it keeps this surface's own pins off the operator's live lag. A test
// binary built from a worktree of THIS repo carries that worktree's stamp, and
// cwd in a test is the package directory, whose MainCheckout is the operator's
// real checkout — so a reading that fell through to cwd would count every
// `posse status` pin in the tree against the operator's `main` and go red per
// HOUR rather than per commit, the class ranger-base-rp2y cost a day to.
//
// THE COST, because the cockpit ticks this: the default is one go.mod read
// and three `git` calls — `cat-file -e` for the stamp, `rev-parse` for the
// branch, `rev-list --count` for the number — in the first configured
// checkout that holds the commit, and nothing at all on a box with none. That
// is the same order as the `unpushed:` carry-over below, which already forks
// one `git` per configured repo on every tick.
//
// THE GAP THIS LEAVES, said here so nobody re-derives it: on a box whose
// `beads:` names no posse checkout the status LINE speaks and this row
// abstains. Such a box has no configured copy of the launcher's own repo, so
// there is nothing the surface can call the fleet's; `posse status` still
// prints the number, and naming the gap is cheaper than a second config key
// for it.
func (in GovInputs) lag() LauncherLag {
	if in.Lag != nil {
		return in.Lag()
	}
	return in.App.LauncherOverFleet()
}

// suspended is the Suspended reading, clipped to the window it is about: how
// much of [since, now] this process witnessed the box asleep, never negative
// and never longer than the window itself. So a caller subtracting it from an
// age it measured over the SAME window lands in [0, age], and no row can be
// cleared by arithmetic rather than by the box having been asleep.
//
// The clip is belt-and-braces rather than a fix — suspendedSince already
// clips every span to both ends. It is here because the two ends come from
// different clocks: the ledger's `now` is the witness's own pair seam
// (suspend.go, and deliberately not d.now()), while this one is in.now(),
// which the fixtures in this package freeze and age by hours. A caller that
// moves one and not the other must read as "no discount" and never as a
// negative age.
//
// A nil field is zero, and so is a zero since: the caller with no timestamp
// to measure from — an absent log, a guard that has never had a reading — has
// no age to subtract from either.
func (in GovInputs) suspended(since, now time.Time) time.Duration {
	if in.Suspended == nil || since.IsZero() {
		return 0
	}
	window := now.Sub(since)
	if window <= 0 {
		return 0
	}
	slept := in.Suspended(since)
	if slept <= 0 {
		return 0
	}
	if slept > window {
		return window
	}
	return slept
}

// suspendDiscount is the clause a wall-clock row carries when it fired ANYWAY
// after a non-zero subtraction (ADR 0064 D2). The condition is real — the
// shop was awake and quiet past its budget — and part of the wall window the
// row was read over was a sleep.
//
// Both numbers, because the row is only checkable with both: the awake age is
// what the threshold saw, and the discounted span is what the operator finds
// in `pmset -g log`, which is the next thing anyone does with this line. A
// reader handed one of them alone cannot reconcile the row with the file's own
// mtime.
//
// Empty for a zero discount, so every row on a box that did not sleep is
// byte-for-byte what it was before this reading existed.
func suspendDiscount(awake, slept time.Duration) string {
	if slept <= 0 {
		return ""
	}
	return fmt.Sprintf(" · awake for %s of that window — the other %s was a witnessed SUSPEND and is not "+
		"counted (ADR 0064 D1); `pmset -g log` names the sleep", BlindFor(awake), BlindFor(slept))
}

// AttnQuestionAge is how long a question/risk bead may sit open before G3.
// Same grammar as every other interval key; a typo is named and the default
// stands, because a threshold nobody can see is worse than a wrong one.
func (a *App) AttnQuestionAge(errw io.Writer) time.Duration {
	return a.attnAge("attn_question_age", DefaultAttnQuestionAge, errw)
}

// AttnGuardStuck is how long the plan guard may skip before G4.
func (a *App) AttnGuardStuck(errw io.Writer) time.Duration {
	return a.attnAge("attn_guard_stuck", DefaultAttnGuardStuck, errw)
}

// AttnParkedAge is how long a park with NO end date stays quiet before G3
// says so again. Same grammar as the other two; zero is meaningful and means
// "every tick", so the key can also put the pre-ranger-base-nkjjg noise back
// if an instance wants it.
func (a *App) AttnParkedAge(errw io.Writer) time.Duration {
	return a.attnAge("attn_parked_age", DefaultAttnParkedAge, errw)
}

func (a *App) attnAge(key string, def time.Duration, errw io.Writer) time.Duration {
	raw := strings.TrimSpace(YamlGet(a.ConfigPath, key))
	if raw == "" {
		return def
	}
	// Zero is meaningful here (raise it immediately), so this parses the
	// grammar directly rather than through ParseInterval, which rejects it.
	if n, err := strconv.Atoi(raw); err == nil && n >= 0 {
		return time.Duration(n) * time.Second
	}
	if d, err := time.ParseDuration(raw); err == nil && d >= 0 {
		return d
	}
	fmt.Fprintf(errw, "governance: config %s: %q is not a duration (4h, 30m, or seconds) — using %s\n",
		key, raw, BlindFor(def))
	return def
}

// PausePath is state/pause.yaml — §3's file, and the one legitimately NEW
// store the design adds: pause intent is a new fact with a single writer,
// not a copy of another store's. This file only READS it, and reads a file
// nobody has written yet as the absence of a pause; the write half and the
// pass gate are pause.go and dispatch.go (§3, bead rangerhq-a2g6).
func PausePath(a *App) string { return filepath.Join(a.StateDir, "pause.yaml") }

// Pause is what state/pause.yaml says. Present=false is the ordinary case.
type Pause struct {
	Present bool
	By      string
	At      string
	Why     string
}

// ReadPause reads the pause file. A file that exists but parses to nothing
// is still a pause: the operator (or the coordinator) put it there, and
// declining to see it because a field is missing would be the surface
// deciding a malformed stop is no stop.
func ReadPause(path string) Pause {
	if _, err := os.Stat(path); err != nil {
		return Pause{}
	}
	return Pause{
		Present: true,
		By:      YamlGet(path, "by"),
		At:      YamlGet(path, "at"),
		Why:     YamlGet(path, "why"),
	}
}

// ShopCheck computes the condition set live from the stores. One function;
// `posse status`, the cockpit block, the pulse tick and the watch log are
// its renderings.
//
// The rows, with the store of record for each:
//
//	G1 session blocked on an approval          herdr agent status  LANE
//	G2 settled-but-holding (the zom skip)       bd + herdr          LANE
//	G3 question/risk bead past attn_question_age  bd                LANE/URGENT
//	   · or parked with no end date past attn_parked_age
//	G4 plan guard skipping past attn_guard_stuck  the guard + clock  URGENT
//	G5 guard blind past plan_guard_blind_max      the plan endpoint  URGENT
//	G6 Dial E stop / budget >= 100%               cost scan vs caps  URGENT
//	G7 watch loop dead, or mute, while armed      flock + its log    URGENT
//	G8 paused                                     state/pause.yaml   URGENT
//	G9 ready bead routed to the coordinator       bd + config        LANE
//	G10 live-box checks stale, red or blind       verify-box.yaml    LANE
//	G11 the launcher is behind past the depth     the build stamp    LANE
//	G12 an L3 hook wall is degraded               the hooks dirs     LANE
//	G13 the queue repo cannot take the jsonl      config + git       LANE
//	G14 a persona's memory is not landed          the personas dir   LANE
//	G15 a live session is running degraded        the session meta   LANE
//	G16 a census line is near/over bd's 64 KB limit  the census         LANE/URGENT
//	G17 this OS's cage map lowers a tier          config + promoted  LANE
//	G18 the dispatch loop runs a replaced image   /proc + watch pid  LANE
//	G19 a dispatched seat never got its prompt    the session meta   LANE
//	G20 the home does not match its manifest      home + promoted.json  URGENT
//
// plus the two conditions the pulse's own first cut shipped and this
// widening deliberately does not drop — unpushed commits on a beads repo,
// and no live session for the pulse persona. Neither is a G-row, both are
// things the coordinating persona owes, and removing shipped oversight is
// not something a bead titled "widen" should do quietly.
//
// And a third carry-over since ranger-base-a0ln0: the on-box backup is
// stale, or armed and absent (ADR 0036 §6). It is a carry-over for the
// reason spelled at its site below — 0036 asked for the fact on the surface,
// not for a number — and it stayed one when G10 arrived, because a row does
// not earn a number by seniority.
//
// And a fourth since ranger-base-r3qz6: `pulse-unarmed`, nothing listening
// on the pulse feed while a coordinator session is live (ADR 0093 D3). A
// carry-over for the same reason the backup row is one: the ADR asked for
// the fact on the surface and named the key, not for a number.
//
// A store that cannot be READ is not a store that says no. bd scan failures
// come back as errors alongside whatever was computed: the set is then
// PARTIAL, and every caller must say so rather than render it as an
// all-clear. The one exception is the pulse tick, which runs off a timer
// with no human watching it spend and whose failure mode must be silence —
// it logs and moves on.
func ShopCheck(in GovInputs) (GovSet, []error) {
	var set GovSet
	var failed []error
	now := in.now()
	add := func(id, class, key, detail string) {
		set = append(set, GovCondition{ID: id, Class: class, Key: key, Detail: detail})
	}

	sessions, err := in.HB.Sessions()
	if err != nil {
		failed = append(failed, fmt.Errorf("herdr: %w", err))
	}

	// ── G1 · a live session whose agent herdr reports blocked ────────────
	livePersona := false
	for _, s := range sessions {
		if in.PulsePersona != "" && s.Agent == in.PulsePersona {
			livePersona = true
		}
		if s.Status == "blocked" {
			add("G1", GovLane, "blocked:"+s.Name, fmt.Sprintf("%s (%s) is blocked on an approval", s.Name, s.Agent))
		}
	}

	// ── the bd half: G2, G3, G9 ──────────────────────────────────────────
	if in.Bd.Available() {
		failed = append(failed, in.beadConditions(now, sessions, add)...)
	} else if len(in.App.BeadsDirs()) > 0 {
		// bd is the store of record for three rows. Missing means UNKNOWN,
		// and reporting unknown as clear is the silence this surface exists
		// to end.
		failed = append(failed, Die(NoBdLine+" — G2/G3/G9 unknown"))
	}

	// ── G5 · the guard is blind, and past its budget ─────────────────────
	// Taken before G4 because G6 reuses the reading, and before G6 for the
	// same reason. An unarmed guard reads nothing and reports nothing: the
	// blind window is a state of a guard that exists.
	plan, planErr := in.planReading(now)
	// A read that found no store at all is not blindness and never becomes
	// a G5 (ADR 0019 D3). Caught here because it can arrive from the READ —
	// the availability check above returns nil,nil for the state it catches
	// itself, but a store that went away after that check comes back as an
	// error, and "monitoring itself is broken" is the wrong diagnosis for a
	// machine that has simply never been logged in. The guard's own pass
	// says the true one, once (dispatch.go planUnconfigured).
	if planErr != nil && NoSourceReason(planErr) == nil {
		blindFor, slept, past := in.blindPast(now)
		if past {
			key, detail := guardBlindRow(blindFor, planErr)
			add("G5", GovUrgent, key, detail+suspendDiscount(blindFor, slept))
		}
	}

	// ── G4 · the guard is skipping, sustained ────────────────────────────
	// The reading is re-taken at view time (above); the STREAK is the watch
	// process's, and a process without one reports no G4. A guard that
	// trips is a skip — automatic, self-healing, pure mechanism — and only
	// a sustained one is a governance condition.
	if !in.GuardTrippedSince.IsZero() && planErr == nil {
		if stuck := now.Sub(in.GuardTrippedSince); stuck >= in.App.AttnGuardStuck(in.errw()) {
			if w := overThresholdWindow(in.App, plan, in.errw()); w != "" {
				add("G4", GovUrgent, "guard-stuck",
					fmt.Sprintf("plan guard has skipped for %s (%s)", BlindFor(stuck), w))
			}
		}
	}

	// ── G6 · Dial E stop ─────────────────────────────────────────────────
	st := in.dialE(now, plan)
	if st.Stop() {
		add("G6", GovUrgent, "budget-stop:"+st.Window,
			fmt.Sprintf("budget stop — %s", st.Line()))
	} else if st.Unreadable != nil {
		// ADR 0018 §3: part of the ledger could not be read, so the spend
		// is a FLOOR and "under the cap" is a floor being under the cap.
		// A row that says nothing here would be reporting an uncountable
		// ledger as $0 spent — an unreadable ledger is not a licence to
		// spend, and it is not an all-clear either.
		failed = append(failed, fmt.Errorf("cost ledger partly unreadable (%v) — G6 is a floor, not a total", st.Unreadable))
	}

	// ── G7 · the watch loop is dead while autostart is armed ─────────────
	// The meta-condition: no other condition gets DELIVERED without it. The
	// probe is the kernel's flock, where release is death — no staleness
	// class, nothing to reap, no argv to match. "Could not ask" is never
	// read as "no loop": that inference is what kill-and-replaces a live
	// loop, and here it would raise a false alarm on the one row whose
	// whole job is to be believed.
	//
	// "Armed" is the HOOK's reading, not "the key is there". A bare
	// `autostart_interval:` is a broken arm: plugin/autostart.sh refuses it
	// by name and exits 1 rather than arming anything (ranger-base-cxyk),
	// and so is a value posse cannot parse (ranger-base-7rt5). CfgGet cleans
	// the line the same way its cfg() does and the hook's grammar check is a
	// mirror of ParseInterval, so the two agree about the three shapes that
	// read empty (bare, whitespace-only, value commented out) and about
	// every shape that reads malformed. Gating on presence alone made this row say
	// "autostart is armed" about a config nothing will ever arm from and
	// point the operator at a dead loop instead of at the empty key in
	// their file — the same false diagnostic, on the one row whose whole
	// job is to be believed (ranger-base-i6h).
	if yamlHasKey(in.App.ConfigPath, "autostart_interval") {
		interval := in.App.CfgGet("autostart_interval", "")
		_, badInterval := ParseInterval(interval)
		// WHO OWNS THE LOOP, read before anything about the arm (ADR 0080
		// D9). The key decides which mechanism arms this home, and both of
		// the arm-broken sentences below name a mechanism — so on a home
		// that says `autostart_via: systemd` a row written against the herdr
		// hook would point the operator at a hook that is standing down by
		// name and never mention the verb they actually have to run. Read
		// the same way the hook reads it (plugin/autostart.sh's cfg()) and
		// AutostartVia reads it, over one input table.
		//
		// A MALFORMED OWNER IS ITS OWN SHAPE OF BROKEN ARM, and the most
		// total one: the hook refuses it and arms nothing, AND the render
		// refuses it and renders nothing, so no mechanism will ever arm this
		// home. It is reported through AutostartVia's own error rather than
		// re-stated here, because a second sentence about one key is how the
		// hook's wording and this row drift apart. Still G7 and still
		// arm-broken: the fact is the same one and only the cause differs,
		// which is what the fingerprint moves on.
		via, badVia := in.App.AutostartVia()
		switch {
		case badVia != nil:
			// Re-rendered through AutostartViaRefusal rather than printing
			// badVia, so the path reads the way every other row of this
			// table reads it. Same sentence, one renderer.
			add("G7", GovUrgent, "arm-broken",
				fmt.Sprintf("%v — nothing will arm this home's watch loop until the key names one of them",
					AutostartViaRefusal(strings.TrimSpace(in.App.CfgGet(AutostartViaKey, "")), AbbrevHome(in.App.ConfigPath))))
		case interval == "":
			// Still G7, and still URGENT: the fact is the same one
			// (nothing is delivering, and nothing will at the next herdr
			// start), and only the cause differs — so it differs by KEY,
			// which is what the fingerprint moves on. A second row name
			// would say the shop has two problems where it has one.
			add("G7", GovUrgent, "arm-broken",
				fmt.Sprintf("autostart_interval: in %s is present but empty — %s; give it an interval (30s, 5m, or bare seconds), or comment the key out to disarm",
					AbbrevHome(in.App.ConfigPath), AutostartRefuser(via)))
		case badInterval != nil:
			// The same broken arm, one input shape over: the hook refuses a
			// value posse cannot parse and arms nothing (ranger-base-7rt5).
			// It is asked with ParseInterval — the function the loop itself
			// would have died in — because the hook's own check is a mirror
			// of it, and a row that guessed the grammar instead would go on
			// reporting "autostart is armed" about a config nothing will
			// ever arm from.
			add("G7", GovUrgent, "arm-broken",
				fmt.Sprintf("autostart_interval: %q in %s is not an interval — %s; use 30s, 5m, or bare seconds",
					interval, AbbrevHome(in.App.ConfigPath), AutostartRefuser(via)))
		default:
			running, err := WatchLoopRunning(in.App)
			switch {
			case err != nil:
				failed = append(failed, fmt.Errorf("watch-loop lock: %w — G7 unknown", err))
			case !running:
				// The LEVER differs by owner and the fact does not, so the
				// sentence gains a clause rather than a second row. On
				// herdr the loop comes back when the server does and the
				// operator has nothing to type; under systemd the unit is
				// where a dead loop's reason is written, and a row that did
				// not name it would send the operator to a hook that is
				// standing down on purpose.
				dead := fmt.Sprintf("autostart is armed and no watch loop holds %s — nothing is being delivered",
					AbbrevHome(WatchLockPath(in.App)))
				if via == AutostartViaSystemd {
					dead += fmt.Sprintf(" (systemd owns this loop: systemctl --user status %s)", WatchUnitName(in.App))
				}
				add("G7", GovUrgent, "loop-dead", dead)
			default:
				// The loop is alive. Is its RECORD (ranger-base-n00wn)?
				//
				// A third key on the same row, for the reason the two
				// arm-broken keys above give: the fact is G7's own — the
				// fleet's one instrument is not working — and only the cause
				// differs, so it differs by KEY. It is URGENT because it is
				// silent by construction:
				// the log stopped on 2026-08-31 18:08 and was found on 09-02
				// with a live loop holding the lock, three days of passes,
				// seats, kills and load readings unreconstructable, and
				// every surface that asked only "is it running" reporting
				// health the whole time.
				if key, detail := watchLogRow(in.App, interval, now, in.suspended); key != "" {
					add("G7", GovUrgent, key, detail)
				}
			}
		}
	}

	// ── G8 · paused ──────────────────────────────────────────────────────
	// URGENT by intent — reported, never alarmed: the shop IS stopped, and
	// a human meant it. The line names the pauser and the why, which is the
	// whole reason the file shape makes both mandatory.
	if p := ReadPause(PausePath(in.App)); p.Present {
		add("G8", GovUrgent, "paused", PauseLine(p))
	}

	// ── G10 · the live-box checks are stale, red or unmeasured ───────────
	//
	// The one row that is about THIS MACHINE rather than about the queue or
	// the loop: the version pins, the credential paths, the L3 hooks, the
	// operator's gate copy. Its store of record is the verdict
	// scripts/verify-box.sh writes, and the freshness rule is the whole
	// design — a verdict older than `verify_box_max_age:` renders STALE and
	// never green, so a schedule that stops, a run that dies before it can
	// write, and a box nobody has checked all reach the surface as the same
	// fact, which is what they are (bead ranger-base-jj2ax, the operator's
	// 2026-09-06 ruling on ranger-base-0x1wc). verifybox.go carries the
	// predicate, the class argument and the suppression.
	//
	// It reads a file and a config map, and nothing else — no subprocess, no
	// check re-run. `posse status` and the cockpit tick this.
	if vb := in.App.VerifyBoxFreshness(now, in.errw()); vb.Armed {
		if vb.Err != nil {
			// A store that cannot be READ is not a store that says no: the
			// set is PARTIAL rather than clear, exactly as an unreadable bd
			// is. A malformed verdict must never render as a green box.
			failed = append(failed, fmt.Errorf("verify-box verdict %s: %w — G10 unknown", AbbrevHome(vb.Path), vb.Err))
		}
		for _, c := range vb.GovRows() {
			add(c.ID, c.Class, c.Key, c.Detail)
		}
	}

	// ── G11 · the launcher is behind its own repo, past a measured depth ─
	//
	// The one row whose remedy is an INSTALL, and the reason it has to be a
	// row at all: launcherlag.go has printed this number on every status view
	// and at every doubling of a watch pass since ranger-base-z3hx6, and no
	// governance condition read it — so for four days `posse status` printed
	// a sentence ending "only installing closes it" and `nothing needs a
	// human` two lines under it, in the same view, while the binary went from
	// current to 101 commits behind (ranger-base-y13h7).
	//
	// A reading is not a control and a condition is not one either: this row
	// gates nothing, declines nothing and installs nothing. It says a human
	// is needed, which is the one thing the surface it joins is for.
	//
	// LANE, not URGENT, on backup-stale's rule below: ADR 0029 defines URGENT
	// as "the shop is stopped", and a stale launcher stops nothing — it keeps
	// running, with the defects its own repo fixed hours ago. LANE still
	// exits `posse status` non-zero, still draws in the cockpit's GOVERNANCE
	// block and still counts in the header, which is the whole of what this
	// bead needed. Making the one class that means stop-everything also mean
	// "an install is overdue" would cost the pulse the distinction it
	// escalates on.
	//
	// AN ABSTENTION IS NOT A PARTIAL SET, and this is the one place in this
	// function that declines to treat an unanswerable reading as unknown.
	// "Names no commit" is the ordinary shape of a checkout build — a `go
	// run`, or a plain `go build` from a linked worktree — so filing it in
	// `failed` would make every operator's `go run ./cmd/posse status` exit
	// non-zero over a build working exactly as designed. The rule it would
	// otherwise fall under is satisfied elsewhere and unconditionally: both
	// surfaces that own this reading say the abstention out loud rather than
	// rendering it as silence (`posse status` prints Line() in every case;
	// the watch preamble says it once).
	if rows := in.lag().GovRows(in.App.LauncherBehindMax(in.errw())); len(rows) > 0 {
		for _, c := range rows {
			add(c.ID, c.Class, c.Key, c.Detail)
		}
	}

	// ── G18 · the dispatch loop runs an image the install replaced ───────
	//
	// G11's other half (ranger-base-rrgnc, watchimage.go). G11 reads the
	// binary ON DISK against its repo, so it clears the moment an install
	// lands — and that is the moment the loop, still on its old inode, starts
	// rendering every launch's walls from a binary that is no longer
	// installed. The remedy is restarting a live dispatcher, which is the
	// operator's or coordinator's (guardrail 3): the row says so and does
	// nothing. An unreadable loop is an abstention, on G11's rule.
	var img WatchImage
	var imgOK bool
	if in.Image != nil {
		img, imgOK = in.Image()
	} else {
		img, imgOK = ReadWatchImage(in.App)
	}
	if imgOK {
		for _, c := range img.GovRows() {
			add(c.ID, c.Class, c.Key, c.Detail)
		}
	}

	// ── G12 · an L3 hook wall is degraded ────────────────────────────────
	//
	// THE SILENCE THIS ENDS (bead ranger-base-wmaf9, from
	// github.com/ranger360ai/posse/issues/3). The sweep already exists and
	// already prints: `posse promote`'s epilogue and the watch loop's
	// preamble both report it, and `posse gates` renders the same verdict
	// for the launch wall. Both are ONE-SHOT — a promote nobody is running,
	// a preamble that scrolled past hours ago — and neither is read by the
	// surface whose whole question is "does anything need a human". So a
	// foreign or stale prepare-commit-msg sat in a configured repo while
	// `posse status` printed the all-clear, and every commit in that repo
	// went through unguarded by the layer the hook is.
	//
	// It raises one row per DEGRADED SLOT and nothing for a repo whose wall
	// is this binary's render. A SKIP is not a finding and never becomes
	// one: config outliving a checkout is ordinary, and a managed hooks path
	// is a repo posse deliberately does not write (ADR 0052 D1) — a row
	// there would be a standing instruction to do the one thing that ADR
	// forbids.
	//
	// LANE, on backup-stale's and G11's rule: ADR 0029 defines URGENT as
	// "the shop is stopped", and a degraded wall stops nothing — the fleet
	// keeps dispatching and committing, with one layer of the gate not
	// holding. LANE still exits `posse status` non-zero, still draws in the
	// cockpit's GOVERNANCE block and still ends the all-clear, which is the
	// whole of what this bead needed.
	//
	// The DETAIL is the sweep's own line, byte for byte, so the row and the
	// preamble cannot disagree about what is wrong or what fixes it. The
	// queue repo gets one clause more, because what a stale wall costs
	// THERE is a thing no other repo's wall costs: the launcher refuses to
	// commit the store of record's projection against an unarmed stamp
	// (queuejsonl.go), so every close's record stops reaching git.
	queueRepo := in.App.QueueRepo()
	// NO SEAM HERE, unlike Spend/Plan/Lag above: the sweep's declared arm
	// reads the repos THIS INSTANCE's config declares, so a scratch home
	// declares none and every pin in this package already costs nothing. A
	// seam at this call site would be a parameter with one value.
	//
	// ADR 0092 D10.3's third arm is NOT per instance — a sighting is a
	// box-wide fact, read from a box-wide store — so the seam it needs is
	// on the App and not here: `App.HookSightingsDir`, empty in every real
	// process and per test in `hermetic`. Without it a scratch home would
	// read whatever a sibling test's `gates push-scan` left in the one
	// `$HOME` this test binary shares.
	//
	// THE QUEUE CLAUSE IS A FUNCTION OF THE REPO AND NOT OF THE SOURCE, so
	// it is written once here and asked of both arms. The queue repo is
	// normally declared, but nothing requires it to be — `queue_repo:` and
	// `beads_visibility:` are separate config — and a sighted stale wall in
	// an undeclared queue repo costs exactly what a declared one costs.
	hookWallDetail := func(dir, line string) string {
		if queueRepo == "" || !samePath(dir, queueRepo) {
			return line
		}
		return line + " — and this is config queue_repo:, so the launcher refuses to commit the store of record's projection here at all and the bead-loss census goes blind (ADR 0015 §4)"
	}
	// ONE CALL, TWO LOOPS. The sweep is the tick's cost (375-396ms for the
	// identity ask over four declared repos, MEASURED 2026-10-09 — see
	// l3AskIdentity), and both arms below read one value of it; a second
	// call would pay that again every 30s for an answer that cannot have
	// changed in between. internal/treepins/govtickreading_qa_test.go holds
	// both the ask and the single call site.
	sweep := in.App.SweepHookWallIdentity()
	for _, r := range sweep.Repos {
		for _, f := range r.Findings() {
			add("G12", GovLane, fmt.Sprintf("hook-wall:%s:%s", f.Slot, r.Config), hookWallDetail(r.Dir, f.Line))
		}
	}
	// THE THIRD SOURCE (ADR 0092 D10.3): repos that reported themselves, by
	// a hook of theirs calling this binary. In every instance and on this
	// ticker, because the binary is box-wide and a sighting is a box-wide
	// fact — which is D9's subject read at last. The hole it closes was
	// MEASURED on this box (ranger-base-pk2fu): an undeclared checkout with
	// no working tree under a walked root, carrying an old-render pre-push,
	// named by no instance's `posse status`.
	//
	// The KEY is the repo's path, abbreviated, where the declared arm's is
	// the config key: there is no config key to quote, and the path is what
	// the row's own detail line names. The sweep already dropped every repo
	// either list reaches, so a path here cannot collide with a Config above
	// — and the whole row is still (slot, repo), which is what ADR 0029 asks
	// of a key.
	//
	// The ROWS ARE FENCED AT THE SOURCE and not here: sweepSighted raises
	// one only for a slot that is ours and is not this render, because a
	// record is a hint a same-uid process can plant.
	for _, u := range sweep.Sighted {
		for _, f := range u.Findings() {
			add("G12", GovLane, fmt.Sprintf("hook-wall:%s:%s", f.Slot, AbbrevHome(u.Dir)), hookWallDetail(u.Dir, f.Line))
		}
	}

	// ── G13 · the queue repo cannot take the store's projection ──────────
	// queuejsonl.go QueueReady carries the predicate, the two causes, and
	// the argument for the two shapes that are deliberately NOT causes: the
	// projection's own dirtiness, and a `beads:` store that legitimately
	// lives outside the queue repo.
	for _, c := range in.App.QueueReady().GovRows() {
		add(c.ID, c.Class, c.Key, c.Detail)
	}

	// ── G14 · a persona's memory is not landed ───────────────────────────
	//
	// Dirty memory with no live session left to land it. memoryland.go
	// MemoryUnlanded carries the reading and the argument for the predicate;
	// the LIVE half is here, because the session list is already taken and
	// because "is anyone working" is this function's own fact rather than
	// that file's.
	//
	// A persona that is working right now is appending lessons to ORDERS.md
	// as designed (ADR 0015 §5), and its kill will land them. Only a
	// persona with nothing running is one whose landing has already run and
	// left the lines, or was refused — and persona memory has no second
	// copy.
	live := map[string]bool{}
	for _, s := range sessions {
		if !s.Foreign && s.Agent != "" {
			live[s.Agent] = true
		}
	}
	for _, strand := range in.App.MemoryUnlanded() {
		if live[strand.Persona] {
			continue
		}
		c := strand.GovRow(filepath.Join(in.App.PersonasDir(), strand.Persona))
		add(c.ID, c.Class, c.Key, c.Detail)
	}

	// ── G15 · a live session is running degraded ─────────────────────────
	//
	// `posse ls` has marked these ⚠️degraded since the parity check shipped,
	// and nothing read that mark: a session running with gates its wall does
	// not realize is a persona whose PID is partly politeness, and the
	// governance surface said `nothing needs a human` about it (bead
	// ranger-base-wmaf9).
	//
	// REPORTED, NEVER ALARMED — G8's shape, and the reason it is not URGENT
	// twice over: the shop is not stopped, and a human already said yes.
	// Degradation is reachable only through `--allow-degraded` (herdrback
	// CreateSession refuses otherwise, and ADR 0003 §3 does not offer it at
	// tier fast at all). What makes it a condition anyway is that the
	// consent does not stay where it was given: a relaunch inherits it from
	// the meta (relaunch.go `AllowDegraded: m.Degraded != ""`), so one
	// `--allow-degraded` typed days ago keeps re-arming itself, silently,
	// for as long as the session keeps being rebuilt. The row is the
	// standing reading of a waiver that has outlived its scrollback; the
	// remedy — raise the cage, raise the tier, install the gate — is the
	// operator's.
	//
	// The detail carries the gates themselves, because Degraded is already a
	// one-line "; "-joined list in the meta (yamlflat.go) and naming them is
	// the difference between a row an operator can act on and a label.
	//
	// IT CAN NAME THE SAME HOOK G12 DOES, and the overlap is deliberate
	// rather than a double report: parity's degraded list includes the L3
	// slots (parity.go probes them), so a foreign prepare-commit-msg in a
	// repo a session launched into can reach both rows. They are different
	// subjects with different remedies — G12 is a REPO's wall, true whether
	// any session is there, cleared by `posse gates install-hooks`; G15 is
	// one SESSION's waiver, cleared by ending or relaunching that session
	// once the wall holds. Two keys, so one healing does not silence the
	// other.
	//
	// AND IT IS NOT THE ROW FOR A RATIFIED WAIVER (ADR 0083 D7). A session
	// whose only degradation is `cage_realize_<goos>:` lowering its cage
	// fails every clause of the sentence below: nothing was waived with
	// --allow-degraded, no relaunch re-arms it from the meta (parity
	// re-derives it from the promoted config), and the remedy is not this
	// session's. D7 asks for ONE standing row while the map lowers anything
	// — G17 — rather than one per mapped seat, which on a host where every
	// code persona is mapped is the whole crew saying the same thing.
	for _, s := range sessions {
		if s.Foreign || !DegradedBeyondRatified(s.Degraded) {
			continue
		}
		add("G15", GovLane, "session-degraded:"+s.Name, fmt.Sprintf(
			"%s (%s on %s @ %s) is running with gates its wall does not realize: %s — waived once with --allow-degraded and re-armed by every relaunch from its meta; raise the cage or the tier, or install the gate",
			s.Name, s.Agent, s.Runtime, s.Cage, s.Degraded))
	}

	// ── G19 · a dispatched seat that never got its work prompt ───────────
	//
	// unprompted.go carries the incident, the predicate's four exclusions
	// and why the grace is a measured bound rather than a config key. The
	// walk is here, beside G15's, because both rows are readings of a live
	// session's own run record and the listing is already in hand.
	//
	// ONE FILE READ PER CANDIDATE, and only for a session that passes the
	// free clauses first: the listing already carries `Bead`, `Crew` and
	// `Foreign`, so a record is opened only for a seat that is a dispatched
	// per-bead session — eight of them on a full box, at pass cadence.
	for _, s := range sessions {
		if s.Foreign || s.Crew || s.Bead == "" {
			continue
		}
		m, ok := in.HB.readMeta(s.Name)
		if !ok {
			continue
		}
		if c, yes := unpromptedSeat(s, m, now); yes {
			add(c.ID, c.Class, c.Key, c.Detail)
		}
	}

	// ── G16 · a census line is near, or past, bd's 64 KB scanner limit ──
	//
	// ADR 0072 D5. The write-time judge (ProjectBdWrite, B1) and the
	// shimmed refusal (B2) both catch a crossing at the moment someone
	// types it; this is the one that catches what reached the census
	// anyway — a residual the ADR names by kind (stdin, `bd edit`, a
	// partial id, the operator's unshimmed shell, an unflushed DB write)
	// and, in SQLite mode, a failure with no error path at all: the build
	// serves stale rows at exit 0 once the census crosses the limit
	// (Context, fourth bullet). G16 is the only signal for that one.
	//
	// Distinct beadsHome, not distinct dir: two configured BeadsDirs that
	// resolve to the same store (a redirect, or the cwd fallback alongside
	// an explicit ".") must give one row per id, not two.
	seenHome := map[string]bool{}
	for _, dir := range in.App.BeadsDirs() {
		home := beadsHome(dir)
		if seenHome[home] {
			continue
		}
		seenHome[home] = true
		census := filepath.Join(home, beadsJSONL)
		lines, err := CensusLongLines(census, BdLineWarn)
		if err != nil {
			// Absent is not a condition — a repo with no store yet has not
			// grown an oversized line. Anything else is a census this
			// check could not read, so the set is PARTIAL rather than
			// silently clear.
			if !os.IsNotExist(err) {
				failed = append(failed, fmt.Errorf("census %s: %w — G16 unknown", AbbrevHome(home), err))
			}
			continue
		}
		for _, l := range lines {
			if l.Bytes > BdLineLimit {
				add("G16", GovUrgent, "bd-line-cliff:"+l.ID, fmt.Sprintf(
					"%s is %d B in %s: over bd's %d line limit — no-db and cage reads fail, imports stop silently",
					l.ID, l.Bytes, census, BdLineLimit))
				continue
			}
			add("G16", GovLane, "bd-line-warn:"+l.ID, fmt.Sprintf(
				"%s is %d B of %d — move bulk out before the next comment",
				l.ID, l.Bytes, BdLineLimit))
		}
	}

	// ── G17 · this OS's cage map lowers a tier (ADR 0083 D7) ─────────────
	//
	// ONE STANDING ROW, not one per session. `cage_realize_<goos>:` is a
	// promoted key: while it lowers a tier, every PID demanding that tier
	// launches weaker than its own rules ask for, and goes on doing so until
	// the operator raises the map. That is a fact about the HOME and the
	// host, true with no session on the box, so it is read from the config
	// and not from the sessions — and G15 stands down for the sessions it
	// marks (see there).
	//
	// LANE, not URGENT: 0029 keeps URGENT for "the shop is stopped", and
	// this shop is running — deliberately, at a posture a human ratified at
	// promote. What earns a row anyway is the same thing that earns G15 one:
	// the consent does not stay where it was given. It is one line of YAML
	// that no launch ever asks about again, and the window it opens is meant
	// to close (D6 option C: the map flips to the bubblewrap tier, one
	// promoted line).
	//
	// A MAP THIS READER CANNOT PARSE IS NOT AN ALL-CLEAR. It goes to
	// `failed` — the set is then PARTIAL — because whether anything is
	// lowered is exactly what could not be read. It is not silent anywhere
	// else either: the launch and dispatch doors refuse on the same error.
	if st, err := in.App.CageRealizeStanding(); err != nil {
		failed = append(failed, fmt.Errorf("%w — G17 unknown", err))
	} else if st.Any() {
		add("G17", GovLane, "cage-realize:"+st.GOOS, st.GovDetail())
	}

	// ── G20 · the home does not match its promoted manifest ──────────────
	//
	// The predicate, the owner, the class and the 2026-12-27 incident are
	// at the reading itself (promote.go ConstitutionGovRows), beside the
	// launch verify it renders — the same placement G10, G11, G13 and G18
	// have, and for the same reason: the row and the reading must not be
	// able to disagree about what was read.
	//
	// ONE ROW OR NONE, and no store here can fail to be read: a home with
	// no manifest verifies OK (ReadPromoteManifest's (nil, nil)), and a
	// manifest this binary cannot parse is not UNKNOWN — it is the state
	// the launch verify itself refuses on, so it is the row and never a
	// `failed` entry. That is the one place this arm parts company with
	// G16's and G17's "a store that cannot be READ is not a store that
	// says no": here an unreadable store IS the condition, because the
	// thing being reported is what dispatch does with it.
	set = append(set, in.App.ConstitutionGovRows()...)

	// ── carry-over · unpushed commits on a beads repo ────────────────────
	seen := map[string]bool{}
	for _, dir := range in.App.BeadsDirs() {
		if dir == "" || seen[dir] {
			continue
		}
		seen[dir] = true
		n, err := git(dir, "rev-list", "--count", "@{u}..HEAD")
		if err != nil {
			// No upstream (or not a repo at all) is the absence of a
			// condition, not a failure to read one — a repo this check
			// cannot ask reads the same as a repo with nothing to report.
			continue
		}
		if count, err := strconv.Atoi(n); err == nil && count > 0 {
			add("", GovLane, fmt.Sprintf("unpushed:%s:%d", dir, count),
				fmt.Sprintf("%d unpushed commit(s) in %s", count, DirLabel(dir)))
		}
	}

	// ── carry-over · no live session for the pulse persona ───────────────
	if in.Pulsing && in.PulsePersona != "" && !livePersona {
		add("", GovLane, "no-live:"+in.PulsePersona,
			fmt.Sprintf("no live session for %s — the pulse has nowhere to deliver", in.PulsePersona))
	}

	// ── carry-over · the pulse feed has no listener (ADR 0093 D3) ────────
	//
	// A CARRY-OVER and not a G-row, on the backup row's rule below: ADR 0093
	// asks for the fact on the surface ("a condition `pulse-unarmed` joins
	// the set while the lock is free and a coordinator session is live, so
	// `posse status` shows it as well"), not for a number, and a row name
	// is a promise that ADR 0029's table describes the condition. Nothing
	// has asked for the number.
	//
	// LANE: the shop is not stopped and delivery is not stopped either —
	// the typed fallback is live, and it says so in the text it types. What
	// earns a row is that the splice class is open again for as long as
	// this stands, and that the operator is the only one who can close it.
	//
	// THE GATES, each one load-bearing:
	//
	//   - the pulse is ARMED and has a persona. An unarmed pulse delivers
	//     nothing through either channel, so a waiter nobody needs is not a
	//     condition.
	//   - `pulse_feed:` is on. With the hatch set there is no feed, no
	//     probe and nothing to arm, and a row telling the operator to arm a
	//     channel they switched off would be the surface arguing with the
	//     config.
	//   - a coordinator session is LIVE (ADR 0093 D3's own wording).
	//     Without one the condition is `no-live:` above — the pulse has
	//     nowhere to deliver at all, which is a bigger fact than which
	//     channel it would have used, and saying both would be two rows for
	//     one stopped delivery.
	//
	// ONE KEY FOR TWO CAUSES, which is where this parts company with G7's
	// key-per-cause rule, and deliberately: the fact is "nothing is
	// listening on the feed", the remedy is the same command either way, and
	// a free lock that becomes a wedged one is not news the coordinator can
	// act on differently. The cause is in the detail, which is where a
	// human reads it, and ADR 0093 D3 names this key for both.
	//
	// A PROBE THAT CANNOT BE TAKEN IS NOT AN ALL-CLEAR AND NOT A CONDITION:
	// it goes to `failed`, so the set is PARTIAL, because whether anyone is
	// listening is exactly what could not be read. The watch's own tick
	// concedes the other way (PulseListener.Listening) — there the question
	// is whether to type into a pane that may be listening, and here it is
	// what to tell a human.
	if in.Pulsing && in.PulseFeed && in.PulsePersona != "" && livePersona {
		l := ReadPulseListener(in.App, now, in.PulseWedge)
		switch {
		case l.Err != nil:
			failed = append(failed, fmt.Errorf("pulse waiter lock %s: %w — pulse-unarmed unknown",
				AbbrevHome(PulseWaitLockPath(in.App)), l.Err))
		case !l.Listening():
			add("", GovLane, "pulse-unarmed", fmt.Sprintf(
				"the pulse feed has no listener (%s) — deltas are being typed into %s's pane instead, which is the splice ADR 0093 ends; arm it with `%s`",
				l.Line(), in.PulsePersona, PulseWaitCommand(pulseFeedCursor(PulseFeedPath(in.App)))))
		}
	}

	// ── carry-over · the on-box backup is stale (ADR 0036 §6) ────────────
	//
	// **A carry-over, and it stayed one.** ADR 0036 §6 says on-box
	// staleness "raises a ShopCheck condition (ADR 0029 G-table)", and what
	// it asked for is that the fact be raised on the SURFACE, not that it
	// be numbered — so this is a CARRY-OVER, the shape 0029 already defines
	// for a condition that is not a G-row: no id, and Row() renders "—".
	// Ruled on ranger-base-a0ln0 per the operator's 2026-09-01 sub-ruling
	// on ranger-base-ay3dr; both records carry the ruling.
	//
	// The argument that settled it was "0029's table is closed at nine",
	// and that argument is GONE — 0029's 2026-09-05 simplification retired
	// the closed-nine claim, and G10 landed below under the bar it set
	// instead (G11 through G15 after it). The ruling stands on its own
	// remaining half, which is the one that was always load-bearing: 0036
	// asked for the fact, not for a number, and nothing has since asked for
	// the number.
	//
	// LANE, not URGENT, and the class is the honest one rather than the
	// loud one: 0029 defines URGENT as "the shop is stopped", and a stale
	// backup stops nothing. Making the one class that means stop-everything
	// also mean "a duty is overdue" would cost the pulse the distinction it
	// escalates on. LANE still exits `posse status` non-zero, still draws
	// in the cockpit's GOVERNANCE block, and still counts in the header.
	//
	// Armed is the whole gate (BackupArmed): an instance that has never
	// written a backup key and holds no archive says nothing, because
	// installing posse arms nothing. Armed-with-no-archive DOES report —
	// that is the predecessor's exact failure, an arrangement configured
	// and never run.
	if f := in.App.BackupFreshness(now, in.errw()); f.Armed {
		switch {
		case f.Err != nil:
			failed = append(failed, fmt.Errorf("backup dir %s: %w — freshness unknown", AbbrevHome(f.Dir), f.Err))
		case f.Stale:
			add("", GovLane, "backup-stale", f.GovDetail())
		}
	}

	// Key order, and stable: the fingerprint is the joined keys, so a set
	// that reordered under an equal key would re-prompt the coordinator for
	// nothing.
	sort.SliceStable(set, func(i, j int) bool { return set[i].Key < set[j].Key })
	return set, failed
}

// PauseClause is the "— by X, at Y, why: Z" tail every rendering of a pause
// shares: G8's detail here, and §3's own pause/resume/decline lines
// (pause.go). One vocabulary — a pause named two ways is a pause somebody
// has to correlate.
func PauseClause(p Pause) string {
	return stopClause(p.By, p.At, p.Why, "(the pause file names neither pauser nor reason)")
}

// stopClause is that tail for any stop that carries a by/at/why — the pause
// and, since ADR 0102, a freeze (FreezeClause, freeze.go). It is factored
// rather than copied because the words are the thing being shared: a freeze
// rendered in its own dialect would be a second vocabulary to correlate,
// which is exactly what PauseClause's own comment exists to prevent. The
// empty case is each store's own, since it has to name the file it read.
func stopClause(by, at, why, empty string) string {
	var parts []string
	if by != "" {
		parts = append(parts, "by "+by)
	}
	if at != "" {
		parts = append(parts, "at "+at)
	}
	if why != "" {
		parts = append(parts, "why: "+why)
	}
	if len(parts) == 0 {
		return " " + empty
	}
	return " — " + strings.Join(parts, ", ")
}

// beadConditions is the bd half of the set: G2, G3 and G9. It is the one
// real cost this widening adds — the pulse tick deliberately never touched
// bd — and it is bounded: three list calls per configured repo, plus one
// `dep list` per aging question bead and one `comments` per settled holder.
// Both of those are per FINDING, and a shop with many findings has a bigger
// problem than a bd call.
func (in GovInputs) beadConditions(now time.Time, sessions []HerdrSession, add func(id, class, key, detail string)) []error {
	var failed []error
	coord := in.App.Coordinator()
	maxAge := in.App.AttnQuestionAge(in.errw())
	parkAge := in.App.AttnParkedAge(in.errw())

	for _, dir := range in.App.BeadsDirs() {
		// ── G2 · settled-but-holding ─────────────────────────────────────
		// The zom skip made visible. dispatch already declines to re-prompt
		// a bead whose holder settled — interruptedRuns does not offer one
		// to the fire loop without --resume (interrupted.go), and the loop's
		// own settled skip catches the holder that settles under the scan —
		// and that decline is exactly the state nobody was told about: the
		// bead stays in_progress forever and the queue looks busy.
		//
		// This row is the ONLY surface that says so. It used to quote the
		// skip's own per-bead line here ("stopped on purpose? (--resume
		// re-prompts)"); that line stopped being printed with
		// ranger-base-9c5bh, which is when the decline became silent and
		// this row became the whole of what the operator hears.
		held, err := in.Bd.InProgress(dir)
		if err != nil {
			failed = append(failed, ScanError{Dir: dir, Err: err})
		}
		for _, is := range held {
			s := holderSession(sessions, dir, is)
			if s == nil || !settledStatus(s.Status) {
				// No session at all is NOT this row: dispatch self-heals
				// that one on the claim-held path (relaunch). Only the
				// settled case needs a human.
				continue
			}
			// ranger-base-htafy. An agent that went idle behind its own
			// suite run is not settled-but-holding — nothing is stuck and
			// nobody is needed — and this row said it was, to the
			// coordinator, on every tick (measured twice on 2026-09-02,
			// 08:08Z and 09:29Z, for two sessions that were working as
			// designed). herdr's status cannot tell them apart; the screen
			// can (panework.go). One `agent explain` per FINDING, which is
			// the grain the ladderSubtype comments call below already works
			// at, and a herdr that will not answer holds nothing — the row
			// then stands exactly as it did before this bead.
			//
			// ranger-base-l51p1. Text in the box used to keep the row even
			// here, on the reasoning that a prompt which never left the
			// composer is a session nobody has actually spoken to. That
			// made an EMPTY box the precondition of the drop, and a settled
			// claude pane rarely has one: claude draws its own next-prompt
			// SUGGESTION into the box, which previews in `prompt_box_body`
			// character for character like typed input (herdr 0.8.2,
			// manifest 2026.09.04.1 — one plain-text region, no
			// typed-vs-suggested anywhere in it) and is in no store, since
			// claude logs submits and never suggestions (sentline.go).
			// Measured 2026-09-10 ~22:30Z: two seats idle behind their own
			// suite runs, boxes previewing "keep waiting, then commit and
			// close" and "ping me when it's green", both filed
			// settled-unsent on every tick — and a coordinator that obeys
			// the row types the suggestion into a working seat.
			//
			// So live work drops the row whatever the box holds. That is a
			// DEFERRAL and not a silencing, which is what makes it safe:
			// when the work ends Work goes "" and a box that really is
			// holding an unsent prompt files its -unsent row on the next
			// tick, unchanged. A settled seat with nothing running is
			// judged exactly as it was.
			hold := PaneHold{}
			if in.HB != nil {
				hold = in.HB.sessionHolding(s.Name)
			}
			if hold.Work != "" {
				continue
			}
			sub, why := in.ladderSubtype(dir, is.ID)
			if hold.Typed != "" {
				sub, why = "-unsent", " — "+hold.Why()
			} else if hold.Ghost != "" {
				// ranger-base-6o7wm, and the half ranger-base-l51p1 left:
				// a seat with NOTHING running whose box previews claude's
				// own next-prompt suggestion. That row was -unsent on every
				// tick and could not go false — nobody typed the text, so
				// nobody could clear it — and a coordinator that obeys it
				// types the suggestion back into the seat. claude draws its
				// suggestion FAINT and herdr's plain-text preview flattens
				// that away; ghostbox.go reads the escapes back.
				//
				// Said out loud rather than silently dropped, for the same
				// reason the echo clause below is: "the row changed shape"
				// is how a reader finds out the reading is discriminating,
				// and the day claude stops drawing suggestions dim this
				// clause goes quiet and the -unsent row comes back.
				ghost := "box previews claude's own suggestion, drawn dim (" +
					strconv.Quote(ellipsis(hold.Ghost, 60)) + ")"
				if why == "" {
					why = " — " + ghost
				} else {
					why += ", " + ghost
				}
			} else if hold.Sent != "" {
				// ranger-base-2hvtv. The box HAS text and this row is
				// deliberately not the -unsent one: claude's own submit log
				// says that line was already sent in this pane's session, so
				// nobody has to clear anything. Said out loud rather than
				// silently dropped, because "the row changed shape" is how a
				// reader finds out the reading is now discriminating — and
				// the day claude stops logging submits, this clause simply
				// goes quiet and the -unsent row comes back.
				echo := "box echoes the line it last submitted (" +
					strconv.Quote(ellipsis(hold.Sent, 60)) + ")"
				if why == "" {
					why = " — " + echo
				} else {
					why += ", " + echo
				}
			}
			add("G2", GovLane, "settled"+sub+":"+is.ID,
				fmt.Sprintf("%s held by %s, %s settled %q%s", is.ID, is.Assignee, s.Name, s.Status, why))
		}

		// ── G3 · a question or risk bead nobody has answered ─────────────
		asks, err := in.Bd.OpenLabeledAny(dir, SettleQuestionLabel, SettleRiskLabel)
		if err != nil {
			failed = append(failed, ScanError{Dir: dir, Err: err})
		}
		var holding map[string]int
		if len(asks) > 0 {
			holding, err = in.blockedBy(dir)
			if err != nil {
				failed = append(failed, ScanError{Dir: dir, Err: err})
			}
		}
		for _, is := range asks {
			if is.Created.IsZero() || now.Sub(is.Created) < maxAge {
				continue
			}
			// A defer is an answer — the answer is a date, or "not now"
			// (ranger-base-5aln). `bd list` still returns a parked bead
			// (unlike `bd ready`), so this reader has to make the same
			// call bd's own queue already made. Once the date is past, the
			// park has expired and nobody revisited it: that is unanswered
			// again, and it is the row below that says so.
			//
			// deferredNow (beads.go) owns which signal to read, because
			// the answer differs by store class and neither field alone is
			// it: a date whatever the status, else status "deferred" — the
			// no-db JSONL store discards the date the operator typed and
			// leaves the status as the only evidence a park happened
			// (ranger-base-nkjjg).
			if deferredNow(is, now) && !staleIndefinitePark(is, now, parkAge) {
				continue
			}
			class, blocks := GovLane, ""
			// URGENT if it dep-blocks work: an unanswered question that
			// only costs its own bead is a lane stopped; one that holds
			// other beads out of `bd ready` is the shop stopped behind a
			// sentence nobody wrote. The same rule grades the park row
			// below — a park nobody revisited that is holding beads out of
			// `bd ready` is the shop stopped just as surely, and a second
			// copy of this judgement is a second thing to keep in sync.
			if n := holding[is.ID]; n > 0 {
				class = GovUrgent
				blocks = fmt.Sprintf(", blocking %d bead(s)", n)
			}
			// An INDEFINITE park that outlived attn_parked_age gets its own
			// key and its own sentence, and both differences are the design
			// (ranger-base-pm5zo).
			//
			// Its own KEY, because Key is the whole identity to a machine
			// reader and must change when a different instance appears: "no
			// answer has ever been given" and "somebody parked this and
			// nobody came back" are different conditions with different
			// remedies, and the pulse fingerprints these.
			//
			// Its own SENTENCE, because the ordinary row is unreadable here.
			// It would say "open 32d unanswered" about a bead `bd list`
			// shows ❄ DEFERRED with no date beside it — so the operator
			// would read the row as ranger-base-nkjjg come back rather than
			// as the finding it is. The row has to name the park and the
			// missing date, or it cannot be acted on.
			//
			// And it has an EXIT on both store classes, which is what the
			// row ranger-base-nkjjg rejected did not: `bd defer <id>` again
			// re-stamps updated_at (MEASURED 2026-10-03, bd 0.50.3, on a
			// no-db store), buying another attn_parked_age, and on a store
			// that keeps the date the re-park leaves one and the dated arm
			// above takes over. Answering or closing the bead clears it the
			// way it clears any G3 row.
			if deferredNow(is, now) {
				add("G3", class, "parked:"+is.ID,
					fmt.Sprintf("%s parked with no end date %s and nobody came back%s — %s",
						is.ID, expiryAgo(now.Sub(is.Updated)), blocks, is.Title))
				continue
			}
			age := now.Sub(is.Created)
			add("G3", class, "question:"+is.ID,
				fmt.Sprintf("%s open %s unanswered%s — %s", is.ID, BlindFor(age), blocks, is.Title))
		}

		// ── G9 · ready work routed to the coordinator ────────────────────
		// She is not a lane, so dispatch refuses to hire her and the bead
		// sits in `bd ready` forever looking dispatchable. The predicate is
		// keyed on config `coordinator:` alone, exactly as the refusal is.
		if coord == "" {
			continue
		}
		ready, err := in.Bd.Ready(dir, "")
		if err != nil {
			failed = append(failed, ScanError{Dir: dir, Err: err})
		}
		for _, is := range ready {
			if isCoordinator(coord, is.Assignee) {
				add("G9", GovLane, "coordinator:"+is.ID,
					fmt.Sprintf("%s is ready and assigned to %s, who is not a lane — reassign or triage by hand", is.ID, coord))
			}
		}
	}
	return failed
}

// settledStatus is herdr's word for an agent that has stopped: idle or done.
// "" is no agent detected — a crashed session, which dispatch relaunches, so
// it is not this row either.
func settledStatus(s string) bool { return s == "idle" || s == "done" }

// holderSession finds the live session holding a bead: the one dispatch's
// own run record says was created for it, else the persona's reusable slot
// in that repo. Both come out of the sessions listing already taken — this
// row costs no extra herdr call.
func holderSession(sessions []HerdrSession, dir string, is BdIssue) *HerdrSession {
	for i := range sessions {
		s := &sessions[i]
		if !s.Foreign && s.Bead == is.ID && s.Checkout() == dir {
			return s
		}
	}
	if is.Assignee == "" {
		return nil
	}
	slot := SessionFor(is.Assignee, dir)
	for i := range sessions {
		if s := &sessions[i]; !s.Foreign && s.Name == slot {
			return s
		}
	}
	return nil
}

// ladderSubtype reads the bead's last comment for the escalation ladder's
// protocol prefixes. `BLOCKED:` and `REFUSED:` are strings the harness
// itself injects into every work prompt (dispatch.go's ladder), so reading
// them back is mechanism and not text divination: a persona that stopped
// this way was told to write exactly that.
//
// It returns a key suffix and a human clause. An unreadable comments call
// costs the subtype, never the row — the bead is settled-but-holding either
// way, and that is the fact.
func (in GovInputs) ladderSubtype(dir, id string) (suffix, clause string) {
	cs, err := in.Bd.Comments(dir, id)
	if err != nil || len(cs) == 0 {
		return "", ""
	}
	text := strings.TrimSpace(cs[len(cs)-1].Text)
	switch {
	case strings.HasPrefix(text, "BLOCKED:"):
		return "-blocked", " — BLOCKED: " + ladderHead(strings.TrimSpace(strings.TrimPrefix(text, "BLOCKED:")))
	case strings.HasPrefix(text, "REFUSED:"):
		return "-refused", " — REFUSED: " + ladderHead(strings.TrimSpace(strings.TrimPrefix(text, "REFUSED:")))
	}
	return "", ""
}

// ladderHead is the first line of a ladder comment, capped: the clause is a
// pointer to the bead, never a transcript of it.
func ladderHead(s string) string {
	s = firstLine(s)
	if len(s) > 80 {
		s = s[:77] + "..."
	}
	return s
}

// blockedBy is blocker id → how many OPEN beads it is holding out of the
// queue. One `bd blocked` call for the whole repo, whatever the question
// count: asking each aging question bead about its own dependents was 24
// calls and ~4.5s of a 5.6s view on the store this was written against
// (rangerhq-81y0), which is not a price a two-minute ticker should pay.
//
// `open` and nothing else. A CLOSED bead is not waiting; an IN_PROGRESS one
// is being worked despite the question; a DEFERRED one was parked on
// purpose. What is left is a bead that would be in `bd ready` but for a
// blocker, which is exactly what "dep-blocks ready work" means.
//
// A question with several blockers counts here under each of them. That
// over-counts by the beads that would still be blocked without this
// question — and over-counting costs one URGENT a human dismisses, where
// under-counting costs the row its whole point.
func (in GovInputs) blockedBy(dir string) (map[string]int, error) {
	blocked, err := in.Bd.Blocked(dir)
	if err != nil {
		return nil, err
	}
	out := map[string]int{}
	for _, b := range blocked {
		if b.Status != "open" {
			continue
		}
		for _, by := range b.BlockedBy {
			out[by]++
		}
	}
	return out, nil
}

// planReading takes the guard's own reading through the shared snapshot, at
// the same staleness the guard itself decides on. An unarmed guard makes no
// request and reports no reading — nil, nil — which is neither blind nor
// tripped, because there is no meter.
func (in GovInputs) planReading(now time.Time) (PlanUsage, error) {
	if len(in.App.PlanGuardThresholds(io.Discard)) == 0 {
		return nil, nil
	}
	c := in.App.PlanCache(in.caller())
	c.Now = func() time.Time { return now }
	if in.Plan != nil {
		c.Reader, c.NoAdapter = in.Plan, nil
	}
	if c.Quiet != nil {
		// `plan_usage_quiet:` with the guard armed — the operator has
		// stopped the metering, not the shop (planquiet.go). Same answer as
		// the unarmed guard above: no reading, and not blind either.
		// `posse status` is a command a person runs repeatedly while
		// waiting for a 429 window to drain, which makes it exactly the
		// kind of reader that must not be the one re-arming it
		// (ranger-base-4rfw1).
		return nil, nil
	}
	if c.Reader == nil {
		// Guard OFF, not guard blind: a meter that does not exist cannot be
		// read, and failing closed against it would be a brake with no
		// release. The guard says this out loud on its own path.
		return nil, nil
	}
	u, _, err := c.Read(planGuardMaxAge(in.App.PlanUsageTTL(io.Discard), in.App.PlanGuardBlindMax(io.Discard)))
	return u, err
}

// guardBlindRow is G5's key and line for one blind read. The ROW is the
// same row either way — "guard blind past plan_guard_blind_max", and this
// invents no row — but a credential
// failure is a different INSTANCE of it, and the key is the identity a
// machine reader sees: it is what the pulse fingerprints, and the pulse's
// prompt carries keys and not details (pulse.go pulsePromptText). A
// coordinator handed `guard-blind` goes looking for an outage; the same
// coordinator handed `guard-credential:401` runs one command.
//
// That is the whole of the fork (bead rangerhq-ytyj). It changes no
// threshold, no clock and no verdict: the row still appears only past
// `plan_guard_blind_max:`, because a 401 IS cleared by `claude` refreshing
// its own token on the next launch, so the quiet tolerance a blind stretch
// gets is earned here too. Policy still reads no diagnosis string at all
// (ADR 0018 §2) — this is the diagnostic, delivered.
//
// The key then gained the AGE and the CLASS (ranger-base-lpoui):
// `guard-blind:10h:429`. On 2026-09-02 a bare `guard-blind` was delivered
// once and then deduped for ten hours while the shop went on ruling on a
// reading taken at 03:23Z — the fingerprint was doing exactly its job, and
// its job was wrong for this row, because a blind stretch that is still
// growing is not the same condition it was an hour ago. The bucket is whole
// hours (blindHours), so the escalation is hourly and not per tick: the key
// changes, the pulse re-prompts and the renag clock restarts, once an hour,
// for as long as the lights are out.
func guardBlindRow(blindFor time.Duration, err error) (key, detail string) {
	if af := AuthFailureReason(err); af != nil {
		return fmt.Sprintf("guard-credential:%d", af.Code),
			fmt.Sprintf("plan guard blind %s — %v: a credential condition, not weather, and no retry clears it",
				BlindFor(blindFor), af)
	}
	key = "guard-blind:" + blindHours(blindFor)
	// The class only when there is one. An unclassed failure — a dead
	// socket, a 500, a body of the wrong shape — appends nothing rather
	// than a word nobody can act on; `guard-blind:10h` is the whole of what
	// is known about it and the key says exactly that much.
	if tok := PlanFailToken(err); tok != "" {
		key += ":" + tok
	}
	return key,
		fmt.Sprintf("plan guard blind %s (%v) — monitoring itself is broken", BlindFor(blindFor), err)
}

// blindPast is how long the instance has been AWAKE without a reading,
// whether that is past `plan_guard_blind_max:`, and the suspend it discounted
// getting there.
//
// The clock is the shared snapshot's own timestamp — the moment the last
// successful reading was TAKEN — not a per-process variable. That is what
// lets `posse status`, run from a fresh shell, answer G5 at all: the blind
// window is a fact about the instance, and the instance writes it down every
// time a reading succeeds. `plan_guard_blind_max: 0` is the documented
// escape hatch (never fail on blindness) and disarms this row with it.
//
// The subtraction is ADR 0064 D1-D2: this row says THIS shop's monitoring
// has been down for N hours, and a box with the lid shut is not a shop with
// broken monitoring, so the hours it counts are awake hours. The 2026-10-01
// wake read 5h30m blind one second after the box came back and delivered
// `guard-blind:5h` URGENT; the awake reading was one second. A process with
// no witness subtracts zero and keeps the wall reading (D4).
//
// The hiring GATE over the same timestamp and the same budget
// (dispatch.go blindGuard) subtracts nothing, on purpose (ADR 0065): its
// budget is the maximum age of evidence it will hire on, and the evidence is
// a reading of an account other spenders move while this box sleeps. So
// across a sleep the two diverge for the sleep's length — the gate may brake
// a pass this row is silent about — and that silence is ruled, not missed
// (0065 D4): the key that used to arrive beside such a pass is the false
// positive above.
//
// The discount is returned rather than folded in because a row that still
// fires has to NAME it — the awake age alone cannot be reconciled with the
// snapshot's timestamp (suspendDiscount).
func (in GovInputs) blindPast(now time.Time) (blind, slept time.Duration, past bool) {
	budget := in.App.PlanGuardBlindMax(in.errw())
	if budget <= 0 {
		return 0, 0, false
	}
	at, ok := in.App.PlanCache(in.caller()).LastReadAt()
	if !ok {
		// No snapshot has ever been written on this machine. That is a
		// guard that has never had a reading, not one that lost one, and
		// there is no clock to be past.
		return 0, 0, false
	}
	slept = in.suspended(at, now)
	blind = now.Sub(at) - slept
	return blind, slept, blind > budget
}

// overThresholdWindow is the guard's verdict on a reading that succeeded:
// the first window over its `plan_guard_<window>:` threshold, in the
// adapter's own order, or "" when none is. Same comparison planGuard makes,
// so G4 never claims a skip the guard would not have made.
func overThresholdWindow(a *App, u PlanUsage, errw io.Writer) string {
	th := a.PlanGuardThresholds(errw)
	for _, w := range u {
		if t := th[w.Name]; t > 0 && w.Pct > t {
			return fmt.Sprintf("%s at %.0f%% > %.0f%%", w.Name, w.Pct, t)
		}
	}
	return ""
}

// dialE is G6's reading: the EPOCH window, the DAY window, and the plan
// windows (ADR 0029 §1 amendment, bead ranger-base-jbmh: "G6 carries the
// epoch window once the rolling-seats epoch re-key lands", ranger-base-f0y3).
// The epoch is wall-clock-aligned (epoch.go EpochStart), so any process can
// compute its own start and spend the same way dispatch.go's budget() does —
// which is what makes it readable here at all.
//
// One scan feeds both windows, same as budget(): the floor is the earlier of
// local midnight and the epoch start, so an epoch configured longer than a
// day still gets one scan rather than two.
//
// Unset caps mean Dial E is dormant and NOTHING is scanned — the same
// dormancy dispatch keeps, and the reason this row costs a transcript scan
// only where the operator armed one.
func (in GovInputs) dialE(now time.Time, plan PlanUsage) BudgetState {
	var st BudgetState
	st.PassCap, st.DayCap = in.App.BudgetCaps(in.errw())
	st.Plan = plan
	if !st.Set() {
		return st
	}
	scan := in.Spend
	if scan == nil {
		scan = func(t time.Time) *CostReport { return ScanCosts("", t) }
	}
	epochStart := EpochStart(now, in.App.DispatchEpoch(in.errw()))
	since := startOfDay(now)
	if epochStart.Before(since) {
		since = epochStart
	}
	rep := scan(since)
	st.PassSpend, st.DaySpend = rep.PassTotal(epochStart), rep.DayTotal(now)
	st.Unreadable = rep.ReadErr
	st.resolve()
	return st
}

// StatusInputs is what a one-shot process — `posse status`, the cockpit —
// hands ShopCheck.
//
// Lag is left nil like every other seam here, so G11 reads this process's own
// launcher over the instance's configured checkouts (lag() above).
//
// GuardTrippedSince and Suspended are deliberately absent, the two readings
// that only the loop's own memory holds. No streak, so it reports no G4
// rather than inventing one from a single reading. No suspend witness either,
// so its wall-clock rows (G5, G7) compare a WALL age and may name a sleep as
// a condition for as long as a wake takes to clear — bounded, measured and
// accepted in ADR 0064 D4, which also names the store that would fix it and
// the bead that would justify building one. Everything else is read live,
// which is the point — the view does not depend on the loop, and a killed
// loop is a condition it reports (G7) rather than a reason it cannot answer.
//
// errw takes the config-typo lines: a human asked, so a threshold that does
// not parse gets said out loud exactly once, here.
func StatusInputs(a *App, hb *HerdrBackend, errw io.Writer) GovInputs {
	in := GovInputs{App: a, HB: hb, Bd: NewBd(), Caller: "status", Errw: errw}
	// The pulse persona matters to one carry-over row and only when the
	// pulse is armed to deliver to it. A config error disarms the reading
	// rather than failing the whole view: LoadPulseConfig's own error is the
	// watch loop's to report.
	if cfg, err := LoadPulseConfig(a, errw); err == nil && cfg.Armed {
		in.PulsePersona, in.Pulsing = cfg.Persona, true
		// ADR 0093 D3's switch is read live here too, which is the point of
		// it being an flock: `posse status` is a separate process with no
		// memory of the loop, and the kernel answers both the same way.
		in.PulseFeed, in.PulseWedge = cfg.Feed, pulseWedgeBound(cfg)
	}
	return in
}

// ─── the three renderings ────────────────────────────────────────────────────

// GovLines is the log/prompt rendering: one stable token per condition,
// joined. It is what the watch log records and what the pulse's prompt
// carries as hints — the same bytes, so a persona greps one string and finds
// both.
func GovLines(s GovSet) string { return strings.Join(s.Keys(), "; ") }

// GovReport is the human rendering — `posse status` and, one row per line,
// the cockpit's GOVERNANCE block. URGENT first, then LANE, each in key
// order, because the split is the only ranking the set has.
func GovReport(w io.Writer, s GovSet, failed []error) {
	for _, err := range failed {
		fmt.Fprintf(w, "  ?  %v\n", err)
	}
	if len(s) == 0 {
		if len(failed) == 0 {
			fmt.Fprintln(w, "nothing needs a human")
		} else {
			fmt.Fprintln(w, "no condition found — but the set above could not be read, so this is not an all-clear")
		}
		return
	}
	for _, c := range GovOrdered(s) {
		fmt.Fprintf(w, "%-7s %-3s %s\n", c.Class, c.Row(), c.Detail)
	}
}

// GovOrdered is the display order: URGENT before LANE, key order within
// each. ShopCheck's own order is key order alone, because a fingerprint must
// not change when a condition changes class.
func GovOrdered(s GovSet) GovSet {
	out := append(GovSet(nil), s...)
	sort.SliceStable(out, func(i, j int) bool {
		ai, bi := out[i].Class == GovUrgent, out[j].Class == GovUrgent
		if ai != bi {
			return ai
		}
		return out[i].Key < out[j].Key
	})
	return out
}

// GovSummary is the one-line form the cockpit heading and a `posse status`
// header use: "2 URGENT · 3 LANE", or the all-clear.
func GovSummary(s GovSet) string {
	urgent, lane := 0, 0
	for _, c := range s {
		if c.Class == GovUrgent {
			urgent++
		} else {
			lane++
		}
	}
	if urgent == 0 && lane == 0 {
		return "clear"
	}
	if urgent == 0 {
		return fmt.Sprintf("%d LANE", lane)
	}
	if lane == 0 {
		return fmt.Sprintf("%d URGENT", urgent)
	}
	return fmt.Sprintf("%d URGENT · %d LANE", urgent, lane)
}

// watchLogRow is G7's third key: a live loop whose log is not being written
// (ranger-base-n00wn). Empty key means the record is arriving.
//
// The cadence comes from the config that ARMED the loop, because that is the
// launch this row is about — `autostart_interval:` is the base and
// `autostart_max_interval:` the backed-off cap, defaulting to 8x the base
// exactly as cmd/posse does when the flag is absent, and an unreadable cap
// takes the default the way plugin/autostart.sh takes it rather than
// standing the reading down. WatchLogStaleAfter turns the pair into the
// longest silence a healthy loop can have, and names what that reading
// cannot see.
//
// suspended is GovInputs.suspended — the witnessed sleep inside the window,
// zero for every process that has no witness — and the age compared to the
// threshold is the log's wall age MINUS it (ADR 0064 D1-D2). The threshold is
// the watchdog's budget and the watchdog's clock is Go monotonic, which on
// darwin does not advance across a suspend (suspend.go's head), so comparing
// it to a wall age was comparing two different quantities: on 2026-10-01 a
// box that slept 5h30m woke with a log that old, a loop that had done nothing
// wrong, and `loop-mute` URGENT in the first pulse after the wake. The
// detail still names the WALL age, because that is what the file's mtime
// says and a row the operator cannot reconcile with `ls -l` is worse than no
// row; the awake age and the discount arrive beside it.
func watchLogRow(a *App, interval string, now time.Time, suspended func(since, now time.Time) time.Duration) (string, string) {
	base, err := ParseInterval(interval)
	if err != nil {
		// Unreachable from ShopCheck (the arm-broken arm above caught it),
		// but a threshold derived from a zero would call every loop mute.
		return "", ""
	}
	maxInterval := 8 * base
	if s := a.CfgGet("autostart_max_interval", ""); s != "" {
		if d, err := ParseInterval(s); err == nil {
			maxInterval = d
		}
	}
	path := WatchLogPath(a)
	mt, ok := WatchLogMtime(path)
	if !ok {
		return "loop-mute", fmt.Sprintf("a watch loop holds %s but there is no log at %s — the fleet's retrospective record is not being written",
			AbbrevHome(WatchLockPath(a)), AbbrevHome(path))
	}
	after := WatchLogStaleAfter(base, maxInterval)
	wall := now.Sub(mt)
	slept := suspended(mt, now)
	if age := wall - slept; age > after {
		return "loop-mute", fmt.Sprintf("a watch loop is running but %s was last written %s ago, past the %s a live loop can be quiet — its output is going somewhere else and no window can be reconstructed%s",
			AbbrevHome(path), BlindFor(wall), BlindFor(after), suspendDiscount(age, slept))
	}
	return "", ""
}
