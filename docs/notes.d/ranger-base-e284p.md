# ranger-base-e284p — a chained pre-push slot starved the credential scan

ranger-base-i4c9y taught `posse-pre-push` to read git's ref list and judge the
pushed range for credential shapes. In a CHAINED slot (a foreign hook kept as
the neighbour, INSTALL.md §9) the dispatcher ran ours with `</dev/null`, so
the neighbour kept the list. That was right while ours read nothing; once the
scan read stdin, it saw none there and said SKIPPED on every chained push.

## What shipped

- The pre-push dispatcher (`renderChain`, internal/posse/gates.go) captures
  stdin once to a `mktemp` file, opens it on fds 8 and 9, unlinks it, runs
  ours on fd 8 and hands fd 9 to the neighbour with `exec <&9`. Each fd has
  its own offset, so both hooks read the whole list. The trailing
  `exec "<neighbour>" "$@"` line is unchanged, so `chainDispatcherNeighbour`
  still keys on it.
- A capture that fails (mktemp or cat) refuses the push and says why. The
  alternative, running ours on an empty stdin, is the silent skip this fix
  replaces.
- The same render reaches the ADR 0052 D2 redirect dispatcher through
  `chainRenderPath`, and the prescription `chainDispatcher` prints.
- Installed chains upgrade in place. `isLegacyChainRender` recognises the
  pre-rangerhq-xo65 render (unguarded, and for pre-push `</dev/null`) and the
  guarded `</dev/null` pre-push render. `installHook` rewrites either to the
  current body on the next launch. The legacy bytes are pinned against what
  shipped, not against the renderer.
- INSTALL.md §9's pasted chain matches the new render, which the doc-drift pin
  enforces.

## Verified

`internal/posse/chainprepushstdin_qa_test.go` runs the dispatcher with stub
hooks that record their stdin. Both hooks get the whole list, a refusal
still ends the slot with its own status, a failed capture refuses, no
capture is left in TMPDIR, and both legacy bodies upgrade through
`InstallPrePushHook`. The legacy body is also run, to show it does hand ours
an empty stdin.

The shared checkout's own slot is a direct install (MEASURED 2026-12-26, per
the bead), so this closes the chained path, not the primary one.
