//go:build posse_arm2

package posse

// QA pins for ranger-base-aabw9 / ADR 0092 D10.2-D10.4 — G12's THIRD source:
// the repos that reported themselves, re-probed, ours-and-stale only.
//
// THE PROCESS THESE PROTECT (ADR 0006 §7) is the operator who closes an
// install believing the push gate is live everywhere, reads a clean G12, and
// is right about every repo a LIST names and wrong about the checkout that is
// on no list. MEASURED 2026-12-26 (ranger-base-pk2fu): one such checkout on
// this box carried an old-render posse pre-push, no home declared it, no
// working tree of it sat under a walked root, and no instance's `posse
// status` named it. The sighting its own hooks leave (ranger-base-59sn2) is
// the only thing that can reach it, so a reader that silently stops looking
// is the whole defect coming back.
//
// AND THE OTHER HALF, which is why half these arms are about what does NOT
// raise a row. `~/.cache/posse` is write-granted to every caged seat
// (homeCacheGrants), so a record is a path a same-uid process can choose. The
// fence D10.2 draws is that a row costs more than a path: the repo must
// already hold a posse-marked hook whose bytes are not ours. A reader that
// raised a row for an uninstalled slot, a foreign hook or an absent directory
// would let any seat on the box aim a governance row at any directory it
// likes — and `posse status` is the surface whose whole question is "does
// anything need a human".
//
// THE ARMS, by what each one would catch:
//   - THE BEAD is the first: an undeclared clone, no tree under a walked
//     root, gone stale, sighted — one row, one slot, in the report and in
//     G12.
//   - FRESH is the wrong-arm control. A source that fires on every sighted
//     repo is not a detector, and every repo on this box is sighted.
//   - FOREIGN, UNINSTALLED and ABSENT are D10.2's three named exclusions,
//     one arm each. UNINSTALLED is the sharp one: it is exactly what the
//     WALK arm reports and what this one must not.
//   - DECLARED and WALK-FOUND are "do not say it twice". Both are reported
//     already, under headings that carry their own remedies.
//   - THE TICKER arm is D10.3's whole point: this source is read on the
//     identity sweep too, which is the ask the governance row runs on.
//   - THE REPO, NOT THE TREE: a record is written by a working tree and a
//     hooks dir belongs to a clone, so the reader resolves one to the other.
//   - plan.Repos is the fence on the other side: D9's install note prints a
//     `posse gates install-hooks <repo>` command, and no value from an
//     untrusted record may reach it.
//   - THE CAP is the bound on what a record-planting seat can make the
//     ticker pay, and the report says when it bound.
//   - THE PREDICATE TABLE is the fence written down once, over every verdict
//     the probe can return.
//
// XDG_CACHE_HOME IS ISOLATED EVERYWHERE (hsdSightable), and the App's reader
// seam is pointed at the same directory, so these pins drive the real writer
// and the real reader over one scratch store. Nothing here can read or write
// the box's own ~/.cache/posse/hook-sightings — a pin that seeded the
// operator's G12 with its own scratch repos would be this file putting rows
// in the report it exists to keep honest.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// hsdSightable points the App's reader seam (App.HookSightingsDir, set per
// test by hermetic) at the store the real WRITER will write, so a pin can
// call recordHookSighting and have the sweep read what it left.
//
// Both ends are asserted equal rather than assumed: the writer resolves its
// store from the environment and the reader from the seam, and two spellings
// of one directory is the one way this fixture could pass while measuring
// nothing.
func hsdSightable(t *testing.T, a *App) {
	t.Helper()
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	a.HookSightingsDir = filepath.Join(cache, "posse", hookSightingsRel)
	if got := hookSightingsDir(); got != a.HookSightingsDir {
		t.Fatalf("the writer's store is %s and the reader's seam is %s — this fixture would measure two directories", got, a.HookSightingsDir)
	}
	if err := os.MkdirAll(a.HookSightingsDir, 0o755); err != nil {
		t.Fatal(err)
	}
}

// hsdFixture is the shape D10 exists for: a home declaring one walled repo,
// an EMPTY session worktree root (so the walk arm finds nothing), a scratch
// sighting store, and one clone that is on neither list — not declared, and
// nowhere under a walked root.
// THE CLONE'S TEMP ROOT IS RESOLVED, here and in hsdGovFixture, and that is
// what makes the key arms portable (ranger-base-5aqfk, from
// ranger-base-xvmxg's triage). recordHookSighting writes the RESOLVED tree
// (`absResolve`, hooksighting.go) and the G12 key is `AbbrevHome(u.Dir)` over
// it, so a pin that composes the same key from the fixture's own spelling is
// comparing two names for one directory wherever an ancestor of the temp root
// is a link — darwin's `/var/folders/…` under `/var -> /private/var`.
// MEASURED 2026-12-29, macos-latest arm 2: the exact-key arm read
// `no G12 row … at key "hook-wall:prepare-commit-msg:/var/folders/…"` beside
// a row keyed at the `/private` spelling, while the report arm beside it
// stayed green because `strings.Contains` finds `/var/folders/…` inside
// `/private/var/folders/…`. Resolving here fixes both halves at the source
// rather than loosening the one assertion that is exact on purpose.
func hsdFixture(t *testing.T) (a *App, declared, outside string) {
	t.Helper()
	a, declared, _ = csFixture(t)
	hsdSightable(t, a)
	return a, declared, csClone(t, mustEval(t, t.TempDir()), "outside")
}

// hsdInstall puts this build's render in both slots of repo.
func hsdInstall(t *testing.T, a *App, repo string) {
	t.Helper()
	if _, _, _, err := a.InstallCommitGuardHook(repo); err != nil {
		t.Fatalf("install commit guard in %s: %v", repo, err)
	}
	if _, err := InstallPrePushHook(repo); err != nil {
		t.Fatalf("install pre-push in %s: %v", repo, err)
	}
}

// hsdAge installs this build's render and then ages the commit guard: one
// sentence of guidance deleted, so the marker survives, the file is still +x
// and still refuses, and only byte identity sees it. That is the regression
// this whole chain is about, and it leaves the PRE-PUSH slot current — which
// is what makes the one-slot assertions below mean something.
func hsdAge(t *testing.T, a *App, repo string) {
	t.Helper()
	hsdInstall(t, a, repo)
	p := hwsHook(t, repo, "prepare-commit-msg")
	body, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	stale := strings.Replace(string(body), "git diff --no-ext-diff HEAD -- <paths>", "git diff", 1)
	if stale == string(body) {
		t.Skip("render no longer carries the erba sentence this fixture ages")
	}
	if err := WriteExecutable(p, []byte(stale), 0o755); err != nil {
		t.Fatal(err)
	}
	if !ownsHook(stale, sharedIndexMarker) {
		t.Fatal("fixture no longer carries our marker — it would be read as foreign, which is the case the arm beside this one measures")
	}
}

// hsdForeign puts somebody else's hook in a slot: present, executable, and
// carrying no mark of ours.
func hsdForeign(t *testing.T, repo, slot string) {
	t.Helper()
	p := hwsHook(t, repo, slot)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteExecutable(p, []byte("#!/bin/sh\n# somebody else's hook\nexit 0\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

// hsdGovFixture is the G12 arm's own fixture, and it is a HerdrBackend
// rather than hsdFixture's bare App because the claim is about govern.go and
// not about the sweep: the row has to come out of ShopCheck, the function the
// cockpit's ticker and `posse status` both call. A pin that re-derived the
// key from the sweep value would be green over a govern.go with the sighted
// loop deleted, which is exactly the wiring D10.3 adds.
//
// Returns the backend and one undeclared clone, on no list, with the
// sighting store wired for the real writer.
func hsdGovFixture(t *testing.T) (*HerdrBackend, string) {
	t.Helper()
	b, _ := newTestBackend(t)
	govRepo(t, b)
	hsdSightable(t, b.App)
	return b, csClone(t, mustEval(t, t.TempDir()), "outside")
}

// ─── THE BEAD ───────────────────────────────────────────────────────────────

// A clone on NEITHER list, carrying a wall of ours gone stale, whose own hook
// has called this binary. Before this source its G12 reading was nothing at
// all: the declared sweep reads a config key it has none of, and the walk arm
// reads roots it sits under none of.
func TestQAHookSightingRaisesARowForAnUndeclaredStaleWall(t *testing.T) {
	a, _, outside := hsdFixture(t)
	hsdAge(t, a, outside)
	recordHookSighting(outside)

	s := a.SweepHookWall()
	if len(s.Sighted) != 1 {
		t.Fatalf("a sighted, undeclared, stale wall produced %d sighted row(s), want 1: %+v", len(s.Sighted), s.Sighted)
	}
	u := s.Sighted[0]
	if !samePath(u.Dir, outside) {
		t.Fatalf("the row names %s, want the sighted clone %s", u.Dir, outside)
	}
	// ONE SLOT. hsdAge leaves the pre-push slot carrying this build's
	// render, so a row for it would say this source raises rows per repo
	// rather than per degraded slot — and the governance key is (slot,
	// repo).
	if len(u.Slots) != 1 || u.Slots[0] != "prepare-commit-msg" {
		t.Fatalf("slots = %v, want the aged commit guard alone — the pre-push slot is this build's render", u.Slots)
	}
	if len(u.Degraded) != 1 || u.Degraded[0] == "" {
		t.Fatalf("the row carries no line to show: %+v", u)
	}
	// Neither of the other two sources may have taken it: this repo is on
	// no list, which is the whole premise.
	if s.Findings != 0 || s.Unwalled != 0 {
		t.Fatalf("findings=%d unwalled=%d, want 0/0 — the clone is declared by nobody and under no walked root", s.Findings, s.Unwalled)
	}

	out, found := hsdReport(t, a)
	if !found {
		t.Fatalf("the sweep printed a sighted row and reported no finding, so nothing downstream acts on it:\n%s", out)
	}
	if !strings.Contains(out, "hook wall · sighted (pin)") {
		t.Fatalf("the arm has no heading of its own, so a reader cannot tell which source said this:\n%s", out)
	}
	if !strings.Contains(out, AbbrevHome(outside)) {
		t.Fatalf("the report does not name the sighted clone:\n%s", out)
	}
	// HOW it was reached, quoted: a reader who cannot tell why an undeclared
	// repo is in this report cannot act on it.
	if !strings.Contains(out, "last seen running a hook in") {
		t.Fatalf("the row does not say the tree the record named, so nothing says why this repo is here:\n%s", out)
	}
}

// And the same row on the GOVERNANCE surface, keyed (slot, repo), which is
// D10.3's whole sentence: the reading lands in `posse status` and not only in
// a promote epilogue nobody is running.
func TestQAHookSightingReachesG12AsASlotKeyedRow(t *testing.T) {
	b, outside := hsdGovFixture(t)
	hsdAge(t, b.App, outside)
	recordHookSighting(outside)

	set := shopSet(t, govIn(t, b))
	key := "hook-wall:prepare-commit-msg:" + AbbrevHome(outside)
	g := findKey(set, key)
	if g == nil {
		t.Fatalf("no G12 row for the sighted clone at key %q: %v", key, set.Keys())
	}
	if g.ID != "G12" {
		t.Errorf("ID = %q, want G12", g.ID)
	}
	if g.Class != GovLane {
		t.Errorf("a degraded wall stops nothing — class = %s, want LANE", g.Class)
	}
	// The DETAIL is the probe's own line, so the row and the report cannot
	// disagree about what is wrong or what fixes it.
	if !strings.Contains(g.Detail, "install-hooks") {
		t.Errorf("the row's detail is not the probe's line — it names no remedy: %q", g.Detail)
	}
	// ONE SLOT: hsdAge leaves the pre-push carrying this build's render, and
	// the key is (slot, repo) so the two slots are two rows or neither is.
	if g2 := findKey(set, "hook-wall:pre-push:"+AbbrevHome(outside)); g2 != nil {
		t.Errorf("the pre-push slot carries this build's render and got a row anyway: %+v", *g2)
	}
}

// The control for the arm above, on the surface that matters most: an
// instance with no `beads_visibility:` and a sighted clone that is CURRENT
// raises nothing. `posse status` is the shop's all-clear, and a third source
// that fires on every repo whose hooks have run would end it permanently.
func TestQAHookSightingRaisesNoG12RowForAFreshWall(t *testing.T) {
	b, outside := hsdGovFixture(t)
	hsdInstall(t, b.App, outside)
	recordHookSighting(outside)

	if g := find(shopSet(t, govIn(t, b)), "G12"); g != nil {
		t.Errorf("a sighted repo carrying this build's render raised a governance row: %+v", *g)
	}
}

// THE TICKER, said as its own arm because it is the one thing D10.3 changed
// about WHEN a source is read. The walk arm is gated off the identity sweep
// on cost (a filesystem walk every 30s); this one is a bounded listing, and
// the governance row is the reader it exists for. A gate copied from
// sweepUndeclared would leave the fix out of the one surface that reads on a
// schedule, with every other pin here green.
func TestQAHookSightingIsReadOnTheIdentitySweepToo(t *testing.T) {
	a, _, outside := hsdFixture(t)
	hsdAge(t, a, outside)
	recordHookSighting(outside)

	s := a.SweepHookWallIdentity()
	if s.Scanned {
		t.Fatalf("the identity sweep walked the roots — that is the cost gate this arm must not have moved")
	}
	if len(s.Sighted) != 1 {
		t.Fatalf("the identity sweep read %d sighted row(s), want 1 — G12 ticks on this ask", len(s.Sighted))
	}
}

// ─── THE WRONG-ARM CONTROL ──────────────────────────────────────────────────

// Every repo on a live box is sighted, so a source that fires on a sighting
// is a source that fires on everything. This is the arm that makes every
// other one mean something.
func TestQAHookSightingRaisesNothingForAFreshWall(t *testing.T) {
	a, _, outside := hsdFixture(t)
	hsdInstall(t, a, outside)
	recordHookSighting(outside)

	s := a.SweepHookWall()
	if s.SightedRead != 1 {
		t.Fatalf("read %d record(s), want 1 — this arm must be reading the record it wrote", s.SightedRead)
	}
	if len(s.Sighted) != 0 {
		t.Fatalf("a sighted repo carrying this build's render raised %d row(s): %+v", len(s.Sighted), s.Sighted)
	}
	out, found := hsdReport(t, a)
	if found {
		t.Fatalf("a fresh sighted wall reported a finding:\n%s", out)
	}
	if strings.Contains(out, "hook wall · sighted") {
		t.Fatalf("the arm printed a heading over nothing — this report is read on every promote and every watch loop:\n%s", out)
	}
}

// ─── D10.2'S THREE EXCLUSIONS ───────────────────────────────────────────────

// FOREIGN. Something is at the dispatch path and it carries no mark of ours.
// A row here would be a governance row about a file posse did not write,
// bought by a record any same-uid process can plant — and the remedy the
// probe's line prescribes is a write installHook refuses to make anyway
// (ADR 0002 §3).
func TestQAHookSightingRaisesNothingForAForeignHook(t *testing.T) {
	a, _, outside := hsdFixture(t)
	hsdForeign(t, outside, "prepare-commit-msg")
	hsdForeign(t, outside, "pre-push")
	recordHookSighting(outside)

	s := a.SweepHookWall()
	if s.SightedRead != 1 {
		t.Fatalf("read %d record(s), want 1 — the fixture's record is not reaching the reader", s.SightedRead)
	}
	if len(s.Sighted) != 0 {
		t.Fatalf("a foreign hook raised %d sighted row(s) — the fence D10.2 draws is ours-and-stale ONLY: %+v", len(s.Sighted), s.Sighted)
	}
}

// UNINSTALLED, and this is the sharp one. It is EXACTLY what the walk arm
// reports — "no hook installed at all; run `posse gates install-hooks …`" —
// so the difference between the two arms is not the probe, it is what each
// source is allowed to conclude from it. A hook that ran and is now gone is a
// re-render or a removal, and neither is a degraded wall.
func TestQAHookSightingRaisesNothingForAnUninstalledSlot(t *testing.T) {
	a, _, outside := hsdFixture(t)
	recordHookSighting(outside)

	s := a.SweepHookWall()
	if s.SightedRead != 1 {
		t.Fatalf("read %d record(s), want 1", s.SightedRead)
	}
	if len(s.Sighted) != 0 {
		t.Fatalf("a repo with no hooks at all raised %d sighted row(s): %+v", len(s.Sighted), s.Sighted)
	}
	out, _ := hsdReport(t, a)
	if strings.Contains(out, "hook wall · sighted") {
		t.Fatalf("an empty hooks dir was reported through the sighted arm — that is the WALK arm's finding, over repos it can see:\n%s", out)
	}
}

// ABSENT. The record names a directory that is no longer there — the ordinary
// end of a scratch clone, and also what a planted record naming nothing at
// all looks like. No row, no panic, and the read still counts.
func TestQAHookSightingRaisesNothingForAnAbsentRepo(t *testing.T) {
	a, _, outside := hsdFixture(t)
	hsdAge(t, a, outside)
	recordHookSighting(outside)
	if err := os.RemoveAll(outside); err != nil {
		t.Fatal(err)
	}

	s := a.SweepHookWall()
	if s.SightedRead != 1 {
		t.Fatalf("read %d record(s), want 1 — a record whose repo has gone is still a record", s.SightedRead)
	}
	if len(s.Sighted) != 0 {
		t.Fatalf("a record naming an absent directory raised %d row(s): %+v", len(s.Sighted), s.Sighted)
	}
}

// MANAGED (ADR 0052 D1), which is not one of D10.2's three but is the same
// rule one layer up: git dispatches this repo's hooks from a path posse may
// not write, so there is no copy of ours there to be stale and a row would be
// a standing instruction to do the one thing that ADR forbids.
// THE FIXTURE IS A STALE WALL OF OURS AT THE MANAGED PATH, which is the only
// shape in which this skip is observable at all: an employer's own hooks read
// as FOREIGN and raise nothing through D10.2's fence anyway. So the arm plants
// an aged posse commit guard in the managed dir — the repo whose employer
// copied one in, or whose path was locked after an install — and asserts the
// skip against the row it would otherwise raise. The row is MEASURED first,
// with the directory writable, so a green verdict below cannot be a fixture
// that planted nothing.
func TestQAHookSightingSkipsAManagedHooksPath(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("running as root: a mode bit is not a wall for uid 0, so this fixture cannot be built")
	}
	a, _, outside := hsdFixture(t)
	hsdAge(t, a, outside)
	aged, err := os.ReadFile(hwsHook(t, outside, "prepare-commit-msg"))
	if err != nil {
		t.Fatal(err)
	}
	recordHookSighting(outside)

	managed := filepath.Join(t.TempDir(), "managed-hooks")
	if err := os.MkdirAll(managed, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := WriteExecutable(filepath.Join(managed, "prepare-commit-msg"), aged, 0o755); err != nil {
		t.Fatal(err)
	}
	csGit(t, outside, "config", "core.hooksPath", managed)

	// THE CONTROL, while the directory is still writable: this is a stale
	// wall of ours and the source says so.
	if s := a.SweepHookWall(); len(s.Sighted) != 1 {
		t.Fatalf("the fixture's stale wall at a WRITABLE hooks path raised %d row(s), want 1 — the assertion below would then be green over nothing: %+v", len(s.Sighted), s.Sighted)
	}

	if err := os.Chmod(managed, 0o555); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(managed, 0o755) })
	probe := filepath.Join(managed, ".hsd-probe")
	if err := os.WriteFile(probe, []byte("x"), 0o600); err == nil {
		os.Remove(probe)
		t.Skipf("%s is writable at mode 0555 — no managed path to classify here", managed)
	}

	if s := a.SweepHookWall(); len(s.Sighted) != 0 {
		t.Fatalf("a managed hooks path raised %d sighted row(s), each prescribing the one write ADR 0052 D1 forbids: %+v", len(s.Sighted), s.Sighted)
	}
}

// ─── DO NOT SAY IT TWICE ────────────────────────────────────────────────────

// A DECLARED repo is the declared sweep's, which judges it with the behavior
// half asked and can quote the operator's own config key in the remedy.
// Saying it again under a heading that calls it "on no list" would be the
// same wall reported as two findings with two different scopes.
func TestQAHookSightingDropsARepoTheDeclaredListNames(t *testing.T) {
	a, declared, _ := hsdFixture(t)
	hsdAge(t, a, declared)
	recordHookSighting(declared)

	s := a.SweepHookWall()
	if s.SightedRead != 1 {
		t.Fatalf("read %d record(s), want 1 — the subtraction must happen after the read, or the count lies", s.SightedRead)
	}
	if len(s.Sighted) != 0 {
		t.Fatalf("a declared repo was reported through the sighted arm as well: %+v", s.Sighted)
	}
	// And the declared arm still has it: a subtraction that swallowed the
	// finding outright would pass the assertion above.
	if s.Findings != 1 {
		t.Fatalf("the declared sweep reports %d finding(s) over its own stale wall, want 1: %+v", s.Findings, s.Repos)
	}
}

// A repo the WALK found is already reported, with its own trees quoted and
// its own scope sentence. The subtraction reads the walk's repos and not the
// records, so it holds for a clone the walk reached by a linked worktree the
// record never names.
func TestQAHookSightingDropsARepoTheWalkAlreadyFound(t *testing.T) {
	a, _, root := csFixture(t)
	hsdSightable(t, a)
	outside := csClone(t, t.TempDir(), "outside")
	csTree(t, outside, filepath.Join(root, "outside", "seat-1"), "seat-1")
	hsdAge(t, a, outside)
	recordHookSighting(outside)

	s := a.SweepHookWall()
	if len(s.Undeclared) != 1 {
		t.Fatalf("the walk found %d repo(s), want 1 — this arm is not reading the shape it claims", len(s.Undeclared))
	}
	if len(s.Sighted) != 0 {
		t.Fatalf("a repo the walk already reported was reported again as sighted: %+v", s.Sighted)
	}
}

// ─── THE REPO, NOT THE TREE ─────────────────────────────────────────────────

// A record is written by a working tree, and a hooks dir belongs to a CLONE:
// one install there covers every linked worktree. So the reader resolves the
// record's tree the way clonescan.go resolves one, and the row names the
// clone. A reader that probed the tree would ask about a `.git` FILE's
// directory and report the wrong path in a row whose key is that path.
func TestQAHookSightingResolvesARecordedWorktreeToItsClone(t *testing.T) {
	a, _, outside := hsdFixture(t)
	hsdAge(t, a, outside)
	// A linked worktree, nowhere near a walked root — so the only thing
	// that can reach this clone is the record, and the record names the
	// TREE.
	tree := filepath.Join(t.TempDir(), "seat-1")
	csTree(t, outside, tree, "seat-1")
	recordHookSighting(tree)

	s := a.SweepHookWall()
	if len(s.Sighted) != 1 {
		t.Fatalf("a record naming a linked worktree produced %d row(s), want 1: %+v", len(s.Sighted), s.Sighted)
	}
	if !samePath(s.Sighted[0].Dir, outside) {
		t.Fatalf("the row names %s, want the CLONE %s — the hooks dir is the clone's", s.Sighted[0].Dir, outside)
	}
	if !samePath(s.Sighted[0].Tree, tree) {
		t.Fatalf("the row quotes %s as the tree, want %s", s.Sighted[0].Tree, tree)
	}
}

// ─── THE FENCE ON THE OTHER SIDE ────────────────────────────────────────────

// D9's install note prints `posse gates install-hooks <repo>…` for the
// operator to type, and its repo list is upgradeHookWallRepos. No value out
// of an untrusted record may reach it: that would be a command line composed
// from a path any same-uid process can plant, handed to the one reader who
// types what it says. D10.3 says it in one clause — "upgradeHookWallRepos
// keeps reading Repos alone" — and this is the clause.
func TestQAHookSightingNeverReachesTheInstallNotesRepoList(t *testing.T) {
	a, declared, outside := hsdFixture(t)
	hsdAge(t, a, outside)
	recordHookSighting(outside)

	s := a.SweepHookWall()
	if len(s.Sighted) != 1 {
		t.Fatalf("the fixture raised %d sighted row(s), want 1 — nothing is under test here otherwise", len(s.Sighted))
	}
	repos := upgradeHookWallRepos(s)
	for _, r := range repos {
		if samePath(r, outside) {
			t.Fatalf("a sighted repo reached the install note's command line: %v", repos)
		}
	}
	if len(repos) != 1 || !samePath(repos[0], declared) {
		t.Fatalf("the note's repo list is %v, want the one declared repo %s", repos, declared)
	}
}

// ─── THE CAP ────────────────────────────────────────────────────────────────

// The store is write-granted to every caged seat, so the cost a record can
// buy the 30s governance ticker is bounded, and the bound is REPORTED. A cap
// that binds silently is a partial reading that looks complete, which is the
// bug this whole file is one layer of.
func TestQAHookSightingCapsTheReadAndSaysSo(t *testing.T) {
	a, _, outside := hsdFixture(t)
	hsdAge(t, a, outside)
	recordHookSighting(outside)
	// hookSightingsMax more records than the one real sighting, each naming
	// a directory that is not there — so the cap is the only thing this arm
	// can be measuring, and no probe cost rides on it.
	for i := 0; i < hookSightingsMax; i++ {
		// Names after the real record's, so the capped-out tail is the
		// filler and the arm still has a row to lose if the cap is wrong
		// in the other direction.
		name := filepath.Join(a.HookSightingsDir, "zz"+strings.Repeat("0", 12)+string(rune('a'+i%26))+string(rune('a'+i/26))+hookSightingSuffix)
		if err := os.WriteFile(name, []byte(filepath.Join(t.TempDir(), "gone")+"\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	s := a.SweepHookWall()
	if !s.SightedCapped {
		t.Fatalf("%d records did not bind the %d cap: read %d", hookSightingsMax+1, hookSightingsMax, s.SightedRead)
	}
	if s.SightedRead != hookSightingsMax {
		t.Fatalf("read %d record(s), want the cap %d", s.SightedRead, hookSightingsMax)
	}
	out, _ := hsdReport(t, a)
	if !strings.Contains(out, "the read STOPPED at") {
		t.Fatalf("the cap bound and the report does not say so, so a partial reading prints as a complete one:\n%s", out)
	}
}

// ─── THE PREDICATE ──────────────────────────────────────────────────────────

// The fence, written down once, over every verdict the probe can return.
// Three of these are the rows this source may raise and the rest are the
// silence it owes; the arms above measure the ones a fixture can build, and
// this one measures the ones it cannot (l3MemberGone, l3RedirectMismatch,
// l3Unnameable) and the whole set at a glance.
//
// A verdict APPENDED after this was written is false here until somebody
// decides otherwise, which is the conservative direction and is why this
// table is not asserted to be exhaustive: a sighting that raises nothing
// costs a reading, and one that raises a row nobody can justify costs the
// fence.
func TestQAHookSightingRowsAreOursAndStaleOnly(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		v    l3Verdict
		want bool
	}{
		{"l3Held — this render, nothing to say", l3Held, false},
		{"l3Uninstalled — no hook at all, D10.2's exclusion", l3Uninstalled, false},
		{"l3Foreign — not ours, D10.2's exclusion", l3Foreign, false},
		{"l3Stale — ours by marker, bytes old", l3Stale, true},
		{"l3MemberGone — our dispatcher, its member missing", l3MemberGone, true},
		{"l3RedirectMismatch — unreachable here, the probe takes a nil redirect", l3RedirectMismatch, false},
		{"l3Displaced — foreign with a name (bd's shim)", l3Displaced, false},
		{"l3OtherHome — ours by marker AND stamp, another home's render", l3OtherHome, true},
		{"l3Unnameable — no reading of the slot at all", l3Unnameable, false},
	} {
		if got := c.v.oursNotThisRender(); got != c.want {
			t.Errorf("%s: oursNotThisRender() = %v, want %v", c.name, got, c.want)
		}
	}
}

// ─── D10.4: THE RESIDUAL ────────────────────────────────────────────────────

// The report says what it still cannot see, and it says the SAME thing in
// every place it says it. D9's item 4 — "a checkout no home declares is read
// by nobody" — stopped being true the moment this source landed, and a report
// that keeps printing it tells its reader to go looking for a coverage hole
// that is now three conditions narrower.
//
// The clean path and the finding path both, because the clean line is the one
// a reader trusts and stops at, and the footer is the one a reader reaches.
func TestQAHookSightingNarrowsTheReportsResidual(t *testing.T) {
	a, _, outside := hsdFixture(t)

	clean, _ := hsdReport(t, a)
	hsdAge(t, a, outside)
	recordHookSighting(outside)
	finding, _ := hsdReport(t, a)

	for _, c := range []struct{ what, out string }{{"clean", clean}, {"finding", finding}} {
		if strings.Contains(c.out, "seen by nothing here") {
			t.Errorf("the %s path still prints D9's un-narrowed residual, which three sources ago was true:\n%s", c.what, c.out)
		}
		if !strings.Contains(c.out, "read by NONE of the three sources") {
			t.Errorf("the %s path does not state the residual of all three sources (ADR 0092 D10.4):\n%s", c.what, c.out)
		}
		// The four ways a sighting can be missing, which is the half only
		// this source added — each has a different answer and only the
		// operator can tell which one they are looking at.
		for _, frag := range []string{"ranger-base-i4c9y", "ranger-base-ihp7y", "stamped public", "cage granting no cache dir"} {
			if !strings.Contains(c.out, frag) {
				t.Errorf("the %s path's residual does not name %q — a reader cannot tell which of the four they have:\n%s", c.what, frag, c.out)
			}
		}
		// And it still names the way to narrow what a root list can buy.
		if !strings.Contains(c.out, "clone_roots:") {
			t.Errorf("the %s path's residual names no way to narrow it:\n%s", c.what, c.out)
		}
	}
}

// hsdReport renders the operator-facing report. A thin wrapper over hwsReport
// so every arm above spells the `where` the same way, which the heading
// assertions read.
func hsdReport(t *testing.T, a *App) (string, bool) {
	t.Helper()
	return hwsReport(t, a, "pin")
}
