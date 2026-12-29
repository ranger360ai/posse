//go:build !posse_arm2 && !posse_arm3

package posse

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// ranger-base-olxbv: a launcher stamps its own image at start and refuses a
// launch once the path it came from names something else. The rename is the
// install's own shape (ADR 0092 D3.5): a new file renamed over the old path.
func TestQASelfImageStampRefusesOnceTheInstallRenamesOverItsPath(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	bin := filepath.Join(dir, "posse")
	if err := os.WriteFile(bin, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	s := ImageStamp{ID: fileIdentity(bin), Path: bin}
	if s.ID == "" {
		t.Skip("no inode on this platform's stat: the stamp abstains, which TestQASelfImageStampAbstainsWithoutEvidence pins")
	}
	if why := s.Replaced("this cockpit"); why != "" {
		t.Fatalf("an untouched path must not refuse: %q", why)
	}

	next := filepath.Join(dir, "posse.new")
	if err := os.WriteFile(next, []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, bin); err != nil {
		t.Fatal(err)
	}
	why := s.Replaced("this cockpit")
	for _, want := range []string{"nothing launched", "this cockpit", "has been replaced", s.ID, "restart the pane"} {
		if !strings.Contains(why, want) {
			t.Errorf("refusal after a rename lacks %q: %q", want, why)
		}
	}

	if err := os.Remove(bin); err != nil {
		t.Fatal(err)
	}
	if why := s.Replaced("this cockpit"); !strings.Contains(why, "holds nothing") {
		t.Errorf("refusal with nothing at the path: %q", why)
	}
}

// No evidence is not a verdict: a stamp with no identity never refuses.
func TestQASelfImageStampAbstainsWithoutEvidence(t *testing.T) {
	t.Parallel()
	gone := filepath.Join(t.TempDir(), "never-there")
	for _, s := range []ImageStamp{{}, {Path: gone}, {ID: "1:2"}} {
		if why := s.Replaced("this cockpit"); why != "" {
			t.Errorf("%+v refused without evidence: %q", s, why)
		}
	}
}

// The stamp this process takes of itself names the binary it runs, which is
// current: a test binary nobody renamed over.
func TestQASelfImageStampOfThisProcessIsCurrent(t *testing.T) {
	t.Parallel()
	s := StampSelfImage()
	if s.ID == "" {
		t.Skip("this reader cannot name its own image")
	}
	if why := s.Replaced("this test"); why != "" {
		t.Errorf("own image refused: %q", why)
	}
}
