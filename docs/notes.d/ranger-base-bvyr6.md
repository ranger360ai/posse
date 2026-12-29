# The host in a remote is not always a hostname (ranger-base-bvyr6)

2026-12-29, Linux 7.2.15 x86_64, go1.27.3-X:nodwarf5, 16 cores, 27.2 GiB,
from this bead's worktree. Found while triaging the month-long macOS CI red
(ranger-base-xvmxg) — ci-watch exists for exactly that episode, its own header
is about a five-day red nobody noticed, and it had filed nothing since
2026-11-09.

Two things composed. `ghSlugRe` (`internal/posse/ciwatch.go`) wanted the
literal `github.com` in the output of `git remote get-url origin`; since the
ssh cutover (ranger-base-zrja9, verified 2026-11-09) this box reaches each
repository through a per-repository `~/.ssh/config` `Host` alias carrying that
repo's own write deploy key, so the recorded origin carries the ALIAS and
`githubSlug` answered no. That answer set `CIState.NoGate`, and `ciAbstain`
returns without printing when `NoGate` is set — correct for a repo with no
gate at all, and for a repo whose gate is live and whose remote merely does
not match a regex it is the same silence.

Net: every dispatch pass since the cutover read this repo's gate as "this
repository has no CI", in a sentence it never printed.

## What it cost

MEASURED 2026-12-29, on the bead:

- `git -C <checkout> remote get-url origin` contains no `github.com`
  substring (`grep -c` = 0).
- The store holds 50 `ci-red` beads; the newest was CREATED
  2026-11-09T02:00 and all 50 are closed.
- Neither rotation of `state/dispatch-watch.log` holds one `ci-watch:` line.
  verify-after, ~30 lines earlier in the same pass, prints on every pass — so
  the pass reaches ci-watch and ci-watch acts on nothing.
- Over the 399 push runs on `main` the API still serves (2026-11-13 onward):
  223 failures, then 138 consecutive failures with no success. Last green
  `97df6e76`, 2026-11-22T21:58Z.

`ci.yml` is the only gate a commit on `main` ever passes — merge-back
fast-forwards and opens no PR — so a red gate with no bead is a month of
unattributable commits, which is the argument ciwatch.go's own header makes.

## The fix, both halves

**The slug.** `githubSlug` keeps its literal match and is untouched; when it
answers no, `githubSlugViaSSH` asks ssh what the host stands for.

ssh is the only thing that can answer. The config language has `Include`,
`Match`, `Match exec` and wildcards, so a second parser here would be a second
implementation of it, wrong in exactly the cases a per-repository alias file
is written in. `ssh -G <host>` is ssh's own resolution and opens no socket —
and the seat wall already allows `~/.ssh/config` precisely so that it answers
(`seatbelt.go`'s `sshDirAllowlist`). Bounded at `ciSSHResolveTimeout` = 5s,
short because it is a config parse sitting in front of the list call's own 30s,
and running out is the could-not-READ abstention like every other.

Only for an ssh-FORM remote, which is git's own rule: a remote with `://` is a
URL and only `ssh://` carries a Host ssh resolves; anything else with a colon
before the first slash is scp-like `[user@]host:path`. So an https remote to
another forge costs no fork at all, and nothing here hands ssh a string git
would not have handed it. A host ssh would read as an option (one leading `-`)
is refused rather than passed.

Widening `ghSlugRe` to any host was the other shape the bead offered and was
not taken: it would hand `gh` a slug for a repo on another forge and read its
answer as a verdict about this branch.

**The silence.** "Origin is not on github.com" moved off the silent side.
Reaching that arm means the workflow file was already stat'd in this checkout
AND an origin was already read, so a repository is named and a GitHub Actions
gate is committed to it; all that is missing is the translation from the one to
the other. It is said once per process now, like every other gate that went
unread, and the `Why` names the workflow it can see — that clause is the half
of the sentence that says why it is loud.

The two neighbouring arms stay silent, and the rule that keeps them there is
which answer is likely to be a MISTAKE rather than a choice. A checkout with
no origin at all names no repository, so there is no question to ask anyone
and no gate running anywhere — a local scratch repo, true on every pass
forever. A translation that fails over an origin that IS there is the other
kind: it is what a configuration change under a running mechanism looks like,
and nothing but that line will say so. A new subtest fixes that boundary
(`workflow file but no remote at all`) so the next reader does not have to
re-derive it.

## Measured on this box

The shipped `ReadCI` over the real checkout, run outside the test harness
(TestMain sets `HOME` to `/tmp/posse-testhome-*`, where `gh` finds no auth and
`ssh` finds no config — which is also why every pin here drives a fake ssh):

    slug="ranger360ai/posse" branch="main" known=true red=true
    nogate=false streak=98 latest=dfe41f9a why=""

Before, the same reading was `NoGate` with `Why` = "…/posse's origin is not on
github.com (github-posse:ranger360ai/posse.git)", nothing printed and nothing
filed. The resolution by hand: `ssh -G github-posse` prints `user git`,
`hostname github.com` and `identityfile ~/.ssh/posse_deploy` among the rest.

So the gate reads red with a 98-run streak, which is what the next dispatch
pass has to file one bead about.

## Both directions, measured

Five mutants, each planted and restored under a trap by a script in this
bead's scratchpad, the nine pins run under `-count=1`. All five red:

| mutant | verdict |
|---|---|
| `githubSlugViaSSH` returns false always — the shipped defect's slug half | FAIL — 3 pins, the alias reading naming the exact pre-fix `Why` |
| the residual abstention set back to `NoGate` — the shipped defect's silent half | FAIL — the `not a github remote` subtest |
| `sshHostName` called before `ghSSHRemote`'s answer is judged, so every remote forks | FAIL — the no-fork arm, naming the logged `-G ` with an empty host |
| `ssh -G`'s exit status ignored | FAIL — "an ssh that exited 1 produced `ranger360ai/posse`" |
| the resolved hostname not checked against `github.com` | FAIL — the `gl:o/n` arm, and the gitlab subtest |

Two of those cost a change to get there, and both are worth keeping in view.

**The exit-status mutant survived the first cut**, and the hole was in the
fake, not the pin: `fake-ssh-fail` printed nothing to stdout, so
`sshHostNameFrom("")` abstained whether or not `cmd.Run`'s error was read. The
fake prints its resolved config and THEN exits 1 now — which is also the honest
model of the case the check exists for, ssh that got far enough to say
something and did not finish.

**The `://` discrimination has no non-equivalent mutant**, which is a fact
about the regex rather than a gap. Weakening
`strings.Contains(remote, "://")` to `HasPrefix(remote, "ssh://")` changes no
answer for any input: `ghSCPRe` cannot match a `://` URL anyway, because after
the colon it accepts at most one `/`. The mutant that does fork — calling ssh
before the spelling is judged — is the one in the table, and it is what the
`ssh-calls.log` arm really holds: that nothing calls ssh unconditionally. A
cost regression with no wrong answer attached is the shape nothing else here
would have caught.

## The fake ssh

A fifth fake substrate beside bd, herdr, gh and rex, on the same rule: a
symlink to the test binary, dispatched in `TestMain` on the one FLAG in the
set — `-G` in `args[0]` — rather than on a verb, because `ssh -G <host>` has
no verb. It has to be read BEFORE `rexFakeVerb`, which skips flags and would
take the hostname for a verb. It answers out of `fake-ssh-hosts` (lines of
`<host> <hostname>`), resolves an unlisted host to ITSELF as real ssh does for
a name no `Host` block matches, and logs every call.

Resolving to itself is what lets the pre-existing gitlab subtest keep its
meaning with no host list: it passes `SSHBin` now, so nothing forks the
runner's own ssh against a `~/.ssh/config` that is a different file on every
box — and under the suite's temp `HOME`, no file at all.

`CIQuery.SSHBin` is a field for the reason `GhBin` is one: this package's
suite is parallel, and `t.Setenv` would make every test that drives the fake
serial (ADR 0047 D1).

## Verified

`gofmt -l` clean, `make fmt-check` green, `go vet ./...` and both arm vets
clean, `make tree-check` green in 1m24s (`posse-land-check`'s seven checks
included, cross-GOOS vets and both arms), `go run ./cmd/checkorphans` clean,
`make test` green over all three arms on the final tree, exit 0 (arm 1 262.4s,
arm 2 90.5s, arm 3 136.3s, `cmd/posse` 155.7s, `internal/treepins` 145.0s).

`make coldexec-check RUN=<the five ReadCI/ViaSSH pins>` green over all five
arms, 15.5s, no `--warm` pre-flight needed anywhere: the fake ssh is a symlink
to the test binary, which the run has already exec'd, so the one cold first
exec the supervisor reports in each arm is not it. The door was typed because
these pins plant an executable and exec it inside `ciSSHResolveTimeout`'s 5s,
which is ADR 0085's class whatever the answer turns out to be.

## Not closed here

- ranger-base-xvmxg
