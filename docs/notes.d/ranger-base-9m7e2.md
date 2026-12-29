## A relative hop was joined lexically, so the recorded hop named another file (ranger-base-9m7e2)

`gatesPathHops` (`internal/posse/gates.go`) records one stamp per link on a
`$PATH` element's own resolution chain, each named by the path that NAMES that
link, so `gatesPathHopsUnchanged` can re-`Lstat` it later. A relative target
has to be joined against something, and it was joined against
`filepath.Dir(cur)` — the link's directory **as spelled**.

`filepath.Join` Cleans. So a `..` in the target was collapsed LEXICALLY,
eating a component of `Dir(cur)` that may itself be a symlink, while the
kernel and `filepath.EvalSymlinks` resolve the directory FIRST and only then
climb. Whenever both halves are true — a `..` in the target, and a link
somewhere in the link's own directory path — the two name different files, and
the hop that got stamped was a file the chain never went through.

    base/slink      -> base/u/real
    base/u/real/mid -> ../other/bin      (the chain: base/u/other/bin)
    PATH element p  =  base/slink/mid
    recorded hop 1  =  base/other/bin    (lexical; an unrelated directory)

Found by holden verifying ranger-base-dko75, with the repro written as the pin
the fix needed. Both arms reproduced on ef0616cc.

### What it was worth

Two symptoms of the one mis-join, and which one you got turned on whether the
lexically joined path happened to EXIST.

**The stale answer, when it exists.** The walk reads it, the entry is cached,
and a re-point of the hop the chain really goes through moves nothing that
entry recorded. Validation answers TRUE, `gatesPathResolve` hands back the
pre-re-point resolution, and `isGatesPath` then reads false over a gates bin
dir and a child is handed it on PATH (ADR 0077 D2). That is
[ranger-base-9txiu](ranger-base-9txiu.md)'s own defect, surviving for this one
target shape.

**The walk that is never cached, when it does not.** This is the ORDINARY
case: there is usually no sibling of the symlinked directory for the lexical
climb to land on. `gatesPathHops` reports `unread`, `gatesPathResolve`
declines to cache — correctly, which is
[ranger-base-1tpq9](ranger-base-1tpq9.md)'s branch doing its job over a bad
input — and a fully resolvable element is re-walked on EVERY call. MEASURED
2026-12-29, crew box (linux 7.2.15, 16 cores, 27.2 GiB, go1.27.3-X:nodwarf5):
50 `EvalSymlinks` walks over 50 calls. That is once per bounded child posse
forks, which is the cost [ranger-base-aji0d](ranger-base-aji0d.md) removed.
1tpq9 did not cause this and its own branch is right.

**Reach on this box was nil.** The live PATH carries symlinked directory
COMPONENTS (mise `installs/<tool>/latest/bin`, and `/sbin -> usr/bin`) but no
relative `..` link sitting on top of one, so no element on it was in the class.
A `../lib/node_modules/.bin` style link under a `latest` symlink is the
ordinary npm/mise install shape, so the class was one install away.

### What landed

One resolve, on the cold walk only:

```go
if !filepath.IsAbs(target) {
        dir, err := filepath.EvalSymlinks(filepath.Dir(cur))
        if err != nil {
                return hops, true
        }
        target = filepath.Join(dir, target)
}
```

Resolve the directory, then join — which is the order the kernel and
`EvalSymlinks` use, and which is what the comment above `gatesPathHops` had
been claiming all along. The claim is now true; it also now says what the
wrong order was, because a reader who knows only the right one cannot tell
this comment from the one it replaced.

It costs one `EvalSymlinks` per relative hop, on the fill-time walk only, and
the caller is about to call `resolveLinks` over the same chain regardless — so
a warm call, which is the one that runs once per bounded child, pays nothing.
The error arm is unreachable in practice: `os.Readlink(cur)` just succeeded, so
the kernel resolved every component of `Dir(cur)`. It is reported as a stopped
walk for the same reason the `Lstat` below it is — a hop that cannot be named
cannot be stamped.

Recording the RESOLVED name rather than the spelled one also changes the hop
path for a relative target with no `..` in it, where the lexical join was
already correct. Both names reach the same link, so validation is unaffected;
the resolved name is if anything the stabler stamp, and hop 0 is still the
element as spelled, which is what catches a re-point of the directory link
itself.

### The pins

`internal/posse/gatespathresolve_qa_test.go` gains two, one per symptom —
holden's repro, kept as written apart from one assertion. 9txiu's and aji0d's
six are unchanged and green.

- `...SeesARepointedRelativeDotDotHop` — the stale answer. Plants the fixture
  above with `base/other/bin` PRESENT, resolves, re-points `base/u/other/bin`
  at a gates bin dir, and `gatesPathResolve` must follow. It asserts in the
  middle that the walk recorded at least two hops, so a reader cannot mistake
  it for the other arm's shape.
- `...CachesAnElementWithARelativeDotDotHop` — the walk. Same fixture with
  `base/other/bin` ABSENT, then 50 calls against `gatesPathWalked`, slack 4.
  Counted and not timed, for the reason the pin at the head of that file gives.

The repro as filed carried a third assertion — that hop 1 was NOT the path the
chain goes through, as a guard against a pin that measures nothing. It is
dropped: after the fix hop 1 IS that path, which is the whole of the fix, so
the guard and the fix cannot both hold.

Mutants, 2026-12-29. The lexical join (the behaviour before this) → both arms
red. `EvalSymlinks(cur)` instead of `EvalSymlinks(filepath.Dir(cur))` — resolve
the link itself rather than the directory it lives in → both arms red. Two not
run and left so: the error arm, which has no deterministic plant for the reason
above, and resolving only the FIRST relative hop of a chain, which needs two
relative `..` hops stacked and is a shape nothing on this box produces.

Both new pins resolve their temp root with `EvalSymlinks` before building
paths from it, because they compare `gatesPathResolve`'s answer — which is
`resolveLinks`, so already resolved — against paths built from that root. On
darwin the root is under `/var`, itself a link to `private/var`, so an
unresolved base makes the fixture's own `Fatalf` fire on the macos legs and
nowhere else.

### Not closed here

Nothing new. 9txiu's two residuals are unchanged and still named in
`gatesPathResolve`'s comment rather than guarded: a chain re-pointed to a
different path reaching the same inode with an identical stamp, and a hop the
fill-time walk could not read.
