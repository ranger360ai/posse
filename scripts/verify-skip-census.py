#!/usr/bin/env python3
"""Would a path rule have skipped this close's verify, and was that safe?

WHY THIS EXISTS (ranger-base-8ne4i, ADR 0006 §3a). verify-after files a
verify bead for every configured close. The operator asked for a
deterministic rule that skips the closes whose commits touch only prose or
tests, and for its price: how many verify slots it would have skipped over a
window, and whether any skipped close later produced a real finding (the
false-skip rate). This is that instrument, so the price can be re-run.

WHAT IT READS. The bead store's sqlite database READ-ONLY (first argument,
else $BEADS_DIR/beads.db) and the repo's `main` log (second argument, else
~/src/posse). Windows follow as FROM:TO dates. It never calls bd, never
writes, and prints only bead ids, classes and counts: no titles, so its
output can go on a public bead or notes fragment unedited.

THE CLASSES. Every verify-labelled close (code/devops, not itself `qa`) is
put in exactly one class, first match wins:

  label     a `security` or `vuln-private` label
  no-trail  no commit on main names the close
  cut       more commits name it than verify-after reads (10)
  code      some commit naming it touches a path outside the prose/test set
  prose     every path is prose (see RULES: wide or narrow)
  test      every path is `*_test.go` or under a testdata/ dir
  mixed     prose and test paths only, both present

  `.beads/` is ignored (bd's pre-commit hook stages it into every commit).
  Two rules are priced (RULES below). EXAMPLE is the ruling's example: wide
  prose (`*.md` anywhere) plus tests skip, over the close's OWN commits
  (subject starts with the id). SHIPPED is ADR 0006 §3a: narrow prose only
  (docs/notes.d/, docs/adr/*.md), every commit naming the id anywhere must be
  prose (what verify-after's `git log --grep` reads), and at least one of
  them must be the close's own.

WHAT "A FINDING" MEANS. LIVE: a non-qa bead filed discovered-from the verify
bead that answered the close, whose title or description names the close id.
A findings bundle that names none of its sources is attributed to all of
them only when the verify answered exactly one close. This is ADR 0006 §6's
live channel; recorded findings file nothing and are not counted.

This attribution OVER-COUNTS: a batch's bundle names all its sources, and
naming is not escaping. It is an upper bound to read by hand, never a
false-skip rate on its own — ADR 0006's §3a figures are the hand reading of
these rows (CENSUS_FLAGS=-v lists them).
"""
import os
import re
import sqlite3
import subprocess
import sys
from collections import defaultdict
from datetime import datetime

VERIFY_LABELS = {"code", "devops"}
ALWAYS_LABELS = {"security", "vuln-private"}
TRAIL_LIMIT = 10  # verifyCommitLimit
CLASSES = ["label", "no-trail", "cut", "code", "prose", "test", "mixed"]
# The two rules priced. EXAMPLE is the ruling's own example (prose and tests
# skip); SHIPPED is ADR 0006 §3a (prose only). PROSE is read two ways to
# match: the example's "*.md anywhere", and the shipped set, which is only
# docs/notes.d/ and docs/adr/*.md — a PID under examples/agents/ is markdown
# whose deny list a process reads, so "*.md" is not a prose test.
RULES = {
    "EXAMPLE": {"skip": {"prose", "test", "mixed"}, "prose": "wide", "trail": "OWN"},
    "SHIPPED": {"skip": {"prose"}, "prose": "narrow", "trail": "SHIP"},
}


def path_kind(p, prose):
    if p.startswith(".beads/"):
        return None
    if prose == "wide" and p.endswith(".md"):
        return "prose"
    if p.startswith("docs/notes.d/") or (p.startswith("docs/adr/") and p.endswith(".md")):
        return "prose"
    if p.endswith("_test.go") or "/testdata/" in "/" + p:
        return "test"
    return "code"


def ts(s):
    s = re.sub(r"(\.\d{6})\d+", r"\1", s)
    return datetime.fromisoformat(s.replace("Z", "+00:00"))


def main():
    db = sys.argv[1] if len(sys.argv) > 1 else os.path.join(os.environ["BEADS_DIR"], "beads.db")
    repo = sys.argv[2] if len(sys.argv) > 2 else os.path.expanduser("~/src/posse")
    windows = [w.split(":") for w in (sys.argv[3:] or ["2026-11-10:2026-11-24"])]

    con = sqlite3.connect(f"file:{db}?mode=ro", uri=True)
    con.row_factory = sqlite3.Row
    issues = {r["id"]: dict(r) for r in con.execute(
        "select id,title,description,closed_at from issues")}
    labels = defaultdict(set)
    for r in con.execute("select issue_id,label from labels"):
        labels[r["issue_id"]].add(r["label"])
    dfrom = defaultdict(set)  # parent -> children filed discovered-from it
    for r in con.execute("select issue_id,depends_on_id from dependencies where type='discovered-from'"):
        dfrom[r["depends_on_id"]].add(r["issue_id"])

    out = subprocess.run(["git", "-C", repo, "log", "main", "--since=2026-09-15",
                          "--diff-merges=first-parent", "--name-only",
                          "--format=%x00%H%x01%B%x02"], capture_output=True, text=True, check=True).stdout
    # Any token shaped like a bead id, kept only when this store holds it, so
    # the script carries no instance's prefix.
    tok = re.compile(r"\b[a-z][a-z0-9]*(?:-[a-z0-9]+)+\b")

    class IDs:
        @staticmethod
        def findall(s):
            return [x for x in tok.findall(s) if x in issues]

    idre = IDs
    trail = {"ANY": defaultdict(list), "OWN": defaultdict(list)}
    for chunk in out.split("\x00")[1:]:
        _, rest = chunk.split("\x01", 1)
        msg, files = rest.split("\x02", 1)
        files = [f for f in files.split("\n") if f.strip()]
        for i in set(idre.findall(msg)):
            trail["ANY"][i].append(files)
        m = tok.match(msg.lstrip())
        if m and m.group(0) in issues:
            trail["OWN"][m.group(0)].append(files)

    def classify(i, key, prose):
        if labels[i] & ALWAYS_LABELS:
            return "label"
        if key == "SHIP":
            # every commit naming it is read (a citation that touches code
            # makes it verify), and one of them must be the close's OWN
            if not trail["OWN"].get(i):
                return "no-trail"
            key = "ANY"
        t = trail[key].get(i, [])
        if not t:
            return "no-trail"
        if len(t) > TRAIL_LIMIT:
            return "cut"
        kinds = {path_kind(f, prose) for files in t for f in files} - {None}
        if "code" in kinds or not kinds:
            return "code" if kinds else "no-trail"
        return "mixed" if len(kinds) == 2 else kinds.pop()

    def is_verify(i):
        return "qa" in labels[i]

    def live(i):
        hits = set()
        for vb in dfrom[i]:
            if not is_verify(vb):
                continue
            answers = {x for x in idre.findall(issues[vb]["description"]) if x in issues and not is_verify(x)}
            for fb in dfrom[vb]:
                if is_verify(fb):
                    continue
                txt = issues[fb]["title"] + "\n" + issues[fb]["description"]
                if i in txt or answers == {i}:
                    hits.add(fb)
        return hits

    for frm, to in windows:
        f, t = ts(frm + "T00:00:00-05:00"), ts(to + "T00:00:00-05:00")
        closes = sorted(i for i, r in issues.items() if r["closed_at"] and f <= ts(r["closed_at"]) < t
                        and labels[i] & VERIFY_LABELS and not is_verify(i))
        verified = [i for i in closes if any(is_verify(c) for c in dfrom[i])]
        print(f"== window {frm} .. {to}: {len(closes)} verify-labelled closes, "
              f"{len(verified)} of them answered by a verify bead")
        for name, rule in RULES.items():
            SKIPPABLE = rule["skip"]
            print(f"  -- rule {name}: skips {'/'.join(sorted(SKIPPABLE))}, prose={rule['prose']}, "
                  f"trail={rule['trail']}")
            print(f"     {'class':9} {'closes':>6} {'verified':>8} {'w/LIVE':>6} {'rate':>6}")
            by = defaultdict(list)
            for i in closes:
                by[classify(i, rule["trail"], rule["prose"])].append(i)
            skip_n = skip_v = skip_hit = keep_v = keep_hit = 0
            for c in CLASSES:
                ids = by.get(c, [])
                v = [i for i in ids if i in verified]
                h = [i for i in v if live(i)]
                rate = f"{100.0 * len(h) / len(v):.0f}%" if v else "-"
                print(f"     {c:9} {len(ids):6} {len(v):8} {len(h):6} {rate:>6}")
                if c in SKIPPABLE:
                    skip_n += len(ids); skip_v += len(v); skip_hit += len(h)
                else:
                    keep_v += len(v); keep_hit += len(h)
            print(f"     SKIPPED {skip_n} of {len(closes)} closes ({100.0 * skip_n / max(1, len(closes)):.1f}%); "
                  f"verified closes a LIVE bundle names (an upper bound, read by hand) {skip_hit} of {skip_v} "
                  f"({100.0 * skip_hit / max(1, skip_v):.0f}%) against {keep_hit} of {keep_v} "
                  f"({100.0 * keep_hit / max(1, keep_v):.0f}%) for the closes kept")
            if "-v" in os.environ.get("CENSUS_FLAGS", ""):
                for c in sorted(SKIPPABLE):
                    for i in by.get(c, []):
                        print(f"       {c:6} {i} live={','.join(sorted(live(i))) or '-'}")
        print()


if __name__ == "__main__":
    main()
