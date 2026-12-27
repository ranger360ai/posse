//go:build !posse_arm2 && !posse_arm3

package posse

// ADR 0103 D1's readers, for the two properties ranger-base-grqp5 (slice 2)
// put a caller behind. Has/HasAny/TierOverride/Display are exercised by the
// sites that call them; First and LaunchShare.In are the two whose ORDER and
// GATE a reader would otherwise have to take on the comment's word.

import (
	"os"
	"path/filepath"
	"testing"
)

// First answers in the BEAD's order and not the set's — the property ADR
// 0003 §2 ("tier_by_label, first matching label in bead order") rests on now
// that BeadTier asks through the Route registry's own arm, which answers
// sorted. A reader who reached for HasAny plus a range over the Routes would
// pass every other test in this package and silently reorder that decision.
func TestBeadLabelsFirstAnswersInBeadOrder(t *testing.T) {
	t.Parallel()
	a, b, c := testRoute("a"), testRoute("b"), testRoute("c")
	first := func(bl BeadLabels, rs ...Route) string {
		r, ok := bl.First(rs...)
		if !ok {
			// The zero Route is no label, so the bool is the answer and
			// `-` is how this table says so without reading r.
			return "-"
		}
		return r.String()
	}

	for _, tc := range []struct {
		bl   BeadLabels
		rs   []Route
		want string
		what string
	}{
		// Both orders, over one set offered in one order: the bead decides.
		{BeadLabels{"b", "a"}, []Route{a, b}, "b", "the bead's order, not the set's"},
		{BeadLabels{"a", "b"}, []Route{a, b}, "a", "the bead's order, the other way round"},
		{BeadLabels{"z", "b"}, []Route{a, b}, "b", "a label the set does not name decides nothing"},
		{BeadLabels{"  b  "}, []Route{a, b}, "b", "trimmed on the bead's side, exactly as Has is"},
		{BeadLabels{"z"}, []Route{a, b}, "-", "no match is false, not the first Route"},
		{BeadLabels{"a"}, nil, "-", "an empty set carries no label"},
		{nil, []Route{a, b}, "-", "an unlabelled bead carries none either"},
	} {
		if got := first(tc.bl, tc.rs...); got != tc.want {
			t.Errorf("%v.First(%v) = %q, want %q — %s", []string(tc.bl), tc.rs, got, tc.want, tc.what)
		}
	}

	// The Route it returns is the one the CALLER passed, reason and all —
	// BeadTier indexes `tier_by_label:` with it, and the freeze refusal
	// prints its why.
	if r, _ := (BeadLabels{"c"}).First(a, b, c); r != c {
		t.Errorf("First returned %#v, want the caller's own Route %#v", r, c)
	}
}

// LaunchShare.In is the share's class test, and the ARMED gate is the whole
// of it besides the label: a dormant or unconfigured share puts no bead in a
// class, however the bead is labelled (ADR 0011 §5). It asks through
// `launch_share_label:`'s registry arm since ranger-base-grqp5, which is why
// the trimming case is here too — that arm's Route goes through Has.
func TestLaunchShareInIsArmedPlusTheLabel(t *testing.T) {
	t.Parallel()
	armed := LaunchShare{Label: "project", Share: 2, Remainder: 4, Configured: true}
	if !armed.In(BeadLabels{"code", "project"}) {
		t.Error("an armed share must put a bead carrying its label in its class")
	}
	if !armed.In(BeadLabels{" project "}) {
		t.Error("the label is trimmed on the bead's side, as every BeadLabels read is")
	}
	if armed.In(BeadLabels{"code"}) {
		t.Error("a bead not carrying the label is in the remainder")
	}
	dormant := LaunchShare{Label: "project", Dormant: "launch_share: is unset", Configured: true}
	if dormant.In(BeadLabels{"project"}) {
		t.Error("a DORMANT share classifies nothing — nothing is split (ADR 0011 §5)")
	}
	if (LaunchShare{}).In(BeadLabels{"project"}) {
		t.Error("an unconfigured share classifies nothing")
	}
	// And the arm it asks through is the configured key's, so the label it
	// registers for the freeze refusal is the same one In matches on.
	home := t.TempDir()
	a := &App{Home: home, ConfigPath: filepath.Join(home, "config.yaml")}
	if err := os.WriteFile(a.ConfigPath, []byte("launch_share_label: project\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rs := launchShareLabelArm.routes(a)
	if len(rs) != 1 || rs[0].String() != armed.Label {
		t.Errorf("launch_share_label arm = %v, want one Route for %q — In and the refusal must read one key", rs, armed.Label)
	}
}
