//go:build !posse_arm2 && !posse_arm3

package posse

// QA pins for ranger-base-qoamy — ADR 0080 D17's render, the pure function
// from the L2 lists to a bwrap argv.
//
// EVERY ARM RUNS ON DARWIN, which is the point of the render being pure: the
// function stats a fixture tree and appends strings, so the only thing the
// host decides is whether the fixture is there. The mechanism it renders for
// is Linux's and no arm here puts a wall up — that is D18's live arm and the
// probe's (docs/adr/0080-bwrap-tier.probe.sh).
//
// WHAT MAKES THESE WORTH PINNING RATHER THAN READING. Four of the five
// failure modes in this file are SILENT at the mechanism:
//
//  1. mount ORDER. bwrap applies mounts in argv order and a later mount
//     covers an earlier one, so a nested grant emitted before its container
//     is buried and the seat silently loses the narrower grant. Nothing
//     refuses it; the argv is well-formed either way.
//  2. a mount NOT RENDERED for a path that is not there yet. A deny whose
//     path the session can still create is a hole that opens the first time
//     it does, and every signal at launch says the wall went up.
//  3. a prep step of the wrong KIND. The prep list is the one part of the
//     wall that happens outside it: the launcher makes these paths on the
//     host, in the SHARED repo, in the seat's name. A `mkdir -p` at a path
//     its producer means as a FILE is silent at launch and loud later in
//     somebody else's git — `could not lock config file` for every reader of
//     that repo, with commit and status still working (ranger-base-ppnds).
//     The carve-out is the only thing that can tell the kinds apart, because
//     an absent path's shape cannot be stat'd.
//  4. a writable FILE. B8 measured that an atomic replace of a bound file is
//     refused, which is ranger-base-cypy1's lost-write failure WITH the
//     grant in place — exit 0, the CLI printing that it saved, the file
//     unchanged. The render refuses so that it cannot be reached.
//  5. and the one that is loud: a path posse could not stat. Pinned anyway,
//     because the tempting spelling (os.IsNotExist alone) turns it into
//     case 2.

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

// bwTree makes a fixture tree and answers its resolved root plus a joiner.
// Resolved, because every path BwrapArgs is handed in production has been
// through absResolve already (SeatbeltWritable, SeatbeltCarveOut) and the
// renderer deliberately does not resolve a second time — a fixture spelled
// /var/folders/... where the tree is at /private/var/folders/... would be
// testing a resolution this function does not do.
func bwTree(t *testing.T, dirs []string, files []string) (string, func(...string) string) {
	t.Helper()
	root := absResolve(t.TempDir())
	// bwAt and not `at`: cmd/testparallel resolves a called NAME against every
	// `at := func(...)` in the package, and one of those reaches the plan-clock
	// package var blindT — so every t.Parallel test here is reported as
	// reaching that var and goes UNCLEARED, which is exactly what
	// qcwDiffLines' own comment (canonicalwall_qa_test.go) records. A unique
	// name is the honest fix; a parallelOK line naming blindT would clear a
	// reason these tests do not have.
	bwAt := func(parts ...string) string { return filepath.Join(append([]string{root}, parts...)...) }
	for _, d := range dirs {
		if err := os.MkdirAll(bwAt(d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, f := range files {
		if err := os.MkdirAll(filepath.Dir(bwAt(f)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(bwAt(f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root, bwAt
}

// bwJoin renders an argv as one line, for an assertion that is about the
// ORDER of two mounts rather than about the whole render.
func bwJoin(argv []string) string { return strings.Join(argv, " ") }

// bwPrep renders the prep list the same way, so a table row can name it.
func bwPrep(prep []PrepStep) []string {
	var out []string
	for _, s := range prep {
		out = append(out, s.String())
	}
	return out
}

// ─── the base ────────────────────────────────────────────────────────────────

// D17 item 1, in its exact order and with nothing else in it. The base is
// the one part of the argv that is the same at every seat, and it is also
// what bwrapApplyProbeArgv predicts — a host that refuses --ro-bind / /
// refuses every render of this function, which is why the probe is shaped
// like it (bwrap.go).
func TestBwrapArgsRendersD17Base(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"proj"}, nil)

	argv, prep, err := BwrapArgs(bwAt("proj"), nil, SeatbeltCarveOut{})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"--die-with-parent",
		"--ro-bind", "/", "/",
		"--dev-bind", "/dev", "/dev",
		// ranger-base-racfc: a child user namespace, rendered and not left
		// to the bwrap build; the /proc/<host pid>/root guard
		// (ranger-base-di8da) rests on it
		"--unshare-user",
		"--chdir", bwAt("proj"),
		// ranger-base-ludpp: the agent and bus addresses, always
		"--unsetenv", "DBUS_SESSION_BUS_ADDRESS",
		"--unsetenv", "SSH_AUTH_SOCK",
		"--unsetenv", "GPG_AGENT_INFO",
	}
	if bwJoin(argv) != bwJoin(want) {
		t.Fatalf("base argv =\n  %v\nwant\n  %v", argv, want)
	}
	if len(prep) != 0 {
		t.Fatalf("a render with no grants asked the launcher for %v", bwPrep(prep))
	}
}

// The flags D17's Alternatives rejected, each for a thing the seat needs from
// the host: its own pids (a seat kills them and checkorphans reads the box's
// table), egress (the container tier's), the shared TMPDIR paths, and a
// controlling terminal for the TUI. An assertion of ABSENCE, so it is written
// against the flag SPELLINGS rather than against a count — and it is the arm
// that would catch a later bead reaching for a namespace flag to close
// something else.
//
// `--proc` HAS A SECOND REASON SINCE ADR 0096 D2, and it is the one a later
// bead will meet. D17 left the flag out to keep the host's pid namespace; ADR
// 0096 measured what putting it back would BUY and what it would cost, and
// decided the render does not change. So this row now holds a decision that
// was argued on its merits and rejected, not only an omission: the exit hatch
// (ADR 0096) names re-pricing five `/proc/<pid>` knobs on same-uid host
// processes as the price of flipping it.
//
// AND A `--bind` WHOSE DESTINATION IS /proc, because that is THE SAME MOUNT
// (ADR 0096's table, arms B and D: with the pid namespace shared, bwrap
// 0.13.1's `--proc /proc` does not mount a new procfs — it produces a
// read-write recursive bind of the host's, same device `0:24`, byte-identical
// mountinfo lines). A never-list that named only the flag would pass a render
// that spelled the rejected mount the other way, and the `--bind` spelling is
// the one a later bead would reach for: bwrap's fallback to a host bind is a
// BUILD behaviour, the same reason ranger-base-racfc spells `--unshare-user`
// explicitly rather than trusting what this build decides. Written as a PAIR
// and not as a flag, because `--bind` itself is how every write grant
// renders: the fixture's own grants carry it twice.
func TestBwrapArgsNeverUnsharesWhatTheSeatNeeds(t *testing.T) {
	t.Parallel()
	root, bwAt := bwTree(t, []string{"proj", "state"}, []string{"cred"})

	argv, _, err := BwrapArgs(bwAt("proj"),
		[]string{bwAt("proj"), bwAt("state")},
		SeatbeltCarveOut{Deny: []string{bwAt("state", "gates")}, DenyRead: []string{bwAt("cred")}})
	if err != nil {
		t.Fatal(err)
	}
	for _, never := range []string{"--unshare-pid", "--unshare-net", "--unshare-all", "--proc", "--tmpfs", "--new-session"} {
		for _, a := range argv {
			if a == never {
				t.Fatalf("%s is in the render (ADR 0080 D17 and ADR 0096 D2, Alternatives rejected): %v", never, argv)
			}
		}
	}
	// The mount-shape arm: any bind-like flag whose DESTINATION is /proc.
	//
	// The DESTINATION and not the source, because the destination is what the
	// seat then reads — `--ro-bind /proc /proc` is the same widening with one
	// knob shut, and a bind of something else ONTO /proc is a stranger one
	// still. Scanned over the whole argv and not the base, so a grant list
	// that reached /proc through a later shape reds here too.
	//
	// All ten of bwrap 0.13.1's bind spellings and not the three this render
	// emits today (`--bind`, `--ro-bind`, `--dev-bind`): the subject is what a
	// later bead might TYPE, and every one of these takes its destination as
	// the argument after next. The flags that make a mount of their own at a
	// destination — `--proc`, `--dev`, `--tmpfs`, `--mqueue`, `--overlay` —
	// are deliberately not here. `--proc` is on the never-list above, and a
	// `--tmpfs /proc` is not this widening but the opposite one: an empty
	// procfs that blinds the seat, which is D17's own reason for keeping the
	// host's and would be its own bead.
	for i, a := range argv {
		switch a {
		case "--bind", "--bind-try", "--bind-fd", "--bind-data",
			"--ro-bind", "--ro-bind-try", "--ro-bind-fd", "--ro-bind-data",
			"--dev-bind", "--dev-bind-try":
			if i+2 < len(argv) && argv[i+2] == "/proc" {
				t.Fatalf("%s mounts %s onto /proc, which is the mount ADR 0096 D2 rejects spelled the other way (its table, arms B and D): %v",
					a, argv[i+1], argv)
			}
		}
	}
	_ = root
}

// A render with no session dir — `posse gates <persona>` asks about a persona
// and not about a launch — omits --chdir rather than passing it "". bwrap
// would refuse an empty argument, so this is the difference between a surface
// that prints a wall and one that prints an error.
func TestBwrapArgsWithNoCwdOmitsChdir(t *testing.T) {
	t.Parallel()
	argv, _, err := BwrapArgs("", nil, SeatbeltCarveOut{})
	if err != nil {
		t.Fatal(err)
	}
	for i, a := range argv {
		if a == "--chdir" {
			t.Fatalf("--chdir rendered with no cwd, argument %q: %v", argv[i+1:], argv)
		}
		if a == "" {
			t.Fatalf("an empty argument at %d: %v", i, argv)
		}
	}
}

// ─── shape 1: the write grants ───────────────────────────────────────────────

// Shallowest first, which is the whole of what the order has to buy: the
// container is mounted before the nested grant, or the nested mount is buried
// under it and the seat silently loses the narrower grant. The fixture is the
// shape every dispatched session has — cwd and cwd/.beads — plus a third
// grant that sorts between them, so the arm measures an ORDER and not a pair.
func TestBwrapArgsBindsWriteGrantsShallowestFirst(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"proj/.beads", "proj/.git", "state"}, nil)

	// Handed deepest-first, so a renderer that preserved input order fails.
	argv, prep, err := BwrapArgs(bwAt("proj"),
		[]string{bwAt("state"), bwAt("proj", ".git"), bwAt("proj", ".beads"), bwAt("proj")},
		SeatbeltCarveOut{})
	if err != nil {
		t.Fatal(err)
	}
	line := bwJoin(argv)
	for _, p := range []string{bwAt("proj"), bwAt("proj", ".beads"), bwAt("proj", ".git"), bwAt("state")} {
		if !strings.Contains(line, "--bind "+p+" "+p) {
			t.Fatalf("no rw bind of %s:\n%s", p, line)
		}
	}
	// The containment pairs, each asserted as a position: this is the claim,
	// and "they are all present" is not.
	for _, pair := range [][2]string{
		{bwAt("proj"), bwAt("proj", ".beads")},
		{bwAt("proj"), bwAt("proj", ".git")},
	} {
		if strings.Index(line, "--bind "+pair[0]+" ") > strings.Index(line, "--bind "+pair[1]+" ") {
			t.Fatalf("%s is mounted after %s, which buries it:\n%s", pair[0], pair[1], line)
		}
	}
	if len(prep) != 0 {
		t.Fatalf("grants that are all there asked for prep: %v", bwPrep(prep))
	}
}

// A grant that is not there yet. seatbelt granted such paths before they
// existed (resolveExisting) and bwrap cannot bind a source that is not there,
// so the launcher makes it — and the mount is still rendered, because the
// grant is real the moment the prep runs.
func TestBwrapArgsPrepsAMissingWriteGrant(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"proj"}, nil)
	missing := bwAt("proj", ".beads")

	argv, prep, err := BwrapArgs(bwAt("proj"), []string{bwAt("proj"), missing}, SeatbeltCarveOut{})
	if err != nil {
		t.Fatal(err)
	}
	if got := bwPrep(prep); len(got) != 1 || got[0] != "mkdir -p "+missing {
		t.Fatalf("prep = %v, want one mkdir of %s", got, missing)
	}
	if prep[0].Kind != PrepMkdirAll || prep[0].Why == "" {
		t.Fatalf("step = %+v; a prep step with no reason beside it is a host write nobody can check", prep[0])
	}
	if !strings.Contains(bwJoin(argv), "--bind "+missing+" "+missing) {
		t.Fatalf("the missing grant was prepped and not mounted: %v", argv)
	}
}

// B8: a writable entry that is a regular FILE is refused, naming the file.
// The two entries in today's writable set that reach here are the two the
// next beads remove upstream — claude's config file (D19) and git's ref leaf
// with its .lock sibling (D20) — so this error is what makes those beads
// prerequisites of a launch rather than improvements to one.
//
// And the render refuses WHOLE: no argv, no prep. A partial render plus an
// error is a thing a caller can use by accident.
func TestBwrapArgsRefusesAWritableRegularFile(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"proj"}, []string{"claude.json"})
	file := bwAt("claude.json")

	argv, prep, err := BwrapArgs(bwAt("proj"), []string{bwAt("proj"), file}, SeatbeltCarveOut{})
	if err == nil {
		t.Fatalf("a writable regular file rendered a wall: %v", argv)
	}
	if !strings.Contains(err.Error(), file) {
		t.Fatalf("the refusal does not name the file: %v", err)
	}
	// The remedy, not just the refusal: an operator reading this has to know
	// that the answer is a narrower writable set and not a wider wall.
	for _, want := range []string{"not a directory", "D19", "D20"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("the refusal does not say %q: %v", want, err)
		}
	}
	if argv != nil || prep != nil {
		t.Fatalf("a refused render returned argv %v and prep %v", argv, bwPrep(prep))
	}
}

// ─── shape 2: the denies ─────────────────────────────────────────────────────

// The deny goes over the grant that contains it, which is last-match-wins at
// the other mechanism: SBPL puts the deny block after the allow block, bwrap
// puts the ro-bind after the bind. An order assertion and not a presence one,
// for the same reason as the nesting arm above.
func TestBwrapArgsRoBindsEachDenyOverItsGrant(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"proj/agents", "state/gates"}, nil)

	argv, prep, err := BwrapArgs(bwAt("proj"),
		[]string{bwAt("proj"), bwAt("state")},
		SeatbeltCarveOut{Deny: []string{bwAt("state", "gates"), bwAt("proj", "agents")}})
	if err != nil {
		t.Fatal(err)
	}
	line := bwJoin(argv)
	for _, d := range []string{bwAt("proj", "agents"), bwAt("state", "gates")} {
		if !strings.Contains(line, "--ro-bind "+d+" "+d) {
			t.Fatalf("no read-only bind of %s:\n%s", d, line)
		}
	}
	// Every write grant is mounted before every deny: the deny is the later
	// statement at this mechanism exactly as it is at the other.
	lastBind := strings.LastIndex(line, "--bind "+bwAt("state")+" ")
	if firstDeny := strings.Index(line, "--ro-bind "+bwAt("proj", "agents")+" "); firstDeny < lastBind {
		t.Fatalf("a deny is mounted before a write grant, so the grant buries it:\n%s", line)
	}
	if len(prep) != 0 {
		t.Fatalf("denies that are all there asked for prep: %v", bwPrep(prep))
	}
}

// A deny whose path is not there and whose containing grant IS: the session
// can create it, so an unmounted name is a hole that opens the first time it
// does. The launcher makes it as an empty directory and the mount goes over
// that.
func TestBwrapArgsPrepsAMissingDenyInsideAGrant(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"proj", "state"}, nil)
	deny := bwAt("state", "gates")

	argv, prep, err := BwrapArgs(bwAt("proj"), []string{bwAt("proj"), bwAt("state")},
		SeatbeltCarveOut{Deny: []string{deny}})
	if err != nil {
		t.Fatal(err)
	}
	if got := bwPrep(prep); len(got) != 1 || got[0] != "mkdir -p "+deny {
		t.Fatalf("prep = %v, want one mkdir of %s", got, deny)
	}
	if !strings.Contains(bwJoin(argv), "--ro-bind "+deny+" "+deny) {
		t.Fatalf("the created deny was not mounted: %v", argv)
	}
}

// And the other half, which is what keeps the arm above from being "mkdir
// every deny": a deny no grant contains cannot be brought into being from
// inside the wall, so it is neither created on the host nor mounted. The
// launcher runs as the seat's user and outside the namespace — every prep
// step is a real write on the box in the seat's name, so a step with no
// reason is a directory posse leaves behind for nothing.
func TestBwrapArgsRendersNothingForAMissingDenyOutsideEveryGrant(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"proj"}, nil)
	deny := bwAt("elsewhere", "promoted")

	argv, prep, err := BwrapArgs(bwAt("proj"), []string{bwAt("proj")},
		SeatbeltCarveOut{Deny: []string{deny}})
	if err != nil {
		t.Fatal(err)
	}
	if len(prep) != 0 {
		t.Fatalf("a deny nothing can create was created anyway: %v", bwPrep(prep))
	}
	if strings.Contains(bwJoin(argv), deny) {
		t.Fatalf("a deny whose source does not exist was mounted — bwrap would refuse this argv: %v", argv)
	}
	if _, err := os.Stat(deny); !os.IsNotExist(err) {
		t.Fatalf("the render touched the tree: %s exists (%v)", deny, err)
	}
}

// The EXISTING half of the same rule (ranger-base-166va). A deny that is
// there and that no grant overlaps sits under the read-only base already, so
// a read-only bind of it over itself adds no wall — and a mount over a name
// is what a host rename detaches. The shape is a linked worktree's: the
// common dir's objects, logs and the worktree's own dir are granted, its
// `config` is denied, and the host rewrites that config by lock-and-rename at
// every hire, reap and land check. Rendered and watched, each of those killed
// a seat that could not write the file either way.
//
// The other direction is still a wall: a deny that CONTAINS a grant lands on
// top of it and closes it, so it renders and is watched.
//
// MUTATION-CHECKED: deleting the skip arm in BwrapArgs reds the first half;
// dropping its grantInside condition reds the second.
func TestBwrapArgsRendersNothingForAnExistingDenyNoGrantOverlaps(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t,
		[]string{"wt", "common/objects", "common/worktrees/wt", "shut/open"},
		[]string{"common/config"})
	config := bwAt("common", "config")
	shut, open := bwAt("shut"), bwAt("shut", "open")

	argv, _, watched, err := bwrapArgsWatched(bwAt("wt"),
		[]string{bwAt("wt"), bwAt("common", "objects"), bwAt("common", "worktrees", "wt"), open},
		SeatbeltCarveOut{Deny: []string{config, shut}})
	if err != nil {
		t.Fatal(err)
	}
	line := bwJoin(argv)
	if strings.Contains(line, config) {
		t.Fatalf("a deny under the read-only base and inside no grant was mounted over its name, which a host rename detaches:\n%s", line)
	}
	for _, w := range watched {
		if w.Path == config {
			t.Fatalf("wall-watch holds the seat to a deny that renders no mount: %v", watched)
		}
	}
	if !strings.Contains(line, "--ro-bind "+shut+" "+shut) {
		t.Fatalf("a deny that contains a grant was dropped, which reopens the grant under it:\n%s", line)
	}
	if !wallWatchListed(watched, shut) {
		t.Fatalf("the deny that contains a grant renders a mount and is not watched: %v", watched)
	}
}

// THE DIVERGENCE ARM (and the reason BwrapArgs asks "is the deny inside a
// write grant" rather than D17's literal "is its nearest EXISTING ancestor
// inside a write grant").
//
// The two readings disagree on exactly one shape, and every render of this
// fleet's can have it: a write grant that does not exist yet, which is every
// absent member of the write set, since the prep step `mkdir -p`s each one.
// Here state/ is a grant and is absent, state/gates is a deny, and the deny's
// nearest existing ancestor is the root, which no grant covers — so D17's
// letter renders no mount while the grant one line above is about to be
// created and bound rw. The session could then make state/gates and write in
// it, behind a wall that reported success.
//
// THE PAIR IS THIS TEST'S, NOT POSSE'S, and it is constructed here on
// purpose. It was posse's own when this arm was written — on a fresh home
// a.StateDir was a grant with a.StateDir/gates denied inside it — and
// ranger-base-6akzw took posse's state dir out of SeatbeltWritable, so that
// deny now sits under no grant and BwrapArgs skips it (bwrap.go's DIVERGED
// note says the same). The rule is unchanged and so is this arm: a pin that
// read posse's current lists would go green the day a list moved, which is
// the day it is most worth asserting.
//
// MUTATION-CHECKED: implementing the letter (nearest existing ancestor) reds
// this arm alone and leaves every other arm in this file green.
func TestBwrapArgsPrepsAMissingDenyInsideAMissingGrant(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"proj"}, nil)
	grant, deny := bwAt("state"), bwAt("state", "gates")

	argv, prep, err := BwrapArgs(bwAt("proj"), []string{bwAt("proj"), grant},
		SeatbeltCarveOut{Deny: []string{deny}})
	if err != nil {
		t.Fatal(err)
	}
	if got := bwPrep(prep); len(got) != 2 || got[0] != "mkdir -p "+grant || got[1] != "mkdir -p "+deny {
		t.Fatalf("prep = %v, want the grant then the deny inside it", got)
	}
	line := bwJoin(argv)
	if !strings.Contains(line, "--ro-bind "+deny+" "+deny) {
		t.Fatalf("a deny inside a grant that is about to be created got no mount — the session can make it:\n%s", line)
	}
	if strings.Index(line, "--bind "+grant+" ") > strings.Index(line, "--ro-bind "+deny+" ") {
		t.Fatalf("the deny is mounted before the grant that contains it:\n%s", line)
	}
}

// A deny that is not there, is inside a grant, and whose PRODUCER means it as
// a FILE: neither created nor mounted, where every other missing-deny-inside-a-
// grant above is `mkdir -p`'d and mounted.
//
// This is ranger-base-ppnds' half of that verify's finding 1, and the arm the
// mkdir escaped through: `mkdir -p` was this loop's answer for every absent
// deny, and several Deny entries are file paths that are absent on every
// healthy repo — `<gitdir>/config.lock`, `config.worktree`,
// `config.worktree.lock`. The step runs on the host, outside the namespace,
// in the SHARED repo, and a directory at `config.lock` makes `git config`
// die with `could not lock config file` for every reader of that repo while
// commit and status go on working, so it is found late and nowhere near
// here. A session cannot clear it either: the path is behind the wall it is
// denied.
//
// Both halves in one table, because each alone is satisfied by a renderer
// that is wrong in the other direction: a renderer that mkdirs everything
// passes the directory row, and one that renders nothing for any missing deny
// passes the file row (and would quietly undo
// TestBwrapArgsPrepsAMissingDenyInsideAGrant's whole subject).
func TestBwrapArgsRendersNothingForAMissingFileShapedDeny(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name      string
		fileKind  bool
		wantPrep  []string
		wantMount bool
	}{
		// The control, and it is the same path in the same grant: what
		// decides is the producer's statement about the KIND and nothing
		// else about the render.
		{"a directory-shaped deny is made and mounted", false, []string{"mkdir -p %s"}, true},
		{"a file-shaped deny is neither", true, nil, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			_, bwAt := bwTree(t, []string{"proj", "gitdir"}, nil)
			deny := bwAt("gitdir", "config.lock")
			carve := SeatbeltCarveOut{Deny: []string{deny}}
			if tc.fileKind {
				carve.DenyFile = []string{deny}
			}

			argv, prep, err := BwrapArgs(bwAt("proj"), []string{bwAt("proj"), bwAt("gitdir")}, carve)
			if err != nil {
				t.Fatal(err)
			}
			var want []string
			for _, w := range tc.wantPrep {
				want = append(want, strings.ReplaceAll(w, "%s", deny))
			}
			if got := bwPrep(prep); !reflect.DeepEqual(got, want) {
				t.Fatalf("prep = %v, want %v", got, want)
			}
			if mounted := strings.Contains(bwJoin(argv), deny); mounted != tc.wantMount {
				t.Fatalf("mounted = %v, want %v:\n%s", mounted, tc.wantMount, bwJoin(argv))
			}
			// The render touches nothing either way — the prep list is a
			// REQUEST to the launcher — so this is what says the file row
			// leaves no empty file behind for `git config` to trip over, and
			// that the directory row's mkdir is still the launcher's to make.
			if _, err := os.Stat(deny); !os.IsNotExist(err) {
				t.Fatalf("the render itself created %s (%v)", deny, err)
			}
		})
	}
}

// FileShaped is a statement about a path in Deny and about no other list: an
// entry that is not in Deny denies nothing, and marking one changes nothing
// about the grants, the Keep files or the read masks. Asserted because the
// field is a second list beside the one that carries the mount order, which
// is exactly the shape a later reader could start treating as a list of its
// own.
func TestBwrapArgsFileShapedOnlySpeaksForTheDenyList(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"proj"}, nil)
	grant, keep, mask := bwAt("proj", "state"), bwAt("proj", "shell.log"), bwAt("proj", "cred.json")
	if err := os.WriteFile(mask, []byte("{}"), 0o600); err != nil {
		t.Fatal(err)
	}
	carve := SeatbeltCarveOut{Keep: []string{keep}, DenyRead: []string{mask}}
	marked := carve
	marked.DenyFile = []string{grant, keep, mask}

	argv, prep, err := BwrapArgs(bwAt("proj"), []string{bwAt("proj"), grant}, carve)
	if err != nil {
		t.Fatal(err)
	}
	mArgv, mPrep, mErr := BwrapArgs(bwAt("proj"), []string{bwAt("proj"), grant}, marked)
	if mErr != nil {
		t.Fatal(mErr)
	}
	if bwJoin(argv) != bwJoin(mArgv) || !reflect.DeepEqual(bwPrep(prep), bwPrep(mPrep)) {
		t.Fatalf("marking a grant, a Keep file and a read mask file-shaped moved the render:\n argv  %s\n       %s\n prep  %v\n       %v",
			bwJoin(argv), bwJoin(mArgv), bwPrep(prep), bwPrep(mPrep))
	}
	// And the grant's own missing-path arm is untouched: shape 1 still mkdirs
	// what it cannot stat, which is the residual bwrap.go names (D19 and D20
	// remove its live file-shaped members, and a `state_dir:` declaration
	// cannot say the kind the way a Deny producer can).
	if got, want := bwPrep(prep), []string{"mkdir -p " + grant, "touch " + keep}; !reflect.DeepEqual(got, want) {
		t.Fatalf("prep = %v, want %v", got, want)
	}
}

// Seal renders NOTHING, and this is the arm that says so rather than a
// comment: the renderer ignoring one of its four inputs is otherwise
// indistinguishable from a renderer that forgot it.
//
// It is a decision with two measurements under it (B3, B4). At L2 the seal
// exists because a subpath deny is a statement about a PATH, so a rename
// carries the denied tree out from under its own deny; a mount is a statement
// about a mount POINT, and renaming a mountpoint or an ancestor is refused.
//
// Asserted as "the render is byte-identical with the seal and without it",
// which is stronger than grepping for the path: the seal's directories are
// also grants, so their names are in the argv either way.
func TestBwrapArgsRendersNothingForSeal(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"proj/agents", "state/gates"}, nil)
	writable := []string{bwAt("proj"), bwAt("state")}
	carve := SeatbeltCarveOut{Deny: []string{bwAt("proj", "agents"), bwAt("state", "gates")}}

	bare, barePrep, err := BwrapArgs(bwAt("proj"), writable, carve)
	if err != nil {
		t.Fatal(err)
	}
	sealed := carve
	sealed.Seal = []string{bwAt("proj"), bwAt("state"), bwAt("elsewhere")}
	withSeal, sealPrep, err := BwrapArgs(bwAt("proj"), writable, sealed)
	if err != nil {
		t.Fatal(err)
	}
	if bwJoin(bare) != bwJoin(withSeal) {
		t.Fatalf("the seal changed the argv:\n  without %v\n  with    %v", bare, withSeal)
	}
	if len(barePrep) != 0 || len(sealPrep) != 0 {
		t.Fatalf("the seal asked the launcher for %v (control %v)", bwPrep(sealPrep), bwPrep(barePrep))
	}
}

// ─── Keep: the session's own audit trail ─────────────────────────────────────

// The two logs are bound back rw OVER the deny that closed the gates dir, and
// as files: --bind and not --ro-bind, because an append to a bound file is an
// in-place write, which is the one thing B8 does not touch (B8 is a rename).
// Under sandbox-exec they are created on first append from inside the cage; a
// bind has no such move, so the launcher makes them.
func TestBwrapArgsBindsKeepFilesBackOverTheDeny(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"proj", "state/gates/dev"}, []string{"state/gates/dev/refusals.log"})
	gates := bwAt("state", "gates")
	have, missing := bwAt("state", "gates", "dev", "refusals.log"), bwAt("state", "gates", "dev", "shell.log")

	argv, prep, err := BwrapArgs(bwAt("proj"),
		[]string{bwAt("proj"), bwAt("state"), bwAt("state", "gates", "dev")},
		SeatbeltCarveOut{Deny: []string{gates}, Keep: []string{have, missing}})
	if err != nil {
		t.Fatal(err)
	}
	line := bwJoin(argv)
	for _, f := range []string{have, missing} {
		if !strings.Contains(line, "--bind "+f+" "+f) {
			t.Fatalf("no rw bind of the audit log %s:\n%s", f, line)
		}
		// Read-only would be the same wall with the record lost: both are
		// appended to from INSIDE the namespace.
		if strings.Contains(line, "--ro-bind "+f+" "+f) {
			t.Fatalf("the audit log %s is bound read-only:\n%s", f, line)
		}
	}
	// After the deny, or the deny buries it and the session's own refusals
	// log is unwritable behind a wall that reported success.
	if strings.Index(line, "--ro-bind "+gates+" ") > strings.Index(line, "--bind "+have+" ") {
		t.Fatalf("a Keep file is mounted before the deny it is re-allowed over:\n%s", line)
	}
	// Only the missing one is created, and as a FILE.
	if got := bwPrep(prep); len(got) != 1 || got[0] != "touch "+missing {
		t.Fatalf("prep = %v, want one touch of %s", got, missing)
	}
	if prep[0].Kind != PrepTouch || prep[0].Why == "" {
		t.Fatalf("step = %+v", prep[0])
	}
}

// A DIRECTORY at a Keep path is refused. The Keep list is two literal files
// (SeatbeltCarveOut), and binding a directory there would hand the session
// back the tree the deny just closed — a wider wall than anything asked for,
// and one no reader could spot in the argv. Fail-closed, which is the tier's
// own direction.
func TestBwrapArgsRefusesADirectoryAtAKeepPath(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"proj", "state/gates/refusals.log"}, nil)
	keep := bwAt("state", "gates", "refusals.log")

	argv, prep, err := BwrapArgs(bwAt("proj"), []string{bwAt("proj"), bwAt("state")},
		SeatbeltCarveOut{Deny: []string{bwAt("state", "gates")}, Keep: []string{keep}})
	if err == nil {
		t.Fatalf("a directory at a Keep path rendered a wall: %v", argv)
	}
	if !strings.Contains(err.Error(), keep) {
		t.Fatalf("the refusal does not name the path: %v", err)
	}
	if argv != nil || prep != nil {
		t.Fatalf("a refused render returned argv %v and prep %v", argv, bwPrep(prep))
	}
}

// ─── shape 5: the credential read masks ──────────────────────────────────────

// /dev/null over the file, so a read gets no bytes. A MISSING one renders
// nothing and asks for no prep: creating another runtime's credential path to
// mask it would be posse writing into a store that is not its business, and
// the residual is stated rather than closed (D17 Consequences — a credential
// mask is a snapshot at launch, and parity names each missing file).
func TestBwrapArgsMasksEachExistingDenyReadAndSkipsTheRest(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"proj"}, []string{"codex/auth.json"})
	have, missing := bwAt("codex", "auth.json"), bwAt("grok", "auth.json")

	argv, prep, err := BwrapArgs(bwAt("proj"), []string{bwAt("proj")},
		SeatbeltCarveOut{DenyRead: []string{have, missing}})
	if err != nil {
		t.Fatal(err)
	}
	line := bwJoin(argv)
	if !strings.Contains(line, "--ro-bind /dev/null "+have) {
		t.Fatalf("no /dev/null mask over %s:\n%s", have, line)
	}
	if strings.Contains(line, missing) {
		t.Fatalf("a mask was rendered over a path that is not there — bwrap would refuse this argv:\n%s", line)
	}
	if len(prep) != 0 {
		t.Fatalf("the read mask asked the launcher to create something: %v", bwPrep(prep))
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatalf("the render created %s (%v)", missing, err)
	}
}

// ─── the whole render, and its order ─────────────────────────────────────────

// One fixture carrying every shape, pinned as the EXACT argv. The per-shape
// arms above each measure one claim; this one measures the thing no single
// claim is: the five groups in D17's order, with the prep list in the order
// the launcher must run it.
//
// The prep ordering here is load-bearing and is why the list is a list: the
// Keep file lives inside a DENY directory that is itself not there yet, so
// its touch can only succeed after that deny's mkdir, which can only succeed
// after the grant above it. Three steps, in that order, from three different
// shapes.
func TestBwrapArgsRendersTheFiveShapesInD17Order(t *testing.T) {
	t.Parallel()
	root, bwAt := bwTree(t,
		[]string{"proj/.beads", "proj/agents", "state"},
		[]string{"codex/auth.json", "grok/auth.json", "grok/config.toml"})
	cwd := bwAt("proj")

	writable := []string{bwAt("proj"), bwAt("proj", ".beads"), bwAt("state"), bwAt("fresh")}
	carve := SeatbeltCarveOut{
		Deny: []string{bwAt("proj", "agents"), bwAt("state", "gates"), bwAt("elsewhere", "promoted")},
		Seal: []string{bwAt("proj")},
		Keep: []string{bwAt("state", "gates", "refusals.log")},
		// Three credential literals and two stores masked as directories
		// (ranger-base-a8qfg): codex's is masked as a FILE because no store
		// of its covers it, grok's is covered by the tmpfs over its store,
		// and bob's store is not there at all — which is the shape this
		// whole arm of the wall exists for.
		DenyRead:    []string{bwAt("codex", "auth.json"), bwAt("grok", "auth.json"), bwAt("bob", "settings", "auth-secrets.json")},
		ReadMaskDir: []string{bwAt("grok"), bwAt("bob")},
	}

	argv, prep, err := BwrapArgs(cwd, writable, carve)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"--die-with-parent",
		"--ro-bind", "/", "/",
		"--dev-bind", "/dev", "/dev",
		"--unshare-user",
		"--chdir", cwd,
		// ranger-base-ludpp: the agent and bus addresses, always
		"--unsetenv", "DBUS_SESSION_BUS_ADDRESS",
		"--unsetenv", "SSH_AUTH_SOCK",
		"--unsetenv", "GPG_AGENT_INFO",
		// shape 1, shallowest first
		"--bind", bwAt("fresh"), bwAt("fresh"),
		"--bind", bwAt("proj"), bwAt("proj"),
		"--bind", bwAt("proj", ".beads"), bwAt("proj", ".beads"),
		"--bind", bwAt("state"), bwAt("state"),
		// shape 2 — elsewhere/promoted is in no grant, so no mount
		"--ro-bind", bwAt("proj", "agents"), bwAt("proj", "agents"),
		"--ro-bind", bwAt("state", "gates"), bwAt("state", "gates"),
		// Keep, back over the deny above it
		"--bind", bwAt("state", "gates", "refusals.log"), bwAt("state", "gates", "refusals.log"),
		// shape 5c, the stores as directories, shallowest first; grok's
		// config.toml comes back read-only under its own tmpfs
		"--tmpfs", bwAt("bob"),
		"--tmpfs", bwAt("grok"),
		"--ro-bind", bwAt("grok", "config.toml"), bwAt("grok", "config.toml"),
		// shape 5, the file masks — and only the literal that no store's
		// tmpfs covers, because a /dev/null inside one would only make its
		// name on the seat's own empty directory
		"--ro-bind", "/dev/null", bwAt("codex", "auth.json"),
	}
	if bwJoin(argv) != bwJoin(want) {
		t.Fatalf("argv =\n  %s\nwant\n  %s", strings.ReplaceAll(bwJoin(argv), root, "R"), strings.ReplaceAll(bwJoin(want), root, "R"))
	}
	wantPrep := []string{
		"mkdir -p " + bwAt("fresh"),
		"mkdir -p " + bwAt("state", "gates"),
		"touch " + bwAt("state", "gates", "refusals.log"),
		// bob's store, which a tmpfs needs as a directory and which nothing
		// on this fixture box has created — an empty mount point and never
		// the credential file itself (ranger-base-a8qfg)
		"mkdir -p " + bwAt("bob"),
		// ...and the anchor inside each masked store, which is what keeps a
		// host rmdir of the empty directory from taking the tmpfs off a
		// live seat (ranger-base-ua625). grok's store is already there on
		// this fixture, so it needs no mkdir and is anchored all the same:
		// the anchor is about the directory being EMPTY, not about who made
		// it.
		"seed " + bwAt("bob", wallAnchorName),
		"seed " + bwAt("grok", wallAnchorName),
	}
	if got := bwPrep(prep); strings.Join(got, "\n") != strings.Join(wantPrep, "\n") {
		t.Fatalf("prep =\n  %v\nwant\n  %v", got, wantPrep)
	}
	// Nothing was written: the prep list is a REQUEST to the launcher, and a
	// renderer that acted on it could not be called twice or printed by
	// `posse gates` without changing the box.
	for _, p := range []string{bwAt("fresh"), bwAt("state", "gates"), bwAt("elsewhere"), bwAt("bob")} {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Fatalf("the render created %s (%v)", p, err)
		}
	}
}

// Two renders of one launch must be the same argv: D18 writes it to a file an
// operator reads, and the relaunch path re-renders it. So the order cannot
// depend on the order the producers happened to append, and a duplicate
// cannot become a second mount — a repeated grant is one decision rendered
// twice, and an operator reading two identical lines reads two.
func TestBwrapArgsIsDeterministicAndDedupes(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"proj/.beads", "state/gates"}, nil)
	carve := SeatbeltCarveOut{Deny: []string{bwAt("state", "gates"), bwAt("state", "gates")}}

	forward, _, err := BwrapArgs(bwAt("proj"), []string{bwAt("proj"), bwAt("proj", ".beads"), bwAt("state"), bwAt("proj"), ""}, carve)
	if err != nil {
		t.Fatal(err)
	}
	reversed, _, err := BwrapArgs(bwAt("proj"), []string{"", bwAt("state"), bwAt("proj"), bwAt("proj", ".beads")}, carve)
	if err != nil {
		t.Fatal(err)
	}
	if bwJoin(forward) != bwJoin(reversed) {
		t.Fatalf("input order changed the wall:\n  %v\n  %v", forward, reversed)
	}
	if n := strings.Count(bwJoin(forward), "--bind "+bwAt("proj")+" "+bwAt("proj")); n != 1 {
		t.Fatalf("the duplicated grant rendered %d mounts: %v", n, forward)
	}
	if n := strings.Count(bwJoin(forward), "--ro-bind "+bwAt("state", "gates")); n != 1 {
		t.Fatalf("the duplicated deny rendered %d mounts: %v", n, forward)
	}
	for _, a := range forward {
		if a == "" {
			t.Fatalf("an empty entry rendered an empty argument: %v", forward)
		}
	}
}

// ─── "could not ask" is not an answer ────────────────────────────────────────

// A path posse cannot stat refuses the render, naming the path and the LIST
// it came from. The tempting spelling — os.Stat, test os.IsNotExist, treat
// every other error as "not there" — turns an unreadable path into a missing
// one, which for a deny means no mount at all: the silent failure mode of
// this whole file, reached by a chmod rather than by an edit.
//
// Reached by making the parent unreadable, so stat returns EACCES. Skipped
// when the stat succeeds anyway, which is what root sees — a skip rather than
// a pass, because a green arm here would be a green arm over nothing.
func TestBwrapArgsRefusesAPathItCannotStat(t *testing.T) {
	t.Parallel()
	if runtime.GOOS == "windows" {
		t.Skip("no mode bits to take away")
	}
	_, bwAt := bwTree(t, []string{"proj", "closed/inner"}, nil)
	closed, inner := bwAt("closed"), bwAt("closed", "inner")
	if err := os.Chmod(closed, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(closed, 0o755) })
	if _, err := os.Stat(inner); err == nil || os.IsNotExist(err) {
		t.Skipf("this process can still stat %s (%v) — nothing to measure", inner, err)
	}

	for _, tc := range []struct {
		shape string
		carve SeatbeltCarveOut
		w     []string
	}{
		{"write grant", SeatbeltCarveOut{}, []string{bwAt("proj"), inner}},
		{"deny", SeatbeltCarveOut{Deny: []string{inner}}, []string{bwAt("proj")}},
		{"keep", SeatbeltCarveOut{Keep: []string{inner}}, []string{bwAt("proj")}},
		{"read deny", SeatbeltCarveOut{DenyRead: []string{inner}}, []string{bwAt("proj")}},
	} {
		argv, prep, err := BwrapArgs(bwAt("proj"), tc.w, tc.carve)
		if err == nil {
			t.Fatalf("%s: an unreadable path rendered a wall: %v", tc.shape, argv)
		}
		if !strings.Contains(err.Error(), inner) || !strings.Contains(err.Error(), tc.shape) {
			t.Fatalf("%s: the refusal names neither the path nor the list: %v", tc.shape, err)
		}
		if argv != nil || prep != nil {
			t.Fatalf("%s: a refused render returned argv %v and prep %v", tc.shape, argv, bwPrep(prep))
		}
	}
}

// ─── the inputs are the ones the tier already computes ───────────────────────

// The render's inputs are SeatbeltWritable and SeatbeltCarveOut's output and
// nothing else — that is D16's whole claim about one tier with two mechanisms
// (ADR 0080: "Only the last step, list to wall, differs"). This arm drives it
// end to end from a real PID rather than from a hand-built list, so a change
// to either producer that this renderer cannot spell is a red here and not a
// surprise on the host.
//
// It asserts the SHAPE and not the membership: the writable set is a fact
// about this box's home, and a pin on its contents belongs with the producer.
//
// THE CWD IS A REAL LINKED WORKTREE, and for two beads it was a fixture
// DIRECTORY that was not a git repo (ranger-base-ppnds, finding 3 of the
// verify at ranger-base-vnp01 — and it is why finding 1 escaped). With a
// non-repo cwd `gitPath` fails, `LinkedGitDirs` answers nothing, and
// sessionGitConfigFiles, sessionWorktreeIdentityFiles and sessionGitGrants
// all return nil: not one file-shaped deny and not one git grant reached the
// render in ANY arm of this file, which is most of what the one
// producer-driven arm exists to carry.
//
// `wgNewFixture` is that worktree (seatbeltworktreegit_qa_test.go) and
// `bgSwap` is the shipped path through D20's substitution
// (bwrapgitrefs_qa_test.go), so this arm hand-assembles neither. It is what
// D18 will call: SeatbeltWritable, then BwrapWritable, then BwrapArgs with
// the carve-out and the keep file. D20's own arms drive the same fixture with
// an EMPTY carve-out — what is only here is a REAL one, and the KIND of
// every prep step it produces.
//
// Not t.Parallel: the fixture sets HOME, which is also what keeps the home
// outside TMPDIR so the blanket temp grant does not sweep the constitution
// denies in and make this reading say more than it measured.
func TestBwrapArgsRendersTheTiersOwnLists(t *testing.T) {
	f := wgNewFixture(t)
	writable, keep := bgSwap(t, f, f.tree)
	carve := f.a.SeatbeltCarveOut(f.ag, f.tree, f.gates, writable)
	argv, prep, err := BwrapArgs(f.tree, writable, carve, keep...)
	if err != nil {
		t.Fatalf("the tier's own lists do not render: %v", err)
	}
	if len(argv) < len(writable) {
		t.Fatalf("%d argv entries for %d grants: %v", len(argv), len(writable), argv)
	}
	line := bwJoin(argv)
	// The ordering this launch exercises, and the one no fixture above
	// invents: the persona's own gates dir is a GRANT, state/gates is a DENY
	// above it, and the two audit logs are Keep entries inside both. SBPL
	// resolves that by last-match-wins — the deny beats the grant, and the
	// two literals beat the deny — so the mount order has to be grant, deny,
	// Keep, in that order, or the mechanisms disagree about the same lists.
	// Reading it the other way round (the grant surviving the deny) would
	// hand the session back its own shims and seatbelt.sb, which is what
	// SeatbeltCarveOut item 2 exists to close.
	grant := strings.Index(line, "--bind "+absResolve(f.gates)+" ")
	deny := strings.Index(line, "--ro-bind "+absResolve(filepath.Join(f.a.StateDir, "gates"))+" ")
	kept := strings.Index(line, "--bind "+absResolve(filepath.Join(f.gates, "refusals.log"))+" ")
	if grant < 0 || deny < 0 || kept < 0 {
		t.Fatalf("grant/deny/keep at %d/%d/%d — one of the three lists rendered nothing:\n%s", grant, deny, kept, line)
	}
	if !(grant < deny && deny < kept) {
		t.Fatalf("the gates dir's grant, deny and Keep are mounted in order %d/%d/%d, not grant→deny→Keep:\n%s", grant, deny, kept, line)
	}
	// Every prep step names a path inside a grant: the launcher writes these
	// on the host in the seat's name, so a step outside the wall's own
	// footprint is a write posse has no business making.
	//
	// AND THE KIND OF EACH STEP FITS WHAT ITS PRODUCER MEANS THE PATH TO BE,
	// which is the half that was missing: `writeGranted` asks whether a step
	// is inside a grant and never whether a `mkdir -p` belongs at that path,
	// so it stayed green over every one of finding 1's five directories. The
	// carve-out is the only thing that can answer — an absent path's shape
	// cannot be stat'd — and a step whose kind contradicts it is the defect.
	//
	// The two producers of a TOUCH are named, not counted: the carve-out's
	// Keep literals (the session's own audit logs) and D20's ref keep file.
	// A count would go green over a touch at a third path nobody declared.
	touchable := append(append([]string(nil), carve.Keep...), keep...)
	for _, s := range prep {
		if !writeGranted(writable, s.Path) {
			t.Fatalf("prep step %q is outside every write grant", s)
		}
		if s.Kind == PrepMkdirAll && carve.FileShaped(s.Path) {
			t.Fatalf("prep asks the launcher for %q at a path its producer means as a FILE — on the host, outside the namespace, in the SHARED repo, in the seat's name, and a session cannot clear it from behind the wall that denies it (ranger-base-ppnds finding 1; a directory at <gitdir>/config.lock kills `git config` for every reader of that repo)", s)
		}
		if s.Kind == PrepTouch && !bwqaIn(touchable, s.Path) {
			t.Fatalf("prep asks the launcher for %q at a path no producer declared a file — the carve-out's Keep literals and D20's ref keep file are the only touches this render has a producer for", s)
		}
	}
	// THE POSITIVE WITNESS, without which both assertions above are satisfied
	// by a render that was handed no file-shaped deny at all — which is
	// exactly the state this arm was in for two beads. A dispatched session's
	// per-worktree git dir is granted WHOLE (sessionGitGrants), and
	// `config.worktree`/`config.worktree.lock` inside it are file-shaped
	// denies that are absent on every healthy repo (measured absent through a
	// whole session's life, seatbeltgitidentity_qa_test.go), so the arm under
	// test — a missing deny, inside a grant, file-shaped — really runs here.
	var witness []string
	for _, d := range carve.DenyFile {
		if !writeGranted(writable, d) {
			continue
		}
		if _, err := os.Stat(d); !os.IsNotExist(err) {
			continue
		}
		if strings.Contains(line, " "+d+" ") {
			t.Fatalf("a file-shaped deny that is not there was mounted — bwrap cannot bind a source that does not exist, so this argv is refused at the host: %s", d)
		}
		// Under the session's GIT dirs specifically. The constitution's two
		// files are file-shaped denies too, and they would go on satisfying a
		// bare count the day the git half stopped reaching the render at all,
		// which is the exact failure this arm is about.
		for _, g := range LinkedGitDirs(f.tree) {
			if underDir(g, d) {
				witness = append(witness, d)
			}
		}
	}
	if len(witness) == 0 {
		t.Fatalf("no file-shaped deny under this session's git dirs is both absent and inside a grant, so the arm this test exists for did not run — the state a non-repo cwd leaves it in.\n DenyFile %v\n writable %v", carve.DenyFile, writable)
	}
}

// bwqaIn is membership, for the one assertion that has to tell a declared
// touch — a Keep literal, or D20's ref keep file — from a prep step no
// producer asked for.
func bwqaIn(list []string, p string) bool {
	for _, q := range list {
		if q == p {
			return true
		}
	}
	return false
}

// ─── ADR 0095 D1: the main checkout's `.git/config`, refused at the render ───

// THE SHAPE ranger-base-166va's SKIP LEAVES OPEN, and the reason it is a
// refusal rather than another skip.
//
// Both rows below carry the same Deny entry at the same spelling —
// `<repo>/.git/config`, which is what `sessionGitConfigFiles` names for a
// linked worktree AND for a main checkout, because it asks git for the config
// git would read and a worktree's is the COMMON one. What differs is the write
// grant:
//
//   - linked worktree: the grants are objects, the per-worktree git dir and
//     the tree itself, and none of them contains the common dir's top. The
//     deny is outside every grant, the read-only base already refuses the
//     write, and 166va's arm renders no mount — so a host rename of that
//     file detaches nothing and wall-watch has nothing to kill.
//   - main checkout: `.git` is a DIRECTORY inside the cwd, the cwd is the
//     grant, so the deny is a mount INSIDE a writable directory. Dropping the
//     mount here would hand the seat `.git/config` — where `core.hooksPath`,
//     `core.fsmonitor` and an alias are each a command a later unsandboxed
//     git runs — and keeping it is a wall every host config write takes off
//     (ADR 0095's measured table: every dispatch hire, every reap, the
//     landing check, the operator's own `git config` and `branch -D`), after
//     which wall-watch kills the seat. Neither arm of that is a render
//     anybody wants, so D1 refuses the render instead.
//
// WHAT IT PROTECTS is a launch, not a file: a caged crew or detached-HEAD
// fallback seat in this shape launches green today and is killed within
// minutes by the next hire or reap, filing a P1 security bead each time
// (ranger-base-166va, -uppgy). The refusal costs that launch and no triage.
//
// MUTATION-CHECKED: deleting the refusal block in BwrapArgs' deny arm reds
// the main-checkout row alone and leaves the linked-worktree row — and
// TestBwrapArgsRendersNothingForAnExistingDenyNoGrantOverlaps, which is where
// that row's fixture comes from — green.
func TestBwrapArgsRefusesAMainCheckoutsGitConfigDenyInsideAGrant(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		refuse bool
	}{
		{"a main checkout: .git is a directory inside the cwd grant", true},
		{"a linked worktree: no grant reaches the common dir's top", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			// One tree for both rows: a repo with a real `.git` directory,
			// and beside it a linked worktree whose own grants are the ones
			// BwrapWritable narrows a worktree seat to (ADR 0080 D20).
			_, bwAt := bwTree(t,
				[]string{"repo", "repo/.git/objects", "repo/.git/worktrees/wt", "wt"},
				[]string{"repo/.git/config"})
			config := bwAt("repo", ".git", "config")
			cwd, grants := bwAt("wt"), []string{
				bwAt("wt"), bwAt("repo", ".git", "objects"), bwAt("repo", ".git", "worktrees", "wt"),
			}
			if tc.refuse {
				// The main checkout: ONE grant, the cwd, and it contains the
				// whole `.git`. This is what `posse new`, a recipe and
				// dispatch's detached-HEAD fallback all render.
				cwd, grants = bwAt("repo"), []string{bwAt("repo")}
			}

			argv, _, watched, err := bwrapArgsWatched(cwd, grants,
				SeatbeltCarveOut{Deny: []string{config}, DenyFile: []string{config}})
			if !tc.refuse {
				if err != nil {
					t.Fatalf("a linked worktree's render was refused — no grant of its contains %s, so this is 166va's skip and not D1's shape: %v", config, err)
				}
				// The same two assertions 166va's own arm makes, here so the
				// mutation check has both ends in one place: the refusal must
				// not be reachable by a path that also stops rendering.
				if line := bwJoin(argv); strings.Contains(line, config) {
					t.Fatalf("the common dir's config was mounted over its name, which a host rename detaches:\n%s", line)
				}
				if wallWatchListed(watched, config) {
					t.Fatalf("wall-watch holds a worktree seat to a deny that renders no mount: %v", watched)
				}
				return
			}
			if err == nil {
				t.Fatalf("a main checkout's %s rendered inside a writable %s. Either the wall comes off at the next host `git config` and wall-watch kills the seat, or the mount was dropped and the seat can plant core.hooksPath (ADR 0095 D1):\n%s",
					config, bwAt("repo", ".git"), bwJoin(argv))
			}
			// The message is the whole deliverable of a refusal: whoever
			// reads it is holding a seat that will not launch, and has to
			// learn from this line alone which file, why a mount cannot hold
			// it, and what to do instead.
			for _, want := range []string{
				config,               // which file
				bwAt("repo", ".git"), // and the writable directory it sits in
				"rename",             // the mechanism that takes the wall off
				"ranger-base-0qpsw",  // whose rule kills the seat
				"ADR 0095",           // and where this refusal is decided
				"linked worktree",    // the remedy
			} {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("the refusal does not name %q — a reader cannot act on it:\n%v", want, err)
				}
			}
		})
	}
}

// The key is `.git/config` and the containment is a WRITE GRANT, and neither
// half is enough on its own. Pinned as a table because each row is a spelling
// a later reader could fold into the refusal, and every one of them would
// refuse a render this fleet makes every day.
func TestBwrapArgsGitConfigRefusalIsKeyedNarrowly(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name   string
		deny   []string // under the fixture root
		refuse bool
	}{
		// The shape itself, as the control for every row below it.
		{"<repo>/.git/config inside the grant", []string{"repo/.git/config"}, true},
		// The lock sibling rides the same Deny list (sessionGitConfigFiles
		// adds `config` and `config.lock` together) and is NOT the key: no
		// host writer posse runs replaces a lock in place, and refusing on it
		// would refuse every render that carries the pair.
		{"<repo>/.git/config.lock", []string{"repo/.git/config.lock"}, false},
		// `config.worktree` and its lock are the identity chain's, same list,
		// same answer: measured by nobody as replaced, so Not decided here.
		{"<repo>/.git/config.worktree", []string{"repo/.git/config.worktree"}, false},
		// A `config` that is not a git dir's. ADR 0095's table is about git's
		// own writers, so the directory's NAME is half the key — otherwise
		// any project with a `config` file in a granted directory stops
		// rendering.
		{"<repo>/etc/config", []string{"repo/etc/config"}, false},
		// A git dir under another name is not refused either. Keyed to the
		// measured spelling, and said out loud in bwrapGitConfigRepo rather
		// than guessed at here.
		{"<repo>/.gitdir/config", []string{"repo/.gitdir/config"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root, bwAt := bwTree(t,
				[]string{"repo/.git", "repo/etc", "repo/.gitdir"},
				[]string{"repo/.git/config", "repo/.git/config.lock", "repo/.git/config.worktree",
					"repo/etc/config", "repo/.gitdir/config"})
			var deny []string
			for _, d := range tc.deny {
				deny = append(deny, filepath.Join(root, d))
			}

			_, _, err := BwrapArgs(bwAt("repo"), []string{bwAt("repo")},
				SeatbeltCarveOut{Deny: deny, DenyFile: deny})
			if (err != nil) != tc.refuse {
				t.Fatalf("refused = %v, want %v (deny %v): %v", err != nil, tc.refuse, tc.deny, err)
			}
		})
	}
}

// And the other half of the key: the very same path OUTSIDE every write grant
// renders nothing and refuses nothing. This is the arm that says D1 did not
// quietly become "a bwrap seat may never be rendered in a repo with a
// `.git/config`" — which is every linked-worktree seat on this box.
func TestBwrapArgsGitConfigOutsideEveryGrantStillOnlySkips(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"repo/.git", "elsewhere"}, []string{"repo/.git/config"})
	config := bwAt("repo", ".git", "config")

	argv, _, err := BwrapArgs(bwAt("elsewhere"), []string{bwAt("elsewhere")},
		SeatbeltCarveOut{Deny: []string{config}, DenyFile: []string{config}})
	if err != nil {
		t.Fatalf("a .git/config deny that no grant contains refused the render — D1's condition is the CONTAINMENT, not the path (ADR 0095 D1): %v", err)
	}
	if line := bwJoin(argv); strings.Contains(line, config) {
		t.Fatalf("166va's skip stopped skipping:\n%s", line)
	}
}

// THE OTHER HALF OF D1's KEY, and the one a reader is most likely to drop:
// the git dir has to be the SESSION DIR's own. A `.git/config` that a write
// grant contains but that belongs to some repo ELSEWHERE under that grant is
// not this shape and renders as it always did.
//
// MEASURED 2026-11-14 (ranger-base-hi2lt) rather than reasoned: keyed on
// containment alone, this arm refused five renders in internal/posse whose
// seat is in a linked worktree — `bwrapSeatTmp` answers "" when the home or
// the session dir is itself under /tmp, which every fixture in this package
// is, so with no private /tmp the render keeps the blanket `/tmp` write grant
// and that grant contains the main checkout's `.git/config` as well. Through
// that grant the seat really can write the file, so the refusal was not
// wrong; it was not D1's shape, and no production launch is in it (homes and
// worktrees live under the home, so `carve.Tmp` is set and
// `bwrapDropTmpGrants` takes /tmp out of the set before this loop sees it).
//
// So this row is the fixture shape, built on purpose: a blanket grant above
// BOTH trees, a seat in the linked worktree, and the main checkout's config
// in the Deny list exactly as `sessionGitConfigFiles` puts it there.
func TestBwrapArgsGitConfigRefusalIsTheSessionDirsOwnGitDir(t *testing.T) {
	t.Parallel()
	root, bwAt := bwTree(t,
		[]string{"repo/.git/objects", "repo/.git/worktrees/wt", "wt"},
		[]string{"repo/.git/config"})
	config := bwAt("repo", ".git", "config")
	// The blanket grant: the fixture root itself, which contains the main
	// checkout AND the worktree the seat sits in. This is `/tmp`'s role in
	// the renders that found it.
	grants := []string{root, bwAt("wt"), bwAt("repo", ".git", "objects"), bwAt("repo", ".git", "worktrees", "wt")}

	argv, _, watched, err := bwrapArgsWatched(bwAt("wt"), grants,
		SeatbeltCarveOut{Deny: []string{config}, DenyFile: []string{config}})
	if err != nil {
		t.Fatalf("a seat in a linked worktree was refused because a blanket grant above both trees contains the MAIN checkout's config. That is not ADR 0095 D1's shape — D1's Context is `the seat's grant is the cwd, which contains the whole .git` — and keying on containment alone reds five unrelated wall pins in this package: %v", err)
	}
	// It renders nothing either, which is 166va's arm: the deny IS inside a
	// write grant here, so that arm does not skip it — what keeps the mount
	// off the name is... nothing. Asserted as it is rather than as it ought
	// to be: the mount IS rendered, because the seat can write the file, and
	// the kill wall-watch would do at a host rename is the honest one. The
	// row's claim is only that the RENDER is not refused.
	if !strings.Contains(bwJoin(argv), "--ro-bind "+config+" "+config) {
		t.Errorf("a deny inside a write grant rendered no mount, so the blanket grant above it is writable with no wall:\n%s", bwJoin(argv))
	}
	if !wallWatchListed(watched, config) {
		t.Errorf("the mount is rendered and not watched: %v", watched)
	}
	// And the control, so this row cannot pass by refusing nothing at all:
	// the same tree, the same Deny, with the MAIN CHECKOUT as the cwd and
	// the cwd grant a main-checkout seat really gets.
	if _, _, err := BwrapArgs(bwAt("repo"), append(grants, bwAt("repo")),
		SeatbeltCarveOut{Deny: []string{config}, DenyFile: []string{config}}); err == nil {
		t.Error("the same config was not refused with the main checkout as the session dir and the cwd granted — then D1 refuses nothing")
	}
}

// THE WRITABILITY IS THE SEAT'S OWN, which is the same measurement from the
// other end. Both rows below are a seat whose session dir IS a main checkout,
// so D1's first clause holds in both; what differs is whether anything the
// seat holds can write that config.
//
// The second row is ADR 0086 D3's PID: one that denies Edit and Write gets no
// grant on its cwd at all — only `<cwd>/.beads`, so `bd` can still claim and
// close — and therefore cannot write `.git/config` whatever lies above the
// box. There is no wall for a host rename to take off, so there is nothing to
// refuse, and refusing anyway took the wall-witness rows away from a PID the
// design had just cleared (ranger-base-hi2lt, MEASURED: that pin red in both
// its arms with the question put to every grant instead of the seat's own).
func TestBwrapArgsGitConfigRefusalAsksTheSeatsOwnGrants(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		grantee string // the one grant at or under the cwd
		refuse  bool
	}{
		{"an ordinary PID: the cwd is the grant, and it holds the whole .git", "repo", true},
		{"a whole-tree-deny PID (ADR 0086 D3): only <cwd>/.beads is granted", "repo/.beads", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root, bwAt := bwTree(t, []string{"repo/.git", "repo/.beads"}, []string{"repo/.git/config"})
			config := bwAt("repo", ".git", "config")
			// `root` is the blanket grant above the session dir — /tmp's
			// role in production's absence and in this package's fixtures.
			// It is in BOTH rows, so it cannot be what decides either.
			grants := []string{root, filepath.Join(root, tc.grantee)}

			_, _, err := BwrapArgs(bwAt("repo"), grants,
				SeatbeltCarveOut{Deny: []string{config}, DenyFile: []string{config}})
			if (err != nil) != tc.refuse {
				t.Fatalf("refused = %v, want %v (the seat's own grant is %s): %v", err != nil, tc.refuse, tc.grantee, err)
			}
		})
	}
}

// AND THE SESSION-DIR HALF OF THE KEY, DISCRIMINATED — which is what the two
// pins above between them could not do (ranger-base-ig79v, finding 1 of the
// ranger-base-66v31 verify).
//
// MEASURED 2026-11-14: dropping `bwrapGitConfigRepo(d) == absResolve(cwd)`
// from D1's key — keeping the seat's-own-grants narrowing and losing the
// session-dir one — left `go test ./internal/posse` and `go test ./cmd/posse`
// green WHOLE. The pin named for that half
// (TestBwrapArgsGitConfigRefusalIsTheSessionDirsOwnGitDir) cannot fail when
// it goes: its fixture puts the blanket grant at the fixture ROOT, above the
// cwd, so the `own` filter one conjunct earlier has already excluded it and
// the row passes for the OTHER discriminator's reason. The matching mutant on
// the first narrowing DOES die, so one half of the key was pinned and the
// other was not.
//
// WHY THE CONJUNCT STAYS, because the finding offered deleting it as the
// cheaper answer and the reading it rests on is a property of a DIFFERENT
// file. It is true today that `sessionGitConfigFiles` (seatbelt.go) is the
// only producer that can put a `<X>/.git/config` into the Deny list, and that
// it names exactly two — the cwd's own repository's config, for which the
// conjunct is true by construction, and the store of record's, added only
// when the store is NOT under the cwd (`!underDir(cwd, home)`), where no
// grant at or under the cwd can contain it and `writeGranted(own, d)` is
// already false. So on every Deny list production builds today the conjunct
// decides nothing, which is why both packages are green over its removal.
//
// That is a reason to PIN it at the render's own boundary, not a reason to
// drop it:
//
//   - D1's own sentence is "the check reads the render, not the launch path",
//     and BwrapArgs is exported and takes the carve-out as an argument. Its
//     contract is over the Deny lists it can be HANDED, not over the two
//     entries one producer happens to emit this week.
//   - The redundancy is a cross-file invariant that nothing compares. A third
//     producer — or a PID-scoped deny that resolves to a nested repo's git
//     dir — widens the key silently, and the deletion's safety argument would
//     have to be re-derived by whoever adds it. A pin that would have to say
//     "no producer may name a non-cwd `.git/config` inside an own grant" is a
//     harder thing to write than the row below.
//   - Dropping it makes the refusal WIDER, not narrower: it is the direction
//     ranger-base-hi2lt measured refusing seven renders in this package. A
//     refusal is a launch that does not happen, so the cost of widening it by
//     accident is paid by a seat that never starts.
//
// ADR 0095 D1's realized note already states the residual this row is the
// other side of ("a main checkout whose `.git` is writable through some other
// grant of its own ... `bwrapGitConfigRepo` is where it would join"), and no
// line of it changes with this pin.
//
// THE ROW. A repository UNDER the cwd whose `.git/config` is denied, inside a
// write grant at or under the cwd: both of the key's other two conjuncts hold
// (the file is there, and the seat can write it), and only the session-dir
// one says no. Nothing in ADR 0095's table renames a NESTED repository's
// config — the host writers it measures are dispatch's hires and reaps, the
// landing check and the operator's `git config`, every one of them in the
// session's own repo — so the wall over that file holds and refusing the
// render would cost a seat its launch for nothing.
func TestBwrapArgsGitConfigRefusalIsNotANestedRepositorysConfig(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name    string
		grantee string // the one grant at or under the cwd
	}{
		{"an ordinary PID: the cwd is the grant, and it holds both git dirs", "repo"},
		{"a grant UNDER the cwd that holds only the nested repo", "repo/vendor"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			root, bwAt := bwTree(t,
				[]string{"repo/.git", "repo/vendor/dep/.git"},
				[]string{"repo/.git/config", "repo/vendor/dep/.git/config"})
			own := bwAt("repo", ".git", "config")
			nested := bwAt("repo", "vendor", "dep", ".git", "config")
			// `root` is the blanket grant ABOVE the session dir — /tmp's role
			// in this package's fixtures — and it is in every arm here, so it
			// cannot be what decides any of them. The grant that matters is
			// the second, which is at or under the cwd and so survives the
			// `own` filter.
			grants := []string{root, filepath.Join(root, tc.grantee)}

			argv, _, watched, err := bwrapArgsWatched(bwAt("repo"), grants,
				SeatbeltCarveOut{Deny: []string{nested}, DenyFile: []string{nested}})
			if err != nil {
				t.Fatalf("a NESTED repository's .git/config, denied inside a write grant of the seat's own, refused the render. That is not ADR 0095 D1's shape — D1's Context is `the seat's grant is the cwd, which contains the whole .git`, and no host writer in its table renames a nested repo's config — so this costs a seat its launch for a rename nobody makes: %v", err)
			}
			// And it renders the mount, so the row cannot pass by the deny
			// having been skipped: the file IS inside a write grant, so
			// ranger-base-166va's skip does not apply, and what keeps the
			// seat off it is this mount and the watch on it.
			if !strings.Contains(bwJoin(argv), "--ro-bind "+nested+" "+nested) {
				t.Errorf("the nested repo's config rendered no mount, so a granted directory holds it with no wall:\n%s", bwJoin(argv))
			}
			if !wallWatchListed(watched, nested) {
				t.Errorf("the mount is rendered and not watched: %v", watched)
			}

			// THE CONTROL, and it is what makes the arm above a
			// discrimination rather than a render that refuses nothing: the
			// same tree, the same cwd and the same grants, with the SESSION
			// DIR's own config in the Deny list instead. Refused in the first
			// row, where the cwd grant holds `.git`; in the second the seat's
			// only own grant is `repo/vendor`, which does not, and that is
			// TestBwrapArgsGitConfigRefusalAsksTheSeatsOwnGrants' row — so
			// the expectation tracks the grantee and not the path.
			wantOwnRefused := tc.grantee == "repo"
			_, _, err = BwrapArgs(bwAt("repo"), grants,
				SeatbeltCarveOut{Deny: []string{own}, DenyFile: []string{own}})
			if (err != nil) != wantOwnRefused {
				t.Fatalf("the SESSION DIR's own config: refused = %v, want %v (the seat's own grant is %s): %v", err != nil, wantOwnRefused, tc.grantee, err)
			}

			// Both in one list, in the order the deny loop would not pick:
			// the nested one is shallower than nothing here, so this says the
			// refusal is not an artefact of the first entry it reads.
			_, _, err = BwrapArgs(bwAt("repo"), grants,
				SeatbeltCarveOut{Deny: []string{nested, own}, DenyFile: []string{nested, own}})
			if (err != nil) != wantOwnRefused {
				t.Fatalf("both configs denied at once: refused = %v, want %v (the seat's own grant is %s): %v", err != nil, wantOwnRefused, tc.grantee, err)
			}
		})
	}
}

// AND THE RESOLVE IN THAT KEY, which is the term the two pins above and the
// row below them all leave alone (ranger-base-ze7xz, finding 6 of the
// ranger-base-bfbx8 verify).
//
// D1's key is `bwrapGitConfigRepo(d) == absResolve(cwd)`, and the two sides
// are resolved DIFFERENTLY on purpose: `bwrapGitConfigRepo` resolves nothing
// — it is `filepath.Dir(filepath.Dir(d))` over a deny path the carve-out has
// already absResolve'd (seatbelt.go's deny loop) — while the cwd arrives
// unresolved, because BwrapArgs is handed the session dir as the caller
// spells it. So the `absResolve` on the right is what makes the comparison a
// question about the DIRECTORY rather than about its spelling.
//
// MEASURED 2026-11-14: dropping it — `bwrapGitConfigRepo(d) == cwd` — left
// `go test -count=1 ./internal/posse` ok 204.335s and `./cmd/posse` ok
// 131.092s, both packages green WHOLE. Every existing arm spells its cwd the
// same way the fixture tree spells it, so the resolve decides nothing in any
// of them: bwTree hands back an already-resolved root (its own comment says
// why), and a resolved path resolves to itself.
//
// WHAT THE MISS COSTS, and it is the expensive direction. With the resolve
// gone, a cwd reached through a symlink makes the two sides unequal, the
// refusal does NOT fire, the render puts a `--ro-bind` wall over a
// `.git/config` the seat can write through its own cwd grant, and the first
// host `git config` in that repo replaces the file by rename, takes the wall
// off and wall-watch kills the seat (ranger-base-0qpsw D2). That is a seat
// killed mid-run rather than a launch refused — the more expensive of the two
// directions ranger-base-hi2lt priced.
//
// WHY A SYMLINK AND NOT A `..`: filepath.Abs already cleans a lexical path,
// so an uncleaned spelling is caught by the `Abs` half and says nothing about
// the `EvalSymlinks` half. A link is the one shape only the second half
// closes, and t.TempDir() carries none on this box — which is the whole
// reason no existing arm reaches it, and why this one plants its own.
func TestBwrapArgsGitConfigRefusalResolvesTheSessionDirsSpelling(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t,
		[]string{"repo/.git", "repo/vendor/dep/.git"},
		[]string{"repo/.git/config", "repo/vendor/dep/.git/config"})
	if err := os.Symlink(bwAt("repo"), bwAt("link")); err != nil {
		t.Fatal(err)
	}
	// The cwd as the caller spells it: through the link, unresolved, exactly
	// as a seat launched from a symlinked path would carry it.
	cwd := bwAt("link")
	config := bwAt("repo", ".git", "config")

	// The fixture's own claims, said before the row leans on them. Without
	// both of these this arm is TestBwrapArgsGitConfigRefusalIsKeyedNarrowly's
	// control row spelled differently.
	if cwd == bwAt("repo") {
		t.Fatalf("the fixture's cwd is not reached through a link, so nothing here reads the resolve: %s", cwd)
	}
	if got := absResolve(cwd); got != bwAt("repo") {
		t.Fatalf("absResolve(%s) = %s, want %s — the planted link is not the one the key has to see through", cwd, got, bwAt("repo"))
	}
	// And the other side of the comparison really is unresolved, which is the
	// asymmetry that makes the resolve load-bearing rather than redundant.
	if got := bwrapGitConfigRepo(config); got != bwAt("repo") {
		t.Fatalf("bwrapGitConfigRepo(%s) = %s, want %s", config, got, bwAt("repo"))
	}

	// THE ROW. One grant, the cwd, spelled through the link as well — so
	// `own` and `writeGranted` both say yes (underDir resolves BOTH of its
	// arguments, so neither of them can be what this row reads) and the
	// session-dir conjunct is the only term left to decide it.
	if _, _, err := BwrapArgs(cwd, []string{cwd},
		SeatbeltCarveOut{Deny: []string{config}, DenyFile: []string{config}}); err == nil {
		t.Fatalf("a main checkout reached through a symlink rendered its %s inside a writable %s. The refusal is keyed on the cwd's SPELLING rather than on the directory, so a seat launched from a linked path gets the wall wall-watch kills it for (ADR 0095 D1, ranger-base-0qpsw D2)", config, bwAt("repo", ".git"))
	} else if !strings.Contains(err.Error(), config) {
		t.Errorf("the refusal does not name the file:\n%v", err)
	}

	// THE CONTROL, so the row cannot pass by a symlinked cwd refusing
	// everything: the same link, the same grant, a NESTED repository's config
	// denied. The key's other two conjuncts hold and the session-dir one says
	// no, which is
	// TestBwrapArgsGitConfigRefusalIsNotANestedRepositorysConfig's row with
	// the cwd spelled through the link — and it must stay unrefused both
	// before and after the resolve.
	nested := bwAt("repo", "vendor", "dep", ".git", "config")
	argv, _, watched, err := bwrapArgsWatched(cwd, []string{cwd},
		SeatbeltCarveOut{Deny: []string{nested}, DenyFile: []string{nested}})
	if err != nil {
		t.Fatalf("a NESTED repository's config refused the render under a symlinked cwd, which costs a seat its launch for a rename no host writer in ADR 0095's table makes: %v", err)
	}
	if !strings.Contains(bwJoin(argv), "--ro-bind "+nested+" "+nested) {
		t.Errorf("the nested repo's config rendered no mount, so a granted directory holds it with no wall:\n%s", bwJoin(argv))
	}
	if !wallWatchListed(watched, nested) {
		t.Errorf("the mount is rendered and not watched: %v", watched)
	}
}

// bwrapAllMountVerbs is bwrap 0.13.1's complete mount-making option set —
// every option that puts a filesystem at a destination inside the namespace.
// The list is bwrap's, not posse's: that is the whole point of a census over
// it. `--overlay-src` is in it because it is part of the overlay grammar and
// a producer that types one has typed an overlay.
//
// It is spelled here, in the test, and the production table it is compared
// against is spelled there, because two copies of the SAME list in one place
// would be a pin reading itself.
var bwrapAllMountVerbs = []string{
	"--bind", "--bind-try", "--bind-fd", "--bind-data",
	"--ro-bind", "--ro-bind-try", "--ro-bind-fd", "--ro-bind-data",
	"--dev-bind", "--dev-bind-try",
	"--proc", "--dev", "--tmpfs", "--mqueue",
	"--overlay", "--overlay-src", "--ro-overlay", "--tmp-overlay",
}

// TestQAEveryBwrapMountVerbThisPackageTypesIsRead is the census that makes
// bwrapMountVerbs TOTAL over what this package can emit (ranger-base-r9slg,
// escaped from ranger-base-ltmyh).
//
// THE DEFECT IT CLOSES. The mount grammar was a hand-copied four-verb switch
// in each of two readers (bwrapMounts and bwrapMountedAt) with nothing
// holding the two equal, and nothing holding either equal to what the renders
// type. `--proc` was in neither, although the wall venue types one. REPRO, as
// the bead filed it: add `argv = append(argv, "--bind-try", <a loose source>,
// <dst>)` to any producer and BwrapArgs returns no error — the source goes
// unjudged by ADR 0100 D2(b) and the destination by D4(a), and
// bwrapMountedAt, which the wall report reads, cannot see it either. Every
// pin green, because every pin reads paths it already knows about.
//
// WHY A CENSUS AND NOT A FOURTH COPY of the grammar: the readers share one
// table now, so what is left to hold is that the table covers the options
// this tree actually types — a question about the SOURCES and not about any
// one render, and one no fixture can ask, because a verb no producer emits
// yet is exactly the case that gets missed.
//
// It is a reading of this package's own .go files, so it carries a door in
// the register (QA_PKGCENSUS_PINS, `make pkgcensus-check`).
func TestQAEveryBwrapMountVerbThisPackageTypesIsRead(t *testing.T) {
	t.Parallel()
	// CONTROL: the list this census is taken against is not empty and names
	// the three verbs the render is built on, or an empty sweep would pass.
	for _, want := range []string{"--bind", "--ro-bind", "--tmpfs"} {
		if !containsString(bwrapAllMountVerbs, want) {
			t.Fatalf("CONTROL: %s is not in bwrapAllMountVerbs, so this census is not over bwrap's grammar", want)
		}
	}
	typed := map[string][]string{}
	for _, src := range cdmPackageSources(t) {
		b, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range bwrapAllMountVerbs {
			// The literal as a Go string, which is how an argv token is
			// typed: a flag assembled by concatenation is not a spelling this
			// census can read, and no producer here writes one.
			if strings.Contains(string(b), `"`+v+`"`) {
				typed[v] = append(typed[v], src)
			}
		}
	}
	if len(typed) == 0 {
		t.Fatal("no bwrap mount verb appears in this package's sources — the render has moved or is spelled another way, so this census is measuring an absence that means nothing")
	}
	for v, where := range typed {
		if _, ok := bwrapMountVerbs[v]; !ok {
			t.Errorf("%s is typed in %v and bwrapMountVerbs does not read it: its source goes unjudged by ADR 0100 D2(b), its destination by D4(a), and the wall report calls that destination unmounted (ranger-base-r9slg). Add it to bwrapMountVerbs with its operand shape — and for the overlay family read that table's last paragraph first, because an overlay's sources are a list and the predicate has no reading of one", v, where)
		}
	}
	// And the other direction, as a sanity row rather than a rule: a verb in
	// the table that bwrap does not have is a reader waiting for an argv
	// nobody can type.
	for v := range bwrapMountVerbs {
		if !containsString(bwrapAllMountVerbs, v) {
			t.Errorf("bwrapMountVerbs reads %s, which is not one of bwrap's mount-making options — either the spelling is wrong or this test's list is out of date", v)
		}
	}
}

// The two readers answer one grammar (ranger-base-r9slg): every mount
// bwrapMounts finds is mounted-at its destination, and the verbs the render
// types are all read. A real argv, so the shape is the one the wall runs
// behind and not a hand-written list.
func TestQABwrapMountReadersShareOneGrammar(t *testing.T) {
	t.Parallel()
	for _, v := range []string{"--bind", "--ro-bind", "--dev-bind", "--tmpfs", "--proc", "--bind-try", "--ro-bind-fd"} {
		argv := []string{"bwrap"}
		switch bwrapMountVerbs[v].Args {
		case 1:
			argv = append(argv, v, "/dst")
		default:
			argv = append(argv, v, "/src", "/dst")
		}
		ms := bwrapMounts(argv)
		if len(ms) != 1 || ms[0].Dst != "/dst" {
			t.Errorf("bwrapMounts over `%s` = %+v, want one mount at /dst", strings.Join(argv, " "), ms)
			continue
		}
		if !bwrapMountedAt(argv, "/dst") {
			t.Errorf("bwrapMounts reads `%s` as a mount at /dst and bwrapMountedAt does not", strings.Join(argv, " "))
		}
		if bwrapMountedAt(argv, "/src") {
			t.Errorf("`%s`: a bind's SOURCE is not a mount point", strings.Join(argv, " "))
		}
		wantSrc := bwrapMountVerbs[v].Src >= 0
		if (ms[0].Src != "") != wantSrc {
			t.Errorf("`%s`: source read as %q, want present=%v — an FD operand is not a path for D2(b) to judge", strings.Join(argv, " "), ms[0].Src, wantSrc)
		}
	}
	// A truncated argv is no mount at all: bwrap would refuse the line, and a
	// reader that invented one would answer about a path that is not there.
	for _, argv := range [][]string{{"bwrap", "--tmpfs"}, {"bwrap", "--bind", "/src"}, {"bwrap", "--proc"}} {
		if ms := bwrapMounts(argv); len(ms) != 0 {
			t.Errorf("bwrapMounts over the truncated `%s` = %+v, want none", strings.Join(argv, " "), ms)
		}
	}
}

// ranger-base-2tc4f: the carve-out denies posse's state dir WHOLE, so this
// mechanism now renders a deny that CONTAINS another deny, a write grant and
// a Keep file. Three things about that shape, each of which the seatbelt
// mechanism gets from last-match-wins and this one has to get from the mount
// order:
//
//   - the outer deny is bound FIRST (shallowestFirst), so `state/gates`
//     lands on top of it rather than under it;
//   - the inner deny is still rendered. It is not `reopens`-skipped by the
//     outer one — a ro-bind is not a tmpfs, so the outer mount is not "the
//     stronger statement" its skip is about, and dropping the inner mount
//     would leave the gates dir behind one wall where the design has two;
//   - the Keep file is bound rw after BOTH, which is the one write a seat
//     makes under state at all.
//
// The ordering is also what the state deny costs over the `state/gates` one
// it joins: nothing. Asserted on the argv rather than argued, because a
// reader cannot tell a mount order from a list order by looking at either.
func TestBwrapArgsStateDirDenyNestsOverTheGatesDenyAndTheAuditLog(t *testing.T) {
	t.Parallel()
	_, bwAt := bwTree(t, []string{"proj", "state/gates/dev", "state/launch", "state/herdr"},
		[]string{"state/gates/dev/refusals.log"})
	state, gates, ownGates := bwAt("state"), bwAt("state", "gates"), bwAt("state", "gates", "dev")
	log := bwAt("state", "gates", "dev", "refusals.log")
	// The vulnerable shape in miniature: cwd's grant reaches the state dir,
	// which is what SeatbeltCarveOut's own fixture measures and what a
	// session whose cwd contains posse's home has.
	writable := []string{bwAt("proj"), state, ownGates}
	carve := SeatbeltCarveOut{Deny: []string{state, gates}, Keep: []string{log}}

	argv, prep, watch, err := bwrapArgsWatched(bwAt("proj"), writable, carve)
	if err != nil {
		t.Fatal(err)
	}
	line := bwJoin(argv)
	outer, inner := strings.Index(line, "--ro-bind "+state+" "+state), strings.Index(line, "--ro-bind "+gates+" "+gates)
	keep := strings.Index(line, "--bind "+log+" "+log)
	if outer < 0 {
		t.Fatalf("no read-only mount over the state dir — the deny renders nothing at this mechanism:\n%s", line)
	}
	if inner < 0 {
		t.Fatalf("the state/gates deny is gone now that an outer deny covers it; a ro-bind is not a tmpfs, so the outer mount is not the stronger statement that `reopens` skips for:\n%s", line)
	}
	if outer > inner {
		t.Errorf("the state deny is mounted after state/gates, so it lands ON TOP of it:\n%s", line)
	}
	if keep < 0 || keep < inner {
		t.Errorf("the audit log is not bound rw after both denies, so the seat cannot append its own refusals behind a wall that reported success:\n%s", line)
	}
	// Watched as a deny, like every other wall mount: a host rename or
	// unlink of the state dir detaches this mount in the seat's namespace
	// too, and nothing inside the seat says so (wallwatch.go).
	//
	// WRITES UNDER IT DO NOT REACH THIS WATCH, which is the question the
	// bead asks of a directory that churns as much as state does: the watch
	// diffs MOUNT IDS at a point in /proc/<pid>/mountinfo
	// (wallWatchBaseline / wallWatchDetached), and creating, replacing or
	// removing a file inside a directory leaves that directory's own mount
	// alone. Only the state dir ITSELF going away fires it, and nothing in
	// this tree removes or renames it.
	if !bwWatched(watch, WallWatchDeny, state) {
		t.Errorf("the state dir's wall is not watched: %v", watch)
	}
	// Nothing to prepare: every path is there, and an existing deny inside a
	// grant asks for neither the mkdir arm nor an anchor seed (the carve-out
	// names no Anchor, which is claudeSweptConfigDir's list alone).
	if len(prep) != 0 {
		t.Errorf("the state deny asked the launcher for %v", bwPrep(prep))
	}

	// AND ON A SEAT WHERE NO GRANT REACHES STATE FROM ABOVE — every
	// production launch since ranger-base-6akzw — the wall is rendered all
	// the same, and this is where the state deny differs from `state/gates`
	// in nothing but its depth. ranger-base-166va's skip is "outside every
	// grant it renders nothing", and both arms of it are asked: the state
	// dir CONTAINS the seat's own gates grant, which is the `grantInside`
	// half, so the mount lands on top of that grant and closes it — the
	// narrowing the carve-out means, with the audit log bound back after it.
	own, ownPrep, _, err := bwrapArgsWatched(bwAt("proj"), []string{bwAt("proj"), ownGates}, carve)
	if err != nil {
		t.Fatal(err)
	}
	ownLine := bwJoin(own)
	if !strings.Contains(ownLine, "--ro-bind "+state+" "+state) {
		t.Errorf("the state deny is rendered only where a grant reaches state from ABOVE; a deny that contains a grant must still be mounted, or the wall is wider than the carve-out says:\n%s", ownLine)
	}
	if i := strings.Index(ownLine, "--bind "+log+" "+log); i < 0 || i < strings.Index(ownLine, "--ro-bind "+state+" "+state) {
		t.Errorf("the audit log is not bound back after the state deny that closed its directory:\n%s", ownLine)
	}
	if len(ownPrep) != 0 {
		t.Errorf("the state deny asked the launcher for %v on a seat granted only its own gates dir", bwPrep(ownPrep))
	}
	// The other arm, stated so the one above cannot be read as "always":
	// with NOTHING under state granted, the deny renders nothing, because
	// the read-only base already refuses every write there and a mount over
	// a NAME is one a host rename detaches (ranger-base-166va, measured on
	// the shared repo's `<common>/config`). No production seat is in that
	// shape — every one of them is granted its own gates dir — so this is
	// what the deny costs a seat it cannot help, and the answer is nothing.
	none, nonePrep, noneWatch, err := bwrapArgsWatched(bwAt("proj"), []string{bwAt("proj")}, carve)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(bwJoin(none), "--ro-bind "+state) {
		t.Errorf("a deny outside every grant is mounted over its own name, which buys no wall and gives wall-watch a mount a host rename detaches:\n%s", bwJoin(none))
	}
	if len(nonePrep) != 0 || len(noneWatch) != 0 {
		t.Errorf("a deny outside every grant asked for prep %v and watch %v", bwPrep(nonePrep), noneWatch)
	}
}

func bwWatched(ms []WallWatchMount, kind, p string) bool {
	for _, m := range ms {
		if m.Kind == kind && m.Path == p {
			return true
		}
	}
	return false
}
