package main

// FREEZE's two verbs (ADR 0102 D1-D2, bead ranger-base-miei8) as an operator
// meets them: `posse freeze <label> "<why>"`, bare `posse freeze`, and
// `posse thaw <label>`.
//
// The store's own claims are internal/posse/freeze_test.go's (arm 2) and the
// gate's are internal/posse/freezegate_test.go's (arm 2, ADR 0102 D3/D5,
// bead ranger-base-6moz5). What this file is for is the half that only
// exists in main's switch: the arity — a verb whose NO-ARGUMENT form is a
// listing cannot have its no-argument form die with a usage line — the exit
// codes, and that each refusal reaches the operator's terminal rather than
// being swallowed into a zero exit.
//
// Two of its arms were WRITTEN TO BE REPLACED and were, under
// ranger-base-6moz5: the verb's "dispatch does not read a freeze yet"
// sentence, and the bare listing's claim to print no bead count. Both are now
// the positive, and each says at its site what it used to say — the deferral
// ending is the observable, and an assertion deleted instead of moved would
// have hidden it.

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// freezeHome is an instance with one routing PID and a coordinator, which is
// the fixture both of D2's sides need: a label `developer` routes on, and a
// label nobody does.
//
// It also configures ONE beads store, with a lineage in it, because bare
// `posse freeze` prints the count of open beads each freeze holds (D1, landed
// with the gate under ranger-base-6moz5) and that count is a store read. Two
// of the four rows are held under `frozen-upstream` — the labelled one, and
// the one filed `discovered-from` it — so the number the listing prints is
// the one-hop predicate's answer and not an arity.
//
// A `beads:` key rather than none, deliberately: with the key absent
// BeadsDirs falls back to the process's cwd (beads.go), which for a test
// binary is whatever directory the suite ran in — a store nothing here
// declared, answering who knows what.
func freezeHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	if err := os.MkdirAll(filepath.Join(home, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "agents", "developer.md"),
		[]byte("---\nname: developer\ndescription: dev\nlabels: [code, bug]\n---\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	repo := t.TempDir()
	if err := os.WriteFile(filepath.Join(repo, "fake-list-all.json"), []byte(`[
	  {"id":"f-label","status":"open","labels":["frozen-upstream"],"dependencies":[]},
	  {"id":"f-child","status":"open","labels":[],"dependencies":[{"depends_on_id":"f-label","type":"discovered-from"}]},
	  {"id":"f-grand","status":"open","labels":[],"dependencies":[{"depends_on_id":"f-child","type":"discovered-from"}]},
	  {"id":"f-block","status":"open","labels":[],"dependencies":[{"depends_on_id":"f-label","type":"blocks"}]}
	]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "config.yaml"),
		[]byte("coordinator: coordinator\nbeads:\n  - "+repo+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writeExec(t, home, "bd", fakeBdScript)
	return home
}

// runFreeze runs the binary against that home AS THE OPERATOR, and the
// RHQ_PERSONA="" is the load-bearing line (ranger-base-1na7y's class):
// readyEnv starts from os.Environ(), and a test run from a dispatched SEAT
// inherits that seat's own RHQ_PERSONA — so without shedding it every arm
// here would read as "developer may not pause the shop" and the test would be
// green over a product that never ran. persona lets an arm put one back.
func runFreeze(t *testing.T, bin, home, persona string, args ...string) (int, string) {
	t.Helper()
	cmd := exec.Command(bin, args...)
	cmd.Env = readyEnv(t, home, "RHQ_PERSONA="+persona, "RHQ_BD_BIN="+filepath.Join(home, "bd"))
	out, err := cmd.CombinedOutput()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatalf("posse %s: %v", strings.Join(args, " "), err)
	}
	return code, string(out)
}

// The round trip, in the order an operator types it: nothing frozen, a
// freeze, the listing, a second freeze that keeps the first, the thaw, and
// the thaw again. Every step's exit code is zero — a thaw that can fail is
// one more thing to get right while the work is stopped.
func TestFreezeAndThawRoundTripThroughTheVerbs(t *testing.T) {
	bin := buildRhq(t)
	home := freezeHome(t)

	code, out := runFreeze(t, bin, home, "", "freeze")
	if code != 0 || !strings.Contains(out, "nothing frozen") {
		t.Fatalf("bare `posse freeze` on a shop with no freeze: code=%d\n%s", code, out)
	}

	code, out = runFreeze(t, bin, home, "", "freeze", "frozen-upstream", "the operator froze all work on it")
	if code != 0 {
		t.Fatalf("freeze: code=%d\n%s", code, out)
	}
	for _, want := range []string{"frozen: frozen-upstream", "by operator", "why: the operator froze all work on it", "posse thaw frozen-upstream"} {
		if !strings.Contains(out, want) {
			t.Errorf("the freeze must name %q:\n%s", want, out)
		}
	}
	// AND WHAT IT NOW HOLDS. Until ranger-base-6moz5 this arm asserted the
	// opposite sentence — "dispatch does not read a freeze yet" — because
	// the store slice shipped ahead of its gate and said so, a freeze that
	// looks set and is not being the incident ADR 0102 was written for. D3
	// and D5's gate landed, so the verb says what dispatch actually does,
	// and the assertion moved with it rather than being deleted.
	//
	// The ONE HOP is in the sentence on purpose: it is the bound the ADR's
	// whole measurement rests on, and an operator who reads "inherited" as
	// "transitive" arms the freeze on the wrong bead.
	for _, want := range []string{"the next dispatch pass holds", "discovered-from one", "one hop, never transitive"} {
		if !strings.Contains(out, want) {
			t.Errorf("the freeze must say what dispatch now holds (%q):\n%s", want, out)
		}
	}
	if strings.Contains(out, "does not read a freeze yet") {
		t.Errorf("the gate is landed and the verb must stop saying it is not:\n%s", out)
	}
	// D1's store of record, named by the one thing `posse thaw` can address.
	if _, err := os.Stat(filepath.Join(home, "state", "freeze", "frozen-upstream.yaml")); err != nil {
		t.Errorf("state/freeze/<label>.yaml: %v", err)
	}

	// D1's count, landed with the gate (ranger-base-6moz5) — and this arm
	// moved rather than being deleted: it used to assert the listing claimed
	// NO count, because the store slice had no store read to back one. It
	// has the predicate now, so the number is printed, and the listing's
	// whole shape changed with it (`frozen: 2 bead(s) under X` where it read
	// `frozen: X`).
	//
	// TWO is the one-hop predicate's own answer over freezeHome's store, not
	// an arity: four open beads, one carrying the label, one filed
	// discovered-from it, one two hops out and one `blocks` away. A listing
	// that counted every bead would say 4 and one that counted only the
	// labelled would say 1.
	code, out = runFreeze(t, bin, home, "", "freeze")
	if code != 0 || !strings.Contains(out, "frozen: 2 bead(s) under frozen-upstream") {
		t.Fatalf("bare `posse freeze` must list what is in force, with D1's count: code=%d\n%s", code, out)
	}

	// A second freeze keeps the first, for `posse pause`'s reason:
	// overwriting would move `at:` forward and lose the reason the work
	// actually stopped, and the intent is already in force.
	code, out = runFreeze(t, bin, home, "", "freeze", "frozen-upstream", "a different reason")
	if code != 0 || !strings.Contains(out, "already frozen: frozen-upstream") {
		t.Fatalf("a second freeze: code=%d\n%s", code, out)
	}
	if !strings.Contains(out, "the operator froze all work on it") || strings.Contains(out, "a different reason") {
		t.Errorf("the standing freeze's reason must be the one that survives:\n%s", out)
	}

	code, out = runFreeze(t, bin, home, "", "thaw", "frozen-upstream")
	if code != 0 {
		t.Fatalf("thaw: code=%d\n%s", code, out)
	}
	for _, want := range []string{"thawed frozen-upstream", "by operator", "the operator froze all work on it", "labels stay on the beads"} {
		if !strings.Contains(out, want) {
			t.Errorf("the thaw must name what it lifted and what it left: %q\n%s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(home, "state", "freeze", "frozen-upstream.yaml")); !os.IsNotExist(err) {
		t.Errorf("the freeze file survived the thaw: %v", err)
	}

	code, out = runFreeze(t, bin, home, "", "thaw", "frozen-upstream")
	if code != 0 || !strings.Contains(out, "not frozen: frozen-upstream") {
		t.Errorf("a thaw is idempotent: code=%d\n%s", code, out)
	}
}

// Both of D1's and D2's refusals, as the operator sees them: a nonzero exit,
// the reason on the terminal, and nothing frozen.
func TestFreezeRefusalsReachTheTerminalAndFreezeNothing(t *testing.T) {
	bin := buildRhq(t)
	home := freezeHome(t)

	for _, tc := range []struct {
		name  string
		label string
		want  []string
	}{
		// D1: the label becomes a filename.
		{"a path-shaped label", "../escape", []string{"not a label token"}},
		{"a label with a space", "frozen upstream", []string{"not a label token"}},
		{"a label that reads as a flag", "-frozen", []string{"not a label token"}},
		// D2: the key is a label carried by no PID.
		{"a label a PID routes on", "code", []string{"must not route", "developer", "code, bug"}},
		{"and any of that PID's labels, not only the first", "bug", []string{"must not route", "developer"}},
		// D2 as AMENDED (ranger-base-r2l4r): a label posse's OWN code or
		// config reads back off a bead, which no PID carries. These are the
		// five the finding measured through this very binary — each exited
		// 0 and wrote the file before the amendment — plus `ci-red`, which
		// escaped with them unprobed. The refusal names the SITE, because
		// here there is no PID to name.
		{"the escalation rung", "question", []string{"must not route", "operator's lane", "govern.go"}},
		{"the other ASK label", "risk", []string{"must not route", "governance G3"}},
		{"a bead CLASS, not a lane", "debt", []string{"must not route", "bead CLASS", "beads.go"}},
		{"what withholds a bead from a public rendering", "vuln-private", []string{"must not route", "withholds", "vulnprivate.go"}},
		{"ci-watch's own dedupe", "ci-red", []string{"must not route", "ci-watch dedupe", "ciwatch.go"}},
		// And the member the amendment itself missed, measured through this
		// binary the same way (ADR 0103 Context, ranger-base-2vqz7): `adr`
		// is a `tier_by_label:` key, and this home configures no such key,
		// so the ADR default routes on it. The only PID here carries
		// `[code, bug]`, which is the whole point — on an instance with no
		// architect PID the roster walk says nothing and this exited 0.
		{"a tier the shop hires at", "adr", []string{"must not route", "tier_by_label:", "BeadTier", "dispatch.go"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, out := runFreeze(t, bin, home, "", "freeze", tc.label, "a real reason")
			if code == 0 {
				t.Fatalf("`posse freeze %s` exited 0:\n%s", tc.label, out)
			}
			for _, want := range tc.want {
				if !strings.Contains(out, want) {
					t.Errorf("the refusal must say %q:\n%s", want, out)
				}
			}
			if ents, _ := os.ReadDir(filepath.Join(home, "state", "freeze")); len(ents) != 0 {
				t.Errorf("a refused freeze left %d file(s) in the store", len(ents))
			}
		})
	}

	// The control: the one kind of label D2 allows goes through, so the
	// refusals above are a predicate and not a verb that refuses everything.
	if code, out := runFreeze(t, bin, home, "", "freeze", "frozen-upstream", "a real reason"); code != 0 {
		t.Fatalf("a label no PID routes on is exactly what D2 asks for: code=%d\n%s", code, out)
	}
}

// D1: "Who may write a freeze is PauseActor's answer: the operator, and the
// coordinator." Both verbs ask, and a refused persona gets PauseActor's own
// message — there is no second authority here to drift from it.
func TestFreezeAndThawRefuseANonAuthorisedPersona(t *testing.T) {
	bin := buildRhq(t)
	home := freezeHome(t)
	// Something to try to thaw, so the thaw arm is refused by the authority
	// and not by there being nothing there.
	if code, out := runFreeze(t, bin, home, "", "freeze", "frozen-upstream", "a real reason"); code != 0 {
		t.Fatalf("fixture: code=%d\n%s", code, out)
	}

	for _, args := range [][]string{
		{"freeze", "frozen-other", "a real reason"},
		{"thaw", "frozen-upstream"},
	} {
		code, out := runFreeze(t, bin, home, "developer", args...)
		if code == 0 {
			t.Fatalf("`posse %s` as developer exited 0:\n%s", strings.Join(args, " "), out)
		}
		// PauseActor's words, naming who asked and who may.
		for _, want := range []string{"developer", "may not pause the shop", "coordinator", "ADR 0029"} {
			if !strings.Contains(out, want) {
				t.Errorf("`posse %s` refusal must say %q:\n%s", strings.Join(args, " "), want, out)
			}
		}
	}
	// Neither refusal touched the store.
	if _, err := os.Stat(filepath.Join(home, "state", "freeze", "frozen-upstream.yaml")); err != nil {
		t.Errorf("a refused thaw lifted the freeze anyway: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, "state", "freeze", "frozen-other.yaml")); !os.IsNotExist(err) {
		t.Errorf("a refused freeze wrote its file anyway: %v", err)
	}

	// The coordinator is the other half of PauseActor's answer, and the one
	// this ADR exists for: she is the one carrying the hand-built freeze
	// today.
	if code, out := runFreeze(t, bin, home, "coordinator", "thaw", "frozen-upstream"); code != 0 || !strings.Contains(out, "by coordinator") {
		t.Errorf("the coordinator may thaw, as herself: code=%d\n%s", code, out)
	}
}

// The arity, which is the one thing about this verb that is not `pause`'s.
// Bare `posse freeze` is a LISTING, so it may not die with a usage line; a
// label with no why must, because the why is mandatory.
func TestFreezeArityKeepsTheBareFormAListing(t *testing.T) {
	bin := buildRhq(t)
	home := freezeHome(t)

	if code, out := runFreeze(t, bin, home, "", "freeze"); code != 0 || strings.Contains(out, "usage:") {
		t.Errorf("bare `posse freeze` must list, not print a usage: code=%d\n%s", code, out)
	}
	code, out := runFreeze(t, bin, home, "", "freeze", "frozen-upstream")
	if code == 0 || !strings.Contains(out, "usage:") {
		t.Errorf("a label with no why must print the usage and exit nonzero: code=%d\n%s", code, out)
	}
	if ents, _ := os.ReadDir(filepath.Join(home, "state", "freeze")); len(ents) != 0 {
		t.Errorf("a freeze with no why froze something anyway: %v", ents)
	}
	// And the usage names both forms, because an operator who got it wrong
	// has to be able to see which one they meant.
	for _, want := range []string{"posse freeze <label>", "list the freezes in force"} {
		if !strings.Contains(out, want) {
			t.Errorf("the usage must name %q:\n%s", want, out)
		}
	}
	// `posse thaw` with no label is an ordinary need() arity.
	if code, out := runFreeze(t, bin, home, "", "thaw"); code == 0 || !strings.Contains(out, "posse thaw <label>") {
		t.Errorf("`posse thaw` with no label: code=%d\n%s", code, out)
	}
}
