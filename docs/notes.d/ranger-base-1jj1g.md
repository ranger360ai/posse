# The aliased-make pin aliased the xcrun shim, not make

`TestQALandedCheckStripsALevelUnderAnAliasedMake` (ranger-base-ont3e) grades
the one word of the landed check's level strip that nothing else reaches: the
program name before `[1]:` is MATCHED and not spelled, because what make prints
there is the basename of `$(MAKE)`, which need not be `make`. Its fixture
recurses through a link called `gmake` and then controls that make really
printed `gmake[1]: *** [` — without that control the arm is the arm above it.

It got the link from `exec.LookPath("make")`. On macOS that is `/usr/bin/make`,
which is not make: it is Xcode's xcrun shim, and the shim dispatches on
`argv[0]`. Through a link called `gmake` it asks xcode-select for a tool of
that name and exits 72 without ever running make, so the control fired and the
arm red having measured nothing.

MEASURED 2026-12-29, ci.yml's macos arm-2 leg (GitHub run 52459647013, job
162285173631, Xcode 26.6, macos-latest):

```
gmake: error: sh -c '…/xcodebuild -sdk … -find gmake 2> /dev/null' failed with exit code 17664
xcode-select: Failed to locate 'gmake', requesting installation of command line developer tools.
make: *** [door-a] Error 72
```

It was the last red on that matrix — 5 of 6 jobs green on ad6645d1, the first
such run since 2026-11-22.

## The fix probes, it does not branch on GOOS

`ldcGmake` links each candidate make as `gmake` and runs `gmake --version`,
taking the first that exits 0: the make on PATH, then `xcrun -f make` where an
xcrun exists to ask, then a `gmake` somebody already installed. What the arm
needs is a binary that RUNS under another basename, which is a property of the
binary rather than of the GOOS — a vendor make shimmed the same way elsewhere
is the same bug and the same answer. The shim fails the probe the way it fails
everything; every real make passes it.

Where no candidate passes, the arm SKIPS naming each refusal. That is the
property that matters for this bead: a venue whose make cannot be aliased costs
this arm's reading on that venue and never a red landing, and every linux leg
still grades the strip in full.

## Measured here, with the discriminator moved onto this box

The macos axis is `argv[0]` dispatch, so a `#!/bin/sh` shim that execs the real
make as `make` and exits 72 under any other basename is that axis and nothing
else. MEASURED 2026-12-29, this box, GNU Make 4.4.1, linux:

| | shim is the only make | shim first, a real make reachable later |
|---|---|---|
| HEAD's LookPath-only copy | red: `make: *** [Makefile:4: door-a] Error 72` | red, same line |
| this copy | SKIP, naming the refusal and its exit 72 | PASS |

The right-hand column is the shape `xcrun -f make` puts macOS in. The shim
stands in for the dispatch and for nothing else: whether the runner's `xcrun -f
make` resolves is the macos leg's to answer, and its two answers are "the arm
runs" and "the arm skips".

## The second red behind the first: 3.81 spells that line differently

The arm's other fixture control read `": 12] Error"`. GNU Make 4.x prefixes the
file and line it reports from — `*** [Makefile:6: 12] Error 1` — and 3.81, which
is what macOS ships, does not: `*** [12] Error 1`. The leg's own log is the
reading (`make: *** [door-a] Error 72`, no prefix), so the control would have
red on the next run even with a working `gmake`.

`ldcNumericTarget` accepts both, which is what the script's parser has always
done — `failed_doors` takes the text after the LAST `: ` inside the brackets
only where there is one. A fixture control is for the TARGET; one that also
grades the venue's make version has measured nothing about the strip, which is
the one thing the arm exists for. MEASURED 2026-12-29: the pattern matches both
spellings and refuses `*** [112] Error 1`.

## Not closed here

Nothing. This was the last red on the macOS matrix as of run 52459647013.
