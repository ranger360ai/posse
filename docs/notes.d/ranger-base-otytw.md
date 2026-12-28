# ranger-base-otytw — two pin-coverage gaps from the ranger-base-bykfz verify

2026-12-27

Both gaps were found by trying to falsify a CLEAN verify: bykfz covered four
closes (ranger-base-1mp0i, -dckz1, -a42aa, -lv014), all four correct, and
graded two of them with a planted mutant that compiled and survived. This bead
is the two guards those mutants went past.

## Finding 1 — the retired claim about `state/`

> **Superseded in part by `ranger-base-ldpxm`** (2026-12-28). The guard and its
> door are unchanged; the MECHANISM below — "it bans no word", the clause walk
> and the retirement markers — is retired. A re-assertion carrying an unrelated
> `not` in the same sentence went past it, and no adjacency window can both
> admit the live sites and refuse that mutant. The pin is a ban over shipped
> `.go` with a three-row priced register now; see
> `docs/notes.d/ranger-base-ldpxm.md`. Mutant C's verdict in the table below
> inverts under it, by design.

`ranger-base-6akzw` (2026-11-11) took posse's state dir out of
`SeatbeltWritable` and left four shipped comments describing the grant. They
were found by hand 46 days later and corrected in two beads —
`ranger-base-4zwz8` for ADR 0015 §2, `ranger-base-dckz1` for the code — and
nothing guarded the result. bykfz's mutant put `backup.go`'s exact pre-fix
sentence back; `go build ./...` exited 0 and `doc-check`, `identity-check`,
`ops-check` and `crew-check` were all green.

The guard is
`internal/posse/verify_otytw_qa_test.go`'s
`TestQANoCodeCommentCallsPosseStateDirSessionWritable`, in `$(QA_DOC_PINS)`
beside the sibling whose shape it copies
(`TestQANoCodeStringCallsTheDarwinCredentialsFileAStaleLeftover`).

**It bans no word, and that is the difference from the sibling.** "stale
leftover" is dead everywhere; `session-writable` is not. Three shipped sources
carry it today and all three DENY it of `state/` (`backup.go:96`,
`promote.go:24`, `promote.go:438`), and outside the code it is a true word
about other things — ADR 0023 says the L3 probe execs session-writable files,
ADR 0038 that a redirected `commondir` points at a session-writable fake. So
the subject is the CLAIM, in two predicates: the hit's contiguous `//` block
names `state/`, and the clause leading up to the phrase carries no retirement
marker (`not`, `used to be`, `no longer` — and deliberately not `never`, which
is the commonest word in these files and which a re-assertion would carry by
accident).

MUTATION-GRADED, this box, 2026-12-27, tree restored with git after each
(`git status --porcelain` clean):

| mutant | `go build` | pin |
|---|---|---|
| A: `backup.go`'s pre-fix block back, correction dropped | exit 0 | RED, names `backup.go:93` and quotes the clause |
| B: the dead sentence inserted, correction kept | exit 0 | RED, same line, same clause |
| C: the claim in a block that never names `state/` | — | green, correctly: that is the adjective's true use |
| D: the needle misspelled `session_writable` | — | RED on the witness arm |

Mutant A is why the witness is the BARE SUBJECT and not dckz1's corrected
wording. The first draft witnessed on `"Not session-writable"`, which lives in
the same comment as the claim it witnesses — so a wholly reverted comment red
the witness and the hit at that line was never named. The witness now asks
only whether the needle matches this tree's bytes at all, which is what a
witness is for, and mutant A reds on the claim.

## Finding 2 — the GOCACHE pin that nothing read

`ranger-base-a42aa` fenced internal/treepins' cache root and put a GOCACHE pin
ahead of it, because `go` resolves GOCACHE as `$GOCACHE`, else
`os.UserCacheDir()/go-build`, which on linux IS `$XDG_CACHE_HOME` — so the
fence hands every `go build`, `go run` and `scripts/gotest.sh` child in that
package a COLD build cache unless the real one is pinned first. No test said
so. `ranger-base-ihco9` and `ranger-base-bgmsy` each carry "keep the GOCACHE
pin ahead of it" in prose.

bykfz measured the gap by deleting the pin block (`go vet` clean, nothing red):

```
go test ./internal/treepins -run '^TestClaudeConfigDirIsFenced$'   0.443s -> 7.244s
make treepins-check                                                 38.0s -> 73.4s
```

The guard is `internal/treepins/gocachefence_qa_test.go`'s
`TestQAGoBuildCacheDoesNotFollowTheFencedCacheHome`, modelled on
`internal/posse/gocachetemphome_qa_test.go` (`ranger-base-6vvgs`) one package
and one variable over. **It reads the ENVIRONMENT, not the source**, which is
the whole of its strength: a source pin would hold a spelling — the
`exec.Command("go", "env", "GOCACHE")` statement and its position above the
`FenceCacheHome` call — and would go quiet the moment either was rewritten. The
property is that this binary's children get a warm cache, and the environment
is where that is true or false.

MUTATION-GRADED, same box and day, `git checkout --` after each:

| mutant | `go vet` | pin |
|---|---|---|
| A: the GOCACHE pin block deleted | clean | RED: "GOCACHE is unset, so `go` resolves it as … the fenced cache root" |
| B: the block moved BELOW the fence | clean | RED: "GOCACHE=… is inside this binary's fenced cache root" |

Mutant B is the reading the prose in ihco9 and bgmsy asked for and could not
enforce: the ask has to come before the fence, because the fence is what hides
the answer it is asking for.

It owes the Makefile no door — its subject is the binary's environment and not
the tree, so no rule derives it into the tree-wide class — and
`make treepins-check` runs it anyway (ADR 0098 D4).

## The sequencing the bead was filed for

A new tree-wide pin needs a Makefile door and bumps the live pin count in
`internal/treepins/treewidedoor_qa_test.go`, and `ranger-base-ihco9` was
editing that package when bykfz ran. Two beads writing that one numeral is
`ranger-base-lv014`'s own defect — byte-identical new content on both sides
auto-merges clean and undercounts — so the bead asked to be sequenced after
ihco9, and it was: ihco9 landed at 9312c0c0 before this started. One pin lands
in `$(QA_DOC_PINS)`, the count goes one hundred and sixty-nine -> one hundred
and seventy, and the doors stay at fourteen. Finding 2's pin is in neither,
which is why it moves no numeral.

## Not closed here

- `ranger-base-gszjx` — cmd/posse has the same fence with no GOCACHE pin, so
  its five `go build` shellouts pay the cold cache this bead's finding 2 is
  about. MEASURED 4.72-5.40s against 9.02-9.23s on one test, and 0.37s against
  6.88-6.98s on the bare build. A behaviour change in another package's
  TestMain plus a pin of its own, so filed rather than taken.
- `ranger-base-flxm1` — `internal/posse/cachefence.go` still says
  internal/treepins "has no cache fence at all". It has had one since a42aa and
  calls `FenceCacheHome` itself since ihco9. Finding 1's class, one claim over,
  and not one its needle can read.
