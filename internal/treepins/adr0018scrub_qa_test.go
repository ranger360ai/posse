package treepins

// QA pins for ranger-base-jwcxu (ADR 0018 site 3, the escape a verify pass
// caught on ranger-base-99ps) and the bead folded into it, ranger-base-ch6re.
//
// WHAT ESCAPED. ranger-base-99ps scrubbed six sites of instance-ops content
// out of the public tree. Site 3 is ADR 0018 §1's rendered brake line — the
// example of what a degraded pass prints — and it rendered this instance's
// own measured pass and day spend on the left of each slash. The operator's
// bless on ranger-base-axft covered the CEILINGS (the right of each slash),
// and the close applied that ceilings-scoped ruling to the whole line, so
// the spend halves stayed. Nothing in the suite could see it: the same line
// in NOTES.md has always rendered placeholders, and the two copies of one
// render had no reader that compared them.
//
// So this file is that reader. It does not re-litigate the bless and does
// not scan the tree for cost content in general — the ops-pattern list and
// the D2 commit gate already do that, and the gate is what forced the shape
// this scrub landed in (MEASURED 2026-09-02: staging the line with only the
// spend halves replaced, the blessed ceilings kept on the right of each
// slash, is REFUSED by check 2 — the scan reads ADDED lines and cannot tell
// a line being scrubbed from a line being written, so an edit that removes
// exposure is refused for the figures it did not touch. The way through
// that does not need the operator's override is NOTES.md's own shape, both
// halves; ranger-base-jwcxu's EXPECTED asked for the ceilings kept, and the
// bless is a permission to publish them, not a requirement to).
//
// NOT COVERED HERE, and deliberately. The wider finding on ranger-base-jwcxu
// — that ranger-base-99ps's stated bar ("zero ops-pattern hits over all
// tracked markdown") was never measured, and that the tree carries 68 hits
// across all four classes at this commit — is a disposition question about
// which of those are the SOFTWARE's public vocabulary and which are one
// deployment's facts. That is a visibility ruling, not a developer's call;
// it is filed on its own bead for the security lane, ranger-base-imiif. A
// green run below is not clearance for it.

import (
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// trackedMarkdown is the shipped set — what git tracks, not what the working
// directory holds, so a scratch file a session left behind cannot red this.
func trackedMarkdown(t *testing.T) []string {
	t.Helper()
	out, err := exec.Command("git", "ls-files", "-z", "--", "*.md", "*.markdown").Output()
	if err != nil {
		t.Fatalf("git ls-files: %v — this pin needs the checkout to name what posse ships", err)
	}
	files := strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00")
	var keep []string
	for _, f := range files {
		if f != "" {
			keep = append(keep, f)
		}
	}
	if len(keep) < 50 {
		t.Fatalf("git tracks %d markdown files — the listing failed, so a clean result here is not evidence", len(keep))
	}
	return keep
}

// The render, as dispatch.go prints it. Docs wrap, so every assertion below
// runs over whitespace-collapsed text: the ADR's copy of this line breaks
// between "brake" and "(pass", and a per-line scan sees neither half whole.
const brakeRenderMarker = "degraded, running under ledger brake"

var (
	spaceRun    = regexp.MustCompile(`[[:space:]]+`)
	brakeRender = regexp.MustCompile(regexp.QuoteMeta(brakeRenderMarker) + ` \(([^)]*)\)`)
	liveMoney   = regexp.MustCompile(`\$[0-9]`)
)

func flat(s string) string { return spaceRun.ReplaceAllString(s, " ") }

// ranger-base-jwcxu. Every copy of the degraded-pass render in the shipped
// tree shows the operator what the line LOOKS like; none of them may show
// what this instance SPENT. The rule is the whole parenthetical, not just
// the halves that escaped: a figure inside it is either spend (never public)
// or a cap (the operator's to publish, and not from a rendered example — the
// ADR's Consequences section is where the caps are stated and dated).
func TestTheRenderedBrakeLineCarriesNoLiveFigures(t *testing.T) {
	t.Parallel()
	foundADR := false
	for _, f := range trackedMarkdown(t) {
		body, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		for _, m := range brakeRender.FindAllStringSubmatch(flat(string(body)), -1) {
			foundADR = foundADR || f == "docs/adr/0018-blind-meter-armed-ledger.md"
			if liveMoney.MatchString(m[1]) {
				t.Errorf("%s renders the degraded brake line with a live figure in it: (%s)\n"+
					"the spend halves are this instance's, the caps belong to ADR 0018's Consequences — "+
					"render both as the placeholders ADR 0018 uses (ranger-base-jwcxu, ranger-base-99ps site 3)",
					f, m[1])
			}
		}
	}
	// The old NOTES.md copy is now in a private instance record. Keep the
	// positive witness on the public ADR; no public test reads that private copy.
	if !foundADR {
		t.Fatal("the degraded brake render is missing from docs/adr/0018-blind-meter-armed-ledger.md — the scan has lost its public subject")
	}

	// The control. Plant the line in the SHAPE it had before the scrub and
	// require the same matcher, over the same wrapping, to see it.
	//
	// The spend halves here are INVENTED — same shape, not this instance's
	// (ranger-base-jwv9q, ranger-base-z11ea). The header above argues that a
	// currency-figure check is the right shape rather than the pair's digits,
	// and this arm used to carry the digits anyway; the matcher only needs a
	// dollar followed by a digit, so nothing is lost. Do not "restore" them.
	// The two ceilings are ADR 0018's published pair (ranger-base-axft), as
	// internal/posse's ledgerCaps uses them.
	planted := "  `plan guard: blind 4h (…) — " + brakeRenderMarker + "\n  (pass $7.50/$30, day $120/$250)`.\n"
	m := brakeRender.FindStringSubmatch(flat(planted))
	if m == nil {
		t.Fatal("control: the matcher does not see the pre-scrub line at all — every clean verdict above is empty")
	}
	if !liveMoney.MatchString(m[1]) {
		t.Errorf("control: the pre-scrub parenthetical %q read as clean — the rule below it measures nothing", m[1])
	}
}

// ranger-base-jwcxu, second reader. A docs example that no code path prints
// is not a scrub problem but it is the reason one goes unnoticed: nobody
// diffs prose against a format string. dispatch.go owns the render; the ADR
// and NOTES.md quote it. If the printf moves, this reds and someone looks.
func TestTheRenderedBrakeLineMatchesTheCodeThatPrintsIt(t *testing.T) {
	t.Parallel()
	src, err := os.ReadFile("internal/posse/dispatch.go")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(flat(string(src)), brakeRenderMarker+" (%s)") {
		t.Errorf("dispatch.go no longer prints %q followed by a parenthetical — "+
			"the docs quote a render nothing produces, and the scrub pin above is aimed at prose only",
			brakeRenderMarker)
	}
}

// ranger-base-ch6re (from ranger-base-vi67), folded into ranger-base-jwcxu.
// The bless on ranger-base-axft is a VISIBILITY ruling about ONE pair of
// ceilings and the vi67 ruling is an ACCURACY one about which pair binds;
// both hold at once, so Consequences keeps the pair it was written with AND
// says that pair is not the bound, citing where the bound is recorded.
//
// The first cut of this amendment QUOTED the pair in force, reading the
// bless as licence. It is not: it licensed one pair, not whichever pair is
// live, and ADR 0024 D1 rules a live guard value instance content with
// "when in doubt, instance" as the default (raised on ranger-base-1gak4).
// So the shape is D3's restate-and-cite, and the second arm here is what
// keeps it that shape — an amendment that grows a figure reds, whichever
// direction the drift comes from. That arm is also why a currency figure is
// the right thing to look for rather than the pair's digits: the digits
// would have to be written here to be checked for, which is the disclosure.
func TestADR0018ConsequencesRestatesTheBlindDayBoundAndCitesIt(t *testing.T) {
	t.Parallel()
	const path = "docs/adr/0018-blind-meter-armed-ledger.md"
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sec := section(t, string(body), "## Consequences")

	// Append-only: the sentence the amendment qualifies is still there. An
	// amendment that overwrote it would satisfy every other check here.
	const original = "degraded-loud day bounded at"
	if !strings.Contains(flat(sec), original) {
		t.Errorf("%s: the 2026-08-26 bound is gone from Consequences — this ADR amends, it does not rewrite", path)
	}
	orig := strings.Index(flat(sec), original)

	// The citation is the restatement's other half: without it the amendment
	// says the bound moved and gives the reader nowhere to go.
	const cite = "ranger-base-vi67"
	at := strings.Index(flat(sec), cite)
	if at < 0 {
		t.Errorf("%s: Consequences does not cite %s — the ruling that the first bullet's pair is not the bound is unstated (ranger-base-ch6re)", path, cite)
	} else if at < orig {
		t.Errorf("%s: %s appears before the sentence it amends — amendments are appended, in date order", path, cite)
	}

	// The SHAPE is the other half of a restatement: "the pair above is not
	// the bound, go read vi67" leaves a reader who cannot open the instance
	// db knowing nothing about what bounds a blind day. The ruling on
	// ranger-base-1gak4 names the shape it must state — dollars over a pass
	// and over a day, never a clock — so that much stays in the public ADR.
	for _, want := range []string{"over the pass", "over the day", "never a clock"} {
		if !strings.Contains(flat(sec), want) {
			t.Errorf("%s: Consequences does not state the SHAPE of the bound (%q missing) — "+
				"a restatement that cites and says nothing is not ADR 0024 D3 (ranger-base-1gak4)", path, want)
		}
	}

	// And it restates rather than quotes. A live cap is instance content
	// (ADR 0024 D1); the 2026-08-26 pair the first bullet carries is blessed
	// (ranger-base-axft) and is the ONLY currency figure Consequences may
	// hold, so any second one is a pair that was quoted instead of cited.
	if n := len(liveMoney.FindAllString(sec, -1)); n > 2 {
		t.Errorf("%s: Consequences carries %d currency figures, want the 2 of the blessed 2026-08-26 pair — "+
			"a later bound is restated and cited, never quoted (ADR 0024 D1/D3, ranger-base-1gak4)", path, n)
	}
}

// section returns the body of a `## `-headed section, so an assertion about
// Consequences cannot be satisfied by a string somewhere else in the file.
func section(t *testing.T, doc, head string) string {
	t.Helper()
	i := strings.Index(doc, head+"\n")
	if i < 0 {
		t.Fatalf("no %q section — the document was restructured and this pin is aimed at nothing", head)
	}
	rest := doc[i+len(head)+1:]
	if j := strings.Index(rest, "\n## "); j >= 0 {
		return rest[:j]
	}
	return rest
}
