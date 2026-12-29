package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/ranger360ai/posse/internal/posse"
)

// ranger-base-olxbv: `d` in a cockpit whose binary an install renamed over
// launches nothing — the launched seat's walls would be rendered by this
// process's old image — and says to restart the pane.
func TestQACockpitRefusesALaunchFromAReplacedImage(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "posse")
	if err := os.WriteFile(bin, []byte("old"), 0o755); err != nil {
		t.Fatal(err)
	}
	// What a start-time stamp of a process run from bin would read.
	st := posse.ImageStamp{ID: identityOf(t, bin), Path: bin}
	if st.ID == "" {
		t.Skip("no inode on this platform's stat")
	}

	c := fixture()
	c.buildRows()
	c.results = make(chan string, 4)
	c.image = st
	launched := 0
	c.launcher = func(bead posse.RepoIssue, resume bool) (string, error) {
		launched++
		return "session", nil
	}
	c.cursor = len(c.sessions) + len(c.inprog) // a ready bead

	// Current image: the key works.
	if _, err := c.handleKey([]byte("d")); err != nil {
		t.Fatal(err)
	}
	<-c.results
	c.dispatching = false
	if launched != 1 {
		t.Fatalf("d with a current image launched %d times, want 1", launched)
	}

	next := filepath.Join(dir, "posse.new")
	if err := os.WriteFile(next, []byte("new"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(next, bin); err != nil {
		t.Fatal(err)
	}
	for _, sel := range []int{len(c.sessions) + len(c.inprog), len(c.sessions) + 1} { // ready, then resume
		c.cursor, c.status = sel, ""
		if _, err := c.handleKey([]byte("d")); err != nil {
			t.Fatal(err)
		}
		if launched != 1 {
			t.Fatalf("d after the install renamed over the image launched (cursor %d)", sel)
		}
		if c.dispatching {
			t.Errorf("a refused launch left dispatching set (cursor %d)", sel)
		}
		if !strings.Contains(c.status, "nothing launched") || !strings.Contains(c.status, "restart the pane") {
			t.Errorf("refusal status (cursor %d): %q", sel, c.status)
		}
	}
}

// identityOf is dev:ino the way internal/posse's fileIdentity spells it.
func identityOf(t *testing.T, path string) string {
	t.Helper()
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	sys, ok := fi.Sys().(*syscall.Stat_t)
	if !ok {
		return ""
	}
	return fmt.Sprintf("%d:%d", sys.Dev, sys.Ino)
}

// The wiring half: a cockpit built the way runCockpit builds it carries its
// own stamp, so the guard above is not a zero value that always abstains.
func TestQACockpitStampsItsOwnImage(t *testing.T) {
	want := posse.StampSelfImage()
	if want.ID == "" {
		t.Skip("this reader cannot name its own image")
	}
	if got := newCockpit(nil, nil, io.Discard).image; got != want {
		t.Errorf("newCockpit image = %+v, want this process's own %+v", got, want)
	}
}
