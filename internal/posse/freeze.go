package posse

// FREEZE — the store behind `posse freeze` / `posse thaw`, its two
// refusals, and the lines both verbs print.
//
// Design: ADR 0102 D1-D2
// (docs/adr/0102-a-freeze-is-a-scoped-pause-keyed-on-a-label-and-inherited-one-hop.md,
// bead ranger-base-miei8, from ranger-base-3ye0z). A freeze is a SCOPED
// pause: PAUSE stops the whole shop, a freeze stops the beads under one
// label. So this file sits beside pause.go on purpose and borrows its whole
// shape — the flat `by:`/`at:`/`why:` file, the mandatory why, the read-back
// that reports what it actually stored, the idempotent clear that names
// what it lifted, and PauseActor as the authority. A freeze is strictly
// gentler than the pause those two already hold.
//
// What is NOT here, by slice:
//
//   - the one-hop predicate and the dispatch gate (D3, D5) — ranger-base-6moz5.
//   - verify-after carrying the label onto the verify bead (D4) —
//     ranger-base-wpiwa.
//
// And one thing D1 asks for that waits on the first of those: bare `posse
// freeze` is specified to print "the count of open beads each one holds",
// and that count IS the D3 predicate (a bead carries the label, or its
// direct `discovered-from` parent does). Deriving it here would be that
// predicate written a second time, to disagree with the first the week
// after. This file has no store read at all — ranger-base-6moz5's pass,
// which already pays the one `bd list --all --json` D5 prices, is where the
// number comes from. FreezeListLines leaves the room for it.
//
// ONE FILE PER LABEL (D1): `posse thaw <label>` removes one file, so a thaw
// cannot race a second freeze the way a rewritten list would, and the
// directory being gone means nothing is frozen.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// FreezeDirName is the directory under state/ — one file per frozen label.
const FreezeDirName = "freeze"

// FreezeDir is state/freeze. Like PausePath this is a NEW store and not a
// copy of another's: freeze intent is a new fact with a single writer.
func FreezeDir(a *App) string { return filepath.Join(a.StateDir, FreezeDirName) }

// FreezePath is state/freeze/<label>.yaml. The label is the filename, which
// is the whole reason WriteFreeze refuses a label that is not a plain token.
func FreezePath(a *App, label string) string {
	return filepath.Join(FreezeDir(a), label+".yaml")
}

// Freeze is what one state/freeze/<label>.yaml says. Present=false is the
// ordinary case, exactly as it is for Pause.
type Freeze struct {
	Present bool
	Label   string
	By      string
	At      string
	Why     string
	// route is this freeze's key as a Route — ADR 0103 D2's fourth arm, the
	// one the refusal does not read, because the label a freeze is armed on
	// is precisely the label the GATE then asks beads about (D3). It is
	// unexported and set only where the freeze is read off disk, which is
	// what makes ReadFreezes its only constructor: a Freeze that is not
	// Present carries none, and nothing else in this shop can mint one.
	route Route
}

// ValidFreezeLabel reports whether a label may key a freeze.
//
// It is ValidName's answer, and deliberately not a looser one: the label
// becomes a path element (FreezePath), so `..`, `a/b` and an empty string
// have to be out by construction rather than by a sanitizer somebody
// remembers to call. ValidName already rules out every path-shaped spelling
// and a leading '-' (rangerhq-qv5 — a name that reads as a flag everywhere
// it is typed back), and no ordinary bead label is turned away by it: every
// label this shop routes on (`code`, `architecture`, `security`, `qa`,
// `vuln-private`, `question`, `risk`, `debt`) satisfies it, which is the
// point — those are refused by the SECOND check and named as routing
// (freezeRoutes), not turned away here as unspellable, so the refusal an
// operator reads says which thing is wrong.
func ValidFreezeLabel(label string) bool { return ValidName(label) }

// freezeRoutes answers whether anything in this shop routes or classifies on
// this label, and says WHERE, or "" when nothing does. It is D2's refusal.
//
// There are two sources and the second was missing for a day
// (ranger-base-r2l4r, from the verify round ranger-base-pgdh2). D2 is
// written as "a freeze label must not appear in any agent's `labels:`", and
// the first implementation read exactly that sentence: a walk of the roster
// and nothing else. The sentence is narrower than its own reason. What makes
// a freeze label dangerous is that the shop READS THE LABEL BACK OFF A BEAD
// and decides something — hiring, classifying, withholding, deduping — and
// in this shop five such labels are carried by no PID at all. MEASURED
// 2026-12-26 on linux against this instance's 11-PID roster, before this
// change: `posse freeze question`, `risk`, `debt`, `project` and
// `vuln-private` were each accepted, exit 0, file written. With D3/D5 landed
// (ranger-base-6moz5) `posse freeze question` would hold every open
// `question` bead — the operator's own ASK beads, and the rung a blocked
// seat escalates on — and `posse freeze vuln-private` every private
// vulnerability. That is "stopping a lane", which D2's own last sentence
// says this ADR does not provide.
//
// So the roster walk is one arm and the Route registry is the other. Order:
// the roster first, because the PID is the more useful thing to say when
// both answer ("pick another label" is useless without which lane took this
// one), and because the code arm's answer for a label like `code` would name
// one of several sites.
//
// THE SECOND ARM USED TO BE A HAND-KEPT TABLE (`freezeRoutedLabels`), and it
// is the registry now — ADR 0103 D2, ranger-base-c9a6b. Nothing here derives
// the membership and nothing needs to: a routing site cannot ask a bead
// about a label without a Route, and getting a Route registers the label
// (labelroute.go). The table that was here went one day before one reading
// of it found a member it had missed, which is what the inversion is for.
//
// THE ROSTER ARM IS A ROUTE CONSTRUCTOR TOO as of ranger-base-grqp5, and the
// sentence this prints for it lives at rosterRoute rather than here: §4's
// matcher asks a bead the same question about the same label
// (dispatch.labelMatches), so one of the two sites would otherwise have
// spelled the reason and the other — the one that gives the label its
// meaning — nothing at all. The walk is still freezeRoutingPID's, below.
//
// THE PREFIX ARM IS THE THIRD READING AND IT IS LAST (ranger-base-as7x8).
// Every arm above answers for a label spelled in full and this function
// compares WHOLE, so `tier:<x>` — read back by BeadLabels.TierOverride, ADR
// 0003 §2's second step — was a label posse routes on that no equality could
// see. It is asked after the two arms that enumerate because an equality is
// the more specific answer wherever both could reply.
//
// FOR `tier:` ITSELF WriteFreeze NEVER REACHES THIS LINE, and saying so is
// the honest half: ':' is no ValidName character, so refusal 1 (the label is
// not a token) fires first and prints the token reason. The arm is not
// therefore decoration — but what keeps it is now ONE of the two reasons it
// was written with, and the other has expired (ranger-base-wfd25). It used
// to say "Scope reaches it for every label on every bead a D6a filer copies
// from, which is where the live defect was". Scope runs refusal 1 first now,
// exactly as WriteFreeze does (freezeAccepts), so a `tier:` label is dropped
// there as an unspellable label and never reaches this function at all. What
// stands is the second reason, and it stands alone: a prefix spelled in
// freeze-able characters — `tier-<x>`, were one declared tomorrow — is caught
// here and would be caught nowhere else, because the token check waves it
// through and no equality can see it.
func freezeRoutes(a *App, label string) string {
	if r, ok := rosterRouteFor(a, label); ok {
		return r.why
	}
	for _, r := range routedRoutes(a) {
		if r.label == label {
			return r.why
		}
	}
	if r, ok := prefixRouteFor(label); ok {
		return r.why
	}
	return ""
}

// freezeAccepts is "a label `posse freeze` would accept" as one predicate —
// D6a's own words for its copy set (ADR 0102 D6a), spelled once so that the
// copy set and the refusal cannot be two different derivations.
//
// IT IS BOTH OF WriteFreeze's REFUSALS AND IN WriteFreeze's ORDER, which is
// the whole of ranger-base-wfd25. The refusal is two checks — the label is a
// token (ValidFreezeLabel), and nothing routes it (freezeRoutes) — and until
// this existed `BeadLabels.Scope` ran only the SECOND. So a label bd accepts
// and `posse freeze` does not was copied onto every bead a D6a filer files
// and taught as a literal `-l` flag by the work prompt's filing rungs (D6c),
// where it is no scope at all: a freeze cannot be armed on it. MEASURED
// 2026-12-28 over this box's store, 4,816 beads and 59 distinct labels: six
// labels fail the token check and five of them are live scope spellings
// (`bd` accepts a label containing a space). `RepoLabel` — D6a's other half,
// for the filers with no source bead to copy from — has run both checks in
// this order since it landed, so what this closes is the two halves of one
// decision disagreeing about what a scope label is.
//
// The order is WriteFreeze's and for WriteFreeze's stated reason: a label
// that cannot be a filename cannot be compared to anything useful, and the
// roster walk behind freezeRoutes reads every PID off disk. A boolean cannot
// say WHICH refusal fired, which is why WriteFreeze still spells the two
// itself — its two refusals print different reasons, and an operator reading
// one needs to be told whether to pick another label or respell this one.
// That leaves one agreement to keep by hand, and it is kept by a test rather
// than by a comment: TestFreezeAcceptsAgreesWithTheVerbItNames pins this
// against WriteFreeze's own verdict over both refusal classes, so a third check
// added to the verb reds here.
//
// It does NOT trim: every caller has already trimmed (Scope, and RepoLabel's
// path base), and a predicate that trimmed would answer yes for `" posse "`,
// which is not the string the caller would then copy.
func freezeAccepts(a *App, label string) bool {
	return ValidFreezeLabel(label) && freezeRoutes(a, label) == ""
}

// freezeRoutingPID answers which persona's `labels:` carries this label, and
// what that persona's lane is, or ("", "") when none does.
//
// It is pidCarryingLabel's walk with the COORDINATOR left in, and that is
// the one difference worth stating. pidCarryingLabel excludes her because
// its question is "which lane does arming this share seat someone on", and
// dispatch never hires that role. The question here is different and
// stricter: D2 says a freeze label must not appear in any agent's `labels:`
// at all. A label the coordinator carries for triage is still a lane label,
// and with D3 freezing one would freeze the findings of all that lane's
// work, which D2 names as the thing this ADR does not provide.
//
// What it catches is a label ONLY she carries — in this shop `orchestration`
// — and that is all it has ever caught. It was argued for on `question`,
// which was wrong twice over: the coordinator here carries `[orchestration,
// ops]`, so `question` was accepted either way, and `question` is refused
// now by freezeRoutedLabels and not by any roster walk. The arm stays
// because the reason stands on `orchestration` alone, and reading one more
// PID costs nothing.
//
// A PID that does not load carries no labels anywhere in dispatch (ADR 0033
// §4 reads the roster through LoadAgent), so it carries none here either.
func freezeRoutingPID(a *App, label string) (string, string) {
	for _, name := range a.ListAgents() {
		ag, err := a.LoadAgent(name)
		if err != nil {
			continue
		}
		if hasLabel(ag.Labels, label) {
			return ag.Name, strings.Join(ag.Labels, ", ")
		}
	}
	return "", ""
}

// WriteFreeze records the scoped stop and returns it AS STORED.
//
// Every clause of this mirrors WritePause for the reason stated at the head
// of the file, including the round trip: the flat-YAML reader takes a line,
// so a why carrying " #" (a comment, to it) or a newline would come back
// shorter than what was typed. The writer flattens what it can — whitespace,
// which also closes the "why: ...\nby: someone-else" injection — and SAYS SO
// when the stored form still differs. A stop must never fail over its own
// formatting, so that is a warning and never a refusal.
//
// The two things it DOES refuse are D1's and D2's, and both are refusals
// rather than warnings because each would make the freeze mean something
// other than what was asked for:
//
//  1. a label that is not a plain label token. It becomes a filename.
//  2. a label this shop ROUTES OR CLASSIFIES ON — some PID's `labels:`, or
//     one of the labels posse's own code and config read back off a bead
//     (freezeRoutes). A freeze label must not route: adding it to a bead
//     would move the bead to another lane or change its class, and with D3
//     freezing a lane label such as `code` would freeze the findings of all
//     of that lane's work. Stopping a lane is a different act, and ADR 0102
//     does not provide it.
//
// Order matters: the token check is first, because a label that cannot be a
// filename cannot be compared to anything useful and the roster walk reads
// every PID off disk.
func WriteFreeze(a *App, by, label, why string, at time.Time, errw io.Writer) (Freeze, error) {
	by, label, why = flatScalar(by), strings.TrimSpace(label), flatScalar(why)
	if !ValidFreezeLabel(label) {
		return Freeze{}, Die("refused: %q is not a label token — a freeze is keyed on one label and stored as %s, so it may hold letters, digits, '_' and '-' only, and may not start with '-' (ADR 0102 D1)",
			label, AbbrevHome(FreezePath(a, "<label>")))
	}
	if why == "" {
		return Freeze{}, Die(`posse freeze needs a reason: posse freeze <label> "<why>" — every pass that holds a bead under it prints it`)
	}
	if where := freezeRoutes(a, label); where != "" {
		return Freeze{}, Die("refused: %s routes work — %s. A freeze label must not route (ADR 0102 D2): adding it to a bead would move the bead to another lane or change its class, and freezing a lane label would freeze the findings of all of that lane's work. Stopping a lane is a different act, and `posse freeze` is not it",
			label, where)
	}
	path := FreezePath(a, label)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return Freeze{}, err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "by: %s\n", by)
	fmt.Fprintf(&b, "at: %s\n", at.UTC().Format(time.RFC3339))
	fmt.Fprintf(&b, "why: %s\n", why)
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return Freeze{}, err
	}
	f := ReadFreeze(a, label)
	if f.Why != why && errw != nil {
		fmt.Fprintf(errw, "warning: the reason is stored as %q — that is what %s gives back and what every pass holding a bead under %s will print\n",
			f.Why, AbbrevHome(path), label)
	}
	return f, nil
}

// ReadFreeze reads one label's file. A file that exists but parses to
// nothing is still a freeze, for ReadPause's own reason: the operator (or
// the coordinator) put it there, and declining to see it because a field is
// missing would be the surface deciding a malformed stop is no stop.
func ReadFreeze(a *App, label string) Freeze {
	return readFreezeFile(FreezePath(a, label), label)
}

func readFreezeFile(path, label string) Freeze {
	if st, err := os.Stat(path); err != nil || st.IsDir() {
		return Freeze{Label: label}
	}
	return Freeze{
		Present: true,
		Label:   label,
		By:      YamlGet(path, "by"),
		At:      YamlGet(path, "at"),
		Why:     YamlGet(path, "why"),
		route:   freezeKeyRoute(label),
	}
}

// ReadFreezes is every freeze in force, sorted by label.
//
// The directory being absent is the ordinary case and not an error — "the
// directory being gone means nothing is frozen" (D1) — and so is a directory
// posse cannot read: this is the read half of a stop, and the gate that
// consults it (D3) decides what an unreadable one means, not the store.
//
// It takes the label from the FILENAME rather than from anything inside the
// file, so a freeze is named by the one thing `posse thaw` can address. A
// `.yaml` whose stem is not a label token therefore still shows up: nothing
// posse writes can produce one, but a hand-placed file IS a freeze somebody
// put there, and a listing that hid it would hide the reason dispatch was
// holding beads.
//
// The sort is explicit for ListAgents' own stated reason — this order is a
// decision the code makes and can be read, not whatever os.ReadDir hands
// back — and it is belt-and-braces today: os.ReadDir already returns its
// entries sorted by filename, so REMOVING the sort changes no observable,
// and no test here can tell the two apart (MEASURED 2026-12-26,
// ranger-base-miei8: deleting the sort.Slice leaves
// TestReadFreezesIsEveryFreezeSortedByLabel green). It stays because the
// order is load-bearing for a reader — bare `posse freeze` and D5's
// per-pass lines are two renderings of one set — and because `.yaml` is not
// the only thing the stem could become.
func ReadFreezes(a *App) []Freeze {
	ents, err := os.ReadDir(FreezeDir(a))
	if err != nil {
		return nil
	}
	var out []Freeze
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".yaml") {
			continue
		}
		label := strings.TrimSuffix(e.Name(), ".yaml")
		if f := readFreezeFile(filepath.Join(FreezeDir(a), e.Name()), label); f.Present {
			out = append(out, f)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Label < out[j].Label })
	return out
}

// ClearFreeze lifts one label's freeze and returns what it lifted, so `posse
// thaw` can name it. A file that is not there is not an error: a thaw is
// idempotent, the way a stop's off switch has to be, and ADR 0102 D1 calls
// it "the whole undo".
//
// It leaves the labels on the beads (Consequences): they do nothing once no
// freeze names them, and they show afterwards what was frozen.
func ClearFreeze(a *App, label string) (Freeze, error) {
	f := ReadFreeze(a, label)
	if !f.Present {
		return f, nil
	}
	if err := os.Remove(FreezePath(a, label)); err != nil && !os.IsNotExist(err) {
		return f, err
	}
	return f, nil
}

// FreezeClause is the "— by X, at Y, why: Z" tail every rendering of a
// freeze shares, off the same builder PauseClause uses. One vocabulary: a
// stop named two ways is a stop somebody has to correlate.
func FreezeClause(f Freeze) string {
	return stopClause(f.By, f.At, f.Why, "(the freeze file names neither freezer nor reason)")
}

// FreezeLine is the one line a freeze is named by wherever it is printed —
// "frozen: <label> — by X, at Y, why: Z". D5's per-pass summary is this line
// with the count in it, which is why FreezeListLines takes the count as an
// argument rather than deriving one.
func FreezeLine(f Freeze) string { return "frozen: " + f.Label + FreezeClause(f) }

// FreezeListLines renders the freezes in force for bare `posse freeze`, one
// line each, newest wording first and ADR 0102 D1's own shape.
//
// count is asked for rather than computed: the number D1 wants is the count
// of open beads each freeze HOLDS, which is the D3 one-hop predicate
// (ranger-base-6moz5) and not a property of this store. A nil count — all
// this slice can honestly supply — prints the freeze without a number rather
// than printing a wrong one.
func FreezeListLines(fs []Freeze, count func(label string) (int, bool)) []string {
	var out []string
	for _, f := range fs {
		line := FreezeLine(f)
		if count != nil {
			if n, ok := count(f.Label); ok {
				line = fmt.Sprintf("frozen: %d bead(s) under %s%s", n, f.Label, FreezeClause(f))
			}
		}
		out = append(out, line)
	}
	return out
}
