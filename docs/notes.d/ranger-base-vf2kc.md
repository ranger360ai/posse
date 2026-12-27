# ranger-base-vf2kc — the integrity check a hand-run gc dropped, and the hour the store can go unpacked

Two findings from verifying ranger-base-gmovs's close. Both are about the
same thing from different ends: that close ran `git gc`'s steps by hand —
deliberately, to spell out the prune window — and a hand-run gc is a gc
missing a step and missing a cadence.

MEASURED 2026-12-27, linux 7.2.15, git 2.56.0, 16 cores, 27 GB. Every reading
below is from running the thing, and every arm that touched an object store
ran against a **full copy** and never a hardlink snapshot: the remedies
unlink, and a hardlink farm reaches the original.

## Finding 1: a repack and a prune by hand leave the store failing `git fsck`

A default `commit-graph write` indexes commits found in PACKFILES whether
they are reachable or not. So `repack -a -d` followed by `prune` — reachable
objects into a new pack, the rest unlinked — strands every graph entry for a
commit the prune took, and the store's own integrity check starts answering
errors:

```
git commit-graph verify        exit 1, 100 "Could not read <sha>"
git fsck --connectivity-only   exit 16, 100 errors
```

No data is lost by this and ordinary reads are clean — `rev-list`, `log`,
`bundle` and `count-objects` all answer normally, and the bundle still
"records a complete history". What is lost is the check: the next REAL
corruption is indistinguishable from the residue, and `fsck` is the command a
reader reaches for — two of this repo's own scripts print that advice in as
many words (`scripts/clean-build.sh`, `scripts/release-artifacts.sh`).

`git gc` would have rewritten the graph. The hand version is what dropped it.

**The remedy, 0.017s:**

```
git commit-graph write --reachable --split=replace
```

Verified on a full copy first and then on the store itself, both arms reading
the same: `commit-graph verify` exit 1 → 0, `fsck --connectivity-only` exit
16 → 0 with zero lines, a full `fsck` exit 0, the split chain collapsed from
two layers to one, and HEAD, every ref and the whole commit count identical
either side. Lossless, because the commits the graph was naming were pruned
on purpose and are unreachable.

Blast radius worth stating because it is the reason this one needed no
approval: the command rewrites `.git/objects/info/commit-graphs/` and nothing
else. It is a derived cache — no ref, no object, no working tree — and the
rollback is removing that directory, which git rebuilds on demand.

## Finding 2: both of the close's bars hold at the close and not an hour after

The bars were "the objects directory is well under 1 GB" and "the next
backup's bundle peaks under 1 GB RSS". They were met — 139 MB and 121 MB —
and three hours later they were not.

The cause is not configuration. `gc.auto` has **no byte term in it**: git
estimates the loose pile from one fanout directory, `count(.git/objects/17) >
ceil(gc.auto/256)`, so on a store of few huge objects every value from 1 to
256 gives the same threshold of 1 — about 512 loose objects — and there is
nothing lower to set. ranger-base-gmovs measured that and set `gc.auto=256`,
which moved the firing point from ~6900 objects to ~512 and could go no
further.

What that permits, MEASURED over the live store four hours after its repack:
68 loose objects, 17 of them the ~20 MB compressed journal blob, 340 MB in
all, and 105 commits in the preceding 24 hours. So ~4.3 commits/h and **~85
MB/h of loose growth**, and the permitted ceiling is reached about 30 hours
and 2.5 GB later. The pile cycles; it does not sit anywhere.

### What a gc costs, and why the cadence is an hour

Full copies of the store, drifted by ordinary path-limited commits, the
bundle argv the backup actually runs, posse's own pack bounds in force, peak
RSS sampled across the whole process tree at 20 Hz. The hours are that drift
priced at 4.3 commits/h, and only the first row's store was packed by the
harness before it drifted — the other two start from the live store as
copied, which already held 68 loose objects:

| drift | loose | objects dir | a bundle then | this gc | after |
|---|---|---|---|---|---|
| ~1h | 20 | 220 M | 375 MB / 3.2s | 393 MB / 3.3s | 0 loose, bundle 73 MB |
| ~10h | 172 | 1,001 M | 810 MB / 13.8s | 791 MB / 10.5s | 0 loose, bundle 103 MB |
| ~24h | 408 | 2.2 G | 804 MB / 29.4s | 821 MB / 21.9s | 0 loose, bundle 99 MB |

What falls out of that table, and none of it was a guess before it:

- **An hour holds both bars; ten hours holds neither comfortably.** At ~1h
  the objects directory reads 220 MB and the worst bundle in the window costs
  375 MB, against the 1 GB each bar was written to. By ~10h the directory is
  1,001 MB — and that is the hour ranger-base-gmovs's own arithmetic
  predicted it would cross, 85 MB/h from a 141 MB pack, so two methods agree.
  The ~24h row is the state an unattended overnight leaves for the daily
  backup, and the verifying bead measured that backup's own argv at 1.59 GB
  of whole-tree RSS there: over the bar.
- **Six hours is not measured and nothing here prices it.** The cadence
  between the first two rows is a gap, and the next one up that WAS read
  fails. Read it as unknown rather than as either answer.
- **Hourly buys the bar, not the floor.** 20 loose 20 MB blobs already cost a
  bundle 375 MB against the 73 MB it pays over a packed store, so the floor
  belongs to the minutes after a run and not to the hour.
- **The maintenance costs nothing the box was not already paying.** On each
  store the gc's peak is within 5% of what a bundle over that same store
  costs, and the daily backup takes that bundle whether anybody packs or not.
  Against the 7.8 GB this chain opened on, 393 MB an hour is not a cost — and
  the hourly row is the cheapest of the three, because the work scales with
  the pile.
- **`gc` writes the commit-graph, so finding 1's class cannot recur under
  it.** After every arm: `commit-graph verify` exit 0, `fsck
  --connectivity-only` exit 0, and the split chain replaced by a single
  `objects/info/commit-graph`.

Read the pack-size column as "it ends up packed" and not as a prediction. The
drift appends to the journal, so its blobs delta better than real edits do,
and successive runs kept finding a smaller pack (141 M, 120 M, 72 M) for that
reason alone. The RSS and the wall are the figures that carry: they are set
by the loose pile, which is real 20 MB blobs either way.

## What landed: a renderer, not a unit, and certainly not an enabled one

`scripts/queue-gc-timer-unit.sh` renders a systemd user timer that runs one
bounded `git gc` on the repo config `queue_repo:` names, and **never enables
it** — `posse systemd`'s contract and ADR 0080 D5's rule, the same shape
`scripts/reap-timer-unit.sh` uses for the /tmp reaper. Enabling a unit is a
change to a deployed system, so the render prints the `systemctl --user`
lines and stops. Both rendered units pass `systemd-analyze --user verify`
(exit 0, no warnings) and the rendered `ExecStart` was run through
`systemd-run --user` against a copy, which is what proves systemd hands
`-c pack.windowMemory=256m` to git as argv rather than re-reading it.

Why a script rather than a `posse` verb, and why this is not posse-side
maintenance code:

- `posse systemd` refuses unless the home says `autostart_via: systemd` and
  renders one unit per HOME. This timer's subject is a REPOSITORY that every
  home on the box shares (ADR 0015 §4) — one per store, not one per home.
- posse does not own that repo's `.git/config`, which is `githang.go`'s
  stated reason for putting the pack bounds on its own child as `-c` options;
  the same reasoning says a tool should not take over the cadence of a
  repository it was lent. The verb is `gc`, the decision to run it hourly is
  the operator's, and the renderer is how that decision costs one command
  instead of an afternoon.
- `git maintenance run --task=…` was the considered alternative and is
  rejected rather than measured: it never prunes, so it would leave finding
  1's own residue class in place, and it would write a multi-pack-index into
  a repository posse does not own. Its cost here is unmeasured and this note
  claims nothing about it.

The unit itself states its blast radius in the file — a `git gc` over the
store's objects, pruning UNREACHABLE objects past git's default two-week
grace, touching no ref, no working tree, no database and no projection, and
taking nothing a live `gc.auto=256` would not already take unprompted after
any commit. The grace stays at its default: never `--prune=now`. Its
`count-objects` lines carry a `-` prefix because instrumentation must not be
able to fail the maintenance it is reporting on.

## Not closed here

- ranger-base-y1hqm — the one decision this lane cannot take: whether the
  rendered timer gets enabled. Both options are priced on that bead, with the
  exact commands, the blast radius and what "verified" will mean. Declining it
  is a position and not a gap: the harm ranger-base-gmovs opened on is
  durably fixed by the pack bounds, and what option B accepts is the two bars,
  not the outage.
