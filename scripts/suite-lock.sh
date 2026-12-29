#!/usr/bin/env bash
# suite-lock.sh — at most N full `go test ./...` runs on this box at once
# (ranger-base-uvzjk).
#
# Usage, sourced by a test wrapper:
#     . "$(dirname "$0")/suite-lock.sh"
#     suite_lock_argv "$@"; set -- ${SUITE_LOCK_ARGV[@]+"${SUITE_LOCK_ARGV[@]}"}
#                                  # -count=1 onto a full suite that spelled
#                                  # no -count at all (ranger-base-y587i)
#     suite_lock_acquire "$@"      # blocks until a slot is free, or returns
#     "$@"                         # at once when this argv is not a full suite
#     suite_lock_release
#
#        scripts/suite-lock.sh --self-test    prove the slots work
#        scripts/suite-lock.sh --status       who holds the slots right now
#
# Environment:
#   POSSE_SUITE_SLOTS=2        full suites allowed to run at once. A value
#                              that is not a positive integer is named on one
#                              line and the default is used
#                              (_suite_lock_slots says why)
#   POSSE_SUITE_LOCK_DIR=...   where the slot files live
#                              (default ${XDG_CACHE_HOME:-~/.cache}/posse)
#   POSSE_SUITE_LOCK_POLL=5    seconds between attempts while queued
#   POSSE_SUITE_LOCK_WAIT=3600 seconds a queued run waits before it runs
#                              unserialized and names the holders
#                              (_suite_lock_wait_bound says why)
#   POSSE_SUITE_LOCK=0         run unserialized, and say so on one line
#   POSSE_SUITE_LOCK_HELD      set by an acquire; a nested wrapper reads it
#                              and does not take a second slot
#
# ─── WHY ─────────────────────────────────────────────────────────────────────
#
# MEASURED 2026-09-04 02:35Z (ranger-base-uvzjk, from the post-WindowServer-
# crash sitting). This box carried FIVE concurrent `go test ./...` runs from
# five crew worktrees at once — three bare `go test -timeout 25m ./...`, two
# under scripts/test-times.sh — on 14% free memory with 1.47M pageouts. The
# 1-minute loadavg was 899 against a load-guard ceiling of 60.
# `go run ./cmd/checkorphans` was clean, so none of it was a leak: it was five
# legitimate suites, on eight cores, plus a GUI relaunch storm.
#
# Two costs, and the second is the one that matters. Each suite is already
# 2-3x its solo time when the others are running (one pane reported the root
# package at 551s). And the AGGREGATE trips the load guard against the whole
# FLEET for as long as the suites overlap — so the shop stops hiring at
# exactly the moment five seats are about to free.
#
# `go test ./...` already runs packages in parallel up to GOMAXPROCS, which is
# 8 here. One full suite is sized to the box. Two is deliberate
# over-subscription and the queue's price for not making everyone wait; five
# is the incident. POSSE_SUITE_SLOTS is 2 because ranger-base-uvzjk asked for
# 2 — it is the bead's number, not a measured optimum, and nothing here claims
# otherwise. No load run was made to find a better one: the standing operator
# ruling (2026-08-31) is no load testing on this box.
#
# WHAT IS SERIALIZED, AND WHAT DELIBERATELY IS NOT. A full unfiltered package
# tree — `./...`, `all`, anything ending `/...` — takes a slot. A `-run`
# filter or a named package does not: those are the runs a person does while
# thinking, they are seconds long, and queueing them behind a 20-minute suite
# would make the guard's own cure the thing that stops work.
#
# With ONE named exception, and it is an exception by measurement rather than
# by class: `go test ./internal/treepins` is not seconds long. Its pins have
# the tree as their subject and one of them vets all three of internal/posse's
# arms, so the run costs what a tagged arm that does queue costs — 363.2s
# measured here with a warm build cache, 679.1s cold, and over 327 wall
# readings at or above 60s a median of 393.5s and a longest of 1501.6s
# (MEASURED 2026-10-04, ranger-base-7zng1). suite_lock_wanted names it and
# says why.
#
# flock(2), and never a pidfile or a lock DIRECTORY. This is the launcher
# lock's argument (internal/posse/launchlock.go, ADR 0011 §1) applied to a
# second resource: an flock is held by the open file description, so the
# kernel drops it when the LAST holder of that description dies — crash,
# kill -9, closed pane alike. Release *is* process death, which leaves no
# staleness class to detect and nothing to reap (the LAST holder is not the
# wrapper, and that distinction is the paragraph two below). A `mkdir` lock or
# a pidfile would need a reaper, and a suite that dies under a full disk at
# 02:00 would wedge the queue for everybody until somebody noticed. The
# self-test's kill arm is that claim.
#
# WHY THE LOCK IS TAKEN BY A CHILD AND HELD BY THE SHELL. flock(1) is
# util-linux and absent on macOS, where this runs; python3 is already a
# dependency of this repo's gate path (scripts/bd-argv-gate.py). So the shell
# opens the slot file on fd 9 and a one-line python3 child flocks that
# INHERITED fd. The child exits; the lock does not. flock is per open file
# description, and the child's fd is a dup of the shell's — closing one of
# them releases nothing while the other is open. MEASURED here before this
# script was written: a second process was refused the slot while the parent
# shell slept with only fd 9 open, and took it the moment that shell exited.
#
# The fd is inherited by `go test` and its children too, on purpose. A run
# whose wrapper is killed but whose test tree keeps running is still spending
# the box, and the slot should stay spent until the last of it is gone.
#
# WHICH BUYS LIVENESS AND NOT IDENTITY, and the paragraphs above are about
# the first only (ranger-base-2fgu4). flock has no staleness class: the
# kernel revokes the lock when the last inheritor of the description dies,
# and no snapshot of that decays. But it answers "SOME process holds this",
# never "the process the stamp names holds this" — a separate question, for
# which the stamp is an ordinary pidfile and decays exactly as one. The two
# come apart the moment the wrapper dies before its children do:
#
#   MEASURED 2026-09-04 19:11-19:32Z. A `make test` wrapper (pid 58268) took
#   slot 2 and was SIGKILLed at 19:17Z. `--status` read "slot 2: HELD by pid
#   58268" at 19:26Z and again at 19:32Z. The HELD was true and kernel-owned
#   — a child that inherited fd 9 had outlived the wrapper. The pid printed
#   beside it had been dead for fifteen minutes, and nothing on the box said
#   so, so a slot nobody was using printed the same line as a live suite. On
#   a two-slot box that is half the capacity; and `ps` is denied inside the
#   seatbelt cage (the refusal exits 0), so a seat that noticed could not
#   name what was holding it either.
#
# So the two answers are printed apart now. The kernel's HELD stays the only
# evidence. The stamp's pid is then asked `kill -0`, and the ONE definite
# direction is reported: ESRCH, there is no such process. A pid that answers
# is NOT reported as alive — pid numbers are recycled, so answering proves
# something is alive and never that the holder is (_suite_lock_gone carries
# the rest of that argument). Nothing is reclaimed on the strength of it: the
# paragraph above still governs, the slot stays spent until the last
# inheritor is gone, and what changed is only that the operator can tell
# which of the two they are looking at.
#
# IT NEVER MAKES THE SUITE UNRUNNABLE. No python3 and no flock(1) means one
# warning line and an unserialized run. That is the opposite of the launcher
# lock's rule, and the asymmetry is the point: an unserialized launch
# destroyed session records (rangerhq-9nso), while an unserialized suite only
# makes a box slow. A slow box is recoverable; a crew that cannot run its
# tests is not.

# ---------------------------------------------------------------- primitives

suite_lock_dir() {
	printf '%s' "${POSSE_SUITE_LOCK_DIR:-${XDG_CACHE_HOME:-$HOME/.cache}/posse}"
}

_suite_lock_say() { printf 'suite-lock: %s\n' "$*" >&2; }

# _suite_lock_slots — how many slots this box hands out. POSSE_SUITE_SLOTS is
# read HERE and nowhere else, so every reader gets the same number and a bad
# value is caught once instead of five times. Sets _SUITE_LOCK_SLOTS rather
# than printing it: a command substitution runs in a subshell, where the
# said-it-already flag below could not survive to keep the warning off every
# poll.
#
# A value that is not a positive integer is a typo, and the header's promise —
# IT NEVER MAKES THE SUITE UNRUNNABLE — decides what to do about one: say so
# on one line and use the default. Both spellings were measured on this box
# (ranger-base-jhyiv, from ranger-base-han3i) and both were silent:
#
#   - non-numeric. `seq 1 two` prints nothing, so the sweep tries no slot at
#     all, the acquire queues forever against holders it cannot name, and the
#     waiting line ends at "held by " with nothing after it. `make test` with
#     a typo in this variable hung with no diagnosis.
#   - zero or negative. `seq` counts DOWN when the end is below the start, so
#     POSSE_SUITE_SLOTS=0 iterated i=1 then i=0 and handed out TWO slots
#     (measured: "slot 1 of 0", acquired), and -1 handed out three. A value
#     meant to shut the queue off widened it instead.
#
# Neither is refused, because refusing is the one thing this file may not do.
_suite_lock_slots() {
	local n=${POSSE_SUITE_SLOTS:-2}
	case $n in
	'' | *[!0-9]*) ;;
	*)
		if [ "$n" -ge 1 ]; then
			_SUITE_LOCK_SLOTS=$n
			return 0
		fi
		;;
	esac
	_SUITE_LOCK_SLOTS=2
	if [ -z "${_SUITE_LOCK_SLOTS_SAID:-}" ]; then
		_SUITE_LOCK_SLOTS_SAID=1
		_suite_lock_say "POSSE_SUITE_SLOTS='$n' is not a positive integer — using $_SUITE_LOCK_SLOTS"
	fi
	return 0
}

# _suite_lock_wait_bound — how many seconds a queued acquire waits before it
# runs unserialized instead (ranger-base-og2zi). Sets _SUITE_LOCK_WAIT, for
# _suite_lock_slots' reason, and a bad value is said once and defaulted, for
# the same one.
#
# WHY THERE IS A BOUND. The slot dir is ~/.cache/posse, which every wall and
# every shim grants, so any seat can open both slot files, flock them and
# stay alive — and before this every `make test` on the box queued behind it
# forever. The upgrade lock had the same class and was bounded the same way
# (ranger-base-u66yb, internal/posse/upgrade.go lockUpgradeWithin).
#
# WHY RUNNING, NOT REFUSING, at the end of it. The upgrade verb refuses; this
# file may not (the header: IT NEVER MAKES THE SUITE UNRUNNABLE). An expired
# wait is the POSSE_SUITE_LOCK=0 run, said out loud with the holders named.
#
# 3600 is ASSUMED, not measured: the upgrade lock's number, and the longest
# single legitimate hold this tree issues — coldexec's arms carry
# `-timeout 60m`. A squatter costs each queued arm at most that, and a
# `make test` queues three arms in turn, so up to three hours against a squat
# of both slots; a legitimate queue deeper than an hour degrades to the
# opt-out run rather than waiting it out.
_suite_lock_wait_bound() {
	local n=${POSSE_SUITE_LOCK_WAIT:-3600}
	case $n in
	'' | *[!0-9]*) ;;
	*)
		if [ "$n" -ge 1 ]; then
			_SUITE_LOCK_WAIT=$n
			return 0
		fi
		;;
	esac
	_SUITE_LOCK_WAIT=3600
	_suite_lock_say "POSSE_SUITE_LOCK_WAIT='$n' is not a positive integer — using $_SUITE_LOCK_WAIT"
	return 0
}

# _suite_lock_flock — take an exclusive non-blocking flock on the CALLER's
# fd 9. Returns 0 when the slot is ours, 1 when somebody else holds it, and
# 2 when there is no way to ask, which is a different answer and gets a
# different arm above.
_suite_lock_flock() {
	case ${_SUITE_LOCK_TOOL:-} in
	python3)
		python3 -c 'import fcntl,sys
try:
    fcntl.flock(9, fcntl.LOCK_EX | fcntl.LOCK_NB)
except OSError:
    sys.exit(1)
' 9<&9 2>/dev/null
		;;
	flock)
		flock -n 9 9<&9 2>/dev/null
		;;
	*) return 2 ;;
	esac
}

# The tool is resolved once, at source time, so a wrapper that acquires and a
# self-test that acquires a hundred times pay one lookup.
if command -v python3 >/dev/null 2>&1; then
	_SUITE_LOCK_TOOL=python3
elif command -v flock >/dev/null 2>&1; then
	_SUITE_LOCK_TOOL=flock
else
	_SUITE_LOCK_TOOL=
fi

# suite_lock_wanted <command...> — is this argv a FULL, unfiltered package
# tree, or the one named package measured to cost as much as one? Reads the
# same argv the wrapper was handed, so it is the command that will actually
# run that decides, never a caller's claim about it.
#
# `go test` argv puts a flag's VALUE in its own word, so `-run TestFoo` and
# `-run=TestFoo` are both filters and both have to be seen (this is the same
# trap scripts/gotest.sh documents in run()).
suite_lock_wanted() {
	local a tree=0
	for a in "$@"; do
		case $a in
		-run | --run | -run=* | --run=* | -test.run | -test.run=*) return 1 ;;
		esac
	done
	for a in "$@"; do
		case $a in
		all | ... | */...) tree=1 ;;
		# An ARM is a full suite (ranger-base-qp1hm). internal/posse's tests
		# now run as three tagged binaries, and two of them name ONE package,
		# so the `*/...` rule above would wave them through — a `make test`
		# would take one slot and then run two more unqueued suites behind
		# the guard's back, which is the five-concurrent-suites incident this
		# lock exists for, rebuilt out of one seat. The value of `-tags` is
		# its own word in `-tags posse_arm2` and part of the word in
		# `-tags=posse_arm2`, so both spellings are read, the same trap
		# suite_lock_wanted already documents for `-run`.
		#
		# THE ASYMMETRY IS DELIBERATE and worth knowing before it confuses a
		# measurement, as it confused one on the day this landed. Arm 1 is
		# the DEFAULT build, so a bare `go test ./internal/posse` is also a
		# full arm and is NOT queued by this — it is a named package, which
		# the rule above deliberately lets through because that is the run a
		# person does while thinking. `make test`/`make test-arm1` reach arm 1
		# through `./...` and are queued like any full tree. So a hand-typed
		# arm 1 races the box while a hand-typed arm 2 waits for a slot, and
		# two arm walls taken that way are not comparable. Take both with
		# POSSE_SUITE_LOCK=0, or both through make.
		posse_arm* | -tags=posse_arm* | --tags=posse_arm*) tree=1 ;;
		# AND SO IS ONE NAMED PACKAGE, BY MEASUREMENT (ranger-base-7zng1).
		# internal/treepins is the paragraph above wearing the exemption's
		# clothes: its subject is the TREE, so its pins fork `go build`,
		# `go vet`, `git` and the gate scripts over the whole repository, and
		# TestQAEverySuiteArmTypeChecks alone type-checks and vets all three
		# of internal/posse's arms — compiling that package three times over.
		# A `./...` run reaches it and is queued; `go test ./internal/treepins`
		# names one package, costs what a tagged arm that queues costs — the
		# `make test` that verified this landing read 376.0s for it beside
		# 335.4s, 272.5s and 361.9s for the three internal/posse arms — and
		# until this line it took no slot and made nobody else queue.
		#
		# MEASURED 2026-10-04 over every session transcript on this box
		# (the one-liner is in docs/notes.d/ranger-base-7zng1.md; re-run it,
		# the corpus grows): 140 unfiltered `go test ./internal/treepins`
		# runs from 52 sessions over 7 days, and 5 minutes in which two
		# different seats each started one. Of 327 wall readings for this
		# package at or above 60s, the median is 393.5s and the longest
		# 1501.6s; 274 are at or above 300s, which is test-times' own line
		# for a slow package. The incident that filed this: one unqueued run
		# beside a `make test` put arm 3 at 1459.6s against 424.1s unloaded
		# and reddened two 30s hang guards in pulse_test.go, 3% of which the
		# same two tests need when they run alone.
		#
		# THE EXEMPTION ABOVE IS NOT WITHDRAWN. A `-run` filter returns from
		# the first loop and never reaches here, so every `make tree-check`
		# door, the arm-tags door in `make test`'s own recipe (4.2s real with
		# a warm build cache, MEASURED 2026-10-04) and any focused run a person
		# types while thinking are as unqueued as they were — which is also
		# why no nested acquire appears: nothing that runs inside a held slot
		# reaches this rule.
		#
		# ONE PACKAGE, NAMED, NOT A COST HEURISTIC. argv cannot be asked what
		# a run will cost, and this run's cost moves: 363.2s over 639 green
		# pins with a warm build cache (MEASURED 2026-10-04, this box,
		# go1.26.5, -count=1, one sibling treepins run alongside) against
		# 679.1s uncontended the day before, when the three arm builds were
		# cold. Both are full-suite-sized and no pattern can read the build
		# cache, so the rule is the NAME: a measured name is a claim somebody
		# can check, and a guess at cost is not. The sibling candidate is
		# `go test ./internal/posse` — arm 1 of a ~950s package, unqueued for
		# the reason the asymmetry paragraph above gives — and flipping that
		# reverses a deliberate ranger-base-qp1hm decision about the run a
		# person does while thinking, so it stays the architect's call and
		# not a line added here.
		*internal/treepins | *internal/treepins/) tree=1 ;;
		esac
	done
	[ "$tree" = 1 ]
}

# suite_lock_argv <command...> — the argv a wrapper should actually run: the
# caller's own, with `-count=1` added when this argv is a QUEUED suite that
# spelled no -count at all. Sets SUITE_LOCK_ARGV, which the caller applies:
#
#     suite_lock_argv "$@"
#     set -- ${SUITE_LOCK_ARGV[@]+"${SUITE_LOCK_ARGV[@]}"}
#
# NOTHING ELSE IS ADDED, DROPPED OR REORDERED, which is a promise two pins
# hold: scripts/test-times.sh's arm H reads the argv its stub was handed, and
# suitetimeout_qa_test.go reads `-timeout` off the Makefile RECIPE, so a
# wrapper that moved or rewrote a flag would make that pin read one command
# while another ran.
#
# ─── WHY IT IS HERE AND NOT IN THE RECIPE (ranger-base-y587i, from -vqcsv) ───
#
# vqcsv put `-count=1` on the six Makefile lines that queue, and
# suitecount_qa_test.go's arm 1 keeps it there. What that cannot reach is a
# suite line typed somewhere else: `scripts/test-times.sh go test ./...` by
# hand, a new target written next month, `make test-reuse`'s
# `scripts/gotest.sh ./...`. Being a full suite now has TWO consequences — a
# slot, and this flag — and they answer to ONE predicate (suite_lock_wanted,
# just above) so they cannot drift apart. A per-wrapper judgment about which
# of them is in the class is the drift.
#
# THE COST OF NOT HAVING IT, measured by vqcsv on this box (linux 7.2.15, 16
# cores, 27.2 GiB, go1.27.3) and restated here because this function is the
# other place a reader meets it: without the flag cmd/go hands the test binary
# `-test.testlogfile`, and internal/posse's testlog is 2,949,120,006 bytes,
# 98.5% of it `stat` lines. The DRIVER then loads that to decide whether a
# cached result can be reused — so a cached package pays in full — and held
# 8,900 MB of anonymous heap against 58 MB with the flag, at 1031s against
# 281s. Two such suites left this box with 208 MB available.
#
# WHICH SPELLING COUNTS AS "the caller spelled it". Any -count at all, and
# that is measured rather than assumed. MEASURED 2026-12-28, this box, one
# FRESH GOCACHE per row (the cache matters: a package whose result is already
# cached is not exec'd at all, so `go test -x` prints no exec line for it and
# a warm reading says 0 for every row):
#
#	go test ./cmd/testparallel                  -test.testlogfile passed
#	go test ./cmd/testparallel -count=1         not passed
#	go test ./cmd/testparallel -count 1         not passed
#	go test ./cmd/testparallel -count=2         not passed
#	go test -timeout 5m ./cmd/testparallel -count=1   not passed
#	go test ./cmd/testparallel -args ignored    not passed
#
# So the testlog turns on the PRESENCE of -count and not on its value, and a
# caller who spelled `-count=3` is hunting a flake rather than forgetting the
# flag: their argv is left exactly as typed. The Makefile's own rule is
# stricter (arm 1 wants the 1), and it is about wall time rather than memory.
#
# WHERE THE FLAG GOES. At the END, which the fifth row above measures as a
# `go test` flag — `go help test` puts flags on both sides of the packages —
# except that it goes BEFORE the first `-args`, because everything after that
# word belongs to the test binary, which does not know `-count`:
# `go test ./cmd/testparallel -count=1 -args -count=7` answers `flag provided
# but not defined: -count` and exits 2 (MEASURED, same box and day). An
# `-args` run writes no testlog anyway (row six), so that branch is there to
# avoid BREAKING such a line rather than to fix one.
#
# WHAT IT CANNOT REACH, and no close should claim otherwise. A bare `go test
# ./...` reaches no wrapper, so it reaches nothing here — AGENTS.md's suite
# bullet is where that reader is, and the flag is named there now. Neither
# does a worktree cut before this landed: `make test` there runs that tree's
# own copy of this file. The in-flight seat that filed this bead is reached by
# somebody telling it, and that is not a thing this repository can hold.
suite_lock_argv() {
	SUITE_LOCK_ARGV=("$@")
	suite_lock_wanted "$@" || return 0

	local a
	for a in "$@"; do
		case $a in
		-count | --count | -test.count | -count=* | --count=* | -test.count=*)
			return 0
			;;
		esac
	done

	local out=() inserted=0
	for a in "$@"; do
		if [ "$inserted" = 0 ]; then
			case $a in
			-args | --args) out+=(-count=1); inserted=1 ;;
			esac
		fi
		out+=("$a")
	done
	[ "$inserted" = 1 ] || out+=(-count=1)
	SUITE_LOCK_ARGV=("${out[@]}")

	_suite_lock_say 'added -count=1: this argv is a full suite and spelled no -count, and a suite without one hands cmd/go a testlog to store and re-read — internal/posse'"'"'s is 2.95 GB and the driver held 8,900 MB of heap for it against 58 MB with the flag (ranger-base-vqcsv)'
	return 0
}

# _suite_lock_gone <pid> — 0 when the kernel says there is NO process with
# this pid. One direction, on purpose (ranger-base-2fgu4). `kill -0` has three
# answers and only one of them is worth printing:
#
#   rc 0                      something has this pid. NOT reported, because
#                             pids are recycled: this is liveness of some
#                             process, never identity of the holder, and a
#                             line saying "alive" would be the pidfile
#                             mistake the header rejects.
#   rc 1, "No such process"   ESRCH. Nothing has this pid. Definite, and the
#                             only thing this function says yes to.
#   rc 1, anything else       EPERM, usually — something HAS the pid and it
#                             is not ours. Alive, so: not gone.
#
# The message is bash's own, and an unrecognised one falls through to "not
# gone", which prints exactly what this file printed before the check
# existed. `ps` would answer identity too (argv, start time, the way NOTES's
# husk check does it for dispatch-watch.pid) but it is denied inside the
# seatbelt cage AND its refusal exits 0, so a seat asking it would read the
# empty output as "no such process" — the one wrong answer this must not give.
_suite_lock_gone() {
	local pid=${1:-} err
	case $pid in '' | *[!0-9]*) return 1 ;; esac
	# 0 is "every process in my group" to kill(2), which is not a question
	# about a holder; a stamp can only say 0 if it was written by something
	# that is not this file.
	[ "$pid" -gt 0 ] || return 1
	# `err=$(...)` carries the command's own status, and the `&&` keeps a
	# wrapper under `set -e` alive through the ordinary failing case.
	err=$(kill -0 "$pid" 2>&1) && return 1
	case $err in *'No such process'*) return 0 ;; esac
	return 1
}

# _suite_lock_who_holds <slotfile> — the processes with this file OPEN, as
# "pid comm" pairs, or nothing. The identity answer the stamp cannot give:
# lsof lists the actual holders of the open file description, which after the
# wrapper dies is the only way to find out what the slot is still spent on.
# `ps` is the obvious tool and is denied inside the seatbelt cage; lsof was
# measured working there (ranger-base-2fgu4, 2026-09-04).
#
# EMPTY IS SILENCE, never "nobody". A denied lsof exits 0 with no output —
# the same shape as ps's refusal — so an empty answer prints no line at all
# and --status degrades to exactly what it said before this existed. The one
# thing it must never do is turn a refusal into "no process holds this".
#
# Capped, because a live suite has a test binary per package and the list is
# a hint for a human, not a census.
_suite_lock_who_holds() {
	command -v lsof >/dev/null 2>&1 || return 1
	local out
	out=$(lsof -F pc "$1" 2>/dev/null | awk '
/^p/ { p = substr($0, 2); next }
/^c/ { if (!(p in seen)) { seen[p] = 1
		if (n < 8) { out = out (n ? ", " : "") p " " substr($0, 2) }
		n++ } }
END { if (n > 8) { out = out ", and " (n - 8) " more" }
	print out }')
	[ -n "$out" ] || return 1
	printf '%s' "$out"
}

# _suite_lock_kernel_holders <slotfile> — the processes whose open file
# description HOLDS the flock on <slotfile>, as "pid comm" pairs, read from
# /proc/<pid>/fdinfo (ranger-base-og2zi). This is the kernel's word, which a
# seat cannot write; the stamp is the holder's own, which any seat can.
#
# NOT /proc/locks, which is what the upgrade lock reads (ranger-base-u66yb).
# /proc/locks names the pid that TOOK the flock, and here that is always the
# python3 (or flock(1)) child that exits the moment it has — the header's
# "taken by a child, held by the shell". MEASURED 2026-11-22, linux 7.2,
# tmpfs: a slot held by shell 3011565 read `FLOCK ADVISORY WRITE 3011566` in
# /proc/locks, the dead child. fdinfo carries a `lock:` line on every fd that
# shares the HOLDING description and on no other open of the same file
# (measured the same day: a second `exec 8>>` of the slot in the holder
# showed none), so it names the shell, its inheritors, and nobody queued.
# The fd is matched by stat through /proc/<pid>/fd, dev and inode both, so a
# same-numbered inode on another filesystem is not a match.
#
# EMPTY IS SILENCE, never "nobody", exactly as _suite_lock_who_holds: no
# /proc (darwin), no python3, a holder in another pid namespace or under
# another uid all answer nothing, and the caller falls back to the stamp,
# labelled as what it is. Capped at 8 for the same reason.
_suite_lock_kernel_holders() {
	[ -d /proc/self/fdinfo ] || return 1
	command -v python3 >/dev/null 2>&1 || return 1
	local out
	out=$(python3 -c 'import os, sys
try:
    st = os.stat(sys.argv[1])
except OSError:
    sys.exit(1)
want = (st.st_dev, st.st_ino)
seen = {}
for pid in os.listdir("/proc"):
    if not pid.isdigit():
        continue
    d = "/proc/" + pid + "/fdinfo"
    try:
        fds = os.listdir(d)
    except OSError:
        continue
    for fd in fds:
        try:
            with open(d + "/" + fd) as fh:
                txt = fh.read()
        except OSError:
            continue
        if not any(l.startswith("lock:") and "FLOCK" in l and "->" not in l
                   for l in txt.splitlines()):
            continue
        try:
            fs = os.stat("/proc/" + pid + "/fd/" + fd)
        except OSError:
            continue
        if (fs.st_dev, fs.st_ino) != want:
            continue
        try:
            with open("/proc/" + pid + "/comm") as fh:
                seen[int(pid)] = fh.read().strip()
        except OSError:
            seen[int(pid)] = "?"
        break
out = ["%d %s" % (p, seen[p]) for p in sorted(seen)]
if len(out) > 8:
    out = out[:8] + ["and %d more" % (len(out) - 8)]
print(", ".join(out))
' "$1" 2>/dev/null) || return 1
	[ -n "$out" ] || return 1
	printf '%s' "$out"
}

# _suite_lock_holders — one line per slot that somebody holds, worktree first.
# A hint for the waiting line and for --status, never evidence: the kernel
# holds the lock and these bytes are a courtesy, exactly as launchlock.go's
# stamp is. A slot whose stamp cannot be READ still counts as held.
#
# A slot this process cannot OPEN does not (ranger-base-3poyb). EXISTS was
# the whole test here — `[ -f "$f" ] || continue` — and ranger-base-r3czg
# taught that difference to suite_lock_status and to the sweep and left this
# reader, the one the queued line and the 300s heartbeat both go through,
# answering from the stamp of a slot it can neither take nor judge. MEASURED
# 2026-09-11 against a dir holding one held slot and one mode-000 sibling:
#
#   suite-lock: waiting for suite lock held by <worktree> (pid 37777, since
#     2026-09-11T09:08:49Z);another worktree (pid , since )
#   suite-lock: 2 full suites already running on this box; this one is queued
#
# Neither half true of slot 2: nobody holds it, this process may not open it,
# and the count was $_SUITE_LOCK_SLOTS — the slot WIDTH, never a reading. One
# `sudo make test` leaves a root-owned slot file and every later run of that
# seat is in that mixed state permanently.
#
# The open is asked the sweep's way, `exec 9>>` in a subshell, so this reader
# and the taker agree about what "can open" means — and in a subshell so the
# caller's own fd 9, which may be a slot it HOLDS, is never touched.
_suite_lock_holders() {
	local dir i f who pid gone stamp kern
	dir=$(suite_lock_dir)
	_suite_lock_slots
	for i in $(seq 1 "$_SUITE_LOCK_SLOTS"); do
		f=$dir/suite-slot.$i.lock
		[ -f "$f" ] || continue
		( exec 9>>"$f" ) 2>/dev/null || continue
		who=$(sed -n 's/^worktree: //p' "$f" 2>/dev/null | head -1)
		[ -n "$who" ] || who="another worktree"
		pid=$(sed -n 's/^pid: //p' "$f" 2>/dev/null | head -1)
		# " gone" and nothing more. This function reads STAMPS and does
		# not ask the kernel which slots are held, so it cannot say what
		# is holding one — only --status, which has just been refused
		# the lock, has standing for that sentence.
		gone=''
		_suite_lock_gone "$pid" && gone=' gone'
		stamp=$(printf '%s (pid %s%s, since %s)' "$who" "$pid" "$gone" \
			"$(sed -n 's/^since: //p' "$f" 2>/dev/null | head -1)")
		# The kernel's word first when the box will give it, and the
		# stamp always LABELLED: it is bytes the holder wrote itself, and
		# the holder can be any seat (ranger-base-og2zi).
		if kern=$(_suite_lock_kernel_holders "$f"); then
			printf 'pid %s (per /proc fdinfo; the slot'"'"'s own stamp, which any seat can write, says %s)\n' "$kern" "$stamp"
		else
			printf '%s (per the slot'"'"'s own stamp, which any seat can write)\n' "$stamp"
		fi
	done
}

# _suite_lock_unopenable — how many slot files EXIST and cannot be OPENED
# from here. The other half of what _suite_lock_holders now drops
# (ranger-base-3poyb): such a slot is not a holder, and it is not nothing
# either — it is a slot nobody here can account for, so the queued line says
# how many rather than counting them as running suites or silently losing
# them. Prints a number, always, including 0.
_suite_lock_unopenable() {
	local dir i f n=0
	dir=$(suite_lock_dir)
	_suite_lock_slots
	for i in $(seq 1 "$_SUITE_LOCK_SLOTS"); do
		f=$dir/suite-slot.$i.lock
		[ -f "$f" ] || continue
		( exec 9>>"$f" ) 2>/dev/null || n=$((n + 1))
	done
	printf '%s\n' "$n"
}

# _suite_lock_stamp <slotfile> — who has it now. Written through a SECOND fd,
# which truncates the file without touching the flock on fd 9: the lock lives
# on the open file description, not on the bytes.
_suite_lock_stamp() {
	local slotfile=$1
	shift
	{
		printf 'pid: %s\n' "$$"
		printf 'since: %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)"
		printf 'worktree: %s\n' "$(git rev-parse --show-toplevel 2>/dev/null || pwd)"
		printf 'cmd: %s\n' "$(printf '%s ' "$@" | tr -d '\n')"
	} >"$slotfile" 2>/dev/null || true
}

# _suite_lock_sweep — try every slot once, newest-numbered last. Sets
# _SUITE_LOCK_SLOT and leaves fd 9 open and locked on success; leaves fd 9
# CLOSED on failure, so a caller may sweep again without leaking a descriptor.
#
#   0   the slot is ours
#   1   every slot was OPENED and every one of them is held: a busy box
#   2   the lock tool stopped working
#   3   not one slot file could be OPENED at all
#
# Every status here is captured with `|| rc=$?` rather than read from `$?`
# after a bare call. A wrapper that sources this file may be running under
# `set -e` (scripts/gotest.sh is), and there a bare command returning 1 —
# which is this function's ordinary "all slots busy" answer — kills the
# wrapper instead of queueing it.
#
# 3 EXISTS BECAUSE AN UNOPENABLE SLOT IS NOT A BUSY SLOT (ranger-base-r3czg).
# Until it did, the open failure fell through `|| continue` into the same
# answer as a held slot, and the caller queued — forever, against holders
# whose stamps it could not read either, so the waiting line named nobody.
# MEASURED 2026-09-10 on a codex seat whose sandbox did not grant the slot
# dir: all three of `make test-arm1/2/3` hung on
# `suite-slot.*.lock: Operation not permitted` and left waiting wrappers the
# operator ended by hand. The grant is fixed elsewhere (launchWritableRoots,
# internal/posse/suitelock.go); this is the half that belongs to the queue,
# because the header's own rule — IT NEVER MAKES THE SUITE UNRUNNABLE — was
# what the hang broke, and the next cage to withhold that directory must
# degrade rather than wait.
#
# ANY open is enough to keep queueing: a box where slot 1 opens and slot 2
# does not is a box with one usable slot, not a box with none, and calling
# that unserialized would widen the queue on a partial failure.
#
# The open's own diagnostic is NOT suppressed, and it is not reprinted
# either: ONCE PER DISTINCT SLOT PER ACQUIRE (ranger-base-xgseo). The kernel's
# words are the only line that says WHICH file and WHY, so nothing here may
# swallow them — but the reasoning that let them out unguarded covered only
# rc=3, where the caller bails rather than polls and each slot is therefore
# tried once. The MIXED dir is the case it did not cover: one slot opens, this
# returns 1, and suite_lock_acquire sweeps again every POSSE_SUITE_LOCK_POLL
# for as long as the queue lasts. MEASURED 2026-09-20, darwin/arm64, one held
# slot beside one mode-000 sibling: 14 copies of
#
#   scripts/suite-lock.sh: line <n>: <dir>/suite-slot.1.lock: Permission denied
#
# in 3 queued seconds at a 0.2s poll — the same shape ranger-base-xgseo was
# filed on (2026-09-11: arm 16 held 60s at a failing assertion, a 51 KB log
# dump, ~12 repetitions of one line). A real 20-minute queue at the 5s default
# prints it ~240 times, and one `sudo make test` leaves a seat in that state
# permanently. The announcement beneath it has been said-once behind
# $announced since it was written; this is the same guard for the line above
# it, and $_SUITE_LOCK_SAID_OPEN is where it is remembered.
#
# `{ exec 9>>"$f"; } 2>/dev/null` and not `exec 9>>"$f" 2>/dev/null`: a bare
# `exec` applies its redirections to the SHELL, so the second spelling sends
# this process's stderr to /dev/null for the rest of its life and silences the
# queue, the heartbeat and the suite behind it. The group's redirection is
# scoped to the group; the fd 9 it opens is not. MEASURED on bash 3.2.57
# (/bin/bash, the one this runs under): suppressed on failure, fd 9 still open
# after success, fd 2 restored either way.
#
# A slot is marked only when its open FAILED, so a slot that has always opened
# is never silenced; a slot that starts opening again simply stops being
# reached by the guard. What it will not say twice in one acquire is the same
# slot failing the same way, which is the only thing it was saying.
_suite_lock_sweep() {
	local dir i f rc opened=0
	dir=$(suite_lock_dir)
	_suite_lock_slots
	for i in $(seq 1 "$_SUITE_LOCK_SLOTS"); do
		f=$dir/suite-slot.$i.lock
		case " ${_SUITE_LOCK_SAID_OPEN:-} " in
		*" $i "*) { exec 9>>"$f"; } 2>/dev/null || continue ;;
		*) exec 9>>"$f" ||
			{ _SUITE_LOCK_SAID_OPEN="${_SUITE_LOCK_SAID_OPEN:-} $i"; continue; } ;;
		esac
		opened=1
		rc=0
		_suite_lock_flock || rc=$?
		if [ "$rc" = 0 ]; then
			_SUITE_LOCK_SLOT=$i
			return 0
		fi
		exec 9>&-
		if [ "$rc" = 2 ]; then return 2; fi
	done
	[ "$opened" = 1 ] || return 3
	return 1
}

# ------------------------------------------------------------------- the API

# suite_lock_acquire <command...> — take a slot if <command...> is a full
# suite, and block until one is free. Always returns 0: this queues runs, it
# does not refuse them, and a wrapper under `set -e` must not die here.
suite_lock_acquire() {
	_SUITE_LOCK_SLOT=
	# Per ACQUIRE, not per process: the slots whose open failure this run has
	# already let the kernel speak about (_suite_lock_sweep says why). Cleared
	# here so a second acquire in the same shell — and every fresh wrapper —
	# hears it again, and so the rc=3 line below keeps its "the line above is
	# the kernel's".
	_SUITE_LOCK_SAID_OPEN=

	suite_lock_wanted "$@" || return 0

	if [ "${POSSE_SUITE_LOCK:-1}" = 0 ]; then
		_suite_lock_say 'POSSE_SUITE_LOCK=0 — running unserialized against every other suite on this box'
		return 0
	fi

	# A nested wrapper runs inside the slot its parent already holds. Taking
	# a second would double-count one run against the box and, at
	# POSSE_SUITE_SLOTS=1, deadlock a wrapper against itself. Same shape as
	# underLaunchLock's `held` token: the holder is passed down rather than
	# looked up.
	if [ -n "${POSSE_SUITE_LOCK_HELD:-}" ]; then
		_suite_lock_say "already inside suite slot $POSSE_SUITE_LOCK_HELD — not taking a second"
		return 0
	fi

	if [ -z "$_SUITE_LOCK_TOOL" ]; then
		_suite_lock_say 'no python3 and no flock(1) — running unserialized (see the header)'
		return 0
	fi

	local dir waited=0 announced=0 start
	dir=$(suite_lock_dir)
	# Resolved once, in THIS shell, before any subshell: the one warning a
	# bad value earns is said here, and the flag it sets is inherited by
	# every `$( )` below, so a queued run does not repeat it every poll.
	_suite_lock_slots
	_suite_lock_wait_bound
	if ! mkdir -p "$dir" 2>/dev/null; then
		_suite_lock_say "cannot create $dir — running unserialized"
		return 0
	fi

	start=$(date +%s)
	local rc held n_held n_unopen unopen line
	while :; do
		rc=0
		_suite_lock_sweep || rc=$?
		if [ "$rc" = 0 ]; then break; fi
		if [ "$rc" = 2 ]; then
			_suite_lock_say 'the lock tool stopped working — running unserialized'
			return 0
		fi
		if [ "$rc" = 3 ]; then
			# The cage does not grant $dir. Said once, with the fix, and
			# then out of the way: queueing here is queueing against a
			# box this process cannot see (ranger-base-r3czg).
			_suite_lock_say "cannot open any slot file in $dir (the line above is the kernel's) — running unserialized"
			_suite_lock_say 'this seat is not queued against the other suites on this box; grant that directory to the session (posse names it in the launch line for a self-sandboxing runtime — `posse gates` prints the row) or set POSSE_SUITE_LOCK_DIR to one it can write'
			return 0
		fi
		# The bound, asked right after a sweep that failed, so the last
		# thing a run does before giving up on the queue is try it
		# (ranger-base-og2zi; _suite_lock_wait_bound says why it runs
		# rather than refusing). The holders are read before the say, in
		# this order, so the line names who held the slot at the moment
		# the queue was given up on.
		if [ "$waited" -ge "$_SUITE_LOCK_WAIT" ]; then
			held=$(_suite_lock_holders | paste -sd ';' -)
			_suite_lock_say "no free suite slot after ${waited}s (POSSE_SUITE_LOCK_WAIT=$_SUITE_LOCK_WAIT) — running unserialized rather than queueing forever; held by: ${held:-nobody this seat can name}"
			_suite_lock_say 'any seat can take a slot, so check the holder above is a suite (scripts/suite-lock.sh --status) before blaming the box'
			return 0
		fi
		if [ "$announced" = 0 ]; then
			announced=1
			# Named before the wait, never after it: a run that has
			# stopped for a reason must never look like a run that
			# has hung (launchlock.go says the same thing).
			#
			# COUNTED, not assumed (ranger-base-3poyb). The number
			# here used to be $_SUITE_LOCK_SLOTS, which is the width
			# of the queue and not a reading of it: on a box with one
			# held slot beside one this seat may not open, it said two
			# suites were running when one was. Both numbers are read
			# from the same slot files the sweep just tried, and they
			# are said apart because they are different facts — one
			# slot is spent, the other is unaccountable from here.
			held=$(_suite_lock_holders)
			n_held=0
			# `if`, not `&&`: a body whose last command is false
			# leaves the whole loop non-zero, and a wrapper under
			# `set -e` dies on it — the hazard this file's own header
			# names, one statement from the queue it protects.
			while IFS= read -r line; do
				if [ -n "$line" ]; then
					n_held=$((n_held + 1))
				fi
			done <<<"$held"
			if [ "$n_held" = 0 ]; then
				# The holder released between the sweep and this
				# read. Saying so beats naming nobody, which is
				# the sentence ranger-base-jhyiv found unreadable.
				_suite_lock_say 'waiting for a suite slot; none of them carries a stamp this seat can read'
			else
				_suite_lock_say "waiting for suite lock held by $(printf '%s\n' "$held" | paste -sd '; ' - )"
			fi
			n_unopen=$(_suite_lock_unopenable)
			unopen=''
			[ "$n_unopen" = 0 ] ||
				unopen=", $n_unopen this seat cannot open and does not judge (--status names them)"
			_suite_lock_say "$n_held of $_SUITE_LOCK_SLOTS slots hold a full suite$unopen; this one is queued for up to ${_SUITE_LOCK_WAIT}s (POSSE_SUITE_SLOTS to change, POSSE_SUITE_LOCK_WAIT to bound, POSSE_SUITE_LOCK=0 to opt out)"
		fi
		sleep "${POSSE_SUITE_LOCK_POLL:-5}"
		waited=$(( $(date +%s) - start ))
		# A heartbeat, because a 20-minute silent wait and a hang look
		# the same from the outside.
		if [ "$announced" = 1 ] && [ "$waited" -ge 300 ]; then
			announced=2
			_suite_lock_say "still queued after ${waited}s — holders: $(_suite_lock_holders | paste -sd '; ' - )"
		elif [ "$announced" = 2 ] && [ $(( waited % 300 )) -lt 2 ]; then
			_suite_lock_say "still queued after ${waited}s"
		fi
	done

	_suite_lock_stamp "$dir/suite-slot.$_SUITE_LOCK_SLOT.lock" "$@"
	export POSSE_SUITE_LOCK_HELD=$_SUITE_LOCK_SLOT
	waited=$(( $(date +%s) - start ))
	if [ "$waited" -ge 2 ]; then
		_suite_lock_say "slot $_SUITE_LOCK_SLOT of $_SUITE_LOCK_SLOTS acquired after ${waited}s"
	else
		_suite_lock_say "slot $_SUITE_LOCK_SLOT of $_SUITE_LOCK_SLOTS"
	fi
	return 0
}

# suite_lock_release — drop the slot by closing the fd, which is the same
# thing process death does. Idempotent, so a wrapper may both call it and
# rely on its own exit.
suite_lock_release() {
	[ -n "${_SUITE_LOCK_SLOT:-}" ] || return 0
	exec 9>&-
	_SUITE_LOCK_SLOT=
	unset POSSE_SUITE_LOCK_HELD
	return 0
}

suite_lock_status() {
	local dir who i f any=0
	dir=$(suite_lock_dir)
	_suite_lock_slots
	# "Has anything ever run here" is a question about FILES, and is asked of
	# the files (ranger-base-3poyb). It went through _suite_lock_holders
	# until that reader learned to drop the slots it cannot open — and a dir
	# holding nothing but unopenable slot files is exactly what --status
	# exists to describe, so answering it from holders would print `no slot
	# file has ever been written here` over the ones below.
	for i in $(seq 1 "$_SUITE_LOCK_SLOTS"); do
		if [ -f "$dir/suite-slot.$i.lock" ]; then
			any=1
		fi
	done
	printf 'suite-lock: %s slot(s), %s\n' "$_SUITE_LOCK_SLOTS" "$dir"
	if [ "$any" = 0 ]; then
		printf '  no slot file has ever been written here\n'
		return 0
	fi
	# The stamps say who wrote them LAST, which is not who holds them now.
	# Ask the kernel for that, one slot at a time.
	for i in $(seq 1 "$_SUITE_LOCK_SLOTS"); do
		f=$dir/suite-slot.$i.lock
		[ -f "$f" ] || { printf '  slot %s: free (never used)\n' "$i"; continue; }
		# Asked BEFORE the flock, because the flock below cannot tell the
		# two apart: a failed `exec 9>>` leaves the subshell running with
		# no fd 9, `_suite_lock_flock` fails on it, and the slot printed as
		# HELD by whatever the stamp happened to say — a live holder and a
		# directory this process may not open read identically
		# (ranger-base-r3czg).
		if ! ( exec 9>>"$f" ) 2>/dev/null; then
			printf '  slot %s: UNOPENABLE from here — this process cannot open the slot file, so it can neither take the slot nor judge it. A suite run from here is NOT queued against this box (see the acquire line)\n' "$i"
			continue
		fi
		if ( exec 9>>"$f"; _suite_lock_flock ); then
			printf '  slot %s: free\n' "$i"
		else
			printf '  slot %s: HELD by %s (per the slot'"'"'s own stamp, which any seat can write)\n' "$i" \
				"$(sed -n 's/^worktree: //p;s/^pid: /pid /p' "$f" 2>/dev/null | paste -sd ' ' -)"
			# HELD is the kernel's; so, where the box will say, is WHO
			# (ranger-base-og2zi). A stamp is any seat's to write.
			if who=$(_suite_lock_kernel_holders "$f"); then
				printf '          held, per /proc fdinfo, by: %s\n' "$who"
			fi
			# Two answers, printed apart. HELD is the kernel's and is
			# evidence; the pid is the stamp's and decays. When the
			# stamp's pid is DEFINITELY gone, the lock is being held
			# by something that inherited fd 9 from it — by design
			# (the header), and indistinguishable from a live suite
			# until this line existed. It is a diagnosis, not a
			# reclamation: nothing here frees the slot.
			if _suite_lock_gone "$(sed -n 's/^pid: //p' "$f" 2>/dev/null | head -1)"; then
				printf '          that pid is GONE — a process it forked inherited the slot; it frees when the last of them exits\n'
				# And WHICH processes, when the box will say. This
				# is the half a seat could not get at all: the
				# stamp names the dead acquirer and `ps` is denied
				# in the cage, so before this the only way to find
				# the survivor was to go and look by hand.
				who=$(_suite_lock_who_holds "$f") &&
					printf '          still holding it: %s\n' "$who"
			fi
		fi
	done
}

# ---------------------------------------------------------------- self-test
#
# Every arm below drives the REAL functions in a scratch lock dir, with REAL
# concurrent processes, because the only thing worth knowing about a lock is
# what a second process sees. And every positive arm has a control that must
# come out the other way: "the third run did not start" is also what
# measuring nothing looks like.

_suite_lock_selftest() {
	# tmp is deliberately NOT local, for the reason scripts/test-times.sh
	# records at the same spot: the EXIT trap runs in global scope, where a
	# function-local name is unset and the `${tmp:?}` guard aborts on the
	# way out — after the arms have already reported.
	local fail=0 waiting_re= m3_log=
	tmp=$(mktemp -d "${TMPDIR:-/tmp}/posse-suite-lock.XXXXXX") || return 1
	trap 'rm -rf "${tmp:?}"' EXIT

	# The rig decides its OWN environment for every POSSE_* name the library
	# reads, because each holder below is a fresh process that inherits this
	# one's. Three are set to the values the arms assert against; the other
	# two are unset, and for the same reason — an ambient value does not make
	# an arm fail loudly, it makes the arm measure nothing and then report
	# that reading as a verdict.
	#
	#   POSSE_SUITE_LOCK_HELD  inherited whenever the self-test itself runs
	#                          inside a queued suite (`make test` gates on
	#                          verify-suite-lock). Every holder would decline
	#                          to take a second slot.
	#   POSSE_SUITE_LOCK       the header's documented opt-out, which a seat
	#                          may export for a session, from a wrapper or
	#                          from a shell profile. Every acquire then
	#                          returns at once and unserialized, so the arms
	#                          read no lock where they hold one. MEASURED
	#                          2026-09-11, darwin/arm64: `POSSE_SUITE_LOCK=0
	#                          bash scripts/suite-lock.sh --self-test` printed
	#                          10 FAIL lines and FAILED, which reds all of
	#                          `make test` before a package builds
	#                          (ranger-base-ebrwn). Arm 9 sets it per-command,
	#                          which is where opting out is the subject.
	#   POSSE_SUITE_LOCK_WAIT  a small ambient value turns every queued arm
	#                          into an unserialized run that never took a
	#                          slot. Arm 18 sets it per-command, where the
	#                          bound is the subject (ranger-base-og2zi).
	export POSSE_SUITE_LOCK_DIR="$tmp/locks"
	export POSSE_SUITE_LOCK_POLL=0.2
	export POSSE_SUITE_SLOTS=2
	unset POSSE_SUITE_LOCK_HELD POSSE_SUITE_LOCK POSSE_SUITE_LOCK_WAIT

	# A holder is a whole separate process, which is the only kind of
	# witness an flock has. It acquires, records the slot it got, and then
	# holds it until its hold-file is removed — or until it is killed,
	# which is arm 4's point.
	cat >"$tmp/holder.sh" <<'HOLDER'
#!/usr/bin/env bash
# POSSE_SUITE_LOCK_HELD is deliberately NOT unset here: arm 8 sets it on
# purpose, and the rig clears it once, for every arm, before any holder runs.
set -u
lib=$1; marker=$2; hold=$3; shift 3
. "$lib"
suite_lock_acquire "$@" 2>"$marker.log"
printf 'slot:%s\n' "${_SUITE_LOCK_SLOT:-none}" >"$marker"
while [ -e "$hold" ]; do sleep 0.05; done
HOLDER
	chmod +x "$tmp/holder.sh"

	# The same, except it hands the slot back BEFORE it exits. A wrapper
	# does this the moment `go test` is done, so its own reporting tail
	# does not sit on a slot the run no longer needs.
	cat >"$tmp/releaser.sh" <<'RELEASER'
#!/usr/bin/env bash
set -u
lib=$1; marker=$2; hold=$3; shift 3
. "$lib"
suite_lock_acquire "$@" 2>"$marker.log"
printf 'slot:%s\n' "${_SUITE_LOCK_SLOT:-none}" >"$marker"
suite_lock_release
printf 'released\n' >"$marker.released"
while [ -e "$hold" ]; do sleep 0.05; done
RELEASER
	chmod +x "$tmp/releaser.sh"

	# The same again, except it forks a child that OUTLIVES it and then
	# waits to be killed. `go test`, the compilers it runs and the test
	# binaries gotest.sh execs are exactly this to a wrapper: they inherit
	# fd 9 and they do not die when it does. Arm 14 is that case.
	cat >"$tmp/orphaner.sh" <<'ORPHANER'
#!/usr/bin/env bash
set -u
lib=$1; marker=$2; hold=$3; shift 3
. "$lib"
suite_lock_acquire "$@" 2>"$marker.log"
# The child acquires nothing and opens nothing. All it has is the INHERITED
# fd 9, which is the entire point of the arm.
( while [ -e "$hold" ]; do sleep 0.05; done ) &
printf 'slot:%s\npid:%s\nchild:%s\n' "${_SUITE_LOCK_SLOT:-none}" "$$" "$!" >"$marker"
while :; do sleep 0.05; done
ORPHANER
	chmod +x "$tmp/orphaner.sh"

	# A process holding an flock on something that is NOT a slot file. It
	# takes no slot, reads no stamp and knows nothing about the queue; all it
	# has is a live flock, which is the whole of arm 19.
	#
	# It is the one fixture the rest of this rig physically cannot produce:
	# every other flock below is the slot's own, so a kernel reader that
	# dropped its dev+ino confirmation and reported every flock holder on the
	# box would be indistinguishable from a correct one here.
	cat >"$tmp/decoy.sh" <<'DECOY'
#!/usr/bin/env bash
set -u
lib=$1; file=$2; marker=$3; hold=$4
. "$lib"
# fd 9, the same descriptor the sweep takes a slot on, so this process's
# fdinfo carries the same `lock: ... FLOCK` line a real holder's does.
exec 9>>"$file"
if _suite_lock_flock; then
	printf 'flock:yes\npid:%s\n' "$$" >"$marker"
else
	printf 'flock:no\npid:%s\n' "$$" >"$marker"
	exit 1
fi
while [ -e "$hold" ]; do sleep 0.05; done
DECOY
	chmod +x "$tmp/decoy.sh"

	# House form, the same one scripts/gotest.sh and scripts/test-times.sh
	# print and the same one the QA pin requires by arm name.
	ok() { printf 'ok    %s\n' "$1"; }
	bad() { printf 'FAIL  %s: %s\n' "$1" "$2"; fail=1; }

	# NOTHING THIS SELF-TEST DECIDES WITH MAY BE PARSED BY AN EXEC'D MATCHER
	# (ranger-base-t07yx). `make test` gates on verify-suite-lock, so a `sed`,
	# `awk`, `grep` or `head` that is signalled, that cannot be exec'd under
	# load, or that takes EPIPE past the 64 KB pipe buffer would red the suite
	# before a package runs, with a message about lock slots. ranger-base-7hx87
	# measured all three mechanisms on the sibling script. So the helpers below
	# read their files with bash's own redirection and `${...}`: no pipe, no
	# exec, nothing between the bytes and the verdict. The forks that ARE the
	# measurement — the holder processes, `suite_lock_status`, `lsof` — stay.

	# wait_file <path> <seconds> — did it appear in time? Whole seconds, which
	# is what every call site passes ($fork_s below); bash arithmetic, not
	# awk's.
	wait_file() {
		local n=0 lim=$(( $2 * 10 ))
		while [ "$n" -lt "$lim" ]; do
			[ -e "$1" ] && return 0
			sleep 0.1
			n=$((n + 1))
		done
		return 1
	}

	# marker_field <file> <key> — prints the first `<key>:<value>` line's
	# value, nothing when there is none. The command substitution at the ~30
	# call sites stays; what is gone from inside it is the exec and the pipe.
	marker_field() {
		local line
		[ -r "$1" ] || return 1
		while IFS= read -r line || [ -n "$line" ]; do
			case $line in
			"$2":*)
				printf '%s\n' "${line#"$2":}"
				return 0
				;;
			esac
		done <"$1"
		return 1
	}
	slot_of() { marker_field "$1" slot; }
	# log_has <file> <literal> — does the file contain the literal anywhere?
	# `grep -q <pat> <file>` is the same defect as a piped grep and reads even
	# more innocently: a signalled or un-exec'd grep answers "no such line" for
	# a log that plainly carries it, and the arm calls the lock broken. Five
	# arms below used to ask that way (ranger-base-t07yx).
	log_has() {
		local c
		[ -r "$1" ] || return 1
		c=$(<"$1")
		case $c in *"$2"*) return 0 ;; esac
		return 1
	}

	# log_count <file> <literal> — HOW MANY times the literal occurs. The
	# `sort | uniq -c` that found ranger-base-xgseo by hand is exactly the
	# exec'd matcher the paragraph above forbids an arm to decide with, and
	# `${rest#*"$lit"}` is bash's own answer: the quoted half is literal, so
	# a path full of dots and slashes is not a pattern. Prints a number,
	# always, including 0 for a log that does not exist — an arm asking "once"
	# must be able to tell 0 (blinded) from 1 (right) from many (the defect).
	log_count() {
		local c rest n=0
		if [ -r "$1" ]; then
			c=$(<"$1")
			rest=$c
			while :; do
				case $rest in
				*"$2"*)
					n=$((n + 1))
					rest=${rest#*"$2"}
					;;
				*) break ;;
				esac
			done
		fi
		printf '%s\n' "$n"
	}

	# log_line <file> <literal> — the FIRST line carrying <literal>, nothing
	# when there is none. The same no-exec rule as log_has and log_count, and
	# for the same reason; this one exists because SOME assertions have to name
	# the line they are about (ranger-base-x5zmk, from ranger-base-gm54k).
	#
	# A `log_has` over a whole acquire's stderr is satisfied by ANY of its
	# lines, and an acquire that queued and then gave up says the same facts
	# twice — the holders at the announce and the holders at the give-up. Arm
	# 18's four naming assertions were all answered by the earlier WAITING
	# line, so the give-up line's own holder read could be blanked, or moved
	# after the say, with the arm still green and the line reading `held by:
	# nobody this seat can name`. That is the line a reader sees when their
	# suite went unserialized, which is what the bound is for.
	log_line() {
		local line
		[ -r "$1" ] || return 1
		while IFS= read -r line || [ -n "$line" ]; do
			case $line in
			*"$2"*)
				printf '%s\n' "$line"
				return 0
				;;
			esac
		done <"$1"
		return 1
	}

	# wait_log <file> <literal> <seconds> — wait for a literal to REACH a log,
	# rather than reading for it once. The QUEUED ANNOUNCEMENT IS TWO
	# `_suite_lock_say` LINES and `wait_answer` returns on the first of them:
	# the holder list arrives first, and the count, the unopenable note and
	# the opt-out hint are all on the second, with `_suite_lock_holders` and
	# `_suite_lock_unopenable` — a `seq`, a `sed` and a subshell open per slot
	# — running between the two. A `log_has` fired the instant wait_answer
	# returns is therefore a race against the scheduler, and an arm that asks
	# about the second line LOSES it under load while the queue behaves
	# perfectly.
	#
	# MEASURED 2026-09-11 on ci.yml's macos-latest runner (run 34592502814,
	# ranger-base-stbh0): arm 16 read m22.log between the two lines, found no
	# count, and reported the pre-3poyb phantom over a queue that had simply
	# not said its number yet — while the SAME script, run by
	# `make verify-suite-lock` seconds earlier in the same job on the same
	# box, passed that arm. That is the signature: the assertion is timed, not
	# read. Reproduced here by widening the gap with one `sleep 1` between the
	# two says, which reds arm 16 in the runner's exact words, and green again
	# with that sleep still in place once the arm waits.
	#
	# The deadline is the same backstop as everywhere below and is spent only
	# by an arm that is going to fail anyway: a count that is WRONG rather
	# than late never arrives, so the arm still says no.
	wait_log() {
		local n=0 lim=$(( $3 * 10 ))
		while [ "$n" -lt "$lim" ]; do
			log_has "$1" "$2" && return 0
			sleep 0.1
			n=$((n + 1))
		done
		return 1
	}

	# HOW LONG A FORK GETS, and it is a backstop rather than a measurement
	# (ranger-base-4psg2). Nothing below TIMES a lock operation: every arm
	# decides on a marker's VALUE or on a log line, and the deadline is only
	# for the case where the forked holder never got anywhere at all.
	#
	# The 5s it replaces at arms 4, 5 and 5b was a scheduler budget wearing an
	# assertion's name. MEASURED 2026-09-11, darwin/arm64, with both slots
	# held by two real crew suites: arm 4 read its marker as 'none' — its own
	# claim, and TRUE — and still printed FAIL, because wait_file's five
	# seconds had expired and short-circuited the `&&` before the value was
	# ever compared. `make test` runs verify-suite-lock as a prereq, so that
	# reds a whole suite before a package builds, with a message about lock
	# slots. The same five seconds sat on arms 8 and 9, and 8-15s on the rest:
	# one number, so there is one place to argue with it.
	#
	# 60 is ASSUMED and not measured. The only thing it has to outlast is a
	# fork on a loaded box, it is spent only by an arm that is already going
	# to fail, and nothing is bought by cutting it finer.
	local fork_s=60

	# wait_answer <marker> <seconds> — wait until the forked holder has
	# ANSWERED, either way, and say whether it did. A holder answers by
	# writing its marker (it is through the acquire, and the slot it got — or
	# `none` — is in the file) or by announcing that it is QUEUED (it is not
	# through, and it will not be while this arm holds the slots). Both are
	# positive evidence, so an arm built on this fails fast on a broken lock
	# without its verdict resting on when the scheduler got round to a fork.
	# The caller decides with slot_of/log_has afterwards, exactly as before.
	wait_answer() {
		local n=0 lim=$(( $2 * 10 ))
		while [ "$n" -lt "$lim" ]; do
			[ -e "$1" ] && return 0
			log_has "$1.log" 'waiting for suite lock' && return 0
			sleep 0.1
			n=$((n + 1))
		done
		return 1
	}

	# answer_of <marker> <seconds> — the same three states in the words the
	# reader of a FAIL line needs, so "it queued" and "it never started" stop
	# arriving as the same sentence.
	answer_of() {
		if [ -e "$1" ]; then
			printf "its marker says slot '%s'\n" "$(slot_of "$1")"
		elif log_has "$1.log" 'waiting for suite lock'; then
			printf 'it queued behind the held slots\n'
		else
			printf 'it never answered: no marker and no queued line in %ss\n' "$2"
		fi
	}

	local h1 h2 h3
	touch "$tmp/hold1" "$tmp/hold2" "$tmp/hold3"

	# ARM 1: two concurrent full suites both get a slot. This is the
	# property POSSE_SUITE_SLOTS names.
	"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m1" "$tmp/hold1" go test -timeout 25m ./... &
	h1=$!
	wait_file "$tmp/m1" "$fork_s" || bad 'slots: two concurrent full suites both run' 'first holder never acquired'
	"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m2" "$tmp/hold2" go test -timeout 25m ./... &
	h2=$!
	if wait_file "$tmp/m2" "$fork_s" && [ "$(slot_of "$tmp/m1")" != "$(slot_of "$tmp/m2")" ] &&
		[ "$(slot_of "$tmp/m1")" != none ] && [ "$(slot_of "$tmp/m2")" != none ]; then
		ok 'slots: two concurrent full suites both run'
	else
		bad 'slots: two concurrent full suites both run' \
			"got slots '$(slot_of "$tmp/m1")' and '$(slot_of "$tmp/m2")'"
	fi

	# ARM 2, the control for arm 1: the THIRD is queued, not run. Without
	# this arm, arm 1 is equally green over a lock that never locks.
	#
	# It waits for the holder's own ANSWER, not for a number of seconds
	# (ranger-base-1p4ig). The `sleep 2` this replaces was the
	# ranger-base-4psg2 defect in the one spelling that pin cannot see —
	# a deadline that is not a wait_file argument — and THIS arm survived it
	# only because it reads in the safe direction: a fork that has not been
	# scheduled has not written its marker either, so a loaded box made the
	# arm vacuously green rather than falsely red. Arm 3 reads the same log
	# and is not safe that way, which is what the sleep actually cost.
	"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m3" "$tmp/hold3" go test -timeout 25m ./... &
	h3=$!
	if ! wait_answer "$tmp/m3" "$fork_s"; then
		bad 'queue: a third full suite waits' "$(answer_of "$tmp/m3" "$fork_s")"
	elif [ -e "$tmp/m3" ]; then
		bad 'queue: a third full suite waits' "it started anyway, on slot $(slot_of "$tmp/m3")"
	else
		ok 'queue: a third full suite waits'
	fi

	# ARM 3: and the waiting run SAYS whose lock it is waiting on, by
	# worktree. A queue nobody can read is a hang.
	#
	# Arm 2's wait_answer is what makes this arm about the SENTENCE. The log
	# is known to have been written by the time this reads it, so a FAIL here
	# means the queued line does not name a worktree — never that the fork
	# was slow. Read once, deliberately: there is nothing left to wait for.
	waiting_re='waiting for suite lock held by .*/'
	m3_log=$([ -r "$tmp/m3.log" ] && printf '%s' "$(<"$tmp/m3.log")")
	if [[ $m3_log =~ $waiting_re ]]; then
		ok 'queue: the waiting line names the holding worktree'
	else
		bad 'queue: the waiting line names the holding worktree' \
			"got: $(tr '\n' '|' <"$tmp/m3.log" 2>/dev/null)"
	fi

	# ARM 4: a filtered run is NOT queued behind them. The second control
	# for arm 1, and the one that keeps the cure from being worse than the
	# disease: `-run TestFoo` is what a person types while thinking.
	#
	# Unqueued means the marker appears AND says `none`; queued means the log
	# says so. Waiting for either (wait_answer) is what keeps this arm off the
	# scheduler's clock — the question is which answer the holder gave, never
	# how soon it was able to give one.
	touch "$tmp/hold4"
	"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m4" "$tmp/hold4" go test -timeout 25m -run TestFoo ./... &
	if wait_answer "$tmp/m4" "$fork_s" && [ -e "$tmp/m4" ] && [ "$(slot_of "$tmp/m4")" = none ]; then
		ok 'unlocked: a -run filtered suite takes no slot'
	else
		bad 'unlocked: a -run filtered suite takes no slot' \
			"with both slots held, $(answer_of "$tmp/m4" "$fork_s")"
	fi
	rm -f "$tmp/hold4"

	# ARM 5: nor is a single package.
	touch "$tmp/hold5"
	"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m5" "$tmp/hold5" go test -timeout 25m ./internal/posse &
	if wait_answer "$tmp/m5" "$fork_s" && [ -e "$tmp/m5" ] && [ "$(slot_of "$tmp/m5")" = none ]; then
		ok 'unlocked: a single-package run takes no slot'
	else
		bad 'unlocked: a single-package run takes no slot' \
			"with both slots held, $(answer_of "$tmp/m5" "$fork_s")"
	fi
	rm -f "$tmp/hold5"

	# ARM 5b: but a tagged ARM of that same single package IS queued
	# (ranger-base-qp1hm). This is arm 5's control, and it has to be here
	# rather than inferred from it: internal/posse's suite is three tagged
	# binaries now, two of which name one package, so the rule arm 5 pins
	# would have let `make test` take one slot and run its other two arms
	# unqueued — the incident this lock exists for, rebuilt out of a single
	# seat. Queued means the marker does NOT appear while both slots are
	# held, which is the same evidence arm 2 reads.
	# An unqueued run writes its marker at once and says `none`, so reading
	# the SLOT is no test at all — both answers pass. What separates the two
	# is whether the marker appears: queued, it does not.
	#
	# But it must be an absence READ AFTER THE HOLDER HAS SPOKEN, not an
	# absence read off a five-second timer (ranger-base-4psg2). A fork that
	# had not been scheduled yet has no marker either, so the old spelling of
	# this arm went GREEN on a loaded box over a tagged run that would have
	# gone on to take a slot in front of it — the one direction that does not
	# announce itself. So wait for the queued LINE, and treat the marker
	# appearing at all as the failure it is.
	touch "$tmp/hold5b"
	"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m5b" "$tmp/hold5b" go test -timeout 25m -tags posse_arm2 ./internal/posse &
	h5b=$!
	if wait_answer "$tmp/m5b" "$fork_s" && [ ! -e "$tmp/m5b" ]; then
		ok 'queue: a tagged suite arm takes a slot'
	elif [ -e "$tmp/m5b" ]; then
		bad 'queue: a tagged suite arm takes a slot' \
			"the arm ran unqueued with both slots held: $(answer_of "$tmp/m5b" "$fork_s")"
	else
		bad 'queue: a tagged suite arm takes a slot' \
			"with both slots held, $(answer_of "$tmp/m5b" "$fork_s")"
	fi
	rm -f "$tmp/hold5b"
	kill "$h5b" 2>/dev/null
	wait "$h5b" 2>/dev/null

	# ARM 5c: and so is the one NAMED package measured to cost a full suite
	# (ranger-base-7zng1). `go test ./internal/treepins` is arm 5's rule
	# exactly — one package, no filter — and it is the run that reddened two
	# pulse hang guards by saturating this box beside a `make test`: 363.2s
	# warm, 679.1s cold, a median of 393.5s over 327 readings at or above
	# 60s. Arm 5 and this arm are each other's control: the rule has to let
	# `./internal/posse` through and hold this one, or it is either a
	# withdrawn exemption or no rule at all.
	#
	# Queued means the marker does NOT appear while both slots are held,
	# read after the holder has spoken — arm 5b's evidence, for arm 5b's
	# reason: an unqueued run writes its marker at once and says `none`, and
	# a fork that has not been scheduled has written nothing either.
	touch "$tmp/hold5c"
	"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m5c" "$tmp/hold5c" go test -timeout 25m -count=1 ./internal/treepins &
	h5c=$!
	if wait_answer "$tmp/m5c" "$fork_s" && [ ! -e "$tmp/m5c" ]; then
		ok 'queue: the named package that costs a full suite takes a slot'
	elif [ -e "$tmp/m5c" ]; then
		bad 'queue: the named package that costs a full suite takes a slot' \
			"it ran unqueued with both slots held: $(answer_of "$tmp/m5c" "$fork_s")"
	else
		bad 'queue: the named package that costs a full suite takes a slot' \
			"with both slots held, $(answer_of "$tmp/m5c" "$fork_s")"
	fi
	rm -f "$tmp/hold5c"
	kill "$h5c" 2>/dev/null
	wait "$h5c" 2>/dev/null

	# ARM 6: the queue drains. A holder finishes, and the waiter that arm 2
	# left queued takes the freed slot — which is also the proof that arm
	# 2's silence was a queue and not a deadlock.
	rm -f "$tmp/hold1"
	if wait_file "$tmp/m3" "$fork_s" && [ "$(slot_of "$tmp/m3")" = "$(slot_of "$tmp/m1")" ]; then
		ok 'queue: a freed slot is taken by the waiter'
	else
		bad 'queue: a freed slot is taken by the waiter' \
			"waiter got '$(slot_of "$tmp/m3")', freed slot was '$(slot_of "$tmp/m1")'"
	fi
	wait "$h1" 2>/dev/null

	# ARM 7: a slot held by a KILLED run is free. This is the whole reason
	# the lock is an flock and not a pidfile or a mkdir: `kill -9` runs no
	# cleanup, and a lock that needed one would wedge the queue for the
	# whole crew until somebody noticed.
	kill -9 "$h2" 2>/dev/null
	wait "$h2" 2>/dev/null
	touch "$tmp/hold7"
	"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m7" "$tmp/hold7" go test -timeout 25m ./... &
	local h7=$!
	if wait_file "$tmp/m7" "$fork_s" && [ "$(slot_of "$tmp/m7")" = "$(slot_of "$tmp/m2")" ]; then
		ok 'crash: the slot of a kill -9 run is reclaimed'
	else
		bad 'crash: the slot of a kill -9 run is reclaimed' \
			"new run got '$(slot_of "$tmp/m7")', killed run had '$(slot_of "$tmp/m2")'"
	fi
	rm -f "$tmp/hold3" "$tmp/hold7"
	wait "$h3" "$h7" 2>/dev/null

	# ARM 8: a wrapper running INSIDE another wrapper's slot does not take
	# a second one. Two slots for one run would double-count it against the
	# box, and at POSSE_SUITE_SLOTS=1 it is a wrapper deadlocked on itself.
	touch "$tmp/hold8"
	POSSE_SUITE_LOCK_HELD=1 "$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m8" "$tmp/hold8" go test -timeout 25m ./... &
	rm -f "$tmp/hold8"
	if wait_file "$tmp/m8" "$fork_s" && [ "$(slot_of "$tmp/m8")" = none ] &&
		log_has "$tmp/m8.log" 'already inside suite slot'; then
		ok 'nested: a run inside a held slot takes no second slot'
	else
		bad 'nested: a run inside a held slot takes no second slot' \
			"got '$(slot_of "$tmp/m8")'"
	fi

	# ARM 9: the opt-out works and is LOUD. A silent opt-out is how a
	# serialization guard becomes decorative.
	touch "$tmp/hold9"
	POSSE_SUITE_LOCK=0 "$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m9" "$tmp/hold9" go test -timeout 25m ./... &
	rm -f "$tmp/hold9"
	if wait_file "$tmp/m9" "$fork_s" && [ "$(slot_of "$tmp/m9")" = none ] &&
		log_has "$tmp/m9.log" unserialized; then
		ok 'opt-out: POSSE_SUITE_LOCK=0 runs unserialized and says so'
	else
		bad 'opt-out: POSSE_SUITE_LOCK=0 runs unserialized and says so' \
			"got '$(slot_of "$tmp/m9")', log: $(tr '\n' '|' <"$tmp/m9.log" 2>/dev/null)"
	fi

	# ARM 10: an explicit release frees the slot while the releasing
	# process is still ALIVE. Arm 6 only proves the kernel drops the lock
	# at exit, which is equally true of a suite_lock_release that does
	# nothing at all.
	touch "$tmp/hold10" "$tmp/hold11"
	"$tmp/releaser.sh" "$SUITE_LOCK_LIB" "$tmp/m10" "$tmp/hold10" go test -timeout 25m ./... &
	local h10=$!
	if wait_file "$tmp/m10.released" "$fork_s"; then
		"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m11" "$tmp/hold11" go test -timeout 25m ./... &
		if wait_file "$tmp/m11" "$fork_s" && kill -0 "$h10" 2>/dev/null &&
			[ "$(slot_of "$tmp/m11")" = "$(slot_of "$tmp/m10")" ]; then
			ok 'release: a slot handed back is free before the process exits'
		else
			bad 'release: a slot handed back is free before the process exits' \
				"releaser held '$(slot_of "$tmp/m10")', next run got '$(slot_of "$tmp/m11")'"
		fi
	else
		bad 'release: a slot handed back is free before the process exits' 'the releaser never released'
	fi
	rm -f "$tmp/hold10" "$tmp/hold11"

	# ARM 11: a wrapper under `set -euo pipefail` survives a QUEUED
	# acquire. scripts/gotest.sh runs that way, and "all slots busy" is
	# this library's ordinary answer — a non-zero return from a bare call
	# there kills the wrapper instead of queueing it, which turns a busy
	# box into a suite that will not start and says nothing about why.
	touch "$tmp/hold12" "$tmp/hold13"
	"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m12" "$tmp/hold12" go test -timeout 25m ./... &
	wait_file "$tmp/m12" "$fork_s" || bad 'set -e: a queued acquire does not kill the wrapper' 'rig holder never acquired'
	"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m13" "$tmp/hold13" go test -timeout 25m ./... &
	wait_file "$tmp/m13" "$fork_s" || bad 'set -e: a queued acquire does not kill the wrapper' 'rig holder never acquired'
	cat >"$tmp/strict.sh" <<'STRICT'
#!/usr/bin/env bash
set -euo pipefail
. "$1"
suite_lock_acquire go test -timeout 25m ./...
printf 'reached the run
'
suite_lock_release
printf 'reached the end
'
STRICT
	# Two slots are held, so this one queues. Wait until it SAYS it has
	# queued, then free a slot and require it to have got all the way
	# through. The `sleep 1` this replaces was a budget for the scheduler
	# (ranger-base-1p4ig): a fork not yet scheduled when the slot was freed
	# acquired straight away, and the arm went green without the queued
	# acquire it exists to test — safe direction, and still not measuring.
	# Its output is named `<marker>.log` so wait_answer's convention holds.
	#
	# And it asks WHICH answer came (ranger-base-lhaae). wait_answer returns
	# on the queued line OR on the wrapper's exit, so on its own it says
	# "answered", not "queued": a wrapper already through with both slots held
	# never stood in the queue this arm exists to test, and an unqueued
	# acquire under `set -e` returns 0 and reaches the end whether or not the
	# queued path is safe. That green would be as vacuous as the `sleep 1`
	# one, arrived at by a different road — so the queued LINE is the gate,
	# and a wrapper that is through without it FAILs saying so. Its rc then
	# separates the two ways that happens: `set -e` killed it in the acquire
	# (rc non-zero — the regression this arm is for) or it took a slot that
	# was not there to take (rc 0, and arm 2's property is broken too).
	local strict_queued=0
	( POSSE_SUITE_LOCK_POLL=0.2 bash "$tmp/strict.sh" "$SUITE_LOCK_LIB" >"$tmp/strict.rc.log" 2>&1; echo $? >"$tmp/strict.rc" ) &
	wait_answer "$tmp/strict.rc" "$fork_s" &&
		log_has "$tmp/strict.rc.log" 'waiting for suite lock' && strict_queued=1
	rm -f "$tmp/hold12"
	if [ "$strict_queued" = 1 ] && wait_file "$tmp/strict.rc" "$fork_s" &&
		[ "$(<"$tmp/strict.rc")" = 0 ] &&
		log_has "$tmp/strict.rc.log" 'reached the end'; then
		ok 'set -e: a queued acquire does not kill the wrapper'
	else
		bad 'set -e: a queued acquire does not kill the wrapper' \
			"queued=$strict_queued, rc=$(cat "$tmp/strict.rc" 2>/dev/null), out: $(tr '\n' '|' <"$tmp/strict.rc.log" 2>/dev/null)"
	fi
	rm -f "$tmp/hold13"

	wait 2>/dev/null

	# ARM 12: a POSSE_SUITE_SLOTS that is not a positive integer still runs
	# the suite, on the default, and NAMES the value it would not use. The
	# header's promise is that nothing in this file can make the suite
	# unrunnable, and a typo in that variable broke it three ways at once
	# (ranger-base-jhyiv): `seq 1 two` printed nothing, so the sweep tried no
	# slot, the acquire queued forever, and the line it queued behind read
	# "held by " and named nobody. This arm is the one that hangs — not
	# merely fails — on the unfixed script, which is why it is bounded.
	# The holder is killed by PID and never merely waited for: a script
	# without the check does not FAIL this arm, it hangs in it — the holder
	# is still in the acquire loop, so it never reaches the line that
	# watches its hold file, and a bare `wait` here would sit behind a
	# process that is never coming back. Its own pid, never a pattern (the
	# operator ruling of 2026-09-03).
	local n hp rc12=0
	for n in two 0 -1; do
		rm -f "$tmp/m14" "$tmp/m14.log"
		touch "$tmp/hold14"
		POSSE_SUITE_SLOTS=$n "$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m14" "$tmp/hold14" go test -timeout 25m ./... &
		hp=$!
		if ! wait_file "$tmp/m14" "$fork_s" || [ "$(slot_of "$tmp/m14")" = none ] ||
			! log_has "$tmp/m14.log" 'not a positive integer'; then
			rc12=1
			bad 'slots: a bad POSSE_SUITE_SLOTS runs on the default and says so' \
				"POSSE_SUITE_SLOTS=$n gave slot '$(slot_of "$tmp/m14")', log: $(tr '\n' '|' <"$tmp/m14.log" 2>/dev/null)"
		fi
		rm -f "$tmp/hold14"
		kill "$hp" 2>/dev/null
		wait "$hp" 2>/dev/null
	done
	[ "$rc12" = 0 ] && ok 'slots: a bad POSSE_SUITE_SLOTS runs on the default and says so'

	# ARM 13, the control for arm 12: the fallback is the DEFAULT width and
	# not a wider one. `seq` on this box counts DOWN when the end is below
	# the start, so before the fix POSSE_SUITE_SLOTS=-1 iterated i=1, 0, -1
	# and handed out THREE slots — a value meant to shut the queue off
	# widened it, silently. Without this arm, arm 12 is equally green over a
	# fallback that hands out as many slots as anyone asks for.
	touch "$tmp/hold15" "$tmp/hold16" "$tmp/hold17"
	local h15 h16 h17
	POSSE_SUITE_SLOTS=-1 "$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m15" "$tmp/hold15" go test -timeout 25m ./... &
	h15=$!
	wait_file "$tmp/m15" "$fork_s" || bad 'slots: a negative POSSE_SUITE_SLOTS does not widen the queue' 'first holder never acquired'
	POSSE_SUITE_SLOTS=-1 "$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m16" "$tmp/hold16" go test -timeout 25m ./... &
	h16=$!
	wait_file "$tmp/m16" "$fork_s" || bad 'slots: a negative POSSE_SUITE_SLOTS does not widen the queue' 'second holder never acquired'
	POSSE_SUITE_SLOTS=-1 "$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m17" "$tmp/hold17" go test -timeout 25m ./... &
	h17=$!
	# The third one's own answer, not a second on the clock
	# (ranger-base-1p4ig): a fork too slow to have queued yet read as proof
	# it had been refused, which is a false PASS for the arm that is meant
	# to catch a fallback handing out as many slots as anyone asks for.
	if ! wait_answer "$tmp/m17" "$fork_s"; then
		bad 'slots: a negative POSSE_SUITE_SLOTS does not widen the queue' \
			"the third holder: $(answer_of "$tmp/m17" "$fork_s")"
	elif [ -e "$tmp/m17" ]; then
		bad 'slots: a negative POSSE_SUITE_SLOTS does not widen the queue' \
			"a third suite ran anyway, on slot $(slot_of "$tmp/m17")"
	elif [ "$(slot_of "$tmp/m15")" = "$(slot_of "$tmp/m16")" ] ||
		[ "$(slot_of "$tmp/m15")" = none ] || [ "$(slot_of "$tmp/m16")" = none ]; then
		bad 'slots: a negative POSSE_SUITE_SLOTS does not widen the queue' \
			"the two that did run got slots '$(slot_of "$tmp/m15")' and '$(slot_of "$tmp/m16")'"
	else
		ok 'slots: a negative POSSE_SUITE_SLOTS does not widen the queue'
	fi
	rm -f "$tmp/hold15" "$tmp/hold16" "$tmp/hold17"
	# Same reason as arm 12: the third one may still be queued behind a
	# queue that never opens, and it is not coming back on its own.
	kill "$h15" "$h16" "$h17" 2>/dev/null
	wait "$h15" "$h16" "$h17" 2>/dev/null

	# ARM 14: the wrapper dies and a child of it does not. Arm 7 kills a
	# holder that has no children and watches the slot come back; this is
	# the case it cannot reach, and it is the one that cost this box half
	# its suite capacity for fifteen minutes (ranger-base-2fgu4). fd 9 is
	# inherited, so SIGKILL on the wrapper drops the wrapper's COPY of the
	# open file description and not the description itself.
	#
	# Three things have to hold at once, and the first two pull opposite
	# ways — which is why one arm and not two:
	#
	#   the slot stays HELD, because the header says it should: a test tree
	#   that outlives its wrapper is still spending the box. Without this
	#   half the arm goes green over a "fix" that gave fd 9 close-on-exec
	#   and silently reversed that decision.
	#
	#   --status NAMES the case, because until it did, a slot nobody was
	#   using and a live suite printed the same line.
	#
	#   and it names the SURVIVOR, because `ps` is denied in the cage, so
	#   the pid list from lsof is the only handle a seat has on what is
	#   still spending the slot.
	#
	# Its own lock dir at POSSE_SUITE_SLOTS=1, or "still held" is not
	# provable: with two slots a second suite takes the other one and the
	# arm measures nothing.
	local od=$tmp/orphan-locks arm14='orphan: a dead wrapper leaves the slot held by its child, and says so'
	local opid ochild before after queued=0 queued_why= drained=0 named=0 h18 h19 n held_re=
	mkdir -p "$od"
	orphan_status() { ( export POSSE_SUITE_LOCK_DIR="$od" POSSE_SUITE_SLOTS=1; suite_lock_status ); }
	touch "$tmp/hold18"
	POSSE_SUITE_LOCK_DIR="$od" POSSE_SUITE_SLOTS=1 \
		"$tmp/orphaner.sh" "$SUITE_LOCK_LIB" "$tmp/m18" "$tmp/hold18" go test -timeout 25m ./... &
	h18=$!
	if ! wait_file "$tmp/m18" "$fork_s" || [ "$(slot_of "$tmp/m18")" = none ]; then
		bad "$arm14" "the orphaning holder never acquired: $(tr '\n' '|' <"$tmp/m18.log" 2>/dev/null)"
		kill "$h18" 2>/dev/null
	else
		opid=$(marker_field "$tmp/m18" pid)
		# The control, and it must be taken BEFORE the kill: a --status
		# that printed the GONE line over every held slot would satisfy
		# the other half of this arm exactly as well as a working one.
		before=$(orphan_status)
		kill -9 "$h18" 2>/dev/null
		wait "$h18" 2>/dev/null
		# The kernel has to agree the acquirer is gone, or what follows
		# is a race and not a leak. Its own pid, never a pattern.
		n=0
		while kill -0 "$opid" 2>/dev/null && [ "$n" -lt $((fork_s * 10)) ]; do
			sleep 0.1
			n=$((n + 1))
		done
		after=$(orphan_status)

		# ...and a real queued suite still cannot have it. This is the
		# half that would catch a fix that freed the slot.
		touch "$tmp/hold19"
		POSSE_SUITE_LOCK_DIR="$od" POSSE_SUITE_SLOTS=1 \
			"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m19" "$tmp/hold19" go test -timeout 25m ./... &
		h19=$!
		# queued=1 only on the waiter's own announcement (ranger-base-1p4ig).
		# The `sleep 2` this replaces set it from an ABSENCE, so a fork that
		# had not been scheduled yet counted as a suite that could not have
		# the orphan's slot — a false pass for the half of this arm that
		# would catch a fix that freed it.
		if wait_answer "$tmp/m19" "$fork_s" && [ ! -e "$tmp/m19" ]; then
			queued=1
		else
			# queued=0 is two different failures and the FAIL line has to
			# say which: the waiter took the orphan's slot (the leak was
			# "fixed" by freeing it), or it never answered at all. Arms 2
			# and 13 already separate those; this one said only `queued=0`.
			queued_why=" ($(answer_of "$tmp/m19" "$fork_s"))"
		fi
		# Let the child go. The slot must drain to the waiter — which is
		# also the proof that the child was what held it, and that this
		# is a slot spent by a survivor and not a permanent wedge.
		rm -f "$tmp/hold18"
		if wait_file "$tmp/m19" "$fork_s" && [ "$(slot_of "$tmp/m19")" = "$(slot_of "$tmp/m18")" ]; then
			drained=1
		fi
		rm -f "$tmp/hold19"
		kill "$h19" 2>/dev/null
		wait "$h19" 2>/dev/null

		# ...and, where the box has an lsof, the SURVIVOR is named. That
		# is the half a seat cannot get any other way, so it is required
		# whenever it is available and said out loud when it is not — a
		# quietly skipped assertion is how a pin stops measuring.
		named=1
		if command -v lsof >/dev/null 2>&1; then
			ochild=$(marker_field "$tmp/m18" child)
			# Whole-pid, without \b: BSD grep and GNU grep do not
			# agree on it, and 5933 must not match 59330. Every entry
			# in the list is "<pid> <comm>", after ": " or ", ".
			held_re="still holding it: (.*, )?$ochild "
			[[ $after =~ $held_re ]] || named=0
		else
			printf 'note  %s: no lsof on this box, so the survivor is not named\n' "$arm14"
		fi

		if [ "$queued" = 1 ] && [ "$drained" = 1 ] && [ "$named" = 1 ] &&
			[[ $before == *'slot 1: HELD'* ]] &&
			[[ $before != *GONE* ]] &&
			[[ $after == *'slot 1: HELD'* ]] &&
			[[ $after == *"pid $opid"* ]] &&
			[[ $after == *'that pid is GONE'* ]]; then
			ok "$arm14"
		else
			bad "$arm14" \
				"queued=$queued$queued_why drained=$drained named=$named; alive: $(printf '%s' "$before" | tr '\n' '|'); dead: $(printf '%s' "$after" | tr '\n' '|')"
		fi
	fi

	# ARM 15: a slot dir this process may NOT open runs unserialized, at
	# once, instead of queueing against it forever (ranger-base-r3czg).
	#
	# This is the header's own rule — IT NEVER MAKES THE SUITE UNRUNNABLE —
	# on the one input that had never been tried: not a missing lock tool,
	# not a bad POSSE_SUITE_SLOTS, but a slot file the kernel refuses to
	# open. MEASURED 2026-09-10 on a codex seat whose sandbox did not grant
	# the slot dir: `suite-slot.*.lock: Operation not permitted`, three
	# `make test-arm*` runs that never started, and two waiting wrappers the
	# operator ended by hand. The open failure fell through the sweep's
	# `|| continue` into the same answer as a held slot, so the seat queued —
	# behind holders whose stamps it also could not read, which is why the
	# waiting line named nobody.
	#
	# Mode 000 on the slot files is the portable spelling of that refusal:
	# the dir is listable and `mkdir -p` succeeds, and it is the OPEN that is
	# denied — the sandbox's shape exactly. Under uid 0 mode denies nothing,
	# so there the arm says it measured nothing rather than printing like a
	# pass over a check that could not run.
	#
	# ITS CONTROL IS ARM 1, which runs the same holder against a writable
	# dir and gets a slot: without that pair, "slot:none, at once" is also
	# what a lock that never locks looks like. And the message is asserted by
	# its own words, not by "unserialized" alone — POSSE_SUITE_LOCK=0, a
	# missing python3 and an uncreatable dir all say that, and any of them
	# would make this arm green for the wrong reason.
	local cd=$tmp/caged-locks arm15='sandbox: an unopenable slot file runs unserialized, not queued'
	local h20
	mkdir -p "$cd"
	: >"$cd/suite-slot.1.lock"
	: >"$cd/suite-slot.2.lock"
	chmod 000 "$cd/suite-slot.1.lock" "$cd/suite-slot.2.lock"
	if [ "$(id -u)" = 0 ]; then
		printf 'note  %s: uid 0, where mode 000 denies nothing — NOT MEASURED here\n' "$arm15"
		ok "$arm15"
	else
		touch "$tmp/hold20"
		POSSE_SUITE_LOCK_DIR="$cd" \
			"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m20" "$tmp/hold20" go test -timeout 25m ./... &
		h20=$!
		# the one fork backstop against a 0.2s poll: a queued acquire would
		# still be waiting, and that is the whole finding — the hang, not the words.
		if ! wait_file "$tmp/m20" "$fork_s"; then
			bad "$arm15" 'the run never started — it is queued against a dir it cannot open, which is the hang this arm exists for'
		elif [ "$(slot_of "$tmp/m20")" != none ]; then
			bad "$arm15" "it took slot $(slot_of "$tmp/m20") out of a dir it cannot open"
		elif ! log_has "$tmp/m20.log" 'cannot open any slot file'; then
			bad "$arm15" "it ran unserialized without saying why: $(tr '\n' '|' <"$tmp/m20.log" 2>/dev/null)"
		else
			ok "$arm15"
		fi
		rm -f "$tmp/hold20"
		kill "$h20" 2>/dev/null
		wait "$h20" 2>/dev/null
	fi

	# ARM 16: one held slot beside one this process may not open is ONE
	# suite running, and the queued line says so (ranger-base-3poyb).
	#
	# Arm 15's dir is all-unopenable, which the sweep degrades on before any
	# of this is reached. The MIXED dir is the one that stays: a slot file
	# this seat cannot append to sitting next to one it can — one `sudo make
	# test` leaves a root-owned suite-slot.N.lock and every later run of that
	# seat is in that state permanently. There the queue behaves correctly
	# (one usable slot is not none, so it waits rather than degrading) and
	# the SENTENCE was wrong twice over: `_suite_lock_holders` answered from
	# `[ -f ]` and rendered the unopenable slot's empty stamp as a holder —
	# `another worktree (pid , since )` — and the count beneath it was
	# $_SUITE_LOCK_SLOTS, the queue's WIDTH, so it said two suites were
	# running when one was. That is the line an operator reads to decide
	# whether a run is queued or wedged, which is the whole of r3czg.
	#
	# BOTH halves are asserted, because either alone is passable by
	# accident: no phantom holder, and a count of 1. And the arm carries its
	# own CONTROL, in arm 3's log — over two ordinary held slots the same
	# reader must still say 2, or "1 of 2" is just a reader that drops
	# everything. Mode 000 again, and the same uid 0 abstention.
	local md=$tmp/mixed-locks arm16='sandbox: an unopenable slot is not counted as a holder'
	local h21 h22
	mkdir -p "$md"
	: >"$md/suite-slot.1.lock"
	: >"$md/suite-slot.2.lock"
	chmod 000 "$md/suite-slot.2.lock"
	if [ "$(id -u)" = 0 ]; then
		printf 'note  %s: uid 0, where mode 000 denies nothing — NOT MEASURED here\n' "$arm16"
		ok "$arm16"
	else
		touch "$tmp/hold21" "$tmp/hold22"
		POSSE_SUITE_LOCK_DIR="$md" \
			"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m21" "$tmp/hold21" go test -timeout 25m ./... &
		h21=$!
		if ! wait_file "$tmp/m21" "$fork_s"; then
			bad "$arm16" 'the holder never took the one openable slot, so there is no mixed dir to read'
		elif [ "$(slot_of "$tmp/m21")" != 1 ]; then
			bad "$arm16" "the holder answered slot '$(slot_of "$tmp/m21")', not the one slot it can open"
		else
			POSSE_SUITE_LOCK_DIR="$md" \
				"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m22" "$tmp/hold22" go test -timeout 25m ./... &
			h22=$!
			if ! wait_answer "$tmp/m22" "$fork_s"; then
				bad "$arm16" "$(answer_of "$tmp/m22" "$fork_s")"
			elif [ -e "$tmp/m22" ]; then
				bad "$arm16" "it took slot $(slot_of "$tmp/m22") with the other one held"
			elif log_has "$tmp/m22.log" '(pid , since )'; then
				bad "$arm16" "the queued line named a phantom holder: $(tr '\n' '|' <"$tmp/m22.log" 2>/dev/null)"
			elif ! wait_log "$tmp/m22.log" '1 of 2 slots hold a full suite' "$fork_s"; then
				bad "$arm16" "it counted the queue's width instead of its holders, or never said a number in ${fork_s}s: $(tr '\n' '|' <"$tmp/m22.log" 2>/dev/null)"
			elif ! log_has "$tmp/m22.log" 'cannot open and does not judge'; then
				bad "$arm16" "the unopenable slot was dropped without a word: $(tr '\n' '|' <"$tmp/m22.log" 2>/dev/null)"
			elif ! wait_log "$tmp/m3.log" '2 of 2 slots hold a full suite' "$fork_s"; then
				bad "$arm16" "the control failed: over arm 3's two ordinary held slots the same reader said $(tr '\n' '|' <"$tmp/m3.log" 2>/dev/null) — a holders reader that dropped every slot would pass the arm above"
			else
				ok "$arm16"
			fi
			rm -f "$tmp/hold22"
			kill "$h22" 2>/dev/null
			wait "$h22" 2>/dev/null
		fi
		rm -f "$tmp/hold21"
		kill "$h21" 2>/dev/null
		wait "$h21" 2>/dev/null
	fi
	chmod 644 "$md/suite-slot.2.lock" 2>/dev/null

	# ARM 17: the unopenable slot's kernel line is said ONCE PER ACQUIRE, not
	# once per poll (ranger-base-xgseo).
	#
	# Arm 16's dir again, with the modes swapped: the UNOPENABLE slot is
	# numbered 1 and the usable one 2, so every sweep reaches the bad slot
	# before it can take the good one. Arm 16's own layout cannot measure
	# this — there the winning sweep returns on slot 1 and never tries slot 2,
	# so "it acquired" proves nothing about how often slot 2 was spoken of.
	#
	# HOW MANY SWEEPS THIS ARM IS WORTH, without timing one. The queued run
	# announces (sweep 1 tried slot 1), then the holder's slot is handed back
	# and the run ACQUIRES slot 2 — which it can only do from a later sweep,
	# and every sweep walks slot 1 first. So its marker is positive evidence
	# of at least two failed opens of slot 1, which is the defect's minimum
	# reproduction. Nothing here sleeps for a number of polls and then reads:
	# a loaded box that managed fewer would make that arm vacuously green,
	# which is the ranger-base-4psg2 defect wearing this bead's clothes.
	#
	# TWO-SIDED, because a count is the one assertion that can fail both
	# ways: 0 is a fix that blinded the open and left a cage with no words at
	# all, many is the bug. Only 1 passes.
	#
	# ITS CONTROL IS ARM 15's LOG, where the rc=3 path must still name EVERY
	# slot exactly once — that is the case the suppression must not reach,
	# and the two assertions together are the whole of "once per distinct
	# slot per acquire".
	local xd=$tmp/repeat-locks arm17='sandbox: an unopenable slot is named once per acquire, not once per poll'
	local h23 h24 bad_slot=suite-slot.1.lock
	mkdir -p "$xd"
	: >"$xd/suite-slot.1.lock"
	: >"$xd/suite-slot.2.lock"
	chmod 000 "$xd/suite-slot.1.lock"
	if [ "$(id -u)" = 0 ]; then
		printf 'note  %s: uid 0, where mode 000 denies nothing — NOT MEASURED here\n' "$arm17"
		ok "$arm17"
	else
		touch "$tmp/hold23" "$tmp/hold24"
		POSSE_SUITE_LOCK_DIR="$xd" \
			"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m23" "$tmp/hold23" go test -timeout 25m ./... &
		h23=$!
		if ! wait_file "$tmp/m23" "$fork_s"; then
			bad "$arm17" 'the holder never took the one openable slot, so nothing was queued against it'
		elif [ "$(slot_of "$tmp/m23")" != 2 ]; then
			bad "$arm17" "the holder answered slot '$(slot_of "$tmp/m23")', not the one slot it can open"
		else
			POSSE_SUITE_LOCK_DIR="$xd" \
				"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m24" "$tmp/hold24" go test -timeout 25m ./... &
			h24=$!
			if ! wait_answer "$tmp/m24" "$fork_s"; then
				bad "$arm17" "$(answer_of "$tmp/m24" "$fork_s")"
			elif [ -e "$tmp/m24" ]; then
				bad "$arm17" "it took slot $(slot_of "$tmp/m24") with the other one held"
			else
				# The handback. Until this lands the queued run has swept
				# once; its marker is what says it swept again.
				rm -f "$tmp/hold23"
				if ! wait_file "$tmp/m24" "$fork_s"; then
					bad "$arm17" 'the queued run never took the freed slot, so no second sweep is proven and the count below would measure nothing'
				elif [ "$(slot_of "$tmp/m24")" != 2 ]; then
					bad "$arm17" "the freed slot came back as '$(slot_of "$tmp/m24")'"
				elif [ "$(log_count "$tmp/m24.log" "$bad_slot")" != 1 ]; then
					bad "$arm17" "across at least two sweeps the kernel's open failure was printed $(log_count "$tmp/m24.log" "$bad_slot") times, wanted exactly 1 (0 is blinded, more is the poll-repeat)"
				elif [ "$(log_count "$tmp/m20.log" suite-slot.1.lock)" != 1 ] ||
					[ "$(log_count "$tmp/m20.log" suite-slot.2.lock)" != 1 ]; then
					bad "$arm17" "the control failed: over arm 15's all-unopenable dir the kernel named slot 1 $(log_count "$tmp/m20.log" suite-slot.1.lock) and slot 2 $(log_count "$tmp/m20.log" suite-slot.2.lock) times, wanted 1 each — the degrade path must still say WHICH file and WHY"
				else
					ok "$arm17"
				fi
			fi
			rm -f "$tmp/hold24"
			kill "$h24" 2>/dev/null
			wait "$h24" 2>/dev/null
		fi
		rm -f "$tmp/hold23"
		kill "$h23" 2>/dev/null
		wait "$h23" 2>/dev/null
	fi
	chmod 644 "$xd/suite-slot.1.lock" 2>/dev/null

	# ARM 18: a squatted slot (ranger-base-og2zi). ~/.cache/posse is granted
	# to every seat, so any of them can flock the slots and stay alive, and
	# before the bound every queued suite waited behind it forever — named by
	# a stamp the squatter wrote itself.
	#
	# The squatter here is a real holder that then REWRITES its stamp to name
	# pid 1 and a worktree that is not its own, which is the lie the bead is
	# about. Four things at once:
	#
	#   the waiter QUEUED first (its queued line), so the give-up below is
	#   the bound expiring and not a sweep that never saw the slot held;
	#   it then ran unserialized, slot none, and said so;
	#   the slot is STILL held by the squatter — the bound gives up the
	#   queue, it does not take the slot; that is the control for a "fix"
	#   that freed it;
	#   and the holder is named by the KERNEL, as the squatter's real pid,
	#   with the forged stamp printed only under its label. A box with no
	#   /proc fdinfo cannot measure that half and says so; there the label
	#   alone is required.
	# THE NAMING ASSERTIONS ARE ON THE GIVE-UP LINE, not on the log
	# (ranger-base-x5zmk). An acquire that queued and then gave up says the
	# holders TWICE — once at the announce, once at the give-up — so a
	# `log_has` over the whole of m26.log is answered by the waiting line
	# alone. MEASURED 2026-11-22: with `held=$(_suite_lock_holders | ...)`
	# in the give-up branch blanked, and again with that read moved AFTER
	# the say, this arm stayed green over a give-up line reading `held by:
	# nobody this seat can name`. The give-up line is the one a reader sees
	# when their suite went unserialized, which is the half of the bead the
	# bound is for, so it is the line that has to carry the name.
	local sd=$tmp/squat-locks arm18='squat: a queue held past POSSE_SUITE_LOCK_WAIT runs unserialized, naming the holder by the kernel'
	local h25 h26 squat_status kern_re giveup
	mkdir -p "$sd"
	touch "$tmp/hold25" "$tmp/hold26"
	POSSE_SUITE_LOCK_DIR="$sd" POSSE_SUITE_SLOTS=1 \
		"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m25" "$tmp/hold25" go test -timeout 25m ./... &
	h25=$!
	if ! wait_file "$tmp/m25" "$fork_s" || [ "$(slot_of "$tmp/m25")" != 1 ]; then
		bad "$arm18" "the squatter never took the only slot: $(tr '\n' '|' <"$tmp/m25.log" 2>/dev/null)"
	else
		# Through a second open, as _suite_lock_stamp does: the flock is
		# on the squatter's description, not on these bytes.
		printf 'pid: 1\nsince: 1970-01-01T00:00:00Z\nworktree: /forged/stamp\n' >"$sd/suite-slot.1.lock"
		POSSE_SUITE_LOCK_DIR="$sd" POSSE_SUITE_SLOTS=1 POSSE_SUITE_LOCK_WAIT=1 \
			"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m26" "$tmp/hold26" go test -timeout 25m ./... &
		h26=$!
		# Whole-pid: every entry of the kernel's list follows "pid " or
		# ", " and is followed by " <comm>", so 5933 cannot match 59330.
		kern_re="(pid |, )$h25 "
		# The marker's ARRIVAL is the positive evidence here: a waiter
		# that never writes one inside the backstop is a wait that is not
		# bounded.
		if ! wait_file "$tmp/m26" "$fork_s"; then
			bad "$arm18" "the waiter never got through the acquire, so the wait is not bounded: $(tr '\n' '|' <"$tmp/m26.log" 2>/dev/null)"
		elif ! squat_status=$( (export POSSE_SUITE_LOCK_DIR="$sd" POSSE_SUITE_SLOTS=1; suite_lock_status) ); then
			bad "$arm18" "--status failed over the squatted dir: $squat_status"
		elif [ "$(slot_of "$tmp/m26")" != none ]; then
			bad "$arm18" "the waiter took slot $(slot_of "$tmp/m26") from a live squatter"
		elif ! log_has "$tmp/m26.log" 'waiting for suite lock'; then
			bad "$arm18" "the waiter never queued, so nothing here measured the bound: $(tr '\n' '|' <"$tmp/m26.log" 2>/dev/null)"
		elif ! log_has "$tmp/m26.log" 'running unserialized rather than queueing forever'; then
			bad "$arm18" "the waiter did not say it gave up the queue: $(tr '\n' '|' <"$tmp/m26.log" 2>/dev/null)"
		elif [[ $squat_status != *'slot 1: HELD'* ]]; then
			bad "$arm18" "the squatter no longer holds the slot, so the bound freed it: $(printf '%s' "$squat_status" | tr '\n' '|')"
		elif ! log_has "$tmp/m26.log" "which any seat can write"; then
			bad "$arm18" "the forged stamp was printed without its label: $(tr '\n' '|' <"$tmp/m26.log" 2>/dev/null)"
		elif ! giveup=$(log_line "$tmp/m26.log" 'running unserialized rather than queueing forever'); then
			bad "$arm18" "no give-up line to read, though the log carries its phrase: $(tr '\n' '|' <"$tmp/m26.log" 2>/dev/null)"
		elif [ -d /proc/self/fdinfo ] && command -v python3 >/dev/null 2>&1; then
			if ! { [[ $(<"$tmp/m26.log") =~ $kern_re ]] &&
				log_has "$tmp/m26.log" 'says /forged/stamp (pid 1' &&
				[[ $squat_status =~ held,\ per\ /proc\ fdinfo,\ by:\ (.*,\ )?$h25\  ]]; }; then
				bad "$arm18" "the kernel did not name the squatter (pid $h25) over its forged stamp: log: $(tr '\n' '|' <"$tmp/m26.log" 2>/dev/null); status: $(printf '%s' "$squat_status" | tr '\n' '|')"
			elif ! [[ $giveup =~ $kern_re ]] || [[ $giveup != *'says /forged/stamp (pid 1'* ]]; then
				# The paragraph above the arm: the waiting line answers
				# every assertion over the whole log, so this one is
				# asked of the give-up LINE and of nothing else.
				bad "$arm18" "the give-up line does not name the squatter (pid $h25) over its labelled stamp, so a reader whose suite went unserialized is not told who held it: $giveup"
			else
				ok "$arm18"
			fi
		else
			printf 'note  %s: no /proc fdinfo or python3 here, so the kernel half is NOT MEASURED\n' "$arm18"
			if [[ $giveup == *"/forged/stamp (pid 1, since 1970-01-01T00:00:00Z) (per the slot's own stamp, which any seat can write)"* ]]; then
				ok "$arm18"
			else
				bad "$arm18" "the stamp-only fallback is not labelled on the give-up line: $giveup"
			fi
		fi
		rm -f "$tmp/hold26"
		kill "$h26" 2>/dev/null
		wait "$h26" 2>/dev/null
	fi
	rm -f "$tmp/hold25"
	kill "$h25" 2>/dev/null
	wait "$h25" 2>/dev/null

	# ARM 19: the kernel reader answers about THIS slot, and not about every
	# flock on the box (ranger-base-x5zmk, from ranger-base-gm54k).
	#
	# _suite_lock_kernel_holders walks every /proc/<pid>/fdinfo, keeps the fds
	# carrying a FLOCK line, and then CONFIRMS by dev+ino through
	# /proc/<pid>/fd/<fd> that the fd is this slot file. Drop that one
	# confirmation and it reports every process on the box holding any flock
	# at all. MEASURED 2026-11-22 (linux 7.2.15-1-omarchy, 16 cores) against
	# one real squatter: TEN processes named as the slot's holders, a desktop
	# audio daemon among them. That is the bead's own symptom — a waiter that
	# misnames the holder — with the kernel's authority attached to it, which
	# is worse than the stamp it replaced.
	#
	# ARM 18 DOES NOT SEE IT, and that is an accident of this box. It greps
	# for the squatter's real pid; the reader keeps the 8 lowest-numbered
	# pids; a freshly forked squatter sorts last. So on a box holding more
	# than 8 unrelated flocks the cap drops the very pid arm 18 looks for and
	# the arm reds — and lift the cap in the same mutant and arm 18 is GREEN
	# with the ten-process line still printed. What reds there is the cap, on
	# a busy box only, so the confirmation had no positive control at all.
	#
	# Hence the decoy, and hence all three halves. A correct reader over a
	# slot in a dir this rig just made names the holder and whatever children
	# inherited its fd 9 — three processes at the outside:
	#
	#   the SQUATTER is named, or the two halves below are vacuous over an
	#   empty list;
	#   the DECOY is not, which is the defect on a box with few enough flocks
	#   to fit under the cap;
	#   and the list is not TRUNCATED, which is the same defect on a box with
	#   more, where the cap is what hides it. "and N more" over one fresh slot
	#   file means the reader is answering about something else. Between them
	#   there is no flock count at which the mutant survives.
	local kd=$tmp/confirm-locks arm19='squat: the kernel names the holders of THIS slot and not every flock on the box'
	local h27 h28 dpid kern19 holder_re decoy_re trunc_re
	mkdir -p "$kd"
	touch "$tmp/hold27" "$tmp/hold28"
	POSSE_SUITE_LOCK_DIR="$kd" POSSE_SUITE_SLOTS=1 \
		"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m27" "$tmp/hold27" go test -timeout 25m ./... &
	h27=$!
	"$tmp/decoy.sh" "$SUITE_LOCK_LIB" "$tmp/decoy.flock" "$tmp/m28" "$tmp/hold28" &
	h28=$!
	if ! wait_file "$tmp/m27" "$fork_s" || [ "$(slot_of "$tmp/m27")" != 1 ]; then
		bad "$arm19" "the holder never took the only slot: $(tr '\n' '|' <"$tmp/m27.log" 2>/dev/null)"
	elif ! wait_file "$tmp/m28" "$fork_s" || [ "$(marker_field "$tmp/m28" flock)" != yes ]; then
		bad "$arm19" "the decoy never took its own flock, so there is no unrelated lock here to confirm against: $(tr '\n' '|' <"$tmp/m28" 2>/dev/null)"
	elif ! [ -d /proc/self/fdinfo ] || ! command -v python3 >/dev/null 2>&1; then
		printf 'note  %s: no /proc fdinfo or python3 here, so this arm is NOT MEASURED\n' "$arm19"
		ok "$arm19"
	else
		dpid=$(marker_field "$tmp/m28" pid)
		# Read in THIS shell: the reader is a library function and the
		# subject is what it returns, so there is no wrapper between the
		# assertion and the answer.
		kern19=$(_suite_lock_kernel_holders "$kd/suite-slot.1.lock") || kern19=''
		# Whole-pid, and the list is "pid comm, pid comm" with no prefix of
		# its own, so the first entry is anchored at the start (arm 18's
		# regex matches the LINE, which has one).
		holder_re="(^|, )$h27 "
		decoy_re="(^|, )$dpid "
		trunc_re=', and [0-9]+ more$'
		if ! [[ $kern19 =~ $holder_re ]]; then
			bad "$arm19" "the kernel did not name the slot's own holder (pid $h27), so the two halves below are vacuous: '$kern19'"
		elif [[ $kern19 =~ $decoy_re ]]; then
			bad "$arm19" "the kernel named the decoy (pid $dpid) as a holder of this slot; it holds an flock on $tmp/decoy.flock and no slot at all: '$kern19'"
		elif [[ $kern19 =~ $trunc_re ]]; then
			bad "$arm19" "the kernel's list over one slot file in a dir this rig just made is capped and truncated, so it is answering about other flocks on this box and the cap is hiding them: '$kern19'"
		else
			ok "$arm19"
		fi
	fi
	rm -f "$tmp/hold27" "$tmp/hold28"
	kill "$h27" "$h28" 2>/dev/null
	wait "$h27" "$h28" 2>/dev/null

	# ARM 20: a bad POSSE_SUITE_LOCK_WAIT runs on the default and says so
	# (ranger-base-x5zmk, from ranger-base-gm54k). Arm 12's property, for the
	# variable arm 12's validator was copied for.
	#
	# The asymmetry is the argument. POSSE_SUITE_SLOTS has TWO arms for
	# exactly this validator — arms 12 and 13 — and the bound got the same
	# validator and neither of them, so no arm anywhere set a bad
	# POSSE_SUITE_LOCK_WAIT and its "is not a positive integer" line was a
	# sentence no run on this box had ever printed. MEASURED 2026-11-22:
	# relaxing `[ "$n" -ge 1 ]` to `-ge 0` in _suite_lock_wait_bound left
	# every arm of this self-test green.
	#
	# The message is asserted WHOLE — variable name, the value, and the
	# default it fell back to. `not a positive integer` on its own is the
	# sibling validator's sentence too, and the file carries that same `[
	# "$n" -ge 1 ]` line TWICE: a mutant aimed at the first occurrence grades
	# _suite_lock_slots and reds arm 12, which reads exactly like a kill.
	local arm20='bound: a bad POSSE_SUITE_LOCK_WAIT runs on the default and says so'
	local bn hb rc20=0
	for bn in two 0 -1; do
		rm -f "$tmp/m29" "$tmp/m29.log"
		touch "$tmp/hold29"
		POSSE_SUITE_LOCK_DIR="$tmp/bound-locks" POSSE_SUITE_LOCK_WAIT=$bn \
			"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m29" "$tmp/hold29" go test -timeout 25m ./... &
		hb=$!
		if ! wait_file "$tmp/m29" "$fork_s" || [ "$(slot_of "$tmp/m29")" = none ] ||
			! log_has "$tmp/m29.log" "POSSE_SUITE_LOCK_WAIT='$bn' is not a positive integer — using 3600"; then
			rc20=1
			bad "$arm20" \
				"POSSE_SUITE_LOCK_WAIT=$bn gave slot '$(slot_of "$tmp/m29")', log: $(tr '\n' '|' <"$tmp/m29.log" 2>/dev/null)"
		fi
		rm -f "$tmp/hold29"
		# Its own pid, never a pattern, and the same reason as arm 12: a
		# holder still inside the acquire never reaches the line that
		# watches its hold file.
		kill "$hb" 2>/dev/null
		wait "$hb" 2>/dev/null
	done
	[ "$rc20" = 0 ] && ok "$arm20"

	# ARM 21, the control for arm 20: the fallback is the DEFAULT bound and
	# not the bad value. Arm 13 is this arm for POSSE_SUITE_SLOTS and the
	# defect has the same shape — a value meant to BOUND the queue, taken,
	# turns the queue off instead.
	#
	# 0 is the value that matters, because it is the one a reader reaches for
	# to mean "do not wait". Taken, `waited` is 0 on the first pass of the
	# loop, so `[ 0 -ge 0 ]` holds and the acquire gives up the queue before
	# it has ever announced that it was queued: no run on this box queues
	# again, and the queue the self-test is here to prove is off while every
	# other arm stays green. Without this arm, arm 20 is equally green over a
	# validator that accepts it.
	local arm21='bound: a POSSE_SUITE_LOCK_WAIT of 0 does not turn the queue off'
	local qd=$tmp/bound0-locks h30 h31
	mkdir -p "$qd"
	touch "$tmp/hold30" "$tmp/hold31"
	POSSE_SUITE_LOCK_DIR="$qd" POSSE_SUITE_SLOTS=1 \
		"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m30" "$tmp/hold30" go test -timeout 25m ./... &
	h30=$!
	if ! wait_file "$tmp/m30" "$fork_s" || [ "$(slot_of "$tmp/m30")" != 1 ]; then
		bad "$arm21" "the holder never took the only slot: $(tr '\n' '|' <"$tmp/m30.log" 2>/dev/null)"
	else
		POSSE_SUITE_LOCK_DIR="$qd" POSSE_SUITE_SLOTS=1 POSSE_SUITE_LOCK_WAIT=0 \
			"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m31" "$tmp/hold31" go test -timeout 25m ./... &
		h31=$!
		# wait_answer returns on EITHER answer, so no verdict here is spent
		# on the clock: the queued line is this arm's property, and a
		# MARKER against a held single slot can only be the give-up, which
		# is the defect. The correct run is then queued for the default
		# 3600s and is killed below, exactly as arm 13's third holder is.
		if ! wait_answer "$tmp/m31" "$fork_s"; then
			bad "$arm21" "the waiter: $(answer_of "$tmp/m31" "$fork_s")"
		elif [ -e "$tmp/m31" ]; then
			bad "$arm21" \
				"POSSE_SUITE_LOCK_WAIT=0 was taken as the bound: the waiter left the acquire on slot '$(slot_of "$tmp/m31")' without ever queueing, log: $(tr '\n' '|' <"$tmp/m31.log" 2>/dev/null)"
		elif ! log_has "$tmp/m31.log" "POSSE_SUITE_LOCK_WAIT='0' is not a positive integer — using 3600"; then
			bad "$arm21" \
				"the waiter queued, but never said the value had been refused, so a reader cannot tell the bound they set from the one in force: $(tr '\n' '|' <"$tmp/m31.log" 2>/dev/null)"
		else
			ok "$arm21"
		fi
		rm -f "$tmp/hold31"
		kill "$h31" 2>/dev/null
		wait "$h31" 2>/dev/null
	fi
	rm -f "$tmp/hold30"
	kill "$h30" 2>/dev/null
	wait "$h30" 2>/dev/null

	# ARM 22: the give-up line names who holds the slot NOW, and not who held
	# it when the queue was announced (ranger-base-x5zmk, from
	# ranger-base-gm54k). The ordering the give-up branch's own comment
	# claims — "the holders are read before the say, in this order" — and the
	# half arm 18 cannot reach even with its assertions moved onto the right
	# line.
	#
	# WHY IT IS A SEPARATE FIXTURE. `held` is set TWICE in one acquire: once
	# in the announce block, once in the give-up branch. Delete the second
	# read and the first one's value is still in scope, so the line is
	# populated and every naming assertion over it passes — MEASURED
	# 2026-11-22: moving the give-up read after the say leaves all 23 other
	# arms green, arm 18 included. What it names is then the holder AT THE
	# ANNOUNCE, which on a real queue is the default bound ago: an hour-stale
	# pid, under a line that tells the reader to go check whether that pid is
	# a suite.
	#
	# WHY THE STAMP AND NOT THE SLOT. Handing the slot from one squatter to
	# another cannot be done without the waiter winning the sweep in between
	# — there is one slot, and releasing it is the waiter's chance to take
	# it. So the squatter stays and its STAMP changes, which is the same
	# discriminator for this line (the stamp is the holder half a reader
	# acts on) and races nothing.
	#
	# WHY THE SLOW POLL. A rig that had to rewrite the stamp before a bound
	# expired would be timing its own assertion, which is the
	# ranger-base-stbh0 class. At POLL=3 and WAIT=1 the loop is structural
	# instead: pass 1 sweeps, announces (waited=0) and SLEEPS 3s; pass 2
	# sweeps and gives up (waited=3). The rewrite goes in at the head of that
	# sleep, a whole poll interval before the branch that reads it can run,
	# and the arm costs the one sleep.
	local hd=$tmp/handover-locks arm22='bound: the give-up line names who holds the slot now, not who held it at the announce'
	local h32 h33 announce32 giveup32
	mkdir -p "$hd"
	touch "$tmp/hold32" "$tmp/hold33"
	POSSE_SUITE_LOCK_DIR="$hd" POSSE_SUITE_SLOTS=1 \
		"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m32" "$tmp/hold32" go test -timeout 25m ./... &
	h32=$!
	if ! wait_file "$tmp/m32" "$fork_s" || [ "$(slot_of "$tmp/m32")" != 1 ]; then
		bad "$arm22" "the squatter never took the only slot: $(tr '\n' '|' <"$tmp/m32.log" 2>/dev/null)"
	else
		printf 'pid: 1\nsince: 1970-01-01T00:00:00Z\nworktree: /first/stamp\n' >"$hd/suite-slot.1.lock"
		POSSE_SUITE_LOCK_DIR="$hd" POSSE_SUITE_SLOTS=1 POSSE_SUITE_LOCK_WAIT=1 POSSE_SUITE_LOCK_POLL=3 \
			"$tmp/holder.sh" "$SUITE_LOCK_LIB" "$tmp/m33" "$tmp/hold33" go test -timeout 25m ./... &
		h33=$!
		# WAIT FOR THE ANNOUNCE OR FOR THE ACQUIRE ITSELF, whichever lands
		# first, which is exactly `wait_answer`'s question
		# (ranger-base-8jxnl). A `wait_log` for the announce alone can only
		# end two ways: the announce, or the whole backstop. On a lock that
		# hands out the slot nothing ever queues, so the announce is never
		# coming and this arm spent `fork_s` in full before printing the
		# failure it could print at second one — MEASURED 2026-12-26, this
		# box: with `_suite_lock_flock` stubbed to `return 0` (the mutation
		# TestQATheSuiteQueueSelfTestCanFail plants) the whole self-test took
		# 65s, every arm but this one reported by 4s, and 61 of those seconds
		# were this line. internal/treepins runs two MUTATED copies of this
		# script, so every seat paid it through `make test`.
		#
		# The marker is positive evidence of the same fact: the holder writes
		# it only once `suite_lock_acquire` has RETURNED, so once it exists
		# there is no announce left to be stale from and the arm is already
		# decided. The clean path is untouched — on a real queue the announce
		# reaches the log a whole poll interval before the acquire returns,
		# strictly ordered inside the one process (holder.sh redirects the
		# acquire's stderr to `$marker.log` and writes `$marker` after it), so
		# `wait_answer` still returns on the announce and never on the marker.
		# NOT a smaller backstop: `fork_s` is 60 for ranger-base-4psg2's
		# reasons and this arm still gets all of it when the fork is merely
		# slow.
		if ! wait_answer "$tmp/m33" "$fork_s" || ! log_has "$tmp/m33.log" 'waiting for suite lock'; then
			bad "$arm22" "the waiter never queued, so there is no announce to be stale from: $(tr '\n' '|' <"$tmp/m33.log" 2>/dev/null)"
		else
			# Inside the 3s sleep the announce just entered.
			printf 'pid: 1\nsince: 1970-01-01T00:00:00Z\nworktree: /second/stamp\n' >"$hd/suite-slot.1.lock"
			announce32=$(log_line "$tmp/m33.log" 'waiting for suite lock') || announce32=''
			if ! wait_file "$tmp/m33" "$fork_s"; then
				bad "$arm22" "the waiter never got through the acquire: $(tr '\n' '|' <"$tmp/m33.log" 2>/dev/null)"
			elif [[ $announce32 != *'/first/stamp'* ]]; then
				# The control: without it a reader that named NOTHING at
				# the announce would satisfy the assertion below.
				bad "$arm22" "the announce did not read the first stamp, so nothing here went stale: $announce32"
			elif ! giveup32=$(log_line "$tmp/m33.log" 'running unserialized rather than queueing forever'); then
				bad "$arm22" "the waiter did not say it gave up the queue: $(tr '\n' '|' <"$tmp/m33.log" 2>/dev/null)"
			elif [[ $giveup32 == *'/first/stamp'* ]] || [[ $giveup32 != *'/second/stamp'* ]]; then
				bad "$arm22" "the give-up line names the holder as it was at the announce, one bound ago, and not as it is now: $giveup32"
			else
				ok "$arm22"
			fi
		fi
		rm -f "$tmp/hold33"
		kill "$h33" 2>/dev/null
		wait "$h33" 2>/dev/null
	fi
	rm -f "$tmp/hold32"
	kill "$h32" 2>/dev/null
	wait "$h32" 2>/dev/null

	# ARMS 23-27: the argv a wrapper runs (ranger-base-y587i). suite_lock_argv
	# is a pure function of one array, so these arms are this shell calling it
	# and reading what it set — no forks, no holders, nothing to wait for. Its
	# one line of output is redirected per call rather than into a subshell:
	# a redirection on a function call keeps the array it sets, and a `( … )`
	# would throw it away.
	local argv_say="$tmp/argvsay" argv_got= argv_said= argv_row= argv_bad=

	# The row this exists for: a full suite, no -count, so the flag is added
	# at the end and the rest of the line is byte-identical. The string is
	# compared whole, which is also the "nothing else is added, dropped or
	# reordered" claim — a reader that only grepped for -count=1 would pass
	# over a reordered -timeout.
	suite_lock_argv go test -timeout 25m ./... 2>"$argv_say"
	argv_got="${SUITE_LOCK_ARGV[*]}"
	if [ "$argv_got" = 'go test -timeout 25m ./... -count=1' ]; then
		ok 'argv: a queued suite with no -count gets -count=1, and nothing else moves'
	else
		bad 'argv: a queued suite with no -count gets -count=1, and nothing else moves' "got '$argv_got'"
	fi

	# ...and it SAYS so. A seat whose suite suddenly takes 281s where it took
	# 1031s, or whose `make test` output is being read by somebody hunting a
	# wall, has to be able to see that a flag it did not type is on the line.
	argv_said=$(<"$argv_say")
	case $argv_said in
	*'added -count=1'*'2.95 GB'*) ok 'argv: the addition is said out loud, with the measurement' ;;
	*) bad 'argv: the addition is said out loud, with the measurement' "said '${argv_said//$'\n'/|}'" ;;
	esac

	# A -count the CALLER spelled is left exactly as typed, in every spelling
	# go accepts — including a value that is not 1, which is a flake hunt and
	# not a forgotten flag (the header's table measures that any -count
	# suppresses the testlog, so no value of it is the memory class). A
	# second -count appended here would also be the one that wins, silently
	# undoing what the caller asked for.
	argv_bad=
	for argv_row in \
		'go test -count=1 -timeout 25m ./...' \
		'go test -count 1 -timeout 25m ./...' \
		'go test -count=3 -timeout 25m ./...' \
		'go test -test.count=1 -timeout 25m ./...'; do
		suite_lock_argv $argv_row 2>"$argv_say"
		argv_got="${SUITE_LOCK_ARGV[*]}"
		[ "$argv_got" = "$argv_row" ] || argv_bad="wanted '$argv_row', got '$argv_got'"
	done
	if [ -z "$argv_bad" ]; then
		ok 'argv: a -count the caller spelled is left alone, in every spelling'
	else
		bad 'argv: a -count the caller spelled is left alone, in every spelling' "$argv_bad"
	fi

	# THE CONTROL for all of the above: a run the queue does not take a slot
	# for is not a run this function touches either. One predicate decides
	# both, so a `-run` filter and a single named package — the runs a person
	# does while thinking, arms 4 and 5 — come back untouched.
	argv_bad=
	for argv_row in \
		'go test -run TestFoo -timeout 25m ./...' \
		'go test -timeout 25m ./internal/posse'; do
		suite_lock_argv $argv_row 2>"$argv_say"
		argv_got="${SUITE_LOCK_ARGV[*]}"
		[ "$argv_got" = "$argv_row" ] || argv_bad="wanted '$argv_row', got '$argv_got'"
		if [ -s "$argv_say" ]; then
			argv_bad="$argv_bad; and it said something about a line it did not touch"
		fi
	done
	if [ -z "$argv_bad" ]; then
		ok 'argv: a run the queue would not take a slot for is not touched, and nothing is said'
	else
		bad 'argv: a run the queue would not take a slot for is not touched, and nothing is said' "$argv_bad"
	fi

	# -args hands everything after it to the test binary, which does not know
	# `-count`: appended there the flag is `flag provided but not defined`
	# and exit 2, so the one placement rule this function has is that it goes
	# before the first one.
	suite_lock_argv go test -timeout 25m ./... -args -v 2>"$argv_say"
	argv_got="${SUITE_LOCK_ARGV[*]}"
	if [ "$argv_got" = 'go test -timeout 25m ./... -count=1 -args -v' ]; then
		ok 'argv: the flag goes before the first -args, never after it'
	else
		bad 'argv: the flag goes before the first -args, never after it' "got '$argv_got'"
	fi

	# So the EXIT trap can remove them.
	chmod 644 "$cd/suite-slot.1.lock" "$cd/suite-slot.2.lock" 2>/dev/null

	wait 2>/dev/null

	if [ "$fail" = 0 ]; then
		echo 'suite-lock --self-test: all arms ok'
	else
		echo 'suite-lock --self-test: FAILED' >&2
	fi
	return "$fail"
}

# Sourced or run? Sourced is the normal case and must define functions and
# stop; run is the self-test and the operator's `--status`.
SUITE_LOCK_LIB=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)/$(basename "${BASH_SOURCE[0]}")
if [ "${BASH_SOURCE[0]}" = "$0" ]; then
	set -u
	case ${1:-} in
	--self-test) _suite_lock_selftest; exit $? ;;
	--status) suite_lock_status; exit 0 ;;
	-h | --help) sed -n '2,20p' "$SUITE_LOCK_LIB"; exit 0 ;;
	*)
		printf 'usage: source this file, or scripts/suite-lock.sh --self-test | --status\n' >&2
		exit 2
		;;
	esac
fi
