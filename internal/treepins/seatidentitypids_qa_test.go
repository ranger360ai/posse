package treepins

// QA pin for ranger-base-n4wt8 — every PID this repo ships renders a seat git
// identity.
//
// A crew seat's commits carry the persona's own git identity, set in the seat
// env by planLaunch (operator ruling 2026-12-16, option (a) of that bead;
// internal/posse/seatidentity.go carries the reasoning). The render DECLINES a
// persona name it cannot put in an e-mail address, which is the right answer
// for a name carrying `<` or `>` — those are the two bytes git refuses in an
// ident outright, so rendering one would make every commit in that persona's
// seats fail at rc 128 rather than carry a wrong name.
//
// The cost of that decline is silence: a declined seat commits exactly as
// every seat did before the bead, under the operator's own global identity,
// which is the misattribution 869413b5 was filed for. So the decline needs a
// control, and the control has to be over the PIDs that are REAL rather than
// over a name a test invented. It lives here and not beside the other four
// arms in internal/posse because it reads the tree — a directory enumeration
// rooted at a relative path, which is this package's key — and ADR 0098's
// complement door (`make treepins-check`) therefore runs it the moment it is
// written, with no hand-written Makefile entry anywhere.
//
// The naming arm is the one a reader should not skip: "every shipped PID
// renders SOMETHING" is satisfied by a render that answers the same identity
// for all of them, which would be worse than no render at all — every seat on
// the box commits as one persona and `git log` says so confidently. So the
// identity is asserted to carry the PID's own name and to be distinct across
// the shelf.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ranger360ai/posse/internal/posse"
)

func TestQAEveryShippedPIDRendersASeatGitIdentity(t *testing.T) {
	t.Parallel()
	ents, err := os.ReadDir(filepath.Join("examples", "agents"))
	if err != nil {
		t.Fatalf("the shipped PIDs: %v", err)
	}
	seen := map[string]string{} // rendered committer e-mail -> the PID that rendered it
	for _, e := range ents {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
			continue
		}
		name := strings.TrimSuffix(e.Name(), ".md")
		vars, why := posse.SeatIdentityVars(name)
		if why != "" || len(vars) != posse.SeatIdentityVarCount {
			t.Errorf("the shipped PID %q renders no seat git identity (%s) — its seats commit under the operator's own name, which is what ranger-base-n4wt8 closed", name, why)
			continue
		}
		env := map[string]string{}
		for _, v := range vars {
			env[v.Key] = v.Value
		}
		for _, k := range posse.SeatIdentityNames() {
			if !strings.Contains(env[k], name) {
				t.Errorf("the shipped PID %q renders %s = %q, which does not name the persona — a seat identity that is not the seat's is worse than none", name, k, env[k])
			}
		}
		email := env["GIT_COMMITTER_EMAIL"]
		if other, dup := seen[email]; dup {
			t.Errorf("the shipped PIDs %q and %q both commit as %q — one identity for two personas says nothing a reader can use", name, other, email)
		}
		seen[email] = name
	}
	if len(seen) == 0 {
		t.Fatal("no shipped PIDs were read, so this pin asserts nothing (the negative-control trap in NOTES.md)")
	}
	t.Logf("read %d shipped PIDs, each rendering its own seat git identity", len(seen))
}
