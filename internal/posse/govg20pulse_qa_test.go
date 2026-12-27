//go:build !posse_arm2 && !posse_arm3

package posse

// G20 reaches the PULSE FEED, which is the surface ranger-base-pnclw's bead
// actually asked about (ranger-base-rdxov, verifying ranger-base-pnclw).
//
// The five pins that shipped with the row all stop at ShopCheck, and they
// say so: "the only way the pulse and `posse status` ever see it". That is
// true and it is one hop short of the claim the bead makes — the incident
// was two pulse heartbeats that carried other rows and not this one, so what
// has to be shown is an entry in `state/pulse.feed`, the file the
// coordinator's `posse pulse wait` blocks on. `posse status` was MEASURED
// rendering the row on 2026-12-27 (over a scratch RHQ_HOME: no row
// with no manifest, `URGENT G20 … changed config.yaml …` with a manifest
// that does not match, no row again once the manifest is removed); this pin
// is the feed half, and it is the half no command can be typed for, because
// a tick is computed by the watch loop and never by a verb.
//
// Two ticks over ONE home, in order, so the second is evidence: the first
// tick is the control that the feed does not already carry the key, and it
// also proves the rig delivers at all (`pulse-unarmed` lands in the same
// file). Without it a green read of tick two could be a feed that carries
// every key ever named.

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestQAG20ReachesThePulseFeedAndNotBeforeTheHomeDrifts(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	target := personaSession(t, b, fake, "coordinator-work", "coordinator", "idle", false)
	os.WriteFile(filepath.Join(fake, "agents.json"), []byte(
		`[{"agent":"claude","agent_status":"idle","pane_id":"`+target+`:p1","workspace_id":"`+target+`"}]`), 0o644)
	govRepo(t, b)

	d := newTestDispatcher(t, b)
	cfg := PulseConfig{Armed: true, Persona: "coordinator", Renag: 30 * time.Minute, Feed: true}
	const key = "constitution-unratified"

	// Tick 1 · no manifest, so the launch verify is OK and there is no row.
	d.pulseOnce(cfg)
	first, err := os.ReadFile(PulseFeedPath(b.App))
	if err != nil {
		t.Fatalf("the rig delivered nothing at all, so tick two proves nothing: %v", err)
	}
	if len(first) == 0 {
		t.Fatal("empty feed after the first tick — the rig delivered nothing, so tick two proves nothing")
	}
	if strings.Contains(string(first), key) {
		t.Errorf("%s is in the feed before the home drifted:\n%s", key, first)
	}

	// Tick 2 · the 2026-12-27 incident reduced: promoted.json names
	// config.yaml with a hash that is not config.yaml's.
	write(t, b.App.PromoteManifestPath(),
		`{"version":1,"promoted_at":"2026-12-26T00:00:00Z","files":{"config.yaml":`+
			`"0000000000000000000000000000000000000000000000000000000000000000"}}`+"\n")
	d.pulseOnce(cfg)
	second, err := os.ReadFile(PulseFeedPath(b.App))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(second), key) {
		t.Errorf("a home that does not match its manifest left no pulse entry — the ~90 minutes "+
			"of silence ranger-base-pnclw was filed on is unchanged:\n%s", second)
	}
}
