# A month of red macos legs, five causes, and one blind watchman (ranger-base-xvmxg)

2026-12-28/29, from a linux seat (Linux 7.2.15 x86_64, 16 cores). No darwin
box was touched here and none exists on this instance: the reds were READ off
ci.yml's macos legs and the onsets bisected by reading the landings in them —
the same shape as ranger-base-jyqk4, ranger-base-m8msi and ranger-base-i36bf
before it, and the fourth time that shape has been needed.

MEASURED, macos-latest (runner image macos-26-arm64 20261215.0569.1, macOS
26.7.3, Darwin 25.6.0 arm64, git 2.56.1, **GNU Make 3.81**, awk 20200816,
go1.26.10 via `go.mod`). Head reading: run 52445364640 (5625a32c), all three
macos arms red, all three ubuntu arms green.

## the watchman, because it is the finding and not the background

ci-watch (`internal/posse/ciwatch.go`) exists for exactly this episode — its
own header is about a five-day red nobody noticed — and **it has filed
nothing since 2026-11-09**.

The cause is one regex and one deliberate silence:

- `ghSlugRe` requires the literal `github.com` in `git remote get-url
  origin`. Since the host cutover (ranger-base-zrja9, verified 2026-11-09)
  this box reaches each repository through a per-repository `~/.ssh/config`
  Host alias with its own write deploy key, so the recorded origin carries
  the ALIAS and not the hostname. `githubSlug` returns false.
- That answer is `CIState.NoGate`, and `ciAbstain` returns without printing
  when `NoGate` is set — correctly, for a repository that has no gate at
  all. A repository whose gate is live and whose remote merely does not
  match the regex gets the same silence.

So every dispatch pass since the cutover has read posse's gate as "this repo
has no CI", in a sentence it does not say, while `gh` itself answers fine:

```
gh run list --repo <slug> --workflow ci.yml --branch main --limit 100 --json conclusion,status,createdAt,headSha,url
```

MEASURED 2026-12-29: that call answers; `git remote get-url origin` contains
no `github.com` substring (`grep -c` = 0); the store holds **50** `ci-red`
beads, the newest created 2026-11-09T02:00 and every one of them closed; and
neither rotation of the dispatch log holds a single `ci-watch:` line. Over
the 399 `push` runs on `main` the API still has (2026-11-13 onward) there
were 223 failures before the current streak and 138 consecutive failures
after it. Filed: ranger-base-bvyr6.

This is why "nothing tracked the red itself" — not a convention nobody kept.

## the streak, attributed

Last green on `main`: **97df6e76**, run 45075036802, 2026-11-22T21:58Z.

| from | run | arm that turned | what turned it |
|---|---|---|---|
| **221d4621** (ranger-base-25kki) | 45075569179, 2026-11-22T22:03Z | arm 2 ALONE | the landed check's `-j4 --output-sync=target` |
| **9f7bf897** (ranger-base-e284p) | 52021995002, 2026-12-26T23:02Z | arm 1 | the chained pre-push capture fixture |
| **93de6a20** (ranger-base-2tc4f) | 52170191335, 2026-12-27T20:55Z | arm 3 (and the shared file in 1 and 2) | the state-dir deny, against two darwin-only pins |
| **697738fa** (ranger-base-aabw9) | — | arm 2, one more | a G12 key composed from an unresolved path |
| **68d16904** (ranger-base-rg6gy) | — | arm 1, one more | a venue arm that does not exist on darwin |
| **a0dfefd0** (ranger-base-aji0d) | — | all three | "a plain directory resolves to itself" |

The parent of 221d4621 is the last green run, so that landing is the whole of
the green-to-red step and everything after it is a family that landed INTO a
red gate. The arm-3 onset is the clean witness of the shape: at run
52166710997 (5a57f362) arm 3 was green, at 52170191335 it was red, and the
only reds in it were the two pins that bead's decision staled. Five more
landings in the 36 hours either side each added a macos red, and none of
their authors could have seen it: the gate was already red, and the bead that
would have said so was never filed (above).

## the five causes, and what class each is

Sixteen distinct test functions, five causes. The bead asked for (a)
darwin-only behaviour already covered, (b) test portability, (c) real
regression.

**1 — GNU Make 3.81 (10 tests, arm 2). The one that is not a pin.**
`scripts/posse-landed-check` runs its derived doors as
`make --no-print-directory -j4 --output-sync=target <goals>`. macOS ships GNU
Make 3.81 and nothing newer; `--output-sync` arrived in 4.0. MEASURED on the
leg: `/Applications/Xcode_26.6.app/Contents/Developer/usr/bin/make:
unrecognized option '--output-sync=target'`, then make's usage and exit 2, so
**no door runs at all**. Every `TestQALandedCheck*` arm then reds on its own
fixture guard ("a real run did not run the door", "make printed no
`(ignored)` line"), which is those guards working. ASSUMED, not measured
here: the second step would fail too — the failed doors are parsed back out
of make's `*** [Makefile:N: <door>] Error` lines and 3.81 prints that line
without the `Makefile:N:` prefix — and it is ASSUMED because step 1 dies
before any door can print anything. Class **(c)**: the shipped script, and
not only its pins, cannot run on a darwin box. Scoped by the operator's
2026-12-27 "no macOS on the release", so what it costs today is the ten reds
and not a user.

**2 — `/var` is a symlink to `/private/var` (2 tests).** darwin's
`t.TempDir()` sits under `/var/folders/...`, and anything that resolves it
answers `/private/var/folders/...`.
`TestGatesPathResolveCacheStaysBounded` asserts `gatesPathResolve(d) == d`
for a freshly made directory — true only where no ancestor of TMPDIR is a
link. `TestQAHookSightingReachesG12AsASlotKeyedRow` looks up a row at a key
built from the unresolved path while the row is keyed by the resolved one;
the failure prints both spellings side by side. Class **(b)**.

**3 — ranger-base-2tc4f's state-dir deny, against two darwin-only pins (2
tests).** That landing denies posse's state dir whole in the carve-out, by
decision, at both mechanisms. Two pins whose only venue is a darwin leg still
assert the grant it replaced:
`TestQACarveOutRefusesUnderSandboxExecAndTheControlDoesNot`'s "posse's own
state beside the gates" row wants ALLOWED and the kernel refuses it, and
`TestQAKernelGrantsOwnInstanceStateAndRefusesTheOthers`'s first control can
no longer flip — it appends the own-state grant to the shipped profile, and
SBPL's last match now wins for the deny below it. Both are
`sbSkipUnlessSandboxable`, so no seat on this box and neither ubuntu arm can
run either one. Class **(b)**, and it is ranger-base-jyqk4's class exactly:
*a pin whose only venue is a CI leg on the platform the always-on box is
not, asserting a decision some linux-green landing had already changed.*
That file's own header already records the previous instance of it.

**4 — a venue that does not exist on darwin (1 test, arm 1).**
`TestQALauncherTreeTheJudgesOwnRunDirIsStillGranted` asserts that both
`landedCageJudge` and `landedCageVenue` render. ADR 0097 D1's venue is a
bwrap and ADR 0096 made no darwin change, so on darwin the venue arm returns
the refusal that says so, in its own words, and the pin reads it as a
failure. Same shape as jyqk4's arm-2 wall-check family, which was answered
with a host gate on the fixture rather than a skip. Class **(b)**, arguably
**(a)**.

**5 — a capture failure BSD `mktemp` will not produce (1 test, arm 1).**
`TestQAChainedPrePushRefusesWhenTheCaptureFails` forces the dispatcher's
`t=$(mktemp)` to fail by pointing TMPDIR at a directory that does not exist.
GNU coreutils `mktemp` fails there; the darwin one falls back, so the
dispatcher succeeds and the test reads `code=0 ""`. The product stays
fail-closed either way — what is unmeasured on darwin is the guard, not the
behaviour. Class **(b)**.

## what a seat on this box can and cannot do about any of it

Causes 2 through 5 are stale or unportable EXPECTATIONS and not one of them
is a defect in the darwin behaviour it covers — the fourth time that sentence
has been written about these legs. The reason it keeps being true is
structural and worth saying plainly: the only venue for these pins is a CI
leg, the crew box is linux, and so the landing that stales one cannot see it
and neither can any seat that follows. A fix for any of them is unverifiable
from here: it lands, and the next push's macos leg is the first reading of
it.

Which makes the badge decision the one that matters. Marking the macos matrix
`continue-on-error` buys a green badge and costs the only reader these pins
have ever had — and the reds it hides are, on this evidence, the ones that
arrive within 36 hours of each other. Fixing ci-watch (the watchman, above) is
worth more than either choice, because it is what makes the next episode cost
one bead instead of a month.

## where each piece went

| | bead | lane |
|---|---|---|
| ci-watch's silence | ranger-base-bvyr6 (P1) | code |
| GNU Make 3.81, cause 1 | ranger-base-0w5bl | devops |
| the four stale pin families, causes 2-5 | ranger-base-5aqfk | code |
| blocking vs continue-on-error | ranger-base-ndp6t | the operator's |
