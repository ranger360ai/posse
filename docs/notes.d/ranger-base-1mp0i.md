# ranger-base-1mp0i — landing a merge-back whose work a SQUASH already put on main

Landed 2026-12-27, git 2.56.0, this box (linux). The branch was
`posse/hoover-posse-ranger-base-3m47a`, work tip
`0cfa6250b699d82670dd3a5e536daca5f947e54b`, judged against `main` at
`e3b9ff5b`.

`ranger-base-uqyht`'s merge-back block is the ordinary shape — two commits on
a branch, a replay onto a moved `main` that conflicted, a bead filed. What was
NOT ordinary is that there was nothing to replay: both commits' content was
already on `main`, and the block still re-filed on every pass. This fragment
is the remedy for that case, which is one EMPTY commit and no resolution at
all.

## The shape: two originals, one commit on main, one stranded key

The branch carried gilfoyle's two `ranger-base-x15fs` notes commits —
`ca945ddd` then `0cfa6250` — and none of hoover's own. Somebody had already
landed that work on `main` as a SINGLE commit, `16c15797`. MEASURED:

```
git log -1 --format='%ae%x1f%aI%x1f%s' ca945ddd   # == 16c15797's key
git log -1 --format='%ae%x1f%aI%x1f%s' 0cfa6250   # on no commit on main
git diff main 0cfa6250 -- docs/notes.d/ranger-base-x15fs.md   # empty
git cherry main 0cfa6250                          # + for both
```

So `equivalentOnBase` (`internal/posse/worktree.go`) walked the two originals
one at a time, paired `ca945ddd` with `16c15797` on the identity arm — author
email, AUTHOR date, subject — reached `0cfa6250`, found no commit on `main`
carrying its key, and returned `nil`. `nil` is "ahead by real work", so every
launcher pass read the branch as a strand and re-filed the block, over work
that was entirely on `main`.

That is exactly the failure `ranger-base-uqyht`'s own text warns a REPLAYING
seat about — "ONE REPLAY COMMIT PER ORIGINAL, NEVER a squash" — arriving from
the other direction. The squash here was not the blocked seat's; it was
whatever landed `16c15797`. The cost is the same either way, and it is
permanent until somebody writes the missing key: the content is on `main`, so
no later pass can ever reach it by patch-id, and a rebase writes no `-x`
trailer, so the identity arm is the only arm left and it is one key short.

## The remedy: one empty commit carrying the stranded key

`equivalentOnBase` asks only whether SOME commit on the base carries each
original's key. It does not read that commit's diff. So the whole repair is a
commit on `main` that carries `0cfa6250`'s three fields and changes nothing:

```
git merge --ff-only main                 # HEAD must be on the base first
C=0cfa6250b699d82670dd3a5e536daca5f947e54b
GIT_AUTHOR_NAME="$(git log -1 --format=%an $C)" \
GIT_AUTHOR_EMAIL="$(git log -1 --format=%ae $C)" \
  git commit --allow-empty --date="$(git log -1 --format=%aI $C)" \
    -m "$(git log -1 --format=%s $C)" -m "<why>" \
    -- docs/notes.d/ranger-base-x15fs.md
```

Two things about that command line are not decoration:

- **`--allow-empty` AND a pathspec, together.** The crew PID shim refuses
  `git commit` with no `--` operand (`Bash(git commit unless --)`), and
  `--allow-empty` is what lets the resulting identical tree through git.
  MEASURED here: git accepts the pair, and the commit's tree sha equals
  `main`'s (`git rev-parse main^{tree} HEAD^{tree}` prints one sha twice).
  Naming an unchanged file satisfies the shim without putting a byte in the
  commit.
- **`--date` and `-m` on the commit that CREATES it.** `--amend` ignores
  `GIT_AUTHOR_DATE`, and the subject is half the key, so there is no fixing
  either afterwards.

## Read it back by running the real function, not by eye

The key diff (`diff <(… main..$C) <(… main..HEAD)`) is worth running, but it
only says the strings match. The question is what `equivalentOnBase` answers,
and that is cheap to ask directly — a throwaway `_test.go` in
`internal/posse`, run with a `-run` filter and deleted afterwards, calling the
function with `HEAD` standing in for the `main` the landing will produce.
MEASURED, 0.11s:

```
base=main -> len=0 measured=false
base=HEAD -> len=2 measured=false
  0cfa6250b699 as 428135f105c0 (same author, author date and subject)
  ca945ddd8302 as 16c157972f15 (same author, author date and subject)
```

`len=2` is above the REPORTING threshold every merge-back site uses
(`len(eq) > 0` at `worktree.go` 2174, 2994 and in `alreadyOnBase`), so the
block stops re-filing. `measured=false` is correct and wanted: the pairing is
an identity inference, not a measurement of content, so `measuredOnBase` stays
false and `RemoveSessionTree` still refuses to delete the branch without a
human (`ranger-base-as19`). The retire writes `refs/posse/retired/<branch>`
and the work is provably the last copy of nothing.

## The branch the commit goes on does not matter

The bead asked which branch should carry the empty commit — the blocked
branch, via a seat in that tree, or anywhere. It is anywhere: `replayIndex`
is `git log <base> --not <tip>`, so the only thing that has to be true is that
the commit is reachable from the BASE and not from the work tip. A dispatched
seat's own branch fast-forwards onto `main` when its bead closes, which
satisfies both. No seat in the blocked tree is needed, which is the point —
the seat that filed this bead could not commit at all (its git dir was on a
read-only fs), and that is a recurring reason a merge-back needs a different
seat rather than a different recipe.

## Check the pin and the branch before believing either

At dispatch the pin `refs/posse/merge-blocked/posse/hoover-posse-ranger-base-3m47a`
was ALREADY GONE — a launcher pass drops it once the block's bead closes, and
`ranger-base-uqyht` had closed — while the branch and its worktree were both
still there at `0cfa6250`. Nothing was lost, because the branch still reached
the work; but the bead's own recipe names the pin as the reading that survives
`branch -D`, and here it was the branch that survived and the pin that did
not. Read both (`git for-each-ref refs/posse/merge-blocked/`, `git rev-parse
--verify <branch>`) and work from whichever answers.
