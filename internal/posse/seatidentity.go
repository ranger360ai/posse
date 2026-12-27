package posse

import (
	"regexp"
	"strings"
)

// A SEAT COMMIT CARRIES THE PERSONA'S OWN GIT IDENTITY (ranger-base-n4wt8,
// the operator's 2026-12-16 ruling on option (a) of that bead, from the
// incident on ranger-base-w8f5j).
//
// WHAT WAS UNATTRIBUTED. 869413b5 was authored AND committed as the operator
// — the box's global `user.name`/`user.email` — and the operator did not
// make it: a seat did, working another repo, and it fast-forwarded onto main
// with every landing gate of the day green. Every crew commit on this box
// carried that same identity, so `git log` could not tell an operator commit
// from a seat commit, nor a seat's stray commit from its intended work. The
// only thing that ever told them apart was the bead-id subject convention,
// which nothing enforced until ranger-base-xvwfh enforced it at the LANDING
// — and a landing gate judges a dispatched branch, never the commits the
// operator makes in the shared checkout, so no amount of that gate answers
// "whose commit is this". It also meant a seat's mistake was published under
// the operator's name, which is risk line 2 (writing under the operator's
// name: drafts welcome, publishing never).
//
// FOUR VARIABLES, NOT TWO. The ruling's own words name the committer, and
// option (a)'s text is what was ruled on: "Seats commit with a crew identity
// ... and the operator stays the author only where they really wrote the
// change. Cost: history attribution changes. Any tooling that keys on the
// author must be checked." A committer-only render would not have earned
// that cost line, and would not reach the stated problem either: `git log`'s
// default format prints the AUTHOR and nothing else, so a seat commit whose
// committer alone had moved reads, in the one command every reader types,
// exactly as it did on the day of the incident. So both pairs move, and the
// author-keyed census below is the precondition the ruling asked for.
//
// WHY THE ENVIRONMENT AND NOT A TRAILER. Option (b) was a `Posse-Seat:`
// trailer from a commit-msg hook. The env is deterministic and needs no
// cooperation from the model: a trailer is text in a message the model
// writes, and the one thing this tree has measured about such a convention
// is that 40% of main's commits do not carry the `Co-Authored-By` the
// harness asks for (AGENTS.md, ranger-base-5aks). It is also one render in
// one place rather than a hook to install in every repo the crew works in.
//
// WHAT KEYS ON THE AUTHOR OR THE COMMITTER, CENSUSED BEFORE THIS LANDED
// (2026-12-26, this tree, every `.go`, `.sh`, `.py` and Makefile outside
// `.git`):
//
//   - replayKey/replayIndex (worktree.go) key the unreplayed-landing pairing
//     on `%ae%x1f%aI%x1f%s` — author identity, author date, subject — and
//     say in their own doc that the committer is excluded because a replay
//     rewrites it. Both sides of that comparison are the SAME commit and its
//     replay, and a rebase, cherry-pick or `am` carries the author through
//     unchanged, so a per-persona author email moves both sides together.
//     The measured property it rests on is key UNIQUENESS (1163 commits,
//     1163 distinct keys, ranger-base-emgdb); more distinct author emails
//     can only widen that, never collide it.
//   - `scripts/audit-silent-reverts.sh` prints `%an` and
//     `internal/posse/dispatch.go`'s re-author recipe reads `%an`/`%ae`/`%aI`
//     off the commit it is reproducing: display and preservation, neither a
//     key.
//   - `scripts/queue-cutover.sh` replays commits carrying all six
//     `GIT_AUTHOR_*`/`GIT_COMMITTER_*` fields forward: preservation again,
//     and it is the behaviour this render wants.
//   - worktree.go's `%cI` and credentialland.go's reading of 869413b5 take
//     committer and author TIMES, not identities.
//   - DeriveIdentityLiterals (visibility.go) builds the identity wall from
//     `git config --get-all user.email`, never from the environment, so the
//     wall this render runs behind is spelled from the operator's config
//     exactly as it was before (MEASURED below: the env outranks the config
//     for the commit and is invisible to `git config`).
//   - the two identity-sensitive test fixtures — qcEnv (queuecutover) and
//     hsEnv (hookskip) — already strip `GIT_AUTHOR_*` and `GIT_COMMITTER_*`
//     out of the ambient environment before they run, under
//     ranger-base-rstk, so a seat running `make test` judges its fixtures
//     and not its own seat identity. Nothing else in the tree reads either
//     identity at all.
//
// THE ACCEPTED COST, NAMED. GitHub counts a commit toward an account when
// the AUTHOR or committer email is one of that account's addresses, so seat
// commits stop appearing on the operator's contribution graph. The
// recommendation the ruling answered set that aside explicitly ("GitHub
// contribution graph aside") and the operator ruled (a) over it, which is
// where the acceptance is recorded. It is also the honest reading:
// a seat commit was not written by the operator, and crediting it to them is
// the misattribution this file exists to end.
//
// THE EMAIL IS UNROUTABLE BY CONSTRUCTION. `.invalid` is reserved by RFC
// 2606 for exactly this: it cannot be registered and cannot be delivered to,
// so a public history carrying these addresses leaks nothing and invites
// nothing. The operator's own address is never written into a seat's
// environment as a VALUE — it is already readable inside the seat through
// `git config`, so this is not a disclosure argument, it is that a value
// posse resolves from the operator's config is a value posse must then
// degrade when the config has none (the GIT_CONFIG_GLOBAL row's whole
// unhappy history, gitglobalscope.go).
//
// MEASURED 2026-12-26, git 2.56.0, linux (this box), in a repo whose local
// config carried `user.name`, `user.email` AND `user.useConfigOnly = true`:
// a commit made with the four variables set reads back
// `%an`/`%ae`/`%cn`/`%ce` as the rendered identity, parentheses in the name
// and all. So the env outranks every config scope, the parenthesised name is
// a legal git ident, and `useConfigOnly` — which exists to stop git INVENTING
// an identity — does not stand in the way of one that was supplied. The pin
// re-measures all of it (seatidentity_qa_test.go).
//
// AT THE CONTAINER TIER IT IS THE ONLY IDENTITY THERE IS. A cage HOME is
// seeded with no git config at all (SeedCageHome; gitglobalscope.go's own
// container bullet says the same), and the GIT_CONFIG_GLOBAL row names a
// host path the container does not mount — so before this render a caged
// seat's `git commit` had nothing but git's hostname guess to go on. The
// names cross the boundary in CageEnvNames' fixed list, which is also what
// carries them through a caged RELAUNCH, where `vars` holds the env sets and
// nothing else.
//
// WHAT IT DOES NOT COVER, STATED.
//
//  1. A session with no PID — `posse new` with a bare command, and the
//     operator's own shell — renders nothing here and commits as the
//     operator, which is correct: that IS the operator.
//  2. The variables are the seat's environment, so a seat that exports its
//     own over them commits as whatever it exported. This is the shims
//     tier's standing property and not a hole this render opens; what it
//     ends is the DEFAULT being the operator's name.
//  3. Commits already on main keep the identity they were made with. Nothing
//     here rewrites history, and nothing should.
//  4. It says which PERSONA committed, not which session. A seat and its
//     relaunch are one identity, and two concurrent seats of the same
//     persona are too; the bead id in the subject is what separates those,
//     and that is the half ranger-base-xvwfh enforces.
const (
	// seatIdentitySuffix is the operator's own spelling, from the ruling:
	// "<persona> (posse)". The parentheses are what make it unmistakable in
	// a one-line log beside a human name, and git takes them (MEASURED
	// above). A space and a parenthesis are both legal in the NAME half of a
	// git ident — only `<`, `>` and a newline are not — which is why the
	// guard below is on the persona and not on this constant.
	seatIdentitySuffix = " (posse)"

	// seatIdentityDomain is the RFC 2606 reserved TLD, so every address this
	// renders is undeliverable and unregistrable by construction. Not the
	// operator's domain: see the block above.
	seatIdentityDomain = "@posse.invalid"
)

// seatIdentityPersona is the shape a persona name must have to be rendered
// into an address: an e-mail local part, conservatively. A PID's name is a
// file stem under the agents dir (LoadAgent), and nothing validates it
// beyond that, so a name carrying a space, a quote, a `<` or a `>` is
// reachable — and a `<` or `>` in a git ident is the one thing git refuses
// outright, which would make EVERY commit in that persona's seats fail at
// rc 128 rather than carry a wrong name. The whole crew passes this today
// (seatidentity_qa_test.go pins that over the shipped PIDs).
var seatIdentityPersona = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]*$`)

// SeatIdentityVars is the four variables a crew seat's git commits are made
// under, and the reason there are none when there are none.
//
// why is "" exactly when vars is non-empty, and they are returned together
// rather than asked of two functions on purpose: a predicate and a render
// that can disagree is a seat told it has an identity it was not given.
//
// A persona this cannot name gets NO variables and a reason to print —
// the same decline BEADS_DIR makes for a repo with no `.beads` (planLaunch),
// and for the same reason: a launch that cannot do the right thing here
// should leave the seat exactly as it was before this file existed and say
// so, rather than render a sanitized name nobody chose or an ident git will
// reject on the seat's first commit.
func SeatIdentityVars(persona string) (vars []EnvVar, why string) {
	if persona == "" {
		return nil, ""
	}
	if !seatIdentityPersona.MatchString(persona) {
		return nil, "the persona name is not an e-mail local part, so posse cannot render a git identity for it — this seat's commits carry the operator's own identity, as every seat's did before ranger-base-n4wt8"
	}
	name := persona + seatIdentitySuffix
	email := persona + seatIdentityDomain
	return []EnvVar{
		{"GIT_AUTHOR_NAME", name},
		{"GIT_AUTHOR_EMAIL", email},
		{"GIT_COMMITTER_NAME", name},
		{"GIT_COMMITTER_EMAIL", email},
	}, ""
}

// SeatIdentityVarCount is how many variables a rendered identity is, so a
// reader outside this package can hold the render to its whole shape rather
// than to "non-empty" (internal/treepins' shipped-PID control).
//
// A LITERAL on purpose, and the only one left: it is the tripwire. Every
// other count and list in this file is derived from the render above, so a
// fifth variable added there changes them all silently — this constant is
// what makes such a change red until a human updates it, in the one pin that
// reads every shipped PID. Derive it and the tripwire is gone.
const SeatIdentityVarCount = 4

// SeatIdentityNames is the render's keys with no persona in hand: what
// CageEnvNames must forward by name on a relaunch, where the launch's `vars`
// is the env SETS and carries none of planLaunch's own render.
//
// DERIVED from SeatIdentityVars and not a second literal list
// (ranger-base-4ihqn, from ranger-base-1na7y). globalScopeFixture
// (inletpingitglobal_qa_test.go) sheds exactly these names and says it does
// so "because it is the render's own list, so a fifth variable added there is
// shed here without anyone having to notice it must be" — which was not true
// of a hand-written copy, and nothing compared the two. MEASURED 2026-12-26:
// a fifth variable added to the render, with SeatIdentityVarCount and the
// arm-5 control's own literal both updated as a real change would, left this
// list at four, the fixture shedding four of five, and every filter green.
// Now there is one list and the copy cannot fall behind it.
//
// The persona here is a probe and reaches no seat: every name the pattern
// above accepts renders the same keys, so only the keys are read. That the
// probe renders at all is held by
// TestQASeatIdentityNamesAreTheRendersOwnKeys, because a probe that stopped
// rendering would shed nothing and say nothing.
func SeatIdentityNames() []string {
	vars, _ := SeatIdentityVars(seatIdentityNamesProbe)
	names := make([]string, 0, len(vars))
	for _, v := range vars {
		names = append(names, v.Key)
	}
	return names
}

// seatIdentityNamesProbe is a persona name used only to ask SeatIdentityVars
// for its keys. It is never launched, never written and never compared to a
// real persona; it only has to satisfy seatIdentityPersona.
const seatIdentityNamesProbe = "probe"

// ─── and the LAUNCHER's own (ranger-base-8cye8) ──────────────────────────────
//
// WHAT WAS STILL THE OPERATOR'S after the render above landed. The seat env
// works — MEASURED 2026-12-26, on the first seat commit made after the
// install (posse 4ef08fab): the seat's own commit carried
// `<persona> (posse)` as BOTH author and committer. Then the landing
// REPLAYED that branch onto a base that had moved, 80 seconds later, and the
// replay read back
//
//	author    = <persona> (posse)  15:01:17
//	committer = <the operator>     15:02:37
//
// because a rebase is a git child of the LAUNCHER's process, and the
// launcher's git identity is the operator's global config. ADR 0051 puts the
// rebase share of landings at 36%, so the ruling — whose own subject is the
// committer — was half delivered: a seat commit said the persona wrote it
// and the operator committed it, over a change the operator never saw.
//
// POSSE'S OWN NAME, NOT THE SEAT'S, AND NOT PER COMMIT. The bead offered
// both and asked for the simpler. Carrying each original's committer through
// would need the replay to be per-commit: `git rebase` replays N commits in
// ONE child, which has one environment, so the per-commit form is either an
// `--exec` that amends every commit or a hand-rolled cherry-pick loop —
// a second replay implementation beside the one dispatch.go already
// documents for personas, to assert something that is not even true. The
// launcher really did write these commit objects; it resolved the conflicts
// git resolved and it chose the base. So the committer says so, the author
// stays the persona's (a replay carries it through unchanged — MEASURED
// below), and `git log`'s default one-liner, which prints the author alone,
// still reads as the seat.
//
// THE ENVIRONMENT AND NOT `-c user.email`. git's `-c` is config scope, and
// the environment outranks every config scope (the MEASUREMENT above, and
// TestQASeatIdentityOutranksEveryGitConfigScope re-takes it) — so a `-c`
// render is defeated by any `GIT_COMMITTER_*` the launcher's own process
// happens to carry, which is exactly the case this instance has: a persona
// may run `posse worktrees --land` from its own seat, and that seat's
// environment carries the render above. MEASURED 2026-12-27, git 2.56.0,
// from a seat that had it: a `git rebase` with nothing set wrote that SEAT's
// own `<persona> (posse)` as committer, inherited straight through the child
// — so the unset case is not "the operator" but "whoever the launching
// process happens to be", and only a variable posse sets over it answers for
// all of them.
//
// THE COMMITTER PAIR ALONE. MEASURED 2026-12-27, git 2.56.0: setting all
// four variables on a `git rebase` child and setting the committer pair
// alone produce byte-identical commits (same shas) — rebase re-supplies
// GIT_AUTHOR_* per replayed commit from the original it is replaying, so the
// author half is inert on this path. Rendering it anyway would be two
// variables that look like they are doing something, on the one field the
// landing's own pairing is keyed on (replayKey, worktree.go).
//
// THE ADDRESS IS ONE NO PERSONA CAN EVER RENDER, by construction and not by
// convention: `posse+launcher` carries a `+`, which is legal in an e-mail
// local part and is refused by seatIdentityPersona above, so no PID name —
// including a persona actually called `launcher` or `posse` — renders this
// address. The two identities share seatIdentityDomain because they share
// the reason for it (RFC 2606: unregistrable, undeliverable), and the pin
// holds the disjointness rather than trusting the spelling.
const (
	// launcherIdentityName is the operator's own spelling, from the bead:
	// "posse (launcher)". It is the seat render's shape — a name, then a
	// parenthesised whose-process-was-this — so the two read as one scheme
	// in a `git log` that shows both.
	launcherIdentityName = "posse (launcher)"

	// launcherIdentityLocal is the local part, kept disjoint from every
	// renderable persona name by the `+` (see above).
	launcherIdentityLocal = "posse+launcher"
)

// launcherCommitterVars is the committer identity a commit posse's own
// process writes is made under: the two variables, and only the two.
//
// Unconditional, with no decline arm beside SeatIdentityVars': there is no
// input. The persona render can be handed a name git would refuse; this one
// is a constant that was measured against git once and cannot vary per
// launch, so a function that could return nothing would be a branch nothing
// takes.
func launcherCommitterVars() []EnvVar {
	return []EnvVar{
		{"GIT_COMMITTER_NAME", launcherIdentityName},
		{"GIT_COMMITTER_EMAIL", launcherIdentityLocal + seatIdentityDomain},
	}
}

// ─── and the AUTHOR of a commit posse writes on its own behalf (ranger-base-am87g)
//
// ranger-base-8cye8's residual 2. The replay above is a commit posse writes
// over work SOMEBODY ELSE wrote, so only the committer was ever in question
// there. posse also writes three commits of its own — the landing commit that
// reproduces a generated index (commitGeneratedIndex), a persona's standing
// orders at a kill (LandPersonaMemory), and the queue projection at a close
// (CommitQueueJSONL) — and those carried the operator for BOTH fields, because
// they are children of the launcher's process and the box's global config is
// the operator's. Each already says "Committed by posse …" in its own body, so
// the identity was the one thing about them that contradicted the message.
//
// THE RULE, and it is the one the ruling of 2026-12-16 is written in: the
// AUTHOR is whoever wrote the CONTENT, the committer is whoever wrote the
// commit object. The three sites split on that question, so there are two
// renders and not one:
//
//   - the generated index and the queue projection are posse's own bytes —
//     the notes generator's output, and bd's export, both run by posse at a
//     moment no persona chose. launcherIdentityVars: posse authors and posse
//     commits.
//   - a memory landing's bytes are the PERSONA's prose. ADR 0015 §5 leaves
//     that write to the persona and the commit to the launcher, because a
//     persona in its own worktree cannot make it (ranger-base-qxvh), and
//     posse has the persona's name in hand at that site.
//     personaAuthoredVars: the persona authors, posse commits — which is the
//     same pair a replayed seat commit carries, so `git log`'s default
//     one-liner names the persona for the lines the persona wrote, and
//     `git log --author` over a persona finds its own standing orders.
//
// WHY NOT POSSE FOR ALL THREE, which is the simpler render and was offered:
// it would put posse's name on prose posse did not write — 6,107 lines of
// standing orders across fifteen personas when memoryland.go last counted
// them (2026-09-02) — and make the memory commit's own first sentence
// ("Committed by posse ON THE PERSONA'S BEHALF") the thing its author field
// denies. WHY NOT THE PERSONA FOR ALL THREE: no persona wrote the index or
// the projection — a persona named there is the misattribution n4wt8 ends,
// one name over.
//
// THE DECLINE ARM IS THE LAUNCHER AND NEVER THE LAUNCHING PROCESS. A persona
// name SeatIdentityVars cannot render (seatIdentityPersona) leaves
// personaAuthoredVars with posse as author as well as committer: posse then
// claims only what it knows — that it made this commit — rather than letting
// the field fall through to whoever ran the kill, which on this box is the
// operator and is the whole defect. The crew all render today (the shipped-PID
// pin), so this arm is the unreachable-by-construction one, and it is still
// the arm that must not be the operator's.
//
// DERIVED FROM THE TWO RENDERS ABOVE and not a third literal, the way
// SeatIdentityNames is: the launcher's author pair is its committer pair with
// the keys rewritten, and the persona's author pair is SeatIdentityVars'
// author half. A fifth variable or a respelled address moves all of them
// together.

// The two prefixes git spells its identity variables with. Its author and
// committer names are identical but for these, which is what makes the
// rewrite below a derivation rather than a second list, and what lets an
// author pair be picked out of a four-variable render.
const (
	gitAuthorPrefix    = "GIT_AUTHOR_"
	gitCommitterPrefix = "GIT_COMMITTER_"
)

// launcherAuthorVars is launcherCommitterVars with the keys rewritten: posse
// wrote the content as well as the commit object.
func launcherAuthorVars() []EnvVar {
	vars := launcherCommitterVars()
	out := make([]EnvVar, 0, len(vars))
	for _, v := range vars {
		out = append(out, EnvVar{gitAuthorPrefix + strings.TrimPrefix(v.Key, gitCommitterPrefix), v.Value})
	}
	return out
}

// launcherIdentityVars is the four variables a commit posse wrote ENTIRELY on
// its own behalf is made under: posse authors it and posse commits it.
func launcherIdentityVars() []EnvVar {
	return append(launcherAuthorVars(), launcherCommitterVars()...)
}

// personaAuthoredVars is the four variables a commit posse writes over a
// PERSONA's own writing is made under: the persona authors it, posse commits
// it. The decline arm — a name the seat render refuses — is posse for both,
// never the launching process (the block above).
func personaAuthoredVars(persona string) []EnvVar {
	seat, _ := SeatIdentityVars(persona)
	author := make([]EnvVar, 0, 2)
	for _, v := range seat {
		if strings.HasPrefix(v.Key, gitAuthorPrefix) {
			author = append(author, v)
		}
	}
	if len(author) == 0 {
		return launcherIdentityVars()
	}
	return append(author, launcherCommitterVars()...)
}
