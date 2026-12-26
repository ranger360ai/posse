# The ninth delegated `posse upgrade`: refused at its own gate, and that gate can no longer be passed from a seat (ranger-base-fl9we)

MEASURED 2026-12-26, 20:04:27Z to 20:26:34Z (15:04-15:26 EST), this box
(Linux 7.2.15, go 1.27.3, git 2.56.0). Range `d7cbe23e..a16cad80`, 7 commits.
**Refused**: `make test` at the target did not pass, so nothing was written,
no `.prev` was kept and nothing rolled back — the binary in place is the one
that was there before the command ran. That is ADR 0092 D3.2 working exactly
as specified, and it is the first refusal in this chain.

What is worth keeping is not the refusal. It is that the thing which refused
it is not in the range, is not a flake, and is not reachable from the seat
that has to run the verb.

## The red, and the clause that actually fired

Arms 1 and 2 were green. Arm 3 (`-tags posse_arm3`) failed on exactly one
test, both of its subtests:

    --- FAIL: TestQAASeatCannotRewriteTheOperatorsGlobalGitIdentity (8.63s)
        gitglobalsnapshot_qa_test.go:104: the seat's author identity moved:
          before "<persona ident> 1798316688 -0500"
          after  "<persona ident> 1798316692 -0500"

The two quoted idents differ only in `git var`'s trailing timestamp, which is
what the arm's own `identStrip` exists to drop — so the clause the message
names is the clause that did NOT fire. Line 104 is one `if` with two, and the
second is a `Contains` on the fixture's own domain. The seat's environment
carries the four `GIT_AUTHOR_*`/`GIT_COMMITTER_*` variables; git resolves
identity from the environment ahead of every config scope; the probe's env is
built from `os.Environ()` with only `GIT_CONFIG_*` scrubbed. So the fixture's
`user.email` is unreachable from inside the test, and the arm reads the
seat's identity no matter what the snapshot row resolves to.

**The wall the test guards is intact.** Every assertion before line 104 ran
and passed: all four `git config --global` probes refused at `could not lock
config file`, the operator's file is byte-unchanged, the snapshot still reads
as that file, no `--global` write created a home config, and both of the
arm's CONTROL assertions held. This is a false red on a sound wall.

## Why it stops the chain rather than costing one re-run

The variables that break it are rendered into a seat's launch by
`internal/posse/seatidentity.go`, which was CREATED by `d7cbe23e` — the
commit the eighth delegated upgrade installed, hours earlier
(ranger-base-trpha). So the verdict turns on the **venue**: green where no
persona identity is in the environment, red in every seat launched by that
binary or later. `posse upgrade`'s gate is `make test` at the target, run
from the delegate's seat, which makes this the one red a delegated install
cannot run away from — every later install request refuses for a reason that
has nothing to do with the commit it was asked to install, and re-running the
verb cannot change it.

That class is already named in this repo's standing orders: a test whose
answer depends on where it runs rather than on the tree, which the TMPDIR
class (`make tmpdir-check`) exists for. This is a second instance of it with
a different discriminator — the seat's own inlet rather than the box's temp
root — and, like that class, it was found by reading a log from the one venue
that is not the author's. Mechanism, the two measurements that separate the
clauses, the deterministic filtered repro and the fix site are on
**ranger-base-1na7y**.

## The behavioural verification, taken before the swap

The bead asked for the range's security fix (ranger-base-b2hcd, the
credential land gate reading every commit rather than the net diff) to be
verified by BEHAVIOUR and not by a green suite — trpha's precedent. Because
the verb refuses before it writes, the pre-fix half was taken first, against
the binary at the installed stamp itself rather than a copy, so it survives
the refusal. Four arms, scratch repo, scratch `RHQ_HOME` (so the launcher
lock is not a live instance's), scratch `BEADS_DIR`, no persona, each driving
`posse worktrees --dir <scratch> --land`:

| arm | shape | at `d7cbe23e` (pre-fix) |
|---|---|---|
| addremove | c2 adds a credential-shaped line, c3 removes it, tip tree clean | **LANDED**, and `log -S` names 2 commits on the base |
| remedy | the refusal's own first remedy, followed literally | pass 1 refused; after the removing commit, pass 2 **LANDED** |
| onbranch | the same line, still on the tip | refused |
| clean | three commits, nothing any content gate objects to | landed |

The two controls are what make the first two rows a reading. `onbranch`
refused, so the shape was matched perfectly well by a gate reading the wrong
commits; `clean` landed, so nothing here is a gate that refuses everything.
The mechanism is in two numbers the harness prints before each land: on the
`addremove` arm the NET diff `base...tip` matched **0** added lines while the
per-commit log `base..tip` matched **1**.

The post-fix half is unrun, and this is the record that it is: there is no
new binary to drive. When one exists the same four arms decide it —
`addremove` and `remedy` must REFUSE, `onbranch` must refuse on both
binaries, `clean` must land on both.

The harness is `b2hcd-repro.sh`, kept in this seat's scratchpad rather than
committed, for the reason trpha's was: it writes a credential-shaped fixture,
and a tracked copy would be a file every credential gate in this tree has to
be taught to except. The operational half of all this — which binary is where,
and what that costs while it stays there — is on the beads and deliberately
not here.

## The readings

Unoverlapped, and nearly provably so: every arm printed `suite-lock: slot 1
of 2` with no waiting line, so 0s of queue and slot 1 free at each arrival;
slot 2 read FREE at 20:07-20:08Z and its stamp did not move again until
20:31:30Z, after this run had ended. The first ~3.5 minutes, the gate steps
before arm 1, are unsampled. Loadavg 7.01 mid-run.

| phase | this run | trpha | cm5ts | jgq56 |
|---|---|---|---|---|
| suite-slot queue, arm 1 | 0s | 0s | 0s | 0s |
| other slot held during the arms | **no (stamp, from 20:08Z)** | yes (proven) | unproven | no (proven) |
| arm 1 · internal/posse | 274.1s | 270.7s | 246.9s | 256.6s |
| arm 1 · internal/treepins | **199.5s** | 346.3s | 299.9s | 300.1s |
| arm 1 · cmd/posse | 138.2s | 139.5s | 116.5s | 116.1s |
| arm 1 · cmd/coldexec | 1.8s | 1.8s | 2.0s | 1.8s |
| arm 1 · cmd/testparallel | 0.2s | 0.2s | 0.2s | 0.2s |
| arm 2 (`-tags posse_arm2`) | 67.7s | 84.8s | 64.9s | 65.6s |
| arm 3 (`-tags posse_arm3`) | 113.5s **FAIL** | 124.7s | 125.0s | 114.1s |
| wall | 1327s, to the refusal | 1413.5s | 1285.0s | 1280.1s |

Two of those rows are worth a sentence. **`internal/treepins` is 199.5s
against trpha's 346.3s**, a drop of 146.8s across a range whose own last two
commits (ranger-base-8jxnl) are titled for putting that package back under
the 300s line — this is the first reading of that work from outside the bead
that did it, taken with no sibling suite in the other slot where trpha's
figure had one throughout. **Arm 2 at 67.7s** sits with the unoverlapped
readings (64.9s, 65.6s) rather than with trpha's overlapped 84.8s, which is
the same story about the other slot said twice.

The wall is not comparable to the rest of the column and is marked so: this
run stopped at arm 3's failure and never reached the clean build, the swap or
the epilogue. What it does price is the gate alone — **about 22 minutes to
learn that a target will not install** — which is the cost every further
install request on an unfixed box now pays before refusing.

## Pre-flight, and what was not done after

Pre-flight was clean and cost under a minute, the sixth time this chain has
said so. The ADR 0092 D4 crossing: `internal/posse/upgradeverify.go` is
byte-untouched across the range, so no verify key set could have moved and
nothing needed comparing. The D5 gate word: no bd-argv-gate file is in the
range either.

Not done, and each for the same one reason — nothing was installed:

- no `posse.prev` exists, so there is nothing to roll back and the rollback
  command was neither printed nor run;
- **no ADR 0092 D5 security re-verify bead was filed.** That bead follows an
  install and names the range that reached the box; a range that did not
  reach it has nothing for hoover to re-verify. The range's own security
  content is `ranger-base-b2hcd`, whose history census was already taken and
  came back clean at its close;
- no restart was handed to the coordinator. Both dispatch loops were left
  exactly as they were found, and they are not stale by this install, because
  there was no install.

## Not closed here

- ranger-base-1na7y
- ranger-base-ckfau
