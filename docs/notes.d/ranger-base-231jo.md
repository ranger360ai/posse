# A register that claimed three call sites and covered one (ranger-base-231jo)

From the verify at ranger-base-bvnpx, over the close of ranger-base-2u7r8.
That close's own acceptance verified there, every number it measured
reproduced, and nothing shipped moves here: `internal/posse` renders no
production profile from this file, no row's verdict changes, and `sbWallSays`
was not wrong on the tree as it stood. What was wrong is a CLAIM with no
reader.

## What the file said, twice, and what was there

`internal/posse/seatbeltcarveout_qa_test.go` held `sbProfileArgs`, a register
of the five arguments the file hands `SeatbeltProfile`, justified by:

    sbProfileArgs is every argument this file hands SeatbeltProfile … and
    `render` below is the file's one and only call to that renderer.

    render is the profile text, and the only SeatbeltProfile call in this
    file: a second one would be a second set of arguments no census reads.

There were three calls. Beside `render`, `TestQACarveOutNamesTheConstitution
TheGatesAndTheHooks` and `TestQAStateDirIsDeniedWholeAndTheAuditLogsSurvive`
each rendered with `nil` passed positionally for `siblings` and nothing for
`createOnly` — the exact shape ranger-base-2u7r8 was filed about, and the
shape the second sentence's own clause describes.

MEASURED 2026-12-30, linux/amd64, this box, at 0070f608 (the verify's
reading, reproduced): a sibling regex planted at either site leaves both
censuses and the signature pin GREEN, and the whole file green — 11 pass, 1
skip. The same plant routed through `sbArgsFor` reds all three arms by name.

## Why nothing could say so

Three readers stood over this register and none of them reads a call SITE.
`TestQASeatbeltProfileTakesTheArgumentsTheCensusKnows` reads the renderer's
TYPE; `sbUnmodelledArgs` and `sbUnmodelledBlocks` read a struct VALUE. A bare
`SeatbeltProfile(…)` written beside them is invisible to all three, so the
one-call claim was a sentence in a file where every other claim has a pin.

## What landed

1. Both other renders construct `sbProfileArgs` and call `render`, so the
   claim is true of the file and the positional `nil` is gone from it. This is
   insurance and not a bug fix: those two tests index the rendered text for
   block ORDER and never call `sbWallSays`, so no premise of that predicate
   was broken while they stood.
2. Both comments now state what the census actually reads — the three arms
   `sbArgsFor` builds, graded by
   `TestQAProbeTableWantsAreTheRenderedSetsOwnAnswer` — and say in as many
   words that those two renders are censused by nothing and need not be.
   What puts every render `sbWallSays` answers over under the census is
   `sbArgsFor` being that predicate's one producer, not `render` being the
   file's one call. That was the substitution the false claim rested on.
3. `TestQASeatbeltProfileIsRenderedOnlyThroughTheRegister` is the reader the
   claim did not have: `go/parser` over this one file, asserting exactly one
   `SeatbeltProfile` call and that it is inside `render`. Parsing and not
   `grep` — the renderer's name appears a dozen times in the file's own
   comments, this fragment's quotations included, and a text census would red
   on the prose that documents it.

The pin's subject is deliberately THIS FILE and not the package: forty-odd
other renders in `internal/posse` spell their arguments positionally and are
right to, because `sbProfileArgs` exists for the profiles `sbWallSays` reads
back. It reads one file in the package's own directory by name, through no
repo-root helper and no directory enumeration, so it is outside the tree-wide
class that needs a Makefile door (AGENTS.md's rule for this package keys that
class on `qibRepoRoot`).

## The pin, mutated

MEASURED 2026-12-30, this box, linux/amd64, go test `-count=1`. Each mutant
planted in the tracked file by one `sed` substitution and restored from a
byte copy; the pin green either side.

| mutant | pin |
|---|---|
| a bare `SeatbeltProfile("developer", f.writable(t), nil, c)` put back at the constitution render | RED — names both sites, `:195` and `:556` |
| `render` gutted to return `a.persona` (the positive half) | RED — "makes 0 SeatbeltProfile calls and has to make exactly one" |
| a package-level `var … = SeatbeltProfile(…)`, outside every function body | RED — names `:556` and `:1464` |

The third is why the walk runs over the whole file and then narrows to
`render`, rather than over function bodies alone: a package-level render is a
set of arguments no register spells, and a body-only walk passes it over.

**This table under-states the pin by one shape** (ranger-base-12drw, from the
ranger-base-evgzj verify): all three mutants above are bare-call or
gutted-only, and none puts a second `render` in the file. The narrowing above
read the method NAME and the mere presence of a receiver, so gutting `render`
AND giving any other receiver a `render` that holds the one call satisfied
both arms and read GREEN. The filter reads the receiver's type now, and
`docs/notes.d/ranger-base-12drw.md` has that battery.
