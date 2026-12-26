# ranger-base-pgdh2 — the chained pre-push capture had two guards and one pin

A verify round over four closes. Three of them needed nothing from this tree;
this fragment is the one test it left behind.

ranger-base-e284p's dispatcher captures git's ref list before either hook
reads it, and it guards that capture twice — once on `mktemp` and once on
`cat`. Its ASSUMED was to fail closed on either, "because a capture failure
that passed would recreate this bug", and
`TestQAChainedPrePushRefusesWhenTheCaptureFails` was written to hold it.

The test induced the failure with an absent `TMPDIR` and then asserted only
that the output contained `posse pre-push dispatcher` — the prefix BOTH
guards share. So it could not say which one had refused.

MEASURED 2026-12-26 (linux, this box, at d3f4de32, the mutation planted in a
throwaway detached worktree and asserted applied before the run): deleting the
`mktemp` guard leaves the whole of `TestQAChainedPrePush*` **green**. With `t`
unset, `cat >"$t"` fails on the empty filename and cat's guard refuses in its
place — so the dispatcher stayed fail-closed, which is why this is the pin's
gap and not a hole in the fix, but the guard the ASSUMED names was held by
nothing. Deleting the `cat` guard did red the test, so one of the two was
pinned and one was not.

## What shipped

One assertion, on the guard's own sentence, which is what tells the two apart:

    mktemp failed; refusing rather than judge an empty ref list

Re-measured after: green unmutated, red with the `mktemp` guard deleted —
the mutation it was written for.

## Verifying the rest of that fix

Worth keeping because the stub-hook tests in the package deliberately do not
do it: the dispatcher was also driven with the REAL `posse-pre-push` body
behind it, in a scratch repo whose history adds a credential shape in one
commit and removes it in the next, with the hook invoked as a pushing caller
invokes it (argv plus the ref list on stdin) and no `git push` anywhere.
MEASURED 2026-12-26, three arms:

| render | result |
|---|---|
| pre-e284p `</dev/null` | exit 0, "the push credential scan was SKIPPED" |
| current, fd 8 / fd 9 | exit 1, names the carrying commit and `file.txt:3` |
| current, clean range | exit 0, neighbour handed the whole ref list |

The third arm is the control the other two need: the refusal is not bought by
refusing everything, and the neighbour's fd 9 handoff survives ours reading
fd 8 to EOF. Neither capture arm left a file in its `TMPDIR`.

One note for anyone building a fixture like that: do not reach for
`GIT_CONFIG_GLOBAL=/dev/null` or `GIT_CONFIG_NOSYSTEM` to isolate it. posse's
own gate refuses every git call carrying them (`hookskip:config-env`,
ADR 0079) — correctly, since they change the hook config git sees — and the
first draft of the harness spent a run learning that. Repo-local
`git config user.email` is the way.

## Not closed here

- ranger-base-r2l4r
