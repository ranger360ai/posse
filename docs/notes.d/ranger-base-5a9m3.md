# The third exclusion: a working tree ends the descent, and the scope did not say so

ranger-base-5a9m3, 2026-12-27, from ranger-base-r20gf's verify of four closes.
ranger-base-vtkv6 added to `reportUndeclared`'s printed scope the two entry
classes the clone walk skips in silence — a dot-prefixed directory entry, and a
symlink to a directory. That clause is correct on every claim it makes. It is
the complete list of the descent's ENTRY-level skips, and it is not the complete
list of the ways a working tree under a walked root goes unreported.

`ScanClones` (`clonescan.go`) ends the descent at the first directory holding a
`.git` entry — "A working tree ENDS the descent. Below it is the repo's own
content" — which is deliberate and is the whole reason this walk is cheap enough
to run beside a 30s ticker. Two shapes fall out of it:

- a clone whose own working tree sits INSIDE another clone's working tree is
  invisible, while the outer one beside it is reported;
- a `clone_roots:` entry that is itself a checkout costs its WHOLE subtree, and
  the roots line reports that root as walked.

Same class as vtkv6's two, by vtkv6's own argument: deliberate, stated only in
`clonescan.go`'s descent comment that a reader of the report never sees, and it
makes the residual read as its own opposite. The residual says *a clone with no
working tree under a walked root is seen by nothing here*, which tells the
reader that HAVING a working tree under a walked root is what it takes to be
seen. A clone nested under another tree has exactly that and is seen by nothing
— the same sentence, the same misreading, a third class.

The `clone_roots:` half is the sharper one. The other two exclusions and the
nested case each cost one entry's worth of blindness; a root spelled as a
checkout costs everything beneath it, and the reader is told that root was
walked.

## MEASURED

2026-12-27, this box (Linux 7.2.15-1-omarchy, go1.27.3, git 2.56.0), four
clones in ONE walk of two roots, through `ReportHookWall`, with `capped=false`
and `unreadable=[]` asserted so a miss stays attributable:

| the clone's only working tree | found? |
|---|---|
| `<root>/outer/seat-1` — A CONTROL | yes |
| `<root>/outer/seat-1/vendor/inner` | no |
| the `clone_roots:` entry itself — A CONTROL | yes |
| `<that entry>/below/buried` | no |

Both controls were found by the same command in the same walk, and both misses
sit at a depth the walk reaches, so the misses are this exclusion and not the
depth, the cap or a broken plant. The rendered scope's only use of the words
"working tree" was the residual quoted above.

The probe that produced this reading was laurie's, written against HEAD and
green as written because it asserts the misses; the pins below invert its scope
half and keep its behaviour half as the control.

## The repair

One more clause in the sentence that already names the depth and the other two
exclusions (`reportUndeclared`, `hookfresh.go`), so it prints on the clean path
and in the finding footer both:

```
roots …, depth 3, not entering a dot-prefixed directory entry, not following a
symlink to a directory, and stopping the descent at a working tree — so a clone
whose own working tree is inside another clone's working tree, or under a root
that is itself a checkout, is not reached
```

The consequence is spelled out and not left to the reader, because the stop on
its own does not say what it costs: "the descent stops at a working tree" and
"this root was walked" are both true of a `clone_roots:` checkout, and only the
second of them is what a reader acts on.

Behaviour is unchanged and was never wrong. Whether the walk SHOULD descend past
a working tree is a behaviour question and this was not it; what was wrong is
only that the report claimed a scope it does not have.

Three pins, in arm 2's `clonescan_qa_test.go`:

- `TestCloneScanCleanLineNamesItsRootsItsDepthAndItsBlindSpot` gains the clause
  and its consequence, beside the other two exclusions — unconditional, like the
  depth.
- `TestCloneScanMissesATreeBehindAnExcludedEntryAndItsScopeSaysWhichOnes` gains
  a third miss on the FINDING path, nested inside the control's own working
  tree. That is as tight as this class gets: the one row the report prints is
  the reason the row below it is absent.
- `TestCloneScanARootThatIsAWorkingTreeCostsItsSubtreeAndTheScopeSaysSo` is new,
  for the `clone_roots:`-is-a-checkout half, which could not be a fourth clone
  in the fixture above — its control is a second found repo, and that fixture's
  attributability rests on the found set being exactly one. It asserts that the
  roots line DOES report the root as walked, which is the claim the new clause
  has to qualify; without that assertion the pin measures nothing.

All three were run red against the unrepaired `hookfresh.go` and green with it,
in that order, 2026-12-27.

Every phrase these pins assert carries a space, which is vtkv6's caution one
step further: every `t.TempDir` path in the report is built from the test name,
a path cannot hold a space, and so a space in the asserted phrase is what makes
a spurious match impossible rather than merely unlikely.
