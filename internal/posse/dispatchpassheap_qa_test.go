//go:build !posse_arm2 && !posse_arm3

package posse

// One dispatch PASS's heap, bounded (ranger-base-i2vhy F5, from
// ranger-base-wb1hn's verify of ranger-base-3ywg2).
//
// ranger-base-3ywg2 was a pass peaking near 3.0 GB on a 27 GB box shared with
// up to six seats, and what landed for it bounds one census WALK
// (TestQABeadLossCensusDoesNotReadTheHistoryIntoMemory, 64 MB). The bead's
// own acceptance asked for the other thing — "profile one pass (pprof heap)
// and bound the peak; a pin that one pass over a store of this size stays
// under, say, 500 MB" — and nothing in the tree had it: MEASURED 2026-12-28,
// `grep -rn 'HeapSys' --include='*_test.go' internal/posse cmd` named the two
// walk pins and nothing else. So the OUTCOME was fixed and verified (the live
// ranger loop read 0.22 GB of peak RSS over 47 minutes and many passes), and
// the GUARD was walk-shaped: a future retention anywhere else in a pass
// reproduces 3ywg2 with nothing going red.
//
// This is the pass-shaped half. It runs one whole pass — the bead-loss alarm,
// the queue read, the launch decisions, the epilogue — in a CHILD PROCESS
// over a history whose `log -p` output is far larger than the box wants to
// hold, and asserts the child's heap stays under a budget that is nowhere
// near what holding that history costs. It is deliberately NOT a pin on the
// census: the census has its own, one file away, and this one has to stay
// true of code that has not been written yet.
//
// The reading is the pass's OWN process, which is where the 3.0 GB was. A
// pass forks git and the two fake substrates, and their pages are theirs —
// what this measures is what posse itself retains while a pass is in flight.
//
// WHY THE COUNTERFACTUAL IS A WALK AND NOT A PASS: removedBeads is reached
// through WarnLostBeads with nothing to inject at, so there is no "pass that
// slurps" to run. What the slurp arm proves is the thing a budget assertion
// needs proved — that this fixture's history is large enough that a pass
// holding it could not come in under the budget. It is the same
// counterfactual the walk pins use, read against this budget instead of
// theirs.

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
)

// dphBudget is what one dispatch pass may take from the OS for its heap.
//
// Derived, not tuned: a pass's own floor is the census walk's budget
// (blsBudget, 64 MB — one line of the census at a time plus the Go runtime)
// plus the bd projection it legitimately holds for the whole pass, which is
// bounded by the number of BEADS and not by the history. Twice blsBudget is
// that with room.
//
// MEASURED 2026-12-28 on the crew box, over blsFixture (216 MB of `log -p`
// over a 365 KB store in 300 commits, 900 lost beads named, 1 bead
// dispatched): one pass took 11 MB of heap and 27 MB of peak RSS — a sixth
// of this budget — against 775 MB for the slurp this replaced. The pin's own
// wall is 4.3s warm.
//
// MUTATION-CHECKED, and the mutant is the class rather than the bead: one
// `gitBead(… log -p …)` whose result is discarded, added to LostBeads, is a
// pass retaining its history for no reason anybody would defend. It reds this
// at 551 MB — and TestQABeadLossCensusDoesNotReadTheHistoryIntoMemory, the
// walk pin, stays GREEN under it, which is the whole of ranger-base-i2vhy F5:
// a retention outside removedBeads is invisible to a pin whose subject is
// removedBeads.
//
// If a change makes a pass need more than this, the pass is holding
// something it should be streaming, and raising the budget is the wrong
// repair — that is exactly the move that would have hidden
// ranger-base-3ywg2.
const dphBudget = 2 * blsBudget

const (
	dphEnvFixture  = "RHQ_QA_DISPATCH_PASS_HEAP_FIXTURE"
	dphChildPrefix = "DISPATCH-PASS-HEAP"
)

// TestQADispatchPassDoesNotHoldTheHistoryItWalks is the pass-level bound.
func TestQADispatchPassDoesNotHoldTheHistoryItWalks(t *testing.T) {
	t.Parallel()
	fixture, dropped := blsFixture(t)

	// A pass that held this history would hold at least its bytes: reading N
	// bytes into one []byte takes N from the heap, and bytes.Buffer's
	// doubling makes it closer to 2N. Stated as a guard so that shrinking
	// the fixture cannot quietly turn the assertion below into decoration.
	diffBytes := blsDiffSize(t, fixture)
	if diffBytes < dphBudget {
		t.Fatalf("the fixture proves nothing: its `log -p` output is %s, which a pass "+
			"could hold whole and still come in under the %s budget (grow blsCommits/blsBeads)",
			blsBytes(diffBytes), blsBytes(dphBudget))
	}

	pass := dphPass(t, fixture)

	// The pass must have DONE the thing: a pass that censuses nothing is
	// cheap, and without this the pin passes for an alarm that has been
	// disarmed and a queue that was never read.
	if pass.Lost == 0 {
		t.Fatalf("the pass named 0 lost beads over a fixture that drops %s — this pin is "+
			"measuring a pass that is not working\n%s", dropped, pass.Log)
	}
	if pass.Dispatched == 0 {
		t.Fatalf("the pass dispatched nothing, so what this measured is not a pass\n%s", pass.Log)
	}

	if pass.HeapSys > dphBudget {
		t.Errorf("one dispatch pass took %s of heap from the OS over a %s history — over "+
			"the %s budget. Something in the pass is HOLDING what it walks; find it before "+
			"raising this number, because a pass that retains per-history memory is "+
			"ranger-base-3ywg2 whatever it is retaining\n%s",
			blsBytes(pass.HeapSys), blsBytes(diffBytes), blsBytes(dphBudget), pass.Log)
	}

	// The counterfactual, over the same fixture: the read ranger-base-3ywg2
	// removed from this pass must still be over the PASS budget here, or this
	// fixture's history is too small for the assertion above to mean anything.
	slurp := blsWalk(t, fixture, "slurp")
	if slurp.HeapSys <= dphBudget {
		t.Errorf("the slurping counterfactual came in UNDER the %s pass budget (%s of heap) "+
			"— this fixture can no longer tell a pass that streams its history from one "+
			"that holds it, so grow it (blsCommits/blsBeads) rather than trusting the pass "+
			"above\n%s", blsBytes(dphBudget), blsBytes(slurp.HeapSys), slurp.Log)
	}

	t.Logf("one pass over a %s `log -p` history (%s store, %d commits): %s of heap, "+
		"%s peak RSS, %d lost beads named, %d dispatched — budget %s, and the slurp this "+
		"replaced takes %s",
		blsBytes(diffBytes), blsBytes(blsStoreSize(t, fixture)), blsCommits,
		blsBytes(pass.HeapSys), blsBytes(pass.PeakRSS), pass.Lost, pass.Dispatched,
		blsBytes(dphBudget), blsBytes(slurp.HeapSys))
}

// TestQADispatchPassHeapChild is the child half: one pass, then its own heap
// reading on stdout. It is a helper and not a test — it does nothing when the
// environment does not name a fixture, so an ordinary `go test` run and every
// `-run` door pass over it.
func TestQADispatchPassHeapChild(t *testing.T) {
	fixture := os.Getenv(dphEnvFixture)
	if fixture == "" {
		t.Skip("child half: no fixture named")
	}
	b, _ := newTestBackend(t)
	d := newTestDispatcher(t, b)
	// Dry run, for the same reason the alarm's own pass-level pin uses one:
	// the bead-loss census runs under --dry-run deliberately, and a pass that
	// really launched would measure a fake substrate's bookkeeping rather
	// than the pass.
	d.DryRun = true
	writePersona(t, b.App, "ranger", "[go]")
	// The store of record answers EMPTY, so every id the census saw leave is
	// a loss with nothing accounting for it — the alarm's loudest shape, and
	// the one that makes the pass walk the whole ledger path as well as the
	// census.
	qblLive(t, fixture)
	if err := os.WriteFile(filepath.Join(fixture, "fake-ready.json"),
		[]byte(`[{"id":"bls-0001","title":"t","labels":["go"]}]`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(b.App.ConfigPath, []byte("beads:\n  - "+fixture+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	var errb strings.Builder
	d.Err = &errb

	// The reading must be of the PASS, so take it after the runtime, this
	// binary's own init and the fixture above have settled.
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)

	n, err := d.Run("", "", 0)

	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	if err != nil {
		fmt.Printf("%s err %v\n", dphChildPrefix, err)
		return
	}
	// HeapSys is heap taken FROM THE OS and is the high-water mark this test
	// is about: a pass that held a 767 MB history had to ask the OS for it,
	// and Go does not hand it back inside one short-lived child. TotalAlloc
	// is the wrong reading and is recorded so nobody reaches for it — a pass
	// CHURNS on the order of what it reads either way, and what separates a
	// pass that streams from one that holds is retention.
	fmt.Printf("%s lost=%d dispatched=%d heapsys=%d totalalloc=%d peakrss=%d\n",
		dphChildPrefix, strings.Count(errb.String(), "bead-loss: "), n,
		after.HeapSys, after.TotalAlloc-before.TotalAlloc, blsPeakRSS())
}

type dphReading struct {
	Lost       int
	Dispatched int
	HeapSys    uint64
	PeakRSS    uint64
	Log        string
}

// dphPass runs one dispatch pass in its own process and returns what it
// reported.
func dphPass(t *testing.T, fixture string) dphReading {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestQADispatchPassHeapChild$", "-test.v")
	// The child must run as a plain test binary: TestMain turns it into a
	// fake substrate whenever RHQ_FAKE_HERDR is set, which would put another
	// program's allocations in the reading — and would leave this child
	// answering as a fake `bd` instead of running a pass at all. TestMain
	// sets the variable again for the child's OWN substrates, so stripping it
	// here costs the pass nothing.
	var env []string
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "RHQ_FAKE_HERDR=") {
			env = append(env, kv)
		}
	}
	cmd.Env = append(env, dphEnvFixture+"="+fixture)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("pass child: %v\n%s", err, out)
	}
	line := ""
	for _, ln := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(strings.TrimSpace(ln), dphChildPrefix) {
			line = strings.TrimSpace(ln)
		}
	}
	if line == "" {
		t.Fatalf("pass child printed no reading:\n%s", out)
	}
	r := dphReading{Log: line}
	for _, f := range strings.Fields(line)[1:] {
		k, v, ok := strings.Cut(f, "=")
		if !ok {
			t.Fatalf("pass child printed %q, which is not a reading:\n%s", line, out)
		}
		n, perr := strconv.ParseUint(v, 10, 64)
		if perr != nil {
			t.Fatalf("pass child: %s=%q is not a number (%v)", k, v, perr)
		}
		switch k {
		case "lost":
			r.Lost = int(n)
		case "dispatched":
			r.Dispatched = int(n)
		case "heapsys":
			r.HeapSys = n
		case "peakrss":
			r.PeakRSS = n
		}
	}
	return r
}
