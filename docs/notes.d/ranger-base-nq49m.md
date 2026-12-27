# ranger-base-nq49m — the launch-line census reads a name in its own scope

The tree-wide launch-line census
(`internal/treepins/launchlineread_qa_test.go`, `make treepins-check`) built
ONE name-to-literal map for the whole Go package — `llStrings`, every `const`
and `var` spec and every `:=`/`=` assignment in `internal/posse`, function
bodies included — and applied it to the bare idents an assertion spells. It is
the map `temproot_qa_test.go` carried until ranger-base-yq5bx, which found it
resolving a function PARAMETER from another function's local. `llScope`
replaces it with the scope chain Go itself uses: the innermost function that
KNOWS a name answers, whether or not it can say what the name holds, and the
package's own `const` and `var` declarations are the foot of the chain.

Here the same flatness failed mostly the other way round, and that is the
point worth recording. Only `len(lits) == 1` entered the map, so a name two
bindings disagreed about was DROPPED — and a reading that consulted it went
quiet rather than wrong, which in an inclusion census means a site silently
out of scope. That is the silence ranger-base-sxez7 argued against for
temproot's own floor.

## What it moved (MEASURED 2026-12-27, linux, this box, over the tree at 2fd8c15f)

| | sites | files | derived markers | runtimes |
|---|---|---|---|---|
| before | 21 (20 `launchLog`, 1 `calls`) | 1032 | 22 | bob claude codex grok |
| after | 21 (20 `launchLog`, 1 `calls`) | 1032 | 22 | bob claude codex grok |

The two dumps are **byte-identical**: every site's file, line, reader,
enclosing function and marker list, and both header lines. `llSites` stays at
21. So this is a conformance fix and not a rule change, and the live class the
bead was filed for is harmless exactly as the bead measured it:

- Names with exactly one package-level literal that a function-level binding
  contradicted: **2** — `Build` ("dev" in version.go against a sha a test
  rebinds) and `mark` (a package-level glyph against seven function-level
  ones). The flat map resolved NEITHER, and no assertion consults either.
  ranger-base-yq5bx's own probe read **1** over the same tree, and the
  difference is method and not tree: it took the package-level half as a bare
  literal, where this reading resolves that half the way the reader itself
  does, which is what brings `mark` in.
- Names bound only inside functions, to two or more literals between them:
  **202**, dropped the same way.
- Both now resolve, in the scope that owns them.

What the chain takes away, measured in the other direction: over 7700
top-level test functions, **31** (function, name) pairs where a function-level
name shadows a package-resolved name and now reads as unreadable rather than
inheriting it — `Build`(2), `BuildSource`(1), `armed`(8), `mark`(20). Not one
of those literals carries a launch-line marker, which is why no site left.

The flatness was load-bearing for one reading and one only — a test file's
assertion resolving a const declared in a NON-test file of the same package,
which is `ClaudeFleetFlags` in runtime.go named in four test files. That is
the package scope at the foot of the chain and is unchanged; the fixpoint over
`+` chains, which `trScope` has no equivalent of, is kept per scope
(`CodexFleetFlags` still resolves three constants deep, and `--disable` is
still in the vocabulary).

The package scope resolves **858** of **1656** known names, against the flat
map's **1197** entries over the same tree. The difference is the function-level
half that is now each function's own. It is logged by the pin, so a `-v` run
re-measures it.

## Mutants, seven for seven, each for its own planted line

The tree arm does NOT catch a revert of this fix: the live census is
byte-identical across it, so there is no count to move and the `llSites` floor
is one-directional anyway. The control arm
(`TestQATheLaunchLineAssertionCensusCanStillSayNo`) is the whole of what holds
it, and it plants the defect in BOTH directions a flat map errs in.

| mutant | verdict | the line it named |
|---|---|---|
| the flat package-wide map restored (the fix reverted) | control RED | +15, +22, **−30**, +59 |
| `llFuncScope` forgets receiver, parameters and results | control RED | +22, a PARAMETER resolved from the package const it shadows |
| `lookup` answers from the outermost scope that knows the name | control RED | +15, +22 — shadowing inverted |
| `llBindStmts` walks into a nested function | control RED | +59, a closure's const reaching the enclosing scope |
| `lookup` falls through a scope that knows a name but binds it to no literal | control RED | +15, +22 |
| the site walk does not enter a closure with a scope of its own | control RED | **−47**, the closure's own const unreadable |
| `llSites` raised one above the live count | tree arm FATAL | `found 21 … want at least 22` |

The planted fixture's claim is in five parts. Line 7 is the reading the
flatness was load-bearing for and must stay IN. Lines 15 and 22 are the FALSE
RESOLVE — a local bound to a call, and a parameter, each shadowing a package
const of its own name — which is what bit temproot next door. Lines 30 and 38
are the DROP, which is what THIS tree had: one `wantFlag` bound to a marker in
its own function, another bound to something else in another function, and a
flat map cancelling them out. Line 30 is also why the fix is a chain and not
"score any function-declared name unreadable": a function's own `const` must
still resolve. Lines 47 and 59 are the same claim one scope deeper.

Both closure cases are spelled as a `const` on purpose. A `:=` inside a
closure lands in `llPkgSites`' function-wide `locals` map — the literal PARTS
of a name bound to a concatenation — which scores such a case in whatever the
scope chain says, so a `:=` fixture would have proved nothing. That map is the
one thing left flat, deliberately: its reach is one function and never the
package, so it is not this class, and narrowing it could only ever take a site
OUT of an inclusion census. `llScope`'s comment says so.

## The marker count the bead left undiagnosed

The bead noted that the derivation reads 22 markers against a head-comment
reading of 23 (MEASURED 2026-11-14) and left the drift alone. Diagnosed here,
because the floor's diagnostic cited the stale number: the derivation was run
over `internal/posse` as it stood at `0ee3ae34`, the pin's own landing commit,
and over the tree today. The two vocabularies differ by exactly one marker,
**`--add-dir`**, and it left because the TREE did — ranger-base-hgcmw took the
flag off claude's `Command` template, so the memory-dir grant travels in the
seatbelt profile instead, and `agents_test.go` now asserts the flag is NOT on
that line. A derived vocabulary stopped reading a flag the template stopped
spelling, which is the whole point of deriving it. Nothing narrowed that the
tree did not narrow first, and nothing is filed. The citations in the file now
carry both readings and the reason.

## Not closed here

- ranger-base-yq5bx
