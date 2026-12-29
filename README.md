# posse — the Ranger work-system harness

**posse** is the business harness of the Ranger work system: it
knows who your agents are (personas), what environment they run in (env sets),
how they launch (recipes), and what they should work on (beads). It is built
on shared substrates rather than competing with them:

```
posse        the harness (bespoke, this repo)
             personas · env sets · recipes · dispatch · cockpit
  │
  ├─ beads   work substrate — dependency-aware task graph, agent mail,
  │          project memory        github.com/gastownhall/beads (bd)
  │
  ├─ herdr   presentation & oversight — seats, live agent state
  │  or Rex  (working/blocked/idle). One per instance (ADR 0076):
  │          herdr.dev · superlogical.com/rex
  │
  └─ agent runtimes — claude code, codex, grok, bob, … (interchangeable labor)
```

Sessions are seats in whichever multiplexer the instance runs — herdr
workspaces, or Rex sessions on a `multiplexer: rex` home (`posse
new/attach/kill`). Work is submitted through the session's agent (`posse
prompt --wait`), and ready work comes from the repo's beads database (`posse
ready`). The cockpit (`posse cockpit`) is a herdr plugin pane: sessions sorted
blocked-first, with the ready queue beneath. It stays herdr's, so a Rex
instance reads the fleet through `posse list` and `posse status` (ADR 0080).
See [DIRECTION.md](DIRECTION.md) for the architecture and
[NOTES.md](NOTES.md) for how it works.

Persona design credits the [DISCOVER framework](https://discover-framework.ai/): the Persona Intent Document ([ADR 0001](docs/adr/0001-persona-intent-documents.md)) takes its name and its persona · intent · tools · guardrails · metrics binding from that framework's Specify artifact.

## Status

- **Released:** `v0.6.0` (2026-12-28); **main** is the product and the tag
  is cut from it. [CHANGELOG.md](CHANGELOG.md) is written for someone
  deciding whether to upgrade.
- **Outside-in reviews:** [ranger-base-b0fsz](docs/notes.d/ranger-base-b0fsz.md)
  and [ranger-base-vuosd](docs/notes.d/ranger-base-vuosd.md).
- **Questions:** [github.com/ranger360ai/posse/issues](https://github.com/ranger360ai/posse/issues).

## Requirements

- **a multiplexer, with its server running — herdr or Rex, one per
  instance** (ADR 0076): [herdr](https://herdr.dev) ≥ 0.8, the default, or
  [Rex](https://superlogical.com/rex), which is in beta. The choice is the
  `multiplexer:` key in the instance config, and the one thing it changes is
  where agent state comes from — herdr watches the screen; on Rex the
  *runtime* reports its own through Rex's `program_status` protocol, which
  narrows what may launch there (claude, codex and grok report; bob is
  herdr-only). `posse gates <persona>` prints this instance's lists.
- [beads](https://github.com/gastownhall/beads) (`bd`) for the work graph —
  **0.50.3 exactly**; anything from 0.51 up — brew's `beads` included —
  does not read `.beads/beads.db` at all
- Go ≥ 1.26 to build (`make build`); two Go dependencies
  (`golang.org/x/sys`, `golang.org/x/term`)
- **on Linux, [bubblewrap](https://github.com/containers/bubblewrap)
  (`bwrap`) for the `seatbelt` cage tier** — that tier is the OS-enforced
  file wall, and it is realized by `bwrap` on Linux and by `sandbox-exec`
  (built in) on macOS, so on Linux it is the one requirement that is a
  *package* (ADR 0080 D14/D18). posse resolves `bwrap` on PATH and then asks
  the kernel for a mount namespace; where either answer is no, a persona
  declaring `cage: seatbelt` is reported `cage seatbelt is not available on
  this host/build` and dispatch refuses the launch rather than running it
  unwalled. **No version is enforced** — the probe is what decides, so a
  build too old for the flags posse types is refused by it rather than by a
  number. The measurements in this tree were taken against **0.13.1**;
  that is the version it has been tested at, not a floor.
  `posse gates <persona>` prints the tier as `seatbelt (bwrap)` here.

Neither substrate — the multiplexer or bd — ships with posse and neither is
optional: `posse new` dies on its first call if the multiplexer this instance
names is not installed. [INSTALL.md §1](INSTALL.md) is where to get both,
pins and reasons included, and where `bwrap` is typed too.

`(herdr-native)` in `posse version` is the implementation lineage — the
herdr-native rewrite that replaced the tmux-era one, see
[DIRECTION.md](DIRECTION.md) — and not a statement about which multiplexer
you have to run.

## Quick start

Standing up a **new instance** from scratch — build, `RHQ_HOME`, crew,
queue, first dispatch — is [INSTALL.md](INSTALL.md). The short form:

```sh
make build                       # dev build of the working tree → bin/posse-go
make install                     # clean build of HEAD, then promote → ~/.local/bin/posse
export PATH="$HOME/.local/bin:$PATH"   # ← where the line above wrote it
posse init                       # seed $RHQ_HOME (default ~/.config/posse) from the
                                 # examples: examples/ beside the binary when that
                                 # is a seed tree, else the copy embedded at build time
mkdir -p ~/code/myproj           # --dir must exist; point it at a project of yours
posse new myproj --dir ~/code/myproj --cmd claude   # a PLAIN PANE: no persona.
                                 # `posse init` seeds no crew, so there is none to name
                                 # yet. The persona launch is `posse new <session>
                                 # --agent <persona>` — INSTALL.md §7 and §10
posse list                       # live agent state per session
posse prompt myproj "fix the failing test" --wait
make link-plugin                 # register the cockpit with herdr (runs the installed posse)
```

`make install` writes to `~/.local/bin` (`BINDIR=…` overrides), which is on no
default macOS or Linux `PATH` — Debian's `.profile` prepends it only when the
directory already existed at login, and `make install` creates it mid-session.
Skip that export and `make install` exits 0 with `installed: …/posse` and the
next command is `posse: command not found`; the target says so on stderr when
it happens. Put the line in your shell's rc file, not just this shell.

Without a checkout the binary installs from the module path — and lands in a
directory your shell does not search:

```sh
go install github.com/ranger360ai/posse/cmd/posse@latest
export PATH="$(go env GOPATH)/bin:$PATH"   # ← where the line above wrote it
posse init
```

`go install` writes to `$GOBIN`, or to `$(go env GOPATH)/bin` when `GOBIN` is
unset — normally `~/go/bin`, which is on no default macOS or Linux `PATH`.
Skip that second line and the very next command is `zsh: command not found:
posse`, with the install itself having exited 0. Put it in your shell's rc
file, not just the current shell. That binary carries the seed tree embedded,
so `posse init` needs no repo beside it. `@latest` resolves to the newest
release tag — currently `v0.6.0` — which trails `main`, so what installs is
the tag, not the tree whose README you are reading. That build says so:
`posse version` prints `0.6.0`, the tag it came from, where a `go install` of
a later commit prints `0.6.0+<sha>`.

**The bare number is the `go install` route's render and no other**
(ranger-base-orzjg). A binary you *download* — the GitHub release tarball, or
the Homebrew tap, whose three-command sequence is
[INSTALL.md §2](INSTALL.md) and not this page — prints
`0.6.0+<sha>` at that very same tag. Both are right and they are the same
tag: the release build stamps the commit it was cut from and `go install`
stamps nothing, so a `go install` binary falls back to its own build info,
which at this source's exact tag collapses to the tag rather than saying it
twice. The release side's sha is load-bearing, not decoration — `posse gates`
reads it to name which walls that release carries. `make install` stays the
path for a fleet, because a fleet wants the exact commit.

`posse version` prints `0.6.0+<sha>[-dirty]` for a build made here, and the
cockpit header shows the same, so "which build is live" is one glance. The
sha comes from the Makefile's `-ldflags` stamp, or, for a build made any
other way, from the binary's own build info (ranger-base-bzu). `make
build` never touches the live binary; only `make install` does, and that
target is denied to fleet personas in `.claude/settings.json` — a human
promotes.

Personas share this checkout, so the working tree usually holds somebody's
unfinished edits. `make install` therefore never builds the working tree: it
checks HEAD out into a throwaway `git worktree`, builds there, and stamps that
sha — so the promoted binary is always a commit you can name, and never
carries (or fails on) an in-flight edit. Uncommitted paths are listed on
stderr when this happens; commit them and re-run if they belong in the build.
`make release` does the same build without promoting, and `BINDIR=…` overrides
the install location. Outside a git repo the build refuses rather than produce
an unidentifiable binary.

**The prose has the same promotion step** (ADR 0015). `posse promote <dir>`
copies the constitution — `agents/`, `config.yaml`, `recipes/`, `runtimes/`,
`skills/` — out of a repo **at a commit** into `$RHQ_HOME`, and records
`{source, sha, sha256 per file}` in `promoted.json` beside it. Every launch
re-hashes the promoted set against that manifest: a dispatched session
refuses on a mismatch, an interactive one warns DEGRADED, and re-promoting
clears it. So an edited PID is a draft until somebody ratifies it, and what
gets ratified is a diff — promote prints `git diff <last promoted>..HEAD`
over those five paths before writing anything (`--dry-run` prints it and
stops). Like `make install`, it is a human's: every shipped PID denies
`Bash(posse promote:*)` and promote refuses under a persona env marker. It
never touches `envs/` (gitignored secret values — no commit to promote
from), `state/`, or `personas/`.

## Testing

**Tree pins.** Some tests in this repository have the repository itself as
their fixture. They read the tree — source, docs, Makefile, the ADRs — and
fail when a decision we wrote down has stopped being true: the notes index
lists every fragment, every ADR that names a source file names one that
exists, no shipped file names a person where it should name a role. Elsewhere
these are called *architecture fitness functions* or *architecture tests*
(ArchUnit is the usual example; Go's own `deps_test.go` is an older one).

`make tree-check` runs every one of their fast doors in about a minute and
`make test` is the whole suite. [CONTRIBUTING.md](CONTRIBUTING.md) is the
first-contributor path and says what the suite costs;
[internal/treepins/README.md](internal/treepins/README.md) describes the
pins and lists the doors.

---

The original Ghostty + tmux session manager lives on the **tmux-reference**
branch, kept as the reference implementation.
