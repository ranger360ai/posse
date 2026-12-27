//go:build !posse_arm2 && !posse_arm3

package posse

// ranger-base-1blsm — `posse cage build` copies the bd it just fetched out
// of the staged GOPATH, and the path go left it at depends on the HOST, not
// on the target. BuildCageImage read bin/linux_<arch>/bd unconditionally, so
// on a native-Linux host — this release's only in-scope platform — the read
// failed and the build died at "linux bd not where go install left it".
//
// Two arms, because the hermetic one alone would only be restating the code:
//
//  1. the table: goInstallBins puts the native path first when the target
//     pair matches the host and the cross path first otherwise, and always
//     offers both.
//  2. the live half: `go install` a one-file module under the same
//     environment BuildCageImage uses, and assert that the binary is at
//     goInstallBins' FIRST candidate. That is the claim about go that the
//     whole helper rests on, and nothing else in the tree asks go about it.

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestGoInstallBinsFollowsTheHostAndNotTheTarget(t *testing.T) {
	t.Parallel()
	const gp = "/gp"
	for _, c := range []struct {
		name                           string
		goos, goarch, hostOS, hostArch string
		want                           []string
	}{
		{"native linux host, the case that was broken",
			"linux", "amd64", "linux", "amd64",
			[]string{"/gp/bin/bd", "/gp/bin/linux_amd64/bd"}},
		{"native linux host on arm",
			"linux", "arm64", "linux", "arm64",
			[]string{"/gp/bin/bd", "/gp/bin/linux_arm64/bd"}},
		{"darwin host, the case the old comment was verified on",
			"linux", "arm64", "darwin", "arm64",
			[]string{"/gp/bin/linux_arm64/bd", "/gp/bin/bd"}},
		// The arch axis alone is enough to make it a cross build, which is
		// why the helper is not a GOOS comparison.
		{"linux host, foreign arch",
			"linux", "arm64", "linux", "amd64",
			[]string{"/gp/bin/linux_arm64/bd", "/gp/bin/bd"}},
	} {
		got := goInstallBins(gp, "bd", c.goos, c.goarch, c.hostOS, c.hostArch)
		if strings.Join(got, "|") != strings.Join(c.want, "|") {
			t.Errorf("%s: goInstallBins(%s/%s on %s/%s) = %v, want %v",
				c.name, c.goos, c.goarch, c.hostOS, c.hostArch, got, c.want)
		}
	}
}

// What go actually does, asked of go. MEASURED 2026-12-27 on linux/amd64,
// go1.27.3: linux/amd64 landed at bin/hello, linux/arm64 at
// bin/linux_arm64/hello and windows/amd64 at bin/windows_amd64/hello.exe —
// so this runs the host pair and one cross pair and holds goInstallBins to
// both. If go's layout moves, this reds and the fallback candidate carries
// `posse cage build` meanwhile.
func TestGoInstallLeavesTheBinaryAtTheFirstCandidate(t *testing.T) {
	t.Parallel()
	if testing.Short() {
		t.Skip("runs go install")
	}
	src := t.TempDir()
	write := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(src, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("go.mod", "module example.com/hello\n\ngo 1.24\n")
	write("main.go", "package main\n\nfunc main() { println(\"hi\") }\n")

	// The module cache the machine already has, exactly as BuildCageImage
	// does it — without this each case refetches the toolchain's std deps.
	modcache, err := exec.Command("go", "env", "GOMODCACHE").Output()
	if err != nil {
		t.Fatal(err)
	}

	install := func(goos, goarch string) string {
		t.Helper()
		gopath := t.TempDir()
		c := exec.Command("go", "install", ".")
		c.Dir = src
		c.Env = append(os.Environ(), "CGO_ENABLED=0", "GOOS="+goos, "GOARCH="+goarch,
			"GOPATH="+gopath, "GOBIN=", "GOMODCACHE="+strings.TrimSpace(string(modcache)))
		if b, err := c.CombinedOutput(); err != nil {
			t.Fatalf("go install for %s/%s: %v\n%s", goos, goarch, err, b)
		}
		return gopath
	}

	// goInstallBins names "hello" for a linux target; on a windows target go
	// appends .exe, which is why the cross case below is an ARCH cross and
	// not an OS one — the cage only ever asks for linux.
	check := func(goos, goarch string) {
		t.Helper()
		gopath := install(goos, goarch)
		cand := goInstallBins(gopath, "hello", goos, goarch, runtime.GOOS, runtime.GOARCH)
		if _, err := os.Stat(cand[0]); err != nil {
			var found []string
			filepath.Walk(filepath.Join(gopath, "bin"), func(p string, _ os.FileInfo, _ error) error {
				found = append(found, strings.TrimPrefix(p, gopath))
				return nil
			})
			t.Errorf("go install %s/%s on %s/%s left nothing at the first candidate %q (%v); under bin/: %v",
				goos, goarch, runtime.GOOS, runtime.GOARCH, strings.TrimPrefix(cand[0], gopath), err, found)
		}
	}
	check(runtime.GOOS, runtime.GOARCH)
	cross := "arm64"
	if runtime.GOARCH == "arm64" {
		cross = "amd64"
	}
	check(runtime.GOOS, cross)
}
