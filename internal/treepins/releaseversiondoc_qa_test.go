package treepins

// QA pin for ranger-base-orzjg — the reader docs on what `posse version`
// prints, per route.
//
// THE DEFECT WAS A CONFLATION, not a wrong number. One tag has two builds and
// they render differently, both correctly:
//
//	go install …@vX.Y.Z              → `X.Y.Z`        (no ldflags at all; the
//	                                                   version falls back to
//	                                                   build info, which at
//	                                                   this source's exact tag
//	                                                   collapses to the tag)
//	the release tarball / brew       → `X.Y.Z+<sha>`  (scripts/release-artifacts.sh
//	                                                   stamps the commit it cut
//	                                                   from, and releasestamp.go
//	                                                   refuses a release stamp
//	                                                   that names no commit)
//
// README.md documented only the first, under the words "that build" with no
// route named beside it, and never documented the download route at all — so
// the only release render a README reader could find was the `go install` one.
// INSTALL.md went further and said the bare number IS "how a release install
// reads", 237 lines after its own brew Verify promised `X.Y.Z+<sha>`: one page
// contradicting itself. The released v0.6.0 and v0.5.3 binaries were read off
// a release draft (`0.6.0+4b543bbd`, `0.5.3+482a1256`) and the bead was filed
// against the build.
//
// WHY A PIN AND NOT JUST A FIX. This is the second time these paragraphs have
// been wrong about what the published tag installs — ranger-base-m3a was the
// first, and TestQuickstartsDescribeWhatLatestInstalls below is its pin. The
// class is "a reader surface describing a build it was not built by", and the
// page a brew user reads is FROZEN at the tag (docversion_qa_test.go's head
// comment), so a wrong sentence here cannot be corrected in place — the fix
// rides the next release.
//
// THE THREE ARMS, which are the shapes the defect took:
//  1. no bare-render promise may stand without the route that produces it
//     (the shape a rewrite can take: a Verify with no route named near it);
//  2. a surface that promises the bare render must also say what a DOWNLOADED
//     release prints (README.md's historical paragraph, which made the claim
//     by omission and would pass arm 1 unchanged);
//  3. a bare-render promise may not be attributed to the DOWNLOAD route
//     (INSTALL.md's historical Verify, whose ", which is how a release install
//     reads" is the false sentence this whole bead is about).
//
// ARM 3 IS ranger-base-khqkj's, and it closes a hole arms 1 and 2 had between
// them. Arm 1 was written as though INSTALL.md's historical paragraph "named
// neither `go install` nor `@latest` anywhere near its Verify" — it did: the
// paragraph above it says "`@latest` installs the newest release tag", and
// `@latest` is in rvdGoInstallRoute, so arm 1 passed the real file. Arm 2 is
// satisfied 237 lines earlier by the brew Verify, which this fix never
// touched. MEASURED 2026-12-29: with INSTALL.md alone restored to 62aedfbe,
// this test passed all three surfaces. The reason nobody saw it is below, at
// rvdHistorical — the arm-1 control was a hand-copy that dropped the one
// clause the real file passes on, so the judge and the control could not
// disagree out loud.
//
// ARM 3 IS PARAGRAPH-WIDE, NOT SENTENCE-WIDE, and that is a choice with a
// cost: a paragraph that promises the bare render may not name the download
// route at all, even to contrast with it correctly. Sentence-wide would also
// red the historical Verify (the clause and the promise are one sentence) and
// would allow the contrast in place — but it misses the same claim spelled
// across a period ("prints `0.6.0`. That is how a release install reads."),
// which TestReleaseVersionDocPinRejectsTheHistoricalGaps carries as a control.
// Both shipped pages already put the contrast in its OWN paragraph, so the
// wider arm costs them nothing, and that is the shape the pages were fixed
// into.
//
// ARM 1 HAS NO REAL-FILE CONTROL, and should not: no page this tree ever
// shipped had that shape. Its control is synthetic and says so, which is the
// honest version of what the arm-1 control was pretending to be before
// ranger-base-khqkj.
//
// The executable half — that a release-shaped build really does print
// `X.Y.Z+<sha>` — is cmd/posse/releaseversion_qa_test.go. A doc pin alone
// would hold the pages to a render nothing measures.

import (
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"testing"
)

// rvdSurfaces are the pages a reader of a release installs from. www/index.html
// carries no version claim at all today and is judged by the same
// skip-if-nothing-promised rule, so it costs nothing to keep on the list and
// would be judged the day it grows one.
var rvdSurfaces = []string{"README.md", "INSTALL.md", "www/index.html"}

// rvdBarePromise matches a promise that `posse version` prints a BARE version
// — a backticked `X.Y.Z` or `vX.Y.Z` with no `+<sha>` tail. The `+<sha>` form
// is spelled with a literal `<sha>` on both pages (docversion_qa_test.go pins
// that spelling), so excluding it is a matter of not matching a token whose
// backtick is followed by `+`.
var rvdBarePromise = regexp.MustCompile("`v?[0-9]+\\.[0-9]+\\.[0-9]+`")

// rvdShaPromise matches the other render.
var rvdShaPromise = regexp.MustCompile("`v?[0-9]+\\.[0-9]+\\.[0-9]+\\+<sha>")

// rvdGoInstallRoute are the ways a paragraph names the route that renders
// bare. Either spelling is enough: README names `@latest` in the sentence and
// `go install` in the fence above it.
var rvdGoInstallRoute = []string{"go install", "@latest"}

// rvdDownloadRoute are the ways a surface names the route that renders with a
// sha: the Homebrew tap INSTALL.md §2 gives, and the release tarball. Spelled
// as loose words rather than as `brewInstallCmd`, because README must NOT
// carry that command — TestBrewInstallQuickstartsCarryTapAndTrustBeforeInstall
// reads the literal as advertising the route and then requires the tap and
// trust lines to precede it, which belong on INSTALL.md and nowhere else. Arm
// 2 asks for co-occurrence with a `X.Y.Z+<sha>` promise in one paragraph, and
// that is what carries the weight here, not the breadth of these words.
var rvdDownloadRoute = []string{"brew", "release tarball", "download"}

// rvdDownloadAttribution are the ways a paragraph says "a downloaded release"
// — rvdDownloadRoute plus the one spelling the historical defect used, "how a
// release install reads". It is a separate list from rvdDownloadRoute on
// purpose: arm 2 is satisfied BY these words, so a word added here to widen
// arm 3 would also widen what counts as documenting the download route, and
// the two arms want to move independently.
var rvdDownloadAttribution = []string{"brew", "release tarball", "download", "release install"}

// The three arms' error messages, named so the control table can assert WHICH
// arm rejected a historical page. A control that reds on the wrong arm is a
// control that measures nothing about the arm it is named for, which is how
// ranger-base-orzjg's arm-1 control went a whole bead unnoticed.
const (
	rvdArmRouteUnnamed         = "without naming the route that produces it"
	rvdArmDownloadUndocumented = "nowhere says what a DOWNLOADED release prints"
	rvdArmWrongRouteNamed      = "attributes that bare render to the DOWNLOAD route"
)

// rvdVersionCommand is what makes a paragraph a promise about this render at
// all, rather than about `brew info`'s output or a tarball's name.
var rvdVersionCommand = []string{"posse version", "posse-go version"}

func TestReaderDocsSayWhichRoutePrintsTheBareVersion(t *testing.T) {
	t.Parallel()
	for _, path := range rvdSurfaces {
		t.Run(path, func(t *testing.T) {
			t.Parallel()
			body, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := rvdJudge(string(body)); err != nil {
				t.Errorf("%s: %v", path, err)
			}
		})
	}
}

// rvdJudge holds one surface to both arms. A surface that promises no bare
// render has nothing to qualify and passes.
func rvdJudge(text string) error {
	paras := rvdParagraphs(text)
	bare := 0
	for i, para := range paras {
		if !rvdPromisesBare(para) {
			continue
		}
		bare++
		// ARM 1: the route, in this paragraph or the one above it — the
		// `go install` fence and its Verify are two paragraphs on both pages.
		window := para
		if i > 0 {
			window = paras[i-1] + " " + para
		}
		if !rvdAny(window, rvdGoInstallRoute) {
			return fmt.Errorf("promises a bare `posse version` render %s "+
				"(no %v nearby) — the download route prints `X.Y.Z+<sha>` at the same tag: %s",
				rvdArmRouteUnnamed, rvdGoInstallRoute, rvdExcerpt(para))
		}
		// ARM 3: and it may not say that render is what a DOWNLOADED release
		// prints. Naming the route (arm 1) and contradicting it in the same
		// breath is what INSTALL.md's historical Verify did, and arm 1 passed
		// it. The contrast itself is welcome — both shipped pages make it —
		// but in its own paragraph, where a reader cannot take it as part of
		// the promise.
		if rvdAny(para, rvdDownloadAttribution) {
			return fmt.Errorf("promises a bare `posse version` render and %s in the same paragraph "+
				"(names %v) — a downloaded release prints `X.Y.Z+<sha>` at that very tag, so put the contrast in "+
				"its OWN paragraph as both shipped pages do (ranger-base-orzjg, ranger-base-khqkj): %s",
				rvdArmWrongRouteNamed, rvdDownloadAttribution, rvdExcerpt(para))
		}
	}
	if bare == 0 {
		return nil
	}
	// ARM 2: somewhere on this surface, the download route and the sha
	// render in one paragraph. README made the claim by omission — it
	// documented no download route at all — and that is what this catches.
	for _, para := range paras {
		if rvdAny(para, rvdDownloadRoute) && rvdShaPromise.MatchString(para) {
			return nil
		}
	}
	return fmt.Errorf("promises a bare `posse version` render (%d site(s)) but %s: "+
		"no paragraph names %v beside a `X.Y.Z+<sha>` render. A reader who installed the tarball or the brew binary reads the "+
		"bare promise as a statement about their build, which is the bead (ranger-base-orzjg)",
		bare, rvdArmDownloadUndocumented, rvdDownloadRoute)
}

// rvdPromisesBare is a paragraph that says `posse version` prints a bare
// version. Both halves are required: `brew info`'s expected output
// (INSTALL.md) and the `## Status` *Released:* line (README.md) are bare
// version tokens that promise nothing about this render.
func rvdPromisesBare(para string) bool {
	if !rvdAny(para, rvdVersionCommand) {
		return false
	}
	// A paragraph may carry both renders — the shipped Verify does — so the
	// bare token is looked for with the sha tokens removed, not merely
	// counted against them.
	return rvdBarePromise.MatchString(rvdShaPromise.ReplaceAllString(para, "`X"))
}

// rvdParagraphs splits on blank lines and collapses whitespace, so a claim
// that wraps across a line reads as one string. Markdown's hard wrap is why
// the m3a pin collapses too.
func rvdParagraphs(text string) []string {
	var out []string
	for _, block := range strings.Split(text, "\n\n") {
		flat := strings.Join(strings.Fields(block), " ")
		if flat != "" {
			out = append(out, flat)
		}
	}
	return out
}

func rvdAny(hay string, needles []string) bool {
	low := strings.ToLower(hay)
	for _, n := range needles {
		if strings.Contains(low, n) {
			return true
		}
	}
	return false
}

func rvdExcerpt(para string) string {
	if len(para) > 160 {
		return para[:160] + "…"
	}
	return para
}

// rvdPreFix is the commit before ranger-base-orzjg's fix (9a52b5bb) — the
// last tree in which both reader pages still carried the defect. The controls
// below read their pages OUT OF IT rather than retyping paragraphs, which is
// ranger-base-khqkj.
const rvdPreFix = "62aedfbe6ea9494bb49eeb9e3db21042f6ab2663"

// rvdHistorical is a pre-fix page as git has it, whole.
//
// WHY THE REAL BYTES AND NOT A HAND-COPY. The control this replaced retyped
// INSTALL.md's Verify and the paragraph above it, and truncated that
// paragraph to "currently `v0.6.0`, which trails `main`." — dropping the
// "`@latest` installs the newest release tag" clause the file actually has,
// which is the one clause arm 1 passes on. So the control failed arm 1 and the
// real file passed it, and ranger-base-orzjg closed with a pin that was green
// over the page it said it held. A judge that reads files and controls that
// read excerpts cannot disagree out loud; these ones can.
//
// It shells out rather than committing a fixture because the bytes are already
// committed — a copy under testdata/ would be a second thing to keep true, and
// `git show` cannot drop a clause. ci.yml checks out at fetch-depth 0, so the
// object is there; a tree where it is not is a tree where this control proves
// nothing, which is why the failure is fatal and not a skip.
func rvdHistorical(t *testing.T, path string) string {
	t.Helper()
	out, err := exec.Command("git", "show", rvdPreFix+":"+path).Output()
	if err != nil {
		t.Fatalf("git show %s:%s: %v — this pin's negative controls ARE the pre-fix pages, "+
			"so a green run without them is not evidence", rvdPreFix, path, err)
	}
	return string(out)
}

// The negative controls: the historical pages, as they shipped, each failing
// the arm it was the reason for — and the arm is asserted, because a control
// that reds on the wrong arm measures nothing about the arm it is named for.
// A corpus pin driven only by the text it was written against says nothing
// about the next wording, so the table also carries the shapes a rewrite
// could take.
func TestReleaseVersionDocPinRejectsTheHistoricalGaps(t *testing.T) {
	t.Parallel()

	// The real pages at rvdPreFix. README names the route in the promise's own
	// paragraph, so arm 1 passes it; what it never does is say what a
	// downloaded release prints. INSTALL names the route too — in the
	// paragraph above — and then calls the bare render "how a release install
	// reads", which is arm 3 and was nobody's arm until ranger-base-khqkj.
	histInstall := rvdHistorical(t, "INSTALL.md")
	histReadme := rvdHistorical(t, "README.md")

	for _, tt := range []struct {
		name    string
		text    string
		wantArm string
	}{
		{"INSTALL.md as it shipped: the bare render called a release install", histInstall, rvdArmWrongRouteNamed},
		{"README.md as it shipped: the download route undocumented", histReadme, rvdArmDownloadUndocumented},
		// Arm 1's control, and SYNTHETIC on purpose — no page this tree
		// shipped ever promised the bare render with no route named near it,
		// so there is no file to read it out of. The second paragraph is
		// there to satisfy arm 2, or this would red on that instead and
		// measure nothing about arm 1.
		{
			"a Verify with no route named anywhere near it",
			"**Verify:** `posse version` prints `0.6.0`.\n\n" +
				"`brew install ranger360ai/tap/posse` prints `0.6.0+<sha>`.",
			rvdArmRouteUnnamed,
		},
		// A rewrite could put the false claim back without the clause. Arm 3
		// is paragraph-wide, so it catches the claim spelled across a period
		// — the spelling a sentence-wide arm 3 would have let through.
		{
			"the claim returns across a sentence boundary",
			histInstall + "\n\n**Verify:** `posse version` prints `0.6.0`. That is how a release install reads.",
			rvdArmWrongRouteNamed,
		},
		// These two red on arm 2, not on the shape their name describes:
		// histReadme fails arm 2 already, and appending a paragraph cannot
		// un-fail it. They measure that arm 2's reach survives a rewrite of
		// the page, which is worth a row and is not the same claim. A control
		// for these shapes on a page that otherwise PASSES wants its own
		// bead — ranger-base-wyoz5, filed from ranger-base-khqkj.
		{
			"the claim returns in other words, over a page arm 2 already reds",
			histReadme + "\n\nA release install prints `0.6.0`, with no sha.",
			rvdArmDownloadUndocumented,
		},
		{
			"the download route named but with the wrong render, over a page arm 2 already reds",
			histReadme + "\n\n`brew install ranger360ai/tap/posse` gives a binary that prints `0.6.0`.",
			rvdArmDownloadUndocumented,
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := rvdJudge(tt.text)
			if err == nil {
				t.Fatal("a historical gap passed the pin")
			}
			if !strings.Contains(err.Error(), tt.wantArm) {
				t.Fatalf("rejected by the wrong arm — want %q, got: %v", tt.wantArm, err)
			}
		})
	}

	// And the shipped text must pass, or the controls above are measuring a
	// checker nothing satisfies.
	for _, path := range []string{"README.md", "INSTALL.md"} {
		t.Run(path+" as it ships", func(t *testing.T) {
			t.Parallel()
			body, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if err := rvdJudge(string(body)); err != nil {
				t.Fatalf("the shipped wording must pass: %v", err)
			}
			// The control that the surface is judged at all: a page whose
			// bare promise this pin cannot see is a page the pin skips.
			if !rvdJudgeSawABarePromise(string(body)) {
				t.Fatalf("%s carries no bare `posse version` promise this pin can see, so it is skipped and measures nothing", path)
			}
		})
	}
}

func rvdJudgeSawABarePromise(text string) bool {
	for _, para := range rvdParagraphs(text) {
		if rvdPromisesBare(para) {
			return true
		}
	}
	return false
}
