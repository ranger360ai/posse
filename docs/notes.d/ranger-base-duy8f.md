# The eleventh delegated `posse upgrade`: the first one a live actor verified for me, and arm 2's first reading over 85s (ranger-base-duy8f)

Range `9f7bf897..b74a9a13`, 12 commits, exit 0, gate `unchanged`, installed and
standing at `0.5.3+b74a9a13`. 2026-12-26 by this box's clock; every timestamp
below is UTC, which is five hours ahead of it, so the readings read 12-27.
Launched 03:04:50Z, last line 03:28:30Z. Nothing rolled back;
`~/.local/bin/posse.prev` holds `9f7bf897`.

This install's subject was ADR 0102 — the freeze store and its two verbs
(ranger-base-miei8, `d3f4de32`) and the dispatch gate that honours them
(ranger-base-6moz5, `0104f17c`). The bead asked for `0104f17c` or later and the
pushed tip was four commits past it.

## The verification did not need a rig, because the shop used the verb

Every install in this chain has had to arrange its own "after" column — a
scratch `RHQ_HOME`, a planted repo, a filtered `-run`. This one did not. The
coordinator wrote three freezes 40 seconds after the verb's last line, and the
dispatch loops came back on the installed image four seconds after it, so the
whole slice was exercised by its real actor inside two minutes:

| step | reading | at |
|---|---|---|
| verbs absent before | `posse: unknown command: freeze`, neither verb in `posse --help` | pre-swap, against the installed binary |
| verbs present after | both in `posse --help`; bare `posse freeze` lists three freezes WITH per-label open-bead counts | 03:29 |
| store written | three `state/freeze/<label>.yaml`, each with `by:`/`at:`/`why:` | 03:29:10Z |
| loops on the new image | both pidfiles name pids started 03:28:34Z, `/proc/<pid>/exe` inode matches the installed binary | 03:28:34Z |
| the gate HOLDING, live | three `frozen: <n> bead(s) under <label> …` lines in a real fire pass, one line per label, one of them holding a bead | 03:31 |

The labels are not named here. A freeze label spells the scope it was armed
for, and that scope is a repository this public tree does not carry
(ranger-base-6moz5's fragment makes the same refusal); they are on the bead.

Two things that reading settles which a green suite does not. The count in the
bare listing is 6moz5's one-hop predicate, which ranger-base-miei8 deliberately
left as a hole in `FreezeListLines` — so the two slices are joined on the live
store and not only in a test. And the per-pass line's count is the beads THAT
PASS held, not the store's total: the listing read 4/33/7 at 03:29 and the fire
pass read 0/0/1 at 03:31, which is the gate reporting what it stopped rather
than what is in scope. Those are different numbers on purpose and a reader who
expects them to agree will file a bug.

Nothing here was arranged by this seat. No freeze was written, lifted or
touched from the install seat, and none needed to be.

## The verify step gained a row and was right not to care

`posse status` went 5 → 6 conditions across the swap, and the verb printed
`✓ nothing the binary renders is newly red — the install stands`. The new row
is G14 — a persona's memory paths that no commit holds — which
`upgradeConditionSource` classes `upgradeShopState`, "memory lands". Checked
the honest way rather than by reading the table: **`~/.local/bin/posse.prev
status` renders that same row**, so the condition is the shop's and not the
binary's, and the partition did its job. Counting rows would have called a
correct install a regression for the second install running (attempt ten's four
G12 rows were the first).

## Arm 2's first reading over 85s, and it is not this range's tests

| phase | this run | attempt ten | attempt nine | trpha | cm5ts |
|---|---|---|---|---|---|
| suite-slot queue, arm 1 | 0s | 0s | 0s | 0s | 0s |
| other slot held during the arms | **yes, from 03:18:10Z** | no | no | yes | unproven |
| arm 1 · internal/posse | 255.9s | 248.8s | 274.1s | 270.7s | 246.9s |
| arm 1 · internal/treepins | 124.6s | 120.5s | 199.5s | 346.3s | 299.9s |
| arm 1 · cmd/posse | 137.4s | 122.8s | 138.2s | 139.5s | 116.5s |
| arm 1 · cmd/coldexec | 1.8s | 1.8s | 1.8s | 1.8s | 2.0s |
| arm 1 · cmd/testparallel | 0.2s | 0.2s | 0.2s | 0.2s | 0.2s |
| arm 2 (`-tags posse_arm2`) | **116.3s** | 76.7s | 67.7s | 84.8s | 64.9s |
| arm 3 (`-tags posse_arm3`) | 122.0s | 120.6s | 113.5s **FAIL** | 124.7s | 125.0s |
| wall | 1420s | 1263.6s | 1327s | 1413.5s | 1285.0s |

Every other row is inside the band the chain already attributes to load, and
`internal/treepins` holds the 120s floor ranger-base-a3ntx put it at. Arm 2 is
the outlier: **116.3s against a 64.9-84.8s band over four prior installs**, the
first reading this chain has taken above 85s.

**It is not the range's own tests, and that was worth measuring rather than
assuming.** The range adds four arm-2 test files, two of them the freeze
slice's (`freeze_test.go`, `freezegate_test.go`, 863 lines between them) — the
obvious suspect, and wrong. Arm-2 test functions went 1240 → 1270, +2.4%, and
run FILTERED afterwards on a quieter box the freeze slice's own tests cost
**2.194s** and the clone-scan's **2.231s**. A +2.4% test count and ~2s of new
work do not make +40s.

What is left standing is the box: one sibling seat's `go test ./...` took slot
2 at 03:18:10Z and held it for the rest of the run, which covers arms 2 and 3
and the tail. That is more than the +8s trpha measured for an overlapped arm 2,
so this does not settle to a number — it says the reading is contended and the
arm-2 band should not be re-quoted from it. The right next reading is arm 2
alone on a quiet box, which costs 2 minutes and nobody has taken.

## Slots: proven both ways, by stamp and by arrival

All three arms printed `suite-lock: slot 1 of 2` with no waiting line, so slot
1 was free at every arrival and the queue cost 0s — a held slot 1 would have
sent the next arm to slot 2 (ranger-base-jgq56's reading). Slot 2's stamp sat
at `02:29:49Z` from a seat that had finished before the launch and was next
written at **03:18:10Z**, inside the window, which dates the contention to the
second instead of guessing at it. Slot 1's stamp was taken at 03:27:18Z by a
third seat, after the last arm released it and during the clean build, which
takes no slot.

## The pre-flight, now five arms and still under a minute

ranger-base-fl9we's refusal added the arm that actually bites — run the
venue-dependent test FILTERED at the target, in a throwaway detached worktree,
from the seat that will run the suite. It answered in 9.166s. The other four:
the D4 crossing (`upgradeverify.go` untouched in the range, so the verify key
set is identical both sides); the D5 gate word (the installed pair under
`~/.config/posse/gate` byte-identical by sha256 to the target's
`scripts/bd-argv-gate.{sh,py}`, and neither touched in the range) which
predicted `unchanged` and got it, the **seventh** consecutive `unchanged` and
D5's other three words still never seen in anger; the G12 prediction, which this
time was *no* install-hooks ask and was right — the two gate-area commits in the
range touch only `internal/posse/hookfresh.go`, the reporting file, and
`githookparity.go`, `wallrenderer.go` and `internal/rhq/` are untouched, so the
four repos' hook copies still match the render and `verify-hook-freshness` read
`fresh — 4 repo(s)`; and the slot stamps.

That is ranger-base-lznlx's rule ("predict the gain off the RENDER, not off the
reporting file") used in the negative direction for the first time, and it held.

## A gate gap this install did not cause and did not fix

The restarted loop's preamble reports one working-tree-carrying repository
outside `config beads_visibility:` holding no L3 wall of ours at all. It is
**pre-existing** — the same line has been written 8 times in this log, well
before this range — and the two commits in the range that touch that report
changed its denominator and its printed scope, not its verdict. Neither route
installs into a repo nothing declares, and both remedies (declare it, or run
`posse gates install-hooks` against it) are the operator's under guardrail 5.
Filed for them rather than described here, because the repository is not this
one: see ranger-base-kgtfe.
