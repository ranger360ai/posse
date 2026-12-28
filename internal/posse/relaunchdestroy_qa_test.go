//go:build !posse_arm2 && !posse_arm3

package posse

// QA pins for ranger-base-qywy1 — ADR 0080 D10 at the OTHER caller.
//
// reclaim is not the only line that unlinks a session record on proven
// death. clearDeadMeta (relaunch.go) does it too, under the same launcher
// lock and through the same predicate (provenClearable -> mustNotOrphan ->
// idEvidence -> seatEvidence), on the relaunch path where the occupant's
// listing does not hold the recorded seat (closeRecorded's !ours branch). On
// a non-herdr occupant that is the same leak one caller over: a Rex seat
// whose block has closed is absent from List(), seatEvidence proves it dead,
// and the record went while the session stayed on the server holding one of
// the `--max-sessions` slots every posse home on that server shares
// (ADR 0080 D2). MEASURED 2026-11-06 (ranger-base-43mxx, cited as theirs —
// nothing here was measured against a server): three such sessions at
// `--max-sessions 3` filled the cap and the fourth create was refused `409
// conflict`.
//
// WHAT THESE ARMS ARE ABOUT, since none of it shows in a green run:
//
//  1. the destroy comes BEFORE the unlink and under the launcher lock, aimed
//     by the seat the RECORD names. Unlink first and nothing is left that
//     names the id; destroy before the re-proof and the evidence was read
//     outside the lock.
//  2. it is aimed by the record ON DISK, re-read inside the lock — not by the
//     copy closeRecorded came in holding. Destroy and unlink must be about
//     the same record (rangerhq-3a5t's shape, one act later).
//  3. a destroy that FAILS refuses the relaunch and keeps the record. This is
//     the one answer this path does not take from the prune, and it is this
//     bead's own decision — see the comment on the arm.
//  4. only the occupant's own "I do not hold that id" counts as destroyed.
//     Every other refusal, and an occupant that cannot read its own refusal
//     at all, is a keep ("not available" is never "no").
//  5. a record naming NO workspace names no seat, and nothing is asked. That
//     record is keepRecipe's own, and it is the one record whose whole
//     purpose is to make `posse relaunch` the retry.
//  6. herdr is untouched. A dead herdr workspace is gone, so there is no husk
//     to destroy, and `workspace close` on an id herdr has recycled would
//     close a stranger's workspace.
//
// NO RETRY LOOP HERE, unlike reclaimdestroy_qa_test.go's pruneUntil. That
// loop exists because the prune's answer to a contended launcher lock is to
// spare the file (ADR 0011 §1). A relaunch has no such answer: clearDeadMeta
// goes through underLaunchLock, which WAITS, so every arm below reaches the
// branch under test on its first and only call and a break is red at once.

import (
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"
)

// relaunchDestroyStub is a non-herdr occupant that answers who it is, what it
// holds, and a destroy — and panics by method name on anything else, which is
// the right failure for a pin: a relaunch reaching for a verb ADR 0076 §5
// does not name would be a rule nobody wrote down (muxMetaStub's rule).
//
// It deliberately does NOT implement MuxCloseGone. That is arm 4's "cannot
// read its own refusal" occupant, and making the plain stub the one that
// cannot read it keeps the keep as the default everywhere else in this file.
type relaunchDestroyStub struct {
	Mux
	name    string
	addr    string
	seats   []SeatInfo
	closes  []Seat
	onClose func(Seat) error
}

func (s *relaunchDestroyStub) Server() MuxServer { return MuxServer{Name: s.name, Addr: s.addr} }

func (s *relaunchDestroyStub) List() ([]SeatInfo, error) { return s.seats, nil }

func (s *relaunchDestroyStub) Close(seat Seat) error {
	s.closes = append(s.closes, seat)
	if s.onClose != nil {
		return s.onClose(seat)
	}
	return nil
}

// relaunchGoneStub is the same occupant with the optional half: it can read
// its own refusal (MuxCloseGone). The interface is reached by a type
// assertion on the live occupant, so a rename on either side simply stops
// matching — which is why arm 4 asks for both halves over one board.
type relaunchGoneStub struct {
	*relaunchDestroyStub
	gone string
}

func (s *relaunchGoneStub) CloseSaysGone(err error) bool {
	return err != nil && s.gone != "" && strings.Contains(err.Error(), s.gone)
}

var _ MuxCloseGone = &relaunchGoneStub{}

// relaunchDestroyBoard is the board every arm here is read off: a Rex-shaped
// occupant whose listing does NOT hold the recorded seat, and a record for it
// old enough to be past the prune grace.
//
// The listing carries one seat of somebody else's, for two reasons. It must
// be non-empty or the prune's own belt answers every arm before the destroy
// is reached (emptyBoard, through seatEvidence), and it is a DECOY: a destroy
// aimed off the listing rather than off the record closes it.
//
// The meta the caller gets back is a COPY — writeMeta's argument — which is
// what closeRecorded is handed in production too (the listing pass read it a
// moment ago). Arm 2 is about the gap between that copy and the file.
func relaunchDestroyBoard(t *testing.T, workspace string) (*HerdrBackend, *relaunchDestroyStub, *HerdrMeta) {
	t.Helper()
	b, _ := newTestBackend(t)
	stub := &relaunchDestroyStub{name: MuxRex, addr: "127.0.0.1:7777",
		seats: []SeatInfo{{Seat: Seat{Session: "other-uuid", Pane: "block-9"}, Label: "somebody-else"}}}
	b.Slot = stub
	m := &HerdrMeta{
		Name: "s1", Workspace: workspace, Pane: "block-1", Emoji: "🤠", Agent: "scout",
		Mux: MuxRex, Socket: "127.0.0.1:7777",
		Launched: time.Now().Add(-2 * PruneGrace),
	}
	if err := b.writeMeta(m); err != nil {
		t.Fatal(err)
	}
	return b, stub, m
}

// ─── arm 1: destroy, then unlink, under the lock, aimed by the record ────────

func TestQAARelaunchDestroysAProvenDeadNonHerdrSeatBeforeUnlinkingItsRecord(t *testing.T) {
	t.Parallel()
	b, stub, m := relaunchDestroyBoard(t, "01a1902c-husk")

	// The witnesses are taken INSIDE the destroy, because the ordering claim
	// is about an instant and not about an end state: both orders end with
	// the record gone and the seat closed, and only this tells them apart.
	var sawRecord, sawLock bool
	stub.onClose = func(Seat) error {
		_, err := os.Stat(b.metaPath("s1"))
		sawRecord = err == nil
		// flock is per open file description, so a second open+LOCK_NB from
		// this very process conflicts with the one clearDeadMeta is holding —
		// which is what makes "could not take it" the positive reading here
		// (reclaimdestroy_qa_test.go arm 1 reads the same fact).
		if lock, _ := tryLockLaunches(b.App); lock != nil {
			lock.Release()
		} else {
			sawLock = true
		}
		return nil
	}

	// The real entry: the aiming question answers "not ours" for a seat the
	// occupant is not holding, and closeRecorded hands the record down.
	if ours, err := b.holdsRecorded(m); err != nil || ours {
		t.Fatalf("holdsRecorded answered (%v, %v) for a seat absent from the listing, want (false, nil) — this arm never reaches clearDeadMeta at all", ours, err)
	}
	if err := b.closeRecorded(m, nil); err != nil {
		t.Fatalf("the relaunch refused a seat its own occupant's listing does not hold, which ADR 0076 §5 makes dead: %v", err)
	}

	if len(stub.closes) != 1 {
		t.Fatalf("the relaunch destroyed %d seat(s), want 1 — a seat proven dead on a non-herdr occupant is destroyed and not only forgotten, or the session stays on the server holding one of the --max-sessions slots every home on it shares (ADR 0080 D10)", len(stub.closes))
	}
	// The seat the RECORD names, both ids, and not a session id lifted out of
	// it: the record is what aims it (HerdrMeta.Seat). A destroy aimed off
	// the listing closes the decoy.
	if want := (Seat{Session: "01a1902c-husk", Pane: "block-1"}); stub.closes[0] != want {
		t.Errorf("the destroy was aimed at %+v, want %+v", stub.closes[0], want)
	}
	if !sawRecord {
		t.Error("the record was already unlinked when the destroy ran — the record is the only thing that names that session id, so this order leaks the seat AND loses the evidence that it leaked (ADR 0080 D10)")
	}
	if !sawLock {
		t.Error("the destroy ran with the launcher lock free — clearDeadMeta's whole shape is that the act is taken under ADR 0011 §1's lock with the proof re-taken inside it, and a destroy outside it acts on evidence read before it (rangerhq-3a5t)")
	}
	if _, ok := b.readMeta("s1"); ok {
		t.Error("the record survived a destroy that succeeded — the relaunch's recreate will meet it at mustNotOrphan and refuse to take its own name back")
	}
}

// ─── arm 2: aimed by the record ON DISK ──────────────────────────────────────

// The destroy and the unlink must be about the same record. clearDeadMeta
// takes a NAME and re-reads the file inside the lock — that is what the
// unlink acts on — so a destroy aimed by the caller's in-hand copy can name
// an id the file has not named since before the lock was taken, and then the
// pass destroys one session and unlinks the record of another.
//
// WHAT BEHAVES DIFFERENTLY IF THIS PIN IS DELETED (ADR 0006 §7): nothing
// visible. Every other arm here is green over a board where the copy and the
// file agree, which is every ordinary board — the divergence needs a write
// between the listing pass and the lock, which is exactly rangerhq-3a5t's
// window and exactly what cannot be arranged by accident.
func TestQAATheRelaunchDestroyIsAimedByTheRecordOnDisk(t *testing.T) {
	t.Parallel()
	b, stub, m := relaunchDestroyBoard(t, "01a1902c-ondisk")
	// The copy the pass came in holding names a DIFFERENT seat — the shape a
	// record rewritten under this pass leaves. Neither id is in the listing,
	// so both read as dead and only the aim can tell the two apart.
	stale := *m
	stale.Workspace, stale.Pane = "01a1902c-stale", "block-stale"

	if err := b.closeRecorded(&stale, nil); err != nil {
		t.Fatalf("the relaunch refused: %v", err)
	}
	if len(stub.closes) != 1 {
		t.Fatalf("the relaunch destroyed %d seat(s), want 1", len(stub.closes))
	}
	if want := (Seat{Session: "01a1902c-ondisk", Pane: "block-1"}); stub.closes[0] != want {
		t.Errorf("the destroy was aimed at %+v, want %+v — it is aimed by the copy the caller came in holding, so the pass destroys one session and unlinks the record of another (rangerhq-3a5t)", stub.closes[0], want)
	}
}

// ─── arm 3: a failed destroy REFUSES the relaunch and keeps the record ───────

// THIS IS THE DECISION THIS BEAD OWNED, and it is the one answer clearDeadMeta
// does not take from the prune. D10 fixes the prune's answer as keep the file,
// warn, next pass retries — a prune HAS a next pass and a spared file is its
// ordinary currency. A relaunch has no next pass of its own: it is mid-kill
// with a recreate behind it, and the record is the only thing that names the
// id. Proceeding would unlink it and strand the session permanently, which is
// D10's own leak made permanent by the one call that had the id in its hand.
// So the refusal IS the keep, and the retry is `posse relaunch <name>` — the
// same trade clearDeadMeta already makes for a workspace that answers alive
// and keepRecipe already makes for a record it may not blank.
func TestQAAFailedDestroyRefusesTheRelaunchAndKeepsTheRecord(t *testing.T) {
	t.Parallel()
	b, stub, m := relaunchDestroyBoard(t, "01a1902c-husk")
	stub.onClose = func(Seat) error { return errors.New("the daemon is shutting down") }

	err := b.closeRecorded(m, nil)
	if err == nil {
		t.Fatal("a destroy that FAILED let the relaunch through — the record is the only thing that names that session id, so unlinking it now strands the seat with nothing left to address it by, and no later pass can retry (ADR 0080 D10)")
	}
	// The refusal is what the operator reads, and it has to say both halves:
	// nothing was destroyed, and which server refused and in whose words.
	for _, want := range []string{"was NOT closed", "01a1902c-husk", "the daemon is shutting down", MuxRex, "ADR 0080 D10"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal does not name %q: %v", want, err)
		}
	}
	if _, ok := b.readMeta("s1"); !ok {
		t.Fatal("the record was unlinked by a pass that refused — state/ is outside git, so the id is not recoverable from anywhere else (rangerhq-cpeh)")
	}

	// And the retry is real, not a promise: the same board, asked again. One
	// destroy per attempt, so a pass that refused and asked nothing would
	// leave this at 1.
	if err := b.closeRecorded(m, nil); err == nil {
		t.Fatal("the second attempt proceeded over a destroy that still fails")
	}
	if len(stub.closes) != 2 {
		t.Errorf("the destroy was attempted %d time(s) over two relaunches, want 2 — a kept record whose destroy is never retried is the leak with one extra file", len(stub.closes))
	}

	// The failing arm's own control: once the destroy lands, the record goes.
	// Without it every assertion above is satisfied by a relaunch that
	// refuses unconditionally and clears nothing, ever.
	stub.onClose = nil
	if err := b.closeRecorded(m, nil); err != nil {
		t.Fatalf("the relaunch refused once the destroy succeeded: %v", err)
	}
	if _, ok := b.readMeta("s1"); ok {
		t.Error("the record survived a destroy that succeeded — the keep is unconditional, so nothing is ever cleared and no name can ever be reused")
	}
}

// ─── arm 4: only the occupant's own gone answer is a destroy that happened ──

// The one refusal that is not a failure is the server saying it does not hold
// that id: positive evidence the destroy has already happened, read off the
// occupant's own refusal (MuxCloseGone). Everything else — a server that
// refused, a binary that is not there, an answer that would not parse — is a
// seat still there, and an occupant that cannot read its own refusal at all
// gets the keep, because "not available" is never "no" (ADR 0013 §1).
//
// Both halves over one board, because the interface is OPTIONAL and reached
// by a type assertion on the live occupant: a rename on either side would
// simply stop matching, with no build error anywhere.
func TestQAAOnlyTheOccupantsOwnGoneAnswerCountsAsADestroyThatHappened(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		// gone is the sentence this occupant reads as "I do not hold that
		// id", or "" for an occupant that cannot read its own refusal.
		gone    string
		fail    string
		cleared bool
	}{
		{name: "a destroy that lands", gone: "not found", cleared: true},
		{name: "the server does not hold that id", gone: "not found", fail: `session target "01a1902c-husk" not found`, cleared: true},
		{name: "any other refusal", gone: "not found", fail: "the daemon is shutting down"},
		{name: "an occupant that cannot read its own refusal", fail: `session target "01a1902c-husk" not found`},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			b, stub, m := relaunchDestroyBoard(t, "01a1902c-husk")
			if c.fail != "" {
				stub.onClose = func(Seat) error { return errors.New(c.fail) }
			}
			if c.gone != "" {
				b.Slot = &relaunchGoneStub{relaunchDestroyStub: stub, gone: c.gone}
			}
			err := b.closeRecorded(m, nil)
			if _, kept := b.readMeta("s1"); kept == c.cleared {
				if c.cleared {
					t.Errorf("the record was KEPT over an answer that is positive evidence the destroy happened — every later relaunch proves the same death, asks for the same destroy, is refused the same way, and the record is immortal: %v", err)
				} else {
					t.Errorf(`the record was UNLINKED over a refusal that is not the server disowning the id — only the occupant's own "I do not hold that" says the seat is gone, and every other refusal is a seat still there with nothing left to name it (MuxCloseGone): %v`, err)
				}
			}
			// The destroy was ASKED in every row, or a row that ends with the
			// record kept is measuring a pass that never reached it.
			if len(stub.closes) != 1 {
				t.Errorf("the destroy was asked %d time(s), want 1", len(stub.closes))
			}
			// The answer the caller gets matches what happened to the record:
			// a kept record is a REFUSED relaunch (the keep IS the refusal,
			// arm 3), and a cleared one is a relaunch that goes on to its
			// recreate.
			if c.cleared && err != nil {
				t.Errorf("the relaunch was refused over a seat that is gone: %v", err)
			}
			if !c.cleared && err == nil {
				t.Error("the relaunch proceeded over a destroy that did not land, and the only thing that named the id is the record it kept — so the next pass has a record it will refuse forever and a recreate that already ran")
			}
		})
	}
}

// ─── arm 5: a record naming no workspace names no seat ───────────────────────

// keepRecipe writes exactly this record — workspace and pane blanked, so the
// recipe outlives a recreate that failed on the far side of the kill — and
// mustNotOrphan lets it through by design (a meta naming no workspace can
// orphan nothing). So it reaches the destroy with no id at all, and reclaim's
// own blank arm is several lines earlier where clearDeadMeta had none.
//
// WHAT BEHAVES DIFFERENTLY WITHOUT THE ARM (ADR 0006 §7): the occupant is
// asked to destroy the empty string. On Rex that is harmless only by accident
// of one server's error text — `session target "" not found` reads as gone
// through rexSessionGone — and on an occupant that spells its refusal
// otherwise the record is KEPT, which makes the one record whose whole
// purpose is to make `posse relaunch <name>` the retry the one record a
// relaunch can never clear. The occupant here is the one that cannot read its
// own refusal, which is that occupant.
func TestQAARelaunchClearsARecipeWithNoWorkspaceAndAsksNoDestroy(t *testing.T) {
	t.Parallel()
	b, stub, m := relaunchDestroyBoard(t, "01a1902c-husk")
	// The recipe as keepRecipe leaves it.
	r := *m
	r.Workspace, r.Pane = "", ""
	if err := b.writeMeta(&r); err != nil {
		t.Fatal(err)
	}
	stub.onClose = func(seat Seat) error {
		return fmt.Errorf("%s refused to destroy seat %q", MuxRex, seat.Session)
	}

	if err := b.closeRecorded(&r, nil); err != nil {
		t.Fatalf("a relaunch could not clear its own kept recipe: %v\nThat record is what makes `posse relaunch <name>` the retry after a failed recreate, so a relaunch that cannot clear it has bricked the session's name for good", err)
	}
	if len(stub.closes) != 0 {
		t.Errorf("a record naming no workspace names no seat, and the occupant was asked to destroy %+v anyway", stub.closes)
	}
	if _, ok := b.readMeta("s1"); ok {
		t.Error("the recipe was kept, so the recreate will meet it at mustNotOrphan — the one record whose purpose is the retry is the one record the retry cannot clear")
	}
}

// ─── arm 6: herdr is untouched ───────────────────────────────────────────────

// A dead herdr workspace is gone — there is no husk — and herdr RECYCLES
// workspace ids across a server restart or handoff (rangerhq-6bg7), so a
// close on a recorded id this pass has just proved absent is the one call
// that could reach a stranger's workspace. The gate is the record's own mux
// name, and this is the arm that keeps it on the relaunch path.
//
// It runs over the real herdr occupant and reads its CALLS, because herdr's
// half of the proof is herdr's own per-id query behind ADR 0076 §4's door
// (idEvidence -> workspaceGet): a stub occupant cannot reach the arm at all,
// and a relaunch that refused for that reason would pass a "no close"
// assertion while measuring nothing.
func TestQAARelaunchNeverDestroysAHerdrWorkspace(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	// A board holding one workspace of somebody else's, so the listing is not
	// empty, and not holding workspace 7, which is what the per-id query
	// answers not_found for.
	saveWSTo(t, fake, []fakeWS{{WorkspaceID: "9", Label: "somebody-else"}})
	m := &HerdrMeta{
		Name: "dead", Workspace: "7", Pane: "%1", Emoji: "🤠", Agent: "scout",
		Socket: SocketID(), Launched: time.Now().Add(-2 * PruneGrace),
	}
	if err := b.writeMeta(m); err != nil {
		t.Fatal(err)
	}
	// The control first: this record really was cleared by this path, so the
	// claim below is about a relaunch that ran and not one that refused for
	// some other reason.
	if err := b.closeRecorded(m, nil); err != nil {
		t.Fatalf("the herdr record was not cleared at all, so this arm measures nothing — it is the wrong board, not herdr being spared: %v", err)
	}
	if _, ok := b.readMeta("dead"); ok {
		t.Fatal("the herdr record was kept, so this arm measures nothing")
	}
	if log := calls(t, fake); strings.Contains(log, "workspace close") {
		t.Errorf("the relaunch closed a workspace on a HERDR record — a dead herdr workspace is already gone, and herdr re-issues workspace ids across a restart or handoff (rangerhq-6bg7), so the id in a proven-dead record is exactly the one a stranger's workspace may be holding now (ADR 0080 D10: \"herdr needs nothing here\"):\n%s", log)
	}
}
