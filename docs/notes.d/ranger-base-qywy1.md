# The relaunch's unlink destroys the seat too, and a failed destroy refuses (ranger-base-qywy1)

2026-12-28. ADR 0080 D10 at its other caller. `reclaim` was not the only line
that unlinks a session record on proven death: `clearDeadMeta`
(`internal/posse/relaunch.go`) does it too, under the same launcher lock and
through the same predicate, on the relaunch path where the occupant's listing
does not hold the recorded seat. On a non-herdr occupant that was the same
leak one caller over, and it is closed the same way — `destroyBeforeClear`,
between the re-proof and the `os.Remove`, reusing ranger-base-43mxx's destroy
(`destroyRecordedSeat`), its occupant gate (`MuxCloseGone`) and its
gone-reading (`rexSessionGone`). No second mechanism and no second vocabulary.

Nothing here was measured against a server. The `409` and `--max-sessions`
numbers are ranger-base-43mxx's and are cited as theirs throughout; this is a
code read plus pins.

## 1. The path, and why the predicate is the subject

A relaunch's destructive half is `closeRecorded`, aimed by the record rather
than by the name. It asks one question of the occupant: does this listing hold
the workspace the record NAMES, under an identity this pass may call ours? On
a yes it closes that seat and unlinks the record. On a no — genuinely gone,
hidden behind a snapshot, held by a stranger, or unlistable — nothing is
closed by id and the record goes to `clearDeadMeta`, which proves death or
refuses.

A Rex seat whose block has closed is exactly that no. The session stays on the
server holding no terminal block, `RexMux.List()` drops it, and so:

| step | answer |
|---|---|
| `holdsRecorded` | false — the listing does not hold the recorded session id |
| `mustNotOrphan` → `idEvidence` → `seatEvidence` | dead: absent from a listing taken now, on an occupant whose ids are never reissued (ADR 0076 §5) |
| `clearDeadMeta`, before this bead | `os.Remove(metaPath)` — and nothing called `Close` on the recorded id |

So the record went and the session stayed, still counted toward the server's
`--max-sessions`, a cap shared by every posse home on that server (ADR 0080
D2). That is D10's leak verbatim, reached through the relaunch instead of
through the prune — which is why the amendment restates the rule as being
about the PREDICATE and not about `reclaim`: both callers prove death the same
way, so both owe the destroy.

The place is `reclaim`'s, for `reclaim`'s reason: inside the launcher lock,
after the re-proof, before the unlink. Destroy before the re-proof and the
evidence was read outside the lock; unlink first and nothing is left that
names the id to destroy with.

## 2. The decision this bead owned: a failed destroy REFUSES

D10 fixes the prune's answer — keep the file, warn, the next pass retries —
and that answer does not transfer. A prune HAS a next pass, and a spared file
is its ordinary currency (ADR 0011 §1). A relaunch has no next pass of its
own: it is mid-kill, with a recreate behind it, and the record is the only
thing that names the id.

The two available answers, and what each costs:

| answer | cost |
|---|---|
| proceed (unlink anyway) | the session is stranded with nothing left to address it by — this very leak, made PERMANENT by the one call that had the id in its hand. One `--max-sessions` slot, for the life of the server, with no record of itself anywhere |
| refuse (keep the record) | one retry. `posse relaunch <name>` is itself that retry, and it re-proves the same death and re-asks the same destroy |

Refusing. The keep and the refusal are the same act here, and the trade is one
`clearDeadMeta` already makes for a workspace that answers alive and
`keepRecipe` already makes for a record it may not blank: a retry against a
loss that cannot be undone. The refusal quotes the server's own words and
names the id, because the operator's next move is to look at that server.

That answer is in `destroyBeforeClear`'s doc comment, in ADR 0080 D10's
amendment, and pinned by
`TestQAAFailedDestroyRefusesTheRelaunchAndKeepsTheRecord`, which also carries
the control the claim needs: once the destroy lands, the record does go. A
relaunch that refused unconditionally would satisfy every other assertion in
that arm.

## 3. Two readings `reclaim` does not hand down

Both found by code read, both pinned.

**A record naming no workspace names no seat.** `keepRecipe` writes exactly
that record — workspace and pane blanked — so a recipe outlives a recreate
that failed on the far side of the kill, and `mustNotOrphan` lets it through
by design (a meta naming no workspace can orphan nothing). `reclaim` has its
own blank arm several lines before its destroy; `clearDeadMeta` had none, so
that record reached the destroy with no id and the occupant was asked to
destroy the empty string. On Rex that is harmless only by accident of one
server's error text: `session target "" not found` satisfies both halves of
`rexSessionGone`'s substring test and reads as gone. On an occupant that
spells its refusal otherwise the record would be KEPT — making the one record
whose whole purpose is to make `posse relaunch <name>` the retry the one
record a relaunch can never clear.

**The destroy is aimed by the record ON DISK**, re-read inside the lock, and
not by the copy `closeRecorded` came in holding. The unlink acts on the file;
the destroy must act on the same file, or a pass destroys one session and
unlinks the record of another. That is rangerhq-3a5t's shape one act later,
and it needs a write between the listing pass and the lock — which is why no
other arm here can see it, and why it has a pin of its own.

## 4. Pins and mutations

`internal/posse/relaunchdestroy_qa_test.go`, six arms: destroy before unlink
and under the lock, aimed by the record's `Seat`; aimed by the record on disk;
a failed destroy refusing, keeping the record, naming the server's own text,
retried by the next relaunch, with the landed-destroy control; only the
occupant's own gone answer read as destroyed, with every other refusal AND an
occupant that implements no `MuxCloseGone` read as a keep; a recipe with no
workspace cleared with nothing asked; herdr untouched, over the real herdr
occupant and its calls log.

No retry loop, unlike `reclaimdestroy_qa_test.go`'s `pruneUntil`. That loop
exists because the prune's answer to a contended launcher lock is to spare the
file; `clearDeadMeta` goes through `underLaunchLock`, which WAITS, so every
arm reaches the branch under test on its first and only call.

`internal/posse/relaunchaim_qa_test.go`:
`TestQAAnAbsentNonHerdrSeatIsNotClosedById` is renamed to
`...ByTheAimingQuestion`. Its old claim — this path closes nothing by id — is
what D10 reverses deliberately. The claim it was really making survives and is
now asserted: exactly one close, of the id the RECORD names, so the close
aimed off a listing that does not hold the recorded seat (rangerhq-9jk1) is
still never reached.

MEASURED 2026-12-28, this box (linux/amd64, go1.26.5), mutants planted in
`internal/posse/relaunch.go` and the seven pins run over arm 1:

| mutant | red |
|---|---|
| `clearDeadMeta` no longer calls `destroyBeforeClear` | 6 arms, the renamed aim pin among them |
| the empty-workspace arm removed | the recipe arm — the occupant is asked to destroy `""` |
| a failed destroy no longer refuses (the `why` swallowed) | the refusal arm and 2 of the gone-answer rows |
| the destroy aimed by the caller's in-hand copy | the ordering/lock arm and the on-disk aim arm |

The control run with the tree restored is green, and the restored diff is this
bead's additions only.

## Not closed here

Nothing.
