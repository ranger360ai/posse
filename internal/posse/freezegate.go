package posse

// FREEZE, THE GATE — ADR 0102 D3 and the dispatch half of D5
// (bead ranger-base-6moz5, from ranger-base-3ye0z). The store and the two
// verbs are ranger-base-miei8's, in freeze.go; this is the half that makes a
// freeze a stop instead of a record.
//
// THE PREDICATE IS ONE HOP AND THAT IS A MEASUREMENT, not a simplification
// (D3). A bead is frozen if it carries a frozen label, or if its DIRECT
// `discovered-from` parent does. Lineage in this store is deep and mixed —
// median depth 3, p99 60, max 73 — and a transitive walk froze 3 open beads
// that were out of scope through 16-23 hops with only the labelled roots,
// and 24 with every in-scope bead labelled, almost all of them batched
// verify beads that mix repositories. The one-hop rule froze 0 out-of-scope
// open beads on the same snapshot (MEASURED 2026-12-26, 4,590 beads).
// `blocks` is never followed: a block is an ordering, not where the work
// came from.
//
// One hop is enough for the chain the ADR was written for because the middle
// link is posse's own: a seat files its finding `--deps
// discovered-from:<verify bead>`, and verify-after puts the freeze label on
// the verify bead it files (D4, ranger-base-wpiwa). So the finding is one hop
// from a labelled bead, never two.
//
// IT FAILS CLOSED, AND NEVER LATCHES. A bead whose lineage this pass could
// not resolve is HELD for this pass with a line that says so — D3's "if a
// parent cannot be read for one pass, the bead is held for that pass with a
// skip line", which is a SKIP in ADR 0029 §3's sense: self-healing, read
// fresh next pass, nothing written anywhere. Three readings are unresolved
// and all three hold:
//
//   - the lineage read for that store failed outright. Every bead from it is
//     held, reported as ONE line for the store rather than one per bead.
//   - the bead's OWN row was not in the read. Then posse cannot know whether
//     it has a parent at all, which is the same question.
//   - a named parent id was not in the read.
//
// Holding on an unreadable store is the deliberately expensive half, and it
// is bounded twice over: it costs nothing unless a freeze is in force at all,
// and a freeze in force is a human having said "dispatch nothing for X". When
// posse cannot tell whether a bead is in that scope, honouring the stop is
// the reading that cannot reproduce ADR 0102's Context — a seat-hour spent on
// frozen work — and the reading it costs is one pass.
//
// THE REPORT IS PER LABEL PER PASS (D5), never per bead. A freeze over 173
// beads would otherwise write 173 lines into every pass of a --watch log, and
// the lines would say the same thing. FreezeListLines (freeze.go) is the one
// renderer: it was written by the store slice taking the count as a function
// precisely so this slice could supply it, rather than the two of them
// growing separate wordings for one fact.

import (
	"fmt"
	"strings"
)

// freezeGraph is ONE store's lineage as one fire pass read it: `bd list --all
// --json` (Bd.Lineage), flattened to the two questions the predicate asks.
//
// A row that the read returned has an entry in labels — even an empty one —
// so "was this id in the read" is a labels lookup and never a guess from an
// empty parent list.
type freezeGraph struct {
	err     error
	labels  map[string]BeadLabels // id -> its labels, for every id the read held
	parents map[string][]string   // id -> its DIRECT discovered-from parents
}

// FreezeScope is a reading of the freezes in force, applied through the
// one-hop lineage of however many stores it is asked about.
//
// It is a PASS's object: built once, read for every bead, thrown away. The
// lineage read is lazy and once per store (dir), so a pass with no freeze in
// force makes no store read at all and a pass with one makes exactly the read
// D5 prices.
//
// Exported because two callers outside the dispatcher need the same answer
// and must not grow a second predicate for it: bare `posse freeze`, which
// D1 asks for the count of open beads each freeze holds, and anything else
// that has to say what a freeze is holding.
type FreezeScope struct {
	bd      Bd
	freezes []Freeze
	frozen  map[string]bool
	graphs  map[string]*freezeGraph
}

// NewFreezeScope reads the freezes in force and makes the predicate that
// applies them. A scope over no freeze answers "not frozen" for everything
// and reads nothing (FrozenBy returns before it would touch a store), which
// is D5's "with no freeze in force it costs nothing".
func NewFreezeScope(a *App, bd Bd) *FreezeScope {
	fs := ReadFreezes(a)
	s := &FreezeScope{bd: bd, freezes: fs, frozen: make(map[string]bool, len(fs)), graphs: map[string]*freezeGraph{}}
	for _, f := range fs {
		s.frozen[f.Label] = true
	}
	return s
}

// InForce reports whether any freeze is set. Every caller asks this before
// anything else, because the answer is "no" on every ordinary pass and the
// whole gate has to cost nothing then.
func (s *FreezeScope) InForce() bool { return s != nil && len(s.frozen) > 0 }

// Freezes is what is in force, sorted by label (ReadFreezes' own order).
func (s *FreezeScope) Freezes() []Freeze {
	if s == nil {
		return nil
	}
	return s.freezes
}

// InForceClause names the frozen labels for a sentence that has to say which
// stop it is applying — "frozen-upstream" or "a, b".
func (s *FreezeScope) InForceClause() string {
	if s == nil || len(s.freezes) == 0 {
		return ""
	}
	labels := make([]string, 0, len(s.freezes))
	for _, f := range s.freezes {
		labels = append(labels, f.Label)
	}
	return strings.Join(labels, ", ")
}

// Freeze is the freeze in force under one label, for a caller that has a
// label from FrozenBy and wants the by/at/why behind it.
func (s *FreezeScope) Freeze(label string) Freeze {
	for _, f := range s.freezes {
		if f.Label == label {
			return f
		}
	}
	return Freeze{Label: label}
}

// FrozenLabels is every frozen label a label set carries, in ReadFreezes'
// order — the SET behind frozenLabel's single answer.
//
// The freezes are walked rather than the bead's labels, so the order is
// ReadFreezes' and not whichever the store happened to list first. That
// matters more here than it does for the single answer: ADR 0102 D4 groups
// closes by this set, and a set rendered in store order would put two closes
// under the same two freezes into two groups depending on which bd listed
// first.
//
// Exported for D4 (verifyafter.go), which is the one caller that needs the
// set rather than "is it frozen, and under what". Nil for a scope over no
// freeze, and nil — never an empty non-nil slice — for a bead carrying none,
// so "is this group frozen" is a len() and nothing else.
func (s *FreezeScope) FrozenLabels(labels BeadLabels) []string {
	if s == nil {
		return nil
	}
	var out []string
	for _, f := range s.freezes {
		if labels.Has(f.route) {
			out = append(out, f.Label)
		}
	}
	return out
}

// frozenLabel is which frozen label a label set carries, or "" — the first of
// FrozenLabels, because a bead under two freezes is held by either and one of
// them has to be the one every rendering names.
//
// It is the set's first element rather than a second walk of the same freezes:
// two walks that answer "which freeze holds this" are two things to keep in
// one order. It allocates nothing on the path that matters — a scope over no
// freeze returns before FrozenBy ever asks, and a bead carrying no frozen
// label appends nothing.
func (s *FreezeScope) frozenLabel(labels BeadLabels) string {
	if ls := s.FrozenLabels(labels); len(ls) > 0 {
		return ls[0]
	}
	return ""
}

// graph is this store's lineage, read at most once per scope.
func (s *FreezeScope) graph(dir string) *freezeGraph {
	if g, ok := s.graphs[dir]; ok {
		return g
	}
	g := &freezeGraph{labels: map[string]BeadLabels{}, parents: map[string][]string{}}
	rows, err := s.bd.Lineage(dir)
	if err != nil {
		g.err = err
		s.graphs[dir] = g
		return g
	}
	for _, r := range rows {
		g.labels[r.ID] = r.Labels
		for _, e := range r.Edges {
			// ONE edge type, as a WHITELIST and not a `blocks` exclusion,
			// which is the difference the live store turned out to need.
			// ADR 0102's table names three types — discovered-from, blocks,
			// parent-child — and MEASURED 2026-12-26 on this box over 4,658
			// beads there are five: discovered-from 5,289, blocks 676,
			// related 3, blocked-by 1, caused-by 1, parent-child still 0. So
			// an exclusion written against that table would have followed
			// three edge types nobody had decided about. D3's question is
			// "where did the work come from", and exactly one edge answers
			// it; everything else is an ordering or a cross-reference.
			if e.Type != "discovered-from" || e.DependsOn == "" {
				continue
			}
			g.parents[r.ID] = append(g.parents[r.ID], e.DependsOn)
		}
	}
	s.graphs[dir] = g
	return g
}

// ReadFailed is the error that store's lineage read returned, or nil. It
// triggers the read, so a caller asking it has already decided a freeze is in
// force.
func (s *FreezeScope) ReadFailed(dir string) error { return s.graph(dir).err }

// FrozenBy is ADR 0102 D3's whole predicate.
//
//	label == ""  && held  — the bead is HELD because its lineage could not be
//	                        resolved, never because a freeze names it.
//	                        viaParent is the id that did not resolve, or ""
//	                        when the store's whole read failed.
//	label != ""  && held  — the bead is FROZEN under that label; viaParent is
//	                        "" when the bead carries it itself and the parent
//	                        id when it was inherited one hop.
//	!held                 — not frozen, lineage resolved.
//
// A DEFINITE FREEZE BEATS AN UNRESOLVED SIBLING. A bead with two parents, one
// carrying a frozen label and one the read did not hold, is frozen under that
// label and not held as unknown: the answer is already settled and the
// unresolved parent could only have settled it the same way.
//
// It never walks past one hop, and the shape of the loop is why — there is no
// recursion to delete and no depth to get wrong.
func (s *FreezeScope) FrozenBy(dir, id string, labels BeadLabels) (label, viaParent string, held bool) {
	if !s.InForce() {
		return "", "", false
	}
	// The bead's OWN labels first, and with no store read: a labelled bead is
	// frozen whatever the graph says, and on a pass whose every queued bead
	// carries the label this answers without a fork.
	if l := s.frozenLabel(labels); l != "" {
		return l, "", true
	}
	g := s.graph(dir)
	if g.err != nil {
		return "", "", true
	}
	if _, seen := g.labels[id]; !seen {
		// Its own row is not in a read that worked, so posse cannot know
		// whether it has a parent. Named as its own id rather than ""
		// because that is the id a reader has to go look up.
		return "", id, true
	}
	unresolved := ""
	for _, p := range g.parents[id] {
		ls, seen := g.labels[p]
		if !seen {
			if unresolved == "" {
				unresolved = p
			}
			continue
		}
		if l := s.frozenLabel(ls); l != "" {
			return l, p, true
		}
	}
	if unresolved != "" {
		return "", unresolved, true
	}
	return "", "", false
}

// FreezeHoldClause renders what FrozenBy answered, as one clause every
// surface that refuses or reports a frozen bead shares. One wording: a stop
// explained two ways is a stop somebody has to correlate (FreezeClause's own
// reason).
func (s *FreezeScope) FreezeHoldClause(dir, id, label, viaParent string) string {
	if label == "" {
		if viaParent == "" {
			return fmt.Sprintf("%s is frozen and %s's lineage could not be read (%v), so %s is held for this pass only — nothing is latched and the next pass reads it again (ADR 0102 D3)",
				s.InForceClause(), AbbrevHome(dir), s.graph(dir).err, id)
		}
		return fmt.Sprintf("%s is frozen and %s is not in this pass's lineage read, so %s is held for this pass only — nothing is latched and the next pass reads it again (ADR 0102 D3)",
			s.InForceClause(), viaParent, id)
	}
	f := s.Freeze(label)
	if viaParent == "" {
		return fmt.Sprintf("%s carries the frozen label %s%s — `posse thaw %s` lifts it", id, label, FreezeClause(f), label)
	}
	return fmt.Sprintf("%s was discovered-from %s, which carries the frozen label %s%s — one hop (ADR 0102 D3); `posse thaw %s` lifts it",
		id, viaParent, label, FreezeClause(f), label)
}

// FreezeOpenCounts is ADR 0102 D1's deferred clause: how many OPEN beads each
// freeze in force holds, across the stores dirs names.
//
// It lives here and not in freeze.go because it IS the D3 predicate — the
// store slice (ranger-base-miei8) left the count as a function argument on
// FreezeListLines rather than deriving a second version of this that would
// disagree with the gate the week after.
//
// ok is false for every label when any store could not be read, because a
// count over a store that did not answer is an undercount dressed as a
// number, and the caller can say "unreadable" where it would have put one.
// Two reads per store and both only when a freeze is in force: the open list
// to know what there is, the lineage read to know where it came from.
//
// IT COUNTS WHAT A LABEL HOLDS, not everything a pass would hold. A bead a
// pass holds because its lineage did not resolve is attributable to no label
// and is not counted here — the question D1 asks is "what is this freeze
// holding", and a bead held by a fault is held by the fault. The store-wide
// case of that fault is the `ok` above; a single unresolved parent inside a
// store that read fine is the residual, and it is one bead in a number the
// operator is reading to decide whether to thaw.
func FreezeOpenCounts(a *App, bd Bd, dirs []string) (map[string]int, bool) {
	s := NewFreezeScope(a, bd)
	if !s.InForce() {
		return nil, false
	}
	counts := map[string]int{}
	for _, f := range s.freezes {
		counts[f.Label] = 0
	}
	for _, dir := range dirs {
		open, err := bd.OpenIssues(dir)
		if err != nil {
			return counts, false
		}
		if err := s.ReadFailed(dir); err != nil {
			return counts, false
		}
		for _, is := range open {
			if label, _, held := s.FrozenBy(dir, is.ID, is.Labels); held && label != "" {
				counts[label]++
			}
		}
	}
	return counts, true
}

// ─── the dispatch half of D5 ────────────────────────────────────────────────

// freezeView is one fire pass's FreezeScope plus what that pass held under
// it. The scope answers; this counts and reports.
type freezeView struct {
	*FreezeScope
	d       *Dispatcher
	held    map[string]int   // label -> beads this pass held under it
	blind   map[string]int   // dir -> beads held because its lineage would not read
	blindAt []string         // those dirs, first-seen order
	blindBy map[string]error // dir -> that read's own error
}

// freezeView takes the pass's reading. ReadFreezes is one ReadDir of
// state/freeze and forks nothing, so this is as cheap to take on every pass
// as PAUSE's own stat is — and on a shop with no freeze it is the whole cost
// of the gate.
func (d *Dispatcher) freezeView() *freezeView {
	return &freezeView{
		FreezeScope: NewFreezeScope(d.App, d.Bd),
		d:           d,
		held:        map[string]int{},
		blind:       map[string]int{},
		blindBy:     map[string]error{},
	}
}

// hold records one bead this pass is not offering a seat, at the grain D5
// asks for: a frozen bead is COUNTED and prints nothing of its own, and only
// an unresolved lineage — which is a fault and not a decision — names the
// bead it held.
func (v *freezeView) hold(is RepoIssue, label, viaParent string) {
	if label != "" {
		v.held[label]++
		return
	}
	if viaParent == "" {
		if _, seen := v.blind[is.Dir]; !seen {
			v.blindAt = append(v.blindAt, is.Dir)
			v.blindBy[is.Dir] = v.ReadFailed(is.Dir)
		}
		v.blind[is.Dir]++
		return
	}
	v.d.skipf(skipFrozenUnread, "– %-14s %s\n", is.ID, v.FreezeHoldClause(is.Dir, is.ID, label, viaParent))
}

// report is the pass's summary (D5): one line per frozen label, with the
// count, and one line per store whose lineage would not read.
//
// It prints a freeze that held NOTHING too, count and all. A freeze in force
// is a thing an operator set and may well have forgotten, and `frozen: 0
// bead(s) under X` is the line that says the stop is still standing — which
// is the same reason PAUSE prints on a pass it does not stop anything on.
//
// Inside a refill the counts go into that refill's tally instead of onto the
// log (skipNf, refillreport.go), because a settle-triggered refill would
// otherwise repeat these lines at every settle for the whole life of a watch.
// A zero count contributes nothing to that tally and still prints on an
// ordinary pass, which is exactly skipNf's own split.
func (v *freezeView) report() {
	if !v.InForce() {
		return
	}
	for _, f := range v.Freezes() {
		n := v.held[f.Label]
		// One freeze at a time, so the count that goes onto a refill's tally
		// is the count printed in the line it came from, with no second
		// mapping from a rendered line back to its label.
		for _, line := range FreezeListLines([]Freeze{f}, func(string) (int, bool) { return n, true }) {
			v.d.skipNf(skipFrozen, n, "%s\n", line)
		}
	}
	for _, dir := range v.blindAt {
		v.d.skipNf(skipFrozenBlind, v.blind[dir], "◷ %s frozen, and %s's lineage could not be read (%v) — %d bead(s) held for this pass only; the next pass reads it again (ADR 0102 D3)\n",
			v.InForceClause(), AbbrevHome(dir), v.blindBy[dir], v.blind[dir])
	}
}
