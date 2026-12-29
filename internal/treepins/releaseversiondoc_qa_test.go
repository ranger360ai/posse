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
// THE TWO ARMS, which are the two shapes the defect took:
//  1. no bare-render promise may stand without the route that produces it
//     (INSTALL.md's historical paragraph, which named neither `go install`
//     nor `@latest` anywhere near its Verify);
//  2. a surface that promises the bare render must also say what a DOWNLOADED
//     release prints (README.md's historical paragraph, which made the claim
//     by omission and would pass arm 1 unchanged).
//
// The executable half — that a release-shaped build really does print
// `X.Y.Z+<sha>` — is cmd/posse/releaseversion_qa_test.go. A doc pin alone
// would hold the pages to a render nothing measures.

import (
	"fmt"
	"os"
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
			return fmt.Errorf("promises a bare `posse version` render without naming the route that produces it "+
				"(no %v nearby) — the download route prints `X.Y.Z+<sha>` at the same tag: %s",
				rvdGoInstallRoute, rvdExcerpt(para))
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
	return fmt.Errorf("promises a bare `posse version` render (%d site(s)) but nowhere says what a DOWNLOADED release prints: "+
		"no paragraph names %v beside a `X.Y.Z+<sha>` render. A reader who installed the tarball or the brew binary reads the "+
		"bare promise as a statement about their build, which is the bead (ranger-base-orzjg)", bare, rvdDownloadRoute)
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

// The negative controls: the historical paragraphs, verbatim, each failing
// the arm it was the reason for. A corpus pin driven only by the text it was
// written against says nothing about the next wording, so the table also
// carries the shapes a rewrite could take.
func TestReleaseVersionDocPinRejectsTheHistoricalGaps(t *testing.T) {
	t.Parallel()

	// INSTALL.md at 4b543bbd, the `go install` Verify and the paragraph above
	// it. The claim is explicit and false, and the paragraph names neither
	// `go install` nor `@latest`.
	historicalInstallVerify := "currently `v0.6.0`, which trails `main`.\n\n" +
		"**Verify:** `posse version` prints `0.6.0` — the tag, with no `+<sha>`,\n" +
		"which is how a release install reads. Installed off a later commit\n" +
		"(`@main`, or once the tag moves) it prints `0.6.0+<sha>` instead, naming\n" +
		"that commit out of the binary's own build info (ranger-base-bzu)."

	// README.md at 4b543bbd. It names the route, so arm 1 passes it; what it
	// never does is say what a downloaded release prints.
	historicalReadme := "so `posse init` needs no repo beside it. `@latest` resolves to the newest\n" +
		"release tag — currently `v0.6.0` — which trails `main`, so what installs is\n" +
		"the tag, not the tree whose README you are reading. That build says so:\n" +
		"`posse version` prints `0.6.0`, the tag it came from, where a build of a\n" +
		"later commit prints `0.6.0+<sha>`. `make install` stays the path for a\n" +
		"fleet, because a fleet wants the exact commit."

	for _, tt := range []struct {
		name string
		text string
	}{
		{"INSTALL's Verify as it shipped: the route unnamed", historicalInstallVerify},
		{"README as it shipped: the download route undocumented", historicalReadme},
		{
			"the claim returns in other words",
			historicalReadme + "\n\nA release install prints `0.6.0`, with no sha.",
		},
		{
			"the download route named but with the wrong render",
			historicalReadme + "\n\n`brew install ranger360ai/tap/posse` gives a binary that prints `0.6.0`.",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if err := rvdJudge(tt.text); err == nil {
				t.Fatal("a historical gap passed the pin")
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
