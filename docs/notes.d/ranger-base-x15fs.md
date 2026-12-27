# The twelfth delegated `posse upgrade`: the first range whose judge could not name one of its rows, and the pre-flight that settled it in four seconds (ranger-base-x15fs)

Range `b74a9a13..f999714e`, 47 commits, exit 0, gate `unchanged`, installed and
standing at `0.5.3+f999714e`. 2026-12-27, every timestamp below UTC. Launched
15:04:41Z, last line 15:33:50Z. Nothing rolled back; `~/.local/bin/posse.prev`
holds `b74a9a13`.

The install was pushed for one security fix — ranger-base-stxck, the landing
replay starting from the tip the gates read rather than a re-read tip — and
carried the rest of the 12-27 crew stack behind it.

## What was new: a row the judge could not name, and D4 rule 5 standing in the way

Every pre-flight in this chain starts with the D4 crossing, and the cheap form
of it is `git log <installed>..<target> -- internal/posse/upgradeverify.go`
reading empty. Here it read three commits, and the key sets said why: the
installed `b74a9a13` names `G1..G19`, the target `f999714e` names `G1..G20`.
G20 is ranger-base-pnclw's row — a home that does not match its `promoted.json`
manifest.

That is ranger-base-78k0w's shape exactly, and it is worth restating because
78k0w is the entry everyone reads and it describes a WORSE world than the one
this box is now in. 78k0w's rule was "a target that adds a `posse status` G-row
the installed table cannot name is classed binary-rendered by the unknown-code
rule and rolls back EVERY time". The judge is still the binary already
installed — the verb runs the old image throughout — so the unknown-code rule is
still what `upgradeCondSource` falls through to. What changed since 78k0w is D4
rule 5: for a row the judge's table cannot name, the verb now ASKS THE TARGET,
across the swap, with `posse upgrade --classes`, and excuses the row only on a
`shop` or an `install` answer.

So the question was not "does the installed table know G20" (it does not) but
"what does `f999714e` say G20 is". It says `binary`. `upgradeClassExcuses`
refuses that word by design — it is `upgradeClassWord`'s fail-closed default
read from the far side — so a G20 row GAINED across this swap would have rolled
a 29-minute install back, deterministically, and the rollback would have been
correct.

**The pre-flight answered it by measuring, not by reading the table.** Build the
target in a throwaway detached worktree and run ITS OWN `status` against the
live home — which is the same read the verb's after-step takes, just taken
early:

```
git -C ~/src/posse worktree add --detach -q <scratch> f999714e
cd <scratch> && go build -o <scratch>/posse-target ./cmd/posse   # 2.8s
<scratch>/posse-target status | grep -c G20                      # 0
```

Zero. Two further reads said why it could not be otherwise, and both are cheap
enough to type every time a range touches `upgradeverify.go`:

- G20's predicate is `VerifyPromoted().OK()` being false, and this home is
  ratified — which the live fleet already proves, since the row's whole content
  is that every dispatched launch is refused while it stands.
- `PromotedPaths` is byte-identical across the range (`agents`, `config.yaml`,
  `recipes`, `runtimes`, `skills` both sides), so the OTHER way pnclw's comment
  says G20 can fire — the ordinary upgrade order, a release that widens the
  promoted set, installed but not yet promoted — was not available either.

Post-install `posse status` reads `G20` zero times, which is the after column
for the same claim.

**The rule for the next one**: when `git log <installed>..<target> --
internal/posse/upgradeverify.go` is NOT empty, do not stop at comparing key
sets. Compare them, then ask the target what it classes the extra row, then
BUILD the target and ask whether the row fires on this box at all. The first two
are `git` and cost seconds; the third is a 3-second build and one `status`, and
it is the only one of the three that answers the question the rollback actually
turns on, because a row classed `binary` that never appears trips nothing.

## The verify, and the row that flickered

```
before: status 7 condition(s), 0 unreadable store(s) · gates 11 persona(s),
        36 not-held row(s), 0 non-zero exit(s) · render-probe 0
after:  status 7 condition(s), 0 unreadable store(s) · gates 11 persona(s),
        36 not-held row(s), 0 non-zero exit(s) · render-probe 0
✓ nothing the binary renders is newly red — the install stands
```

Minutes later `posse status` read **8** LANE rows against that 7: `G11` gone
(the install closed it), `G18` gained (the stale loops), and a carry-over row
saying the pulse feed has no listener.

ranger-base-duy8f's rule is the one that answers this, and it answered it in one
command: ask `posse.prev`, never the class table. `posse.prev` renders that same
sentence from the same code — the string is present in BOTH binaries and no
commit in the range touched it (`git log <range> -S` empty) — and two minutes
later both binaries read zero for it. A waiter came back. Shop state, by
measurement, and the third install running where counting rows would have called
a good install a regression.

## Verified by behaviour: the pin red pre-fix, green post-fix, controls both ways

The bead asked for the stxck pin red on the old and green on the new. Driven in
the pre-flight worktree, arm 2, three subjects:

| subject | at `f999714e` | under the deletion mutant |
|---|---|---|
| `TestQALandingTipTakesTheReplayStartingWhereTheGatesRead` (arm 13) | PASS | PASS |
| `TestQALandingTipRefusesAReplayOfCommitsNoGateRead` (arm 14) | PASS | **FAIL** |
| `TestMergeBlockedReasonsNeverPromiseTheBranch` (the `mergeBlockedCases` row) | PASS | **FAIL** |

The mutant is `replayStartRefusal` returning `""` outright, applied alone, which
`f999714e`'s own commit message states is the pre-fix reading byte for byte at
its one caller. The split is the one that message predicts: arm 14 reds and arm
13 does not. Mutant removed, `git diff` empty, both reds re-read green as the
control.

**One correction to that commit's account**, which matters only to whoever
mutates this next: it says both halves of the refusal census red, and
`TestQAEveryMergeRefusalSentenceHasACase` stayed GREEN under my mutant. That
census reads the SOURCE TEXT, and an early `return ""` leaves the sentence
sitting in the file below it. A mutant artefact and not a gap in the pin — but
it is the second time in this chain that a mutant aimed at a function has read
green against a census whose subject is the file, and the general shape is that
a source census cannot be killed by a behavioural mutant.

Paired on the two binaries, same box, same minute, which is what `posse.prev` is
for: the refusal sentence is present in `~/.local/bin/posse` and ABSENT from
`~/.local/bin/posse.prev`. Ancestry is the liveness claim behind that presence
reading, per standing orders — `f999714e` contains the fix, `b74a9a13` does
not — and pre-swap the function and its pin arms appeared zero times at
`b74a9a13`.

**What could not be driven, said rather than left to be found.** The end-to-end
window is not constructible by hand: reaching the refusal through
`MergeSessionWork` means moving the branch between two of the launcher's own git
calls inside the launcher lock, which pins a race's timing rather than the
sentence. The pin's own authors say that in as many words and drive the decision
by calling the function over real git objects — which is what ran. So: verified
by behaviour about the decision, with controls on both sides, and silence about
a drive nobody can build. That is ranger-base-trpha's "which one it could not"
rule applied to a fix where the answer is "the only one there is".

## The wall: the most contended reading in the chain, and not the tree's fault

1749s total, 242s of it slot queue, **1507s of the verb's own work** — against
attempt ten's 1263.6s and trpha's 1413.5s. The box was provably busy end to end,
which is the whole of the difference:

- Both slots held at launch, named in the verb's own waiting line (two sibling
  seats, since 15:03:30Z and 15:05:34Z).
- By the end both stamps had been RE-TAKEN inside the window, at 15:29:07Z and
  15:32:42Z, by two further seats. ranger-base-jgq56 reads the stamps to prove a
  run was ALONE; read the other way they prove it was not, which is
  ranger-base-trpha's use of them and the second time it has been needed.
- Arms 2 and 3 took slots with no waiting line, so the 242s is the first arm's
  alone.

| arm | package | this run | attempt nine, unoverlapped |
|---|---|---|---|
| 1 | `internal/posse` | 320.3s | 274.1s |
| 1 | `internal/treepins` | 183.6s | 199.5s |
| 1 | `cmd/posse` | 231.4s | 138.2s |
| 2 | `internal/posse` | 90.6s | 67.7s |
| 3 | `internal/posse` | 147.6s | 113.5s |

`cmd/posse` is the one that moved most, +67%, and it is not a package anything
in this range grew; `internal/treepins` went DOWN. **So none of these is a band
and none should be re-quoted as one.** Price the verb at the quiet-box ~21
minutes plus whatever the slots are doing, and read 29 minutes as what it costs
beside three other seats' suites — which is the direction jgq56 walked back once
already, and this reading walks it back further than trpha's +10% did.

## Hook wall, and the tail

`verify-hook-freshness` read `fresh — 4 repo(s) match this binary's render,
stamps agree with config`, before the run and in the verb's own epilogue. The
G12 prediction held in the negative direction for the second install running:
the range touches `githookparity.go` and `wallrenderer.go` in neither commit and
`internal/rhq` nowhere, and the one commit that touches `hookfresh.go` is the
reporting file ranger-base-lznlx's rule says does not predict a gain. No
`install-hooks` ask is owed off this install.

`~/src/posse` main moved to `bc1d907d` during the 29 minutes the suite ran, 4
commits past the installed tip, and it is PUSHED (both refs read `bc1d907d`,
checked after the install per ranger-base-elfzo's rule that the "N behind main"
reading compares against LOCAL main). `G11` is not red at 4, under
`launcher_behind_max: 16`, so there is no condition and no install bead was
filed: per ranger-base-jnf2z an install finishing a few commits behind is this
verb's own wake and not a fault.

## The second half, which is the coordinator's

Both dispatch loops are stale by exactly this install and neither restarted
itself — `~/homes/ranger` pid 113556 and, in the second instance's home, pid
113561, both started 03:28:34Z, both on the replaced inode, both running
`0.5.3+b74a9a13` against an installed `0.5.3+f999714e`. Restarting a live
dispatcher is the operator's or the coordinator's (guardrail 3, ADR 0092 D6),
and the verb prints that sentence itself rather than acting; the work prompt
asked for it and was refused on those grounds. The order, which is
ranger-base-rrgnc's measurement and not a preference: restart the loops, THEN
relaunch seats, then read the check on a seat whose launch header names
`f999714e`.

The second instance is named here by ROLE and not by its name, and that is a
publication rule and not a style choice: this tree is public and an instance
name that lives in instance config is not posse's to publish (ADR 0024 D1, and
AGENTS.md's "a finding in ANOTHER repository" bullet, which is why that bullet
names no list). Every install fragment in this chain lists both dispatch loops
in exactly this paragraph, so it is the one paragraph in an install write-up
where that rule bites. See ranger-base-75y85.

## Not closed here

- ranger-base-4zdza
- ranger-base-75y85
