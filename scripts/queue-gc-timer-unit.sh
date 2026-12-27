#!/usr/bin/env bash
# queue-gc-timer-unit.sh — render the systemd user timer that keeps the
# store of record's git journal packed (ranger-base-vf2kc, from
# ranger-base-gmovs's own offer).
#
# Usage:
#       scripts/queue-gc-timer-unit.sh            print both units to stdout
#       scripts/queue-gc-timer-unit.sh --write    put them in the user unit dir
#       scripts/queue-gc-timer-unit.sh --interval 6h
#       scripts/queue-gc-timer-unit.sh --queue PATH    the repo to maintain
#       scripts/queue-gc-timer-unit.sh --name NAME     unit basename
#
# IT RENDERS AND IT NEVER ENABLES, which is `posse systemd`'s contract and
# ADR 0080 D5's rule, kept here for the reason reap-timer-unit.sh keeps it:
# enabling a unit is a change to a deployed system, so this prints the
# `systemctl --user` lines instead of running them. It is a shell script and
# not a `posse` verb for that script's reason too — `posse systemd` refuses
# unless the home says `autostart_via: systemd` and renders one unit per
# HOME, and this timer's subject is a REPOSITORY that every home on the box
# shares (ADR 0015 §4). One per store, not one per home.
#
# ─── WHY THERE IS A TIMER AT ALL ────────────────────────────────────────────
#
# `gc.auto` cannot be made to fire often enough on this store, and that is
# arithmetic rather than misconfiguration. git estimates the loose pile from
# ONE fanout directory — the decision is `count(.git/objects/17) >
# ceil(gc.auto/256)`, with no byte term in it anywhere — so on a store of few,
# huge objects every value from 1 to 256 gives the same threshold of 1, about
# 512 loose objects, and nothing lower exists to set. ranger-base-gmovs
# measured that decision in scratch repos and set `gc.auto=256`, which moved
# the firing point from ~6900 loose objects to ~512 and no further.
#
# What one snapshot commit costs, MEASURED 2026-12-27 on this box over the
# live store four hours after a repack: 68 loose objects, 17 of them the
# ~20 MB compressed journal blob, 340 MB in all — and 105 commits in the
# preceding 24 hours. So ~4.3 commits/h and ~85 MB/h of loose growth, and the
# permitted ceiling of ~512 objects is reached about 30 hours and 2.5 GB
# later. The pile CYCLES under `gc.auto` instead of sitting anywhere, which
# is what this timer is for.
#
# ─── WHY ONE HOUR ───────────────────────────────────────────────────────────
#
# Not from taste. MEASURED 2026-12-27, this box (linux 7.2.15, git 2.56.0, 16
# cores, 27 GB), over FULL COPIES of the live store drifted by ordinary
# commits, with the bounds below in force and peak RSS sampled across the
# whole process tree at 20 Hz. Hours are that drift priced at the 4.3
# commits/h above, and the first row is the only one whose store this harness
# packed first — the other two start from the live store as copied, which
# already carried 68 loose objects:
#
#   drift       loose   objects dir   a bundle then    this gc
#   ─────────   ─────   ───────────   ──────────────   ──────────────
#   ~1h            20         220 M   375 MB / 3.2s    393 MB / 3.3s
#   ~10h          172       1,001 M   810 MB / 13.8s   791 MB / 10.5s
#   ~24h          408         2.2 G   804 MB / 29.4s   821 MB / 21.9s
#
# After every one of those runs: 0 loose objects, and the next bundle 73-103
# MB in under half a second.
#
#   - AN HOUR IS THE CADENCE THAT WAS MEASURED TO HOLD BOTH BARS. At ~1h the
#     objects directory reads 220 MB and the worst bundle in the window costs
#     375 MB, against the 1 GB each bar was written to. By ~10h the directory
#     is 1,001 MB — the "well under 1 GB" bar is gone, and at the hour
#     ranger-base-gmovs's own arithmetic predicted it would go (~85 MB/h from
#     a 141 MB pack). The ~24h row is what the store reaches overnight
#     unattended, and it is the state the LAST daily backup met: 1.59 GB of
#     whole-tree RSS by the verifying bead's metric, over the bar.
#   - SIX HOURS IS NOT MEASURED HERE and this header does not price it. What
#     is measured is that the next cadence up from hourly that was read, ten
#     hours, fails. Read the gap as unknown rather than as either answer.
#   - AN HOURLY RUN DOES NOT HOLD THE BUNDLE AT ITS FLOOR, only under the
#     bar. 20 loose 20 MB blobs already cost a bundle 375 MB against the 73 MB
#     it pays on a packed store, so the floor belongs to the minutes after a
#     run and not to the hour. The bar is what this buys.
#   - THE RUN COSTS NOTHING THE BOX WAS NOT ALREADY PAYING. On each store the
#     gc's peak is within 5% of what a bundle over that same store costs, and
#     the daily backup takes that bundle whether anybody packs or not. The
#     figure that matters is the one this chain opened on: 7.8 GB.
#   - THE DUTY CYCLE IS 0.09%. 3.3s an hour, at Nice=10 and idle IO — and the
#     cheapest row of the three, because the work scales with the pile.
#
# Read the pack-size column of those runs as "it ends up packed" and not as a
# prediction: the drift appends to the journal, so its blobs delta better than
# real edits do, and successive runs kept finding a smaller pack (141 M, then
# 120 M, then 72 M) for that reason alone. The RSS and the wall are the
# figures that carry — they are set by the loose pile, which is real 20 MB
# blobs either way.
#
# ─── WHAT THE UNIT RUNS, AND WHAT IT COSTS IF IT COLLIDES ───────────────────
#
# One `git gc`, bounded by the same pair `gitArchivePackBounds()` puts on
# posse's bundle (internal/posse/githang.go): `pack.windowMemory=256m` and
# `pack.threads=2` are one budget and have to be read as one — windowMemory
# alone is PER-THREAD, so 256m against a default thread count is 4 GB on this
# box and 32 GB on a 128-core host. As `-c` on the one child, for githang.go's
# reason: posse does not own this repo's `.git/config` and neither does a
# script rendering a unit for it.
#
# It is `gc` and not `maintenance run --task=…`, which would never prune:
# writing the commit-graph is HALF of why this timer exists — the store of
# record failed `git fsck` for a day because a repack and a prune by hand left
# a graph layer naming 100 commits the object database no longer had
# (ranger-base-vf2kc, finding 1) — and `gc` is the verb that rewrites it. The
# arms above confirm it at every drift: `commit-graph verify` and `fsck
# --connectivity-only` both exit 0 afterwards, with the split chain replaced
# by a single `objects/info/commit-graph`. The prune half takes nothing a
# running `gc.auto=256` would not already take unprompted after any commit;
# the timer only makes it predictable, and the default two-week grace is left
# exactly as it is — never `--prune=now`.
#
# A gc that overlaps the daily backup's bundle is the one collision worth
# naming: git takes no shared lock between them, so the bundle can refuse on
# an object the gc moved under it. It costs an archive, which the backup's own
# verify catches and the next run replaces, and the window is a few seconds a
# day against a packed store. RandomizedDelaySec is what keeps it from being
# the SAME few seconds every day.
set -euo pipefail

self=$(basename "$0")
here=$(cd "$(dirname "$0")" && pwd)
repo=$(cd "$here/.." && pwd)

write=0 interval=1h name=posse-queue-gc queue=""
unitdir="${XDG_CONFIG_HOME:-$HOME/.config}/systemd/user"

die2() { echo "$self: $*" >&2; exit 2; }

while [ $# -gt 0 ]; do
  case "$1" in
    --write)    write=1; shift ;;
    --interval) interval="${2:?--interval needs a systemd time span}"; shift 2 ;;
    --queue)    queue="${2:?--queue needs a path}"; shift 2 ;;
    --name)     name="${2:?--name needs a unit basename}"; shift 2 ;;
    --unit-dir) unitdir="${2:?--unit-dir needs a directory}"; shift 2 ;;
    -h|--help)  awk 'NR>1 && /^#/ {sub(/^# ?/, ""); print; next} NR>1 {exit}' "$0"; exit 0 ;;
    *) die2 "unknown argument: $1" ;;
  esac
done

case "$name" in *[!a-zA-Z0-9_.-]*|'') die2 "unit basename '$name' is not a unit name" ;; esac
case "$interval" in *[!a-zA-Z0-9]*|'') die2 "--interval '$interval' is not a systemd time span" ;; esac

# THE STORE IS NAMED BY CONFIG AND READ FROM IT, never written here. A tracked
# file of this public tree does not carry an instance's live checkout path
# (ADR 0024 D2 check 3), and a unit pointed at the wrong repository by a
# hardcoded default would pack somebody else's. `queue_repo:` is the key ADR
# 0015 §4 already defines; this reads the home's own config for it, exactly as
# posse's `QueueRepo()` does, and refuses rather than guesses.
if [ -z "$queue" ]; then
  cfg="${RHQ_HOME:-}/config.yaml"
  [ -n "${RHQ_HOME:-}" ] || die2 "RHQ_HOME is unset and no --queue was given — name the store with --queue PATH"
  [ -r "$cfg" ] || die2 "$cfg is not readable — name the store with --queue PATH"
  queue=$(awk '/^queue_repo:[[:space:]]*/ { sub(/^queue_repo:[[:space:]]*/, ""); sub(/[[:space:]]*(#.*)?$/, ""); print; exit }' "$cfg")
  [ -n "$queue" ] || die2 "config queue_repo: is unset in $cfg — the store has not moved yet (ADR 0015 §4); name it with --queue PATH"
  case "$queue" in "~/"*) queue="$HOME/${queue#\~/}" ;; esac
fi

case "$queue" in /*) ;; *) die2 "--queue $queue is not absolute; systemd expands nothing" ;; esac
case "$queue" in *[[:space:]%]*) die2 "--queue $queue carries whitespace or a %, which systemd would re-read" ;; esac
[ -d "$queue/.git" ] || die2 "$queue is not a git checkout — queue_repo: must name one (ADR 0015 §4)"
queue=$(cd "$queue" && pwd)

# THE GIT THIS RESOLVES IS NOT THE ONE ON YOUR PATH. Inside a seat, `command
# -v git` answers the posse gate shim (ADR 0017), which is a per-seat wall and
# has no business in a unit that outlives the seat. So the lookup runs against
# the PATH the unit itself will carry, and the answer is asserted to be a real
# file outside any gates directory.
# bin before sbin, which is not cosmetic: on this box /usr/sbin is a symlink
# to bin, so an sbin-first lookup renders `/usr/sbin/git` into a unit that
# then depends on that symlink surviving a distribution's next merge.
unitpath=/usr/local/bin:/usr/bin:/bin:/usr/local/sbin:/usr/sbin:/sbin
gitbin=$(PATH="$unitpath" command -v git || true)
[ -n "$gitbin" ] || die2 "no git on $unitpath — a user unit reads no profile, so the unit needs an absolute one"
case "$gitbin" in */state/gates/*) die2 "resolved git is a gate shim ($gitbin) — a unit is not a seat" ;; esac
[ -x "$gitbin" ] || die2 "$gitbin is not executable"

# A SESSION WORKTREE IS NOT A PLACE TO RENDER A UNIT FROM — reap-timer-unit.sh's
# rule, and the reason is the same: the tree is retired once its bead closes.
# This unit names no path inside the checkout (its ExecStart is git and the
# store), so what a worktree render gets wrong is only Documentation=, but the
# refusal stays symmetrical with the other renderer rather than inviting a
# reader to work out which parts travel.
notes=""
case "$repo" in
  */.posse/worktrees/*) notes="$repo is a session worktree, which is retired once its bead closes. Re-render from the shared checkout before writing or enabling anything." ;;
esac
[ -n "$notes" ] && echo "$self: $notes" >&2
[ -n "$notes" ] && [ "$write" -eq 1 ] && die2 "refusing --write from a session worktree — re-render from the shared checkout"

# BOTH BODIES ARE READ WITH `read -r -d ''` AND NOT `$(cat <<EOF)`
# (ranger-base-fol4d, and the Makefile's verify-shell-syntax comment): prose
# inside a heredoc inside a COMMAND SUBSTITUTION is the shape that took every
# macos arm-1 CI job twice, because bash 3.2 scans a substitution for quotes
# before it knows a heredoc body is not code. `read` is a builtin and takes no
# substitution. The delimiter stays UNQUOTED because every path, interval and
# name below is expanded here on purpose; `|| true` because `-d ''` reads to a
# NUL that never comes, and this script is `set -euo pipefail`.
IFS= read -r -d '' service_body <<EOF || true
# posse: keep the store of record's git journal packed.
#
# RENDERED BY \`scripts/queue-gc-timer-unit.sh\` (ranger-base-vf2kc) — do not
# hand-edit: re-render it, so the paths keep tracking the checkout and the
# config. Whoever rendered this did NOT enable it; that is the operator's,
# and the render printed the systemctl lines.
#
# BLAST RADIUS, every ${interval}: \`git gc\` over ${queue}/.git/objects — it
# repacks the loose objects into the pack and prunes UNREACHABLE objects older
# than git's default two-week grace. It touches no ref, no working tree, no
# database and no projection; the journal's reachable history is unchanged,
# byte for byte, and \`gc.auto=256\` in that repo already permits git to do the
# same thing unprompted after any commit. The grace is left at its default on
# purpose — never \`--prune=now\`.
#
# WHY: the loose pile grows ~85 MB/h there and \`gc.auto\` cannot fire below
# ~512 objects on a store of 20 MB blobs, so without this the objects
# directory passes 1 GB about ten hours after a repack — MEASURED at 1,001 MB
# on a copy drifted that far — and the daily backup's bundle pays 0.8-1.6 GB
# of RSS for meeting it. The renderer's header has every reading.
#
# The memory bounds are the pair posse puts on its own bundle
# (gitArchivePackBounds, internal/posse/githang.go): 256m is PER-THREAD, so it
# is only a ceiling beside a thread count, and the two are one budget.
#
# The count-objects lines are the record: the journal gets the store's size
# either side of every run, which is the only place anybody will read it. Both
# carry a \`-\` prefix because they are INSTRUMENTATION — a failed read of the
# store's size must not be able to fail, or falsely pass, the maintenance
# itself. ExecStart is the verdict and the only verdict.
[Unit]
Description=posse: pack the store of record's git journal (ranger-base-vf2kc)
Documentation=file://$here/$self
# If the store moves, skip rather than fail every ${interval}.
ConditionPathIsDirectory=$queue/.git

[Service]
Type=oneshot
WorkingDirectory=$queue
# A user service inherits no profile and no shell PATH. One git child needs
# nothing of ours on it, so this carries the system directories and no seat's
# gates dir (ADR 0017 — those are per-seat walls and a unit is not a seat).
Environment=PATH=$unitpath
ExecStartPre=-$gitbin -C $queue count-objects -v
ExecStart=$gitbin -C $queue -c pack.windowMemory=256m -c pack.threads=2 gc --quiet
ExecStartPost=-$gitbin -C $queue count-objects -v
# Maintenance yields to everything: it is never the urgent process on this box.
Nice=10
IOSchedulingClass=idle
# No Restart=. A oneshot that fails has failed and the next one is one
# interval away. A gc that retries against a repo it just failed on is how one
# bad run becomes a bad hour.
EOF
service_body=${service_body%$'\n'}

IFS= read -r -d '' timer_body <<EOF || true
# posse: the timer for ${name}.service (ranger-base-vf2kc).
#
# RENDERED BY \`scripts/queue-gc-timer-unit.sh\` — re-render, do not hand-edit.
#
# WHY ${interval}: MEASURED over copies of the live store, a gc at ~1h of
# drift costs 3.3s and 393 MB of peak RSS and leaves the objects directory at
# 220 MB and the worst bundle in the window at 375 MB — both bars held. At
# ~10h the directory is 1,001 MB and the bundle pays 810 MB, and at ~24h it
# is 2.2 G. Hourly is the cadence that was read and held; the renderer's
# header has the table and says what it does not price.
#
# RandomizedDelaySec IS LOAD-BEARING, not politeness, and for two reasons.
# This box's homes dispatch at 5m and 3m, and an hour is a multiple of both,
# so a fixed hourly timer would fire on a dispatch tick every time. And a gc
# that overlaps the daily backup can cost that backup its bundle — the jitter
# is what stops it being the same seconds every day.
#
# No Persistent=: that key is for OnCalendar= timers. This one is monotonic,
# so after a suspend or a reboot OnBootSec= brings the first run and
# OnUnitActiveSec= takes over. There is no missed run to catch up, and a
# catch-up gc firing into a boot is the opposite of what this is for.
[Unit]
Description=posse: pack the store of record's git journal every ${interval} (ranger-base-vf2kc)

[Timer]
Unit=${name}.service
OnBootSec=15min
OnUnitActiveSec=${interval}
RandomizedDelaySec=5min
AccuracySec=1min

[Install]
WantedBy=timers.target
EOF
timer_body=${timer_body%$'\n'}

if [ "$write" -eq 0 ]; then
  echo "# ===== $unitdir/${name}.service"
  printf '%s\n' "$service_body"
  echo
  echo "# ===== $unitdir/${name}.timer"
  printf '%s\n' "$timer_body"
  echo
  echo "# ===== not written. \`$self --write\` puts both files there." >&2
fi

if [ "$write" -eq 1 ]; then
  mkdir -p "$unitdir"
  printf '%s\n' "$service_body" > "$unitdir/${name}.service"
  printf '%s\n' "$timer_body"   > "$unitdir/${name}.timer"
  echo "wrote $unitdir/${name}.service"
  echo "wrote $unitdir/${name}.timer"
fi

# Printed on BOTH paths, because the lines are the deliverable: a rendered
# unit nobody enables does nothing, and this script will not enable it.
cat <<EOF

this renders the unit and does NOT enable it — that is the operator's:

  # read the store first, and what the run would be judged by:
  $gitbin -C $queue count-objects -v
  $gitbin -C $queue commit-graph verify && echo 'commit-graph: clean'
  $gitbin -C $queue fsck --connectivity-only && echo 'fsck: clean'

  # then arm it:
  systemctl --user daemon-reload
  systemctl --user enable --now ${name}.timer
  systemctl --user list-timers ${name}.timer

  # and read the first run back — the journal carries count-objects either side:
  systemctl --user start ${name}.service
  journalctl --user -u ${name}.service -n 40 --no-pager

  # to stand it down again:
  systemctl --user disable --now ${name}.timer
EOF
