#!/usr/bin/env bash
# test-times.sh — run a `go test` command and then say, in words, how long each
# package took and how much of its -timeout budget that was (ranger-base-7xla).
#
# Usage: scripts/test-times.sh <go test command...>    what `make test` runs
#        scripts/test-times.sh --self-test             prove the reporting works
#
# Environment:
#   SLOW_PACKAGE_SECONDS=300   the line above which a package is called slow
#   POSSE_TEST_SIGNAL_LOG=...  where the forensics of an outside signal go
#                              (default $TMPDIR/posse-test-signal.log)
#
# THIS SCRIPT DOES NOT OWN THE TIMEOUT. ranger-base-2ggb put `-timeout 25m` in
# the Makefile's `test` recipe and suitetimeout_qa_test.go pins it there — the
# flag stays on the recipe line, visible to that pin, and this script READS it
# out of the command it was handed to compute the budget column. There is one
# number and it lives where the pin can see it. If the command carries no
# -timeout at all, that is itself reported: it means go's default of ten
# minutes per package, which is the condition 2ggb closed.
#
# WHY IT EXISTS ANYWAY. 2ggb raised the ceiling; ranger-base-7xla is the other
# half of the same bead, the half its author flagged as a decision rather than
# a default: "raising the timeout hides the growth. A gate that prints the
# per-package seconds and warns above a threshold keeps the signal." The pin
# holds the FLAG, not the runtime. Nothing measured the runtime between runs,
# so internal/rhq could walk from 9 minutes to 24 with every gate green and the
# only notice being the day it trips.
#
# The numbers that make that concrete, all darwin 25.4.0 / go1.26, 2026-08-29,
# pooled across three sessions (docs/notes.d/ranger-base-2ggb.md has the table):
# internal/rhq standalone 484.6s / 509.6s / 510.0s / 549.3s / 623.2s, and
# 600.8s / 601.0s / 601.1s under `go test ./...` — the last three not
# assertions but the 10m default arriving as a timeout panic. Native
# linux/arm64 runs the same package in 112.3s.
#
# AND WHEN THE BUDGET DOES EXPIRE, SAY SO. A timeout is a panic plus a full
# goroutine dump, which is what a deadlock in product code looks like; through
# the house filter (`| grep -E '^(---|ok|FAIL)'`) it is a bare `FAIL … 601.010s`
# naming no test at all. Raising the ceiling to 25m makes that rarer, not
# legible. This prints a block that names the package, says the clock ran out,
# says plainly that it CANNOT tell a slow package from a real hang, and gives
# the one command that can.
#
# SLOW_PACKAGE_SECONDS (300) is a separate number with a separate job, and it
# is deliberately not derived from the timeout: raising one to quiet the other
# is how the growth gets hidden. Five minutes is the claim — a package that
# takes longer than that to test as one binary wants splitting, whatever the
# ceiling happens to be. internal/rhq is over the line today (462-623s) and is
# expected to warn on every darwin run until it is not. That is the number
# working, not a miscalibration of it.
#
# IT NEVER FAILS ON A WALL CLOCK. `go test`'s exit status is the one you get
# back, unchanged. A gate that goes red on elapsed time is the class tvmh and
# fsil were: a deterministic-looking red that is really the box's mood.
#
# AND THE OTHER ENVIRONMENTAL RED: THE DISK (ranger-base-krra). The clock is
# not the only thing this box runs out of. MEASURED 2026-08-29 on the machine
# that runs every session's suite: `make test` came back exit 2 with ~80 reds
# in internal/rhq, every one of them
#
#     --- FAIL: TestWatchPidRoundTrip (0.00s)
#         testing.go:1426: TempDir: mkdir /var/folders/.../TestWatchPid...:
#             no space left on device
#
# with 231Mi free, a 41G go build cache and 670 leaked Test* dirs going back
# two days. `t.TempDir()` calls `t.Fatal` on ENOSPC, so ONE full filesystem is
# reported ONCE PER TEST that wanted a temp dir: through the house filter
# (`grep -E '^(---|ok|FAIL)'`) it is a list of unrelated test names — worktree,
# watch, dispatch, merge — and reads exactly like a broken change. The word
# `disk` appears nowhere a reader looks first.
#
# So this script does for the disk what it already does for the clock, in the
# same two places and on the same terms:
#
#   BEFORE the packages run, one line saying how much room they have, because
#   the cheapest time to learn the box is full is before the ten minutes; and
#   AFTER a run whose log carries ENOSPC, a block that names the cause, so the
#   reader who is already staring at eighty red test names is told which of
#   them belong to the box.
#
# AND THE SAME RED IN THE OTHER ERRNO'S SPELLING (ranger-base-akk9f). The
# block above greps one literal, and this box produces another: MEASURED
# 2026-11-11 (linux 7.2.15, go1.27.3, both suite slots held by sibling seats),
# `make test` came back exit 2 with arm 1 green and arm 2 red on four
# unrelated tests, every red a write that said `disk quota exceeded`. Both
# halves of krra's answer were silent — the grep did not fire, and the DISK
# line had printed 5915 MB free, above its floor, because /tmp here is a 14G
# tmpfs mounted `usrquota` and a free-space number cannot see a quota. The
# quota is per UID and every seat runs as the same user, so it is one BOX-WIDE
# budget that concurrent suites spend together: a sibling seat reds your arm
# with writes you never made, and `df` reports a device with room throughout.
# So the block matches both spellings and says WHICH one fired, because the
# advice differs — ENOSPC sends the reader to `df`, where EDQUOT looks fine —
# and the DISK line now says its number is the device.
#
# It does not delete anything and it does not go red on free space. What to
# clear on a shared box is the operator's call — `go clean -cache` slows every
# concurrent session and deleting from /var/folders can take a live test's
# TempDir out from under it — and a floor is a guess about a box, which is the
# same class of red DISK and CLOCK are here to explain rather than to throw.
set -uo pipefail

# The box-wide suite queue (ranger-base-uvzjk). Sourced, not exec'd: the slot
# is an flock held on a file descriptor of THIS shell, so nothing new appears
# between this wrapper and `go test` — the pid this script prints below is
# still the one to kill, and the signal forensics still see the child they
# were written for.
#
# Guarded for the reason scripts/gotest.sh is: a wrapper that refuses to run
# because its QUEUE is missing is worse than one that runs unqueued and says
# so, and the loud failure for a genuinely missing file is
# `make verify-suite-lock`, a prerequisite of `make test`.
SUITE_LOCK_SIBLING=$(cd "$(dirname "$0")" && pwd)/suite-lock.sh
if [ -r "$SUITE_LOCK_SIBLING" ]; then
  . "$SUITE_LOCK_SIBLING"
else
  printf 'test-times: %s is missing — running unqueued (ranger-base-uvzjk)\n' "$SUITE_LOCK_SIBLING" >&2
  suite_lock_acquire() { :; }
  suite_lock_release() { :; }
  # The same guard one function further: without this stub a missing library
  # is an unbound function and a wrapper that will not run at all, which is
  # the one thing the queue's header promises it never becomes.
  suite_lock_argv() { SUITE_LOCK_ARGV=("$@"); }
fi

SLOW=${SLOW_PACKAGE_SECONDS:-300}

# The floor below which the DISK line becomes a warning. MEASURED, not picked:
# see the block above `disk_preflight`.
DISK_FLOOR_MB=${DISK_FLOOR_MB:-5120}

# The floor below which the free-INODE line becomes a warning. MEASURED, not
# picked: see the block above `free_inodes`.
DISK_FLOOR_INODES=${DISK_FLOOR_INODES:-65536}

# The floor below which the MEM line becomes a warning. MEASURED, not picked:
# see the block above `mem_preflight`.
MEM_FLOOR_MB=${MEM_FLOOR_MB:-4096}

warn() { printf 'test-times: %s\n' "$*" >&2; }

# to_seconds <go duration> — "25m" -> 1500. Only the forms a -timeout carries.
to_seconds() {
  case $1 in
    *h) printf '%s\n' "$(( ${1%h} * 3600 ))" ;;
    *m) printf '%s\n' "$(( ${1%m} * 60 ))" ;;
    *s) printf '%s\n' "${1%s}" ;;
    *)  return 1 ;;
  esac
}

# budget_of <command...> — the -timeout the command carries, in seconds, or
# empty when it carries none. Both spellings, one dash or two, because
# `-timeout=25m` and `--timeout 25m` are the same instruction to go.
budget_of() {
  local a flag next=0
  for a in "$@"; do
    if [ "$next" = 1 ]; then to_seconds "$a"; return; fi
    flag=${a#-}; flag=${flag#-}
    case $flag in
      timeout)    next=1 ;;
      timeout=*)  to_seconds "${flag#timeout=}"; return ;;
    esac
  done
  return 1
}

# ------------------------------------------------------------------- the disk
#
# THE FLOOR IS MEASURED, and the measurement is one run, so read it as a floor
# and not as a budget. A full green `go test -timeout 25m ./...` on this box
# (darwin 25.4.0, go1.26, 2026-08-29, `df -kP` sampled across the whole 830s
# run) took the filesystem behind TMPDIR from 35489 MB free to a low of
# 34586 MB: 903 MB CONSUMED BY ONE RUN, of which the build cache was +686 MB
# (5116 -> 5802 MB) and t.TempDir churn +77 MB. The box is shared and other
# sessions write the same volume, so 903 MB is an upper reading of one run,
# not a clean-room one.
#
# 5120 MB is that peak times ~5.7, and the multiplier is the two things one
# run does not measure: this box routinely has two or three sessions' suites
# running at once on the same volume, and a build cache that has just been
# cleared has to regrow this repo's working set (5.8 GB, measured above) —
# which is exactly the state a disk-pressure cleanup leaves behind, so the run
# after the cleanup is the one most likely to be short. Below 5120 MB, one run
# probably still fits and the ones around it may not.
#
# It is a WARNING and never a failure. A floor is a claim about a box, and this
# script's whole charter is that a red belonging to the box is the bug it
# exists to prevent, not one to introduce.

# avail_mb <path> — free megabytes on the filesystem holding <path>, or empty
# when df cannot say. `df -kP` and not `df -k`: the POSIX table is one line per
# filesystem (a long device name wraps onto its own line without it) with Avail
# in field 4 and the mount point last, on both darwin and linux, which the
# default tables are not.
avail_mb() {
  df -kP "$1" 2>/dev/null | awk 'NR==2 && NF>=4 && $4 ~ /^[0-9]+$/ { printf "%d\n", $4 / 1024 }'
}

# mount_of <path> — the mount point df attributes <path> to.
mount_of() {
  df -kP "$1" 2>/dev/null | awk 'NR==2 && NF>=2 { print $NF }'
}

# disk_line <path> <what lives there> — one DISK line. Returns 1 under the
# floor, so the caller can warn once for however many filesystems there were.
disk_line() {
  local path=$1 label=$2 mb mnt
  mb=$(avail_mb "$path")
  mnt=$(mount_of "$path")
  if [ -z "$mb" ]; then
    printf 'test-times: DISK: free space unreadable for %s (%s)\n' "$path" "$label"
    return 0
  fi
  printf 'test-times: DISK: %s MB free on %s — %s\n' "$mb" "${mnt:-?}" "$label"
  [ "$mb" -ge "$DISK_FLOOR_MB" ]
}

# ----------------------------------------------------------------- the inodes
#
# THE OTHER THING A FILESYSTEM RUNS OUT OF, and on this box it is the one that
# runs out first (ranger-base-vw1cp). /tmp here is a tmpfs mounted
# `nr_inodes=1048576`: a fixed table of one million inodes over 14 GB, which is
# one inode per 14 KB, and a suite's fixtures are nothing like that big.
# MEASURED 2026-11-11, at the moment four arm-2 tests red on writes: `df -i`
# said 1041640 of 1048576 inodes used — 100%, 6936 free — while `df -h` said
# 80% with 2.8G available. The byte reading is not WRONG, it is blind: this
# preflight printed it, above its floor, and the arm walked into a wall it had
# no column for. A second number is the whole of the fix, and it needs nothing
# new on the box: `df -iP` is already here, which is why it is a floor and not
# the quota probe ranger-base-akk9f left undone for want of a `quota` binary.
#
# THE FLOOR IS MEASURED, like the byte floor above, and what it measures is
# what one run NEEDS rather than what it leaves. MEASURED 2026-11-11 (linux
# 7.2.15, go1.27.3, loadavg 2-5, each arm run with TMPDIR pointed at a fresh
# empty dir so the count is of that run alone):
#
#     go test ./...                  (arm 1)   8567 peak,    20 left
#     go test -tags posse_arm2 ./internal/posse  12484 peak, 12205 left,  91.3s
#     go test -tags posse_arm3 ./internal/posse   2955 peak,     7 left, 109.0s
#
# — and the arms running one after another does not make a `make test` the
# largest of those. Nearly all of arm 2's reading is STILL THERE when it exits
# (310 `mktemp -d` directories the silent-revert pins leave behind at 697
# inodes a run, ranger-base-b27pn), so arm 3 starts on top of it: the high
# water mark of one full run is ~15200 inodes, not 12484, and ~12200 of them
# are still there when `make test` returns.
#
# 65536 is that times four, which is 2^16 and the same multiplier the byte
# floor argues for: two or three sessions' suites on this filesystem at once —
# and under the shared budget ranger-base-akk9f measured, their inodes come out
# of one table — plus the build cache's own regrowth where GOCACHE shares the
# filesystem, which here it does not and elsewhere it will. Below 65536 one
# `make test` probably still fits and the ones around it may not, which is the
# byte floor's sentence because it is the same claim about the same box.
#
# It is a WARNING and never a failure, for the byte floor's reason and not a
# weaker one: a floor is a claim about a box, and a red belonging to the box is
# the bug this script exists to prevent rather than to introduce. The bead
# asked for a failed preflight; this is what the script's charter allows, and
# the warning is the loud part.

# free_inodes <path> — free inodes on the filesystem holding <path>, or empty
# when there is no such reading to take.
#
# BY HEADER NAME, because the column order is not portable and the wrong column
# is a plausible wrong number. On linux the `-i` table is
# Inodes/IUsed/IFree/IUse%/mount and IFree is field 4; on darwin `-i` APPENDS
# iused/ifree to the BYTE table, so field 4 there is Available kilobytes and
# ifree is field 7. Reading field 4 on both would print 2.8 million "free
# inodes" on a mac that are really 2.8 GB — and a number that is wrong reads
# exactly like a number that is right, which is worse than no line at all.
# `LC_ALL=C` so the header is in the language this function matches on: df
# translates it, and a translated header would silently take the no-reading
# path below on a box where the number is there.
#
# Empty, too, when the filesystem accounts no inodes at all. That is not a
# corner: MEASURED on this box, `df -iP /home` (where GOCACHE lives) prints
# `0 0 0 -`, because a btrfs/zfs/apfs-style filesystem allocates inodes as it
# goes and has no table to be at the end of. A floor over a 0 would warn on
# every run about a table that does not exist, so ifree and iused both zero is
# read as "no reading" and the DISK line says so in words.
free_inodes() {
  LC_ALL=C df -iP "$1" 2>/dev/null | awk '
    NR == 1 {
      for (i = 1; i <= NF; i++) {
        if (tolower($i) == "ifree") f = i
        if (tolower($i) == "iused") u = i
      }
      next
    }
    NR == 2 {
      if (!f || $f !~ /^[0-9]+$/) exit
      if (u && $u ~ /^[0-9]+$/ && $f + 0 == 0 && $u + 0 == 0) exit
      print $f
    }'
}

# inode_line <path> <what lives there> — one DISK line for the other column.
# Returns 1 under the inode floor, so the caller can warn once however many
# filesystems there were, exactly as disk_line does for the bytes.
inode_line() {
  local path=$1 label=$2 free mnt
  free=$(free_inodes "$path")
  mnt=$(mount_of "$path")
  if [ -z "$free" ]; then
    printf 'test-times: DISK: no inode reading for %s (%s) — this filesystem accounts no inodes\n' "$path" "$label"
    return 0
  fi
  printf 'test-times: DISK: %s free inodes on %s — %s\n' "$free" "${mnt:-?}" "$label"
  [ "$free" -ge "$DISK_FLOOR_INODES" ]
}

# disk_preflight <go-binary> — said BEFORE the packages run, because the
# cheapest moment to learn the box is full is not ten minutes into the suite.
#
# Two directories decide whether a `go test` run fits: TMPDIR, where every
# t.TempDir() lands, and GOCACHE, which grows for the whole run. On this box
# they are the same APFS volume and this prints one line; they are not required
# to be, so it asks df rather than assuming. GOCACHE comes from the go binary
# the run will actually use — `$(GOBIN)`, not necessarily the `go` on PATH —
# and is skipped unless the answer names a directory that exists, which is also
# what makes this safe to run under a stub in --self-test.
disk_preflight() {
  local gobin=$1 tmp cache tmnt cmnt low=0 ilow=0 qopt=""

  tmp=${TMPDIR:-/tmp}
  cache=$("$gobin" env GOCACHE 2>/dev/null)
  [ -n "$cache" ] && [ -d "$cache" ] || cache=""

  tmnt=$(mount_of "$tmp")
  cmnt=""
  [ -n "$cache" ] && cmnt=$(mount_of "$cache")

  if [ -n "$cache" ] && [ "$cmnt" = "$tmnt" ]; then
    disk_line "$tmp" 't.TempDir and the go build cache' || low=1
  else
    disk_line "$tmp" 't.TempDir' || low=1
    if [ -n "$cache" ]; then
      disk_line "$cache" 'the go build cache' || low=1
    fi
  fi

  # ...and the same filesystems again for the OTHER column (ranger-base-vw1cp).
  # AFTER the byte lines and never before them: a tmpfs runs out of inodes
  # first, but the megabytes are what a reader has been reading here since
  # ranger-base-krra and the self-test's arms read the FIRST DISK line.
  if [ -n "$cache" ] && [ "$cmnt" = "$tmnt" ]; then
    inode_line "$tmp" 't.TempDir and the go build cache' || ilow=1
  else
    inode_line "$tmp" 't.TempDir' || ilow=1
    if [ -n "$cache" ]; then
      inode_line "$cache" 'the go build cache' || ilow=1
    fi
  fi

  # ...and one line saying what that number is NOT (ranger-base-akk9f). df
  # reports the DEVICE, and a per-user quota on the same filesystem binds long
  # before the device does: MEASURED 2026-11-11, this line printed 5915 MB free
  # — above the floor, so not even a warning — on a 14G tmpfs with 2.8-3.2G
  # free while four tests were already failing EDQUOT. A free-space number
  # cannot see a quota, so the only honest fix for the number is to say so.
  #
  # It does NOT probe a quota. There is no `quota` binary on this box and a
  # usage/limit reading is a bigger question than a caveat (the bead says so in
  # as many words). It reads /proc/mounts, which only says whether the
  # filesystem HAS one, and falls back to the generic sentence where that file
  # does not exist — darwin, where this script also runs.
  qopt=""
  if [ -r /proc/mounts ] && [ -n "$tmnt" ]; then
    qopt=$(awk -v m="$tmnt" '$2 == m { opts = $4 }
                             END { if (opts ~ /quota/) {
                                     n = split(opts, a, ",")
                                     for (i = 1; i <= n; i++) if (a[i] ~ /quota/) printf "%s ", a[i]
                                   } }' /proc/mounts 2>/dev/null)
    qopt=${qopt% }
  fi
  if [ -n "$qopt" ]; then
    printf 'test-times: DISK: that is the DEVICE — %s is mounted %s, so your share of it\n' "$tmnt" "$qopt"
    printf 'test-times: DISK:   runs out first and df cannot see that (EDQUOT, ranger-base-akk9f).\n'
  else
    printf 'test-times: DISK: that is the DEVICE. A per-user quota binds sooner and df cannot\n'
    printf 'test-times: DISK:   see it, so a red can still be EDQUOT (ranger-base-akk9f).\n'
  fi

  if [ "$ilow" = 1 ]; then
    warn "FREE INODES BELOW THE ${DISK_FLOOR_INODES} FLOOR — a red from this run may belong to"
    warn "  the box rather than to the diff, and this is the reading that runs out FIRST on a"
    warn "  tmpfs mounted nr_inodes=… (ranger-base-vw1cp). A full inode table is not a full"
    warn "  disk: the megabytes above can read 80% free while every create fails, so \`df -h\`"
    warn "  will agree with the diff and against the run. What holds a table, measured:"
    warn "    ls -d \"\${TMPDIR:-/tmp}\"/tmp.?????????? | wc -l   # 24679 of these held 94% of it"
    warn "    du --inodes -s \"\${TMPDIR:-/tmp}\"/* | sort -rn | head        # GNU du"
    warn "    for d in \"\${TMPDIR:-/tmp}\"/*; do printf '%s\\t%s\\n' \"\$(find \"\$d\" | wc -l)\" \"\$d\"; done | sort -rn | head"
    warn "  Running anyway. Clearing is the operator's call and not this script's, for the"
    warn "  reason it never is: one of those trees belongs to a live sibling suite, and"
    warn "  nothing inside any of them says which."
  fi

  [ "$low" = 0 ] && return 0
  warn "DISK BELOW THE ${DISK_FLOOR_MB} MB FLOOR — a red from this run may belong to the"
  warn "  box rather than to the diff. Every t.TempDir() allocates there, and go reports"
  warn "  ENOSPC — or EDQUOT, which this number cannot see at all — as an ordinary test"
  warn "  failure once per test that wanted one: ~80 unrelated-looking reds naming"
  warn "  worktree, watch and dispatch (ranger-base-krra, ranger-base-akk9f)."
  warn "  Running anyway. What to clear on a shared box is the operator's call, not this"
  warn "  script's: \`go clean -cache\` slows every concurrent session and deleting from"
  warn "  \$TMPDIR can take a live test's TempDir out from under it."
  return 0
}

# ------------------------------------------------------------------ the memory
#
# THE THIRD THING A RUN RUNS OUT OF, and until ranger-base-vqcsv this script had
# no column for it at all. The DISK lines above exist because a full filesystem
# is reported as ~80 unrelated test failures; a full BOX is reported as nothing
# — the kernel or the runtime reaps something, the suite that caused it finishes
# green, and whoever reads the box next finds a seat missing and no line anywhere
# saying why.
#
# MEASURED 2026-12-28/29, this box (linux 7.2.15, 16 cores, 27.2 GiB): two full
# suites at once left 208 MB and 1,601 MB available in two readings, and Claude
# Code reaped a background process for memory pressure three times in one day.
# Both suites were correctly queued — the slot lock was working — because the
# cost was one process each: the `go test` driver holding a parse of
# internal/posse's 2.95 GB testlog, 8,726,572 kB of it RssAnon. `-count=1` on
# the suite lines took one suite's peak from 8,926-11,373 MB to 2,095 MB (the
# Makefile's own block has the table), so the queue's two slots fit this box
# again.
#
# THE FLOOR IS 4096 MB, and it is that number because of the line above and not
# a round guess: one full suite peaked at 2,095 MB here, the queue hands out two
# slots, so a box with less than ~4.2 GB to spare cannot hold the suites it has
# already said yes to. Below the floor, THIS run is the one that may be reaped,
# or may be what reaps a sibling.
#
# IT IS A WARNING AND NEVER A FAILURE, for the disk floor's reason and not a
# weaker one: a floor is a claim about a box, and a red belonging to the box is
# the class this script exists to prevent rather than to introduce. It also
# never kills anything — what to stop on a shared box is the operator's call,
# exactly as it is for the bytes.
#
# LINUX ONLY, SAID OUT LOUD. MemAvailable is the kernel's own estimate of what
# can be had without swapping, and it is the one number here worth a floor.
# darwin, where this script also runs, has no equivalent this file can take
# honestly — free + inactive + purgeable out of `vm_stat` is a derivation
# nobody here has measured against a real reaping — and a number that is wrong
# reads exactly like a number that is right, which `free_inodes` already says
# is worse than no line at all. So the reading is skipped there, in words.

# Where the reading comes from. A SEAM, not a configuration knob: without it
# the no-reading arm below is unreachable on any box that has the file, which
# is every box this script runs on except the one it was written for — so the
# darwin sentence would ship untested by construction, and so would "a
# malformed line yields nothing rather than a wrong number", which is the whole
# claim of the awk guard. --self-test drives all three paths through it.
MEM_MEMINFO=${MEM_MEMINFO:-/proc/meminfo}

# mem_mb <MemTotal|MemAvailable> — that field of $MEM_MEMINFO in MB, or empty
# where there is no such file. The units column is kB on every kernel that has
# this file; a line that is not three fields of the expected shape yields
# nothing rather than a wrong number.
mem_mb() {
  [ -r "$MEM_MEMINFO" ] || return 0
  awk -v want="$1:" '$1 == want && $2 ~ /^[0-9]+$/ && $3 == "kB" { printf "%d\n", $2 / 1024; exit }' "$MEM_MEMINFO" 2>/dev/null
}

# mem_preflight — one MEM line before the packages run, and a warning under the
# floor. Called after disk_preflight, so the two readings a run can be refused
# by sit together.
mem_preflight() {
  local total avail
  total=$(mem_mb MemTotal)
  avail=$(mem_mb MemAvailable)

  if [ -z "$total" ] || [ -z "$avail" ]; then
    printf 'test-times: MEM: no memory reading on this platform — /proc/meminfo is where\n'
    printf 'test-times: MEM:   MemAvailable lives and there is no honest darwin equivalent\n'
    printf 'test-times: MEM:   this script takes (ranger-base-vqcsv).\n'
    return 0
  fi

  printf 'test-times: MEM: %s MB available of %s MB — the whole box, every seat on it\n' "$avail" "$total"
  [ "$avail" -ge "$MEM_FLOOR_MB" ] && return 0

  warn "MEMORY BELOW THE ${MEM_FLOOR_MB} MB FLOOR — a red from this run may belong to the box,"
  warn "  and so may a seat that vanishes while it runs. Nothing reports this one: the"
  warn "  kernel or the runtime reaps a process, the suite finishes green, and the only"
  warn "  trace is something missing (ranger-base-vqcsv: 208 MB available under two"
  warn "  suites, three reapings in one day). One full suite peaked at 2095 MB here and"
  warn "  the queue allows two, so under ${MEM_FLOOR_MB} MB the box cannot hold what it has"
  warn "  already said yes to. What is actually holding it, measured:"
  warn "    ps -eo pid,rss,args --sort=-rss | head        # per process, biggest first"
  warn "    scripts/suite-lock.sh --status                # which seats hold the slots"
  warn "  Running anyway. What to stop on a shared box is the operator's call and not"
  warn "  this script's, for the reason it never is: the biggest process on the box"
  warn "  belongs to a live sibling seat and nothing inside it says whose."
  return 0
}

# report <logfile> <budget-seconds> <budget-was-explicit 0|1>
# Kept a pure function of a captured log so --self-test can drive it over
# fixtures instead of over a ten-minute suite.
report() {
  local log=$1 budget=$2 explicit=$3
  local pkg secs count=0 slow_hit=0 slow_msg="" line times

  # Package result lines are tab-separated: "ok  \t<pkg>\t12.34s" and
  # "FAIL\t<pkg>\t600.12s". Field 1 on an ok line carries trailing spaces,
  # hence the pattern rather than ==. Plain POSIX awk only: this repo has
  # already been bitten by a gawk/mawk difference no developer box could see
  # (ranger-base-hhcu).
  times=$(awk -F'\t' '
    ($1 ~ /^ok[ ]*$/ || $1 == "FAIL") && NF >= 3 {
      # Field 3 is the seconds, but not always ONLY the seconds: with a -run
      # matching nothing go writes "0.356s [no tests to run]" into the same
      # field, and a cached result writes "(cached)" with no seconds at all.
      # Take the first blank-delimited token and require it to be a duration.
      split($3, f, " ")
      t = f[1]
      if (t ~ /^[0-9]+(\.[0-9]+)?s$/) { sub(/s$/, "", t); printf "%s\t%s\n", t, $2 }
    }' "$log" | sort -rn)

  if [ -z "$times" ]; then
    printf 'test-times: no package times in this run (cached, no test files, or the build failed)\n'
    return 0
  fi

  if [ "$explicit" = 1 ]; then
    printf '\ntest-times: package times, against the -timeout of %ss per package\n' "$budget"
  else
    printf '\ntest-times: package times, against go test'"'"'s DEFAULT %ss per package\n' "$budget"
  fi

  while IFS=$'\t' read -r secs pkg; do
    [ -n "$pkg" ] || continue
    count=$((count + 1))
    printf '  %8.1fs  %3d%% of budget  %s\n' "$secs" \
      "$(awk -v s="$secs" -v b="$budget" 'BEGIN{ printf "%d", (s + 0) * 100 / (b + 0) }')" "$pkg"
    if awk -v s="$secs" -v l="$SLOW" 'BEGIN{ exit !((s + 0) >= (l + 0)) }'; then
      slow_hit=$((slow_hit + 1))
      slow_msg="$slow_msg$pkg took ${secs}s
"
    fi
  done <<EOF
$times
EOF
  printf 'test-times: %d package(s) timed, %d over the %ss line\n' "$count" "$slow_hit" "$SLOW"

  # Warnings come AFTER the whole table: they go to stderr and the table to
  # stdout, so anything printed mid-loop lands in the middle of the table in a
  # merged stream and orphaned in a split one.
  if [ "$explicit" != 1 ]; then
    warn "this command carries no -timeout, so every package ran on go's default of"
    warn "  ${budget}s. internal/rhq has been measured past that (ranger-base-2ggb);"
    warn "  run the suite through \`make test\`, which carries the flag."
  fi
  if [ "$slow_hit" -gt 0 ]; then
    warn "SLOW PACKAGE(S), over the ${SLOW}s line:"
    printf '%s' "$slow_msg" | while IFS= read -r line; do [ -n "$line" ] && warn "  $line"; done
    warn "  A package this big tests as one binary and one clock; it wants splitting,"
    warn "  not a bigger -timeout. Raising the -timeout hides this, it does not fix it."
    warn "  What has actually moved the number twice is concurrency inside the one"
    warn "  binary: \`go run ./cmd/testparallel <pkg>\` counts the tests that can take"
    warn "  t.Parallel and \`envroots\` names the helpers holding the rest serial, worst"
    warn "  first. \`make verify-parallel\` is the gate that keeps the marked set from"
    warn "  decaying again (ranger-base-pj87l)."
  fi
  return 0
}

# explain_timeout <logfile> — the block this script exists for.
explain_timeout() {
  local log=$1 pkg budget
  grep -q 'panic: test timed out after' "$log" || return 0
  pkg=$(awk -F'\t' '/panic: test timed out after/ { seen = 1 }
                    seen && $1 == "FAIL" && NF >= 2 { print $2; exit }' "$log")
  [ -n "$pkg" ] || pkg="(package not named in the log)"
  budget=$(sed -n 's/.*panic: test timed out after \([^ ]*\).*/\1/p' "$log" | head -1)
  {
    echo
    echo '=============================================================='
    echo "test-times: THE TEST CLOCK EXPIRED — $pkg, after ${budget:-the -timeout}"
    echo
    echo '  The goroutine dump above is the state at the moment the clock'
    echo '  ran out. That is what a real deadlock looks like AND what a'
    echo '  merely slow package looks like; the panic cannot tell them'
    echo '  apart and neither can this script. Separate them by running'
    echo '  the package alone with room to finish:'
    echo
    echo "      go test $pkg -count=1 -timeout 40m"
    echo
    echo '  Green there and slow  = the package outgrew its budget, and the'
    echo '  package times above say by how much. Still stuck there = a real'
    echo '  hang, and the dump is the evidence. Do not raise the -timeout to'
    echo '  make this go away without knowing which one it was.'
    echo '=============================================================='
  } >&2
}

# explain_disk <logfile> — the block ranger-base-krra exists for, in both of
# the spellings this box produces (ranger-base-akk9f). Neither errno names the
# disk anywhere the reader looks first; they name eighty tests.
#
# TWO ERRNOS, TWO PIECES OF ADVICE, which is why this block says which one
# fired rather than just "the disk". ENOSPC is "the filesystem is full" and
# `df` shows it. EDQUOT is "YOUR share of it is spent" and `df` looks FINE — so
# a quota red sent to `df` by a block that lumped the two together reads as the
# explainer being wrong about its own box, which is worse than silence.
#
# MEASURED 2026-11-11 (linux 7.2.15, go1.27.3): `make test` came back exit 2
# with arm 1 green and arm 2 red on four unrelated tests — worktree listing,
# CLI mode, a runtime parity pin, a land-back — every red an EDQUOT write. That
# is krra's shape exactly, and krra's block stayed silent through all of it
# because it greps one literal.
#
# AND THE HOLDER IT NAMED WAS THE WRONG ONE (ranger-base-jp25i). The quota half
# offered one command, a `du` over `posse-testhome-*`, and MEASURED 2026-12-28
# at a real refusal — /tmp 9.1G used of a 14G usrquota tmpfs, 4.6G free on the
# DEVICE, every t.TempDir() write in internal/posse failing — that glob
# accounted for ~2.3M of the 9.1G. The bytes were 4.1G of live session state
# and 2.6G in ONE leaked cmd/go work dir (b001..b270, a `go test` killed two
# hours earlier). cmd/go removes a work dir on a clean exit, so a surviving one
# is a killed run's residue or a live build, and on a box where suites get
# killed it is a recurring 2-3G holder the block did not name at all. It
# censuses the whole directory now and names go-build* with the readings that
# tell a dead one from a live one — all five of them, because which reading
# answers depends on the phase the live run is in.
explain_disk() {
  local log=$1 enospc edquot reds
  # Case-insensitively, because the two writers of these strings disagree: go's
  # syscall text is lower case (`disk quota exceeded`) and a Rust tool on the
  # same run printed `Disk quota exceeded (os error 122)`. Both spellings were
  # in the one arm-2 log measured above, so neither case is hypothetical.
  enospc=$(grep -ci 'no space left on device' "$log" 2>/dev/null)
  edquot=$(grep -ci 'disk quota exceeded' "$log" 2>/dev/null)
  # `grep -c` exits 1 on no match and still prints 0, so the exit status is not
  # the signal here — the count is. Anything that is NOT a count (a grep that
  # was signalled, or never exec'd under load) is read as none: this block is
  # advisory, and a block about a number this function did not get would be the
  # apparatus speaking in the product's voice.
  case $enospc in ''|*[!0-9]*) enospc=0 ;; esac
  case $edquot in ''|*[!0-9]*) edquot=0 ;; esac
  [ "$enospc" -gt 0 ] || [ "$edquot" -gt 0 ] || return 0
  reds=$(grep -c '^--- FAIL' "$log")
  case $reds in ''|*[!0-9]*) reds=0 ;; esac
  {
    echo
    echo '=============================================================='
    [ "$enospc" -gt 0 ] &&
      echo "test-times: THE DISK RAN OUT — ${enospc} failure(s) said \"no space left on device\""
    [ "$edquot" -gt 0 ] &&
      echo "test-times: THE DISK QUOTA RAN OUT — ${edquot} failure(s) said \"disk quota exceeded\""
    [ "$reds" -gt 0 ] && echo "            (this run reported ${reds} failing test(s) in total)"
    echo
    echo '  Those reds belong to the box, not to the diff. t.TempDir()'
    echo '  calls t.Fatal when the write will not go through — and a'
    echo '  test that merely WRITES into one fails the same way — so ONE'
    echo '  place that has run out of room is reported ONCE PER TEST'
    echo '  that wanted a temp dir. Through the house filter it is a'
    echo '  list of unrelated names (worktree, watch, dispatch, merge)'
    echo '  and reads exactly like a broken change. Believe none of them'
    echo '  until the suite has room and has re-run.'
    if [ "$enospc" -gt 0 ]; then
      echo
      echo '  ENOSPC — THE FILESYSTEM IS FULL, and `df` will show it.'
      echo '  Where it goes, measured on this box (ranger-base-krra):'
      echo
      echo '      df -h "${TMPDIR:-/tmp}"'
      echo '      df -i "${TMPDIR:-/tmp}"             # and the OTHER column'
      echo '      du -sh "$(go env GOCACHE)"          # reached 41G unattended'
      echo '      ls -d "${TMPDIR:-/tmp}"/Test* | wc -l   # 670 leaked TempDirs'
      echo
      echo '  BOTH df lines, because a tmpfs runs out of inodes before it'
      echo '  runs out of bytes and the kernel reports both as ENOSPC'
      echo '  (ranger-base-vw1cp). MEASURED 2026-11-11 on this box: `df -i`'
      echo '  said 100%, 6936 of 1048576 free, while `df -h` said 80% with'
      echo '  2.8G available — so `df -h` alone answers that the box has'
      echo '  room, which is the reading that sends a reader back to their'
      echo '  own diff. The preflight above prints both for the same reason.'
      echo
      echo '  Clearing either is the operator call this script will not make'
      echo '  for them: `go clean -cache` slows every concurrent session, and'
      echo '  deleting from $TMPDIR can take a live test'"'"'s TempDir away.'
    fi
    if [ "$edquot" -gt 0 ]; then
      echo
      echo '  EDQUOT — YOUR SHARE IS SPENT, AND `df` WILL LOOK FINE. Not'
      echo '  the ENOSPC one: the device still has room, the pool you may'
      echo '  write into does not, so the DISK line above and `df -h` both'
      echo '  report a box with space while every write fails. MEASURED'
      echo '  2026-11-11 (ranger-base-akk9f): /tmp here is a 14G tmpfs'
      echo '  mounted `usrquota`, 2.8-3.2G free on the DEVICE throughout,'
      echo '  and the preflight printed 5915 MB free — above its floor —'
      echo '  while four arm-2 tests were already failing on writes.'
      echo
      echo '  The quota is per UID and every seat on this box runs as the'
      echo '  same user, so it is ONE BOX-WIDE budget that all concurrent'
      echo '  suites spend together: a sibling seat can red your arm with'
      echo '  writes you never made. What is holding it — the WHOLE'
      echo '  directory, because the holder is usually neither a testhome'
      echo '  nor yours:'
      echo
      echo '      du -sh "${TMPDIR:-/tmp}"/* 2>/dev/null | sort -h | tail -15'
      echo
      echo '  MEASURED 2026-12-28 at a refusal of exactly this shape'
      echo '  (ranger-base-jp25i): /tmp was 9.1G used of the 14G with 4.6G'
      echo '  free ON THE DEVICE and every t.TempDir() write in'
      echo '  internal/posse failing — and posse-testhome-*, which is all'
      echo '  this block used to print, came to ~2.3M of that 9.1G. It would'
      echo '  have told the reader nothing. The bytes were 4.1G in'
      echo '  /tmp/claude-1001 (every seat'"'"'s live session state, nobody'"'"'s'
      echo '  to clear) and 2.6G in ONE leaked cmd/go work dir,'
      echo '  /tmp/go-build3349552483, b001..b270 left by a `go test` killed'
      echo '  two hours earlier. The census above names all three; a glob'
      echo '  names the one that was 0.02% of the problem.'
      echo
      echo '  TAKE IT AFTER YOUR OWN RUN HAS ENDED. cmd/go removes a work'
      echo '  dir on a clean exit, so the failing run'"'"'s own arms were'
      echo '  holding ~2.4G of that reading until it exited: census a live'
      echo '  run and you blame bytes that are about to come back.'
      echo
      echo '  A posse-testhome-* tree a minute or two old is a LIVE sibling'
      echo '  suite and not residue: nothing to clean, and clearing it is'
      echo '  the same operator call this script will not make for them.'
      echo
      echo '  go-build* IS THE OTHER HOLDER, and on a box where suites get'
      echo '  killed — a pattern kill, a seat ending, a 25m timeout — it is'
      echo '  a recurring 2-3G. A clean exit removes it, so a surviving one'
      echo '  is either a killed run'"'"'s residue or a LIVE build, and it takes'
      echo '  all five of these readings EMPTY to tell the first from the'
      echo '  second:'
      echo
      echo '      d=/tmp/go-build<NNN>                 # the one the census named'
      echo '      pgrep -af "$d"                       # argv: cmd/go'"'"'s children'
      echo '      ls -l /proc/[0-9]*/{cwd,exe} /proc/[0-9]*/fd/* 2>/dev/null |'
      echo '          grep -F "$d"                     # cwd, exe, open fds'
      echo '      grep -lF "$d" /proc/[0-9]*/maps 2>/dev/null   # mapped binary'
      echo '      find "$d" -type f -mmin -20 2>/dev/null       # written recently'
      echo '      go run ./cmd/checkorphans            # nothing of yours runs'
      echo
      echo '  All five, because WHICH one answers depends on what the live'
      echo '  run is doing. MEASURED 2026-12-28, four live `go test` work'
      echo '  dirs on this box sampled every 4s: one read pgrep 0 then 2'
      echo '  with the links and maps readings EMPTY throughout and only'
      echo '  the 20-minute window answering (the compile children that'
      echo '  carry $WORK in their argv live milliseconds, so a sampled'
      echo '  pgrep misses them); two others, with a test binary up, read'
      echo '  pgrep 1 and 3, one and six links — /proc/<pid>/exe ->'
      echo '  $WORK/b001/<pkg>.test — and one and three maps. The window'
      echo '  was non-empty in every sample of a live dir. NONE of them was'
      echo '  any process'"'"'s cwd, which is why a cwd check is the worst of'
      echo '  the five: cmd/go never chdirs into its work dir, so cwd alone'
      echo '  reads "dead" for a live run at every phase.'
      echo
      echo '  Two spellings matter. `-mmin -20`, NOT'
      echo '  `-newermt "-20 minutes"`: MEASURED 2026-12-28, the `find` on a'
      echo '  seat'"'"'s PATH here is bfs 4.1.1, which refuses a relative'
      echo '  -newermt ("Invalid timestamp") and prints nothing on stdout —'
      echo '  the same empty a dead dir prints. And `pgrep` for the argv'
      echo '  reading, NOT a grep over /proc/[0-9]*/cmdline: your own shell'
      echo '  and the grep itself carry $d in their argv, so that grep reads'
      echo '  "live" for every dir you ask about, dead ones included. pgrep'
      echo '  leaves itself out.'
      echo
      echo '  A reading you could not TAKE is unknown, not empty: no /proc,'
      echo '  a cage that hides it, or `checkorphans` exit 2 all mean the'
      echo '  question is unanswered (AGENTS.md says the same of that exit).'
      echo '  Removing one is still the operator call this script will not'
      echo '  make for them — it is only the one holder here that is'
      echo '  usually nobody'"'"'s.'
      echo
      echo '  To get a reading anyway, move the run off the quota:'
      echo
      echo '      TMPDIR=${POSSE_SEAT_CACHE:-$HOME/.cache}/posse-tmp-$$ make test-arm2'
      echo
      echo '  POSSE_SEAT_CACHE is a walled seat'"'"'s own cache dir, the one'
      echo '  place under the home its wall lets it write (ranger-base-olr0g);'
      echo '  unset, as on an uncaged seat, the line falls back to ~/.cache.'
      echo
      echo '  TMPDIR and not GOTMPDIR (ranger-base-krra): cmd/go hands'
      echo '  the test binary GOTMPDIR as its own TMPDIR, so setting'
      echo '  TMPDIR alone moves the build dir and every t.TempDir'
      echo '  together, while setting GOTMPDIR is the trap that greened a'
      echo '  full-disk repro. GOTMPDIR is not a way to split the two'
      echo '  either: MEASURED with TMPDIR on /tmp and GOTMPDIR under'
      echo '  $HOME, the fixtures still landed under $HOME.'
      echo
      echo '  IT IS NOT FREE, and it costs more than it looks. MEASURED'
      echo '  2026-11-11 with TMPDIR under $HOME: arm 2 went green where'
      echo '  it had red four times on the quota, and arm 1 red 8 tests'
      echo '  in 4 packages with nothing to do with the diff — pins whose'
      echo '  premise is that their fixture lies inside a granted root (a'
      echo '  bare /tmp is in every rendered seatbelt), and surfaces that'
      echo '  abbreviate $HOME to ~ and then look for the absolute path.'
      echo '  6 of those 8 pass on the house default, so re-run them'
      echo '  there. The other 2 shell out to `go build` and so cannot be'
      echo '  read on this box in EITHER root while the quota is spent.'
      echo '  Arm 3 reds 2 more of the same class.'
      echo '  docs/notes.d/ranger-base-akk9f.md has the names.'
    fi
    echo '=============================================================='
  } >&2
}

# explain_std_break <logfile> — the same bad hour wearing a different face. A
# std package reported missing FROM std is not a broken toolchain; MEASURED
# 2026-08-29 it appeared minutes after the build cache was emptied underneath a
# running build, and went away on its own — `go build ./...` was clean
# afterwards with no toolchain change. Worth naming because "package iter is
# not in std" sends a reader to reinstall go.
explain_std_break() {
  local log=$1 line
  line=$(grep -m1 -E 'package [a-z0-9_/]+ is not in std' "$log") || return 0
  {
    echo
    echo '=============================================================='
    echo 'test-times: A STD PACKAGE WAS REPORTED MISSING FROM std'
    echo
    echo "      ${line# }"
    echo
    echo '  Your go install is almost certainly fine. MEASURED on this box'
    echo '  (ranger-base-krra, 2026-08-29): this shape appeared in the'
    echo '  minutes after the build cache was emptied under a running'
    echo '  build, and went away by itself — `go build ./...` was clean'
    echo '  afterwards, same toolchain. It arrives as `[setup failed]`,'
    echo '  which is a BUILD error and so names no test at all.'
    echo
    echo '  Re-run the suite once before touching the toolchain:'
    echo
    echo '      go build ./... && make test'
    echo '=============================================================='
  } >&2
}

# ─── the signal from outside (ranger-base-6nx72) ─────────────────────────────
#
# WHAT IT LOOKS LIKE, and why it is the worst shape in this file. Twice on
# 2026-09-02 a full suite ended mid-package with nothing but
#
#     scripts/test-times.sh: line 621: 83846 Terminated: 15          "$@"
#          83849 Done                    | tee "$log"
#     make: *** [test] Terminated: 15
#
# No test is named. No package is red. The packages that DID finish are
# printed by report() above it, in the same words they use on a green run.
# Through the house filter it is a pass with a short tail — which is how one
# of the two got read as a green suite and closed a bead on it. A run that
# dies this way does not look like a red, and that is exactly the problem.
#
# WHO SENDS IT. Every occurrence traced so far — four suites across three
# sessions on 2026-09-02 — was ANOTHER SEAT ON THIS BOX, and there is only the
# one sender class. Reconstructed from the session transcripts to the
# millisecond (ranger-base-6nx72):
#
#   21:28:34Z  one seat ran `pgrep -f 'test-times.sh|go test -timeout 25m'`,
#              got back SIX pids, and ran `pkill -f test-times.sh` and
#              `pkill -f "go test -timeout 25m"` over all of them. Two of the
#              three pairs belonged to other sessions. Both of those suites
#              reported completion 1.7s later, 3 MILLISECONDS APART, from
#              launches 77 SECONDS apart — which is what one external kill
#              looks like and what no per-run clock can look like.
#   01:43:31Z  a seat ran `kill 83782 83846` on two pids read off the same
#              kind of pgrep, believing both were its own. One was not.
#
# THERE IS NO 600s HARNESS CEILING, and two of the three readers above
# concluded there was, because 598.6s of a suite that started 598.6s earlier
# is a very convincing number. MEASURED here to settle it: a
# `run_in_background` make → bash → child, output redirected to a file,
# exactly the shape that "died at the ceiling", ran 900s and exited 0
# untouched. A FOREGROUND Bash call is a different thing and really is capped
# at 600s — so a run somebody waited on in the foreground can die of its own
# caller's clock, and that is the only other sender this block admits to.
#
# Neither is the load guard, which is what both readers reached for first and
# spent an hour eliminating. Nothing in the process table says "you were
# killed"; the only witness is the process table at the instant it happened,
# and by the time anyone asks, it is gone.
#
# SO TAKE THE WITNESS. Two arms, because the killers hit two different
# processes and only one of them leaves a corpse this script can see:
#
#   - the CHILD arm: `go test` was signalled, the pipeline returns 128+N, and
#     this script is alive to say so (the 21:43Z shape).
#   - the WRAPPER arm: this script was signalled too, so there is no exit
#     status to read and a trap is the only thing that runs (the ceiling
#     shape, where the whole process group goes at once).
#
# Both write the same record and print the same block. TERM and HUP only: an
# INT is a person pressing ^C, which is the one signal nobody needs explained.
#
# WHAT THE RECORD IS FOR. A `pkill` is gone in milliseconds, but the gate
# shell that ran it is not — it holds the persona's whole Bash line in its
# argv for as long as the line runs, and its PATH carries
# `/state/gates/<persona>/bin`. So a process table taken at the signal names
# the seat. That is the whole instrument: not a guess about who, a snapshot
# of the room.
SIGNAL_LOG=${POSSE_TEST_SIGNAL_LOG:-${TMPDIR:-/tmp}/posse-test-signal.log}

# signal_name <number> — 15 -> SIGTERM. Only the ones a suite actually meets.
signal_name() {
  case $1 in
    1) echo SIGHUP ;; 2) echo SIGINT ;; 9) echo SIGKILL ;;
    15) echo SIGTERM ;; *) echo "signal $1" ;;
  esac
}

# signal_suspects — reads a process table on STDIN (pid first, then argv) and
# prints the lines that could have sent the signal. A gate shell holds the
# whole persona Bash line, so the `pkill` that did this is quotable while it
# runs, and the gate path in its PATH is the persona's name. Prints nothing
# when the table holds nothing, which is itself the answer: the harness
# ceiling kills from outside every seat and leaves no such line.
#
# It takes the table on stdin rather than running `ps` itself for two reasons
# that are the same reason — a caged verify seat is refused `ps` outright and
# has to fall back to `pgrep -fl`, and the self-test has to be able to hand it
# a table with a known sender in it. A digest nobody can feed a fixture is a
# digest nobody has ever seen name anybody.
signal_suspects() {
  local self=$1 who cmd
  echo "-- possible senders (a live kill/pkill line, and whose seat it is)"
  grep -E 'pkill|kill -|kill [0-9]' \
    | grep -vF 'pkill|kill -|kill [0-9]' \
    | while read -r pid rest; do
        # Exclude THIS run by pid and nothing else. The first spelling of this
        # excluded any row mentioning `test-times.sh`, which reads as "do not
        # accuse yourself" and is exactly backwards: this run's own row never
        # carries a kill word, while the killer's row usually names what it is
        # killing — the real 2026-09-02 line was
        # `pgrep -f 'test-times.sh|go test…'; pkill -f 'test-times.sh'`, and
        # that filter would have dropped the one line worth printing. The one
        # row that IS dropped by text is this digest's own `grep`, which `ps`
        # catches in its own pipeline and which would otherwise be named as a
        # suspect on every single event.
        [ "$pid" = "$self" ] && continue
        case $rest in
          *"/state/gates/"*) who=${rest#*/state/gates/}; who=${who%%/*} ;;
          *) who='(not a gate shell)' ;;
        esac
        # Quote the COMMAND, not the boilerplate. A gate shell's argv is a
        # ~600-character PATH preamble with the persona's actual line inside
        # `eval '…'`; printing the last 200 characters of that gives the
        # trailing shell plumbing and never the `pkill` that did this.
        cmd=$rest
        case $cmd in *"eval '"*) cmd=${cmd#*eval \'} ;; esac
        printf '      pid %s  seat %s\n        %s\n' "$pid" "$who" "${cmd:0:200}"
      done
}

# signal_capture <what> <signal number> — the snapshot, taken NOW. Called from
# the trap and from the child arm, both of which are milliseconds after the
# signal landed and both of which must not block: everything here is best
# effort and nothing here decides an exit status.
# SIGNAL_LATE is the honest caveat on the wrapper arm's clock. Bash holds a
# trap until the running command returns, so a wrapper signalled at 4s into a
# 25m run does not run its handler until the run ends — MEASURED here: a
# wrapper TERMed at 4s printed its block "120s in", which is the trap's clock
# and not the signal's. Saying "120s" flat would send the next reader to the
# wrong minute of the transcripts, which is the whole cost this block exists
# to avoid.
signal_capture() {
  local what=$1 num=$2 elapsed
  elapsed=$(( $(date +%s) - SIGNAL_START ))
  SIGNAL_ELAPSED=$elapsed
  SIGNAL_WHAT=$what
  SIGNAL_NUM=$num
  case $what in
    wrapper) SIGNAL_LATE=' (when the trap RAN; bash holds a trap until the running command returns, so the signal landed at or before this)' ;;
    *) SIGNAL_LATE='' ;;
  esac
  {
    echo "=============================================================="
    echo "$(date '+%Y-%m-%d %H:%M:%S %z')  $(signal_name "$num") to $what"
    echo "run:     pid $$ , ${elapsed}s in${SIGNAL_LATE}"
    echo "command: $SIGNAL_CMD"
    echo "load:    $(uptime 2>/dev/null | sed 's/^.*load average/load average/')"
    { ps -Awwo pid=,args= 2>/dev/null || pgrep -fl . 2>/dev/null; } | signal_suspects "$$"
    echo "-- full process table"
    ps -Awwo pid=,ppid=,pgid=,stat=,lstart=,args= 2>/dev/null \
      || pgrep -fl . 2>/dev/null \
      || echo "(no process listing from this seat: ps refused and pgrep is absent)"
  } >> "$SIGNAL_LOG" 2>&1
}

# explain_signal — the block. Printed once, after the report, so the reader who
# is looking at a wall of green package lines is told what they are not.
explain_signal() {
  [ -n "${SIGNAL_NUM:-}" ] || return 0
  {
    echo
    echo '=============================================================='
    echo "test-times: ENDED BY A SIGNAL FROM OUTSIDE — $(signal_name "$SIGNAL_NUM") to the $SIGNAL_WHAT, ${SIGNAL_ELAPSED}s in"
    [ -n "$SIGNAL_LATE" ] && echo "            ${SIGNAL_ELAPSED}s is${SIGNAL_LATE}"
    echo
    echo '  THIS IS NOT A SUITE RESULT. The package lines above are the'
    echo '  ones that had finished; every package after them was cut off'
    echo '  without a verdict, and none of that is a red. Nobody may'
    echo '  report "suite green" off this run.'
    echo
    echo '  WHO DID IT — the process table at the instant the signal'
    echo '  landed was written to'
    echo
    echo "      $SIGNAL_LOG"
    echo
    echo '  Its "possible senders" section lists every live kill or pkill'
    echo '  line on the box with the gate path that names the seat it was'
    echo '  typed in. A pkill is gone in milliseconds but the gate shell'
    echo '  that ran it holds the whole line while it runs, so the sender'
    echo '  is usually still quotable there. Start with that file.'
    echo
    echo '  If it names nobody, ask whether this run was launched in a'
    echo '  FOREGROUND Bash call: those are capped at 600s and end this'
    echo '  way at their cap. A background one is not capped — measured'
    echo "  900s untouched (ranger-base-6nx72). This run: ${SIGNAL_ELAPSED}s."
    echo
    echo '  AND WHEN YOU END A SUITE, END YOUR OWN. Every session on this'
    echo '  box runs a byte-identical argv, so `pkill -f test-times.sh`'
    echo '  and `pkill -f "go test -timeout 25m"` match all of them —'
    echo '  2026-09-02, one such line took six pids across three sessions.'
    echo '  Kill the pid the run printed when it started, and nothing else.'
    echo '=============================================================='
  } >&2
}

self_test() {
  # tmp is deliberately NOT local: the EXIT trap that cleans it up runs in
  # global scope, where a function-local name is unset and `set -u` aborts.
  local fail=0
  tmp=$(mktemp -d "${TMPDIR:-/tmp}/posse-test-times.XXXXXX") || return 1
  trap 'rm -rf "${tmp:?}"' EXIT
  mkdir -p "$tmp/bin"
  # Every arm below runs the REAL script, and one of them makes it record a
  # signal. Point the record at the throwaway dir before any arm runs, or a
  # self-test appends a process table to the box's own file.
  export POSSE_TEST_SIGNAL_LOG="$tmp/signal.log"

  # Every arm below hands the real script a `./...` command, which is a full
  # suite by the queue's own reading of the argv — so the arms would take and
  # release the BOX's slots, a dozen times, while a real suite waited behind
  # them. Point the queue at the throwaway dir instead, and clear any slot
  # this process inherited (arm 2 of suitelock_qa_test.go runs this from
  # inside a suite that holds one).
  export POSSE_SUITE_LOCK_DIR="$tmp/locks"
  unset POSSE_SUITE_LOCK_HELD

  # A stub stands in for `go`, so every arm drives the REAL script end to end
  # — its exit status included — instead of only the report function.
  cat > "$tmp/bin/faketest" <<'STUB'
#!/usr/bin/env bash
# I4's one real answer (ranger-base-nr3qf): only for exactly `env GOCACHE`,
# and only when the caller exported REAL_GOCACHE for this one invocation —
# every other call, and every other arm's $REAL_GOCACHE-less run, still
# gets the fictional answer below.
if [ "${1:-}" = env ] && [ "${2:-}" = GOCACHE ] && [ -n "${REAL_GOCACHE:-}" ]; then
  printf '%s\n' "$REAL_GOCACHE"
  exit 0
fi
printf '%s\n' "$@" > "$STUB_ARGV"
cat "$STUB_OUT"
# The two shapes an outside kill takes (ranger-base-6nx72). `self` is the
# 21:43Z occurrence: the child dies of TERM and the wrapper lives to read
# 128+15 off the pipeline. `parent` is the ceiling shape: the wrapper is
# signalled while the child is still running, so only a trap can fire — the
# sleep holds the child open long enough that the trap is genuinely deferred,
# which is what bash really does and what the arm has to survive.
case ${STUB_SIGNAL:-} in
  self)   kill -TERM $$; sleep 5 ;;
  parent) kill -TERM "$PPID"; sleep 2 ;;
esac
exit "$STUB_RC"
STUB
  chmod +x "$tmp/bin/faketest"

  printf 'ok  \tgithub.com/ranger360ai/posse\t0.4s\nok  \tgithub.com/ranger360ai/posse/cmd/posse\t12.1s\nok  \tgithub.com/ranger360ai/posse/internal/rhq\t93.7s\n' > "$tmp/clean.log"
  printf 'ok  \tgithub.com/ranger360ai/posse\t0.4s\nok  \tgithub.com/ranger360ai/posse/internal/rhq\t549.3s\n' > "$tmp/slow.log"
  printf 'panic: test timed out after 25m0s\n\ngoroutine 1 [running]:\ntesting.(*M).startAlarm.func1()\nFAIL\tgithub.com/ranger360ai/posse/internal/rhq\t1500.8s\nFAIL\n' > "$tmp/timeout.log"
  # The shapes go really emits that are NOT a bare duration, from go1.26: a
  # -run that matched nothing, a cached package, a package with no test files,
  # and a coverage suffix in its own tab field.
  printf 'ok  \tgithub.com/ranger360ai/posse\t0.4s [no tests to run]\nok  \tgithub.com/ranger360ai/posse/cmd/posse\t(cached)\n?   \tgithub.com/ranger360ai/posse/x\t[no test files]\nok  \tgithub.com/ranger360ai/posse/internal/rhq\t640.0s\tcoverage: 12.0%% of statements\n' > "$tmp/shapes.log"

  # The disk's two faces (ranger-base-krra). The ENOSPC fixture is the shape
  # measured on 2026-08-29 verbatim: the disk is named only inside a t.Fatal
  # message, and the test names on the --- FAIL lines have nothing to do with
  # storage. The std-break fixture is the same hour's build failure.
  printf -- '--- FAIL: TestWatchPidRoundTrip (0.00s)\n    testing.go:1426: TempDir: mkdir /var/folders/dy/x/T/TestWatchPidRoundTrip2288449404: no space left on device\n--- FAIL: TestDispatchMergeBack (0.00s)\n    testing.go:1426: TempDir: mkdir /var/folders/dy/x/T/TestDispatchMergeBack118: no space left on device\nFAIL\tgithub.com/ranger360ai/posse/internal/rhq\t12.3s\nFAIL\n' > "$tmp/enospc.log"
  printf -- '/opt/homebrew/Cellar/go/1.26.5/libexec/src/bytes/iter.go:8:2: package iter is not in std\nFAIL\tgithub.com/ranger360ai/posse/internal/rhq [setup failed]\nFAIL\n' > "$tmp/stdbreak.log"
  # The disk's THIRD face (ranger-base-akk9f): krra's shape in the other
  # errno's spelling, from an arm-2 log MEASURED 2026-11-11 on this box. Both
  # CASES are in this one fixture deliberately — go's syscall text is lower
  # case and the Rust tool on the same run printed a capital D — so an arm that
  # counts 2 here is also the arm that proves the match is case-insensitive.
  printf -- '--- FAIL: TestListingAndSweepAgreeOnWhatOneTreeHolds (0.00s)\n    worktree_test.go:2390: write /tmp/posse-testhome-9f/003/README.md: disk quota exceeded\n--- FAIL: TestCLIStillKnowsTheMode/claude (0.00s)\n    unattended_live_test.go:95: mise install failed copy: Disk quota exceeded (os error 122)\nFAIL\tgithub.com/ranger360ai/posse/internal/posse\t63.2s\nFAIL\n' > "$tmp/edquot.log"

  local out rc argv_seen=
  run_arm() { # <fixture> <rc> [extra args to the fake command]
    local fixture=$1 code=$2; shift 2
    STUB_OUT="$tmp/$fixture" STUB_RC="$code" STUB_ARGV="$tmp/argv" \
    STUB_SIGNAL="${STUB_SIGNAL:-}" \
      "$0" "$tmp/bin/faketest" test "$@" ./... > "$tmp/out" 2>&1
    rc=$?
    out=$(<"$tmp/out")
  }
  ok()  { printf '  ok    %s\n' "$*"; }
  bad() { printf '  FAIL  %s\n' "$*"; fail=1; }

  # AN ASSERTION THAT FORKS CAN REPORT THE PROPERTY FALSE BECAUSE THE APPARATUS
  # FAILED (ranger-base-7hx87). Two arms below used to read
  #
  #     if printf '%s' "$out" | grep -qE '<pattern>'; then
  #
  # and under this script's `set -o pipefail` that pipeline returns non-zero in
  # three ways that have nothing to do with $out: grep signalled (143/137),
  # grep not exec'd (127, and a fork failure under load prints only to stderr),
  # and — over a payload past the 64 KB pipe buffer — grep matching early while
  # printf takes the EPIPE (141; measured here: 0/100 at 65000 bytes, 92/100 at
  # 66000). All three print the arm's "no such line" text over an $out that
  # plainly carries the line, which is the once-in-~30-runs shape seen on
  # 2026-09-02 at load ~20 with three sessions on the box. Locale was the other
  # reading and it is ruled out: the em dash is the same three bytes in the
  # pattern and in the text, and it matched under en_US.UTF-8, C, POSIX,
  # en_US.ISO8859-1, an invalid locale and no LANG at all.
  #
  # So these two arms match with bash's own `case` and `${...}`: no fork, no
  # pipe, no temp file, nothing between the bytes and the verdict.

  # line_after <needle> — sets $seen to the text following the first occurrence of
  # <needle>, up to the end of that line; returns 1 when $out has no <needle>.
  # It reads the FIRST such line, which is deliberately stricter than the ERE
  # it replaces: a placeholder on the first DISK line no longer passes because
  # a later line is well formed.
  local seen=
  line_after() {
    local rest=${out#*"$1"}
    if [ "$rest" = "$out" ]; then seen=; return 1; fi
    seen=${rest%%$'\n'*}
    return 0
  }
  # digits <s> — non-empty and all digits, so "$$" verbatim or a placeholder
  # cannot stand in for a number the box produced.
  digits() { case ${1:-} in ''|*[!0-9]*) return 1 ;; esac; return 0; }
  # dump_out — the whole of $out, verbatim and as bytes. The one 2026-09-02
  # sighting was inconclusive because the arm printed a single grepped line;
  # anything invisible in the text (an encoding artefact, a truncation) has to
  # be in the record the next time this fails. Forks, but only on the way to a
  # failure that has already been decided.
  # indented <text> — every line of <text> behind the block's gutter. bash's
  # own, not `| sed 's/^/…/'` (ranger-base-t07yx): this runs on the way to a
  # failure that has already been decided, so a dying sed could not flip a
  # verdict — but it could blank the ONE record the next reader has of a
  # failure that only happens under load, which is exactly how the 2026-09-02
  # sighting stayed inconclusive.
  indented() {
    local line
    while IFS= read -r line || [ -n "$line" ]; do
      printf '        | %s\n' "$line"
    done <<<"$1"
  }
  dump_out() {
    local bytes
    printf '        --- $out verbatim (%s bytes) ---\n' "${#out}"
    indented "$out"
    printf '        --- $out as bytes ---\n'
    # od is the diagnostic itself, not a matcher, and it stays.
    bytes=$(printf '%s' "$out" | od -c 2>/dev/null)
    indented "$bytes"
    printf '        --- end ---\n'
  }

  echo 'test-times --self-test'

  # A: a timeout panic must produce the block and NAME the package. This is
  # the arm the script exists for.
  run_arm timeout.log 1 -timeout 25m
  case $out in
    *'THE TEST CLOCK EXPIRED'*'internal/rhq'*) ok 'timeout log: block printed and package named' ;;
    *) bad 'timeout log: no timeout block naming the package' ;;
  esac
  # Match the BLOCK's own line, not the bare duration: the fixture's panic
  # text is teed through to stdout, so `*'after 25m0s'*` was satisfied by the
  # passthrough and stayed green with the block's budget blanked out.
  case $out in
    *'internal/rhq, after 25m0s'*) ok 'timeout log: the block quotes the budget the panic named' ;;
    *) bad 'timeout log: block does not name the expired budget' ;;
  esac
  [ "$rc" = 1 ] && ok 'timeout log: exit status 1 preserved' || bad "timeout log: exit $rc, wanted 1"

  # B: the NEGATIVE control, with a positive witness. "no block printed" is
  # also what measuring nothing looks like (fm4p), so require the run to prove
  # it read all three packages before believing its silence.
  run_arm clean.log 0 -timeout 25m
  case $out in
    *'THE TEST CLOCK EXPIRED'*) bad 'clean log: timeout block printed with no panic in the log' ;;
    *) ok 'clean log: no timeout block' ;;
  esac
  case $out in
    *'3 package(s) timed, 0 over'*) ok 'clean log: witness — 3 packages parsed, none slow' ;;
    *) bad 'clean log: no witness line; the parse may have matched nothing' ;;
  esac
  case $out in
    *'SLOW PACKAGE'*) bad 'clean log: slow warning on a 93.7s package' ;;
    *) ok 'clean log: no slow warning under the line' ;;
  esac

  # C: over the visibility line, green. The warning must fire and name both
  # the package and its seconds.
  run_arm slow.log 0 -timeout 25m
  case $out in
    *'SLOW PACKAGE(S)'*'github.com/ranger360ai/posse/internal/rhq took 549.3s'*) ok 'slow log: named package and seconds' ;;
    *) bad 'slow log: no slow warning naming the package and seconds' ;;
  esac
  case $out in
    *'2 package(s) timed, 1 over'*) ok 'slow log: witness — 1 package over the line' ;;
    *) bad 'slow log: wrong or missing witness line' ;;
  esac

  # D: the shapes go actually emits. A suffixed duration must still parse (it
  # did not, first time round: field 3 was compared whole and "0.4s [no tests
  # to run]" fell through, so a real `-run` pass reported no times at all), a
  # cached package must not be counted, and a coverage suffix in its own field
  # must not hide the seconds in front of it.
  run_arm shapes.log 0 -timeout 25m
  case $out in
    *'2 package(s) timed, 1 over'*) ok 'go output shapes: suffixed and coverage lines parsed, cached and no-test-files skipped' ;;
    *) bad "go output shapes: wrong witness — $(printf '%s' "$out" | grep 'package(s) timed')" ;;
  esac
  case $out in
    *'internal/rhq took 640.0s'*) ok 'go output shapes: seconds read past a coverage field' ;;
    *) bad 'go output shapes: coverage-suffixed package not reported slow' ;;
  esac

  # E: the budget column is the COMMAND'S -timeout, not a number this script
  # keeps. Without this arm the whole "one number, and the pin can see it"
  # claim is unpinned: a hardcoded 25m would look identical on every other arm.
  run_arm clean.log 0 -timeout 25m
  case $out in
    *'against the -timeout of 1500s per package'*) ok 'budget read from the command: -timeout 25m -> 1500s' ;;
    *) bad "budget not read from the command: $(printf '%s' "$out" | grep 'package times')" ;;
  esac
  run_arm clean.log 0 -timeout=8m
  case $out in
    *'against the -timeout of 480s per package'*) ok 'budget read from the -timeout=8m spelling' ;;
    *) bad "the -timeout=<v> spelling was not read: $(printf '%s' "$out" | grep 'package times')" ;;
  esac

  # F: a command with NO -timeout is go's 10m default, and saying so is the
  # condition ranger-base-2ggb closed. A script that silently assumed a budget
  # here would report a comfortable percentage of a ceiling nobody set.
  run_arm clean.log 0
  case $out in
    *"DEFAULT 600s per package"*) ok 'no -timeout: reported against the 600s default' ;;
    *) bad "no -timeout: not reported as the default: $(printf '%s' "$out" | grep 'package times')" ;;
  esac
  case $out in
    *'carries no -timeout'*) ok 'no -timeout: warned about it' ;;
    *) bad 'no -timeout: no warning' ;;
  esac

  # G: a status this script could not produce by accident, to prove it is the
  # command's verdict being returned and not a hardcoded 0/1.
  run_arm clean.log 7 -timeout 25m
  [ "$rc" = 7 ] && ok 'exit status 7 passed through' || bad "exit status: got $rc, wanted 7"

  # H: the command is run with the arguments it was given, plus `-count=1` on a
  # full suite that spelled no -count, and NOTHING ELSE — nothing dropped,
  # nothing reordered, nothing added to a line that is not a suite. The
  # Makefile recipe is what suitetimeout_qa_test.go reads, so what runs has to
  # be the command that pin sees with one known word on the end of it.
  #
  # Until ranger-base-y587i this arm read "untouched", and the whole of this
  # file's contract was that it added nothing at all. What changed that is
  # measured and not stylistic: a suite without -count=1 hands cmd/go a 2.95 GB
  # testlog to store and re-read, which cost 8,900 MB of driver heap and 1031s
  # against 58 MB and 281s, and the recipe cannot reach a suite line typed
  # anywhere but the recipe (scripts/suite-lock.sh's suite_lock_argv). So the
  # claim narrowed from "adds nothing" to "adds this one flag, in this one
  # place, and only to the argvs the queue would take a slot for" — three rows,
  # because the first on its own is satisfied by a wrapper that bolts the flag
  # onto everything.
  #
  # `$(<file)` and a bash substitution, not `$(tr … < file)` (ranger-base-t07yx):
  # a `tr` that is signalled or cannot be exec'd made this arm report the argv
  # as REWRITTEN — measured, with a dying `tr` on PATH it printed
  # "FAIL argv was rewritten: " over an argv file that was perfectly correct.
  # $(<…) drops the trailing newline, so the wanted string loses its trailing
  # space too.
  argv_of() { local s; s=$(<"$tmp/argv"); printf '%s' "${s//$'\n'/ }"; }
  argv_seen=$(argv_of)
  if [ "$argv_seen" = "test -timeout 25m ./... -count=1" ]; then
    ok 'the suite runs with the argv it was given plus -count=1, and nothing else'
  else
    bad "argv was rewritten: $argv_seen"
  fi

  # H2: the CONTROL. A `-run` filter is not a suite, takes no slot, and must
  # reach `go test` exactly as typed — a flag added to one of those would put
  # `-count=1` on every door in `make tree-check`, each of which is a run a
  # person does while thinking.
  run_arm clean.log 0 -timeout 25m -run TestFoo
  argv_seen=$(argv_of)
  if [ "$argv_seen" = "test -timeout 25m -run TestFoo ./..." ]; then
    ok 'a filtered run is passed through unchanged'
  else
    bad "a filtered run was rewritten: $argv_seen"
  fi

  # H3: and a caller who spelled the flag gets their own line back, once. A
  # second -count appended behind the first is the one go reads, so a
  # duplicating wrapper silently decides what the caller asked.
  run_arm clean.log 0 -timeout 25m -count=1
  argv_seen=$(argv_of)
  if [ "$argv_seen" = "test -timeout 25m -count=1 ./..." ]; then
    ok 'a -count the caller spelled is not duplicated'
  else
    bad "a spelled -count was rewritten: $argv_seen"
  fi


  # I: the DISK line is printed BEFORE the packages, on every run, and carries
  # a number df actually produced rather than a placeholder.
  run_arm clean.log 0 -timeout 25m
  local disk_ok=0 mb= rest= want_mnt= got_mnt= df_out= df_row=
  if line_after 'test-times: DISK: '; then
    mb=${seen%% *}
    rest=${seen#* }
    case $rest in
      'MB free on '?*' — t.TempDir'*) digits "$mb" && disk_ok=1 ;;
    esac
  fi
  if [ "$disk_ok" = 1 ]; then
    ok 'disk: the preflight line names free MB, the filesystem and what fills it'
  else
    bad 'disk: no DISK line naming free MB, the filesystem and t.TempDir'
    dump_out
  fi

  # …and it is df's reading, not a constant. Cross-checked on the MOUNT POINT
  # rather than on the megabytes: the filesystem behind $TMPDIR does not move
  # under a running suite, while its free bytes do — a tolerance on the number
  # would be exactly the box-mood red this script exists to avoid. That the
  # number is a number and that it is compared to the floor are arms I and J.
  #
  # NEITHER SIDE OF THIS COMPARISON MAY BE PARSED BY A FORK (ranger-base-t07yx).
  # This arm used to read the mount point out of $out with
  # `printf | sed -n | head -1`, one line below the two conditions 0b5c1c4 had
  # just de-forked for exactly this reason, and it was measured failing in the
  # same way: with a `sed` on PATH whose body is `kill -TERM $$`, ONE run of
  # this self-test printed the arm above as ok and this one as "the line names
  # ''". The apparatus had failed and the arm called the script wrong.
  #
  # The rule the whole file now follows: RUN the thing under test — df here,
  # since asking the box is the measurement — but decide with bash's own
  # `${...}`, so nothing between the bytes and the verdict can be signalled or
  # fail to exec.
  #
  # Parsing df here in bash rather than with mount_of()'s awk also makes this a
  # genuinely independent reading. The old line used awk with the same NR==2
  # && NF>=2 { print $NF } expression the product code uses, so an awk that
  # agreed with itself was most of what this arm proved.
  want_mnt=
  df_out=$(df -kP "${TMPDIR:-/tmp}" 2>/dev/null)
  df_row=${df_out#*$'\n'}      # drop the header line
  if [ "$df_row" != "$df_out" ]; then
    df_row=${df_row%%$'\n'*}   # …and keep only the first filesystem
    want_mnt=${df_row##* }      # -P guarantees the mount point is last
  fi
  got_mnt=
  if line_after 'test-times: DISK: '; then
    rest=${seen#*' MB free on '}
    [ "$rest" != "$seen" ] && got_mnt=${rest%%' — '*}
  fi
  if [ -z "$want_mnt" ]; then
    # Said as an apparatus failure, not as a property failure, because that
    # distinction is the entire point of this block: df produced no table, so
    # this arm did not test the DISK line at all.
    bad 'disk: df printed no table for $TMPDIR — THIS ARM DID NOT RUN; nothing was learned about the DISK line'
    dump_out
  elif [ "$got_mnt" = "$want_mnt" ]; then
    ok "disk: the line names the filesystem df attributes \$TMPDIR to ($want_mnt)"
  else
    bad "disk: the line names '$got_mnt'; df says \$TMPDIR is on '$want_mnt'"
    dump_out
  fi

  # I2: and what that number is NOT (ranger-base-akk9f). The free space df
  # reports is the DEVICE's; a per-user quota on the same filesystem binds
  # sooner and df cannot see it, which is how a quota red reached a reader with
  # "5915 MB free" printed above it and no other word said. Matched on the half
  # both branches share, since the line names the mount option where
  # /proc/mounts has one and falls back to the generic sentence where it does
  # not.
  case $out in
    *'test-times: DISK: that is the DEVICE'*) ok 'disk: the preflight says its number is the device, not a quota' ;;
    *) bad 'disk: the preflight prints free space with no word that a quota binds sooner'; dump_out ;;
  esac

  # I3: and the OTHER column (ranger-base-vw1cp). A tmpfs mounted with
  # `nr_inodes=` runs out of inodes before it runs out of bytes — MEASURED
  # 2026-11-11, 6936 of 1048576 free while the byte line read 80% — so the
  # preflight takes both readings and this arm requires the second one.
  #
  # The INDEPENDENT reading is taken here the way arm I2 takes the mount
  # point: df is run, because asking the box is the measurement, and the
  # verdict is bash's own — no fork between the bytes and the answer. It
  # cross-checks the BRANCH and not the number: /tmp churns under sibling
  # seats between df and the script's own df, and a tolerance on a moving
  # number would be exactly the box-mood red this file exists to avoid.
  #
  # Two branches, and both are live on this box: /tmp is a tmpfs with a
  # table, and /home — where GOCACHE sits — is a filesystem that allocates
  # inodes as it goes and prints `0 0 0 -`.
  #
  # ifree_reading <path> is this arm's own independent reading, mirroring
  # free_inodes()'s "0 0 0 is no table at all" rule without calling it, so
  # this and I4 below test the product's rule rather than agreeing with it
  # by construction. Pulled out to a function because I4 needs the same
  # reading over a second path.
  ifree_reading() {
    local path=$1 d h r fcol= ucol= v i=0
    local -a hf=() rf=()
    d=$(LC_ALL=C df -iP "$path" 2>/dev/null)
    r=${d#*$'\n'}
    [ "$r" != "$d" ] || return 0
    h=${d%%$'\n'*}
    r=${r%%$'\n'*}
    read -ra hf <<<"$h"
    read -ra rf <<<"$r"
    while [ "$i" -lt "${#hf[@]}" ]; do
      case ${hf[$i]} in
        IFree|ifree) fcol=$i ;;
        IUsed|iused) ucol=$i ;;
      esac
      i=$((i + 1))
    done
    [ -n "$fcol" ] || return 0
    v=${rf[$fcol]-}
    case $v in ''|*[!0-9]*) return 0 ;; esac
    # the dynamic-inode spelling: a table of zero is no table at all
    if [ -n "$ucol" ] && [ "$v" = 0 ] && [ "${rf[$ucol]-}" = 0 ]; then
      return 0
    fi
    printf '%s' "$v"
  }

  local want_ifree=
  want_ifree=$(ifree_reading "${TMPDIR:-/tmp}")

  run_arm clean.log 0 -timeout 25m
  local inode_line_ok=0
  if [ -n "$want_ifree" ]; then
    case $out in
      *'test-times: DISK: '[0-9]*' free inodes on '*' — t.TempDir'*) inode_line_ok=1 ;;
    esac
    if [ "$inode_line_ok" = 1 ]; then
      ok 'inodes: the preflight takes the inode reading this filesystem can give'
    else
      bad "inodes: df -iP says \$TMPDIR has $want_ifree free inodes and no DISK line names a count"
      dump_out
    fi
  else
    case $out in
      *'test-times: DISK: no inode reading for '*'this filesystem accounts no inodes'*)
        ok 'inodes: the preflight takes the inode reading this filesystem can give (none here, and it says so)' ;;
      *)
        bad 'inodes: this filesystem accounts no inodes and the preflight neither said so nor printed a count'
        dump_out ;;
    esac
  fi

  # …and the floor, both ways, for arm J's reason: "no warning" is also what a
  # floor nobody consults looks like. Where there is no reading there is
  # nothing to be below, and silence IS the property — so that branch asserts
  # silence under a floor no filesystem could clear.
  DISK_FLOOR_INODES=1 run_arm clean.log 0 -timeout 25m
  case $out in
    *'FREE INODES BELOW THE'*) bad 'inodes floor: warned with the floor at 1 inode' ;;
    *) ok 'inodes floor: silent above the floor' ;;
  esac
  DISK_FLOOR_INODES=999999999 run_arm clean.log 0 -timeout 25m
  if [ -n "$want_ifree" ]; then
    case $out in
      *'FREE INODES BELOW THE 999999999 FLOOR'*) ok 'inodes floor: warns below the floor, and quotes the floor it used' ;;
      *) bad 'inodes floor: no warning with the floor above any real table — the floor is not consulted'; dump_out ;;
    esac
    case $out in
      *'Running anyway'*) ok 'inodes floor: says it is running anyway' ;;
      *) bad 'inodes floor: does not say the run continues' ;;
    esac
  else
    case $out in
      *'FREE INODES BELOW THE'*) bad 'inodes floor: warned about a table this filesystem does not have' ;;
      *) ok 'inodes floor: warns below the floor, and quotes the floor it used (no table here: asserts silence instead)' ;;
    esac
    ok 'inodes floor: says it is running anyway (no table here: nothing to say it about)'
  fi

  # I4: the zero-zero branch of free_inodes()'s own rule, which I3 above
  # never reaches (ranger-base-nr3qf finding 3, escaped from
  # ranger-base-vw1cp). I3 drives the real script over $TMPDIR, and on
  # every box this harness has run on that is the has-a-table branch; the
  # stub `go` every arm in this file hands disk_preflight has never named a
  # real GOCACHE, so the preflight's SECOND filesystem — the one the
  # comment above I3 already names as the no-table one — never appears in
  # `$out` at all. A mutant at free_inodes's zero-zero line is invisible to
  # `--self-test` under the default $TMPDIR for exactly that reason.
  #
  # So this arm hands the stub the one real answer the one call that
  # matters needs — the real `go` on this seat's own PATH, answering `env
  # GOCACHE` for itself — and nothing else: REAL_GOCACHE is exported for
  # this run_arm call alone (a bash simple-command prefix assignment,
  # restored after), so every other arm in this file still drives the
  # fictional go it has always driven.
  local real_cache=
  if command -v go >/dev/null 2>&1; then
    real_cache=$(go env GOCACHE 2>/dev/null)
    [ -n "$real_cache" ] && [ -d "$real_cache" ] || real_cache=
  fi
  if [ -z "$real_cache" ]; then
    bad 'inodes: no real `go env GOCACHE` directory found — this arm has nothing to point the preflight at'
  else
    local cache_want_ifree=
    cache_want_ifree=$(ifree_reading "$real_cache")
    REAL_GOCACHE=$real_cache run_arm clean.log 0 -timeout 25m
    if [ -n "$cache_want_ifree" ]; then
      case $out in
        *'test-times: DISK: '[0-9]*' free inodes on '*'the go build cache'*)
          ok 'inodes: the preflight takes the real inode reading for the go build cache' ;;
        *)
          bad "inodes: df -iP says the real GOCACHE ($real_cache) has $cache_want_ifree free inodes and no DISK line names a count for it"
          dump_out ;;
      esac
    else
      case $out in
        *'test-times: DISK: no inode reading for '*'the go build cache'*)
          ok 'inodes: the preflight takes the real inode reading for the go build cache (none here, and it says so)' ;;
        *)
          # THE ASSERTION THIS ARM EXISTS FOR: the real GOCACHE accounts no
          # inodes and the preflight must say so rather than print a count —
          # exactly what dropping the zero-zero guard at free_inodes's line
          # 286 stops it from doing.
          bad 'inodes: the real go build cache filesystem accounts no inodes and the preflight neither said so nor printed a count for it'
          dump_out ;;
      esac
    fi
  fi

  # J: the floor. BOTH arms, because "no warning" is also what a floor that is
  # never consulted looks like: the same fixture, the same box, the same free
  # space, and only the floor moved.
  DISK_FLOOR_MB=1 run_arm clean.log 0 -timeout 25m
  case $out in
    *'DISK BELOW THE'*) bad 'disk floor: warned with the floor at 1 MB' ;;
    *) ok 'disk floor: silent above the floor' ;;
  esac
  DISK_FLOOR_MB=999999999 run_arm clean.log 0 -timeout 25m
  case $out in
    *'DISK BELOW THE 999999999 MB FLOOR'*) ok 'disk floor: warns below the floor, and quotes the floor it used' ;;
    *) bad 'disk floor: no warning with the floor above any real disk — the floor is not consulted' ;;
  esac
  case $out in
    *'Running anyway'*) ok 'disk floor: says it is running anyway' ;;
    *) bad 'disk floor: does not say the run continues' ;;
  esac

  # J2: the MEM line and ITS floor (ranger-base-vqcsv), in arm J's shape and
  # for arm J's reason — a floor nobody consults and a floor that always fires
  # look the same from one run, so both directions are asserted with only the
  # floor moved.
  #
  # AND THEN THROUGH THE SEAM, which arm J has no equivalent of and needs none:
  # a filesystem can be made to look full with a floor, but a box cannot be made
  # to have no /proc/meminfo. So the three paths this guard has — a real
  # reading, an absent one, and one in units it will not read — are driven by
  # pointing MEM_MEMINFO at a fixture, and the darwin sentence is tested on the
  # linux box that will never show it.
  #
  # The REAL reading first, whatever platform this is. Both numbers are
  # required to be numbers and to stand in the one relation a box can be in —
  # a box cannot have more memory available than it has — because the mutation
  # that found this arm wanting zeroed the TOTAL and every earlier draft of it
  # passed: the available column was real, the line matched, and nothing read
  # the other half.
  local mem_fixture="$tmp/meminfo"
  printf 'MemTotal:       28494748 kB\nMemFree:         1234567 kB\nMemAvailable:   22137412 kB\n' > "$mem_fixture"
  run_arm clean.log 0 -timeout 25m
  local mem_ok=0 mem_avail= mem_total= mem_rest=
  if [ -r "$MEM_MEMINFO" ]; then
    if line_after 'test-times: MEM: '; then
      mem_avail=${seen%% *}
      mem_rest=${seen#* }
      case $mem_rest in
        'MB available of '*' MB — the whole box'*)
          mem_total=${mem_rest#MB available of }
          mem_total=${mem_total%% *}
          if digits "$mem_avail" && digits "$mem_total" &&
            [ "$mem_total" -gt 0 ] && [ "$mem_avail" -le "$mem_total" ]; then
            mem_ok=1
          fi
          ;;
      esac
    fi
    if [ "$mem_ok" = 1 ]; then
      ok 'mem: the preflight line names available MB, the total, and whose box it is'
    else
      bad 'mem: no MEM line naming a real available MB out of a real total'
      dump_out
    fi
  else
    case $out in
      *'MEM: no memory reading on this platform'*)
        ok 'mem: the preflight line names available MB, the total, and whose box it is (no reading here: asserts the sentence instead)' ;;
      *)
        bad 'mem: this platform has no meminfo and the preflight neither said so nor took a reading'
        dump_out ;;
    esac
  fi

  # ...then the two paths NO box can show on its own, driven through the seam:
  # a reading that is absent, and one whose units column is not the kB every
  # kernel writes. Both must produce the sentence and never a number — a zero
  # printed here would clear every floor below it.
  MEM_MEMINFO="$tmp/no-such-meminfo" run_arm clean.log 0 -timeout 25m
  case $out in
    *'MEM: no memory reading on this platform'*) ok 'mem: a missing reading is a sentence, not a zero' ;;
    *) bad 'mem: a missing meminfo did not produce the no-reading sentence'; dump_out ;;
  esac
  printf 'MemTotal:       28494748 pages\nMemAvailable:   22137412 pages\n' > "$tmp/meminfo-odd"
  MEM_MEMINFO="$tmp/meminfo-odd" run_arm clean.log 0 -timeout 25m
  case $out in
    *'MEM: no memory reading on this platform'*) ok 'mem: a reading in units this file cannot read is a sentence, not a wrong number' ;;
    *) bad 'mem: a non-kB units column was read as a number anyway'; dump_out ;;
  esac
  # ...and that the numbers printed are the ones the reading carried, rather
  # than anything this script decided: 28494748 kB is 27826 MB, 22137412 is
  # 21618. A line that quotes its source wrongly is the class the inode column
  # was reading for free_inodes, one file over.
  MEM_MEMINFO="$mem_fixture" run_arm clean.log 0 -timeout 25m
  case $out in
    *'test-times: MEM: 21618 MB available of 27826 MB — the whole box'*)
      ok 'mem: the two numbers are the reading, converted and not invented' ;;
    *) bad 'mem: the MEM line does not carry the fixture it was given'; dump_out ;;
  esac
  # ...and the floor is read against the READING and not against the box, so a
  # fixture above a high floor stays silent while the same fixture below it
  # warns.
  MEM_MEMINFO="$mem_fixture" MEM_FLOOR_MB=999999999 run_arm clean.log 0 -timeout 25m
  case $out in
    *'MEMORY BELOW THE 999999999 MB FLOOR'*) ok 'mem floor: a fixture under the floor warns, on any platform' ;;
    *) bad 'mem floor: the floor is not consulted against the reading'; dump_out ;;
  esac

  # ...and the silent direction over the same fixture, so "silent" and "warns"
  # are one fixture apart and not one platform apart.
  MEM_MEMINFO="$mem_fixture" MEM_FLOOR_MB=1 run_arm clean.log 0 -timeout 25m
  case $out in
    *'MEMORY BELOW THE'*) bad 'mem floor: warned with the floor at 1 MB' ;;
    *) ok 'mem floor: silent above the floor' ;;
  esac
  # ...and what the warning has to SAY, which is the half that earns it: the
  # symptom nothing else reports, and where to look. Over the fixture, so these
  # read the same on a box with no reading of its own.
  MEM_MEMINFO="$mem_fixture" MEM_FLOOR_MB=999999999 run_arm clean.log 0 -timeout 25m
  case $out in
    *'MEMORY BELOW THE 999999999 MB FLOOR'*) ok 'mem floor: warns below the floor, and quotes the floor it used' ;;
    *) bad 'mem floor: no warning with the floor above any real box — the floor is not consulted' ;;
  esac
  case $out in
    *'Running anyway'*) ok 'mem floor: says it is running anyway' ;;
    *) bad 'mem floor: does not say the run continues' ;;
  esac
  case $out in
    *'so may a seat that vanishes while it runs'*) ok 'mem floor: names the symptom that reports itself as nothing' ;;
    *) bad 'mem floor: does not say what an out-of-memory box looks like from the outside' ;;
  esac
  case $out in
    *'scripts/suite-lock.sh --status'*) ok 'mem floor: sends the reader to the holders as well as to ps' ;;
    *) bad 'mem floor: does not name how to find who holds the box' ;;
  esac
  case $out in
    *"operator's call"*) ok 'mem floor: names the stopping as the operator call, not the script'"'"'s' ;;
    *) bad 'mem floor: does not say whose call it is to stop something' ;;
  esac

  # K: the ENOSPC block, which is the whole bead. It must fire, count the
  # ENOSPC lines rather than the tests, and leave the exit status alone.
  run_arm enospc.log 1 -timeout 25m
  case $out in
    *'THE DISK RAN OUT'*'2 failure(s) said "no space left on device"'*) ok 'enospc: block printed and ENOSPC failures counted' ;;
    *) bad 'enospc: no block naming the count' ;;
  esac
  case $out in
    *'2 failing test(s) in total'*) ok 'enospc: the run total is reported beside the ENOSPC count' ;;
    *) bad 'enospc: no total-reds line' ;;
  esac
  case $out in
    *"operator call this script will not make"*) ok 'enospc: names the cleanup as the operator call, not the script'"'"'s' ;;
    *) bad 'enospc: does not say who clears the disk' ;;
  esac
  # ...and the inode column beside the byte one (ranger-base-vw1cp). A full
  # inode table is reported ENOSPC too, and this block's own advice — `df -h`,
  # `du` on GOCACHE — answers that the box has room, which is the shape
  # ranger-base-akk9f named one errno over: an explainer that is wrong about
  # its own box teaches the reader to stop reading it.
  case $out in
    *'df -i "${TMPDIR:-/tmp}"'*) ok 'enospc: sends the reader to the inode column too' ;;
    *) bad 'enospc: advice reads only bytes, where `df -h` answers that the box has room'; dump_out ;;
  esac
  [ "$rc" = 1 ] && ok 'enospc: exit status 1 preserved' || bad "enospc: exit $rc, wanted 1"

  # K2: the quota block (ranger-base-akk9f). Same shape, other errno — and the
  # arm that carries the bead is the DISCRIMINATION, not the count: an EDQUOT
  # log reported as a full filesystem sends the reader to `df`, which shows a
  # device with room, and what they learn there is that this script is wrong
  # about its own box.
  run_arm edquot.log 1 -timeout 25m
  case $out in
    *'THE DISK QUOTA RAN OUT'*'2 failure(s) said "disk quota exceeded"'*) ok 'edquot: block printed, and both cases of the spelling counted' ;;
    *) bad 'edquot: no block naming the count'; dump_out ;;
  esac
  case $out in
    *'THE DISK RAN OUT'*) bad 'edquot: reported as ENOSPC — a quota red sent to `df`, where it looks fine' ;;
    *) ok 'edquot: not reported as a full filesystem' ;;
  esac
  case $out in
    *'`df` WILL LOOK FINE'*) ok 'edquot: says df cannot see it' ;;
    *) bad 'edquot: does not say df cannot see a quota' ;;
  esac
  case $out in
    *'BOX-WIDE budget'*) ok 'edquot: says the quota is shared, so a sibling seat can red your arm' ;;
    *) bad 'edquot: does not say whose writes spend the quota' ;;
  esac
  case $out in
    *'TMPDIR and not GOTMPDIR'*) ok 'edquot: names the one variable that moves a run off the quota' ;;
    *) bad 'edquot: no workaround, or it names GOTMPDIR' ;;
  esac
  case $out in
    *"operator call this script will not make"*) ok 'edquot: names the cleanup as the operator call here too' ;;
    *) bad 'edquot: does not say who clears the quota' ;;
  esac
  # ranger-base-jp25i: the four arms over WHICH holder the block names. The
  # block had one command and it censused `posse-testhome-*`, which MEASURED
  # 2026-12-28 at a real refusal was ~2.3M of the 9.1G that had run out — so
  # every arm above passed over advice that pointed at 0.02% of the problem.
  case $out in
    *'du -sh "${TMPDIR:-/tmp}"/* 2>/dev/null | sort -h | tail'*) ok 'edquot: censuses the whole directory, not one glob' ;;
    *) bad 'edquot: the only census is a glob — the holder is usually not a testhome'; dump_out ;;
  esac
  case $out in
    *'go-build* IS THE OTHER HOLDER'*) ok 'edquot: names go-build* as the other recurring holder' ;;
    *) bad 'edquot: does not name the leaked cmd/go work dir, the 2-3G holder on a box where suites get killed' ;;
  esac
  # The readings, by the two spellings a reader would otherwise get wrong: a
  # cwd-only check reads "dead" for a live run, and `-newermt "-20 minutes"`
  # prints nothing at all under the bfs on a seat's PATH — the same empty a
  # dead dir prints. An arm per spelling, because either one alone turns this
  # advice into "go ahead and delete a live suite's work dir".
  case $out in
    *'all five of these readings EMPTY'*) ok 'edquot: the liveness test is all five readings, not one' ;;
    *) bad 'edquot: names the go-build holder without the readings that tell a dead one from a live one' ;;
  esac
  case $out in
    *'find "$d" -type f -mmin -20'*) ok 'edquot: the freshness reading is -mmin, which the bfs on PATH accepts' ;;
    *) bad 'edquot: freshness reading missing or spelled -newermt, which bfs refuses while printing nothing'; dump_out ;;
  esac
  case $out in
    *'TAKE IT AFTER YOUR OWN RUN HAS ENDED'*) ok 'edquot: says a clean exit releases the failing run'"'"'s own work dirs' ;;
    *) bad 'edquot: does not say the census blames live bytes if taken before the run ends' ;;
  esac
  [ "$rc" = 1 ] && ok 'edquot: exit status 1 preserved' || bad "edquot: exit $rc, wanted 1"

  # K3: and the other way round, over krra's own fixture. A quota header on a
  # full filesystem is the same error mirrored: advice about a budget the box
  # does not have, on a run where `df` would have answered the question.
  run_arm enospc.log 1 -timeout 25m
  case $out in
    *'THE DISK QUOTA RAN OUT'*) bad 'enospc: reported as a quota too — the two errnos are not separated' ;;
    *) ok 'enospc: not reported as a quota' ;;
  esac

  # L: the negative control for both new blocks, over a log with neither
  # string in it. A block that fires on a clean run is worse than none.
  run_arm clean.log 0 -timeout 25m
  case $out in
    *'THE DISK RAN OUT'*) bad 'clean log: ENOSPC block printed with no ENOSPC in the log' ;;
    *) ok 'clean log: no ENOSPC block' ;;
  esac
  case $out in
    *'THE DISK QUOTA RAN OUT'*) bad 'clean log: quota block printed with no EDQUOT in the log' ;;
    *) ok 'clean log: no quota block' ;;
  esac
  case $out in
    *'REPORTED MISSING FROM std'*) bad 'clean log: std-break block printed on a clean log' ;;
    *) ok 'clean log: no std-break block' ;;
  esac

  # M: the build failure that reads as a broken toolchain. It must quote the
  # offending line, so the reader can see it is the same one they just read.
  run_arm stdbreak.log 1 -timeout 25m
  case $out in
    *'A STD PACKAGE WAS REPORTED MISSING FROM std'*'package iter is not in std'*) ok 'std break: block printed and the compiler line quoted' ;;
    *) bad 'std break: no block quoting the offending line' ;;
  esac
  case $out in
    *'before touching the toolchain'*) ok 'std break: sends the reader to re-run, not to reinstall go' ;;
    *) bad 'std break: no re-run advice' ;;
  esac

  # S: the run announces its own pid, because the alternative to knowing it is
  # a `pgrep` that lists every session's suite (which is how both 2026-09-02
  # runs died). The arm requires the REAL pid of the run, not the word "pid":
  # a line reading "$$" verbatim would satisfy any looser match.
  run_arm clean.log 0 -timeout 25m
  local pid_ok=0 pid=
  if line_after 'this run is pid '; then
    pid=${seen%% *}
    rest=${seen#* }
    # The same pid twice: the line is useless if the number it tells you to
    # kill is not the number it says the run is, and the ERE this replaces
    # matched two unrelated integers.
    case $rest in
      "— stop it with \`kill $pid\`"*) digits "$pid" && pid_ok=1 ;;
    esac
  fi
  if [ "$pid_ok" = 1 ]; then
    ok 'run line: names a real pid, the same one, and how to stop this run'
  else
    bad 'run line: no pid line naming one real pid and the kill for it'
    dump_out
  fi
  case $out in
    *'never with a `pkill -f` pattern'*) ok 'run line: says why a pattern kill is wrong here' ;;
    *) bad 'run line: does not warn off pkill' ;;
  esac

  # N: the outside signal, child arm (ranger-base-6nx72) — the 21:43Z shape,
  # where `go test` is killed and this script lives to read 128+15 off the
  # pipeline. The stub really signals itself: nothing here simulates a status.
  local before after
  # The record does not exist until something writes it, and `wc -c <` on a
  # missing file is a redirection error the `|| echo 0` never sees.
  record_size() { if [ -f "$tmp/signal.log" ]; then wc -c < "$tmp/signal.log"; else echo 0; fi; }
  before=$(record_size)
  STUB_SIGNAL=self run_arm clean.log 0 -timeout 25m
  case $out in
    *'ENDED BY A SIGNAL FROM OUTSIDE'*'SIGTERM to the go test child'*) ok 'signal child: block printed and names the signal and what it hit' ;;
    *) bad 'signal child: no block naming SIGTERM and the child' ;;
  esac
  case $out in
    *'THIS IS NOT A SUITE RESULT'*) ok 'signal child: refuses the run as a suite result' ;;
    *) bad 'signal child: does not say the run is not a result' ;;
  esac
  [ "$rc" = 143 ] && ok 'signal child: exit status 143 preserved' || bad "signal child: exit $rc, wanted 143"
  case $out in
    *'when the trap RAN'*) bad 'signal child: hedges a clock that is exact — the pipeline returned at the signal' ;;
    *) ok 'signal child: reports its elapsed without the trap caveat' ;;
  esac
  after=$(record_size)
  [ "$after" -gt "$before" ] && ok 'signal child: the record grew' || bad 'signal child: nothing was written to the record'
  # The last of the arms that forked to decide (ranger-base-7hx87): `read -d ''`
  # slurps the record with a builtin, so a grep that is signalled or cannot be
  # exec'd can no longer report the record empty. It returns 1 at EOF with the
  # record read, which is why its status is not the test.
  local record=
  IFS= read -r -d '' record < "$tmp/signal.log" 2>/dev/null
  # ANCHORED AT THE START OF A LINE, and that is the whole arm. The record's
  # second half is `ps -Awwo args=` — every command line on the box — so a bare
  # substring test is satisfied by any process whose argv happens to quote the
  # marker, this arm's own reader included: deleting the `-- full process table`
  # header left the arm green while a shell running `grep 'full process table'`
  # sat in the dump (measured 2026-09-03). ps cannot put a newline in a row, so
  # a line that STARTS with the header is one this script wrote.
  if [[ $record == *$'\n''-- full process table'$'\n'* &&
        $record == *$'\n''-- possible senders'* ]]; then
    ok 'signal child: the record holds a process table and a suspect section'
  else
    bad 'signal child: the record has no process table'
  fi

  # O: the wrapper arm — the ceiling shape, where this script is signalled
  # while the child runs on. Only the trap can fire, and it fires LATE by
  # design; the arm proves it fires at all and that the signal is re-raised
  # rather than swallowed (a wrapper that survived its own TERM would report a
  # green suite to make, which is the whole failure this bead is about).
  # The arm ends with a job dying of TERM, and this shell announces that on
  # its own stderr ("… Terminated: 15 …"). The arm's own output already goes
  # to $tmp/out, so nothing else can be lost in here.
  { STUB_SIGNAL=parent run_arm clean.log 0 -timeout 25m; } 2>/dev/null
  case $out in
    *'ENDED BY A SIGNAL FROM OUTSIDE'*'SIGTERM to the wrapper'*) ok 'signal wrapper: block printed from the trap' ;;
    *) bad 'signal wrapper: the trap printed no block' ;;
  esac
  case $out in
    *'when the trap RAN'*) ok 'signal wrapper: the elapsed is flagged as the trap clock, not the signal clock' ;;
    *) bad 'signal wrapper: reports a deferred trap clock as the time of death' ;;
  esac
  [ "$rc" = 143 ] && ok 'signal wrapper: the signal is re-raised, not swallowed' || bad "signal wrapper: exit $rc, wanted 143"

  # P: the NEGATIVE control for both arms. A run nobody signalled must print no
  # block and must not touch the record — "no block" is also what a broken
  # detector looks like, so N above is its positive witness and this is the
  # other half.
  before=$(record_size)
  run_arm clean.log 0 -timeout 25m
  case $out in
    *'ENDED BY A SIGNAL FROM OUTSIDE'*) bad 'unsignalled run: signal block printed on a run nobody killed' ;;
    *) ok 'unsignalled run: no signal block' ;;
  esac
  # And the arm that matters more, because it is the common case: a suite with
  # REDS in it exits 1 and has not been signalled by anybody. A detector that
  # fires on any nonzero status would call every failing run a kill.
  run_arm enospc.log 1 -timeout 25m
  case $out in
    *'ENDED BY A SIGNAL FROM OUTSIDE'*) bad 'failing run: a red suite was reported as killed from outside' ;;
    *) ok 'failing run: exit 1 is a red, not a signal' ;;
  esac
  after=$(record_size)
  [ "$after" = "$before" ] && ok 'unsignalled run: the record was not touched' || bad 'unsignalled run: wrote a record with no signal'

  # R: the digest that actually names a sender, fed a table with one in it.
  # The fixture is the real 2026-09-02 shape: a sibling seat's gate shell
  # holding the pkill line in its argv, its PATH naming the persona. Three
  # things have to survive: the line is selected, the seat is read out of the
  # gate path, and the innocent rows are left out.
  local table suspects
  # Verbatim shapes from 2026-09-02: jian-yang's line NAMES test-times.sh
  # (it is what it is killing), dinesh's is a bare `kill <pid>` off a pgrep,
  # 502 is an innocent bystander and 504 is this run itself.
  table="  501 /bin/zsh -c _rgp=; PATH=/Users/x/.config/posse/state/gates/jian-yang/bin:\$PATH; eval 'pgrep -f test-times.sh; pkill -f test-times.sh; pkill -f \"go test -timeout 25m\"'
  502 /Applications/Safari.app/Contents/MacOS/Safari
  503 /bin/zsh -c PATH=/Users/x/.config/posse/state/gates/dinesh/bin; eval 'kill 83782 83846'
  504 bash scripts/test-times.sh /opt/homebrew/bin/go test -timeout 25m ./...
  505 /bin/zsh -c eval 'make test; kill -0 505'"
  # A here-string, not `printf | …` (ranger-base-t07yx): the pipeline forked a
  # printf only to hand over a string this shell already holds, and a printf
  # that cannot be forked under load would empty $suspects and make all three
  # arms below report the digest as naming nobody. signal_suspects itself is
  # the thing under test, so ITS forks stay.
  suspects=$(signal_suspects 505 <<<"$table")
  case $suspects in
    *'seat jian-yang'*) ok 'suspects: the pkill line is selected and its seat named' ;;
    *) bad 'suspects: the pkill line did not name jian-yang' ;;
  esac
  case $suspects in
    *'seat dinesh'*) ok 'suspects: a bare `kill <pid>` line is selected too' ;;
    *) bad 'suspects: the bare kill line was missed' ;;
  esac
  case $suspects in
    *Safari*) bad 'suspects: an unrelated process was listed as a sender' ;;
    *) ok 'suspects: leaves the unrelated rows out' ;;
  esac
  # `ps` catches this digest's own grep in its own pipeline, and a suspect
  # section that names itself on every event teaches the reader to skip it.
  case $(signal_suspects 505 <<<"$table"$'\n''  506 grep -E pkill|kill -|kill [0-9]') in
    *'506'*) bad 'suspects: the digest lists its own grep as a sender' ;;
    *) ok 'suspects: does not name its own grep' ;;
  esac
  # The killer's line NAMES test-times.sh, so "mentions test-times.sh" can
  # never be the exclusion — only this run's own pid can be.
  case $suspects in
    *'pkill -f test-times.sh'*) ok 'suspects: keeps a killer line that names the suite it killed' ;;
    *) bad 'suspects: dropped the killer line because it mentioned test-times.sh' ;;
  esac
  # The command, not the 600 characters of PATH preamble it is buried in.
  case $suspects in
    *'PATH=/Users/x/.config'*) bad 'suspects: quotes the gate preamble instead of the command' ;;
    *) ok 'suspects: quotes the command out of the gate shell, not its preamble' ;;
  esac
  case $suspects in
    *'pid 505'*) bad 'suspects: lists the run itself as its own killer' ;;
    *) ok 'suspects: excludes this run by pid' ;;
  esac

  # Q: the block has to be actionable, not just loud — the two things a
  # reader does next are open the record and stop the run by pid. $out holds
  # the LAST arm's output, so this arm signals a run of its own rather than
  # reading a block that three arms ago left lying around.
  STUB_SIGNAL=self run_arm clean.log 0 -timeout 25m
  case $out in
    *"$tmp/signal.log"*) ok 'signal block: names the record path to open' ;;
    *) bad 'signal block: does not say where the process table went' ;;
  esac
  case $out in
    *'END YOUR OWN'*'Kill the pid the run printed'*) ok 'signal block: says how to end a suite without hitting siblings' ;;
    *) bad 'signal block: does not give the safe way to kill a run' ;;
  esac
  case $out in
    *'A background one is not capped'*) ok 'signal block: does not sell the 600s ceiling that measurement killed' ;;
    *) bad 'signal block: lost the measured statement about the cap' ;;
  esac

  if [ "$fail" = 0 ]; then echo 'test-times --self-test: ok'; else echo 'test-times --self-test: FAILED' >&2; fi
  return "$fail"
}

case ${1:-} in
  --self-test) self_test; exit $? ;;
  '') warn 'usage: scripts/test-times.sh <go test command...>'; exit 2 ;;
esac

# THE ARGV THIS RUN WILL USE (ranger-base-y587i), decided before anything reads
# it: a full suite that spelled no -count gets `-count=1`, and every other argv
# comes back byte-identical. It is FIRST so that one command is what the budget
# is computed from, what the queue stamps, what the signal forensics quote and
# what actually runs — a rewrite after any of those would leave a reader
# comparing a line to a run that was not it.
#
# WHY A WRAPPER ADDS A FLAG AT ALL, when arm H of the self-test below spent
# months holding that it must not: the memory class vqcsv measured is a
# property of the ARGV and not of the recipe, so the Makefile's six lines were
# never the whole population — a suite line typed by hand, or a target written
# next month, reaches this script with the flag missing and nothing downstream
# notices. scripts/suite-lock.sh's suite_lock_argv has the measurements and the
# placement rule; what is promised here is that `-count=1` is the ONLY thing
# that is ever added, which is what arm H now reads.
suite_lock_argv "$@"
set -- ${SUITE_LOCK_ARGV[@]+"${SUITE_LOCK_ARGV[@]}"}

budget=$(budget_of "$@") && explicit=1 || { budget=600; explicit=0; }

# THE LOG LIVES INSIDE A DIR (ranger-base-u1z89). It used to be a bare
# `mktemp` FILE, and this one is the leak that was actually on the box:
# /tmp/posse-test-times.n3Ffyo, 0 bytes, 2026-11-11, from a run that was
# killed past its traps. Every candidate walk in scripts/reap-test-tmp.sh is
# `-type d`, so a file named out of this template matched none of the nine
# classes and nothing would ever have collected it. The dir does match
# posse-scratch (`posse-*`, 120m — 2x the longest -timeout anything here
# carries), which is the same row the self-test's own root at :855 uses.
logd=$(mktemp -d "${TMPDIR:-/tmp}/posse-test-times.XXXXXX") || { warn 'could not create a log file'; exit 1; }
log="$logd/log"
trap 'rm -rf -- "${logd:?}"' EXIT

# WHOSE RUN THIS IS (ranger-base-6nx72). Every session on this box runs a
# suite with a byte-identical argv, so `pgrep -f test-times.sh` answers "which
# suites are running" and NEVER "which one is mine" — on 2026-09-02 one
# `pkill -f` line matched six pids across three sessions and ended all three,
# and a `kill <pid>` off the same pgrep ended a fourth. The pid is printed
# here so the session that started this run can stop THIS run later without
# going back to the process table to guess.
printf 'test-times: this run is pid %s — stop it with `kill %s`, never with a `pkill -f` pattern: every session on this box runs the same argv\n' "$$" "$$"

# The witness for an outside signal (ranger-base-6nx72). SIGNAL_START and
# SIGNAL_CMD are read by signal_capture from whichever arm fires; the traps
# re-raise so that `make` still reports Terminated and the exit status is the
# one it always was — this arm records, it does not swallow.
SIGNAL_START=$(date +%s)
SIGNAL_CMD="$*"
SIGNAL_NUM=""
SIGNAL_WHAT=""
SIGNAL_ELAPSED=0
SIGNAL_LATE=""
trap 'signal_capture "wrapper" 15; explain_signal; trap - TERM; kill -TERM $$' TERM
trap 'signal_capture "wrapper" 1;  explain_signal; trap - HUP;  kill -HUP  $$' HUP

# THE QUEUE (ranger-base-uvzjk), after the pid line and after the traps: a run
# that waits ten minutes for a slot must already have said which pid it is and
# must already be able to record a signal, or the wait is indistinguishable
# from a hang and the forensics have a window with nothing in them. A run that
# is not a full suite is not queued and does not notice this line.
suite_lock_acquire "$@"

# ...and the DISK line AFTER the queue, so its number describes the run that
# is about to start rather than the box as it was when this run got in line.
disk_preflight "$1"

# ...and the MEM line beside it, for the same reason and in the same place: a
# box with no room left is the one condition here that reports itself as
# nothing at all (ranger-base-vqcsv).
mem_preflight

"$@" | tee "$log"
status=${PIPESTATUS[0]}

# The slot goes back the moment `go test` is done. The reporting below reads a
# log file and costs milliseconds, but a slot is a slot: the next suite in the
# queue should not wait on it.
suite_lock_release

# 128+N is a child that died of signal N. `go test` exits 1 for reds and 2 for
# a build error, so nothing in the normal range reaches here.
if [ "$status" -gt 128 ]; then signal_capture "go test child" "$(( status - 128 ))"; fi

report "$log" "$budget" "$explicit"
explain_timeout "$log"
explain_disk "$log"
explain_std_break "$log"
explain_signal

exit "$status"
