package posse

// posse scorecard — per-persona outcome metrics from bd data, read-only
// (rangerhq-h2c). The PIDs name the metrics (ADR 0001 catalog); this
// makes the ones bd can see observable, and says plainly which it cannot.
//
// Sources: `bd list --all --json` per configured repo (assignee, status,
// created_by, closed_at, close_reason) and, for reopens, the git history
// of .beads/issues.jsonl — bd's own snapshot has no status history, but
// the repo tracks every sync commit, so a closed→open transition between
// two commits is a reopen.

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"sort"
	"strings"
	"time"
)

type Score struct {
	Persona  string
	Closed   int // beads assigned to the persona, status closed
	Reopened int // of those, later reopened (git history of issues.jsonl)
	// ReposScored is how many beads repos this score sums, and
	// ReposWithHistory how many of those had a readable git history for the
	// census. Reopened is exact only when the two agree: at zero it is an
	// absence of evidence rather than a zero, and in between it is a floor —
	// the repos with no history could hold any number of reopens. Every
	// rendering has to say which of the three it is holding, rather than
	// print a partial count as if it were the whole (ranger-base-0tc for the
	// none case, ranger-base-od6g for the floor).
	ReposScored      int
	ReposWithHistory int
	Open             int           // assigned, status open
	Held             int           // assigned, status in_progress
	Blocked          int           // assigned, status blocked
	AgeAtClose       time.Duration // median closed_at − created_at over Closed (0 if none)
	Filed            int           // created_by the persona
	Rejected         int           // filed and closed with a reason reading invalid/duplicate/wontfix
}

// ReopensKnown reports whether Reopened counts every repo this score sums.
func (s Score) ReopensKnown() bool {
	return s.ReposWithHistory > 0 && s.ReposWithHistory == s.ReposScored
}

// ReopensPartial reports whether Reopened is a floor: read from some of the
// scored repos and unreadable in the rest.
func (s Score) ReopensPartial() bool {
	return s.ReposWithHistory > 0 && s.ReposWithHistory < s.ReposScored
}

// NotYetComputable prefixes every metric line the scorecard cannot answer
// yet. The catalog is derived from the PIDs (ADR 0001 amendment), so a
// declared id is never "unknown" — it is either computed here or waiting
// for an answerer, and the line says which.
const NotYetComputable = "declared, not yet computable: "

// metricNeeds says what bd would have to show for one of the ADR's own
// catalog ids to become computable. Deliberately short: the crew's ids are
// the *instance's* vocabulary, not the product's, so anything this map
// does not name gets the honest general answer rather than a hardcoded
// guess about someone else's persona.
var metricNeeds = map[string]string{
	"blocked-honestly":              "a dispatch-side outcome bd does not record — blocked with a stated need vs silently idle",
	"designs-implemented-unchanged": "a comment scan of the implementation beads for design-divergence markers",
	"spec-clarity":                  `a comment scan of the specced beads for "clarify" markers`,
}

// MetricNeeds is what bd would need for an id the scorecard cannot answer.
func MetricNeeds(id string) string {
	if n := metricNeeds[id]; n != "" {
		return n
	}
	return "an answerer over what bd shows — status, assignee, created_by, close reason, comments, timestamps"
}

// Metric renders one metric id for this persona: the number when the
// scorecard can compute it, otherwise what bd would need.
func (s Score) Metric(id string) string {
	switch id {
	case "closed-no-reopen":
		// An unknown must not wear a checkmark: with no history to read
		// transitions from, the score is a ceiling, not a number.
		if !s.ReopensKnown() {
			// A partial read is a floor, and the score it licenses is still a
			// ceiling: the repos with no history could hold any number more.
			if s.ReopensPartial() {
				return fmt.Sprintf("%d closed, ≥%d reopened (git history for %d of %d beads repos) → ≤%d",
					s.Closed, s.Reopened, s.ReposWithHistory, s.ReposScored, s.Closed-s.Reopened)
			}
			return fmt.Sprintf("%d closed, reopens unknown (no git history for %s) → ≤%d", s.Closed, beadsJSONL, s.Closed)
		}
		return fmt.Sprintf("%d closed, %d reopened → %d", s.Closed, s.Reopened, s.Closed-s.Reopened)
	// The PIDs' spelling is canonical (ADR 0001 amendment); the ADR's
	// original `findings-survive-triage` stays a computed alias so an
	// older PID keeps its number.
	case "findings-surviving-triage", "findings-survive-triage":
		if s.Filed == 0 {
			return "nothing filed yet"
		}
		return fmt.Sprintf("%d filed, %d rejected → %d", s.Filed, s.Rejected, s.Filed-s.Rejected)
	case "cost-per-closed-bead":
		return "see posse cost — API-equiv $ per bead by tier from the transcripts of every runtime with a cost adapter (ADR 0003 §4, ADR 0012 D4), joined to closes by bead id"
	}
	return NotYetComputable + MetricNeeds(id)
}

// MetricComputed reports whether the scorecard answers an id from data.
// It asks Metric rather than keeping a second list, so the two can never
// disagree about what is computable.
func MetricComputed(id string) bool {
	return !strings.HasPrefix(Score{}.Metric(id), NotYetComputable)
}

// MetricCatalogReport writes the derived catalog: every id the PIDs (or
// config) declare, whether the scorecard computes it, and who declares it.
// `posse scorecard --catalog`. Reads no bd data — it is a vocabulary check.
func (a *App) MetricCatalogReport(w io.Writer) error {
	cat := a.MetricCatalog()
	if len(cat) == 0 {
		return Die("no metrics: declared by any PID in %s, and no metric_ids: in config", a.AgentsDir)
	}
	fmt.Fprintf(w, "metric catalog — the union of every PID's metrics: and config metric_ids: (ADR 0001 amendment)\n\n")
	fmt.Fprintf(w, "  %-34s %-9s %s\n", "id", "state", "declared by")
	for _, id := range MetricCatalogIDs(cat) {
		state := "declared"
		if MetricComputed(id) {
			state = "computed"
		}
		fmt.Fprintf(w, "  %-34s %-9s %s\n", id, state, MetricDeclaredBy(cat, id))
	}
	fmt.Fprintf(w, "\ncomputed = posse scorecard answers it from bd data; declared = a PID names it\nand the answerer is not written yet (posse scorecard says what bd would need)\n")
	return nil
}

var rejectWords = []string{"invalid", "duplicate", "dup", "wontfix", "won't fix", "not a bug"}

// rejectRe matches rejectWords as WORDS. It was strings.Contains until
// ranger-base-5fyg, and a substring test over a free-text field reads this
// shop's own engineering vocabulary as a rejection: "dup" is inside dedupes,
// deduplicated, duplicated; "invalid" is inside invalidate, invalidation,
// invalidates. Measured through this function over the live store's 520
// closed -l code / -l devops beads carrying a reason: 5 match the words,
// and the one that is not a rejection at all is ranger-base-muoo — a P1
// fix whose close reason opens "verify-after dedupes on the description
// marker" and says "15 duplicates closed" further in.
//
// The trailing s? keeps the plurals the substring test caught: real
// rejections read "closed as duplicates of x". It deliberately does NOT
// reach the -d/-tion forms, which is the whole point.
var rejectRe = regexp.MustCompile(`\b(?:` + strings.Join(rejectWordsQuoted(), "|") + `)s?\b`)

func rejectWordsQuoted() []string {
	q := make([]string, len(rejectWords))
	for i, w := range rejectWords {
		q[i] = regexp.QuoteMeta(w)
	}
	return q
}

// isRejectedClose reports whether a close_reason says the bead was rejected
// rather than done — the scorecard's `Rejected` column, and one half of
// verify-after's reason to file no QA session for it (verifyafter.go). One
// vocabulary, read from the field bd writes when a closer passes
// `bd close -r <reason>`; a close with no reason at all is not rejected, it
// is unexplained.
//
// Word-matching is a narrowing, not a fix, and this function is not one
// either: "the retry no longer files a duplicate bead" describes a shipped
// fix in whole words. Free text cannot carry a machine verdict on its own,
// so the caller that pays for a wrong answer — verify-after, where a false
// rejection SUPPRESSES a control rather than miscounting a cell — reads a
// structured signal alongside it (verifyafter.go: no commit names the id).
func isRejectedClose(reason string) bool {
	return rejectRe.MatchString(strings.ToLower(reason))
}

// ScoreIssues computes one persona's score over a repo's issues; reopens
// maps issue id → reopen count for that repo.
func ScoreIssues(persona string, issues []BdIssue, reopens map[string]int) Score {
	s := Score{Persona: persona, ReposScored: 1}
	if reopens != nil {
		s.ReposWithHistory = 1
	}
	var ages []time.Duration
	for _, is := range issues {
		if is.CreatedBy == persona {
			s.Filed++
			if is.Status == "closed" && isRejectedClose(is.CloseReason) {
				s.Rejected++
			}
		}
		if is.Assignee != persona {
			continue
		}
		switch is.Status {
		case "closed":
			s.Closed++
			if reopens[is.ID] > 0 {
				s.Reopened++
			}
			if is.ClosedAt != nil && !is.Created.IsZero() {
				ages = append(ages, is.ClosedAt.Sub(is.Created))
			}
		case "open":
			s.Open++
		case "in_progress":
			s.Held++
		case "blocked":
			s.Blocked++
		}
	}
	if len(ages) > 0 {
		sort.Slice(ages, func(i, j int) bool { return ages[i] < ages[j] })
		s.AgeAtClose = ages[len(ages)/2]
	}
	return s
}

// addScore sums two repos' scores. The median age is not summable; keep
// the one from the larger closed sample (a's count is pre-addition).
func addScore(a, b Score) Score {
	if b.Closed > a.Closed || a.AgeAtClose == 0 {
		a.AgeAtClose = b.AgeAtClose
	}
	a.Closed += b.Closed
	a.Reopened += b.Reopened
	a.ReposScored += b.ReposScored
	a.ReposWithHistory += b.ReposWithHistory
	a.Open += b.Open
	a.Held += b.Held
	a.Blocked += b.Blocked
	a.Filed += b.Filed
	a.Rejected += b.Rejected
	return a
}

// ReopensFromGit counts closed→not-closed transitions per issue id across
// the git history of the census JSONL bd actually reads for dir — the
// redirect target's when .beads/redirect names one, dir's own otherwise.
// Returns nil when there is no git, no history, or a history this process
// could not finish reading — callers treat all three as "unknown", not
// zero, and ScoreIssues keys ReposWithHistory on exactly this nil.
//
// The redirect hop is beadsHome's (beadloss.go), and for the same reason:
// under ADR 0012 D3-C the one `beads:` entry tracks no jsonl at all, so
// walking its own history finds fewer than two commits forever and the
// scorecard prints "reopened: ?" for the life of the instance. That is
// unknown rather than a lie, but closed-no-reopen is a crew metric and it
// stops being measurable at cut-over.
//
// git runs from inside the resolved .beads directory, so no repo root has
// to be derived from the redirect target — `git -C` finds whichever
// checkout the directory belongs to, and a `log` pathspec is cwd-relative
// already.
//
// IT READS EACH REVISION'S DELTA AND NOT ITS CONTENT (ranger-base-pk9pd).
// The loop this replaced ran `git show <sha>:./issues.jsonl` per revision
// through `.Output()` and then strings.Split over the result: 2,286
// revisions of a 41.2 MB census, so 94.2 GB read and re-parsed per `posse
// scorecard`, with the whole blob and a whole string copy of it live at
// every step. The diffs answer the same question, which is what
// removedBeads now does for the same reason and through the same reader
// (gitBeadLines, beadloss.go); this is ranger-base-3ywg2's defect off the
// dispatch path.
//
// What the walk holds is the running status map, which IS the algorithm's
// state and is bounded by the number of BEADS, plus one commit's changed
// lines beside it, which is at worst that same number again. Neither grows
// with the 2,286 revisions, and that is the whole of the fix.
//
// MEASURED 2026-12-28 on the crew box, both walks over this instance's own
// census, which is the history that produced the bead:
//
//	                  wall     heap from OS   peak RSS   allocated   reopens
//	per-revision     570.1s        290.8 MB   262.1 MB    219.2 GB         7
//	streamed          80.6s         11.4 MB    24.9 MB     1.76 MB         7
//
// 7.1x the wall, 25.5x the heap and 124,000x the churn, for the SAME seven
// reopens over the same seven ids — which is also the equivalence argument
// below, checked against a real 2,286-revision history with real merges in
// it rather than against a fixture.
//
// Note which way round this census's bulk sits, because it is the opposite
// of what the bead-loss walk's fixture assumes: 41.2 MB over 4,835 LINES is
// ~8.5 KB a line, so the store is long records and not many of them. That
// is why the running map is cheap here and why the thing worth not holding
// is the line.
//
// Equivalence with the content walk, for the record: only a line that
// CHANGED can carry a transition — an id whose line is untouched has the
// same status in both revisions — and a changed line is exactly a `-`/`+`
// pair in the diff, so comparing a commit's `+` lines against the running
// map counts what comparing two whole revisions counted. A `-` with no `+`
// for that id is the line LEAVING the file, which the content walk saw as
// the id dropping out of its map; without that arm a bead deleted while
// closed and re-filed open later would score a reopen the content walk
// never scored.
//
// Two shapes the census does not have are not equivalent, and both are
// bd-export bugs rather than reopen counts. An id on two lines of one
// revision: the content walk took the file's last such line, this takes the
// commit's last such `+` line, which differs only if the other copy went
// unchanged in that commit. And a commit that deletes the census outright:
// the content walk's `git show` failed and it silently kept the previous
// revision's map, where this empties it, which is what the file says.
//
// THE WALK IS A LINE, AND THAT IS WHAT THE ARGV'S TWO FLAGS BUY (ADR 0105).
// `--diff-merges=first-parent` is what keeps a merge's net change in the walk
// at all (rangerhq-boco); `--first-parent` is what keeps the walk to the
// ref's own chain. Ordering is then `--reverse` over git's own output, as it
// always was, and every listed revision's diff is taken against the revision
// listed before it — or against a commit TREESAME to it on this path, which
// changes nothing here — so the delta chain reconstructs every listed
// revision exactly and the running map equals the census at every step. One
// running id→status map is a model of ONE chain of trees: fed two branches
// interleaved by commit date, as this argv did before ADR 0105, it stops
// being any tree the repo ever had, because each side commit's diff lands on
// top of the other branch's state and the merge's first-parent diff does not
// undo it. MEASURED: that scored a reopen on a branch a `merge -s ours`
// discarded, and a reopen of a bead whose only close was on such a branch —
// no reopen anywhere in the kept history. The meaning that follows:
// closed-no-reopen counts reopens in the history the repository KEPT, read
// along its main line, so a reopen on a merged-in branch counts once at the
// merge and a reopen on a discarded one does not count. The pin is
// TestQAReopenCensusReadsTheFirstParentChain
// (scorecardfirstparent_qa_test.go); ADR 0105's Consequences has the one
// accepted residual, a transition that nets out inside a merged-in segment.
//
// It costs no live count. MEASURED 2026-12-28 on the crew box, this walk over
// this instance's own store of record: 2,293 revisions on the first-parent
// chain against 2,308 on the wider set, and the SAME 7 reopens over the same
// 7 ids either way. The store has one merge touching the census — a join of a
// second host's pre-cutover history, first parent the host's own chain — and
// no other store on the box has any, so that agreement is the shape of
// today's history and not a property of the change. ADR 0105 has the same
// reading one commit earlier, taken with a replica rather than this code.
//
// The beadloss walks (removedBeads, readdsID, sameRemoval) keep the wider
// revision set on purpose, and ADR 0105 D2 is why: they hold no running
// state, so each `-` line is a real removal against that commit's own first
// parent whatever order git lists it in, and their extra reach is in the
// direction a loss alarm wants.
func ReopensFromGit(dir string) map[string]int {
	out := map[string]int{}
	prev := map[string]string{}
	// One commit's changed lines, resolved at its end: plus is id→status
	// for the lines the commit WROTE, last one winning as the content
	// walk's last line did; minus is the ids whose lines it dropped.
	// Cleared rather than reallocated, which keeps the capacity for the
	// commit that is the whole projection — the one that creates the file,
	// and any sync that restamps every line. MEASURED, an ordinary sync
	// commit here changes a handful of lines and not the projection, which
	// is why the streamed walk's whole churn over 2,286 revisions is 1.76 MB.
	plus := map[string]string{}
	minus := map[string]bool{}
	commits := 0
	flush := func() {
		for id, st := range plus {
			if prev[id] == "closed" && st != "closed" {
				out[id]++
			}
			prev[id] = st
		}
		for id := range minus {
			if _, rewritten := plus[id]; !rewritten {
				delete(prev, id)
			}
		}
		clear(plus)
		clear(minus)
	}
	run, scan := gitBeadLines(beadsHome(dir), func(line []byte) bool {
		if len(line) > 0 && line[0] == 0 {
			flush() // the commit that just ended, before this one begins
			commits++
			return true
		}
		// One JSON object per line, so a census line is exactly "-{…}" or
		// "+{…}". Requiring the brace is also what keeps the diff's own
		// `---`/`+++` headers out of the count.
		if len(line) < 2 || line[1] != '{' {
			return true
		}
		add := line[0] == '+'
		if !add && line[0] != '-' {
			return true
		}
		var rec struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		}
		// json.Unmarshal COPIES into rec's strings, which is what makes
		// keeping them legal: line is the scanner's buffer and the next
		// line overwrites it.
		if json.Unmarshal(line[1:], &rec) != nil || rec.ID == "" {
			return true
		}
		if add {
			plus[rec.ID] = rec.Status
		} else {
			minus[rec.ID] = true
		}
		return true
	}, "log", "--format=%x00%H", "--reverse", "-p", "--first-parent",
		"--diff-merges=first-parent", "--no-renames", "--", beadsJSONL)
	if run != nil {
		return nil // not a checkout, or git has never seen this jsonl
	}
	// A line over the scanner's cap ends the walk mid-history, so what is in
	// `out` is a fragment of the census rather than the census. There is no
	// error channel on this function and a partial count would render as a
	// whole one, so it goes back as the "?" it really is.
	if scan != nil {
		return nil
	}
	flush() // the last commit, which no header follows
	if commits < 2 {
		// Fewer than two revisions is nothing to compare, and a caller must
		// not read that as "no reopens" — the guard the per-revision sha
		// list carried as `len(shas) < 2`.
		return nil
	}
	return out
}

// Scorecard aggregates scores across the configured repos for every
// persona (or one), and prints them with the metric lines each PID names.
func (a *App) Scorecard(bd Bd, w io.Writer, personaFilter string, now time.Time) error {
	personas := a.ListAgents()
	if personaFilter != "" {
		personas = []string{personaFilter}
	}
	if len(personas) == 0 {
		return Die("no personas in %s", a.AgentsDir)
	}
	totals := map[string]Score{}
	repos := 0
	var failed []error
	var allIssues []BdIssue
	for _, dir := range a.BeadsDirs() {
		issues, err := bd.ListAll(dir)
		if err != nil {
			// A repo the scan could not read has an UNKNOWN history, not an
			// empty one — the rule ReadyAll already keeps for a queue
			// (rangerhq-llse, ranger-base-vlrp). Dropping it here is the
			// quieter hazard: the table still renders, every column is a
			// plausible number, and each persona's closed/open/filed count
			// is short by whatever that repo held, with nothing on the page
			// saying so. UnresolvedDirs is the helper for a caller that
			// never reaches bd; this one does, so the failure it must name
			// is bd's own — a locked database or a repo with no bd init as
			// much as a path that is not there.
			failed = append(failed, ScanError{Dir: dir, Err: err})
			continue
		}
		repos++
		allIssues = append(allIssues, issues...)
		reopens := ReopensFromGit(dir)
		for _, p := range personas {
			totals[p] = addScore(totals[p], ScoreIssues(p, issues, reopens))
		}
	}
	if repos == 0 {
		// A present-but-empty `beads:` names no repos to fail, so there is
		// nothing to list; anything else must say which repo and why, which
		// is the whole of what an operator can act on here.
		if len(failed) == 0 {
			return Die("no beads repos readable (config beads: list)")
		}
		named := make([]string, 0, len(failed))
		for _, err := range failed {
			named = append(named, err.Error())
		}
		return Die("no beads repos readable (config beads: list): %s", strings.Join(named, "; "))
	}
	// Above the table, and on w rather than stderr. These numbers ARE the
	// output of this command: a caveat the operator reads after the count
	// has already been read, and one that goes to stderr is gone the moment
	// the card is piped into a file or pasted into a report — which is what
	// a scorecard is for.
	for _, err := range failed {
		fmt.Fprintf(w, "scorecard scan failed: %v\n", err)
	}
	if len(failed) > 0 {
		fmt.Fprintf(w, "scored %d of %d configured beads repo(s) — every number below counts only those; the rest is unknown, not zero\n\n",
			repos, repos+len(failed))
	}
	// The column, the metric line and the trailer all read one fact, carried
	// on the scores themselves (ScoreIssues: reopens != nil, counted per
	// repo), so they cannot disagree. Every persona is scored over the same
	// repos, so any total answers the repo counts for the card.
	coverage := totals[personas[0]]
	fmt.Fprintf(w, "%-16s %6s %8s %5s %5s %7s %10s %6s %8s\n", "persona", "closed", "reopened", "open", "held", "blocked", "age@close", "filed", "rejected")
	for _, p := range personas {
		s := totals[p]
		s.Persona = p
		re := fmt.Sprint(s.Reopened)
		switch {
		case s.ReopensPartial():
			// A floor wears its sign: some scored repo's history was
			// unreadable, so this count is at least, never exactly.
			re = "≥" + re
		case !s.ReopensKnown():
			re = "?"
		}
		fmt.Fprintf(w, "%-16s %6d %8s %5d %5d %7d %10s %6d %8d\n", p, s.Closed, re, s.Open, s.Held, s.Blocked, fmtAge(s.AgeAtClose), s.Filed, s.Rejected)
	}
	fmt.Fprintln(w)
	for _, p := range personas {
		ag, err := a.LoadAgent(p)
		if err != nil || len(ag.Metrics) == 0 {
			continue
		}
		fmt.Fprintf(w, "%s\n", p)
		for _, id := range ag.Metrics {
			fmt.Fprintf(w, "  %-32s %s\n", id, totals[p].Metric(id))
		}
	}
	switch {
	case coverage.ReopensPartial():
		fmt.Fprintf(w, "\nreopened: ≥ — git history of %s read for %d of the %d scored beads repo(s); the rest holds an unknown number of reopens, not zero\n",
			beadsJSONL, coverage.ReposWithHistory, coverage.ReposScored)
	case !coverage.ReopensKnown():
		fmt.Fprintln(w, "\nreopened: ? — no git history of .beads/issues.jsonl to read transitions from")
	}
	writeHarnessRatios(w, allIssues, personas, now)
	// The shop pulse (ranger-base-dwlb1), off the issues this command has
	// already scanned — no second bd call, and by construction the same
	// repos and the same caveat as every number above it.
	p := FoldBeadPulse(allIssues, now)
	p.Repos, p.Unread = repos, len(failed)
	WriteBeadPulse(w, p)
	return nil
}

// ─── harness-upkeep ratio (rangerhq-ndi) ─────────────────────────────────────
//
// DIRECTION.md's caution: Gas Town died of harness self-refinement, and
// Yegge budgets ~20-25% of all work going to harness upkeep. This makes the
// number visible so the budget is a fact, not a feeling: per window, the
// share of closed beads whose OWN id names the harness repo versus every
// other repo the instance's beads: config aggregates.
//
// A bead's repo is read from its id, not from which configured `beads:` dir
// happened to list it: a redirect can serve several repos' issues out of one
// physical store (queuejsonl.go, ADR 0015 §4 — this instance's own
// beads: list holds a single entry whose redirect chain lands on the shared
// queue db, and that db carries both the harness prefix and ranger-base-
// ids), so the dir is not a reliable repo boundary and the id prefix is the
// only fact bd hands back that is. bd assigns ids "<repo>-<slug>" with the
// slug itself never containing a hyphen (observed across every id in this
// instance's live store), so `<prefix>-` is an exact match, not a heuristic.
//
// The harness's own bd project is named at the top of this section
// (rangerhq-ndi) — the literal name survives this repo's later rename to
// posse, so the prefix on issues filed against posse's own code and process
// is still that same prefix, unchanged. Everything else (this instance:
// ranger-base-) is product/ops work, which is what the budget is measured
// against: in a single-repo instance whose one bd project IS the harness,
// the ratio is trivially 100% — the metric only means something once an
// instance's beads: aggregation actually spans a harness project and
// something else.
const HarnessRepoPrefix = "ranger" + "hq"

// IsHarnessBead reports whether id belongs to the harness repo.
func IsHarnessBead(id string) bool {
	return strings.HasPrefix(id, HarnessRepoPrefix+"-")
}

// HarnessWindows are the report windows for the ratio: 7d and 30d, in that
// order, so a slower creep (30d) never hides behind a quiet week (7d) or
// vice versa — both windows print, always.
var HarnessWindows = []time.Duration{7 * 24 * time.Hour, 30 * 24 * time.Hour}

func fmtHarnessWindow(d time.Duration) string {
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// HarnessCounts is closed beads and how many of those are harness, for one
// persona (or the instance total) over one window.
type HarnessCounts struct {
	Harness int
	Closed  int
}

// String renders the ratio next to the counts — no threshold, no verdict,
// just the two numbers and the percent (rangerhq-ndi: "no thresholds or
// alerts, just the ratio next to the counts").
func (c HarnessCounts) String() string {
	if c.Closed == 0 {
		return "no closes"
	}
	return fmt.Sprintf("%d/%d (%.0f%%)", c.Harness, c.Closed, 100*float64(c.Harness)/float64(c.Closed))
}

// HarnessRatios buckets every closed issue into each window it falls in
// (now − ClosedAt ≤ window), split harness vs everything else, by persona
// (assignee) and total ("" key). now is a parameter rather than time.Now()
// so a hermetic test can hold the clock still against fixed closed_at
// stamps; a bead closed after now (clock skew) counts in no window rather
// than in every one.
func HarnessRatios(issues []BdIssue, now time.Time) map[time.Duration]map[string]HarnessCounts {
	out := make(map[time.Duration]map[string]HarnessCounts, len(HarnessWindows))
	for _, w := range HarnessWindows {
		out[w] = map[string]HarnessCounts{}
	}
	for _, is := range issues {
		if is.Status != "closed" || is.ClosedAt == nil {
			continue
		}
		age := now.Sub(*is.ClosedAt)
		if age < 0 {
			continue
		}
		harness := IsHarnessBead(is.ID)
		for _, w := range HarnessWindows {
			if age > w {
				continue
			}
			bucket := out[w]
			add := func(key string) {
				c := bucket[key]
				c.Closed++
				if harness {
					c.Harness++
				}
				bucket[key] = c
			}
			add("")
			if is.Assignee != "" {
				add(is.Assignee)
			}
		}
	}
	return out
}

// writeHarnessRatios prints the ratio table: one column per window, one row
// per persona plus the instance total, read from every issue Scorecard
// already scanned — the same repos, the same failed-repo caveat above.
func writeHarnessRatios(w io.Writer, issues []BdIssue, personas []string, now time.Time) {
	ratios := HarnessRatios(issues, now)
	fmt.Fprintf(w, "\nharness-upkeep ratio (%s-* beads vs everything else the beads: config aggregates; DIRECTION.md budgets ~20-25%%, no threshold enforced here)\n", HarnessRepoPrefix)
	fmt.Fprintf(w, "%-16s", "persona")
	for _, win := range HarnessWindows {
		fmt.Fprintf(w, " %18s", fmtHarnessWindow(win))
	}
	fmt.Fprintln(w)
	fmt.Fprintf(w, "%-16s", "total")
	for _, win := range HarnessWindows {
		fmt.Fprintf(w, " %18s", ratios[win][""].String())
	}
	fmt.Fprintln(w)
	for _, p := range personas {
		fmt.Fprintf(w, "%-16s", p)
		for _, win := range HarnessWindows {
			fmt.Fprintf(w, " %18s", ratios[win][p].String())
		}
		fmt.Fprintln(w)
	}
}

func fmtAge(d time.Duration) string {
	switch {
	case d == 0:
		return "-"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%.1fh", d.Hours())
	}
	return fmt.Sprintf("%.1fd", d.Hours()/24)
}
