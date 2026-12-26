package treepins

// QA pin for ranger-base-i4c9y — the membership half of the PUSH-TIME GATE
// reading, derived the way its commit-time sibling is
// (commitgatesources_qa_test.go, whose helpers this file reuses).
//
// THE CATEGORY. PrePushHook is a render (gates.go, a wall source), but the
// judge it pipes git's ref list to is a SUBPROCESS of whatever `posse` is on
// PATH, resolved fresh at every push. A current hook body can therefore carry
// a verdict from a binary behind, or none at all when that binary predates
// the verb. The commit-gate pin's boundary 1 asked for this row the day a
// push-time judge appeared, and this is it.
//
// THE DERIVATION. A verb the rendered PrePushHook names as `posse gates
// <verb>`, which cmd/posse/main.go dispatches to a RunGates* entry point; the
// internal/posse file declaring that entry point is a member. The readers it
// calls on its way to a verdict are held by hand, and each one is checked to
// still declare the function that puts it on the path: a file that stopped
// declaring it is a stale entry, which prints reassurance about a file that no
// longer judges anything.

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"testing"

	"github.com/ranger360ai/posse/internal/posse"
)

// pgsReaders is the hand-held half: file → the function in it the judge
// reaches (RunGatesPushScan → credentialInCommits → firstCredShapeInDiff,
// which reads memoryCredShapes).
var pgsReaders = map[string]string{
	"internal/posse/credentialland.go": "credentialInCommits",
	"internal/posse/memoryland.go":     "firstCredShapeInDiff",
}

func pgsSources(t *testing.T, root string) map[string]string {
	t.Helper()
	named := cgsVerbsNamed(posse.PrePushHook)
	judges, declarers := cgsJudges(t, root), cgsDeclarers(t, root)
	out := map[string]string{}
	for verb := range named {
		fn, ok := judges[verb]
		if !ok {
			continue
		}
		path, ok := declarers[fn]
		if !ok {
			t.Errorf("%s dispatches `posse gates %s` to %s and no non-test file under internal/posse declares it", cgsDispatch, verb, fn)
			continue
		}
		out[path] = verb
	}
	return out
}

// Every derived push-time judge is listed, the witness is push-scan, and
// every listed path is either derived or a hand-held reader that still
// declares its function.
func TestPushGateSourcesNameEveryJudgeThePrePushHookInvokes(t *testing.T) {
	t.Parallel()
	root, err := repoRoot()
	if err != nil {
		t.Fatal(err)
	}
	listed := map[string]bool{}
	for _, p := range posse.PushGateSources {
		listed[p] = true
	}
	derived := pgsSources(t, root)
	const judge, verb = "internal/posse/pushcredential.go", "push-scan"
	if derived[judge] != verb {
		t.Errorf("the derivation does not reach %s through `posse gates %s` (it derived %v) — the pre-push hook's credential judge is the one file this class exists for", judge, verb, derived)
	}
	for rel, v := range derived {
		if !listed[rel] {
			t.Errorf("PrePushHook pipes to `posse gates %s`, judged in %s, and posse.PushGateSources does not name it — the push-time lag count cannot see a commit that changes it", v, rel)
		}
	}
	for _, p := range posse.PushGateSources {
		if _, ok := derived[p]; ok {
			continue
		}
		fn, ok := pgsReaders[p]
		if !ok {
			t.Errorf("posse.PushGateSources names %s, which is neither derived from the pre-push hook nor a hand-held reader this pin knows", p)
			continue
		}
		if !pgsDeclares(t, filepath.Join(root, filepath.FromSlash(p)), fn) {
			t.Errorf("posse.PushGateSources holds %s for %s, which that file no longer declares — a stale entry counts commits to a file the judge no longer reads", p, fn)
		}
	}
}

// pgsDeclares reports whether the Go file at path declares a func named fn.
func pgsDeclares(t *testing.T, path, fn string) bool {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
	if err != nil {
		t.Fatalf("cannot parse %s: %v", path, err)
	}
	for _, d := range f.Decls {
		if fd, ok := d.(*ast.FuncDecl); ok && fd.Recv == nil && fd.Name.Name == fn {
			return true
		}
	}
	return false
}
