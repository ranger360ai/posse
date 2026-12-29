# ranger-base-orzjg — one tag, two renders, and the docs that knew only one

monica read the published binaries while checking the v0.6.0 draft: the
released `linux_amd64` binary prints `posse 0.6.0+4b543bbd (herdr-native)`,
and v0.5.3's printed `posse 0.5.3+482a1256`. README.md said a build of the
release tag prints a plain `0.6.0`. The bead asked which half was intended —
the build or the README.

**Both renders are intended. The docs conflated them.**

## MEASURED 2026-12-29 · linux/amd64 · go1.27.3 · at v0.6.0's commit 4b543bbd

| build | command | printed |
|---|---|---|
| the download route | `go build -trimpath -ldflags "-s -w -X …posse.Build=4b543bbd -X …posse.ReleaseTag=v0.6.0"` — the two stamps `scripts/release-artifacts.sh` uses | `posse 0.6.0+4b543bbd (herdr-native)` |
| the module route | `go install github.com/ranger360ai/posse/cmd/posse@v0.6.0` | `posse 0.6.0 (herdr-native)` |

The first is byte-identical to what monica read off the released tarball, so
the release workflow does pass the exact-match VERSION and the release build is
doing exactly what it means to.

## Why the sha is on the release side and must stay

`VersionString` (internal/posse/version.go) returns `Version + "+" + Build`
whenever the Makefile-style stamp is there. `go install` runs no ldflags at
all, so the stamp is absent and the render falls back to the binary's own
build info — and at this source's *exact* tag that collapses to the bare
version, because `0.6.0+v0.6.0` says the same thing twice (the
`ident == "v"+Version && !dirty` arm, pinned in version_test.go as "go install
at this source's tag").

So the bare number is the module route's render and no other, and the sha on
the release side is load-bearing rather than cosmetic:

- `internal/posse/releasestamp.go`'s `readRelease` **refuses** a release stamp
  whose version string "names no commit at all". A release binary that printed
  the bare version would not be readable as a release, which puts
  `posse gates` back to the permanent `UNKNOWN whether this binary carries the
  wall renders … that landed` that ranger-base-ctath closed.
- `posse upgrade`/`upgradeverify` read the same commit.

Changing the build to print the bare version would therefore trade a
documentation defect for a regression in two readings. The docs moved.

## What the docs said

- **README.md** documented only the `go install` route, under the words "that
  build" with no route named beside the render, and never documented the
  download route at all — so the only release render a README reader could find
  was the module one. That is the paragraph monica's reading contradicted.
- **INSTALL.md** went further: its `go install` Verify said the bare number is
  "how a release install reads", **237 lines after** its own brew Verify
  promised `0.6.0+<sha>`. One page contradicting itself.

Both now name the route beside the render and say what the other route prints.

## The pins

Two halves, because either alone is green over the defect:

- `cmd/posse/releaseversion_qa_test.go` — the executable arm. It builds through
  `buildReleaseRhq` (the release script's two stamps, the tag one through
  `posse.ReleaseTagSymbol`) and reads `posse version` back: a release-shaped
  build prints `X.Y.Z+<sha>`, never the bare version. This is the half no unit
  arm can reach — `-X` on a symbol that does not exist is silent, so a release
  that quietly lost its `.Build` stamp would print bare, satisfy
  version_test.go's whole table, and read UNKNOWN on every install forever.
  MEASURED here: with the `.Build` stamp dropped the binary printed
  `posse 0.6.0+e2d8194-dirty`, which the arm's equality reds.
- `internal/treepins/releaseversiondoc_qa_test.go` — the doc arm, two
  assertions matching the two shapes the defect took. (1) No bare-render
  promise may stand without the route that produces it — this is what INSTALL's
  historical paragraph failed, naming neither `go install` nor `@latest`
  anywhere near its Verify. (2) A surface that promises the bare render must
  also say what a *downloaded* release prints — this is what README's
  historical paragraph failed, making the claim by omission and passing (1)
  unchanged. Both historical paragraphs are in the pin verbatim as negative
  controls, beside two rewordings the claim could return in.

`docversion_qa_test.go`'s `wantSites` moved 11 → 13, one added
`X.Y.Z+<sha>` promise on each page.

The class is ranger-base-m3a's: a reader surface describing a build it was not
built by. The page a brew user reads is frozen at the tag, so a wrong sentence
here cannot be corrected in place — the fix rides the next release. That is the
second time these two paragraphs have been wrong about what the published tag
installs, which is why this one got a pin rather than a correction.

## Not closed here

Nothing. The build was not changed and needed no change.
