# labelsWith's write-through pin reads the backing array, because that is the only place the damage lands (ranger-base-g4l0h)

2026-12-28. A one-line fix to one assertion in
`internal/posse/repolabelfilers_test.go`, found by ranger-base-24j23's verify
of ranger-base-1kklf (commit e10dd6e6, which added `labelsWith` and this test
in the same landing). Production behaviour is unchanged and was never wrong:
the finding is in the PIN.

## What could not fail

`labelsWith` copies its `base` rather than appending onto it, so a caller who
kept the slice it handed in does not get its tail written through. The test
asserted that, and could not:

    kept := make([]string, 1, 4)
    kept[0] = CIRedLabel.String()
    labelsWith(kept, "posse")
    if len(kept) != 1 || kept[0] != CIRedLabel.String() {
        t.Errorf("labelsWith wrote through its caller's slice: %q", kept)
    }

A slice header is passed by VALUE, so no callee can change the caller's `len`;
and an append-through writes the new element at index 1, outside `kept[0:1]`,
so `kept[0]` is never the element overwritten. Both halves of the condition
are things the defect provably cannot touch. The fixture was the one part that
was already right — `make([]string, 1, 4)` has exactly the spare capacity a
write-through needs, and without it `append` reallocates and there is nothing
to observe at all.

## The reading that does fail

`kept[:cap(kept)]`, either side of the call, which is the whole backing array:

    before := strings.Join(kept[:cap(kept)], "|")
    labelsWith(kept, "posse")
    if after := strings.Join(kept[:cap(kept)], "|"); after != before { ... }

The len/element-0 pair is kept beside it. It still cannot red, and it is not
there to: it is what a caller actually reads back, so it says what the promise
is to someone reading the test.

## MEASURED

2026-12-28, this box, linux/amd64, go1.26.10. Mutant: `labelroute.go`'s
`out := append([]string(nil), base...)` → `out := base`.

| reading | at HEAD | under the mutant |
|---|---|---|
| len / element-0 (what shipped) | ok | **ok** — the finding |
| `kept[:cap(kept)]` (what landed here) | ok | FAIL: `"ci-red\|\|\|" -> "ci-red\|posse\|\|"` |

ranger-base-24j23 ran the same mutant across internal/posse arms 1, 2 and 3:
fail count 0. The other four mutants of that battery each red their own pin
(Scope's routed-label filter → 4 reds; `RepoLabel`'s `-repo` arm → 3;
`repoRootOfTree` → 1; `labelsWith`'s dedupe → 2), so the battery was aimed
correctly and this was the one survivor.

## Why it was worth a bead

Nothing is miscoloured in production today: all ten call sites pass
`labelsOf(...)`, which returns `make([]string, 0, len(rs))` filled to
`len == cap`, so `append` reallocates every time and there is no write-through
to see. The guard exists for the NEXT caller — one that hands in a slice it
kept, with room to spare — and it was not standing, while reading green. A pin
that is wrong about what it measures is live (ADR 0006 §6), and it costs
whoever trusts it next.
