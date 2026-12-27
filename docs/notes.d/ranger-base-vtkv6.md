# A coverage claim whose scope omitted the two things it skips in silence

ranger-base-vtkv6, 2026-12-26, from ranger-base-vupud's verify of four closes.
ranger-base-stb15 built the arm that can disagree with `beads_visibility:` —
the walk over the search roots that finds clones nobody declared — and its
DONE WHEN clause 2 was that "whatever is built says out loud which repos it can
and cannot see". The printed scope does say a great deal: its roots and where
each came from, its depth, a root it could not open, a directory below one it
could not read, the entry cap, and the residual that a clone with no working
tree under a walked root is seen by nothing. Nothing wrong with any of it.

What it did not say is that the walk declines to enter two classes of directory
entry, both deliberately:

- a dot-prefixed entry is skipped (`strings.HasPrefix(e.Name(), ".")`)
- a symlink to a directory is not followed (the `e.IsDir()` dirent test, which
  is false for a link, so a root that links back into itself or into another
  root cannot make this walk the one thing on the box that loops)

Both were stated only in `clonescan.go`'s descent comment, which a reader of
the report never sees. That is worse than silence, because the residual then
reads as its own opposite: it tells the reader that having a working tree under
a walked root is what it takes to be seen.

## MEASURED

2026-12-26, this box, go1.26.x, three clones in ONE walk of one root, through
`ReportHookWall` (the pin is
`TestCloneScanMissesATreeBehindAnExcludedEntryAndItsScopeSaysWhichOnes`, arm 2):

| the clone's only working tree | found? |
|---|---|
| `<root>/.scratch/<repo>/seat-1` | no |
| `<root>/linked/<repo>/seat-1`, `linked` → a directory elsewhere | no |
| `<root>/<repo>/seat-1` — THE CONTROL | yes |

`undeclared repos found: [the control]`, entries=2, capped=false,
unreadable=[]. Both misses sit at depth 3, which the walk reaches, and the
control proves the walk and the fixture were working in the same window — so
the misses are these two exclusions and not the depth, the cap or a broken
plant. The rendered scope line named neither exclusion.

A caution for anyone re-measuring it: name the test with neither word in it.
The first run of this fixture was named `…DotAndSymlink…`, and every
`t.TempDir` path in the report is built from the test name, which read as four
matches for assertions that search the rendered scope.

## The repair

One clause in the sentence that already names the depth
(`reportUndeclared`, `hookfresh.go`), so it prints on the clean path and in the
finding footer both: `roots …, depth 3, not entering a dot-prefixed directory
entry and not following a symlink to a directory`. The behaviour is unchanged
and was never wrong — a scan that follows links is a scan that can loop, and
`.git`, `.cache` and `.config` are not where crew worktrees live. What was
missing was the reader's half.

The pin is in two places for a reason: the clean line's own arm asserts the
clause (it is unconditional, like the depth), and the new arm asserts it on the
FINDING path, where a reader of a real box arrives, with the three-clone
fixture above behind it.

## Not closed here

Two further findings on this bead are in another repository and nothing about
them is said in this tree — see ranger-base-vtkv6. Both are of the same class
as this one: an arm that is shipped, correct, and witnessed by nothing.

## The method, which is ranger-base-vupud's and worth keeping

Take the close's own list of the surfaces it shipped, and run ONE deletion
mutant per surface, alone — not the close's battery re-run, which pairs each
arm with the defect that arm reads and so only ever answers "is this arm
necessary". The question that pays is "is this arm WITNESSED", and the answer
arrives as silence.
