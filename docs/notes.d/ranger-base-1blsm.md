# ranger-base-1blsm — `go install`'s bin/ layout is a property of the host, not of the target

`posse cage build` cross-builds two Linux binaries into a staged build
context. The posse half is a plain `go build -o <path>`, which puts the
binary where it is told. The bd half cannot be: `go install pkg@version`
refuses a cross-compile with GOBIN set, so the fetch goes into a staged
GOPATH and the binary is copied back out of it — and `BuildCageImage` read
that binary from one fixed path:

```go
b, err := os.ReadFile(filepath.Join(gopath, "bin", "linux_"+arch, "bd"))
```

with a comment above it reading "copied out of `bin/<goos>_<goarch>/`
(verified on go1.26)".

go only uses the `bin/<goos>_<goarch>/` subdirectory for a CROSS build. When
the target `GOOS` **and** `GOARCH` both match the host it writes
`bin/<name>`. `BuildCageImage` asks for `GOOS=linux` at `GOARCH=runtime.GOARCH`,
so on darwin — where `GOOS=linux` never matches the host — the cross path is
always right, and that is where the "verified" was verified. On a
native-Linux host the pair matches, go writes `bin/bd`, the `os.ReadFile`
fails and the build dies at `linux bd not where go install left it`.

Linux is this release's only in-scope platform, so a native-Linux operator
could not build the cage image at all. It had not been hit because the L4
tier is not reachable on this instance today (ADR 0074, "Live exposure
today: none"), so nobody had run the command on a Linux box.

Found by dinesh while verifying ranger-base-i9fwr's `CageBdVersion` bump by
replicating the install `BuildCageImage` runs.

## MEASURED

2026-12-27, this box, linux/amd64, go1.27.3. `go install .` of a one-file
module, with the environment `BuildCageImage` hands its child
(`CGO_ENABLED=0 GOBIN= GOPATH=<staged> GOMODCACHE=<the machine's>`):

| target | binary landed at |
|---|---|
| linux/amd64 (the host pair) | `bin/hello` |
| linux/arm64 | `bin/linux_arm64/hello` |
| windows/amd64 | `bin/windows_amd64/hello.exe` |

Both axes decide it: `linux/arm64` on a `linux/amd64` host takes the
subdirectory, so the rule is not a `GOOS` comparison. dinesh's own reading of
the real thing — `go install github.com/steveyegge/beads/cmd/bd@v0.50.3`,
13s, exit 0 — put the binary at `<gopath>/bin/bd` with nothing at
`<gopath>/bin/linux_amd64/bd`, which is the same answer at full size.

## The fix

`goInstallBins(gopath, name, goos, goarch, hostOS, hostArch)` returns both
candidate paths, the one the rule names first, and `BuildCageImage` reads the
first that exists. Two reasons it is a list and not the single right answer:
the only thing ever installed into that staged GOPATH is one `GOOS=linux`
build, so whichever of the two paths holds a `bd`, that `bd` is the one just
fetched; and when the first read fails the error now names both paths, so the
next person to meet a layout change reads where it looked.

The helper takes the host pair as arguments rather than reading `runtime`
itself, which is what makes the darwin case — the one this box cannot be —
testable here.

## Tests

`internal/posse/cagebdinstallpath_test.go`, arm 1, two arms:

1. `TestGoInstallBinsFollowsTheHostAndNotTheTarget` — the table, including
   the native-Linux row that was broken, the darwin row the old comment was
   verified on, and a same-GOOS/foreign-GOARCH row, which is the one that
   fails a `GOOS`-only fix.
2. `TestGoInstallLeavesTheBinaryAtTheFirstCandidate` — asks go. It
   `go install`s the same one-file module for the host pair and for one
   cross-arch pair and asserts the binary is at `goInstallBins`' first
   candidate. Without this arm the table is a restatement of the code; with
   it, a go that moves its layout reds here rather than in a cage build
   nobody can run.

Both red on the original bug, MEASURED by planting it back (`if false &&` on
the host comparison): arm 1 names the two native rows, arm 2 reports
`left nothing at the first candidate "/bin/linux_amd64/hello" … under bin/:
[/bin /bin/hello]`. 0.12s for the pair with a warm module cache, so it takes
no suite slot and skips under `-short`.

## Not fixed here

The two progress lines still say `cross-building linux/<arch> …` on a host
where that is a native build. Cosmetic, in a command that is unreachable on
this instance, and not what the bead is about.
