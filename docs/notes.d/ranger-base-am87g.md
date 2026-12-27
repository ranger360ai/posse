# ranger-base-am87g — the commits posse writes on its own behalf

ranger-base-8cye8's residual 2, and the rest of ranger-base-n4wt8's ruling
(the operator's, 2026-12-16): a crew commit must not carry the operator's
identity unless the operator wrote the change.

n4wt8 moved the seat's commits and 8cye8 moved the landing's REPLAY. What was
left is the three commits posse writes entirely by itself, every one of them a
child of the launcher's process and so carrying the box's global git config —
the operator's — as BOTH author and committer:

| site | what it commits |
|---|---|
| `commitGeneratedIndex` (generatedindex.go) | the notes index, reproduced on a branch before the fast-forward |
| `LandPersonaMemory` (memoryland.go) | a persona's standing orders, at a kill |
| `CommitQueueJSONL` (queuejsonl.go) | the queue projection, at a close |

Each already said `Committed by posse …` in its own message body, so the
identity was the one thing about them that contradicted what they said.

## The ruling this bead was asked for: who is the AUTHOR

8cye8 left it open deliberately — the committer half was one line each against
the helper it added, and the author half was a question nobody had answered.
The answer here is one rule with two renders:

**The author is whoever wrote the CONTENT; the committer is whoever wrote the
commit object.**

- **posse wrote the content** of the generated index (the generator's output,
  reproduced by posse at a moment no persona chose) and of the queue
  projection (bd's export, run by posse over a database every persona writes
  to and none of them owns). `launcherIdentityVars` — `posse (launcher)
  <posse+launcher@posse.invalid>` for all four variables.
- **the persona wrote the content** of a memory landing. ADR 0015 §5 leaves
  that write to the persona and the commit to the launcher, because a persona
  in its own worktree cannot make it (ranger-base-qxvh), and posse has the
  persona's name in hand at that site. `personaAuthoredVars` — the persona
  authors, posse commits, which is the same pair a replayed seat commit
  carries.

Why not posse for all three, which is the simpler render: it would put posse's
name on thousands of lines of prose posse did not write, and make the memory
commit's own first sentence — "Committed by posse ON THE PERSONA'S BEHALF" —
the thing its author field denies. Why not the persona for all three: no
persona wrote the index or the projection, and naming one there is the
misattribution n4wt8 ends, one name over.

**The decline arm is posse and never the launching process.** A persona name
`seatIdentityPersona` refuses leaves `personaAuthoredVars` rendering posse for
both fields: posse then claims only what it knows — that it made this commit —
rather than letting the author fall through to whoever ran the kill, which on
this box is the operator and is the whole defect. The crew all render today,
so that arm is unreachable by construction, which is exactly why it is
measured (`TestQATheCommitsPosseWritesOnItsOwnBehalfRenderPosseAsAuthor`)
rather than reasoned about.

Both renders are DERIVED from what was already there — the launcher's author
pair is its committer pair with the keys rewritten, the persona's is
`SeatIdentityVars`' author half — so a fifth variable or a respelled address
moves all of them together. `launcherCommitterVars` is untouched and still
renders the committer pair alone, because on the replay path git re-supplies
`GIT_AUTHOR_*` per commit and rendering it there would claim otherwise
(8cye8's measurement).

## What runs

Three doors now, in `internal/posse/worktree.go`, each one line over `gitAs`:

```
gitAsLauncher        the committer alone — the content is a commit being REPLAYED
gitPosseAuthored     posse wrote the content too
gitPersonaAuthored   a persona wrote the content, posse committed it
```

## Pinned by behaviour, where the fixtures already are

- `TestLandingRegeneratesAnUnindexedFragmentsIndex` (arm 2) reads
  `%an/%ae/%cn/%ce` off the landing commit on main.
- `TestKillCommitsThePersonaMemoryNothingElseWould` (arm 2) reads them off the
  memory commit: `dev (posse)` authored, `posse (launcher)` committed.
- `TestQueueCommitLandsTheProjectionThroughARedirect` (arm 3) reads them off
  the projection commit.
- Each has the same control, which is the sentence the ruling is written in:
  the repository's CONFIGURED identity — the operator's on the real box — is
  on neither field.
- `TestQATheCommitsPosseWritesOnItsOwnBehalfRenderPosseAsAuthor` (arm 3) holds
  the renders against each other and against the seat's, including the decline
  arm no call site shows.

## And the census, which is 8cye8's residual 1

`internal/treepins/commitidentity_qa_test.go`
(`TestQAEveryCommitPosseWritesGoesThroughAnIdentityDoor`), a member of the
doored tree-wide class, so `make treepins-check` runs it. Behaviour pins
cannot see a SIXTH committing site, and a commit-writing call added through
plain `git` commits happily under whatever identity its process runs as, with
no error and no warning — which is how these three sat in the tree for the
four weeks between n4wt8 and this bead.

The rule is over the ARGV and not over the helper, because both shapes reach
git: a runner call, and a direct `exec.Command("git", …)` (21 non-test sites
today, every one a read). What is derived: the runner set (a function handed an
argv that passes it to git, and every wrapper of one), the argv's POSITION in
each runner's signature — so the dir, persona, context or deadline in front of
it come off by what the signature says — and which runners are DOORS, by the
one property no spelling can fake: the supply they hand `gitAs` is a render
CALL, where `git` passes nil and `gitAs` passes its own parameter through. What
is ruled: the two vocabularies, which verbs write a commit object and which
options make one write none, each row carrying why.

Reading the argv needed two hops, and the tree asked for each: an identifier
resolved against the enclosing function's own assignments (`args :=
[]string{"worktree", "remove", …}`, a conditional append, then `git(repo,
args...)`) and a call resolved into a composer's return (`gitRaw(dir,
memoryDiff("HEAD", "--")...)`, where the verb is a literal inside the composer
and nowhere else).

MEASURED 2026-12-27, and the test logs the same line on every run:

```
223 git site(s) in 245 files: 5 doored commit, 4 excused by a no-commit option,
11 forwarded, 0 with a computed verb;
runners [git gitAs gitAsLauncher gitBead gitCapture gitCaptureAs gitPathsZ
         gitPersonaAuthored gitPosseAuthored gitRaw runGitEnv],
doors   [gitAsLauncher gitPersonaAuthored gitPosseAuthored]
```

Mutants, same day, each against the arm it should red:

- each of the FOUR doored sites reverted to plain `git` reds arm 1 naming that
  file, line and function, and drops the doored count to 4 — including
  8cye8's own `rebase --continue`, which nothing had censused before.
- without the identifier hop 9 sites read as having no readable verb, without
  the composer hop 6, without either 14; with both, none do. The composer hop
  also keeps two pathspec helpers (`credentialHitsInCommits`,
  `credentialInCommits`) from being derived as runners, which would have read
  their callers as git calls they are not.
- the looser runner rule tried first — "a function with a `[]string` parameter
  that reaches git" — derived `narrowLag`, `credentialInCommits`, `missingIn`,
  `packInto`, `unwatchedPaths`, `FindLauncher`, `SessionTreesIn` and
  `appendGitExcludes` as runners, reported their call sites as git calls with
  an unreadable verb, and never read the literal verbs inside them. The rule
  that replaced it is the FORWARD: the function's own argv parameter lands in
  the verb's position.

`TestQATheCommitIdentityCensusCanStillSayNo` is the two-way half: fourteen
planted shapes, one per route a site can be judged, excused, forwarded or lost
by, run through the same reader.

## Residuals, stated

1. **An argv this reader cannot resolve is judged at the caller, and the
   eleven in the tree today are all a runner's own body.** A twelfth built
   somewhere neither hop reaches would be counted as a forward and not read —
   the arm bounds that share at a quarter of all sites rather than asserting
   zero, so going blind is visible even though it is not refused.
2. **Commits already on main keep the identity they were made with**, as
   n4wt8's residual 2 says. Nothing here rewrites history.
3. **A seat that exports its own `GIT_COMMITTER_*` is unaffected** — that is
   the seat's commit and the shims tier's standing property. This changes what
   the LAUNCHER does, which no seat can export over.
4. **`scripts/queue-cutover.sh` replays commits carrying all six identity
   variables forward** and is outside the census, which walks Go. That is
   preservation, which is the behaviour these renders want.
