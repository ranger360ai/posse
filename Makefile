# posse — herdr-native build & test. The tmux-era implementation (bash + Go,
# with its own suite) lives on the tmux-reference branch.
#
# Three artifacts, one promotion step:
#   make build    → bin/posse-go          dev build of the working tree
#   make release  → bin/posse-release     clean build of HEAD, in a temp worktree
#   make install  → $(BINDIR)/posse       the fleet's binary (PATH + plugin)
# `install` is denied to fleet personas (.claude/settings.json); a human runs it.
# A persona that is meant to install runs `posse upgrade` instead — a verb of
# the binary already installed, under the guardrails this target has none of
# (ADR 0092: origin/main only, `make test` green at that exact commit, the
# previous binary kept, and rename(2) rather than the install(1) below). The
# deny stays, for the delegate too; config `install_delegate:` names who may.
#
# install builds `release`, never `build`: personas share this checkout, so the
# working tree usually holds somebody's unfinished edits. See scripts/clean-build.sh.

GOBIN  ?= go
BINDIR ?= $(HOME)/.local/bin

# gofmt, and the files it is asked about. One pair of definitions because
# `fmt` (which writes) and `fmt-check` (which reads) have to name the same
# files or the reader's "run `make fmt`" is advice that does not work
# (ranger-base-rulbl): before this, `fmt` named `embed.go` while
# TestTreeIsGofmtClean walked the whole repo root, so the 43 *_qa_test.go
# files beside embed.go were pinned by a test and fixed by nothing.
#
# The toolchain's gofmt, not PATH's. gofmt's output is version-specific and
# the pin runs go/format from $(GOBIN)'s own toolchain, so a PATH gofmt from
# a different Go would disagree with the test it is a door to; a gated
# session's PATH is shims before tools.
GOFMT     := $(shell $(GOBIN) env GOROOT)/bin/gofmt
FMT_ROOTS := cmd internal *.go

# Stamp the dev build so `posse version` / the cockpit say which build is live.
# The release build stamps itself — it knows its sha is clean.
#
# Shelled out to cmd/buildstamp rather than composed here: a dirty tree's
# half of the stamp is a content fingerprint (internal/posse.dirtyIdent), not a
# bare bit, so two different dirty trees at the same HEAD read as two
# different builds instead of one. A make/shell reimplementation of that
# fingerprint would be a second implementation to keep in sync by hand —
# exactly how GIT_DIRTY drifted from SourceBuildStamp in the first place
# (ranger-base-qyws). An empty BUILD_STAMP (not a git checkout) stamps
# nothing, same as before: `posse version` then falls back to go's own build
# info instead of a hardcoded "unknown" (see versionString in version.go).
BUILD_STAMP := $(shell $(GOBIN) run ./cmd/buildstamp)
LDFLAGS     := -X github.com/ranger360ai/posse/internal/posse.Build=$(BUILD_STAMP)

# WHERE this build is happening, stamped beside the sha (ranger-base-eiwhk).
# The freshness reading looks for the binary's own checkout in `beads:` and
# the cwd, and on an instance whose crew works on something other than posse
# neither of those ever names a posse checkout — so `posse gates` and `posse
# status` read "UNKNOWN whether this binary carries the wall renders … that
# landed" permanently, with the checkout the install came from sitting right
# there. The build knows that directory; now the binary does too. It is read
# as the LAST candidate and still has to pass every test FindLauncher applies
# to any other, so a stale stamp degrades to the abstention it replaced
# (internal/posse/buildsource.go).
#
# `words` is the whitespace guard, and it is why this is two lines rather than
# an interpolation. go splits the -ldflags VALUE on spaces, so a checkout path
# containing one would become a second linker flag; a path make sees as more
# than one word is not stamped at all, and the reading abstains exactly as it
# does today. 0 words is "not a git checkout", which stamps nothing for the
# same reason BUILD_STAMP does.
BUILD_SOURCE := $(shell git rev-parse --show-toplevel 2>/dev/null)
ifeq ($(words $(BUILD_SOURCE)),1)
LDFLAGS     += -X github.com/ranger360ai/posse/internal/posse.BuildSource=$(BUILD_SOURCE)
endif

.PHONY: build release install deploy test test-arm1 test-arm2 test-arm3 test-race test-reuse treepins coldexec-check tmpdir-check fmt-check crew-check seed-check history-check doc-check identity-check ops-check execwrite-check pkgcensus-check pkgcensus-arm2-check pkgcensus-arm3-check notes-check orientation-check adr-check corpus-check register-check scripts-check treepins-check pid-check land-check tree-check verify-test-times verify-suite-lock verify-pattern-kill-census verify-silent-reverts verify-shell-syntax verify-python-syntax verify-reap-test-tmp verify-wall-check verify-parallel verify-gotest test-linux vet fmt link-plugin install-detection verify-detection verify-herdr-bob install-herdr-bob verify-herdr-bob-rules install-herdr-bob-rules verify-prune-guard verify-id-recycle verify-self-close verify-govern-honesty verify-grok-pin verify-codex-pin verify-skills-drift verify-credential-paths verify-policy-pins verify-hook-freshness verify-bd-pin verify-nodb-defer verify-nodb-defer-capability verify-bd-argv-gate verify-gate-freshness verify-pid-deny-set verify-bd-dep-safety verify-bd-no-relate-pairs verify-runtime-walk verify-box verify-box-self-test prune-bd-relates-to audit-silent-reverts release-artifacts tap-formula release-notes macos-install-probe cleanroom cleanroom-verify cleanroom-verify-all cleanroom-shell cleanroom-reset cleanroom-distros cleanroom-hook-deps

build:
	$(GOBIN) build -ldflags '$(LDFLAGS)' -o bin/posse-go ./cmd/posse

# Build HEAD in a throwaway worktree, so the working tree cannot reach it.
release:
	GOBIN='$(GOBIN)' scripts/clean-build.sh bin/posse-release

# Promote the release build to the live binary. install(1) unlinks the target
# before writing, so running cockpits/dispatches keep their old inode.
#
# THE `rhq` SYMLINK IS GONE FROM THIS TARGET (ranger-base-igup, was
# rangerhq-tyay). It was transition mechanics, never a second name: on promote
# day an instance was still full of the old spelling — persona standing orders,
# permission allowlists, saved recipes — so the rename shipped a same-inode
# alias beside the binary and nothing broke at the moment of promotion. That
# job is done, MEASURED 2026-08-27: the live dispatch loop's own recipe records
# `<repo>/plugin/bin/posse dispatch --watch` (pidfile and `ps`), the plugin
# manifest runs ./bin/posse, and no herdr config, shell profile or session
# recipe on this box invokes the alias. Zero consumers, so the build stopped
# writing it. `posse` is the command. Retiring the two inodes that predate this
# change is the operator's, inside ranger-base-3rv9's window (ranger-base-6y83);
# nothing here recreates them.
# THE L3 HOOK WALL GOES STALE HERE, AND THIS TARGET USED TO SAY NOTHING ABOUT
# IT (ranger-base-rzkcp, from ranger-base-j0imz). The hook bodies are compiled
# into the binary, so every installed hook on the box is a COPY of an older
# render; promoting a wall fix is therefore the one moment every hook on the
# box goes stale at once. Nothing here noticed. The sweep that DETECTS that
# drift (SweepHookWall, internal/posse/hookfresh.go) fires at `posse promote`
# and at the `dispatch --watch` preamble, and this target ran only
# verify-gate-freshness, which measures the operator's bd argv gate copy and
# asks nothing about the hook wall. MEASURED on j0imz (mtimes, 2026-11-01): the
# install at 21:22 left four repos running the ranger-base-g55ah-era two-rune
# fold, the security lane read them stale at 21:30, and a hand-typed
# install-hooks repaired them at 21:33 — eleven minutes in which the
# exploitable bypass ranger-base-l717c describes was live in every hooked
# repo, with the fix sitting in the binary this target had just promoted.
#
# It DETECTS and repairs nothing, which is ranger-base-ixv4's stance kept
# rather than reversed: re-rendering here would rewrite the hooks of checkouts
# other sessions share, and that is a change someone should type. A finding
# prints the `posse gates install-hooks <repo>` line per stale repo.
#
# POSSE IS BOUND TO THE BINARY THIS TARGET JUST INSTALLED, never left to PATH.
# The script's reference is a fresh render from $POSSE, so a reference rendered
# by the OLD binary reads every hook it just staled as FRESH — a green at
# exactly the moment the check exists to fire. `command -v posse` is not that
# binary: MEASURED 2026-11-02 on this box, `which -a posse` answers the persona
# gate shim (~/.config/posse/state/gates/<persona>/bin/posse) first and
# $(BINDIR)/posse second, and $(BINDIR) is not guaranteed to be on PATH at all
# — scripts/path-warning.sh one line above exists for that case.
#
# `--quiet` so a clean box is one verdict line; every finding names its own
# repo and is restated with the prescription whatever the flag. `|| true`
# because a stale hook is not a reason to fail an install that already
# happened — the binary is in place and the operator needs the line, not an
# exit code. 12.5s over four hooked repos, MEASURED 2026-11-02, against a
# `release` build that costs minutes.
install: release
	install -d $(BINDIR)
	install -m 0755 bin/posse-release $(BINDIR)/posse
	@echo "installed: $(BINDIR)/posse"
	@echo "  promoted: $$(git rev-parse --short HEAD) $$(git log -1 --format=%s HEAD)"
	@echo "  version : $$($(BINDIR)/posse version)"
	@scripts/path-warning.sh '$(BINDIR)'
	@scripts/verify-gate-freshness.sh --warn || true
	@POSSE='$(BINDIR)/posse' scripts/verify-hook-freshness.sh --quiet || true

deploy: install

# ------------------------------------------------------------------ shipping
#
# `release` above builds ONE binary for THIS machine and is the promote
# rehearsal. These two build what the world downloads, and they are a
# different thing: four cross-compiled tarballs plus the Homebrew formula
# that names their sha256s (rangerhq-i0n0).
#
# Neither target tags, publishes, or talks to GitHub — they write dist/ and
# stop. The release itself is .github/workflows/release.yml, fired by the
# operator pushing a `vX.Y.Z` tag, and it drafts rather than publishes.
# docs/runbooks/release.md is the whole procedure including the two clicks
# that are the operator's.
#
#   make release-artifacts VERSION=v0.3.0   -> dist/*.tar.gz + dist/checksums.txt
#   make tap-formula       VERSION=v0.3.0   -> dist/posse.rb (needs checksums)
#
# VERSION must agree with internal/posse.Version; release-artifacts.sh refuses
# the build otherwise, because a binary whose `posse version` contradicts its
# own download URL is worse than no release.
VERSION ?= $(shell git describe --tags --exact-match 2>/dev/null)

release-artifacts:
	@[ -n "$(VERSION)" ] || { echo "make release-artifacts: VERSION=vX.Y.Z (HEAD carries no exact tag)" >&2; exit 2; }
	scripts/release-artifacts.sh --version '$(VERSION)'

tap-formula: release-artifacts
	scripts/tap-formula.sh --version '$(VERSION)' --checksums dist/checksums.txt --out dist/posse.rb
	@echo "--- dist/posse.rb (copy into ranger360ai/homebrew-tap as Formula/posse.rb) ---"
	@cat dist/posse.rb

# What the release's notes will OPEN with: the CHANGELOG section for VERSION,
# printed while the version number is still free (ranger-base-5356). `--require`
# fails when that version has no section of its own, so the outstanding rename of
# `## Unreleased` is a precondition of the tag rather than something noticed in a
# published release. The workflow's own call is deliberately LENIENT — after the
# tag is pushed a number cannot be reused, so nothing there may burn one.
release-notes:
	@[ -n "$(VERSION)" ] || { echo "make release-notes: VERSION=vX.Y.Z (HEAD carries no exact tag)" >&2; exit 2; }
	scripts/release-notes.sh --version '$(VERSION)' --require

# Unit tests are hermetic: the test binary re-execs as a fake herdr.
# The silent-revert audit runs here (0.2s) because rangerhq-8rtf is precisely
# the failure a green suite does not report: the commit that removed the fix
# also re-skipped its regression pin. A script that has to be REMEMBERED is
# the same objection rangerhq-2f5r raised about the private-index discipline,
# so it gets a trigger rather than a runbook entry.
#
# `-timeout 25m` IS LOAD-BEARING (ranger-base-2ggb, and gilfoyle's
# ranger-base-2ad3/7xla on the same invariant). go test's default is 10m PER
# PACKAGE and internal/rhq spends most of it. Darwin, three sessions, one day
# (2026-08-29): STANDALONE 484.6s / 509.6s / 510.0s / 549.3s / 623.2s; under
# `go test ./...` 491.7s and 537.1s green, then 600.8s / 601.0s / 601.1s —
# which is not an assertion, it is the ceiling arriving as a timeout panic.
# `./...` runs the three packages CONCURRENTLY and starves the long one, so
# the concurrent column is the one that decides the colour, and the worst
# standalone reading is already past the default on its own.
#
# The red it throws names NO TEST through the house filter (`go test ./... |
# grep -E '^(---|ok|FAIL)'` prints a bare `FAIL ... 601.010s`) and unfiltered
# it is a goroutine dump, which reads as a hang in product code. It has
# already cost cycles. The flag does not pretend the package got faster; it
# stops a busy machine from being reported as a broken change.
#
# 25m and not 20m because `make test-linux` runs this same target and
# `PLATFORM=linux/amd64` — emulated on an arm mac — is over 600s every time
# (native linux/arm64 is 112.3s, nowhere near). 25m clears the worst darwin
# reading by 2.4x and leaves the emulated rehearsal room. The cost is that a
# genuine deadlock takes 25m to surface; a hang needing a faster answer is one
# worth a `-timeout` on the command line.
#
# There is no long pole to cut instead — 1442 tests, none over 10.3s, the top
# ten only 14% of the run; docs/notes.d/ranger-base-2ggb.md has the
# distribution and the one structural lever (t.Parallel, blocked by t.Setenv).
#
# So `make test` is the suite command, not a convenience wrapper: a bare
# `go test ./...` still carries the 10m default and is still a coin flip on a
# loaded box. suitetimeout_qa_test.go pins the flag and the floor.
#
# THE RUN GOES THROUGH scripts/test-times.sh (ranger-base-7xla), which is the
# other half of the same bead — the half its author left as a decision rather
# than a default: "raising the timeout hides the growth. A gate that prints the
# per-package seconds and warns above a threshold keeps the signal." The pin
# above holds the FLAG, not the runtime, so internal/rhq could walk from 9
# minutes to 24 with every gate green and the only notice being the day it
# trips. The wrapper prints each package's seconds and its share of the budget,
# names any package over SLOW_PACKAGE_SECONDS (300, a separate number with a
# separate job — internal/rhq is over it today and is meant to say so), and
# when the clock DOES expire prints a block that says the clock expired, since
# a timeout panic and a deadlock in product code print the same goroutine dump.
# It owns no number: the budget it reports against is read out of THIS line, so
# `-timeout 25m` stays the single source of truth and stays where the pin reads
# it. It returns `go test`'s own exit status and never fails on a wall clock.
# `make verify-test-times` (0.4s) pins the reporting and runs first here.
#
# AND IT QUEUES (ranger-base-uvzjk). The wrapper takes one of
# POSSE_SUITE_SLOTS (2) box-wide flocks before it starts, so at most two full
# suites run on this machine at once and the rest wait with a line naming the
# worktree they are waiting on. On 2026-09-04 this box carried FIVE concurrent
# `go test ./...` runs from five crew worktrees on eight cores, at 14% free
# memory: each suite was 2-3x its solo time and the 1-minute loadavg was 899
# against the fleet load guard's ceiling of 60 — so the shop stopped hiring at
# the moment five seats were about to free. A `-run` filter or a named package
# is NOT queued — but an ARM is (see below), because an arm is a full suite.
# `make verify-suite-lock` (~17s) pins the slots.
#
# AND EVERY ARM CARRIES `-count=1`, WHICH IS A MEMORY FLAG HERE AND NOT A
# CACHE PREFERENCE (ranger-base-vqcsv). Two suites at once left this 27.2 GiB
# box under a gigabyte twice in one day and the runtime reaped background
# processes for memory pressure three times; the queue above was working
# throughout, which is what moved the bead off the slot count. The cost is not
# the tests and not parallelism — it is ONE process per suite, the `go test`
# DRIVER, holding a parse of internal/posse's testlog.
#
# A testlog is one line per file operation, written so cmd/go can decide
# whether a cached test result is still valid. internal/posse's is
# 2,949,120,006 bytes, 98.5% `stat` lines — on the order of 50 million stats
# (cmd/posse's, for scale, is 8.9 MB). cmd/go loads it to hash it and re-stats
# its entries, and a CACHED internal/posse pays that in full, which is why the
# fast path was the expensive one. MEASURED 2026-12-28/29, this box (linux
# 7.2.15, 16 cores, 27.2 GiB, go1.27.3), subtree RSS sampled every 2s and
# attributed per pid, one `scripts/test-times.sh $(GOBIN) test -timeout 25m
# ./...` against the same command with `-count=1`:
#
#                     wall    peak subtree   the driver   box MemAvailable low
#   no -count=1      1031s        8,926 MB     8,900 MB             1,601 MB
#   no -count=1       786s       11,373 MB     8,923 MB               208 MB
#   -count=1          281s        2,095 MB         58 MB            16,519 MB
#
# — 3.7x the wall and 4.3x the peak, and the 281s run tested MORE than the
# 786s one did (that run had internal/posse cached; the -count=1 run ran all
# five packages, internal/posse at 280.2s, under test-times' 300s line for the
# first time). /proc/<pid>/status on the driver at the peak: RssAnon
# 8,726,572 of VmRSS 8,742,200 kB, VmSwap 0 — anonymous heap, not page cache,
# not reclaimable, and nothing a slot count or a MemoryMax can bound without
# bounding an artifact. `go test -p` cannot reach it at all: at the peak the
# driver has no child processes, and on ci.yml's 3-4 core runners a literal
# cap would RAISE parallelism.
#
# What the flag does, MEASURED: `go test -x -run '^TestNoSuchTestZZZ$$'
# ./cmd/coldexec` passes `-test.testlogfile=$$WORK/b001/testlog.txt` to the
# binary; the same command with `-count=1` passes no testlogfile at all. So
# nothing is written, nothing is stored, and there is no cached entry to
# validate. The same testlog is the 2.6-2.8 GB /tmp holder ranger-base-jp25i
# measured in a leaked cmd/go work dir, and 317.6 GB of the 703 GB build cache
# on this box (148 entries over 1 GB, every one of them a `# test log`); both
# stop growing with this flag and go's own trim clears the rest.
#
# THE SIX LINES BELOW WERE THE ONLY SUITE-SHAPED LINES IN THIS FILE WITHOUT
# IT. `make treepins`, all five coldexec arms, all three tmpdir-check arms and
# the arm-tags door already carried `-count=1`; what this changed is that the
# house suite now agrees with them. The remaining ~50 million stats are a real
# cost of internal/posse's tests whatever cmd/go does with them — that is
# ranger-base-vqcsv's handoff and not this flag's job.
# suitecount_qa_test.go pins the flag on every queued line.
#
# AND IT IS THREE RUNS, NOT ONE (ranger-base-qp1hm). internal/posse tested as
# one binary and one clock: 640.9s on CI, 42% of the budget and 2.1x over
# test-times' own 300s line, and 1091.8s in a seat. Half of that wall is a
# stream no flag can widen — the 747 tests that cannot take t.Parallel sum to
# 537.6s, and Go runs those one at a time — so `-parallel` was measured and
# is not the lever: over the same 427-test slice, raising it from 4 to 24 cut
# 168s to 126s while the box's own load swung the identical arm from 168s to
# 296s. The only thing that divides a serial stream is more than one binary.
#
# So the package's tests carry a build tag and run as three:
#
#   arm 1   //go:build !posse_arm2 && !posse_arm3     the default build
#   arm 2   //go:build posse_arm2
#   arm 3   //go:build posse_arm3
#
# Roughly equal thirds of the package's tests, projected ~236s apiece on CI —
# the exact per-arm counts drift on every landing that adds, removes, or
# retags a test file (measured three times in one day, three different
# numbers, ranger-base-3w037), so they are not written here; run
# `go test -run TestQAEveryPosseTestFileIsSharedOrInANamedArm .` for the
# current split. The arms are packed by PREDICTED WALL, not by weight: a
# second of a test that cannot take t.Parallel costs the wall 7.3x what a
# parallel second costs, and the first
# cut — balanced on weight, and even to three figures — had quietly given arm
# 1 sixty percent of the serial stream and a modelled 302s. Arm 1 is the
# DEFAULT so a bare `go test ./internal/posse` still runs an arm rather than
# nothing, and so the `-run` doors below — which take no tag — keep finding
# their pins. Files with no tag at all are shared — compiled and run by every
# arm; the shared file and test counts drift the same way as the per-arm
# counts and the same pin logs the current shared test count. docs/notes.d/ranger-base-qp1hm.md prices the two
# splits this is NOT (sub-package: 101 of 112 product files are one SCC;
# moving the QA pins to their own package: 1% of the runtime at any export
# budget) and carries the file lists.
#
# `armtags_qa_test.go` pins the partition: every test-bearing file carries
# exactly one arm tag or none, the three spellings are these three, and each
# arm is run by a target here.
#
# `make test` is still the whole thing and still the house command — it is the
# three arms in sequence, so a seat that types it gets exactly what it got
# before. The per-arm targets exist for CI, which runs them as three JOBS and
# is where the wall clock is actually bought back. The tree's own gates and
# the silent-revert audit hang off arm 1 alone: they are the TREE's questions,
# not the arm's, and asking them three times of one commit is three answers to
# one question.
# `test` KEEPS ITS OWN RECIPE and the per-arm targets repeat a line of it,
# rather than `test` becoming an aggregate of the three. That was the first
# shape and it reds five pins, all of them right: four read this literal
# `test:` prerequisite line for the gate they cite (boxcheck_qa_test.go,
# gofmtdoor_qa_test.go, suitelock_qa_test.go, treewidedoor_qa_test.go) and two
# read this RECIPE for the wrapper and the timeout it must carry
# (suitedisk_qa_test.go, suitetimeout_qa_test.go). An aggregate `test:` has no
# recipe, so six true statements would start reading as false and the fix
# would be to teach six readers to follow a prerequisite — six chances to
# follow it wrong. The price paid instead is four duplicated lines, and
# armtags_qa_test.go pins that every `test-armN` recipe line appears verbatim
# here and that `test-arm1` carries the same gates.
# THE ARM-TAGS TYPE-CHECK DOOR, on both tagged arms and here
# (ranger-base-f8zw2). `TestQAEverySuiteArmTypeChecks` is the pin that vets
# all three arms and names the file:line when an untagged file reaches for a
# helper that lives behind one arm's tag. It is in the ROOT package, which
# only the arm-1 line below (`./...`) builds — so the two jobs that could not
# run it were arms 2 and 3, the arms such a file actually reds, and `go test
# -tags posse_arm3 ./internal/posse`, the command a seat verifying an arm
# types, ran it never. The class landed on main twice on 2026-09-06
# (ranger-base-tcns9, ranger-base-re99m).
#
# A `-run` DOOR rather than widening arm 2/3 to `./...`: the root package's
# test binary has no config-dir fence (ranger-base-773pj), so building the
# whole of it in two more jobs would carry hookfreshness_qa_test.go:130 —
# the one child launch that inherits CLAUDE_CONFIG_DIR and resolves the
# operator's live ~/.claude — along with it. The filter selects one test, and
# that test shells out to `go vet` and reads no config dir. `-count=1`
# because the pin's subject is a SUBPROCESS's view of internal/posse, which
# go's test cache does not key on: it would replay `ok` over a tree that
# stopped type-checking.
#
# `test`'s copy is redundant with `./...` above and kept anyway — every
# per-arm recipe line has to appear in `test`'s recipe or CI and a seat run
# different commands under one name (TestQAMakefileRunsEverySuiteArm), and
# a cached-vet second is cheaper than an exception to that rule.
#
# The door runs FIRST here too (ranger-base-sp5z2, same shape as
# ranger-base-p1r17 below): make aborts a recipe on its first non-zero exit,
# and the arm2/arm3 tagged lines are exactly the ones an untagged arm-tags
# mistake can fail to *compile*, which would abort the recipe before the
# door ever ran.
test: fmt-check verify-test-times verify-parallel verify-suite-lock verify-pattern-kill-census verify-silent-reverts verify-shell-syntax verify-python-syntax verify-reap-test-tmp verify-wall-check tree-check
	scripts/test-times.sh $(GOBIN) test ./internal/treepins -timeout 15m -count=1 -run '^TestQAEverySuiteArmTypeChecks$$'
	scripts/test-times.sh $(GOBIN) test -timeout 25m -count=1 ./...
	scripts/test-times.sh $(GOBIN) test -timeout 25m -count=1 -tags posse_arm2 ./internal/posse
	scripts/test-times.sh $(GOBIN) test -timeout 25m -count=1 -tags posse_arm3 ./internal/posse
	@scripts/audit-silent-reverts.sh --quiet

# One arm each, for CI, which runs them as three jobs. A seat wanting the
# whole thing types `make test`.
test-arm1: fmt-check verify-test-times verify-parallel verify-suite-lock verify-pattern-kill-census verify-silent-reverts verify-shell-syntax verify-python-syntax verify-reap-test-tmp verify-wall-check tree-check
	scripts/test-times.sh $(GOBIN) test -timeout 25m -count=1 ./...
	@scripts/audit-silent-reverts.sh --quiet

# The door runs FIRST in both recipes below (ranger-base-p1r17): make aborts
# a recipe on its first non-zero exit, and the tagged line is exactly the one
# an untagged arm-tags mistake can fail to *compile*, which would abort the
# recipe before the door ever ran — leaving the door's own reason for
# existing unreachable for the bug shape it exists to catch.
test-arm2:
	scripts/test-times.sh $(GOBIN) test ./internal/treepins -timeout 15m -count=1 -run '^TestQAEverySuiteArmTypeChecks$$'
	scripts/test-times.sh $(GOBIN) test -timeout 25m -count=1 -tags posse_arm2 ./internal/posse

test-arm3:
	scripts/test-times.sh $(GOBIN) test ./internal/treepins -timeout 15m -count=1 -run '^TestQAEverySuiteArmTypeChecks$$'
	scripts/test-times.sh $(GOBIN) test -timeout 25m -count=1 -tags posse_arm3 ./internal/posse

# THE `-race` ARM, and it is THREE COMMANDS (ranger-base-nhc23). On demand
# only: type it when a change touches dispatch/passcarry/watch or a race is
# suspected. ~18 minutes over 226 tests in 23 files (MEASURED 2026-11-15,
# 1106s on this box, green; 1011s on 2026-11-14 while it was red, because a
# budget that fires ends its test early — ranger-base-1hnqc; it was ~11.4 min
# over 108 tests in 8 until ranger-base-87p6i put the other fifteen launcher
# files in), and the cost is
# WAIT, not CPU — 13-14% of one box over the three binaries, because what
# `-race` stretches in these tests is fixed intervals, backstops and barrier
# timeouts, not per-access instrumentation
# (docs/notes.d/ranger-base-d0xvw.md, docs/notes.d/ranger-base-87p6i.md).
#
# It is a target rather than a recipe in a notes file because the arm straddles
# all three build-tag partitions, and the version that lived in prose ran 19%
# of what it named and exited 0 — a `go test -run` that matches no test is
# green. The script derives its names from the candidate FILES every run and
# censuses all three arms before it spends a minute, so a retagged, renamed or
# deleted file reds in seconds instead of going quiet.
#
# Not a prerequisite of anything, and not in CI — but no longer because it is
# red: the arm is gate-clean in all three arms as of 2026-11-15
# (ranger-base-1hnqc struck the last four wall-second budgets, after
# ranger-base-0dt50's three). It stays on demand because a detector that costs
# eighteen minutes of wall belongs where a person is waiting for its answer.
# `scripts/test-race.sh`'s header says what to do if it reds again, and the
# answer is never a bigger constant.
test-race:
	GOBIN='$(GOBIN)' scripts/test-race.sh

# The other half of the ceiling story, and the half ranger-base-pj87l asked
# for: the wall grew 2.4x in four days with test-times.sh warning correctly on
# every run and nothing acting on the warning. The answer is NOT to make that
# warning fatal — an elapsed-seconds red belongs to the box, which is the
# charter test-times.sh argues for itself and this does not overturn. It is to
# fail on the DETERMINISTIC half: a test that lands in one of the two big test
# binaries, could take t.Parallel, and does not. That is the decay that made
# internal/posse one 1483-second binary; it reads the same files every time and
# never depends on the machine's mood. ~2s, no suite, no go test. The tool
# prints the tests and the two ways to satisfy it.
#
# BOTH packages, since ranger-base-a3ntx. For four months this named
# internal/posse alone, so the gate built for this decay had never read the
# package that was repeating it: 396 of internal/treepins' 524 eligible tests
# carried no t.Parallel when ranger-base-ir5rx measured it, and nothing had
# said so. internal/treepins is the one other package in this tree that is a
# single long test binary (~300s before that sweep, against the 25m per-package
# timeout), which is the whole of what qualifies a package for a line here —
# this is a two-line list and not a `./...`, because the tool's third filter
# (the shared filesystem) has its roots in internal/posse's helpers and a
# package it has not been read against gets a verdict from filters 1 and 2
# alone.
verify-parallel:
	@$(GOBIN) run ./cmd/testparallel ./internal/posse check
	@$(GOBIN) run ./cmd/testparallel ./internal/treepins check

# Prove the reporter still reports: that the budget column is read from the
# command rather than kept here, that a timeout panic is called a timeout and
# names its package, that a clean run says nothing (with a witness that it
# parsed anything at all), and that `go test`'s exit status is the one you get
# back. 0.4s, no go build, no suite.
verify-test-times:
	@scripts/test-times.sh --self-test

# Prove the box-wide suite queue still queues (ranger-base-uvzjk). Seventeen
# arms, each driving REAL concurrent processes against a scratch lock dir,
# because the only thing worth knowing about a lock is what a SECOND process
# sees: two full suites run at once and a third waits; the waiting line names
# the worktree it is waiting on; a `-run` filter and a single package are not
# queued at all, but a TAGGED SUITE ARM of that same single package is
# (ranger-base-qp1hm — internal/posse's suite is three tagged binaries now,
# two of which name one package, and without that arm a `make test` took one
# slot and ran the other two behind the guard's back); a freed slot is taken
# by the waiter; the slot of a `kill -9`
# run is reclaimed with no reaper (which is why it is an flock and not a
# pidfile); an explicit release frees a slot before its process exits; a
# wrapper under `set -e` survives being queued; a bad POSSE_SUITE_SLOTS runs
# on the default without widening the queue; and a wrapper that dies leaving a
# CHILD behind keeps the slot — held on the inherited fd, by design — while
# `--status` says the acquiring pid is gone and names the survivor
# (ranger-base-2fgu4); a slot dir this seat cannot open at all runs
# unserialized instead of queueing against a box it cannot see
# (ranger-base-r3czg); and on a MIXED dir — one held slot beside one it may
# not open — the queued line counts the holders it actually read rather than
# the queue's width, and names no phantom for the slot it cannot judge
# (ranger-base-3poyb). ~11s MEASURED 2026-09-11 on an idle box, no go build,
# no suite.
verify-suite-lock:
	@scripts/suite-lock.sh --self-test

# The pattern-kill census proving its matcher still tells a typed kill from
# text about one. It is the instrument the pkill/killall deny's verifies read
# their verdict off (AGENTS.md "Ending anything"), and for a week it counted
# quoted arguments, heredoc bodies and python patch bodies as kills that ran —
# worst, 14 of 16, exactly when the crew was working ON that deny, i.e.
# whenever the verify ran (ranger-base-151nr, fixed under ranger-base-zbg8o).
# Nothing invoked `--self-test`, so the arms were comments. 34 arms on planted
# fixtures in a mktemp root; ~0.05s, no go build, no suite, no transcripts read.
verify-pattern-kill-census:
	@python3 scripts/pattern-kill-census.py --self-test

# The silent-revert detector proving it can still fire, BEFORE the run that
# ends in `--quiet` trusts its silence over every commit on the branch (1392
# on 2026-09-05). 17 arms, ~9s, no go build, no suite — throwaway mktemp repos.
#
# WHY IT IS HERE AND NOT ONLY IN THE SUITE (ranger-base-lbftm). The arms were
# already run once per `go test ./...`, by
# internal/posse.TestSilentRevertSelfTestStillFires — but only because that
# package's TestMain sets `PATH=PathOutsideGates("")` (herdr_test.go), for an
# unrelated reason: rangerhq-8sd, a persona's git shim answering the pre-push
# hook. So the one execution these arms got depended on a PATH scrub made for
# another purpose, and by hand — `make audit-silent-reverts`, or the script
# from any persona seat — the self-test exited 2 at the first plant, because
# its fixtures committed with a bare `git commit` and every crew PID carries
# `deny: Bash(git commit unless --)`. Nobody could run the detector's proof in
# the environment they were debugging it in.
#
# Both halves are fixed now: the fixtures are path-limited, so this target runs
# them WITH the seat's gate on PATH, and the suite keeps running them without
# it. Two environments, same 17 arms, and neither is load-bearing alone.
#
# A prerequisite rather than a recipe line, for tree-check's reason: a full
# run fails on it in seconds instead of at ~950, and CI inherits it from
# `make test` on both runners without a workflow edit — which is where the
# platform splits this file already documents (ubuntu's strnum-coercing awk,
# the runners' git 2.55.0 against the 2.50.1 the rename-similarity arms were
# calibrated on) meet these arms under a make gate rather than a Go test.
verify-silent-reverts:
	@scripts/audit-silent-reverts.sh --self-test

# Every tracked shell script still PARSES, under the shell its own shebang
# names (ranger-base-g4z8m). The self-test runs FIRST, for the reason the
# tagged arms below run their door first: an instrument that cannot say no is
# worth nothing on the sweep that follows it. ~1.8s for both halves on darwin
# (39 scripts, MEASURED 2026-09-11), no go build, no suite.
#
# THE DEFECT. scripts/verify-box.sh USED TO KEEP its ROSTER, EXCLUDED and
# UNTARGETED tables as quoted heredocs inside a command substitution, and bash
# 3.2 tracks quote state while scanning for that closing paren — so one
# apostrophe in a reason field swallows the rest of the file and reports a
# syntax error hundreds of lines away, in a case statement nobody touched.
# Those tables are prose, boxcheck_qa_test.go fails until a new verify-* target
# is written into one of them, and the natural English for a reason is
# possessive. Nothing warned: the file parsed or it did not, and nothing in
# this tree had ever run a parser over a shell script.
#
# IT HAPPENED AGAIN AND THIS SWEEP CAUGHT IT, which is both halves of the
# lesson (ranger-base-zcj0z). ranger-base-lydqn put a third apostrophe in one
# exclusion row on 2026-11-12, every macos arm-1 CI job has died here since,
# and nobody read the leg that said so for nine days because arm 1 was already
# red for other reasons. The three tables are `read -r -d ''` now, so the
# hazard has no `$( )` left to live in — see the comment above ROSTER in that
# file. THE LAST TWO SITES WENT THE SAME WAY (ranger-base-fol4d):
# scripts/reap-timer-unit.sh's two unit bodies and
# docs/adr/0096-proc-spellings.probe.sh's `$inner` were the shape with an even
# apostrophe count, which is to say they parsed by arithmetic rather than by
# construction, and they are `read -r -d ''` now too — the renders proved
# byte-identical, the probe body identical but for one trailing newline that
# `sh -c` cannot see. No tracked file carries the shape as of 2026-11-21. What
# this target still owns is the CLASS: nothing stops the next one being
# written, and only a parser knows.
verify-shell-syntax:
	@scripts/shell-syntax.sh --self-test
	@scripts/shell-syntax.sh

# The python half of the same question, and it asks a different one of the
# language (ranger-base-66xfe). A shell script either parses or it does not;
# a python file with an invalid escape sequence COMPILES, prints a
# SyntaxWarning on stderr and keeps exit 0 -- so the gate that runs it stays
# green and the only reader is whoever happens to be watching stderr. The
# self-test runs first here too. ~1.3s for both halves on darwin (13 files,
# MEASURED 2026-10-22), no go build, no suite.
#
# THE DEFECT. scripts/pattern-kill-census.py carried two "\;" literals from
# the day those arms were written, invisible until homebrew python3 went to
# 3.15 on 2026-10-22 (ranger-base-sigtb) and started printing them on every
# run of make test. The warning text is the reason this target reds rather
# than notes: such sequences "will not work in the future", and the future is
# a version bump that turns a green verify-* into a hard red for every seat on
# the box, arriving with nothing to connect it to.
verify-python-syntax:
	@scripts/python-syntax.py --self-test
	@scripts/python-syntax.py

# The claude-scratch class's gating -- pid liveness, procStart, transcript
# freshness -- had no pin anywhere in the tree (ranger-base-2smyx finding 2):
# the eleven-row table that licensed it at ranger-base-4arlo lived only in a
# close comment, so an edit to the gating could red nothing. The self-test is
# that table, committed, run against a fresh `mktemp -d` root every time,
# never against the real /tmp, plus a second rig for finding 4's fix -- a
# `claude -p` run must not inflate the blindness control's process count,
# since it never writes a registry file and this repo's own suite runs live
# `claude -p` pins: three short-lived `sleep` holders for the table, and two
# cold execs of a copied tee(1) under a name ending in "claude" for finding 4
# -- tee and not sleep because `sleep -p` is an invalid option and the arm was
# reading an exclusion over a process that had already exited
# (ranger-base-bttuj).
#
# 7.3-7.5s over three warm runs on linux at a one-minute load average of 4.7
# (MEASURED 2026-11-13, ranger-base-hxenz). Before that bead it was 23-35s
# over 16 runs (MEASURED 2026-11-13, ranger-base-0whbv) and 23.8-43.9s over
# the 4 interleaved before/after pairs that priced the cut -- the costliest
# `make test` prerequisite either way; `make register-check` is the biggest
# door now and nothing here is narrower than it was. WHERE THE TIME WENT:
# the rig runs scripts/reap-test-tmp.sh seven more times -- four sweeps and
# three censuses -- and each of those paid three box-wide per-pid fork loops
# (a `readlink` per cwd, exe and open fd; two `tr`s per pid; a `stat` and a
# subshell per pid for the blindness control). ~2,300 forks over this box's
# 384 processes, 2.6-3.9s per invocation, against 0.21-0.27s for the same
# three loops spelled with one `find -printf '%l'`, one `stat` and bash's own
# `read -d ''` (MEASURED over 5 interleaved pairs; set-equality and the
# fail-safe direction are argued at each of the three sites in that script).
# WHAT IS LEFT is six `sleep 1` settles in the rig itself -- about 6s of the
# 7.3 -- each one a fixture becoming visible in /proc before the arm that
# reads it runs. Those are deliberate and their fail-safe direction is
# defended in the script; a bounded poll on each arm's own precondition would
# cut them, and that is the next thing to do here if this door ever matters
# again.
#
# FINDING 4'S TWO ARMS GRADE MEMBERSHIP, NOT A COUNT (ranger-base-0wvu6): is
# the pid this rig planted in the pid list the counter reports from the same
# loop as its count. They used to difference two BOX-WIDE censuses a second
# apart, which on this box is a subtraction any sibling seat's launch moves --
# 3 of 8 back-to-back runs red on 2026-11-12 over a comment-only edit, this
# target being a prerequisite of `make test` (ranger-base-0whbv). If you edit
# that rig, `scripts/reap-selftest-ambient.sh` re-asks the question under
# ambient arrivals: it reds the old spelling 5 of 5 runs and this one 0 of 8,
# where a clean rerun of this target passes the old spelling 8 times out of 8.
# THE EDIT is held in the suite now (ranger-base-tq5tj,
# internal/treepins/ambientcensus_qa_test.go): no verdict in that region may
# read a census value across a later census, each fixture arm must grade
# membership of the pid the rig planted, and the rule's positive control is
# the 7725ba75^ delta spelling itself, embedded in the pin. It reads one file
# in milliseconds, which is why the harness is still nobody's prerequisite.
#
# IT IS LINUX-ONLY AND THIS LINE IS WHERE THAT IS SAID (ranger-base-fol4d).
# scripts/reap-test-tmp.sh reads /proc and needs flock(1), and it REFUSES
# rather than guessing when either is missing -- `no /proc -- this reads
# process state and will not guess without it`, exit 2, which is the right
# answer for the script and the wrong one for a prerequisite of `make test`
# on a platform that has no /proc at all. MEASURED 2026-11-21 on run
# 44901378525 job 136837807737: every macos-latest arm-1 job died HERE, at
# this ninth prerequisite, before a single Go test compiled -- the same bead's
# ubuntu half was the fixture defect inside the script, and this is the darwin
# half, which had been masked until ranger-base-zcj0z fixed the apostrophe in
# verify-shell-syntax two prerequisites earlier. So the SKIP is on the
# platform and not on the script's own precondition: a linux box whose cage
# hides /proc, or whose PATH has no flock, still gets exit 2 and still reds,
# because there the refusal is news. A loud line, never silence -- the
# herdr-bob targets skip the same way and scripts/verify-box.sh's row for this
# target says so.
verify-reap-test-tmp:
	@if [ "$$(uname -s)" = Linux ]; then scripts/reap-test-tmp.sh --self-test; \
	else echo "verify-reap-test-tmp: SKIPPED on $$(uname -s) -- scripts/reap-test-tmp.sh reads /proc and needs flock(1), so its subject does not exist here (ranger-base-fol4d)"; fi

# ADR 0097 D3's three exits, read by something at last (ranger-base-zpx1k).
# 0.23s over three runs, ten arms, no go test and no bwrap.
#
# THE DEFECT. scripts/posse-wall-check maps a venue run to the three exits ADR
# 0097 D3 defines -- 0 green, 1 a member FAILed or the tree did not build, 3
# nobody answered -- and that mapping is the whole of its value over
# `go test; echo $$?`. Nothing in the suite read it. verify-python-syntax
# censuses `.py` FILES, so a parser reached through `python3 -I -c` inside a
# shell script is outside its corpus (as it is for queue-scrub.sh,
# suite-lock.sh and ceiling-fill.sh), and
# a syntax check would not have caught what went wrong anyway: the first draft
# of the ABSTENTION arm -- the one arm D5's "an abstention is never a pass"
# exists for -- carried a format string with three conversions and two
# arguments, raised TypeError, and exited 1 where the contract says 3. D5's
# ratchet would have filed `wall pins red at <tree>` against whoever landed
# last, over a tree whose pins had merely gone dark. Found by running it, not
# by reading it; the same class as ranger-base-ietka.
#
# WHY A --self-test AND NOT scripts/wall-check-parse.py. A sibling file could
# only be found through a relative path, and ADR 0088 D1 makes a relative path
# name the tree being JUDGED -- so the parser would come from the landing and
# the shell from the last green tree, which is the one thing that contract
# forbids. docs/notes.d/ranger-base-zpx1k.md has the argument in full.
#
# The LIVE half of the script is deliberately not here: it needs a nesting
# venue and ~95s, it is ranger-base-wplhv's runner that schedules it, and
# `bash docs/adr/0097-wall-venue.probe.sh venue+check` is how a person runs it
# in the wall the ADR measured.
verify-wall-check:
	@scripts/posse-wall-check --self-test

# The suite through the reusing wrapper (ranger-base-nw9zg). NOT a faster
# `make test` and not a replacement for it: measured on 40 invocations against
# 40, it removes one Gatekeeper assessment per `go test` invocation and moves
# the wall clock by nothing (1.10s/invocation before, 1.15s after; 0.912s vs
# 0.907s over six interleaved pairs). It also does not route through
# scripts/test-times.sh, so it reports no per-package seconds and no disk
# preflight — `make test` remains the gate. Use this when a package is being
# run over and over from a tight loop and the box is already assessment-bound.
# docs/notes.d/ranger-base-nw9zg.md §5-6 has what it does and does not buy.
#
# THE `-count=1` THE SIX LINES ABOVE SPELL IS NOT TYPED HERE, and it is not
# missing either: `./...` is a full suite by the queue's reading, so
# suite_lock_argv supplies it and the wrapper says on one line that it did
# (ranger-base-y587i). It is also the one entry point where the flag was never
# load-bearing — this wrapper builds with `go test -c`, which passes no
# -test.testlogfile at all, and execs the binary itself, where -test.count
# defaults to 1 (MEASURED 2026-12-28, go1.27.3, fresh GOCACHE). Spelling it on
# the recipe line would read as the memory fix it is not; arm 1 of
# suitecount_qa_test.go reads `go test` lines and does not ask for it here.
test-reuse:
	scripts/gotest.sh ./...

# Prove scripts/gotest.sh still reuses the binary it says it reuses
# (ranger-base-nw9zg). `go test <pkg>` copies the linked test binary into a
# fresh work dir every invocation — two cached runs of the same command gave
# inodes 243177760 and 243178437 — and macOS assesses the first exec of each
# new FILE: 0.806s/1.066s/1.059s against 0.030s/0.035s/0.039s for the second
# exec of the same one. The path is not what is keyed: 200 execs of 200 hard
# links to one inode cost 1 assessment, 200 execs of 200 byte-identical copies
# cost 217. Eight arms, each with a control that must come out the other way.
# ~4s, one throwaway module, no suite.
verify-gotest:
	@scripts/gotest.sh --self-test

# Once per arm, not once (ranger-base-qp1hm). `go vet ./...` builds the
# DEFAULT build of every package, so with the suite split by build tag it sees
# arm 1 and nothing else — the day this landed that would have been two thirds
# of internal/posse's test tree silently unvetted. The tagged runs name the
# one package that has arms; every other package is covered by the first line.
vet:
	$(GOBIN) vet ./...
	$(GOBIN) vet -tags posse_arm2 ./internal/posse
	$(GOBIN) vet -tags posse_arm3 ./internal/posse

# The same gate, on Linux, from a mac (ranger-base-dbe). The suite had only
# ever been run on darwin, and two defects lived in that gap — ranger-base-fjj
# (ServerGen fences herdr generations on an inode number, which ext4 recycles
# and APFS does not: a runtime bug in the linux tarballs, 9 tests red) and
# ranger-base-gaf (a test hardcoding /bin/zsh). Both were found on a release
# rehearsal, because .github/workflows/release.yml was the first thing that had
# ever run the suite on Linux — on a tag, which is the worst place to learn it.
#
# `go vet ./... && make test` in a throwaway golang container, repo mounted
# READ-ONLY and running as you, so it cannot leave anything in the tree.
# ~35s cold, ~2s warm. IMAGE= / PLATFORM= overrides and a --shell in the
# script; docker required.
test-linux:
	scripts/test-linux.sh

fmt:
	$(GOFMT) -w $(FMT_ROOTS)

# The read-only half, and the whole of ranger-base-rulbl: ~1.5s (0.8s of it
# this Makefile's own parse), no go test, no suite. `TestTreeIsGofmtClean`
# (internal/posse/gofmtclean_qa_test.go) is the pin and stays the pin; this is
# a door to it that opens in under two seconds instead of ~950.
#
# WHY A DOOR WAS NEEDED. That pin lives inside internal/posse, a ~950s
# package, so the standing advice to every seat is a focused `-run` filter
# instead. `-run` selects by test NAME, and no seat's filter has ever named
# `TreeIsGofmtClean`, because gofmt is nobody's subject. Four commits reached
# main not gofmt-clean that way (ranger-base-ig1o, -d4ya, -edg8, -4v4r6); the
# last drew three concurrent P1 beads, three worktrees and three suite runs
# for one whitespace character, because a red internal/posse fails the whole
# package and `make test` then exits 2 for every seat on the box.
#
# Run it by hand before you commit whenever your run was a `-run` filter.
fmt-check:
	@out=$$($(GOFMT) -l $(FMT_ROOTS)); \
	if [ -n "$$out" ]; then \
		echo "not gofmt-clean — run \`make fmt\`:"; \
		echo "$$out" | sed 's|^|  |'; \
		exit 1; \
	fi

# The other twelve doors in the same class (ranger-base-ik44f, discovered
# from rulbl above; the last eight added under ranger-base-sx2dq, which found
# that ik44f's census keyed on ONE repo-root helper while the tree carried a
# byte-identical twin of it — see treewidedoor_qa_test.go's arm 2). The class is "a QA test whose subject is the TREE, living
# inside a package nobody runs whole": internal/posse is ~950s, so every seat
# runs a focused `-run` filter, `-run` selects by test NAME, and a tree-wide
# pin is nobody's subject — so no filter ever names it and the pin is
# unreachable at exactly the moment it would have mattered. gofmt got the
# first door; these are the rest.
#
# WHY A `-run` FILTER AND NOT A SECOND IMPLEMENTATION. fmt-check re-runs the
# TOOL (`gofmt -l`) because gofmt is a tool. These pins are Go: their reading
# is an ast parse, an unquote and a case-boundary scan, and a shell rewrite of
# that would be a second implementation to keep in sync by hand — a door that
# drifts NARROWER than the pin while both look green, which is worse than no
# door. So the door runs the pin itself. MEASURED 2026-09-04: the package's
# test binary compiles in ~11s cold, the thirteen tests run in ~4s, and
# `make tree-check` was 13-16s warm (it was 5.1s at four pins; the eight
# ranger-base-sx2dq added cost ~9s, nearly all of it `go test` starting five
# times rather than two). RE-MEASURED 2026-09-04 at eighteen pins and seven
# doors (ranger-base-xndgk): 21-41s warm over four runs, of which the five new
# pins are ~4s
# of tests and the two new `go test` starts most of the rest — against the
# ~950s of running internal/posse whole.
#
# `-count=1` because a door that can answer from cache is a door that can lie:
# the drift these pins are about arrives as a new file in a walked directory,
# and nothing promises `go test`'s cache key notices one.
#
# `-timeout 15m` is the house floor (ranger-base-2ggb, pinned by
# TestQANoEntryPointRunsGoTestOnTheDefaultTimeout): every entry point that
# runs `go test` makes the timeout decision rather than inheriting the 10m
# default. These two run ~7s of tests, so the number is a formality here —
# but a door exempted from the rule is the next entry point nobody notices.
#
# One variable per door. Four of them name pins the union check cannot verify
# by wiring, and all four are pinned by name in treewidedoor_qa_test.go's arm
# 2 so they cannot become a parking spot: QA_TOOL_PINS is the pin whose door
# is a TOOL rather than a filter, and QA_HISTORY_PINS, QA_IDENTITY_PINS and
# QA_OPS_PINS read THIS repo with git — its history, its tracked paths, its
# tracked content — which a copied tree does not have, so the drift arm runs
# them clean here instead of planting drift in a scratch copy.
#
# The rest is mechanical: treewidedoor_qa_test.go derives the class from a
# walk of internal/posse — the tests that read the repo root, and the tests
# that reach a helper which WALKS from it — and checks the union both ways. A
# new tree-wide pin fails that check until it is given a door here.
QA_CREW_PINS      := TestShippedTreeNamesRolesNotThisCrew|TestShippedStringsNameRolesNotThisCrew|TestTestCorpusHidesNoCrewNameBehindAnEscape
QA_TOOL_PINS      := TestTreeIsGofmtClean
QA_SEED_PINS      := TestShelfPIDsLintCleanAsASet|TestExampleAgentsArePIDs|TestExampleAgentsHandoffsAreShapes|TestShelfPIDsGuardFailsRatherThanSkipsWhenShort|TestShippedPIDsDenyPromote|TestShippedPIDsDenyRefresh|TestEmbeddedSeedMatchesExamplesDir|TestQAThePolicyDropInsDoNotSetTheSameKeyTwice|TestQAKnownScreenReaderNamesEveryFixtureExactly|TestSeedSurfaceNameCountIsZero|TestSeedConfigLiveKeysAreRead|TestQAExampleConfigConstitutionBlockNamesTheWholePromotedSet|TestSeedConfigDocumentedDurationDefaultsAreTheConstants|TestSeedConfigDocumentedDefaultRegisterIsNotStale|TestSeedConfigDocumentedNumberDefaultsAreTheConstants|TestSeedConfigDocumentedNumberRegisterIsNotStale|TestEveryConfigKeyTheHarnessReadsIsDocumentedOrRegistered|TestEveryDynamicConfigKeySiteIsAccountedFor|TestConfigKeyUndocumentedRegisterIsNotStale|TestQABobFixturesAreStillUnknownToHerdr|TestQAVerifyDetectionFailsACommittedRuleDeletion|TestQAVerifyDetectionCheckInstallFailsAStaleInstall|TestQAVerifyDetectionReplaysEveryFixtureItShips|TestQAVerifyDetectionFailsAnOverrideDeletion|TestQAVerifyDetectionNamesTheManifestThatAnswered|TestQAVerifyDetectionReplaysADeclaredNoOverrideAgent
QA_HISTORY_PINS   := TestPublicationRootCommitOmitsExcludedPaths|TestPublicationRootCommitADRsCarryProvenance|TestPublicationHistoryNeverCarriesTheSeedScript|TestShippedExampleTableCoversEveryVersionInGitHistory
QA_DOC_PINS       := TestQANoCodeStringCallsTheDarwinCredentialsFileAStaleLeftover|TestQANoCodeCommentCallsPosseStateDirSessionWritable|TestQACageCredDocDoesNotCallTheOnDiskCredentialStale|TestQAADR0035PaneModeSurfaceClaimIsBuilt|TestQAShippedLaunchLinesParseAsThePersonaLaunch|TestQADetectionDoorCitesAFilingThatExists|TestQAEveryNotesFragmentCitationResolves|TestQAPublicDocBaseIsTheSpellingTheSiteShips|TestQAClaudeAutoModeCarveOutIsADR0070D2Verbatim|TestQAPrescribedGitDiffChecksStateTheirFormat|TestQAPrescribedGitDiffChecksRunUnderADiffDriver|TestQAWallVenueContractLiteralsAreADR0097s|TestQANoRetiredWallVenueMemberNameDanglesInTheTree
QA_IDENTITY_PINS  := TestQAIdentityLiteralsNeverAppearInATrackedPath|TestIdentityLiteralsNeverAppearInTheHarnessRepoUndispositioned
QA_OPS_PINS       := TestQAEveryOpsHitInTrackedMarkdownIsRuled|TestQAOpsShapeTableCanStillSayNo|TestInstancePathFormNeverAppearsInTrackedContentUndispositioned|TestQAInstancePathCensusCanStillSayNo
QA_EXECWRITE_PINS := TestQATreeGoFilesWriteExecutablesUnderTheForkLock

# THE ONE-PACKAGE CENSUSES (ranger-base-m94g2 decided, ranger-base-na4rm
# doored). A pin in internal/posse that ENUMERATES its own package directory
# — `os.ReadDir(".")`, `filepath.Glob("*.go")` — reads a file set it does not
# spell, so a bead that adds a file to that package reds it without ever
# having read it, and the ~950s arm run is its only route. That is the class
# in all three parts, and the name ("a pin whose subject is the TREE") is not
# its operative key: whether the reading enumerates is, which is the same key
# the internal/treepins half has been derived on since ranger-base-g6sb1.
# The decision, both sides of it: docs/notes.d/ranger-base-m94g2.md.
#
# THREE DOORS FOR ONE SUBJECT, split by BUILD TAG and by nothing else. Seven
# of the fifteen live in posse_arm2 or posse_arm3, and a `go test -run` over a
# name that is not in the build exits 0 — so one untagged door would stand
# green in front of seven pins it cannot select (armtags_qa_test.go arm 4,
# which now checks each door pin against the arm ITS door names). The tagged
# doors are the first in the register to pass `-tags`; the precedent for the
# line is test-arm2/test-arm3, which carry a `-run` door before their tagged
# internal/posse line (ranger-base-p1r17).
#
# COST, MEASURED 2026-10-31 (ranger-base-na4rm, `make` itself included):
# 14.6s/11.0s/13.4s cold and 2.9s/3.3s/2.8s warm — 39.1s and 9.1s over the
# three — at a one-minute load average of 35.5 to 43.0. Almost all of it is
# linking each arm's test binary: the fifteen pins report 2.7s between them.
# ranger-base-m94g2 read ~40s and ~5.7s over fourteen of them without `make`,
# which is the same answer. A seat that ran only arm 1 pays about 26s more on
# a `make tree-check` because the two tagged binaries are cold; a seat that
# ran `make test` pays the linking once either way.
# AND THREE WHOSE RADIUS IS WIDER THAN THE NAME (ranger-base-g31e0). The
# variable is called PKGCENSUS because the class was one package when it was
# written; the SUBJECT is a never-question asked of this repo's own Go
# sources, and three pins ask it past internal/posse's own directory — the
# keychain pin over `.` and cmd/, the exact-model pin over `.` and cmd/posse,
# the visibility-override pin over internal/ and cmd/ from the root. Each
# reads a file set it does not spell, so a bead that adds a .go file anywhere
# in that radius reds it; that is the same key as the fifteen above and the
# same door is theirs. All three were spelled as a range over a list of
# relative literals mixing the package directory with a climb out of it, a
# shape NEITHER half of the derivation could read, so none of them had a door
# — the fence bound at an assignment and never saw the range variable, and
# the enumeration seed discarded the readable element because the list also
# held a climb (ranger-base-tw3t7's two findings; the rules read both now,
# and the visibility pin takes its root from qibRepoRoot because every
# element of ITS list climbs).
# And two more (ranger-base-pruuq) whose radius is the widest in this
# variable: every shipped .go under cmd/ and internal/, and every non-test .go
# in the MODULE. Same never-question and the same discovered file set, so the
# same door — but the advice above widens with them, because a .go file added
# ANYWHERE in this module is now in one of their censuses.
# Type the untagged one when you add or edit a .go file anywhere in this
# module; type the tagged one for the arm your file carries.
# And ONE more into pkgcensus-check's door (ranger-base-h3n11), same class and
# same sentence as the fifteen: the cache-root read census ReadDirs
# internal/posse from qibRepoRoot, so a .go file added to that package reds it
# without anybody having read it. It is the second end of the cache fence —
# cachefence.go asks a LIST of stores, and this is what keeps a read of
# $XDG_CACHE_HOME or $POSSE_SUITE_LOCK_DIR from landing outside that list.
# And ONE more (ranger-base-trkog), the narrowest radius in this variable: the
# landing-surface census globs internal/posse's OWN non-test sources with no
# climb, so a .go file added elsewhere cannot red it. Its door is this one for
# the house reason and not the derivation's — a landing surface is where the
# two warnings a landing can owe get said out loud, and the four of them had
# no pin of any kind between them (ranger-base-vxe2t finding 2). Type it when
# you add or edit a printer of a MergeOutcome.
QA_PKGCENSUS_PINS      := TestExactModelHasNoDeclarationSurface|TestNoSecondReadOfARuntimeHomeVariable|TestNoUndeclaredReadOfACacheRootVariable|TestQACageRealizeEntryRowsAreReadOnlyWhereTheKeyLives|TestQAEveryBwrapMountVerbThisPackageTypesIsRead|TestQAEveryCageMapDoorReachesTheOneResolver|TestQAEveryCageRenderCarriesTheSecretMasks|TestQAEveryLandingSurfaceReadsBothOfALandingsWarnings|TestQAEveryLaunchPathThatRendersASeatbeltRefusesACredentialDirEnvSet|TestQAEverySandboxProbeFileIsGated|TestQAEveryStatusConditionCodeHasAnUpgradeClass|TestQAEveryWallMemberSeatRunRoutesTheAbstention|TestQAEveryWallWatchKillHeadIsReadInItsTwoHomesAndNowhereElse|TestQAEveryZeroArgDegradedLaunchReadingIsPrintedAtItsCallSite|TestQAKeychainStoreIsWiredToTheAbsoluteBinary|TestQANoEventSubscriptionRemainsInInternalPosse|TestQANoInferredIntentMechanismRemainsInInternalPosse|TestQANoLaunchPathSpellsTheSeatbeltWallPredicateItself|TestQANoPassRunningTestDiscardsAReadMetaOk|TestQANoProductGitDiffReaderIsBare|TestQANoShippedFileSetsAStoreVarBdStoreEnvDoesNotShed|TestQANoUnlockedWatchStreamReadBeforeItsJoin|TestQANoWallPinGoesDarkUnderTheOffTmpVenue|TestQAOneCageRealizeResolverAndEveryDoorReachesIt|TestQAOneThrottleOnlyWatchArmsTheRefill|TestQAProcessNoticesResolveThroughTheDeclaredSeams|TestQATheExplainDegradeSentenceHasOneHome|TestQATheMapFreeParityVariantIsTheDeclineTestsAlone|TestQATheMuxSeenFieldHasOneHome|TestQAWallMemberAbstentionRouterAsksTheCriterionAndNothingElse|TestVisibilityOverrideIsNeverDispatched
QA_PKGCENSUS_ARM2_PINS := TestQAEveryCountedSkipReasonHasAReportingSite|TestQAEveryTestBinaryReExecKeepsTheChildATestBinary|TestQAOnlyWorktreeGoWritesAMergeRefusal|TestQAWorkPromptHeaderHasOneReader
QA_PKGCENSUS_ARM3_PINS := TestBackupHasNoOverride|TestQAOneDoorForTheReportedReadingAndItNamesNoRuntime|TestQAPosseNeverWritesGroksTrustTable|TestQAWatchStreamWritesGoThroughTheDispatcher

# The SECOND package in the class (ranger-base-g6sb1). internal/treepins is
# 589.965s whole — the same wall internal/posse is, one package over — so a
# tree-wide pin living there is just as unreachable, and until this bead
# nothing derived one. The register could not SEE them: it keyed on a body
# calling qibRepoRoot, and internal/treepins' TestMain (configdirfence_test.go)
# chdirs the whole binary to the repo root before any test runs, so a pin
# there reads the tree through plain relative paths and names no root helper
# at all. TestNotesFragmentIndexIsCurrent was the one that got out: adding one
# docs/notes.d fragment landed a commit that fmt-check, all eight tree-check
# doors and a whole `-tags posse_arm2 ./internal/posse` called clean, and only
# the 589.965s arm-1 run said `stale index`.
#
# MEASURED 2026-10-04: of internal/treepins' 362 tests, 291 name a path the
# tree holds — so "reads a tree path" is 80% of the package and cannot be the
# key. What IS the key is ENUMERATION: a reading whose file SET is not spelled
# in the test, so a file an unrelated bead adds joins it. 20 tests enumerate a
# relative tree directory (directly or through a helper), and one more —
# TestNotesFragmentIndexIsCurrent — delegates the enumeration to a tracked
# script, which no Go rule can see. treewidedoor_qa_test.go's arm 2b derives
# the first twenty and dispositions the script callers for the twenty-first.
#
# One variable per door, and the doors run ./internal/treepins rather than
# ./internal/posse. notes-check is the exception and runs no `go test` at all:
# its pin's whole body is `python3 scripts/notes-index.py --check`, so the
# door re-runs the TOOL the way fmt-check does, and the two cannot disagree.
QA_NOTES_PINS     := TestNotesFragmentIndexIsCurrent
QA_ORIENTATION_PINS := TestRepoAgentsMdCarriesNoPushMandate|TestInstallSection9ReconcilesThePlantedAgentsMd|TestInstallSection9RecipeCutsTheMandateOutOfWhatBdPlants|TestInstallSection9RecipeStopsAtTheNextHeading|TestInstallSection9RecipeIsSafeWithNothingToCut|TestInstallSection9RecipeReplacesRatherThanDuplicatesOnASecondRun
QA_ADR_PINS       := TestADRRecordsNameTheLivePackageDirectory|TestADRSweptRecordsStillCiteTheLiveDirectory|TestADRCitedGoFilesResolveOrAreDeclared|TestADRCitationCheckCanFail|TestADRCitationDeclarationsExemptOnlyWhatTheyDeclare|TestADRCitationCorpusReadsTheExecutableSupplements|TestADR0015NamesTheHookCommitPinAndItDoesWhatItSays
QA_CORPUS_PINS    := TestQAEveryPlantingPackageHasAColdexecArm|TestQAColdexecArmRegisterIsNotStale|TestOneCredentialAcquirerAndNoOther|TestNoNewShadowPredicate|TestNoBdCloseVerbReachableFromDispatch|TestPaneModeReadingDecidesNothing|TestNoShippedScriptAcquiresACredential|TestQANoTestShellsRealBdWithoutStoppingItsDaemon|TestQAEveryBoundedChildNamesItsWaitDelay|TestQATheMultiplexerSlotIsTheOnlyRouteToTheHerdrClient|TestQAEveryHerdrClientHolderStillHoldsIt|TestQAFixtureRuntimeExesResolveToNothingOnThisBox|TestQATheGofmtDoorReachesEveryGoFile|TestQAEveryGitInitInThePosseTestsSitsOnATolerantRoot|TestQATheTolerantTempDirWrapperCompilesInEveryArm|TestQANoMakefilePrereqLineReadAsBytesOutsideMkPrereqs|TestQAParallelClearanceDoesNotWaiveAReasonNobodyCleared|TestNoUnswappedInternalRhqCommentsOutsideFrozenRecords|TestRhqLeftoverExemptionsStillNameRealLines|TestQANoShippedPosseCallHandsBdAStoreSelectingFlag|TestKeychainReadIsExecdFromExactlyOneFile|TestWallRenderSourcesNameEveryRenderedDoNotEditSite|TestEveryRenderedDoNotEditSiteNamesItsRenderer|TestLaunchCheckSourcesNameEveryParityDeciderAndRuntimeDeclarer|TestLaunchCheckSourcesHoldNothingTheDerivationCannotSee|TestQAEveryPosseTestFileIsSharedOrInANamedArm|TestQAEveryMakefileDoorPinIsReachableInItsDoorsArm|TestQAEverySuiteArmTypeChecks|TestQAEveryProtocolChildRunsOutsideTheGates|TestQATheEnvBinderDerivationFindsThisTreesBinders|TestQAEveryProbeForAProtocolChildsNameGoesThroughProtocolAvailable|TestQANoGoSourceWritesABinBashShebang|TestQAEveryShippedScriptThatHashesPicksItsHasherByProbe|TestQAEveryFixtureGitThatUnpinsGitsConfigRunsOutsideTheGates|TestQANoFixtureGitChildCallsAVerbTheShimRefusesOutright|TestCredTokenRevealIsCalledOnlyFromTheRegister|TestCredTokenRevealIsTheOnlyMethodOfThatName|TestQAEveryTempRootInTheTreeIsInPossesTempNamespace|TestQAEveryLaunchLineAssertionReadsBothPlacesTheLineLandsIn|TestQAEveryHostSideRefusalTrailAccessGoesThroughTheGuard
QA_REGISTER_PINS  := TestTreePinsRunFromModuleRoot|TestQAEveryTreeWidePinHasADoor|TestQAEveryTreePathHandedThroughAParameterIsDerived|TestQAOneRepoRootHelperInTheTestPackage|TestQATheTreeWideDoorsReportRealDrift|TestQAMakeTestOpensTheTreeWideDoors|TestQAEveryTrackedProgramATreePinRunsIsDispositioned|TestQATheTreepinsEnumerationRuleMatchesWhatItClaims|TestQAEveryTreepinsDoorFilterNamesItsPins|TestQATheHeadCommentsPinAndDoorCountsAreTheMakefiles|TestQATheClimbFenceStillHasItsBareRootJoinHole|TestQATheTreepinsComplementDoorIsThePackageMinusItsPricedTable
QA_SCRIPTS_PINS   := TestQANoEntryPointRunsGoTestOnTheDefaultTimeout|TestQABoxCheckCensusCoversEveryVerifyTarget|TestQABoxCheckCensusCoversEveryVerifyScript|TestQANoAssertionArmDecidesThroughAForkedMatcher|TestQAEveryBrewNamingScriptIsRosteredOrExempt|TestQAEveryMktempDirRootUnderScriptsIsReapedOrRostered|TestQAEveryMktempFileInTheShippedShellIsRosteredOrExempt|TestQAEveryTrapStateSetterRunsInTheTrapsOwnShell|TestQAEveryTrapOnADeadlySignalEndsTheShell|TestQATheShellReaderReadsEveryLineUnderScripts
QA_PID_PINS       := TestShippedPIDsCarryTheNarrowedHookRows|TestShippedPIDsLetBeadsOwnHooksRun

# THE COMPLEMENT (ADR 0098, ranger-base-3cpcg). Every variable above is a
# `-run` filter: a door is the pins it NAMES, and a pin nobody names is a pin
# nobody doors. In internal/treepins that key stopped paying for itself —
# seven of the nine hand-written exemptions it cost arrived for one cause, a
# pin whose subject is a tracked file it reads BY NAME, which no derivation
# over the source can see (ADR 0098 Context). So this package's door is
# spelled the other way round: the whole package MINUS the tests on this
# line, and the exemption register those nine rows lived in is retired for
# this package (ADR 0098 D4, ranger-base-gyz7a). A pin
# written tomorrow is doored by `make treepins-check` the moment it is
# written, with nobody remembering to door it.
#
# A NAME HERE IS A PRICE, NOT A PARKING SPOT (ADR 0098 D2). Each one has a row
# in internal/treepins/treewidedoor_qa_test.go's twdTreepinsExcluded giving
# its MEASURED seconds, the box, the date and the route that still runs it,
# and arm 5 there holds this line and that table equal in both directions and
# refuses a row under the 2.0s floor. "It reads a file by name" and "it is a
# control arm" are not reasons — those were the old parking-spot reasons and
# under the complement neither one earns an exclusion.
#
# These eleven are the suite wrappers' own self-tests (scripts/test-times.sh,
# scripts/suite-lock.sh, scripts/gotest.sh), the race-arm census that compiles
# internal/posse's three arms, and the bd argv gate's verb arm: 72.4s of the
# package's 167.3s of summed test time, over eleven tests of 481 (MEASURED
# 2026-11-14 warm, this box, through scripts/test-times.sh; the three race-arm
# rows read 25-28s rather than ~3s in the reading before it, with
# internal/posse's arm builds cold). They are run by `make test`, which runs
# this package whole.
#
# It was TWELVE until ranger-base-gyz7a, and the twelfth is the lesson the
# floor needed: TestNoTrackedFileCarriesADigitRealisticDetectorShape reads
# every tracked file through `git ls-files` — the widest reading of the tree
# in the package, and the pin ADR 0098's Context names as the second
# direction the old key missed. It cleared the 2.0s floor at 2.95s, so the row
# was legal; the floor is a necessary condition on a row and never a
# sufficient one. It is inside the door now, for 3.08-3.16s of it.
QA_TREEPINS_EXCLUDED := TestQABdArgvGateResolvesTheVerb|TestQAEveryRaceArmCandidateTestIsCompiledIntoSomeArm|TestQASuiteLockSelfTestIgnoresAnAmbientPosseEnvironment|TestQASuiteLockStrictArmFailsWhenTheQueuedPathKillsTheWrapper|TestQATheFilteredRunArmFailsOnEvidenceAndNotOnATimeout|TestQATheQueuedArmsFailOnEvidenceAndNotOnASlowFork|TestQATheRaceArmCensusRefusesTheWrongShapes|TestQATheSelfTestsDiskArmsDoNotContradictEachOtherWhenAForkFails|TestQATheSuiteQueueSelfTestCanFail|TestQATheSuiteQueueStillProvesItQueues|TestQATheWrapperStillExplainsAFullDiskAndABrokenStdBuild

# The crew-name trio, one door between them because they are one question —
# does the shipped tree name this instance's crew (ADR 0012 App.A 5) — asked
# of raw lines, of shipped string literals, and of the escapes in the test
# corpus. ~2.5s of tests. The substitute this replaces was a hand-composed
# `grep -rn '<every crew name>' cmd etc examples internal *_test.go`, off a
# list of names a seat had to remember; this one prints path, line and the
# offending name, and it IS the pin, so it cannot disagree with the suite.
# Type it before you commit when your change touched cmd/, internal/, etc/,
# examples/ or any *_test.go.
crew-check:
	$(GOBIN) test ./internal/posse -timeout 15m -count=1 -run '^($(QA_CREW_PINS))$$'

# The eight members ranger-base-ik44f's census could not see, doored under
# ranger-base-sx2dq. They were invisible because the census keyed on ONE
# identifier and the tree carried a byte-identical twin of it (qspRepoRoot)
# plus a hand-rolled `filepath.Abs("../..")`; the twin is folded, the census
# now also follows a helper that walks from the root, and these are what it
# found. ~0.8s of tests between both doors.
#
# The publication surface, walked: the retired harness name anywhere in the
# tree, and every seed key that ships armed with no reader. Plus the SHELF
# itself (ranger-base-nt0pi): every examples/agents PID lints clean as a set
# in a home seeded from examples/skills, which is this door's subject on any
# reading and was behind `//go:build posse_arm2` — where a door, which takes
# no tags, could not have reached it. Type it when you touch examples/ or
# anything the published tree ships.
#
# And EIGHT more for the same subject (ranger-base-8yv7z), every one of which
# read the published surface through a climb out of the package that no rule
# in treewidedoor_qa_test.go could see — ranger-base-nt0pi's defect one hop
# out, through an identifier or through a parameter.
#
# THIS DOOR'S SUBJECT, said once rather than per pin: the surface a
# publication carries. That is examples/ — the seed — and the configuration
# the shipped tree carries beside it under etc/, which is the same surface
# TestSeedSurfaceNameCountIsZero has always walked whole.
#
# Five read examples/: the other three readers of the SHELF
# (examples/agents — every reference PID is a PID, its Handoffs rows are
# shapes, and the shelf guard fails rather than skips when the shelf is
# short), which reached it through a `../../examples/agents` literal handed
# two call sites from the glob; the two shipped-PID deny pins, which held the
# same climb in a local; and the embed pin, which walks every file under
# examples/ and compares it byte-for-byte with the binary. Three read etc/:
# the policy drop-ins setting no key twice, which enumerates
# `etc/claude/managed-settings.d` — a bead that adds a fourth drop-in joins
# its population, which is what puts it here rather than with the pins that
# read one drop-in by NAME — and the known-screen reader, which enumerates
# every detection fixture under `etc/herdr/agent-detection/testdata`, a
# directory whose own comment says a detection bead adds to it.
#
# Two of them MOVED ARM to get in, into files of their own
# (policydropins_qa_test.go from posse_arm3, shippedpidsdenyrefresh_qa_test.go
# from posse_arm2), for the reason TestShelfPIDsLintCleanAsASet did: a door
# takes no `-tags` and a filter that matches nothing exits 0.
#
# A FOURTH READER OF etc/ joined on 2026-11-01 (ranger-base-zm6yw): ADR 0060
# D2's tripwire on etc/herdr/agent-detection/upstream/bob, which enumerates
# that directory's captured panes and goes red the day herdr learns the kind.
# It was undoored because its root was `filepath.Join(os.Getwd(), "..", "..",
# …)` — the climb spelled PAST the Join's first element, which the fence read
# by its first element only and the hidden-walker arm read as a subdirectory
# walk, so no rule in treewidedoor_qa_test.go scored it at all. Same door as
# the known-screen reader for the same reason: both enumerate a directory
# under etc/herdr/agent-detection that a release or a detection bead changes.
#
# AND FIVE MORE READERS OF etc/, which are the first members this door took
# by a RULING rather than by a defect (ADR 0078, ranger-base-er0gn decided,
# ranger-base-00fyg doored). All five reach detectionRig, which copies every
# manifest and every fixture under etc/herdr/agent-detection into a throwaway
# root: three ReadDirs, whose population is that directory and its testdata —
# the two directories the known-screen reader and the bob tripwire above
# already put in this door. It was out of the class by SPELLING alone. The
# root was `filepath.Join("..", "..")` held in a local and the ReadDirs joined
# onto it, which the fence read as naming the root (a climb must NAME a path,
# and `../..` names the root) and the hidden-walker arm read as a walk of one
# subdirectory, so no rule scored it at all — while the pin that enumerates
# its testdata was derived and doored, because its root is qibRepoRoot and
# that arm ignores depth. ADR 0078 D1 makes a DISCOVERED file set the
# criterion at any depth below the root and in any spelling of it; the rig
# takes its root from qibRepoRoot now, and these are its callers.
# They were in posse_arm3, where a door's untagged `-run` selects nothing and
# prints `ok`, so the two files moved to the arm-1 build line — the precedent
# policydropins_qa_test.go and shippedpidsdenyrefresh_qa_test.go set above.
# They SKIP without herdr on PATH; with it they are about four seconds.
#
# Type this door when you add or edit a reference PID, anything else under
# examples/, a policy drop-in, or a detection manifest or fixture.
seed-check:
	$(GOBIN) test ./internal/posse -timeout 15m -count=1 -run '^($(QA_SEED_PINS))$$'

# The publication HISTORY: the root commit omits the excluded paths, its ADRs
# carry provenance, and the seed script is absent from every commit. Same
# class and same reason for a door, but a separate variable because these
# three read `git log` in THIS repo — they cannot be exercised in a copied
# tree, which has no .git, so treewidedoor_qa_test.go's drift arm runs them
# clean here and pins the membership by name rather than planting drift.
history-check:
	$(GOBIN) test ./internal/posse -timeout 15m -count=1 -run '^($(QA_HISTORY_PINS))$$'

# The prose pins over shipped code and docs: a retired ADR 0019 framing that
# can walk back in with the next comment somebody writes, ADR 0036's
# status-line row, and ADR 0035 §3's claim that a session's pane mode is read
# and surfaced — which is coupled to the shipped reader rather than asserted,
# so it is green whether the clause stands or is reworded (ranger-base-vwgt).
# Plus the two prose pins whose subject is a PATH: a detection refusal's door
# has to name a filing the tree holds, not one rendered from the runtime's
# name (ranger-base-ecchw), and a docs/notes.d citation in any markdown file
# in the tree has to resolve to a fragment the tree HOLDS — v0.5.1 was cut
# over an ADR citing one that was stranded on the branch that wrote it, and
# nothing was red (ranger-base-nnnf1). Type it when you touch a doc comment in
# internal/posse, a row in docs/adr/, or a sentence — in code or in
# markdown — that hands a reader a path.
#
# And the two `git diff` prescription pins (ranger-base-nt0pi): every
# backticked `git diff` in AGENTS.md, NOTES.md, a docs/notes.d section or a
# seed PID states its format, and the ones a human is told to run DO run
# under a configured external diff driver. Their population is exactly this
# door's — prose over shipped code and docs — and they reached it through a
# `../..` literal, which the class derivation cannot see, so they had no
# door. Type it when you write a `git diff` into any of those pages.
#
# And the two ADR 0097 D4 added (ranger-base-q749c), both prose pins over the
# record and over the tree. The first holds three literals in
# internal/posse/wallvenue_test.go to ADR 0097 itself — the venue's membership
# MARKER, its member `-run` PATTERN and its environment VARIABLE — because
# every one of them is a handshake with `scripts/posse-wall-check`, which
# cannot be compiled against that package, so each drifts silently: a reworded
# marker counts zero members and answers exit 3, which D5 reports as "wall
# check silent" rather than as a wall regression. The second censuses every
# tracked file for a test name D4 RETIRED and did not replace, because a
# `-run` filter that selects nothing exits 0 and prints `ok`. Type it when you
# touch those literals, that record, or any prose or door that names a
# `^Test(QA)?Live(Bwrap|Wall)` pin.
doc-check:
	$(GOBIN) test ./internal/posse -timeout 15m -count=1 -run '^($(QA_DOC_PINS))$$'

# The two doors ranger-base-xndgk FINDING 5 added, for four of the five pins
# it found undoored (the fifth went to history-check above). The census that
# derives this class keyed on Go's own filesystem calls — a body that calls
# qibRepoRoot, or that reaches a helper which WalkDirs from it — and those
# five took their root from `git rev-parse --show-toplevel` instead, which is
# stdout from a subprocess and invisible to both rules. One of them censuses
# EVERY TRACKED PATH in the repository. They now take the root from the one
# helper and are fenced there (treewidedoor_qa_test.go's
# TestQAOneRepoRootHelperInTheTestPackage).
#
# This box's identity literals, asked of the tree two ways: never in a
# tracked PATH, never in tracked CONTENT past the dispositioned three. ~0.5s.
# Type it when you add a file whose name or body could carry a box's
# username, git email or instance path.
identity-check:
	$(GOBIN) test ./internal/posse -timeout 15m -count=1 -run '^($(QA_IDENTITY_PINS))$$'

# The exec-write census (ranger-base-o6oj4, widened by ranger-base-6cznr):
# every .go file in the repository, test and production alike, read afresh,
# must route an executable write through WriteExecutable rather than a plain
# os.WriteFile with an exec bit set (golang/go#22315's ETXTBSY window). It
# read only internal/posse/*_test.go until 6cznr, which left the root package
# and cmd/posse — 46 sites ranger-base-c2er3 had just converted — free to
# regrow the class undoored. It reads the tree from qibRepoRoot, so
# ranger-base-rwnbd doored it here rather than folding it into crew-check,
# whose own doc comment reserves that door for one question — does the
# shipped tree name this instance's crew — that this pin does not ask.
# Type it when you add or edit any .go file.
execwrite-check:
	$(GOBIN) test ./internal/posse -timeout 15m -count=1 -run '^($(QA_EXECWRITE_PINS))$$'

# The ops residue census over every tracked markdown file, the instance
# path-form census over every tracked FILE (ranger-base-l9ii: this
# deployment's constitution checkout written as a live path, dispositioned
# per file), and the control beside each that says it can still say no. ~2s.
# Type it when you write or edit a .md anywhere in the tree, and when you
# write a path into a doc, a comment or a script.
ops-check:
	$(GOBIN) test ./internal/posse -timeout 15m -count=1 -run '^($(QA_OPS_PINS))$$'

# The one-package censuses over internal/posse's own sources, one door per
# build arm. The variables above say why there are three and what they cost.
# The two tagged lines are the only doors in the register that pass `-tags`,
# and they have to: their pins are compiled out of the default build, so an
# untagged `-run` over them selects nothing and prints `ok`.
pkgcensus-check:
	$(GOBIN) test ./internal/posse -timeout 15m -count=1 -run '^($(QA_PKGCENSUS_PINS))$$'

pkgcensus-arm2-check:
	$(GOBIN) test -tags posse_arm2 ./internal/posse -timeout 15m -count=1 -run '^($(QA_PKGCENSUS_ARM2_PINS))$$'

pkgcensus-arm3-check:
	$(GOBIN) test -tags posse_arm3 ./internal/posse -timeout 15m -count=1 -run '^($(QA_PKGCENSUS_ARM3_PINS))$$'

# The six doors into internal/treepins (ranger-base-g6sb1). Same class, same
# reason, one package over: internal/treepins is 589.965s whole, so a seat
# runs a `-run` filter there too and a tree-wide pin in it is nobody's
# subject. These run ./internal/treepins; the doors above run ./internal/posse.

# The notes-fragment index. The ONE door here that is a tool rather than a
# filter, and it earns that the way fmt-check does: the pin's entire body is
# `python3 scripts/notes-index.py --check`, so re-running the command cannot
# disagree with it — there is no second implementation to keep in sync. 0.13s,
# read-only: `--check` never writes, and the fix it names is the same script
# without the flag, which is what the pin's own failure message prints.
# This is the drift that filed the bead: a docs/notes.d/<bead>.md fragment
# added with no entry in docs/notes.d/README.md, which EVERY bead on this box
# can land and which nothing under 589.965s reported.
# Type it whenever you add or rename a docs/notes.d fragment.
notes-check:
	@python3 scripts/notes-index.py --check

# THE ORIENTATION PAGES' PUSH MANDATE (ranger-base-n7hsa). AGENTS.md is the
# file dispatch hands every seat at session start and INSTALL.md §9 is the
# recipe that keeps bd's push mandate out of it — a `bd init` in the checkout,
# a second `bd onboard` or a bd upgrade can put the mandate back, which is
# what internal/treepins/pushmandate_qa_test.go exists to say. Six of that
# file's seven tests read one of those two pages BY NAME, so nothing in the
# register's derivation can see them: reading one named file is the
# enumeration rule's own negative case
# (TestQATheTreepinsEnumerationRuleMatchesWhatItClaims), and that exclusion is
# working as designed.
#
# DOORED ANYWAY, for the reason ranger-base-hrf47's door-holder row gives one
# door over: nothing about reading a file by name makes a pin reachable. Any
# bead that edits AGENTS.md or INSTALL.md reds these, and until this door
# existed the only thing that would say so was an unfiltered run of a
# 589.965s package — in arm 1, so the recipe aborted there and arms 2 and 3
# never ran at all. MEASURED 2026-11-14 at 37a94cd9, load 8.10 falling to
# 6.57: two reader-directed push orders appended to AGENTS.md, `make
# fmt-check` green, `make tree-check` green at 60s over the whole of it, and
# the pin red in 0.007s naming both lines. The subject is the one page whose
# readers are the readers least likely to be running the suite, so that gap
# reported a reinstated mandate hours after the file started telling every
# seat to push.
#
# NOT `-run PushMandate`, which is the filter a seat reaches for and the one
# the filing bead named: only two of the file's seven tests carry that
# substring, so it runs the AGENTS.md pin and the checker control and leaves
# the five §9 arms exactly where they were (MEASURED 2026-11-14, `go test
# -list PushMandate`). The variable spells all six.
#
# The seventh test is TestPushMandateCheckerDiscriminates, the scanner's own
# control, and it is deliberately NOT here for the reason every control arm in
# this register is undoored: it drives the scanner over planted fixtures, so
# no unrelated bead can red it and nothing derives it. 0.063-0.069s for the
# six (MEASURED 2026-11-14, three warm runs at a one-minute load average of
# 11.74).
# Type it when you edit AGENTS.md or INSTALL.md.
orientation-check:
	$(GOBIN) test ./internal/treepins -timeout 15m -count=1 -run '^($(QA_ORIENTATION_PINS))$$'

# The ADR citation corpus: every .go file in the tree indexed, every ADR in
# docs/adr/ read, and the two held to each other — a cited file that moved,
# an exemption that names nothing, the executable supplements. ~1.5s.
# Type it when you add or move an ADR, or add a .go file an ADR cites.
adr-check:
	$(GOBIN) test ./internal/treepins -timeout 15m -count=1 -run '^($(QA_ADR_PINS))$$'

# The pins whose corpus is this repo's own sources: the fixture-exe census and
# the gofmt door's reach over every .go file in the tree, the git-init and
# tolerant-TempDir censuses over internal/posse's test files, the Makefile
# prereq-byte census over internal/treepins', the parallel-clearance census
# over internal/posse's package files, the retired-harness-name census over
# the root directory and the notes fragments, and the store-selecting-flag
# census over every shipped script and every non-test .go under cmd/ and
# internal/ (ranger-base-9mjxb), and the gates-free-PATH census over every
# exec.Command in that same corpus plus the derivation of the env binders it
# reads (ranger-base-bm6j8). ~12s (MEASURED 2026-10-31 at twenty-three pins,
# warm, 11.7s — the ~4s on this line was written at thirteen; the five below
# landed after that reading and cost 0.43s between them).
#
# And the five the parameter hop brought into the class, 0.43s between them
# (ranger-base-pyl22). Four of them — the credential-acquirer, shadow-
# predicate, dispatch-close and pane-mode absence rules — walk every non-test
# .go under internal/ and cmd/ through arParse, which is this door's subject
# exactly. The fifth reads every runnable file under scripts/, plugin/, etc/
# and docs/ for a credential acquisition; it is here rather than behind
# scripts-check because that door's subject is scripts/ alone and this scan
# is four shipped directories, and because its own file's other pin
# (TestKeychainReadIsExecdFromExactlyOneFile) is already here — one file, one
# door.
#
# And the coldexec arm census (ranger-base-s64a5), over every .go file in the
# tree, test files included — which is where a planted executable lives. It
# derives `make coldexec-check`'s arm list from the WriteExecutable call sites
# the tree actually holds (331 in three packages, MEASURED 2026-11-11) rather
# than from five remembered recipe lines, so a fourth package that starts
# planting gets a red instead of a door that is green over tests it never ran
# (ADR 0085 D6). Its partner holds the register that waives a planting package
# whose arm is another bead's, so a waiver cannot outlive its cause. Here
# rather than behind execwrite-check because that door runs internal/posse and
# asks a different question — whether an exec-bit write is routed through
# WriteExecutable at all — and because this one is a census over this repo's
# own .go sources, which is this door's sentence. 0.6s between the two
# (MEASURED 2026-11-11).
#
# And the hash-spelling census (ranger-base-uxadf), over the same four shipped
# directories and so behind this door for the same sentence: a runnable that
# names `shasum` or `sha256sum` outside a `command -v` probe is a finding,
# because shasum is not on every box's PATH and a command substitution whose
# command is not found yields the EMPTY STRING with the status of its
# assignment discarded (ranger-base-sydnc: a detective control that printed
# `fresh` over a planted stale hook, and a test wrapper that ran a stale
# binary and reported its result -- both because two empty strings compared
# equal). It reads the shipped runnables, not just scripts/, and reuses the
# one spelling of that directory list (cgScannedDirs) that the fifth pin
# above already holds complete.
#
# And the temp-root census (ranger-base-qbg7c), behind this door for that
# same sentence and over two languages: every live os.MkdirTemp,
# tempfile.mkdtemp and tempfile.TemporaryDirectory whose PARENT is a shared
# temp directory carries a prefix beginning `posse-`, which is the only
# namespace scripts/reap-test-tmp.sh has a glob for. Every such root has a
# remover; what no remover covers is a SIGKILL or a -timeout panic, and this
# box kills suites. Four beads found that hole by hand before a census
# existed, and the Go half of it is a go/parser read because the eleventh
# site held its `/tmp` in a package const no grep for `MkdirTemp("/tmp"`
# could see. 0.30s over 1026 .go files and 15 .py files (MEASURED
# 2026-11-12). Its control arm reads planted fixtures and is deliberately
# undoored. The shell half is `mktemp -d` under scripts/, behind
# `make scripts-check` (internal/treepins/mktemproot_qa_test.go).
# Type it when you add or edit any .go file, when you add or edit anything
# under scripts/, plugin/, etc/ or docs/, or when you add a docs/notes.d
# fragment.
corpus-check:
	$(GOBIN) test ./internal/treepins -timeout 15m -count=1 -run '^($(QA_CORPUS_PINS))$$'

# The register's own arms — the thing that says every tree-wide pin has a
# door. Most of them are themselves tree-wide (they parse whole packages, and
# the drift arm copies the working tree), so they are in the class they
# derive; the two that only read the Makefile are derived by nothing, and
# needed a declared exemption to sit in this variable until ADR 0098 D4 made
# every test in the package a member of `make treepins-check`. Their own
# door, not folded into corpus-check, because of what they cost: 22.7-33.7s
# over three warm runs at a one-minute load average of 4.7-5.5 (MEASURED
# 2026-11-13, ranger-base-hxenz; the comment said ~20s), nearly all of it the
# drift arm running four of the doors above for real against a scratch copy
# of the tree. That number should be visible on its own line rather than
# buried in someone else's door. It is the costliest `make test` prerequisite
# now that verify-reap-test-tmp is 7.3-7.5s, which makes it the next thing the
# landed-check judge pays for. The answer there is to make THIS door cheaper,
# never to drop it from the judge: ADR 0088's 7idk4 amendment rejects
# alternative (b) -- "narrow the body: drop register-check and
# verify-reap-test-tmp from the judge" -- because that undoes D6's derivation,
# the one property that covers tomorrow's door.
register-check:
	$(GOBIN) test ./internal/treepins -timeout 15m -count=1 -run '^($(QA_REGISTER_PINS))$$'

# scripts/: the box-check census over every verify-*.sh, the self-test
# fork-arm census over every *.sh, and the brew-guard census over every file
# that names brew. ~1s (0.99-1.16s over three warm runs, MEASURED 2026-10-31
# at a one-minute load average of 22; it was ~0.9s before the brew census).
# 0.54-0.57s over three warm runs on linux at a load of 8.4, with the fifth
# pin in (MEASURED 2026-11-12, ranger-base-w8n6w) -- that pin's own 0.02s is
# not what moved it, the box is: both readings stand, each with its own.
# Type it when you add or rename anything under scripts/ -- AND when you add or
# rename a verify-* TARGET in this file, which is the third pin here
# (ranger-base-hrf47). That one censuses the other direction of the same
# question: every verify-* target in this Makefile is on the roster of
# scripts/verify-box.sh or in its EXCLUDED table with a reason. It reads two
# files by name and enumerates nothing, so no class rule derives it and it sat
# behind no door for as long as it existed -- a target added without its row
# reddened only an unfiltered 589.965s run of ./internal/treepins, which is the
# gap ranger-base-rulbl named (that bead wrote no fragment -- its prose is the
# AGENTS.md bullet "A `-run` filter cannot reach a tree-wide pin"). It was the
# third of the nine hand-written exemptions that key cost, and it needs none
# now: ADR 0098 D4 makes every test in the package a member of
# `make treepins-check` (ranger-base-gyz7a).
#
# The fourth pin is the brew-guard census (ranger-base-mk6gw): a file under
# scripts/ that names brew on a runnable line is on bgRoster -- and then has to
# export every HOMEBREW_NO_* guard above its first read -- or in bgExempt with
# the reason brew is only named there. Its subject is the SET of brew callers,
# which three hand-typed paths in three arms were not: the fourth caller,
# scripts/macos-install-probe.sh, read the operator's own brew unguarded in
# `paths` mode and nothing in the suite was red.
#
# The fifth pin is the mktemp-root census (ranger-base-w8n6w): a live
# `mktemp -d` under scripts/ names the template
# `${TMPDIR:-/tmp}/posse-<what>.XXXXXX` -- the one namespace
# scripts/reap-test-tmp.sh's class table has a glob for -- or is on that pin's
# roster with the reason the reaper does not need to reach it. Its subject is
# the SET of scratch roots, which three beads in a row censused by hand
# (ranger-base-m0j9n, -i78k9, -tbukc): each renamed the roots it found, none
# left anything that asserts the property, and tbukc's five carried a template
# that matched no class at all, so a leaked one was never collected.
#
# The sixth pin is that one's own second arm (ranger-base-u1z89): a `mktemp`
# with NO `-d` makes a FILE, every candidate walk in reap-test-tmp.sh is
# `-type d`, and a leaked scratch file is therefore outside all nine classes.
# It arrived with its sibling and shares its reader, which is why it had no
# paragraph here until this one was written.
#
# The seventh pin is the trap-state census (ranger-base-wzo36): in a script
# under scripts/ that registers an EXIT trap, the variable that trap READS is
# assigned in the shell that registered it -- so a function that assigns one
# is never called from inside a `$( … )`, a backtick, a `( … )`, a pipeline
# component or a background job, and never from another function that is only
# reached that way. Its subject is the REACHABILITY of a setter and not a
# line: at 197ea0b8^ `pick_reader` was called at the top of `q`'s body, at no
# depth at all, and it was `q` whose every caller was a command substitution
# -- one leaked copy of a 69M beads db per QUERY (ranger-base-m3fl5) with
# verify-shell-syntax, verify-bd-dep-safety, verify-bd-no-relate-pairs,
# prune-bd-relates-to and tree-check all green over it.
#
# The eighth and ninth are that reader's siblings (ranger-base-kkp5g). One is
# the same question one signal over: a trap registered on a deadly signal has
# a handler that cannot RETURN, because bash otherwise runs it and RESUMES the
# script over the apparatus the handler just gave back — MEASURED on
# verify-herdr-bob-rules.sh, which printed two FAILs for properties that were
# never false and never measured. The other holds the READER: every line of
# code under scripts/ is inside a logical line or a terminated heredoc body,
# which is the arm whose absence let that same reader drop the tails of four
# scripts and 908 lines with nothing red and every floor clear.
scripts-check:
	$(GOBIN) test ./internal/treepins -timeout 15m -count=1 -run '^($(QA_SCRIPTS_PINS))$$'

# THE TREEPINS DOOR, AND IT IS THE PACKAGE MINUS A PRICED LIST (ADR 0098 D1,
# ranger-base-3cpcg). Every door above stands in front of the pins it NAMES,
# and that is why this package needed a different shape: a pin here is
# `os.ReadFile("AGENTS.md")` as often as it is a directory walk, and a named
# read is the enumeration rule's own negative case — so the pins that most
# need a door are exactly the ones no derivation can find. Nine hand-written
# exemptions, seven of them for that one cause, is what the naming key cost
# (ADR 0098 Context) — all nine retired by D4 (ranger-base-gyz7a), because
# under the complement a door variable may name any test in this package and
# nothing has to be exempted from anything. Named the other way round, the
# question answers itself: a pin written tomorrow is behind this door the
# moment it is written, and the only hand-kept state is
# $(QA_TREEPINS_EXCLUDED), where every name carries its price.
#
# It REPLACES notes-check, orientation-check, adr-check, corpus-check,
# register-check and scripts-check on `tree-check`'s line, and those six stay
# as targets a seat can still type, because each runs a subset of this one.
# pid-check stays on that line as well: its two pins are 0.44s and 0.00s here
# (MEASURED 2026-11-14 — the ~10s on its own comment is not this box's
# price), so they are inside this door too and the door above it is a
# second, cheaper way to ask.
#
# WHAT IT COSTS, AND WHAT IT REPLACES: 67.7-85.3s over three warm runs
# against 29.2s for the six doors it takes off the line, which puts
# `make tree-check` at 83.1-91.5s where the nineteen doors were 42.0-43.0s
# (MEASURED 2026-11-14, this box, warm, no suite slot held by anyone
# throughout — docs/notes.d/ranger-base-3cpcg.md has every reading with its
# load average). Forty seconds, for a door that cannot go stale.
#
# It takes NO suite slot and is not meant to (ADR 0098's assumption, held):
# 152-172s of process CPU over 67.7-85.3s of wall is 2.0-2.25 cores of this
# box's sixteen, read at a one-minute load average of 10.0 to 17.6. A queued
# arm is a median of 393.5s of wall and most of the box; this is seventy
# seconds and a seventh of it. A seat that ADDS a tree-wide pin still types
# `make treepins` — the whole package, through the wrapper, queued — for the
# reason that target's own comment gives.
#
# Type it when you add a tree-wide pin to internal/treepins, or instead of
# the six subset doors when you are not sure which of them your change
# touches.
treepins-check:
	$(GOBIN) test ./internal/treepins -timeout 15m -count=1 -skip '^($(QA_TREEPINS_EXCLUDED))$$'

# The shipped PIDs under examples/agents/, read as a directory rather than by
# name: the narrowed hook rows, and beads' own hooks still allowed to run.
# ~10s (it launches posse against fixture homes).
# Type it when you add, rename or edit a shipped PID.
pid-check:
	$(GOBIN) test ./internal/treepins -timeout 15m -count=1 -run '^($(QA_PID_PINS))$$'

# THE LAUNCHER'S OWN LAND GATE, typed by a seat before it commits (ADR 0087
# residual 1, ranger-base-ujyjd finding 4). scripts/posse-land-check is what
# judges a REPLAYED landing, and `go build ./...` plus a native `go vet` are
# only four of its seven steps: the last three cross-vet the NOT-native GOOS —
# the untagged build and then each declared arm, which is the cross product
# ranger-base-fuwuv found empty — and that is the one question nothing else on
# this box asks. GOOS appeared
# nowhere in this file, so a file that compiles on linux and not on darwin —
# a test file with no build constraint reaching for a helper declared only
# under one GOOS — is a tree whose `make test`, `make tree-check` and
# `go vet ./...` are all green. That is not hypothetical: it is how
# ranger-base-zd4d4 came to be held at the coordinator's pre-push gate and
# re-filed as ranger-base-tea4e, over a tree every local signal called
# finished. ADR 0087's residual 1 — "the unreplayed arm can still land a tip
# the seat never built; that is seat discipline" — is this door, because an
# unreplayed fast-forward runs that gate NOWHERE and the seat has to.
#
# THE SCRIPT ITSELF, NOT A GOOS LINE OF OUR OWN. The non-native GOOS and its
# GOARCH are DERIVED over there (that script's header and its last loop),
# including the caveat for a host arch darwin has no port for, so a recipe
# that re-derived them here would be a second implementation to keep in step
# by hand — free to go narrower than the gate while both look green, which is
# the whole reason fmt-check and notes-check re-run their TOOL instead of
# reimplementing it. Running the gate cannot drift from the gate, it answers
# six more questions than a bare cross-vet does, and it is cheaper than
# either copy: 2.0-2.2s warm over three runs (MEASURED 2026-11-22, this box,
# loadavg 8.5-9.0, seven steps green; the three cross-GOOS steps alone are
# 0.65s of it warm — 0.30s untagged and 0.17s per arm — so what the four
# native steps cost warm is still about a second and a half). It read 1.5s
# warm and 8.2s with the darwin build cache cold at five steps (MEASURED
# 2026-11-14, loadavg 3.5); the two arm steps ranger-base-fuwuv added are
# +0.4-0.65s of the warm figure and +2.3-3.4s of the darwin-cold one, and
# docs/notes.d/ranger-base-fuwuv.md is the one place every reading is said.
#
# `go` and not the GOBIN override, because the subject is what the GATE runs:
# posse execs this script and chooses no toolchain for it, so a door that
# substituted one would be answering a question the coordinator never asks.
#
# LAST on tree-check's line rather than first. A darwin break would be found
# a minute sooner at the head of the list, and that minute is worth less than
# leaving an order alone that is written down on three pages (this file,
# internal/treepins/README.md and AGENTS.md, all three held to this line by
# treewidedoor_qa_test.go's arm 4).
land-check:
	scripts/posse-land-check

# The whole class, one command: every tree-wide pin in both packages — the
# internal/posse half as the doors that NAME their pins, the internal/treepins
# half as `treepins-check`, which is that package minus $(QA_TREEPINS_EXCLUDED)
# (ADR 0098 D1). Six targets came off this line when that door arrived and all
# six are still here to type: notes-check, orientation-check, adr-check,
# corpus-check, register-check, scripts-check, each a subset of the one door
# that replaced them.
#
# And since ranger-base-ujyjd the land gate above, which is not a pin at all —
# it is the one door here whose subject is a build this box does not do. No
# recipe of its own — the doors are its prerequisites, so `make -n tree-check`
# prints exactly what a seat would otherwise have to type. It is a
# prerequisite of `make test` for rulbl's reason: a full run fails on it in
# seconds instead of at ~950 for internal/posse and 589.965s for
# internal/treepins. The live count of pins and doors is NOT written here —
# treewidedoor_qa_test.go's head comment says it once, derived from this
# file by its arm 4, and a second copy here would be the second place to
# drift.
tree-check: fmt-check crew-check seed-check history-check doc-check identity-check ops-check execwrite-check pkgcensus-check pkgcensus-arm2-check pkgcensus-arm3-check treepins-check pid-check land-check

# THE UNFILTERED TREE-PIN RUN, THROUGH THE WRAPPER SO IT QUEUES
# (ranger-base-1a0hi). `tree-check` above is the doors a seat types after a
# FILTERED run; this is the whole package, which is what you type when you ADD
# a tree-wide pin — a `-run` filter runs only the tests it names, and
# ranger-base-rulbl's lesson is that this class has members no filter names.
# It costs what a suite arm costs: a median of 393.5s over 327 wall readings
# at or above 60s, 679.1s with the arm builds cold, 1501.6s at the longest
# (MEASURED 2026-10-04, ranger-base-7zng1), which is why -timeout 25m and not
# the 15m the filtered doors carry.
#
# WHY THERE IS A TARGET AT ALL. `suite_lock_wanted` has named this package
# since ranger-base-7zng1, and until this line nothing in the tree could
# reach the rule: that function is a shell function sourced by
# scripts/gotest.sh and scripts/test-times.sh alone, there is no `go` shim on
# this box, and the Makefile's only other treepins lines are the arm-tags
# door, filtered. So the rule queued nothing — MEASURED 2026-10-04 over 1,125
# session transcripts, 122 unfiltered `go test ./internal/treepins` segments
# from 48 sessions and 65 `go vet` over the same package, every one of them a
# bare `go` and NONE through a wrapper (ranger-base-1a0hi). This is the
# spelling that queues, and AGENTS.md and NOTES.md name it; a bare `go test`
# over this package escapes the lock exactly as a bare `go test ./...` does.
#
# NOT a prerequisite of anything: `make test` already reaches this package
# through `./...`, and a door that costs ~400s belongs where a person is
# waiting for its answer (test-race's reasoning).
treepins:
	scripts/test-times.sh $(GOBIN) test ./internal/treepins -timeout 25m -count=1

# THE COLD-FIRST-EXEC DOOR (ADR 0085 D6, ranger-base-pbo1q). It runs the
# three packages that plant executables — internal/posse's three tagged arms,
# cmd/posse and internal/treepins — with the first exec of every planted
# executable made slow, which is the whole of ADR 0085's move: the class is
# "a test whose verdict changes when the first exec of a planted file is
# slow", and that is decidable by RUNNING the test with the first exec made
# slow. No reading of the source is needed, and reading was the part that did
# not work — ranger-base-aru4c censused the tree for this class and 10 of its
# 14 candidate rows turned on a judgement no matcher made.
#
# THE CLASS. A test plants a brand-new executable and execs it under a
# deadline of a few hundred ms. macOS assesses a freshly written executable on
# its FIRST exec: MEASURED on darwin 25.6.0 at a mean of 156-714ms and a worst
# of 2.17s, against 6.3-10.9ms for a re-exec of the same path. Linux charges
# nothing — MEASURED 2026-11-10 on this host, n=40, first exec mean 1.07ms and
# worst 1.29ms — so an unwarmed fixture written here passes where it is written
# and flakes on ci.yml's macos-latest leg and on the laptop, where nobody is
# watching. The supervisor (cmd/coldexec) puts the darwin cost back on this
# box, deterministically, with the fatal the test already prints.
#
# HOW, and it is a PROCESS and not a seam in the tree (ADR 0085 D2/D3, amended
# under ranger-base-dacil). Each arm's command line below runs inside
# cmd/coldexec, which installs a seccomp filter answering USER_NOTIF for
# execve and execveat, hands the listener up to itself, and holds the FIRST
# execve of every inode whose ctime is later than its own start — for every
# process underneath it, at any depth: the test binary, the `sh` it starts,
# the `git` that runs a hook. The file's bytes are never touched, so `$$0`,
# line numbers, the shebang, a hook's identity, a shim's header and a copied
# binary all reach the reader exactly as the test wrote them. The door this
# replaced rewrote the `#!` line instead, which 26 tests could see — 23 of
# them certifying a git hook against posse's own render — and which could not
# reach a plant with no `#!` at all, 49% of them (ranger-base-kiwvn). The
# content rewrite still exists in internal/posse and is no longer reached from
# here; ranger-base-7zkxw retires it. POSSE_COLD_EXEC_DELAY reaches the
# supervisor ALONE, which is what keeps the two doors from both running.
#
# D, the injected delay, is above darwin's measured worst case: a deadline that
# survives 2.5s of cold exec survives darwin. COLDEXEC_DELAY changes it, and it
# is one constant in one place.
#
# IT REFUSES rather than running a suite uncovered: an architecture its filter
# does not name, a kernel with no user notification, a struct the kernel lays
# out differently, or a seccomp listener already installed above it (EBUSY —
# the kernel allows one per filter chain, so a coldexec inside a coldexec
# fails here and does not run the command). Exit 2 is that refusal and exit 3
# is a run that delayed NOTHING, which is a failed door and not a clean suite;
# anything else is the suite's own code. That is why the supervisor is BUILT
# here rather than `go run`: `go run` reports every nonzero exit as 1.
#
# THE ARMS ARE THE PACKAGES THAT PLANT, which is a census and not a
# judgement (ranger-base-in8dr, ADR 0085 D6). `make execwrite-check`'s
# tree-wide pin — TestQATreeGoFilesWriteExecutablesUnderTheForkLock, which
# walks every .go file in the repository — says every exec-bit write in this
# tree goes through a WriteExecutable, so counting those calls counts the
# plants: MEASURED 2026-11-11, 345 call sites in exactly three packages,
# internal/posse 274, internal/treepins 54, cmd/posse 17, and no other
# package in the tree has one. The last two arrived under the supervisor and
# needed NOTHING of their own to arrive: internal/treepins keeps its own copy
# of the writer (`internal/treepins/execwrite_test.go`, because
# internal/posse's init.go imports the root package and Go refuses the cycle
# back) and cmd/posse calls `posse.WriteExecutable`, and the door is a
# PROCESS around `go test` rather than a seam in either of them — so the
# extension was these two lines and not two injectors, which is the whole
# point of ADR 0085 D2/D3 as amended.
#
# WHAT IS NOT DERIVED, and say it rather than imply it: this list. A package
# that starts planting executables tomorrow gets covered by nothing until
# somebody adds its line here, and the pin above cannot notice — its floors
# are a per-directory FILE count, which is a different claim. ranger-base-s64a5
# is the bead for deriving the arms from the census instead of listing them.
#
# RUN=<regex> is the form a bead types. A bead that adds a planted fixture
# checks only its own tests, which takes seconds instead of five arms; `-v`
# comes with it, because `go test -run` over a name that is not in the build
# exits 0 and prints `ok` — so a filter naming an arm 2 test prints `ok` over
# arms 1 and 3 having selected nothing, and the `=== RUN` lines are how a seat
# tells its test ran from its test passing.
#
# AND IT QUEUES WHEN UNFILTERED, like `make test`: five arms, five suite
# slots in sequence (scripts/suite-lock.sh). Arm 1 is spelled
# `./internal/posse/...` and not `./internal/posse` for that reason alone —
# the package has no subpackages, so the two select the same one arm, and a
# package-tree pattern is what suite_lock_wanted queues. The named-package
# form is deliberately unqueued there, for the arm 1 run a person does while
# thinking, and reversing that is the architect's call and not a line added
# here. `./cmd/posse/...` and `./internal/treepins/...` are spelled that way
# for the same reason and neither has subpackages either, so all five select
# exactly one package each (`go list` says so). internal/treepins would queue
# under its bare name as well — suite-lock.sh carries a measured exemption
# naming that one package — and cmd/posse would not, so `/...` is the one
# spelling that queues every arm here without reading each package's
# exemption status. A `RUN=` filter returns from that rule before it is
# reached and takes no slot, which is what makes the filtered form seconds
# rather than a wait.
#
# NOT a prerequisite of `tree-check` or `make test`, and not in CI: D adds up
# to 2.5s once per planted file, the full run is priced under
# ranger-base-kiwvn, and whether CI should buy it is the operator's call
# because it costs runner time. The two arms below the internal/posse ones
# are priced: MEASURED 2026-11-11 on this box with a warm build cache at a
# loadavg of 5-15, cmd/posse 674.8s doored against 103.5s undoored (6.5x,
# 231 cold execs held) and internal/treepins 1581.8s against 131.8s (12.0x,
# 608 held), both GREEN. THE COST IS ADDITIVE AND BARELY OVERLAPPED, which
# is the useful part: each arm's doored wall is its undoored wall plus D once
# per cold exec, within 3% and 5% respectively, so an arm can be priced from
# its cold-exec count before the box is spent on it.
#
# THE ARM LIST IS DERIVED, not remembered (ranger-base-s64a5). A package whose
# tests can flake on darwin's cold first exec is a package that PLANTS an
# executable, which is a package with a WriteExecutable call site — the one
# executable writer in this tree, which `make execwrite-check` holds
# separately. Those two sets have to be equal, and until s64a5 nothing
# compared them: execwrite-check's floors are a per-directory .go FILE count,
# a different claim satisfied by a package nobody injects into, and this block
# stated the coupling in prose alone. internal/treepins' census does it now
# (coldexecarms_qa_test.go, `make corpus-check`), both ways and with the arm
# held to running inside the supervisor, so an arm added or lost is a red and
# not a reading. A planting package whose arm is another bead's work is
# registered there by name, with that bead, and the register's own partner
# reds the moment a row stops being true.
#
# THE COUNTS NEED NO FILE, and that is the supervisor's second gift. Under the
# content-rewrite door the report was a TEST BINARY's stderr, and `go test`
# without -v shows that only when the package FAILS: MEASURED 2026-11-10 over
# six arms (ranger-base-kiwvn), the install line and the count were in every
# red arm's log and in none of the green ones — so D5's "the gap is a number
# and not a silence" held only in the one state nobody needs a coverage number
# in, and kiwvn's answer was a file each arm appended to and the recipe printed
# back. The supervisor needs none of that: it counts in its OWN process, the
# PARENT of `go test`, so its report reaches this recipe's stderr red or green,
# and a run that delayed nothing exits 3 instead of printing a zero nobody
# reads (cmd/coldexec/door_linux.go, doc.go).
#
# AND EVERY ARM CARRIES `-timeout 60m`, NOT the 25m the same packages get
# under `make test` — the one number here that is not the undoored run's
# (ranger-base-in8dr). `go test -timeout` bounds the TEST BINARY's own wall
# and this door adds 2.5s to that wall per planted file: MEASURED 2026-11-11,
# the internal/treepins arm holds 608 cold first execs, 1520s of injected
# delay on its own, and at 25m it died on `panic: test timed out after 25m0s`
# at 1502s, 573 execs in, with tests still parked in t.Parallel. That red is
# neither ADR 0085's class nor
# the splitting advice scripts/test-times.sh prints over a slow package: the
# package did not grow, the door charged it. 60m is that measurement with
# room for a loaded box, and what it costs is that a real hang under the door
# takes an hour to surface — the price of not reading the door's own cost as
# a hang. It is a LITERAL on all five lines and not a variable because the
# suite's timeout floor is pinned by READING THESE ARGV
# (internal/treepins/suitetimeout_qa_test.go, arm 2), and a `-timeout` whose
# value is a make variable is one that pin cannot parse — correctly, since it
# cannot tell 60m from 6m.
#
# AND IT READS THE ROOM BEFORE IT SPENDS THAT HOUR, because a box the arms do
# not fit in reports the box and not the class (ranger-base-w5z7u). MEASURED
# 2026-11-11, the five arms back to back from a seat with TMPDIR unset: the
# suite red with `disk quota exceeded` — on the TESTS, so what the seat read
# was a hundred unrelated red names (112 of them in the cmd/posse arm alone)
# and no statement about the class. That arm held 34 cold first execs against
# the 231 the same arm holds with room, because its tests died before they
# could plant: the door's own number went with them, which is ADR 0085 D5's
# case exactly — a run that is not covered and does not say so.
#
# THE NUMBER THAT BINDS IS A QUOTA AND NOT FREE SPACE. /tmp here is a 14G
# tmpfs mounted `usrquota`; the quota is per UID and every seat runs as the
# same user, so it is ONE BOX-WIDE budget concurrent suites spend together
# while `df` reports a device with room throughout (ranger-base-akk9f, which
# left the usage/limit reading out because there is no `quota` binary here).
# There does not need to be one: `quotactl_fd(2)` answers Q_GETQUOTA for the
# caller's own uid unprivileged, and tmpfs implements it. MEASURED the same
# day, uid 1001 on /tmp: an 11130 MB limit, 8888 MB used, 2242 MB of the share
# left, against 5026 MB free on the device. `-min-temp-mb` reads the smaller
# of the two and REFUSES below it — exit 2, the same refusal the door already
# gives a kernel it cannot cover — in milliseconds instead of at the end of an
# hour, with the binding number on the screen (cmd/coldexec/room_linux.go).
#
# WHAT HELD THE ROOM WAS NOT THE ARMS, and the honest statement of it is that
# a seat cannot tell. MEASURED 2026-11-11 at 08:46: 428 `/tmp/posse-testhome-*`
# trees, 5.26 GB of it in THREE of them, and 2242 MB of the share left. At
# 09:00, with this seat writing nothing to /tmp: one such tree, and 7425 MB
# left. Whether those three were live sibling suites or residue is exactly
# what nobody at a seat can decide — which is why the door READS the share
# rather than assuming one, and why clearing anything there stays the
# operator's call (scripts/test-times.sh says the same). What the arms can
# answer for is their OWN residue: internal/posse's TestMain removes its home
# after m.Run(), so a run that COMPLETES cleans up and a run killed by a
# timeout, a panic or a signal does not.
#
# SO EACH ARM TAKES ITS OWN TEMP DIRECTORY AND DROPS IT. $(COLDEXEC_TMP)
# mkdirs one under $$TMPDIR — under /tmp when that is unset, which is the
# point: a TMPDIR under /tmp costs nothing, and one anywhere else buys room
# and COSTS A CLASS (MEASURED 2026-11-11: pins whose premise is that their
# fixture lies inside a granted root red, because a bare /tmp is in every
# rendered seatbelt; and surfaces that abbreviate $$HOME to ~ red when TMPDIR
# is under $$HOME — ranger-base-akk9f, and four of those pins re-measured
# under this bead on a /var/tmp that is in neither; ranger-base-u8xk4 holds
# the defect). A seat that has already moved
# its TMPDIR keeps it: the arm nests inside it rather than overriding it. The
# trap clears that directory on the way out however the arm ends, so a killed
# arm answers for its own residue even though TestMain no longer can — and
# test-times.sh's DISK line reads that same directory, because it reads
# $$TMPDIR.
COLDEXEC_DELAY ?= 2.5s
COLDEXEC_RUN   := $(if $(RUN),-run '$(RUN)' -v,)

# The floor under the room: the measured peak of the largest arm, times a
# margin for the sibling suites that spend the same box-wide budget.
#
# MEASURED 2026-11-11 on this box (linux 7.2.15 x86_64, go1.27.3, D=2.5s),
# every arm run doored with a PRIVATE TMPDIR on a quota-free filesystem and
# that directory sampled with `du -sk` every 15s, so the number is the ARM's
# footprint and not the box's: arm 1 58 MB, arm 2 27 MB, arm 3 44 MB,
# cmd/posse 381 MB, internal/treepins 61 MB — all five with ZERO quota or
# space errors, against the 122 and 15 the last two produced on /tmp the same
# day. The largest is cmd/posse, whose tests copy the working tree per test,
# and NOT an internal/posse arm: those three share one test home. 2048 is
# 5.4x that 381 MB.
#
# A slightly smaller multiple than scripts/test-times.sh's DISK_FLOOR_MB
# (903 MB measured, 5120 set, 5.7x), and deliberately: that floor's margin
# covers a regrown go build cache as well as concurrent suites, and this one
# does not have to — GOCACHE here is ~/.cache/go-build, on /home, which has
# no quota and 888 GB. What is left is the concurrency, which is a claim
# about a shared box and not a measurement. Hence one number in one place,
# overridable. docs/notes.d/ranger-base-w5z7u.md carries the full readings.
COLDEXEC_TMP_FLOOR_MB ?= 2048

# The per-run temp directory: NESTED under $TMPDIR, never replacing it, and
# cleared however the arm ends.
COLDEXEC_TMP   := T=$$(mktemp -d "$${TMPDIR:-/tmp}/posse-coldexec.XXXXXX") && trap 'rm -rf "$$T"' EXIT INT TERM && TMPDIR=$$T
# ...and the refusal, which a RUN= filter drops for the same reason it takes no
# suite slot: the floor is what a whole arm needs, and a filtered run is a
# handful of tests and seconds. Keeping it there would refuse the one form a
# bead types all day on a box that is short — a false refusal, and the fastest
# way to teach a seat to pass -min-temp-mb 0.
COLDEXEC_ROOM  := $(if $(RUN),,-min-temp-mb $(COLDEXEC_TMP_FLOOR_MB))

COLDEXEC_BIN   := bin/coldexec

$(COLDEXEC_BIN): $(wildcard cmd/coldexec/*.go)
	$(GOBIN) build -o $@ ./cmd/coldexec

coldexec-check: $(COLDEXEC_BIN)
	$(COLDEXEC_TMP) POSSE_COLD_EXEC_DELAY='$(COLDEXEC_DELAY)' ./$(COLDEXEC_BIN) $(COLDEXEC_ROOM) -- scripts/test-times.sh $(GOBIN) test ./internal/posse/... -timeout 60m -count=1 $(COLDEXEC_RUN)
	$(COLDEXEC_TMP) POSSE_COLD_EXEC_DELAY='$(COLDEXEC_DELAY)' ./$(COLDEXEC_BIN) $(COLDEXEC_ROOM) -- scripts/test-times.sh $(GOBIN) test -tags posse_arm2 ./internal/posse -timeout 60m -count=1 $(COLDEXEC_RUN)
	$(COLDEXEC_TMP) POSSE_COLD_EXEC_DELAY='$(COLDEXEC_DELAY)' ./$(COLDEXEC_BIN) $(COLDEXEC_ROOM) -- scripts/test-times.sh $(GOBIN) test -tags posse_arm3 ./internal/posse -timeout 60m -count=1 $(COLDEXEC_RUN)
	$(COLDEXEC_TMP) POSSE_COLD_EXEC_DELAY='$(COLDEXEC_DELAY)' ./$(COLDEXEC_BIN) $(COLDEXEC_ROOM) -- scripts/test-times.sh $(GOBIN) test ./cmd/posse/... -timeout 60m -count=1 $(COLDEXEC_RUN)
	$(COLDEXEC_TMP) POSSE_COLD_EXEC_DELAY='$(COLDEXEC_DELAY)' ./$(COLDEXEC_BIN) $(COLDEXEC_ROOM) -- scripts/test-times.sh $(GOBIN) test ./internal/treepins/... -timeout 60m -count=1 $(COLDEXEC_RUN)

# THE OFF-/tmp DOOR (ranger-base-m33n5, from ranger-base-shf97). It runs
# internal/posse's three arms with $TMPDIR pointed at a fresh directory
# OUTSIDE `/tmp`, which is the whole of it: the class is "a test whose verdict
# turns on where the box puts its temp files", and that is decidable by
# RUNNING the test with the temp root moved.
#
# THE CLASS, which is ranger-base-jhmm7's. BwrapArgs judges every write grant
# against the per-seat wall root composed from $HOME and REFUSES a grant that
# contains it (bwrapRefuseWallRootGrant, ADR 0100 D1/D2(a)); a blanket temp
# grant contains any fixture home cut under the temp root, and the refusal
# stands down only where the home is under `/tmp` (bwrapWallRoot). So a
# fixture home from a bare `t.TempDir()` is green wherever `t.TempDir()`
# happens to land under `/tmp` — this box, and ci.yml's ubuntu legs — and red
# where it does not: darwin, where it is `/var/folders/…`, and any linux seat
# whose TMPDIR points elsewhere. The class has had five fixes
# (ranger-base-shf97's count) and every one of them was found by reading a
# macos arm-1 log; the sixth, ranger-base-mlw6q, was found by this door.
#
# WHY A RUN AND NOT A SCAN, and this is MEASURED rather than argued
# (ranger-base-shf97, 2026-11-22, linux 7.2.15, go1.27.3, at 648a32d6).
# internal/treepins/bwraphomestanddown_qa_test.go states the rule over the
# render a TEST writes, and its own head comment says what it cannot see: a
# render reached through a METHOD, because a receiver's type cannot be
# resolved from source alone and source is what has to be read (the package is
# three build-tag arms). Every widening that could reach those was tried and
# priced, and the best of them flagged 2 of arm 1's 4 live members at a cost of
# 15 false reads. This run found 4 of 4 and cost none false, because the
# discriminator IS the temp root: no call graph, no method-edge guess, and no
# model of which grants reach the home. docs/notes.d/ranger-base-m33n5.md
# carries the table and the prices.
#
# THE ARMS ARE internal/posse's THREE, and that is the pin's corpus and not a
# judgement: the rule above is stated over every `internal/posse/*_test.go`,
# the posse_arm2 and posse_arm3 files included, and one `parser.ParseFile`
# scan reads all three where a BUILD reads one. WHAT IS NOT DERIVED, and say
# it rather than imply it: this list. A package that starts rendering a wall
# from a fixture home tomorrow is covered by nothing until somebody adds its
# line here, exactly as the coldexec arm list above is not derived either.
#
# `-count=1`, AND THE REASON IS NOT THE ONE IT LOOKS LIKE. The failure this
# venue has to not have is a cached PASS from the run with the other temp
# root: green having measured nothing, which is what ADR 0097 D5 refuses ("an
# abstention is never a pass"). go's cache already refuses it — MEASURED
# 2026-11-22, go1.27.3, on
# TestQAWallSeedProjectConfigCensusOfWhatThePrepCreates: `ok` then `ok
# (cached)` under this box's TMPDIR, and then a RE-RUN and a FAIL under a
# `/var/tmp` root with no `-count=1` anywhere, because the test reads TMPDIR
# through `t.TempDir` and the cache records that read. So `-count=1` is not
# what makes the door sound; it is what keeps the door from DEPENDING on that,
# since cache key behaviour is a property of the toolchain and not of this
# tree.
#
# THE ROOT IS `/var/tmp`, for wallUngrantedDir's reason and checked the way
# that helper checks its own: it is granted by nothing on either host, because
# `/tmp` and `/private/tmp` are different directories and darwin's `/var/tmp`
# resolves under `/private/var`. A box that symlinked it into `/tmp` would
# hand this door the shape the class is invisible in, so the prelude reads the
# RESOLVED path and REFUSES (exit 2) rather than running. The resolved path is
# also what is exported: the raw/resolved split is part of this class, so a
# venue that handed the arms an unresolved spelling would plant fixtures at
# one spelling and have the render answer at the other.
#
# A ROOT IT CANNOT CREATE IS ALSO A REFUSAL AND NEVER A PASS. Inside a seat's
# own bwrap wall `/var/tmp` is read-only (wallUngrantedDir's comment carries
# that reading), so a caged seat cannot be this venue at all; it says so and
# exits 2. TMPDIR_CHECK_ROOT is the override, for a seat that can write
# somewhere else outside every blanket grant.
#
# RUN=<regex> is the form a bead types, and `-v` comes with it for
# coldexec-check's measured reason: `go test -run` over a name that is not in
# the build exits 0 and prints `ok`, so a filter naming an arm 2 test prints
# `ok` over arms 1 and 3 having selected nothing. A filter takes no suite slot
# (suite_lock_wanted returns on `-run` before it reads the package), which is
# what makes the filtered form seconds rather than a wait.
#
# AND IT QUEUES WHEN UNFILTERED, like `make test`: three arms, three suite
# slots in sequence. Arm 1 is spelled `./internal/posse/...` and not
# `./internal/posse` for coldexec-check's reason — the package has no
# subpackages so the two select the same arm, and only a package-tree pattern
# is queued; the two tagged arms queue under the `-tags posse_arm*` rule.
#
# A PREREQUISITE OF NOTHING, BY RULING — ADR 0098 D5.1 (ranger-base-o065a).
# Neither `tree-check` nor `make test`: it allows 0s on both, and stays a door
# a seat TYPES, like `make coldexec-check` (ADR 0085 D6), which is what
# AGENTS.md names it for. Priced and rejected there: +527s on a tree-check
# line that reads 83-92s warm is 6.7x; the same 527s on `make test` is about
# +54% of its ~970s, and box-wide it is paid AGAIN in queue time by every seat
# waiting on the two slots — this venue's own 70s arm runs waited 809s and
# 694s for one (MEASURED 2026-11-22). A new ubuntu ci.yml leg buys a
# linux-readable log of a red that is already caught and already filed, so no
# runner-cost ASK was filed for it either.
#
# AND A SEAT MUST TYPE IT IN TWO CASES, both named by what the change TOUCHES
# rather than by a filter (D5.2). UNFILTERED, when the change alters WHERE a
# wall rule stands down or what it refuses — the predicates over
# `bwrapTmpMount` and the wall root in `internal/posse/bwrap.go`, and anything
# new of that shape. That is how most of the class's members arrived:
# ranger-base-5f5kb's refusal made a batch of existing fixtures
# venue-dependent in ONE landing, with no test file changed at all. FILTERED
# (`RUN=`), when the change writes or edits a test whose fixture `$HOME`
# drives a render, unless that home comes from `wallUngrantedDir` or
# `wallStandDownDir` (`internal/posse/wall_helpers_test.go`), which are placed
# on purpose.
#
# AFTER LANDING THE VENUE OF RECORD IS ci.yml's macos ARM LEGS, deliberately
# (D5.3). darwin's `t.TempDir()` is under `/var/folders/…`, so those jobs ARE
# this venue on every push to main, and a red there already files ONE bead
# through ci-watch (`internal/posse/ciwatch.go`) with the landings in the
# window. What the ruling costs, said plainly: a member falling under neither
# case above lands, reds macos arm 1, and comes back as a bead — the cost of
# every member so far, except that the bead is filed by a machine now and the
# seat that caused it is told which door to type.
#
# THE RE-RULING TRIGGER IS TWO (D5.4). Counting starts once arm 1 is green in
# this venue, that is once ranger-base-shf97's and ranger-base-mlw6q's fixes
# are both on main — they are, at 4e344271 and b4c79b80, though nothing has
# re-run arm 1 unfiltered since, so this line does not claim the reading.
# Then count the escapes: any ci-watch bead whose fix is a fixture moved off a
# bare temp home. TWO within 30 days re-opens the ruling toward arm 1 ALONE as
# a `make test` prerequisite, at the 293s below — the whole live yield measured
# so far, and the cheapest pre-land option that still finds the class.
#
# THE PRICE. MEASURED 2026-11-22 (linux 7.2.15 x86_64, go1.27.3, 16 cores,
# warm build cache, at 144605f2, one-minute load 10.3-16.4 with one suite slot
# held by a sibling seat throughout), each arm through scripts/test-times.sh
# with TMPDIR at a fresh `/var/tmp` root:
#
#     arm                                  go test   wall   verdict
#     1  ./internal/posse/...               292.0s   293s   RED: 4 members
#     2  -tags posse_arm2 ./internal/posse   70.5s    76s   green
#     3  -tags posse_arm3 ./internal/posse  127.0s   158s   green (25s queued)
#                                          -------   ----
#                                           489.5s   527s
#
# ARMS 2 AND 3 WERE UNMEASURED UNDER THIS VENUE BEFORE ranger-base-m33n5 and
# are GREEN, so the whole live yield is in arm 1 and the whole cost is 527s.
# ranger-base-shf97's 263.0s for arm 1 is this 292.0s at a lower load, which
# is what every wall reading in this file says about which variable tracks.
# The filtered form over the four members is 9.8s and takes no slot.
TMPDIR_CHECK_ROOT ?= /var/tmp

# The per-arm temp root: fresh each time, so no arm inherits another's
# fixtures, and cleared however the arm ends. `${T:?}` guards the removal for
# AGENTS.md's reason — the `:?` is what says the path cannot be empty, and it
# is also what makes the line safe to read.
TMPDIR_CHECK_TMP := T=$$(mktemp -d '$(TMPDIR_CHECK_ROOT)/posse-tmpdir-check.XXXXXX') || { echo 'tmpdir-check: cannot create a fixture root under $(TMPDIR_CHECK_ROOT) — inside the bwrap wall of a caged seat that directory is read-only, so this seat cannot be the venue. Point TMPDIR_CHECK_ROOT at a writable directory outside /tmp.' >&2; exit 2; }; trap 'rm -rf -- "$${T:?}"' EXIT INT TERM; R=$$(cd "$$T" && pwd -P) && case "$$R" in /tmp/* | /private/tmp/*) echo "tmpdir-check: $(TMPDIR_CHECK_ROOT) resolves to $$R, which is inside a blanket temp grant — this venue would run the exact shape the class is invisible in. Point TMPDIR_CHECK_ROOT outside /tmp and /private/tmp." >&2; exit 2;; esac && TMPDIR=$$R

TMPDIR_CHECK_RUN := $(if $(RUN),-run '$(RUN)' -v,)

tmpdir-check:
	$(TMPDIR_CHECK_TMP) scripts/test-times.sh $(GOBIN) test ./internal/posse/... -timeout 25m -count=1 $(TMPDIR_CHECK_RUN)
	$(TMPDIR_CHECK_TMP) scripts/test-times.sh $(GOBIN) test -tags posse_arm2 ./internal/posse -timeout 25m -count=1 $(TMPDIR_CHECK_RUN)
	$(TMPDIR_CHECK_TMP) scripts/test-times.sh $(GOBIN) test -tags posse_arm3 ./internal/posse -timeout 25m -count=1 $(TMPDIR_CHECK_RUN)

# Register the cockpit plugin with the running herdr (local dev link).
# The manifest runs ./bin/posse relative to the plugin root; that is a symlink
# to the *installed* binary, so the popup never runs an unpromoted build.
# plugin/bin/rhq is no longer written here (ranger-base-igup). It was kept on
# the claim that it was load-bearing — that a session recipe records the
# ABSOLUTE command it was launched with, and the fleet's dispatch --watch loop
# was recorded as `<repo>/plugin/bin/rhq dispatch --watch`, so dropping the link
# would break relaunching the loop that dispatches everything else. That claim
# was measured on 2026-08-27 and is false: the live loop's recipe, its pidfile
# and `ps` all name `<repo>/plugin/bin/posse dispatch --watch`, and
# autostart.sh's own default is $$here/bin/posse. No recipe on this box invokes
# the old spelling.
link-plugin:
	mkdir -p plugin/bin
	ln -sfn $(BINDIR)/posse plugin/bin/posse
	herdr plugin link $(CURDIR)/plugin

# Install every agent-detection override in etc/herdr/agent-detection into
# herdr and reload it in the running server. Each override exists because
# herdr's stock manifest reports a screen that is HOLDING THE KEYBOARD as
# idle — no rule matches and detection falls through to
# default_known_agent_idle_fallback — so a dispatched prompt is typed into
# that screen instead of the composer, silently:
#   codex.toml  the "Hooks need review" dialog and every codex modal sharing
#               its "esc to go back" footer          (rangerhq-7ia)
#   grok.toml   the startup splash: New worktree / Resume session menu,
#               changelog line, "Help improve Grok"  (rangerhq-37c)
# Local overrides shadow both the cached remote and the bundled manifest and
# survive `herdr update`; verify-detection warns when either moves past our
# fork point.
HERDR_DETECTION_DIR ?= $(HOME)/.config/herdr/agent-detection
HERDR_DETECTION_SRC := $(wildcard etc/herdr/agent-detection/*.toml)

install-detection:
	install -d $(HERDR_DETECTION_DIR)
	for f in $(HERDR_DETECTION_SRC); do install -m 0644 "$$f" $(HERDR_DETECTION_DIR)/; done
	herdr server reload-agent-manifests >/dev/null
	@for f in $(HERDR_DETECTION_SRC); do echo "installed: $(HERDR_DETECTION_DIR)/$$(basename $$f)"; done
	@scripts/verify-detection.sh --check-install

# Replays the fixtures against the manifests in THIS CHECKOUT, staged into a
# throwaway XDG_CONFIG_HOME (ranger-base-53w1) — so a committed detection change
# can fail here before anyone installs it. The install is reported, and only
# install-detection's own run (--check-install) fails on a mismatch.
verify-detection:
	scripts/verify-detection.sh

# The herdr-bob plugin's watcher had never run on this box: its start arm calls
# setsid(1), which is util-linux and absent on darwin, so it exited 127 and the
# pidfile recorded a dead subshell — and adopt_unclaimed, the only route that
# labels a Bob pane with NO prompt typed, therefore never fired once
# (ranger-base-mz8ud). Four darwin bugs, patched in
# etc/herdr/herdr-bob/darwin-portability.patch: setsid, `date -Is`,
# `stat -c %Y`, and `declare -A` on the bash 3.2 a stock darwin resolves.
#
# verify-herdr-bob proves the patch against COPIES of the installed checkout
# under a fake herdr, with a control arm on the pristine tree that must fail
# the same four ways, and a third arm on the installer's own roots — nothing in
# it reaches the live server. The copies are staged from the PINNED COMMIT, not
# from the working tree, because `cp -R` of an installed checkout stops being a
# control the day the patch is applied to it (and then hangs rather than fails).
# ~17s. NOT a prerequisite of `make test`: it needs the plugin installed, which
# is an instance fact.
verify-herdr-bob:
	scripts/verify-herdr-bob.sh

# install-herdr-bob writes to the LIVE herdr: --start hands the watcher a
# standing licence to label any unclaimed pane whose foreground process is
# Bob. Operator-gated, per persona; `scripts/herdr-bob-install.sh --check` is
# the read-only half and reports pin, patch state, the resolved roots and
# watcher state. --start exports the HERDR_PLUGIN_* roots herdr's own
# [[startup]] hook sets and prints them, because a --start without them starts
# the watcher on the FALLBACK roots, reading rules nobody proved, where the
# plugin's own `stop` cannot see it (ranger-base-mz8ud).
install-herdr-bob:
	scripts/herdr-bob-install.sh --apply
	scripts/herdr-bob-install.sh --start

# herdr-bob's shipped rules.json is the whole of that plugin's `blocked`
# reporting — Bob has no approval hook event, so a permission prompt can only
# be read off the pane. MEASURED 2026-10-03 (ranger-base-0sa5a): it matches
# none of Bob 2.0.5's three blocked screens, and it DOES match one of its idle
# ones, because the `/` command picker lists `/permissions - View and change
# this folder's trust level` and that satisfies trust_folder_prompt whole. The
# false positive is the serious half: a wrong `blocked` is acted on and stops
# every wait on the pane, while a missed one falls back to the hook's state.
#
# verify-herdr-bob-rules replays the six real captures in
# etc/herdr/agent-detection/upstream/bob through the plugin's OWN match_rules,
# lifted verbatim from the installed bin/bob-watch, and asserts which rule each
# lands on — with a control arm on the shipped file that must reproduce both
# upstream failures first, and a grep x locale arm. It also replays every rule
# ALONE, because the override orders the precisely-named rules first and an
# ordered matrix cannot see a property a rule ahead of it already matches, and
# it derives two screens the corpus has not got from two it has
# (ranger-base-b96nx). ~15s. NOT a prerequisite of `make test`: it needs the
# plugin installed, which is an instance fact.
verify-herdr-bob-rules:
	scripts/verify-herdr-bob-rules.sh

# install-herdr-bob-rules writes etc/herdr/herdr-bob/rules.json into the LIVE
# herdr plugin config dir, which is the server every dispatched seat runs in.
# Operator-gated, per persona (ranger-base-knikn carries the ask). It runs the
# verify first and refuses on red — an unproved rules file is not installable.
# `scripts/herdr-bob-rules.sh --check` is the read-only half; it also reports
# whether what is installed is a HAND-EDIT, which on this box it was.
install-herdr-bob-rules:
	scripts/herdr-bob-rules.sh --install

# The promote gate for the session-meta prune guard (rangerhq-m15): plants
# ghost metas in a scratch RHQ_HOME and lists them against the LIVE herdr,
# which is only ever read. Pass RHQ=<path> to test a candidate before it is
# promoted; the default is whatever PATH resolves, i.e. the fleet's binary.
# (POSSE= was RHQ= before the command rename, rangerhq-tyay.)
POSSE ?= $(shell command -v posse)

verify-prune-guard:
	scripts/verify-prune-guard.sh $(POSSE)

# herdr workspace-id recycling (rangerhq-6bg7 / rangerhq-6bbz). Scratch
# --session server only; the fleet default server is snapshotted, never
# aimed at. Allocator is max(live)+1 recomputed at every process start.
verify-id-recycle:
	scripts/verify-id-recycle.sh

# Does a process survive closing the workspace its own pane is in?
# (ranger-base-hslbb, the question `posse relaunch --no-land` turns on when it
# is typed inside the session it names.) Scratch HOME plus a scratch
# --session, so it runs from inside a caged seat and the fleet is never
# addressed. Prints SELF=/DETACHED=/SETSID=; measured died/died/survived.
verify-self-close:
	scripts/verify-self-close.sh

# The governance surface's honesty when the loop it monitors is dead
# (rangerhq-mgvx, on rangerhq-81y0's surface). Scratch --session herdr and a
# scratch RHQ_HOME on both sides; kills its own watch loop with -9 and asserts
# that `posse status` raises G7 and exits non-zero, that the cockpit HEADER
# says it, that a stale pidfile naming a live pid cannot suppress it, and that
# the pulse — and only the pulse — dies with the loop. The control arm (loop
# alive, surface clear) is what makes the rest a probe.
verify-govern-honesty:
	scripts/verify-govern-honesty.sh $(POSSE)

# ------------------------------------------------------- live-box detective
#
# SEVEN of the targets below assert THIS MACHINE rather than this checkout,
# and until ranger-base-51z8j nothing ran any of them. Not all of them do:
# verify-bd-argv-gate reads the gate SOURCE in this tree, and verify-pid-deny-
# set defaults to HOME_DIR=examples, i.e. this repo's own seed PIDs. Both are
# tree checks standing in live-box company, and scripts/verify-box.sh says so
# in its EXCLUDED table rather than leaving a reader to guess. Measured
# 2026-09-06, before verify-box and verify-box-self-test existed: of the 21
# verify-* targets there were then, four are prerequisites of `test` above
# and so run in CI, two more have their SCRIPT run by a target a person types
# (verify-gate-freshness.sh --warn at the end of `install`,
# verify-detection.sh --check-install at the end of `install-detection`), and
# the remaining fifteen executed only when a person typed them. No aggregate
# target listed one as a prerequisite, no workflow named one, no LaunchAgent
# ran one. That is how the codex cask moved on 2026-09-05 and nobody learned
# for a day (ranger-base-k4lza): the only thing that would have said so was a
# command nobody ran, and the QA tests that DO execute these scripts run them
# against scratch HOME and stub PATH fixtures, so they pin the logic and never
# ask this box anything.
#
# `verify-box` is the aggregate that was missing. It runs the live-box checks,
# does NOT stop at the first red, and separates the three verdicts each of
# those scripts already defines: 0 ok, 1 finding, 2 nothing measured. The last
# is why this is not a `for` loop over `&&` — a runner with no codex answers 2
# correctly, and an aggregate that scores that green is the same silence one
# level up. All-2 exits 2 and says NOTHING MEASURED.
#
# IT IS THE BODY OF A CONTROL AND NOT ITS SCHEDULE, and CI cannot be its home:
# a GitHub runner has none of these things installed and would answer 2 to all
# of them. An on-box schedule is a launchd install and where a finding
# SURFACES is one decision for all of them, so both are the operator's and
# both are asked on ranger-base-51z8j. Until one is answered this is still a
# command a person types — what it fixes today is that it is ONE command.
#
# The roster and the reasoned exclusions both live in the script, and
# boxcheck_qa_test.go fails on a verify-* target that is in neither: a roster
# that can fall behind the Makefile in silence is the defect this target
# exists for, one level up. 43s measured here, read-only, no go build, no
# suite, and it takes no lock so it neither queues behind nor blocks one.
verify-box:
	scripts/verify-box.sh

# Prove the aggregate can still fail (ranger-base-51z8j). Ten arms against
# scratch roster entries with known exit statuses, each with a control that
# must come out the other way: a red in the MIDDLE does not eat the checks
# after it, all-2 is NOTHING MEASURED rather than a pass, a pass elsewhere
# does not launder a finding, an unexpected status is ERROR rather than a
# verdict, and a missing or non-executable script is ERROR rather than
# silence. It re-execs verify-box.sh with a substituted roster, so the arms
# drive the same runner the box run does. ~1s, no suite.
verify-box-self-test:
	@scripts/verify-box.sh --self-test

# The grok version pin (rangerhq-y7jr). grok ships `[cli] auto_update = true`
# and a leader process that downloads a new binary and relaunches itself
# mid-life, so the fleet runtime can roll forward with no review — retiring
# version-verified findings (the 1.0.5 consent-record no-handler defense,
# void from 1.0.52 per ranger-base-g4294; CLI --permission-mode beats config
# permission_mode) that fleet safety rests
# on. etc/grok/version-pin.toml is the declaration; this asserts the live
# ~/.grok/config.toml still matches it, and prints the security re-audit list
# when upstream stable moves past the pin. Lifting the pin is the operator's.
verify-grok-pin:
	scripts/verify-grok-pin.sh

# The codex version pin (ranger-base-poj5). codex has NO version-ceiling
# config key at all — required_maximum_version, maximum_version and
# auto_update appear zero times in the binary against a positive control — so
# unlike grok there is nothing to set that refuses to START. The pin is the
# Homebrew cask (`brew pin --cask codex`, which also blocks codex's own
# updater, since on a brew install its update action IS `brew upgrade --cask
# codex`), plus `check_for_update_on_startup = false` to stop the startup menu
# whose default option is "1. Update now", plus an asserted rollback target: a
# cask keeps exactly one version and `brew cleanup` takes the old one, where
# grok keeps every build in ~/.grok/downloads/. etc/codex/version-pin.toml is
# the declaration; this asserts the live box still matches it and prints the
# re-audit list when the tap moves. Lifting the pin is the operator's.
verify-codex-pin:
	scripts/verify-codex-pin.sh

# The skills_verified: clock (ranger-base-f5jbs, put on the clock by
# ranger-base-gf0ln). The two pins above assert a CLI's VERSION against its own
# declaration file; this asserts the same box against a different declaration
# -- the version each launch profile says its live skill discovery was MEASURED
# on (ADR 0007 section 6c's `skills_verified:`). `posse runtime drift` walks
# every profile this box has, built-ins and runtimes/*.yaml alike, and compares
# that against what the CLI installed HERE answers to --version now.
#
# WHY IT NEEDED A TARGET AT ALL. skillsVerifiedDrift has said the right
# sentence since section 6c landed and said it to nobody on a clock: its other
# two readers are DISPLAY -- a launch's Realized detail and `posse runtime
# check` -- and both exit 0 over a drift, correctly, because section 6c reports
# and never refuses a launch. So when bob updated itself 2.0.5 -> 2.0.7 the
# tree found out from an mtime a pulse happened to read (ranger-base-lf6it) and
# not from the detector that was already right and already installed. It covers
# bob, codex and grok on one mechanism rather than bob alone.
#
# THE SUBJECT IS THE INSTALLED BINARY, which is what makes this a live-box
# check and not a tree one: the fact is which version of each CLI is on THIS
# machine, against the version posse measured. It is on the
# scripts/verify-box.sh roster, where it is the one row whose program is a
# binary rather than a script in this checkout -- so the installed posse being
# older than the `drift` verb is itself a finding there (exit 1, the usage
# line), and `make install` is the repair.
#
# The recipe is the BARE COMMAND and not `$(POSSE) runtime drift`: verify-box's
# runner evals a roster command in a shell, where `$(POSSE)` would be command
# substitution -- the same trap that keeps verify-nodb-defer's two-line recipe
# off the roster. A bare name resolves on PATH, which the schedule's plist
# populates for exactly these rows.
#
# Read-only, and it spends NO TURN: it reads each profile's yaml and asks each
# CLI for --version. It starts nothing it has to kill and remediates nothing --
# a finding prints the re-measurement to run, and that probe (RHQ_PARITY_LIVE=1)
# does spend a real turn, so it stays the operator's per-run call.
# Exit 1 = a drift, or a profile posse cannot read at all. Exit 2 = no profile
# here both declares a skills_verified: and has a CLI that answers --version,
# i.e. nothing measured, which is not a pass.
verify-skills-drift:
	posse runtime drift

# ADR 0019 "path 3": a credential file in the Claude Code config directory
# (ranger-base-zzc, escaped as ranger-base-m6cm). The operator deleted the file
# on 2026-08-26 03:40; a new one was created at 11:47:07 the same day and
# nothing noticed for two days. Deleting a file whose defining property is that
# it regenerates is not a control — this is. Read-only: it prints metadata, never
# content, and never deletes (that is the operator's, as it was on ranger-base-66y).
# Exit 1 = a file is there. Exit 2 = no config dir present, i.e. nothing measured.
# Runbook: docs/runbooks/credential-rotation.md.
verify-credential-paths:
	scripts/verify-credential-paths.sh

# The policy-tier drop-in staleness control (ranger-base-lle18).
# `etc/claude/managed-settings.d/*.json` here is SOURCE; the files that pin this
# box are the root-owned copies the operator installs by hand, per change, and
# nothing compared the two. ranger-base-888fv dropped the GIT_EXTERNAL_DIFF row
# from both in-repo ends on 2026-09-06 and left the installed copy, reading
# ranger-base-sn0w8 as "an empty row is a no-op at that tier"; sn0w8 measured
# that policy-tier "" does not OVERRIDE a name the process env already carries,
# which is not the same fact. The row kept exporting GIT_EXTERNAL_DIFF= into
# every seat for five days and bare `git diff` died `cannot run :` in all of
# them. Three classes: STALE, MISSING, and EXTRA (a `*-posse-*.json` HEAD no
# longer ships, still in force). Reference is the MAIN checkout's HEAD, for
# verify-gate-freshness's reason. Read-only: it installs nothing, removes
# nothing and never runs sudo — a finding prints the line for the operator.
# Exit 1 = drift. Exit 2 = no policy dir on this box, i.e. nothing measured.
verify-policy-pins:
	scripts/verify-policy-pins.sh

# The L3 hook staleness control (ranger-base-8zki). Hook bodies are compiled
# into the binary, so every hook on the box is a COPY; only `gates
# install-hooks` and a session create re-render one, and sessions land in
# worktrees whose COMMON hooks dir is the posse checkout's. Any OTHER hooked
# repo — an instance's private beads repos, which never hold a session — is
# re-rendered by nothing at all, and one such pair ran a hook three days behind
# the binary: still refusing, but prescribing the bare two-dot `git diff`, which
# is blind to another persona's staged edit and is precisely what
# ranger-base-erba landed b291784 to remove. Per configured repo: identity
# against a fresh render from the binary on PATH (with the visibility stamp
# normalized on both sides), the stamp against config beads_visibility:, and
# both behavior arms — unqualified refused, path-limited allowed. Read-only;
# a finding prints the install-hooks line for the operator to type.
# Exit 1 = drift. Exit 2 = no configured repo present, i.e. nothing measured.
verify-hook-freshness:
	scripts/verify-hook-freshness.sh

# The bd version pin (rangerhq-f49). bd 0.49.1 auto-spawns a per-repo daemon on
# any call and that daemon outlives the binary it was exec'd from: `brew upgrade
# beads` deleted /opt/homebrew/bin/bd underneath one on 08-16, and the rollback
# that day was verified at the COMMAND layer only — `bd version`, `bd ready`,
# `dispatch --dry-run`, all green — so the orphan ran on for 12d21h and then
# degraded every bd write on the box for ~40 minutes on 08-26. This asserts the
# pin at BOTH layers: version, `command -v bd`, homebrew's keg unlinked-or-
# pinned, and every live `bd daemon` running the pinned binary and younger than
# it. etc/bd/version-pin.toml is the declaration. Read-only — it kills nothing
# (`Bash(bd daemon:*)` is denied fleet-wide); remediation is the operator's.
verify-bd-pin:
	scripts/verify-bd-pin.sh

# A known DEFECT of the pinned bd, re-measured rather than remembered
# (ranger-base-bwp7h). On a store configured `no-db: true`, `bd defer <id>
# --until <date>` sets the status to "deferred", prints `* Deferred <id>` and
# writes NO date — the value is accepted, reported as success and dropped, and
# `bd update --defer` does the same. posse's readers key a park on the DATE and
# never on the status string (beads.go BdIssue.DeferUntil, govern.go's G3 arm,
# interrupted.go deferredNow), and bd itself re-surfaces a past-dated park in
# neither store class, so dateless means indefinite: silent on the day it was
# meant to come back, and silent after.
#
# Two arms. A re-runs the defect against a throwaway no-db store and exits 1 if
# it is GONE — the pin moved, or something that is not the pinned binary is
# answering as `bd`, and every hand-written date and the note about it can be
# retired. B reads the stores named on the command line (or
# POSSE_NODB_STORES=<colon-separated>) and fails on a dateless park in a no-db
# store, while merely REPORTING one in a store with a database, where
# `bd defer` with no `--until` is the icebox and means what it says. It names
# no store itself: the ones on this box are private and this repo is stamped
# public. With no store named, arm B exits 2 and says that finding nothing over
# zero stores is not a pass.
#
# NOT in `make test` and not a gate: arm A spends a `bd defer` and arm B needs
# a path only the operator can supply. Read-only outside its own temp dir, ~1s.
# docs/notes.d/ranger-base-bwp7h.md has the measurements.
# The stores come from the ENVIRONMENT and not from a make variable, so that
# one spelling works for both doors: POSSE_NODB_STORES is colon-separated and
# the script reads it itself, while a hand run takes paths as arguments —
# `scripts/verify-nodb-defer.py <repo-or-.beads-dir> ...`.
# With none set the door runs arm A ALONE (`--arm-a-only`), and says so in its
# own output. Without that it was exit 2 every time it was typed, because
# nothing in a public repo can name a private store and nothing here sets the
# variable — a door that cannot go green is read as breakage by the next seat
# (ranger-base-bwp7h, 2026-10-04). The flag is refused if a store IS named, so
# it can never be the reason one was skipped; arm B's zero-stores rule is
# untouched.
verify-nodb-defer:
	@scripts/verify-nodb-defer.py --self-test
	scripts/verify-nodb-defer.py $(if $(POSSE_NODB_STORES),,--arm-a-only)

# The ROSTERED half of the door above (ranger-base-d1hax): arm A alone, which
# is the half that asserts THIS MACHINE. It builds a throwaway `no-db: true`
# store, defers a record in it with the bd this box resolves, and reads the
# JSONL back, so its subject is the INSTALLED BINARY and its condition
# REGENERATES with every pin move -- which is the roster's membership rule
# (scripts/verify-box.sh, "A check earns a place here by asserting the state of
# THIS MACHINE"). 0 the defect is still present, so the hand-written dates and
# the JSONL recipe in docs/notes.d/ranger-base-bwp7h.md section 4 are still
# load-bearing; 1 it is GONE, or the no-db MODE is, and the workaround can be
# retired; 2 the arm could not run. ~1s, read-only outside its own temp dir.
#
# A SECOND TARGET RATHER THAN THE ROSTER POINTED AT THE ONE ABOVE, for a
# mechanical reason worth writing down: verify-box.sh runs a roster command
# with `eval`, and boxcheck_qa_test.go's
# TestQABoxCheckRosterCommandsAreTheirTargetsRecipe requires the row to BE the
# target's one recipe line. `verify-nodb-defer` has two, and the second carries
# a `$(if ...)` make function that `eval` would read as command substitution.
# So the arm that belongs on a clock gets a target whose recipe is exactly what
# the clock runs. It is the same split as verify-bd-dep-safety (the report, a
# person types it) and verify-bd-no-relate-pairs (its --gate, rostered) below:
# one script, two flag sets, two targets, one of them on the clock.
#
# One honest edge: --arm-a-only is REFUSED (exit 2) when a store IS named, so
# if POSSE_NODB_STORES is ever exported box-wide this row reads "not measured"
# with its reason printed rather than passing quietly -- and the answer then is
# to roster arm B as well, not to loosen the flag.
verify-nodb-defer-capability:
	scripts/verify-nodb-defer.py --arm-a-only

# The bd argv gate's two halves must agree (ranger-base-hthx). The sh wrapper
# decides, in a shell builtin, whether to start the parser at all, and that
# fast path's one obligation is to be LOOSER than the parser. It was not: it
# tested the payload for a literal `bd` substring while the parser resolves
# the command word with shlex FIRST, so every spelling the shell concatenates
# into the name -- b\d, b''d, b"d" -- was refused by the parser and never
# reached it. This walks the whole quoting alphabet instead of a list of
# spellings someone thought of, and exits 2 rather than 0 if it found nothing
# to refuse. Read-only; ~23s at the default MAXLEN=4.
verify-bd-argv-gate:
	scripts/verify-bd-argv-gate.sh

# The other half of that gate: the copy that actually fences this box
# (ranger-base-d0jo). `scripts/bd-argv-gate.{sh,py}` here is SOURCE. What the
# PreToolUse hook runs is `~/.config/posse/gate/bd-argv-gate.sh`, an operator-
# owned copy — "a PreToolUse hook the operator may install, not one posse
# renders" (ADR 0015 section 3) — so landing a fix to the source moves nothing
# and nothing notices. ranger-base-hthx landed its wrapper fix and wrote that
# caveat on its own close; c892569 (ranger-base-1lvm) landed the next one, and
# a copy predating it keeps the fail-OPEN wrapper with no signal anywhere. A
# note on a close is not a control.
#
# So `make install` ends with this, in --warn (report, never fail the promote:
# the binary went out fine and a stale gate is a different repair). It resolves
# the wrapper from the operator's settings.json rather than assuming the path,
# compares BOTH files against the MAIN CHECKOUT's HEAD -- never a persona
# worktree's, which is the tree that must not reach a box-wide hook -- and then
# runs the installed wrapper three times, because a byte-perfect gate with no
# python3 under it passes everything. A finding prints the one line to type.
#
# It installs nothing: the copy exists precisely so a persona-writable tree
# cannot move it, and an --install flag here would be that tree, one flag away.
# Exit 1 = drift or a dead gate. Exit 2 = the gate is not installed here —
# `|| true` on the install line swallows both, because a box that never
# installed the gate must not fail a promote over it.
verify-gate-freshness:
	scripts/verify-gate-freshness.sh

# Does every PID in a posse home carry the fence ADR 0015 section 3 says it
# carries (ranger-base-d866)? The rules only travel with a dispatched session
# because they are IN the PID -- that is what becomes the L1 PATH shim and
# claude's --disallowedTools, neither of which cares which repo the session is
# standing in. A .claude/settings.json does care, which is the finding. What
# nothing was checking is the step in between: eleven PIDs edited by hand and
# staying edited. Defaults to the repo's own examples/ so it runs anywhere;
# pass a home (or set RHQ_HOME) to audit a promoted one. Read-only, no bd.
# `make verify-pid-deny-set HOME_DIR=~/.config/posse`, or --self-test.
#
# The same script carries two more readers (ranger-base-9ix7), and neither is
# on this target ON PURPOSE. `--live` compares every live session's frozen
# --disallowedTools argv against the PID it was launched from, so it answers 2
# on a box with no fleet running and 1 whenever a session is mid-bead behind a
# PID edit -- both correct, neither a build result. `--settings <repo>` reads a
# repo's committed .claude/settings.json, which is constitution class: no
# persona can repair a finding it reports, and a target no one can turn green
# is the c7ek shape. Run them by hand:
#   scripts/verify-pid-deny-set.sh --live ~/.config/posse
#   scripts/verify-pid-deny-set.sh --settings .
HOME_DIR ?= examples
verify-pid-deny-set:
	scripts/verify-pid-deny-set.sh --self-test
	scripts/verify-pid-deny-set.sh $(HOME_DIR)

# The bd 0.49.1 dep-add landmine (ranger-base-pkqn). bd's cycle check walks
# the whole dependency graph with UNION ALL — walks, not nodes, depth 100, all
# edge types — and `relates-to` edges are always symmetric, so each one is a
# 2-cycle the walk bounces across ~7x per level. A `dep add` whose TARGET can
# reach such a pair does not terminate, and soft-locks every other bd client
# while it holds the write lock. No drop-in fix exists: the SQLite line ends at
# 0.50.3 with the bug byte-identical, and 0.51+ is the Dolt migration. This
# prints the pairs and the unsafe targets; pass an id to gate one dep add.
verify-bd-dep-safety:
	scripts/verify-bd-dep-safety.sh

# The drift detector that keeps the prune above from rotting (ranger-base-nusr).
# `--gate` exits 1 the moment ANY symmetric dependency pair is back in the
# store. Exactly one verb plants one — `bd dep relate` / the deprecated `bd
# relate` — so this failing means someone ran it; `bd dep add -t relates-to`
# writes a single row and is harmless (measured, correcting NOTES as it stood).
verify-bd-no-relate-pairs:
	scripts/verify-bd-dep-safety.sh --gate

# Prints the plan; it does NOT prune. Pruning the fleet store is a deletion on
# live state, so it is the operator's call and takes an explicit
# `scripts/prune-bd-relates-to.sh --apply`.
prune-bd-relates-to:
	scripts/prune-bd-relates-to.sh

# Silent-revert audit (rangerhq-8rtf). ef8d35f, a landed P1 fix, was undone by
# a `bd sync` commit and re-landed 3h52m later; `go test ./...` stayed GREEN the
# whole time, because the same commit that removed the fix restored the t.Skip
# on its regression pin. No test, gate or status line reports that class — a
# human found it by accident reading history for another reason. This is the
# detector: one `git log --raw` pass flagging any commit that puts a path back
# to a state it held before its immediately preceding change — where ABSENCE is
# a state, so the deletion of a file added earlier counts (rangerhq-ypn1: when
# the change landed from the private index was an ADD, the stale index undoes it
# by DELETING, and that half used to score clean). Triaged commits live in
# scripts/silent-reverts.allow; anything untriaged exits 1.
# The detector proving it still fires is `make verify-silent-reverts`, a
# prerequisite of `make test` since ranger-base-lbftm — it plants the real
# mechanism (a private GIT_INDEX_FILE commit followed by a stale-index commit)
# in a throwaway repo, in BOTH its shapes, and asserts the flag; it also plants
# a plain move, a rename that edits and a numeric-shaped blob id and asserts
# silence. This target is the SCAN, run by hand against a rev-range.
audit-silent-reverts:
	scripts/audit-silent-reverts.sh

# ---------------------------------------------------------------------------
# clean-room test environment (ranger-base-5zh)
#
# A throwaway container with a DEFAULT PATH and nothing from this project —
# the machine on which the PUBLIC install story gets tested. Its value is in
# what it does NOT contain: ~/go/bin is deliberately NOT on PATH in there,
# because that omission is the P1 under test (ranger-base-253).
# `make cleanroom-verify` asserts that and every other guarantee; run it
# before a test pass. Full runbook: etc/cleanroom/README.md.
#
# FOUR DISTROS (ranger-base-5cj4) — debian (default), fedora, rhel, arch.
# This is the route the operator picked to cover the 2026-08-26 platform ask
# ("macos, omarchy and rhel/fedora") instead of ci.yml matrix rows, because
# `go test ./...` cannot tell one linux distro from another and the userland
# the install commands and generated hooks run in can. Select one per command:
#
#	CLEANROOM_DISTRO=rhel make cleanroom-verify
#
# `make cleanroom-verify-all` walks all four. Expect it to be slow: arch is
# amd64-only and runs under qemu on this box.
# ---------------------------------------------------------------------------
cleanroom:
	scripts/cleanroom.sh start

cleanroom-verify:
	scripts/cleanroom.sh verify

cleanroom-shell:
	scripts/cleanroom.sh shell

cleanroom-reset:
	scripts/cleanroom.sh reset

cleanroom-distros:
	scripts/cleanroom.sh distros

# The macOS half of the same question (ranger-base-hza). cleanroom.sh is Linux
# by construction, so zsh's PATH and the Homebrew tap were written and never
# run; this runs them. Same cadence as the clean room — before a release, not
# per push — and the same exit convention as verify-credential-paths.sh: 2 is
# nothing measured, which is not a pass. It changes nothing on the box; `brew`
# mode reaches a real tap/trust/install through a scratch Homebrew prefix.
# Findings and what it deliberately does not cover:
# docs/runbooks/macos-install-routes.md.
macos-install-probe:
	scripts/macos-install-probe.sh all

# What the generated hooks call, against this distro's userland. A MISSING
# line is a FINDING (ranger-base-rmgz was one), never a cue to install it.
cleanroom-hook-deps:
	scripts/cleanroom.sh hook-deps

# Every distro, built if needed, verified, and its hook dependencies reported.
# Keeps going after a red one and fails at the end naming which — a partial
# walk that stopped at the first failure would leave the rest unmeasured and
# look like a pass.
cleanroom-verify-all:
	@rc=0; broken=""; findings=""; \
	for d in debian fedora rhel arch; do \
	  echo "=== cleanroom: $$d ==="; \
	  if CLEANROOM_DISTRO=$$d scripts/cleanroom.sh verify; then :; \
	  else rc=1; broken="$$broken $$d"; fi; \
	  if CLEANROOM_DISTRO=$$d scripts/cleanroom.sh hook-deps; then :; \
	  else rc=1; findings="$$findings $$d"; fi; \
	  echo; \
	done; \
	if [ -n "$$broken" ]; then \
	  echo "cleanroom: INSTRUMENT BROKEN on:$$broken — do not test in those until fixed" >&2; fi; \
	if [ -n "$$findings" ]; then \
	  echo "cleanroom: HOOK-DEP FINDINGS on:$$findings — a command the generated hooks call is missing there." >&2; \
	  echo "cleanroom: that is a product defect to file (ranger-base-rmgz), NOT a broken clean room." >&2; fi; \
	exit $$rc

# ---------------------------------------------------------------------------
# runtime contract walk (ranger-base-nlya)
#
# The ADR 0013 six-stage contract, walked end to end on ONE real runtime by
# the production dispatch path: it launches its own scratch herdr session,
# fires a throwaway bead at a throwaway PID, and scores every stage with ADR
# 0017 §2's verdicts. It is not in `make test` and never will be — it SPENDS
# A REAL TURN on the runtime under test. Run it before switching a lane back
# onto a runtime, and after any runtime version bump.
#
#	make verify-runtime-walk RUNTIME=codex
#
# An exhausted account is scored UNKNOWN(failing) and stops the walk before
# it spends anything — a fact about the bill, never a runtime defect.
verify-runtime-walk:
	@test -n "$(RUNTIME)" || { echo "usage: make verify-runtime-walk RUNTIME=grok|codex|claude"; exit 2; }
	RHQ_LIVE_RUNTIME=$(RUNTIME) $(GOBIN) test ./internal/posse -run TestLiveRuntimeContractWalk -v -count=1 -timeout 30m
