# ADR 0101 — A landing that adds a credential shape is refused in every repo, on both arms, with no allow list

*Status: accepted 2026-12-26 (ranger-base-26tcj, recording what
ranger-base-ydtaz shipped) · owner: architect · reuses ADR 0029's memory-landing
credential table; narrows the reach of ADR 0087's "check the first fast-forward
arm too" Alternative without reversing it*

## Context

A seat commit carrying a credential literal fast-forwarded onto this repo's
main with every landing gate green (ranger-base-w8f5j). Every gate in
`MergeSessionWork` judged which paths a branch touches or whether its tree
builds; none read a line of what it adds. ranger-base-ydtaz shipped the gate:
`credentialOnBranch` (internal/posse/credentialland.go), called beside
`constitutionOnBranch` above the arm split, refuses a branch whose
base...HEAD diff ADDS a line matching `memoryCredShapes` — the table and diff
reader ADR 0029's memory landing already uses. The refusal names the shape,
the file and the line, never the bytes, and hands the operator the `log -p`
that reads it and the `merge --ff-only` that lands it.

The mechanism is pinned (`credentialland_qa_test.go`, eight arms plus a
positive control). This record is the three choices it made that bind every
later bead, each of which went against a nearby precedent.

| reading (all from docs/notes.d/ranger-base-ydtaz.md unless marked) | value |
|---|---|
| author vs committer time of the incident commit 869413b5 | identical — the **unreplayed** fast-forward arm (re-read 2026-12-26 for this record) |
| main's last 300 commits on that arm | 50 (ydtaz); **51** re-read 2026-12-26 at e35c8e14 |
| main's last 600 commits the table would refuse | **3**, all planted test fixtures |
| tracked lines in the tree the table matches | 107 in 30 files |
| the same 600 with a bare `key` added to the table | 6 — the extra three are two comments and a config key name |
| gate cost, five-commit range, warm | 31ms, against ADR 0087's 13–16s |

All MEASURED on this box (Linux, git 2.56.0) on the dates named.

## Decision

**D1 — Launcher-wide, no opt-in.** The gate binds every repo posse lands, and
no repo can switch it off. ADR 0087 D1 took the opposite shape for the build
check — a repo opts in by shipping `scripts/posse-land-check`, because "posse
stays repo-agnostic". The two are not in conflict. "Does this tree build" has
a different answer in every repository, and only the repository can say what
the question even is. "Does this diff add a credential" has one answer
everywhere, and the launcher already asks it universally of persona memory
(ADR 0029, G14). Rule for the next gate: **a question whose answer depends on
the repo is opted into by the repo; a question with one answer in every repo
is the launcher's, unconditionally.**

**D2 — No allow list, as a standing refusal.** No path glob, no per-repo
exemptions file, no fixture marker the gate honours. A glob is a standing
statement about every future commit that touches that path, which nobody can
make (the argument of `scripts/silent-reverts.allow`'s header), and what it
would excuse unread is the gate's whole subject: a credential in a file
nobody re-read. The remedy for a false positive is the constitution gate's:
a human reads the named line and lands the branch by hand. At 3 in 600 that
is one hand-landing every few weeks, and the operator pays it. A test whose
subject is a credential shape composes its plant at run time so its source
matches nothing (the ydtaz pin's last arm asserts both halves). That is how
fixtures avoid the gate, and it costs the fixture author, not the gate.

**D3 — In `MergeSessionWork` above the arm split, not in ADR 0087's check.**
The incident landed through the unreplayed fast-forward arm, which ADR 0087
D2 never judges. About a sixth of landings take that arm. ADR 0087 rejected
checking that arm for the build check because the arm has no clean replay
tree: the session tree may be dirty, so a build would judge bytes that do not
land. A diff read between two commits needs no tree at all. So that
Alternative is still right about what it rejected — a *tree* check on the
first arm — and it does not cover a *commit-range* check, which belongs on
both arms. Rule: **a gate that reads commits runs above the split; a gate
that reads a tree runs where a clean tree exists.**

## Consequences

- Every repo posse lands gets the gate on its first landing after install,
  with no config and no warning. That includes repos whose test corpora
  carry credential-shaped fixtures; their first planted fixture is a refused
  landing the operator hand-lands. Accepted under D2.
- The table is shared with memory landing. Widening it (a bare `key`, say)
  changes both gates at once and doubles refusals on main's corpus for no
  measured true positive, so any change to `memoryCredShapes` is priced
  against both corpora first.
- The refusal text goes into a merge-back bead verbatim and is reprinted on
  every sweep pass, so it carries no bytes, no length and no digest of the
  value. Any field added to the refusal later is judged by that same route.
- A shape already on the base does not refuse (added lines only), so the
  gate never blocks on history; it cannot clean history either. That is
  rotation's job, not a landing gate's.

## Exit hatches

Each is one small change, named in ydtaz's close so a reversal needs no
redesign: **scope** is one conditional in front of the call; **an allow
list** is one file read from `t.Repo`; **placement** is moving one call. The
gate holds no state, so nothing is hostage if it is removed.

## Alternatives rejected

- **Scan inside `scripts/posse-land-check`** (what ydtaz prescribed). It
  misses the incident's own arm. The script also gets no base to diff
  against, a pre-existing literal would ride ADR 0087 D3's ratchet and stop
  the build arm judging anything, and the table would be written a second
  time in shell.
- **Opt-in per repo, on ADR 0087 D1's shape.** It is uniform with the one
  existing repo check, and it leaves exactly the repos nobody configured
  open. Those are the repos least looked at. The question does not vary by
  repo (D1), so the opt-in would buy nothing.
- **An allow list scoped tightly (sha lines, as silent-reverts.allow
  does).** A sha line is honest about one commit, but a landing that is
  refused has a sha nobody has reviewed yet. Writing it down is the hand
  review itself, done in a file instead of with `merge --ff-only`. That is
  a second remedy for the same act.
- **Whole-tree scan rather than added lines.** 107 hits today, so every
  landing is refused, forever.
- **A dedicated scanner (gitleaks-class) with its own rule set.** It is the
  clever one: better recall, entropy rules. But it is a new dependency on
  the landing path, a second table that disagrees with memory landing's, and
  more false positives in a test-fixture-heavy tree. With a 3-in-600 base
  rate, the binding cost is the hand-landing, not recall. Revisit if an
  escape is ever measured that the table missed.

## Lineage

| date | change | bead |
|---|---|---|
| 2026-12-26 | gate shipped | ranger-base-ydtaz |
| 2026-12-26 | decision recorded | ranger-base-26tcj |
