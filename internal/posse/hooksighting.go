package posse

// ─── hook sightings: the copies report themselves (ADR 0092 D10.1) ───────────
//
// G12's two existing sources are lists somebody was told: `beads_visibility:`
// keys (the declared sweep) and the roots `clonescan.go` walks. MEASURED
// 2026-12-26 (ranger-base-pk2fu): a checkout that no home declares,
// with no working tree under any walked root, still carried an old-render
// posse pre-push, and no instance's `posse status` named it.
//
// THE FACT THIS RESTS ON, and it is why there is no third list. A posse hook
// is not inert text: it execs the installed binary from inside the repo it
// guards. Since ranger-base-i4c9y the pre-push calls `posse gates push-scan`
// on every push, whatever the stamp; since ranger-base-ihp7y the commit guard
// of a public-stamped repo calls `posse gates vuln-private-scan` on every
// commit that adds lines, and an unmarked repo is stamped public. So the
// copies G12 is looking for already call this binary, with their own repo as
// the cwd. The verbs write down that they were called; G12 (ranger-base-aabw9,
// D10.2-D10.4) reads the records and re-derives everything from them. No homes
// root (D8's refusal), no search root, no loop, no re-render.
//
// WHAT THIS FILE IS CAREFUL ABOUT, in the order it matters:
//
//   - NOTHING REACHES STDOUT. Stdout is both verbs' verdict channel — the
//     pre-push hook reads it to decide whether to refuse a push, and the
//     commit guard folds it into $posse_bad — so a byte printed here is a
//     push outage or a refused commit. A failure writes nowhere at all, not
//     even stderr: the verdict is the verb's whole job and a hint has no
//     business editing what a pusher reads.
//   - THE EXIT CODE NEVER MOVES. Nothing here returns an error, so no caller
//     can fold one into a verdict.
//   - A FAILED WRITE IS SILENT. An unwritable cache dir (a cage that grants
//     none, a container seat with its own $HOME) costs the sighting and
//     never the scan.
//   - THE RECORD IS WRITTEN WHATEVER THE VERDICT, and that is the point: a
//     copy that is fresh today goes stale at the next install without running
//     in between, which is exactly the reading G12 owes after an install.
//     So the call sits at the head of each verb, ahead of every early return.
//
// AND IT IS A HINT, NEVER A VERDICT (D10.2). `~/.cache/posse` is write-granted
// to every caged seat (homeCacheGrants), so a seat can plant a record. What a
// plant buys is a read-only identity probe of a directory that already holds a
// posse-marked hook — the bar the walk arm already accepts for anything under
// the worktree root, and D8's same-uid residual. The reader re-derives the
// repo root, skips a managed hooks path and runs its own identity probe; no
// value from here reaches a command line.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"
)

// hookSightingsRel is the directory under posseCacheDir() that holds them.
// Beside the suite slots and the upgrade lock because the thing all three are
// about is the BOX: one binary, installed once, serving every home on it
// (D9's subject).
const hookSightingsRel = "hook-sightings"

// hookSightingSuffix is on every record, and the temp file an atomic write
// leaves mid-rename carries a LEADING dot instead — so a reader globbing
// `*<suffix>` cannot pick up a half-written one, whatever order it lists the
// directory in.
const hookSightingSuffix = ".sighting"

// hookSightingTempPattern is what the atomic write hands os.CreateTemp, and
// its whole job is to render a name the reader's `*<suffix>` glob does NOT
// match: the suffix moves to the FRONT, behind a dot, and CreateTemp's `*`
// expands at the end. Both hookSightingSuffix's comment and hsgRecords' rest
// on that, and until ranger-base-c59mg it was an inline literal at the one
// call site — so spelling it `"*"+hookSightingSuffix`, which makes every
// half-written file visible to every reader, moved no pin's verdict. It is a
// named constant because that is what lets a pin assert the property instead
// of retyping the spelling (hooksighting_qa_test.go arm 9).
const hookSightingTempPattern = "." + hookSightingSuffix + "-*"

// hookSightingsMax bounds ONE read of the store (ADR 0092 D10.3), and the
// report says so when it binds — the walk arm's `Capped` rule, one source
// over, and for the walk's reason: a bound nobody can see is a partial
// reading that looks complete.
//
// 256 is a bound and not a measured size. One record is one REPO, so it is
// the count of distinct clones whose hooks have called this binary on one
// box, which was six at the census D10 rests on (MEASURED 2026-12-26,
// ranger-base-pk2fu) — but the store is write-granted to every caged seat
// (homeCacheGrants), so the number that matters is not how many repos this
// box has, it is how many records a process that is not the operator can
// make. The cap is what keeps the per-record identity probe from being an
// unbounded cost a seat can buy for the governance ticker.
const hookSightingsMax = 256

// readHookSightings reads the store back: one working tree per record, in
// record-name order, capped at hookSightingsMax with `capped` saying whether
// the cap bound.
//
// It takes the directory rather than resolving it, because its one caller
// resolves it through an App seam (App.HookSightingsDir) that exists so the
// readers in one test binary do not sweep one another's records. "" reads
// nothing, which is hookSightingsDir's own answer in a scrubbed environment.
//
// EVERY ERROR IS DROPPED, as it is on the writing side and for a narrower
// reason: a store that cannot be listed or a record that cannot be read is
// an ABSENT hint, and this source's whole contract is that a hint missing
// costs a reading and never a verdict. The reader that calls this re-derives
// everything from the line it gets back (sweepSighted), so a garbled record
// buys at most a probe of a directory that is not a repo.
//
// `os.ReadDir` returns its entries sorted by filename, which is what makes
// the cap take a stable set rather than whatever order the filesystem hands
// back — a cap that drops a different record each pass would make G12's rows
// flicker on a ticker.
//
// The suffix filter is also what skips a write caught mid-rename: the
// writer's temp file carries a LEADING dot and no trailing suffix, so a
// half-written record is invisible here whatever order the listing is in.
func readHookSightings(store string) (trees []string, capped bool) {
	if store == "" {
		return nil, false
	}
	ents, err := os.ReadDir(store)
	if err != nil {
		return nil, false
	}
	var names []string
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), hookSightingSuffix) {
			continue
		}
		names = append(names, e.Name())
	}
	if len(names) > hookSightingsMax {
		names, capped = names[:hookSightingsMax], true
	}
	for _, n := range names {
		b, err := os.ReadFile(filepath.Join(store, n))
		if err != nil {
			continue
		}
		// The FIRST line and nothing else. The record holds one line
		// today; reading only the first is what keeps a record that grows
		// a second one — or a truncated write a reader caught between a
		// rename that is not atomic on somebody's filesystem — from
		// becoming a path with a newline in it.
		line, _, _ := strings.Cut(string(b), "\n")
		if line = strings.TrimSpace(line); line != "" {
			trees = append(trees, line)
		}
	}
	return trees, capped
}

// hookSightingsDir is where the records live, or "" when this process has no
// cache dir to name (a scrubbed environment: posseCacheDir's own answer, and
// ExpandTilde's reason for it — an invented home makes every absolute path a
// child of it).
func hookSightingsDir() string {
	c := posseCacheDir()
	if c == "" {
		return ""
	}
	return filepath.Join(c, hookSightingsRel)
}

// hookSightingsStore is the directory the READER reads: the App's seam when
// it carries one, else the box's own store. The writer has no App — it runs
// inside the process a hook execs — so the seam binds one side only, which
// is all a test binary that shares a $HOME needs (App.HookSightingsDir).
func (a *App) hookSightingsStore() string {
	if a != nil && a.HookSightingsDir != "" {
		return a.HookSightingsDir
	}
	return hookSightingsDir()
}

// hookSightingName keys a record on the REPO and not on the tree: sha256 of
// the resolved repo root — the `--git-common-dir` answer, which every worktree
// of one repo shares — truncated to 16 hex digits, the width and the reason
// bdWriteLockPath already carries (a collision space this box's handful of
// repos will never fill, and two spellings of one repo are one record because
// the name is hashed from the resolved path).
//
// So thirty linked worktrees of one clone are ONE record, and the last of them
// to run a hook is the tree the record names. That is what the reader wants: a
// hooks dir is the repo's, a working tree is only how something got there.
func hookSightingName(repo string) string {
	sum := sha256.Sum256([]byte(repo))
	return hex.EncodeToString(sum[:])[:16] + hookSightingSuffix
}

// recordHookSighting writes down that a hook of the repo holding dir called
// this binary. dir is the verb's cwd, which for a hook is the top of the
// working tree (git chdirs there before it runs one).
//
// EVERY ERROR IS DROPPED, deliberately and at every step: see this file's
// header. The function returns nothing because there is nothing a caller could
// honestly do with a failure.
//
// THE REPO IS RESOLVED THE WAY clonescan.go RESOLVES IT (repoRootOfTree), not
// the way hookRepo asks git. Two reasons, and the second is the one that
// decided it: (1) the reader re-derives the repo root with that same function,
// so a writer asking a different question would key records the reader cannot
// reconcile; (2) repoRootOfTree reads `.git` and `commondir` as FILES, where
// hookRepo spends two `git rev-parse` subprocesses — and this runs on every
// commit that adds a line. The answer is the same path: `--git-common-dir`,
// with a trailing `.git` dropped.
//
// A dir that is not the top of a working tree records NOTHING. One stat buys
// it, and it keeps the store — which the reader reads under a cap — free of
// rows for a hand-typed verb in a directory no hook will ever run in. A hook's
// own cwd always passes it.
func recordHookSighting(dir string) {
	store := hookSightingsDir()
	if store == "" {
		return
	}
	tree := absResolve(dir)
	if !gitEntryPresent(filepath.Join(tree, ".git")) {
		return
	}
	body := []byte(tree + "\n")
	path := filepath.Join(store, hookSightingName(absResolve(repoRootOfTree(tree))))
	// THE STEADY STATE IS THIS READ AND NOTHING ELSE. A repo whose hooks run
	// fifty times a day holds the same line every time, so the common path is
	// one open-and-read and no write at all — which is also what keeps a
	// record's mtime from turning into a liveness claim nobody pinned.
	if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, body) {
		return
	}
	if err := os.MkdirAll(store, 0o755); err != nil {
		return
	}
	// Temp plus rename, in the SAME directory — a rename is only atomic
	// within a filesystem — so a reader sees the old line or the new one and
	// never half of either.
	f, err := os.CreateTemp(store, hookSightingTempPattern)
	if err != nil {
		return
	}
	tmp := f.Name()
	if _, err := f.Write(body); err != nil {
		f.Close()
		os.Remove(tmp)
		return
	}
	if err := f.Close(); err != nil {
		os.Remove(tmp)
		return
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
	}
}
