package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"go.nassau-records.de/bahamas/internal/target"
	"go.nassau-records.de/bahamas/internal/wiring"
)

// copyExamples returns a copy of the examples and in it the package of the example adapter.
func copyExamples(t *testing.T) (dir, pack string) {
	t.Helper()
	dir = t.TempDir()
	if err := os.CopyFS(dir, os.DirFS(examples)); err != nil {
		t.Fatal(err)
	}
	return dir, filepath.Join(dir, "adapters", "files", "claude-code")
}

// A defect in a package is the result of adapter check, and an error for adapter digest.
func TestDefectivePackage(t *testing.T) {
	dir, pack := copyExamples(t)
	ref := filepath.Join(dir, "adapters", "files")
	try := func(defects int, want ...string) {
		t.Helper()
		code, checked, stderr := run("adapter", "check", ref)
		if code != 1 || stderr != "" {
			t.Errorf("check: exit code %d\n%s%s", code, checked, stderr)
		}
		if n := strings.Count(checked, "\n") - 1; n != defects {
			t.Errorf("check finds %d defects, want %d:\n%s", n, defects, checked)
		}
		code, stdout, digested := run("adapter", "digest", ref)
		if code != 2 || stdout != "" {
			t.Errorf("digest: exit code %d\n%s%s", code, stdout, digested)
		}
		for _, w := range want {
			if !strings.Contains(checked, w) || !strings.Contains(digested, w) {
				t.Errorf("no %q in\n%s%s", w, checked, digested)
			}
		}
	}
	edit(t, filepath.Join(pack, "hooks", "open-tickets.sh"), func(s string) string { return s + "\r\n" })
	try(1, "files/claude-code/hooks/open-tickets.sh:9: contains a carriage return")
	edit(t, filepath.Join(pack, "wiring.toml"), func(s string) string { return strings.Replace(s, `"files"`, `"other"`, 1) })
	try(2, "files/claude-code/wiring.toml:4: name must be the name in adapter.toml")
	// Without the name of the adapter, that of the package cannot be compared with it.
	edit(t, filepath.Join(ref, "adapter.toml"), func(s string) string { return strings.Replace(s, `"files"`, `"Files"`, 1) })
	try(2, "files/adapter.toml:6: name must be", "open-tickets.sh:9: contains a carriage return")
}

func TestSignatureIsNotVerified(t *testing.T) {
	dir, pack := copyExamples(t)
	ref := filepath.Join(dir, "adapters", "files")
	_, before, _ := run("adapter", "digest", ref)
	edit(t, filepath.Join(pack, "package.sig"), to("no signature"))
	if code, stdout, _ := run("adapter", "check", ref); code != 0 || !strings.Contains(stdout, "package.sig is there, but this check does not verify it") {
		t.Errorf("exit code %d\n%s", code, stdout)
	}
	if _, after, _ := run("adapter", "digest", ref); after != before || before == "" {
		t.Errorf("the signature changes the text to sign:\n%s\n%s", before, after)
	}
}

func TestNoPackage(t *testing.T) {
	dir, pack := copyExamples(t)
	if err := os.RemoveAll(pack); err != nil {
		t.Fatal(err)
	}
	ref := filepath.Join(dir, "adapters", "files")
	if code, stdout, _ := run("adapter", "check", ref); code != 0 || strings.Contains(stdout, "package") {
		t.Errorf("exit code %d\n%s", code, stdout)
	}
	if code, stdout, stderr := run("adapter", "digest", ref, "--harness", "claude-code"); code != 2 || stdout != "" || !strings.Contains(stderr, "has no package") {
		t.Errorf("exit code %d\n%s%s", code, stdout, stderr)
	}
}

// There is only one harness so far, so no adapter on disk can have two packages.
func TestChoosePackage(t *testing.T) {
	a, b := &wiring.Package{Harness: "a"}, &wiring.Package{Harness: "b"}
	for _, tt := range []struct {
		packages []*wiring.Package
		harness  string
		want     *wiring.Package
		err      string
	}{
		{nil, "", nil, "has no package"},
		{nil, "a", nil, "has no package"},
		{[]*wiring.Package{a}, "", a, ""},
		{[]*wiring.Package{a}, "a", a, ""},
		{[]*wiring.Package{a}, "b", nil, "has no package for b; there are a"},
		{[]*wiring.Package{a, b}, "", nil, "choose one with --harness: a, b"},
		{[]*wiring.Package{a, b}, "b", b, ""},
	} {
		got, err := choosePackage(tt.packages, tt.harness)
		if got != tt.want || (err == nil) != (tt.err == "") || err != nil && !strings.Contains(err.Error(), tt.err) {
			t.Errorf("%d packages, %q: got %v, %v", len(tt.packages), tt.harness, got, err)
		}
	}
}

// Without wiring in the manifest, a package is not read, so a defective one changes nothing.
func TestCompileIgnoresPackages(t *testing.T) {
	dir, pack := copyExamples(t)
	edit(t, filepath.Join(pack, "wiring.toml"), to("no package"))
	args := []string{"check", "--process", filepath.Join(dir, "process"), "--binding", filepath.Join(dir, "bindings", "files.toml"),
		"--out", filepath.Join(dir, "output", "files"), "--tags", "website,translations", "--outputs-only"}
	for _, name := range target.Names {
		args = append(args, "--target", name)
	}
	if code, stdout, stderr := run(args...); code != 0 || stderr != "" {
		t.Errorf("exit code %d\n%s%s", code, stdout, stderr)
	}

	p := newProject(t)
	p.run(0, "upgrade")
	lock := p.read(".bahamas.lock")
	p.change("adapters/files/claude-code/wiring.toml", "format = 0", "format = 7")
	p.commit()
	p.run(0, "upgrade")
	p.run(0, "sync")
	p.run(0, "check")
	if got := withoutCommit(p.read(".bahamas.lock")); got != withoutCommit(lock) || strings.Contains(got, "claude-code") {
		t.Errorf("the lock was\n%s\nand is\n%s", lock, got)
	}
}

func withoutCommit(lock string) string {
	var lines []string
	for line := range strings.Lines(lock) {
		if !strings.HasPrefix(line, "commit = ") {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "")
}
