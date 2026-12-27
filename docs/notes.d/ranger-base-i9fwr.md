# The cage image's bd was the fleet pin's fifth spelling, and the bump missed it

*ranger-base-i9fwr (dinesh, 2026-12-27), discovered from ranger-base-by207
(release prep) · blocks ranger-base-xcnp8 (the release cut)*

`internal/posse/cage.go`'s `CageBdVersion` pinned bd **v0.49.1** into the
container image while `etc/bd/version-pin.toml` — and README, and INSTALL —
required **0.50.3 exactly**. The bead asked which it was: a deliberate,
unexplained difference, or a skew.

## It is a skew, and the comment says so itself

The constant's own justification was *"0.49.1 is the operator's pin on this
machine"*. That sentence was true until 2026-09-01, when the operator's ruling
**ranger-base-qrh1** moved the pin 0.49.1 → 0.50.3 (prerequisites
ranger-base-yeg1, execution ranger-base-8ufhn). Nothing was decided about the
image; the bump simply did not reach it.

Why it did not: ADR 0056 D5 and version-pin.toml's *step one of any lift*
paragraph both enumerate the places the pin is spelled — and both enumerate the
four **`--no-daemon`** spellings (`bdGlobalFlags`, `CageBdFlags`,
`verify-bd-pin.sh`, `queue-cutover.sh`). `CageBdVersion` is a fifth spelling of
a different thing: the **version**. No list named it, and no check reads it —
`make verify-bd-pin` asserts the pin against the *live box* (`bd version`,
`command -v bd`, the keg, live daemons) and never against a tracked source
file. So the skew had no detector at all, and lasted ~4 months until release
prep read the constant (docs/notes.d/ranger-base-by207.md).

This is the second time the same bump left copies behind: 291523c left three,
swept under ranger-base-5xhmz, and `bpPinnedVer`'s comment in
`internal/treepins/bdpin_qa_test.go` already records that. This was the fourth.

The comment's second clause — *"bd 1.2.x is the Dolt migration and cannot read
a 0.49 database, so a caged persona built against it could not claim or close
anything"* — argues for **the pin**, not for 0.49.1, and 0.50.3 satisfies it
(version-pin.toml: *"0.50.x still reads .beads/beads.db (SQLite)"*). It is also
two minors stale on its own facts: the Dolt default-init hazard landed at
**0.50.0** and the backend replacement at **0.51.0**, not at 1.2.x.

## Why one store makes it load-bearing rather than cosmetic

The container tier mounts the repo `:ro` and binds `{dir}/.beads` back over it
read-write — the one carve-out (ADR 0002's amendment via rangerhq-3nxk, ADR
0014 §4). So the image's bd and the host's bd write the **same**
`issues.jsonl`. ADR 0074 D1 removes the SQLite case from consideration
outright: over a store holding a SQLite database the tier is an unrealizable
gate, because a caged `--no-db` write is never imported and the next host flush
erases it, 100% of the time with no race. What is left is a no-db store, where
both binaries read and write that one JSONL file directly. Two bd versions over
one file is exactly the condition the pin exists to forbid.

The 0.49.1 image has one concrete hazard beyond the skew. bd 0.49.1
auto-spawns a per-repo daemon on **any** call and stops none — the whole
failure class in version-pin.toml's *WHY A PIN* paragraph. `CageBdFlags`
(`--no-db --no-daemon`) suppresses the dial, but `renderCageBd` returns `""` —
no wrapper, no flags — when the persona's own `deny:` already owns the `bd`
name, and the forms that deny lets through then reach the image's bare bd on
the ordinary PATH. On 0.49.1 that is a daemon started inside the container
against the carve-out mount; on 0.50.x there is no daemon code to start.

## What landed

- `internal/posse/cage.go`: `CageBdVersion` → `"v0.50.3"`, with the correction,
  its ruling, and the measurements in the comment. `CageBdPackage` gains a
  comment saying why its spelling must NOT be modernised (below).
- `internal/treepins/bdpin_qa_test.go`:
  `TestQABdPinTheCageImageCarriesThePinnedVersion` asserts
  `posse.CageBdVersion == "v" + bpPinnedVer`. Chained through `bpPinnedVer`
  rather than parsing the toml a second time, because
  `TestQABdPinDeclarationAndWiring` already holds the toml to that literal:
  toml → `bpPinnedVer` → `CageBdVersion` is three files and two pinned links,
  and a bump that misses any one of them reds. It is inside
  `make treepins-check`, which is a `make tree-check` and `make test`
  prerequisite, so no hand-written door was needed (ADR 0098 D4).
- `etc/bd/version-pin.toml`: a *THE PIN IS SPELLED TWICE* paragraph naming the
  second spelling and the pin that now holds it, so the next bump reads it.

## MEASURED 2026-12-27, this box (linux/amd64, go1.26)

**The bump installs.** Replicating `BuildCageImage`'s exact environment —
`CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOPATH=<staged> GOBIN= GOMODCACHE=<the
machine's>` — `go install github.com/steveyegge/beads/cmd/bd@v0.50.3` exits 0
in 13s and produces a bd. CGO-free is what the operator's own pinned binary
also is (INSTALL.md, *`--backend sqlite` is not a preference*, MEASURED
2026-11-07 on the release tarball **and** on a local build), so the image's
build and the host's tarball agree on backend behaviour and not merely on the
tag.

**The module path must stay pre-rename.** The beads repo moved
`steveyegge/beads` → `gastownhall/beads`, and
`TestPublicSurfacesNameTheBeadsRepoPostRename` holds README, INSTALL and
`www/index.html` to the new URL. `CageBdPackage` is an **import path**, not a
link, and the proxy serves v0.50.3 under both paths — but the `go.mod` it
serves for both declares `module github.com/steveyegge/beads`. So
`go install github.com/gastownhall/beads/cmd/bd@v0.50.3` is a module-path
mismatch, and the pre-rename spelling is the only one that builds. The pin
above now says so, so the obvious cleanup cannot be applied by mistake.

## Not verified, and not verifiable here

No caged seat has ever run on this instance. ADR 0074's *Live exposure today:
none* still holds — **MEASURED 2026-12-27**, re-taken rather than carried over,
because that ADR's reading was a different box: of the 11 PIDs under the
instance's agents dir, 6 set `cage: seatbelt` and 5 set no `cage:` key at all,
which defaults to `shims` (`DefaultCage`); none sets `cage: container` and none
declares `egress:`, which would imply it.

The engine fact **differs** from ADR 0074's, and only for the worse as a
verification route. There it was `docker info` failing outright. Here docker is
installed (`/usr/bin/docker`) and its API socket answers `permission denied` at
`unix:///var/run/docker.sock` from a caged seat — so a seat can neither build
the image nor run it, and cannot read 0.50.3 inside it even in principle. The
bump is the pin applied to a constant nothing on this box executes; a live
reading waits on an instance that runs the tier. Nothing here claims a darwin
reading either way.

## Not closed here

- ranger-base-1blsm
