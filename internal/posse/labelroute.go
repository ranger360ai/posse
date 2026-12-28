package posse

// LABELROUTE — a label posse reads back off a bead is a Route, and the arms
// that construct one are the table of them.
//
// Design: ADR 0103 D1-D2
// (docs/adr/0103-a-label-posse-reads-back-is-a-route-and-the-table-is-the-registry-of-their-constructors.md,
// bead ranger-base-c9a6b, from ranger-base-u376z). It replaces the hand-kept
// `freezeRoutedLabels` table that ADR 0102 D2's refusal used to read
// (ranger-base-r2l4r), and it replaces it by INVERSION rather than by a
// fourth census: three mechanical denominators for "which string constants
// are bead labels" were measured and each needed more hand-written
// exemptions than it caught (the bead has all three), so nothing here tries
// to derive the membership. Instead a routing site cannot ask a bead about a
// label without a Route, and a Route cannot be had without registering it.
// The table is the source.
//
// What that buys, concretely: the day `freezeRoutedLabels` landed, one
// reading of it against the code found a member it had missed
// (`tier_by_label:`, ranger-base-2vqz7) — one miss per reading is the
// failure rate of a hand-kept census. A label routed on tomorrow is
// registered tomorrow, because registering is how the writer gets the thing
// the read site takes.
//
// WHAT IS STILL HAND-WRITTEN, said once (D4): the `why` prose. Nothing can
// derive it, and it is what the refusal prints — "pick another label" is
// useless without which site took this one. And every label posse reads AT
// ALL counts as routing, for both D2's refusal and D6a's copy: telling
// routing apart from merely reading would be a second judgment, and the safe
// error is to refuse.
//
// All three slices have landed. D3's pin — the thing that makes the type a
// boundary rather than a convention, so that no reader inside this package
// can range a BeadLabels or build a Route literal — is
// internal/treepins/labelroute_qa_test.go (ranger-base-jwue1), doored by
// `make treepins-check`; it landed last on purpose (ADR 0103 Consequences).
// Scope's consumers are D6a's filing sites (ranger-base-1kklf, through
// labelsWith below), and ScopeSet's is D6b's partition key
// (ranger-base-ela93).
//
// A FIFTH ARM landed after those three — prefixArm, for a label posse reads
// back by a prefix (ranger-base-as7x8). Its paragraph is at the declaration;
// D2 as accepted had four.
//
// Every non-test reader of a bead's labels is through these methods as of
// ranger-base-grqp5 (slice 2), dispatch's included: the §4 roster match
// (labelMatches), BeadTier's two steps, the two `question` refusals,
// LaunchShare.In and the prompt head's `labels:` line. `hasLabel` keeps only
// the label lists that are NOT a bead's — a PID's `labels:` frontmatter, the
// matcher's own matched set, and a list a filer is building for a bead it is
// about to create — and dispatch.go says so at its declaration.

import (
	"fmt"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// ─── D1 · a bead's labels are one named type ─────────────────────────────────

// BeadLabels is the `labels` of one bead, and its methods are the only
// readers (D1). It is a NAMED SLICE and not an opaque struct for two
// measured reasons: JSON decoding is unchanged, and the 123 `Labels:
// []string{...}` literals in this package's tests still compile, because an
// unnamed slice literal is assignable to a named slice type. An opaque
// `struct{ s []string }` would break both and buy nothing — posse's readers
// are INSIDE this package, where the same pin is needed either way.
//
// The two fields it types are the two `json:"labels"` ones: BdIssue.Labels
// (every listing) and BdLineageRow.Labels (the lineage read).
type BeadLabels []string

// Has is "does this bead carry that route's label".
//
// It TRIMS the bead's label, which is the wider of the two readings this
// package used to carry and is deliberately the one kept: `hasLabel`
// compared bare, while BeadClass and vulnPrivateAsked both compared
// `strings.TrimSpace(l)`. A label whose spelling differs from another's by
// surrounding whitespace is the same label to every reader of it — bd
// normalizes what it stores, so no live store has ever produced the
// difference — and one answer to "does this bead carry `debt`" is worth more
// than two that agree today.
func (bl BeadLabels) Has(r Route) bool {
	for _, l := range bl {
		if strings.TrimSpace(l) == r.label {
			return true
		}
	}
	return false
}

// HasAny is Has over a set, and it is the shape every policy read wants: a
// close carrying one of `verify_labels:`, a bead carrying one of the
// always-verify labels. False for an empty set, which is the honest answer
// and is what every caller already relies on (verify-after reads an empty
// `verify_labels:` as "off" BEFORE it gets here).
func (bl BeadLabels) HasAny(rs ...Route) bool {
	for _, r := range rs {
		if bl.Has(r) {
			return true
		}
	}
	return false
}

// First is HasAny when the caller needs to know WHICH, and the order it
// answers in is the BEAD's own and not the set's.
//
// That order is the whole reason it is a separate method rather than a loop
// at the call site. ADR 0003 §2's third step is "tier_by_label, first
// matching label in bead order", and a bead carrying two of that map's keys
// must resolve to the tier it resolved to before this type existed. HasAny
// cannot say which answered, and ranging the Routes answers in the
// REGISTRY's order — which for the config arms is sorted, so a reader who
// reached for HasAny plus a range would have silently reordered a decision
// ADR 0003 fixes. Of the Dial B defaults, `doc` sorts before `security` and
// tiers the other way, so [security, doc] is the case that tells the two
// orders apart; TestBeadTierResolution pins both of its orders.
//
// Trimmed on the bead's side exactly as Has is, and for the same reason: one
// answer to "does this bead carry `code`".
func (bl BeadLabels) First(rs ...Route) (Route, bool) {
	for _, l := range bl {
		l = strings.TrimSpace(l)
		for _, r := range rs {
			if l == r.label {
				return r, true
			}
		}
	}
	return Route{}, false
}

// TierOverride is the `tier:<x>` prefix rule — ADR 0003 §2's second step,
// the one a bead's own labels can spell. It answers with the tier and the
// LABEL it came from, because the label is what the pass prints as the
// reason, and ("", the zero Route) when no label carries a valid tier.
//
// THE LABEL IT ANSWERS WITH IS A ROUTE, AND IT COMES FROM THE PREFIX ARM
// (ranger-base-as7x8). That is the whole of what makes this rule registered
// rather than hand-spelled: the prefix lived here as a bare `"tier:"`
// literal, which is a label posse reads back off a bead with no arm behind
// it, so `freezeRoutes` could not see it and `Scope` — the complement of
// that refusal — copied `tier:fast` onto every bead D6a's filers file. The
// arm is asked here both times (covers, suffix), so the prefix is spelled
// once and the reader and the refusal cannot drift.
//
// ValidTier is applied here rather than by the caller for the reason the
// rule exists: `tier:nonsense` is a filing typo, and a typo must not change
// the tier a seat is hired at. A label whose tier is invalid is no override
// — exactly as it is today — and the freeze refusal still names it, because
// D4 counts every label posse reads at all. The arm COVERS it either way,
// which is tierByLabelArm's rule for a typo'd value reached from the other
// side.
//
// Its one caller is BeadTier, and that migration is ranger-base-grqp5
// (slice 2). It is declared here because D1 names it as one of this type's
// methods and the registry's own file is where it belongs; a method with no
// caller costs a reader one paragraph and costs the compiler nothing.
func (bl BeadLabels) TierOverride() (tier string, label Route) {
	for _, l := range bl {
		l = strings.TrimSpace(l)
		if !tierLabelArm.covers(l) {
			continue
		}
		if t := tierLabelArm.suffix(l); ValidTier(t) {
			return t, tierLabelArm.route(l)
		}
	}
	return "", Route{}
}

// Display is the one rendering of a label set — the prompt head's `labels:`
// line and verify-after's `- labels:` row. It exists so that a surface that
// only wants to PRINT the labels does not have to range them, which is what
// D3's pin refuses everywhere outside this file.
//
// ADR 0103 names the residual it leaves, accepted: what Display returns is a
// string, and a string can be searched. The pin cannot follow output.
func (bl BeadLabels) Display() string { return strings.Join(bl, ", ") }

// Scope is D6a's copy set: every label on this bead that no registered arm
// names — the complement of the refusal, which is what makes it a copy set
// at all. A label D2 would refuse is a label that routes, and copying one
// onto a filed bead would move that bead to another lane or change its
// class, which is the misroute ADR 0103's Context is about.
//
// IT IS THE COMPLEMENT OF freezeRoutes AND NOT A SECOND READING OF IT. That
// is the whole of why it takes an *App, where D1 spells it `Scope()`: the
// roster arm walks the PIDs and the config arms read config.yaml live, so a
// receiver-only method could answer for the static arm alone and would call
// `project` copyable on the instance that configures it as the launch
// share's class. A second derivation is a second answer, and this one would
// disagree in exactly the cases the inversion was written for.
//
// IT IS THE COMPLEMENT OF THE WHOLE REFUSAL AND NOT OF HALF OF IT
// (ranger-base-wfd25). `posse freeze` refuses on two counts — the label is
// not a token, and something routes it — and this ran only the second until
// freezeAccepts existed, so a label bd accepts and the verb does not came
// back as scope. The live spellings are labels holding a SPACE, five of them
// on this box's store, and `bd create -l "code debt"` is where they come
// from: Scope handed one to D6c's `scopeFlags`, which renders a scope label
// as a literal ` -l ` + label into the `bd create` the work prompt's SPIKE,
// ASK and HANDOFF rungs teach, and a seat typing `-l code debt` as shown
// files a bead labelled `code` with a stray positional `debt`. That is a
// misroute into the developer lane and a bead carrying no repo label, which
// is the leak D6 exists to close.
//
// A LABEL THAT FAILS THE TOKEN CHECK IS DROPPED AND NOT QUOTED, because
// quoting would preserve a label no freeze can be armed on: `posse freeze`
// stores the label as a path element and refuses every spelling that is not
// a name token (ValidFreezeLabel), so such a label is no scope whatever the
// argv does with it. Dropping is also what RepoLabel already answers for a
// repository whose directory name is not a token — it returns "" rather than
// a label it cannot stand behind — so the two halves of D6a now agree.
//
// Its consumer is ranger-base-1kklf, which waits on D3's pin.
func (bl BeadLabels) Scope(a *App) []string {
	var out []string
	for _, l := range bl {
		if l = strings.TrimSpace(l); l == "" {
			continue
		}
		if freezeAccepts(a, l) {
			out = append(out, l)
		}
	}
	return out
}

// ScopeSet is Scope as a SET: the same labels, sorted and deduped. It is
// D6b's partition key and the labels the bead filed for that partition
// carries (verifyRoundGroups, fileVerifyBead), and the ORDER is the whole of
// why it is a second method rather than a sort at the one call site.
//
// A GROUP IS A SET AND A BEAD'S LABEL ORDER IS NOT ONE. verify-after batches
// closes that agree on their scope labels, so two closes carrying `posse` and
// `frozen-upstream` in opposite orders are one group — or they are two verify
// beads where the shop meant one, decided by whichever order bd happened to
// list. FrozenLabels makes that argument one level down and answers it by
// walking a sorted source (ReadFreezes) instead of the bead; here the source
// IS the bead, so the sort is explicit. The two orders therefore agree on the
// frozen subset, which is what lets ADR 0102 D4's arms read unchanged across
// D6b: ReadFreezes is sorted by label too.
//
// Scope itself keeps the bead's own order and is deliberately not changed.
// Its four callers (D6a) each copy onto ONE bead they file, where there is no
// set for two readings to disagree about, and reordering their label lists
// would be a change to a landed filing for no reason at all.
//
// Deduped because a set is, and because the key is a rendering: a bead
// carrying one label twice would otherwise key a group of its own and batch
// with nothing. labelsWith dedupes the bead's labels regardless, so this is
// the key's half of the same promise and not a second one.
func (bl BeadLabels) ScopeSet(a *App) []string {
	out := bl.Scope(a)
	if len(out) < 2 {
		return out
	}
	sort.Strings(out)
	kept := out[:1]
	for _, l := range out[1:] {
		if l != kept[len(kept)-1] {
			kept = append(kept, l)
		}
	}
	return kept
}

// RepoLabel is the OTHER half of D6a, for the filers that have no source
// bead to copy from: the repo label of the directory whose state they report
// (ADR 0102 D6/D6a, bead ranger-base-1kklf). ci-watch, landed health, landed
// file and wall-watch report on a repository rather than on a bead, so there
// is nothing to inherit and the directory is the only thing they know.
//
// It is the repo's own directory name — folded to a label token first when it
// is not one (D6d, foldRepoLabel) — or `<name>-repo` when `posse freeze`
// would refuse that name, which is D6's spelling rule, applied here by the
// same predicate the refusal itself runs rather than by a second reading of
// it, so a repo whose name is a lane gets the suffixed spelling everywhere
// or nowhere. MEASURED 2026-12-26 (ADR 0102 D6): one of this box's repo
// directory names is already a routing label on five PIDs, so the exception
// is used.
//
// THE DIRECTORY IS RESOLVED TO THE REPO FIRST (repoRootOfTree), and that is
// the one place this goes past D6a's shorthand of "the directory's base
// name". Three of the four filers are handed a repo root already, so the
// resolution is the identity for them. The fourth is wall-watch, whose
// directory is a SEAT's cwd — a session worktree under ~/.posse/worktrees,
// whose base name is the seat (`<persona>-<repo>-<bead>`) and not the
// repo. A label spelled per seat is a label no freeze can be armed on and no
// two beads share, which is the opposite of what a repo label is for. The
// resolution never shells out (clonescan.go) and leaves a main checkout
// alone, so it cannot cost these paths anything.
//
// THE NAME IS FOLDED TO A TOKEN BEFORE ANY OF THAT (D6d, amended 2026-12-28
// under ranger-base-17ajg), because `-repo` answers D2's ROUTING refusal and
// nothing else. D2 also refuses a label that is not a name token
// (ValidFreezeLabel, the ValidName shape, because the label becomes the file
// name state/freeze/<label>.yaml — D1), and appending `-repo` adds only
// characters ValidName allows and only at the END, so it repairs neither a
// bad first character nor a bad character in the middle. A repository named
// `my.repo` therefore had NO spelling under D6 at all: this answered "",
// `BeadLabels.Scope` drops a hand-filed `my.repo` (ranger-base-wfd25), and
// that repository's beads carried nothing a freeze could be armed on — this
// ADR's own incident, kept open for one class of name. MEASURED 2026-12-28
// over this box's store (4,816 beads, 59 distinct labels): one such label was
// live, on one bead, which this landing relabelled to its fold.
//
// A COLLISION FAILS SAFE, which is what makes a lossy fold acceptable. `a.b`
// and `a-b` fold to one label, and a freeze armed on it then holds both
// repositories' beads: too much pause, which `posse freeze`'s held count
// shows, and never a leak. Having no label at all is the unsafe failure, and
// it is the one the fold removes. MEASURED 2026-12-28 on this box: 62
// directories under ~/src, one of them not a token, and no fold collides with
// another directory's name. If a collision is ever measured to over-hold work
// somebody needed, ADR 0102 D6d keeps a config alias as the exit hatch.
//
// IT ANSWERS "" RATHER THAN A LABEL IT CANNOT STAND BEHIND, in two cases,
// and a filer that gets "" files exactly what it filed before D6a:
//
//   - the fold comes out empty — an all-punctuation base, or a path that
//     resolves to `/` or `.`. There is no spelling of this rule left to hand
//     back, and stamping a label `posse freeze` cannot be armed on would be
//     scope the operator cannot use.
//   - `<fold>-repo` routes as well. Then both spellings are refused and
//     copying either would move the bead to another lane, which is the
//     misroute this whole predicate exists to prevent.
//
// BOTH CASES ARE ONE PREDICATE ASKED TWICE as of ranger-base-wfd25
// (freezeAccepts), where this used to spell the token check as an early
// return above a routing check asked twice — and under D6d that early return
// IS the hole, because it is what answered "" for a name the fold repairs.
// The empty fold needs no case of its own either: `"" + "-repo"` is `-repo`,
// which ValidName refuses for the leading '-' it would read as a flag, so the
// rule below answers "" for it through the same predicate as everything else.
// What the arrangement buys is that this and `Scope` — D6a's two halves —
// read one spelling of "a label `posse freeze` would accept", which is the
// disagreement wfd25 was filed about.
func RepoLabel(a *App, dir string) string {
	base := foldRepoLabel(filepath.Base(repoRootOfTree(dir)))
	if freezeAccepts(a, base) {
		return base
	}
	if suffixed := base + repoLabelSuffix; freezeAccepts(a, suffixed) {
		return suffixed
	}
	return ""
}

// foldRepoLabel is D6d's spelling, and it is a derivation from a DIRECTORY
// name: a name that is already a label token, unchanged, else every maximal
// run of characters outside [A-Za-z0-9_-] turned into one `-`, with `-` then
// trimmed from both ends. `my.repo` becomes `my-repo`, `.dotfiles` becomes
// `dotfiles`, `a..b` becomes `a-b`.
//
// A TOKEN IS NEVER FOLDED, and that branch is the whole of why no label that
// is live today changes spelling. `foo-` is a token — ValidName refuses a
// LEADING '-' and allows a trailing one — so it stays `foo-` rather than
// being tidied to `foo`, because tidying it would strand a freeze armed on it
// and buy nothing (ADR 0102 D6d, "fold every name, tokens included",
// rejected).
//
// ONE DASH PER RUN AND NOT PER CHARACTER, which is the `+` in the pattern. A
// repo label is a name a seat types back by hand from AGENTS.md's rule, and
// `a..b` folding to `a--b` is a label nobody would guess from the directory,
// where `a-b` is the one that rule produces.
//
// ITS OUTPUT IS "" OR A TOKEN and never anything else: every character it
// emits is one ValidName allows, and the trim is what rules out the leading
// '-' ValidName refuses. That is why RepoLabel asks freezeAccepts of the fold
// rather than re-checking its shape, and why ValidFreezeLabel appears here
// only as the token-first branch.
//
// This does NOT reach a label filed by hand. ranger-base-wfd25's rule stands
// there — a hand-filed non-token label is no scope, and `Scope` drops it —
// because the fold is derived from a directory posse resolved, where a
// hand-filed label is a string somebody typed, which posse cannot fold back
// into a repository it never saw.
func foldRepoLabel(base string) string {
	if ValidFreezeLabel(base) {
		return base
	}
	return strings.Trim(repoLabelFoldRe.ReplaceAllString(base, "-"), "-")
}

// repoLabelFoldRe is the run of characters ValidName does not allow. It is
// the complement of validNameRe's character class and not a second reading of
// it: the two are kept together by TestRepoLabelFoldEmitsOnlyValidNameChars.
var repoLabelFoldRe = regexp.MustCompile(`[^A-Za-z0-9_-]+`)

// repoLabelSuffix is D6's exception, spelled once. AGENTS.md's filing rule
// tells a seat the same thing in the same words — the fold above included, as
// of D6d — so a change to either of them is a change to that page as well.
const repoLabelSuffix = "-repo"

// ─── D2 · a Route, and the five arms that build one ──────────────────────────

// Route is one label this shop routes or classifies on, with the reason a
// refusal prints. Its fields are UNEXPORTED, which is the point: an untyped
// string constant cannot become one, so nothing that takes a Route accepts
// `"question"`. A string read never has to go through a registry — that is
// why the rejected alternative (a registry with string-typed readers) fails,
// and wallwatch's bare `"security"` beside the constant meaning the same
// thing is the measurement that says so (ADR 0103 Context).
//
// There are five arms and no other constructor: static, config, roster,
// prefix and the freeze key. The first four are the refusal's union
// (freezeRoutes); the fifth is the one that is NOT refused, because it is
// the thing a freeze is armed on.
//
// The prefix arm is ADR 0103 D2's fifth, added under ranger-base-as7x8: D2
// as accepted had four, each answering for a label spelled in full, and
// `tier:<x>` is read back by a prefix. Its paragraph is at prefixArm.
type Route struct {
	label string
	why   string
}

// String is the label itself, so a Route renders as the token it is wherever
// one is printed, and so a filing site can put the label on a bead.
//
// FILING IS NOT ROUTING, which is why this exists at all: `-l qa` on a
// create writes a label, where `--label-any qa` on a listing reads one back,
// and only the second is a decision posse makes about a bead somebody else
// filed. D3's pin arm (d) draws that line in the same place — it reds on a
// bd argv that SELECTS by label, built outside this file, and leaves a
// create's `-l` alone.
func (r Route) String() string { return r.label }

// labelsOf is the filing side of String over a set: the labels to put on a
// bead this harness files. Named rather than open-coded so the filing sites
// read as filings — `Labels: labelsOf(CIRedLabel, CIRedLane)` — and so the
// one place that turns Routes back into strings is here.
func labelsOf(rs ...Route) []string {
	out := make([]string, 0, len(rs))
	for _, r := range rs {
		out = append(out, r.label)
	}
	return out
}

// labelsWith is labelsOf plus D6a's scope: the class labels a filer already
// spells, then the labels it carries over from its source bead (Scope) or
// stamps for the repo it reports on (RepoLabel). It is the one filing-side
// composition of the two halves, so every one of the sites named in ADR 0102
// D6a reads the same way and none of them open-codes the append.
//
// SCOPE LAST, so the ordinary filing's label list is unchanged byte for byte
// in front of it — fileVerifyBead's own rule for D4's frozen labels, and the
// reason the existing argv pins (`-l code`, `-l security`) still read as
// their own prefix.
//
// DEDUPED, and against what is already there rather than trusted not to
// collide. D2 keeps a scope label off every PID and out of the registry,
// which is not the same promise as keeping it out of the list a filer has
// just built: a repo label and a class label are both plain tokens, and
// nothing stops a repository from being called `code`. A bead carrying one
// label twice is a bd write nobody wants to debug.
//
// EMPTY STRINGS ARE DROPPED, because that is RepoLabel's answer when it has
// no label it can stand behind, and a `-l code,` argv would make bd invent
// an empty label out of a filer's abstention.
//
// It COPIES `base` rather than appending onto it, because a caller's slice
// with spare capacity would otherwise have its tail written through — which
// is a bug that only shows up when somebody hands this a slice they kept.
func labelsWith(base []string, scope ...string) []string {
	out := append([]string(nil), base...)
	for _, l := range scope {
		if l = strings.TrimSpace(l); l == "" || hasLabel(out, l) {
			continue
		}
		out = append(out, l)
	}
	return out
}

// labelAnySelector is the READING side, and the only place in this tree where
// a bd argv that SELECTS by label is built (D3 arm (d), the one arm of the
// pin whose subject is an argv rather than a type).
//
// It is two tokens and it still lives here rather than at the two `bd list`
// calls that spread it (Bd.OpenLabeledAny and Bd.AllLabeledAny, beads.go),
// because the whole of D3 is that the type is the boundary: a reader who
// wants to ask the STORE which beads carry a label is doing the same thing
// `BeadLabels.Has` does one bead at a time, and if that question can be
// typed as a raw argv then the registry is not the only door after all. The
// `--label-any` spelling appears nowhere else, so the pin's arm for it needs
// no call-graph walk at all — a string literal outside this file IS the
// finding.
//
// The two callers keep `list`, `--all`, `--json` and `--limit 0`, which are
// not label-selecting and whose reasons are written at their declarations
// (OpenLabeledAny's `--limit 0` paragraph is about a count this filter would
// undercount, and it would be a lie to move that sentence next to a flag
// this function does not emit).
//
// `bd list --label-any` is an OR over the set and an empty set is not "every
// bead" — both callers refuse `len(labels) == 0` before they get here, which
// is why nothing in this function has to.
func labelAnySelector(labels []Route) []string {
	return []string{"--label-any", strings.Join(labelsOf(labels...), ",")}
}

// staticRoutes is the first arm: every label compiled into this shop. A
// `var X = staticRoute(...)` registers itself at init, so the declaration IS
// the registration and there is no second place to forget.
var staticRoutes []Route

// staticRoute declares one. The label is the value the routing site uses and
// the why is written by hand (D4) — these are the `why` strings that used to
// sit in freezeRoutedLabels, moved to the declarations they describe, which
// is what keeps a rename from splitting them.
func staticRoute(label, why string) Route {
	r := Route{label: label, why: why}
	staticRoutes = append(staticRoutes, r)
	return r
}

// sortedStaticRoutes is the static arm in an order that does not depend on
// package initialization order.
//
// IT HAS TO BE SORTED BECAUSE TWO STATICS CAN SHARE A LABEL, and two do:
// MergeBlockedLabel and landedFileLabel are both `code`, each with its own
// true reason. The hand table ordered them by hand; a registry orders them
// by whatever order gc happens to initialize two files' package-level vars
// in, which is a compiler detail and not a decision anyone made. Sorting by
// (label, why) makes the refusal's wording a function of the data alone — so
// which of the two reasons `code` answers with is the same on every
// toolchain, and a reader can predict it from this file.
func sortedStaticRoutes() []Route {
	out := append([]Route(nil), staticRoutes...)
	sortRoutes(out)
	return out
}

// sortRoutes is that order, in place, and it is a FUNCTION rather than a
// closure inside sortedStaticRoutes for one measured reason
// (ranger-base-1epnh): the tie-break's only live case is the two `code`
// statics, and they are REGISTERED in the order the tie-break would put them
// in, so deleting the tie-break outright leaves the real registry looking
// exactly as it looks now and no reading of sortedStaticRoutes() can tell.
// MEASURED 2026-12-27, linux 7.2.15-1-omarchy: with the comparison inside the
// closure, `return out[i].why < out[j].why` → `return false` survived a
// grading of all five freeze tests, where flipping it to `>` reds. Taking a
// slice the caller owns is the whole of what the pin needed — it plants a
// shared-label pair the WRONG way round, which registration order cannot do.
func sortRoutes(rs []Route) {
	sort.Slice(rs, func(i, j int) bool {
		if rs[i].label != rs[j].label {
			return rs[i].label < rs[j].label
		}
		return rs[i].why < rs[j].why
	})
}

// configArm is the second arm: a config key some part of whose value names a
// label this shop routes on, read LIVE off config.yaml. `read` is what says
// which part — `launch_share_label:`'s value is one label, `verify_labels:`'s
// is a list of them, and `tier_by_label:`'s KEYS are the labels and its
// values are tiers — so the arm asks the function that already knows rather
// than modelling the three shapes here.
//
// Live is the property that keeps these from needing a code change per
// instance, and it cuts both ways on purpose: an instance that verifies
// `-l infra` closes has `infra` refused and `code` only because something
// else registers it, while a shop configuring neither key has neither
// refused. A compiled-in copy of the default would get the first instance
// wrong in both directions.
type configArm struct {
	key  string
	read func(*App) []string
	why  string
}

// routes is this arm's Routes for one instance — for the refusal's union and
// for the readers, which is the other half of why the arm exists. A site
// that wants to ask a bead "do you carry the configured verify label" needs
// a Route, and the arm is the only thing that can make one.
//
// An empty or blank value is no Route: `verify_labels: []` means verify-after
// is off, not that the empty string routes.
//
// The KEY is composed into the why here rather than retyped into it, which
// is the same rule the static arm follows from the other end (the label is
// the value the site uses, never a string copied beside it): the arm names
// its key once, and the refusal an operator reads says which config key took
// the label without that sentence being able to drift from the key that was
// actually read.
func (c configArm) routes(a *App) []Route {
	var out []Route
	for _, l := range c.read(a) {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, c.route(l))
		}
	}
	return out
}

// route is one of them, for a caller that has already read the value off
// config and kept it — LaunchShare, whose whole job is to resolve the two
// §5 keys ONCE per pass so every surface prints one reading of them
// (launchshare.go). It is the same constructor `routes` uses, so the label
// is registered by the same arm whichever way in a reader comes; what
// differs is only who did the YamlGet, and asking the arm to re-read it here
// would be a second reading of a value the caller is holding because it must
// not move mid-pass.
//
// It does NOT trim or reject the empty string, because its callers have
// their own answer for both: LaunchShare.In is false unless Armed, and an
// unset `launch_share_label:` is one of the dormant arms, named as such on
// the line the operator reads.
func (c configArm) route(label string) Route {
	return Route{label: label, why: "it is `" + c.key + ":` in this instance's config, and " + c.why}
}

// The three config arms. Each is a separate var so a reader can be had
// directly (verifyLabelsArm.routes(a)), and the slice is a literal so the
// ORDER is one declaration in one file rather than a property of gc's
// initialization order.
var (
	// launchShareLabelArm is the one ranger-base-r2l4r measured: a bead
	// carrying `launch_share_label:` is the launch share's class.
	launchShareLabelArm = configArm{
		key:  "launch_share_label",
		read: func(a *App) []string { return []string{YamlGet(a.ConfigPath, "launch_share_label")} },
		why:  "a bead carrying it is the launch share's class (launchshare.go)",
	}

	// verifyLabelsArm is the same shape and was never probed by that bead:
	// a close carrying one of these is a close verify-after files a verify
	// bead for, and the label also names that bead's lane (verifyLane).
	verifyLabelsArm = configArm{
		key:  "verify_labels",
		read: (*App).verifyLabels,
		why:  "a close carrying it is a close verify-after files a verify bead for, and it names that bead's lane (verifyafter.go)",
	}

	// tierByLabelArm is the member the hand table missed, and the proof the
	// inversion was needed: found one day after that table landed, by one
	// reading of it (ADR 0103 Context, ranger-base-2vqz7). BeadTier reads
	// the key back off a bead's labels to pick the tier the seat is hired
	// at, which is a routing decision by D2's own reason — and `adr` is on
	// no shipped PID but the architect's, so on an instance that renames
	// that PID the roster arm says nothing and `posse freeze adr` was
	// accepted.
	//
	// The membership comes from tierByLabel() itself and not from a reading
	// of its rule, so the fallback cannot drift: the configured keys when
	// the key exists (even empty), else DefaultTierByLabel's. Two
	// consequences a reader will look for —
	//
	//   - every KEY is a Route, including one whose value is not a valid
	//     tier. BeadTier ignores such a value (TierOverride applies
	//     ValidTier for the same reason), so the label decides nothing
	//     today; it is still refused, because D4's rule is that every label
	//     posse reads at all counts and the safe error is to refuse — and
	//     because a typo'd tier is a thing somebody fixes, which would arm a
	//     freeze on a label that then started routing.
	//   - a key that is ALSO a static route keeps the STATIC reason, which
	//     is the more specific of the two, because freezeRoutes reads the
	//     static arm first. Two of the eight default keys are:
	//     `architecture` is landedHealthLabel and `security` is
	//     verifySkipSecurityLabel.
	//
	// Sorted because a map's range order is random and this arm is part of
	// the table: nothing today reads it in order, and nothing should have to
	// find out that it could not.
	tierByLabelArm = configArm{
		key:  "tier_by_label",
		read: tierByLabelKeys,
		why:  "BeadTier reads it back off the bead's labels to pick the model tier the seat is hired at (dispatch.go)",
	}

	configArms = []configArm{launchShareLabelArm, verifyLabelsArm, tierByLabelArm}
)

func tierByLabelKeys(a *App) []string {
	byTier := a.tierByLabel()
	out := make([]string, 0, len(byTier))
	for l := range byTier {
		out = append(out, l)
	}
	sort.Strings(out)
	return out
}

// prefixArm is the FIFTH arm, and the one ADR 0103 D2 did not have
// (ranger-base-as7x8): a label posse reads back by a PREFIX rather than
// whole. `tier:<x>` is the only one today — ADR 0003 §2's second step, read
// by BeadLabels.TierOverride — and it was the hole. D2's other four arms
// each answer for a label spelled out in full, and freezeRoutes compares a
// label WHOLE against them, so `tier:fast` was a label posse reads back off
// a bead that no arm could hold: the refusal answered "nothing routes this",
// and Scope — the complement of the refusal — therefore COPIED it onto every
// bead D6a's filers file, after which the dispatcher hired that bead's seat
// at that tier. MEASURED 2026-12-28 over this box's store: 1 bead of 4,808
// carried a `tier:` label (`tier:fast`), so the class is live and rare.
//
// IT IS AN ARM AND NOT A SECOND RULE IN Scope, which is the choice the bead
// named and the one ADR 0103 exists to make: Scope is the complement of
// freezeRoutes and nothing else (its own paragraph says why it takes an
// *App), so a rule Scope could see and the refusal could not would be the
// second derivation the inversion was written to remove — the copy set and
// the refusal would then disagree, which is the shape of every bug this
// registry replaced.
//
// IT ANSWERS A QUERY RATHER THAN ENUMERATING, and that is what makes it the
// roster arm's twin rather than the static arm's. A prefix covers an
// infinite family of labels, so there is no slice of Routes for routedRoutes
// to hold; `covers` is asked about the label in hand, exactly as
// freezeRoutingPID is asked about it. The two arms that CAN enumerate
// (static, config) are the two routedRoutes holds, and that — not a
// preference about order — is why that function is not the whole union.
type prefixArm struct {
	prefix string
	why    string
}

// covers is the arm's whole reading: does this label begin with the prefix.
// A label that IS the bare prefix is covered too (`tier:` carries an empty
// tier, which is a filing typo and not an override), for TierOverride's own
// reason — D4 counts every label posse reads at all and the safe error is to
// refuse.
func (p prefixArm) covers(label string) bool { return strings.HasPrefix(label, p.prefix) }

// suffix is the part after the prefix — the value the reader then judges
// (ValidTier, for this arm's one member). It is here so that the prefix is
// written once: a reader that trimmed the prefix itself would be a second
// spelling of the thing the arm exists to register.
func (p prefixArm) suffix(label string) string { return strings.TrimPrefix(label, p.prefix) }

// route is the Route for one label this arm covers. The caller has the label
// — there is no enumeration to take it from — and the why is the arm's,
// written by hand as D4 says every why is.
func (p prefixArm) route(label string) Route { return Route{label: label, why: p.why} }

// tierLabelArm is `tier:<x>`. Its why is the sentence the freeze refusal
// prints, and it names the step rather than the config key, because unlike
// tierByLabelArm there is no key to name: this rule is compiled in and a
// bead's own labels are the whole of its input.
var tierLabelArm = prefixArm{
	prefix: "tier:",
	why:    "BeadTier reads `tier:<x>` back off the bead's own labels to pick the model tier the seat is hired at (ADR 0003 §2, dispatch.go)",
}

// prefixArms is the arm's table, a literal for the same reason configArms is
// one: the ORDER is a declaration in this file and not a property of gc's
// initialization order.
var prefixArms = []prefixArm{tierLabelArm}

// prefixRouteFor is the walk, for the one caller that has a label and wants
// to know whether a prefix arm routes it — freezeRoutes, and through its
// complement every filer that copies a scope label. ok is false when no arm
// covers it.
//
// It is rosterRouteFor's shape on purpose: both are arms that answer about
// the label in hand, and freezeRoutes asks them the same way.
func prefixRouteFor(label string) (Route, bool) {
	for _, p := range prefixArms {
		if p.covers(label) {
			return p.route(label), true
		}
	}
	return Route{}, false
}

// rosterRoute is the THIRD arm: one label out of one PID's `labels:`
// frontmatter. It is the arm with no registry slice, and it needs none — the
// roster IS the table, read live off disk by whoever walks it, the same way
// the config arms read config.yaml live. `posse freeze <label>` walks it
// through freezeRoutingPID (freeze.go) and dispatch's §4 matcher walks it
// per candidate PID (labelMatches), and neither can hold a stale copy of a
// file the operator edits between passes.
//
// It is a constructor and not a sentence, because the sentence is the whole
// of what the refusal prints and it was written twice before this existed:
// freezeRoutes composed it from freezeRoutingPID's two returns, and the §4
// matcher — which is the site that gives the label its meaning — composed
// nothing at all, because `hasLabel` took a bare string. One label with two
// spellings of its reason is the drift ADR 0103 is about, one layer up from
// the membership it already closed.
//
// `lanes` is the PID's whole label list, as rendered, because that is the
// key an operator has to edit and it is useless to name the lane without it
// (ADR 0102 D2's refusal has said so since it landed). A caller holding an
// *AgentFile has both; rosterRouteFor is for the ones that do not.
func rosterRoute(pid, lanes, label string) Route {
	return Route{label: label, why: fmt.Sprintf("the %s PID carries it (labels: %s)", pid, lanes)}
}

// rosterRouteFor is the walk, for a caller that has a label and wants to
// know whether the roster routes it — which is the freeze refusal's
// question, and not dispatch's. ok is false when no PID carries it.
//
// THE COORDINATOR IS INCLUDED, and freezeRoutingPID's comment is where that
// divergence from pidCarryingLabel is argued; this is that function with its
// answer typed as the arm it has always been.
func rosterRouteFor(a *App, label string) (Route, bool) {
	pid, lanes := freezeRoutingPID(a, label)
	if pid == "" {
		return Route{}, false
	}
	return rosterRoute(pid, lanes, label), true
}

// freezeKeyRoute is the fourth arm, and the one arm the refusal does not
// read: the label a freeze is ARMED on. Every other arm answers "this label
// routes, so it may not key a freeze"; this one answers "a freeze is keyed
// on this label, so ask a bead whether it carries it" (ADR 0102 D3).
//
// ONLY ReadFreezes AND ITS READ-BACK BUILD ONE. It is not registered
// anywhere, which is exactly what "not refused" means here — were it
// registered, arming the second freeze would be refused by the first.
func freezeKeyRoute(label string) Route {
	return Route{label: label, why: "it is the label a freeze in force is armed on (ADR 0102 D3)"}
}

// routedRoutes is the ENUMERABLE part of D2's union for one instance: the
// static arm then the config arms, in that order, and neither of the two
// arms that answer about a label instead of listing their own.
//
// The roster is the third arm and it is NOT here, for the reason
// freezeRoutes states: its answer names a PID, which is the more useful
// thing to say when both arms answer, so freezeRoutes asks it first and
// separately. The prefix arm (the fifth) is not here either, and for a
// harder reason — a prefix covers an infinite family of labels, so it has no
// list to contribute at all (prefixArm). A caller that wants the whole union
// wants this plus freezeRoutingPID plus prefixRouteFor, which is what
// freezeRoutes is.
//
// Static before config so a label that is both keeps the static reason, the
// more specific of the two (tierByLabelArm's comment names the two that are).
func routedRoutes(a *App) []Route {
	out := sortedStaticRoutes()
	for _, arm := range configArms {
		out = append(out, arm.routes(a)...)
	}
	return out
}
