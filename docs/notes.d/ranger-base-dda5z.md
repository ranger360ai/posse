## The memo pins read the production call now, not a memo the test made (ranger-base-dda5z)

[ranger-base-sspjk](ranger-base-sspjk.md) memoised four render loops that were
re-resolving fixed lists inside nested loops, and pinned the saving with six
arms in `internal/posse/sealresolve_qa_test.go`. The fix is real — the answers
are unchanged and arm 1's wall moved as it measured. What the pins could not
see is the one line each loop's memo comes from.

Every arm built a `pathMemo` ITSELF, handed it to the `*With` variant, and
read `asks`/`resolves` off its own object. The production wrapper —
`bwrapPinned`, `bwrapGrantMounts`, `bwrapCarvePins`, `renameSeal`, each of
them `xWith(newPathMemo(), …)` and nothing else — was checked only through
`reflect.DeepEqual` of its ANSWER. A memo is REQUIRED not to change the
answer, so that assertion passes for a wrapper handed `nil`, by design.

MEASURED 2026-12-28 (linux, at `a0dfefd0` = main), each mutant confirmed
present in the file before the verdict was read: reverting
`bwrapPinned`, `bwrapGrantMounts` or `bwrapCarvePins` to pass `nil`, and
reverting `bwrapIsMountDstMemo`'s body to `absResolve(d) == absResolve(c)` —
verbatim the defect sspjk's own comment names — left **all six arms green**.
The package-level testlog backstop reached none of them either: it reads
776,092 os calls against a 2,000,000 ceiling, and the worst of the four gets
to 1,018,486. One call site, `renameSeal`, was caught, by the backstop alone
and by accident: the test it re-execs happens to exercise that path.

### What landed

`pathCensus` in `internal/posse/seatbelt.go`, beside `pathMemo`: two
package-level atomics the PRODUCTION path increments — `asks` in
`(*pathMemo).resolve`, `reads` in `absResolve` — plus a prefix a pin
registers for the window of one call.

This is [ranger-base-aji0d](ranger-base-aji0d.md)'s shape, landed in the same
window and the one memo-adjacent pin that never had this hole:
`gatesPathAsked`/`gatesPathWalked` are package-level, so its pin observes the
real call path and its equivalent mutant IS caught. A counter the production
wrapper increments, rather than one the test owns, is the whole difference.

**Scoped by prefix, because arm 1 runs parallel.** `absResolve` is called from
nearly everything in this package, so a bare delta around one call would count
sibling tests' reads as this call's. The census counts only paths at or under
the root its pin registered, each arm registering a root nothing else in the
package names; both halves are filtered identically, so the RATIO the arms
assert is unchanged by what the filter drops (the components above the root:
`/`, and a temp root's own ancestors). Mutant 8 below is what that is worth.

**Two bounds per arm, for sspjk's reason and against both reverts.** A nil
memo resolves every question, so `reads` rises to meet `asks`; a call site put
back to a bare `absResolve` stops asking at all, so `asks` falls below the
fixture's floor while `reads` climbs past the paths the fixture can name.
Each bound is derived from the fixture (`srCensusBound`), so it cannot go
stale when the fixture moves, and the answer is pinned beside the counts.

**Cost on the production path: one relaxed atomic load** per `absResolve` and
per memo ask, against the `EvalSymlinks` walk it is counting. With no census
registered the load answers nil and nothing else runs. (aji0d pays two
unconditional adds on a path about to fork a process.)

### The verdicts

MEASURED 2026-12-28, this worktree, `go test -count=1` over the six old arms
and the five new ones, each mutant confirmed present before its verdict:

| # | mutant | before | after |
|---|---|---|---|
| 1 | `bwrapPinned` → `bwrapPinnedWith(nil, …)` | 6 green | reds `…PinnedProductionCall…`: 9 asks, 9 reads, bound 7 |
| 2 | `bwrapGrantMounts` → `…With(nil, …)` | 6 green | reds `…GrantMountsProductionCall…`: 15 asks, 15 reads, bound 3 |
| 3 | `bwrapCarvePins` → `…With(nil, …)` | 6 green | reds `…CarvePinsProductionCall…`: 2,712 asks, 2,712 reads, bound 16 |
| 4 | `bwrapIsMountDstMemo` → `absResolve(d) == absResolve(c)` | 6 green | reds the pinned AND carve arms: 120 asks, 2,593 reads |
| 5 | `renameSeal` → `renameSealWith(nil, …)` | backstop only | reds `…RenameSealProductionCall…`: 792 asks, 792 reads, bound 25 |

And three mutants of the INSTRUMENT, because a counter that counts nothing
reads as the cheapest answer there is — the same shape as the `resolves`-alone
hole sspjk's arms are two-sided for:

| # | mutant | verdict |
|---|---|---|
| 6 | the `reads` counter deleted from `absResolve` | reds the census arm alone: 5 asks, 0 reads, want 5 and 6 |
| 7 | the `asks` counter deleted from `resolve` | reds all three bwrap arms on the floor: 0 asks |
| 8 | the prefix filter dropped | reds the census arm's scope assertion and three arms' upper bounds — the sibling reads it exists to exclude: 6,083 asks where the fixture asks 2,712 |

### Not findings, measured and stated so nobody re-derives them

Carried from the verify bead, about [ranger-base-aji0d](ranger-base-aji0d.md)
and correct as built:

- `gatesPathSameStat` (gates.go) has five fields and each can be dropped
  individually with all three of its pins green. They are deliberately
  redundant for the repoint case, and 0 inode re-use was measured in 500
  remove-and-recreate cycles, so this venue cannot fixture a SameFile-only
  miss.
- its missing-element arm can be dropped with no pin red AND no behaviour
  change: `os.SameFile` is a type assertion, so a nil `FileInfo` returns false
  rather than panicking. An optimization, not a correctness guard, so it is
  correctly unpinned.

### Residual

The census is per-call-site and reaches what a pin calls. A production call
site that nothing in this file calls directly is still covered only by the
backstop's 2.6x margin — and widening that margin is the wrong fix, since the
margin is what makes it stable.

**Corrected 2026-12-29 (ranger-base-2yjcn): for the two sites this close
missed, "the backstop's 2.6x margin" was no coverage at all.** The grep this
close should have run — `grep -rn 'newPathMemo()' --include='*.go' internal
cmd | grep -v _test.go` — names SIX production call sites. The five arms this
close landed reach four of them (`bwrapPinned`, `bwrapGrantMounts`,
`bwrapCarvePins`, `renameSeal`, with `bwrapIsMountDstMemo` covered as a fifth
revert inside the carve arm), leaving `bwrapRefuseUnpinnedSource` and
`bwrapRefuseUnpinnedDst` unreached — each the same shape as finding 3 here
(one memo hoisted outside a loop that calls `bwrapPinnedWith` per mount), and
both on `BwrapArgs`' own path. MEASURED 2026-12-29, same box, both reverted
to `var pm *pathMemo`: every Wall/Pinned/Unpinned/Loose pin in the package
green, 37 of 37, arm 1 green, and the backstop reading 784,322 os calls
shipped against 784,322 mutant — the instrument does not move by one call, so
the margin never had these. Over a 30-mount render each is 1,050 asks / 31
reads shipped against 1,050 / 1,050 nil: 33.9x, a larger ratio than any site
this close did pin. Both have graded arms now
(`TestQAWallRefuseUnpinned{Source,Dst}ProductionCallSuppliesTheMemo`). The
residual as it stands is the shape and not the count: a site added tomorrow
is covered by nothing until an arm calls it, and the grep above is what finds
it.
