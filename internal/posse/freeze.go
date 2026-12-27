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
// So the roster walk is one arm and freezeRoutedLabels is the other. Order:
// the roster first, because the PID is the more useful thing to say when
// both answer ("pick another label" is useless without which lane took this
// one), and because the code arm's answer for a label like `code` would name
// one of several sites.
func freezeRoutes(a *App, label string) string {
	if pid, lanes := freezeRoutingPID(a, label); pid != "" {
		return fmt.Sprintf("the %s PID carries it (labels: %s)", pid, lanes)
	}
	for _, r := range freezeRoutedLabels(a) {
		if r.label == label {
			return r.where
		}
	}
	return ""
}

// freezeRoutedLabel is one label this shop reads back off a bead, and the
// site that reads it.
type freezeRoutedLabel struct{ label, where string }

// freezeRoutedLabels is every label posse itself routes or classifies on,
// PID frontmatter aside.
//
// Every entry is the IDENTIFIER the routing site uses, or the config key it
// is read from — never a string retyped here. That is the whole of what
// keeps this table from disagreeing with the code it describes: a rename or
// a changed value moves both at once, and the config arms are read live, so
// an instance that verifies `-l infra` closes or splits its ration on
// `-l project` has those labels refused without anybody editing posse.
//
// What this CANNOT see, said plainly because the last version of D2's rule
// was also narrower than it looked: a routing label ADDED tomorrow. Nothing
// here derives the membership — the candidates are string constants and bare
// literals spread over a dozen files, with no syntax that separates a bead
// label from any other token, so the obvious censuses (name ends in
// `Label`/`Lane`; the arguments of the three read-back functions) each need
// more hand-written exemptions than they catch, which is the drift this
// comment would be guarding against wearing a second hat. The debt is filed
// as ranger-base-u376z, with the three denominators and why each was
// rejected. Until it is paid, a reader who adds a label the shop decides on
// adds it here.
//
// It is being paid by inversion rather than by a fourth census: ADR 0103
// makes a routed label a `Route` built only by a registered arm, so getting
// one registers the label and this list goes away (D2; the slice is
// ranger-base-c9a6b). What proved the inversion was needed is the
// `tier_by_label:` arm at the foot of this function — a member found one day
// after the hand table landed, by one reading of it.
func freezeRoutedLabels(a *App) []freezeRoutedLabel {
	out := []freezeRoutedLabel{
		// Carried by no PID in this shop — the five that escaped, plus
		// `ci-red`, which escaped with them and the bead did not probe.
		{SettleQuestionLabel, "it is the operator's lane and the rung a blocked seat escalates on — the fire loop and LaunchBead refuse to dispatch a bead carrying it, and governance G3 reads it back (settleopen.go, dispatch.go, govern.go)"},
		{SettleRiskLabel, "governance G3 reads it back beside `question` — an unanswered risk bead is a row on the attention surface (settleopen.go, govern.go)"},
		{ClassDebt, "it is a bead CLASS: BeadClass reads it off the labels, so every census and the shop pulse line count a bead carrying it as debt (beads.go)"},
		{VulnPrivateLabel, "it is what withholds a bead from a public rendering, and it is an always-verify label (vulnprivate.go, verifyafter.go)"},
		{CIRedLabel, "it is the ci-watch dedupe: the open bead carrying it is how ci-watch knows it has already filed, and verify-after reads it back too (ciwatch.go, verifyafter.go)"},
		{CIRedLane, "it is the lane ci-watch routes a red build into (ciwatch.go)"},

		// Lane labels a PID carries in the shipped roster and in this one,
		// so the walk above already refuses them today. They are here
		// because posse's OWN code reads them back, which does not depend on
		// a roster: an instance whose PIDs are named differently still has
		// verify-after, merge-back and the landed-file handoff reading these.
		{VerifyLabel, "verify-after reads it back to tell a verify bead from the closes it answers (verifyafter.go)"},
		{verifySkipSecurityLabel, "it is an always-verify label and the wall-watch handoff's dedupe (verifyafter.go, wallwatch.go)"},
		{MergeBlockedLabel, "it routes the merge-back handoff and is the listing that handoff's dedupe reads back (dispatch.go, retire.go)"},
		{landedFileLabel, "the landed-file handoff files under it and reads it back to dedupe (landedfile.go)"},
		{landedHealthLabel, "the landed-health handoff files under it and reads it back to dedupe (landedhealth.go)"},
	}

	// The CONFIG arms, read live. There are three; these are the first two.
	// `launch_share_label:` is the one the bead measured; `verify_labels:`
	// is the same shape and was never probed. Both already refuse a label
	// that is a §4 lane on their own (LaunchShareFor's dormant arm), which
	// is this rule from the other end.
	if l := strings.TrimSpace(YamlGet(a.ConfigPath, "launch_share_label")); l != "" {
		out = append(out, freezeRoutedLabel{l, "it is `launch_share_label:` in config.yaml — a bead carrying it is the launch share's class (launchshare.go)"})
	}
	for _, l := range a.verifyLabels() {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, freezeRoutedLabel{l, "it is a `verify_labels:` label — a close carrying it is a close verify-after files a verify bead for, and it names that bead's lane (verifyafter.go)"})
		}
	}

	// The THIRD config arm, and the proof of what the paragraph above says
	// this table cannot see: `tier_by_label:` was missed, and it was found
	// one day after the table landed, by one reading (ADR 0103 Context,
	// ranger-base-2vqz7). BeadTier reads it back off the bead's labels to
	// pick the tier a seat is hired at — a real routing decision, and on an
	// instance that ships no PID carrying `adr` the roster walk above says
	// nothing about it, so `posse freeze adr` was accepted.
	//
	// The membership comes from tierByLabel() itself rather than from a
	// reading of its rule, so the fallback cannot drift: the configured keys
	// when the key exists (even empty), else DefaultTierByLabel's. Two
	// consequences a reader will look for —
	//
	//   - every KEY is here, including one whose value is not a valid tier.
	//     BeadTier ignores such a value (ValidTier), so the label decides
	//     nothing today; it is still refused, because D4's rule is that
	//     every label posse reads at all counts and the safe error is to
	//     refuse — and because a typo'd tier is a thing somebody fixes,
	//     which would arm a freeze on a label that then started routing.
	//   - a key that is ALSO a static entry above is matched by that entry
	//     first and keeps its reason, which is the more specific of the
	//     two. Two of the eight default keys are: `architecture` is
	//     landedHealthLabel and `security` is verifySkipSecurityLabel, so
	//     both were refused before this arm existed and are refused by it
	//     whatever `tier_by_label:` says.
	//
	// Sorted because a map's range order is random and this slice is the
	// table: nothing today reads it in order, and nothing should have to
	// find out that it could not.
	byTier := a.tierByLabel()
	tierKeys := make([]string, 0, len(byTier))
	for l := range byTier {
		if l = strings.TrimSpace(l); l != "" {
			tierKeys = append(tierKeys, l)
		}
	}
	sort.Strings(tierKeys)
	for _, l := range tierKeys {
		out = append(out, freezeRoutedLabel{l, "it is a `tier_by_label:` key — BeadTier reads it back off the bead's labels to pick the model tier the seat is hired at (dispatch.go)"})
	}
	return out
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
