//go:build posse_arm2

package posse

// ADR 0102 D6a (bead ranger-base-1kklf) — posse's own filers carry a repo
// label: the two halves of the predicate (`BeadLabels.Scope` and
// `RepoLabel`), the filing-side composition of them (`labelsWith`), and the
// sites that have a SOURCE BEAD to copy from.
//
// Arm 2 beside freeze_test.go, closeddirty_test.go, settleopen_test.go and
// the two landed filers' tests, which is where everything this file reaches
// already lives. The other two sites are pinned in their own arms, because a
// fake store is declared in the file that uses it: wall-watch in
// wallwatch_test.go (arm 1) and verify-after's chain stop in
// verifyafter_test.go (arm 3).
//
// THE CLAIM, in D6a's own words: a filer with a source bead copies that
// bead's scope labels, a filer with none stamps the repo label of the
// directory it reports on, a label that ROUTES is never copied either way,
// and a source with no scope labels files exactly what it filed before.
//
// WHY A ROUTED LABEL IS THE CASE THAT MATTERS. Copying a label nobody routes
// on is harmless — that is the whole argument for copying by complement
// rather than by an allow-list of repository names (ADR 0103, Alternatives).
// Copying `code` onto a question bead moves it to the developer lane;
// copying a `tier_by_label:` key changes the model the next seat is hired
// at. So every arm below plants one and asserts it did NOT travel.

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ─── RepoLabel: the repo's own name, or the suffixed spelling ────────────────

// rlfWorktree fabricates git's own pointer chain from a linked worktree to
// its main checkout — `.git` as a FILE naming a gitdir, and a `commondir`
// beside it — and returns the two paths. Written rather than produced by
// `git worktree add` because repoRootOfTree reads exactly these two files
// and never shells out (clonescan.go), so a real git here would buy nothing
// and cost a subprocess per row.
func rlfWorktree(t *testing.T, root, repoName, seat string) (repo, tree string) {
	t.Helper()
	repo = filepath.Join(root, "src", repoName)
	gitdir := filepath.Join(repo, ".git", "worktrees", seat)
	tree = filepath.Join(root, "worktrees", seat)
	for _, d := range []string{gitdir, tree} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(gitdir, "commondir"), []byte("../..\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tree, ".git"), []byte("gitdir: "+gitdir+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo, tree
}

// rlfDir is a plain directory with that base name, under a fresh root.
func rlfDir(t *testing.T, base string) string {
	t.Helper()
	d := filepath.Join(t.TempDir(), base)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	return d
}

// D6's spelling rule, run through the predicate that refuses a freeze: the
// directory's own name — folded to a token first when it is not one (D6d) —
// `<name>-repo` when that name routes, and no label at all when neither
// spelling is one this shop could be frozen on.
//
// `code` is the routing case and it is a STATIC route (MergeBlockedLabel,
// landedFileLabel), so it routes on every instance and the row needs no
// config. The both-refused row is built through `tier_by_label:` instead,
// which is read LIVE off this App's config (ADR 0103 D2's config arm): there
// is no compiled-in pair of labels that differ by `-repo`, and planting one
// would mean mutating the static registry from a parallel test.
//
// THE FOLD ROWS ARE D6d (ranger-base-53ics, from ranger-base-17ajg), and they
// are where the two mutants this rule can have are killed. `a..b` wants
// `a-b`, so a fold that emitted one dash per CHARACTER would answer `a--b` —
// still a token, still routed by nobody, so nothing but the wanted string
// catches it. `.dotfiles` wants `dotfiles`, so a fold that skipped the trim
// would answer `-dotfiles`, which ValidName refuses for its leading '-' and
// which therefore comes back as "" rather than as a visibly wrong label. And
// `foo-` wants `foo-`: the token-first branch is what keeps every label that
// is live today spelled the way it is today, and a fold applied to tokens as
// well would tidy it to `foo` and strand a freeze armed on it.
//
// `code.` is the two halves composed — the fold produces a name that ROUTES,
// so D6's suffix rule has to run on the fold and not on the directory name.
func TestRepoLabelIsTheReposOwnNameOrTheSuffixedSpellingOrNothing(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, base, config, want string
	}{
		{"a name nothing routes on", "posse", "", "posse"},
		{"a name that IS a lane", "code", "", "code-repo"},
		{"a name a config arm routes on", "doc", "tier_by_label:\n  doc: strong\n", "doc-repo"},
		{
			"both spellings route, so there is no label to stamp",
			"doc", "tier_by_label:\n  doc: strong\n  doc-repo: strong\n", "",
		},
		{"a name that is no label token at all is folded", "my.repo", "", "my-repo"},
		{"a name that reads as a flag everywhere it is typed back", "-dashed", "", "dashed"},
		{"a leading dot is trimmed and not turned into a dash", ".dotfiles", "", "dotfiles"},
		{"one dash per run of refused characters, not per character", "a..b", "", "a-b"},
		{"a token is never folded, trailing dash and all", "foo-", "", "foo-"},
		{"a fold that lands on a lane takes the suffix", "code.", "", "code-repo"},
		{"a name with no token character in it at all", "...", "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			a := NewAppAt(t.TempDir())
			if tc.config != "" {
				if err := os.WriteFile(a.ConfigPath, []byte(tc.config), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			if got := RepoLabel(a, rlfDir(t, tc.base)); got != tc.want {
				t.Errorf("RepoLabel over a directory named %q = %q, want %q", tc.base, got, tc.want)
			}
		})
	}
}

// The fold's two structural claims, which the table above can only sample
// (ADR 0102 D6d, ranger-base-53ics).
//
// THE PATTERN IS validNameRe's COMPLEMENT, and this is the arm that makes it
// one derivation rather than two character classes to keep in step by hand:
// for every ASCII character, `repoLabelFoldRe` matches it exactly when
// validNameRe would refuse it in a name's tail. Widening or narrowing either
// class alone reds this — which is the mutant, because a fold that emitted a
// character ValidName refuses produces a label no freeze can be armed on,
// and a fold that refused one ValidName allows mangles a name that was fine.
//
// ITS OUTPUT IS "" OR A TOKEN, asserted over every single-character name and
// every row the table uses, because that is what lets RepoLabel ask
// freezeAccepts of the fold rather than re-checking its shape: a fold that
// could answer a non-token would make RepoLabel's answer depend on a check
// that is no longer there.
func TestRepoLabelFoldEmitsOnlyValidNameChars(t *testing.T) {
	t.Parallel()
	var names []string
	for c := 0; c < 128; c++ {
		r := rune(c)
		// validNameRe's tail class, asked of the regexp itself: "a"+c is a
		// name iff c is a character the shape allows after the first.
		allowed := validNameRe.MatchString("a" + string(r))
		if folded := repoLabelFoldRe.MatchString(string(r)); folded == allowed {
			t.Errorf("repoLabelFoldRe matches %q = %v, want %v — the fold's class is validNameRe's complement, so one of the two has moved",
				string(r), folded, !allowed)
		}
		names = append(names, string(r), "a"+string(r), string(r)+"a")
	}
	names = append(names, "", "my.repo", ".dotfiles", "a..b", "foo-", "code.", "...", "..", ".", "/", "a/b", "café")
	for _, n := range names {
		if got := foldRepoLabel(n); got != "" && !ValidFreezeLabel(got) {
			t.Errorf("foldRepoLabel(%q) = %q, which is no label token — the fold answers \"\" or a token and RepoLabel checks no shape of its own", n, got)
		}
	}
}

// A SEAT'S CWD IS NOT A REPOSITORY, and this is the row D6a's shorthand of
// "the directory's base name" does not cover. wall-watch reports on a
// dispatched seat's worktree, whose base name is the SEAT
// (`<persona>-<repo>-<bead>`); a label spelled per seat is one no freeze can
// be armed on and no two beads share, which is the opposite of what a repo
// label is for.
func TestRepoLabelResolvesASessionWorktreeToTheRepositoryItIsCutFrom(t *testing.T) {
	t.Parallel()
	a := NewAppAt(t.TempDir())
	repo, tree := rlfWorktree(t, t.TempDir(), "posse", "developer-posse-ranger-base-1kklf")
	if got := RepoLabel(a, tree); got != "posse" {
		t.Errorf("RepoLabel over the session worktree %s = %q, want %q — a label spelled per seat scopes nothing",
			AbbrevHome(tree), got, "posse")
	}
	// And the main checkout answers the same thing, which is what makes the
	// two filings comparable: every filer about this repository stamps one
	// label whichever directory it was handed.
	if got := RepoLabel(a, repo); got != "posse" {
		t.Errorf("RepoLabel over the main checkout = %q, want %q", got, "posse")
	}
}

// ─── Scope: the copy set is the complement of the refusal ────────────────────

// Scope is D2's refusal run the other way round, so the labels it keeps are
// exactly the ones `posse freeze` would accept — and a routed label is never
// among them, whichever arm routes it.
func TestScopeKeepsEveryLabelNoRegisteredArmNames(t *testing.T) {
	t.Parallel()
	a := NewAppAt(t.TempDir())
	if err := os.WriteFile(a.ConfigPath, []byte("tier_by_label:\n  doc: strong\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writePersona(t, a, "ranger", "[orchestration]")

	labels := BeadLabels{
		MergeBlockedLabel.String(), // static: a lane
		"doc",                      // config: this instance's tier_by_label key
		"orchestration",            // roster: the fixture PID's own lane
		"  posse  ",                // a repo label, as bd might spell it
		"",                         // and nothing at all
		// A SECOND scope label, because Scope's answer is a SET and one
		// member cannot show that it keeps the bead's order. A made-up name
		// and not a sibling repository's: this tree is public and those
		// names are not (AGENTS.md, "a finding in ANOTHER repository").
		"some-other-repo",
	}
	got := labels.Scope(a)
	want := []string{"posse", "some-other-repo"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("Scope = %q, want %q — every routed label is refused by D2 and so copied by nobody, and the two that survive are trimmed and in bead order", got, want)
	}
	// A bead with nothing but routed labels has no scope at all, which is
	// what "files exactly what it files today" rests on.
	if got := (BeadLabels{MergeBlockedLabel.String(), "doc"}).Scope(a); len(got) != 0 {
		t.Errorf("Scope over routed labels alone = %q, want nothing", got)
	}
}

// ScopeSet is the same answer as a SET — sorted and deduped — which is what
// D6b's partition key needs and what Scope deliberately is not (ADR 0102 D6b,
// bead ranger-base-ela93; verifyRoundGroups is the caller).
//
// THE SORT is the group's own claim: two closes carrying one set in opposite
// orders are one group, or they are two verify beads decided by whichever
// order bd happened to list. verifyafterscope_test.go reads that end to end;
// here it is the identity.
//
// THE DEDUPE is the key's half of labelsWith's promise. A bead carrying one
// label twice is not a bead posse has ever filed — labelsWith is why — but bd
// is not the only writer of a label list, and a close that carried one would
// otherwise key a group of its own and batch with nothing, so the duplicate
// would cost a verify bead rather than a wrong label. It is the one claim here
// that no end-to-end arm can red, because no fixture can get a duplicate past
// the filer that made it.
func TestScopeSetIsTheSortedDedupedSet(t *testing.T) {
	t.Parallel()
	a := NewAppAt(t.TempDir())
	if err := os.WriteFile(a.ConfigPath, []byte("tier_by_label:\n  doc: strong\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	writePersona(t, a, "ranger", "[orchestration]")

	for _, tc := range []struct {
		name   string
		labels BeadLabels
		want   string
	}{
		{"nothing at all", nil, ""},
		{"routed labels alone have no scope", BeadLabels{MergeBlockedLabel.String(), "doc", "orchestration"}, ""},
		{"one label is itself", BeadLabels{"code", "posse"}, "posse"},
		{
			"a set the bead listed one way",
			BeadLabels{"code", "posse", "some-other-repo"},
			"posse,some-other-repo",
		},
		{
			"and the same set it listed the other way",
			BeadLabels{"some-other-repo", "code", "posse"},
			"posse,some-other-repo",
		},
		{
			"a label carried twice is carried once",
			BeadLabels{"posse", "code", "  posse  ", "posse"},
			"posse",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := strings.Join(tc.labels.ScopeSet(a), ","); got != tc.want {
				t.Errorf("ScopeSet(%q) = %q, want %q", tc.labels, got, tc.want)
			}
		})
	}
	// Scope itself is UNCHANGED and keeps the bead's order, which is what its
	// four D6a callers copy: a second method is the whole point, so a sort
	// that leaked into Scope would be this bead breaking that one.
	if got := (BeadLabels{"some-other-repo", "code", "posse"}).Scope(a); strings.Join(got, ",") != "some-other-repo,posse" {
		t.Errorf("Scope = %q, want the bead's own order — ScopeSet is where the set lives", got)
	}
}

// And the same claim for the label the registry could not hold until ADR
// 0103 D2 grew a fifth arm (ranger-base-as7x8): `tier:<x>` is read back by a
// PREFIX, and freezeRoutes compares a label whole, so every `tier:` label
// passed as a scope label and was copied onto every bead D6a's filers file —
// where BeadTier then read it and hired that bead's seat at that tier.
// MEASURED 2026-12-28 over this box's store: 1 bead of 4,808 carried one.
//
// THE ARM IS NO LONGER WHAT THIS KILLS, and that sentence is a correction
// (ranger-base-wfd25). It used to read "the mutant that matters here is the
// ARM: deleting the prefix arm from freezeRoutes leaves every arm above green
// and reds this by name", and that stopped being true the day `Scope` began
// running `posse freeze`'s token check as well: ':' is no ValidName
// character, so every `tier:` row below is now dropped before freezeRoutes is
// asked at all, and deleting the arm leaves this green too. The rows still
// pin the OUTCOME — which is the thing D6a's filers depend on and the reason
// the test was written — and the arm's own mutant moved one level down to
// TestFreezeRoutesStillConsultsEveryPrefixArm, which calls freezeRoutes
// directly and so is not behind the token check.
//
// THE `tier` ROW IS THE POINT AS MUCH AS THE `tier:fast` ONE. A rule that
// dropped every label merely MENTIONING a tier would pass the positive rows
// and quietly stop copying a repository called `tier`; what is registered is
// a prefix, and the complement has to keep everything outside it.
func TestScopeNeverCopiesALabelReadBackByAPrefix(t *testing.T) {
	t.Parallel()
	a := NewAppAt(t.TempDir())
	labels := BeadLabels{
		"tier:fast",     // the live one: a valid tier, which BeadTier hires at
		"tier:max",      // a typo'd tier — no override today, copied by nobody
		"  tier:  ",     // the bare prefix, trimmed on the bead's side as every read is
		"tier",          // …and a label that is not in the family at all
		"posse",         // the repo label, which is what a scope label is for
		"tiers-and-why", // a longer word that merely starts the same way
	}
	got, want := labels.Scope(a), []string{"tier", "posse", "tiers-and-why"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("Scope = %q, want %q — a label posse reads back by a prefix routes, so it is copied by nobody, and everything outside the family still is", got, want)
	}
	// And through ScopeSet, which is D6b's partition key (ranger-base-ela93,
	// landed while this bead was in flight). Both methods are the complement
	// of one refusal, so the arm answers for both — but the key decides which
	// closes BATCH TOGETHER, so a `tier:` label leaking in there would split a
	// repo's verify beads by the tier somebody once pinned a close at.
	if got := labels.ScopeSet(a); strings.Join(got, ",") != "posse,tier,tiers-and-why" {
		t.Errorf("ScopeSet = %q, want the same complement sorted — the prefix arm answers for the partition key too", got)
	}
}

// ─── Scope is the complement of the WHOLE refusal (ranger-base-wfd25) ────────

// A label `posse freeze` could not be armed on is dropped, not quoted —
// ADR 0102 D6a's "a scope label is a label `posse freeze` would accept",
// which the copy set took to mean the ROUTING half of that verb's refusal and
// not the TOKEN half.
//
// THE LIVE SPELLING HOLDS A SPACE. bd accepts one: MEASURED 2026-12-28 over
// this box's store, 4,816 beads and 59 distinct labels, six of which fail the
// token check. `bd create -l "code debt"` is where they come from, and the
// harm is D6c's: `scopeFlags` renders a scope label as a literal ` -l ` plus
// the label into the `bd create` the SPIKE, ASK and HANDOFF rungs teach, so a
// seat typing `-l code debt` as shown files a bead labelled `code` — the
// developer lane — with a stray positional `debt` and no repo label at all.
// That is the misroute D6 exists to close, arriving through the text that
// teaches the rule.
//
// THE SHELL-METACHARACTER ROWS ARE THE SAME CLAIM AND NOT A SECOND ONE. They
// are here because the ladder is posse's own trusted framing and the label
// comes from a store any seat can write, so a reader asking "could that text
// be worse than a mis-filing" should find the answer in the table. They are
// ASSUMED and not MEASURED: no scratch bd store can be made from a seat
// (`bd init` is denied by every crew PID), so what bd does with a backtick in
// a `-l` value is untested here — the point of dropping rather than quoting
// is that the question stops mattering.
//
// THE NEWLINE ROW IS THE WORST SHAPE OF THAT CLASS AND ITS KILL WAS ONLY
// INCIDENTAL (ranger-base-vdy54, the verify of ranger-base-wfd25). A space in
// a label mis-files one bead; a NEWLINE in one renders a whole second command
// LINE into the rung a persona is told to type, which is the same text
// teaching the rule. What refuses it is `validNameRe` having no `(?m)`, so Go
// anchors `$` at end of TEXT and not of line — a one-token property of a
// regexp in another file. MEASURED 2026-12-28: `(?m)` added to `validNameRe`
// puts `posse\n-l evil` back into `EscalationLadder`'s output, and before this
// row the only test in the tree that reddened for it was
// `TestRepoLabelFoldEmitsOnlyValidNameChars`, whose subject is the FOLD's
// character class and which kills this mutant as a side effect of comparing
// two regexps. That pin is ranger-base-53ics's and lives on its own; this row
// puts the kill where the claim is.
//
// THE `posse` ROW IS WHAT MAKES THE TEST A FILTER rather than a refusal: a
// predicate that dropped everything would pass every row above it.
func TestScopeDropsALabelPosseFreezeCouldNotBeArmedOn(t *testing.T) {
	t.Parallel()
	a := NewAppAt(t.TempDir())
	labels := BeadLabels{
		"code debt",           // live, and the one that mis-files: `-l code debt`
		"architecture design", // live
		"a`b",                 // ASSUMED: command substitution, had bd kept it
		"a;b",                 // ASSUMED: a second command
		"a$(id)b",             // ASSUMED: the gate refuses this in a bd line; the label should never reach it
		"my.repo",             // a path-shaped name — RepoLabel answers "" for the same spelling
		"-frozen",             // reads as a flag wherever it is typed back (rangerhq-qv5)
		"posse\n-l evil",      // ASSUMED: a whole injected command LINE — see the newline paragraph above
		"posse",               // …and the repo label, which is what scope is for
		"some-other-repo",     // a second survivor, so the order is visible
		"frozen_upstream",     // '_' is a token character and must survive
	}
	got, want := labels.Scope(a), []string{"posse", "some-other-repo", "frozen_upstream"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("Scope = %q, want %q — a label that is not a name token is no scope at all, because a freeze cannot be armed on it", got, want)
	}
	// Through ScopeSet too, which is D6b's partition key: an unspellable
	// label left in the key would split a repository's verify beads on a
	// label no freeze could ever hold.
	if got := labels.ScopeSet(a); strings.Join(got, ",") != "frozen_upstream,posse,some-other-repo" {
		t.Errorf("ScopeSet = %q, want the same complement sorted", got)
	}
	// And the end of the chain a persona reads: no rung teaches a flag for
	// any of them. Asserted on the LADDER rather than only on Scope because
	// that is the surface the bead was filed about, and `-l code` would be a
	// green assertion for the wrong reason (it is a real lane flag the rungs
	// never spell) — so the string looked for is the whole mis-filing.
	l := EscalationLadder("b-1", "", ClassBug, labels.Scope(a))
	for _, bad := range []string{"-l code debt", "-l architecture design", "a`b", "a;b", "a$(id)b", "-l my.repo", "-l -frozen", "evil"} {
		if strings.Contains(l, bad) {
			t.Errorf("the ladder must teach no flag for %q:\n%s", bad, l)
		}
	}
	if !strings.Contains(l, "-l <their label> -l posse -l some-other-repo -l frozen_upstream --deps") {
		t.Errorf("…and still teaches the labels a freeze CAN be armed on:\n%s", l)
	}
}

// freezeAccepts is "a label `posse freeze` would accept", and this is the one
// agreement that composition leaves to be kept by hand: the verb spells its
// two refusals itself, because each prints a different reason, so a THIRD
// check added there would not reach the predicate.
//
// The table is both refusal classes plus the acceptances, and the assertion
// is agreement rather than a hard-coded verdict per row — a row is wrong
// about posse only if the two disagree, which is exactly the drift this
// guards. `architecture` is in it because it routes and is a perfectly good
// token: without a row of that class the test would pass on a predicate that
// had dropped the routing half.
//
// THE DOMAIN IS A TRIMMED LABEL, which is the one divergence between the two
// and is asserted below rather than left to the table's silence. `WriteFreeze`
// trims its argument because it takes one off a command line; `freezeAccepts`
// does not, because every caller has trimmed already (`Scope` trims each
// label, `RepoLabel`'s input is a path base) and a predicate that trimmed
// would answer yes for `"  posse  "` — a string the caller would then copy
// onto a bead verbatim, where it is a different label from `posse`.
func TestFreezeAcceptsAgreesWithTheVerbItNames(t *testing.T) {
	t.Parallel()
	for _, label := range []string{
		"code debt", "a`b", "my.repo", "-frozen", "", "..", "a/b", "tier:fast", // token refusals
		"architecture", "code", "question", "orchestration", // routing refusals
		"posse", "some-other-repo", "frozen_upstream", "fz", // accepted
	} {
		t.Run(fmt.Sprintf("label=%q", label), func(t *testing.T) {
			t.Parallel()
			a := NewAppAt(t.TempDir())
			writePersona(t, a, "ranger", "[orchestration]")
			_, err := WriteFreeze(a, PauseOperator, label, "a real reason", freezeAt, io.Discard)
			if got, want := freezeAccepts(a, label), err == nil; got != want {
				t.Errorf("freezeAccepts(%q) = %v, but `posse freeze` %s — the copy set and the refusal are one derivation (ADR 0102 D6a), and the verb is the one that decides: %v",
					label, got, map[bool]string{true: "accepts it", false: "refuses it"}[want], err)
			}
		})
	}

	// The divergence, pinned: untrimmed input is the verb's job and not this
	// predicate's. A mutant that trims here passes every row above.
	a := NewAppAt(t.TempDir())
	if freezeAccepts(a, "  posse  ") {
		t.Errorf("freezeAccepts does not trim — its callers have, and `\"  posse  \"` is not the string a filer would copy")
	}
	if _, err := WriteFreeze(a, PauseOperator, "  posse  ", "a real reason", freezeAt, io.Discard); err != nil {
		t.Errorf("…and the verb does trim, which is why the domain is stated rather than assumed: %v", err)
	}
}

// The prefix arm's own mutant, moved here from
// TestScopeNeverCopiesALabelReadBackByAPrefix (ranger-base-as7x8, relocated
// by ranger-base-wfd25). `Scope` used to be the arm's only live reader, and
// the token check means it no longer reaches it for `tier:`, whose ':' is no
// ValidName character. freezeRoutes takes the label raw and runs no token
// check of its own, so asking it directly is what still reds when the arm is
// deleted.
//
// The expectation is built FROM prefixArms, so an arm declared tomorrow is
// covered with nothing to register — and `covers` is asked about the prefix
// with one character appended, which is the family and not the bare prefix,
// because a bare prefix is a filing typo and the arm covers it for a separate
// reason written at `covers`.
func TestFreezeRoutesStillConsultsEveryPrefixArm(t *testing.T) {
	t.Parallel()
	a := NewAppAt(t.TempDir())
	if len(prefixArms) == 0 {
		t.Fatal("prefixArms is empty — ADR 0103 D2's fifth arm has no members, so this pin asserts nothing")
	}
	for _, p := range prefixArms {
		label := p.prefix + "x"
		if why := freezeRoutes(a, label); why == "" {
			t.Errorf("freezeRoutes(%q) says nothing routes it — the prefix arm %q is not consulted", label, p.prefix)
		}
		// And the complement still refuses it, which is the property D6a's
		// filers rest on however the label is spelled out.
		if got := (BeadLabels{label}).Scope(a); len(got) != 0 {
			t.Errorf("Scope copied %q: %q", label, got)
		}
	}
}

// ─── labelsWith: the filing-side composition ─────────────────────────────────

// The class labels keep the front of the list byte for byte, the scope
// follows, an empty answer adds nothing, and a label already there is not
// repeated.
func TestLabelsWithPutsScopeAfterTheClassLabelsAndDedupes(t *testing.T) {
	t.Parallel()
	class := labelsOf(CIRedLabel, CIRedLane)
	for _, tc := range []struct {
		name  string
		scope []string
		want  string
	}{
		{"no scope at all is the filing as it was", nil, CIRedLabel.String() + "," + CIRedLane.String()},
		{"an abstention adds nothing", []string{""}, CIRedLabel.String() + "," + CIRedLane.String()},
		{"scope follows the class", []string{"posse"}, CIRedLabel.String() + "," + CIRedLane.String() + ",posse"},
		{
			"a repository called after the lane is not stamped twice",
			[]string{CIRedLane.String(), "posse"},
			CIRedLabel.String() + "," + CIRedLane.String() + ",posse",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			if got := strings.Join(labelsWith(class, tc.scope...), ","); got != tc.want {
				t.Errorf("labelsWith(%q, %q) = %q, want %q", class, tc.scope, got, tc.want)
			}
		})
	}
	// The caller's own slice is not written through: labelsWith copies, and
	// a class list a caller kept must read the same after a filing.
	//
	// READ THROUGH cap(), which is the only place the damage can land, and
	// the reason this reading is spelled the way it is (bead
	// ranger-base-g4l0h). A slice header is passed by VALUE, so no callee
	// can change the caller's `len`; and an append-through writes the new
	// element at index 1, outside `kept[0:1]`, so `kept[0]` is never the
	// element overwritten. `kept[:cap(kept)]` is the whole backing array,
	// and under `out := base` it goes `"ci-red|||"` -> `"ci-red|posse||"`.
	// MEASURED 2026-12-28: the len/element-0 pair alone passed over that
	// mutant, which is why the cap() reading is here and why the fixture
	// keeps its spare capacity — without it `append` reallocates and there
	// is nothing to observe.
	//
	// The len/element-0 pair is KEPT beside it: it cannot red, but it is
	// what a caller actually reads back, so it says what the promise is.
	kept := make([]string, 1, 4)
	kept[0] = CIRedLabel.String()
	before := strings.Join(kept[:cap(kept)], "|")
	labelsWith(kept, "posse")
	if after := strings.Join(kept[:cap(kept)], "|"); after != before {
		t.Errorf("labelsWith wrote through its caller's backing array: %q -> %q", before, after)
	}
	if len(kept) != 1 || kept[0] != CIRedLabel.String() {
		t.Errorf("labelsWith changed its caller's slice header or first element: %q", kept)
	}
}

// ─── the two merge-blocked filers, end to end ────────────────────────────────

// Both handoffs a blocked, dirty close produces — ADR 0041 §2's closed-dirty
// bead and the merge-back bead — carry the closed bead's scope labels beside
// `code`, and neither carries the lane the close itself was in.
//
// Through a real pass rather than through the two functions: what this pins
// is that the CALL SITES ask for the scope, and a unit call that handed one
// in would pin the filer and nothing else. The fixture's bead carries
// `[go, posse]` — `go` is the PID's own lane, so §4 still dispatches it, and
// `posse` is the repo label a seat would have filed it with (AGENTS.md).
func TestTheMergeBlockedHandoffsCarryTheClosedBeadsScopeLabels(t *testing.T) {
	t.Parallel()
	wtqaPassWithLabeledWork(t, []string{"go", "posse"}, func(repo, tree string) {
		commitIn(t, repo, "fix.txt", "the operator's line\n", "main: conflicting")
		write(t, filepath.Join(tree, "forgotten.txt"), "never committed\n")
	})

	log := bdCalls(t, fakeDirOf(t))
	for _, create := range []string{"create " + closedDirtyTitlePrefix + "a-1 ", "create merge-back blocked: "} {
		if !strings.Contains(log, create) {
			t.Fatalf("no %q in the bd log, so this test pins nothing:\n%s", create, log)
		}
	}
	// `-l code,posse`: the class label first and the scope after it
	// (labelsWith), so the ordinary filing's own prefix is unchanged.
	want := "-l " + MergeBlockedLabel.String() + ",posse"
	if n := strings.Count(log, want); n != 2 {
		t.Errorf("%d of the two merge-blocked handoffs carried %q, want both (ADR 0102 D6a):\n%s", n, want, log)
	}
	// …and NOT the lane the close was dispatched on. `go` is this fixture's
	// PID label, so copying it would hand a P1 to whatever lane carries it.
	if strings.Contains(log, "-l "+MergeBlockedLabel.String()+",go") || strings.Contains(log, ",go,") {
		t.Errorf("a routed label travelled onto a filed bead — that is the misroute D6a's complement predicate exists to prevent:\n%s", log)
	}
}

// And the other side of the same claim: a close carrying nothing but its
// lane files exactly the label list it filed before D6a.
func TestAClosedBeadWithNoScopeLabelsFilesTheLabelItAlwaysDid(t *testing.T) {
	t.Parallel()
	_, _, _ = wtqaPassWithLabeledWork(t, []string{"go"}, func(repo, tree string) {
		commitIn(t, repo, "fix.txt", "the operator's line\n", "main: conflicting")
		write(t, filepath.Join(tree, "forgotten.txt"), "never committed\n")
	})
	log := bdCalls(t, fakeDirOf(t))
	if !strings.Contains(log, "create "+closedDirtyTitlePrefix+"a-1 ") {
		t.Fatalf("no closed-dirty create in the bd log:\n%s", log)
	}
	if !strings.Contains(log, "-l "+MergeBlockedLabel.String()+" ") {
		t.Errorf("the handoff's labels are no longer the bare class label:\n%s", log)
	}
}

// A CLOSE CARRYING `tier:<x>` FILES A BEAD THAT DOES NOT CARRY IT
// (ranger-base-as7x8) — the end to end of the two tests above, through the
// same pass as the merge-blocked claim and for the same reason: what this
// pins is that the call site asks for the scope, so a unit call handing one
// in would pin the filer and nothing else.
//
// This is the defect in the shape it actually had. Before ADR 0103 D2's
// fifth arm the two handoffs went out `-l code,posse,tier:fast`, and the
// next pass to read either of them hired its seat at `fast` — a tier
// decision taken by a label nobody put there, on a bead about somebody
// else's blocked merge.
//
// BOTH SPELLINGS ARE ON THE FIXTURE'S BEAD. `tier:fast` is the live one, and
// `tier:max` names no tier this box hires at, so it overrides nothing and is
// refused all the same (D4 counts every label posse reads at all) — which is
// the half a reader would otherwise assume rests on ValidTier.
func TestACloseCarryingATierLabelFilesHandoffsThatDoNot(t *testing.T) {
	t.Parallel()
	wtqaPassWithLabeledWork(t, []string{"go", "posse", "tier:fast", "tier:max"}, func(repo, tree string) {
		commitIn(t, repo, "fix.txt", "the operator's line\n", "main: conflicting")
		write(t, filepath.Join(tree, "forgotten.txt"), "never committed\n")
	})

	log := bdCalls(t, fakeDirOf(t))
	for _, create := range []string{"create " + closedDirtyTitlePrefix + "a-1 ", "create merge-back blocked: "} {
		if !strings.Contains(log, create) {
			t.Fatalf("no %q in the bd log, so this test pins nothing:\n%s", create, log)
		}
	}
	// The class label, then the repo label, and nothing else: the two
	// `tier:` labels stayed on the bead they were filed on.
	want := "-l " + MergeBlockedLabel.String() + ",posse"
	if n := strings.Count(log, want); n != 2 {
		t.Errorf("%d of the two merge-blocked handoffs carried %q, want both:\n%s", n, want, log)
	}
	if strings.Contains(log, tierLabelArm.prefix) {
		t.Errorf("a `%s` label travelled onto a filed bead — the next pass to read that bead hires its seat at a tier nobody chose (ADR 0102 D6a, ADR 0103 D2's prefix arm):\n%s",
			tierLabelArm.prefix, log)
	}
}

// ─── the settle escalation ───────────────────────────────────────────────────

// The settle-open escalation carries the stuck bead's scope labels, and for
// this one filer that label is the ONLY way a freeze ever sees the bead: the
// create deliberately carries no `discovered-from` edge (ranger-base-23oo),
// so D3's one-hop predicate has no parent to inherit from.
func TestTheSettleEscalationCarriesTheStuckBeadsScopeLabels(t *testing.T) {
	t.Parallel()
	b, fake := newTestBackend(t)
	d := newTestDispatcher(t, b)
	dispatcherErr(t, d)
	repo := wtqaRepo(t, b.App, "[]", "")
	writePersona(t, b.App, "ranger", "[go]")

	p := &pendingBead{
		is: RepoIssue{
			BdIssue: BdIssue{ID: "a-1", Title: "the thing", Labels: BeadLabels{"go", "posse"}},
			Dir:     repo,
		},
		persona: "ranger",
		session: "ranger-posse-a-1",
	}
	d.escalateSettleOpen(p, "idle", "in_progress")

	log := bdCalls(t, fake)
	if !strings.Contains(log, "create "+settleStuckTitle("a-1", "ranger", "in_progress")) {
		t.Fatalf("no settle escalation was filed, so this test pins nothing:\n%s", log)
	}
	if want := "-l " + SettleQuestionLabel.String() + ",posse"; !strings.Contains(log, want) {
		t.Errorf("the escalation was filed without %q — with no `discovered-from` edge to inherit through, this label is the whole of its scope (ADR 0102 D3/D6a):\n%s", want, log)
	}
	if strings.Contains(log, "-l "+SettleQuestionLabel.String()+",go") {
		t.Errorf("the stuck bead's LANE travelled onto the operator's question:\n%s", log)
	}
}
