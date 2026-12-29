package main

// QA pin for ranger-base-orzjg — what `posse version` prints on a RELEASE
// binary, which is the command the bead was filed from.
//
// THE BEAD. The released linux_amd64 binaries were read off a release draft:
// v0.6.0's printed `posse 0.6.0+4b543bbd (herdr-native)` and v0.5.3's printed
// `posse 0.5.3+482a1256`, while README.md's `go install` paragraph said a
// build of the release tag prints a plain `0.6.0`. Two true readings of two
// different builds of one
// tag, read as one contradiction — because the README never documented the
// download route at all, so the only "release" render a README reader could
// find was the `go install` one.
//
// WHICH HALF IS INTENDED: the sha, and it is load-bearing. A release is cut
// by scripts/release-artifacts.sh with TWO `-X` stamps — the sha and the tag
// (releasestamp.go) — and internal/posse.readRelease refuses to believe a
// release stamp whose version string "names no commit at all", so a release
// binary that printed the bare version would not be readable as a release at
// all: `posse gates` would go back to the permanent UNKNOWN ranger-base-ctath
// closed. So the docs moved, not the build, and this arm is the half that
// says the build did not move with them.
//
// WHY THROUGH THE BUILT BINARY. versionString's table (version_test.go) has
// every render in it already, including the collapse-at-the-tag arm this
// bead's README sentence is about. What no unit arm can see is which stamps a
// RELEASE actually carries: `-X` on a symbol that does not exist is silent
// (exit 0, the variable keeps its default), so a release that quietly lost
// its `.Build` stamp would print the bare version, satisfy every unit arm in
// the tree, and read UNKNOWN on every install forever. buildReleaseRhq
// (gatesrelease_qa_test.go) stamps the way the release script stamps; this
// arm reads `posse version` back off it.
//
// MEASURED 2026-12-29, linux/amd64, go1.27.3, at v0.6.0's commit 4b543bbd:
// a release-shaped build printed `posse 0.6.0+4b543bbd (herdr-native)` and
// `go install github.com/ranger360ai/posse/cmd/posse@v0.6.0` printed
// `posse 0.6.0 (herdr-native)`.
//
// AT A STAMP, NOT AT A TAG. The bead asked for "a release-shaped build at a
// tagged commit", and this arm builds the working tree with gatesReleaseSha
// instead — 40 hex no checkout can hold. What the render turns on is whether
// the `.Build` stamp landed, never which commit it names, so checking out a
// tag would add a clone's tag refs to this arm's preconditions (a shallow CI
// clone has none) and buy nothing. The commit-shaped reading is the MEASURED
// line above.
//
// THE OTHER ROUTE'S ARM IS NOT HERE, and is not missing: the bare render is
// internal/posse/version_test.go's "go install at this source's tag" row
// (`-tags posse_arm3`), which hands versionString an unstamped build whose
// main-module version is this source's exact tag and expects the bare
// `Version` back. It is a build INFO, which nothing can stamp onto a binary
// from outside, so the network form above was measured once and the standing
// arm is that row. What this file adds is the half no unit arm can reach.

import (
	"os/exec"
	"strings"
	"testing"

	"github.com/ranger360ai/posse/internal/posse"
)

// TestQAReleaseVersionNamesItsCommit is the bead's reading: a release-shaped
// build prints `X.Y.Z+<sha>`, never the bare `X.Y.Z` the `go install` route
// prints.
func TestQAReleaseVersionNamesItsCommit(t *testing.T) {
	bin := buildReleaseRhq(t, "v"+posse.Version)
	out, err := exec.Command(bin, "version").CombinedOutput()
	if err != nil {
		t.Fatalf("posse version: %v\n%s", err, out)
	}
	line := strings.TrimSpace(string(out))

	want := "posse " + posse.Version + "+" + gatesReleaseSha + " (herdr-native)"
	if line != want {
		t.Fatalf("a release-shaped build printed %q, want %q.\n"+
			"If it printed the bare version, the `.Build` stamp did not land — `-X` on a symbol\n"+
			"that does not exist is silent — and internal/posse.readRelease will refuse this\n"+
			"binary's release identity, putting `posse gates` back to the permanent UNKNOWN of\n"+
			"ranger-base-ctath. If the render changed on purpose, README.md and INSTALL.md say\n"+
			"what it is and internal/treepins/releaseversiondoc_qa_test.go holds them to it.",
			line, want)
	}
	// Said separately from the equality above, because this is the half the
	// bead is about and a future render change must not be able to satisfy
	// the test by dropping it.
	if !strings.Contains(line, "+"+gatesReleaseSha) {
		t.Errorf("a release binary must name the commit it was cut from: %q", line)
	}
	if strings.Contains(line, "posse "+posse.Version+" ") {
		t.Errorf("a release binary printed the bare version, which is the `go install` route's render: %q", line)
	}
}
